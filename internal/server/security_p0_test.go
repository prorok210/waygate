package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestLoginSingleIPTwentyFailuresDoNotLockOutOtherIP(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TrustProxyClient = true
		cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 1000, Window: time.Minute, Now: cfg.Now})
		cfg.LoginBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold:  3,
			BaseDelay:  5 * time.Second,
			Multiplier: 2,
			MaxDelay:   30 * time.Second,
			Now:        cfg.Now,
		})
	})

	doLoginFromIP := func(clientIP, username, password string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"username": username, "password": password})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "10.250.0.2:44321"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://panel.example.com")
		req.Header.Set("X-Forwarded-For", clientIP)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	// Single attacker IP fails 20 times (advancing past its own pair cooldown as needed).
	for range 20 {
		rec := doLoginFromIP("203.0.113.10", "admin", "WrongPass#12345")
		if rec.Code == http.StatusTooManyRequests {
			env.advance(35 * time.Second)
			rec = doLoginFromIP("203.0.113.10", "admin", "WrongPass#12345")
		}
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}

	// Legitimate owner from a different IP logs in immediately with 200.
	okRec := doLoginFromIP("198.51.100.20", "admin", env.adminPwd)
	require.Equal(t, http.StatusOK, okRec.Code, "single attacker IP must not lock out other IPs: %s", okRec.Body.String())
}

func TestRawConfigPolicyOnResetAndPatchAndDeadGetNodePolicyRemoved(t *testing.T) {
	t.Parallel()
	mockNodes := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AllowUnsafeRawConfig = true
		cfg.Nodes = mockNodes
	})
	ctx := context.Background()

	// Dead GET /api/v1/nodes/{id} policy entry is removed and returns 405.
	assert.NotContains(t, env.srv.routePolicies["/api/v1/nodes/{id}"], http.MethodGet)

	rawNode := &store.Node{
		Name:             "raw-n1",
		AgentAddr:        "198.51.100.10:9223",
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeRaw,
		PublicIPv4:       "198.51.100.10",
		RealityMode:      "self_steal",
		RealitySNI:       "raw.example.com",
		CoverTLSPort:     9443,
		DirectPort:       443,
		TransitPort:      8444,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		Enabled:          true,
	}
	require.NoError(t, env.st.CreateNode(ctx, rawNode))
	nodeIDStr := strconv.FormatInt(rawNode.ID, 10)

	// Operator session is blocked from GET /api/v1/nodes/{id} (405), reset on raw node (403), and patch on raw node without config_mode (403).
	opPwd, opHash := getCachedTestAdminCreds(t)
	_ = opPwd
	opAdmin := &store.Admin{
		Username:           "op1",
		Role:               auth.RoleOperator,
		PasswordHash:       opHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          env.currentTime(),
		UpdatedAt:          env.currentTime(),
	}
	require.NoError(t, env.st.CreateAdmin(ctx, opAdmin))
	opSess := &clientSession{csrf: "csrf-op-token-1234567890"}
	opTok := "sess-op-token-1234567890"
	require.NoError(t, env.st.CreateSession(ctx, &store.Session{
		AdminID:    opAdmin.ID,
		TokenHash:  auth.HashToken(opTok),
		CSRFToken:  opSess.csrf,
		ExpiresAt:  env.currentTime().Add(time.Hour),
		LastSeenAt: env.currentTime(),
		CreatedAt:  env.currentTime(),
	}))
	opSess.cookies = []*http.Cookie{
		{Name: auth.SessionCookieName, Value: opTok, Path: "/"},
		{Name: auth.CSRFCookieName, Value: opSess.csrf, Path: "/"},
	}

	assert.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodGet, "/api/v1/nodes/"+nodeIDStr, nil, opSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reset", map[string]any{"apply": false}, opSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{"name": "renamed-raw"}, opSess).Code)

	// Owner without step-up is also blocked on raw-node reset and patch.
	ownerSess := env.fastLogin(t)
	recNoStepUpReset := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reset", map[string]any{"apply": false}, ownerSess)
	assert.Equal(t, http.StatusForbidden, recNoStepUpReset.Code)
	assert.Contains(t, recNoStepUpReset.Body.String(), "step_up_required")

	recNoStepUpPatch := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{"name": "renamed-raw"}, ownerSess)
	assert.Equal(t, http.StatusForbidden, recNoStepUpPatch.Code)
	assert.Contains(t, recNoStepUpPatch.Body.String(), "step_up_required")

	// Owner with active step-up succeeds on reset.
	env.stepUp(t, ownerSess)
	mockNodes.EXPECT().ResetNodeConfig(mock.Anything, rawNode.ID, false).Return(&clustersync.NodeConfigApplyResult{
		CoreType:   core.CoreTypeXray,
		ConfigMode: core.ConfigModeManaged,
		CoreConfig: json.RawMessage(`{}`),
		Node:       rawNode,
	}, nil).Once()
	recOK := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reset", map[string]any{"apply": false}, ownerSess)
	require.Equal(t, http.StatusOK, recOK.Code)
}

