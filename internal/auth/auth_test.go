package auth

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base32"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
)

func newTestBox(t *testing.T) *crypto.Box {
	t.Helper()
	key := make([]byte, crypto.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	box, err := crypto.NewBox(key)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	return box
}

func newTestPassword(t *testing.T) string {
	t.Helper()
	tok, err := crypto.RandomToken(18)
	if err != nil {
		t.Fatalf("random password: %v", err)
	}
	return "Wp!" + tok
}

func newTestManager(t *testing.T, clock *time.Time) (*Manager, *store.Store, *crypto.Box) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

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
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	return mgr, st, box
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
		if _, err := HashPassword(pwd); !errors.Is(err, ErrWeakPassword) {
			t.Fatalf("expected ErrWeakPassword for len=%d, got %v", len(pwd), err)
		}
	}

	pwd := newTestPassword(t)
	hash1, err := HashPassword(pwd)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	hash2, err := HashPassword(pwd)
	if err != nil {
		t.Fatalf("HashPassword second call: %v", err)
	}

	if !strings.HasPrefix(hash1, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC format: %q", hash1)
	}
	if hash1 == hash2 {
		t.Fatal("expected distinct random salts for identical passwords")
	}

	ok, err := VerifyPassword(pwd, hash1)
	if err != nil || !ok {
		t.Fatalf("expected valid password verification, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword(pwd+"x", hash1)
	if err != nil || ok {
		t.Fatalf("expected mismatch for wrong password, ok=%v err=%v", ok, err)
	}

	// Malformed PHC strings fail closed with ErrInvalidHash.
	badHashes := []string{
		"",
		"$bcrypt$v=19$m=65536,t=3,p=2$aaaa$bbbb",
		"$argon2id$v=18$m=65536,t=3,p=2$aaaaaaaaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=9999999,t=3,p=2$aaaaaaaaaaaaaaaaaaaaaa$bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"$argon2id$v=19$m=65536,t=3,p=2$bad!salt$bbbb",
	}
	for _, bh := range badHashes {
		if ok, err := VerifyPassword(pwd, bh); ok || !errors.Is(err, ErrInvalidHash) {
			t.Fatalf("expected ErrInvalidHash for %q, got ok=%v err=%v", bh, ok, err)
		}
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
		if err != nil {
			t.Fatalf("GenerateTOTPCode(%d): %v", tc.unix, err)
		}
		if got != tc.want {
			t.Fatalf("RFC 6238 vector unix=%d: got %s, want %s", tc.unix, got, tc.want)
		}
	}

	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	uri := BuildOTPAuthURI("Waygate", "operator", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/Waygate:operator?secret="+secret+"&issuer=Waygate") {
		t.Fatalf("unexpected otpauth URI: %s", uri)
	}

	baseTime := time.Unix(1700000100, 0).UTC()
	codePrev, _ := GenerateTOTPCode(secret, baseTime.Add(-30*time.Second))
	codeCurr, _ := GenerateTOTPCode(secret, baseTime)
	codeNext, _ := GenerateTOTPCode(secret, baseTime.Add(30*time.Second))
	codeTooOld, _ := GenerateTOTPCode(secret, baseTime.Add(-60*time.Second))

	for _, c := range []string{codePrev, codeCurr, codeNext} {
		if _, ok, err := VerifyTOTPCode(secret, c, baseTime); err != nil || !ok {
			t.Fatalf("expected code %s within ±1 skew window to pass, ok=%v err=%v", c, ok, err)
		}
	}
	if _, ok, err := VerifyTOTPCode(secret, codeTooOld, baseTime); err != nil || ok {
		t.Fatalf("expected -2 step code to fail, ok=%v err=%v", ok, err)
	}
}

func TestSessionLifecycleAndSHA256Storage(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)
	ctx := context.Background()

	pwd := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "admin", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	loginRes, err := mgr.Login(ctx, "admin", pwd, "192.0.2.10")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !loginRes.Authenticated || loginRes.TOTPRequired || loginRes.SessionToken == "" || loginRes.CSRFToken == "" {
		t.Fatalf("unexpected login result: %+v", loginRes)
	}

	// Verify SQLite stores ONLY SHA-256(token), never the raw token.
	sessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("expected 1 stored session, got %d err=%v", len(sessions), err)
	}
	if sessions[0].TokenHash == loginRes.SessionToken {
		t.Fatal("raw session token must NEVER be stored in SQLite")
	}
	if sessions[0].TokenHash != HashToken(loginRes.SessionToken) {
		t.Fatal("stored token_hash does not match SHA-256(token)")
	}

	// Authenticate request with valid cookie and verify cookie attributes on HTTPS.
	rec := httptest.NewRecorder()
	httpsReq := httptest.NewRequest(http.MethodPost, "https://admin.example.com/api/v1/auth/login", nil)
	httpsReq.TLS = &tls.ConnectionState{}
	SetSessionCookies(rec, httpsReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{})
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(cookies))
	}
	for _, c := range cookies {
		if c.SameSite != http.SameSiteStrictMode || !c.Secure || c.Path != "/" {
			t.Fatalf("unexpected cookie attributes for %s: %+v", c.Name, c)
		}
		if c.Name == SessionCookieName && !c.HttpOnly {
			t.Fatal("waygate_session cookie must be HttpOnly")
		}
		if c.Name == CSRFCookieName && c.HttpOnly {
			t.Fatal("waygate_csrf cookie must be readable (non-HttpOnly)")
		}
	}

	// Verify X-Forwarded-Proto: https marks Secure=true ONLY when TrustProxy=true and RemoteAddr is loopback.
	recProxy := httptest.NewRecorder()
	proxyReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	proxyReq.RemoteAddr = "127.0.0.1:54321"
	proxyReq.Header.Set("X-Forwarded-Proto", "https")
	SetSessionCookies(recProxy, proxyReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{TrustProxy: true})
	for _, c := range recProxy.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("expected Secure=true under trusted loopback X-Forwarded-Proto: https for %s", c.Name)
		}
	}
	recUntrusted := httptest.NewRecorder()
	SetSessionCookies(recUntrusted, proxyReq, loginRes.SessionToken, loginRes.CSRFToken, loginRes.ExpiresAt, now, CookieOptions{TrustProxy: false})
	for _, c := range recUntrusted.Result().Cookies() {
		if c.Secure {
			t.Fatalf("expected Secure=false when TrustProxy=false for %s", c.Name)
		}
	}

	// AuthenticateRequest succeeds while unexpired and advances last_seen_at.
	now = now.Add(5 * time.Minute)
	authedReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	authedReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: loginRes.SessionToken})
	ac, err := mgr.AuthenticateRequest(ctx, authedReq)
	if err != nil {
		t.Fatalf("AuthenticateRequest: %v", err)
	}
	if ac.Admin.ID != admin.ID || ac.Session.CSRFToken != loginRes.CSRFToken {
		t.Fatalf("unexpected auth context: %+v", ac)
	}

	// Advance past expiry: AuthenticateRequest must reject and delete expired session.
	now = now.Add(2 * time.Hour)
	if _, err := mgr.AuthenticateRequest(ctx, authedReq); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated after expiry, got %v", err)
	}
	remaining, err := st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected expired session removed, got %d err=%v", len(remaining), err)
	}
}

