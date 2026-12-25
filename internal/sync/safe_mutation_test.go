package sync

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type getCoreConfigOverrideAgent struct {
	*rollbackRecordingCoreAgent
	getErr  error
	getResp *proto.GetCoreConfigResponse
	useResp bool
}

func (a *getCoreConfigOverrideAgent) GetCoreConfig(ctx context.Context) (*proto.GetCoreConfigResponse, error) {
	if a.getErr != nil {
		return nil, a.getErr
	}
	if a.useResp {
		return a.getResp, nil
	}
	return a.fakeCoreAgentClient.GetCoreConfig(ctx)
}

func TestReconcileUpstreamPeersWavesRollbackOnPartialWaveFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "up-exit", "127.0.0.1:29811", "198.51.100.111", "", "10.250.0.111", false)
	relay := seedChainNode(t, st, box, "up-relay", "127.0.0.1:29812", "198.51.100.112", "", "10.250.0.112", false)
	entry := seedChainNode(t, st, box, "up-entry", "127.0.0.1:29813", "198.51.100.113", "", "10.250.0.113", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "up-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "up-exit"}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "up-relay"}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "up-entry"}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
		Logger: logger,
		Clock:  func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1RelayHash := relayAgent.configHash

	// Modify target exit node so relay (wave 0) and entry (wave 1) render new configs.
	updatedExit, err := st.GetNodeByID(ctx, exit.ID)
	require.NoError(t, err)
	updatedExit.CoverTLSPort = 9558
	require.NoError(t, st.UpdateNode(ctx, updatedExit))

	var relayApplyCalls int
	relayAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		relayApplyCalls++
		return nil
	}

	entryPushErr := errors.New("entry wave-1 apply rejected")
	entryAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		return entryPushErr
	}

	err = syncer.reconcileUpstreamPeersWaves(ctx, exit.ID)
	require.ErrorIs(t, err, entryPushErr)
	assert.GreaterOrEqual(t, relayApplyCalls, 2, "wave-0 upstream peer must be pushed and then rolled back")
	assert.Equal(t, v1RelayHash, relayAgent.configHash, "wave-0 upstream peer must roll back when wave-1 peer fails")

	gotRelay, gerr := st.GetNodeByID(ctx, relay.ID)
	require.NoError(t, gerr)
	assert.Equal(t, v1RelayHash, gotRelay.LastConfigHash)
	assert.Contains(t, logBuf.String(), "upstream peer wave rolled back after partial failure")
}

