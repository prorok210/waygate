package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func makeSingboxRoutingTestNode(t *testing.T, id int64, name, ipv4 string, mode, tmpl string) topology.NodeConfig {
	t.Helper()
	priv, pub := testSingboxKeys(t)
	return topology.NodeConfig{
		ID:                id,
		Name:              name,
		CoreType:          core.CoreTypeSingbox,
		ConfigMode:        mode,
		ConfigTemplate:    tmpl,
		CoreConfigJSON:    `{"transit_port":8444,"transit_transport":"vision","client_inbounds":[{"tag":"hy2-main","protocol":"hysteria2","port":443,"security_mode":"tls","tls_cert_source":"custom","tls_cert_file":"/etc/ssl/node.crt","tls_key_file":"/etc/ssl/node.key","tls_sni":"` + name + `.example.com"}]}`,
		PublicIPv4:        ipv4,
		PublicDomain:      name + ".example.com",
		RealityMode:       topology.RealityModeExternal,
		RealitySNI:        name + ".example.com",
		RealityDest:       "www.example.com:443",
		RealityPrivateKey: priv,
		RealityPublicKey:  pub,
		RealityShortID:    "01020304",
		Enabled:           true,
	}
}

func makeTestSOCKSGateway(t *testing.T) *upstream.NormalizedConfig {
	t.Helper()
	parsed, err := upstream.ParseAndValidate("socks://198.51.100.77:1080#gw7", upstream.ValidateOptions{})
	require.NoError(t, err)
	normGW, err := parsed.Spec()
	require.NoError(t, err)
	return normGW
}

func decodeWireRoute(t *testing.T, wire []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(wire, &doc))
	return doc
}

