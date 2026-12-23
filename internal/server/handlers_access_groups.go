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
)

// AccessGroupDTO represents a reusable subscription access group (squad).
type AccessGroupDTO struct {
	ID                       int64     `json:"id"`
	Name                     string    `json:"name"`
	Description              string    `json:"description"`
	DefaultTrafficLimitBytes int64     `json:"default_traffic_limit_bytes"`
	DefaultResetStrategy     string    `json:"default_reset_strategy"`
	ChainIDs                 []int64   `json:"chain_ids"`
	SubscriptionCount        int       `json:"subscription_count"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

type createAccessGroupRequest struct {
	Name                     string   `json:"name"`
	Description              *string  `json:"description,omitempty"`
	DefaultTrafficLimitBytes *int64   `json:"default_traffic_limit_bytes,omitempty"`
	DefaultResetStrategy     *string  `json:"default_reset_strategy,omitempty"`
	ChainIDs                 *[]int64 `json:"chain_ids,omitempty"`
}

type patchAccessGroupRequest struct {
	Name                     *string  `json:"name,omitempty"`
	Description              *string  `json:"description,omitempty"`
	DefaultTrafficLimitBytes *int64   `json:"default_traffic_limit_bytes,omitempty"`
	DefaultResetStrategy     *string  `json:"default_reset_strategy,omitempty"`
	ChainIDs                 *[]int64 `json:"chain_ids,omitempty"`
}

func accessGroupToDTO(g store.AccessGroup) AccessGroupDTO {
	chainIDs := g.ChainIDs
	if chainIDs == nil {
		chainIDs = []int64{}
	}
	return AccessGroupDTO{
		ID:                       g.ID,
		Name:                     g.Name,
		Description:              g.Description,
		DefaultTrafficLimitBytes: g.DefaultTrafficLimitBytes,
		DefaultResetStrategy:     g.DefaultResetStrategy,
		ChainIDs:                 chainIDs,
		SubscriptionCount:        g.SubscriptionCount,
		CreatedAt:                g.CreatedAt,
		UpdatedAt:                g.UpdatedAt,
	}
}

func (s *Server) routeAccessGroups(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListAccessGroups(w, r)
	case http.MethodPost:
		s.handleCreateAccessGroup(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) routeAccessGroupByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid access group id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetAccessGroup(w, r, id)
	case http.MethodPatch:
		s.handleUpdateAccessGroup(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteAccessGroup(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handleListAccessGroups(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAccessGroups(r.Context())
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "failed to list access groups", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load access groups")
		return
	}
	out := make([]AccessGroupDTO, 0, len(items))
	for _, g := range items {
		out = append(out, accessGroupToDTO(g))
	}
	writeList(w, out)
}

func (s *Server) handleGetAccessGroup(w http.ResponseWriter, r *http.Request, id int64) {
	g, err := s.store.GetAccessGroupByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "access group not found", "")
		return
	}
	writeJSON(w, http.StatusOK, accessGroupToDTO(*g))
}

func (s *Server) handleCreateAccessGroup(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if requireJSONContentType(w, r) {
		return
	}
	var req createAccessGroupRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	g, err := s.buildAccessGroupFromCreate(r.Context(), &req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.CreateAccessGroup(r.Context(), g); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "conflict", "access group name already exists")
			return
		}
		if errors.Is(err, store.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid access group input")
			return
		}
		s.effectiveLogger().ErrorContext(r.Context(), "failed to create access group", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create access group")
		return
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "access_group.create", "access_group", strconv.FormatInt(g.ID, 10), map[string]any{
		"name":      g.Name,
		"chain_ids": g.ChainIDs,
	})
	writeJSON(w, http.StatusCreated, accessGroupToDTO(*g))
}

func (s *Server) buildAccessGroupFromCreate(ctx context.Context, body *createAccessGroupRequest) (*store.AccessGroup, error) {
	name, err := validateSafeName(body.Name, 64, "name")
	if err != nil {
		return nil, err
	}
	var desc string
	if body.Description != nil {
		desc, err = validateOptionalText(*body.Description, 512, "description")
		if err != nil {
			return nil, err
		}
	}
	var limitBytes int64
	if body.DefaultTrafficLimitBytes != nil {
		if *body.DefaultTrafficLimitBytes < 0 {
			return nil, errors.New("default_traffic_limit_bytes must be >= 0")
		}
		limitBytes = *body.DefaultTrafficLimitBytes
	}
	strategy := "none"
	if body.DefaultResetStrategy != nil && strings.TrimSpace(*body.DefaultResetStrategy) != "" {
		strategy = strings.TrimSpace(*body.DefaultResetStrategy)
		if !isValidTrafficResetStrategy(strategy) {
			return nil, errors.New("invalid default_reset_strategy")
		}
	}
	var chainIDs []int64
	if body.ChainIDs != nil {
		chainIDs, _, err = s.validateExplicitChainIDs(ctx, *body.ChainIDs)
		if err != nil {
			return nil, err
		}
	}
	return &store.AccessGroup{
		Name:                     name,
		Description:              desc,
		DefaultTrafficLimitBytes: limitBytes,
		DefaultResetStrategy:     strategy,
		ChainIDs:                 chainIDs,
	}, nil
}

func (s *Server) handleUpdateAccessGroup(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if requireJSONContentType(w, r) {
		return
	}
	var req patchAccessGroupRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	g, err := s.store.GetAccessGroupByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "access group not found", "")
		return
	}
	if err := s.applyAccessGroupPatch(r.Context(), g, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateAccessGroup(r.Context(), g); err != nil {
		writeStoreError(w, err, "access group not found", "access group name already exists")
		return
	}
	if tokens, tokErr := s.store.ListSubscriptionTokensByAccessGroupID(r.Context(), g.ID); tokErr == nil {
		for _, tok := range tokens {
			s.invalidateMirrorTokenCache(tok)
		}
	} else {
		s.effectiveLogger().WarnContext(r.Context(), "failed to list access group member tokens for mirror cache invalidation", "group_id", g.ID, "error", tokErr)
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "access_group.update", "access_group", strconv.FormatInt(g.ID, 10), map[string]any{
		"name":      g.Name,
		"chain_ids": g.ChainIDs,
	})
	writeJSON(w, http.StatusOK, accessGroupToDTO(*g))
}

func (s *Server) applyAccessGroupPatch(ctx context.Context, g *store.AccessGroup, body *patchAccessGroupRequest) error {
	if body.Name != nil {
		name, err := validateSafeName(*body.Name, 64, "name")
		if err != nil {
			return err
		}
		g.Name = name
	}
	if body.Description != nil {
		desc, err := validateOptionalText(*body.Description, 512, "description")
		if err != nil {
			return err
		}
		g.Description = desc
	}
	if body.DefaultTrafficLimitBytes != nil {
		if *body.DefaultTrafficLimitBytes < 0 {
			return errors.New("default_traffic_limit_bytes must be >= 0")
		}
		g.DefaultTrafficLimitBytes = *body.DefaultTrafficLimitBytes
	}
	if body.DefaultResetStrategy != nil {
		strategy := strings.TrimSpace(*body.DefaultResetStrategy)
		if !isValidTrafficResetStrategy(strategy) {
			return errors.New("invalid default_reset_strategy")
		}
		g.DefaultResetStrategy = strategy
	}
	if body.ChainIDs != nil {
		ids, _, err := s.validateExplicitChainIDs(ctx, *body.ChainIDs)
		if err != nil {
			return err
		}
		g.ChainIDs = ids
	}
	return nil
}

func (s *Server) handleDeleteAccessGroup(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	existing, err := s.store.GetAccessGroupByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "access group not found", "")
		return
	}
	if existing.SubscriptionCount > 0 {
		writeError(w, http.StatusConflict, "conflict", "access group is still assigned to subscriptions")
		return
	}
	if err := s.store.DeleteAccessGroup(r.Context(), id); err != nil {
		writeStoreError(w, err, "access group not found", "access group is still assigned to subscriptions")
		return
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "access_group.delete", "access_group", strconv.FormatInt(id, 10), map[string]any{
		"name": existing.Name,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) validateSubscriptionAccessGroupID(ctx context.Context, groupID *int64) (*store.AccessGroup, error) {
	if groupID == nil {
		return nil, nil
	}
	if *groupID <= 0 {
		return nil, errors.New("access_group_id must be a positive integer")
	}
	ag, err := s.store.GetAccessGroupByID(ctx, *groupID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("access group not found")
		}
		return nil, err
	}
	return ag, nil
}
