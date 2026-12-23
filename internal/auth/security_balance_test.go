package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
)

type failingRecoveryStore struct {
	*store.Store
	failReplace atomic.Bool
}

func (s *failingRecoveryStore) ReplaceAdminRecoveryCodes(ctx context.Context, adminID int64, hashesJSON string) error {
	if s.failReplace.Load() {
		return errors.New("simulated tx failure")
	}
	return s.Store.ReplaceAdminRecoveryCodes(ctx, adminID, hashesJSON)
}

func TestRecoveryCodesRemainingAndAtomicRegenerate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	baseStore := openTestStore(t)
	wrapped := &failingRecoveryStore{Store: baseStore}
	mgr, err := NewManager(ManagerConfig{
		Store:  wrapped,
		Cipher: newTestBox(t),
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)

	ctx := context.Background()
	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "rc-admin", pwd)
	require.NoError(t, err)

	rem, err := mgr.GetRecoveryCodesRemaining(ctx, adm.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, rem)

	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	code, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	oldCodes, err := mgr.EnableTOTP(ctx, adm.ID, code)
	require.NoError(t, err)
	require.Len(t, oldCodes, RecoveryCodeCount)

	rem, err = mgr.GetRecoveryCodesRemaining(ctx, adm.ID)
	require.NoError(t, err)
	assert.Equal(t, RecoveryCodeCount, rem)

	// Simulate DB failure during regeneration: existing codes must remain intact!
	wrapped.failReplace.Store(true)
	_, err = mgr.RegenerateRecoveryCodes(ctx, adm.ID)
	require.Error(t, err)
	rem, err = mgr.GetRecoveryCodesRemaining(ctx, adm.ID)
	require.NoError(t, err)
	assert.Equal(t, RecoveryCodeCount, rem)

	// Recovery succeeds and replaces old codes atomically.
	wrapped.failReplace.Store(false)
	newCodes, err := mgr.RegenerateRecoveryCodes(ctx, adm.ID)
	require.NoError(t, err)
	require.Len(t, newCodes, RecoveryCodeCount)
	assert.NotEqual(t, oldCodes[0], newCodes[0])

	// Old recovery code must no longer authenticate; new code succeeds and decrements remaining count.
	lr1, err := mgr.Login(ctx, "rc-admin", pwd, "198.51.100.10")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, lr1.ChallengeToken, oldCodes[0], "198.51.100.10")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	_, err = mgr.CompleteTOTP(ctx, lr1.ChallengeToken, newCodes[0], "198.51.100.10")
	require.NoError(t, err)
	rem, err = mgr.GetRecoveryCodesRemaining(ctx, adm.ID)
	require.NoError(t, err)
	assert.Equal(t, RecoveryCodeCount-1, rem)

	// Audit log must record regeneration without leaking any plaintext recovery code.
	logs, err := baseStore.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 30})
	require.NoError(t, err)
	found := false
	for _, entry := range logs {
		if entry.Action == "auth.totp.recovery_codes.regenerate" {
			found = true
			for _, c := range newCodes {
				assert.NotContains(t, entry.MetaJSON, c)
			}
		}
	}
	assert.True(t, found)
}

