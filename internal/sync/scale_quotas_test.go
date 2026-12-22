package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type scaleFakeAgent struct {
	mu            sync.Mutex
	health        proto.HealthResponse
	syncCalls     []proto.SyncUsersRequest
	closedEmails  [][]string
	applyCount    int
	probeBlockCh  chan struct{}
	probeCalls    atomic.Int32
	metricsCalls  atomic.Int32
	metricsResp   proto.MetricsResponse
	healthRespFn  func() proto.HealthResponse
	applyRespHash string
}

func (f *scaleFakeAgent) Health(_ context.Context) (*proto.HealthResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.health
	if f.healthRespFn != nil {
		h = f.healthRespFn()
	}
	return &h, nil
}

func (f *scaleFakeAgent) Metrics(_ context.Context) (*proto.MetricsResponse, error) {
	f.metricsCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.metricsResp
	return &m, nil
}

func (f *scaleFakeAgent) GetHostInfo(_ context.Context) (*proto.HostInfoResponse, error) {
	return &proto.HostInfoResponse{}, nil
}

func (f *scaleFakeAgent) ApplyConfig(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	sum := sha256.Sum256(req.ConfigJSON)
	f.mu.Lock()
	f.applyCount++
	f.health.ConfigHash = hex.EncodeToString(sum[:])
	f.mu.Unlock()
	return &proto.ApplyConfigResponse{Applied: true, ConfigHash: hex.EncodeToString(sum[:])}, nil
}

func (f *scaleFakeAgent) ApplyCoreConfig(_ context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	sum := sha256.Sum256([]byte(req.Config))
	h := hex.EncodeToString(sum[:])
	f.mu.Lock()
	f.applyCount++
	f.health.ConfigHash = h
	f.applyRespHash = h
	f.mu.Unlock()
	return &proto.ApplyCoreConfigResponse{Applied: true, CoreType: req.CoreType, ConfigHash: h}, nil
}

func (f *scaleFakeAgent) GetCoreConfig(_ context.Context) (*proto.GetCoreConfigResponse, error) {
	return &proto.GetCoreConfigResponse{}, nil
}

func (f *scaleFakeAgent) ValidateCoreConfig(_ context.Context, _ *proto.ValidateCoreConfigRequest) (*proto.ValidateCoreConfigResponse, error) {
	return &proto.ValidateCoreConfigResponse{Valid: true}, nil
}

func (f *scaleFakeAgent) RestartCore(_ context.Context, _ *proto.RestartCoreRequest) (*proto.RestartCoreResponse, error) {
	return &proto.RestartCoreResponse{Restarted: true}, nil
}

func (f *scaleFakeAgent) SyncUsers(_ context.Context, req *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	f.mu.Lock()
	f.syncCalls = append(f.syncCalls, *req)
	f.mu.Unlock()
	return &proto.SyncUsersResponse{}, nil
}

func (f *scaleFakeAgent) CloseConnections(_ context.Context, req *proto.CloseConnectionsRequest) (*proto.CloseConnectionsResponse, error) {
	f.mu.Lock()
	f.closedEmails = append(f.closedEmails, append([]string(nil), req.Emails...))
	f.mu.Unlock()
	return &proto.CloseConnectionsResponse{Closed: len(req.Emails)}, nil
}

func (f *scaleFakeAgent) ProbeUpstream(_ context.Context, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true}, nil
}

