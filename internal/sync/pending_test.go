package sync

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

type orderedCoreFactory struct {
	clients map[int64]AgentClient
}

func (f orderedCoreFactory) ClientForNode(node store.Node) (AgentClient, error) {
	if c, ok := f.clients[node.ID]; ok {
		return c, nil
	}
	return nil, errors.New("unexpected node client request")
}

type orderedCoreAgent struct {
	*fakeCoreAgentClient
	name       string
	orderMu    *sync.Mutex
	applyOrder *[]string
}

func (a *orderedCoreAgent) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	a.orderMu.Lock()
	*a.applyOrder = append(*a.applyOrder, a.name)
	a.orderMu.Unlock()
	return a.fakeCoreAgentClient.ApplyCoreConfig(ctx, req)
}

func TestPendingChangesMixedCoresValidateAndApplyFlow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	privR, pubR, sidR := testRealityKeyPair(t)
	privREnc, err := box.EncryptString(privR)
	require.NoError(t, err)
	privE, pubE, sidE := testRealityKeyPair(t)
	privEEnc, err := box.EncryptString(privE)
	require.NoError(t, err)

	entry := &store.Node{
		Name:       "entry-ha",
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "192.0.2.10",
		CoreType:   core.CoreTypeHAProxy,
		Enabled:    true,
	}
	relay := &store.Node{
		Name:                 "relay-sb",
		AgentAddr:            "10.250.0.20:9223",
		PublicIPv4:           "192.0.2.20",
		CoreType:             core.CoreTypeSingbox,
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "relay.example.com",
		CoverTLSPort:         9443,
		RealityPrivateKeyEnc: privREnc,
		RealityPublicKey:     pubR,
		RealityShortID:       sidR,
		Enabled:              true,
	}
	exit := &store.Node{
		Name:                 "exit-xray",
		AgentAddr:            "10.250.0.30:9223",
		PublicIPv4:           "198.51.100.30",
		CoreType:             core.CoreTypeXray,
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		TransitTransport:     topology.TransitTransportVision,
		RealityPrivateKeyEnc: privEEnc,
		RealityPublicKey:     pubE,
		RealityShortID:       sidE,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, entry))
	require.NoError(t, st.CreateNode(ctx, relay))
	require.NoError(t, st.CreateNode(ctx, exit))

	ch := &store.Chain{
		Name:       "ha-sb-xray",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: alice.VLESSUUID},
	}))

	var orderMu sync.Mutex
	var applyOrder []string
	entryClient := &orderedCoreAgent{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeHAProxy, coreVersion: "3.1.0"},
		name:                "entry-ha",
		orderMu:             &orderMu,
		applyOrder:          &applyOrder,
	}
	relayClient := &orderedCoreAgent{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeSingbox, coreVersion: "1.12.0"},
		name:                "relay-sb",
		orderMu:             &orderMu,
		applyOrder:          &applyOrder,
	}
	exitClient := &orderedCoreAgent{
		fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1"},
		name:                "exit-xray",
		orderMu:             &orderMu,
		applyOrder:          &applyOrder,
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			entry.ID: entryClient,
			relay.ID: relayClient,
			exit.ID:  exitClient,
		}},
		Clock: clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. ValidateCluster succeeds offline without touching any agent.
	require.NoError(t, syncer.ValidateCluster(ctx))
	orderMu.Lock()
	assert.Empty(t, applyOrder)
	orderMu.Unlock()

	// 2. PendingChanges lists all 3 unapplied nodes in reverse topological order with accurate restart modes.
	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pending.HasPending)
	require.Equal(t, 3, pending.PendingCount)
	require.Equal(t, 2, pending.DisruptiveCount)
	require.Len(t, pending.Nodes, 3)

	assert.Equal(t, PendingNodeChange{
		NodeID:      exit.ID,
		NodeName:    "exit-xray",
		CoreType:    core.CoreTypeXray,
		RestartMode: RestartModeRestart,
		Disruptive:  true,
		Reason:      PendingReasonNotApplied,
	}, pending.Nodes[0])
	assert.Equal(t, PendingNodeChange{
		NodeID:      relay.ID,
		NodeName:    "relay-sb",
		CoreType:    core.CoreTypeSingbox,
		RestartMode: RestartModeReloadDisruptive,
		Disruptive:  true,
		Reason:      PendingReasonNotApplied,
	}, pending.Nodes[1])
	assert.Equal(t, PendingNodeChange{
		NodeID:      entry.ID,
		NodeName:    "entry-ha",
		CoreType:    core.CoreTypeHAProxy,
		RestartMode: RestartModeReloadGraceful,
		Disruptive:  false,
		Reason:      PendingReasonNotApplied,
	}, pending.Nodes[2])

	// 3. ApplyPendingChanges pushes exit -> relay -> entry and clears pending state.
	res, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, 3, res.AppliedCount)
	assert.Equal(t, []int64{exit.ID, relay.ID, entry.ID}, res.AppliedNodes)
	require.NotNil(t, res.Pending)
	assert.False(t, res.Pending.HasPending)
	assert.Empty(t, res.Pending.Nodes)

	orderMu.Lock()
	assert.Equal(t, []string{"exit-xray", "relay-sb", "entry-ha"}, applyOrder)
	orderMu.Unlock()

	// 4. Cold-boot syncer sees persisted LastConfigHash + LastStructuralHash -> zero pending changes.
	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			entry.ID: entryClient,
			relay.ID: relayClient,
			exit.ID:  exitClient,
		}},
		Clock: clock,
	})
	require.NoError(t, err)
	t.Cleanup(coldSyncer.Close)
	coldPending, err := coldSyncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.False(t, coldPending.HasPending)

	// 5. Structural mutation on exit marks exit pending with reason=config_changed.
	exit, err = st.GetNodeByID(ctx, exit.ID)
	require.NoError(t, err)
	exit.CoverTLSPort = 9445
	require.NoError(t, st.UpdateNode(ctx, exit))
	afterEdit, err := coldSyncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, afterEdit.HasPending)
	require.Len(t, afterEdit.Nodes, 1)
	assert.Equal(t, exit.ID, afterEdit.Nodes[0].NodeID)
	assert.Equal(t, PendingReasonConfigChanged, afterEdit.Nodes[0].Reason)

	// 6. ValidateCluster rejects invalid config without touching agents.
	badPort := &store.Node{
		Name:       "bad-node",
		AgentAddr:  "127.0.0.1:19999",
		PublicIPv4: "198.51.100.99",
		CoreType:   core.CoreTypeXray,
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, badPort))
	badChain := &store.Chain{
		Name:       "bad-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &badPort.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, badChain))
	err = coldSyncer.ValidateCluster(ctx)
	require.Error(t, err)
}

