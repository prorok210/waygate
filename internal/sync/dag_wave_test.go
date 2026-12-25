package sync

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestDAGWaveParallelismBarrierAndSinglePassCompile(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st := openTestStore(t)
	box := testCryptoBox(t)

	// Two parallel branches:
	// Branch A: entry-a -> exit-a
	// Branch B: entry-b -> exit-b
	// Wave 0: [exit-a, exit-b] (must execute concurrently!)
	// Wave 1: [entry-a, entry-b] (must start ONLY after BOTH Wave 0 nodes finish!)
	exitA := seedChainNode(t, st, box, "exit-a", "127.0.0.1:29201", "198.51.100.1", "", "10.250.0.1", false)
	exitB := seedChainNode(t, st, box, "exit-b", "127.0.0.1:29202", "198.51.100.2", "", "10.250.0.2", false)
	entryA := seedChainNode(t, st, box, "entry-a", "127.0.0.1:29203", "198.51.100.3", "", "10.250.0.3", false)
	entryB := seedChainNode(t, st, box, "entry-b", "127.0.0.1:29204", "198.51.100.4", "", "10.250.0.4", false)

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "branch-a",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryA.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitA.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "branch-b",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryB.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	// Synchronization rendezvous proves Wave 0 runs exit-a and exit-b concurrently.
	// If execution were sequential, exit-a would block until ctx timeout!
	exitAArrived := make(chan struct{})
	exitBArrived := make(chan struct{})
	var wave0Completed atomic.Int32
	var wave1SawWave0Done atomic.Int32

	factory := NewMockAgentClientFactory(t)
	clients := map[int64]*MockAgentClient{
		exitA.ID:  NewMockAgentClient(t),
		exitB.ID:  NewMockAgentClient(t),
		entryA.ID: NewMockAgentClient(t),
		entryB.ID: NewMockAgentClient(t),
	}
	factory.EXPECT().ClientForNode(mock.Anything).RunAndReturn(func(n store.Node) (AgentClient, error) {
		return clients[n.ID], nil
	})

	clients[exitA.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(c context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		close(exitAArrived)
		select {
		case <-exitBArrived:
		case <-c.Done():
			return nil, c.Err()
		}
		wave0Completed.Add(1)
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()

	clients[exitB.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(c context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		close(exitBArrived)
		select {
		case <-exitAArrived:
		case <-c.Done():
			return nil, c.Err()
		}
		wave0Completed.Add(1)
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()

	for _, id := range []int64{entryA.ID, entryB.ID} {
		clients[id].EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
			if wave0Completed.Load() == 2 {
				wave1SawWave0Done.Add(1)
			}
			return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
		}).Once()
	}

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)

	require.NoError(t, syncer.ReconcileCluster(ctx))
	assert.Equal(t, int32(2), wave0Completed.Load())
	assert.Equal(t, int32(2), wave1SawWave0Done.Load(), "Wave 1 entries must start strictly after all Wave 0 exits complete")
	assert.Equal(t, int64(1), syncer.CompileCount(), "ReconcileCluster must compile cluster topology in a single pass")
}

func TestPerNodeLockDoesNotBlockUnrelatedNodes(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st := openTestStore(t)
	box := testCryptoBox(t)

	nodeA := seedChainNode(t, st, box, "slow-node-a", "127.0.0.1:29211", "198.51.100.11", "", "10.250.0.11", false)
	nodeB := seedChainNode(t, st, box, "fast-node-b", "127.0.0.1:29212", "198.51.100.12", "", "10.250.0.12", false)

	nodeAInFlight := make(chan struct{})
	releaseNodeA := make(chan struct{})

	factory := NewMockAgentClientFactory(t)
	cA := NewMockAgentClient(t)
	cB := NewMockAgentClient(t)

	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == nodeA.ID })).Return(cA, nil)
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == nodeB.ID })).Return(cB, nil)

	cA.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, XrayVersion: "25.5.0"}, nil).Maybe()
	cA.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(c context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		close(nodeAInFlight)
		select {
		case <-releaseNodeA:
		case <-c.Done():
			return nil, c.Err()
		}
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()

	cB.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, XrayVersion: "25.5.0"}, nil).Maybe()
	cB.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)

	var wg sync.WaitGroup
	var errA error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, errA = syncer.SyncNode(ctx, nodeA.ID)
	}()

	// Wait until SyncNode(nodeA) is actively blocked on its agent push.
	select {
	case <-nodeAInFlight:
	case <-ctx.Done():
		t.Fatal("timed out waiting for nodeA push to start")
	}

	// SyncNode(nodeB) MUST complete immediately without waiting for nodeA!
	hashB, errB := syncer.SyncNode(ctx, nodeB.ID)
	require.NoError(t, errB)
	assert.NotEmpty(t, hashB)

	close(releaseNodeA)
	wg.Wait()
	require.NoError(t, errA)
}

