package server

import (
	"errors"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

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

func (s *Server) routeLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if err := auth.ValidateSameOrigin(r, s.trustProxyClient); err != nil {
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

	res, err := s.auth.Login(r.Context(), req.Username, req.Password, ip)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrAuthBusy):
			writeAuthBusy(w)
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", "login failed")
		}
		return
	}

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
	if err := auth.ValidateSameOrigin(r, s.trustProxyClient); err != nil {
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

	res, err := s.auth.CompleteTOTP(r.Context(), req.ChallengeToken, req.Code, ip)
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
	writeJSON(w, http.StatusOK, MeResponse{
		Admin:     ac.Admin,
		CSRFToken: ac.Session.CSRFToken,
	})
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
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
		return
	}
	var req totpEnableRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	codes, freshSess, err := s.auth.EnableTOTPAndRotateSession(r.Context(), ac.Admin.ID, req.Code)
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

	auth.SetSessionCookies(w, r, freshSess.SessionToken, freshSess.CSRFToken, freshSess.ExpiresAt, s.now(), s.cookieOptions())
	writeJSON(w, http.StatusOK, TOTPEnableResponse{
		TOTPEnabled:   true,
		RecoveryCodes: codes,
		CSRFToken:     freshSess.CSRFToken,
	})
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
	if _, ok := s.checkAuthRateLimit(w, r); !ok {
		return
	}
	var req totpDisableRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	freshSess, err := s.auth.DisableTOTPAndRotateSession(r.Context(), ac.Admin.ID, req.Password, req.Code)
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

	auth.SetSessionCookies(w, r, freshSess.SessionToken, freshSess.CSRFToken, freshSess.ExpiresAt, s.now(), s.cookieOptions())
	writeJSON(w, http.StatusOK, TOTPDisableResponse{
		TOTPEnabled: false,
		CSRFToken:   freshSess.CSRFToken,
	})
}

func writeAuthBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeError(w, http.StatusServiceUnavailable, "service_busy", "authentication service busy, please retry")
}

func (s *Server) checkAuthRateLimit(w http.ResponseWriter, r *http.Request) (string, bool) {
	ip := s.clientIP(r)
	if allowed, retryAfter := s.rateLimiter.Allow(ip); !allowed {
		secs := int(math.Ceil(retryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many authentication attempts")
		return "", false
	}
	return ip, true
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