func TestReconcileUpstreamPeersWavesReportsRollbackFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "upf-exit", "127.0.0.1:29821", "198.51.100.121", "", "10.250.0.121", false)
	relay := seedChainNode(t, st, box, "upf-relay", "127.0.0.1:29822", "198.51.100.122", "", "10.250.0.122", false)
	entry := seedChainNode(t, st, box, "upf-entry", "127.0.0.1:29823", "198.51.100.123", "", "10.250.0.123", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "upf-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "upf-exit"}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "upf-relay"}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "upf-entry"}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
		Logger: logger,
		Clock:  func() time.Time { return time.Date(2026, 12, 23, 12, 5, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1RelayHash := relayAgent.configHash

	updatedExit, err := st.GetNodeByID(ctx, exit.ID)
	require.NoError(t, err)
	updatedExit.CoverTLSPort = 9559
	require.NoError(t, st.UpdateNode(ctx, updatedExit))

	entryPushErr := errors.New("entry wave-1 push failed")
	relayRollbackErr := errors.New("relay rollback transport down")
	var relayMutatedV2 bool
	entryAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		return entryPushErr
	}
	relayAgent.onApply = func(_ context.Context, req *proto.ApplyCoreConfigRequest) error {
		if req.ExpectedHash == v1RelayHash && relayMutatedV2 {
			return relayRollbackErr
		}
		relayMutatedV2 = true
		return nil
	}

	err = syncer.reconcileUpstreamPeersWaves(ctx, exit.ID)
	require.ErrorIs(t, err, entryPushErr)
	require.ErrorIs(t, err, relayRollbackErr)
	assert.True(t, relayMutatedV2, "wave-0 peer must have applied before rollback failure test triggers")
	assert.Contains(t, logBuf.String(), "upstream peer wave rollback completed with failures")
	assert.Contains(t, logBuf.String(), "rollback_failed_node_ids")
}

func TestSnapshotNodeDeployConfigWarnsOnGetCoreConfigFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	node := seedChainNode(t, st, box, "snap-warn", "127.0.0.1:29831", "198.51.100.131", "", "10.250.0.131", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "snap-warn-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4}},
	}))

	agent := &getCoreConfigOverrideAgent{
		rollbackRecordingCoreAgent: &rollbackRecordingCoreAgent{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true},
			name:                "snap-warn",
		},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{node.ID: agent}},
		Logger:        logger,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Seed baseline LastConfigHash so snapshotNodeDeployConfig queries GetCoreConfig.
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)

	loaded, err := syncer.loadClusterState(ctx, true, 0)
	require.NoError(t, err)
	item, err := syncer.renderClusterNodeConfig(loaded, loaded.storeNodes[0])
	require.NoError(t, err)

	// 1. RPC error emits WARN and returns explicit warning text.
	agent.getErr = errors.New("agent unreachable during snapshot")
	snap, warn := syncer.snapshotNodeDeployConfig(ctx, agent, item)
	assert.Nil(t, snap)
	assert.Contains(t, warn, "pre-push config snapshot failed")
	assert.Contains(t, logBuf.String(), `"level":"WARN"`)
	assert.Contains(t, logBuf.String(), "pre-push GetCoreConfig snapshot failed")

	// 2. Empty response emits WARN and returns explicit warning text.
	logBuf.Reset()
	agent.getErr = nil
	agent.useResp = true
	agent.getResp = &proto.GetCoreConfigResponse{}
	snap, warn = syncer.snapshotNodeDeployConfig(ctx, agent, item)
	assert.Nil(t, snap)
	assert.Contains(t, warn, "empty config or hash")
	assert.Contains(t, logBuf.String(), "pre-push GetCoreConfig returned empty config or hash")

	// 3. ApplyPendingChanges propagates pre-push snapshot warnings on ClusterApplyResult.Warnings.
	updatedNode, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	updatedNode.CoverTLSPort = 9560
	require.NoError(t, st.UpdateNode(ctx, updatedNode))
	logBuf.Reset()
	agent.getErr = errors.New("snapshot offline")
	agent.useResp = false
	res, applyErr := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, applyErr)
	require.NotNil(t, res)
	require.NotEmpty(t, res.Warnings)
	assert.Contains(t, res.Warnings[0], "snapshot offline")
	assert.Contains(t, logBuf.String(), "pre-push GetCoreConfig snapshot failed")

	// 4. reconcileUpstreamPeersWavesWithWarnings propagates pre-push snapshot warnings.
	relay := seedChainNode(t, st, box, "snap-warn-relay", "127.0.0.1:29832", "198.51.100.132", "", "10.250.0.132", false)
	relayAgent := &getCoreConfigOverrideAgent{
		rollbackRecordingCoreAgent: &rollbackRecordingCoreAgent{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true},
			name:                "snap-warn-relay",
		},
	}
	ch := &store.Chain{
		Name: "snap-warn-2hop", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &node.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))
	syncer2, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			node.ID: agent, relay.ID: relayAgent,
		}},
		Logger: logger,
	})
	require.NoError(t, err)
	t.Cleanup(syncer2.Close)
	_, err = syncer2.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	relayAgent.getErr = errors.New("upstream peer snapshot unavailable")
	warnings, upErr := syncer2.reconcileUpstreamPeersWavesWithWarnings(ctx, node.ID)
	require.NoError(t, upErr)
	require.NotEmpty(t, warnings)
	assert.Contains(t, warnings[0], "upstream peer snapshot unavailable")
}

func TestFetchDeployedNodeConfigWarnsOnGetCoreConfigFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	node := seedChainNode(t, st, box, "fetch-warn", "127.0.0.1:29841", "198.51.100.141", "", "10.250.0.141", false)
	agent := &getCoreConfigOverrideAgent{
		rollbackRecordingCoreAgent: &rollbackRecordingCoreAgent{
			fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true},
			name:                "fetch-warn",
		},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{node.ID: agent}},
		Logger:        logger,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	nc := syncer.getNodeConfig()

	// 1. Non-legacy error warns and propagates fetchErr.
	agent.getErr = errors.New("boom rpc timeout")
	raw, hash, fetchErr := nc.fetchDeployedNodeConfig(ctx, *node, core.CoreTypeXray)
	assert.Empty(t, raw)
	assert.Empty(t, hash)
	assert.Contains(t, fetchErr, "boom rpc timeout")
	assert.Contains(t, logBuf.String(), "GetCoreConfig failed while inspecting node config")

	// 2. Nil response when err == nil warns instead of panicking.
	logBuf.Reset()
	agent.getErr = nil
	agent.useResp = true
	agent.getResp = nil
	raw, hash, fetchErr = nc.fetchDeployedNodeConfig(ctx, *node, core.CoreTypeXray)
	assert.Empty(t, raw)
	assert.Empty(t, hash)
	assert.Contains(t, fetchErr, "empty response")
	assert.Contains(t, logBuf.String(), "GetCoreConfig returned nil response")

	// 3. Legacy 404 fallback logs warning and propagates explicit inspection error.
	logBuf.Reset()
	agent.useResp = false
	agent.getErr = &proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "not found"}
	raw, hash, fetchErr = nc.fetchDeployedNodeConfig(ctx, *node, core.CoreTypeXray)
	assert.Empty(t, raw)
	assert.Empty(t, hash)
	assert.Contains(t, fetchErr, "/agent/v1/core/config")
	assert.Contains(t, logBuf.String(), "falling back to /health hash")
}
