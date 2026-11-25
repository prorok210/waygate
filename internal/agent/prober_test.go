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
	resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"tag":"candidate-1","protocol":"freedom","settings":{}}`),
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
	if firstOut["tag"] != "probe-outbound" || firstOut["protocol"] != "freedom" {
		t.Fatalf("unexpected isolated outbound: %+v", firstOut)
	}

	// 2. 204 No Content succeeds with empty EgressIP.
	resp204, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"protocol":"freedom"}`),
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
		OutboundJSON: json.RawMessage(`{"protocol":"freedom"}`),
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

	// Invalid outbound_json cases (including nested proxy-chaining keys).
	for _, raw := range []string{
		``,
		`[]`,
		`{}`,
		`{"protocol":""}`,
		`{invalid`,
		`{"protocol":"vless","proxySettings":{"tag":"chain"}}`,
		`{"protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"chain"}}}`,
		`{"protocol":"vless","nested":[{"DialerProxy":"chain"}]}`,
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

	// Invalid timeout_sec cases.
	for _, badTimeout := range []int{-1, 11, 60} {
		_, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(`{"protocol":"freedom"}`),
			ProbeURL:     "https://example.com/ip",
			TimeoutSec:   badTimeout,
		})
		if !errors.Is(err, ErrInvalidProbeRequest) {
			t.Fatalf("timeout %d should fail with ErrInvalidProbeRequest, got %v", badTimeout, err)
		}
	}

	// Disallowed probe URLs (SSRF/private/loopback/non-canonical IPv4/reserved/non-HTTP).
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
