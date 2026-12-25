package server

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func createAdminSessionWithRole(t *testing.T, env *testEnv, username, password, role string) (*auth.AdminIdentity, *clientSession) {
	t.Helper()
	ctx := context.Background()
	adm, err := env.srv.Auth().CreateAdminWithActorAndRole(ctx, "test", username, password, role)
	require.NoError(t, err)

	rec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code, "login %s failed: %s", username, rec.Body.String())

	var resp LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.Authenticated)
	require.NotNil(t, resp.Admin)
	assert.Equal(t, role, resp.Admin.Role)

	return adm, &clientSession{
		cookies: rec.Result().Cookies(),
		csrf:    resp.CSRFToken,
	}
}

func TestRBACRouteMatrixAndLastOwnerAndViewerMasking(t *testing.T) {
	t.Parallel()
	mockNodes := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AllowUnsafeRawConfig = true
		cfg.Nodes = mockNodes
	})

	ownerSess := env.fastLogin(t)
	env.fastStepUp(t, ownerSess)

	// Verify /auth/me includes role="owner".
	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, ownerSess)
	require.Equal(t, http.StatusOK, meRec.Code)
	var meResp MeResponse
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &meResp))
	assert.Equal(t, auth.RoleOwner, meResp.Admin.Role)

	// Seed a user, subscription, node, and provider as owner so we can verify viewer/operator behavior.
	userRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": "rbac-user"}, ownerSess)
	require.Equal(t, http.StatusCreated, userRec.Code)
	var userDTO UserDTO
	require.NoError(t, json.Unmarshal(userRec.Body.Bytes(), &userDTO))

	subRec := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": userDTO.ID,
		"name":    "rbac-sub",
	}, ownerSess)
	require.Equal(t, http.StatusCreated, subRec.Code)
	var subDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(subRec.Body.Bytes(), &subDTO))
	require.NotEmpty(t, subDTO.SubToken)
	require.NotEmpty(t, subDTO.VLESSUUID)

	nodeRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "rbac-node",
		"agent_addr":  "10.250.0.77:9223",
		"public_ipv4": "198.51.100.77",
	}, ownerSess)
	require.Equal(t, http.StatusCreated, nodeRec.Code)
	var nodeDTO NodeDTO
	require.NoError(t, json.Unmarshal(nodeRec.Body.Bytes(), &nodeDTO))
	nodeIDStr := strconv.FormatInt(nodeDTO.ID, 10)
	subIDStr := strconv.FormatInt(subDTO.ID, 10)
	userIDStr := strconv.FormatInt(userDTO.ID, 10)

	// Attach a chain to the subscription so we also verify chains[].client_uuid masking on GET /api/v1/users/{id}.
	rbacChain := &store.Chain{
		Name:       "rbac-chain",
		EntryPort:  8443,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &nodeDTO.ID},
		},
	}
	require.NoError(t, env.st.CreateChain(context.Background(), rbacChain))
	require.NoError(t, env.st.SetSubscriptionChains(context.Background(), subDTO.ID, []store.SubscriptionChain{
		{ChainID: rbacChain.ID, ClientUUID: subDTO.VLESSUUID},
	}))

	// Create operator and viewer accounts via POST /api/v1/admins with explicit roles.
	opAdmin, opSess := createAdminSessionWithRole(t, env, "rbac-op", "OperatorPass#987654", auth.RoleOperator)
	vwAdmin, vwSess := createAdminSessionWithRole(t, env, "rbac-viewer", "ViewerPass#9876543", auth.RoleViewer)
	_ = opAdmin
	_ = vwAdmin

	// --- VIEWER CHECKS ---
	// 1. Viewer can read non-secret endpoints.
	for _, path := range []string{
		"/api/v1/auth/me",
		"/api/v1/nodes",
		"/api/v1/users",
		"/api/v1/chains",
		"/api/v1/gateways",
		"/api/v1/mirrors",
		"/api/v1/metrics/summary",
		"/api/v1/alerts/rules",
		"/api/v1/audit",
		"/api/v1/settings/general",
		"/api/v1/system/database",
	} {
		rec := env.doReq(http.MethodGet, path, nil, vwSess)
		assert.Equal(t, http.StatusOK, rec.Code, "viewer GET %s should be 200: %s", path, rec.Body.String())
	}

	// 2. Viewer sees masked subscription DTOs (zero sub_token/sub_url/vless_uuid) and cannot access /subscription links.
	vwSubListRec := env.doReq(http.MethodGet, "/api/v1/subscriptions", nil, vwSess)
	require.Equal(t, http.StatusOK, vwSubListRec.Code)
	var vwSubList ListEnvelope[SubscriptionDTO]
	require.NoError(t, json.Unmarshal(vwSubListRec.Body.Bytes(), &vwSubList))
	require.Len(t, vwSubList.Items, 1)
	assert.Empty(t, vwSubList.Items[0].SubToken)
	assert.Empty(t, vwSubList.Items[0].SubURL)
	assert.Empty(t, vwSubList.Items[0].VLESSUUID)
	assert.Empty(t, vwSubList.Items[0].MirrorURLs)

	vwSubByIDRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+subIDStr, nil, vwSess)
	require.Equal(t, http.StatusOK, vwSubByIDRec.Code)
	var vwSubDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(vwSubByIDRec.Body.Bytes(), &vwSubDTO))
	assert.Empty(t, vwSubDTO.SubToken)
	assert.Empty(t, vwSubDTO.VLESSUUID)

	// GET /api/v1/users/{id} must also mask all nested subscription secrets and chains[].client_uuid for viewers.
	vwUserRec := env.doReq(http.MethodGet, "/api/v1/users/"+userIDStr, nil, vwSess)
	require.Equal(t, http.StatusOK, vwUserRec.Code)
	var vwUserDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(vwUserRec.Body.Bytes(), &vwUserDetail))
	require.Len(t, vwUserDetail.Subscriptions, 1)
	assert.Empty(t, vwUserDetail.Subscriptions[0].SubToken)
	assert.Empty(t, vwUserDetail.Subscriptions[0].SubURL)
	assert.Empty(t, vwUserDetail.Subscriptions[0].MirrorURLs)
	assert.Empty(t, vwUserDetail.Subscriptions[0].VLESSUUID)
	require.Len(t, vwUserDetail.Subscriptions[0].Chains, 1)
	assert.Empty(t, vwUserDetail.Subscriptions[0].Chains[0].ClientUUID)

	// Operator still receives unmasked nested subscription secrets on GET /api/v1/users/{id}.
	opUserRec := env.doReq(http.MethodGet, "/api/v1/users/"+userIDStr, nil, opSess)
	require.Equal(t, http.StatusOK, opUserRec.Code)
	var opUserDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(opUserRec.Body.Bytes(), &opUserDetail))
	require.Len(t, opUserDetail.Subscriptions, 1)
	assert.NotEmpty(t, opUserDetail.Subscriptions[0].SubToken)
	assert.NotEmpty(t, opUserDetail.Subscriptions[0].VLESSUUID)
	require.Len(t, opUserDetail.Subscriptions[0].Chains, 1)
	assert.NotEmpty(t, opUserDetail.Subscriptions[0].Chains[0].ClientUUID)

	assertForbidden := func(method, path string, body any, sess *clientSession) {
		t.Helper()
		rec := env.doReq(method, path, body, sess)
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s should return 403, got %d: %s", method, path, rec.Code, rec.Body.String())
		var errEnv ErrorEnvelope
		if json.Unmarshal(rec.Body.Bytes(), &errEnv) == nil {
			assert.Equal(t, "forbidden", errEnv.Code, "%s %s error code", method, path)
		}
	}

	assertForbidden(http.MethodGet, "/api/v1/subscriptions/"+subIDStr+"/subscription", nil, vwSess)
	assertForbidden(http.MethodGet, "/api/v1/admins", nil, vwSess)
	assertForbidden(http.MethodPost, "/api/v1/admins", map[string]string{"username": "nope", "password": "LongPassword#12345"}, vwSess)
	assertForbidden(http.MethodPost, "/api/v1/nodes", map[string]any{"name": "vw-node"}, vwSess)
	assertForbidden(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{"name": "vw-rename"}, vwSess)
	assertForbidden(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, vwSess)
	assertForbidden(http.MethodPost, "/api/v1/users", map[string]any{"username": "vw-u"}, vwSess)
	assertForbidden(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reveal-secrets", nil, vwSess)
	assertForbidden(http.MethodPut, "/api/v1/settings/general", map[string]any{"profile_title": "hacked"}, vwSess)
	assertForbidden(http.MethodPost, "/api/v1/notify/test", nil, vwSess)

	// --- OPERATOR CHECKS ---
	// 1. Operator can inspect live subscription links and perform day-to-day mutations.
	opSubLinks := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+subIDStr+"/subscription", nil, opSess)
	assert.Equal(t, http.StatusOK, opSubLinks.Code, "operator should read subscription links: %s", opSubLinks.Body.String())

	opCreateUser := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": "op-created-user"}, opSess)
	assert.Equal(t, http.StatusCreated, opCreateUser.Code)

	// 2. Operator is FORBIDDEN from admin CRUD, global settings mutations, provider CRUD, reveal-secrets, and raw core config.
	assertForbidden(http.MethodGet, "/api/v1/admins", nil, opSess)
	assertForbidden(http.MethodPost, "/api/v1/admins", map[string]string{"username": "nope2", "password": "LongPassword#12345"}, opSess)
	assertForbidden(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(vwAdmin.ID, 10), map[string]string{"role": "owner"}, opSess)
	assertForbidden(http.MethodDelete, "/api/v1/admins/"+strconv.FormatInt(vwAdmin.ID, 10), nil, opSess)
	assertForbidden(http.MethodPost, "/api/v1/admins/"+strconv.FormatInt(vwAdmin.ID, 10)+"/reset-password", map[string]string{"new_password": "LongPassword#12345"}, opSess)
	assertForbidden(http.MethodPut, "/api/v1/settings/general", map[string]any{"profile_title": "nope"}, opSess)
	assertForbidden(http.MethodPut, "/api/v1/settings/telegram", map[string]any{"enabled": false}, opSess)
	assertForbidden(http.MethodPost, "/api/v1/settings/subscription-page/reset", nil, opSess)
	assertForbidden(http.MethodPost, "/api/v1/providers", map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "tok"}}, opSess)
	assertForbidden(http.MethodPost, "/api/v1/providers/zones", map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "tok"}}, opSess)
	assertForbidden(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reveal-secrets", nil, opSess)

	// Even with step-up active, operator cannot set config_mode="raw" or preview with reveal_secrets=true.
	stepUpOp := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": "OperatorPass#987654"}, opSess)
	require.Equal(t, http.StatusOK, stepUpOp.Code)
	assertForbidden(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{"config_mode": "raw"}, opSess)
	assertForbidden(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/preview", map[string]any{"reveal_secrets": true}, opSess)

	// Operator CAN preview node config when reveal_secrets=false.
	mockNodes.EXPECT().PreviewNodeConfig(mock.Anything, nodeDTO.ID, clustersync.NodeConfigCandidate{
		RevealSecrets: false,
	}).Return(&clustersync.NodeConfigPreview{
		NodeID:         nodeDTO.ID,
		CoreType:       "xray",
		ConfigMode:     "managed",
		RenderedConfig: `{"inbounds":[]}`,
		RenderedHash:   "sha256:test",
		SecretsMasked:  true,
	}, nil).Once()
	opPreviewRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/preview", map[string]any{"reveal_secrets": false}, opSess)
	assert.Equal(t, http.StatusOK, opPreviewRec.Code, "operator preview without reveal_secrets should succeed: %s", opPreviewRec.Body.String())

	// --- OWNER & LAST-OWNER INVARIANT CHECKS ---
	// 1. Owner cannot demote the sole remaining owner (409 conflict).
	demoteSelfRec := env.doReq(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(meResp.Admin.ID, 10), map[string]string{"role": "operator"}, ownerSess)
	assert.Equal(t, http.StatusConflict, demoteSelfRec.Code)

	// 2. Owner can promote operator -> owner, then demote them back to viewer.
	promRec := env.doReq(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(opAdmin.ID, 10), map[string]string{"role": "owner"}, ownerSess)
	require.Equal(t, http.StatusOK, promRec.Code, promRec.Body.String())
	var promDTO AdminDTO
	require.NoError(t, json.Unmarshal(promRec.Body.Bytes(), &promDTO))
	assert.Equal(t, auth.RoleOwner, promDTO.Role)

	demoteOpRec := env.doReq(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(opAdmin.ID, 10), map[string]string{"role": "viewer"}, ownerSess)
	require.Equal(t, http.StatusOK, demoteOpRec.Code)

	// 3. Invalid role rejected with 400.
	badRoleRec := env.doReq(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(opAdmin.ID, 10), map[string]string{"role": "root"}, ownerSess)
	assert.Equal(t, http.StatusBadRequest, badRoleRec.Code)
}

func TestSSEHubDisconnectOnAuthLifecycleAndExpiry(t *testing.T) {
	t.Parallel()
	hub := NewSSEHub(SSEHubConfig{
		MaxClients:           16,
		MaxClientsPerSession: 2,
		HeartbeatInterval:    50 * time.Millisecond,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	ts := httptest.NewServer(env.srv)
	defer ts.Close()

	openSSE := func(sess *clientSession) (*http.Response, *bufio.Reader, context.CancelFunc) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
		require.NoError(t, err)
		for _, c := range sess.cookies {
			req.AddCookie(c)
		}
		resp, err := (&http.Client{}).Do(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		rd := bufio.NewReader(resp.Body)
		readUntilLine(t, rd, ": connected")
		return resp, rd, cancel
	}

	// 1. Two sessions for owner + one session for an operator.
	ownerSess1 := env.fastLogin(t)
	ownerSess2 := env.fastLogin(t)
	opAdmin, opSess := createAdminSessionWithRole(t, env, "sse-op", "OperatorPass#123456", auth.RoleOperator)

	resp1, rd1, cancel1 := openSSE(ownerSess1)
	defer func() { cancel1(); _ = resp1.Body.Close() }()
	resp2, rd2, cancel2 := openSSE(ownerSess2)
	defer func() { cancel2(); _ = resp2.Body.Close() }()
	respOp, rdOp, cancelOp := openSSE(opSess)
	defer func() { cancelOp(); _ = respOp.Body.Close() }()

	// Per-session cap (2): 2nd stream on ownerSess1 succeeds, 3rd returns 429.
	resp1b, _, cancel1b := openSSE(ownerSess1)
	defer func() { cancel1b(); _ = resp1b.Body.Close() }()
	capReq, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	for _, c := range ownerSess1.cookies {
		capReq.AddCookie(c)
	}
	capResp, err := (&http.Client{}).Do(capReq)
	require.NoError(t, err)
	_ = capResp.Body.Close()
	assert.Equal(t, http.StatusTooManyRequests, capResp.StatusCode)

	// 2. Logout on ownerSess1 immediately disconnects ownerSess1 SSE stream with event: session_expired,
	// while ownerSess2 remains connected!
	logoutRec := env.doReq(http.MethodPost, "/api/v1/auth/logout", nil, ownerSess1)
	require.Equal(t, http.StatusOK, logoutRec.Code)
	readUntilLine(t, rd1, "event: session_expired")
	readUntilLine(t, rd1, `"reason":"logout"`)
	_ = resp1.Body.Close()
	_ = resp1b.Body.Close()

	// ownerSess2 still receives live events.
	hub.PublishClusterPending(env.currentTime().Unix())
	readUntilLine(t, rd2, "event: cluster_pending")

	// 3. Role change on opAdmin immediately disconnects opAdmin's SSE stream.
	env.fastStepUp(t, ownerSess2)
	demoteRec := env.doReq(http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(opAdmin.ID, 10), map[string]string{"role": "viewer"}, ownerSess2)
	require.Equal(t, http.StatusOK, demoteRec.Code)
	readUntilLine(t, rdOp, "event: session_expired")
	readUntilLine(t, rdOp, `"reason":"role_changed"`)
	_ = respOp.Body.Close()

	// 4. Password change disconnects other sessions with password_changed and rotates the caller stream with session_rotated.
	ownerSess3 := env.fastLogin(t)
	resp3, rd3, cancel3 := openSSE(ownerSess3)
	defer func() { cancel3(); _ = resp3.Body.Close() }()
	pwRec := env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     "RotatedOwnerPass#2026!",
	}, ownerSess2)
	require.Equal(t, http.StatusOK, pwRec.Code)
	readUntilLine(t, rd3, "event: session_expired")
	readUntilLine(t, rd3, `"reason":"password_changed"`)
	readUntilLine(t, rd2, "event: session_expired")
	readUntilLine(t, rd2, `"reason":"session_rotated"`)
	_ = resp3.Body.Close()
	_ = resp2.Body.Close()

	// 5. Advancing clock past session expiry disconnects a fresh session on next heartbeat.
	freshSess := &clientSession{cookies: pwRec.Result().Cookies()}
	respFresh, rdFresh, cancelFresh := openSSE(freshSess)
	defer func() { cancelFresh(); _ = respFresh.Body.Close() }()
	env.advance(25 * time.Hour)
	readUntilLine(t, rdFresh, "event: session_expired")
	readUntilLine(t, rdFresh, `"reason":"session_expired"`)
}

func TestSplitRateLimitersAndAccountBackoffIsolation(t *testing.T) {
	t.Parallel()
	mockNotify := NewMockNotifyTester(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Notify = mockNotify
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 20, Window: time.Minute, Now: cfg.Now})
		cfg.StepUpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 2, Window: time.Minute, Now: cfg.Now})
		cfg.NotifyTestLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 1, Window: time.Minute, Now: cfg.Now})
	})

	_, secondSess := createAdminSessionWithRole(t, env, "nat-peer", "PeerPassword#123456", auth.RoleOperator)
	_ = secondSess
	ownerSess := env.fastLogin(t)

	// 1. Exhausting /notify/test does NOT block /auth/step-up or /auth/login.
	mockNotify.EXPECT().SendTestNotification(mock.Anything).Return(1, nil).Once()
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/notify/test", nil, ownerSess).Code)
	require.Equal(t, http.StatusTooManyRequests, env.doReq(http.MethodPost, "/api/v1/notify/test", nil, ownerSess).Code)

	stepRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": env.adminPwd}, ownerSess)
	assert.Equal(t, http.StatusOK, stepRec.Code, "exhausted notify limiter must not block step-up")

	// 2. 5 bad passwords for admin trigger per-username exponential backoff (429),
	// while nat-peer on the SAME IP can still log in!
	for i := 0; i < 5; i++ {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
			"username": "admin",
			"password": "WrongPassword#12345",
		}, nil)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	backedOffRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	assert.Equal(t, http.StatusTooManyRequests, backedOffRec.Code)
	assert.NotEmpty(t, backedOffRec.Header().Get("Retry-After"))

	peerLoginRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "nat-peer",
		"password": "PeerPassword#123456",
	}, nil)
	assert.Equal(t, http.StatusOK, peerLoginRec.Code, "per-username backoff must not block distinct user on shared IP")

	// 3. After backoff elapses, valid login succeeds and resets failure counter.
	env.advance(6 * time.Second)
	okRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	assert.Equal(t, http.StatusOK, okRec.Code)
}

