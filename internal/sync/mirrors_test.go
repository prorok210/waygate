package sync

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

type fakeMirrorAgentClient struct {
	*fakeLifecycleAgentClient

	syncMu                sync.Mutex
	mirrorSupported       bool
	canBindPrivilegedPort bool
	syncCalls             []proto.SyncMirrorsRequest
	challengeCalls        []proto.MirrorACMEChallengeRequest
	invalidateCalls       []string
	syncErr               error
	challengeErr          error
	healthErr             error
	forceNotRunningID     int64
	lastStatuses          []proto.MirrorRuntimeStatus
}

var (
	_ MirrorAgentClient            = (*fakeMirrorAgentClient)(nil)
	_ MirrorCacheInvalidatorClient = (*fakeMirrorAgentClient)(nil)
)

func (f *fakeMirrorAgentClient) Health(ctx context.Context) (*proto.HealthResponse, error) {
	f.syncMu.Lock()
	herr := f.healthErr
	ms := f.mirrorSupported
	priv := f.canBindPrivilegedPort
	statuses := append([]proto.MirrorRuntimeStatus(nil), f.lastStatuses...)
	f.syncMu.Unlock()
	if herr != nil {
		return nil, herr
	}
	base, err := f.fakeLifecycleAgentClient.Health(ctx)
	if err != nil {
		return nil, err
	}
	base.MirrorSupported = ms
	base.CanBindPrivilegedPort = priv
	base.Mirrors = statuses
	return base, nil
}

func (f *fakeMirrorAgentClient) SyncMirrors(_ context.Context, req *proto.SyncMirrorsRequest) (*proto.SyncMirrorsResponse, error) {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	cp := proto.SyncMirrorsRequest{
		Mirrors:           append([]proto.MirrorSyncItem(nil), req.Mirrors...),
		HAProxyMirrorPort: req.HAProxyMirrorPort,
		CacheEpoch:        req.CacheEpoch,
		FlushCache:        req.FlushCache,
	}
	f.syncCalls = append(f.syncCalls, cp)
	if f.syncErr != nil {
		return nil, f.syncErr
	}
	resp := &proto.SyncMirrorsResponse{
		Mirrors: make([]proto.MirrorRuntimeStatus, len(req.Mirrors)),
	}
	for i, item := range req.Mirrors {
		running := item.ID != f.forceNotRunningID
		lastErr := ""
		if !running {
			lastErr = "forced runtime failure"
		}
		resp.Mirrors[i] = proto.MirrorRuntimeStatus{
			ID:         item.ID,
			Domain:     item.Domain,
			ListenMode: item.ListenMode,
			ListenPort: item.ListenPort,
			Running:    running,
			LastError:  lastErr,
		}
	}
	f.lastStatuses = append([]proto.MirrorRuntimeStatus(nil), resp.Mirrors...)
	return resp, nil
}

func (f *fakeMirrorAgentClient) SetMirrorACMEChallenge(
	_ context.Context,
	req *proto.MirrorACMEChallengeRequest,
) (*proto.MirrorACMEChallengeResponse, error) {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	if f.challengeErr != nil {
		return nil, f.challengeErr
	}
	f.challengeCalls = append(f.challengeCalls, *req)
	return &proto.MirrorACMEChallengeResponse{
		Active: req.Action == proto.ACMEChallengeActionSet,
		Domain: req.Domain,
	}, nil
}

func (f *fakeMirrorAgentClient) InvalidateMirrorCache(
	_ context.Context,
	req *proto.InvalidateMirrorCacheRequest,
) (*proto.InvalidateMirrorCacheResponse, error) {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	if req != nil {
		f.invalidateCalls = append(f.invalidateCalls, req.TokenHash)
	}
	return &proto.InvalidateMirrorCacheResponse{OK: true}, nil
}

func (f *fakeMirrorAgentClient) invalidatedHashes() []string {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	out := make([]string, len(f.invalidateCalls))
	copy(out, f.invalidateCalls)
	return out
}

func (f *fakeMirrorAgentClient) lastSyncRequest() (proto.SyncMirrorsRequest, bool) {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	if len(f.syncCalls) == 0 {
		return proto.SyncMirrorsRequest{}, false
	}
	return f.syncCalls[len(f.syncCalls)-1], true
}

type mirrorTestClientFactory struct {
	mu      sync.Mutex
	byNode  map[int64]AgentClient
	offline map[int64]bool
}

func (f *mirrorTestClientFactory) ClientForNode(node store.Node) (AgentClient, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline[node.ID] {
		return nil, errors.New("tunnel offline")
	}
	cli, ok := f.byNode[node.ID]
	if !ok {
		return nil, errors.New("unknown node client")
	}
	return cli, nil
}

func generateSyncTestCertPEM(t *testing.T, dnsName string, notBefore, notAfter time.Time) (string, string, tls.Certificate, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pair.Leaf = leaf

	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return certPEM, keyPEM, pair, pool
}

func startFakeMirrorHealthServer(t *testing.T, pair tls.Certificate, statusFn func() int) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{pair},
	}
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(statusFn())
		}),
	}
	tlsLn := tls.NewListener(ln, tlsCfg)
	go func() { _ = srv.Serve(tlsLn) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return ln.Addr().String()
}

