package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func TestSingboxCoreConfigURLTestValidation(t *testing.T) {
	cfgDefault, err := driversingbox.ParseSingboxCoreConfig(`{}`)
	require.NoError(t, err)
	assert.Equal(t, driversingbox.SingboxDefaultURLTestInterval, cfgDefault.EffectiveURLTestInterval())
	assert.Equal(t, driversingbox.SingboxDefaultURLTestTolerance, cfgDefault.EffectiveURLTestTolerance())

	cfgOverride, err := driversingbox.ParseSingboxCoreConfig(`{"urltest_interval":" 2m ","urltest_tolerance":75}`)
	require.NoError(t, err)
	assert.Equal(t, "2m", cfgOverride.URLTestInterval)
	assert.Equal(t, "2m", cfgOverride.EffectiveURLTestInterval())
	assert.Equal(t, 75, cfgOverride.URLTestTolerance)
	assert.Equal(t, 75, cfgOverride.EffectiveURLTestTolerance())

	cfgZeroTol, err := driversingbox.ParseSingboxCoreConfig(`{"urltest_interval":"   ","urltest_tolerance":0}`)
	require.NoError(t, err)
	assert.Empty(t, cfgZeroTol.URLTestInterval)
	assert.Equal(t, driversingbox.SingboxDefaultURLTestInterval, cfgZeroTol.EffectiveURLTestInterval())
	assert.Equal(t, driversingbox.SingboxDefaultURLTestTolerance, cfgZeroTol.EffectiveURLTestTolerance())

	cfgBoundsOK, err := driversingbox.ParseSingboxCoreConfig(`{"urltest_interval":"10s","urltest_tolerance":65535}`)
	require.NoError(t, err)
	assert.Equal(t, "10s", cfgBoundsOK.EffectiveURLTestInterval())
	assert.Equal(t, 65535, cfgBoundsOK.EffectiveURLTestTolerance())

	cfgMaxInterval, err := driversingbox.ParseSingboxCoreConfig(`{"urltest_interval":"24h"}`)
	require.NoError(t, err)
	assert.Equal(t, "24h", cfgMaxInterval.EffectiveURLTestInterval())

	invalidCases := []struct {
		name string
		raw  string
	}{
		{"too short interval", `{"urltest_interval":"9s"}`},
		{"zero interval", `{"urltest_interval":"0s"}`},
		{"negative interval", `{"urltest_interval":"-30s"}`},
		{"too long interval", `{"urltest_interval":"25h"}`},
		{"malformed interval", `{"urltest_interval":"later"}`},
		{"negative tolerance", `{"urltest_tolerance":-1}`},
		{"overflow tolerance", `{"urltest_tolerance":65536}`},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, parseErr := driversingbox.ParseSingboxCoreConfig(tc.raw)
			require.Error(t, parseErr)
		})
	}
}

func makeSingboxDualStackNode(t *testing.T, id int64, name, ipv4, ipv6, coreJSON string) topology.NodeConfig {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		Enabled:           true,
		CoreType:          topology.CoreTypeSingbox,
		PublicIPv4:        ipv4,
		PublicIPv6:        ipv6,
		WGIP:              "10.250.0.1",
		RealityMode:       topology.RealityModeExternal,
		RealitySNI:        name + ".example.com",
		RealityDest:       name + ".example.com:443",
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    "a1b2c3d4",
		CoreConfigJSON:    coreJSON,
	}
}

