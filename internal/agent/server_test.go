package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

type testPKIBundle struct {
	ca         *pki.CA
	serverTLS  *tls.Config
	clientTLS  *tls.Config
	wrongCNTLS *tls.Config
	otherCATLS *tls.Config
}

func makeTestPKIBundle(t *testing.T) testPKIBundle {
	t.Helper()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	wrongCNCert, err := pki.IssueClientCert(ca, pki.WithCommonName("unauthorized-client"))
	require.NoError(t, err)
	otherCA, err := pki.InitCA(pki.WithCommonName("untrusted-ca"))
	require.NoError(t, err)
	otherClientCert, err := pki.IssueClientCert(otherCA)
	require.NoError(t, err)

	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	wrongTLS, err := pki.ClientTLSConfig(ca.CertPEM, wrongCNCert.CertPEM, wrongCNCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	untrustedTLS, err := pki.ClientTLSConfig(ca.CertPEM, otherClientCert.CertPEM, otherClientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)

	return testPKIBundle{
		ca:         ca,
		serverTLS:  srvTLS,
		clientTLS:  cliTLS,
		wrongCNTLS: wrongTLS,
		otherCATLS: untrustedTLS,
	}
}

func TestValidateListenAddr(t *testing.T) {
	allowed := []string{
		"127.0.0.1:9223",
		"[::1]:9223",
		"10.250.0.1:9223",
		"172.28.240.2:9223",
		"[fd00:db8::1]:9223",
		"100.64.0.1:9223",
		":9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"203.0.113.10:9223",
		"198.51.100.5:9223",
		"[2001:db8::1]:9223",
	}
	for _, addr := range allowed {
		require.NoError(t, ValidateListenAddr(addr), "ValidateListenAddr(%q)", addr)
	}

	rejected := []string{
		"",
		"169.254.1.1:9223",
		"[fe80::1]:9223",
		"[::1%lo0]:9223",
		"224.0.0.1:9223",
		"[ff02::1]:9223",
		"[127.0.0.1]:9223",
		"[]:9223",
		"localhost:9223",
		"example.com:9223",
		":0",
		":09223",
		"127.0.0.1:0",
		"127.0.0.1:70000",
		"127.0.0.1:+9223",
		"127.0.0.1:09223",
		"127.0.0.1:-9223",
		"[::1]:09223",
		"10.250.0.1:+9223",
		"127.0.0.1",
		" 127.0.0.1:9223",
		"127.0.0.1:9223\n",
	}
	for _, addr := range rejected {
		require.ErrorIs(t, ValidateListenAddr(addr), ErrInvalidListenAddr, "ValidateListenAddr(%q)", addr)
	}

	// Xray gRPC API remains strictly loopback-only.
	for _, badLoopback := range []string{
		"0.0.0.0:10085",
		"[::]:10085",
		":10085",
		"10.250.0.1:10085",
		"198.51.100.10:10085",
		"127.0.0.1:+10085",
		"127.0.0.1:010085",
		"127.0.0.1:-1",
		"[::1]:+10085",
	} {
		require.ErrorIs(t, ValidateLoopbackAddr(badLoopback), ErrInvalidLoopbackAddr, "ValidateLoopbackAddr(%q)", badLoopback)
	}

	// NewServer must reject leading/trailing ASCII control characters and non-ASCII
	// Unicode whitespace/controls in ListenAddr before trimming spaces.
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.1.1"}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	for _, ctrlAddr := range []string{
		"127.0.0.1:9223\n",
		"\r127.0.0.1:9223",
		"\t127.0.0.1:9223",
		"\v127.0.0.1:9223",
		"\f127.0.0.1:9223",
		"\n",
		"\r\n",
		"\u0085127.0.0.1:9223",
		"\u0085",
		"\u00a0127.0.0.1:9223",
	} {
		_, err := NewServer(ServerConfig{
			ListenAddr:  ctrlAddr,
			TLSConfig:   bundle.serverTLS,
			XrayManager: xrayMgr,
		})
		require.ErrorIs(t, err, ErrInvalidServerConfig, "NewServer(ListenAddr=%q)", ctrlAddr)
		require.ErrorIs(t, err, ErrInvalidListenAddr, "NewServer(ListenAddr=%q)", ctrlAddr)
	}
}

func TestServerWildcardBindLiveMTLS(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.1.1"}
	stateDir := filepath.Join(t.TempDir(), "state")
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "0.0.0.0:0")
	require.NoError(t, err)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)

	srv, err := NewServer(ServerConfig{
		ListenAddr:  "0.0.0.0:" + port,
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-errCh)
	})

	client, err := proto.NewAgentClient("https://127.0.0.1:"+port, bundle.clientTLS, 3*time.Second)
	require.NoError(t, err)
	health, err := client.Health(context.Background())
	require.NoError(t, err)
	assert.True(t, health.XrayRunning)
	assert.Equal(t, "node", health.Role)
}

