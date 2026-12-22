package server

import (
	"context"
	"errors"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/version"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type totpVerifyRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
}

type totpEnableRequest struct {
	Code string `json:"code"`
}

type totpDisableRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	TOTPCode        string `json:"totp_code"`
}

type stepUpRequest struct {
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

func (s *Server) routeHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, HealthResponse{
		Status:      "ok",
		Version:     version.Version,
		Commit:      version.Commit,
		WebEmbedded: s.webEmbedded,
	})
}

const readinessPingTimeout = 2 * time.Second

func (s *Server) routeReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readinessPingTimeout)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, ReadyResponse{Status: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, ReadyResponse{Status: "ready"})
}

func (s *Server) routeLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if err := auth.ValidateSameOrigin(r, s.trustProxyClient, s.trustedProxies...); err != nil {
		writeError(w, http.StatusForbidden, "csrf_failed", "cross-site request blocked")
		return
	}
	if requireJSONContentType(w, r) {
		return
	}

	ip, ok := s.checkAuthRateLimit(w, r)
	if !ok {
		return
	}

	var req loginRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if !s.checkLoginBackoff(w, req.Username) {
		return
	}

	res, err := s.auth.LoginWithUserAgent(r.Context(), req.Username, req.Password, ip, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidCredentials):
			s.loginBackoff.RecordFailure(req.Username)
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "login failed")
		}
		return
	}
	s.loginBackoff.Reset(req.Username)

	if res.TOTPRequired {
		writeJSON(w, http.StatusOK, LoginResponse{
			Authenticated:  false,
			TOTPRequired:   true,
			ChallengeToken: res.ChallengeToken,
		})
		return
	}

	auth.SetSessionCookies(w, r, res.SessionToken, res.CSRFToken, res.ExpiresAt, s.now(), s.cookieOptions())
	admin := res.Admin
	writeJSON(w, http.StatusOK, LoginResponse{
		Authenticated: true,
		TOTPRequired:  false,
		Admin:         &admin,
		CSRFToken:     res.CSRFToken,
	})
}

func (s *Server) routeTOTPVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if err := auth.ValidateSameOrigin(r, s.trustProxyClient, s.trustedProxies...); err != nil {
		writeError(w, http.StatusForbidden, "csrf_failed", "cross-site request blocked")
		return
	}
	if requireJSONContentType(w, r) {
		return
	}

	ip, ok := s.checkAuthRateLimit(w, r)
	if !ok {
		return
	}

	var req totpVerifyRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	res, err := s.auth.CompleteTOTPWithUserAgent(r.Context(), req.ChallengeToken, req.Code, ip, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidChallenge):
			writeError(w, http.StatusUnauthorized, "invalid_challenge", "login challenge is invalid or expired")
		case errors.Is(err, auth.ErrTOTPReplay):
			writeError(w, http.StatusUnauthorized, "totp_replayed", "verification code has already been used")
		case errors.Is(err, auth.ErrInvalidTOTPCode):
			writeError(w, http.StatusUnauthorized, "invalid_totp", "invalid verification code")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "TOTP verification failed")
		}
		return
	}

	auth.SetSessionCookies(w, r, res.SessionToken, res.CSRFToken, res.ExpiresAt, s.now(), s.cookieOptions())
	admin := res.Admin
	writeJSON(w, http.StatusOK, LoginResponse{
		Authenticated: true,
		TOTPRequired:  false,
		Admin:         &admin,
		CSRFToken:     res.CSRFToken,
	})
}

func (s *Server) routeLogout(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	_ = s.auth.Logout(r.Context(), r, ac.Admin.Username)
	s.sseHub.DisconnectSession(ac.Session.ID, "logout")
	auth.ClearSessionCookies(w, r, s.cookieOptions())
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeMe(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	auth.SetCSRFCookie(w, r, ac.Session.CSRFToken, ac.Session.ExpiresAt, s.now(), s.cookieOptions())
	var stepUpExp *time.Time
	if s.auth.HasActiveStepUp(ac.Session) && ac.Session.StepUpExpiresAt != nil {
		t := ac.Session.StepUpExpiresAt.UTC()
		stepUpExp = &t
	}
	writeJSON(w, http.StatusOK, MeResponse{
		Admin:           ac.Admin,
		CSRFToken:       ac.Session.CSRFToken,
		StepUpExpiresAt: stepUpExp,
	})
}

func (s *Server) routeAuthStepUp(w http.ResponseWriter, r *http.Request) {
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
	var req stepUpRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	expiresAt, err := s.auth.VerifyStepUp(r.Context(), ac.Session.ID, ac.Admin.ID, req.Password, req.TOTPCode, "session.step_up")
	if err != nil {
		writeStepUpError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, StepUpResponse{
		OK:              true,
		StepUpExpiresAt: expiresAt.UTC(),
	})
}

func writeStepUpError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrAuthBusy):
		writeAuthBusy(w)
	case errors.Is(err, auth.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, auth.ErrInvalidCredentials):
		// Return 400 (not 401) so an authenticated UI session does not get logged out on a typo.
		writeError(w, http.StatusBadRequest, "invalid_credentials", "invalid current password")
	case errors.Is(err, auth.ErrTOTPReplay):
		writeError(w, http.StatusBadRequest, "totp_replayed", "verification code has already been used")
	case errors.Is(err, auth.ErrInvalidTOTPCode):
		writeError(w, http.StatusBadRequest, "invalid_totp", "invalid verification code")
	case errors.Is(err, auth.ErrEncryptionRequired):
		writeServiceUnavailable(w, "TOTP encryption key is not configured")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "step-up verification failed")
	}
}

