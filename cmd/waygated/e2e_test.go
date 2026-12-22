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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	clustersync "github.com/prorok210/waygate/internal/sync"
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
	defer func() { _ = c.Close() }()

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
	defer func() { _ = up.Close() }()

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
					id, ok := u["update_id"].(int64)
					if !ok {
						continue
					}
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

func (m *mockTelegramServer) WaitForMessage(t *testing.T, timeout time.Duration, pred func(mockTelegramMessage) bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, msg := range m.SentMessages() {
			if pred(msg) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.FailNowf(t, "telegram timeout", "timed out waiting for Telegram message; received so far: %+v", m.SentMessages())
}

func writeProcFixture(t *testing.T, load1 string) string {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "net"), 0o700), "mkdir proc/net")
	files := map[string]string{
		"stat":    "cpu  1200 100 300 8400 100 0 0 0\n",
		"meminfo": "MemTotal:       4194304 kB\nMemFree:        1048576 kB\nMemAvailable:   2097152 kB\n",
		"net/dev": "Inter-|   Receive |  Transmit\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n  eth0: 1000000 1000 0 0 0 0 0 0 2000000 2000 0 0 0 0 0 0\n",
		"loadavg": load1 + " 1.40 1.10 2/128 4321\n",
		"uptime":  "86400.50 172000.25\n",
	}
	for rel, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600), "write proc/%s", rel)
	}
	return root
}

func generateTestRealityKeyPair(t *testing.T) (privKey, pubKey, shortID string) {
	t.Helper()
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err, "X25519 GenerateKey")
	var sid [4]byte
	_, err = rand.Read(sid[:])
	require.NoError(t, err, "rand shortID")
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
		require.NoError(t, err, "agent(%s) NewServerTLSReloader", role)
		tlsCfg = reloader.TLSConfig()
		certExpiryFn = func() *float64 {
			d := reloader.MinExpiryDays(time.Now().UTC())
			return &d
		}
	} else {
		tlsCfg, err = pki.ServerTLSConfigFromFiles(caCertPath, certPath, keyPath, pki.DefaultClientCN)
		require.NoError(t, err, "agent(%s) ServerTLSConfigFromFiles", role)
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
	require.NoError(t, err, "agent(%s) NewXrayManager", role)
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
	require.NoError(t, err, "agent(%s) NewProber", role)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "agent(%s) listen", role)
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
		require.NoError(t, err, "agent(%s) NewServer", role)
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
			assert.NoError(t, inst.serveErr, "agent(%s) serve error", role)
		case <-time.After(15 * time.Second):
			assert.Failf(t, "agent shutdown timeout", "agent(%s) did not shut down cleanly", role)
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
	require.NoError(t, err, "generate probe TLS key")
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
	require.NoError(t, err, "create probe TLS cert")
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err, "parse probe TLS cert")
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
	require.NoError(t, err, "NewNetProber")
	return prober
}

type testHTTPResp struct {
	StatusCode int
	Header     http.Header
	Cookies    []*http.Cookie
}

func snapshotHTTPResp(t *testing.T, resp *http.Response, label string) (testHTTPResp, []byte) {
	t.Helper()
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err, "read body %s", label)
	return testHTTPResp{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Cookies:    resp.Cookies(),
	}, raw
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
	require.NoError(t, err, "cookiejar.New")
	return &apiClient{
		t:       t,
		baseURL: "http://" + adminAddr,
		http: &http.Client{
			Jar:     jar,
			Timeout: 10 * time.Second,
		},
	}
}

func (c *apiClient) do(method, path string, body any, sendCSRF bool) (testHTTPResp, []byte) {
	c.t.Helper()
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(c.t, err, "marshal %s %s", method, path)
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, bodyReader)
	require.NoError(c.t, err, "NewRequest %s %s", method, path)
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
	require.NoError(c.t, err, "HTTP %s %s", method, path)
	snap, raw := snapshotHTTPResp(c.t, resp, method+" "+path)
	for _, ck := range snap.Cookies {
		if ck.Name == auth.CSRFCookieName && ck.Value != "" && ck.MaxAge >= 0 {
			c.csrfToken = ck.Value
		}
	}
	return snap, raw
}

