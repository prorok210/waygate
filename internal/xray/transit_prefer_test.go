package xray_test

import (
	"testing"

	"github.com/prorok210/waygate/internal/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func TestPreferTransitFamilyXrayBalancerFallbackAndObservatory(t *testing.T) {
	entry := makeUniversalNode(t, 1, "entry-1", "192.0.2.10", "2001:db8::10")
	mid := makeUniversalNode(t, 2, "mid-2", "198.51.100.20", "2001:db8::20")
	mid.WGIP = "10.250.0.2"
	exit := makeUniversalNode(t, 3, "exit-3", "203.0.113.30", "2001:db8::30")

	tUUID1 := genUUID(t)
	tUUID2 := genUUID(t)
	tUUID3 := genUUID(t)
	cUUID1 := genUUID(t)
	cUUID2 := genUUID(t)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, mid, exit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "c-v6-pref", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: entry.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: mid.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: tUUID1},
					{HopOrder: 2, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4Prefer, TransitUUID: tUUID2},
				},
			},
			{
				ID: 2, Name: "c-gw-v6-pref", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: entry.ID, TransitFamily: topology.TransitFamilyIPv4},
					{
						HopOrder:      1,
						Kind:          topology.ChainHopKindGateway,
						GatewayID:     99,
						GatewayConfig: &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.99", Port: 1080, SOCKS: &upstream.SOCKSSpec{}},
						TransitFamily: topology.TransitFamilyAuto,
					},
					{HopOrder: 2, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: tUUID3},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: cUUID1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: cUUID2, Status: topology.UserStatusActive},
		},
	}

	// 1. Entry node: bal-c1-h1 (ipv6_prefer -> mid) and bal-c2-h2 (ipv6_prefer via gw-c2-h1 -> exit).
	entryCfg, err := BuildNodeConfig(state, entry.Name)
	require.NoError(t, err)
	require.NotNil(t, entryCfg.Observatory)
	assert.Equal(t, []string{"hop-c1-h1-v6", "hop-c2-h2-v6"}, entryCfg.Observatory.SubjectSelector)
	assert.Equal(t, topology.DefaultObservatoryProbeURL, entryCfg.Observatory.ProbeURL)
	assert.Equal(t, topology.DefaultObservatoryProbeInterval, entryCfg.Observatory.ProbeInterval)
	assert.True(t, entryCfg.Observatory.EnableConcurrency)

	require.Len(t, entryCfg.Routing.Balancers, 2)
	assert.Equal(t, xray.BalancerConfig{
		Tag:         "bal-c1-h1",
		Selector:    []string{"hop-c1-h1-v6"},
		Strategy:    &xray.BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: "hop-c1-h1-v4",
	}, entryCfg.Routing.Balancers[0])
	assert.Equal(t, xray.BalancerConfig{
		Tag:         "bal-c2-h2",
		Selector:    []string{"hop-c2-h2-v6"},
		Strategy:    &xray.BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: "hop-c2-h2-v4",
	}, entryCfg.Routing.Balancers[1])

	outMap := outboundJSONMap(t, entryCfg)
	assert.Contains(t, outMap, "hop-c1-h1-v6")
	assert.Contains(t, outMap, "hop-c1-h1-v4")
	assert.Contains(t, outMap, "gw-c2-h1")
	assert.Contains(t, outMap, "hop-c2-h2-v6")
	assert.Contains(t, outMap, "hop-c2-h2-v4")

	// Verify addresses on primary (v6) and fallback (v4).
	assert.Equal(t, "2001:db8::20", extractVLESSOutboundAddress(t, outMap["hop-c1-h1-v6"]))
	assert.Equal(t, "198.51.100.20", extractVLESSOutboundAddress(t, outMap["hop-c1-h1-v4"]))

	// Verify gateway-chained prefer hop injects dialerProxy on BOTH primary and fallback outbounds.
	assert.Equal(t, "gw-c2-h1", extractOutboundDialerProxy(t, outMap["hop-c2-h2-v6"]))
	assert.Equal(t, "gw-c2-h1", extractOutboundDialerProxy(t, outMap["hop-c2-h2-v4"]))
	assert.Equal(t, "2001:db8::30", extractVLESSOutboundAddress(t, outMap["hop-c2-h2-v6"]))
	assert.Equal(t, "203.0.113.30", extractVLESSOutboundAddress(t, outMap["hop-c2-h2-v4"]))

	// Verify routing rules use balancerTag and omit outboundTag.
	var foundBal1, foundBal2 bool
	for _, r := range entryCfg.Routing.Rules {
		if r.BalancerTag == "bal-c1-h1" {
			foundBal1 = true
			assert.Empty(t, r.OutboundTag)
		}
		if r.BalancerTag == "bal-c2-h2" {
			foundBal2 = true
			assert.Empty(t, r.OutboundTag)
		}
	}
	assert.True(t, foundBal1, "expected client routing rule to target bal-c1-h1")
	assert.True(t, foundBal2, "expected client routing rule to target bal-c2-h2")

	// 2. Intermediate node (mid): dual-stack transit inbound + ipv4_prefer balancer to exit.
	midCfg, err := BuildNodeConfig(state, mid.Name)
	require.NoError(t, err)
	midInbs := inboundMap(midCfg)
	assert.Contains(t, midInbs, "transit", "ipv6_prefer receiver must bind dual-stack transit inbound")
	assert.Equal(t, "::", midInbs["transit"].Listen)
	require.NotNil(t, midCfg.Observatory)
	assert.Equal(t, []string{"hop-c1-h2-v4"}, midCfg.Observatory.SubjectSelector)
	require.Len(t, midCfg.Routing.Balancers, 1)
	assert.Equal(t, xray.BalancerConfig{
		Tag:         "bal-c1-h2",
		Selector:    []string{"hop-c1-h2-v4"},
		Strategy:    &xray.BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: "hop-c1-h2-v6",
	}, midCfg.Routing.Balancers[0])
	midOutMap := outboundJSONMap(t, midCfg)
	assert.Equal(t, "203.0.113.30", extractVLESSOutboundAddress(t, midOutMap["hop-c1-h2-v4"]))
	assert.Equal(t, "2001:db8::30", extractVLESSOutboundAddress(t, midOutMap["hop-c1-h2-v6"]))

	// Verify transit routing rule on mid uses balancerTag.
	var foundMidRule bool
	for _, r := range midCfg.Routing.Rules {
		if r.BalancerTag == "bal-c1-h2" {
			foundMidRule = true
			assert.Empty(t, r.OutboundTag)
			assert.Equal(t, []string{"transit-c1-h1"}, r.User)
		}
	}
	assert.True(t, foundMidRule)

	// 3. Exit node: no outgoing prefer hop -> Observatory & Balancers omitted!
	exitCfg, err := BuildNodeConfig(state, exit.Name)
	require.NoError(t, err)
	assert.Nil(t, exitCfg.Observatory)
	assert.Empty(t, exitCfg.Routing.Balancers)
	assert.Contains(t, inboundMap(exitCfg), "transit")
}

