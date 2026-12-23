package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// RoutingProfileDTO represents a reusable Xray L7 or HAProxy L4 routing profile.
type RoutingProfileDTO struct {
	ID          int64                        `json:"id"`
	Name        string                       `json:"name"`
	CoreType    string                       `json:"core_type"`
	Description string                       `json:"description"`
	Rules       []topology.RoutingRuleConfig `json:"rules"`
	Enabled     bool                         `json:"enabled"`
	BoundNodes  int                          `json:"bound_nodes"`
	CreatedAt   time.Time                    `json:"created_at"`
	UpdatedAt   time.Time                    `json:"updated_at"`
}

type routingProfileCreateReq struct {
	Name        string                       `json:"name"`
	CoreType    string                       `json:"core_type"`
	Description string                       `json:"description"`
	Rules       []topology.RoutingRuleConfig `json:"rules"`
	Enabled     *bool                        `json:"enabled"`
}

type routingProfilePatchReq struct {
	Name        *string                       `json:"name"`
	CoreType    *string                       `json:"core_type"`
	Description *string                       `json:"description"`
	Rules       *[]topology.RoutingRuleConfig `json:"rules"`
	Enabled     *bool                         `json:"enabled"`
}

// NodeRoutingProfileBindingDTO binds a routing profile to a node with priority ordering.
type NodeRoutingProfileBindingDTO struct {
	ProfileID int64 `json:"profile_id"`
	Priority  int   `json:"priority"`
}

type replaceNodeRoutingProfilesReq struct {
	Bindings []NodeRoutingProfileBindingDTO `json:"bindings"`
}

func toRoutingProfileDTO(p store.RoutingProfile) (RoutingProfileDTO, error) {
	var rules []topology.RoutingRuleConfig
	if p.RulesJSON != "" && p.RulesJSON != "[]" {
		if err := json.Unmarshal([]byte(p.RulesJSON), &rules); err != nil {
			return RoutingProfileDTO{}, err
		}
	}
	if rules == nil {
		rules = []topology.RoutingRuleConfig{}
	}
	return RoutingProfileDTO{
		ID:          p.ID,
		Name:        p.Name,
		CoreType:    p.CoreType,
		Description: p.Description,
		Rules:       rules,
		Enabled:     p.Enabled,
		BoundNodes:  p.BoundNodes,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}, nil
}

func (s *Server) notifyRoutingTopologyChanged() {
	s.publishClusterPendingUpdated()
}

func routingProfileGatewayIDs(cfg *topology.RoutingProfileConfig) []int64 {
	if cfg.CoreType != topology.RoutingCoreTypeXray {
		return nil
	}
	var ids []int64
	for _, rule := range cfg.Rules {
		if rule.Action == topology.RoutingActionGateway && rule.GatewayID > 0 {
			ids = append(ids, rule.GatewayID)
		}
	}
	return ids
}

func (s *Server) validateAndMarshalRoutingProfile(r *http.Request, cfg *topology.RoutingProfileConfig) (string, error) {
	if err := topology.ValidateRoutingProfile(cfg); err != nil {
		return "", err
	}
	if err := s.validateRoutingProfileGateways(r, cfg); err != nil {
		return "", err
	}
	rulesBytes, err := json.Marshal(nonNilRules(cfg.Rules))
	if err != nil {
		return "", errors.New("invalid rules")
	}
	return string(rulesBytes), nil
}

