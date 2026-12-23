package xray_test

import (
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
)

func TestValidateClientInboundTag(t *testing.T) {
	valid := []string{"a", "vision-2443", "cdn_ws", "x1-b2_c3", "a-v4"}
	for _, tag := range valid {
		got, err := topology.ValidateClientInboundTag(tag)
		require.NoError(t, err, "expected valid tag %q", tag)
		assert.Equal(t, tag, got)
	}

	invalid := []string{
		"",
		"Vision",
		"a--b",
		"-leading",
		"trailing-",
		"with space",
		"with.dot",
		"default",
		"primary",
		"api",
		"client",
		"transit",
		"transit1",
		"transit-foo",
		"client-x",
		"api-1",
		"egress-1",
		"chain-1",
		"direct",
		"block",
		"blackhole",
		"a12345678901234567890123456789012", // 33 chars
	}
	for _, tag := range invalid {
		_, err := topology.ValidateClientInboundTag(tag)
		require.Error(t, err, "expected invalid tag %q", tag)
	}
}

func TestMultiClientInboundsRenderAndSubscriptions(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	node := topology.NodeConfig{
		ID:                1,
		Name:              "de-multi",
		PublicIPv4:        "198.51.100.10",
		PublicDomain:      "de-multi.example.com",
		ClientTransport:   topology.ClientTransportXHTTP,
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "primary.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Fingerprint:       "chrome",
		CoreType:          "xray",
		CoreConfigJSON: `{
			"client_transport": "xhttp",
			"sockopt": {"accept_proxy_protocol": true},
			"client_inbounds": [
				{
					"tag": "vision-2443",
					"label": "Vision Backup",
					"port": 2443,
					"transport": "vision",
					"security_mode": "reality",
					"reality_mode": "external",
					"reality_sni": "vision.example.com",
					"reality_dest": "vision.example.com:443"
				},
				{
					"tag": "cdn-ws",
					"label": "Cloudflare WS",
					"port": 2053,
					"transport": "ws",
					"security_mode": "tls",
					"tls_cert_file": "/etc/ssl/certs/cdn.pem",
					"tls_key_file": "/etc/ssl/private/cdn.key",
					"tls_sni": "origin.example.com",
					"cdn_host": "cdn.example.com",
					"cdn_port": 443,
					"ws_path": "/ws-custom",
					"ws_host": "cdn.example.com"
				},
				{
					"tag": "loop-none",
					"port": 8080,
					"transport": "ws",
					"security_mode": "none",
					"none_listen_addr": "127.0.0.1",
					"cdn_host": "edge.example.com",
					"ws_path": "/loop"
				}
			]
		}`,
		Enabled: true,
	}

	chains := []topology.ChainConfig{
		{
			ID:         10,
			Name:       "direct-primary",
			Label:      "direct-primary",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		},
		{
			ID:               11,
			Name:             "direct-vision",
			Label:            "direct-vision",
			EgressMode:       topology.ChainModeDirect,
			ClientInboundTag: "vision-2443",
			Enabled:          true,
			Hops:             []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		},
		{
			ID:               12,
			Name:             "direct-cdn-ws",
			Label:            "direct-cdn-ws",
			EgressMode:       topology.ChainModeDirect,
			ClientInboundTag: "cdn-ws",
			Enabled:          true,
			Hops:             []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		},
		{
			ID:               13,
			Name:             "direct-loop",
			Label:            "direct-loop",
			EgressMode:       topology.ChainModeDirect,
			ClientInboundTag: "loop-none",
			Enabled:          true,
			Hops:             []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		},
	}

	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "alice@example.com", ChainID: 10, ClientUUID: "11111111-1111-4111-8111-111111111110", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "alice@example.com", ChainID: 11, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "alice@example.com", ChainID: 12, ClientUUID: "11111111-1111-4111-8111-111111111112", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "alice@example.com", ChainID: 13, ClientUUID: "11111111-1111-4111-8111-111111111113", Status: topology.UserStatusActive, Enabled: true},
	}

	state := topology.ClusterState{
		Nodes:    []topology.NodeConfig{node},
		Chains:   chains,
		Bindings: bindings,
	}

	cfg, err := BuildNodeConfig(state, node.Name)
	require.NoError(t, err)

	inbByTag := make(map[string]xray.InboundConfig, len(cfg.Inbounds))
	for _, inb := range cfg.Inbounds {
		inbByTag[inb.Tag] = inb
	}

	// Primary inbound keeps acceptProxyProtocol=true and empty flow (xhttp).
	primary, ok := inbByTag["client-v4"]
	require.True(t, ok, "expected primary client-v4 inbound on IPv4-only node")
	assert.Equal(t, 443, primary.Port)
	require.NotNil(t, primary.StreamSettings)
	require.NotNil(t, primary.StreamSettings.Sockopt)
	assert.True(t, primary.StreamSettings.Sockopt.AcceptProxyProtocol)
	primarySettings, ok := primary.Settings.(xray.VLESSInboundSettings)
	require.True(t, ok)
	require.Len(t, primarySettings.Clients, 1)
	assert.Empty(t, primarySettings.Clients[0].Flow)

	// Named vision inbound uses xtls-rprx-vision flow and MUST NOT inherit primary acceptProxyProtocol.
	visionInb, ok := inbByTag["client-in-vision-2443--v4"]
	require.True(t, ok, "expected client-in-vision-2443--v4 inbound")
	assert.Equal(t, 2443, visionInb.Port)
	require.NotNil(t, visionInb.StreamSettings)
	if visionInb.StreamSettings.Sockopt != nil {
		assert.False(t, visionInb.StreamSettings.Sockopt.AcceptProxyProtocol, "primary accept_proxy_protocol must not bleed into named inbound")
	}
	require.NotNil(t, visionInb.StreamSettings.RealitySettings)
	assert.Equal(t, "vision.example.com:443", visionInb.StreamSettings.RealitySettings.Dest)
	visionSettings, ok := visionInb.Settings.(xray.VLESSInboundSettings)
	require.True(t, ok)
	require.Len(t, visionSettings.Clients, 1)
	assert.Equal(t, topology.VLESSFlowVision, visionSettings.Clients[0].Flow)

	// Named WS+TLS inbound uses TLS certs and WS path/host.
	wsInb, ok := inbByTag["client-in-cdn-ws--v4"]
	require.True(t, ok, "expected client-in-cdn-ws--v4 inbound")
	assert.Equal(t, 2053, wsInb.Port)
	require.NotNil(t, wsInb.StreamSettings)
	assert.Equal(t, "ws", wsInb.StreamSettings.Network)
	assert.Equal(t, "tls", wsInb.StreamSettings.Security)
	require.NotNil(t, wsInb.StreamSettings.WSSettings)
	assert.Equal(t, "/ws-custom", wsInb.StreamSettings.WSSettings.Path)
	assert.Equal(t, "cdn.example.com", wsInb.StreamSettings.WSSettings.Host)
	wsSettings, ok := wsInb.Settings.(xray.VLESSInboundSettings)
	require.True(t, ok)
	require.Len(t, wsSettings.Clients, 1)
	assert.Empty(t, wsSettings.Clients[0].Flow)

	// Named loopback none inbound binds 127.0.0.1:8080.
	loopInb, ok := inbByTag["client-in-loop-none"]
	require.True(t, ok, "expected client-in-loop-none inbound")
	assert.Equal(t, "127.0.0.1", loopInb.Listen)
	assert.Equal(t, 8080, loopInb.Port)
	assert.Equal(t, "none", loopInb.StreamSettings.Security)

	// BuildInboundUsers also computes per-group flow cleanly.
	liveInbs, err := BuildInboundUsers(state, node.Name)
	require.NoError(t, err)
	liveByTag := make(map[string]topology.InboundUserList, len(liveInbs))
	for _, li := range liveInbs {
		liveByTag[li.Tag] = li
	}
	require.Len(t, liveByTag["client-v4"].Users, 1)
	assert.Empty(t, liveByTag["client-v4"].Users[0].Flow)
	require.Len(t, liveByTag["client-in-vision-2443--v4"].Users, 1)
	assert.Equal(t, topology.VLESSFlowVision, liveByTag["client-in-vision-2443--v4"].Users[0].Flow)
	require.Len(t, liveByTag["client-in-cdn-ws--v4"].Users, 1)
	assert.Empty(t, liveByTag["client-in-cdn-ws--v4"].Users[0].Flow)

	// Subscriptions reflect each inbound's transport, flow, SNI, port, and CDN.
	eps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, bindings, topology.SubscriptionOptions{})
	require.Len(t, eps, 4)

	epByID := make(map[int64]topology.SubscriptionEndpoint, len(eps))
	for _, ep := range eps {
		epByID[ep.ChainID] = ep
	}

	assert.Equal(t, 443, epByID[10].Port)
	assert.Equal(t, topology.ClientTransportXHTTP, epByID[10].Transport)
	assert.Empty(t, epByID[10].Flow)
	assert.Equal(t, "primary.example.com", epByID[10].SNI)

	assert.Equal(t, 2443, epByID[11].Port)
	assert.Equal(t, "tcp", epByID[11].Transport)
	assert.Equal(t, topology.VLESSFlowVision, epByID[11].Flow)
	assert.Equal(t, "vision.example.com", epByID[11].SNI)

	assert.Equal(t, 443, epByID[12].Port)
	assert.Equal(t, "cdn.example.com", epByID[12].Host)
	assert.Equal(t, topology.ClientTransportWS, epByID[12].Transport)
	assert.Equal(t, topology.SecurityModeTLS, epByID[12].Security)
	assert.Equal(t, "/ws-custom", epByID[12].XHTTPPath)
	assert.Equal(t, "cdn.example.com", epByID[12].HTTPHost)

	assert.Equal(t, 443, epByID[13].Port)
	assert.Equal(t, "edge.example.com", epByID[13].Host)
	assert.Equal(t, topology.SecurityModeTLS, epByID[13].Security)
	assert.Equal(t, "/loop", epByID[13].XHTTPPath)
}