func (s *Server) routeTOTPSetup(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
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

	res, err := s.auth.BeginTOTPSetup(r.Context(), ac.Admin.ID)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrTOTPAlreadyEnabled):
			writeError(w, http.StatusConflict, "conflict", "TOTP is already enabled")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to start TOTP setup")
		}
		return
	}

	var qrSVG string
	if s.subPreviewer != nil && res.OTPAuthURI != "" {
		if rendered, qrErr := s.subPreviewer.RenderQRSVG(res.OTPAuthURI); qrErr == nil {
			qrSVG = rendered
		}
	}

	writeJSON(w, http.StatusOK, TOTPSetupResponse{
		Secret:     res.Secret,
		OTPAuthURI: res.OTPAuthURI,
		QRSVG:      qrSVG,
	})
}

func (s *Server) routeTOTPEnable(w http.ResponseWriter, r *http.Request) {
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
	if !s.requireStepUp(w, ac) {
		return
	}
	if !s.checkStepUpRateLimit(w, ac.Admin.ID) {
		return
	}
	var req totpEnableRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	codes, freshSess, err := s.auth.EnableTOTPAndRotateSessionWithUserAgent(r.Context(), ac.Admin.ID, req.Code, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrTOTPAlreadyEnabled):
			writeError(w, http.StatusConflict, "conflict", "TOTP is already enabled")
		case errors.Is(err, auth.ErrTOTPNotSetup):
			writeError(w, http.StatusBadRequest, "totp_not_setup", "run TOTP setup before enabling")
		case errors.Is(err, auth.ErrInvalidTOTPCode):
			// Return 400 (not 401) so an authenticated UI session does not get logged out on a typo.
			writeError(w, http.StatusBadRequest, "invalid_totp", "invalid verification code")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to enable TOTP")
		}
		return
	}

	s.sseHub.DisconnectOtherSessions(ac.Admin.ID, ac.Session.ID, "totp_enabled")
	auth.SetSessionCookies(w, r, freshSess.SessionToken, freshSess.CSRFToken, freshSess.ExpiresAt, s.now(), s.cookieOptions())
	writeJSON(w, http.StatusOK, TOTPEnableResponse{
		TOTPEnabled:   true,
		RecoveryCodes: codes,
		CSRFToken:     freshSess.CSRFToken,
	})
	s.sseHub.DisconnectSession(ac.Session.ID, "session_rotated")
}

func (s *Server) routeTOTPDisable(w http.ResponseWriter, r *http.Request) {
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
	// Inline password + TOTP/recovery step-up is enforced by DisableTOTPAndRotateSessionWithUserAgent.
	if !s.checkStepUpRateLimit(w, ac.Admin.ID) {
		return
	}
	var req totpDisableRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	freshSess, err := s.auth.DisableTOTPAndRotateSessionWithUserAgent(r.Context(), ac.Admin.ID, req.Password, req.Code, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrTOTPNotEnabled):
			writeError(w, http.StatusConflict, "conflict", "TOTP is not enabled")
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusBadRequest, "invalid_credentials", "invalid current password")
		case errors.Is(err, auth.ErrTOTPReplay):
			writeError(w, http.StatusBadRequest, "totp_replayed", "verification code has already been used")
		case errors.Is(err, auth.ErrInvalidTOTPCode):
			writeError(w, http.StatusBadRequest, "invalid_totp", "invalid verification code")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to disable TOTP")
		}
		return
	}

	s.sseHub.DisconnectOtherSessions(ac.Admin.ID, ac.Session.ID, "totp_disabled")
	auth.SetSessionCookies(w, r, freshSess.SessionToken, freshSess.CSRFToken, freshSess.ExpiresAt, s.now(), s.cookieOptions())
	writeJSON(w, http.StatusOK, TOTPDisableResponse{
		TOTPEnabled: false,
		CSRFToken:   freshSess.CSRFToken,
	})
	s.sseHub.DisconnectSession(ac.Session.ID, "session_rotated")
}

