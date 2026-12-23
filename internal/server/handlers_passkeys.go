package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"

	"github.com/prorok210/waygate/internal/auth"
)

const maxWebAuthnCredentialJSONBytes = 64 * 1024

type passkeyRegisterFinishRequest struct {
	ChallengeToken string          `json:"challenge_token"`
	Label          string          `json:"label"`
	Credential     json.RawMessage `json:"credential"`
}

type passkeyAssertionFinishRequest struct {
	ChallengeToken string          `json:"challenge_token"`
	Credential     json.RawMessage `json:"credential"`
}

func validateCredentialPayload(raw json.RawMessage) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || len(trimmed) > maxWebAuthnCredentialJSONBytes {
		return nil, false
	}
	return trimmed, true
}

func (s *Server) routePasskeys(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	items, err := s.auth.ListPasskeys(r.Context(), ac.Admin.ID)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeList(w, items)
}

func (s *Server) routePasskeyByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid passkey id")
		return
	}
	if err := s.auth.DeletePasskey(r.Context(), ac.Admin.ID, id, ac.Admin.Username); err != nil {
		if errors.Is(err, auth.ErrPasskeysDisabled) {
			writeError(w, http.StatusServiceUnavailable, "passkeys_disabled", "passkeys are not configured on this server")
			return
		}
		writeStoreError(w, err, "passkey not found", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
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
	token, opts, err := s.auth.BeginPasskeyRegistration(r.Context(), ac.Admin.ID, ac.Session.ID)
	if err != nil {
		s.handlePasskeyAuthError(w, err, false, "failed to start passkey registration")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, PasskeyBeginResponse{
		ChallengeToken: token,
		Options:        opts,
	})
}

func (s *Server) routePasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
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
	var req passkeyRegisterFinishRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	credBytes, valid := validateCredentialPayload(req.Credential)
	if !valid {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid passkey credential payload")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "passkey_failed", "malformed passkey attestation response")
		return
	}
	info, err := s.auth.FinishPasskeyRegistration(
		r.Context(),
		ac.Admin.ID,
		ac.Session.ID,
		ac.Admin.Username,
		req.ChallengeToken,
		req.Label,
		parsed,
	)
	if err != nil {
		s.handlePasskeyAuthError(w, err, false, "failed to register passkey")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) routePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if err := auth.ValidateSameOrigin(r, s.trustProxyClient, s.trustedProxies...); err != nil {
		writeError(w, http.StatusForbidden, "csrf_failed", "cross-site request blocked")
		return
	}
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	token, opts, err := s.auth.BeginPasskeyLogin(r.Context())
	if err != nil {
		s.handlePasskeyAuthError(w, err, true, "failed to start passkey sign-in")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, PasskeyBeginResponse{
		ChallengeToken: token,
		Options:        opts,
	})
}

func (s *Server) routePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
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
	var req passkeyAssertionFinishRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	credBytes, valid := validateCredentialPayload(req.Credential)
	if !valid {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid passkey credential payload")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credBytes)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "passkey_failed", "malformed passkey assertion response")
		return
	}
	// Discoverable passkey logins deliberately skip checkLoginBackoff so valid
	// hardware-backed assertions remain usable during unrelated password-spray
	// lockouts; IP rate limiting still applies via checkAuthRateLimit above, and
	// post-resolution verification/clone failures feed recordLoginBackoffFailure
	// below so attackers cannot bypass password login backoff via passkey endpoints.
	res, err := s.auth.FinishPasskeyLogin(r.Context(), req.ChallengeToken, ip, r.UserAgent(), parsed)
	if err != nil {
		var pfErr *auth.PasskeyLoginFailureError
		if errors.As(err, &pfErr) && pfErr.Username != "" {
			s.recordLoginBackoffFailure(ip, pfErr.Username)
		}
		s.handlePasskeyAuthError(w, err, true, "passkey sign-in failed")
		return
	}
	s.resetLoginBackoff(ip, res.Admin.Username)
	auth.SetSessionCookies(w, r, res.SessionToken, res.CSRFToken, res.ExpiresAt, s.now(), s.cookieOptions())
	admin := res.Admin
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, LoginResponse{
		Authenticated: true,
		TOTPRequired:  false,
		Admin:         &admin,
		CSRFToken:     res.CSRFToken,
	})
}

