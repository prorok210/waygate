package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
)

func TestBreakGlassAuthCommandsResetTOTPAndUnlockAdmin(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := openTestStore(t)
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	now := time.Now().UTC()
	mgr, err := auth.NewManager(auth.ManagerConfig{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)

	adm, err := mgr.CreateAdmin(ctx, "bg-owner", "BreakGlassPass#123")
	require.NoError(t, err)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	code, err := auth.GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.EnableTOTP(ctx, adm.ID, code)
	require.NoError(t, err)

	// Create an active session so reset-totp verifies revocation.
	require.NoError(t, st.CreateSession(ctx, &store.Session{
		AdminID:    adm.ID,
		TokenHash:  auth.HashToken("bg-active-session-token"),
		CSRFToken:  "bg-csrf-token",
		ExpiresAt:  now.Add(time.Hour),
		LastSeenAt: now,
		CreatedAt:  now,
	}))

	// Start unlock notification listener and verify unlock-admin emits it.
	unlockCh := make(chan string, 1)
	watchCtx, cancelWatch := context.WithCancel(ctx)
	defer cancelWatch()
	go func() {
		_ = st.WatchAdminUnlocks(watchCtx, func(username string) {
			select {
			case unlockCh <- username:
			default:
			}
		})
	}()
	time.Sleep(150 * time.Millisecond)

	// Unknown username fails cleanly.
	_, err = executeBreakGlassResetTOTP(ctx, st, "does-not-exist")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	_, err = executeBreakGlassUnlockAdmin(ctx, st, "does-not-exist")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	// reset-totp clears TOTP + recovery codes + revokes sessions + audits cli:break-glass.
	resetRes, err := executeBreakGlassResetTOTP(ctx, st, "bg-owner")
	require.NoError(t, err)
	assert.Equal(t, int64(1), resetRes.SessionsRevoked)

	updated, err := st.GetAdminByID(ctx, adm.ID)
	require.NoError(t, err)
	assert.False(t, updated.TOTPEnabled)
	assert.Empty(t, updated.TOTPSecretEnc)
	assert.Equal(t, "[]", updated.RecoveryHashesJSON)
	sessions, err := st.ListSessionsByAdminID(ctx, adm.ID)
	require.NoError(t, err)
	assert.Empty(t, sessions)

	// unlock-admin notifies running instances and audits cli:break-glass.
	unlockRes, err := executeBreakGlassUnlockAdmin(ctx, st, "bg-owner")
	require.NoError(t, err)
	assert.True(t, unlockRes.OK)

	select {
	case got := <-unlockCh:
		assert.Equal(t, "bg-owner", got)
	case <-time.After(3 * time.Second):
		t.Fatal("expected unlock notification on LISTEN/NOTIFY channel")
	}

	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 30})
	require.NoError(t, err)
	var sawReset, sawUnlock bool
	for _, entry := range logs {
		if entry.Actor == breakGlassActor && entry.Action == "auth.break_glass.reset_totp" {
			sawReset = true
		}
		if entry.Actor == breakGlassActor && entry.Action == "auth.break_glass.unlock_admin" {
			sawUnlock = true
		}
	}
	assert.True(t, sawReset)
	assert.True(t, sawUnlock)

	// Flag validation via CLI entrypoint rejects missing --username.
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"auth", "reset-totp"}, nil, &stdout, &stderr, func(string) (string, bool) { return "", false })
	assert.Equal(t, 2, exitCode)
}
