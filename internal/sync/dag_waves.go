package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	maxDAGWaveConcurrency = 16
	nodeRollbackTimeout   = 15 * time.Second
)

// lockNode acquires the ref-counted per-node mutex for nodeID and returns an idempotent
// unlock function that automatically evicts the map entry once the last holder/waiter releases.
// Independent nodes never block each other during config pushes, restarts, or core switches.
func (s *ClusterSyncer) lockNode(nodeID int64) func() {
	if s == nil || nodeID <= 0 {
		return func() {}
	}
	unlock := s.nodeLocks.Lock(nodeID)
	var once sync.Once
	return func() {
		once.Do(unlock)
	}
}

func (s *ClusterSyncer) tryLockNode(nodeID int64) (func(), bool) {
	if s == nil || nodeID <= 0 {
		return func() {}, true
	}
	unlock, ok := s.nodeLocks.TryLock(nodeID)
	if !ok {
		return nil, false
	}
	var once sync.Once
	return func() {
		once.Do(unlock)
	}, true
}

// CompileCount returns the number of single-pass cluster topology compilations performed by this syncer.
func (s *ClusterSyncer) CompileCount() int64 {
	if s == nil {
		return 0
	}
	return s.compileCount.Load()
}

func collectEnabledTopoWaves(storeNodes []store.Node, stateNodes []topology.NodeConfig, chains []topology.ChainConfig) [][]store.Node {
	byID := make(map[int64]store.Node, len(storeNodes))
	for _, n := range storeNodes {
		byID[n.ID] = n
	}
	rawWaves := topology.TopologicalNodeWaves(stateNodes, chains)
	waves := make([][]store.Node, 0, len(rawWaves))
	for _, rw := range rawWaves {
		wave := make([]store.Node, 0, len(rw))
		for _, nc := range rw {
			sn, ok := byID[nc.ID]
			if !ok || !sn.Enabled || normalizeNodeCoreType(sn.CoreType) == core.CoreTypeNone {
				continue
			}
			wave = append(wave, sn)
		}
		if len(wave) > 0 {
			waves = append(waves, wave)
		}
	}
	return waves
}

func filterTopoWaves(waves [][]store.Node, keep func(store.Node) bool) [][]store.Node {
	out := make([][]store.Node, 0, len(waves))
	for _, w := range waves {
		filtered := make([]store.Node, 0, len(w))
		for _, n := range w {
			if keep(n) {
				filtered = append(filtered, n)
			}
		}
		if len(filtered) > 0 {
			out = append(out, filtered)
		}
	}
	return out
}

func flattenTopoWaves(waves [][]store.Node) []store.Node {
	total := 0
	for _, w := range waves {
		total += len(w)
	}
	out := make([]store.Node, 0, total)
	for _, w := range waves {
		out = append(out, w...)
	}
	return out
}

func indexRenderedByNodeID(items []renderedNodeConfig) map[int64]renderedNodeConfig {
	byID := make(map[int64]renderedNodeConfig, len(items))
	for _, item := range items {
		byID[item.node.ID] = item
	}
	return byID
}

type waveNodeStatus uint8

const (
	waveNodeOK waveNodeStatus = iota
	waveNodeFailed
	waveNodeSkipped
)

type topoWaveOutcome struct {
	appliedNodes        []int64
	failedNodes         []int64
	skippedNodes        []int64
	rolledBackNodes     []int64
	rollbackFailedNodes []int64
	warnings            []string
	err                 error
}

type nodeDeploySnapshot struct {
	node            store.Node
	coreType        string
	caps            core.CoreCapabilities
	config          string
	configHash      string
	prevCoreVersion string
	prevLastHash    string
	prevStructHash  string
	prevLastError   string
	prevAppliedMem  nodeAppliedConfig
	hasAppliedMem   bool
}

