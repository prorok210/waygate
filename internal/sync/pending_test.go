package sync

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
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
		RealityMode:          xray.RealityModeSelfSteal,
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
		RealityMode:          xray.RealityModeSelfSteal,
		RealitySNI:           "exit.example.com",
		CoverTLSPort:         9443,
		TransitTransport:     xray.TransitTransportVision,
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
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: testUUID(t)},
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
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &badPort.ID, TransitFamily: xray.TransitFamilyIPv4},
		},
	}
	require.NoError(t, st.CreateChain(ctx, badChain))
	err = coldSyncer.ValidateCluster(ctx)
	require.Error(t, err)
}

func TestPendingChangesPartialFailureRetryAndColdBootUserOnly(t *testing.T) {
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
