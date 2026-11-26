package agent

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

// localSOCKS5Process implements ProbeProcess by running a minimal RFC 1928 SOCKS5
// TCP forwarder on the exact loopback address written into the isolated probe config.
type localSOCKS5Process struct {
	ln     net.Listener
	done   chan struct{}
	killed atomic.Bool
	once   sync.Once
	mu     sync.Mutex
	conns  map[net.Conn]struct{}
}

func startLocalSOCKS5(addr string) (*localSOCKS5Process, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &localSOCKS5Process{
		ln:    ln,
		done:  make(chan struct{}),
		conns: make(map[net.Conn]struct{}),
	}
	go p.serve()
	return p, nil
}

func (p *localSOCKS5Process) serve() {
	defer close(p.done)
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		p.conns[c] = struct{}{}
		p.mu.Unlock()
		go func(conn net.Conn) {
			defer func() {
				p.mu.Lock()
				delete(p.conns, conn)
				p.mu.Unlock()
			}()
			handleTestSOCKS5Conn(conn)
		}(c)
	}
}

func (p *localSOCKS5Process) Kill() error {
	p.killed.Store(true)
	p.once.Do(func() {
		_ = p.ln.Close()
		p.mu.Lock()
		for c := range p.conns {
			_ = c.Close()
		}
		p.mu.Unlock()
	})
	return nil
}

func (p *localSOCKS5Process) Wait() error {
	<-p.done
	return nil
}

func handleTestSOCKS5Conn(c net.Conn) {
	defer c.Close()

	// Greeting: VER, NMETHODS, METHODS...
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if _, err := c.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	// Request: VER, CMD, RSV, ATYP
	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		return
	}
	var host string
	switch req[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(c, l[:]); err != nil {
			return
		}
		dom := make([]byte, l[0])
		if _, err := io.ReadFull(c, dom); err != nil {
			return
		}
		host = string(dom)
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBuf[:])
	target := net.JoinHostPort(host, strconv.Itoa(int(port)))

	up, err := net.DialTimeout("tcp", target, 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()

	// Success reply with 127.0.0.1:0 bound address.
	if _, err := c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0}); err != nil {
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(up, c)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(c, up)
	}()
	wg.Wait()
}

type socksProbeLauncher struct {
	mu           sync.Mutex
	lastCfgPath  string
	lastCfgDir   string
	lastCfgBytes []byte
	lastDirMode  os.FileMode
	lastFileMode os.FileMode
	lastProc     *localSOCKS5Process
}

