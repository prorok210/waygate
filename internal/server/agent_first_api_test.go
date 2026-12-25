package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestAgentFirstNodeCRUDProbeAndCoreSwitchAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	// 1. POST /api/v1/nodes/probe-agent validates agent_addr fail-closed and requires auth.
	unauth := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "10.250.0.10:9223"}, nil)
	require.Equal(t, http.StatusUnauthorized, unauth.Code)

	badAddr := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "0.0.0.0:9223"}, sess)
	require.Equal(t, http.StatusBadRequest, badAddr.Code)

	badLinkLocal := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "169.254.1.1:9223"}, sess)
	require.Equal(t, http.StatusBadRequest, badLinkLocal.Code)

	badCtrl := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "10.250.0.10:9223\n"}, sess)
	require.Equal(t, http.StatusBadRequest, badCtrl.Code)

	badScheme := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "https://10.250.0.10:9223"}, sess)
	require.Equal(t, http.StatusBadRequest, badScheme.Code)

	nc.EXPECT().ProbeAgent(mock.Anything, "10.250.0.10:9223").Return(&clustersync.AgentProbeResult{
		AgentAddr:      "10.250.0.10:9223",
		Reachable:      true,
		AgentVersion:   "0.5.0",
		CoreType:       core.CoreTypeNone,
		CoreRunning:    false,
		CoreConfigured: false,
		InstalledCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"},
		},
		Hostname:     "vps-1.example.com",
		OS:           "linux",
		Distro:       "Debian 12",
		Arch:         "amd64",
		DetectedIPv4: "198.51.100.10",
		DetectedIPv6: "2001:db8::10",
		DetectedWGIP: "10.250.0.10",
	}, nil).Once()

	probeRec := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{
		"agent_addr": "10.250.0.10:9223",
	}, sess)
	require.Equal(t, http.StatusOK, probeRec.Code, probeRec.Body.String())
	var probeResp clustersync.AgentProbeResult
	require.NoError(t, json.Unmarshal(probeRec.Body.Bytes(), &probeResp))
	assert.Equal(t, "0.5.0", probeResp.AgentVersion)
	assert.Equal(t, core.CoreTypeNone, probeResp.CoreType)
	assert.False(t, probeResp.CoreConfigured)
	assert.Equal(t, "198.51.100.10", probeResp.DetectedIPv4)
	assert.Equal(t, "10.250.0.10", probeResp.DetectedWGIP)

	// Verify node.probe_agent audit recorded.
	audits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.probe_agent"})
	require.NoError(t, err)
	require.Len(t, audits, 1)

	// 2. Create agent-first node with ONLY name + agent_addr + core_type="none" (no REALITY/ports/IPs).
	badNoneMode := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "bad-none",
		"agent_addr":  "10.250.0.99:9223",
		"core_type":   "none",
		"config_mode": "raw",
	}, sess)
	require.Equal(t, http.StatusBadRequest, badNoneMode.Code)

	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":       "agent-first-node",
		"agent_addr": "10.250.0.10:9223",
		"core_type":  "none",
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var noneDTO NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &noneDTO))
	assert.Equal(t, core.CoreTypeNone, noneDTO.CoreType)
	assert.False(t, noneDTO.CoreConfigured)
	assert.False(t, noneDTO.CoreRunning)
	assert.Empty(t, noneDTO.InstalledCores)
	assert.JSONEq(t, "{}", string(noneDTO.CoreConfig))
	assert.True(t, noneDTO.Enabled)

	nodeIDStr := strconv.FormatInt(noneDTO.ID, 10)

	// 3. Sync and Restart on core_type="none" map ErrCoreNotConfigured -> 409 core_not_configured.
	nc.EXPECT().SyncNode(mock.Anything, noneDTO.ID).Return("", fmt.Errorf("%w: %s", clustersync.ErrCoreNotConfigured, noneDTO.Name)).Once()
	syncRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/sync", nil, sess)
	require.Equal(t, http.StatusConflict, syncRec.Code)
	assert.Contains(t, syncRec.Body.String(), "core_not_configured")

	nc.EXPECT().RestartNode(mock.Anything, noneDTO.ID).Return("", fmt.Errorf("%w: %s", clustersync.ErrCoreNotConfigured, noneDTO.Name)).Once()
	restartRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/restart", nil, sess)
	require.Equal(t, http.StatusConflict, restartRec.Code)
	assert.Contains(t, restartRec.Body.String(), "core_not_configured")

	// 4. GET /api/v1/nodes/{id}/config on core_type="none" returns 200 with in_sync: true.
	nc.EXPECT().GetNodeConfig(mock.Anything, noneDTO.ID, false).Return(&clustersync.NodeConfigSnapshot{
		NodeID:        noneDTO.ID,
		CoreType:      core.CoreTypeNone,
		ConfigMode:    core.ConfigModeManaged,
		CoreConfig:    json.RawMessage(`{}`),
		InSync:        true,
		SecretsMasked: true,
	}, nil).Once()
	cfgRec := env.doReq(http.MethodGet, "/api/v1/nodes/"+nodeIDStr+"/config", nil, sess)
	require.Equal(t, http.StatusOK, cfgRec.Code)
	assert.Contains(t, cfgRec.Body.String(), `"core_type":"none"`)
	assert.Contains(t, cfgRec.Body.String(), `"in_sync":true`)

	// 5. POST /api/v1/nodes/{id}/core/switch: invalid core_type -> 400, unavailable -> 409, conflict -> 409, success -> 200 + audit.
	badSwitch := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "invalid"}, sess)
	require.Equal(t, http.StatusBadRequest, badSwitch.Code)

	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeHAProxy).Return(nil, fmt.Errorf("%w: haproxy missing", clustersync.ErrCoreUnavailable)).Once()
	unavailRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "haproxy"}, sess)
	require.Equal(t, http.StatusConflict, unavailRec.Code)
	assert.Contains(t, unavailRec.Body.String(), "core_unavailable")

	// Agent *proto.APIError message is forwarded sanitized in 502 response.
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeNone).Return(nil, &proto.APIError{
		StatusCode: http.StatusInternalServerError,
		Code:       "activate_error",
		Message:    "supervisor: stop xray failed: permission denied",
	}).Once()
	apiFailRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "none"}, sess)
	require.Equal(t, http.StatusBadGateway, apiFailRec.Code)
	assert.Contains(t, apiFailRec.Body.String(), "failed to switch node core: supervisor: stop xray failed: permission denied")

	// Secrets inside *proto.APIError are redacted.
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeNone).Return(nil, &proto.APIError{
		StatusCode: http.StatusInternalServerError,
		Code:       "activate_error",
		Message:    "Authorization: Bearer secret-switch-token",
	}).Once()
	secretFailRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "none"}, sess)
	require.Equal(t, http.StatusBadGateway, secretFailRec.Code)
	assert.NotContains(t, secretFailRec.Body.String(), "secret-switch-token")
	assert.Contains(t, secretFailRec.Body.String(), "[redacted]")

	// Raw non-APIError DB/transport errors return generic message without leaking internals.
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeNone).Return(nil, errors.New("pq: relation nodes failed at 10.250.0.5:5432")).Once()
	rawFailRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "none"}, sess)
	require.Equal(t, http.StatusBadGateway, rawFailRec.Code)
	assert.Contains(t, rawFailRec.Body.String(), `"error":"failed to switch node core"`)
	assert.NotContains(t, rawFailRec.Body.String(), "10.250.0.5")
	assert.NotContains(t, rawFailRec.Body.String(), "relation nodes")

	switchedStoreNode := store.Node{
		ID:                 noneDTO.ID,
		Name:               noneDTO.Name,
		AgentAddr:          noneDTO.AgentAddr,
		CoreType:           core.CoreTypeXray,
		CoreConfigJSON:     "{}",
		ConfigMode:         core.ConfigModeManaged,
		AgentVersion:       "0.5.0",
		InstalledCoresJSON: `[{"type":"xray","available":true,"version":"25.5.1"}]`,
		CoreRunning:        true,
		LastCoreVersion:    "25.5.1",
		LastXrayVersion:    "25.5.1",
		Enabled:            true,
	}
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeXray).Return(&clustersync.CoreSwitchResult{
		Node:             &switchedStoreNode,
		NodeID:           noneDTO.ID,
		PreviousCoreType: core.CoreTypeNone,
		CoreType:         core.CoreTypeXray,
		StoppedPrevious:  false,
		Active:           true,
		CoreVersion:      "25.5.1",
		InstalledCores:   []proto.InstalledCoreInfo{{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"}},
	}, nil).Once()

	okSwitch := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{"core_type": "xray"}, sess)
	require.Equal(t, http.StatusOK, okSwitch.Code, okSwitch.Body.String())
	var swResp NodeCoreSwitchResponse
	require.NoError(t, json.Unmarshal(okSwitch.Body.Bytes(), &swResp))
	assert.True(t, swResp.OK)
	assert.Equal(t, core.CoreTypeNone, swResp.PreviousCoreType)
	assert.Equal(t, core.CoreTypeXray, swResp.CoreType)
	assert.True(t, swResp.Active)
	assert.True(t, swResp.Node.CoreConfigured)
	assert.True(t, swResp.Node.CoreRunning)

	switchAudits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.core.switch"})
	require.NoError(t, err)
	require.Len(t, switchAudits, 1)

	// 6. PATCH /api/v1/nodes/{id} changing core_type coordinates via SwitchNodeCore when s.nodes is wired!
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeHAProxy).Return(nil, errors.New("agent down")).Once()
	patchFail := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusBadGateway, patchFail.Code)
	storedAfterFail, err := env.st.GetNodeByID(context.Background(), noneDTO.ID)
	require.NoError(t, err)
	assert.Equal(t, core.CoreTypeNone, storedAfterFail.CoreType, "DB must not mutate when agent ActivateCore fails")

	// When SwitchNodeCore succeeds during PATCH, DB updates and defers restart to explicit Apply (no hidden SyncNode).
	haStoreNode := switchedStoreNode
	haStoreNode.CoreType = core.CoreTypeHAProxy
	nc.EXPECT().SwitchNodeCore(mock.Anything, noneDTO.ID, core.CoreTypeHAProxy).Return(&clustersync.CoreSwitchResult{
		Node:             &haStoreNode,
		NodeID:           noneDTO.ID,
		PreviousCoreType: core.CoreTypeNone,
		CoreType:         core.CoreTypeHAProxy,
		Active:           true,
	}, nil).Once()
	patchOK := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusOK, patchOK.Code, patchOK.Body.String())
	var patchedDTO NodeDTO
	require.NoError(t, json.Unmarshal(patchOK.Body.Bytes(), &patchedDTO))
	assert.Equal(t, core.CoreTypeHAProxy, patchedDTO.CoreType)
	assert.True(t, patchedDTO.CoreConfigured)
}