func TestServerMTLSAllEndpointsAndSecurity(t *testing.T) {
	bundle := makeTestPKIBundle(t)

	runner := &mockXrayRunner{running: true, version: "25.1.1"}
	stateDir := filepath.Join(t.TempDir(), "state")
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	// Accept wildcard and public bind addresses on mTLS-protected NewServer, while rejecting malformed/link-local/hostname binds.
	for _, okAddr := range []string{"0.0.0.0:9223", "[::]:9223", ":9223", "203.0.113.10:9223"} {
		_, err = NewServer(ServerConfig{
			ListenAddr:  okAddr,
			TLSConfig:   bundle.serverTLS,
			XrayManager: xrayMgr,
		})
		require.NoErrorf(t, err, "expected NewServer to allow mTLS listen addr %q", okAddr)
	}

	for _, badAddr := range []string{"example.com:9223", "169.254.1.1:9223", "224.0.0.1:9223", "127.0.0.1:0"} {
		_, err = NewServer(ServerConfig{
			ListenAddr:  badAddr,
			TLSConfig:   bundle.serverTLS,
			XrayManager: xrayMgr,
		})
		require.ErrorIsf(t, err, ErrInvalidListenAddr, "expected ErrInvalidListenAddr for %q", badAddr)
	}

	// Reject TLSConfig missing client identity verification hook (CN/SAN pinning).
	unpinnedTLS := bundle.serverTLS.Clone()
	unpinnedTLS.VerifyConnection = nil
	unpinnedTLS.VerifyPeerCertificate = nil
	_, err = NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		TLSConfig:   unpinnedTLS,
		XrayManager: xrayMgr,
	})
	require.ErrorIs(t, err, ErrInvalidServerConfig)

	// Universal role defaults to "node", accepts "node"|"exit"|"relay", and rejects unknown roles.
	srvNodeDefault, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	require.NoError(t, err)
	assert.Equal(t, "node", srvNodeDefault.role)

	_, err = NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "node",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	require.NoError(t, err)

	_, err = NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "invalid-role",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	})
	require.ErrorIs(t, err, ErrInvalidServerConfig)

	// Prepare fixture /proc metrics + mock gRPC + isolated SOCKS5 prober.
	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  100 0 50 850 0 0 0 0\n",
		"MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n",
		"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
		"0.25 0.15 0.10 1/80 123\n",
		"3600.0 7000.0\n",
	)
	now := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 10 << 30, 50 << 30, nil
		},
	})
	mockGRPC := &mockGRPCClient{
		traffic: []proto.UserTrafficDelta{
			{Email: "alice@example.com", UplinkBytes: 1234, DownlinkBytes: 5678},
		},
	}

	probeTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("198.51.100.77\n"))
	}))
	t.Cleanup(probeTarget.Close)

	prober, err := NewProber(ProberConfig{
		Launcher:            &socksProbeLauncher{},
		DefaultProbeURL:     probeTarget.URL,
		TempBaseDir:         t.TempDir(),
		AllowPrivateTargets: true,
	})
	require.NoError(t, err)

	srv, err := NewServer(ServerConfig{
		ListenAddr:   "127.0.0.1:9223",
		Role:         "exit",
		AgentVersion: "0.2.0-test",
		TLSConfig:    bundle.serverTLS,
		XrayManager:  xrayMgr,
		GRPCClient:   mockGRPC,
		SysMetrics:   sysMetrics,
		Prober:       prober,
		Clock:        func() time.Time { return now },
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancelSrv()
		require.NoError(t, <-srvDone)
	})

	baseURL := "https://" + ln.Addr().String()
	client, err := proto.NewAgentClient(baseURL, bundle.clientTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. PUT /agent/v1/xray/config
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)
	applyResp, err := client.ApplyConfig(ctx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
	})
	require.NoError(t, err)
	assert.True(t, applyResp.Applied)
	assert.Equal(t, hash1, applyResp.ConfigHash)

	// 2. GET /agent/v1/health
	health, err := client.Health(ctx)
	require.NoError(t, err)
	assert.Equal(t, "0.2.0-test", health.AgentVersion)
	assert.True(t, health.XrayRunning)
	assert.Equal(t, hash1, health.ConfigHash)
	assert.Equal(t, "exit", health.Role)
	assert.Len(t, health.ActiveInbounds, 2)

	// 3. GET /agent/v1/metrics (AgentClient negotiates stateless cumulative traffic mode)
	metricsResp, err := client.Metrics(ctx)
	require.NoError(t, err)
	assert.Equal(t, now.Unix(), metricsResp.Timestamp)
	assert.Equal(t, uint64(4096), metricsResp.System.NetRxBytes)
	assert.Equal(t, proto.TrafficAccountingModeCumulative, metricsResp.TrafficAccountingMode)
	assert.Empty(t, metricsResp.UserTraffic)
	assert.Len(t, metricsResp.UserTrafficTotals, 1)

	mockGRPC.mu.Lock()
	usedReset := mockGRPC.lastQueryReset
	mockGRPC.mu.Unlock()
	assert.False(t, usedReset, "handleMetrics must query Xray with reset=false")

	// 4. POST /agent/v1/xray/users/sync (alice already loaded from cfg1 -> unchanged, bob added)
	syncResp, err := client.SyncUsers(ctx, &proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag: "direct-v4",
			Users: []proto.XrayUser{
				{UUID: "00000000-0000-4000-8000-000000000001", Email: "alice@example.com"},
				{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"},
			},
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, syncResp.Unchanged)
	assert.Equal(t, 1, syncResp.Added)
	assert.Equal(t, 0, syncResp.Removed)

	// Protected transit-v4 rejected with HTTP 400.
	_, err = client.SyncUsers(ctx, &proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "transit-v4", Users: []proto.XrayUser{}}},
	})
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "protected_inbound", apiErr.Code)

	// 5. POST /agent/v1/probe/upstream
	probeResp, err := client.ProbeUpstream(ctx, &proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
		ProbeURL:     probeTarget.URL,
		TimeoutSec:   5,
	})
	require.NoError(t, err)
	assert.True(t, probeResp.OK)
	assert.Equal(t, "198.51.100.77", probeResp.EgressIP)
	assert.Equal(t, http.StatusOK, probeResp.StatusCode)

	// 6. POST /agent/v1/xray/restart
	restartResp, err := client.RestartXray(ctx)
	require.NoError(t, err)
	assert.True(t, restartResp.Restarted)
	assert.Equal(t, "25.1.1", restartResp.XrayVersion)

	// 6b. GET /agent/v1/hostinfo over mTLS
	hostInfoResp, err := client.GetHostInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, now.Unix(), hostInfoResp.Timestamp)
	assert.NotEmpty(t, hostInfoResp.Hostname)
	assert.NotEmpty(t, hostInfoResp.OS)
	assert.NotEmpty(t, hostInfoResp.Arch)
	assert.NotNil(t, hostInfoResp.Disks)
	assert.NotNil(t, hostInfoResp.Interfaces)

	// 7. mTLS negative tests: wrong CN, untrusted CA, missing client cert, TLS 1.2 downgrade.
	badWrongCN, err := proto.NewAgentClient(baseURL, bundle.wrongCNTLS, 3*time.Second)
	require.NoError(t, err)
	defer badWrongCN.CloseIdleConnections()
	_, err = badWrongCN.Health(ctx)
	require.Error(t, err, "expected wrong client CN to be rejected")

	badCA, err := proto.NewAgentClient(baseURL, bundle.otherCATLS, 3*time.Second)
	require.NoError(t, err)
	defer badCA.CloseIdleConnections()
	_, err = badCA.Health(ctx)
	require.Error(t, err, "expected untrusted CA client cert to be rejected")

	// Missing client certificate.
	noCertTLS := bundle.clientTLS.Clone()
	noCertTLS.Certificates = nil
	noCertHTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: noCertTLS},
		Timeout:   3 * time.Second,
	}
	defer noCertHTTP.CloseIdleConnections()
	noCertResp, err := noCertHTTP.Get(baseURL + proto.PathHealth)
	if noCertResp != nil {
		_ = noCertResp.Body.Close()
	}
	require.Error(t, err, "expected client without cert to be rejected")

	// TLS 1.2 max version must fail TLS 1.3 handshake.
	tls12Cfg := bundle.clientTLS.Clone()
	tls12Cfg.MinVersion = tls.VersionTLS12
	tls12Cfg.MaxVersion = tls.VersionTLS12
	tls12HTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: tls12Cfg},
		Timeout:   3 * time.Second,
	}
	defer tls12HTTP.CloseIdleConnections()
	tls12Resp, err := tls12HTTP.Get(baseURL + proto.PathHealth)
	if tls12Resp != nil {
		_ = tls12Resp.Body.Close()
	}
	require.Error(t, err, "expected TLS 1.2 client to be rejected by TLS 1.3 server")

	// 8. Unknown JSON field, wrong method, and unknown route return sanitized JSON ErrorResponse.
	rawHTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: bundle.clientTLS.Clone()},
		Timeout:   3 * time.Second,
	}
	defer rawHTTP.CloseIdleConnections()

	reqUnknownField, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+proto.PathXrayUsersSync, strings.NewReader(`{"inbounds":[],"extra_evil":true}`))
	require.NoError(t, err)
	respBad, err := rawHTTP.Do(reqUnknownField)
	require.NoError(t, err)
	var env proto.ErrorResponse
	require.NoError(t, proto.DecodeStrict(respBad.Body, &env, 4096))
	_ = respBad.Body.Close()
	assert.Equal(t, http.StatusBadRequest, respBad.StatusCode)
	assert.Equal(t, "bad_request", env.Code)

	reqWrongMethod, err := http.NewRequestWithContext(ctx, http.MethodDelete, baseURL+proto.PathHealth, nil)
	require.NoError(t, err)
	resp405, err := rawHTTP.Do(reqWrongMethod)
	require.NoError(t, err)
	_ = resp405.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp405.StatusCode)

	reqHostInfoWrongMethod, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+proto.PathHostInfo, nil)
	require.NoError(t, err)
	respHostInfo405, err := rawHTTP.Do(reqHostInfoWrongMethod)
	require.NoError(t, err)
	_ = respHostInfo405.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, respHostInfo405.StatusCode)
	assert.Equal(t, http.MethodGet, respHostInfo405.Header.Get("Allow"))

	reqHostInfoHeaders, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+proto.PathHostInfo, nil)
	require.NoError(t, err)
	respHostInfoOK, err := rawHTTP.Do(reqHostInfoHeaders)
	require.NoError(t, err)
	_ = respHostInfoOK.Body.Close()
	assert.Equal(t, http.StatusOK, respHostInfoOK.StatusCode)
	assert.Equal(t, "no-store", respHostInfoOK.Header.Get("Cache-Control"))
	assert.Equal(t, "nosniff", respHostInfoOK.Header.Get("X-Content-Type-Options"))

	resp404, err := rawHTTP.Get(baseURL + "/agent/v1/does-not-exist")
	require.NoError(t, err)
	_ = resp404.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp404.StatusCode)

	// 9. Concurrent mTLS requests under -race.
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, herr := client.Health(ctx); herr != nil {
				t.Errorf("concurrent Health: %v", herr)
			}
			if _, merr := client.Metrics(ctx); merr != nil {
				t.Errorf("concurrent Metrics: %v", merr)
			}
			if _, hierr := client.GetHostInfo(ctx); hierr != nil {
				t.Errorf("concurrent GetHostInfo: %v", hierr)
			}
		}()
	}
	wg.Wait()
}