func (s *Server) routeAuthSessions(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	sessions, err := s.auth.ListSessions(r.Context(), ac.Admin.ID, ac.Session.ID)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	writeList(w, sessions)
}

func (s *Server) routeAuthSessionsRevokeOthers(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	revoked, err := s.auth.RevokeOtherSessions(r.Context(), ac.Admin.ID, ac.Session.ID, ac.Admin.Username)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	s.sseHub.DisconnectOtherSessions(ac.Admin.ID, ac.Session.ID, "session_revoked")
	writeJSON(w, http.StatusOK, RevokeOtherSessionsResponse{Revoked: revoked})
}

func (s *Server) routeAuthSessionByID(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusBadRequest, "bad_request", "invalid session id")
		return
	}

	if err := s.auth.RevokeSession(r.Context(), ac.Admin.ID, ac.Admin.Username, id); err != nil {
		writeStoreError(w, err, "session not found", "")
		return
	}
	s.sseHub.DisconnectSession(id, "session_revoked")
	if id == ac.Session.ID {
		auth.ClearSessionCookies(w, r, s.cookieOptions())
	}
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeAuthChangePassword(w http.ResponseWriter, r *http.Request) {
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
	// Inline current_password + TOTP/recovery step-up is enforced by ChangePassword.
	if !s.checkStepUpRateLimit(w, ac.Admin.ID) {
		return
	}

	var req changePasswordRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	freshSess, err := s.auth.ChangePassword(r.Context(), ac.Admin.ID, req.CurrentPassword, req.NewPassword, req.TOTPCode, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, "weak_password", "new password does not meet minimum strength requirements")
		case errors.Is(err, auth.ErrInvalidCredentials):
			// Return 400 (not 401) so an authenticated UI session does not get logged out on a typo.
			writeError(w, http.StatusBadRequest, "invalid_credentials", "invalid current password")
		case errors.Is(err, auth.ErrTOTPReplay):
			writeError(w, http.StatusBadRequest, "totp_replayed", "verification code has already been used")
		case errors.Is(err, auth.ErrInvalidTOTPCode):
			writeError(w, http.StatusBadRequest, "invalid_totp", "invalid verification code")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to change password")
		}
		return
	}

	s.sseHub.DisconnectOtherSessions(ac.Admin.ID, ac.Session.ID, "password_changed")
	auth.SetSessionCookies(w, r, freshSess.SessionToken, freshSess.CSRFToken, freshSess.ExpiresAt, s.now(), s.cookieOptions())
	writeJSON(w, http.StatusOK, ChangePasswordResponse{
		OK:        true,
		CSRFToken: freshSess.CSRFToken,
	})
	s.sseHub.DisconnectSession(ac.Session.ID, "session_rotated")
}

func writeAuthBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeError(w, http.StatusServiceUnavailable, "service_busy", "authentication service busy, please retry")
}

func (s *Server) checkAuthRateLimit(w http.ResponseWriter, r *http.Request) (string, bool) {
	ip := s.clientIP(r)
	if allowed, retryAfter := s.rateLimiter.Allow(ip); !allowed {
		writeRateLimitError(w, retryAfter, "too many authentication attempts")
		return "", false
	}
	return ip, true
}

func (s *Server) checkLoginBackoff(w http.ResponseWriter, username string) bool {
	if s.loginBackoff == nil {
		return true
	}
	if allowed, retryAfter := s.loginBackoff.Check(username); !allowed {
		writeRateLimitError(w, retryAfter, "too many authentication attempts")
		return false
	}
	return true
}

func (s *Server) checkStepUpRateLimit(w http.ResponseWriter, adminID int64) bool {
	if s.stepUpLimiter == nil {
		return true
	}
	key := "admin:" + strconv.FormatInt(adminID, 10)
	if allowed, retryAfter := s.stepUpLimiter.Allow(key); !allowed {
		writeRateLimitError(w, retryAfter, "too many authentication attempts")
		return false
	}
	return true
}

func (s *Server) checkNotifyTestRateLimit(w http.ResponseWriter, adminID int64) bool {
	if s.notifyTestLimiter == nil {
		return true
	}
	key := "admin:" + strconv.FormatInt(adminID, 10)
	if allowed, retryAfter := s.notifyTestLimiter.Allow(key); !allowed {
		writeRateLimitError(w, retryAfter, "too many notification test requests")
		return false
	}
	return true
}

func writeRateLimitError(w http.ResponseWriter, retryAfter time.Duration, msg string) {
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeError(w, http.StatusTooManyRequests, "rate_limited", msg)
}

// requireJSONContentType enforces an explicit application/json Content-Type on
// JSON auth endpoints, rejecting empty, malformed, and HTML form Content-Types.
func requireJSONContentType(w http.ResponseWriter, r *http.Request) bool {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct == "" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return true
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
		return true
	}
	return false
}