func TestSecurityHeadersHSTSCOOPPermissionsPolicy(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TrustProxyClient = true
		cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}
	})

	// 1. Plain HTTP: COOP + Permissions-Policy present, NO HSTS.
	reqPlain := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	reqPlain.RemoteAddr = "10.250.0.2:44321"
	recPlain := httptest.NewRecorder()
	env.srv.ServeHTTP(recPlain, reqPlain)
	assert.Equal(t, http.StatusOK, recPlain.Code)
	assert.Equal(t, "camera=(), microphone=(), geolocation=()", recPlain.Header().Get("Permissions-Policy"))
	assert.Equal(t, "same-origin", recPlain.Header().Get("Cross-Origin-Opener-Policy"))
	assert.Empty(t, recPlain.Header().Get("Strict-Transport-Security"))

	// 2. Untrusted proxy spoofing X-Forwarded-Proto: https -> NO HSTS.
	reqSpoof := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	reqSpoof.RemoteAddr = "198.51.100.50:44321"
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	recSpoof := httptest.NewRecorder()
	env.srv.ServeHTTP(recSpoof, reqSpoof)
	assert.Empty(t, recSpoof.Header().Get("Strict-Transport-Security"))

	// 3. Trusted proxy with X-Forwarded-Proto: https -> HSTS emitted on both API and SPA!
	reqProxyHTTPS := httptest.NewRequest(http.MethodGet, "http://panel.example.com/api/v1/health", nil)
	reqProxyHTTPS.RemoteAddr = "10.250.0.2:44321"
	reqProxyHTTPS.Header.Set("X-Forwarded-Proto", "https")
	recProxyHTTPS := httptest.NewRecorder()
	env.srv.ServeHTTP(recProxyHTTPS, reqProxyHTTPS)
	assert.Equal(t, "max-age=31536000; includeSubDomains", recProxyHTTPS.Header().Get("Strict-Transport-Security"))

	// 4. Direct TLS -> HSTS emitted.
	reqTLS := httptest.NewRequest(http.MethodGet, "https://panel.example.com/", nil)
	reqTLS.TLS = &tls.ConnectionState{}
	recTLS := httptest.NewRecorder()
	env.srv.ServeHTTP(recTLS, reqTLS)
	assert.Equal(t, "max-age=31536000; includeSubDomains", recTLS.Header().Get("Strict-Transport-Security"))
	assert.Equal(t, "same-origin", recTLS.Header().Get("Cross-Origin-Opener-Policy"))
	assert.Equal(t, "camera=(), microphone=(), geolocation=()", recTLS.Header().Get("Permissions-Policy"))
}

