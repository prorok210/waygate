package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

func (e *testEnv) doBearer(method, path, rawToken string, body any) *httptest.ResponseRecorder {
	var bodyReader *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		bodyReader = strings.NewReader(string(raw))
	} else {
		bodyReader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, bodyReader)
	req.RemoteAddr = "198.51.100.10:45678"
	req.Header.Set("Authorization", "Bearer "+rawToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func TestSecurityBalanceRecoveryCodesStepUpLockAndMeFields(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	pwd := "StrongPass#123456"
	admin, sess := createAdminSessionWithRole(t, env, "bal-owner", pwd, auth.RoleOwner)

	// Step up with password first (TOTP setup is step-up gated).
	initStepUp := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, sess)
	require.Equal(t, http.StatusOK, initStepUp.Code)

	// Enable TOTP first so recovery codes exist.
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, setupRec.Code)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRec.Body.Bytes(), &setupResp))

	code, err := auth.GenerateTOTPCode(setupResp.Secret, env.now)
	require.NoError(t, err)
	enableRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]any{"code": code}, sess)
	require.Equal(t, http.StatusOK, enableRec.Code)
	sess = updateSessionFromCookies(sess, enableRec)

	// GET /api/v1/auth/me exposes recovery_codes_remaining and 0 elevated seconds.
	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meRec.Code)
	var meResp MeResponse
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &meResp))
	assert.Equal(t, auth.RecoveryCodeCount, meResp.RecoveryCodesRemaining)
	assert.Equal(t, 0, meResp.ElevatedSecondsRemaining)
	assert.Nil(t, meResp.ElevatedUntil)

	// Regenerate requires active step-up.
	regenDenied := env.doReq(http.MethodPost, "/api/v1/auth/totp/recovery-codes/regenerate", map[string]any{}, sess)
	assert.Equal(t, http.StatusForbidden, regenDenied.Code)

	// Step up -> /me shows remaining elevation TTL.
	env.now = env.now.Add(35 * time.Second)
	code2, err := auth.GenerateTOTPCode(setupResp.Secret, env.now)
	require.NoError(t, err)
	suRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{
		"password":  pwd,
		"totp_code": code2,
	}, sess)
	require.Equal(t, http.StatusOK, suRec.Code)
	var suResp StepUpResponse
	require.NoError(t, json.Unmarshal(suRec.Body.Bytes(), &suResp))
	assert.Positive(t, suResp.ElevatedSecondsRemaining)
	assert.Equal(t, suResp.StepUpExpiresAt, suResp.ElevatedUntil)

	meElevatedRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meElevatedRec.Code)
	require.NoError(t, json.Unmarshal(meElevatedRec.Body.Bytes(), &meResp))
	assert.Positive(t, meResp.ElevatedSecondsRemaining)
	require.NotNil(t, meResp.ElevatedUntil)

	// Regenerate succeeds while elevated.
	regenOK := env.doReq(http.MethodPost, "/api/v1/auth/totp/recovery-codes/regenerate", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, regenOK.Code)
	assert.Equal(t, "no-store", regenOK.Header().Get("Cache-Control"))
	var regenResp TOTPRecoveryCodesResponse
	require.NoError(t, json.Unmarshal(regenOK.Body.Bytes(), &regenResp))
	assert.Len(t, regenResp.RecoveryCodes, auth.RecoveryCodeCount)
	assert.Equal(t, auth.RecoveryCodeCount, regenResp.RecoveryCodesRemaining)

	// Lock step-up immediately -> /me reports 0 remaining and regen fails with 403 step_up_required.
	lockRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up/lock", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, lockRec.Code)
	meLockedRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meLockedRec.Code)
	var meLockedResp MeResponse
	require.NoError(t, json.Unmarshal(meLockedRec.Body.Bytes(), &meLockedResp))
	assert.Equal(t, 0, meLockedResp.ElevatedSecondsRemaining)
	assert.Nil(t, meLockedResp.ElevatedUntil)

	regenAfterLock := env.doReq(http.MethodPost, "/api/v1/auth/totp/recovery-codes/regenerate", map[string]any{}, sess)
	assert.Equal(t, http.StatusForbidden, regenAfterLock.Code)
	_ = admin
}

