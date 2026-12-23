package core_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestCompileClusterFallbackTransitInboundValidation(t *testing.T) {
	t.Parallel()

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-fb-entry", CoreType: core.CoreTypeSingbox, Enabled: true,
		PublicIPv4: "192.0.2.11", PublicIPv6: "2001:db8::11",
		RealityMode: topology.RealityModeExternal, RealitySNI: "sb.example.com", RealityDest: "sb.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
	}
	xrayExit := topology.NodeConfig{
		ID: 2, Name: "xray-fb-exit", CoreType: core.CoreTypeXray, Enabled: true,
		PublicIPv4: "198.51.100.22", PublicIPv6: "2001:db8::22", PublicDomain: "exit.example.com",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "xhttp",
			"transit_inbounds": [
				{"tag":"sb-grpc","port":8445,"transport":"grpc","security_mode":"reality"},
				{"tag":"ws-cdn","port":8446,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443},
				{"tag":"alt-xhttp","port":8447,"transport":"xhttp","security_mode":"reality"},
				{"tag":"off-ws","port":8448,"transport":"ws","security_mode":"reality","enabled":false}
			]
		}`,
	}
	xrayEntry := topology.NodeConfig{
		ID: 3, Name: "xray-fb-entry", CoreType: core.CoreTypeXray, Enabled: true,
		PublicIPv4: "203.0.113.33", PublicIPv6: "2001:db8::33",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: kp.PrivateKey, RealityPublicKey: kp.PublicKey, RealityShortID: kp.ShortID,
	}

	reg := driver.DefaultRegistry()

	// Valid sing-box -> xray: auto primary resolves to sb-grpc, fallback is ws-cdn.
	compiled, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit},
		Chains: []topology.ChainConfig{{
			ID: 1, Name: "sb-fb-ok", Enabled: true, EgressMode: topology.ChainModeDirect,
			Hops: []topology.ChainHopConfig{
				{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: sbEntry.ID},
				{
					HopOrder:                  1,
					Kind:                      topology.ChainHopKindNode,
					NodeID:                    xrayExit.ID,
					TransitFamily:             topology.TransitFamilyIPv4,
					FallbackTransitInboundTag: "ws-cdn",
					TransitUUID:               "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
				},
			},
		}},
	}, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 1)
	primaryTin, ok := compiled.Chains[0].ResolvedTransitInbound(1)
	require.True(t, ok)
	fbTin, ok := compiled.Chains[0].ResolvedFallbackTransitInbound(1)
	require.True(t, ok)
	assert.Equal(t, "sb-grpc", primaryTin.Tag)
	assert.Equal(t, "ws-cdn", fbTin.Tag)

	// Invalid cases fail closed.
	cases := []struct {
		name  string
		src   topology.NodeConfig
		fbTag string
		pri   string
		want  string
	}{
		{"auto collision with fallback", sbEntry, "sb-grpc", "", "must differ"},
		{"explicit same tag", xrayEntry, "ws-cdn", "ws-cdn", "must differ"},
		{"unknown fallback", xrayEntry, "missing-tag", "", "unknown fallback_transit_inbound_tag"},
		{"disabled fallback", xrayEntry, "off-ws", "", "disabled fallback_transit_inbound_tag"},
		{"incompatible cross-core fallback", sbEntry, "alt-xhttp", "sb-grpc", "requires transit_transport vision, ws, or grpc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := core.CompileCluster(reg, topology.ClusterState{
				Nodes: []topology.NodeConfig{tc.src, xrayExit},
				Chains: []topology.ChainConfig{{
					ID: 10, Name: "bad-fb", Enabled: true, EgressMode: topology.ChainModeDirect,
					Hops: []topology.ChainHopConfig{
						{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: tc.src.ID},
						{
							HopOrder:                  1,
							Kind:                      topology.ChainHopKindNode,
							NodeID:                    xrayExit.ID,
							TransitFamily:             topology.TransitFamilyIPv4,
							TransitInboundTag:         tc.pri,
							FallbackTransitInboundTag: tc.fbTag,
							TransitUUID:               "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
						},
					},
				}},
			}, false)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestSingboxDriverRenderFallbackTransitInboundURLTestAndDedup(t *testing.T) {
	t.Parallel()

	drv := driversingbox.NewSingboxDriver()
	priv1, pub1 := testSingboxKeys(t)
	priv2, pub2 := testSingboxKeys(t)

	sbEntry := topology.NodeConfig{
		ID: 1, Name: "sb-entry-fb", Enabled: true, CoreType: core.CoreTypeSingbox,
		PublicIPv4: "192.0.2.10", PublicIPv6: "2001:db8::10",
		RealityMode: topology.RealityModeExternal, RealitySNI: "entry.example.com", RealityDest: "entry.example.com:443",
		RealityPrivateKey: priv1, RealityPublicKey: pub1, RealityShortID: "1122aabb",
		CoreConfigJSON: `{"client_inbounds":[
			{"tag":"anytls-in","protocol":"anytls","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
			{"tag":"hy2-in","protocol":"hysteria2","port":443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"},
			{"tag":"tuic-in","protocol":"tuic","port":8443,"tls_cert_file":"/etc/ssl/c.pem","tls_key_file":"/etc/ssl/k.key","tls_sni":"entry.example.com"}
		]}`,
	}
	xrayExit := topology.NodeConfig{
		ID: 2, Name: "xray-exit-fb", Enabled: true, CoreType: core.CoreTypeXray,
		PublicIPv4: "198.51.100.20", PublicIPv6: "2001:db8::20", PublicDomain: "exit.example.com",
		RealityMode: topology.RealityModeExternal, RealitySNI: "exit.example.com", RealityDest: "exit.example.com:443",
		RealityPrivateKey: priv2, RealityPublicKey: pub2, RealityShortID: "3344ccdd",
		CoreConfigJSON: `{
			"transit_port": 8444,
			"transit_transport": "grpc",
			"transit_inbounds": [
				{"tag":"ws-cdn","port":8445,"transport":"ws","security_mode":"none","cdn_host":"cdn.example.com","cdn_port":443},
				{"tag":"vis-alt","port":8446,"transport":"vision","security_mode":"reality"}
			]
		}`,
	}

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{sbEntry, xrayExit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "c1-ws-fb", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "anytls-in",
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, FallbackTransitInboundTag: "ws-cdn", TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
			{
				ID: 2, Name: "c2-ws-fb-dup", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "hy2-in",
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, FallbackTransitInboundTag: "ws-cdn", TransitUUID: "22222222-2222-4222-8222-222222222222"},
				},
			},
			{
				ID: 3, Name: "c3-vis-fb-distinct", Enabled: true, EgressMode: topology.ChainModeDirect, ClientInboundTag: "tuic-in",
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, FallbackTransitInboundTag: "vis-alt", TransitUUID: "33333333-3333-4333-8333-333333333333"},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{ChainID: 1, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 2, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
			{ChainID: 3, ClientUUID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", XrayEmail: "alice@example.com", Status: topology.UserStatusActive, Enabled: true},
		},
	}

	res, err := drv.Render(core.RenderContext{State: state, NodeName: sbEntry.Name, Registry: driver.DefaultRegistry()})
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(res.WireConfig, &doc))
	var urltests []map[string]any
	for _, ob := range sliceOfMaps(doc["outbounds"]) {
		if strVal(ob["type"]) == "urltest" {
			urltests = append(urltests, ob)
		}
	}
	// Chains 1 and 2 deduplicate to one urltest; chain 3 has a distinct fallback inbound so it gets its own.
	require.Len(t, urltests, 2)
	for _, ut := range urltests {
		assert.Equal(t, "60s", ut["interval"])
		assert.Equal(t, 100, intVal(ut["tolerance"]))
		assert.Equal(t, false, ut["interrupt_exist_connections"])
		outs, ok := ut["outbounds"].([]any)
		require.True(t, ok)
		assert.Len(t, outs, 2)
	}
}