func (s *ClusterSyncer) runDAGWave(
	wave []store.Node,
	renderedByID map[int64]renderedNodeConfig,
	downstreamDeps map[int64][]int64,
	failedNodes map[int64]bool,
	skipErrFn func(item renderedNodeConfig) error,
	execFn func(item renderedNodeConfig) error,
) ([]error, []waveNodeStatus) {
	waveErrs := make([]error, len(wave))
	waveStatus := make([]waveNodeStatus, len(wave))

	var eg errgroup.Group
	eg.SetLimit(maxDAGWaveConcurrency)

	for idx, node := range wave {
		item, ok := renderedByID[node.ID]
		if !ok {
			continue
		}
		if topology.HasFailedDownstreamHop(node.ID, downstreamDeps, failedNodes) {
			waveStatus[idx] = waveNodeSkipped
			if skipErrFn != nil {
				waveErrs[idx] = skipErrFn(item)
			}
			continue
		}
		eg.Go(func() error {
			unlock := s.lockNode(item.node.ID)
			defer unlock()
			if err := execFn(item); err != nil {
				waveErrs[idx] = err
				waveStatus[idx] = waveNodeFailed
			}
			return nil
		})
	}
	_ = eg.Wait()
	return waveErrs, waveStatus
}

// pushTopoWaves pushes rendered node configs wave by wave in reverse topological DAG order.
// Within each wave, independent nodes execute concurrently (capped at maxDAGWaveConcurrency)
// under per-node locks; upstream nodes whose downstream hop failed in an earlier wave are skipped.
func (s *ClusterSyncer) pushTopoWaves(
	ctx context.Context,
	loaded *loadedCluster,
	renderedByID map[int64]renderedNodeConfig,
	waves [][]store.Node,
) error {
	return s.pushTopoWavesDetailed(ctx, loaded, renderedByID, waves, nil).err
}

// pushTopoWavesDetailed pushes rendered node configs wave by wave in reverse topological DAG
// order and returns exact per-node outcomes (applied, failed, skipped, rolled back) along with
// aggregated wave and rollback errors. If wave k fails after earlier waves applied nodes that
// had restorable pre-apply config snapshots, those earlier waves are rolled back in reverse
// wave order (k-1..0) under a bounded detached rollback context.
func (s *ClusterSyncer) pushTopoWavesDetailed(
	ctx context.Context,
	loaded *loadedCluster,
	renderedByID map[int64]renderedNodeConfig,
	waves [][]store.Node,
	pendingByID map[int64]bool,
) topoWaveOutcome {
	downstreamDeps := topology.DownstreamDependencies(loaded.state.Chains)
	blockedNodes := make(map[int64]bool)
	outcome := topoWaveOutcome{
		appliedNodes: []int64{},
		failedNodes:  []int64{},
		skippedNodes: []int64{},
	}
	var allErrs []error
	appliedSnapshots := make([][]nodeDeploySnapshot, len(waves))

	for waveIdx, wave := range waves {
		if err := ctx.Err(); err != nil {
			appendSkippedWaves(&outcome.skippedNodes, waves[waveIdx:], renderedByID, pendingByID)
			allErrs = append(allErrs, &ReconcileError{
				Stage:  ReconcileStageApply,
				Reason: SanitizeReconcileText(err.Error()),
				Err:    err,
			})
			s.rollbackPriorWaves(ctx, appliedSnapshots[:waveIdx], &outcome, &allErrs)
			outcome.appliedNodes = excludeNodeIDs(outcome.appliedNodes, outcome.rolledBackNodes)
			break
		}
		execRes := s.execTopoWave(ctx, loaded, wave, renderedByID, downstreamDeps, blockedNodes)
		if len(execRes.warnings) > 0 {
			outcome.warnings = append(outcome.warnings, execRes.warnings...)
		}
		recordTopoWaveResults(wave, renderedByID, execRes.errs, execRes.statuses, pendingByID, blockedNodes, &outcome, &allErrs)
		mutatedOK, mutatedAfterPushFail := s.collectMutatedWaveSnapshots(wave, execRes.statuses, execRes.preWave, execRes.mutatedFlags)
		if waveHasFailure(execRes.statuses) && (hasAnySnapshots(appliedSnapshots[:waveIdx]) || len(mutatedOK) > 0 || len(mutatedAfterPushFail) > 0) {
			waveMutated := make([]nodeDeploySnapshot, 0, len(mutatedOK)+len(mutatedAfterPushFail))
			waveMutated = append(waveMutated, mutatedOK...)
			waveMutated = append(waveMutated, mutatedAfterPushFail...)
			appliedSnapshots[waveIdx] = waveMutated
			if waveIdx+1 < len(waves) {
				appendSkippedWaves(&outcome.skippedNodes, waves[waveIdx+1:], renderedByID, pendingByID)
			}
			s.rollbackPriorWaves(ctx, appliedSnapshots[:waveIdx+1], &outcome, &allErrs)
			outcome.appliedNodes = excludeNodeIDs(outcome.appliedNodes, outcome.rolledBackNodes)
			break
		}
		appliedSnapshots[waveIdx] = mutatedOK
	}
	outcome.err = errors.Join(allErrs...)
	return outcome
}

