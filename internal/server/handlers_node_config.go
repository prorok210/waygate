package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

const maxNodeConfigBodyBytes = 1 << 20

type listCoresResponse struct {
	Items []CoreSpecDTO `json:"items"`
}

type nodeConfigPreviewRequest struct {
	CoreType       *string          `json:"core_type"`
	CoreConfig     *json.RawMessage `json:"core_config"`
	ConfigMode     *string          `json:"config_mode"`
	ConfigTemplate *string          `json:"config_template"`
	RevealSecrets  bool             `json:"reveal_secrets"`
}

type nodeConfigValidateRequest struct {
	CoreType       *string          `json:"core_type"`
	CoreConfig     *json.RawMessage `json:"core_config"`
	ConfigMode     *string          `json:"config_mode"`
	ConfigTemplate *string          `json:"config_template"`
	DryRunAgent    bool             `json:"dry_run_agent"`
}

type nodeConfigUpdateRequest struct {
	CoreType       *string          `json:"core_type"`
	CoreConfig     *json.RawMessage `json:"core_config"`
	ConfigMode     *string          `json:"config_mode"`
	ConfigTemplate *string          `json:"config_template"`
	Apply          bool             `json:"apply"`
}

type nodeConfigResetRequest struct {
	Apply bool `json:"apply"`
}

type probeAgentRequest struct {
	AgentAddr string `json:"agent_addr"`
}

type nodeCoreSwitchRequest struct {
	CoreType string `json:"core_type"`
}

type nodeConfigUpdateResponse struct {
	CoreType     string          `json:"core_type"`
	ConfigMode   string          `json:"config_mode"`
	CoreConfig   json.RawMessage `json:"core_config"`
	RenderedHash string          `json:"rendered_hash"`
	Applied      bool            `json:"applied"`
	AppliedHash  string          `json:"applied_hash,omitempty"`
	ApplyError   string          `json:"apply_error,omitempty"`
	Node         NodeDTO         `json:"node"`
}

func (s *Server) routeCores(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	reg := s.effectiveCoreRegistry()
	specs := reg.List()
	items := make([]CoreSpecDTO, 0, len(specs))
	for _, spec := range specs {
		items = append(items, buildCoreSpecDTO(spec))
	}
	writeJSON(w, http.StatusOK, listCoresResponse{Items: items})
}

func (s *Server) routeNodeConfig(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleGetNodeConfig(w, r, id)
	case http.MethodPut:
		s.handlePutNodeConfig(w, r, ac, id)
	}
}

func (s *Server) handleGetNodeConfig(w http.ResponseWriter, r *http.Request, id int64) {
	if r.URL.Query().Has("reveal_secrets") {
		writeError(w, http.StatusBadRequest, "bad_request", "reveal_secrets query parameter is removed; use POST /api/v1/nodes/{id}/config/reveal-secrets")
		return
	}
	snap, err := s.nodes.GetNodeConfig(r.Context(), id, false)
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) routeNodeConfigRevealSecrets(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	snap, err := s.nodes.GetNodeConfig(r.Context(), id, true)
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.config.reveal_secrets", "node", strconv.FormatInt(id, 10), map[string]any{
		"core_type":   snap.CoreType,
		"config_mode": snap.ConfigMode,
	})
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) resolveTargetConfigMode(ctx context.Context, id int64, requested *string) (string, error) {
	if requested != nil {
		return strings.ToLower(strings.TrimSpace(*requested)), nil
	}
	node, err := s.store.GetNodeByID(ctx, id)
	if err != nil {
		return "", err
	}
	if node == nil {
		return "", store.ErrNotFound
	}
	return strings.ToLower(strings.TrimSpace(node.ConfigMode)), nil
}