func TestDAGWaveIsolatesFailedDownstreamBranchFromHealthyBranch(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st := openTestStore(t)
	box := testCryptoBox(t)

	exitA := seedChainNode(t, st, box, "exit-fail", "127.0.0.1:29221", "198.51.100.21", "", "10.250.0.21", false)
	entryA := seedChainNode(t, st, box, "entry-blocked", "127.0.0.1:29222", "198.51.100.22", "", "10.250.0.22", false)
	exitB := seedChainNode(t, st, box, "exit-ok", "127.0.0.1:29223", "198.51.100.23", "", "10.250.0.23", false)
	entryB := seedChainNode(t, st, box, "entry-ok", "127.0.0.1:29224", "198.51.100.24", "", "10.250.0.24", false)

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "failing-branch",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryA.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitA.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "healthy-branch",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryB.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitB.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	factory := NewMockAgentClientFactory(t)
	cExitA := NewMockAgentClient(t)
	cExitB := NewMockAgentClient(t)
	cEntryB := NewMockAgentClient(t)

	// entry-blocked must NEVER be contacted because exit-fail failed in Wave 0!
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitA.ID })).Return(cExitA, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitB.ID })).Return(cExitB, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == entryB.ID })).Return(cEntryB, nil).Once()

	cExitA.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{Applied: false, Error: "exit-fail rejected"}, nil).Once()
	cExitB.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()
	cEntryB.EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash}, nil
	}).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)

	err = syncer.ReconcileCluster(ctx)
	require.ErrorIs(t, err, ErrConfigApplyFailed)

	// Healthy branch nodes persisted their applied hashes while failed/blocked branch did not.
	gotEntryB, err := st.GetNodeByID(ctx, entryB.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, gotEntryB.LastConfigHash)

	gotEntryA, err := st.GetNodeByID(ctx, entryA.ID)
	require.NoError(t, err)
	assert.Empty(t, gotEntryA.LastConfigHash, "upstream node of failed downstream hop must be skipped")
}

func TestExpectedClientInboundTagsDelegation(t *testing.T) {
	t.Parallel()

	st := openTestStore(t)
	box := testCryptoBox(t)
	factory := NewMockAgentClientFactory(t)
	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory})
	require.NoError(t, err)

	wire := []byte(`{
		"inbounds": [
			{"tag": "api", "protocol": "dokodemo-door"},
			{"tag": "client-v4", "protocol": "vless"},
			{"tag": "client-named-v6", "protocol": "vless"},
			{"tag": "transit-v4", "protocol": "vless"}
		]
	}`)
	tags, err := syncer.expectedClientInboundTags(core.CoreTypeXray, wire)
	require.NoError(t, err)
	assert.Equal(t, []string{"client-v4", "client-named-v6"}, tags)

	haTags, err := syncer.expectedClientInboundTags(core.CoreTypeHAProxy, []byte("global\n"))
	require.NoError(t, err)
	assert.Empty(t, haTags)
}

func TestFetchNodeSnapshotDoesNotClobberPushedLastConfigHash(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	node := seedChainNode(t, st, box, "aba-node", "127.0.0.1:29288", "198.51.100.88", "", "10.250.0.88", false)
	pushedAt := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, node.ID, pushedAt, "25.5.0", "pushed-new-hash", "pushed-struct-hash", ""))

	client := NewMockAgentClient(t)
	factory := NewMockAgentClientFactory(t)
	factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil)
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:  true,
		XrayVersion:  "25.5.0",
		AgentVersion: "0.12.0",
		ConfigHash:   "stale-pre-push-hash",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: pushedAt.Add(time.Second).Unix(),
		System:    proto.SystemMetrics{CPUPct: 5.0},
	}, nil).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return pushedAt.Add(time.Second) },
	})
	require.NoError(t, err)

	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name})
	require.NoError(t, err)

	got, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "pushed-new-hash", got.LastConfigHash, "stale health poll must never clobber pushed last_config_hash")
	assert.Equal(t, "stale-pre-push-hash", got.ObservedConfigHash, "observed_config_hash must reflect latest agent health report")
}

