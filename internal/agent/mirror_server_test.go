package agent

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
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

func TestMirrorServerStaleCacheFallbackAndHeaders(t *testing.T) {
	t.Parallel()

	var (
		modeMu          sync.Mutex
		upstreamMode    = "ok"
		upstreamPayload = "vless-snapshot-v1"
		dialFail        atomic.Bool
		upstreamCalls   atomic.Int32
	)
	setUpstreamMode := func(mode, payload string) {
		modeMu.Lock()
		defer modeMu.Unlock()
		upstreamMode = mode
		if payload != "" {
			upstreamPayload = payload
		}
	}

	rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		if r.URL.Path == "/healthz" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.WriteString(w, `{"status":"ok"}`)
			return
		}
		modeMu.Lock()
		mode := upstreamMode
		payload := upstreamPayload
		modeMu.Unlock()

		switch mode {
		case "ok":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Subscription-Userinfo", "upload=0; download=42; total=100; expire=0")
			w.Header().Set("Profile-Title", "base64:V2F5Z2F0ZQ==")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Set-Cookie", "should_not_be_cached=1")
			w.Header().Set(HeaderMirrorCache, "SPOOFED")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = io.WriteString(w, payload)
			}
		case "encoded":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "compressed-bytes")
		case "502":
			http.Error(w, "bad gateway", http.StatusBadGateway)
		case "503":
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		case "504":
			http.Error(w, "gateway timeout", http.StatusGatewayTimeout)
		case "500":
			http.Error(w, "internal error", http.StatusInternalServerError)
		case "400":
			http.Error(w, "bad request", http.StatusBadRequest)
		case "429":
			http.Error(w, "rate limited", http.StatusTooManyRequests)
		case "truncated":
			hj, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			_, _ = rw.WriteString("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 100\r\n\r\npartial")
			_ = rw.Flush()
			_ = conn.Close()
		}
	}))

	dialFn := func(ctx context.Context) (net.Conn, error) {
		if dialFail.Load() {
			return nil, errors.New("reverse tunnel offline")
		}
		return rawDial(ctx)
	}

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
	})
	defer ms.Close(context.Background())

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert, key, pool := generateTestLeafCertPEM(t, "cache.example.com", exp)
	port := reserveFreeTCPPort(t)
	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 1, Domain: "cache.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "cache.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	subURL := "https://cache.example.com:" + strconv.Itoa(port) + "/s/token-alpha-12345678?format=vless"
	healthURL := "https://cache.example.com:" + strconv.Itoa(port) + "/healthz"

	// 1. Live 200 OK populates cache, does not emit X-Waygate-Mirror-Cache (even if upstream tried to spoof it).
	resp, err := cli.Get(subURL)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "vless-snapshot-v1", string(body))
	assert.Empty(t, resp.Header.Get(HeaderMirrorCache))
	assert.Equal(t, 1, ms.CacheStats().Entries)

	// Live HEAD 200 OK must NOT overwrite cached GET payload with empty body.
	headResp, err := cli.Head(subURL)
	require.NoError(t, err)
	_ = headResp.Body.Close()
	assert.Equal(t, http.StatusOK, headResp.StatusCode)
	assert.Empty(t, headResp.Header.Get(HeaderMirrorCache))

	// Warm /healthz live to verify it is NEVER cached.
	hResp, err := cli.Get(healthURL)
	require.NoError(t, err)
	_ = hResp.Body.Close()
	assert.Equal(t, http.StatusOK, hResp.StatusCode)

	// 2. Reverse tunnel dial failure -> serves stale 200 OK with X-Waygate-Mirror-Cache: STALE and preserved headers.
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()

	staleResp, err := cli.Get(subURL)
	require.NoError(t, err)
	staleBody, err := io.ReadAll(staleResp.Body)
	_ = staleResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, staleResp.StatusCode)
	assert.Equal(t, "vless-snapshot-v1", string(staleBody))
	assert.Equal(t, MirrorCacheStatusStale, staleResp.Header.Get(HeaderMirrorCache))
	assert.Equal(t, "upload=0; download=42; total=100; expire=0", staleResp.Header.Get("Subscription-Userinfo"))
	assert.Equal(t, "base64:V2F5Z2F0ZQ==", staleResp.Header.Get("Profile-Title"))
	assert.Empty(t, staleResp.Header.Get("Set-Cookie"), "Set-Cookie must never be cached")

	// Stale HEAD returns 200 + STALE + Content-Length and empty body.
	staleHead, err := cli.Head(subURL)
	require.NoError(t, err)
	staleHeadBody, err := io.ReadAll(staleHead.Body)
	_ = staleHead.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, staleHead.StatusCode)
	assert.Equal(t, MirrorCacheStatusStale, staleHead.Header.Get(HeaderMirrorCache))
	assert.Equal(t, strconv.Itoa(len("vless-snapshot-v1")), staleHead.Header.Get("Content-Length"))
	assert.Empty(t, staleHeadBody)

	// /healthz MUST NOT serve stale during outage.
	healthDown, err := cli.Get(healthURL)
	require.NoError(t, err)
	_ = healthDown.Body.Close()
	assert.Equal(t, http.StatusBadGateway, healthDown.StatusCode)
	assert.Empty(t, healthDown.Header.Get(HeaderMirrorCache))

	// 3. Upstream mid-body truncation and 502/503/504 fall back to stale.
	dialFail.Store(false)
	for _, failMode := range []string{"truncated", "502", "503", "504"} {
		t.Run("fallback_"+failMode, func(t *testing.T) {
			setUpstreamMode(failMode, "")
			r, rerr := cli.Get(subURL)
			require.NoError(t, rerr)
			b, berr := io.ReadAll(r.Body)
			_ = r.Body.Close()
			require.NoError(t, berr)
			assert.Equal(t, http.StatusOK, r.StatusCode)
			assert.Equal(t, "vless-snapshot-v1", string(b))
			assert.Equal(t, MirrorCacheStatusStale, r.Header.Get(HeaderMirrorCache))
		})
	}

	// Deterministic upstream timeout fallback using an isolated short ProxyTimeout MirrorServer.
	t.Run("fallback_timeout", func(t *testing.T) {
		var hangUpstream atomic.Bool
		releaseHang := make(chan struct{})
		t.Cleanup(func() { close(releaseHang) })

		timeoutDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hangUpstream.Load() {
				select {
				case <-r.Context().Done():
				case <-releaseHang:
				}
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "timeout-snapshot-v1")
		}))

		msTimeout := NewMirrorServer(MirrorServerConfig{
			ListenHost:   "127.0.0.1",
			DialSubProxy: timeoutDial,
			ProxyTimeout: 80 * time.Millisecond,
		})
		defer msTimeout.Close(context.Background())

		portTimeout := reserveFreeTCPPort(t)
		_, applyErr := msTimeout.Apply(context.Background(), []proto.MirrorSyncItem{
			{ID: 99, Domain: "cache.example.com", ListenPort: portTimeout, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
		})
		require.NoError(t, applyErr)

		cliTimeout := newMirrorHTTPClient(t, pool, "cache.example.com", msTimeout.BoundAddr(portTimeout))
		defer cliTimeout.CloseIdleConnections()
		timeoutURL := "https://cache.example.com:" + strconv.Itoa(portTimeout) + "/s/token-timeout-123456?format=vless"

		liveR, lerr := cliTimeout.Get(timeoutURL)
		require.NoError(t, lerr)
		_, _ = io.Copy(io.Discard, liveR.Body)
		_ = liveR.Body.Close()
		require.Equal(t, http.StatusOK, liveR.StatusCode)

		hangUpstream.Store(true)
		staleR, serr := cliTimeout.Get(timeoutURL)
		require.NoError(t, serr)
		staleB, berr := io.ReadAll(staleR.Body)
		_ = staleR.Body.Close()
		require.NoError(t, berr)
		assert.Equal(t, http.StatusOK, staleR.StatusCode)
		assert.Equal(t, "timeout-snapshot-v1", string(staleB))
		assert.Equal(t, MirrorCacheStatusStale, staleR.Header.Get(HeaderMirrorCache))
	})

	// 4. Non-outage statuses (500, 400, 429) pass through without serving stale.
	for _, tc := range []struct {
		mode string
		want int
	}{
		{"500", http.StatusInternalServerError},
		{"400", http.StatusBadRequest},
		{"429", http.StatusTooManyRequests},
	} {
		t.Run("passthrough_"+tc.mode, func(t *testing.T) {
			setUpstreamMode(tc.mode, "")
			r, rerr := cli.Get(subURL)
			require.NoError(t, rerr)
			_ = r.Body.Close()
			assert.Equal(t, tc.want, r.StatusCode)
			assert.Empty(t, r.Header.Get(HeaderMirrorCache))
		})
	}

	// 5. Recovery refreshes cached snapshot.
	setUpstreamMode("ok", "vless-snapshot-v2")
	freshResp, err := cli.Get(subURL)
	require.NoError(t, err)
	freshBody, err := io.ReadAll(freshResp.Body)
	_ = freshResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, freshResp.StatusCode)
	assert.Equal(t, "vless-snapshot-v2", string(freshBody))
	assert.Empty(t, freshResp.Header.Get(HeaderMirrorCache))

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	staleV2, err := cli.Get(subURL)
	require.NoError(t, err)
	staleV2Body, err := io.ReadAll(staleV2.Body)
	_ = staleV2.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, staleV2.StatusCode)
	assert.Equal(t, "vless-snapshot-v2", string(staleV2Body))
	assert.Equal(t, MirrorCacheStatusStale, staleV2.Header.Get(HeaderMirrorCache))

	// Content-Encoding responses pass through live without caching and evict prior entry for that key.
	dialFail.Store(false)
	setUpstreamMode("encoded", "")
	encReq, err := http.NewRequest(http.MethodGet, subURL, nil)
	require.NoError(t, err)
	encReq.Header.Set("Accept-Encoding", "gzip")
	encResp, err := cli.Do(encReq)
	require.NoError(t, err)
	encBody, err := io.ReadAll(encResp.Body)
	_ = encResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, encResp.StatusCode)
	assert.Equal(t, "gzip", encResp.Header.Get("Content-Encoding"))
	assert.Equal(t, "compressed-bytes", string(encBody))
	assert.Equal(t, 0, ms.CacheStats().Entries)

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	afterEncDown, err := cli.Get(subURL)
	require.NoError(t, err)
	_ = afterEncDown.Body.Close()
	assert.Equal(t, http.StatusBadGateway, afterEncDown.StatusCode)
	assert.Empty(t, afterEncDown.Header.Get(HeaderMirrorCache))
	setUpstreamMode("ok", "vless-snapshot-v2")

	// 6. Disabled cache never stores or serves stale.
	msDisabled := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
		StaleCache:   &MirrorStaleCacheConfig{Enabled: false},
	})
	defer msDisabled.Close(context.Background())
	assert.False(t, msDisabled.CacheStats().Enabled)

	portDisabled := reserveFreeTCPPort(t)
	_, err = msDisabled.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 2, Domain: "cache.example.com", ListenPort: portDisabled, CertPEM: cert, KeyPEM: key, SubPrefix: "s"},
	})
	require.NoError(t, err)
	dialFail.Store(false)
	cliDisabled := newMirrorHTTPClient(t, pool, "cache.example.com", msDisabled.BoundAddr(portDisabled))
	defer cliDisabled.CloseIdleConnections()
	disURL := "https://cache.example.com:" + strconv.Itoa(portDisabled) + "/s/token-alpha-12345678?format=vless"
	okDis, err := cliDisabled.Get(disURL)
	require.NoError(t, err)
	_ = okDis.Body.Close()
	assert.Equal(t, http.StatusOK, okDis.StatusCode)

	dialFail.Store(true)
	msDisabled.CloseUpstreamIdleConnections()
	downDis, err := cliDisabled.Get(disURL)
	require.NoError(t, err)
	_ = downDis.Body.Close()
	assert.Equal(t, http.StatusBadGateway, downDis.StatusCode)
	assert.Empty(t, downDis.Header.Get(HeaderMirrorCache))
	assert.Positive(t, upstreamCalls.Load())
}