func (s *Server) handlePutNodeConfig(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req nodeConfigUpdateRequest
	if err := decodeStrictJSONWithLimit(w, r, &req, false, maxNodeConfigBodyBytes); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := validateOptionalCoreConfigJSON(req.CoreConfig); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	node, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if node == nil {
		writeStoreError(w, store.ErrNotFound, "node not found", "")
		return
	}
	existingMode := strings.ToLower(strings.TrimSpace(node.ConfigMode))
	targetMode := existingMode
	if req.ConfigMode != nil {
		targetMode = strings.ToLower(strings.TrimSpace(*req.ConfigMode))
	}
	if !s.enforceRawConfigPolicy(w, ac, existingMode, true) || !s.enforceRawConfigPolicy(w, ac, targetMode, true) {
		return
	}
	res, err := s.nodes.UpdateNodeConfig(r.Context(), id, clustersync.NodeConfigCandidate{
		CoreType:       req.CoreType,
		CoreConfig:     req.CoreConfig,
		ConfigMode:     req.ConfigMode,
		ConfigTemplate: req.ConfigTemplate,
		Apply:          req.Apply,
	})
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}

	postCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.config.update", "node", strconv.FormatInt(id, 10), map[string]any{
		"core_type":            res.CoreType,
		"config_mode":          res.ConfigMode,
		"has_template_payload": req.ConfigTemplate != nil && strings.TrimSpace(*req.ConfigTemplate) != "",
		"apply":                req.Apply,
		"applied":              res.Applied,
	})
	s.publishNodeConfigUpdateEvents(postCtx, res, req.Apply)
	if s.mirrors != nil {
		s.mirrors.OnNodeChanged(postCtx, id)
	}
	s.publishClusterPendingUpdated()
	var nodeDTO NodeDTO
	if res.Node != nil {
		nodeDTO = s.enrichNodeDTO(*res.Node)
	}
	writeJSON(w, http.StatusOK, nodeConfigUpdateResponse{
		CoreType:     res.CoreType,
		ConfigMode:   res.ConfigMode,
		CoreConfig:   res.CoreConfig,
		RenderedHash: res.RenderedHash,
		Applied:      res.Applied,
		AppliedHash:  res.AppliedHash,
		ApplyError:   res.ApplyError,
		Node:         nodeDTO,
	})
}

func (s *Server) publishNodeConfigUpdateEvents(ctx context.Context, res *clustersync.NodeConfigApplyResult, apply bool) {
	if res == nil || res.Node == nil {
		return
	}
	if apply {
		var applyErr error
		if res.ApplyError != "" {
			applyErr = errors.New(res.ApplyError)
		}
		s.publishNodeActionStatusIfNeeded(ctx, res.Node.ID, applyErr)
		return
	}
	s.publishPatchedNodeStatus(ctx, *res.Node)
}

func (s *Server) routeNodeConfigPreview(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	var req nodeConfigPreviewRequest
	if err := decodeStrictJSONWithLimit(w, r, &req, true, maxNodeConfigBodyBytes); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := validateOptionalCoreConfigJSON(req.CoreConfig); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.RevealSecrets {
		if !s.requireRole(w, ac, auth.RoleOwner) {
			return
		}
		if !s.requireStepUp(w, ac) {
			return
		}
	}
	effectiveMode, err := s.resolveTargetConfigMode(r.Context(), id, req.ConfigMode)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if !s.enforceRawConfigPolicy(w, ac, effectiveMode, false) {
		return
	}
	preview, err := s.nodes.PreviewNodeConfig(r.Context(), id, clustersync.NodeConfigCandidate{
		CoreType:       req.CoreType,
		CoreConfig:     req.CoreConfig,
		ConfigMode:     req.ConfigMode,
		ConfigTemplate: req.ConfigTemplate,
		RevealSecrets:  req.RevealSecrets,
	})
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if req.RevealSecrets {
		auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
		defer cancel()
		_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.config.reveal_secrets", "node", strconv.FormatInt(id, 10), map[string]any{
			"source":      "preview",
			"core_type":   preview.CoreType,
			"config_mode": preview.ConfigMode,
		})
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) routeNodeConfigValidate(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	var req nodeConfigValidateRequest
	if err := decodeStrictJSONWithLimit(w, r, &req, true, maxNodeConfigBodyBytes); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := validateOptionalCoreConfigJSON(req.CoreConfig); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	effectiveMode, err := s.resolveTargetConfigMode(r.Context(), id, req.ConfigMode)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if !s.enforceRawConfigPolicy(w, ac, effectiveMode, false) {
		return
	}
	res, err := s.nodes.ValidateNodeConfig(r.Context(), id, clustersync.NodeConfigCandidate{
		CoreType:       req.CoreType,
		CoreConfig:     req.CoreConfig,
		ConfigMode:     req.ConfigMode,
		ConfigTemplate: req.ConfigTemplate,
		DryRunAgent:    req.DryRunAgent,
	})
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) routeNodeConfigReset(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}
	currentMode, err := s.resolveTargetConfigMode(r.Context(), id, nil)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if !s.enforceRawConfigPolicy(w, ac, currentMode, true) {
		return
	}

	var req nodeConfigResetRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	res, err := s.nodes.ResetNodeConfig(r.Context(), id, req.Apply)
	if err != nil {
		s.writeNodeConfigError(w, err)
		return
	}

	postCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.config.reset", "node", strconv.FormatInt(id, 10), map[string]any{
		"core_type":   res.CoreType,
		"config_mode": res.ConfigMode,
		"apply":       req.Apply,
		"applied":     res.Applied,
	})
	if res.Node != nil {
		if req.Apply {
			var applyErr error
			if res.ApplyError != "" {
				applyErr = errors.New(res.ApplyError)
			}
			s.publishNodeActionStatusIfNeeded(postCtx, res.Node.ID, applyErr)
		} else {
			s.publishPatchedNodeStatus(postCtx, *res.Node)
		}
	}
	if s.mirrors != nil {
		s.mirrors.OnNodeChanged(postCtx, id)
	}
	s.publishClusterPendingUpdated()
	var nodeDTO NodeDTO
	if res.Node != nil {
		nodeDTO = s.enrichNodeDTO(*res.Node)
	}
	writeJSON(w, http.StatusOK, nodeConfigUpdateResponse{
		CoreType:     res.CoreType,
		ConfigMode:   res.ConfigMode,
		CoreConfig:   res.CoreConfig,
		RenderedHash: res.RenderedHash,
		Applied:      res.Applied,
		AppliedHash:  res.AppliedHash,
		ApplyError:   res.ApplyError,
		Node:         nodeDTO,
	})
}

