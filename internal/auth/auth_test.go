package auth

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func newTestBox(t *testing.T) *crypto.Box {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	return box
}

func newTestPassword(t *testing.T) string {
	t.Helper()
	tok, err := crypto.RandomToken(18)
	require.NoError(t, err)
	return "Wp!" + tok
}

var (
	cachedAuthAdminOnce sync.Once
	cachedAuthAdminPwd  string
	cachedAuthAdminHash string
	cachedAuthAdminErr  error
)

// seedCachedAuthAdmin inserts an owner admin backed by a process-cached genuine 64 MiB
// Argon2id hash so non-password-creation tests avoid redundant Argon2id hashing while
// still exercising real Argon2id verification on Login / VerifyStepUp calls.
func seedCachedAuthAdmin(t *testing.T, st *store.Store, username string, now time.Time) (*store.Admin, string) {
	t.Helper()
	cachedAuthAdminOnce.Do(func() {
		tok, err := crypto.RandomToken(18)
		if err != nil {
			cachedAuthAdminErr = err
			return
		}
		cachedAuthAdminPwd = "Wp!" + tok
		cachedAuthAdminHash, cachedAuthAdminErr = HashPassword(cachedAuthAdminPwd)
	})
	require.NoError(t, cachedAuthAdminErr, "compute cached auth admin Argon2id hash")
	ts := now.UTC()
	adm := &store.Admin{
		Username:           username,
		Role:               RoleOwner,
		PasswordHash:       cachedAuthAdminHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          ts,
		UpdatedAt:          ts,
	}
	require.NoError(t, st.CreateAdmin(context.Background(), adm), "seed cached auth admin %s", username)
	return adm, cachedAuthAdminPwd
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	return storetest.Open(t)
}

func newTestManager(t *testing.T, clock *time.Time) (*Manager, *store.Store) {
	t.Helper()
	st := openTestStore(t)

	box := newTestBox(t)
	var mu sync.Mutex
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return *clock
	}
	mgr, err := NewManager(ManagerConfig{
		Store:        st,
		Cipher:       box,
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Issuer:       "Waygate",
		Now:          nowFn,
	})
	require.NoError(t, err)
	return mgr, st
}

func TestPasswordHashAndVerify(t *testing.T) {
	t.Parallel()

	// Reject weak passwords (< 12 chars, blank, NUL).
	weakCases := []string{
		"",
		"short123",
		"11charslong",
		"            ",
		"twelve\x00chars!",
		strings.Repeat("a", MaxPasswordBytes+1),
	}
	for _, pwd := range weakCases {
		_, err := HashPassword(pwd)
		require.ErrorIs(t, err, ErrWeakPassword, "len=%d", len(pwd))
	}

	pwd := newTestPassword(t)
	hash1, err := HashPassword(pwd)
	require.NoError(t, err)
	hash2, err := HashPassword(pwd)
	require.NoError(t, err)

	require.True(t, strings.HasPrefix(hash1, "$argon2id$v=19$m=65536,t=3,p=2$"), "unexpected PHC format: %q", hash1)
	require.NotEqual(t, hash1, hash2, "expected distinct random salts for identical passwords")

	ok, err := VerifyPassword(pwd, hash1)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = VerifyPassword(pwd+"x", hash1)
	require.NoError(t, err)
	require.False(t, ok)

	// Malformed PHC strings fail closed with ErrInvalidHash.
	badHashes := []string{
		"",
		"$bcrypt$v=19$m=65536,t=3,p=2$aaaa$bbbb",
		"$argon2id$v=18$m=65536,t=3,p=2$aaaaaaaaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=9999999,t=3,p=2$aaaaaaaaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=65536,t=3,p=2$bad!salt$bbbb",
	}
	for _, bh := range badHashes {
		ok, err := VerifyPassword(pwd, bh)
		require.False(t, ok, "hash=%q", bh)
		require.ErrorIs(t, err, ErrInvalidHash, "hash=%q", bh)
	}
}

func TestTOTPRFC6238VectorsAndSkew(t *testing.T) {
	t.Parallel()

	// Official RFC 6238 Appendix B SHA-1 seed: 20 ASCII bytes "12345678901234567890".
	rfcSeed := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	vectors := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, tc := range vectors {
		got, err := GenerateTOTPCode(rfcSeed, time.Unix(tc.unix, 0).UTC())
		require.NoError(t, err, "unix=%d", tc.unix)
		require.Equal(t, tc.want, got, "unix=%d", tc.unix)
	}

	secret, err := GenerateTOTPSecret()
	require.NoError(t, err)
	uri := BuildOTPAuthURI("Waygate", "operator", secret)
	require.True(t, strings.HasPrefix(uri, "otpauth://totp/Waygate:operator?secret="+secret+"&issuer=Waygate"), "uri=%s", uri)

	baseTime := time.Unix(1700000100, 0).UTC()
	codePrev, err := GenerateTOTPCode(secret, baseTime.Add(-30*time.Second))
	require.NoError(t, err)
	codeCurr, err := GenerateTOTPCode(secret, baseTime)
	require.NoError(t, err)
	codeNext, err := GenerateTOTPCode(secret, baseTime.Add(30*time.Second))
	require.NoError(t, err)
	codeTooOld, err := GenerateTOTPCode(secret, baseTime.Add(-60*time.Second))
	require.NoError(t, err)

	for _, c := range []string{codePrev, codeCurr, codeNext} {
		_, ok, err := VerifyTOTPCode(secret, c, baseTime)
		require.NoError(t, err)
		require.True(t, ok, "expected code %s within ±1 skew window to pass", c)
	}
	_, ok, err := VerifyTOTPCode(secret, codeTooOld, baseTime)
	require.NoError(t, err)
	require.False(t, ok, "expected -2 step code to fail")
}

func TestSessionLifecycleAndSHA256Storage(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()

	pwd := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "admin", pwd)
	require.NoError(t, err)

	loginRes, err := mgr.Login(ctx, "admin", pwd, "192.0.2.10")
	require.NoError(t, err)
	require.True(t, loginRes.Authenticated)
	require.False(t, loginRes.TOTPRequired)
	require.NotEmpty(t, loginRes.SessionToken)
	require.NotEmpty(t, loginRes.CSRFToken)

	// Verify PostgreSQL stores ONLY SHA-256(token), never the raw token.
	sessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.NotEqual(t, loginRes.SessionToken, sessions[0].TokenHash, "raw session token must NEVER be stored in PostgreSQL")
	require.Equal(t, HashToken(loginRes.SessionToken), sessions[0].TokenHash)

	// Authenticate request with valid cookie and verify cookie attributes on HTTPS.
	rec := httptest.NewRecorder()
	httpsReq := httptest.NewRequest(http.MethodPost, "https://admin.example.com/api/v1/auth/login", nil)
	httpsReq.TLS = &tls.ConnectionState{}
	SetSessionCookies(rec, httpsReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{})
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 2)
	for _, c := range cookies {
		assert.Equal(t, http.SameSiteStrictMode, c.SameSite, "cookie=%s", c.Name)
		assert.True(t, c.Secure, "cookie=%s", c.Name)
		assert.Equal(t, "/", c.Path, "cookie=%s", c.Name)
		if c.Name == SessionCookieName {
			assert.True(t, c.HttpOnly, "waygate_session cookie must be HttpOnly")
		}
		if c.Name == CSRFCookieName {
			assert.False(t, c.HttpOnly, "waygate_csrf cookie must be readable (non-HttpOnly)")
		}
	}

	// Verify X-Forwarded-Proto: https marks Secure=true ONLY when TrustProxy=true and RemoteAddr is loopback.
	recProxy := httptest.NewRecorder()
	proxyReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	proxyReq.RemoteAddr = "127.0.0.1:54321"
	proxyReq.Header.Set("X-Forwarded-Proto", "https")
	SetSessionCookies(recProxy, proxyReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{TrustProxy: true})
	for _, c := range recProxy.Result().Cookies() {
		assert.True(t, c.Secure, "expected Secure=true under trusted loopback X-Forwarded-Proto: https for %s", c.Name)
	}
	recUntrusted := httptest.NewRecorder()
	SetSessionCookies(recUntrusted, proxyReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{TrustProxy: false})
	for _, c := range recUntrusted.Result().Cookies() {
		assert.False(t, c.Secure, "expected Secure=false when TrustProxy=false for %s", c.Name)
	}

	// AuthenticateRequest succeeds while unexpired and advances last_seen_at.
	now = now.Add(5 * time.Minute)
	authedReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	authedReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: loginRes.SessionToken})
	ac, err := mgr.AuthenticateRequest(ctx, authedReq)
	require.NoError(t, err)
	require.Equal(t, admin.ID, ac.Admin.ID)
	require.Equal(t, loginRes.CSRFToken, ac.Session.CSRFToken)

	// Advance past expiry: AuthenticateRequest must reject and delete expired session.
	now = now.Add(2 * time.Hour)
	_, err = mgr.AuthenticateRequest(ctx, authedReq)
	require.ErrorIs(t, err, ErrUnauthenticated)
	remaining, err := st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Empty(t, remaining)
}

func TestTOTPFullLifecycleReplayAndRecoveryCodes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()

	pwd := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "secadmin", pwd)
	require.NoError(t, err)

	// 1. Setup generates encrypted secret (not yet enabled).
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	require.NoError(t, err)
	require.NotEmpty(t, setup.Secret)
	require.Contains(t, setup.OTPAuthURI, "otpauth://totp/Waygate:secadmin?")

	storedAdmin, err := st.GetAdminByID(ctx, admin.ID)
	require.NoError(t, err)
	require.False(t, storedAdmin.TOTPEnabled, "TOTP must remain disabled before confirmation")
	require.True(t, strings.HasPrefix(storedAdmin.TOTPSecretEnc, crypto.Version2Prefix), "TOTP secret must be encrypted at rest using v2 envelope")
	require.NotContains(t, storedAdmin.TOTPSecretEnc, setup.Secret)

	// 2. Enable rejects wrong code, accepts live code, returns 8 XXXX-XXXX-XXXX-XXXX recovery codes
	// and stores recovery_hashes_json encrypted at rest.
	_, err = mgr.EnableTOTP(ctx, admin.ID, "000000")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	setupCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	recoveryCodes, err := mgr.EnableTOTP(ctx, admin.ID, setupCode)
	require.NoError(t, err)
	require.Len(t, recoveryCodes, RecoveryCodeCount)
	for _, rc := range recoveryCodes {
		require.Len(t, rc, 19)
		require.Equal(t, byte('-'), rc[4])
		require.Equal(t, byte('-'), rc[9])
		require.Equal(t, byte('-'), rc[14])
		clean := strings.ReplaceAll(rc, "-", "")
		require.Len(t, clean, RecoveryCodeLength)
		for i := 0; i < len(clean); i++ {
			require.Contains(t, recoveryAlphabet, string(clean[i]))
		}
	}
	afterEnable, err := st.GetAdminByID(ctx, admin.ID)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(afterEnable.RecoveryHashesJSON, crypto.Version2Prefix), "recovery_hashes_json must be encrypted at rest using v2 envelope")
	require.NotContains(t, afterEnable.RecoveryHashesJSON, `"salt"`)

	// Re-running setup while enabled must fail closed.
	_, err = mgr.BeginTOTPSetup(ctx, admin.ID)
	require.ErrorIs(t, err, ErrTOTPAlreadyEnabled)

	// 3. Login returns pending challenge (no session issued yet!).
	chRes, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	require.NoError(t, err)
	require.False(t, chRes.Authenticated)
	require.True(t, chRes.TOTPRequired)
	require.NotEmpty(t, chRes.ChallengeToken)
	require.Empty(t, chRes.SessionToken)

	// Replaying the exact same time-step code used during EnableTOTP must be rejected.
	_, err = mgr.CompleteTOTP(ctx, chRes.ChallengeToken, setupCode, "198.51.100.10")
	require.ErrorIs(t, err, ErrTOTPReplay)

	// Advance 30s -> fresh TOTP code succeeds and consumes the challenge (single-use).
	now = now.Add(30 * time.Second)
	loginCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	fullRes, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, loginCode, "198.51.100.10")
	require.NoError(t, err)
	require.True(t, fullRes.Authenticated)
	require.NotEmpty(t, fullRes.SessionToken)

	// Reusing the already-consumed challenge token must fail.
	_, err = mgr.CompleteTOTP(ctx, chRes.ChallengeToken, loginCode, "198.51.100.10")
	require.ErrorIs(t, err, ErrInvalidChallenge)

	// New challenge at the same time step cannot replay loginCode!
	chRes2, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, chRes2.ChallengeToken, loginCode, "198.51.100.10")
	require.ErrorIs(t, err, ErrTOTPReplay)

	// 4. Recovery code works ONCE and is consumed atomically.
	rcRes, err := mgr.CompleteTOTP(ctx, chRes2.ChallengeToken, recoveryCodes[0], "198.51.100.10")
	require.NoError(t, err)
	require.True(t, rcRes.Authenticated)

	chRes3, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, chRes3.ChallengeToken, recoveryCodes[0], "198.51.100.10")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	// Expired challenge (>5m) fails closed.
	now = now.Add(6 * time.Minute)
	nextCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, chRes3.ChallengeToken, nextCode, "198.51.100.10")
	require.ErrorIs(t, err, ErrInvalidChallenge)

	// 5. Disable requires BOTH current password and valid TOTP/recovery code.
	require.ErrorIs(t, mgr.DisableTOTP(ctx, admin.ID, "wrong-password-1234", nextCode), ErrInvalidCredentials)
	require.ErrorIs(t, mgr.DisableTOTP(ctx, admin.ID, pwd, "000000"), ErrInvalidTOTPCode)
	require.NoError(t, mgr.DisableTOTP(ctx, admin.ID, pwd, recoveryCodes[1]))

	// Verify DB state cleared and zero secrets leaked to audit log.
	afterDisable, err := st.GetAdminByID(ctx, admin.ID)
	require.NoError(t, err)
	require.False(t, afterDisable.TOTPEnabled)
	require.Empty(t, afterDisable.TOTPSecretEnc)
	require.Equal(t, "[]", afterDisable.RecoveryHashesJSON)

	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	secrets := append([]string{pwd, setup.Secret, chRes.ChallengeToken, fullRes.SessionToken, fullRes.CSRFToken}, recoveryCodes...)
	for _, entry := range logs {
		blob := entry.Actor + " " + entry.Action + " " + entry.TargetKind + " " + entry.TargetID + " " + entry.MetaJSON
		for _, sec := range secrets {
			require.NotContains(t, blob, sec, "secret leaked into audit_log entry %d (%s)", entry.ID, entry.Action)
		}
	}
}