func TestPendingChangesPartialFailureRetryAndColdBootUserOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	exitNode, relayNode := seedMockClusterNodes(t, st, box)
	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	require.Len(t, chains, 1)
	ch := chains[0]

	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory := NewMockAgentClientFactory(t)
	exitClient := NewMockAgentClient(t)
	relayClient := NewMockAgentClient(t)

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)

	loaded, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	exitRendered, err := syncer.renderClusterNodeConfig(loaded, *exitNode)
	require.NoError(t, err)
	relayRendered, err := syncer.renderClusterNodeConfig(loaded, *relayNode)
	require.NoError(t, err)
	exitHash, exitStruct := exitRendered.hash, exitRendered.structuralHash
	relayHash, relayStruct := relayRendered.hash, relayRendered.structuralHash

	// 1. Apply fails on relayNode after exitNode succeeds -> exitNode converges, relayNode stays pending with LastError.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Once()
	exitClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
		return req.ExpectedHash == exitHash && !req.NoRestart
	})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: exitHash, XrayVersion: "25.5.1"}, nil).Once()

	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Once()
	relayClient.EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(nil, errors.New("dial tcp timeout")).Once()

	_, err = syncer.ApplyPendingChanges(ctx)
	require.Error(t, err)

	pendingAfterFail, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingAfterFail.HasPending)
	require.Len(t, pendingAfterFail.Nodes, 1)
	assert.Equal(t, relayNode.ID, pendingAfterFail.Nodes[0].NodeID)
	assert.Contains(t, pendingAfterFail.Nodes[0].LastError, "timeout")

	// 2. Retry ApplyPendingChanges skips already-converged exitNode (Health check -> no restart) and applies relayNode.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Once()
	exitClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: true, ConfigHash: exitHash}, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Once()
	relayClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
		return req.ExpectedHash == relayHash && !req.NoRestart
	})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: relayHash, XrayVersion: "25.5.1"}, nil).Once()

	res, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{relayNode.ID}, res.AppliedNodes)
	assert.False(t, res.Pending.HasPending)

	gotExit, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	assert.Equal(t, exitStruct, gotExit.LastStructuralHash)
	gotRelay, err := st.GetNodeByID(ctx, relayNode.ID)
	require.NoError(t, err)
	assert.Equal(t, relayStruct, gotRelay.LastStructuralHash)

	// 3. Adding a regular user after cold boot does NOT put Xray nodes into PendingChanges.
	bob := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "bob",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, bob.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: bob.VLESSUUID},
	}))

	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	pendingUserOnly, err := coldSyncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.False(t, pendingUserOnly.HasPending)
}

