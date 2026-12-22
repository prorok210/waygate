package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

type createAdminRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type patchAdminRoleRequest struct {
	Role string `json:"role"`
}

type resetAdminPasswordRequest struct {
	NewPassword     string `json:"new_password"`
	CurrentPassword string `json:"current_password"`
	TOTPCode        string `json:"totp_code"`
}

func (s *Server) routeAdmins(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		admins, err := s.store.ListAdmins(r.Context())
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		items := make([]AdminDTO, 0, len(admins))
		for _, a := range admins {
			items = append(items, adminToDTO(a))
		}
		writeList(w, items)
	case http.MethodPost:
		s.handleCreateAdmin(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleCreateAdmin(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if requireJSONContentType(w, r) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	var req createAdminRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	created, err := s.auth.CreateAdminWithActorAndRole(r.Context(), ac.Admin.Username, req.Username, req.Password, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidUsername):
			writeError(w, http.StatusBadRequest, "bad_request", "invalid admin username")
		case errors.Is(err, auth.ErrInvalidRole):
			writeError(w, http.StatusBadRequest, "bad_request", "invalid admin role; must be owner, operator, or viewer")
		case errors.Is(err, auth.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, "weak_password", "password does not meet minimum strength requirements")
		case errors.Is(err, store.ErrConflict):
			writeError(w, http.StatusConflict, "conflict", "admin with this username already exists")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to create admin")
		}
		return
	}

	adminRec, err := s.store.GetAdminByID(r.Context(), created.ID)
	if err != nil {
		writeStoreError(w, err, "admin not found", "")
		return
	}
	writeJSON(w, http.StatusCreated, adminToDTO(*adminRec))
}

func (s *Server) routeAdminByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handlePatchAdminRole(w, r, ac)
	case http.MethodDelete:
		s.handleDeleteAdmin(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handlePatchAdminRole(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if requireJSONContentType(w, r) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid admin id")
		return
	}
	var req patchAdminRoleRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	role, err := auth.ValidateAdminRole(req.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid admin role; must be owner, operator, or viewer")
		return
	}

	prevRole, err := s.auth.UpdateAdminRoleWithActor(r.Context(), ac.Admin.Username, id, role)
	if err != nil {
		if errors.Is(err, store.ErrLastOwner) {
			writeError(w, http.StatusConflict, "conflict", "cannot demote the last remaining owner")
			return
		}
		writeStoreError(w, err, "admin not found", "")
		return
	}
	if prevRole != role {
		s.sseHub.DisconnectAdmin(id, "role_changed")
	}

	adminRec, err := s.store.GetAdminByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "admin not found", "")
		return
	}
	writeJSON(w, http.StatusOK, adminToDTO(*adminRec))
}

func (s *Server) handleDeleteAdmin(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if !s.requireStepUp(w, ac) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid admin id")
		return
	}
	if id == ac.Admin.ID {
		writeError(w, http.StatusConflict, "conflict", "cannot delete currently authenticated admin")
		return
	}

	if err := s.store.DeleteAdminIfNotLast(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			writeError(w, http.StatusConflict, "conflict", "cannot delete the last remaining admin")
			return
		}
		if errors.Is(err, store.ErrLastOwner) {
			writeError(w, http.StatusConflict, "conflict", "cannot delete the last remaining owner")
			return
		}
		writeStoreError(w, err, "admin not found", "")
		return
	}
	s.sseHub.DisconnectAdmin(id, "admin_deleted")
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "admin.delete", "admin", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if requireJSONContentType(w, r) {
		return
	}
	if !s.checkStepUpRateLimit(w, ac.Admin.ID) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid admin id")
		return
	}

	var req resetAdminPasswordRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if err := auth.ValidatePasswordStrength(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", "new password does not meet minimum strength requirements")
		return
	}
	if !s.authorizeAdminPasswordResetStepUp(w, r, ac, req) {
		return
	}
	target, err := s.store.GetAdminByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "admin not found", "")
		return
	}

	auditMeta := map[string]any{
		"target_username": target.Username,
		"acting_self":     target.ID == ac.Admin.ID,
	}
	if err := s.auth.ResetAdminPasswordWithActor(r.Context(), ac.Admin.Username, target.ID, req.NewPassword, auditMeta); err != nil {
		writeAdminResetPasswordError(w, err)
		return
	}
	s.sseHub.DisconnectAdmin(target.ID, "password_reset")

	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) authorizeAdminPasswordResetStepUp(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, req resetAdminPasswordRequest) bool {
	if strings.TrimSpace(req.CurrentPassword) != "" || strings.TrimSpace(req.TOTPCode) != "" {
		if _, err := s.auth.VerifyStepUpWithIP(r.Context(), ac.Session.ID, ac.Admin.ID, req.CurrentPassword, req.TOTPCode, "admin.password.reset", s.clientIP(r)); err != nil {
			s.handleStepUpError(w, r, ac.Session.ID, err, "step-up verification failed")
			return false
		}
		return true
	}
	return s.requireStepUp(w, ac)
}

func writeAdminResetPasswordError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrAuthBusy):
		writeAuthBusy(w)
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "new password does not meet minimum strength requirements")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "admin not found")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to reset admin password")
	}
}