func TestCSRFValidation(t *testing.T) {
	t.Parallel()

	csrfTok, err := crypto.RandomToken(32)
	require.NoError(t, err)

	// Safe GET skips CSRF token check.
	getReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/nodes", nil)
	require.NoError(t, ValidateCSRF(getReq, csrfTok, false))

	// Valid same-origin POST with matching X-Waygate-CSRF passes.
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	okReq.Host = "127.0.0.1:8090"
	okReq.Header.Set("Origin", "http://127.0.0.1:8090")
	okReq.Header.Set("Sec-Fetch-Site", "same-origin")
	okReq.Header.Set(CSRFHeaderName, csrfTok)
	require.NoError(t, ValidateCSRF(okReq, csrfTok, false))

	// HTTPS proxy from loopback with trustProxy=true and default port normalization passes.
	httpsReq := httptest.NewRequest(http.MethodDelete, "http://admin.example.com/api/v1/users/1", nil)
	httpsReq.RemoteAddr = "127.0.0.1:54321"
	httpsReq.Host = "admin.example.com"
	httpsReq.Header.Set("X-Forwarded-Proto", "https")
	httpsReq.Header.Set("Origin", "https://admin.example.com:443")
	httpsReq.Header.Set("Sec-Fetch-Site", "same-origin")
	httpsReq.Header.Set(CSRFHeaderName, csrfTok)
	require.NoError(t, ValidateCSRF(httpsReq, csrfTok, true))

	// Same request with trustProxy=false must fail closed (untrusted X-Forwarded-Proto ignored).
	require.ErrorIs(t, ValidateCSRF(httpsReq, csrfTok, false), ErrCrossSiteRequest)

	// Missing / wrong CSRF token fails.
	noTok := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	noTok.Host = "127.0.0.1:8090"
	require.ErrorIs(t, ValidateCSRF(noTok, csrfTok, false), ErrInvalidCSRFToken)

	badTok := httptest.NewRequest(http.MethodPatch, "http://127.0.0.1:8090/api/v1/users/1", nil)
	badTok.Host = "127.0.0.1:8090"
	badTok.Header.Set(CSRFHeaderName, "wrong-token")
	require.ErrorIs(t, ValidateCSRF(badTok, csrfTok, false), ErrInvalidCSRFToken)

	// Cross-site Origin / null Origin / bad Sec-Fetch-Site / scheme mismatch / bad Referer all fail closed.
	crossCases := []struct {
		name       string
		origin     string
		sfs        string
		referer    string
		xfp        string
		remoteAddr string
		trustProxy bool
	}{
		{"cross-origin", "http://evil.example.com", "same-origin", "", "", "127.0.0.1:54321", false},
		{"null-origin", "null", "", "", "", "127.0.0.1:54321", false},
		{"scheme-downgrade", "http://127.0.0.1:8090", "same-origin", "", "https", "127.0.0.1:54321", true},
		{"non-loopback-xfp-spoof", "https://127.0.0.1:8090", "same-origin", "", "https", "198.51.100.10:54321", true},
		{"sfs-cross-site", "http://127.0.0.1:8090", "cross-site", "", "", "127.0.0.1:54321", false},
		{"sfs-same-site", "http://127.0.0.1:8090", "same-site", "", "", "127.0.0.1:54321", false},
		{"cross-referer", "", "", "http://evil.example.com/pwn", "", "127.0.0.1:54321", false},
	}
	for _, tc := range crossCases {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
		r.Host = "127.0.0.1:8090"
		r.RemoteAddr = tc.remoteAddr
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.sfs != "" {
			r.Header.Set("Sec-Fetch-Site", tc.sfs)
		}
		if tc.referer != "" {
			r.Header.Set("Referer", tc.referer)
		}
		if tc.xfp != "" {
			r.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		r.Header.Set(CSRFHeaderName, csrfTok)
		require.ErrorIs(t, ValidateCSRF(r, csrfTok, tc.trustProxy), ErrCrossSiteRequest, tc.name)
	}

	// Duplicate Origin headers and empty Origin header must fail closed.
	dupOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	dupOrigin.Host = "127.0.0.1:8090"
	dupOrigin.Header.Add("Origin", "http://127.0.0.1:8090")
	dupOrigin.Header.Add("Origin", "http://evil.example.com")
	dupOrigin.Header.Set(CSRFHeaderName, csrfTok)
	require.ErrorIs(t, ValidateCSRF(dupOrigin, csrfTok, false), ErrCrossSiteRequest)

	emptyOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	emptyOrigin.Host = "127.0.0.1:8090"
	emptyOrigin.Header["Origin"] = []string{""}
	emptyOrigin.Header.Set(CSRFHeaderName, csrfTok)
	require.ErrorIs(t, ValidateCSRF(emptyOrigin, csrfTok, false), ErrCrossSiteRequest)
}

func TestRateLimiterBoundsAndEviction(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	rl := NewRateLimiter(RateLimiterConfig{
		Limit:      3,
		Window:     time.Minute,
		MaxEntries: 4,
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	})

	for i := 0; i < 3; i++ {
		ok, _ := rl.Allow("192.0.2.1")
		require.True(t, ok, "attempt %d should be allowed", i+1)
	}
	ok, retry := rl.Allow("192.0.2.1")
	require.False(t, ok)
	require.Positive(t, retry)

	// Bounded memory: inserting 20 distinct IPs must never exceed MaxEntries=4.
	for i := 2; i <= 20; i++ {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()
		key := "192.0.2." + string(rune('a'+i%26)) + string(rune('0'+i%10))
		_, _ = rl.Allow(key)
		require.LessOrEqual(t, rl.Len(), 4)
	}

	// Advance window and confirm original IP is allowed again.
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	ok, _ = rl.Allow("192.0.2.1")
	require.True(t, ok)

	// ClientIP ignores spoofed X-Forwarded-For by default.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	req.RemoteAddr = "198.51.100.25:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	require.Equal(t, "198.51.100.25", ClientIP(req, false))
}

func TestAuditRedaction(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)

	logger := NewAuditLogger(st, nil)
	ctx := context.Background()

	secretPwd := newTestPassword(t)
	secretTok, err := crypto.RandomToken(24)
	require.NoError(t, err)
	secretEnc := "v1:ciphertextpayloadshouldneverappear"
	secretURI := "vless://11111111-2222-4333-8444-555555555555@198.51.100.5:443?security=reality#test"
	secretSocks5hURI := "socks5h://proxy.example.com:1080"
	secretSocks5hAuthURI := "socks5h://proxyuser:secretpass@proxy.example.com:1080"

	err = logger.Record(ctx, "admin", "test.redact", "user", "42", map[string]any{
		"username":       "alice",
		"password":       secretPwd,
		"token":          secretTok,
		"config_enc":     secretEnc,
		"raw_input":      secretURI,
		"nested":         map[string]any{"api_key": secretTok, "safe": "ok", "uri_leak": secretURI, "socks5h_uri": secretSocks5hURI, "socks5h_auth": secretSocks5hAuthURI},
		"recovery_codes": []string{"ABCD-EFGH"},
	})
	require.NoError(t, err)

	entries, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "test.redact", Limit: 10})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	meta := entries[0].MetaJSON
	for _, forbidden := range []string{secretPwd, secretTok, secretEnc, secretURI, secretSocks5hURI, secretSocks5hAuthURI, "ABCD-EFGH"} {
		require.NotContains(t, meta, forbidden)
	}
	var parsedMeta map[string]any
	require.NoError(t, json.Unmarshal([]byte(meta), &parsedMeta))
	assert.Equal(t, "alice", parsedMeta["username"])
	nestedMeta, ok := parsedMeta["nested"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "ok", nestedMeta["safe"])
}

func TestIsSecureRequestAndSecureCookiesPolicy(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		remoteAddr string
		tls        bool
		xfpHeaders []string
		trustProxy bool
		want       bool
	}{
		{"direct-tls-untrusted", "198.51.100.10:1234", true, nil, false, true},
		{"xfp-ignored-when-trustProxy-false", "127.0.0.1:1234", false, []string{"https"}, false, false},
		{"xfp-ignored-from-non-loopback", "198.51.100.10:1234", false, []string{"https"}, true, false},
		{"loopback-v4-single-https", "127.0.0.1:1234", false, []string{"https"}, true, true},
		{"loopback-v6-single-https", "[::1]:1234", false, []string{"HTTPS"}, true, true},
		{"downgrade-prevented-rightmost-wins", "127.0.0.1:1234", false, []string{"http, https"}, true, true},
		{"spoof-upgrade-blocked-rightmost-http", "127.0.0.1:1234", false, []string{"https, http"}, true, false},
		{"multi-header-last-line-https", "127.0.0.1:1234", false, []string{"http", "https"}, true, true},
		{"multi-header-last-line-http", "127.0.0.1:1234", false, []string{"https", "http"}, true, false},
		{"multi-header-last-line-comma-https", "127.0.0.1:1234", false, []string{"http", "http, https"}, true, true},
		{"multi-header-trailing-empty-fail-closed", "127.0.0.1:1234", false, []string{"https", ""}, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
			r.RemoteAddr = tc.remoteAddr
			if tc.tls {
				r.TLS = &tls.ConnectionState{}
			}
			for _, v := range tc.xfpHeaders {
				r.Header.Add("X-Forwarded-Proto", v)
			}
			require.Equal(t, tc.want, IsSecureRequest(r, tc.trustProxy))
		})
	}

	// Verify ValidateSameOrigin uses rightmost X-Forwarded-Proto under trusted loopback proxy.
	reqDowngrade := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqDowngrade.RemoteAddr = "127.0.0.1:50000"
	reqDowngrade.Host = "admin.example.com"
	reqDowngrade.Header.Add("X-Forwarded-Proto", "http")
	reqDowngrade.Header.Add("X-Forwarded-Proto", "http, https")
	reqDowngrade.Header.Set("Origin", "https://admin.example.com")
	reqDowngrade.Header.Set("Sec-Fetch-Site", "same-origin")
	require.NoError(t, ValidateSameOrigin(reqDowngrade, true))

	// Verify SecureCookies policy: always / never / auto across set and clear helpers.
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	plainReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	plainReq.RemoteAddr = "127.0.0.1:50001"
	tlsReq := httptest.NewRequest(http.MethodPost, "https://admin.example.com/api/v1/auth/login", nil)
	tlsReq.TLS = &tls.ConnectionState{}

	recAlways := httptest.NewRecorder()
	SetSessionCookies(recAlways, plainReq, "tok", "csrf", now.Add(time.Hour), now, CookieOptions{SecurePolicy: SecureCookiesAlways})
	for _, c := range recAlways.Result().Cookies() {
		assert.True(t, c.Secure, "SecurePolicy=always must force Secure=true on %s", c.Name)
	}

	recNever := httptest.NewRecorder()
	SetSessionCookies(recNever, tlsReq, "tok", "csrf", now.Add(time.Hour), now, CookieOptions{SecurePolicy: SecureCookiesNever})
	for _, c := range recNever.Result().Cookies() {
		assert.False(t, c.Secure, "SecurePolicy=never must force Secure=false on %s", c.Name)
	}

	recClearAlways := httptest.NewRecorder()
	ClearSessionCookies(recClearAlways, plainReq, CookieOptions{SecurePolicy: SecureCookiesAlways})
	for _, c := range recClearAlways.Result().Cookies() {
		assert.True(t, c.Secure, "cookie=%s", c.Name)
		assert.Equal(t, -1, c.MaxAge, "cookie=%s", c.Name)
	}
}

