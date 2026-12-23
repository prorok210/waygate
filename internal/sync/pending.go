package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	// RestartModeRestart indicates a core restart that drops active connections.
	RestartModeRestart = "restart"
	// RestartModeReloadDisruptive indicates a reload/restart that recreates listeners and drops sessions.
	RestartModeReloadDisruptive = "reload_disruptive"
	// RestartModeReloadGraceful indicates a graceful reload without dropping active connections.
	RestartModeReloadGraceful = "reload_graceful"

	// PendingReasonNotApplied indicates the node has never had a config applied since bootstrap/core switch.
	PendingReasonNotApplied = "not_applied"
	// PendingReasonConfigChanged indicates desired structural configuration differs from the last applied one.
	PendingReasonConfigChanged = "config_changed"
	// PendingReasonObservedDrift indicates the node's on-disk config hash differs from the confirmed target config.
	PendingReasonObservedDrift = "observed_drift"
)

// PendingNodeChange describes an enabled node whose desired structural configuration
// differs from the last applied runtime configuration and awaits explicit Apply.
type PendingNodeChange struct {
	NodeID      int64  `json:"node_id"`
	NodeName    string `json:"node_name"`
	CoreType    string `json:"core_type"`
	RestartMode string `json:"restart_mode"`
	Disruptive  bool   `json:"disruptive"`
	Reason      string `json:"reason"`
	LastError   string `json:"last_error,omitempty"`
}

// ClusterPendingChanges summarizes all enabled nodes awaiting explicit cluster apply.
type ClusterPendingChanges struct {
	HasPending      bool                `json:"has_pending"`
	PendingCount    int                 `json:"pending_count"`
	DisruptiveCount int                 `json:"disruptive_count"`
	Nodes           []PendingNodeChange `json:"nodes"`
}

// ClusterApplyResult reports the outcome of explicitly applying pending cluster changes.
type ClusterApplyResult struct {
	AppliedNodes        []int64                `json:"applied_nodes"`
	AppliedCount        int                    `json:"applied_count"`
	FailedNodes         []int64                `json:"failed_nodes"`
	SkippedNodes        []int64                `json:"skipped_nodes"`
	RolledBackNodes     []int64                `json:"rolled_back_nodes,omitempty"`
	RollbackFailedNodes []int64                `json:"rollback_failed_nodes,omitempty"`
	Warnings            []string               `json:"-"`
	Pending             *ClusterPendingChanges `json:"pending"`
}

// ValidateCluster loads a consistent cluster snapshot and validates all enabled node configs,
// ports, multi-hop chains, and SSRF/DNS constraints fail-closed without pushing to agents
// or acquiring syncMu.
func (s *ClusterSyncer) ValidateCluster(ctx context.Context) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	return s.ValidateClusterSnapshot(ctx, snap)
}

// ValidateClusterSnapshot runs pure in-memory dry-run compilation and full node rendering
// validation against a pre-loaded (optionally candidate-mutated) ClusterSnapshot without
// writing to PostgreSQL, pushing to agents, or holding syncMu.
func (s *ClusterSyncer) ValidateClusterSnapshot(ctx context.Context, snap *store.ClusterSnapshot) error {
	return s.validateClusterSnapshot(ctx, snap, dnsValidationBlocking, true)
}

// ValidateClusterSnapshotInTx runs fast structural-only compilation and validation against
// a candidate ClusterSnapshot inside a database transaction without rendering full wire
// configs or blocking on external DNS lookups. It decrypts secrets, validates cluster
// graph/core/L4 constraints via CompileClusterWithOptions, and requires fresh cached DNS
// results for every non-IP external hostname (failing closed with ErrDNSCacheMiss on miss).
func (s *ClusterSyncer) ValidateClusterSnapshotInTx(ctx context.Context, snap *store.ClusterSnapshot) error {
	return s.validateClusterSnapshot(ctx, snap, dnsValidationRequireCached, false)
}