func TestTOTPFullLifecycleReplayAndRecoveryCodes(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)
	ctx := context.Background()

	pwd := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "secadmin", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	// 1. Setup generates encrypted secret (not yet enabled).
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	if setup.Secret == "" || !strings.Contains(setup.OTPAuthURI, "otpauth://totp/Waygate:secadmin?") {
		t.Fatalf("unexpected setup result: %+v", setup)
	}
	storedAdmin, err := st.GetAdminByID(ctx, admin.ID)
	if err != nil {
		t.Fatalf("GetAdminByID: %v", err)
	}
	if storedAdmin.TOTPEnabled {
		t.Fatal("TOTP must remain disabled before confirmation")
	}
	if !strings.HasPrefix(storedAdmin.TOTPSecretEnc, crypto.VersionPrefix) || strings.Contains(storedAdmin.TOTPSecretEnc, setup.Secret) {
		t.Fatal("TOTP secret must be encrypted at rest")
	}

	// 2. Enable rejects wrong code, accepts live code, returns 8 XXXX-XXXX recovery codes.
	if _, err := mgr.EnableTOTP(ctx, admin.ID, "000000"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("expected ErrInvalidTOTPCode for wrong code, got %v", err)
	}
	setupCode, err := GenerateTOTPCode(setup.Secret, now)
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}
	recoveryCodes, err := mgr.EnableTOTP(ctx, admin.ID, setupCode)
	if err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}
	if len(recoveryCodes) != RecoveryCodeCount {
		t.Fatalf("expected %d recovery codes, got %d", RecoveryCodeCount, len(recoveryCodes))
	}
	for _, rc := range recoveryCodes {
		if len(rc) != 9 || rc[4] != '-' {
			t.Fatalf("recovery code not formatted XXXX-XXXX: %q", rc)
		}
	}

	// Re-running setup while enabled must fail closed.
	if _, err := mgr.BeginTOTPSetup(ctx, admin.ID); !errors.Is(err, ErrTOTPAlreadyEnabled) {
		t.Fatalf("expected ErrTOTPAlreadyEnabled, got %v", err)
	}

	// 3. Login returns pending challenge (no session issued yet!).
	chRes, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	if err != nil {
		t.Fatalf("Login with TOTP enabled: %v", err)
	}
	if chRes.Authenticated || !chRes.TOTPRequired || chRes.ChallengeToken == "" || chRes.SessionToken != "" {
		t.Fatalf("expected pending TOTP challenge without session, got %+v", chRes)
	}

	// Replaying the exact same time-step code used during EnableTOTP must be rejected.
	if _, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, setupCode, "198.51.100.10"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("expected ErrTOTPReplay for reused setup step, got %v", err)
	}

	// Advance 30s -> fresh TOTP code succeeds and consumes the challenge (single-use).
	now = now.Add(30 * time.Second)
	loginCode, err := GenerateTOTPCode(setup.Secret, now)
	if err != nil {
		t.Fatalf("GenerateTOTPCode step+1: %v", err)
	}
	fullRes, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, loginCode, "198.51.100.10")
	if err != nil || !fullRes.Authenticated || fullRes.SessionToken == "" {
		t.Fatalf("expected successful CompleteTOTP, res=%+v err=%v", fullRes, err)
	}

	// Reusing the already-consumed challenge token must fail.
	if _, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, loginCode, "198.51.100.10"); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("expected ErrInvalidChallenge on challenge reuse, got %v", err)
	}

	// New challenge at the same time step cannot replay loginCode!
	chRes2, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	if _, err := mgr.CompleteTOTP(ctx, chRes2.ChallengeToken, loginCode, "198.51.100.10"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("expected ErrTOTPReplay on same-step reuse, got %v", err)
	}

	// 4. Recovery code works ONCE and is consumed atomically.
	rcRes, err := mgr.CompleteTOTP(ctx, chRes2.ChallengeToken, recoveryCodes[0], "198.51.100.10")
	if err != nil || !rcRes.Authenticated {
		t.Fatalf("expected recovery code login to succeed, res=%+v err=%v", rcRes, err)
	}
	chRes3, err := mgr.Login(ctx, "secadmin", pwd, "198.51.100.10")
	if err != nil {
		t.Fatalf("third Login: %v", err)
	}
	if _, err := mgr.CompleteTOTP(ctx, chRes3.ChallengeToken, recoveryCodes[0], "198.51.100.10"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("expected reused recovery code to fail, got %v", err)
	}

	// Expired challenge (>5m) fails closed.
	now = now.Add(6 * time.Minute)
	nextCode, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr.CompleteTOTP(ctx, chRes3.ChallengeToken, nextCode, "198.51.100.10"); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("expected ErrInvalidChallenge after 5m expiry, got %v", err)
	}

	// 5. Disable requires BOTH current password and valid TOTP/recovery code.
	if err := mgr.DisableTOTP(ctx, admin.ID, "wrong-password-1234", nextCode); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for wrong password on disable, got %v", err)
	}
	if err := mgr.DisableTOTP(ctx, admin.ID, pwd, "000000"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("expected ErrInvalidTOTPCode for wrong code on disable, got %v", err)
	}
	if err := mgr.DisableTOTP(ctx, admin.ID, pwd, recoveryCodes[1]); err != nil {
		t.Fatalf("DisableTOTP with valid password + recovery code: %v", err)
	}

	// Verify DB state cleared and zero secrets leaked to audit log.
	afterDisable, err := st.GetAdminByID(ctx, admin.ID)
	if err != nil {
		t.Fatalf("GetAdminByID after disable: %v", err)
	}
	if afterDisable.TOTPEnabled || afterDisable.TOTPSecretEnc != "" || afterDisable.RecoveryHashesJSON != "[]" {
		t.Fatalf("expected TOTP fully cleared after disable, got %+v", afterDisable)
	}

	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	secrets := append([]string{pwd, setup.Secret, chRes.ChallengeToken, fullRes.SessionToken, fullRes.CSRFToken}, recoveryCodes...)
	for _, entry := range logs {
		blob := entry.Actor + " " + entry.Action + " " + entry.TargetKind + " " + entry.TargetID + " " + entry.MetaJSON
		for _, sec := range secrets {
			if strings.Contains(blob, sec) {
				t.Fatalf("secret leaked into audit_log entry %d (%s)", entry.ID, entry.Action)
			}
		}
	}
}