func TestReconcileDriftDoesNotApplyPendingEditsOnCrashRecovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	exitNode, relayNode := seedMockClusterNodes(t, st, box)
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, exitNode.ID, now, "25.5.1", "old-exit-hash", "old-exit-struct", ""))
	require.NoError(t, st.UpdateNodeAppliedStatus(ctx, relayNode.ID, now, "25.5.1", "old-relay-hash", "old-relay-struct", ""))

	factory := NewMockAgentClientFactory(t)
	exitClient := NewMockAgentClient(t)
	relayClient := NewMockAgentClient(t)

	// exitNode is crashed on disk ("old-exit-hash") while CP has pending edits -> recover via RestartXray ONLY (no ApplyConfig!).
	// relayNode has never been applied on disk (Health.ConfigHash == "") -> do not push or restart.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Once()
	exitClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: false, ConfigHash: "old-exit-hash"}, nil).Once()
	exitClient.EXPECT().RestartXray(mock.Anything).Return(&proto.RestartResponse{Restarted: true, XrayVersion: "25.5.1"}, nil).Once()

	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Once()
	relayClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{XrayRunning: false, ConfigHash: ""}, nil).Once()

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)

	require.NoError(t, syncer.ReconcileDrift(ctx))
}

func TestPendingChangesSkipsUnconfiguredNewlySwitchedXrayNode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// Node switched from none -> xray before REALITY keys/config are populated.
	node := &store.Node{
		Name:       "fresh-xray-switch",
		AgentAddr:  "127.0.0.1:19499",
		CoreType:   core.CoreTypeXray,
		PublicIPv4: "198.51.100.99",
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
	})
	require.NoError(t, err)

	pending, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.False(t, pending.HasPending)
	assert.Empty(t, pending.Nodes)
}

func TestApplyPendingChangesSkipsUnconfiguredNodeAndHandlesColdBootUserOnlyAndMigratedRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	exitNode, relayNode := seedMockClusterNodes(t, st, box)
	// Add a freshly switched unconfigured xray node (no REALITY key, no applied hashes).
	unconfigured := &store.Node{
		Name:       "unconfigured-xray",
		AgentAddr:  "127.0.0.1:19599",
		CoreType:   core.CoreTypeXray,
		PublicIPv4: "203.0.113.99",
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, unconfigured))

	chains, err := st.ListChains(ctx)
	require.NoError(t, err)
	require.Len(t, chains, 1)
	ch := chains[0]
	alice := createTestUserSub(t, st, &store.Subscription{
		XrayEmail: "alice",
		VLESSUUID: testUUID(t),
		SubToken:  testSubToken(t),
		Status:    "active",
		CreatedAt: now,
	})
	require.NoError(t, st.SetSubscriptionChains(ctx, alice.ID, []store.SubscriptionChain{
		{ChainID: ch.ID, ClientUUID: alice.VLESSUUID},
	}))

	factory := NewMockAgentClientFactory(t)
	exitClient := NewMockAgentClient(t)
	relayClient := NewMockAgentClient(t)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	loaded, err := syncer.loadClusterStateWithOpts(ctx, true, 0, true)
	require.NoError(t, err)
	exitRendered, err := syncer.renderClusterNodeConfig(loaded, *exitNode)
	require.NoError(t, err)
	relayRendered, err := syncer.renderClusterNodeConfig(loaded, *relayNode)
	require.NoError(t, err)

	// 1. ApplyPendingChanges succeeds for exit + relay even with unconfigured node present.
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Once()
	exitClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
		return req.ExpectedHash == exitRendered.hash && !req.NoRestart
	})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: exitRendered.hash, XrayVersion: "25.5.1"}, nil).Once()
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == relayNode.ID })).Return(relayClient, nil).Once()
	relayClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
		return req.ExpectedHash == relayRendered.hash && !req.NoRestart
	})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: relayRendered.hash, XrayVersion: "25.5.1"}, nil).Once()

	res, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{exitNode.ID, relayNode.ID}, res.AppliedNodes)
	assert.False(t, res.Pending.HasPending)

	// 2. Cold-boot classifyTopoNodeMatch treats uppercase matching LastStructuralHash as user-only drift.
	coldSyncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         clock,
	})
	require.NoError(t, err)
	t.Cleanup(coldSyncer.Close)

	userOnlyItem := exitRendered
	userOnlyItem.hash = "different-user-hash"
	userOnlyItem.legacyHash = ""
	userOnlyItem.node.LastConfigHash = exitRendered.hash
	userOnlyItem.node.LastStructuralHash = strings.ToUpper(exitRendered.structuralHash)
	matchKind, prevHash := coldSyncer.classifyTopoNodeMatch(userOnlyItem)
	assert.Equal(t, topoMatchUserOnlyDrift, matchKind)
	assert.Equal(t, exitRendered.hash, prevHash)
	assert.False(t, coldSyncer.isRenderedNodePending(userOnlyItem))

	// 3. reconcileNodeDriftLocked treats pre-0004 migrated row (empty LastStructuralHash, matching LastConfigHash)
	// and uppercase LastStructuralHash as non-pending (re-converges stopped core instead of suppressing).
	migratedItem := exitRendered
	migratedItem.node.LastConfigHash = exitRendered.hash
	migratedItem.node.LastStructuralHash = ""
	assert.False(t, coldSyncer.isRenderedNodePending(migratedItem))
	factory.EXPECT().ClientForNode(mock.MatchedBy(func(n store.Node) bool { return n.ID == exitNode.ID })).Return(exitClient, nil).Once()
	exitClient.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning: false,
		ConfigHash:  "",
	}, nil).Once()
	exitClient.EXPECT().ApplyConfig(mock.Anything, mock.MatchedBy(func(req *proto.ApplyConfigRequest) bool {
		return req.ExpectedHash == migratedItem.hash && !req.NoRestart
	})).Return(&proto.ApplyConfigResponse{Applied: true, ConfigHash: migratedItem.hash, XrayVersion: "25.5.1"}, nil).Once()
	require.NoError(t, coldSyncer.reconcileNodeDriftLocked(ctx, loaded, migratedItem))
}

