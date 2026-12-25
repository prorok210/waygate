package sync

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestPendingChangesCacheHitInvalidationAndMutationIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exitNode := seedChainNode(t, st, box, "cache-exit", "127.0.0.1:29801", "198.51.100.181", "", "10.250.0.181", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "cache-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Cold compute populates cache.
	first, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, first.HasPending)
	require.Len(t, first.Nodes, 1)
	assert.Equal(t, int64(1), syncer.PendingComputeCount())
	assert.Equal(t, int64(1), syncer.CompileCount())

	// Mutate caller-owned return value; cache must stay isolated.
	first.HasPending = false
	first.PendingCount = 999
	first.Nodes[0].NodeName = "mutated-by-caller"
	first.Nodes = append(first.Nodes, PendingNodeChange{NodeID: 9999, NodeName: "extra"})

	// 2. Second read hits cache without recomputing or compiling and returns clean clone.
	second, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, second.HasPending)
	assert.Equal(t, 1, second.PendingCount)
	require.Len(t, second.Nodes, 1)
	assert.Equal(t, "cache-exit", second.Nodes[0].NodeName)
	assert.Equal(t, int64(1), syncer.PendingComputeCount())
	assert.Equal(t, int64(1), syncer.CompileCount())

	// 3. Explicit invalidation bumps topology_revision and forces recompute.
	revBefore := syncer.TopologyRevision()
	syncer.InvalidatePendingCache()
	assert.Greater(t, syncer.TopologyRevision(), revBefore)

	third, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, third.HasPending)
	assert.Equal(t, int64(2), syncer.PendingComputeCount())

	// 4. notifyPendingChanged invalidates cache cleanly.
	revBefore = syncer.TopologyRevision()
	syncer.notifyPendingChanged()
	assert.Greater(t, syncer.TopologyRevision(), revBefore)
	_, err = syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), syncer.PendingComputeCount())

	// 5. notifyTopologyChanged invalidates cache cleanly.
	revBefore = syncer.TopologyRevision()
	syncer.notifyTopologyChanged()
	assert.Greater(t, syncer.TopologyRevision(), revBefore)
	_, err = syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(4), syncer.PendingComputeCount())

	// 6. Direct DB mutation changes snapshot fingerprint even without explicit invalidation.
	stored, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	stored.Name = "cache-exit-renamed"
	require.NoError(t, st.UpdateNode(ctx, stored))

	renamed, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.Len(t, renamed.Nodes, 1)
	assert.Equal(t, "cache-exit-renamed", renamed.Nodes[0].NodeName)
	assert.Equal(t, int64(5), syncer.PendingComputeCount())
}

func TestPendingChangesSingleflightCoalescesConcurrentColdComputes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exitNode := seedChainNode(t, st, box, "sf-exit", "127.0.0.1:29811", "198.51.100.182", "", "10.250.0.182", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "sf-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	entered := make(chan struct{})
	release := make(chan struct{})
	var hookOnce sync.Once
	syncer.pending.beforeComputeHook = func() {
		hookOnce.Do(func() {
			close(entered)
			<-release
		})
	}

	const waiters = 16
	results := make([]*ClusterPendingChanges, waiters)
	errs := make([]error, waiters)
	var wg sync.WaitGroup
	for i := range waiters {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = syncer.PendingChanges(ctx)
		}(i)
	}

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first pending compute to enter")
	}
	close(release)
	wg.Wait()

	assert.Equal(t, int64(1), syncer.PendingComputeCount(), "concurrent cold PendingChanges must coalesce via singleflight")
	for i := range waiters {
		require.NoError(t, errs[i])
		require.NotNil(t, results[i])
		require.Len(t, results[i].Nodes, 1)
		assert.Equal(t, "sf-exit", results[i].Nodes[0].NodeName)
		results[i].Nodes[0].NodeName = "mutated"
	}

	// Ensure cached entry remained uncorrupted after all concurrent callers mutated their clones.
	after, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.Len(t, after.Nodes, 1)
	assert.Equal(t, "sf-exit", after.Nodes[0].NodeName)
	assert.Equal(t, int64(1), syncer.PendingComputeCount())
}