func TestSanitizeTextRedactsSecretsAndStackTraces(t *testing.T) {
	pemMarker := "-----BEGIN " + "PRIVATE KEY-----"
	gotPEM := SanitizeText("failed to read "+pemMarker+" secret", 100)
	assert.Equal(t, "failed to read [redacted]", gotPEM)
	assert.NotContains(t, gotPEM, "PRIVATE KEY")
	assert.NotContains(t, gotPEM, "secret")
	assert.Equal(t, "[redacted]", SanitizeText("goroutine 1 [running]:\n\t/src/main.go:42", 100))
	assert.Equal(t, "hello world", SanitizeText("  hello\r\n\tworld   ", 100))
	assert.Len(t, SanitizeText(string(bytes.Repeat([]byte("a"), 300)), 50), 50)
}

type failingResponseWriter struct {
	header http.Header
	status int
}

func (w *failingResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingResponseWriter) WriteHeader(code int) {
	w.status = code
}

func (w *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("simulated client disconnect")
}

type inspectableMockXrayRunner struct {
	mockXrayRunner
	instanceID string
}

func (r *inspectableMockXrayRunner) InstanceID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.instanceID, nil
}

func (r *inspectableMockXrayRunner) SetInstanceID(id string) {
	r.mu.Lock()
	r.instanceID = id
	r.mu.Unlock()
}