func TestRefCountedNodeLockMutualExclusionEvictAndNoLeak(t *testing.T) {
	t.Parallel()

	syncer := &ClusterSyncer{}
	const nodeID int64 = 42
	const (
		goroutines = 16
		iters      = 40
	)

	var (
		inCS       atomic.Int32
		maxInCS    atomic.Int32
		violations atomic.Int32
		wg         sync.WaitGroup
	)

	for i := range goroutines {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range iters {
				if j%5 == 0 {
					syncer.EvictNode(nodeID, "")
				}
				var unlock func()
				if (id+j)%4 == 0 {
					var ok bool
					unlock, ok = syncer.tryLockNode(nodeID)
					if !ok {
						continue
					}
				} else {
					unlock = syncer.lockNode(nodeID)
				}
				cur := inCS.Add(1)
				if cur > 1 {
					violations.Add(1)
				}
				for {
					prev := maxInCS.Load()
					if cur <= prev || maxInCS.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(50 * time.Microsecond)
				inCS.Add(-1)
				// Calling unlock twice must be idempotent and never corrupt ref counts.
				unlock()
				unlock()
			}
		}(i)
	}
	wg.Wait()

	assert.Zero(t, violations.Load(), "concurrent lockNode/EvictNode must preserve strict mutual exclusion")
	assert.Equal(t, int32(1), maxInCS.Load())

	remaining := syncer.nodeLocks.Len()
	assert.Zero(t, remaining, "ref-counted nodeLocks must auto-evict all idle entries with zero leak")
}

func TestReconcileDriftAndRecoverCorePreserveLastConfigHashAndDetectObservedDrift(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	node := seedChainNode(t, st, box, "obs-drift-node", "127.0.0.1:19450", "198.51.100.50", "", "10.250.0.50", false)
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

	factory := NewMockAgentClientFactory(t)
	client := NewMockAgentClient(t)
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == node.ID })).Return(client, nil).Times(2)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)

	// Pretend the control plane previously applied a known baseline config.
	const appliedHash = "applied-baseline-hash"
	const diskHash = "rolled-back-disk-hash"
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, node.ID, now.Add(-time.Minute), "25.4.0", appliedHash, "applied-struct-hash", ""))

	// 1. Running core with drifted disk hash: ReconcileDrift updates observed_config_hash
	// WITHOUT overwriting last_config_hash (pending CP edits stay visible).
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning: true,
		XrayVersion: "25.5.0",
		ConfigHash:  diskHash,
	}, nil).Once()

	require.NoError(t, syncer.ReconcileDrift(ctx))

	afterRunning, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, appliedHash, afterRunning.LastConfigHash, "health drift check must never overwrite last_config_hash")
	assert.Equal(t, diskHash, afterRunning.ObservedConfigHash)

	// 2. Stopped core with drifted disk hash: recoverStoppedCoreLocked restarts the core
	// and updates observed_config_hash WITHOUT overwriting last_config_hash.
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning: false,
		XrayVersion: "25.5.0",
		ConfigHash:  diskHash,
	}, nil).Once()
	client.EXPECT().RestartXray(mock.Anything).Return(&proto.RestartResponse{
		Restarted:   true,
		XrayVersion: "25.5.0",
	}, nil).Once()

	require.NoError(t, syncer.ReconcileDrift(ctx))

	afterRecover, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, appliedHash, afterRecover.LastConfigHash, "core recovery with drifted disk hash must preserve last_config_hash")
	assert.Equal(t, diskHash, afterRecover.ObservedConfigHash)
	assert.True(t, afterRecover.CoreRunning)

	// 3. Pending & drift classification detect out-of-band disk drift even when LastConfigHash
	// matches the desired rendered config, while keeping Xray live-user-only drift non-pending.
	loaded, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	item, err := syncer.renderClusterNodeConfig(loaded, *afterRecover)
	require.NoError(t, err)

	// Out-of-band disk drift: LastConfigHash & LastStructuralHash match desired, but ObservedConfigHash differs.
	item.node.LastConfigHash = item.hash
	item.node.LastStructuralHash = item.structuralHash
	item.node.ObservedConfigHash = diskHash
	assert.True(t, syncer.isRenderedNodePending(item), "out-of-band observed_config_hash drift must mark node pending")
	kind, _ := syncer.classifyTopoNodeMatch(item)
	assert.Equal(t, topoMatchChanged, kind, "out-of-band observed_config_hash drift must classify as changed")

	// Live-user-only drift on Xray: ObservedConfigHash equals LastConfigHash (old full hash),
	// LastStructuralHash matches desired structural hash -> NOT pending!
	item.node.LastConfigHash = "prev-users-full-hash"
	item.node.ObservedConfigHash = "prev-users-full-hash"
	item.node.LastStructuralHash = item.structuralHash
	assert.False(t, syncer.isRenderedNodePending(item), "live-user-only drift with matching observed/last hash must not mark node structurally pending")
	kind, _ = syncer.classifyTopoNodeMatch(item)
	assert.Equal(t, topoMatchUserOnlyDrift, kind)
}

