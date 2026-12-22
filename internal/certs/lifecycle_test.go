package certs

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
)

func TestKeyedLocker_AutoEvictsOnUnlockUnderConcurrency(t *testing.T) {
	locker := NewKeyedLocker()

	var wg sync.WaitGroup
	var counter atomic.Int64
	for id := int64(1); id <= 25; id++ {
		for range 8 {
			wg.Add(1)
			go func(key int64) {
				defer wg.Done()
				unlock := locker.Lock(key)
				counter.Add(1)
				unlock()
			}(id)
		}
	}
	wg.Wait()

	assert.Equal(t, int64(25*8), counter.Load())
	assert.Equal(t, 0, locker.Len(), "KeyedLocker must evict all map entries once unlocked")

	// TryLock rejects concurrent acquisition and cleans up ref immediately.
	unlock := locker.Lock(99)
	assert.Equal(t, 1, locker.Len())
	_, ok := locker.TryLock(99)
	assert.False(t, ok)
	unlock()
	assert.Equal(t, 0, locker.Len())
}

func TestBackoffTracker_ProgressionResetAndPruneExcept(t *testing.T) {
	bt := NewBackoffTracker(5*time.Minute, 20*time.Minute)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	assert.True(t, bt.Allow(1, now))
	next1 := bt.RecordFailure(1, now)
	assert.Equal(t, now.Add(5*time.Minute), next1)
	assert.False(t, bt.Allow(1, now.Add(4*time.Minute)))
	assert.True(t, bt.Allow(1, now.Add(5*time.Minute)))

	next2 := bt.RecordFailure(1, now.Add(5*time.Minute))
	assert.Equal(t, now.Add(15*time.Minute), next2) // +10m

	next3 := bt.RecordFailure(1, now.Add(15*time.Minute))
	assert.Equal(t, now.Add(35*time.Minute), next3) // +20m (capped)

	next4 := bt.RecordFailure(1, now.Add(35*time.Minute))
	assert.Equal(t, now.Add(55*time.Minute), next4) // still capped at 20m

	bt.RecordFailure(2, now)
	bt.RecordFailure(3, now)
	assert.Equal(t, 3, bt.Len())

	removed := bt.PruneExcept(map[int64]struct{}{2: {}})
	assert.Equal(t, 2, removed)
	assert.Equal(t, 1, bt.Len())

	bt.Reset(2)
	assert.Equal(t, 0, bt.Len())
}

type fakeNodeAgentResolver struct {
	syncErr error
	synced  atomic.Int32
}

func (f *fakeNodeAgentResolver) ResolveALPNChallengeAgent(_ store.Node) (ALPNChallengeAgent, error) {
	return f, nil
}

func (f *fakeNodeAgentResolver) ResolveTLSCertSyncAgent(_ store.Node) (TLSCertSyncAgent, error) {
	return f, nil
}

func (f *fakeNodeAgentResolver) SetMirrorACMEChallenge(_ context.Context, _ *proto.MirrorACMEChallengeRequest) (*proto.MirrorACMEChallengeResponse, error) {
	return &proto.MirrorACMEChallengeResponse{Active: true}, nil
}

func (f *fakeNodeAgentResolver) SyncTLSCerts(_ context.Context, _ *proto.SyncTLSCertsRequest) (*proto.SyncTLSCertsResponse, error) {
	f.synced.Add(1)
	if f.syncErr != nil {
		return nil, f.syncErr
	}
	return &proto.SyncTLSCertsResponse{}, nil
}

type fakeDNSResolver struct {
	prov ipmgmt.DNSProvider
}

func (f *fakeDNSResolver) ResolveDNSProvider(_ context.Context, _ int64) (ipmgmt.DNSProvider, error) {
	return f.prov, nil
}

type fakeIssuer struct {
	mu      sync.Mutex
	fail    bool
	notAft  time.Time
	calls   int
	lastReq IssueRequest
}

func (f *fakeIssuer) Issue(_ context.Context, req IssueRequest) (*IssuedCert, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastReq = req
	if f.fail {
		return nil, errors.New("simulated ACME error")
	}
	certPEM, keyPEM := generateSelfSignedTestCert(req.Domain, f.notAft)
	return &IssuedCert{
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		NotAfter:    f.notAft,
		Issuer:      "Test ACME CA",
		Fingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}, nil
}

func generateSelfSignedTestCert(domain string, notAfter time.Time) (string, []byte) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    notAfter.Add(-90 * 24 * time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return string(certPEM), keyPEM
}

