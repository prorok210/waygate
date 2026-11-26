package main

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
	"github.com/prorok210/waygate/web"
)

func offlineTestResolver(_ context.Context, host string) ([]netip.Addr, error) {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "rebind.example.com":
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	case "public-up.example.com", "exit.example.com", "relay.example.com":
		return []netip.Addr{netip.MustParseAddr("203.0.113.55")}, nil
	default:
		return nil, fmt.Errorf("offline test resolver: unexpected host %q", host)
	}
}

// --- E2E Test Doubles (real mTLS agent.Server with mock XrayRunner / GRPCClient / SOCKS5 probe) ---

type e2eXrayRunner struct {
	mu         sync.Mutex
	running    bool
	version    string
	instanceID string
	restarts   int
	lastCfg    []byte
}

func (r *e2eXrayRunner) TestConfig(_ context.Context, configPath string) error {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var parsed xray.Config
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("invalid xray json: %w", err)
	}
	r.mu.Lock()
	r.lastCfg = append([]byte(nil), raw...)
	r.mu.Unlock()
	return nil
}

func (r *e2eXrayRunner) Restart(_ context.Context) error {
	r.mu.Lock()
	r.restarts++
	r.running = true
	r.mu.Unlock()
	return nil
}

func (r *e2eXrayRunner) RestartCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restarts
}

func (r *e2eXrayRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *e2eXrayRunner) SetRunning(running bool) {
	r.mu.Lock()
	r.running = running
	r.mu.Unlock()
}

func (r *e2eXrayRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
}

func (r *e2eXrayRunner) InstanceID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.instanceID, nil
}

func (r *e2eXrayRunner) SetInstanceID(id string) {
	r.mu.Lock()
	r.instanceID = id
	r.mu.Unlock()
}

func (r *e2eXrayRunner) LastConfig() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.lastCfg...)
}

type e2eGRPCCall struct {
	op    string
	tag   string
	email string
	uuid  string
}

type e2eGRPCClient struct {
	mu      sync.Mutex
	calls   []e2eGRPCCall
	traffic []proto.UserTrafficDelta
}

func (g *e2eGRPCClient) AddUser(_ context.Context, tag string, u proto.XrayUser) error {
	g.mu.Lock()
	g.calls = append(g.calls, e2eGRPCCall{op: "add", tag: tag, email: u.Email, uuid: u.UUID})
	g.mu.Unlock()
	return nil
}

func (g *e2eGRPCClient) RemoveUser(_ context.Context, tag, email string) error {
	g.mu.Lock()
	g.calls = append(g.calls, e2eGRPCCall{op: "remove", tag: tag, email: email})
	g.mu.Unlock()
	return nil
}

func (g *e2eGRPCClient) QueryUserTraffic(_ context.Context, reset bool) ([]proto.UserTrafficDelta, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := append([]proto.UserTrafficDelta(nil), g.traffic...)
	if reset {
		g.traffic = nil
	}
	return out, nil
}

func (g *e2eGRPCClient) SetTraffic(deltas []proto.UserTrafficDelta) {
	g.mu.Lock()
	g.traffic = append([]proto.UserTrafficDelta(nil), deltas...)
	g.mu.Unlock()
}

func (g *e2eGRPCClient) Calls() []e2eGRPCCall {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]e2eGRPCCall(nil), g.calls...)
}

func (g *e2eGRPCClient) ResetCalls() {
	g.mu.Lock()
	g.calls = nil
	g.mu.Unlock()
}

func (g *e2eGRPCClient) CountCalls(op, email, tag string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	count := 0
	for _, c := range g.calls {
		if c.op == op && c.email == email && (tag == "" || c.tag == tag) {
			count++
		}
	}
	return count
}

// e2eSOCKSProbeLauncher runs an in-process RFC 1928 SOCKS5 server on the isolated
// probe address, verifying the generated probe config and bridging probe connections
// to a local httptest.Server representing the external IP-check endpoint.
type e2eSOCKSProbeLauncher struct {
	targetAddr string

	mu            sync.Mutex
	lastProbeConf []byte
	probeCount    int
}

type e2eSOCKSProbeProc struct {
	ln   net.Listener
	done chan struct{}
	once sync.Once
}

func (p *e2eSOCKSProbeProc) Kill() error {
	p.once.Do(func() { _ = p.ln.Close() })
	return nil
}

func (p *e2eSOCKSProbeProc) Wait() error {
	<-p.done
	return nil
}

func (l *e2eSOCKSProbeLauncher) Start(_ context.Context, configPath string, socksAddr string) (agent.ProbeProcess, error) {
	rawCfg, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", socksAddr)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.lastProbeConf = append([]byte(nil), rawCfg...)
	l.probeCount++
	l.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveBridgeSOCKS5(conn, l.targetAddr)
		}
	}()
	return &e2eSOCKSProbeProc{ln: ln, done: done}, nil
}

