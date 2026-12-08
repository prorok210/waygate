package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
	"github.com/prorok210/waygate/web"
)

var (
	cachedTestAdminOnce sync.Once
	cachedTestAdminPwd  string
	cachedTestAdminHash string
	cachedTestAdminErr  error

	serverPluginOnce sync.Once
	serverPluginDir  string
	serverPluginErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if serverPluginDir != "" {
		_ = os.RemoveAll(serverPluginDir)
	}
	os.Exit(code)
}

func sharedServerPluginsDir(t *testing.T) string {
	t.Helper()
	serverPluginOnce.Do(func() {
		dir, err := os.MkdirTemp("", "waygate-server-plugins-*")
		if err != nil {
			serverPluginErr = err
			return
		}
		if err := os.Chmod(dir, 0o750); err != nil {
			serverPluginErr = err
			return
		}
		for _, name := range []string{"example-vm", "example-dns"} {
			binPath := filepath.Join(dir, name)
			cmd := exec.Command("go", "build", "-o", binPath, "../../cmd/waygate-provider-example")
			if out, bErr := cmd.CombinedOutput(); bErr != nil {
				serverPluginErr = fmt.Errorf("build %s: %w: %s", name, bErr, string(out))
				return
			}
			if err := os.Chmod(binPath, 0o750); err != nil {
				serverPluginErr = err
				return
			}
			warm := exec.Command(binPath)
			warm.Stdin = strings.NewReader(`{"protocol_version":1,"action":"manifest"}`)
			if out, wErr := warm.CombinedOutput(); wErr != nil {
				serverPluginErr = fmt.Errorf("warm %s: %w: %s", name, wErr, string(out))
				return
			}
		}
		serverPluginDir = dir
	})
	require.NoError(t, serverPluginErr)
	return serverPluginDir
}

// getCachedTestAdminCreds computes a genuine 64 MiB Argon2id password hash once per
// go test process so newTestEnv can seed SQLite without repeating Argon2id on every test.
func getCachedTestAdminCreds(t *testing.T) (string, string) {
	t.Helper()
	cachedTestAdminOnce.Do(func() {
		tok, err := crypto.RandomToken(18)
		if err != nil {
			cachedTestAdminErr = err
			return
		}
		cachedTestAdminPwd = "Adm!" + tok
		cachedTestAdminHash, cachedTestAdminErr = auth.HashPassword(cachedTestAdminPwd)
	})
	require.NoError(t, cachedTestAdminErr, "compute cached test admin Argon2id hash")
	return cachedTestAdminPwd, cachedTestAdminHash
}

type testEnv struct {
	srv      *Server
	st       *store.Store
	box      *crypto.Box
	nowMu    sync.Mutex
	now      time.Time
	adminID  int64
	adminPwd string
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "data", "test.db")
	st, err := store.Open(dbPath)
	require.NoError(t, err, "open store")
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func newTestEnv(t *testing.T, opts ...func(*Config)) *testEnv {
	t.Helper()

	st := openTestStore(t)

	key := make([]byte, crypto.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err, "rand key")
	box, err := crypto.NewBox(key)
	require.NoError(t, err, "new box")

	env := &testEnv{
		st:  st,
		box: box,
		now: time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC),
	}
	nowFn := func() time.Time {
		env.nowMu.Lock()
		defer env.nowMu.Unlock()
		return env.now
	}

	cfg := Config{
		Store:      st,
		Cipher:     box,
		SubBaseURL: "https://sub.example.com",
		SubPrefix:  "sub",
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      100,
			Window:     time.Minute,
			MaxEntries: 128,
			Now:        nowFn,
		}),
		Now: nowFn,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	srv, err := New(cfg)
	require.NoError(t, err, "server.New")
	env.srv = srv

	adminPwd, adminHash := getCachedTestAdminCreds(t)
	env.adminPwd = adminPwd
	now := env.currentTime()
	admin := &store.Admin{
		Username:           "admin",
		PasswordHash:       adminHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, st.CreateAdmin(context.Background(), admin), "seed admin")
	env.adminID = admin.ID
	return env
}

func (e *testEnv) advance(d time.Duration) {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	e.now = e.now.Add(d)
}

func (e *testEnv) currentTime() time.Time {
	e.nowMu.Lock()
	defer e.nowMu.Unlock()
	return e.now
}

type clientSession struct {
	cookies []*http.Cookie
	csrf    string
}

// fastLogin seeds a valid SQLite session row for the test admin, avoiding redundant
// 64 MiB Argon2id password logins in non-auth CRUD endpoint tests while still exercising
// real session lookup, Origin/Sec-Fetch-Site checks, and CSRF verification.
func (e *testEnv) fastLogin(t *testing.T) *clientSession {
	t.Helper()
	return e.fastLoginWithUA(t, "")
}

func (e *testEnv) fastLoginWithUA(t *testing.T, userAgent string) *clientSession {
	t.Helper()
	sessToken, err := crypto.RandomToken(auth.SessionTokenBytes)
	require.NoError(t, err, "generate session token")
	csrfToken, err := crypto.RandomToken(auth.CSRFTokenBytes)
	require.NoError(t, err, "generate csrf token")
	now := e.currentTime()
	sess := &store.Session{
		AdminID:    e.adminID,
		TokenHash:  auth.HashToken(sessToken),
		CSRFToken:  csrfToken,
		UserAgent:  auth.SanitizeUserAgent(userAgent),
		ExpiresAt:  now.Add(auth.DefaultSessionTTL),
		LastSeenAt: now,
		CreatedAt:  now,
	}
	require.NoError(t, e.st.CreateSession(context.Background(), sess), "seed session")
	return &clientSession{
		cookies: []*http.Cookie{
			{Name: auth.SessionCookieName, Value: sessToken, Path: "/"},
			{Name: auth.CSRFCookieName, Value: csrfToken, Path: "/"},
		},
		csrf: csrfToken,
	}
}

func (e *testEnv) login(t *testing.T) *clientSession {
	t.Helper()
	rec := e.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": e.adminPwd,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp LoginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if !resp.Authenticated || resp.CSRFToken == "" {
		t.Fatalf("expected authenticated login, got %+v", resp)
	}
	return &clientSession{
		cookies: rec.Result().Cookies(),
		csrf:    resp.CSRFToken,
	}
}

