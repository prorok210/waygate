package sync

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

type rollbackRecordingCoreAgent struct {
	*fakeCoreAgentClient
	name string

	rbMu            sync.Mutex
	onApply         func(ctx context.Context, req *proto.ApplyCoreConfigRequest) error
	applyLog        *[]string
	logMu           *sync.Mutex
	seenErrs        []error
	seenHasDeadline []bool
}

func (a *rollbackRecordingCoreAgent) ApplyCoreConfig(ctx context.Context, req *proto.ApplyCoreConfigRequest) (*proto.ApplyCoreConfigResponse, error) {
	_, hasDeadline := ctx.Deadline()
	a.rbMu.Lock()
	hook := a.onApply
	a.seenErrs = append(a.seenErrs, ctx.Err())
	a.seenHasDeadline = append(a.seenHasDeadline, hasDeadline)
	a.rbMu.Unlock()

	if a.logMu != nil && a.applyLog != nil {
		a.logMu.Lock()
		*a.applyLog = append(*a.applyLog, a.name+":"+req.ExpectedHash[:8])
		a.logMu.Unlock()
	}
	if hook != nil {
		if err := hook(ctx, req); err != nil {
			return nil, err
		}
	}
	if a.return404OnCoreConfig {
		return nil, &proto.APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "not found"}
	}
	return a.fakeCoreAgentClient.ApplyCoreConfig(ctx, req)
}

func TestDAGWaveRollbackMultiWaveSuccess(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "ok3-exit", "127.0.0.1:29911", "198.51.100.211", "", "10.250.0.211", false)
	relay := seedChainNode(t, st, box, "ok3-relay", "127.0.0.1:29912", "198.51.100.212", "", "10.250.0.212", false)
	entry := seedChainNode(t, st, box, "ok3-entry", "127.0.0.1:29913", "198.51.100.213", "", "10.250.0.213", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "ok3-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "ok3-exit"}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "ok3-relay"}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "ok3-entry"}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	res1, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{exit.ID, relay.ID, entry.ID}, res1.AppliedNodes)

	for _, id := range []int64{exit.ID, relay.ID, entry.ID} {
		n, gerr := st.GetNodeByID(ctx, id)
		require.NoError(t, gerr)
		n.CoverTLSPort = 9551
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	res2, err := syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{exit.ID, relay.ID, entry.ID}, res2.AppliedNodes)
	assert.Empty(t, res2.RolledBackNodes)
	assert.Empty(t, res2.RollbackFailedNodes)
	assert.False(t, res2.Pending.HasPending)
}

func TestDAGWaveRollbackReverseOrderOnWave2Failure(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "rb2-exit", "127.0.0.1:29921", "198.51.100.221", "", "10.250.0.221", false)
	relay := seedChainNode(t, st, box, "rb2-relay", "127.0.0.1:29922", "198.51.100.222", "", "10.250.0.222", false)
	entry := seedChainNode(t, st, box, "rb2-entry", "127.0.0.1:29923", "198.51.100.223", "", "10.250.0.223", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "rb2-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	var logMu sync.Mutex
	var applyLog []string
	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rb2-exit", applyLog: &applyLog, logMu: &logMu}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rb2-relay", applyLog: &applyLog, logMu: &logMu}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rb2-entry", applyLog: &applyLog, logMu: &logMu}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
		Clock: func() time.Time { return time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	// Baseline v1 applied to all 3 waves.
	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1ExitHash := exitAgent.configHash
	v1RelayHash := relayAgent.configHash
	v1EntryHash := entryAgent.configHash

	// Mutate all 3 nodes to trigger v2 across waves 0, 1, 2.
	for _, id := range []int64{exit.ID, relay.ID, entry.ID} {
		n, gerr := st.GetNodeByID(ctx, id)
		require.NoError(t, gerr)
		n.CoverTLSPort = 9552
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	logMu.Lock()
	applyLog = nil
	logMu.Unlock()

	primaryErr := errors.New("wave-2 entry rejected config")
	entryAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		return primaryErr
	}

	res, applyErr := syncer.ApplyPendingChanges(ctx)
	require.Error(t, applyErr)
	require.ErrorIs(t, applyErr, primaryErr, "primary wave 2 error must be preserved")
	require.NotNil(t, res)
	assert.Equal(t, []int64{relay.ID, exit.ID}, res.RolledBackNodes, "waves 1 and 0 must roll back in reverse wave order")
	assert.Empty(t, res.RollbackFailedNodes)

	// Verify strict reverse order of agent ApplyCoreConfig calls:
	// forward: exit(v2), relay(v2), entry(v2 fail) -> rollback: relay(v1), exit(v1)
	logMu.Lock()
	require.Len(t, applyLog, 5)
	assert.Contains(t, applyLog[0], "rb2-exit:")
	assert.Contains(t, applyLog[1], "rb2-relay:")
	assert.Contains(t, applyLog[2], "rb2-entry:")
	assert.Equal(t, "rb2-relay:"+v1RelayHash[:8], applyLog[3])
	assert.Equal(t, "rb2-exit:"+v1ExitHash[:8], applyLog[4])
	logMu.Unlock()

	// Verify both agents and DB hashes were restored to v1.
	assert.Equal(t, v1ExitHash, exitAgent.configHash)
	assert.Equal(t, v1RelayHash, relayAgent.configHash)
	assert.Equal(t, v1EntryHash, entryAgent.configHash)

	gotExit, err := st.GetNodeByID(ctx, exit.ID)
	require.NoError(t, err)
	assert.Equal(t, v1ExitHash, gotExit.LastConfigHash)
	gotRelay, err := st.GetNodeByID(ctx, relay.ID)
	require.NoError(t, err)
	assert.Equal(t, v1RelayHash, gotRelay.LastConfigHash)

	// All 3 nodes remain pending for retry.
	require.NotNil(t, res.Pending)
	assert.Equal(t, 3, res.Pending.PendingCount)
}