func (l *socksProbeLauncher) Start(_ context.Context, configPath string, socksAddr string) (ProbeProcess, error) {
	dir := filepath.Dir(configPath)
	dirInfo, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	fileInfo, err := os.Stat(configPath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	proc, err := startLocalSOCKS5(socksAddr)
	if err != nil {
		return nil, err
	}

	l.mu.Lock()
	l.lastCfgPath = configPath
	l.lastCfgDir = dir
	l.lastCfgBytes = raw
	l.lastDirMode = dirInfo.Mode().Perm()
	l.lastFileMode = fileInfo.Mode().Perm()
	l.lastProc = proc
	l.mu.Unlock()
	return proc, nil
}

func TestProberIsolatedSOCKS5AndCleanup(t *testing.T) {
	// Local target HTTP server returning a valid RFC 5737 egress IP.
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ip":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("  203.0.113.42 \n"))
		case "/204":
			w.WriteHeader(http.StatusNoContent)
		case "/hang":
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	t.Cleanup(targetSrv.Close)

	launcher := &socksProbeLauncher{}
	baseTemp := t.TempDir()
	prober, err := NewProber(ProberConfig{
		Launcher:            launcher,
		DefaultProbeURL:     targetSrv.URL + "/ip",
		TempBaseDir:         baseTemp,
		AllowPrivateTargets: true,
	})
	if err != nil {
		t.Fatalf("NewProber: %v", err)
	}

	ctx := context.Background()

	// 1. Successful probe extracts egress IP, status code, RTT, and cleans up temp dir & process.
	validVLESS := json.RawMessage(`{"tag":"candidate-1","protocol":"vless","settings":{"vnext":[{"address":"203.0.113.50","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001","encryption":"none"}]}]}}`)
	resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validVLESS,
		ProbeURL:     targetSrv.URL + "/ip",
		TimeoutSec:   5,
	})
	if err != nil {
		t.Fatalf("Probe /ip: %v", err)
	}
	if !resp.OK || resp.StatusCode != http.StatusOK || resp.EgressIP != "203.0.113.42" || resp.RTTMs < 0 {
		t.Fatalf("unexpected probe response: %+v", resp)
	}

	launcher.mu.Lock()
	cfgDir := launcher.lastCfgDir
	dirMode := launcher.lastDirMode
	fileMode := launcher.lastFileMode
	rawCfg := launcher.lastCfgBytes
	proc := launcher.lastProc
	launcher.mu.Unlock()

	if dirMode != 0o700 {
		t.Fatalf("temp probe dir mode = %04o, want 0700", dirMode)
	}
	if fileMode != 0o600 {
		t.Fatalf("temp probe config mode = %04o, want 0600", fileMode)
	}
	if !proc.killed.Load() {
		t.Fatalf("temp probe process was not killed on completion")
	}
	if _, err := os.Stat(cfgDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp probe dir was not removed after probe: %s", cfgDir)
	}

	// Verify isolated config contains probe-socks inbound on 127.0.0.1 and probe-outbound tag.
	var parsedCfg map[string]any
	if err := json.Unmarshal(rawCfg, &parsedCfg); err != nil {
		t.Fatalf("parse isolated config: %v", err)
	}
	outbounds := parsedCfg["outbounds"].([]any)
	firstOut := outbounds[0].(map[string]any)
	if firstOut["tag"] != "probe-outbound" || firstOut["protocol"] != "vless" {
		t.Fatalf("unexpected isolated outbound: %+v", firstOut)
	}

	// 2. 204 No Content succeeds with empty EgressIP.
	validSOCKS := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	resp204, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validSOCKS,
		ProbeURL:     targetSrv.URL + "/204",
		TimeoutSec:   3,
	})
	if err != nil {
		t.Fatalf("Probe /204: %v", err)
	}
	if !resp204.OK || resp204.StatusCode != http.StatusNoContent || resp204.EgressIP != "" {
		t.Fatalf("unexpected 204 probe resp: %+v", resp204)
	}

	// 3. Timeout kills temp process and removes temp dir cleanly.
	respTimeout, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validSOCKS,
		ProbeURL:     targetSrv.URL + "/hang",
		TimeoutSec:   1,
	})
	if err != nil {
		t.Fatalf("Probe /hang unexpected error: %v", err)
	}
	if respTimeout.OK || respTimeout.Error == "" {
		t.Fatalf("expected timeout failure response, got %+v", respTimeout)
	}
	launcher.mu.Lock()
	hangDir := launcher.lastCfgDir
	hangProc := launcher.lastProc
	launcher.mu.Unlock()
	if !hangProc.killed.Load() {
		t.Fatalf("hanging probe process was not killed on timeout")
	}
	if _, err := os.Stat(hangDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("hanging probe temp dir was not removed on timeout")
	}
}