func TestServerMetricsMonotonicDeltaErrorAndFailedWrite(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)

	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  100 0 50 850 0 0 0 0\n",
		"MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n",
		"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
		"0.25 0.15 0.10 1/80 123\n",
		"3600.0 7000.0\n",
	)
	sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 10 << 30, 50 << 30, nil
		},
	})

	runner := &inspectableMockXrayRunner{
		mockXrayRunner: mockXrayRunner{running: true, version: "25.2.0"},
		instanceID:     "inv-1:100:10",
	}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &mockGRPCClient{
		traffic: []proto.UserTrafficDelta{
			{Email: "alice@example.com", UplinkBytes: 1000, DownlinkBytes: 2000},
		},
	}

	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "exit",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		GRPCClient:  mockGRPC,
		SysMetrics:  sysMetrics,
		Clock:       func() time.Time { return now },
	})
	require.NoError(t, err)

	getMetrics := func() (*httptest.ResponseRecorder, proto.MetricsResponse) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		var resp proto.MetricsResponse
		if rec.Code == http.StatusOK {
			require.NoError(t, proto.DecodeStrict(rec.Body, &resp, 64<<10))
		}
		return rec, resp
	}

	// 1. Poll #1 delivers initial counters with reset=false.
	rec, resp := getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(1000), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(2000), resp.UserTraffic[0].DownlinkBytes)
	assert.False(t, mockGRPC.lastQueryReset)

	// 2. Poll #2 with unchanged cumulative counters emits empty deltas.
	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, resp.UserTraffic)

	// 3. Failed HTTP write MUST NOT advance baseline; next healthy poll receives undelivered bytes.
	mockGRPC.mu.Lock()
	mockGRPC.traffic = []proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1600, DownlinkBytes: 3100},
	}
	mockGRPC.mu.Unlock()
	failWriter := &failingResponseWriter{}
	srv.Handler().ServeHTTP(failWriter, httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil))

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(600), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(1100), resp.UserTraffic[0].DownlinkBytes)

	// 4. QueryUserTraffic failure STILL returns HTTP 200 OK with real host SystemMetrics,
	// empty UserTraffic, sanitized TrafficError, and preserves traffic baseline (Issue #176).
	mockGRPC.mu.Lock()
	mockGRPC.trafficErr = errors.New("dial tcp 127.0.0.1:10085: connection refused")
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.Equal(t, uint64(4096), resp.System.NetRxBytes)
	assert.NotZero(t, resp.System.MemTotalBytes)
	assert.Empty(t, resp.UserTraffic)
	assert.NotEmpty(t, resp.TrafficError)
	assert.Contains(t, resp.TrafficError, "failed to query live user traffic stats")

	// 5. Recovery after gRPC error delivers all bytes accumulated since last successful commit.
	mockGRPC.mu.Lock()
	mockGRPC.trafficErr = nil
	mockGRPC.traffic = []proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1900, DownlinkBytes: 3500},
	}
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(300), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(400), resp.UserTraffic[0].DownlinkBytes)

	// 6. External Xray restart (cur < prev) starts a fresh epoch without losing bytes.
	mockGRPC.mu.Lock()
	mockGRPC.traffic = []proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 250, DownlinkBytes: 700},
	}
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(250), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(700), resp.UserTraffic[0].DownlinkBytes)

	// 7. External Xray restart detected via InstanceID change resets baseline even if cur >= prev!
	runner.SetInstanceID("inv-2:200:20")
	mockGRPC.mu.Lock()
	mockGRPC.traffic = []proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 400, DownlinkBytes: 900},
	}
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(400), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(900), resp.UserTraffic[0].DownlinkBytes)

	// 8. When GRPCClient is nil, /metrics still succeeds with HTTP 200 and empty UserTraffic.
	nilGRPCSrv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "relay",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		SysMetrics:  sysMetrics,
		Clock:       func() time.Time { return now },
	})
	require.NoError(t, err)
	nilRec := httptest.NewRecorder()
	nilGRPCSrv.Handler().ServeHTTP(nilRec, httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil))
	require.Equal(t, http.StatusOK, nilRec.Code)
	var nilResp proto.MetricsResponse
	require.NoError(t, proto.DecodeStrict(nilRec.Body, &nilResp, 64<<10))
	assert.Empty(t, nilResp.UserTraffic)
}

func TestServerMetricsStoppedXrayAndNoRestartPreservesTrafficBaseline(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

	procDir := t.TempDir()
	writeProcFixtures(
		t,
		procDir,
		"cpu  200 0 100 700 0 0 0 0\n",
		"MemTotal: 4096000 kB\nMemAvailable: 1024000 kB\n",
		"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
		"0.75 0.50 0.25 1/80 123\n",
		"3600.0 7000.0\n",
	)
	sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
		ProcRoot: procDir,
		Clock:    func() time.Time { return now },
		DiskStatFunc: func(string) (uint64, uint64, error) {
			return 20 << 30, 100 << 30, nil
		},
	})

	runner := &inspectableMockXrayRunner{
		mockXrayRunner: mockXrayRunner{running: true, version: "25.2.0"},
		instanceID:     "inv-1:100:10",
	}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &mockGRPCClient{
		traffic: []proto.UserTrafficDelta{
			{Email: "alice@example.com", UplinkBytes: 1000, DownlinkBytes: 2000},
		},
	}

	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "exit",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		GRPCClient:  mockGRPC,
		SysMetrics:  sysMetrics,
		Clock:       func() time.Time { return now },
	})
	require.NoError(t, err)

	getMetrics := func() (*httptest.ResponseRecorder, proto.MetricsResponse) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, proto.PathMetrics, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		var resp proto.MetricsResponse
		if rec.Code == http.StatusOK {
			require.NoError(t, proto.DecodeStrict(rec.Body, &resp, 64<<10))
		}
		return rec, resp
	}

	// 1. Seed initial config and record initial traffic baseline.
	cfg1 := sampleConfigV1()
	applyReq1, err := json.Marshal(proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: sha256Hex(cfg1),
	})
	require.NoError(t, err)
	recApply1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recApply1, httptest.NewRequest(http.MethodPut, proto.PathXrayConfig, bytes.NewReader(applyReq1)))
	require.Equal(t, http.StatusOK, recApply1.Code, "body=%s", recApply1.Body.String())

	rec, resp := getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(1000), resp.UserTraffic[0].UplinkBytes)

	// 2. ApplyConfig with NoRestart: true MUST NOT restart Xray and MUST NOT reset trafficTracker!
	runner.mu.Lock()
	restartsBefore := runner.restartCalls
	runner.mu.Unlock()

	cfg2 := sampleConfigV2()
	applyReq2, err := json.Marshal(proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: sha256Hex(cfg2),
		NoRestart:    true,
	})
	require.NoError(t, err)
	recApply2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recApply2, httptest.NewRequest(http.MethodPut, proto.PathXrayConfig, bytes.NewReader(applyReq2)))
	require.Equal(t, http.StatusOK, recApply2.Code, "body=%s", recApply2.Body.String())
	var applyResp2 proto.ApplyConfigResponse
	require.NoError(t, proto.DecodeStrict(recApply2.Body, &applyResp2, 64<<10))
	assert.True(t, applyResp2.Applied)
	assert.Equal(t, sha256Hex(cfg2), applyResp2.ConfigHash)

	runner.mu.Lock()
	restartsAfter := runner.restartCalls
	runner.mu.Unlock()
	assert.Equal(t, restartsBefore, restartsAfter, "NoRestart apply must not restart Xray")

	// Cumulative counters advance by +250/+300; because trafficTracker was NOT reset, delta must be exact (250, 300), not (1250, 2300)!
	mockGRPC.mu.Lock()
	mockGRPC.traffic = []proto.UserTrafficDelta{
		{Email: "alice@example.com", UplinkBytes: 1250, DownlinkBytes: 2300},
	}
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, resp.UserTraffic, 1)
	assert.Equal(t, int64(250), resp.UserTraffic[0].UplinkBytes)
	assert.Equal(t, int64(300), resp.UserTraffic[0].DownlinkBytes)

	// 3. When Xray is stopped (!XrayRunning), /metrics skips gRPC entirely and returns 200 OK with real host telemetry.
	runner.mu.Lock()
	runner.running = false
	runner.mu.Unlock()
	mockGRPC.mu.Lock()
	mockGRPC.trafficErr = errors.New("dial tcp 127.0.0.1:10085: connection refused")
	callsBeforeStopped := mockGRPC.queryCalls
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.NotZero(t, resp.System.MemTotalBytes)
	assert.NotZero(t, resp.System.MemUsedBytes)
	assert.Positive(t, resp.System.DiskUsedPct)
	assert.InDelta(t, 0.75, resp.System.Load1, 1e-9)
	assert.Empty(t, resp.UserTraffic)

	mockGRPC.mu.Lock()
	callsAfterStopped := mockGRPC.queryCalls
	mockGRPC.mu.Unlock()
	assert.Equal(t, callsBeforeStopped, callsAfterStopped, "stopped Xray /metrics must skip gRPC call")

	// 4. When Xray IS running and gRPC still fails, /metrics returns 200 OK with real host metrics,
	// empty UserTraffic, and sanitized TrafficError (host metrics decoupled from core health, Issue #176).
	runner.mu.Lock()
	runner.running = true
	runner.mu.Unlock()
	mockGRPC.mu.Lock()
	mockGRPC.trafficErr = errors.New("rpc failed: -----BEGIN " + "PRIVATE KEY----- secret")
	mockGRPC.mu.Unlock()

	rec, resp = getMetrics()
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	assert.NotZero(t, resp.System.MemTotalBytes)
	assert.InDelta(t, 0.75, resp.System.Load1, 1e-9)
	assert.Empty(t, resp.UserTraffic)
	assert.Contains(t, resp.TrafficError, "rpc failed:")
	assert.Contains(t, resp.TrafficError, "[redacted]")
	assert.NotContains(t, resp.TrafficError, "secret")
	assert.NotContains(t, rec.Body.String(), "PRIVATE KEY")
}