func (s *Server) routePasskeyStepUpBegin(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.checkStepUpRateLimit(w, ac.Admin.ID) {
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	token, opts, err := s.auth.BeginPasskeyStepUp(r.Context(), ac.Admin.ID, ac.Session.ID)
	if err != nil {
		s.handlePasskeyAuthError(w, err, false, "failed to start passkey verification")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, PasskeyBeginResponse{
		ChallengeToken: token,
		Options:        opts,
	})
}

func (s *Server) routePasskeyStepUpFinish(w http.ResponseWriter, r *http.Request) {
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
	var req passkeyAssertionFinishRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	credBytes, valid := validateCredentialPayload(req.Credential)
	if !valid {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid passkey credential payload")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credBytes)
	if err != nil {
		failErr := s.auth.RecordPasskeyStepUpFailure(r.Context(), ac.Admin.ID, ac.Session.ID, s.clientIP(r), "malformed_assertion")
		if s.handlePasskeyStepUpError(w, r, ac.Session.ID, failErr) {
			return
		}
		writeError(w, http.StatusBadRequest, "passkey_failed", formatStepUpFailureMsg("malformed passkey assertion response", failErr))
		return
	}
	expiresAt, err := s.auth.FinishPasskeyStepUp(
		r.Context(),
		ac.Admin.ID,
		ac.Session.ID,
		ac.Admin.Username,
		req.ChallengeToken,
		s.clientIP(r),
		parsed,
	)
	if err != nil {
		if s.handlePasskeyStepUpError(w, r, ac.Session.ID, err) {
			return
		}
		s.handlePasskeyAuthError(w, err, false, "passkey verification failed")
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

func (s *Server) handlePasskeyStepUpError(w http.ResponseWriter, r *http.Request, sessionID int64, err error) bool {
	if errors.Is(err, auth.ErrStepUpSessionRevoked) || errors.Is(err, auth.ErrUnauthenticated) {
		s.handleStepUpError(w, r, sessionID, err, "passkey verification failed")
		return true
	}
	var backoffErr *auth.TOTPBackoffError
	if errors.As(err, &backoffErr) {
		writeRateLimitError(w, backoffErr.RetryAfter, "too many authentication attempts")
		return true
	}
	switch {
	case errors.Is(err, auth.ErrPasskeyCloneDetected):
		writeError(w, http.StatusBadRequest, "passkey_clone_detected", formatStepUpFailureMsg("passkey signature counter check failed", err))
		return true
	case errors.Is(err, auth.ErrPasskeyVerificationFailed):
		writeError(w, http.StatusBadRequest, "passkey_failed", formatStepUpFailureMsg("passkey verification failed", err))
		return true
	}
	return false
}

func (s *Server) handlePasskeyAuthError(w http.ResponseWriter, err error, isLogin bool, fallbackMsg string) {
	failStatus := http.StatusBadRequest
	if isLogin {
		failStatus = http.StatusUnauthorized
	}
	switch {
	case errors.Is(err, auth.ErrPasskeysDisabled):
		writeError(w, http.StatusServiceUnavailable, "passkeys_disabled", "passkeys are not configured on this server")
	case errors.Is(err, auth.ErrInvalidPasskeyLabel):
		writeError(w, http.StatusBadRequest, "invalid_label", "passkey label must be 1..64 printable characters")
	case errors.Is(err, auth.ErrPasskeyLimitReached):
		writeError(w, http.StatusConflict, "passkey_limit_reached", "maximum number of passkeys reached for this account")
	case errors.Is(err, auth.ErrNoPasskeysRegistered):
		writeError(w, http.StatusBadRequest, "no_passkeys", "no passkeys are registered for this account")
	case errors.Is(err, auth.ErrPasskeyChallengeLimitReached):
		writeError(w, http.StatusTooManyRequests, "too_many_challenges", "too many active passkey challenges; try again shortly")
	case errors.Is(err, auth.ErrInvalidPasskeyChallenge):
		writeError(w, failStatus, "invalid_challenge", "passkey challenge is invalid or expired")
	case errors.Is(err, auth.ErrPasskeyCloneDetected):
		writeError(w, failStatus, "passkey_clone_detected", "passkey signature counter check failed")
	case errors.Is(err, auth.ErrPasskeyVerificationFailed), errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, failStatus, "passkey_failed", "passkey verification failed")
	default:
		writeStoreError(w, err, "", fallbackMsg)
	}
}