func TestPreferTransitFamilyL4DualStackListenersAndFailClosed(t *testing.T) {
	ha := makeHAProxyTestNode(11, "ha-edge", "192.0.2.11", "2001:db8::11", "10.250.0.11", `{"send_proxy_v2":true}`)
	ha2 := makeHAProxyTestNode(12, "ha-edge-2", "192.0.2.12", "2001:db8::12", "10.250.0.12", `{"send_proxy_v2":true}`)
	ha3 := makeHAProxyTestNode(13, "ha-edge-3", "192.0.2.13", "2001:db8::13", "10.250.0.13", `{"send_proxy_v2":true}`)
	ha4 := makeHAProxyTestNode(14, "ha-edge-4", "192.0.2.14", "2001:db8::14", "10.250.0.14", `{"send_proxy_v2":true}`)
	ha5 := makeHAProxyTestNode(15, "ha-edge-5", "192.0.2.15", "2001:db8::15", "10.250.0.15", `{"send_proxy_v2":true}`)
	xrTerm := makeUniversalNode(t, 2, "xr-term", "198.51.100.20", "2001:db8::20")
	xrTerm.WGIP = "10.250.0.2"

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha, ha2, ha3, ha4, ha5, xrTerm},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "ha-xr-v6p", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha.ID},
					{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyIPv6Prefer},
				},
			},
			{
				ID: 2, Name: "ha-xr-v4p", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha2.ID},
					{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyIPv4Prefer},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		},
	}

	// Both prefer chains share a single dual-stack client-l4 listener on port 443 with acceptProxyProtocol=true.
	cfg, err := BuildNodeConfig(state, xrTerm.Name)
	require.NoError(t, err)
	inbs := inboundMap(cfg)
	dual, ok := inbs["client-l4"]
	require.True(t, ok, "expected dual-stack client-l4 listener")
	assert.Equal(t, "::", dual.Listen)
	assert.Equal(t, 443, dual.Port)
	require.NotNil(t, dual.StreamSettings.Sockopt)
	assert.True(t, dual.StreamSettings.Sockopt.AcceptProxyProtocol)
	assert.False(t, dual.StreamSettings.Sockopt.V6Only)

	// Coexistence with wg0 on the same port splits dual-stack into client-l4-v4 (narrowed to PublicIPv4) + client-l4-v6.
	stateWG := state
	stateWG.Chains = append(append([]topology.ChainConfig(nil), state.Chains...), topology.ChainConfig{
		ID: 3, Name: "ha-xr-wg", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, NodeID: ha3.ID},
			{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	cfgWG, err := BuildNodeConfig(stateWG, xrTerm.Name)
	require.NoError(t, err)
	inbsWG := inboundMap(cfgWG)
	require.Contains(t, inbsWG, "client-l4-v4")
	require.Contains(t, inbsWG, "client-l4-v6")
	require.Contains(t, inbsWG, "client-l4-wg")
	assert.Equal(t, "198.51.100.20", inbsWG["client-l4-v4"].Listen)
	assert.Equal(t, "::", inbsWG["client-l4-v6"].Listen)
	assert.True(t, inbsWG["client-l4-v6"].StreamSettings.Sockopt.V6Only)

	// Coexistence of prefer L4 chains with single-family ipv4 and ipv6 L4 chains on the same
	// (port, acceptProxy) coalesces into the dual-stack client-l4 listener without bind or tag collisions.
	stateMixed := state
	stateMixed.Chains = append(append([]topology.ChainConfig(nil), state.Chains...),
		topology.ChainConfig{
			ID: 4, Name: "ha-xr-v4", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha4.ID},
				{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyIPv4},
			},
		},
		topology.ChainConfig{
			ID: 5, Name: "ha-xr-v6", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: ha5.ID},
				{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyIPv6},
			},
		},
	)
	stateMixed.Bindings = append(append([]topology.SubscriptionBinding(nil), state.Bindings...),
		topology.SubscriptionBinding{XrayEmail: "carol", ChainID: 4, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		topology.SubscriptionBinding{XrayEmail: "dave", ChainID: 5, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
	)
	cfgMixed, err := BuildNodeConfig(stateMixed, xrTerm.Name)
	require.NoError(t, err)
	inbsMixed := inboundMap(cfgMixed)
	require.Contains(t, inbsMixed, "client-l4")
	assert.NotContains(t, inbsMixed, "client-l4-v4")
	assert.NotContains(t, inbsMixed, "client-l4-v6")

	// Mixed prefer + ipv4 + ipv6 + wg0 on the same port splits cleanly into client-l4-v4 + client-l4-v6 + client-l4-wg.
	stateMixedWG := stateMixed
	stateMixedWG.Chains = append(append([]topology.ChainConfig(nil), stateMixed.Chains...), topology.ChainConfig{
		ID: 6, Name: "ha-xr-wg-mixed", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, NodeID: ha3.ID},
			{HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: topology.TransitFamilyWG0},
		},
	})
	cfgMixedWG, err := BuildNodeConfig(stateMixedWG, xrTerm.Name)
	require.NoError(t, err)
	inbsMixedWG := inboundMap(cfgMixedWG)
	require.Contains(t, inbsMixedWG, "client-l4-v4")
	require.Contains(t, inbsMixedWG, "client-l4-v6")
	require.Contains(t, inbsMixedWG, "client-l4-wg")

	// Fail-closed: missing IPv6 on target or source fails closed for both ipv6_prefer and ipv4_prefer.
	for _, fam := range []string{topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer} {
		noTargetV6 := xrTerm
		noTargetV6.PublicIPv6 = ""
		_, err := BuildNodeConfig(topology.ClusterState{
			Nodes: []topology.NodeConfig{ha, noTargetV6},
			Chains: []topology.ChainConfig{{
				ID: 10, Name: "bad-target-v6", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: noTargetV6.ID, TransitFamily: fam}},
			}},
		}, noTargetV6.Name)
		require.Error(t, err, "expected missing target public_ipv6 to fail for %s", fam)

		noSrcV6 := ha
		noSrcV6.PublicIPv6 = ""
		_, err = BuildNodeConfig(topology.ClusterState{
			Nodes: []topology.NodeConfig{noSrcV6, xrTerm},
			Chains: []topology.ChainConfig{{
				ID: 11, Name: "bad-src-v6", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: noSrcV6.ID}, {HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: fam}},
			}},
		}, xrTerm.Name)
		require.Error(t, err, "expected missing source public_ipv6 to fail for %s", fam)

		noTargetV4 := xrTerm
		noTargetV4.PublicIPv4 = ""
		_, err = BuildNodeConfig(topology.ClusterState{
			Nodes: []topology.NodeConfig{ha, noTargetV4},
			Chains: []topology.ChainConfig{{
				ID: 12, Name: "bad-target-v4", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha.ID}, {HopOrder: 1, NodeID: noTargetV4.ID, TransitFamily: fam}},
			}},
		}, noTargetV4.Name)
		require.Error(t, err, "expected missing target public_ipv4 to fail for %s", fam)

		noSrcV4 := ha
		noSrcV4.PublicIPv4 = ""
		_, err = BuildNodeConfig(topology.ClusterState{
			Nodes: []topology.NodeConfig{noSrcV4, xrTerm},
			Chains: []topology.ChainConfig{{
				ID: 13, Name: "bad-src-v4", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: noSrcV4.ID}, {HopOrder: 1, NodeID: xrTerm.ID, TransitFamily: fam}},
			}},
		}, xrTerm.Name)
		require.Error(t, err, "expected missing source public_ipv4 to fail for %s", fam)
	}
}

func extractVLESSOutboundAddress(t *testing.T, obj map[string]any) string {
	t.Helper()
	settings, ok := obj["settings"].(map[string]any)
	require.True(t, ok)
	vnext, ok := settings["vnext"].([]any)
	require.True(t, ok)
	require.Len(t, vnext, 1)
	entry, ok := vnext[0].(map[string]any)
	require.True(t, ok)
	addr, _ := entry["address"].(string)
	return addr
}

func extractOutboundDialerProxy(t *testing.T, obj map[string]any) string {
	t.Helper()
	stream, ok := obj["streamSettings"].(map[string]any)
	require.True(t, ok)
	sockopt, ok := stream["sockopt"].(map[string]any)
	require.True(t, ok)
	dp, _ := sockopt["dialerProxy"].(string)
	return dp
}
