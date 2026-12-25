package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

func TestListCoresAndMultiCoreNodeCRUDAndChainConflict(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	// 1. GET /api/v1/cores requires auth and returns registered drivers with schema metadata.
	unauth := env.doReq(http.MethodGet, "/api/v1/cores", nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauth.Code)

	coresRec := env.doReq(http.MethodGet, "/api/v1/cores", nil, sess)
	require.Equal(t, http.StatusOK, coresRec.Code, coresRec.Body.String())
	var coresResp listCoresResponse
	require.NoError(t, json.Unmarshal(coresRec.Body.Bytes(), &coresResp))
	require.Len(t, coresResp.Items, 3)

	byType := map[string]CoreSpecDTO{}
	for _, item := range coresResp.Items {
		byType[item.Type] = item
	}
	require.Contains(t, byType, core.CoreTypeHAProxy)
	require.Contains(t, byType, core.CoreTypeSingbox)
	require.Contains(t, byType, core.CoreTypeXray)
	assert.True(t, byType[core.CoreTypeHAProxy].Capabilities.SupportsL4Passthrough)
	assert.False(t, byType[core.CoreTypeHAProxy].Capabilities.SupportsLiveUserSync)
	assert.True(t, byType[core.CoreTypeHAProxy].Capabilities.SupportsGracefulReload)
	assert.NotEmpty(t, byType[core.CoreTypeHAProxy].DefaultConfig)
	assert.NotEmpty(t, byType[core.CoreTypeHAProxy].Fields)

	assert.True(t, byType[core.CoreTypeSingbox].Capabilities.SupportsClientTermination)
	assert.False(t, byType[core.CoreTypeSingbox].Capabilities.SupportsL4Passthrough)
	assert.False(t, byType[core.CoreTypeSingbox].Capabilities.SupportsLiveUserSync)
	assert.True(t, byType[core.CoreTypeSingbox].Capabilities.SupportsTrafficStats)
	assert.False(t, byType[core.CoreTypeSingbox].Capabilities.SupportsGracefulReload)
	assert.True(t, byType[core.CoreTypeSingbox].Capabilities.SupportsRawTemplate)
	assert.NotEmpty(t, byType[core.CoreTypeSingbox].DefaultConfig)
	assert.Equal(t, driversingbox.SingboxDefaultURLTestInterval, byType[core.CoreTypeSingbox].DefaultConfig["urltest_interval"])
	tolRaw, ok := byType[core.CoreTypeSingbox].DefaultConfig["urltest_tolerance"].(float64)
	require.True(t, ok)
	assert.Equal(t, driversingbox.SingboxDefaultURLTestTolerance, int(tolRaw))
	assert.NotEmpty(t, byType[core.CoreTypeSingbox].Fields)

	assert.True(t, byType[core.CoreTypeXray].Capabilities.SupportsClientTermination)
	assert.True(t, byType[core.CoreTypeXray].Capabilities.SupportsLiveUserSync)
	assert.NotEmpty(t, byType[core.CoreTypeXray].DefaultConfig)
	assert.NotEmpty(t, byType[core.CoreTypeXray].Fields)

	// 2. Create haproxy node without REALITY keys or REALITY SNI/dest.
	haRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "edge-ha-1",
		"agent_addr":  "10.250.0.10:9223",
		"core_type":   "haproxy",
		"public_ipv4": "198.51.100.10",
		"core_config": map[string]any{
			"send_proxy_v2":       true,
			"default_listen_port": 443,
		},
	}, sess)
	require.Equal(t, http.StatusCreated, haRec.Code, haRec.Body.String())
	var haDTO NodeDTO
	require.NoError(t, json.Unmarshal(haRec.Body.Bytes(), &haDTO))
	assert.Equal(t, core.CoreTypeHAProxy, haDTO.CoreType)
	assert.Equal(t, core.ConfigModeManaged, haDTO.ConfigMode)
	assert.Contains(t, string(haDTO.CoreConfig), `"send_proxy_v2":true`)

	// 3. Create xray node with core_config -> syncs bidirectionally into legacy fields.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	xrayRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-xray-1",
		"agent_addr":          "10.250.0.11:9223",
		"core_type":           "xray",
		"public_ipv4":         "198.51.100.11",
		"reality_sni":         "exit.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"core_config": map[string]any{
			"client_transport":   "ws",
			"ws_path":            "/ws-edge",
			"exit_sni_mux":       true,
			"direct_port":        8443,
			"client_fingerprint": "chrome",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, xrayRec.Code, xrayRec.Body.String())
	var xrayDTO NodeDTO
	require.NoError(t, json.Unmarshal(xrayRec.Body.Bytes(), &xrayDTO))
	assert.Equal(t, core.CoreTypeXray, xrayDTO.CoreType)
	assert.True(t, xrayDTO.ExitSNIMux)
	assert.Equal(t, 8443, xrayDTO.DirectPort)
	assert.Contains(t, string(xrayDTO.CoreConfig), `"client_transport":"ws"`)

	// 4. Legacy PATCH updates core_config bidirectionally without triggering a silent SyncNode restart.
	patchLegacyRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(xrayDTO.ID, 10), map[string]any{
		"client_transport": "vision",
	}, sess)
	require.Equal(t, http.StatusOK, patchLegacyRec.Code, patchLegacyRec.Body.String())
	var patchedXray NodeDTO
	require.NoError(t, json.Unmarshal(patchLegacyRec.Body.Bytes(), &patchedXray))
	assert.Equal(t, topology.ClientTransportVision, patchedXray.ClientTransport)
	assert.Contains(t, string(patchedXray.CoreConfig), `"client_transport":"vision"`)

	// 5. Create enabled direct chain on xrayDTO, then attempt core_type switch to haproxy -> 409 Conflict!
	require.NoError(t, env.st.CreateChain(context.Background(), &store.Chain{
		Name:       "active-xray-direct",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &xrayDTO.ID, TransitFamily: topology.TransitFamilyIPv4},
		},
	}))

	conflictRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(xrayDTO.ID, 10), map[string]any{
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusConflict, conflictRec.Code, conflictRec.Body.String())
}