type failingHostInfoCollector struct {
	err error
}

func (f failingHostInfoCollector) Collect(context.Context) (proto.HostInfoResponse, error) {
	return proto.HostInfoResponse{}, f.err
}

func TestServerHostInfoSanitizedError(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	runner := &mockXrayRunner{running: true, version: "25.2.0"}
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	sensitiveMarker := "-----BEGIN " + "PRIVATE KEY-----"
	var logBuf bytes.Buffer
	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		HostInfo:    failingHostInfoCollector{err: errors.New("read /etc/secret " + sensitiveMarker)},
		ErrorLog:    log.New(&logBuf, "", 0),
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, proto.PathHostInfo, nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	var env proto.ErrorResponse
	require.NoError(t, proto.DecodeStrict(rec.Body, &env, 4096))
	assert.Equal(t, "hostinfo_error", env.Code)
	assert.Equal(t, "failed to collect host info", env.Error)
	assert.NotContains(t, rec.Body.String(), "PRIVATE KEY")
	assert.NotContains(t, rec.Body.String(), "/etc/secret")
	assert.NotContains(t, logBuf.String(), "PRIVATE KEY")
}

type blockingRestartRunner struct {
	mockXrayRunner
	restartEntered chan struct{}
	releaseRestart chan struct{}
	enteredOnce    sync.Once
}

func (b *blockingRestartRunner) Restart(ctx context.Context) error {
	b.enteredOnce.Do(func() {
		close(b.restartEntered)
	})
	select {
	case <-b.releaseRestart:
	case <-ctx.Done():
		return ctx.Err()
	}
	return b.mockXrayRunner.Restart(ctx)
}

func TestServerSyncUsersSerializesWithApplyConfig(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	runner := &blockingRestartRunner{
		mockXrayRunner: mockXrayRunner{running: true, version: "25.2.0"},
		restartEntered: make(chan struct{}),
		releaseRestart: make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-runner.releaseRestart:
		default:
			close(runner.releaseRestart)
		}
	})

	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	mockGRPC := &mockGRPCClient{}
	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
		GRPCClient:  mockGRPC,
	})
	require.NoError(t, err)

	cfg2 := sampleConfigV2()
	applyBody, err := json.Marshal(proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg2),
		ExpectedHash: sha256Hex(cfg2),
	})
	require.NoError(t, err)

	applyDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, proto.PathXrayConfig, bytes.NewReader(applyBody))
		srv.Handler().ServeHTTP(rec, req)
		applyDone <- rec
	}()

	select {
	case <-runner.restartEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ApplyConfig to enter Restart")
	}

	// Send SyncUsers matching cfg2's bob while ApplyConfig is still blocked inside Restart.
	syncBody, err := json.Marshal(proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{
			Tag: "direct-v4",
			Users: []proto.XrayUser{
				{UUID: "00000000-0000-4000-8000-000000000002", Email: "bob@example.com"},
			},
		}},
	})
	require.NoError(t, err)

	syncDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, proto.PathXrayUsersSync, bytes.NewReader(syncBody))
		srv.Handler().ServeHTTP(rec, req)
		syncDone <- rec
	}()

	// SyncUsers MUST remain blocked on XrayManager's lifecycle lock while Restart is active.
	select {
	case <-syncDone:
		t.Fatal("handleSyncUsers completed while ApplyConfig Restart was still in progress")
	case <-time.After(40 * time.Millisecond):
	}
	mockGRPC.mu.Lock()
	assert.Empty(t, mockGRPC.added, "no AddUser RPC may race during ApplyConfig Restart")
	assert.Empty(t, mockGRPC.removed, "no RemoveUser RPC may race during ApplyConfig Restart")
	mockGRPC.mu.Unlock()

	// Release ApplyConfig: it finishes, resets UserSyncer to cfg2 ([bob]), and then SyncUsers runs as a no-op (Unchanged=1).
	close(runner.releaseRestart)

	applyRec := <-applyDone
	require.Equal(t, http.StatusOK, applyRec.Code, applyRec.Body.String())

	syncRec := <-syncDone
	require.Equal(t, http.StatusOK, syncRec.Code, syncRec.Body.String())
	var syncResp proto.SyncUsersResponse
	require.NoError(t, proto.DecodeStrict(syncRec.Body, &syncResp, 4096))
	assert.Equal(t, 1, syncResp.Unchanged, "SyncUsers must see the post-ApplyConfig user baseline")
	assert.Equal(t, 0, syncResp.Added)
	assert.Equal(t, 0, syncResp.Removed)
	assert.Empty(t, syncResp.Errors)
}