func TestDNSResolveCacheTTLAndNonBlockingLookup(t *testing.T) {
	t.Parallel()

	var nowMu sync.Mutex
	cur := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return cur
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		cur = cur.Add(d)
		nowMu.Unlock()
	}

	var calls atomic.Int32
	blockCh := make(chan struct{})
	var blockOnHost atomic.Bool

	cache := newDNSResolveCache(func(ctx context.Context, host string) ([]netip.Addr, error) {
		calls.Add(1)
		if blockOnHost.Load() {
			select {
			case <-blockCh:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if host == "fail.example.com" {
			return nil, errors.New("nxdomain")
		}
		return []netip.Addr{netip.MustParseAddr("198.51.100.77")}, nil
	}, clock)
	defer func() {
		close(blockCh)
		cache.Close()
	}()

	// 1. Fresh resolve populates cache; non-blocking lookup within TTL hits without calling resolver.
	ips, err := cache.ResolveFresh(context.Background(), "ok.example.com")
	require.NoError(t, err)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.77")}, ips)
	assert.Equal(t, int32(1), calls.Load())

	ips2, hit, err := cache.LookupNonBlocking("ok.example.com")
	require.True(t, hit)
	require.NoError(t, err)
	assert.Equal(t, ips, ips2)
	assert.Equal(t, int32(1), calls.Load(), "TTL hit must not invoke resolver")

	// 2. Non-blocking lookup on a cold uncached host must return immediately even when resolver hangs.
	blockOnHost.Store(true)
	start := time.Now()
	_, hit, _ = cache.LookupNonBlocking("slow.example.com")
	assert.False(t, hit)
	assert.Less(t, time.Since(start), 250*time.Millisecond, "non-blocking lookup must not wait on external DNS")

	// 3. Advancing past TTL triggers background refresh while returning stale value immediately.
	advance(defaultDNSCachePositiveTTL + time.Second)
	start = time.Now()
	staleIPs, hit, err := cache.LookupNonBlocking("ok.example.com")
	require.True(t, hit)
	require.NoError(t, err)
	assert.Equal(t, ips, staleIPs)
	assert.Less(t, time.Since(start), 250*time.Millisecond)
}

func TestPendingChangesDoesNotBlockOnSyncMuOrSlowDNS(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	node := &store.Node{
		Name:                 "pending-nonblock",
		AgentAddr:            "127.0.0.1:19611",
		PublicIPv4:           "198.51.100.66",
		CoreType:             core.CoreTypeXray,
		ConfigMode:           core.ConfigModeManaged,
		RealityMode:          topology.RealityModeExternal,
		RealitySNI:           "slow-decoy.example.com",
		RealityDest:          "slow-decoy.example.com:443",
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@slow-gw.example.com:1080#SlowGW", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	gw := &store.ExternalGateway{Name: "SlowGW", Protocol: parsedUp.Protocol, ConfigEnc: upEnc}
	require.NoError(t, st.CreateExternalGateway(ctx, gw))

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "nonblock-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}))

	releaseDNS := make(chan struct{})
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
		ResolveIPs: func(rctx context.Context, _ string) ([]netip.Addr, error) {
			select {
			case <-releaseDNS:
				return []netip.Addr{netip.MustParseAddr("203.0.113.88")}, nil
			case <-rctx.Done():
				return nil, rctx.Err()
			}
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		close(releaseDNS)
		syncer.Close()
	})

	// Hold the node's per-node lock explicitly to simulate an in-flight Apply/Reconcile while calling read-only PendingChanges.
	unlockNode := syncer.lockNode(node.ID)
	defer unlockNode()

	callCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()
	pending, err := syncer.PendingChanges(callCtx)
	require.NoError(t, err, "PendingChanges must never block on syncMu or hanging external DNS")
	require.True(t, pending.HasPending)
	require.Len(t, pending.Nodes, 1)
	assert.Equal(t, node.ID, pending.Nodes[0].NodeID)
}

func TestPendingChangesConsumesCachedDNSAndHandlesIPv6ExternalDest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	priv, pub, sid := testRealityKeyPair(t)
	privEnc, err := box.EncryptString(priv)
	require.NoError(t, err)

	// 1. IPv6 literal external reality_dest ([2001:db8::1]:443) must be parsed with net.SplitHostPort
	//    and NEVER trigger a bogus DNS lookup for "2001".
	ipv6Node := &store.Node{
		Name:                 "ipv6-dest-node",
		AgentAddr:            "127.0.0.1:19612",
		PublicIPv4:           "198.51.100.67",
		CoreType:             core.CoreTypeXray,
		ConfigMode:           core.ConfigModeManaged,
		RealityMode:          topology.RealityModeExternal,
		RealitySNI:           "ipv6-decoy.example.com",
		RealityDest:          "[2001:db8::1]:443",
		RealityPrivateKeyEnc: privEnc,
		RealityPublicKey:     pub,
		RealityShortID:       sid,
		Enabled:              true,
	}
	require.NoError(t, st.CreateNode(ctx, ipv6Node))

	var dnsMu sync.Mutex
	var queriedHosts []string
	var failLiveResolve atomic.Bool

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
		ResolveIPs: func(_ context.Context, host string) ([]netip.Addr, error) {
			dnsMu.Lock()
			queriedHosts = append(queriedHosts, host)
			dnsMu.Unlock()
			if failLiveResolve.Load() {
				return nil, errors.New("live DNS must not be called on cache hit")
			}
			if host == "rebound-gw.example.com" {
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("203.0.113.88")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	pendingIPv6, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.True(t, pendingIPv6.HasPending)
	dnsMu.Lock()
	assert.Empty(t, queriedHosts, "IPv6 literal reality_dest must never trigger DNS queries")
	dnsMu.Unlock()

	// 2. Prime dnsResolveCache with a forbidden private IP for rebound-gw.example.com,
	//    then disable live resolution and confirm PendingChanges consumes the cached SSRF error
	//    without calling the live resolver.
	_, err = syncer.dnsCache.ResolveFresh(ctx, "rebound-gw.example.com")
	require.NoError(t, err)

	parsedUp, err := upstream.ParseAndValidate("socks5://user1:pass1@rebound-gw.example.com:1080#ReboundGW", upstream.ValidateOptions{})
	require.NoError(t, err)
	upEnc, err := box.EncryptString(parsedUp.NormalizedConfig)
	require.NoError(t, err)
	gw := &store.ExternalGateway{Name: "ReboundGW", Protocol: parsedUp.Protocol, ConfigEnc: upEnc}
	require.NoError(t, st.CreateExternalGateway(ctx, gw))

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "cached-ssrf-chain",
		EntryPort:  8443,
		EgressMode: topology.ChainModeGateway,
		GatewayID:  &gw.ID,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &ipv6Node.ID}},
	}))

	dnsMu.Lock()
	queriedHosts = nil
	dnsMu.Unlock()
	failLiveResolve.Store(true)

	_, err = syncer.PendingChanges(ctx)
	require.Error(t, err, "PendingChanges must consume cached private IP from dnsResolveCache")
	assert.Contains(t, err.Error(), "forbidden")

	dnsMu.Lock()
	assert.Empty(t, queriedHosts, "PendingChanges cache hit must not invoke live DNS resolver")
	dnsMu.Unlock()
}