func TestPrepareCyclePreloadsNodesChainsGatewaysOncePerCycle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	n1 := seedChainNode(t, st, box, "cycle-exit", "127.0.0.1:19501", "198.51.100.81", "", "10.250.0.81", false)
	n2 := seedChainNode(t, st, box, "cycle-entry", "127.0.0.1:19502", "198.51.100.82", "", "10.250.0.82", false)
	gw := seedTestGateway(t, st, box, "cycle-gw", "socks5://u:p@203.0.113.88:1080")

	ch := &store.Chain{
		Name:       "cycle-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	factory := NewMockAgentClientFactory(t)
	c1 := NewMockAgentClient(t)
	c2 := NewMockAgentClient(t)
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n1.ID })).Return(c1, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == n2.ID })).Return(c2, nil).Once()

	for _, c := range []*MockAgentClient{c1, c2} {
		c.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
			XrayRunning:    true,
			XrayVersion:    "25.5.0",
			ActiveInbounds: []string{"client-p8443-v4", "transit-v4"},
		}, nil).Once()
		c.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
			Timestamp: now.Unix(),
			System:    proto.SystemMetrics{CPUPct: 12.5},
		}, nil).Once()
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	cycleCtx, err := syncer.PrepareCycle(ctx)
	require.NoError(t, err)

	cycle := collectCycleSnapshotFromContext(cycleCtx)
	require.NotNil(t, cycle)
	assert.Len(t, cycle.nodes, 2)
	assert.Len(t, cycle.chains, 1)
	assert.Len(t, cycle.gateways, 1)

	// Mutate DB after PrepareCycle: ListNodes and FetchNodeSnapshot using cycleCtx must serve
	// from the preloaded cycle snapshot instead of re-querying nodes/chains/gateways per node.
	require.NoError(t, st.DeleteChain(ctx, ch.ID))

	targets, err := syncer.ListNodes(cycleCtx)
	require.NoError(t, err)
	require.Len(t, targets, 2)

	for _, target := range targets {
		snap, ferr := syncer.FetchNodeSnapshot(cycleCtx, target)
		require.NoError(t, ferr)
		assert.True(t, snap.Reachable)
		assert.True(t, snap.XrayUp)
	}
}

func TestSubProviderTopologyCacheHitTTLExpiryAndExplicitInvalidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	n1 := seedChainNode(t, st, box, "cache-n1", "127.0.0.1:19511", "198.51.100.91", "", "10.250.0.91", false)
	n2 := seedChainNode(t, st, box, "cache-n2", "127.0.0.1:19512", "198.51.100.92", "", "10.250.0.92", false)

	c1 := &store.Chain{
		Name: "cache-c1", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID}},
	}
	c2 := &store.Chain{
		Name: "cache-c2", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n2.ID}},
	}
	require.NoError(t, st.CreateChain(ctx, c1))
	require.NoError(t, st.CreateChain(ctx, c2))

	user := &store.User{Username: "cache-user", Status: "active"}
	require.NoError(t, st.CreateUser(ctx, user))
	subRec := &store.Subscription{
		UserID:    user.ID,
		Name:      "main",
		XrayEmail: "cache-user/main",
		VLESSUUID: testUUID(t),
		SubToken:  "cache-sub-token-01",
		Status:    "active",
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: c1.ID, ClientUUID: subRec.VLESSUUID},
		{ChainID: c2.ID, ClientUUID: subRec.VLESSUUID},
	}))

	sp, err := NewSubProvider(SubProviderConfig{
		Store:            st,
		SubBaseURL:       "https://sub.example.com",
		Clock:            clock,
		TopologyCacheTTL: 30 * time.Second,
	})
	require.NoError(t, err)

	// 1. Cold fetch populates topology cache (1 DB load).
	p1, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.Len(t, p1.Endpoints, 2)
	assert.Equal(t, int64(1), sp.TopologyCacheLoads())

	// 2. Repeated fetches within TTL hit the in-memory cache with zero extra DB topology loads.
	for range 5 {
		pHit, herr := sp.GetProfileByToken(ctx, subRec.SubToken)
		require.NoError(t, herr)
		require.Len(t, pHit.Endpoints, 2)
	}
	assert.Equal(t, int64(1), sp.TopologyCacheLoads(), "repeated fetches within TTL must reuse cached topology")

	// 3. Explicit Invalidate bumps revision and forces immediate reload on next fetch.
	n2.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, n2))
	prevRev := sp.TopologyCacheRevision()
	sp.Invalidate()
	assert.Greater(t, sp.TopologyCacheRevision(), prevRev)

	pAfterInv, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.Len(t, pAfterInv.Endpoints, 1)
	assert.Equal(t, "198.51.100.91", pAfterInv.Endpoints[0].Host)
	assert.Equal(t, int64(2), sp.TopologyCacheLoads())

	// 4. Advancing clock past TopologyCacheTTL automatically expires cache and reloads fresh DB state.
	n2.Enabled = true
	require.NoError(t, st.UpdateNode(ctx, n2))
	now = now.Add(31 * time.Second)
	pAfterTTL, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.Len(t, pAfterTTL.Endpoints, 2)
	assert.Equal(t, int64(3), sp.TopologyCacheLoads())
}