func TestSlidingSessionTTLAndThrottledTouchAndMaxCap(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	st := openTestStore(t)
	mgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		SessionTTL:           24 * time.Hour,
		SessionMaxTTL:        36 * time.Hour,
		SessionTouchInterval: 5 * time.Minute,
		Now:                  func() time.Time { return now },
	})
	require.NoError(t, err)

	ctx := context.Background()
	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "slide-admin", pwd)
	require.NoError(t, err)

	loginRes, err := mgr.Login(ctx, "slide-admin", pwd, "198.51.100.20")
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: loginRes.SessionToken})

	createdAt := now
	initialExp := now.Add(24 * time.Hour)

	// Within 5m throttle window: last_seen_at and expires_at are NOT rewritten.
	now = now.Add(2 * time.Minute)
	ac, err := mgr.AuthenticateRequest(ctx, req)
	require.NoError(t, err)
	assert.True(t, ac.Session.LastSeenAt.Equal(createdAt))
	assert.True(t, ac.Session.ExpiresAt.Equal(initialExp))

	// Past 5m throttle window: last_seen_at advances and expires_at slides forward.
	now = createdAt.Add(10 * time.Minute)
	ac, err = mgr.AuthenticateRequest(ctx, req)
	require.NoError(t, err)
	assert.True(t, ac.Session.LastSeenAt.Equal(now))
	assert.True(t, ac.Session.ExpiresAt.Equal(now.Add(24*time.Hour)))

	// Approaching absolute max (36h): sliding expires_at MUST clamp at created_at + 36h.
	now = createdAt.Add(20 * time.Hour)
	ac, err = mgr.AuthenticateRequest(ctx, req)
	require.NoError(t, err)
	assert.True(t, ac.Session.ExpiresAt.Equal(createdAt.Add(36*time.Hour)))

	// Past absolute max (36h): session MUST be rejected and deleted even though idle TTL < 24h.
	now = createdAt.Add(36*time.Hour + time.Second)
	_, err = mgr.AuthenticateRequest(ctx, req)
	require.ErrorIs(t, err, ErrUnauthenticated)
	sessions, err := st.ListSessionsByAdminID(ctx, adm.ID)
	require.NoError(t, err)
	assert.Empty(t, sessions)
}

func TestStepUpBackoffCurveAndClearStepUp(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()
	pwd := newTestPassword(t)

	adm, err := mgr.CreateAdmin(ctx, "backoff-admin", pwd)
	require.NoError(t, err)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	totpCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, loginRes, err := mgr.EnableTOTPAndRotateSession(ctx, adm.ID, totpCode)
	require.NoError(t, err)
	sess, err := st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.NoError(t, err)

	// 1st and 2nd bad step-up TOTP codes: NO backoff delay (legitimate typos allowed).
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, "000000", "test")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, "000000", "test")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	// 3rd bad step-up TOTP code engages soft 2s progressive backoff (NOT 10s login backoff).
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, "000000", "test")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)
	_, err = mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, "000000", "test")
	var backoffErr *TOTPBackoffError
	require.ErrorAs(t, err, &backoffErr)
	assert.LessOrEqual(t, backoffErr.RetryAfter, 2*time.Second)

	// Login TOTP backoff must remain completely unaffected by step-up typos!
	lr, err := mgr.Login(ctx, "backoff-admin", pwd, "198.51.100.30")
	require.NoError(t, err)
	now = now.Add(35 * time.Second)
	validCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, lr.ChallengeToken, validCode, "198.51.100.30")
	require.NoError(t, err)

	// Verify step-up, remaining seconds, and immediate ClearStepUp lock.
	now = now.Add(35 * time.Second)
	validCode2, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	exp, err := mgr.VerifyStepUp(ctx, sess.ID, adm.ID, pwd, validCode2, "test")
	require.NoError(t, err)
	sess, err = st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.NoError(t, err)
	assert.True(t, mgr.HasActiveStepUp(*sess))
	assert.Equal(t, int(exp.Sub(now).Seconds()), mgr.StepUpSecondsRemaining(*sess))

	require.NoError(t, mgr.ClearStepUp(ctx, sess.ID, adm.ID, adm.Username))
	sess, err = st.GetSessionByTokenHash(ctx, HashToken(loginRes.SessionToken))
	require.NoError(t, err)
	assert.False(t, mgr.HasActiveStepUp(*sess))
	assert.Equal(t, 0, mgr.StepUpSecondsRemaining(*sess))
}