func (c *apiClient) sessionCookieValue() string {
	c.t.Helper()
	u, err := url.Parse(c.baseURL + "/")
	require.NoError(c.t, err, "parse baseURL")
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
	require.Equal(c.t, wantStatus, resp.StatusCode, "%s %s body=%s", method, path, string(raw))
	if dst != nil {
		require.NoError(c.t, json.Unmarshal(raw, dst), "decode %s %s: body=%s", method, path, string(raw))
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
	require.NoError(t, os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600), "write telegram token")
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
	require.Equal(t, 0, run([]string{"version"}, nil, &out, &errBuf, noEnv), "CLI version stderr=%s", errBuf.String())
	assert.Contains(t, out.String(), fmt.Sprintf("web_embedded=%t", web.Embedded()))

	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv), "CLI pki init stderr=%s", errBuf.String())
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 0, run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv), "CLI pki issue-node %s stderr=%s", nodeName, errBuf.String())
	}

	initialPwd := randomTestPassword(t)
	finalPwd := randomTestPassword(t)

	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(initialPwd+"\n"), &out, &errBuf, noEnv), "CLI admin init stderr=%s", errBuf.String())

	// Verify admin reset-password rotates password & revokes sessions before starting App.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"admin", "reset-password", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(finalPwd+"\n"), &out, &errBuf, noEnv), "CLI admin reset-password stderr=%s", errBuf.String())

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
	require.NoError(t, err, "config.LoadWithEnv")
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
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
	require.NoError(t, err, "NewApp")

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err, "App.Start")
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
		assert.NoError(t, app.Close(shutCtx), "App.Close")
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
	require.Equal(t, http.StatusUnauthorized, oldLoginResp.StatusCode)

	var loginRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": finalPwd,
	}, http.StatusOK, &loginRes)
	require.True(t, loginRes.Authenticated)
	require.NotEmpty(t, loginRes.CSRFToken)
	api.csrfToken = loginRes.CSRFToken

	// CSRF enforcement: unsafe request WITHOUT X-Waygate-CSRF -> 403!
	noCSRFResp, _ := api.do(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, false)
	require.Equal(t, http.StatusForbidden, noCSRFResp.StatusCode)

	// TOTP setup & enable with valid CSRF token -> 403 step_up_required before step-up, 200 after step-up!
	noStepUpResp, noStepUpRaw := api.do(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, true)
	require.Equal(t, http.StatusForbidden, noStepUpResp.StatusCode, "body=%s", string(noStepUpRaw))
	assert.Contains(t, string(noStepUpRaw), "step_up_required")
	var stepUpRes server.StepUpResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": finalPwd}, http.StatusOK, &stepUpRes)
	require.True(t, stepUpRes.OK)

	var totpSetup server.TOTPSetupResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, http.StatusOK, &totpSetup)
	require.NotEmpty(t, totpSetup.Secret)
	assert.True(t, strings.HasPrefix(totpSetup.OTPAuthURI, "otpauth://totp/"), "unexpected otpauth URI: %q", totpSetup.OTPAuthURI)
	assert.Contains(t, totpSetup.QRSVG, "<svg")
	assert.Contains(t, totpSetup.QRSVG, "</svg>")
	enableCode, err := auth.GenerateTOTPCode(totpSetup.Secret, clockFn())
	require.NoError(t, err, "GenerateTOTPCode(enable)")
	sessBeforeEnable := api.sessionCookieValue()
	require.NotEmpty(t, sessBeforeEnable, "expected active session cookie before TOTP enable")

	var totpEnable server.TOTPEnableResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": enableCode}, http.StatusOK, &totpEnable)
	require.True(t, totpEnable.TOTPEnabled)
	require.Len(t, totpEnable.RecoveryCodes, auth.RecoveryCodeCount)
	require.NotEmpty(t, totpEnable.CSRFToken)
	require.NotEqual(t, loginRes.CSRFToken, totpEnable.CSRFToken, "TOTP enable must rotate csrf_token")
	sessAfterEnable := api.sessionCookieValue()
	require.NotEmpty(t, sessAfterEnable)
	require.NotEqual(t, sessBeforeEnable, sessAfterEnable, "TOTP enable must rotate session cookie")
	api.csrfToken = totpEnable.CSRFToken

	// Old session cookie MUST be rejected with 401 after TOTP enable rotation.
	staleReq, err := http.NewRequest(http.MethodGet, "http://"+app.AdminAddr()+"/api/v1/auth/me", nil)
	require.NoError(t, err, "NewRequest stale /auth/me")
	staleReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessBeforeEnable})
	staleResp, err := (&http.Client{Timeout: 5 * time.Second}).Do(staleReq)
	require.NoError(t, err, "stale /auth/me request")
	_ = staleResp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, staleResp.StatusCode)

	// Rotated session + fresh CSRF token succeed on /auth/me and /auth/logout.
	var meAfterEnable server.MeResponse
	api.mustJSON(http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK, &meAfterEnable)
	assert.True(t, meAfterEnable.Admin.TOTPEnabled)
	assert.Equal(t, totpEnable.CSRFToken, meAfterEnable.CSRFToken)

	// Logout, advance clock by 35s to next TOTP window, and verify 2FA login challenge + verify flow!
	api.mustJSON(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, http.StatusOK, nil)
	api.csrfToken = ""
	advanceClock(35 * time.Second)

	var challengeRes server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": finalPwd,
	}, http.StatusOK, &challengeRes)
	require.False(t, challengeRes.Authenticated)
	require.True(t, challengeRes.TOTPRequired)
	require.NotEmpty(t, challengeRes.ChallengeToken)

	loginCode, err := auth.GenerateTOTPCode(totpSetup.Secret, clockFn())
	require.NoError(t, err, "GenerateTOTPCode(login)")
	var totpDone server.LoginResponse
	api.mustJSON(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": challengeRes.ChallengeToken,
		"code":            loginCode,
	}, http.StatusOK, &totpDone)
	require.True(t, totpDone.Authenticated)
	require.NotEmpty(t, totpDone.CSRFToken)
	require.NotNil(t, totpDone.Admin)
	require.True(t, totpDone.Admin.TOTPEnabled)
	api.csrfToken = totpDone.CSRFToken

	// Audit log contains auth/TOTP events and NEVER leaks secrets.
	var auditList struct {
		Items []server.AuditDTO `json:"items"`
	}
	auditRaw := api.mustJSON(http.MethodGet, "/api/v1/audit?limit=50", nil, http.StatusOK, &auditList)
	require.NotEmpty(t, auditList.Items, "expected audit entries after login & TOTP")
	assert.NotContains(t, string(auditRaw), finalPwd, "audit log leaked password")
	assert.NotContains(t, string(auditRaw), totpSetup.Secret, "audit log leaked TOTP secret")

	// =========================================================================
	// 3. Create exit & relay nodes via Admin API -> sync & reconcile -> verify real mTLS agents
	// =========================================================================
	exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
	relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

	var exitNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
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

	// Create a 1-hop direct chain on exit-1 and a 2-hop relay-1 -> exit-1 chain (both entry_port 0 -> client-v4/v6).
	var directChain, transitChain server.ChainDTO
	api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "direct-exit-1",
		"label":       "Direct",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": exitNode.ID}},
	}, http.StatusCreated, &directChain)
	api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "relay-to-exit-1",
		"label":       "Relay Route",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": relayNode.ID},
			{"hop_order": 1, "node_id": exitNode.ID, "transit_family": "ipv4"},
		},
	}, http.StatusCreated, &transitChain)

	// Sync exit & relay individually via Admin API, then ReconcileCluster.
	var exitSyncResp, relaySyncResp server.NodeSyncResponse
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, &exitSyncResp)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", relayNode.ID), map[string]any{}, http.StatusOK, &relaySyncResp)
	require.True(t, exitSyncResp.OK)
	require.Len(t, exitSyncResp.ConfigHash, 64)
	require.True(t, relaySyncResp.OK)
	require.Len(t, relaySyncResp.ConfigHash, 64)
	require.NoError(t, app.Syncer().ReconcileCluster(appCtx), "ReconcileCluster")

	// Verify BOTH mTLS agents received valid Xray configs: transit-v4 + client-v4/v6 on exit (ExitSNIMux), unified client on relay.
	var exitCfg, relayCfg xray.Config
	require.NoError(t, json.Unmarshal(exitAgent.runner.LastConfig(), &exitCfg), "parse exit Xray config")
	require.NoError(t, json.Unmarshal(relayAgent.runner.LastConfig(), &relayCfg), "parse relay Xray config")
	assertHasInbound(t, exitCfg, "transit-v4")
	assertHasInbound(t, exitCfg, "client-v4")
	assertHasInbound(t, relayCfg, "client")

	// Verify last_config_hash persisted in PostgreSQL.
	storedExit, err := app.Store().GetNodeByID(appCtx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, exitSyncResp.ConfigHash, storedExit.LastConfigHash)
	storedRelay, err := app.Store().GetNodeByID(appCtx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, relaySyncResp.ConfigHash, storedRelay.LastConfigHash)

	// =========================================================================
	// 4. Create user -> live sync to agents (WITHOUT /nodes/{id}/sync) -> fetch ALL 4 sub formats
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	var alice server.UserDetailDTO
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "alice",
		"initial_subscription": map[string]any{
			"name":                "default",
			"traffic_limit_bytes": int64(100 << 30),
			"chain_ids":           []int64{directChain.ID, transitChain.ID},
		},
	}, http.StatusCreated, &alice)
	require.Len(t, alice.Subscriptions, 1)
	aliceSub := alice.Subscriptions[0]
	require.NotEmpty(t, aliceSub.VLESSUUID)
	require.NotEmpty(t, aliceSub.SubToken)
	require.Equal(t, "alice/default", aliceSub.XrayEmail)

	// Verify live user sync pushed alice/default ONCE to BOTH agents automatically (via server -> nodeControllerAdapter.SyncUsersLive)
	// without ever calling /nodes/{id}/sync or touching transit-* inbounds.
	aliceDirectEmail := xray.FormatChainUserEmail("alice/default", directChain.ID)
	aliceTransitEmail := xray.FormatChainUserEmail("alice/default", transitChain.ID)
	assertAgentGRPCAdded(t, exitAgent.grpc, aliceDirectEmail, "client-v4")
	assertAgentGRPCAdded(t, exitAgent.grpc, aliceDirectEmail, "client-v6")
	assertAgentGRPCAdded(t, relayAgent.grpc, aliceTransitEmail, "client")
	assert.Equal(t, 1, exitAgent.grpc.CountCalls("add", aliceDirectEmail, "client-v4"), "expected exactly 1 live AddUser on exit client-v4")
	assert.Equal(t, 1, relayAgent.grpc.CountCalls("add", aliceTransitEmail, "client"), "expected exactly 1 live AddUser on relay client")
	assertNoProtectedInboundTouched(t, exitAgent.grpc)
	assertNoProtectedInboundTouched(t, relayAgent.grpc)

	var userCreateAudit struct {
		Items []server.AuditDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/audit?action=user.create&limit=5", nil, http.StatusOK, &userCreateAudit)
	require.NotEmpty(t, userCreateAudit.Items, "expected user.create audit entry")
	var createMeta map[string]any
	require.NoError(t, json.Unmarshal(userCreateAudit.Items[0].Meta, &createMeta))
	assert.Equal(t, true, createMeta["live_sync_ok"])

	// Admin subscription preview endpoint includes inline SVG QR.
	var subPreview server.SubscriptionPreviewDTO
	api.mustJSON(http.MethodGet, fmt.Sprintf("/api/v1/subscriptions/%d/subscription", aliceSub.ID), nil, http.StatusOK, &subPreview)
	assert.Contains(t, subPreview.QRSVG, "<svg")
	assert.Contains(t, subPreview.SubURL, "/"+subPrefix+"/"+aliceSub.SubToken)
	assert.NotEmpty(t, subPreview.Formats.JSON)

	// Fetch ALL 4 subscription formats from the physically isolated Subscription listener!
	subBase := "http://" + app.SubAddr()
	subClient := &http.Client{Timeout: 5 * time.Second}
	subPath := fmt.Sprintf("/%s/%s", subPrefix, aliceSub.SubToken)

	// 4a. VLESS base64
	vlessResp, vlessBody := httpGet(t, subClient, subBase+subPath+"?format=vless")
	require.Equal(t, http.StatusOK, vlessResp.StatusCode, "body=%s", string(vlessBody))
	assert.NotEmpty(t, vlessResp.Header.Get("Subscription-Userinfo"))
	assert.Equal(t, "no-store", vlessResp.Header.Get("Cache-Control"))
	decodedVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(vlessBody)))
	require.NoError(t, err, "base64 decode vless sub")
	assert.Contains(t, string(decodedVLESS), "vless://"+aliceSub.VLESSUUID+"@")

	// 4b. sing-box JSON
	sbResp, sbBody := httpGet(t, subClient, subBase+subPath+"?format=singbox")
	require.Equal(t, http.StatusOK, sbResp.StatusCode)
	var sbDoc map[string]any
	require.NoError(t, json.Unmarshal(sbBody, &sbDoc), "invalid sing-box JSON")
	assert.Contains(t, string(sbBody), aliceSub.VLESSUUID)

	// 4c. Clash YAML
	clashResp, clashBody := httpGet(t, subClient, subBase+subPath+"?format=clash")
	require.Equal(t, http.StatusOK, clashResp.StatusCode)
	assert.Contains(t, string(clashBody), "proxies:")
	assert.Contains(t, string(clashBody), aliceSub.VLESSUUID)

	// 4d. HTML with embedded SVG QR
	htmlResp, htmlBody := httpGet(t, subClient, subBase+subPath+"?format=html")
	require.Equal(t, http.StatusOK, htmlResp.StatusCode)
	assert.Contains(t, string(htmlBody), "<svg")
	assert.Contains(t, string(htmlBody), "alice")

	// Subscription listener isolation: /healthz -> 200, admin routes -> 404!
	hzResp, _ := httpGet(t, subClient, subBase+"/healthz")
	require.Equal(t, http.StatusOK, hzResp.StatusCode)
	for _, forbiddenPath := range []string{"/api/v1/health", "/api/v1/users"} {
		resp404, _ := httpGet(t, subClient, subBase+forbiddenPath)
		require.Equal(t, http.StatusNotFound, resp404.StatusCode, "sub %s", forbiddenPath)
	}

	// =========================================================================
	// 5. Disable user -> auto live sync RemoveUser -> verify ALL 4 formats return zero active proxy nodes
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", alice.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &alice)
	require.Equal(t, "disabled", alice.Status)
	assertAgentGRPCRemoved(t, exitAgent.grpc, aliceDirectEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, aliceTransitEmail)

	for _, fmtName := range []string{"vless", "singbox", "clash"} {
		resp, body := httpGet(t, subClient, subBase+subPath+"?format="+fmtName)
		require.Equal(t, http.StatusForbidden, resp.StatusCode, "disabled user format=%s", fmtName)
		assert.NotContains(t, string(body), aliceSub.VLESSUUID, "disabled user format=%s leaked UUID", fmtName)
		assert.NotContains(t, string(body), "vless://", "disabled user format=%s leaked vless URI", fmtName)
	}
	disHTMLResp, disHTMLBody := httpGet(t, subClient, subBase+subPath+"?format=html")
	require.Equal(t, http.StatusOK, disHTMLResp.StatusCode)
	assert.NotContains(t, string(disHTMLBody), "vless://")
	assert.Contains(t, strings.ToLower(string(disHTMLBody)), "disabled")

	// Re-enable alice for metrics & traffic accounting check.
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", alice.ID), map[string]any{
		"status": "active",
	}, http.StatusOK, &alice)

	// =========================================================================
	// 6. Metrics cycle + traffic delta + alert rule firing + Telegram alert & read-only commands
	// =========================================================================
	relayAgent.grpc.SetTraffic([]proto.UserTrafficDelta{
		{Email: "alice/default", UplinkBytes: 1_024_000, DownlinkBytes: 4_096_000},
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

	_, err = app.Collector().CollectOnce(appCtx)
	require.NoError(t, err, "Collector.CollectOnce")

	var summary server.MetricsSummaryResponse
	api.mustJSON(http.MethodGet, "/api/v1/metrics/summary", nil, http.StatusOK, &summary)
	require.Len(t, summary.Nodes, 2)
	assert.GreaterOrEqual(t, summary.ActiveAlertsCount, 1)
	assert.Equal(t, 1, summary.ActiveUsers)
	foundExitMetrics := false
	for _, n := range summary.Nodes {
		if n.NodeID == exitNode.ID {
			foundExitMetrics = true
			assert.True(t, n.XrayUp)
			assert.GreaterOrEqual(t, n.Load1, 2.0)
			assert.NotZero(t, n.MemTotalBytes)
			assert.GreaterOrEqual(t, n.DiskUsedPct, 39.0)
		}
	}
	require.True(t, foundExitMetrics, "exit node missing from metrics summary")

	var tsResp server.MetricsTimeseriesResponse
	api.mustJSON(http.MethodGet, fmt.Sprintf("/api/v1/metrics/timeseries?node_id=%d&range=1h", exitNode.ID), nil, http.StatusOK, &tsResp)
	require.NotEmpty(t, tsResp.Points, "expected non-empty timeseries points for exit node")

	// Verify user traffic delta persisted into aggregated total_traffic_used_bytes.
	var usersList struct {
		Items []server.UserDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/users", nil, http.StatusOK, &usersList)
	require.Len(t, usersList.Items, 1)
	assert.Equal(t, int64(5_120_000), usersList.Items[0].TotalTrafficUsedBytes)

	// Verify alert event firing & delivered to mock Telegram server.
	var alertEvents struct {
		Items []server.AlertEventDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &alertEvents)
	require.NotEmpty(t, alertEvents.Items)
	assert.Equal(t, "firing", alertEvents.Items[0].State)
	assert.Equal(t, "High Load", alertEvents.Items[0].RuleName)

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
		assert.NotEqual(t, deniedChatID, msg.ChatID, "unauthorized Telegram chat received reply: %q", msg.Text)
	}

	// =========================================================================
	// 7. External Gateway + Chain lifecycle: dry-run probe -> create -> probe -> attach -> revert
	// =========================================================================
	var dryProbeRes struct {
		OK       bool   `json:"ok"`
		RTTMs    int64  `json:"rtt_ms"`
		EgressIP string `json:"egress_ip"`
		Error    string `json:"error"`
	}
	api.mustJSON(http.MethodPost, "/api/v1/gateways/probe", map[string]any{
		"raw_config": "socks5://203.0.113.50:1080#edge-socks-preview",
		"node_id":    exitNode.ID,
		"probe_url":  "http://198.51.100.99/ip",
	}, http.StatusOK, &dryProbeRes)
	require.True(t, dryProbeRes.OK)
	assert.Equal(t, "203.0.113.50", dryProbeRes.EgressIP)

	var gwListAfterDryRun struct {
		Items []server.GatewayDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/gateways", nil, http.StatusOK, &gwListAfterDryRun)
	assert.Empty(t, gwListAfterDryRun.Items, "dry-run probe must not create any gateway row")

	var createdGW server.GatewayDTO
	api.mustJSON(http.MethodPost, "/api/v1/gateways", map[string]string{
		"name":       "edge-socks",
		"raw_config": "socks5://203.0.113.50:1080#edge-socks",
	}, http.StatusCreated, &createdGW)
	assert.Equal(t, "socks", createdGW.Protocol)

	var probeRes struct {
		OK       bool   `json:"ok"`
		RTTMs    int64  `json:"rtt_ms"`
		EgressIP string `json:"egress_ip"`
		Error    string `json:"error"`
	}
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/gateways/%d/probe", createdGW.ID), map[string]any{
		"node_id":   exitNode.ID,
		"probe_url": "http://198.51.100.99/ip",
	}, http.StatusOK, &probeRes)
	require.True(t, probeRes.OK)
	assert.Equal(t, "203.0.113.50", probeRes.EgressIP)

	exitAgent.launcher.mu.Lock()
	probedCount := exitAgent.launcher.probeCount
	lastProbeRaw := string(exitAgent.launcher.lastProbeConf)
	exitAgent.launcher.mu.Unlock()
	assert.Positive(t, probedCount)
	assert.Contains(t, lastProbeRaw, "203.0.113.50")

	// Attach gateway to transitChain -> validates & saves in DB, marks nodes pending until explicit Apply.
	var updatedChain server.ChainDTO
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/chains/%d", transitChain.ID), map[string]any{
		"label":       "US Socks",
		"egress_mode": "gateway",
		"gateway_id":  createdGW.ID,
	}, http.StatusOK, &updatedChain)
	assert.Equal(t, "gateway", updatedChain.EgressMode)
	require.NotNil(t, updatedChain.GatewayID)
	assert.Equal(t, createdGW.ID, *updatedChain.GatewayID)
	assert.Equal(t, "US Socks", updatedChain.Label)

	var pendingBeforeGW clustersync.ClusterPendingChanges
	api.mustJSON(http.MethodGet, "/api/v1/cluster/pending", nil, http.StatusOK, &pendingBeforeGW)
	assert.True(t, pendingBeforeGW.HasPending)
	assert.NotContains(t, string(exitAgent.runner.LastConfig()), `"203.0.113.50"`, "PATCH chain must not push/restart agent before explicit apply")

	var applyGWRes clustersync.ClusterApplyResult
	api.mustJSON(http.MethodPost, "/api/v1/cluster/apply", map[string]any{}, http.StatusOK, &applyGWRes)
	assert.False(t, applyGWRes.Pending.HasPending)

	egressTag := fmt.Sprintf("egress-c%d", transitChain.ID)
	assert.Contains(t, string(exitAgent.runner.LastConfig()), `"`+egressTag+`"`)
	assert.Contains(t, string(exitAgent.runner.LastConfig()), `"203.0.113.50"`)

	// Switch transitChain back to direct egress -> pending until explicit apply removes gateway IP from exit-1 Xray config.
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/chains/%d", transitChain.ID), map[string]any{
		"egress_mode": "direct",
		"gateway_id":  nil,
	}, http.StatusOK, &updatedChain)
	assert.Equal(t, "direct", updatedChain.EgressMode)
	assert.Nil(t, updatedChain.GatewayID)

	var applyDirectRes clustersync.ClusterApplyResult
	api.mustJSON(http.MethodPost, "/api/v1/cluster/apply", map[string]any{}, http.StatusOK, &applyDirectRes)
	assert.False(t, applyDirectRes.Pending.HasPending)
	assert.NotContains(t, string(exitAgent.runner.LastConfig()), `"203.0.113.50"`)

	// =========================================================================
	// 8. IP checks + IP rotation wizard (plan -> gate -> cutover -> verify; second -> rollback)
	// =========================================================================
	var checksResp struct {
		Items []server.IPCheckDTO `json:"items"`
	}
	api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{}, http.StatusOK, &checksResp)
	require.GreaterOrEqual(t, len(checksResp.Items), 4, "expected >=4 IP checks across dual-stack exit+relay")
	for _, c := range checksResp.Items {
		assert.True(t, c.OK, "expected passing TLS IP check, got %+v", c)
	}

	// Rotation 1: plan -> gate -> cutover -> verify.
	var rot1 server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":  exitNode.ID,
		"new_ipv4": "203.0.113.10",
	}, http.StatusCreated, &rot1)
	assert.Equal(t, "planned", rot1.State)
	assert.Equal(t, "198.51.100.10", rot1.OldIPv4)
	assert.Equal(t, "203.0.113.10", rot1.NewIPv4)

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	assert.Equal(t, "gated", rot1.State)

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	assert.Equal(t, "verifying", rot1.State)

	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/verify", rot1.ID), map[string]any{}, http.StatusOK, &rot1)
	assert.Equal(t, "completed", rot1.State)
	assert.Contains(t, string(relayAgent.runner.LastConfig()), `"203.0.113.10"`)

	// Rotation 2: plan -> gate -> cutover -> rollback restores 203.0.113.10!
	var rot2 server.IPRotationDTO
	api.mustJSON(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":  exitNode.ID,
		"new_ipv4": "192.0.2.99",
	}, http.StatusCreated, &rot2)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	assert.Equal(t, "verifying", rot2.State)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/rollback", rot2.ID), map[string]any{}, http.StatusOK, &rot2)
	assert.Equal(t, "rolled_back", rot2.State)

	exitAfterRB, err := app.Store().GetNodeByID(appCtx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.10", exitAfterRB.PublicIPv4)
	assert.Contains(t, string(relayAgent.runner.LastConfig()), `"203.0.113.10"`)

	// =========================================================================
	// 9. Embedded SPA check & JSON 404 guarantee on /api/v1/nonexistent
	// =========================================================================
	rootResp, rootBody := httpGet(t, api.http, "http://"+app.AdminAddr()+"/")
	if web.Embedded() {
		require.Equal(t, http.StatusOK, rootResp.StatusCode, "body=%q", string(rootBody))
		assert.Contains(t, strings.ToLower(string(rootBody)), "<html")
		assert.NotEmpty(t, rootResp.Header.Get("Content-Security-Policy"))
	} else {
		require.Equal(t, http.StatusServiceUnavailable, rootResp.StatusCode)
	}

	nfResp, nfBody := httpGet(t, api.http, "http://"+app.AdminAddr()+"/api/v1/nonexistent")
	require.Equal(t, http.StatusNotFound, nfResp.StatusCode)
	assert.True(t, strings.HasPrefix(nfResp.Header.Get("Content-Type"), "application/json"), "Content-Type=%q", nfResp.Header.Get("Content-Type"))
	var errEnv map[string]string
	require.NoError(t, json.Unmarshal(nfBody, &errEnv))
	assert.Equal(t, "not_found", errEnv["code"])

	// Verify clean shutdown with no hung goroutines.
	api.http.CloseIdleConnections()
	subClient.CloseIdleConnections()
	closeApp()
	exitAgent.cancel()
	relayAgent.cancel()
	<-exitAgent.done
	<-relayAgent.done
	require.NoError(t, exitAgent.serveErr, "exit agent serve error")
	require.NoError(t, relayAgent.serveErr, "relay agent serve error")

	// Allow HTTP transport idle-conn goroutines a brief moment to settle.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baselineGoroutines+12 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	assert.LessOrEqual(t, runtime.NumGoroutine(), baselineGoroutines+12, "potential goroutine leak after shutdown (baseline=%d)", baselineGoroutines)
}

