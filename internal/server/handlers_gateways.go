package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
)

type createGatewayRequest struct {
	Name      string `json:"name"`
	RawConfig string `json:"raw_config"`
}

type patchGatewayRequest struct {
	Name      *string `json:"name"`
	RawConfig *string `json:"raw_config"`
}

type probeGatewayRequest struct {
	NodeID   int64  `json:"node_id"`
	ProbeURL string `json:"probe_url"`
}

type probeRawGatewayRequest struct {
	RawConfig string `json:"raw_config"`
	NodeID    int64  `json:"node_id"`
	ProbeURL  string `json:"probe_url"`
}

func (s *Server) routeGateways(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListGateways(w, r)
	case http.MethodPost:
		s.handleCreateGateway(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListGateways(w http.ResponseWriter, r *http.Request) {
	var (
		gateways []store.ExternalGateway
		err      error
	)
	if s.gateways != nil {
		gateways, err = s.gateways.ListGateways(r.Context())
	} else {
		gateways, err = s.store.ListExternalGateways(r.Context())
	}
	if err != nil {
		s.writeGatewayError(w, r, err)
		return
	}
	items := make([]GatewayDTO, 0, len(gateways))
	for _, gw := range gateways {
		items = append(items, gatewayToDTO(gw))
	}
	writeList(w, items)
}

func (s *Server) handleCreateGateway(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createGatewayRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if strings.TrimSpace(req.RawConfig) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "raw_config is required")
		return
	}

	if s.gateways != nil {
		created, err := s.gateways.CreateGateway(r.Context(), ac.Admin.Username, req.Name, req.RawConfig)
		if err != nil {
			s.writeGatewayError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, gatewayToDTO(*created))
		return
	}
	s.handleCreateGatewayFallback(w, r, ac, req)
}

func (s *Server) handleCreateGatewayFallback(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, req createGatewayRequest) {
	ctx := r.Context()
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption key is not configured for gateway storage")
		return
	}
	parsed, err := s.parseAndValidateGatewayConfig(ctx, req.RawConfig)
	if err != nil {
		s.writeGatewayError(w, r, err)
		return
	}
	name, err := resolveUpstreamName(req.Name, parsed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to serialize gateway summary")
		return
	}

	now := s.now()
	gw := &store.ExternalGateway{
		Name:        name,
		Protocol:    parsed.Protocol,
		SummaryJSON: string(summaryBytes),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	sealFn := func(gwID int64) (string, error) {
		return crypto.EncryptField(s.cipher, parsed.NormalizedConfig, store.AADExternalGatewayConfig(gwID))
	}
	if err := s.store.CreateExternalGatewayWithSeal(ctx, gw, sealFn); err != nil {
		writeStoreError(w, err, "", "gateway with this name already exists")
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "gateway.create", "gateway", strconv.FormatInt(gw.ID, 10), gatewaySummaryAuditMeta(gw.Name, parsed.Summary))
	s.notifyTopologyChanged()
	writeJSON(w, http.StatusCreated, gatewayToDTO(*gw))
}

func (s *Server) parseAndValidateGatewayConfig(ctx context.Context, rawConfig string) (*upstream.ParsedUpstream, error) {
	clusterIPs, err := s.collectClusterIPs(ctx, nil)
	if err != nil {
		return nil, err
	}
	valOpts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
	if s.resolveIPs != nil {
		valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return s.resolveIPs(ctx, host)
		}
	}
	return upstream.ParseAndValidate(rawConfig, valOpts)
}

func gatewaySummaryAuditMeta(name string, summary upstream.Summary) map[string]any {
	meta := map[string]any{
		"name":     name,
		"protocol": summary.Protocol,
		"host":     summary.Host,
		"port":     summary.Port,
	}
	if summary.Transport != "" {
		meta["transport"] = summary.Transport
	}
	if summary.Security != "" {
		meta["security"] = summary.Security
	}
	if summary.SNI != "" {
		meta["sni"] = summary.SNI
	}
	return meta
}

