package auth

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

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

	// 2. Enable rejects wrong code, accepts live code, returns 8 XXXX-XXXX-XXXX-XXXX recovery codes
	// and stores recovery_hashes_json encrypted at rest.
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
		if len(rc) != 19 || rc[4] != '-' || rc[9] != '-' || rc[14] != '-' {
			t.Fatalf("recovery code not formatted XXXX-XXXX-XXXX-XXXX: %q", rc)
		}
		clean := strings.ReplaceAll(rc, "-", "")
		if len(clean) != RecoveryCodeLength {
			t.Fatalf("recovery code clean len = %d, want %d", len(clean), RecoveryCodeLength)
		}
		for i := 0; i < len(clean); i++ {
			if !strings.ContainsRune(recoveryAlphabet, rune(clean[i])) {
				t.Fatalf("recovery code %q contains non-alphabet char %q", rc, clean[i])
			}
		}
	}
	afterEnable, err := st.GetAdminByID(ctx, admin.ID)
	if err != nil {
		t.Fatalf("GetAdminByID after enable: %v", err)
	}
	if !strings.HasPrefix(afterEnable.RecoveryHashesJSON, crypto.VersionPrefix) || strings.Contains(afterEnable.RecoveryHashesJSON, `"salt"`) {
		t.Fatalf("recovery_hashes_json must be encrypted at rest with %q prefix, got %q", crypto.VersionPrefix, afterEnable.RecoveryHashesJSON)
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
			name:       "x-real-ip-takes-precedence-over-spoofed-xff",
			remoteAddr: "127.0.0.1:54321",
			xffHeaders: []string{"203.0.113.1, 203.0.113.2"},
			xriHeaders: []string{"198.51.100.44"},
			trustProxy: true,
			want:       "198.51.100.44",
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

func TestArgon2ConcurrencySemaphoreAndErrAuthBusy(t *testing.T) {
	ctx := context.Background()
	pwd := newTestPassword(t)

	// Already-cancelled context must fail immediately with ErrAuthBusy.
	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := HashPasswordContext(cancelledCtx, pwd); !errors.Is(err, ErrAuthBusy) {
		t.Fatalf("HashPasswordContext(cancelled) err = %v, want ErrAuthBusy", err)
	}
	validHash, err := HashPassword(pwd)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := VerifyPasswordContext(cancelledCtx, pwd, validHash); !errors.Is(err, ErrAuthBusy) {
		t.Fatalf("VerifyPasswordContext(cancelled) err = %v, want ErrAuthBusy", err)
	}

	// Deterministic saturation test via SetArgon2MaxConcurrency(1).
	restore := SetArgon2MaxConcurrency(1)
	defer restore()
	sem := getDefaultArgon2Sem()
	sem <- struct{}{} // occupy the sole slot
	shortCtx, shortCancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer shortCancel()
	if _, err := HashPasswordContext(shortCtx, pwd); !errors.Is(err, ErrAuthBusy) {
		<-sem
		t.Fatalf("saturated HashPasswordContext err = %v, want ErrAuthBusy", err)
	}
	shortCtx2, shortCancel2 := context.WithTimeout(ctx, 20*time.Millisecond)
	defer shortCancel2()
	if _, err := VerifyPasswordContext(shortCtx2, pwd, validHash); !errors.Is(err, ErrAuthBusy) {
		<-sem
		t.Fatalf("saturated VerifyPasswordContext err = %v, want ErrAuthBusy", err)
	}
	<-sem // release slot
	if ok, err := VerifyPasswordContext(ctx, pwd, validHash); err != nil || !ok {
		t.Fatalf("VerifyPasswordContext after release = (%v, %v), want (true, nil)", ok, err)
	}

	// Manager-level bounded concurrency semaphore propagates ErrAuthBusy across
	// Login (known + unknown user), CreateAdmin, ResetAdminPassword, and DisableTOTP.
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		Now:                  func() time.Time { return now },
		Argon2MaxConcurrency: 1,
		Argon2AcquireTimeout: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// Eager dummy hash initialization in NewManager must already be populated.
	if dummyHashVal == "" {
		t.Fatal("expected dummyHashVal to be eagerly initialized by NewManager")
	}
	if _, initializedNow := ensureDummyHash(); initializedNow {
		t.Fatal("ensureDummyHash must not re-run after NewManager eager initialization")
	}

	adm, err := mgr.CreateAdmin(ctx, "semadmin", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	totpCode, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr.EnableTOTP(ctx, adm.ID, totpCode); err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}

	// Occupy Manager's sole semaphore slot and verify every password-hashing entrypoint returns ErrAuthBusy.
	mgr.hashSem <- struct{}{}
	if _, err := mgr.Login(ctx, "semadmin", pwd, "192.0.2.1"); !errors.Is(err, ErrAuthBusy) {
		<-mgr.hashSem
		t.Fatalf("saturated Login(known) err = %v, want ErrAuthBusy", err)
	}
	if _, err := mgr.Login(ctx, "unknown-user", pwd, "192.0.2.1"); !errors.Is(err, ErrAuthBusy) {
		<-mgr.hashSem
		t.Fatalf("saturated Login(unknown) err = %v, want ErrAuthBusy", err)
	}
	if _, err := mgr.CreateAdmin(ctx, "otheradmin", pwd); !errors.Is(err, ErrAuthBusy) {
		<-mgr.hashSem
		t.Fatalf("saturated CreateAdmin err = %v, want ErrAuthBusy", err)
	}
	if err := mgr.ResetAdminPassword(ctx, adm.ID, newTestPassword(t)); !errors.Is(err, ErrAuthBusy) {
		<-mgr.hashSem
		t.Fatalf("saturated ResetAdminPassword err = %v, want ErrAuthBusy", err)
	}
	if err := mgr.DisableTOTP(ctx, adm.ID, pwd, totpCode); !errors.Is(err, ErrAuthBusy) {
		<-mgr.hashSem
		t.Fatalf("saturated DisableTOTP err = %v, want ErrAuthBusy", err)
	}
	<-mgr.hashSem

	// Once slot is free, unknown user fails with ErrInvalidCredentials and known user succeeds.
	if _, err := mgr.Login(ctx, "unknown-user", pwd, "192.0.2.1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login(unknown) after release err = %v, want ErrInvalidCredentials", err)
	}
	if res, err := mgr.Login(ctx, "semadmin", pwd, "192.0.2.1"); err != nil || !res.TOTPRequired {
		t.Fatalf("Login(known) after release = (%+v, %v), want TOTPRequired=true", res, err)
	}

	// Concurrent burst under -race with bounded concurrency=2 all succeed cleanly
	// when given an explicit acquire timeout large enough for 3 serialized Argon2id waves.
	burstMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               newTestBox(t),
		Now:                  func() time.Time { return now },
		Argon2MaxConcurrency: 2,
		Argon2AcquireTimeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewManager burst: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := burstMgr.Login(ctx, "semadmin", pwd, "192.0.2.2")
			if err != nil || !res.TOTPRequired {
				errs <- fmt.Errorf("burst login: res=%+v err=%v", res, err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestArgon2DefaultAcquireTimeoutEnforcesErrAuthBusy(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	box := newTestBox(t)

	// Zero-config ManagerConfig (Argon2AcquireTimeout == 0) must default to DefaultArgon2AcquireTimeout.
	mgr, err := NewManager(ManagerConfig{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewManager zero-config: %v", err)
	}
	if mgr.hashAcquireTimeout != DefaultArgon2AcquireTimeout {
		t.Fatalf("zero-config hashAcquireTimeout = %v, want %v", mgr.hashAcquireTimeout, DefaultArgon2AcquireTimeout)
	}
	if cap(mgr.hashSem) != DefaultArgon2MaxConcurrency {
		t.Fatalf("zero-config hashSem cap = %d, want %d", cap(mgr.hashSem), DefaultArgon2MaxConcurrency)
	}

	// Negative Argon2AcquireTimeout must also default to DefaultArgon2AcquireTimeout.
	negMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               box,
		Now:                  func() time.Time { return now },
		Argon2AcquireTimeout: -5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewManager negative timeout: %v", err)
	}
	if negMgr.hashAcquireTimeout != DefaultArgon2AcquireTimeout {
		t.Fatalf("negative-config hashAcquireTimeout = %v, want %v", negMgr.hashAcquireTimeout, DefaultArgon2AcquireTimeout)
	}

	pwd := newTestPassword(t)
	if _, err := mgr.CreateAdmin(ctx, "timeoutadmin", pwd); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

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

	if !errors.Is(err, ErrAuthBusy) {
		t.Fatalf("saturated zero-config Login err = %v, want ErrAuthBusy", err)
	}
	if elapsed < DefaultArgon2AcquireTimeout/2 {
		t.Fatalf("saturated zero-config Login returned too quickly (%v < %v)", elapsed, DefaultArgon2AcquireTimeout/2)
	}
	if elapsed > DefaultArgon2AcquireTimeout+2*time.Second {
		t.Fatalf("saturated zero-config Login waited too long (%v > %v)", elapsed, DefaultArgon2AcquireTimeout+2*time.Second)
	}

	// Once semaphore slots are released, Login succeeds normally.
	res, err := mgr.Login(ctx, "timeoutadmin", pwd, "192.0.2.40")
	if err != nil || !res.Authenticated {
		t.Fatalf("Login after release = (%+v, %v), want authenticated", res, err)
	}
}

func TestPersistentTOTPReplayAcrossRestartAndChallengeRevocation(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "totp", "waygate.db")
	box := newTestBox(t)

	var clockMu sync.Mutex
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	st1, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("Open #1: %v", err)
	}
	mgr1, err := NewManager(ManagerConfig{
		Store:        st1,
		Cipher:       box,
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Now:          nowFn,
	})
	if err != nil {
		_ = st1.Close()
		t.Fatalf("NewManager #1: %v", err)
	}

	pwd := newTestPassword(t)
	adm, err := mgr1.CreateAdmin(ctx, "persistadmin", pwd)
	if err != nil {
		_ = st1.Close()
		t.Fatalf("CreateAdmin: %v", err)
	}
	setup, err := mgr1.BeginTOTPSetup(ctx, adm.ID)
	if err != nil {
		_ = st1.Close()
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	step0Code, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr1.EnableTOTP(ctx, adm.ID, step0Code); err != nil {
		_ = st1.Close()
		t.Fatalf("EnableTOTP: %v", err)
	}

	// Advance 30s and complete login #1.
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step1Code, _ := GenerateTOTPCode(setup.Secret, nowFn())
	ch1, err := mgr1.Login(ctx, "persistadmin", pwd, "198.51.100.1")
	if err != nil {
		_ = st1.Close()
		t.Fatalf("Login #1: %v", err)
	}
	if _, err := mgr1.CompleteTOTP(ctx, ch1.ChallengeToken, step1Code, "198.51.100.1"); err != nil {
		_ = st1.Close()
		t.Fatalf("CompleteTOTP #1: %v", err)
	}
	if err := st1.Close(); err != nil {
		t.Fatalf("Close #1: %v", err)
	}

	// Simulate full process restart: reopen SQLite and construct a brand-new Manager (empty in-memory replay map).
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("Open #2: %v", err)
	}
	defer st2.Close()
	mgr2, err := NewManager(ManagerConfig{
		Store:        st2,
		Cipher:       box,
		SessionTTL:   time.Hour,
		ChallengeTTL: 5 * time.Minute,
		Now:          nowFn,
	})
	if err != nil {
		t.Fatalf("NewManager #2: %v", err)
	}

	chRestart, err := mgr2.Login(ctx, "persistadmin", pwd, "198.51.100.1")
	if err != nil {
		t.Fatalf("Login after restart: %v", err)
	}
	// Replaying step1Code across restart MUST be rejected by persisted totp_last_step.
	if _, err := mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step1Code, "198.51.100.1"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("replay step1 across restart err = %v, want ErrTOTPReplay", err)
	}
	// Replaying earlier step0Code (still in ±1 skew window) MUST also be rejected.
	if _, err := mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step0Code, "198.51.100.1"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("replay step0 across restart err = %v, want ErrTOTPReplay", err)
	}
	// Next step (+30s) succeeds.
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step2Code, _ := GenerateTOTPCode(setup.Secret, nowFn())
	if res, err := mgr2.CompleteTOTP(ctx, chRestart.ChallengeToken, step2Code, "198.51.100.1"); err != nil || !res.Authenticated {
		t.Fatalf("CompleteTOTP step2 after restart = (%+v, %v), want authenticated", res, err)
	}

	// Challenge revocation on ResetAdminPassword.
	chBeforeReset, err := mgr2.Login(ctx, "persistadmin", pwd, "198.51.100.2")
	if err != nil || !chBeforeReset.TOTPRequired {
		t.Fatalf("Login before reset: res=%+v err=%v", chBeforeReset, err)
	}
	newPwd := newTestPassword(t)
	if err := mgr2.ResetAdminPassword(ctx, adm.ID, newPwd); err != nil {
		t.Fatalf("ResetAdminPassword: %v", err)
	}
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step3Code, _ := GenerateTOTPCode(setup.Secret, nowFn())
	if _, err := mgr2.CompleteTOTP(ctx, chBeforeReset.ChallengeToken, step3Code, "198.51.100.2"); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("CompleteTOTP after ResetAdminPassword err = %v, want ErrInvalidChallenge", err)
	}

	// Challenge revocation on DisableTOTP.
	chBeforeDisable, err := mgr2.Login(ctx, "persistadmin", newPwd, "198.51.100.3")
	if err != nil || !chBeforeDisable.TOTPRequired {
		t.Fatalf("Login before disable: res=%+v err=%v", chBeforeDisable, err)
	}
	if err := mgr2.DisableTOTP(ctx, adm.ID, newPwd, step3Code); err != nil {
		t.Fatalf("DisableTOTP: %v", err)
	}
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	step4Code, _ := GenerateTOTPCode(setup.Secret, nowFn())
	if _, err := mgr2.CompleteTOTP(ctx, chBeforeDisable.ChallengeToken, step4Code, "198.51.100.3"); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("CompleteTOTP after DisableTOTP err = %v, want ErrInvalidChallenge", err)
	}
}

