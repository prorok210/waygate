package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	clustersync "github.com/prorok210/waygate/internal/sync"
)

const (
	maxReconcileAPIReasonRunes = 256
	maxReconcileLogRunes       = 512
	maxReconcileNodeNameRunes  = 128
)

type reconcileDiagnostics struct {
	NodeID   int64
	NodeName string
	Stage    string
	Reason   string
	LogErr   string
}

func (s *Server) writeReconcileError(w http.ResponseWriter, r *http.Request, err error) {
	s.writeClusterApplyReconcileError(w, r, err, nil)
}

func (s *Server) writeClusterApplyReconcileError(w http.ResponseWriter, r *http.Request, err error, res *clustersync.ClusterApplyResult) {
	isRevert := errors.Is(err, ErrChainRevertFailed)
	diag := extractReconcileDiagnostics(err, isRevert)

	logger := s.effectiveLogger()
	if !isReconcileErrorLoggedTo(err, logger) {
		ctx := context.Background()
		attrs := []any{
			slog.Int64("node_id", diag.NodeID),
			slog.String("node_name", diag.NodeName),
			slog.String("stage", diag.Stage),
			slog.String("err", diag.LogErr),
		}
		if r != nil {
			ctx = r.Context()
			attrs = append(attrs,
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)
		}
		logger.ErrorContext(ctx, "cluster reconcile failed", attrs...)
	}

	env := ErrorEnvelope{
		Code:     "reconcile_failed",
		Error:    formatReconcileErrorMessage(isRevert, diag),
		NodeID:   diag.NodeID,
		NodeName: diag.NodeName,
		Stage:    diag.Stage,
		Reason:   diag.Reason,
	}
	if res != nil {
		appliedCount := max(res.AppliedCount, 0)
		env.AppliedCount = &appliedCount
		if len(res.AppliedNodes) > 0 {
			env.AppliedNodes = append([]int64(nil), res.AppliedNodes...)
		}
		if len(res.FailedNodes) > 0 {
			env.FailedNodes = append([]int64(nil), res.FailedNodes...)
		}
		if len(res.SkippedNodes) > 0 {
			env.SkippedNodes = append([]int64(nil), res.SkippedNodes...)
		}
		if len(res.RolledBackNodes) > 0 {
			env.RolledBackNodes = append([]int64(nil), res.RolledBackNodes...)
		}
		if len(res.RollbackFailedNodes) > 0 {
			env.RollbackFailedNodes = append([]int64(nil), res.RollbackFailedNodes...)
		}
	}
	writeJSON(w, http.StatusBadGateway, env)
}

func extractReconcileDiagnostics(err error, isRevert bool) reconcileDiagnostics {
	var recErr *clustersync.ReconcileError
	if errors.As(err, &recErr) && recErr != nil {
		stage := string(clustersync.ReconcileStageApply)
		if isRevert {
			stage = string(clustersync.ReconcileStageRollback)
		} else if clustersync.ValidReconcileStage(recErr.Stage) {
			stage = string(recErr.Stage)
		}
		nodeID := max(recErr.NodeID, 0)
		nodeName := sanitizeReconcileDiagnosticText(recErr.NodeName, maxReconcileNodeNameRunes)
		reason := sanitizeReconcileDiagnosticText(recErr.Reason, maxReconcileAPIReasonRunes)
		if reason == "" && recErr.Err != nil {
			reason = sanitizeReconcileDiagnosticText(clustersync.ConciseTransportReason(recErr.Err), maxReconcileAPIReasonRunes)
		}
		logErr := sanitizeReconcileDiagnosticText(recErr.LogError(), maxReconcileLogRunes)
		if logErr == "" && err != nil {
			logErr = sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes)
		}
		return reconcileDiagnostics{
			NodeID:   nodeID,
			NodeName: nodeName,
			Stage:    stage,
			Reason:   reason,
			LogErr:   logErr,
		}
	}

	stage := string(clustersync.ReconcileStageApply)
	if isRevert {
		stage = string(clustersync.ReconcileStageRollback)
	}
	raw := ""
	if err != nil {
		raw = err.Error()
	}
	causeText := stripReconcileSentinelPrefix(raw)
	reason := sanitizeReconcileDiagnosticText(causeText, maxReconcileAPIReasonRunes)
	if !isRevert && causeText != "" {
		stage = string(clustersync.ClassifyAgentApplyStage(causeText, false))
	}
	logErr := sanitizeReconcileDiagnosticText(raw, maxReconcileLogRunes)
	return reconcileDiagnostics{
		Stage:  stage,
		Reason: reason,
		LogErr: logErr,
	}
}

func stripReconcileSentinelPrefix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	for _, sentinel := range []string{ErrChainRevertFailed.Error(), ErrChainReconcileFailed.Error()} {
		if trimmed == sentinel {
			return ""
		}
		if strings.HasPrefix(trimmed, sentinel+":") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, sentinel+":"))
		}
	}
	return trimmed
}

func formatReconcileErrorMessage(isRevert bool, diag reconcileDiagnostics) string {
	base := "cluster reconcile failed"
	if isRevert {
		base = "cluster reconcile failed and automatic rollback failed"
	}
	var b strings.Builder
	b.WriteString(base)
	switch {
	case diag.NodeName != "":
		b.WriteString(" on node ")
		b.WriteString(diag.NodeName)
	case diag.NodeID > 0:
		fmt.Fprintf(&b, " on node #%d", diag.NodeID)
	}
	if diag.Stage != "" && (diag.NodeName != "" || diag.NodeID > 0 || diag.Reason != "") {
		b.WriteString(" (")
		b.WriteString(diag.Stage)
		b.WriteByte(')')
	}
	if diag.Reason != "" {
		b.WriteString(": ")
		b.WriteString(diag.Reason)
	}
	return b.String()
}

func sanitizeReconcileDiagnosticText(s string, maxRunes int) string {
	if s == "" {
		return ""
	}
	return clustersync.SanitizeReconcileTextMax(s, maxRunes)
}

func isReconcileErrorLoggedTo(err error, logger *slog.Logger) bool {
	var recErr *clustersync.ReconcileError
	return errors.As(err, &recErr) && recErr.LoggedBy(logger)
}