func TestMirrorServerStaleCacheKeyIsolationAndFormatNormalization(t *testing.T) {
	t.Parallel()

	var dialFail atomic.Bool
	rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("X-Waygate-Mirror-Origin")
		qFmt := r.URL.Query().Get("format")
		ua := r.Header.Get("User-Agent")
		accept := r.Header.Get("Accept")
		lang := r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, origin+"|"+r.URL.Path+"|q="+qFmt+"|ua="+ua+"|accept="+accept+"|lang="+lang)
	}))
	dialFn := func(ctx context.Context) (net.Conn, error) {
		if dialFail.Load() {
			return nil, errors.New("tunnel down")
		}
		return rawDial(ctx)
	}

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
	})
	defer ms.Close(context.Background())

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert1, key1, pool1 := generateTestLeafCertPEM(t, "m1.example.com", exp)
	cert1Rotated, key1Rotated, pool1Rotated := generateTestLeafCertPEM(t, "m1.example.com", exp.Add(24*time.Hour))
	cert2, key2, pool2 := generateTestLeafCertPEM(t, "m2.example.com", exp)
	port := reserveFreeTCPPort(t)

	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 11, Domain: "m1.example.com", ListenPort: port, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s"},
		{ID: 22, Domain: "m2.example.com", ListenPort: port, CertPEM: cert2, KeyPEM: key2, SubPrefix: "s"},
	})
	require.NoError(t, err)

	c1 := newMirrorHTTPClient(t, pool1, "m1.example.com", ms.BoundAddr(port))
	defer c1.CloseIdleConnections()
	c2 := newMirrorHTTPClient(t, pool2, "m2.example.com", ms.BoundAddr(port))
	defer c2.CloseIdleConnections()
	const rawToken = "secret_sub_token_isolation_0001"
	m1Base := "https://m1.example.com:" + strconv.Itoa(port) + "/s/" + rawToken
	m2Base := "https://m2.example.com:" + strconv.Itoa(port) + "/s/" + rawToken

	doReq := func(cli *http.Client, rawURL, ua, accept string, extraHeaders ...string) (int, string, string) {
		t.Helper()
		req, rerr := http.NewRequest(http.MethodGet, rawURL, nil)
		require.NoError(t, rerr)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		for i := 0; i+1 < len(extraHeaders); i += 2 {
			req.Header.Set(extraHeaders[i], extraHeaders[i+1])
		}
		resp, derr := cli.Do(req)
		require.NoError(t, derr)
		body, berr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, berr)
		return resp.StatusCode, string(body), resp.Header.Get(HeaderMirrorCache)
	}

	// Warm mirror 1 across explicit & auto formats and mirror 2 with same token.
	code, m1Vless, _ := doReq(c1, m1Base+"?format=vless", "v2rayNG/1.8", "")
	require.Equal(t, http.StatusOK, code)
	code, m2Vless, _ := doReq(c2, m2Base+"?format=vless", "v2rayNG/1.8", "")
	require.Equal(t, http.StatusOK, code)
	code, m1Clash, _ := doReq(c1, m1Base, "ClashMeta/1.18", "")
	require.Equal(t, http.StatusOK, code)
	code, m1SingExplicit, _ := doReq(c1, m1Base+"?format=singbox", "curl/8.0", "")
	require.Equal(t, http.StatusOK, code)
	code, m1SingAuto, _ := doReq(c1, m1Base, "sing-box/1.12", "")
	require.Equal(t, http.StatusOK, code)
	code, m1Xray, _ := doReq(c1, m1Base+"?format=xray-json", "curl/8.0", "")
	require.Equal(t, http.StatusOK, code)
	code, m1HTMLBody, _ := doReq(c1, m1Base, "Mozilla/5.0", "text/html,application/xhtml+xml")
	require.Equal(t, http.StatusOK, code)
	code, m1HTMLRU, _ := doReq(c1, m1Base, "Mozilla/5.0", "text/html,application/xhtml+xml", "Accept-Language", "ru-RU,ru;q=0.9,en;q=0.8")
	require.Equal(t, http.StatusOK, code)
	code, m1HTMLEN, _ := doReq(c1, m1Base, "Mozilla/5.0", "text/html,application/xhtml+xml", "Accept-Language", "en-US,en;q=0.9")
	require.Equal(t, http.StatusOK, code)
	code, m1APIBody, _ := doReq(c1, m1Base, "curl/8.0", "application/json")
	require.Equal(t, http.StatusOK, code)

	// Unsafe percent-encoded path (/s%2f<token>) must be rejected with 404 online without invalidating cache.
	unsafeURL := "https://m1.example.com:" + strconv.Itoa(port) + "/s%2f" + rawToken + "?format=vless"
	code, _, hdr := doReq(c1, unsafeURL, "v2rayNG/1.8", "")
	assert.Equal(t, http.StatusNotFound, code)
	assert.Empty(t, hdr)

	// Verify cache keys store SHA-256(sub_token) and never the raw token.
	wantHash := sha256.Sum256([]byte(rawToken))
	ms.cache.mu.Lock()
	require.NotEmpty(t, ms.cache.entries)
	for k := range ms.cache.entries {
		assert.Equal(t, wantHash, k.tokenHash)
	}
	ms.cache.mu.Unlock()

	// Drop upstream: verify mirror_id isolation and normalized format hits.
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()

	// Same token on different mirrors returns mirror-specific responses.
	code, body, hdr := doReq(c1, m1Base, "Happ/2.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1Vless, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	code, body, hdr = doReq(c2, m2Base, "Happ/2.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m2Vless, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)
	assert.NotEqual(t, m1Vless, m2Vless)

	// Explicit ?format=clash matches auto-detected ClashMeta/mihomo entry.
	code, body, hdr = doReq(c1, m1Base+"?format=clash", "curl/8.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1Clash, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	// Explicit ?format=singbox and auto sing-box UA remain isolated.
	code, body, hdr = doReq(c1, m1Base+"?format=singbox", "curl/8.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1SingExplicit, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	code, body, hdr = doReq(c1, m1Base, "sing-box/1.12", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1SingAuto, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)
	assert.NotEqual(t, m1SingExplicit, m1SingAuto)

	// ?format=xray normalizes identically to ?format=xray-json.
	code, body, hdr = doReq(c1, m1Base+"?format=xray", "curl/8.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1Xray, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	// HTML Accept-Language isolation (default/unsupported, ru, en) and JSON auto-detection.
	code, body, hdr = doReq(c1, m1Base+"?format=html", "curl/8.0", "", "Accept-Language", "fr-FR")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1HTMLBody, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	code, body, hdr = doReq(c1, m1Base+"?format=html", "curl/8.0", "", "Accept-Language", "ru-RU")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1HTMLRU, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	code, body, hdr = doReq(c1, m1Base+"?format=html", "curl/8.0", "", "Accept-Language", "en-GB")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1HTMLEN, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)
	assert.NotEqual(t, m1HTMLRU, m1HTMLEN)

	code, body, hdr = doReq(c1, m1Base+"?format=json", "curl/8.0", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1APIBody, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)

	// Unsafe percent-encoded path must return 404 even during outage (never serve stale).
	code, _, hdr = doReq(c1, unsafeURL, "v2rayNG/1.8", "")
	assert.Equal(t, http.StatusNotFound, code)
	assert.Empty(t, hdr)

	// Invalid ?format is never served stale.
	code, _, hdr = doReq(c1, m1Base+"?format=invalid", "curl/8.0", "")
	assert.Equal(t, http.StatusBadGateway, code)
	assert.Empty(t, hdr)

	// Rotating TLS cert on mirror 1 keeps mirror 1's cache, while removing mirror 2 purges mirror 2's cache.
	beforeEntries := ms.CacheStats().Entries
	_, err = ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 11, Domain: "m1.example.com", ListenPort: port, CertPEM: cert1Rotated, KeyPEM: key1Rotated, SubPrefix: "s"},
	})
	require.NoError(t, err)
	assert.Less(t, ms.CacheStats().Entries, beforeEntries)

	c1Rotated := newMirrorHTTPClient(t, pool1Rotated, "m1.example.com", ms.BoundAddr(port))
	defer c1Rotated.CloseIdleConnections()
	code, body, hdr = doReq(c1Rotated, m1Base+"?format=vless", "v2rayNG/1.8", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, m1Vless, body)
	assert.Equal(t, MirrorCacheStatusStale, hdr)
}