func (s *Server) routeGatewayByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid gateway id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetGateway(w, r, id)
	case http.MethodPatch:
		s.handlePatchGateway(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteGateway(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handleGetGateway(w http.ResponseWriter, r *http.Request, id int64) {
	var (
		gw  *store.ExternalGateway
		err error
	)
	if s.gateways != nil {
		gw, err = s.gateways.GetGateway(r.Context(), id)
	} else {
		gw, err = s.store.GetExternalGatewayByID(r.Context(), id)
	}
	if err != nil {
		s.writeGatewayError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, gatewayToDTO(*gw))
}

func (s *Server) handlePatchGateway(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchGatewayRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if req.Name == nil && req.RawConfig == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "at least one field must be provided")
		return
	}
	if req.Name != nil {
		clean := strings.TrimSpace(*req.Name)
		if clean == "" || utf8.RuneCountInString(clean) > upstream.MaxNameRunes || hasControlChars(clean) {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid gateway name")
			return
		}
		req.Name = &clean
	}
	if req.RawConfig != nil && strings.TrimSpace(*req.RawConfig) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "raw_config must not be empty")
		return
	}

	if s.gateways != nil {
		updated, err := s.gateways.UpdateGateway(r.Context(), ac.Admin.Username, id, UpdateGatewayRequest(req))
		if err != nil {
			s.writeGatewayError(w, r, err)
			return
		}
		s.publishClusterPendingUpdated()
		writeJSON(w, http.StatusOK, gatewayToDTO(*updated))
		return
	}
	s.handlePatchGatewayFallback(w, r, ac, id, req)
}

func (s *Server) handlePatchGatewayFallback(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64, req patchGatewayRequest) {
	ctx := r.Context()
	gw, err := s.store.GetExternalGatewayByID(ctx, id)
	if err != nil {
		s.writeGatewayError(w, r, err)
		return
	}
	if req.Name != nil {
		gw.Name = *req.Name
	}
	if req.RawConfig != nil {
		if s.cipher == nil {
			writeServiceUnavailable(w, "encryption key is not configured for gateway storage")
			return
		}
		parsed, err := s.parseAndValidateGatewayConfig(ctx, *req.RawConfig)
		if err != nil {
			s.writeGatewayError(w, r, err)
			return
		}
		enc, err := crypto.EncryptField(s.cipher, parsed.NormalizedConfig, store.AADExternalGatewayConfig(gw.ID))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to encrypt gateway config")
			return
		}
		summaryBytes, err := json.Marshal(parsed.Summary)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to serialize gateway summary")
			return
		}
		gw.Protocol = parsed.Protocol
		gw.ConfigEnc = enc
		gw.SummaryJSON = string(summaryBytes)
	}
	if err := s.store.UpdateExternalGateway(ctx, gw); err != nil {
		writeStoreError(w, err, "gateway not found", "gateway with this name already exists")
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "gateway.update", "gateway", strconv.FormatInt(id, 10), map[string]any{
		"name":     gw.Name,
		"protocol": gw.Protocol,
	})
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, gatewayToDTO(*gw))
}

func (s *Server) handleDeleteGateway(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	ctx := r.Context()
	if s.gateways != nil {
		if err := s.gateways.DeleteGateway(ctx, ac.Admin.Username, id); err != nil {
			s.writeGatewayError(w, r, err)
			return
		}
		s.publishClusterPendingUpdated()
		writeJSON(w, http.StatusOK, OKResponse{OK: true})
		return
	}
	if err := s.store.DeleteExternalGateway(ctx, id); err != nil {
		writeStoreError(w, err, "gateway not found", "gateway is referenced by existing chain(s)")
		return
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "gateway.delete", "gateway", strconv.FormatInt(id, 10), nil)
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) requirePostAuth(w http.ResponseWriter, r *http.Request) (*auth.AuthContext, bool) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return nil, false
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return nil, false
	}
	return ac, true
}

func (s *Server) finishGatewayProbe(
	w http.ResponseWriter,
	nodeID int64,
	probe func() (upstream.ProbeResult, error),
) {
	if nodeID < 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "node_id must be >= 0")
		return
	}
	if s.gateways == nil {
		writeServiceUnavailable(w, "gateway probe service is not configured")
		return
	}

	res, err := probe()
	if err != nil && !errors.Is(err, upstream.ErrProbeFailed) {
		writeGatewayProbeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) routeGatewayRawProbe(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requirePostAuth(w, r)
	if !ok {
		return
	}
	if !s.checkGatewayProbeRateLimit(w, ac.Admin.ID) {
		return
	}
	var req probeRawGatewayRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if strings.TrimSpace(req.RawConfig) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "raw_config is required")
		return
	}
	s.finishGatewayProbe(w, req.NodeID, func() (upstream.ProbeResult, error) {
		return s.gateways.ProbeRawGateway(r.Context(), ac.Admin.Username, req.RawConfig, req.NodeID, strings.TrimSpace(req.ProbeURL))
	})
}

func (s *Server) routeGatewayProbe(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requirePostAuth(w, r)
	if !ok {
		return
	}
	if !s.checkGatewayProbeRateLimit(w, ac.Admin.ID) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid gateway id")
		return
	}
	var req probeGatewayRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	s.finishGatewayProbe(w, req.NodeID, func() (upstream.ProbeResult, error) {
		return s.gateways.ProbeGateway(r.Context(), ac.Admin.Username, id, req.NodeID, strings.TrimSpace(req.ProbeURL))
	})
}