func (s *Server) writeNodeConfigError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node not found")
	case errors.Is(err, clustersync.ErrCoreNotConfigured):
		writeError(w, http.StatusConflict, "core_not_configured", "node core is not configured")
	case errors.Is(err, clustersync.ErrConfigConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, clustersync.ErrConfigValidation),
		errors.Is(err, clustersync.ErrInvalidConfig),
		errors.Is(err, store.ErrInvalidInput),
		errors.Is(err, core.ErrInvalidTemplate),
		errors.Is(err, core.ErrInvalidRawConfig),
		errors.Is(err, core.ErrConfigTooLarge),
		errors.Is(err, core.ErrUnknownCoreType):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "node configuration operation failed")
	}
}

func (s *Server) routeNodesProbeAgent(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.checkProbeAgentRateLimit(w, ac.Admin.ID) {
		return
	}
	var req probeAgentRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if hasStrictControlChars(req.AgentAddr) {
		writeError(w, http.StatusBadRequest, "bad_request", "agent_addr contains control characters")
		return
	}
	canonAddr, err := validateAgentAddr(strings.TrimSpace(req.AgentAddr))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	res, err := s.nodes.ProbeAgent(r.Context(), canonAddr)
	if err != nil {
		if errors.Is(err, clustersync.ErrInvalidConfig) || errors.Is(err, store.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeError(w, http.StatusBadGateway, "agent_probe_failed", "failed to probe agent")
		return
	}
	if res.InstalledCores == nil {
		res.InstalledCores = []proto.InstalledCoreInfo{}
	}

	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, "node.probe_agent", "node", "", map[string]any{
		"agent_addr":    canonAddr,
		"agent_version": res.AgentVersion,
		"core_type":     res.CoreType,
		"hostname":      res.Hostname,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) routeNodeCoreSwitch(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	var req nodeCoreSwitchRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	targetCore, err := s.validateSwitchCoreType(req.CoreType)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	existing, err := s.store.GetNodeByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if reason, err := cluster.CheckNodeRoutingProfileCoreTypeConflict(r.Context(), s.store, existing.CoreType, targetCore, existing.ID); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	} else if reason != "" {
		writeError(w, http.StatusConflict, "conflict", reason)
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	switchCtx, cancelSwitch := detachedTimeoutContext(r.Context(), postCommitSyncTimeout)
	defer cancelSwitch()
	res, err := s.nodes.SwitchNodeCore(switchCtx, id, targetCore)
	if err != nil {
		s.effectiveLogger().Warn("node core switch failed",
			"node_id", id,
			"target_core", targetCore,
			"error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes),
		)
		s.writeCoreSwitchError(w, err)
		return
	}
	if targetCore == core.CoreTypeNone {
		s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv4)
		s.maybeResetMonitorTarget(existing.ID, existing.PublicIPv6)
	}

	postCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, "node.core.switch", "node", strconv.FormatInt(id, 10), map[string]any{
		"previous_core_type": res.PreviousCoreType,
		"core_type":          res.CoreType,
		"stopped_previous":   res.StoppedPrevious,
		"active":             res.Active,
	})
	s.publishNodeActionStatusIfNeeded(postCtx, id, nil)
	if s.mirrors != nil {
		s.mirrors.OnNodeChanged(postCtx, id)
	}

	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, buildNodeCoreSwitchResponse(s.effectiveCoreRegistry(), id, res))
}