func TestMirrorServerStaleCacheInvalidationOnAuthAndNotFoundStatuses(t *testing.T) {
	t.Parallel()

	statuses := []int{
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusGone,
	}

	for _, invalidStatus := range statuses {
		t.Run("status_"+strconv.Itoa(invalidStatus), func(t *testing.T) {
			t.Parallel()

			var (
				dialFail   atomic.Bool
				revokeTok1 atomic.Bool
				revokeCode = invalidStatus
			)
			rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/revoked-token-1234") && revokeTok1.Load() {
					http.Error(w, "revoked", revokeCode)
					return
				}
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = io.WriteString(w, "payload:"+r.URL.Path+"?"+r.URL.RawQuery)
			}))
			dialFn := func(ctx context.Context) (net.Conn, error) {
				if dialFail.Load() {
					return nil, errors.New("tunnel disconnected")
				}
				return rawDial(ctx)
			}

			ms := NewMirrorServer(MirrorServerConfig{
				ListenHost:   "127.0.0.1",
				DialSubProxy: dialFn,
			})
			defer ms.Close(context.Background())

			exp := time.Now().UTC().Add(24 * time.Hour)
			cert1, key1, pool1 := generateTestLeafCertPEM(t, "inv.example.com", exp)
			cert2, key2, pool2 := generateTestLeafCertPEM(t, "inv2.example.com", exp)
			port := reserveFreeTCPPort(t)
			_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
				{ID: 1, Domain: "inv.example.com", ListenPort: port, CertPEM: cert1, KeyPEM: key1, SubPrefix: "sub"},
				{ID: 2, Domain: "inv2.example.com", ListenPort: port, CertPEM: cert2, KeyPEM: key2, SubPrefix: "sub"},
			})
			require.NoError(t, err)

			cli := newMirrorHTTPClient(t, pool1, "inv.example.com", ms.BoundAddr(port))
			defer cli.CloseIdleConnections()
			cli2 := newMirrorHTTPClient(t, pool2, "inv2.example.com", ms.BoundAddr(port))
			defer cli2.CloseIdleConnections()
			tok1Vless := "https://inv.example.com:" + strconv.Itoa(port) + "/sub/revoked-token-1234?format=vless"
			tok1Clash := "https://inv.example.com:" + strconv.Itoa(port) + "/sub/revoked-token-1234?format=clash"
			tok1Mirror2 := "https://inv2.example.com:" + strconv.Itoa(port) + "/sub/revoked-token-1234?format=vless"
			tok2Vless := "https://inv.example.com:" + strconv.Itoa(port) + "/sub/active-token-5678?format=vless"

			// Warm two formats on mirror 1, same token on sibling mirror 2, and unrelated tok2 on mirror 1.
			for _, u := range []string{tok1Vless, tok1Clash, tok2Vless} {
				r, rerr := cli.Get(u)
				require.NoError(t, rerr)
				_ = r.Body.Close()
				require.Equal(t, http.StatusOK, r.StatusCode)
			}
			rM2, err := cli2.Get(tok1Mirror2)
			require.NoError(t, err)
			_ = rM2.Body.Close()
			require.Equal(t, http.StatusOK, rM2.StatusCode)
			assert.Equal(t, 4, ms.CacheStats().Entries)

			// Upstream returns 401/403/404/410 -> must NEVER serve stale and must invalidate ALL formats across all mirrors.
			revokeTok1.Store(true)
			var invResp *http.Response
			if invalidStatus == http.StatusGone {
				invResp, err = cli.Head(tok1Vless)
			} else {
				invResp, err = cli.Get(tok1Vless)
			}
			require.NoError(t, err)
			_ = invResp.Body.Close()
			assert.Equal(t, invalidStatus, invResp.StatusCode)
			assert.Empty(t, invResp.Header.Get(HeaderMirrorCache))
			assert.Equal(t, 1, ms.CacheStats().Entries, "all formats across all mirrors for revoked token must be evicted immediately")

			// Subsequent tunnel outage: neither format on mirror 1 nor sibling mirror 2 may serve stale; tok2 still serves 200 STALE.
			dialFail.Store(true)
			ms.CloseUpstreamIdleConnections()

			for _, u := range []string{tok1Vless, tok1Clash} {
				r, rerr := cli.Get(u)
				require.NoError(t, rerr)
				_ = r.Body.Close()
				assert.Equal(t, http.StatusBadGateway, r.StatusCode)
				assert.Empty(t, r.Header.Get(HeaderMirrorCache))
			}
			rM2Down, err := cli2.Get(tok1Mirror2)
			require.NoError(t, err)
			_ = rM2Down.Body.Close()
			assert.Equal(t, http.StatusBadGateway, rM2Down.StatusCode, "sibling mirror must not serve stale revoked token")
			assert.Empty(t, rM2Down.Header.Get(HeaderMirrorCache))

			r2, err := cli.Get(tok2Vless)
			require.NoError(t, err)
			_ = r2.Body.Close()
			assert.Equal(t, http.StatusOK, r2.StatusCode)
			assert.Equal(t, MirrorCacheStatusStale, r2.Header.Get(HeaderMirrorCache))
		})
	}
}