func (f *scaleFakeAgent) ProbeTransit(ctx context.Context, _ proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	f.probeCalls.Add(1)
	if f.probeBlockCh != nil {
		select {
		case <-f.probeBlockCh:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &proto.ProbeTransitResponse{OK: true, RTTMs: 5}, nil
}

func (f *scaleFakeAgent) RestartXray(_ context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true}, nil
}

func (f *scaleFakeAgent) CloseIdleConnections() {}

type scaleStaticFactory struct {
	clients map[int64]AgentClient
}

func (f *scaleStaticFactory) ClientForNode(node store.Node) (AgentClient, error) {
	return f.clients[node.ID], nil
}

func TestSingboxQuotaRevocationKicksConnectionsAndEmitsPending(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)

	sbNode := &store.Node{
		Name:             "sb-edge",
		AgentAddr:        "10.250.0.41:9223",
		PublicIPv4:       "198.51.100.41",
		CoreType:         "singbox",
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: "pub",
		RealityShortID:   "01020304",
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	require.NoError(t, st.CreateNode(ctx, sbNode))
	encPriv, err := box.EncryptStringV2("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", store.AADNodeRealityPrivateKey(sbNode.ID))
	require.NoError(t, err)
	sbNode.RealityPrivateKeyEnc = encPriv
	require.NoError(t, st.UpdateNode(ctx, sbNode))

	ch := &store.Chain{
		Name:       "sb-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &sbNode.ID, TransitFamily: "ipv4"}},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:         "alice/sb",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            "active",
		TrafficLimitBytes: 1000,
		CreatedAt:         now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []store.SubscriptionChain{{ChainID: ch.ID, ClientUUID: sub.VLESSUUID}}))

	fake := &scaleFakeAgent{
		health: proto.HealthResponse{CoreType: "singbox", CoreRunning: true, ActiveInbounds: []string{"client"}},
	}
	var pendingSignals atomic.Int32
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:            st,
		Box:              box,
		ClientFactory:    &scaleStaticFactory{clients: map[int64]AgentClient{sbNode.ID: fake}},
		Clock:            func() time.Time { return now },
		OnPendingChanged: func() { pendingSignals.Add(1) },
	})
	require.NoError(t, err)
	defer syncer.Close()

	require.NoError(t, syncer.ReconcileCluster(ctx))
	fake.mu.Lock()
	appliesBefore := fake.applyCount
	fake.mu.Unlock()

	// Exceed quota via ApplyNodeTraffic: must kick active connection & emit OnPendingChanged without silent restart.
	err = syncer.ApplyNodeTraffic(ctx, now.Unix(), []metrics.NodeTrafficSnapshot{{
		NodeID:         sbNode.ID,
		Mode:           metrics.TrafficAccountingModeCumulative,
		CoreInstanceID: "sb-1",
		Counters:       []metrics.TrafficDelta{{Username: sub.XrayEmail, UploadBytes: 600, DownloadBytes: 500}},
	}})
	require.NoError(t, err)

	fake.mu.Lock()
	assert.Equal(t, [][]string{{sub.XrayEmail}}, fake.closedEmails)
	assert.Equal(t, appliesBefore, fake.applyCount, "disabled auto-reload policy must not restart sing-box automatically")
	fake.mu.Unlock()
	assert.GreaterOrEqual(t, pendingSignals.Load(), int32(1))

	// With auto-reload policy enabled, a second revocation schedules a debounced reload.
	sub2 := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:         "bob/sb",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            "active",
		TrafficLimitBytes: 100,
		CreatedAt:         now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub2.ID, []store.SubscriptionChain{{ChainID: ch.ID, ClientUUID: sub2.VLESSUUID}}))
	require.NoError(t, syncer.ReconcileCluster(ctx))
	fake.mu.Lock()
	appliesBefore = fake.applyCount
	fake.mu.Unlock()

	syncer.SetSingboxAutoReloadPolicy(true, 25*time.Millisecond)
	err = syncer.ApplyNodeTraffic(ctx, now.Unix(), []metrics.NodeTrafficSnapshot{{
		NodeID:         sbNode.ID,
		Mode:           metrics.TrafficAccountingModeCumulative,
		CoreInstanceID: "sb-1",
		Counters:       []metrics.TrafficDelta{{Username: sub2.XrayEmail, UploadBytes: 150}},
	}})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return fake.applyCount > appliesBefore
	}, 2*time.Second, 10*time.Millisecond)
}