func TestPatchCoreTypeWithoutNodeControllerPreservesOfflineUnitTests(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t) // s.nodes == nil
	sess := env.fastLogin(t)

	// Omitting core_type still defaults to xray (backward compatible).
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "compat-node",
		"agent_addr":          "10.250.0.50:9223",
		"public_ipv4":         "198.51.100.50",
		"reality_sni":         "compat.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var dto NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
	assert.Equal(t, core.CoreTypeXray, dto.CoreType)
	assert.True(t, dto.CoreConfigured)

	// PATCH core_type to "none" works cleanly even when s.nodes == nil.
	patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(dto.ID, 10), map[string]any{
		"core_type": "none",
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, patchRec.Body.String())
	var patched NodeDTO
	require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &patched))
	assert.Equal(t, core.CoreTypeNone, patched.CoreType)
	assert.False(t, patched.CoreConfigured)

	// POST /probe-agent and POST /core/switch return 503 when s.nodes == nil.
	probe503 := env.doReq(http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{"agent_addr": "10.250.0.50:9223"}, sess)
	require.Equal(t, http.StatusServiceUnavailable, probe503.Code)
	sw503 := env.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(dto.ID, 10)+"/core/switch", map[string]any{"core_type": "xray"}, sess)
	require.Equal(t, http.StatusServiceUnavailable, sw503.Code)
}

