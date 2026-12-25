package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Dynamic FastestVPN endpoint catalogue.
//
// The provider changes its server fleet over time, so the embedded
// countries.json is only a fallback seed. The server periodically:
//   1. re-reads the provider's published server page (new names appear there),
//   2. expands known prefixes with numbered patterns and keeps only names DNS
//      resolves,
//   3. TCP-probes port 4443 (the OpenVPN port) to drop dead endpoints,
//   4. de-duplicates aliases that share one exit IP, and
//   5. persists the live list to catalog.live.json next to config.json.
//
// A full sweep (patterns + probe every host) runs every few hours and whenever
// the user presses "Làm mới"; a lightweight sync (page + known hosts) runs in
// between. Refresh failures never clear the working list.

const (
	catalogPageURL   = "https://support.fastestvpn.com/vpn-servers"
	catalogVPNPort   = 4443
	catalogMaxStates = 4000
)

var (
	catalogQuickEvery = envDuration("ZIMI_CATALOG_QUICK", 15*time.Minute)
	catalogFullEvery  = envDuration("ZIMI_CATALOG_FULL", 6*time.Hour)
)

func envDuration(key string, fallback time.Duration) time.Duration {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
	}
	return fallback
}

const catalogProbeFresh = 6 * time.Hour

type hostProbeState struct {
	Alive     bool   `json:"alive"`
	CheckedAt int64  `json:"checked_at"`
	IP        string `json:"ip,omitempty"`
	FailCount int    `json:"fail_count,omitempty"`
	Country   string `json:"country,omitempty"`
	City      string `json:"city,omitempty"`
}

type catalogMeta struct {
	UpdatedAt  int64  `json:"updated_at"`
	LastFullAt int64  `json:"last_full_at"`
	Updating   bool   `json:"updating"`
	Source     string `json:"source"`
	Countries  int    `json:"countries"`
	Endpoints  int    `json:"endpoints"`
	Added      int    `json:"added"`
	Removed    int    `json:"removed"`
	DurationMS int64  `json:"duration_ms"`
	LastError  string `json:"last_error,omitempty"`
}

type liveCatalogFile struct {
	UpdatedAt  int64                     `json:"updated_at"`
	LastFullAt int64                     `json:"last_full_at"`
	Countries  []CatalogCountry          `json:"countries"`
	HostStates map[string]hostProbeState `json:"host_states,omitempty"`
}

type catalogRefreshResult struct {
	countries  []CatalogCountry
	hostStates map[string]hostProbeState
	meta       catalogMeta
}

type resolvedCatalogHost struct {
	cand catalogCandidate
	ip   string
}

type catalogCandidate struct {
	Host     string
	Country  string
	City     string
	FromPage bool
}

type catalogDNSResult struct {
	Host string
	IP   string
	Err  error
}

func countCatalogHosts(list []CatalogCountry) int {
	n := 0
	for _, c := range list {
		n += len(c.Hosts)
	}
	return n
}

func cloneCatalog(list []CatalogCountry) []CatalogCountry {
	out := make([]CatalogCountry, len(list))
	for i, c := range list {
		hosts := make([]CatalogHost, len(c.Hosts))
		copy(hosts, c.Hosts)
		out[i] = CatalogCountry{Country: c.Country, Hosts: hosts}
	}
	return out
}

func readLiveCatalog(path string) (liveCatalogFile, bool) {
	var live liveCatalogFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return live, false
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	if json.Unmarshal(raw, &live) != nil {
		return liveCatalogFile{}, false
	}
	if len(live.Countries) == 0 {
		return liveCatalogFile{}, false
	}
	return live, true
}