func TestWaygatedTOTPSessionRotationAndSecureCookiesE2E(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":       dataDir,
		"secure_cookies": "always",
	})

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err, "config.LoadWithEnv")
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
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
	require.NoError(t, err, "NewApp")
	_, adminPwd := seedCachedTestAdmin(t, app.Store(), clockFn())

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err, "App.Start")
	}
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx), "App.Close")
	})

	// Raw HTTP client (without cookiejar) so we can inspect Secure cookies over loopback HTTP
	// and explicitly test stale vs rotated session cookies.
	rawClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(rawClient.CloseIdleConnections)
	adminBase := "http://" + app.AdminAddr()

	doRaw := func(method, path string, body any, sessCookie, csrf string) (testHTTPResp, []byte) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			require.NoError(t, mErr, "marshal %s %s", method, path)
			reader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequest(method, adminBase+path, reader)
		require.NoError(t, rErr, "NewRequest %s %s", method, path)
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
		require.NoError(t, dErr, "HTTP %s %s", method, path)
		return snapshotHTTPResp(t, resp, method+" "+path)
	}

	assertSessionAndCSRFCookiesSecure := func(resp testHTTPResp, step string) (sessVal, csrfVal string) {
		t.Helper()
		var gotSess, gotCSRF *http.Cookie
		for _, ck := range resp.Cookies {
			switch ck.Name {
			case auth.SessionCookieName:
				gotSess = ck
			case auth.CSRFCookieName:
				gotCSRF = ck
			}
		}
		require.NotNil(t, gotSess, "%s: missing %s cookie", step, auth.SessionCookieName)
		require.NotNil(t, gotCSRF, "%s: missing %s cookie", step, auth.CSRFCookieName)
		assert.True(t, gotSess.Secure, "%s: session cookie must be Secure", step)
		assert.True(t, gotSess.HttpOnly, "%s: session cookie must be HttpOnly", step)
		assert.Equal(t, http.SameSiteStrictMode, gotSess.SameSite, "%s: session cookie SameSite", step)
		assert.True(t, gotCSRF.Secure, "%s: CSRF cookie must be Secure", step)
		assert.False(t, gotCSRF.HttpOnly, "%s: CSRF cookie must not be HttpOnly", step)
		assert.Equal(t, http.SameSiteStrictMode, gotCSRF.SameSite, "%s: CSRF cookie SameSite", step)
		return gotSess.Value, gotCSRF.Value
	}

	// 1. Login with secure_cookies="always" -> emits Secure flag on both session & CSRF cookies.
	loginResp, loginRaw := doRaw(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "")
	require.Equal(t, http.StatusOK, loginResp.StatusCode, "body=%s", string(loginRaw))
	sess1, csrfCookie1 := assertSessionAndCSRFCookiesSecure(loginResp, "login")
	var loginRes server.LoginResponse
	require.NoError(t, json.Unmarshal(loginRaw, &loginRes))
	require.True(t, loginRes.Authenticated)
	assert.Equal(t, csrfCookie1, loginRes.CSRFToken)

	// 2. Step-up, then TOTP setup & enable -> rotates session cookie + returns fresh csrf_token + Secure cookies.
	stepUpResp, stepUpRaw := doRaw(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": adminPwd}, sess1, loginRes.CSRFToken)
	require.Equal(t, http.StatusOK, stepUpResp.StatusCode, "body=%s", string(stepUpRaw))
	setupResp, setupRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, sess1, loginRes.CSRFToken)
	require.Equal(t, http.StatusOK, setupResp.StatusCode, "body=%s", string(setupRaw))
	var setupRes server.TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRaw, &setupRes), "body=%s", string(setupRaw))
	require.NotEmpty(t, setupRes.Secret)

	enableCode, err := auth.GenerateTOTPCode(setupRes.Secret, clockFn())
	require.NoError(t, err, "GenerateTOTPCode(enable)")
	enableResp, enableRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{
		"code": enableCode,
	}, sess1, loginRes.CSRFToken)
	require.Equal(t, http.StatusOK, enableResp.StatusCode, "body=%s", string(enableRaw))
	sess2, csrfCookie2 := assertSessionAndCSRFCookiesSecure(enableResp, "totp/enable")
	var enableRes server.TOTPEnableResponse
	require.NoError(t, json.Unmarshal(enableRaw, &enableRes))
	require.True(t, enableRes.TOTPEnabled)
	assert.Equal(t, csrfCookie2, enableRes.CSRFToken)
	require.NotEmpty(t, sess2)
	require.NotEqual(t, sess1, sess2, "totp/enable must rotate session cookie")
	require.NotEmpty(t, enableRes.CSRFToken)
	require.NotEqual(t, loginRes.CSRFToken, enableRes.CSRFToken, "totp/enable must rotate csrf_token")

	// Old session cookie MUST be rejected with 401; new session + old CSRF MUST be rejected with 403.
	oldMeResp, _ := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess1, "")
	require.Equal(t, http.StatusUnauthorized, oldMeResp.StatusCode)
	oldCSRFResp, _ := doRaw(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, sess2, loginRes.CSRFToken)
	require.Equal(t, http.StatusForbidden, oldCSRFResp.StatusCode)

	// New session succeeds on /auth/me and refreshes Secure CSRF cookie.
	meResp, meRaw := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess2, "")
	require.Equal(t, http.StatusOK, meResp.StatusCode, "body=%s", string(meRaw))
	var meRes server.MeResponse
	require.NoError(t, json.Unmarshal(meRaw, &meRes))
	assert.True(t, meRes.Admin.TOTPEnabled)
	assert.Equal(t, enableRes.CSRFToken, meRes.CSRFToken)
	foundSecureCSRF := false
	for _, ck := range meResp.Cookies {
		if ck.Name == auth.CSRFCookieName && ck.Secure {
			foundSecureCSRF = true
		}
	}
	assert.True(t, foundSecureCSRF, "/auth/me must emit Secure CSRF cookie under secure_cookies=always")

	// 3. Advance clock to next TOTP step -> TOTP disable rotates session cookie + returns fresh csrf_token.
	advanceClock(35 * time.Second)
	disableCode, err := auth.GenerateTOTPCode(setupRes.Secret, clockFn())
	require.NoError(t, err, "GenerateTOTPCode(disable)")
	disableResp, disableRaw := doRaw(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": adminPwd,
		"code":     disableCode,
	}, sess2, enableRes.CSRFToken)
	require.Equal(t, http.StatusOK, disableResp.StatusCode, "body=%s", string(disableRaw))
	sess3, csrfCookie3 := assertSessionAndCSRFCookiesSecure(disableResp, "totp/disable")
	var disableRes server.TOTPDisableResponse
	require.NoError(t, json.Unmarshal(disableRaw, &disableRes))
	assert.False(t, disableRes.TOTPEnabled)
	assert.Equal(t, csrfCookie3, disableRes.CSRFToken)
	require.NotEmpty(t, sess3)
	require.NotEqual(t, sess2, sess3, "totp/disable must rotate session cookie")
	require.NotEqual(t, sess1, sess3)
	require.NotEmpty(t, disableRes.CSRFToken)
	require.NotEqual(t, enableRes.CSRFToken, disableRes.CSRFToken, "totp/disable must rotate csrf_token")

	// Session from before disable MUST be rejected with 401.
	staleDisableResp, _ := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess2, "")
	require.Equal(t, http.StatusUnauthorized, staleDisableResp.StatusCode)

	// New session + fresh CSRF token succeed on /auth/me and /auth/logout.
	meResp2, meRaw2 := doRaw(http.MethodGet, "/api/v1/auth/me", nil, sess3, "")
	require.Equal(t, http.StatusOK, meResp2.StatusCode, "body=%s", string(meRaw2))
	var meRes2 server.MeResponse
	require.NoError(t, json.Unmarshal(meRaw2, &meRes2))
	assert.False(t, meRes2.Admin.TOTPEnabled)

	logoutResp, logoutRaw := doRaw(http.MethodPost, "/api/v1/auth/logout", map[string]any{}, sess3, disableRes.CSRFToken)
	require.Equal(t, http.StatusOK, logoutResp.StatusCode, "body=%s", string(logoutRaw))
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
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv), "pki init stderr=%s", errBuf.String())
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 0, run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv), "pki issue-node %s stderr=%s", nodeName, errBuf.String())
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
	require.NoError(t, err, "config.LoadWithEnv")
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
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
	require.NoError(t, err, "NewApp")
	admin, _ := seedCachedTestAdmin(t, app.Store(), clockFn())

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err, "App.Start")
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
		assert.NoError(t, app.Close(shutCtx), "App.Close")
	}
	t.Cleanup(closeApp)

	api := seedFastAPISession(t, app, admin.ID, clockFn())

	// Register dual-stack exit-1 & relay-1 nodes and sync initial Xray configs.
	exitPriv, exitPub, exitSID := generateTestRealityKeyPair(t)
	relayPriv, relayPub, relaySID := generateTestRealityKeyPair(t)

	var exitNode server.NodeDTO
	api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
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

	var directChainB, transitChainB server.ChainDTO
	api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "direct-exit-b",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": exitNode.ID}},
	}, http.StatusCreated, &directChainB)
	api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "relay-to-exit-b",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": relayNode.ID},
			{"hop_order": 1, "node_id": exitNode.ID, "transit_family": "ipv4"},
		},
	}, http.StatusCreated, &transitChainB)

	require.NoError(t, app.Syncer().ReconcileCluster(appCtx), "ReconcileCluster")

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
	assert.Equal(t, "planned", cloudRot.State)
	require.NotNil(t, cloudRot.ProviderID)
	assert.Equal(t, hetznerProv.ID, *cloudRot.ProviderID)

	storedRot, err := app.Store().GetIPRotationByID(appCtx, cloudRot.ID)
	require.NoError(t, err, "GetIPRotationByID")
	var parsedPlan ipmgmt.RotationPlan
	require.NoError(t, json.Unmarshal([]byte(storedRot.PlanJSON), &parsedPlan), "unmarshal plan_json")
	assert.Equal(t, ipmgmt.ProviderKindHetzner, parsedPlan.ProviderKind)
	require.NotNil(t, parsedPlan.DNSProviderID)
	assert.Equal(t, cfProv.ID, *parsedPlan.DNSProviderID)
	assert.True(t, parsedPlan.AllocateIPv4)
	assert.False(t, parsedPlan.AllocateIPv6)
	require.Len(t, parsedPlan.DNSRecords, 1)
	assert.Equal(t, "exit.example.com", parsedPlan.DNSRecords[0].Name)
	assert.Equal(t, ipmgmt.FamilyIPv4, parsedPlan.DNSRecords[0].Family)

	var parsedRollback ipmgmt.RollbackPlan
	require.NoError(t, json.Unmarshal([]byte(storedRot.RollbackJSON), &parsedRollback), "unmarshal rollback_json")
	require.NotNil(t, parsedRollback.DNSProviderID)
	assert.Equal(t, cfProv.ID, *parsedRollback.DNSProviderID)

	// Execute gate -> cutover -> rollback through real mock Hetzner + Cloudflare providers!
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/gate", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	assert.Equal(t, "gated", cloudRot.State)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/cutover", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	assert.Equal(t, "verifying", cloudRot.State)
	assert.Equal(t, "203.0.113.88", cloudRot.NewIPv4)
	api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/ip/rotations/%d/rollback", cloudRot.ID), map[string]any{}, http.StatusOK, &cloudRot)
	assert.Equal(t, "rolled_back", cloudRot.State)

	cloudMu.Lock()
	gotCFIP := cfDNSIP
	gotCFUpdates := append([]string(nil), cfUpdates...)
	gotReleased := releasedIPIDs[9001]
	cloudMu.Unlock()
	assert.Equal(t, "198.51.100.10", gotCFIP)
	require.GreaterOrEqual(t, len(gotCFUpdates), 2)
	assert.Equal(t, "203.0.113.88", gotCFUpdates[0])
	assert.True(t, gotReleased)

	// =========================================================================
	// Part B: Scheduled daily quota reset & idle expiry on Collector.CollectOnce with 0 traffic deltas
	// =========================================================================
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	expireTS := baseDay.Add(14 * time.Hour).Format(time.RFC3339)
	var bob, carol server.UserDetailDTO
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "bob",
		"initial_subscription": map[string]any{
			"name":                   "default",
			"traffic_limit_bytes":    int64(10_000),
			"traffic_reset_strategy": "day",
			"chain_ids":              []int64{directChainB.ID, transitChainB.ID},
		},
	}, http.StatusCreated, &bob)
	require.Len(t, bob.Subscriptions, 1)
	bobSub := bob.Subscriptions[0]
	// Anchor bob's last_reset_at to our deterministic clock (baseDay 12:00 UTC).
	api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/subscriptions/%d", bobSub.ID), map[string]any{
		"reset_traffic": true,
	}, http.StatusOK, &bobSub)
	api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "carol",
		"initial_subscription": map[string]any{
			"name":      "default",
			"expire_at": expireTS,
			"chain_ids": []int64{directChainB.ID, transitChainB.ID},
		},
	}, http.StatusCreated, &carol)
	require.Len(t, carol.Subscriptions, 1)
	carolSub := carol.Subscriptions[0]

	// Both subscriptions automatically live-synced to agents without calling /nodes/{id}/sync.
	bobDirectEmail := xray.FormatChainUserEmail("bob/default", directChainB.ID)
	bobTransitEmail := xray.FormatChainUserEmail("bob/default", transitChainB.ID)
	carolDirectEmail := xray.FormatChainUserEmail("carol/default", directChainB.ID)
	carolTransitEmail := xray.FormatChainUserEmail("carol/default", transitChainB.ID)
	assertAgentGRPCAdded(t, exitAgent.grpc, bobDirectEmail, "client-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, bobTransitEmail, "client")
	assertAgentGRPCAdded(t, exitAgent.grpc, carolDirectEmail, "client-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, carolTransitEmail, "client")

	// Push bob over daily traffic limit -> CollectOnce transitions bob/default to "limited".
	setClock(baseDay.Add(12*time.Hour + 5*time.Minute))
	relayAgent.grpc.SetTraffic([]proto.UserTrafficDelta{
		{Email: bobTransitEmail, UplinkBytes: 4_000, DownlinkBytes: 8_000},
	})
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	_, err = app.Collector().CollectOnce(appCtx)
	require.NoError(t, err, "CollectOnce(limit bob)")
	bobStored, err := app.Store().GetSubscriptionByID(appCtx, bobSub.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusLimited, bobStored.Status)
	assert.Equal(t, int64(12_000), bobStored.TrafficUsedBytes)
	assertAgentGRPCRemoved(t, exitAgent.grpc, bobDirectEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, bobTransitEmail)

	// Zero traffic deltas from here onward!
	exitAgent.grpc.SetTraffic(nil)
	relayAgent.grpc.SetTraffic(nil)
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()

	// Advance clock past carol's expire_at (same UTC day) -> CollectOnce expires idle carol with 0 deltas.
	setClock(baseDay.Add(15 * time.Hour))
	_, err = app.Collector().CollectOnce(appCtx)
	require.NoError(t, err, "CollectOnce(idle expire carol)")
	carolStored, err := app.Store().GetSubscriptionByID(appCtx, carolSub.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusExpired, carolStored.Status)
	assertAgentGRPCRemoved(t, exitAgent.grpc, carolDirectEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, carolTransitEmail)

	subClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(subClient.CloseIdleConnections)
	subBase := "http://" + app.SubAddr()
	carolSubResp, _ := httpGet(t, subClient, fmt.Sprintf("%s/%s/%s?format=vless", subBase, subPrefix, carolSub.SubToken))
	require.Equal(t, http.StatusForbidden, carolSubResp.StatusCode)

	// Bob must remain limited on the same UTC day.
	bobSameDay, err := app.Store().GetSubscriptionByID(appCtx, bobSub.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusLimited, bobSameDay.Status)

	// Advance clock into the next UTC day -> CollectOnce resets bob's daily quota with 0 deltas
	// and automatically re-activates bob on both mTLS agents!
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	nextDay := baseDay.Add(25 * time.Hour)
	setClock(nextDay)
	_, err = app.Collector().CollectOnce(appCtx)
	require.NoError(t, err, "CollectOnce(daily reset bob)")
	bobReset, err := app.Store().GetSubscriptionByID(appCtx, bobSub.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusActive, bobReset.Status)
	assert.Zero(t, bobReset.TrafficUsedBytes)
	require.NotNil(t, bobReset.LastResetAt)
	assert.True(t, bobReset.LastResetAt.Equal(nextDay))
	assertAgentGRPCAdded(t, exitAgent.grpc, bobDirectEmail, "client-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, bobTransitEmail, "client")

	bobSubResp, bobSubBody := httpGet(t, subClient, fmt.Sprintf("%s/%s/%s?format=vless", subBase, subPrefix, bobSub.SubToken))
	require.Equal(t, http.StatusOK, bobSubResp.StatusCode)
	decodedBobSub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(bobSubBody)))
	require.NoError(t, err, "decode reactivated bob sub")
	assert.Contains(t, string(decodedBobSub), bobSub.VLESSUUID)

	// Deleting active user bob automatically triggers live RemoveUser without calling /nodes/{id}/sync.
	exitAgent.grpc.ResetCalls()
	relayAgent.grpc.ResetCalls()
	api.mustJSON(http.MethodDelete, fmt.Sprintf("/api/v1/users/%d", bob.ID), nil, http.StatusOK, nil)
	assertAgentGRPCRemoved(t, exitAgent.grpc, bobDirectEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, bobTransitEmail)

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
	assert.LessOrEqual(t, runtime.NumGoroutine(), baselineGoroutines+12, "potential goroutine leak after shutdown (baseline=%d)", baselineGoroutines)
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
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv), "pki init stderr=%s", errBuf.String())
	for _, nodeName := range []string{"exit-1", "relay-1"} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 0, run([]string{
			"pki", "issue-node",
			"--config", cfgPath,
			"--name", nodeName,
			"--ip", "127.0.0.1,10.250.0.1",
			"--dns", nodeName + ".example.com",
			"--out-dir", nodeCertDir,
		}, nil, &out, &errBuf, noEnv), "pki issue-node %s stderr=%s", nodeName, errBuf.String())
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
	require.NoError(t, err, "config.LoadWithEnv")
	require.True(t, cfg.TrustProxyClient)

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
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
	require.NoError(t, err, "NewApp")
	_, adminPwd := seedCachedTestAdmin(t, app.Store(), clockFn())

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err, "App.Start")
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
		assert.NoError(t, app.Close(shutCtx), "App.Close")
	}
	t.Cleanup(closeApp)

	// =========================================================================
	// 1. TrustProxyClient=true behind loopback (HTTPS Origin + X-Forwarded-Proto + X-Real-IP)
	//    + POST /api/v1/auth/totp/setup returns non-empty inline <svg in qr_svg
	// =========================================================================
	rawClient := &http.Client{Timeout: 10 * time.Second}
	t.Cleanup(rawClient.CloseIdleConnections)
	adminBase := "http://" + app.AdminAddr()

	doProxy := func(method, path string, body any, sessCookie, csrf, origin, xfp, xRealIP string) (testHTTPResp, []byte) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			require.NoError(t, mErr, "marshal %s %s", method, path)
			reader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequest(method, adminBase+path, reader)
		require.NoError(t, rErr, "NewRequest %s %s", method, path)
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
		require.NoError(t, dErr, "HTTP %s %s", method, path)
		return snapshotHTTPResp(t, resp, method+" "+path)
	}

	// Cross-scheme Origin (http:// while X-Forwarded-Proto is https) MUST be blocked with 403!
	badOriginResp, _ := doProxy(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "", "http://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusForbidden, badOriginResp.StatusCode)

	// Valid HTTPS Origin + X-Forwarded-Proto: https + X-Real-IP behind loopback succeeds and marks cookies Secure!
	loginResp, loginRaw := doProxy(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": adminPwd,
	}, "", "", "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusOK, loginResp.StatusCode, "body=%s", string(loginRaw))
	var sessCookieVal, csrfCookieVal string
	for _, ck := range loginResp.Cookies {
		switch ck.Name {
		case auth.SessionCookieName:
			sessCookieVal = ck.Value
			assert.True(t, ck.Secure)
			assert.True(t, ck.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
		case auth.CSRFCookieName:
			csrfCookieVal = ck.Value
			assert.True(t, ck.Secure)
			assert.False(t, ck.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
		}
	}
	var loginRes server.LoginResponse
	require.NoError(t, json.Unmarshal(loginRaw, &loginRes))
	require.True(t, loginRes.Authenticated)
	require.NotEmpty(t, sessCookieVal)
	assert.Equal(t, csrfCookieVal, loginRes.CSRFToken)

	// Authenticated POST /api/v1/auth/step-up + totp/setup behind HTTPS proxy succeeds & returns inline <svg in qr_svg!
	suResp, suRaw := doProxy(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": adminPwd},
		sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusOK, suResp.StatusCode, "body=%s", string(suRaw))
	totpResp, totpRaw := doProxy(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{},
		sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusOK, totpResp.StatusCode, "body=%s", string(totpRaw))
	var totpSetup server.TOTPSetupResponse
	require.NoError(t, json.Unmarshal(totpRaw, &totpSetup), "body=%s", string(totpRaw))
	require.NotEmpty(t, totpSetup.Secret)
	assert.True(t, strings.HasPrefix(totpSetup.OTPAuthURI, "otpauth://totp/"))
	assert.Contains(t, totpSetup.QRSVG, "<svg")
	assert.Contains(t, totpSetup.QRSVG, "</svg>")

	// Helper for subsequent authenticated API calls over loopback.
	mustProxyJSON := func(method, path string, body any, wantStatus int, dst any) []byte {
		t.Helper()
		resp, raw := doProxy(method, path, body, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
		require.Equal(t, wantStatus, resp.StatusCode, "%s %s body=%s", method, path, string(raw))
		if dst != nil {
			require.NoError(t, json.Unmarshal(raw, dst), "decode %s %s: body=%s", method, path, string(raw))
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
		"agent_addr":          exitAgent.addr,
		"public_ipv4":         "198.51.100.11",
		"reality_mode":        "external",
		"reality_sni":         "rebind.example.com",
		"reality_dest":        "rebind.example.com:443",
		"reality_private_key": exitPriv,
		"reality_public_key":  exitPub,
		"reality_short_id":    exitSID,
	}, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusBadRequest, rebindNodeResp.StatusCode)

	var exitNode server.NodeDTO
	mustProxyJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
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

	// DNS-rebinding gateway hostname resolving to 127.0.0.1 MUST be blocked end-to-end (both create and dry-run probe)!
	rebindGWResp, rebindGWRaw := doProxy(http.MethodPost, "/api/v1/gateways", map[string]string{
		"name":       "rebind-socks",
		"raw_config": "socks5://rebind.example.com:1080#rebind-socks",
	}, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusBadRequest, rebindGWResp.StatusCode, "body=%s", string(rebindGWRaw))

	rebindProbeResp, rebindProbeRaw := doProxy(http.MethodPost, "/api/v1/gateways/probe", map[string]any{
		"raw_config": "socks5://rebind.example.com:1080#rebind-socks",
		"node_id":    exitNode.ID,
	}, sessCookieVal, loginRes.CSRFToken, "https://admin.example.com", "https", "198.51.100.77")
	require.Equal(t, http.StatusBadRequest, rebindProbeResp.StatusCode, "body=%s", string(rebindProbeRaw))

	// Gateway resolving to public RFC 5737 IP via WithResolveIPs succeeds!
	var publicGW server.GatewayDTO
	mustProxyJSON(http.MethodPost, "/api/v1/gateways", map[string]string{
		"name":       "public-socks",
		"raw_config": "socks5://public-up.example.com:1080#public-socks",
	}, http.StatusCreated, &publicGW)

	// =========================================================================
	// 3. POST /api/v1/chains with 40-char Cyrillic label (80 UTF-8 bytes) succeeds atomically!
	// =========================================================================
	var probeRes struct {
		OK       bool   `json:"ok"`
		EgressIP string `json:"egress_ip"`
	}
	mustProxyJSON(http.MethodPost, fmt.Sprintf("/api/v1/gateways/%d/probe", publicGW.ID), map[string]any{
		"node_id":   exitNode.ID,
		"probe_url": "http://198.51.100.99/ip",
	}, http.StatusOK, &probeRes)
	require.True(t, probeRes.OK)

	const cyrillicLabel = "КаналЕвропаРезервныйУзелТрафикаНомерОдин"
	require.Equal(t, 40, utf8.RuneCountInString(cyrillicLabel))
	require.Len(t, cyrillicLabel, 80)

	var directChainW, transitChainW server.ChainDTO
	mustProxyJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "direct-waveb",
		"label":       "Direct",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": exitNode.ID}},
	}, http.StatusCreated, &directChainW)
	mustProxyJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "cyrillic-gateway-route",
		"label":       cyrillicLabel,
		"entry_port":  0,
		"egress_mode": "gateway",
		"gateway_id":  publicGW.ID,
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": relayNode.ID},
			{"hop_order": 1, "node_id": exitNode.ID, "transit_family": "ipv4"},
		},
	}, http.StatusCreated, &transitChainW)
	assert.Equal(t, "gateway", transitChainW.EgressMode)
	assert.Equal(t, cyrillicLabel, transitChainW.Label)

	var chainsList struct {
		Items []server.ChainDTO `json:"items"`
	}
	mustProxyJSON(http.MethodGet, "/api/v1/chains", nil, http.StatusOK, &chainsList)
	foundCyrillic := false
	for _, ch := range chainsList.Items {
		if ch.ID == transitChainW.ID && ch.Label == cyrillicLabel && ch.EgressMode == "gateway" {
			foundCyrillic = true
		}
	}
	assert.True(t, foundCyrillic, "40-char Cyrillic chain label not persisted in GET /api/v1/chains: %+v", chainsList.Items)

	// =========================================================================
	// 4. POST /api/v1/nodes/{id}/restart preserves active live users & NEVER resurrects
	//    disabled/deleted users + App.ReconcileDriftOnce recovers after simulated restart
	// =========================================================================
	var stayActive, willDisable, willDelete server.UserDetailDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "stay-active",
		"initial_subscription": map[string]any{
			"name":      "default",
			"chain_ids": []int64{directChainW.ID, transitChainW.ID},
		},
	}, http.StatusCreated, &stayActive)
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "will-disable",
		"initial_subscription": map[string]any{
			"name":      "default",
			"chain_ids": []int64{directChainW.ID, transitChainW.ID},
		},
	}, http.StatusCreated, &willDisable)
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "will-delete",
		"initial_subscription": map[string]any{
			"name":      "default",
			"chain_ids": []int64{directChainW.ID, transitChainW.ID},
		},
	}, http.StatusCreated, &willDelete)

	// Write all 3 users to disk config.json on both agents via ReconcileCluster.
	require.NoError(t, app.Syncer().ReconcileCluster(appCtx), "ReconcileCluster(seed users)")

	// Perform live-only mutations (disk config.json still has will-disable & will-delete and lacks live-only!).
	var liveOnly server.UserDetailDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "live-only",
		"initial_subscription": map[string]any{
			"name":      "default",
			"chain_ids": []int64{directChainW.ID, transitChainW.ID},
		},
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
	assert.True(t, exitRestart.OK)
	assert.True(t, relayRestart.OK)

	// Both agents must immediately re-add live-only and remove disabled/deleted users from disk baseline!
	liveDirectEmail := xray.FormatChainUserEmail("live-only/default", directChainW.ID)
	liveTransitEmail := xray.FormatChainUserEmail("live-only/default", transitChainW.ID)
	disDirectEmail := xray.FormatChainUserEmail("will-disable/default", directChainW.ID)
	disTransitEmail := xray.FormatChainUserEmail("will-disable/default", transitChainW.ID)
	delDirectEmail := xray.FormatChainUserEmail("will-delete/default", directChainW.ID)
	delTransitEmail := xray.FormatChainUserEmail("will-delete/default", transitChainW.ID)
	stayDirectEmail := xray.FormatChainUserEmail("stay-active/default", directChainW.ID)
	stayTransitEmail := xray.FormatChainUserEmail("stay-active/default", transitChainW.ID)

	assertAgentGRPCAdded(t, exitAgent.grpc, liveDirectEmail, "client-v4")
	assertAgentGRPCAdded(t, relayAgent.grpc, liveTransitEmail, "client")
	assertAgentGRPCRemoved(t, exitAgent.grpc, disDirectEmail)
	assertAgentGRPCRemoved(t, exitAgent.grpc, delDirectEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, disTransitEmail)
	assertAgentGRPCRemoved(t, relayAgent.grpc, delTransitEmail)
	for _, g := range []*e2eGRPCClient{exitAgent.grpc, relayAgent.grpc} {
		assert.Zero(t, g.CountCalls("add", disDirectEmail, ""), "revoked user must not be resurrected")
		assert.Zero(t, g.CountCalls("add", disTransitEmail, ""), "revoked user must not be resurrected")
		assert.Zero(t, g.CountCalls("add", delDirectEmail, ""), "deleted user must not be resurrected")
		assert.Zero(t, g.CountCalls("add", delTransitEmail, ""), "deleted user must not be resurrected")
		assert.Zero(t, g.CountCalls("remove", stayDirectEmail, ""), "active user must not be removed")
		assert.Zero(t, g.CountCalls("remove", stayTransitEmail, ""), "active user must not be removed")
		assert.Zero(t, g.CountCalls("remove", liveDirectEmail, ""), "live-only active user must not be removed")
		assert.Zero(t, g.CountCalls("remove", liveTransitEmail, ""), "live-only active user must not be removed")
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
	require.NoError(t, app.ReconcileDriftOnce(appCtx), "App.ReconcileDriftOnce")

	relayRunning, _ := relayAgent.runner.IsRunning(appCtx)
	assert.True(t, relayRunning, "ReconcileDriftOnce must recover stopped Xray on relayAgent")
	for _, tc := range []struct {
		name    string
		raw     string
		chainID int64
	}{
		{"exit-restarted", string(exitAgent2.runner.LastConfig()), directChainW.ID},
		{"relay-crashed", string(relayAgent.runner.LastConfig()), transitChainW.ID},
	} {
		assert.Contains(t, tc.raw, `"`+xray.FormatChainUserEmail("stay-active/default", tc.chainID)+`"`, "%s missing stay-active", tc.name)
		assert.Contains(t, tc.raw, `"`+xray.FormatChainUserEmail("live-only/default", tc.chainID)+`"`, "%s missing live-only", tc.name)
		assert.NotContains(t, tc.raw, `will-disable/default`, "%s resurrected will-disable", tc.name)
		assert.NotContains(t, tc.raw, `will-delete/default`, "%s resurrected will-delete", tc.name)
	}

	// =========================================================================
	// 4b. User create + disable + App.ReconcileDriftOnce persists updated config.json
	//     on disk across BOTH agents with ZERO Xray restarts!
	// =========================================================================
	exitRestartsBeforeUserCRUD := exitAgent2.runner.RestartCount()
	relayRestartsBeforeUserCRUD := relayAgent.runner.RestartCount()

	var zeroRestartUser server.UserDetailDTO
	mustProxyJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "zero-restart-user",
		"initial_subscription": map[string]any{
			"name":      "default",
			"chain_ids": []int64{directChainW.ID, transitChainW.ID},
		},
	}, http.StatusCreated, &zeroRestartUser)
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/users/%d", liveOnly.ID), map[string]any{
		"status": "disabled",
	}, http.StatusOK, &liveOnly)

	require.NoError(t, app.ReconcileDriftOnce(appCtx), "App.ReconcileDriftOnce (user-only drift)")
	assert.Equal(t, exitRestartsBeforeUserCRUD, exitAgent2.runner.RestartCount(), "user-only ReconcileDriftOnce must trigger 0 exit restarts")
	assert.Equal(t, relayRestartsBeforeUserCRUD, relayAgent.runner.RestartCount(), "user-only ReconcileDriftOnce must trigger 0 relay restarts")
	for _, tc := range []struct {
		name    string
		raw     string
		chainID int64
	}{
		{"exit2-norestart", string(exitAgent2.runner.LastConfig()), directChainW.ID},
		{"relay-norestart", string(relayAgent.runner.LastConfig()), transitChainW.ID},
	} {
		assert.Contains(t, tc.raw, `"`+xray.FormatChainUserEmail("zero-restart-user/default", tc.chainID)+`"`, "%s missing zero-restart-user", tc.name)
		assert.Contains(t, tc.raw, `"`+xray.FormatChainUserEmail("stay-active/default", tc.chainID)+`"`, "%s missing stay-active", tc.name)
		assert.NotContains(t, tc.raw, `live-only/default`, "%s still contains disabled user", tc.name)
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
	require.Positive(t, app.IPMonitor().ConsecutiveFailures(relayNode.ID, relayNode.PublicIPv4))
	oldRelayV4 := relayNode.PublicIPv4
	mustProxyJSON(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", relayNode.ID), map[string]any{
		"public_ipv4": "198.51.100.25",
	}, http.StatusOK, &relayNode)
	assert.Zero(t, app.IPMonitor().ConsecutiveFailures(relayNode.ID, oldRelayV4), "manual PATCH public_ipv4 must reset retired monitor target")

	// =========================================================================
	// 5. Subscription listener rate-limit (429) with TrustProxyClient=true
	// =========================================================================
	subClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(subClient.CloseIdleConnections)
	subURL := fmt.Sprintf("http://%s/%s/%s?format=vless", app.SubAddr(), subPrefix, stayActive.Subscriptions[0].SubToken)

	doSubWithIP := func(targetURL, clientIP string) (testHTTPResp, []byte) {
		t.Helper()
		req, rErr := http.NewRequest(http.MethodGet, targetURL, nil)
		require.NoError(t, rErr, "NewRequest sub")
		if clientIP != "" {
			req.Header.Set("X-Real-IP", clientIP)
		}
		resp, dErr := subClient.Do(req)
		require.NoError(t, dErr, "GET %s", targetURL)
		return snapshotHTTPResp(t, resp, "GET "+targetURL)
	}

	for i := range sub.DefaultRateLimitBurst {
		resp, _ := doSubWithIP(subURL, "198.51.100.77")
		require.Equal(t, http.StatusOK, resp.StatusCode, "sub request %d/%d", i+1, sub.DefaultRateLimitBurst)
	}
	rlResp, _ := doSubWithIP(subURL, "198.51.100.77")
	require.Equal(t, http.StatusTooManyRequests, rlResp.StatusCode)
	assert.NotEmpty(t, strings.TrimSpace(rlResp.Header.Get("Retry-After")))

	// Different X-Real-IP behind loopback proxy gets its own bucket (proving TrustProxyClient wired to sub handler).
	otherIPResp, _ := doSubWithIP(subURL, "198.51.100.78")
	require.Equal(t, http.StatusOK, otherIPResp.StatusCode)

	// /healthz remains exempt even for a rate-limited client IP.
	hzResp, _ := doSubWithIP("http://"+app.SubAddr()+"/healthz", "198.51.100.77")
	require.Equal(t, http.StatusOK, hzResp.StatusCode)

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
	assert.LessOrEqual(t, runtime.NumGoroutine(), baselineGoroutines+12, "potential goroutine leak after shutdown (baseline=%d)", baselineGoroutines)
}

