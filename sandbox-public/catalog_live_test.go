package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseProviderPage(t *testing.T) {
	html := `<html><body>
	<table><tr><th>Country</th><th>City</th><th>DNS</th></tr>
	<tr><td>Belgium</td><td>Brussel</td><td>bel-01.jumptoserver.com</td></tr>
	<tr><td>Bulgaria</td><td>Sofia</td><td>bg-01.jumptoserver.com</td></tr>
	<tr><td>UK</td><td>London</td><td>uk-01.jumptoserver.com</td></tr>
	<tr><td>USA</td><td>Atlanta</td><td>us-at.jumptoserver.com</td></tr>
	<tr><td>South Korea</td><td>Seoul</td><td>kr-01.jumptoserver.com</td></tr>
	</table></body></html>`
	got := parseProviderPage(html)
	if len(got) != 5 {
		t.Fatalf("expected 5 hosts, got %d: %+v", len(got), got)
	}
	byHost := map[string]catalogCandidate{}
	for _, h := range got {
		byHost[h.Host] = h
	}
	cases := []struct{ host, country, city string }{
		{"bel-01.jumptoserver.com", "Belgium", "Brussel"},
		{"uk-01.jumptoserver.com", "United Kingdom", "London"},
		{"us-at.jumptoserver.com", "United States", "Atlanta"},
		{"kr-01.jumptoserver.com", "South Korea", "Seoul"},
	}
	for _, c := range cases {
		h, ok := byHost[c.host]
		if !ok {
			t.Fatalf("missing %s", c.host)
		}
		if h.Country != c.country {
			t.Errorf("%s country = %q, want %q", c.host, h.Country, c.country)
		}
		if h.City != c.city {
			t.Errorf("%s city = %q, want %q", c.host, h.City, c.city)
		}
	}
}

func TestCatalogCountryFromPrefix(t *testing.T) {
	cases := map[string]string{
		"bel-01.jumptoserver.com": "Belgium",
		"uk-02.jumptoserver.com":  "United Kingdom",
		"us-ny2.jumptoserver.com": "United States",
		"clmb.jumptoserver.com":   "Colombia",
		"nr-01.jumptoserver.com":  "Norway",
		"se-02.jumptoserver.com":  "Sweden",
		"xx-01.jumptoserver.com":  "",
	}
	for host, want := range cases {
		if got := catalogCountryFromPrefix(host); got != want {
			t.Errorf("countryFromPrefix(%s) = %q, want %q", host, got, want)
		}
	}
}

func TestCatalogPatternCandidates(t *testing.T) {
	hosts := []string{"uk-01.jumptoserver.com", "us-ny2.jumptoserver.com"}
	got := catalogPatternCandidates(hosts, map[string]catalogCandidate{})
	set := map[string]bool{}
	for _, h := range got {
		set[h] = true
	}
	for _, want := range []string{
		"uk.jumptoserver.com", "uk-04.jumptoserver.com", "uk4.jumptoserver.com",
		"us-ny.jumptoserver.com", "us-ny3.jumptoserver.com",
		"us.jumptoserver.com", "us-04.jumptoserver.com",
		"de.jumptoserver.com", "fr-02.jumptoserver.com",
	} {
		if !set[want] {
			t.Errorf("pattern candidate %s missing", want)
		}
	}
	for _, h := range got {
		if strings.HasPrefix(h, "uk-01.") {
			t.Errorf("existing host %s should not be a candidate", h)
		}
	}
}

func newTestServer(t *testing.T) *ProxyServer {
	t.Helper()
	dir := t.TempDir()
	cfg := ServerConfig{
		Listen:    "127.0.0.1:0",
		AdminPass: "test",
		Slots: []SlotConfig{
			{Name: "Proxy 1", Server: "mx.jumptoserver.com", User: "u1", Pass: "p1"},
			{Name: "Proxy 2", Server: "uk-02.jumptoserver.com", User: "u2", Pass: "p2"},
			{Name: "Proxy 3", Server: "uk-01.jumptoserver.com", User: "u3", Pass: "p3"},
			{Name: "Proxy 4", Server: "se-02.jumptoserver.com", User: "u4", Pass: "p4"},
		},
	}
	return NewProxyServer(cfg, filepath.Join(dir, "config.json"), log.New(os.NewFile(0, os.DevNull), "", 0))
}