func TestMirrorServerStaleCacheTTLAndLRUBounds(t *testing.T) {
	t.Parallel()

	var (
		nowMu    sync.Mutex
		now      = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
		dialFail atomic.Bool
		bodySize atomic.Int64
	)
	bodySize.Store(200)
	advanceClock := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sz := int(bodySize.Load())
		payload := r.URL.Path + ":"
		if sz > len(payload) {
			payload += strings.Repeat("x", sz-len(payload))
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, payload)
	}))
	dialFn := func(ctx context.Context) (net.Conn, error) {
		if dialFail.Load() {
			return nil, errors.New("tunnel down")
		}
		return rawDial(ctx)
	}

	// 1. Entry count LRU eviction and stale_ttl enforcement.
	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
		Clock: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return now
		},
		StaleCache: &MirrorStaleCacheConfig{
			Enabled:       true,
			StaleTTL:      time.Hour,
			MaxEntries:    2,
			MaxBytes:      1024,
			MaxEntryBytes: 512,
		},
	})
	defer ms.Close(context.Background())

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert, key, pool := generateTestLeafCertPEM(t, "bounds.example.com", exp)
	port := reserveFreeTCPPort(t)
	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 1, Domain: "bounds.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "sub"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "bounds.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	base := "https://bounds.example.com:" + strconv.Itoa(port) + "/sub/"
	tokA := base + "token-aaaa-11111111?format=vless"
	tokB := base + "token-bbbb-22222222?format=vless"
	tokC := base + "token-cccc-33333333?format=vless"

	// Populate tokA and tokB (cache at capacity 2).
	for _, u := range []string{tokA, tokB} {
		r, rerr := cli.Get(u)
		require.NoError(t, rerr)
		_ = r.Body.Close()
		require.Equal(t, http.StatusOK, r.StatusCode)
	}
	assert.Equal(t, 2, ms.CacheStats().Entries)

	// Access tokA during outage so tokA becomes MRU and tokB becomes LRU.
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	rA, err := cli.Get(tokA)
	require.NoError(t, err)
	_ = rA.Body.Close()
	require.Equal(t, http.StatusOK, rA.StatusCode)
	assert.Equal(t, MirrorCacheStatusStale, rA.Header.Get(HeaderMirrorCache))

	// Restore upstream and populate tokC -> must evict tokB (LRU), keeping tokA and tokC.
	dialFail.Store(false)
	rC, err := cli.Get(tokC)
	require.NoError(t, err)
	_ = rC.Body.Close()
	require.Equal(t, http.StatusOK, rC.StatusCode)
	assert.Equal(t, 2, ms.CacheStats().Entries)

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()

	rA2, err := cli.Get(tokA)
	require.NoError(t, err)
	_ = rA2.Body.Close()
	assert.Equal(t, http.StatusOK, rA2.StatusCode)
	assert.Equal(t, MirrorCacheStatusStale, rA2.Header.Get(HeaderMirrorCache))

	rB, err := cli.Get(tokB)
	require.NoError(t, err)
	_ = rB.Body.Close()
	assert.Equal(t, http.StatusBadGateway, rB.StatusCode, "LRU entry tokB must have been evicted")

	// Stale TTL: valid at 59m59s, expired at 60m00s.
	advanceClock(59*time.Minute + 59*time.Second)
	rBeforeExp, err := cli.Get(tokC)
	require.NoError(t, err)
	_ = rBeforeExp.Body.Close()
	assert.Equal(t, http.StatusOK, rBeforeExp.StatusCode)
	assert.Equal(t, MirrorCacheStatusStale, rBeforeExp.Header.Get(HeaderMirrorCache))

	advanceClock(time.Second)
	rExpired, err := cli.Get(tokC)
	require.NoError(t, err)
	_ = rExpired.Body.Close()
	assert.Equal(t, http.StatusBadGateway, rExpired.StatusCode)
	assert.Empty(t, rExpired.Header.Get(HeaderMirrorCache))

	// 2. Byte budget & MaxEntryBytes enforcement: oversized body streams live, is never cached, and removes older entry.
	dialFail.Store(false)
	bodySize.Store(300)
	rSmall, err := cli.Get(tokA)
	require.NoError(t, err)
	_ = rSmall.Body.Close()
	require.Equal(t, http.StatusOK, rSmall.StatusCode)
	assert.LessOrEqual(t, ms.CacheStats().Bytes, int64(1024))

	// Grow response beyond MaxEntryBytes (512): live request still succeeds with full 700-byte payload,
	// older smaller entry for tokA is deleted, and subsequent outage returns 502.
	bodySize.Store(700)
	rBig, err := cli.Get(tokA)
	require.NoError(t, err)
	bigBody, err := io.ReadAll(rBig.Body)
	_ = rBig.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rBig.StatusCode)
	assert.Len(t, bigBody, 700)

	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	rBigDown, err := cli.Get(tokA)
	require.NoError(t, err)
	_ = rBigDown.Body.Close()
	assert.Equal(t, http.StatusBadGateway, rBigDown.StatusCode)
	assert.LessOrEqual(t, ms.CacheStats().Bytes, int64(1024))
}