func (s *Server) validateSwitchCoreType(raw string) (string, error) {
	targetCore := strings.ToLower(strings.TrimSpace(raw))
	if targetCore == "" {
		return "", errors.New("core_type is required")
	}
	if targetCore == core.CoreTypeNone {
		return core.CoreTypeNone, nil
	}
	reg := s.effectiveCoreRegistry()
	if _, ok := reg.Get(targetCore); !ok {
		return "", fmt.Errorf("unsupported core_type %q", targetCore)
	}
	return targetCore, nil
}

func (s *Server) writeCoreSwitchError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node not found")
	case errors.Is(err, store.ErrRoutingProfileCoreTypeConflict):
		writeError(w, http.StatusConflict, "conflict", "cannot change core_type while routing profiles are bound to this node")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "node conflict")
	case errors.Is(err, clustersync.ErrConfigConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, clustersync.ErrCoreUnavailable):
		writeError(w, http.StatusConflict, "core_unavailable", err.Error())
	case errors.Is(err, clustersync.ErrConfigValidation),
		errors.Is(err, clustersync.ErrInvalidConfig),
		errors.Is(err, store.ErrInvalidInput),
		errors.Is(err, core.ErrUnknownCoreType):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		msg := "failed to switch node core"
		var apiErr *proto.APIError
		if errors.As(err, &apiErr) {
			if detail := sanitizeReconcileDiagnosticText(apiErr.Message, 200); detail != "" {
				msg = "failed to switch node core: " + detail
			}
		}
		writeError(w, http.StatusBadGateway, "node_core_switch_failed", msg)
	}
}

func buildNodeCoreSwitchResponse(reg *core.Registry, nodeID int64, res *clustersync.CoreSwitchResult) NodeCoreSwitchResponse {
	installed := []proto.InstalledCoreInfo{}
	if res != nil && len(res.InstalledCores) > 0 {
		installed = res.InstalledCores
	}
	var nodeDTO NodeDTO
	if res != nil && res.Node != nil {
		nodeDTO = nodeToDTO(reg, *res.Node)
	}
	return NodeCoreSwitchResponse{
		OK:               true,
		NodeID:           nodeID,
		PreviousCoreType: res.PreviousCoreType,
		CoreType:         res.CoreType,
		StoppedPrevious:  res.StoppedPrevious,
		Active:           res.Active,
		CoreVersion:      res.CoreVersion,
		InstalledCores:   installed,
		Node:             nodeDTO,
	}
}

func parseOptionalBoolQuery(raw string) (bool, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" || trimmed == "false" {
		return false, nil
	}
	if trimmed == "true" {
		return true, nil
	}
	return false, fmt.Errorf("invalid boolean value %q", raw)
}

