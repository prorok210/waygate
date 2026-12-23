package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0011AdminRBACAndRevokedCertSerials(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Start at schema v10 and create a legacy admin row without a role column.
	st := openStoreThroughMigration(t, 10)
	baseTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	var legacyID int64
	err := st.pool.QueryRow(ctx, `
		INSERT INTO admins(username, password_hash, totp_secret_enc, totp_enabled, recovery_hashes_json, created_at, updated_at)
		VALUES('legacy-owner', '$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA', '', FALSE, '[]', $1, $1)
		RETURNING id`, baseTime).Scan(&legacyID)
	require.NoError(t, err)

	// 2. Upgrade v10 -> latest (v14).
	require.NoError(t, st.Migrate(ctx))
	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 16, ver)

	// Existing admin safely becomes owner (zero lockout).
	legacyAdmin, err := st.GetAdminByID(ctx, legacyID)
	require.NoError(t, err)
	assert.Equal(t, AdminRoleOwner, legacyAdmin.Role)

	// CHECK constraint rejects invalid roles at the database layer.
	_, err = st.pool.Exec(ctx, `UPDATE admins SET role = 'superroot' WHERE id = $1`, legacyID)
	require.Error(t, err)

	// Create an operator and a viewer.
	op := &Admin{Username: "ops1", Role: AdminRoleOperator, PasswordHash: legacyAdmin.PasswordHash}
	require.NoError(t, st.CreateAdmin(ctx, op))
	assert.Equal(t, AdminRoleOperator, op.Role)

	vw := &Admin{Username: "view1", Role: AdminRoleViewer, PasswordHash: legacyAdmin.PasswordHash}
	require.NoError(t, st.CreateAdmin(ctx, vw))
	assert.Equal(t, AdminRoleViewer, vw.Role)

	// Last-owner invariant: cannot delete or demote the sole remaining owner even when other admins exist.
	require.ErrorIs(t, st.DeleteAdminIfNotLast(ctx, legacyID), ErrLastOwner)
	_, err = st.UpdateAdminRole(ctx, legacyID, AdminRoleOperator)
	require.ErrorIs(t, err, ErrLastOwner)

	// Deleting non-owner succeeds.
	require.NoError(t, st.DeleteAdminIfNotLast(ctx, vw.ID))

	// Promote op to owner, then test concurrent demotions of both owners: exactly one succeeds, one hits ErrLastOwner.
	prevRole, err := st.UpdateAdminRole(ctx, op.ID, AdminRoleOwner)
	require.NoError(t, err)
	assert.Equal(t, AdminRoleOperator, prevRole)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	ids := []int64{legacyID, op.ID}
	for i, targetID := range ids {
		wg.Add(1)
		go func(idx int, id int64) {
			defer wg.Done()
			_, errs[idx] = st.UpdateAdminRole(ctx, id, AdminRoleViewer)
		}(i, targetID)
	}
	wg.Wait()

	var okCount, lastOwnerCount int
	for _, e := range errs {
		switch {
		case e == nil:
			okCount++
		case errors.Is(e, ErrLastOwner):
			lastOwnerCount++
		default:
			t.Fatalf("unexpected concurrent demote error: %v", e)
		}
	}
	assert.Equal(t, 1, okCount)
	assert.Equal(t, 1, lastOwnerCount)

	// Verify revoked_cert_serials normalization, lookup, idempotency, and listing.
	exp := baseTime.Add(365 * 24 * time.Hour)
	entry := &RevokedCertSerial{
		SerialHex: "00:AB:CD:12:34",
		SubjectCN: "agent-node-1",
		Reason:    "compromised host",
		RevokedBy: "legacy-owner",
		ExpiresAt: &exp,
	}
	require.NoError(t, st.RevokeCertSerial(ctx, entry))
	assert.Equal(t, "abcd1234", entry.SerialHex)

	revoked, err := st.IsCertSerialRevoked(ctx, "0x00ABCD1234")
	require.NoError(t, err)
	assert.True(t, revoked)

	notRevoked, err := st.IsCertSerialRevoked(ctx, "deadbeef")
	require.NoError(t, err)
	assert.False(t, notRevoked)

	// Idempotent re-revocation updates metadata cleanly.
	require.NoError(t, st.RevokeCertSerial(ctx, &RevokedCertSerial{
		SerialHex: "abcd1234",
		Reason:    "rotated",
		RevokedBy: "ops1",
	}))
	list, err := st.ListRevokedCertSerials(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "abcd1234", list[0].SerialHex)
	assert.Equal(t, "rotated", list[0].Reason)
	assert.Equal(t, "agent-node-1", list[0].SubjectCN)
}
