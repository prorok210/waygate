package xray_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func mustMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "expected map[string]any")
	return m
}

func mustSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.True(t, ok, "expected []any")
	return s
}

func mustStr(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	require.True(t, ok, "expected string")
	return s
}

func TestXrayDriverSyncAndExtendedTransports(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	node := topology.NodeConfig{
		ID:                1,
		Name:              "xr-sync",
		PublicIPv4:        "192.0.2.10",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "sync.example.com",
		CoverTLSPort:      9443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		ClientTransport:   topology.ClientTransportXHTTP,
		Enabled:           true,
	}

	// 1. Legacy -> CoreConfig sync defaults fingerprint to "firefox" and spiderX to "/".
	cfg, err := driverxray.CoreConfigFromNode(node)
	require.NoError(t, err)
	assert.Equal(t, topology.DefaultFingerprint, cfg.ClientFingerprint)
	assert.Equal(t, topology.DefaultSpiderX, cfg.SpiderX)
	assert.Equal(t, topology.DefaultXHTTPPath, cfg.XHTTPPath)
	assert.Equal(t, topology.DefaultXHTTPMode, cfg.XHTTPMode)
	assert.Equal(t, topology.DefaultXPaddingBytes, cfg.XPaddingBytes)
	assert.Equal(t, []string{kp.ShortID}, cfg.ShortIDs)

	// 2. Apply extended CoreConfig (ws + sockopt + multiple short_ids) back onto NodeConfig.
	tfo := true
	ka := 45
	idle := 60
	acceptProxy := true
	cfg.ClientTransport = topology.ClientTransportWS
	cfg.WSPath = "/edge-ws"
	cfg.WSHost = "ws.example.com"
	cfg.ShortIDs = []string{kp.ShortID, "deadbeef"}
	cfg.Sockopt = &core.XraySockoptConfig{
		TCPKeepAliveInterval: &ka,
		TCPKeepAliveIdle:     &idle,
		TCPFastOpen:          &tfo,
		AcceptProxyProtocol:  &acceptProxy,
	}
	require.NoError(t, driverxray.ApplyXrayCoreConfigToNode(cfg, &node))
	assert.Equal(t, topology.ClientTransportXHTTP, node.ClientTransport) // legacy field remains valid
	assert.NotEmpty(t, node.CoreConfigJSON)

	roundTrip, err := driverxray.SyncXrayNodeConfig(&node)
	require.NoError(t, err)
	assert.Equal(t, topology.ClientTransportWS, roundTrip.ClientTransport)
	assert.Equal(t, "/edge-ws", roundTrip.WSPath)
	assert.Equal(t, []string{kp.ShortID, "deadbeef"}, roundTrip.ShortIDs)

	// 3. Render extended transports ("ws", "grpc", "httpupgrade", "xhttp" with xmux).
	drv := driverxray.NewXrayDriver()
	clientUUID := "11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct {
		name      string
		coreJSON  string
		wantNet   string
		checkKey  string
		checkProp string
		checkVal  string
	}{
		{
			name:      "ws",
			coreJSON:  `{"client_transport":"ws","ws_path":"/sock","ws_host":"ws.example.com","sockopt":{"tcp_keep_alive_interval":30,"tcp_keep_alive_idle":60,"tcp_fast_open":true}}`,
			wantNet:   "ws",
			checkKey:  "wsSettings",
			checkProp: "path",
			checkVal:  "/sock",
		},
		{
			name:      "grpc",
			coreJSON:  `{"client_transport":"grpc","grpc_service_name":"wg-grpc"}`,
			wantNet:   "grpc",
			checkKey:  "grpcSettings",
			checkProp: "serviceName",
			checkVal:  "wg-grpc",
		},
		{
			name:      "httpupgrade",
			coreJSON:  `{"client_transport":"httpupgrade","httpupgrade_path":"/up","httpupgrade_host":"up.example.com"}`,
			wantNet:   "httpupgrade",
			checkKey:  "httpupgradeSettings",
			checkProp: "path",
			checkVal:  "/up",
		},
		{
			name:      "xhttp_xmux",
			coreJSON:  `{"client_transport":"xhttp","xhttp_path":"/custom","xhttp_mode":"packet-up","x_padding_bytes":"200-400","short_ids":["01020304","aabbccdd"],"xmux":{"max_concurrency":"16-32","h_keep_alive_period":45}}`,
			wantNet:   "xhttp",
			checkKey:  "xhttpSettings",
			checkProp: "mode",
			checkVal:  "packet-up",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nCopy := node
			nCopy.CoreConfigJSON = tc.coreJSON
			res, renderErr := drv.Render(core.RenderContext{
				State: topology.ClusterState{
					Nodes: []topology.NodeConfig{nCopy},
					Chains: []topology.ChainConfig{{
						ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
						Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: nCopy.ID}},
					}},
					Bindings: []topology.SubscriptionBinding{{
						XrayEmail: "alice", ChainID: 1, ClientUUID: clientUUID, Status: topology.UserStatusActive,
					}},
				},
				NodeName: nCopy.Name,
			})
			require.NoError(t, renderErr)
			if res.Format != core.FormatJSON {
				t.Fatalf("expected Format %q, got %q", core.FormatJSON, res.Format)
			}
			assert.NotEmpty(t, res.FullHash)
			assert.NotEmpty(t, res.StructuralHash)

			var parsed map[string]any
			require.NoError(t, json.Unmarshal(res.WireConfig, &parsed))
			inbounds := mustSlice(t, parsed["inbounds"])
			var clientInb map[string]any
			for _, raw := range inbounds {
				m := mustMap(t, raw)
				if strings.HasPrefix(mustStr(t, m["tag"]), "client") {
					clientInb = m
					break
				}
			}
			require.NotNil(t, clientInb)
			stream := mustMap(t, clientInb["streamSettings"])
			assert.Equal(t, tc.wantNet, stream["network"])
			subObj := mustMap(t, stream[tc.checkKey])
			assert.Equal(t, tc.checkVal, subObj[tc.checkProp])

			// Redacted output masks privateKey and client UUID while keeping non-secret metadata.
			redactedStr := string(res.RedactedWireConfig)
			assert.NotContains(t, redactedStr, kp.PrivateKey)
			assert.NotContains(t, redactedStr, clientUUID)
			assert.Contains(t, redactedStr, core.RedactedSecretValue)
			assert.Contains(t, redactedStr, "sync.example.com")
		})
	}
}