// nonPersistentAuthStore wraps *store.Store without exposing AdvanceAdminTOTPLastStep
// to verify graceful fallback to the in-memory TOTP replay guard for mock stores.
type nonPersistentAuthStore struct {
	AuthStore
}

func TestTOTPReplayFallbackWithoutPersistentStore(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Store:  nonPersistentAuthStore{AuthStore: st},
		Cipher: newTestBox(t),
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "fallbackadmin", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	code, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr.EnableTOTP(ctx, adm.ID, code); err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}
	ch, err := mgr.Login(ctx, "fallbackadmin", pwd, "192.0.2.50")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if _, err := mgr.CompleteTOTP(ctx, ch.ChallengeToken, code, "192.0.2.50"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("expected in-memory ErrTOTPReplay fallback, got %v", err)
	}
}

func TestLegacyPlaintextRecoveryCodesUpgradeToEncrypted(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)

	pwd := newTestPassword(t)
	adm, err := mgr.CreateAdmin(ctx, "legacyrc", pwd)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	setup, err := mgr.BeginTOTPSetup(ctx, adm.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	code, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr.EnableTOTP(ctx, adm.ID, code); err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}

	// Overwrite recovery_hashes_json with a legacy plaintext JSON array of 8-char recovery codes.
	legacyCodes := []string{"ABCD-EFGH", "JKLM-NPQR"}
	entries := make([]recoveryHashEntry, 0, len(legacyCodes))
	for _, c := range legacyCodes {
		salt := make([]byte, recoverySaltLen)
		if _, err := rand.Read(salt); err != nil {
			t.Fatalf("rand salt: %v", err)
		}
		norm := strings.ReplaceAll(c, "-", "")
		digest := hashRecoveryCode(salt, norm)
		entries = append(entries, recoveryHashEntry{
			Salt: base64.RawStdEncoding.EncodeToString(salt),
			Hash: hex.EncodeToString(digest[:]),
		})
	}
	legacyJSON, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("marshal legacy JSON: %v", err)
	}
	storedAdmin, err := st.GetAdminByID(ctx, adm.ID)
	if err != nil {
		t.Fatalf("GetAdminByID: %v", err)
	}
	if err := st.UpdateAdminTOTP(ctx, adm.ID, storedAdmin.TOTPSecretEnc, true, string(legacyJSON)); err != nil {
		t.Fatalf("UpdateAdminTOTP legacy plaintext: %v", err)
	}

	// First legacy 8-char code must work AND transparently re-encrypt remaining hashes with "v1:".
	ch1, err := mgr.Login(ctx, "legacyrc", pwd, "198.51.100.10")
	if err != nil {
		t.Fatalf("Login #1: %v", err)
	}
	res1, err := mgr.CompleteTOTP(ctx, ch1.ChallengeToken, "abcd-efgh", "198.51.100.10")
	if err != nil || !res1.Authenticated {
		t.Fatalf("legacy recovery code #1 failed: res=%+v err=%v", res1, err)
	}

	upgraded, err := st.GetAdminByID(ctx, adm.ID)
	if err != nil {
		t.Fatalf("GetAdminByID upgraded: %v", err)
	}
	if !strings.HasPrefix(upgraded.RecoveryHashesJSON, crypto.VersionPrefix) {
		t.Fatalf("expected remaining recovery hashes encrypted with %q prefix, got %q", crypto.VersionPrefix, upgraded.RecoveryHashesJSON)
	}

	// Reusing consumed legacy code fails; second legacy code works from encrypted row.
	ch2, err := mgr.Login(ctx, "legacyrc", pwd, "198.51.100.10")
	if err != nil {
		t.Fatalf("Login #2: %v", err)
	}
	if _, err := mgr.CompleteTOTP(ctx, ch2.ChallengeToken, "ABCD-EFGH", "198.51.100.10"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("reused legacy recovery code err = %v, want ErrInvalidTOTPCode", err)
	}
	res2, err := mgr.CompleteTOTP(ctx, ch2.ChallengeToken, "JKLM NPQR", "198.51.100.10")
	if err != nil || !res2.Authenticated {
		t.Fatalf("second legacy recovery code failed: res=%+v err=%v", res2, err)
	}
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
		if ok, _ := rl.Allow(ip); !ok {
			t.Fatalf("expected %s allowed within limit", ip)
		}
	}
	if ok, retry := rl.Allow("2001:db8:abcd:1:ffff::9"); ok || retry <= 0 {
		t.Fatalf("4th address in same /64 must be rate-limited, ok=%v retry=%v", ok, retry)
	}
	// A distinct /64 prefix gets its own independent bucket.
	if ok, _ := rl.Allow("2001:db8:abcd:2::1"); !ok {
		t.Fatal("distinct /64 prefix should be allowed")
	}

	// Eviction must preserve actively throttled buckets when flooded with non-throttled IPs.
	for i := 1; i <= 25; i++ {
		mu.Lock()
		now = now.Add(time.Second)
		mu.Unlock()
		if ok, _ := rl.Allow(fmt.Sprintf("198.51.100.%d", i)); !ok {
			t.Fatalf("fresh flood IP %d should be allowed", i)
		}
		if rl.Len() > 4 {
			t.Fatalf("Len() = %d > MaxEntries=4", rl.Len())
		}
	}
	// Throttled IPv6 /64 bucket MUST STILL BE BLOCKED after the flood!
	if ok, retry := rl.Allow("2001:db8:abcd:1::1234"); ok || retry <= 0 {
		t.Fatalf("actively throttled /64 bucket was prematurely evicted by non-throttled flood! ok=%v retry=%v", ok, retry)
	}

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
	if ok, _ := rl2.Allow("192.0.2.10"); !ok {
		t.Fatal("192.0.2.10 3rd attempt should be allowed")
	}
	if ok, _ := rl2.Allow("192.0.2.10"); ok {
		t.Fatal("192.0.2.10 should have been preserved (count=2) and denied on 4th attempt")
	}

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
	if rl.Len() > 4 {
		t.Fatalf("concurrent Len() = %d > MaxEntries=4", rl.Len())
	}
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
			if got != tc.want {
				t.Fatalf("SanitizeUserAgent(%q) = %q (runes=%d), want %q (runes=%d)",
					tc.in, got, utf8.RuneCountInString(got), tc.want, utf8.RuneCountInString(tc.want))
			}
			if !utf8.ValidString(got) {
				t.Fatalf("SanitizeUserAgent returned invalid UTF-8: %q", got)
			}
			if utf8.RuneCountInString(got) > MaxUserAgentRunes {
				t.Fatalf("SanitizeUserAgent exceeded %d runes: %d", MaxUserAgentRunes, utf8.RuneCountInString(got))
			}
		})
	}
}