func TestServerMultiCoreXrayAndHAProxyEndpoints(t *testing.T) {
	bundle := makeTestPKIBundle(t)
	now := time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC)

	t.Run("Xray core endpoints and HealthResponse rolling-upgrade fields", func(t *testing.T) {
		runner := &mockXrayRunner{running: true, version: "25.4.0"}
		xrayMgr, err := NewXrayManager(XrayManagerConfig{
			ConfigPath:          filepath.Join(t.TempDir(), "state", "config.json"),
			Runner:              runner,
			HealthCheckAttempts: 1,
			HealthCheckInterval: time.Millisecond,
		})
		require.NoError(t, err)

		srv, err := NewServer(ServerConfig{
			ListenAddr:  "127.0.0.1:9223",
			Role:        "node",
			TLSConfig:   bundle.serverTLS,
			CoreManager: xrayMgr,
			Clock:       func() time.Time { return now },
		})
		require.NoError(t, err)

		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ctx, ln) }()
		t.Cleanup(func() {
			cancel()
			require.NoError(t, <-done)
		})

		client, err := proto.NewAgentClient("https://"+ln.Addr().String(), bundle.clientTLS, 5*time.Second)
		require.NoError(t, err)
		defer client.CloseIdleConnections()

		cfg1 := sampleConfigV1()
		hash1 := sha256Hex(cfg1)

		valResp, err := client.ValidateCoreConfig(ctx, &proto.ValidateCoreConfigRequest{
			CoreType: CoreTypeXray,
			Config:   string(cfg1),
		})
		require.NoError(t, err)
		assert.True(t, valResp.Valid)
		assert.Equal(t, CoreTypeXray, valResp.CoreType)

		applyResp, err := client.ApplyCoreConfig(ctx, &proto.ApplyCoreConfigRequest{
			CoreType:     CoreTypeXray,
			Config:       string(cfg1),
			ExpectedHash: hash1,
		})
		require.NoError(t, err)
		assert.True(t, applyResp.Applied)
		assert.Equal(t, hash1, applyResp.ConfigHash)

		getResp, err := client.GetCoreConfig(ctx)
		require.NoError(t, err)
		assert.Equal(t, CoreTypeXray, getResp.CoreType)
		assert.Equal(t, string(cfg1), getResp.Config)
		assert.Equal(t, hash1, getResp.ConfigHash)

		health, err := client.Health(ctx)
		require.NoError(t, err)
		assert.Equal(t, CoreTypeXray, health.CoreType)
		assert.Equal(t, "25.4.0", health.CoreVersion)
		assert.True(t, health.CoreRunning)
		assert.Equal(t, "25.4.0", health.XrayVersion)
		assert.True(t, health.XrayRunning)
		require.NotNil(t, health.Capabilities)
		assert.True(t, health.Capabilities.SupportsClientTermination)
		assert.True(t, health.Capabilities.SupportsLiveUserSync)

		restartResp, err := client.RestartCore(ctx, &proto.RestartCoreRequest{})
		require.NoError(t, err)
		assert.True(t, restartResp.Restarted)
		assert.False(t, restartResp.Reloaded)

		// Unsupported method on /agent/v1/core/config returns 405 with Allow: GET, PUT.
		rawHTTP := &http.Client{
			Transport: &http.Transport{TLSClientConfig: bundle.clientTLS.Clone()},
			Timeout:   3 * time.Second,
		}
		defer rawHTTP.CloseIdleConnections()
		req405, err := http.NewRequestWithContext(ctx, http.MethodDelete, "https://"+ln.Addr().String()+proto.PathCoreConfig, nil)
		require.NoError(t, err)
		resp405, err := rawHTTP.Do(req405)
		require.NoError(t, err)
		_ = resp405.Body.Close()
		assert.Equal(t, http.StatusMethodNotAllowed, resp405.StatusCode)
		assert.Equal(t, "GET, PUT", resp405.Header.Get("Allow"))
	})

	t.Run("HAProxy core endpoints and 409 Conflict on legacy /agent/v1/xray/* routes", func(t *testing.T) {
		procDir := t.TempDir()
		writeProcFixtures(
			t,
			procDir,
			"cpu  100 0 50 850 0 0 0 0\n",
			"MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n",
			"h1\nh2\neth0: 4096 10 0 0 0 0 0 0 8192 10 0 0 0 0 0 0\n",
			"0.25 0.15 0.10 1/80 123\n",
			"3600.0 7000.0\n",
		)
		sysMetrics := NewSysMetricsCollector(SysMetricsConfig{
			ProcRoot: procDir,
			Clock:    func() time.Time { return now },
			DiskStatFunc: func(string) (uint64, uint64, error) {
				return 10 << 30, 50 << 30, nil
			},
		})

		base := t.TempDir()
		hpRunner := &mockHAProxyRunner{running: true, version: "2.8.10", instanceID: "hp-1:100:1"}
		hpMgr, err := NewHAProxyManager(HAProxyManagerConfig{
			ConfigPath:          filepath.Join(base, "haproxy", "haproxy.cfg"),
			TempBaseDir:         base,
			Runner:              hpRunner,
			HealthCheckAttempts: 1,
			HealthCheckInterval: time.Millisecond,
		})
		require.NoError(t, err)

		srv, err := NewServer(ServerConfig{
			ListenAddr:  "127.0.0.1:9223",
			Role:        "node",
			TLSConfig:   bundle.serverTLS,
			CoreManager: hpMgr,
			SysMetrics:  sysMetrics,
			Clock:       func() time.Time { return now },
		})
		require.NoError(t, err)

		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ctx, ln) }()
		t.Cleanup(func() {
			cancel()
			require.NoError(t, <-done)
		})

		client, err := proto.NewAgentClient("https://"+ln.Addr().String(), bundle.clientTLS, 5*time.Second)
		require.NoError(t, err)
		defer client.CloseIdleConnections()

		cfg1 := sampleHAProxyConfigV1()
		hash1 := sha256Hex(cfg1)

		valResp, err := client.ValidateCoreConfig(ctx, &proto.ValidateCoreConfigRequest{
			CoreType: CoreTypeHAProxy,
			Config:   string(cfg1),
		})
		require.NoError(t, err)
		assert.True(t, valResp.Valid)
		assert.Equal(t, CoreTypeHAProxy, valResp.CoreType)

		applyResp, err := client.ApplyCoreConfig(ctx, &proto.ApplyCoreConfigRequest{
			CoreType:     CoreTypeHAProxy,
			Config:       string(cfg1),
			ExpectedHash: hash1,
		})
		require.NoError(t, err)
		assert.True(t, applyResp.Applied)
		assert.Equal(t, hash1, applyResp.ConfigHash)
		assert.Equal(t, 1, hpRunner.reloadCalls)

		getResp, err := client.GetCoreConfig(ctx)
		require.NoError(t, err)
		assert.Equal(t, CoreTypeHAProxy, getResp.CoreType)
		assert.Equal(t, string(cfg1), getResp.Config)
		assert.Equal(t, []string{"sni_443"}, getResp.ActiveInbounds)

		health, err := client.Health(ctx)
		require.NoError(t, err)
		assert.Equal(t, CoreTypeHAProxy, health.CoreType)
		assert.Equal(t, "2.8.10", health.CoreVersion)
		assert.True(t, health.CoreRunning)
		assert.Empty(t, health.XrayVersion)
		assert.False(t, health.XrayRunning)
		require.NotNil(t, health.Capabilities)
		assert.True(t, health.Capabilities.SupportsL4Passthrough)
		assert.True(t, health.Capabilities.SupportsGracefulReload)
		assert.False(t, health.Capabilities.SupportsLiveUserSync)

		metricsResp, err := client.Metrics(ctx)
		require.NoError(t, err)
		assert.Empty(t, metricsResp.UserTraffic)
		assert.Equal(t, uint64(4096), metricsResp.System.NetRxBytes)

		restartResp, err := client.RestartCore(ctx, &proto.RestartCoreRequest{GracefulReload: true})
		require.NoError(t, err)
		assert.True(t, restartResp.Restarted)
		assert.True(t, restartResp.Reloaded)

		// Empty body on POST /agent/v1/core/restart succeeds cleanly.
		rawHTTP := &http.Client{
			Transport: &http.Transport{TLSClientConfig: bundle.clientTLS.Clone()},
			Timeout:   3 * time.Second,
		}
		defer rawHTTP.CloseIdleConnections()
		reqEmptyRestart, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+ln.Addr().String()+proto.PathCoreRestart, nil)
		require.NoError(t, err)
		respEmptyRestart, err := rawHTTP.Do(reqEmptyRestart)
		require.NoError(t, err)
		var emptyRestartEnv proto.RestartCoreResponse
		require.NoError(t, proto.DecodeStrict(respEmptyRestart.Body, &emptyRestartEnv, 4096))
		_ = respEmptyRestart.Body.Close()
		assert.Equal(t, http.StatusOK, respEmptyRestart.StatusCode)
		assert.True(t, emptyRestartEnv.Restarted)

		// Mismatched core_type on /agent/v1/core/* returns 409 Conflict.
		_, err = client.ValidateCoreConfig(ctx, &proto.ValidateCoreConfigRequest{
			CoreType: CoreTypeXray,
			Config:   string(cfg1),
		})
		var apiErr *proto.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
		assert.Equal(t, "core_type_mismatch", apiErr.Code)

		// All legacy /agent/v1/xray/* routes return 409 Conflict on haproxy nodes.
		_, err = client.ApplyConfig(ctx, &proto.ApplyConfigRequest{
			ConfigJSON:   json.RawMessage(sampleConfigV1()),
			ExpectedHash: sha256Hex(sampleConfigV1()),
		})
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
		assert.Equal(t, "core_type_mismatch", apiErr.Code)

		_, err = client.SyncUsers(ctx, &proto.SyncUsersRequest{
			Inbounds: []proto.InboundUsers{{Tag: "direct-v4", Users: []proto.XrayUser{}}},
		})
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
		assert.Equal(t, "core_type_mismatch", apiErr.Code)

		_, err = client.RestartXray(ctx)
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
		assert.Equal(t, "core_type_mismatch", apiErr.Code)
	})
}