type topoWaveExecResult struct {
	errs         []error
	statuses     []waveNodeStatus
	preWave      []*nodeDeploySnapshot
	mutatedFlags []bool
	warnings     []string
}

func (s *ClusterSyncer) execTopoWave(
	ctx context.Context,
	loaded *loadedCluster,
	wave []store.Node,
	renderedByID map[int64]renderedNodeConfig,
	downstreamDeps map[int64][]int64,
	blockedNodes map[int64]bool,
) topoWaveExecResult {
	res := topoWaveExecResult{
		preWave:      make([]*nodeDeploySnapshot, len(wave)),
		mutatedFlags: make([]bool, len(wave)),
	}
	var mu sync.Mutex
	res.errs, res.statuses = s.runDAGWave(wave, renderedByID, downstreamDeps, blockedNodes, nil, func(item renderedNodeConfig) error {
		snap, warn, mutated, err := s.getReconciler().reconcileTopoNodeWithSnapshotLocked(ctx, loaded, item)
		if snap == nil && !mutated && warn == "" {
			return err
		}
		mu.Lock()
		if warn != "" {
			res.warnings = append(res.warnings, warn)
		}
		for i, n := range wave {
			if n.ID == item.node.ID {
				res.preWave[i] = snap
				res.mutatedFlags[i] = mutated
				break
			}
		}
		mu.Unlock()
		return err
	})
	return res
}

func waveHasFailure(statuses []waveNodeStatus) bool {
	for _, st := range statuses {
		if st == waveNodeFailed {
			return true
		}
	}
	return false
}

func hasAnySnapshots(waves [][]nodeDeploySnapshot) bool {
	for _, w := range waves {
		if len(w) > 0 {
			return true
		}
	}
	return false
}

func excludeNodeIDs(ids, excluded []int64) []int64 {
	if len(excluded) == 0 || len(ids) == 0 {
		return ids
	}
	drop := make(map[int64]struct{}, len(excluded))
	for _, id := range excluded {
		drop[id] = struct{}{}
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := drop[id]; !ok {
			out = append(out, id)
		}
	}
	return out
}

func (s *ClusterSyncer) snapshotNodeDeployConfig(ctx context.Context, client AgentClient, item renderedNodeConfig) (*nodeDeploySnapshot, string) {
	if s == nil || client == nil || strings.TrimSpace(item.node.LastConfigHash) == "" {
		return nil, ""
	}
	coreClient, ok := client.(CoreAgentClient)
	if !ok {
		return nil, ""
	}
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, gerr := coreClient.GetCoreConfig(rpcCtx)
	cancel()
	if gerr != nil {
		reason := sanitizeSyncError(gerr)
		warn := fmt.Sprintf("node %q: pre-push config snapshot failed (%s); rollback unavailable", item.node.Name, reason)
		s.effectiveLogger().WarnContext(ctx, "pre-push GetCoreConfig snapshot failed; continuing without rollback snapshot",
			slog.Int64("node_id", item.node.ID),
			slog.String("node_name", SanitizeReconcileTextMax(item.node.Name, maxReconcileNodeNameRunes)),
			slog.String("core_type", item.coreType),
			slog.String("err", reason),
		)
		return nil, warn
	}
	if resp == nil || strings.TrimSpace(resp.Config) == "" || strings.TrimSpace(resp.ConfigHash) == "" {
		warn := fmt.Sprintf("node %q: pre-push config snapshot returned empty config or hash; rollback unavailable", item.node.Name)
		s.effectiveLogger().WarnContext(ctx, "pre-push GetCoreConfig returned empty config or hash; continuing without rollback snapshot",
			slog.Int64("node_id", item.node.ID),
			slog.String("node_name", SanitizeReconcileTextMax(item.node.Name, maxReconcileNodeNameRunes)),
			slog.String("core_type", item.coreType),
		)
		return nil, warn
	}
	prevMem, hasMem := s.getAppliedConfig(item.node.ID)
	snap := nodeDeploySnapshot{
		node:            item.node,
		coreType:        firstNonEmpty(strings.TrimSpace(resp.CoreType), item.coreType),
		caps:            item.caps,
		config:          resp.Config,
		configHash:      strings.TrimSpace(resp.ConfigHash),
		prevCoreVersion: firstNonEmpty(item.node.LastCoreVersion, item.node.LastXrayVersion, strings.TrimSpace(resp.CoreVersion)),
		prevLastHash:    strings.TrimSpace(item.node.LastConfigHash),
		prevStructHash:  strings.TrimSpace(item.node.LastStructuralHash),
		prevLastError:   item.node.LastError,
		prevAppliedMem:  prevMem,
		hasAppliedMem:   hasMem,
	}
	return &snap, ""
}