func TestAPITokensEndpointsAndStrictLeastPrivilegePolicy(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	_, ownerSess := createAdminSessionWithRole(t, env, "pat-adm", "OwnerPass#123456", auth.RoleOwner)
	_, opSess := createAdminSessionWithRole(t, env, "pat-op", "OperatorPass#12345", auth.RoleOperator)

	// Non-owner cannot list or create API tokens.
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/api-tokens", nil, opSess).Code)

	// Create requires step-up.
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":   "ci-token",
		"scopes": []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
	}, ownerSess).Code)

	// Step up and create token.
	suRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerPass#123456"}, ownerSess)
	require.Equal(t, http.StatusOK, suRec.Code)

	createRec := env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":            "ci-token",
		"scopes":          []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
		"allowed_cidrs":   []string{"198.51.100.0/24"},
		"expires_in_days": 30,
	}, ownerSess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	assert.Equal(t, "no-store", createRec.Header().Get("Cache-Control"))
	var created CreateAPITokenResponse
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.True(t, strings.HasPrefix(created.Token, auth.APITokenPrefix))

	// Allowed scoped route succeeds WITHOUT CSRF header.
	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/nodes", created.Token, nil).Code)

	// Missing scope is denied with 403 insufficient_scope.
	usersRec := env.doBearer(http.MethodGet, "/api/v1/users", created.Token, nil)
	assert.Equal(t, http.StatusForbidden, usersRec.Code)
	assert.Contains(t, usersRec.Body.String(), "insufficient_scope")

	// Privileged routes are STRICTLY denied (403 + audit event).
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/auth/me", nil},
		{http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "x"}},
		{http.MethodPost, "/api/v1/auth/totp/recovery-codes/regenerate", map[string]any{}},
		{http.MethodGet, "/api/v1/admins", nil},
		{http.MethodPut, "/api/v1/admins", map[string]any{}},
		{http.MethodGet, "/api/v1/api-tokens", nil},
		{http.MethodGet, "/api/v1/settings/general", nil},
		{http.MethodDelete, "/api/v1/settings/general", nil},
		{http.MethodDelete, "/api/v1/auth/me", nil},
		{http.MethodPut, "/api/v1/nodes/1/config", map[string]any{"config_mode": "raw"}},
		{http.MethodPost, "/api/v1/nodes/1/config/reset", map[string]any{}},
		{http.MethodPost, "/api/v1/nodes/1/config/reveal-secrets", map[string]any{}},
		{http.MethodPost, "/api/v1/nodes/1/pki/revoke", map[string]any{}},
		{http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        "raw-node",
			"agent_addr":  "10.250.0.91:9223",
			"public_ipv4": "198.51.100.91",
			"config_mode": "raw",
		}},
		{http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        "tpl-node",
			"agent_addr":  "10.250.0.92:9223",
			"public_ipv4": "198.51.100.92",
			"config_mode": "template",
		}},
	} {
		rec := env.doBearer(tc.method, tc.path, created.Token, tc.body)
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s must be denied for PAT: %s", tc.method, tc.path, rec.Body.String())
	}

	// Verify audit logs contain auth.api_token.denied and NEVER raw token.
	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	deniedCount := 0
	for _, l := range logs {
		assert.NotContains(t, l.MetaJSON, created.Token)
		if l.Action == "auth.api_token.denied" {
			deniedCount++
		}
	}
	assert.GreaterOrEqual(t, deniedCount, 10)

	// Revoke via DELETE /api/v1/api-tokens/{id} -> immediate 401.
	delRec := env.doReq(http.MethodDelete, "/api/v1/api-tokens/"+strconv.FormatInt(created.APIToken.ID, 10), nil, ownerSess)
	require.Equal(t, http.StatusOK, delRec.Code)
	assert.Equal(t, http.StatusUnauthorized, env.doBearer(http.MethodGet, "/api/v1/nodes", created.Token, nil).Code)
}

