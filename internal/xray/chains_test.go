package xray

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func makeUniversalNode(t *testing.T, id int64, name, v4, v6 string) topology.NodeConfig {
	t.Helper()
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		PublicIPv4:        v4,
		PublicIPv6:        v6,
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        name + ".example.com",
		CoverTLSPort:      9443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "01020304",
		Enabled:           true,
	}
}

func inboundMap(cfg *Config) map[string]InboundConfig {
	out := make(map[string]InboundConfig, len(cfg.Inbounds))
	for _, inb := range cfg.Inbounds {
		out[inb.Tag] = inb
	}
	return out
}

func outboundJSONMap(t *testing.T, cfg *Config) map[string]map[string]any {
	t.Helper()
	out := make(map[string]map[string]any, len(cfg.Outbounds))
	for _, raw := range cfg.Outbounds {
		var m map[string]any
		require.NoError(t, json.Unmarshal(raw, &m))
		out[requireString(t, m["tag"])] = m
	}
	return out
}

func TestValidateWGIP(t *testing.T) {
	require.NoError(t, topology.ValidateWGIP(""))
	for _, okIP := range []string{
		"10.0.0.1",
		"10.250.0.1",
		"172.16.0.1",
		"172.28.240.2",
		"192.168.1.1",
		"100.64.0.1",
		"100.127.255.254",
		"fd00::1",
		"fd00:db8::10",
	} {
		require.NoErrorf(t, topology.ValidateWGIP(okIP), "ValidateWGIP(%q)", okIP)
	}

	for _, badIP := range []string{
		" ",
		" 10.250.0.1",
		"0.0.0.0",
		"::",
		"127.0.0.1",
		"::1",
		"169.254.169.254",
		"fe80::1",
		"fe80::1%eth0",
		"10.250.0.1%wg0",
		"224.0.0.1",
		"ff02::1",
		"fc00::1",
		"::ffff:10.250.0.1",
		"203.0.113.10",
		"198.51.100.1",
		"2001:db8::1",
		"not-an-ip",
	} {
		require.Errorf(t, topology.ValidateWGIP(badIP), "expected ValidateWGIP(%q) to fail", badIP)
	}
}

func TestFormatAndParseChainUserEmail(t *testing.T) {
	formatted := topology.FormatChainUserEmail("alice/phone", 42)
	assert.Equal(t, "alice/phone#c42", formatted)

	base, cid, ok := topology.ParseChainUserEmail(formatted)
	require.True(t, ok)
	assert.Equal(t, "alice/phone", base)
	assert.Equal(t, int64(42), cid)

	for _, invalid := range []string{
		"",
		"alice",
		"#c12",
		"alice#c",
		"alice#c0",
		"alice#c01",
		"alice#c-1",
		"alice#cabc",
		"alice#c12x",
	} {
		b, id, parsed := topology.ParseChainUserEmail(invalid)
		assert.Falsef(t, parsed, "ParseChainUserEmail(%q)", invalid)
		assert.Empty(t, b)
		assert.Zero(t, id)
	}
}

func TestTopologicalNodeOrder(t *testing.T) {
	n1 := topology.NodeConfig{ID: 1, Name: "entry-a", Enabled: true}
	n2 := topology.NodeConfig{ID: 2, Name: "mid-b", Enabled: true}
	n3 := topology.NodeConfig{ID: 3, Name: "mid-c", Enabled: true}
	n4 := topology.NodeConfig{ID: 4, Name: "exit-d", Enabled: true}
	n5 := topology.NodeConfig{ID: 5, Name: "alpha-unused", Enabled: true}

	chains := []topology.ChainConfig{
		{
			ID:         1,
			Name:       "4hop",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: 1},
				{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 2, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 3, NodeID: 4, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		},
		{
			ID:         2,
			Name:       "disabled-reverse",
			EgressMode: topology.ChainModeDirect,
			Enabled:    false,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: 4},
				{HopOrder: 1, NodeID: 1, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		},
	}

	ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{n1, n2, n3, n4, n5}, chains)
	names := make([]string, len(ordered))
	for i, n := range ordered {
		names[i] = n.Name
	}
	// Ready initially: alpha-unused (n5) and exit-d (n4). alpha-unused < exit-d by Name ASC.
	// Popping exit-d unlocks mid-c, then mid-b, then entry-a.
	assert.Equal(t, []string{"alpha-unused", "exit-d", "mid-c", "mid-b", "entry-a"}, names)

	// Ties broken deterministically by Name ASC, ID ASC even with identical names.
	tieA := topology.NodeConfig{ID: 20, Name: "same"}
	tieB := topology.NodeConfig{ID: 10, Name: "same"}
	tieOrder := topology.TopologicalNodeOrder([]topology.NodeConfig{tieA, tieB}, nil)
	require.Len(t, tieOrder, 2)
	assert.Equal(t, int64(10), tieOrder[0].ID)
	assert.Equal(t, int64(20), tieOrder[1].ID)

	// Cross-chain cycle still returns all nodes deterministically without looping.
	cycleChains := []topology.ChainConfig{
		{ID: 10, Enabled: true, EgressMode: topology.ChainModeDirect, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}, {HopOrder: 1, NodeID: 2}}},
		{ID: 11, Enabled: true, EgressMode: topology.ChainModeDirect, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}, {HopOrder: 1, NodeID: 1}}},
	}
	cycleOrder := topology.TopologicalNodeOrder([]topology.NodeConfig{n2, n1}, cycleChains)
	require.Len(t, cycleOrder, 2)
}

func TestGraphOneHopDirectAndGatewayWithSNIMux(t *testing.T) {
	n1 := makeUniversalNode(t, 1, "node-1", "192.0.2.10", "2001:db8::10")
	n1.ExitSNIMux = true
	n1.DirectPort = 8443

	u1 := genUUID(t)
	u2 := genUUID(t)

	stateDirect := topology.ClusterState{
		Nodes: []topology.NodeConfig{n1},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "direct-1",
				Label:      "Direct",
				EntryPort:  0,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 1, ClientUUID: u2, Status: topology.UserStatusDisabled},
		},
	}

	cfg, err := BuildNodeConfig(stateDirect, "node-1")
	require.NoError(t, err)
	inbs := inboundMap(cfg)
	assert.Contains(t, inbs, "api")
	assert.Contains(t, inbs, "client-v4")
	assert.Contains(t, inbs, "client-v6")
	assert.NotContains(t, inbs, "transit-v4", "1-hop entry-only node must not emit transit inbound")

	c4 := inbs["client-v4"]
	assert.Equal(t, "127.0.0.1", c4.Listen)
	assert.Equal(t, 8443, c4.Port)
	require.NotNil(t, c4.StreamSettings.Sockopt)
	assert.True(t, c4.StreamSettings.Sockopt.AcceptProxyProtocol)
	clients := requireVLESSClients(t, c4)
	require.Len(t, clients, 1)
	assert.Equal(t, "alice#c1", clients[0].Email)
	assert.Equal(t, u1, clients[0].ID)

	c6 := inbs["client-v6"]
	assert.Equal(t, "::1", c6.Listen)
	assert.Equal(t, 8443, c6.Port)
	require.NotNil(t, c6.StreamSettings.Sockopt)
	assert.True(t, c6.StreamSettings.Sockopt.V6Only)
	assert.True(t, c6.StreamSettings.Sockopt.AcceptProxyProtocol)

	outs := outboundJSONMap(t, cfg)
	assert.Equal(t, "freedom", outs["egress-c1"]["protocol"])
	assert.Equal(t, map[string]any{}, outs["egress-c1"]["settings"])
	assert.Equal(t, "UseIP", requireMap(t, requireMap(t, outs["egress-c1"]["streamSettings"])["sockopt"])["domainStrategy"])
	assert.Equal(t, "blackhole", outs["block"]["protocol"])

	// Base rules 0..3 + client->egress-c1 + catch-all block.
	require.Len(t, cfg.Routing.Rules, 6)
	assert.Equal(t, []string{"client-v4", "client-v6"}, cfg.Routing.Rules[4].InboundTag)
	assert.Empty(t, cfg.Routing.Rules[4].User)
	assert.Equal(t, "egress-c1", cfg.Routing.Rules[4].OutboundTag)
	assert.Equal(t, "tcp,udp", cfg.Routing.Rules[5].Network)
	assert.Equal(t, "block", cfg.Routing.Rules[5].OutboundTag)

	// Verify BuildInboundUsers returns client-v4 and client-v6 with alice#c1.
	inboundUsers, err := BuildInboundUsers(stateDirect, "node-1")
	require.NoError(t, err)
	require.Len(t, inboundUsers, 2)
	assert.Equal(t, "client-v4", inboundUsers[0].Tag)
	assert.Equal(t, "client-v6", inboundUsers[1].Tag)
	require.Len(t, inboundUsers[0].Users, 1)
	assert.Equal(t, "alice#c1", inboundUsers[0].Users[0].Email)

	// Switch to 1-hop gateway mode without SNI mux.
	n1.ExitSNIMux = false
	stateGW := stateDirect
	stateGW.Nodes = []topology.NodeConfig{n1}
	stateGW.Chains[0].EgressMode = topology.ChainModeGateway
	stateGW.Chains[0].GatewayID = 7
	stateGW.Chains[0].GatewayConfig = makeGatewaySpec("203.0.113.50")

	gwCfg, err := BuildNodeConfig(stateGW, "node-1")
	require.NoError(t, err)
	gwInbs := inboundMap(gwCfg)
	assert.Contains(t, gwInbs, "client")
	assert.NotContains(t, gwInbs, "client-v4")
	assert.NotContains(t, gwInbs, "client-v6")
	assert.Equal(t, "::", gwInbs["client"].Listen)
	assert.Equal(t, 443, gwInbs["client"].Port)
	assert.Nil(t, gwInbs["client"].StreamSettings.Sockopt)
	gwOuts := outboundJSONMap(t, gwCfg)
	assert.Equal(t, "socks", gwOuts["egress-c1"]["protocol"])
	assert.Equal(t, "egress-c1", gwOuts["egress-c1"]["tag"])
}

func TestGraphTwoThreeFourHopChainsAndTrafficIsolation(t *testing.T) {
	n1 := makeUniversalNode(t, 1, "n1", "192.0.2.1", "")
	n2 := makeUniversalNode(t, 2, "n2", "192.0.2.2", "")
	n3 := makeUniversalNode(t, 3, "n3", "198.51.100.3", "")
	n4 := makeUniversalNode(t, 4, "n4", "203.0.113.4", "")

	tu1, tu2, tu3 := genUUID(t), genUUID(t), genUUID(t)
	cu1 := genUUID(t)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{n1, n2, n3, n4},
		Chains: []topology.ChainConfig{
			{
				ID:         9,
				Name:       "four-hop",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu1},
					{HopOrder: 2, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu2},
					{HopOrder: 3, NodeID: 4, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu3},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 9, ClientUUID: cu1, Status: topology.UserStatusActive},
		},
	}

	// Hop 0 (n1): only client-v4 inbound with alice#c9, outbound hop-c9-h1 -> n2.
	cfg1, err := BuildNodeConfig(state, "n1")
	require.NoError(t, err)
	inbs1 := inboundMap(cfg1)
	assert.Contains(t, inbs1, "client-v4")
	assert.NotContains(t, inbs1, "transit-v4")
	assert.Equal(t, "alice#c9", requireVLESSClients(t, inbs1["client-v4"])[0].Email)
	outs1 := outboundJSONMap(t, cfg1)
	assert.Contains(t, outs1, "hop-c9-h1")
	assert.Equal(t, "192.0.2.2", requireMap(t, requireSlice(t, requireMap(t, outs1["hop-c9-h1"]["settings"])["vnext"])[0])["address"])

	// Intermediate hops n2, n3: dynamic transit-v4 ONLY, no client inbound, static transit-c9-h1 / transit-c9-h2.
	cfg2, err := BuildNodeConfig(state, "n2")
	require.NoError(t, err)
	inbs2 := inboundMap(cfg2)
	assert.Contains(t, inbs2, "transit-v4")
	assert.NotContains(t, inbs2, "transit-v6")
	assert.NotContains(t, inbs2, "transit-wg")
	assert.NotContains(t, inbs2, "client-v4")
	t2Clients := requireVLESSClients(t, inbs2["transit-v4"])
	require.Len(t, t2Clients, 1)
	assert.Equal(t, "transit-c9-h1", t2Clients[0].Email)
	assert.Equal(t, tu1, t2Clients[0].ID)
	assert.Empty(t, t2Clients[0].Flow)
	outs2 := outboundJSONMap(t, cfg2)
	assert.Contains(t, outs2, "hop-c9-h2")
	assert.Equal(t, "AsIs", cfg2.Routing.DomainStrategy)
	assert.False(t, inbs2["transit-v4"].Sniffing.Enabled)
	require.Len(t, cfg2.Routing.Rules, 5) // 3 base (no CIDR block on relay) + transit forward + catch-all
	assert.Equal(t, "hop-c9-h2", cfg2.Routing.Rules[3].OutboundTag)
	assert.Equal(t, []string{"transit-c9-h1"}, cfg2.Routing.Rules[3].User)

	cfg3, err := BuildNodeConfig(state, "n3")
	require.NoError(t, err)
	assert.Equal(t, "AsIs", cfg3.Routing.DomainStrategy)
	require.Len(t, cfg3.Routing.Rules, 5)
	assert.Equal(t, "transit-c9-h2", requireVLESSClients(t, inboundMap(cfg3)["transit-v4"])[0].Email)
	assert.Equal(t, "hop-c9-h3", cfg3.Routing.Rules[3].OutboundTag)

	// Final hop n4: transit-v4 -> egress-c9 (freedom).
	cfg4, err := BuildNodeConfig(state, "n4")
	require.NoError(t, err)
	assert.Equal(t, "IPOnDemand", cfg4.Routing.DomainStrategy)
	assert.True(t, inboundMap(cfg4)["transit-v4"].Sniffing.Enabled)
	assert.Equal(t, "transit-c9-h3", requireVLESSClients(t, inboundMap(cfg4)["transit-v4"])[0].Email)
	egressC9 := outboundJSONMap(t, cfg4)["egress-c9"]
	assert.Equal(t, "freedom", egressC9["protocol"])
	assert.Equal(t, map[string]any{}, egressC9["settings"])
	assert.Equal(t, "UseIP", requireMap(t, requireMap(t, egressC9["streamSettings"])["sockopt"])["domainStrategy"])
	require.Len(t, cfg4.Routing.Rules, 6)
	assert.Equal(t, "egress-c9", cfg4.Routing.Rules[4].OutboundTag)

	// BuildInboundUsers must return empty on transit/exit-only nodes n2, n3, n4.
	for _, transitOnly := range []string{"n2", "n3", "n4"} {
		iu, err := BuildInboundUsers(state, transitOnly)
		require.NoError(t, err)
		assert.Emptyf(t, iu, "node %s should have no live client inbound users", transitOnly)
	}
}