func TestUserAgentPersistenceAndSessionManagement(t *testing.T) {
	now := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)
	ctx := context.Background()

	pwdA := newTestPassword(t)
	pwdB := newTestPassword(t)
	adminA, err := mgr.CreateAdmin(ctx, "sessadmin-a", pwdA)
	if err != nil {
		t.Fatalf("CreateAdmin A: %v", err)
	}
	adminB, err := mgr.CreateAdmin(ctx, "sessadmin-b", pwdB)
	if err != nil {
		t.Fatalf("CreateAdmin B: %v", err)
	}

	// 1. LoginWithUserAgent sanitizes and persists User-Agent.
	resA1, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.10", "  Browser-One/1.0\r\nInjected  ")
	if err != nil || !resA1.Authenticated {
		t.Fatalf("LoginWithUserAgent A1 = (%+v, %v)", resA1, err)
	}
	now = now.Add(2 * time.Minute)
	resA2, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.11", "Browser-Two/2.0")
	if err != nil || !resA2.Authenticated {
		t.Fatalf("LoginWithUserAgent A2 = (%+v, %v)", resA2, err)
	}
	now = now.Add(2 * time.Minute)
	resA3, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.12", "Browser-Three/3.0")
	if err != nil || !resA3.Authenticated {
		t.Fatalf("LoginWithUserAgent A3 = (%+v, %v)", resA3, err)
	}
	resB1, err := mgr.LoginWithUserAgent(ctx, "sessadmin-b", pwdB, "198.51.100.10", "AdminB-Browser/1.0")
	if err != nil || !resB1.Authenticated {
		t.Fatalf("LoginWithUserAgent B1 = (%+v, %v)", resB1, err)
	}

	// Insert an already-expired session for adminA to verify ListSessions filters expired sessions out.
	if err := st.CreateSession(ctx, &store.Session{
		AdminID:    adminA.ID,
		TokenHash:  HashToken("expired-session-token-placeholder"),
		CSRFToken:  "expired-csrf-placeholder",
		UserAgent:  "ExpiredBrowser/0.1",
		ExpiresAt:  now.Add(-time.Second),
		LastSeenAt: now.Add(-time.Hour),
		CreatedAt:  now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}

	// Touch A1 so its last_seen_at becomes the newest among A's sessions.
	now = now.Add(5 * time.Minute)
	reqA1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA1.SessionToken})
	acA1, err := mgr.AuthenticateRequest(ctx, reqA1)
	if err != nil {
		t.Fatalf("AuthenticateRequest A1: %v", err)
	}
	if acA1.Session.UserAgent != "Browser-One/1.0Injected" {
		t.Fatalf("acA1.Session.UserAgent = %q, want %q", acA1.Session.UserAgent, "Browser-One/1.0Injected")
	}

	reqA2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA2.SessionToken})
	sessA2Row, err := st.GetSessionByTokenHash(ctx, HashToken(resA2.SessionToken))
	if err != nil {
		t.Fatalf("GetSessionByTokenHash A2: %v", err)
	}
	sessA3Row, err := st.GetSessionByTokenHash(ctx, HashToken(resA3.SessionToken))
	if err != nil {
		t.Fatalf("GetSessionByTokenHash A3: %v", err)
	}
	sessB1Row, err := st.GetSessionByTokenHash(ctx, HashToken(resB1.SessionToken))
	if err != nil {
		t.Fatalf("GetSessionByTokenHash B1: %v", err)
	}

	// 2. ListSessions returns active sessions ordered by last_seen_at DESC, id DESC with Current flag and zero secret fields.
	listedB, err := mgr.ListSessions(ctx, adminB.ID, sessB1Row.ID)
	if err != nil || len(listedB) != 1 || listedB[0].ID != sessB1Row.ID || !listedB[0].Current {
		t.Fatalf("ListSessions(adminB) = (%+v, %v), want 1 current session", listedB, err)
	}
	listed, err := mgr.ListSessions(ctx, adminA.ID, acA1.Session.ID)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listed) != 3 {
		t.Fatalf("len(listed) = %d, want 3: %+v", len(listed), listed)
	}
	if listed[0].ID != acA1.Session.ID || !listed[0].Current || listed[0].UserAgent != "Browser-One/1.0Injected" {
		t.Fatalf("listed[0] = %+v, want A1 current", listed[0])
	}
	if listed[1].ID != sessA3Row.ID || listed[1].Current || listed[1].UserAgent != "Browser-Three/3.0" {
		t.Fatalf("listed[1] = %+v, want A3 non-current", listed[1])
	}
	if listed[2].ID != sessA2Row.ID || listed[2].Current || listed[2].UserAgent != "Browser-Two/2.0" {
		t.Fatalf("listed[2] = %+v, want A2 non-current", listed[2])
	}

	// Verify SessionInfo JSON contract NEVER exposes token_hash or csrf_token.
	rawJSON, err := json.Marshal(listed)
	if err != nil {
		t.Fatalf("json.Marshal(listed): %v", err)
	}
	jsonText := string(rawJSON)
	for _, forbidden := range []string{"token_hash", "csrf_token", resA1.SessionToken, resA1.CSRFToken, HashToken(resA1.SessionToken)} {
		if strings.Contains(jsonText, forbidden) {
			t.Fatalf("SessionInfo JSON leaked forbidden content %q: %s", forbidden, jsonText)
		}
	}
	var decoded []map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(listed): %v", err)
	}
	expectedKeys := map[string]bool{
		"id": true, "current": true, "user_agent": true,
		"created_at": true, "last_seen_at": true, "expires_at": true,
	}
	if len(decoded[0]) != len(expectedKeys) {
		t.Fatalf("SessionInfo JSON keys = %v, want exact keys %v", decoded[0], expectedKeys)
	}
	for k := range expectedKeys {
		if _, ok := decoded[0][k]; !ok {
			t.Fatalf("SessionInfo JSON missing key %q: %s", k, jsonText)
		}
	}

	// 3. RevokeSession enforces cross-admin isolation and audits successful revoke.
	if err := mgr.RevokeSession(ctx, adminA.ID, "sessadmin-a", sessB1Row.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-admin RevokeSession err = %v, want store.ErrNotFound", err)
	}
	reqB1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqB1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resB1.SessionToken})
	if _, err := mgr.AuthenticateRequest(ctx, reqB1); err != nil {
		t.Fatalf("adminB session must stay valid after failed cross-admin revoke: %v", err)
	}

	if err := mgr.RevokeSession(ctx, adminA.ID, "sessadmin-a", sessA2Row.ID); err != nil {
		t.Fatalf("RevokeSession A2: %v", err)
	}
	if _, err := mgr.AuthenticateRequest(ctx, reqA2); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked session A2 err = %v, want ErrUnauthenticated", err)
	}
	revokeAudits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.session.revoke", Limit: 10})
	if err != nil || len(revokeAudits) != 1 || revokeAudits[0].Actor != "sessadmin-a" || revokeAudits[0].TargetKind != "session" {
		t.Fatalf("auth.session.revoke audits = (%+v, %v)", revokeAudits, err)
	}

	// 4. RevokeOtherSessions keeps only current session for adminA, preserves adminB, and audits.
	revokedCount, err := mgr.RevokeOtherSessions(ctx, adminA.ID, acA1.Session.ID, "sessadmin-a")
	if err != nil || revokedCount != 2 { // sessA3 + expired session
		t.Fatalf("RevokeOtherSessions = (%d, %v), want (2, nil)", revokedCount, err)
	}
	if _, err := mgr.AuthenticateRequest(ctx, reqA1); err != nil {
		t.Fatalf("current session A1 must stay valid: %v", err)
	}
	reqA3 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqA3.AddCookie(&http.Cookie{Name: SessionCookieName, Value: resA3.SessionToken})
	if _, err := mgr.AuthenticateRequest(ctx, reqA3); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("other session A3 err = %v, want ErrUnauthenticated", err)
	}
	if _, err := mgr.AuthenticateRequest(ctx, reqB1); err != nil {
		t.Fatalf("adminB session must stay valid after adminA RevokeOtherSessions: %v", err)
	}
	revokeOtherAudits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Action: "auth.sessions.revoke_others", Limit: 10})
	if err != nil || len(revokeOtherAudits) != 1 || !strings.Contains(revokeOtherAudits[0].MetaJSON, `"revoked":2`) {
		t.Fatalf("auth.sessions.revoke_others audits = (%+v, %v)", revokeOtherAudits, err)
	}

	// 5. TOTP rotation and completion WithUserAgent variants persist sanitized User-Agent.
	setup, err := mgr.BeginTOTPSetup(ctx, adminA.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	codeEnable, _ := GenerateTOTPCode(setup.Secret, now)
	recoveryCodes, rotatedEnable, err := mgr.EnableTOTPAndRotateSessionWithUserAgent(ctx, adminA.ID, codeEnable, "  TOTP-Enable-UA\n")
	if err != nil || rotatedEnable == nil {
		t.Fatalf("EnableTOTPAndRotateSessionWithUserAgent = (%v, %+v, %v)", len(recoveryCodes), rotatedEnable, err)
	}
	enableSess, err := st.GetSessionByTokenHash(ctx, HashToken(rotatedEnable.SessionToken))
	if err != nil || enableSess.UserAgent != "TOTP-Enable-UA" {
		t.Fatalf("enable rotated session UA = (%+v, %v), want TOTP-Enable-UA", enableSess, err)
	}

	now = now.Add(30 * time.Second)
	chRes, err := mgr.LoginWithUserAgent(ctx, "sessadmin-a", pwdA, "192.0.2.15", "IgnoredBeforeTOTP")
	if err != nil || !chRes.TOTPRequired {
		t.Fatalf("LoginWithUserAgent challenge = (%+v, %v)", chRes, err)
	}
	codeLogin, _ := GenerateTOTPCode(setup.Secret, now)
	totpLoginRes, err := mgr.CompleteTOTPWithUserAgent(ctx, chRes.ChallengeToken, codeLogin, "192.0.2.15", "TOTP-Complete-UA\r\n")
	if err != nil || !totpLoginRes.Authenticated {
		t.Fatalf("CompleteTOTPWithUserAgent = (%+v, %v)", totpLoginRes, err)
	}
	totpSess, err := st.GetSessionByTokenHash(ctx, HashToken(totpLoginRes.SessionToken))
	if err != nil || totpSess.UserAgent != "TOTP-Complete-UA" {
		t.Fatalf("CompleteTOTP session UA = (%+v, %v), want TOTP-Complete-UA", totpSess, err)
	}

	rotatedDisable, err := mgr.DisableTOTPAndRotateSessionWithUserAgent(ctx, adminA.ID, pwdA, recoveryCodes[0], "\tTOTP-Disable-UA ")
	if err != nil || rotatedDisable == nil {
		t.Fatalf("DisableTOTPAndRotateSessionWithUserAgent = (%+v, %v)", rotatedDisable, err)
	}
	disableSess, err := st.GetSessionByTokenHash(ctx, HashToken(rotatedDisable.SessionToken))
	if err != nil || disableSess.UserAgent != "TOTP-Disable-UA" {
		t.Fatalf("disable rotated session UA = (%+v, %v), want TOTP-Disable-UA", disableSess, err)
	}
}