func (e *testEnv) doReq(method, path string, body any, sess *clientSession) *httptest.ResponseRecorder {
	var rBody io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			rBody = strings.NewReader(v)
		case []byte:
			rBody = bytes.NewReader(v)
		default:
			raw, _ := json.Marshal(v)
			rBody = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, rBody)
	req.Host = "127.0.0.1:8090"
	req.RemoteAddr = "192.0.2.50:41234"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth.IsUnsafeMethod(method) {
		req.Header.Set("Origin", "http://127.0.0.1:8090")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if sess != nil {
		for _, c := range sess.cookies {
			req.AddCookie(c)
		}
		if auth.IsUnsafeMethod(method) && sess.csrf != "" {
			req.Header.Set(auth.CSRFHeaderName, sess.csrf)
		}
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func assertNoSecretLeak(t *testing.T, label, payload string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if strings.Contains(payload, s) {
			t.Fatalf("%s leaked forbidden secret %q", label, s)
		}
	}
	for _, field := range []string{"reality_private_key_enc", "config_enc", "password_hash", "totp_secret_enc"} {
		if strings.Contains(payload, `"`+field+`"`) {
			t.Fatalf("%s exposed forbidden field %q", label, field)
		}
	}
}

func TestValidateAdminListenAddr(t *testing.T) {
	t.Parallel()

	def, err := NormalizeAdminListenAddr("")
	require.NoError(t, err)
	assert.Equal(t, DefaultAdminListenAddr, def)

	valid := []string{
		"127.0.0.1:8090",
		"127.0.0.5:8443",
		"[::1]:8090",
		"10.250.0.1:8090",
		"172.28.240.1:8090",
		"192.168.10.5:8090",
		"[fd00:db8::1]:8090",
		"100.64.0.1:8090",
		":8090",
		"0.0.0.0:8090",
		"[::]:8090",
		"198.51.100.10:8090",
		"203.0.113.5:8090",
		"[2001:db8::1]:8090",
	}
	for _, addr := range valid {
		require.NoError(t, ValidateAdminListenAddr(addr), "expected %q valid", addr)
	}

	invalid := []string{
		"",
		" 127.0.0.1:8090",
		"127.0.0.1:8090\n",
		"169.254.1.1:8090",
		"[fe80::1]:8090",
		"[fe80::1%eth0]:8090",
		"224.0.0.1:8090",
		"[ff02::1]:8090",
		"[127.0.0.1]:8090",
		"[]:8090",
		"example.com:8090",
		"localhost:8090",
		":0",
		":08090",
		"127.0.0.1:0",
		"127.0.0.1:08090",
		"127.0.0.1:70000",
	}
	for _, addr := range invalid {
		require.ErrorIs(t, ValidateAdminListenAddr(addr), ErrUnsafeListenAddr, "expected ErrUnsafeListenAddr for %q", addr)
	}

	hsWildcard, err := NewHTTPServer("0.0.0.0:8090", http.NotFoundHandler())
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0:8090", hsWildcard.Addr)

	_, err = NewHTTPServer("example.com:8090", http.NotFoundHandler())
	require.ErrorIs(t, err, ErrUnsafeListenAddr)

	hs, err := NewHTTPServer("", http.NotFoundHandler())
	require.NoError(t, err)
	assert.Equal(t, DefaultAdminListenAddr, hs.Addr)

	// NormalizeAdminListenAddr and NewHTTPServer must reject leading/trailing ASCII
	// control characters and non-ASCII Unicode whitespace/controls before trimming spaces.
	for _, ctrlAddr := range []string{
		"127.0.0.1:8090\n",
		"\r127.0.0.1:8090",
		"\t127.0.0.1:8090",
		"\v127.0.0.1:8090",
		"\f127.0.0.1:8090",
		"\n",
		"\r\n",
		"\u0085127.0.0.1:8090",
		"\u0085",
		"\u00a0127.0.0.1:8090",
	} {
		_, err := NormalizeAdminListenAddr(ctrlAddr)
		require.ErrorIs(t, err, ErrUnsafeListenAddr, "NormalizeAdminListenAddr(%q)", ctrlAddr)
		_, err = NewHTTPServer(ctrlAddr, http.NotFoundHandler())
		require.ErrorIs(t, err, ErrUnsafeListenAddr, "NewHTTPServer(%q)", ctrlAddr)
	}
}

func TestAuthTOTPCSRFRateLimitAndStrictJSON(t *testing.T) {
	var env *testEnv
	env = newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      4,
			Window:     time.Minute,
			MaxEntries: 32,
			Now:        func() time.Time { return env.currentTime() },
		})
	})

	// 1. Public health endpoint & security headers.
	rec := env.doReq(http.MethodGet, "/api/v1/health", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("X-Frame-Options") != "DENY" ||
		rec.Header().Get("Referrer-Policy") != "no-referrer" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing required security headers: %+v", rec.Header())
	}
	var health HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil || health.Status != "ok" {
		t.Fatalf("unexpected health body: %s", rec.Body.String())
	}

	// 2. Unauthenticated access to protected route returns 401 envelope.
	rec = env.doReq(http.MethodGet, "/api/v1/nodes", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}

	// 3. Cross-site Origin on login fails closed with 403 (and doesn't burn auth).
	crossReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"x"}`))
	crossReq.Host = "127.0.0.1:8090"
	crossReq.Header.Set("Origin", "http://evil.example.com")
	crossRec := httptest.NewRecorder()
	env.srv.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-site login, got %d", crossRec.Code)
	}

	// Form Content-Type rejected on login.
	formReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login", strings.NewReader(`username=admin`))
	formReq.Host = "127.0.0.1:8090"
	formReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	formRec := httptest.NewRecorder()
	env.srv.ServeHTTP(formRec, formReq)
	if formRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 for form content-type on login, got %d", formRec.Code)
	}

	// 4. Strict JSON checks: unknown field -> 400, trailing tokens -> 400, >1 MiB -> 413.
	sess := env.login(t)
	rec = env.doReq(http.MethodPost, "/api/v1/users", `{"username":"alice","unexpected_field":1}`, sess)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field, got %d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.doReq(http.MethodPost, "/api/v1/users", `{"username":"alice"}{"extra":1}`, sess)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on trailing JSON, got %d", rec.Code)
	}
	huge := `{"username":"` + strings.Repeat("a", int(maxJSONBodyBytes)+16) + `"}`
	rec = env.doReq(http.MethodPost, "/api/v1/users", huge, sess)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on >1MiB body, got %d", rec.Code)
	}

	// 5. CSRF rejection on authenticated unsafe routes (missing token, wrong token, bad Sec-Fetch-Site).
	noCSRF := &clientSession{cookies: sess.cookies, csrf: ""}
	rec = env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": "bob"}, noCSRF)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF token, got %d", rec.Code)
	}
	wrongCSRF := &clientSession{cookies: sess.cookies, csrf: "wrong-token"}
	rec = env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": "bob"}, wrongCSRF)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 wrong CSRF token, got %d", rec.Code)
	}

	// 6. GET /api/v1/auth/me returns admin identity + csrf_token + waygate_csrf cookie.
	rec = env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("/auth/me failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "/auth/me", rec.Body.String(), env.adminPwd)

	// 7. Full TOTP setup -> enable -> logout -> challenge login -> replay reject -> recovery code -> disable.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp/setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var setupResp TOTPSetupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &setupResp); err != nil || setupResp.Secret == "" {
		t.Fatalf("unexpected setup response: %s", rec.Body.String())
	}

	// Wrong code on enable returns 400 (NOT 401 so SPA stays logged in).
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": "000000"}, sess)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong totp/enable code, got %d", rec.Code)
	}

	code1, _ := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code1}, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp/enable failed: %d %s", rec.Code, rec.Body.String())
	}
	var enableResp TOTPEnableResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &enableResp); err != nil || !enableResp.TOTPEnabled || len(enableResp.RecoveryCodes) != 8 || enableResp.CSRFToken == "" {
		t.Fatalf("unexpected enable response: %s", rec.Body.String())
	}
	// Prior session is revoked on TOTP enable; caller receives rotated session + CSRF cookie pair.
	if oldRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess); oldRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old session revoked after totp/enable, got %d", oldRec.Code)
	}
	sess = &clientSession{cookies: rec.Result().Cookies(), csrf: enableResp.CSRFToken}

	// Logout clears cookies and revokes rotated session.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/logout", nil, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", rec.Code)
	}

	// Advance window to reset rate limit before testing TOTP login flow.
	env.advance(2 * time.Minute)

	// Login with TOTP enabled returns challenge_token and sets ZERO session cookies.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": env.adminPwd,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("TOTP login step 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("expected zero cookies before TOTP verification, got %d", len(rec.Result().Cookies()))
	}
	var chResp LoginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &chResp); err != nil || !chResp.TOTPRequired || chResp.Authenticated || chResp.ChallengeToken == "" {
		t.Fatalf("unexpected TOTP challenge response: %s", rec.Body.String())
	}

	// Verify TOTP step 2 succeeds with live code and issues full session.
	code2, _ := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": chResp.ChallengeToken,
		"code":            code2,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("TOTP verify failed: %d %s", rec.Code, rec.Body.String())
	}
	var fullLogin LoginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fullLogin); err != nil || !fullLogin.Authenticated || fullLogin.CSRFToken == "" {
		t.Fatalf("unexpected TOTP verify response: %s", rec.Body.String())
	}
	sess2 := &clientSession{cookies: rec.Result().Cookies(), csrf: fullLogin.CSRFToken}

	// Reusing challenge token fails 401.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": chResp.ChallengeToken,
		"code":            code2,
	}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused challenge, got %d", rec.Code)
	}

	// Disable TOTP with current password + single-use recovery code rotates session + CSRF.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": env.adminPwd,
		"code":     enableResp.RecoveryCodes[0],
	}, sess2)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp/disable failed: %d %s", rec.Code, rec.Body.String())
	}
	var disableResp TOTPDisableResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &disableResp); err != nil || disableResp.TOTPEnabled || disableResp.CSRFToken == "" {
		t.Fatalf("unexpected disable response: %s", rec.Body.String())
	}
	if oldRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess2); oldRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old session revoked after totp/disable, got %d", oldRec.Code)
	}
	sess2 = &clientSession{cookies: rec.Result().Cookies(), csrf: disableResp.CSRFToken}

	// 8. Rate limiter returns 429 + Retry-After after 4 requests from the same IP.
	env.advance(2 * time.Minute)
	for i := 0; i < 4; i++ {
		r := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "admin", "password": "wrong-password-1234"}, nil)
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, r.Code)
		}
	}
	r429 := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "admin", "password": "wrong-password-1234"}, nil)
	if r429.Code != http.StatusTooManyRequests || r429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got status=%d headers=%+v", r429.Code, r429.Header())
	}

	// Verify audit log contains zero secrets.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=100", nil, sess2)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit list failed: %d", auditRec.Code)
	}
	secrets := append([]string{env.adminPwd, setupResp.Secret, chResp.ChallengeToken, fullLogin.CSRFToken}, enableResp.RecoveryCodes...)
	assertNoSecretLeak(t, "audit log", auditRec.Body.String(), secrets...)
}

func TestNodesUsersAndSubscriptionsAPI(t *testing.T) {
	// First check nil NodeController fails closed with 503.
	envNil := newTestEnv(t)
	sessNil := envNil.fastLogin(t)

	exitKP, err := xray.GenerateRealityKeypair()
	require.NoError(t, err, "GenerateRealityKeypair exit")
	privKey := exitKP.PrivateKey
	rec := envNil.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "node-1",
		"agent_addr":          "10.250.0.1:9223",
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"reality_private_key": privKey,
		"reality_public_key":  exitKP.PublicKey,
		"reality_short_id":    "a1b2c3d4",
		"host_label_base":     "Exit",
	}, sessNil)
	require.Equal(t, http.StatusCreated, rec.Code, "create node failed: %s", rec.Body.String())
	assertNoSecretLeak(t, "POST /nodes", rec.Body.String(), privKey)

	var createdNode NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &createdNode))

	// Sync & Restart with nil NodeController -> 503.
	require.Equal(t, http.StatusServiceUnavailable, envNil.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(createdNode.ID, 10)+"/sync", nil, sessNil).Code)
	require.Equal(t, http.StatusServiceUnavailable, envNil.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(createdNode.ID, 10)+"/restart", nil, sessNil).Code)

	// Now test with generated MockNodeController wired.
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) { cfg.Nodes = nc })
	sess := env.fastLogin(t)

	// Reject external reality_dest pointing to loopback or RFC 1918.
	badNode := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":         "bad-node",
		"agent_addr":   "10.250.0.2:9223",
		"public_ipv4":  "203.0.113.20",
		"reality_mode": "external",
		"reality_sni":  "cdn.example.com",
		"reality_dest": "127.0.0.1:443",
	}, sess)
	require.Equal(t, http.StatusBadRequest, badNode.Code)

	// Reject wildcard IP in agent_addr, numeric IPv4 obfuscation, and non-public/reserved IPs in public_ipv4/v6.
	for _, badPayload := range []map[string]any{
		{"name": "bad-agent-wild", "agent_addr": "0.0.0.0:9223", "public_ipv4": "203.0.113.20"},
		{"name": "bad-agent-oct", "agent_addr": "0177.0.0.1:9223", "public_ipv4": "203.0.113.20"},
		{"name": "bad-pub-ip", "agent_addr": "10.250.0.2:9223", "public_ipv4": "127.0.0.1"},
		{"name": "bad-6to4-ip", "agent_addr": "10.250.0.2:9223", "public_ipv4": "192.88.99.1"},
		{"name": "bad-sitelocal-v6", "agent_addr": "10.250.0.2:9223", "public_ipv6": "fec0::1"},
	} {
		r := env.doReq(http.MethodPost, "/api/v1/nodes", badPayload, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "expected 400 for invalid node payload %v", badPayload["name"])
	}

	// Create valid node with reality_private_key.
	relayKP, err := xray.GenerateRealityKeypair()
	require.NoError(t, err, "GenerateRealityKeypair node")
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "node-2",
		"agent_addr":          "10.250.0.2:9223",
		"public_ipv4":         "203.0.113.20",
		"reality_mode":        "external",
		"reality_sni":         "cdn.example.com",
		"reality_dest":        "cdn.example.com:443",
		"reality_private_key": relayKP.PrivateKey,
		"reality_public_key":  relayKP.PublicKey,
		"reality_short_id":    "deadbeef",
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, "create node failed: %s", rec.Body.String())
	assertNoSecretLeak(t, "create node", rec.Body.String(), relayKP.PrivateKey)
	var relay NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &relay))

	// Create a disabled node too and verify ?enabled=true vs ?enabled=false filtering.
	disRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "node-disabled",
		"agent_addr":  "10.250.0.3:9223",
		"public_ipv4": "203.0.113.21",
		"enabled":     false,
	}, sess)
	require.Equal(t, http.StatusCreated, disRec.Code, "create disabled node failed: %s", disRec.Body.String())

	// List, Patch, Sync, Restart, Delete node.
	listRec := env.doReq(http.MethodGet, "/api/v1/nodes?enabled=true", nil, sess)
	require.Equal(t, http.StatusOK, listRec.Code)
	assertNoSecretLeak(t, "list nodes", listRec.Body.String(), privKey)
	var enabledNodes ListEnvelope[NodeDTO]
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &enabledNodes))
	require.Len(t, enabledNodes.Items, 1)
	assert.Equal(t, "node-2", enabledNodes.Items[0].Name)

	disabledListRec := env.doReq(http.MethodGet, "/api/v1/nodes?enabled=false", nil, sess)
	require.Equal(t, http.StatusOK, disabledListRec.Code)
	var disabledNodes ListEnvelope[NodeDTO]
	require.NoError(t, json.Unmarshal(disabledListRec.Body.Bytes(), &disabledNodes))
	require.Len(t, disabledNodes.Items, 1)
	assert.Equal(t, "node-disabled", disabledNodes.Items[0].Name)

	idStr := strconv.FormatInt(relay.ID, 10)
	patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{
		"host_label_base": "Relay EU",
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, "patch node failed: %s", patchRec.Body.String())
	assert.Contains(t, patchRec.Body.String(), "Relay EU")

	nc.EXPECT().SyncNode(mock.Anything, relay.ID).Return("sha256:abc123", nil).Once()
	syncRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/sync", nil, sess)
	require.Equal(t, http.StatusOK, syncRec.Code, "sync node failed: %s", syncRec.Body.String())
	assert.Contains(t, syncRec.Body.String(), "sha256:abc123")

	nc.EXPECT().RestartNode(mock.Anything, relay.ID).Return("25.1.1", nil).Once()
	restartRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/restart", nil, sess)
	require.Equal(t, http.StatusOK, restartRec.Code, "restart node failed: %s", restartRec.Body.String())
	assert.Contains(t, restartRec.Body.String(), "25.1.1")

	// Reserved transit usernames (egress / egress-*, transit / transit-*, chain / chain-*) must be rejected on create and patch.
	for _, reserved := range []string{
		"egress", "egress-0", "egress-1", "EGRESS-2",
		"transit", "transit-0", "TRANSIT-c1",
		"chain", "chain-1", "CHAIN-9",
	} {
		r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": reserved}, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "expected 400 for reserved username %q on create", reserved)
	}

	// Users CRUD + atomic initial_subscription + multi-sub + rotate-token + subscription preview + QR SVG.
	exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "alice",
		"display_name": "Alice Smith",
		"telegram_id":  "@alice_tg",
		"note":         "VIP Owner",
		"initial_subscription": map[string]any{
			"name":                   "phone",
			"traffic_limit_bytes":    1073741824,
			"traffic_reset_strategy": "month",
			"expire_at":              exp.Format(time.RFC3339),
			"note":                   "VIP phone",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, uRec.Code, "create user failed: %s", uRec.Body.String())
	var user UserDetailDTO
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &user))
	assert.Equal(t, "Alice Smith", user.DisplayName)
	assert.Equal(t, "@alice_tg", user.TelegramID)
	assert.Equal(t, 1, user.SubscriptionsCount)
	require.Len(t, user.Subscriptions, 1)
	sub1 := user.Subscriptions[0]
	assert.Equal(t, "phone", sub1.Name)
	assert.Equal(t, "alice/phone", sub1.XrayEmail)
	assert.NotEmpty(t, sub1.VLESSUUID)
	assert.NotEmpty(t, sub1.SubToken)
	assert.True(t, strings.HasPrefix(sub1.SubURL, "https://sub.example.com/sub/"))

	// List users with filters.
	ulRec := env.doReq(http.MethodGet, "/api/v1/users?status=active&search=Alice", nil, sess)
	require.Equal(t, http.StatusOK, ulRec.Code)
	assert.Contains(t, ulRec.Body.String(), `"alice"`)

	// GET /api/v1/users/{id} returns summary + subscriptions.
	uidStr := strconv.FormatInt(user.ID, 10)
	ugRec := env.doReq(http.MethodGet, "/api/v1/users/"+uidStr, nil, sess)
	require.Equal(t, http.StatusOK, ugRec.Code)
	var detailGot UserDetailDTO
	require.NoError(t, json.Unmarshal(ugRec.Body.Bytes(), &detailGot))
	assert.Len(t, detailGot.Subscriptions, 1)

	// Patch user rejects reserved transit usernames.
	for _, reserved := range []string{
		"egress", "egress-0", "EGRESS-1",
		"transit", "transit-0", "TRANSIT-c1",
		"chain", "chain-1", "CHAIN-9",
	} {
		r := env.doReq(http.MethodPatch, "/api/v1/users/"+uidStr, map[string]any{"username": reserved}, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "expected 400 for reserved username %q on patch", reserved)
	}

	// Patch subscription: clear expire_at with explicit null + reset traffic.
	sidStr := strconv.FormatInt(sub1.ID, 10)
	require.NoError(t, env.st.AddSubscriptionTraffic(context.Background(), sub1.ID, 5000))
	upRec := env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"expire_at":     nil,
		"reset_traffic": true,
		"status":        "disabled",
	}, sess)
	require.Equal(t, http.StatusOK, upRec.Code, "patch subscription failed: %s", upRec.Body.String())
	var patchedSub SubscriptionDTO
	require.NoError(t, json.Unmarshal(upRec.Body.Bytes(), &patchedSub))
	assert.Nil(t, patchedSub.ExpireAt)
	assert.Equal(t, int64(0), patchedSub.TrafficUsedBytes)
	assert.Equal(t, "disabled", patchedSub.Status)

	// Rotate subscription token preserves VLESS UUID and updates sub_token & sub_url.
	rotRec := env.doReq(http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", nil, sess)
	require.Equal(t, http.StatusOK, rotRec.Code, "rotate-token failed: %s", rotRec.Body.String())
	var rotated SubscriptionDTO
	require.NoError(t, json.Unmarshal(rotRec.Body.Bytes(), &rotated))
	assert.NotEqual(t, sub1.SubToken, rotated.SubToken)
	assert.Equal(t, sub1.VLESSUUID, rotated.VLESSUUID)

	// Subscription preview returns sub_url, all 5 formats (vless, singbox, clash, html, json), and real <svg QR.
	subRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+sidStr+"/subscription", nil, sess)
	require.Equal(t, http.StatusOK, subRec.Code, "subscription preview failed: %s", subRec.Body.String())
	var subPrev SubscriptionPreviewDTO
	require.NoError(t, json.Unmarshal(subRec.Body.Bytes(), &subPrev))
	assert.Equal(t, rotated.SubURL, subPrev.SubURL)
	assert.True(t, strings.HasSuffix(subPrev.Formats.VLESS, "?format=vless"))
	assert.True(t, strings.HasSuffix(subPrev.Formats.SingBox, "?format=singbox"))
	assert.True(t, strings.HasSuffix(subPrev.Formats.Clash, "?format=clash"))
	assert.True(t, strings.HasSuffix(subPrev.Formats.HTML, "?format=html"))
	assert.True(t, strings.HasSuffix(subPrev.Formats.JSON, "?format=json"))
	assert.True(t, strings.HasPrefix(subPrev.QRSVG, "<svg"))

	// Delete user & node.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/users/"+uidStr, nil, sess).Code)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess).Code)

	// Verify audit log never recorded node private key, VLESS UUID, or sub_token.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=100", nil, sess)
	assertNoSecretLeak(t, "cluster audit", auditRec.Body.String(), privKey, sub1.VLESSUUID, sub1.SubToken, rotated.SubToken)
}

func setupStoreBackedMockIP(t *testing.T, st *store.Store, capturePlan *PlanRotationRequest) *MockIPService {
	t.Helper()
	m := NewMockIPService(t)
	m.EXPECT().RunChecks(mock.Anything, mock.Anything).
		RunAndReturn(func(ctx context.Context, nodeID int64) ([]store.IPCheck, error) {
			c := &store.IPCheck{
				NodeID: nodeID,
				IP:     "198.51.100.10",
				Family: "ipv4",
				Port:   443,
				OK:     true,
				RTTMs:  19,
				Detail: "ok",
			}
			if err := st.InsertIPCheck(ctx, c); err != nil {
				return nil, err
			}
			return []store.IPCheck{*c}, nil
		}).Maybe()
	m.EXPECT().PlanRotation(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(ctx context.Context, _ string, req PlanRotationRequest) (*store.IPRotation, error) {
			if capturePlan != nil {
				*capturePlan = req
			}
			rot := &store.IPRotation{
				NodeID:       req.NodeID,
				ProviderID:   req.ProviderID,
				State:        "planned",
				OldIPv4:      "198.51.100.10",
				NewIPv4:      req.NewIPv4,
				PlanJSON:     `{"steps":["gate","cutover","verify"]}`,
				RollbackJSON: `{"restore_ipv4":"198.51.100.10"}`,
			}
			if err := st.CreateIPRotation(ctx, rot); err != nil {
				return nil, err
			}
			return rot, nil
		}).Maybe()
	transition := func(nextState string) func(context.Context, string, int64) (*store.IPRotation, error) {
		return func(ctx context.Context, _ string, id int64) (*store.IPRotation, error) {
			rot, err := st.GetIPRotationByID(ctx, id)
			if err != nil {
				return nil, err
			}
			rot.State = nextState
			if err := st.UpdateIPRotation(ctx, rot); err != nil {
				return nil, err
			}
			return rot, nil
		}
	}
	m.EXPECT().GateRotation(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(transition("gated")).Maybe()
	m.EXPECT().CutoverRotation(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(transition("verifying")).Maybe()
	m.EXPECT().VerifyRotation(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(transition("completed")).Maybe()
	m.EXPECT().RollbackRotation(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(transition("rolled_back")).Maybe()
	return m
}

func TestMetricsAlertsGatewaysAndIPManagementAPI(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Seed a node and metric samples.
	node := &store.Node{
		Name:       "exit-main",
		AgentAddr:  "10.250.0.1:9223",
		PublicIPv4: "198.51.100.10",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))
	nowTS := env.currentTime().Unix()
	require.NoError(t, env.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID: node.ID, TS: nowTS - 120, CPUPct: 20, MemUsedBytes: 100, MemTotalBytes: 400,
		NetRxBps: 1000, NetTxBps: 2000, DiskUsedPct: 40, Load1: 0.5, XrayUp: true, ActiveUsers: 3,
	}))
	require.NoError(t, env.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID: node.ID, TS: nowTS - 30, CPUPct: 35, MemUsedBytes: 200, MemTotalBytes: 400,
		NetRxBps: 3000, NetTxBps: 4000, DiskUsedPct: 42, Load1: 0.8, XrayUp: true, ActiveUsers: 4,
	}))

	// 1. Metrics summary + timeseries.
	sumRec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, sumRec.Code, "metrics/summary failed: %s", sumRec.Body.String())
	var summary MetricsSummaryResponse
	require.NoError(t, json.Unmarshal(sumRec.Body.Bytes(), &summary))
	require.Len(t, summary.Nodes, 1)
	assert.True(t, summary.Nodes[0].XrayUp)
	assert.InDelta(t, 35.0, summary.Nodes[0].CPUPct, 1e-9)

	tsRec := env.doReq(http.MethodGet, "/api/v1/metrics/timeseries?node_id="+strconv.FormatInt(node.ID, 10)+"&range=1h", nil, sess)
	require.Equal(t, http.StatusOK, tsRec.Code, "metrics/timeseries failed: %s", tsRec.Body.String())
	var tsResp MetricsTimeseriesResponse
	require.NoError(t, json.Unmarshal(tsRec.Body.Bytes(), &tsResp))
	assert.Len(t, tsResp.Points, 2)
	assert.Equal(t, "1h", tsResp.Range)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/metrics/timeseries?node_id="+strconv.FormatInt(node.ID, 10)+"&range=99d", nil, sess).Code)

	// 2. Alert rules CRUD + alert events enrichment.
	ruleRec := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "High CPU",
		"metric":       "cpu_pct",
		"operator":     ">=",
		"threshold":    85.0,
		"duration_sec": 60,
		"severity":     "critical",
	}, sess)
	require.Equal(t, http.StatusCreated, ruleRec.Code, "create alert rule failed: %s", ruleRec.Body.String())
	var rule AlertRuleDTO
	require.NoError(t, json.Unmarshal(ruleRec.Body.Bytes(), &rule))

	ruleIDStr := strconv.FormatInt(rule.ID, 10)
	muteAt := env.currentTime().Add(time.Hour).Format(time.RFC3339)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{"muted_until": muteAt}, sess).Code)
	unmuteRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{"muted_until": nil}, sess)
	require.Equal(t, http.StatusOK, unmuteRec.Code, "unmute alert rule failed: %s", unmuteRec.Body.String())
	var unmuted AlertRuleDTO
	require.NoError(t, json.Unmarshal(unmuteRec.Body.Bytes(), &unmuted))
	assert.Nil(t, unmuted.MutedUntil)

	require.NoError(t, env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID: rule.ID, NodeID: &node.ID, State: "firing", Value: 91.5, Message: "cpu high",
	}))
	evRec := env.doReq(http.MethodGet, "/api/v1/alerts/events?state=firing&limit=10", nil, sess)
	require.Equal(t, http.StatusOK, evRec.Code)
	assert.Contains(t, evRec.Body.String(), `"High CPU"`)
	assert.Contains(t, evRec.Body.String(), `"exit-main"`)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodGet, "/api/v1/alerts/rules", nil, sess).Code)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/alerts/rules/"+ruleIDStr, nil, sess).Code)

	// 3. Gateways: default DB create works without GatewayService; private IP rejected; secret never leaked.
	vlessSecretUUID, err := generateUUIDv4()
	require.NoError(t, err)
	rawVLESS := "vless://" + vlessSecretUUID + "@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#Gateway-EU"
	gwRec := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "EU-Gateway",
		"raw_config": rawVLESS,
	}, sess)
	require.Equal(t, http.StatusCreated, gwRec.Code, "create gateway failed: %s", gwRec.Body.String())
	assertNoSecretLeak(t, "POST gateway", gwRec.Body.String(), vlessSecretUUID, rawVLESS)
	var createdGW GatewayDTO
	require.NoError(t, json.Unmarshal(gwRec.Body.Bytes(), &createdGW))

	// Reject private IP gateway.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{"raw_config": "socks5://127.0.0.1:1080"}, sess).Code)

	// Probe fails closed with 503 when GatewayService is nil (both saved and dry-run endpoints).
	gwIDStr := strconv.FormatInt(createdGW.ID, 10)
	require.Equal(t, http.StatusServiceUnavailable, env.doReq(http.MethodPost, "/api/v1/gateways/"+gwIDStr+"/probe", nil, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/gateways/probe", map[string]any{"raw_config": "   "}, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/gateways/probe", map[string]any{"raw_config": rawVLESS, "node_id": -1}, sess).Code)
	require.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodGet, "/api/v1/gateways/probe", nil, sess).Code)
	require.Equal(t, http.StatusServiceUnavailable, env.doReq(http.MethodPost, "/api/v1/gateways/probe", map[string]any{"raw_config": rawVLESS}, sess).Code)

	// GET /api/v1/gateways must never expose config_enc or secret UUID.
	gwsRec := env.doReq(http.MethodGet, "/api/v1/gateways", nil, sess)
	require.Equal(t, http.StatusOK, gwsRec.Code)
	assertNoSecretLeak(t, "GET /gateways", gwsRec.Body.String(), vlessSecretUUID, rawVLESS)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/gateways/"+gwIDStr, nil, sess).Code)

	// 4. Providers: fail-closed ipmgmt validation rejects SSRF base_url, CR/LF token, traversal, and unknown keys.
	badTokenSecret := "tok-secret\r\nX-Injected: 1"
	for _, badProv := range []map[string]any{
		{"name": "cf-ssrf-meta", "kind": "cloudflare", "config": map[string]string{"api_token": "validtok123", "zone_id": "zone001", "base_url": "https://169.254.169.254"}},
		{"name": "cf-ssrf-loop", "kind": "cloudflare", "config": map[string]string{"api_token": "validtok123", "zone_id": "zone001", "base_url": "http://127.0.0.1:8080"}},
		{"name": "cf-crlf", "kind": "cloudflare", "config": map[string]string{"api_token": badTokenSecret, "zone_id": "zone001"}},
		{"name": "cf-unknown", "kind": "cloudflare", "config": map[string]string{"api_token": "validtok123", "zone_id": "zone001", "rogue_key": "x"}},
		{"name": "cf-trav", "kind": "cloudflare", "config": map[string]string{"api_token": "validtok123", "zone_id": "../other"}},
		{"name": "man-unknown", "kind": "manual", "config": map[string]string{"rogue_key": "127.0.0.1"}},
	} {
		r := env.doReq(http.MethodPost, "/api/v1/providers", badProv, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "expected 400 for invalid provider %v: %s", badProv["name"], r.Body.String())
		assertNoSecretLeak(t, "rejected provider error", r.Body.String(), badTokenSecret, "validtok123")
	}

	// Valid provider: secret values encrypted, ONLY configured_keys and non-secret public_config returned!
	providerSecret, err := crypto.RandomToken(24)
	require.NoError(t, err)
	provRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-prod",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": providerSecret,
			"zone_id":   "zone-example-001",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, provRec.Code, "create provider failed: %s", provRec.Body.String())
	assertNoSecretLeak(t, "POST /providers", provRec.Body.String(), providerSecret)
	var prov ProviderDTO
	require.NoError(t, json.Unmarshal(provRec.Body.Bytes(), &prov))
	assert.Equal(t, []string{"api_token", "zone_id"}, prov.ConfiguredKeys)
	assert.Equal(t, map[string]string{"zone_id": "zone-example-001"}, prov.PublicConfig)
	provListRec := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
	require.Equal(t, http.StatusOK, provListRec.Code)
	assertNoSecretLeak(t, "GET /providers", provListRec.Body.String(), providerSecret)

	// 5. IP checks & rotations: 503 when IPService is nil, full flow when wired.
	require.Equal(t, http.StatusServiceUnavailable, env.doReq(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": node.ID}, sess).Code)
	require.Equal(t, http.StatusServiceUnavailable, env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.99"}, sess).Code)

	env.srv.ip = setupStoreBackedMockIP(t, env.st, nil)
	runCheckRec := env.doReq(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": node.ID}, sess)
	require.Equal(t, http.StatusOK, runCheckRec.Code, "ip/checks/run failed: %s", runCheckRec.Body.String())
	assert.Contains(t, runCheckRec.Body.String(), "198.51.100.10")
	checksListRec := env.doReq(http.MethodGet, "/api/v1/ip/checks?limit=10", nil, sess)
	require.Equal(t, http.StatusOK, checksListRec.Code)
	assert.Contains(t, checksListRec.Body.String(), `"exit-main"`)

	// Reject reserved IPs (fec0::1, 192.88.99.1) and invalid domains on rotation plan.
	for _, badPlan := range []map[string]any{
		{"node_id": node.ID, "new_ipv4": "192.88.99.1"},
		{"node_id": node.ID, "new_ipv6": "fec0::1"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "localhost"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "198.51.100.10"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "node.internal"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "bad host"},
	} {
		r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", badPlan, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "expected 400 for invalid rotation plan %v: %s", badPlan, r.Body.String())
	}

	planRec := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":     node.ID,
		"provider_id": prov.ID,
		"new_ipv4":    "203.0.113.99",
		"domain":      "exit.example.com",
	}, sess)
	require.Equal(t, http.StatusCreated, planRec.Code, "rotations/plan failed: %s", planRec.Body.String())
	var rot IPRotationDTO
	require.NoError(t, json.Unmarshal(planRec.Body.Bytes(), &rot))
	rotIDStr := strconv.FormatInt(rot.ID, 10)
	for _, step := range []struct {
		action string
		state  string
	}{
		{"gate", "gated"},
		{"cutover", "verifying"},
		{"verify", "completed"},
		{"rollback", "rolled_back"},
	} {
		r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/"+step.action, nil, sess)
		require.Equal(t, http.StatusOK, r.Code, "rotation %s failed: %s", step.action, r.Body.String())
		assert.Contains(t, r.Body.String(), `"`+step.state+`"`)
	}
	require.Equal(t, http.StatusOK, env.doReq(http.MethodGet, "/api/v1/ip/rotations?node_id="+strconv.FormatInt(node.ID, 10), nil, sess).Code)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(prov.ID, 10), nil, sess).Code)

	// Audit log filtering + strict secret check.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?actor=admin&limit=50&offset=0", nil, sess)
	require.Equal(t, http.StatusOK, auditRec.Code)
	assertNoSecretLeak(t, "ops audit", auditRec.Body.String(), vlessSecretUUID, rawVLESS, providerSecret, "zone-example-001")
}

func TestIPServiceErrorStatusMapping(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-err", AgentAddr: "10.250.0.5:9223", PublicIPv4: "198.51.100.15", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))
	rot := &store.IPRotation{NodeID: node.ID, State: "planned", OldIPv4: "198.51.100.15", NewIPv4: "203.0.113.15"}
	require.NoError(t, env.st.CreateIPRotation(ctx, rot))
	rotPath := "/api/v1/ip/rotations/" + strconv.FormatInt(rot.ID, 10) + "/gate"

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not_found", ipmgmt.ErrNotFound, http.StatusNotFound, "not_found"},
		{"invalid_ip", ipmgmt.ErrInvalidIP, http.StatusBadRequest, "bad_request"},
		{"invalid_config", ipmgmt.ErrInvalidConfig, http.StatusBadRequest, "bad_request"},
		{"invalid_transition", ipmgmt.ErrInvalidTransition, http.StatusConflict, "conflict"},
		{"rotation_busy", ipmgmt.ErrRotationBusy, http.StatusConflict, "conflict"},
		{"gate_failed", ipmgmt.ErrGateFailed, http.StatusConflict, "conflict"},
		{"verify_failed", ipmgmt.ErrVerifyFailed, http.StatusBadGateway, "ip_rotation_failed"},
	}

	for _, tc := range cases {
		mockIP := NewMockIPService(t)
		mockIP.EXPECT().GateRotation(mock.Anything, "admin", rot.ID).Return(nil, tc.err).Once()
		env.srv.ip = mockIP
		rec := env.doReq(http.MethodPost, rotPath, nil, sess)
		require.Equal(t, tc.wantStatus, rec.Code, "%s: body=%s", tc.name, rec.Body.String())
		var errEnv ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errEnv))
		assert.Equal(t, tc.wantCode, errEnv.Code)
	}
}

func TestSPAFallbackVsAPI404(t *testing.T) {
	mockFS := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><html><body>Waygate SPA</body></html>")},
		"assets/app.js": {Data: []byte("console.log('waygate');")},
	}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.WebFS = mockFS
	})

	// SPA navigation routes fall back to index.html with strict CSP.
	for _, p := range []string{"/", "/users", "/nodes/1", "/upstreams", "/ip"} {
		rec := env.doReq(http.MethodGet, p, nil, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Waygate SPA") {
			t.Fatalf("SPA fallback for %s failed: status=%d body=%s", p, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("missing CSP on %s", p)
		}
	}

	// Existing static asset is served directly with immutable caching AND strict CSP.
	jsRec := env.doReq(http.MethodGet, "/assets/app.js", nil, nil)
	if jsRec.Code != http.StatusOK || !strings.Contains(jsRec.Body.String(), "console.log") {
		t.Fatalf("static asset failed: %d %s", jsRec.Code, jsRec.Body.String())
	}
	if !strings.Contains(jsRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control on /assets/app.js, got %q", jsRec.Header().Get("Cache-Control"))
	}
	if jsRec.Header().Get("Content-Security-Policy") != spaContentSecurityPolicy {
		t.Fatalf("missing strict CSP on /assets/app.js: got %q", jsRec.Header().Get("Content-Security-Policy"))
	}

	// Missing static asset returns 404 (not index.html) with strict CSP.
	missJS := env.doReq(http.MethodGet, "/assets/missing.js", nil, nil)
	if missJS.Code != http.StatusNotFound || strings.Contains(missJS.Body.String(), "Waygate SPA") {
		t.Fatalf("missing asset should 404 without SPA HTML: status=%d body=%s", missJS.Code, missJS.Body.String())
	}
	if missJS.Header().Get("Content-Security-Policy") != spaContentSecurityPolicy {
		t.Fatalf("missing strict CSP on 404 asset response: got %q", missJS.Header().Get("Content-Security-Policy"))
	}

	// Unknown /api and /api/* routes MUST return JSON 404, NEVER index.html!
	for _, p := range []string{"/api", "/api/", "/api/v1/does-not-exist", "/api/v2/health"} {
		rec := env.doReq(http.MethodGet, p, nil, nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", p, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "Waygate SPA") {
			t.Fatalf("%s must NEVER return SPA index.html", p)
		}
		var errEnv ErrorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &errEnv); err != nil || errEnv.Code != "not_found" {
			t.Fatalf("expected JSON not_found envelope for %s, got %s", p, rec.Body.String())
		}
	}

	// Non-GET/HEAD on SPA returns 405 with strict CSP.
	postSPA := env.doReq(http.MethodPost, "/users", nil, nil)
	if postSPA.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /users, got %d", postSPA.Code)
	}
	if postSPA.Header().Get("Content-Security-Policy") != spaContentSecurityPolicy {
		t.Fatalf("missing strict CSP on 405 SPA response: got %q", postSPA.Header().Get("Content-Security-Policy"))
	}

	// Explicit nil SPA filesystem always returns 503 cleanly with strict CSP.
	nilSPARec := httptest.NewRecorder()
	newSPAHandler(nil).ServeHTTP(nilSPARec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/", nil))
	if nilSPARec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for nil SPA fs, got %d", nilSPARec.Code)
	}
	if nilSPARec.Header().Get("Content-Security-Policy") != spaContentSecurityPolicy {
		t.Fatalf("missing strict CSP on 503 SPA response: got %q", nilSPARec.Header().Get("Content-Security-Policy"))
	}

	// Default WebFS mirrors web.Embedded() (200 under -tags embedweb, 503 without it),
	// while /api/v1/health always returns 200.
	envDefault := newTestEnv(t)
	wantRootStatus := http.StatusServiceUnavailable
	if web.Embedded() {
		wantRootStatus = http.StatusOK
	}
	if r := envDefault.doReq(http.MethodGet, "/", nil, nil); r.Code != wantRootStatus {
		t.Fatalf("expected %d on / (web.Embedded=%v), got %d", wantRootStatus, web.Embedded(), r.Code)
	}
	if r := envDefault.doReq(http.MethodGet, "/api/v1/health", nil, nil); r.Code != http.StatusOK {
		t.Fatalf("health should still work with default WebFS, got %d", r.Code)
	}
}

func TestSecureCookiesPolicyAndTrustedProxy(t *testing.T) {
	// Invalid SecureCookies policy fails closed in server.New.
	st := openTestStore(t)
	if _, err := New(Config{Store: st, SecureCookies: "lax"}); err == nil {
		t.Fatal("expected error for invalid SecureCookies policy")
	}

	// 1. SecureCookies="always" forces Secure=true on plain HTTP across login, me, and logout.
	envAlways := newTestEnv(t, func(cfg *Config) {
		cfg.SecureCookies = "always"
	})
	loginRec := envAlways.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": envAlways.adminPwd,
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d", loginRec.Code)
	}
	for _, c := range loginRec.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("SecureCookies=always: expected Secure=true on login cookie %s", c.Name)
		}
	}
	var loginResp LoginResponse
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResp)
	sessAlways := &clientSession{cookies: loginRec.Result().Cookies(), csrf: loginResp.CSRFToken}

	meRec := envAlways.doReq(http.MethodGet, "/api/v1/auth/me", nil, sessAlways)
	if meRec.Code != http.StatusOK {
		t.Fatalf("/auth/me failed: %d", meRec.Code)
	}
	for _, c := range meRec.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("SecureCookies=always: expected Secure=true on /auth/me cookie %s", c.Name)
		}
	}

	logoutRec := envAlways.doReq(http.MethodPost, "/api/v1/auth/logout", nil, sessAlways)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", logoutRec.Code)
	}
	for _, c := range logoutRec.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("SecureCookies=always: expected Secure=true on logout clear cookie %s", c.Name)
		}
	}

	// 2. SecureCookies="never" forces Secure=false even over direct TLS.
	envNever := newTestEnv(t, func(cfg *Config) {
		cfg.SecureCookies = "never"
	})
	tlsReq := httptest.NewRequest(http.MethodPost, "https://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envNever.adminPwd+`"}`))
	tlsReq.Host = "admin.example.com"
	tlsReq.TLS = &tls.ConnectionState{}
	tlsReq.Header.Set("Content-Type", "application/json")
	tlsReq.Header.Set("Origin", "https://admin.example.com")
	tlsReq.Header.Set("Sec-Fetch-Site", "same-origin")
	tlsRec := httptest.NewRecorder()
	envNever.srv.ServeHTTP(tlsRec, tlsReq)
	if tlsRec.Code != http.StatusOK {
		t.Fatalf("TLS login failed: %d %s", tlsRec.Code, tlsRec.Body.String())
	}
	for _, c := range tlsRec.Result().Cookies() {
		if c.Secure {
			t.Fatalf("SecureCookies=never: expected Secure=false even on TLS for %s", c.Name)
		}
	}

	// 3. SecureCookies="auto" + TrustProxyClient=true trusts rightmost X-Forwarded-Proto ONLY from loopback.
	envProxy := newTestEnv(t, func(cfg *Config) {
		cfg.SecureCookies = "auto"
		cfg.TrustProxyClient = true
	})
	proxyReq := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envProxy.adminPwd+`"}`))
	proxyReq.Host = "admin.example.com"
	proxyReq.RemoteAddr = "127.0.0.1:43210"
	proxyReq.Header.Set("Content-Type", "application/json")
	proxyReq.Header.Add("X-Forwarded-Proto", "http")
	proxyReq.Header.Add("X-Forwarded-Proto", "http, https")
	proxyReq.Header.Set("Origin", "https://admin.example.com")
	proxyReq.Header.Set("Sec-Fetch-Site", "same-origin")
	proxyRec := httptest.NewRecorder()
	envProxy.srv.ServeHTTP(proxyRec, proxyReq)
	if proxyRec.Code != http.StatusOK {
		t.Fatalf("trusted proxy login failed: %d %s", proxyRec.Code, proxyRec.Body.String())
	}
	for _, c := range proxyRec.Result().Cookies() {
		if !c.Secure {
			t.Fatalf("expected Secure=true for rightmost https X-Forwarded-Proto from loopback on %s", c.Name)
		}
	}

	// Non-loopback client spoofing X-Forwarded-Proto: https with Origin: https:// must be blocked.
	spoofReq := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envProxy.adminPwd+`"}`))
	spoofReq.Host = "admin.example.com"
	spoofReq.RemoteAddr = "198.51.100.20:43210"
	spoofReq.Header.Set("Content-Type", "application/json")
	spoofReq.Header.Set("X-Forwarded-Proto", "https")
	spoofReq.Header.Set("Origin", "https://admin.example.com")
	spoofReq.Header.Set("Sec-Fetch-Site", "same-origin")
	spoofRec := httptest.NewRecorder()
	envProxy.srv.ServeHTTP(spoofRec, spoofReq)
	if spoofRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-loopback client spoofs X-Forwarded-Proto, got %d", spoofRec.Code)
	}

	// 4. Custom TrustedProxies CIDR enables remote reverse proxies (e.g. wg0 / Docker)
	// for CSRF Origin validation, Secure cookies, and per-client rate limiting.
	var envCIDR *testEnv
	envCIDR = newTestEnv(t, func(cfg *Config) {
		cfg.SecureCookies = "auto"
		cfg.TrustProxyClient = true
		cfg.TrustedProxies = []netip.Prefix{
			netip.MustParsePrefix("10.250.0.0/24"),
			netip.MustParsePrefix("fd00:db8::/48"),
		}
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      1,
			Window:     time.Minute,
			MaxEntries: 32,
			Now:        func() time.Time { return envCIDR.currentTime() },
		})
	})

	wgLogin := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envCIDR.adminPwd+`"}`))
	wgLogin.Host = "admin.example.com"
	wgLogin.RemoteAddr = "10.250.0.5:43210"
	wgLogin.Header.Set("Content-Type", "application/json")
	wgLogin.Header.Set("X-Forwarded-Proto", "https")
	wgLogin.Header.Set("X-Real-IP", "198.51.100.10")
	wgLogin.Header.Set("Origin", "https://admin.example.com")
	wgLogin.Header.Set("Sec-Fetch-Site", "same-origin")
	wgRec := httptest.NewRecorder()
	envCIDR.srv.ServeHTTP(wgRec, wgLogin)
	require.Equal(t, http.StatusOK, wgRec.Code, "trusted wg0 proxy login failed: %s", wgRec.Body.String())
	for _, c := range wgRec.Result().Cookies() {
		assert.True(t, c.Secure, "expected Secure=true cookie from trusted wg0 CIDR on %s", c.Name)
	}

	// Different X-Real-IP behind the same trusted wg0 proxy gets its own rate-limit bucket.
	wgLogin2 := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envCIDR.adminPwd+`"}`))
	wgLogin2.Host = "admin.example.com"
	wgLogin2.RemoteAddr = "10.250.0.5:43211"
	wgLogin2.Header.Set("Content-Type", "application/json")
	wgLogin2.Header.Set("X-Forwarded-Proto", "https")
	wgLogin2.Header.Set("X-Real-IP", "198.51.100.11")
	wgLogin2.Header.Set("Origin", "https://admin.example.com")
	wgLogin2.Header.Set("Sec-Fetch-Site", "same-origin")
	wgRec2 := httptest.NewRecorder()
	envCIDR.srv.ServeHTTP(wgRec2, wgLogin2)
	require.Equal(t, http.StatusOK, wgRec2.Code)

	// Repeat X-Real-IP via trusted ULA proxy hits the same rate-limit bucket -> 429.
	wgLogin3 := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envCIDR.adminPwd+`"}`))
	wgLogin3.Host = "admin.example.com"
	wgLogin3.RemoteAddr = "[fd00:db8::5]:43212"
	wgLogin3.Header.Set("Content-Type", "application/json")
	wgLogin3.Header.Set("X-Forwarded-Proto", "https")
	wgLogin3.Header.Set("X-Real-IP", "198.51.100.10")
	wgLogin3.Header.Set("Origin", "https://admin.example.com")
	wgLogin3.Header.Set("Sec-Fetch-Site", "same-origin")
	wgRec3 := httptest.NewRecorder()
	envCIDR.srv.ServeHTTP(wgRec3, wgLogin3)
	require.Equal(t, http.StatusTooManyRequests, wgRec3.Code)

	// Unlisted loopback peer is blocked when custom TrustedProxies does not include loopback.
	unlistedLoopback := httptest.NewRequest(http.MethodPost, "http://admin.example.com/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+envCIDR.adminPwd+`"}`))
	unlistedLoopback.Host = "admin.example.com"
	unlistedLoopback.RemoteAddr = "127.0.0.1:43213"
	unlistedLoopback.Header.Set("Content-Type", "application/json")
	unlistedLoopback.Header.Set("X-Forwarded-Proto", "https")
	unlistedLoopback.Header.Set("Origin", "https://admin.example.com")
	unlistedLoopback.Header.Set("Sec-Fetch-Site", "same-origin")
	unlistedRec := httptest.NewRecorder()
	envCIDR.srv.ServeHTTP(unlistedRec, unlistedLoopback)
	require.Equal(t, http.StatusForbidden, unlistedRec.Code)

	// Non-canonical unmasked and /0 catch-all TrustedProxies CIDRs are rejected fail-closed by server.New.
	for _, badPrefix := range []netip.Prefix{
		netip.MustParsePrefix("10.250.0.5/24"),
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	} {
		_, err := New(Config{
			Store:          envCIDR.st,
			Auth:           envCIDR.srv.auth,
			Cipher:         envCIDR.box,
			TrustedProxies: []netip.Prefix{badPrefix},
		})
		require.Errorf(t, err, "expected server.New to reject TrustedProxies CIDR %s", badPrefix)
	}
}

func TestTOTPEnableDisableRateLimitAndSessionRevocation(t *testing.T) {
	var env *testEnv
	env = newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      2,
			Window:     time.Minute,
			MaxEntries: 32,
			Now:        func() time.Time { return env.currentTime() },
		})
	})

	// Create two sessions for the same admin (caller + stolen session).
	sessCaller := env.login(t)
	sessStolen := env.login(t)
	env.advance(2 * time.Minute)

	// Setup TOTP.
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sessCaller)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("totp/setup failed: %d", setupRec.Code)
	}
	var setupResp TOTPSetupResponse
	_ = json.Unmarshal(setupRec.Body.Bytes(), &setupResp)

	// Rate limit on /api/v1/auth/totp/enable: 2 wrong attempts -> 3rd returns 429 rate_limited.
	for i := 0; i < 2; i++ {
		r := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": "000000"}, sessCaller)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("enable attempt %d: expected 400, got %d", i+1, r.Code)
		}
	}
	r429 := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": "000000"}, sessCaller)
	if r429.Code != http.StatusTooManyRequests || r429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 on totp/enable abuse, got status=%d headers=%+v", r429.Code, r429.Header())
	}

	// Reset window, enable TOTP -> stolen session AND old caller session are revoked, rotated session works.
	env.advance(2 * time.Minute)
	code1, _ := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	enRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code1}, sessCaller)
	if enRec.Code != http.StatusOK {
		t.Fatalf("totp/enable failed: %d %s", enRec.Code, enRec.Body.String())
	}
	var enResp TOTPEnableResponse
	_ = json.Unmarshal(enRec.Body.Bytes(), &enResp)
	if r := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sessStolen); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected stolen session revoked on totp/enable, got %d", r.Code)
	}
	if r := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sessCaller); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected old caller session revoked on totp/enable, got %d", r.Code)
	}
	sessRotated := &clientSession{cookies: enRec.Result().Cookies(), csrf: enResp.CSRFToken}
	if r := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sessRotated); r.Code != http.StatusOK {
		t.Fatalf("expected rotated session valid after totp/enable, got %d", r.Code)
	}

	// Rate limit on /api/v1/auth/totp/disable: 2 wrong attempts -> 3rd returns 429 rate_limited.
	env.advance(2 * time.Minute)
	for i := 0; i < 2; i++ {
		r := env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
			"password": env.adminPwd,
			"code":     "000000",
		}, sessRotated)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("disable attempt %d: expected 400, got %d", i+1, r.Code)
		}
	}
	d429 := env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": env.adminPwd,
		"code":     "000000",
	}, sessRotated)
	if d429.Code != http.StatusTooManyRequests || d429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 on totp/disable abuse, got status=%d headers=%+v", d429.Code, d429.Header())
	}
}

func TestAuthEndpointsRequireJSONContentType(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)

	endpoints := []struct {
		path string
		body string
		auth bool
	}{
		{"/api/v1/auth/login", `{"username":"admin","password":"x"}`, false},
		{"/api/v1/auth/totp", `{"challenge_token":"abc","code":"123456"}`, false},
		{"/api/v1/auth/totp/enable", `{"code":"123456"}`, true},
		{"/api/v1/auth/totp/disable", `{"password":"x","code":"123456"}`, true},
	}

	badContentTypes := []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data"}
	for _, ep := range endpoints {
		for _, ct := range badContentTypes {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090"+ep.path, strings.NewReader(ep.body))
			req.Host = "127.0.0.1:8090"
			req.RemoteAddr = "192.0.2.50:40000"
			req.Header.Set("Origin", "http://127.0.0.1:8090")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			if ct != "" {
				req.Header.Set("Content-Type", ct)
			}
			if ep.auth {
				for _, c := range sess.cookies {
					req.AddCookie(c)
				}
				req.Header.Set(auth.CSRFHeaderName, sess.csrf)
			}
			rec := httptest.NewRecorder()
			env.srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("%s with Content-Type=%q: expected 415, got %d body=%s", ep.path, ct, rec.Code, rec.Body.String())
			}
		}
	}

	// Explicit application/json; charset=utf-8 is accepted.
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+env.adminPwd+`"}`))
	okReq.Host = "127.0.0.1:8090"
	okReq.RemoteAddr = "192.0.2.50:40001"
	okReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	okReq.Header.Set("Origin", "http://127.0.0.1:8090")
	okReq.Header.Set("Sec-Fetch-Site", "same-origin")
	okRec := httptest.NewRecorder()
	env.srv.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 with application/json; charset=utf-8, got %d body=%s", okRec.Code, okRec.Body.String())
	}
}

func TestValidateAgentAddrStrictLiteralIP(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	validAddrs := []struct {
		in   string
		want string
	}{
		{"127.0.0.1:9223", "127.0.0.1:9223"},
		{"[::1]:9223", "[::1]:9223"},
		{"10.250.0.1:9223", "10.250.0.1:9223"},
		{"172.28.240.2:9223", "172.28.240.2:9223"},
		{"192.168.10.5:9223", "192.168.10.5:9223"},
		{"[fd00:0db8::0001]:9223", "[fd00:db8::1]:9223"},
		{"100.64.0.1:9223", "100.64.0.1:9223"},
		{"198.51.100.5:9223", "198.51.100.5:9223"},
		{"[2001:0db8::0001]:9223", "[2001:db8::1]:9223"},
		{"exit.example.com:9223", "exit.example.com:9223"},
		{"Exit.Example.COM:9223", "exit.example.com:9223"},
		{"agent.internal:9223", "agent.internal:9223"},
		{"exit-1.wg:9223", "exit-1.wg:9223"},
		{"agent-eu:9223", "agent-eu:9223"},
	}
	for i, tc := range validAddrs {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":       "node-valid-" + strconv.Itoa(i),
			"agent_addr": tc.in,
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, "expected valid agent_addr %q accepted: %s", tc.in, rec.Body.String())
		var dto NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		assert.Equal(t, tc.want, dto.AgentAddr)
	}

	invalidAddrs := []string{
		":9223",
		"https://10.250.0.1:9223",
		"http://127.0.0.1:9223",
		"10.250.0.1:+9223",
		"10.250.0.1:09223",
		"10.250.0.1:0",
		"10.250.0.1:65536",
		"169.254.1.1:9223",
		"[fe80::1]:9223",
		"224.0.0.1:9223",
		"[ff02::1]:9223",
		"[fd00:db8::1%eth0]:9223",
		"[::ffff:10.250.0.1]:9223",
		"[::ffff:7f00:1]:9223",
		"[2001:db8::192.0.2.1]:9223",
		"[127.0.0.1]:9223",
		"[exit.example.com]:9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"127.1:9223",
		"0177.0.0.1:9223",
		"0x7f000001:9223",
		"0x7f0000000000000001:9223",
		"2130706433:9223",
		"exit.example.com.:9223",
		".exit.example.com:9223",
		"-bad.example.com:9223",
		"bad-.example.com:9223",
		"bad..example.com:9223",
		"bad_host.example.com:9223",
		"exit.\u212A.example.com:9223",
		"10.250.0.1:9223\n",
	}
	for i, bad := range invalidAddrs {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":       "node-bad-" + strconv.Itoa(i),
			"agent_addr": bad,
		}, sess)
		require.Equal(t, http.StatusBadRequest, rec.Code, "expected 400 for invalid agent_addr %q: %s", bad, rec.Body.String())
	}
}