// initCatalog loads the persisted live catalogue (if any), falling back to the
// embedded seed. Must be called once during startup before goroutines run.
func (s *ProxyServer) initCatalog(seed []CatalogCountry) {
	s.catMu.Lock()
	defer s.catMu.Unlock()
	s.catalogPath = filepath.Join(filepath.Dir(s.configPath), "catalog.live.json")
	s.hostStates = map[string]hostProbeState{}
	s.seedCity = map[string]string{}
	s.seedCountry = map[string]string{}
	for _, c := range seed {
		for _, h := range c.Hosts {
			s.seedCity[h.Host] = h.City
			s.seedCountry[h.Host] = c.Country
		}
	}
	if live, ok := readLiveCatalog(s.catalogPath); ok {
		s.countries = cloneCatalog(live.Countries)
		if live.HostStates != nil {
			s.hostStates = live.HostStates
		}
		s.catalogMeta = catalogMeta{
			UpdatedAt:  live.UpdatedAt,
			LastFullAt: live.LastFullAt,
			Source:     "cached",
			Countries:  len(live.Countries),
			Endpoints:  countCatalogHosts(live.Countries),
		}
	} else {
		s.countries = cloneCatalog(seed)
		s.catalogMeta = catalogMeta{
			Source:    "seed",
			Countries: len(seed),
			Endpoints: countCatalogHosts(seed),
		}
	}
	s.rebuildHostMapsLocked()
}

// rebuildHostMapsLocked builds hostInfo/allowed from s.countries while keeping
// every endpoint currently used by a configured slot valid (so reconnect works
// even if the provider retired that hostname).
func (s *ProxyServer) rebuildHostMapsLocked() {
	oldInfo := s.hostInfo
	newInfo := make(map[string]hostMeta)
	newAllowed := make(map[string]bool)
	for _, c := range s.countries {
		for _, h := range c.Hosts {
			city := h.City
			if city == "" {
				if old, ok := oldInfo[h.Host]; ok {
					city = old.City
				}
				if city == "" {
					city = s.seedCity[h.Host]
				}
			}
			newInfo[h.Host] = hostMeta{Country: c.Country, City: city}
			newAllowed[h.Host] = true
		}
	}
	for _, sl := range s.slots {
		srv := sl.currentServer()
		if srv == "" {
			continue
		}
		if _, ok := newInfo[srv]; !ok {
			if old, ok := oldInfo[srv]; ok && old.Country != "" {
				newInfo[srv] = old
			} else if country, ok := s.seedCountry[srv]; ok {
				newInfo[srv] = hostMeta{Country: country, City: s.seedCity[srv]}
			} else {
				newInfo[srv] = hostMeta{Country: srv}
			}
			newAllowed[srv] = true
		}
	}
	s.hostInfo = newInfo
	s.allowed = newAllowed
}

func (s *ProxyServer) catalogSnapshot() ([]CatalogCountry, catalogMeta) {
	s.catMu.RLock()
	defer s.catMu.RUnlock()
	meta := s.catalogMeta
	meta.Updating = s.catalogBusy
	meta.Countries = len(s.countries)
	meta.Endpoints = countCatalogHosts(s.countries)
	return cloneCatalog(s.countries), meta
}

// triggerCatalogRefresh starts a background refresh unless one is already
// running. It returns true when a new run was started.
func (s *ProxyServer) triggerCatalogRefresh(full bool, source string) bool {
	s.catMu.Lock()
	if s.catalogBusy {
		s.catMu.Unlock()
		return false
	}
	s.catalogBusy = true
	s.catalogLastTry = time.Now()
	s.catMu.Unlock()

	go func() {
		res, err := s.refreshCatalog(context.Background(), full, source)
		s.catMu.Lock()
		s.catalogBusy = false
		if err != nil {
			s.catalogMeta.LastError = err.Error()
			s.catalogMeta.Updating = false
			s.catMu.Unlock()
			s.log.Printf("catalog refresh (%s, full=%v) failed: %v", source, full, err)
			if source == "manual" {
				s.addActivity(Activity{Type: "connect", Title: "Cập nhật danh sách endpoint", Detail: "Thất bại: " + err.Error(), Tone: "warn", Icon: "globe"})
			}
			return
		}
		s.countries = res.countries
		s.hostStates = res.hostStates
		s.catalogMeta = res.meta
		s.catalogMeta.Updating = false
		s.rebuildHostMapsLocked()
		saveErr := s.saveLiveCatalogLocked()
		s.catMu.Unlock()

		if saveErr != nil {
			s.log.Printf("save live catalog: %v", saveErr)
		}
		if source == "manual" || res.meta.Added > 0 || res.meta.Removed > 0 {
			detail := fmt.Sprintf("%d quốc gia · %d endpoint", res.meta.Countries, res.meta.Endpoints)
			if res.meta.Added > 0 || res.meta.Removed > 0 {
				detail = fmt.Sprintf("+%d mới · -%d bỏ · %s", res.meta.Added, res.meta.Removed, detail)
			} else {
				detail = "Không có thay đổi · " + detail
			}
			s.addActivity(Activity{Type: "connect", Title: "Cập nhật danh sách endpoint", Detail: detail, Tone: "accent", Icon: "globe"})
		}
		s.log.Printf("catalog refreshed (%s, full=%v): %d countries, %d endpoints, +%d -%d in %dms",
			source, full, res.meta.Countries, res.meta.Endpoints, res.meta.Added, res.meta.Removed, res.meta.DurationMS)
	}()
	return true
}

