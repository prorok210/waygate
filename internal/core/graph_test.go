package core_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/topology"
)

func TestCompileClusterTopologies(t *testing.T) {
	reg := driver.DefaultRegistry()
	ha1 := testHAProxyNode(1, "ha-edge-1", "192.0.2.10", "2001:db8::10", "10.250.0.1", `{"send_proxy_v2":true}`)
	ha2 := testHAProxyNode(2, "ha-mid-2", "198.51.100.20", "2001:db8::20", "10.250.0.2", `{"send_proxy_v2":true}`)
	xr1 := testXrayNode(t, 3, "xr-term-3", "203.0.113.30", "2001:db8::30", "10.250.0.3")
	xr2 := testXrayNode(t, 4, "xr-exit-4", "203.0.113.40", "2001:db8::40", "10.250.0.4")

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{ha1, ha2, xr1, xr2},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "single-xray", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: xr2.ID}},
			},
			{
				ID: 2, Name: "ha-to-xray", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyWG0},
				},
			},
			{
				ID: 3, Name: "ha-ha-xray", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: ha2.ID, TransitFamily: topology.TransitFamilyIPv6},
					{HopOrder: 2, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
			{
				ID: 4, Name: "ha-xray-xray", EntryPort: 9443, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha2.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyWG0},
					{HopOrder: 2, NodeID: xr2.ID, TransitFamily: topology.TransitFamilyIPv6, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
		},
	}

	compiled, err := core.CompileCluster(reg, state, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 4)

	assert.Equal(t, 0, compiled.Chains[0].TerminatingIdx)
	assert.Equal(t, xr2.ID, compiled.Chains[0].Hops[compiled.Chains[0].TerminatingIdx].NodeID)

	assert.Equal(t, 1, compiled.Chains[1].TerminatingIdx)
	assert.Equal(t, xr1.ID, compiled.Chains[1].Hops[compiled.Chains[1].TerminatingIdx].NodeID)

	assert.Equal(t, 2, compiled.Chains[2].TerminatingIdx)
	assert.Equal(t, xr1.ID, compiled.Chains[2].Hops[compiled.Chains[2].TerminatingIdx].NodeID)

	assert.Equal(t, 1, compiled.Chains[3].TerminatingIdx)
	assert.Equal(t, xr1.ID, compiled.Chains[3].Hops[compiled.Chains[3].TerminatingIdx].NodeID)

	ha1Edges := compiled.HAProxyEdgesByNodeID[ha1.ID]
	require.Len(t, ha1Edges, 2)
	assert.Equal(t, 443, ha1Edges[0].EntryPort)
	assert.Equal(t, "10.250.0.3", ha1Edges[0].TargetAddr)
	assert.Equal(t, 443, ha1Edges[0].TargetPort)
	assert.True(t, ha1Edges[0].DownstreamAcceptProxy)
	assert.Equal(t, 8443, ha1Edges[1].EntryPort)
	assert.Equal(t, "2001:db8::20", ha1Edges[1].TargetAddr)
	assert.Equal(t, 8443, ha1Edges[1].TargetPort)
	assert.Equal(t, "xr-term-3.example.com", ha1Edges[1].DownstreamSNI)

	ha2Edges := compiled.HAProxyEdgesByNodeID[ha2.ID]
	require.Len(t, ha2Edges, 2)
	assert.True(t, ha2Edges[0].UpstreamSendsProxyV2)
	assert.False(t, ha2Edges[1].UpstreamSendsProxyV2)

	// Reverse topological order: xr2 before xr1 before ha2 before ha1.
	ordered := core.TopologicalNodeOrder(state.Nodes, state.Chains)
	pos := make(map[int64]int, len(ordered))
	for i, n := range ordered {
		pos[n.ID] = i
	}
	assert.Less(t, pos[xr2.ID], pos[xr1.ID])
	assert.Less(t, pos[xr1.ID], pos[ha2.ID])
	assert.Less(t, pos[ha2.ID], pos[ha1.ID])
}

func TestCompileClusterFailClosedValidation(t *testing.T) {
	reg := driver.DefaultRegistry()
	ha1 := testHAProxyNode(1, "ha-1", "192.0.2.10", "", "10.250.0.1", "")
	ha2 := testHAProxyNode(2, "ha-2", "198.51.100.20", "", "10.250.0.2", "")
	xr1 := testXrayNode(t, 3, "xr-1", "203.0.113.30", "", "10.250.0.3")

	cases := []struct {
		name  string
		chain topology.ChainConfig
	}{
		{
			name: "single haproxy has no terminating hop",
			chain: topology.ChainConfig{
				ID: 1, Name: "bad-single-ha", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: ha1.ID}},
			},
		},
		{
			name: "haproxy -> haproxy has no terminating hop",
			chain: topology.ChainConfig{
				ID: 2, Name: "bad-ha-ha", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: ha2.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "haproxy as last hop after xray",
			chain: topology.ChainConfig{
				ID: 3, Name: "bad-xray-ha", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: xr1.ID},
					{HopOrder: 1, NodeID: ha1.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "gateway directly after haproxy",
			chain: topology.ChainConfig{
				ID: 4, Name: "bad-ha-gw", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 99, TransitFamily: topology.TransitFamilyAuto},
					{HopOrder: 2, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
		{
			name: "missing transit_uuid after terminating hop",
			chain: topology.ChainConfig{
				ID: 5, Name: "bad-missing-uuid", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: xr1.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 2, NodeID: ha2.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := core.CompileCluster(reg, topology.ClusterState{
				Nodes:  []topology.NodeConfig{ha1, ha2, xr1},
				Chains: []topology.ChainConfig{tc.chain},
			}, false)
			require.Error(t, err)
		})
	}
}

func TestCompileClusterCustomTerminatingDriver(t *testing.T) {
	reg := driver.DefaultRegistry()
	require.NoError(t, reg.Register(&stubDriver{
		spec: core.CoreSpec{
			Type:           "custom-term",
			DisplayName:    "Custom Term",
			ConfigFormat:   "json",
			TemplateFormat: "json",
			Capabilities: core.CoreCapabilities{
				SupportsClientTermination: true,
			},
		},
	}))

	ha1 := testHAProxyNode(1, "ha-1", "192.0.2.10", "", "", "")
	custom := topology.NodeConfig{
		ID:         2,
		Name:       "custom-2",
		PublicIPv4: "198.51.100.20",
		RealitySNI: "custom.example.com",
		CoreType:   "custom-term",
		Enabled:    true,
	}

	compiled, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{ha1, custom},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "ha-custom", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: ha1.ID},
					{HopOrder: 1, NodeID: custom.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
	}, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 1)
	assert.Equal(t, 1, compiled.Chains[0].TerminatingIdx)
	termNodeID := compiled.Chains[0].Hops[compiled.Chains[0].TerminatingIdx].NodeID
	assert.Equal(t, "custom-term", compiled.NodesByID[termNodeID].CoreType)
}