func TestBuildSingboxNodePlanDeduplicatesSharedPreferBalancersDeterministically(t *testing.T) {
	inbsOrderA := `{"client_inbounds":[
		{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"tuic-in","protocol":"tuic","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}
	]}`
	inbsOrderB := `{"client_inbounds":[
		{"tag":"tuic-in","protocol":"tuic","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}
	]}`

	entryA := makeSingboxDualStackNode(t, 1, "sb-entry", "192.0.2.10", "2001:db8::10", inbsOrderA)
	entryB := entryA
	entryB.CoreConfigJSON = inbsOrderB
	exitNode := makeSingboxDualStackNode(t, 2, "sb-exit", "198.51.100.20", "2001:db8::20", `{}`)
	exitNode.WGIP = "10.250.0.2"

	uuidC1 := genUUID(t)
	uuidC2 := genUUID(t)
	uuidC3 := genUUID(t)
	userUUID := genUUID(t)

	chains := []topology.ChainConfig{
		{
			ID: 1, Name: "anytls-v6p", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuidC1},
			},
		},
		{
			ID: 2, Name: "hy2-v6p", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuidC2},
			},
		},
		{
			ID: 3, Name: "tuic-v6p", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "tuic-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuidC3},
			},
		},
	}
	bindings := []topology.SubscriptionBinding{
		{ChainID: 1, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		{ChainID: 2, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		{ChainID: 3, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
	}

	planA, err := driversingbox.BuildSingboxNodePlan(topology.ClusterState{Nodes: []topology.NodeConfig{entryA, exitNode}, Chains: chains, Bindings: bindings}, entryA.Name)
	require.NoError(t, err)
	planB, err := driversingbox.BuildSingboxNodePlan(topology.ClusterState{Nodes: []topology.NodeConfig{entryB, exitNode}, Chains: chains, Bindings: bindings}, entryB.Name)
	require.NoError(t, err)

	// Three chains sharing (target_node=2, transit_inbound="", transit_family=ipv6_prefer, egress=direct)
	// collapse into a single urltest balancer with two outbounds ([v6, v4]).
	require.Len(t, planA.PreferBalancers, 1)
	require.Len(t, planA.NextHopOutbounds, 2)
	bal := planA.PreferBalancers[0]
	assert.Equal(t, driversingbox.SingboxDefaultURLTestInterval, bal.Interval)
	assert.Equal(t, driversingbox.SingboxDefaultURLTestTolerance, bal.Tolerance)
	require.Len(t, bal.Outbounds, 2)
	assert.Equal(t, "2001:db8::20", planA.NextHopOutbounds[0].Address)
	assert.Equal(t, "198.51.100.20", planA.NextHopOutbounds[1].Address)
	assert.Equal(t, bal.Outbounds[0], planA.NextHopOutbounds[0].Tag)
	assert.Equal(t, bal.Outbounds[1], planA.NextHopOutbounds[1].Tag)

	// Canonical transit UUID is always chosen from the lowest (chainID, hopOrder) regardless of inbound order.
	assert.Equal(t, uuidC1, planA.NextHopOutbounds[0].UUID)
	assert.Equal(t, uuidC1, planA.NextHopOutbounds[1].UUID)
	assert.Equal(t, planA.PreferBalancers, planB.PreferBalancers)
	assert.Equal(t, planA.NextHopOutbounds, planB.NextHopOutbounds)

	for _, grp := range planA.ClientGroups {
		assert.Equal(t, bal.Tag, grp.PrimaryOutboundTag)
		assert.False(t, grp.PrimaryIsBlackhole)
	}
	for _, grp := range planB.ClientGroups {
		assert.Equal(t, bal.Tag, grp.PrimaryOutboundTag)
		assert.False(t, grp.PrimaryIsBlackhole)
	}
}

func TestBuildSingboxNodePlanIsolatesDistinctPreferBalancers(t *testing.T) {
	entry := makeSingboxDualStackNode(t, 1, "sb-entry", "192.0.2.10", "2001:db8::10", `{
		"client_inbounds":[
			{"tag":"in-a","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"e.example.com"},
			{"tag":"in-b","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"e.example.com"},
			{"tag":"in-c","protocol":"tuic","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"e.example.com"},
			{"tag":"in-d","protocol":"vless","port":8445,"security_mode":"reality","transport":"vision"},
			{"tag":"in-e","protocol":"vless","port":8446,"security_mode":"reality","transport":"vision"},
			{"tag":"in-f","protocol":"vless","port":8447,"security_mode":"reality","transport":"vision"},
			{"tag":"in-g","protocol":"vless","port":8448,"security_mode":"reality","transport":"vision"},
			{"tag":"in-h","protocol":"vless","port":8449,"security_mode":"reality","transport":"vision"}
		]
	}`)
	exit1 := makeSingboxDualStackNode(t, 2, "sb-exit-1", "198.51.100.20", "2001:db8::20", `{
		"transit_inbounds":[{"tag":"alt-ws","port":9444,"transport":"ws","security_mode":"reality"}]
	}`)
	exit1.WGIP = "10.250.0.2"
	exit2 := makeSingboxDualStackNode(t, 3, "sb-exit-2", "203.0.113.30", "2001:db8::30", `{}`)
	exit2.WGIP = "10.250.0.3"

	gwA := &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.90", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}
	// Same gateway endpoint & config constructed independently must canonicalize identically to gwA.
	gwADup := &upstream.NormalizedConfig{Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.90", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}
	gwB := &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.91", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}

	uuids := make([]string, 8)
	for i := range uuids {
		uuids[i] = genUUID(t)
	}
	userUUID := genUUID(t)
	bobUUID := genUUID(t)

	chains := []topology.ChainConfig{
		// c1 (in-a): exit1, default transit, ipv6_prefer, direct
		{
			ID: 1, Name: "c1", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "in-a",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[0]},
			},
		},
		// c2 (in-b): exit1, default transit, ipv4_prefer, direct -> distinct family
		{
			ID: 2, Name: "c2", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "in-b",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4Prefer, TransitUUID: uuids[1]},
			},
		},
		// c3 (in-c): exit1, alt-ws transit, ipv6_prefer, direct -> distinct transit inbound
		{
			ID: 3, Name: "c3", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "in-c",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitInboundTag: "alt-ws", TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[2]},
			},
		},
		// c4 (in-d): exit1, default transit, ipv6_prefer, gateway 10 (gwA) -> distinct downstream
		{
			ID: 4, Name: "c4", Enabled: true, EgressMode: topology.ChainModeGateway, GatewayID: 10, GatewayConfig: gwA, ClientInboundTag: "in-d",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[3]},
			},
		},
		// c5 (in-e): exit1, default transit, ipv6_prefer, gateway 10 (gwADup) -> shares balancer with c4
		{
			ID: 5, Name: "c5", Enabled: true, EgressMode: topology.ChainModeGateway, GatewayID: 10, GatewayConfig: gwADup, ClientInboundTag: "in-e",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[4]},
			},
		},
		// c6 (in-f): exit1, default transit, ipv6_prefer, gateway 11 (gwB) -> distinct gateway
		{
			ID: 6, Name: "c6", Enabled: true, EgressMode: topology.ChainModeGateway, GatewayID: 11, GatewayConfig: gwB, ClientInboundTag: "in-f",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[5]},
			},
		},
		// c7 (in-g): exit2, default transit, ipv6_prefer, direct -> distinct target node
		{
			ID: 7, Name: "c7", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "in-g",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[6]},
			},
		},
		// c8 (in-a secondary user route): shares (exit1, default, ipv6_prefer, direct) with c1 -> reuses c1's balancer.
		{
			ID: 8, Name: "c8", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "in-a",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: uuids[7]},
			},
		},
	}
	bindings := make([]topology.SubscriptionBinding, 0, len(chains))
	for _, c := range chains {
		email := "alice@example.com"
		cid := userUUID
		if c.ID == 8 {
			email = "bob@example.com"
			cid = bobUUID
		}
		bindings = append(bindings, topology.SubscriptionBinding{
			ChainID: c.ID, ClientUUID: cid, XrayEmail: email, Status: topology.UserStatusActive, Enabled: true,
		})
	}
	// Disabled and blackhole chains do not affect balancer allocation or canonical UUID choice.
	chains = append(chains, topology.ChainConfig{
		ID: 9, Name: "c9-bh", Enabled: true, EgressMode: topology.ChainModeBlackhole, ClientInboundTag: "in-h",
		Hops: []topology.ChainHopConfig{
			{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
			{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: genUUID(t)},
		},
	})

	plan, err := driversingbox.BuildSingboxNodePlan(topology.ClusterState{Nodes: []topology.NodeConfig{entry, exit1, exit2}, Chains: chains, Bindings: bindings}, entry.Name)
	require.NoError(t, err)

	// Expect 6 distinct balancers: (c1+c8), c2, c3, (c4+c5), c6, c7.
	assert.Len(t, plan.PreferBalancers, 6)
	assert.Len(t, plan.NextHopOutbounds, 12)

	tagByInbound := make(map[string]string, len(plan.ClientGroups))
	var inASecondary []driversingbox.UserRoutePlan
	for _, grp := range plan.ClientGroups {
		tagByInbound[grp.Inbound.Tag] = grp.PrimaryOutboundTag
		if grp.Inbound.Tag == "in-a" {
			inASecondary = grp.SecondaryChainUserRoutes
		}
	}
	assert.Equal(t, tagByInbound["in-d"], tagByInbound["in-e"])
	require.Len(t, inASecondary, 1)
	assert.Equal(t, tagByInbound["in-a"], inASecondary[0].OutboundTag)
	assert.False(t, inASecondary[0].IsBlackhole)
	distinct := map[string]struct{}{
		tagByInbound["in-a"]: {},
		tagByInbound["in-b"]: {},
		tagByInbound["in-c"]: {},
		tagByInbound["in-d"]: {},
		tagByInbound["in-f"]: {},
		tagByInbound["in-g"]: {},
	}
	assert.Len(t, distinct, 6)

	// Verify c2 (ipv4_prefer) orders IPv4 outbound before IPv6 fallback.
	outByTag := make(map[string]driversingbox.NextHopOutboundPlan, len(plan.NextHopOutbounds))
	for _, ob := range plan.NextHopOutbounds {
		outByTag[ob.Tag] = ob
	}
	for _, bal := range plan.PreferBalancers {
		if bal.Tag == tagByInbound["in-b"] {
			assert.Equal(t, "198.51.100.20", outByTag[bal.Outbounds[0]].Address)
			assert.Equal(t, "2001:db8::20", outByTag[bal.Outbounds[1]].Address)
			assert.Equal(t, uuids[1], outByTag[bal.Outbounds[0]].UUID)
		}
		if bal.Tag == tagByInbound["in-d"] {
			assert.Equal(t, uuids[3], outByTag[bal.Outbounds[0]].UUID)
		}
		if bal.Tag == tagByInbound["in-f"] {
			assert.Equal(t, uuids[5], outByTag[bal.Outbounds[0]].UUID)
		}
	}
}