// PrevalidateClusterSnapshotDNS resolves and SSRF-validates external REALITY destinations
// and enabled-chain external gateway hostnames outside any database transaction or advisory
// lock, warming the syncer DNS cache for a subsequent ValidateClusterSnapshotInTx call.
func (s *ClusterSyncer) PrevalidateClusterSnapshotDNS(ctx context.Context, snap *store.ClusterSnapshot) error {
	if s == nil || s.box == nil {
		return fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if snap == nil {
		return fmt.Errorf("%w: cluster snapshot is required", ErrInvalidConfig)
	}
	if s.resolveIPs == nil {
		return nil
	}
	nodeConfigs, _, err := s.buildClusterNodeConfigsWithOpts(snap.Nodes, true, 0, false)
	if err != nil {
		return err
	}
	clusterIPs := topology.CollectClusterIPs(nodeConfigs)
	if err := s.validateExternalRealityDests(ctx, nodeConfigs, clusterIPs, 0, dnsValidationBlocking); err != nil {
		return err
	}
	if len(snap.Chains) > 0 {
		if _, err := s.buildClusterChainConfigs(ctx, snap.Chains, snap.Gateways, clusterIPs, true, dnsValidationBlocking); err != nil {
			return err
		}
	}
	return nil
}

func (s *ClusterSyncer) validateClusterSnapshot(ctx context.Context, snap *store.ClusterSnapshot, dnsMode dnsValidationMode, renderNodes bool) error {
	if s == nil || s.box == nil {
		return fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	loaded, err := s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{
		decryptSecrets: true,
		dnsMode:        dnsMode,
	})
	if err != nil {
		return err
	}
	if !renderNodes {
		return nil
	}
	topoNodes := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	if len(topoNodes) == 0 {
		return nil
	}
	_, err = s.renderGraphNodes(loaded, topoNodes)
	return err
}

// PendingChanges computes the list of enabled nodes whose desired structural config
// requires explicit Apply/Restart, ordered in reverse topological order (exit -> relay -> entry).
// Results are cached by (topology_revision, snapshot/runtime fingerprint) with singleflight
// coalescing and returned as deep clones. Read-only: never acquires syncMu and never blocks
// HTTP reads on external DNS lookups.
func (s *ClusterSyncer) PendingChanges(ctx context.Context) (*ClusterPendingChanges, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return s.getPendingChangesCached(ctx)
}

// ApplyPendingChanges explicitly reconciles all pending structural changes across enabled
// nodes in reverse topological order (exit -> relay -> entry), returning applied node IDs
// and the remaining pending state. On failure, changes remain pending for retry.
func (s *ClusterSyncer) ApplyPendingChanges(ctx context.Context) (*ClusterApplyResult, error) {
	return s.applyPendingChanges(ctx, true)
}

// ApplyPendingChangesAfterTLSPreIssue applies pending structural changes without re-running
// EnsureClusterTLSCerts; callers MUST have already pre-issued managed TLS certs outside
// reconcileMu and syncMu so slow ACME issuance never stalls cluster locks.
func (s *ClusterSyncer) ApplyPendingChangesAfterTLSPreIssue(ctx context.Context) (*ClusterApplyResult, error) {
	return s.applyPendingChanges(ctx, false)
}

func (s *ClusterSyncer) applyPendingChanges(ctx context.Context, preIssueTLS bool) (*ClusterApplyResult, error) {
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := s.checkApplyContext(ctx); err != nil {
		return nil, err
	}

	// Pre-issue any missing/expired ACME certificates BEFORE acquiring syncMu so slow
	// external ACME/DNS-01 validation never blocks cluster sync or UI reads.
	if preIssueTLS {
		if err := s.EnsureClusterTLSCerts(ctx); err != nil {
			return nil, s.failReconcile(ctx, err)
		}
	}

	if err := s.checkApplyContext(ctx); err != nil {
		return nil, err
	}

	loaded, err := s.loadClusterStateWithOpts(ctx, true, 0, true)
	if err != nil {
		return nil, s.failReconcile(ctx, err)
	}

	report, pushErr := s.applyPendingTopoNodesLocked(ctx, loaded)
	if report == nil {
		report = &ClusterApplyResult{
			AppliedNodes: []int64{},
			FailedNodes:  []int64{},
			SkippedNodes: []int64{},
		}
	}

	s.InvalidatePendingCache()
	pending, perr := s.computePendingChanges(ctx, true)
	if perr == nil {
		report.Pending = pending
	}
	if pushErr != nil {
		return report, s.failApplyReconcile(ctx, pushErr)
	}
	if perr != nil {
		return report, s.failReconcile(ctx, perr)
	}
	return report, nil
}

func (s *ClusterSyncer) checkApplyContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		recErr := &ReconcileError{
			Stage:  ReconcileStageApply,
			Reason: SanitizeReconcileText(err.Error()),
			Err:    err,
		}
		s.logReconcileError(ctx, recErr)
		return recErr
	}
	return nil
}

func (s *ClusterSyncer) failReconcile(ctx context.Context, err error) error {
	recErr := ensureReconcileError(err)
	s.logReconcileError(ctx, recErr)
	return recErr
}