func TestAPITokenRoleCeilingEnforcement(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	ctx := context.Background()
	owner, ownerSess := createAdminSessionWithRole(t, env, "pat-role-owner", "OwnerPass#123456", auth.RoleOwner)
	opAdmin, _ := createAdminSessionWithRole(t, env, "pat-role-op", "OperatorPass#12345", auth.RoleOperator)

	// Service-layer guard rejects minting a PAT with role above creator's role.
	_, _, err := env.srv.Auth().CreateAPIToken(ctx, auth.CreateAPITokenParams{
		AdminID: opAdmin.ID,
		Actor:   opAdmin.Username,
		Name:    "escalation-attempt",
		Role:    auth.RoleOwner,
		Scopes:  []string{auth.ScopeReadNodes},
	})
	require.ErrorIs(t, err, auth.ErrInvalidAPITokenInput)

	suRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerPass#123456"}, ownerSess)
	require.Equal(t, http.StatusOK, suRec.Code)

	// Invalid role rejected with 400.
	badRoleRec := env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":   "invalid-role",
		"role":   "superadmin",
		"scopes": []string{auth.ScopeReadNodes},
	}, ownerSess)
	assert.Equal(t, http.StatusBadRequest, badRoleRec.Code)

	// Mint viewer PAT even with write:nodes scope: GET returns 200, POST returns 403.
	viewerCreate := env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":            "viewer-pat",
		"role":            auth.RoleViewer,
		"scopes":          []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
		"expires_in_days": 90,
	}, ownerSess)
	require.Equal(t, http.StatusCreated, viewerCreate.Code, viewerCreate.Body.String())
	var viewerPAT CreateAPITokenResponse
	require.NoError(t, json.Unmarshal(viewerCreate.Body.Bytes(), &viewerPAT))
	assert.Equal(t, auth.RoleViewer, viewerPAT.APIToken.Role)

	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/nodes", viewerPAT.Token, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doBearer(http.MethodPost, "/api/v1/nodes", viewerPAT.Token, map[string]any{
		"name":        "viewer-blocked",
		"agent_addr":  "10.250.0.101:9223",
		"public_ipv4": "198.51.100.101",
	}).Code)

	// Mint operator PAT with write:nodes: operator mutate returns 201, owner-only raw config fails with 403.
	opCreate := env.doReq(http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":            "operator-pat",
		"role":            auth.RoleOperator,
		"scopes":          []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
		"expires_in_days": 90,
	}, ownerSess)
	require.Equal(t, http.StatusCreated, opCreate.Code, opCreate.Body.String())
	var opPAT CreateAPITokenResponse
	require.NoError(t, json.Unmarshal(opCreate.Body.Bytes(), &opPAT))
	assert.Equal(t, auth.RoleOperator, opPAT.APIToken.Role)

	opNodeRec := env.doBearer(http.MethodPost, "/api/v1/nodes", opPAT.Token, map[string]any{
		"name":        "op-created",
		"agent_addr":  "10.250.0.102:9223",
		"public_ipv4": "198.51.100.102",
	})
	require.Equal(t, http.StatusCreated, opNodeRec.Code, opNodeRec.Body.String())
	var opNode NodeDTO
	require.NoError(t, json.Unmarshal(opNodeRec.Body.Bytes(), &opNode))

	// Config reveal is blocked for all PATs by the strict route deny-list.
	ownerOnlyRec := env.doBearer(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(opNode.ID, 10)+"/config/reveal-secrets", opPAT.Token, map[string]any{})
	assert.Equal(t, http.StatusForbidden, ownerOnlyRec.Code)

	// Explicitly verify RoleAtLeast blocks an operator PAT from a RoleOwner route policy.
	assert.False(t, auth.RoleAtLeast(auth.RoleOperator, auth.RoleOwner))
	ownerMux := http.NewServeMux()
	env.srv.handleRoute(ownerMux, "/api/v1/nodes", routePolicy{http.MethodGet: auth.RoleOwner}, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	roleReq := httptest.NewRequest(http.MethodGet, "/api/v1/nodes", nil)
	roleReq.Header.Set("Authorization", "Bearer "+opPAT.Token)
	roleRec := httptest.NewRecorder()
	ownerMux.ServeHTTP(roleRec, roleReq)
	assert.Equal(t, http.StatusForbidden, roleRec.Code)

	// Demoting an admin below an existing token's role immediately caps the token's effective role.
	opAdminPAT, _, err := env.srv.Auth().CreateAPIToken(ctx, auth.CreateAPITokenParams{
		AdminID: opAdmin.ID,
		Actor:   opAdmin.Username,
		Name:    "op-owned-pat",
		Role:    auth.RoleOperator,
		Scopes:  []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, env.doBearer(http.MethodPost, "/api/v1/nodes", opAdminPAT, map[string]any{
		"name":        "before-demote",
		"agent_addr":  "10.250.0.103:9223",
		"public_ipv4": "198.51.100.103",
	}).Code)

	// Keep owner as the remaining owner while demoting opAdmin to viewer.
	_ = owner
	_, err = env.st.UpdateAdminRole(ctx, opAdmin.ID, auth.RoleViewer)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, env.doBearer(http.MethodGet, "/api/v1/nodes", opAdminPAT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doBearer(http.MethodPost, "/api/v1/nodes", opAdminPAT, map[string]any{
		"name":        "after-demote",
		"agent_addr":  "10.250.0.104:9223",
		"public_ipv4": "198.51.100.104",
	}).Code)
}

func TestSystemProxyCheckAndEncryptionHealthDiagnostics(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	_, opSess := createAdminSessionWithRole(t, env, "diag-op", "OperatorPass#12345", auth.RoleOperator)
	_, vwSess := createAdminSessionWithRole(t, env, "diag-vw", "ViewerPass#1234567", auth.RoleViewer)

	// Viewers are forbidden.
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/system/proxy-check", nil, vwSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/system/encryption-health", nil, vwSess).Code)

	// Proxy check over untrusted HTTP with spoofed forwarded headers triggers warnings.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/system/proxy-check", nil)
	req.RemoteAddr = "203.0.113.55:12345"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	req.Header.Set("X-Forwarded-Proto", "https")
	for _, c := range opSess.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var proxyResp ProxyTLSSelfCheckResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &proxyResp))
	assert.Equal(t, "warning", proxyResp.Status)
	assert.False(t, proxyResp.ViaTrustedProxy)
	assert.Contains(t, proxyResp.Warnings, "forwarded_headers_untrusted")
	assert.Contains(t, proxyResp.Warnings, "insecure_transport")

	// Direct TLS request passes proxy check with status=ok.
	tlsSrv, err := New(Config{
		Store:            env.st,
		Auth:             env.srv.Auth(),
		Cipher:           env.box,
		TrustProxyClient: true,
		TrustedProxies:   []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
		SecureCookies:    auth.SecureCookiesAuto,
	})
	require.NoError(t, err)
	tlsReq := httptest.NewRequest(http.MethodGet, "https://panel.example.com/api/v1/system/proxy-check", nil)
	tlsReq.TLS = &tls.ConnectionState{}
	tlsReq.RemoteAddr = "127.0.0.1:50000"
	tlsReq.Header.Set("X-Forwarded-For", "198.51.100.25")
	tlsReq.Header.Set("X-Forwarded-Proto", "https")
	for _, c := range opSess.cookies {
		tlsReq.AddCookie(c)
	}
	tlsRec := httptest.NewRecorder()
	tlsSrv.ServeHTTP(tlsRec, tlsReq)
	require.Equal(t, http.StatusOK, tlsRec.Code)
	require.NoError(t, json.Unmarshal(tlsRec.Body.Bytes(), &proxyResp))
	assert.Equal(t, "ok", proxyResp.Status)
	assert.True(t, proxyResp.EffectiveHTTPS)
	assert.Equal(t, "198.51.100.25", proxyResp.DetectedClientIP)

	// Encryption health detects active KID, keyring count, strict_v2, and legacy v1 rows without exposing secrets.
	encRec := env.doReq(http.MethodGet, "/api/v1/system/encryption-health", nil, opSess)
	require.Equal(t, http.StatusOK, encRec.Code)
	var encResp EncryptionHealthResponse
	require.NoError(t, json.Unmarshal(encRec.Body.Bytes(), &encResp))
	assert.True(t, encResp.Configured)
	assert.Equal(t, env.box.KeyID(), encResp.ActiveKeyID)
	assert.Equal(t, 1, encResp.KeyringKeyCount)
	assert.Equal(t, 0, encResp.LegacyV1Rows)
	assert.NotContains(t, encRec.Body.String(), "v2:")
}