func serveBridgeSOCKS5(c net.Conn, overrideTarget string) {
	defer c.Close()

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

	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		return
	}
	switch req[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(c, l[:]); err != nil {
			return
		}
		buf := make([]byte, l[0])
		if _, err := io.ReadFull(c, buf); err != nil {
			return
		}
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	_ = binary.BigEndian.Uint16(portBuf[:])

	up, err := net.DialTimeout("tcp", overrideTarget, 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()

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

type mockTelegramMessage struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
}

type mockTelegramServer struct {
	srv *httptest.Server

	mu         sync.Mutex
	sent       []mockTelegramMessage
	pendingUpd []map[string]any
	updNotify  chan struct{}
}

func newMockTelegramServer(t *testing.T, expectedToken string) *mockTelegramServer {
	t.Helper()
	m := &mockTelegramServer{
		updNotify: make(chan struct{}, 16),
	}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/bot" + expectedToken + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		method := strings.TrimPrefix(r.URL.Path, prefix)
		w.Header().Set("Content-Type", "application/json")

		switch method {
		case "sendMessage":
			var req mockTelegramMessage
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			m.mu.Lock()
			m.sent = append(m.sent, req)
			msgID := len(m.sent)
			m.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"message_id": msgID,
					"date":       time.Now().UTC().Unix(),
					"chat":       map[string]any{"id": req.ChatID},
					"text":       req.Text,
				},
			})

		case "getUpdates":
			var req struct {
				Offset int64 `json:"offset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)

			popPending := func() []map[string]any {
				m.mu.Lock()
				defer m.mu.Unlock()
				var out []map[string]any
				var keep []map[string]any
				for _, u := range m.pendingUpd {
					id := u["update_id"].(int64)
					if id >= req.Offset {
						out = append(out, u)
					} else {
						keep = append(keep, u)
					}
				}
				m.pendingUpd = keep
				return out
			}

			if updates := popPending(); len(updates) > 0 {
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": updates})
				return
			}

			timer := time.NewTimer(100 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-r.Context().Done():
				return
			case <-m.updNotify:
				updates := popPending()
				if updates == nil {
					updates = []map[string]any{}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": updates})
			case <-timer.C:
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []any{}})
			}

		default:
			http.Error(w, "unknown method", http.StatusNotFound)
		}
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockTelegramServer) EnqueueCommand(updateID, chatID int64, text string) {
	m.mu.Lock()
	m.pendingUpd = append(m.pendingUpd, map[string]any{
		"update_id": updateID,
		"message": map[string]any{
			"message_id": updateID,
			"date":       time.Now().UTC().Unix(),
			"chat":       map[string]any{"id": chatID, "type": "private"},
			"from":       map[string]any{"id": chatID, "is_bot": false, "username": "operator"},
			"text":       text,
		},
	})
	m.mu.Unlock()
	select {
	case m.updNotify <- struct{}{}:
	default:
	}
}

func (m *mockTelegramServer) SentMessages() []mockTelegramMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mockTelegramMessage(nil), m.sent...)
}

func (m *mockTelegramServer) WaitForMessage(t *testing.T, timeout time.Duration, pred func(mockTelegramMessage) bool) mockTelegramMessage {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, msg := range m.SentMessages() {
			if pred(msg) {
				return msg
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for Telegram message; received so far: %+v", m.SentMessages())
	return mockTelegramMessage{}
}

func writeProcFixture(t *testing.T, load1 string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "net"), 0o700); err != nil {
		t.Fatalf("mkdir proc/net: %v", err)
	}
	files := map[string]string{
		"stat":    "cpu  1200 100 300 8400 100 0 0 0\n",
		"meminfo": "MemTotal:       4194304 kB\nMemFree:        1048576 kB\nMemAvailable:   2097152 kB\n",
		"net/dev": "Inter-|   Receive |  Transmit\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n  eth0: 1000000 1000 0 0 0 0 0 0 2000000 2000 0 0 0 0 0 0\n",
		"loadavg": load1 + " 1.40 1.10 2/128 4321\n",
		"uptime":  "86400.50 172000.25\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600); err != nil {
			t.Fatalf("write proc/%s: %v", rel, err)
		}
	}
	return root
}

func generateTestRealityKeyPair(t *testing.T) (privKey, pubKey, shortID string) {
	t.Helper()
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("X25519 GenerateKey: %v", err)
	}
	var sid [4]byte
	if _, err := rand.Read(sid[:]); err != nil {
		t.Fatalf("rand shortID: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.Bytes()),
		base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		hex.EncodeToString(sid[:])
}

type e2eAgentInstance struct {
	addr     string
	runner   *e2eXrayRunner
	grpc     *e2eGRPCClient
	launcher *e2eSOCKSProbeLauncher
	reloader *pki.ServerTLSReloader
	cancel   context.CancelFunc
	done     chan struct{}
	serveErr error
}

type e2eAgentOptions struct {
	transitProber agent.TransitProber
	useReloader   bool
}

func startE2EAgent(
	t *testing.T,
	role string,
	caCertPath, certPath, keyPath string,
	probeTargetAddr string,
	load1 string,
) *e2eAgentInstance {
	t.Helper()
	return startE2EAgentWithOpts(t, role, caCertPath, certPath, keyPath, probeTargetAddr, load1, e2eAgentOptions{})
}

func startE2EAgentWithOpts(
	t *testing.T,
	role string,
	caCertPath, certPath, keyPath string,
	probeTargetAddr string,
	load1 string,
	opts e2eAgentOptions,
) *e2eAgentInstance {
	t.Helper()
	var (
		tlsCfg       *tls.Config
		reloader     *pki.ServerTLSReloader
		certExpiryFn func() *float64
		err          error
	)
	if opts.useReloader {
		reloader, err = pki.NewServerTLSReloader(caCertPath, certPath, keyPath, pki.DefaultClientCN)
		if err != nil {
			t.Fatalf("agent(%s) NewServerTLSReloader: %v", role, err)
		}
		tlsCfg = reloader.TLSConfig()
		certExpiryFn = func() *float64 {
			d := reloader.MinExpiryDays(time.Now().UTC())
			return &d
		}
	} else {
		tlsCfg, err = pki.ServerTLSConfigFromFiles(caCertPath, certPath, keyPath, pki.DefaultClientCN)
		if err != nil {
			t.Fatalf("agent(%s) ServerTLSConfigFromFiles: %v", role, err)
		}
	}
	runner := &e2eXrayRunner{running: true, version: "25.3.6", instanceID: "inst-1"}
	xrayDir := filepath.Join(t.TempDir(), "xray")
	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:          filepath.Join(xrayDir, "config.json"),
		LastGoodPath:        filepath.Join(xrayDir, "last-good.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("agent(%s) NewXrayManager: %v", role, err)
	}
	grpcMock := &e2eGRPCClient{}
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: writeProcFixture(t, load1),
		DiskPath: xrayDir,
		DiskStatFunc: func(_ string) (uint64, uint64, error) {
			return 40 << 30, 100 << 30, nil // 40% disk used
		},
	})

	launcher := &e2eSOCKSProbeLauncher{targetAddr: probeTargetAddr}
	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        launcher,
		DefaultProbeURL: "http://198.51.100.99/ip",
		TempBaseDir:     t.TempDir(),
		LookupIP:        offlineTestResolver,
	})
	if err != nil {
		t.Fatalf("agent(%s) NewProber: %v", role, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("agent(%s) listen: %v", role, err)
	}
	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:    ln.Addr().String(),
		Role:          role,
		TLSConfig:     tlsCfg,
		XrayManager:   xrayMgr,
		GRPCClient:    grpcMock,
		SysMetrics:    sysMetrics,
		Prober:        prober,
		TransitProber: opts.transitProber,
		CertExpiryFn:  certExpiryFn,
	})
	if err != nil {
		_ = ln.Close()
		t.Fatalf("agent(%s) NewServer: %v", role, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	inst := &e2eAgentInstance{
		addr:     ln.Addr().String(),
		runner:   runner,
		grpc:     grpcMock,
		launcher: launcher,
		reloader: reloader,
		cancel:   cancel,
		done:     done,
	}
	go func() {
		defer close(done)
		inst.serveErr = srv.Serve(ctx, ln)
	}()

	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
			if inst.serveErr != nil {
				t.Errorf("agent(%s) serve error: %v", role, inst.serveErr)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("agent(%s) did not shut down cleanly", role)
		}
	})
	return inst
}

// startTLSProbeTarget launches a local TLS 1.3 server with an ephemeral CA and cert
// valid for exit.example.com and relay.example.com, returning a real ipmgmt.NetProber
// whose DialContext routes RFC 5737 / RFC 3849 test IPs to that local TLS server.
func startTLSProbeTarget(t *testing.T) ipmgmt.Prober {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate probe TLS key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "probe-target"},
		DNSNames:              []string{"exit.example.com", "relay.example.com"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create probe TLS cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse probe TLS cert: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)

	tlsSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	tlsSrv.TLS = &tls.Config{
		MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{der},
			PrivateKey:  priv,
		}},
	}
	tlsSrv.StartTLS()
	t.Cleanup(tlsSrv.Close)

	localAddr := tlsSrv.Listener.Addr().String()
	prober, err := ipmgmt.NewNetProber(ipmgmt.NetProberConfig{
		Timeout:       2 * time.Second,
		MinTLSVersion: tls.VersionTLS13,
		RootCAs:       pool,
		DialContext: func(ctx context.Context, _ string, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", localAddr)
		},
	})
	if err != nil {
		t.Fatalf("NewNetProber: %v", err)
	}
	return prober
}

type apiClient struct {
	t         *testing.T
	baseURL   string
	http      *http.Client
	csrfToken string
	userAgent string
}

func newAPIClient(t *testing.T, adminAddr string) *apiClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	return &apiClient{
		t:       t,
		baseURL: "http://" + adminAddr,
		http: &http.Client{
			Jar:     jar,
			Timeout: 10 * time.Second,
		},
	}
}

func (c *apiClient) do(method, path string, body any, sendCSRF bool) (*http.Response, []byte) {
	c.t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal %s %s: %v", method, path, err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	if err != nil {
		c.t.Fatalf("NewRequest %s %s: %v", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if sendCSRF && c.csrfToken != "" {
		req.Header.Set(auth.CSRFHeaderName, c.csrfToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("HTTP %s %s: %v", method, path, err)
	}
	for _, ck := range resp.Cookies() {
		if ck.Name == auth.CSRFCookieName && ck.Value != "" && ck.MaxAge >= 0 {
			c.csrfToken = ck.Value
		}
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		c.t.Fatalf("read body %s %s: %v", method, path, err)
	}
	return resp, raw
}

func (c *apiClient) sessionCookieValue() string {
	c.t.Helper()
	u, err := url.Parse(c.baseURL + "/")
	if err != nil {
		c.t.Fatalf("parse baseURL: %v", err)
	}
	for _, ck := range c.http.Jar.Cookies(u) {
		if ck.Name == auth.SessionCookieName {
			return ck.Value
		}
	}
	return ""
}

func (c *apiClient) mustJSON(method, path string, body any, wantStatus int, dst any) []byte {
	c.t.Helper()
	resp, raw := c.do(method, path, body, true)
	if resp.StatusCode != wantStatus {
		c.t.Fatalf("%s %s status = %d, want %d; body=%s", method, path, resp.StatusCode, wantStatus, string(raw))
	}
	if dst != nil {
		if err := json.Unmarshal(raw, dst); err != nil {
			c.t.Fatalf("decode %s %s: %v; body=%s", method, path, err, string(raw))
		}
	}
	return raw
}

func TestWaygatedEndToEndJourney(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()

	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeCertDir := filepath.Join(baseDir, "node-certs")
	subPrefix := "edge-sub-test"

	// Dynamically generate bot token & admin passwords (never hardcoded secrets).
	tgToken := "test-bot-token-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	tgTokenFile := filepath.Join(baseDir, "telegram.token")
	if err := os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600); err != nil {
		t.Fatalf("write telegram token: %v", err)
	}
	const allowedChatID int64 = 77001122
	const deniedChatID int64 = 99001122
	mockTG := newMockTelegramServer(t, tgToken)

	// Local probe HTTP server representing external IP echo endpoint reached through exit agent's SOCKS5 prober.
	probeTargetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("203.0.113.50\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(probeTargetSrv.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   subPrefix,
		"probe_url":    "http://198.51.100.99/ip",
		"telegram": map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedChatID},
		},
	})

	// =========================================================================
	// 1. CLI lifecycle: version, pki init, pki issue-node, admin init, reset-password
	// =========================================================================
	var out, errBuf bytes.Buffer
	if code := run([]string{"version"}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("CLI version failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), fmt.Sprintf("web_embedded=%t", web.Embedded())) {
		t.Fatalf("CLI version missing web_embedded: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("CLI pki init failed (%d): %s", code, errBuf.String())
	}
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		if code := run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("CLI pki issue-node %s failed (%d): %s", nodeName, code, errBuf.String())
		}
	}

	initialPwd := randomTestPassword(t)
	finalPwd := randomTestPassword(t)

	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(initialPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("CLI admin init failed (%d): %s", code, errBuf.String())
	}

	// Verify admin reset-password rotates password & revokes sessions before starting App.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"admin", "reset-password", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(finalPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("CLI admin reset-password failed (%d): %s", code, errBuf.String())
	}

	// =========================================================================
	// Start TWO real mTLS waygate-agent servers (exit-1 & relay-1) + real waygated App
	// =========================================================================
	caCertPath := filepath.Join(pkiDir, "ca.crt")
	exitAgent := startE2EAgent(
		t, "exit",
		caCertPath,
		filepath.Join(nodeCertDir, "exit-1.crt"),
		filepath.Join(nodeCertDir, "exit-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"2.50",
	)
	relayAgent := startE2EAgent(
		t, "relay",
		caCertPath,
		filepath.Join(nodeCertDir, "relay-1.crt"),
		filepath.Join(nodeCertDir, "relay-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.60",
	)

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	if err != nil {
		t.Fatalf("config.LoadWithEnv: %v", err)
	}
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	// Controllable clock so TOTP enable -> subsequent login never collides on the same 30s replay step.
	var clockMu sync.Mutex
	curTime := time.Now().UTC()
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		curTime = curTime.Add(d)
		clockMu.Unlock()
	}

	tlsIPProber := startTLSProbeTarget(t)
	app, err := NewApp(
		cfg,
		WithClock(clockFn),
		WithListeners(adminLn, subLn),
		WithIPProber(tlsIPProber),
		WithTelegramBaseURL(mockTG.srv.URL),
		WithTelegramPollTimeout(1*time.Second),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		t.Fatalf("App.Start: %v", err)
	}
	appClosed := false
	closeApp := func() {
		if appClosed {
			return
		}
		appClosed = true
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Close(shutCtx); err != nil {
			t.Errorf("App.Close: %v", err)
		}
	}
	t.Cleanup(closeApp)

	api := newAPIClient(t, app.AdminAddr())

	// =========================================================================
	// 2. Admin login + CSRF enforcement + TOTP 2FA setup/enable/challenge/verify + audit
	// =========================================================================
	// Old password must fail after reset-password.
	oldLoginResp, _ := api.do(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": initialPwd,
	}, false)
	if oldLoginResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d, want 401", oldLoginResp.StatusCode)
	}

	var loginRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": finalPwd,
	}, http.StatusOK, &loginRes)
	if !loginRes.Authenticated || loginRes.CSRFToken == "" {
		t.Fatalf("unexpected login response: %+v", loginRes)
	}
	api.csrfToken = loginRes.CSRFToken

	// CSRF enforcement: unsafe request WITHOUT X-Waygate-CSRF -> 403!
	noCSRFResp, _ := api.do(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, false)
	if noCSRFResp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST without CSRF status = %d, want 403", noCSRFResp.StatusCode)
	}

	// TOTP setup & enable with valid CSRF token -> 200!
	var totpSetup server.TOTPSetupResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, http.StatusOK, &totpSetup)
	if totpSetup.Secret == "" || !strings.HasPrefix(totpSetup.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("unexpected TOTP setup response: %+v", totpSetup)
	}
	if !strings.Contains(totpSetup.QRSVG, "<svg") || !strings.Contains(totpSetup.QRSVG, "</svg>") {
		t.Fatalf("expected non-empty inline SVG in TOTP setup qr_svg, got %q", totpSetup.QRSVG)
	}
	enableCode, err := auth.GenerateTOTPCode(totpSetup.Secret, clockFn())
	if err != nil {
		t.Fatalf("GenerateTOTPCode(enable): %v", err)
	}
	sessBeforeEnable := api.sessionCookieValue()
	if sessBeforeEnable == "" {
		t.Fatalf("expected active session cookie before TOTP enable")
	}
	var totpEnable server.TOTPEnableResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": enableCode}, http.StatusOK, &totpEnable)
	if !totpEnable.TOTPEnabled || len(totpEnable.RecoveryCodes) != auth.RecoveryCodeCount || totpEnable.CSRFToken == "" {
		t.Fatalf("unexpected TOTP enable response: %+v", totpEnable)
	}
	if totpEnable.CSRFToken == loginRes.CSRFToken {
		t.Fatalf("expected TOTP enable to rotate csrf_token")
	}
	sessAfterEnable := api.sessionCookieValue()
	if sessAfterEnable == "" || sessAfterEnable == sessBeforeEnable {
		t.Fatalf("expected TOTP enable to rotate session cookie")
	}
	api.csrfToken = totpEnable.CSRFToken

	// Old session cookie MUST be rejected with 401 after TOTP enable rotation.
	staleReq, err := http.NewRequest(http.MethodGet, "http://"+app.AdminAddr()+"/api/v1/auth/me", nil)
	if err != nil {
		t.Fatalf("NewRequest stale /auth/me: %v", err)
	}
	staleReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessBeforeEnable})
	staleResp, err := (&http.Client{Timeout: 5 * time.Second}).Do(staleReq)
	if err != nil {
		t.Fatalf("stale /auth/me request: %v", err)
	}
	_ = staleResp.Body.Close()
	if staleResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stale session after TOTP enable status = %d, want 401", staleResp.StatusCode)
	}

	// Rotated session + fresh CSRF token succeed on /auth/me and /auth/logout.
	var meAfterEnable server.MeResponse
	api.mustJSON(http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK, &meAfterEnable)
	if !meAfterEnable.Admin.TOTPEnabled || meAfterEnable.CSRFToken != totpEnable.CSRFToken {
		t.Fatalf("unexpected /auth/me after TOTP enable: %+v", meAfterEnable)
	}

	// Logout, advance clock by 35s to next TOTP window, and verify 2FA login challenge + verify flow!
	api.mustJSON(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, http.StatusOK, nil)
	api.csrfToken = ""
	advanceClock(35 * time.Second)

	var challengeRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": finalPwd,
	}, http.StatusOK, &challengeRes)
	if challengeRes.Authenticated || !challengeRes.TOTPRequired || challengeRes.ChallengeToken == "" {
		t.Fatalf("expected TOTP challenge response, got %+v", challengeRes)
	}

	loginCode, err := auth.GenerateTOTPCode(totpSetup.Secret, clockFn())
	if err != nil {
		t.Fatalf("GenerateTOTPCode(login): %v", err)
	}
	var totpDone server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": challengeRes.ChallengeToken,
		"code":            loginCode,
	}, http.StatusOK, &totpDone)
	if !totpDone.Authenticated || totpDone.CSRFToken == "" || totpDone.Admin == nil || !totpDone.Admin.TOTPEnabled {
		t.Fatalf("unexpected TOTP completion response: %+v", totpDone)
	}
	api.csrfToken = totpDone.CSRFToken

	// Audit log contains auth/TOTP events and NEVER leaks secrets.
	var auditList struct {
		Items []server.AuditDTO `json:"items"`
	}
	auditRaw := api.mustJSON(http.MethodGet, "/api/v1/audit?limit=50", nil, http.StatusOK, &auditList)
	if len(auditList.Items) == 0 {
		t.Fatalf("expected audit entries after login & TOTP")
	}
	if strings.Contains(string(auditRaw), finalPwd) || strings.Contains(string(auditRaw), totpSetup.Secret) {
		t.Fatalf("audit log leaked password or TOTP secret")
	}

	// =========================================================================
	// 3. Create exit & relay nodes via Admin API -> sync & reconcile -> verify real mTLS agents
	// =========================================================================
	exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
	relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

	var exitNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"role":                "exit",
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": exitPriv,
		"reality_public_key":  exitPub,
		"reality_short_id":    exitSID,
		"host_label_base":     "Exit",
		"enabled":             true,
	}, http.StatusCreated, &exitNode)

	var relayNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          relayAgent.addr,
		"public_ipv4":         "198.51.100.20",
		"public_ipv6":         "2001:db8::20",
		"reality_mode":        "self_steal",
		"reality_sni":         "relay.example.com",
		"cover_tls_port":      9443,
		"relay_slot_ports":    map[string]int{"1": 8445},
		"reality_private_key": relayPriv,
		"reality_public_key":  relayPub,
		"reality_short_id":    relaySID,
		"host_label_base":     "Relay",
		"enabled":             true,
	}, http.StatusCreated, &relayNode)

	// Sync exit & relay individually via Admin API, then ReconcileCluster.
	var exitSyncResp, relaySyncResp server.NodeSyncResponse
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, &exitSyncResp)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", relayNode.ID), map[string]any{}, http.StatusOK, &relaySyncResp)
	if !exitSyncResp.OK || len(exitSyncResp.ConfigHash) != 64 || !relaySyncResp.OK || len(relaySyncResp.ConfigHash) != 64 {
		t.Fatalf("unexpected node sync responses: exit=%+v relay=%+v", exitSyncResp, relaySyncResp)
	}
	if err := app.Syncer().ReconcileCluster(appCtx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}

	// Verify BOTH mTLS agents received valid Xray configs: transit-v4/v6 on exit, slot-0 on relay.
	var exitCfg, relayCfg xray.Config
	if err := json.Unmarshal(exitAgent.runner.LastConfig(), &exitCfg); err != nil {
		t.Fatalf("parse exit Xray config: %v", err)
	}
	if err := json.Unmarshal(relayAgent.runner.LastConfig(), &relayCfg); err != nil {
		t.Fatalf("parse relay Xray config: %v", err)
	}
	assertHasInbound(t, exitCfg, "transit-v4")
	assertHasInbound(t, exitCfg, "transit-v6")
	assertHasInbound(t, exitCfg, "direct-v4")
	assertHasInbound(t, relayCfg, "slot-0-v4")
	assertHasInbound(t, relayCfg, "slot-0-v6")

	// Verify last_config_hash persisted in SQLite.
	storedExit, err := app.Store().GetNodeByID(appCtx, exitNode.ID)
	if err != nil || storedExit.LastConfigHash != exitSyncResp.ConfigHash {
		t.Fatalf("stored exit last_config_hash = %q, want %q (err=%v)", storedExit.LastConfigHash, exitSyncResp.ConfigHash, err)
	}
	storedRelay, err := app.Store().GetNodeByID(appCtx, relayNode.ID)
	if err != nil || storedRelay.LastConfigHash != relaySyncResp.ConfigHash {
		t.Fatalf("stored relay last_config_hash = %q, want %q (err=%v)", storedRelay.LastConfigHash, relaySyncResp.ConfigHash, err)
	}

	// =========================================================================
	// 4. Create user -> live sync to agents (WITHOUT /nodes/{id}/sync) -> fetch ALL 4 sub formats
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	var alice server.UserDTO
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":            "alice",
		"traffic_limit_bytes": int64(100 << 30),
		"assigned_slot":       0,
		"allow_direct":        true,
	}, http.StatusCreated, &alice)
	if alice.VLESSUUID == "" || alice.SubToken == "" {
		t.Fatalf("unexpected user DTO: %+v", alice)
	}

	// Verify live user sync pushed alice ONCE to BOTH agents automatically (via server -> nodeControllerAdapter.SyncUsersLive)
	// without ever calling /nodes/{id}/sync or touching transit-* inbounds.
	assertAgentGRPCAdded(t, exitAgent.grpc, "alice", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "alice", "slot-0-v4")
	if got := exitAgent.grpc.CountCalls("add", "alice", "direct-v4"); got != 1 {
		t.Fatalf("expected exactly 1 live AddUser on exit direct-v4 (no duplicate sync), got %d", got)
	}
	if got := relayAgent.grpc.CountCalls("add", "alice", "slot-0-v4"); got != 1 {
		t.Fatalf("expected exactly 1 live AddUser on relay slot-0-v4 (no duplicate sync), got %d", got)
	}
	assertNoProtectedInboundTouched(t, exitAgent.grpc)
	assertNoProtectedInboundTouched(t, relayAgent.grpc)

	var userCreateAudit struct {
		Items []server.AuditDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/audit?action=user.create&limit=5", nil, http.StatusOK, &userCreateAudit)
	if len(userCreateAudit.Items) == 0 {
		t.Fatalf("expected user.create audit entry")
	}
	var createMeta map[string]any
	if err := json.Unmarshal(userCreateAudit.Items[0].Meta, &createMeta); err != nil || createMeta["live_sync_ok"] != true {
		t.Fatalf("expected user.create audit with live_sync_ok=true, got meta=%s (err=%v)", string(userCreateAudit.Items[0].Meta), err)
	}

	// Admin subscription preview endpoint includes inline SVG QR.
	var subPreview server.SubscriptionPreviewDTO
	api.mustJSON(http.MethodGet, fmt.Sprintf("/api/v1/users/%d/subscription", alice.ID), nil, http.StatusOK, &subPreview)
	if !strings.Contains(subPreview.QRSVG, "<svg") || !strings.Contains(subPreview.SubURL, "/"+subPrefix+"/"+alice.SubToken) {
		t.Fatalf("unexpected subscription preview: %+v", subPreview)
	}

	// Fetch ALL 4 subscription formats from the physically isolated Subscription listener!
	subBase := "http://" + app.SubAddr()
	subClient := &http.Client{Timeout: 5 * time.Second}
	subPath := fmt.Sprintf("/%s/%s", subPrefix, alice.SubToken)

	// 4a. VLESS base64
	vlessResp, vlessBody := httpGet(t, subClient, subBase+subPath+"?format=vless")
	if vlessResp.StatusCode != http.StatusOK {
		t.Fatalf("sub vless status = %d, body=%s", vlessResp.StatusCode, string(vlessBody))
	}
	if vlessResp.Header.Get("Subscription-Userinfo") == "" || vlessResp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("missing required subscription headers: %v", vlessResp.Header)
	}
	decodedVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(vlessBody)))
	if err != nil {
		t.Fatalf("base64 decode vless sub: %v", err)
	}
	if !strings.Contains(string(decodedVLESS), "vless://"+alice.VLESSUUID+"@") {
		t.Fatalf("vless subscription missing alice UUID: %s", string(decodedVLESS))
	}

	// 4b. sing-box JSON
	sbResp, sbBody := httpGet(t, subClient, subBase+subPath+"?format=singbox")
	if sbResp.StatusCode != http.StatusOK {
		t.Fatalf("sub singbox status = %d", sbResp.StatusCode)
	}
	var sbDoc map[string]any
	if err := json.Unmarshal(sbBody, &sbDoc); err != nil || !strings.Contains(string(sbBody), alice.VLESSUUID) {
		t.Fatalf("invalid sing-box JSON (err=%v)", err)
	}

	// 4c. Clash YAML
	clashResp, clashBody := httpGet(t, subClient, subBase+subPath+"?format=clash")
	if clashResp.StatusCode != http.StatusOK || !strings.Contains(string(clashBody), "proxies:") || !strings.Contains(string(clashBody), alice.VLESSUUID) {
		t.Fatalf("invalid clash YAML (status=%d)", clashResp.StatusCode)
	}

	// 4d. HTML with embedded SVG QR
	htmlResp, htmlBody := httpGet(t, subClient, subBase+subPath+"?format=html")
	if htmlResp.StatusCode != http.StatusOK || !strings.Contains(string(htmlBody), "<svg") || !strings.Contains(string(htmlBody), "alice") {
		t.Fatalf("invalid HTML subscription (status=%d)", htmlResp.StatusCode)
	}

	// Subscription listener isolation: /healthz -> 200, admin routes -> 404!
	hzResp, _ := httpGet(t, subClient, subBase+"/healthz")
	if hzResp.StatusCode != http.StatusOK {
		t.Fatalf("sub /healthz status = %d, want 200", hzResp.StatusCode)
	}
	for _, forbiddenPath := range []string{"/api/v1/health", "/api/v1/users"} {
		resp404, _ := httpGet(t, subClient, subBase+forbiddenPath)
		if resp404.StatusCode != http.StatusNotFound {
			t.Fatalf("sub %s status = %d, want 404", forbiddenPath, resp404.StatusCode)
		}
	}

	// =========================================================================
	// 5. Disable user -> auto live sync RemoveUser -> verify ALL 4 formats return zero active proxy nodes
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", alice.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &alice)
	if alice.Status != "disabled" {
		t.Fatalf("alice status = %q, want disabled", alice.Status)
	}
	assertAgentGRPCRemoved(t, exitAgent.grpc, "alice")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "alice")

	for _, fmtName := range []string{"vless", "singbox", "clash"} {
		resp, body := httpGet(t, subClient, subBase+subPath+"?format="+fmtName)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("disabled user format=%s status = %d, want 403", fmtName, resp.StatusCode)
		}
		if strings.Contains(string(body), alice.VLESSUUID) || strings.Contains(string(body), "vless://") {
			t.Fatalf("disabled user format=%s leaked proxy endpoint", fmtName)
		}
	}
	disHTMLResp, disHTMLBody := httpGet(t, subClient, subBase+subPath+"?format=html")
	if disHTMLResp.StatusCode != http.StatusOK {
		t.Fatalf("disabled user format=html status = %d, want 200", disHTMLResp.StatusCode)
	}
	if strings.Contains(string(disHTMLBody), "vless://") || !strings.Contains(strings.ToLower(string(disHTMLBody)), "disabled") {
		t.Fatalf("disabled user HTML unexpected: %s", string(disHTMLBody))
	}

	// Re-enable alice for metrics & traffic accounting check.
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", alice.ID), map[string]any{
		"status": "active",
	}, http.StatusOK, &alice)

	// =========================================================================
	// 6. Metrics cycle + traffic delta + alert rule firing + Telegram alert & read-only commands
	// =========================================================================
	relayAgent.grpc.SetTraffic([]proto.UserTrafficDelta{
		{Email: "alice", UplinkBytes: 1_024_000, DownlinkBytes: 4_096_000},
	})

	var ruleDTO server.AlertRuleDTO
	api.mustJSON(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "High Load",
		"metric":       "load1",
		"operator":     ">",
		"threshold":    1.0,
		"duration_sec": 0,
		"severity":     "critical",
		"enabled":      true,
	}, http.StatusCreated, &ruleDTO)

	if _, err := app.Collector().CollectOnce(appCtx); err != nil {
		t.Fatalf("Collector.CollectOnce: %v", err)
	}

	var summary server.MetricsSummaryResponse
	api.mustJSON(http.MethodGet, "/api/v1/metrics/summary", nil, http.StatusOK, &summary)
	if len(summary.Nodes) != 2 || summary.ActiveAlertsCount < 1 || summary.ActiveUsers != 1 {
		t.Fatalf("unexpected metrics summary: %+v", summary)
	}
	foundExitMetrics := false
	for _, n := range summary.Nodes {
		if n.NodeID == exitNode.ID {
			foundExitMetrics = true
			if !n.XrayUp || n.Load1 < 2.0 || n.MemTotalBytes == 0 || n.DiskUsedPct < 39.0 {
				t.Fatalf("unexpected exit node metrics: %+v", n)
			}
		}
	}
	if !foundExitMetrics {
		t.Fatalf("exit node missing from metrics summary")
	}

	var tsResp server.MetricsTimeseriesResponse
	api.mustJSON(http.MethodGet, fmt.Sprintf("/api/v1/metrics/timeseries?node_id=%d&range=1h", exitNode.ID), nil, http.StatusOK, &tsResp)
	if len(tsResp.Points) == 0 {
		t.Fatalf("expected non-empty timeseries points for exit node")
	}

	// Verify user traffic delta persisted into traffic_used_bytes.
	var usersList struct {
		Items []server.UserDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/users", nil, http.StatusOK, &usersList)
	if len(usersList.Items) != 1 || usersList.Items[0].TrafficUsedBytes != 5_120_000 {
		t.Fatalf("expected alice traffic_used_bytes=5120000, got %+v", usersList.Items)
	}

	// Verify alert event firing & delivered to mock Telegram server.
	var alertEvents struct {
		Items []server.AlertEventDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &alertEvents)
	if len(alertEvents.Items) == 0 || alertEvents.Items[0].State != "firing" || alertEvents.Items[0].RuleName != "High Load" {
		t.Fatalf("unexpected firing alert events: %+v", alertEvents.Items)
	}

	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == allowedChatID && strings.Contains(m.Text, "FIRING") && strings.Contains(m.Text, "High Load")
	})

	// Test Telegram read-only commands (/status, /nodes, /alerts) + fail-closed unauthorized chat silence.
	mockTG.EnqueueCommand(100, deniedChatID, "/status")
	mockTG.EnqueueCommand(101, allowedChatID, "/status")
	mockTG.EnqueueCommand(102, allowedChatID, "/nodes")
	mockTG.EnqueueCommand(103, allowedChatID, "/alerts")

	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == allowedChatID && strings.Contains(m.Text, "Cluster Status")
	})
	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == allowedChatID && strings.Contains(m.Text, "exit-1") && strings.Contains(m.Text, "relay-1")
	})
	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == allowedChatID && strings.Contains(m.Text, "Active Alerts") && strings.Contains(m.Text, "High Load")
	})
	for _, msg := range mockTG.SentMessages() {
		if msg.ChatID == deniedChatID {
			t.Fatalf("unauthorized Telegram chat %d received reply: %q", deniedChatID, msg.Text)
		}
	}

	// =========================================================================
	// 7. Exit-upstream lifecycle: create -> probe (via exit agent) -> apply -> rollback
	// =========================================================================
	var createdUp server.UpstreamDTO
	api.mustJSON(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]string{
		"name":       "edge-socks",
		"raw_config": "socks5://203.0.113.50:1080#edge-socks",
	}, http.StatusCreated, &createdUp)
	if createdUp.Protocol != "socks" || createdUp.Slot != 1 {
		t.Fatalf("unexpected upstream DTO: %+v", createdUp)
	}

	var probeRes struct {
		OK       bool   `json:"ok"`
		RTTMs    int64  `json:"rtt_ms"`
		EgressIP string `json:"egress_ip"`
		Error    string `json:"error"`
	}
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/slots/1/upstreams/%d/probe", createdUp.ID), map[string]string{
		"probe_url": "http://198.51.100.99/ip",
	}, http.StatusOK, &probeRes)
	if !probeRes.OK || probeRes.EgressIP != "203.0.113.50" {
		t.Fatalf("unexpected probe response: %+v", probeRes)
	}
	exitAgent.launcher.mu.Lock()
	probedCount := exitAgent.launcher.probeCount
	lastProbeRaw := string(exitAgent.launcher.lastProbeConf)
	exitAgent.launcher.mu.Unlock()
	if probedCount == 0 || !strings.Contains(lastProbeRaw, "203.0.113.50") {
		t.Fatalf("expected exit agent isolated prober to execute socks5 probe; count=%d", probedCount)
	}

	// Apply upstream on slot 1 (with optional label) -> reconciles BOTH exit & relay agents.
	var appliedSlot server.SlotDTO
	api.mustJSON(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":        "upstream",
		"upstream_id": createdUp.ID,
		"label":       "US Socks",
	}, http.StatusOK, &appliedSlot)
	if appliedSlot.Mode != "upstream" || appliedSlot.ActiveUpstreamID == nil || *appliedSlot.ActiveUpstreamID != createdUp.ID || appliedSlot.Label != "US Socks" {
		t.Fatalf("unexpected applied slot: %+v", appliedSlot)
	}
	if !strings.Contains(string(exitAgent.runner.LastConfig()), `"egress-1"`) || !strings.Contains(string(exitAgent.runner.LastConfig()), `"203.0.113.50"`) {
		t.Fatalf("exit config missing applied egress-1 upstream")
	}
	if !strings.Contains(string(relayAgent.runner.LastConfig()), `"slot-1-v4"`) {
		t.Fatalf("relay config missing slot-1-v4 after slot 1 apply")
	}

	// Rollback slot 1 -> reverts to blackhole & reconciles BOTH agents.
	var rolledSlot server.SlotDTO
	api.mustJSON(http.MethodPost, "/api/v1/slots/1/rollback", map[string]any{}, http.StatusOK, &rolledSlot)
	if rolledSlot.Mode != "blackhole" || rolledSlot.ActiveUpstreamID != nil {
		t.Fatalf("unexpected rolled-back slot: %+v", rolledSlot)
	}
	if strings.Contains(string(relayAgent.runner.LastConfig()), `"slot-1-v4"`) {
		t.Fatalf("relay config still contains slot-1-v4 after rollback")
	}

	// =========================================================================
	// 8. IP checks + IP rotation wizard (plan -> gate -> cutover -> verify; second -> rollback)
	// =========================================================================
	var checksResp struct {
		Items []server.IPCheckDTO `json:"items"`
	}
	api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{}, http.StatusOK, &checksResp)
	if len(checksResp.Items) < 4 {
		t.Fatalf("expected >=4 IP checks across dual-stack exit+relay, got %d", len(checksResp.Items))
	}
	for _, c := range checksResp.Items {
		if !c.OK {
			t.Fatalf("expected passing TLS IP check, got %+v", c)
		}
	}

	// Rotation 1: plan -> gate -> cutover -> verify.
	var rot1 server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":  exitNode.ID,
		"new_ipv4": "203.0.113.10",
	}, http.StatusCreated, &rot1)
	if rot1.State != "planned" || rot1.OldIPv4 != "198.51.100.10" || rot1.NewIPv4 != "203.0.113.10" {
		t.Fatalf("unexpected planned rotation: %+v", rot1)
	}

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	if rot1.State != "gated" {
		t.Fatalf("expected gated state, got %+v", rot1)
	}

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	if rot1.State != "verifying" {
		t.Fatalf("expected verifying state, got %+v", rot1)
	}

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/verify", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	if rot1.State != "completed" {
		t.Fatalf("expected completed state, got %+v", rot1)
	}
	if !strings.Contains(string(relayAgent.runner.LastConfig()), `"203.0.113.10"`) {
		t.Fatalf("relay transit config was not updated to new exit IP 203.0.113.10")
	}

	// Rotation 2: plan -> gate -> cutover -> rollback restores 203.0.113.10!
	var rot2 server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":  exitNode.ID,
		"new_ipv4": "192.0.2.99",
	}, http.StatusCreated, &rot2)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	if rot2.State != "verifying" {
		t.Fatalf("rot2 cutover state = %q, want verifying", rot2.State)
	}
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/rollback", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	if rot2.State != "rolled_back" {
		t.Fatalf("rot2 rollback state = %q, want rolled_back", rot2.State)
	}

	exitAfterRB, err := app.Store().GetNodeByID(appCtx, exitNode.ID)
	if err != nil || exitAfterRB.PublicIPv4 != "203.0.113.10" {
		t.Fatalf("exit IP after rollback = %q, want 203.0.113.10 (err=%v)", exitAfterRB.PublicIPv4, err)
	}
	if !strings.Contains(string(relayAgent.runner.LastConfig()), `"203.0.113.10"`) {
		t.Fatalf("relay transit config not restored to 203.0.113.10 after IP rollback")
	}

	// =========================================================================
	// 9. Embedded SPA check & JSON 404 guarantee on /api/v1/nonexistent
	// =========================================================================
	rootResp, rootBody := httpGet(t, api.http, "http://"+app.AdminAddr()+"/")
	if web.Embedded() {
		if rootResp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(string(rootBody)), "<html") {
			t.Fatalf("embedded SPA GET / status=%d body=%q", rootResp.StatusCode, string(rootBody))
		}
		if rootResp.Header.Get("Content-Security-Policy") == "" {
			t.Fatalf("embedded SPA missing Content-Security-Policy header")
		}
	} else {
		if rootResp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("non-embedded GET / status = %d, want 503", rootResp.StatusCode)
		}
	}

	nfResp, nfBody := httpGet(t, api.http, "http://"+app.AdminAddr()+"/api/v1/nonexistent")
	if nfResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /api/v1/nonexistent status = %d, want 404", nfResp.StatusCode)
	}
	if !strings.HasPrefix(nfResp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("/api/v1/nonexistent Content-Type = %q, want application/json", nfResp.Header.Get("Content-Type"))
	}
	var errEnv map[string]string
	if err := json.Unmarshal(nfBody, &errEnv); err != nil || errEnv["code"] != "not_found" {
		t.Fatalf("unexpected /api/v1/nonexistent JSON: %s", string(nfBody))
	}

	// Verify clean shutdown with no hung goroutines.
	api.http.CloseIdleConnections()
	subClient.CloseIdleConnections()
	closeApp()
	exitAgent.cancel()
	relayAgent.cancel()
	<-exitAgent.done
	<-relayAgent.done
	if exitAgent.serveErr != nil {
		t.Fatalf("exit agent serve error: %v", exitAgent.serveErr)
	}
	if relayAgent.serveErr != nil {
		t.Fatalf("relay agent serve error: %v", relayAgent.serveErr)
	}

	// Allow HTTP transport idle-conn goroutines a brief moment to settle.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baselineGoroutines+12 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if cur := runtime.NumGoroutine(); cur > baselineGoroutines+12 {
		t.Fatalf("potential goroutine leak after shutdown: baseline=%d current=%d", baselineGoroutines, cur)
	}
}

func TestWaygatedTOTPSessionRotationAndSecureCookiesE2E(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":       dataDir,
		"secure_cookies": "always",
	})

	adminPwd := randomTestPassword(t)
	var out, errBuf bytes.Buffer
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(adminPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	if err != nil {
		t.Fatalf("config.LoadWithEnv: %v", err)
	}
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	var clockMu sync.Mutex
	curTime := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		curTime = curTime.Add(d)
		clockMu.Unlock()
	}

	app, err := NewApp(
		cfg,
		WithClock(clockFn),
		WithListeners(adminLn, subLn),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		t.Fatalf("App.Start: %v", err)
	}
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Close(shutCtx); err != nil {
			t.Errorf("App.Close: %v", err)
		}
	})

	// Raw HTTP client (without cookiejar) so we can inspect Secure cookies over loopback HTTP
	// and explicitly test stale vs rotated session cookies.
	rawClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(rawClient.CloseIdleConnections)
	adminBase := "http://" + app.AdminAddr()

	doRaw := func(method, path string, body any, sessCookie, csrf string) (*http.Response, []byte) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			if mErr != nil {
				t.Fatalf("marshal %s %s: %v", method, path, mErr)
			}
			reader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequest(method, adminBase+path, reader)
		if rErr != nil {
			t.Fatalf("NewRequest %s %s: %v", method, path, rErr)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if sessCookie != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessCookie})
		}
		if csrf != "" {
			req.Header.Set(auth.CSRFHeaderName, csrf)
		}
		resp, dErr := rawClient.Do(req)
		if dErr != nil {
			t.Fatalf("HTTP %s %s: %v", method, path, dErr)
		}
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			t.Fatalf("read %s %s: %v", method, path, readErr)
		}
		return resp, raw
	}

	assertSessionAndCSRFCookiesSecure := func(resp *http.Response, step string) (sessVal, csrfVal string) {
		t.Helper()
		var gotSess, gotCSRF *http.Cookie
		for _, ck := range resp.Cookies() {
			switch ck.Name {
			case auth.SessionCookieName:
				gotSess = ck
			case auth.CSRFCookieName:
				gotCSRF = ck
			}
		}
		if gotSess == nil || gotCSRF == nil {
			t.Fatalf("%s: expected both %s and %s cookies, got %v", step, auth.SessionCookieName, auth.CSRFCookieName, resp.Cookies())
		}
		if !gotSess.Secure || !gotSess.HttpOnly || gotSess.SameSite != http.SameSiteStrictMode {
			t.Fatalf("%s: session cookie missing Secure/HttpOnly/SameSite=Strict: %+v", step, gotSess)
		}
		if !gotCSRF.Secure || gotCSRF.HttpOnly || gotCSRF.SameSite != http.SameSiteStrictMode {
			t.Fatalf("%s: CSRF cookie missing Secure/non-HttpOnly/SameSite=Strict: %+v", step, gotCSRF)
		}
		return gotSess.Value, gotCSRF.Value
	}

	// 1. Login with secure_cookies="always" -> emits Secure flag on both session & CSRF cookies.
	loginResp, loginRaw := doRaw(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "")
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", loginResp.StatusCode, string(loginRaw))
	}
	sess1, csrfCookie1 := assertSessionAndCSRFCookiesSecure(loginResp, "login")
	var loginRes server.LoginResponse
	if err := json.Unmarshal(loginRaw, &loginRes); err != nil || !loginRes.Authenticated || loginRes.CSRFToken != csrfCookie1 {
		t.Fatalf("unexpected login response: %+v (err=%v)", loginRes, err)
	}

	// 2. TOTP setup & enable -> rotates session cookie + returns fresh csrf_token + Secure cookies.
	setupResp, setupRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, sess1, loginRes.CSRFToken)
	if setupResp.StatusCode != http.StatusOK {
		t.Fatalf("totp setup status = %d, body=%s", setupResp.StatusCode, string(setupRaw))
	}
	var setupRes server.TOTPSetupResponse
	if err := json.Unmarshal(setupRaw, &setupRes); err != nil || setupRes.Secret == "" {
		t.Fatalf("decode totp setup: %v (%s)", err, string(setupRaw))
	}

	enableCode, err := auth.GenerateTOTPCode(setupRes.Secret, clockFn())
	if err != nil {
		t.Fatalf("GenerateTOTPCode(enable): %v", err)
	}
	enableResp, enableRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{
		"code": enableCode,
	}, sess1, loginRes.CSRFToken)
	if enableResp.StatusCode != http.StatusOK {
		t.Fatalf("totp enable status = %d, body=%s", enableResp.StatusCode, string(enableRaw))
	}
	sess2, csrfCookie2 := assertSessionAndCSRFCookiesSecure(enableResp, "totp/enable")
	var enableRes server.TOTPEnableResponse
	if err := json.Unmarshal(enableRaw, &enableRes); err != nil || !enableRes.TOTPEnabled || enableRes.CSRFToken != csrfCookie2 {
		t.Fatalf("unexpected totp enable response: %+v (err=%v)", enableRes, err)
	}
	if sess2 == "" || sess2 == sess1 {
		t.Fatalf("totp/enable did not rotate session cookie")
	}
	if enableRes.CSRFToken == "" || enableRes.CSRFToken == loginRes.CSRFToken {
		t.Fatalf("totp/enable did not rotate csrf_token")
	}

	// Old session cookie MUST be rejected with 401; new session + old CSRF MUST be rejected with 403.
	if resp, _ := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess1, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after totp/enable status = %d, want 401", resp.StatusCode)
	}
	if resp, _ := doRaw(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, sess2, loginRes.CSRFToken); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("new session + old CSRF status = %d, want 403", resp.StatusCode)
	}

	// New session succeeds on /auth/me and refreshes Secure CSRF cookie.
	meResp, meRaw := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess2, "")
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("new session /auth/me status = %d, body=%s", meResp.StatusCode, string(meRaw))
	}
	var meRes server.MeResponse
	if err := json.Unmarshal(meRaw, &meRes); err != nil || !meRes.Admin.TOTPEnabled || meRes.CSRFToken != enableRes.CSRFToken {
		t.Fatalf("unexpected /auth/me response: %+v (err=%v)", meRes, err)
	}
	foundSecureCSRF := false
	for _, ck := range meResp.Cookies() {
		if ck.Name == auth.CSRFCookieName && ck.Secure {
			foundSecureCSRF = true
		}
	}
	if !foundSecureCSRF {
		t.Fatalf("/auth/me did not emit Secure CSRF cookie under secure_cookies=always")
	}

	// 3. Advance clock to next TOTP step -> TOTP disable rotates session cookie + returns fresh csrf_token.
	advanceClock(35 * time.Second)
	disableCode, err := auth.GenerateTOTPCode(setupRes.Secret, clockFn())
	if err != nil {
		t.Fatalf("GenerateTOTPCode(disable): %v", err)
	}
	disableResp, disableRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": adminPwd,
		"code":     disableCode,
	}, sess2, enableRes.CSRFToken)
	if disableResp.StatusCode != http.StatusOK {
		t.Fatalf("totp disable status = %d, body=%s", disableResp.StatusCode, string(disableRaw))
	}
	sess3, csrfCookie3 := assertSessionAndCSRFCookiesSecure(disableResp, "totp/disable")
	var disableRes server.TOTPDisableResponse
	if err := json.Unmarshal(disableRaw, &disableRes); err != nil || disableRes.TOTPEnabled || disableRes.CSRFToken != csrfCookie3 {
		t.Fatalf("unexpected totp disable response: %+v (err=%v)", disableRes, err)
	}
	if sess3 == "" || sess3 == sess2 || sess3 == sess1 {
		t.Fatalf("totp/disable did not rotate session cookie")
	}
	if disableRes.CSRFToken == "" || disableRes.CSRFToken == enableRes.CSRFToken {
		t.Fatalf("totp/disable did not rotate csrf_token")
	}

	// Session from before disable MUST be rejected with 401.
	if resp, _ := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess2, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after totp/disable status = %d, want 401", resp.StatusCode)
	}

	// New session + fresh CSRF token succeed on /auth/me and /auth/logout.
	meResp2, meRaw2 := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess3, "")
	if meResp2.StatusCode != http.StatusOK {
		t.Fatalf("rotated session /auth/me after disable status = %d, body=%s", meResp2.StatusCode, string(meRaw2))
	}
	var meRes2 server.MeResponse
	if err := json.Unmarshal(meRaw2, &meRes2); err != nil || meRes2.Admin.TOTPEnabled {
		t.Fatalf("expected totp_enabled=false after disable, got %+v (err=%v)", meRes2, err)
	}
	logoutResp, logoutRaw := doRaw(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, sess3, disableRes.CSRFToken)
	if logoutResp.StatusCode != http.StatusOK {
		t.Fatalf("logout with rotated session+CSRF status = %d, body=%s", logoutResp.StatusCode, string(logoutRaw))
	}
	assertSessionAndCSRFCookiesSecure(logoutResp, "logout")
}

func TestWaygatedCloudDNSRotationAndZeroDeltaQuotasE2E(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()

	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeCertDir := filepath.Join(baseDir, "node-certs")
	subPrefix := "quota-sub-test"

	// Mock combined Hetzner Cloud + Cloudflare API v4 server (disjoint paths).
	var (
		cloudMu       sync.Mutex
		cfDNSIP       = "198.51.100.10"
		allocatedIPs  = map[int64]string{}
		releasedIPIDs = map[int64]bool{}
		cfUpdates     []string
	)
	mockCloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
			cloudMu.Lock()
			allocatedIPs[9001] = "203.0.113.88"
			cloudMu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"primary_ip": map[string]any{
					"id":          9001,
					"ip":          "203.0.113.88",
					"type":        "ipv4",
					"assignee_id": 42,
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/9001/actions/unassign":
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"action": map[string]any{"id": 1}})

		case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/9001":
			cloudMu.Lock()
			releasedIPIDs[9001] = true
			cloudMu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-example-01/dns_records":
			cloudMu.Lock()
			cur := cfDNSIP
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result": []map[string]any{{
					"id":      "rec-a-1",
					"type":    "A",
					"name":    "exit.example.com",
					"content": cur,
					"ttl":     120,
					"proxied": false,
				}},
			})

		case r.Method == http.MethodPut && r.URL.Path == "/zones/zone-example-01/dns_records/rec-a-1":
			var body struct {
				Type    string `json:"type"`
				Name    string `json:"name"`
				Content string `json:"content"`
				TTL     int    `json:"ttl"`
				Proxied bool   `json:"proxied"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			cloudMu.Lock()
			cfDNSIP = body.Content
			cfUpdates = append(cfUpdates, body.Content)
			cloudMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"errors":  []any{},
				"result": map[string]any{
					"id":      "rec-a-1",
					"type":    body.Type,
					"name":    body.Name,
					"content": body.Content,
					"ttl":     body.TTL,
					"proxied": body.Proxied,
				},
			})

		default:
			http.Error(w, "not found: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(mockCloudSrv.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   subPrefix,
		"probe_url":    "http://198.51.100.99/ip",
	})

	var out, errBuf bytes.Buffer
	if code := run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("pki init failed (%d): %s", code, errBuf.String())
	}
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		if code := run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("pki issue-node %s failed (%d): %s", nodeName, code, errBuf.String())
		}
	}

	adminPwd := randomTestPassword(t)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(adminPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}

	probeTargetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("203.0.113.50\n"))
	}))
	t.Cleanup(probeTargetSrv.Close)

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	exitAgent := startE2EAgent(
		t, "exit",
		caCertPath,
		filepath.Join(nodeCertDir, "exit-1.crt"),
		filepath.Join(nodeCertDir, "exit-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.50",
	)
	relayAgent := startE2EAgent(
		t, "relay",
		caCertPath,
		filepath.Join(nodeCertDir, "relay-1.crt"),
		filepath.Join(nodeCertDir, "relay-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.40",
	)

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	if err != nil {
		t.Fatalf("config.LoadWithEnv: %v", err)
	}
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	// Anchor deterministic UTC day tomorrow at 12:00 UTC so it is always strictly after
	// wall-clock time and 12 hours away from UTC midnight regardless of when tests run.
	baseDay := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	var clockMu sync.Mutex
	curTime := baseDay.Add(12 * time.Hour)
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	setClock := func(ts time.Time) {
		clockMu.Lock()
		curTime = ts.UTC()
		clockMu.Unlock()
	}

	tlsIPProber := startTLSProbeTarget(t)
	app, err := NewApp(
		cfg,
		WithClock(clockFn),
		WithListeners(adminLn, subLn),
		WithIPProber(tlsIPProber),
		WithProviderOptions(
			ipmgmt.WithBaseURL(mockCloudSrv.URL),
			ipmgmt.WithHTTPClient(mockCloudSrv.Client()),
		),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		t.Fatalf("App.Start: %v", err)
	}
	appClosed := false
	closeApp := func() {
		if appClosed {
			return
		}
		appClosed = true
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Close(shutCtx); err != nil {
			t.Errorf("App.Close: %v", err)
		}
	}
	t.Cleanup(closeApp)

	api := newAPIClient(t, app.AdminAddr())
	var loginRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, http.StatusOK, &loginRes)
	api.csrfToken = loginRes.CSRFToken

	// Register dual-stack exit-1 & relay-1 nodes and sync initial Xray configs.
	exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
	relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

	var exitNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"role":                "exit",
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": exitPriv,
		"reality_public_key":  exitPub,
		"reality_short_id":    exitSID,
		"host_label_base":     "Exit",
		"enabled":             true,
	}, http.StatusCreated, &exitNode)

	var relayNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          relayAgent.addr,
		"public_ipv4":         "198.51.100.20",
		"public_ipv6":         "2001:db8::20",
		"reality_mode":        "self_steal",
		"reality_sni":         "relay.example.com",
		"cover_tls_port":      9443,
		"reality_private_key": relayPriv,
		"reality_public_key":  relayPub,
		"reality_short_id":    relaySID,
		"host_label_base":     "Relay",
		"enabled":             true,
	}, http.StatusCreated, &relayNode)

	if err := app.Syncer().ReconcileCluster(appCtx); err != nil {
		t.Fatalf("ReconcileCluster: %v", err)
	}

	// =========================================================================
	// Part A: POST /api/v1/ip/rotations/plan with dns_provider_id (Cloudflare) + allocate_ipv4 (Hetzner)
	// =========================================================================
	var hetznerProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "hetzner-main",
		"kind": "hetzner",
		"config": map[string]string{
			"api_token": "test-hetzner-token-" + strconv.FormatInt(time.Now().UnixNano(), 10),
			"ip_type":   "primary",
			"server_id": "42",
		},
	}, http.StatusCreated, &hetznerProv)

	var cfProv server.ProviderDTO
	api.mustJSON(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-dns",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": "test-cloudflare-token-" + strconv.FormatInt(time.Now().UnixNano(), 10),
			"zone_id":   "zone-example-01",
		},
	}, http.StatusCreated, &cfProv)

	var cloudRot server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":         exitNode.ID,
		"provider_id":     hetznerProv.ID,
		"dns_provider_id": cfProv.ID,
		"allocate_ipv4":   true,
		"domain":          "exit.example.com",
	}, http.StatusCreated, &cloudRot)
	if cloudRot.State != "planned" || cloudRot.ProviderID == nil || *cloudRot.ProviderID != hetznerProv.ID {
		t.Fatalf("unexpected cloud rotation plan DTO: %+v", cloudRot)
	}

	storedRot, err := app.Store().GetIPRotationByID(appCtx, cloudRot.ID)
	if err != nil {
		t.Fatalf("GetIPRotationByID: %v", err)
	}
	var parsedPlan ipmgmt.RotationPlan
	if err := json.Unmarshal([]byte(storedRot.PlanJSON), &parsedPlan); err != nil {
		t.Fatalf("unmarshal plan_json: %v", err)
	}
	if parsedPlan.ProviderKind != ipmgmt.ProviderKindHetzner ||
		parsedPlan.DNSProviderID == nil || *parsedPlan.DNSProviderID != cfProv.ID ||
		!parsedPlan.AllocateIPv4 || parsedPlan.AllocateIPv6 {
		t.Fatalf("unexpected RotationPlan from cmd/waygated -> ipmgmt.Plan: %+v", parsedPlan)
	}
	if len(parsedPlan.DNSRecords) != 1 || parsedPlan.DNSRecords[0].Name != "exit.example.com" || parsedPlan.DNSRecords[0].Family != ipmgmt.FamilyIPv4 {
		t.Fatalf("unexpected DNSRecords in RotationPlan: %+v", parsedPlan.DNSRecords)
	}
	var parsedRollback ipmgmt.RollbackPlan
	if err := json.Unmarshal([]byte(storedRot.RollbackJSON), &parsedRollback); err != nil {
		t.Fatalf("unmarshal rollback_json: %v", err)
	}
	if parsedRollback.DNSProviderID == nil || *parsedRollback.DNSProviderID != cfProv.ID {
		t.Fatalf("expected RollbackPlan.DNSProviderID=%d, got %+v", cfProv.ID, parsedRollback)
	}

	// Execute gate -> cutover -> rollback through real mock Hetzner + Cloudflare providers!
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	if cloudRot.State != "gated" {
		t.Fatalf("cloud rotation gate state = %q, want gated", cloudRot.State)
	}
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	if cloudRot.State != "verifying" || cloudRot.NewIPv4 != "203.0.113.88" {
		t.Fatalf("unexpected cloud rotation after cutover: %+v", cloudRot)
	}
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/rollback", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	if cloudRot.State != "rolled_back" {
		t.Fatalf("cloud rotation rollback state = %q, want rolled_back", cloudRot.State)
	}

	cloudMu.Lock()
	gotCFIP := cfDNSIP
	gotCFUpdates := append([]string(nil), cfUpdates...)
	gotReleased := releasedIPIDs[9001]
	cloudMu.Unlock()
	if gotCFIP != "198.51.100.10" || len(gotCFUpdates) < 2 || gotCFUpdates[0] != "203.0.113.88" || !gotReleased {
		t.Fatalf("unexpected cloud/DNS rollback state: cfIP=%q updates=%v released=%t", gotCFIP, gotCFUpdates, gotReleased)
	}

	// =========================================================================
	// Part B: Scheduled daily quota reset & idle expiry on Collector.CollectOnce with 0 traffic deltas
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	expireTS := baseDay.Add(14 * time.Hour).Format(time.RFC3339)
	var bob, carol server.UserDTO
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":               "bob",
		"traffic_limit_bytes":    int64(10_000),
		"traffic_reset_strategy": "day",
		"assigned_slot":          0,
		"allow_direct":           true,
	}, http.StatusCreated, &bob)
	// Anchor bob's last_reset_at to our deterministic clock (baseDay 12:00 UTC).
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", bob.ID), map[string]any{
		"reset_traffic": true,
	}, http.StatusOK, &bob)
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "carol",
		"expire_at":     expireTS,
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &carol)

	// Both users automatically live-synced to agents without calling /nodes/{id}/sync.
	assertAgentGRPCAdded(t, exitAgent.grpc, "bob", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "bob", "slot-0-v4")
	assertAgentGRPCAdded(t, exitAgent.grpc, "carol", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "carol", "slot-0-v4")

	// Push bob over daily traffic limit -> CollectOnce transitions bob to "limited".
	setClock(baseDay.Add(12*time.Hour + 5*time.Minute))
	relayAgent.grpc.SetTraffic([]proto.UserTrafficDelta{
		{Email: "bob", UplinkBytes: 4_000, DownlinkBytes: 8_000},
	})
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	if _, err := app.Collector().CollectOnce(appCtx); err != nil {
		t.Fatalf("CollectOnce(limit bob): %v", err)
	}
	bobStored, err := app.Store().GetUserByID(appCtx, bob.ID)
	if err != nil || bobStored.Status != xray.UserStatusLimited || bobStored.TrafficUsedBytes != 12_000 {
		t.Fatalf("expected bob limited with 12000 bytes, got %+v (err=%v)", bobStored, err)
	}
	assertAgentGRPCRemoved(t, exitAgent.grpc, "bob")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "bob")

	// Zero traffic deltas from here onward!
	exitAgent.grpc.SetTraffic(nil)
	relayAgent.grpc.SetTraffic(nil)
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	// Advance clock past carol's expire_at (same UTC day) -> CollectOnce expires idle carol with 0 deltas.
	setClock(baseDay.Add(15 * time.Hour))
	if _, err := app.Collector().CollectOnce(appCtx); err != nil {
		t.Fatalf("CollectOnce(idle expire carol): %v", err)
	}
	carolStored, err := app.Store().GetUserByID(appCtx, carol.ID)
	if err != nil || carolStored.Status != xray.UserStatusExpired {
		t.Fatalf("expected carol expired with 0 traffic deltas, got %+v (err=%v)", carolStored, err)
	}
	assertAgentGRPCRemoved(t, exitAgent.grpc, "carol")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "carol")

	subClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(subClient.CloseIdleConnections)
	subBase := "http://" + app.SubAddr()
	if resp, _ := httpGet(t, subClient, fmt.Sprintf("%s/%s/%s?format=vless", subBase, subPrefix, carol.SubToken)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired carol sub status = %d, want 403", resp.StatusCode)
	}

	// Bob must remain limited on the same UTC day.
	bobSameDay, err := app.Store().GetUserByID(appCtx, bob.ID)
	if err != nil || bobSameDay.Status != xray.UserStatusLimited {
		t.Fatalf("expected bob still limited on same UTC day, got %+v (err=%v)", bobSameDay, err)
	}

	// Advance clock into the next UTC day -> CollectOnce resets bob's daily quota with 0 deltas
	// and automatically re-activates bob on both mTLS agents!
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	nextDay := baseDay.Add(25 * time.Hour)
	setClock(nextDay)
	if _, err := app.Collector().CollectOnce(appCtx); err != nil {
		t.Fatalf("CollectOnce(daily reset bob): %v", err)
	}
	bobReset, err := app.Store().GetUserByID(appCtx, bob.ID)
	if err != nil || bobReset.Status != xray.UserStatusActive || bobReset.TrafficUsedBytes != 0 || bobReset.LastResetAt == nil || !bobReset.LastResetAt.Equal(nextDay) {
		t.Fatalf("expected bob reset to active with 0 traffic on next UTC day, got %+v (err=%v)", bobReset, err)
	}
	assertAgentGRPCAdded(t, exitAgent.grpc, "bob", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "bob", "slot-0-v4")

	bobSubResp, bobSubBody := httpGet(t, subClient, fmt.Sprintf("%s/%s/%s?format=vless", subBase, subPrefix, bob.SubToken))
	if bobSubResp.StatusCode != http.StatusOK {
		t.Fatalf("reactivated bob sub status = %d, want 200", bobSubResp.StatusCode)
	}
	decodedBobSub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(bobSubBody)))
	if err != nil || !strings.Contains(string(decodedBobSub), bob.VLESSUUID) {
		t.Fatalf("reactivated bob sub missing VLESS UUID (err=%v)", err)
	}

	// Deleting active user bob automatically triggers live RemoveUser without calling /nodes/{id}/sync.
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	api.mustJSON(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", bob.ID), nil, http.StatusOK, nil)
	assertAgentGRPCRemoved(t, exitAgent.grpc, "bob")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "bob")

	// Clean teardown & goroutine check.
	api.http.CloseIdleConnections()
	subClient.CloseIdleConnections()
	closeApp()
	exitAgent.cancel()
	relayAgent.cancel()
	<-exitAgent.done
	<-relayAgent.done

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baselineGoroutines+12 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if cur := runtime.NumGoroutine(); cur > baselineGoroutines+12 {
		t.Fatalf("potential goroutine leak after shutdown: baseline=%d current=%d", baselineGoroutines, cur)
	}
}