func TestRawModeHAProxyUndecryptedCompilesOnDecryptSecretsFalseAndOnlyNodeID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// Two managed Xray exits sharing the exact same RealitySNI ("dup-sni.example.com"),
	// fronted by ONE raw-mode HAProxy node on port 443. In managed HAProxy mode this
	// duplicate SNI is illegal, but in raw mode the operator supplies custom HAProxy rules.
	exit1 := seedChainNode(t, st, box, "raw-ha-exit-1", "127.0.0.1:19521", "198.51.100.111", "", "10.250.0.111", false)
	exit1.RealitySNI = "dup-sni.example.com"
	require.NoError(t, st.UpdateNode(ctx, exit1))

	exit2 := seedChainNode(t, st, box, "raw-ha-exit-2", "127.0.0.1:19522", "198.51.100.112", "", "10.250.0.112", false)
	exit2.RealitySNI = "dup-sni.example.com"
	require.NoError(t, st.UpdateNode(ctx, exit2))

	haNode := &store.Node{
		Name:       "raw-ha-front",
		AgentAddr:  "127.0.0.1:19520",
		PublicIPv4: "198.51.100.110",
		WGIP:       "10.250.0.110",
		CoreType:   core.CoreTypeHAProxy,
		ConfigMode: core.ConfigModeRaw,
		Enabled:    true,
	}
	rawHAProxyCfg := "global\n  maxconn 2048\ndefaults\n  mode tcp\nfrontend ft_custom\n  bind *:443\n  default_backend bk_custom\nbackend bk_custom\n  server s1 198.51.100.111:443\n"
	require.NoError(t, st.CreateNode(ctx, haNode))
	encTmpl, err := box.EncryptStringV2(rawHAProxyCfg, store.AADNodeConfigTemplate(haNode.ID))
	require.NoError(t, err)
	haNode.ConfigTemplateEnc = encTmpl
	require.NoError(t, st.UpdateNode(ctx, haNode))

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "raw-ha-c1", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit1.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "raw-ha-c2", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Full decrypt compile succeeds.
	loadedFull, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	require.NotNil(t, loadedFull.compiled)

	// 2. decryptSecrets=false (SyncUsersLive path) must NOT falsely fail HAProxy managed edge checks.
	loadedNoSecrets, err := syncer.loadClusterState(ctx, false, 0)
	require.NoError(t, err)
	require.NotNil(t, loadedNoSecrets.compiled)

	// 3. onlyNodeID=exit1.ID (single-node SyncNode path) leaves haNode undecrypted and must ALSO compile cleanly.
	loadedSingleNode, err := syncer.loadClusterState(ctx, true, exit1.ID)
	require.NoError(t, err)
	require.NotNil(t, loadedSingleNode.compiled)

	// 4. Candidate validation (prepareAndRenderCandidate -> compileCandidateCluster) on peer exit1 succeeds.
	require.NoError(t, syncer.ValidateNodeCandidateAgainstChains(ctx, *exit1))

	// 5. Preview (PreviewNodeConfig -> compileCandidateCluster) on peer exit1 succeeds.
	preview, err := syncer.PreviewNodeConfig(ctx, exit1.ID, NodeConfigCandidate{})
	require.NoError(t, err)
	require.NotNil(t, preview)
	assert.NotEmpty(t, preview.RenderedConfig)

	// 6. Dry-run wire config (buildDryRunWireConfig) on an unbound Xray peer triggers synthetic
	//    inbound compilation (core.CompileClusterWithOptions) and must preserve haNode's raw mode.
	idleNode := seedChainNode(t, st, box, "raw-ha-idle-xray", "127.0.0.1:19523", "198.51.100.113", "", "10.250.0.113", false)
	idlePrep, err := syncer.prepareAndRenderCandidate(ctx, *idleNode, nil, true)
	require.NoError(t, err)
	_, _, synthInbounds := buildPreviewNodesAndChains(syncer.effectiveRegistry(), idlePrep)
	require.NotEmpty(t, synthInbounds, "idle Xray peer must produce synthetic inbounds to exercise buildDryRunWireConfig compile")
	dryRunWire, err := syncer.buildDryRunWireConfig(idlePrep)
	require.NoError(t, err)
	assert.Contains(t, dryRunWire, `"inbounds"`)

	// 7. Core-switch chain compatibility check (checkCoreSwitchChainCompatibility) on active chain
	//    peer exit1 (switching xray -> singbox) must reach core.CompileClusterWithOptions and succeed
	//    without failing on the undecrypted raw-mode HAProxy node.
	require.NoError(t, syncer.checkCoreSwitchChainCompatibility(ctx, *exit1, *exit1, core.CoreTypeSingbox, syncer.registry))
}