func TestProberValidationAndURLGuard(t *testing.T) {
	prober, err := NewProber(ProberConfig{
		Launcher:        &socksProbeLauncher{},
		DefaultProbeURL: "https://example.com/ip",
	})
	if err != nil {
		t.Fatalf("NewProber: %v", err)
	}
	ctx := context.Background()

	// Invalid outbound_json cases (including disallowed protocols, proxy chaining, and private/malformed destinations).
	for _, raw := range []string{
		``,
		`[]`,
		`{}`,
		`{"protocol":""}`,
		`{invalid`,
		`{"protocol":"freedom","settings":{}}`,
		`{"protocol":"FREEDOM","settings":{}}`,
		`{"protocol":"blackhole","settings":{}}`,
		`{"protocol":"dns","settings":{}}`,
		`{"protocol":"loopback","settings":{}}`,
		`{"protocol":"vless","Protocol":"freedom","settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless"}`,
		`{"protocol":"vless","settings":{}}`,
		`{"protocol":"vless","settings":{"vnext":[]}}`,
		`{"protocol":"vless","proxySettings":{"tag":"chain"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"chain"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","nested":[{"DialerProxy":"chain"}],"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"xhttpSettings":{"extra":{"downloadSettings":{"address":"127.0.0.1","port":10085}}}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"xhttpSettings":{"extra":{"download\u017fettings":{"address":"169.254.169.254","port":80}}}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","proxy\u017fettings":{"tag":"chain"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"certificates":[{"certificateFile":"/etc/waygate/agent.crt"}]}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"certificates":[{"keyFile":"/etc/waygate/agent.key"}]}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"certificates":[{"\u212aeyFile":"/etc/waygate/agent.key"}]}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"masterKeyLog":"/tmp/leaked.log"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"MasterKeyLog":"/tmp/leaked.log"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"tlsSettings":{"master\u212aeyLog":"/tmp/leaked.log"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"dsSettings":{"path":"/run/xray.sock"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"d\u017fSettings":{"path":"/run/xray.sock"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":"domainsocket"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":"ds"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"Network":"DOMAINSOCKET"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":"unix"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":" tcp "},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":123},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":"tcp","Network":"domainsocket"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":{"network":"tcp"},"StreamSettings":{"network":"domainsocket"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","streamSettings":"not-an-object","settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","tag":"a","Tag":"b","settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"127.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"127.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"0177.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"0x7f.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"169.254.169.254","port":80}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"10.250.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"100.64.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"::1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"fd00:db8::1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"::ffff:127.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"::ffff:0:127.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"2002:7f00:1::1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"2001:0:4136:e378::1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"localhost","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"metadata.internal","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"router.home.arpa","port":443}]}}`,
		`{"protocol":"vless","Settings":{"Vnext":[{"Address":"127.0.0.1","port":443}]}}`,
		`{"protocol":"vless","settings":{"vnext":[{"address":"203.0.113.10","port":443},{"address":"127.0.0.1","port":443}]}}`,
		`{"protocol":"vmess","settings":{"vnext":[{"address":"172.28.240.2","port":443}]}}`,
		`{"protocol":"trojan","settings":{"servers":[{"address":"127.0.0.1","port":443}]}}`,
		`{"protocol":"shadowsocks","settings":{"servers":[{"address":"192.168.1.1","port":8388}]}}`,
		`{"protocol":"socks","settings":{"servers":[{"address":"169.254.169.254","port":1080}]}}`,
		`{"protocol":"http","settings":{"servers":[{"address":"localhost","port":8080}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"127.0.0.1:51820"}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"[::1]:51820"}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"10.250.0.1:51820"}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"localhost:51820"}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"203.0.113.50:+51820"}]}}`,
		`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"203.0.113.50:051820"}]}}`,
	} {
		_, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(raw),
			ProbeURL:     "https://example.com/ip",
			TimeoutSec:   2,
		})
		if !errors.Is(err, ErrInvalidProbeRequest) {
			t.Fatalf("outbound %q should fail with ErrInvalidProbeRequest, got %v", raw, err)
		}
	}

	// All 7 allowlisted proxy protocols with public destinations pass parseAndValidateOutboundJSON.
	validOutbounds := []string{
		`{"protocol":"vless","settings":{"vnext":[{"address":"203.0.113.50","port":443}]}}`,
		`{"protocol":"vmess","settings":{"vnext":[{"address":"proxy.example.com","port":443}]}}`,
		`{"protocol":"trojan","settings":{"servers":[{"address":"2001:db8::50","port":443}]}}`,
		`{"protocol":"shadowsocks","settings":{"servers":[{"address":"198.51.100.10","port":8388}]}}`,
		`{"protocol":"socks","settings":{"servers":[{"address":"192.0.2.10","port":1080}]}}`,
		`{"protocol":"http","settings":{"servers":[{"address":"proxy.example.com","port":8080}]}}`,
		`{"protocol":"wireguard","settings":{"address":["10.250.0.2/32","fd00:db8::2/128"],"peers":[{"endpoint":"203.0.113.50:51820"}]}}`,
		`{"protocol":"wireguard","settings":{"address":["10.250.0.2/32"],"peers":[{"endpoint":"[2001:db8::50]:51820"}]}}`,
	}
	for _, raw := range validOutbounds {
		if _, err := parseAndValidateOutboundJSON(json.RawMessage(raw), false); err != nil {
			t.Fatalf("valid outbound %q unexpectedly failed: %v", raw, err)
		}
	}

	// All 11 allowlisted streamSettings.network transports (plus empty string) pass validation.
	for _, netName := range []string{"", "tcp", "raw", "ws", "grpc", "xhttp", "splithttp", "http", "h2", "httpupgrade", "kcp", "quic", "XHTTP"} {
		raw := `{"protocol":"vless","streamSettings":{"network":"` + netName + `"},"settings":{"vnext":[{"address":"203.0.113.50","port":443}]}}`
		if _, err := parseAndValidateOutboundJSON(json.RawMessage(raw), false); err != nil {
			t.Fatalf("allowlisted streamSettings.network %q unexpectedly failed: %v", netName, err)
		}
	}

	// Invalid timeout_sec cases (using a valid public outbound so timeout check is actually exercised).
	for _, badTimeout := range []int{-1, 11, 60} {
		_, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
			ProbeURL:     "https://example.com/ip",
			TimeoutSec:   badTimeout,
		})
		if !errors.Is(err, ErrInvalidProbeRequest) {
			t.Fatalf("timeout %d should fail with ErrInvalidProbeRequest, got %v", badTimeout, err)
		}
	}

	// Disallowed probe URLs (SSRF/private/loopback/non-canonical IPv4/SIIT/6to4/Teredo/strict ports/reserved/non-HTTP).
	badURLs := []string{
		"ftp://example.com/ip",
		"file:///etc/passwd",
		"http://user:pass@example.com/ip",
		"http://127.0.0.1/ip",
		"http://127.1/ip",
		"http://0177.0.0.1/ip",
		"http://0x7f.0.0.1/ip",
		"http://0x7f.0x0.0x0.0x1/ip",
		"http://[::1]/ip",
		"http://[::127.0.0.1]/ip",
		"http://[::ffff:0:127.0.0.1]/ip",
		"http://[::ffff:0:203.0.113.1]/ip",
		"http://[2002:7f00:1::1]/ip",
		"http://[2001:0:4136:e378::1]/ip",
		"http://[fec0::1]/ip",
		"http://192.0.0.1/ip",
		"http://192.88.99.1/ip",
		"http://198.18.0.1/ip",
		"http://10.250.0.1/ip",
		"http://172.28.240.2/ip",
		"http://[fd00:db8::1]/ip",
		"http://169.254.169.254/latest/meta-data",
		"http://100.64.0.1/ip",
		"http://[64:ff9b::192.0.2.1]/ip",
		"http://0.0.0.0/ip",
		"http://localhost/ip",
		"http://host.local/ip",
		"http://metadata.internal/ip",
		"http://intranet/ip",
		"http://-bad.example.com/ip",
		"http://bad-.example.com/ip",
		"http://a..example.com/ip",
		"http://example.0x1/ip",
		"https://example.com:0443/ip",
		"https://example.com:+443/ip",
		"https://example.com:/ip",
		"http://203.0.113.10:08080/ip",
	}
	for _, u := range badURLs {
		if _, err := ValidateProbeURL(u, false); !errors.Is(err, ErrInvalidProbeURL) {
			t.Fatalf("ValidateProbeURL(%q) should fail, got %v", u, err)
		}
	}

	// Allowed public-style RFC 5737 / example.com URLs.
	goodURLs := []string{
		"https://example.com/generate_204",
		"http://203.0.113.10:8080/ip",
		"https://[2001:db8::1]/ip",
	}
	for _, u := range goodURLs {
		if _, err := ValidateProbeURL(u, false); err != nil {
			t.Fatalf("ValidateProbeURL(%q) should succeed, got %v", u, err)
		}
	}
}

