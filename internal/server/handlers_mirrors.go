package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

const mirrorProvisionWriteDeadline = 3 * time.Minute

func (s *Server) mirrorProvisionContext(reqCtx context.Context, w http.ResponseWriter) (context.Context, context.CancelFunc) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(mirrorProvisionWriteDeadline))
	return context.WithTimeout(reqCtx, mirrorProvisionWriteDeadline)
}

func (s *Server) routeMirrors(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListMirrors(w, r)
	case http.MethodPost:
		s.handleCreateMirror(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) routeMirrorPreflight(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	var req MirrorPreflightRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	res, err := s.mirrors.PreflightMirror(r.Context(), clustersync.MirrorPreflightInput{
		NodeID:          req.NodeID,
		Domain:          req.Domain,
		ListenMode:      req.ListenMode,
		ListenPort:      req.ListenPort,
		TLSMode:         req.TLSMode,
		ExcludeMirrorID: req.ExcludeMirrorID,
		CertPEM:         req.CertPEM,
		KeyPEM:          req.KeyPEM,
		DNSProviderID:   req.DNSProviderID,
		DNSZoneID:       req.DNSZoneID,
		DNSZoneName:     req.DNSZoneName,
		AutoDNS:         req.AutoDNS,
	})
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) routeMirrorByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid mirror id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetMirror(w, r, id)
	case http.MethodPatch:
		s.handlePatchMirror(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteMirror(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) routeMirrorCheck(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid mirror id")
		return
	}
	updated, err := s.mirrors.CheckMirror(r.Context(), id)
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "mirror.check", "mirror", strconv.FormatInt(updated.ID, 10), map[string]any{
		"status":          updated.Status,
		"last_latency_ms": updated.LastLatencyMs,
	})
	writeJSON(w, http.StatusOK, mirrorToDTO(*updated))
}

func (s *Server) routeMirrorRenew(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid mirror id")
		return
	}
	provCtx, cancelProv := s.mirrorProvisionContext(r.Context(), w)
	defer cancelProv()
	updated, err := s.mirrors.RenewMirror(provCtx, id)
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "mirror.renew", "mirror", strconv.FormatInt(updated.ID, 10), map[string]any{
		"node_id":  updated.NodeID,
		"domain":   updated.Domain,
		"tls_mode": updated.TLSMode,
		"status":   updated.Status,
	})
	writeJSON(w, http.StatusOK, mirrorToDTO(*updated))
}

func (s *Server) handleListMirrors(w http.ResponseWriter, r *http.Request) {
	var filter store.MirrorFilter
	if rawNodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); rawNodeID != "" {
		nid, err := strconv.ParseInt(rawNodeID, 10, 64)
		if err != nil || nid <= 0 {
			writeError(w, http.StatusBadRequest, "bad_request", "node_id must be a positive integer")
			return
		}
		filter.NodeID = &nid
	}
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		filter.Status = rawStatus
	}

	var (
		mirrors []store.SubscriptionMirror
		err     error
	)
	if s.mirrors != nil {
		mirrors, err = s.mirrors.ListMirrors(r.Context(), filter)
	} else {
		mirrors, err = s.store.ListMirrors(r.Context(), filter)
	}
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	items := make([]MirrorDTO, 0, len(mirrors))
	for _, m := range mirrors {
		items = append(items, mirrorToDTO(m))
	}
	writeList(w, items)
}

func (s *Server) handleGetMirror(w http.ResponseWriter, r *http.Request, id int64) {
	var (
		m   *store.SubscriptionMirror
		err error
	)
	if s.mirrors != nil {
		m, err = s.mirrors.GetMirror(r.Context(), id)
	} else {
		m, err = s.store.GetMirror(r.Context(), id)
	}
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mirrorToDTO(*m))
}