func createMirrorTestNode(t *testing.T, st *store.Store, name, mode string) *store.Node {
	t.Helper()
	node := &store.Node{
		Name:             name,
		ConnectionMode:   mode,
		AgentID:          "agent-" + name,
		AgentAddr:        "192.0.2.50:9223",
		PublicIPv4:       "192.0.2.50",
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeManaged,
		Enabled:          true,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		RealityMode:      "self_steal",
	}
	require.NoError(t, st.CreateNode(context.Background(), node))
	return node
}

func TestMirrorManagerValidationAndEncryption(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	revNode := createMirrorTestNode(t, st, "rev-node", store.NodeConnectionModeReverse)
	directNode := createMirrorTestNode(t, st, "direct-node", store.NodeConnectionModeDirect)

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(nodeID int64) bool { return nodeID == revNode.ID },
	})
	require.NoError(t, err)
	defer mgr.Close()

	now := time.Now().UTC()
	validCert, validKey, _, _ := generateSyncTestCertPEM(t, "m1.example.com", now.Add(-time.Hour), now.Add(30*24*time.Hour))
	expiredCert, expiredKey, _, _ := generateSyncTestCertPEM(t, "m1.example.com", now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	wrongDomainCert, wrongDomainKey, _, _ := generateSyncTestCertPEM(t, "other.example.com", now.Add(-time.Hour), now.Add(24*time.Hour))

	// Direct node rejected.
	_, err = mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: directNode.ID, Domain: "m1.example.com", ListenPort: 2096, CertPEM: validCert, KeyPEM: validKey,
	})
	require.ErrorIs(t, err, ErrMirrorNodeNotReverse)

	// Invalid domains and Stage 2/3 unsupported modes rejected.
	for _, bad := range []CreateMirrorInput{
		{NodeID: revNode.ID, Domain: "192.0.2.1", ListenPort: 2096, CertPEM: validCert, KeyPEM: validKey},
		{NodeID: revNode.ID, Domain: "localhost", ListenPort: 2096, CertPEM: validCert, KeyPEM: validKey},
		{NodeID: revNode.ID, Domain: "m1.example.com", ListenMode: "reverse_proxy", ListenPort: 2096, CertPEM: validCert, KeyPEM: validKey},
		{NodeID: revNode.ID, Domain: "m1.example.com", TLSMode: "acme_http01", ListenPort: 2096, CertPEM: validCert, KeyPEM: validKey},
		{NodeID: revNode.ID, Domain: "m1.example.com", ListenPort: 2096, CertPEM: expiredCert, KeyPEM: expiredKey},
		{NodeID: revNode.ID, Domain: "m1.example.com", ListenPort: 2096, CertPEM: wrongDomainCert, KeyPEM: wrongDomainKey},
	} {
		_, cerr := mgr.CreateMirror(ctx, bad)
		require.ErrorIs(t, cerr, ErrMirrorInvalid)
	}

	// Valid creation stores encrypted key (never plaintext) and metadata.
	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID:     revNode.ID,
		Domain:     "M1.Example.COM.",
		ListenPort: 2096,
		CertPEM:    validCert,
		KeyPEM:     validKey,
	})
	require.NoError(t, err)
	assert.Equal(t, "m1.example.com", created.Domain)
	assert.Equal(t, store.MirrorListenModeDedicatedPort, created.ListenMode)
	assert.Equal(t, store.MirrorTLSModeCustomPEM, created.TLSMode)
	assert.NotEmpty(t, created.KeyPEMEnc)
	assert.NotContains(t, string(created.KeyPEMEnc), "PRIVATE KEY")
	assert.NotEmpty(t, created.CertFingerprint)
	assert.Equal(t, "m1.example.com", created.CertIssuer)
}

func TestMirrorManagerPreflightAndCapabilities(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-preflight", store.NodeConnectionModeReverse)

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: false,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ResolveIPs: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("198.51.100.20")}, nil
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	now := time.Now().UTC()
	cert, key, _, _ := generateSyncTestCertPEM(t, "preflight.example.com", now.Add(-time.Hour), now.Add(24*time.Hour))

	// Port 443 fails preflight when CanBindPrivilegedPort == false.
	res443, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID: revNode.ID, Domain: "preflight.example.com", ListenPort: 443, CertPEM: cert, KeyPEM: key,
	})
	require.NoError(t, err)
	assert.False(t, res443.OK)
	assert.True(t, res443.NodeOnline)
	assert.True(t, res443.MirrorSupported)
	assert.False(t, res443.CanBindPrivilegedPort)
	assert.Equal(t, []string{"198.51.100.20"}, res443.ResolvedIPs)
	assert.NotEmpty(t, res443.Errors)

	// Port 2096 passes preflight cleanly.
	res2096, err := mgr.PreflightMirror(ctx, MirrorPreflightInput{
		NodeID: revNode.ID, Domain: "preflight.example.com", ListenPort: 2096, CertPEM: cert, KeyPEM: key,
	})
	require.NoError(t, err)
	assert.True(t, res2096.OK)
	assert.Empty(t, res2096.Errors)
}