func TestClientIPMultiHeaderXFF(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		remoteAddr string
		xffHeaders []string
		xriHeaders []string
		trustProxy bool
		want       string
	}{
		{
			name:       "untrusted-proxy-ignores-multi-xff",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1", "198.51.100.50"},
			trustProxy: false,
			want:       "127.0.0.1",
		},
		{
			name:       "non-loopback-remote-ignores-xff",
			remoteAddr: "198.51.100.25:54321",
			xffHeaders: []string{"203.0.113.1", "203.0.113.2"},
			trustProxy: true,
			want:       "198.51.100.25",
		},
		{
			name:       "loopback-multi-xff-lines-takes-last-line",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.99", "198.51.100.42"},
			trustProxy: true,
			want:       "198.51.100.42",
		},
		{
			name:       "loopback-multi-xff-lines-rightmost-token-on-last-line",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.10", "203.0.113.20, 198.51.100.77"},
			trustProxy: true,
			want:       "198.51.100.77",
		},
		{
			name:       "ipv6-loopback-multi-xff-lines",
			remoteAddr: "[::1]:54321",
			xffHeaders: []string{"2001:db8::1", "2001:db8::99"},
			trustProxy: true,
			want:       "2001:db8::/64",
		},
		{
			name:       "ipv6-distinct-64-prefixes-rightmost-wins",
			remoteAddr: "[::1]:54321",
			xffHeaders: []string{"2001:db8:0:1::1", "2001:db8:0:2::99"},
			trustProxy: true,
			want:       "2001:db8:0:2::/64",
		},
		{
			name:       "ipv6-direct-remote-bucketed-to-64",
			remoteAddr: "[2001:db8:abcd:1::42]:54321",
			trustProxy: false,
			want:       "2001:db8:abcd:1::/64",
		},
		{
			name:       "ipv4-mapped-ipv6-unmapped-not-bucketed-to-64",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"::ffff:198.51.100.77"},
			trustProxy: true,
			want:       "198.51.100.77",
		},
		{
			name:       "rightmost-untrusted-xff-takes-precedence-over-x-real-ip",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1, 203.0.113.2"},
			xriHeaders: []string{"198.51.100.44"},
			trustProxy: true,
			want:       "203.0.113.2",
		},
		{
			name:       "invalid-x-real-ip-falls-back-to-rightmost-xff",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1, 198.51.100.66"},
			xriHeaders: []string{"not-an-ip", "fe80::1%eth0"},
			trustProxy: true,
			want:       "198.51.100.66",
		},
		{
			name:       "x-real-ip-ignored-when-untrusted",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"198.51.100.44"},
			trustProxy: false,
			want:       "127.0.0.1",
		},
		{
			name:       "x-real-ip-ignored-when-non-loopback",
			remoteAddr: "198.51.100.25:54321",
			xriHeaders: []string{"203.0.113.44"},
			trustProxy: true,
			want:       "198.51.100.25",
		},
		{
			name:       "zoned-ip-stops-fail-closed",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"198.51.100.55, fe80::1%eth0"},
			trustProxy: true,
			want:       "127.0.0.1",
		},
		{
			name:       "malformed-rightmost-xff-stops-fail-closed",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1, unknown"},
			trustProxy: true,
			want:       "127.0.0.1",
		},
		{
			name:       "multi-x-real-ip-takes-last",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"203.0.113.1", "198.51.100.88"},
			trustProxy: true,
			want:       "198.51.100.88",
		},
		{
			name:       "multi-x-real-ip-invalid-last-does-not-fall-back-to-earlier-spoofed",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"203.0.113.1", "invalid"},
			xffHeaders: []string{"198.51.100.66"},
			trustProxy: true,
			want:       "198.51.100.66",
		},
		{
			name:       "multi-x-real-ip-zoned-last-without-xff-falls-back-to-remote",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"203.0.113.1", "fe80::1%eth0"},
			trustProxy: true,
			want:       "127.0.0.1",
		},
		{
			name:       "multi-x-real-ip-empty-last-without-xff-falls-back-to-remote",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"203.0.113.1", ""},
			trustProxy: true,
			want:       "127.0.0.1",
		},
		{
			name:       "trailing-empty-xff-token-stops-fail-closed",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1, "},
			trustProxy: true,
			want:       "127.0.0.1",
		},
		{
			name:       "trailing-empty-xff-header-stops-fail-closed",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1", ""},
			trustProxy: true,
			want:       "127.0.0.1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
			req.RemoteAddr = tc.remoteAddr
			for _, h := range tc.xffHeaders {
				req.Header.Add("X-Forwarded-For", h)
			}
			for _, h := range tc.xriHeaders {
				req.Header.Add("X-Real-IP", h)
			}
			require.Equal(t, tc.want, ClientIP(req, tc.trustProxy))
		})
	}
}

func TestTrustedProxiesCIDRs(t *testing.T) {
	t.Parallel()

	wgProxies := []netip.Prefix{
		netip.MustParsePrefix("10.250.0.0/24"),
		netip.MustParsePrefix("fd00:db8::/48"),
	}
	emptyProxies := []netip.Prefix{}

	// 1. ClientIP honors X-Real-IP / X-Forwarded-For from peers inside custom trusted_proxies CIDRs.
	reqWG := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqWG.RemoteAddr = "10.250.0.5:54321"
	reqWG.Header.Set("X-Real-IP", "198.51.100.77")
	assert.Equal(t, "198.51.100.77", ClientIP(reqWG, true, wgProxies...))
	// Without custom CIDRs (default loopback), wg0 peer is ignored.
	assert.Equal(t, "10.250.0.5", ClientIP(reqWG, true))
	// With trustProxy=false, headers are ignored even inside custom CIDRs.
	assert.Equal(t, "10.250.0.5", ClientIP(reqWG, false, wgProxies...))

	// IPv4-mapped IPv6 peer from dual-stack [::] listener matches IPv4 CIDR after Unmap().
	reqDualStack := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqDualStack.RemoteAddr = "[::ffff:10.250.0.5]:54321"
	reqDualStack.Header.Set("X-Forwarded-For", "203.0.113.10, 198.51.100.88")
	assert.Equal(t, "198.51.100.88", ClientIP(reqDualStack, true, wgProxies...))

	// IPv6 ULA proxy peer matches IPv6 CIDR.
	reqULA := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqULA.RemoteAddr = "[fd00:db8::9]:54321"
	reqULA.Header.Set("X-Real-IP", "2001:db8:cafe:1::42")
	assert.Equal(t, "2001:db8:cafe:1::/64", ClientIP(reqULA, true, wgProxies...))

	// Peer outside custom CIDRs (including loopback if not listed) is NOT trusted.
	reqLoopback := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:54321"
	reqLoopback.Header.Set("X-Real-IP", "198.51.100.77")
	assert.Equal(t, "127.0.0.1", ClientIP(reqLoopback, true, wgProxies...))
	// Explicit non-nil empty trustedProxies fails closed (trusts no peer, not even loopback).
	assert.Equal(t, "127.0.0.1", ClientIP(reqLoopback, true, emptyProxies...))

	// 2. IsSecureRequest, ValidateSameOrigin, ValidateCSRF, and ResolveSecureCookie honor trusted_proxies.
	csrfTok := "test-csrf-token-1234"
	reqProxyHTTPS := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/nodes", nil)
	reqProxyHTTPS.RemoteAddr = "10.250.0.5:50000"
	reqProxyHTTPS.Host = "admin.example.com"
	reqProxyHTTPS.Header.Set("X-Forwarded-Proto", "https")
	reqProxyHTTPS.Header.Set("Origin", "https://admin.example.com")
	reqProxyHTTPS.Header.Set("Sec-Fetch-Site", "same-origin")
	reqProxyHTTPS.Header.Set(CSRFHeaderName, csrfTok)

	assert.True(t, IsSecureRequest(reqProxyHTTPS, true, wgProxies...))
	assert.False(t, IsSecureRequest(reqProxyHTTPS, true))
	assert.False(t, IsSecureRequest(reqProxyHTTPS, true, emptyProxies...))
	assert.True(t, ResolveSecureCookie(reqProxyHTTPS, CookieOptions{
		SecurePolicy:   SecureCookiesAuto,
		TrustProxy:     true,
		TrustedProxies: wgProxies,
	}))
	assert.False(t, ResolveSecureCookie(reqProxyHTTPS, CookieOptions{
		SecurePolicy:   SecureCookiesAuto,
		TrustProxy:     true,
		TrustedProxies: emptyProxies,
	}))

	require.NoError(t, ValidateSameOrigin(reqProxyHTTPS, true, wgProxies...))
	require.NoError(t, ValidateCSRF(reqProxyHTTPS, csrfTok, true, wgProxies...))
	require.ErrorIs(t, ValidateSameOrigin(reqProxyHTTPS, true), ErrCrossSiteRequest)
	require.ErrorIs(t, ValidateCSRF(reqProxyHTTPS, csrfTok, true, emptyProxies...), ErrCrossSiteRequest)

	// Spoofed HTTP Origin while trusted proxy reports HTTPS is still blocked.
	reqCrossScheme := reqProxyHTTPS.Clone(reqProxyHTTPS.Context())
	reqCrossScheme.Header.Set("Origin", "http://admin.example.com")
	require.ErrorIs(t, ValidateSameOrigin(reqCrossScheme, true, wgProxies...), ErrCrossSiteRequest)

	// 3. Multi-hop X-Forwarded-For peels intermediate trusted proxies right-to-left
	// without trusting client-spoofed left-most entries.
	multiHopProxies := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.250.0.0/24"),
	}
	reqMultiHop := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqMultiHop.RemoteAddr = "127.0.0.1:54321"
	reqMultiHop.Header.Add("X-Forwarded-For", "203.0.113.1, 198.51.100.42")
	reqMultiHop.Header.Add("X-Forwarded-For", "10.250.0.2")
	assert.Equal(t, "198.51.100.42", ClientIP(reqMultiHop, true, multiHopProxies...))

	// IPv4-mapped intermediate proxy hop in XFF is unmapped and peeled too.
	reqMappedHop := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqMappedHop.RemoteAddr = "127.0.0.1:54321"
	reqMappedHop.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.43, ::ffff:10.250.0.2")
	assert.Equal(t, "198.51.100.43", ClientIP(reqMappedHop, true, multiHopProxies...))

	// When every hop in XFF is a trusted proxy, fall back to the earliest trusted hop.
	reqAllTrusted := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqAllTrusted.RemoteAddr = "127.0.0.1:54321"
	reqAllTrusted.Header.Set("X-Forwarded-For", "10.250.0.5, 10.250.0.2")
	assert.Equal(t, "10.250.0.5", ClientIP(reqAllTrusted, true, multiHopProxies...))

	// 4. Multi-hop X-Real-IP set to an intermediate trusted proxy IP falls through to XFF
	// instead of collapsing all clients into the proxy IP bucket.
	reqXRIHop := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqXRIHop.RemoteAddr = "127.0.0.1:54321"
	reqXRIHop.Header.Set("X-Real-IP", "10.250.0.2")
	reqXRIHop.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.70, 10.250.0.2")
	assert.Equal(t, "198.51.100.70", ClientIP(reqXRIHop, true, multiHopProxies...))

	// IPv4-mapped trusted proxy IP in X-Real-IP also falls through to XFF.
	reqXRIMappedHop := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqXRIMappedHop.RemoteAddr = "127.0.0.1:54321"
	reqXRIMappedHop.Header.Set("X-Real-IP", "::ffff:10.250.0.2")
	reqXRIMappedHop.Header.Set("X-Forwarded-For", "203.0.113.1, 198.51.100.71, 10.250.0.2")
	assert.Equal(t, "198.51.100.71", ClientIP(reqXRIMappedHop, true, multiHopProxies...))

	// When X-Real-IP is a trusted proxy and XFF is absent, fall back to X-Real-IP.
	reqXRINoXFF := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqXRINoXFF.RemoteAddr = "127.0.0.1:54321"
	reqXRINoXFF.Header.Set("X-Real-IP", "10.250.0.2")
	assert.Equal(t, "10.250.0.2", ClientIP(reqXRINoXFF, true, multiHopProxies...))

	// 5. Empty, malformed, host:port, or zoned tokens in XFF stop fail-closed at the
	// trust boundary rather than walking past into attacker-supplied leftmost entries.
	for _, badXFF := range []string{
		"203.0.113.1, unknown, 10.250.0.2",
		"203.0.113.1, 198.51.100.77:54321, 10.250.0.2",
		"203.0.113.1, fe80::1%eth0, 10.250.0.2",
		"203.0.113.1, , 10.250.0.2",
	} {
		reqBadHop := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
		reqBadHop.RemoteAddr = "127.0.0.1:54321"
		reqBadHop.Header.Set("X-Forwarded-For", badXFF)
		assert.Equal(t, "10.250.0.2", ClientIP(reqBadHop, true, multiHopProxies...), "XFF=%q", badXFF)
	}

	reqEmptyHopLine := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqEmptyHopLine.RemoteAddr = "127.0.0.1:54321"
	reqEmptyHopLine.Header.Add("X-Forwarded-For", "203.0.113.1")
	reqEmptyHopLine.Header.Add("X-Forwarded-For", "")
	reqEmptyHopLine.Header.Add("X-Forwarded-For", "10.250.0.2")
	assert.Equal(t, "10.250.0.2", ClientIP(reqEmptyHopLine, true, multiHopProxies...))

	// Legitimate client sending a trailing comma before edge/local proxy hops still resolves the real client IP.
	reqClientTrailingComma := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login", nil)
	reqClientTrailingComma.RemoteAddr = "127.0.0.1:54321"
	reqClientTrailingComma.Header.Set("X-Forwarded-For", "203.0.113.1, , 198.51.100.70, 10.250.0.2")
	assert.Equal(t, "198.51.100.70", ClientIP(reqClientTrailingComma, true, multiHopProxies...))

	// Non-canonical unmasked CIDR and /0 catch-all CIDRs passed directly fail closed (ignored).
	for _, badProxy := range []netip.Prefix{
		netip.MustParsePrefix("10.250.0.5/24"),
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	} {
		assert.Equal(t, "10.250.0.5", ClientIP(reqWG, true, badProxy), "prefix=%s", badProxy)
		assert.False(t, IsSecureRequest(reqProxyHTTPS, true, badProxy), "prefix=%s", badProxy)
		assert.Equal(t, "fd00:db8::/64", ClientIP(reqULA, true, badProxy), "prefix=%s", badProxy)
	}
}