func TestPushItemRejectedApplyAndHashMismatchPreserveLastConfigHash(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	node := seedChainNode(t, st, box, "reject-preserve-node", "127.0.0.1:19531", "198.51.100.121", "", "10.250.0.121", false)

	const prevAppliedHash = "previously-applied-hash-v1"
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, node.ID, now.Add(-time.Minute), "25.4.0", prevAppliedHash, "prev-struct-v1", ""))
	require.NoError(t, st.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         now.Add(-30 * time.Second),
		LastCoreVersion:    "25.4.0",
		ObservedConfigHash: prevAppliedHash,
		CoreRunning:        true,
	}))

	factory := NewMockAgentClientFactory(t)
	client := NewMockAgentClient(t)
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == node.ID })).Return(client, nil).Times(2)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	loaded, err := syncer.loadClusterState(ctx, true, node.ID)
	require.NoError(t, err)
	freshNode, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	item, err := syncer.renderClusterNodeConfig(loaded, *freshNode)
	require.NoError(t, err)

	// 1. Rejected apply (Applied: false, RolledBack: true): observed_config_hash updates,
	// last_error records rejection, CoreRunning is preserved, and last_config_hash is untouched!
	client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{
		Applied:     false,
		RolledBack:  true,
		ConfigHash:  "agent-rolled-back-hash",
		XrayVersion: "25.5.0",
		Error:       "xray -test rejected candidate config",
	}, nil).Once()

	_, _, err = syncer.pushItemWithOptions(ctx, item, false)
	require.ErrorIs(t, err, ErrConfigApplyFailed)

	afterReject, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, prevAppliedHash, afterReject.LastConfigHash, "rejected apply must never clobber last_config_hash")
	assert.Equal(t, "agent-rolled-back-hash", afterReject.ObservedConfigHash)
	assert.True(t, afterReject.CoreRunning, "rejected apply must preserve core_running state")
	assert.Contains(t, afterReject.LastError, "xray -test rejected candidate config")

	// 2. Hash mismatch (Applied: true, wrong ConfigHash): observed_config_hash updates,
	// last_error records mismatch, CoreRunning is preserved, and last_config_hash is untouched!
	item.node = *afterReject
	client.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(&proto.ApplyConfigResponse{
		Applied:     true,
		ConfigHash:  "unexpected-agent-hash",
		XrayVersion: "25.5.0",
	}, nil).Once()

	_, _, err = syncer.pushItemWithOptions(ctx, item, false)
	require.ErrorIs(t, err, ErrConfigApplyFailed)

	afterMismatch, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, prevAppliedHash, afterMismatch.LastConfigHash, "hash mismatch must never clobber last_config_hash")
	assert.Equal(t, "unexpected-agent-hash", afterMismatch.ObservedConfigHash)
	assert.True(t, afterMismatch.CoreRunning, "hash mismatch must preserve core_running state")
	assert.Equal(t, "agent applied config hash mismatch", afterMismatch.LastError)
}