func TestBuildSingboxNodePlanSharesPreferBalancerAcrossClientTransitAndMultiHopSuffix(t *testing.T) {
	upstream := makeSingboxDualStackNode(t, 1, "sb-up", "192.0.2.1", "2001:db8::1", `{}`)
	relay := makeSingboxDualStackNode(t, 2, "sb-relay", "192.0.2.2", "2001:db8::2", `{
		"client_inbounds":[
			{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"r.example.com"},
			{"tag":"any-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"r.example.com"}
		]
	}`)
	relay.WGIP = "10.250.0.2"
	mid := makeSingboxDualStackNode(t, 3, "sb-mid", "198.51.100.3", "2001:db8::3", `{}`)
	mid.WGIP = "10.250.0.3"
	exitNode := makeSingboxDualStackNode(t, 4, "sb-exit", "203.0.113.4", "2001:db8::4", `{}`)
	exitNode.WGIP = "10.250.0.4"

	userUUID := genUUID(t)
	chains := []topology.ChainConfig{
		// c1: relay -> mid (v6p) -> exit (v4) -> direct (client inbound)
		{
			ID: 1, Name: "c1", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: genUUID(t)},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 4, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		},
		// c2: up -> relay -> mid (v6p) -> exit (v4) -> direct (transit inbound on relay, same downstream suffix as c1)
		{
			ID: 2, Name: "c2", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: genUUID(t)},
				{HopOrder: 3, Kind: topology.ChainHopKindNode, NodeID: 4, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		},
		// c3: relay -> mid (v6p) -> exit (v6) -> direct (different downstream hop family -> distinct balancer!)
		{
			ID: 3, Name: "c3", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "any-in",
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 3, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: genUUID(t)},
				{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 4, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: genUUID(t)},
			},
		},
	}
	bindings := []topology.SubscriptionBinding{
		{ChainID: 1, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		{ChainID: 2, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		{ChainID: 3, ClientUUID: userUUID, XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
	}

	plan, err := driversingbox.BuildSingboxNodePlan(topology.ClusterState{Nodes: []topology.NodeConfig{upstream, relay, mid, exitNode}, Chains: chains, Bindings: bindings}, relay.Name)
	require.NoError(t, err)

	// c1 (client) and c2 (transit) share one balancer; c3 has a different downstream suffix and gets its own.
	require.Len(t, plan.PreferBalancers, 2)
	require.Len(t, plan.TransitRoutes, 1)
	var c1Tag, c3Tag string
	for _, grp := range plan.ClientGroups {
		if grp.Inbound.Tag == "hy2-in" {
			c1Tag = grp.PrimaryOutboundTag
		}
		if grp.Inbound.Tag == "any-in" {
			c3Tag = grp.PrimaryOutboundTag
		}
	}
	assert.NotEmpty(t, c1Tag)
	assert.NotEmpty(t, c3Tag)
	assert.Equal(t, c1Tag, plan.TransitRoutes[0].OutboundTag)
	assert.NotEqual(t, c1Tag, c3Tag)
}