func TestPatchNodeCoreSwitchPrevalidationAndRollbackOnUpdateFailure(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	other := &store.Node{
		Name:      "peer-existing",
		AgentAddr: "10.250.0.61:9223",
		CoreType:  core.CoreTypeNone,
		Enabled:   true,
	}
	require.NoError(t, env.st.CreateNode(ctx, other))

	mainNode := &store.Node{
		Name:      "patch-rollback-node",
		AgentAddr: "10.250.0.62:9223",
		CoreType:  core.CoreTypeNone,
		Enabled:   true,
	}
	require.NoError(t, env.st.CreateNode(ctx, mainNode))
	nodeIDStr := strconv.FormatInt(mainNode.ID, 10)

	// 1. Pre-checks reject duplicate name and invalid dns_provider_id BEFORE touching SwitchNodeCore!
	dupRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"name":      other.Name,
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusConflict, dupRec.Code, dupRec.Body.String())

	badDNSRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"dns_provider_id": 99999,
		"core_type":       "haproxy",
	}, sess)
	require.Equal(t, http.StatusBadRequest, badDNSRec.Code, badDNSRec.Body.String())

	// 2. If UpdateNode fails AFTER fallback SwitchNodeCore(haproxy) succeeds (simulated via a
	//    concurrent conflicting node inserted during the switch RPC), handlePatchNode MUST
	//    roll back the live agent via SwitchNodeCore(none) and preserve DB state.
	switchedHA := *mainNode
	switchedHA.CoreType = core.CoreTypeHAProxy
	nc.EXPECT().SwitchNodeCore(mock.Anything, mainNode.ID, core.CoreTypeHAProxy).RunAndReturn(
		func(rctx context.Context, _ int64, _ string) (*clustersync.CoreSwitchResult, error) {
			require.NoError(t, env.st.CreateNode(rctx, &store.Node{
				Name:      "raced-patch-name",
				AgentAddr: "10.250.0.69:9223",
				CoreType:  core.CoreTypeNone,
				Enabled:   true,
			}))
			return &clustersync.CoreSwitchResult{
				Node:             &switchedHA,
				NodeID:           mainNode.ID,
				PreviousCoreType: core.CoreTypeNone,
				CoreType:         core.CoreTypeHAProxy,
				Active:           true,
			}, nil
		},
	).Once()
	nc.EXPECT().SwitchNodeCore(mock.Anything, mainNode.ID, core.CoreTypeNone).Return(&clustersync.CoreSwitchResult{
		Node:             mainNode,
		NodeID:           mainNode.ID,
		PreviousCoreType: core.CoreTypeHAProxy,
		CoreType:         core.CoreTypeNone,
		Active:           true,
	}, nil).Once()

	racedRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"name":      "raced-patch-name",
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusConflict, racedRec.Code, racedRec.Body.String())

	reloaded, err := env.st.GetNodeByID(ctx, mainNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "patch-rollback-node", reloaded.Name)
	assert.Equal(t, core.CoreTypeNone, reloaded.CoreType)
}