func TestNodeTLSManager_SSEEventsALPNPort443AndEvictionOnDelete(t *testing.T) {
	st, box := openTestBoxAndStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	prov := &store.Provider{
		Name:      "cf-test",
		Category:  "dns",
		Kind:      "cloudflare",
		ConfigEnc: "enc",
	}
	require.NoError(t, st.CreateProvider(ctx, prov))

	node := &store.Node{
		Name:                "certs-node-1",
		AgentAddr:           "192.0.2.50:9223",
		PublicIPv4:          "192.0.2.50",
		PublicDomain:        "cdn.example.com",
		DNSProviderID:       &prov.ID,
		DNSProviderMetaJSON: `{"zone_name":"example.com","zone_id":"zone-1"}`,
		CoreType:            "xray",
		CoreConfigJSON:      "{}",
		ConfigMode:          "managed",
		Enabled:             true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	var (
		sseMu     sync.Mutex
		sseEvents []int64
	)
	agents := &fakeNodeAgentResolver{}
	issuer := &fakeIssuer{notAft: now.Add(20 * 24 * time.Hour)}
	txtProv := newMemTXTProvider()
	port443Owned := true

	mgr, err := NewNodeTLSManager(NodeTLSManagerConfig{
		Store:     st,
		Box:       box,
		Agents:    agents,
		Providers: &fakeDNSResolver{prov: txtProv},
		ACME:      issuer,
		ResolveSpecs: func(_ store.Node) ([]DesiredNodeTLSSpec, error) {
			return []DesiredNodeTLSSpec{{
				Domain:        "cdn.example.com",
				ChallengeType: store.NodeTLSChallengeDNS01,
			}}, nil
		},
		CheckPort443Owner: func(_ context.Context, _ store.Node) (string, bool) {
			if port443Owned {
				return "xray client inbound", true
			}
			return "", false
		},
		OnCertsUpdated: func(nodeID int64) {
			sseMu.Lock()
			sseEvents = append(sseEvents, nodeID)
			sseMu.Unlock()
		},
		Clock: func() time.Time { return now },
	})
	require.NoError(t, err)

	// 1. TLS-ALPN-01 must be rejected whenever TCP :443 is already owned by proxy core.
	err = mgr.validateALPNChallengeForNode(ctx, *node, DesiredNodeTLSSpec{
		Domain:        "cdn.example.com",
		ChallengeType: store.NodeTLSChallengeTLSALPN01,
		CDNPort:       443,
	})
	require.ErrorIs(t, err, ErrNodeTLSCertInvalid)
	assert.Contains(t, err.Error(), "already owns TCP port 443")

	// 2. EnsureAndSyncNodeCerts issues cert, fires SSE, and leaves 0 leaked locks.
	require.NoError(t, mgr.EnsureAndSyncNodeCerts(ctx, *node, false))
	assert.Equal(t, 0, mgr.ActiveLockCount())
	sseMu.Lock()
	assert.NotEmpty(t, sseEvents)
	assert.Equal(t, node.ID, sseEvents[len(sseEvents)-1])
	prevEventCount := len(sseEvents)
	sseMu.Unlock()

	// 3. Failing renewal records backoff, then deleting node + EvictNode cleans backoff to 0!
	issuer.mu.Lock()
	issuer.fail = true
	issuer.mu.Unlock()
	mgr.RunRenewalPass(ctx)
	assert.Equal(t, 1, mgr.BackoffEntriesCount())

	// Sync error during RenewNodeCert must also fire SSE accurately.
	issuer.mu.Lock()
	issuer.fail = false
	issuer.mu.Unlock()
	agents.syncErr = errors.New("agent offline")
	certsList, err := mgr.ListNodeCerts(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, certsList, 1)
	_, err = mgr.RenewNodeCert(ctx, node.ID, certsList[0].ID)
	require.Error(t, err)
	sseMu.Lock()
	assert.Greater(t, len(sseEvents), prevEventCount, "SSE must fire on cert sync failure")
	sseMu.Unlock()

	// Re-record backoff, delete node from PG (ON DELETE CASCADE), and verify EvictNode clears map.
	issuer.mu.Lock()
	issuer.fail = true
	issuer.mu.Unlock()
	mgr.RunRenewalPass(ctx)
	assert.Equal(t, 1, mgr.BackoffEntriesCount())

	require.NoError(t, st.DeleteNode(ctx, node.ID))
	mgr.EvictNode(ctx, node.ID)
	assert.Equal(t, 0, mgr.BackoffEntriesCount(), "EvictNode must evict backoff entries for deleted node certs")
	assert.Equal(t, 0, mgr.ActiveLockCount(), "ActiveLockCount must remain 0 after node deletion")
}