func httpGet(t *testing.T, client *http.Client, targetURL string) (testHTTPResp, []byte) {
	t.Helper()
	resp, err := client.Get(targetURL)
	require.NoError(t, err, "GET %s", targetURL)
	return snapshotHTTPResp(t, resp, "GET "+targetURL)
}

func assertHasInbound(t *testing.T, cfg xray.Config, tag string) {
	t.Helper()
	for _, inb := range cfg.Inbounds {
		if inb.Tag == tag {
			return
		}
	}
	require.FailNowf(t, "missing inbound", "expected Xray inbound %q not found in %+v", tag, cfg.Inbounds)
}

func assertAgentGRPCAdded(t *testing.T, g *e2eGRPCClient, email, tag string) {
	t.Helper()
	for _, c := range g.Calls() {
		if c.op == "add" && c.email == email && c.tag == tag {
			return
		}
	}
	require.FailNowf(t, "missing gRPC AddUser", "expected gRPC AddUser(tag=%s, email=%s), got calls=%+v", tag, email, g.Calls())
}

func assertAgentGRPCRemoved(t *testing.T, g *e2eGRPCClient, email string) {
	t.Helper()
	for _, c := range g.Calls() {
		if c.op == "remove" && c.email == email {
			return
		}
	}
	require.FailNowf(t, "missing gRPC RemoveUser", "expected gRPC RemoveUser(email=%s), got calls=%+v", email, g.Calls())
}

