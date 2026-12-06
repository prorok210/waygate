package agent

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func generateTestLeafCertPEM(t *testing.T, dnsName string, notAfter time.Time) (string, string, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return string(certPEM), string(keyPEM), pool
}

func reserveFreeTCPPort(t *testing.T) int {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	port := addr.Port
	require.NoError(t, ln.Close())
	return port
}

func newMirrorHTTPClient(t *testing.T, pool *x509.CertPool, sni, dialAddr string) *http.Client {
	t.Helper()
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				ServerName: sni,
				MinVersion: tls.VersionTLS12,
			},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, network, dialAddr)
			},
		},
	}
}

func startPipeUpstreamServer(t *testing.T, handler http.Handler) MirrorDialFunc {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}
}

func TestMirrorCapabilitiesParsing(t *testing.T) {
	dir := t.TempDir()
	unprivPath := filepath.Join(dir, "ip_unprivileged_port_start")
	statusPath := filepath.Join(dir, "status")

	require.NoError(t, os.WriteFile(unprivPath, []byte("1024\n"), 0o600))
	require.NoError(t, os.WriteFile(statusPath, []byte("Name:\twaygate-agent\nCapEff:\t0000000000000000\n"), 0o600))
	assert.False(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))

	// CAP_NET_BIND_SERVICE = bit 10 = 0x400.
	require.NoError(t, os.WriteFile(statusPath, []byte("Name:\twaygate-agent\nCapEff:\t0000000000000400\n"), 0o600))
	assert.True(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))

	// Lowered unprivileged port threshold grants access without CAP_NET_BIND_SERVICE.
	require.NoError(t, os.WriteFile(statusPath, []byte("CapEff:\t0000000000000000\n"), 0o600))
	require.NoError(t, os.WriteFile(unprivPath, []byte("443\n"), 0o600))
	assert.True(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))
}

