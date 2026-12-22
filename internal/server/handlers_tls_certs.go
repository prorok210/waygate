package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func (s *Server) routeNodeTLSCerts(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	nodeID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	var certs []store.NodeTLSCert
	if s.tlsCerts != nil {
		certs, err = s.tlsCerts.ListNodeCerts(r.Context(), nodeID)
	} else {
		if _, gerr := s.store.GetNodeByID(r.Context(), nodeID); gerr != nil {
			s.writeNodeTLSCertError(w, gerr)
			return
		}
		certs, err = s.store.ListNodeTLSCerts(r.Context(), nodeID)
	}
	if err != nil {
		s.writeNodeTLSCertError(w, err)
		return
	}

	items := make([]NodeTLSCertDTO, 0, len(certs))
	for _, cert := range certs {
		items = append(items, nodeTLSCertToDTO(cert))
	}
	writeJSON(w, http.StatusOK, ListNodeTLSCertsResponse{Items: items})
}

func (s *Server) routeNodeTLSCertRenew(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.tlsCerts == nil {
		writeServiceUnavailable(w, "managed TLS certificate service is not configured")
		return
	}
	nodeID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	certID, err := parsePositiveID(r.PathValue("certId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid certificate id")
		return
	}

	renewCtx, cancelRenew := s.mirrorRenewContext(r.Context(), w)
	defer cancelRenew()
	updated, err := s.tlsCerts.RenewNodeCert(renewCtx, nodeID, certID)
	if err != nil {
		s.writeNodeTLSCertError(w, err)
		return
	}

	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.tls_cert.renew", "node", strconv.FormatInt(nodeID, 10), map[string]any{
		"node_id":        updated.NodeID,
		"cert_id":        updated.ID,
		"domain":         updated.Domain,
		"challenge_type": updated.ChallengeType,
		"status":         updated.Status,
	})
	writeJSON(w, http.StatusOK, nodeTLSCertToDTO(*updated))
}

var _ NodeTLSCertService = (*clustersync.NodeTLSCertManager)(nil)

func (s *Server) writeNodeTLSCertError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node or certificate not found")
	case errors.Is(err, clustersync.ErrNodeTLSCertInvalid), errors.Is(err, ipmgmt.ErrInvalidConfig), errors.Is(err, store.ErrInvalidInput):
		msg := sanitizeNodeTLSCertValidationError(err)
		writeError(w, http.StatusBadRequest, "bad_request", msg)
	default:
		if s.logger != nil && err != nil {
			s.logger.Warn("node TLS certificate operation failed",
				slog.String("error", redact.MaskDiagnostic(err.Error(), 512)),
			)
		}
		writeError(w, http.StatusBadGateway, "acme_renew_failed", "TLS certificate operation failed")
	}
}

func sanitizeNodeTLSCertValidationError(err error) string {
	const fallback = "invalid TLS certificate request"
	if err == nil {
		return fallback
	}
	msg := redact.MaskDiagnostic(err.Error(), 256)
	lower := strings.ToLower(msg)
	if msg == "" || containsInternalPathFragment(msg) ||
		strings.Contains(lower, "sqlstate") ||
		strings.Contains(lower, "pgx") ||
		strings.Contains(lower, "no such file") ||
		strings.Contains(lower, "permission denied") {
		return fallback
	}
	return msg
}