func TestGraphIPv6TransitFixesAndWG0Transit(t *testing.T) {
	// Case A: Dual-stack entry (IPv4 client endpoint, PublishIPv6=false) -> IPv6 transit -> gateway
	entryV4 := makeUniversalNode(t, 1, "entry-v4", "192.0.2.10", "2001:db8::9")
	exitV6 := makeUniversalNode(t, 2, "exit-v6", "198.51.100.10", "2001:db8::10")

	stateV4ToV6 := topology.ClusterState{
		Nodes: []topology.NodeConfig{entryV4, exitV6},
		Chains: []topology.ChainConfig{
			{
				ID:            1,
				Name:          "v4-to-v6",
				EgressMode:    topology.ChainModeGateway,
				GatewayID:     5,
				GatewayConfig: makeGatewaySpec("203.0.113.50"),
				Enabled:       true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: genUUID(t)},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		},
	}

	entryCfg, err := BuildNodeConfig(stateV4ToV6, "entry-v4")
	require.NoError(t, err)
	entryOuts := outboundJSONMap(t, entryCfg)
	vnextAddr := requireString(t, requireMap(t, requireSlice(t, requireMap(t, entryOuts["hop-c1-h1"]["settings"])["vnext"])[0])["address"])
	assert.Equal(t, "2001:db8::10", vnextAddr)
	assert.Equal(t, "AsIs", entryCfg.Routing.DomainStrategy)
	require.Len(t, entryCfg.Routing.Rules, 5)
	assert.Equal(t, []string{"client"}, entryCfg.Routing.Rules[3].InboundTag)
	assert.Equal(t, "hop-c1-h1", entryCfg.Routing.Rules[3].OutboundTag)

	exitCfg, err := BuildNodeConfig(stateV4ToV6, "exit-v6")
	require.NoError(t, err)
	exitInbs := inboundMap(exitCfg)
	assert.NotContains(t, exitInbs, "transit-v4", "exit-v6 only receives ipv6 transit, must not emit transit-v4")
	assert.Contains(t, exitInbs, "transit-v6")
	assert.Equal(t, "::", exitInbs["transit-v6"].Listen)
	assert.True(t, exitInbs["transit-v6"].StreamSettings.Sockopt.V6Only)

	// Case B: IPv6 client -> IPv4 transit -> direct (proving legacy IPv6 forcing bug is fixed!)
	entryDual := makeUniversalNode(t, 1, "entry-dual", "192.0.2.20", "2001:db8::20")
	exitDual := makeUniversalNode(t, 2, "exit-dual", "198.51.100.20", "2001:db8::21")

	stateV6ToV4 := topology.ClusterState{
		Nodes: []topology.NodeConfig{entryDual, exitDual},
		Chains: []topology.ChainConfig{
			{
				ID:         2,
				Name:       "v6-to-v4",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		},
	}

	entryDualCfg, err := BuildNodeConfig(stateV6ToV4, "entry-dual")
	require.NoError(t, err)
	// Unified dual-stack client inbound routes to hop-c2-h1 (which dials IPv4 198.51.100.20, NEVER IPv6!).
	assert.Equal(t, "AsIs", entryDualCfg.Routing.DomainStrategy)
	require.Len(t, entryDualCfg.Routing.Rules, 5)
	assert.Equal(t, []string{"client"}, entryDualCfg.Routing.Rules[3].InboundTag)
	assert.Equal(t, "hop-c2-h1", entryDualCfg.Routing.Rules[3].OutboundTag)
	dialAddr := requireString(t, requireMap(t, requireSlice(t, requireMap(t, outboundJSONMap(t, entryDualCfg)["hop-c2-h1"]["settings"])["vnext"])[0])["address"])
	assert.Equal(t, "198.51.100.20", dialAddr)

	exitDualCfg, err := BuildNodeConfig(stateV6ToV4, "exit-dual")
	require.NoError(t, err)
	exitDualInbs := inboundMap(exitDualCfg)
	assert.Contains(t, exitDualInbs, "transit-v4")
	assert.NotContains(t, exitDualInbs, "transit-v6", "exit-dual must NOT emit transit-v6 when only ipv4 transit is used")

	// Case C: wg0 transit (security: "none" on wg_ip)
	entryWG := makeUniversalNode(t, 1, "entry-wg", "192.0.2.30", "")
	entryWG.WGIP = "10.250.0.1"
	exitWG := makeUniversalNode(t, 2, "exit-wg", "198.51.100.30", "")
	exitWG.WGIP = "10.250.0.2"

	stateWG := topology.ClusterState{
		Nodes: []topology.NodeConfig{entryWG, exitWG},
		Chains: []topology.ChainConfig{
			{
				ID:         3,
				Name:       "wg-transit",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: genUUID(t)},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 3, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		},
	}

	entryWGCfg, err := BuildNodeConfig(stateWG, "entry-wg")
	require.NoError(t, err)
	wgOut := outboundJSONMap(t, entryWGCfg)["hop-c3-h1"]
	assert.Equal(t, "10.250.0.2", requireMap(t, requireSlice(t, requireMap(t, wgOut["settings"])["vnext"])[0])["address"])
	wgOutStream := requireMap(t, wgOut["streamSettings"])
	assert.Equal(t, "xhttp", wgOutStream["network"])
	assert.Equal(t, "none", wgOutStream["security"])
	assert.NotContains(t, wgOutStream, "realitySettings")

	exitWGCfg, err := BuildNodeConfig(stateWG, "exit-wg")
	require.NoError(t, err)
	exitWGInbs := inboundMap(exitWGCfg)
	assert.Contains(t, exitWGInbs, "transit-wg")
	assert.NotContains(t, exitWGInbs, "transit-v4")
	assert.NotContains(t, exitWGInbs, "transit-v6")
	twg := exitWGInbs["transit-wg"]
	assert.Equal(t, "10.250.0.2", twg.Listen)
	assert.Equal(t, 8444, twg.Port)
	assert.Equal(t, "xhttp", twg.StreamSettings.Network)
	assert.Equal(t, "none", twg.StreamSettings.Security)
	assert.Nil(t, twg.StreamSettings.RealitySettings)
}

func TestGraphMultiChainSinglePortCustomPortAndUnusedNode(t *testing.T) {
	entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "2001:db8::10")
	exitA := makeUniversalNode(t, 2, "exit-a", "198.51.100.10", "")
	unused := makeUniversalNode(t, 3, "unused", "203.0.113.99", "")

	u1, u2, u3 := genUUID(t), genUUID(t), genUUID(t)

	// Chains 1, 2 (0 active users!), and 3 all share EntryPort: 0 on entry.
	// Chain 4 uses custom EntryPort: 4443 on entry.
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, exitA, unused},
		Chains: []topology.ChainConfig{
			{
				ID:         3,
				Name:       "c3-secondary",
				EntryPort:  0,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}, {HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)}},
			},
			{
				ID:         1,
				Name:       "c1-primary",
				EntryPort:  0,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			},
			{
				ID:            2,
				Name:          "c2-empty-secondary",
				EntryPort:     0,
				EgressMode:    topology.ChainModeGateway,
				GatewayID:     1,
				GatewayConfig: makeGatewaySpec("203.0.113.50"),
				Enabled:       true,
				Hops:          []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			},
			{
				ID:         4,
				Name:       "c4-custom-port",
				EntryPort:  4443,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 3, ClientUUID: u2, Status: topology.UserStatusActive},
			{XrayEmail: "carol", ChainID: 4, ClientUUID: u3, Status: topology.UserStatusActive},
		},
	}

	cfg, err := BuildNodeConfig(state, "entry")
	require.NoError(t, err)
	inbs := inboundMap(cfg)
	assert.Contains(t, inbs, "client")
	assert.NotContains(t, inbs, "client-v4")
	assert.NotContains(t, inbs, "client-v6")
	assert.Equal(t, 443, inbs["client"].Port)
	assert.Equal(t, "::", inbs["client"].Listen)
	assert.Nil(t, inbs["client"].StreamSettings.Sockopt)
	assert.Contains(t, inbs, "client-p4443")
	assert.NotContains(t, inbs, "client-p4443-v4")
	assert.NotContains(t, inbs, "client-p4443-v6")
	assert.Equal(t, 4443, inbs["client-p4443"].Port)
	assert.Equal(t, "::", inbs["client-p4443"].Listen)
	assert.Nil(t, inbs["client-p4443"].StreamSettings.Sockopt)

	// Verify routing rules:
	// 0..3: base rules
	// 4: client User:["bob#c3"] -> hop-c3-h1 (chain 2 has 0 users so NO empty User:[] rule!)
	// 5: client -> egress-c1 (primary fallback, no User filter)
	// 6: client-p4443 -> egress-c4
	// 7: catch-all tcp,udp -> block
	require.Len(t, cfg.Routing.Rules, 8)
	for _, r := range cfg.Routing.Rules {
		if r.User != nil {
			assert.NotEmpty(t, r.User, "must never emit empty User slice in routing rule")
		}
	}
	assert.Equal(t, []string{"client"}, cfg.Routing.Rules[4].InboundTag)
	assert.Equal(t, []string{"bob#c3"}, cfg.Routing.Rules[4].User)
	assert.Equal(t, "hop-c3-h1", cfg.Routing.Rules[4].OutboundTag)
	assert.Equal(t, []string{"client"}, cfg.Routing.Rules[5].InboundTag)
	assert.Empty(t, cfg.Routing.Rules[5].User)
	assert.Equal(t, "egress-c1", cfg.Routing.Rules[5].OutboundTag)
	assert.Equal(t, []string{"client-p4443"}, cfg.Routing.Rules[6].InboundTag)
	assert.Equal(t, "egress-c4", cfg.Routing.Rules[6].OutboundTag)

	// Routing signature sensitivity: adding user on c1 does NOT change sig; adding user on c2/c3 DOES.
	sig1 := topology.ComputeNodeChainRoutingSig(state, "entry")
	assert.NotEmpty(t, sig1)
	stateExtraC1 := state
	stateExtraC1.Bindings = append(append([]topology.SubscriptionBinding(nil), state.Bindings...), topology.SubscriptionBinding{
		XrayEmail: "dave", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive,
	})
	assert.Equal(t, sig1, topology.ComputeNodeChainRoutingSig(stateExtraC1, "entry"))

	stateAddC2 := state
	stateAddC2.Bindings = append(append([]topology.SubscriptionBinding(nil), state.Bindings...), topology.SubscriptionBinding{
		XrayEmail: "dave", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive,
	})
	assert.NotEqual(t, sig1, topology.ComputeNodeChainRoutingSig(stateAddC2, "entry"))

	// Unused node emits minimal fail-closed config and empty BuildInboundUsers.
	unusedCfg, err := BuildNodeConfig(state, "unused")
	require.NoError(t, err)
	require.Len(t, unusedCfg.Inbounds, 1)
	assert.Equal(t, "api", unusedCfg.Inbounds[0].Tag)
	require.Len(t, unusedCfg.Outbounds, 1)
	assert.Equal(t, "block", outboundJSONMap(t, unusedCfg)["block"]["tag"])
	require.Len(t, unusedCfg.Routing.Rules, 5) // 4 base + catch-all block
	assert.Equal(t, "block", unusedCfg.Routing.Rules[4].OutboundTag)
	unusedIU, err := BuildInboundUsers(state, "unused")
	require.NoError(t, err)
	assert.Empty(t, unusedIU)
}

func TestGraphFailClosedValidationErrors(t *testing.T) {
	baseState := func() topology.ClusterState {
		n1 := makeUniversalNode(t, 1, "n1", "192.0.2.1", "2001:db8::1")
		n2 := makeUniversalNode(t, 2, "n2", "198.51.100.2", "2001:db8::2")
		return topology.ClusterState{
			Nodes: []topology.NodeConfig{n1, n2},
			Chains: []topology.ChainConfig{
				{
					ID:         1,
					Name:       "c1",
					EgressMode: topology.ChainModeDirect,
					Enabled:    true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					},
				},
			},
		}
	}

	t.Run("missing hop node", func(t *testing.T) {
		s := baseState()
		s.Chains[0].Hops[1].NodeID = 999
		_, err := BuildNodeConfig(s, "n1")
		require.Error(t, err)
	})

	t.Run("disabled hop node", func(t *testing.T) {
		s := baseState()
		s.Nodes[1].Enabled = false
		_, err := BuildNodeConfig(s, "n1")
		require.Error(t, err)
	})

	t.Run("invalid WGIP", func(t *testing.T) {
		s := baseState()
		s.Nodes[1].WGIP = "203.0.113.5"
		_, err := BuildNodeConfig(s, "n1")
		require.Error(t, err)
	})

	t.Run("duplicate node_id in chain", func(t *testing.T) {
		s := baseState()
		s.Chains[0].Hops[1].NodeID = 1
		_, err := BuildNodeConfig(s, "n1")
		require.Error(t, err)
	})

	t.Run("zero or over MaxChainHops rejected, 5 and 16 hops accepted", func(t *testing.T) {
		s0 := baseState()
		s0.Chains[0].Hops = nil
		_, err := BuildNodeConfig(s0, "n1")
		require.Error(t, err)

		buildNHops := func(n int) topology.ClusterState {
			s := baseState()
			s.Nodes = make([]topology.NodeConfig, 0, n)
			s.Chains[0].Hops = make([]topology.ChainHopConfig, 0, n)
			for i := 1; i <= n; i++ {
				ip := fmt.Sprintf("203.0.113.%d", i)
				name := fmt.Sprintf("n%02d", i)
				s.Nodes = append(s.Nodes, makeUniversalNode(t, int64(i), name, ip, ""))
				hop := topology.ChainHopConfig{HopOrder: i - 1, Kind: topology.ChainHopKindNode, NodeID: int64(i)}
				if i > 1 {
					hop.TransitFamily = topology.TransitFamilyIPv4
					hop.TransitUUID = genUUID(t)
				}
				s.Chains[0].Hops = append(s.Chains[0].Hops, hop)
			}
			return s
		}

		s5 := buildNHops(5)
		_, err = BuildNodeConfig(s5, "n01")
		require.NoError(t, err)

		s16 := buildNHops(topology.MaxChainHops)
		_, err = BuildNodeConfig(s16, "n01")
		require.NoError(t, err)

		s17 := buildNHops(topology.MaxChainHops + 1)
		_, err = BuildNodeConfig(s17, "n01")
		require.Error(t, err)
	})

	t.Run("invalid transit_family", func(t *testing.T) {
		s := baseState()
		s.Chains[0].Hops[1].TransitFamily = "quic"
		_, err := BuildNodeConfig(s, "n1")
		require.Error(t, err)
	})

	t.Run("missing address for transit_family", func(t *testing.T) {
		s4 := baseState()
		s4.Nodes[1].PublicIPv4 = ""
		_, err := BuildNodeConfig(s4, "n1")
		require.Error(t, err)

		s6 := baseState()
		s6.Nodes[1].PublicIPv6 = ""
		s6.Chains[0].Hops[1].TransitFamily = topology.TransitFamilyIPv6
		_, err = BuildNodeConfig(s6, "n1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "n2")

		s6Sender := baseState()
		s6Sender.Nodes[0].PublicIPv6 = ""
		s6Sender.Chains[0].Hops[1].TransitFamily = topology.TransitFamilyIPv6
		_, err = BuildNodeConfig(s6Sender, "n1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "n1")
		assert.Contains(t, err.Error(), "public_ipv6")

		swg := baseState()
		swg.Chains[0].Hops[1].TransitFamily = topology.TransitFamilyWG0
		_, err = BuildNodeConfig(swg, "n1")
		require.Error(t, err)
	})

	t.Run("gateway without valid GatewayConfig", func(t *testing.T) {
		sEmpty := baseState()
		sEmpty.Chains[0].EgressMode = topology.ChainModeGateway
		_, err := BuildNodeConfig(sEmpty, "n2")
		require.Error(t, err)

		sBad := baseState()
		sBad.Chains[0].EgressMode = topology.ChainModeGateway
		sBad.Chains[0].GatewayConfig = makeGatewaySpec("127.0.0.1")
		_, err = BuildNodeConfig(sBad, "n2")
		require.Error(t, err)
	})

	t.Run("duplicate ClientUUID on same node and port rejected, across different ports allowed", func(t *testing.T) {
		sharedUUID := genUUID(t)
		sDup := baseState()
		sDup.Chains = append(sDup.Chains, topology.ChainConfig{
			ID:         2,
			Name:       "c2",
			EntryPort:  0,
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
		})
		sDup.Bindings = []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: sharedUUID, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: sharedUUID, Status: topology.UserStatusActive},
		}
		_, err := BuildNodeConfig(sDup, "n1")
		require.Error(t, err)
		_, err = BuildInboundUsers(sDup, "n1")
		require.Error(t, err)

		// Different entry ports allow the same ClientUUID.
		sDup.Chains[1].EntryPort = 4443
		_, err = BuildNodeConfig(sDup, "n1")
		require.NoError(t, err)
	})

	t.Run("port collisions rejected", func(t *testing.T) {
		for _, badPort := range []int{topology.DefaultAPIPort, topology.DefaultTransitPort, 9443} {
			s := baseState()
			s.Chains = append(s.Chains, topology.ChainConfig{
				ID: 2, Name: "c2", EntryPort: badPort, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			})
			_, err := BuildNodeConfig(s, "n1")
			require.Errorf(t, err, "expected port collision error for entry_port=%d", badPort)
		}
	})
}