func TestBuildIsolatedProbeConfigPrivateIPBlockRule(t *testing.T) {
	outbound := map[string]any{
		"protocol": "socks",
		"settings": map[string]any{
			"servers": []any{
				map[string]any{"address": "203.0.113.50", "port": 1080},
			},
		},
	}

	// Production mode (!allowPrivateTargets): must use IPOnDemand and route private/reserved CIDRs to block ahead of probe-outbound.
	rawProd, err := buildIsolatedProbeConfig(18080, outbound, false)
	if err != nil {
		t.Fatalf("buildIsolatedProbeConfig(allowPrivate=false): %v", err)
	}
	var prodCfg map[string]any
	if err := json.Unmarshal(rawProd, &prodCfg); err != nil {
		t.Fatalf("unmarshal prod config: %v", err)
	}
	routing := prodCfg["routing"].(map[string]any)
	if got := routing["domainStrategy"]; got != "IPOnDemand" {
		t.Fatalf("domainStrategy = %v, want IPOnDemand", got)
	}
	rules := routing["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("len(routing.rules) = %d, want 2", len(rules))
	}
	blockRule := rules[0].(map[string]any)
	if blockRule["outboundTag"] != "block" || blockRule["type"] != "field" {
		t.Fatalf("rules[0] = %+v, want block rule ahead of probe-outbound", blockRule)
	}
	ipListRaw := blockRule["ip"].([]any)
	ipSet := make(map[string]bool, len(ipListRaw))
	for _, item := range ipListRaw {
		ipSet[item.(string)] = true
	}
	requiredCIDRs := []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.88.99.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/96",
		"::ffff:0:0/96",
		"::ffff:0:0:0/96",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2002::/16",
		"fc00::/7",
		"fe80::/10",
		"fec0::/10",
		"ff00::/8",
	}
	for _, cidr := range requiredCIDRs {
		if !ipSet[cidr] {
			t.Fatalf("probe block rule missing required CIDR %q", cidr)
		}
	}
	if ipSet["203.0.113.0/24"] || ipSet["2001:db8::/32"] {
		t.Fatalf("probe block rule must not block RFC 5737 / RFC 3849 test ranges")
	}

	probeRule := rules[1].(map[string]any)
	if probeRule["outboundTag"] != "probe-outbound" {
		t.Fatalf("rules[1].outboundTag = %v, want probe-outbound", probeRule["outboundTag"])
	}

	// Test mode (allowPrivateTargets=true): preserves AsIs without blocking local test server.
	rawTest, err := buildIsolatedProbeConfig(18080, outbound, true)
	if err != nil {
		t.Fatalf("buildIsolatedProbeConfig(allowPrivate=true): %v", err)
	}
	var testCfg map[string]any
	if err := json.Unmarshal(rawTest, &testCfg); err != nil {
		t.Fatalf("unmarshal test config: %v", err)
	}
	testRouting := testCfg["routing"].(map[string]any)
	if got := testRouting["domainStrategy"]; got != "AsIs" {
		t.Fatalf("allowPrivate domainStrategy = %v, want AsIs", got)
	}
	if got := len(testRouting["rules"].([]any)); got != 1 {
		t.Fatalf("allowPrivate len(rules) = %d, want 1", got)
	}
}