func TestWaygatedWaveBHardeningE2E(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()

	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeCertDir := filepath.Join(baseDir, "node-certs")
	subPrefix := "waveb-sub"

	probeTargetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("203.0.113.55\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(probeTargetSrv.Close)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":           dataDir,
		"sub_base_url":       "https://sub.example.com",
		"sub_prefix":         subPrefix,
		"probe_url":          "http://198.51.100.99/ip",
		"secure_cookies":     "auto",
		"trust_proxy_client": true,
	})

	var out, errBuf bytes.Buffer
	if code := run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("pki init failed (%d): %s", code, errBuf.String())
	}
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		if code := run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("pki issue-node %s failed (%d): %s", nodeName, code, errBuf.String())
		}
	}

	adminPwd := randomTestPassword(t)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(adminPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	exitAgent := startE2EAgent(
		t, "exit",
		caCertPath,
		filepath.Join(nodeCertDir, "exit-1.crt"),
		filepath.Join(nodeCertDir, "exit-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.50",
	)
	relayAgent := startE2EAgent(
		t, "relay",
		caCertPath,
		filepath.Join(nodeCertDir, "relay-1.crt"),
		filepath.Join(nodeCertDir, "relay-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.40",
	)

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	if err != nil {
		t.Fatalf("config.LoadWithEnv: %v", err)
	}
	if !cfg.TrustProxyClient {
		t.Fatalf("expected cfg.TrustProxyClient=true")
	}

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	frozenNow := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	clockFn := func() time.Time { return frozenNow }

	tlsIPProber := startTLSProbeTarget(t)
	app, err := NewApp(
		cfg,
		WithClock(clockFn),
		WithListeners(adminLn, subLn),
		WithIPProber(tlsIPProber),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		t.Fatalf("App.Start: %v", err)
	}
	appClosed := false
	closeApp := func() {
		if appClosed {
			return
		}
		appClosed = true
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Close(shutCtx); err != nil {
			t.Errorf("App.Close: %v", err)
		}
	}
	t.Cleanup(closeApp)

	// =========================================================================
	// 1. TrustProxyClient=true behind loopback (HTTPS Origin + X-Forwarded-Proto + X-Real-IP)
	//    + POST /api/v1/auth/totp/setup returns non-empty inline <svg in qr_svg
	// =========================================================================
	rawClient := &http.Client{Timeout: 10 * time.Second}
	t.Cleanup(rawClient.CloseIdleConnections)
	adminBase := "http://" + app.AdminAddr()

	doProxy := func(method, path string, body any, sessCookie, csrf, origin, xfp, xRealIP string) (*http.Response, []byte) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			if mErr != nil {
				t.Fatalf("marshal %s %s: %v", method, path, mErr)
			}
			reader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequest(method, adminBase+path, reader)
		if rErr != nil {
			t.Fatalf("NewRequest %s %s: %v", method, path, rErr)
		}
		req.Host = "admin.example.com"
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if xfp != "" {
			req.Header.Set("X-Forwarded-Proto", xfp)
		}
		if xRealIP != "" {
			req.Header.Set("X-Real-IP", xRealIP)
		}
		if sessCookie != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessCookie})
		}
		if csrf != "" {
			req.Header.Set(auth.CSRFHeaderName, csrf)
		}
		resp, dErr := rawClient.Do(req)
		if dErr != nil {
			t.Fatalf("HTTP %s %s: %v", method, path, dErr)
		}
		raw, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			t.Fatalf("read %s %s: %v", method, path, readErr)
		}
		return resp, raw
	}

	// Cross-scheme Origin (http:// while X-Forwarded-Proto is https) MUST be blocked with 403!
	badOriginResp, _ := doProxy(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "", "http://admin.example.com", "https", "198.51.100.77")
	if badOriginResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-scheme Origin under TrustProxyClient=true status = %d, want 403", badOriginResp.StatusCode)
	}

	// Valid HTTPS Origin + X-Forwarded-Proto: https + X-Real-IP behind loopback succeeds and marks cookies Secure!
	loginResp, loginRaw := doProxy(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "", "https://admin.example.com", "https", "198.51.100.77")
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("proxy login status = %d, want 200; body=%s", loginResp.StatusCode, string(loginRaw))
	}
	var sessCookieVal, csrfCookieVal string
	for _, ck := range loginResp.Cookies() {
		switch ck.Name {
		case auth.SessionCookieName:
			sessCookieVal = ck.Value
			if !ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
				t.Fatalf("expected Secure/HttpOnly/SameSite=Strict session cookie behind HTTPS proxy, got %+v", ck)
			}
		case auth.CSRFCookieName:
			csrfCookieVal = ck.Value
			if !ck.Secure || ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
				t.Fatalf("expected Secure/SameSite=Strict CSRF cookie behind HTTPS proxy, got %+v", ck)
			}
		}
	}
	var loginRes server.LoginResponse
	if err := json.Unmarshal(loginRaw, &loginRes); err != nil || !loginRes.Authenticated || sessCookieVal == "" || loginRes.CSRFToken != csrfCookieVal {
		t.Fatalf("unexpected proxy login response: %+v (err=%v)", loginRes, err)
	}

	// Authenticated POST /api/v1/auth/totp/setup behind HTTPS proxy succeeds & returns inline <svg in qr_svg!
	totpResp, totpRaw := doProxy(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{},
		sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	if totpResp.StatusCode != http.StatusOK {
		t.Fatalf("totp setup behind proxy status = %d, want 200; body=%s", totpResp.StatusCode, string(totpRaw))
	}
	var totpSetup server.TOTPSetupResponse
	if err := json.Unmarshal(totpRaw, &totpSetup); err != nil {
		t.Fatalf("decode totp setup: %v; body=%s", err, string(totpRaw))
	}
	if totpSetup.Secret == "" || !strings.HasPrefix(totpSetup.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("unexpected totp setup fields: %+v", totpSetup)
	}
	if !strings.Contains(totpSetup.QRSVG, "<svg") || !strings.Contains(totpSetup.QRSVG, "</svg>") {
		t.Fatalf("expected non-empty inline <svg in totp setup qr_svg, got %q", totpSetup.QRSVG)
	}

	// Helper for subsequent authenticated API calls over loopback.
	mustProxyJSON := func(method, path string, body any, wantStatus int, dst any) []byte {
		t.Helper()
		resp, raw := doProxy(method, path, body, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
		if resp.StatusCode != wantStatus {
			t.Fatalf("%s %s status = %d, want %d; body=%s", method, path, resp.StatusCode, wantStatus, string(raw))
		}
		if dst != nil {
			if err := json.Unmarshal(raw, dst); err != nil {
				t.Fatalf("decode %s %s: %v; body=%s", method, path, err, string(raw))
			}
		}
		return raw
	}

	// =========================================================================
	// 2. Register exit & relay nodes + verify WithResolveIPs blocks DNS rebinding
	// =========================================================================
	exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
	relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

	// External REALITY destination resolving to 127.0.0.1 via WithResolveIPs MUST be rejected!
	rebindNodeResp, _ := doProxy(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "bad-rebind-exit",
		"role":                "exit",
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.11",
		"reality_mode":        "external",
		"reality_sni":         "rebind.example.com",
		"reality_dest":        "rebind.example.com:443",
		"reality_private_key": exitPriv,
		"reality_public_key":  exitPub,
		"reality_short_id":    exitSID,
	}, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	if rebindNodeResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("external REALITY node resolving to 127.0.0.1 status = %d, want 400", rebindNodeResp.StatusCode)
	}

	var exitNode server.NodeDTO
	mustProxyJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"role":                "exit",
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": exitPriv,
		"reality_public_key":  exitPub,
		"reality_short_id":    exitSID,
		"host_label_base":     "Exit",
		"enabled":             true,
	}, http.StatusCreated, &exitNode)

	var relayNode server.NodeDTO
	mustProxyJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          relayAgent.addr,
		"public_ipv4":         "198.51.100.20",
		"public_ipv6":         "2001:db8::20",
		"reality_mode":        "self_steal",
		"reality_sni":         "relay.example.com",
		"cover_tls_port":      9443,
		"relay_slot_ports":    map[string]int{"1": 8445},
		"reality_private_key": relayPriv,
		"reality_public_key":  relayPub,
		"reality_short_id":    relaySID,
		"host_label_base":     "Relay",
		"enabled":             true,
	}, http.StatusCreated, &relayNode)

	// DNS-rebinding upstream hostname resolving to 127.0.0.1 MUST be blocked end-to-end!
	rebindUpResp, rebindUpRaw := doProxy(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]string{
		"name":       "rebind-socks",
		"raw_config": "socks5://rebind.example.com:1080#rebind-socks",
	}, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	if rebindUpResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("DNS-rebinding upstream status = %d, want 400; body=%s", rebindUpResp.StatusCode, string(rebindUpRaw))
	}

	// Upstream resolving to public RFC 5737 IP via WithResolveIPs succeeds!
	var publicUp server.UpstreamDTO
	mustProxyJSON(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]string{
		"name":       "public-socks",
		"raw_config": "socks5://public-up.example.com:1080#public-socks",
	}, http.StatusCreated, &publicUp)

	// =========================================================================
	// 3. POST /api/v1/slots/1/apply with 40-char Cyrillic label (80 UTF-8 bytes) succeeds atomically!
	// =========================================================================
	var probeRes struct {
		OK       bool   `json:"ok"`
		EgressIP string `json:"egress_ip"`
	}
	mustProxyJSON(http.MethodPost, fmt.Sprintf("/api/v1/slots/1/upstreams/%d/probe", publicUp.ID), map[string]string{
		"probe_url": "http://198.51.100.99/ip",
	}, http.StatusOK, &probeRes)
	if !probeRes.OK {
		t.Fatalf("expected public-up probe OK, got %+v", probeRes)
	}

	const cyrillicLabel = "КаналЕвропаРезервныйУзелТрафикаНомерОдин"
	if utf8.RuneCountInString(cyrillicLabel) != 40 || len(cyrillicLabel) != 80 {
		t.Fatalf("test fixture cyrillicLabel must be 40 runes / 80 bytes, got %d runes / %d bytes",
			utf8.RuneCountInString(cyrillicLabel), len(cyrillicLabel))
	}

	var appliedSlot server.SlotDTO
	mustProxyJSON(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":        "upstream",
		"upstream_id": publicUp.ID,
		"label":       cyrillicLabel,
	}, http.StatusOK, &appliedSlot)
	if appliedSlot.Mode != "upstream" || appliedSlot.Label != cyrillicLabel {
		t.Fatalf("applied slot = %+v, want mode=upstream label=%q", appliedSlot, cyrillicLabel)
	}

	var slotsList struct {
		Items []server.SlotDTO `json:"items"`
	}
	mustProxyJSON(http.MethodGet, "/api/v1/slots", nil, http.StatusOK, &slotsList)
	foundCyrillic := false
	for _, sl := range slotsList.Items {
		if sl.Slot == 1 && sl.Label == cyrillicLabel && sl.Mode == "upstream" {
			foundCyrillic = true
		}
	}
	if !foundCyrillic {
		t.Fatalf("40-char Cyrillic slot label not persisted in GET /api/v1/slots: %+v", slotsList.Items)
	}

	// =========================================================================
	// 4. POST /api/v1/nodes/{id}/restart preserves active live users & NEVER resurrects
	//    disabled/deleted users + App.ReconcileDriftOnce recovers after simulated restart
	// =========================================================================
	var stayActive, willDisable, willDelete server.UserDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "stay-active",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &stayActive)
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "will-disable",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &willDisable)
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "will-delete",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &willDelete)

	// Write all 3 users to disk config.json on both agents via ReconcileCluster.
	if err := app.Syncer().ReconcileCluster(appCtx); err != nil {
		t.Fatalf("ReconcileCluster(seed users): %v", err)
	}

	// Perform live-only mutations (disk config.json still has will-disable & will-delete and lacks live-only!).
	var liveOnly server.UserDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "live-only",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &liveOnly)
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", willDisable.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &willDisable)
	mustProxyJSON(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", willDelete.ID), nil, http.StatusOK, nil)

	// Trigger POST /api/v1/nodes/{id}/restart on exit-1 and relay-1.
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	var exitRestart, relayRestart server.NodeRestartResponse
	mustProxyJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/restart", exitNode.ID), map[string]any{}, http.StatusOK, &exitRestart)
	mustProxyJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/restart", relayNode.ID), map[string]any{}, http.StatusOK, &relayRestart)
	if !exitRestart.OK || !relayRestart.OK {
		t.Fatalf("unexpected restart responses: exit=%+v relay=%+v", exitRestart, relayRestart)
	}

	// Both agents must immediately re-add live-only and remove disabled/deleted users from disk baseline!
	assertAgentGRPCAdded(t, exitAgent.grpc, "live-only", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "live-only", "slot-0-v4")
	assertAgentGRPCRemoved(t, exitAgent.grpc, "will-disable")
	assertAgentGRPCRemoved(t, exitAgent.grpc, "will-delete")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "will-disable")
	assertAgentGRPCRemoved(t, relayAgent.grpc, "will-delete")
	for _, g := range []*e2eGRPCClient{exitAgent.grpc, relayAgent.grpc} {
		if g.CountCalls("add", "will-disable", "") > 0 || g.CountCalls("add", "will-delete", "") > 0 {
			t.Fatalf("revoked user was illegally resurrected on restart: calls=%+v", g.Calls())
		}
		if g.CountCalls("remove", "stay-active", "") > 0 || g.CountCalls("remove", "live-only", "") > 0 {
			t.Fatalf("active user was illegally removed on restart: calls=%+v", g.Calls())
		}
		assertNoProtectedInboundTouched(t, g)
	}

	// Simulate agent restart (fresh exit agent instance on updated addr, testing EvictNodeClient too)
	// AND simulated external Xray crash on relayAgent (XrayRunning=false + bumped InstanceID).
	exitAgent2 := startE2EAgent(
		t, "exit",
		caCertPath,
		filepath.Join(nodeCertDir, "exit-1.crt"),
		filepath.Join(nodeCertDir, "exit-1.key"),
		probeTargetSrv.Listener.Addr().String(),
		"0.50",
	)
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", exitNode.ID), map[string]any{
		"agent_addr": exitAgent2.addr,
	}, http.StatusOK, &exitNode)

	relayAgent.runner.SetRunning(false)
	relayAgent.runner.SetInstanceID("external-restart-2")

	// App.ReconcileDriftOnce(ctx) must recover both nodes cleanly:
	// - fresh restarted exitAgent2 receives full current config (stay-active + live-only, NO disabled/deleted)
	// - crashed relayAgent is brought back running with converged config (NO disabled/deleted)
	if err := app.ReconcileDriftOnce(appCtx); err != nil {
		t.Fatalf("App.ReconcileDriftOnce: %v", err)
	}

	relayRunning, _ := relayAgent.runner.IsRunning(appCtx)
	if !relayRunning {
		t.Fatalf("expected ReconcileDriftOnce to recover stopped Xray on relayAgent")
	}
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"exit-restarted", string(exitAgent2.runner.LastConfig())},
		{"relay-crashed", string(relayAgent.runner.LastConfig())},
	} {
		if !strings.Contains(tc.raw, `"stay-active"`) || !strings.Contains(tc.raw, `"live-only"`) {
			t.Fatalf("%s config after ReconcileDriftOnce missing active users", tc.name)
		}
		if strings.Contains(tc.raw, `"will-disable"`) || strings.Contains(tc.raw, `"will-delete"`) {
			t.Fatalf("%s config after ReconcileDriftOnce resurrected revoked user", tc.name)
		}
	}

	// =========================================================================
	// 4b. User create + disable + App.ReconcileDriftOnce persists updated config.json
	//     on disk across BOTH agents with ZERO Xray restarts!
	// =========================================================================
	exitRestartsBeforeUserCRUD := exitAgent2.runner.RestartCount()
	relayRestartsBeforeUserCRUD := relayAgent.runner.RestartCount()

	var zeroRestartUser server.UserDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "zero-restart-user",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, &zeroRestartUser)
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", liveOnly.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &liveOnly)

	if err := app.ReconcileDriftOnce(appCtx); err != nil {
		t.Fatalf("App.ReconcileDriftOnce (user-only drift): %v", err)
	}
	if exitAgent2.runner.RestartCount() != exitRestartsBeforeUserCRUD || relayAgent.runner.RestartCount() != relayRestartsBeforeUserCRUD {
		t.Fatalf("user-only ReconcileDriftOnce must trigger 0 Xray restarts: exit=%d/%d relay=%d/%d",
			exitAgent2.runner.RestartCount(), exitRestartsBeforeUserCRUD,
			relayAgent.runner.RestartCount(), relayRestartsBeforeUserCRUD)
	}
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"exit2-norestart", string(exitAgent2.runner.LastConfig())},
		{"relay-norestart", string(relayAgent.runner.LastConfig())},
	} {
		if !strings.Contains(tc.raw, `"zero-restart-user"`) || !strings.Contains(tc.raw, `"stay-active"`) {
			t.Fatalf("%s on-disk config missing active users after zero-restart drift persist", tc.name)
		}
		if strings.Contains(tc.raw, `"live-only"`) {
			t.Fatalf("%s on-disk config still contains disabled user after zero-restart drift persist", tc.name)
		}
	}

	// =========================================================================
	// 4c. Manual PATCH node IP edit resets retired target in ipmgmt.Monitor
	// =========================================================================
	// Seed a failure on relayNode's IPv4 by probing an unreachable IP/target via CheckNode on a bad port.
	_, _ = app.IPMonitor().CheckNode(appCtx, ipmgmt.MonitoredNode{
		ID:         relayNode.ID,
		Name:       relayNode.Name,
		PublicIPv4: relayNode.PublicIPv4,
		Port:       99999, // invalid port fails immediately without network I/O
		Enabled:    true,
	})
	if app.IPMonitor().ConsecutiveFailures(relayNode.ID, relayNode.PublicIPv4) == 0 {
		t.Fatalf("expected non-zero consecutive failures seeded for relay IPv4 before PATCH")
	}
	oldRelayV4 := relayNode.PublicIPv4
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", relayNode.ID), map[string]any{
		"public_ipv4": "198.51.100.25",
	}, http.StatusOK, &relayNode)
	if got := app.IPMonitor().ConsecutiveFailures(relayNode.ID, oldRelayV4); got != 0 {
		t.Fatalf("expected manual PATCH public_ipv4 to reset retired monitor target %s, got %d failures", oldRelayV4, got)
	}

	// =========================================================================
	// 5. Subscription listener rate-limit (429) with TrustProxyClient=true
	// =========================================================================
	subClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(subClient.CloseIdleConnections)
	subURL := fmt.Sprintf("http://%s/%s/%s?format=vless", app.SubAddr(), subPrefix, stayActive.SubToken)

	doSubWithIP := func(targetURL, clientIP string) (*http.Response, []byte) {
		t.Helper()
		req, rErr := http.NewRequest(http.MethodGet, targetURL, nil)
		if rErr != nil {
			t.Fatalf("NewRequest sub: %v", rErr)
		}
		if clientIP != "" {
			req.Header.Set("X-Real-IP", clientIP)
		}
		resp, dErr := subClient.Do(req)
		if dErr != nil {
			t.Fatalf("GET %s: %v", targetURL, dErr)
		}
		b, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			t.Fatalf("read sub body: %v", readErr)
		}
		return resp, b
	}

	for i := 0; i < sub.DefaultRateLimitBurst; i++ {
		resp, _ := doSubWithIP(subURL, "198.51.100.77")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("sub request %d/%d status = %d, want 200", i+1, sub.DefaultRateLimitBurst, resp.StatusCode)
		}
	}
	rlResp, _ := doSubWithIP(subURL, "198.51.100.77")
	if rlResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("sub request over burst status = %d, want 429", rlResp.StatusCode)
	}
	if strings.TrimSpace(rlResp.Header.Get("Retry-After")) == "" {
		t.Fatalf("expected non-empty Retry-After header on 429 response")
	}

	// Different X-Real-IP behind loopback proxy gets its own bucket (proving TrustProxyClient wired to sub handler).
	otherIPResp, _ := doSubWithIP(subURL, "198.51.100.78")
	if otherIPResp.StatusCode != http.StatusOK {
		t.Fatalf("different X-Real-IP sub status = %d, want 200", otherIPResp.StatusCode)
	}

	// /healthz remains exempt even for a rate-limited client IP.
	hzResp, _ := doSubWithIP("http://"+app.SubAddr()+"/healthz", "198.51.100.77")
	if hzResp.StatusCode != http.StatusOK {
		t.Fatalf("sub /healthz for throttled IP status = %d, want 200", hzResp.StatusCode)
	}

	// Clean teardown & goroutine check.
	rawClient.CloseIdleConnections()
	subClient.CloseIdleConnections()
	closeApp()
	exitAgent.cancel()
	exitAgent2.cancel()
	relayAgent.cancel()
	<-exitAgent.done
	<-exitAgent2.done
	<-relayAgent.done

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baselineGoroutines+12 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if cur := runtime.NumGoroutine(); cur > baselineGoroutines+12 {
		t.Fatalf("potential goroutine leak after shutdown: baseline=%d current=%d", baselineGoroutines, cur)
	}
}