func (s *ClusterSyncer) failApplyReconcile(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	seen := make(map[*ReconcileError]struct{})
	logged := s.logAllReconcileErrors(ctx, err, seen)
	if logged > 0 {
		return err
	}
	return s.failReconcile(ctx, err)
}

func (s *ClusterSyncer) logAllReconcileErrors(ctx context.Context, err error, seen map[*ReconcileError]struct{}) int {
	if err == nil {
		return 0
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		total := 0
		for _, sub := range joined.Unwrap() {
			total += s.logAllReconcileErrors(ctx, sub, seen)
		}
		return total
	}
	var recErr *ReconcileError
	if errors.As(err, &recErr) && recErr != nil {
		if _, dup := seen[recErr]; dup {
			return 0
		}
		seen[recErr] = struct{}{}
		s.logReconcileError(ctx, recErr)
		return 1
	}
	return 0
}

func (s *ClusterSyncer) applyPendingTopoNodesLocked(ctx context.Context, loaded *loadedCluster) (*ClusterApplyResult, error) {
	waves := filterTopoWaves(
		collectEnabledTopoWaves(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains),
		func(n store.Node) bool { return !isUnconfiguredInitialCoreSwitchNode(s.effectiveRegistry(), n) },
	)
	result := &ClusterApplyResult{
		AppliedNodes: []int64{},
		FailedNodes:  []int64{},
		SkippedNodes: []int64{},
	}
	if len(waves) == 0 {
		return result, nil
	}
	rendered, rerr := s.renderGraphNodes(loaded, flattenTopoWaves(waves))
	if rerr != nil {
		return result, rerr
	}
	pendingByID := make(map[int64]bool, len(rendered))
	for _, item := range rendered {
		if s.isRenderedNodePending(item) {
			pendingByID[item.node.ID] = true
		}
	}
	outcome := s.pushTopoWavesDetailed(ctx, loaded, indexRenderedByNodeID(rendered), waves, pendingByID)
	result.AppliedNodes = outcome.appliedNodes
	result.AppliedCount = len(outcome.appliedNodes)
	result.FailedNodes = outcome.failedNodes
	result.SkippedNodes = outcome.skippedNodes
	result.RolledBackNodes = outcome.rolledBackNodes
	result.RollbackFailedNodes = outcome.rollbackFailedNodes
	result.Warnings = outcome.warnings
	return result, outcome.err
}

func (s *ClusterSyncer) computePendingChanges(ctx context.Context, nonBlockingDNS bool) (*ClusterPendingChanges, error) {
	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	return s.computePendingChangesFromSnapshot(ctx, snap, nonBlockingDNS)
}

func (s *ClusterSyncer) computePendingChangesFromSnapshot(ctx context.Context, snap *store.ClusterSnapshot, nonBlockingDNS bool) (*ClusterPendingChanges, error) {
	dnsMode := dnsValidationBlocking
	if nonBlockingDNS {
		dnsMode = dnsValidationNonBlockingBestEffort
	}
	loaded, err := s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{
		decryptSecrets:    true,
		allowUnconfigured: true,
		dnsMode:           dnsMode,
	})
	if err != nil {
		return nil, err
	}
	topoNodes := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	out := &ClusterPendingChanges{
		Nodes: []PendingNodeChange{},
	}
	if len(topoNodes) == 0 {
		return out, nil
	}
	for _, n := range topoNodes {
		if isUnconfiguredInitialCoreSwitchNode(s.effectiveRegistry(), n) {
			continue
		}
		item, rErr := s.renderClusterNodeConfig(loaded, n)
		if rErr != nil {
			// A freshly switched node (e.g. none -> xray before initial keys/config are saved)
			// has not been applied yet; skip it here instead of failing cluster pending inspection.
			if strings.TrimSpace(n.LastConfigHash) == "" && strings.TrimSpace(n.LastStructuralHash) == "" {
				continue
			}
			return nil, &ReconcileError{
				NodeID:   n.ID,
				NodeName: n.Name,
				Stage:    ReconcileStageValidate,
				Reason:   SanitizeReconcileText(rErr.Error()),
				Err:      rErr,
			}
		}
		state := s.evaluateRenderedNodePending(item, item.node.ObservedConfigHash)
		if !state.isPending() {
			continue
		}
		entry := buildPendingNodeChange(item, state)
		out.Nodes = append(out.Nodes, entry)
		if entry.Disruptive {
			out.DisruptiveCount++
		}
	}
	out.PendingCount = len(out.Nodes)
	out.HasPending = out.PendingCount > 0
	return out, nil
}

