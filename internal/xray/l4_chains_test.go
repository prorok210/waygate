package xray

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func makeHAProxyTestNode(id int64, name, v4, v6, wgip, coreJSON string) topology.NodeConfig {
	return topology.NodeConfig{
		ID:             id,
		Name:           name,
		PublicIPv4:     v4,
		PublicIPv6:     v6,
		WGIP:           wgip,
		CoreType:       topology.CoreTypeHAProxy,
		CoreConfigJSON: coreJSON,
		Enabled:        true,
	}
}

func TestL4AwareChainsHAProxyToXrayAndMultiHop(t *testing.T) {
	haEntry := makeHAProxyTestNode(1, "ha-entry", "192.0.2.10", "2001:db8::10", "10.250.0.1", `{"default_listen_port":8443,"send_proxy_v2":true}`)
	haEntry.PublishIPv6 = true

	xrayTerm := makeUniversalNode(t, 2, "xr-term", "198.51.100.20", "2001:db8::20")
	xrayTerm.WGIP = "10.250.0.2"
	xrayTerm.Fingerprint = "safari"
	xrayTerm.SpiderX = "/custom"
	xrayTerm.CoreConfigJSON = `{"xhttp_path":"/edge","xhttp_mode":"packet-up","x_padding_bytes":"150-300","xmux":{"h_keep_alive_period":45}}`

	xrayExit := makeUniversalNode(t, 3, "xr-exit", "203.0.113.30", "2001:db8::30")
	xrayExit.WGIP = "10.250.0.3"

	clientUUID1 := genUUID(t)
	clientUUID2 := genUUID(t)
	transitUUID := genUUID(t)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{haEntry, xrayTerm, xrayExit},
		Chains: []topology.ChainConfig{
			{
				// HAProxy -> Xray (over wg0 with send_proxy_v2=true)
				ID: 10, Name: "ha-xr", Label: "HA->XR", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: haEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xrayTerm.ID, TransitFamily: topology.TransitFamilyWG0},
				},
			},
			{
				// HAProxy -> Xray Transit -> Xray Exit (gateway egress)
				ID: 11, Name: "ha-xr-exit", Label: "HA->XR->Exit", EntryPort: 7443,
				EgressMode:    topology.ChainModeGateway,
				GatewayID:     55,
				GatewayConfig: &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.99", Port: 1080, SOCKS: &upstream.SOCKSSpec{}},
				Enabled:       true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: haEntry.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xrayTerm.ID, TransitFamily: topology.TransitFamilyWG0},
					{HopOrder: 2, NodeID: xrayExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transitUUID},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 10, ClientUUID: clientUUID1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 11, ClientUUID: clientUUID2, Status: topology.UserStatusActive},
		},
	}

	// 1. Terminating hop (xr-term) binds #c10 and #c11 client accounts on client-l4-wg* listeners
	// with acceptProxyProtocol=true (from upstream HAProxy send_proxy_v2=true) and NO transit inbound!
	termCfg, err := BuildNodeConfig(state, xrayTerm.Name)
	require.NoError(t, err)
	inbByTag := inboundMap(termCfg)
	assert.NotContains(t, inbByTag, "transit")
	assert.NotContains(t, inbByTag, "transit-wg")

	wg443, ok := inbByTag["client-l4-wg"]
	require.True(t, ok, "expected client-l4-wg listener on terminatingHop")
	assert.Equal(t, "10.250.0.2", wg443.Listen)
	assert.Equal(t, 443, wg443.Port)
	require.NotNil(t, wg443.StreamSettings.Sockopt)
	assert.True(t, wg443.StreamSettings.Sockopt.AcceptProxyProtocol)
	clients443 := requireVLESSClients(t, wg443)
	require.Len(t, clients443, 1)
	assert.Equal(t, topology.FormatChainUserEmail("alice", 10), clients443[0].Email)
	assert.Equal(t, clientUUID1, clients443[0].ID)

	wg7443, ok := inbByTag["client-l4-wg-p7443"]
	require.True(t, ok, "expected client-l4-wg-p7443 listener on terminatingHop")
	assert.Equal(t, 7443, wg7443.Port)
	require.NotNil(t, wg7443.StreamSettings.Sockopt)
	assert.True(t, wg7443.StreamSettings.Sockopt.AcceptProxyProtocol)
	clients7443 := requireVLESSClients(t, wg7443)
	require.Len(t, clients7443, 1)
	assert.Equal(t, topology.FormatChainUserEmail("bob", 11), clients7443[0].Email)
	assert.Equal(t, clientUUID2, clients7443[0].ID)

	// xr-term has direct egress in chain 10 -> freedom outbound egress-c10 + hop-c11-h2 to xr-exit.
	outMap := outboundJSONMap(t, termCfg)
	assert.Contains(t, outMap, "egress-c10")
	assert.Contains(t, outMap, "hop-c11-h2")

	// BuildInboundUsers returns client-l4-wg and client-l4-wg-p7443 on terminatingHop.
	iuList, err := BuildInboundUsers(state, xrayTerm.Name)
	require.NoError(t, err)
	require.Len(t, iuList, 2)
	assert.Equal(t, "client-l4-wg", iuList[0].Tag)
	assert.Equal(t, "alice#c10", iuList[0].Users[0].Email)
	assert.Equal(t, "client-l4-wg-p7443", iuList[1].Tag)
	assert.Equal(t, "bob#c11", iuList[1].Users[0].Email)

	// 2. Downstream exit hop (xr-exit) receives transit from xr-term and exits via gateway egress-c11.
	exitCfg, err := BuildNodeConfig(state, xrayExit.Name)
	require.NoError(t, err)
	exitInbs := inboundMap(exitCfg)
	assert.Contains(t, exitInbs, "transit-v4")
	exitOuts := outboundJSONMap(t, exitCfg)
	assert.Contains(t, exitOuts, "egress-c11")

	// 3. Subscription endpoints: Host/Port from hop 0 (ha-entry), crypto/transport/XMux from terminatingHop (xr-term).
	eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
	require.Len(t, eps, 4) // 2 chains * (IPv4 + PublishIPv6)

	// Chain 10 IPv4 endpoint
	assert.Equal(t, "192.0.2.10", eps[0].Host)
	assert.Equal(t, 8443, eps[0].Port) // haEntry default_listen_port
	assert.Equal(t, xrayTerm.RealitySNI, eps[0].SNI)
	assert.Equal(t, xrayTerm.RealityPublicKey, eps[0].PublicKey)
	assert.Equal(t, xrayTerm.RealityShortID, eps[0].ShortID)
	assert.Equal(t, "safari", eps[0].Fingerprint)
	assert.Equal(t, "/custom", eps[0].SpiderX)
	assert.Equal(t, "/edge", eps[0].XHTTPPath)
	assert.Equal(t, "packet-up", eps[0].XHTTPMode)
	assert.Equal(t, "150-300", eps[0].XPaddingBytes)
	require.NotNil(t, eps[0].XMux)
	assert.Equal(t, int64(45), eps[0].XMux.HKeepAlivePeriod)
	assert.Equal(t, topology.CoreTypeHAProxy, eps[0].EntryCoreType)
	assert.Equal(t, topology.CoreTypeXray, eps[0].SourceCoreType)

	// Chain 11 IPv6 endpoint uses explicit EntryPort 7443 on ha-entry.
	assert.Equal(t, "2001:db8::10", eps[3].Host)
	assert.Equal(t, 7443, eps[3].Port)
	assert.Equal(t, topology.CoreTypeHAProxy, eps[3].EntryCoreType)
	assert.Equal(t, topology.CoreTypeXray, eps[3].SourceCoreType)

	// 4. Reverse topological order: xr-exit before xr-term before ha-entry.
	ordered := topology.TopologicalNodeOrder(state.Nodes, state.Chains)
	pos := make(map[int64]int, len(ordered))
	for i, n := range ordered {
		pos[n.ID] = i
	}
	assert.Less(t, pos[xrayExit.ID], pos[xrayTerm.ID])
	assert.Less(t, pos[xrayTerm.ID], pos[haEntry.ID])

	// 5. BuildNodeConfig / BuildInboundUsers fail closed on haproxy nodes.
	_, err = BuildNodeConfig(state, haEntry.Name)
	require.Error(t, err)
	_, err = BuildInboundUsers(state, haEntry.Name)
	require.Error(t, err)
}

