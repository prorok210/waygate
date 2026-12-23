package server

import (
	"net/http"

	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/webhooks"
)

func normalizeClusterPending(pending *clustersync.ClusterPendingChanges) *clustersync.ClusterPendingChanges {
	if pending == nil {
		return &clustersync.ClusterPendingChanges{
			Nodes: []clustersync.PendingNodeChange{},
		}
	}
	if pending.Nodes == nil {
		pending.Nodes = []clustersync.PendingNodeChange{}
	}
	return pending
}

func (s *Server) notifyTopologyChanged() {
	if s != nil && s.onTopologyChanged != nil {
		s.onTopologyChanged()
	}
}

func (s *Server) publishClusterPendingUpdated() {
	s.notifyTopologyChanged()
	if s == nil || s.sseHub == nil {
		return
	}
	s.sseHub.PublishClusterPending(s.now().Unix())
}

func (s *Server) routeClusterPending(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	if s.nodes == nil {
		writeJSON(w, http.StatusOK, normalizeClusterPending(nil))
		return
	}
	pending, err := s.nodes.GetClusterPendingChanges(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to inspect pending cluster changes")
		return
	}
	writeJSON(w, http.StatusOK, normalizeClusterPending(pending))
}

func (s *Server) routeClusterApply(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	applyCtx, cancelApply := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancelApply()
	res, err := s.nodes.ApplyClusterChanges(applyCtx)
	if err != nil {
		if res != nil && (res.AppliedCount > 0 || len(res.RolledBackNodes) > 0 || len(res.RollbackFailedNodes) > 0) {
			auditCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
			_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "cluster.apply", "cluster", "cluster", map[string]any{
				"partial":               true,
				"applied_count":         res.AppliedCount,
				"applied_nodes":         nonNilInt64Slice(res.AppliedNodes),
				"failed_nodes":          nonNilInt64Slice(res.FailedNodes),
				"skipped_nodes":         nonNilInt64Slice(res.SkippedNodes),
				"rolled_back_nodes":     nonNilInt64Slice(res.RolledBackNodes),
				"rollback_failed_nodes": nonNilInt64Slice(res.RollbackFailedNodes),
			})
			cancelAudit()
		}
		s.emitClusterApplyFailed(ac.Admin.Username, err, res)
		s.publishClusterPendingUpdated()
		s.writeClusterApplyReconcileError(w, r, err, res)
		return
	}
	if res == nil {
		res = &clustersync.ClusterApplyResult{
			AppliedNodes: []int64{},
			FailedNodes:  []int64{},
			SkippedNodes: []int64{},
		}
	}
	res.AppliedNodes = nonNilInt64Slice(res.AppliedNodes)
	res.FailedNodes = nonNilInt64Slice(res.FailedNodes)
	res.SkippedNodes = nonNilInt64Slice(res.SkippedNodes)
	res.Pending = normalizeClusterPending(res.Pending)

	auditCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "cluster.apply", "cluster", "cluster", map[string]any{
		"applied_count": res.AppliedCount,
		"applied_nodes": res.AppliedNodes,
	})
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, res)
}

func nonNilInt64Slice(in []int64) []int64 {
	if in == nil {
		return []int64{}
	}
	return in
}

func (s *Server) emitClusterApplyFailed(actor string, err error, res *clustersync.ClusterApplyResult) {
	failData := map[string]any{"actor": actor}
	if res != nil {
		failData["applied_count"] = res.AppliedCount
		failData["applied_nodes"] = nonNilInt64Slice(res.AppliedNodes)
		failData["failed_nodes"] = nonNilInt64Slice(res.FailedNodes)
		failData["skipped_nodes"] = nonNilInt64Slice(res.SkippedNodes)
		failData["rolled_back_nodes"] = nonNilInt64Slice(res.RolledBackNodes)
		failData["rollback_failed_nodes"] = nonNilInt64Slice(res.RollbackFailedNodes)
	}
	diag := extractReconcileDiagnostics(err, false)
	if diag.NodeID > 0 {
		failData["node_id"] = diag.NodeID
	}
	if diag.NodeName != "" {
		failData["node_name"] = diag.NodeName
	}
	if diag.Stage != "" {
		failData["stage"] = diag.Stage
	}
	if diag.Reason != "" {
		failData["reason"] = diag.Reason
	}
	s.emitWebhookEvent(webhooks.EventClusterApplyFailed, failData)
}