func httpGet(t *testing.T, client *http.Client, url string) (*http.Response, []byte) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return resp, body
}

func assertHasInbound(t *testing.T, cfg xray.Config, tag string) {
	t.Helper()
	for _, inb := range cfg.Inbounds {
		if inb.Tag == tag {
			return
		}
	}
	t.Fatalf("expected Xray inbound %q not found in %+v", tag, cfg.Inbounds)
}

func assertAgentGRPCAdded(t *testing.T, g *e2eGRPCClient, email, tag string) {
	t.Helper()
	for _, c := range g.Calls() {
		if c.op == "add" && c.email == email && c.tag == tag {
			return
		}
	}
	t.Fatalf("expected gRPC AddUser(tag=%s, email=%s), got calls=%+v", tag, email, g.Calls())
}

func assertAgentGRPCRemoved(t *testing.T, g *e2eGRPCClient, email string) {
	t.Helper()
	for _, c := range g.Calls() {
		if c.op == "remove" && c.email == email {
			return
		}
	}
	t.Fatalf("expected gRPC RemoveUser(email=%s), got calls=%+v", email, g.Calls())
}

func assertNoProtectedInboundTouched(t *testing.T, g *e2eGRPCClient) {
	t.Helper()
	for _, c := range g.Calls() {
		lowerTag := strings.ToLower(c.tag)
		if lowerTag == "api" || strings.HasPrefix(lowerTag, "transit") || strings.HasPrefix(strings.ToLower(c.email), "egress-") {
			t.Fatalf("protected transit/api inbound was illegally modified by live sync: %+v", c)
		}
	}
}