func TestL4RelayAutoModeAndDirectCoexistence(t *testing.T) {
	ha := makeHAProxyTestNode(1, "ha-front", "192.0.2.10", "", "10.250.0.1", `{"send_proxy_v2":false}`)
	xrMid := makeUniversalNode(t, 2, "xr-mid", "198.51.100.20", "2001:db8::20")
	xrMid.WGIP = "10.250.0.2"
	xrExit := makeUniversalNode(t, 3, "xr-exit", "203.0.113.30", "2001:db8::30")

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xrMid, xrExit},
		Chains: []topology.ChainConfig{
			{
				// Pure relay terminatingHop (xr-mid has NO freedom egress) -> auto-mode AsIs + sniffing disabled.
				ID: 1, Name: "ha-mid-exit", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xrMid.ID, TransitFamily: topology.TransitFamilyWG0},
					{HopOrder: 2, NodeID: xrExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			},
			{
				// Coexisting direct chain on xr-mid port 443 -> must narrow public listener to PublicIPv4 so wg0 10.250.0.2:443 does not collide.
				ID: 2, Name: "direct-mid-exit", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: xrMid.ID},
					{HopOrder: 1, NodeID: xrExit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		},
	}

	midCfg, err := BuildNodeConfig(state, xrMid.Name)
	require.NoError(t, err)
	assert.Equal(t, topology.DomainStrategyAsIs, midCfg.Routing.DomainStrategy)

	inbs := inboundMap(midCfg)
	pubInb, ok := inbs["client-v4"]
	require.True(t, ok)
	assert.Equal(t, "198.51.100.20", pubInb.Listen)
	assert.False(t, pubInb.Sniffing.Enabled)

	wgInb, ok := inbs["client-l4-wg"]
	require.True(t, ok)
	assert.Equal(t, "10.250.0.2", wgInb.Listen)
	assert.False(t, wgInb.Sniffing.Enabled)
	if wgInb.StreamSettings.Sockopt != nil {
		assert.False(t, wgInb.StreamSettings.Sockopt.AcceptProxyProtocol)
	}
}