func TestMirrorManagerHealthHysteresisFailoverAndTunnelRecovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-ha", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	certPEM, keyPEM, pair, _ := generateSyncTestCertPEM(t, "ha.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))

	var probeStatus atomic.Int32
	probeStatus.Store(http.StatusOK)
	healthSrvAddr := startFakeMirrorHealthServer(t, pair, func() int {
		return int(probeStatus.Load())
	})

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	var tunnelOnline atomic.Bool
	tunnelOnline.Store(true)

	var effMu sync.Mutex
	var lastEffective []string
	var updatedCount atomic.Int32
	prefix := "subv2"

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return tunnelOnline.Load() },
		SubPrefixFunc:    func() string { return prefix },
		OnEffectiveMirrorsChanged: func(urls []string) {
			effMu.Lock()
			lastEffective = append([]string(nil), urls...)
			effMu.Unlock()
		},
		OnMirrorsUpdated: func() {
			updatedCount.Add(1)
		},
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(dCtx, network, healthSrvAddr)
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Create returns immediately in provisioning, then async job reconciles node with decrypted key & current subPrefix -> probes -> active.
	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "ha.example.com", ListenPort: 2096, CertPEM: certPEM, KeyPEM: keyPEM,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)

	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		if gerr != nil || cur.Status != store.MirrorStatusActive {
			return false
		}
		effMu.Lock()
		okEff := len(lastEffective) == 1 && lastEffective[0] == "https://ha.example.com:2096"
		effMu.Unlock()
		return okEff
	}, 3*time.Second, 15*time.Millisecond)

	syncReq, ok := fakeCli.lastSyncRequest()
	require.True(t, ok)
	require.Len(t, syncReq.Mirrors, 1)
	assert.Equal(t, "subv2", syncReq.Mirrors[0].SubPrefix)
	assert.Contains(t, syncReq.Mirrors[0].KeyPEM, "EC PRIVATE KEY")

	// Hysteresis: 1st and 2nd failure on a previously active mirror transition to degraded
	// while keeping the mirror in EffectiveMirrorURLs (no premature failover flapping).
	probeStatus.Store(http.StatusServiceUnavailable)
	mgr.runHealthPass(ctx)
	m1, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDegraded, m1.Status)
	assert.Equal(t, 1, m1.ConsecutiveFailures)
	effMu.Lock()
	assert.Equal(t, []string{"https://ha.example.com:2096"}, lastEffective)
	effMu.Unlock()

	mgr.runHealthPass(ctx)
	m2, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDegraded, m2.Status)
	assert.Equal(t, 2, m2.ConsecutiveFailures)
	effMu.Lock()
	assert.Equal(t, []string{"https://ha.example.com:2096"}, lastEffective)
	effMu.Unlock()

	// 3rd consecutive failure reaches mirrorFailureHysteresis -> transitions to error and excludes from effective URLs.
	mgr.runHealthPass(ctx)
	m3, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, m3.Status)
	assert.Equal(t, 3, m3.ConsecutiveFailures)
	effMu.Lock()
	assert.Empty(t, lastEffective)
	effMu.Unlock()

	// Subsequent failures remain error (never downgraded back to degraded).
	mgr.runHealthPass(ctx)
	m3b, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, m3b.Status)
	assert.Equal(t, 4, m3b.ConsecutiveFailures)
	effMu.Lock()
	assert.Empty(t, lastEffective)
	effMu.Unlock()

	// Health recovery -> back to active & re-included in effective URLs.
	probeStatus.Store(http.StatusOK)
	mgr.runHealthPass(ctx)
	m4, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, m4.Status)
	assert.Equal(t, 0, m4.ConsecutiveFailures)
	effMu.Lock()
	assert.Equal(t, []string{"https://ha.example.com:2096"}, lastEffective)
	effMu.Unlock()

	// Tunnel disconnect -> immediately transitions to error and removes from effective URLs.
	tunnelOnline.Store(false)
	mgr.OnNodeTunnelChange(revNode.ID, false)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		if gerr != nil || cur.Status != store.MirrorStatusError {
			return false
		}
		effMu.Lock()
		empty := len(lastEffective) == 0
		effMu.Unlock()
		return empty
	}, 3*time.Second, 15*time.Millisecond)

	// Tunnel reconnect -> reconciles node and restores active status and effective URLs.
	tunnelOnline.Store(true)
	mgr.OnNodeTunnelChange(revNode.ID, true)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		if gerr != nil || cur.Status != store.MirrorStatusActive {
			return false
		}
		effMu.Lock()
		restored := len(lastEffective) == 1 && lastEffective[0] == "https://ha.example.com:2096"
		effMu.Unlock()
		return restored
	}, 3*time.Second, 15*time.Millisecond)

	// Prefix change re-syncs node immediately.
	prefix = "customp"
	mgr.OnSubPrefixChanged(ctx)
	syncAfter, ok := fakeCli.lastSyncRequest()
	require.True(t, ok)
	require.Len(t, syncAfter.Mirrors, 1)
	assert.Equal(t, "customp", syncAfter.Mirrors[0].SubPrefix)
	assert.Positive(t, updatedCount.Load())
}

