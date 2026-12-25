package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bclswl0827/govpn"
	"github.com/bclswl0827/govpn/protocols/openvpn"
)

//go:embed index.html countries.json
var webFS embed.FS

const caPEM = `-----BEGIN CERTIFICATE-----
MIIFQjCCAyqgAwIBAgIIUfxepT+rr8owDQYJKoZIhvcNAQEMBQAwPzELMAkGA1UE
BhMCS1kxEzARBgNVBAoTCkZhc3Rlc3RWUE4xGzAZBgNVBAMTEkZhc3Rlc3RWUE4g
Um9vdCBDQTAeFw0xNzA5MTYwMDAxNDZaFw0yNzA5MTQwMDAxNDZaMD8xCzAJBgNV
BAYTAktZMRMwEQYDVQQKEwpGYXN0ZXN0VlBOMRswGQYDVQQDExJGYXN0ZXN0VlBO
IFJvb3QgQ0EwggIiMA0GCSqGSIb3DQEBAQUAA4ICDwAwggIKAoICAQC1Xj+WfPTo
zFynFqc+c3CVrggIllaXEl5bY5VgFynXkqCTM6lSrfC4pNjGXUbqWe6RnGJbM4/6
kUn+lQDjFSQV1rzP2eDS8+r5+X2WXh4AoeNRUWhvSG+HiHD/B2EFK+Nd5BRSdUjp
KWAtsCmT2bBt7nT0jN1OdeNrLJeyF8siAqv/oQzKznF9aIe/N01b2M8ZOFTzoXi2
fZAckgGWui8NB/lzkVIJqSkAPRL8qiJLuRCPVOX1PFD8vV//R8/QumtfbcYBMo6v
Ck2HmWdrh5OQHPxb3KJtbtG+Z1j8x6HGEAe17djYepBiRMyCEQvYgfD6tvFylc4I
quhqE9yaP60PJod5TxpWnRQ6HIGSeBm+S+rYSMalTZ8+pUqOOA+IQCYpfpx6EKIJ
L/VsW2C7cXdvudxDhXPI5lR/QidCb9Ohq3WkfxXaYwzrngdg2avmNqId9R4KESuM
9GoHW0dszfyBCh5wYfeaffMElfDam3B92NUwyhZwtIiv623WVXY9PPz+EDjSJsIA
u2Vi1vdJyA4nD4k9Lwmx/1zTc/UaYVLsiBqL2WdfvFTeoWoV+dNxQXSEPhB8gwi8
x4O4lZW0cwVy/6fa8KMY8gZbcbSTr7U5bRERfW8l+jY+mYKQ/M/ccgpxaHiw1/+4
LWfbJQ7VhJJrTyN0C36FQzY1URkSXg+53wIDAQABo0IwQDAPBgNVHRMBAf8EBTAD
AQH/MA4GA1UdDwEB/wQEAwIBBjAdBgNVHQ4EFgQUmVEL4x6xdCqiqu2OBLs27EA8
xGYwDQYJKoZIhvcNAQEMBQADggIBABCpITvO1+R4T9v2+onHiFxU5JjtCZ0zkXqR
CMp/Z0UIYbeo1p07pZCPAUjBfGPCkAaR++OiG9sysALdJf8Y6HQKcyuAcWUqQnaI
hoZ2JcAP7EKq7uCqsMhcYZD/j3O/3RPtSW5UOx6ItDU+Ua0t9Edho9whNw0VQXmo
1JjYoP3FzPjuKoDWTSO1q5eYlZfwcTcs55O2shNkFafPg/6cCm5j6v9nyHrM3sk4
LjkrBPUXVx2m/aoz219t8O9Ha9/CdMKXsPO/8gTUzpgnzSgPnGnBmi5xr1nspVN8
X4E2f3D+DKqBim3YgslD68NcuFQvJ0/BxZzWVbrr+QXoyzaiCgXuogpIDc2bB6oR
XqFnHNz36d4QJmJdWdSaijiS/peQ6EOPgOZ1GuObLWlDCBZLNeQ+N6QaiJxVO4XU
j/s22i1IRtwdz84TRHrbWiIpEymsqmb/Ep5r4xV5d6+791axclfOTH7tQrY/SbPt
TJI4OEgNekI8YfadQifpelF82MsFFEZuaQn0lj+fvLGtE/zKh3OdLTxRc5TAgBB+
0T81+JQosygNr2aFFG0hxar1eyw/gLeG8H+7Ie50pyPvXO4OgB6Key8rSExpilQX
lvAT1qX0qS3/K1i/9QkSE9ftIPT6vtwLV2sVQzfyanI4IZgWC6ryhvNLsRn0NFnQ
clor0+aq
-----END CERTIFICATE-----`

const tlsAuthKey = `-----BEGIN OpenVPN Static key V1-----
697fe793b32cb5091d30f2326d5d124a
9412e93d0a44ef7361395d76528fcbfc
82c3859dccea70a93cfa8fae409709bf
f75f844cf5ff0c237f426d0c20969233
db0e706edb6bdf195ec3dc11b3f76bc8
07a77e74662d9a800c8cd1144ebb67b7
f0d3f1281d1baf522bfe03b7c3f963b1
364fc0769400e413b61ca7b43ab19fac
9e0f77e41efd4bda7fd77b1de2d7d785
5cbbe3e620cecceac72c21a825b243e6
51f44d90e290e09c3ad650de8fca99c8
58bc7caad584bc69b11e5c9fd9381c69
c505ec487a65912c672d83ed0113b5a7
4ddfbd3ab33b3683cec593557520a72c
4d6cce46111f56f3396cc3ce7183edce
553c68ea0796cf6c4375fad00aaa2a42
-----END OpenVPN Static key V1-----`