func TestApplyPendingChangesReturnsFullPerNodeReportAndAggregatedErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	// 3 independent branches in reverse topological DAG waves:
	// Wave 0: [exit-ok, exit-fail-1, exit-fail-2]
	// Wave 1: [entry-ok (depends on exit-ok), entry-skipped (depends on exit-fail-1)]
	exitOK := seedChainNode(t, st, box, "exit-ok", "127.0.0.1:29601", "198.51.100.101", "", "10.250.0.101", false)
	entryOK := seedChainNode(t, st, box, "entry-ok", "127.0.0.1:29602", "198.51.100.102", "", "10.250.0.102", false)
	exitFail1 := seedChainNode(t, st, box, "exit-fail-1", "127.0.0.1:29603", "198.51.100.103", "", "10.250.0.103", false)
	entrySkipped := seedChainNode(t, st, box, "entry-skipped", "127.0.0.1:29604", "198.51.100.104", "", "10.250.0.104", false)
	exitFail2 := seedChainNode(t, st, box, "exit-fail-2", "127.0.0.1:29605", "198.51.100.105", "", "10.250.0.105", false)

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "ok-branch", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryOK.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitOK.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "fail-branch", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entrySkipped.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitFail1.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "fail-solo", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &exitFail2.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	errFail1 := errors.New("exit-fail-1 agent unreachable")
	errFail2 := errors.New("exit-fail-2 tls handshake failed")

	factory := NewMockAgentClientFactory(t)
	clients := map[int64]*MockAgentClient{
		exitOK.ID:       NewMockAgentClient(t),
		entryOK.ID:      NewMockAgentClient(t),
		exitFail1.ID:    NewMockAgentClient(t),
		entrySkipped.ID: NewMockAgentClient(t),
		exitFail2.ID:    NewMockAgentClient(t),
	}
	factory.EXPECT().ClientForNode(mock.Anything).RunAndReturn(func(n store.Node) (AgentClient, error) {
		return clients[n.ID], nil
	})

	clients[exitOK.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash, XrayVersion: "25.5.1"}, nil
	}).Once()
	clients[entryOK.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).RunAndReturn(func(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
		return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash, XrayVersion: "25.5.1"}, nil
	}).Once()
	clients[exitFail1.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(nil, errFail1).Once()
	clients[exitFail2.ID].EXPECT().ApplyConfig(mock.Anything, mock.Anything).Return(nil, errFail2).Once()
	// entrySkipped MUST NOT be touched because its downstream exit-fail-1 failed.

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	syncer, err := NewClusterSyncer(SyncerConfig{Store: st, Box: box, ClientFactory: factory, Logger: logger})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	res, applyErr := syncer.ApplyPendingChanges(ctx)
	require.Error(t, applyErr)
	require.ErrorIs(t, applyErr, errFail1, "aggregated error must preserve exit-fail-1 failure")
	require.ErrorIs(t, applyErr, errFail2, "aggregated error must preserve exit-fail-2 failure")
	var recErr *ReconcileError
	require.ErrorAs(t, applyErr, &recErr, "aggregated error must still satisfy errors.As(*ReconcileError)")

	loggedOutput := logBuf.String()
	assert.Contains(t, loggedOutput, "exit-fail-1", "failApplyReconcile must log every ReconcileError in joined wave failures")
	assert.Contains(t, loggedOutput, "exit-fail-2", "failApplyReconcile must log non-first ReconcileError entries too")

	require.NotNil(t, res, "ApplyPendingChanges must return full per-node report even on partial wave failure")
	assert.Equal(t, []int64{exitOK.ID, entryOK.ID}, res.AppliedNodes)
	assert.Equal(t, 2, res.AppliedCount)
	assert.ElementsMatch(t, []int64{exitFail1.ID, exitFail2.ID}, res.FailedNodes)
	assert.Equal(t, []int64{entrySkipped.ID}, res.SkippedNodes)

	require.NotNil(t, res.Pending)
	assert.True(t, res.Pending.HasPending)
	assert.Equal(t, 3, res.Pending.PendingCount)
}