func TestMirrorManagerTLSPinningSystemRootsAndSSRFGuard(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-tls", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	storedCert, storedKey, _, _ := generateSyncTestCertPEM(t, "pin.example.com", now.Add(-time.Hour), now.Add(24*time.Hour))
	_, _, roguePair, roguePool := generateSyncTestCertPEM(t, "pin.example.com", now.Add(-time.Hour), now.Add(24*time.Hour))
	rogueAddr := startFakeMirrorHealthServer(t, roguePair, func() int { return http.StatusOK })

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.6.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	// 1. Rogue self-signed cert NOT matching stored cert or SystemRoots must fail TLS check.
	mgrPinned, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		SystemRoots:      x509.NewCertPool(),
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(dCtx, network, rogueAddr)
		},
	})
	require.NoError(t, err)
	defer mgrPinned.Close()

	mir, err := mgrPinned.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "pin.example.com", ListenPort: 2096, CertPEM: storedCert, KeyPEM: storedKey,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, mir.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgrPinned.GetMirror(ctx, mir.ID)
		return gerr == nil &&
			!mgrPinned.isProvisioningInFlight(mir.ID) &&
			cur.Status == store.MirrorStatusError &&
			strings.Contains(cur.LastError, "matches neither system CAs nor pinned")
	}, 3*time.Second, 15*time.Millisecond)

	// 2. When SystemRoots trusts the presented edge certificate (Cloudflare proxy scenario), probe succeeds.
	mgrSystem, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		SystemRoots:      roguePool,
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(dCtx, network, rogueAddr)
		},
	})
	require.NoError(t, err)
	defer mgrSystem.Close()

	checked, err := mgrSystem.CheckMirror(ctx, mir.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, checked.Status)

	// 3. SSRF guard blocks probing domains that resolve to private/loopback IPs when AllowPrivateHealthcheck == false.
	mgrSSRF, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ResolveIPs: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	require.NoError(t, err)
	defer mgrSSRF.Close()

	_, probeErr := mgrSSRF.probeHTTPS(ctx, *checked)
	require.Error(t, probeErr)
	assert.Contains(t, strings.ToLower(probeErr.Error()), "ssrf")
}

type fakeTimeoutNetError struct {
	msg string
}

func (e fakeTimeoutNetError) Error() string   { return e.msg }
func (e fakeTimeoutNetError) Timeout() bool   { return true }
func (e fakeTimeoutNetError) Temporary() bool { return true }

func TestMirrorManagerBindFailureNotOverwrittenByHealthLoopAndCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-bind-conflict", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	certPEM, keyPEM, pair, _ := generateSyncTestCertPEM(t, "bind.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	healthSrvAddr := startFakeMirrorHealthServer(t, pair, func() int { return http.StatusOK })

	const bindErrMsg = "HTTP 422 mirror_bind_failed: listen tcp :2096: bind: address already in use"
	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
		syncErr:               errors.New(bindErrMsg),
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	var probeCalls atomic.Int32
	var allowHealthyDial atomic.Bool
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		CheckInterval:    20 * time.Millisecond,
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			probeCalls.Add(1)
			if !allowHealthyDial.Load() {
				return nil, errors.New("remote error: tls: unrecognized name")
			}
			var d net.Dialer
			return d.DialContext(dCtx, network, healthSrvAddr)
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "bind.example.com", ListenPort: 2096, CertPEM: certPEM, KeyPEM: keyPEM,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		return gerr == nil &&
			!mgr.isProvisioningInFlight(created.ID) &&
			cur.Status == store.MirrorStatusError &&
			strings.Contains(cur.LastError, "bind: address already in use")
	}, 3*time.Second, 15*time.Millisecond)
	assert.Equal(t, int32(0), probeCalls.Load(), "external probe must not run when agent bind failed")

	// RunHealthLoop ticks must NOT probe externally, downgrade error->degraded, or clobber last_error.
	loopCtx, stopLoop := context.WithCancel(ctx)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		mgr.RunHealthLoop(loopCtx)
	}()
	require.Eventually(t, func() bool {
		fakeCli.syncMu.Lock()
		n := len(fakeCli.syncCalls)
		fakeCli.syncMu.Unlock()
		return n >= 4
	}, 2*time.Second, 15*time.Millisecond)
	stopLoop()
	<-loopDone

	afterLoop, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, afterLoop.Status)
	assert.Contains(t, afterLoop.LastError, "bind: address already in use")
	assert.NotContains(t, afterLoop.LastError, "unrecognized name")
	assert.Equal(t, int32(0), probeCalls.Load())

	// Manual CheckMirror must also preserve the agent bind error without probing externally.
	checked, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, checked.Status)
	assert.Contains(t, checked.LastError, "bind: address already in use")
	assert.Equal(t, int32(0), probeCalls.Load())

	// Once the port conflict is resolved on the node, the next health pass reconciles, probes, and recovers to active.
	fakeCli.syncMu.Lock()
	fakeCli.syncErr = nil
	fakeCli.syncMu.Unlock()
	allowHealthyDial.Store(true)

	mgr.runHealthPass(ctx)
	recovered, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, recovered.Status)
	assert.Equal(t, 0, recovered.ConsecutiveFailures)
	assert.Empty(t, recovered.LastError)
	assert.Positive(t, probeCalls.Load())
}