func TestOutboundEndpointRateLimitsWithRetryAfter(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 100, Window: time.Minute, Now: cfg.Now})
	})
	sess := env.fastLogin(t)

	// Replace limiters with tight limit=1 for deterministic testing.
	env.srv.mirrorOpLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 1, Window: time.Minute, Now: env.currentTime})
	env.srv.gatewayProbeLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 1, Window: time.Minute, Now: env.currentTime})
	env.srv.providerZonesLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 1, Window: time.Minute, Now: env.currentTime})

	for _, ep := range []struct {
		name string
		path string
		body any
	}{
		{"mirror preflight", "/api/v1/mirrors/preflight", map[string]any{}},
		{"gateway raw probe", "/api/v1/gateways/probe", map[string]any{"raw_config": "x"}},
		{"providers zones", "/api/v1/providers/zones", map[string]any{"kind": "cloudflare", "provider_id": 1}},
	} {
		t.Run(ep.name, func(t *testing.T) {
			first := env.doReq(http.MethodPost, ep.path, ep.body, sess)
			assert.NotEqual(t, http.StatusTooManyRequests, first.Code)
			second := env.doReq(http.MethodPost, ep.path, ep.body, sess)
			assert.Equal(t, http.StatusTooManyRequests, second.Code)
			assert.NotEmpty(t, second.Header().Get("Retry-After"))
		})
	}

	// Verify mirror check and renew share mirrorOpLimiter and return 429 with Retry-After.
	checkRec := env.doReq(http.MethodPost, "/api/v1/mirrors/1/check", nil, sess)
	assert.Equal(t, http.StatusTooManyRequests, checkRec.Code)
	assert.NotEmpty(t, checkRec.Header().Get("Retry-After"))

	renewRec := env.doReq(http.MethodPost, "/api/v1/mirrors/1/renew", nil, sess)
	assert.Equal(t, http.StatusTooManyRequests, renewRec.Code)
	assert.NotEmpty(t, renewRec.Header().Get("Retry-After"))

	gwProbeRec := env.doReq(http.MethodPost, "/api/v1/gateways/1/probe", map[string]any{}, sess)
	assert.Equal(t, http.StatusTooManyRequests, gwProbeRec.Code)
	assert.NotEmpty(t, gwProbeRec.Header().Get("Retry-After"))
}

func TestWriteStoreErrorRedactsDiagnosticSecrets(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	rec := httptest.NewRecorder()
	secretErr := errors.New("pq failed connecting to postgres://admin:SuperSecretPass@198.51.100.5:5432/db with Bearer eyJhbGciOiJIUzI1NiJ9.secret")
	writeStoreError(rec, secretErr, "", "")
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	logged := buf.String()
	assert.NotContains(t, logged, "SuperSecretPass")
	assert.NotContains(t, logged, "eyJhbGciOiJIUzI1NiJ9.secret")
	assert.Contains(t, logged, redact.DiagnosticPlaceholder)
}

func TestRuntimeSettingsUpdatesRedactSubPrefix(t *testing.T) {
	env := newTestEnv(t)
	t.Cleanup(func() { redact.SetSubPrefix("") })

	mgr, err := NewRuntimeSettingsManager(RuntimeSettingsConfig{
		Store: env.st,
		General: clustersync.GeneralSettings{
			SubPrefix: "custom-feed",
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "custom-feed", redact.CurrentSubPrefix())
	assert.NotContains(t, redact.MaskDiagnostic("GET /custom-feed/AbCdEfGhIjKlMnOpQrStUvWx 200", 200), "AbCdEfGhIjKlMnOpQrStUvWx")

	_, err = mgr.UpdateGeneralSettings(context.Background(), UpdateGeneralSettingsRequest{
		ProfileTitle:       "Waygate",
		ProfileUpdateHours: 12,
		SubPrefix:          "rotated-feed",
	})
	require.NoError(t, err)
	assert.Equal(t, "rotated-feed", redact.CurrentSubPrefix())
	assert.NotContains(t, redact.MaskDiagnostic("GET /rotated-feed/AbCdEfGhIjKlMnOpQrStUvWx 200", 200), "AbCdEfGhIjKlMnOpQrStUvWx")
}

func TestLoginGlobalIPsTTLAndEvictionProtection(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{Limit: 10000, Window: time.Minute, Now: cfg.Now})
		cfg.LoginGlobalBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold:  3,
			BaseDelay:  5 * time.Second,
			Multiplier: 2,
			MaxDelay:   30 * time.Second,
			IdleReset:  15 * time.Minute,
			Now:        cfg.Now,
		})
	})

	// Same IP within the backoff window is only counted once.
	assert.True(t, env.srv.markLoginGlobalFailureIP("admin", "198.51.100.1"))
	assert.False(t, env.srv.markLoginGlobalFailureIP("admin", "198.51.100.1"))
	// Second distinct IP increments admin's count and protects admin over single-IP floods.
	assert.True(t, env.srv.markLoginGlobalFailureIP("admin", "198.51.100.2"))

	// Flood maxLoginGlobalTrackedUsers random usernames from a single IP each.
	for i := range maxLoginGlobalTrackedUsers {
		assert.True(t, env.srv.markLoginGlobalFailureIP("rand-user-"+strconv.Itoa(i), "203.0.113.9"))
	}

	// Admin must NOT have been evicted by the 4096 single-IP random usernames.
	env.srv.loginGlobalIPsMu.Lock()
	adminIPs := len(env.srv.loginGlobalIPs["admin"])
	env.srv.loginGlobalIPsMu.Unlock()
	assert.Equal(t, 2, adminIPs, "single-IP username flood must not evict multi-IP tracked admin")

	// Already-seen IP within the window still deduplicates; advancing past IdleReset expires it.
	assert.False(t, env.srv.markLoginGlobalFailureIP("admin", "198.51.100.1"))
	env.advance(16 * time.Minute)
	assert.True(t, env.srv.markLoginGlobalFailureIP("admin", "198.51.100.1"), "expired IP entry must be pruned after backoff window")
}