type ServerConfig struct {
	Listen    string       `json:"listen"`
	VPNUser   string       `json:"vpn_user"`
	VPNPass   string       `json:"vpn_pass"`
	AnyUser   string       `json:"any_user"`
	AnyPass   string       `json:"any_pass"`
	AdminPass string       `json:"admin_pass"`
	AdminHost string       `json:"admin_host"`
	Slots     []SlotConfig `json:"slots"`
}

type SlotConfig struct {
	Name   string `json:"name"`
	Server string `json:"server"`
	User   string `json:"user"`
	Pass   string `json:"pass"`
}

type CatalogHost struct {
	Host string `json:"host"`
	City string `json:"city"`
}

type CatalogCountry struct {
	Country string        `json:"country"`
	Hosts   []CatalogHost `json:"hosts"`
}

type CatalogFile struct {
	Countries []CatalogCountry `json:"countries"`
}

type hostMeta struct {
	Country string
	City    string
}

type Slot struct {
	cfg     SlotConfig
	vpnUser string
	vpnPass string
	logger  *log.Logger

	mu      sync.RWMutex
	session *govpn.Session

	serverMu sync.RWMutex
	server   string
	wake     chan struct{}

	// Telemetry (exit IP / latency) and reconnect bookkeeping, filled by probeSlot.
	telMu      sync.RWMutex
	gen        uint64
	exitIP     string
	latencyMS  int
	checkedAt  time.Time
	lastChange time.Time
	probing    bool

	onConnect func(*Slot)
}

func (s *Slot) currentGen() uint64 {
	s.telMu.RLock()
	defer s.telMu.RUnlock()
	return s.gen
}

// newSlot builds a slot with its reconnect callback wired in from the start.
func newSlot(sc SlotConfig, vpnUser, vpnPass string, logger *log.Logger, onConnect func(*Slot)) *Slot {
	sl := &Slot{
		cfg: sc, vpnUser: vpnUser, vpnPass: vpnPass, logger: logger,
		server: sc.Server, wake: make(chan struct{}, 1),
	}
	sl.onConnect = onConnect
	return sl
}

// markChange clears stale telemetry whenever the tunnel is asked to reconnect.
func (s *Slot) markChange() {
	s.telMu.Lock()
	s.gen++
	s.exitIP = ""
	s.latencyMS = 0
	s.checkedAt = time.Time{}
	s.telMu.Unlock()
}

func (s *Slot) markConnected() {
	s.telMu.Lock()
	s.lastChange = time.Now()
	s.exitIP = ""
	s.latencyMS = 0
	s.checkedAt = time.Time{}
	s.telMu.Unlock()
}

func (s *Slot) clearProbe() {
	s.telMu.Lock()
	s.exitIP = ""
	s.latencyMS = 0
	s.checkedAt = time.Time{}
	s.telMu.Unlock()
}

func (s *Slot) telemetry() (string, int, time.Time, time.Time) {
	s.telMu.RLock()
	defer s.telMu.RUnlock()
	return s.exitIP, s.latencyMS, s.checkedAt, s.lastChange
}

func (s *Slot) beginProbe() (uint64, bool) {
	s.telMu.Lock()
	defer s.telMu.Unlock()
	if s.probing {
		return 0, false
	}
	s.probing = true
	return s.gen, true
}

func (s *Slot) endProbe() {
	s.telMu.Lock()
	s.probing = false
	s.telMu.Unlock()
}

func (s *Slot) isProbing() bool {
	s.telMu.RLock()
	defer s.telMu.RUnlock()
	return s.probing
}

// setProbe stores the result only when the tunnel generation has not changed.
func (s *Slot) setProbe(gen uint64, ip string, ms int) bool {
	s.telMu.Lock()
	defer s.telMu.Unlock()
	if s.gen != gen {
		return false
	}
	s.exitIP = ip
	s.latencyMS = ms
	s.checkedAt = time.Now()
	return true
}

func (s *Slot) currentServer() string {
	s.serverMu.RLock()
	defer s.serverMu.RUnlock()
	return s.server
}

func (s *Slot) setServer(server string) {
	s.serverMu.Lock()
	s.server = server
	s.serverMu.Unlock()
	s.markChange()
	if sess := s.get(); sess != nil {
		_ = sess.Close()
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Slot) get() *govpn.Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.session
}

func (s *Slot) set(sess *govpn.Session) {
	s.mu.Lock()
	s.session = sess
	s.mu.Unlock()
}

func (s *Slot) Dial(ctx context.Context, network, address string) (net.Conn, error) {
	sess := s.get()
	if sess == nil {
		return nil, errors.New("vpn slot is not connected")
	}
	return sess.DialContext(ctx, network, address)
}

func (s *Slot) run() {
	backoff := 3 * time.Second
	for {
		server := s.currentServer()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		session, err := openvpn.NewClient(openvpn.Config{
			Remote: server, Port: 4443, Protocol: "tcp",
			CA: []byte(caPEM), TLSAuth: []byte(tlsAuthKey), KeyDirection: 1, KeyDirectionSet: true,
			Cipher: "AES-256-CBC", Auth: "SHA256", RemoteCertTLS: "server",
			Username: s.vpnUser, Password: s.vpnPass, Compression: "lzo", MTU: 1500,
		}).Start(ctx)
		cancel()
		if err != nil {
			s.logger.Printf("slot %-7s (%s) connect failed: %v", s.cfg.Name, server, err)
			wait := backoff
			select {
			case <-s.wake:
				backoff = 3 * time.Second
			case <-time.After(wait):
				backoff *= 2
				if backoff > 60*time.Second {
					backoff = 60 * time.Second
				}
			}
			continue
		}
		backoff = 3 * time.Second
		s.markConnected()
		s.set(session)
		s.logger.Printf("slot %-7s (%s) connected, tunnel=%v", s.cfg.Name, server, session.Addresses())
		if s.onConnect != nil {
			go s.onConnect(s)
		}
		err = session.Wait(context.Background())
		s.set(nil)
		s.clearProbe()
		_ = session.Close()
		s.logger.Printf("slot %-7s (%s) disconnected: %v; reconnecting", s.cfg.Name, s.currentServer(), err)
		select {
		case <-s.wake:
		case <-time.After(3 * time.Second):
		}
	}
}

