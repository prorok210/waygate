package singbox_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxDriverRenderURLTestDefaultsOverridesAndDedup(t *testing.T) {
	drv := driversingbox.NewSingboxDriver()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)

	mkCluster := func(entryCoreJSON string) topology.ClusterState {
		sbEntry := topology.NodeConfig{
			ID: 1, Name: "sb-entry", Enabled: true, CoreType: core.CoreTypeSingbox,
			PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10", WGIP: "10.250.0.1",
			RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
			RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
			CoreConfigJSON: entryCoreJSON,
		}
		sbExit := topology.NodeConfig{
			ID: 2, Name: "sb-exit", Enabled: true, CoreType: core.CoreTypeSingbox,
			PublicIPv4: "198.51.100.20", PublicIPv6: "2001:db8::20", WGIP: "10.250.0.2",
			RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
			RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
		}
		return topology.ClusterState{
			Nodes: []topology.NodeConfig{sbEntry, sbExit},
			Chains: []topology.ChainConfig{
				{
					ID: 1, Name: "anytls-v6p", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-in",
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
						{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "11111111-1111-4111-8111-111111111111"},
					},
				},
				{
					ID: 2, Name: "hy2-v6p", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
						{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "22222222-2222-4222-8222-222222222222"},
					},
				},
			},
			Bindings: []topology.SubscriptionBinding{
				{ChainID: 1, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
				{ChainID: 2, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			},
		}
	}

	defaultCfg := `{"client_inbounds":[
		{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}
	]}`
	resDefault, err := drv.Render(core.RenderContext{State: mkCluster(defaultCfg), NodeName: "sb-entry"})
	require.NoError(t, err)

	var docDefault map[string]any
	require.NoError(t, json.Unmarshal(resDefault.WireConfig, &docDefault))
	var urltests []map[string]any
	var nextHops []map[string]any
	for _, ob := range sliceOfMaps(docDefault["outbounds"]) {
		switch strVal(ob["type"]) {
		case "urltest":
			urltests = append(urltests, ob)
		case "vless":
			nextHops = append(nextHops, ob)
		}
	}
	require.Len(t, urltests, 1, "two chains sharing target/inbound/family/egress must reuse one urltest")
	require.Len(t, nextHops, 2)
	assert.Equal(t, topology.DefaultObservatoryProbeURL, urltests[0]["url"])
	assert.Equal(t, "60s", urltests[0]["interval"])
	assert.Equal(t, 100, intVal(urltests[0]["tolerance"]))
	assert.Equal(t, false, urltests[0]["interrupt_exist_connections"])
	assert.Equal(t, []any{nextHops[0]["tag"], nextHops[1]["tag"]}, urltests[0]["outbounds"])
	assert.Equal(t, "2001:db8::20", nextHops[0]["server"])
	assert.Equal(t, "198.51.100.20", nextHops[1]["server"])

	// Both inbound routing rules point to the single deduplicated urltest balancer
	// (each inbound emits a per-user auth_user rule for clash_api attribution plus a catch-all rule).
	balTag := strVal(urltests[0]["tag"])
	rules := sliceOfMaps(mapVal(docDefault["route"])["rules"])
	var routedToBal, catchAllToBal, perUserToBal int
	for _, r := range rules {
		if strVal(r["outbound"]) == balTag {
			routedToBal++
			if _, hasAuth := r["auth_user"]; hasAuth {
				perUserToBal++
			} else {
				catchAllToBal++
			}
		}
	}
	assert.Equal(t, 2, catchAllToBal)
	assert.Equal(t, 2, perUserToBal)
	assert.Equal(t, 4, routedToBal)

	// Custom urltest_interval and urltest_tolerance overrides propagate to rendered urltest.
	overrideCfg := `{"urltest_interval":"120s","urltest_tolerance":80,"client_inbounds":[
		{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
		{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}
	]}`
	norm, err := drv.NormalizeCoreConfig(overrideCfg)
	require.NoError(t, err)
	assert.Contains(t, norm, `"urltest_interval":"120s"`)
	assert.Contains(t, norm, `"urltest_tolerance":80`)

	resOverride, err := drv.Render(core.RenderContext{State: mkCluster(overrideCfg), NodeName: "sb-entry"})
	require.NoError(t, err)
	var docOverride map[string]any
	require.NoError(t, json.Unmarshal(resOverride.WireConfig, &docOverride))
	var overrideURLTest map[string]any
	for _, ob := range sliceOfMaps(docOverride["outbounds"]) {
		if strVal(ob["type"]) == "urltest" {
			overrideURLTest = ob
		}
	}
	require.NotNil(t, overrideURLTest)
	assert.Equal(t, "120s", overrideURLTest["interval"])
	assert.Equal(t, 80, intVal(overrideURLTest["tolerance"]))
	assert.Equal(t, false, overrideURLTest["interrupt_exist_connections"])
}