func TestSingboxRoutingProfiles_CompileMatchersActionsAndOrdering(t *testing.T) {
	t.Parallel()

	exitNode := makeSingboxRoutingTestNode(t, 1, "sb-exit-rp", "192.0.2.10", core.ConfigModeManaged, "")
	gwCfg := makeTestSOCKSGateway(t)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{exitNode},
		Chains: []topology.ChainConfig{
			{
				ID:               10,
				Name:             "sb-direct",
				ClientInboundTag: "hy2-main",
				EgressMode:       topology.ChainModeDirect,
				Enabled:          true,
				Hops:             []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: exitNode.ID}},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice@example.com", SubToken: "tok-1", ChainID: 10, ClientUUID: genUUID(t), Status: topology.UserStatusActive, Enabled: true},
		},
		RoutingProfiles: []topology.RoutingProfileConfig{
			{
				ID:       20,
				Name:     "later-profile",
				CoreType: topology.RoutingCoreTypeSingbox,
				Enabled:  true,
				Rules: []topology.RoutingRuleConfig{
					{
						Action:    topology.RoutingActionDirect,
						Domains:   []string{"domain:example.com"},
						Protocols: []string{"http", "tls"},
						Network:   "tcp,udp",
					},
					{
						Action:  topology.RoutingActionBlock,
						Domains: []string{"full:ads.example.com", "domain:track.example.com", "keyword:telemetry", "regexp:^ad[0-9]+\\.example\\.com$"},
						Ports:   "80,443,8000-8080",
					},
				},
			},
			{
				ID:       10,
				Name:     "first-profile",
				CoreType: topology.RoutingCoreTypeSingbox,
				Enabled:  true,
				Rules: []topology.RoutingRuleConfig{
					{
						Action:    topology.RoutingActionGateway,
						GatewayID: 7,
						IPs:       []string{"geoip:private", "203.0.113.42/24"},
						Ports:     "8443",
					},
					{
						Action:    topology.RoutingActionGateway,
						GatewayID: 7,
						Network:   "udp",
						Protocols: []string{"quic"},
					},
				},
			},
		},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			exitNode.ID: {
				{NodeID: exitNode.ID, ProfileID: 20, Priority: 50},
				{NodeID: exitNode.ID, ProfileID: 10, Priority: 10},
			},
		},
		RoutingGatewayConfigs: map[int64]*upstream.NormalizedConfig{
			7: gwCfg,
		},
	}

	drv := driversingbox.New()
	reg := driver.DefaultRegistry()
	rendered, err := drv.Render(core.RenderContext{State: state, NodeName: exitNode.Name, Registry: reg})
	require.NoError(t, err)
	require.NoError(t, drv.ValidateWireConfig(rendered.WireConfig))

	doc := decodeWireRoute(t, rendered.WireConfig)
	route := mapVal(doc["route"])
	rules := sliceOfMaps(route["rules"])
	require.GreaterOrEqual(t, len(rules), 7)

	// sniff and block_private_ips run before routing profile rules.
	assert.Equal(t, "sniff", strVal(rules[0]["action"]))
	assert.Equal(t, true, rules[1]["ip_is_private"])
	assert.Equal(t, "reject", strVal(rules[1]["action"]))

	// Rule 2: first-profile (priority 10) gateway rule mixing geoip:private + CIDR + port.
	rGW := rules[2]
	assert.Equal(t, "logical", strVal(rGW["type"]))
	assert.Equal(t, "and", strVal(rGW["mode"]))
	assert.Equal(t, "route", strVal(rGW["action"]))
	assert.Equal(t, "rp-gw-7", strVal(rGW["outbound"]))
	subRules := sliceOfMaps(rGW["rules"])
	require.Len(t, subRules, 2)
	ipOr := subRules[0]
	assert.Equal(t, "logical", strVal(ipOr["type"]))
	assert.Equal(t, "or", strVal(ipOr["mode"]))
	ipBranches := sliceOfMaps(ipOr["rules"])
	require.Len(t, ipBranches, 2)
	assert.Equal(t, true, ipBranches[0]["ip_is_private"])
	assert.Equal(t, []any{"203.0.113.0/24"}, ipBranches[1]["ip_cidr"])
	assert.Equal(t, []any{float64(8443)}, subRules[1]["port"])

	// Rule 3: second gateway rule reusing same gateway outbound without duplicating rp-gw-7.
	rGW2 := rules[3]
	assert.Equal(t, "route", strVal(rGW2["action"]))
	assert.Equal(t, "rp-gw-7", strVal(rGW2["outbound"]))
	assert.Equal(t, "udp", strVal(rGW2["network"]))
	assert.Equal(t, []any{"quic"}, rGW2["protocol"])

	// Rule 4: later-profile (priority 50) direct rule.
	rDirect := rules[4]
	assert.Equal(t, "route", strVal(rDirect["action"]))
	assert.Equal(t, "direct", strVal(rDirect["outbound"]))
	assert.Equal(t, []any{"example.com"}, rDirect["domain_suffix"])
	assert.Equal(t, []any{"http", "tls"}, rDirect["protocol"])
	assert.Equal(t, []any{"tcp", "udp"}, rDirect["network"])

	// Rule 5: mixed domain matchers (full/domain/keyword/regexp) + mixed port/port_range.
	rBlock := rules[5]
	assert.Equal(t, "logical", strVal(rBlock["type"]))
	assert.Equal(t, "and", strVal(rBlock["mode"]))
	assert.Equal(t, "reject", strVal(rBlock["action"]))
	blockSub := sliceOfMaps(rBlock["rules"])
	require.Len(t, blockSub, 2)
	domBranches := sliceOfMaps(blockSub[0]["rules"])
	require.Len(t, domBranches, 4)
	assert.Equal(t, []any{"ads.example.com"}, domBranches[0]["domain"])
	assert.Equal(t, []any{"track.example.com"}, domBranches[1]["domain_suffix"])
	assert.Equal(t, []any{"telemetry"}, domBranches[2]["domain_keyword"])
	assert.Equal(t, []any{"^ad[0-9]+\\.example\\.com$"}, domBranches[3]["domain_regex"])
	portBranches := sliceOfMaps(blockSub[1]["rules"])
	require.Len(t, portBranches, 2)
	assert.Equal(t, []any{float64(80), float64(443)}, portBranches[0]["port"])
	assert.Equal(t, []any{"8000:8080"}, portBranches[1]["port_range"])

	// Catch-all reject remains the final rule.
	assert.Equal(t, "reject", strVal(rules[len(rules)-1]["action"]))

	// Gateway outbound rp-gw-7 is emitted exactly once.
	gwCount := 0
	for _, ob := range sliceOfMaps(doc["outbounds"]) {
		if strVal(ob["tag"]) == "rp-gw-7" {
			gwCount++
		}
	}
	assert.Equal(t, 1, gwCount)
}