type authEntry struct {
	pass string
	slot *Slot
	any  bool
}

type Activity struct {
	ID     int64  `json:"id"`
	Type   string `json:"type"`
	Time   int64  `json:"time"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Tone   string `json:"tone"`
	Icon   string `json:"icon"`
}

type probeResult struct {
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	ExitIP    string `json:"exit_ip"`
	LatencyMS int    `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type ProxyServer struct {
	cfg        ServerConfig
	configPath string
	slots      []*Slot
	users      map[string]authEntry
	rr         atomic.Uint64
	log        *log.Logger

	countries []CatalogCountry
	hostInfo  map[string]hostMeta
	allowed   map[string]bool

	catMu          sync.RWMutex
	catalogPath    string
	catalogMeta    catalogMeta
	hostStates     map[string]hostProbeState
	catalogBusy    bool
	catalogLastTry time.Time
	seedCity       map[string]string
	seedCountry    map[string]string

	saveMu sync.Mutex

	passMu sync.RWMutex

	adminMu       sync.Mutex
	adminSessions map[string]time.Time

	loginMu    sync.Mutex
	loginFails map[string][]time.Time

	actMu        sync.Mutex
	activities   []Activity
	actSeq       int64
	activityPath string

	tlsConfig *tls.Config
}

func NewProxyServer(cfg ServerConfig, configPath string, logger *log.Logger) *ProxyServer {
	s := &ProxyServer{
		cfg: cfg, configPath: configPath, users: make(map[string]authEntry),
		log: logger, hostInfo: make(map[string]hostMeta), allowed: make(map[string]bool),
		adminSessions: make(map[string]time.Time), loginFails: make(map[string][]time.Time),
		activityPath: filepath.Join(filepath.Dir(configPath), "activity.json"),
	}
	if raw, err := os.ReadFile(s.activityPath); err == nil {
		raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
		var saved []Activity
		if json.Unmarshal(raw, &saved) == nil {
			if len(saved) > 200 {
				saved = saved[:200]
			}
			s.activities = saved
			for _, a := range saved {
				if a.ID > s.actSeq {
					s.actSeq = a.ID
				}
			}
		}
	}
	raw, err := webFS.ReadFile("countries.json")
	var seedCountries []CatalogCountry
	if err == nil {
		var cat CatalogFile
		if json.Unmarshal(raw, &cat) == nil {
			seedCountries = cat.Countries
		}
	}
	normalizedUsers := false
	for _, sc := range cfg.Slots {
		legacyUser := sc.User
		cleanUser := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(sc.User), " ", ""))
		if cleanUser != "" && cleanUser != sc.User {
			sc.User = cleanUser
			normalizedUsers = true
		}
		slot := newSlot(sc, cfg.VPNUser, cfg.VPNPass, logger, func(sl *Slot) { s.probeSlot(sl) })
		s.slots = append(s.slots, slot)
		if sc.User != "" {
			s.users[sc.User] = authEntry{pass: sc.Pass, slot: slot}
		}
		// Keep old URLs working: "Proxy 1" (with space) and the slot display name
		// stay valid aliases after usernames are normalized to "proxy1" etc.
		for _, alias := range []string{legacyUser, sc.Name} {
			alias = strings.TrimSpace(alias)
			if alias != "" && alias != sc.User {
				if _, exists := s.users[alias]; !exists {
					s.users[alias] = authEntry{pass: sc.Pass, slot: slot}
				}
			}
		}
	}
	s.initCatalog(seedCountries)
	if cfg.AnyUser != "" {
		s.users[cfg.AnyUser] = authEntry{pass: cfg.AnyPass, any: true}
	}
	if normalizedUsers {
		s.saveMu.Lock()
		if err := s.saveConfigLocked(); err != nil {
			logger.Printf("persist normalized usernames: %v", err)
		}
		s.saveMu.Unlock()
	}
	host := cfg.AdminHost
	if host == "" {
		host = "localhost"
	}
	if tlsCfg, err := makeSelfSignedTLS(host); err != nil {
		logger.Printf("TLS admin certificate: %v", err)
	} else {
		s.tlsConfig = tlsCfg
	}
	return s
}

func makeSelfSignedTLS(host string) (*tls.Config, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	ipAddrs := []net.IP{net.ParseIP("127.0.0.1")}
	if hostIP := net.ParseIP(host); hostIP != nil {
		ipAddrs = append(ipAddrs, hostIP)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: host},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{host, "localhost"},
		IPAddresses:           ipAddrs,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}

func (s *ProxyServer) Start() {
	for _, slot := range s.slots {
		go slot.run()
		time.Sleep(250 * time.Millisecond)
	}
	go s.telemetryLoop()
	go s.catalogLoop()
	ln, err := net.Listen("tcp", s.cfg.Listen)
	if err != nil {
		s.log.Fatalf("listen %s: %v", s.cfg.Listen, err)
	}
	s.log.Printf("public proxy + admin UI listening on %s (%d slots)", ln.Addr(), len(s.slots))
	for {
		c, err := ln.Accept()
		if err != nil {
			s.log.Printf("accept: %v", err)
			continue
		}
		go func() {
			defer func() {
				if r := recover(); r != nil {
					s.log.Printf("panic serving %s: %v", c.RemoteAddr(), r)
					_ = c.Close()
				}
			}()
			s.handleConn(c)
		}()
	}
}