func TestMirrorManagerPartialRollbackProbesRunningMirrorAndPreservesFailedBind(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-partial", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	certA, keyA, pairA, _ := generateSyncTestCertPEM(t, "good.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	certB, keyB, _, _ := generateSyncTestCertPEM(t, "conflict.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	srvA := startFakeMirrorHealthServer(t, pairA, func() int { return http.StatusOK })

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	var probedGood, probedConflict atomic.Int32
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ProbeDialFn: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			if strings.HasPrefix(addr, "good.example.com:") {
				probedGood.Add(1)
				var d net.Dialer
				return d.DialContext(dCtx, network, srvA)
			}
			probedConflict.Add(1)
			return nil, errors.New("remote error: tls: unrecognized name")
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	mirrorA, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "good.example.com", ListenPort: 8443, CertPEM: certA, KeyPEM: keyA,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, mirrorA.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, mirrorA.ID)
		return gerr == nil && !mgr.isProvisioningInFlight(mirrorA.ID) && cur.Status == store.MirrorStatusActive
	}, 3*time.Second, 15*time.Millisecond)

	// Adding mirror B fails bind on :2096, leaving mirror A running on agent (partial rollback).
	fakeCli.syncMu.Lock()
	fakeCli.syncErr = errors.New("HTTP 422 mirror_bind_failed: listen tcp :2096: bind: address already in use")
	fakeCli.syncMu.Unlock()

	mirrorB, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "conflict.example.com", ListenPort: 2096, CertPEM: certB, KeyPEM: keyB,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, mirrorB.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, mirrorB.ID)
		return gerr == nil &&
			!mgr.isProvisioningInFlight(mirrorB.ID) &&
			cur.Status == store.MirrorStatusError &&
			strings.Contains(cur.LastError, "bind: address already in use")
	}, 3*time.Second, 15*time.Millisecond)

	beforeGood := probedGood.Load()
	mgr.runHealthPass(ctx)
	mgr.runHealthPass(ctx)

	gotA, err := mgr.GetMirror(ctx, mirrorA.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, gotA.Status)
	assert.Greater(t, probedGood.Load(), beforeGood, "already-running mirror A must still be probed")

	gotB, err := mgr.GetMirror(ctx, mirrorB.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, gotB.Status)
	assert.Contains(t, gotB.LastError, "bind: address already in use")
	assert.Equal(t, int32(0), probedConflict.Load(), "failed-bind mirror B must never be probed externally")
}

func TestMirrorManagerNotRunningAgentStatusSkipsExternalProbe(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-not-running", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	certPEM, keyPEM, _, _ := generateSyncTestCertPEM(t, "stopped.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
		forceNotRunningID:     1,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	var probeCalls atomic.Int32
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ProbeDialFn: func(context.Context, string, string) (net.Conn, error) {
			probeCalls.Add(1)
			return nil, errors.New("connection refused")
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "stopped.example.com", ListenPort: 8443, CertPEM: certPEM, KeyPEM: keyPEM,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		return gerr == nil &&
			!mgr.isProvisioningInFlight(created.ID) &&
			cur.Status == store.MirrorStatusError &&
			cur.LastError == "forced runtime failure"
	}, 3*time.Second, 15*time.Millisecond)
	assert.Equal(t, int32(0), probeCalls.Load())

	mgr.runHealthPass(ctx)
	checked, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, checked.Status)
	assert.Equal(t, "forced runtime failure", checked.LastError)
	assert.Equal(t, int32(0), probeCalls.Load())
}

func TestMirrorManagerUnreachableProvisioningAndTimeoutFirewallHint(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-firewall", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	longDomain := "very-long-mirror-subdomain-for-firewall-check.example.com"
	certTimeout, keyTimeout, _, _ := generateSyncTestCertPEM(t, longDomain, now.Add(-time.Hour), now.Add(48*time.Hour))
	certRefused, keyRefused, _, _ := generateSyncTestCertPEM(t, "refused.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ProbeDialFn: func(_ context.Context, _ string, addr string) (net.Conn, error) {
			if strings.HasPrefix(addr, longDomain+":") {
				return nil, context.DeadlineExceeded
			}
			return nil, errors.New("dial tcp 198.51.100.50:2096: connect: connection refused")
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// 1. Timeout immediately after provisioning -> status=error with firewall hint mentioning TCP port 8443.
	mirTimeout, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: longDomain, ListenPort: 8443, CertPEM: certTimeout, KeyPEM: keyTimeout,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, mirTimeout.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, mirTimeout.ID)
		return gerr == nil && !mgr.isProvisioningInFlight(mirTimeout.ID) && cur.Status == store.MirrorStatusError
	}, 3*time.Second, 15*time.Millisecond)
	mirTimeout, err = mgr.GetMirror(ctx, mirTimeout.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, mirTimeout.Status)
	assert.Equal(t, 1, mirTimeout.ConsecutiveFailures)
	assert.Contains(t, mirTimeout.LastError, "incoming TCP port 8443")
	assert.Contains(t, mirTimeout.LastError, "firewall")
	assert.LessOrEqual(t, len([]rune(mirTimeout.LastError)), maxReconcileReasonRunes)

	// 10+ consecutive failures remain status=error (never stuck in degraded).
	for i := 0; i < 12; i++ {
		mgr.runHealthPass(ctx)
	}
	afterTimeout, err := mgr.GetMirror(ctx, mirTimeout.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, afterTimeout.Status)
	assert.Equal(t, 13, afterTimeout.ConsecutiveFailures)
	assert.Contains(t, afterTimeout.LastError, "incoming TCP port 8443")

	// 2. Non-timeout failure (connection refused) -> status=error immediately after provisioning, without timeout firewall hint.
	mirRefused, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "refused.example.com", ListenPort: 2096, CertPEM: certRefused, KeyPEM: keyRefused,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, mirRefused.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, mirRefused.ID)
		return gerr == nil && !mgr.isProvisioningInFlight(mirRefused.ID) && cur.Status == store.MirrorStatusError
	}, 3*time.Second, 15*time.Millisecond)
	mirRefused, err = mgr.GetMirror(ctx, mirRefused.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, mirRefused.Status)
	assert.Contains(t, mirRefused.LastError, "connection refused")
	assert.NotContains(t, mirRefused.LastError, "host firewall")

	// 3. Direct helper verification: net.Error timeout gets hint only when agentRunning == true; context.Canceled never does.
	netTimeoutHint := formatMirrorProbeError(*mirTimeout, fakeTimeoutNetError{msg: "dial tcp 198.51.100.50:8443: i/o timeout"}, true)
	assert.Contains(t, netTimeoutHint, "incoming TCP port 8443")
	assert.Contains(t, netTimeoutHint, "i/o timeout")
	noAgentHint := formatMirrorProbeError(*mirTimeout, context.DeadlineExceeded, false)
	assert.NotContains(t, noAgentHint, "agent listener is running")
	canceledMsg := formatMirrorProbeError(*mirTimeout, context.Canceled, true)
	assert.NotContains(t, canceledMsg, "host firewall")
}

