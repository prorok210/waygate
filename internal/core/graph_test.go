package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/xray"
)

func testHAProxyNode(id int64, name, ipv4, ipv6, wgip, coreJSON string) xray.NodeConfig {
	return xray.NodeConfig{
		ID:             id,
		Name:           name,
		PublicIPv4:     ipv4,
		PublicIPv6:     ipv6,
		WGIP:           wgip,
		CoreType:       CoreTypeHAProxy,
		CoreConfigJSON: coreJSON,
		Enabled:        true,
	}
}

func testXrayNode(t *testing.T, id int64, name, ipv4, ipv6, wgip string) xray.NodeConfig {
	t.Helper()
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	return xray.NodeConfig{
		ID:                id,
		Name:              name,
		PublicIPv4:        ipv4,
		PublicIPv6:        ipv6,
		WGIP:              wgip,
		CoreType:          CoreTypeXray,
		RealityMode:       xray.RealityModeSelfSteal,
		RealitySNI:        name + ".example.com",
		CoverTLSPort:      9443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: kp.PrivateKey,
		RealityPublicKey:  kp.PublicKey,
		RealityShortID:    kp.ShortID,
		Enabled:           true,
	}
}

func TestResolveChainGraphTopologies(t *testing.T) {
	reg := DefaultRegistry()
	ha1 := testHAProxyNode(1, "ha-edge-1", "192.0.2.10", "2001:db8::10", "10.250.0.1", `{"send_proxy_v2":true}`)
	ha2 := testHAProxyNode(2, "ha-mid-2", "198.51.100.20", "2001:db8::20", "10.250.0.2", `{"send_proxy_v2":true}`)
	xr1 := testXrayNode(t, 3, "xr-term-3", "203.0.113.30", "2001:db8::30", "10.250.0.3")
	xr2 := testXrayNode(t, 4, "xr-exit-4", "203.0.113.40", "2001:db8::40", "10.250.0.4")

	state := xray.ClusterState{
		Nodes: []xray.NodeConfig{ha1, ha2, xr1, xr2},
		Chains: []xray.ChainConfig{
			{
				ID: 1, Name: "single-xray", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: xr2.ID}},
			},
			{
				ID: 2, Name: "ha-to-xray", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID, TransitFamily: xray.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: xray.TransitFamilyWG0},
				},
			},
			{
				ID: 3, Name: "ha-ha-xray", EntryPort: 8443, EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID, TransitFamily: xray.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: ha2.ID, TransitFamily: xray.TransitFamilyIPv6},
					{HopOrder: 2, NodeID: xr1.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
			{
				ID: 4, Name: "ha-xray-xray", EntryPort: 9443, EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha2.ID, TransitFamily: xray.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: xray.TransitFamilyWG0},
					{HopOrder: 2, NodeID: xr2.ID, TransitFamily: xray.TransitFamilyIPv6, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
		},
	}

	graph, err := ResolveChainGraph(reg, state)
	require.NoError(t, err)
	require.Len(t, graph.Chains, 4)

	assert.Equal(t, 0, graph.Chains[0].TerminatingHopIdx)
	assert.Equal(t, xr2.ID, graph.Chains[0].TerminatingNode.Node.ID)

	assert.Equal(t, 1, graph.Chains[1].TerminatingHopIdx)
	assert.Equal(t, xr1.ID, graph.Chains[1].TerminatingNode.Node.ID)

	assert.Equal(t, 2, graph.Chains[2].TerminatingHopIdx)
	assert.Equal(t, xr1.ID, graph.Chains[2].TerminatingNode.Node.ID)

	assert.Equal(t, 1, graph.Chains[3].TerminatingHopIdx)
	assert.Equal(t, xr1.ID, graph.Chains[3].TerminatingNode.Node.ID)

	ha1Edges := graph.HAProxyEdgesByNodeID[ha1.ID]
	require.Len(t, ha1Edges, 2)
	assert.Equal(t, 443, ha1Edges[0].EntryPort)
	assert.Equal(t, "10.250.0.3", ha1Edges[0].TargetAddr)
	assert.Equal(t, 443, ha1Edges[0].TargetPort)
	assert.True(t, ha1Edges[0].DownstreamAcceptProxy)
	assert.Equal(t, 8443, ha1Edges[1].EntryPort)
	assert.Equal(t, "2001:db8::20", ha1Edges[1].TargetAddr)
	assert.Equal(t, 8443, ha1Edges[1].TargetPort)
	assert.Equal(t, "xr-term-3.example.com", ha1Edges[1].DownstreamSNI)

	ha2Edges := graph.HAProxyEdgesByNodeID[ha2.ID]
	require.Len(t, ha2Edges, 2)
	assert.True(t, ha2Edges[0].UpstreamSendsProxyV2)
	assert.False(t, ha2Edges[1].UpstreamSendsProxyV2)

	// Reverse topological order: xr2 before xr1 before ha2 before ha1.
	ordered := TopologicalNodeOrder(state.Nodes, state.Chains)
	pos := make(map[int64]int, len(ordered))
	for i, n := range ordered {
		pos[n.ID] = i
	}
	assert.Less(t, pos[xr2.ID], pos[xr1.ID])
	assert.Less(t, pos[xr1.ID], pos[ha2.ID])
	assert.Less(t, pos[ha2.ID], pos[ha1.ID])
}