func TestIPRotationPlanExtendedFieldsAndNoDuplicateAudit(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-rot", AgentAddr: "10.250.0.10:9223", PublicIPv4: "198.51.100.10", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))

	// Seed cloudflare, hetzner, and manual providers.
	cfProv := &store.Provider{Name: "cf-dns", Kind: ipmgmt.ProviderKindCloudflare}
	require.NoError(t, env.st.CreateProvider(ctx, cfProv))
	hzProv := &store.Provider{Name: "hz-ip", Kind: ipmgmt.ProviderKindHetzner}
	require.NoError(t, env.st.CreateProvider(ctx, hzProv))
	manProv := &store.Provider{Name: "man-ip", Kind: ipmgmt.ProviderKindManual}
	require.NoError(t, env.st.CreateProvider(ctx, manProv))

	var captured PlanRotationRequest
	env.srv.ip = setupStoreBackedMockIP(t, env.st, &captured)

	// Invalid plans fail closed.
	badCases := []struct {
		name       string
		payload    map[string]any
		wantStatus int
	}{
		{"dns_provider_zero", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.50", "dns_provider_id": 0}, http.StatusBadRequest},
		{"dns_provider_neg", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.50", "dns_provider_id": -3}, http.StatusBadRequest},
		{"dns_provider_missing", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.50", "dns_provider_id": 9999}, http.StatusNotFound},
		{"dns_provider_not_cloudflare", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.50", "dns_provider_id": hzProv.ID}, http.StatusBadRequest},
		{"dns_provider_manual", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.50", "dns_provider_id": manProv.ID}, http.StatusBadRequest},
		{"conflict_v4_manual_and_alloc", map[string]any{"node_id": node.ID, "provider_id": hzProv.ID, "new_ipv4": "203.0.113.50", "allocate_ipv4": true}, http.StatusBadRequest},
		{"conflict_v6_manual_and_alloc", map[string]any{"node_id": node.ID, "provider_id": hzProv.ID, "new_ipv6": "2001:db8::50", "allocate_ipv6": true}, http.StatusBadRequest},
		{"no_ip_or_allocate", map[string]any{"node_id": node.ID, "provider_id": hzProv.ID}, http.StatusBadRequest},
		{"alloc_without_provider", map[string]any{"node_id": node.ID, "allocate_ipv4": true}, http.StatusBadRequest},
		{"alloc_with_manual_provider", map[string]any{"node_id": node.ID, "provider_id": manProv.ID, "allocate_ipv4": true}, http.StatusBadRequest},
		{"alloc_with_cloudflare_provider", map[string]any{"node_id": node.ID, "provider_id": cfProv.ID, "allocate_ipv6": true}, http.StatusBadRequest},
		{"provider_not_found", map[string]any{"node_id": node.ID, "provider_id": 8888, "allocate_ipv4": true}, http.StatusNotFound},
	}
	for _, tc := range badCases {
		r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", tc.payload, sess)
		require.Equal(t, tc.wantStatus, r.Code, "%s: body=%s", tc.name, r.Body.String())
	}

	// Valid plan with hetzner provider + cloudflare DNS provider + allocate_ipv4 & allocate_ipv6.
	rec := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":         node.ID,
		"provider_id":     hzProv.ID,
		"dns_provider_id": cfProv.ID,
		"allocate_ipv4":   true,
		"allocate_ipv6":   true,
		"domain":          "exit.example.com",
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, "valid extended rotation plan failed: %s", rec.Body.String())
	require.NotNil(t, captured.DNSProviderID)
	assert.Equal(t, cfProv.ID, *captured.DNSProviderID)
	assert.True(t, captured.AllocateIPv4)
	assert.True(t, captured.AllocateIPv6)
	assert.Equal(t, "exit.example.com", captured.Domain)

	// Run gate -> cutover -> verify -> rollback and verify handlers_ops.go did NOT double-record ip.rotation.* audit rows.
	var rot IPRotationDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rot))
	rotIDStr := strconv.FormatInt(rot.ID, 10)
	for _, act := range []string{"gate", "cutover", "verify", "rollback"} {
		r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/"+act, nil, sess)
		require.Equal(t, http.StatusOK, r.Code, "rotation %s failed: %s", act, r.Body.String())
	}
	logs, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	for _, l := range logs {
		assert.False(t, strings.HasPrefix(l.Action, "ip.rotation."), "handlers_ops.go must delegate rotation audit to IPService, found duplicate entry %+v", l)
	}
}

type mockLiveSyncNodeController struct {
	*MockNodeController
	liveSyncCalls int
	liveSyncErr   error
	liveSyncFn    func(context.Context) error
}

func (m *mockLiveSyncNodeController) SyncUsersLive(ctx context.Context) error {
	m.liveSyncCalls++
	if m.liveSyncFn != nil {
		return m.liveSyncFn(ctx)
	}
	return m.liveSyncErr
}

func TestUserMutationsTriggerLiveUserSync(t *testing.T) {
	nc := &mockLiveSyncNodeController{MockNodeController: NewMockNodeController(t)}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	ctx := context.Background()
	node := &store.Node{Name: "live-node", AgentAddr: "10.250.0.10:9223", PublicIPv4: "198.51.100.10", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))
	chA := &store.Chain{
		Name:       "live-chain-a",
		Label:      "Route A",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops:       []store.ChainHop{{HopOrder: 0, NodeID: &node.ID, TransitFamily: xray.TransitFamilyIPv4}},
	}
	require.NoError(t, env.st.CreateChain(ctx, chA))

	// 1. Creating an active user with an active initial_subscription triggers SyncUsersLive.
	r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "live-alice",
		"status":   "active",
		"initial_subscription": map[string]any{
			"name":   "default",
			"status": "active",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, r.Code)
	assert.Equal(t, 1, nc.liveSyncCalls)
	var alice UserDetailDTO
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &alice))
	require.Len(t, alice.Subscriptions, 1)
	aliceID := strconv.FormatInt(alice.ID, 10)
	aliceSubID := strconv.FormatInt(alice.Subscriptions[0].ID, 10)

	// 2. Creating a disabled user/subscription does NOT trigger SyncUsersLive.
	r = env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "inactive-bob",
		"status":   "disabled",
		"initial_subscription": map[string]any{
			"name":   "default",
			"status": "disabled",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, r.Code)
	assert.Equal(t, 1, nc.liveSyncCalls)
	var bob UserDetailDTO
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &bob))
	bobID := strconv.FormatInt(bob.ID, 10)

	// 3. Patching note-only on active subscription does NOT trigger SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+aliceSubID, map[string]any{"note": "updated note"}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 1, nc.liveSyncCalls)

	// 4. Patching chain_ids on active subscription to bind a chain triggers SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+aliceSubID, map[string]any{"chain_ids": []int64{chA.ID}}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 2, nc.liveSyncCalls)

	// 5. Patching chain_ids to unbind chains on active subscription triggers SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+aliceSubID, map[string]any{"chain_ids": []int64{}}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 3, nc.liveSyncCalls)

	// 6. Disabling parent user (who owns an active subscription) triggers SyncUsersLive; deleting disabled bob does NOT.
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"status": "disabled"}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 4, nc.liveSyncCalls)
	r = env.doReq(http.MethodDelete, "/api/v1/users/"+bobID, nil, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 4, nc.liveSyncCalls)

	// 7. Re-activating alice with SyncUsersLive failing preserves DB write and surfaces warning header without leaking raw error.
	nc.liveSyncErr = errors.New("dial tcp 10.250.0.1:9223: internal-secret-canary")
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"status": "active"}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 5, nc.liveSyncCalls)
	assert.Equal(t, "live user sync failed", r.Header().Get("X-Waygate-Sync-Warning"))
	assert.NotContains(t, r.Body.String(), "internal-secret-canary")
	assert.NotContains(t, r.Header().Get("X-Waygate-Sync-Warning"), "internal-secret-canary")
	storedAlice, err := env.st.GetUserByID(context.Background(), alice.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", storedAlice.Status)

	// 8. Deleting active user triggers SyncUsersLive.
	nc.liveSyncErr = nil
	r = env.doReq(http.MethodDelete, "/api/v1/users/"+aliceID, nil, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 6, nc.liveSyncCalls)
}

type mockLatestMetricStore struct {
	sample     *store.MetricSample
	err        error
	getCalls   int
	listCalls  int
	listResult []store.MetricSample
}

func (m *mockLatestMetricStore) GetLatestMetricSample(_ context.Context, _ int64) (*store.MetricSample, error) {
	m.getCalls++
	return m.sample, m.err
}

func (m *mockLatestMetricStore) ListMetricSamples(_ context.Context, _ int64, _, _ int64) ([]store.MetricSample, error) {
	m.listCalls++
	return m.listResult, nil
}

type mockListerOnlyMetricStore struct {
	listCalls  int
	listResult []store.MetricSample
}

func (m *mockListerOnlyMetricStore) ListMetricSamples(_ context.Context, _ int64, _, _ int64) ([]store.MetricSample, error) {
	m.listCalls++
	return m.listResult, nil
}

func TestMetricsSummaryUsesGetLatestMetricSampleFastPath(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-fast", AgentAddr: "10.250.0.11:9223", PublicIPv4: "198.51.100.11", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, node))

	fastMock := &mockLatestMetricStore{
		sample: &store.MetricSample{
			NodeID:        node.ID,
			TS:            env.currentTime().Unix(),
			CPUPct:        47.5,
			MemUsedBytes:  1024,
			MemTotalBytes: 4096,
			XrayUp:        true,
			ActiveUsers:   7,
		},
	}
	env.srv.latestMetricOverride = fastMock

	rec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code, "metrics/summary failed: %s", rec.Body.String())
	assert.Equal(t, 1, fastMock.getCalls)
	assert.Equal(t, 0, fastMock.listCalls)
	var summary MetricsSummaryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &summary))
	require.Len(t, summary.Nodes, 1)
	assert.InDelta(t, 47.5, summary.Nodes[0].CPUPct, 1e-9)
	assert.Equal(t, 7, summary.Nodes[0].ActiveUsers)

	// When GetLatestMetricSample returns ErrNotFound, it must NOT fall back to ListMetricSamples.
	fastMock.sample = nil
	fastMock.err = store.ErrNotFound
	rec2 := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, rec2.Code)
	assert.Equal(t, 0, fastMock.listCalls)

	// Fallback path works when store implements only ListMetricSamples.
	fallbackMock := &mockListerOnlyMetricStore{
		listResult: []store.MetricSample{{NodeID: node.ID, CPUPct: 22.0, XrayUp: true}},
	}
	got, ok := fetchLatestMetricSample(ctx, fallbackMock, node.ID, env.currentTime())
	assert.True(t, ok)
	assert.InDelta(t, 22.0, got.CPUPct, 1e-9)
	assert.Equal(t, 1, fallbackMock.listCalls)
}

func TestWriteUpstreamErrorNoRawLeak(t *testing.T) {
	t.Parallel()

	canary := "CANARY-INTERNAL-10.250.9.9:9223-SECRET"
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantError  string
	}{
		{"not_found", fmt.Errorf("%w: %s", upstream.ErrNotFound, canary), http.StatusNotFound, "not_found", ""},
		{"invalid_config", fmt.Errorf("%w: %s", upstream.ErrInvalidConfig, canary), http.StatusBadRequest, "bad_request", ""},
		{"unsupported_protocol", fmt.Errorf("%w: %s", upstream.ErrUnsupportedProtocol, canary), http.StatusBadRequest, "bad_request", ""},
		{"forbidden_addr", fmt.Errorf("%w: %s", upstream.ErrForbiddenAddress, canary), http.StatusBadRequest, "bad_request", ""},
		{"cluster_ip", fmt.Errorf("%w: %s", upstream.ErrClusterIPForbidden, canary), http.StatusBadRequest, "bad_request", ""},
		{"nested_chain", fmt.Errorf("%w: %s", upstream.ErrNestedProxyChain, canary), http.StatusBadRequest, "bad_request", ""},
		{"insecure_tls", fmt.Errorf("%w (%w): %s", upstream.ErrInsecureTLS, upstream.ErrInvalidConfig, canary), http.StatusBadRequest, "bad_request", "insecure TLS certificate verification bypass is forbidden"},
		{"invalid_creds", fmt.Errorf("%w: %s", upstream.ErrInvalidCredentials, canary), http.StatusBadRequest, "bad_request", ""},
		{"invalid_port", fmt.Errorf("%w: %s", upstream.ErrInvalidPort, canary), http.StatusBadRequest, "bad_request", ""},
		{"invalid_tag", fmt.Errorf("%w: %s", upstream.ErrInvalidTag, canary), http.StatusBadRequest, "bad_request", ""},
		{"probe_failed", fmt.Errorf("%w: %s", upstream.ErrProbeFailed, canary), http.StatusConflict, "conflict", ""},
		{"unknown", errors.New(canary), http.StatusInternalServerError, "internal_error", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeUpstreamError(rec, tc.err)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), canary) {
				t.Fatalf("writeUpstreamError leaked raw error detail: %s", rec.Body.String())
			}
			var env ErrorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Code != tc.wantCode || env.Error == "" {
				t.Fatalf("unexpected error envelope: %s", rec.Body.String())
			}
			if tc.wantError != "" && env.Error != tc.wantError {
				t.Fatalf("error=%q, want %q", env.Error, tc.wantError)
			}
		})
	}
}

func TestAuthBusyMapsTo503WithRetryAfter(t *testing.T) {
	st := openTestStore(t)

	key := make([]byte, crypto.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	box, err := crypto.NewBox(key)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}

	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	authMgr, err := auth.NewManager(auth.ManagerConfig{
		Store:                st,
		Cipher:               box,
		Now:                  nowFn,
		Argon2MaxConcurrency: 1,
		Argon2AcquireTimeout: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("auth.NewManager: %v", err)
	}
	adminPwd, adminHash := getCachedTestAdminCreds(t)
	require.NoError(t, st.CreateAdmin(context.Background(), &store.Admin{
		Username:           "admin",
		PasswordHash:       adminHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}))

	srv, err := New(Config{
		Store:  st,
		Auth:   authMgr,
		Cipher: box,
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      100,
			Window:     time.Minute,
			MaxEntries: 128,
			Now:        nowFn,
		}),
		Now: nowFn,
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	// 1. Canceled context on login maps auth.ErrAuthBusy -> 503 service_busy + Retry-After: 2.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/auth/login",
		strings.NewReader(`{"username":"admin","password":"`+adminPwd+`"}`)).WithContext(canceledCtx)
	req.Host = "127.0.0.1:8090"
	req.RemoteAddr = "192.0.2.50:41234"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:8090")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on ErrAuthBusy login, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "2" {
		t.Fatalf("expected Retry-After: 2, got %q", rec.Header().Get("Retry-After"))
	}
	var envErr ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envErr); err != nil || envErr.Code != "service_busy" || envErr.Error != "authentication service busy, please retry" {
		t.Fatalf("unexpected 503 service_busy payload: %s", rec.Body.String())
	}

	// 2. Real semaphore saturation on POST /api/v1/auth/totp/disable returns 503 service_busy + Retry-After: 2.
	env := &testEnv{srv: srv, st: st, box: box, now: now, adminPwd: adminPwd}
	sess := env.login(t)
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("totp/setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	var setupResp TOTPSetupResponse
	_ = json.Unmarshal(setupRec.Body.Bytes(), &setupResp)
	code1, _ := auth.GenerateTOTPCode(setupResp.Secret, now)
	enRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{"code": code1}, sess)
	if enRec.Code != http.StatusOK {
		t.Fatalf("totp/enable failed: %d %s", enRec.Code, enRec.Body.String())
	}
	var enResp TOTPEnableResponse
	_ = json.Unmarshal(enRec.Body.Bytes(), &enResp)
	sess = &clientSession{cookies: enRec.Result().Cookies(), csrf: enResp.CSRFToken}

	// Fire a burst of concurrent login + totp/disable calls against Argon2MaxConcurrency=1 + 1ms timeout.
	const workers = 6
	var wg sync.WaitGroup
	busyCount := 0
	var countMu sync.Mutex
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			var r *httptest.ResponseRecorder
			if idx%2 == 0 {
				r = env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
					"username": "admin",
					"password": "wrong-password-1234",
				}, nil)
			} else {
				r = env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
					"password": "wrong-password-1234",
					"code":     "000000",
				}, sess)
			}
			if r.Code == http.StatusServiceUnavailable {
				if r.Header().Get("Retry-After") != "2" {
					t.Errorf("worker %d: expected Retry-After=2 on 503, got %q", idx, r.Header().Get("Retry-After"))
				}
				var e ErrorEnvelope
				if err := json.Unmarshal(r.Body.Bytes(), &e); err != nil || e.Code != "service_busy" {
					t.Errorf("worker %d: unexpected 503 body: %s", idx, r.Body.String())
				}
				countMu.Lock()
				busyCount++
				countMu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if busyCount == 0 {
		t.Fatal("expected at least one concurrent auth request to receive 503 service_busy under semaphore cap=1")
	}
}

func TestTOTPSetupIncludesQRSVGAndNilSafe(t *testing.T) {
	// 1. Default subPreviewer renders inline <svg QR code in TOTPSetupResponse.
	env := newTestEnv(t)
	sess := env.login(t)
	rec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code, "totp/setup failed: %s", rec.Body.String())
	var resp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.Secret)
	assert.True(t, strings.HasPrefix(resp.OTPAuthURI, "otpauth://totp/"))
	assert.True(t, strings.HasPrefix(resp.QRSVG, "<svg"))
	assert.Contains(t, resp.QRSVG, "</svg>")

	// 2. Nil subPreviewer is strictly non-fatal and omits qr_svg.
	env.srv.subPreviewer = nil
	recNil := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	require.Equal(t, http.StatusOK, recNil.Code, "totp/setup with nil subPreviewer failed: %s", recNil.Body.String())
	assert.NotContains(t, recNil.Body.String(), `"qr_svg"`)

	// 3. Failing QR renderer is also non-fatal and omits qr_svg.
	mockSub := NewMockSubPreviewer(t)
	mockSub.EXPECT().RenderQRSVG(mock.Anything).Return("", errors.New("simulated qr render error")).Once()
	env.srv.subPreviewer = mockSub
	recErr := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	require.Equal(t, http.StatusOK, recErr.Code, "expected non-fatal totp/setup when QR renderer errors: %s", recErr.Body.String())
	assert.NotContains(t, recErr.Body.String(), `"qr_svg"`)
}

func TestChainLabelCyrillicRuneValidation(t *testing.T) {
	mockCh := NewMockChainService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Chains = mockCh
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	n := &store.Node{Name: "label-node", AgentAddr: "10.250.0.1:9223", PublicIPv4: "198.51.100.1", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, n))

	mockCh.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, ch *store.Chain) (*store.Chain, error) {
			if err := env.st.CreateChain(callCtx, ch); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, ch.ID)
		}).Once()
	mockCh.EXPECT().GetChain(mock.Anything, mock.Anything).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Times(3)
	mockCh.EXPECT().UpdateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, ch *store.Chain) (*store.Chain, error) {
			if err := env.st.UpdateChain(callCtx, ch); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, ch.ID)
		}).Once()

	// 1. 64 Cyrillic runes (128 UTF-8 bytes) MUST succeed on chain create & patch!
	cyrillic64 := strings.Repeat("Б", 64)
	rec := env.doReq(http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "cyrillic-route",
		"label":       cyrillic64,
		"egress_mode": "direct",
		"hops":        []map[string]any{{"node_id": n.ID}},
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, "expected 64-rune Cyrillic label to succeed: %s", rec.Body.String())
	var chDTO ChainDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &chDTO))
	assert.Equal(t, cyrillic64, chDTO.Label)

	cyrillicMode := strings.Repeat("Я", 48)
	recPatch := env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(chDTO.ID, 10), map[string]any{
		"label": cyrillicMode,
	}, sess)
	require.Equal(t, http.StatusOK, recPatch.Code, "expected 48 Cyrillic runes on PATCH to succeed: %s", recPatch.Body.String())
	require.NoError(t, json.Unmarshal(recPatch.Body.Bytes(), &chDTO))
	assert.Equal(t, cyrillicMode, chDTO.Label)

	// 2. 65 Cyrillic runes and control characters MUST be rejected 400.
	cyrillic65 := strings.Repeat("Б", 65)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(chDTO.ID, 10), map[string]any{"label": cyrillic65}, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, "/api/v1/chains/"+strconv.FormatInt(chDTO.ID, 10), map[string]any{"label": "bad\x00label"}, sess).Code)
}

func TestServerResolveIPsSSRFValidation(t *testing.T) {
	dnsTable := map[string][]netip.Addr{
		"loopback.example.com": {netip.MustParseAddr("127.0.0.1")},
		"imds.example.com":     {netip.MustParseAddr("169.254.169.254")},
		"private.example.com":  {netip.MustParseAddr("10.250.0.5")},
		"cluster.example.com":  {netip.MustParseAddr("198.51.100.10")},
		"public.example.com":   {netip.MustParseAddr("203.0.113.80")},
	}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ResolveIPs = func(_ context.Context, host string) ([]netip.Addr, error) {
			ips, ok := dnsTable[host]
			if !ok {
				return nil, errors.New("nxdomain")
			}
			return ips, nil
		}
	})
	sess := env.fastLogin(t)

	// Seed a node with cluster IP 198.51.100.10.
	recExit := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "node-cluster",
		"agent_addr":  "10.250.0.1:9223",
		"public_ipv4": "198.51.100.10",
	}, sess)
	require.Equal(t, http.StatusCreated, recExit.Code, "create node failed: %s", recExit.Body.String())

	// External REALITY destinations resolving to loopback, IMDS, private, cluster IP, or NXDOMAIN -> 400!
	for _, badHost := range []string{"loopback.example.com", "imds.example.com", "private.example.com", "cluster.example.com", "missing.example.com"} {
		r := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":         "node-bad-" + strings.Split(badHost, ".")[0],
			"agent_addr":   "10.250.0.2:9223",
			"public_ipv4":  "192.0.2.20",
			"reality_mode": "external",
			"reality_sni":  badHost,
			"reality_dest": badHost + ":443",
		}, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "external reality_dest %s: %s", badHost, r.Body.String())
	}

	// External REALITY destination resolving to clean RFC 5737 public IP -> 201!
	rGoodNode := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":         "node-good",
		"agent_addr":   "10.250.0.2:9223",
		"public_ipv4":  "192.0.2.20",
		"reality_mode": "external",
		"reality_sni":  "public.example.com",
		"reality_dest": "public.example.com:443",
	}, sess)
	require.Equal(t, http.StatusCreated, rGoodNode.Code, "expected 201 for public external reality_dest: %s", rGoodNode.Body.String())

	// Gateway creation (fallback path when s.gateways == nil) must invoke ResolveIPs fail-closed.
	for _, badHost := range []string{"loopback.example.com", "imds.example.com", "private.example.com", "cluster.example.com", "missing.example.com"} {
		r := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
			"raw_config": "socks5://" + badHost + ":1080",
		}, sess)
		require.Equal(t, http.StatusBadRequest, r.Code, "gateway %s: %s", badHost, r.Body.String())
	}
	rGoodGW := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"raw_config": "socks5://public.example.com:1080",
	}, sess)
	require.Equal(t, http.StatusCreated, rGoodGW.Code, "expected 201 for public gateway hostname: %s", rGoodGW.Body.String())
}

func TestPatchUserReevaluatesQuotaExpiryAndTriggersLiveSync(t *testing.T) {
	nc := &mockLiveSyncNodeController{MockNodeController: NewMockNodeController(t)}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Create an active user + subscription (triggers sync #1).
	r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "quota-alice",
		"status":   "active",
		"initial_subscription": map[string]any{
			"name":                "default",
			"status":              "active",
			"traffic_limit_bytes": 1000,
		},
	}, sess)
	require.Equal(t, http.StatusCreated, r.Code)
	assert.Equal(t, 1, nc.liveSyncCalls)
	var user UserDetailDTO
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &user))
	require.Len(t, user.Subscriptions, 1)
	var subDTO SubscriptionDTO
	sid := strconv.FormatInt(user.Subscriptions[0].ID, 10)

	// 1. Setting expire_at in the past immediately marks subscription expired and triggers live sync (#2).
	past := env.currentTime().Add(-time.Hour).Format(time.RFC3339)
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"expire_at": past}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 2, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "expired", subDTO.Status)

	// 2. Clearing expire_at (null) restores expired subscription to active and triggers live sync (#3).
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"expire_at": nil}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 3, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "active", subDTO.Status)

	// 3. Lowering traffic_limit_bytes <= traffic_used_bytes immediately marks subscription limited and triggers live sync (#4).
	require.NoError(t, env.st.AddSubscriptionTraffic(ctx, user.Subscriptions[0].ID, 600))
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"traffic_limit_bytes": 500}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 4, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "limited", subDTO.Status)

	// 4. Resetting traffic restores limited subscription to active and triggers live sync (#5).
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"reset_traffic": true}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 5, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "active", subDTO.Status)
	assert.Equal(t, int64(0), subDTO.TrafficUsedBytes)

	// 5. Lower limit again -> limited (#6), then raise limit above used -> active (#7).
	require.NoError(t, env.st.AddSubscriptionTraffic(ctx, user.Subscriptions[0].ID, 600))
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"traffic_limit_bytes": 600}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 6, nc.liveSyncCalls)
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"traffic_limit_bytes": 2000}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 7, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "active", subDTO.Status)

	// 6. Manually disabled subscription must NEVER be auto-activated by expire_at/reset_traffic/limit patches!
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{"status": "disabled"}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 8, nc.liveSyncCalls)
	r = env.doReq(http.MethodPatch, "/api/v1/subscriptions/"+sid, map[string]any{
		"expire_at":           nil,
		"reset_traffic":       true,
		"traffic_limit_bytes": 0,
	}, sess)
	require.Equal(t, http.StatusOK, r.Code)
	assert.Equal(t, 8, nc.liveSyncCalls)
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &subDTO))
	assert.Equal(t, "disabled", subDTO.Status)
}

type mockEvictingNodeController struct {
	*MockNodeController
	evicted []string
}

func (m *mockEvictingNodeController) EvictNodeClient(addr string) {
	m.evicted = append(m.evicted, addr)
}

func TestNodeUpdateAndDeleteEvictCachedClient(t *testing.T) {
	nc := &mockEvictingNodeController{MockNodeController: NewMockNodeController(t)}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "node-evict",
		"agent_addr":  "10.250.0.10:9223",
		"public_ipv4": "192.0.2.10",
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, "create node: %s", rec.Body.String())
	var node NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &node))
	idStr := strconv.FormatInt(node.ID, 10)

	// Patching non-address field while enabled does not evict.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"host_label_base": "NewLabel"}, sess).Code)
	assert.Empty(t, nc.evicted)

	// Changing agent_addr evicts the previous address.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"agent_addr": "10.250.0.11:9223"}, sess).Code)
	assert.Equal(t, []string{"10.250.0.10:9223"}, nc.evicted)

	// Disabling node evicts current address.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"enabled": false}, sess).Code)
	assert.Equal(t, []string{"10.250.0.10:9223", "10.250.0.11:9223"}, nc.evicted)

	// Deleting node evicts its address.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess).Code)
	assert.Equal(t, []string{"10.250.0.10:9223", "10.250.0.11:9223", "10.250.0.11:9223"}, nc.evicted)
}

func TestRouteIPChecksMultiNodeSortedAndFiltered(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	n1 := &store.Node{Name: "exit-a", AgentAddr: "10.250.0.1:9223", PublicIPv4: "198.51.100.1", Enabled: true}
	n2 := &store.Node{Name: "relay-b", AgentAddr: "10.250.0.2:9223", PublicIPv4: "192.0.2.2", Enabled: true}
	require.NoError(t, env.st.CreateNode(ctx, n1))
	require.NoError(t, env.st.CreateNode(ctx, n2))

	t0 := env.currentTime()
	seed := []*store.IPCheck{
		{NodeID: n1.ID, IP: "198.51.100.1", Family: "ipv4", Port: 443, OK: true, RTTMs: 10, CheckedAt: t0.Add(-4 * time.Minute)},
		{NodeID: n2.ID, IP: "192.0.2.2", Family: "ipv4", Port: 443, OK: false, RTTMs: 20, CheckedAt: t0.Add(-3 * time.Minute)},
		{NodeID: n1.ID, IP: "198.51.100.1", Family: "ipv4", Port: 443, OK: true, RTTMs: 11, CheckedAt: t0.Add(-2 * time.Minute)},
		{NodeID: n2.ID, IP: "192.0.2.2", Family: "ipv4", Port: 443, OK: true, RTTMs: 15, CheckedAt: t0.Add(-1 * time.Minute)},
	}
	for _, c := range seed {
		require.NoError(t, env.st.InsertIPCheck(ctx, c))
	}

	// Global query without node_id uses ListAllIPChecks and returns top 3 across all nodes newest-first.
	allRec := env.doReq(http.MethodGet, "/api/v1/ip/checks?limit=3", nil, sess)
	require.Equal(t, http.StatusOK, allRec.Code)
	var allResp ListEnvelope[IPCheckDTO]
	require.NoError(t, json.Unmarshal(allRec.Body.Bytes(), &allResp))
	require.Len(t, allResp.Items, 3)
	assert.Equal(t, "relay-b", allResp.Items[0].NodeName)
	assert.Equal(t, "exit-a", allResp.Items[1].NodeName)
	assert.Equal(t, "relay-b", allResp.Items[2].NodeName)

	// Filtered query with node_id returns only that node's checks.
	filtRec := env.doReq(http.MethodGet, "/api/v1/ip/checks?node_id="+strconv.FormatInt(n1.ID, 10)+"&limit=10", nil, sess)
	require.Equal(t, http.StatusOK, filtRec.Code)
	var filtResp ListEnvelope[IPCheckDTO]
	require.NoError(t, json.Unmarshal(filtRec.Body.Bytes(), &filtResp))
	require.Len(t, filtResp.Items, 2)
	assert.Equal(t, n1.ID, filtResp.Items[0].NodeID)
	assert.Equal(t, n1.ID, filtResp.Items[1].NodeID)
}

func TestNodePatchDisableAndDeleteResetMonitorTargets(t *testing.T) {
	type resetCall struct {
		nodeID int64
		ip     string
	}
	var resets []resetCall
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ResetMonitorTarget = func(nodeID int64, ip string) {
			resets = append(resets, resetCall{nodeID: nodeID, ip: ip})
		}
	})
	sess := env.fastLogin(t)

	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "exit-mon",
		"agent_addr":  "10.250.0.21:9223",
		"public_ipv4": "198.51.100.10",
		"public_ipv6": "2001:db8::10",
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code)
	var node NodeDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &node))
	idStr := strconv.FormatInt(node.ID, 10)

	// 1. Non-IP patch while enabled must NOT reset monitor targets.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"host_label_base": "Renamed"}, sess).Code)
	assert.Empty(t, resets)

	// 2. Changing public_ipv4 resets the retired IPv4 only.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"public_ipv4": "198.51.100.20"}, sess).Code)
	assert.Equal(t, []resetCall{{nodeID: node.ID, ip: "198.51.100.10"}}, resets)

	// 3. Changing public_ipv6 resets the retired IPv6 only.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"public_ipv6": "2001:db8::20"}, sess).Code)
	assert.Equal(t, []resetCall{
		{nodeID: node.ID, ip: "198.51.100.10"},
		{nodeID: node.ID, ip: "2001:db8::10"},
	}, resets)

	// 4. Disabling node resets both active public IPs.
	resets = nil
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"enabled": false}, sess).Code)
	wantDisable := []resetCall{
		{nodeID: node.ID, ip: "198.51.100.20"},
		{nodeID: node.ID, ip: "2001:db8::20"},
	}
	assert.Equal(t, wantDisable, resets)

	// 5. Deleting node resets both public IPs.
	resets = nil
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess).Code)
	assert.Equal(t, wantDisable, resets)
}

func (e *testEnv) doReqWithHeaders(method, path string, body any, sess *clientSession, extraHeaders map[string]string) *httptest.ResponseRecorder {
	return e.doReqWithContext(context.Background(), method, path, body, sess, extraHeaders)
}