func TestServerHealthIncludeHostIPs(t *testing.T) {
	t.Parallel()

	collector := NewHostInfoCollector(HostInfoConfig{
		InterfacesFn: func() ([]NetInterfaceRaw, error) {
			return []NetInterfaceRaw{
				{
					Name:  "lo",
					Flags: net.FlagUp | net.FlagLoopback,
					Addrs: []net.Addr{mustTestCIDR(t, "127.0.0.1/8"), mustTestCIDR(t, "::1/128")},
				},
				{
					Name:  "docker0",
					Flags: net.FlagUp,
					Addrs: []net.Addr{mustTestCIDR(t, "203.0.113.99/24")},
				},
				{
					Name:  "eth0",
					Flags: net.FlagUp,
					Addrs: []net.Addr{
						mustTestCIDR(t, "10.250.0.10/24"),
						mustTestCIDR(t, "fe80::1/64"),
						mustTestCIDR(t, "198.51.100.10/24"),
						mustTestCIDR(t, "2001:db8::10/64"),
					},
				},
			}, nil
		},
	})

	// Ensure the platform wrapper returned by NewHostInfoCollector satisfies publicIPDetector.
	detector, ok := collector.(publicIPDetector)
	require.True(t, ok, "NewHostInfoCollector must implement publicIPDetector")
	assert.Equal(t, HostPublicIPs{IPv4: "198.51.100.10", IPv6: "2001:db8::10"}, detector.DetectPublicIPs())

	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		Role:        "node",
		CoreManager: NewNoneCoreManager(),
		HostInfo:    collector,
	})
	require.NoError(t, err)

	t.Run("with_header_returns_detected_public_ips", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
		req.Header.Set(proto.HeaderIncludeHostIPs, "1")
		rec := httptest.NewRecorder()

		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp proto.HealthResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "198.51.100.10", resp.DetectedIPv4)
		assert.Equal(t, "2001:db8::10", resp.DetectedIPv6)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		assert.Equal(t, "198.51.100.10", raw["detected_ipv4"])
		assert.Equal(t, "2001:db8::10", raw["detected_ipv6"])
	})

	t.Run("without_header_omits_detected_public_ips", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
		rec := httptest.NewRecorder()

		srv.Handler().ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp proto.HealthResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Empty(t, resp.DetectedIPv4)
		assert.Empty(t, resp.DetectedIPv6)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		assert.NotContains(t, raw, "detected_ipv4")
		assert.NotContains(t, raw, "detected_ipv6")
	})
}