func TestSlidingSessionRefreshesSessionCookie(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	_, sess := createAdminSessionWithRole(t, env, "slide-cookie", "OwnerPass#123456", auth.RoleOwner)
	var origSessionVal string
	for _, c := range sess.cookies {
		if c.Name == auth.SessionCookieName {
			origSessionVal = c.Value
		}
	}
	require.NotEmpty(t, origSessionVal)

	findCookie := func(rec *httptest.ResponseRecorder, name string) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}

	// Within 5m touch throttle window: waygate_session must NOT be re-issued.
	env.advance(2 * time.Minute)
	withinRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, withinRec.Code)
	assert.Nil(t, findCookie(withinRec, auth.SessionCookieName))
	assert.NotNil(t, findCookie(withinRec, auth.CSRFCookieName))

	// Past 5m throttle window: GET /api/v1/auth/me refreshes both waygate_session and waygate_csrf
	// with the extended sliding expiry and preserved security flags.
	env.advance(10 * time.Minute)
	nowAfterSlide := env.currentTime()
	expectedExp := nowAfterSlide.Add(auth.DefaultSessionTTL).UTC().Truncate(time.Second)

	slideRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, slideRec.Code)
	sessCookie := findCookie(slideRec, auth.SessionCookieName)
	csrfCookie := findCookie(slideRec, auth.CSRFCookieName)
	require.NotNil(t, sessCookie)
	require.NotNil(t, csrfCookie)
	assert.Equal(t, origSessionVal, sessCookie.Value)
	assert.True(t, sessCookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, sessCookie.SameSite)
	assert.Equal(t, "/", sessCookie.Path)
	assert.True(t, sessCookie.Expires.Equal(expectedExp), "got %v, want %v", sessCookie.Expires, expectedExp)
	assert.Equal(t, int(auth.DefaultSessionTTL.Seconds()), sessCookie.MaxAge)
	assert.True(t, csrfCookie.Expires.Equal(expectedExp))

	// Another authenticated route past the next 5m window also refreshes waygate_session.
	env.advance(10 * time.Minute)
	expectedExp2 := env.currentTime().Add(auth.DefaultSessionTTL).UTC().Truncate(time.Second)
	nodesRec := env.doReq(http.MethodGet, "/api/v1/nodes", nil, sess)
	require.Equal(t, http.StatusOK, nodesRec.Code)
	sessCookie2 := findCookie(nodesRec, auth.SessionCookieName)
	require.NotNil(t, sessCookie2)
	assert.Equal(t, origSessionVal, sessCookie2.Value)
	assert.True(t, sessCookie2.Expires.Equal(expectedExp2))
}

