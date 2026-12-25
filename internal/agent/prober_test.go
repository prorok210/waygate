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
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func requireMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "expected map[string]any, got %T", v)
	return m
}

func requireSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.True(t, ok, "expected []any, got %T", v)
	return s
}

func requireString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	require.True(t, ok, "expected string, got %T", v)
	return s
}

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
	defer func() { _ = c.Close() }()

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
	defer func() { _ = up.Close() }()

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
	t.Parallel()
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
	require.NoError(t, err)

	ctx := context.Background()

	// 1. Successful probe extracts egress IP, status code, RTT, and cleans up temp dir & process.
	validVLESS := json.RawMessage(`{"tag":"candidate-1","protocol":"vless","settings":{"vnext":[{"address":"203.0.113.50","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001","encryption":"none"}]}]}}`)
	resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validVLESS,
		ProbeURL:     targetSrv.URL + "/ip",
		TimeoutSec:   5,
	})
	require.NoError(t, err)
	assert.True(t, resp.OK)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "203.0.113.42", resp.EgressIP)
	assert.GreaterOrEqual(t, resp.RTTMs, int64(0))

	launcher.mu.Lock()
	cfgDir := launcher.lastCfgDir
	gotDirMode := launcher.lastDirMode
	gotFileMode := launcher.lastFileMode
	rawCfg := launcher.lastCfgBytes
	proc := launcher.lastProc
	launcher.mu.Unlock()

	assert.Equal(t, os.FileMode(0o700), gotDirMode)
	assert.Equal(t, os.FileMode(0o600), gotFileMode)
	assert.True(t, proc.killed.Load(), "temp probe process was not killed on completion")
	_, err = os.Stat(cfgDir)
	require.ErrorIs(t, err, os.ErrNotExist)

	// Verify isolated config contains probe-socks inbound on 127.0.0.1 and probe-outbound tag.
	var parsedCfg map[string]any
	require.NoError(t, json.Unmarshal(rawCfg, &parsedCfg))
	outbounds := requireSlice(t, parsedCfg["outbounds"])
	require.NotEmpty(t, outbounds)
	firstOut := requireMap(t, outbounds[0])
	assert.Equal(t, "probe-outbound", firstOut["tag"])
	assert.Equal(t, "vless", firstOut["protocol"])

	// 2. 204 No Content succeeds with empty EgressIP.
	validSOCKS := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`)
	resp204, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validSOCKS,
		ProbeURL:     targetSrv.URL + "/204",
		TimeoutSec:   3,
	})
	require.NoError(t, err)
	assert.True(t, resp204.OK)
	assert.Equal(t, http.StatusNoContent, resp204.StatusCode)
	assert.Empty(t, resp204.EgressIP)

	// 3. Timeout kills temp process and removes temp dir cleanly.
	respTimeout, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
		OutboundJSON: validSOCKS,
		ProbeURL:     targetSrv.URL + "/hang",
		TimeoutSec:   1,
	})
	require.NoError(t, err)
	assert.False(t, respTimeout.OK)
	assert.NotEmpty(t, respTimeout.Error)

	launcher.mu.Lock()
	hangDir := launcher.lastCfgDir
	hangProc := launcher.lastProc
	launcher.mu.Unlock()
	assert.True(t, hangProc.killed.Load(), "hanging probe process was not killed on timeout")
	_, err = os.Stat(hangDir)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestProberValidationAndURLGuard(t *testing.T) {
	t.Parallel()
	prober, err := NewProber(ProberConfig{
		Launcher:        &socksProbeLauncher{},
		DefaultProbeURL: "https://example.com/ip",
	})
	require.NoError(t, err)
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
		require.ErrorIs(t, err, ErrInvalidProbeRequest, "outbound %q", raw)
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
		_, err := parseAndValidateOutboundJSON(json.RawMessage(raw), false)
		require.NoError(t, err, "valid outbound %q", raw)
	}

	// All 11 allowlisted streamSettings.network transports (plus empty string) pass validation.
	for _, netName := range []string{"", "tcp", "raw", "ws", "grpc", "xhttp", "splithttp", "http", "h2", "httpupgrade", "kcp", "quic", "XHTTP"} {
		raw := `{"protocol":"vless","streamSettings":{"network":"` + netName + `"},"settings":{"vnext":[{"address":"203.0.113.50","port":443}]}}`
		_, err := parseAndValidateOutboundJSON(json.RawMessage(raw), false)
		require.NoError(t, err, "allowlisted streamSettings.network %q", netName)
	}

	// Invalid timeout_sec cases (using a valid public outbound so timeout check is actually exercised).
	for _, badTimeout := range []int{-1, 11, 60} {
		_, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
			ProbeURL:     "https://example.com/ip",
			TimeoutSec:   badTimeout,
		})
		require.ErrorIs(t, err, ErrInvalidProbeRequest, "timeout %d", badTimeout)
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
		_, err := ValidateProbeURL(u, false)
		require.ErrorIs(t, err, ErrInvalidProbeURL, "ValidateProbeURL(%q)", u)
	}

	// Allowed public-style RFC 5737 / example.com URLs.
	goodURLs := []string{
		"https://example.com/generate_204",
		"http://203.0.113.10:8080/ip",
		"https://[2001:db8::1]/ip",
	}
	for _, u := range goodURLs {
		_, err := ValidateProbeURL(u, false)
		require.NoError(t, err, "ValidateProbeURL(%q)", u)
	}
}

func TestBuildIsolatedProbeConfigPrivateIPBlockRule(t *testing.T) {
	t.Parallel()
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
	require.NoError(t, err)
	var prodCfg map[string]any
	require.NoError(t, json.Unmarshal(rawProd, &prodCfg))
	routing := requireMap(t, prodCfg["routing"])
	assert.Equal(t, "IPOnDemand", routing["domainStrategy"])

	rules := requireSlice(t, routing["rules"])
	require.Len(t, rules, 2)
	blockRule := requireMap(t, rules[0])
	assert.Equal(t, "block", blockRule["outboundTag"])
	assert.Equal(t, "field", blockRule["type"])

	ipListRaw := requireSlice(t, blockRule["ip"])
	ipSet := make(map[string]bool, len(ipListRaw))
	for _, item := range ipListRaw {
		ipSet[requireString(t, item)] = true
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
		assert.True(t, ipSet[cidr], "probe block rule missing required CIDR %q", cidr)
	}
	assert.False(t, ipSet["::ffff:0:0/96"], "probe block rule must not contain IPv4-mapped CIDR with prefix > 32")
	var prefixes []netip.Prefix
	for cidr := range ipSet {
		pfx, err := netip.ParsePrefix(cidr)
		require.NoError(t, err, "invalid CIDR %q in probe block rule", cidr)
		assert.Falsef(t, pfx.Addr().Is4In6() && pfx.Bits() > 32, "CIDR %q is IPv4-mapped with prefix > 32 (rejected by Xray-core)", cidr)
		prefixes = append(prefixes, pfx)
	}
	for _, mappedPrivate := range []string{"::ffff:127.0.0.1", "::ffff:169.254.169.254", "::ffff:10.250.0.1"} {
		unmapped := netip.MustParseAddr(mappedPrivate).Unmap()
		matched := false
		for _, pfx := range prefixes {
			if pfx.Contains(unmapped) {
				matched = true
				break
			}
		}
		assert.Truef(t, matched, "probe block CIDRs do not cover unmapped %s", mappedPrivate)
	}
	assert.False(t, ipSet["203.0.113.0/24"], "probe block rule must not block RFC 5737 test range")
	assert.False(t, ipSet["2001:db8::/32"], "probe block rule must not block RFC 3849 test range")

	probeRule := requireMap(t, rules[1])
	assert.Equal(t, "probe-outbound", probeRule["outboundTag"])

	// Test mode (allowPrivateTargets=true): preserves AsIs without blocking local test server.
	rawTest, err := buildIsolatedProbeConfig(18080, outbound, true)
	require.NoError(t, err)
	var testCfg map[string]any
	require.NoError(t, json.Unmarshal(rawTest, &testCfg))
	testRouting := requireMap(t, testCfg["routing"])
	assert.Equal(t, "AsIs", testRouting["domainStrategy"])
	assert.Len(t, requireSlice(t, testRouting["rules"]), 1)
}

func TestMkdirTemp0700CreatesPrivateLeafAndRejectsSymlinkBase(t *testing.T) {
	t.Parallel()
	base := t.TempDir()

	// Creating a probe temp dir inside a 0755 base dir succeeds and creates a 0700 leaf dir.
	looseBase := filepath.Join(base, "loose-base")
	require.NoError(t, os.Mkdir(looseBase, 0o755))
	require.NoError(t, os.Chmod(looseBase, 0o755))
	// Secret leaf dir check directly rejects looseBase (0755).
	require.ErrorIs(t, ensureDirNoSymlink(looseBase), ErrInsecurePermissions)

	tmpInLoose, err := mkdirTemp0700(looseBase, "waygate-probe-test-")
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpInLoose) }()
	fi, err := os.Lstat(tmpInLoose)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), fi.Mode().Perm())

	// Symlink base dir is rejected fail-closed.
	symBase := filepath.Join(base, "sym-base")
	require.NoError(t, os.Symlink(looseBase, symBase))
	_, err = mkdirTemp0700(symBase, "waygate-probe-")
	require.ErrorIs(t, err, ErrSymlink)

	// Default system temp root ("") creates a 0700 leaf temp dir cleanly.
	tmpDir, err := mkdirTemp0700("", "waygate-probe-test-")
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()
	fi2, err := os.Lstat(tmpDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), fi2.Mode().Perm())
}

func TestBuildIsolatedProbeConfigWireGuardNoKernelTun(t *testing.T) {
	t.Parallel()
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
			require.NoError(t, err)
			var parsed map[string]any
			require.NoError(t, json.Unmarshal(raw, &parsed))
			out := requireMap(t, requireSlice(t, parsed["outbounds"])[0])
			settings := requireMap(t, out["settings"])
			v, ok := settings["noKernelTun"].(bool)
			require.True(t, ok)
			assert.True(t, v)
			_, hasWrongCase := settings["NoKernelTun"]
			assert.False(t, hasWrongCase, "alternate-cased NoKernelTun key should be removed")

			// Original caller map must remain unmutated.
			origSettings := requireMap(t, tc.outbound["settings"])
			_, exists := origSettings["noKernelTun"]
			assert.False(t, exists, "caller outbound settings map was mutated")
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
	t.Parallel()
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
		require.NoError(t, err)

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
			require.ErrorIs(t, err, ErrInvalidProbeRequest, "outbound %s", raw)
		}
		assert.Equal(t, 0, launcher.calls, "launcher must not be invoked when DNS validation fails")
		assert.True(t, sawDeadline.Load(), "expected LookupIP to receive a bounded context with deadline")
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
		require.NoError(t, err)

		probeAndCapture := func(rawOutbound string) map[string]any {
			t.Helper()
			resp, probeErr := prober.Probe(ctx, proto.ProbeUpstreamRequest{
				OutboundJSON: json.RawMessage(rawOutbound),
				ProbeURL:     "https://example.com/ip",
				TimeoutSec:   2,
			})
			require.NoError(t, probeErr)
			require.False(t, resp.OK, "expected capture launcher stop error")
			launcher.mu.Lock()
			cfgBytes := append([]byte(nil), launcher.lastCfgBytes...)
			launcher.mu.Unlock()
			var cfg map[string]any
			require.NoError(t, json.Unmarshal(cfgBytes, &cfg))
			return requireMap(t, requireSlice(t, cfg["outbounds"])[0])
		}

		// 1. VLESS + TLS + WS without explicit serverName/host -> pins IP, sets tlsSettings.serverName & wsSettings.host.
		out1 := probeAndCapture(`{
			"protocol":"vless",
			"settings":{"vnext":[{"address":"proxy.example.com","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001","encryption":"none"}]}]},
			"streamSettings":{"network":"ws","security":"tls","wsSettings":{"path":"/ws"}}
		}`)
		vnext1 := requireMap(t, requireSlice(t, requireMap(t, out1["settings"])["vnext"])[0])
		assert.Equal(t, "203.0.113.50", vnext1["address"])
		stream1 := requireMap(t, out1["streamSettings"])
		assert.Equal(t, "proxy.example.com", requireMap(t, stream1["tlsSettings"])["serverName"])
		assert.Equal(t, "proxy.example.com", requireMap(t, stream1["wsSettings"])["host"])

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
		vnext2 := requireMap(t, requireSlice(t, requireMap(t, out2["settings"])["vnext"])[0])
		assert.Equal(t, "198.51.100.20", vnext2["address"])
		stream2 := requireMap(t, out2["streamSettings"])
		assert.Equal(t, "www.example.com", requireMap(t, stream2["realitySettings"])["serverName"])
		assert.Equal(t, "edge.example.com", requireMap(t, stream2["xhttpSettings"])["host"])

		// 3. Trojan + HTTP/2 + explicit TLS serverName -> pins servers[0].address, preserves TLS SNI, populates httpSettings.host.
		out3 := probeAndCapture(`{
			"protocol":"trojan",
			"settings":{"servers":[{"address":"proxy.example.com","port":443}]},
			"streamSettings":{"network":"http","security":"tls","tlsSettings":{"serverName":"custom-sni.example.com"}}
		}`)
		srv3 := requireMap(t, requireSlice(t, requireMap(t, out3["settings"])["servers"])[0])
		assert.Equal(t, "203.0.113.50", srv3["address"])
		stream3 := requireMap(t, out3["streamSettings"])
		assert.Equal(t, "custom-sni.example.com", requireMap(t, stream3["tlsSettings"])["serverName"])
		httpHosts := requireSlice(t, requireMap(t, stream3["httpSettings"])["host"])
		assert.Equal(t, []any{"proxy.example.com"}, httpHosts)

		// 4. Flat settings.address pinning.
		out4 := probeAndCapture(`{
			"protocol":"socks",
			"settings":{"address":"proxy.example.com","port":1080}
		}`)
		assert.Equal(t, "203.0.113.50", requireMap(t, out4["settings"])["address"])

		// 5. WireGuard peer endpoint IPv6 pinning + noKernelTun: true enforcement.
		out5 := probeAndCapture(`{
			"protocol":"wireguard",
			"settings":{"address":["10.250.0.2/32"],"peers":[{"endpoint":"wg.example.com:51820"}]}
		}`)
		wgSettings := requireMap(t, out5["settings"])
		peer0 := requireMap(t, requireSlice(t, wgSettings["peers"])[0])
		assert.Equal(t, "[2001:db8::50]:51820", peer0["endpoint"])
		noKT, ok := wgSettings["noKernelTun"].(bool)
		require.True(t, ok)
		assert.True(t, noKT)

		// 6. Alternate-case Tag key is stripped so only canonical tag="probe-outbound" remains.
		out6 := probeAndCapture(`{
			"Tag":"attacker-override",
			"protocol":"socks",
			"settings":{"servers":[{"address":"proxy.example.com","port":1080}]}
		}`)
		assert.Equal(t, "probe-outbound", out6["tag"])
		_, hasAltTag := out6["Tag"]
		assert.False(t, hasAltTag, "alternate-case Tag key must be removed")
	})
}

func TestInjectProbeDialerProxyAndChainedConfig(t *testing.T) {
	t.Parallel()
	t.Run("injectProbeDialerProxy_handles_absent_null_sockopt_and_mixed_case", func(t *testing.T) {
		// Absent streamSettings (e.g., socks/shadowsocks/wireguard/http).
		socksOut := map[string]any{"protocol": "socks", "settings": map[string]any{}}
		require.NoError(t, injectProbeDialerProxy(socksOut, "probe-dialer-0"))
		assert.Equal(t, "probe-dialer-0", requireMap(t, requireMap(t, socksOut["streamSettings"])["sockopt"])["dialerProxy"])

		// Null streamSettings and mixed-case StreamSettings/Sockopt.
		nullStreamOut := map[string]any{"protocol": "http", "StreamSettings": nil}
		require.NoError(t, injectProbeDialerProxy(nullStreamOut, "probe-dialer-1"))
		_, hasOldStream := nullStreamOut["StreamSettings"]
		assert.False(t, hasOldStream)
		assert.Equal(t, "probe-dialer-1", requireMap(t, requireMap(t, nullStreamOut["streamSettings"])["sockopt"])["dialerProxy"])

		// Null sockopt inside streamSettings.
		nullSockoptOut := map[string]any{
			"protocol":       "vless",
			"streamSettings": map[string]any{"network": "tcp", "Sockopt": nil},
		}
		require.NoError(t, injectProbeDialerProxy(nullSockoptOut, "probe-dialer-2"))
		streamMap := requireMap(t, nullSockoptOut["streamSettings"])
		assert.Equal(t, "tcp", streamMap["network"])
		_, hasOldSockopt := streamMap["Sockopt"]
		assert.False(t, hasOldSockopt)
		assert.Equal(t, "probe-dialer-2", requireMap(t, streamMap["sockopt"])["dialerProxy"])

		// Existing sockopt fields preserved alongside injected dialerProxy.
		existingSockoptOut := map[string]any{
			"protocol": "vless",
			"streamSettings": map[string]any{
				"network": "ws",
				"sockopt": map[string]any{"mark": 255, "tcpFastOpen": true},
			},
		}
		require.NoError(t, injectProbeDialerProxy(existingSockoptOut, "probe-dialer-0"))
		sockoptMap := requireMap(t, requireMap(t, existingSockoptOut["streamSettings"])["sockopt"])
		assert.Equal(t, 255, sockoptMap["mark"])
		assert.Equal(t, true, sockoptMap["tcpFastOpen"])
		assert.Equal(t, "probe-dialer-0", sockoptMap["dialerProxy"])

		// Non-object streamSettings or sockopt fail closed.
		require.Error(t, injectProbeDialerProxy(map[string]any{"streamSettings": "invalid"}, "probe-dialer-0"))
		require.Error(t, injectProbeDialerProxy(map[string]any{"streamSettings": map[string]any{"sockopt": []any{"bad"}}}, "probe-dialer-0"))
		require.Error(t, injectProbeDialerProxy(nil, "probe-dialer-0"))
		require.Error(t, injectProbeDialerProxy(map[string]any{}, " "))
	})

	t.Run("buildIsolatedProbeConfigWithDialers_single_and_multihop_including_wireguard", func(t *testing.T) {
		targetOut := map[string]any{
			"protocol": "vless",
			"settings": map[string]any{"vnext": []any{map[string]any{"address": "203.0.113.50", "port": float64(443)}}},
		}
		d0 := map[string]any{
			"protocol": "socks",
			"settings": map[string]any{"servers": []any{map[string]any{"address": "192.0.2.10", "port": float64(1080)}}},
		}
		d1 := map[string]any{
			"protocol": "wireguard",
			"settings": map[string]any{"NoKernelTun": false, "peers": []any{map[string]any{"endpoint": "198.51.100.10:51820"}}},
		}
		d2 := map[string]any{
			"protocol":       "trojan",
			"streamSettings": map[string]any{"network": "tcp", "sockopt": map[string]any{"mark": float64(42)}},
			"settings":       map[string]any{"servers": []any{map[string]any{"address": "203.0.113.20", "port": float64(443)}}},
		}

		// Single-hop DialerChainJSON.
		rawSingle, err := buildIsolatedProbeConfigWithDialers(18080, targetOut, []map[string]any{d0}, false)
		require.NoError(t, err)
		var cfgSingle map[string]any
		require.NoError(t, json.Unmarshal(rawSingle, &cfgSingle))
		outsSingle := requireSlice(t, cfgSingle["outbounds"])
		require.Len(t, outsSingle, 3)
		assert.Equal(t, "probe-outbound", requireMap(t, outsSingle[0])["tag"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, requireMap(t, requireMap(t, outsSingle[0])["streamSettings"])["sockopt"])["dialerProxy"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, outsSingle[1])["tag"])
		_, hasStreamD0 := requireMap(t, outsSingle[1])["streamSettings"]
		assert.False(t, hasStreamD0)
		assert.Equal(t, "block", requireMap(t, outsSingle[2])["tag"])

		// Multi-hop DialerChainJSON [d0, d1(wireguard), d2].
		rawMulti, err := buildIsolatedProbeConfigWithDialers(18080, targetOut, []map[string]any{d0, d1, d2}, false)
		require.NoError(t, err)
		var cfgMulti map[string]any
		require.NoError(t, json.Unmarshal(rawMulti, &cfgMulti))
		outsMulti := requireSlice(t, cfgMulti["outbounds"])
		require.Len(t, outsMulti, 5)

		outTarget := requireMap(t, outsMulti[0])
		outD0 := requireMap(t, outsMulti[1])
		outD1 := requireMap(t, outsMulti[2])
		outD2 := requireMap(t, outsMulti[3])
		outBlock := requireMap(t, outsMulti[4])

		assert.Equal(t, "probe-outbound", outTarget["tag"])
		assert.Equal(t, "probe-dialer-2", requireMap(t, requireMap(t, outTarget["streamSettings"])["sockopt"])["dialerProxy"])

		assert.Equal(t, "probe-dialer-0", outD0["tag"])
		_, hasD0Stream := outD0["streamSettings"]
		assert.False(t, hasD0Stream)

		assert.Equal(t, "probe-dialer-1", outD1["tag"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, requireMap(t, outD1["streamSettings"])["sockopt"])["dialerProxy"])
		wgSettings := requireMap(t, outD1["settings"])
		assert.Equal(t, true, wgSettings["noKernelTun"])
		_, hasOldNoKT := wgSettings["NoKernelTun"]
		assert.False(t, hasOldNoKT)

		assert.Equal(t, "probe-dialer-2", outD2["tag"])
		d2Sockopt := requireMap(t, requireMap(t, outD2["streamSettings"])["sockopt"])
		assert.Equal(t, "probe-dialer-1", d2Sockopt["dialerProxy"])
		assert.InDelta(t, 42, d2Sockopt["mark"], 1e-9)

		assert.Equal(t, "block", outBlock["tag"])

		routing := requireMap(t, cfgMulti["routing"])
		assert.Equal(t, "IPOnDemand", routing["domainStrategy"])
		rules := requireSlice(t, routing["rules"])
		require.Len(t, rules, 2)
		assert.Equal(t, "block", requireMap(t, rules[0])["outboundTag"])
		assert.Equal(t, "probe-outbound", requireMap(t, rules[1])["outboundTag"])
	})
}

func TestProberDialerChainE2EAndSecurity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("e2e_socks5_probe_through_dialer_chain_json", func(t *testing.T) {
		targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("198.51.100.77\n"))
		}))
		t.Cleanup(targetSrv.Close)

		launcher := &socksProbeLauncher{}
		prober, err := NewProber(ProberConfig{
			Launcher:            launcher,
			DefaultProbeURL:     targetSrv.URL,
			TempBaseDir:         t.TempDir(),
			AllowPrivateTargets: true,
		})
		require.NoError(t, err)

		resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"203.0.113.50","port":443}]}}`),
			DialerChainJSON: []json.RawMessage{
				json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"192.0.2.10","port":1080}]}}`),
				json.RawMessage(`{"protocol":"shadowsocks","settings":{"servers":[{"address":"198.51.100.10","port":8388}]}}`),
			},
			ProbeURL:   targetSrv.URL,
			TimeoutSec: 5,
		})
		require.NoError(t, err)
		assert.True(t, resp.OK)
		assert.Equal(t, "198.51.100.77", resp.EgressIP)

		launcher.mu.Lock()
		rawCfg := launcher.lastCfgBytes
		cfgDir := launcher.lastCfgDir
		proc := launcher.lastProc
		launcher.mu.Unlock()

		assert.True(t, proc.killed.Load())
		_, statErr := os.Stat(cfgDir)
		require.ErrorIs(t, statErr, os.ErrNotExist)

		var parsedCfg map[string]any
		require.NoError(t, json.Unmarshal(rawCfg, &parsedCfg))
		outs := requireSlice(t, parsedCfg["outbounds"])
		require.Len(t, outs, 4)
		assert.Equal(t, "probe-dialer-1", requireMap(t, requireMap(t, requireMap(t, outs[0])["streamSettings"])["sockopt"])["dialerProxy"])
		assert.Equal(t, "probe-dialer-0", requireMap(t, requireMap(t, requireMap(t, outs[2])["streamSettings"])["sockopt"])["dialerProxy"])
	})

	t.Run("independent_per_hop_dns_pinning_and_host_sni_preservation", func(t *testing.T) {
		dnsMap := map[string][]netip.Addr{
			"gw1.example.com":    {netip.MustParseAddr("203.0.113.10")},
			"gw2.example.com":    {netip.MustParseAddr("198.51.100.20")},
			"target.example.com": {netip.MustParseAddr("192.0.2.30")},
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
		require.NoError(t, err)

		resp, err := prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON: json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"target.example.com","port":443}]},"streamSettings":{"network":"ws","security":"tls"}}`),
			DialerChainJSON: []json.RawMessage{
				json.RawMessage(`{"protocol":"trojan","settings":{"servers":[{"address":"gw1.example.com","port":443}]},"streamSettings":{"network":"grpc","security":"tls"}}`),
				json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"gw2.example.com","port":443}]},"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"publicKey":"pk"}}}`),
			},
			ProbeURL:   "https://example.com/ip",
			TimeoutSec: 3,
		})
		require.NoError(t, err)
		assert.False(t, resp.OK)

		launcher.mu.Lock()
		rawCfg := append([]byte(nil), launcher.lastCfgBytes...)
		launcher.mu.Unlock()

		var cfg map[string]any
		require.NoError(t, json.Unmarshal(rawCfg, &cfg))
		outs := requireSlice(t, cfg["outbounds"])
		require.Len(t, outs, 4)

		targetOut := requireMap(t, outs[0])
		gw1Out := requireMap(t, outs[1])
		gw2Out := requireMap(t, outs[2])

		assert.Equal(t, "192.0.2.30", requireMap(t, requireSlice(t, requireMap(t, targetOut["settings"])["vnext"])[0])["address"])
		assert.Equal(t, "target.example.com", requireMap(t, requireMap(t, targetOut["streamSettings"])["tlsSettings"])["serverName"])
		assert.Equal(t, "target.example.com", requireMap(t, requireMap(t, targetOut["streamSettings"])["wsSettings"])["host"])

		assert.Equal(t, "203.0.113.10", requireMap(t, requireSlice(t, requireMap(t, gw1Out["settings"])["servers"])[0])["address"])
		assert.Equal(t, "gw1.example.com", requireMap(t, requireMap(t, gw1Out["streamSettings"])["tlsSettings"])["serverName"])
		assert.Equal(t, "gw1.example.com", requireMap(t, requireMap(t, gw1Out["streamSettings"])["grpcSettings"])["authority"])

		assert.Equal(t, "198.51.100.20", requireMap(t, requireSlice(t, requireMap(t, gw2Out["settings"])["vnext"])[0])["address"])
		assert.Equal(t, "gw2.example.com", requireMap(t, requireMap(t, gw2Out["streamSettings"])["realitySettings"])["serverName"])
		assert.Equal(t, "gw2.example.com", requireMap(t, requireMap(t, gw2Out["streamSettings"])["xhttpSettings"])["host"])
	})

	t.Run("rejects_ssrf_forbidden_keys_private_dns_and_overlength_without_launching", func(t *testing.T) {
		launcher := &captureProbeLauncher{}
		prober, err := NewProber(ProberConfig{
			Launcher:        launcher,
			DefaultProbeURL: "https://example.com/ip",
			TempBaseDir:     t.TempDir(),
			LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
				if host == "priv.example.com" {
					return []netip.Addr{netip.MustParseAddr("10.250.0.1")}, nil
				}
				return []netip.Addr{netip.MustParseAddr("203.0.113.50")}, nil
			},
		})
		require.NoError(t, err)

		validTarget := json.RawMessage(`{"protocol":"vless","settings":{"vnext":[{"address":"203.0.113.50","port":443}]}}`)
		validDialer := json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"198.51.100.10","port":1080}]}}`)

		overChain := make([]json.RawMessage, maxDialerChainLen+1)
		for i := range overChain {
			overChain[i] = validDialer
		}
		_, err = prober.Probe(ctx, proto.ProbeUpstreamRequest{
			OutboundJSON:    validTarget,
			DialerChainJSON: overChain,
		})
		require.ErrorIs(t, err, ErrInvalidProbeRequest)

		badDialers := []json.RawMessage{
			nil,
			json.RawMessage(`null`),
			json.RawMessage(`{}`),
			json.RawMessage(`{invalid`),
			json.RawMessage(`{"protocol":"freedom","settings":{}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"network":"domainsocket"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"other"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","proxySettings":{"tag":"other"},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"vless","streamSettings":{"tlsSettings":{"certificateFile":"/etc/agent.crt"}},"settings":{"vnext":[{"address":"203.0.113.10","port":443}]}}`),
			json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"127.0.0.1","port":1080}]}}`),
			json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"priv.example.com","port":1080}]}}`),
		}
		for _, bad := range badDialers {
			_, err = prober.Probe(ctx, proto.ProbeUpstreamRequest{
				OutboundJSON:    validTarget,
				DialerChainJSON: []json.RawMessage{validDialer, bad},
			})
			require.ErrorIsf(t, err, ErrInvalidProbeRequest, "dialer=%q", string(bad))
		}
		assert.Zero(t, launcher.calls, "launcher must never run on rejected dialer_chain_json")
	})
}