func TestTOTPEnableDisableRevokesAllSessionsAndRotates(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 2, 15, 10, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()

	admin, pwd := seedCachedAuthAdmin(t, st, "rotadmin", now)

	// Create two active sessions (e.g., caller + stolen session).
	s1, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.10")
	require.NoError(t, err)
	s2, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.20")
	require.NoError(t, err)

	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	require.NoError(t, err)
	code1, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)

	recoveryCodes, rotatedOnEnable, err := mgr.EnableTOTPAndRotateSession(ctx, admin.ID, code1)
	require.NoError(t, err)
	require.Len(t, recoveryCodes, RecoveryCodeCount)
	require.NotNil(t, rotatedOnEnable)
	require.NotEmpty(t, rotatedOnEnable.SessionToken)
	require.NotEmpty(t, rotatedOnEnable.CSRFToken)

	// Both prior sessions must be revoked; only the rotated session remains valid.
	for _, oldTok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		_, err := mgr.AuthenticateRequest(ctx, req)
		require.ErrorIs(t, err, ErrUnauthenticated)
	}
	reqFresh := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedOnEnable.SessionToken})
	ac, err := mgr.AuthenticateRequest(ctx, reqFresh)
	require.NoError(t, err)
	require.True(t, ac.Admin.TOTPEnabled)

	storedSessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Len(t, storedSessions, 1)

	// Create a second session via TOTP login, then disable TOTP and verify all prior sessions are revoked.
	now = now.Add(30 * time.Second)
	chRes, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.30")
	require.NoError(t, err)
	code2, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	s4, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, code2, "192.0.2.30")
	require.NoError(t, err)

	rotatedOnDisable, err := mgr.DisableTOTPAndRotateSession(ctx, admin.ID, pwd, recoveryCodes[0])
	require.NoError(t, err)
	require.NotNil(t, rotatedOnDisable)
	require.NotEmpty(t, rotatedOnDisable.SessionToken)
	require.NotEqual(t, rotatedOnEnable.SessionToken, rotatedOnDisable.SessionToken)

	for _, oldTok := range []string{rotatedOnEnable.SessionToken, s4.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		_, err := mgr.AuthenticateRequest(ctx, req)
		require.ErrorIs(t, err, ErrUnauthenticated)
	}
	reqFresh2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedOnDisable.SessionToken})
	ac2, err := mgr.AuthenticateRequest(ctx, reqFresh2)
	require.NoError(t, err)
	require.False(t, ac2.Admin.TOTPEnabled)

	storedSessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Len(t, storedSessions, 1)
}

func TestArgon2ConcurrencySemaphoreAndErrAuthBusy(t *testing.T) {
	ctx := context.Background()
	pwd := newTestPassword(t)

	// Already-canceled context must fail immediately with ErrAuthBusy.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, err := HashPasswordContext(canceledCtx, pwd)
	require.ErrorIs(t, err, ErrAuthBusy)

	validHash, err := HashPassword(pwd)
	require.NoError(t, err)
	_, err = VerifyPasswordContext(canceledCtx, pwd, validHash)
	require.ErrorIs(t, err, ErrAuthBusy)

	// Verify independent managers created without an active override receive distinct
	// per-manager semaphores (not the shared package-level defaultArgon2Sem).
	t.Run("independent_default_semaphores", func(t *testing.T) {
		stIso := openTestStore(t)
		mgrA, err := NewManager(ManagerConfig{
			Store:         stIso,
			Cipher:        newTestBox(t),
			SessionTTL:    time.Hour,
			SessionMaxTTL: 6 * time.Hour,
		})
		require.NoError(t, err)
		mgrB, err := NewManager(ManagerConfig{
			Store:         stIso,
			Cipher:        newTestBox(t),
			SessionTTL:    time.Hour,
			SessionMaxTTL: 6 * time.Hour,
		})
		require.NoError(t, err)
		assert.Equal(t, 6*time.Hour, mgrA.SessionMaxTTL())
		assert.Equal(t, DefaultArgon2MaxConcurrency, cap(mgrA.hashSem))
		assert.Equal(t, DefaultArgon2MaxConcurrency, cap(mgrB.hashSem))
		assert.NotEqual(t, mgrA.hashSem, mgrB.hashSem)
		assert.NotEqual(t, mgrA.hashSem, getDefaultArgon2Sem())
	})

	// Deterministic saturation test via SetArgon2MaxConcurrency(1).
	restore := SetArgon2MaxConcurrency(1)
	defer restore()
	sem := getDefaultArgon2Sem()
	sem <- struct{}{} // occupy the sole slot
	releasedDefault := false
	defer func() {
		if !releasedDefault {
			<-sem
		}
	}()

	shortCtx, shortCancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer shortCancel()
	_, err = HashPasswordContext(shortCtx, pwd)
	require.ErrorIs(t, err, ErrAuthBusy)

	shortCtx2, shortCancel2 := context.WithTimeout(ctx, 20*time.Millisecond)
	defer shortCancel2()
	_, err = VerifyPasswordContext(shortCtx2, pwd, validHash)
	require.ErrorIs(t, err, ErrAuthBusy)

	<-sem // release slot
	releasedDefault = true
	ok, err := VerifyPasswordContext(ctx, pwd, validHash)
	require.NoError(t, err)
	require.True(t, ok)

	// Manager-level bounded concurrency semaphore propagates ErrAuthBusy across
	// Login (known + unknown user), CreateAdmin, ResetAdminPassword, and DisableTOTP.
	st := openTestStore(t)
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		Now:                  func() time.Time { return now },
		Argon2MaxConcurrency: 1,
		Argon2AcquireTimeout: 20 * time.Millisecond,
	})
	require.NoError(t, err)

	// Eager dummy hash initialization in NewManager must already be populated.
	require.NotEmpty(t, dummyHashVal, "expected dummyHashVal to be eagerly initialized by NewManager")
	_, initializedNow := ensureDummyHash()
	require.False(t, initializedNow, "ensureDummyHash must not re-run after NewManager eager initialization")

	adm, err := mgr.CreateAdmin(ctx, "semadmin", pwd)
	require.NoError(t, err)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	totpCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.EnableTOTP(ctx, adm.ID, totpCode)
	require.NoError(t, err)

	// Occupy Manager's sole semaphore slot and verify every password-hashing entrypoint returns ErrAuthBusy.
	mgr.hashSem <- struct{}{}
	releasedMgr := false
	defer func() {
		if !releasedMgr {
			<-mgr.hashSem
		}
	}()
	_, err = mgr.Login(ctx, "semadmin", pwd, "192.0.2.1")
	require.ErrorIs(t, err, ErrAuthBusy)
	_, err = mgr.Login(ctx, "unknown-user", pwd, "192.0.2.1")
	require.ErrorIs(t, err, ErrAuthBusy)
	_, err = mgr.CreateAdmin(ctx, "otheradmin", pwd)
	require.ErrorIs(t, err, ErrAuthBusy)
	require.ErrorIs(t, mgr.ResetAdminPassword(ctx, adm.ID, newTestPassword(t)), ErrAuthBusy)
	require.ErrorIs(t, mgr.DisableTOTP(ctx, adm.ID, pwd, totpCode), ErrAuthBusy)
	<-mgr.hashSem
	releasedMgr = true

	// Once slot is free, unknown user fails with ErrInvalidCredentials and known user succeeds.
	_, err = mgr.Login(ctx, "unknown-user", pwd, "192.0.2.1")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	res, err := mgr.Login(ctx, "semadmin", pwd, "192.0.2.1")
	require.NoError(t, err)
	require.True(t, res.TOTPRequired)

	// Concurrent burst under -race with bounded concurrency=2 all succeed cleanly
	// when given an explicit acquire timeout large enough for 3 serialized Argon2id waves.
	burstMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		Now:                  func() time.Time { return now },
		Argon2MaxConcurrency: 2,
		Argon2AcquireTimeout: 30 * time.Second,
	})
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			loginRes, loginErr := burstMgr.Login(ctx, "semadmin", pwd, "192.0.2.2")
			if loginErr != nil {
				errs <- fmt.Errorf("burst login: %w", loginErr)
				return
			}
			if !loginRes.TOTPRequired {
				errs <- fmt.Errorf("burst login: expected TOTPRequired=true, got %+v", loginRes)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for burstErr := range errs {
		require.NoError(t, burstErr)
	}
}

func TestArgon2DefaultAcquireTimeoutEnforcesErrAuthBusy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	box := newTestBox(t)

	// Zero-config ManagerConfig (Argon2AcquireTimeout == 0) must default to DefaultArgon2AcquireTimeout.
	mgr, err := NewManager(ManagerConfig{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)
	require.Equal(t, DefaultArgon2AcquireTimeout, mgr.hashAcquireTimeout)
	require.Equal(t, DefaultArgon2MaxConcurrency, cap(mgr.hashSem))

	// Negative Argon2AcquireTimeout must also default to DefaultArgon2AcquireTimeout.
	negMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               box,
		Now:                  func() time.Time { return now },
		Argon2AcquireTimeout: -5 * time.Second,
	})
	require.NoError(t, err)
	require.Equal(t, DefaultArgon2AcquireTimeout, negMgr.hashAcquireTimeout)

	pwd := newTestPassword(t)
	_, err = mgr.CreateAdmin(ctx, "timeoutadmin", pwd)
	require.NoError(t, err)

	// Saturate all slots of the default semaphore and call Login with a deadline-less
	// context.Background() to prove zero-config Manager fails fast with ErrAuthBusy
	// instead of blocking indefinitely.
	slots := cap(mgr.hashSem)
	occupied := 0
	releaseAll := func() {
		for occupied > 0 {
			<-mgr.hashSem
			occupied--
		}
	}
	defer releaseAll()
	for range slots {
		mgr.hashSem <- struct{}{}
		occupied++
	}

	start := time.Now()
	_, err = mgr.Login(ctx, "timeoutadmin", pwd, "192.0.2.40")
	elapsed := time.Since(start)
	releaseAll()

	require.ErrorIs(t, err, ErrAuthBusy)
	require.GreaterOrEqual(t, elapsed, DefaultArgon2AcquireTimeout/2)
	require.LessOrEqual(t, elapsed, DefaultArgon2AcquireTimeout+2*time.Second)

	// Once semaphore slots are released, Login succeeds normally.
	res, err := mgr.Login(ctx, "timeoutadmin", pwd, "192.0.2.40")
	require.NoError(t, err)
	require.True(t, res.Authenticated)
}