func TestResolveChainGraphFailClosedValidation(t *testing.T) {
	reg := DefaultRegistry()
	ha1 := testHAProxyNode(1, "ha-1", "192.0.2.10", "", "10.250.0.1", "")
	ha2 := testHAProxyNode(2, "ha-2", "198.51.100.20", "", "10.250.0.2", "")
	xr1 := testXrayNode(t, 3, "xr-1", "203.0.113.30", "", "10.250.0.3")

	cases := []struct {
		name  string
		chain xray.ChainConfig
	}{
		{
			name: "single haproxy has no terminating hop",
			chain: xray.ChainConfig{
				ID: 1, Name: "bad-single-ha", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: ha1.ID}},
			},
		},
		{
			name: "haproxy -> haproxy has no terminating hop",
			chain: xray.ChainConfig{
				ID: 2, Name: "bad-ha-ha", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: ha2.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "haproxy as last hop after xray",
			chain: xray.ChainConfig{
				ID: 3, Name: "bad-xray-ha", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: xr1.ID},
					{HopOrder: 1, NodeID: ha1.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "gateway directly after haproxy",
			chain: xray.ChainConfig{
				ID: 4, Name: "bad-ha-gw", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, Kind: xray.ChainHopKindGateway, GatewayID: 99, TransitFamily: xray.TransitFamilyAuto},
					{HopOrder: 2, NodeID: xr1.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "missing transit_uuid after terminating hop",
			chain: xray.ChainConfig{
				ID: 5, Name: "bad-missing-uuid", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: xray.TransitFamilyIPv4},
					{HopOrder: 2, NodeID: ha2.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveChainGraph(reg, xray.ClusterState{
				Nodes:  []xray.NodeConfig{ha1, ha2, xr1},
				Chains: []xray.ChainConfig{tc.chain},
			})
			require.Error(t, err)
		})
	}
}

func TestResolveChainGraphCustomTerminatingDriver(t *testing.T) {
	reg := DefaultRegistry()
	require.NoError(t, reg.Register(&stubDriver{
		spec: CoreSpec{
			Type:           "custom-term",
			DisplayName:    "Custom Term",
			ConfigFormat:   "json",
			TemplateFormat: "json",
			Capabilities: CoreCapabilities{
				SupportsClientTermination: true,
			},
		},
	}))

	ha1 := testHAProxyNode(1, "ha-1", "192.0.2.10", "", "", "")
	custom := xray.NodeConfig{
		ID:         2,
		Name:       "custom-2",
		PublicIPv4: "198.51.100.20",
		RealitySNI: "custom.example.com",
		CoreType:   "custom-term",
		Enabled:    true,
	}

	graph, err := ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{ha1, custom},
		Chains: []xray.ChainConfig{
			{
				ID: 1, Name: "ha-custom", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: custom.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
	})
	require.NoError(t, err)
	require.Len(t, graph.Chains, 1)
	assert.Equal(t, 1, graph.Chains[0].TerminatingHopIdx)
	assert.Equal(t, "custom-term", graph.Chains[0].TerminatingNode.EffectiveCoreType())
}

func TestResolveChainGraphCoreTypeNoneInventoryAndFailClosed(t *testing.T) {
	t.Parallel()

	reg := DefaultRegistry()
	xrayNode := testXrayNode(t, 1, "exit-1", "198.51.100.10", "", "")
	noneNode := xray.NodeConfig{
		ID:         2,
		Name:       "unconfigured-1",
		PublicIPv4: "198.51.100.20",
		CoreType:   CoreTypeNone,
		Enabled:    true,
	}

	// 1. A core_type="none" node is valid in cluster inventory when not referenced by enabled chains.
	graph, err := ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{xrayNode, noneNode},
		Chains: []xray.ChainConfig{
			{
				ID: 1, Name: "direct-exit", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: xrayNode.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
	})
	require.NoError(t, err)
	require.Len(t, graph.Chains, 1)
	assert.Contains(t, graph.NodesByID, noneNode.ID)
	assert.Equal(t, CoreTypeNone, graph.NodesByID[noneNode.ID].EffectiveCoreType())

	// 2. Enabled chain referencing core_type="none" node as hop 0 fails closed.
	_, err = ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{xrayNode, noneNode},
		Chains: []xray.ChainConfig{
			{
				ID: 2, Name: "bad-entry", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: noneNode.ID, TransitFamily: xray.TransitFamilyIPv4},
				},
			},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "core_type=none")

	// 3. Enabled chain referencing core_type="none" node as hop 1 fails closed.
	_, err = ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{xrayNode, noneNode},
		Chains: []xray.ChainConfig{
			{
				ID: 3, Name: "bad-exit", EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{
					{HopOrder: 0, NodeID: xrayNode.ID, TransitFamily: xray.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: noneNode.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "core_type=none")

	// 4. Registering a driver for reserved type "none" is rejected.
	err = reg.Register(&stubDriver{spec: CoreSpec{Type: CoreTypeNone, DisplayName: "None", ConfigFormat: FormatJSON}})
	require.ErrorIs(t, err, ErrInvalidCoreDriver)
}

func TestResolveChainGraphSNIMuxEntryPortValidation(t *testing.T) {
	reg := DefaultRegistry()

	muxNode := testXrayNode(t, 1, "xr-mux", "192.0.2.10", "2001:db8::10", "10.250.0.1")
	muxNode.ExitSNIMux = true
	muxNode.DirectPort = 8443

	// entry_port 0, 443, and dedicated 4443 are valid on behind_sni_mux=true Xray entry node.
	for _, port := range []int{0, 443, 4443} {
		graph, err := ResolveChainGraph(reg, xray.ClusterState{
			Nodes: []xray.NodeConfig{muxNode},
			Chains: []xray.ChainConfig{{
				ID: 1, Name: "c-valid", EntryPort: port, EgressMode: xray.ChainModeDirect, Enabled: true,
				Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: muxNode.ID}},
			}},
		})
		require.NoErrorf(t, err, "expected entry_port %d to be valid on behind_sni_mux node", port)
		require.Len(t, graph.Chains, 1)
	}

	// entry_port == direct_port on behind_sni_mux=true Xray entry node is rejected fail-closed.
	_, err := ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{muxNode},
		Chains: []xray.ChainConfig{{
			ID: 2, Name: "c-collide", EntryPort: 8443, EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: muxNode.ID}},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with direct_port (8443)")

	// CoreConfigJSON exit_sni_mux + custom direct_port override is also enforced.
	coreCfgNode := testXrayNode(t, 2, "xr-mux-cfg", "192.0.2.11", "", "10.250.0.2")
	coreCfgNode.ExitSNIMux = false
	coreCfgNode.CoreConfigJSON = `{"exit_sni_mux":true,"direct_port":9445}`
	_, err = ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{coreCfgNode},
		Chains: []xray.ChainConfig{{
			ID: 3, Name: "c-collide-cfg", EntryPort: 9445, EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: coreCfgNode.ID}},
		}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with direct_port (9445)")

	// Without behind_sni_mux, entry_port == direct_port is permitted.
	plainNode := testXrayNode(t, 3, "xr-plain", "192.0.2.12", "", "10.250.0.3")
	plainNode.ExitSNIMux = false
	plainNode.DirectPort = 8443
	_, err = ResolveChainGraph(reg, xray.ClusterState{
		Nodes: []xray.NodeConfig{plainNode},
		Chains: []xray.ChainConfig{{
			ID: 4, Name: "c-plain-8443", EntryPort: 8443, EgressMode: xray.ChainModeDirect, Enabled: true,
			Hops: []xray.ChainHopConfig{{HopOrder: 0, NodeID: plainNode.ID}},
		}},
	})
	require.NoError(t, err)
}