func (s *Server) routeRoutingProfiles(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListRoutingProfiles(r.Context())
		if err != nil {
			writeStoreError(w, err, "routing profile not found", "routing profile already exists")
			return
		}
		out := make([]RoutingProfileDTO, len(items))
		for i, p := range items {
			dto, err := toRoutingProfileDTO(p)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "corrupt routing profile rules")
				return
			}
			out[i] = dto
		}
		writeList(w, out)
	case http.MethodPost:
		s.handleCreateRoutingProfile(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleCreateRoutingProfile(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req routingProfileCreateReq
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cfg := topology.RoutingProfileConfig{
		Name:        req.Name,
		CoreType:    req.CoreType,
		Description: req.Description,
		Rules:       req.Rules,
		Enabled:     enabled,
	}
	rulesJSON, err := s.validateAndMarshalRoutingProfile(r, &cfg)
	if err != nil {
		if errors.Is(err, errRoutingGatewayNotFound) || errors.Is(err, errRoutingValidation) {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		if err := topology.ValidateRoutingProfile(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeStoreError(w, err, "referenced external gateway not found", "routing profile conflict")
		return
	}
	row := &store.RoutingProfile{
		Name:        cfg.Name,
		CoreType:    cfg.CoreType,
		Description: cfg.Description,
		RulesJSON:   rulesJSON,
		Enabled:     cfg.Enabled,
	}
	if err := s.store.CreateRoutingProfile(r.Context(), row); err != nil {
		writeStoreError(w, err, "routing profile not found", "routing profile name already exists")
		return
	}
	dto, err := toRoutingProfileDTO(*row)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "corrupt routing profile rules")
		return
	}
	s.recordRoutingAudit(r, ac, "routing_profile.created", row.ID, map[string]any{"name": row.Name, "core_type": row.CoreType})
	s.notifyRoutingTopologyChanged()
	writeJSON(w, http.StatusCreated, dto)
}

func (s *Server) routeRoutingProfileByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid routing profile id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		p, err := s.store.GetRoutingProfileByID(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, "routing profile not found", "routing profile conflict")
			return
		}
		dto, err := toRoutingProfileDTO(*p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "corrupt routing profile rules")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPatch:
		s.handleRoutingProfilePatch(w, r, ac, id)
	case http.MethodDelete:
		if err := s.store.DeleteRoutingProfile(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrConflict) {
				writeError(w, http.StatusConflict, "conflict", "routing profile is bound to one or more nodes")
				return
			}
			writeStoreError(w, err, "routing profile not found", "routing profile conflict")
			return
		}
		s.recordRoutingAudit(r, ac, "routing_profile.deleted", id, nil)
		s.notifyRoutingTopologyChanged()
		w.WriteHeader(http.StatusNoContent)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func applyRoutingProfilePatchReq(cfg *topology.RoutingProfileConfig, req routingProfilePatchReq) {
	if req.Name != nil {
		cfg.Name = *req.Name
	}
	if req.CoreType != nil {
		cfg.CoreType = *req.CoreType
	}
	if req.Description != nil {
		cfg.Description = *req.Description
	}
	if req.Rules != nil {
		cfg.Rules = *req.Rules
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
}

func (s *Server) handleRoutingProfilePatch(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req routingProfilePatchReq
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	errCorrupt := errors.New("corrupt routing profile rules")
	var errValidation error
	updated, err := s.store.UpdateRoutingProfileLocked(r.Context(), id, func(existing *store.RoutingProfile) ([]int64, error) {
		var rules []topology.RoutingRuleConfig
		if existing.RulesJSON != "" && existing.RulesJSON != "[]" {
			if err := json.Unmarshal([]byte(existing.RulesJSON), &rules); err != nil {
				return nil, errCorrupt
			}
		}
		cfg := topology.RoutingProfileConfig{
			ID:          existing.ID,
			Name:        existing.Name,
			CoreType:    existing.CoreType,
			Description: existing.Description,
			Rules:       rules,
			Enabled:     existing.Enabled,
		}
		applyRoutingProfilePatchReq(&cfg, req)
		if err := topology.ValidateRoutingProfile(&cfg); err != nil {
			errValidation = err
			return nil, err
		}
		rulesBytes, err := json.Marshal(nonNilRules(cfg.Rules))
		if err != nil {
			errValidation = errors.New("invalid rules")
			return nil, errValidation
		}
		existing.Name = cfg.Name
		existing.CoreType = cfg.CoreType
		existing.Description = cfg.Description
		existing.RulesJSON = string(rulesBytes)
		existing.Enabled = cfg.Enabled
		return routingProfileGatewayIDs(&cfg), nil
	})
	if err != nil {
		if errors.Is(err, errCorrupt) {
			writeError(w, http.StatusInternalServerError, "internal_error", errCorrupt.Error())
			return
		}
		if errValidation != nil && errors.Is(err, errValidation) {
			writeError(w, http.StatusBadRequest, "bad_request", errValidation.Error())
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeStoreError(w, err, "routing profile or referenced gateway not found", "routing profile conflict")
			return
		}
		writeStoreError(w, err, "routing profile not found", "routing profile conflict")
		return
	}
	dto, err := toRoutingProfileDTO(*updated)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", errCorrupt.Error())
		return
	}
	s.recordRoutingAudit(r, ac, "routing_profile.updated", updated.ID, map[string]any{"name": updated.Name, "core_type": updated.CoreType})
	s.notifyRoutingTopologyChanged()
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) routeNodeRoutingProfiles(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	nodeID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if _, err := s.store.GetNodeByID(r.Context(), nodeID); err != nil {
		writeStoreError(w, err, "node not found", "node conflict")
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, err := s.store.ListNodeRoutingProfiles(r.Context(), nodeID)
		if err != nil {
			writeStoreError(w, err, "node not found", "node conflict")
			return
		}
		items := make([]NodeRoutingProfileBindingDTO, len(rows))
		for i, row := range rows {
			items[i] = NodeRoutingProfileBindingDTO{
				ProfileID: row.ProfileID,
				Priority:  row.Priority,
			}
		}
		writeList(w, items)
	case http.MethodPut:
		var req replaceNodeRoutingProfilesReq
		if err := decodeStrictJSON(w, r, &req, false); err != nil {
			handleDecodeError(w, err)
			return
		}
		bindings := make([]store.NodeRoutingProfile, len(req.Bindings))
		for i, b := range req.Bindings {
			bindings[i] = store.NodeRoutingProfile{
				NodeID:    nodeID,
				ProfileID: b.ProfileID,
				Priority:  b.Priority,
			}
		}
		if err := s.store.ReplaceNodeRoutingProfiles(r.Context(), nodeID, bindings); err != nil {
			writeStoreError(w, err, "routing profile not found", "routing profile conflict")
			return
		}
		s.recordRoutingAudit(r, ac, "node.routing_profiles.updated", nodeID, map[string]any{"count": len(bindings)})
		s.notifyRoutingTopologyChanged()
		writeList(w, nonNilBindings(req.Bindings))
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

var (
	errRoutingValidation      = errors.New("invalid routing profile")
	errRoutingGatewayNotFound = errors.New("referenced external gateway not found")
)

func (s *Server) validateRoutingProfileGateways(r *http.Request, cfg *topology.RoutingProfileConfig) error {
	for _, gwID := range routingProfileGatewayIDs(cfg) {
		if _, err := s.store.GetExternalGatewayByID(r.Context(), gwID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errRoutingGatewayNotFound
			}
			return err
		}
	}
	return nil
}

func (s *Server) recordRoutingAudit(r *http.Request, ac *auth.AuthContext, action string, targetID int64, meta map[string]any) {
	if s == nil || s.auth == nil {
		return
	}
	actor := "system"
	if ac != nil {
		if ac.IsPAT {
			actor = "pat:" + ac.APITokenPrefix
		} else {
			actor = ac.Admin.Username
		}
	}
	targetKind := "routing_profile"
	if strings.HasPrefix(action, "node.") {
		targetKind = "node"
	}
	_ = s.auth.Audit().Record(r.Context(), actor, action, targetKind, strconv.FormatInt(targetID, 10), meta)
}

func nonNilRules(in []topology.RoutingRuleConfig) []topology.RoutingRuleConfig {
	if in == nil {
		return []topology.RoutingRuleConfig{}
	}
	return in
}

func nonNilBindings(in []NodeRoutingProfileBindingDTO) []NodeRoutingProfileBindingDTO {
	if in == nil {
		return []NodeRoutingProfileBindingDTO{}
	}
	return in
}