func TestChangePasswordFlowsAndSecurity(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	mgr, st, _ := newTestManager(t, &now)
	ctx := context.Background()

	pwd1 := newTestPassword(t)
	pwd2 := newTestPassword(t)
	pwd3 := newTestPassword(t)
	pwd4 := newTestPassword(t)

	admin, err := mgr.CreateAdmin(ctx, "pwdadmin", pwd1)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	// Create two active sessions before password change.
	s1, err := mgr.LoginWithUserAgent(ctx, "pwdadmin", pwd1, "192.0.2.1", "Old-UA-1")
	if err != nil {
		t.Fatalf("Login s1: %v", err)
	}
	s2, err := mgr.LoginWithUserAgent(ctx, "pwdadmin", pwd1, "192.0.2.2", "Old-UA-2")
	if err != nil {
		t.Fatalf("Login s2: %v", err)
	}

	// 1. Weak new password fails fast without revoking sessions.
	if _, err := mgr.ChangePassword(ctx, admin.ID, pwd1, "short", "", "New-UA"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak password err = %v, want ErrWeakPassword", err)
	}
	// 2. Wrong current password fails with ErrInvalidCredentials without revoking sessions.
	if _, err := mgr.ChangePassword(ctx, admin.ID, "wrong-current-password", pwd2, "", "New-UA"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong current password err = %v, want ErrInvalidCredentials", err)
	}
	// Both existing sessions must still be valid.
	for _, tok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
		if _, err := mgr.AuthenticateRequest(ctx, req); err != nil {
			t.Fatalf("session should remain valid after failed ChangePassword: %v", err)
		}
	}

	// 3. Valid password change without TOTP revokes all prior sessions and issues a fresh session with sanitized UA.
	fresh1, err := mgr.ChangePassword(ctx, admin.ID, pwd1, pwd2, "", "  Changed-UA/1.0\r\nBad  ")
	if err != nil || !fresh1.Authenticated || fresh1.SessionToken == "" || fresh1.CSRFToken == "" {
		t.Fatalf("ChangePassword (no TOTP) = (%+v, %v)", fresh1, err)
	}
	for _, oldTok := range []string{s1.SessionToken, s2.SessionToken} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: oldTok})
		if _, err := mgr.AuthenticateRequest(ctx, req); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("old session must be revoked after ChangePassword, got err=%v", err)
		}
	}
	reqFresh1 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqFresh1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: fresh1.SessionToken})
	acFresh1, err := mgr.AuthenticateRequest(ctx, reqFresh1)
	if err != nil || acFresh1.Session.UserAgent != "Changed-UA/1.0Bad" {
		t.Fatalf("fresh1 auth context = (%+v, %v), want UA=Changed-UA/1.0Bad", acFresh1, err)
	}
	if _, err := mgr.Login(ctx, "pwdadmin", pwd1, "192.0.2.3"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password must fail Login, got err=%v", err)
	}
	if res, err := mgr.Login(ctx, "pwdadmin", pwd2, "192.0.2.3"); err != nil || !res.Authenticated {
		t.Fatalf("new password Login = (%+v, %v), want authenticated", res, err)
	}

	// 4. Enable TOTP and verify ChangePassword enforces TOTP/recovery code, replay protection, and challenge revocation.
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	setupCode, _ := GenerateTOTPCode(setup.Secret, now)
	recoveryCodes, rotatedTOTP, err := mgr.EnableTOTPAndRotateSessionWithUserAgent(ctx, admin.ID, setupCode, "TOTP-Setup-UA")
	if err != nil {
		t.Fatalf("EnableTOTPAndRotateSessionWithUserAgent: %v", err)
	}

	// Create a pending TOTP login challenge that MUST be revoked by ChangePassword.
	pendingCh, err := mgr.Login(ctx, "pwdadmin", pwd2, "192.0.2.4")
	if err != nil || !pendingCh.TOTPRequired {
		t.Fatalf("Login pending challenge = (%+v, %v)", pendingCh, err)
	}

	// Missing code, wrong code, and replayed setup code all fail closed.
	if _, err := mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, "", "TOTP-Changed-UA"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("missing TOTP code err = %v, want ErrInvalidTOTPCode", err)
	}
	if _, err := mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, "000000", "TOTP-Changed-UA"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("wrong TOTP code err = %v, want ErrInvalidTOTPCode", err)
	}
	if _, err := mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, setupCode, "TOTP-Changed-UA"); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("replayed setup TOTP code err = %v, want ErrTOTPReplay", err)
	}

	// Advance 30s and change password with valid live TOTP code.
	now = now.Add(30 * time.Second)
	liveCode, _ := GenerateTOTPCode(setup.Secret, now)
	fresh2, err := mgr.ChangePassword(ctx, admin.ID, pwd2, pwd3, liveCode, "TOTP-Changed-UA")
	if err != nil || !fresh2.Authenticated || !fresh2.Admin.TOTPEnabled {
		t.Fatalf("ChangePassword with live TOTP = (%+v, %v)", fresh2, err)
	}
	// Prior session and pending TOTP challenge must both be revoked.
	reqOldTOTP := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
	reqOldTOTP.AddCookie(&http.Cookie{Name: SessionCookieName, Value: rotatedTOTP.SessionToken})
	if _, err := mgr.AuthenticateRequest(ctx, reqOldTOTP); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("prior session after TOTP ChangePassword err = %v, want ErrUnauthenticated", err)
	}
	now = now.Add(30 * time.Second)
	nextStepCode, _ := GenerateTOTPCode(setup.Secret, now)
	if _, err := mgr.CompleteTOTP(ctx, pendingCh.ChallengeToken, nextStepCode, "192.0.2.4"); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("pending challenge after ChangePassword err = %v, want ErrInvalidChallenge", err)
	}

	// Change password with a single-use recovery code; reusing the recovery code must fail.
	fresh3, err := mgr.ChangePassword(ctx, admin.ID, pwd3, pwd4, recoveryCodes[0], "Recovery-Changed-UA")
	if err != nil || !fresh3.Authenticated {
		t.Fatalf("ChangePassword with recovery code = (%+v, %v)", fresh3, err)
	}
	if _, err := mgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[0], "Replay-Recovery-UA"); !errors.Is(err, ErrInvalidTOTPCode) {
		t.Fatalf("reused recovery code err = %v, want ErrInvalidTOTPCode", err)
	}

	// 5. Saturated Argon2 semaphore fails with ErrAuthBusy without burning a recovery code.
	busyMgr, err := NewManager(ManagerConfig{
		Store:                st,
		Cipher:               mgr.cipher,
		Now:                  mgr.now,
		Argon2MaxConcurrency: 1,
		Argon2AcquireTimeout: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewManager busy: %v", err)
	}
	busyMgr.hashSem <- struct{}{}
	if _, err := busyMgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[1], "Busy-UA"); !errors.Is(err, ErrAuthBusy) {
		<-busyMgr.hashSem
		t.Fatalf("saturated ChangePassword err = %v, want ErrAuthBusy", err)
	}
	<-busyMgr.hashSem
	// Recovery code [1] must STILL work because ErrAuthBusy never burned it!
	if _, err := busyMgr.ChangePassword(ctx, admin.ID, pwd4, pwd1, recoveryCodes[1], "Unburned-RC-UA"); err != nil {
		t.Fatalf("unburned recovery code failed after ErrAuthBusy: %v", err)
	}

	// 6. Verify Cipher==nil fails closed with ErrEncryptionRequired when TOTP is enabled.
	noCipherMgr, err := NewManager(ManagerConfig{
		Store: st,
		Now:   mgr.now,
	})
	if err != nil {
		t.Fatalf("NewManager noCipher: %v", err)
	}
	if _, err := noCipherMgr.ChangePassword(ctx, admin.ID, pwd1, pwd2, recoveryCodes[2], "NoCipher-UA"); !errors.Is(err, ErrEncryptionRequired) {
		t.Fatalf("ChangePassword with nil cipher err = %v, want ErrEncryptionRequired", err)
	}

	// 7. Audit log records auth.password.change and NEVER leaks passwords, TOTP secrets, recovery codes, or tokens.
	audits, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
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
			if sec != "" && strings.Contains(blob, sec) {
				t.Fatalf("secret leaked into audit_log entry %d (%s): %s", entry.ID, entry.Action, entry.MetaJSON)
			}
		}
	}
	if changeCount != 4 {
		t.Fatalf("auth.password.change audit count = %d, want 4", changeCount)
	}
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
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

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
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	pwd1 := newTestPassword(t)
	pwd2 := newTestPassword(t)
	pwd3 := newTestPassword(t)
	admin, err := mgr.CreateAdmin(ctx, "toctou-admin", pwd1)
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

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

	if loginRes, err := mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd1, "192.0.2.10", "StaleLogin-UA"); !errors.Is(err, ErrInvalidCredentials) || loginRes != nil {
		t.Fatalf("stale LoginWithUserAgent after concurrent ChangePassword = (%+v, %v), want (nil, ErrInvalidCredentials)", loginRes, err)
	}
	if changeErr != nil || changeRes == nil || !changeRes.Authenticated {
		t.Fatalf("ChangePassword during hook = (%+v, %v)", changeRes, changeErr)
	}
	sessions, err := st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(sessions) != 1 || sessions[0].TokenHash != HashToken(changeRes.SessionToken) {
		t.Fatalf("expected only ChangePassword session to survive, got %+v err=%v", sessions, err)
	}

	// 2. Deterministic TOCTOU: ResetAdminPassword runs AFTER LoginWithUserAgent verifies pwd2
	// and BEFORE LoginWithUserAgent acquires totpMu. Login MUST fail closed and 0 sessions survive.
	var resetErr error
	hs.mu.Lock()
	hs.onDeleteExpiredSessions = func() {
		resetErr = mgr.ResetAdminPassword(ctx, admin.ID, pwd3)
	}
	hs.mu.Unlock()

	if loginRes, err := mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd2, "192.0.2.11", "StaleLogin2-UA"); !errors.Is(err, ErrInvalidCredentials) || loginRes != nil {
		t.Fatalf("stale LoginWithUserAgent after concurrent ResetAdminPassword = (%+v, %v), want (nil, ErrInvalidCredentials)", loginRes, err)
	}
	if resetErr != nil {
		t.Fatalf("ResetAdminPassword during hook: %v", resetErr)
	}
	sessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("expected 0 sessions after ResetAdminPassword, got %d err=%v", len(sessions), err)
	}

	// 3. Deterministic TOCTOU: EnableTOTP runs AFTER LoginWithUserAgent verifies pwd3 (when 2FA
	// was disabled) and BEFORE LoginWithUserAgent acquires totpMu. Login MUST observe newly
	// enabled TOTP and return a challenge instead of issuing a 1FA session!
	setup, err := mgr.BeginTOTPSetup(ctx, admin.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	setupCode, _ := GenerateTOTPCode(setup.Secret, nowFn())
	var enableErr error
	hs.mu.Lock()
	hs.onDeleteExpiredSessions = func() {
		_, enableErr = mgr.EnableTOTP(ctx, admin.ID, setupCode)
	}
	hs.mu.Unlock()

	chRes, err := mgr.LoginWithUserAgent(ctx, "toctou-admin", pwd3, "192.0.2.12", "Race2FA-UA")
	if enableErr != nil {
		t.Fatalf("EnableTOTP during hook: %v", enableErr)
	}
	if err != nil || chRes == nil || chRes.Authenticated || !chRes.TOTPRequired || chRes.ChallengeToken == "" {
		t.Fatalf("LoginWithUserAgent after concurrent EnableTOTP = (%+v, %v), want TOTP challenge without session", chRes, err)
	}
	sessions, err = st.ListSessionsByAdminID(ctx, admin.ID)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("expected 0 sessions issued when TOTP enabled concurrently, got %d err=%v", len(sessions), err)
	}

	// 4. Verify fallback path on mock AuthStore without passwordRotateStore.
	fallbackMgr, err := NewManager(ManagerConfig{
		Store:  nonPersistentAuthStore{AuthStore: st},
		Cipher: mgr.cipher,
		Now:    nowFn,
	})
	if err != nil {
		t.Fatalf("NewManager fallback: %v", err)
	}
	pwd4 := newTestPassword(t)
	if err := fallbackMgr.ResetAdminPassword(ctx, admin.ID, pwd4); err != nil {
		t.Fatalf("fallback ResetAdminPassword: %v", err)
	}
	clockMu.Lock()
	now = now.Add(30 * time.Second)
	clockMu.Unlock()
	stepCode, _ := GenerateTOTPCode(setup.Secret, nowFn())
	pwd5 := newTestPassword(t)
	fbFresh, err := fallbackMgr.ChangePassword(ctx, admin.ID, pwd4, pwd5, stepCode, "Fallback-UA")
	if err != nil || !fbFresh.Authenticated {
		t.Fatalf("fallback ChangePassword = (%+v, %v)", fbFresh, err)
	}
}

