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
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/xray"
	"github.com/prorok210/waygate/web"
)

// --- E2E Test Doubles (real mTLS agent.Server with mock XrayRunner / GRPCClient / SOCKS5 probe) ---

type e2eXrayRunner struct {
	mu      sync.Mutex
	running bool
	version string
	lastCfg []byte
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
	r.running = true
	r.mu.Unlock()
	return nil
}

func (r *e2eXrayRunner) IsRunning(_ context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *e2eXrayRunner) Version(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version, nil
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
	cancel   context.CancelFunc
	done     chan struct{}
	serveErr error
}

func startE2EAgent(
	t *testing.T,
	role string,
	caCertPath, certPath, keyPath string,
	probeTargetAddr string,
	load1 string,
) *e2eAgentInstance {
	t.Helper()
	tlsCfg, err := pki.ServerTLSConfigFromFiles(caCertPath, certPath, keyPath, pki.DefaultClientCN)
	if err != nil {
		t.Fatalf("agent(%s) ServerTLSConfigFromFiles: %v", role, err)
	}
	runner := &e2eXrayRunner{running: true, version: "25.3.6"}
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
	})
	if err != nil {
		t.Fatalf("agent(%s) NewProber: %v", role, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("agent(%s) listen: %v", role, err)
	}
	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:  ln.Addr().String(),
		Role:        role,
		TLSConfig:   tlsCfg,
		XrayManager: xrayMgr,
		GRPCClient:  grpcMock,
		SysMetrics:  sysMetrics,
		Prober:      prober,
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
	enableCode, err := auth.GenerateTOTPCode(totpSetup.Secret, clockFn())
	if err != nil {
		t.Fatalf("GenerateTOTPCode(enable): %v", err)
	}
	var totpEnable server.TOTPEnableResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": enableCode}, http.StatusOK, &totpEnable)
	if !totpEnable.TOTPEnabled || len(totpEnable.RecoveryCodes) != auth.RecoveryCodeCount {
		t.Fatalf("unexpected TOTP enable response: %+v", totpEnable)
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
	// 4. Create user -> live sync to agents -> fetch ALL 4 sub formats on isolated Sub listener
	// =========================================================================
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

	// Verify live user sync pushed alice to BOTH agents without ever touching transit-* inbounds.
	assertAgentGRPCAdded(t, exitAgent.grpc, "alice", "direct-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, "alice", "slot-0-v4")
	assertNoProtectedInboundTouched(t, exitAgent.grpc)
	assertNoProtectedInboundTouched(t, relayAgent.grpc)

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
	// 5. Disable user -> verify ALL 4 formats return zero active proxy nodes
	// =========================================================================
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", alice.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &alice)
	if alice.Status != "disabled" {
		t.Fatalf("alice status = %q, want disabled", alice.Status)
	}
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

	// Apply upstream on slot 1 -> reconciles BOTH exit & relay agents.
	var appliedSlot server.SlotDTO
	api.mustJSON(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":        "upstream",
		"upstream_id": createdUp.ID,
	}, http.StatusOK, &appliedSlot)
	if appliedSlot.Mode != "upstream" || appliedSlot.ActiveUpstreamID == nil || *appliedSlot.ActiveUpstreamID != createdUp.ID {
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