func TestPersistentTOTPReplayAcrossRestartAndChallengeRevocation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dsn := storetest.NewSchemaDSN(t)
	box := newTestBox(t)

	var clockMu sync.Mutex
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	st1, err := store.Open(ctx, store.OpenOptions{DSN: dsn, MaxConns: 4, MinConns: 0, AutoMigrate: true})
	require.NoError(t, err)
	st1Closed := false
	defer func() {
		if !st1Closed {
			_ = st1.Close()
		}
	}()

	mgr1, err := NewManager(ManagerConfig{
		Store:        st1,
		Cipher:       box,
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Now:          nowFn,
	})
	require.NoError(t, err)

	adm, pwd := seedCachedAuthAdmin(t, st1, "persistadmin", now)
	setup, err := mgr1.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	step0Code, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr1.EnableTOTP(ctx, adm.ID, step0Code)
	require.NoError(t, err)

	// Advance 30s and complete login #1.
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step1Code, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	ch1, err := mgr1.Login(ctx, "persistadmin", pwd, "198.51.100.1")
	require.NoError(t, err)
	_, err = mgr1.CompleteTOTP(ctx, ch1.ChallengeToken, step1Code, "198.51.100.1")
	require.NoError(t, err)
	st1Closed = true
	require.NoError(t, st1.Close())

	// Simulate full process restart: reopen PostgreSQL pool and construct a brand-new Manager (empty in-memory replay map).
	st2, err := store.Open(ctx, store.OpenOptions{DSN: dsn, MaxConns: 4, MinConns: 0, AutoMigrate: true})
	require.NoError(t, err)
	defer func() { _ = st2.Close() }()
	mgr2, err := NewManager(ManagerConfig{
		Store:        st2,
		Cipher:       box,
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Now:          nowFn,
	})
	require.NoError(t, err)

	chRestart, err := mgr2.Login(ctx, "persistadmin", pwd, "198.51.100.1")
	require.NoError(t, err)

	// Replaying step1Code across restart MUST be rejected by persisted totp_last_step.
	_, err = mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step1Code, "198.51.100.1")
	require.ErrorIs(t, err, ErrTOTPReplay)
	// Replaying earlier step0Code (still in ±1 skew window) MUST also be rejected.
	_, err = mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step0Code, "198.51.100.1")
	require.ErrorIs(t, err, ErrTOTPReplay)

	// Next step (+30s) succeeds.
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step2Code, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	res, err := mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step2Code, "198.51.100.1")
	require.NoError(t, err)
	require.True(t, res.Authenticated)

	// Challenge revocation on ResetAdminPassword.
	chBeforeReset, err := mgr2.Login(ctx, "persistadmin", pwd, "198.51.100.2")
	require.NoError(t, err)
	require.True(t, chBeforeReset.TOTPRequired)
	newPwd := newTestPassword(t)
	require.NoError(t, mgr2.ResetAdminPassword(ctx, adm.ID, newPwd))

	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step3Code, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	_, err = mgr2.CompleteTOTP(ctx, chBeforeReset.ChallengeToken, step3Code, "198.51.100.2")
	require.ErrorIs(t, err, ErrInvalidChallenge)

	// Challenge revocation on DisableTOTP.
	chBeforeDisable, err := mgr2.Login(ctx, "persistadmin", newPwd, "198.51.100.3")
	require.NoError(t, err)
	require.True(t, chBeforeDisable.TOTPRequired)
	require.NoError(t, mgr2.DisableTOTP(ctx, adm.ID, newPwd, step3Code))

	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step4Code, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	_, err = mgr2.CompleteTOTP(ctx, chBeforeDisable.ChallengeToken, step4Code, "198.51.100.3")
	require.ErrorIs(t, err, ErrInvalidChallenge)
}

// nonPersistentAuthStore wraps *store.Store without exposing AdvanceAdminTOTPLastStep
// to verify graceful fallback to the in-memory TOTP replay guard for mock stores.
type nonPersistentAuthStore struct {
	Store
}

func TestTOTPReplayFallbackWithoutPersistentStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Store:  nonPersistentAuthStore{Store: st},
		Cipher: newTestBox(t),
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)

	adm, pwd := seedCachedAuthAdmin(t, st, "fallbackadmin", now)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	code, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.EnableTOTP(ctx, adm.ID, code)
	require.NoError(t, err)

	ch, err := mgr.Login(ctx, "fallbackadmin", pwd, "192.0.2.50")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, ch.ChallengeToken, code, "192.0.2.50")
	require.ErrorIs(t, err, ErrTOTPReplay)
}

func TestLegacyPlaintextRecoveryCodesUpgradeToEncrypted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)

	adm, pwd := seedCachedAuthAdmin(t, st, "legacyrc", now)
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	code, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.EnableTOTP(ctx, adm.ID, code)
	require.NoError(t, err)

	// Overwrite recovery_hashes_json with a legacy plaintext JSON array of 8-char recovery codes.
	legacyCodes := []string{"ABCD-EFGH", "JKLM-NPQR"}
	entries := make([]recoveryHashEntry, 0, len(legacyCodes))
	for _, c := range legacyCodes {
		salt := make([]byte, recoverySaltLen)
		_, err := rand.Read(salt)
		require.NoError(t, err)
		norm := strings.ReplaceAll(c, "-", "")
		digest := hashRecoveryCode(salt, norm)
		entries = append(entries, recoveryHashEntry{
			Salt: base64.RawStdEncoding.EncodeToString(salt),
			Hash: hex.EncodeToString(digest[:]),
		})
	}
	legacyJSON, err := json.Marshal(entries)
	require.NoError(t, err)
	storedAdmin, err := st.GetAdminByID(ctx, adm.ID)
	require.NoError(t, err)
	require.NoError(t, st.UpdateAdminTOTP(ctx, adm.ID, storedAdmin.TOTPSecretEnc, true, string(legacyJSON)))

	// First legacy 8-char code must work AND transparently re-encrypt remaining hashes with "v2:<kid>:".
	ch1, err := mgr.Login(ctx, "legacyrc", pwd, "198.51.100.10")
	require.NoError(t, err)
	res1, err := mgr.CompleteTOTP(ctx, ch1.ChallengeToken, "abcd-efgh", "198.51.100.10")
	require.NoError(t, err)
	require.True(t, res1.Authenticated)

	upgraded, err := st.GetAdminByID(ctx, adm.ID)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(upgraded.RecoveryHashesJSON, crypto.Version2Prefix))

	// Reusing consumed legacy code fails; second legacy code works from encrypted row.
	ch2, err := mgr.Login(ctx, "legacyrc", pwd, "198.51.100.10")
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, ch2.ChallengeToken, "ABCD-EFGH", "198.51.100.10")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	res2, err := mgr.CompleteTOTP(ctx, ch2.ChallengeToken, "JKLM NPQR", "198.51.100.10")
	require.NoError(t, err)
	require.True(t, res2.Authenticated)
}

func TestRateLimiterIPv6BucketingAndThrottledEvictionProtection(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	rl := NewRateLimiter(RateLimiterConfig{
		Limit:      3,
		Window:     time.Minute,
		MaxEntries: 4,
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	})

	// IPv6 /64 address rotation within 2001:db8:abcd:1::/64 shares a single bucket.
	for _, ip := range []string{"2001:db8:abcd:1::1", "2001:db8:abcd:1::2", "2001:db8:abcd:1::ff"} {
		ok, _ := rl.Allow(ip)
		require.True(t, ok, "expected %s allowed within limit", ip)
	}
	ok, retry := rl.Allow("2001:db8:abcd:1:ffff::9")
	require.False(t, ok)
	require.Positive(t, retry)

	// A distinct /64 prefix gets its own independent bucket.
	ok, _ = rl.Allow("2001:db8:abcd:2::1")
	require.True(t, ok)

	// Eviction must preserve actively throttled buckets when flooded with non-throttled IPs.
	for i := 1; i <= 25; i++ {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()
		ok, _ := rl.Allow(fmt.Sprintf("198.51.100.%d", i))
		require.True(t, ok, "fresh flood IP %d should be allowed", i)
		require.LessOrEqual(t, rl.Len(), 4)
	}
	// Throttled IPv6 /64 bucket MUST STILL BE BLOCKED after the flood!
	ok, retry = rl.Allow("2001:db8:abcd:1::1234")
	require.False(t, ok, "actively throttled /64 bucket was prematurely evicted by non-throttled flood")
	require.Positive(t, retry)

	// When non-throttled buckets compete for eviction, lowest-count is evicted before higher-count.
	rl2 := NewRateLimiter(RateLimiterConfig{
		Limit:      3,
		Window:     time.Minute,
		MaxEntries: 2,
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	})
	_, _ = rl2.Allow("192.0.2.10")
	_, _ = rl2.Allow("192.0.2.10") // count=2 (older)
	mu.Lock()
	now = now.Add(time.Second)
	mu.Unlock()
	_, _ = rl2.Allow("192.0.2.20") // count=1 (newer)
	mu.Lock()
	now = now.Add(time.Second)
	mu.Unlock()
	_, _ = rl2.Allow("192.0.2.30") // triggers eviction: must evict 192.0.2.20 (count=1), keeping 192.0.2.10 (count=2)
	// 192.0.2.10 should now reach limit on its 3rd call and deny its 4th call!
	ok, _ = rl2.Allow("192.0.2.10")
	require.True(t, ok)
	ok, _ = rl2.Allow("192.0.2.10")
	require.False(t, ok)

	// Concurrent -race stress test with IPv6 keys and bounded eviction.
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 20 {
				_, _ = rl.Allow(fmt.Sprintf("2001:db8:%x:%x::%x", id, j%5, j))
			}
		}(g)
	}
	wg.Wait()
	require.LessOrEqual(t, rl.Len(), 4)
}

func TestSanitizeUserAgent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"whitespace-only", "   \t\r\n  ", ""},
		{"trims-outer-whitespace", "  Mozilla/5.0 (Linux)  ", "Mozilla/5.0 (Linux)"},
		{"strips-crlf-and-controls", "Mozilla/5.0\r\nX-Injected: evil\x00\x1b[31m\tEnd", "Mozilla/5.0X-Injected: evil[31mEnd"},
		{"strips-controls-then-outer-spaces", "\x00  Chrome/130.0  \x07\u2028 ", "Chrome/130.0"},
		{"controls-do-not-consume-rune-budget", strings.Repeat("\x00", 500) + "Firefox/131", "Firefox/131"},
		{"ascii-capped-at-256", strings.Repeat("a", 300), strings.Repeat("a", MaxUserAgentRunes)},
		{"multibyte-utf8-capped-at-256-runes", strings.Repeat("ж", 300), strings.Repeat("ж", MaxUserAgentRunes)},
		{"emoji-utf8-capped-at-256-runes", strings.Repeat("🔒", 300), strings.Repeat("🔒", MaxUserAgentRunes)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeUserAgent(tc.in)
			require.Equal(t, tc.want, got)
			require.True(t, utf8.ValidString(got))
			require.LessOrEqual(t, utf8.RuneCountInString(got), MaxUserAgentRunes)
		})
	}
}