func TestNodeConfigEndpointsAndRevealSecretsAudit(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "cfg-node-1",
		"agent_addr":          "10.250.0.30:9223",
		"public_ipv4":         "198.51.100.30",
		"reality_sni":         "cfg.example.com",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	nodePath := "/api/v1/nodes/" + strconv.FormatInt(created.ID, 10) + "/config"

	// 1. Any reveal_secrets query param on GET /config is rejected with 400 (secrets require POST + step-up).
	for _, rawVal := range []string{"maybe", "true", "false"} {
		badQuery := env.doReq(http.MethodGet, nodePath+"?reveal_secrets="+rawVal, nil, sess)
		require.Equal(t, http.StatusBadRequest, badQuery.Code, "GET /config?reveal_secrets=%s must be rejected", rawVal)
	}

	// 2. GET /config (masked) -> 200, Cache-Control: no-store, NO reveal_secrets audit log.
	nc.EXPECT().GetNodeConfig(mock.Anything, created.ID, false).Return(&clustersync.NodeConfigSnapshot{
		NodeID:         created.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeManaged,
		CoreConfig:     json.RawMessage(`{"client_transport":"xhttp"}`),
		RenderedConfig: `{"privateKey":"[REDACTED]"}`,
		DeployedConfig: `{"privateKey":"[REDACTED]"}`,
		RenderedHash:   "aaa",
		DeployedHash:   "aaa",
		InSync:         true,
		SecretsMasked:  true,
	}, nil).Once()
	maskedRec := env.doReq(http.MethodGet, nodePath, nil, sess)
	require.Equal(t, http.StatusOK, maskedRec.Code)
	assert.Equal(t, "no-store", maskedRec.Header().Get("Cache-Control"))

	// 3. POST /config/reveal-secrets without step-up -> 403 step_up_required; after step-up -> 200 + mandatory audit log.
	unsteppedRec := env.doReq(http.MethodPost, nodePath+"/reveal-secrets", map[string]any{}, sess)
	require.Equal(t, http.StatusForbidden, unsteppedRec.Code)
	assert.Contains(t, unsteppedRec.Body.String(), "step_up_required")

	env.fastStepUp(t, sess)
	nc.EXPECT().GetNodeConfig(mock.Anything, created.ID, true).Return(&clustersync.NodeConfigSnapshot{
		NodeID:         created.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeManaged,
		CoreConfig:     json.RawMessage(`{"client_transport":"xhttp"}`),
		RenderedConfig: `{"privateKey":"revealed"}`,
		DeployedConfig: `{"privateKey":"revealed"}`,
		RenderedHash:   "aaa",
		DeployedHash:   "aaa",
		InSync:         true,
		SecretsMasked:  false,
	}, nil).Once()
	revealedRec := env.doReq(http.MethodPost, nodePath+"/reveal-secrets", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, revealedRec.Code, revealedRec.Body.String())
	assert.Equal(t, "no-store", revealedRec.Header().Get("Cache-Control"))

	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.config.reveal_secrets"})
	require.NoError(t, err)
	require.Len(t, logs, 1)

	// 4. POST /config/preview & /config/validate & PUT /config & POST /config/reset.
	nc.EXPECT().PreviewNodeConfig(mock.Anything, created.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(&clustersync.NodeConfigPreview{
		NodeID:         created.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeTemplate,
		CoreConfig:     json.RawMessage(`{}`),
		RenderedConfig: `{"log":{"loglevel":"info"}}`,
		RenderedHash:   "bbb",
		StructuralHash: "ccc",
		ConfigFormat:   core.FormatJSON,
		SecretsMasked:  true,
	}, nil).Once()
	prevRec := env.doReq(http.MethodPost, nodePath+"/preview", map[string]any{
		"config_mode":     "template",
		"config_template": `{"log":{"loglevel":"info"}}`,
	}, sess)
	require.Equal(t, http.StatusOK, prevRec.Code)

	agentValid := true
	nc.EXPECT().ValidateNodeConfig(mock.Anything, created.ID, mock.MatchedBy(func(c clustersync.NodeConfigCandidate) bool {
		return c.DryRunAgent
	})).Return(&clustersync.NodeConfigValidation{
		Valid:        true,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeManaged,
		RenderedHash: "bbb",
		AgentChecked: true,
		AgentValid:   &agentValid,
	}, nil).Once()
	valRec := env.doReq(http.MethodPost, nodePath+"/validate", map[string]any{
		"dry_run_agent": true,
	}, sess)
	require.Equal(t, http.StatusOK, valRec.Code)

	storedNode, err := env.st.GetNodeByID(context.Background(), created.ID)
	require.NoError(t, err)
	nc.EXPECT().UpdateNodeConfig(mock.Anything, created.ID, mock.MatchedBy(func(c clustersync.NodeConfigCandidate) bool {
		return c.Apply && c.ConfigMode != nil && *c.ConfigMode == core.ConfigModeTemplate
	})).Return(&clustersync.NodeConfigApplyResult{
		Node:         storedNode,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeTemplate,
		CoreConfig:   json.RawMessage(`{}`),
		RenderedHash: "ddd",
		Applied:      true,
		AppliedHash:  "ddd",
	}, nil).Once()
	updRec := env.doReq(http.MethodPut, nodePath, map[string]any{
		"config_mode":     "template",
		"config_template": `{"log":{"loglevel":"info"}}`,
		"apply":           true,
	}, sess)
	require.Equal(t, http.StatusOK, updRec.Code, updRec.Body.String())

	// Conflict error maps to 409 Conflict cleanly.
	nc.EXPECT().UpdateNodeConfig(mock.Anything, created.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(nil, clustersync.ErrConfigConflict).Once()
	confRec := env.doReq(http.MethodPut, nodePath, map[string]any{
		"core_type": "haproxy",
	}, sess)
	require.Equal(t, http.StatusConflict, confRec.Code)

	// Reset maps cleanly and emits node.config.reset audit entry.
	nc.EXPECT().ResetNodeConfig(mock.Anything, created.ID, true).Return(&clustersync.NodeConfigApplyResult{
		Node:         storedNode,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeManaged,
		CoreConfig:   json.RawMessage(`{}`),
		RenderedHash: "eee",
		Applied:      true,
		AppliedHash:  "eee",
	}, nil).Once()
	resetRec := env.doReq(http.MethodPost, nodePath+"/reset", map[string]any{"apply": true}, sess)
	require.Equal(t, http.StatusOK, resetRec.Code)

	resetLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.config.reset"})
	require.NoError(t, err)
	require.Len(t, resetLogs, 1)
}

func TestCoreSettingsGetUpdateAndValidation(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// 1. Default fingerprint is firefox.
	getRec := env.doReq(http.MethodGet, "/api/v1/settings", nil, sess)
	require.Equal(t, http.StatusOK, getRec.Code, getRec.Body.String())
	var defDTO CoreSettingsDTO
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &defDTO))
	assert.Equal(t, topology.DefaultFingerprint, defDTO.DefaultFingerprint)
	assert.Equal(t, topology.DefaultXHTTPPath, defDTO.XHTTPPath)
	assert.Equal(t, topology.DefaultXHTTPMode, defDTO.XHTTPMode)
	assert.Equal(t, topology.DefaultXPaddingBytes, defDTO.XPaddingBytes)

	// 2. Fail-closed validation rejects bad fingerprint, bad xhttp_mode, and broken client templates.
	for _, badBody := range []map[string]any{
		{"default_fingerprint": "bad fp!"},
		{"xhttp_mode": "invalid-mode"},
		{"clash_template": ":\n  - [unclosed yaml"},
		{"singbox_template": "{not valid json"},
		{"xray_json_template": "{not valid json"},
	} {
		badRec := env.doReq(http.MethodPut, "/api/v1/settings", badBody, sess)
		require.Equal(t, http.StatusBadRequest, badRec.Code, "expected 400 for %v, got %d (%s)", badBody, badRec.Code, badRec.Body.String())
	}

	// 3. Valid update persists core defaults & valid client templates cleanly.
	putRec := env.doReq(http.MethodPut, "/api/v1/settings", map[string]any{
		"default_fingerprint": "chrome",
		"xhttp_path":          "/v2-edge",
		"xhttp_mode":          "packet-up",
		"x_padding_bytes":     "200-900",
		"clash_template":      "mixed-port: 7890\n",
		"singbox_template":    `{"log":{"level":"warn"}}`,
		"xray_json_template":  `{"log":{"loglevel":"warning"}}`,
	}, sess)
	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())
	var updated CoreSettingsDTO
	require.NoError(t, json.Unmarshal(putRec.Body.Bytes(), &updated))
	assert.Equal(t, "chrome", updated.DefaultFingerprint)
	assert.Equal(t, "/v2-edge", updated.XHTTPPath)
	assert.Equal(t, "packet-up", updated.XHTTPMode)
	assert.Equal(t, "200-900", updated.XPaddingBytes)
	assert.Equal(t, "mixed-port: 7890\n", updated.ClashTemplate)

	// Verify persisted across GET.
	getAfter := env.doReq(http.MethodGet, "/api/v1/settings", nil, sess)
	require.Equal(t, http.StatusOK, getAfter.Code)
	var afterDTO CoreSettingsDTO
	require.NoError(t, json.Unmarshal(getAfter.Body.Bytes(), &afterDTO))
	assert.Equal(t, updated, afterDTO)

	// Verify audit event recorded.
	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "settings.core.update"})
	require.NoError(t, err)
	require.Len(t, logs, 1)
}