func TestBuildSubscriptionEndpointsFromChains(t *testing.T) {
	n1 := makeUniversalNode(t, 1, "entry-dual", "192.0.2.10", "2001:db8::10")
	n1.ExitSNIMux = true
	n2 := makeUniversalNode(t, 2, "entry-pubv6", "198.51.100.20", "2001:db8::20")
	n2.PublishIPv6 = true
	n3 := makeUniversalNode(t, 3, "entry-v6only", "", "2001:db8::30")
	n4 := makeUniversalNode(t, 4, "entry-domain", "203.0.113.40", "2001:db8::40")
	n4.PublicDomain = "edge.example.com"
	n5Disabled := makeUniversalNode(t, 5, "exit-disabled", "203.0.113.50", "")
	n5Disabled.Enabled = false

	u1, u2, u3, u4 := genUUID(t), genUUID(t), genUUID(t), genUUID(t)

	chains := []topology.ChainConfig{
		{ID: 1, Name: "c1-no-pubv6", Label: "Chain One", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		{ID: 2, Name: "c2-pubv6", Label: "", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}}},
		{ID: 3, Name: "c3-v6only", Label: "V6 Only", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 3}}},
		{ID: 4, Name: "c4-domain", Label: "Domain", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 4}}},
		{ID: 5, Name: "c5-blackhole", Label: "BH", EntryPort: 0, EgressMode: topology.ChainModeBlackhole, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		{ID: 6, Name: "c6-dead-hop", Label: "Dead", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}, {HopOrder: 1, NodeID: 5, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)}}},
	}

	bindings := []topology.SubscriptionBinding{
		{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 3, ClientUUID: u3, Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 4, ClientUUID: u4, Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 5, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 6, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusDisabled},
	}

	eps := topology.BuildSubscriptionEndpointsFromChains([]topology.NodeConfig{n1, n2, n3, n4, n5Disabled}, chains, bindings, topology.SubscriptionOptions{})
	// Expect:
	// - Chain 1 (publish_ipv6=false on dual-stack): IPv4 only, Port 443 (even with ExitSNIMux=true)
	// - Chain 2 (publish_ipv6=true on dual-stack): IPv4 ("c2-pubv6") + IPv6 ("c2-pubv6 (IPv6)"), Port 4443
	// - Chain 3 (IPv6-only, publish_ipv6=false): IPv6 only, Port 443
	// - Chain 4 (PublicDomain): 1 domain endpoint
	require.Len(t, eps, 5)

	assert.Equal(t, "Chain One", eps[0].Label)
	assert.Equal(t, "192.0.2.10", eps[0].Host)
	assert.Equal(t, 443, eps[0].Port)
	assert.Equal(t, u1, eps[0].ClientUUID)
	assert.Equal(t, int64(1), eps[0].ChainID)
	assert.Equal(t, "Chain One", eps[0].ChainLabel)

	assert.Equal(t, "c2-pubv6", eps[1].Label)
	assert.Equal(t, "198.51.100.20", eps[1].Host)
	assert.Equal(t, 4443, eps[1].Port)
	assert.Equal(t, u2, eps[1].ClientUUID)

	assert.Equal(t, "c2-pubv6 (IPv6)", eps[2].Label)
	assert.Equal(t, "2001:db8::20", eps[2].Host)
	assert.Equal(t, 4443, eps[2].Port)
	assert.Equal(t, u2, eps[2].ClientUUID)

	assert.Equal(t, "V6 Only", eps[3].Label)
	assert.Equal(t, "2001:db8::30", eps[3].Host)
	assert.Equal(t, "ipv6", eps[3].Family)
	assert.Equal(t, u3, eps[3].ClientUUID)

	assert.Equal(t, "Domain", eps[4].Label)
	assert.Equal(t, "edge.example.com", eps[4].Host)
	assert.Equal(t, u4, eps[4].ClientUUID)

	// Sanity-check no unmapped ::ffff CIDR leaked into graph routing.
	cfg, err := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{n1}, Chains: chains[:1], Bindings: bindings[:1]}, "entry-dual")
	require.NoError(t, err)
	for _, cidr := range cfg.Routing.Rules[2].IP {
		pfx, perr := netip.ParsePrefix(cidr)
		require.NoError(t, perr)
		assert.False(t, pfx.Addr().Is4In6() && pfx.Bits() > 32)
		assert.NotContains(t, cidr, "::ffff:0:0/")
	}
}

func TestGraphDisabledStagingNodeAndWG0OnlyDownstreamHop(t *testing.T) {
	entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
	entry.WGIP = "10.250.0.1"

	// Enabled wg0-only downstream hop: NO public IPv4/IPv6, only WGIP.
	wgOnlyExit := topology.NodeConfig{
		ID:          2,
		Name:        "wg-exit",
		WGIP:        "10.250.0.2",
		TransitPort: 8444,
		Enabled:     true,
	}

	// Disabled staging node without public IPs (and unused) must NOT break healthy cluster nodes.
	disabledStaging := topology.NodeConfig{
		ID:      3,
		Name:    "staging-disabled",
		Enabled: false,
	}

	// Enabled unused node without public IPs (and valid WGIP) also succeeds with minimal fail-closed config.
	unusedWG := topology.NodeConfig{
		ID:      4,
		Name:    "unused-wg",
		WGIP:    "10.250.0.4",
		Enabled: true,
	}

	clientUUID := genUUID(t)
	transitUUID := genUUID(t)
	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{entry, wgOnlyExit, disabledStaging, unusedWG},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "wg0-chain",
				Label:      "WG Chain",
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: transitUUID},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: clientUUID, Status: topology.UserStatusActive},
		},
	}

	// Entry node and wg0-only exit node compile cleanly despite disabledStaging and no public IPs on wg-exit.
	entryCfg, err := BuildNodeConfig(state, "entry")
	require.NoError(t, err)
	assert.Contains(t, inboundMap(entryCfg), "client-v4")
	assert.Contains(t, outboundJSONMap(t, entryCfg), "hop-c1-h1")

	exitCfg, err := BuildNodeConfig(state, "wg-exit")
	require.NoError(t, err)
	exitInbs := inboundMap(exitCfg)
	assert.Contains(t, exitInbs, "transit-wg")
	assert.NotContains(t, exitInbs, "transit-v4")
	assert.NotContains(t, exitInbs, "transit-v6")
	assert.Equal(t, "10.250.0.2", exitInbs["transit-wg"].Listen)
	assert.Equal(t, "none", exitInbs["transit-wg"].StreamSettings.Security)

	iuEntry, err := BuildInboundUsers(state, "entry")
	require.NoError(t, err)
	require.Len(t, iuEntry, 1)
	assert.Equal(t, "client-v4", iuEntry[0].Tag)
	assert.Equal(t, "alice#c1", iuEntry[0].Users[0].Email)

	iuExit, err := BuildInboundUsers(state, "wg-exit")
	require.NoError(t, err)
	assert.Empty(t, iuExit)

	eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
	require.Len(t, eps, 1)
	assert.Equal(t, "192.0.2.10", eps[0].Host)
	assert.Equal(t, clientUUID, eps[0].ClientUUID)

	// Entry hop (hop_order == 0) WITHOUT public IPv4/IPv6 MUST still fail closed!
	badEntryState := state
	badEntryState.Chains = []topology.ChainConfig{
		{
			ID:         2,
			Name:       "no-public-entry",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}},
		},
	}
	_, err = BuildNodeConfig(badEntryState, "wg-exit")
	require.Error(t, err)
	assert.Empty(t, topology.BuildSubscriptionEndpointsFromChains(badEntryState.Nodes, badEntryState.Chains, []topology.SubscriptionBinding{
		{XrayEmail: "alice", ChainID: 2, ClientUUID: clientUUID, Status: topology.UserStatusActive},
	}, topology.SubscriptionOptions{}))
}

func TestGraphRejectsReservedBindingEmailPrefixes(t *testing.T) {
	entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
	chains := []topology.ChainConfig{
		{
			ID:         1,
			Name:       "c1",
			EgressMode: topology.ChainModeDirect,
			Enabled:    true,
			Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
		},
	}

	for _, reservedEmail := range []string{
		"egress-0",
		"EGRESS-1",
		"transit-c1-h1",
		"TRANSIT-c2-h3",
		"chain-1-hop-1",
		"CHAIN-9-HOP-2",
	} {
		state := topology.ClusterState{
			Nodes:  []topology.NodeConfig{entry},
			Chains: chains,
			Bindings: []topology.SubscriptionBinding{
				{
					XrayEmail:  reservedEmail,
					ChainID:    1,
					ClientUUID: genUUID(t),
					Status:     topology.UserStatusActive,
				},
			},
		}

		_, err := BuildNodeConfig(state, "entry")
		require.Error(t, err, "BuildNodeConfig should reject reserved email %q", reservedEmail)
		assert.Contains(t, err.Error(), "reserved prefix")

		_, err = BuildInboundUsers(state, "entry")
		require.Error(t, err, "BuildInboundUsers should reject reserved email %q", reservedEmail)
		assert.Contains(t, err.Error(), "reserved prefix")
	}
}

func TestZeroChainUniversalNodes(t *testing.T) {
	t.Run("universal nodes at 0 chains match 1 disabled chain", func(t *testing.T) {
		nDual := makeUniversalNode(t, 1, "node-dual", "192.0.2.10", "2001:db8::10")
		nWGOnly := topology.NodeConfig{
			ID:          2,
			Name:        "node-wg0",
			WGIP:        "10.250.0.2",
			TransitPort: 8444,
			Enabled:     true,
		}
		nStagingWG := topology.NodeConfig{
			ID:      3,
			Name:    "node-staging-wg",
			WGIP:    "10.250.0.3",
			Enabled: true,
		}
		nDisabledBad := topology.NodeConfig{
			ID:      4,
			Name:    "node-disabled",
			WGIP:    "203.0.113.99", // invalid WGIP ignored when disabled
			Enabled: false,
		}

		zeroState := topology.ClusterState{
			Nodes: []topology.NodeConfig{nDual, nWGOnly, nStagingWG, nDisabledBad},
		}
		disabledChainState := topology.ClusterState{
			Nodes: []topology.NodeConfig{nDual, nWGOnly, nStagingWG, nDisabledBad},
			Chains: []topology.ChainConfig{
				{
					ID:         1,
					Name:       "disabled-chain",
					EgressMode: topology.ChainModeDirect,
					Enabled:    false,
					Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
				},
			},
		}

		for _, nodeName := range []string{"node-dual", "node-wg0", "node-staging-wg", "node-disabled"} {
			raw0, hash0, err := GenerateNodeConfig(zeroState, nodeName)
			require.NoError(t, err, "0-chain GenerateNodeConfig(%s)", nodeName)
			raw1, hash1, err := GenerateNodeConfig(disabledChainState, nodeName)
			require.NoError(t, err, "1-disabled-chain GenerateNodeConfig(%s)", nodeName)
			assert.Equal(t, hash1, hash0, "0-chain hash must match 1-disabled-chain hash for %s", nodeName)
			assert.Equal(t, string(raw1), string(raw0), "0-chain config JSON must match 1-disabled-chain for %s", nodeName)

			iu, err := BuildInboundUsers(zeroState, nodeName)
			require.NoError(t, err, "0-chain BuildInboundUsers(%s)", nodeName)
			assert.Empty(t, iu)
		}
	})

	t.Run("invalid node WGIP or transport fails closed at 0 chains", func(t *testing.T) {
		badWG := topology.NodeConfig{
			ID:      1,
			Name:    "bad-wg",
			WGIP:    "203.0.113.5",
			Enabled: true,
		}
		_, err := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{badWG}}, "bad-wg")
		require.Error(t, err)
		_, err = BuildInboundUsers(topology.ClusterState{Nodes: []topology.NodeConfig{badWG}}, "bad-wg")
		require.Error(t, err)
	})
}

func makeGatewaySpec(addr string) *upstream.NormalizedConfig {
	return &upstream.NormalizedConfig{
		Version:  1,
		Protocol: upstream.ProtocolSOCKS,
		Host:     addr,
		Port:     1080,
		SOCKS:    &upstream.SOCKSSpec{},
	}
}

func outboundDialerProxy(t *testing.T, outMap map[string]any) string {
	t.Helper()
	ss, ok := outMap["streamSettings"].(map[string]any)
	if !ok {
		return ""
	}
	so, ok := ss["sockopt"].(map[string]any)
	if !ok {
		return ""
	}
	dp, _ := so["dialerProxy"].(string)
	return dp
}