func (e *testEnv) doReqWithContext(ctx context.Context, method, path string, body any, sess *clientSession, extraHeaders map[string]string) *httptest.ResponseRecorder {
	var rBody io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			rBody = strings.NewReader(v)
		case []byte:
			rBody = bytes.NewReader(v)
		default:
			raw, _ := json.Marshal(v)
			rBody = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, rBody).WithContext(ctx)
	req.Host = "127.0.0.1:8090"
	req.RemoteAddr = "192.0.2.50:41234"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth.IsUnsafeMethod(method) {
		req.Header.Set("Origin", "http://127.0.0.1:8090")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if sess != nil {
		for _, c := range sess.cookies {
			req.AddCookie(c)
		}
		if auth.IsUnsafeMethod(method) && sess.csrf != "" {
			req.Header.Set(auth.CSRFHeaderName, sess.csrf)
		}
	}
	for k, v := range extraHeaders {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) loginAs(t *testing.T, username, password, userAgent string) *clientSession {
	t.Helper()
	extra := map[string]string{}
	if userAgent != "" {
		extra["User-Agent"] = userAgent
	}
	rec := e.doReqWithHeaders(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": username,
		"password": password,
	}, nil, extra)
	if rec.Code != http.StatusOK {
		t.Fatalf("loginAs(%q) failed: status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	var resp LoginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if !resp.Authenticated || resp.CSRFToken == "" {
		t.Fatalf("expected authenticated login, got %+v", resp)
	}
	return &clientSession{
		cookies: rec.Result().Cookies(),
		csrf:    resp.CSRFToken,
	}
}

func TestAuthSessionsManagementAndIsolation(t *testing.T) {
	env := newTestEnv(t)

	// Unauthenticated requests fail closed.
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for GET /auth/sessions, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for POST /auth/sessions/revoke-others, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/1", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for DELETE /auth/sessions/1, got %d", rec.Code)
	}

	// Create a second admin to verify strict cross-admin session isolation.
	otherTok, err := crypto.RandomToken(16)
	if err != nil {
		t.Fatalf("random token: %v", err)
	}
	admin2Pwd := "Adm2!" + otherTok
	if _, err := env.srv.Auth().CreateAdmin(context.Background(), "admin2", admin2Pwd); err != nil {
		t.Fatalf("CreateAdmin admin2: %v", err)
	}

	s1 := env.loginAs(t, "admin", env.adminPwd, "WaygateBrowser/1.0\r\nInjected")
	env.advance(2 * time.Second)
	s2 := env.loginAs(t, "admin", env.adminPwd, "WaygateMobile/2.0")
	env.advance(2 * time.Second)
	sOtherAdmin := env.loginAs(t, "admin2", admin2Pwd, "Admin2Client/1.0")

	// List admin1 sessions using s1.
	listRec := env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, s1)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/sessions failed: %d %s", listRec.Code, listRec.Body.String())
	}
	rawBody := listRec.Body.String()
	// Ensure no sensitive session secrets or field names leak.
	for _, forbidden := range []string{"token_hash", "csrf_token", s1.csrf, s2.csrf} {
		if strings.Contains(rawBody, forbidden) {
			t.Fatalf("GET /auth/sessions leaked %q in body: %s", forbidden, rawBody)
		}
	}
	for _, c := range append(s1.cookies, s2.cookies...) {
		if c.Value != "" && strings.Contains(rawBody, c.Value) {
			t.Fatalf("GET /auth/sessions leaked cookie value %q", c.Name)
		}
	}

	var listResp ListEnvelope[auth.SessionInfo]
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(listResp.Items) != 2 {
		t.Fatalf("expected 2 sessions for admin1, got %d: %+v", len(listResp.Items), listResp.Items)
	}

	var s1ID, s2ID int64
	for _, item := range listResp.Items {
		if item.Current {
			s1ID = item.ID
			if strings.ContainsAny(item.UserAgent, "\r\n") || !strings.Contains(item.UserAgent, "WaygateBrowser/1.0") {
				t.Fatalf("expected sanitized user_agent on s1, got %q", item.UserAgent)
			}
		} else {
			s2ID = item.ID
			if item.UserAgent != "WaygateMobile/2.0" {
				t.Fatalf("expected WaygateMobile/2.0 on s2, got %q", item.UserAgent)
			}
		}
		if item.CreatedAt.IsZero() || item.LastSeenAt.IsZero() || item.ExpiresAt.IsZero() {
			t.Fatalf("expected non-zero session timestamps, got %+v", item)
		}
	}
	if s1ID == 0 || s2ID == 0 {
		t.Fatalf("expected both current and non-current sessions, got s1=%d s2=%d", s1ID, s2ID)
	}

	// Find admin2's session ID.
	admin2ListRec := env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, sOtherAdmin)
	if admin2ListRec.Code != http.StatusOK {
		t.Fatalf("admin2 list sessions failed: %d", admin2ListRec.Code)
	}
	var admin2List ListEnvelope[auth.SessionInfo]
	_ = json.Unmarshal(admin2ListRec.Body.Bytes(), &admin2List)
	if len(admin2List.Items) != 1 {
		t.Fatalf("expected 1 session for admin2, got %d", len(admin2List.Items))
	}
	admin2SessID := admin2List.Items[0].ID

	// Method checks & CSRF checks.
	if rec := env.doReq(http.MethodPost, "/api/v1/auth/sessions", map[string]any{}, s1); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /auth/sessions, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/sessions/revoke-others", nil, s1); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET /auth/sessions/revoke-others, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/sessions/"+strconv.FormatInt(s2ID, 10), nil, s1); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET /auth/sessions/{id}, got %d", rec.Code)
	}
	noCSRF := &clientSession{cookies: s1.cookies, csrf: ""}
	if rec := env.doReq(http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, noCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF on revoke-others, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/"+strconv.FormatInt(s2ID, 10), nil, noCSRF); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF on DELETE session, got %d", rec.Code)
	}

	// Invalid IDs and cross-admin isolation.
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/0", nil, s1); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for session id 0, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/abc", nil, s1); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric session id, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/99999", nil, s1); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown session id, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/"+strconv.FormatInt(admin2SessID, 10), nil, s1); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-admin session revoke, got %d %s", rec.Code, rec.Body.String())
	}
	// Verify admin2 session is still active.
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sOtherAdmin); rec.Code != http.StatusOK {
		t.Fatalf("admin2 session should still be valid, got %d", rec.Code)
	}

	// Revoke s2 using s1 (should NOT clear s1 cookies).
	delS2 := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/"+strconv.FormatInt(s2ID, 10), nil, s1)
	if delS2.Code != http.StatusOK {
		t.Fatalf("DELETE s2 failed: %d %s", delS2.Code, delS2.Body.String())
	}
	if len(delS2.Result().Cookies()) != 0 {
		t.Fatalf("revoking another session must not clear current cookies, got %+v", delS2.Result().Cookies())
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s2); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked s2 to get 401, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s1); rec.Code != http.StatusOK {
		t.Fatalf("expected s1 to remain valid, got %d", rec.Code)
	}

	// Create 2 more sessions and revoke-others.
	s3 := env.loginAs(t, "admin", env.adminPwd, "Client-3")
	s4 := env.loginAs(t, "admin", env.adminPwd, "Client-4")
	// Unknown field rejected.
	if rec := env.doReq(http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{"extra": 1}, s1); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field on revoke-others, got %d", rec.Code)
	}
	revRec := env.doReq(http.MethodPost, "/api/v1/auth/sessions/revoke-others", nil, s1)
	if revRec.Code != http.StatusOK {
		t.Fatalf("revoke-others failed: %d %s", revRec.Code, revRec.Body.String())
	}
	var revResp RevokeOtherSessionsResponse
	_ = json.Unmarshal(revRec.Body.Bytes(), &revResp)
	if revResp.Revoked != 2 {
		t.Fatalf("expected revoked=2, got %+v", revResp)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s3); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected s3 revoked, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s4); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected s4 revoked, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sOtherAdmin); rec.Code != http.StatusOK {
		t.Fatalf("expected admin2 session unaffected by admin1 revoke-others, got %d", rec.Code)
	}

	// Revoking current session clears cookies and invalidates the session.
	delSelf := env.doReq(http.MethodDelete, "/api/v1/auth/sessions/"+strconv.FormatInt(s1ID, 10), nil, s1)
	if delSelf.Code != http.StatusOK {
		t.Fatalf("DELETE current session failed: %d %s", delSelf.Code, delSelf.Body.String())
	}
	clearedSession, clearedCSRF := false, false
	for _, c := range delSelf.Result().Cookies() {
		if c.Name == auth.SessionCookieName && c.MaxAge < 0 {
			clearedSession = true
		}
		if c.Name == auth.CSRFCookieName && c.MaxAge < 0 {
			clearedCSRF = true
		}
	}
	if !clearedSession || !clearedCSRF {
		t.Fatalf("expected session and CSRF cookies cleared when revoking current session, got %+v", delSelf.Result().Cookies())
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s1); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected self-revoked session to return 401, got %d", rec.Code)
	}
}

func TestAuthChangePasswordWithoutAndWithTOTP(t *testing.T) {
	env := newTestEnv(t)
	s1 := env.loginAs(t, "admin", env.adminPwd, "Device-1")
	sOther := env.loginAs(t, "admin", env.adminPwd, "Device-2")

	// Missing Content-Type -> 415.
	rec := env.doReqWithHeaders(http.MethodPost, "/api/v1/auth/change-password", `{"current_password":"x","new_password":"y"}`, s1, map[string]string{
		"Content-Type": "",
	})
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415 without Content-Type, got %d", rec.Code)
	}

	// Missing CSRF -> 403.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     "NewStrongPass!123456",
	}, &clientSession{cookies: s1.cookies})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", rec.Code)
	}

	// Weak password -> 400 weak_password.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     "short",
	}, s1)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for weak password, got %d %s", rec.Code, rec.Body.String())
	}
	var errEnv ErrorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
	if errEnv.Code != "weak_password" {
		t.Fatalf("expected weak_password code, got %+v", errEnv)
	}

	// Wrong current password -> 400 invalid_credentials (session stays active!).
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": "WrongPassword!99999",
		"new_password":     "NewStrongPass!123456",
	}, s1)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong current password, got %d %s", rec.Code, rec.Body.String())
	}
	errEnv = ErrorEnvelope{}
	_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
	if errEnv.Code != "invalid_credentials" {
		t.Fatalf("expected invalid_credentials code, got %+v", errEnv)
	}
	if meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s1); meRec.Code != http.StatusOK {
		t.Fatalf("session must stay logged in after typo, got %d", meRec.Code)
	}

	// Valid password change without TOTP rotates session+CSRF and revokes prior sessions.
	tok1, _ := crypto.RandomToken(14)
	newPwd1 := "Rot1!" + tok1
	rec = env.doReqWithHeaders(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": env.adminPwd,
		"new_password":     newPwd1,
	}, s1, map[string]string{
		"User-Agent": "PasswordChangeUA/1.0",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("change-password failed: %d %s", rec.Code, rec.Body.String())
	}
	var cpResp ChangePasswordResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cpResp); err != nil {
		t.Fatalf("decode change-password response: %v", err)
	}
	if !cpResp.OK || cpResp.CSRFToken == "" || cpResp.CSRFToken == s1.csrf {
		t.Fatalf("expected rotated csrf_token, got %+v", cpResp)
	}
	sRotated := &clientSession{
		cookies: rec.Result().Cookies(),
		csrf:    cpResp.CSRFToken,
	}

	// Old sessions revoked.
	if r := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, s1); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected old s1 revoked, got %d", r.Code)
	}
	if r := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sOther); r.Code != http.StatusUnauthorized {
		t.Fatalf("expected other device session revoked, got %d", r.Code)
	}

	// New session works and preserves User-Agent.
	sessRec := env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, sRotated)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/sessions with rotated session failed: %d", sessRec.Code)
	}
	var sessList ListEnvelope[auth.SessionInfo]
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessList)
	if len(sessList.Items) != 1 || sessList.Items[0].UserAgent != "PasswordChangeUA/1.0" {
		t.Fatalf("expected single rotated session with UA, got %+v", sessList.Items)
	}

	// Enable TOTP to test 2FA-enforced change-password + replay protection + UA persistence.
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", map[string]any{}, sRotated)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("totp setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	var setupResp TOTPSetupResponse
	_ = json.Unmarshal(setupRec.Body.Bytes(), &setupResp)

	enableCode, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}
	enableRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/auth/totp/enable", map[string]string{
		"code": enableCode,
	}, sRotated, map[string]string{
		"User-Agent": "TOTPEnableUA/1.0",
	})
	if enableRec.Code != http.StatusOK {
		t.Fatalf("totp enable failed: %d %s", enableRec.Code, enableRec.Body.String())
	}
	var enableResp TOTPEnableResponse
	_ = json.Unmarshal(enableRec.Body.Bytes(), &enableResp)
	sTOTP := &clientSession{
		cookies: enableRec.Result().Cookies(),
		csrf:    enableResp.CSRFToken,
	}

	// Verify TOTP enable persisted User-Agent.
	sessRec = env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, sTOTP)
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessList)
	if len(sessList.Items) != 1 || sessList.Items[0].UserAgent != "TOTPEnableUA/1.0" {
		t.Fatalf("expected TOTPEnableUA/1.0 after totp enable, got %+v", sessList.Items)
	}

	// Advance past setup TOTP window.
	env.advance(35 * time.Second)
	tok2, _ := crypto.RandomToken(14)
	newPwd2 := "Rot2!" + tok2

	// Missing TOTP code -> 400 invalid_totp.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": newPwd1,
		"new_password":     newPwd2,
	}, sTOTP)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when totp_code missing with 2FA enabled, got %d %s", rec.Code, rec.Body.String())
	}
	errEnv = ErrorEnvelope{}
	_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
	if errEnv.Code != "invalid_totp" {
		t.Fatalf("expected invalid_totp code, got %+v", errEnv)
	}

	// Valid TOTP code -> 200 OK.
	totpCode, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	if err != nil {
		t.Fatalf("GenerateTOTPCode 2: %v", err)
	}
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": newPwd1,
		"new_password":     newPwd2,
		"totp_code":        totpCode,
	}, sTOTP)
	if rec.Code != http.StatusOK {
		t.Fatalf("change-password with TOTP failed: %d %s", rec.Code, rec.Body.String())
	}
	cpResp = ChangePasswordResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &cpResp)
	sTOTP2 := &clientSession{
		cookies: rec.Result().Cookies(),
		csrf:    cpResp.CSRFToken,
	}

	// Replaying the same TOTP code -> 400 totp_replayed.
	tok3, _ := crypto.RandomToken(14)
	newPwd3 := "Rot3!" + tok3
	rec = env.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": newPwd2,
		"new_password":     newPwd3,
		"totp_code":        totpCode,
	}, sTOTP2)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for replayed TOTP, got %d %s", rec.Code, rec.Body.String())
	}
	errEnv = ErrorEnvelope{}
	_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
	if errEnv.Code != "totp_replayed" {
		t.Fatalf("expected totp_replayed code, got %+v", errEnv)
	}

	// Verify CompleteTOTPWithUserAgent and DisableTOTPAndRotateSessionWithUserAgent persist UA.
	env.advance(35 * time.Second)
	loginRec := env.doReq(http.MethodPost, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": newPwd2,
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login with new password failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp LoginResponse
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginResp)
	if !loginResp.TOTPRequired || loginResp.ChallengeToken == "" {
		t.Fatalf("expected TOTP challenge, got %+v", loginResp)
	}
	loginCode, _ := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	totpRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/auth/totp", map[string]string{
		"challenge_token": loginResp.ChallengeToken,
		"code":            loginCode,
	}, nil, map[string]string{
		"User-Agent": "TOTPVerifyUA/1.0",
	})
	if totpRec.Code != http.StatusOK {
		t.Fatalf("totp verify failed: %d %s", totpRec.Code, totpRec.Body.String())
	}
	var verifyResp LoginResponse
	_ = json.Unmarshal(totpRec.Body.Bytes(), &verifyResp)
	sVerified := &clientSession{
		cookies: totpRec.Result().Cookies(),
		csrf:    verifyResp.CSRFToken,
	}
	sessRec = env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, sVerified)
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessList)
	foundVerifyUA := false
	for _, item := range sessList.Items {
		if item.Current && item.UserAgent == "TOTPVerifyUA/1.0" {
			foundVerifyUA = true
		}
	}
	if !foundVerifyUA {
		t.Fatalf("expected TOTPVerifyUA/1.0 on current session, got %+v", sessList.Items)
	}

	env.advance(35 * time.Second)
	disableCode, _ := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	disableRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": newPwd2,
		"code":     disableCode,
	}, sVerified, map[string]string{
		"User-Agent": "TOTPDisableUA/1.0",
	})
	if disableRec.Code != http.StatusOK {
		t.Fatalf("totp disable failed: %d %s", disableRec.Code, disableRec.Body.String())
	}
	var disResp TOTPDisableResponse
	_ = json.Unmarshal(disableRec.Body.Bytes(), &disResp)
	sDisabled := &clientSession{
		cookies: disableRec.Result().Cookies(),
		csrf:    disResp.CSRFToken,
	}
	sessRec = env.doReq(http.MethodGet, "/api/v1/auth/sessions", nil, sDisabled)
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessList)
	if len(sessList.Items) != 1 || sessList.Items[0].UserAgent != "TOTPDisableUA/1.0" {
		t.Fatalf("expected TOTPDisableUA/1.0 after totp disable, got %+v", sessList.Items)
	}

	// Verify audit logs never leak any passwords or TOTP secrets/codes.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=100", nil, sDisabled)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("GET /audit failed: %d", auditRec.Code)
	}
	assertNoSecretLeak(t, "audit log after password change", auditRec.Body.String(),
		env.adminPwd, newPwd1, newPwd2, newPwd3, setupResp.Secret, totpCode)

	// Verify rate limiting on change-password.
	rlEnv := newTestEnv(t, func(cfg *Config) {
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      3, // 1 for login + 2 for change-password attempts
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        cfg.Now,
		})
	})
	rlSess := rlEnv.login(t)
	for i := 0; i < 2; i++ {
		r := rlEnv.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
			"current_password": rlEnv.adminPwd,
			"new_password":     "short",
		}, rlSess)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d: expected 400, got %d", i, r.Code)
		}
	}
	rLimited := rlEnv.doReq(http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": rlEnv.adminPwd,
		"new_password":     "short",
	}, rlSess)
	if rLimited.Code != http.StatusTooManyRequests || rLimited.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got status=%d retry=%q", rLimited.Code, rLimited.Header().Get("Retry-After"))
	}
}

func TestNodesRealityKeygenTransportAndTargetExit(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// 1. REALITY keygen endpoint checks.
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes/reality-keygen", map[string]any{}, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated keygen, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes/reality-keygen", map[string]any{}, &clientSession{cookies: sess.cookies}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on keygen without CSRF, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/nodes/reality-keygen", nil, sess); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET keygen, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes/reality-keygen", map[string]any{"bad": true}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field for keygen, got %d", rec.Code)
	}

	kgRec := env.doReq(http.MethodPost, "/api/v1/nodes/reality-keygen", nil, sess)
	if kgRec.Code != http.StatusOK {
		t.Fatalf("POST /nodes/reality-keygen failed: %d %s", kgRec.Code, kgRec.Body.String())
	}
	if cc := kgRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	var kp RealityKeypairDTO
	if err := json.Unmarshal(kgRec.Body.Bytes(), &kp); err != nil {
		t.Fatalf("decode keypair: %v", err)
	}
	derivedPub, err := xray.DeriveRealityPublicKey(kp.PrivateKey)
	if err != nil {
		t.Fatalf("DeriveRealityPublicKey failed: %v", err)
	}
	if derivedPub != kp.PublicKey {
		t.Fatalf("derived public key %q != response %q", derivedPub, kp.PublicKey)
	}
	if len(kp.ShortID) != 16 {
		t.Fatalf("expected 16-char hex short_id, got %q", kp.ShortID)
	}

	// Verify audit entry logs public_key and short_id, NEVER private_key.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?action=node.reality_keygen", nil, sess)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("GET /audit failed: %d", auditRec.Code)
	}
	auditBody := auditRec.Body.String()
	if strings.Contains(auditBody, kp.PrivateKey) {
		t.Fatalf("audit log leaked REALITY private_key!")
	}
	if !strings.Contains(auditBody, kp.PublicKey) || !strings.Contains(auditBody, kp.ShortID) {
		t.Fatalf("expected audit log to record public_key and short_id, got %s", auditBody)
	}

	// 2. Node CRUD with client_transport.
	// Create node-1 with default client_transport (should become "xhttp").
	node1Rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "node-1",
		"agent_addr":  "10.250.0.10:9223",
		"public_ipv4": "198.51.100.10",
		"reality_sni": "exit.example.com",
	}, sess)
	if node1Rec.Code != http.StatusCreated {
		t.Fatalf("create node-1 failed: %d %s", node1Rec.Code, node1Rec.Body.String())
	}
	var node1 NodeDTO
	_ = json.Unmarshal(node1Rec.Body.Bytes(), &node1)
	if node1.ClientTransport != "xhttp" {
		t.Fatalf("expected default xhttp, got %+v", node1)
	}

	// Reject invalid client_transport.
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "node-bad-tr",
		"agent_addr":       "10.250.0.11:9223",
		"client_transport": "grpc",
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid client_transport, got %d", rec.Code)
	}

	// Create node-2 with vision transport.
	node2Rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "node-2",
		"agent_addr":       "10.250.0.20:9223",
		"public_ipv4":      "203.0.113.20",
		"client_transport": "vision",
	}, sess)
	if node2Rec.Code != http.StatusCreated {
		t.Fatalf("create node-2 failed: %d %s", node2Rec.Code, node2Rec.Body.String())
	}
	var node2 NodeDTO
	_ = json.Unmarshal(node2Rec.Body.Bytes(), &node2)
	if node2.ClientTransport != "vision" {
		t.Fatalf("unexpected node2 DTO: %+v", node2)
	}

	node2IDStr := strconv.FormatInt(node2.ID, 10)
	node1IDStr := strconv.FormatInt(node1.ID, 10)

	// PATCH node-2 without client_transport preserves existing transport.
	patchKeep := env.doReq(http.MethodPatch, "/api/v1/nodes/"+node2IDStr, map[string]any{
		"host_label_base": "EdgeA",
	}, sess)
	if patchKeep.Code != http.StatusOK {
		t.Fatalf("patch node-2 label failed: %d %s", patchKeep.Code, patchKeep.Body.String())
	}
	var node2AfterKeep NodeDTO
	_ = json.Unmarshal(patchKeep.Body.Bytes(), &node2AfterKeep)
	if node2AfterKeep.ClientTransport != "vision" {
		t.Fatalf("expected client_transport preserved when omitted, got %+v", node2AfterKeep)
	}

	// PATCH node-2 to xhttp succeeds.
	patchTr := env.doReq(http.MethodPatch, "/api/v1/nodes/"+node2IDStr, `{"client_transport":"xhttp"}`, sess)
	if patchTr.Code != http.StatusOK {
		t.Fatalf("patch client_transport failed: %d %s", patchTr.Code, patchTr.Body.String())
	}
	var node2Updated NodeDTO
	_ = json.Unmarshal(patchTr.Body.Bytes(), &node2Updated)
	if node2Updated.ClientTransport != "xhttp" {
		t.Fatalf("expected xhttp after patch, got %+v", node2Updated)
	}

	// Invalid client_transport on PATCH fails closed.
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+node1IDStr, map[string]any{
		"client_transport": "",
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty client_transport on PATCH, got %d", rec.Code)
	}

	// 3. Node CRUD with transit_transport.
	// Default transit_transport on create (omitted) is "xhttp".
	if node1.TransitTransport != "xhttp" {
		t.Fatalf("expected default transit_transport xhttp on node1, got %+v", node1)
	}
	// Explicit empty string transit_transport on create defaults to "xhttp".
	nodeTTDefaultRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "node-tt-empty",
		"agent_addr":        "10.250.0.21:9223",
		"public_ipv4":       "203.0.113.21",
		"transit_transport": "",
	}, sess)
	if nodeTTDefaultRec.Code != http.StatusCreated {
		t.Fatalf("create node-tt-empty failed: %d %s", nodeTTDefaultRec.Code, nodeTTDefaultRec.Body.String())
	}
	var nodeTTDefault NodeDTO
	_ = json.Unmarshal(nodeTTDefaultRec.Body.Bytes(), &nodeTTDefault)
	if nodeTTDefault.TransitTransport != "xhttp" {
		t.Fatalf("expected default transit_transport xhttp for empty create, got %+v", nodeTTDefault)
	}

	// Reject invalid transit_transport on create.
	for _, bad := range []string{"grpc", "tcp", "VISION"} {
		if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":              "node-bad-tt-" + bad,
			"agent_addr":        "10.250.0.22:9223",
			"transit_transport": bad,
		}, sess); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid transit_transport %q, got %d", bad, rec.Code)
		}
	}

	// Create node with explicit vision transit_transport while client_transport stays xhttp.
	nodeTTVisionRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "node-tt-vision",
		"agent_addr":        "10.250.0.23:9223",
		"public_ipv4":       "203.0.113.23",
		"client_transport":  "xhttp",
		"transit_transport": "vision",
	}, sess)
	if nodeTTVisionRec.Code != http.StatusCreated {
		t.Fatalf("create node-tt-vision failed: %d %s", nodeTTVisionRec.Code, nodeTTVisionRec.Body.String())
	}
	var nodeTTVision NodeDTO
	_ = json.Unmarshal(nodeTTVisionRec.Body.Bytes(), &nodeTTVision)
	if nodeTTVision.ClientTransport != "xhttp" || nodeTTVision.TransitTransport != "vision" {
		t.Fatalf("unexpected node-tt-vision DTO: %+v", nodeTTVision)
	}
	nodeTTVisionIDStr := strconv.FormatInt(nodeTTVision.ID, 10)

	// PATCH without transit_transport preserves existing value.
	patchTTKeep := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeTTVisionIDStr, map[string]any{
		"host_label_base": "TransitKeep",
	}, sess)
	if patchTTKeep.Code != http.StatusOK {
		t.Fatalf("patch node-tt-vision label failed: %d %s", patchTTKeep.Code, patchTTKeep.Body.String())
	}
	var nodeTTAfterKeep NodeDTO
	_ = json.Unmarshal(patchTTKeep.Body.Bytes(), &nodeTTAfterKeep)
	if nodeTTAfterKeep.TransitTransport != "vision" {
		t.Fatalf("expected transit_transport preserved when omitted, got %+v", nodeTTAfterKeep)
	}

	// PATCH transit_transport vision -> xhttp succeeds.
	patchTT := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeTTVisionIDStr, map[string]any{
		"transit_transport": "xhttp",
	}, sess)
	if patchTT.Code != http.StatusOK {
		t.Fatalf("patch transit_transport failed: %d %s", patchTT.Code, patchTT.Body.String())
	}
	var nodeTTUpdated NodeDTO
	_ = json.Unmarshal(patchTT.Body.Bytes(), &nodeTTUpdated)
	if nodeTTUpdated.TransitTransport != "xhttp" {
		t.Fatalf("expected transit_transport xhttp after patch, got %+v", nodeTTUpdated)
	}

	// Invalid or empty transit_transport on PATCH fails closed (400).
	for _, bad := range []string{"", "   ", "grpc", "VISION"} {
		if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeTTVisionIDStr, map[string]any{
			"transit_transport": bad,
		}, sess); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid transit_transport %q on PATCH, got %d", bad, rec.Code)
		}
	}
}

func TestAlertRuleCertExpiryDaysMetric(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	createRec := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "agent-cert-expiring",
		"metric":       "cert_expiry_days",
		"operator":     "<",
		"threshold":    14,
		"duration_sec": 0,
		"severity":     "warning",
		"enabled":      true,
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, "POST /alerts/rules cert_expiry_days failed: %s", createRec.Body.String())
	var rule AlertRuleDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &rule))
	assert.Equal(t, "cert_expiry_days", rule.Metric)
	assert.InDelta(t, 14.0, rule.Threshold, 1e-9)

	patchRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+strconv.FormatInt(rule.ID, 10), map[string]any{
		"metric":    "cert_expiry_days",
		"threshold": 7,
		"severity":  "critical",
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, "PATCH /alerts/rules cert_expiry_days failed: %s", patchRec.Body.String())
	var updated AlertRuleDTO
	require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &updated))
	assert.Equal(t, "cert_expiry_days", updated.Metric)
	assert.InDelta(t, 7.0, updated.Threshold, 1e-9)
	assert.Equal(t, "critical", updated.Severity)
}

func TestNotifyTestEndpoint(t *testing.T) {
	// 1. Nil notifier -> 503 service_unavailable.
	envNil := newTestEnv(t)
	sessNil := envNil.fastLogin(t)

	require.Equal(t, http.StatusUnauthorized, envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, nil).Code)
	require.Equal(t, http.StatusForbidden, envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, &clientSession{cookies: sessNil.cookies}).Code)
	require.Equal(t, http.StatusMethodNotAllowed, envNil.doReq(http.MethodGet, "/api/v1/notify/test", nil, sessNil).Code)
	require.Equal(t, http.StatusBadRequest, envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{"extra": 1}, sessNil).Code)
	rec503 := envNil.doReq(http.MethodPost, "/api/v1/notify/test", nil, sessNil)
	require.Equal(t, http.StatusServiceUnavailable, rec503.Code, "expected 503 when notify is nil: %s", rec503.Body.String())
	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rec503.Body.Bytes(), &errEnv))
	assert.Equal(t, "service_unavailable", errEnv.Code)

	// 2. Success and failure (without leaking sensitive tokens) + rate limit.
	secretToken, err := crypto.RandomToken(16)
	require.NoError(t, err)
	mockNotify := NewMockNotifyTester(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Notify = mockNotify
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      2, // 2 notify/test calls; 3rd hits 429
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        cfg.Now,
		})
	})
	sess := env.fastLogin(t)

	mockNotify.EXPECT().SendTestNotification(mock.Anything).Return(2, nil).Once()
	recOK := env.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, recOK.Code, "expected 200 on notify test: %s", recOK.Body.String())
	var okResp NotifyTestResponse
	require.NoError(t, json.Unmarshal(recOK.Body.Bytes(), &okResp))
	assert.True(t, okResp.OK)
	assert.Equal(t, 2, okResp.SentTo)

	// Delivery failure returns 502 bad_gateway and never leaks raw error/token.
	mockNotify.EXPECT().SendTestNotification(mock.Anything).Return(0, errors.New("telegram upstream error containing secret="+secretToken)).Once()
	rec502 := env.doReq(http.MethodPost, "/api/v1/notify/test", nil, sess)
	require.Equal(t, http.StatusBadGateway, rec502.Code, "expected 502 on notify delivery error: %s", rec502.Body.String())
	assert.NotContains(t, rec502.Body.String(), secretToken)
	errEnv = ErrorEnvelope{}
	require.NoError(t, json.Unmarshal(rec502.Body.Bytes(), &errEnv))
	assert.Equal(t, "bad_gateway", errEnv.Code)

	// 3rd call hits rate limit -> 429.
	rec429 := env.doReq(http.MethodPost, "/api/v1/notify/test", nil, sess)
	require.Equal(t, http.StatusTooManyRequests, rec429.Code)
	assert.NotEmpty(t, rec429.Header().Get("Retry-After"))

	// Verify audit entries exist and never leak secretToken.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=50", nil, sess)
	auditBody := auditRec.Body.String()
	assert.NotContains(t, auditBody, secretToken)
	assert.Contains(t, auditBody, `"notify.test"`)
	assert.Contains(t, auditBody, `"notify.test.failed"`)
}

