package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0012AdminUsernameCaseInsensitiveUniqueAndAtomicTOTPRotate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Start at v11 with a mixed-case legacy admin row, then upgrade to v12.
	st := openStoreThroughMigration(t, 11)
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)

	var legacyID int64
	err := st.pool.QueryRow(ctx, `
		INSERT INTO admins(username, role, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at)
		VALUES('MixedCaseAdmin', 'owner', '$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA', '', FALSE, '[]', $1, $1)
		RETURNING id`, now).Scan(&legacyID)
	require.NoError(t, err)

	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 12, ver)

	// Index uq_admins_username_lower exists and prevents case-only duplicates at DB layer.
	var idxExists bool
	require.NoError(t, st.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = current_schema() AND indexname = 'uq_admins_username_lower'
		)`).Scan(&idxExists))
	assert.True(t, idxExists)

	// Case-insensitive lookup finds the legacy mixed-case row.
	got, err := st.GetAdminByUsername(ctx, "mixedcaseadmin")
	require.NoError(t, err)
	assert.Equal(t, legacyID, got.ID)
	gotUpper, err := st.GetAdminByUsername(ctx, "MIXEDCASEADMIN")
	require.NoError(t, err)
	assert.Equal(t, legacyID, gotUpper.ID)

	// Creating a duplicate differing only in case fails with ErrConflict.
	err = st.CreateAdmin(ctx, &Admin{
		Username:     "mixedcaseadmin",
		Role:         AdminRoleOperator,
		PasswordHash: "hash-2",
	})
	require.ErrorIs(t, err, ErrConflict)

	// New admins are normalized to lowercase on create.
	created := &Admin{
		Username:     "NewOpsUser",
		Role:         AdminRoleOperator,
		PasswordHash: "hash-3",
	}
	require.NoError(t, st.CreateAdmin(ctx, created))
	assert.Equal(t, "newopsuser", created.Username)

	// Duplicate with different casing also conflicts.
	err = st.CreateAdmin(ctx, &Admin{
		Username:     "NEWOPSUSER",
		Role:         AdminRoleViewer,
		PasswordHash: "hash-4",
	})
	require.ErrorIs(t, err, ErrConflict)

	// 2. Verify UpdateAdminTOTPAndRotateSession atomicity (MED-03).
	s1 := &Session{
		AdminID:    created.ID,
		TokenHash:  "tok-hash-old-1",
		CSRFToken:  "csrf-old-1",
		ExpiresAt:  now.Add(time.Hour),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	s2 := &Session{
		AdminID:    created.ID,
		TokenHash:  "tok-hash-old-2",
		CSRFToken:  "csrf-old-2",
		ExpiresAt:  now.Add(time.Hour),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	require.NoError(t, st.CreateSession(ctx, s1))
	require.NoError(t, st.CreateSession(ctx, s2))

	// Invalid new session (wrong admin_id) fails before modifying DB state.
	step := int64(42)
	_, err = st.UpdateAdminTOTPAndRotateSession(ctx, created.ID, "enc-secret", true, "enc-hashes", &step, &Session{
		AdminID:   legacyID, // mismatch
		TokenHash: "tok-bad",
		CSRFToken: "csrf-bad",
		ExpiresAt: now.Add(time.Hour),
	})
	require.ErrorIs(t, err, ErrInvalidInput)
	stillDisabled, err := st.GetAdminByID(ctx, created.ID)
	require.NoError(t, err)
	assert.False(t, stillDisabled.TOTPEnabled)
	activeBefore, err := st.ListActiveSessionsByAdminID(ctx, created.ID, now)
	require.NoError(t, err)
	assert.Len(t, activeBefore, 2)

	// Valid atomic enable + session rotation revokes both old sessions and inserts new one.
	fresh := &Session{
		AdminID:    created.ID,
		TokenHash:  "tok-hash-fresh",
		CSRFToken:  "csrf-fresh",
		ExpiresAt:  now.Add(2 * time.Hour),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	revoked, err := st.UpdateAdminTOTPAndRotateSession(ctx, created.ID, "enc-secret", true, "enc-hashes", &step, fresh)
	require.NoError(t, err)
	assert.Equal(t, int64(2), revoked)
	assert.Positive(t, fresh.ID)

	enabledAdmin, err := st.GetAdminByID(ctx, created.ID)
	require.NoError(t, err)
	assert.True(t, enabledAdmin.TOTPEnabled)
	assert.Equal(t, int64(42), enabledAdmin.TOTPLastStep)

	activeAfter, err := st.ListActiveSessionsByAdminID(ctx, created.ID, now)
	require.NoError(t, err)
	require.Len(t, activeAfter, 1)
	assert.Equal(t, fresh.ID, activeAfter[0].ID)

	// Atomic disable resets totp_last_step to -1 and rotates session again.
	fresh2 := &Session{
		AdminID:    created.ID,
		TokenHash:  "tok-hash-fresh-2",
		CSRFToken:  "csrf-fresh-2",
		ExpiresAt:  now.Add(2 * time.Hour),
		CreatedAt:  now,
		LastSeenAt: now,
	}
	revoked2, err := st.UpdateAdminTOTPAndRotateSession(ctx, created.ID, "", false, "[]", nil, fresh2)
	require.NoError(t, err)
	assert.Equal(t, int64(1), revoked2)

	disabledAdmin, err := st.GetAdminByID(ctx, created.ID)
	require.NoError(t, err)
	assert.False(t, disabledAdmin.TOTPEnabled)
	assert.Equal(t, int64(-1), disabledAdmin.TOTPLastStep)
}

func TestWatchRevokedCertSerialsReceivesPGNotify(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)

	watchCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotCh := make(chan string, 4)
	go func() {
		_ = st.WatchRevokedCertSerials(watchCtx, func(serialHex string) {
			gotCh <- serialHex
		})
	}()

	// Give LISTEN a brief moment to register, then revoke via Store (same path as CLI and HTTP).
	time.Sleep(150 * time.Millisecond)
	require.NoError(t, st.RevokeCertSerial(context.Background(), &RevokedCertSerial{
		SerialHex: "00:FE:ED:FA:CE:01",
		SubjectCN: "agent-notify-test",
		Reason:    "cli-test",
		RevokedBy: "cli",
	}))

	select {
	case got := <-gotCh:
		assert.Equal(t, "feedface01", got)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for PG LISTEN/NOTIFY revocation signal")
	}
}