func TestMkdirTemp0700CreatesPrivateLeafAndRejectsSymlinkBase(t *testing.T) {
	base := t.TempDir()

	// Creating a probe temp dir inside a 0755 base dir succeeds and creates a 0700 leaf dir.
	looseBase := filepath.Join(base, "loose-base")
	if err := os.Mkdir(looseBase, 0o755); err != nil {
		t.Fatalf("mkdir loose: %v", err)
	}
	if err := os.Chmod(looseBase, 0o755); err != nil {
		t.Fatalf("chmod loose: %v", err)
	}
	// Secret leaf dir check directly rejects looseBase (0755).
	if err := ensureDirNoSymlink(looseBase); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("ensureDirNoSymlink(0755) err = %v, want ErrInsecurePermissions", err)
	}
	tmpInLoose, err := mkdirTemp0700(looseBase, "waygate-probe-test-")
	if err != nil {
		t.Fatalf("mkdirTemp0700(looseBase): %v", err)
	}
	defer os.RemoveAll(tmpInLoose)
	fi, err := os.Lstat(tmpInLoose)
	if err != nil {
		t.Fatalf("lstat temp dir: %v", err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("temp dir mode = %04o, want 0700", fi.Mode().Perm())
	}

	// Symlink base dir is rejected fail-closed.
	symBase := filepath.Join(base, "sym-base")
	if err := os.Symlink(looseBase, symBase); err != nil {
		t.Fatalf("symlink base: %v", err)
	}
	if _, err := mkdirTemp0700(symBase, "waygate-probe-"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("mkdirTemp0700(symlink base) err = %v, want ErrSymlink", err)
	}

	// Default system temp root ("") creates a 0700 leaf temp dir cleanly.
	tmpDir, err := mkdirTemp0700("", "waygate-probe-test-")
	if err != nil {
		t.Fatalf("mkdirTemp0700(default temp root): %v", err)
	}
	defer os.RemoveAll(tmpDir)
	fi2, err := os.Lstat(tmpDir)
	if err != nil {
		t.Fatalf("lstat default temp dir: %v", err)
	}
	if fi2.Mode().Perm() != 0o700 {
		t.Fatalf("default temp dir mode = %04o, want 0700", fi2.Mode().Perm())
	}
}