func TestTopologicalNodeOrderWithGatewayHops(t *testing.T) {
	nA := topology.NodeConfig{ID: 1, Name: "node-a", Enabled: true}
	nB := topology.NodeConfig{ID: 2, Name: "node-b", Enabled: true}
	nC := topology.NodeConfig{ID: 3, Name: "node-c", Enabled: true}

	t.Run("node A -> gw1 -> node B", func(t *testing.T) {
		chains := []topology.ChainConfig{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		}}
		ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{nA, nB}, chains)
		require.Len(t, ordered, 2)
		assert.Equal(t, []string{"node-b", "node-a"}, []string{ordered[0].Name, ordered[1].Name})
	})

	t.Run("node A -> gw1 -> gw2 -> node B -> node C", func(t *testing.T) {
		chains := []topology.ChainConfig{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 11},
				{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 4, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		}}
		ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{nA, nB, nC}, chains)
		require.Len(t, ordered, 3)
		assert.Equal(t, []string{"node-c", "node-b", "node-a"}, []string{ordered[0].Name, ordered[1].Name, ordered[2].Name})
	})

	t.Run("node A -> node B -> gw1 -> node C", func(t *testing.T) {
		chains := []topology.ChainConfig{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		}}
		ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{nA, nB, nC}, chains)
		require.Len(t, ordered, 3)
		assert.Equal(t, []string{"node-c", "node-b", "node-a"}, []string{ordered[0].Name, ordered[1].Name, ordered[2].Name})
	})

	t.Run("node A -> gw1 -> gw2 only", func(t *testing.T) {
		chains := []topology.ChainConfig{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 11},
			},
		}}
		ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{nB, nA}, chains)
		require.Len(t, ordered, 2)
		assert.Equal(t, []string{"node-a", "node-b"}, []string{ordered[0].Name, ordered[1].Name})
	})

	t.Run("missing node hop does not falsely link across missing node", func(t *testing.T) {
		chains := []topology.ChainConfig{{
			ID: 1, Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 999, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		}}
		// Without an edge node-b -> node-a, ties break by Name ASC ("node-a" before "node-b").
		ordered := topology.TopologicalNodeOrder([]topology.NodeConfig{nB, nA}, chains)
		require.Len(t, ordered, 2)
		assert.Equal(t, []string{"node-a", "node-b"}, []string{ordered[0].Name, ordered[1].Name})
	})
}

func TestPolymorphicGatewayChainCompilation(t *testing.T) {
	nA := makeUniversalNode(t, 1, "node-a", "192.0.2.1", "2001:db8::1")
	nB := makeUniversalNode(t, 2, "node-b", "198.51.100.2", "2001:db8::2")
	nC := makeUniversalNode(t, 3, "node-c", "203.0.113.3", "2001:db8::3")
	nB.WGIP = "10.250.0.2"
	nC.WGIP = "10.250.0.3"

	gw1 := makeGatewaySpec("203.0.113.51")
	gw2 := makeGatewaySpec("203.0.113.52")
	gw3 := makeGatewaySpec("203.0.113.53")
	clientUUID := genUUID(t)

	t.Run("Node A -> Gw1 -> Node B (Direct)", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-gw-b", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitFamily: topology.TransitFamilyAuto, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			}},
			Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice", ChainID: 1, ClientUUID: clientUUID, Status: topology.UserStatusActive}},
		}

		cfgA, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		require.NoError(t, topology.ValidateDialerProxyGraph(cfgA.Outbounds))
		outsA := outboundJSONMap(t, cfgA)
		assert.Contains(t, outsA, "gw-c1-h1")
		assert.Empty(t, outboundDialerProxy(t, outsA["gw-c1-h1"]))
		assert.Contains(t, outsA, "hop-c1-h2")
		assert.Equal(t, "gw-c1-h1", outboundDialerProxy(t, outsA["hop-c1-h2"]))
		assert.NotContains(t, outsA, "egress-c1")
		require.Len(t, cfgA.Routing.Rules, 5)
		assert.Equal(t, "hop-c1-h2", cfgA.Routing.Rules[3].OutboundTag)

		cfgB, err := BuildNodeConfig(state, "node-b")
		require.NoError(t, err)
		require.NoError(t, topology.ValidateDialerProxyGraph(cfgB.Outbounds))
		outsB := outboundJSONMap(t, cfgB)
		assert.NotContains(t, outsB, "gw-c1-h1")
		assert.Contains(t, outsB, "egress-c1")
		assert.Equal(t, "freedom", outsB["egress-c1"]["protocol"])
		assert.Equal(t, map[string]any{}, outsB["egress-c1"]["settings"])
		assert.Equal(t, "UseIP", requireMap(t, requireMap(t, outsB["egress-c1"]["streamSettings"])["sockopt"])["domainStrategy"])
		assert.Equal(t, []string{"transit-c1-h2"}, cfgB.Routing.Rules[4].User)
		assert.Equal(t, "egress-c1", cfgB.Routing.Rules[4].OutboundTag)
	})

	t.Run("Node A -> Gw1 -> Gw2 (Direct) omits freedom egress", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-gw1-gw2", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 11, GatewayConfig: gw2},
				},
			}},
		}
		cfgA, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		outsA := outboundJSONMap(t, cfgA)
		assert.Contains(t, outsA, "gw-c1-h1")
		assert.Empty(t, outboundDialerProxy(t, outsA["gw-c1-h1"]))
		assert.Contains(t, outsA, "gw-c1-h2")
		assert.Equal(t, "gw-c1-h1", outboundDialerProxy(t, outsA["gw-c1-h2"]))
		assert.NotContains(t, outsA, "egress-c1")
		require.Len(t, cfgA.Routing.Rules, 5)
		assert.Equal(t, "gw-c1-h2", cfgA.Routing.Rules[3].OutboundTag)
	})

	t.Run("Node A -> Gw1 -> Gw2 (Gateway egress Gw3)", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-gw1-gw2-egress", EgressMode: topology.ChainModeGateway, GatewayID: 12, GatewayConfig: gw3, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 11, GatewayConfig: gw2},
				},
			}},
		}
		cfgA, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		outsA := outboundJSONMap(t, cfgA)
		assert.Empty(t, outboundDialerProxy(t, outsA["gw-c1-h1"]))
		assert.Equal(t, "gw-c1-h1", outboundDialerProxy(t, outsA["gw-c1-h2"]))
		assert.Equal(t, "gw-c1-h2", outboundDialerProxy(t, outsA["egress-c1"]))
		require.Len(t, cfgA.Routing.Rules, 5)
		assert.Equal(t, "egress-c1", cfgA.Routing.Rules[3].OutboundTag)
	})

	t.Run("Node A -> Gw1 -> Gw2 -> Node B (IPv6 transit)", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-gw1-gw2-b6", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 11, GatewayConfig: gw2},
					{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: genUUID(t)},
				},
			}},
		}
		cfgA, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		outsA := outboundJSONMap(t, cfgA)
		assert.Empty(t, outboundDialerProxy(t, outsA["gw-c1-h1"]))
		assert.Equal(t, "gw-c1-h1", outboundDialerProxy(t, outsA["gw-c1-h2"]))
		assert.Equal(t, "gw-c1-h2", outboundDialerProxy(t, outsA["hop-c1-h3"]))
		vnext := requireSlice(t, requireMap(t, outsA["hop-c1-h3"]["settings"])["vnext"])
		assert.Equal(t, "2001:db8::2", requireMap(t, vnext[0])["address"])
		require.Len(t, cfgA.Routing.Rules, 5)
		assert.Equal(t, "hop-c1-h3", cfgA.Routing.Rules[3].OutboundTag)

		cfgB, err := BuildNodeConfig(state, "node-b")
		require.NoError(t, err)
		assert.Contains(t, inboundMap(cfgB), "transit-v6")
		assert.Equal(t, "egress-c1", cfgB.Routing.Rules[4].OutboundTag)
	})

	t.Run("Node A -> Node B -> Gw1 -> Node C (Direct)", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB, nC},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-b-gw1-c", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			}},
		}
		cfgA, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		outsA := outboundJSONMap(t, cfgA)
		assert.Contains(t, outsA, "hop-c1-h1")
		assert.Empty(t, outboundDialerProxy(t, outsA["hop-c1-h1"]))
		require.Len(t, cfgA.Routing.Rules, 5)
		assert.Equal(t, "hop-c1-h1", cfgA.Routing.Rules[3].OutboundTag)

		cfgB, err := BuildNodeConfig(state, "node-b")
		require.NoError(t, err)
		outsB := outboundJSONMap(t, cfgB)
		assert.Contains(t, outsB, "gw-c1-h2")
		assert.Empty(t, outboundDialerProxy(t, outsB["gw-c1-h2"]))
		assert.Contains(t, outsB, "hop-c1-h3")
		assert.Equal(t, "gw-c1-h2", outboundDialerProxy(t, outsB["hop-c1-h3"]))
		require.Len(t, cfgB.Routing.Rules, 5)
		assert.Equal(t, []string{"transit-c1-h1"}, cfgB.Routing.Rules[3].User)
		assert.Equal(t, "hop-c1-h3", cfgB.Routing.Rules[3].OutboundTag)

		cfgC, err := BuildNodeConfig(state, "node-c")
		require.NoError(t, err)
		assert.Equal(t, "egress-c1", cfgC.Routing.Rules[4].OutboundTag)
	})

	t.Run("Node A -> Node B -> Gw1 -> Gw2 (Direct vs Gateway)", func(t *testing.T) {
		stateDirect := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-b-gw1-gw2", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 3, Kind: topology.ChainHopKindGateway, GatewayID: 11, GatewayConfig: gw2},
				},
			}},
		}
		cfgBDirect, err := BuildNodeConfig(stateDirect, "node-b")
		require.NoError(t, err)
		outsBDirect := outboundJSONMap(t, cfgBDirect)
		assert.NotContains(t, outsBDirect, "egress-c1")
		assert.Equal(t, "gw-c1-h2", outboundDialerProxy(t, outsBDirect["gw-c1-h3"]))
		require.Len(t, cfgBDirect.Routing.Rules, 5)
		assert.Equal(t, "gw-c1-h3", cfgBDirect.Routing.Rules[3].OutboundTag)

		stateGW := stateDirect
		stateGW.Chains[0].EgressMode = topology.ChainModeGateway
		stateGW.Chains[0].GatewayID = 12
		stateGW.Chains[0].GatewayConfig = gw3
		cfgBGW, err := BuildNodeConfig(stateGW, "node-b")
		require.NoError(t, err)
		outsBGW := outboundJSONMap(t, cfgBGW)
		assert.Contains(t, outsBGW, "egress-c1")
		assert.Equal(t, "gw-c1-h3", outboundDialerProxy(t, outsBGW["egress-c1"]))
		require.Len(t, cfgBGW.Routing.Rules, 5)
		assert.Equal(t, "egress-c1", cfgBGW.Routing.Rules[3].OutboundTag)
	})

	t.Run("Node A -> Gw1 -> Node B -> Node C (wg0 allowed after node hop)", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB, nC},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "a-gw1-b-cwg", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyWG0, TransitUUID: genUUID(t)},
				},
			}},
		}
		cfgB, err := BuildNodeConfig(state, "node-b")
		require.NoError(t, err)
		outsB := outboundJSONMap(t, cfgB)
		assert.Contains(t, outsB, "hop-c1-h3")
		assert.Empty(t, outboundDialerProxy(t, outsB["hop-c1-h3"]))
	})

	t.Run("unsorted hops and empty Kind backwards compat determinism", func(t *testing.T) {
		tu := genUUID(t)
		s1 := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "det", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitFamily: topology.TransitFamilyAuto, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu},
				},
			}},
		}
		s2 := topology.ClusterState{
			Nodes: []topology.NodeConfig{nB, nA},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "det", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 2, Kind: "", NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitFamily: "", GatewayConfig: gw1},
					{HopOrder: 0, Kind: "", NodeID: 1},
				},
			}},
		}
		b1, h1, err := GenerateNodeConfig(s1, "node-a")
		require.NoError(t, err)
		b2, h2, err := GenerateNodeConfig(s2, "node-a")
		require.NoError(t, err)
		assert.Equal(t, h1, h2)
		assert.Equal(t, string(b1), string(b2))
	})

	t.Run("blackhole chain with gateways emits nothing", func(t *testing.T) {
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nA, nB},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "bh", EgressMode: topology.ChainModeBlackhole, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: &upstream.NormalizedConfig{Version: 99, Protocol: "invalid"}},
				},
			}},
		}
		cfg, err := BuildNodeConfig(state, "node-a")
		require.NoError(t, err)
		assert.Len(t, cfg.Inbounds, 1)
	})
}

func TestPolymorphicGatewayFailClosedValidation(t *testing.T) {
	nA := makeUniversalNode(t, 1, "node-a", "192.0.2.1", "")
	nB := makeUniversalNode(t, 2, "node-b", "198.51.100.2", "")
	nB.WGIP = "10.250.0.2"
	gw1 := makeGatewaySpec("203.0.113.51")
	gw2 := makeGatewaySpec("203.0.113.52")

	cases := []struct {
		name  string
		chain topology.ChainConfig
	}{
		{
			name: "hop 0 is gateway",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1}},
			},
		},
		{
			name: "hop 0 has GatewayID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1, GatewayID: 10}},
			},
		},
		{
			name: "hop 0 has TransitUUID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1, TransitUUID: genUUID(t)}},
			},
		},
		{
			name: "unknown Kind",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: "proxy", GatewayID: 10, GatewayConfig: gw1},
				},
			},
		},
		{
			name: "gateway hop missing GatewayID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 0, GatewayConfig: gw1},
				},
			},
		},
		{
			name: "gateway hop sets NodeID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, NodeID: 2, GatewayConfig: gw1},
				},
			},
		},
		{
			name: "gateway hop sets TransitUUID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitUUID: genUUID(t), GatewayConfig: gw1},
				},
			},
		},
		{
			name: "gateway hop invalid TransitFamily",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitFamily: topology.TransitFamilyIPv4, GatewayConfig: gw1},
				},
			},
		},
		{
			name: "gateway hop empty GatewayConfig",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				},
			},
		},
		{
			name: "gateway hop forbidden loopback in GatewayConfig",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: makeGatewaySpec("127.0.0.1")},
				},
			},
		},
		{
			name: "node hop sets GatewayConfig",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t), GatewayConfig: gw1},
				},
			},
		},
		{
			name: "node hop TransitFamily auto rejected",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyAuto, TransitUUID: genUUID(t)},
				},
			},
		},
		{
			name: "wg0 transit immediately after gateway rejected",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: genUUID(t)},
				},
			},
		},
		{
			name: "duplicate GatewayID across hops",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw2},
				},
			},
		},
		{
			name: "hop GatewayID duplicates ChainConfig.GatewayID",
			chain: topology.ChainConfig{
				ID: 1, EgressMode: topology.ChainModeGateway, GatewayID: 10, GatewayConfig: gw2, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gw1},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := topology.ClusterState{Nodes: []topology.NodeConfig{nA, nB}, Chains: []topology.ChainConfig{tc.chain}}
			_, err := BuildNodeConfig(state, "node-a")
			require.Error(t, err)
		})
	}
}