func TestSystemBackupEndpoint(t *testing.T) {
	// Open a file-backed SQLite store in a 0700 subdirectory.
	dbDir := filepath.Join(t.TempDir(), "db")
	dbPath := filepath.Join(dbDir, "waygate.db")
	st, err := store.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	backupBaseDir := filepath.Join(t.TempDir(), "backups")
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	key := make([]byte, crypto.KeySize)
	_, err = rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	srv, err := New(Config{
		Store:     st,
		Cipher:    box,
		BackupDir: backupBaseDir,
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      2, // 2 backup calls; 3rd hits 429
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        nowFn,
		}),
		Now: nowFn,
	})
	require.NoError(t, err)
	adminPwd, adminHash := getCachedTestAdminCreds(t)
	admin := &store.Admin{
		Username:           "admin",
		PasswordHash:       adminHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, st.CreateAdmin(context.Background(), admin))
	env := &testEnv{srv: srv, st: st, box: box, now: now, adminID: admin.ID, adminPwd: adminPwd}
	sess := env.fastLogin(t)

	// Security & protocol checks.
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodPost, "/api/v1/system/backup", nil, nil).Code)
	require.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/system/backup", nil, &clientSession{cookies: sess.cookies}).Code)
	require.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodGet, "/api/v1/system/backup", nil, sess).Code)

	// Successful download with empty body and NO Content-Type (matching web/src/api/client.ts).
	rec := env.doReqWithHeaders(http.MethodPost, "/api/v1/system/backup", nil, sess, map[string]string{
		"Accept": "application/octet-stream, application/json",
	})
	require.Equal(t, http.StatusOK, rec.Code, "POST /system/backup failed: %s", rec.Body.String())
	assert.Equal(t, "application/octet-stream", rec.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="waygate-backup.db"`, rec.Header().Get("Content-Disposition"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	bodyBytes := rec.Body.Bytes()
	assert.Equal(t, strconv.Itoa(len(bodyBytes)), rec.Header().Get("Content-Length"))
	const sqliteMagic = "SQLite format 3\x00"
	require.True(t, bytes.HasPrefix(bodyBytes, []byte(sqliteMagic)), "backup payload does not start with SQLite magic header (len=%d)", len(bodyBytes))

	// Verify downloaded snapshot opens cleanly as a valid SQLite Waygate DB with data intact.
	verifyDir := filepath.Join(t.TempDir(), "verify")
	require.NoError(t, os.MkdirAll(verifyDir, 0o700))
	verifyPath := filepath.Join(verifyDir, "restored.db")
	require.NoError(t, os.WriteFile(verifyPath, bodyBytes, 0o600))
	restoredStore, err := store.Open(verifyPath)
	require.NoError(t, err)
	restoredAdmin, err := restoredStore.GetAdminByUsername(context.Background(), "admin")
	_ = restoredStore.Close()
	require.NoError(t, err)
	assert.Equal(t, "admin", restoredAdmin.Username)

	// Verify temporary staging directory inside backupBaseDir was cleaned up.
	entries, err := os.ReadDir(backupBaseDir)
	require.NoError(t, err)
	assert.Empty(t, entries)

	// Verify audit entry was recorded with bytes.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?action=system.backup", nil, sess)
	require.Equal(t, http.StatusOK, auditRec.Code)
	var auditResp ListEnvelope[AuditDTO]
	require.NoError(t, json.Unmarshal(auditRec.Body.Bytes(), &auditResp))
	require.Len(t, auditResp.Items, 1)
	assert.Contains(t, string(auditResp.Items[0].Meta), strconv.Itoa(len(bodyBytes)))

	// Second call with empty JSON object `{}` succeeds; third call hits rate limit (429).
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/system/backup", map[string]any{}, sess).Code)
	r3 := env.doReq(http.MethodPost, "/api/v1/system/backup", nil, sess)
	require.Equal(t, http.StatusTooManyRequests, r3.Code)
	assert.NotEmpty(t, r3.Header().Get("Retry-After"))

	// Default BackupDir ("") uses os.TempDir() cleanly as well.
	envDefaultDir := newTestEnv(t)
	sessDefault := envDefaultDir.fastLogin(t)
	recDef := envDefaultDir.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessDefault)
	require.Equal(t, http.StatusOK, recDef.Code)
	assert.True(t, bytes.HasPrefix(recDef.Body.Bytes(), []byte(sqliteMagic)))

	// Symlink BackupDir must fail closed.
	realTarget := filepath.Join(t.TempDir(), "real")
	require.NoError(t, os.MkdirAll(realTarget, 0o700))
	symLinkDir := filepath.Join(t.TempDir(), "sym-backup")
	require.NoError(t, os.Symlink(realTarget, symLinkDir))
	envSym := newTestEnv(t, func(cfg *Config) {
		cfg.BackupDir = symLinkDir
	})
	sessSym := envSym.fastLogin(t)
	require.Equal(t, http.StatusInternalServerError, envSym.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessSym).Code)

	// Loose-permission BackupDir (0755) must fail closed.
	looseDir := filepath.Join(t.TempDir(), "loose-backup")
	require.NoError(t, os.MkdirAll(looseDir, 0o755))
	require.NoError(t, os.Chmod(looseDir, 0o755))
	envLoose := newTestEnv(t, func(cfg *Config) {
		cfg.BackupDir = looseDir
	})
	sessLoose := envLoose.fastLogin(t)
	require.Equal(t, http.StatusInternalServerError, envLoose.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessLoose).Code)
}

func TestSystemBackupTCPStreamingNoLeftoverStagingFiles(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "db", "waygate.db")
	st, err := store.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	backupBaseDir := filepath.Join(t.TempDir(), "backups")
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	key := make([]byte, crypto.KeySize)
	_, err = rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	srv, err := New(Config{
		Store:     st,
		Cipher:    box,
		BackupDir: backupBaseDir,
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      20,
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        nowFn,
		}),
		Now: nowFn,
	})
	require.NoError(t, err)

	adminPwd, adminHash := getCachedTestAdminCreds(t)
	admin := &store.Admin{
		Username:           "admin",
		PasswordHash:       adminHash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, st.CreateAdmin(context.Background(), admin))
	env := &testEnv{srv: srv, st: st, box: box, now: now, adminID: admin.ID, adminPwd: adminPwd}
	sess := env.fastLogin(t)

	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	client := ts.Client()
	const sqliteMagic = "SQLite format 3\x00"

	for i := range 10 {
		req, reqErr := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/system/backup", strings.NewReader("{}"))
		require.NoError(t, reqErr)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/octet-stream, application/json")
		req.Header.Set("Origin", ts.URL)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set(auth.CSRFHeaderName, sess.csrf)
		for _, c := range sess.cookies {
			req.AddCookie(c)
		}

		resp, doErr := client.Do(req)
		require.NoError(t, doErr, "attempt %d", i)
		bodyBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		require.NoError(t, readErr, "attempt %d", i)
		require.Equal(t, http.StatusOK, resp.StatusCode, "attempt %d: body=%s", i, string(bodyBytes))
		assert.Equal(t, strconv.Itoa(len(bodyBytes)), resp.Header.Get("Content-Length"), "attempt %d", i)
		require.True(t, bytes.HasPrefix(bodyBytes, []byte(sqliteMagic)), "attempt %d: invalid sqlite magic", i)

		entries, dirErr := os.ReadDir(backupBaseDir)
		require.NoError(t, dirErr, "attempt %d", i)
		assert.Empty(t, entries, "attempt %d: expected zero leftover staging files", i)
	}
}

func TestNodeRealityKeyValidation(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// REALITY private/public key trimming, validation, mismatch rejection, and auto-derivation.
	kp1, err := xray.GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair kp1: %v", err)
	}
	kp2, err := xray.GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair kp2: %v", err)
	}
	kp3, err := xray.GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair kp3: %v", err)
	}

	// Malformed reality_private_key rejected on POST -> 400.
	for _, badKey := range []string{"not-valid-key", "AAAA====", strings.Repeat("a", 42), strings.Repeat("a", 44)} {
		r := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                "bad-key-node",
			"agent_addr":          "10.250.0.50:9223",
			"reality_private_key": badKey,
		}, sess)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("POST with malformed reality_private_key %q status = %d, want 400", badKey, r.Code)
		}
	}

	// Mismatched reality_public_key rejected on POST -> 400.
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "mismatch-key-node",
		"agent_addr":          "10.250.0.51:9223",
		"reality_private_key": kp1.PrivateKey,
		"reality_public_key":  kp2.PublicKey,
	}, sess)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "reality_public_key does not match reality_private_key") {
		t.Fatalf("POST mismatched keypair = %d %s, want 400 mismatch", rec.Code, rec.Body.String())
	}

	// POST with whitespace-padded reality_private_key and omitted reality_public_key auto-derives pubkey & stores trimmed privkey.
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "autoderive-node",
		"agent_addr":          "10.250.0.52:9223",
		"public_ipv4":         "198.51.100.52",
		"reality_private_key": "  " + kp1.PrivateKey + "\n",
	}, sess)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST auto-derive node failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "POST auto-derive", rec.Body.String(), kp1.PrivateKey)
	var autoNode NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &autoNode)
	if autoNode.RealityPublicKey != kp1.PublicKey {
		t.Fatalf("auto-derived reality_public_key = %q, want %q", autoNode.RealityPublicKey, kp1.PublicKey)
	}
	storedNode, err := env.st.GetNodeByID(context.Background(), autoNode.ID)
	if err != nil {
		t.Fatalf("GetNodeByID: %v", err)
	}
	decPriv, err := env.box.DecryptString(storedNode.RealityPrivateKeyEnc)
	if err != nil || decPriv != kp1.PrivateKey {
		t.Fatalf("stored decrypted private key = (%q, %v), want trimmed %q", decPriv, err, kp1.PrivateKey)
	}

	autoNodeIDStr := strconv.FormatInt(autoNode.ID, 10)

	// PATCH with malformed reality_private_key -> 400.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+autoNodeIDStr, map[string]any{
		"reality_private_key": "invalid!base64!key",
	}, sess); r.Code != http.StatusBadRequest {
		t.Fatalf("PATCH malformed reality_private_key = %d, want 400", r.Code)
	}

	// PATCH with mismatched reality_private_key + reality_public_key -> 400.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+autoNodeIDStr, map[string]any{
		"reality_private_key": kp2.PrivateKey,
		"reality_public_key":  kp1.PublicKey,
	}, sess); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "reality_public_key does not match reality_private_key") {
		t.Fatalf("PATCH mismatched keypair = %d %s, want 400 mismatch", r.Code, r.Body.String())
	}

	// PATCH changing only reality_public_key to mismatch stored encrypted private key -> 400.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+autoNodeIDStr, map[string]any{
		"reality_public_key": kp2.PublicKey,
	}, sess); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "reality_public_key does not match reality_private_key") {
		t.Fatalf("PATCH mismatched public key against stored private key = %d %s, want 400 mismatch", r.Code, r.Body.String())
	}

	// PATCH with trimmed reality_private_key and omitted reality_public_key auto-derives new public key.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+autoNodeIDStr, map[string]any{
		"reality_private_key": "\t" + kp2.PrivateKey + "  ",
	}, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH auto-derive failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "PATCH auto-derive", rec.Body.String(), kp2.PrivateKey)
	var patchedAuto NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &patchedAuto)
	if patchedAuto.RealityPublicKey != kp2.PublicKey {
		t.Fatalf("PATCH auto-derived reality_public_key = %q, want %q", patchedAuto.RealityPublicKey, kp2.PublicKey)
	}
	storedNode, err = env.st.GetNodeByID(context.Background(), autoNode.ID)
	if err != nil {
		t.Fatalf("GetNodeByID after PATCH: %v", err)
	}
	decPriv, err = env.box.DecryptString(storedNode.RealityPrivateKeyEnc)
	if err != nil || decPriv != kp2.PrivateKey {
		t.Fatalf("stored decrypted private key after PATCH = (%q, %v), want trimmed %q", decPriv, err, kp2.PrivateKey)
	}

	// PATCH with matching kp3 pair succeeds cleanly.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+autoNodeIDStr, map[string]any{
		"reality_private_key": kp3.PrivateKey,
		"reality_public_key":  kp3.PublicKey,
	}, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH matching kp3 failed: %d %s", rec.Code, rec.Body.String())
	}
	var patchedMatch NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &patchedMatch)
	if patchedMatch.RealityPublicKey != kp3.PublicKey {
		t.Fatalf("PATCH matching reality_public_key = %q, want %q", patchedMatch.RealityPublicKey, kp3.PublicKey)
	}
}

func TestWaveEThreeEntityAdminsGatewaysProvidersAndSettings(t *testing.T) {
	tplHTML := "<!DOCTYPE html><html><head><title>{{.Title}}</title></head><body>{{if .IsActive}}{{.SubscriptionURL}}{{else}}{{.InactiveNotice}}{{end}}</body></html>"
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SubPageTemplateHTML = tplHTML
	})
	sess := env.fastLogin(t)

	// 1. User + multiple subscriptions + disabled parent blocks SubscriptionPreview & summary counts.
	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "multi-owner",
		"display_name": "Multi Owner",
		"telegram_id":  "@multi_owner",
	}, sess)
	require.Equal(t, http.StatusCreated, uRec.Code)
	var owner UserDetailDTO
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &owner))
	assert.Empty(t, owner.Subscriptions)

	s1Rec := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": owner.ID,
		"name":    "Phone",
	}, sess)
	require.Equal(t, http.StatusCreated, s1Rec.Code)
	var sub1 SubscriptionDTO
	require.NoError(t, json.Unmarshal(s1Rec.Body.Bytes(), &sub1))
	assert.Equal(t, "multi-owner/Phone", sub1.XrayEmail)

	s2Rec := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": owner.ID,
		"name":    "Laptop",
	}, sess)
	require.Equal(t, http.StatusCreated, s2Rec.Code)
	var sub2 SubscriptionDTO
	require.NoError(t, json.Unmarshal(s2Rec.Body.Bytes(), &sub2))
	assert.Equal(t, "multi-owner/Laptop", sub2.XrayEmail)

	// Duplicate subscription name for same user returns 409 conflict.
	dupSub := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": owner.ID,
		"name":    "Phone",
	}, sess)
	require.Equal(t, http.StatusConflict, dupSub.Code)

	// GET /api/v1/metrics/summary tracks both users and active subscriptions.
	sumRec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, sumRec.Code)
	var sum MetricsSummaryResponse
	require.NoError(t, json.Unmarshal(sumRec.Body.Bytes(), &sum))
	assert.Equal(t, 1, sum.TotalUsers)
	assert.Equal(t, 1, sum.ActiveUsers)
	assert.Equal(t, 2, sum.TotalSubscriptions)
	assert.Equal(t, 2, sum.ActiveSubscriptions)

	// 2. PATCH /api/v1/gateways/{id} rejects missing gateway with 404.
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPatch, "/api/v1/gateways/99999", map[string]any{"name": "Missing"}, sess).Code)

	// 3. ProviderDTO.category, public_config, manual removal, and GET /api/v1/providers?category=vm|dns.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "vm-manual",
		"kind": "manual",
	}, sess).Code)
	require.Equal(t, http.StatusCreated, env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "vm-sprintbox",
		"kind":   "sprintbox",
		"config": map[string]string{"auth_login": "a123456", "auth_key": "key-sprintbox-secret"},
	}, sess).Code)
	require.Equal(t, http.StatusCreated, env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "dns-cf",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": "tok-example", "zone_id": "zone-1"},
	}, sess).Code)
	vmListRec := env.doReq(http.MethodGet, "/api/v1/providers?category=vm", nil, sess)
	require.Equal(t, http.StatusOK, vmListRec.Code)
	var vmList ListEnvelope[ProviderDTO]
	require.NoError(t, json.Unmarshal(vmListRec.Body.Bytes(), &vmList))
	require.Len(t, vmList.Items, 1)
	assert.Equal(t, "vm", vmList.Items[0].Category)
	assert.Equal(t, map[string]string{"auth_login": "a123456"}, vmList.Items[0].PublicConfig)
	assertNoSecretLeak(t, "GET /providers vm", vmListRec.Body.String(), "key-sprintbox-secret")

	// Legacy manual DB row remains readable and deletable for soft migration.
	legacyManual := &store.Provider{Name: "legacy-manual", Kind: "manual", Category: "vm"}
	require.NoError(t, env.st.CreateProvider(t.Context(), legacyManual))
	allRec := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
	require.Equal(t, http.StatusOK, allRec.Code)
	var allList ListEnvelope[ProviderDTO]
	require.NoError(t, json.Unmarshal(allRec.Body.Bytes(), &allList))
	require.Len(t, allList.Items, 3)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(legacyManual.ID, 10), nil, sess).Code)
	dnsListRec := env.doReq(http.MethodGet, "/api/v1/providers?category=dns", nil, sess)
	require.Equal(t, http.StatusOK, dnsListRec.Code)
	var dnsList ListEnvelope[ProviderDTO]
	require.NoError(t, json.Unmarshal(dnsListRec.Body.Bytes(), &dnsList))
	require.Len(t, dnsList.Items, 1)
	assert.Equal(t, "dns", dnsList.Items[0].Category)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/providers?category=invalid", nil, sess).Code)

	// 4. Admins CRUD + self-delete 409 + reset-password step-up (with TOTP enforced when acting admin enables TOTP).
	admListRec := env.doReq(http.MethodGet, "/api/v1/admins", nil, sess)
	require.Equal(t, http.StatusOK, admListRec.Code)
	var admList ListEnvelope[AdminDTO]
	require.NoError(t, json.Unmarshal(admListRec.Body.Bytes(), &admList))
	require.Len(t, admList.Items, 1)
	primaryAdminID := strconv.FormatInt(admList.Items[0].ID, 10)
	// Self-delete returns 409 conflict.
	require.Equal(t, http.StatusConflict, env.doReq(http.MethodDelete, "/api/v1/admins/"+primaryAdminID, nil, sess).Code)

	tok, err := crypto.RandomToken(12)
	require.NoError(t, err)
	opPwd := "OpStrong!" + tok
	createAdm := env.doReq(http.MethodPost, "/api/v1/admins", map[string]any{
		"username": "operator2",
		"password": opPwd,
	}, sess)
	require.Equal(t, http.StatusCreated, createAdm.Code)
	var opAdmin AdminDTO
	require.NoError(t, json.Unmarshal(createAdm.Body.Bytes(), &opAdmin))
	opID := strconv.FormatInt(opAdmin.ID, 10)

	// Reset password with wrong current_password returns 400.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/admins/"+opID+"/reset-password", map[string]any{
		"new_password":     "AnotherStrong!" + tok,
		"current_password": "wrong-current-password",
	}, sess).Code)

	// Enable TOTP on acting admin and enforce totp_code on reset-password.
	setupRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	require.Equal(t, http.StatusOK, setupRec.Code)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRec.Body.Bytes(), &setupResp))
	code1, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	enRec := env.doReq(http.MethodPost, "/api/v1/auth/totp/enable", map[string]any{"code": code1}, sess)
	require.Equal(t, http.StatusOK, enRec.Code)
	var enResp TOTPEnableResponse
	require.NoError(t, json.Unmarshal(enRec.Body.Bytes(), &enResp))
	sess = &clientSession{cookies: enRec.Result().Cookies(), csrf: enResp.CSRFToken}

	// Missing totp_code returns 400 invalid_totp.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/admins/"+opID+"/reset-password", map[string]any{
		"new_password":     "ResetWithTOTP!" + tok,
		"current_password": env.adminPwd,
	}, sess).Code)
	env.nowMu.Lock()
	env.now = env.now.Add(35 * time.Second)
	env.nowMu.Unlock()
	code2, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/admins/"+opID+"/reset-password", map[string]any{
		"new_password":     "ResetWithTOTP!" + tok,
		"current_password": env.adminPwd,
		"totp_code":        code2,
	}, sess).Code)
	// Replaying the same TOTP code on step-up must be rejected fail-closed.
	replayRec := env.doReq(http.MethodPost, "/api/v1/admins/"+opID+"/reset-password", map[string]any{
		"new_password":     "ResetWithTOTP2!" + tok,
		"current_password": env.adminPwd,
		"totp_code":        code2,
	}, sess)
	require.Equal(t, http.StatusBadRequest, replayRec.Code)
	var replayErr ErrorEnvelope
	require.NoError(t, json.Unmarshal(replayRec.Body.Bytes(), &replayErr))
	assert.Equal(t, "totp_replayed", replayErr.Code)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/admins/"+opID, nil, sess).Code)

	// 5. Settings: General placeholder detection + live SubPreviewer update, Telegram token encryption/clear, SubscriptionPage file fallback + preview + reset.
	genGet := env.doReq(http.MethodGet, "/api/v1/settings/general", nil, sess)
	require.Equal(t, http.StatusOK, genGet.Code)
	var genDTO GeneralSettingsDTO
	require.NoError(t, json.Unmarshal(genGet.Body.Bytes(), &genDTO))
	assert.True(t, genDTO.SubBaseURLPlaceholder, "example.com must be detected as placeholder")

	// Reject reserved /api prefix, empty/whitespace sub_prefix, and non-HTTPS sub_base_url fail-closed (RFC 5737 & example.com).
	for _, badPrefix := range []string{"/api/sub", "", "   "} {
		require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
			"profile_title":        "Prod",
			"profile_update_hours": 12,
			"sub_base_url":         "https://198.51.100.10",
			"sub_prefix":           badPrefix,
		}, sess).Code, "expected 400 for sub_prefix=%q", badPrefix)
	}
	for _, badBaseURL := range []string{
		"http://127.0.0.1:8091",
		"http://198.51.100.10",
		"http://sub.example.com",
		"https://sub.example.com:",
		"https://sub.example.com.",
		"https://[2001:db8::10]:",
		"\r\nhttps://sub.example.com",
	} {
		require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
			"profile_title":        "Prod",
			"profile_update_hours": 12,
			"sub_base_url":         badBaseURL,
			"sub_prefix":           "/s",
		}, sess).Code, "expected 400 for sub_base_url=%q", badBaseURL)
	}

	genPut := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Waygate Prod",
		"profile_update_hours": 6,
		"sub_base_url":         "https://198.51.100.10",
		"sub_prefix":           "/join",
	}, sess)
	require.Equal(t, http.StatusOK, genPut.Code)
	require.NoError(t, json.Unmarshal(genPut.Body.Bytes(), &genDTO))
	assert.False(t, genDTO.SubBaseURLPlaceholder)
	assert.Equal(t, "join", genDTO.SubPrefix)

	// SubPreviewer dynamically reflects new sub_base_url + sub_prefix!
	linksRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+strconv.FormatInt(sub1.ID, 10)+"/subscription", nil, sess)
	require.Equal(t, http.StatusOK, linksRec.Code)
	var links SubscriptionPreviewDTO
	require.NoError(t, json.Unmarshal(linksRec.Body.Bytes(), &links))
	assert.Equal(t, "https://198.51.100.10/join/"+sub1.SubToken, links.SubURL)

	// Telegram settings reject SSRF/HTTP/query/fragment/path URLs and enabling without token; valid PUT stores encrypted token and never exposes it.
	for _, badTGURL := range []string{
		"http://127.0.0.1:9999",
		"http://198.51.100.10",
		"https://telegram.example.com?leak=1",
		"https://telegram.example.com#frag",
		"https://telegram.example.com/bot-proxy",
	} {
		require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
			"enabled":          true,
			"bot_token":        "123456:secret-tok",
			"allowed_chat_ids": []int64{42},
			"api_base_url":     badTGURL,
		}, sess).Code, "expected 400 for api_base_url=%s", badTGURL)
	}
	tgTok, err := crypto.RandomToken(16)
	require.NoError(t, err)
	tgPut := env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:" + tgTok,
		"allowed_chat_ids": []int64{42},
		"api_base_url":     "https://api.telegram.org",
	}, sess)
	require.Equal(t, http.StatusOK, tgPut.Code)
	assert.NotContains(t, tgPut.Body.String(), tgTok)
	var tgDTO TelegramSettingsDTO
	require.NoError(t, json.Unmarshal(tgPut.Body.Bytes(), &tgDTO))
	assert.True(t, tgDTO.BotTokenConfigured)
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          false,
		"clear_token":      true,
		"allowed_chat_ids": []int64{},
		"api_base_url":     "https://api.telegram.org",
	}, sess).Code)

	// Subscription page: starts with UsingTemplateFile=true fallback, default_theme=system, all apps enabled, rejects invalid template fail-closed, supports preview & reset.
	spGet := env.doReq(http.MethodGet, "/api/v1/settings/subscription-page", nil, sess)
	require.Equal(t, http.StatusOK, spGet.Code)
	var spDTO SubscriptionPageSettingsDTO
	require.NoError(t, json.Unmarshal(spGet.Body.Bytes(), &spDTO))
	assert.True(t, spDTO.UsingTemplateFile)
	assert.Equal(t, sub.ThemeSystem, spDTO.DefaultTheme)
	assert.Equal(t, sub.AllSupportedApps(), spDTO.EnabledApps)

	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"custom_template_enabled": true,
		"custom_template_html":    "<html>{{.InvalidField}}</html>",
	}, sess).Code)
	spPut := env.doReq(http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title":                   "Custom Brand",
		"default_lang":            "ru",
		"default_theme":           "dark",
		"custom_template_enabled": true,
		"custom_template_html":    "<!DOCTYPE html><html><body><h1>{{.Title}}</h1><p>{{.SubscriptionURL}}</p></body></html>",
	}, sess)
	require.Equal(t, http.StatusOK, spPut.Code)
	require.NoError(t, json.Unmarshal(spPut.Body.Bytes(), &spDTO))
	assert.False(t, spDTO.UsingTemplateFile)

	prevRec := env.doReq(http.MethodPost, "/api/v1/settings/subscription-page/preview", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, prevRec.Code)
	var prev SubscriptionPagePreviewResponse
	require.NoError(t, json.Unmarshal(prevRec.Body.Bytes(), &prev))
	assert.Contains(t, prev.HTML, "<h1>Custom Brand</h1>")
	assert.Contains(t, prev.HTML, "https://198.51.100.10/join/sample-preview-token")
	assert.NotEmpty(t, prev.CSP)

	resetRec := env.doReq(http.MethodPost, "/api/v1/settings/subscription-page/reset", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, resetRec.Code)
	require.NoError(t, json.Unmarshal(resetRec.Body.Bytes(), &spDTO))
	assert.True(t, spDTO.UsingTemplateFile)
	assert.Empty(t, spDTO.CustomTemplateHTML)

	// Clearing sub_base_url to empty string switches to auto-detect (not placeholder) and keeps Subscription Page preview working.
	clearGenRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Waygate Auto",
		"profile_update_hours": 12,
		"sub_base_url":         "",
		"sub_prefix":           "/join",
	}, sess)
	require.Equal(t, http.StatusOK, clearGenRec.Code)
	require.NoError(t, json.Unmarshal(clearGenRec.Body.Bytes(), &genDTO))
	assert.False(t, genDTO.SubBaseURLPlaceholder, "empty sub_base_url is auto-detect mode, not a placeholder")
	emptyBasePrevRec := env.doReq(http.MethodPost, "/api/v1/settings/subscription-page/preview", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, emptyBasePrevRec.Code)
	var emptyBasePrev SubscriptionPagePreviewResponse
	require.NoError(t, json.Unmarshal(emptyBasePrevRec.Body.Bytes(), &emptyBasePrev))
	assert.Contains(t, emptyBasePrev.HTML, "https://sub.example.com/join/sample-preview-token")
	assert.NotEmpty(t, emptyBasePrev.CSP)

	// Node public_domain validation rejects IPs, schemes, ports, control chars, and invalid hostnames on POST and PATCH.
	for _, badDomain := range []string{"198.51.100.10", "https://relay.example.com", "relay.example.com:443", "localhost", "\r\nrelay.example.com", "relay.example.com\t"} {
		badCreate := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":          "bad-domain-node",
			"agent_addr":    "10.250.0.50:9223",
			"public_ipv4":   "198.51.100.50",
			"public_domain": badDomain,
			"reality_sni":   "relay.example.com",
		}, sess)
		require.Equalf(t, http.StatusBadRequest, badCreate.Code, "expected 400 on POST node with public_domain=%q", badDomain)
	}
	goodNodeRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":          "domain-valid-node",
		"agent_addr":    "10.250.0.51:9223",
		"public_ipv4":   "198.51.100.51",
		"public_domain": "Relay.Example.COM",
		"reality_sni":   "relay.example.com",
	}, sess)
	require.Equal(t, http.StatusCreated, goodNodeRec.Code)
	var goodNode NodeDTO
	require.NoError(t, json.Unmarshal(goodNodeRec.Body.Bytes(), &goodNode))
	assert.Equal(t, "relay.example.com", goodNode.PublicDomain)
	for _, badPatchDomain := range []string{"198.51.100.51", "\r\nrelay.example.com", "relay.example.com\t"} {
		badPatch := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(goodNode.ID, 10), map[string]any{
			"public_domain": badPatchDomain,
		}, sess)
		require.Equalf(t, http.StatusBadRequest, badPatch.Code, "expected 400 on PATCH node with public_domain=%q", badPatchDomain)
	}
	// Round-trip parity: any non-empty sub_base_url accepted by PUT /api/v1/settings/general must pass sub.ValidateBaseURL.
	validSubBaseRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Waygate Parity",
		"profile_update_hours": 12,
		"sub_base_url":         "https://sub.example.com:8443/",
		"sub_prefix":           "/join",
	}, sess)
	require.Equal(t, http.StatusOK, validSubBaseRec.Code)
	require.NoError(t, json.Unmarshal(validSubBaseRec.Body.Bytes(), &genDTO))
	_, subBaseErr := sub.ValidateBaseURL(genDTO.SubBaseURL)
	require.NoError(t, subBaseErr)
}

func TestProvidersCatalogAndPluginProviderFlow(t *testing.T) {
	pluginDir := sharedServerPluginsDir(t)

	reg := ipmgmt.NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(context.Background(), pluginDir))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
	})
	sess := env.fastLogin(t)

	// Unauthenticated catalog access fails closed.
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, "/api/v1/providers/catalog", nil, nil).Code)
	require.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodPost, "/api/v1/providers/catalog", map[string]any{}, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/providers/catalog?category=bad", nil, sess).Code)

	catRec := env.doReq(http.MethodGet, "/api/v1/providers/catalog", nil, sess)
	require.Equal(t, http.StatusOK, catRec.Code)
	var cat ListEnvelope[ProviderDescriptorDTO]
	require.NoError(t, json.Unmarshal(catRec.Body.Bytes(), &cat))
	require.Len(t, cat.Items, 5)
	for _, item := range cat.Items {
		assert.NotEqual(t, "manual", item.Kind)
	}

	dnsCatRec := env.doReq(http.MethodGet, "/api/v1/providers/catalog?category=dns", nil, sess)
	require.Equal(t, http.StatusOK, dnsCatRec.Code)
	var dnsCat ListEnvelope[ProviderDescriptorDTO]
	require.NoError(t, json.Unmarshal(dnsCatRec.Body.Bytes(), &dnsCat))
	require.Len(t, dnsCat.Items, 2)

	// Create VM and DNS plugin providers and verify secret values are never leaked while public_config exposes non-secret keys.
	vmSecret := "super-secret-plugin-vm-token"
	vmRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "my-example-vm",
		"kind":   "example-vm",
		"config": map[string]string{"api_token": vmSecret, "region": "eu-central"},
	}, sess)
	require.Equal(t, http.StatusCreated, vmRec.Code)
	assertNoSecretLeak(t, "POST plugin vm provider", vmRec.Body.String(), vmSecret)

	var vmDTO ProviderDTO
	require.NoError(t, json.Unmarshal(vmRec.Body.Bytes(), &vmDTO))
	assert.Equal(t, "example-vm", vmDTO.Kind)
	assert.Equal(t, "vm", vmDTO.Category)
	assert.Equal(t, []string{"api_token", "region"}, vmDTO.ConfiguredKeys)
	assert.Equal(t, map[string]string{"region": "eu-central"}, vmDTO.PublicConfig)

	dnsRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "my-example-dns",
		"kind":   "example-dns",
		"config": map[string]string{"api_token": "dns-tok", "zone_id": "zone-1"},
	}, sess)
	require.Equal(t, http.StatusCreated, dnsRec.Code)
	var dnsDTO ProviderDTO
	require.NoError(t, json.Unmarshal(dnsRec.Body.Bytes(), &dnsDTO))
	assert.Equal(t, "dns", dnsDTO.Category)
	assert.Equal(t, map[string]string{"zone_id": "zone-1"}, dnsDTO.PublicConfig)

	// Invalid config rejected by plugin validate action fails closed with 400.
	badRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "bad-example-vm",
		"kind":   "example-vm",
		"config": map[string]string{"api_token": "invalid-token"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badRec.Code)

	// Unknown kind fails closed with 400.
	unknownRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "unknown-prov",
		"kind": "no-such-plugin",
	}, sess)
	require.Equal(t, http.StatusBadRequest, unknownRec.Code)
}

func TestUTF8RuneCountValidationBoundaries(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	cyrillic := func(n int) string { return strings.Repeat("Б", n) } // 2 bytes per rune
	cjk := func(n int) string { return strings.Repeat("中", n) }      // 3 bytes per rune

	rawVLESS := "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com"

	// 1. Gateway create (fallback) & patch: MaxNameRunes = 128.
	gwBadCreate := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       cyrillic(129),
		"raw_config": rawVLESS,
	}, sess)
	assert.Equal(t, http.StatusBadRequest, gwBadCreate.Code)

	gwCreate := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       cyrillic(128),
		"raw_config": rawVLESS,
	}, sess)
	require.Equal(t, http.StatusCreated, gwCreate.Code, gwCreate.Body.String())
	var gwDTO GatewayDTO
	require.NoError(t, json.Unmarshal(gwCreate.Body.Bytes(), &gwDTO))
	assert.Equal(t, 128, utf8.RuneCountInString(gwDTO.Name))
	assert.Equal(t, cyrillic(128), gwDTO.Name)

	gwPath := "/api/v1/gateways/" + strconv.FormatInt(gwDTO.ID, 10)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, gwPath, map[string]any{
		"name": cjk(129),
	}, sess).Code)
	gwPatch := env.doReq(http.MethodPatch, gwPath, map[string]any{
		"name": cjk(128),
	}, sess)
	require.Equal(t, http.StatusOK, gwPatch.Code, gwPatch.Body.String())
	require.NoError(t, json.Unmarshal(gwPatch.Body.Bytes(), &gwDTO))
	assert.Equal(t, cjk(128), gwDTO.Name)

	// 3. Alert rule create & patch: 128 runes.
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         cyrillic(129),
		"metric":       "cpu_pct",
		"operator":     ">=",
		"threshold":    85.0,
		"duration_sec": 60,
		"severity":     "critical",
	}, sess).Code)
	ruleCreate := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         cyrillic(128),
		"metric":       "cpu_pct",
		"operator":     ">=",
		"threshold":    85.0,
		"duration_sec": 60,
		"severity":     "critical",
	}, sess)
	require.Equal(t, http.StatusCreated, ruleCreate.Code, ruleCreate.Body.String())
	var ruleDTO AlertRuleDTO
	require.NoError(t, json.Unmarshal(ruleCreate.Body.Bytes(), &ruleDTO))
	assert.Equal(t, cyrillic(128), ruleDTO.Name)

	rulePath := "/api/v1/alerts/rules/" + strconv.FormatInt(ruleDTO.ID, 10)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, rulePath, map[string]any{
		"name": cjk(129),
	}, sess).Code)
	rulePatch := env.doReq(http.MethodPatch, rulePath, map[string]any{
		"name": cjk(128),
	}, sess)
	require.Equal(t, http.StatusOK, rulePatch.Code, rulePatch.Body.String())
	require.NoError(t, json.Unmarshal(rulePatch.Body.Bytes(), &ruleDTO))
	assert.Equal(t, cjk(128), ruleDTO.Name)

	// 4. User create & patch: display_name (128), telegram_id (64), note (512),
	// plus initial_subscription name (64) & note (512).
	for _, tc := range []struct {
		label   string
		payload map[string]any
	}{
		{
			label: "display_name_129",
			payload: map[string]any{
				"username":     "utf8-bad-dn",
				"display_name": cyrillic(129),
			},
		},
		{
			label: "telegram_id_65",
			payload: map[string]any{
				"username":    "utf8-bad-tg",
				"telegram_id": cyrillic(65),
			},
		},
		{
			label: "note_513",
			payload: map[string]any{
				"username": "utf8-bad-note",
				"note":     cyrillic(513),
			},
		},
		{
			label: "initial_sub_name_65",
			payload: map[string]any{
				"username": "utf8-bad-subname",
				"initial_subscription": map[string]any{
					"name": cyrillic(65),
				},
			},
		},
		{
			label: "initial_sub_note_513",
			payload: map[string]any{
				"username": "utf8-bad-subnote",
				"initial_subscription": map[string]any{
					"name": "sub",
					"note": cyrillic(513),
				},
			},
		},
	} {
		rec := env.doReq(http.MethodPost, "/api/v1/users", tc.payload, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "%s: %s", tc.label, rec.Body.String())
	}

	userCreate := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "utf8-user",
		"display_name": cyrillic(128),
		"telegram_id":  cyrillic(64),
		"note":         cyrillic(512),
		"initial_subscription": map[string]any{
			"name": cyrillic(64),
			"note": cyrillic(512),
		},
	}, sess)
	require.Equal(t, http.StatusCreated, userCreate.Code, userCreate.Body.String())
	var userDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(userCreate.Body.Bytes(), &userDetail))
	assert.Equal(t, cyrillic(128), userDetail.DisplayName)
	assert.Equal(t, cyrillic(64), userDetail.TelegramID)
	assert.Equal(t, cyrillic(512), userDetail.Note)
	require.Len(t, userDetail.Subscriptions, 1)
	assert.Equal(t, cyrillic(64), userDetail.Subscriptions[0].Name)
	assert.Equal(t, cyrillic(512), userDetail.Subscriptions[0].Note)

	userPath := "/api/v1/users/" + strconv.FormatInt(userDetail.ID, 10)
	for _, bad := range []map[string]any{
		{"display_name": cjk(129)},
		{"telegram_id": cjk(65)},
		{"note": cjk(513)},
	} {
		assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, userPath, bad, sess).Code)
	}
	userPatch := env.doReq(http.MethodPatch, userPath, map[string]any{
		"display_name": cjk(128),
		"telegram_id":  cjk(64),
		"note":         cjk(512),
	}, sess)
	require.Equal(t, http.StatusOK, userPatch.Code, userPatch.Body.String())
	var patchedUser UserDTO
	require.NoError(t, json.Unmarshal(userPatch.Body.Bytes(), &patchedUser))
	assert.Equal(t, cjk(128), patchedUser.DisplayName)
	assert.Equal(t, cjk(64), patchedUser.TelegramID)
	assert.Equal(t, cjk(512), patchedUser.Note)

	// 5. Node create & patch: host_label_base (64 runes).
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "utf8-bad-node",
		"agent_addr":      "10.250.0.15:9223",
		"public_ipv4":     "198.51.100.15",
		"host_label_base": cyrillic(65),
	}, sess).Code)
	nodeCreate := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":            "utf8-good-node",
		"agent_addr":      "10.250.0.16:9223",
		"public_ipv4":     "198.51.100.16",
		"host_label_base": cyrillic(64),
	}, sess)
	require.Equal(t, http.StatusCreated, nodeCreate.Code, nodeCreate.Body.String())
	var nodeDTO NodeDTO
	require.NoError(t, json.Unmarshal(nodeCreate.Body.Bytes(), &nodeDTO))
	assert.Equal(t, cyrillic(64), nodeDTO.HostLabelBase)

	nodePath := "/api/v1/nodes/" + strconv.FormatInt(nodeDTO.ID, 10)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, nodePath, map[string]any{
		"host_label_base": cjk(65),
	}, sess).Code)
	nodePatch := env.doReq(http.MethodPatch, nodePath, map[string]any{
		"host_label_base": cjk(64),
	}, sess)
	require.Equal(t, http.StatusOK, nodePatch.Code, nodePatch.Body.String())
	require.NoError(t, json.Unmarshal(nodePatch.Body.Bytes(), &nodeDTO))
	assert.Equal(t, cjk(64), nodeDTO.HostLabelBase)

	// 6. Subscription create & patch: name (64 runes) & note (512 runes, trimmed before length check).
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": userDetail.ID,
		"name":    cyrillic(65),
	}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": userDetail.ID,
		"name":    "sub-bad-note",
		"note":    cyrillic(513),
	}, sess).Code)
	subCreate := env.doReq(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": userDetail.ID,
		"name":    "Ж" + cyrillic(63),
		"note":    cyrillic(512),
	}, sess)
	require.Equal(t, http.StatusCreated, subCreate.Code, subCreate.Body.String())
	var subDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(subCreate.Body.Bytes(), &subDTO))
	assert.Equal(t, "Ж"+cyrillic(63), subDTO.Name)
	assert.Equal(t, cyrillic(512), subDTO.Note)

	subPath := "/api/v1/subscriptions/" + strconv.FormatInt(subDTO.ID, 10)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, subPath, map[string]any{
		"name": cjk(65),
	}, sess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, subPath, map[string]any{
		"note": cjk(513),
	}, sess).Code)
	subPatch := env.doReq(http.MethodPatch, subPath, map[string]any{
		"name": cjk(64),
		"note": "  " + cyrillic(512) + "  ",
	}, sess)
	require.Equal(t, http.StatusOK, subPatch.Code, subPatch.Body.String())
	require.NoError(t, json.Unmarshal(subPatch.Body.Bytes(), &subDTO))
	assert.Equal(t, cjk(64), subDTO.Name)
	assert.Equal(t, cyrillic(512), subDTO.Note)
	assert.Equal(t, 512, utf8.RuneCountInString(subDTO.Note))
}

func TestGatewaysVMessSkipCertVerifyValidation(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	const testUUID = "11111111-2222-4333-8444-555555555555"
	makeVMess := func(skipCertVerify bool) string {
		payload, err := json.Marshal(map[string]any{
			"v":                "2",
			"ps":               "Example VMess",
			"add":              "203.0.113.25",
			"port":             "1270",
			"id":               testUUID,
			"aid":              "0",
			"scy":              "auto",
			"net":              "tcp",
			"type":             "none",
			"host":             "",
			"path":             "",
			"tls":              "tls",
			"sni":              "node.example.com",
			"alpn":             "",
			"skip-cert-verify": skipCertVerify,
		})
		require.NoError(t, err)
		return "vmess://" + base64.StdEncoding.EncodeToString(payload)
	}

	rec := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "vmess-insecure",
		"raw_config": makeVMess(true),
	}, sess)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errEnv))
	assert.Equal(t, "bad_request", errEnv.Code)
	assert.Equal(t, "insecure TLS certificate verification bypass is forbidden", errEnv.Error)
	assert.NotContains(t, rec.Body.String(), testUUID)

	rec = env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "vmess-safe",
		"raw_config": makeVMess(false),
	}, sess)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), testUUID)
	var gw GatewayDTO
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &gw))
	assert.Equal(t, "vmess", gw.Protocol)
	var summary upstream.Summary
	require.NoError(t, json.Unmarshal(gw.Summary, &summary))
	assert.Equal(t, "tls", summary.Security)
	assert.Equal(t, "tcp", summary.Transport)
	assert.Equal(t, "node.example.com", summary.SNI)
}

func TestAlertRulesBuiltinProtectionAndEventsFiltering(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "edge-alerts",
		AgentAddr:  "10.250.0.40:9223",
		PublicIPv4: "198.51.100.40",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	// 1. Seeded built-in rules expose is_builtin=true and non-nil builtin_key; custom rule has false/nil.
	listRec := env.doReq(http.MethodGet, "/api/v1/alerts/rules", nil, sess)
	require.Equal(t, http.StatusOK, listRec.Code)
	var rulesList struct {
		Items []AlertRuleDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &rulesList))
	require.Len(t, rulesList.Items, 9)

	builtin := rulesList.Items[0]
	assert.True(t, builtin.IsBuiltin)
	require.NotNil(t, builtin.BuiltinKey)
	assert.NotEmpty(t, *builtin.BuiltinKey)

	// 2. PATCH built-in rule toggles enabled and preserves is_builtin + builtin_key.
	patchRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+strconv.FormatInt(builtin.ID, 10), map[string]any{
		"enabled": false,
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code, patchRec.Body.String())
	var patchedBuiltin AlertRuleDTO
	require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &patchedBuiltin))
	assert.False(t, patchedBuiltin.Enabled)
	assert.True(t, patchedBuiltin.IsBuiltin)
	require.NotNil(t, patchedBuiltin.BuiltinKey)
	assert.Equal(t, *builtin.BuiltinKey, *patchedBuiltin.BuiltinKey)

	// 3. DELETE built-in rule returns 409 Conflict.
	delRec := env.doReq(http.MethodDelete, "/api/v1/alerts/rules/"+strconv.FormatInt(builtin.ID, 10), nil, sess)
	require.Equal(t, http.StatusConflict, delRec.Code, delRec.Body.String())
	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(delRec.Body.Bytes(), &errEnv))
	assert.Equal(t, "conflict", errEnv.Code)

	// 4. PATCH muted_until: null clears rule-wide alert_mutes as well.
	require.NoError(t, env.st.CreateAlertMute(ctx, &store.AlertMute{
		RuleID:     &builtin.ID,
		Mode:       store.AlertMuteModeDuration,
		MutedUntil: ptrTime(env.currentTime().Add(time.Hour)),
		Reason:     "legacy clear test",
		CreatedBy:  "admin",
	}))
	unmuteRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+strconv.FormatInt(builtin.ID, 10), map[string]any{
		"muted_until": nil,
	}, sess)
	require.Equal(t, http.StatusOK, unmuteRec.Code, unmuteRec.Body.String())
	mutesLeft, err := env.st.ListAlertMutes(ctx, true, env.currentTime())
	require.NoError(t, err)
	assert.Empty(t, mutesLeft)

	// 5. Custom rule has is_builtin=false and builtin_key=nil.
	customRec := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "Custom Rule",
		"metric":       "cpu_pct",
		"operator":     ">",
		"threshold":    75,
		"duration_sec": 0,
		"severity":     "warning",
	}, sess)
	require.Equal(t, http.StatusCreated, customRec.Code)
	var customRule AlertRuleDTO
	require.NoError(t, json.Unmarshal(customRec.Body.Bytes(), &customRule))
	assert.False(t, customRule.IsBuiltin)
	assert.Nil(t, customRule.BuiltinKey)

	// 6. Seed 1 rule firing event and 1 webhook event -> verify source filtering, rule_id=null, meta, and metrics/summary count.
	now := env.currentTime()
	require.NoError(t, env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID:   customRule.ID,
		NodeID:   &node.ID,
		Source:   store.AlertSourceRule,
		RuleName: customRule.Name,
		Severity: customRule.Severity,
		State:    metrics.AlertStateFiring,
		Value:    88.0,
		Message:  "cpu > 75",
		FiredAt:  now,
	}))
	require.NoError(t, env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID:     0,
		NodeID:     &node.ID,
		Source:     store.AlertSourceWebhook,
		RuleName:   "security:ssh_login",
		Severity:   metrics.SeverityWarning,
		State:      metrics.AlertStateResolved,
		Value:      1,
		Message:    "ssh login",
		MetaJSON:   `{"event_type":"ssh_login","remote_ip":"198.51.100.42"}`,
		FiredAt:    now,
		ResolvedAt: &now,
	}))

	// Invalid source -> 400.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/alerts/events?source=unknown", nil, sess).Code)

	// Webhook filter returns rule_id: null and non-nil meta map.
	whEventsRec := env.doReq(http.MethodGet, "/api/v1/alerts/events?source=webhook", nil, sess)
	require.Equal(t, http.StatusOK, whEventsRec.Code)
	assert.Contains(t, whEventsRec.Body.String(), `"rule_id":null`)
	var whList struct {
		Items []AlertEventDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(whEventsRec.Body.Bytes(), &whList))
	require.Len(t, whList.Items, 1)
	assert.Nil(t, whList.Items[0].RuleID)
	assert.Equal(t, store.AlertSourceWebhook, whList.Items[0].Source)
	assert.Equal(t, "198.51.100.42", whList.Items[0].Meta["remote_ip"])

	// Rule filter excludes webhook events; metrics/summary counts only firing rule events.
	ruleEventsRec := env.doReq(http.MethodGet, "/api/v1/alerts/events?source=rule", nil, sess)
	require.Equal(t, http.StatusOK, ruleEventsRec.Code)
	var ruleEventsList struct {
		Items []AlertEventDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(ruleEventsRec.Body.Bytes(), &ruleEventsList))
	require.Len(t, ruleEventsList.Items, 1)
	require.NotNil(t, ruleEventsList.Items[0].RuleID)
	assert.Equal(t, customRule.ID, *ruleEventsList.Items[0].RuleID)
	assert.NotNil(t, ruleEventsList.Items[0].Meta)

	sumRec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	require.Equal(t, http.StatusOK, sumRec.Code)
	var sum MetricsSummaryResponse
	require.NoError(t, json.Unmarshal(sumRec.Body.Bytes(), &sum))
	assert.Equal(t, 1, sum.ActiveAlertsCount)
}

func TestAlertMutesEndpointsLifecycleAndValidation(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "edge-mute",
		AgentAddr:  "10.250.0.41:9223",
		PublicIPv4: "198.51.100.41",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	rules, err := env.st.ListAlertRules(ctx, false)
	require.NoError(t, err)
	require.NotEmpty(t, rules)
	rule := rules[0]

	// Auth & CSRF guards.
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, "/api/v1/alerts/mutes", nil, nil).Code)
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{"rule_id": rule.ID, "preset": "15m"}, nil).Code)
	require.Equal(t, http.StatusForbidden, env.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{"rule_id": rule.ID, "preset": "15m"}, sess, map[string]string{
		auth.CSRFHeaderName: "wrong-csrf",
	}).Code)

	// Invalid payloads -> 400.
	invalidPayloads := []map[string]any{
		{"preset": "15m"}, // neither rule_id nor node_id
		{"rule_id": 0, "preset": "15m"},
		{"node_id": -1, "preset": "15m"},
		{"rule_id": rule.ID, "preset": "5m"},
		{"rule_id": rule.ID, "preset": "1h", "duration_sec": 60},
		{"rule_id": rule.ID, "preset": "until_resolved", "until": env.currentTime().Add(time.Hour).Format(time.RFC3339)},
		{"rule_id": rule.ID, "preset": "custom"},
		{"rule_id": rule.ID, "preset": "custom", "duration_sec": 60, "until": env.currentTime().Add(time.Hour).Format(time.RFC3339)},
		{"rule_id": rule.ID, "preset": "custom", "duration_sec": 0},
		{"rule_id": rule.ID, "preset": "custom", "duration_sec": 2592001},
		{"rule_id": rule.ID, "preset": "custom", "until": env.currentTime().Add(-time.Minute).Format(time.RFC3339)},
		{"rule_id": rule.ID, "preset": "custom", "until": env.currentTime().Add(31 * 24 * time.Hour).Format(time.RFC3339)},
		{"rule_id": rule.ID, "preset": "15m", "reason": "bad\nreason"},
		{"rule_id": rule.ID, "preset": "15m", "reason": strings.Repeat("a", 257)},
		{"rule_id": rule.ID, "preset": "15m", "unknown_field": true},
	}
	for i, payload := range invalidPayloads {
		rec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", payload, sess)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "case %d (%v) should return 400, got %d: %s", i, payload, rec.Code, rec.Body.String())
	}

	// Missing rule/node -> 404.
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{"rule_id": 999999, "preset": "15m"}, sess).Code)
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{"node_id": 999999, "preset": "15m"}, sess).Code)

	// Create fixed presets, until_resolved, and custom presets.
	for _, preset := range []string{"15m", "1h", "8h", "24h"} {
		rec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
			"rule_id": rule.ID,
			"node_id": node.ID,
			"preset":  preset,
			"reason":  "maintenance " + preset,
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var dto AlertMuteDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		assert.Equal(t, store.AlertMuteModeDuration, dto.Mode)
		assert.Equal(t, rule.Name, dto.RuleName)
		assert.Equal(t, node.Name, dto.NodeName)
		require.NotNil(t, dto.MutedUntil)
	}

	untilResolvedRec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"node_id": node.ID,
		"preset":  "until_resolved",
		"reason":  "waiting on kernel patch",
	}, sess)
	require.Equal(t, http.StatusCreated, untilResolvedRec.Code)
	var urDTO AlertMuteDTO
	require.NoError(t, json.Unmarshal(untilResolvedRec.Body.Bytes(), &urDTO))
	assert.Equal(t, store.AlertMuteModeUntilResolved, urDTO.Mode)
	assert.Nil(t, urDTO.MutedUntil)

	customDurRec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"rule_id":      rule.ID,
		"preset":       "custom",
		"duration_sec": 300,
	}, sess)
	require.Equal(t, http.StatusCreated, customDurRec.Code)
	var customDurDTO AlertMuteDTO
	require.NoError(t, json.Unmarshal(customDurRec.Body.Bytes(), &customDurDTO))

	// Also set legacy alert_rules.muted_until and verify deleting the last rule-wide mute clears it.
	legacyUntil := env.currentTime().Add(2 * time.Hour)
	require.NoError(t, env.st.SetAlertRuleMute(ctx, rule.ID, &legacyUntil))

	customUntilRec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"rule_id": rule.ID,
		"preset":  "custom",
		"until":   env.currentTime().Add(2 * time.Hour).Format(time.RFC3339),
	}, sess)
	require.Equal(t, http.StatusCreated, customUntilRec.Code)
	var customUntilDTO AlertMuteDTO
	require.NoError(t, json.Unmarshal(customUntilRec.Body.Bytes(), &customUntilDTO))

	// Delete one rule-wide mute while another remains active -> legacy muted_until stays set.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/alerts/mutes/"+strconv.FormatInt(customDurDTO.ID, 10), nil, sess).Code)
	afterFirstDel, err := env.st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.NotNil(t, afterFirstDel.MutedUntil)

	// Delete the last remaining rule-wide mute -> legacy muted_until is cleared.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/alerts/mutes/"+strconv.FormatInt(customUntilDTO.ID, 10), nil, sess).Code)
	afterLastDel, err := env.st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.Nil(t, afterLastDel.MutedUntil)

	// Deleting missing mute -> 404.
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodDelete, "/api/v1/alerts/mutes/999999", nil, sess).Code)

	// Advance clock by 25h -> all duration mutes expire, only until_resolved remains in GET /api/v1/alerts/mutes.
	env.advance(25 * time.Hour)
	sess = env.fastLogin(t)
	activeRec := env.doReq(http.MethodGet, "/api/v1/alerts/mutes", nil, sess)
	require.Equal(t, http.StatusOK, activeRec.Code)
	var activeList struct {
		Items []AlertMuteDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(activeRec.Body.Bytes(), &activeList))
	require.Len(t, activeList.Items, 1)
	assert.Equal(t, urDTO.ID, activeList.Items[0].ID)

	// Audit log contains alert_mute.create and alert_mute.delete.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=20", nil, sess)
	require.Equal(t, http.StatusOK, auditRec.Code)
	assert.Contains(t, auditRec.Body.String(), "alert_mute.create")
	assert.Contains(t, auditRec.Body.String(), "alert_mute.delete")
}

func TestSecurityWebhookEndpointAuthSanitizationRateLimitAndMutes(t *testing.T) {
	// 1. Disabled by default -> status shows enabled=false with zero secrets; POST returns 503.
	disabledEnv := newTestEnv(t)
	disabledSess := disabledEnv.fastLogin(t)
	statusRec := disabledEnv.doReq(http.MethodGet, "/api/v1/alerts/webhook/security/status", nil, disabledSess)
	require.Equal(t, http.StatusOK, statusRec.Code)
	var disabledStatus SecurityWebhookStatusDTO
	require.NoError(t, json.Unmarshal(statusRec.Body.Bytes(), &disabledStatus))
	assert.False(t, disabledStatus.Enabled)
	assert.Equal(t, "/api/v1/alerts/webhook/security", disabledStatus.EndpointPath)
	assert.Equal(t, maxSecurityWebhookBodyBytes, disabledStatus.MaxBodyBytes)
	assert.Equal(t, config.DefaultSecurityWebhookRateLimitPerMin, disabledStatus.RateLimitPerMin)

	// Method check precedes disabled check (405 + Allow: POST).
	getMethodRec := disabledEnv.doReq(http.MethodGet, "/api/v1/alerts/webhook/security", nil, nil)
	require.Equal(t, http.StatusMethodNotAllowed, getMethodRec.Code)
	assert.Equal(t, http.MethodPost, getMethodRec.Header().Get("Allow"))

	disabledPostRec := disabledEnv.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"host":       "edge-1",
	}, nil, map[string]string{
		"Authorization": "Bearer any-token",
	})
	require.Equal(t, http.StatusServiceUnavailable, disabledPostRec.Code)

	// 2. Enabled webhook with dedicated rate limit (2/min), constant-time auth, validation, mute & notifier.
	const webhookSecret = "super-secret-webhook-token-123456"
	mockNotifier := NewMockAlertNotifier(t)

	whCfg := config.SecurityWebhookConfig{
		Enabled:         true,
		SecretFile:      "/etc/waygate/security-webhook.secret",
		RateLimitPerMin: 2,
	}
	whCfg.SetSecret(webhookSecret)

	env := newTestEnv(t, func(cfg *Config) {
		cfg.AlertNotifier = mockNotifier
		cfg.SecurityWebhook = whCfg
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "edge-sec",
		AgentAddr:  "10.250.0.42:9223",
		PublicIPv4: "198.51.100.42",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	// Status leaks neither secret nor secret_file path.
	enStatusRec := env.doReq(http.MethodGet, "/api/v1/alerts/webhook/security/status", nil, sess)
	require.Equal(t, http.StatusOK, enStatusRec.Code)
	assertNoSecretLeak(t, "webhook status", enStatusRec.Body.String(), webhookSecret, "/etc/waygate/security-webhook.secret")
	var enStatus SecurityWebhookStatusDTO
	require.NoError(t, json.Unmarshal(enStatusRec.Body.Bytes(), &enStatus))
	assert.True(t, enStatus.Enabled)
	assert.Equal(t, 2, enStatus.RateLimitPerMin)

	// Helper for unauthenticated machine POST (no cookie, no CSRF, no Origin).
	postWebhook := func(remoteAddr string, rawBody []byte, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8090/api/v1/alerts/webhook/security", bytes.NewReader(rawBody))
		req.RemoteAddr = remoteAddr
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			if v == "" {
				req.Header.Del(k)
			} else {
				req.Header.Set(k, v)
			}
		}
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	// Auth failure cases -> 401 (use distinct RFC 5737 source IPs so rate limiter isn't tripped yet).
	validBody := []byte(`{"event_type":"ssh_login","host":"edge-sec.example.com","node":"edge-sec","username":"ops","remote_ip":"198.51.100.77","severity":"warning","message":"SSH login accepted","meta":{"service":"sshd"}}`)
	authFailures := []map[string]string{
		{},
		{"Authorization": "Basic dXNlcjpwYXNz"},
		{"Authorization": "Bearer "},
		{"Authorization": "Bearer wrong-token"},
		{"X-Waygate-Webhook-Token": "wrong-token"},
		{"Authorization": "Bearer " + webhookSecret, "X-Waygate-Webhook-Token": "different"},
	}
	for i, hdrs := range authFailures {
		rec := postWebhook("192.0.2."+strconv.Itoa(10+i)+":5000", validBody, hdrs)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "auth failure case %d body=%s", i, rec.Body.String())
		assertNoSecretLeak(t, "webhook auth failure", rec.Body.String(), webhookSecret)
	}

	// Non-JSON Content-Type -> 415.
	ctRec := postWebhook("192.0.2.30:5000", validBody, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
		"Content-Type":  "text/plain",
	})
	require.Equal(t, http.StatusUnsupportedMediaType, ctRec.Code)

	// Oversized body (> 16 KiB) -> 413.
	bigBody := []byte(`{"event_type":"ssh_login","host":"edge-sec","message":"` + strings.Repeat("x", maxSecurityWebhookBodyBytes+64) + `"}`)
	bigRec := postWebhook("192.0.2.31:5000", bigBody, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusRequestEntityTooLarge, bigRec.Code)

	// Validation & sanitization failures -> 400.
	badBodies := []string{
		`{"event_type":"","host":"edge-sec"}`,
		`{"event_type":"ssh login","host":"edge-sec"}`,
		`{"event_type":"ssh_login"}`,
		`{"event_type":"ssh_login","host":"edge-sec\nInjected: true"}`,
		`{"event_type":"ssh_login","node":"edge-sec\r"}`,
		`{"event_type":"ssh_login","host":"Bearer secret-host-token"}`,
		`{"event_type":"ssh_login","host":"api_key=host-key"}`,
		`{"event_type":"ssh_login","node":"Bearer secret-node-token"}`,
		`{"event_type":"ssh_login","node":"https://user:pass@example.com/hook"}`,
		`{"event_type":"ssh_login","host":"edge-sec","username":"ops\x00"}`,
		`{"event_type":"ssh_login","host":"edge-sec","username":"Bearer secret-user-token"}`,
		`{"event_type":"ssh_login","host":"edge-sec","username":"password=hunter2"}`,
		`{"event_type":"ssh_login","host":"edge-sec","username":"Bearer%20encoded-secret"}`,
		`{"event_type":"ssh_login","host":"edge-sec","remote_ip":"not-an-ip"}`,
		`{"event_type":"ssh_login","host":"edge-sec","remote_ip":"fe80::1%eth0"}`,
		`{"event_type":"ssh_login","host":"edge-sec","severity":"fatal"}`,
		`{"event_type":"ssh_login","host":"edge-sec","message":"` + strings.Repeat("m", 513) + `"}`,
		`{"event_type":"ssh_login","host":"edge-sec","meta":{"token":"abc"}}`,
		`{"event_type":"ssh_login","host":"edge-sec","meta":{"detail":"Bearer leak"}}`,
		`{"event_type":"ssh_login","host":"edge-sec","meta":{"k":"bad\nval"}}`,
		`{"event_type":"ssh_login","host":"edge-sec","extra_field":"nope"}`,
	}
	for i, b := range badBodies {
		rec := postWebhook("192.0.2."+strconv.Itoa(40+i)+":5000", []byte(b), map[string]string{
			"X-Waygate-Webhook-Token": webhookSecret,
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code, "bad body %d (%s) got %d: %s", i, b, rec.Code, rec.Body.String())
	}

	// Valid request #1 via Authorization: Bearer (unmuted) -> 202 + SendAlert called.
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev metrics.AlertEvent) bool {
		return ev.RuleID == 0 && ev.RuleName == "security:ssh_login" && ev.NodeName == "edge-sec" && ev.NodeID != nil && *ev.NodeID == node.ID
	})).Return(nil).Once()

	okRec1 := postWebhook("192.0.2.100:5000", validBody, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, okRec1.Code, okRec1.Body.String())
	var whResp1 SecurityWebhookEventResponse
	require.NoError(t, json.Unmarshal(okRec1.Body.Bytes(), &whResp1))
	assert.True(t, whResp1.OK)
	assert.Positive(t, whResp1.EventID)
	assert.False(t, whResp1.Muted)

	// Mute the node via flexible mute API -> valid request #2 via X-Waygate-Webhook-Token returns muted=true and suppresses SendAlert!
	muteRec := env.doReq(http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"node_id": node.ID,
		"preset":  "15m",
		"reason":  "suppress webhook test",
	}, sess)
	require.Equal(t, http.StatusCreated, muteRec.Code)

	okRec2 := postWebhook("192.0.2.100:5001", []byte(`{"event_type":"sudo.exec","host":"edge-sec","remote_ip":"::ffff:198.51.100.88"}`), map[string]string{
		"X-Waygate-Webhook-Token": webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, okRec2.Code, okRec2.Body.String())
	var whResp2 SecurityWebhookEventResponse
	require.NoError(t, json.Unmarshal(okRec2.Body.Bytes(), &whResp2))
	assert.True(t, whResp2.OK)
	assert.True(t, whResp2.Muted)

	// 3rd request from 192.0.2.100 within same minute hits dedicated rate limit (429 + Retry-After).
	rlRec := postWebhook("192.0.2.100:5002", validBody, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusTooManyRequests, rlRec.Code)
	assert.NotEmpty(t, rlRec.Header().Get("Retry-After"))

	// Auth endpoints use separate rateLimiter and are NOT blocked by webhookLimiter exhaustion.
	assert.Equal(t, http.StatusOK, env.doReqWithHeaders(http.MethodGet, "/api/v1/health", nil, nil, map[string]string{
		"X-Real-IP": "192.0.2.100",
	}).Code)

	// Verify stored events (including normalized IPv4-mapped IPv6) and audit log contain zero secrets.
	eventsRec := env.doReq(http.MethodGet, "/api/v1/alerts/events?source=webhook", nil, sess)
	require.Equal(t, http.StatusOK, eventsRec.Code)
	assertNoSecretLeak(t, "webhook events", eventsRec.Body.String(), webhookSecret)
	var evList struct {
		Items []AlertEventDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(eventsRec.Body.Bytes(), &evList))
	require.Len(t, evList.Items, 2)
	assert.Equal(t, "198.51.100.88", evList.Items[0].Meta["remote_ip"])
	assert.Nil(t, evList.Items[0].RuleID)

	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=20", nil, sess)
	require.Equal(t, http.StatusOK, auditRec.Code)
	assertNoSecretLeak(t, "webhook audit", auditRec.Body.String(), webhookSecret)
	assert.Contains(t, auditRec.Body.String(), "security.webhook.event")
	assert.Contains(t, auditRec.Body.String(), "webhook:security")

	// Message containing secret-like content remains accepted (202) and is redacted when broadcast via SSE.
	msgRec := postWebhook("192.0.2.101:5000", []byte(`{"event_type":"v1:ssh_login","host":"edge-sec","message":"Bearer msg-secret"}`), map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, msgRec.Code, msgRec.Body.String())
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func TestPatchNodeStructuralChangeTriggersSync(t *testing.T) {
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	// Create two enabled nodes: entry-sync and exit-sync.
	createNode := func(name, agentAddr, ipv4 string) NodeDTO {
		t.Helper()
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        name,
			"agent_addr":  agentAddr,
			"public_ipv4": ipv4,
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var dto NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		return dto
	}

	entry := createNode("entry-sync", "10.250.0.41:9223", "192.0.2.41")
	exit := createNode("exit-sync", "10.250.0.42:9223", "198.51.100.42")
	entryIDStr := strconv.FormatInt(entry.ID, 10)
	exitIDStr := strconv.FormatInt(exit.ID, 10)

	// 1. Non-structural PATCH (host_label_base) must NOT call SyncNode or ReconcileCluster.
	nonStructRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+entryIDStr, map[string]any{
		"host_label_base": "Edge-Label",
	}, sess)
	require.Equal(t, http.StatusOK, nonStructRec.Code, nonStructRec.Body.String())
	assert.Empty(t, nonStructRec.Header().Get("X-Waygate-Sync-Warning"))

	// 2. Structural local PATCH (client_transport xhttp -> vision) triggers SyncNode(entry.ID).
	nc.EXPECT().SyncNode(mock.Anything, entry.ID).Return("sha256:vision-synced", nil).Once()
	transportRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+entryIDStr, map[string]any{
		"client_transport": "vision",
	}, sess)
	require.Equal(t, http.StatusOK, transportRec.Code, transportRec.Body.String())
	assert.Empty(t, transportRec.Header().Get("X-Waygate-Sync-Warning"))
	var updatedEntry NodeDTO
	require.NoError(t, json.Unmarshal(transportRec.Body.Bytes(), &updatedEntry))
	assert.Equal(t, "vision", updatedEntry.ClientTransport)

	// 3. Sync failure on structural PATCH persists DB update, returns 200 OK, sets sanitized X-Waygate-Sync-Warning.
	nc.EXPECT().SyncNode(mock.Anything, entry.ID).Return("", errors.New("Bearer leaked-agent-secret-canary")).Once()
	failSyncRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+entryIDStr, map[string]any{
		"cover_tls_port": 9445,
	}, sess)
	require.Equal(t, http.StatusOK, failSyncRec.Code, failSyncRec.Body.String())
	assert.Equal(t, "node config sync failed", failSyncRec.Header().Get("X-Waygate-Sync-Warning"))
	assert.NotContains(t, failSyncRec.Header().Get("X-Waygate-Sync-Warning"), "leaked-agent-secret-canary")
	var persistedEntry NodeDTO
	require.NoError(t, json.Unmarshal(failSyncRec.Body.Bytes(), &persistedEntry))
	assert.Equal(t, 9445, persistedEntry.CoverTLSPort)

	// 4. Seed enabled 2-hop chain (entry -> exit). Updating transit-facing public_ipv4 on downstream exit
	// triggers ReconcileCluster so both exit and upstream entry converge cleanly.
	require.NoError(t, env.st.CreateChain(context.Background(), &store.Chain{
		Name:       "entry-to-exit",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &entry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, NodeID: &exit.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555555"},
		},
	}))

	nc.EXPECT().ReconcileCluster(mock.Anything).Return(nil).Once()
	downstreamRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitIDStr, map[string]any{
		"public_ipv4": "198.51.100.99",
	}, sess)
	require.Equal(t, http.StatusOK, downstreamRec.Code, downstreamRec.Body.String())
	assert.Empty(t, downstreamRec.Header().Get("X-Waygate-Sync-Warning"))
	var updatedExit NodeDTO
	require.NoError(t, json.Unmarshal(downstreamRec.Body.Bytes(), &updatedExit))
	assert.Equal(t, "198.51.100.99", updatedExit.PublicIPv4)

	// 5. Updating transit_transport on downstream chain hop (exit, hop_order > 0) MUST trigger
	// ReconcileCluster so both exit's transit inbound and upstream entry's outbound update together.
	nc.EXPECT().ReconcileCluster(mock.Anything).Return(nil).Once()
	downstreamTTRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitIDStr, map[string]any{
		"transit_transport": "vision",
	}, sess)
	require.Equal(t, http.StatusOK, downstreamTTRec.Code, downstreamTTRec.Body.String())
	assert.Empty(t, downstreamTTRec.Header().Get("X-Waygate-Sync-Warning"))
	var updatedExitTT NodeDTO
	require.NoError(t, json.Unmarshal(downstreamTTRec.Body.Bytes(), &updatedExitTT))
	assert.Equal(t, "vision", updatedExitTT.TransitTransport)

	// 6. Updating transit_transport on an entry-only node (not a downstream hop) triggers SyncNode(entry.ID).
	nc.EXPECT().SyncNode(mock.Anything, entry.ID).Return("sha256:entry-tt-synced", nil).Once()
	entryTTRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+entryIDStr, map[string]any{
		"transit_transport": "vision",
	}, sess)
	require.Equal(t, http.StatusOK, entryTTRec.Code, entryTTRec.Body.String())
	assert.Empty(t, entryTTRec.Header().Get("X-Waygate-Sync-Warning"))
	var updatedEntryTT NodeDTO
	require.NoError(t, json.Unmarshal(entryTTRec.Body.Bytes(), &updatedEntryTT))
	assert.Equal(t, "vision", updatedEntryTT.TransitTransport)

	// 7. Updating local client_transport on downstream exit still triggers local SyncNode(exit.ID) only.
	nc.EXPECT().SyncNode(mock.Anything, exit.ID).Return("sha256:exit-ct-synced", nil).Once()
	exitCTRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitIDStr, map[string]any{
		"client_transport": "vision",
	}, sess)
	require.Equal(t, http.StatusOK, exitCTRec.Code, exitCTRec.Body.String())
	assert.Empty(t, exitCTRec.Header().Get("X-Waygate-Sync-Warning"))
	var updatedExitCT NodeDTO
	require.NoError(t, json.Unmarshal(exitCTRec.Body.Bytes(), &updatedExitCT))
	assert.Equal(t, "vision", updatedExitCT.ClientTransport)
}

func TestHandlePatchNodeRejectsClearingIPv6UsedAsSenderHop(t *testing.T) {
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	createDualStackNode := func(name, agentAddr, ipv4, ipv6 string) NodeDTO {
		t.Helper()
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        name,
			"agent_addr":  agentAddr,
			"public_ipv4": ipv4,
			"public_ipv6": ipv6,
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var dto NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		return dto
	}

	entry := createDualStackNode("v6-entry", "10.250.0.51:9223", "192.0.2.51", "2001:db8::51")
	mid := createDualStackNode("v6-mid", "10.250.0.52:9223", "198.51.100.52", "2001:db8::52")
	exit := createDualStackNode("v6-exit", "10.250.0.53:9223", "203.0.113.53", "2001:db8::53")
	gwEntry := createDualStackNode("v6-gw-entry", "10.250.0.54:9223", "192.0.2.54", "2001:db8::54")

	// 1. hop 0 (entry) -> ipv6 -> hop 1 (exit): clearing public_ipv6 on entry must fail closed (409).
	directV6Chain := &store.Chain{
		Name:       "entry-v6-exit",
		EntryPort:  443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: xray.TransitFamilyIPv6, TransitUUID: "11111111-2222-4333-8444-555555555561"},
		},
	}
	require.NoError(t, env.st.CreateChain(context.Background(), directV6Chain))

	rec1 := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(entry.ID, 10), map[string]any{
		"public_ipv6": "",
	}, sess)
	require.Equal(t, http.StatusConflict, rec1.Code, rec1.Body.String())
	assert.Contains(t, rec1.Body.String(), "public_ipv6")
	assert.Contains(t, rec1.Body.String(), "entry-v6-exit")
	persistedEntry, err := env.st.GetNodeByID(context.Background(), entry.ID)
	require.NoError(t, err)
	assert.Equal(t, "2001:db8::51", persistedEntry.PublicIPv6)

	// 2. intermediate hop 1 (mid) -> ipv6 -> hop 2 (exit): clearing public_ipv6 on mid must fail closed (409).
	midV6Chain := &store.Chain{
		Name:       "entry-mid-v6-exit",
		EntryPort:  8443,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &mid.ID, TransitFamily: xray.TransitFamilyIPv4, TransitUUID: "11111111-2222-4333-8444-555555555562"},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: xray.TransitFamilyIPv6, TransitUUID: "11111111-2222-4333-8444-555555555563"},
		},
	}
	require.NoError(t, env.st.CreateChain(context.Background(), midV6Chain))

	rec2 := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(mid.ID, 10), map[string]any{
		"public_ipv6": "",
	}, sess)
	require.Equal(t, http.StatusConflict, rec2.Code, rec2.Body.String())
	assert.Contains(t, rec2.Body.String(), "public_ipv6")
	assert.Contains(t, rec2.Body.String(), "entry-mid-v6-exit")
	persistedMid, err := env.st.GetNodeByID(context.Background(), mid.ID)
	require.NoError(t, err)
	assert.Equal(t, "2001:db8::52", persistedMid.PublicIPv6)

	// 3. node (gwEntry) -> gateway -> ipv6 node (exit): clearing public_ipv6 on gwEntry is allowed (200 OK).
	gwRec := env.doReq(http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "v6-bridge-gw",
		"raw_config": "socks5://198.51.100.91:1080",
	}, sess)
	require.Equal(t, http.StatusCreated, gwRec.Code, gwRec.Body.String())
	var createdGW GatewayDTO
	require.NoError(t, json.Unmarshal(gwRec.Body.Bytes(), &createdGW))

	gwBridgeChain := &store.Chain{
		Name:       "node-gw-v6-exit",
		EntryPort:  8445,
		EgressMode: xray.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &gwEntry.ID, TransitFamily: xray.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindGateway, GatewayID: &createdGW.ID, TransitFamily: xray.TransitFamilyAuto},
			{HopOrder: 2, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: xray.TransitFamilyIPv6, TransitUUID: "11111111-2222-4333-8444-555555555564"},
		},
	}
	require.NoError(t, env.st.CreateChain(context.Background(), gwBridgeChain))

	nc.EXPECT().SyncNode(mock.Anything, gwEntry.ID).Return("sha256:gw-entry-synced", nil).Once()
	rec3 := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(gwEntry.ID, 10), map[string]any{
		"public_ipv6": "",
	}, sess)
	require.Equal(t, http.StatusOK, rec3.Code, rec3.Body.String())
	var updatedGWEntry NodeDTO
	require.NoError(t, json.Unmarshal(rec3.Body.Bytes(), &updatedGWEntry))
	assert.Empty(t, updatedGWEntry.PublicIPv6)
}

func TestInternalErrorWritersLogServerSideWithoutLeakingHTTPBody(t *testing.T) {
	var logBuf bytes.Buffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelError})))
	t.Cleanup(func() { slog.SetDefault(prevLogger) })

	sentinel := errors.New("store: list nodes: disk I/O error (522)")

	cases := []struct {
		name     string
		call     func(w http.ResponseWriter)
		wantBody string
		wantLog  string
	}{
		{
			name:     "writeStoreError",
			call:     func(w http.ResponseWriter) { writeStoreError(w, sentinel, "", "") },
			wantBody: "internal server error",
			wantLog:  "store operation failed",
		},
		{
			name:     "writeChainError",
			call:     func(w http.ResponseWriter) { writeChainError(w, sentinel) },
			wantBody: "chain operation failed",
			wantLog:  "chain operation failed",
		},
		{
			name:     "writeGatewayError",
			call:     func(w http.ResponseWriter) { writeGatewayError(w, sentinel) },
			wantBody: "gateway operation failed",
			wantLog:  "gateway operation failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logBuf.Reset()
			rec := httptest.NewRecorder()
			tc.call(rec)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			var env ErrorEnvelope
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
			assert.Equal(t, "internal_error", env.Code)
			assert.Equal(t, tc.wantBody, env.Error)
			assert.NotContains(t, rec.Body.String(), "522")

			logged := logBuf.String()
			assert.Contains(t, logged, tc.wantLog)
			assert.Contains(t, logged, "disk I/O error (522)")
		})
	}
}

func TestDetachedSyncAndAuditOnCancelledRequestContext(t *testing.T) {
	assertDetachedBoundedCtx := func(t *testing.T, ctx context.Context, wantMaxTimeout time.Duration) {
		t.Helper()
		require.NoError(t, ctx.Err(), "detached context must not inherit caller cancellation")
		dl, hasDeadline := ctx.Deadline()
		require.True(t, hasDeadline, "detached context must have a bounded timeout")
		rem := time.Until(dl)
		assert.Greater(t, rem, time.Duration(0))
		assert.LessOrEqual(t, rem, wantMaxTimeout+time.Second)
	}

	t.Run("PATCH node completes sync, audit log, and SSE publish after request ctx cancels mid-sync", func(t *testing.T) {
		nc := NewMockNodeController(t)
		sseHub := NewSSEHub(SSEHubConfig{})
		t.Cleanup(sseHub.Close)
		sub, err := sseHub.Subscribe()
		require.NoError(t, err)
		t.Cleanup(func() { sseHub.Unsubscribe(sub) })

		env := newTestEnv(t, func(cfg *Config) {
			cfg.Nodes = nc
			cfg.SSEHub = sseHub
		})
		sess := env.fastLogin(t)

		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        "tunnel-node",
			"agent_addr":  "10.250.0.71:9223",
			"public_ipv4": "192.0.2.71",
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var node NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &node))
		nodeIDStr := strconv.FormatInt(node.ID, 10)

		reqCtx, cancelReq := context.WithCancel(context.Background())
		nc.EXPECT().SyncNode(mock.Anything, node.ID).RunAndReturn(func(syncCtx context.Context, _ int64) (string, error) {
			// Simulate client tunnel disconnecting mid-sync when Xray restarts.
			cancelReq()
			assertDetachedBoundedCtx(t, syncCtx, postCommitSyncTimeout)
			return "sha256:detached-patch", nil
		}).Once()

		patchRec := env.doReqWithContext(reqCtx, http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
			"client_transport": "vision",
		}, sess, nil)
		require.Equal(t, http.StatusOK, patchRec.Code, patchRec.Body.String())
		assert.Empty(t, patchRec.Header().Get("X-Waygate-Sync-Warning"))

		logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.update", Limit: 10})
		require.NoError(t, err)
		require.Len(t, logs, 1)
		assert.Equal(t, nodeIDStr, logs[0].TargetID)
		assert.Contains(t, logs[0].MetaJSON, `"config_sync_ok":true`)

		// Verify SSE received both "created" and "updated" node_status frames despite canceled reqCtx.
		var sawUpdated bool
		for i := 0; i < 2; i++ {
			select {
			case frame := <-sub.ch:
				if strings.Contains(string(frame), `"action":"updated"`) {
					sawUpdated = true
				}
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for node_status SSE frame")
			}
		}
		assert.True(t, sawUpdated, "expected updated node_status SSE event after canceled request ctx")
	})

	t.Run("node sync and restart complete audit and status publish after request ctx cancels", func(t *testing.T) {
		nc := NewMockNodeController(t)
		env := newTestEnv(t, func(cfg *Config) {
			cfg.Nodes = nc
		})
		sess := env.fastLogin(t)

		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":        "ops-node",
			"agent_addr":  "10.250.0.72:9223",
			"public_ipv4": "192.0.2.72",
		}, sess)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var node NodeDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &node))
		nodeIDStr := strconv.FormatInt(node.ID, 10)

		syncReqCtx, cancelSyncReq := context.WithCancel(context.Background())
		nc.EXPECT().SyncNode(mock.Anything, node.ID).RunAndReturn(func(syncCtx context.Context, _ int64) (string, error) {
			cancelSyncReq()
			assertDetachedBoundedCtx(t, syncCtx, postCommitSyncTimeout)
			return "sha256:manual-sync", nil
		}).Once()
		syncRec := env.doReqWithContext(syncReqCtx, http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/sync", map[string]any{}, sess, nil)
		require.Equal(t, http.StatusOK, syncRec.Code, syncRec.Body.String())

		restartReqCtx, cancelRestartReq := context.WithCancel(context.Background())
		nc.EXPECT().RestartNode(mock.Anything, node.ID).RunAndReturn(func(syncCtx context.Context, _ int64) (string, error) {
			cancelRestartReq()
			assertDetachedBoundedCtx(t, syncCtx, postCommitSyncTimeout)
			return "25.3.6", nil
		}).Once()
		restartRec := env.doReqWithContext(restartReqCtx, http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/restart", map[string]any{}, sess, nil)
		require.Equal(t, http.StatusOK, restartRec.Code, restartRec.Body.String())

		syncLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.sync", Limit: 10})
		require.NoError(t, err)
		require.Len(t, syncLogs, 1)
		assert.Contains(t, syncLogs[0].MetaJSON, "sha256:manual-sync")

		restartLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "node.restart", Limit: 10})
		require.NoError(t, err)
		require.Len(t, restartLogs, 1)
		assert.Contains(t, restartLogs[0].MetaJSON, "25.3.6")
	})

	t.Run("user create live sync and audit complete after request ctx cancels mid-sync", func(t *testing.T) {
		reqCtx, cancelReq := context.WithCancel(context.Background())
		nc := &mockLiveSyncNodeController{
			MockNodeController: NewMockNodeController(t),
			liveSyncFn: func(syncCtx context.Context) error {
				cancelReq()
				assertDetachedBoundedCtx(t, syncCtx, postCommitSyncTimeout)
				return nil
			},
		}
		env := newTestEnv(t, func(cfg *Config) {
			cfg.Nodes = nc
		})
		sess := env.fastLogin(t)

		node := &store.Node{Name: "user-sync-node", AgentAddr: "10.250.0.73:9223", PublicIPv4: "198.51.100.73", Enabled: true}
		require.NoError(t, env.st.CreateNode(context.Background(), node))

		rec := env.doReqWithContext(reqCtx, http.MethodPost, "/api/v1/users", map[string]any{
			"username": "cancel-safe-user",
			"status":   "active",
			"initial_subscription": map[string]any{
				"name":   "default",
				"status": "active",
			},
		}, sess, nil)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Equal(t, 1, nc.liveSyncCalls)
		assert.Empty(t, rec.Header().Get("X-Waygate-Sync-Warning"))

		logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "user.create", Limit: 10})
		require.NoError(t, err)
		require.Len(t, logs, 1)
		assert.Contains(t, logs[0].MetaJSON, `"live_sync_ok":true`)
	})
}

func TestGeneralSettingsSubMirrorURLsAndTrustedProxies(t *testing.T) {
	t.Run("sub_mirror_urls CRUD, validation, preview mirrors, and audit", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *Config) {
			cfg.SubBaseURL = "https://198.51.100.10"
			cfg.SubMirrorURLs = []string{"https://sub-ru.example.com"}
			cfg.SubPrefix = "/sub"
		})
		sess := env.fastLogin(t)

		// Initial GET reflects configured static mirrors.
		getRec := env.doReq(http.MethodGet, "/api/v1/settings/general", nil, sess)
		require.Equal(t, http.StatusOK, getRec.Code)
		var genDTO GeneralSettingsDTO
		require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &genDTO))
		assert.Equal(t, []string{"https://sub-ru.example.com"}, genDTO.SubMirrorURLs)

		// Create user + subscription and inspect preview mirrors + DTO mirror_urls.
		uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
			"username": "mirror-user",
			"status":   "active",
			"initial_subscription": map[string]any{
				"name":   "phone",
				"status": "active",
			},
		}, sess)
		require.Equal(t, http.StatusCreated, uRec.Code, uRec.Body.String())
		var uDetail UserDetailDTO
		require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &uDetail))
		require.Len(t, uDetail.Subscriptions, 1)
		subDTO := uDetail.Subscriptions[0]
		assert.Equal(t, []string{"https://sub-ru.example.com/sub/" + subDTO.SubToken}, subDTO.MirrorURLs)

		prevRec := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+strconv.FormatInt(subDTO.ID, 10)+"/subscription", nil, sess)
		require.Equal(t, http.StatusOK, prevRec.Code)
		var prev SubscriptionPreviewDTO
		require.NoError(t, json.Unmarshal(prevRec.Body.Bytes(), &prev))
		require.Len(t, prev.Mirrors, 1)
		assert.Equal(t, "https://sub-ru.example.com", prev.Mirrors[0].BaseURL)
		assert.Equal(t, "https://sub-ru.example.com/sub/"+subDTO.SubToken, prev.Mirrors[0].SubURL)
		assert.Equal(t, "https://sub-ru.example.com/sub/"+subDTO.SubToken+"?format=vless", prev.Mirrors[0].Formats.VLESS)
		assert.Contains(t, prev.Mirrors[0].QRSVG, "<svg")

		// Reject invalid mirrors (http, path, private IP, duplicate of primary, duplicate mirror).
		for _, badMirrors := range [][]string{
			{"http://sub-ru.example.com"},
			{"https://sub-ru.example.com/extra"},
			{"https://10.250.0.2"},
			{"https://198.51.100.10"},
			{"https://m1.example.com", "https://M1.example.com/"},
		} {
			badRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
				"profile_title":        "Waygate",
				"profile_update_hours": 12,
				"sub_base_url":         "https://198.51.100.10",
				"sub_mirror_urls":      badMirrors,
				"sub_prefix":           "/sub",
			}, sess)
			assert.Equalf(t, http.StatusBadRequest, badRec.Code, "expected 400 for mirrors=%v", badMirrors)
		}

		// Update mirrors live and verify preview + audit record update immediately.
		updRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
			"profile_title":        "Waygate",
			"profile_update_hours": 12,
			"sub_base_url":         "https://198.51.100.10",
			"sub_mirror_urls":      []string{"https://ru-1.example.com/", "https://ru-2.example.com:8443"},
			"sub_prefix":           "/connect",
		}, sess)
		require.Equal(t, http.StatusOK, updRec.Code, updRec.Body.String())
		require.NoError(t, json.Unmarshal(updRec.Body.Bytes(), &genDTO))
		assert.Equal(t, []string{"https://ru-1.example.com", "https://ru-2.example.com:8443"}, genDTO.SubMirrorURLs)

		prevRec2 := env.doReq(http.MethodGet, "/api/v1/subscriptions/"+strconv.FormatInt(subDTO.ID, 10)+"/subscription", nil, sess)
		require.Equal(t, http.StatusOK, prevRec2.Code)
		require.NoError(t, json.Unmarshal(prevRec2.Body.Bytes(), &prev))
		require.Len(t, prev.Mirrors, 2)
		assert.Equal(t, "https://ru-1.example.com/connect/"+subDTO.SubToken, prev.Mirrors[0].SubURL)
		assert.Equal(t, "https://ru-2.example.com:8443/connect/"+subDTO.SubToken, prev.Mirrors[1].SubURL)

		// Omitting sub_mirror_urls preserves existing mirrors.
		omitRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
			"profile_title":        "Waygate Updated",
			"profile_update_hours": 24,
			"sub_base_url":         "https://198.51.100.10",
			"sub_prefix":           "/connect",
		}, sess)
		require.Equal(t, http.StatusOK, omitRec.Code)
		require.NoError(t, json.Unmarshal(omitRec.Body.Bytes(), &genDTO))
		assert.Equal(t, []string{"https://ru-1.example.com", "https://ru-2.example.com:8443"}, genDTO.SubMirrorURLs)

		// Explicit empty [] clears mirrors and persists across reload.
		clearRec := env.doReq(http.MethodPut, "/api/v1/settings/general", map[string]any{
			"profile_title":        "Waygate Updated",
			"profile_update_hours": 24,
			"sub_base_url":         "https://198.51.100.10",
			"sub_mirror_urls":      []string{},
			"sub_prefix":           "/connect",
		}, sess)
		require.Equal(t, http.StatusOK, clearRec.Code)
		require.NoError(t, json.Unmarshal(clearRec.Body.Bytes(), &genDTO))
		assert.Empty(t, genDTO.SubMirrorURLs)

		logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "settings.general.update", Limit: 10})
		require.NoError(t, err)
		require.NotEmpty(t, logs)
		assert.Contains(t, logs[len(logs)-1].MetaJSON, `"sub_mirror_urls"`)
	})

	t.Run("trusted_proxies CIDR enables audit client_ip, Secure cookies, and CSRF via overlay proxy", func(t *testing.T) {
		env := newTestEnv(t, func(cfg *Config) {
			cfg.TrustProxyClient = true
			cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.250.0.0/24")}
			cfg.SecureCookies = auth.SecureCookiesAuto
		})

		bodyBytes, err := json.Marshal(map[string]string{
			"username": "admin",
			"password": env.adminPwd,
		})
		require.NoError(t, err)

		// Login via trusted overlay proxy (10.250.0.2) with HTTPS Origin + X-Forwarded-Proto + X-Real-IP succeeds.
		req := httptest.NewRequest(http.MethodPost, "http://panel.example.com/api/v1/auth/login", bytes.NewReader(bodyBytes))
		req.RemoteAddr = "10.250.0.2:41234"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://panel.example.com")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Real-IP", "198.51.100.88")
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var sawSecureSession bool
		for _, c := range rec.Result().Cookies() {
			if c.Name == auth.SessionCookieName {
				sawSecureSession = c.Secure
			}
		}
		assert.True(t, sawSecureSession, "expected Secure session cookie via trusted proxy CIDR")

		auditLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "auth.login.success", Limit: 10})
		require.NoError(t, err)
		require.NotEmpty(t, auditLogs)
		assert.Contains(t, auditLogs[0].MetaJSON, `"client_ip":"198.51.100.88"`)
	})
}

type testHTTPProviderResolver struct {
	cipher  auth.Cipher
	catalog *ipmgmt.Registry
	baseURL string
	client  *http.Client
}

func (r testHTTPProviderResolver) ResolveProvider(ctx context.Context, p store.Provider) (ipmgmt.Provider, error) {
	cfgMap := map[string]string{}
	if p.ConfigEnc != "" {
		if r.cipher == nil {
			return nil, errors.New("cipher not configured")
		}
		plain, err := r.cipher.DecryptString(p.ConfigEnc)
		if err != nil {
			return nil, err
		}
		buf := []byte(plain)
		uErr := json.Unmarshal(buf, &cfgMap)
		crypto.SecureZero(buf)
		if uErr != nil {
			return nil, uErr
		}
	}
	return r.ResolveProviderConfig(ctx, p.Kind, cfgMap)
}

func (r testHTTPProviderResolver) ResolveProviderConfig(ctx context.Context, kind string, cfgMap map[string]string) (ipmgmt.Provider, error) {
	desc, ok := r.catalog.GetDescriptor(kind)
	var opts []ipmgmt.ProviderOption
	if !ok || desc.Source != ipmgmt.SourcePlugin {
		opts = append(opts, ipmgmt.WithBaseURL(r.baseURL), ipmgmt.WithHTTPClient(r.client))
	}
	return r.catalog.NewProviderContext(ctx, kind, cfgMap, opts...)
}

func TestProviderPatchAndConnectionTest(t *testing.T) {
	t.Run("patch_validation_and_error_cases", testProviderPatchValidationAndErrors)
	t.Run("patch_secret_preservation_and_audit", testProviderPatchSecretPreservationAndAudit)
	t.Run("test_endpoint_all_providers_and_scrubbing", testProviderTestEndpointsAndScrubbing)
}

func testProviderPatchValidationAndErrors(t *testing.T) {
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// Seed a Cloudflare provider, a second provider for conflict tests, and a legacy manual provider.
	cfRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "patch-cf-primary",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": "example-cf-tok-01", "zone_id": "zone-01"},
	}, sess)
	require.Equal(t, http.StatusCreated, cfRec.Code)
	var cfDTO ProviderDTO
	require.NoError(t, json.Unmarshal(cfRec.Body.Bytes(), &cfDTO))
	cfPath := "/api/v1/providers/" + strconv.FormatInt(cfDTO.ID, 10)

	otherRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "patch-hetzner-other",
		"kind":   "hetzner",
		"config": map[string]string{"api_token": "example-hz-tok-01", "server_id": "42"},
	}, sess)
	require.Equal(t, http.StatusCreated, otherRec.Code)

	manualRec := &store.Provider{Name: "legacy-manual", Kind: "manual", Category: "vm"}
	require.NoError(t, env.st.CreateProvider(context.Background(), manualRec))

	// Auth & CSRF & method checks.
	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodPatch, cfPath, map[string]any{"name": "unauth"}, nil).Code)
	unauthSess := &clientSession{cookies: sess.cookies}
	require.Equal(t, http.StatusForbidden, env.doReq(http.MethodPatch, cfPath, map[string]any{"name": "no-csrf"}, unauthSess).Code)
	require.Equal(t, http.StatusMethodNotAllowed, env.doReq(http.MethodGet, cfPath, nil, sess).Code)

	badPayloads := []any{
		map[string]any{},
		map[string]any{"name": "bad", "kind": "hetzner"},
		map[string]any{"name": "bad", "category": "vm"},
		map[string]any{"name": "../bad"},
		map[string]any{"name": "patch-hetzner-other", "extra": true},
		`{"config":null}`,
		`{"config":{"zone_id":null}}`,
		`{"config":{"zone_id":"a"," zone_id":"b"}}`,
		map[string]any{"config": map[string]string{"base_url": "http://127.0.0.1:8080"}},
	}
	for i, body := range badPayloads {
		rec := env.doReq(http.MethodPatch, cfPath, body, sess)
		require.Equalf(t, http.StatusBadRequest, rec.Code, "bad payload %d: %s", i, rec.Body.String())
	}

	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, "/api/v1/providers/not-an-id", map[string]any{"name": "x"}, sess).Code)
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPatch, "/api/v1/providers/999999", map[string]any{"name": "x"}, sess).Code)
	require.Equal(t, http.StatusConflict, env.doReq(http.MethodPatch, cfPath, map[string]any{"name": "patch-hetzner-other"}, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPatch, "/api/v1/providers/"+strconv.FormatInt(manualRec.ID, 10), map[string]any{
		"config": map[string]string{"note": "x"},
	}, sess).Code)

	origCipher := env.srv.cipher
	env.srv.cipher = nil
	noCipherRec := env.doReq(http.MethodPatch, cfPath, map[string]any{
		"config": map[string]string{"zone_id": "zone-new"},
	}, sess)
	env.srv.cipher = origCipher
	require.Equal(t, http.StatusServiceUnavailable, noCipherRec.Code)
}

func testProviderPatchSecretPreservationAndAudit(t *testing.T) {
	var seenAuthHeader string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"zone-01","name":"example.com","status":"active"}}`)
	}))
	defer ts.Close()

	reg := ipmgmt.NewRegistry()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	secretOne := "cf-secret-alpha-001"
	secretTwo := "cf-secret-beta-002"
	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-editable",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": secretOne, "zone_id": "zone-init-01"},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var created ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	provPath := "/api/v1/providers/" + strconv.FormatInt(created.ID, 10)

	// 1. Rename-only preserves both encrypted secret and public_config.
	renameRec := env.doReq(http.MethodPatch, provPath, map[string]any{"name": "cf-renamed"}, sess)
	require.Equal(t, http.StatusOK, renameRec.Code)
	var renamed ProviderDTO
	require.NoError(t, json.Unmarshal(renameRec.Body.Bytes(), &renamed))
	assert.Equal(t, "cf-renamed", renamed.Name)
	assert.Equal(t, map[string]string{"zone_id": "zone-init-01"}, renamed.PublicConfig)
	assert.ElementsMatch(t, []string{"api_token", "zone_id"}, renamed.ConfiguredKeys)
	assertNoSecretLeak(t, "PATCH rename", renameRec.Body.String(), secretOne)

	// 2. Non-secret update without secret preserves stored secret.
	nonSecRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": "zone-updated-02", "api_token": ""},
	}, sess)
	require.Equal(t, http.StatusOK, nonSecRec.Code)
	var nonSecDTO ProviderDTO
	require.NoError(t, json.Unmarshal(nonSecRec.Body.Bytes(), &nonSecDTO))
	assert.Equal(t, map[string]string{"zone_id": "zone-updated-02"}, nonSecDTO.PublicConfig)
	assert.ElementsMatch(t, []string{"api_token", "zone_id"}, nonSecDTO.ConfiguredKeys)
	assertNoSecretLeak(t, "PATCH non-secret", nonSecRec.Body.String(), secretOne)

	testAfterKeep := env.doReq(http.MethodPost, provPath+"/test", nil, sess)
	require.Equal(t, http.StatusOK, testAfterKeep.Code)
	assert.Equal(t, "Bearer "+secretOne, seenAuthHeader)

	// 3. Clearing optional non-secret removes zone_id while preserving api_token.
	clearRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": ""},
	}, sess)
	require.Equal(t, http.StatusOK, clearRec.Code)
	var clearedDTO ProviderDTO
	require.NoError(t, json.Unmarshal(clearRec.Body.Bytes(), &clearedDTO))
	assert.Empty(t, clearedDTO.PublicConfig)
	assert.Equal(t, []string{"api_token"}, clearedDTO.ConfiguredKeys)

	// 4. Rotating secret replaces api_token.
	rotRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"api_token": secretTwo, "zone_id": "zone-final-03"},
	}, sess)
	require.Equal(t, http.StatusOK, rotRec.Code)
	var rotatedDTO ProviderDTO
	require.NoError(t, json.Unmarshal(rotRec.Body.Bytes(), &rotatedDTO))
	assert.Equal(t, map[string]string{"zone_id": "zone-final-03"}, rotatedDTO.PublicConfig)
	assertNoSecretLeak(t, "PATCH rotate", rotRec.Body.String(), secretOne, secretTwo)

	testAfterRot := env.doReq(http.MethodPost, provPath+"/test", nil, sess)
	require.Equal(t, http.StatusOK, testAfterRot.Code)
	assert.Equal(t, "Bearer "+secretTwo, seenAuthHeader)

	// 5. Verify provider.update audit entries contain configured_keys and zero secrets.
	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "provider.update", Limit: 10})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(logs), 4)
	assert.Contains(t, logs[0].MetaJSON, `"configured_keys"`)
	for _, entry := range logs {
		assertNoSecretLeak(t, "audit provider.update", entry.MetaJSON, secretOne, secretTwo)
	}
}