func TestNodeCoreSwitchRoutingProfileConflict(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:      "rp-conflict-node",
		AgentAddr: "10.250.0.71:9223",
		CoreType:  core.CoreTypeXray,
		Enabled:   true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	prof := &store.RoutingProfile{
		Name:      "xray-rp-guard",
		CoreType:  core.CoreTypeXray,
		RulesJSON: `[{"action":"direct","domains":["example.com"]}]`,
		Enabled:   true,
	}
	require.NoError(t, env.st.CreateRoutingProfile(ctx, prof))
	require.NoError(t, env.st.ReplaceNodeRoutingProfiles(ctx, node.ID, []store.NodeRoutingProfile{
		{ProfileID: prof.ID, Priority: 1},
	}))

	// POST /core/switch must return 409 BEFORE calling s.nodes.SwitchNodeCore.
	nodeIDStr := strconv.FormatInt(node.ID, 10)
	rec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/core/switch", map[string]any{
		"core_type": core.CoreTypeHAProxy,
	}, sess)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "routing profile")
	nc.AssertNotCalled(t, "SwitchNodeCore", mock.Anything, mock.Anything, mock.Anything)

	// Racing persistence conflicts must map to 409 with accurate message (never 502 or duplicate-name).
	rpErr := fmt.Errorf("store: update node: %w: %w: bound profile", store.ErrConflict, store.ErrRoutingProfileCoreTypeConflict)

	w1 := httptest.NewRecorder()
	env.srv.writeCoreSwitchError(w1, rpErr)
	require.Equal(t, http.StatusConflict, w1.Code, w1.Body.String())
	assert.Contains(t, w1.Body.String(), "routing profile")
	assert.NotContains(t, w1.Body.String(), "node_core_switch_failed")

	w2 := httptest.NewRecorder()
	env.srv.writeCoreSwitchError(w2, store.ErrConflict)
	require.Equal(t, http.StatusConflict, w2.Code, w2.Body.String())
	assert.NotContains(t, w2.Body.String(), "node_core_switch_failed")

	w3 := httptest.NewRecorder()
	writeNodeMutationStoreError(w3, rpErr, "node not found", "node with this name already exists")
	require.Equal(t, http.StatusConflict, w3.Code, w3.Body.String())
	assert.Contains(t, w3.Body.String(), "routing profile")
	assert.NotContains(t, w3.Body.String(), "already exists")
}