func (s *Server) handleCreateMirror(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	var req CreateMirrorRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	provCtx, cancelProv := s.mirrorProvisionContext(r.Context(), w)
	defer cancelProv()
	created, err := s.mirrors.CreateMirror(provCtx, clustersync.CreateMirrorInput{
		NodeID:        req.NodeID,
		Domain:        req.Domain,
		ListenMode:    req.ListenMode,
		ListenPort:    req.ListenPort,
		TLSMode:       req.TLSMode,
		CertPEM:       req.CertPEM,
		KeyPEM:        req.KeyPEM,
		ACMEProvider:  req.ACMEProvider,
		ACMEEmail:     req.ACMEEmail,
		DNSProviderID: req.DNSProviderID,
		DNSZoneID:     req.DNSZoneID,
		DNSZoneName:   req.DNSZoneName,
		AutoDNS:       req.AutoDNS,
		DNSProxied:    req.DNSProxied,
		Enabled:       req.Enabled,
	})
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "mirror.create", "mirror", strconv.FormatInt(created.ID, 10), map[string]any{
		"node_id":         created.NodeID,
		"domain":          created.Domain,
		"listen_mode":     created.ListenMode,
		"listen_port":     created.ListenPort,
		"tls_mode":        created.TLSMode,
		"dns_provider_id": created.DNSProviderID,
		"auto_dns":        created.AutoDNS,
		"dns_proxied":     created.DNSProxied,
		"enabled":         created.Enabled,
	})
	writeJSON(w, http.StatusCreated, mirrorToDTO(*created))
}

func (s *Server) handlePatchMirror(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	var req UpdateMirrorRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	certReplaced := (req.CertPEM != nil && strings.TrimSpace(*req.CertPEM) != "") ||
		(req.KeyPEM != nil && strings.TrimSpace(*req.KeyPEM) != "")

	provCtx, cancelProv := s.mirrorProvisionContext(r.Context(), w)
	defer cancelProv()
	updated, err := s.mirrors.UpdateMirror(provCtx, id, clustersync.UpdateMirrorInput{
		NodeID:           req.NodeID,
		Domain:           req.Domain,
		ListenMode:       req.ListenMode,
		ListenPort:       req.ListenPort,
		TLSMode:          req.TLSMode,
		CertPEM:          req.CertPEM,
		KeyPEM:           req.KeyPEM,
		ACMEProvider:     req.ACMEProvider,
		ACMEEmail:        req.ACMEEmail,
		DNSProviderID:    req.DNSProviderID,
		DNSZoneID:        req.DNSZoneID,
		DNSZoneName:      req.DNSZoneName,
		ClearDNSProvider: req.ClearDNSProvider,
		AutoDNS:          req.AutoDNS,
		DNSProxied:       req.DNSProxied,
		Enabled:          req.Enabled,
	})
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "mirror.update", "mirror", strconv.FormatInt(updated.ID, 10), map[string]any{
		"node_id":         updated.NodeID,
		"domain":          updated.Domain,
		"listen_mode":     updated.ListenMode,
		"listen_port":     updated.ListenPort,
		"tls_mode":        updated.TLSMode,
		"dns_provider_id": updated.DNSProviderID,
		"auto_dns":        updated.AutoDNS,
		"dns_proxied":     updated.DNSProxied,
		"enabled":         updated.Enabled,
		"cert_replaced":   certReplaced,
	})
	writeJSON(w, http.StatusOK, mirrorToDTO(*updated))
}

func (s *Server) handleDeleteMirror(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if s.mirrors == nil {
		writeServiceUnavailable(w, "mirror service is not configured")
		return
	}
	var cleanupDNS bool
	if rawCleanup := strings.TrimSpace(r.URL.Query().Get("cleanup_dns")); rawCleanup != "" {
		parsed, perr := strconv.ParseBool(rawCleanup)
		if perr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "cleanup_dns must be a boolean")
			return
		}
		cleanupDNS = parsed
	}
	existing, err := s.mirrors.GetMirror(r.Context(), id)
	if err != nil {
		s.writeMirrorError(w, err)
		return
	}
	if err := s.mirrors.DeleteMirror(r.Context(), id, cleanupDNS); err != nil {
		s.writeMirrorError(w, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelPost()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "mirror.delete", "mirror", strconv.FormatInt(id, 10), map[string]any{
		"node_id":     existing.NodeID,
		"domain":      existing.Domain,
		"listen_port": existing.ListenPort,
		"cleanup_dns": cleanupDNS,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) writeMirrorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, clustersync.ErrMirrorNotFound):
		writeError(w, http.StatusNotFound, "not_found", "mirror or target node not found")
	case errors.Is(err, clustersync.ErrMirrorLimitReached), errors.Is(err, clustersync.ErrMirrorConflict), errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, clustersync.ErrMirrorInvalid), errors.Is(err, clustersync.ErrMirrorNodeNotReverse), errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "mirror operation failed")
	}
}