func TestUserAgentPersistenceAndSessionManagement(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()

	adminA, pwdA := seedCachedAuthAdmin(t, st, "sessadmin-a", now)
	adminB, pwdB := seedCachedAuthAdmin(t, st, "sessadmin-b", now)

	// 1. LoginWithUserAgent sanitizes and persists User-Agent.
	resA1, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.10", "  Browser-One/1.0\r\nInjected  ")
	require.NoError(t, err)
	require.True(t, resA1.Authenticated)

	now = now.Add(2 * time.Minute)
	resA2, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.11", "Browser-Two/2.0")
	require.NoError(t, err)
	require.True(t, resA2.Authenticated)

	now = now.Add(2 * time.Minute)
	resA3, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.12", "Browser-Three/3.0")
	require.NoError(t, err)
	require.True(t, resA3.Authenticated)

	resB1, err := mgr.LoginWithUserAgent(ctx, "sessadmin-b", pwdB, "198.51.100.10", "AdminB-Browser/1.0")
	require.NoError(t, err)
	require.True(t, resB1.Authenticated)

	// Insert an already-expired session for adminA to verify ListSessions filters expired sessions out.
	require.NoError(t, st.CreateSession(ctx, &store.Session{
		AdminID:    adminA.ID,
		TokenHash:  HashToken("expired-session-token-placeholder"),
		CSRFToken:  "expired-csrf-placeholder",
		UserAgent:  "ExpiredBrowser/0.1",
		ExpiresAt:  now.Add(-time.Second),
		LastSeenAt: now.Add(-time.Hour),
		CreatedAt:  now.Add(-2 * time.Hour),
	}))

	// Touch A1 so its last_seen_at becomes the newest among A's sessions.
	now = now.Add(5 * time.Minute)
	reqA1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA1.SessionToken})
	acA1, err := mgr.AuthenticateRequest(ctx, reqA1)
	require.NoError(t, err)
	require.Equal(t, "Browser-One/1.0Injected", acA1.Session.UserAgent)

	reqA2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA2.SessionToken})
	sessA2Row, err := st.GetSessionByTokenHash(ctx, HashToken(resA2.SessionToken))
	require.NoError(t, err)
	sessA3Row, err := st.GetSessionByTokenHash(ctx, HashToken(resA3.SessionToken))
	require.NoError(t, err)
	sessB1Row, err := st.GetSessionByTokenHash(ctx, HashToken(resB1.SessionToken))
	require.NoError(t, err)

	// 2. ListSessions returns active sessions ordered by last_seen_at DESC, id DESC with Current flag and zero secret fields.
	listedB, err := mgr.ListSessions(ctx, adminB.ID, sessB1Row.ID)
	require.NoError(t, err)
	require.Len(t, listedB, 1)
	require.Equal(t, sessB1Row.ID, listedB[0].ID)
	require.True(t, listedB[0].Current)

	listed, err := mgr.ListSessions(ctx, adminA.ID, acA1.Session.ID)
	require.NoError(t, err)
	require.Len(t, listed, 3)
	require.Equal(t, acA1.Session.ID, listed[0].ID)
	require.True(t, listed[0].Current)
	require.Equal(t, "Browser-One/1.0Injected", listed[0].UserAgent)
	require.Equal(t, sessA3Row.ID, listed[1].ID)
	require.False(t, listed[1].Current)
	require.Equal(t, "Browser-Three/3.0", listed[1].UserAgent)
	require.Equal(t, sessA2Row.ID, listed[2].ID)
	require.False(t, listed[2].Current)
	require.Equal(t, "Browser-Two/2.0", listed[2].UserAgent)

	// Verify SessionInfo JSON contract NEVER exposes token_hash or csrf_token.
	rawJSON, err := json.Marshal(listed)
	require.NoError(t, err)
	jsonText := string(rawJSON)
	for _, forbidden := range []string{"token_hash", "csrf_token", resA1.SessionToken, resA1.CSRFToken, HashToken(resA1.SessionToken)} {
		require.NotContains(t, jsonText, forbidden)
	}
	var decoded []map[string]any
	require.NoError(t, json.Unmarshal(rawJSON, &decoded))
	expectedKeys := map[string]bool{
		"id": true, "current": true, "user_agent": true,
		"created_at": true, "last_seen_at": true, "expires_at": true,
	}
	require.Len(t, decoded[0], len(expectedKeys))
	for k := range expectedKeys {
		assert.Contains(t, decoded[0], k)
	}

	// 3. RevokeSession enforces cross-admin isolation and audits successful revoke.
	require.ErrorIs(t, mgr.RevokeSession(ctx, adminA.ID, "sessadmin-a", sessB1Row.ID), store.ErrNotFound)
	reqB1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqB1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resB1.SessionToken})
	_, err = mgr.AuthenticateRequest(ctx, reqB1)
	require.NoError(t, err)

	require.NoError(t, mgr.RevokeSession(ctx, adminA.ID, "sessadmin-a", sessA2Row.ID))
	_, err = mgr.AuthenticateRequest(ctx, reqA2)
	require.ErrorIs(t, err, ErrUnauthenticated)

	revokeAudits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.session.revoke", Limit: 10})
	require.NoError(t, err)
	require.Len(t, revokeAudits, 1)
	require.Equal(t, "sessadmin-a", revokeAudits[0].Actor)
	require.Equal(t, "session", revokeAudits[0].TargetKind)

	// 4. RevokeOtherSessions keeps only current session for adminA, preserves adminB, and audits.
	revokedCount, err := mgr.RevokeOtherSessions(ctx, adminA.ID, acA1.Session.ID, "sessadmin-a")
	require.NoError(t, err)
	require.Equal(t, int64(2), revokedCount) // sessA3 + expired session

	_, err = mgr.AuthenticateRequest(ctx, reqA1)
	require.NoError(t, err)
	reqA3 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA3.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA3.SessionToken})
	_, err = mgr.AuthenticateRequest(ctx, reqA3)
	require.ErrorIs(t, err, ErrUnauthenticated)
	_, err = mgr.AuthenticateRequest(ctx, reqB1)
	require.NoError(t, err)

	revokeOtherAudits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.sessions.revoke_others", Limit: 10})
	require.NoError(t, err)
	require.Len(t, revokeOtherAudits, 1)
	var revokeMeta struct {
		Revoked int64 `json:"revoked"`
	}
	require.NoError(t, json.Unmarshal([]byte(revokeOtherAudits[0].MetaJSON), &revokeMeta))
	require.Equal(t, int64(2), revokeMeta.Revoked)

	// 5. TOTP rotation and completion WithUserAgent variants persist sanitized User-Agent.
	setup, err := mgr.BeginTOTPSetup(ctx, adminA.ID)
	require.NoError(t, err)
	codeEnable, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	recoveryCodes, rotatedEnable, err := mgr.EnableTOTPAndRotateSessionWithUserAgent(ctx, adminA.ID, codeEnable, "  TOTP-Enable-UA\n")
	require.NoError(t, err)
	require.NotNil(t, rotatedEnable)
	enableSess, err := st.GetSessionByTokenHash(ctx, HashToken(rotatedEnable.SessionToken))
	require.NoError(t, err)
	require.Equal(t, "TOTP-Enable-UA", enableSess.UserAgent)

	now = now.Add(30 * time.Second)
	chRes, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.15", "IgnoredBeforeTOTP")
	require.NoError(t, err)
	require.True(t, chRes.TOTPRequired)

	codeLogin, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	totpLoginRes, err := mgr.CompleteTOTPWithUserAgent(ctx, chRes.ChallengeToken, codeLogin, "192.0.2.15", "TOTP-Complete-UA\r\n")
	require.NoError(t, err)
	require.True(t, totpLoginRes.Authenticated)
	totpSess, err := st.GetSessionByTokenHash(ctx, HashToken(totpLoginRes.SessionToken))
	require.NoError(t, err)
	require.Equal(t, "TOTP-Complete-UA", totpSess.UserAgent)

	rotatedDisable, err := mgr.DisableTOTPAndRotateSessionWithUserAgent(ctx, adminA.ID, pwdA, recoveryCodes[0], "\tTOTP-Disable-UA ")
	require.NoError(t, err)
	require.NotNil(t, rotatedDisable)
	disableSess, err := st.GetSessionByTokenHash(ctx, HashToken(rotatedDisable.SessionToken))
	require.NoError(t, err)
	require.Equal(t, "TOTP-Disable-UA", disableSess.UserAgent)
}

func TestChangePasswordFlowsAndSecurity(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	mgr, st := newTestManager(t, &now)
	ctx := context.Background()

	pwd1 := newTestPassword(t)
	pwd2 := newTestPassword(t)
	pwd3 := newTestPassword(t)
	pwd4 := newTestPassword(t)

	admin, err := mgr.CreateAdmin(ctx, "pwdadmin", pwd1)
	require.NoError(t, err)

	// Create two active sessions before password change.
	s1, err := mgr.LoginWithUserAgent(ctx, "pwdadmin", pwd1, "192.0.2.1", "Old-UA-1")
	require.NoError(t, err)
	s2, err := mgr.LoginWithUserAgent(ctx, "pwdadmin", pwd1, "192.0.2.2", "Old-UA-2")
	require.NoError(t, err)

	// 1. Weak new password fails fast without revoking sessions.
	_, err = mgr.ChangePassword(ctx, admin.ID, pwd1, "short", "", "New-UA")
	require.ErrorIs(t, err, ErrWeakPassword)
	// 2. Wrong current password fails with ErrInvalidCredentials without revoking sessions.
	_, err = mgr.ChangePassword(ctx, admin.ID, "wrong-current-password", pwd2, "", "New-UA")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	// Both existing sessions must still be valid.
	for _, tok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
		_, err := mgr.AuthenticateRequest(ctx, req)
		require.NoError(t, err)
	}

	// 3. Valid password change without TOTP revokes all prior sessions and issues a fresh session with sanitized UA.
	fresh1, err := mgr.ChangePassword(ctx, admin.ID, pwd1, pwd2, "", "  Changed-UA/1.0\r\nBad  ")
	require.NoError(t, err)
	require.True(t, fresh1.Authenticated)
	require.NotEmpty(t, fresh1.SessionToken)
	require.NotEmpty(t, fresh1.CSRFToken)

	for _, oldTok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		_, err := mgr.AuthenticateRequest(ctx, req)
		require.ErrorIs(t, err, ErrUnauthenticated)
	}
	reqFresh1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: fresh1.SessionToken})
	acFresh1, err := mgr.AuthenticateRequest(ctx, reqFresh1)
	require.NoError(t, err)
	require.Equal(t, "Changed-UA/1.0Bad", acFresh1.Session.UserAgent)

	_, err = mgr.Login(ctx, "pwdadmin", pwd1, "192.0.2.3")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	res, err := mgr.Login(ctx, "pwdadmin", pwd2, "192.0.2.3")
	require.NoError(t, err)
	require.True(t, res.Authenticated)

	// 4. Enable TOTP and verify ChangePassword enforces TOTP/recovery code, replay protection, and challenge revocation.
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	require.NoError(t, err)
	setupCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	recoveryCodes, rotatedTOTP, err := mgr.EnableTOTPAndRotateSessionWithUserAgent(ctx, admin.ID, setupCode, "TOTP-Setup-UA")
	require.NoError(t, err)

	// Create a pending TOTP login challenge that MUST be revoked by ChangePassword.
	pendingCh, err := mgr.Login(ctx, "pwdadmin", pwd2, "192.0.2.4")
	require.NoError(t, err)
	require.True(t, pendingCh.TOTPRequired)

	// Missing code, wrong code, and replayed setup code all fail closed.
	_, err = mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, "", "TOTP-Changed-UA")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)
	_, err = mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, "000000", "TOTP-Changed-UA")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)
	_, err = mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, setupCode, "TOTP-Changed-UA")
	require.ErrorIs(t, err, ErrTOTPReplay)

	// Advance 30s and change password with valid live TOTP code.
	now = now.Add(30 * time.Second)
	liveCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	fresh2, err := mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, liveCode, "TOTP-Changed-UA")
	require.NoError(t, err)
	require.True(t, fresh2.Authenticated)
	require.True(t, fresh2.Admin.TOTPEnabled)

	// Prior session and pending TOTP challenge must both be revoked.
	reqOldTOTP := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqOldTOTP.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedTOTP.SessionToken})
	_, err = mgr.AuthenticateRequest(ctx, reqOldTOTP)
	require.ErrorIs(t, err, ErrUnauthenticated)

	now = now.Add(30 * time.Second)
	nextStepCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.CompleteTOTP(ctx, pendingCh.ChallengeToken, nextStepCode, "192.0.2.4")
	require.ErrorIs(t, err, ErrInvalidChallenge)

	// Change password with a single-use recovery code; reusing the recovery code must fail.
	fresh3, err := mgr.ChangePassword(ctx, admin.ID, pwd3, pwd4, recoveryCodes[0], "Recovery-Changed-UA")
	require.NoError(t, err)
	require.True(t, fresh3.Authenticated)
	_, err = mgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[0], "Replay-Recovery-UA")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	// 5. Saturated Argon2 semaphore fails with ErrAuthBusy without burning a recovery code.
	busyMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               mgr.cipher,
		Now:                  mgr.now,
		Argon2MaxConcurrency: 1,
		Argon2AcquireTimeout: 20 * time.Millisecond,
	})
	require.NoError(t, err)
	busyMgr.hashSem <- struct{}{}
	releasedBusy := false
	defer func() {
		if !releasedBusy {
			<-busyMgr.hashSem
		}
	}()
	_, err = busyMgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[1], "Busy-UA")
	require.ErrorIs(t, err, ErrAuthBusy)
	<-busyMgr.hashSem
	releasedBusy = true

	// Recovery code [1] must STILL work because ErrAuthBusy never burned it!
	_, err = busyMgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[1], "Unburned-RC-UA")
	require.NoError(t, err)

	// 6. Verify Cipher==nil fails closed with ErrEncryptionRequired when TOTP is enabled.
	noCipherMgr, err := NewManager(ManagerConfig{
		Store: st,
		Now:   mgr.now,
	})
	require.NoError(t, err)
	_, err = noCipherMgr.ChangePassword(ctx, admin.ID, pwd1, pwd2, recoveryCodes[2], "NoCipher-UA")
	require.ErrorIs(t, err, ErrEncryptionRequired)

	// 7. Audit log records auth.password.change and NEVER leaks passwords, TOTP secrets, recovery codes, or tokens.
	audits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	changeCount := 0
	secrets := append([]string{
		pwd1, pwd2, pwd3, pwd4,
		setup.Secret, setupCode, liveCode,
		fresh1.SessionToken, fresh1.CSRFToken,
		fresh2.SessionToken, fresh2.CSRFToken,
		fresh3.SessionToken, fresh3.CSRFToken,
	}, recoveryCodes...)
	for _, entry := range audits {
		if entry.Action == "auth.password.change" {
			changeCount++
		}
		blob := entry.Actor + " " + entry.Action + " " + entry.TargetKind + " " + entry.TargetID + " " + entry.MetaJSON
		for _, sec := range secrets {
			if sec != "" {
				require.NotContains(t, blob, sec, "secret leaked into audit_log entry %d (%s)", entry.ID, entry.Action)
			}
		}
	}
	require.Equal(t, 4, changeCount)
}

// hookAuthStore embeds *store.Store (preserving optional passwordRotateStore & totpReplayStore)
// and allows deterministic synchronization right after Argon2id verification in LoginWithUserAgent.
type hookAuthStore struct {
	*store.Store
	mu                      sync.Mutex
	onDeleteExpiredSessions func()
}

func (h *hookAuthStore) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	h.mu.Lock()
	fn := h.onDeleteExpiredSessions
	h.onDeleteExpiredSessions = nil
	h.mu.Unlock()
	if fn != nil {
		fn()
	}
	return h.Store.DeleteExpiredSessions(ctx, now)
}