func (s *ProxyServer) saveLiveCatalogLocked() error {
	live := liveCatalogFile{
		UpdatedAt:  s.catalogMeta.UpdatedAt,
		LastFullAt: s.catalogMeta.LastFullAt,
		Countries:  s.countries,
		HostStates: s.hostStates,
	}
	data, err := json.MarshalIndent(live, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.catalogPath), 0o700); err != nil {
		return err
	}
	tmp := s.catalogPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.catalogPath)
}

// catalogLoop keeps the catalogue fresh in the background.
func (s *ProxyServer) catalogLoop() {
	s.catMu.RLock()
	hasLive := s.catalogMeta.Source != "seed"
	updated := s.catalogMeta.UpdatedAt
	lastFull := s.catalogMeta.LastFullAt
	s.catMu.RUnlock()

	now := time.Now().Unix()
	if !hasLive || now-updated > int64(catalogQuickEvery.Seconds()) {
		full := !hasLive || now-lastFull > int64(catalogFullEvery.Seconds())
		s.triggerCatalogRefresh(full, "auto")
	}

	checkEvery := time.Minute
	if catalogQuickEvery < 2*time.Minute {
		checkEvery = catalogQuickEvery / 3
		if checkEvery < 2*time.Second {
			checkEvery = 2 * time.Second
		}
	}
	retryEvery := 2 * time.Minute
	if catalogQuickEvery < 2*time.Minute {
		retryEvery = catalogQuickEvery
	}
	ticker := time.NewTicker(checkEvery)
	defer ticker.Stop()
	for range ticker.C {
		s.catMu.RLock()
		busy := s.catalogBusy
		meta := s.catalogMeta
		lastTry := s.catalogLastTry
		s.catMu.RUnlock()
		if busy {
			continue
		}
		if !lastTry.IsZero() && time.Since(lastTry) < retryEvery {
			continue
		}
		now := time.Now().Unix()
		if now-meta.LastFullAt > int64(catalogFullEvery.Seconds()) {
			s.triggerCatalogRefresh(true, "auto")
		} else if now-meta.UpdatedAt > int64(catalogQuickEvery.Seconds()) {
			s.triggerCatalogRefresh(false, "auto")
		}
	}
}

type catalogRefreshInput struct {
	oldCountries  []CatalogCountry
	oldStates     map[string]hostProbeState
	seedCountries []CatalogCountry
	inUse         map[string]bool
	lastFullAt    int64
}

func (s *ProxyServer) snapshotCatalogInput() catalogRefreshInput {
	s.catMu.RLock()
	in := catalogRefreshInput{
		oldCountries: cloneCatalog(s.countries),
		oldStates:    make(map[string]hostProbeState, len(s.hostStates)),
		inUse:        map[string]bool{},
		lastFullAt:   s.catalogMeta.LastFullAt,
	}
	for k, v := range s.hostStates {
		in.oldStates[k] = v
	}
	for _, sl := range s.slots {
		if srv := sl.currentServer(); srv != "" {
			in.inUse[strings.ToLower(srv)] = true
		}
	}
	seedRaw, err := webFS.ReadFile("countries.json")
	s.catMu.RUnlock()
	if err == nil {
		var cat CatalogFile
		if json.Unmarshal([]byte(strings.TrimPrefix(string(seedRaw), "\ufeff")), &cat) == nil {
			in.seedCountries = cat.Countries
		}
	}
	return in
}

