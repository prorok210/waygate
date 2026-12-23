package auth

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
)

func TestPendingChallengesBoundedPerAdmin(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	cs := newChallengeStore(5*time.Minute, maxPendingChallenges)

	// Issue 1 challenge for admin 2 first.
	otherTok, err := cs.issue(2, now)
	require.NoError(t, err)

	// Issue 10 challenges for admin 1 (per-admin cap is 8).
	tokens := make([]string, 0, 10)
	for i := range 10 {
		tok, err := cs.issue(1, now.Add(time.Duration(i)*time.Second))
		require.NoError(t, err)
		tokens = append(tokens, tok)
	}

	// Oldest 2 challenges for admin 1 MUST have been evicted; latest 8 remain valid.
	for i := range 2 {
		_, _, err := cs.acquire(tokens[i], now.Add(15*time.Second))
		require.ErrorIsf(t, err, ErrInvalidChallenge, "challenge %d should be evicted", i)
	}
	for i := 2; i < 10; i++ {
		hash, adminID, err := cs.acquire(tokens[i], now.Add(15*time.Second))
		require.NoErrorf(t, err, "challenge %d should remain valid", i)
		assert.Equal(t, int64(1), adminID)
		cs.releaseInFlight(hash)
	}

	// Admin 2's older challenge MUST remain untouched!
	hash2, adminID2, err := cs.acquire(otherTok, now.Add(15*time.Second))
	require.NoError(t, err)
	assert.Equal(t, int64(2), adminID2)
	cs.releaseInFlight(hash2)
}

func TestCaseInsensitiveAdminCreateAndLogin(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	mgr, _ := newTestManager(t, &now)
	ctx := context.Background()
	pwd := newTestPassword(t)

	adm, err := mgr.CreateAdmin(ctx, "AliceOps", pwd)
	require.NoError(t, err)
	assert.Equal(t, "aliceops", adm.Username)

	// Duplicate with different casing fails with store.ErrConflict.
	_, err = mgr.CreateAdmin(ctx, "ALICEOPS", newTestPassword(t))
	require.ErrorIs(t, err, store.ErrConflict)

	// Login with mixed casing succeeds and returns canonical lowercase username.
	res, err := mgr.Login(ctx, "AlIcEoPs", pwd, "198.51.100.1")
	require.NoError(t, err)
	assert.True(t, res.Authenticated)
	assert.Equal(t, "aliceops", res.Admin.Username)
}

func TestTOTPBackoffHookAndStepUpFailureReset(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()
	pwd := newTestPassword(t)

	var hookCalls atomic.Int32
	mgr.SetOnTOTPBackoff(func(_ context.Context, admin AdminIdentity, clientIP string, retryAfter time.Duration) {
		if admin.Username == "totp-hardening" && clientIP == "198.51.100.9" && retryAfter > 0 {
			hookCalls.Add(1)
		}
	})

	adm, err := mgr.CreateAdmin(ctx, "totp-hardening", pwd)
	require.NoError(t, err)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	code, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, sessRes, err := mgr.EnableTOTPAndRotateSession(ctx, adm.ID, code)
	require.NoError(t, err)
	require.NotNil(t, sessRes)

	// Verify 7 failed step-ups (advancing past progressive cooldown after failure 3)
	// followed by 1 successful step-up resets the failure streak.
	sess, err := st.GetSessionByTokenHash(ctx, HashToken(sessRes.SessionToken))
	require.NoError(t, err)
	for i := range 7 {
		_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "test")
		require.ErrorIs(t, err, ErrInvalidCredentials)
		var sfErr *StepUpFailureError
		require.ErrorAs(t, err, &sfErr)
		assert.Equal(t, MaxStepUpFailuresPerSession-(i+1), sfErr.AttemptsRemaining)
		if sfErr.RetryAfter > 0 {
			now = now.Add(sfErr.RetryAfter + time.Second)
		}
	}
	now = now.Add(35 * time.Second)
	validCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, validCode, "test")
	require.NoError(t, err)

	// 7 more failures still do NOT revoke because the streak was reset on success; 8th revokes!
	for range 7 {
		_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "test")
		require.ErrorIs(t, err, ErrInvalidCredentials)
		var sfErr *StepUpFailureError
		require.ErrorAs(t, err, &sfErr)
		if sfErr.RetryAfter > 0 {
			now = now.Add(sfErr.RetryAfter + time.Second)
		}
	}
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "test")
	require.ErrorIs(t, err, ErrStepUpSessionRevoked)

	_, err = st.GetSessionByTokenHash(ctx, HashToken(sessRes.SessionToken))
	require.ErrorIs(t, err, store.ErrNotFound)

	// 5 bad TOTP login attempts trigger per-account backoff and invoke OnTOTPBackoff hook.
	for range 5 {
		lr, lerr := mgr.Login(ctx, "totp-hardening", pwd, "198.51.100.9")
		require.NoError(t, lerr)
		require.True(t, lr.TOTPRequired)
		_, cerr := mgr.CompleteTOTP(ctx, lr.ChallengeToken, "000000", "198.51.100.9")
		require.ErrorIs(t, cerr, ErrInvalidTOTPCode)
	}
	assert.Equal(t, int32(1), hookCalls.Load())

	lr6, err := mgr.Login(ctx, "totp-hardening", pwd, "198.51.100.9")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, lr6.ChallengeToken, "000000", "198.51.100.9")
	require.ErrorIs(t, err, ErrTOTPBackoff)
}