func TestPatchNodeSNICollisionWithPeerChainReturns409(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	kp1, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kp2, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	encPriv1, err := env.box.EncryptString(kp1.PrivateKey)
	require.NoError(t, err)
	encPriv2, err := env.box.EncryptString(kp2.PrivateKey)
	require.NoError(t, err)
	pub1, sid1 := kp1.PublicKey, "aabbcc01"
	pub2, sid2 := kp2.PublicKey, "aabbcc02"

	haNode := &store.Node{
		Name:           "ha-entry-sni",
		AgentAddr:      "10.250.0.40:9223",
		CoreType:       core.CoreTypeHAProxy,
		CoreConfigJSON: `{"default_listen_port":443,"sni_routing_mode":"auto","send_proxy_v2":false}`,
		ConfigMode:     core.ConfigModeManaged,
		PublicIPv4:     "198.51.100.40",
		Enabled:        true,
	}
	xr1 := &store.Node{
		Name:                 "xr-peer-1",
		AgentAddr:            "10.250.0.41:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       "{}",
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.41",
		WGIP:                 "10.250.0.41",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "one.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv1,
		RealityPublicKey:     pub1,
		RealityShortID:       sid1,
		Enabled:              true,
	}
	xr2 := &store.Node{
		Name:                 "xr-peer-2",
		AgentAddr:            "10.250.0.42:9223",
		CoreType:             core.CoreTypeXray,
		CoreConfigJSON:       "{}",
		ConfigMode:           core.ConfigModeManaged,
		PublicIPv4:           "198.51.100.42",
		WGIP:                 "10.250.0.42",
		RealityMode:          topology.RealityModeSelfSteal,
		RealitySNI:           "two.example.com",
		CoverTLSPort:         9443,
		ClientTransport:      topology.ClientTransportXHTTP,
		TransitTransport:     topology.TransitTransportXHTTP,
		RealityPrivateKeyEnc: encPriv2,
		RealityPublicKey:     pub2,
		RealityShortID:       sid2,
		Enabled:              true,
	}
	require.NoError(t, env.st.CreateNode(ctx, haNode))
	require.NoError(t, env.st.CreateNode(ctx, xr1))
	require.NoError(t, env.st.CreateNode(ctx, xr2))

	require.NoError(t, env.st.CreateChain(ctx, &store.Chain{
		Name:       "ha-chain-one",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xr1.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "11111111-1111-4111-8111-111111111111"},
		},
	}))
	require.NoError(t, env.st.CreateChain(ctx, &store.Chain{
		Name:       "ha-chain-two",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &haNode.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &xr2.ID, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "22222222-2222-4222-8222-222222222222"},
		},
	}))

	// Legacy reality_sni collision with peer enabled chain C2 must return 409 Conflict.
	rec := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", xr1.ID), map[string]any{
		"reality_sni": "two.example.com",
	}, sess)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())

	// core_config.reality_sni collision with peer enabled chain C2 must also return 409 Conflict.
	recCore := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", xr1.ID), map[string]any{
		"core_config": map[string]any{
			"reality_sni": "two.example.com",
		},
	}, sess)
	require.Equal(t, http.StatusConflict, recCore.Code, recCore.Body.String())

	// Distinct non-colliding SNI succeeds cleanly.
	recOK := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", xr1.ID), map[string]any{
		"reality_sni": "unique.example.com",
	}, sess)
	require.Equal(t, http.StatusOK, recOK.Code, recOK.Body.String())
}