func (s *ProxyServer) refreshCatalog(parent context.Context, full bool, source string) (catalogRefreshResult, error) {
	started := time.Now()
	in := s.snapshotCatalogInput()

	timeout := 45 * time.Second
	if full {
		timeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	oldHosts := map[string]catalogCandidate{}
	for _, c := range in.oldCountries {
		for _, h := range c.Hosts {
			oldHosts[h.Host] = catalogCandidate{Host: h.Host, Country: c.Country, City: h.City}
		}
	}
	seedHosts := map[string]catalogCandidate{}
	for _, c := range in.seedCountries {
		for _, h := range c.Hosts {
			seedHosts[h.Host] = catalogCandidate{Host: h.Host, Country: c.Country, City: h.City}
		}
	}

	candidates := map[string]catalogCandidate{}
	addCandidate := func(h catalogCandidate) {
		h.Host = strings.ToLower(strings.TrimSpace(h.Host))
		if h.Host == "" || !strings.HasSuffix(h.Host, ".jumptoserver.com") {
			return
		}
		if h.Country == "" {
			if old, ok := oldHosts[h.Host]; ok {
				h.Country = old.Country
			} else if sd, ok := seedHosts[h.Host]; ok {
				h.Country = sd.Country
			} else {
				h.Country = catalogCountryFromPrefix(h.Host)
			}
		}
		if h.City == "" {
			if old, ok := oldHosts[h.Host]; ok {
				h.City = old.City
			} else if sd, ok := seedHosts[h.Host]; ok {
				h.City = sd.City
			}
		}
		if h.Country == "" {
			return
		}
		// Keep page metadata if it is richer than existing data.
		if prev, ok := candidates[h.Host]; ok {
			if prev.FromPage && !h.FromPage {
				if prev.Country != "" {
					h.Country = prev.Country
				}
				if prev.City != "" {
					h.City = prev.City
				}
				h.FromPage = true
			}
			if prev.Country != "" && h.Country == "" {
				h.Country = prev.Country
			}
			if prev.City != "" && h.City == "" {
				h.City = prev.City
			}
		}
		candidates[h.Host] = h
	}

	// Layer 1: the provider's published page (always).
	pageHosts, pageErr := catalogFetchPageHosts(ctx)
	for _, h := range pageHosts {
		addCandidate(h)
	}
	if pageErr != nil {
		s.log.Printf("catalog page: %v (continuing with known hosts)", pageErr)
	}

	// Layer 2: known live + seed hosts.
	for _, h := range oldHosts {
		addCandidate(h)
	}
	for _, h := range seedHosts {
		addCandidate(h)
	}

	// Layer 3: remembered endpoints (including currently dead ones) and pattern
	// expansion (full sweep only), so retired hosts can come back when the
	// provider restores them.
	if full {
		for host, st := range in.oldStates {
			if st.Country != "" && strings.HasSuffix(host, ".jumptoserver.com") {
				addCandidate(catalogCandidate{Host: host, Country: st.Country, City: st.City})
			}
		}
		names := make([]string, 0, len(candidates)+len(oldHosts)+len(seedHosts))
		for name := range candidates {
			names = append(names, name)
		}
		for name := range oldHosts {
			names = append(names, name)
		}
		for name := range seedHosts {
			names = append(names, name)
		}
		for _, name := range catalogPatternCandidates(names, candidates) {
			addCandidate(catalogCandidate{Host: name})
		}
	}

	// DNS resolution.
	names := make([]string, 0, len(candidates))
	for name := range candidates {
		names = append(names, name)
	}
	sort.Strings(names)
	dnsResults := catalogResolveAll(ctx, names, 24)

	now := time.Now()
	states := map[string]hostProbeState{}
	// Preserve recent probe states for hosts we still know about.
	for k, v := range in.oldStates {
		if now.Unix()-v.CheckedAt < int64((14 * 24 * time.Hour).Seconds()) {
			states[k] = v
		}
	}

	var resolved []resolvedCatalogHost
	for _, name := range names {
		r, ok := dnsResults[name]
		cand := candidates[name]
		if !ok || r.IP == "" {
			// DNS error: drop NXDOMAIN; keep a previously-working host only if
			// the lookup failed for a transient reason.
			if ok && catalogIsNXDomain(r.Err) {
				delete(states, name)
				continue
			}
			prev, had := in.oldStates[name]
			if had && prev.Alive && prev.IP != "" {
				prev.Country, prev.City = cand.Country, cand.City
				resolved = append(resolved, resolvedCatalogHost{cand: cand, ip: prev.IP})
				states[name] = prev
			}
			continue
		}
		resolved = append(resolved, resolvedCatalogHost{cand: cand, ip: r.IP})
	}

	// Decide which hosts need a TCP probe this round.
	freshLimit := int64(catalogProbeFresh.Seconds())
	var toProbe []resolvedCatalogHost
	for _, r := range resolved {
		st, had := states[r.cand.Host]
		fresh := had && now.Unix()-st.CheckedAt < freshLimit && st.IP == r.ip
		if full || !fresh {
			toProbe = append(toProbe, r)
		}
	}
	probeResults := catalogProbeAllResolved(ctx, toProbe, 16)
	for _, r := range toProbe {
		ok := probeResults[r.cand.Host]
		prev := states[r.cand.Host]
		if ok {
			states[r.cand.Host] = hostProbeState{Alive: true, CheckedAt: now.Unix(), IP: r.ip, Country: r.cand.Country, City: r.cand.City}
		} else if prev.Alive && prev.FailCount < 1 {
			// Tolerate one transient failed probe before retiring a working host.
			prev.Alive = true
			prev.CheckedAt = now.Unix()
			prev.IP = r.ip
			prev.FailCount++
			prev.Country, prev.City = r.cand.Country, r.cand.City
			states[r.cand.Host] = prev
		} else {
			states[r.cand.Host] = hostProbeState{Alive: false, CheckedAt: now.Unix(), IP: r.ip, FailCount: prev.FailCount + 1, Country: r.cand.Country, City: r.cand.City}
		}
	}
	// Make sure host states carry country/city even when they were skipped as fresh.
	for _, r := range resolved {
		if st, ok := states[r.cand.Host]; ok {
			if st.Country == "" {
				st.Country = r.cand.Country
				st.City = r.cand.City
				states[r.cand.Host] = st
			}
		}
	}

	// Collect alive hosts and collapse aliases sharing one exit IP.
	type aliveHost struct {
		host, country, city, ip string
	}
	groups := map[string][]aliveHost{}
	for _, r := range resolved {
		st, ok := states[r.cand.Host]
		if !ok || !st.Alive {
			continue
		}
		key := r.cand.Country + "|" + r.ip
		groups[key] = append(groups[key], aliveHost{host: r.cand.Host, country: r.cand.Country, city: r.cand.City, ip: r.ip})
	}
	totalAlive := 0
	for _, list := range groups {
		totalAlive += len(list)
	}
	if totalAlive == 0 {
		return catalogRefreshResult{}, errors.New("không tìm thấy endpoint nào hoạt động")
	}
	chosen := make([]aliveHost, 0, len(groups))
	for _, list := range groups {
		sort.SliceStable(list, func(i, j int) bool {
			ui := in.inUse[list[i].host]
			uj := in.inUse[list[j].host]
			if ui != uj {
				return ui
			}
			if len(list[i].host) != len(list[j].host) {
				return len(list[i].host) < len(list[j].host)
			}
			return list[i].host < list[j].host
		})
		best := list[0]
		if best.city == "" {
			for _, alt := range list[1:] {
				if alt.city != "" {
					best.city = alt.city
					break
				}
			}
		}
		chosen = append(chosen, best)
	}

	byCountry := map[string][]CatalogHost{}
	for _, h := range chosen {
		byCountry[h.country] = append(byCountry[h.country], CatalogHost{Host: h.host, City: h.city})
	}
	countries := make([]CatalogCountry, 0, len(byCountry))
	for country, hosts := range byCountry {
		sort.Slice(hosts, func(i, j int) bool { return hosts[i].Host < hosts[j].Host })
		countries = append(countries, CatalogCountry{Country: country, Hosts: hosts})
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].Country < countries[j].Country })

	// Prune probe states map so it does not grow forever.
	if len(states) > catalogMaxStates {
		type kv struct {
			k string
			v hostProbeState
		}
		arr := make([]kv, 0, len(states))
		for k, v := range states {
			arr = append(arr, kv{k, v})
		}
		sort.Slice(arr, func(i, j int) bool { return arr[i].v.CheckedAt > arr[j].v.CheckedAt })
		pruned := make(map[string]hostProbeState, catalogMaxStates)
		for i := 0; i < catalogMaxStates && i < len(arr); i++ {
			pruned[arr[i].k] = arr[i].v
		}
		states = pruned
	}

	oldSet := map[string]bool{}
	for _, c := range in.oldCountries {
		for _, h := range c.Hosts {
			oldSet[h.Host] = true
		}
	}
	newSet := map[string]bool{}
	for _, c := range countries {
		for _, h := range c.Hosts {
			newSet[h.Host] = true
		}
	}
	added, removed := 0, 0
	for h := range newSet {
		if !oldSet[h] {
			added++
		}
	}
	for h := range oldSet {
		if !newSet[h] {
			removed++
		}
	}

	meta := catalogMeta{
		UpdatedAt:  now.Unix(),
		LastFullAt: in.lastFullAt,
		Source:     source,
		Countries:  len(countries),
		Endpoints:  countCatalogHosts(countries),
		Added:      added,
		Removed:    removed,
		DurationMS: time.Since(started).Milliseconds(),
	}
	if full {
		meta.LastFullAt = now.Unix()
	}
	return catalogRefreshResult{countries: countries, hostStates: states, meta: meta}, nil
}