type stepUpTestStore struct {
	*store.Store
	allowCanceledGetAdmin bool
	failDeleteSession     atomic.Bool
}

func (s *stepUpTestStore) GetAdminByID(ctx context.Context, id int64) (*store.Admin, error) {
	if s.allowCanceledGetAdmin {
		ctx = context.WithoutCancel(ctx)
	}
	return s.Store.GetAdminByID(ctx, id)
}

func (s *stepUpTestStore) DeleteSessionByIDForAdmin(ctx context.Context, sessionID, adminID int64) error {
	if s.failDeleteSession.Load() {
		return errors.New("transient db delete failure")
	}
	return s.Store.DeleteSessionByIDForAdmin(ctx, sessionID, adminID)
}

func TestVerifyStepUpRevokesSessionEvenWhenContextCanceled(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	st := openTestStore(t)
	wrapped := &stepUpTestStore{Store: st, allowCanceledGetAdmin: true}
	mgr, err := NewManager(ManagerConfig{
		Store:        wrapped,
		Cipher:       newTestBox(t),
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Issuer:       "Waygate",
		Now:          func() time.Time { return now },
	})
	require.NoError(t, err)

	ctx := context.Background()
	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "stepup-cancel", pwd)
	require.NoError(t, err)
	loginRes, err := mgr.Login(ctx, "stepup-cancel", pwd, "198.51.100.12")
	require.NoError(t, err)
	sess, err := st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.NoError(t, err)

	for range 7 {
		_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "pki.revoke")
		require.ErrorIs(t, err, ErrInvalidCredentials)
		var sfErr *StepUpFailureError
		if errors.As(err, &sfErr) && sfErr.RetryAfter > 0 {
			now = now.Add(sfErr.RetryAfter + time.Second)
		}
	}

	// 8th failure arrives with an already-canceled request context (simulating client disconnect
	// during verification): session MUST still be deleted and audited using a detached context.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, err = mgr.VerifyStepUp(canceledCtx, sess.ID, adm.ID, "", "", "pki.revoke")
	require.ErrorIs(t, err, ErrStepUpSessionRevoked)

	_, err = st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.ErrorIs(t, err, store.ErrNotFound, "session must be deleted from PostgreSQL despite canceled ctx")

	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 20})
	require.NoError(t, err)
	var sawRevoked, sawFailed bool
	for _, entry := range logs {
		if entry.Actor == "stepup-cancel" && entry.Action == "auth.step_up.session_revoked" {
			sawRevoked = true
		}
		if entry.Actor == "stepup-cancel" && entry.Action == "auth.step_up.failed" {
			sawFailed = true
		}
	}
	assert.True(t, sawRevoked, "expected auth.step_up.session_revoked audit log despite canceled ctx")
	assert.True(t, sawFailed, "expected auth.step_up.failed audit log despite canceled ctx")
}

func TestVerifyStepUpRetainsFailureCounterWhenDeleteFails(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	st := openTestStore(t)
	wrapped := &stepUpTestStore{Store: st}
	mgr, err := NewManager(ManagerConfig{
		Store:        wrapped,
		Cipher:       newTestBox(t),
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Issuer:       "Waygate",
		Now:          func() time.Time { return now },
	})
	require.NoError(t, err)

	ctx := context.Background()
	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "stepup-retry", pwd)
	require.NoError(t, err)
	loginRes, err := mgr.Login(ctx, "stepup-retry", pwd, "198.51.100.13")
	require.NoError(t, err)
	sess, err := st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.NoError(t, err)

	for range 7 {
		_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "pki.revoke")
		require.ErrorIs(t, err, ErrInvalidCredentials)
		var sfErr *StepUpFailureError
		if errors.As(err, &sfErr) && sfErr.RetryAfter > 0 {
			now = now.Add(sfErr.RetryAfter + time.Second)
		}
	}

	// Simulate transient DB failure on the 8th attempt: counter must NOT reset.
	wrapped.failDeleteSession.Store(true)
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "pki.revoke")
	require.ErrorIs(t, err, ErrStepUpSessionRevoked)

	mgr.stepUpFailMu.Lock()
	remaining := mgr.stepUpFailures[sess.ID]
	mgr.stepUpFailMu.Unlock()
	assert.GreaterOrEqual(t, remaining, maxStepUpFailuresPerSession, "counter must not reset when session delete fails")

	// Once cooldown elapses and DB recovers, the very next failed attempt immediately revokes and resets the counter.
	now = now.Add(6 * time.Minute)
	wrapped.failDeleteSession.Store(false)
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, "wrong-pwd", "", "pki.revoke")
	require.ErrorIs(t, err, ErrStepUpSessionRevoked)

	_, err = st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.ErrorIs(t, err, store.ErrNotFound)

	mgr.stepUpFailMu.Lock()
	_, exists := mgr.stepUpFailures[sess.ID]
	mgr.stepUpFailMu.Unlock()
	assert.False(t, exists, "counter should reset once session deletion succeeds")
}