func TestValidateClusterSnapshotInTxFailsClosedOnDNSCacheMiss(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var resolveCalls int
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: NewMockAgentClientFactory(t),
		Clock: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
		ResolveIPs: func(_ context.Context, _ string) ([]netip.Addr, error) {
			mu.Lock()
			resolveCalls++
			mu.Unlock()
			return []netip.Addr{netip.MustParseAddr("203.0.113.40")}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	node := seedChainNode(t, st, box, "tx-dns-node", "127.0.0.1:29701", "198.51.100.141", "", "10.250.0.141", false)
	node.RealityMode = topology.RealityModeExternal
	node.RealitySNI = "uncached-dest.example.com"
	node.RealityDest = "uncached-dest.example.com:443"
	require.NoError(t, st.UpdateNode(ctx, node))

	gw := seedTestGateway(t, st, box, "tx-dns-gw", "socks5://u:p@uncached-gw.example.com:1080")
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "tx-dns-chain", EntryPort: 8443, EgressMode: topology.ChainModeGateway, GatewayID: &gw.ID, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID}},
	}))

	snap, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)

	// 1. Cold cache: ValidateClusterSnapshotInTx MUST fail closed with ErrDNSCacheMiss
	// without issuing live DNS lookups inside the transaction.
	err = syncer.ValidateClusterSnapshotInTx(ctx, snap)
	require.ErrorIs(t, err, ErrDNSCacheMiss)
	mu.Lock()
	assert.Zero(t, resolveCalls, "ValidateClusterSnapshotInTx must never perform live DNS I/O")
	mu.Unlock()

	// 2. Warm only the external REALITY dest, leaving the gateway uncached: MUST still fail closed with ErrDNSCacheMiss.
	_, err = syncer.dnsCache.ResolveFresh(ctx, "uncached-dest.example.com")
	require.NoError(t, err)
	err = syncer.ValidateClusterSnapshotInTx(ctx, snap)
	require.ErrorIs(t, err, ErrDNSCacheMiss)

	// 3. PrevalidateClusterSnapshotDNS warms both hosts -> ValidateClusterSnapshotInTx succeeds with zero live DNS.
	require.NoError(t, syncer.PrevalidateClusterSnapshotDNS(ctx, snap))
	mu.Lock()
	callsBeforeTx := resolveCalls
	mu.Unlock()

	require.NoError(t, syncer.ValidateClusterSnapshotInTx(ctx, snap))
	mu.Lock()
	assert.Equal(t, callsBeforeTx, resolveCalls, "cached ValidateClusterSnapshotInTx must not issue network DNS")
	now = now.Add(10 * time.Minute)
	mu.Unlock()

	// 4. After TTL expiry, ValidateClusterSnapshotInTx fails closed again with ErrDNSCacheMiss.
	err = syncer.ValidateClusterSnapshotInTx(ctx, snap)
	require.ErrorIs(t, err, ErrDNSCacheMiss)
}

