package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/store"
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
		Status:          "ok",
		Version:         version.Version,
		Commit:          version.Commit,
		WebEmbedded:     s.webEmbedded,
		PasskeysEnabled: s.auth != nil && s.auth.PasskeysEnabled(),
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
	if !s.checkLoginBackoff(w, ip, req.Username) {
		return
	}

	res, err := s.auth.LoginWithUserAgent(r.Context(), req.Username, req.Password, ip, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidCredentials):
			s.recordLoginBackoffFailure(ip, req.Username)
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "login failed")
		}
		return
	}

	if res.TOTPRequired {
		// Do not reset loginBackoff until the second factor succeeds (HIGH-03).
		writeJSON(w, http.StatusOK, LoginResponse{
			Authenticated:  false,
			TOTPRequired:   true,
			ChallengeToken: res.ChallengeToken,
		})
		return
	}
	s.resetLoginBackoff(ip, res.Admin.Username)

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
		var backoffErr *auth.TOTPBackoffError
		switch {
		case errors.As(err, &backoffErr):
			writeRateLimitError(w, backoffErr.RetryAfter, "too many verification attempts")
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
	s.resetLoginBackoff(ip, res.Admin.Username)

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
	var elevatedUntil *time.Time
	elevatedSec := 0
	if s.auth.HasActiveStepUp(ac.Session) && ac.Session.StepUpExpiresAt != nil {
		t := ac.Session.StepUpExpiresAt.UTC()
		stepUpExp = &t
		t2 := t
		elevatedUntil = &t2
		elevatedSec = s.auth.StepUpSecondsRemaining(ac.Session)
	}
	recoveryRemaining := 0
	if ac.Admin.TOTPEnabled {
		if n, err := s.auth.GetRecoveryCodesRemaining(r.Context(), ac.Admin.ID); err == nil {
			recoveryRemaining = n
		}
	}
	passkeysEnabled := s.auth != nil && s.auth.PasskeysEnabled()
	passkeysCount := 0
	if n, err := s.auth.CountPasskeys(r.Context(), ac.Admin.ID); err == nil {
		passkeysCount = n
	}
	writeJSON(w, http.StatusOK, MeResponse{
		Admin:                    ac.Admin,
		CSRFToken:                ac.Session.CSRFToken,
		StepUpExpiresAt:          stepUpExp,
		ElevatedUntil:            elevatedUntil,
		ElevatedSecondsRemaining: elevatedSec,
		RecoveryCodesRemaining:   recoveryRemaining,
		PasskeysEnabled:          passkeysEnabled,
		PasskeysCount:            passkeysCount,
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
	expiresAt, err := s.auth.VerifyStepUpWithIP(r.Context(), ac.Session.ID, ac.Admin.ID, req.Password, req.TOTPCode, "session.step_up", s.clientIP(r))
	if err != nil {
		s.handleStepUpError(w, r, ac.Session.ID, err, "step-up verification failed")
		return
	}
	expUTC := expiresAt.UTC()
	rem := int(math.Ceil(expUTC.Sub(s.now()).Seconds()))
	if rem < 0 {
		rem = 0
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, StepUpResponse{
		OK:                       true,
		StepUpExpiresAt:          expUTC,
		ElevatedUntil:            expUTC,
		ElevatedSecondsRemaining: rem,
	})
}

func (s *Server) routeAuthStepUpLock(w http.ResponseWriter, r *http.Request) {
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
	if err := s.auth.ClearStepUp(r.Context(), ac.Session.ID, ac.Admin.ID, ac.Admin.Username); err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to lock elevated session")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, StepUpLockResponse{
		OK:                       true,
		ElevatedSecondsRemaining: 0,
	})
}

func (s *Server) routeTOTPRecoveryCodesRegenerate(w http.ResponseWriter, r *http.Request) {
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
	codes, err := s.auth.RegenerateRecoveryCodes(r.Context(), ac.Admin.ID)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrTOTPNotEnabled):
			writeError(w, http.StatusConflict, "conflict", "TOTP is not enabled")
		case errors.Is(err, auth.ErrEncryptionRequired):
			writeServiceUnavailable(w, "TOTP encryption key is not configured")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to regenerate recovery codes")
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, TOTPRecoveryCodesResponse{
		RecoveryCodes:          codes,
		RecoveryCodesRemaining: len(codes),
	})
}