func TestXrayDriverManagedStructuralHashVsFullHash(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	node := testXrayNode(t, 1, "xr-hash", "192.0.2.10", "", "")

	renderWithUUID := func(uuid string) core.RenderedConfig {
		res, err := drv.Render(core.RenderContext{
			State: topology.ClusterState{
				Nodes: []topology.NodeConfig{node},
				Chains: []topology.ChainConfig{{
					ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: node.ID}},
				}},
				Bindings: []topology.SubscriptionBinding{{
					XrayEmail: "alice", ChainID: 1, ClientUUID: uuid, Status: topology.UserStatusActive,
				}},
			},
			NodeName: node.Name,
		})
		require.NoError(t, err)
		return res
	}

	r1 := renderWithUUID("11111111-1111-4111-8111-111111111111")
	r2 := renderWithUUID("22222222-2222-4222-8222-222222222222")
	assert.NotEqual(t, r1.FullHash, r2.FullHash)
	assert.Equal(t, r1.StructuralHash, r2.StructuralHash)
}

func TestXrayDriverTemplateAndRawModes(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	node := testXrayNode(t, 1, "xr-tmpl", "192.0.2.10", "", "")
	clientUUID := "11111111-1111-4111-8111-111111111111"
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "c1", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: node.ID}},
		}},
		Bindings: []topology.SubscriptionBinding{{
			XrayEmail: "alice", ChainID: 1, ClientUUID: clientUUID, Status: topology.UserStatusActive,
		}},
	}

	// 1. Partial template merges log, dns, extra outbound, and extra routing rule safely.
	node.ConfigMode = core.ConfigModeTemplate
	node.ConfigTemplate = `{
		"log": {"loglevel": "info"},
		"dns": {"servers": ["9.9.9.9"]},
		"outbounds": [{"tag": "custom-out", "protocol": "freedom"}],
		"routing": {"rules": [{"type": "field", "domain": ["example.com"], "outboundTag": "custom-out"}]}
	}`
	state.Nodes[0] = node
	res, err := drv.Render(core.RenderContext{State: state, NodeName: node.Name})
	require.NoError(t, err)

	var rendered map[string]any
	require.NoError(t, json.Unmarshal(res.WireConfig, &rendered))
	assert.Equal(t, "info", mustMap(t, rendered["log"])["loglevel"])
	assert.NotNil(t, rendered["dns"])
	outbounds := mustSlice(t, rendered["outbounds"])
	// block outbound stays last.
	assert.Equal(t, "block", mustMap(t, outbounds[len(outbounds)-1])["tag"])
	rules := mustSlice(t, mustMap(t, rendered["routing"])["rules"])
	// catch-all block stays last.
	assert.Equal(t, "block", mustMap(t, rules[len(rules)-1])["outboundTag"])

	// 2. Reject templates removing api inbound, breaking api, or removing chain accounts.
	badTemplates := []struct {
		name string
		tmpl string
	}{
		{"empty inbounds", `{"inbounds": []}`},
		{"removed api inbound", `{"inbounds": [{"tag": "client-v4", "protocol": "vless"}]}`},
		{"broken api listen", `{"inbounds": [{"tag": "api", "protocol": "dokodemo-door", "listen": "0.0.0.0"}]}`},
		{"broken api services", `{"api": {"tag": "api", "services": ["LoggerService"]}}`},
		{"broken api routing rule", `{"routing": {"rules": [{"type": "field", "inboundTag": ["api"], "outboundTag": "block"}]}}`},
		{"removed chain account", `{"inbounds": [{"tag": "api", "protocol": "dokodemo-door", "listen": "127.0.0.1"}, {"tag": "client-v4", "settings": {"clients": []}}]}`},
		{"dialerProxy cycle in custom outbounds", `{"outbounds": [{"tag": "a", "protocol": "freedom", "streamSettings": {"sockopt": {"dialerProxy": "b"}}}, {"tag": "b", "protocol": "freedom", "streamSettings": {"sockopt": {"dialerProxy": "a"}}}]}`},
		{"invalid json", `{not-json`},
	}
	for _, tc := range badTemplates {
		t.Run(tc.name, func(t *testing.T) {
			n := node
			n.ConfigTemplate = tc.tmpl
			s := state
			s.Nodes = []topology.NodeConfig{n}
			_, badErr := drv.Render(core.RenderContext{State: s, NodeName: n.Name})
			require.Error(t, badErr)
		})
	}

	// 3. Raw mode validates JSON + api inbound and redacts secrets.
	rawNode := node
	rawNode.ConfigMode = core.ConfigModeRaw
	rawNode.ConfigTemplate = `{
		"inbounds": [
			{"tag": "api", "listen": "127.0.0.1", "port": 10085, "protocol": "dokodemo-door"},
			{"tag": "client", "listen": "0.0.0.0", "port": 443, "protocol": "vless", "settings": {"clients": [{"id": "` + clientUUID + `", "email": "alice#c1"}]}, "streamSettings": {"security": "reality", "realitySettings": {"privateKey": "secret-priv-key"}}}
		],
		"outbounds": [{"tag": "direct", "protocol": "freedom"}]
	}`
	rawState := state
	rawState.Nodes = []topology.NodeConfig{rawNode}
	rawRes, err := drv.Render(core.RenderContext{State: rawState, NodeName: rawNode.Name})
	require.NoError(t, err)
	assert.NotContains(t, string(rawRes.RedactedWireConfig), "secret-priv-key")
	assert.NotContains(t, string(rawRes.RedactedWireConfig), clientUUID)

	// Missing api inbound in raw mode fails closed.
	badRaw := rawNode
	badRaw.ConfigTemplate = `{"inbounds": [{"tag": "client", "listen": "0.0.0.0", "port": 443, "protocol": "vless"}]}`
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(badRaw.ConfigTemplate)), core.ErrInvalidRawConfig)
	require.ErrorIs(t, drv.ValidateWireConfig([]byte(strings.Repeat(" ", core.MaxRawConfigBytes+1))), core.ErrConfigTooLarge)
}

func TestXrayCoreConfigValidationFailures(t *testing.T) {
	drv := driverxray.NewXrayDriver()
	badConfigs := []string{
		`{"unknown_field": true}`,
		`{} {"extra": 1}`,
		`{"client_transport": "kcp"}`,
		`{"reality_mode": "invalid"}`,
		`{"reality_dest": "127.0.0.1:443"}`,
		`{"short_ids": ["zz"]}`,
		`{"spider_x": "no-leading-slash"}`,
		`{"xmux": {"max_concurrency": "20-10"}}`,
		`{"sockopt": {"tcp_keep_alive_interval": -1}}`,
		`{"sniffing": {"enabled": "maybe"}}`,
		`{"block_private_ips": "never"}`,
	}
	for _, raw := range badConfigs {
		_, err := drv.NormalizeCoreConfig(raw)
		require.Errorf(t, err, "expected failure for %s", raw)
	}
}