func TestReconcileNodeDriftCurrentTickDetectionAndCrashedDriftedCorePush(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	node := seedChainNode(t, st, box, "drift-tick-node", "127.0.0.1:29711", "198.51.100.151", "", "10.250.0.151", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name:       "drift-tick-chain",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	client := &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{node.ID: client}},
		Clock:         func() time.Time { return now },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Baseline: apply once so LastConfigHash, LastStructuralHash, and ObservedConfigHash all match target.
	res, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{node.ID}, res.AppliedNodes)
	require.False(t, res.Pending.HasPending)
	targetHash := client.configHash
	require.NotEmpty(t, targetHash)

	// 1. Out-of-band on-disk tamper while core is running: DB ObservedConfigHash still equals targetHash
	//    before ReconcileDrift runs, so detection MUST happen on the current tick from fresh Health().
	client.mu.Lock()
	client.running = true
	client.configHash = "on-disk-drifted-hash-aaa"
	applyBefore := len(client.applyCoreCalls) + len(client.applyXrayCalls)
	restartBefore := len(client.restartCoreReqs) + client.restartXrayCnt
	client.mu.Unlock()

	require.NoError(t, syncer.ReconcileDrift(ctx))

	client.mu.Lock()
	assert.Equal(t, applyBefore, len(client.applyCoreCalls)+len(client.applyXrayCalls), "running drifted core must not be silently pushed")
	assert.Equal(t, restartBefore, len(client.restartCoreReqs)+client.restartXrayCnt, "running drifted core must not be silently restarted")
	client.mu.Unlock()

	stored, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "on-disk-drifted-hash-aaa", stored.ObservedConfigHash)

	pendingDrift, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingDrift.HasPending)
	require.Len(t, pendingDrift.Nodes, 1)
	assert.Equal(t, PendingReasonObservedDrift, pendingDrift.Nodes[0].Reason)

	// 2. Core crashes with ONLY on-disk drift (no unapplied CP spec edits): ReconcileDrift MUST push
	//    the confirmed target config rather than restarting the tampered on-disk config.
	client.mu.Lock()
	client.running = false
	client.configHash = "on-disk-drifted-hash-bbb"
	applyBeforeCrash := len(client.applyCoreCalls) + len(client.applyXrayCalls)
	restartBeforeCrash := len(client.restartCoreReqs) + client.restartXrayCnt
	client.mu.Unlock()

	require.NoError(t, syncer.ReconcileDrift(ctx))

	client.mu.Lock()
	assert.Equal(t, applyBeforeCrash+1, len(client.applyCoreCalls)+len(client.applyXrayCalls), "crashed drifted core without pending CP edits must push confirmed target config")
	assert.Equal(t, restartBeforeCrash, len(client.restartCoreReqs)+client.restartXrayCnt, "crashed drifted core without pending CP edits must not call RestartCore on drifted disk file")
	assert.Equal(t, targetHash, client.configHash)
	assert.True(t, client.running)
	client.mu.Unlock()

	pendingAfterRecover, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	assert.False(t, pendingAfterRecover.HasPending)

	// 3. Structural CP edit + crashed core: hasUnappliedSpecEdits=true -> MUST NOT push unapplied edits;
	//    must restart existing on-disk config and keep reason=config_changed.
	stored, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	stored.CoverTLSPort = 9448
	require.NoError(t, st.UpdateNode(ctx, stored))

	client.mu.Lock()
	client.running = false
	client.configHash = "on-disk-drifted-hash-ccc"
	applyBeforeEditedCrash := len(client.applyCoreCalls) + len(client.applyXrayCalls)
	restartBeforeEditedCrash := len(client.restartCoreReqs) + client.restartXrayCnt
	client.mu.Unlock()

	require.NoError(t, syncer.ReconcileDrift(ctx))

	client.mu.Lock()
	assert.Equal(t, applyBeforeEditedCrash, len(client.applyCoreCalls)+len(client.applyXrayCalls), "crashed core with unapplied CP edits must never push unapplied edits")
	assert.Equal(t, restartBeforeEditedCrash+1, len(client.restartCoreReqs)+client.restartXrayCnt, "crashed core with unapplied CP edits must recover stopped core via restart")
	client.mu.Unlock()

	pendingEdited, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.True(t, pendingEdited.HasPending)
	require.Len(t, pendingEdited.Nodes, 1)
	assert.Equal(t, PendingReasonConfigChanged, pendingEdited.Nodes[0].Reason)
}

