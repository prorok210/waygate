package sync

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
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
	syncErr               error
	challengeErr          error
	healthErr             error
	forceNotRunningID     int64
}

var _ MirrorAgentClient = (*fakeMirrorAgentClient)(nil)

func (f *fakeMirrorAgentClient) Health(ctx context.Context) (*proto.HealthResponse, error) {
	f.syncMu.Lock()
	herr := f.healthErr
	ms := f.mirrorSupported
	priv := f.canBindPrivilegedPort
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
	return base, nil
}

func (f *fakeMirrorAgentClient) SyncMirrors(_ context.Context, req *proto.SyncMirrorsRequest) (*proto.SyncMirrorsResponse, error) {
	f.syncMu.Lock()
	defer f.syncMu.Unlock()
	cp := proto.SyncMirrorsRequest{
		Mirrors:           append([]proto.MirrorSyncItem(nil), req.Mirrors...),
		SNIMux:            req.SNIMux,
		HAProxyMirrorPort: req.HAProxyMirrorPort,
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
			ListenPort: item.ListenPort,
			Running:    running,
			LastError:  lastErr,
		}
	}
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

	// Hysteresis: 1st and 2nd failure keep mirror active (no premature flapping).
	probeStatus.Store(http.StatusServiceUnavailable)
	mgr.runHealthPass(ctx)
	m1, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, m1.Status)
	assert.Equal(t, 1, m1.ConsecutiveFailures)

	mgr.runHealthPass(ctx)
	m2, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusActive, m2.Status)
	assert.Equal(t, 2, m2.ConsecutiveFailures)

	// 3rd consecutive failure degrades mirror and excludes it from effective URLs.
	mgr.runHealthPass(ctx)
	m3, err := mgr.GetMirror(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, store.MirrorStatusDegraded, m3.Status)
	assert.Equal(t, 3, m3.ConsecutiveFailures)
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
			cur.Status == store.MirrorStatusProvisioning &&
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
