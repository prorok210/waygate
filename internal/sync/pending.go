package sync

import (
	"context"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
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
	AppliedNodes []int64                `json:"applied_nodes"`
	AppliedCount int                    `json:"applied_count"`
	Pending      *ClusterPendingChanges `json:"pending"`
}

// ValidateCluster loads cluster state and validates all enabled node configs, ports,
// multi-hop chains, and SSRF/DNS constraints fail-closed without pushing to agents.
func (s *ClusterSyncer) ValidateCluster(ctx context.Context) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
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
func (s *ClusterSyncer) PendingChanges(ctx context.Context) (*ClusterPendingChanges, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	return s.computePendingChangesLocked(ctx)
}

// ApplyPendingChanges explicitly reconciles all pending structural changes across enabled
// nodes in reverse topological order (exit -> relay -> entry), returning applied node IDs
// and the remaining pending state. On failure, changes remain pending for retry.
func (s *ClusterSyncer) ApplyPendingChanges(ctx context.Context) (*ClusterApplyResult, error) {
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := ctx.Err(); err != nil {
		recErr := &ReconcileError{
			Stage:  ReconcileStageApply,
			Reason: SanitizeReconcileText(err.Error()),
			Err:    err,
		}
		s.logReconcileError(ctx, recErr)
		return nil, recErr
	}

	loaded, err := s.loadClusterStateWithOpts(ctx, true, 0, true)
	if err != nil {
		recErr := ensureReconcileError(err)
		s.logReconcileError(ctx, recErr)
		return nil, recErr
	}

	rawTopoNodes := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	topoNodes := make([]store.Node, 0, len(rawTopoNodes))
	for _, n := range rawTopoNodes {
		if isUnconfiguredInitialCoreSwitchNode(n) {
			continue
		}
		topoNodes = append(topoNodes, n)
	}
	appliedIDs := []int64{}
	if len(topoNodes) > 0 {
		rendered, rerr := s.renderGraphNodes(loaded, topoNodes)
		if rerr != nil {
			recErr := ensureReconcileError(rerr)
			s.logReconcileError(ctx, recErr)
			return nil, recErr
		}
		for _, item := range rendered {
			if s.isRenderedNodePending(item) {
				appliedIDs = append(appliedIDs, item.node.ID)
			}
		}
		if perr := s.pushTopoConfigsLocked(ctx, loaded, rendered); perr != nil {
			recErr := ensureReconcileError(perr)
			s.logReconcileError(ctx, recErr)
			return nil, recErr
		}
	}

	pending, perr := s.computePendingChangesLocked(ctx)
	if perr != nil {
		recErr := ensureReconcileError(perr)
		s.logReconcileError(ctx, recErr)
		return nil, recErr
	}
	return &ClusterApplyResult{
		AppliedNodes: appliedIDs,
		AppliedCount: len(appliedIDs),
		Pending:      pending,
	}, nil
}

func (s *ClusterSyncer) computePendingChangesLocked(ctx context.Context) (*ClusterPendingChanges, error) {
	loaded, err := s.loadClusterStateWithOpts(ctx, true, 0, true)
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
		if isUnconfiguredInitialCoreSwitchNode(n) {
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
		if !s.isRenderedNodePending(item) {
			continue
		}
		entry := buildPendingNodeChange(item)
		out.Nodes = append(out.Nodes, entry)
		if entry.Disruptive {
			out.DisruptiveCount++
		}
	}
	out.PendingCount = len(out.Nodes)
	out.HasPending = out.PendingCount > 0
	return out, nil
}

func isUnconfiguredInitialCoreSwitchNode(n store.Node) bool {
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
		nodeRequiresRealityPrivateKeyForCore(coreType, n.CoreConfigJSON)
}

func (s *ClusterSyncer) isRenderedNodePending(item renderedNodeConfig) bool {
	prev, hasApplied := s.getAppliedConfig(item.node.ID)
	hasBaseline := hasApplied && prev.agentAddr == nodeEndpointKey(item.node)
	if hasBaseline {
		if hashMatchesItem(prev.fullHash, item) {
			return false
		}
		if item.caps.SupportsLiveUserSync && item.structuralHash != "" && strings.EqualFold(prev.structuralHash, item.structuralHash) {
			return false
		}
		return true
	}

	persistedHash := strings.TrimSpace(item.node.LastConfigHash)
	if persistedHash != "" && hashMatchesItem(persistedHash, item) {
		return false
	}
	persistedStruct := strings.TrimSpace(item.node.LastStructuralHash)
	if persistedHash != "" && persistedStruct != "" && item.caps.SupportsLiveUserSync &&
		item.structuralHash != "" && strings.EqualFold(persistedStruct, item.structuralHash) {
		return false
	}
	return true
}

func buildPendingNodeChange(item renderedNodeConfig) PendingNodeChange {
	restartMode, disruptive := classifyCoreRestartImpact(item.coreType, item.caps)
	reason := PendingReasonConfigChanged
	if strings.TrimSpace(item.node.LastConfigHash) == "" {
		reason = PendingReasonNotApplied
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