func TestPopulateMirrorSnapshotMetricsAndEffectiveMirrorURLsSync(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	node := createMirrorTestNode(t, st, "rev-metrics-sync", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	makeMirror := func(domain string, port int, enabled bool, status string) *store.SubscriptionMirror {
		cert, key, _, _ := generateSyncTestCertPEM(t, domain, now.Add(-time.Hour), now.Add(48*time.Hour))
		encKey, err := box.EncryptWithAAD([]byte(key), []byte(mirrorKeyAAD))
		require.NoError(t, err)
		exp := now.Add(48 * time.Hour)
		m, err := st.CreateMirror(ctx, &store.SubscriptionMirror{
			NodeID:       node.ID,
			Domain:       domain,
			ListenMode:   store.MirrorListenModeDedicatedPort,
			ListenPort:   port,
			TLSMode:      store.MirrorTLSModeCustomPEM,
			CertPEM:      cert,
			KeyPEMEnc:    encKey,
			CertNotAfter: &exp,
			Enabled:      enabled,
			Status:       status,
		})
		require.NoError(t, err)
		return m
	}

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
		},
		mirrorSupported: true,
	}
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:   st,
		Box:     box,
		Clients: &mirrorTestClientFactory{byNode: map[int64]AgentClient{node.ID: fakeCli}},
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Disabled only -> MirrorsUnconfigured.
	makeMirror("off.example.com", 2053, false, store.MirrorStatusDisabled)
	snap := &metrics.NodeSnapshot{NodeID: node.ID}
	PopulateMirrorSnapshotMetrics(ctx, st, now, snap)
	assert.True(t, snap.MirrorsUnconfigured)
	assert.Nil(t, snap.MirrorDown)

	// Degraded (transient hysteresis) + active + provisioning -> MirrorDown=false; active listed before degraded in EffectiveMirrorURLs.
	makeMirror("deg.example.com", 2083, true, store.MirrorStatusDegraded)
	makeMirror("act.example.com", 2087, true, store.MirrorStatusActive)
	makeMirror("prov.example.com", 2096, true, store.MirrorStatusProvisioning)

	PopulateMirrorSnapshotMetrics(ctx, st, now, snap)
	assert.False(t, snap.MirrorsUnconfigured)
	require.NotNil(t, snap.MirrorDown)
	assert.False(t, *snap.MirrorDown, "transient degraded or provisioning mirrors must not trigger critical mirror_down")

	urls, err := mgr.EffectiveMirrorURLs(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"https://act.example.com:2087", "https://deg.example.com:2083"}, urls)

	// Error mirror -> excluded from EffectiveMirrorURLs and flips MirrorDown=true.
	makeMirror("err.example.com", 8443, true, store.MirrorStatusError)
	PopulateMirrorSnapshotMetrics(ctx, st, now, snap)
	require.NotNil(t, snap.MirrorDown)
	assert.True(t, *snap.MirrorDown)

	urls, err = mgr.EffectiveMirrorURLs(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"https://act.example.com:2087", "https://deg.example.com:2083"}, urls)
}