func isUnconfiguredInitialCoreSwitchNode(reg *core.Registry, n store.Node) bool {
	if strings.TrimSpace(n.LastConfigHash) != "" || strings.TrimSpace(n.LastStructuralHash) != "" {
		return false
	}
	if n.RealityPrivateKeyEnc != "" {
		return false
	}
	coreType := normalizeNodeCoreType(n.CoreType)
	configMode := normalizeNodeConfigMode(n.ConfigMode)
	return (coreType == core.CoreTypeXray || coreType == core.CoreTypeSingbox) &&
		configMode != core.ConfigModeRaw &&
		nodeRequiresRealityPrivateKeyForCore(reg, coreType, n.CoreConfigJSON)
}

type nodePendingState struct {
	hasUnappliedSpecEdits bool
	observedDiskDrifted   bool
}

func (p nodePendingState) isPending() bool {
	return p.hasUnappliedSpecEdits || p.observedDiskDrifted
}

func observedDiskHashDrifted(item renderedNodeConfig, baselineHash, observedHash string) bool {
	obs := strings.TrimSpace(observedHash)
	if obs == "" {
		return false
	}
	if hashMatchesItem(obs, item) {
		return false
	}
	if baselineHash != "" && strings.EqualFold(obs, strings.TrimSpace(baselineHash)) {
		return false
	}
	return true
}

func (s *ClusterSyncer) evaluateRenderedNodePending(item renderedNodeConfig, observedHash string) nodePendingState {
	if prev, hasApplied := s.getAppliedConfig(item.node.ID); hasApplied && prev.agentAddr == nodeEndpointKey(item.node) {
		return evaluateNodePendingAgainstBaseline(item, prev.fullHash, prev.structuralHash, observedHash, true)
	}
	return evaluateNodePendingAgainstBaseline(
		item,
		strings.TrimSpace(item.node.LastConfigHash),
		strings.TrimSpace(item.node.LastStructuralHash),
		observedHash,
		false,
	)
}

func evaluateNodePendingAgainstBaseline(
	item renderedNodeConfig,
	fullHash, structuralHash, observedHash string,
	fromMemory bool,
) nodePendingState {
	return nodePendingState{
		hasUnappliedSpecEdits: hasUnappliedSpecEditsAgainstBaseline(item, fullHash, structuralHash, fromMemory),
		observedDiskDrifted:   observedDiskHashDrifted(item, fullHash, observedHash),
	}
}

func hasUnappliedSpecEditsAgainstBaseline(
	item renderedNodeConfig,
	fullHash, structuralHash string,
	fromMemory bool,
) bool {
	if fullHash != "" && hashMatchesItem(fullHash, item) {
		return false
	}
	if !item.caps.SupportsLiveUserSync || item.structuralHash == "" {
		return true
	}
	if !fromMemory && (fullHash == "" || structuralHash == "") {
		return true
	}
	return !strings.EqualFold(structuralHash, item.structuralHash)
}

func (s *ClusterSyncer) isRenderedNodePending(item renderedNodeConfig) bool {
	return s.evaluateRenderedNodePending(item, item.node.ObservedConfigHash).isPending()
}

func buildPendingNodeChange(item renderedNodeConfig, state nodePendingState) PendingNodeChange {
	restartMode, disruptive := classifyCoreRestartImpact(item.coreType, item.caps)
	reason := PendingReasonConfigChanged
	switch {
	case strings.TrimSpace(item.node.LastConfigHash) == "":
		reason = PendingReasonNotApplied
	case !state.hasUnappliedSpecEdits && state.observedDiskDrifted:
		reason = PendingReasonObservedDrift
	}
	return PendingNodeChange{
		NodeID:      item.node.ID,
		NodeName:    item.node.Name,
		CoreType:    item.coreType,
		RestartMode: restartMode,
		Disruptive:  disruptive,
		Reason:      reason,
		LastError:   sanitizeSyncText(item.node.LastError),
	}
}

func classifyCoreRestartImpact(coreType string, caps core.CoreCapabilities) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(coreType)) {
	case core.CoreTypeSingbox:
		return RestartModeReloadDisruptive, true
	case core.CoreTypeHAProxy:
		return RestartModeReloadGraceful, false
	default:
		if caps.SupportsGracefulReload {
			return RestartModeReloadGraceful, false
		}
		return RestartModeRestart, true
	}
}