func newAllProvidersMockServer(t *testing.T) (*httptest.Server, *string) {
	t.Helper()
	var echoFailSecret string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/servers":
			_, _ = io.WriteString(w, `{"servers":[{"id":1,"name":"n1"}],"meta":{"pagination":{"total_entries":3}}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			if strings.Contains(r.Header.Get("Authorization"), "inactive") {
				_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"tok","status":"disabled"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"tok","status":"active"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-ok":
			_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"zone-ok","name":"edge.example.com","status":"active"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-fail-leak":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":1000,"message":"bad token `+echoFailSecret+`"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/boxes/list":
			if r.Header.Get("AUTH-LOGIN") == "" || strings.Contains(r.Header.Get("AUTH-KEY"), "bad") {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"data":{"vnc_password":"sb-vnc-secret-leak"},"error":{"code":40003,"description":"Access denies for `+r.Header.Get("AUTH-KEY")+` and sb-vnc-secret-leak"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"box-4869":{"name":"box-4869","description":"sb-node","state_description":"running","ipv4":["198.51.100.10"],"ipv6":[],"vnc_password":"sb-vnc-secret-leak","services":[{"name":"box32_2gb_1core","count":1}]}},"error":null}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, &echoFailSecret
}

func testProviderTestEndpointsAndScrubbing(t *testing.T) {
	ts, echoFailSecretPtr := newAllProvidersMockServer(t)
	leakedSecret := "ultra-secret-cf-leak-token"
	*echoFailSecretPtr = leakedSecret

	reg := ipmgmt.NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(context.Background(), sharedServerPluginsDir(t)))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	// Candidate tests for Hetzner, Cloudflare, Sprintbox, and plugin.
	assertCandidateTest := func(body map[string]any, wantOK bool, hintSubstr string, secrets ...string) {
		rec := env.doReq(http.MethodPost, "/api/v1/providers/test", body, sess)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var resp ProviderTestResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, wantOK, resp.OK, rec.Body.String())
		if hintSubstr != "" {
			assert.Contains(t, resp.AccountHint, hintSubstr)
		} else if !wantOK {
			assert.Empty(t, resp.AccountHint)
		}
		assertNoSecretLeak(t, "POST /providers/test", rec.Body.String(), secrets...)
	}

	assertCandidateTest(map[string]any{"kind": "hetzner", "config": map[string]string{"api_token": "hz-test-tok"}}, true, "3 servers", "hz-test-tok")
	assertCandidateTest(map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "cf-active-tok"}}, true, "token active", "cf-active-tok")
	assertCandidateTest(map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "cf-inactive-tok"}}, false, "", "cf-inactive-tok")
	assertCandidateTest(map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "cf-zone-tok", "zone_id": "zone-ok"}}, true, "edge.example.com", "cf-zone-tok")
	assertCandidateTest(map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": leakedSecret, "zone_id": "zone-fail-leak"}}, false, "", leakedSecret)
	assertCandidateTest(map[string]any{"kind": "sprintbox", "config": map[string]string{"auth_login": "a123456", "auth_key": "sb-good-key"}}, true, "1 server", "sb-good-key", "sb-vnc-secret-leak")
	assertCandidateTest(map[string]any{"kind": "sprintbox", "config": map[string]string{"auth_login": "a123456", "auth_key": "sb-bad-secret-key"}}, false, "", "sb-bad-secret-key", "sb-vnc-secret-leak")
	assertCandidateTest(map[string]any{"kind": "example-vm", "config": map[string]string{"api_token": "ex-tok", "region": "eu-central"}}, true, "eu-central", "ex-tok")

	// Legacy Sprintbox SQLite row (api_token without auth_login/auth_key) stays readable in GET /providers,
	// guides migration in /{id}/test without leaking api_token, and migrates cleanly via PATCH.
	const legacySBToken = "legacy-sprintbox-api-token-secret"
	legacySBEnc, err := env.srv.cipher.EncryptString(`{"api_token":"` + legacySBToken + `","auth_scheme":"Bearer"}`)
	require.NoError(t, err)
	legacySB := &store.Provider{Name: "sb-legacy-row", Kind: "sprintbox", Category: "vm", ConfigEnc: legacySBEnc}
	require.NoError(t, env.st.CreateProvider(context.Background(), legacySB))

	listWithLegacy := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
	require.Equal(t, http.StatusOK, listWithLegacy.Code)
	assertNoSecretLeak(t, "GET /providers legacy sprintbox", listWithLegacy.Body.String(), legacySBToken)

	legacySBPath := "/api/v1/providers/" + strconv.FormatInt(legacySB.ID, 10)
	legacyTestRec := env.doReq(http.MethodPost, legacySBPath+"/test", nil, sess)
	require.Equal(t, http.StatusOK, legacyTestRec.Code)
	var legacyTestResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(legacyTestRec.Body.Bytes(), &legacyTestResp))
	assert.False(t, legacyTestResp.OK)
	assert.Contains(t, legacyTestResp.Detail, "auth_login")
	assert.Contains(t, legacyTestResp.Detail, "auth_key")
	assertNoSecretLeak(t, "POST /providers/{id}/test legacy sprintbox", legacyTestRec.Body.String(), legacySBToken)

	renameLegacyRec := env.doReq(http.MethodPatch, legacySBPath, map[string]any{"name": "sb-legacy-renamed"}, sess)
	require.Equal(t, http.StatusOK, renameLegacyRec.Code)

	migratedSBKey := "test-sb-key-00000"
	migrateLegacyRec := env.doReq(http.MethodPatch, legacySBPath, map[string]any{
		"config": map[string]string{"auth_login": "a987654", "auth_key": migratedSBKey},
	}, sess)
	require.Equal(t, http.StatusOK, migrateLegacyRec.Code, migrateLegacyRec.Body.String())
	var migratedSB ProviderDTO
	require.NoError(t, json.Unmarshal(migrateLegacyRec.Body.Bytes(), &migratedSB))
	assert.Equal(t, []string{"auth_key", "auth_login"}, migratedSB.ConfiguredKeys)
	assert.Equal(t, map[string]string{"auth_login": "a987654"}, migratedSB.PublicConfig)
	assertNoSecretLeak(t, "PATCH migrate legacy sprintbox", migrateLegacyRec.Body.String(), legacySBToken, migratedSBKey)

	migratedTestRec := env.doReq(http.MethodPost, legacySBPath+"/test", nil, sess)
	require.Equal(t, http.StatusOK, migratedTestRec.Code)
	var migratedTestResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(migratedTestRec.Body.Bytes(), &migratedTestResp))
	assert.True(t, migratedTestResp.OK)
	assert.Equal(t, "1 server", migratedTestResp.AccountHint)

	// Saved provider + provider_id merge tests + saved /{id}/test + failure scrubbing & audit.
	savedCFRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-saved-test",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": leakedSecret, "zone_id": "zone-fail-leak"},
	}, sess)
	require.Equal(t, http.StatusCreated, savedCFRec.Code)
	var savedCF ProviderDTO
	require.NoError(t, json.Unmarshal(savedCFRec.Body.Bytes(), &savedCF))

	// provider_id merges stored secret when omitted or empty, even switching zone_id to zone-ok.
	assertCandidateTest(map[string]any{
		"kind":        "cloudflare",
		"provider_id": savedCF.ID,
		"config":      map[string]string{"api_token": "", "zone_id": "zone-ok"},
	}, true, "edge.example.com", leakedSecret)

	// Validation / lookup error cases on /test and /{id}/test.
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{"kind": "hetzner", "provider_id": savedCF.ID}, sess).Code)
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{"kind": "cloudflare", "provider_id": 999999}, sess).Code)
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{"kind": "cloudflare", "config": map[string]string{"api_token": "x", "base_url": "http://127.0.0.1:8080"}}, sess).Code)
	require.Equal(t, http.StatusNotFound, env.doReq(http.MethodPost, "/api/v1/providers/999999/test", nil, sess).Code)

	manualProv := &store.Provider{Name: "manual-untestable", Kind: "manual", Category: "vm"}
	require.NoError(t, env.st.CreateProvider(context.Background(), manualProv))
	require.Equal(t, http.StatusBadRequest, env.doReq(http.MethodPost, "/api/v1/providers/"+strconv.FormatInt(manualProv.ID, 10)+"/test", nil, sess).Code)

	// Failing /{id}/test returns 200 ok:false with secret redacted in both HTTP response and provider.test audit log.
	savedTestRec := env.doReq(http.MethodPost, "/api/v1/providers/"+strconv.FormatInt(savedCF.ID, 10)+"/test", nil, sess)
	require.Equal(t, http.StatusOK, savedTestRec.Code)
	var savedTestResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(savedTestRec.Body.Bytes(), &savedTestResp))
	assert.False(t, savedTestResp.OK)
	assert.Contains(t, savedTestResp.Detail, "[REDACTED]")
	assertNoSecretLeak(t, "POST /providers/{id}/test", savedTestRec.Body.String(), leakedSecret)

	testAudit, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "provider.test", Limit: 5})
	require.NoError(t, err)
	require.NotEmpty(t, testAudit)
	assert.Contains(t, testAudit[0].MetaJSON, `[REDACTED]`)
	assertNoSecretLeak(t, "audit provider.test", testAudit[0].MetaJSON, leakedSecret)

	origCipher := env.srv.cipher
	env.srv.cipher = nil
	require.Equal(t, http.StatusServiceUnavailable, env.doReq(http.MethodPost, "/api/v1/providers/"+strconv.FormatInt(savedCF.ID, 10)+"/test", nil, sess).Code)
	env.srv.cipher = origCipher
}

type staticDescriptorCatalog struct {
	descs map[string]ipmgmt.ProviderDescriptor
}

func (c staticDescriptorCatalog) ListDescriptors() []ipmgmt.ProviderDescriptor {
	out := make([]ipmgmt.ProviderDescriptor, 0, len(c.descs))
	for _, d := range c.descs {
		out = append(out, d)
	}
	return out
}

func (c staticDescriptorCatalog) GetDescriptor(kind string) (ipmgmt.ProviderDescriptor, bool) {
	d, ok := c.descs[kind]
	return d, ok
}

func (c staticDescriptorCatalog) NewProvider(kind string, cfg map[string]string, opts ...ipmgmt.ProviderOption) (ipmgmt.Provider, error) {
	return ipmgmt.NewProvider(kind, cfg, opts...)
}

func TestProviderPartialMergeValidationAndPublicConfig(t *testing.T) {
	var seenAuthHeader, seenPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuthHeader = r.Header.Get("Authorization")
		seenPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/zones/"):
			zone := strings.TrimPrefix(r.URL.Path, "/zones/")
			_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"`+zone+`","name":"edge.example.com","status":"active"}}`)
		case r.URL.Path == "/user/tokens/verify":
			_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":{"id":"tok","status":"active"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	reg := ipmgmt.NewRegistry()
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	// 1. Create trims values and omits empty optional keys from configured_keys, while rejecting unknown empty keys.
	cfToken := "cf-test-tok"
	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-partial",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": "  " + cfToken + "  ",
			"zone_id":   "   ",
			"base_url":  "  https://cf.example.com/client/v4  ",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code, createRec.Body.String())
	var created ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.Equal(t, []string{"api_token", "base_url"}, created.ConfiguredKeys)
	assert.Equal(t, map[string]string{"base_url": "https://cf.example.com/client/v4"}, created.PublicConfig)
	assertNoSecretLeak(t, "create trimmed provider", createRec.Body.String(), cfToken)

	badUnknownEmpty := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-bad-unknown",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfToken, "bogus_key": ""},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badUnknownEmpty.Code)
	assert.Contains(t, badUnknownEmpty.Body.String(), "unknown config key")

	provPath := "/api/v1/providers/" + strconv.FormatInt(created.ID, 10)

	// 2. Partial PATCH updating ONLY zone_id preserves both stored api_token AND omitted base_url.
	patchZoneRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": "  zone-partial-01  "},
	}, sess)
	require.Equal(t, http.StatusOK, patchZoneRec.Code, patchZoneRec.Body.String())
	var patchedZone ProviderDTO
	require.NoError(t, json.Unmarshal(patchZoneRec.Body.Bytes(), &patchedZone))
	assert.Equal(t, []string{"api_token", "base_url", "zone_id"}, patchedZone.ConfiguredKeys)
	assert.Equal(t, map[string]string{
		"base_url": "https://cf.example.com/client/v4",
		"zone_id":  "zone-partial-01",
	}, patchedZone.PublicConfig)

	// 3. Whitespace-only api_token in PATCH does NOT overwrite stored secret and succeeds.
	whitespaceSecRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"api_token": "   \t  ", "zone_id": "zone-partial-02"},
	}, sess)
	require.Equal(t, http.StatusOK, whitespaceSecRec.Code, whitespaceSecRec.Body.String())
	var afterWS ProviderDTO
	require.NoError(t, json.Unmarshal(whitespaceSecRec.Body.Bytes(), &afterWS))
	assert.Equal(t, map[string]string{
		"base_url": "https://cf.example.com/client/v4",
		"zone_id":  "zone-partial-02",
	}, afterWS.PublicConfig)

	// Verify stored token still works via POST /providers/test with provider_id and new zone_id (without api_token).
	testPartialRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
		"config":      map[string]string{"zone_id": "zone-test-override"},
	}, sess)
	require.Equal(t, http.StatusOK, testPartialRec.Code, testPartialRec.Body.String())
	assert.Equal(t, "Bearer "+cfToken, seenAuthHeader)
	assert.Equal(t, "/zones/zone-test-override", seenPath)

	// Clearing zone_id in POST /providers/test via "" tests token verify instead of stale stored zone_id.
	testClearZoneRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
		"config":      map[string]string{"api_token": "   ", "zone_id": ""},
	}, sess)
	require.Equal(t, http.StatusOK, testClearZoneRec.Code, testClearZoneRec.Body.String())
	assert.Equal(t, "Bearer "+cfToken, seenAuthHeader)
	assert.Equal(t, "/user/tokens/verify", seenPath)

	// 4. Explicit "" clears zone_id while preserving base_url and api_token.
	clearZoneRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": ""},
	}, sess)
	require.Equal(t, http.StatusOK, clearZoneRec.Code, clearZoneRec.Body.String())
	var cleared ProviderDTO
	require.NoError(t, json.Unmarshal(clearZoneRec.Body.Bytes(), &cleared))
	assert.Equal(t, []string{"api_token", "base_url"}, cleared.ConfiguredKeys)
	assert.Equal(t, map[string]string{"base_url": "https://cf.example.com/client/v4"}, cleared.PublicConfig)

	// 5. Legacy Hetzner account keys (ip_type, server_id, datacenter, home_location) survive partial PATCH.
	hzToken := "hz-test-tok"
	hzCreateRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "hz-legacy-acct",
		"kind": "hetzner",
		"config": map[string]string{
			"api_token":     hzToken,
			"ip_type":       "primary",
			"server_id":     "123456",
			"datacenter":    "fsn1-dc14",
			"home_location": "fsn1",
		},
	}, sess)
	require.Equal(t, http.StatusCreated, hzCreateRec.Code, hzCreateRec.Body.String())
	var hzCreated ProviderDTO
	require.NoError(t, json.Unmarshal(hzCreateRec.Body.Bytes(), &hzCreated))
	hzPath := "/api/v1/providers/" + strconv.FormatInt(hzCreated.ID, 10)

	hzPatchRec := env.doReq(http.MethodPatch, hzPath, map[string]any{
		"config": map[string]string{"base_url": "https://api.hetzner.example.com/v1"},
	}, sess)
	require.Equal(t, http.StatusOK, hzPatchRec.Code, hzPatchRec.Body.String())
	var hzPatched ProviderDTO
	require.NoError(t, json.Unmarshal(hzPatchRec.Body.Bytes(), &hzPatched))
	assert.ElementsMatch(t, []string{"api_token", "base_url", "datacenter", "home_location", "ip_type", "server_id"}, hzPatched.ConfiguredKeys)
	assert.Equal(t, map[string]string{"base_url": "https://api.hetzner.example.com/v1"}, hzPatched.PublicConfig)

	// 6. Sanitized 400 validation errors expose actionable reason without leaking secret tokens.
	badZonePatch := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": "example.com"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badZonePatch.Code)
	assert.Contains(t, badZonePatch.Body.String(), "zone_id contains disallowed character")
	assertNoSecretLeak(t, "400 bad zone_id patch", badZonePatch.Body.String(), cfToken)

	badBaseURLTest := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
		"config":      map[string]string{"base_url": "http://127.0.0.1:8080"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badBaseURLTest.Code)
	assert.Contains(t, badBaseURLTest.Body.String(), "base_url must use https")
	assertNoSecretLeak(t, "400 bad base_url test", badBaseURLTest.Body.String(), cfToken)

	// Secret scrubbing inside formatProviderConfigError.
	leakedErr := fmt.Errorf("%w: token %s rejected by /var/lib/waygate", ipmgmt.ErrInvalidConfig, cfToken)
	desc, ok := reg.GetDescriptor("cloudflare")
	require.True(t, ok)
	assert.Equal(t, "invalid provider configuration", formatProviderConfigError(&desc, map[string]string{"api_token": cfToken}, leakedErr))
	leakedMsgOnly := fmt.Errorf("%w: invalid api_token %s", ipmgmt.ErrInvalidConfig, cfToken)
	sanitized := formatProviderConfigError(&desc, map[string]string{"api_token": cfToken}, leakedMsgOnly)
	assert.Contains(t, sanitized, "[REDACTED]")
	assert.NotContains(t, sanitized, cfToken)

	// 7. extractProviderPublicConfig preserves descriptor-declared non-secret fields even if key contains a meta fragment,
	// while still filtering credential-like values and secret fields.
	customCatalog := staticDescriptorCatalog{
		descs: map[string]ipmgmt.ProviderDescriptor{
			"custom-plugin": {
				Kind:     "custom-plugin",
				Category: ipmgmt.CategoryVM,
				Source:   ipmgmt.SourcePlugin,
				Fields: []ipmgmt.FieldDescriptor{
					{Key: "api_token", Label: "API Token", Type: ipmgmt.FieldTypePassword, Secret: true, Required: true},
					{Key: "token_header", Label: "Token Header", Type: ipmgmt.FieldTypeText, Secret: false},
					{Key: "endpoint", Label: "Endpoint", Type: ipmgmt.FieldTypeText, Secret: false},
				},
			},
		},
	}
	pub := extractProviderPublicConfig(map[string]string{
		"api_token":    "super-secret-value",
		"token_header": "X-Custom-Auth",
		"endpoint":     "Bearer leaked-in-public-field",
		"legacy_extra": "hidden",
	}, customCatalog, "custom-plugin")
	assert.Equal(t, map[string]string{"token_header": "X-Custom-Auth"}, pub)

	// 8. Combined PATCH with whitespace secret, clearing zone_id, and unknown empty key fails closed without mutating DB.
	restoreZoneRec := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{"zone_id": "zone-keep-intact"},
	}, sess)
	require.Equal(t, http.StatusOK, restoreZoneRec.Code, restoreZoneRec.Body.String())

	combinedInvalidPatch := env.doReq(http.MethodPatch, provPath, map[string]any{
		"config": map[string]string{
			"api_token": "   ",
			"zone_id":   "",
			"unknown":   "",
		},
	}, sess)
	require.Equal(t, http.StatusBadRequest, combinedInvalidPatch.Code)
	assert.Contains(t, combinedInvalidPatch.Body.String(), "unknown config key")

	afterFailedPatchList := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
	require.Equal(t, http.StatusOK, afterFailedPatchList.Code)
	var listResp struct {
		Items []ProviderDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(afterFailedPatchList.Body.Bytes(), &listResp))
	var intactCF *ProviderDTO
	for i := range listResp.Items {
		if listResp.Items[i].ID == created.ID {
			intactCF = &listResp.Items[i]
			break
		}
	}
	require.NotNil(t, intactCF)
	assert.Equal(t, map[string]string{
		"base_url": "https://cf.example.com/client/v4",
		"zone_id":  "zone-keep-intact",
	}, intactCF.PublicConfig)
	assert.Equal(t, []string{"api_token", "base_url", "zone_id"}, intactCF.ConfiguredKeys)

	// 9. Descriptor-declared non-secret fields (Sprintbox auth_login, plugin token_header) are NOT treated as secrets,
	// short secrets do not mangle unrelated error words, and overlapping secrets redact longest-first deterministically.
	sbKey := "sb-test-key"
	badSprintboxURL := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "sb-bad-url",
		"kind": "sprintbox",
		"config": map[string]string{
			"auth_login": "e",
			"auth_key":   sbKey,
			"base_url":   "http://api.from.sh/sprintbox",
		},
	}, sess)
	require.Equal(t, http.StatusBadRequest, badSprintboxURL.Code)
	assert.Contains(t, badSprintboxURL.Body.String(), "base_url must use https")
	assert.NotContains(t, badSprintboxURL.Body.String(), "[REDACTED]")

	sbDesc, ok := reg.GetDescriptor("sprintbox")
	require.True(t, ok)
	sbSecrets := collectProviderTestSecrets(&sbDesc, map[string]string{
		"auth_login": "a123456",
		"auth_key":   sbKey,
	})
	assert.Equal(t, []string{sbKey}, sbSecrets)
	assert.Equal(t, "API Key expired", sanitizeProviderTestText("API Key expired", 256, sbSecrets...))

	shortTokBadZone := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-short-tok",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": "a",
			"zone_id":   "example.com",
		},
	}, sess)
	require.Equal(t, http.StatusBadRequest, shortTokBadZone.Code)
	assert.Contains(t, shortTokBadZone.Body.String(), "zone_id contains disallowed character")
	assert.NotContains(t, shortTokBadZone.Body.String(), "[REDACTED]")
	assert.Equal(t, "invalid api_token [REDACTED]", sanitizeProviderTestText("invalid api_token x9z", 256, "x9z"))

	for range 20 {
		out := sanitizeProviderTestText(
			"upstream rejected tok1234-supersecret and tok1234",
			256,
			"tok1234",
			"tok1234-supersecret",
		)
		assert.Equal(t, "upstream rejected [REDACTED] and [REDACTED]", out)
	}

	// 10. Legacy manual provider allows rename-only PATCH without config, while rejecting config updates.
	legacyManual := &store.Provider{Name: "legacy-manual-srv", Kind: ipmgmt.ProviderKindManual, Category: string(ipmgmt.CategoryVM)}
	require.NoError(t, env.st.CreateProvider(context.Background(), legacyManual))
	manualPath := "/api/v1/providers/" + strconv.FormatInt(legacyManual.ID, 10)
	renameManualRec := env.doReq(http.MethodPatch, manualPath, map[string]any{"name": "legacy-manual-renamed"}, sess)
	require.Equal(t, http.StatusOK, renameManualRec.Code, renameManualRec.Body.String())
	var renamedManual ProviderDTO
	require.NoError(t, json.Unmarshal(renameManualRec.Body.Bytes(), &renamedManual))
	assert.Equal(t, "legacy-manual-renamed", renamedManual.Name)

	patchManualCfgRec := env.doReq(http.MethodPatch, manualPath, map[string]any{"config": map[string]string{}}, sess)
	require.Equal(t, http.StatusBadRequest, patchManualCfgRec.Code)
}