func TestMirrorManagerTransientAgentRPCFailurePreservesHysteresisAndRealError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)
	revNode := createMirrorTestNode(t, st, "rev-rpc-glitch", store.NodeConnectionModeReverse)

	now := time.Now().UTC()
	certPEM, keyPEM, pair, _ := generateSyncTestCertPEM(t, "rpc.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	healthSrvAddr := startFakeMirrorHealthServer(t, pair, func() int { return http.StatusOK })

	fakeCli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
			agentVersion:        "0.7.0",
		},
		mirrorSupported:       true,
		canBindPrivilegedPort: true,
	}
	factory := &mirrorTestClientFactory{
		byNode:  map[int64]AgentClient{revNode.ID: fakeCli},
		offline: map[int64]bool{},
	}

	var probeCalls atomic.Int32
	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
		ProbeDialFn: func(dCtx context.Context, network, _ string) (net.Conn, error) {
			probeCalls.Add(1)
			var d net.Dialer
			return d.DialContext(dCtx, network, healthSrvAddr)
		},
	})
	require.NoError(t, err)
	defer mgr.Close()

	created, err := mgr.CreateMirror(ctx, CreateMirrorInput{
		NodeID: revNode.ID, Domain: "rpc.example.com", ListenPort: 8443, CertPEM: certPEM, KeyPEM: keyPEM,
	})
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusProvisioning, created.Status)
	require.Eventually(t, func() bool {
		cur, gerr := mgr.GetMirror(ctx, created.ID)
		return gerr == nil && !mgr.isProvisioningInFlight(created.ID) && cur.Status == store.MirrorStatusActive
	}, 3*time.Second, 15*time.Millisecond)
	probesBefore := probeCalls.Load()

	// Simulate transient RPC failure on both Health and SyncMirrors while tunnel session is still up.
	rpcErr := errors.New("agent rpc timeout")
	fakeCli.syncMu.Lock()
	fakeCli.healthErr = rpcErr
	fakeCli.syncErr = rpcErr
	fakeCli.syncMu.Unlock()

	// 1st failure via CheckMirror -> degraded (hysteresis preserved) with real RPC error, no external probe.
	m1, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDegraded, m1.Status)
	assert.Equal(t, 1, m1.ConsecutiveFailures)
	assert.Contains(t, m1.LastError, "agent rpc timeout")
	assert.NotContains(t, m1.LastError, "agent mirror listener is not running")
	assert.Equal(t, probesBefore, probeCalls.Load())

	// 2nd failure via OnNodeChanged (reconcileAndRunHealthPassForNode) -> stays degraded with real RPC error.
	mgr.OnNodeChanged(ctx, revNode.ID)
	m2, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDegraded, m2.Status)
	assert.Equal(t, 2, m2.ConsecutiveFailures)
	assert.Contains(t, m2.LastError, "agent rpc timeout")
	assert.NotContains(t, m2.LastError, "agent mirror listener is not running")
	assert.Equal(t, probesBefore, probeCalls.Load())

	// 3rd failure via CheckMirror -> crosses hysteresis threshold into error with real RPC error.
	m3, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, m3.Status)
	assert.Equal(t, 3, m3.ConsecutiveFailures)
	assert.Contains(t, m3.LastError, "agent rpc timeout")
	assert.Equal(t, probesBefore, probeCalls.Load())

	// 4th failure via CheckMirror & 5th via OnNodeChanged -> stay error without double-incrementing failures.
	m4, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, m4.Status)
	assert.Equal(t, 4, m4.ConsecutiveFailures)
	assert.Contains(t, m4.LastError, "agent rpc timeout")

	mgr.OnNodeChanged(ctx, revNode.ID)
	m5, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusError, m5.Status)
	assert.Equal(t, 5, m5.ConsecutiveFailures)
	assert.Contains(t, m5.LastError, "agent rpc timeout")
	assert.Equal(t, probesBefore, probeCalls.Load())

	// Recovery once agent RPC succeeds again.
	fakeCli.syncMu.Lock()
	fakeCli.healthErr = nil
	fakeCli.syncErr = nil
	fakeCli.syncMu.Unlock()

	recovered, err := mgr.CheckMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, recovered.Status)
	assert.Equal(t, 0, recovered.ConsecutiveFailures)
	assert.Empty(t, recovered.LastError)
	assert.Greater(t, probeCalls.Load(), probesBefore)
}