func TestExecProbeLauncherSanitizesEnvAndUsesProcessGroup(t *testing.T) {
	t.Setenv("WAYGATE_AGENT_SECRET_TOKEN", "top-secret-must-not-leak")
	t.Setenv("WAYGATE_CUSTOM_CRED", "secret-2")

	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "probe.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{}`), 0o600))

	envOut := filepath.Join(tmp, "env.txt")
	pgidOut := filepath.Join(tmp, "pgid.txt")
	childPidOut := filepath.Join(tmp, "child.pid")
	fakeBin := filepath.Join(tmp, "fake-xray-probe")

	script := "#!/bin/sh\n" +
		"env > '" + envOut + "'\n" +
		"sleep 30 &\n" +
		"child=$!\n" +
		"echo $child > '" + childPidOut + "'\n" +
		"echo \"$$ $(ps -o pgid= -p $$ | tr -d ' ')\" > '" + pgidOut + "'\n" +
		"wait\n"
	require.NoError(t, os.WriteFile(fakeBin, []byte(script), 0o700))

	launcher := &ExecProbeLauncher{XrayBin: fakeBin}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	proc, err := launcher.Start(ctx, cfgPath, "")
	require.NoError(t, err)
	defer func() {
		_ = proc.Kill()
		_ = proc.Wait()
	}()

	require.Eventually(t, func() bool {
		raw, rerr := os.ReadFile(pgidOut)
		return rerr == nil && len(strings.TrimSpace(string(raw))) > 0
	}, 3*time.Second, 20*time.Millisecond)

	// 1. Verify WAYGATE_* env vars were stripped by buildCoreChildEnv.
	envRaw, err := os.ReadFile(envOut)
	require.NoError(t, err)
	assert.NotContains(t, string(envRaw), "WAYGATE_AGENT_SECRET_TOKEN")
	assert.NotContains(t, string(envRaw), "top-secret-must-not-leak")
	assert.NotContains(t, string(envRaw), "WAYGATE_CUSTOM_CRED")

	// 2. Verify Setpgid: true placed the child in its own process group (pgid == pid).
	pgidRaw, err := os.ReadFile(pgidOut)
	require.NoError(t, err)
	fields := strings.Fields(string(pgidRaw))
	require.Len(t, fields, 2)
	assert.Equal(t, fields[0], fields[1], "probe child must be leader of its own process group")

	childPIDRaw, err := os.ReadFile(childPidOut)
	require.NoError(t, err)
	childPID, err := strconv.Atoi(strings.TrimSpace(string(childPIDRaw)))
	require.NoError(t, err)

	// 3. Killing the probe process kills the entire process group (including grandchild `sleep 30`).
	require.NoError(t, proc.Kill())
	_ = proc.Wait()

	require.Eventually(t, func() bool {
		serr := syscall.Kill(childPID, 0)
		return errors.Is(serr, syscall.ESRCH)
	}, 2*time.Second, 20*time.Millisecond, "grandchild in probe process group must be terminated on Kill()")
}