func (s *ClusterSyncer) collectMutatedWaveSnapshots(
	wave []store.Node,
	statuses []waveNodeStatus,
	preWave []*nodeDeploySnapshot,
	mutatedFlags []bool,
) (mutatedOK, mutatedAfterPushFail []nodeDeploySnapshot) {
	if len(preWave) == 0 {
		return nil, nil
	}
	for idx, node := range wave {
		if preWave[idx] == nil {
			continue
		}
		snap := *preWave[idx]
		cur, hasCur := s.getAppliedConfig(node.ID)
		hashChanged := hasCur && cur.fullHash != "" && !strings.EqualFold(cur.fullHash, snap.configHash)
		explicitMutated := idx < len(mutatedFlags) && mutatedFlags[idx]
		switch statuses[idx] {
		case waveNodeOK:
			if hashChanged || (explicitMutated && !hasCur) {
				mutatedOK = append(mutatedOK, snap)
			}
		case waveNodeFailed:
			if explicitMutated || hashChanged {
				mutatedAfterPushFail = append(mutatedAfterPushFail, snap)
			}
		}
	}
	return mutatedOK, mutatedAfterPushFail
}

func (s *ClusterSyncer) rollbackPriorWaves(
	parentCtx context.Context,
	appliedWaves [][]nodeDeploySnapshot,
	outcome *topoWaveOutcome,
	allErrs *[]error,
) {
	if !hasAnySnapshots(appliedWaves) {
		return
	}
	baseCtx := parentCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	detachedBase := context.WithoutCancel(baseCtx)

	for waveIdx := len(appliedWaves) - 1; waveIdx >= 0; waveIdx-- {
		wave := appliedWaves[waveIdx]
		if len(wave) == 0 {
			continue
		}
		waveErrs := make([]error, len(wave))
		var eg errgroup.Group
		eg.SetLimit(maxDAGWaveConcurrency)

		for idx, snap := range wave {
			eg.Go(func() error {
				nodeCtx, cancel := context.WithTimeout(detachedBase, nodeRollbackTimeout)
				defer cancel()
				waveErrs[idx] = s.rollbackNodeSnapshot(nodeCtx, snap)
				return nil
			})
		}
		_ = eg.Wait()

		for idx, snap := range wave {
			if waveErrs[idx] != nil {
				outcome.rollbackFailedNodes = append(outcome.rollbackFailedNodes, snap.node.ID)
				*allErrs = append(*allErrs, waveErrs[idx])
				continue
			}
			outcome.rolledBackNodes = append(outcome.rolledBackNodes, snap.node.ID)
		}
	}
	s.InvalidatePendingCache()
}

