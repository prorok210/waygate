package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/prorok210/waygate/internal/auth"
)

type createAPITokenRequest struct {
	Name          string     `json:"name"`
	Role          string     `json:"role,omitempty"`
	Scopes        []string   `json:"scopes"`
	AllowedCIDRs  []string   `json:"allowed_cidrs,omitempty"`
	ExpiresInDays *int       `json:"expires_in_days,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
}

func (s *Server) routeAPITokens(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.auth.ListAPITokens(r.Context(), 0)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		writeList(w, items)
	case http.MethodPost:
		s.handleCreateAPIToken(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleCreateAPIToken(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if requireJSONContentType(w, r) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	var req createAPITokenRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if req.ExpiresAt != nil && req.ExpiresInDays != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "specify either expires_in_days or expires_at, not both")
		return
	}
	expiresAt := req.ExpiresAt
	if req.ExpiresInDays != nil {
		days := *req.ExpiresInDays
		if days < 1 || days > auth.MaxAPITokenLifetimeDays {
			writeError(w, http.StatusBadRequest, "bad_request", "expires_in_days must be between 1 and 365")
			return
		}
		exp := s.now().Add(time.Duration(days) * 24 * time.Hour).UTC()
		expiresAt = &exp
	}

	role := req.Role
	if role != "" {
		validatedRole, err := auth.ValidateAdminRole(role)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		if !auth.RoleAtLeast(ac.Admin.Role, validatedRole) {
			writeError(w, http.StatusForbidden, "forbidden", "token role cannot exceed creator role")
			return
		}
		role = validatedRole
	}

	rawToken, info, err := s.auth.CreateAPIToken(r.Context(), auth.CreateAPITokenParams{
		AdminID:      ac.Admin.ID,
		Actor:        ac.Admin.Username,
		Name:         req.Name,
		Role:         role,
		Scopes:       req.Scopes,
		AllowedCIDRs: req.AllowedCIDRs,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		if errors.Is(err, auth.ErrInvalidAPITokenInput) {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to create API token")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, CreateAPITokenResponse{
		Token:    rawToken,
		APIToken: *info,
	})
}

func (s *Server) routeAPITokenByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid api token id")
		return
	}
	if err := s.auth.RevokeAPIToken(r.Context(), id, 0, ac.Admin.Username); err != nil {
		writeStoreError(w, err, "API token not found", "")
		return
	}
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}