func TestBuildIsolatedProbeConfigWireGuardNoKernelTun(t *testing.T) {
	// Omitting noKernelTun or passing false / alternate-case key must enforce noKernelTun: true
	// without mutating the caller's map.
	cases := []struct {
		name     string
		outbound map[string]any
	}{
		{
			name: "missing_noKernelTun",
			outbound: map[string]any{
				"protocol": "wireguard",
				"settings": map[string]any{
					"secretKey": "dummy",
					"address":   []any{"10.250.0.2/32"},
					"peers": []any{
						map[string]any{"endpoint": "203.0.113.50:51820"},
					},
				},
			},
		},
		{
			name: "explicit_false_and_mixed_case",
			outbound: map[string]any{
				"protocol": "wireguard",
				"settings": map[string]any{
					"NoKernelTun": false,
					"peers": []any{
						map[string]any{"endpoint": "203.0.113.50:51820"},
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := buildIsolatedProbeConfig(18080, tc.outbound, false)
			if err != nil {
				t.Fatalf("buildIsolatedProbeConfig: %v", err)
			}
			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			out := parsed["outbounds"].([]any)[0].(map[string]any)
			settings := out["settings"].(map[string]any)
			if v, ok := settings["noKernelTun"].(bool); !ok || !v {
				t.Fatalf("expected noKernelTun=true in isolated WireGuard config, got %+v", settings)
			}
			if _, hasWrongCase := settings["NoKernelTun"]; hasWrongCase {
				t.Fatalf("alternate-cased NoKernelTun key should be removed: %+v", settings)
			}
			// Original caller map must remain unmutated.
			origSettings := tc.outbound["settings"].(map[string]any)
			if _, exists := origSettings["noKernelTun"]; exists {
				t.Fatalf("caller outbound settings map was mutated: %+v", origSettings)
			}
		})
	}
}

type captureProbeLauncher struct {
	mu           sync.Mutex
	calls        int
	lastCfgBytes []byte
}

func (l *captureProbeLauncher) Start(_ context.Context, configPath string, _ string) (ProbeProcess, error) {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.calls++
	l.lastCfgBytes = raw
	l.mu.Unlock()
	return nil, errors.New("stop after config capture")
}

func TestProberDNSResolutionAndIPPinning(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects_private_mixed_and_failed_dns_before_launch", func(t *testing.T) {
		dnsMap := map[string][]netip.Addr{
			"loopback.example.com": {netip.MustParseAddr("127.0.0.1")},
			"imds.example.com":     {netip.MustParseAddr("169.254.169.254")},
			"wg0.example.com":      {netip.MustParseAddr("10.250.0.1")},
			"ula.example.com":      {netip.MustParseAddr("fd00:db8::1")},
			"mapped.example.com":   {netip.MustParseAddr("::ffff:127.0.0.1")},
			"mixed.example.com":    {netip.MustParseAddr("203.0.113.10"), netip.MustParseAddr("127.0.0.1")},
			"empty.example.com":    {},
		}

		launcher := &captureProbeLauncher{}
		var sawDeadline atomic.Bool
		prober, err := NewProber(ProberConfig{
			Launcher:        launcher,
			DefaultProbeURL: "https://example.com/ip",
			TempBaseDir:     t.TempDir(),
			LookupIP: func(lctx context.Context, host string) ([]netip.Addr, error) {
				if _, ok := lctx.Deadline(); ok {
					sawDeadline.Store(true)
				}
				if ips, ok := dnsMap[host]; ok {
					return ips, nil
				}
				return nil, errors.New("nxdomain")
			},
		})
		if err != nil {
			t.Fatalf("NewProber: %v", err)
		}

		rejectedOutbounds := []string{
			`{"protocol":"vless","settings":{"vnext":[{"address":"loopback.example.com","port":443}]}}`,
			`{"protocol":"vless","settings":{"vnext":[{"address":"imds.example.com","port":443}]}}`,
			`{"protocol":"vmess","settings":{"vnext":[{"address":"wg0.example.com","port":443}]}}`,
			`{"protocol":"trojan","settings":{"servers":[{"address":"ula.example.com","port":443}]}}`,
			`{"protocol":"shadowsocks","settings":{"servers":[{"address":"mapped.example.com","port":8388}]}}`,
			`{"protocol":"socks","settings":{"servers":[{"address":"mixed.example.com","port":1080}]}}`,
			`{"protocol":"http","settings":{"address":"empty.example.com","port":8080}}`,
			`{"protocol":"wireguard","settings":{"peers":[{"endpoint":"nxdomain.example.com:51820"}]}}`,
		}
		for _, raw := range rejectedOutbounds {
			_, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
				OutboundJSON: json.RawMessage(raw),
				ProbeURL:     "https://example.com/ip",
				TimeoutSec:   2,
			})
			if !errors.Is(err, ErrInvalidProbeRequest) {
				t.Fatalf("outbound %s expected ErrInvalidProbeRequest, got %v", raw, err)
			}
		}
		if launcher.calls != 0 {
			t.Fatalf("launcher must not be invoked when DNS validation fails, got %d calls", launcher.calls)
		}
		if !sawDeadline.Load() {
			t.Fatalf("expected LookupIP to receive a bounded context with deadline")
		}
	})

	t.Run("pins_validated_ip_and_preserves_sni_and_transport_hosts", func(t *testing.T) {
		dnsMap := map[string][]netip.Addr{
			"proxy.example.com": {netip.MustParseAddr("203.0.113.50")},
			"edge.example.com":  {netip.MustParseAddr("198.51.100.20")},
			"wg.example.com":    {netip.MustParseAddr("2001:db8::50")},
		}

		launcher := &captureProbeLauncher{}
		prober, err := NewProber(ProberConfig{
			Launcher:        launcher,
			DefaultProbeURL: "https://example.com/ip",
			TempBaseDir:     t.TempDir(),
			LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
				if ips, ok := dnsMap[host]; ok {
					return ips, nil
				}
				return nil, errors.New("unexpected host: " + host)
			},
		})
		if err != nil {
			t.Fatalf("NewProber: %v", err)
		}

		probeAndCapture := func(rawOutbound string) map[string]any {
			t.Helper()
			resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
				OutboundJSON: json.RawMessage(rawOutbound),
				ProbeURL:     "https://example.com/ip",
				TimeoutSec:   2,
			})
			if err != nil {
				t.Fatalf("Probe(%s) unexpected validation err: %v", rawOutbound, err)
			}
			if resp.OK {
				t.Fatalf("expected capture launcher stop error")
			}
			launcher.mu.Lock()
			cfgBytes := append([]byte(nil), launcher.lastCfgBytes...)
			launcher.mu.Unlock()
			var cfg map[string]any
			if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
				t.Fatalf("unmarshal captured config: %v", err)
			}
			return cfg["outbounds"].([]any)[0].(map[string]any)
		}

		// 1. VLESS + TLS + WS without explicit serverName/host -> pins IP, sets tlsSettings.serverName & wsSettings.host.
		out1 := probeAndCapture(`{
			"protocol":"vless",
			"settings":{"vnext":[{"address":"proxy.example.com","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001","encryption":"none"}]}]},
			"streamSettings":{"network":"ws","security":"tls","wsSettings":{"path":"/ws"}}
		}`)
		vnext1 := out1["settings"].(map[string]any)["vnext"].([]any)[0].(map[string]any)
		if vnext1["address"] != "203.0.113.50" {
			t.Fatalf("vnext[0].address = %v, want pinned 203.0.113.50", vnext1["address"])
		}
		stream1 := out1["streamSettings"].(map[string]any)
		if sni := stream1["tlsSettings"].(map[string]any)["serverName"]; sni != "proxy.example.com" {
			t.Fatalf("tlsSettings.serverName = %v, want proxy.example.com", sni)
		}
		if wsHost := stream1["wsSettings"].(map[string]any)["host"]; wsHost != "proxy.example.com" {
			t.Fatalf("wsSettings.host = %v, want proxy.example.com", wsHost)
		}

		// 2. VLESS + REALITY + XHTTP with explicit REALITY serverName and empty xhttp host -> preserves REALITY SNI and sets xhttp host.
		out2 := probeAndCapture(`{
			"protocol":"vless",
			"settings":{"vnext":[{"address":"edge.example.com","port":443}]},
			"streamSettings":{
				"network":"xhttp",
				"security":"reality",
				"realitySettings":{"serverName":"www.example.com","publicKey":"pk"},
				"xhttpSettings":{"path":"/x"}
			}
		}`)
		vnext2 := out2["settings"].(map[string]any)["vnext"].([]any)[0].(map[string]any)
		if vnext2["address"] != "198.51.100.20" {
			t.Fatalf("vnext[0].address = %v, want pinned 198.51.100.20", vnext2["address"])
		}
		stream2 := out2["streamSettings"].(map[string]any)
		if sni := stream2["realitySettings"].(map[string]any)["serverName"]; sni != "www.example.com" {
			t.Fatalf("realitySettings.serverName = %v, want preserved www.example.com", sni)
		}
		if xHost := stream2["xhttpSettings"].(map[string]any)["host"]; xHost != "edge.example.com" {
			t.Fatalf("xhttpSettings.host = %v, want edge.example.com", xHost)
		}

		// 3. Trojan + HTTP/2 + explicit TLS serverName -> pins servers[0].address, preserves TLS SNI, populates httpSettings.host.
		out3 := probeAndCapture(`{
			"protocol":"trojan",
			"settings":{"servers":[{"address":"proxy.example.com","port":443}]},
			"streamSettings":{"network":"http","security":"tls","tlsSettings":{"serverName":"custom-sni.example.com"}}
		}`)
		srv3 := out3["settings"].(map[string]any)["servers"].([]any)[0].(map[string]any)
		if srv3["address"] != "203.0.113.50" {
			t.Fatalf("servers[0].address = %v, want 203.0.113.50", srv3["address"])
		}
		stream3 := out3["streamSettings"].(map[string]any)
		if sni := stream3["tlsSettings"].(map[string]any)["serverName"]; sni != "custom-sni.example.com" {
			t.Fatalf("explicit tlsSettings.serverName was overwritten: %v", sni)
		}
		httpHosts := stream3["httpSettings"].(map[string]any)["host"].([]any)
		if len(httpHosts) != 1 || httpHosts[0] != "proxy.example.com" {
			t.Fatalf("httpSettings.host = %+v, want [proxy.example.com]", httpHosts)
		}

		// 4. Flat settings.address pinning.
		out4 := probeAndCapture(`{
			"protocol":"socks",
			"settings":{"address":"proxy.example.com","port":1080}
		}`)
		if addr := out4["settings"].(map[string]any)["address"]; addr != "203.0.113.50" {
			t.Fatalf("settings.address = %v, want 203.0.113.50", addr)
		}

		// 5. WireGuard peer endpoint IPv6 pinning + noKernelTun: true enforcement.
		out5 := probeAndCapture(`{
			"protocol":"wireguard",
			"settings":{"address":["10.250.0.2/32"],"peers":[{"endpoint":"wg.example.com:51820"}]}
		}`)
		wgSettings := out5["settings"].(map[string]any)
		peer0 := wgSettings["peers"].([]any)[0].(map[string]any)
		if peer0["endpoint"] != "[2001:db8::50]:51820" {
			t.Fatalf("wireguard peer endpoint = %v, want [2001:db8::50]:51820", peer0["endpoint"])
		}
		if noKT, ok := wgSettings["noKernelTun"].(bool); !ok || !noKT {
			t.Fatalf("wireguard noKernelTun = %v, want true", wgSettings["noKernelTun"])
		}

		// 6. Alternate-case Tag key is stripped so only canonical tag="probe-outbound" remains.
		out6 := probeAndCapture(`{
			"Tag":"attacker-override",
			"protocol":"socks",
			"settings":{"servers":[{"address":"proxy.example.com","port":1080}]}
		}`)
		if out6["tag"] != "probe-outbound" {
			t.Fatalf("out6.tag = %v, want probe-outbound", out6["tag"])
		}
		if _, hasAltTag := out6["Tag"]; hasAltTag {
			t.Fatalf("alternate-case Tag key must be removed: %+v", out6)
		}
	})
}