func (s *ClusterSyncer) rollbackNodeSnapshot(ctx context.Context, snap nodeDeploySnapshot) error {
	unlock := s.lockNode(snap.node.ID)
	defer unlock()

	client, err := s.clientFactory.ClientForNode(snap.node)
	if err != nil {
		return newNodeRollbackError(snap.node, ConciseTransportReason(err), err)
	}
	coreClient, ok := client.(CoreAgentClient)
	if !ok {
		nerr := fmt.Errorf("sync: rollback node %q requires CoreAgentClient", snap.node.Name)
		return newNodeRollbackError(snap.node, "agent does not support core config rollback", nerr)
	}
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, aerr := coreClient.ApplyCoreConfig(rpcCtx, &proto.ApplyCoreConfigRequest{
		CoreType:       snap.coreType,
		Config:         snap.config,
		ExpectedHash:   snap.configHash,
		GracefulReload: snap.caps.SupportsGracefulReload,
	})
	cancel()
	if aerr != nil {
		wrapped := fmt.Errorf("sync: rollback node %q: %w", snap.node.Name, aerr)
		return newNodeRollbackError(snap.node, ConciseTransportReason(aerr), wrapped)
	}
	if resp == nil || !resp.Applied || !strings.EqualFold(strings.TrimSpace(resp.ConfigHash), snap.configHash) {
		reason := "agent rejected config rollback"
		if resp != nil && strings.TrimSpace(resp.Error) != "" {
			reason = SanitizeReconcileText(resp.Error)
		}
		wrapped := fmt.Errorf("sync: rollback node %q failed: %s", snap.node.Name, reason)
		return newNodeRollbackError(snap.node, reason, wrapped)
	}

	if snap.hasAppliedMem {
		s.recordAppliedConfig(snap.node.ID, snap.prevAppliedMem)
	} else {
		s.clearAppliedConfig(snap.node.ID)
	}
	if uerr := s.store.UpdateNodeAppliedStatus(
		ctx,
		snap.node.ID,
		s.now().UTC(),
		snap.prevCoreVersion,
		snap.prevLastHash,
		snap.prevStructHash,
		snap.prevLastError,
	); uerr != nil {
		wrapped := fmt.Errorf("sync: restore node %q status after rollback: %w", snap.node.Name, uerr)
		return newNodeRollbackError(snap.node, "failed to restore node status after rollback", wrapped)
	}
	if snap.prevLastError != "" && !isHealthTransportErrorText(snap.prevLastError) {
		s.nodeState.recordSyncError(snap.node.ID, snap.prevLastError)
	} else {
		s.nodeState.clearTrackedError(snap.node.ID)
	}
	return nil
}

func newNodeRollbackError(node store.Node, reason string, err error) *ReconcileError {
	return &ReconcileError{
		NodeID:   node.ID,
		NodeName: node.Name,
		Stage:    ReconcileStageRollback,
		Reason:   reason,
		Err:      err,
	}
}

func isWaveTargetNode(nodeID int64, pendingByID map[int64]bool) bool {
	return pendingByID == nil || pendingByID[nodeID]
}

func appendSkippedWaves(skipped *[]int64, remaining [][]store.Node, renderedByID map[int64]renderedNodeConfig, pendingByID map[int64]bool) {
	for _, remWave := range remaining {
		for _, node := range remWave {
			if _, ok := renderedByID[node.ID]; ok && isWaveTargetNode(node.ID, pendingByID) {
				*skipped = append(*skipped, node.ID)
			}
		}
	}
}

func recordTopoWaveResults(
	wave []store.Node,
	renderedByID map[int64]renderedNodeConfig,
	waveErrs []error,
	waveStatus []waveNodeStatus,
	pendingByID map[int64]bool,
	blockedNodes map[int64]bool,
	outcome *topoWaveOutcome,
	allErrs *[]error,
) {
	for idx, node := range wave {
		if _, ok := renderedByID[node.ID]; !ok {
			continue
		}
		isTarget := isWaveTargetNode(node.ID, pendingByID)
		switch waveStatus[idx] {
		case waveNodeSkipped:
			blockedNodes[node.ID] = true
			if isTarget {
				outcome.skippedNodes = append(outcome.skippedNodes, node.ID)
			}
		case waveNodeFailed:
			blockedNodes[node.ID] = true
			if isTarget {
				outcome.failedNodes = append(outcome.failedNodes, node.ID)
			}
			if waveErrs[idx] != nil {
				*allErrs = append(*allErrs, waveErrs[idx])
			}
		case waveNodeOK:
			if isTarget {
				outcome.appliedNodes = append(outcome.appliedNodes, node.ID)
			}
		}
	}
}