func TestStepUpBackoffFourthFailureAndCrossSessionTOTPBackoff(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()
	pwd := newTestPassword(t)

	adm, err := mgr.CreateAdmin(ctx, "cross-backoff-admin", pwd)
	require.NoError(t, err)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	totpCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, loginResA, err := mgr.EnableTOTPAndRotateSession(ctx, adm.ID, totpCode)
	require.NoError(t, err)
	sessA, err := st.GetSessionByTokenHash(ctx, HashToken(loginResA.SessionToken))
	require.NoError(t, err)

	// Open a second session B for the same admin.
	lrB, err := mgr.Login(ctx, "cross-backoff-admin", pwd, "198.51.100.31")
	require.NoError(t, err)
	now = now.Add(35 * time.Second)
	codeB, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	loginResB, err := mgr.CompleteTOTP(ctx, lrB.ChallengeToken, codeB, "198.51.100.31")
	require.NoError(t, err)
	sessB, err := st.GetSessionByTokenHash(ctx, HashToken(loginResB.SessionToken))
	require.NoError(t, err)

	// Failures 1 & 2: no backoff. Failure 3: engages 2s step-up backoff.
	for i := 0; i < 3; i++ {
		_, err = mgr.VerifyStepUp(ctx, sessA.ID, adm.ID, pwd, "000000", "test")
		require.ErrorIs(t, err, ErrInvalidTOTPCode)
	}
	_, err = mgr.VerifyStepUp(ctx, sessB.ID, adm.ID, pwd, "000000", "test")
	var backoffErr *TOTPBackoffError
	require.ErrorAs(t, err, &backoffErr)
	assert.LessOrEqual(t, backoffErr.RetryAfter, 2*time.Second)

	// Advance past 2s cooldown; 4th failure engages 6s progressive step-up backoff (2s * 3).
	now = now.Add(3 * time.Second)
	_, err = mgr.VerifyStepUp(ctx, sessA.ID, adm.ID, pwd, "000000", "test")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	_, err = mgr.VerifyStepUp(ctx, sessB.ID, adm.ID, pwd, "000000", "test")
	require.ErrorAs(t, err, &backoffErr)
	assert.Greater(t, backoffErr.RetryAfter, 2*time.Second)
	assert.LessOrEqual(t, backoffErr.RetryAfter, 6*time.Second)

	// Clear step-up backoff via UnlockAdmin, then trip account-wide login totpBackoff (5 failures)
	// and verify cross-session totpBackoff blocks VerifyStepUp on session B.
	mgr.UnlockAdmin(adm.ID)
	lrC, err := mgr.Login(ctx, "cross-backoff-admin", pwd, "198.51.100.32")
	require.NoError(t, err)
	for i := 0; i < 5; i++ {
		_, err = mgr.CompleteTOTP(ctx, lrC.ChallengeToken, "000000", "198.51.100.32")
		require.ErrorIs(t, err, ErrInvalidTOTPCode)
	}
	_, err = mgr.VerifyStepUp(ctx, sessB.ID, adm.ID, pwd, codeB, "test")
	require.ErrorAs(t, err, &backoffErr)
	require.ErrorIs(t, err, ErrTOTPBackoff)
	assert.Greater(t, backoffErr.RetryAfter, 6*time.Second)
}

func TestValidateAPITokenCIDRs(t *testing.T) {
	t.Parallel()

	got, err := ValidateAPITokenCIDRs([]string{
		"198.51.100.10",
		"198.51.100.10/32",
		"2001:db8::1",
		"2001:db8::1/128",
		"192.0.2.7/24",
		"2001:db8:abcd::5/48",
		"   ",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"198.51.100.10/32",
		"2001:db8::1/128",
		"192.0.2.0/24",
		"2001:db8:abcd::/48",
	}, got)

	for _, bad := range []string{
		"0.0.0.0/0",
		"::/0",
		"198.51.100.0/0",
		"2001:db8::/0",
		"::ffff:198.51.100.1",
		"::ffff:198.51.100.1/128",
		"fe80::1%eth0",
		"not-an-ip",
	} {
		_, err := ValidateAPITokenCIDRs([]string{bad})
		require.ErrorIs(t, err, ErrInvalidAPITokenInput, "expected error for %q", bad)
	}
}