// startControllableTLS13Listener starts a local TLS 1.3 listener for sni that can be
// stopped and restarted dynamically to test active transit probe firing and recovery.
type controllableTLS13Listener struct {
	t      *testing.T
	tlsCfg *tls.Config

	mu   sync.Mutex
	ln   net.Listener
	addr string
	done chan struct{}
}

func newControllableTLS13Listener(t *testing.T, sni string) *controllableTLS13Listener {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate transit TLS key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: sni},
		DNSNames:              []string{sni},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create transit TLS cert: %v", err)
	}
	c := &controllableTLS13Listener{
		t: t,
		tlsCfg: &tls.Config{
			MinVersion: tls.VersionTLS13,
			Certificates: []tls.Certificate{{
				Certificate: [][]byte{der},
				PrivateKey:  priv,
			}},
		},
	}
	c.Start()
	t.Cleanup(c.Stop)
	return c
}

func (c *controllableTLS13Listener) Start() {
	c.t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ln != nil {
		return
	}
	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		c.t.Fatalf("listen transit TLS: %v", err)
	}
	tlsLn := tls.NewListener(rawLn, c.tlsCfg.Clone())
	done := make(chan struct{})
	c.ln = tlsLn
	c.addr = rawLn.Addr().String()
	c.done = done
	go func() {
		defer close(done)
		for {
			conn, err := tlsLn.Accept()
			if err != nil {
				return
			}
			go func(cc net.Conn) {
				defer cc.Close()
				if tc, ok := cc.(*tls.Conn); ok {
					_ = tc.Handshake()
				}
			}(conn)
		}
	}()
}