type failingPathTestProvider struct {
	detail string
	err    error
}

func (f failingPathTestProvider) Kind() string { return "cloudflare" }
func (f failingPathTestProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{CanManageDNS: true}
}
func (f failingPathTestProvider) ValidateConfig(map[string]string) error { return nil }
func (f failingPathTestProvider) TestConnection(context.Context) (ipmgmt.ConnectionTestResult, error) {
	return ipmgmt.ConnectionTestResult{OK: false, Detail: f.detail}, f.err
}

type staticFailingResolver struct {
	prov ipmgmt.Provider
	err  error
}

func (r staticFailingResolver) ResolveProvider(context.Context, store.Provider) (ipmgmt.Provider, error) {
	return r.prov, r.err
}

func (r staticFailingResolver) ResolveProviderConfig(context.Context, string, map[string]string) (ipmgmt.Provider, error) {
	return r.prov, r.err
}

func TestProviderTestLegacyTrimmedSecretAndPathScrubbing(t *testing.T) {
	reg := ipmgmt.NewRegistry()
	trimmedTok := "cf-pad-tok"
	paddedTok := "  " + trimmedTok + "  "

	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = staticFailingResolver{
			prov: failingPathTestProvider{
				detail: "upstream rejected " + trimmedTok,
			},
		}
	})
	sess := env.fastLogin(t)

	rawCfg, err := json.Marshal(map[string]string{
		"api_token": paddedTok,
		"zone_id":   "zone-legacy",
	})
	require.NoError(t, err)
	encCfg, err := env.srv.cipher.EncryptString(string(rawCfg))
	require.NoError(t, err)

	legacyProv := &store.Provider{
		Name:      "cf-legacy-padded",
		Kind:      ipmgmt.ProviderKindCloudflare,
		Category:  string(ipmgmt.CategoryDNS),
		ConfigEnc: encCfg,
	}
	require.NoError(t, env.st.CreateProvider(context.Background(), legacyProv))

	// 1. POST /api/v1/providers/{id}/test must scrub trimmed secret in HTTP body and audit log.
	byIDRec := env.doReq(http.MethodPost, "/api/v1/providers/"+strconv.FormatInt(legacyProv.ID, 10)+"/test", nil, sess)
	require.Equal(t, http.StatusOK, byIDRec.Code, byIDRec.Body.String())
	var byIDResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(byIDRec.Body.Bytes(), &byIDResp))
	assert.False(t, byIDResp.OK)
	assert.Contains(t, byIDResp.Detail, "[REDACTED]")
	assertNoSecretLeak(t, "POST /providers/{id}/test legacy padded", byIDRec.Body.String(), trimmedTok, paddedTok)

	auditLogs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "provider.test", Limit: 5})
	require.NoError(t, err)
	require.NotEmpty(t, auditLogs)
	assertNoSecretLeak(t, "audit provider.test legacy padded", auditLogs[0].MetaJSON, trimmedTok, paddedTok)

	// 2. POST /api/v1/providers/test with provider_id and partial config must scrub trimmed legacy secret too.
	candRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": legacyProv.ID,
		"config":      map[string]string{"zone_id": "zone-override"},
	}, sess)
	require.Equal(t, http.StatusOK, candRec.Code, candRec.Body.String())
	var candResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(candRec.Body.Bytes(), &candResp))
	assert.False(t, candResp.OK)
	assert.Contains(t, candResp.Detail, "[REDACTED]")
	assertNoSecretLeak(t, "POST /providers/test legacy padded", candRec.Body.String(), trimmedTok, paddedTok)

	// 3. executeProviderConnectionTest must scrub internal host filesystem paths on failure.
	pathResp, supported := executeProviderConnectionTest(
		context.Background(),
		failingPathTestProvider{
			err: errors.New("fork/exec /var/lib/waygate/plugins/example-vm: permission denied"),
		},
		nil,
	)
	require.True(t, supported)
	assert.False(t, pathResp.OK)
	assert.Equal(t, "connection test failed", pathResp.Detail)

	// 4. Whitespace-only secret values must not become redaction patterns.
	cfDesc, ok := reg.GetDescriptor(ipmgmt.ProviderKindCloudflare)
	require.True(t, ok)
	assert.Empty(t, collectProviderTestSecrets(&cfDesc, map[string]string{"api_token": "    "}))
}