func TestScopedAPITokenLifecycleCIDRAndStrictBearerNoFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 4, 15, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()
	pwd := newTestPassword(t)

	adm, err := mgr.CreateAdmin(ctx, "pat-owner", pwd)
	require.NoError(t, err)
	loginRes, err := mgr.Login(ctx, "pat-owner", pwd, "198.51.100.40")
	require.NoError(t, err)

	exp := now.Add(2 * time.Hour)
	rawToken, info, err := mgr.CreateAPIToken(ctx, CreateAPITokenParams{
		AdminID:      adm.ID,
		Actor:        adm.Username,
		Name:         "ci-reader",
		Scopes:       []string{ScopeReadNodes, ScopeReadNodes, ScopeReadMetrics},
		AllowedCIDRs: []string{"198.51.100.0/24", "2001:db8:abcd::1/128"},
		ExpiresAt:    &exp,
	})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(rawToken, APITokenPrefix))
	assert.Equal(t, []string{ScopeReadNodes, ScopeReadMetrics}, info.Scopes)
	assert.True(t, strings.HasPrefix(info.TokenPrefix, APITokenPrefix))
	assert.Less(t, len(info.TokenPrefix), len(rawToken))

	// Stored row must contain ONLY SHA-256 hash, never plaintext token.
	stored, err := st.GetAPITokenByID(ctx, info.ID)
	require.NoError(t, err)
	assert.Equal(t, HashToken(rawToken), stored.TokenHash)
	assert.NotEqual(t, rawToken, stored.TokenHash)
	assert.NotEqual(t, rawToken, stored.TokenPrefix)

	// Allowed IPv4 and exact IPv6 /128 succeed.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/nodes", nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	ac, err := mgr.AuthenticateRequestWithClientAddr(ctx, req, netip.MustParseAddr("198.51.100.42"))
	require.NoError(t, err)
	assert.True(t, ac.IsPAT)
	assert.True(t, ac.HasScope(ScopeReadNodes))
	assert.False(t, ac.HasScope(ScopeWriteNodes))

	ac6, err := mgr.AuthenticateRequestWithClientAddr(ctx, req, netip.MustParseAddr("2001:db8:abcd::1"))
	require.NoError(t, err)
	assert.True(t, ac6.IsPAT)

	// Different host in same IPv6 /64 is denied by /128 CIDR!
	_, err = mgr.AuthenticateRequestWithClientAddr(ctx, req, netip.MustParseAddr("2001:db8:abcd::2"))
	require.ErrorIs(t, err, ErrAPITokenCIDRDenied)

	// Disallowed IPv4 is denied.
	_, err = mgr.AuthenticateRequestWithClientAddr(ctx, req, netip.MustParseAddr("203.0.113.5"))
	require.ErrorIs(t, err, ErrAPITokenCIDRDenied)

	// Invalid Bearer MUST NOT fall back to a valid session cookie!
	badReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/nodes", nil)
	badReq.Header.Set("Authorization", "Bearer wg_pat_invalid_token_value")
	badReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: loginRes.SessionToken})
	_, err = mgr.AuthenticateRequestWithClientAddr(ctx, badReq, netip.MustParseAddr("198.51.100.42"))
	require.ErrorIs(t, err, ErrUnauthenticated)

	// Revoke token -> immediately rejected.
	require.NoError(t, mgr.RevokeAPIToken(ctx, info.ID, adm.ID, adm.Username))
	_, err = mgr.AuthenticateRequestWithClientAddr(ctx, req, netip.MustParseAddr("198.51.100.42"))
	require.ErrorIs(t, err, ErrUnauthenticated)

	// Audit entries must never contain rawToken.
	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 30})
	require.NoError(t, err)
	for _, entry := range logs {
		assert.NotContains(t, entry.MetaJSON, rawToken)
	}
}