func TestMirrorServerStaleCacheByteBudgetEvictionAndConcurrency(t *testing.T) {
	t.Parallel()

	var dialFail atomic.Bool
	rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, r.URL.Path+":"+strings.Repeat("a", 350))
	}))
	dialFn := func(ctx context.Context) (net.Conn, error) {
		if dialFail.Load() {
			return nil, errors.New("tunnel offline")
		}
		return rawDial(ctx)
	}

	const maxBytes int64 = 900
	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
		StaleCache: &MirrorStaleCacheConfig{
			Enabled:       true,
			StaleTTL:      time.Hour,
			MaxEntries:    100,
			MaxBytes:      maxBytes,
			MaxEntryBytes: 512,
		},
	})
	defer ms.Close(context.Background())

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert, key, pool := generateTestLeafCertPEM(t, "mem.example.com", exp)
	port := reserveFreeTCPPort(t)
	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 1, Domain: "mem.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "sub"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "mem.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	base := "https://mem.example.com:" + strconv.Itoa(port) + "/sub/"

	// Insert 6 distinct ~400-byte entries into a 900-byte budget -> total bytes strictly bounded, older entries evicted.
	for i := range 6 {
		r, rerr := cli.Get(base + "token-mem-" + strconv.Itoa(i) + "-123456?format=vless")
		require.NoError(t, rerr)
		_ = r.Body.Close()
		require.Equal(t, http.StatusOK, r.StatusCode)
		st := ms.CacheStats()
		assert.LessOrEqual(t, st.Bytes, maxBytes)
		assert.LessOrEqual(t, st.Entries, 2)
	}

	// Concurrent reads on the 2 warmed MRU tokens during live+stale transitions under race detector.
	// Every request must succeed with 200 OK (either live or STALE) and valid non-empty body.
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			u := base + "token-mem-" + strconv.Itoa(4+id%2) + "-123456?format=vless"
			for iter := range 10 {
				if iter%2 == 1 {
					dialFail.Store(true)
					ms.CloseUpstreamIdleConnections()
				} else {
					dialFail.Store(false)
				}
				resp, rerr := cli.Get(u)
				if assert.NoError(t, rerr) && resp != nil {
					b, berr := io.ReadAll(resp.Body)
					_ = resp.Body.Close()
					assert.NoError(t, berr)
					assert.Equal(t, http.StatusOK, resp.StatusCode)
					assert.NotEmpty(t, b)
				}
			}
		}(g)
	}
	wg.Wait()
	assert.LessOrEqual(t, ms.CacheStats().Bytes, maxBytes)
}