func TestL4ChainsFailClosedCases(t *testing.T) {
	ha := makeHAProxyTestNode(1, "ha-1", "192.0.2.10", "", "10.250.0.1", `{"send_proxy_v2":true}`)
	xr := makeUniversalNode(t, 2, "xr-1", "198.51.100.20", "")
	xr.CoreConfigJSON = `{"sockopt":{"accept_proxy_protocol":false}}`

	// send_proxy_v2 vs accept_proxy_protocol mismatch rejected fail-closed.
	_, err := BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xr},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "bad-pv2", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha.ID},
				{HopOrder: 1, NodeID: xr.ID},
			},
		}},
	}, xr.Name)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "accept_proxy_protocol")

	// HAProxy as last hop rejected.
	xrOk := makeUniversalNode(t, 2, "xr-ok", "198.51.100.20", "")
	_, err = BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xrOk},
		Chains: []topology.ChainConfig{{
			ID: 2, Name: "bad-last-ha", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: xrOk.ID},
				{HopOrder: 1, NodeID: ha.ID},
			},
		}},
	}, xrOk.Name)
	require.Error(t, err)

	// Gateway directly after HAProxy rejected.
	_, err = BuildNodeConfig(topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, xrOk},
		Chains: []topology.ChainConfig{{
			ID: 3, Name: "bad-ha-gw", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.5", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}, TransitFamily: topology.TransitFamilyAuto},
				{HopOrder: 2, NodeID: xrOk.ID},
			},
		}},
	}, xrOk.Name)
	require.Error(t, err)
}
