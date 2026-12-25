package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
)

func TestLoginBackoffNotResetBeforeTOTPAndPerAccountTOTPBackoffAlert(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
		cfg.LoginBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold: 3,
			BaseDelay: 5 * time.Second,
			Now:       cfg.Now,
		})
	})
	ctx := context.Background()

	// Enable TOTP on the primary admin account.
	ownerSess := env.fastLogin(t)
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": env.adminPwd}, ownerSess)
	require.Equal(t, http.StatusOK, setupRec.Code)
	totpSetupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, ownerSess)
	require.Equal(t, http.StatusOK, totpSetupRec.Code)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(totpSetupRec.Body.Bytes(), &setupResp))

	code1, err := auth.GenerateTOTPCode(setupResp.Secret, env.now.UTC())
	require.NoError(t, err)
	enableRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code1}, ownerSess)
	require.Equal(t, http.StatusOK, enableRec.Code)

	// 1. Two failed password logins (threshold is 3), then 1 valid password returning TOTP challenge.
	// loginBackoff MUST NOT reset before TOTP succeeds; the next wrong password MUST trip 429!
	for range 2 {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "admin",
			"password": "WrongPassword#12345",
		}, nil)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	chalRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	require.Equal(t, http.StatusOK, chalRec.Code)
	var chalResp LoginResponse
	require.NoError(t, json.Unmarshal(chalRec.Body.Bytes(), &chalResp))
	require.True(t, chalResp.TOTPRequired)
	require.NotEmpty(t, chalResp.ChallengeToken)

	// 3rd wrong password immediately reaches threshold=3 because challenge did NOT reset backoff.
	rec3 := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "WrongPassword#12345",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rec3.Code)
	recBlocked := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	assert.Equal(t, http.StatusTooManyRequests, recBlocked.Code, "loginBackoff must not reset on TOTP challenge issuance")

	// Advance past loginBackoff cooldown and verify per-account TOTP backoff + alert event.
	env.advance(35 * time.Second)
	for i := range 5 {
		freshChalRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "admin",
			"password": env.adminPwd,
		}, nil)
		require.Equal(t, http.StatusOK, freshChalRec.Code)
		var lr LoginResponse
		require.NoError(t, json.Unmarshal(freshChalRec.Body.Bytes(), &lr))

		badTOTP := env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
			"challenge_token": lr.ChallengeToken,
			"code":            "000000",
		}, nil)
		require.Equalf(t, http.StatusUnauthorized, badTOTP.Code, "attempt %d", i+1)
	}

	// 6th TOTP attempt with a fresh challenge MUST be rejected with 429 due to per-account totpBackoff.
	freshChalRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	require.Equal(t, http.StatusOK, freshChalRec.Code)
	var lrBlocked LoginResponse
	require.NoError(t, json.Unmarshal(freshChalRec.Body.Bytes(), &lrBlocked))

	totpBlocked := env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": lrBlocked.ChallengeToken,
		"code":            "000000",
	}, nil)
	assert.Equal(t, http.StatusTooManyRequests, totpBlocked.Code)
	assert.NotEmpty(t, totpBlocked.Header().Get("Retry-After"))

	// Verify audit event + security alert event recorded on repeated TOTP failures.
	auditRows, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.totp.backoff_triggered", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, auditRows)

	alertEvents, err := env.st.ListAlertEventsFiltered(ctx, metrics.AlertStateResolved, store.AlertSourceWebhook, 20)
	require.NoError(t, err)
	foundAlert := false
	for _, ev := range alertEvents {
		if ev.RuleName == "security:totp_backoff" {
			foundAlert = true
			break
		}
	}
	assert.True(t, foundAlert, "expected security:totp_backoff alert event on repeated TOTP failures")

	// Advance past TOTP backoff cooldown, complete TOTP validly -> succeeds and resets both backoffs.
	env.advance(35 * time.Second)
	validCode, err := auth.GenerateTOTPCode(setupResp.Secret, env.now.UTC())
	require.NoError(t, err)
	okTOTP := env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": lrBlocked.ChallengeToken,
		"code":            validCode,
	}, nil)
	require.Equal(t, http.StatusOK, okTOTP.Code)
}

func TestLoginBackoffKeyedByIPAndUsernameWithSofterGlobalGuard(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TrustProxyClient = true
		cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
		cfg.LoginBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold: 3,
			BaseDelay: 5 * time.Second,
			Now:       cfg.Now,
		})
		cfg.LoginGlobalBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold: 6,
			BaseDelay: 5 * time.Second,
			Now:       cfg.Now,
		})
	})

	doLoginFromIP := func(clientIP, username, password string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"username": username, "password": password})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "10.250.0.2:44321"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://panel.example.com")
		req.Header.Set("X-Real-IP", clientIP)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	// Attacker IP 203.0.113.10 fails 3 times -> blocked on 203.0.113.10.
	for range 3 {
		require.Equal(t, http.StatusUnauthorized, doLoginFromIP("203.0.113.10", "admin", "WrongPass#1234").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, doLoginFromIP("203.0.113.10", "admin", env.adminPwd).Code)

	// Legitimate operator on 198.51.100.20 is NOT locked out by attacker's IP failures!
	assert.Equal(t, http.StatusOK, doLoginFromIP("198.51.100.20", "ADMIN", env.adminPwd).Code)

	// Distributed spray across distinct IPs still trips the softer global guard at threshold=6.
	for i := range 6 {
		ip := "203.0.113." + string(rune('1'+i))
		require.Equal(t, http.StatusUnauthorized, doLoginFromIP(ip, "admin", "WrongPass#1234").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, doLoginFromIP("198.51.100.99", "admin", env.adminPwd).Code)
}

func TestStepUpRevokesSessionAfterEightConsecutiveFailures(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.StepUpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 20, Window: time.Minute, Now: cfg.Now})
	})
	ctx := context.Background()
	sess := env.fastLogin(t)

	// First 7 bad step-up attempts return 400 with remaining attempts detail and keep the session alive.
	for i := range 7 {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{
			"password": "WrongPassword#12345",
		}, sess)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "attempt %d", i+1)
		rem := auth.MaxStepUpFailuresPerSession - (i + 1)
		assert.Contains(t, rec.Body.String(), itoa64(int64(rem))+" attempt")
		if i == 2 {
			throttled := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{
				"password": "WrongPassword#12345",
			}, sess)
			require.Equal(t, http.StatusTooManyRequests, throttled.Code)
			assert.NotEmpty(t, throttled.Header().Get("Retry-After"))
		}
		if i >= 2 {
			env.advance(6 * time.Minute)
		}
	}
	meBefore := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meBefore.Code, "session must remain valid before 8th consecutive failure")

	// 8th consecutive failed step-up revokes the session, clears cookies, emits audit entry, and returns 401.
	rec8 := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{
		"password": "WrongPassword#12345",
	}, sess)
	require.Equal(t, http.StatusUnauthorized, rec8.Code)
	assert.Contains(t, rec8.Body.String(), "session_revoked")

	// Subsequent authenticated call using the revoked session fails with 401.
	meAfter := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	assert.Equal(t, http.StatusUnauthorized, meAfter.Code)

	auditRows, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.step_up.session_revoked", Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, auditRows)
}