func TestUnlockAdminByUsernameClearsStepUpLimiter(t *testing.T) {
	t.Parallel()

	limiter := auth.NewRateLimiter(auth.RateLimiterConfig{
		Limit:  1,
		Window: time.Minute,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.StepUpLimiter = limiter
	})
	_, sess := createAdminSessionWithRole(t, env, "unlock-stepup", "OwnerPass#123456", auth.RoleOwner)

	// 1st attempt consumes the 1-request budget; 2nd is rate-limited (429).
	rec1 := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerPass#123456"}, sess)
	require.Equal(t, http.StatusOK, rec1.Code)
	rec2 := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerPass#123456"}, sess)
	require.Equal(t, http.StatusTooManyRequests, rec2.Code)

	// UnlockAdminByUsername clears stepUpLimiter for the admin -> immediate retry succeeds (200).
	env.srv.UnlockAdminByUsername(context.Background(), "unlock-stepup")
	rec3 := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": "OwnerPass#123456"}, sess)
	require.Equal(t, http.StatusOK, rec3.Code)
}

func updateSessionFromCookies(prev *clientSession, rec *httptest.ResponseRecorder) *clientSession {
	next := &clientSession{csrf: prev.csrf, cookies: prev.cookies}
	if len(rec.Result().Cookies()) > 0 {
		next.cookies = rec.Result().Cookies()
		for _, c := range next.cookies {
			if c.Name == auth.CSRFCookieName {
				next.csrf = c.Value
			}
		}
	}
	return next
}