func equalSecret(a, b string) bool {
	if len(a) != len(b) || a == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *ProxyServer) authenticate(user, pass string) (*Slot, bool) {
	entry, ok := s.users[user]
	if !ok || !equalSecret(entry.pass, pass) {
		return nil, false
	}
	if entry.any {
		return s.pickAny(), true
	}
	return entry.slot, true
}

func (s *ProxyServer) pickAny() *Slot {
	n := len(s.slots)
	if n == 0 {
		return nil
	}
	start := int(s.rr.Add(1)-1) % n
	for i := 0; i < n; i++ {
		sl := s.slots[(start+i)%n]
		if sl.get() != nil {
			return sl
		}
	}
	return s.slots[start]
}

// ---------------------------------------------------------------------------
// Telemetry: exit IP + latency measured through each slot's own tunnel
// ---------------------------------------------------------------------------

var probeTargets = []struct{ Host, Path string }{
	{"api.ipify.org", "/"},
	{"ipv4.icanhazip.com", "/"},
	{"ifconfig.me", "/ip"},
}

func (s *ProxyServer) telemetryLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		for _, sl := range s.slots {
			if sl.get() == nil {
				continue
			}
			_, _, checkedAt, _ := sl.telemetry()
			if !checkedAt.IsZero() && time.Since(checkedAt) < 20*time.Second {
				continue
			}
			go s.probeSlot(sl)
		}
	}
}

func (s *ProxyServer) probeSlot(sl *Slot) probeResult {
	res := probeResult{Name: sl.cfg.Name}
	gen, ok := sl.beginProbe()
	if !ok {
		// Another probe is already running; wait briefly for its result.
		deadline := time.Now().Add(9 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(150 * time.Millisecond)
			if !sl.isProbing() {
				break
			}
		}
		ip, ms, checkedAt, _ := sl.telemetry()
		if sl.get() != nil && ip != "" && time.Since(checkedAt) < 10*time.Second {
			res.OK, res.ExitIP, res.LatencyMS = true, ip, ms
		} else {
			res.Error = "đang kiểm tra"
		}
		return res
	}
	defer sl.endProbe()

	if sl.get() == nil {
		res.Error = "proxy chưa kết nối"
		return res
	}
	deadline := time.Now().Add(8 * time.Second)
	var lastErr error
	for _, tgt := range probeTargets {
		if time.Now().After(deadline) {
			break
		}
		ip, ms, err := s.probeOnce(sl, tgt.Host, tgt.Path, deadline)
		if err != nil {
			lastErr = err
			continue
		}
		if !sl.setProbe(gen, ip, ms) {
			res.Error = "đã kết nối lại"
			return res
		}
		res.OK, res.ExitIP, res.LatencyMS = true, ip, ms
		return res
	}
	if lastErr != nil {
		res.Error = lastErr.Error()
	} else {
		res.Error = "không đo được IP đầu ra"
	}
	return res
}

func (s *ProxyServer) probeOnce(sl *Slot, host, path string, deadline time.Time) (string, int, error) {
	start := time.Now()
	remain := time.Until(deadline)
	if remain <= 0 {
		return "", 0, errors.New("hết thời gian")
	}
	ctx, cancel := context.WithTimeout(context.Background(), remain)
	defer cancel()
	conn, err := sl.Dial(ctx, "tcp", net.JoinHostPort(host, "80"))
	if err != nil {
		return "", 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(deadline)
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: ZimiProxyProbe/1.0\r\nAccept: text/plain\r\nConnection: close\r\n\r\n", path, host)
	if _, err := io.WriteString(conn, req); err != nil {
		return "", 0, err
	}
	br := bufio.NewReader(io.LimitReader(conn, 8192))
	status, err := br.ReadString('\n')
	if err != nil {
		return "", 0, err
	}
	if !strings.Contains(status, " 200") {
		return "", 0, fmt.Errorf("http %s", strings.TrimSpace(status))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return "", 0, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	body, err := io.ReadAll(io.LimitReader(br, 256))
	if err != nil && len(body) == 0 {
		return "", 0, err
	}
	ip := strings.TrimSpace(string(body))
	if net.ParseIP(ip) == nil || strings.ContainsAny(ip, "\r\n <>") {
		return "", 0, fmt.Errorf("phản hồi không hợp lệ")
	}
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ip, ms, nil
}

func (s *ProxyServer) addActivity(a Activity) {
	if a.Time == 0 {
		a.Time = time.Now().Unix()
	}
	s.actMu.Lock()
	s.actSeq++
	a.ID = s.actSeq
	s.activities = append([]Activity{a}, s.activities...)
	if len(s.activities) > 200 {
		s.activities = s.activities[:200]
	}
	snapshot := append([]Activity(nil), s.activities...)
	s.actMu.Unlock()

	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return
	}
	tmp := s.activityPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, s.activityPath)
	}
}

func (s *ProxyServer) activitySnapshot() []Activity {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	out := append([]Activity(nil), s.activities...)
	if out == nil {
		out = []Activity{}
	}
	return out
}

func (s *ProxyServer) adminPass() string {
	s.passMu.RLock()
	defer s.passMu.RUnlock()
	return s.cfg.AdminPass
}

