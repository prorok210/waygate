package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0021SingboxRoutingProfiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := openStoreThroughMigration(t, 20)
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)

	var xrayID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO routing_profiles(name, core_type, description, rules_json, enabled, created_at, updated_at)
		VALUES('pre-0021-xray', 'xray', 'existing profile', '[]'::jsonb, TRUE, $1, $1)
		RETURNING id`, now).Scan(&xrayID))

	// Pre-0021 CHECK constraint rejects 'singbox'.
	_, preErr := st.pool.Exec(ctx, `
		INSERT INTO routing_profiles(name, core_type, description, rules_json, enabled, created_at, updated_at)
		VALUES('blocked-pre-0021', 'singbox', '', '[]'::jsonb, TRUE, $1, $1)`, now)
	require.Error(t, preErr, "pre-0021 CHECK constraint must reject singbox")

	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 24, ver)

	existing, err := st.GetRoutingProfileByID(ctx, xrayID)
	require.NoError(t, err)
	assert.Equal(t, "xray", existing.CoreType)

	// Store and DB accept 'singbox' after migration 0021.
	sbProfile := &RoutingProfile{
		Name:        "sb-route-m21",
		CoreType:    "singbox",
		Description: "sing-box L7 rules",
		RulesJSON:   `[{"action":"block","domains":["domain:example.com"]}]`,
		Enabled:     true,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, sbProfile))
	got, err := st.GetRoutingProfileByID(ctx, sbProfile.ID)
	require.NoError(t, err)
	assert.Equal(t, "singbox", got.CoreType)

	// Store guard and DB CHECK constraint both reject unknown core_type.
	bad := &RoutingProfile{Name: "bad-core", CoreType: "clash", RulesJSON: "[]", Enabled: true}
	require.ErrorIs(t, st.CreateRoutingProfile(ctx, bad), ErrInvalidInput)

	_, dbErr := st.pool.Exec(ctx, `
		INSERT INTO routing_profiles(name, core_type, description, rules_json, enabled, created_at, updated_at)
		VALUES('bad-db-core', 'clash', '', '[]'::jsonb, TRUE, $1, $1)`, now)
	require.Error(t, dbErr, "CHECK constraint must reject unknown routing_profiles.core_type")
}