func TestMirrorServerMultiDomainSNIAndPathFiltering(t *testing.T) {
	var upstreamCalls atomic.Int32
	var mu sync.Mutex
	var lastOrigin, lastXFF, lastXFH, lastXFP, lastPath string

	dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		mu.Lock()
		lastOrigin = r.Header.Get("X-Waygate-Mirror-Origin")
		lastXFF = r.Header.Get("X-Forwarded-For")
		lastXFH = r.Header.Get("X-Forwarded-Host")
		lastXFP = r.Header.Get("X-Forwarded-Proto")
		lastPath = r.URL.RequestURI()
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok:"+r.URL.Path)
	}))

	stateDir := filepath.Join(t.TempDir(), "mirrors")
	ms := NewMirrorServer(MirrorServerConfig{
		StateDir:     stateDir,
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
	})
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		ms.Close(ctx)
	}()

	exp := time.Now().UTC().Add(365 * 24 * time.Hour).Truncate(time.Second)
	cert1, key1, pool1 := generateTestLeafCertPEM(t, "m1.example.com", exp)
	cert2, key2, pool2 := generateTestLeafCertPEM(t, "m2.example.com", exp)
	cert3, key3, pool3 := generateTestLeafCertPEM(t, "m3.example.com", exp)

	portA := reserveFreeTCPPort(t)
	portB := reserveFreeTCPPort(t)
	if portB == portA {
		portB = reserveFreeTCPPort(t)
	}

	statuses, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 1, Domain: "m1.example.com", ListenMode: proto.MirrorListenModeDedicatedPort, ListenPort: portA, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"},
		{ID: 2, Domain: "m2.example.com", ListenMode: proto.MirrorListenModeDedicatedPort, ListenPort: portA, CertPEM: cert2, KeyPEM: key2, SubPrefix: "s"},
		{ID: 3, Domain: "m3.example.com", ListenMode: proto.MirrorListenModeDedicatedPort, ListenPort: portB, CertPEM: cert3, KeyPEM: key3, SubPrefix: "s"},
	})
	require.NoError(t, err)
	require.Len(t, statuses, 3)
	for _, st := range statuses {
		assert.True(t, st.Running)
		require.NotNil(t, st.CertNotAfter)
	}

	addrA := ms.BoundAddr(portA)
	addrB := ms.BoundAddr(portB)
	require.NotEmpty(t, addrA)
	require.NotEmpty(t, addrB)

	// 1. Valid SNI m1 -> proxies /s/token?format=clash, overwrites spoofed XFF.
	c1 := newMirrorHTTPClient(t, pool1, "m1.example.com", addrA)
	req, err := http.NewRequest(http.MethodGet, "https://m1.example.com:"+strconv.Itoa(portA)+"/s/tok1?format=clash", nil)
	require.NoError(t, err)
	req.Header.Set("X-Forwarded-For", "198.51.100.77")
	resp, err := c1.Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "ok:/s/tok1", string(body))

	mu.Lock()
	assert.Equal(t, "https://m1.example.com:"+strconv.Itoa(portA), lastOrigin)
	assert.Equal(t, "127.0.0.1", lastXFF)
	assert.Equal(t, "m1.example.com:"+strconv.Itoa(portA), lastXFH)
	assert.Equal(t, "https", lastXFP)
	assert.Equal(t, "/s/tok1?format=clash", lastPath)
	mu.Unlock()

	// 2. Second domain on the same port serves its own SNI cert cleanly.
	c2 := newMirrorHTTPClient(t, pool2, "m2.example.com", addrA)
	resp2, err := c2.Get("https://m2.example.com/healthz")
	require.NoError(t, err)
	_ = resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// 3. Dedicated portB serves m3 cleanly.
	c3 := newMirrorHTTPClient(t, pool3, "m3.example.com", addrB)
	resp3, err := c3.Get("https://m3.example.com:" + strconv.Itoa(portB) + "/s/tok3")
	require.NoError(t, err)
	_ = resp3.Body.Close()
	assert.Equal(t, http.StatusOK, resp3.StatusCode)

	// 4. Unknown SNI aborts TLS handshake cleanly.
	evilClient := newMirrorHTTPClient(t, pool1, "evil.example.com", addrA)
	evilResp, err := evilClient.Get("https://evil.example.com/healthz")
	if evilResp != nil {
		_ = evilResp.Body.Close()
	}
	require.Error(t, err)

	// 5. Blocked Admin API paths, traversal, wrong Host, and non-GET/HEAD methods never hit DialSubProxy.
	beforeBlocked := upstreamCalls.Load()
	blockedResp, err := c1.Get("https://m1.example.com:" + strconv.Itoa(portA) + "/api/v1/nodes")
	require.NoError(t, err)
	_ = blockedResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, blockedResp.StatusCode)

	postReq, err := http.NewRequest(http.MethodPost, "https://m1.example.com:"+strconv.Itoa(portA)+"/s/tok1", strings.NewReader("{}"))
	require.NoError(t, err)
	postResp, err := c1.Do(postReq)
	require.NoError(t, err)
	_ = postResp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, postResp.StatusCode)
	assert.Equal(t, "GET, HEAD", postResp.Header.Get("Allow"))

	hostMismatchReq, err := http.NewRequest(http.MethodGet, "https://m1.example.com:"+strconv.Itoa(portA)+"/s/tok1", nil)
	require.NoError(t, err)
	hostMismatchReq.Host = "m2.example.com:" + strconv.Itoa(portA)
	hmResp, err := c1.Do(hostMismatchReq)
	require.NoError(t, err)
	_ = hmResp.Body.Close()
	assert.Equal(t, http.StatusMisdirectedRequest, hmResp.StatusCode)

	assert.Equal(t, beforeBlocked, upstreamCalls.Load(), "blocked requests must not touch DialSubProxy")
}

