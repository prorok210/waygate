package server

import (
	"context"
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
	var req createAdminRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	created, err := s.auth.CreateAdmin(r.Context(), req.Username, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidUsername):
			writeError(w, http.StatusBadRequest, "bad_request", "invalid admin username")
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
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "admin.create", "admin", strconv.FormatInt(adminRec.ID, 10), map[string]any{
		"username": adminRec.Username,
	})
	writeJSON(w, http.StatusCreated, adminToDTO(*adminRec))
}

func (s *Server) routeAdminByID(w http.ResponseWriter, r *http.Request) {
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
		writeStoreError(w, err, "admin not found", "")
		return
	}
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
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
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
	if !s.verifyActingAdminStepUp(w, r, ac.Admin.ID, ac.Admin.Username, req.CurrentPassword, req.TOTPCode) {
		return
	}
	target, err := s.store.GetAdminByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "admin not found", "")
		return
	}

	if err := s.auth.ResetAdminPassword(r.Context(), target.ID, req.NewPassword); err != nil {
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
		return
	}

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "admin.password.reset", "admin", strconv.FormatInt(target.ID, 10), map[string]any{
		"target_username": target.Username,
		"acting_self":     target.ID == ac.Admin.ID,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) verifyActingAdminStepUp(w http.ResponseWriter, r *http.Request, actingID int64, actingUsername, currentPassword, totpCode string) bool {
	ctx := r.Context()
	acting, err := s.store.GetAdminByID(ctx, actingID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "acting admin not found")
		return false
	}

	pwdOK, err := verifyActingPassword(ctx, currentPassword, acting.PasswordHash)
	if err != nil && errors.Is(err, auth.ErrAuthBusy) {
		writeAuthBusy(w)
		return false
	}
	if err != nil || !pwdOK {
		_ = s.auth.Audit().Record(ctx, actingUsername, "admin.password.reset.failed", "admin", strconv.FormatInt(actingID, 10), map[string]any{
			"reason": "invalid_password",
		})
		writeError(w, http.StatusBadRequest, "invalid_credentials", "invalid current password")
		return false
	}

	if !acting.TOTPEnabled {
		return true
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "TOTP encryption key is not configured")
		return false
	}
	code := strings.TrimSpace(totpCode)
	if code == "" {
		writeError(w, http.StatusBadRequest, "invalid_totp", "totp_code is required")
		return false
	}
	secret, err := s.cipher.DecryptString(acting.TOTPSecretEnc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to verify TOTP")
		return false
	}
	step, ok, err := auth.VerifyTOTPCode(secret, code, s.now())
	if err != nil || !ok {
		_ = s.auth.Audit().Record(ctx, actingUsername, "admin.password.reset.failed", "admin", strconv.FormatInt(actingID, 10), map[string]any{
			"reason": "invalid_totp",
		})
		writeError(w, http.StatusBadRequest, "invalid_totp", "invalid verification code")
		return false
	}
	advanced, err := s.store.AdvanceAdminTOTPLastStep(ctx, acting.ID, step)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to verify TOTP")
		return false
	}
	if !advanced {
		_ = s.auth.Audit().Record(ctx, actingUsername, "admin.password.reset.failed", "admin", strconv.FormatInt(actingID, 10), map[string]any{
			"reason": "totp_replayed",
		})
		writeError(w, http.StatusBadRequest, "totp_replayed", "verification code has already been used")
		return false
	}
	return true
}

func verifyActingPassword(ctx context.Context, password, encodedHash string) (bool, error) {
	return auth.VerifyPasswordContext(ctx, password, encodedHash)
}
