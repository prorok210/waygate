package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestStepUpGraceWindowExpiryRecoveryCodeAndSingleAuditRecord(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	nodeRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "stepup-node-1",
		"agent_addr":          "10.250.0.61:9223",
		"public_ipv4":         "198.51.100.61",
		"reality_sni":         "stepup.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, nodeRec.Code, nodeRec.Body.String())
	var node NodeDTO
	require.NoError(t, json.Unmarshal(nodeRec.Body.Bytes(), &node))
	nodeIDStr := strconv.FormatInt(node.ID, 10)

	tok, err := crypto.RandomToken(12)
	require.NoError(t, err)

	// 1. Sensitive routes reject unstepped sessions with 403 step_up_required.
	unsteppedCases := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/admins", map[string]any{"username": "unstepped-op", "password": "Strong!" + tok}},
		{http.MethodDelete, "/api/v1/admins/999", nil},
		{http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}},
		{http.MethodPost, "/api/v1/auth/totp/enable", map[string]any{"code": "123456"}},
		{http.MethodPost, "/api/v1/nodes/" + nodeIDStr + "/config/reveal-secrets", map[string]any{}},
		{http.MethodPost, "/api/v1/nodes/" + nodeIDStr + "/config/preview", map[string]any{"reveal_secrets": true}},
	}
	for _, tc := range unsteppedCases {
		rec := env.doReq(tc.method, tc.path, tc.body, sess)
		require.Equal(t, http.StatusForbidden, rec.Code, "%s %s body=%s", tc.method, tc.path, rec.Body.String())
		var envErr ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envErr))
		assert.Equal(t, "step_up_required", envErr.Code, "%s %s", tc.method, tc.path)
	}

	// 2. Wrong password on step-up returns 400 (keeps session alive).
	badStepUp := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": "wrong-password-123"}, sess)
	require.Equal(t, http.StatusBadRequest, badStepUp.Code)

	// 3. Valid step-up unlocks a 10-minute grace window reflected in /auth/me.
	suRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": env.adminPwd}, sess)
	require.Equal(t, http.StatusOK, suRec.Code, suRec.Body.String())
	assert.Equal(t, "no-store", suRec.Header().Get("Cache-Control"))
	var suResp StepUpResponse
	require.NoError(t, json.Unmarshal(suRec.Body.Bytes(), &suResp))
	assert.True(t, suResp.OK)
	assert.Equal(t, env.currentTime().Add(auth.DefaultStepUpGraceWindow), suResp.StepUpExpiresAt)

	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meRec.Code)
	var meResp MeResponse
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &meResp))
	require.NotNil(t, meResp.StepUpExpiresAt)
	assert.Equal(t, suResp.StepUpExpiresAt, *meResp.StepUpExpiresAt)

	// 4. Multiple consecutive sensitive operations succeed smoothly within the 10-minute grace window.
	createAdm := env.doReq(http.MethodPost, "/api/v1/admins", map[string]any{
		"username": "grace-op",
		"password": "Strong!" + tok,
	}, sess)
	require.Equal(t, http.StatusCreated, createAdm.Code, createAdm.Body.String())
	var op AdminDTO
	require.NoError(t, json.Unmarshal(createAdm.Body.Bytes(), &op))
	opIDStr := strconv.FormatInt(op.ID, 10)

	// Reset password succeeds using active grace window without re-submitting current_password.
	resetRec := env.doReq(http.MethodPost, "/api/v1/admins/"+opIDStr+"/reset-password", map[string]any{
		"new_password": "ResetStrong!" + tok,
	}, sess)
	require.Equal(t, http.StatusOK, resetRec.Code, resetRec.Body.String())

	// Reveal secrets succeeds within the same grace window.
	nc.EXPECT().GetNodeConfig(mock.Anything, node.ID, true).Return(&clustersync.NodeConfigSnapshot{
		NodeID:        node.ID,
		CoreType:      core.CoreTypeXray,
		ConfigMode:    core.ConfigModeManaged,
		CoreConfig:    json.RawMessage(`{}`),
		SecretsMasked: false,
	}, nil).Once()
	revRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/config/reveal-secrets", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, revRec.Code, revRec.Body.String())

	// Delete admin succeeds within the same grace window.
	delRec := env.doReq(http.MethodDelete, "/api/v1/admins/"+opIDStr, nil, sess)
	require.Equal(t, http.StatusOK, delRec.Code, delRec.Body.String())

	// 5. Verify zero duplicate "system" audit rows for admin.create and admin.password.reset.
	createLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "admin.create"})
	require.NoError(t, err)
	require.Len(t, createLogs, 1)
	assert.Equal(t, "admin", createLogs[0].Actor)

	resetLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "admin.password.reset"})
	require.NoError(t, err)
	require.Len(t, resetLogs, 1)
	assert.Equal(t, "admin", resetLogs[0].Actor)

	// 6. Expiry after 10 minutes closes the grace window again.
	env.advance(auth.DefaultStepUpGraceWindow + time.Second)
	meExpiredRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meExpiredRec.Code)
	var meExpired MeResponse
	require.NoError(t, json.Unmarshal(meExpiredRec.Body.Bytes(), &meExpired))
	assert.Nil(t, meExpired.StepUpExpiresAt)

	expiredCreate := env.doReq(http.MethodPost, "/api/v1/admins", map[string]any{
		"username": "expired-op",
		"password": "Strong!" + tok,
	}, sess)
	require.Equal(t, http.StatusForbidden, expiredCreate.Code)
	assert.Contains(t, expiredCreate.Body.String(), "step_up_required")

	// 7. When TOTP is enabled, step-up accepts a single-use recovery code.
	env.stepUp(t, sess)
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, setupRec.Code)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRec.Body.Bytes(), &setupResp))
	code, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	enRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code}, sess)
	require.Equal(t, http.StatusOK, enRec.Code)
	var enResp TOTPEnableResponse
	require.NoError(t, json.Unmarshal(enRec.Body.Bytes(), &enResp))
	rotatedSess := &clientSession{cookies: enRec.Result().Cookies(), csrf: enResp.CSRFToken}

	// Password-only step-up rejected when TOTP is enabled.
	missingCode := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{"password": env.adminPwd}, rotatedSess)
	require.Equal(t, http.StatusBadRequest, missingCode.Code)
	assert.Contains(t, missingCode.Body.String(), "invalid_totp")

	// Single-use recovery code succeeds on step-up.
	recStepUp := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]string{
		"password":  env.adminPwd,
		"totp_code": enResp.RecoveryCodes[0],
	}, rotatedSess)
	require.Equal(t, http.StatusOK, recStepUp.Code, recStepUp.Body.String())
}