func TestPolymorphicGatewayRoutingSigAndSubscriptions(t *testing.T) {
	nA := makeUniversalNode(t, 1, "node-a", "192.0.2.1", "")
	nB := makeUniversalNode(t, 2, "node-b", "198.51.100.2", "")
	nB.WGIP = "10.250.0.2"
	gw1 := makeGatewaySpec("203.0.113.51")
	gw2 := makeGatewaySpec("203.0.113.52")
	tu := genUUID(t)
	u1, u2 := genUUID(t), genUUID(t)

	base := topology.ClusterState{
		Nodes: []topology.NodeConfig{nA, nB},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "primary", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}},
			},
			{
				ID: 2, Name: "secondary", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, TransitFamily: topology.TransitFamilyAuto, GatewayConfig: gw1},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive},
		},
	}

	sigFull := topology.ComputeNodeChainRoutingSig(base, "node-a")
	require.NotEmpty(t, sigFull)

	// Adding user to primary chain must NOT change sig.
	extraPrimary := base
	extraPrimary.Bindings = append(append([]topology.SubscriptionBinding(nil), base.Bindings...), topology.SubscriptionBinding{
		XrayEmail: "carol", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive,
	})
	assert.Equal(t, sigFull, topology.ComputeNodeChainRoutingSig(extraPrimary, "node-a"))

	// decryptSecrets=false parity: nil GatewayConfig with same GatewayID > 0 must yield IDENTICAL sig.
	noSecrets := base
	noSecrets.Chains = append([]topology.ChainConfig(nil), base.Chains...)
	noSecrets.Chains[1].Hops = append([]topology.ChainHopConfig(nil), base.Chains[1].Hops...)
	noSecrets.Chains[1].Hops[1].GatewayConfig = nil
	assert.Equal(t, sigFull, topology.ComputeNodeChainRoutingSig(noSecrets, "node-a"))

	// BuildInboundUsers succeeds with GatewayConfig=nil and GatewayID > 0.
	iu, err := BuildInboundUsers(noSecrets, "node-a")
	require.NoError(t, err)
	require.Len(t, iu, 1)
	assert.Len(t, iu[0].Users, 2)

	// Changing GatewayID or adding another gateway hop on secondary chain MUST change sig.
	changedGW := noSecrets
	changedGW.Chains[1].Hops[1].GatewayID = 99
	assert.NotEqual(t, sigFull, topology.ComputeNodeChainRoutingSig(changedGW, "node-a"))

	// When GatewayID == 0 on egress gateway mode, changing GatewayConfig changes sig.
	egressState1 := topology.ClusterState{
		Nodes: []topology.NodeConfig{nA},
		Chains: []topology.ChainConfig{
			{ID: 1, Name: "p", EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			{ID: 2, Name: "s", EgressMode: topology.ChainModeGateway, GatewayID: 0, GatewayConfig: gw1, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
		},
		Bindings: []topology.SubscriptionBinding{{XrayEmail: "bob", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive}},
	}
	egressState2 := egressState1
	egressState2.Chains = append([]topology.ChainConfig(nil), egressState1.Chains...)
	egressState2.Chains[1].GatewayConfig = gw2
	assert.NotEqual(t, topology.ComputeNodeChainRoutingSig(egressState1, "node-a"), topology.ComputeNodeChainRoutingSig(egressState2, "node-a"))

	// Subscriptions: valid polymorphic chain emits entry endpoints; invalid [Gw1, Node B] or [Node A, Gw1, Node B(wg0)] excluded.
	subChains := []topology.ChainConfig{
		noSecrets.Chains[1],
		{
			ID: 3, Name: "bad-hop0-gw", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu},
			},
		},
		{
			ID: 4, Name: "bad-wg0-after-gw", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: tu},
			},
		},
	}
	subBindings := []topology.SubscriptionBinding{
		{XrayEmail: "bob", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive},
		{XrayEmail: "bob", ChainID: 3, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
		{XrayEmail: "bob", ChainID: 4, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
	}
	eps := topology.BuildSubscriptionEndpointsFromChains(base.Nodes, subChains, subBindings, topology.SubscriptionOptions{})
	require.Len(t, eps, 1)
	assert.Equal(t, int64(2), eps[0].ChainID)
	assert.Equal(t, "192.0.2.1", eps[0].Host)
}

func TestDualStackWildcardAndSingleStackListenerSeparation(t *testing.T) {
	u1 := genUUID(t)
	t1 := genUUID(t)
	t2 := genUUID(t)
	t3 := genUUID(t)

	collectClientTagsFromConfig := func(cfg *Config) []string {
		var tags []string
		for _, inb := range cfg.Inbounds {
			if inb.Tag == "client" || strings.HasPrefix(inb.Tag, "client-") {
				tags = append(tags, inb.Tag)
			}
		}
		return tags
	}
	collectTagsFromUsers := func(lists []topology.InboundUserList) []string {
		tags := make([]string, len(lists))
		for i, l := range lists {
			tags[i] = l.Tag
		}
		return tags
	}

	t.Run("dual-stack non-ExitSNIMux emits unified :: wildcard and matches BuildInboundUsers", func(t *testing.T) {
		n := makeUniversalNode(t, 1, "dual-wild", "192.0.2.10", "2001:db8::10")
		n.ExitSNIMux = false
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{n},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "p0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
				{ID: 2, Name: "p4443", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
				{XrayEmail: "alice", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}
		cfg, err := BuildNodeConfig(state, "dual-wild")
		require.NoError(t, err)
		inbs := inboundMap(cfg)
		assert.Equal(t, []string{"client", "client-p4443"}, collectClientTagsFromConfig(cfg))
		assert.Equal(t, "::", inbs["client"].Listen)
		assert.Equal(t, 443, inbs["client"].Port)
		assert.Nil(t, inbs["client"].StreamSettings.Sockopt)
		assert.Equal(t, "::", inbs["client-p4443"].Listen)
		assert.Equal(t, 4443, inbs["client-p4443"].Port)
		assert.Nil(t, inbs["client-p4443"].StreamSettings.Sockopt)
		for _, inb := range cfg.Inbounds {
			assert.NotEqual(t, n.PublicIPv4, inb.Listen, "must never bind public_ipv4 on 1:1 NAT node")
		}

		iu, err := BuildInboundUsers(state, "dual-wild")
		require.NoError(t, err)
		assert.Equal(t, collectClientTagsFromConfig(cfg), collectTagsFromUsers(iu))
	})

	t.Run("dual-stack ExitSNIMux keeps 127.0.0.1 + ::1 on port 0 and unifies custom port", func(t *testing.T) {
		n := makeUniversalNode(t, 1, "dual-mux", "192.0.2.11", "2001:db8::11")
		n.ExitSNIMux = true
		n.DirectPort = 8443
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{n},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "p0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
				{ID: 2, Name: "p4443", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
				{XrayEmail: "alice", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}
		cfg, err := BuildNodeConfig(state, "dual-mux")
		require.NoError(t, err)
		inbs := inboundMap(cfg)
		assert.Equal(t, []string{"client-v4", "client-v6", "client-p4443"}, collectClientTagsFromConfig(cfg))
		assert.Equal(t, "127.0.0.1", inbs["client-v4"].Listen)
		assert.Equal(t, 8443, inbs["client-v4"].Port)
		require.NotNil(t, inbs["client-v4"].StreamSettings.Sockopt)
		assert.False(t, inbs["client-v4"].StreamSettings.Sockopt.V6Only)
		assert.True(t, inbs["client-v4"].StreamSettings.Sockopt.AcceptProxyProtocol)

		assert.Equal(t, "::1", inbs["client-v6"].Listen)
		assert.Equal(t, 8443, inbs["client-v6"].Port)
		require.NotNil(t, inbs["client-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["client-v6"].StreamSettings.Sockopt.V6Only)
		assert.True(t, inbs["client-v6"].StreamSettings.Sockopt.AcceptProxyProtocol)

		assert.Equal(t, "::", inbs["client-p4443"].Listen)
		assert.Equal(t, 4443, inbs["client-p4443"].Port)
		assert.Nil(t, inbs["client-p4443"].StreamSettings.Sockopt)

		iu, err := BuildInboundUsers(state, "dual-mux")
		require.NoError(t, err)
		assert.Equal(t, collectClientTagsFromConfig(cfg), collectTagsFromUsers(iu))
	})

	t.Run("single-stack IPv4-only and IPv6-only preserve *-v4 / *-v6 with V6Only", func(t *testing.T) {
		nV4 := makeUniversalNode(t, 1, "v4-only", "192.0.2.12", "")
		nV6 := makeUniversalNode(t, 2, "v6-only", "", "2001:db8::12")
		nV6Mux := makeUniversalNode(t, 3, "v6-mux", "", "2001:db8::13")
		nV6Mux.ExitSNIMux = true
		nV6Mux.DirectPort = 8443

		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nV4, nV6, nV6Mux},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "c-v4-0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
				{ID: 2, Name: "c-v4-p", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
				{ID: 3, Name: "c-v6-0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}}},
				{ID: 4, Name: "c-v6-p", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}}},
				{ID: 5, Name: "c-v6mux", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 3}}},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
			},
		}

		cfg4, err := BuildNodeConfig(state, "v4-only")
		require.NoError(t, err)
		inbs4 := inboundMap(cfg4)
		assert.Equal(t, []string{"client-v4", "client-p4443-v4"}, collectClientTagsFromConfig(cfg4))
		assert.Equal(t, "0.0.0.0", inbs4["client-v4"].Listen)
		assert.Nil(t, inbs4["client-v4"].StreamSettings.Sockopt)
		assert.Equal(t, "0.0.0.0", inbs4["client-p4443-v4"].Listen)
		iu4, err := BuildInboundUsers(state, "v4-only")
		require.NoError(t, err)
		assert.Equal(t, collectClientTagsFromConfig(cfg4), collectTagsFromUsers(iu4))

		cfg6, err := BuildNodeConfig(state, "v6-only")
		require.NoError(t, err)
		inbs6 := inboundMap(cfg6)
		assert.Equal(t, []string{"client-v6", "client-p4443-v6"}, collectClientTagsFromConfig(cfg6))
		assert.Equal(t, "::", inbs6["client-v6"].Listen)
		require.NotNil(t, inbs6["client-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs6["client-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, "::", inbs6["client-p4443-v6"].Listen)
		require.NotNil(t, inbs6["client-p4443-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs6["client-p4443-v6"].StreamSettings.Sockopt.V6Only)
		iu6, err := BuildInboundUsers(state, "v6-only")
		require.NoError(t, err)
		assert.Equal(t, collectClientTagsFromConfig(cfg6), collectTagsFromUsers(iu6))

		cfg6Mux, err := BuildNodeConfig(state, "v6-mux")
		require.NoError(t, err)
		inbs6Mux := inboundMap(cfg6Mux)
		assert.Equal(t, []string{"client-v6"}, collectClientTagsFromConfig(cfg6Mux))
		assert.Equal(t, "::1", inbs6Mux["client-v6"].Listen)
		require.NotNil(t, inbs6Mux["client-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs6Mux["client-v6"].StreamSettings.Sockopt.V6Only)
		assert.True(t, inbs6Mux["client-v6"].StreamSettings.Sockopt.AcceptProxyProtocol)
		iu6Mux, err := BuildInboundUsers(state, "v6-mux")
		require.NoError(t, err)
		assert.Equal(t, collectClientTagsFromConfig(cfg6Mux), collectTagsFromUsers(iu6Mux))
	})

	t.Run("dual-stack transit emits unified transit on :: without sockopt", func(t *testing.T) {
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.20", "2001:db8::20")
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "2001:db8::21")
		exit.WGIP = "10.250.0.2"

		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "c-v4", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: t1},
					},
				},
				{
					ID: 2, Name: "c-v6", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: t2},
					},
				},
			},
		}

		exitCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		exitInbs := inboundMap(exitCfg)
		assert.Contains(t, exitInbs, "transit")
		assert.NotContains(t, exitInbs, "transit-v4")
		assert.NotContains(t, exitInbs, "transit-v6")
		assert.Equal(t, "::", exitInbs["transit"].Listen)
		assert.Equal(t, 8444, exitInbs["transit"].Port)
		require.NotNil(t, exitInbs["transit"].StreamSettings.Sockopt)
		assert.False(t, exitInbs["transit"].StreamSettings.Sockopt.V6Only)
		assert.False(t, exitInbs["transit"].StreamSettings.Sockopt.AcceptProxyProtocol)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, exitInbs["transit"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, []string{"transit"}, exitCfg.Routing.Rules[4].InboundTag)
		assert.Equal(t, []string{"transit"}, exitCfg.Routing.Rules[5].InboundTag)

		// Adding an IPv4 wg0 edge splits public transit away from wildcard 0.0.0.0/:: so
		// transit-v4 (PublicIPv4), transit-v6 (:: with V6Only), and transit-wg (WGIP) coexist
		// on transit_port without EADDRINUSE.
		state.Chains = append(state.Chains, topology.ChainConfig{
			ID: 3, Name: "c-wg0", EntryPort: 8445, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, NodeID: 1},
				{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: t3},
			},
		})
		exitWGCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		exitWGInbs := inboundMap(exitWGCfg)
		assert.NotContains(t, exitWGInbs, "transit")
		assert.Contains(t, exitWGInbs, "transit-v4")
		assert.Contains(t, exitWGInbs, "transit-v6")
		assert.Contains(t, exitWGInbs, "transit-wg")
		assert.Equal(t, "198.51.100.20", exitWGInbs["transit-v4"].Listen)
		assert.Equal(t, 8444, exitWGInbs["transit-v4"].Port)
		require.NotNil(t, exitWGInbs["transit-v4"].StreamSettings.Sockopt)
		assert.False(t, exitWGInbs["transit-v4"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, exitWGInbs["transit-v4"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, "::", exitWGInbs["transit-v6"].Listen)
		assert.Equal(t, 8444, exitWGInbs["transit-v6"].Port)
		require.NotNil(t, exitWGInbs["transit-v6"].StreamSettings.Sockopt)
		assert.True(t, exitWGInbs["transit-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, exitWGInbs["transit-v6"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, "10.250.0.2", exitWGInbs["transit-wg"].Listen)
		assert.Equal(t, 8444, exitWGInbs["transit-wg"].Port)
		require.NotNil(t, exitWGInbs["transit-wg"].StreamSettings.Sockopt)
		assert.False(t, exitWGInbs["transit-wg"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, exitWGInbs["transit-wg"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, []string{"transit-v4", "transit-v6", "transit-wg"}, exitWGCfg.Routing.Rules[4].InboundTag)
	})
}

func TestTransitListenersPublicAndWG0Coexistence(t *testing.T) {
	buildExitConfig := func(t *testing.T, wgIP string, families ...string) *Config {
		t.Helper()
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "2001:db8::10")
		entry.WGIP = "10.250.0.1"
		if strings.Contains(wgIP, ":") {
			entry.WGIP = "fd00:db8::1"
		}
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "2001:db8::20")
		exit.WGIP = wgIP

		chains := make([]topology.ChainConfig, 0, len(families))
		for i, fam := range families {
			chains = append(chains, topology.ChainConfig{
				ID:         int64(i + 1),
				Name:       fmt.Sprintf("c-%d-%s", i+1, fam),
				EntryPort:  4440 + i,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: fam, TransitUUID: genUUID(t)},
				},
			})
		}

		cfg, err := BuildNodeConfig(topology.ClusterState{Nodes: []topology.NodeConfig{entry, exit}, Chains: chains}, "exit")
		require.NoError(t, err)
		return cfg
	}

	t.Run("ipv4+ipv6 without wg0 preserves unified dual-stack ::", func(t *testing.T) {
		cfg := buildExitConfig(t, "10.250.0.2", topology.TransitFamilyIPv4, topology.TransitFamilyIPv6)
		inbs := inboundMap(cfg)
		assert.Contains(t, inbs, "transit")
		assert.NotContains(t, inbs, "transit-v4")
		assert.NotContains(t, inbs, "transit-v6")
		assert.NotContains(t, inbs, "transit-wg")
		assert.Equal(t, "::", inbs["transit"].Listen)
		require.NotNil(t, inbs["transit"].StreamSettings.Sockopt)
		assert.False(t, inbs["transit"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, inbs["transit"].StreamSettings.Sockopt.TCPKeepAliveInterval)
	})

	t.Run("ipv4+ipv6+wg0 with IPv4 wg_ip binds explicit PublicIPv4, V6Only ::, and WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "10.250.0.2", topology.TransitFamilyIPv4, topology.TransitFamilyIPv6, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.NotContains(t, inbs, "transit")
		assert.Equal(t, "198.51.100.20", inbs["transit-v4"].Listen)
		require.NotNil(t, inbs["transit-v4"].StreamSettings.Sockopt)
		assert.False(t, inbs["transit-v4"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, inbs["transit-v4"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, "::", inbs["transit-v6"].Listen)
		require.NotNil(t, inbs["transit-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, inbs["transit-v6"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, "10.250.0.2", inbs["transit-wg"].Listen)
		require.NotNil(t, inbs["transit-wg"].StreamSettings.Sockopt)
		assert.False(t, inbs["transit-wg"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, inbs["transit-wg"].StreamSettings.Sockopt.TCPKeepAliveInterval)
	})

	t.Run("ipv4+ipv6+wg0 with IPv6 ULA wg_ip binds 0.0.0.0, explicit V6Only PublicIPv6, and V6Only WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "fd00:db8::2", topology.TransitFamilyIPv4, topology.TransitFamilyIPv6, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.NotContains(t, inbs, "transit")
		assert.Equal(t, "0.0.0.0", inbs["transit-v4"].Listen)
		require.NotNil(t, inbs["transit-v4"].StreamSettings.Sockopt)
		assert.False(t, inbs["transit-v4"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, topology.DefaultTransitTCPKeepAliveInterval, inbs["transit-v4"].StreamSettings.Sockopt.TCPKeepAliveInterval)
		assert.Equal(t, "2001:db8::20", inbs["transit-v6"].Listen)
		require.NotNil(t, inbs["transit-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, "fd00:db8::2", inbs["transit-wg"].Listen)
		require.NotNil(t, inbs["transit-wg"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-wg"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, []string{"transit-v4", "transit-v6", "transit-wg"}, cfg.Routing.Rules[4].InboundTag)
	})

	t.Run("ipv4+wg0 with IPv4 wg_ip binds explicit PublicIPv4 and WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "10.250.0.2", topology.TransitFamilyIPv4, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.Equal(t, "198.51.100.20", inbs["transit-v4"].Listen)
		assert.Equal(t, "10.250.0.2", inbs["transit-wg"].Listen)
		assert.NotContains(t, inbs, "transit")
		assert.NotContains(t, inbs, "transit-v6")
	})

	t.Run("ipv4+wg0 with IPv6 wg_ip keeps 0.0.0.0 and V6Only WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "fd00:db8::2", topology.TransitFamilyIPv4, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.Equal(t, "0.0.0.0", inbs["transit-v4"].Listen)
		assert.Equal(t, "fd00:db8::2", inbs["transit-wg"].Listen)
		require.NotNil(t, inbs["transit-wg"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-wg"].StreamSettings.Sockopt.V6Only)
	})

	t.Run("ipv6+wg0 with IPv4 wg_ip keeps V6Only :: and IPv4 WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "10.250.0.2", topology.TransitFamilyIPv6, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.Equal(t, "::", inbs["transit-v6"].Listen)
		require.NotNil(t, inbs["transit-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, "10.250.0.2", inbs["transit-wg"].Listen)
		assert.NotContains(t, inbs, "transit-v4")
	})

	t.Run("ipv6+wg0 with IPv6 wg_ip binds explicit V6Only PublicIPv6 and V6Only WGIP", func(t *testing.T) {
		cfg := buildExitConfig(t, "fd00:db8::2", topology.TransitFamilyIPv6, topology.TransitFamilyWG0)
		inbs := inboundMap(cfg)
		assert.Equal(t, "2001:db8::20", inbs["transit-v6"].Listen)
		require.NotNil(t, inbs["transit-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-v6"].StreamSettings.Sockopt.V6Only)
		assert.Equal(t, "fd00:db8::2", inbs["transit-wg"].Listen)
		require.NotNil(t, inbs["transit-wg"].StreamSettings.Sockopt)
		assert.True(t, inbs["transit-wg"].StreamSettings.Sockopt.V6Only)
		assert.NotContains(t, inbs, "transit-v4")
	})

	t.Run("validateTransitListenersNoCollision rejects colliding socket specs fail-closed", func(t *testing.T) {
		badCases := []struct {
			name  string
			specs []topology.TransitListenerSpec
		}{
			{
				name: "duplicate specific IPv4 (PublicIPv4 == WGIP)",
				specs: []topology.TransitListenerSpec{
					{Tag: "transit-v4", Listen: "10.250.0.2", Port: 8444},
					{Tag: "transit-wg", Listen: "10.250.0.2", Port: 8444, IsWG0: true},
				},
			},
			{
				name: "duplicate specific IPv6 (PublicIPv6 == WGIP)",
				specs: []topology.TransitListenerSpec{
					{Tag: "transit-v6", Listen: "fd00:db8::2", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}},
					{Tag: "transit-wg", Listen: "fd00:db8::2", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}, IsWG0: true},
				},
			},
			{
				name: "dual-stack wildcard :: collides with IPv4 wg_ip",
				specs: []topology.TransitListenerSpec{
					{Tag: "transit", Listen: "::", Port: 8444},
					{Tag: "transit-wg", Listen: "10.250.0.2", Port: 8444, IsWG0: true},
				},
			},
			{
				name: "IPv4 wildcard 0.0.0.0 collides with IPv4 wg_ip",
				specs: []topology.TransitListenerSpec{
					{Tag: "transit-v4", Listen: "0.0.0.0", Port: 8444},
					{Tag: "transit-wg", Listen: "10.250.0.2", Port: 8444, IsWG0: true},
				},
			},
			{
				name: "V6Only wildcard :: collides with IPv6 wg_ip",
				specs: []topology.TransitListenerSpec{
					{Tag: "transit-v6", Listen: "::", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}},
					{Tag: "transit-wg", Listen: "fd00:db8::2", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}, IsWG0: true},
				},
			},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				err := topology.ValidateTransitListenersNoCollision("exit", tc.specs)
				require.Error(t, err)
			})
		}

		// Valid non-colliding combinations pass.
		require.NoError(t, topology.ValidateTransitListenersNoCollision("exit", []topology.TransitListenerSpec{
			{Tag: "transit-v4", Listen: "198.51.100.20", Port: 8444},
			{Tag: "transit-v6", Listen: "::", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}},
			{Tag: "transit-wg", Listen: "10.250.0.2", Port: 8444, IsWG0: true},
		}))
		require.NoError(t, topology.ValidateTransitListenersNoCollision("exit", []topology.TransitListenerSpec{
			{Tag: "transit-v4", Listen: "0.0.0.0", Port: 8444},
			{Tag: "transit-v6", Listen: "2001:db8::20", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}},
			{Tag: "transit-wg", Listen: "fd00:db8::2", Port: 8444, Sockopt: &topology.SockoptSettings{V6Only: true}, IsWG0: true},
		}))
	})
}

func TestMarshalFreedomOutboundSchema(t *testing.T) {
	raw, err := marshalFreedomOutbound("egress-c7")
	require.NoError(t, err)
	assert.JSONEq(t, `{"tag":"egress-c7","protocol":"freedom","settings":{},"streamSettings":{"sockopt":{"domainStrategy":"UseIP"}}}`, string(raw))

	var parsed map[string]any
	require.NoError(t, json.Unmarshal(raw, &parsed))
	settings := requireMap(t, parsed["settings"])
	assert.Empty(t, settings, "freedom settings must be empty object without deprecated domainStrategy")
	ss := requireMap(t, parsed["streamSettings"])
	assert.NotContains(t, ss, "network")
	assert.NotContains(t, ss, "security")
	sockopt := requireMap(t, ss["sockopt"])
	assert.Equal(t, "UseIP", sockopt["domainStrategy"])
	assert.Len(t, sockopt, 1)
}

func TestTransitTransportVisionAndXHTTP(t *testing.T) {
	t.Run("ipv4 vision transit sets tcp+reality+vision flow on target inbound and sender outbound", func(t *testing.T) {
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "")
		exit.TransitTransport = topology.TransitTransportVision

		tUUID := genUUID(t)
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "c-v4-vision", EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tUUID},
					},
				},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}

		// Target node inbound: transit-v4 uses tcp + reality, no xhttpSettings, client flow = xtls-rprx-vision.
		exitCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		exitInbs := inboundMap(exitCfg)
		tv4, ok := exitInbs["transit-v4"]
		require.True(t, ok)
		assert.Equal(t, "tcp", tv4.StreamSettings.Network)
		assert.Equal(t, "reality", tv4.StreamSettings.Security)
		assert.NotNil(t, tv4.StreamSettings.RealitySettings)
		assert.Nil(t, tv4.StreamSettings.XHTTPSettings)
		clients := requireVLESSClients(t, tv4)
		require.Len(t, clients, 1)
		assert.Equal(t, tUUID, clients[0].ID)
		assert.Equal(t, topology.VLESSFlowVision, clients[0].Flow)

		// Sending node outbound: hop-c1-h1 uses tcp + reality, no xhttpSettings, user flow = xtls-rprx-vision.
		entryCfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		hopOut := outboundJSONMap(t, entryCfg)["hop-c1-h1"]
		require.NotNil(t, hopOut)
		ss := requireMap(t, hopOut["streamSettings"])
		assert.Equal(t, "tcp", ss["network"])
		assert.Equal(t, "reality", ss["security"])
		assert.NotContains(t, ss, "xhttpSettings")
		assert.NotNil(t, ss["realitySettings"])
		vnext := requireSlice(t, requireMap(t, hopOut["settings"])["vnext"])
		vnext0 := requireMap(t, vnext[0])
		assert.Equal(t, "198.51.100.20", vnext0["address"])
		user0 := requireMap(t, requireSlice(t, vnext0["users"])[0])
		assert.Equal(t, tUUID, user0["id"])
		assert.Equal(t, "none", user0["encryption"])
		assert.Equal(t, topology.VLESSFlowVision, user0["flow"])
	})

	t.Run("ipv6 vision transit sets tcp+reality+vision flow and preserves V6Only", func(t *testing.T) {
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "2001:db8::10")
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "2001:db8::20")
		exit.TransitTransport = topology.TransitTransportVision

		tUUID := genUUID(t)
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 2, Name: "c-v6-vision", EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: tUUID},
					},
				},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}

		exitCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		tv6, ok := inboundMap(exitCfg)["transit-v6"]
		require.True(t, ok)
		assert.Equal(t, "tcp", tv6.StreamSettings.Network)
		assert.Equal(t, "reality", tv6.StreamSettings.Security)
		assert.Nil(t, tv6.StreamSettings.XHTTPSettings)
		require.NotNil(t, tv6.StreamSettings.Sockopt)
		assert.True(t, tv6.StreamSettings.Sockopt.V6Only)
		clients := requireVLESSClients(t, tv6)
		require.Len(t, clients, 1)
		assert.Equal(t, topology.VLESSFlowVision, clients[0].Flow)

		entryCfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		hopOut := outboundJSONMap(t, entryCfg)["hop-c2-h1"]
		require.NotNil(t, hopOut)
		ss := requireMap(t, hopOut["streamSettings"])
		assert.Equal(t, "tcp", ss["network"])
		assert.Equal(t, "reality", ss["security"])
		assert.NotContains(t, ss, "xhttpSettings")
		vnext0 := requireMap(t, requireSlice(t, requireMap(t, hopOut["settings"])["vnext"])[0])
		assert.Equal(t, "2001:db8::20", vnext0["address"])
		user0 := requireMap(t, requireSlice(t, vnext0["users"])[0])
		assert.Equal(t, topology.VLESSFlowVision, user0["flow"])
	})

	t.Run("dialerProxy with vision transit preserves sockopt.dialerProxy", func(t *testing.T) {
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "")
		exit.TransitTransport = topology.TransitTransportVision

		gwCfg := makeGatewaySpec("203.0.113.50")
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 3, Name: "c-gw-vision", EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
						{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: gwCfg, TransitFamily: topology.TransitFamilyAuto},
						{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					},
				},
			},
		}

		entryCfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		hopOut := outboundJSONMap(t, entryCfg)["hop-c3-h2"]
		require.NotNil(t, hopOut)
		ss := requireMap(t, hopOut["streamSettings"])
		assert.Equal(t, "tcp", ss["network"])
		assert.Equal(t, "reality", ss["security"])
		assert.NotContains(t, ss, "xhttpSettings")
		sockopt := requireMap(t, ss["sockopt"])
		assert.Equal(t, "gw-c3-h1", sockopt["dialerProxy"])
		vnext0 := requireMap(t, requireSlice(t, requireMap(t, hopOut["settings"])["vnext"])[0])
		user0 := requireMap(t, requireSlice(t, vnext0["users"])[0])
		assert.Equal(t, topology.VLESSFlowVision, user0["flow"])
	})

	t.Run("mixed ipv4+ipv6+wg0 on vision node keeps transit-wg strictly xhttp+none+empty flow", func(t *testing.T) {
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "2001:db8::10")
		entry.WGIP = "10.250.0.1"
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "2001:db8::20")
		exit.WGIP = "10.250.0.2"
		exit.TransitTransport = topology.TransitTransportVision

		v4UUID, v6UUID, wgUUID := genUUID(t), genUUID(t), genUUID(t)
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "c-v4", EntryPort: 4441, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: v4UUID},
					},
				},
				{
					ID: 2, Name: "c-v6", EntryPort: 4442, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: v6UUID},
					},
				},
				{
					ID: 3, Name: "c-wg", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: wgUUID},
					},
				},
			},
		}

		exitCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		exitInbs := inboundMap(exitCfg)

		// Public REALITY listeners use tcp + reality + vision flow and only contain public transit UUIDs.
		for _, tag := range []string{"transit-v4", "transit-v6"} {
			inb, ok := exitInbs[tag]
			require.Truef(t, ok, "missing %s", tag)
			assert.Equal(t, "tcp", inb.StreamSettings.Network)
			assert.Equal(t, "reality", inb.StreamSettings.Security)
			assert.Nil(t, inb.StreamSettings.XHTTPSettings)
			clients := requireVLESSClients(t, inb)
			require.Len(t, clients, 2)
			for _, c := range clients {
				assert.Equal(t, topology.VLESSFlowVision, c.Flow)
				assert.NotEqual(t, wgUUID, c.ID, "wg0 UUID must not be placed on public REALITY listener %s", tag)
			}
		}

		// transit-wg MUST remain xhttp + security: "none" + empty flow, containing only wg0 UUID.
		twg, ok := exitInbs["transit-wg"]
		require.True(t, ok)
		assert.Equal(t, "xhttp", twg.StreamSettings.Network)
		assert.Equal(t, "none", twg.StreamSettings.Security)
		assert.NotNil(t, twg.StreamSettings.XHTTPSettings)
		assert.Nil(t, twg.StreamSettings.RealitySettings)
		wgClients := requireVLESSClients(t, twg)
		require.Len(t, wgClients, 1)
		assert.Equal(t, wgUUID, wgClients[0].ID)
		assert.Empty(t, wgClients[0].Flow, "transit-wg client flow MUST be empty because security is none")

		// Sending node: public hops use tcp+vision, wg0 hop remains xhttp+none+no flow.
		entryCfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		outs := outboundJSONMap(t, entryCfg)
		for _, tag := range []string{"hop-c1-h1", "hop-c2-h1"} {
			ss := requireMap(t, outs[tag]["streamSettings"])
			assert.Equal(t, "tcp", ss["network"])
			assert.Equal(t, "reality", ss["security"])
			assert.NotContains(t, ss, "xhttpSettings")
			vnext0 := requireMap(t, requireSlice(t, requireMap(t, outs[tag]["settings"])["vnext"])[0])
			user0 := requireMap(t, requireSlice(t, vnext0["users"])[0])
			assert.Equal(t, topology.VLESSFlowVision, user0["flow"])
		}
		wgOut := outs["hop-c3-h1"]
		wgSS := requireMap(t, wgOut["streamSettings"])
		assert.Equal(t, "xhttp", wgSS["network"])
		assert.Equal(t, "none", wgSS["security"])
		assert.NotNil(t, wgSS["xhttpSettings"])
		wgVnext0 := requireMap(t, requireSlice(t, requireMap(t, wgOut["settings"])["vnext"])[0])
		wgUser0 := requireMap(t, requireSlice(t, wgVnext0["users"])[0])
		assert.NotContains(t, wgUser0, "flow")
	})

	t.Run("asymmetric client_transport vs transit_transport are completely independent", func(t *testing.T) {
		// Entry has ClientTransport=vision, TransitTransport=xhttp.
		// Exit has ClientTransport=xhttp, TransitTransport=vision.
		entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
		entry.ClientTransport = topology.ClientTransportVision
		entry.TransitTransport = topology.TransitTransportXHTTP
		exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "")
		exit.ClientTransport = topology.ClientTransportXHTTP
		exit.TransitTransport = topology.TransitTransportVision

		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{entry, exit},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "c-entry-to-exit", EntryPort: 4441, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					},
				},
				{
					ID: 2, Name: "c-exit-to-entry", EntryPort: 4442, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 2},
						{HopOrder: 1, NodeID: 1, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
					},
				},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
				{XrayEmail: "alice", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}

		entryCfg, err := BuildNodeConfig(state, "entry")
		require.NoError(t, err)
		entryInbs := inboundMap(entryCfg)
		// Entry client inbound follows entry.ClientTransport (vision).
		assert.Equal(t, "tcp", entryInbs["client-p4441-v4"].StreamSettings.Network)
		assert.Equal(t, topology.VLESSFlowVision, requireVLESSClients(t, entryInbs["client-p4441-v4"])[0].Flow)
		// Entry transit inbound follows entry.TransitTransport (xhttp).
		assert.Equal(t, "xhttp", entryInbs["transit-v4"].StreamSettings.Network)
		assert.NotNil(t, entryInbs["transit-v4"].StreamSettings.XHTTPSettings)
		assert.Empty(t, requireVLESSClients(t, entryInbs["transit-v4"])[0].Flow)
		// Entry outbound to exit follows exit.TransitTransport (vision).
		entryOut := outboundJSONMap(t, entryCfg)["hop-c1-h1"]
		assert.Equal(t, "tcp", requireMap(t, entryOut["streamSettings"])["network"])
		assert.Equal(t, topology.VLESSFlowVision, requireMap(t, requireSlice(t, requireMap(t, requireSlice(t, requireMap(t, entryOut["settings"])["vnext"])[0])["users"])[0])["flow"])

		exitCfg, err := BuildNodeConfig(state, "exit")
		require.NoError(t, err)
		exitInbs := inboundMap(exitCfg)
		// Exit client inbound follows exit.ClientTransport (xhttp).
		assert.Equal(t, "xhttp", exitInbs["client-p4442-v4"].StreamSettings.Network)
		assert.Empty(t, requireVLESSClients(t, exitInbs["client-p4442-v4"])[0].Flow)
		// Exit transit inbound follows exit.TransitTransport (vision).
		assert.Equal(t, "tcp", exitInbs["transit-v4"].StreamSettings.Network)
		assert.Equal(t, topology.VLESSFlowVision, requireVLESSClients(t, exitInbs["transit-v4"])[0].Flow)
		// Exit outbound to entry follows entry.TransitTransport (xhttp).
		exitOut := outboundJSONMap(t, exitCfg)["hop-c2-h1"]
		assert.Equal(t, "xhttp", requireMap(t, exitOut["streamSettings"])["network"])
		assert.NotContains(t, requireMap(t, requireSlice(t, requireMap(t, requireSlice(t, requireMap(t, exitOut["settings"])["vnext"])[0])["users"])[0]), "flow")

		// Subscriptions follow ClientTransport only, unaffected by TransitTransport.
		eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
		require.Len(t, eps, 2)
		assert.Equal(t, "tcp", eps[0].Transport)
		assert.Equal(t, topology.VLESSFlowVision, eps[0].Flow)
		assert.Equal(t, topology.ClientTransportXHTTP, eps[1].Transport)
		assert.Empty(t, eps[1].Flow)
	})

	t.Run("invalid transit_transport fails closed everywhere", func(t *testing.T) {
		norm, err := topology.NormalizeTransitTransport("")
		require.NoError(t, err)
		assert.Equal(t, topology.TransitTransportXHTTP, norm)
		norm, err = topology.NormalizeTransitTransport(topology.TransitTransportXHTTP)
		require.NoError(t, err)
		assert.Equal(t, topology.TransitTransportXHTTP, norm)
		norm, err = topology.NormalizeTransitTransport(topology.TransitTransportVision)
		require.NoError(t, err)
		assert.Equal(t, topology.TransitTransportVision, norm)

		for _, bad := range []string{"tcp", "ws", "grpc", "VISION", " xhttp "} {
			_, err := topology.NormalizeTransitTransport(bad)
			require.Errorf(t, err, "NormalizeTransitTransport(%q)", bad)

			entry := makeUniversalNode(t, 1, "entry", "192.0.2.10", "")
			exit := makeUniversalNode(t, 2, "exit", "198.51.100.20", "")
			exit.TransitTransport = bad
			state := topology.ClusterState{
				Nodes: []topology.NodeConfig{entry, exit},
				Chains: []topology.ChainConfig{
					{
						ID: 1, Name: "c-bad", EgressMode: topology.ChainModeDirect, Enabled: true,
						Hops: []topology.ChainHopConfig{
							{HopOrder: 0, NodeID: 1},
							{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
						},
					},
				},
				Bindings: []topology.SubscriptionBinding{
					{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
				},
			}
			_, err = BuildNodeConfig(state, "exit")
			require.Errorf(t, err, "BuildNodeConfig(exit, %q)", bad)
			_, err = BuildNodeConfig(state, "entry")
			require.Errorf(t, err, "BuildNodeConfig(entry, %q)", bad)
			_, err = BuildInboundUsers(state, "entry")
			require.Errorf(t, err, "BuildInboundUsers(entry, %q)", bad)
			eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
			assert.Empty(t, eps, "chain targeting node with invalid transit_transport (%q) must not publish endpoints", bad)
		}
	})
}

func TestSNIMuxEntryPortEquivalenceDeduplicationAndValidation(t *testing.T) {
	t.Run("entry_port 443 on behind_sni_mux node routes via direct_port with acceptProxyProtocol identically to entry_port 0", func(t *testing.T) {
		nDual := makeUniversalNode(t, 1, "mux-dual", "192.0.2.10", "2001:db8::10")
		nDual.ExitSNIMux = true
		nDual.DirectPort = 8443

		u1 := genUUID(t)
		state0 := topology.ClusterState{
			Nodes: []topology.NodeConfig{nDual},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "c-zero", Label: "Mux 0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive}},
		}
		state443 := topology.ClusterState{
			Nodes: []topology.NodeConfig{nDual},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "c-zero", Label: "Mux 0", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive}},
		}

		cfg0, err := BuildNodeConfig(state0, "mux-dual")
		require.NoError(t, err)
		cfg443, err := BuildNodeConfig(state443, "mux-dual")
		require.NoError(t, err)

		raw0, err := json.Marshal(cfg0)
		require.NoError(t, err)
		raw443, err := json.Marshal(cfg443)
		require.NoError(t, err)
		assert.JSONEq(t, string(raw0), string(raw443), "entry_port 0 and 443 on behind_sni_mux node must produce identical Xray config")

		inbs := inboundMap(cfg443)
		assert.NotContains(t, inbs, "client-p443")
		require.Contains(t, inbs, "client-v4")
		require.Contains(t, inbs, "client-v6")
		assert.Equal(t, "127.0.0.1", inbs["client-v4"].Listen)
		assert.Equal(t, 8443, inbs["client-v4"].Port)
		require.NotNil(t, inbs["client-v4"].StreamSettings.Sockopt)
		assert.True(t, inbs["client-v4"].StreamSettings.Sockopt.AcceptProxyProtocol)
		assert.False(t, inbs["client-v4"].StreamSettings.Sockopt.V6Only)

		assert.Equal(t, "::1", inbs["client-v6"].Listen)
		assert.Equal(t, 8443, inbs["client-v6"].Port)
		require.NotNil(t, inbs["client-v6"].StreamSettings.Sockopt)
		assert.True(t, inbs["client-v6"].StreamSettings.Sockopt.AcceptProxyProtocol)
		assert.True(t, inbs["client-v6"].StreamSettings.Sockopt.V6Only)

		iu, err := BuildInboundUsers(state443, "mux-dual")
		require.NoError(t, err)
		require.Len(t, iu, 2)
		assert.Equal(t, "client-v4", iu[0].Tag)
		assert.Equal(t, "client-v6", iu[1].Tag)

		eps := topology.BuildSubscriptionEndpointsFromChains(state443.Nodes, state443.Chains, state443.Bindings, topology.SubscriptionOptions{})
		require.Len(t, eps, 1)
		assert.Equal(t, "192.0.2.10", eps[0].Host)
		assert.Equal(t, 443, eps[0].Port, "subscription must advertise public port 443, never direct_port")
	})

	t.Run("chains with entry_port 0 and 443 on same behind_sni_mux node deduplicate into single listener group with multi-chain routing", func(t *testing.T) {
		nMux := makeUniversalNode(t, 1, "mux-entry", "192.0.2.20", "2001:db8::20")
		nMux.ExitSNIMux = true
		nMux.DirectPort = 8443
		nExit := makeUniversalNode(t, 2, "exit-hop", "198.51.100.20", "")

		u1 := genUUID(t)
		u2 := genUUID(t)
		tu := genUUID(t)
		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{nMux, nExit},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "c-auto", Label: "Auto", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
				{
					ID: 2, Name: "c-443", Label: "Explicit 443", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: 1},
						{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: tu},
					},
				},
				{ID: 3, Name: "c-4443", Label: "Dedicated 4443", EntryPort: 4443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
				{XrayEmail: "bob", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive},
				{XrayEmail: "carol", ChainID: 3, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
			},
		}

		cfg, err := BuildNodeConfig(state, "mux-entry")
		require.NoError(t, err)

		var clientTags []string
		for _, inb := range cfg.Inbounds {
			if strings.HasPrefix(inb.Tag, "client") {
				clientTags = append(clientTags, inb.Tag)
			}
		}
		assert.Equal(t, []string{"client-v4", "client-v6", "client-p4443"}, clientTags)

		inbs := inboundMap(cfg)
		clientsV4 := requireVLESSClients(t, inbs["client-v4"])
		require.Len(t, clientsV4, 2)
		assert.Equal(t, topology.FormatChainUserEmail("alice", 1), clientsV4[0].Email)
		assert.Equal(t, topology.FormatChainUserEmail("bob", 2), clientsV4[1].Email)
		assert.Equal(t, "::", inbs["client-p4443"].Listen)
		assert.Equal(t, 4443, inbs["client-p4443"].Port)
		assert.Nil(t, inbs["client-p4443"].StreamSettings.Sockopt)

		// Secondary chain (entry_port: 443) gets a per-User rule ahead of primary chain (entry_port: 0) on ["client-v4","client-v6"].
		foundSecondaryRule := false
		foundPrimaryRule := false
		for _, r := range cfg.Routing.Rules {
			if len(r.InboundTag) == 2 && r.InboundTag[0] == "client-v4" && r.InboundTag[1] == "client-v6" {
				if len(r.User) == 1 && r.User[0] == topology.FormatChainUserEmail("bob", 2) && r.OutboundTag == "hop-c2-h1" {
					foundSecondaryRule = true
					assert.False(t, foundPrimaryRule, "secondary chain per-user rule must precede primary catch-all rule")
				}
				if len(r.User) == 0 && r.OutboundTag == "egress-c1" {
					foundPrimaryRule = true
				}
			}
		}
		assert.True(t, foundSecondaryRule, "expected per-user routing rule for chain 2 (entry_port 443)")
		assert.True(t, foundPrimaryRule, "expected primary routing rule for chain 1 (entry_port 0)")

		// ComputeNodeChainRoutingSig tracks secondary chain (entry_port 443) grouped with entry_port 0.
		sig := topology.ComputeNodeChainRoutingSig(state, "mux-entry")
		assert.Contains(t, sig, topology.FormatChainUserEmail("bob", 2))

		// Subscription endpoints advertise public port 443 for both entry_port 0 and 443, and 4443 for dedicated port.
		eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
		require.Len(t, eps, 3)
		assert.Equal(t, 443, eps[0].Port)
		assert.Equal(t, 443, eps[1].Port)
		assert.Equal(t, 4443, eps[2].Port)

		// Duplicate client_uuid across entry_port 0 and entry_port 443 on same behind_sni_mux node fails closed.
		dupState := state
		dupState.Bindings = []topology.SubscriptionBinding{
			{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
			{XrayEmail: "bob", ChainID: 2, ClientUUID: u1, Status: topology.UserStatusActive},
		}
		_, err = BuildNodeConfig(dupState, "mux-entry")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate client_uuid")
	})

	t.Run("entry_port colliding with direct_port on behind_sni_mux node fails closed", func(t *testing.T) {
		nDefaultDirect := makeUniversalNode(t, 1, "mux-default", "192.0.2.30", "")
		nDefaultDirect.ExitSNIMux = true
		nDefaultDirect.DirectPort = 0 // defaults to 8443

		stateDefault := topology.ClusterState{
			Nodes: []topology.NodeConfig{nDefaultDirect},
			Chains: []topology.ChainConfig{
				{ID: 1, Name: "c-collide-default", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
			},
			Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive}},
		}
		_, err := BuildNodeConfig(stateDefault, "mux-default")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "collides with direct_port (8443)")
		_, err = BuildInboundUsers(stateDefault, "mux-default")
		require.Error(t, err)
		assert.Empty(t, topology.BuildSubscriptionEndpointsFromChains(stateDefault.Nodes, stateDefault.Chains, stateDefault.Bindings, topology.SubscriptionOptions{}))

		nCustomDirect := makeUniversalNode(t, 2, "mux-custom", "192.0.2.31", "")
		nCustomDirect.ExitSNIMux = true
		nCustomDirect.DirectPort = 9444
		stateCustom := topology.ClusterState{
			Nodes: []topology.NodeConfig{nCustomDirect},
			Chains: []topology.ChainConfig{
				{ID: 2, Name: "c-collide-custom", EntryPort: 9444, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 2}}},
			},
		}
		_, err = BuildNodeConfig(stateCustom, "mux-custom")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "collides with direct_port (9444)")

		// Without behind_sni_mux, entry_port == direct_port is permitted (direct_port is unused).
		nNoMux := makeUniversalNode(t, 3, "no-mux", "192.0.2.32", "")
		nNoMux.ExitSNIMux = false
		nNoMux.DirectPort = 8443
		stateNoMux := topology.ClusterState{
			Nodes: []topology.NodeConfig{nNoMux},
			Chains: []topology.ChainConfig{
				{ID: 3, Name: "c-ok-nomux", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 3}}},
			},
		}
		cfgNoMux, err := BuildNodeConfig(stateNoMux, "no-mux")
		require.NoError(t, err)
		assert.Contains(t, inboundMap(cfgNoMux), "client-p8443-v4")
	})
}