func TestMirrorServerStaleCacheInFlightPutDoesNotRepopulateAfterApply(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unlockUpstream := func() { releaseOnce.Do(func() { close(release) }) }

	dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "old-prefix-payload")
	}))

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:   "127.0.0.1",
		DialSubProxy: dialFn,
	})
	defer ms.Close(context.Background())
	defer unlockUpstream()

	exp := time.Now().UTC().Add(24 * time.Hour)
	cert, key, pool := generateTestLeafCertPEM(t, "race.example.com", exp)
	port := reserveFreeTCPPort(t)
	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 55, Domain: "race.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "old"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "race.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()

	reqDone := make(chan error, 1)
	go func() {
		resp, rerr := cli.Get("https://race.example.com:" + strconv.Itoa(port) + "/old/token-race-123456?format=vless")
		if rerr != nil {
			reqDone <- rerr
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		reqDone <- nil
	}()

	<-started
	// Mutate mirror sub_prefix while GET on old prefix is still in flight.
	_, err = ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 55, Domain: "race.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "new"},
	})
	require.NoError(t, err)

	unlockUpstream()
	require.NoError(t, <-reqDone)

	// In-flight GET holding outdated SubPrefix must NOT repopulate cache after Apply invalidated mirror 55.
	assert.Equal(t, 0, ms.CacheStats().Entries)
	assert.Equal(t, int64(0), ms.CacheStats().Bytes)
}

