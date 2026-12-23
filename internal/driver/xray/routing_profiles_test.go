package xray_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func testKeypair(t *testing.T) (string, string) {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	return kp.PrivateKey, kp.PublicKey
}

func TestXrayRoutingProfilesOrderingAutoSniffAndDirectGuard(t *testing.T) {
	priv1, pub1 := testKeypair(t)
	gwParsed, err := upstream.ParseAndValidate("socks://198.51.100.55:1080#gw1", upstream.ValidateOptions{})
	require.NoError(t, err)
	normGW, err := gwParsed.Spec()
	require.NoError(t, err)

	exitNode := topology.NodeConfig{
		ID: 1, Name: "exit-1", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "192.0.2.10", RealityMode: topology.RealityModeExternal,
		RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
		SniffingMode: topology.SniffingModeAuto,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{exitNode},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "c1", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1}},
		}},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: "11111111-1111-4111-8111-111111111111", XrayEmail: "u@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
		RoutingProfiles: []topology.RoutingProfileConfig{{
			ID: 10, Name: "ru-split", CoreType: topology.RoutingCoreTypeXray, Enabled: true,
			Rules: []topology.RoutingRuleConfig{
				{Action: topology.RoutingActionGateway, GatewayID: 7, Domains: []string{"geosite:category-ru"}},
				{Action: topology.RoutingActionBlock, IPs: []string{"203.0.113.0/24"}, Ports: "443"},
				{Action: topology.RoutingActionDirect, Domains: []string{"domain:example.com"}},
			},
		}},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			1: {{NodeID: 1, ProfileID: 10, Priority: 1}},
		},
		RoutingGatewayConfigs: map[int64]*upstream.NormalizedConfig{
			7: normGW,
		},
	}

	cfg, err := BuildNodeConfig(state, "exit-1")
	require.NoError(t, err)

	require.GreaterOrEqual(t, len(cfg.Routing.Rules), 8)
	assert.Equal(t, []string{"api"}, cfg.Routing.Rules[0].InboundTag)
	assert.Equal(t, "block", cfg.Routing.Rules[1].OutboundTag)
	assert.Equal(t, "block", cfg.Routing.Rules[2].OutboundTag)
	assert.Equal(t, []string{"bittorrent"}, cfg.Routing.Rules[3].Protocol)
	assert.Equal(t, "rp-gw-7", cfg.Routing.Rules[4].OutboundTag)
	assert.Equal(t, []string{"geosite:category-ru"}, cfg.Routing.Rules[4].Domain)
	assert.Equal(t, "block", cfg.Routing.Rules[5].OutboundTag)
	assert.Equal(t, "443", cfg.Routing.Rules[5].Port)
	assert.Equal(t, "rp-direct", cfg.Routing.Rules[6].OutboundTag)

	priv2, pub2 := testKeypair(t)
	relayNode := topology.NodeConfig{
		ID: 2, Name: "relay-1", Enabled: true, CoreType: topology.CoreTypeXray,
		PublicIPv4: "198.51.100.10", RealityMode: topology.RealityModeExternal,
		RealitySNI: "relay.example.com", RealityDest: "relay.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
		SniffingMode: topology.SniffingModeAuto,
	}
	relayState := topology.ClusterState{
		Nodes: []topology.NodeConfig{relayNode, exitNode},
		Chains: []topology.ChainConfig{{
			ID: 2, Name: "c2", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 1, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "22222222-2222-4222-8222-222222222222"},
			},
		}},
		RoutingProfiles: []topology.RoutingProfileConfig{{
			ID: 11, Name: "direct-only", CoreType: topology.RoutingCoreTypeXray, Enabled: true,
			Rules: []topology.RoutingRuleConfig{{Action: topology.RoutingActionDirect, Domains: []string{"example.com"}}},
		}},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			2: {{NodeID: 2, ProfileID: 11, Priority: 1}},
		},
	}
	_, err = BuildNodeConfig(relayState, "relay-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "relay")

	relayState.RoutingProfiles[0].Rules = []topology.RoutingRuleConfig{{Action: topology.RoutingActionBlock, Domains: []string{"ads.example.com"}}}
	relayCfg, err := BuildNodeConfig(relayState, "relay-1")
	require.NoError(t, err)
	var clientInb *xray.InboundConfig
	for i := range relayCfg.Inbounds {
		if relayCfg.Inbounds[i].Tag != "api" {
			clientInb = &relayCfg.Inbounds[i]
			break
		}
	}
	require.NotNil(t, clientInb)
	require.NotNil(t, clientInb.Sniffing)
	assert.True(t, clientInb.Sniffing.Enabled)
}

func TestXrayHopPoolURLTestAndFailoverBalancers(t *testing.T) {
	priv1, pub1 := testKeypair(t)
	priv2, pub2 := testKeypair(t)
	priv3, pub3 := testKeypair(t)
	mkNode := func(id int64, name, ip, priv, pub string) topology.NodeConfig {
		return topology.NodeConfig{
			ID: id, Name: name, Enabled: true, CoreType: topology.CoreTypeXray,
			PublicIPv4: ip, RealityMode: topology.RealityModeExternal,
			RealitySNI: name + ".example.com", RealityDest: name + ".example.com:443",
			RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: "1122aabb",
		}
	}
	nodes := []topology.NodeConfig{
		mkNode(1, "entry", "192.0.2.1", priv1, pub1),
		mkNode(2, "pool-a", "198.51.100.2", priv2, pub2),
		mkNode(3, "pool-b", "203.0.113.3", priv3, pub3),
	}

	for _, strategy := range []string{topology.PoolStrategyURLTest, topology.PoolStrategyFailover} {
		state := topology.ClusterState{
			Nodes: nodes,
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "pooled", Enabled: true, EgressMode: topology.ChainModeDirect,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111", PoolGroup: "eu", PoolStrategy: strategy},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "22222222-2222-4222-8222-222222222222", PoolGroup: "eu", PoolStrategy: strategy},
				},
			}},
		}
		cfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		require.Len(t, cfg.Routing.Balancers, 1)
		bal := cfg.Routing.Balancers[0]
		assert.Equal(t, "bal-c1-h1", bal.Tag)
		assert.Equal(t, "leastPing", bal.Strategy.Type)
		if strategy == topology.PoolStrategyFailover {
			assert.Equal(t, []string{"hop-c1-h1"}, bal.Selector)
			assert.Equal(t, "hop-c1-h2", bal.FallbackTag)
		} else {
			assert.Equal(t, []string{"hop-c1-h1", "hop-c1-h2"}, bal.Selector)
			assert.Empty(t, bal.FallbackTag)
		}
		require.NotNil(t, cfg.Observatory)
	}
}
