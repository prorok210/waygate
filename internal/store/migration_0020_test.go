package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0020APITokensRole(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := openStoreThroughMigration(t, 19)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	admin := &Admin{
		Username:     "pat-m20-owner",
		Role:         AdminRoleOwner,
		PasswordHash: "hash-m20",
	}
	require.NoError(t, st.CreateAdmin(ctx, admin))

	var legacyTokID int64
	require.NoError(t, st.pool.QueryRow(ctx, `
		INSERT INTO api_tokens(admin_id, name, token_prefix, token_hash, scopes, allowed_cidrs, created_at)
		VALUES($1, 'legacy-pre-0020', 'wg_pat_leg001', 'hash-legacy-pre-0020', ARRAY['read:nodes'], '{}'::text[], $2)
		RETURNING id`, admin.ID, now).Scan(&legacyTokID))

	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 21, ver)

	legacyTok, err := st.GetAPITokenByID(ctx, legacyTokID)
	require.NoError(t, err)
	assert.Equal(t, AdminRoleOwner, legacyTok.Role, "existing API tokens must backfill to owner")

	// Valid roles round-trip cleanly.
	for _, role := range []string{AdminRoleViewer, AdminRoleOperator, AdminRoleOwner} {
		tok := &APIToken{
			AdminID:     admin.ID,
			Name:        "tok-" + role,
			TokenPrefix: "wg_pat_" + role[:4],
			TokenHash:   "hash-role-" + role,
			Role:        role,
			Scopes:      []string{"read:nodes"},
			CreatedAt:   now,
		}
		require.NoError(t, st.CreateAPIToken(ctx, tok))
		got, err := st.GetAPITokenByID(ctx, tok.ID)
		require.NoError(t, err)
		assert.Equal(t, role, got.Role)
	}

	// Store guard and DB CHECK constraint both reject invalid roles.
	bad := &APIToken{
		AdminID:     admin.ID,
		Name:        "bad-role",
		TokenPrefix: "wg_pat_bad000",
		TokenHash:   "hash-bad-role",
		Role:        "superadmin",
		Scopes:      []string{"read:nodes"},
		CreatedAt:   now,
	}
	require.ErrorIs(t, st.CreateAPIToken(ctx, bad), ErrInvalidInput)

	_, dbErr := st.pool.Exec(ctx, `
		INSERT INTO api_tokens(admin_id, name, token_prefix, token_hash, role, scopes, allowed_cidrs, created_at)
		VALUES($1, 'bad-db', 'wg_pat_baddb', 'hash-bad-db', 'superadmin', ARRAY['read:nodes'], '{}'::text[], $2)`, admin.ID, now)
	require.Error(t, dbErr, "CHECK constraint must reject unknown api_tokens.role")
}