func (c *controllableTLS13Listener) Stop() {
	c.mu.Lock()
	ln := c.ln
	done := c.done
	c.ln = nil
	c.done = nil
	c.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
		if done != nil {
			<-done
		}
	}
}

func (c *controllableTLS13Listener) Addr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addr
}

type waveCTestEnv struct {
	app        *App
	appCtx     context.Context
	appCancel  context.CancelFunc
	api        *apiClient
	adminPwd   string
	pkiDir     string
	nodeDir    string
	subPrefix  string
	mockTG     *mockTelegramServer
	probeSrv   *httptest.Server
	allowedTID int64
}

func startWaveCTestEnv(t *testing.T, enableTelegram bool, extraAppOpts ...AppOption) *waveCTestEnv {
	t.Helper()

	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeDir := filepath.Join(baseDir, "node-certs")
	subPrefix := "edge-sub-wavec"

	var out, errBuf bytes.Buffer
	if code := run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("pki init failed (%d): %s", code, errBuf.String())
	}

	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("203.0.113.50\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(probeSrv.Close)

	cfgMap := map[string]any{
		"data_dir":             dataDir,
		"sub_base_url":         "https://sub.example.com",
		"sub_prefix":           subPrefix,
		"probe_url":            "http://198.51.100.99/ip",
		"metrics_interval_sec": 300,
	}

	var (
		mockTG     *mockTelegramServer
		allowedTID int64 = 77002233
	)
	if enableTelegram {
		tgToken := "test-wavec-token-" + strconv.FormatInt(time.Now().UnixNano(), 10)
		tgTokenFile := filepath.Join(baseDir, "telegram.token")
		if err := os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600); err != nil {
			t.Fatalf("write telegram token: %v", err)
		}
		mockTG = newMockTelegramServer(t, tgToken)
		cfgMap["telegram"] = map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedTID},
		}
	}

	cfgPath := writeTestConfigFile(t, baseDir, cfgMap)
	adminPwd := randomTestPassword(t)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(adminPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	if err != nil {
		t.Fatalf("config.LoadWithEnv: %v", err)
	}
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	opts := []AppOption{
		WithListeners(adminLn, subLn),
		WithIPProber(startTLSProbeTarget(t)),
		WithResolveIPs(offlineTestResolver),
		WithDriftReconcileInterval(10 * time.Minute),
	}
	if enableTelegram {
		opts = append(opts, WithTelegramBaseURL(mockTG.srv.URL), WithTelegramPollTimeout(time.Second))
	}
	opts = append(opts, extraAppOpts...)

	app, err := NewApp(cfg, opts...)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		_ = app.Close(context.Background())
		t.Fatalf("App.Start: %v", err)
	}
	t.Cleanup(func() {
		appCancel()
		if err := app.Close(context.Background()); err != nil {
			t.Errorf("App.Close: %v", err)
		}
	})

	api := newAPIClient(t, app.AdminAddr())
	var loginRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, http.StatusOK, &loginRes)
	if !loginRes.Authenticated {
		t.Fatalf("expected authenticated login, got %+v", loginRes)
	}

	return &waveCTestEnv{
		app:        app,
		appCtx:     appCtx,
		appCancel:  appCancel,
		api:        api,
		adminPwd:   adminPwd,
		pkiDir:     pkiDir,
		nodeDir:    nodeDir,
		subPrefix:  subPrefix,
		mockTG:     mockTG,
		probeSrv:   probeSrv,
		allowedTID: allowedTID,
	}
}