func TestApplySlotChangesRejectsDuplicates(t *testing.T) {
	s := newTestServer(t)

	// Proxy 1 -> endpoint already used by Proxy 2.
	err := s.applySlotChanges([]slotChange{{Name: "Proxy 1", Server: "uk-02.jumptoserver.com"}})
	if err == nil || !strings.Contains(err.Error(), "Proxy 2") {
		t.Fatalf("expected duplicate rejection naming Proxy 2, got %v", err)
	}
	if got := s.slots[0].currentServer(); got != "mx.jumptoserver.com" {
		t.Fatalf("rejected change must not apply, got %s", got)
	}

	// Two slots in one batch targeting the same new endpoint.
	err = s.applySlotChanges([]slotChange{
		{Name: "Proxy 1", Server: "us-ash.jumptoserver.com"},
		{Name: "Proxy 4", Server: "us-ash.jumptoserver.com"},
	})
	if err == nil || !strings.Contains(err.Error(), "đang được") {
		t.Fatalf("expected duplicate rejection for batch, got %v", err)
	}

	// Unknown endpoint.
	err = s.applySlotChanges([]slotChange{{Name: "Proxy 1", Server: "nope.jumptoserver.com"}})
	if err == nil {
		t.Fatal("expected unknown endpoint rejection")
	}
}

func TestApplySlotChangesAllowsSwapAndReconnect(t *testing.T) {
	s := newTestServer(t)
	// Swap Proxy 1 (mx) and Proxy 4 (se-02): both targets are part of the batch.
	err := s.applySlotChanges([]slotChange{
		{Name: "Proxy 1", Server: "se-02.jumptoserver.com"},
		{Name: "Proxy 4", Server: "mx.jumptoserver.com"},
	})
	if err != nil {
		t.Fatalf("swap should be allowed, got %v", err)
	}
	if s.slots[0].currentServer() != "se-02.jumptoserver.com" || s.slots[3].currentServer() != "mx.jumptoserver.com" {
		t.Fatalf("swap did not apply: %s / %s", s.slots[0].currentServer(), s.slots[3].currentServer())
	}
	// Reconnect (same endpoint) remains allowed.
	if err := s.applySlotChanges([]slotChange{{Name: "Proxy 2", Server: "uk-02.jumptoserver.com"}}); err != nil {
		t.Fatalf("reconnect should be allowed, got %v", err)
	}
	// Config was persisted with the swapped endpoints.
	raw, err := os.ReadFile(s.configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(raw), `"server": "se-02.jumptoserver.com"`) {
		t.Fatalf("config not persisted: %s", raw)
	}
}

func TestConcurrentDuplicateChanges(t *testing.T) {
	s := newTestServer(t)
	// Every slot racing for the same free endpoint: only one may win.
	type outcome struct {
		idx int
		err error
	}
	n := len(s.slots)
	results := make(chan outcome, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			err := s.applySlotChanges([]slotChange{{Name: s.slots[i].cfg.Name, Server: "ca-01.jumptoserver.com"}})
			results <- outcome{idx: i, err: err}
		}(i)
	}
	success := 0
	for i := 0; i < n; i++ {
		r := <-results
		if r.err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("expected exactly 1 success, got %d", success)
	}
	users := map[string]int{}
	for _, sl := range s.slots {
		users[sl.currentServer()]++
	}
	if users["ca-01.jumptoserver.com"] != 1 {
		t.Fatalf("endpoint used %d times", users["ca-01.jumptoserver.com"])
	}
}

func TestCatalogRefreshLive(t *testing.T) {
	if os.Getenv("ZIMI_LIVE_CATALOG_TEST") == "" {
		t.Skip("set ZIMI_LIVE_CATALOG_TEST=1 to run a live provider refresh")
	}
	s := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res, err := s.refreshCatalog(ctx, true, "manual")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	t.Logf("live catalog: %d countries, %d endpoints, +%d -%d in %dms",
		res.meta.Countries, res.meta.Endpoints, res.meta.Added, res.meta.Removed, res.meta.DurationMS)
	for _, c := range res.countries {
		hosts := make([]string, 0, len(c.Hosts))
		for _, h := range c.Hosts {
			hosts = append(hosts, h.Host)
		}
		t.Logf("  %s: %s", c.Country, strings.Join(hosts, ", "))
	}
	if res.meta.Endpoints == 0 {
		t.Fatal("no endpoints returned")
	}
	// Every configured endpoint must remain allowed even if absent from the live list.
	s.countries = res.countries
	s.hostStates = res.hostStates
	s.catalogMeta = res.meta
	s.rebuildHostMapsLocked()
	for _, sl := range s.slots {
		if !s.allowed[sl.currentServer()] {
			t.Errorf("configured server %s lost allowed status", sl.currentServer())
		}
	}
}