func TestMirrorServerStaleCacheInFlightRacesAgainstRevocationAndApplyReads(t *testing.T) {
	t.Parallel()

	t.Run("in_flight_ok_does_not_repopulate_after_invalidation", func(t *testing.T) {
		t.Parallel()

		startedA := make(chan struct{})
		releaseA := make(chan struct{})
		var releaseOnce sync.Once
		unlockA := func() { releaseOnce.Do(func() { close(releaseA) }) }

		var dialFail atomic.Bool
		var reqNum atomic.Int32
		rawDial := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reqNum.Add(1) == 1 {
				// Request A: started pre-revocation, blocks before returning 200 OK.
				close(startedA)
				select {
				case <-releaseA:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = io.WriteString(w, "pre-revocation-payload")
				return
			}
			// Request B: arrives after revocation -> 404 triggers InvalidateToken.
			http.Error(w, "not found", http.StatusNotFound)
		}))
		dialFn := func(ctx context.Context) (net.Conn, error) {
			if dialFail.Load() {
				return nil, errors.New("tunnel down")
			}
			return rawDial(ctx)
		}

		ms := NewMirrorServer(MirrorServerConfig{
			ListenHost:   "127.0.0.1",
			DialSubProxy: dialFn,
		})
		defer ms.Close(context.Background())
		defer unlockA()

		exp := time.Now().UTC().Add(24 * time.Hour)
		cert, key, pool := generateTestLeafCertPEM(t, "revrace.example.com", exp)
		port := reserveFreeTCPPort(t)
		_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
			{ID: 66, Domain: "revrace.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "sub"},
		})
		require.NoError(t, err)

		cli := newMirrorHTTPClient(t, pool, "revrace.example.com", ms.BoundAddr(port))
		defer cli.CloseIdleConnections()
		subURL := "https://revrace.example.com:" + strconv.Itoa(port) + "/sub/token-revrace-123456?format=vless"

		doneA := make(chan error, 1)
		go func() {
			r, rerr := cli.Get(subURL)
			if rerr != nil {
				doneA <- rerr
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
			doneA <- nil
		}()

		<-startedA
		respB, err := cli.Get(subURL)
		require.NoError(t, err)
		_ = respB.Body.Close()
		require.Equal(t, http.StatusNotFound, respB.StatusCode)

		unlockA()
		require.NoError(t, <-doneA)

		// Pre-revocation Request A must NOT repopulate cache; outage must return 502.
		assert.Equal(t, 0, ms.CacheStats().Entries)
		dialFail.Store(true)
		ms.CloseUpstreamIdleConnections()

		downResp, err := cli.Get(subURL)
		require.NoError(t, err)
		_ = downResp.Body.Close()
		assert.Equal(t, http.StatusBadGateway, downResp.StatusCode)
		assert.Empty(t, downResp.Header.Get(HeaderMirrorCache))
	})

	t.Run("in_flight_stale_read_does_not_serve_after_apply_prefix_change", func(t *testing.T) {
		t.Parallel()

		startedOld := make(chan struct{})
		releaseOld := make(chan struct{})
		var releaseOnce sync.Once
		unlockOld := func() { releaseOnce.Do(func() { close(releaseOld) }) }

		dialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/old/") {
				close(startedOld)
				select {
				case <-releaseOld:
				case <-r.Context().Done():
					return
				}
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "new-prefix-payload")
		}))

		ms := NewMirrorServer(MirrorServerConfig{
			ListenHost:   "127.0.0.1",
			DialSubProxy: dialFn,
		})
		defer ms.Close(context.Background())
		defer unlockOld()

		exp := time.Now().UTC().Add(24 * time.Hour)
		cert, key, pool := generateTestLeafCertPEM(t, "readrace.example.com", exp)
		port := reserveFreeTCPPort(t)
		_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
			{ID: 77, Domain: "readrace.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "old"},
		})
		require.NoError(t, err)

		cli := newMirrorHTTPClient(t, pool, "readrace.example.com", ms.BoundAddr(port))
		defer cli.CloseIdleConnections()

		type oldResult struct {
			code int
			hdr  string
			err  error
		}
		oldCh := make(chan oldResult, 1)
		go func() {
			r, rerr := cli.Get("https://readrace.example.com:" + strconv.Itoa(port) + "/old/token-readrace-123456?format=vless")
			if rerr != nil {
				oldCh <- oldResult{err: rerr}
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
			oldCh <- oldResult{code: r.StatusCode, hdr: r.Header.Get(HeaderMirrorCache)}
		}()

		<-startedOld
		// Update mirror 77 to new prefix and warm the cache under the new prefix while /old/ request is still blocked.
		_, err = ms.Apply(context.Background(), []proto.MirrorSyncItem{
			{ID: 77, Domain: "readrace.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "new"},
		})
		require.NoError(t, err)

		warmNew, err := cli.Get("https://readrace.example.com:" + strconv.Itoa(port) + "/new/token-readrace-123456?format=vless")
		require.NoError(t, err)
		_ = warmNew.Body.Close()
		require.Equal(t, http.StatusOK, warmNew.StatusCode)
		require.Equal(t, 1, ms.CacheStats().Entries)

		// Unblock /old/ request -> upstream returns 503; stale lookup MUST refuse to serve /new/'s snapshot!
		unlockOld()
		res := <-oldCh
		require.NoError(t, res.err)
		assert.Equal(t, http.StatusServiceUnavailable, res.code)
		assert.Empty(t, res.hdr)
	})

	t.Run("lease_checks_fail_closed", func(t *testing.T) {
		t.Parallel()

		cache := newMirrorStaleCache(nil)
		tokA := sha256.Sum256([]byte("token-a"))
		tokB := sha256.Sum256([]byte("token-b"))
		keyA := mirrorCacheKey{mirrorID: 1, tokenHash: tokA, format: "vless"}
		now := time.Date(2026, 12, 14, 16, 0, 0, 0, time.UTC)

		// Nil lease, wrong-token lease, and released lease must all fail closed.
		assert.False(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, nil))
		leaseB := cache.BeginInFlight(tokB)
		defer leaseB.Release()
		assert.False(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, leaseB))

		leaseA := cache.BeginInFlight(tokA)
		assert.True(t, cache.PutIfValid(keyA, http.Header{}, []byte("body"), now, leaseA))
		leaseA.Release()

		_, _, okNil := cache.GetIfValid(keyA, now, nil)
		assert.False(t, okNil)
		_, _, okReleased := cache.GetIfValid(keyA, now, leaseA)
		assert.False(t, okReleased)
		_, _, okWrongTok := cache.GetIfValid(keyA, now, leaseB)
		assert.False(t, okWrongTok)

		leaseA2 := cache.BeginInFlight(tokA)
		defer leaseA2.Release()
		_, body, okValid := cache.GetIfValid(keyA, now, leaseA2)
		assert.True(t, okValid)
		assert.Equal(t, "body", string(body))
	})
}