func assertNoProtectedInboundTouched(t *testing.T, g *e2eGRPCClient) {
	t.Helper()
	for _, c := range g.Calls() {
		lowerTag := strings.ToLower(c.tag)
		if lowerTag == "api" || strings.HasPrefix(lowerTag, "transit") || strings.HasPrefix(strings.ToLower(c.email), "egress-") {
			require.FailNowf(t, "protected inbound modified", "protected transit/api inbound was illegally modified by live sync: %+v", c)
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
	require.NoError(t, err, "generate transit TLS key")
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
	require.NoError(t, err, "create transit TLS cert")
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
	require.NoError(c.t, err, "listen transit TLS")
	tlsLn := tls.NewListener(rawLn, c.tlsCfg.Clone())
	done := make(chan struct{})
	c.ln = tlsLn
	c.addr = rawLn.Addr().String()
	c.done = done
	go func() {
		defer close(done)
		for {
			conn, aErr := tlsLn.Accept()
			if aErr != nil {
				return
			}
			go func(cc net.Conn) {
				defer func() { _ = cc.Close() }()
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
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv), "pki init stderr=%s", errBuf.String())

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
		require.NoError(t, os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600), "write telegram token")
		mockTG = newMockTelegramServer(t, tgToken)
		cfgMap["telegram"] = map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedTID},
		}
	}

	cfgPath := writeTestConfigFile(t, baseDir, cfgMap)
	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err, "config.LoadWithEnv")
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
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
	require.NoError(t, err, "NewApp")
	now := time.Now().UTC()
	admin, adminPwd := seedCachedTestAdmin(t, app.Store(), now)

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		_ = app.Close(context.Background())
		require.NoError(t, err, "App.Start")
	}
	t.Cleanup(func() {
		appCancel()
		assert.NoError(t, app.Close(context.Background()), "App.Close")
	})

	api := seedFastAPISession(t, app, admin.ID, now)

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
			require.Equal(t, 0, run([]string{
				"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
				"--name", nodeName, "--ip", "127.0.0.1",
			}, nil, &out, &errBuf, noEnv), "issue-node %s stderr=%s", nodeName, errBuf.String())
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
		env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "transit-alert-chain",
			"entry_port":  0,
			"egress_mode": "direct",
			"enabled":     true,
			"hops": []map[string]any{
				{"hop_order": 0, "node_id": relayNode.ID},
				{"hop_order": 1, "node_id": exitNode.ID, "transit_family": "ipv4"},
			},
		}, http.StatusCreated, nil)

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
		_, err := env.app.Collector().CollectOnce(env.appCtx)
		require.NoError(t, err, "CollectOnce(healthy)")
		assert.GreaterOrEqual(t, probeAttempts.Load(), int32(1), "expected active transit probe during CollectOnce")
		var firingList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		assert.Empty(t, firingList.Items, "expected 0 firing alerts while transit listener is up")

		// 2. Stop transit listener -> next tick fires transit_down AND sends Telegram alert!
		transitTLS.Stop()
		_, err = env.app.Collector().CollectOnce(env.appCtx)
		require.NoError(t, err, "CollectOnce(transit down)")
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		require.Len(t, firingList.Items, 1)
		require.NotNil(t, firingList.Items[0].RuleID)
		assert.Equal(t, transitRule.ID, *firingList.Items[0].RuleID)
		assert.Equal(t, "relay-1", firingList.Items[0].NodeName)
		env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
			return m.ChatID == env.allowedTID && strings.Contains(m.Text, "Relay Transit Down") && strings.Contains(m.Text, "relay-1")
		})

		// 3. Restart transit listener -> next tick resolves transit_down AND sends Telegram recovery!
		transitTLS.Start()
		_, err = env.app.Collector().CollectOnce(env.appCtx)
		require.NoError(t, err, "CollectOnce(transit recovered)")
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		assert.Empty(t, firingList.Items, "expected 0 firing alerts after transit recovery")
		var resolvedList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=resolved", nil, http.StatusOK, &resolvedList)
		require.NotEmpty(t, resolvedList.Items)
		require.NotNil(t, resolvedList.Items[0].RuleID)
		assert.Equal(t, transitRule.ID, *resolvedList.Items[0].RuleID)
		env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
			return m.ChatID == env.allowedTID && strings.Contains(strings.ToLower(m.Text), "resolved") && strings.Contains(m.Text, "Relay Transit Down")
		})
	})

	t.Run("cert_expiry_days_alert_and_hot_reload", func(t *testing.T) {
		env := startWaveCTestEnv(t, true)

		// Issue short-lived (~5 days) node cert using waygated pki rotate-node --days 5.
		var out, errBuf bytes.Buffer
		require.Equal(t, 0, run([]string{
			"pki", "rotate-node",
			"--pki-dir", env.pkiDir,
			"--out-dir", env.nodeDir,
			"--name", "exit-cert",
			"--ip", "127.0.0.1",
			"--days", "5",
		}, nil, &out, &errBuf, noEnv), "rotate-node 5d stderr=%s", errBuf.String())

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

		// Disable pre-seeded mTLS cert < 14d default rule so this test isolates its custom < 30d rule.
		var existingRules struct {
			Items []server.AlertRuleDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/rules", nil, http.StatusOK, &existingRules)
		for _, r := range existingRules.Items {
			if r.Metric == metrics.MetricCertExpiryDays {
				env.api.mustJSON(
					http.MethodPatch,
					"/api/v1/alerts/rules/"+strconv.FormatInt(r.ID, 10),
					map[string]any{"enabled": false},
					http.StatusOK,
					nil,
				)
			}
		}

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
		_, err := env.app.Collector().CollectOnce(env.appCtx)
		require.NoError(t, err, "CollectOnce(short-lived cert)")
		var firingList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		require.Len(t, firingList.Items, 1)
		require.NotNil(t, firingList.Items[0].RuleID)
		assert.Equal(t, certRule.ID, *firingList.Items[0].RuleID)
		assert.Positive(t, firingList.Items[0].Value)
		assert.Less(t, firingList.Items[0].Value, 6.0)

		// 2. Rotate node cert to 365 days (preserving existing 127.0.0.1 SAN) and hot-reload agent.
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 0, run([]string{
			"pki", "rotate-node",
			"--pki-dir", env.pkiDir,
			"--out-dir", env.nodeDir,
			"--name", "exit-cert",
			"--days", "365",
		}, nil, &out, &errBuf, noEnv), "rotate-node 365d stderr=%s", errBuf.String())
		require.NoError(t, exitAgent.reloader.Reload(), "agent reloader.Reload")

		// 3. Next collector tick observes ~365 days remaining and resolves the alert!
		_, err = env.app.Collector().CollectOnce(env.appCtx)
		require.NoError(t, err, "CollectOnce(rotated cert)")
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=firing", nil, http.StatusOK, &firingList)
		assert.Empty(t, firingList.Items, "expected 0 firing alerts after cert rotation")
		var resolvedList struct {
			Items []server.AlertEventDTO `json:"items"`
		}
		env.api.mustJSON(http.MethodGet, "/api/v1/alerts/events?state=resolved", nil, http.StatusOK, &resolvedList)
		require.NotEmpty(t, resolvedList.Items)
		require.NotNil(t, resolvedList.Items[0].RuleID)
		assert.Equal(t, certRule.ID, *resolvedList.Items[0].RuleID)
	})
}

func TestWaveCAdminKeygenSessionsOpsE2E(t *testing.T) {
	env := startWaveCTestEnv(t, true)

	// =========================================================================
	// #39: POST /api/v1/nodes/reality-keygen + secret-free audit log
	// =========================================================================
	kgResp, kgRaw := env.api.do(http.MethodPost, "/api/v1/nodes/reality-keygen", map[string]any{}, true)
	require.Equal(t, http.StatusOK, kgResp.StatusCode, "body=%s", string(kgRaw))
	assert.Contains(t, strings.ToLower(kgResp.Header.Get("Cache-Control")), "no-store")
	var kp server.RealityKeypairDTO
	require.NoError(t, json.Unmarshal(kgRaw, &kp), "decode reality-keygen response")
	assert.Len(t, kp.PrivateKey, 43)
	assert.Len(t, kp.PublicKey, 43)
	assert.Len(t, kp.ShortID, 16)
	derivedPub, err := xray.DeriveRealityPublicKey(kp.PrivateKey)
	require.NoError(t, err, "DeriveRealityPublicKey")
	assert.Equal(t, kp.PublicKey, derivedPub)

	auditRaw := env.api.mustJSON(http.MethodGet, "/api/v1/audit?action=node.reality_keygen", nil, http.StatusOK, nil)
	assert.Contains(t, string(auditRaw), kp.PublicKey)
	assert.Contains(t, string(auditRaw), kp.ShortID)
	assert.NotContains(t, string(auditRaw), kp.PrivateKey, "audit log leaked private key")
	assert.NotContains(t, string(auditRaw), "private_key", "audit log leaked private_key label")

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
	require.Len(t, sessList.Items, 2)
	for _, secret := range []string{"token_hash", "csrf_token", clientA.sessionCookieValue(), clientB.sessionCookieValue(), clientA.csrfToken, clientB.csrfToken} {
		if secret != "" {
			assert.NotContains(t, string(sessRaw), secret, "GET /api/v1/auth/sessions leaked forbidden value")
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
	assert.True(t, sawDesktopCurrent, "expected current desktop session in %+v", sessList.Items)
	assert.True(t, sawMobileOther, "expected other mobile session in %+v", sessList.Items)

	var revRes server.RevokeOtherSessionsResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, http.StatusOK, &revRes)
	assert.Equal(t, int64(1), revRes.Revoked)
	respB, _ := clientB.do(http.MethodGet, "/api/v1/auth/me", nil, false)
	require.Equal(t, http.StatusUnauthorized, respB.StatusCode)
	clientA.mustJSON(http.MethodGet, "/api/v1/auth/sessions", nil, http.StatusOK, &sessList)
	require.Len(t, sessList.Items, 1)
	assert.True(t, sessList.Items[0].Current)

	// Change password rotates session + CSRF and invalidates old password.
	oldSessCookie := clientA.sessionCookieValue()
	oldCSRF := clientA.csrfToken
	newPwd := randomTestPassword(t)
	var chPwdRes server.ChangePasswordResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     newPwd,
	}, http.StatusOK, &chPwdRes)
	require.True(t, chPwdRes.OK)
	require.NotEmpty(t, chPwdRes.CSRFToken)
	require.NotEqual(t, oldCSRF, chPwdRes.CSRFToken)
	require.NotEmpty(t, clientA.sessionCookieValue())
	require.NotEqual(t, oldSessCookie, clientA.sessionCookieValue())
	clientA.mustJSON(http.MethodGet, "/api/v1/auth/me", nil, http.StatusOK, nil)

	// Old password must fail; new password must succeed.
	checkClient := newAPIClient(t, env.app.AdminAddr())
	oldResp, _ := checkClient.do(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, false)
	require.Equal(t, http.StatusUnauthorized, oldResp.StatusCode)
	checkClient.mustJSON(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": newPwd,
	}, http.StatusOK, nil)

	// =========================================================================
	// #42: POST /api/v1/notify/test (200 enabled, 503 disabled), /api/v1/ready, & /api/v1/system/database
	// =========================================================================
	var notifyRes server.NotifyTestResponse
	clientA.mustJSON(http.MethodPost, "/api/v1/notify/test", map[string]any{}, http.StatusOK, &notifyRes)
	assert.True(t, notifyRes.OK)
	assert.Equal(t, 1, notifyRes.SentTo)
	env.mockTG.WaitForMessage(t, 3*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == env.allowedTID && strings.Contains(m.Text, "Test notification")
	})

	// Public readiness probe succeeds without session cookies.
	readyReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, clientA.baseURL+"/api/v1/ready", nil)
	require.NoError(t, err)
	readyResp, err := http.DefaultClient.Do(readyReq)
	require.NoError(t, err)
	readyBytes, err := io.ReadAll(readyResp.Body)
	_ = readyResp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, readyResp.StatusCode, "body=%s", string(readyBytes))
	var readyDTO server.ReadyResponse
	require.NoError(t, json.Unmarshal(readyBytes, &readyDTO))
	assert.Equal(t, "ready", readyDTO.Status)

	// Authenticated PostgreSQL database status endpoint returns live info without leaking DSN/credentials.
	var dbDTO server.SystemDatabaseResponse
	dbResp, dbRaw := clientA.do(http.MethodGet, "/api/v1/system/database", nil, false)
	require.Equal(t, http.StatusOK, dbResp.StatusCode, "body=%s", string(dbRaw))
	assert.Contains(t, strings.ToLower(dbResp.Header.Get("Cache-Control")), "no-store")
	assert.NotContains(t, string(dbRaw), "postgres://")
	assert.NotContains(t, string(dbRaw), "waygate_test")
	require.NoError(t, json.Unmarshal(dbRaw, &dbDTO))
	assert.Equal(t, "postgresql", dbDTO.Engine)
	assert.Equal(t, "ok", dbDTO.Status)
	assert.NotEmpty(t, dbDTO.ServerVersion)
	assert.GreaterOrEqual(t, dbDTO.SchemaVersion, 1)
	assert.Positive(t, dbDTO.Pool.MaxConns)

	// Removed legacy backup route returns 404 JSON.
	oldBackupResp, _ := clientA.do(http.MethodPost, "/api/v1/system/backup", map[string]any{}, true)
	assert.Equal(t, http.StatusNotFound, oldBackupResp.StatusCode)

	// Verify POST /api/v1/notify/test returns 503 cleanly when Telegram is disabled (no typed-nil interface!).
	disabledEnv := startWaveCTestEnv(t, false)
	disResp, disRaw := disabledEnv.api.do(http.MethodPost, "/api/v1/notify/test", map[string]any{}, true)
	require.Equal(t, http.StatusServiceUnavailable, disResp.StatusCode, "body=%s", string(disRaw))
}