type fakeZonesResolver struct {
	zoneMap map[string][]ipmgmt.DNSZone
	errMap  map[string]error
}

type fakeZoneListerProvider struct {
	kind  string
	zones []ipmgmt.DNSZone
	err   error
}

func (f fakeZoneListerProvider) Kind() string                           { return f.kind }
func (f fakeZoneListerProvider) ValidateConfig(map[string]string) error { return nil }
func (f fakeZoneListerProvider) Capabilities() ipmgmt.Capabilities {
	return ipmgmt.Capabilities{CanManageDNS: true}
}
func (f fakeZoneListerProvider) ListZones(context.Context) ([]ipmgmt.DNSZone, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.zones, nil
}

func (r fakeZonesResolver) ResolveProvider(_ context.Context, p store.Provider) (ipmgmt.Provider, error) {
	return ipmgmt.DefaultCatalog().NewProvider(p.Kind, nil)
}

func (r fakeZonesResolver) ResolveProviderConfig(_ context.Context, kind string, cfg map[string]string) (ipmgmt.Provider, error) {
	if kind != ipmgmt.ProviderKindCloudflare {
		return ipmgmt.DefaultCatalog().NewProvider(kind, cfg)
	}
	if _, err := ipmgmt.DefaultCatalog().NewProvider(kind, cfg); err != nil {
		return nil, err
	}
	tok := strings.TrimSpace(cfg["api_token"])
	if err, exists := r.errMap[tok]; exists {
		return fakeZoneListerProvider{kind: kind, err: err}, nil
	}
	return fakeZoneListerProvider{kind: kind, zones: r.zoneMap[tok]}, nil
}

func TestProviderAutoNameSequence(t *testing.T) {
	t.Parallel()

	const cfTok = "cf-zones-tok"
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	firstRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusCreated, firstRec.Code, firstRec.Body.String())
	var firstProv ProviderDTO
	require.NoError(t, json.Unmarshal(firstRec.Body.Bytes(), &firstProv))
	assert.Equal(t, "cloudflare-1", firstProv.Name)

	secondRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "   ",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusCreated, secondRec.Code, secondRec.Body.String())
	var secondProv ProviderDTO
	require.NoError(t, json.Unmarshal(secondRec.Body.Bytes(), &secondProv))
	assert.Equal(t, "cloudflare-2", secondProv.Name)

	fifthRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cloudflare-5",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusCreated, fifthRec.Code)

	sixthRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusCreated, sixthRec.Code)
	var sixthProv ProviderDTO
	require.NoError(t, json.Unmarshal(sixthRec.Body.Bytes(), &sixthProv))
	assert.Equal(t, "cloudflare-6", sixthProv.Name)
}

func TestProviderListZones(t *testing.T) {
	t.Parallel()

	const cfTok = "cf-zones-tok"
	const badTok = "cf-bad-tok"
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderResolver = fakeZonesResolver{
			zoneMap: map[string][]ipmgmt.DNSZone{
				cfTok: {
					{ID: "zone-example-001", Name: "example.com", Status: "active"},
					{ID: "zone-example-002", Name: "edge.example.com", Status: "active"},
				},
			},
			errMap: map[string]error{
				badTok: errors.New("cloudflare rejected token " + badTok),
			},
		}
	})
	sess := env.fastLogin(t)

	savedRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusCreated, savedRec.Code)
	var savedProv ProviderDTO
	require.NoError(t, json.Unmarshal(savedRec.Body.Bytes(), &savedProv))

	require.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{"kind": "cloudflare"}, nil).Code)

	createZonesRec := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": cfTok},
	}, sess)
	require.Equal(t, http.StatusOK, createZonesRec.Code, createZonesRec.Body.String())
	var createZones ProviderZonesResponse
	require.NoError(t, json.Unmarshal(createZonesRec.Body.Bytes(), &createZones))
	require.Len(t, createZones.Items, 2)
	assert.Equal(t, "example.com", createZones.Items[0].Name)

	editZonesRec := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":        "cloudflare",
		"provider_id": savedProv.ID,
	}, sess)
	require.Equal(t, http.StatusOK, editZonesRec.Code, editZonesRec.Body.String())
	var editZones ProviderZonesResponse
	require.NoError(t, json.Unmarshal(editZonesRec.Body.Bytes(), &editZones))
	require.Len(t, editZones.Items, 2)
	assertNoSecretLeak(t, "POST /providers/zones edit", editZonesRec.Body.String(), cfTok)

	hzZonesRec := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":   "hetzner",
		"config": map[string]string{"api_token": "hz-test-tok"},
	}, sess)
	require.Equal(t, http.StatusBadRequest, hzZonesRec.Code)

	failZonesRec := env.doReq(http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": badTok},
	}, sess)
	require.Equal(t, http.StatusBadGateway, failZonesRec.Code, failZonesRec.Body.String())
	assert.Contains(t, failZonesRec.Body.String(), "[REDACTED]")
	assertNoSecretLeak(t, "POST /providers/zones error", failZonesRec.Body.String(), badTok)
}

func TestProviderConnectionStatusPersistenceAndReset(t *testing.T) {
	t.Parallel()

	ts, _ := newAllProvidersMockServer(t)
	reg := ipmgmt.NewRegistry()
	const okTok = "cf-persist-ok-tok"
	const badTok = "cf-inactive-tok"
	env := newTestEnv(t, func(cfg *Config) {
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)

	createRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name":   "cf-persist",
		"kind":   "cloudflare",
		"config": map[string]string{"api_token": okTok},
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var created ProviderDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	assert.Nil(t, created.LastTestOK)
	assert.Nil(t, created.LastTestAt)

	listByID := func(id int64) ProviderDTO {
		t.Helper()
		rec := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Items []ProviderDTO `json:"items"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		for _, item := range out.Items {
			if item.ID == id {
				return item
			}
		}
		t.Fatalf("provider %d not found in list", id)
		return ProviderDTO{}
	}

	// 1. POST /providers/{id}/test persists connected status across GET /providers.
	testRec := env.doReq(http.MethodPost, fmt.Sprintf("/api/v1/providers/%d/test", created.ID), nil, sess)
	require.Equal(t, http.StatusOK, testRec.Code)
	persisted := listByID(created.ID)
	require.NotNil(t, persisted.LastTestOK)
	assert.True(t, *persisted.LastTestOK)
	assert.NotNil(t, persisted.LastTestAt)
	assert.NotEmpty(t, persisted.LastTestDetail)

	// 2. Unsaved draft config tested via POST /providers/test does NOT overwrite persisted status.
	draftRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
		"config":      map[string]string{"api_token": badTok},
	}, sess)
	require.Equal(t, http.StatusOK, draftRec.Code)
	stillConnected := listByID(created.ID)
	require.NotNil(t, stillConnected.LastTestOK)
	assert.True(t, *stillConnected.LastTestOK)

	// 3. Rename-only PATCH preserves persisted connection status.
	renameRec := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/providers/%d", created.ID), map[string]any{
		"name": "cf-persist-renamed",
	}, sess)
	require.Equal(t, http.StatusOK, renameRec.Code)
	var renamed ProviderDTO
	require.NoError(t, json.Unmarshal(renameRec.Body.Bytes(), &renamed))
	require.NotNil(t, renamed.LastTestOK)
	assert.True(t, *renamed.LastTestOK)

	// 4. Config change via PATCH resets persisted connection status.
	patchCfgRec := env.doReq(http.MethodPatch, fmt.Sprintf("/api/v1/providers/%d", created.ID), map[string]any{
		"config": map[string]string{"api_token": badTok},
	}, sess)
	require.Equal(t, http.StatusOK, patchCfgRec.Code)
	var patched ProviderDTO
	require.NoError(t, json.Unmarshal(patchCfgRec.Body.Bytes(), &patched))
	assert.Nil(t, patched.LastTestOK)
	assert.Nil(t, patched.LastTestAt)
	assert.Empty(t, patched.LastTestDetail)

	// 5. Testing unchanged saved config via POST /providers/test persists failed status.
	unchangedTestRec := env.doReq(http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": created.ID,
		"config":      map[string]string{},
	}, sess)
	require.Equal(t, http.StatusOK, unchangedTestRec.Code)
	persistedFail := listByID(created.ID)
	require.NotNil(t, persistedFail.LastTestOK)
	assert.False(t, *persistedFail.LastTestOK)
	assert.NotEmpty(t, persistedFail.LastTestDetail)
}
