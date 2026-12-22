package server

import (
	"net/http"

	clustersync "github.com/prorok210/waygate/internal/sync"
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
		s.publishClusterPendingUpdated()
		s.writeReconcileError(w, r, err)
		return
	}
	if res == nil {
		res = &clustersync.ClusterApplyResult{
			AppliedNodes: []int64{},
			FailedNodes:  []int64{},
			SkippedNodes: []int64{},
		}
	}
	if res.AppliedNodes == nil {
		res.AppliedNodes = []int64{}
	}
	if res.FailedNodes == nil {
		res.FailedNodes = []int64{}
	}
	if res.SkippedNodes == nil {
		res.SkippedNodes = []int64{}
	}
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