func validateOptionalCoreConfigJSON(raw *json.RawMessage) error {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(string(*raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(*raw, &obj); err != nil || obj == nil {
		return errors.New("core_config must be a JSON object")
	}
	return nil
}

func buildCoreSpecDTO(spec core.CoreSpec) CoreSpecDTO {
	dto := CoreSpecDTO{
		Type:           spec.Type,
		DisplayName:    spec.DisplayName,
		ConfigFormat:   spec.ConfigFormat,
		TemplateFormat: spec.TemplateFormat,
		Capabilities:   spec.Capabilities,
		DefaultConfig:  map[string]any{},
		Fields:         []CoreFieldMetadataDTO{},
	}

	switch spec.Type {
	case core.CoreTypeXray:
		populateXrayCoreSpec(&dto)
	case core.CoreTypeHAProxy:
		populateHAProxyCoreSpec(&dto)
	case core.CoreTypeSingbox:
		populateSingboxCoreSpec(&dto)
	}
	return dto
}

func populateXrayCoreSpec(dto *CoreSpecDTO) {
	dto.DefaultConfig = xrayDefaultConfigMap()
	dto.Fields = append(xrayCoreTransportAndRealityFields(), xrayCoreAdvancedFields()...)
}

func xrayDefaultConfigMap() map[string]any {
	return map[string]any{
		"client_transport":        topology.ClientTransportXHTTP,
		"primary_inbound_enabled": true,
		"transit_transport":       topology.TransitTransportXHTTP,
		"transit_security_mode":   topology.SecurityModeReality,
		"reality_mode":            topology.RealityModeSelfSteal,
		"cover_tls_port":          9443,
		"exit_sni_mux":            false,
		"direct_port":             topology.DefaultDirectPort,
		"transit_port":            topology.DefaultTransitPort,
		"client_fingerprint":      topology.DefaultFingerprint,
		"spider_x":                topology.DefaultSpiderX,
		"xhttp_path":              topology.DefaultXHTTPPath,
		"xhttp_mode":              topology.DefaultXHTTPMode,
		"x_padding_bytes":         topology.DefaultXPaddingBytes,
		"domain_strategy":         topology.DomainStrategyAsIs,
		"block_private_ips":       "auto",
		"transit_inbounds":        []any{},
	}
}

func xrayCoreTransportAndRealityFields() []CoreFieldMetadataDTO {
	return []CoreFieldMetadataDTO{
		{Name: "primary_inbound_enabled", Label: "Primary Client Inbound Enabled", Type: "boolean", Default: true},
		{
			Name: "client_transport", Label: "Client Transport", Type: "string", Default: topology.ClientTransportXHTTP,
			Options: []CoreFieldOptionDTO{
				{Value: topology.ClientTransportXHTTP, Label: "XHTTP"},
				{Value: topology.ClientTransportVision, Label: "VLESS Vision (TCP)"},
				{Value: topology.ClientTransportWS, Label: "WebSocket"},
				{Value: topology.ClientTransportGRPC, Label: "gRPC"},
				{Value: topology.ClientTransportHTTPUpgrade, Label: "HTTPUpgrade"},
			},
		},
		{
			Name: "transit_transport", Label: "Transit Transport", Type: "string", Default: topology.TransitTransportXHTTP,
			Options: []CoreFieldOptionDTO{
				{Value: topology.TransitTransportXHTTP, Label: "XHTTP"},
				{Value: topology.TransitTransportVision, Label: "VLESS Vision"},
				{Value: topology.TransitTransportWS, Label: "WebSocket"},
				{Value: topology.TransitTransportGRPC, Label: "gRPC"},
				{Value: topology.TransitTransportHTTPUpgrade, Label: "HTTPUpgrade"},
			},
		},
		{
			Name: "transit_security_mode", Label: "Transit Security Mode", Type: "string", Default: topology.SecurityModeReality,
			Options: []CoreFieldOptionDTO{
				{Value: topology.SecurityModeReality, Label: "REALITY"},
				{Value: topology.SecurityModeTLS, Label: "TLS"},
				{Value: topology.SecurityModeNone, Label: "Plaintext (Loopback / Reverse Proxy)"},
			},
		},
		{
			Name: "reality_mode", Label: "REALITY Mode", Type: "string", Default: topology.RealityModeSelfSteal,
			Options: []CoreFieldOptionDTO{
				{Value: topology.RealityModeSelfSteal, Label: "Self-steal"},
				{Value: topology.RealityModeExternal, Label: "External"},
			},
		},
		{Name: "reality_sni", Label: "REALITY SNI", Type: "string"},
		{Name: "reality_dest", Label: "REALITY Dest", Type: "string"},
		{Name: "cover_tls_port", Label: "Cover TLS Port", Type: "integer", Default: 9443},
		{Name: "exit_sni_mux", Label: "Behind SNI Mux", Type: "boolean", Default: false},
		{Name: "direct_port", Label: "Direct Port", Type: "integer", Default: topology.DefaultDirectPort},
		{Name: "transit_port", Label: "Transit Port", Type: "integer", Default: topology.DefaultTransitPort},
		{Name: "short_ids", Label: "Additional Short IDs", Type: "string_array"},
	}
}

func xrayCoreAdvancedFields() []CoreFieldMetadataDTO {
	return []CoreFieldMetadataDTO{
		{
			Name: "client_fingerprint", Label: "uTLS Fingerprint", Type: "string", Default: topology.DefaultFingerprint,
			Options: []CoreFieldOptionDTO{
				{Value: "firefox", Label: "Firefox"},
				{Value: "chrome", Label: "Chrome"},
				{Value: "safari", Label: "Safari"},
				{Value: "ios", Label: "iOS"},
				{Value: "android", Label: "Android"},
				{Value: "edge", Label: "Edge"},
				{Value: "random", Label: "Random"},
				{Value: "randomized", Label: "Randomized"},
			},
		},
		{Name: "spider_x", Label: "SpiderX Path", Type: "string", Default: topology.DefaultSpiderX},
		{Name: "xhttp_path", Label: "XHTTP Path", Type: "string", Default: topology.DefaultXHTTPPath},
		{
			Name: "xhttp_mode", Label: "XHTTP Mode", Type: "string", Default: topology.DefaultXHTTPMode,
			Options: []CoreFieldOptionDTO{
				{Value: "auto", Label: "auto"},
				{Value: "packet-up", Label: "packet-up"},
				{Value: "stream-up", Label: "stream-up"},
				{Value: "stream-one", Label: "stream-one"},
			},
		},
		{Name: "x_padding_bytes", Label: "XHTTP Padding Bytes", Type: "string", Default: topology.DefaultXPaddingBytes},
		{
			Name: "domain_strategy", Label: "Routing Domain Strategy", Type: "string", Default: topology.DomainStrategyAsIs,
			Options: []CoreFieldOptionDTO{
				{Value: topology.DomainStrategyAsIs, Label: "AsIs"},
				{Value: topology.DomainStrategyIPIfNonMatch, Label: "IPIfNonMatch"},
				{Value: topology.DomainStrategyIPOnDemand, Label: "IPOnDemand"},
			},
		},
		{
			Name: "block_private_ips", Label: "Block Private IPs", Type: "string", Default: "auto",
			Options: []CoreFieldOptionDTO{
				{Value: "auto", Label: "Auto"},
				{Value: "true", Label: "Enabled"},
				{Value: "false", Label: "Disabled"},
			},
		},
		{Name: "ws_path", Label: "WebSocket Path", Type: "string", Default: topology.DefaultWSPath},
		{Name: "ws_host", Label: "WebSocket Host", Type: "string"},
		{Name: "grpc_service_name", Label: "gRPC Service Name", Type: "string", Default: topology.DefaultGRPCServiceName},
		{Name: "httpupgrade_path", Label: "HTTPUpgrade Path", Type: "string", Default: topology.DefaultHTTPUpgradePath},
		{Name: "httpupgrade_host", Label: "HTTPUpgrade Host", Type: "string"},
		{Name: "transit_sni", Label: "Transit TLS SNI", Type: "string"},
		{Name: "transit_alpn", Label: "Transit TLS ALPN", Type: "string_array"},
		{Name: "transit_tls_cert_source", Label: "Transit TLS Certificate Source", Type: "string", Default: topology.TLSCertSourceCustom},
		{Name: "transit_tls_acme_challenge", Label: "Transit TLS ACME Challenge", Type: "string"},
		{Name: "transit_tls_cert_file", Label: "Transit TLS Certificate File", Type: "string"},
		{Name: "transit_tls_key_file", Label: "Transit TLS Key File", Type: "string"},
		{Name: "transit_none_listen_addr", Label: "Transit Plaintext Loopback Bind", Type: "string", Default: topology.DefaultNoneListenAddr},
		{Name: "transit_cdn_host", Label: "Transit CDN Endpoint Host", Type: "string"},
		{Name: "transit_cdn_port", Label: "Transit CDN Endpoint Port", Type: "integer"},
		{Name: "transit_xhttp_path", Label: "Transit XHTTP Path", Type: "string"},
		{Name: "transit_xhttp_mode", Label: "Transit XHTTP Mode", Type: "string"},
		{Name: "transit_xhttp_host", Label: "Transit XHTTP Host", Type: "string"},
		{Name: "transit_ws_path", Label: "Transit WebSocket Path", Type: "string"},
		{Name: "transit_ws_host", Label: "Transit WebSocket Host", Type: "string"},
		{Name: "transit_grpc_service_name", Label: "Transit gRPC Service Name", Type: "string"},
		{Name: "transit_httpupgrade_path", Label: "Transit HTTPUpgrade Path", Type: "string"},
		{Name: "transit_httpupgrade_host", Label: "Transit HTTPUpgrade Host", Type: "string"},
		{Name: "xmux", Label: "Client XHTTP XMux", Type: "object"},
		{Name: "transit_xmux", Label: "Transit XHTTP XMux", Type: "object"},
		{Name: "sockopt", Label: "Socket Options", Type: "object"},
		{Name: "sniffing", Label: "Inbound Sniffing", Type: "object"},
		{Name: "client_inbounds", Label: "Additional Client Inbounds", Type: "array"},
		{Name: "transit_inbounds", Label: "Additional Transit Inbounds", Type: "array"},
	}
}

func populateHAProxyCoreSpec(dto *CoreSpecDTO) {
	defCfg := driverhaproxy.HAProxyCoreConfig{}
	dto.DefaultConfig = map[string]any{
		"bind_ipv4":           defCfg.EffectiveBindIPv4(),
		"bind_ipv6":           defCfg.EffectiveBindIPv6(),
		"default_listen_port": defCfg.EffectiveDefaultListenPort(),
		"sni_routing_mode":    defCfg.EffectiveSNIRoutingMode(),
		"send_proxy_v2":       defCfg.EffectiveSendProxyV2(),
		"tcpka":               defCfg.EffectiveTCPKA(),
		"splice_auto":         defCfg.EffectiveSpliceAuto(),
		"dontlognull":         defCfg.EffectiveDontLogNull(),
		"tcplog":              defCfg.EffectiveTCPLog(),
		"maxconn":             defCfg.EffectiveMaxConn(),
		"timeout_connect_ms":  defCfg.EffectiveTimeoutConnectMS(),
		"timeout_client_sec":  300,
		"timeout_server_sec":  300,
		"timeout_tunnel_sec":  3600,
	}
	dto.Fields = []CoreFieldMetadataDTO{
		{Name: "bind_ipv4", Label: "Bind IPv4", Type: "boolean", Default: defCfg.EffectiveBindIPv4()},
		{Name: "bind_ipv6", Label: "Bind IPv6", Type: "boolean", Default: defCfg.EffectiveBindIPv6()},
		{Name: "default_listen_port", Label: "Default Listen Port", Type: "integer", Default: defCfg.EffectiveDefaultListenPort()},
		{
			Name: "sni_routing_mode", Label: "SNI Routing Mode", Type: "string", Default: defCfg.EffectiveSNIRoutingMode(),
			Options: []CoreFieldOptionDTO{
				{Value: driverhaproxy.SNIRoutingAuto, Label: "Auto"},
				{Value: driverhaproxy.SNIRoutingAlways, Label: "Always"},
				{Value: driverhaproxy.SNIRoutingOff, Label: "Off"},
			},
		},
		{Name: "send_proxy_v2", Label: "Send PROXY Protocol v2", Type: "boolean", Default: defCfg.EffectiveSendProxyV2()},
		{Name: "tcpka", Label: "TCP Keepalive (tcpka)", Type: "boolean", Default: defCfg.EffectiveTCPKA()},
		{Name: "splice_auto", Label: "Kernel Splice (splice-auto)", Type: "boolean", Default: defCfg.EffectiveSpliceAuto()},
		{Name: "dontlognull", Label: "Skip Empty Probe Logs", Type: "boolean", Default: defCfg.EffectiveDontLogNull()},
		{Name: "tcplog", Label: "Enable TCP Logging", Type: "boolean", Default: defCfg.EffectiveTCPLog()},
		{Name: "maxconn", Label: "Max Connections", Type: "integer", Default: defCfg.EffectiveMaxConn()},
		{Name: "timeout_connect_ms", Label: "Connect Timeout (ms)", Type: "integer", Default: defCfg.EffectiveTimeoutConnectMS()},
		{Name: "timeout_client_sec", Label: "Client Timeout (s)", Type: "integer", Default: 300},
		{Name: "timeout_server_sec", Label: "Server Timeout (s)", Type: "integer", Default: 300},
		{Name: "timeout_tunnel_sec", Label: "Tunnel Timeout (s)", Type: "integer", Default: 3600},
	}
}

func populateSingboxCoreSpec(dto *CoreSpecDTO) {
	dto.DefaultConfig = map[string]any{
		"log_level":                 driversingbox.SingboxDefaultLogLevel,
		"transit_port":              topology.DefaultTransitPort,
		"transit_transport":         topology.TransitTransportVision,
		"transit_ws_path":           driversingbox.SingboxDefaultTransitWSPath,
		"transit_grpc_service_name": driversingbox.SingboxDefaultTransitGRPC,
		"reality_mode":              topology.RealityModeSelfSteal,
		"domain_strategy":           driversingbox.SingboxDomainStrategyAuto,
		"block_private_ips":         "auto",
		"sniff":                     true,
		"urltest_interval":          driversingbox.SingboxDefaultURLTestInterval,
		"urltest_tolerance":         driversingbox.SingboxDefaultURLTestTolerance,
		"client_inbounds":           []any{},
		"transit_inbounds":          []any{},
	}
	dto.Fields = []CoreFieldMetadataDTO{
		{
			Name: "log_level", Label: "Log Level", Type: "string", Default: driversingbox.SingboxDefaultLogLevel,
			Options: []CoreFieldOptionDTO{
				{Value: "trace", Label: "trace"},
				{Value: "debug", Label: "debug"},
				{Value: "info", Label: "info"},
				{Value: "warn", Label: "warn"},
				{Value: "error", Label: "error"},
				{Value: "fatal", Label: "fatal"},
				{Value: "panic", Label: "panic"},
			},
		},
		{Name: "transit_port", Label: "Transit Port", Type: "integer", Default: topology.DefaultTransitPort},
		{
			Name: "transit_transport", Label: "Transit Transport", Type: "string", Default: topology.TransitTransportVision,
			Options: []CoreFieldOptionDTO{
				{Value: topology.TransitTransportVision, Label: "VLESS Vision"},
				{Value: topology.TransitTransportWS, Label: "WebSocket"},
				{Value: topology.TransitTransportGRPC, Label: "gRPC"},
			},
		},
		{Name: "transit_ws_path", Label: "Transit WebSocket Path", Type: "string", Default: driversingbox.SingboxDefaultTransitWSPath},
		{Name: "transit_grpc_service_name", Label: "Transit gRPC Service Name", Type: "string", Default: driversingbox.SingboxDefaultTransitGRPC},
		{
			Name: "reality_mode", Label: "REALITY Mode", Type: "string", Default: topology.RealityModeSelfSteal,
			Options: []CoreFieldOptionDTO{
				{Value: topology.RealityModeSelfSteal, Label: "Self-steal"},
				{Value: topology.RealityModeExternal, Label: "External"},
			},
		},
		{Name: "reality_sni", Label: "REALITY SNI", Type: "string"},
		{Name: "reality_dest", Label: "REALITY Dest", Type: "string"},
		{Name: "cover_tls_port", Label: "Cover TLS Port", Type: "integer"},
		{
			Name: "domain_strategy", Label: "Routing Domain Strategy", Type: "string", Default: driversingbox.SingboxDomainStrategyAuto,
			Options: []CoreFieldOptionDTO{
				{Value: driversingbox.SingboxDomainStrategyAuto, Label: "auto"},
				{Value: driversingbox.SingboxDomainStrategyPreferV4, Label: "prefer_ipv4"},
				{Value: driversingbox.SingboxDomainStrategyPreferV6, Label: "prefer_ipv6"},
				{Value: driversingbox.SingboxDomainStrategyIPv4Only, Label: "ipv4_only"},
				{Value: driversingbox.SingboxDomainStrategyIPv6Only, Label: "ipv6_only"},
			},
		},
		{
			Name: "block_private_ips", Label: "Block Private IPs", Type: "string", Default: "auto",
			Options: []CoreFieldOptionDTO{
				{Value: "auto", Label: "Auto"},
				{Value: "true", Label: "Enabled"},
				{Value: "false", Label: "Disabled"},
			},
		},
		{Name: "sniff", Label: "Sniff Connections", Type: "boolean", Default: true},
		{Name: "urltest_interval", Label: "URLTest Probe Interval", Type: "string", Default: driversingbox.SingboxDefaultURLTestInterval},
		{Name: "urltest_tolerance", Label: "URLTest Tolerance (ms)", Type: "integer", Default: driversingbox.SingboxDefaultURLTestTolerance},
		{Name: "client_inbounds", Label: "Client Inbounds", Type: "array"},
		{Name: "transit_inbounds", Label: "Transit Inbounds", Type: "array"},
	}
}