func TestConcurrentLoginAndTOTPCompletionVsPasswordRotationRace(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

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
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// Part A: Concurrent LoginWithUserAgent vs ChangePassword and ResetAdminPassword (no TOTP).
	curPwd := newTestPassword(t)
	adminA, err := mgr.CreateAdmin(ctx, "race-nototp", curPwd)
	if err != nil {
		t.Fatalf("CreateAdmin race-nototp: %v", err)
	}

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
			if cpErr != nil || cpRes == nil || !cpRes.Authenticated {
				t.Fatalf("iter %d ChangePassword failed: res=%+v err=%v", iter, cpRes, cpErr)
			}
			// Invariant: ONLY cpRes's session may survive; every concurrent old-password login session is revoked.
			active, err := st.ListSessionsByAdminID(ctx, adminA.ID)
			if err != nil {
				t.Fatalf("ListSessionsByAdminID: %v", err)
			}
			if len(active) != 1 || active[0].TokenHash != HashToken(cpRes.SessionToken) {
				t.Fatalf("iter %d surviving sessions = %d, want only ChangePassword session", iter, len(active))
			}
			for idx, lr := range loginResults {
				if lr == nil || lr.SessionToken == "" {
					continue
				}
				req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
				req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: lr.SessionToken})
				if _, authErr := mgr.AuthenticateRequest(ctx, req); !errors.Is(authErr, ErrUnauthenticated) {
					t.Fatalf("iter %d login[%d] session bypassed ChangePassword revocation! err=%v", iter, idx, authErr)
				}
			}
		} else {
			var rErr error
			wg.Add(1)
			go func() {
				defer wg.Done()
				rErr = mgr.ResetAdminPassword(ctx, adminA.ID, nextPwd)
			}()
			wg.Wait()
			if rErr != nil {
				t.Fatalf("iter %d ResetAdminPassword failed: %v", iter, rErr)
			}
			// Invariant: ZERO sessions may survive ResetAdminPassword.
			active, err := st.ListSessionsByAdminID(ctx, adminA.ID)
			if err != nil {
				t.Fatalf("ListSessionsByAdminID: %v", err)
			}
			if len(active) != 0 {
				t.Fatalf("iter %d surviving sessions after ResetAdminPassword = %d, want 0", iter, len(active))
			}
		}
		curPwd = nextPwd
	}

	// Part B: Concurrent CompleteTOTPWithUserAgent vs ChangePassword and ResetAdminPassword (TOTP enabled).
	curPwdB := newTestPassword(t)
	adminB, err := mgr.CreateAdmin(ctx, "race-totp", curPwdB)
	if err != nil {
		t.Fatalf("CreateAdmin race-totp: %v", err)
	}
	setup, err := mgr.BeginTOTPSetup(ctx, adminB.ID)
	if err != nil {
		t.Fatalf("BeginTOTPSetup: %v", err)
	}
	enableCode, _ := GenerateTOTPCode(setup.Secret, nowFn())
	recoveryCodes, err := mgr.EnableTOTP(ctx, adminB.ID, enableCode)
	if err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}

	for iter := 0; iter < 4; iter++ {
		clockMu.Lock()
		now = now.Add(30 * time.Second)
		clockMu.Unlock()

		ch, err := mgr.LoginWithUserAgent(ctx, "race-totp", curPwdB, "198.51.100.30", "PreTOTP-UA")
		if err != nil || !ch.TOTPRequired {
			t.Fatalf("iter %d Login challenge = (%+v, %v)", iter, ch, err)
		}
		totpCode, _ := GenerateTOTPCode(setup.Secret, nowFn())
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
			if cpErr != nil || cpRes == nil || !cpRes.Authenticated {
				t.Fatalf("iter %d TOTP ChangePassword failed: res=%+v err=%v", iter, cpRes, cpErr)
			}
			active, err := st.ListSessionsByAdminID(ctx, adminB.ID)
			if err != nil {
				t.Fatalf("ListSessionsByAdminID: %v", err)
			}
			if len(active) != 1 || active[0].TokenHash != HashToken(cpRes.SessionToken) {
				t.Fatalf("iter %d surviving sessions = %d, want only ChangePassword session", iter, len(active))
			}
		} else {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startGate
				resetErr = mgr.ResetAdminPassword(ctx, adminB.ID, nextPwd)
			}()
			close(startGate)
			wg.Wait()
			if resetErr != nil {
				t.Fatalf("iter %d TOTP ResetAdminPassword failed: %v", iter, resetErr)
			}
			active, err := st.ListSessionsByAdminID(ctx, adminB.ID)
			if err != nil {
				t.Fatalf("ListSessionsByAdminID: %v", err)
			}
			if len(active) != 0 {
				t.Fatalf("iter %d surviving sessions after ResetAdminPassword = %d, want 0", iter, len(active))
			}
		}

		if totpRes != nil && totpRes.SessionToken != "" {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/api/v1/auth/me", nil)
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: totpRes.SessionToken})
			if _, authErr := mgr.AuthenticateRequest(ctx, req); !errors.Is(authErr, ErrUnauthenticated) {
				t.Fatalf("iter %d CompleteTOTP session bypassed password rotation! err=%v", iter, authErr)
			}
		}
		curPwdB = nextPwd
	}
}