func TestMultiChainXrayQuotaRevocationRemovesUserAndEmitsPending(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)

	relay := &store.Node{
		Name:             "mc-relay",
		AgentAddr:        "10.250.0.51:9223",
		PublicIPv4:       "198.51.100.51",
		CoreType:         "xray",
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: "pub",
		RealityShortID:   "01020304",
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	exit1 := &store.Node{
		Name:             "mc-exit-1",
		AgentAddr:        "10.250.0.52:9223",
		PublicIPv4:       "198.51.100.52",
		CoreType:         "xray",
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: "pub",
		RealityShortID:   "01020304",
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	exit2 := &store.Node{
		Name:             "mc-exit-2",
		AgentAddr:        "10.250.0.53:9223",
		PublicIPv4:       "198.51.100.53",
		CoreType:         "xray",
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: "pub",
		RealityShortID:   "01020304",
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	for _, n := range []*store.Node{relay, exit1, exit2} {
		require.NoError(t, st.CreateNode(ctx, n))
		encPriv, err := box.EncryptStringV2("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", store.AADNodeRealityPrivateKey(n.ID))
		require.NoError(t, err)
		n.RealityPrivateKeyEnc = encPriv
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	// Two chains sharing entry (relay, 8446) force per-user routing.rules on relay.
	c1 := &store.Chain{
		Name:       "mc-c1",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &exit1.ID, TransitFamily: "ipv4", TransitUUID: testUUID(t)},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	c2 := &store.Chain{
		Name:       "mc-c2",
		EntryPort:  8446,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &exit2.ID, TransitFamily: "ipv4", TransitUUID: testUUID(t)},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, st.CreateChain(ctx, c1))
	require.NoError(t, st.CreateChain(ctx, c2))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail:         "alice/mc",
		VLESSUUID:         testUUID(t),
		SubToken:          testSubToken(t),
		Status:            "active",
		TrafficLimitBytes: 100,
		CreatedAt:         now,
	})
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob/mc",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: alice.VLESSUUID},
		{ChainID: c2.ID, ClientUUID: testUUID(t)},
	}))
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: bob.VLESSUUID},
	}))

	relayAgent := &scaleFakeAgent{health: proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true}}
	exit1Agent := &scaleFakeAgent{health: proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true}}
	exit2Agent := &scaleFakeAgent{health: proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true}}
	var pendingSignals atomic.Int32
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: &scaleStaticFactory{clients: map[int64]AgentClient{
			relay.ID: relayAgent,
			exit1.ID: exit1Agent,
			exit2.ID: exit2Agent,
		}},
		Clock:            func() time.Time { return now },
		OnPendingChanged: func() { pendingSignals.Add(1) },
	})
	require.NoError(t, err)
	defer syncer.Close()

	require.NoError(t, syncer.ReconcileCluster(ctx))

	// Breach alice's quota on relay: multi-chain routing change triggers pending AND live SyncUsers removes alice immediately.
	err = syncer.ApplyNodeTraffic(ctx, now.Unix(), []metrics.NodeTrafficSnapshot{{
		NodeID:         relay.ID,
		Mode:           metrics.TrafficAccountingModeCumulative,
		CoreInstanceID: "xr-1",
		Counters:       []metrics.TrafficDelta{{Username: alice.XrayEmail, UploadBytes: 200}},
	}})
	require.NoError(t, err)

	relayAgent.mu.Lock()
	require.NotEmpty(t, relayAgent.syncCalls, "multi-chain Xray must sync live users on quota revocation instead of silently no-oping")
	lastSync := relayAgent.syncCalls[len(relayAgent.syncCalls)-1]
	relayAgent.mu.Unlock()

	for _, inb := range lastSync.Inbounds {
		for _, u := range inb.Users {
			assert.NotContains(t, u.Email, alice.XrayEmail, "revoked user must be removed from live inbound %s", inb.Tag)
		}
	}
	assert.GreaterOrEqual(t, pendingSignals.Load(), int32(1))
	_, hasStaleBaseline := syncer.getAppliedConfig(relay.ID)
	assert.False(t, hasStaleBaseline, "stale in-memory applied baseline must be cleared after revocation")
	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, pending.HasPending)
}