func TestWaveCVisionStandaloneAndMultiExitE2E(t *testing.T) {
	t.Run("vision_transport_subscriptions", func(t *testing.T) {
		env := startWaveCTestEnv(t, false, WithStrictSingBoxTransport(true))

		var out, errBuf bytes.Buffer
		require.Equal(t, 0, run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", "exit-vision", "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv), "issue-node exit-vision stderr=%s", errBuf.String())
		require.Equal(t, 0, run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", "entry-vision", "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv), "issue-node entry-vision stderr=%s", errBuf.String())
		exitAgent := startE2EAgent(
			t, "node", filepath.Join(env.pkiDir, "ca.crt"),
			filepath.Join(env.nodeDir, "exit-vision.crt"),
			filepath.Join(env.nodeDir, "exit-vision.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
		)
		entryAgent := startE2EAgent(
			t, "node", filepath.Join(env.pkiDir, "ca.crt"),
			filepath.Join(env.nodeDir, "entry-vision.crt"),
			filepath.Join(env.nodeDir, "entry-vision.key"),
			env.probeSrv.Listener.Addr().String(), "0.20",
		)

		priv, pub, sid := generateTestRealityKeyPair(t)
		ePriv, ePub, eSID := generateTestRealityKeyPair(t)
		var exitNode, entryNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-vision",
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
		assert.Equal(t, xray.ClientTransportVision, exitNode.ClientTransport)
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "entry-vision",
			"agent_addr":          entryAgent.addr,
			"public_ipv4":         "198.51.100.51",
			"reality_mode":        "self_steal",
			"reality_sni":         "entry.example.com",
			"cover_tls_port":      9443,
			"client_transport":    xray.ClientTransportVision,
			"reality_private_key": ePriv,
			"reality_public_key":  ePub,
			"reality_short_id":    eSID,
			"enabled":             true,
		}, http.StatusCreated, &entryNode)

		var directVisionChain server.ChainDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "vision-direct",
			"entry_port":  0,
			"egress_mode": "direct",
			"enabled":     true,
			"hops":        []map[string]any{{"hop_order": 0, "node_id": exitNode.ID}},
		}, http.StatusCreated, &directVisionChain)
		env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "vision-hop",
			"entry_port":  8445,
			"egress_mode": "direct",
			"enabled":     true,
			"hops": []map[string]any{
				{"hop_order": 0, "node_id": entryNode.ID},
				{"hop_order": 1, "node_id": exitNode.ID, "transit_family": "ipv4"},
			},
		}, http.StatusCreated, nil)

		var usr server.UserDetailDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
			"username": "vision-alice",
			"initial_subscription": map[string]any{
				"name":      "default",
				"chain_ids": []int64{directVisionChain.ID},
			},
		}, http.StatusCreated, &usr)

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, nil)

		// Verify generated Xray config uses tcp + xtls-rprx-vision on client-v4 while transit-v4 stays xhttp.
		var rendered xray.Config
		require.NoError(t, json.Unmarshal(exitAgent.runner.LastConfig(), &rendered), "unmarshal vision exit xray config")
		var checkedClient, checkedTransit bool
		for _, inb := range rendered.Inbounds {
			if inb.Tag == "client-v4" {
				checkedClient = true
				require.NotNil(t, inb.StreamSettings)
				assert.Equal(t, "tcp", inb.StreamSettings.Network)
				settingsRaw, mErr := json.Marshal(inb.Settings)
				require.NoError(t, mErr, "marshal client-v4 settings")
				assert.Contains(t, string(settingsRaw), `"flow":"xtls-rprx-vision"`)
			}
			if inb.Tag == "transit-v4" {
				checkedTransit = true
				require.NotNil(t, inb.StreamSettings)
				assert.Equal(t, "xhttp", inb.StreamSettings.Network)
			}
		}
		assert.True(t, checkedClient, "client-v4 inbound missing in node config")
		assert.True(t, checkedTransit, "transit-v4 inbound missing in node config")

		subHTTP := &http.Client{Timeout: 5 * time.Second}
		t.Cleanup(subHTTP.CloseIdleConnections)
		subBase := fmt.Sprintf("http://%s/%s/%s", env.app.SubAddr(), env.subPrefix, usr.Subscriptions[0].SubToken)

		// 1. sing-box strict mode: 200 native sing-box 1.12+ JSON, flow=xtls-rprx-vision, ZERO warning header.
		sbResp, sbBody := httpGet(t, subHTTP, subBase+"?format=singbox&strict=1")
		require.Equal(t, http.StatusOK, sbResp.StatusCode, "body=%s", string(sbBody))
		assert.Empty(t, sbResp.Header.Get(sub.HeaderFormatWarning))
		var sbDoc struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		require.NoError(t, json.Unmarshal(sbBody, &sbDoc), "body=%s", string(sbBody))
		foundVisionOB := false
		for _, ob := range sbDoc.Outbounds {
			if ob["type"] == "vless" {
				foundVisionOB = true
				assert.Equal(t, "xtls-rprx-vision", ob["flow"])
				assert.NotContains(t, ob, "transport")
			}
		}
		assert.True(t, foundVisionOB, "singbox config missing vless vision outbound: %s", string(sbBody))

		// Also verify User-Agent: sing-box/1.12.0 auto-detection returns native sing-box JSON without warning.
		uaReq, err := http.NewRequest(http.MethodGet, subBase, nil)
		require.NoError(t, err, "NewRequest singbox UA")
		uaReq.Header.Set("User-Agent", "sing-box/1.12.0")
		uaResp, err := subHTTP.Do(uaReq)
		require.NoError(t, err, "GET with sing-box UA")
		uaSnap, uaBody := snapshotHTTPResp(t, uaResp, "GET sing-box UA")
		require.Equal(t, http.StatusOK, uaSnap.StatusCode)
		assert.Empty(t, uaSnap.Header.Get(sub.HeaderFormatWarning))
		assert.Contains(t, string(uaBody), `"xtls-rprx-vision"`)

		// 2. VLESS subscription URI contains flow=xtls-rprx-vision and type=tcp.
		vlessResp, vlessBody := httpGet(t, subHTTP, subBase+"?format=vless")
		require.Equal(t, http.StatusOK, vlessResp.StatusCode)
		decodedVLESS, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(vlessBody)))
		require.NoError(t, err, "base64 decode vless sub")
		vlessText := string(decodedVLESS)
		assert.Contains(t, vlessText, "flow=xtls-rprx-vision")
		assert.Contains(t, vlessText, "type=tcp")

		// 3. Clash YAML contains network: "tcp" and flow: "xtls-rprx-vision".
		clashResp, clashBody := httpGet(t, subHTTP, subBase+"?format=clash")
		require.Equal(t, http.StatusOK, clashResp.StatusCode)
		clashText := string(clashBody)
		assert.Contains(t, clashText, `network: "tcp"`)
		assert.Contains(t, clashText, `flow: "xtls-rprx-vision"`)

		// 4. PATCH downstream exitNode transit_transport -> vision marks nodes pending;
		// explicit POST /api/v1/cluster/apply reconciles both exit and upstream entry.
		var patchedExit server.NodeDTO
		env.api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", exitNode.ID), map[string]any{
			"transit_transport": xray.TransitTransportVision,
		}, http.StatusOK, &patchedExit)
		assert.Equal(t, xray.TransitTransportVision, patchedExit.TransitTransport)

		var pendingVision clustersync.ClusterPendingChanges
		env.api.mustJSON(http.MethodGet, "/api/v1/cluster/pending", nil, http.StatusOK, &pendingVision)
		assert.True(t, pendingVision.HasPending)

		var applyVision clustersync.ClusterApplyResult
		env.api.mustJSON(http.MethodPost, "/api/v1/cluster/apply", map[string]any{}, http.StatusOK, &applyVision)
		assert.False(t, applyVision.Pending.HasPending)

		var renderedExitVision xray.Config
		require.NoError(t, json.Unmarshal(exitAgent.runner.LastConfig(), &renderedExitVision))
		checkedTransitVision := false
		for _, inb := range renderedExitVision.Inbounds {
			if inb.Tag == "transit-v4" {
				checkedTransitVision = true
				require.NotNil(t, inb.StreamSettings)
				assert.Equal(t, "tcp", inb.StreamSettings.Network)
				assert.Nil(t, inb.StreamSettings.XHTTPSettings)
				settingsRaw, mErr := json.Marshal(inb.Settings)
				require.NoError(t, mErr)
				assert.Contains(t, string(settingsRaw), `"flow":"xtls-rprx-vision"`)
			}
		}
		assert.True(t, checkedTransitVision, "transit-v4 inbound missing after vision transit PATCH")

		var renderedEntryVision xray.Config
		require.NoError(t, json.Unmarshal(entryAgent.runner.LastConfig(), &renderedEntryVision))
		checkedEntryHopVision := false
		for _, rawOB := range renderedEntryVision.Outbounds {
			var ob map[string]any
			require.NoError(t, json.Unmarshal(rawOB, &ob))
			if ob["protocol"] == "vless" {
				checkedEntryHopVision = true
				ss, _ := ob["streamSettings"].(map[string]any)
				assert.Equal(t, "tcp", ss["network"])
				assert.NotContains(t, ss, "xhttpSettings")
				assert.Contains(t, string(rawOB), `"flow":"xtls-rprx-vision"`)
			}
		}
		assert.True(t, checkedEntryHopVision, "entry hop outbound missing after vision transit PATCH")
	})

	t.Run("standalone_node_gateway_chain_routing", func(t *testing.T) {
		env := startWaveCTestEnv(t, false)

		var out, errBuf bytes.Buffer
		require.Equal(t, 0, run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", "exit-solo", "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv), "issue-node exit-solo stderr=%s", errBuf.String())
		exitAgent := startE2EAgent(
			t, "node", filepath.Join(env.pkiDir, "ca.crt"),
			filepath.Join(env.nodeDir, "exit-solo.crt"),
			filepath.Join(env.nodeDir, "exit-solo.key"),
			env.probeSrv.Listener.Addr().String(), "0.15",
		)

		priv, pub, sid := generateTestRealityKeyPair(t)
		var exitNode server.NodeDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "exit-solo",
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

		// Configure standalone 1-hop gateway chain (no secondary hop nodes in cluster!).
		var gw server.GatewayDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/gateways", map[string]string{
			"name":       "solo-socks",
			"raw_config": "socks5://203.0.113.50:1080#solo-socks",
		}, http.StatusCreated, &gw)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/gateways/%d/probe", gw.ID), map[string]any{
			"node_id":   exitNode.ID,
			"probe_url": "http://198.51.100.99/ip",
		}, http.StatusOK, nil)
		var soloChain server.ChainDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "solo-gateway-chain",
			"label":       "Solo Upstream",
			"entry_port":  0,
			"egress_mode": "gateway",
			"gateway_id":  gw.ID,
			"enabled":     true,
			"hops":        []map[string]any{{"hop_order": 0, "node_id": exitNode.ID}},
		}, http.StatusCreated, &soloChain)

		var soloUser server.UserDetailDTO
		env.api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
			"username": "solo-alice",
			"initial_subscription": map[string]any{
				"name":      "default",
				"chain_ids": []int64{soloChain.ID},
			},
		}, http.StatusCreated, &soloUser)
		require.Len(t, soloUser.Subscriptions, 1)
		soloSub := soloUser.Subscriptions[0]

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exitNode.ID), map[string]any{}, http.StatusOK, nil)

		var exitCfg xray.Config
		require.NoError(t, json.Unmarshal(exitAgent.runner.LastConfig(), &exitCfg), "unmarshal standalone node config")
		wantOutbound := fmt.Sprintf("egress-c%d", soloChain.ID)
		foundChainRule := false
		for _, rule := range exitCfg.Routing.Rules {
			for _, tag := range rule.InboundTag {
				if tag == "client" && rule.OutboundTag == wantOutbound {
					foundChainRule = true
				}
			}
		}
		require.True(t, foundChainRule, "standalone node config missing client routing rule -> %s: %+v", wantOutbound, exitCfg.Routing.Rules)

		// Verify subscription serves standalone gateway-backed chain endpoint for solo-alice.
		subHTTP := &http.Client{Timeout: 5 * time.Second}
		t.Cleanup(subHTTP.CloseIdleConnections)
		subResp, subBody := httpGet(t, subHTTP, fmt.Sprintf("http://%s/%s/%s?format=vless", env.app.SubAddr(), env.subPrefix, soloSub.SubToken))
		require.Equal(t, http.StatusOK, subResp.StatusCode)
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(subBody)))
		require.NoError(t, err, "base64 decode standalone sub")
		assert.Contains(t, string(decoded), "198.51.100.60:443")
	})

	t.Run("multi_hop_chain_target_selection", func(t *testing.T) {
		env := startWaveCTestEnv(t, false)

		var out, errBuf bytes.Buffer
		for _, nodeName := range []string{"exit-1", "exit-2", "relay-bound"} {
			require.Equal(t, 0, run([]string{
				"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
				"--name", nodeName, "--ip", "127.0.0.1",
			}, nil, &out, &errBuf, noEnv), "issue-node %s stderr=%s", nodeName, errBuf.String())
		}

		caCertPath := filepath.Join(env.pkiDir, "ca.crt")
		exit1Agent := startE2EAgent(
			t, "node", caCertPath,
			filepath.Join(env.nodeDir, "exit-1.crt"),
			filepath.Join(env.nodeDir, "exit-1.key"),
			env.probeSrv.Listener.Addr().String(), "0.10",
		)
		exit2Agent := startE2EAgent(
			t, "node", caCertPath,
			filepath.Join(env.nodeDir, "exit-2.crt"),
			filepath.Join(env.nodeDir, "exit-2.key"),
			env.probeSrv.Listener.Addr().String(), "0.10",
		)
		relayAgent := startE2EAgent(
			t, "node", caCertPath,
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
			"agent_addr":          relayAgent.addr,
			"public_ipv4":         "198.51.100.22",
			"reality_mode":        "self_steal",
			"reality_sni":         "relay.example.com",
			"cover_tls_port":      9443,
			"reality_private_key": relayPriv,
			"reality_public_key":  relayPub,
			"reality_short_id":    relaySID,
			"enabled":             true,
		}, http.StatusCreated, &relayNode)

		env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
			"name":        "relay-to-exit2",
			"entry_port":  0,
			"egress_mode": "direct",
			"enabled":     true,
			"hops": []map[string]any{
				{"hop_order": 0, "node_id": relayNode.ID},
				{"hop_order": 1, "node_id": exit2Node.ID, "transit_family": "ipv4"},
			},
		}, http.StatusCreated, nil)

		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exit1Node.ID), map[string]any{}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", exit2Node.ID), map[string]any{}, http.StatusOK, nil)
		env.api.mustJSON(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/sync", relayNode.ID), map[string]any{}, http.StatusOK, nil)

		relayCfgRaw := string(relayAgent.runner.LastConfig())
		assert.Contains(t, relayCfgRaw, `"198.51.100.12"`)
		assert.Contains(t, relayCfgRaw, `"exit2.example.com"`)
		assert.Contains(t, relayCfgRaw, exit2Pub)
		assert.NotContains(t, relayCfgRaw, `"198.51.100.11"`)
		assert.NotContains(t, relayCfgRaw, `"exit1.example.com"`)
		assert.NotContains(t, relayCfgRaw, exit1Pub)
	})
}

