package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"exit-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"exit-1.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	clientCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}
	wrongCNCert, err := pki.IssueClientCert(ca, pki.WithCommonName("unauthorized-client"))
	if err != nil {
		t.Fatalf("IssueClientCert wrong CN: %v", err)
	}
	otherCA, err := pki.InitCA(pki.WithCommonName("untrusted-ca"))
	if err != nil {
		t.Fatalf("InitCA other: %v", err)
	}
	otherClientCert, err := pki.IssueClientCert(otherCA)
	if err != nil {
		t.Fatalf("IssueClientCert other CA: %v", err)
	}

	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	if err != nil {
		t.Fatalf("ServerTLSConfig: %v", err)
	}
	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	wrongTLS, err := pki.ClientTLSConfig(ca.CertPEM, wrongCNCert.CertPEM, wrongCNCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig wrong CN: %v", err)
	}
	untrustedTLS, err := pki.ClientTLSConfig(ca.CertPEM, otherClientCert.CertPEM, otherClientCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig untrusted: %v", err)
	}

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
	}
	for _, addr := range allowed {
		if err := ValidateListenAddr(addr); err != nil {
			t.Fatalf("ValidateListenAddr(%q) expected allowed, got %v", addr, err)
		}
	}

	rejected := []string{
		"",
		":9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"203.0.113.10:9223",
		"198.51.100.5:9223",
		"[2001:db8::1]:9223",
		"169.254.1.1:9223",
		"[fe80::1]:9223",
		"100.64.0.1:9223",
		"224.0.0.1:9223",
		"localhost:9223",
		"example.com:9223",
		"127.0.0.1:0",
		"127.0.0.1:70000",
		"127.0.0.1:+9223",
		"127.0.0.1:09223",
		"127.0.0.1:-9223",
		"[::1]:09223",
		"10.250.0.1:+9223",
		"127.0.0.1",
	}
	for _, addr := range rejected {
		if err := ValidateListenAddr(addr); !errors.Is(err, ErrInvalidListenAddr) {
			t.Fatalf("ValidateListenAddr(%q) expected ErrInvalidListenAddr, got %v", addr, err)
		}
	}

	for _, badLoopback := range []string{"127.0.0.1:+10085", "127.0.0.1:010085", "127.0.0.1:-1", "[::1]:+10085"} {
		if err := ValidateLoopbackAddr(badLoopback); !errors.Is(err, ErrInvalidLoopbackAddr) {
			t.Fatalf("ValidateLoopbackAddr(%q) expected ErrInvalidLoopbackAddr, got %v", badLoopback, err)
		}
	}
}