func TestPasswordChangeAndResetTOCTOUProtection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	hs := &hookAuthStore{Store: st}
	var clockMu sync.Mutex
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	mgr, err := NewManager(ManagerConfig{
		Store:        hs,
		Cipher:       newTestBox(t),
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Now:          nowFn,
	})
	require.NoError(t, err)

	pwd1 := newTestPassword(t)
	pwd2 := newTestPassword(t)
	pwd3 := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "toctou-admin", pwd1)
	require.NoError(t, err)

	// 1. Deterministic TOCTOU: ChangePassword runs AFTER LoginWithUserAgent verifies pwd1
	// (Argon2id) and BEFORE LoginWithUserAgent acquires totpMu to issue a session.
	// Login MUST fail closed with ErrInvalidCredentials and leave only ChangePassword's session.
	var changeRes *LoginResult
	var changeErr error
	hs.mu.Lock()
	hs.onDeleteExpiredSessions = func() {
		changeRes, changeErr = mgr.ChangePassword(ctx, admin.ID, pwd1, pwd2, "", "Changer-UA")
	}
	hs.mu.Unlock()

	loginRes, err := mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd1, "192.0.2.10", "StaleLogin-UA")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Nil(t, loginRes)
	require.NoError(t, changeErr)
	require.NotNil(t, changeRes)
	require.True(t, changeRes.Authenticated)

	sessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	require.Equal(t, HashToken(changeRes.SessionToken), sessions[0].TokenHash)

	// 2. Deterministic TOCTOU: ResetAdminPassword runs AFTER LoginWithUserAgent verifies pwd2
	// and BEFORE LoginWithUserAgent acquires totpMu. Login MUST fail closed and 0 sessions survive.
	var resetErr error
	hs.mu.Lock()
	hs.onDeleteExpiredSessions = func() {
		resetErr = mgr.ResetAdminPassword(ctx, admin.ID, pwd3)
	}
	hs.mu.Unlock()

	loginRes, err = mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd2, "192.0.2.11", "StaleLogin2-UA")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	require.Nil(t, loginRes)
	require.NoError(t, resetErr)

	sessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Empty(t, sessions)

	// 3. Deterministic TOCTOU: EnableTOTP runs AFTER LoginWithUserAgent verifies pwd3 (when 2FA
	// was disabled) and BEFORE LoginWithUserAgent acquires totpMu. Login MUST observe newly
	// enabled TOTP and return a challenge instead of issuing a 1FA session!
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	require.NoError(t, err)
	setupCode, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	var enableErr error
	hs.mu.Lock()
	hs.onDeleteExpiredSessions = func() {
		_, enableErr = mgr.EnableTOTP(ctx, admin.ID, setupCode)
	}
	hs.mu.Unlock()

	chRes, err := mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd3, "192.0.2.12", "Race2FA-UA")
	require.NoError(t, enableErr)
	require.NoError(t, err)
	require.NotNil(t, chRes)
	require.False(t, chRes.Authenticated)
	require.True(t, chRes.TOTPRequired)
	require.NotEmpty(t, chRes.ChallengeToken)

	sessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	require.NoError(t, err)
	require.Empty(t, sessions)

	// 4. Verify fallback path on mock Store without passwordRotateStore.
	fallbackMgr, err := NewManager(ManagerConfig{
		Store:  nonPersistentAuthStore{Store: st},
		Cipher: mgr.cipher,
		Now:    nowFn,
	})
	require.NoError(t, err)
	pwd4 := newTestPassword(t)
	require.NoError(t, fallbackMgr.ResetAdminPassword(ctx, admin.ID, pwd4))

	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	stepCode, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	pwd5 := newTestPassword(t)
	fbFresh, err := fallbackMgr.ChangePassword(ctx, admin.ID, pwd4, pwd5, stepCode, "Fallback-UA")
	require.NoError(t, err)
	require.True(t, fbFresh.Authenticated)
}

func TestConcurrentLoginAndTOTPCompletionVsPasswordRotationRace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	var clockMu sync.Mutex
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	mgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		SessionTTL:           time.Hour,
		ChallengeTTL:         5 * time.Minute,
		Now:                  nowFn,
		Argon2MaxConcurrency: 8,
	})
	require.NoError(t, err)

	// Part A: Concurrent LoginWithUserAgent vs ChangePassword and ResetAdminPassword (no TOTP).
	adminA, curPwd := seedCachedAuthAdmin(t, st, "race-nototp", nowFn())

	for iter := 0; iter < 4; iter++ {
		nextPwd := newTestPassword(t)
		oldPwd := curPwd

		var wg sync.WaitGroup
		loginResults := make([]*LoginResult, 3)
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				res, lerr := mgr.LoginWithUserAgent(ctx, "race-nototp", oldPwd, "192.0.2.20", fmt.Sprintf("RaceLogin-%d", idx))
				if lerr == nil {
					loginResults[idx] = res
				}
			}(i)
		}

		if iter%2 == 0 {
			var cpRes *LoginResult
			var cpErr error
			wg.Add(1)
			go func() {
				defer wg.Done()
				cpRes, cpErr = mgr.ChangePassword(ctx, adminA.ID, oldPwd, nextPwd, "", "RaceChanger-UA")
			}()
			wg.Wait()
			require.NoError(t, cpErr, "iter %d", iter)
			require.NotNil(t, cpRes, "iter %d", iter)
			require.True(t, cpRes.Authenticated, "iter %d", iter)

			// Invariant: ONLY cpRes's session may survive; every concurrent old-password login session is revoked.
			active, err := st.ListSessionsByAdminID(ctx, adminA.ID)
			require.NoError(t, err)
			require.Len(t, active, 1, "iter %d", iter)
			require.Equal(t, HashToken(cpRes.SessionToken), active[0].TokenHash, "iter %d", iter)
			for idx, lr := range loginResults {
				if lr == nil || lr.SessionToken == "" {
					continue
				}
				req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
				req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: lr.SessionToken})
				_, authErr := mgr.AuthenticateRequest(ctx, req)
				require.ErrorIs(t, authErr, ErrUnauthenticated, "iter %d login[%d]", iter, idx)
			}
		} else {
			var rErr error
			wg.Add(1)
			go func() {
				defer wg.Done()
				rErr = mgr.ResetAdminPassword(ctx, adminA.ID, nextPwd)
			}()
			wg.Wait()
			require.NoError(t, rErr, "iter %d", iter)

			// Invariant: ZERO sessions may survive ResetAdminPassword.
			active, err := st.ListSessionsByAdminID(ctx, adminA.ID)
			require.NoError(t, err)
			require.Empty(t, active, "iter %d", iter)
		}
		curPwd = nextPwd
	}

	// Part B: Concurrent CompleteTOTPWithUserAgent vs ChangePassword and ResetAdminPassword (TOTP enabled).
	adminB, curPwdB := seedCachedAuthAdmin(t, st, "race-totp", nowFn())
	setup, err := mgr.BeginTOTPSetup(ctx, adminB.ID)
	require.NoError(t, err)
	enableCode, err := GenerateTOTPCode(setup.Secret, nowFn())
	require.NoError(t, err)
	recoveryCodes, err := mgr.EnableTOTP(ctx, adminB.ID, enableCode)
	require.NoError(t, err)

	for iter := 0; iter < 4; iter++ {
		clockMu.Lock()
		now = now.Add(30 * time.Second)
		clockMu.Unlock()

		ch, err := mgr.LoginWithUserAgent(ctx, "race-totp", curPwdB, "198.51.100.30", "PreTOTP-UA")
		require.NoError(t, err, "iter %d", iter)
		require.True(t, ch.TOTPRequired, "iter %d", iter)
		totpCode, err := GenerateTOTPCode(setup.Secret, nowFn())
		require.NoError(t, err)
		nextPwd := newTestPassword(t)

		var (
			wg        sync.WaitGroup
			totpRes   *LoginResult
			cpRes     *LoginResult
			cpErr     error
			resetErr  error
			startGate = make(chan struct{})
		)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			res, terr := mgr.CompleteTOTPWithUserAgent(ctx, ch.ChallengeToken, totpCode, "198.51.100.30", "RaceTOTP-UA")
			if terr == nil {
				totpRes = res
			}
		}()

		if iter%2 == 0 {
			rc := recoveryCodes[iter/2]
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startGate
				cpRes, cpErr = mgr.ChangePassword(ctx, adminB.ID, curPwdB, nextPwd, rc, "RaceTOTPChanger-UA")
			}()
			close(startGate)
			wg.Wait()
			require.NoError(t, cpErr, "iter %d", iter)
			require.NotNil(t, cpRes, "iter %d", iter)
			require.True(t, cpRes.Authenticated, "iter %d", iter)

			active, err := st.ListSessionsByAdminID(ctx, adminB.ID)
			require.NoError(t, err)
			require.Len(t, active, 1, "iter %d", iter)
			require.Equal(t, HashToken(cpRes.SessionToken), active[0].TokenHash, "iter %d", iter)
		} else {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startGate
				resetErr = mgr.ResetAdminPassword(ctx, adminB.ID, nextPwd)
			}()
			close(startGate)
			wg.Wait()
			require.NoError(t, resetErr, "iter %d", iter)

			active, err := st.ListSessionsByAdminID(ctx, adminB.ID)
			require.NoError(t, err)
			require.Empty(t, active, "iter %d", iter)
		}

		if totpRes != nil && totpRes.SessionToken != "" {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: totpRes.SessionToken})
			_, authErr := mgr.AuthenticateRequest(ctx, req)
			require.ErrorIs(t, authErr, ErrUnauthenticated, "iter %d", iter)
		}
		curPwdB = nextPwd
	}
}

func TestTrustedProxiesCIDRClientIPAndSecureRequest(t *testing.T) {
	t.Parallel()

	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("10.250.0.0/24"),
	}

	// Trusted overlay proxy (10.250.0.2) passes X-Real-IP and X-Forwarded-Proto.
	reqRelay := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", nil)
	reqRelay.RemoteAddr = "10.250.0.2:41234"
	reqRelay.Header.Set("X-Real-IP", "198.51.100.42")
	reqRelay.Header.Set("X-Forwarded-Proto", "https")
	reqRelay.Header.Set("Origin", "https://panel.example.com")
	assert.Equal(t, "198.51.100.42", ClientIP(reqRelay, true, trusted...))
	assert.True(t, IsSecureRequest(reqRelay, true, trusted...))
	require.NoError(t, ValidateSameOrigin(reqRelay, true, trusted...))
	assert.True(t, ResolveSecureCookie(reqRelay, CookieOptions{
		SecurePolicy:   SecureCookiesAuto,
		TrustProxy:     true,
		TrustedProxies: trusted,
	}))

	// Multi-hop trusted X-Forwarded-For skips trusted proxy hop (10.250.0.2) to resolve real client IP.
	reqMultiHop := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", nil)
	reqMultiHop.RemoteAddr = "127.0.0.1:50000"
	reqMultiHop.Header.Set("X-Forwarded-For", "203.0.113.10, 198.51.100.77, 10.250.0.2")
	assert.Equal(t, "198.51.100.77", ClientIP(reqMultiHop, true, trusted...))

	// Multi-hop where inner proxy overwrites X-Real-IP with upstream trusted relay IP (10.250.0.2):
	// skips trusted X-Real-IP and resolves rightmost untrusted IP from X-Forwarded-For,
	// without trusting any earlier spoofed X-Real-IP header line.
	reqMultiHopXRI := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", nil)
	reqMultiHopXRI.RemoteAddr = "127.0.0.1:50000"
	reqMultiHopXRI.Header.Add("X-Real-IP", "203.0.113.250")
	reqMultiHopXRI.Header.Add("X-Real-IP", "10.250.0.2")
	reqMultiHopXRI.Header.Set("X-Forwarded-For", "203.0.113.10, 198.51.100.77, 10.250.0.2")
	assert.Equal(t, "198.51.100.77", ClientIP(reqMultiHopXRI, true, trusted...))

	// Untrusted peer outside trusted_proxies cannot spoof headers.
	reqUntrusted := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", nil)
	reqUntrusted.RemoteAddr = "10.250.1.2:41234"
	reqUntrusted.Header.Set("X-Real-IP", "198.51.100.99")
	reqUntrusted.Header.Set("X-Forwarded-Proto", "https")
	reqUntrusted.Header.Set("Origin", "https://panel.example.com")
	assert.Equal(t, "10.250.1.2", ClientIP(reqUntrusted, true, trusted...))
	assert.False(t, IsSecureRequest(reqUntrusted, true, trusted...))
	require.ErrorIs(t, ValidateSameOrigin(reqUntrusted, true, trusted...), ErrCrossSiteRequest)

	// Explicit empty non-nil TrustedProxies trusts no peer (not even loopback).
	reqLoopback := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:50001"
	reqLoopback.Header.Set("X-Forwarded-Proto", "https")
	assert.False(t, ResolveSecureCookie(reqLoopback, CookieOptions{
		SecurePolicy:   SecureCookiesAuto,
		TrustProxy:     true,
		TrustedProxies: []netip.Prefix{},
	}))
}

func TestSanitizeAuditMetaURLUserinfoBoundaries(t *testing.T) {
	t.Parallel()

	out := SanitizeAuditMeta(map[string]any{
		"cred_url":       "https://user:pass@example.com/path",
		"user_only_url":  "https://user@example.com",
		"acme_url_email": "acme register account: admin@example.com at https://acme-v02.api.letsencrypt.org/acme/new-acct",
		"path_email":     "https://example.com/users/admin@example.com",
		"query_email":    "https://example.com/lookup?email=admin@example.com",
	})
	assert.Equal(t, "[REDACTED]", out["cred_url"])
	assert.Equal(t, "[REDACTED]", out["user_only_url"])
	assert.Equal(t, "acme register account: admin@example.com at https://acme-v02.api.letsencrypt.org/acme/new-acct", out["acme_url_email"])
	assert.Equal(t, "https://example.com/users/admin@example.com", out["path_email"])
	assert.Equal(t, "https://example.com/lookup?email=admin@example.com", out["query_email"])
}