func TestRegularNodeEntryPort0And443Normalization(t *testing.T) {
	collectClientTags := func(cfg *Config) []string {
		var tags []string
		for _, inb := range cfg.Inbounds {
			if inb.Tag == "client" || strings.HasPrefix(inb.Tag, "client-") {
				tags = append(tags, inb.Tag)
			}
		}
		return tags
	}

	t.Run("entry_port 0 and 443 on non-sni_mux nodes produce identical config across dual-stack, ipv4-only, and ipv6-only", func(t *testing.T) {
		cases := []struct {
			name        string
			v4          string
			v6          string
			expectedTag string
			expectedIP  string
			expectV6    bool
		}{
			{name: "dual-stack", v4: "192.0.2.10", v6: "2001:db8::10", expectedTag: "client", expectedIP: "::", expectV6: false},
			{name: "ipv4-only", v4: "192.0.2.11", v6: "", expectedTag: "client-v4", expectedIP: "0.0.0.0", expectV6: false},
			{name: "ipv6-only", v4: "", v6: "2001:db8::12", expectedTag: "client-v6", expectedIP: "::", expectV6: true},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				n := makeUniversalNode(t, 1, "plain-"+tc.name, tc.v4, tc.v6)
				n.ExitSNIMux = false
				u1 := genUUID(t)

				makeState := func(port int) topology.ClusterState {
					return topology.ClusterState{
						Nodes: []topology.NodeConfig{n},
						Chains: []topology.ChainConfig{
							{ID: 1, Name: "c-entry", EntryPort: port, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
						},
						Bindings: []topology.SubscriptionBinding{{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive}},
					}
				}

				cfg0, err := BuildNodeConfig(makeState(0), n.Name)
				require.NoError(t, err)
				cfg443, err := BuildNodeConfig(makeState(443), n.Name)
				require.NoError(t, err)

				raw0, err := json.Marshal(cfg0)
				require.NoError(t, err)
				raw443, err := json.Marshal(cfg443)
				require.NoError(t, err)
				assert.JSONEq(t, string(raw0), string(raw443))

				inbs := inboundMap(cfg443)
				assert.NotContains(t, inbs, "client-p443")
				assert.NotContains(t, inbs, "client-p443-v4")
				assert.NotContains(t, inbs, "client-p443-v6")
				require.Contains(t, inbs, tc.expectedTag)
				assert.Equal(t, tc.expectedIP, inbs[tc.expectedTag].Listen)
				assert.Equal(t, 443, inbs[tc.expectedTag].Port)
				if tc.expectV6 {
					require.NotNil(t, inbs[tc.expectedTag].StreamSettings.Sockopt)
					assert.True(t, inbs[tc.expectedTag].StreamSettings.Sockopt.V6Only)
				} else {
					assert.Nil(t, inbs[tc.expectedTag].StreamSettings.Sockopt)
				}

				iu, err := BuildInboundUsers(makeState(443), n.Name)
				require.NoError(t, err)
				require.Len(t, iu, 1)
				assert.Equal(t, tc.expectedTag, iu[0].Tag)
			})
		}
	})

	t.Run("two chains (entry_port 0 and 443) on non-sni_mux node deduplicate across dual-stack, ipv4-only, and ipv6-only", func(t *testing.T) {
		cases := []struct {
			name          string
			v4            string
			v6            string
			transitFamily string
			expectedTag   string
			expectedIP    string
			expectV6Only  bool
		}{
			{name: "dual-stack", v4: "192.0.2.20", v6: "2001:db8::20", transitFamily: topology.TransitFamilyIPv4, expectedTag: "client", expectedIP: "::", expectV6Only: false},
			{name: "ipv4-only", v4: "192.0.2.21", v6: "", transitFamily: topology.TransitFamilyIPv4, expectedTag: "client-v4", expectedIP: "0.0.0.0", expectV6Only: false},
			{name: "ipv6-only", v4: "", v6: "2001:db8::22", transitFamily: topology.TransitFamilyIPv6, expectedTag: "client-v6", expectedIP: "::", expectV6Only: true},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				nEntry := makeUniversalNode(t, 1, "relay-"+tc.name, tc.v4, tc.v6)
				nEntry.ExitSNIMux = false
				nExit := makeUniversalNode(t, 2, "exit-hop", "198.51.100.20", "2001:db8::99")

				u1 := genUUID(t)
				u2 := genUUID(t)
				state := topology.ClusterState{
					Nodes: []topology.NodeConfig{nEntry, nExit},
					Chains: []topology.ChainConfig{
						{ID: 1, Name: "c-auto", Label: "Auto 0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true, Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: 1}}},
						{
							ID: 2, Name: "c-443", Label: "Explicit 443", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
							Hops: []topology.ChainHopConfig{
								{HopOrder: 0, NodeID: 1},
								{HopOrder: 1, NodeID: 2, TransitFamily: tc.transitFamily, TransitUUID: genUUID(t)},
							},
						},
					},
					Bindings: []topology.SubscriptionBinding{
						{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
						{XrayEmail: "bob", ChainID: 2, ClientUUID: u2, Status: topology.UserStatusActive},
					},
				}

				cfg, err := BuildNodeConfig(state, nEntry.Name)
				require.NoError(t, err)
				assert.Equal(t, []string{tc.expectedTag}, collectClientTags(cfg))

				inbs := inboundMap(cfg)
				inb := inbs[tc.expectedTag]
				assert.Equal(t, tc.expectedIP, inb.Listen)
				assert.Equal(t, 443, inb.Port)
				if tc.expectV6Only {
					require.NotNil(t, inb.StreamSettings.Sockopt)
					assert.True(t, inb.StreamSettings.Sockopt.V6Only)
				} else {
					assert.Nil(t, inb.StreamSettings.Sockopt)
				}

				clients := requireVLESSClients(t, inb)
				require.Len(t, clients, 2)
				assert.Equal(t, topology.FormatChainUserEmail("alice", 1), clients[0].Email)
				assert.Equal(t, topology.FormatChainUserEmail("bob", 2), clients[1].Email)

				foundSecondary := false
				foundPrimary := false
				for _, r := range cfg.Routing.Rules {
					if len(r.InboundTag) == 1 && r.InboundTag[0] == tc.expectedTag {
						if len(r.User) == 1 && r.User[0] == topology.FormatChainUserEmail("bob", 2) && r.OutboundTag == "hop-c2-h1" {
							foundSecondary = true
							assert.False(t, foundPrimary, "secondary chain per-user rule must precede primary catch-all rule")
						}
						if len(r.User) == 0 && r.OutboundTag == "egress-c1" {
							foundPrimary = true
						}
					}
				}
				assert.True(t, foundSecondary, "expected per-user routing rule for chain 2 (entry_port 443)")
				assert.True(t, foundPrimary, "expected primary catch-all rule for chain 1 (entry_port 0)")

				iu, err := BuildInboundUsers(state, nEntry.Name)
				require.NoError(t, err)
				require.Len(t, iu, 1)
				assert.Equal(t, tc.expectedTag, iu[0].Tag)
				require.Len(t, iu[0].Users, 2)

				sig := topology.ComputeNodeChainRoutingSig(state, nEntry.Name)
				assert.Contains(t, sig, topology.FormatChainUserEmail("bob", 2))

				eps := topology.BuildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings, topology.SubscriptionOptions{})
				require.Len(t, eps, 2)
				assert.Equal(t, 443, eps[0].Port)
				assert.Equal(t, 443, eps[1].Port)

				// Duplicate client_uuid across entry_port 0 and entry_port 443 fails closed.
				dupState := state
				dupState.Bindings = []topology.SubscriptionBinding{
					{XrayEmail: "alice", ChainID: 1, ClientUUID: u1, Status: topology.UserStatusActive},
					{XrayEmail: "bob", ChainID: 2, ClientUUID: u1, Status: topology.UserStatusActive},
				}
				_, err = BuildNodeConfig(dupState, nEntry.Name)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "duplicate client_uuid")
			})
		}
	})

	t.Run("two direct chains (entry_port 0 and 443) coexist with wg0 L4 on port 443 on non-sni_mux node", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			wgIP        string
			wantV4      string
			wantV6      string
			wantWGV6Opt bool
		}{
			{
				name:        "ipv4 wg_ip",
				wgIP:        "10.250.0.2",
				wantV4:      "198.51.100.20",
				wantV6:      "::",
				wantWGV6Opt: false,
			},
			{
				name:        "ipv6 wg_ip",
				wgIP:        "fd00:db8::2",
				wantV4:      "0.0.0.0",
				wantV6:      "2001:db8::20",
				wantWGV6Opt: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ha := makeHAProxyTestNode(1, "ha-front", "192.0.2.10", "2001:db8::10", "10.250.0.1", `{"send_proxy_v2":true}`)
				xr := makeUniversalNode(t, 2, "xr-term", "198.51.100.20", "2001:db8::20")
				xr.ExitSNIMux = false
				xr.WGIP = tc.wgIP
				exit := makeUniversalNode(t, 3, "xr-exit", "203.0.113.30", "2001:db8::30")

				state := topology.ClusterState{
					Nodes: []topology.NodeConfig{ha, xr, exit},
					Chains: []topology.ChainConfig{
						{
							ID: 1, Name: "direct-0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true,
							Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: xr.ID}},
						},
						{
							ID: 2, Name: "direct-443", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
							Hops: []topology.ChainHopConfig{
								{HopOrder: 0, NodeID: xr.ID},
								{HopOrder: 1, NodeID: exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
							},
						},
						{
							ID: 3, Name: "l4-wg-443", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
							Hops: []topology.ChainHopConfig{
								{HopOrder: 0, NodeID: ha.ID},
								{HopOrder: 1, NodeID: xr.ID, TransitFamily: topology.TransitFamilyWG0},
							},
						},
					},
					Bindings: []topology.SubscriptionBinding{
						{XrayEmail: "alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
						{XrayEmail: "bob", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
						{XrayEmail: "carol", ChainID: 3, ClientUUID: genUUID(t), Status: topology.UserStatusActive},
					},
				}

				cfg, err := BuildNodeConfig(state, xr.Name)
				require.NoError(t, err)
				assert.Equal(t, []string{"client-v4", "client-v6", "client-l4-wg"}, collectClientTags(cfg))

				inbs := inboundMap(cfg)
				assert.Equal(t, tc.wantV4, inbs["client-v4"].Listen)
				assert.Equal(t, 443, inbs["client-v4"].Port)
				assert.Equal(t, tc.wantV6, inbs["client-v6"].Listen)
				assert.Equal(t, 443, inbs["client-v6"].Port)
				require.NotNil(t, inbs["client-v6"].StreamSettings.Sockopt)
				assert.True(t, inbs["client-v6"].StreamSettings.Sockopt.V6Only)
				assert.Equal(t, tc.wgIP, inbs["client-l4-wg"].Listen)
				assert.Equal(t, 443, inbs["client-l4-wg"].Port)
				require.NotNil(t, inbs["client-l4-wg"].StreamSettings.Sockopt)
				assert.True(t, inbs["client-l4-wg"].StreamSettings.Sockopt.AcceptProxyProtocol)
				assert.Equal(t, tc.wantWGV6Opt, inbs["client-l4-wg"].StreamSettings.Sockopt.V6Only)

				directClients := requireVLESSClients(t, inbs["client-v4"])
				require.Len(t, directClients, 2)
				assert.Equal(t, topology.FormatChainUserEmail("alice", 1), directClients[0].Email)
				assert.Equal(t, topology.FormatChainUserEmail("bob", 2), directClients[1].Email)

				wgClients := requireVLESSClients(t, inbs["client-l4-wg"])
				require.Len(t, wgClients, 1)
				assert.Equal(t, topology.FormatChainUserEmail("carol", 3), wgClients[0].Email)
			})
		}
	})

	t.Run("listener bind collision reports listener port instead of misleading transit port", func(t *testing.T) {
		ha := makeHAProxyTestNode(1, "ha-front", "192.0.2.10", "", "", `{"send_proxy_v2":true}`)
		xr := makeUniversalNode(t, 2, "relay-1", "198.51.100.20", "2001:db8::20")
		xr.ExitSNIMux = false

		state := topology.ClusterState{
			Nodes: []topology.NodeConfig{ha, xr},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "direct-0", EntryPort: 0, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: xr.ID}},
				},
				{
					ID: 2, Name: "l4-v4-443", EntryPort: 443, EgressMode: topology.ChainModeDirect, Enabled: true,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, NodeID: ha.ID},
						{HopOrder: 1, NodeID: xr.ID, TransitFamily: topology.TransitFamilyIPv4},
					},
				},
			},
		}

		_, err := BuildNodeConfig(state, xr.Name)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `listener port 443`)
		assert.Contains(t, err.Error(), `collision`)
		assert.NotContains(t, err.Error(), `transit port`)

		// Transit listener validation retains "transit port" context.
		transitErr := topology.ValidateTransitListenersNoCollision("exit", []topology.TransitListenerSpec{
			{Tag: "transit", Listen: "::", Port: 8444},
			{Tag: "transit-wg", Listen: "10.250.0.2", Port: 8444, IsWG0: true},
		})
		require.Error(t, transitErr)
		assert.Contains(t, transitErr.Error(), `transit port 8444`)
	})
}