func TestNamedInboundWireTagDoubleDashCollisionImmunity(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	node := topology.NodeConfig{
		ID:                1,
		Name:              "dual-stack",
		PublicIPv4:        "198.51.100.20",
		PublicIPv6:        "2001:db8::20",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "ds.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreConfigJSON: `{
			"client_inbounds": [
				{"tag": "a", "port": 2443, "transport": "vision", "behind_sni_mux": true, "security_mode": "reality", "reality_mode": "external", "reality_sni": "a.example.com", "reality_dest": "a.example.com:443"},
				{"tag": "a-v4", "port": 2444, "transport": "vision", "behind_sni_mux": true, "security_mode": "reality", "reality_mode": "external", "reality_sni": "av4.example.com", "reality_dest": "av4.example.com:443"}
			]
		}`,
		Enabled: true,
	}

	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "alice@example.com", ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "alice@example.com", ChainID: 2, ClientUUID: "11111111-1111-4111-8111-111111111112", Status: topology.UserStatusActive, Enabled: true},
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{node},
		Chains: []topology.ChainConfig{
			{ID: 1, Name: "c-a", ClientInboundTag: "a", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}},
			{ID: 2, Name: "c-av4", ClientInboundTag: "a-v4", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}},
		},
		Bindings: bindings,
	}

	cfg, err := BuildNodeConfig(state, node.Name)
	require.NoError(t, err)

	tags := make(map[string]bool)
	for _, inb := range cfg.Inbounds {
		require.False(t, tags[inb.Tag], "duplicate wire tag %q", inb.Tag)
		tags[inb.Tag] = true
	}
	assert.True(t, tags["client-in-a--v4"])
	assert.True(t, tags["client-in-a--v6"])
	assert.True(t, tags["client-in-a-v4--v4"])
	assert.True(t, tags["client-in-a-v4--v6"])
}

func TestHAProxyMultiSNIAndCoexistenceGuardsOnNamedInbounds(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	haNode := topology.NodeConfig{
		ID:             1,
		Name:           "ha-edge",
		CoreType:       "haproxy",
		PublicIPv4:     "198.51.100.1",
		WGIP:           "10.250.0.1",
		CoreConfigJSON: `{"send_proxy_v2": true}`,
		Enabled:        true,
	}
	haNodeNoProxy := topology.NodeConfig{
		ID:             2,
		Name:           "ha-edge-2",
		CoreType:       "haproxy",
		PublicIPv4:     "198.51.100.2",
		WGIP:           "10.250.0.2",
		CoreConfigJSON: `{"send_proxy_v2": false}`,
		Enabled:        true,
	}
	xrayNode := topology.NodeConfig{
		ID:                3,
		Name:              "xray-term",
		CoreType:          "xray",
		PublicIPv4:        "198.51.100.3",
		WGIP:              "10.250.0.3",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "primary.example.com",
		CoverTLSPort:      9443,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		CoreConfigJSON: `{
			"client_inbounds": [
				{
					"tag": "vision-2443",
					"port": 2443,
					"transport": "vision",
					"security_mode": "reality",
					"reality_mode": "external",
					"reality_sni": "vision.example.com",
					"reality_dest": "vision.example.com:443"
				}
			]
		}`,
		Enabled: true,
	}
	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "alice@example.com", ChainID: 10, ClientUUID: "11111111-1111-4111-8111-111111111110", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "alice@example.com", ChainID: 11, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
	}

	// 1. Direct + WG0 HAProxy on the same named inbound succeeds (narrowed direct bind + l4-wg).
	stateOK := topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, xrayNode},
		Chains: []topology.ChainConfig{
			{
				ID: 10, Name: "direct-vision", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3}},
			},
			{
				ID: 11, Name: "ha-vision", ClientInboundTag: "vision-2443", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0},
				},
			},
		},
		Bindings: bindings,
	}
	cfg, err := BuildNodeConfig(stateOK, xrayNode.Name)
	require.NoError(t, err)
	tags := make(map[string]xray.InboundConfig)
	for _, inb := range cfg.Inbounds {
		tags[inb.Tag] = inb
	}
	require.Contains(t, tags, "client-in-vision-2443--v4")
	assert.Equal(t, "198.51.100.3", tags["client-in-vision-2443--v4"].Listen)
	require.Contains(t, tags, "client-in-vision-2443--l4-wg")
	assert.Equal(t, "10.250.0.3", tags["client-in-vision-2443--l4-wg"].Listen)
	assert.True(t, tags["client-in-vision-2443--l4-wg"].StreamSettings.Sockopt.AcceptProxyProtocol)

	// Subscription for HAProxy chain publishes HAProxy's entry_port (8443), NOT Xray's 2443.
	eps := buildSubscriptionEndpointsFromChains(stateOK.Nodes, stateOK.Chains, bindings, topology.SubscriptionOptions{})
	var haEp, directEp topology.SubscriptionEndpoint
	for _, ep := range eps {
		if ep.ChainID == 11 {
			haEp = ep
		}
		if ep.ChainID == 10 {
			directEp = ep
		}
	}
	assert.Equal(t, 8443, haEp.Port)
	assert.Equal(t, "198.51.100.1", haEp.Host)
	assert.Equal(t, topology.VLESSFlowVision, haEp.Flow)
	assert.Equal(t, 2443, directEp.Port)

	// 2. Direct + non-wg0 (IPv4) HAProxy on same named inbound fails closed.
	stateDirectPlusIPv4L4 := stateOK
	stateDirectPlusIPv4L4.Chains = []topology.ChainConfig{
		stateOK.Chains[0],
		{
			ID: 12, Name: "ha-vision-v4", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
	}
	_, err = BuildNodeConfig(stateDirectPlusIPv4L4, xrayNode.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot serve both direct chains and non-wg0 HAProxy L4 chains")

	// 3. Mixed HAProxy send_proxy_v2 on the same named inbound fails closed.
	stateMixedProxy := topology.ClusterState{
		Nodes: []topology.NodeConfig{haNode, haNodeNoProxy, xrayNode},
		Chains: []topology.ChainConfig{
			{
				ID: 13, Name: "ha-pp-on", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0},
				},
			},
			{
				ID: 14, Name: "ha-pp-off", ClientInboundTag: "vision-2443", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice@example.com", ChainID: 13, ClientUUID: "11111111-1111-4111-8111-111111111113", Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "alice@example.com", ChainID: 14, ClientUUID: "11111111-1111-4111-8111-111111111114", Status: topology.UserStatusActive, Enabled: true},
		},
	}
	_, err = BuildNodeConfig(stateMixedProxy, xrayNode.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "send_proxy_v2")

	// 4. Strict entry_port == 0 on direct named inbound.
	stateBadPort := topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayNode},
		Chains: []topology.ChainConfig{
			{
				ID: 15, Name: "bad-port", ClientInboundTag: "vision-2443", EntryPort: 2443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3}},
			},
		},
		Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice@example.com", ChainID: 15, ClientUUID: "11111111-1111-4111-8111-111111111115", Status: topology.UserStatusActive, Enabled: true}},
	}
	_, err = BuildNodeConfig(stateBadPort, xrayNode.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "entry_port must be 0")

	// 5. Primary custom entry_port colliding with named inbound port fails closed.
	stateCollide := topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayNode},
		Chains: []topology.ChainConfig{
			{
				ID: 16, Name: "primary-collide", EntryPort: 2443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 3}},
			},
		},
		Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice@example.com", ChainID: 16, ClientUUID: "11111111-1111-4111-8111-111111111116", Status: topology.UserStatusActive, Enabled: true}},
	}
	_, err = BuildNodeConfig(stateCollide, xrayNode.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with named client_inbound")
}

func TestRealityHelpersAndRoutingSigWithClientInbounds(t *testing.T) {
	node := topology.NodeConfig{
		ID:       1,
		Name:     "tls-primary-reality-named",
		CoreType: "xray",
		CoreConfigJSON: `{
			"security_mode": "tls",
			"tls_cert_file": "/etc/ssl/a.crt",
			"tls_key_file": "/etc/ssl/a.key",
			"client_inbounds": [
				{"tag": "ext-rel", "port": 2443, "transport": "vision", "security_mode": "reality", "reality_mode": "external", "reality_sni": "r.example.com", "reality_dest": "r.example.com:443"},
				{"tag": "off-rel", "enabled": false, "port": 2444, "transport": "vision", "security_mode": "reality", "reality_mode": "external", "reality_sni": "off.example.com", "reality_dest": "off.example.com:443"}
			]
		}`,
	}
	assert.True(t, nodeHasEnabledRealityInbound(node))
	dests := collectNodeExternalRealityDests(node)
	assert.Contains(t, dests, "r.example.com:443")
	assert.Contains(t, dests, "off.example.com:443")

	node.PublicIPv4 = "198.51.100.40"
	node.Enabled = true
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	node.RealityPrivateKey = kp.PrivateKey
	node.RealityPublicKey = kp.PublicKey
	node.RealityShortID = kp.ShortID

	c1 := topology.ChainConfig{ID: 1, Name: "c1", ClientInboundTag: "ext-rel", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}}
	c2 := topology.ChainConfig{ID: 2, Name: "c2", ClientInboundTag: "ext-rel", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}}}
	c2Primary := c2
	c2Primary.ClientInboundTag = ""
	binds := []topology.SubscriptionBinding{
		{XrayEmail: "a@example.com", ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", Status: topology.UserStatusActive, Enabled: true},
		{XrayEmail: "b@example.com", ChainID: 2, ClientUUID: "11111111-1111-4111-8111-111111111112", Status: topology.UserStatusActive, Enabled: true},
	}
	sigNamed := computeNodeChainRoutingSig(topology.ClusterState{Nodes: []topology.NodeConfig{node}, Chains: []topology.ChainConfig{c1, c2}, Bindings: binds}, node.Name)
	sigSplit := computeNodeChainRoutingSig(topology.ClusterState{Nodes: []topology.NodeConfig{node}, Chains: []topology.ChainConfig{c1, c2Primary}, Bindings: binds}, node.Name)
	assert.NotEmpty(t, sigNamed)
	assert.NotEqual(t, sigNamed, sigSplit)
}

func TestXrayPrimaryInboundDisabledZeroInbounds(t *testing.T) {
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	exitNode := topology.NodeConfig{
		ID:                2,
		Name:              "exit-no-primary",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.32",
		WGIP:              "10.250.0.32",
		RealitySNI:        "exit.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
		CoreConfigJSON: `{
			"primary_inbound_enabled": false,
			"security_mode": "tls",
			"tls_cert_source": "managed_acme",
			"tls_sni": "unused-primary.example.com"
		}`,
	}
	assert.False(t, nodeHasEnabledRealityInbound(exitNode))
	specs, err := extractNodeManagedTLSSpecs(exitNode)
	require.NoError(t, err)
	assert.Empty(t, specs)

	entryNode := topology.NodeConfig{
		ID:                1,
		Name:              "entry",
		CoreType:          topology.CoreTypeXray,
		PublicIPv4:        "198.51.100.31",
		WGIP:              "10.250.0.31",
		RealitySNI:        "entry.example.com",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}
	// Chain targeting primary "" on exitNode must fail closed.
	_, err = BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{exitNode},
		Chains: []topology.ChainConfig{{
			ID:         1,
			Name:       "bad-primary",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2}},
		}},
	}, exitNode.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "primary client inbound is disabled")

	// Multi-hop chain using exitNode only as hop 1 compiles cleanly with zero client inbounds.
	cfg, err := BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{entryNode, exitNode},
		Chains: []topology.ChainConfig{{
			ID:         2,
			Name:       "ok-hop1",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: "11111111-1111-4111-8111-111111111112"},
			},
		}},
	}, exitNode.Name)
	require.NoError(t, err)
	for _, inb := range cfg.Inbounds {
		assert.NotContains(t, inb.Tag, "client-in")
	}
}