func TestRawConfigDisabledByDefaultAndStepUpWhenOptedIn(t *testing.T) {
	t.Parallel()
	// 1. Default AllowUnsafeRawConfig=false blocks every raw config entry point.
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	env.stepUp(t, sess)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	rawCreate := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "raw-blocked-create",
		"agent_addr":          "10.250.0.62:9223",
		"public_ipv4":         "198.51.100.62",
		"config_mode":         "raw",
		"reality_sni":         "raw.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusForbidden, rawCreate.Code, rawCreate.Body.String())
	assert.Contains(t, rawCreate.Body.String(), "raw_config_disabled")

	managedCreate := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "managed-node-for-raw-check",
		"agent_addr":          "10.250.0.63:9223",
		"public_ipv4":         "198.51.100.63",
		"reality_sni":         "raw.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, managedCreate.Code)
	var node NodeDTO
	require.NoError(t, json.Unmarshal(managedCreate.Body.Bytes(), &node))
	nodeIDStr := strconv.FormatInt(node.ID, 10)

	for _, tc := range []struct {
		method string
		path   string
		body   map[string]any
	}{
		{http.MethodPatch, "/api/v1/nodes/" + nodeIDStr, map[string]any{"config_mode": "raw"}},
		{http.MethodPut, "/api/v1/nodes/" + nodeIDStr + "/config", map[string]any{"config_mode": "raw", "config_template": `{}`}},
		{http.MethodPost, "/api/v1/nodes/" + nodeIDStr + "/config/preview", map[string]any{"config_mode": "raw", "config_template": `{}`}},
		{http.MethodPost, "/api/v1/nodes/" + nodeIDStr + "/config/validate", map[string]any{"config_mode": "raw", "config_template": `{}`}},
	} {
		rec := env.doReq(tc.method, tc.path, tc.body, sess)
		require.Equal(t, http.StatusForbidden, rec.Code, "%s %s body=%s", tc.method, tc.path, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "raw_config_disabled")
	}

	// 2. When AllowUnsafeRawConfig=true, raw config mutations still require step-up.
	ncOptIn := NewMockNodeController(t)
	envOptIn := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = ncOptIn
		cfg.AllowUnsafeRawConfig = true
	})
	sessOptIn := envOptIn.fastLogin(t)

	optNodeRec := envOptIn.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "optin-raw-node",
		"agent_addr":          "10.250.0.64:9223",
		"public_ipv4":         "198.51.100.64",
		"reality_sni":         "optin.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sessOptIn)
	require.Equal(t, http.StatusCreated, optNodeRec.Code)
	var optNode NodeDTO
	require.NoError(t, json.Unmarshal(optNodeRec.Body.Bytes(), &optNode))
	optIDStr := strconv.FormatInt(optNode.ID, 10)

	unsteppedRaw := envOptIn.doReq(http.MethodPut, "/api/v1/nodes/"+optIDStr+"/config", map[string]any{
		"config_mode":     "raw",
		"config_template": `{"log":{"loglevel":"warning"}}`,
	}, sessOptIn)
	require.Equal(t, http.StatusForbidden, unsteppedRaw.Code)
	assert.Contains(t, unsteppedRaw.Body.String(), "step_up_required")

	envOptIn.stepUp(t, sessOptIn)
	storedOpt, err := envOptIn.st.GetNodeByID(context.Background(), optNode.ID)
	require.NoError(t, err)
	ncOptIn.EXPECT().UpdateNodeConfig(mock.Anything, optNode.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(&clustersync.NodeConfigApplyResult{
		Node:       storedOpt,
		CoreType:   core.CoreTypeXray,
		ConfigMode: core.ConfigModeRaw,
		CoreConfig: json.RawMessage(`{}`),
	}, nil).Once()
	steppedRaw := envOptIn.doReq(http.MethodPut, "/api/v1/nodes/"+optIDStr+"/config", map[string]any{
		"config_mode":     "raw",
		"config_template": `{"log":{"loglevel":"warning"}}`,
	}, sessOptIn)
	require.Equal(t, http.StatusOK, steppedRaw.Code, steppedRaw.Body.String())
}

func TestMirrorSubProxyDisabledNodeRejectedFailClosed(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "disabled-mirror-node",
		AgentAddr:  "10.250.0.65:9223",
		PublicIPv4: "198.51.100.65",
		Enabled:    false,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	upstreamCalled := false
	subHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalled = true
		w.WriteHeader(http.StatusOK)
	})

	proxyHandler := NewMirrorSubProxyHandler(node.ID, st, subHandler, func() sub.DynamicHandlerConfig {
		return sub.DynamicHandlerConfig{Prefix: "sub"}
	})
	req := httptest.NewRequest(http.MethodGet, "https://mirror.example.com/sub/test-token", nil)
	req.RemoteAddr = "198.51.100.65:443"
	rec := httptest.NewRecorder()

	proxyHandler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.False(t, upstreamCalled, "disabled node must not be allowed to proxy subscriptions")
}