func TestMirrorServerPersistenceRollbackAndRestart(t *testing.T) {
	dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))

	rootDir := t.TempDir()
	stateDir := filepath.Join(rootDir, "mirrors")

	exp := time.Now().UTC().Add(365 * 24 * time.Hour)
	cert1, key1, pool1 := generateTestLeafCertPEM(t, "persist.example.com", exp)
	cert2, key2, _ := generateTestLeafCertPEM(t, "fail.example.com", exp)
	port1 := reserveFreeTCPPort(t)
	blockedPort := reserveFreeTCPPort(t)
	if blockedPort == port1 {
		blockedPort = reserveFreeTCPPort(t)
	}

	var failNextPort atomic.Int32
	failNextPort.Store(int32(blockedPort))

	ms := NewMirrorServer(MirrorServerConfig{
		StateDir:     stateDir,
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
		ListenFn: func(ctx context.Context, network, address string) (net.Listener, error) {
			if strings.HasSuffix(address, ":"+strconv.Itoa(int(failNextPort.Load()))) {
				return nil, errors.New("listen tcp: permission denied")
			}
			var lc net.ListenConfig
			return lc.Listen(ctx, network, address)
		},
	})

	statuses, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 10, Domain: "persist.example.com", ListenPort: port1, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"},
	})
	require.NoError(t, err)
	require.Len(t, statuses, 1)

	// Verify 0600 permissions on manifest & assets.
	info, err := os.Stat(filepath.Join(stateDir, mirrorStateFileName))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Failed Apply (bind error on blockedPort) must roll back and leave existing port1 running.
	_, err = ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 10, Domain: "persist.example.com", ListenPort: port1, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"},
		{ID: 11, Domain: "fail.example.com", ListenPort: blockedPort, CertPEM: cert2, KeyPEM: key2, SubPrefix: "s"},
	})
	require.ErrorIs(t, err, ErrMirrorBind)
	cur := ms.Statuses()
	require.Len(t, cur, 1)
	assert.Equal(t, "persist.example.com", cur[0].Domain)

	cli := newMirrorHTTPClient(t, pool1, "persist.example.com", ms.BoundAddr(port1))
	resp, err := cli.Get("https://persist.example.com/healthz")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Shut down and verify fresh MirrorServer restores mirror from disk automatically.
	ms.Close(context.Background())

	ms2 := NewMirrorServer(MirrorServerConfig{
		StateDir:     stateDir,
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
	})
	defer ms2.Close(context.Background())
	require.NoError(t, ms2.Start(context.Background()))
	restored := ms2.Statuses()
	require.Len(t, restored, 1)
	assert.True(t, restored[0].Running)
	assert.Equal(t, "persist.example.com", restored[0].Domain)

	cli2 := newMirrorHTTPClient(t, pool1, "persist.example.com", ms2.BoundAddr(port1))
	resp2, err := cli2.Get("https://persist.example.com/healthz")
	require.NoError(t, err)
	_ = resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// Symlinked manifest must be rejected fail-closed.
	ms2.Close(context.Background())
	manifestPath := filepath.Join(stateDir, mirrorStateFileName)
	symTarget := filepath.Join(rootDir, "outside.json")
	require.NoError(t, os.WriteFile(symTarget, []byte(`{"mirrors":[]}`), 0o600))
	require.NoError(t, os.Remove(manifestPath))
	require.NoError(t, os.Symlink(symTarget, manifestPath))

	ms3 := NewMirrorServer(MirrorServerConfig{StateDir: stateDir, ListenHost: "127.0.0.1", DialSubProxy: dialFn})
	require.Error(t, ms3.Start(context.Background()))
}