func TestDriftSkipsSyncUsersWhenUsersHashMatches(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)

	node := &store.Node{
		Name:             "hash-node",
		AgentAddr:        "10.250.0.61:9223",
		PublicIPv4:       "198.51.100.61",
		CoreType:         "xray",
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: "pub",
		RealityShortID:   "01020304",
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	require.NoError(t, st.CreateNode(ctx, node))
	encPriv, err := box.EncryptStringV2("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", store.AADNodeRealityPrivateKey(node.ID))
	require.NoError(t, err)
	node.RealityPrivateKeyEnc = encPriv
	require.NoError(t, st.UpdateNode(ctx, node))

	ch := &store.Chain{
		Name:       "hash-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &node.ID, TransitFamily: "ipv4"}},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, st.CreateChain(ctx, ch))
	sub := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice/hash",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []store.SubscriptionChain{{ChainID: ch.ID, ClientUUID: sub.VLESSUUID}}))

	fake := &scaleFakeAgent{health: proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true}}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &scaleStaticFactory{clients: map[int64]AgentClient{node.ID: fake}},
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	defer syncer.Close()

	require.NoError(t, syncer.ReconcileCluster(ctx))

	loaded, err := syncer.loadClusterState(ctx, false, 0)
	require.NoError(t, err)
	desiredHash, ok := desiredNodeUsersHash(loaded, node.Name)
	require.True(t, ok)

	// Matching UsersHash skips redundant POST /agent/v1/xray/users/sync.
	fake.mu.Lock()
	fake.health.UsersHash = desiredHash
	fake.mu.Unlock()
	require.NoError(t, syncer.ReconcileDrift(ctx))
	fake.mu.Lock()
	assert.Empty(t, fake.syncCalls)
	fake.mu.Unlock()

	// Mismatched UsersHash triggers SyncUsers.
	fake.mu.Lock()
	fake.health.UsersHash = strings.Repeat("f", 64)
	fake.mu.Unlock()
	require.NoError(t, syncer.ReconcileDrift(ctx))
	fake.mu.Lock()
	assert.Len(t, fake.syncCalls, 1)
	fake.mu.Unlock()
}

type stubSampleStore struct{}

func (stubSampleStore) InsertSample(context.Context, metrics.Sample) error { return nil }
func (stubSampleStore) ListSamples(context.Context, int64, int64, int64) ([]metrics.Sample, error) {
	return nil, nil
}
func (stubSampleStore) DeleteSamplesBefore(context.Context, int64) (int64, error) { return 0, nil }

func TestCollectorRunDecouplesTransitProbeFromMetricsPoll(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)

	relay := &store.Node{Name: "dec-relay", AgentAddr: "10.250.0.71:9223", PublicIPv4: "198.51.100.71", CoreType: "xray", Enabled: true, CreatedAt: now, UpdatedAt: now}
	exit := &store.Node{Name: "dec-exit", AgentAddr: "10.250.0.72:9223", PublicIPv4: "198.51.100.72", CoreType: "xray", Enabled: true, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, st.CreateNode(ctx, relay))
	require.NoError(t, st.CreateNode(ctx, exit))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "dec-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: "ipv4", TransitUUID: testUUID(t)},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}))

	blockCh := make(chan struct{})
	relayFake := &scaleFakeAgent{
		health:       proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true, ActiveInbounds: []string{"client"}},
		probeBlockCh: blockCh,
	}
	exitFake := &scaleFakeAgent{
		health: proto.HealthResponse{CoreType: "xray", CoreRunning: true, XrayRunning: true, ActiveInbounds: []string{"transit-v4"}},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: &scaleStaticFactory{clients: map[int64]AgentClient{relay.ID: relayFake, exit.ID: exitFake}},
		AgentTimeout:  5 * time.Second,
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	defer syncer.Close()

	cycleDone := make(chan struct{}, 1)
	col, err := metrics.NewCollector(metrics.CollectorConfig{
		PollInterval:         5 * time.Second,
		TransitProbeInterval: 60 * time.Second,
		NodeTimeout:          2 * time.Second,
		Clock:                func() time.Time { return now },
		OnCycleComplete: func(context.Context, int64, []metrics.NodeSnapshot, []metrics.AlertEvent) {
			select {
			case cycleDone <- struct{}{}:
			default:
			}
		},
	}, syncer, stubSampleStore{}, nil, nil)
	require.NoError(t, err)

	runCtx, cancel := context.WithCancel(ctx)
	runDone := make(chan error, 1)
	go func() { runDone <- col.Run(runCtx) }()

	// Metrics cycle must finish immediately even while ProbeTransit is blocked on blockCh.
	select {
	case <-cycleDone:
	case <-time.After(1 * time.Second):
		close(blockCh)
		cancel()
		require.FailNow(t, "metrics collection stalled waiting for slow transit probe")
	}
	assert.GreaterOrEqual(t, relayFake.metricsCalls.Load(), int32(1))
	close(blockCh)
	cancel()
	require.NoError(t, <-runDone)
}

