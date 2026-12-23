package driver_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/topology"
)

func TestDefaultRegistryAndDriverInterfaces(t *testing.T) {
	t.Parallel()

	reg := driver.DefaultRegistry()
	specs := reg.List()
	require.Len(t, specs, 3)

	// Verify honest sing-box reload capability matching pending.go & agent SingboxManager.
	sbDrv, err := reg.Resolve(core.CoreTypeSingbox)
	require.NoError(t, err)
	assert.False(t, sbDrv.Spec().Capabilities.SupportsGracefulReload)

	// Verify all three drivers implement ConfigRedactor and ExpectedInboundTagsProvider.
	for _, ct := range []string{core.CoreTypeXray, core.CoreTypeSingbox, core.CoreTypeHAProxy} {
		drv, rErr := reg.Resolve(ct)
		require.NoError(t, rErr)
		_, okRedactor := drv.(core.ConfigRedactor)
		assert.True(t, okRedactor, "driver %s must implement core.ConfigRedactor", ct)
		_, okTags := drv.(core.ExpectedInboundTagsProvider)
		assert.True(t, okTags, "driver %s must implement core.ExpectedInboundTagsProvider", ct)
	}
}

func TestSinglePassCompiledRenderParity(t *testing.T) {
	t.Parallel()

	kpXray, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	kpSB, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)

	state := topology.ClusterState{
		Nodes: []topology.NodeConfig{
			{
				ID:                1,
				Name:              "xr-entry",
				Enabled:           true,
				CoreType:          core.CoreTypeXray,
				PublicIPv4:        "198.51.100.10",
				RealityMode:       topology.RealityModeExternal,
				RealitySNI:        "xr.example.com",
				RealityDest:       "www.example.com:443",
				RealityPrivateKey: kpXray.PrivateKey,
				RealityPublicKey:  kpXray.PublicKey,
				RealityShortID:    "a1b2c3d4",
			},
			{
				ID:                2,
				Name:              "sb-exit",
				Enabled:           true,
				CoreType:          core.CoreTypeSingbox,
				PublicIPv4:        "198.51.100.20",
				RealityMode:       topology.RealityModeExternal,
				RealitySNI:        "sb.example.com",
				RealityDest:       "www.example.com:443",
				RealityPrivateKey: kpSB.PrivateKey,
				RealityPublicKey:  kpSB.PublicKey,
				RealityShortID:    "e5f6a7b8",
				CoreConfigJSON:    `{"client_inbounds":[{"tag":"vless-main","protocol":"vless","port":443,"transport":"vision","security_mode":"reality","reality_mode":"external","reality_sni":"sb.example.com","reality_dest":"www.example.com:443"}]}`,
			},
		},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "xray-to-singbox",
				Enabled:    true,
				EgressMode: topology.ChainModeDirect,
				EntryPort:  443,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
			{
				ID:         2,
				Name:       "singbox-direct",
				Enabled:    true,
				EgressMode: topology.ChainModeDirect,
				EntryPort:  443,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 2},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice@example.com", SubToken: "tok-a", Status: topology.UserStatusActive, Enabled: true, ChainID: 1, ClientUUID: "22222222-2222-4222-8222-222222222222"},
			{XrayEmail: "bob@example.com", SubToken: "tok-b", Status: topology.UserStatusActive, Enabled: true, ChainID: 2, ClientUUID: "33333333-3333-4333-8333-333333333333"},
		},
	}

	reg := driver.DefaultRegistry()
	// Sync node configs once into ClusterState (as ClusterSyncer does before CompileCluster).
	for i := range state.Nodes {
		require.NoError(t, core.SyncNodeConfig(reg, &state.Nodes[i]))
	}
	compiled, err := core.CompileCluster(reg, state, true)
	require.NoError(t, err)

	// Xray render parity + ExpectedInboundTags + RedactCoreConfig.
	xrDrv, err := reg.Resolve(core.CoreTypeXray)
	require.NoError(t, err)
	xrFresh, err := xrDrv.Render(core.RenderContext{State: state, NodeName: "xr-entry", Registry: reg})
	require.NoError(t, err)
	xrCompiled, err := xrDrv.Render(core.RenderContext{State: state, NodeName: "xr-entry", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	assert.Equal(t, xrFresh.WireConfig, xrCompiled.WireConfig)
	assert.Equal(t, xrFresh.FullHash, xrCompiled.FullHash)
	assert.Equal(t, xrFresh.StructuralHash, xrCompiled.StructuralHash)

	tags, err := core.ExpectedInboundTags(reg, core.CoreTypeXray, xrCompiled.WireConfig)
	require.NoError(t, err)
	assert.NotEmpty(t, tags)
	assert.NotContains(t, tags, "api")

	redactedXR, err := core.RedactCoreConfig(reg, core.CoreTypeXray, xrCompiled.WireConfig)
	require.NoError(t, err)
	assert.NotContains(t, string(redactedXR), kpXray.PrivateKey)

	// sing-box render parity + RedactCoreConfig.
	sbDrv, err := reg.Resolve(core.CoreTypeSingbox)
	require.NoError(t, err)
	sbFresh, err := sbDrv.Render(core.RenderContext{State: state, NodeName: "sb-exit", Registry: reg})
	require.NoError(t, err)
	sbCompiled, err := sbDrv.Render(core.RenderContext{State: state, NodeName: "sb-exit", Compiled: compiled, Registry: reg})
	require.NoError(t, err)
	assert.Equal(t, sbFresh.WireConfig, sbCompiled.WireConfig)
	assert.Equal(t, sbFresh.FullHash, sbCompiled.FullHash)

	redactedSB, err := core.RedactCoreConfig(reg, core.CoreTypeSingbox, sbCompiled.WireConfig)
	require.NoError(t, err)
	assert.NotContains(t, string(redactedSB), kpSB.PrivateKey)
}