func TestWaveCTransitProbeAndCertExpiryAlertsE2E(t *testing.T) {
	t.Run("active_transit_probe_alert_lifecycle", func(t *testing.T) {
		env := startWaveCTestEnv(t, true)

		var out, errBuf bytes.Buffer
		for _, nodeName := range []string{"exit-1", "relay-1"} {
			if code := run([]string{
				"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
				"--name", nodeName, "--ip", "127.0.0.1",
			}, nil, &out, &errBuf, noEnv); code != 0 {
				t.Fatalf("issue-node %s failed (%d): %s", nodeName, code, errBuf.String())
			}
		}

		transitTLS := newControllableTLS13Listener(t, "exit.example.com")
		var probeAttempts atomic.Int32
		transitProber := agent.NewTransitProber(agent.TransitProberConfig{
			AllowPrivateForTest: true,
			DefaultTimeout:      2 * time.Second,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				probeAttempts.Add(1)
				return (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext(ctx, network, transitTLS.Addr())
			},
		})

		caCertPath := filepath.Join(env.pkiDir, "ca.crt")
		exitAgent := startE2EAgent(
			t, "exit", caCertPath,
			filepath.Join(env.nodeDir, "exit-1.crt"),
			filepath.Join(env.nodeDir, "exit-1.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
		)
		relayAgent := startE2EAgentWithOpts(
			t, "relay", caCertPath,
			filepath.Join(env.nodeDir, "relay-1.crt"),
			filepath.Join(env.nodeDir, "relay-1.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
			e2eAgentOptions{transitProber: transitProber},
		)

		exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
		relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

		var exitNode, relayNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-1",
			"role":                "exit",
			"agent_addr":          exitAgent.addr,
			"public_ipv4":         "198.51.100.10",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8444,
			"reality_private_key": exitPriv,
			"reality_public_key":  exitPub,
			"reality_short_id":    exitSID,
			"enabled":             true,
		}, http.StatusCreated, &exitNode)
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "relay-1",
			"role":                "relay",
			"agent_addr":          relayAgent.addr,
			"public_ipv4":         "198.51.100.20",
			"reality_mode":        "self_steal",
			"reality_sni":         "relay.example.com",
			"cover_tls_port":      9443,
			"reality_private_key": relayPriv,
			"reality_public_key":  relayPub,
			"reality_short_id":    relaySID,
			"enabled":             true,
		}, http.StatusCreated, &relayNode)

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", relayNode.ID), map[string]any{}, http.StatusOK, nil)

		var transitRule server.AlertRuleDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
			"name":         "Relay Transit Down",
			"metric":       metrics.MetricTransitDown,
			"operator":     metrics.OpEQ,
			"threshold":    1,
			"duration_sec": 0,
			"severity":     metrics.SeverityCritical,
			"enabled":      true,
		}, http.StatusCreated, &transitRule)

		// 1. Healthy transit listener: collector tick probes relay -> exit and fires NO transit_down alert.
		if _, err := env.app.Collector().CollectOnce(env.appCtx); err != nil {
			t.Fatalf("CollectOnce(healthy): %v", err)
		}
		if probeAttempts.Load() < 1 {
			t.Fatalf("expected active transit probe to be invoked during CollectOnce")
		}
		var firingList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		if len(firingList.Items) != 0 {
			t.Fatalf("expected 0 firing alerts while transit listener is up, got %+v", firingList.Items)
		}

		// 2. Stop transit listener -> next tick fires transit_down AND sends Telegram alert!
		transitTLS.Stop()
		if _, err := env.app.Collector().CollectOnce(env.appCtx); err != nil {
			t.Fatalf("CollectOnce(transit down): %v", err)
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		if len(firingList.Items) != 1 || firingList.Items[0].RuleID != transitRule.ID || firingList.Items[0].NodeName != "relay-1" {
			t.Fatalf("expected firing transit_down alert on relay-1, got %+v", firingList.Items)
		}
		env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
			return m.ChatID == env.allowedTID && strings.Contains(m.Text, "Relay Transit Down") && strings.Contains(m.Text, "relay-1")
		})

		// 3. Restart transit listener -> next tick resolves transit_down AND sends Telegram recovery!
		transitTLS.Start()
		if _, err := env.app.Collector().CollectOnce(env.appCtx); err != nil {
			t.Fatalf("CollectOnce(transit recovered): %v", err)
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		if len(firingList.Items) != 0 {
			t.Fatalf("expected 0 firing alerts after transit recovery, got %+v", firingList.Items)
		}
		var resolvedList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=resolved", nil, http.StatusOK, &resolvedList)
		if len(resolvedList.Items) == 0 || resolvedList.Items[0].RuleID != transitRule.ID {
			t.Fatalf("expected resolved transit_down alert event, got %+v", resolvedList.Items)
		}
		env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
			return m.ChatID == env.allowedTID && strings.Contains(strings.ToLower(m.Text), "resolved") && strings.Contains(m.Text, "Relay Transit Down")
		})
	})

	t.Run("cert_expiry_days_alert_and_hot_reload", func(t *testing.T) {
		env := startWaveCTestEnv(t, true)

		// Issue short-lived (~5 days) node cert using waygated pki rotate-node --days 5.
		var out, errBuf bytes.Buffer
		if code := run([]string{
			"pki", "rotate-node",
			"--pki-dir", env.pkiDir,
			"--out-dir", env.nodeDir,
			"--name", "exit-cert",
			"--ip", "127.0.0.1",
			"--days", "5",
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("rotate-node 5d failed (%d): %s", code, errBuf.String())
		}

		caCertPath := filepath.Join(env.pkiDir, "ca.crt")
		exitAgent := startE2EAgentWithOpts(
			t, "exit", caCertPath,
			filepath.Join(env.nodeDir, "exit-cert.crt"),
			filepath.Join(env.nodeDir, "exit-cert.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
			e2eAgentOptions{useReloader: true},
		)

		exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
		var exitNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-cert",
			"role":                "exit",
			"agent_addr":          exitAgent.addr,
			"public_ipv4":         "198.51.100.30",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8444,
			"reality_private_key": exitPriv,
			"reality_public_key":  exitPub,
			"reality_short_id":    exitSID,
			"enabled":             true,
		}, http.StatusCreated, &exitNode)

		var certRule server.AlertRuleDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
			"name":         "Cert Expiring Soon",
			"metric":       metrics.MetricCertExpiryDays,
			"operator":     metrics.OpLT,
			"threshold":    30,
			"duration_sec": 0,
			"severity":     metrics.SeverityWarning,
			"enabled":      true,
		}, http.StatusCreated, &certRule)

		// 1. Short-lived cert (~5 days < 30) fires cert_expiry_days alert!
		if _, err := env.app.Collector().CollectOnce(env.appCtx); err != nil {
			t.Fatalf("CollectOnce(short-lived cert): %v", err)
		}
		var firingList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		if len(firingList.Items) != 1 || firingList.Items[0].RuleID != certRule.ID {
			t.Fatalf("expected firing cert_expiry_days alert, got %+v", firingList.Items)
		}
		if firingList.Items[0].Value <= 0 || firingList.Items[0].Value >= 6 {
			t.Fatalf("expected fired cert_expiry_days value ~5, got %.2f", firingList.Items[0].Value)
		}

		// 2. Rotate node cert to 365 days (preserving existing 127.0.0.1 SAN) and hot-reload agent.
		out.Reset()
		errBuf.Reset()
		if code := run([]string{
			"pki", "rotate-node",
			"--pki-dir", env.pkiDir,
			"--out-dir", env.nodeDir,
			"--name", "exit-cert",
			"--days", "365",
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("rotate-node 365d failed (%d): %s", code, errBuf.String())
		}
		if err := exitAgent.reloader.Reload(); err != nil {
			t.Fatalf("agent reloader.Reload: %v", err)
		}

		// 3. Next collector tick observes ~365 days remaining and resolves the alert!
		if _, err := env.app.Collector().CollectOnce(env.appCtx); err != nil {
			t.Fatalf("CollectOnce(rotated cert): %v", err)
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		if len(firingList.Items) != 0 {
			t.Fatalf("expected 0 firing alerts after cert rotation, got %+v", firingList.Items)
		}
		var resolvedList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=resolved", nil, http.StatusOK, &resolvedList)
		if len(resolvedList.Items) == 0 || resolvedList.Items[0].RuleID != certRule.ID {
			t.Fatalf("expected resolved cert_expiry_days alert event, got %+v", resolvedList.Items)
		}
	})
}

func TestWaveCAdminKeygenSessionsOpsE2E(t *testing.T) {
	env := startWaveCTestEnv(t, true)

	// =========================================================================
	// #39: POST /api/v1/nodes/reality-keygen + secret-free audit log
	// =========================================================================
	kgResp, kgRaw := env.api.do(http.MethodPost, "/api/v1/nodes/reality-keygen", map[string]any{}, true)
	if kgResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/nodes/reality-keygen status = %d, want 200; body=%s", kgResp.StatusCode, string(kgRaw))
	}
	if !strings.Contains(strings.ToLower(kgResp.Header.Get("Cache-Control")), "no-store") {
		t.Fatalf("expected Cache-Control: no-store on reality-keygen, got %q", kgResp.Header.Get("Cache-Control"))
	}
	var kp server.RealityKeypairDTO
	if err := json.Unmarshal(kgRaw, &kp); err != nil {
		t.Fatalf("decode reality-keygen response: %v", err)
	}
	if len(kp.PrivateKey) != 43 || len(kp.PublicKey) != 43 || len(kp.ShortID) != 16 {
		t.Fatalf("invalid keypair dimensions: priv=%d pub=%d sid=%d", len(kp.PrivateKey), len(kp.PublicKey), len(kp.ShortID))
	}
	derivedPub, err := xray.DeriveRealityPublicKey(kp.PrivateKey)
	if err != nil || derivedPub != kp.PublicKey {
		t.Fatalf("DeriveRealityPublicKey mismatch: got (%q, %v), want %q", derivedPub, err, kp.PublicKey)
	}
	auditRaw := env.api.mustJSON(http.MethodGet, "/api/v1/audit?action=node.reality_keygen", nil, http.StatusOK, nil)
	if !strings.Contains(string(auditRaw), kp.PublicKey) || !strings.Contains(string(auditRaw), kp.ShortID) {
		t.Fatalf("audit log missing keygen public metadata: %s", string(auditRaw))
	}
	if strings.Contains(string(auditRaw), kp.PrivateKey) || strings.Contains(string(auditRaw), "private_key") {
		t.Fatalf("audit log leaked private_key material: %s", string(auditRaw))
	}

	// =========================================================================
	// #40: Admin sessions listing, revoke-others, and change-password
	// =========================================================================
	// Revoke initial setup session by starting two cleanly labeled sessions with distinct User-Agents.
	clientA := newAPIClient(t, env.app.AdminAddr())
	clientA.userAgent = "WaygateAdmin-Desktop/1.0"
	clientA.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, http.StatusOK, nil)
	// Clean out the env.api setup session first so we verify exact count of 2 labeled sessions.
	env.api.mustJSON(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, http.StatusOK, nil)

	clientB := newAPIClient(t, env.app.AdminAddr())
	clientB.userAgent = "WaygateAdmin-Mobile/2.0"
	clientB.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, http.StatusOK, nil)

	var sessList struct {
		Items []auth.SessionInfo `json:"items"`
	}
	sessRaw := clientA.mustJSON(http.MethodGet, "/api/v1/auth/sessions", nil, http.StatusOK, &sessList)
	if len(sessList.Items) != 2 {
		t.Fatalf("expected 2 active sessions, got %d (%+v)", len(sessList.Items), sessList.Items)
	}
	for _, secret := range []string{"token_hash", "csrf_token", clientA.sessionCookieValue(), clientB.sessionCookieValue(), clientA.csrfToken, clientB.csrfToken} {
		if secret != "" && strings.Contains(string(sessRaw), secret) {
			t.Fatalf("GET /api/v1/auth/sessions leaked forbidden value %q", secret)
		}
	}
	var sawDesktopCurrent, sawMobileOther bool
	for _, s := range sessList.Items {
		if s.UserAgent == "WaygateAdmin-Desktop/1.0" && s.Current {
			sawDesktopCurrent = true
		}
		if s.UserAgent == "WaygateAdmin-Mobile/2.0" && !s.Current {
			sawMobileOther = true
		}
	}
	if !sawDesktopCurrent || !sawMobileOther {
		t.Fatalf("unexpected sessions list: %+v", sessList.Items)
	}

	var revRes server.RevokeOtherSessionsResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, http.StatusOK, &revRes)
	if revRes.Revoked != 1 {
		t.Fatalf("revoke-others revoked = %d, want 1", revRes.Revoked)
	}
	if respB, _ := clientB.do(http.MethodGet, "/api/v1/auth/me", nil, false); respB.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked clientB GET /api/v1/auth/me status = %d, want 401", respB.StatusCode)
	}
	clientA.mustJSON(http.MethodGet, "/api/v1/auth/sessions", nil, http.StatusOK, &sessList)
	if len(sessList.Items) != 1 || !sessList.Items[0].Current {
		t.Fatalf("expected only current session after revoke-others, got %+v", sessList.Items)
	}

	// Change password rotates session + CSRF and invalidates old password.
	oldSessCookie := clientA.sessionCookieValue()
	oldCSRF := clientA.csrfToken
	newPwd := randomTestPassword(t)
	var chPwdRes server.ChangePasswordResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     newPwd,
	}, http.StatusOK, &chPwdRes)
	if !chPwdRes.OK || chPwdRes.CSRFToken == "" || chPwdRes.CSRFToken == oldCSRF {
		t.Fatalf("expected rotated CSRF token on change-password: %+v", chPwdRes)
	}
	if clientA.sessionCookieValue() == "" || clientA.sessionCookieValue() == oldSessCookie {
		t.Fatalf("expected rotated session cookie on change-password")
	}
	clientA.mustJSON(http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK, nil)

	// Old password must fail; new password must succeed.
	checkClient := newAPIClient(t, env.app.AdminAddr())
	if oldResp, _ := checkClient.do(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, false); oldResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("login with old password status = %d, want 401", oldResp.StatusCode)
	}
	checkClient.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": newPwd,
	}, http.StatusOK, nil)

	// =========================================================================
	// #42: POST /api/v1/notify/test (200 enabled, 503 disabled) & /api/v1/system/backup
	// =========================================================================
	var notifyRes server.NotifyTestResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/notify/test", map[string]any{}, http.StatusOK, &notifyRes)
	if !notifyRes.OK || notifyRes.SentTo != 1 {
		t.Fatalf("notify/test response = %+v, want {OK:true SentTo:1}", notifyRes)
	}
	env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == env.allowedTID && strings.Contains(m.Text, "Test notification")
	})

	// Seed a node & user before downloading SQLite backup (disabled node avoids live dial to non-running agent).
	clientA.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "backup-exit-1",
		"role":                "exit",
		"agent_addr":          "10.250.0.10:9223",
		"public_ipv4":         "198.51.100.40",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"enabled":             false,
	}, http.StatusCreated, nil)
	clientA.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "backup-bob",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, http.StatusCreated, nil)

	bkpResp, bkpBytes := clientA.do(http.MethodPost, "/api/v1/system/backup", map[string]any{}, true)
	if bkpResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/system/backup status = %d, want 200; body=%s", bkpResp.StatusCode, string(bkpBytes))
	}
	if !strings.Contains(bkpResp.Header.Get("Content-Type"), "application/octet-stream") {
		t.Fatalf("unexpected backup Content-Type: %q", bkpResp.Header.Get("Content-Type"))
	}
	if !strings.Contains(strings.ToLower(bkpResp.Header.Get("Cache-Control")), "no-store") {
		t.Fatalf("expected Cache-Control: no-store on backup response, got %q", bkpResp.Header.Get("Cache-Control"))
	}
	if len(bkpBytes) < 16 || !strings.HasPrefix(string(bkpBytes), "SQLite format 3\x00") {
		t.Fatalf("downloaded backup does not start with SQLite header (len=%d)", len(bkpBytes))
	}
	stagedBackupDir := filepath.Join(env.app.cfg.DataDir, "backups")
	if bInfo, sErr := os.Lstat(stagedBackupDir); sErr != nil {
		t.Fatalf("expected wired BackupDir %s to exist: %v", stagedBackupDir, sErr)
	} else if bInfo.Mode().Perm() != 0o700 {
		t.Fatalf("BackupDir mode = %04o, want 0700", bInfo.Mode().Perm())
	}
	if leftovers, rErr := os.ReadDir(stagedBackupDir); rErr != nil || len(leftovers) != 0 {
		t.Fatalf("expected zero leftover staging files in %s, got %v (err=%v)", stagedBackupDir, leftovers, rErr)
	}
	bkpDir := filepath.Join(t.TempDir(), "restored")
	if err := os.MkdirAll(bkpDir, 0o700); err != nil {
		t.Fatalf("mkdir bkpDir: %v", err)
	}
	bkpFile := filepath.Join(bkpDir, "downloaded.db")
	if err := os.WriteFile(bkpFile, bkpBytes, 0o600); err != nil {
		t.Fatalf("write downloaded backup: %v", err)
	}
	restored, err := store.Open(bkpFile)
	if err != nil {
		t.Fatalf("store.Open(downloaded backup): %v", err)
	}
	defer func() { _ = restored.Close() }()
	if _, err := restored.GetNodeByName(context.Background(), "backup-exit-1"); err != nil {
		t.Fatalf("downloaded backup missing persisted node backup-exit-1: %v", err)
	}
	if _, err := restored.GetUserByUsername(context.Background(), "backup-bob"); err != nil {
		t.Fatalf("downloaded backup missing persisted user backup-bob: %v", err)
	}

	// Verify POST /api/v1/notify/test returns 503 cleanly when Telegram is disabled (no typed-nil interface!).
	disabledEnv := startWaveCTestEnv(t, false)
	disResp, disRaw := disabledEnv.api.do(http.MethodPost, "/api/v1/notify/test", map[string]any{}, true)
	if disResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("notify/test with Telegram disabled status = %d, want 503; body=%s", disResp.StatusCode, string(disRaw))
	}
}

