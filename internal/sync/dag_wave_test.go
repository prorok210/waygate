package sync

import (
	"context"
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
	"github.com/prorok210/waygate/internal/xray"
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
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryA.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitA.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "branch-b",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryB.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitB.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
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
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryA.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitA.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "healthy-branch",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entryB.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exitB.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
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

	syncer.nodeLocksMu.Lock()
	remaining := len(syncer.nodeLocks)
	syncer.nodeLocksMu.Unlock()
	assert.Zero(t, remaining, "ref-counted nodeLocks must auto-evict all idle entries with zero leak")
}