func TestMTLSClientFactoryEvictCancelsActiveRPCAndSupportsLargeGzip(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueNodeCert(ca, "node-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	dir := filepath.Join(t.TempDir(), "sb")
	require.NoError(t, os.Mkdir(dir, 0o700))
	sbMgr, err := agent.NewSingboxManager(agent.SingboxManagerConfig{
		ConfigPath:          filepath.Join(dir, "config.json"),
		LastGoodPath:        filepath.Join(dir, "last-good.json"),
		TempBaseDir:         dir,
		Runner:              &syncFakeSingboxRunner{running: true, version: "1.11.4"},
		HealthCheckAttempts: 1,
		HealthCheckInterval: time.Millisecond,
	})
	require.NoError(t, err)
	defer func() { _ = sbMgr.Close() }()

	agentSrv, err := agent.NewServer(agent.ServerConfig{TunnelOnly: true, CoreManager: sbMgr})
	require.NoError(t, err)

	started := make(chan struct{})
	release := make(chan struct{})
	var sawGzipReq atomic.Bool
	httpSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == proto.PathHealth && r.Header.Get(proto.HeaderIncludeUsersHash) == "1" {
			select {
			case <-started:
			default:
				close(started)
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		if r.URL.Path == proto.PathCoreConfig && r.Method == http.MethodPut && r.Header.Get("Content-Encoding") == "gzip" {
			sawGzipReq.Store(true)
		}
		agentSrv.Handler().ServeHTTP(w, r)
	}))
	httpSrv.EnableHTTP2 = true
	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, srvCert.CertPEM, srvCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)
	httpSrv.TLS = srvTLS
	httpSrv.StartTLS()
	defer httpSrv.Close()
	defer close(release)

	addr := httpSrv.Listener.Addr().String()
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 10*time.Second)
	require.NoError(t, err)
	defer factory.Close()

	node := store.Node{ID: 1, Name: "node-1", AgentAddr: addr}
	client, err := factory.ClientForNode(node)
	require.NoError(t, err)

	// 1. In-flight Health RPC must abort promptly when factory.Evict is called.
	rpcErrCh := make(chan error, 1)
	go func() {
		_, herr := client.Health(context.Background())
		rpcErrCh <- herr
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		require.FailNow(t, "Health RPC never reached server")
	}
	factory.Evict(addr)
	select {
	case herr := <-rpcErrCh:
		require.ErrorIs(t, herr, ErrPeerCertRevoked)
	case <-time.After(2 * time.Second):
		require.FailNow(t, "Evict did not cancel in-flight RPC context promptly")
	}

	// 2. Fresh client after eviction compresses and applies >4 MiB core config cleanly.
	client2, err := factory.ClientForNode(node)
	require.NoError(t, err)
	coreCli, ok := client2.(CoreAgentClient)
	require.True(t, ok)

	largeCfg := `{"pad":"` + strings.Repeat("k", 5<<20) + `"}`
	sum := sha256.Sum256([]byte(largeCfg))
	expectedHash := hex.EncodeToString(sum[:])
	applyResp, err := coreCli.ApplyCoreConfig(context.Background(), &proto.ApplyCoreConfigRequest{
		CoreType:     proto.CoreTypeSingbox,
		Config:       largeCfg,
		ExpectedHash: expectedHash,
	})
	require.NoError(t, err)
	require.True(t, applyResp.Applied)
	assert.True(t, sawGzipReq.Load(), "expected >4 MiB core config apply to send Content-Encoding: gzip")

	getResp, err := coreCli.GetCoreConfig(context.Background())
	require.NoError(t, err)
	assert.Len(t, getResp.Config, len(largeCfg))
	assert.Equal(t, expectedHash, getResp.ConfigHash)
	_ = json.Valid([]byte(getResp.Config))
}

type syncFakeSingboxRunner struct {
	running bool
	version string
}

func (r *syncFakeSingboxRunner) TestConfig(context.Context, string) error { return nil }
func (r *syncFakeSingboxRunner) Reload(context.Context) error             { return nil }
func (r *syncFakeSingboxRunner) Restart(context.Context) error            { return nil }
func (r *syncFakeSingboxRunner) IsRunning(context.Context) (bool, error)  { return r.running, nil }
func (r *syncFakeSingboxRunner) Version(context.Context) (string, error)  { return r.version, nil }