// reconcileGraphDriftWaves runs drift detection and recovery across enabled nodes in reverse
// topological DAG waves with bounded intra-wave concurrency and downstream failure isolation.
func (s *ClusterSyncer) reconcileGraphDriftWaves(ctx context.Context, loaded *loadedCluster) error {
	waves := collectEnabledTopoWaves(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	if len(waves) == 0 {
		return nil
	}
	rendered, err := s.renderGraphNodes(loaded, flattenTopoWaves(waves))
	if err != nil {
		return err
	}
	renderedByID := indexRenderedByNodeID(rendered)
	downstreamDeps := topology.DownstreamDependencies(loaded.state.Chains)
	failedNodes := make(map[int64]bool)
	var allErrs []error

	skipErr := func(item renderedNodeConfig) error {
		return fmt.Errorf("sync: skipping drift reconcile for node %q because downstream hop failed", item.node.Name)
	}
	for _, wave := range waves {
		waveErrs, waveStatus := s.runDAGWave(wave, renderedByID, downstreamDeps, failedNodes, skipErr, func(item renderedNodeConfig) error {
			return s.reconcileNodeDriftLocked(ctx, loaded, item)
		})
		for idx, node := range wave {
			if waveErrs[idx] != nil && errors.Is(waveErrs[idx], ErrProtectedInbound) {
				return waveErrs[idx]
			}
			if waveStatus[idx] != waveNodeOK {
				failedNodes[node.ID] = true
			}
			if waveErrs[idx] != nil {
				allErrs = append(allErrs, waveErrs[idx])
			}
		}
	}
	return errors.Join(allErrs...)
}

func (s *ClusterSyncer) syncUsersLiveParallel(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	enabled []store.Node,
	revokedEmails []string,
) error {
	if len(enabled) == 0 {
		return nil
	}
	nodeErrs := make([]error, len(enabled))
	var eg errgroup.Group
	eg.SetLimit(maxDAGWaveConcurrency)

	for idx, node := range enabled {
		eg.Go(func() error {
			unlock := s.lockNode(node.ID)
			defer unlock()
			if err := s.syncSingleNodeUsersOrDriftLocked(ctx, snap, loaded, node, revokedEmails); err != nil {
				nodeErrs[idx] = err
			}
			return nil
		})
	}
	_ = eg.Wait()

	var joined []error
	for _, err := range nodeErrs {
		if err == nil {
			continue
		}
		if errors.Is(err, ErrProtectedInbound) {
			return err
		}
		joined = append(joined, err)
	}
	return errors.Join(joined...)
}

func (s *ClusterSyncer) reconcileUpstreamPeersWaves(ctx context.Context, targetNodeID int64) error {
	_, err := s.reconcileUpstreamPeersWavesWithWarnings(ctx, targetNodeID)
	return err
}

func (s *ClusterSyncer) reconcileUpstreamPeersWavesWithWarnings(ctx context.Context, targetNodeID int64) ([]string, error) {
	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return nil, fmt.Errorf("reload cluster state for upstream peer sync: %w", err)
	}
	upstreamIDs := collectUpstreamPeerNodeIDs(targetNodeID, loaded.storeNodes, loaded.state.Chains)
	if len(upstreamIDs) == 0 {
		return nil, nil
	}
	waves := filterTopoWaves(
		collectEnabledTopoWaves(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains),
		func(n store.Node) bool {
			_, affected := upstreamIDs[n.ID]
			return affected
		},
	)
	if len(waves) == 0 {
		return nil, nil
	}
	var allErrs []error
	var warnings []string
	appliedSnapshots := make([][]nodeDeploySnapshot, len(waves))
	for waveIdx, wave := range waves {
		if cerr := ctx.Err(); cerr != nil {
			allErrs = append(allErrs, fmt.Errorf("upstream peer sync canceled: %w", cerr))
			s.rollbackUpstreamPeers(ctx, targetNodeID, appliedSnapshots[:waveIdx], &allErrs)
			break
		}
		waveRes := s.pushUpstreamPeerWave(ctx, loaded, wave)
		warnings = append(warnings, waveRes.warnings...)
		appliedSnapshots[waveIdx] = waveRes.mutated
		if len(waveRes.errs) > 0 {
			allErrs = append(allErrs, waveRes.errs...)
			s.rollbackUpstreamPeers(ctx, targetNodeID, appliedSnapshots[:waveIdx+1], &allErrs)
			break
		}
	}
	return warnings, errors.Join(allErrs...)
}

type upstreamPeerWaveResult struct {
	errs     []error
	warnings []string
	mutated  []nodeDeploySnapshot
}

type upstreamPeerAttempt struct {
	snap *nodeDeploySnapshot
	warn string
	err  error
}