func TestMirrorManagerInvalidateTokenCacheFanout(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	nodeOnline := createMirrorTestNode(t, st, "rev-inv-online", store.NodeConnectionModeReverse)
	nodeOffline := createMirrorTestNode(t, st, "rev-inv-offline", store.NodeConnectionModeReverse)

	cliOnline := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
		},
		mirrorSupported: true,
	}
	cliOffline := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
		},
		mirrorSupported: true,
	}
	factory := &mirrorTestClientFactory{
		byNode: map[int64]AgentClient{
			nodeOnline.ID:  cliOnline,
			nodeOffline.ID: cliOffline,
		},
	}

	now := time.Now().UTC()
	cert1, key1, _, _ := generateSyncTestCertPEM(t, "inv1.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	cert2, key2, _, _ := generateSyncTestCertPEM(t, "inv2.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))

	encKey1, err := box.EncryptWithAAD([]byte(key1), []byte(mirrorKeyAAD))
	require.NoError(t, err)
	encKey2, err := box.EncryptWithAAD([]byte(key2), []byte(mirrorKeyAAD))
	require.NoError(t, err)

	_, err = st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID: nodeOnline.ID, Domain: "inv1.example.com", ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 8443, TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: cert1, KeyPEMEnc: encKey1,
		Enabled: true, Status: store.MirrorStatusActive,
	})
	require.NoError(t, err)
	_, err = st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID: nodeOffline.ID, Domain: "inv2.example.com", ListenMode: store.MirrorListenModeDedicatedPort,
		ListenPort: 8443, TLSMode: store.MirrorTLSModeCustomPEM, CertPEM: cert2, KeyPEMEnc: encKey2,
		Enabled: true, Status: store.MirrorStatusActive,
	})
	require.NoError(t, err)

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(nodeID int64) bool { return nodeID == nodeOnline.ID },
	})
	require.NoError(t, err)
	defer mgr.Close()

	// Sync online node before targeted invalidation to record the instance boot cacheEpoch.
	require.NoError(t, mgr.ReconcileNode(ctx, nodeOnline.ID))
	onlineBefore, ok := cliOnline.lastSyncRequest()
	require.True(t, ok)
	require.NotZero(t, onlineBefore.CacheEpoch)
	assert.False(t, onlineBefore.FlushCache)

	rawToken := "sub-token-to-invalidate-123456"
	wantSum := sha256.Sum256([]byte(rawToken))
	wantHash := hex.EncodeToString(wantSum[:])

	mgr.InvalidateTokenCache(rawToken)
	require.Eventually(t, func() bool {
		return len(cliOnline.invalidatedHashes()) == 1
	}, 3*time.Second, 15*time.Millisecond)
	assert.Equal(t, []string{wantHash}, cliOnline.invalidatedHashes())
	assert.Empty(t, cliOffline.invalidatedHashes(), "offline mirror node must be skipped")

	// Offline node MUST be queued for reconnect cache flush, while healthy online node's routine
	// SyncMirrors keeps the unchanged boot CacheEpoch and FlushCache=false (preserving unrelated cache).
	require.Eventually(t, func() bool {
		return mgr.nodeNeedsCacheFlush(nodeOffline.ID)
	}, 3*time.Second, 15*time.Millisecond)
	assert.False(t, mgr.nodeNeedsCacheFlush(nodeOnline.ID), "online node that succeeded invalidation should not need full flush")

	require.NoError(t, mgr.ReconcileNode(ctx, nodeOnline.ID))
	onlineAfter, ok := cliOnline.lastSyncRequest()
	require.True(t, ok)
	assert.Equal(t, onlineBefore.CacheEpoch, onlineAfter.CacheEpoch, "targeted invalidation must not bump global cacheEpoch for healthy online nodes")
	assert.False(t, onlineAfter.FlushCache, "healthy online node must not flush entire cache on routine SyncMirrors")

	mgr.OnNodeTunnelChange(nodeOffline.ID, true)
	require.Eventually(t, func() bool {
		req, ok := cliOffline.lastSyncRequest()
		return ok && req.FlushCache && req.CacheEpoch == onlineBefore.CacheEpoch
	}, 3*time.Second, 15*time.Millisecond)
	require.Eventually(t, func() bool {
		return !mgr.nodeNeedsCacheFlush(nodeOffline.ID)
	}, 3*time.Second, 15*time.Millisecond)

	firstSyncReq, ok := cliOffline.lastSyncRequest()
	require.True(t, ok)

	// A clean subsequent reconnect with NO missed invalidations sends the same CacheEpoch and FlushCache=false.
	prevCount := len(cliOffline.syncCalls)
	mgr.OnNodeTunnelChange(nodeOffline.ID, true)
	require.Eventually(t, func() bool {
		cliOffline.syncMu.Lock()
		defer cliOffline.syncMu.Unlock()
		return len(cliOffline.syncCalls) > prevCount
	}, 3*time.Second, 15*time.Millisecond)
	secondSyncReq, ok := cliOffline.lastSyncRequest()
	require.True(t, ok)
	assert.False(t, secondSyncReq.FlushCache, "clean reconnect without missed invalidations must not force FlushCache")
	assert.Equal(t, firstSyncReq.CacheEpoch, secondSyncReq.CacheEpoch, "clean reconnect must keep unchanged CacheEpoch")
}

func TestMirrorManagerInvalidateTokenCacheFailClosedOnTransientDBErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, box := openAgentFirstTestStoreAndBox(t)

	node := createMirrorTestNode(t, st, "rev-transient-db", store.NodeConnectionModeReverse)
	cli := &fakeMirrorAgentClient{
		fakeLifecycleAgentClient: &fakeLifecycleAgentClient{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray},
		},
		mirrorSupported: true,
	}
	factory := &mirrorTestClientFactory{
		byNode: map[int64]AgentClient{node.ID: cli},
	}

	mgr, err := NewMirrorManager(MirrorManagerConfig{
		Store:            st,
		Box:              box,
		Clients:          factory,
		HasTunnelSession: func(int64) bool { return true },
	})
	require.NoError(t, err)
	defer mgr.Close()

	req := &proto.InvalidateMirrorCacheRequest{TokenHash: strings.Repeat("ab", 32)}

	// 1. Deleted/non-existent node (store.ErrNotFound) returns true (no stale flush entry queued).
	assert.True(t, mgr.invalidateMirrorCacheOnNode(ctx, 999999, req))

	// 2. Transient DB/context error during GetNodeByID MUST return false so node is queued for flush.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	assert.False(t, mgr.invalidateMirrorCacheOnNode(canceledCtx, node.ID, req), "transient GetNodeByID error must fail closed and queue flush")

	// 3. Transient ListMirrors error during InvalidateTokenHashNow MUST bump global cacheEpoch
	//    so all mirror nodes flush fail-closed on their next SyncMirrors.
	epochBefore := mgr.cacheEpoch.Load()
	mgr.InvalidateTokenHashNow(canceledCtx, req.TokenHash)
	assert.Greater(t, mgr.cacheEpoch.Load(), epochBefore, "transient ListMirrors error must bump global cacheEpoch fail-closed")
}