func formatStepUpFailureMsg(base string, err error) string {
	var sfErr *auth.StepUpFailureError
	if !errors.As(err, &sfErr) || sfErr.AttemptsRemaining <= 0 {
		return base
	}
	noun := "attempts"
	if sfErr.AttemptsRemaining == 1 {
		noun = "attempt"
	}
	if sfErr.RetryAfter > 0 {
		waitSec := int(math.Ceil(sfErr.RetryAfter.Seconds()))
		return fmt.Sprintf("%s (%d %s remaining before session sign-out; wait %ds before retrying)", base, sfErr.AttemptsRemaining, noun, waitSec)
	}
	return fmt.Sprintf("%s (%d %s remaining before session sign-out)", base, sfErr.AttemptsRemaining, noun)
}

func (s *Server) handleStepUpError(w http.ResponseWriter, r *http.Request, sessionID int64, err error, fallbackMsg string) {
	var backoffErr *auth.TOTPBackoffError
	switch {
	case errors.Is(err, auth.ErrStepUpSessionRevoked):
		if sessionID > 0 {
			s.sseHub.DisconnectSession(sessionID, "step_up_failed")
		}
		auth.ClearSessionCookies(w, r, s.cookieOptions())
		writeError(w, http.StatusUnauthorized, "session_revoked", "session revoked after repeated failed step-up attempts")
	case errors.As(err, &backoffErr):
		writeRateLimitError(w, backoffErr.RetryAfter, "too many authentication attempts")
	case errors.Is(err, auth.ErrAuthBusy):
		writeAuthBusy(w)
	case errors.Is(err, auth.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "new password does not meet minimum strength requirements")
	case errors.Is(err, auth.ErrTOTPNotEnabled):
		writeError(w, http.StatusConflict, "conflict", "TOTP is not enabled")
	case errors.Is(err, auth.ErrInvalidCredentials):
		// Return 400 (not 401) so an authenticated UI session does not get logged out on a typo.
		writeError(w, http.StatusBadRequest, "invalid_credentials", formatStepUpFailureMsg("invalid current password", err))
	case errors.Is(err, auth.ErrTOTPReplay):
		writeError(w, http.StatusBadRequest, "totp_replayed", formatStepUpFailureMsg("verification code has already been used", err))
	case errors.Is(err, auth.ErrInvalidTOTPCode):
		writeError(w, http.StatusBadRequest, "invalid_totp", formatStepUpFailureMsg("invalid verification code", err))
	case errors.Is(err, auth.ErrEncryptionRequired):
		writeServiceUnavailable(w, "TOTP encryption key is not configured")
	default:
		if fallbackMsg == "" {
			fallbackMsg = "step-up verification failed"
		}
		writeError(w, http.StatusInternalServerError, "internal_error", fallbackMsg)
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

	freshSess, err := s.auth.DisableTOTPAndRotateSessionForSession(r.Context(), ac.Session.ID, ac.Admin.ID, req.Password, req.Code, r.UserAgent(), s.clientIP(r))
	if err != nil {
		s.handleStepUpError(w, r, ac.Session.ID, err, "failed to disable TOTP")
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

	freshSess, err := s.auth.ChangePasswordForSession(r.Context(), ac.Session.ID, ac.Admin.ID, req.CurrentPassword, req.NewPassword, req.TOTPCode, r.UserAgent(), s.clientIP(r))
	if err != nil {
		s.handleStepUpError(w, r, ac.Session.ID, err, "failed to change password")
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

func loginBackoffPairKey(ipBucket, username string) string {
	normUser := strings.ToLower(strings.TrimSpace(username))
	if normUser == "" {
		return ""
	}
	return strings.TrimSpace(ipBucket) + "\x00" + normUser
}

func (s *Server) checkLoginBackoff(w http.ResponseWriter, ipBucket, username string) bool {
	normUser := strings.ToLower(strings.TrimSpace(username))
	if normUser == "" {
		return true
	}
	pairKey := loginBackoffPairKey(ipBucket, normUser)
	var maxWait time.Duration
	blocked := false
	if s.loginBackoff != nil {
		if allowed, retryAfter := s.loginBackoff.Check(pairKey); !allowed {
			blocked = true
			if retryAfter > maxWait {
				maxWait = retryAfter
			}
		}
	}
	if s.loginGlobalBackoff != nil {
		if allowed, retryAfter := s.loginGlobalBackoff.Check(normUser); !allowed {
			blocked = true
			if retryAfter > maxWait {
				maxWait = retryAfter
			}
		}
	}
	if blocked {
		writeRateLimitError(w, maxWait, "too many authentication attempts")
		return false
	}
	return true
}

const (
	maxLoginGlobalTrackedUsers = 4096
	maxLoginGlobalIPsPerUser   = 64
)

func (s *Server) loginGlobalIPWindow() time.Duration {
	if s.loginGlobalBackoff != nil {
		return s.loginGlobalBackoff.IdleReset()
	}
	return ratelimit.DefaultBackoffIdleReset
}

func (s *Server) loginGlobalNow() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now().UTC()
}

func pruneExpiredIPTimestamps(ips map[string]time.Time, now time.Time, window time.Duration) {
	for ip, ts := range ips {
		if now.Sub(ts) >= window {
			delete(ips, ip)
		}
	}
}

func (s *Server) evictLoginGlobalUserLocked(now time.Time, window time.Duration) {
	for user, ips := range s.loginGlobalIPs {
		pruneExpiredIPTimestamps(ips, now, window)
		if len(ips) == 0 {
			delete(s.loginGlobalIPs, user)
		}
	}
	if len(s.loginGlobalIPs) < maxLoginGlobalTrackedUsers {
		return
	}
	var (
		victimUser  string
		victimCount int
		victimLast  time.Time
		hasVictim   bool
	)
	for user, ips := range s.loginGlobalIPs {
		var latest time.Time
		for _, ts := range ips {
			if ts.After(latest) {
				latest = ts
			}
		}
		cnt := len(ips)
		if !hasVictim ||
			cnt < victimCount ||
			(cnt == victimCount && latest.Before(victimLast)) ||
			(cnt == victimCount && latest.Equal(victimLast) && user < victimUser) {
			victimUser = user
			victimCount = cnt
			victimLast = latest
			hasVictim = true
		}
	}
	if hasVictim {
		delete(s.loginGlobalIPs, victimUser)
	}
}

func (s *Server) markLoginGlobalFailureIP(normUser, ipBucket string) bool {
	if normUser == "" {
		return false
	}
	bucket := strings.TrimSpace(ipBucket)
	if bucket == "" {
		bucket = "unknown"
	}
	now := s.loginGlobalNow()
	window := s.loginGlobalIPWindow()

	s.loginGlobalIPsMu.Lock()
	defer s.loginGlobalIPsMu.Unlock()
	if s.loginGlobalIPs == nil {
		s.loginGlobalIPs = make(map[string]map[string]time.Time)
	}
	ips, ok := s.loginGlobalIPs[normUser]
	if ok {
		pruneExpiredIPTimestamps(ips, now, window)
	} else {
		if len(s.loginGlobalIPs) >= maxLoginGlobalTrackedUsers {
			s.evictLoginGlobalUserLocked(now, window)
		}
		ips = make(map[string]time.Time)
		s.loginGlobalIPs[normUser] = ips
	}
	if _, seen := ips[bucket]; seen {
		ips[bucket] = now
		return false
	}
	if len(ips) >= maxLoginGlobalIPsPerUser {
		return false
	}
	ips[bucket] = now
	return true
}

func (s *Server) clearLoginGlobalFailureIPs(normUser string) {
	if normUser == "" {
		return
	}
	s.loginGlobalIPsMu.Lock()
	delete(s.loginGlobalIPs, normUser)
	s.loginGlobalIPsMu.Unlock()
}

func (s *Server) recordLoginBackoffFailure(ipBucket, username string) {
	normUser := strings.ToLower(strings.TrimSpace(username))
	if normUser == "" {
		return
	}
	if s.loginBackoff != nil {
		s.loginBackoff.RecordFailure(loginBackoffPairKey(ipBucket, normUser))
	}
	if s.loginGlobalBackoff != nil && s.markLoginGlobalFailureIP(normUser, ipBucket) {
		s.loginGlobalBackoff.RecordFailure(normUser)
	}
}

func (s *Server) resetLoginBackoff(ipBucket, username string) {
	normUser := strings.ToLower(strings.TrimSpace(username))
	if normUser == "" {
		return
	}
	if s.loginBackoff != nil {
		s.loginBackoff.Reset(loginBackoffPairKey(ipBucket, normUser))
	}
	if s.loginGlobalBackoff != nil {
		s.loginGlobalBackoff.Reset(normUser)
	}
	s.clearLoginGlobalFailureIPs(normUser)
}

const (
	totpBackoffAlertDedupWindow = 5 * time.Minute
	maxTOTPAlertDedupEntries    = 1024
)

func (s *Server) shouldNotifyTOTPBackoff(adminID int64, now time.Time) bool {
	s.totpAlertMu.Lock()
	defer s.totpAlertMu.Unlock()
	if s.totpAlertLastAt == nil {
		s.totpAlertLastAt = make(map[int64]time.Time)
	}
	if last, ok := s.totpAlertLastAt[adminID]; ok && now.Sub(last) < totpBackoffAlertDedupWindow {
		return false
	}
	if len(s.totpAlertLastAt) >= maxTOTPAlertDedupEntries {
		for k, ts := range s.totpAlertLastAt {
			if now.Sub(ts) >= totpBackoffAlertDedupWindow {
				delete(s.totpAlertLastAt, k)
			}
		}
		if len(s.totpAlertLastAt) >= maxTOTPAlertDedupEntries {
			for k := range s.totpAlertLastAt {
				delete(s.totpAlertLastAt, k)
				break
			}
		}
	}
	s.totpAlertLastAt[adminID] = now
	return true
}

func (s *Server) handleTOTPBackoffAlert(ctx context.Context, admin auth.AdminIdentity, clientIP string, retryAfter time.Duration) {
	retrySec := int(math.Ceil(retryAfter.Seconds()))
	if retrySec < 1 {
		retrySec = 1
	}
	if s.logger != nil {
		s.logger.Warn("repeated TOTP verification failures triggered account backoff",
			slog.Int64("admin_id", admin.ID),
			slog.String("username", admin.Username),
			slog.String("client_ip", clientIP),
			slog.Int("retry_after_sec", retrySec),
		)
	}
	now := s.now().UTC()
	if !s.shouldNotifyTOTPBackoff(admin.ID, now) {
		return
	}
	metaBytes, err := json.Marshal(map[string]any{
		"admin_id":        admin.ID,
		"username":        admin.Username,
		"client_ip":       clientIP,
		"retry_after_sec": retrySec,
	})
	if err != nil {
		return
	}
	resolvedAt := now
	ev := &store.AlertEvent{
		RuleID:     0,
		Source:     store.AlertSourceWebhook,
		RuleName:   "security:totp_backoff",
		Severity:   metrics.SeverityCritical,
		State:      metrics.AlertStateResolved,
		Value:      1,
		Message:    fmt.Sprintf("Repeated failed TOTP attempts for admin %s triggered %ds backoff", admin.Username, retrySec),
		MetaJSON:   string(metaBytes),
		FiredAt:    now,
		ResolvedAt: &resolvedAt,
	}
	alertCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	if s.store != nil {
		_ = s.store.CreateAlertEvent(alertCtx, ev)
		s.publishWebhookAlertTransition(alertCtx, ev, nil, "", now)
	}
	if s.alertNotifier != nil {
		if notifyErr := s.alertNotifier.SendAlert(alertCtx, metrics.AlertEvent{
			ID:         ev.ID,
			RuleID:     0,
			RuleName:   ev.RuleName,
			NodeName:   "admin:" + admin.Username,
			State:      ev.State,
			Severity:   ev.Severity,
			Value:      ev.Value,
			Message:    ev.Message,
			FiredAt:    ev.FiredAt,
			ResolvedAt: ev.ResolvedAt,
		}); notifyErr != nil && s.logger != nil {
			s.logger.Warn("TOTP backoff alert notification failed",
				slog.Int64("admin_id", admin.ID),
				slog.String("error", notifyErr.Error()),
			)
		}
	}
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

func (s *Server) checkProbeAgentRateLimit(w http.ResponseWriter, adminID int64) bool {
	if s.probeAgentLimiter == nil {
		return true
	}
	key := "admin:" + strconv.FormatInt(adminID, 10)
	if allowed, retryAfter := s.probeAgentLimiter.Allow(key); !allowed {
		writeRateLimitError(w, retryAfter, "too many agent probe requests")
		return false
	}
	return true
}

func (s *Server) checkMirrorOpRateLimit(w http.ResponseWriter, adminID int64) bool {
	return s.checkPerAdminLimiter(w, s.mirrorOpLimiter, adminID, "too many mirror requests")
}

func (s *Server) checkGatewayProbeRateLimit(w http.ResponseWriter, adminID int64) bool {
	return s.checkPerAdminLimiter(w, s.gatewayProbeLimiter, adminID, "too many gateway probe requests")
}

func (s *Server) checkProviderZonesRateLimit(w http.ResponseWriter, adminID int64) bool {
	return s.checkPerAdminLimiter(w, s.providerZonesLimiter, adminID, "too many provider zone requests")
}

func (s *Server) checkPerAdminLimiter(w http.ResponseWriter, rl *auth.RateLimiter, adminID int64, msg string) bool {
	if rl == nil {
		return true
	}
	key := "admin:" + strconv.FormatInt(adminID, 10)
	if allowed, retryAfter := rl.Allow(key); !allowed {
		writeRateLimitError(w, retryAfter, msg)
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