func TestCompileClusterCoreTypeNoneInventoryAndFailClosed(t *testing.T) {
	t.Parallel()

	reg := driver.DefaultRegistry()
	xrayNode := testXrayNode(t, 1, "exit-1", "198.51.100.10", "", "")
	noneNode := topology.NodeConfig{
		ID:         2,
		Name:       "unconfigured-1",
		PublicIPv4: "198.51.100.20",
		CoreType:   core.CoreTypeNone,
		Enabled:    true,
	}

	// 1. A core_type="none" node is valid in cluster inventory when not referenced by enabled chains.
	compiled, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayNode, noneNode},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "direct-exit", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: xrayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
	}, false)
	require.NoError(t, err)
	require.Len(t, compiled.Chains, 1)
	assert.Contains(t, compiled.NodesByID, noneNode.ID)
	assert.Equal(t, core.CoreTypeNone, compiled.NodesByID[noneNode.ID].CoreType)

	// 2. Enabled chain referencing core_type="none" node as hop 0 fails closed.
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayNode, noneNode},
		Chains: []topology.ChainConfig{
			{
				ID: 2, Name: "bad-entry", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: noneNode.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
		},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "core_type=none")

	// 3. Enabled chain referencing core_type="none" node as hop 1 fails closed.
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{xrayNode, noneNode},
		Chains: []topology.ChainConfig{
			{
				ID: 3, Name: "bad-exit", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: xrayNode.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: noneNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
		},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "core_type=none")

	// 4. Registering a driver for reserved type "none" is rejected.
	err = reg.Register(&stubDriver{spec: core.CoreSpec{Type: core.CoreTypeNone, DisplayName: "None", ConfigFormat: core.FormatJSON}})
	require.ErrorIs(t, err, core.ErrInvalidCoreDriver)
}

func TestCompileClusterSNIMuxEntryPortValidation(t *testing.T) {
	reg := driver.DefaultRegistry()

	muxNode := testXrayNode(t, 1, "xr-mux", "192.0.2.10", "2001:db8::10", "10.250.0.1")
	muxNode.ExitSNIMux = true
	muxNode.DirectPort = 8443

	// entry_port 0, 443, and dedicated 4443 are valid on behind_sni_mux=true Xray entry node.
	for _, port := range []int{0, 443, 4443} {
		compiled, err := core.CompileCluster(reg, topology.ClusterState{
			Nodes: []topology.NodeConfig{muxNode},
			Chains: []topology.ChainConfig{{
				ID: 1, Name: "c-valid", EntryPort: port, EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: muxNode.ID}},
			}},
		}, false)
		require.NoErrorf(t, err, "expected entry_port %d to be valid on behind_sni_mux node", port)
		require.Len(t, compiled.Chains, 1)
	}

	// entry_port == direct_port on behind_sni_mux=true Xray entry node is rejected fail-closed.
	_, err := core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{muxNode},
		Chains: []topology.ChainConfig{{
			ID: 2, Name: "c-collide", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: muxNode.ID}},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with direct_port (8443)")

	// CoreConfigJSON exit_sni_mux + custom direct_port override is also enforced.
	coreCfgNode := testXrayNode(t, 2, "xr-mux-cfg", "192.0.2.11", "", "10.250.0.2")
	coreCfgNode.ExitSNIMux = false
	coreCfgNode.CoreConfigJSON = `{"exit_sni_mux":true,"direct_port":9445}`
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{coreCfgNode},
		Chains: []topology.ChainConfig{{
			ID: 3, Name: "c-collide-cfg", EntryPort: 9445, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: coreCfgNode.ID}},
		}},
	}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "collides with direct_port (9445)")

	// Without behind_sni_mux, entry_port == direct_port is permitted.
	plainNode := testXrayNode(t, 3, "xr-plain", "192.0.2.12", "", "10.250.0.3")
	plainNode.ExitSNIMux = false
	plainNode.DirectPort = 8443
	_, err = core.CompileCluster(reg, topology.ClusterState{
		Nodes: []topology.NodeConfig{plainNode},
		Chains: []topology.ChainConfig{{
			ID: 4, Name: "c-plain-8443", EntryPort: 8443, EgressMode: topology.ChainModeDirect, Enabled: true,
			Hops: []topology.ChainHopConfig{{HopOrder: 0, NodeID: plainNode.ID}},
		}},
	}, false)
	require.NoError(t, err)
}