func TestWaveELiveSettingsAndTelegramHotReloadE2E(t *testing.T) {
	tgToken := "123456:hotreload-e2e-token"
	mockTG := newMockTelegramServer(t, tgToken)
	env := startWaveCTestEnv(t, false, WithTelegramBaseURL(mockTG.srv.URL), WithTelegramPollTimeout(time.Second))

	// 1. Telegram starts disabled -> notify/test returns 503.
	disResp, _ := env.api.do(http.MethodPost, "/api/v1/notify/test", map[string]any{}, true)
	require.Equal(t, http.StatusServiceUnavailable, disResp.StatusCode)
	require.Nil(t, env.app.TelegramBot())

	// 2. Enable Telegram live via PUT /api/v1/settings/telegram -> starts polling & swaps NotifyTester/Notifier.
	var tgDTO server.TelegramSettingsDTO
	env.api.mustJSON(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        tgToken,
		"allowed_chat_ids": []int64{88001122},
		"api_base_url":     mockTG.srv.URL,
	}, http.StatusOK, &tgDTO)
	assert.True(t, tgDTO.Enabled)
	assert.True(t, tgDTO.BotTokenConfigured)
	require.NotNil(t, env.app.TelegramBot())

	var testRes server.NotifyTestResponse
	env.api.mustJSON(http.MethodPost, "/api/v1/notify/test", map[string]any{}, http.StatusOK, &testRes)
	assert.True(t, testRes.OK)
	assert.Equal(t, 1, testRes.SentTo)
	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == 88001122
	})

	// Live polling loop responds to /status command.
	mockTG.EnqueueCommand(1, 88001122, "/status")
	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == 88001122 && strings.Contains(m.Text, "Cluster Status")
	})

	// 3. Disable Telegram live -> drains poll loop & notify/test returns 503 again.
	env.api.mustJSON(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          false,
		"clear_token":      true,
		"allowed_chat_ids": []int64{},
		"api_base_url":     mockTG.srv.URL,
	}, http.StatusOK, &tgDTO)
	assert.False(t, tgDTO.Enabled)
	assert.False(t, tgDTO.BotTokenConfigured)
	require.Nil(t, env.app.TelegramBot())
	disAfter, _ := env.api.do(http.MethodPost, "/api/v1/notify/test", map[string]any{}, true)
	require.Equal(t, http.StatusServiceUnavailable, disAfter.StatusCode)

	// 4. Create user + subscription, then update general + subscription-page settings live and verify SubHandler serves updated prefix & HTML!
	var usr server.UserDetailDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "live-settings-user",
		"display_name": "Live Owner",
		"initial_subscription": map[string]any{
			"name": "phone",
		},
	}, http.StatusCreated, &usr)
	require.Len(t, usr.Subscriptions, 1)
	subTok := usr.Subscriptions[0].SubToken

	var genDTO server.GeneralSettingsDTO
	env.api.mustJSON(http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Live Brand Title",
		"profile_update_hours": 8,
		"sub_base_url":         "https://203.0.113.10",
		"sub_prefix":           "/live-prefix",
	}, http.StatusOK, &genDTO)
	assert.False(t, genDTO.SubBaseURLPlaceholder)

	var spDTO server.SubscriptionPageSettingsDTO
	env.api.mustJSON(http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title":        "Custom Live Portal",
		"announcement": "Dynamic announcement banner",
		"default_lang": "en",
	}, http.StatusOK, &spDTO)

	subHTTP := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(subHTTP.CloseIdleConnections)
	htmlResp, htmlBody := httpGet(t, subHTTP, fmt.Sprintf("http://%s/live-prefix/%s?format=html", env.app.SubAddr(), subTok))
	require.Equal(t, http.StatusOK, htmlResp.StatusCode, "body=%s", string(htmlBody))
	assert.Contains(t, string(htmlBody), "Custom Live Portal")
	assert.Contains(t, string(htmlBody), "Dynamic announcement banner")

	env.api.mustJSON(http.MethodPost, "/api/v1/settings/subscription-page/reset", map[string]any{}, http.StatusOK, &spDTO)
	assert.Empty(t, spDTO.Announcement)
}

func TestWave5ADefaultRulesEnabledToggleAndFlexibleMutesE2E(t *testing.T) {
	env := startWaveCTestEnv(t, true, withDisableMetricsCollector())

	// 1. All 9 default built-in rules are seeded on startup and exposed by Admin API.
	var rulesResp struct {
		Items []server.AlertRuleDTO `json:"items"`
	}
	env.api.mustJSON(http.MethodGet, "/api/v1/alerts/rules", nil, http.StatusOK, &rulesResp)
	require.Len(t, rulesResp.Items, 9)

	byName := make(map[string]server.AlertRuleDTO, len(rulesResp.Items))
	for _, r := range rulesResp.Items {
		assert.True(t, r.Enabled)
		byName[r.Name] = r
	}
	for _, want := range []string{
		"Node unreachable",
		"Xray down",
		"CPU > 90%",
		"RAM > 90%",
		"Disk > 85%",
		"mTLS cert < 14d",
		"IP probe failed",
		"Mirror down",
		"Mirror TLS cert < 14d",
	} {
		assert.Contains(t, byName, want)
	}

	// Create a node in store so alert_events / alert_mutes foreign keys resolve to real rows.
	node := &store.Node{
		Name:       "edge-m1",
		AgentAddr:  "10.250.0.88:9223",
		PublicIPv4: "198.51.100.88",
		Enabled:    true,
	}
	require.NoError(t, env.app.Store().CreateNode(env.appCtx, node))

	// 2. Seeded "mTLS cert < 14d" fires immediately when cert_expiry_days < 14,
	//    and toggling enabled=false via PATCH auto-resolves and suppresses further breaches.
	certRule := byName["mTLS cert < 14d"]
	certDays := 7.0
	trans, err := env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &certDays,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, certRule.ID, trans[0].RuleID)
	assert.Equal(t, metrics.AlertStateFiring, trans[0].State)
	env.mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return strings.Contains(m.Text, "[FIRING]") && strings.Contains(m.Text, "mTLS cert &lt; 14d")
	})

	env.api.mustJSON(
		http.MethodPatch,
		"/api/v1/alerts/rules/"+strconv.FormatInt(certRule.ID, 10),
		map[string]any{"enabled": false},
		http.StatusOK,
		nil,
	)

	trans, err = env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &certDays,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, metrics.AlertStateResolved, trans[0].State)

	// Evaluating again while disabled must not re-fire.
	trans, err = env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &certDays,
	}})
	require.NoError(t, err)
	assert.Empty(t, trans)

	// 3. Flexible until_resolved node-wide mute suppresses Telegram during firing + recovery,
	//    then auto-clears from PostgreSQL upon recovery so the next breach notifies normally.
	env.api.mustJSON(
		http.MethodPatch,
		"/api/v1/alerts/rules/"+strconv.FormatInt(certRule.ID, 10),
		map[string]any{"enabled": true},
		http.StatusOK,
		nil,
	)
	nodeMute := &store.AlertMute{
		NodeID:    &node.ID,
		Mode:      store.AlertMuteModeUntilResolved,
		Reason:    "planned cert rotation",
		CreatedBy: "admin",
	}
	require.NoError(t, env.app.Store().CreateAlertMute(env.appCtx, nodeMute))

	beforeCount := len(env.mockTG.SentMessages())
	trans, err = env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &certDays,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, metrics.AlertStateFiring, trans[0].State)
	assert.Len(t, env.mockTG.SentMessages(), beforeCount)

	healthyCertDays := 90.0
	trans, err = env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &healthyCertDays,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	assert.Equal(t, metrics.AlertStateResolved, trans[0].State)
	assert.Len(t, env.mockTG.SentMessages(), beforeCount)

	_, err = env.app.Store().GetAlertMuteByID(env.appCtx, nodeMute.ID)
	require.ErrorIs(t, err, store.ErrNotFound)

	// Next breach after until_resolved cleared MUST notify Telegram.
	trans, err = env.app.AlertEngine().Evaluate(env.appCtx, []metrics.NodeSnapshot{{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      time.Now().UTC().Unix(),
		Reachable:      true,
		XrayUp:         true,
		TransitOK:      true,
		IPHealthy:      true,
		CertExpiryDays: &certDays,
	}})
	require.NoError(t, err)
	require.Len(t, trans, 1)
	require.Eventually(t, func() bool {
		msgs := env.mockTG.SentMessages()
		return len(msgs) > beforeCount && strings.Contains(msgs[len(msgs)-1].Text, "[FIRING]") && strings.Contains(msgs[len(msgs)-1].Text, "mTLS cert &lt; 14d")
	}, 5*time.Second, 20*time.Millisecond)
}

func TestWaygatedSecurityWebhookSecretFileLoadAndNewAppE2E(t *testing.T) {
	baseDir := t.TempDir()
	require.NoError(t, os.Chmod(baseDir, 0o700))
	dataDir := filepath.Join(baseDir, "data")
	secretPath := filepath.Join(baseDir, "security-webhook.secret")
	const testSecret = "test-webhook-secret-value-for-e2e"
	require.NoError(t, os.WriteFile(secretPath, []byte(testSecret+"\n"), 0o600))

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir": dataDir,
		"security_webhook": map[string]any{
			"enabled":            true,
			"secret_file":        secretPath,
			"rate_limit_per_min": 45,
		},
	})

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err, "config.LoadWithEnv with security_webhook.secret_file")
	require.NoError(t, cfg.Validate(), "Config.Validate must remain idempotent after LoadWithEnv")

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
	}

	app, err := NewApp(
		cfg,
		WithListeners(adminLn, subLn),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
	)
	require.NoError(t, err, "NewApp must succeed with security_webhook.enabled=true and secret_file")
	assert.Equal(t, testSecret, app.cfg.SecurityWebhook.Secret())
	assert.Equal(t, 45, app.cfg.SecurityWebhook.RateLimitPerMin)

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err, "App.Start")
	}
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx), "App.Close")
	})

	httpClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(httpClient.CloseIdleConnections)
	healthResp, _ := httpGet(t, httpClient, "http://"+app.AdminAddr()+"/api/v1/health")
	require.Equal(t, http.StatusOK, healthResp.StatusCode)
}