func TestSanitizeAuditMetaPreservesSafeFlagsCountersAndMasksAllProxySchemes(t *testing.T) {
	t.Parallel()

	out := SanitizeAuditMeta(map[string]any{
		"recovery_codes_issued": 8,
		"bot_token_configured":  true,
		"sub_prefix_configured": true,
		"v1_prose":              "v1: ready",
		"hysteria2_uri":         "hysteria2://pass@198.51.100.1:443/?sni=example.com",
		"tuic_uri":              "tuic://uuid:pass@198.51.100.1:443",
		"anytls_uri":            "anytls://pass@198.51.100.1:443",
		"wireguard_uri":         "wireguard://privkey@198.51.100.1:51820",
		"v2_enc":                "v2:01234567:YWJjZGVmZ2hpamtsbW5vcA==",
		"bot_token":             "123456:AAFakeSecretToken",
	})
	assert.Equal(t, 8, out["recovery_codes_issued"])
	assert.Equal(t, true, out["bot_token_configured"])
	assert.Equal(t, true, out["sub_prefix_configured"])
	assert.Equal(t, "v1: ready", out["v1_prose"])
	assert.Equal(t, "[REDACTED]", out["hysteria2_uri"])
	assert.Equal(t, "[REDACTED]", out["tuic_uri"])
	assert.Equal(t, "[REDACTED]", out["anytls_uri"])
	assert.Equal(t, "[REDACTED]", out["wireguard_uri"])
	assert.Equal(t, "[REDACTED]", out["v2_enc"])
	assert.Equal(t, "[REDACTED]", out["bot_token"])
}

type auditPtrStringer struct {
	text string
}

func (s *auditPtrStringer) String() string {
	return s.text
}

type cyclicAuditPtr *cyclicAuditPtr

func TestSanitizeAuditMetaPointers(t *testing.T) {
	t.Parallel()

	bVal := true
	iVal := -12
	i8Val := int8(-8)
	i16Val := int16(-16)
	i32Val := int32(-32)
	i64Val := int64(42)
	uVal := uint(12)
	u8Val := uint8(8)
	u16Val := uint16(16)
	u32Val := uint32(32)
	u64Val := uint64(64)
	f32Val := float32(1.5)
	f64Val := float64(3.25)

	safeStr := "  hello\nworld  "
	secretURI := "vless://11111111-2222-4333-8444-555555555555@198.51.100.5:443#test"
	secretBearer := "bearer supersecrettoken"
	secretURL := "https://user:pass@example.com/api"

	i64Ptr := &i64Val
	var nilInt64 *int64
	var nilInt *int
	var nilStr *string
	var nilBool *bool
	var nilTime *time.Time
	var nilPtrStringer *auditPtrStringer
	ptrToNilInt64 := &nilInt64
	now := time.Date(2026, 4, 1, 12, 30, 0, 0, time.UTC)

	var cycle cyclicAuditPtr
	cycle = &cycle
	var anyCycle any
	anyCycle = &anyCycle
	emptyAnyPtr := new(any)

	nestedMap := map[string]any{
		"provider_id": &i64Val,
		"api_key":     &safeStr,
	}
	strSlice := []string{"ok", secretURI}

	out := SanitizeAuditMeta(map[string]any{
		"bool_ptr":            &bVal,
		"int_ptr":             &iVal,
		"int8_ptr":            &i8Val,
		"int16_ptr":           &i16Val,
		"int32_ptr":           &i32Val,
		"int64_ptr":           &i64Val,
		"uint_ptr":            &uVal,
		"uint8_ptr":           &u8Val,
		"uint16_ptr":          &u16Val,
		"uint32_ptr":          &u32Val,
		"uint64_ptr":          &u64Val,
		"float32_ptr":         &f32Val,
		"float64_ptr":         &f64Val,
		"double_int64_ptr":    &i64Ptr,
		"safe_str_ptr":        &safeStr,
		"secret_uri_ptr":      &secretURI,
		"secret_bearer_ptr":   &secretBearer,
		"secret_url_ptr":      &secretURL,
		"password":            &safeStr,
		"nil_int64_ptr":       nilInt64,
		"nil_int_ptr":         nilInt,
		"nil_str_ptr":         nilStr,
		"nil_bool_ptr":        nilBool,
		"nil_time_ptr":        nilTime,
		"nil_ptr_stringer":    nilPtrStringer,
		"ptr_to_nil_int64":    ptrToNilInt64,
		"empty_any_ptr":       emptyAnyPtr,
		"time_ptr":            &now,
		"ptr_stringer_safe":   &auditPtrStringer{text: "mirror-1"},
		"ptr_stringer_secret": &auditPtrStringer{text: secretURI},
		"cyclic_typed_ptr":    cycle,
		"cyclic_any_ptr":      anyCycle,
		"nested_map_ptr":      &nestedMap,
		"str_slice_ptr":       &strSlice,
	})

	assert.Equal(t, true, out["bool_ptr"])
	assert.Equal(t, -12, out["int_ptr"])
	assert.Equal(t, int8(-8), out["int8_ptr"])
	assert.Equal(t, int16(-16), out["int16_ptr"])
	assert.Equal(t, int32(-32), out["int32_ptr"])
	assert.Equal(t, int64(42), out["int64_ptr"])
	assert.Equal(t, uint(12), out["uint_ptr"])
	assert.Equal(t, uint8(8), out["uint8_ptr"])
	assert.Equal(t, uint16(16), out["uint16_ptr"])
	assert.Equal(t, uint32(32), out["uint32_ptr"])
	assert.Equal(t, uint64(64), out["uint64_ptr"])
	f32Out, ok := out["float32_ptr"].(float32)
	require.True(t, ok)
	assert.InDelta(t, float32(1.5), f32Out, 0)
	f64Out, ok := out["float64_ptr"].(float64)
	require.True(t, ok)
	assert.InDelta(t, float64(3.25), f64Out, 0)
	assert.Equal(t, int64(42), out["double_int64_ptr"])
	assert.Equal(t, "helloworld", out["safe_str_ptr"])
	assert.Equal(t, "[REDACTED]", out["secret_uri_ptr"])
	assert.Equal(t, "[REDACTED]", out["secret_bearer_ptr"])
	assert.Equal(t, "[REDACTED]", out["secret_url_ptr"])
	assert.Equal(t, "[REDACTED]", out["password"])

	for _, nilKey := range []string{
		"nil_int64_ptr",
		"nil_int_ptr",
		"nil_str_ptr",
		"nil_bool_ptr",
		"nil_time_ptr",
		"nil_ptr_stringer",
		"ptr_to_nil_int64",
		"empty_any_ptr",
	} {
		val, exists := out[nilKey]
		assert.True(t, exists, "expected key %s to be present", nilKey)
		assert.Nil(t, val, "expected key %s to be nil", nilKey)
	}

	assert.Equal(t, now.String(), out["time_ptr"])
	assert.Equal(t, "mirror-1", out["ptr_stringer_safe"])
	assert.Equal(t, "[REDACTED]", out["ptr_stringer_secret"])
	assert.Equal(t, "[TRUNCATED]", out["cyclic_typed_ptr"])
	assert.Equal(t, "[TRUNCATED]", out["cyclic_any_ptr"])
	assert.Equal(t, map[string]any{"provider_id": int64(42), "api_key": "[REDACTED]"}, out["nested_map_ptr"])
	assert.Equal(t, []string{"ok", "[REDACTED]"}, out["str_slice_ptr"])
}

func TestAuditLoggerRecordPointerJSONPersistence(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	logger := NewAuditLogger(st, nil)
	ctx := context.Background()

	providerID := int64(7)
	var nilProviderID *int64
	secretVal := "bearer topsecretvalue"

	err := logger.Record(ctx, "admin", "test.pointers", "mirror", "1", map[string]any{
		"dns_provider_id":     &providerID,
		"cleared_provider_id": nilProviderID,
		"secret_ptr":          &secretVal,
	})
	require.NoError(t, err)

	entries, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "test.pointers", Limit: 10})
	require.NoError(t, err)
	require.Len(t, entries, 1)

	assert.NotContains(t, entries[0].MetaJSON, "0x")
	assert.NotContains(t, entries[0].MetaJSON, secretVal)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(entries[0].MetaJSON), &decoded))
	require.IsType(t, float64(0), decoded["dns_provider_id"])
	assert.InDelta(t, float64(7), decoded["dns_provider_id"], 0)
	val, hasCleared := decoded["cleared_provider_id"]
	assert.True(t, hasCleared)
	assert.Nil(t, val)
	assert.Equal(t, "[REDACTED]", decoded["secret_ptr"])
}

func TestVerifyStepUpGraceWindowTOTPAndRecoveryCode(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	box := newTestBox(t)
	ctx := context.Background()

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)
	assert.Equal(t, 2, DefaultArgon2MaxConcurrency)

	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdminWithActor(ctx, "bootstrap-op", "stepup-admin", pwd)
	require.NoError(t, err)

	// Audit entry uses explicit actor (not duplicate "system").
	createLogs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "admin.create", Limit: 10})
	require.NoError(t, err)
	require.Len(t, createLogs, 1)
	assert.Equal(t, "bootstrap-op", createLogs[0].Actor)

	// Fresh login session starts with NO active step-up window.
	loginRes, err := mgr.LoginWithUserAgent(ctx, "stepup-admin", pwd, "198.51.100.10", "StepUpTest")
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: loginRes.SessionToken})
	ac, err := mgr.AuthenticateRequest(ctx, req)
	require.NoError(t, err)
	assert.Nil(t, ac.Session.StepUpExpiresAt)
	assert.False(t, mgr.HasActiveStepUp(ac.Session))

	// Wrong password fails closed.
	_, err = mgr.VerifyStepUp(ctx, ac.Session.ID, adm.ID, "wrong-password-123", "", "test.action")
	require.ErrorIs(t, err, ErrInvalidCredentials)

	// Valid password sets a 10-minute grace window persisted on the session.
	exp, err := mgr.VerifyStepUp(ctx, ac.Session.ID, adm.ID, pwd, "", "test.action")
	require.NoError(t, err)
	assert.True(t, exp.Equal(now.Add(DefaultStepUpGraceWindow)))

	ac, err = mgr.AuthenticateRequest(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, ac.Session.StepUpExpiresAt)
	assert.True(t, mgr.HasActiveStepUp(ac.Session))

	// Advance 9m59s: still active; advance past 10m: expired.
	now = now.Add(9*time.Minute + 59*time.Second)
	assert.True(t, mgr.HasActiveStepUp(ac.Session))
	now = now.Add(2 * time.Second)
	assert.False(t, mgr.HasActiveStepUp(ac.Session))

	// Enable TOTP and verify step-up enforces TOTP + replay guard + single-use recovery codes.
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	require.NoError(t, err)
	enableCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	recoveryCodes, rotated, err := mgr.EnableTOTPAndRotateSessionWithUserAgent(ctx, adm.ID, enableCode, "StepUpTest")
	require.NoError(t, err)
	require.NotEmpty(t, recoveryCodes)

	req2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	req2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotated.SessionToken})
	ac2, err := mgr.AuthenticateRequest(ctx, req2)
	require.NoError(t, err)
	assert.False(t, mgr.HasActiveStepUp(ac2.Session), "newly rotated session after TOTP enable must require fresh step-up")

	// Missing TOTP code fails closed.
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, "", "test.totp")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	// Live TOTP code succeeds and replay fails closed.
	now = now.Add(35 * time.Second)
	totpCode, err := GenerateTOTPCode(setup.Secret, now)
	require.NoError(t, err)
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, totpCode, "test.totp")
	require.NoError(t, err)
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, totpCode, "test.totp")
	require.ErrorIs(t, err, ErrTOTPReplay)

	// Single-use recovery code succeeds once and cannot be reused.
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, recoveryCodes[0], "test.recovery")
	require.NoError(t, err)
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, recoveryCodes[0], "test.recovery")
	require.ErrorIs(t, err, ErrInvalidTOTPCode)

	// Revoked session cannot succeed step-up.
	require.NoError(t, st.DeleteSessionByID(ctx, ac2.Session.ID))
	_, err = mgr.VerifyStepUp(ctx, ac2.Session.ID, adm.ID, pwd, recoveryCodes[1], "test.revoked")
	require.ErrorIs(t, err, ErrUnauthenticated)

	// ResetAdminPasswordWithActor writes one audit entry attributed to the acting operator.
	newPwd := newTestPassword(t)
	require.NoError(t, mgr.ResetAdminPasswordWithActor(ctx, "sec-operator", adm.ID, newPwd, map[string]any{"target_username": "stepup-admin"}))
	resetLogs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "admin.password.reset", Limit: 10})
	require.NoError(t, err)
	require.Len(t, resetLogs, 1)
	assert.Equal(t, "sec-operator", resetLogs[0].Actor)
}