func TestMirrorServerFloodShedsFastToStaleCacheUpToSevenDays(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	var clockMu sync.Mutex
	curNow := now
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curNow
	}

	slowStarted := make(chan struct{}, 2)
	releaseSlow := make(chan struct{})
	var releaseOnce sync.Once
	unlockSlow := func() { releaseOnce.Do(func() { close(releaseSlow) }) }

	var upstreamHits atomic.Int32
	var dialFail atomic.Bool
	rawDialFn := startPipeUpstreamServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		if strings.Contains(r.URL.Path, "slow-token-") {
			slowStarted <- struct{}{}
			<-releaseSlow
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "vless://cached-7d-payload")
	}))
	dialFn := func(ctx context.Context) (net.Conn, error) {
		if dialFail.Load() {
			return nil, errors.New("simulated tunnel outage")
		}
		return rawDialFn(ctx)
	}

	ms := NewMirrorServer(MirrorServerConfig{
		ListenHost:       "127.0.0.1",
		DialSubProxy:     dialFn,
		Clock:            clockFn,
		ProxyTimeout:     5 * time.Second,
		UpstreamSemWait:  50 * time.Millisecond,
		MaxUpstreamConns: 2,
		StaleCache: &MirrorStaleCacheConfig{
			Enabled:  true,
			StaleTTL: MaxMirrorCacheStaleTTL,
		},
	})
	defer ms.Close(context.Background())
	defer unlockSlow()

	cert, key, pool := generateTestLeafCertPEM(t, "flood7d.example.com", now.Add(30*24*time.Hour))
	port := reserveFreeTCPPort(t)
	_, err := ms.Apply(context.Background(), []proto.MirrorSyncItem{
		{ID: 88, Domain: "flood7d.example.com", ListenPort: port, CertPEM: cert, KeyPEM: key, SubPrefix: "sub"},
	})
	require.NoError(t, err)

	cli := newMirrorHTTPClient(t, pool, "flood7d.example.com", ms.BoundAddr(port))
	defer cli.CloseIdleConnections()
	baseURL := "https://flood7d.example.com:" + strconv.Itoa(port)

	// 1. Warm cache with live 200 OK.
	resp, err := cli.Get(baseURL + "/sub/token-7d-abcdef123456?format=vless")
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, resp.Header.Get(HeaderMirrorCache))
	assert.Equal(t, "vless://cached-7d-payload", string(body))

	// 2. Advance clock by 6d23h (still within 7-day MaxMirrorCacheStaleTTL) and saturate MaxUpstreamConns (2).
	clockMu.Lock()
	curNow = now.Add(MaxMirrorCacheStaleTTL - time.Hour)
	clockMu.Unlock()

	slowDone := make(chan struct{}, 2)
	for i := range 2 {
		go func(idx int) {
			defer func() { slowDone <- struct{}{} }()
			r, rerr := cli.Get(baseURL + "/sub/slow-token-" + strconv.Itoa(idx) + "?format=vless")
			if r != nil {
				_, _ = io.Copy(io.Discard, r.Body)
				_ = r.Body.Close()
			}
			_ = rerr
		}(i)
	}
	<-slowStarted
	<-slowStarted

	// 3. MED-01: Excess requests during upstream semaphore saturation MUST return 503 and NEVER serve stale cache.
	hitsBeforeFlood := upstreamHits.Load()
	for range 3 {
		r, rerr := cli.Get(baseURL + "/sub/token-7d-abcdef123456?format=vless")
		require.NoError(t, rerr)
		b, berr := io.ReadAll(r.Body)
		_ = r.Body.Close()
		require.NoError(t, berr)
		assert.Equal(t, http.StatusServiceUnavailable, r.StatusCode)
		assert.Empty(t, r.Header.Get(HeaderMirrorCache))
		assert.NotContains(t, string(b), "vless://cached-7d-payload")
	}
	assert.Equal(t, hitsBeforeFlood, upstreamHits.Load(), "shed flood requests must not dial upstream")

	unlockSlow()
	<-slowDone
	<-slowDone

	// 4. Genuine upstream outage still serves stale cache up to 7-day MaxMirrorCacheStaleTTL,
	// and stops serving past 7 days (502 Bad Gateway).
	dialFail.Store(true)
	ms.CloseUpstreamIdleConnections()
	staleResp, err := cli.Get(baseURL + "/sub/token-7d-abcdef123456?format=vless")
	require.NoError(t, err)
	staleBody, err := io.ReadAll(staleResp.Body)
	_ = staleResp.Body.Close()
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, staleResp.StatusCode)
	assert.Equal(t, "STALE", staleResp.Header.Get(HeaderMirrorCache))
	assert.Equal(t, "vless://cached-7d-payload", string(staleBody))

	clockMu.Lock()
	curNow = now.Add(MaxMirrorCacheStaleTTL + time.Minute)
	clockMu.Unlock()
	expiredResp, err := cli.Get(baseURL + "/sub/token-7d-abcdef123456?format=vless")
	require.NoError(t, err)
	_ = expiredResp.Body.Close()
	assert.Equal(t, http.StatusBadGateway, expiredResp.StatusCode)
}

func TestFormatMirrorBindErrorDiagnostics(t *testing.T) {
	t.Parallel()

	inUseErr := formatMirrorBindError(8443, "port 8443", errors.New("listen tcp :8443: bind: address already in use"))
	require.ErrorIs(t, inUseErr, ErrMirrorBind)
	assert.Contains(t, inUseErr.Error(), "already bound")

	permErr := formatMirrorBindError(443, "port 443", errors.New("listen tcp :443: bind: permission denied"))
	require.ErrorIs(t, permErr, ErrMirrorBind)
	assert.Contains(t, permErr.Error(), "CAP_NET_BIND_SERVICE")
}