func TestApplyPendingChangesExcludesNonPendingNodesFromFailedAndSkipped(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exitNode := seedChainNode(t, st, box, "align-exit", "127.0.0.1:29721", "198.51.100.161", "", "10.250.0.161", false)
	entryNode := seedChainNode(t, st, box, "align-entry", "127.0.0.1:29722", "198.51.100.162", "", "10.250.0.162", false)
	soloNode := seedChainNode(t, st, box, "align-solo", "127.0.0.1:29723", "198.51.100.163", "", "10.250.0.163", false)

	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "align-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "align-solo-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &soloNode.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	exitClient := &failingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}}
	entryClient := &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}
	soloClient := &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exitNode.ID:  exitClient,
			entryNode.ID: entryClient,
			soloNode.ID:  soloClient,
		}},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// 1. Apply all 3 nodes cleanly so none are pending.
	initRes, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Len(t, initRes.AppliedNodes, 3)

	// 2. Edit ONLY exitNode.CoverTLSPort (entryNode and soloNode rendered configs do not change).
	exitReloaded, err := st.GetNodeByID(ctx, exitNode.ID)
	require.NoError(t, err)
	exitReloaded.CoverTLSPort = 9449
	require.NoError(t, st.UpdateNode(ctx, exitReloaded))

	pendingBefore, err := syncer.PendingChanges(ctx)
	require.NoError(t, err)
	require.Len(t, pendingBefore.Nodes, 1)
	assert.Equal(t, exitNode.ID, pendingBefore.Nodes[0].NodeID)

	// 3. Fail exitNode apply: non-pending upstream entryNode and sibling soloNode MUST NOT
	//    be reported in AppliedNodes, FailedNodes, or SkippedNodes.
	exitClient.setApplyErr(errors.New("simulated exit apply failure"))

	failRes, applyErr := syncer.ApplyPendingChanges(ctx)
	require.Error(t, applyErr)
	require.NotNil(t, failRes)
	assert.Empty(t, failRes.AppliedNodes)
	assert.Equal(t, []int64{exitNode.ID}, failRes.FailedNodes)
	assert.Empty(t, failRes.SkippedNodes, "non-pending upstream entryNode must not leak into SkippedNodes")
}

type failingCoreAgent struct {
	*fakeCoreAgentClient
	errMu    sync.Mutex
	applyErr error
}

func (f *failingCoreAgent) setApplyErr(err error) {
	f.errMu.Lock()
	f.applyErr = err
	f.errMu.Unlock()
}

func (f *failingCoreAgent) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	f.errMu.Lock()
	err := f.applyErr
	f.errMu.Unlock()
	if err != nil {
		return nil, err
	}
	return f.fakeCoreAgentClient.ApplyCoreConfig(ctx, req)
}

func (f *failingCoreAgent) ApplyConfig(ctx context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	f.errMu.Lock()
	err := f.applyErr
	f.errMu.Unlock()
	if err != nil {
		return nil, err
	}
	return f.fakeCoreAgentClient.ApplyConfig(ctx, req)
}