func TestXrayTLSCDNAndXHTTPSplitConfigAndPreviewAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Create a loopback-only "none" node with public_domain and NO public IPs, plus a chain on hop 0.
	noneNode := &store.Node{
		Name:             "cf-loopback-api",
		AgentAddr:        "10.250.0.61:9223",
		CoreType:         core.CoreTypeXray,
		ConfigMode:       core.ConfigModeManaged,
		PublicDomain:     "cf-api.example.com",
		CoreConfigJSON:   `{"security_mode":"none","none_listen_addr":"127.0.0.1","cdn_host":"edge-api.example.com","cdn_port":443,"tls_sni":"cf-api.example.com","tls_alpn":["h2"],"client_transport":"xhttp"}`,
		ClientTransport:  topology.ClientTransportXHTTP,
		TransitTransport: topology.TransitTransportXHTTP,
		DirectPort:       8443,
		TransitPort:      8444,
		CoverTLSPort:     9443,
		Enabled:          true,
	}
	require.NoError(t, env.st.CreateNode(ctx, noneNode))
	require.NoError(t, env.st.CreateChain(ctx, &store.Chain{
		Name:       "cf-loopback-chain",
		Label:      "CF Edge",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &noneNode.ID}},
	}))

	// 1. PATCH on hop-0 loopback "none" node without public IPs succeeds (consistent with chains.go and core/graph.go).
	nc.EXPECT().SyncNode(mock.Anything, noneNode.ID).Return("sha256:cf-synced", nil).Maybe()
	patchRec := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/nodes/%d", noneNode.ID), map[string]any{
		"host_label_base": "CF Updated",
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, patchRec.Body.String())

	// 2. POST /config/preview returns rendered config + subscription_previews for TLS + XHTTP Split.
	nc.EXPECT().PreviewNodeConfig(mock.Anything, noneNode.ID, mock.Anything).RunAndReturn(
		func(_ context.Context, _ int64, req clustersync.NodeConfigCandidate) (*clustersync.NodeConfigPreview, error) {
			require.NotNil(t, req.CoreType)
			require.NotNil(t, req.ConfigMode)
			require.NotNil(t, req.CoreConfig)
			return &clustersync.NodeConfigPreview{
				NodeID:         noneNode.ID,
				CoreType:       *req.CoreType,
				ConfigMode:     *req.ConfigMode,
				CoreConfig:     *req.CoreConfig,
				RenderedConfig: `{"inbounds":[{"listen":"0.0.0.0","port":8443,"protocol":"vless","streamSettings":{"security":"tls"}}]}`,
				RenderedHash:   "deadbeef1234",
				StructuralHash: "deadbeef1234",
				ConfigFormat:   "json",
				SubscriptionPreviews: &clustersync.NodeSubscriptionPreviews{
					VLESS:          "vless://00000000-0000-4000-8000-000000000001@edge-api.example.com:443?security=tls",
					Clash:          "proxies:\n  - type: vless\n    tls: true",
					SingBox:        `{"outbounds":[{"type":"vless"}]}`,
					Xray:           `{"outbounds":[{"protocol":"vless"}]}`,
					EndpointsCount: 1,
					Synthetic:      false,
				},
			}, nil
		},
	).Once()

	prevRec := env.doReq(http.MethodPost, fmt.Sprintf("/api/v1/nodes/%d/config/preview", noneNode.ID), map[string]any{
		"core_type":   "xray",
		"config_mode": "managed",
		"core_config": map[string]any{
			"security_mode": "tls",
			"tls_cert_file": "/etc/ssl/certs/waygate.pem",
			"tls_key_file":  "/etc/ssl/private/waygate.key",
			"cdn_host":      "edge-api.example.com",
			"xhttp_download": map[string]any{
				"enabled":     true,
				"target_mode": "explicit",
				"address":     "dl-api.example.com",
				"port":        443,
				"security":    "tls",
			},
		},
	}, sess)
	require.Equal(t, http.StatusOK, prevRec.Code, prevRec.Body.String())
	var prevDTO struct {
		SubscriptionPreviews *clustersync.NodeSubscriptionPreviews `json:"subscription_previews"`
	}
	require.NoError(t, json.Unmarshal(prevRec.Body.Bytes(), &prevDTO))
	require.NotNil(t, prevDTO.SubscriptionPreviews)
	assert.Contains(t, prevDTO.SubscriptionPreviews.VLESS, "edge-api.example.com:443?security=tls")
	assert.Equal(t, 1, prevDTO.SubscriptionPreviews.EndpointsCount)

	// 3. XrayCoreTransitFieldsChanged tracks security_mode and tls_sni for HAProxy SNI reconciliation.
	assert.True(t, cluster.XrayCoreTransitFieldsChanged(
		`{"security_mode":"reality"}`,
		`{"security_mode":"tls","tls_sni":"edge.example.com"}`,
	))
	assert.True(t, cluster.XrayCoreTransitFieldsChanged(
		`{"security_mode":"tls","tls_sni":"a.example.com"}`,
		`{"security_mode":"tls","tls_sni":"b.example.com"}`,
	))
	assert.False(t, cluster.XrayCoreTransitFieldsChanged(
		`{}`,
		`{"security_mode":"reality"}`,
	))
}