func TestCSRFValidation(t *testing.T) {
	t.Parallel()

	csrfTok, _ := crypto.RandomToken(32)

	// Safe GET skips CSRF token check.
	getReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/nodes", nil)
	if err := ValidateCSRF(getReq, csrfTok, false); err != nil {
		t.Fatalf("GET should not require CSRF: %v", err)
	}

	// Valid same-origin POST with matching X-Waygate-CSRF passes.
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	okReq.Host = "127.0.0.1:8090"
	okReq.Header.Set("Origin", "http://127.0.0.1:8090")
	okReq.Header.Set("Sec-Fetch-Site", "same-origin")
	okReq.Header.Set(CSRFHeaderName, csrfTok)
	if err := ValidateCSRF(okReq, csrfTok, false); err != nil {
		t.Fatalf("expected valid same-origin CSRF to pass: %v", err)
	}

	// HTTPS proxy from loopback with trustProxy=true and default port normalization passes.
	httpsReq := httptest.NewRequest(http.MethodDelete, "http://admin.example.com/api/v1/users/1", nil)
	httpsReq.RemoteAddr = "127.0.0.1:54321"
	httpsReq.Host = "admin.example.com"
	httpsReq.Header.Set("X-Forwarded-Proto", "https")
	httpsReq.Header.Set("Origin", "https://admin.example.com:443")
	httpsReq.Header.Set("Sec-Fetch-Site", "same-origin")
	httpsReq.Header.Set(CSRFHeaderName, csrfTok)
	if err := ValidateCSRF(httpsReq, csrfTok, true); err != nil {
		t.Fatalf("expected HTTPS normalized origin to pass under trusted loopback proxy: %v", err)
	}
	// Same request with trustProxy=false must fail closed (untrusted X-Forwarded-Proto ignored).
	if err := ValidateCSRF(httpsReq, csrfTok, false); !errors.Is(err, ErrCrossSiteRequest) {
		t.Fatalf("expected ErrCrossSiteRequest when trustProxy=false with https Origin over plain HTTP, got %v", err)
	}

	// Missing / wrong CSRF token fails.
	noTok := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	noTok.Host = "127.0.0.1:8090"
	if err := ValidateCSRF(noTok, csrfTok, false); !errors.Is(err, ErrInvalidCSRFToken) {
		t.Fatalf("expected ErrInvalidCSRFToken when missing, got %v", err)
	}

	badTok := httptest.NewRequest(http.MethodPatch, "http://127.0.0.1:8090/api/v1/users/1", nil)
	badTok.Host = "127.0.0.1:8090"
	badTok.Header.Set(CSRFHeaderName, "wrong-token")
	if err := ValidateCSRF(badTok, csrfTok, false); !errors.Is(err, ErrInvalidCSRFToken) {
		t.Fatalf("expected ErrInvalidCSRFToken on mismatch, got %v", err)
	}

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
		if err := ValidateCSRF(r, csrfTok, tc.trustProxy); !errors.Is(err, ErrCrossSiteRequest) {
			t.Fatalf("%s: expected ErrCrossSiteRequest, got %v", tc.name, err)
		}
	}

	// Duplicate Origin headers and empty Origin header must fail closed.
	dupOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	dupOrigin.Host = "127.0.0.1:8090"
	dupOrigin.Header.Add("Origin", "http://127.0.0.1:8090")
	dupOrigin.Header.Add("Origin", "http://evil.example.com")
	dupOrigin.Header.Set(CSRFHeaderName, csrfTok)
	if err := ValidateCSRF(dupOrigin, csrfTok, false); !errors.Is(err, ErrCrossSiteRequest) {
		t.Fatalf("expected ErrCrossSiteRequest on duplicate Origin, got %v", err)
	}

	emptyOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/users", nil)
	emptyOrigin.Host = "127.0.0.1:8090"
	emptyOrigin.Header["Origin"] = []string{""}
	emptyOrigin.Header.Set(CSRFHeaderName, csrfTok)
	if err := ValidateCSRF(emptyOrigin, csrfTok, false); !errors.Is(err, ErrCrossSiteRequest) {
		t.Fatalf("expected ErrCrossSiteRequest on empty Origin header, got %v", err)
	}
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
		if ok, _ := rl.Allow("192.0.2.1"); !ok {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	if ok, retry := rl.Allow("192.0.2.1"); ok || retry <= 0 {
		t.Fatalf("4th attempt should be denied with retry > 0, ok=%v retry=%v", ok, retry)
	}

	// Bounded memory: inserting 20 distinct IPs must never exceed MaxEntries=4.
	for i := 2; i <= 20; i++ {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()
		key := "192.0.2." + string(rune('a'+i%26)) + string(rune('0'+i%10))
		_, _ = rl.Allow(key)
		if rl.Len() > 4 {
			t.Fatalf("rate limiter exceeded maxEntries: got %d > 4", rl.Len())
		}
	}

	// Advance window and confirm original IP is allowed again.
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	if ok, _ := rl.Allow("192.0.2.1"); !ok {
		t.Fatal("expected IP allowed after sliding window elapsed")
	}

	// ClientIP ignores spoofed X-Forwarded-For by default.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	req.RemoteAddr = "198.51.100.25:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	if got := ClientIP(req, false); got != "198.51.100.25" {
		t.Fatalf("expected RemoteAddr IP without trustProxy, got %q", got)
	}
}