func TestServerGzipLimitsUsersHashAndCloseConnections(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sb")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	sbRunner := &singboxStatsTestRunner{running: true, version: "1.11.4", buildTags: SingboxBuildTags{Known: true, HasClashAPI: true}}
	sbMgr, err := NewSingboxManager(SingboxManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		LastGoodPath:        filepath.Join(dir, "last-good.json"),
		TempBaseDir:         dir,
		Runner:              sbRunner,
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = sbMgr.Close() }()

	srv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		CoreManager: sbMgr,
	})
	require.NoError(t, err)

	// 1. Gzip-compressed >4 MiB core config is accepted on PUT /agent/v1/core/config.
	largeCfg := `{"pad":"` + strings.Repeat("z", 5<<20) + `"}`
	reqBody, err := json.Marshal(proto.ApplyCoreConfigRequest{
		CoreType:     CoreTypeSingbox,
		Config:       largeCfg,
		ExpectedHash: sha256Hex([]byte(largeCfg)),
	})
	require.NoError(t, err)
	gzBody, err := proto.EncodeGzip(reqBody)
	require.NoError(t, err)
	require.Greater(t, int64(len(reqBody)), proto.DefaultMaxBodyBytes)

	putReq := httptest.NewRequest(http.MethodPut, proto.PathCoreConfig, bytes.NewReader(gzBody))
	putReq.Header.Set("Content-Encoding", "gzip")
	putReq.Header.Set("Accept-Encoding", "gzip")
	putRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(putRec, putReq)
	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())

	// 2. Regular RPC endpoint still enforces DefaultMaxBodyBytes (4 MiB) even with gzip (zip-bomb defense).
	actReq := httptest.NewRequest(http.MethodPost, proto.PathCoreActivate, bytes.NewReader(gzBody))
	actReq.Header.Set("Content-Encoding", "gzip")
	actRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(actRec, actReq)
	assert.Equal(t, http.StatusRequestEntityTooLarge, actRec.Code)

	// 3. Unsupported Content-Encoding returns 415.
	badEncReq := httptest.NewRequest(http.MethodPost, proto.PathCoreActivate, strings.NewReader(`{"core_type":"singbox"}`))
	badEncReq.Header.Set("Content-Encoding", "br")
	badEncRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badEncRec, badEncReq)
	assert.Equal(t, http.StatusUnsupportedMediaType, badEncRec.Code)

	// 4. GET /agent/v1/core/config returns gzip when accepted and payload >= threshold.
	getReq := httptest.NewRequest(http.MethodGet, proto.PathCoreConfig, nil)
	getReq.Header.Set("Accept-Encoding", "gzip")
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	assert.Equal(t, "gzip", getRec.Header().Get("Content-Encoding"))
	var getResp proto.GetCoreConfigResponse
	require.NoError(t, proto.DecodeStrictResponse(getRec.Result(), &getResp, proto.MaxCoreConfigBodyBytes))
	assert.Len(t, getResp.Config, len(largeCfg))

	// 5. UsersHash is gated by HeaderIncludeUsersHash on Xray servers.
	xrayDir := filepath.Join(t.TempDir(), "xray")
	require.NoError(t, os.MkdirAll(xrayDir, 0o700))
	xm, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(xrayDir, "config.json"),
		LastGoodPath:        filepath.Join(xrayDir, "last-good.json"),
		TempBaseDir:         xrayDir,
		Runner:              &mockXrayRunner{running: true, version: "25.0.0"},
		GRPCClient:          &mockGRPCClient{},
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	testUsers := map[string][]proto.XrayUser{
		"client": {{UUID: "11111111-1111-4111-8111-111111111111", Email: "alice/main"}},
	}
	xm.telemetryMu.Lock()
	xm.userSyncer.ResetFromConfig(testUsers)
	xm.telemetryMu.Unlock()

	xraySrv, err := NewServer(ServerConfig{
		TunnelOnly:  true,
		CoreManager: xm,
	})
	require.NoError(t, err)

	hPlain := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(hPlain, httptest.NewRequest(http.MethodGet, proto.PathHealth, nil))
	require.Equal(t, http.StatusOK, hPlain.Code)
	var plainRaw map[string]any
	require.NoError(t, json.Unmarshal(hPlain.Body.Bytes(), &plainRaw))
	assert.NotContains(t, plainRaw, "users_hash")

	hReq := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
	hReq.Header.Set(proto.HeaderIncludeUsersHash, "1")
	hRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(hRec, hReq)
	require.Equal(t, http.StatusOK, hRec.Code)
	var hResp proto.HealthResponse
	require.NoError(t, json.Unmarshal(hRec.Body.Bytes(), &hResp))
	assert.Equal(t, proto.ComputeUsersHash([]proto.InboundUsers{{Tag: "client", Users: testUsers["client"]}}), hResp.UsersHash)

	// 6. POST /agent/v1/core/connections/close rejects empty/whitespace emails with 400 and non-singbox cores with 409.
	emptyCloseRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(emptyCloseRec, httptest.NewRequest(http.MethodPost, proto.PathCoreConnectionsClose, strings.NewReader(`{"emails":["  "]}`)))
	assert.Equal(t, http.StatusBadRequest, emptyCloseRec.Code)

	closeRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(closeRec, httptest.NewRequest(http.MethodPost, proto.PathCoreConnectionsClose, strings.NewReader(`{"emails":["alice/main"]}`)))
	assert.Equal(t, http.StatusConflict, closeRec.Code)

	// 7. POST /agent/v1/core/restart accepts empty body and gzip-encoded body via DecodeStrictHTTP.
	emptyRestartRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(emptyRestartRec, httptest.NewRequest(http.MethodPost, proto.PathCoreRestart, nil))
	assert.Equal(t, http.StatusOK, emptyRestartRec.Code)

	gzRestartBody, err := proto.EncodeGzip([]byte(`{"graceful_reload":false}`))
	require.NoError(t, err)
	gzRestartReq := httptest.NewRequest(http.MethodPost, proto.PathCoreRestart, bytes.NewReader(gzRestartBody))
	gzRestartReq.Header.Set("Content-Encoding", "gzip")
	gzRestartRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(gzRestartRec, gzRestartReq)
	assert.Equal(t, http.StatusOK, gzRestartRec.Code)

	// 8. POST /agent/v1/xray/users/sync accepts >4 MiB gzipped payload and honors Accept-Encoding: gzip.
	const bigUserCount = 45000
	users := make([]proto.XrayUser, bigUserCount)
	for i := range bigUserCount {
		users[i] = proto.XrayUser{
			UUID:  "11111111-1111-4111-8111-111111111111",
			Email: fmt.Sprintf("user-%s-%05d@example.com", strings.Repeat("a", 80), i),
		}
	}
	syncRaw, err := json.Marshal(proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "client", Users: users}},
	})
	require.NoError(t, err)
	require.Greater(t, int64(len(syncRaw)), proto.DefaultMaxBodyBytes)
	syncGz, err := proto.EncodeGzip(syncRaw)
	require.NoError(t, err)
	syncReq := httptest.NewRequest(http.MethodPost, proto.PathXrayUsersSync, bytes.NewReader(syncGz))
	syncReq.Header.Set("Content-Encoding", "gzip")
	syncReq.Header.Set("Accept-Encoding", "gzip")
	syncRec := httptest.NewRecorder()
	xraySrv.Handler().ServeHTTP(syncRec, syncReq)
	require.Equal(t, http.StatusOK, syncRec.Code, syncRec.Body.String())
	assert.Equal(t, "Accept-Encoding", syncRec.Header().Get("Vary"))
}