/* -------------------------------------------------------------------------- */
/* Provider page parsing                                                       */
/* -------------------------------------------------------------------------- */

var (
	catalogHostRe = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]*\.jumptoserver\.com\b`)
	catalogTagRe  = regexp.MustCompile(`<[^>]*>`)
)

type pageCountryAlias struct {
	alias   string
	country string
}

var catalogPageAliases = []pageCountryAlias{
	{"United States", "United States"}, {"USA", "United States"}, {"US", "United States"},
	{"United Kingdom", "United Kingdom"}, {"UK", "United Kingdom"}, {"Great Britain", "United Kingdom"},
	{"South Korea", "South Korea"}, {"Korea", "South Korea"},
	{"Hong Kong", "Hong Kong"}, {"South Africa", "South Africa"},
	{"Czech Republic", "Czech Republic"}, {"Czechia", "Czech Republic"},
	{"Netherlands", "Netherlands"}, {"Switzerland", "Switzerland"}, {"Luxembourg", "Luxembourg"},
	{"Singapore", "Singapore"}, {"Australia", "Australia"}, {"Lithuania", "Lithuania"},
	{"Colombia", "Colombia"}, {"Portugal", "Portugal"}, {"Bulgaria", "Bulgaria"}, {"Romania", "Romania"},
	{"Malaysia", "Malaysia"}, {"Belgium", "Belgium"}, {"Denmark", "Denmark"}, {"Germany", "Germany"},
	{"Hungary", "Hungary"}, {"Ireland", "Ireland"}, {"Finland", "Finland"}, {"Mexico", "Mexico"},
	{"Norway", "Norway"}, {"Serbia", "Serbia"}, {"Turkey", "Turkey"}, {"Poland", "Poland"},
	{"Sweden", "Sweden"}, {"France", "France"}, {"Spain", "Spain"}, {"Italy", "Italy"},
	{"Greece", "Greece"}, {"Russia", "Russia"}, {"Brazil", "Brazil"}, {"Canada", "Canada"},
	{"Georgia", "Georgia"}, {"Japan", "Japan"}, {"India", "India"}, {"Austria", "Austria"},
	{"Vietnam", "Vietnam"}, {"Nigeria", "Nigeria"}, {"Morocco", "Morocco"}, {"Egypt", "Egypt"},
	{"Israel", "Israel"}, {"Pakistan", "Pakistan"}, {"Argentina", "Argentina"}, {"Chile", "Chile"},
	{"Peru", "Peru"}, {"Panama", "Panama"}, {"Costa Rica", "Costa Rica"}, {"Ecuador", "Ecuador"},
	{"United Arab Emirates", "United Arab Emirates"}, {"UAE", "United Arab Emirates"},
	{"Saudi Arabia", "Saudi Arabia"}, {"Thailand", "Thailand"}, {"Indonesia", "Indonesia"},
	{"Philippines", "Philippines"}, {"Taiwan", "Taiwan"}, {"New Zealand", "New Zealand"},
	{"Iceland", "Iceland"}, {"Estonia", "Estonia"}, {"Latvia", "Latvia"}, {"Slovakia", "Slovakia"},
	{"Slovenia", "Slovenia"}, {"Croatia", "Croatia"}, {"Ukraine", "Ukraine"}, {"Kazakhstan", "Kazakhstan"},
}

var catalogPrefixCountry = map[string]string{
	"ae": "United Arab Emirates", "ar": "Argentina", "at": "Austria", "au": "Australia",
	"be": "Belgium", "bel": "Belgium", "bg": "Bulgaria", "br": "Brazil", "ca": "Canada",
	"ch": "Switzerland", "cl": "Chile", "clmb": "Colombia", "co": "Colombia", "cr": "Costa Rica",
	"cz": "Czech Republic", "de": "Germany", "dk": "Denmark", "ec": "Ecuador", "eg": "Egypt",
	"es": "Spain", "fi": "Finland", "fr": "France", "ge": "Georgia", "gr": "Greece",
	"hk": "Hong Kong", "hu": "Hungary", "id": "Indonesia", "ie": "Ireland", "il": "Israel",
	"in": "India", "is": "Iceland", "it": "Italy", "jp": "Japan", "kr": "South Korea",
	"kz": "Kazakhstan", "lt": "Lithuania", "lu": "Luxembourg", "ma": "Morocco", "mx": "Mexico",
	"my": "Malaysia", "ng": "Nigeria", "nl": "Netherlands", "no": "Norway", "nr": "Norway",
	"nz": "New Zealand", "pa": "Panama", "pe": "Peru", "pk": "Pakistan", "pl": "Poland",
	"pt": "Portugal", "ro": "Romania", "rs": "Serbia", "ru": "Russia", "sa": "Saudi Arabia",
	"se": "Sweden", "sg": "Singapore", "th": "Thailand", "tr": "Turkey", "tw": "Taiwan",
	"ua": "Ukraine", "uk": "United Kingdom", "us": "United States", "vn": "Vietnam", "za": "South Africa",
}

var catalogPrefixKeys = func() []string {
	keys := make([]string, 0, len(catalogPrefixCountry))
	for k := range catalogPrefixCountry {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	return keys
}()

func catalogCountryFromPrefix(host string) string {
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), ".jumptoserver.com"))
	for _, code := range catalogPrefixKeys {
		if !strings.HasPrefix(base, code) {
			continue
		}
		rest := base[len(code):]
		if rest == "" || strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, ".") {
			return catalogPrefixCountry[code]
		}
	}
	return ""
}

func stripHTMLTags(s string) string {
	return strings.Join(strings.Fields(catalogTagRe.ReplaceAllString(s, " ")), " ")
}

// parseProviderPage extracts endpoint hosts (with country + city when the page
// lists them next to the hostname) from the public server-list page.
func parseProviderPage(html string) []catalogCandidate {
	text := stripHTMLTags(html)
	var out []catalogCandidate
	seen := map[string]bool{}
	for _, loc := range catalogHostRe.FindAllStringIndex(text, -1) {
		host := strings.ToLower(text[loc[0]:loc[1]])
		if seen[host] {
			continue
		}
		seen[host] = true
		cand := catalogCandidate{Host: host}
		windowStart := loc[0] - 120
		if windowStart < 0 {
			windowStart = 0
		}
		before := text[windowStart:loc[0]]
		bestIdx, bestLen := -1, 0
		var bestCountry string
		for _, a := range catalogPageAliases {
			// Match whole words/abbreviations so "US" does not match inside "Russia".
			idx := lastWholeWordIndex(before, a.alias)
			if idx < 0 {
				continue
			}
			if idx > bestIdx || (idx == bestIdx && len(a.alias) > bestLen) {
				bestIdx, bestLen, bestCountry = idx, len(a.alias), a.country
			}
		}
		if bestIdx >= 0 {
			cand.Country = bestCountry
			city := strings.TrimSpace(before[bestIdx+bestLen:])
			city = strings.Trim(city, "-–—|,·:;")
			city = strings.Join(strings.Fields(city), " ")
			if len(city) > 0 && len(city) <= 32 && !strings.Contains(city, "Country") {
				cand.City = city
			}
		}
		cand.FromPage = true
		out = append(out, cand)
	}
	return out
}

func lastWholeWordIndex(s, word string) int {
	lowerS := strings.ToLower(s)
	lowerW := strings.ToLower(word)
	from := len(lowerS)
	for {
		idx := strings.LastIndex(lowerS[:from], lowerW)
		if idx < 0 {
			return -1
		}
		beforeOK := idx == 0 || !isWordChar(lowerS[idx-1])
		afterOK := idx+len(lowerW) >= len(lowerS) || !isWordChar(lowerS[idx+len(lowerW)])
		if beforeOK && afterOK {
			return idx
		}
		from = idx
		if from <= 0 {
			return -1
		}
	}
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func catalogFetchPageHosts(ctx context.Context) ([]catalogCandidate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, catalogPageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ZimiProxyManager/1.0)")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("trang nhà cung cấp trả HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseProviderPage(string(body)), nil
}

/* -------------------------------------------------------------------------- */
/* Pattern expansion, DNS + TCP probing                                        */
/* -------------------------------------------------------------------------- */

func catalogPatternCandidates(hosts []string, existing map[string]catalogCandidate) []string {
	prefixes := map[string]bool{}
	seen := map[string]bool{}
	for name := range existing {
		seen[name] = true
	}
	for _, h := range hosts {
		base := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ".jumptoserver.com"))
		if base == "" {
			continue
		}
		seen[base+".jumptoserver.com"] = true
		stem := strings.TrimRight(base, "0123456789")
		stem = strings.TrimRight(stem, "-")
		if stem != "" {
			prefixes[stem] = true
		}
	}
	for code := range catalogPrefixCountry {
		prefixes[code] = true
	}
	var out []string
	add := func(name string) {
		if seen[name] || !strings.HasSuffix(name, ".jumptoserver.com") {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	for p := range prefixes {
		add(p + ".jumptoserver.com")
		for i := 1; i <= 5; i++ {
			add(fmt.Sprintf("%s-%02d.jumptoserver.com", p, i))
		}
		for i := 1; i <= 4; i++ {
			add(fmt.Sprintf("%s%d.jumptoserver.com", p, i))
		}
	}
	sort.Strings(out)
	return out
}

func catalogResolveAll(ctx context.Context, names []string, concurrency int) map[string]catalogDNSResult {
	if concurrency <= 0 {
		concurrency = 16
	}
	out := make(map[string]catalogDNSResult, len(names))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	for _, name := range names {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ip, err := catalogLookupIP(ctx, name)
			mu.Lock()
			out[name] = catalogDNSResult{Host: name, IP: ip, Err: err}
			mu.Unlock()
		}(name)
	}
	wg.Wait()
	return out
}

func catalogLookupIP(ctx context.Context, host string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(cctx, host)
	if err != nil {
		return "", err
	}
	for _, a := range ips {
		if v4 := a.IP.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	if len(ips) > 0 {
		return ips[0].IP.String(), nil
	}
	return "", errors.New("no address")
}

func catalogIsNXDomain(err error) bool {
	if err == nil {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return dnsErr.IsNotFound
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "no such host") || strings.Contains(low, "not found")
}

func catalogProbeAllResolved(ctx context.Context, hosts []resolvedCatalogHost, concurrency int) map[string]bool {
	if concurrency <= 0 {
		concurrency = 12
	}
	out := make(map[string]bool, len(hosts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	for _, h := range hosts {
		wg.Add(1)
		go func(h resolvedCatalogHost) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			alive := catalogTCPProbe(ctx, h.ip)
			mu.Lock()
			out[h.cand.Host] = alive
			mu.Unlock()
		}(h)
	}
	wg.Wait()
	return out
}

func catalogTCPProbe(ctx context.Context, ip string) bool {
	d := net.Dialer{Timeout: 4 * time.Second}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(catalogVPNPort)))
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func (s *ProxyServer) handleCatalogRefresh(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.isAdmin(req) || req.Header.Get("X-Zimi-Admin") != "1" {
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var body struct {
		Full *bool `json:"full"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 1024)).Decode(&body); err != nil && err != io.EOF {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	full := true
	if body.Full != nil {
		full = *body.Full
	}
	started := s.triggerCatalogRefresh(full, "manual")
	_, meta := s.catalogSnapshot()
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "started": started, "catalog": meta})
}