func writeGatewayError(w http.ResponseWriter, err error) {
	(*Server)(nil).writeGatewayError(w, nil, err)
}

func (s *Server) writeGatewayError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, upstream.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "gateway not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "gateway conflict")
	case errors.Is(err, ErrChainRevertFailed), errors.Is(err, ErrChainReconcileFailed):
		s.writeReconcileError(w, r, err)
	case isUpstreamValidationError(err):
		writeUpstreamError(w, err)
	default:
		if err != nil {
			ctx := context.Background()
			if r != nil {
				ctx = r.Context()
			}
			s.effectiveLogger().ErrorContext(ctx, "gateway operation failed",
				slog.String("error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes)),
			)
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "gateway operation failed")
	}
}

func writeGatewayProbeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, upstream.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "gateway or node not found")
	case errors.Is(err, clustersync.ErrNodeDisabled):
		writeError(w, http.StatusConflict, "conflict", "selected probe node is disabled")
	case errors.Is(err, clustersync.ErrNoEnabledNode):
		writeError(w, http.StatusConflict, "conflict", "no enabled node available for probing")
	case errors.Is(err, clustersync.ErrCoreNotConfigured):
		writeError(w, http.StatusConflict, "core_not_configured", "selected probe node does not have xray core configured")
	case isUpstreamValidationError(err):
		writeUpstreamError(w, err)
	default:
		writeError(w, http.StatusBadGateway, "bad_gateway", "gateway probe failed")
	}
}

func resolveUpstreamName(reqName string, parsed *upstream.ParsedUpstream) (string, error) {
	name := strings.TrimSpace(reqName)
	if name == "" {
		name = parsed.Name
	}
	if name == "" {
		name = parsed.Protocol + "-" + parsed.Summary.Host
	}
	if utf8.RuneCountInString(name) > upstream.MaxNameRunes || hasControlChars(name) {
		return "", errors.New("invalid upstream name")
	}
	return name, nil
}

type errorHTTPMapping struct {
	target error
	status int
	code   string
	msg    string
}

var upstreamErrorMappings = []errorHTTPMapping{
	{upstream.ErrNotFound, http.StatusNotFound, "not_found", "gateway not found"},
	{store.ErrNotFound, http.StatusNotFound, "not_found", "gateway not found"},
	{upstream.ErrUnsupportedProtocol, http.StatusBadRequest, "bad_request", "unsupported upstream protocol"},
	{upstream.ErrForbiddenAddress, http.StatusBadRequest, "bad_request", "upstream target address is forbidden"},
	{upstream.ErrClusterIPForbidden, http.StatusBadRequest, "bad_request", "upstream target cannot point to a cluster node IP"},
	{upstream.ErrNestedProxyChain, http.StatusBadRequest, "bad_request", "nested proxy chains are forbidden"},
	{upstream.ErrInsecureTLS, http.StatusBadRequest, "bad_request", "insecure TLS certificate verification bypass is forbidden"},
	{upstream.ErrInvalidCredentials, http.StatusBadRequest, "bad_request", "invalid upstream credentials"},
	{upstream.ErrInvalidPort, http.StatusBadRequest, "bad_request", "invalid upstream port"},
	{upstream.ErrInvalidTag, http.StatusBadRequest, "bad_request", "invalid upstream tag"},
	{upstream.ErrInvalidConfig, http.StatusBadRequest, "bad_request", "invalid upstream configuration"},
	{store.ErrInvalidInput, http.StatusBadRequest, "bad_request", "invalid upstream configuration"},
	{upstream.ErrProbeFailed, http.StatusConflict, "conflict", "upstream probe failed"},
}

func writeUpstreamError(w http.ResponseWriter, err error) {
	for _, m := range upstreamErrorMappings {
		if errors.Is(err, m.target) {
			writeError(w, m.status, m.code, m.msg)
			return
		}
	}
	writeError(w, http.StatusInternalServerError, "internal_error", "upstream operation failed")
}

func isUpstreamValidationError(err error) bool {
	return errors.Is(err, store.ErrInvalidInput) ||
		errors.Is(err, upstream.ErrUnsupportedProtocol) ||
		errors.Is(err, upstream.ErrForbiddenAddress) ||
		errors.Is(err, upstream.ErrClusterIPForbidden) ||
		errors.Is(err, upstream.ErrNestedProxyChain) ||
		errors.Is(err, upstream.ErrInsecureTLS) ||
		errors.Is(err, upstream.ErrInvalidCredentials) ||
		errors.Is(err, upstream.ErrInvalidPort) ||
		errors.Is(err, upstream.ErrInvalidTag) ||
		errors.Is(err, upstream.ErrInvalidConfig)
}