func TestSingboxRoutingProfiles_RuleSetsTemplateAndFailClosedGuards(t *testing.T) {
	t.Parallel()

	tmpl := `{"route":{"rule_set":[{"tag":"custom-ads","type":"inline","rules":[{"domain_suffix":["ads.example.com"]}]}]}}`
	tmplNode := makeSingboxRoutingTestNode(t, 1, "sb-rs-node", "192.0.2.20", core.ConfigModeTemplate, tmpl)
	managedNode := makeSingboxRoutingTestNode(t, 2, "sb-rs-managed", "192.0.2.21", core.ConfigModeManaged, "")
	reg := driver.DefaultRegistry()
	drv := driversingbox.New()

	baseState := func(n topology.NodeConfig, rules []topology.RoutingRuleConfig, egressMode string) topology.ClusterState {
		hops := []topology.ChainHopConfig{{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: n.ID}}
		nodes := []topology.NodeConfig{n}
		return topology.ClusterState{
			Nodes: nodes,
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "c1", ClientInboundTag: "hy2-main", EgressMode: egressMode, Enabled: true, Hops: hops,
			}},
			Bindings: []topology.SubscriptionBinding{
				{XrayEmail: "bob@example.com", SubToken: "tok-b", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive, Enabled: true},
			},
			RoutingProfiles: []topology.RoutingProfileConfig{{
				ID: 1, Name: "rs-profile", CoreType: topology.RoutingCoreTypeSingbox, Enabled: true, Rules: rules,
			}},
			NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
				n.ID: {{NodeID: n.ID, ProfileID: 1, Priority: 1}},
			},
		}
	}

	// 1. Template mode preserves validated route.rule_set and compiles rule_set matcher cleanly.
	rsRules := []topology.RoutingRuleConfig{{Action: topology.RoutingActionBlock, RuleSets: []string{"custom-ads"}}}
	rendered, err := drv.Render(core.RenderContext{State: baseState(tmplNode, rsRules, topology.ChainModeDirect), NodeName: tmplNode.Name, Registry: reg})
	require.NoError(t, err)
	doc := decodeWireRoute(t, rendered.WireConfig)
	route := mapVal(doc["route"])
	require.Len(t, sliceOfMaps(route["rule_set"]), 1)
	assert.Equal(t, []any{"custom-ads"}, sliceOfMaps(route["rules"])[2]["rule_set"])

	// 1b. Template with non-canonical Route / Rule_Set keys preserves rule_set cleanly
	// and strips the non-canonical "Route" key so rendered output passes ValidateWireConfig.
	caseTmpl := `{"Route":{"Rule_Set":[{"Tag":"custom-ads","type":"inline","rules":[{"domain_suffix":["ads.example.com"]}]}]}}`
	caseNode := makeSingboxRoutingTestNode(t, 3, "sb-rs-case", "192.0.2.22", core.ConfigModeTemplate, caseTmpl)
	renderedCase, err := drv.Render(core.RenderContext{State: baseState(caseNode, rsRules, topology.ChainModeDirect), NodeName: caseNode.Name, Registry: reg})
	require.NoError(t, err)
	require.NoError(t, drv.ValidateWireConfig(renderedCase.WireConfig))
	caseDoc := decodeWireRoute(t, renderedCase.WireConfig)
	assert.NotContains(t, caseDoc, "Route")
	caseRoute := mapVal(caseDoc["route"])
	require.Len(t, sliceOfMaps(caseRoute["rule_set"]), 1)
	assert.Equal(t, []any{"custom-ads"}, sliceOfMaps(caseRoute["rules"])[2]["rule_set"])

	// 2. Managed mode referencing an undefined rule_set fails closed.
	_, err = drv.Render(core.RenderContext{State: baseState(managedNode, rsRules, topology.ChainModeDirect), NodeName: managedNode.Name, Registry: reg})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "undefined rule_set")

	// 3. Template mode referencing an undefined rule_set tag also fails closed.
	missingRef := []topology.RoutingRuleConfig{{Action: topology.RoutingActionBlock, RuleSets: []string{"nonexistent-rs"}}}
	_, err = drv.Render(core.RenderContext{State: baseState(tmplNode, missingRef, topology.ChainModeDirect), NodeName: tmplNode.Name, Registry: reg})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonexistent-rs")

	// 4. Legacy geosite:/geoip: matchers fail closed.
	for _, badRule := range []topology.RoutingRuleConfig{
		{Action: topology.RoutingActionBlock, Domains: []string{"geosite:category-ads"}},
		{Action: topology.RoutingActionBlock, IPs: []string{"geoip:ru"}},
		{Action: topology.RoutingActionBlock, RuleSets: []string{"../evil"}},
		{Action: topology.RoutingActionGateway, GatewayID: 999, Domains: []string{"missing.example.com"}},
	} {
		_, err = drv.Render(core.RenderContext{State: baseState(managedNode, []topology.RoutingRuleConfig{badRule}, topology.ChainModeDirect), NodeName: managedNode.Name, Registry: reg})
		require.Error(t, err, "expected rejection for rule %+v", badRule)
	}

	// 5. Direct action is forbidden on relay/non-exit nodes.
	relayNode := makeSingboxRoutingTestNode(t, 10, "sb-relay", "198.51.100.10", core.ConfigModeManaged, "")
	exitNode := makeSingboxRoutingTestNode(t, 11, "sb-exit", "198.51.100.11", core.ConfigModeManaged, "")
	relayState := topology.ClusterState{
		Nodes: []topology.NodeConfig{relayNode, exitNode},
		Chains: []topology.ChainConfig{{
			ID: 5, Name: "relay-chain", ClientInboundTag: "hy2-main", EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: relayNode.ID},
				{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
			},
		}},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "relay@example.com", SubToken: "tok-r", ChainID: 5, ClientUUID: genUUID(t), Status: topology.UserStatusActive, Enabled: true},
		},
		RoutingProfiles: []topology.RoutingProfileConfig{{
			ID: 50, Name: "direct-on-relay", CoreType: topology.RoutingCoreTypeSingbox, Enabled: true,
			Rules: []topology.RoutingRuleConfig{{Action: topology.RoutingActionDirect, Domains: []string{"example.com"}}},
		}},
		NodeRoutingProfiles: map[int64][]topology.NodeRoutingProfileBinding{
			relayNode.ID: {{NodeID: relayNode.ID, ProfileID: 50, Priority: 1}},
		},
	}
	_, err = drv.Render(core.RenderContext{State: relayState, NodeName: relayNode.Name, Registry: reg})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "relay/non-exit")

	// 6. Legacy route.geoip / route.geosite rejected in raw and template validation.
	for _, legacy := range []string{
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"geosite":{"path":"/tmp/geosite.db"}}}`,
		`{"inbounds":[{"type":"hysteria2","tag":"hy2","listen":"::","listen_port":443,"tls":{"enabled":true}}],"route":{"geoip":{"path":"/tmp/geoip.db"}}}`,
	} {
		require.Error(t, drv.ValidateWireConfig([]byte(legacy)))
		badNode := makeSingboxRoutingTestNode(t, 20, "sb-legacy-tmpl", "203.0.113.20", core.ConfigModeTemplate, legacy)
		valErr := drv.ValidateNode(core.NodeContextFromNode(badNode))
		require.ErrorIs(t, valErr, core.ErrInvalidTemplate)
		assert.NotErrorIs(t, valErr, core.ErrInvalidRawConfig)
	}
}