func TestSubProviderSingleflightCompiledReuseAndAutoIPInvalidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)
	node := seedChainNode(t, st, box, "sf-autoip-node", "127.0.0.1:19541", "", "", "10.250.0.141", false)
	// Start with an explicit IP first to verify singleflight & compiled topology reuse.
	node.PublicIPv4 = "198.51.100.141"
	require.NoError(t, st.UpdateNode(ctx, node))

	ch := &store.Chain{
		Name: "sf-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	user := &store.User{Username: "sf-user", Status: "active"}
	require.NoError(t, st.CreateUser(ctx, user))
	subRec := &store.Subscription{
		UserID:    user.ID,
		Name:      "main",
		XrayEmail: "sf-user/main",
		VLESSUUID: testUUID(t),
		SubToken:  "sf-sub-token-0001",
		Status:    "active",
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))
	require.NoError(t, st.SetSubscriptionChains(ctx, subRec.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: subRec.VLESSUUID},
	}))

	sp, err := NewSubProvider(SubProviderConfig{
		Store:            st,
		SubBaseURL:       "https://sub.example.com",
		Clock:            func() time.Time { return now },
		TopologyCacheTTL: 30 * time.Second,
	})
	require.NoError(t, err)

	// 1. Concurrent cold-cache fetches coalesce via singleflight into 1 DB load + 1 topology compile.
	const workers = 16
	start := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			prof, gerr := sp.GetProfileByToken(ctx, subRec.SubToken)
			if gerr != nil {
				errCh <- gerr
				return
			}
			if len(prof.Endpoints) != 1 || prof.Endpoints[0].Host != "198.51.100.141" {
				errCh <- errors.New("unexpected endpoints from concurrent singleflight fetch")
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)
	for gerr := range errCh {
		require.NoError(t, gerr)
	}
	assert.Equal(t, int64(1), sp.TopologyCacheLoads(), "concurrent cold fetches must coalesce via singleflight")
	assert.Equal(t, int64(1), sp.TopologyCompileCount(), "concurrent cold fetches must compile topology once")

	// 2. Subsequent hits reuse the pre-compiled subscription topology without recompiling.
	for range 5 {
		prof, gerr := sp.GetProfileByToken(ctx, subRec.SubToken)
		require.NoError(t, gerr)
		require.Len(t, prof.Endpoints, 1)
	}
	assert.Equal(t, int64(1), sp.TopologyCacheLoads())
	assert.Equal(t, int64(1), sp.TopologyCompileCount())

	// 3. Host-native auto-IP fill via ClusterSyncer triggers OnTopologyChanged -> SubProvider.Invalidate()
	//    so the newly detected PublicIPv4 appears immediately without waiting for TTL expiry.
	node.PublicIPv4 = ""
	require.NoError(t, st.UpdateNode(ctx, node))
	sp.Invalidate()
	profEmpty, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	assert.Empty(t, profEmpty.Endpoints)
	revBeforeAutoIP := sp.TopologyCacheRevision()

	factory := NewMockAgentClientFactory(t)
	client := NewMockAgentClient(t)
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == node.ID })).Return(client, nil).Once()
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:  true,
		XrayVersion:  "25.5.0",
		DetectedIPv4: "203.0.113.141",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
		System:    proto.SystemMetrics{CPUPct: 5.0},
	}, nil).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:             st,
		Box:               box,
		ClientFactory:     factory,
		Clock:             func() time.Time { return now },
		OnTopologyChanged: sp.Invalidate,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name, Enabled: true})
	require.NoError(t, err)
	assert.Greater(t, sp.TopologyCacheRevision(), revBeforeAutoIP, "auto-IP update must invalidate SubProvider cache")

	profUpdated, err := sp.GetProfileByToken(ctx, subRec.SubToken)
	require.NoError(t, err)
	require.Len(t, profUpdated.Endpoints, 1)
	assert.Equal(t, "203.0.113.141", profUpdated.Endpoints[0].Host)
}