func TestHandlePutAndDeleteNodeRawConfigPolicy(t *testing.T) {
	t.Parallel()
	mockNodes := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.AllowUnsafeRawConfig = true
		cfg.Nodes = mockNodes
	})
	ctx := context.Background()

	rawNode := &store.Node{
		Name:             "raw-n2",
		AgentAddr:        "198.51.100.12:9223",
		CoreType:         core.CoreTypeXray,
		CoreConfigJSON:   "{}",
		ConfigMode:       core.ConfigModeRaw,
		PublicIPv4:       "198.51.100.12",
		RealityMode:      "self_steal",
		RealitySNI:       "raw2.example.com",
		CoverTLSPort:     9443,
		DirectPort:       443,
		TransitPort:      8444,
		ClientTransport:  "xhttp",
		TransitTransport: "xhttp",
		Enabled:          true,
	}
	require.NoError(t, env.st.CreateNode(ctx, rawNode))
	nodeIDStr := strconv.FormatInt(rawNode.ID, 10)

	_, opHash := getCachedTestAdminCreds(t)
	opAdmin := &store.Admin{
		Username:           "op-raw-test",
		Role:               auth.RoleOperator,
		PasswordHash:       opHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          env.currentTime(),
		UpdatedAt:          env.currentTime(),
	}
	require.NoError(t, env.st.CreateAdmin(ctx, opAdmin))
	opSess := &clientSession{csrf: "csrf-op-raw-1234567890"}
	opTok := "sess-op-raw-1234567890"
	require.NoError(t, env.st.CreateSession(ctx, &store.Session{
		AdminID:    opAdmin.ID,
		TokenHash:  auth.HashToken(opTok),
		CSRFToken:  opSess.csrf,
		ExpiresAt:  env.currentTime().Add(time.Hour),
		LastSeenAt: env.currentTime(),
		CreatedAt:  env.currentTime(),
	}))
	opSess.cookies = []*http.Cookie{
		{Name: auth.SessionCookieName, Value: opTok, Path: "/"},
		{Name: auth.CSRFCookieName, Value: opSess.csrf, Path: "/"},
	}

	// Operator cannot downgrade a raw node to managed via PUT /config or delete a raw node.
	downgradeBody := map[string]any{"config_mode": core.ConfigModeManaged, "apply": false}
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPut, "/api/v1/nodes/"+nodeIDStr+"/config", downgradeBody, opSess).Code)
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, opSess).Code)

	// Owner without step-up also receives step_up_required for both operations.
	ownerSess := env.fastLogin(t)
	putNoStepUp := env.doReq(http.MethodPut, "/api/v1/nodes/"+nodeIDStr+"/config", downgradeBody, ownerSess)
	assert.Equal(t, http.StatusForbidden, putNoStepUp.Code)
	assert.Contains(t, putNoStepUp.Body.String(), "step_up_required")

	delNoStepUp := env.doReq(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, ownerSess)
	assert.Equal(t, http.StatusForbidden, delNoStepUp.Code)
	assert.Contains(t, delNoStepUp.Body.String(), "step_up_required")

	// Owner with active step-up succeeds on both PUT /config downgrade and DELETE.
	env.stepUp(t, ownerSess)
	mockNodes.EXPECT().UpdateNodeConfig(mock.Anything, rawNode.ID, mock.Anything).Return(&clustersync.NodeConfigApplyResult{
		CoreType:   core.CoreTypeXray,
		ConfigMode: core.ConfigModeManaged,
		CoreConfig: json.RawMessage(`{}`),
		Node:       rawNode,
	}, nil).Once()
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodPut, "/api/v1/nodes/"+nodeIDStr+"/config", downgradeBody, ownerSess).Code)
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, ownerSess).Code)

	// Missing node fails closed in GetNodeByID before invoking the node controller.
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPut, "/api/v1/nodes/999999/config", map[string]any{"apply": false}, ownerSess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/config/preview", map[string]any{}, ownerSess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/config/validate", map[string]any{}, ownerSess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/nodes/999999/config/reset", map[string]any{"apply": false}, ownerSess).Code)
}