func TestMirrorServerRateLimitAndAgentHTTPHandlers(t *testing.T) {
	now := time.Unix(1770000000, 0).UTC()
	var upstreamHits atomic.Int32
	dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamHits.Add(1)
		_, _ = io.WriteString(w, "ok")
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:     "127.0.0.1",
		DialSubProxy:   dialFn,
		Clock:          func() time.Time { return now },
		RateLimitRPS:   1,
		RateLimitBurst: 2,
	})
	defer ms.Close(context.Background())

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert1, key1, pool1 := generateTestLeafCertPEM(t, "rl.example.com", exp)
	port := reserveFreeTCPPort(t)

	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 1, Domain: "rl.example.com", ListenPort: port, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool1, "rl.example.com", ms.BoundAddr(port))
	for i := range 3 {
		resp, derr := cli.Get("https://rl.example.com/healthz")
		require.NoError(t, derr)
		_ = resp.Body.Close()
		if i < 2 {
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		} else {
			assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
			assert.Equal(t, "1", resp.Header.Get("Retry-After"))
		}
	}
	assert.Equal(t, int32(2), upstreamHits.Load())

	// Exercise agent HTTP Server GET /agent/v1/health and PUT /agent/v1/mirrors/sync.
	stateDir := filepath.Join(t.TempDir(), "state")
	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "config.json"),
		Runner:              &mockXrayRunner{running: true, version: "25.1.1"},
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)

	agentSrv, err := NewServer(ServerConfig{
		TunnelOnly:   true,
		Role:         "node",
		XrayManager:  xrayMgr,
		MirrorServer: ms,
	})
	require.NoError(t, err)

	healthReq := httptest.NewRequest(http.MethodGet, proto.PathHealth, nil)
	healthRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(healthRec, healthReq)
	assert.Equal(t, http.StatusOK, healthRec.Code)
	var healthResp proto.HealthResponse
	require.NoError(t, json.Unmarshal(healthRec.Body.Bytes(), &healthResp))
	assert.True(t, healthResp.MirrorSupported)
	require.Len(t, healthResp.Mirrors, 1)
	assert.True(t, healthResp.Mirrors[0].Running)

	// Invalid PEM returns 400.
	badSyncBody, _ := json.Marshal(proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{ID: 2, Domain: "bad.example.com", ListenPort: port, CertPEM: "not-pem", KeyPEM: "not-pem", SubPrefix: "s"}},
	})
	badReq := httptest.NewRequest(http.MethodPut, proto.PathMirrorsSync, bytes.NewReader(badSyncBody))
	badRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(badRec, badReq)
	assert.Equal(t, http.StatusBadRequest, badRec.Code)

	// Valid empty sync tears down listeners cleanly.
	clearReq := httptest.NewRequest(http.MethodPut, proto.PathMirrorsSync, strings.NewReader(`{"mirrors":[]}`))
	clearRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(clearRec, clearReq)
	assert.Equal(t, http.StatusOK, clearRec.Code)
	assert.Empty(t, ms.Statuses())

	// Bind failure returns 422 Unprocessable Entity.
	var busyLC net.ListenConfig
	busyLn, err := busyLC.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = busyLn.Close() }()
	busyAddr, ok := busyLn.Addr().(*net.TCPAddr)
	require.True(t, ok)

	bindErrBody, _ := json.Marshal(proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{ID: 3, Domain: "busy.example.com", ListenPort: busyAddr.Port, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"}},
	})
	bindReq := httptest.NewRequest(http.MethodPut, proto.PathMirrorsSync, bytes.NewReader(bindErrBody))
	bindRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(bindRec, bindReq)
	assert.Equal(t, http.StatusUnprocessableEntity, bindRec.Code)

	// Missing mirrorServer returns 501 Not Implemented.
	noMirrorSrv, err := NewServer(ServerConfig{TunnelOnly: true, Role: "node", XrayManager: xrayMgr})
	require.NoError(t, err)
	noMirrorReq := httptest.NewRequest(http.MethodPut, proto.PathMirrorsSync, strings.NewReader(`{"mirrors":[]}`))
	noMirrorRec := httptest.NewRecorder()
	noMirrorSrv.Handler().ServeHTTP(noMirrorRec, noMirrorReq)
	assert.Equal(t, http.StatusNotImplemented, noMirrorRec.Code)

	noChallReq := httptest.NewRequest(http.MethodPost, proto.PathMirrorsACMEChallenge, strings.NewReader(`{"domain":"a.example.com","action":"clear"}`))
	noChallRec := httptest.NewRecorder()
	noMirrorSrv.Handler().ServeHTTP(noChallRec, noChallReq)
	assert.Equal(t, http.StatusNotImplemented, noChallRec.Code)
}