func TestDAGWaveRollbackSurfacesRollbackFailureAlongsidePrimaryError(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "rbf-exit", "127.0.0.1:29931", "198.51.100.231", "", "10.250.0.231", false)
	relay := seedChainNode(t, st, box, "rbf-relay", "127.0.0.1:29932", "198.51.100.232", "", "10.250.0.232", false)
	entry := seedChainNode(t, st, box, "rbf-entry", "127.0.0.1:29933", "198.51.100.233", "", "10.250.0.233", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "rbf-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbf-exit"}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbf-relay"}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbf-entry"}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
		Clock: func() time.Time { return time.Date(2026, 12, 23, 2, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1ExitHash := exitAgent.configHash
	v1RelayHash := relayAgent.configHash

	for _, id := range []int64{exit.ID, relay.ID, entry.ID} {
		n, gerr := st.GetNodeByID(ctx, id)
		require.NoError(t, gerr)
		n.CoverTLSPort = 9553
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	primaryErr := errors.New("wave-2 primary failure")
	rbRelayErr := errors.New("relay rollback agent unreachable")
	entryAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		return primaryErr
	}
	relayAgent.onApply = func(_ context.Context, req *proto.ApplyCoreConfigRequest) error {
		if req.ExpectedHash == v1RelayHash {
			return rbRelayErr
		}
		return nil
	}

	res, applyErr := syncer.ApplyPendingChanges(ctx)
	require.Error(t, applyErr)
	require.ErrorIs(t, applyErr, primaryErr, "primary wave failure must not be hidden")
	require.ErrorIs(t, applyErr, rbRelayErr, "rollback failure must be surfaced alongside primary error")

	var foundRollbackStage bool
	if joined, ok := applyErr.(interface{ Unwrap() []error }); ok {
		for _, sub := range joined.Unwrap() {
			var recErr *ReconcileError
			if errors.As(sub, &recErr) && recErr.Stage == ReconcileStageRollback && recErr.NodeID == relay.ID {
				foundRollbackStage = true
			}
		}
	}
	assert.True(t, foundRollbackStage, "rollback failure must emit a ReconcileError with stage=rollback")

	require.NotNil(t, res)
	assert.Equal(t, []int64{exit.ID}, res.RolledBackNodes, "wave 0 must still roll back even after wave 1 rollback failed")
	assert.Equal(t, []int64{relay.ID}, res.RollbackFailedNodes)
	assert.Equal(t, []int64{relay.ID}, res.AppliedNodes, "rolled-back nodes must be removed from AppliedNodes")
	assert.Equal(t, 1, res.AppliedCount)
	assert.Equal(t, v1ExitHash, exitAgent.configHash)
}

func TestDAGWaveRollbackRevertsSiblingNodeInFailingWaveAndClearsAppliedNodes(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "sib-exit", "127.0.0.1:29951", "198.51.100.251", "", "10.250.0.251", false)
	entryA := seedChainNode(t, st, box, "sib-entry-a", "127.0.0.1:29952", "198.51.100.252", "", "10.250.0.252", false)
	entryB := seedChainNode(t, st, box, "sib-entry-b", "127.0.0.1:29953", "198.51.100.253", "", "10.250.0.253", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "sib-chain-a", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryA.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "sib-chain-b", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entryB.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	var logMu sync.Mutex
	var applyLog []string
	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "sib-exit", applyLog: &applyLog, logMu: &logMu}
	entryAAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "sib-entry-a", applyLog: &applyLog, logMu: &logMu}
	entryBAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "sib-entry-b", applyLog: &applyLog, logMu: &logMu}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, entryA.ID: entryAAgent, entryB.ID: entryBAgent,
		}},
		Clock: func() time.Time { return time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1ExitHash := exitAgent.configHash
	v1EntryAHash := entryAAgent.configHash

	for _, id := range []int64{exit.ID, entryA.ID, entryB.ID} {
		n, gerr := st.GetNodeByID(ctx, id)
		require.NoError(t, gerr)
		n.CoverTLSPort = 9555
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	entryADone := make(chan struct{})
	var entryAOnce sync.Once
	entryAAgent.onApply = func(_ context.Context, req *proto.ApplyCoreConfigRequest) error {
		if req.ExpectedHash != v1EntryAHash {
			entryAOnce.Do(func() { close(entryADone) })
		}
		return nil
	}
	primaryErr := errors.New("wave-1 sibling failure")
	entryBAgent.onApply = func(_ context.Context, _ *proto.ApplyCoreConfigRequest) error {
		// Ensure sibling entryA finishes pushing v2 before entryB fails wave 1.
		<-entryADone
		return primaryErr
	}

	res, applyErr := syncer.ApplyPendingChanges(ctx)
	require.ErrorIs(t, applyErr, primaryErr)
	require.NotNil(t, res)
	assert.Equal(t, []int64{entryA.ID, exit.ID}, res.RolledBackNodes, "failing wave sibling must roll back before wave 0")
	assert.Empty(t, res.RollbackFailedNodes)
	assert.Empty(t, res.AppliedNodes, "rolled-back nodes must not remain in AppliedNodes")
	assert.Zero(t, res.AppliedCount)
	assert.Equal(t, v1ExitHash, exitAgent.configHash)
	assert.Equal(t, v1EntryAHash, entryAAgent.configHash)
}

func TestDAGWaveRollbackRunsWithBoundedContextAfterParentCancel(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	exit := seedChainNode(t, st, box, "rbc-exit", "127.0.0.1:29941", "198.51.100.241", "", "10.250.0.241", false)
	relay := seedChainNode(t, st, box, "rbc-relay", "127.0.0.1:29942", "198.51.100.242", "", "10.250.0.242", false)
	entry := seedChainNode(t, st, box, "rbc-entry", "127.0.0.1:29943", "198.51.100.243", "", "10.250.0.243", false)
	require.NoError(t, st.CreateChain(ctx, &store.Chain{
		Name: "rbc-chain", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &relay.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: testUUID(t)},
		},
	}))

	exitAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbc-exit"}
	relayAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbc-relay"}
	entryAgent := &rollbackRecordingCoreAgent{fakeCoreAgentClient: &fakeCoreAgentClient{coreType: core.CoreTypeXray, coreVersion: "25.5.1", running: true}, name: "rbc-entry"}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store: st,
		Box:   box,
		ClientFactory: orderedCoreFactory{clients: map[int64]AgentClient{
			exit.ID: exitAgent, relay.ID: relayAgent, entry.ID: entryAgent,
		}},
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	_, err = syncer.ApplyPendingChanges(ctx)
	require.NoError(t, err)
	v1ExitHash := exitAgent.configHash
	v1RelayHash := relayAgent.configHash

	for _, id := range []int64{exit.ID, relay.ID, entry.ID} {
		n, gerr := st.GetNodeByID(ctx, id)
		require.NoError(t, gerr)
		n.CoverTLSPort = 9554
		require.NoError(t, st.UpdateNode(ctx, n))
	}

	reqCtx, cancelReq := context.WithCancel(ctx)
	relayAgent.onApply = func(_ context.Context, req *proto.ApplyCoreConfigRequest) error {
		if req.ExpectedHash != v1RelayHash {
			// Cancel parent context right after wave 1 applies v2, before wave 2 starts.
			cancelReq()
		}
		return nil
	}

	res, applyErr := syncer.ApplyPendingChanges(reqCtx)
	require.Error(t, applyErr)
	require.ErrorIs(t, applyErr, context.Canceled)
	require.NotNil(t, res)
	assert.Equal(t, []int64{relay.ID, exit.ID}, res.RolledBackNodes)
	assert.Empty(t, res.RollbackFailedNodes)
	assert.Equal(t, v1ExitHash, exitAgent.configHash)
	assert.Equal(t, v1RelayHash, relayAgent.configHash)

	exitAgent.rbMu.Lock()
	hasDeadline := exitAgent.seenHasDeadline[len(exitAgent.seenHasDeadline)-1]
	rbErr := exitAgent.seenErrs[len(exitAgent.seenErrs)-1]
	exitAgent.rbMu.Unlock()
	assert.True(t, hasDeadline, "rollback context must have a bounded deadline")
	assert.NoError(t, rbErr, "rollback context must not be canceled when parent context expired")
}