func TestPrepareCyclePreloadsMirrorsAndWarmsGatewayDNSCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	n1 := seedChainNode(t, st, box, "preload-n1", "127.0.0.1:19551", "198.51.100.151", "", "10.250.0.151", false)
	n2 := seedChainNode(t, st, box, "preload-n2", "127.0.0.1:19552", "198.51.100.152", "", "10.250.0.152", false)
	gw := seedTestGateway(t, st, box, "preload-dns-gw", "socks5://u:p@warm-gw.example.com:1080")

	// Chain 1 uses an intermediate gateway hop between n1 and n2 (exercising evaluateGraphTransitStatus's
	// resolveDialer path against the preloaded cycle DNS cache); Chain 2 uses the same gateway as terminal egress.
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "preload-c1", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &gw.ID},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &n2.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "preload-c2", EntryPort: 8443, EgressMode: topology.ChainModeGateway, GatewayID: &gw.ID, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n2.ID}},
	}))

	certExpiry := now.Add(30 * 24 * time.Hour)
	mir, err := st.CreateMirror(ctx, &store.SubscriptionMirror{
		NodeID:       n1.ID,
		Domain:       "preload-m1.example.com",
		ListenMode:   store.MirrorListenModeDedicatedPort,
		ListenPort:   2096,
		TLSMode:      store.MirrorTLSModeCustomPEM,
		CertNotAfter: &certExpiry,
		Enabled:      true,
		Status:       store.MirrorStatusActive,
	})
	require.NoError(t, err)

	var (
		dnsCalls atomic.Int32
		failLive atomic.Bool
	)
	c1 := &fakeCoreAgentClient{
		coreType:       core.CoreTypeXray,
		coreVersion:    "25.5.0",
		running:        true,
		activeInbounds: []string{"client-p8443-v4"},
	}
	c2 := &fakeCoreAgentClient{
		coreType:       core.CoreTypeXray,
		coreVersion:    "25.5.0",
		running:        true,
		activeInbounds: []string{"client-p8443-v4", "transit-v4"},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			n1.ID: c1,
			n2.ID: c2,
		}},
		Clock: func() time.Time { return now },
		ResolveIPs: func(_ context.Context, host string) ([]netip.Addr, error) {
			if failLive.Load() {
				return nil, errors.New("live DNS must not be called when PrepareCycle warmed gateway DNS cache")
			}
			if host == "warm-gw.example.com" {
				dnsCalls.Add(1)
			}
			return []netip.Addr{netip.MustParseAddr("203.0.113.155")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	cycleCtx, err := syncer.PrepareCycle(ctx)
	require.NoError(t, err)
	assert.Equal(t, int32(1), dnsCalls.Load(), "PrepareCycle must warm unique gateway hostname once per cycle")

	// Disable live DNS and delete the mirror in DB after PrepareCycle: FetchNodeSnapshot
	// (including intermediate-gateway resolveDialer probe on n1) and PopulateMirrorSnapshotMetrics
	// MUST serve from the preloaded cycle snapshot and warmed gateway DNS cache.
	failLive.Store(true)
	require.NoError(t, st.DeleteMirror(ctx, mir.ID))

	snap1, err := syncer.FetchNodeSnapshot(cycleCtx, metrics.NodeTarget{ID: n1.ID, Name: n1.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK, "intermediate gateway hop transit probe must succeed using warmed gateway DNS cache")
	c1.mu.Lock()
	require.Len(t, c1.probeTransitReq, 1, "n1 must execute transit probe through intermediate gateway dialer")
	assert.NotEmpty(t, c1.probeTransitReq[0].DialerOutboundJSON)
	c1.mu.Unlock()
	PopulateMirrorSnapshotMetrics(cycleCtx, st, now, &snap1)
	assert.False(t, snap1.MirrorsUnconfigured, "PrepareCycle must preload mirrors for PopulateMirrorSnapshotMetrics")
	require.NotNil(t, snap1.MirrorDown)
	assert.False(t, *snap1.MirrorDown)
	require.NotNil(t, snap1.MirrorCertExpiryDays)
	assert.InDelta(t, 30.0, *snap1.MirrorCertExpiryDays, 0.01)

	snap2, err := syncer.FetchNodeSnapshot(cycleCtx, metrics.NodeTarget{ID: n2.ID, Name: n2.Name, Enabled: true})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK)
	PopulateMirrorSnapshotMetrics(cycleCtx, st, now, &snap2)
	assert.True(t, snap2.MirrorsUnconfigured)
	assert.Nil(t, snap2.MirrorDown)
	assert.Equal(t, int32(1), dnsCalls.Load(), "per-node snapshots must reuse warmed gateway DNS cache")
}