func TestAuditRedaction(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	logger := NewAuditLogger(st, nil)
	ctx := context.Background()

	secretPwd := newTestPassword(t)
	secretTok, _ := crypto.RandomToken(24)
	secretEnc := "v1:ciphertextpayloadshouldneverappear"
	secretURI := "vless://11111111-2222-4333-8444-555555555555@198.51.100.5:443?security=reality#test"

	err = logger.Record(ctx, "admin", "test.redact", "user", "42", map[string]any{
		"username":       "alice",
		"password":       secretPwd,
		"token":          secretTok,
		"config_enc":     secretEnc,
		"raw_input":      secretURI,
		"nested":         map[string]any{"api_key": secretTok, "safe": "ok", "uri_leak": secretURI},
		"recovery_codes": []string{"ABCD-EFGH"},
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}

	entries, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "test.redact", Limit: 10})
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 audit entry, got %d err=%v", len(entries), err)
	}
	meta := entries[0].MetaJSON
	for _, forbidden := range []string{secretPwd, secretTok, secretEnc, secretURI, "ABCD-EFGH"} {
		if strings.Contains(meta, forbidden) {
			t.Fatalf("audit meta leaked forbidden secret %q in %s", forbidden, meta)
		}
	}
	if !strings.Contains(meta, `"username":"alice"`) || !strings.Contains(meta, `"safe":"ok"`) {
		t.Fatalf("safe audit fields should be preserved: %s", meta)
	}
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
			if got := IsSecureRequest(r, tc.trustProxy); got != tc.want {
				t.Fatalf("IsSecureRequest() = %v, want %v", got, tc.want)
			}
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
	if err := ValidateSameOrigin(reqDowngrade, true); err != nil {
		t.Fatalf("expected rightmost https to match https Origin, got %v", err)
	}

	// Verify SecureCookies policy: always / never / auto across set and clear helpers.
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	plainReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", nil)
	plainReq.RemoteAddr = "127.0.0.1:50001"
	tlsReq := httptest.NewRequest(http.MethodPost, "https://admin.example.com/api/v1/auth/login", nil)
	tlsReq.TLS = &tls.ConnectionState{}

	recAlways := httptest.NewRecorder()
	SetSessionCookies(recAlways, plainReq, "tok", "csrf", now.Add(time.Hour), now, CookieOptions{SecurePolicy: SecureCookiesAlways})
	for _, c := range recAlways.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("SecurePolicy=always must force Secure=true on %s", c.Name)
		}
	}

	recNever := httptest.NewRecorder()
	SetSessionCookies(recNever, tlsReq, "tok", "csrf", now.Add(time.Hour), now, CookieOptions{SecurePolicy: SecureCookiesNever})
	for _, c := range recNever.Result().Cookies() {
		if c.Secure {
			t.Fatalf("SecurePolicy=never must force Secure=false on %s", c.Name)
		}
	}

	recClearAlways := httptest.NewRecorder()
	ClearSessionCookies(recClearAlways, plainReq, CookieOptions{SecurePolicy: SecureCookiesAlways})
	for _, c := range recClearAlways.Result().Cookies() {
		if !c.Secure || c.MaxAge != -1 {
			t.Fatalf("ClearSessionCookies with always must set Secure=true and MaxAge=-1 on %s: %+v", c.Name, c)
		}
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
			want:       "2001:db8::99",
		},
		{
			name:       "zoned-ip-skipped",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"198.51.100.55, fe80::1%eth0"},
			trustProxy: true,
			want:       "198.51.100.55",
		},
		{
			name:       "multi-x-real-ip-takes-last",
			remoteAddr: "127.0.0.1:54321",
			xriHeaders: []string{"203.0.113.1", "198.51.100.88"},
			trustProxy: true,
			want:       "198.51.100.88",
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
			if got := ClientIP(req, tc.trustProxy); got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTOTPEnableDisableRevokesAllSessionsAndRotates(t *testing.T) {
	now := time.Date(2026, 2, 15, 10, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)
	ctx := context.Background()

	pwd := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "rotadmin", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	// Create two active sessions (e.g., caller + stolen session).
	s1, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.10")
	if err != nil {
		t.Fatalf("Login s1: %v", err)
	}
	s2, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.20")
	if err != nil {
		t.Fatalf("Login s2: %v", err)
	}

	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	code1, err := GenerateTOTPCode(setup.Secret, now)
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}

	recoveryCodes, rotatedOnEnable, err := mgr.EnableTOTPAndRotateSession(ctx, admin.ID, code1)
	if err != nil {
		t.Fatalf("EnableTOTPAndRotateSession: %v", err)
	}
	if len(recoveryCodes) != RecoveryCodeCount || rotatedOnEnable == nil || rotatedOnEnable.SessionToken == "" || rotatedOnEnable.CSRFToken == "" {
		t.Fatalf("unexpected enable rotate result: codes=%d sess=%+v", len(recoveryCodes), rotatedOnEnable)
	}

	// Both prior sessions must be revoked; only the rotated session remains valid.
	for _, oldTok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		if _, err := mgr.AuthenticateRequest(ctx, req); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("expected old session revoked after EnableTOTP, got err=%v", err)
		}
	}
	reqFresh := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedOnEnable.SessionToken})
	ac, err := mgr.AuthenticateRequest(ctx, reqFresh)
	if err != nil || !ac.Admin.TOTPEnabled {
		t.Fatalf("expected rotated session valid with TOTPEnabled=true, ac=%+v err=%v", ac, err)
	}
	storedSessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(storedSessions) != 1 {
		t.Fatalf("expected exactly 1 active session after EnableTOTPAndRotateSession, got %d err=%v", len(storedSessions), err)
	}

	// Create a second session via TOTP login, then disable TOTP and verify all prior sessions are revoked.
	now = now.Add(30 * time.Second)
	chRes, err := mgr.Login(ctx, "rotadmin", pwd, "192.0.2.30")
	if err != nil {
		t.Fatalf("Login challenge: %v", err)
	}
	code2, _ := GenerateTOTPCode(setup.Secret, now)
	s4, err := mgr.CompleteTOTP(ctx, chRes.ChallengeToken, code2, "192.0.2.30")
	if err != nil {
		t.Fatalf("CompleteTOTP: %v", err)
	}

	rotatedOnDisable, err := mgr.DisableTOTPAndRotateSession(ctx, admin.ID, pwd, recoveryCodes[0])
	if err != nil {
		t.Fatalf("DisableTOTPAndRotateSession: %v", err)
	}
	if rotatedOnDisable == nil || rotatedOnDisable.SessionToken == "" || rotatedOnDisable.SessionToken == rotatedOnEnable.SessionToken {
		t.Fatalf("expected fresh session on disable, got %+v", rotatedOnDisable)
	}
	for _, oldTok := range []string{rotatedOnEnable.SessionToken, s4.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		if _, err := mgr.AuthenticateRequest(ctx, req); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("expected old session revoked after DisableTOTP, got err=%v", err)
		}
	}
	reqFresh2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedOnDisable.SessionToken})
	ac2, err := mgr.AuthenticateRequest(ctx, reqFresh2)
	if err != nil || ac2.Admin.TOTPEnabled {
		t.Fatalf("expected rotated session valid with TOTPEnabled=false, ac=%+v err=%v", ac2, err)
	}
	storedSessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(storedSessions) != 1 {
		t.Fatalf("expected exactly 1 active session after DisableTOTPAndRotateSession, got %d err=%v", len(storedSessions), err)
	}
}