func TestWaveCVisionStandaloneAndMultiExitE2E(t *testing.T) {
	t.Run("vision_transport_subscriptions", func(t *testing.T) {
		env := startWaveCTestEnv(t, false, WithStrictSingBoxTransport(true))

		var out, errBuf bytes.Buffer
		if code := run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", "exit-vision", "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("issue-node exit-vision failed (%d): %s", code, errBuf.String())
		}
		exitAgent := startE2EAgent(
			t, "exit", filepath.Join(env.pkiDir, "ca.crt"),
			filepath.Join(env.nodeDir, "exit-vision.crt"),
			filepath.Join(env.nodeDir, "exit-vision.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
		)

		priv, pub, sid := generateTestRealityKeyPair(t)
		var exitNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-vision",
			"role":                "exit",
			"agent_addr":          exitAgent.addr,
			"public_ipv4":         "198.51.100.50",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8444,
			"client_transport":    xray.ClientTransportVision,
			"reality_private_key": priv,
			"reality_public_key":  pub,
			"reality_short_id":    sid,
			"enabled":             true,
		}, http.StatusCreated, &exitNode)
		if exitNode.ClientTransport != xray.ClientTransportVision {
			t.Fatalf("node client_transport = %q, want vision", exitNode.ClientTransport)
		}

		var usr server.UserDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
			"username":      "vision-alice",
			"assigned_slot": 0,
			"allow_direct":  true,
		}, http.StatusCreated, &usr)

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, nil)

		// Verify generated Xray config uses tcp + xtls-rprx-vision on direct-v4 while transit-v4 stays xhttp.
		var rendered xray.Config
		if err := json.Unmarshal(exitAgent.runner.LastConfig(), &rendered); err != nil {
			t.Fatalf("unmarshal vision exit xray config: %v", err)
		}
		var checkedDirect, checkedTransit bool
		for _, inb := range rendered.Inbounds {
			if inb.Tag == "direct-v4" {
				checkedDirect = true
				if inb.StreamSettings == nil || inb.StreamSettings.Network != "tcp" {
					t.Fatalf("direct-v4 network = %+v, want tcp for vision", inb.StreamSettings)
				}
				settingsRaw, mErr := json.Marshal(inb.Settings)
				if mErr != nil {
					t.Fatalf("marshal direct-v4 settings: %v", mErr)
				}
				if !strings.Contains(string(settingsRaw), `"flow":"xtls-rprx-vision"`) {
					t.Fatalf("direct-v4 missing xtls-rprx-vision client flow: %s", string(settingsRaw))
				}
			}
			if inb.Tag == "transit-v4" {
				checkedTransit = true
				if inb.StreamSettings == nil || inb.StreamSettings.Network != "xhttp" {
					t.Fatalf("transit-v4 must remain xhttp, got %+v", inb.StreamSettings)
				}
			}
		}
		if !checkedDirect || !checkedTransit {
			t.Fatalf("expected both direct-v4 and transit-v4 inbounds in exit config")
		}

		subHTTP := &http.Client{Timeout: 5 * time.Second}
		t.Cleanup(subHTTP.CloseIdleConnections)
		subBase := fmt.Sprintf("http://%s/%s/%s", env.app.SubAddr(), env.subPrefix, usr.SubToken)

		// 1. sing-box strict mode: 200 native sing-box 1.12+ JSON, flow=xtls-rprx-vision, ZERO warning header.
		sbResp, sbBody := httpGet(t, subHTTP, subBase+"?format=singbox&strict=1")
		if sbResp.StatusCode != http.StatusOK {
			t.Fatalf("GET singbox&strict=1 status = %d, want 200; body=%s", sbResp.StatusCode, string(sbBody))
		}
		if warn := sbResp.Header.Get(sub.HeaderFormatWarning); warn != "" {
			t.Fatalf("expected zero %s header for vision node, got %q", sub.HeaderFormatWarning, warn)
		}
		var sbDoc struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		if err := json.Unmarshal(sbBody, &sbDoc); err != nil {
			t.Fatalf("decode singbox json: %v; body=%s", err, string(sbBody))
		}
		foundVisionOB := false
		for _, ob := range sbDoc.Outbounds {
			if ob["type"] == "vless" {
				foundVisionOB = true
				if ob["flow"] != "xtls-rprx-vision" {
					t.Fatalf("singbox vless outbound flow = %v, want xtls-rprx-vision", ob["flow"])
				}
				if _, hasTransport := ob["transport"]; hasTransport {
					t.Fatalf("singbox vision outbound must omit transport field, got %v", ob["transport"])
				}
			}
		}
		if !foundVisionOB {
			t.Fatalf("singbox config missing vless vision outbound: %s", string(sbBody))
		}

		// Also verify User-Agent: sing-box/1.12.0 auto-detection returns native sing-box JSON without warning.
		uaReq, err := http.NewRequest(http.MethodGet, subBase, nil)
		if err != nil {
			t.Fatalf("NewRequest singbox UA: %v", err)
		}
		uaReq.Header.Set("User-Agent", "sing-box/1.12.0")
		uaResp, err := subHTTP.Do(uaReq)
		if err != nil {
			t.Fatalf("GET with sing-box UA: %v", err)
		}
		uaBody, _ := io.ReadAll(uaResp.Body)
		_ = uaResp.Body.Close()
		if uaResp.StatusCode != http.StatusOK || uaResp.Header.Get(sub.HeaderFormatWarning) != "" || !strings.Contains(string(uaBody), `"xtls-rprx-vision"`) {
			t.Fatalf("sing-box UA response unexpected: status=%d warn=%q body=%s", uaResp.StatusCode, uaResp.Header.Get(sub.HeaderFormatWarning), string(uaBody))
		}

		// 2. VLESS subscription URI contains flow=xtls-rprx-vision and type=tcp.
		vlessResp, vlessBody := httpGet(t, subHTTP, subBase+"?format=vless")
		if vlessResp.StatusCode != http.StatusOK {
			t.Fatalf("GET format=vless status = %d, want 200", vlessResp.StatusCode)
		}
		decodedVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(vlessBody)))
		if err != nil {
			t.Fatalf("base64 decode vless sub: %v", err)
		}
		vlessText := string(decodedVLESS)
		if !strings.Contains(vlessText, "flow=xtls-rprx-vision") || !strings.Contains(vlessText, "type=tcp") {
			t.Fatalf("vless URI missing vision params (flow=xtls-rprx-vision & type=tcp): %s", vlessText)
		}

		// 3. Clash YAML contains network: "tcp" and flow: "xtls-rprx-vision".
		clashResp, clashBody := httpGet(t, subHTTP, subBase+"?format=clash")
		if clashResp.StatusCode != http.StatusOK {
			t.Fatalf("GET format=clash status = %d, want 200", clashResp.StatusCode)
		}
		clashText := string(clashBody)
		if !strings.Contains(clashText, `network: "tcp"`) || !strings.Contains(clashText, `flow: "xtls-rprx-vision"`) {
			t.Fatalf("clash YAML missing vision tcp/flow fields:\n%s", clashText)
		}
	})

	t.Run("standalone_exit_slot_routing", func(t *testing.T) {
		env := startWaveCTestEnv(t, false)

		var out, errBuf bytes.Buffer
		if code := run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", "exit-solo", "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv); code != 0 {
			t.Fatalf("issue-node exit-solo failed (%d): %s", code, errBuf.String())
		}
		exitAgent := startE2EAgent(
			t, "exit", filepath.Join(env.pkiDir, "ca.crt"),
			filepath.Join(env.nodeDir, "exit-solo.crt"),
			filepath.Join(env.nodeDir, "exit-solo.key"),
			env.probeSrv.Listener.Addr().String(), "0.15",
		)

		priv, pub, sid := generateTestRealityKeyPair(t)
		var exitNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-solo",
			"role":                "exit",
			"agent_addr":          exitAgent.addr,
			"public_ipv4":         "198.51.100.60",
			"public_ipv6":         "2001:db8::60",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8444,
			"reality_private_key": priv,
			"reality_public_key":  pub,
			"reality_short_id":    sid,
			"enabled":             true,
		}, http.StatusCreated, &exitNode)

		// Configure slot 1 upstream (0 relays exist in cluster!).
		var up server.UpstreamDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]string{
			"name":       "solo-socks",
			"raw_config": "socks5://203.0.113.50:1080#solo-socks",
		}, http.StatusCreated, &up)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/slots/1/upstreams/%d/probe", up.ID), map[string]string{
			"probe_url": "http://198.51.100.99/ip",
		}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
			"mode":        "upstream",
			"upstream_id": up.ID,
			"label":       "Solo Upstream",
		}, http.StatusOK, nil)

		var soloUser server.UserDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
			"username":      "solo-alice",
			"assigned_slot": 1,
			"allow_direct":  true,
		}, http.StatusCreated, &soloUser)

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, nil)

		var exitCfg xray.Config
		if err := json.Unmarshal(exitAgent.runner.LastConfig(), &exitCfg); err != nil {
			t.Fatalf("unmarshal standalone exit config: %v", err)
		}
		foundEgress1Rule := false
		egress1RuleIdx := -1
		directDefaultIdx := -1
		for idx, rule := range exitCfg.Routing.Rules {
			hasDirectInb := false
			for _, tag := range rule.InboundTag {
				if tag == "direct-v4" || tag == "direct-v6" {
					hasDirectInb = true
				}
			}
			if !hasDirectInb {
				continue
			}
			if rule.OutboundTag == "egress-1" && len(rule.User) > 0 {
				for _, u := range rule.User {
					if u == "solo-alice" {
						foundEgress1Rule = true
						egress1RuleIdx = idx
					}
				}
			}
			if rule.OutboundTag == "egress-0" && len(rule.User) == 0 {
				directDefaultIdx = idx
			}
		}
		if !foundEgress1Rule {
			t.Fatalf("standalone exit config missing direct-v4/v6 routing rule for solo-alice -> egress-1: %+v", exitCfg.Routing.Rules)
		}
		if directDefaultIdx >= 0 && egress1RuleIdx > directDefaultIdx {
			t.Fatalf("per-user slot 1 rule (idx=%d) must precede default direct->egress-0 rule (idx=%d)", egress1RuleIdx, directDefaultIdx)
		}

		// Verify subscription serves standalone direct exit endpoint for solo-alice.
		subHTTP := &http.Client{Timeout: 5 * time.Second}
		t.Cleanup(subHTTP.CloseIdleConnections)
		subResp, subBody := httpGet(t, subHTTP, fmt.Sprintf("http://%s/%s/%s?format=vless", env.app.SubAddr(), env.subPrefix, soloUser.SubToken))
		if subResp.StatusCode != http.StatusOK {
			t.Fatalf("standalone exit subscription status = %d, want 200", subResp.StatusCode)
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(subBody)))
		if err != nil {
			t.Fatalf("base64 decode standalone sub: %v", err)
		}
		if !strings.Contains(string(decoded), "198.51.100.60:443") {
			t.Fatalf("standalone subscription missing direct exit endpoint 198.51.100.60:443: %s", string(decoded))
		}
	})

	t.Run("multi_exit_per_relay_binding", func(t *testing.T) {
		env := startWaveCTestEnv(t, false)

		var out, errBuf bytes.Buffer
		for _, nodeName := range []string{"exit-1", "exit-2", "relay-bound"} {
			if code := run([]string{
				"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
				"--name", nodeName, "--ip", "127.0.0.1",
			}, nil, &out, &errBuf, noEnv); code != 0 {
				t.Fatalf("issue-node %s failed (%d): %s", nodeName, code, errBuf.String())
			}
		}

		caCertPath := filepath.Join(env.pkiDir, "ca.crt")
		exit1Agent := startE2EAgent(
			t, "exit", caCertPath,
			filepath.Join(env.nodeDir, "exit-1.crt"),
			filepath.Join(env.nodeDir, "exit-1.key"),
			env.probeSrv.Listener.Addr().String(), "0.10",
		)
		exit2Agent := startE2EAgent(
			t, "exit", caCertPath,
			filepath.Join(env.nodeDir, "exit-2.crt"),
			filepath.Join(env.nodeDir, "exit-2.key"),
			env.probeSrv.Listener.Addr().String(), "0.10",
		)
		relayAgent := startE2EAgent(
			t, "relay", caCertPath,
			filepath.Join(env.nodeDir, "relay-bound.crt"),
			filepath.Join(env.nodeDir, "relay-bound.key"),
			env.probeSrv.Listener.Addr().String(), "0.10",
		)

		exit1Priv, exit1Pub, exit1SID := generateTestRealityKeyPair(t)
		exit2Priv, exit2Pub, exit2SID := generateTestRealityKeyPair(t)
		relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

		var exit1Node, exit2Node, relayNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-1",
			"role":                "exit",
			"agent_addr":          exit1Agent.addr,
			"public_ipv4":         "198.51.100.11",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit1.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8444,
			"reality_private_key": exit1Priv,
			"reality_public_key":  exit1Pub,
			"reality_short_id":    exit1SID,
			"enabled":             true,
		}, http.StatusCreated, &exit1Node)
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-2",
			"role":                "exit",
			"agent_addr":          exit2Agent.addr,
			"public_ipv4":         "198.51.100.12",
			"reality_mode":        "self_steal",
			"reality_sni":         "exit2.example.com",
			"cover_tls_port":      9443,
			"direct_port":         8443,
			"transit_port":        8445,
			"reality_private_key": exit2Priv,
			"reality_public_key":  exit2Pub,
			"reality_short_id":    exit2SID,
			"enabled":             true,
		}, http.StatusCreated, &exit2Node)

		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "relay-bound",
			"role":                "relay",
			"agent_addr":          relayAgent.addr,
			"public_ipv4":         "198.51.100.22",
			"reality_mode":        "self_steal",
			"reality_sni":         "relay.example.com",
			"cover_tls_port":      9443,
			"target_exit_node_id": exit2Node.ID,
			"reality_private_key": relayPriv,
			"reality_public_key":  relayPub,
			"reality_short_id":    relaySID,
			"enabled":             true,
		}, http.StatusCreated, &relayNode)
		if relayNode.TargetExitNodeID == nil || *relayNode.TargetExitNodeID != exit2Node.ID {
			t.Fatalf("relay target_exit_node_id = %v, want %d", relayNode.TargetExitNodeID, exit2Node.ID)
		}

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exit1Node.ID), map[string]any{}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exit2Node.ID), map[string]any{}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", relayNode.ID), map[string]any{}, http.StatusOK, nil)

		relayCfgRaw := string(relayAgent.runner.LastConfig())
		if !strings.Contains(relayCfgRaw, `"198.51.100.12"`) || !strings.Contains(relayCfgRaw, `"exit2.example.com"`) || !strings.Contains(relayCfgRaw, exit2Pub) {
			t.Fatalf("relay-bound config did not target exit-2 (198.51.100.12 / exit2.example.com):\n%s", relayCfgRaw)
		}
		if strings.Contains(relayCfgRaw, `"198.51.100.11"`) || strings.Contains(relayCfgRaw, `"exit1.example.com"`) || strings.Contains(relayCfgRaw, exit1Pub) {
			t.Fatalf("relay-bound config unexpectedly referenced exit-1 instead of bound exit-2:\n%s", relayCfgRaw)
		}
	})
}