func TestSingboxNodeCRUDAndChainAPI(t *testing.T) {
	t.Parallel()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	sbRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "edge-sb-1",
		"agent_addr":  "10.250.0.25:9223",
		"core_type":   "singbox",
		"public_ipv4": "198.51.100.25",
		"core_config": map[string]any{
			"transit_port":      8444,
			"transit_transport": "vision",
			"urltest_interval":  "90s",
			"urltest_tolerance": 75,
			"client_inbounds": []map[string]any{
				{
					"tag":           "hy2-8443",
					"protocol":      "hysteria2",
					"port":          8443,
					"security_mode": "tls",
					"tls_cert_file": "/etc/sing-box/cert.pem",
					"tls_key_file":  "/etc/sing-box/key.pem",
					"tls_sni":       "hy2.example.com",
					"port_hopping":  "20000-20020",
				},
			},
		},
	}, sess)
	require.Equal(t, http.StatusCreated, sbRec.Code, sbRec.Body.String())
	var sbDTO NodeDTO
	require.NoError(t, json.Unmarshal(sbRec.Body.Bytes(), &sbDTO))
	assert.Equal(t, core.CoreTypeSingbox, sbDTO.CoreType)
	assert.True(t, sbDTO.CoreConfigured)
	require.Len(t, sbDTO.ClientInbounds, 1)
	assert.Equal(t, "hy2-8443", sbDTO.ClientInbounds[0].Tag)
	assert.Equal(t, "hysteria2", sbDTO.ClientInbounds[0].Protocol)
	assert.Equal(t, "udp", sbDTO.ClientInbounds[0].Network)

	// Invalid xhttp transport on singbox must fail closed with 400.
	badRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "edge-sb-bad",
		"agent_addr":  "10.250.0.26:9223",
		"core_type":   "singbox",
		"public_ipv4": "198.51.100.26",
		"core_config": map[string]any{
			"client_inbounds": []map[string]any{
				{
					"tag":       "bad-vless",
					"protocol":  "vless",
					"port":      443,
					"transport": "xhttp",
				},
			},
		},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badRec.Code, badRec.Body.String())
}
