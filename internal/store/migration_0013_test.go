package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0013NodeCertSerialAndExpiryMetadata(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Start at v12 with an existing node row, then migrate to v13.
	st := openStoreThroughMigration(t, 12)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	var legacyNodeID int64
	err := st.pool.QueryRow(ctx, `
		INSERT INTO nodes(name, connection_mode, agent_id, agent_addr, core_type, core_config_json, config_mode, installed_cores_json, dns_provider_meta_json, enabled, created_at, updated_at)
		VALUES('legacy-rev-node', 'reverse', 'agent-legacy-01', '', 'none', '{}'::jsonb, 'managed', '[]'::jsonb, '{}'::jsonb, TRUE, $1, $1)
		RETURNING id`, now).Scan(&legacyNodeID)
	require.NoError(t, err)

	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 19, ver)

	legacyNode, err := st.GetNodeByID(ctx, legacyNodeID)
	require.NoError(t, err)
	assert.Empty(t, legacyNode.LastCertSerialHex)
	assert.Nil(t, legacyNode.LastCertExpiresAt)

	// 2. UpdateNodeCertMetadata normalizes serial hex and persists expiry.
	exp1 := now.Add(365 * 24 * time.Hour)
	require.NoError(t, st.UpdateNodeCertMetadata(ctx, legacyNodeID, "00:DE:AD:BE:EF:01", &exp1))
	got, err := st.GetNodeByID(ctx, legacyNodeID)
	require.NoError(t, err)
	assert.Equal(t, "deadbeef01", got.LastCertSerialHex)
	require.NotNil(t, got.LastCertExpiresAt)
	assert.True(t, got.LastCertExpiresAt.Equal(exp1))

	// UpdateNode must NOT wipe persisted cert serial/expiry metadata.
	got.PublicIPv4 = "198.51.100.22"
	require.NoError(t, st.UpdateNode(ctx, got))
	afterAdminEdit, err := st.GetNodeByID(ctx, legacyNodeID)
	require.NoError(t, err)
	assert.Equal(t, "deadbeef01", afterAdminEdit.LastCertSerialHex)
	require.NotNil(t, afterAdminEdit.LastCertExpiresAt)
	assert.True(t, afterAdminEdit.LastCertExpiresAt.Equal(exp1))

	// 3. UpdateNodeCertMetadataByName updates by unique node name and rejects invalid serials.
	exp2 := now.Add(730 * 24 * time.Hour)
	require.NoError(t, st.UpdateNodeCertMetadataByName(ctx, "legacy-rev-node", "0x00CafeBabe", &exp2))
	got2, err := st.GetNodeByID(ctx, legacyNodeID)
	require.NoError(t, err)
	assert.Equal(t, "cafebabe", got2.LastCertSerialHex)
	require.NotNil(t, got2.LastCertExpiresAt)
	assert.True(t, got2.LastCertExpiresAt.Equal(exp2))

	require.ErrorIs(t, st.UpdateNodeCertMetadata(ctx, legacyNodeID, "not-hex!", &exp2), ErrInvalidInput)
	require.ErrorIs(t, st.UpdateNodeCertMetadataByName(ctx, "nonexistent-node", "aabb", &exp2), ErrNotFound)

	// 4. CreateNode persists normalized LastCertSerialHex and LastCertExpiresAt atomically.
	exp3 := now.Add(90 * 24 * time.Hour)
	created := &Node{
		Name:              "enrolled-rev-node",
		ConnectionMode:    NodeConnectionModeReverse,
		AgentID:           "agent-enrolled-13",
		CoreType:          "none",
		LastCertSerialHex: "00:11:22:AA:BB",
		LastCertExpiresAt: &exp3,
		Enabled:           true,
	}
	require.NoError(t, st.CreateNode(ctx, created))
	loaded, err := st.GetNodeByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "1122aabb", loaded.LastCertSerialHex)
	require.NotNil(t, loaded.LastCertExpiresAt)
	assert.True(t, loaded.LastCertExpiresAt.Equal(exp3))
}