type bufferedConn struct {
	net.Conn
	r io.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func (s *ProxyServer) handleConn(c net.Conn) {
	br := bufio.NewReader(c)
	_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
	first, err := br.Peek(1)
	if err != nil {
		_ = c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	if first[0] == 0x16 && s.tlsConfig != nil {
		// HTTPS admin UI (self-signed certificate).
		tlsConn := tls.Server(&bufferedConn{Conn: c, r: br}, s.tlsConfig)
		_ = tlsConn.SetDeadline(time.Now().Add(10 * time.Second))
		if err := tlsConn.Handshake(); err != nil {
			_ = tlsConn.Close()
			return
		}
		_ = tlsConn.SetDeadline(time.Time{})
		tlsBr := bufio.NewReader(tlsConn)
		if _, err := tlsBr.Peek(1); err != nil {
			_ = tlsConn.Close()
			return
		}
		s.handleHTTP(tlsConn, tlsBr)
		_ = tlsConn.Close()
		return
	}
	if first[0] == 0x05 {
		s.handleSOCKS5(c, br)
	} else {
		s.handleHTTP(c, br)
	}
	_ = c.Close()
}

func (s *ProxyServer) dialSlot(slot *Slot, target string) (net.Conn, error) {
	if slot == nil {
		return nil, errors.New("no proxy slot available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return slot.Dial(ctx, "tcp", target)
}

func tunnel(client net.Conn, br *bufio.Reader, upstream net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(upstream, br)
		_ = upstream.Close()
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
	}()
	wg.Wait()
}

func (s *ProxyServer) handleSOCKS5(c net.Conn, br *bufio.Reader) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil || head[0] != 0x05 {
		return
	}
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	hasUserPass := false
	for _, m := range methods {
		if m == 0x02 {
			hasUserPass = true
		}
	}
	if !hasUserPass {
		_, _ = c.Write([]byte{0x05, 0xFF})
		return
	}
	_, _ = c.Write([]byte{0x05, 0x02})
	authHead := make([]byte, 2)
	if _, err := io.ReadFull(br, authHead); err != nil || authHead[0] != 0x01 {
		return
	}
	userBytes := make([]byte, int(authHead[1]))
	if _, err := io.ReadFull(br, userBytes); err != nil {
		return
	}
	plen := make([]byte, 1)
	if _, err := io.ReadFull(br, plen); err != nil {
		return
	}
	passBytes := make([]byte, int(plen[0]))
	if _, err := io.ReadFull(br, passBytes); err != nil {
		return
	}
	slot, ok := s.authenticate(string(userBytes), string(passBytes))
	if !ok {
		_, _ = c.Write([]byte{0x01, 0x01})
		return
	}
	_, _ = c.Write([]byte{0x01, 0x00})

	reqHead := make([]byte, 4)
	if _, err := io.ReadFull(br, reqHead); err != nil || reqHead[0] != 0x05 {
		return
	}
	if reqHead[1] != 0x01 {
		_, _ = c.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch reqHead[3] {
	case 0x01:
		b := make([]byte, 4)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	case 0x03:
		l := make([]byte, 1)
		if _, err := io.ReadFull(br, l); err != nil {
			return
		}
		b := make([]byte, int(l[0]))
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = string(b)
	case 0x04:
		b := make([]byte, 16)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	default:
		_, _ = c.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	portBytes := make([]byte, 2)
	if _, err := io.ReadFull(br, portBytes); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBytes)
	target := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	up, err := s.dialSlot(slot, target)
	if err != nil {
		s.log.Printf("socks %s -> %s failed: %v", slotLabel(slot), target, err)
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	_ = c.SetDeadline(time.Time{})
	tunnel(c, br, up)
}

func slotLabel(slot *Slot) string {
	if slot == nil {
		return "none"
	}
	return slot.cfg.Name
}

func parseProxyAuth(header string) (string, string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Basic") {
		return "", "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", false
	}
	user, pass, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return "", "", false
	}
	return user, pass, true
}

func (s *ProxyServer) handleHTTP(c net.Conn, br *bufio.Reader) {
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	// Direct browser requests (not proxy requests) are handled by the admin web UI.
	if !req.URL.IsAbs() && req.Method != http.MethodConnect {
		s.handleWeb(c, req)
		return
	}
	user, pass, ok := parseProxyAuth(req.Header.Get("Proxy-Authorization"))
	var slot *Slot
	if ok {
		slot, ok = s.authenticate(user, pass)
	}
	if !ok {
		s.log.Printf("http auth failed from %s", c.RemoteAddr())
		_, _ = c.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm=\"zimiproxy\"\r\nContent-Length: 0\r\nProxy-Connection: close\r\nConnection: close\r\n\r\n"))
		return
	}
	if req.Method == http.MethodConnect {
		target := req.Host
		if target == "" && req.URL != nil {
			target = req.URL.Host
		}
		if _, _, err := net.SplitHostPort(target); err != nil {
			target = net.JoinHostPort(strings.Trim(target, "[]"), "443")
		}
		up, err := s.dialSlot(slot, target)
		if err != nil {
			s.log.Printf("http CONNECT %s -> %s failed: %v", slotLabel(slot), target, err)
			_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
			return
		}
		defer up.Close()
		s.log.Printf("http CONNECT %s -> %s ok", slotLabel(slot), target)
		_, _ = c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		_ = c.SetDeadline(time.Time{})
		tunnel(c, br, up)
		return
	}

	targetHost := req.Host
	if req.URL != nil && req.URL.Host != "" {
		targetHost = req.URL.Host
	}
	targetHost = strings.TrimSpace(targetHost)
	if targetHost == "" {
		_, _ = c.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return
	}
	target := targetHost
	if _, _, err := net.SplitHostPort(target); err != nil {
		target = net.JoinHostPort(strings.Trim(target, "[]"), "80")
	}
	up, err := s.dialSlot(slot, target)
	if err != nil {
		s.log.Printf("http %s -> %s failed: %v", slotLabel(slot), target, err)
		_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return
	}
	defer up.Close()
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Proxy-Connection")
	req.RequestURI = ""
	req.Close = true
	if req.Host == "" {
		req.Host = targetHost
	}
	if err := req.Write(up); err != nil {
		s.log.Printf("http write %s -> %s failed: %v", slotLabel(slot), target, err)
		_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
		return
	}
	_ = c.SetDeadline(time.Time{})
	n, err := io.Copy(c, up)
	s.log.Printf("http done %s -> %s copied=%d err=%v", slotLabel(slot), target, n, err)
}

