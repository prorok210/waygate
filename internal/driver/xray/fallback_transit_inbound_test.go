package xray_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
)

func TestXrayFallbackTransitInboundBalancerAndSharedExitUUID(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	entry := topology.NodeConfig{
		ID: 1, Name: "xr-fb-entry", CoreType: topology.CoreTypeXray, Enabled: true,
		PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
	}
	exit := topology.NodeConfig{
		ID: 2, Name: "xr-fb-exit", CoreType: topology.CoreTypeXray, Enabled: true,
		PublicIPv4: "198.51.100.20", PublicIPv6: "2001:db8::20", PublicDomain: "exit.example.com",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"ws-cdn","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443}
			]
		}`,
	}

	tuuid := "12345678-1234-4123-8123-1234567890ab"
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, exit},
		Chains: []topology.ChainConfig{{
			ID: 7, Name: "xr-fb-chain", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
				{
					HopOrder:                  1,
					Kind:                      topology.ChainHopKindNode,
					NodeID:                    exit.ID,
					TransitFamily:             topology.TransitFamilyIPv4,
					FallbackTransitInboundTag: "ws-cdn",
					TransitUUID:               tuuid,
				},
			},
		}},
	}

	entryCfg, err := BuildNodeConfig(state, entry.Name)
	require.NoError(t, err)
	require.Len(t, entryCfg.Routing.Balancers, 1)
	bal := entryCfg.Routing.Balancers[0]
	assert.Equal(t, "bal-c7-h1", bal.Tag)
	assert.Equal(t, []string{"hop-c7-h1-pri"}, bal.Selector)
	assert.Equal(t, "hop-c7-h1-fb", bal.FallbackTag)
	assert.False(t, strings.HasPrefix(bal.FallbackTag, bal.Selector[0]), "primary selector tag must not prefix-match fallback tag")
	require.NotNil(t, entryCfg.Observatory)
	assert.Equal(t, []string{"hop-c7-h1-pri"}, entryCfg.Observatory.SubjectSelector)

	var priPort, fbPort int
	var fbHost string
	for _, raw := range entryCfg.Outbounds {
		var ob struct {
			Tag      string `json:"tag"`
			Settings *struct {
				Vnext []struct {
					Address string `json:"address"`
					Port    int    `json:"port"`
				} `json:"vnext"`
			} `json:"settings"`
		}
		require.NoError(t, json.Unmarshal(raw, &ob))
		if ob.Tag == "hop-c7-h1-pri" && ob.Settings != nil && len(ob.Settings.Vnext) == 1 {
			priPort = ob.Settings.Vnext[0].Port
		}
		if ob.Tag == "hop-c7-h1-fb" && ob.Settings != nil && len(ob.Settings.Vnext) == 1 {
			fbPort = ob.Settings.Vnext[0].Port
			fbHost = ob.Settings.Vnext[0].Address
		}
	}
	assert.Equal(t, 8444, priPort)
	assert.Equal(t, 443, fbPort)
	assert.Equal(t, "cdn.example.com", fbHost)

	// Exit node hosts BOTH primary and ws-cdn listeners with the shared transit_uuid and routes both to egress-c7.
	exitCfg, err := BuildNodeConfig(state, exit.Name)
	require.NoError(t, err)
	var hasPri, hasFB bool
	for _, inb := range exitCfg.Inbounds {
		if inb.Tag == "transit-v4" && inb.Port == 8444 {
			hasPri = true
		}
		if inb.Tag == "transit-ws-cdn" && inb.Port == 8445 {
			hasFB = true
		}
	}
	assert.True(t, hasPri)
	assert.True(t, hasFB)

	var egressRules int
	for _, r := range exitCfg.Routing.Rules {
		if r.OutboundTag == "egress-c7" && len(r.User) == 1 && r.User[0] == "transit-c7-h1" {
			egressRules++
		}
	}
	assert.Equal(t, 2, egressRules)

	// Routing signature changes when fallback_transit_inbound_tag changes.
	stateWithoutFB := state
	stateWithoutFB.Chains = []topology.ChainConfig{{
		ID: 7, Name: "xr-fb-chain", Enabled: true, EgressMode: topology.ChainModeDirect,
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tuuid},
		},
	}}
	// Add a second chain sharing entry port so ComputeNodeChainRoutingSig includes secondary chain.
	state.Chains = append(state.Chains, topology.ChainConfig{
		ID: 1, Name: "primary", Enabled: true, EgressMode: topology.ChainModeDirect,
		Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID}},
	})
	state.Bindings = []topology.SubscriptionBinding{
		{ChainID: 7, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "u@example.com", Status: topology.UserStatusActive, Enabled: true},
	}
	stateWithoutFB.Chains = append(stateWithoutFB.Chains, state.Chains[1])
	stateWithoutFB.Bindings = state.Bindings
	assert.NotEqual(t, computeNodeChainRoutingSig(state, entry.Name), computeNodeChainRoutingSig(stateWithoutFB, entry.Name))
}

func TestXrayPreferPlusFallbackTransitInbound(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	entry := topology.NodeConfig{
		ID: 1, Name: "xr-pf-entry", CoreType: topology.CoreTypeXray, Enabled: true,
		PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
	}
	exit := topology.NodeConfig{
		ID: 2, Name: "xr-pf-exit", CoreType: topology.CoreTypeXray, Enabled: true,
		PublicIPv4: "198.51.100.20", PublicIPv6: "2001:db8::20", PublicDomain: "exit.example.com",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"ws-cdn","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443}
			]
		}`,
	}
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, exit},
		Chains: []topology.ChainConfig{{
			ID: 8, Name: "xr-pf-chain", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: entry.ID},
				{
					HopOrder:                  1,
					Kind:                      topology.ChainHopKindNode,
					NodeID:                    exit.ID,
					TransitFamily:             topology.TransitFamilyIPv6Prefer,
					FallbackTransitInboundTag: "ws-cdn",
					TransitUUID:               "22345678-1234-4123-8123-1234567890ab",
				},
			},
		}},
	}
	entryCfg, err := BuildNodeConfig(state, entry.Name)
	require.NoError(t, err)
	require.Len(t, entryCfg.Routing.Balancers, 1)
	bal := entryCfg.Routing.Balancers[0]
	assert.Equal(t, []string{"hop-c8-h1-v6", "hop-c8-h1-v4"}, bal.Selector)
	assert.Equal(t, "hop-c8-h1-fb", bal.FallbackTag)
	assert.Equal(t, []string{"hop-c8-h1-v4", "hop-c8-h1-v6"}, entryCfg.Observatory.SubjectSelector)
}
