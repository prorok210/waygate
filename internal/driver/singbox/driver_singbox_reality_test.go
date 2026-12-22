package singbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
	driversingbox "github.com/prorok210/waygate/internal/driver/singbox"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxCoreConfigNodeSyncAndClearing(t *testing.T) {
	base := topology.NodeConfig{
		ID:             1,
		Name:           "sb-node-1",
		CoreType:       core.CoreTypeSingbox,
		CoreConfigJSON: `{"log_level":"warn","transit_port":8444}`,
		RealityMode:    topology.RealityModeSelfSteal,
		RealitySNI:     "old.example.com",
		CoverTLSPort:   9443,
		Enabled:        true,
	}

	// Snapshot read (CoreConfigFromNode) populates REALITY fields from node.
	snapCfg, err := driversingbox.CoreConfigFromNode(base)
	require.NoError(t, err)
	assert.Equal(t, topology.RealityModeSelfSteal, snapCfg.RealityMode)
	assert.Equal(t, "old.example.com", snapCfg.RealitySNI)
	assert.Empty(t, snapCfg.RealityDest)
	assert.Equal(t, 9443, snapCfg.CoverTLSPort)

	// Omitted REALITY keys preserve existing node values (e.g., initial switch after keygen).
	omitRaw := `{"log_level":"info","transit_port":8444}`
	omitNode := base
	omitNode.CoreConfigJSON = omitRaw
	omitCfg, err := driversingbox.MergeSingboxCoreConfigFromNode(omitNode, omitRaw)
	require.NoError(t, err)
	assert.Equal(t, "old.example.com", omitCfg.RealitySNI)
	assert.Equal(t, 9443, omitCfg.CoverTLSPort)

	// Explicit empty reality_sni and zero cover_tls_port clear fields cleanly.
	clearRaw := `{"reality_mode":"self_steal","reality_sni":"","cover_tls_port":0}`
	clearNode := base
	clearNode.CoreConfigJSON = clearRaw
	clearCfg, err := driversingbox.MergeSingboxCoreConfigFromNode(clearNode, clearRaw)
	require.NoError(t, err)
	require.NoError(t, driversingbox.ApplySingboxCoreConfigToNode(clearCfg, &clearNode))
	assert.Equal(t, topology.RealityModeSelfSteal, clearNode.RealityMode)
	assert.Empty(t, clearNode.RealitySNI)
	assert.Equal(t, 0, clearNode.CoverTLSPort)
	assert.NotContains(t, clearNode.CoreConfigJSON, `"reality_sni"`)
	assert.NotContains(t, clearNode.CoreConfigJSON, `"cover_tls_port"`)

	// Switching self_steal -> external sets reality_dest and clears cover_tls_port.
	extRaw := `{"reality_mode":"external","reality_sni":"cdn.example.com","reality_dest":"cdn.example.com:443"}`
	extNode := base
	extNode.CoreConfigJSON = extRaw
	extCfg, err := driversingbox.MergeSingboxCoreConfigFromNode(extNode, extRaw)
	require.NoError(t, err)
	require.NoError(t, driversingbox.ApplySingboxCoreConfigToNode(extCfg, &extNode))
	assert.Equal(t, topology.RealityModeExternal, extNode.RealityMode)
	assert.Equal(t, "cdn.example.com", extNode.RealitySNI)
	assert.Equal(t, "cdn.example.com:443", extNode.RealityDest)
	assert.Equal(t, 0, extNode.CoverTLSPort)

	// Switching external -> self_steal clears reality_dest and applies new cover_tls_port.
	backRaw := `{"reality_mode":"self_steal","reality_sni":"self.example.com","cover_tls_port":9555}`
	backNode := extNode
	backNode.CoreConfigJSON = backRaw
	backCfg, err := driversingbox.MergeSingboxCoreConfigFromNode(backNode, backRaw)
	require.NoError(t, err)
	require.NoError(t, driversingbox.ApplySingboxCoreConfigToNode(backCfg, &backNode))
	assert.Equal(t, topology.RealityModeSelfSteal, backNode.RealityMode)
	assert.Equal(t, "self.example.com", backNode.RealitySNI)
	assert.Empty(t, backNode.RealityDest)
	assert.Equal(t, 9555, backNode.CoverTLSPort)

	// prepareSingboxRenderState syncs CoreTypeSingbox node REALITY fields.
	_, targetNC, err := driversingbox.PrepareSingboxRenderStateForTest(core.RenderContext{
		State:    topology.ClusterState{Nodes: []topology.NodeConfig{base}},
		NodeName: base.Name,
	})
	require.NoError(t, err)
	assert.Contains(t, targetNC.Node.CoreConfigJSON, `"reality_sni":"old.example.com"`)
	assert.Contains(t, targetNC.Node.CoreConfigJSON, `"cover_tls_port":9443`)
}