// ---------------------------------------------------------------------------
// Admin web UI / API (same public port, direct browser requests only)
// ---------------------------------------------------------------------------

type slotState struct {
	Name       string `json:"name"`
	User       string `json:"user"`
	Pass       string `json:"pass"`
	Server     string `json:"server"`
	Country    string `json:"country"`
	City       string `json:"city"`
	Connected  bool   `json:"connected"`
	ExitIP     string `json:"exit_ip"`
	LatencyMS  int    `json:"latency_ms"`
	LastChange int64  `json:"last_change"`
	CheckedAt  int64  `json:"checked_at"`
}

type anyState struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

type stateResponse struct {
	Slots     []slotState      `json:"slots"`
	Any       anyState         `json:"any"`
	Countries []CatalogCountry `json:"countries"`
	Catalog   catalogMeta      `json:"catalog"`
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func writeWebJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func gracefulClose(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
	_ = c.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	_, _ = io.Copy(io.Discard, c)
}

func (s *ProxyServer) handleWeb(c net.Conn, req *http.Request) {
	w := newBufferedWeb()
	defer gracefulClose(c)
	defer w.writeTo(c)
	path := req.URL.Path
	switch {
	case path == "/" || path == "/index.html":
		page, err := webFS.ReadFile("index.html")
		if err != nil {
			http.Error(w, "page missing", http.StatusInternalServerError)
			return
		}
		w.serveHTML(page)
	case path == "/favicon.ico":
		w.noContent()
	case path == "/api/login":
		s.handleLogin(w, req)
	case path == "/api/logout":
		s.handleLogout(w, req)
	case path == "/api/ping":
		if req.Method != http.MethodGet {
			writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "zimiproxy", "version": "1.1.0"})
	case path == "/api/activity":
		if req.Method != http.MethodGet {
			writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if !s.isAdmin(req) {
			writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		writeWebJSON(w, http.StatusOK, map[string]any{"activities": s.activitySnapshot()})
	case path == "/api/probe":
		s.handleProbe(w, req)
	case path == "/api/password":
		s.handlePassword(w, req)
	case path == "/api/catalog/refresh":
		s.handleCatalogRefresh(w, req)
	case path == "/api/slots":
		s.handleSlotsBatch(w, req)
	case path == "/api/state":
		if req.Method != http.MethodGet {
			writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if !s.isAdmin(req) {
			writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		writeWebJSON(w, http.StatusOK, s.snapshot())
	case path == "/api/slot":
		if req.Method != http.MethodPost {
			writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if !s.isAdmin(req) || req.Header.Get("X-Zimi-Admin") != "1" {
			writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		var body struct {
			Name   string `json:"name"`
			Server string `json:"server"`
		}
		if err := json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(&body); err != nil {
			writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		if err := s.applySlotChanges([]slotChange{{Name: strings.TrimSpace(body.Name), Server: strings.TrimSpace(body.Server)}}); err != nil {
			writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeWebJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeWebJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// bufferedWeb buffers an admin response so headers can be written before the body.
type bufferedWeb struct {
	header http.Header
	status int
	body   []byte
}

func newBufferedWeb() *bufferedWeb {
	return &bufferedWeb{header: make(http.Header), status: http.StatusOK}
}
func (b *bufferedWeb) Header() http.Header         { return b.header }
func (b *bufferedWeb) WriteHeader(status int)      { b.status = status }
func (b *bufferedWeb) Write(p []byte) (int, error) { b.body = append(b.body, p...); return len(p), nil }
func (b *bufferedWeb) serveHTML(page []byte) {
	b.header.Set("Content-Type", "text/html; charset=utf-8")
	b.header.Set("Cache-Control", "no-store")
	b.status = http.StatusOK
	b.body = append(b.body, page...)
}
func (b *bufferedWeb) noContent() {
	b.status = http.StatusNoContent
}
func (b *bufferedWeb) writeTo(c net.Conn) {
	if b.header.Get("Content-Type") == "" {
		b.header.Set("Content-Type", "text/plain; charset=utf-8")
	}
	b.header.Set("Content-Length", fmt.Sprintf("%d", len(b.body)))
	b.header.Set("Connection", "close")
	var sb strings.Builder
	fmt.Fprintf(&sb, "HTTP/1.1 %d %s\r\n", b.status, http.StatusText(b.status))
	for k, vals := range b.header {
		for _, v := range vals {
			sb.WriteString(k + ": " + v + "\r\n")
		}
	}
	sb.WriteString("\r\n")
	_, _ = c.Write([]byte(sb.String()))
	if len(b.body) > 0 {
		_, _ = c.Write(b.body)
	}
}

func (s *ProxyServer) isAdmin(req *http.Request) bool {
	cookie, err := req.Cookie("zm_admin")
	if err != nil || cookie.Value == "" {
		return false
	}
	now := time.Now()
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	exp, ok := s.adminSessions[cookie.Value]
	if !ok || now.After(exp) {
		delete(s.adminSessions, cookie.Value)
		return false
	}
	return true
}

func (s *ProxyServer) handleLogin(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	ip := "unknown"
	if req.RemoteAddr != "" {
		if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
			ip = host
		}
	}
	now := time.Now()
	s.loginMu.Lock()
	list := s.loginFails[ip]
	kept := list[:0]
	for _, t := range list {
		if now.Sub(t) < 5*time.Minute {
			kept = append(kept, t)
		}
	}
	s.loginFails[ip] = kept
	if len(kept) >= 8 {
		s.loginMu.Unlock()
		writeWebJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Quá nhiều lần thử, vui lòng chờ vài phút"})
		return
	}
	s.loginMu.Unlock()

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 2048)).Decode(&body); err != nil {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !equalSecret(s.adminPass(), body.Password) {
		s.loginMu.Lock()
		s.loginFails[ip] = append(s.loginFails[ip], now)
		s.loginMu.Unlock()
		time.Sleep(350 * time.Millisecond)
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "Sai mật khẩu"})
		return
	}
	token := randomToken()
	s.adminMu.Lock()
	s.adminSessions[token] = now.Add(7 * 24 * time.Hour)
	s.adminMu.Unlock()
	s.loginMu.Lock()
	delete(s.loginFails, ip)
	s.loginMu.Unlock()
	detail := "Thiết bị này · TLS · ZimiProxy Manager"
	if ip != "" && ip != "unknown" {
		detail = ip + " · TLS · ZimiProxy Manager"
	}
	s.addActivity(Activity{Type: "connect", Title: "Đăng nhập quản trị", Detail: detail, Tone: "ok", Icon: "key"})
	w.Header().Set("Set-Cookie", "zm_admin="+token+"; HttpOnly; Path=/; SameSite=Strict; Max-Age=604800")
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *ProxyServer) handleLogout(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if cookie, err := req.Cookie("zm_admin"); err == nil && cookie.Value != "" {
		s.adminMu.Lock()
		delete(s.adminSessions, cookie.Value)
		s.adminMu.Unlock()
		s.addActivity(Activity{Type: "connect", Title: "Đăng xuất quản trị", Detail: "Phiên làm việc trên thiết bị đã kết thúc", Tone: "ok", Icon: "logout"})
	}
	w.Header().Set("Set-Cookie", "zm_admin=; HttpOnly; Path=/; SameSite=Strict; Max-Age=0")
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func (s *ProxyServer) snapshot() stateResponse {
	countries, meta := s.catalogSnapshot()
	resp := stateResponse{Countries: countries, Catalog: meta}
	s.catMu.RLock()
	for _, sl := range s.slots {
		server := sl.currentServer()
		meta := s.hostInfo[server]
		exitIP, latency, checkedAt, lastChange := sl.telemetry()
		resp.Slots = append(resp.Slots, slotState{
			Name: sl.cfg.Name, User: sl.cfg.User, Pass: sl.cfg.Pass, Server: server,
			Country: meta.Country, City: meta.City, Connected: sl.get() != nil,
			ExitIP: exitIP, LatencyMS: latency,
			LastChange: unixOrZero(lastChange), CheckedAt: unixOrZero(checkedAt),
		})
	}
	s.catMu.RUnlock()
	resp.Any = anyState{User: s.cfg.AnyUser, Pass: s.cfg.AnyPass}
	return resp
}

func (s *ProxyServer) handleProbe(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.isAdmin(req) || req.Header.Get("X-Zimi-Admin") != "1" {
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var body struct {
		Names []string `json:"names"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 8192)).Decode(&body); err != nil && err != io.EOF {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	wanted := make(map[string]bool)
	for _, n := range body.Names {
		wanted[strings.TrimSpace(n)] = true
	}
	var targets []*Slot
	for _, sl := range s.slots {
		if len(wanted) == 0 || wanted[sl.cfg.Name] {
			targets = append(targets, sl)
		}
	}
	results := make([]probeResult, len(targets))
	var wg sync.WaitGroup
	for i, sl := range targets {
		wg.Add(1)
		go func(i int, sl *Slot) {
			defer wg.Done()
			results[i] = s.probeSlot(sl)
		}(i, sl)
	}
	wg.Wait()
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "results": results})
}

func (s *ProxyServer) handlePassword(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.isAdmin(req) || req.Header.Get("X-Zimi-Admin") != "1" {
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(&body); err != nil {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !equalSecret(s.adminPass(), body.Current) {
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "Mật khẩu hiện tại không đúng"})
		return
	}
	newPass := strings.TrimSpace(body.New)
	if len(newPass) < 4 || len(newPass) > 128 {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "Mật khẩu mới cần từ 4 đến 128 ký tự"})
		return
	}
	s.saveMu.Lock()
	s.passMu.Lock()
	s.cfg.AdminPass = newPass
	s.passMu.Unlock()
	err := s.saveConfigLocked()
	s.saveMu.Unlock()
	if err != nil {
		writeWebJSON(w, http.StatusInternalServerError, map[string]string{"error": "không ghi được cấu hình"})
		return
	}
	s.addActivity(Activity{Type: "connect", Title: "Đổi mật khẩu quản trị", Detail: "Mật khẩu đăng nhập đã được cập nhật", Tone: "ok", Icon: "key"})
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type slotChange struct {
	Name   string `json:"name"`
	Server string `json:"server"`
}

type slotChangeInfo struct {
	Name   string
	Server string
	Old    string
}

func (s *ProxyServer) handleSlotsBatch(w *bufferedWeb, req *http.Request) {
	if req.Method != http.MethodPost {
		writeWebJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.isAdmin(req) || req.Header.Get("X-Zimi-Admin") != "1" {
		writeWebJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var body struct {
		Items []slotChange `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 16384)).Decode(&body); err != nil {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if len(body.Items) == 0 {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "không có thay đổi"})
		return
	}
	if len(body.Items) > 64 {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": "quá nhiều proxy trong một thao tác"})
		return
	}
	if err := s.applySlotChanges(body.Items); err != nil {
		writeWebJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]any{"ok": true, "applied": len(body.Items)})
}

// applySlotChanges validates and applies endpoint changes for one or more slots.
//
// Duplicate endpoints are rejected unless every slot involved is part of the
// same batch and ends up on its own distinct endpoint (this allows swapping two
// proxies). Re-sending a slot's own current endpoint is allowed and means
// "reconnect" even if an old configuration still had a duplicate.
func (s *ProxyServer) applySlotChanges(changes []slotChange) error {
	if len(changes) == 0 {
		return errors.New("không có thay đổi")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	type item struct {
		sl      *Slot
		name    string
		server  string
		old     string
		changed bool
	}
	items := make([]item, 0, len(changes))
	seen := map[string]bool{}
	for _, ch := range changes {
		name := strings.TrimSpace(ch.Name)
		server := strings.TrimSpace(ch.Server)
		if name == "" || server == "" {
			return errors.New("dữ liệu đổi vị trí không hợp lệ")
		}
		if seen[name] {
			return fmt.Errorf("proxy %s xuất hiện nhiều lần trong cùng một yêu cầu", name)
		}
		seen[name] = true
		var target *Slot
		for _, sl := range s.slots {
			if sl.cfg.Name == name {
				target = sl
				break
			}
		}
		if target == nil {
			return fmt.Errorf("không tìm thấy slot %s", name)
		}
		old := target.currentServer()
		s.catMu.RLock()
		allowed := s.allowed[server]
		s.catMu.RUnlock()
		if server != old && !allowed {
			return fmt.Errorf("endpoint %s không có trong danh sách khả dụng", server)
		}
		items = append(items, item{sl: target, name: name, server: server, old: old, changed: old != server})
	}

	// Final mapping after all changes, used to detect duplicate endpoints.
	final := make(map[string]string, len(s.slots))
	for _, sl := range s.slots {
		final[sl.cfg.Name] = sl.currentServer()
	}
	for _, it := range items {
		final[it.name] = it.server
	}
	for _, it := range items {
		if !it.changed {
			continue
		}
		var conflicts []string
		for _, sl := range s.slots {
			if sl.cfg.Name == it.name {
				continue
			}
			if final[sl.cfg.Name] == it.server {
				conflicts = append(conflicts, sl.cfg.Name)
			}
		}
		if len(conflicts) > 0 {
			return fmt.Errorf("Endpoint %s đang được %s sử dụng — hãy chọn endpoint khác", it.server, strings.Join(conflicts, ", "))
		}
	}

	// Everything validated: trigger reconnects and persist the configuration.
	for _, it := range items {
		it.sl.setServer(it.server)
	}
	if err := s.saveConfigLocked(); err != nil {
		return err
	}

	// Record activity using the endpoint metadata.
	s.catMu.RLock()
	activities := make([]Activity, 0, len(items))
	for _, it := range items {
		if it.changed {
			oldMeta := s.hostInfo[it.old]
			newMeta := s.hostInfo[it.server]
			from := oldMeta.Country
			if from == "" {
				from = it.old
			}
			to := newMeta.Country
			if to == "" {
				to = it.server
			}
			detail := from + " → " + to + " · " + it.server
			if newMeta.City != "" {
				detail += " · " + newMeta.City
			}
			activities = append(activities, Activity{Type: "change", Title: "Đổi vị trí " + it.name, Detail: detail, Tone: "accent", Icon: "pin"})
		} else {
			meta := s.hostInfo[it.server]
			detail := it.server
			if meta.City != "" {
				detail += " · " + meta.City
			}
			activities = append(activities, Activity{Type: "connect", Title: it.name + " kết nối lại", Detail: detail, Tone: "ok", Icon: "refresh"})
		}
	}
	s.catMu.RUnlock()
	for _, a := range activities {
		s.addActivity(a)
	}
	for _, it := range items {
		prefix := "reconnected"
		if it.changed {
			prefix = "changed"
		}
		s.log.Printf("slot %s -> %s (%s)", it.name, it.server, prefix)
	}
	return nil
}

// saveConfigLocked writes the current config (including runtime slot servers).
// Caller must hold s.saveMu.
func (s *ProxyServer) saveConfigLocked() error {
	cfg := s.cfg
	cfg.Slots = make([]SlotConfig, len(s.slots))
	for i, sl := range s.slots {
		sc := sl.cfg
		sc.Server = sl.currentServer()
		cfg.Slots[i] = sc
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.configPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		s.log.Printf("persist config: %v", err)
		return errors.New("không ghi được cấu hình")
	}
	if err := os.Rename(tmp, s.configPath); err != nil {
		s.log.Printf("persist config rename: %v", err)
		return errors.New("không ghi được cấu hình")
	}
	s.cfg = cfg
	return nil
}

func main() {
	configPath := flag.String("config", "/opt/zimiproxy/config.json", "path to JSON config")
	flag.Parse()
	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lmicroseconds)
	data, err := os.ReadFile(*configPath)
	if err != nil {
		logger.Fatalf("read config: %v", err)
	}
	// tolerate UTF-8 BOM from Windows editors
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	var cfg ServerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		logger.Fatalf("parse config: %v", err)
	}
	if cfg.Listen == "" {
		cfg.Listen = "0.0.0.0:26742"
	}
	proxy := NewProxyServer(cfg, *configPath, logger)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		logger.Printf("shutting down")
		os.Exit(0)
	}()
	proxy.Start()
}