func TestHandleRouteUnlistedMethodRequiresAuthAndNeverInvokesHandler(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ownerSess := env.fastLogin(t)

	// Unauthenticated unlisted method on a non-public route -> 401 (never 405 or handler execution).
	reqUnauth := httptest.NewRequest(http.MethodPut, "/api/v1/nodes", nil)
	recUnauth := httptest.NewRecorder()
	env.srv.ServeHTTP(recUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, recUnauth.Code)

	// Authenticated unlisted method -> 405 with Allow header without invoking handler.
	recAuth := env.doReq(http.MethodPut, "/api/v1/nodes", nil, ownerSess)
	assert.Equal(t, http.StatusMethodNotAllowed, recAuth.Code)
	assert.Contains(t, recAuth.Header().Get("Allow"), http.MethodGet)
	assert.Contains(t, recAuth.Header().Get("Allow"), http.MethodPost)

	// Public route unlisted method -> 405 without requiring auth.
	reqPub := httptest.NewRequest(http.MethodDelete, "/api/v1/health", nil)
	recPub := httptest.NewRecorder()
	env.srv.ServeHTTP(recPub, reqPub)
	assert.Equal(t, http.StatusMethodNotAllowed, recPub.Code)
	assert.Equal(t, http.MethodGet, recPub.Header().Get("Allow"))

	// Verify handler is strictly NOT invoked when method is unlisted.
	invoked := false
	mux := http.NewServeMux()
	env.srv.handleRoute(mux, "/api/v1/test-unlisted", routePolicy{http.MethodGet: auth.RoleViewer}, func(w http.ResponseWriter, _ *http.Request) {
		invoked = true
		w.WriteHeader(http.StatusOK)
	})
	recHandler := httptest.NewRecorder()
	reqHandler := httptest.NewRequest(http.MethodPost, "/api/v1/test-unlisted", nil)
	for _, c := range ownerSess.cookies {
		reqHandler.AddCookie(c)
	}
	reqHandler.Header.Set(auth.CSRFHeaderName, ownerSess.csrf)
	mux.ServeHTTP(recHandler, reqHandler)
	assert.Equal(t, http.StatusMethodNotAllowed, recHandler.Code)
	assert.False(t, invoked, "handleRoute must not invoke handler for unlisted method")
}