func TestMirrorServer_TLSALPN01ChallengeLifecycleAndMemoryOnly(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	stateDir := filepath.Join(t.TempDir(), "state")
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex

	ms := NewMirrorServer(MirrorServerConfig{
		StateDir:   stateDir,
		ListenHost: "127.0.0.1",
		ListenFn: func(ctx context.Context, network, _ string) (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, network, "127.0.0.1:0")
		},
		Clock: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return now
		},
	})
	defer ms.Close(ctx)

	xrayMgr, err := NewXrayManager(XrayManagerConfig{
		ConfigPath:          filepath.Join(stateDir, "xray.json"),
		Runner:              &mockXrayRunner{running: true, version: "25.1.1"},
		HealthCheckAttempts: 2,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	agentSrv, err := NewServer(ServerConfig{TunnelOnly: true, Role: "node", XrayManager: xrayMgr, MirrorServer: ms})
	require.NoError(t, err)

	challCert, challKey, _ := generateTestLeafCertPEM(t, "alpn.example.com", now.Add(time.Hour))
	realCert, realKey, realPool := generateTestLeafCertPEM(t, "alpn.example.com", now.Add(90*24*time.Hour))

	// Install temporary TLS-ALPN-01 challenge when port 443 has no regular mirrors yet.
	setBody, _ := json.Marshal(proto.MirrorACMEChallengeRequest{
		Domain:     "alpn.example.com",
		Action:     proto.ACMEChallengeActionSet,
		ListenPort: 443,
		CertPEM:    challCert,
		KeyPEM:     challKey,
		TTLSec:     120,
	})
	setReq := httptest.NewRequest(http.MethodPost, proto.PathMirrorsACMEChallenge, bytes.NewReader(setBody))
	setRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(setRec, setReq)
	require.Equal(t, http.StatusOK, setRec.Code)

	boundAddr := ms.BoundAddr(443)
	require.NotEmpty(t, boundAddr, "port 443 temporary listener should bind for first ALPN challenge")

	// Handshake offering acme-tls/1 receives challenge cert.
	conn, err := tls.Dial("tcp", boundAddr, &tls.Config{
		ServerName:         "alpn.example.com",
		NextProtos:         []string{proto.ACMEALPNProto},
		InsecureSkipVerify: true, //nolint:gosec // verifying self-signed challenge cert directly
	})
	require.NoError(t, err)
	state := conn.ConnectionState()
	_ = conn.Close()
	assert.Equal(t, proto.ACMEALPNProto, state.NegotiatedProtocol)
	require.NotEmpty(t, state.PeerCertificates)

	// Handshake without acme-tls/1 does NOT receive challenge cert when no mirror cert is installed.
	_, err = tls.Dial("tcp", boundAddr, &tls.Config{
		ServerName:         "alpn.example.com",
		NextProtos:         []string{"h2", "http/1.1"},
		InsecureSkipVerify: true, //nolint:gosec // negative handshake check
	})
	require.Error(t, err)

	// Clear removes challenge and tears down idle temporary listener.
	clrBody, _ := json.Marshal(proto.MirrorACMEChallengeRequest{
		Domain:     "alpn.example.com",
		Action:     proto.ACMEChallengeActionClear,
		ListenPort: 443,
	})
	clrReq := httptest.NewRequest(http.MethodPost, proto.PathMirrorsACMEChallenge, bytes.NewReader(clrBody))
	clrRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(clrRec, clrReq)
	require.Equal(t, http.StatusOK, clrRec.Code)
	assert.Empty(t, ms.BoundAddr(443))

	// Now apply regular mirror on port 443 and verify renewal coexistence + TTL expiration.
	_, err = ms.Apply(ctx, []proto.MirrorSyncItem{{
		ID:         9,
		Domain:     "alpn.example.com",
		ListenMode: proto.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		CertPEM:    realCert,
		KeyPEM:     realKey,
		SubPrefix:  "s",
	}})
	require.NoError(t, err)
	boundAddr = ms.BoundAddr(443)
	require.NotEmpty(t, boundAddr)

	_, err = ms.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain:     "alpn.example.com",
		Action:     proto.ACMEChallengeActionSet,
		ListenPort: 443,
		CertPEM:    challCert,
		KeyPEM:     challKey,
		TTLSec:     60,
	})
	require.NoError(t, err)

	// Regular TLS handshake still uses realCert verified by realPool while challenge is active.
	regConn, err := tls.Dial("tcp", boundAddr, &tls.Config{
		ServerName: "alpn.example.com",
		NextProtos: []string{"http/1.1"},
		RootCAs:    realPool,
	})
	require.NoError(t, err)
	assert.Equal(t, "http/1.1", regConn.ConnectionState().NegotiatedProtocol)
	_ = regConn.Close()

	// Challenge cert must never appear in mirrors.json on disk.
	persistedBytes, err := os.ReadFile(filepath.Join(stateDir, "mirrors.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(persistedBytes), strings.TrimSpace(challCert))

	// Advancing clock past TTL invalidates challenge cert cleanly while keeping regular mirror running.
	nowMu.Lock()
	now = now.Add(61 * time.Second)
	nowMu.Unlock()
	_, err = tls.Dial("tcp", boundAddr, &tls.Config{
		ServerName:         "alpn.example.com",
		NextProtos:         []string{proto.ACMEALPNProto},
		InsecureSkipVerify: true, //nolint:gosec // negative expiry check
	})
	require.Error(t, err)
	assert.NotEmpty(t, ms.BoundAddr(443))

	// Invalid challenge payloads return 400.
	badChallReq := httptest.NewRequest(http.MethodPost, proto.PathMirrorsACMEChallenge, strings.NewReader(`{"domain":"alpn.example.com","action":"set","cert_pem":"bad","key_pem":"bad"}`))
	badChallRec := httptest.NewRecorder()
	agentSrv.Handler().ServeHTTP(badChallRec, badChallReq)
	assert.Equal(t, http.StatusBadRequest, badChallRec.Code)
}
