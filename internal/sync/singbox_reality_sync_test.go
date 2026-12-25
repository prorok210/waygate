package sync

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestSingboxNodeRealityFieldsSnapshotPreviewValidateAndPersist(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, box := openSyncTLSTestStore(t)

	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	node := &store.Node{
		Name:             "sb-reality-sync",
		ConnectionMode:   store.NodeConnectionModeDirect,
		AgentAddr:        "192.0.2.50:9223",
		PublicIPv4:       "192.0.2.50",
		PublicDomain:     "sb-reality.example.com",
		CoreType:         core.CoreTypeSingbox,
		CoreConfigJSON:   `{"log_level":"warn","transit_port":8444}`,
		ConfigMode:       core.ConfigModeManaged,
		RealityMode:      topology.RealityModeSelfSteal,
		RealitySNI:       "init.example.com",
		CoverTLSPort:     9443,
		RealityPublicKey: kp.PublicKey,
		RealityShortID:   kp.ShortID,
		DirectPort:       8443,
		TransitPort:      8444,
		Enabled:          true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	fakeAgent := &fakeCoreAgentClient{coreType: core.CoreTypeSingbox, running: true, validateValid: true}
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         s,
		Box:           box,
		ClientFactory: singleFakeFactory{agent: fakeAgent},
	})
	require.NoError(t, err)

	// 1. GetNodeConfig snapshot populates node-level REALITY fields from store.Node.
	snap, err := syncer.GetNodeConfig(ctx, node.ID, false)
	require.NoError(t, err)
	var snapCfg map[string]any
	require.NoError(t, json.Unmarshal(snap.CoreConfig, &snapCfg))
	assert.Equal(t, topology.RealityModeSelfSteal, snapCfg["reality_mode"])
	assert.Equal(t, "init.example.com", snapCfg["reality_sni"])
	assert.EqualValues(t, 9443, snapCfg["cover_tls_port"])

	// 2. Preview & Validate reject colliding cover_tls_port.
	badRaw := json.RawMessage(`{"transit_port":8444,"reality_mode":"self_steal","cover_tls_port":8444}`)
	valRes, err := syncer.ValidateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &badRaw})
	require.NoError(t, err)
	assert.False(t, valRes.Valid)
	require.NotEmpty(t, valRes.Errors)
	assert.Contains(t, valRes.Errors[0], "cover_tls_port")

	// 3. UpdateNodeConfig persists self_steal reality_sni and cover_tls_port to PostgreSQL.
	selfRaw := json.RawMessage(`{"transit_port":8444,"reality_mode":"self_steal","reality_sni":"edge.example.com","cover_tls_port":9555}`)
	_, err = syncer.PreviewNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &selfRaw})
	require.NoError(t, err)
	res, err := syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &selfRaw})
	require.NoError(t, err)
	assert.Equal(t, topology.RealityModeSelfSteal, res.Node.RealityMode)
	assert.Equal(t, "edge.example.com", res.Node.RealitySNI)
	assert.Equal(t, 9555, res.Node.CoverTLSPort)

	// 4. UpdateNodeConfig switches to external with reality_dest and clears cover_tls_port.
	extRaw := json.RawMessage(`{"transit_port":8444,"reality_mode":"external","reality_sni":"cdn.example.com","reality_dest":"cdn.example.com:443"}`)
	res, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &extRaw})
	require.NoError(t, err)
	assert.Equal(t, topology.RealityModeExternal, res.Node.RealityMode)
	assert.Equal(t, "cdn.example.com", res.Node.RealitySNI)
	assert.Equal(t, "cdn.example.com:443", res.Node.RealityDest)
	assert.Equal(t, 0, res.Node.CoverTLSPort)

	// 5. UpdateNodeConfig clears reality_sni and reality_dest explicitly back to empty/zero.
	clearRaw := json.RawMessage(`{"transit_port":8444,"reality_mode":"self_steal","reality_sni":"","reality_dest":"","cover_tls_port":0}`)
	res, err = syncer.UpdateNodeConfig(ctx, node.ID, NodeConfigCandidate{CoreConfig: &clearRaw})
	require.NoError(t, err)
	reloaded, err := s.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, topology.RealityModeSelfSteal, reloaded.RealityMode)
	assert.Empty(t, reloaded.RealitySNI)
	assert.Empty(t, reloaded.RealityDest)
	assert.Equal(t, 0, reloaded.CoverTLSPort)
	assert.Equal(t, reloaded.RealitySNI, res.Node.RealitySNI)
}