func TestServerMTLSAllEndpointsAndSecurity(t *testing.T) {
	bundle := makeTestPKIBundle(t)

	// Reject public bind address on NewServer.
	runner := &mockXrayRunner{running: true, version: "25.1.1"}
	stateDir := filepath.Join(t.TempDir(), "state")
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              runner,
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewXrayManager: %v", err)
	}
	if _, err := NewServer(ServerConfig{
		ListenAddr:  "0.0.0.0:9223",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	}); !errors.Is(err, ErrInvalidListenAddr) {
		t.Fatalf("expected ErrInvalidListenAddr for 0.0.0.0, got %v", err)
	}
	if _, err := NewServer(ServerConfig{
		ListenAddr:  "203.0.113.10:9223",
		TLSConfig:   bundle.serverTLS,
		XrayManager: xrayMgr,
	}); !errors.Is(err, ErrInvalidListenAddr) {
		t.Fatalf("expected ErrInvalidListenAddr for public IP, got %v", err)
	}

	// Reject TLSConfig missing client identity verification hook (CN/SAN pinning).
	unpinnedTLS := bundle.serverTLS.Clone()
	unpinnedTLS.VerifyConnection = nil
	unpinnedTLS.VerifyPeerCertificate = nil
	if _, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		TLSConfig:   unpinnedTLS,
		XrayManager: xrayMgr,
	}); !errors.Is(err, ErrInvalidServerConfig) {
		t.Fatalf("expected ErrInvalidServerConfig when VerifyConnection and VerifyPeerCertificate are nil, got %v", err)
	}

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

	probeTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	if err != nil {
		t.Fatalf("NewProber: %v", err)
	}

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
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- srv.Serve(srvCtx, ln)
	}()
	t.Cleanup(func() {
		cancelSrv()
		if serr := <-srvDone; serr != nil {
			t.Errorf("Server.Serve returned error: %v", serr)
		}
	})

	baseURL := "https://" + ln.Addr().String()
	client, err := proto.NewAgentClient(baseURL, bundle.clientTLS, 5*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient: %v", err)
	}
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. PUT /agent/v1/xray/config
	cfg1 := sampleConfigV1()
	hash1 := sha256Hex(cfg1)
	applyResp, err := client.ApplyConfig(ctx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(cfg1),
		ExpectedHash: hash1,
	})
	if err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if !applyResp.Applied || applyResp.ConfigHash != hash1 {
		t.Fatalf("unexpected ApplyConfigResponse: %+v", applyResp)
	}

	// 2. GET /agent/v1/health
	health, err := client.Health(ctx)
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if health.AgentVersion != "0.2.0-test" || !health.XrayRunning || health.ConfigHash != hash1 || health.Role != "exit" || len(health.ActiveInbounds) != 2 {
		t.Fatalf("unexpected HealthResponse: %+v", health)
	}

	// 3. GET /agent/v1/metrics
	metricsResp, err := client.Metrics(ctx)
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	if metricsResp.Timestamp != now.Unix() || metricsResp.System.NetRxBytes != 4096 || len(metricsResp.UserTraffic) != 1 {
		t.Fatalf("unexpected MetricsResponse: %+v", metricsResp)
	}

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
	if err != nil {
		t.Fatalf("SyncUsers: %v", err)
	}
	if syncResp.Unchanged != 1 || syncResp.Added != 1 || syncResp.Removed != 0 {
		t.Fatalf("unexpected SyncUsersResponse: %+v", syncResp)
	}

	// Protected transit-v4 rejected with HTTP 400.
	_, err = client.SyncUsers(ctx, &proto.SyncUsersRequest{
		Inbounds: []proto.InboundUsers{{Tag: "transit-v4", Users: []proto.XrayUser{}}},
	})
	var apiErr *proto.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest || apiErr.Code != "protected_inbound" {
		t.Fatalf("expected 400 protected_inbound, got %v", err)
	}

	// 5. POST /agent/v1/probe/upstream
	probeResp, err := client.ProbeUpstream(ctx, &proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
		ProbeURL:     probeTarget.URL,
		TimeoutSec:   5,
	})
	if err != nil {
		t.Fatalf("ProbeUpstream: %v", err)
	}
	if !probeResp.OK || probeResp.EgressIP != "198.51.100.77" || probeResp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected ProbeUpstreamResponse: %+v", probeResp)
	}

	// 6. POST /agent/v1/xray/restart
	restartResp, err := client.RestartXray(ctx)
	if err != nil {
		t.Fatalf("RestartXray: %v", err)
	}
	if !restartResp.Restarted || restartResp.XrayVersion != "25.1.1" {
		t.Fatalf("unexpected RestartResponse: %+v", restartResp)
	}

	// 7. mTLS negative tests: wrong CN, untrusted CA, missing client cert, TLS 1.2 downgrade.
	badWrongCN, err := proto.NewAgentClient(baseURL, bundle.wrongCNTLS, 3*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient wrong CN: %v", err)
	}
	defer badWrongCN.CloseIdleConnections()
	if _, err := badWrongCN.Health(ctx); err == nil {
		t.Fatalf("expected wrong client CN to be rejected")
	}

	badCA, err := proto.NewAgentClient(baseURL, bundle.otherCATLS, 3*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient untrusted CA: %v", err)
	}
	defer badCA.CloseIdleConnections()
	if _, err := badCA.Health(ctx); err == nil {
		t.Fatalf("expected untrusted CA client cert to be rejected")
	}

	// Missing client certificate.
	noCertTLS := bundle.clientTLS.Clone()
	noCertTLS.Certificates = nil
	noCertHTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: noCertTLS},
		Timeout:   3 * time.Second,
	}
	defer noCertHTTP.CloseIdleConnections()
	if _, err := noCertHTTP.Get(baseURL + proto.PathHealth); err == nil {
		t.Fatalf("expected client without cert to be rejected")
	}

	// TLS 1.2 max version must fail TLS 1.3 handshake.
	tls12Cfg := bundle.clientTLS.Clone()
	tls12Cfg.MinVersion = tls.VersionTLS12
	tls12Cfg.MaxVersion = tls.VersionTLS12
	tls12HTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: tls12Cfg},
		Timeout:   3 * time.Second,
	}
	defer tls12HTTP.CloseIdleConnections()
	if _, err := tls12HTTP.Get(baseURL + proto.PathHealth); err == nil {
		t.Fatalf("expected TLS 1.2 client to be rejected by TLS 1.3 server")
	}

	// 8. Unknown JSON field, wrong method, and unknown route return sanitized JSON ErrorResponse.
	rawHTTP := &http.Client{
		Transport: &http.Transport{TLSClientConfig: bundle.clientTLS.Clone()},
		Timeout:   3 * time.Second,
	}
	defer rawHTTP.CloseIdleConnections()

	reqUnknownField, _ := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+proto.PathXrayUsersSync, strings.NewReader(`{"inbounds":[],"extra_evil":true}`))
	respBad, err := rawHTTP.Do(reqUnknownField)
	if err != nil {
		t.Fatalf("unknown field request: %v", err)
	}
	var env proto.ErrorResponse
	if err := proto.DecodeStrict(respBad.Body, &env, 4096); err != nil {
		t.Fatalf("decode 400 ErrorResponse: %v", err)
	}
	_ = respBad.Body.Close()
	if respBad.StatusCode != http.StatusBadRequest || env.Code != "bad_request" {
		t.Fatalf("expected 400 bad_request, got %d %+v", respBad.StatusCode, env)
	}

	reqWrongMethod, _ := http.NewRequestWithContext(ctx, http.MethodDelete, baseURL+proto.PathHealth, nil)
	resp405, err := rawHTTP.Do(reqWrongMethod)
	if err != nil {
		t.Fatalf("wrong method request: %v", err)
	}
	_ = resp405.Body.Close()
	if resp405.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", resp405.StatusCode)
	}

	resp404, err := rawHTTP.Get(baseURL + "/agent/v1/does-not-exist")
	if err != nil {
		t.Fatalf("unknown path request: %v", err)
	}
	_ = resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp404.StatusCode)
	}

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
		}()
	}
	wg.Wait()
}

func TestSanitizeTextRedactsSecretsAndStackTraces(t *testing.T) {
	pemMarker := "-----BEGIN " + "PRIVATE KEY-----"
	if got := SanitizeText("failed to read "+pemMarker+" secret", 100); got != "[redacted]" {
		t.Fatalf("expected redaction for PEM marker, got %q", got)
	}
	if got := SanitizeText("goroutine 1 [running]:\n\t/src/main.go:42", 100); got != "[redacted]" {
		t.Fatalf("expected redaction for stack trace, got %q", got)
	}
	if got := SanitizeText("  hello\r\n\tworld   ", 100); got != "hello world" {
		t.Fatalf("unexpected whitespace normalization: %q", got)
	}
	if got := SanitizeText(string(bytes.Repeat([]byte("a"), 300)), 50); len(got) != 50 {
		t.Fatalf("expected truncation to 50, got len=%d", len(got))
	}
}