func TestWaygatedAlertsMutesAPIAndSecurityWebhookE2E(t *testing.T) {
	baseDir := t.TempDir()
	require.NoError(t, os.Chmod(baseDir, 0o700))
	dataDir := filepath.Join(baseDir, "data")
	secretPath := filepath.Join(baseDir, "security-webhook.secret")
	const webhookSecret = "e2e-security-webhook-secret-987654"
	require.NoError(t, os.WriteFile(secretPath, []byte(webhookSecret+"\n"), 0o600))

	tgToken := "test-webhook-tg-token-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	tgTokenFile := filepath.Join(baseDir, "telegram.token")
	require.NoError(t, os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600))
	mockTG := newMockTelegramServer(t, tgToken)
	const allowedTID int64 = 77009911

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir": dataDir,
		"telegram": map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedTID},
		},
		"security_webhook": map[string]any{
			"enabled":            true,
			"secret_file":        secretPath,
			"rate_limit_per_min": 20,
		},
	})

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	app, err := NewApp(
		cfg,
		WithListeners(adminLn, subLn),
		WithSessionCleanupInterval(time.Hour),
		WithDriftReconcileInterval(time.Hour),
		WithResolveIPs(offlineTestResolver),
		WithTelegramBaseURL(mockTG.srv.URL),
		WithTelegramPollTimeout(time.Second),
	)
	require.NoError(t, err)
	now := time.Now().UTC()
	admin, _ := seedCachedTestAdmin(t, app.Store(), now)

	appCtx, appCancel := context.WithCancel(context.Background())
	if err := app.Start(appCtx); err != nil {
		appCancel()
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	api := seedFastAPISession(t, app, admin.ID, now)

	node := &store.Node{
		Name:       "edge-e2e-wh",
		AgentAddr:  "10.250.0.91:9223",
		PublicIPv4: "198.51.100.91",
		Enabled:    true,
	}
	require.NoError(t, app.Store().CreateNode(appCtx, node))

	// 1. Built-in rule cannot be deleted (409) and mutes API works end-to-end.
	var rulesResp struct {
		Items []server.AlertRuleDTO `json:"items"`
	}
	api.mustJSON(http.MethodGet, "/api/v1/alerts/rules", nil, http.StatusOK, &rulesResp)
	require.Len(t, rulesResp.Items, 9)
	assert.True(t, rulesResp.Items[0].IsBuiltin)
	api.mustJSON(http.MethodDelete, "/api/v1/alerts/rules/"+strconv.FormatInt(rulesResp.Items[0].ID, 10), nil, http.StatusConflict, nil)

	// 2. Status endpoint reports enabled=true without leaking secret.
	statusResp, statusRaw := api.do(http.MethodGet, "/api/v1/alerts/webhook/security/status", nil, false)
	require.Equal(t, http.StatusOK, statusResp.StatusCode, string(statusRaw))
	assert.NotContains(t, string(statusRaw), webhookSecret)
	var statusDTO server.SecurityWebhookStatusDTO
	require.NoError(t, json.Unmarshal(statusRaw, &statusDTO))
	assert.True(t, statusDTO.Enabled)

	// 3. POST /api/v1/alerts/webhook/security on AdminAddr succeeds -> persists event, audit, and notifies Telegram.
	httpClient := &http.Client{Timeout: 5 * time.Second}
	t.Cleanup(httpClient.CloseIdleConnections)

	whReq, err := http.NewRequest(
		http.MethodPost,
		"http://"+app.AdminAddr()+"/api/v1/alerts/webhook/security",
		strings.NewReader(`{"event_type":"ssh_login","node":"edge-e2e-wh","username":"ops","remote_ip":"198.51.100.42","severity":"warning","message":"pam_exec ssh login"}`),
	)
	require.NoError(t, err)
	whReq.Header.Set("Authorization", "Bearer "+webhookSecret)
	whReq.Header.Set("Content-Type", "application/json")
	whResp, err := httpClient.Do(whReq)
	require.NoError(t, err)
	whBody, _ := io.ReadAll(whResp.Body)
	_ = whResp.Body.Close()
	require.Equal(t, http.StatusAccepted, whResp.StatusCode, string(whBody))

	var whDTO server.SecurityWebhookEventResponse
	require.NoError(t, json.Unmarshal(whBody, &whDTO))
	assert.True(t, whDTO.OK)
	assert.False(t, whDTO.Muted)

	mockTG.WaitForMessage(t, 5*time.Second, func(m mockTelegramMessage) bool {
		return m.ChatID == allowedTID && strings.Contains(m.Text, "security:ssh_login") && strings.Contains(m.Text, "edge-e2e-wh")
	})

	// 4. Mute node via /api/v1/alerts/mutes -> next webhook event returns muted=true and suppresses Telegram.
	var muteDTO server.AlertMuteDTO
	api.mustJSON(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"node_id": node.ID,
		"preset":  "15m",
		"reason":  "e2e ssh maintenance",
	}, http.StatusCreated, &muteDTO)

	beforeTG := len(mockTG.SentMessages())
	whReqMuted, err := http.NewRequest(
		http.MethodPost,
		"http://"+app.AdminAddr()+"/api/v1/alerts/webhook/security",
		strings.NewReader(`{"event_type":"ssh_login","node":"edge-e2e-wh","username":"ops","remote_ip":"198.51.100.43"}`),
	)
	require.NoError(t, err)
	whReqMuted.Header.Set("X-Waygate-Webhook-Token", webhookSecret)
	whReqMuted.Header.Set("Content-Type", "application/json")
	whMutedResp, err := httpClient.Do(whReqMuted)
	require.NoError(t, err)
	whMutedBody, _ := io.ReadAll(whMutedResp.Body)
	_ = whMutedResp.Body.Close()
	require.Equal(t, http.StatusAccepted, whMutedResp.StatusCode, string(whMutedBody))
	var whMutedDTO server.SecurityWebhookEventResponse
	require.NoError(t, json.Unmarshal(whMutedBody, &whMutedDTO))
	assert.True(t, whMutedDTO.Muted)
	assert.Len(t, mockTG.SentMessages(), beforeTG)

	// Unmute via DELETE /api/v1/alerts/mutes/{id}.
	api.mustJSON(http.MethodDelete, "/api/v1/alerts/mutes/"+strconv.FormatInt(muteDTO.ID, 10), nil, http.StatusOK, nil)

	// 5. Subscription listener MUST return 404 for webhook and status routes.
	for _, path := range []string{"/api/v1/alerts/webhook/security", "/api/v1/alerts/webhook/security/status"} {
		subReq, err := http.NewRequest(http.MethodPost, "http://"+app.SubAddr()+path, strings.NewReader(`{"event_type":"ssh_login","host":"edge-e2e-wh"}`))
		require.NoError(t, err)
		subReq.Header.Set("Authorization", "Bearer "+webhookSecret)
		subReq.Header.Set("Content-Type", "application/json")
		subResp, err := httpClient.Do(subReq)
		require.NoError(t, err)
		_ = subResp.Body.Close()
		assert.Equal(t, http.StatusNotFound, subResp.StatusCode, "sub listener must reject %s with 404", path)
	}
}

func TestE2EChainAwareIPMonitor(t *testing.T) {
	prober := &recordingPortProber{}
	env := startWaveCTestEnv(t, false, WithIPProber(prober))

	var out, errBuf bytes.Buffer
	for _, nodeName := range []string{"e2e-entry", "e2e-transit", "e2e-idle"} {
		require.Equal(t, 0, run([]string{
			"pki", "issue-node", "--pki-dir", env.pkiDir, "--out-dir", env.nodeDir,
			"--name", nodeName, "--ip", "127.0.0.1",
		}, nil, &out, &errBuf, noEnv), "issue-node %s stderr=%s", nodeName, errBuf.String())
	}

	caCertPath := filepath.Join(env.pkiDir, "ca.crt")
	entryAgent := startE2EAgent(
		t, "node", caCertPath,
		filepath.Join(env.nodeDir, "e2e-entry.crt"),
		filepath.Join(env.nodeDir, "e2e-entry.key"),
		env.probeSrv.Listener.Addr().String(), "0.20",
	)
	transitAgent := startE2EAgent(
		t, "node", caCertPath,
		filepath.Join(env.nodeDir, "e2e-transit.crt"),
		filepath.Join(env.nodeDir, "e2e-transit.key"),
		env.probeSrv.Listener.Addr().String(), "0.20",
	)
	idleAgent := startE2EAgent(
		t, "node", caCertPath,
		filepath.Join(env.nodeDir, "e2e-idle.crt"),
		filepath.Join(env.nodeDir, "e2e-idle.key"),
		env.probeSrv.Listener.Addr().String(), "0.20",
	)

	entryPriv, entryPub, entrySID := generateTestRealityKeyPair(t)
	transitPriv, transitPub, transitSID := generateTestRealityKeyPair(t)
	idlePriv, idlePub, idleSID := generateTestRealityKeyPair(t)

	var entryNode, transitNode, idleNode server.NodeDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "e2e-entry",
		"agent_addr":          entryAgent.addr,
		"public_ipv4":         "198.51.100.71",
		"reality_mode":        "self_steal",
		"reality_sni":         "entry.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": entryPriv,
		"reality_public_key":  entryPub,
		"reality_short_id":    entrySID,
		"enabled":             true,
	}, http.StatusCreated, &entryNode)

	env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "e2e-transit",
		"agent_addr":          transitAgent.addr,
		"public_ipv4":         "198.51.100.72",
		"reality_mode":        "self_steal",
		"reality_sni":         "transit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": transitPriv,
		"reality_public_key":  transitPub,
		"reality_short_id":    transitSID,
		"enabled":             true,
	}, http.StatusCreated, &transitNode)

	env.api.mustJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "e2e-idle",
		"agent_addr":          idleAgent.addr,
		"public_ipv4":         "198.51.100.73",
		"reality_mode":        "self_steal",
		"reality_sni":         "idle.example.com",
		"cover_tls_port":      9443,
		"direct_port":         8443,
		"transit_port":        8444,
		"reality_private_key": idlePriv,
		"reality_public_key":  idlePub,
		"reality_short_id":    idleSID,
		"enabled":             true,
	}, http.StatusCreated, &idleNode)

	type ipCheckResp struct {
		Items []server.IPCheckDTO `json:"items"`
	}

	// Scenario 5 (idle node without chains, plus disabled & blackhole chains):
	// POST /api/v1/ip/checks/run returns 200 OK {"items": []} and executes 0 probes.
	prober.resetCalls()
	var rawIdle string
	rawBytes := env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, nil)
	rawIdle = string(rawBytes)
	assert.Contains(t, rawIdle, `"items":[]`)
	assert.Empty(t, prober.snapshotCalls())

	var disabledChain, blackholeChain server.ChainDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "disabled-idle-chain",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     false,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": idleNode.ID}},
	}, http.StatusCreated, &disabledChain)
	env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "blackhole-idle-chain",
		"entry_port":  4443,
		"egress_mode": "blackhole",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": idleNode.ID}},
	}, http.StatusCreated, &blackholeChain)

	var idleCheckRes ipCheckResp
	env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, &idleCheckRes)
	assert.Empty(t, idleCheckRes.Items)
	assert.Empty(t, prober.snapshotCalls())

	// Scenarios 1, 3, 4:
	// Create active chain entry=entryNode (exit_sni_mux=true, entry_port=0) -> transitNode (exit_sni_mux=true, hop_order=1).
	var mainChain server.ChainDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "entry-to-transit",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": entryNode.ID},
			{"hop_order": 1, "node_id": transitNode.ID, "transit_family": "ipv4"},
		},
	}, http.StatusCreated, &mainChain)

	// Scenario 4: Transit-only node with exit_sni_mux=true yields 0 targets, 200 {"items": []}, never probes 8444/8443/443, never degraded.
	prober.resetCalls()
	prober.setFail(transitNode.PublicIPv4, 443, true)
	prober.setFail(transitNode.PublicIPv4, 8443, true)
	prober.setFail(transitNode.PublicIPv4, 8444, true)
	for range 3 {
		var transitResp ipCheckResp
		raw := env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": transitNode.ID}, http.StatusOK, &transitResp)
		assert.Contains(t, string(raw), `"items":[]`)
		assert.Empty(t, transitResp.Items)
	}
	assert.Empty(t, prober.snapshotCalls(), "transit-only node must never be probed on 8444, 8443, or 443")
	assert.False(t, env.app.IPMonitor().IsDegraded(transitNode.ID, transitNode.PublicIPv4))

	// Scenario 1 & 3: Entry node with exit_sni_mux=true probes public :443, NOT DirectPort 8443.
	prober.resetCalls()
	prober.setFail(entryNode.PublicIPv4, 443, false)
	var entryResp ipCheckResp
	env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": entryNode.ID}, http.StatusOK, &entryResp)
	require.Len(t, entryResp.Items, 1)
	assert.Equal(t, 443, entryResp.Items[0].Port)
	assert.True(t, entryResp.Items[0].OK)
	calls := prober.snapshotCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, 443, calls[0].Port)

	// Scenario 2 & 6 (idle -> active -> port change -> multi-port isolation -> active -> idle):
	// Activate idleNode on :443, drive it to degraded (3 failures), then change entry_port 443 -> 4443.
	var dynamicChain server.ChainDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "dynamic-entry",
		"entry_port":  0,
		"egress_mode": "direct",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": idleNode.ID}},
	}, http.StatusCreated, &dynamicChain)

	prober.resetCalls()
	prober.setFail(idleNode.PublicIPv4, 443, true)
	for range 3 {
		var dynResp ipCheckResp
		env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, &dynResp)
		require.Len(t, dynResp.Items, 1)
		assert.Equal(t, 443, dynResp.Items[0].Port)
		assert.False(t, dynResp.Items[0].OK)
	}
	require.True(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4))
	require.Equal(t, 3, env.app.IPMonitor().ConsecutiveFailures(idleNode.ID, idleNode.PublicIPv4))

	// Update chain entry_port 0 -> 4443: retired :443 state is pruned synchronously, now probes :4443!
	env.api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/chains/%d", dynamicChain.ID), map[string]any{
		"entry_port": 4443,
	}, http.StatusOK, &dynamicChain)
	assert.False(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4), "port change 443->4443 must prune retired :443 degraded state synchronously")
	assert.Equal(t, 0, env.app.IPMonitor().ConsecutiveFailures(idleNode.ID, idleNode.PublicIPv4))

	prober.resetCalls()
	prober.setFail(idleNode.PublicIPv4, 4443, false)
	var customPortResp ipCheckResp
	env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, &customPortResp)
	require.Len(t, customPortResp.Items, 1)
	assert.Equal(t, 4443, customPortResp.Items[0].Port)
	assert.True(t, customPortResp.Items[0].OK)
	calls = prober.snapshotCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, 4443, calls[0].Port)

	// Multi-port isolation + active -> idle synchronous reset:
	// Add a second active chain on idleNode (:8445 failing) while :4443 passes -> :8445 degrades independently.
	var secondChain server.ChainDTO
	env.api.mustJSON(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "dynamic-entry-8445",
		"entry_port":  8445,
		"egress_mode": "direct",
		"enabled":     true,
		"hops":        []map[string]any{{"hop_order": 0, "node_id": idleNode.ID}},
	}, http.StatusCreated, &secondChain)

	prober.setFail(idleNode.PublicIPv4, 8445, true)
	for range 3 {
		var multiResp ipCheckResp
		env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, &multiResp)
		require.Len(t, multiResp.Items, 2)
		assert.NotEqual(t, multiResp.Items[0].ID, multiResp.Items[1].ID)
	}
	require.True(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4))
	require.Equal(t, 3, env.app.IPMonitor().ConsecutiveFailures(idleNode.ID, idleNode.PublicIPv4))

	// Delete secondChain -> :8445 state cleared synchronously; delete dynamicChain -> idleNode has 0 targets.
	env.api.mustJSON(http.MethodDelete, fmt.Sprintf("/api/v1/chains/%d", secondChain.ID), nil, http.StatusOK, nil)
	assert.False(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4))
	assert.Equal(t, 0, env.app.IPMonitor().ConsecutiveFailures(idleNode.ID, idleNode.PublicIPv4))

	// Re-degrade dynamicChain (:4443), then transition active -> transit-only via PATCH hops!
	prober.setFail(idleNode.PublicIPv4, 4443, true)
	for range 3 {
		env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": idleNode.ID}, http.StatusOK, nil)
	}
	require.True(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4))

	env.api.mustJSON(http.MethodPatch, fmt.Sprintf("/api/v1/chains/%d", dynamicChain.ID), map[string]any{
		"hops": []map[string]any{
			{"hop_order": 0, "node_id": entryNode.ID},
			{"hop_order": 1, "node_id": idleNode.ID, "transit_family": "ipv4"},
		},
	}, http.StatusOK, &dynamicChain)
	assert.False(t, env.app.IPMonitor().IsDegraded(idleNode.ID, idleNode.PublicIPv4), "active -> transit-only must reset degraded flag synchronously")
	assert.Equal(t, 0, env.app.IPMonitor().ConsecutiveFailures(idleNode.ID, idleNode.PublicIPv4))

	// Global RunOnce via POST /api/v1/ip/checks/run {} probes ONLY entryNode (on 443 and 4443), zero probes for transitNode or idleNode.
	prober.resetCalls()
	var globalResp ipCheckResp
	env.api.mustJSON(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{}, http.StatusOK, &globalResp)
	require.Len(t, globalResp.Items, 2)
	for _, item := range globalResp.Items {
		assert.Equal(t, entryNode.ID, item.NodeID)
	}
	for _, c := range prober.snapshotCalls() {
		assert.Equal(t, entryNode.ID, c.NodeID)
		assert.NotEqual(t, 8443, c.Port)
		assert.NotEqual(t, 8444, c.Port)
	}

	// Verify App.listMonitoredNodes (used by periodic IPMonitor.Run) produces identical chain-aware targets.
	monitored, lErr := env.app.listMonitoredNodes(env.appCtx)
	require.NoError(t, lErr)
	portsByNode := make(map[int64][]int, len(monitored))
	for _, mn := range monitored {
		assert.True(t, mn.ChainAware)
		portsByNode[mn.ID] = mn.Ports
	}
	assert.Equal(t, []int{443, 4443}, portsByNode[entryNode.ID])
	assert.Empty(t, portsByNode[transitNode.ID])
	assert.Empty(t, portsByNode[idleNode.ID])
}