func TestPendingChangesInFlightInvalidationDoesNotStoreStaleEntry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exitNode := seedChainNode(t, st, box, "race-exit", "127.0.0.1:29812", "198.51.100.183", "", "10.250.0.183", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "race-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	entered := make(chan struct{})
	release := make(chan struct{})
	var armed atomic.Bool
	armed.Store(true)
	syncer.pending.beforeComputeHook = func() {
		if armed.CompareAndSwap(true, false) {
			close(entered)
			<-release
		}
	}

	done := make(chan error, 1)
	go func() {
		_, cerr := syncer.PendingChanges(ctx)
		done <- cerr
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for in-flight compute")
	}

	syncer.InvalidatePendingCache()
	close(release)
	require.NoError(t, <-done)

	syncer.pending.mu.RLock()
	cached := syncer.pending.entry
	syncer.pending.mu.RUnlock()
	assert.Nil(t, cached, "in-flight result computed for superseded topology_revision must not populate cache")

	// Next read must recompute under the new revision and populate cache.
	_, err = syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(2), syncer.PendingComputeCount())
}

func TestValidateClusterSnapshotInTxIsStructuralOnlyAndFailClosed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
		ResolveIPs: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("203.0.113.55")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	n1 := seedChainNode(t, st, box, "struct-n1", "127.0.0.1:29821", "198.51.100.184", "", "10.250.0.184", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "struct-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &n1.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	snap, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)

	// 1. Valid snapshot passes structural in-tx validation with ZERO wire renders.
	require.NoError(t, syncer.ValidateClusterSnapshotInTx(ctx, snap))
	assert.Equal(t, int64(1), syncer.CompileCount())
	assert.Equal(t, int64(0), syncer.RenderCount(), "ValidateClusterSnapshotInTx must not render full core configs")

	// 2. Invalid topology (unsupported core type) still fails closed inside tx without rendering.
	badSnap := *snap
	badNodes := append([]store.Node(nil), snap.Nodes...)
	badNodes[0].CoreType = "invalid-core"
	badSnap.Nodes = badNodes
	require.Error(t, syncer.ValidateClusterSnapshotInTx(ctx, &badSnap))
	assert.Equal(t, int64(0), syncer.RenderCount())

	// 3. Corrupt REALITY private key still fails closed inside tx without rendering.
	corruptSnap := *snap
	corruptNodes := append([]store.Node(nil), snap.Nodes...)
	corruptNodes[0].CoreType = core.CoreTypeXray
	corruptNodes[0].RealityPrivateKeyEnc = "corrupt-key"
	corruptSnap.Nodes = corruptNodes
	require.Error(t, syncer.ValidateClusterSnapshotInTx(ctx, &corruptSnap))
	assert.Equal(t, int64(0), syncer.RenderCount())

	// 4. Uncached external destination fails closed with ErrDNSCacheMiss without rendering.
	dnsSnap := *snap
	dnsNodes := append([]store.Node(nil), snap.Nodes...)
	dnsNodes[0].RealityMode = topology.RealityModeExternal
	dnsNodes[0].RealitySNI = "uncached.example.com"
	dnsNodes[0].RealityDest = "uncached.example.com:443"
	dnsSnap.Nodes = dnsNodes
	require.ErrorIs(t, syncer.ValidateClusterSnapshotInTx(ctx, &dnsSnap), ErrDNSCacheMiss)
	assert.Equal(t, int64(0), syncer.RenderCount())

	// 5. Full ValidateClusterSnapshot (outside tx) still performs full core-config rendering.
	require.NoError(t, syncer.ValidateClusterSnapshot(ctx, snap))
	assert.Positive(t, syncer.RenderCount(), "ValidateClusterSnapshot outside tx must run full wire rendering")
}