func (s *ClusterSyncer) pushUpstreamPeerWave(
	ctx context.Context,
	loaded *loadedCluster,
	wave []store.Node,
) upstreamPeerWaveResult {
	attempts := make([]upstreamPeerAttempt, len(wave))
	var eg errgroup.Group
	eg.SetLimit(maxDAGWaveConcurrency)

	for idx, peer := range wave {
		eg.Go(func() error {
			attempts[idx] = s.pushSingleUpstreamPeer(ctx, loaded, peer)
			return nil
		})
	}
	_ = eg.Wait()

	var res upstreamPeerWaveResult
	for _, a := range attempts {
		if a.warn != "" {
			res.warnings = append(res.warnings, a.warn)
		}
		if a.err != nil {
			res.errs = append(res.errs, a.err)
		}
		if a.snap != nil {
			res.mutated = append(res.mutated, *a.snap)
		}
	}
	return res
}

func (s *ClusterSyncer) pushSingleUpstreamPeer(
	ctx context.Context,
	loaded *loadedCluster,
	peer store.Node,
) upstreamPeerAttempt {
	unlock := s.lockNode(peer.ID)
	defer unlock()

	peerItem, rerr := s.renderClusterNodeConfig(loaded, peer)
	if rerr != nil {
		return upstreamPeerAttempt{err: fmt.Errorf("render upstream peer %q: %w", peer.Name, rerr)}
	}
	client, cerr := s.clientFactory.ClientForNode(peerItem.node)
	if cerr != nil {
		_ = s.recordNodeTransportError(ctx, peerItem.node, cerr)
		return upstreamPeerAttempt{err: fmt.Errorf("connect upstream peer %q: %w", peer.Name, newNodeApplyError(peerItem.node, ConciseTransportReason(cerr), cerr))}
	}
	if client == nil {
		nerr := fmt.Errorf("sync: client factory returned nil client for node %q", peerItem.node.Name)
		_ = s.recordNodeTransportError(ctx, peerItem.node, nerr)
		return upstreamPeerAttempt{err: fmt.Errorf("connect upstream peer %q: %w", peer.Name, newNodeApplyError(peerItem.node, SanitizeReconcileText(nerr.Error()), nerr))}
	}
	snap, warn := s.snapshotNodeDeployConfig(ctx, client, peerItem)
	_, _, mutated, perr := s.getReconciler().pushItemWithClient(ctx, client, peerItem, false)
	if !mutated {
		snap = nil
	}
	if perr != nil {
		return upstreamPeerAttempt{snap: snap, warn: warn, err: fmt.Errorf("push upstream peer %q: %w", peer.Name, perr)}
	}
	return upstreamPeerAttempt{snap: snap, warn: warn}
}

func (s *ClusterSyncer) rollbackUpstreamPeers(
	ctx context.Context,
	targetNodeID int64,
	appliedWaves [][]nodeDeploySnapshot,
	allErrs *[]error,
) {
	if !hasAnySnapshots(appliedWaves) {
		return
	}
	var rbOutcome topoWaveOutcome
	s.rollbackPriorWaves(ctx, appliedWaves, &rbOutcome, allErrs)
	logCtx := context.WithoutCancel(ctx)
	logger := s.effectiveLogger()
	if len(rbOutcome.rollbackFailedNodes) > 0 {
		logger.ErrorContext(logCtx, "upstream peer wave rollback completed with failures",
			slog.Int64("target_node_id", targetNodeID),
			slog.Any("rolled_back_node_ids", rbOutcome.rolledBackNodes),
			slog.Any("rollback_failed_node_ids", rbOutcome.rollbackFailedNodes),
		)
		return
	}
	if len(rbOutcome.rolledBackNodes) > 0 {
		logger.WarnContext(logCtx, "upstream peer wave rolled back after partial failure",
			slog.Int64("target_node_id", targetNodeID),
			slog.Any("rolled_back_node_ids", rbOutcome.rolledBackNodes),
		)
	}
}

// expectedClientInboundTags extracts client-facing inbound tags from a rendered wire config
// using the core driver's ExpectedInboundTagsProvider interface.
func (s *ClusterSyncer) expectedClientInboundTags(coreType string, wireRaw []byte) ([]string, error) {
	return core.ExpectedInboundTags(s.effectiveRegistry(), coreType, wireRaw)
}
