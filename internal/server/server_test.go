package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
	"github.com/prorok210/waygate/web"
)

type testEnv struct {
	srv      *Server
	st       *store.Store
	box      *crypto.Box
	nowMu    sync.Mutex
	now      time.Time
	adminPwd string
}

func newTestEnv(t *testing.T, opts ...func(*Config)) *testEnv {
	t.Helper()

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, crypto.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	box, err := crypto.NewBox(key)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}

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
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	env.srv = srv

	tok, err := crypto.RandomToken(18)
	if err != nil {
		t.Fatalf("random pwd: %v", err)
	}
	env.adminPwd = "Adm!" + tok
	if _, err := srv.Auth().CreateAdmin(context.Background(), "admin", env.adminPwd); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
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
	if err != nil || def != DefaultAdminListenAddr {
		t.Fatalf("NormalizeAdminListenAddr(\"\") = (%q, %v), want %q", def, err, DefaultAdminListenAddr)
	}

	valid := []string{
		"127.0.0.1:8090",
		"127.0.0.5:8443",
		"[::1]:8090",
		"10.250.0.1:8090",
		"172.28.240.1:8090",
		"192.168.10.5:8090",
		"[fd00:db8::1]:8090",
	}
	for _, addr := range valid {
		if err := ValidateAdminListenAddr(addr); err != nil {
			t.Fatalf("expected %q valid, got %v", addr, err)
		}
	}

	invalid := []string{
		"",
		" 127.0.0.1:8090",
		":8090",
		"0.0.0.0:8090",
		"[::]:8090",
		"198.51.100.10:8090",
		"203.0.113.5:8090",
		"[2001:db8::1]:8090",
		"100.64.0.1:8090",
		"169.254.1.1:8090",
		"[fe80::1]:8090",
		"[fe80::1%eth0]:8090",
		"example.com:8090",
		"localhost:8090",
		"127.0.0.1:0",
		"127.0.0.1:08090",
		"127.0.0.1:70000",
	}
	for _, addr := range invalid {
		if err := ValidateAdminListenAddr(addr); !errors.Is(err, ErrUnsafeListenAddr) {
			t.Fatalf("expected ErrUnsafeListenAddr for %q, got %v", addr, err)
		}
	}

	if _, err := NewHTTPServer("0.0.0.0:8090", http.NotFoundHandler()); !errors.Is(err, ErrUnsafeListenAddr) {
		t.Fatalf("NewHTTPServer should reject wildcard bind, got %v", err)
	}
	hs, err := NewHTTPServer("", http.NotFoundHandler())
	if err != nil || hs.Addr != DefaultAdminListenAddr {
		t.Fatalf("NewHTTPServer default failed: hs=%v err=%v", hs, err)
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

type mockNodeController struct {
	syncHash    string
	restartVer  string
	syncCalls   int
	restartCall int
}

func (m *mockNodeController) SyncNode(_ context.Context, _ int64) (string, error) {
	m.syncCalls++
	return m.syncHash, nil
}
func (m *mockNodeController) RestartNode(_ context.Context, _ int64) (string, error) {
	m.restartCall++
	return m.restartVer, nil
}
func (m *mockNodeController) ReconcileCluster(_ context.Context) error { return nil }

func TestNodesUsersAndSubscriptionsAPI(t *testing.T) {
	// First check nil NodeController fails closed with 503.
	envNil := newTestEnv(t)
	sessNil := envNil.login(t)

	exitKP, err := xray.GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair exit: %v", err)
	}
	privKey := exitKP.PrivateKey
	rec := envNil.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-1",
		"role":                "exit",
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
	if rec.Code != http.StatusCreated {
		t.Fatalf("create node failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "POST /nodes", rec.Body.String(), privKey)

	var createdNode NodeDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &createdNode); err != nil {
		t.Fatalf("decode node: %v", err)
	}

	// Sync & Restart with nil NodeController -> 503.
	if r := envNil.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(createdNode.ID, 10)+"/sync", nil, sessNil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for nil NodeController sync, got %d", r.Code)
	}
	if r := envNil.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(createdNode.ID, 10)+"/restart", nil, sessNil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for nil NodeController restart, got %d", r.Code)
	}

	// Now test with mock NodeController wired.
	nc := &mockNodeController{syncHash: "sha256:abc123", restartVer: "25.1.1"}
	env := newTestEnv(t, func(cfg *Config) { cfg.Nodes = nc })
	sess := env.login(t)

	// Reject external reality_dest pointing to loopback or RFC 1918.
	badNode := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":         "bad-relay",
		"role":         "relay",
		"agent_addr":   "10.250.0.2:9223",
		"public_ipv4":  "203.0.113.20",
		"reality_mode": "external",
		"reality_sni":  "cdn.example.com",
		"reality_dest": "127.0.0.1:443",
	}, sess)
	if badNode.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for loopback external dest, got %d", badNode.Code)
	}

	// Reject public IP in agent_addr, numeric IPv4 obfuscation, and non-public/reserved IPs in public_ipv4/v6.
	for _, badPayload := range []map[string]any{
		{"name": "bad-agent-pub", "role": "relay", "agent_addr": "198.51.100.5:9223", "public_ipv4": "203.0.113.20"},
		{"name": "bad-agent-oct", "role": "relay", "agent_addr": "0177.0.0.1:9223", "public_ipv4": "203.0.113.20"},
		{"name": "bad-pub-ip", "role": "relay", "agent_addr": "10.250.0.2:9223", "public_ipv4": "127.0.0.1"},
		{"name": "bad-6to4-ip", "role": "relay", "agent_addr": "10.250.0.2:9223", "public_ipv4": "192.88.99.1"},
		{"name": "bad-sitelocal-v6", "role": "relay", "agent_addr": "10.250.0.2:9223", "public_ipv6": "fec0::1"},
	} {
		if r := env.doReq(http.MethodPost, "/api/v1/nodes", badPayload, sess); r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid node payload %v, got %d", badPayload["name"], r.Code)
		}
	}

	// Create valid relay node with relay_slot_ports and reality_private_key.
	relayKP, err := xray.GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair relay: %v", err)
	}
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          "10.250.0.2:9223",
		"public_ipv4":         "203.0.113.20",
		"reality_mode":        "external",
		"reality_sni":         "cdn.example.com",
		"reality_dest":        "cdn.example.com:443",
		"relay_slot_ports":    map[int]int{1: 4443},
		"reality_private_key": relayKP.PrivateKey,
		"reality_public_key":  relayKP.PublicKey,
		"reality_short_id":    "deadbeef",
	}, sess)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create relay node failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "create relay", rec.Body.String(), relayKP.PrivateKey)
	var relay NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &relay)
	if relay.RelaySlotPorts[1] != 4443 {
		t.Fatalf("expected relay_slot_ports[1]=4443, got %+v", relay.RelaySlotPorts)
	}

	// Create a disabled node too and verify ?enabled=true vs ?enabled=false filtering.
	disRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "relay-disabled",
		"role":        "relay",
		"agent_addr":  "10.250.0.3:9223",
		"public_ipv4": "203.0.113.21",
		"enabled":     false,
	}, sess)
	if disRec.Code != http.StatusCreated {
		t.Fatalf("create disabled node failed: %d %s", disRec.Code, disRec.Body.String())
	}

	// List, Patch, Sync, Restart, Delete node.
	listRec := env.doReq(http.MethodGet, "/api/v1/nodes?role=relay&enabled=true", nil, sess)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list nodes failed: %d", listRec.Code)
	}
	assertNoSecretLeak(t, "list nodes", listRec.Body.String(), privKey)
	var enabledNodes ListEnvelope[NodeDTO]
	if err := json.Unmarshal(listRec.Body.Bytes(), &enabledNodes); err != nil || len(enabledNodes.Items) != 1 || enabledNodes.Items[0].Name != "relay-1" {
		t.Fatalf("expected only enabled relay-1, got %s", listRec.Body.String())
	}

	disabledListRec := env.doReq(http.MethodGet, "/api/v1/nodes?enabled=false", nil, sess)
	if disabledListRec.Code != http.StatusOK {
		t.Fatalf("list disabled nodes failed: %d", disabledListRec.Code)
	}
	var disabledNodes ListEnvelope[NodeDTO]
	if err := json.Unmarshal(disabledListRec.Body.Bytes(), &disabledNodes); err != nil || len(disabledNodes.Items) != 1 || disabledNodes.Items[0].Name != "relay-disabled" {
		t.Fatalf("expected only disabled relay-disabled for ?enabled=false, got %s", disabledListRec.Body.String())
	}

	idStr := strconv.FormatInt(relay.ID, 10)
	patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{
		"host_label_base": "Relay EU",
	}, sess)
	if patchRec.Code != http.StatusOK || !strings.Contains(patchRec.Body.String(), "Relay EU") {
		t.Fatalf("patch node failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	syncRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/sync", nil, sess)
	if syncRec.Code != http.StatusOK || !strings.Contains(syncRec.Body.String(), "sha256:abc123") {
		t.Fatalf("sync node failed: %d %s", syncRec.Code, syncRec.Body.String())
	}
	restartRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+idStr+"/restart", nil, sess)
	if restartRec.Code != http.StatusOK || !strings.Contains(restartRec.Body.String(), "25.1.1") {
		t.Fatalf("restart node failed: %d %s", restartRec.Code, restartRec.Body.String())
	}

	// Reserved transit usernames (egress / egress-*) must be rejected on create and patch.
	for _, reserved := range []string{"egress", "egress-0", "egress-1", "EGRESS-2"} {
		if r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{"username": reserved}, sess); r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for reserved username %q on create, got %d", reserved, r.Code)
		}
	}

	// Users CRUD + rotate-token + subscription preview + QR SVG.
	exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":               "alice",
		"traffic_limit_bytes":    1073741824,
		"traffic_reset_strategy": "month",
		"expire_at":              exp.Format(time.RFC3339),
		"assigned_slot":          1,
		"allow_direct":           true,
		"note":                   "VIP",
	}, sess)
	if uRec.Code != http.StatusCreated {
		t.Fatalf("create user failed: %d %s", uRec.Code, uRec.Body.String())
	}
	var user UserDTO
	if err := json.Unmarshal(uRec.Body.Bytes(), &user); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if user.VLESSUUID == "" || user.SubToken == "" || !strings.HasPrefix(user.SubURL, "https://sub.example.com/sub/") {
		t.Fatalf("unexpected user DTO: %+v", user)
	}

	// List users with filters.
	ulRec := env.doReq(http.MethodGet, "/api/v1/users?status=active&slot=1", nil, sess)
	if ulRec.Code != http.StatusOK || !strings.Contains(ulRec.Body.String(), `"alice"`) {
		t.Fatalf("list users failed: %d %s", ulRec.Code, ulRec.Body.String())
	}

	// Patch user rejects reserved transit usernames.
	uidStr := strconv.FormatInt(user.ID, 10)
	for _, reserved := range []string{"egress", "egress-0", "EGRESS-1"} {
		if r := env.doReq(http.MethodPatch, "/api/v1/users/"+uidStr, map[string]any{"username": reserved}, sess); r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for reserved username %q on patch, got %d", reserved, r.Code)
		}
	}

	// Patch user: clear expire_at with explicit null + reset traffic.
	_ = env.st.AddUserTraffic(context.Background(), user.ID, 5000)
	upRec := env.doReq(http.MethodPatch, "/api/v1/users/"+uidStr, map[string]any{
		"expire_at":     nil,
		"reset_traffic": true,
		"status":        "disabled",
	}, sess)
	if upRec.Code != http.StatusOK {
		t.Fatalf("patch user failed: %d %s", upRec.Code, upRec.Body.String())
	}
	var patchedUser UserDTO
	_ = json.Unmarshal(upRec.Body.Bytes(), &patchedUser)
	if patchedUser.ExpireAt != nil || patchedUser.TrafficUsedBytes != 0 || patchedUser.Status != "disabled" {
		t.Fatalf("unexpected patched user: %+v", patchedUser)
	}

	// Rotate subscription token preserves VLESS UUID and updates sub_token & sub_url.
	rotRec := env.doReq(http.MethodPost, "/api/v1/users/"+uidStr+"/rotate-token", nil, sess)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("rotate-token failed: %d %s", rotRec.Code, rotRec.Body.String())
	}
	var rotated UserDTO
	_ = json.Unmarshal(rotRec.Body.Bytes(), &rotated)
	if rotated.SubToken == user.SubToken || rotated.VLESSUUID != user.VLESSUUID {
		t.Fatalf("rotate-token mismatch: old=%+v new=%+v", user, rotated)
	}

	// Subscription preview returns sub_url, all 4 formats, and real <svg QR.
	subRec := env.doReq(http.MethodGet, "/api/v1/users/"+uidStr+"/subscription", nil, sess)
	if subRec.Code != http.StatusOK {
		t.Fatalf("subscription preview failed: %d %s", subRec.Code, subRec.Body.String())
	}
	var subPrev SubscriptionPreviewDTO
	if err := json.Unmarshal(subRec.Body.Bytes(), &subPrev); err != nil {
		t.Fatalf("decode subscription preview: %v", err)
	}
	if subPrev.SubURL != rotated.SubURL ||
		!strings.HasSuffix(subPrev.Formats.VLESS, "?format=vless") ||
		!strings.HasSuffix(subPrev.Formats.SingBox, "?format=singbox") ||
		!strings.HasSuffix(subPrev.Formats.Clash, "?format=clash") ||
		!strings.HasSuffix(subPrev.Formats.HTML, "?format=html") ||
		!strings.HasPrefix(subPrev.QRSVG, "<svg") {
		t.Fatalf("unexpected subscription preview: %+v", subPrev)
	}

	// Delete user & node.
	if r := env.doReq(http.MethodDelete, "/api/v1/users/"+uidStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete user failed: %d", r.Code)
	}
	if r := env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete node failed: %d", r.Code)
	}

	// Verify audit log never recorded node private key, VLESS UUID, or sub_token.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=100", nil, sess)
	assertNoSecretLeak(t, "cluster audit", auditRec.Body.String(), privKey, user.VLESSUUID, user.SubToken, rotated.SubToken)
}

type mockUpstreamSvc struct {
	st *store.Store
}

func (m *mockUpstreamSvc) CreateUpstream(_ context.Context, _ string, _ int, _, _ string) (*store.Upstream, error) {
	return nil, errors.New("unused in this test")
}
func (m *mockUpstreamSvc) DeleteUpstream(ctx context.Context, _ string, _ int, upstreamID int64) error {
	return m.st.DeleteUpstream(ctx, upstreamID)
}
func (m *mockUpstreamSvc) ProbeUpstream(ctx context.Context, _ int, upstreamID int64, _ string) (upstream.ProbeResult, error) {
	now := time.Now().UTC()
	_ = m.st.UpdateUpstreamProbe(ctx, upstreamID, true, 42, "198.51.100.77", now, "")
	return upstream.ProbeResult{OK: true, RTTMs: 42, EgressIP: "198.51.100.77", ProbedAt: now}, nil
}
func (m *mockUpstreamSvc) ApplyUpstream(ctx context.Context, actor string, slot int, upstreamID int64, opts upstream.ApplyOptions) (*store.EgressSlot, error) {
	es, err := m.st.GetEgressSlot(ctx, slot)
	if err != nil {
		return nil, err
	}
	es.Mode = upstream.SlotModeUpstream
	es.ActiveUpstreamID = &upstreamID
	if opts.Label != nil {
		es.Label = strings.TrimSpace(*opts.Label)
	}
	if err := m.st.UpsertEgressSlot(ctx, es); err != nil {
		return nil, err
	}
	_ = m.st.AppendUpstreamHistory(ctx, &store.UpstreamHistory{Slot: slot, UpstreamID: &upstreamID, Mode: es.Mode, AppliedBy: actor})
	return es, nil
}
func (m *mockUpstreamSvc) SetSlotMode(ctx context.Context, actor string, slot int, mode string) (*store.EgressSlot, error) {
	return m.SetSlotModeWithOptions(ctx, actor, slot, mode, upstream.SetModeOptions{})
}
func (m *mockUpstreamSvc) SetSlotModeWithOptions(ctx context.Context, actor string, slot int, mode string, opts upstream.SetModeOptions) (*store.EgressSlot, error) {
	es, err := m.st.GetEgressSlot(ctx, slot)
	if err != nil {
		return nil, err
	}
	es.Mode = mode
	es.ActiveUpstreamID = nil
	if opts.Label != nil {
		es.Label = strings.TrimSpace(*opts.Label)
	}
	if err := m.st.UpsertEgressSlot(ctx, es); err != nil {
		return nil, err
	}
	_ = m.st.AppendUpstreamHistory(ctx, &store.UpstreamHistory{Slot: slot, Mode: mode, AppliedBy: actor})
	return es, nil
}
func (m *mockUpstreamSvc) RollbackSlot(ctx context.Context, actor string, slot int) (*store.EgressSlot, error) {
	return m.SetSlotMode(ctx, actor, slot, upstream.SlotModeBlackhole)
}

type mockIPSvc struct {
	st *store.Store
}

func (m *mockIPSvc) RunChecks(ctx context.Context, nodeID int64) ([]store.IPCheck, error) {
	c := &store.IPCheck{
		NodeID: nodeID,
		IP:     "198.51.100.10",
		Family: "ipv4",
		Port:   443,
		OK:     true,
		RTTMs:  19,
		Detail: "ok",
	}
	if err := m.st.InsertIPCheck(ctx, c); err != nil {
		return nil, err
	}
	return []store.IPCheck{*c}, nil
}
func (m *mockIPSvc) PlanRotation(ctx context.Context, _ string, req PlanRotationRequest) (*store.IPRotation, error) {
	rot := &store.IPRotation{
		NodeID:       req.NodeID,
		ProviderID:   req.ProviderID,
		State:        "planned",
		OldIPv4:      "198.51.100.10",
		NewIPv4:      req.NewIPv4,
		PlanJSON:     `{"steps":["gate","cutover","verify"]}`,
		RollbackJSON: `{"restore_ipv4":"198.51.100.10"}`,
	}
	if err := m.st.CreateIPRotation(ctx, rot); err != nil {
		return nil, err
	}
	return rot, nil
}
func (m *mockIPSvc) transition(ctx context.Context, id int64, nextState string) (*store.IPRotation, error) {
	rot, err := m.st.GetIPRotationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	rot.State = nextState
	if err := m.st.UpdateIPRotation(ctx, rot); err != nil {
		return nil, err
	}
	return rot, nil
}
func (m *mockIPSvc) GateRotation(ctx context.Context, _ string, id int64) (*store.IPRotation, error) {
	return m.transition(ctx, id, "gated")
}
func (m *mockIPSvc) CutoverRotation(ctx context.Context, _ string, id int64) (*store.IPRotation, error) {
	return m.transition(ctx, id, "verifying")
}
func (m *mockIPSvc) VerifyRotation(ctx context.Context, _ string, id int64) (*store.IPRotation, error) {
	return m.transition(ctx, id, "completed")
}
func (m *mockIPSvc) RollbackRotation(ctx context.Context, _ string, id int64) (*store.IPRotation, error) {
	return m.transition(ctx, id, "rolled_back")
}

func TestMetricsAlertsSlotsUpstreamsAndIPManagementAPI(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	ctx := context.Background()

	// Seed a node and metric samples.
	node := &store.Node{
		Name:       "exit-main",
		Role:       "exit",
		AgentAddr:  "10.250.0.1:9223",
		PublicIPv4: "198.51.100.10",
		Enabled:    true,
	}
	if err := env.st.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	nowTS := env.currentTime().Unix()
	_ = env.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID: node.ID, TS: nowTS - 120, CPUPct: 20, MemUsedBytes: 100, MemTotalBytes: 400,
		NetRxBps: 1000, NetTxBps: 2000, DiskUsedPct: 40, Load1: 0.5, XrayUp: true, ActiveUsers: 3,
	})
	_ = env.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID: node.ID, TS: nowTS - 30, CPUPct: 35, MemUsedBytes: 200, MemTotalBytes: 400,
		NetRxBps: 3000, NetTxBps: 4000, DiskUsedPct: 42, Load1: 0.8, XrayUp: true, ActiveUsers: 4,
	})

	// 1. Metrics summary + timeseries.
	sumRec := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("metrics/summary failed: %d %s", sumRec.Code, sumRec.Body.String())
	}
	var summary MetricsSummaryResponse
	if err := json.Unmarshal(sumRec.Body.Bytes(), &summary); err != nil || len(summary.Nodes) != 1 || !summary.Nodes[0].XrayUp || summary.Nodes[0].CPUPct != 35 {
		t.Fatalf("unexpected metrics summary: %s", sumRec.Body.String())
	}

	tsRec := env.doReq(http.MethodGet, "/api/v1/metrics/timeseries?node_id="+strconv.FormatInt(node.ID, 10)+"&range=1h", nil, sess)
	if tsRec.Code != http.StatusOK {
		t.Fatalf("metrics/timeseries failed: %d %s", tsRec.Code, tsRec.Body.String())
	}
	var tsResp MetricsTimeseriesResponse
	if err := json.Unmarshal(tsRec.Body.Bytes(), &tsResp); err != nil || len(tsResp.Points) != 2 || tsResp.Range != "1h" {
		t.Fatalf("unexpected timeseries: %s", tsRec.Body.String())
	}
	if badRange := env.doReq(http.MethodGet, "/api/v1/metrics/timeseries?node_id="+strconv.FormatInt(node.ID, 10)+"&range=99d", nil, sess); badRange.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid range, got %d", badRange.Code)
	}

	// 2. Alert rules CRUD + alert events enrichment.
	ruleRec := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "High CPU",
		"metric":       "cpu_pct",
		"operator":     ">=",
		"threshold":    85.0,
		"duration_sec": 60,
		"severity":     "critical",
	}, sess)
	if ruleRec.Code != http.StatusCreated {
		t.Fatalf("create alert rule failed: %d %s", ruleRec.Code, ruleRec.Body.String())
	}
	var rule AlertRuleDTO
	_ = json.Unmarshal(ruleRec.Body.Bytes(), &rule)

	ruleIDStr := strconv.FormatInt(rule.ID, 10)
	muteAt := env.currentTime().Add(time.Hour).Format(time.RFC3339)
	if r := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{"muted_until": muteAt}, sess); r.Code != http.StatusOK {
		t.Fatalf("mute alert rule failed: %d %s", r.Code, r.Body.String())
	}
	unmuteRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{"muted_until": nil}, sess)
	if unmuteRec.Code != http.StatusOK {
		t.Fatalf("unmute alert rule failed: %d %s", unmuteRec.Code, unmuteRec.Body.String())
	}
	var unmuted AlertRuleDTO
	_ = json.Unmarshal(unmuteRec.Body.Bytes(), &unmuted)
	if unmuted.MutedUntil != nil {
		t.Fatalf("expected muted_until cleared, got %v", unmuted.MutedUntil)
	}

	_ = env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID: rule.ID, NodeID: &node.ID, State: "firing", Value: 91.5, Message: "cpu high",
	})
	evRec := env.doReq(http.MethodGet, "/api/v1/alerts/events?state=firing&limit=10", nil, sess)
	if evRec.Code != http.StatusOK || !strings.Contains(evRec.Body.String(), `"High CPU"`) || !strings.Contains(evRec.Body.String(), `"exit-main"`) {
		t.Fatalf("unexpected alert events: %d %s", evRec.Code, evRec.Body.String())
	}
	if r := env.doReq(http.MethodGet, "/api/v1/alerts/rules", nil, sess); r.Code != http.StatusOK {
		t.Fatalf("list alert rules failed: %d", r.Code)
	}
	if r := env.doReq(http.MethodDelete, "/api/v1/alerts/rules/"+ruleIDStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete alert rule failed: %d", r.Code)
	}

	// 3. Slots & Upstreams: default DB create works without UpstreamService; secret never leaked.
	vlessSecretUUID, _ := generateUUIDv4()
	rawVLESS := "vless://" + vlessSecretUUID + "@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#Upstream-EU"
	upRec := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]any{
		"name":       "EU-Proxy",
		"raw_config": rawVLESS,
	}, sess)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("create upstream failed: %d %s", upRec.Code, upRec.Body.String())
	}
	assertNoSecretLeak(t, "POST upstream", upRec.Body.String(), vlessSecretUUID, rawVLESS)
	var createdUp UpstreamDTO
	_ = json.Unmarshal(upRec.Body.Bytes(), &createdUp)

	// Reject slot 0 and private IP upstream.
	if r := env.doReq(http.MethodPost, "/api/v1/slots/0/upstreams", map[string]any{"raw_config": rawVLESS}, sess); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for slot 0, got %d", r.Code)
	}
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]any{"raw_config": "socks5://127.0.0.1:1080"}, sess); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for loopback upstream, got %d", r.Code)
	}

	// Probe/apply/rollback fail closed with 503 when UpstreamService is nil.
	upIDStr := strconv.FormatInt(createdUp.ID, 10)
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams/"+upIDStr+"/probe", nil, sess); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 nil upstream probe, got %d", r.Code)
	}
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{"upstream_id": createdUp.ID}, sess); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 nil upstream apply, got %d", r.Code)
	}
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/rollback", nil, sess); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 nil upstream rollback, got %d", r.Code)
	}

	// Wire mock UpstreamService and test probe -> apply -> conflict on deleting active -> rollback -> delete!
	env.srv.upstreams = &mockUpstreamSvc{st: env.st}
	probeRec := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams/"+upIDStr+"/probe", nil, sess)
	if probeRec.Code != http.StatusOK || !strings.Contains(probeRec.Body.String(), "198.51.100.77") {
		t.Fatalf("probe upstream failed: %d %s", probeRec.Code, probeRec.Body.String())
	}
	applyRec := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"upstream_id": createdUp.ID,
		"label":       "EU Exit",
	}, sess)
	if applyRec.Code != http.StatusOK || !strings.Contains(applyRec.Body.String(), `"EU Exit"`) {
		t.Fatalf("apply upstream failed: %d %s", applyRec.Code, applyRec.Body.String())
	}
	// Cannot delete active upstream -> 409 Conflict.
	if r := env.doReq(http.MethodDelete, "/api/v1/slots/1/upstreams/"+upIDStr, nil, sess); r.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting active upstream, got %d", r.Code)
	}
	// GET /api/v1/slots must never expose config_enc or secret UUID.
	slotsRec := env.doReq(http.MethodGet, "/api/v1/slots", nil, sess)
	if slotsRec.Code != http.StatusOK {
		t.Fatalf("list slots failed: %d", slotsRec.Code)
	}
	assertNoSecretLeak(t, "GET /slots", slotsRec.Body.String(), vlessSecretUUID, rawVLESS)

	// Rollback switches slot to blackhole, then deleting inactive upstream succeeds.
	rbRec := env.doReq(http.MethodPost, "/api/v1/slots/1/rollback", nil, sess)
	if rbRec.Code != http.StatusOK || !strings.Contains(rbRec.Body.String(), `"blackhole"`) {
		t.Fatalf("rollback slot failed: %d %s", rbRec.Code, rbRec.Body.String())
	}
	if r := env.doReq(http.MethodDelete, "/api/v1/slots/1/upstreams/"+upIDStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete inactive upstream failed: %d %s", r.Code, r.Body.String())
	}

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
		if r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid provider %v, got %d body=%s", badProv["name"], r.Code, r.Body.String())
		}
		assertNoSecretLeak(t, "rejected provider error", r.Body.String(), badTokenSecret, "validtok123")
	}

	// Valid provider: secret values encrypted, ONLY configured_keys returned!
	providerSecret, _ := crypto.RandomToken(24)
	provRec := env.doReq(http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "cf-prod",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": providerSecret,
			"zone_id":   "zone-example-001",
		},
	}, sess)
	if provRec.Code != http.StatusCreated {
		t.Fatalf("create provider failed: %d %s", provRec.Code, provRec.Body.String())
	}
	assertNoSecretLeak(t, "POST /providers", provRec.Body.String(), providerSecret, "zone-example-001")
	var prov ProviderDTO
	_ = json.Unmarshal(provRec.Body.Bytes(), &prov)
	if len(prov.ConfiguredKeys) != 2 || prov.ConfiguredKeys[0] != "api_token" || prov.ConfiguredKeys[1] != "zone_id" {
		t.Fatalf("unexpected configured_keys: %+v", prov.ConfiguredKeys)
	}
	provListRec := env.doReq(http.MethodGet, "/api/v1/providers", nil, sess)
	if provListRec.Code != http.StatusOK {
		t.Fatalf("list providers failed: %d", provListRec.Code)
	}
	assertNoSecretLeak(t, "GET /providers", provListRec.Body.String(), providerSecret, "zone-example-001")

	// 5. IP checks & rotations: 503 when IPService is nil, full flow when wired.
	if r := env.doReq(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": node.ID}, sess); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 nil IPService checks/run, got %d", r.Code)
	}
	if r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{"node_id": node.ID, "new_ipv4": "203.0.113.99"}, sess); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 nil IPService rotations/plan, got %d", r.Code)
	}

	env.srv.ip = &mockIPSvc{st: env.st}
	runCheckRec := env.doReq(http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": node.ID}, sess)
	if runCheckRec.Code != http.StatusOK || !strings.Contains(runCheckRec.Body.String(), "198.51.100.10") {
		t.Fatalf("ip/checks/run failed: %d %s", runCheckRec.Code, runCheckRec.Body.String())
	}
	if r := env.doReq(http.MethodGet, "/api/v1/ip/checks?limit=10", nil, sess); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"exit-main"`) {
		t.Fatalf("list ip/checks failed: %d %s", r.Code, r.Body.String())
	}

	// Reject reserved IPs (fec0::1, 192.88.99.1) and invalid domains on rotation plan.
	for _, badPlan := range []map[string]any{
		{"node_id": node.ID, "new_ipv4": "192.88.99.1"},
		{"node_id": node.ID, "new_ipv6": "fec0::1"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "localhost"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "198.51.100.10"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "node.internal"},
		{"node_id": node.ID, "new_ipv4": "203.0.113.99", "domain": "bad host"},
	} {
		if r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", badPlan, sess); r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid rotation plan %v, got %d body=%s", badPlan, r.Code, r.Body.String())
		}
	}

	planRec := env.doReq(http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":     node.ID,
		"provider_id": prov.ID,
		"new_ipv4":    "203.0.113.99",
		"domain":      "exit.example.com",
	}, sess)
	if planRec.Code != http.StatusCreated {
		t.Fatalf("rotations/plan failed: %d %s", planRec.Code, planRec.Body.String())
	}
	var rot IPRotationDTO
	_ = json.Unmarshal(planRec.Body.Bytes(), &rot)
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
		if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"`+step.state+`"`) {
			t.Fatalf("rotation %s failed: %d %s", step.action, r.Code, r.Body.String())
		}
	}
	if r := env.doReq(http.MethodGet, "/api/v1/ip/rotations?node_id="+strconv.FormatInt(node.ID, 10), nil, sess); r.Code != http.StatusOK {
		t.Fatalf("list rotations failed: %d", r.Code)
	}
	if r := env.doReq(http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(prov.ID, 10), nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete provider failed: %d", r.Code)
	}

	// Audit log filtering + strict secret check.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?actor=admin&limit=50&offset=0", nil, sess)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("audit list failed: %d", auditRec.Code)
	}
	assertNoSecretLeak(t, "ops audit", auditRec.Body.String(), vlessSecretUUID, rawVLESS, providerSecret, "zone-example-001")
}

type errIPSvc struct {
	err error
}

func (e errIPSvc) RunChecks(_ context.Context, _ int64) ([]store.IPCheck, error) { return nil, e.err }
func (e errIPSvc) PlanRotation(_ context.Context, _ string, _ PlanRotationRequest) (*store.IPRotation, error) {
	return nil, e.err
}
func (e errIPSvc) GateRotation(_ context.Context, _ string, _ int64) (*store.IPRotation, error) {
	return nil, e.err
}
func (e errIPSvc) CutoverRotation(_ context.Context, _ string, _ int64) (*store.IPRotation, error) {
	return nil, e.err
}
func (e errIPSvc) VerifyRotation(_ context.Context, _ string, _ int64) (*store.IPRotation, error) {
	return nil, e.err
}
func (e errIPSvc) RollbackRotation(_ context.Context, _ string, _ int64) (*store.IPRotation, error) {
	return nil, e.err
}

func TestIPServiceErrorStatusMapping(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-err", Role: "exit", AgentAddr: "10.250.0.5:9223", PublicIPv4: "198.51.100.15", Enabled: true}
	if err := env.st.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}
	rot := &store.IPRotation{NodeID: node.ID, State: "planned", OldIPv4: "198.51.100.15", NewIPv4: "203.0.113.15"}
	if err := env.st.CreateIPRotation(ctx, rot); err != nil {
		t.Fatalf("CreateIPRotation: %v", err)
	}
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
		env.srv.ip = errIPSvc{err: tc.err}
		rec := env.doReq(http.MethodPost, rotPath, nil, sess)
		if rec.Code != tc.wantStatus {
			t.Fatalf("%s: status=%d, want %d (body=%s)", tc.name, rec.Code, tc.wantStatus, rec.Body.String())
		}
		var errEnv ErrorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &errEnv); err != nil || errEnv.Code != tc.wantCode {
			t.Fatalf("%s: unexpected error envelope: %s", tc.name, rec.Body.String())
		}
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
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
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
	sess := env.login(t)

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
	}
	for i, tc := range validAddrs {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":       "node-valid-" + strconv.Itoa(i),
			"role":       "exit",
			"agent_addr": tc.in,
		}, sess)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected valid agent_addr %q accepted, got %d body=%s", tc.in, rec.Code, rec.Body.String())
		}
		var dto NodeDTO
		_ = json.Unmarshal(rec.Body.Bytes(), &dto)
		if dto.AgentAddr != tc.want {
			t.Fatalf("canonical agent_addr for %q = %q, want %q", tc.in, dto.AgentAddr, tc.want)
		}
	}

	invalidAddrs := []string{
		"evil.example.com:9223",
		"agent.internal:9223",
		"localhost:9223",
		"exit-1.wg:9223",
		"https://10.250.0.1:9223",
		"http://127.0.0.1:9223",
		"10.250.0.1:+9223",
		"10.250.0.1:09223",
		"10.250.0.1:0",
		"10.250.0.1:65536",
		"198.51.100.5:9223",
		"[2001:db8::1]:9223",
		"100.64.0.1:9223",
		"169.254.1.1:9223",
		"[fe80::1]:9223",
		"[fd00:db8::1%eth0]:9223",
		"[::ffff:10.250.0.1]:9223",
		"[127.0.0.1]:9223",
		"0.0.0.0:9223",
		"[::]:9223",
		"127.1:9223",
		"0177.0.0.1:9223",
	}
	for i, bad := range invalidAddrs {
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":       "node-bad-" + strconv.Itoa(i),
			"role":       "relay",
			"agent_addr": bad,
		}, sess)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid agent_addr %q, got %d body=%s", bad, rec.Code, rec.Body.String())
		}
	}
}

type capturingIPSvc struct {
	mockIPSvc
	lastReq PlanRotationRequest
}

func (c *capturingIPSvc) PlanRotation(ctx context.Context, actor string, req PlanRotationRequest) (*store.IPRotation, error) {
	c.lastReq = req
	return c.mockIPSvc.PlanRotation(ctx, actor, req)
}

func TestIPRotationPlanExtendedFieldsAndNoDuplicateAudit(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-rot", Role: "exit", AgentAddr: "10.250.0.10:9223", PublicIPv4: "198.51.100.10", Enabled: true}
	if err := env.st.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	// Seed cloudflare, hetzner, and manual providers.
	cfProv := &store.Provider{Name: "cf-dns", Kind: ipmgmt.ProviderKindCloudflare}
	if err := env.st.CreateProvider(ctx, cfProv); err != nil {
		t.Fatalf("CreateProvider cf: %v", err)
	}
	hzProv := &store.Provider{Name: "hz-ip", Kind: ipmgmt.ProviderKindHetzner}
	if err := env.st.CreateProvider(ctx, hzProv); err != nil {
		t.Fatalf("CreateProvider hz: %v", err)
	}
	manProv := &store.Provider{Name: "man-ip", Kind: ipmgmt.ProviderKindManual}
	if err := env.st.CreateProvider(ctx, manProv); err != nil {
		t.Fatalf("CreateProvider manual: %v", err)
	}

	capIP := &capturingIPSvc{mockIPSvc: mockIPSvc{st: env.st}}
	env.srv.ip = capIP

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
		if r.Code != tc.wantStatus {
			t.Fatalf("%s: status=%d, want %d (body=%s)", tc.name, r.Code, tc.wantStatus, r.Body.String())
		}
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
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid extended rotation plan failed: %d %s", rec.Code, rec.Body.String())
	}
	if capIP.lastReq.DNSProviderID == nil || *capIP.lastReq.DNSProviderID != cfProv.ID ||
		!capIP.lastReq.AllocateIPv4 || !capIP.lastReq.AllocateIPv6 || capIP.lastReq.Domain != "exit.example.com" {
		t.Fatalf("unexpected forwarded PlanRotationRequest: %+v", capIP.lastReq)
	}

	// Run gate -> cutover -> verify -> rollback and verify handlers_ops.go did NOT double-record ip.rotation.* audit rows.
	var rot IPRotationDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &rot)
	rotIDStr := strconv.FormatInt(rot.ID, 10)
	for _, act := range []string{"gate", "cutover", "verify", "rollback"} {
		r := env.doReq(http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/"+act, nil, sess)
		if r.Code != http.StatusOK {
			t.Fatalf("rotation %s failed: %d %s", act, r.Code, r.Body.String())
		}
	}
	logs, err := env.st.ListAuditLogs(ctx, store.AuditLogFilter{Limit: 100})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	for _, l := range logs {
		if strings.HasPrefix(l.Action, "ip.rotation.") {
			t.Fatalf("handlers_ops.go must delegate rotation audit to IPService, found duplicate entry %+v", l)
		}
	}
}

type mockLiveSyncNodeController struct {
	mockNodeController
	liveSyncCalls int
	liveSyncErr   error
}

func (m *mockLiveSyncNodeController) SyncUsersLive(_ context.Context) error {
	m.liveSyncCalls++
	return m.liveSyncErr
}

func TestUserMutationsTriggerLiveUserSync(t *testing.T) {
	nc := &mockLiveSyncNodeController{}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.login(t)

	// 1. Creating an active user triggers SyncUsersLive.
	r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":      "live-alice",
		"status":        "active",
		"assigned_slot": 0,
		"allow_direct":  true,
	}, sess)
	if r.Code != http.StatusCreated || nc.liveSyncCalls != 1 {
		t.Fatalf("create active user: status=%d calls=%d body=%s", r.Code, nc.liveSyncCalls, r.Body.String())
	}
	var alice UserDTO
	_ = json.Unmarshal(r.Body.Bytes(), &alice)
	aliceID := strconv.FormatInt(alice.ID, 10)

	// 2. Creating a disabled user does NOT trigger SyncUsersLive.
	r = env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username": "inactive-bob",
		"status":   "disabled",
	}, sess)
	if r.Code != http.StatusCreated || nc.liveSyncCalls != 1 {
		t.Fatalf("create disabled user should not sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	var bob UserDTO
	_ = json.Unmarshal(r.Body.Bytes(), &bob)
	bobID := strconv.FormatInt(bob.ID, 10)

	// 3. Patching note-only on active user does NOT trigger SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"note": "updated note"}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 1 {
		t.Fatalf("note-only patch should not sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}

	// 4. Patching assigned_slot on active user triggers SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"assigned_slot": 1}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 2 {
		t.Fatalf("slot change on active user should sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}

	// 5. Patching allow_direct on active user triggers SyncUsersLive.
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"allow_direct": false}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 3 {
		t.Fatalf("allow_direct change on active user should sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}

	// 6. Disabling active user triggers SyncUsersLive; deleting disabled bob does NOT.
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"status": "disabled"}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 4 {
		t.Fatalf("disabling active user should sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	r = env.doReq(http.MethodDelete, "/api/v1/users/"+bobID, nil, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 4 {
		t.Fatalf("deleting disabled user should not sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}

	// 7. Re-activating alice with SyncUsersLive failing preserves DB write and surfaces warning header without leaking raw error.
	nc.liveSyncErr = errors.New("dial tcp 10.250.0.1:9223: internal-secret-canary")
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+aliceID, map[string]any{"status": "active"}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 5 {
		t.Fatalf("re-activating user when sync fails must preserve DB write: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	if r.Header().Get("X-Waygate-Sync-Warning") != "live user sync failed" {
		t.Fatalf("expected X-Waygate-Sync-Warning header, got %q", r.Header().Get("X-Waygate-Sync-Warning"))
	}
	if strings.Contains(r.Body.String(), "internal-secret-canary") || strings.Contains(r.Header().Get("X-Waygate-Sync-Warning"), "internal-secret-canary") {
		t.Fatal("raw sync error must not leak to HTTP response")
	}
	storedAlice, err := env.st.GetUserByID(context.Background(), alice.ID)
	if err != nil || storedAlice.Status != "active" {
		t.Fatalf("expected DB write preserved as active, got %+v err=%v", storedAlice, err)
	}

	// 8. Deleting active user triggers SyncUsersLive.
	nc.liveSyncErr = nil
	r = env.doReq(http.MethodDelete, "/api/v1/users/"+aliceID, nil, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 6 {
		t.Fatalf("deleting active user should sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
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
	sess := env.login(t)
	ctx := context.Background()

	node := &store.Node{Name: "exit-fast", Role: "exit", AgentAddr: "10.250.0.11:9223", PublicIPv4: "198.51.100.11", Enabled: true}
	if err := env.st.CreateNode(ctx, node); err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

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
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics/summary failed: %d %s", rec.Code, rec.Body.String())
	}
	if fastMock.getCalls != 1 || fastMock.listCalls != 0 {
		t.Fatalf("expected O(1) GetLatestMetricSample called once and ListMetricSamples never called, got get=%d list=%d", fastMock.getCalls, fastMock.listCalls)
	}
	var summary MetricsSummaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil || len(summary.Nodes) != 1 || summary.Nodes[0].CPUPct != 47.5 || summary.Nodes[0].ActiveUsers != 7 {
		t.Fatalf("unexpected summary from fast path: %s", rec.Body.String())
	}

	// When GetLatestMetricSample returns ErrNotFound, it must NOT fall back to ListMetricSamples.
	fastMock.sample = nil
	fastMock.err = store.ErrNotFound
	rec2 := env.doReq(http.MethodGet, "/api/v1/metrics/summary", nil, sess)
	if rec2.Code != http.StatusOK || fastMock.listCalls != 0 {
		t.Fatalf("ErrNotFound must not fall back to ListMetricSamples: status=%d listCalls=%d", rec2.Code, fastMock.listCalls)
	}

	// Fallback path works when store implements only ListMetricSamples.
	fallbackMock := &mockListerOnlyMetricStore{
		listResult: []store.MetricSample{{NodeID: node.ID, CPUPct: 22.0, XrayUp: true}},
	}
	got, ok := fetchLatestMetricSample(ctx, fallbackMock, node.ID, env.currentTime())
	if !ok || got.CPUPct != 22.0 || fallbackMock.listCalls != 1 {
		t.Fatalf("fallback lister failed: ok=%v sample=%+v listCalls=%d", ok, got, fallbackMock.listCalls)
	}
}

type brokenLabelUpstreamSvc struct {
	mockUpstreamSvc
}

func (b *brokenLabelUpstreamSvc) SetSlotModeWithOptions(ctx context.Context, _ string, slot int, mode string, opts upstream.SetModeOptions) (*store.EgressSlot, error) {
	// Attempt to persist a slot missing TransitUUID so UpsertEgressSlot fails with store.ErrInvalidInput.
	label := ""
	if opts.Label != nil {
		label = strings.TrimSpace(*opts.Label)
	}
	es := &store.EgressSlot{Slot: slot, Mode: mode, TransitUUID: "", Label: label}
	if err := b.st.UpsertEgressSlot(ctx, es); err != nil {
		return nil, err
	}
	return es, nil
}

func TestSlotApplyLabelUpsertErrorIsSurfaced(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	env.srv.upstreams = &brokenLabelUpstreamSvc{mockUpstreamSvc: mockUpstreamSvc{st: env.st}}

	rec := env.doReq(http.MethodPost, "/api/v1/slots/2/apply", map[string]any{
		"mode":  "direct",
		"label": "Broken Label",
	}, sess)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when UpsertEgressSlot fails for label persistence, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestWriteUpstreamErrorNoRawLeak(t *testing.T) {
	t.Parallel()

	canary := "CANARY-INTERNAL-10.250.9.9:9223-SECRET"
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not_found", fmt.Errorf("%w: %s", upstream.ErrNotFound, canary), http.StatusNotFound, "not_found"},
		{"invalid_config", fmt.Errorf("%w: %s", upstream.ErrInvalidConfig, canary), http.StatusBadRequest, "bad_request"},
		{"unsupported_protocol", fmt.Errorf("%w: %s", upstream.ErrUnsupportedProtocol, canary), http.StatusBadRequest, "bad_request"},
		{"forbidden_addr", fmt.Errorf("%w: %s", upstream.ErrForbiddenAddress, canary), http.StatusBadRequest, "bad_request"},
		{"cluster_ip", fmt.Errorf("%w: %s", upstream.ErrClusterIPForbidden, canary), http.StatusBadRequest, "bad_request"},
		{"nested_chain", fmt.Errorf("%w: %s", upstream.ErrNestedProxyChain, canary), http.StatusBadRequest, "bad_request"},
		{"invalid_creds", fmt.Errorf("%w: %s", upstream.ErrInvalidCredentials, canary), http.StatusBadRequest, "bad_request"},
		{"invalid_port", fmt.Errorf("%w: %s", upstream.ErrInvalidPort, canary), http.StatusBadRequest, "bad_request"},
		{"invalid_tag", fmt.Errorf("%w: %s", upstream.ErrInvalidTag, canary), http.StatusBadRequest, "bad_request"},
		{"reserved_slot", fmt.Errorf("%w: %s", upstream.ErrReservedSlot, canary), http.StatusBadRequest, "bad_request"},
		{"invalid_slot_mode", fmt.Errorf("%w: %s", upstream.ErrInvalidSlotMode, canary), http.StatusBadRequest, "bad_request"},
		{"slot_mismatch", fmt.Errorf("%w: %s", upstream.ErrSlotMismatch, canary), http.StatusBadRequest, "bad_request"},
		{"probe_required", fmt.Errorf("%w: %s", upstream.ErrProbeRequired, canary), http.StatusConflict, "conflict"},
		{"probe_failed", fmt.Errorf("%w: %s", upstream.ErrProbeFailed, canary), http.StatusConflict, "conflict"},
		{"probe_stale", fmt.Errorf("%w: %s", upstream.ErrProbeStale, canary), http.StatusConflict, "conflict"},
		{"no_rollback", fmt.Errorf("%w: %s", upstream.ErrNoRollbackTarget, canary), http.StatusConflict, "conflict"},
		{"reconcile_failed", fmt.Errorf("%w: %s", upstream.ErrReconcileFailed, canary), http.StatusBadGateway, "reconcile_failed"},
		{"revert_failed", fmt.Errorf("%w: %w: %s", upstream.ErrReconcileFailed, upstream.ErrRevertFailed, canary), http.StatusBadGateway, "reconcile_failed"},
		{"unknown", errors.New(canary), http.StatusInternalServerError, "internal_error"},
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
		})
	}
}

func TestAuthBusyMapsTo503WithRetryAfter(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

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
	tok, _ := crypto.RandomToken(18)
	adminPwd := "Busy!" + tok
	if _, err := authMgr.CreateAdmin(context.Background(), "admin", adminPwd); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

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

type failingQRSubPreviewer struct {
	DefaultSubPreviewer
}

func (failingQRSubPreviewer) RenderQRSVG(string) (string, error) {
	return "", errors.New("simulated qr render error")
}

func TestTOTPSetupIncludesQRSVGAndNilSafe(t *testing.T) {
	// 1. Default subPreviewer renders inline <svg QR code in TOTPSetupResponse.
	env := newTestEnv(t)
	sess := env.login(t)
	rec := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp/setup failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp TOTPSetupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode totp/setup: %v", err)
	}
	if resp.Secret == "" || !strings.HasPrefix(resp.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("unexpected setup payload: %+v", resp)
	}
	if !strings.HasPrefix(resp.QRSVG, "<svg") || !strings.Contains(resp.QRSVG, "</svg>") {
		t.Fatalf("expected inline SVG QR code in TOTPSetupResponse, got %q", resp.QRSVG)
	}

	// 2. Nil subPreviewer is strictly non-fatal and omits qr_svg.
	env.srv.subPreviewer = nil
	recNil := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	if recNil.Code != http.StatusOK {
		t.Fatalf("totp/setup with nil subPreviewer failed: %d %s", recNil.Code, recNil.Body.String())
	}
	if strings.Contains(recNil.Body.String(), `"qr_svg"`) {
		t.Fatalf("expected qr_svg omitted when subPreviewer is nil, got %s", recNil.Body.String())
	}

	// 3. Failing QR renderer is also non-fatal and omits qr_svg.
	env.srv.subPreviewer = failingQRSubPreviewer{}
	recErr := env.doReq(http.MethodPost, "/api/v1/auth/totp/setup", nil, sess)
	if recErr.Code != http.StatusOK || strings.Contains(recErr.Body.String(), `"qr_svg"`) {
		t.Fatalf("expected non-fatal totp/setup when QR renderer errors, got %d %s", recErr.Code, recErr.Body.String())
	}
}

type capturingUpstreamSvc struct {
	mockUpstreamSvc
	lastApplyOpts   upstream.ApplyOptions
	lastSetModeOpts upstream.SetModeOptions
	setModeOptCalls int
	failErr         error
}

func (c *capturingUpstreamSvc) ApplyUpstream(ctx context.Context, actor string, slot int, upstreamID int64, opts upstream.ApplyOptions) (*store.EgressSlot, error) {
	c.lastApplyOpts = opts
	if c.failErr != nil {
		return nil, c.failErr
	}
	return c.mockUpstreamSvc.ApplyUpstream(ctx, actor, slot, upstreamID, opts)
}

func (c *capturingUpstreamSvc) SetSlotModeWithOptions(ctx context.Context, actor string, slot int, mode string, opts upstream.SetModeOptions) (*store.EgressSlot, error) {
	c.setModeOptCalls++
	c.lastSetModeOpts = opts
	if c.failErr != nil {
		return nil, c.failErr
	}
	return c.mockUpstreamSvc.SetSlotModeWithOptions(ctx, actor, slot, mode, opts)
}

func TestSlotApplyAtomicLabelAndCyrillicRuneValidation(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	ctx := context.Background()

	// Seed slot 1 and an upstream candidate.
	u := &store.Upstream{
		Slot:      1,
		Name:      "EU-Up",
		Protocol:  upstream.ProtocolSOCKS,
		ConfigEnc: "v1:placeholder",
	}
	if err := env.st.CreateUpstream(ctx, u); err != nil {
		t.Fatalf("CreateUpstream: %v", err)
	}
	tuuid, _ := generateUUIDv4()
	if err := env.st.UpsertEgressSlot(ctx, &store.EgressSlot{
		Slot:        1,
		Mode:        upstream.SlotModeBlackhole,
		TransitUUID: tuuid,
		Label:       "Initial",
	}); err != nil {
		t.Fatalf("UpsertEgressSlot: %v", err)
	}

	capSvc := &capturingUpstreamSvc{mockUpstreamSvc: mockUpstreamSvc{st: env.st}}
	env.srv.upstreams = capSvc

	// 1. 64 Cyrillic runes (128 UTF-8 bytes) MUST succeed on upstream apply and pass Label inside ApplyOptions!
	cyrillic64 := strings.Repeat("Б", 64)
	rec := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":        "upstream",
		"upstream_id": u.ID,
		"label":       cyrillic64,
	}, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 64-rune Cyrillic label to succeed, got %d body=%s", rec.Code, rec.Body.String())
	}
	if capSvc.lastApplyOpts.Label == nil || *capSvc.lastApplyOpts.Label != cyrillic64 {
		t.Fatalf("expected Label forwarded inside ApplyOptions, got %+v", capSvc.lastApplyOpts.Label)
	}
	var slotDTO SlotDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &slotDTO)
	if slotDTO.Label != cyrillic64 {
		t.Fatalf("expected persisted Cyrillic label, got %q", slotDTO.Label)
	}

	// 2. 64 Cyrillic runes on mode="direct" MUST invoke SetSlotModeWithOptions with Label!
	cyrillicMode := strings.Repeat("Я", 48)
	recMode := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":  "direct",
		"label": cyrillicMode,
	}, sess)
	if recMode.Code != http.StatusOK {
		t.Fatalf("expected mode=direct with 48 Cyrillic runes to succeed, got %d body=%s", recMode.Code, recMode.Body.String())
	}
	if capSvc.setModeOptCalls != 1 || capSvc.lastSetModeOpts.Label == nil || *capSvc.lastSetModeOpts.Label != cyrillicMode {
		t.Fatalf("expected SetSlotModeWithOptions called with label, calls=%d opts=%+v", capSvc.setModeOptCalls, capSvc.lastSetModeOpts)
	}

	// 3. 65 Cyrillic runes and control characters MUST be rejected 400.
	cyrillic65 := strings.Repeat("Б", 65)
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{"mode": "direct", "label": cyrillic65}, sess); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for 65-rune label, got %d", r.Code)
	}
	if r := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{"mode": "direct", "label": "bad\x00label"}, sess); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for control-char label, got %d", r.Code)
	}

	// 4. Reconcile failure must NOT mutate slot label in SQLite (no unlocked post-hoc upsert!).
	capSvc.failErr = upstream.ErrReconcileFailed
	rFail := env.doReq(http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":  "blackhole",
		"label": "ShouldNotPersist",
	}, sess)
	if rFail.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on reconcile failure, got %d body=%s", rFail.Code, rFail.Body.String())
	}
	stored, _ := env.st.GetEgressSlot(ctx, 1)
	if stored.Label != cyrillicMode {
		t.Fatalf("failed apply must not overwrite stored slot label, got %q want %q", stored.Label, cyrillicMode)
	}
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
	sess := env.login(t)

	// Seed an exit node with cluster IP 198.51.100.10.
	recExit := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "exit-cluster",
		"role":        "exit",
		"agent_addr":  "10.250.0.1:9223",
		"public_ipv4": "198.51.100.10",
	}, sess)
	if recExit.Code != http.StatusCreated {
		t.Fatalf("create exit node failed: %d %s", recExit.Code, recExit.Body.String())
	}

	// External REALITY destinations resolving to loopback, IMDS, private, cluster IP, or NXDOMAIN -> 400!
	for _, badHost := range []string{"loopback.example.com", "imds.example.com", "private.example.com", "cluster.example.com", "missing.example.com"} {
		r := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":         "relay-bad-" + strings.Split(badHost, ".")[0],
			"role":         "relay",
			"agent_addr":   "10.250.0.2:9223",
			"public_ipv4":  "192.0.2.20",
			"reality_mode": "external",
			"reality_sni":  badHost,
			"reality_dest": badHost + ":443",
		}, sess)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("external reality_dest %s: expected 400, got %d body=%s", badHost, r.Code, r.Body.String())
		}
	}

	// External REALITY destination resolving to clean RFC 5737 public IP -> 201!
	rGoodNode := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":         "relay-good",
		"role":         "relay",
		"agent_addr":   "10.250.0.2:9223",
		"public_ipv4":  "192.0.2.20",
		"reality_mode": "external",
		"reality_sni":  "public.example.com",
		"reality_dest": "public.example.com:443",
	}, sess)
	if rGoodNode.Code != http.StatusCreated {
		t.Fatalf("expected 201 for public external reality_dest, got %d body=%s", rGoodNode.Code, rGoodNode.Body.String())
	}

	// Upstream creation (fallback path when s.upstreams == nil) must invoke ResolveIPs fail-closed.
	for _, badHost := range []string{"loopback.example.com", "imds.example.com", "private.example.com", "cluster.example.com", "missing.example.com"} {
		r := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]any{
			"raw_config": "socks5://" + badHost + ":1080",
		}, sess)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("upstream %s: expected 400, got %d body=%s", badHost, r.Code, r.Body.String())
		}
	}
	rGoodUp := env.doReq(http.MethodPost, "/api/v1/slots/1/upstreams", map[string]any{
		"raw_config": "socks5://public.example.com:1080",
	}, sess)
	if rGoodUp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for public upstream hostname, got %d body=%s", rGoodUp.Code, rGoodUp.Body.String())
	}
}

func TestPatchUserReevaluatesQuotaExpiryAndTriggersLiveSync(t *testing.T) {
	nc := &mockLiveSyncNodeController{}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.login(t)
	ctx := context.Background()

	// Create an active user (triggers sync #1).
	r := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":            "quota-alice",
		"status":              "active",
		"traffic_limit_bytes": 1000,
	}, sess)
	if r.Code != http.StatusCreated || nc.liveSyncCalls != 1 {
		t.Fatalf("create user: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	var user UserDTO
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	uid := strconv.FormatInt(user.ID, 10)

	// 1. Setting expire_at in the past immediately marks user expired and triggers live sync (#2).
	past := env.currentTime().Add(-time.Hour).Format(time.RFC3339)
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"expire_at": past}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 2 {
		t.Fatalf("past expire_at: status=%d calls=%d body=%s", r.Code, nc.liveSyncCalls, r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "expired" {
		t.Fatalf("expected status=expired, got %q", user.Status)
	}

	// 2. Clearing expire_at (null) restores expired user to active and triggers live sync (#3).
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"expire_at": nil}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 3 {
		t.Fatalf("clear expire_at: status=%d calls=%d body=%s", r.Code, nc.liveSyncCalls, r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "active" {
		t.Fatalf("expected status=active after clearing expire_at, got %q", user.Status)
	}

	// 3. Lowering traffic_limit_bytes <= traffic_used_bytes immediately marks user limited and triggers live sync (#4).
	if err := env.st.AddUserTraffic(ctx, user.ID, 600); err != nil {
		t.Fatalf("AddUserTraffic: %v", err)
	}
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"traffic_limit_bytes": 500}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 4 {
		t.Fatalf("lower limit: status=%d calls=%d body=%s", r.Code, nc.liveSyncCalls, r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "limited" {
		t.Fatalf("expected status=limited, got %q", user.Status)
	}

	// 4. Resetting traffic restores limited user to active and triggers live sync (#5).
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"reset_traffic": true}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 5 {
		t.Fatalf("reset_traffic: status=%d calls=%d body=%s", r.Code, nc.liveSyncCalls, r.Body.String())
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "active" || user.TrafficUsedBytes != 0 {
		t.Fatalf("expected active with 0 used after reset_traffic, got %+v", user)
	}

	// 5. Lower limit again -> limited (#6), then raise limit above used -> active (#7).
	_ = env.st.AddUserTraffic(ctx, user.ID, 600)
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"traffic_limit_bytes": 600}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 6 {
		t.Fatalf("hit limit: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"traffic_limit_bytes": 2000}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 7 {
		t.Fatalf("raise limit: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "active" {
		t.Fatalf("expected active after raising limit, got %q", user.Status)
	}

	// 6. Manually disabled user must NEVER be auto-activated by expire_at/reset_traffic/limit patches!
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{"status": "disabled"}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 8 {
		t.Fatalf("disable user: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	r = env.doReq(http.MethodPatch, "/api/v1/users/"+uid, map[string]any{
		"expire_at":           nil,
		"reset_traffic":       true,
		"traffic_limit_bytes": 0,
	}, sess)
	if r.Code != http.StatusOK || nc.liveSyncCalls != 8 {
		t.Fatalf("disabled user patch must stay disabled without live sync: status=%d calls=%d", r.Code, nc.liveSyncCalls)
	}
	_ = json.Unmarshal(r.Body.Bytes(), &user)
	if user.Status != "disabled" {
		t.Fatalf("expected disabled status preserved, got %q", user.Status)
	}
}

type mockEvictingNodeController struct {
	mockNodeController
	evicted []string
}

func (m *mockEvictingNodeController) EvictNodeClient(addr string) {
	m.evicted = append(m.evicted, addr)
}

func TestNodeUpdateAndDeleteEvictCachedClient(t *testing.T) {
	nc := &mockEvictingNodeController{}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.login(t)

	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "relay-evict",
		"role":        "relay",
		"agent_addr":  "10.250.0.10:9223",
		"public_ipv4": "192.0.2.10",
	}, sess)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create node: %d %s", rec.Code, rec.Body.String())
	}
	var node NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &node)
	idStr := strconv.FormatInt(node.ID, 10)

	// Patching non-address field while enabled does not evict.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"host_label_base": "NewLabel"}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch label: %d", r.Code)
	}
	if len(nc.evicted) != 0 {
		t.Fatalf("expected no eviction on label-only patch, got %v", nc.evicted)
	}

	// Changing agent_addr evicts the previous address.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"agent_addr": "10.250.0.11:9223"}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch agent_addr: %d %s", r.Code, r.Body.String())
	}
	if len(nc.evicted) != 1 || nc.evicted[0] != "10.250.0.10:9223" {
		t.Fatalf("expected old agent_addr evicted, got %v", nc.evicted)
	}

	// Disabling node evicts current address.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"enabled": false}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch enabled=false: %d", r.Code)
	}
	if len(nc.evicted) != 2 || nc.evicted[1] != "10.250.0.11:9223" {
		t.Fatalf("expected disabled node address evicted, got %v", nc.evicted)
	}

	// Deleting node evicts its address.
	if r := env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete node: %d", r.Code)
	}
	if len(nc.evicted) != 3 || nc.evicted[2] != "10.250.0.11:9223" {
		t.Fatalf("expected deleted node address evicted, got %v", nc.evicted)
	}
}

func TestRouteIPChecksMultiNodeSortedAndFiltered(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)
	ctx := context.Background()

	n1 := &store.Node{Name: "exit-a", Role: "exit", AgentAddr: "10.250.0.1:9223", PublicIPv4: "198.51.100.1", Enabled: true}
	n2 := &store.Node{Name: "relay-b", Role: "relay", AgentAddr: "10.250.0.2:9223", PublicIPv4: "192.0.2.2", Enabled: true}
	if err := env.st.CreateNode(ctx, n1); err != nil {
		t.Fatalf("CreateNode n1: %v", err)
	}
	if err := env.st.CreateNode(ctx, n2); err != nil {
		t.Fatalf("CreateNode n2: %v", err)
	}

	t0 := env.currentTime()
	seed := []*store.IPCheck{
		{NodeID: n1.ID, IP: "198.51.100.1", Family: "ipv4", Port: 443, OK: true, RTTMs: 10, CheckedAt: t0.Add(-4 * time.Minute)},
		{NodeID: n2.ID, IP: "192.0.2.2", Family: "ipv4", Port: 443, OK: false, RTTMs: 20, CheckedAt: t0.Add(-3 * time.Minute)},
		{NodeID: n1.ID, IP: "198.51.100.1", Family: "ipv4", Port: 443, OK: true, RTTMs: 11, CheckedAt: t0.Add(-2 * time.Minute)},
		{NodeID: n2.ID, IP: "192.0.2.2", Family: "ipv4", Port: 443, OK: true, RTTMs: 15, CheckedAt: t0.Add(-1 * time.Minute)},
	}
	for _, c := range seed {
		if err := env.st.InsertIPCheck(ctx, c); err != nil {
			t.Fatalf("InsertIPCheck: %v", err)
		}
	}

	// Global query without node_id uses ListAllIPChecks and returns top 3 across all nodes newest-first.
	allRec := env.doReq(http.MethodGet, "/api/v1/ip/checks?limit=3", nil, sess)
	if allRec.Code != http.StatusOK {
		t.Fatalf("GET /ip/checks failed: %d %s", allRec.Code, allRec.Body.String())
	}
	var allResp ListEnvelope[IPCheckDTO]
	if err := json.Unmarshal(allRec.Body.Bytes(), &allResp); err != nil {
		t.Fatalf("decode all ip checks: %v", err)
	}
	if len(allResp.Items) != 3 {
		t.Fatalf("expected 3 ip checks, got %d", len(allResp.Items))
	}
	if allResp.Items[0].NodeName != "relay-b" || allResp.Items[1].NodeName != "exit-a" || allResp.Items[2].NodeName != "relay-b" {
		t.Fatalf("unexpected ordering/enrichment: %+v", allResp.Items)
	}

	// Filtered query with node_id returns only that node's checks.
	filtRec := env.doReq(http.MethodGet, "/api/v1/ip/checks?node_id="+strconv.FormatInt(n1.ID, 10)+"&limit=10", nil, sess)
	if filtRec.Code != http.StatusOK {
		t.Fatalf("GET /ip/checks?node_id failed: %d %s", filtRec.Code, filtRec.Body.String())
	}
	var filtResp ListEnvelope[IPCheckDTO]
	_ = json.Unmarshal(filtRec.Body.Bytes(), &filtResp)
	if len(filtResp.Items) != 2 || filtResp.Items[0].NodeID != n1.ID || filtResp.Items[1].NodeID != n1.ID {
		t.Fatalf("unexpected filtered checks: %+v", filtResp.Items)
	}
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
	sess := env.login(t)

	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "exit-mon",
		"role":        "exit",
		"agent_addr":  "10.250.0.21:9223",
		"public_ipv4": "198.51.100.10",
		"public_ipv6": "2001:db8::10",
	}, sess)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create node: %d %s", rec.Code, rec.Body.String())
	}
	var node NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &node)
	idStr := strconv.FormatInt(node.ID, 10)

	// 1. Non-IP patch while enabled must NOT reset monitor targets.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"host_label_base": "Renamed"}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch label: %d %s", r.Code, r.Body.String())
	}
	if len(resets) != 0 {
		t.Fatalf("expected no monitor reset on label-only patch, got %+v", resets)
	}

	// 2. Changing public_ipv4 resets the retired IPv4 only.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"public_ipv4": "198.51.100.20"}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch public_ipv4: %d %s", r.Code, r.Body.String())
	}
	if len(resets) != 1 || resets[0] != (resetCall{nodeID: node.ID, ip: "198.51.100.10"}) {
		t.Fatalf("expected retired IPv4 reset, got %+v", resets)
	}

	// 3. Changing public_ipv6 resets the retired IPv6 only.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"public_ipv6": "2001:db8::20"}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch public_ipv6: %d %s", r.Code, r.Body.String())
	}
	if len(resets) != 2 || resets[1] != (resetCall{nodeID: node.ID, ip: "2001:db8::10"}) {
		t.Fatalf("expected retired IPv6 reset, got %+v", resets)
	}

	// 4. Disabling node resets both active public IPs.
	resets = nil
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+idStr, map[string]any{"enabled": false}, sess); r.Code != http.StatusOK {
		t.Fatalf("patch enabled=false: %d %s", r.Code, r.Body.String())
	}
	wantDisable := []resetCall{
		{nodeID: node.ID, ip: "198.51.100.20"},
		{nodeID: node.ID, ip: "2001:db8::20"},
	}
	if len(resets) != len(wantDisable) || resets[0] != wantDisable[0] || resets[1] != wantDisable[1] {
		t.Fatalf("expected both active IPs reset on disable, got %+v", resets)
	}

	// 5. Deleting node resets both public IPs.
	resets = nil
	if r := env.doReq(http.MethodDelete, "/api/v1/nodes/"+idStr, nil, sess); r.Code != http.StatusOK {
		t.Fatalf("delete node: %d %s", r.Code, r.Body.String())
	}
	if len(resets) != len(wantDisable) || resets[0] != wantDisable[0] || resets[1] != wantDisable[1] {
		t.Fatalf("expected both IPs reset on delete, got %+v", resets)
	}
}

func (e *testEnv) doReqWithHeaders(method, path string, body any, sess *clientSession, extraHeaders map[string]string) *httptest.ResponseRecorder {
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
	sess := env.login(t)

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

	// 2. Node CRUD with client_transport and target_exit_node_id.
	// Create exit-1 with default client_transport (should become "xhttp").
	exitRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "exit-1",
		"role":        "exit",
		"agent_addr":  "10.250.0.10:9223",
		"public_ipv4": "198.51.100.10",
		"reality_sni": "exit.example.com",
	}, sess)
	if exitRec.Code != http.StatusCreated {
		t.Fatalf("create exit-1 failed: %d %s", exitRec.Code, exitRec.Body.String())
	}
	var exit1 NodeDTO
	_ = json.Unmarshal(exitRec.Body.Bytes(), &exit1)
	if exit1.ClientTransport != "xhttp" || exit1.TargetExitNodeID != nil {
		t.Fatalf("expected default xhttp and nil target_exit_node_id, got %+v", exit1)
	}

	// Reject invalid client_transport.
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":             "exit-bad-tr",
		"role":             "exit",
		"agent_addr":       "10.250.0.11:9223",
		"client_transport": "grpc",
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid client_transport, got %d", rec.Code)
	}

	// Reject target_exit_node_id on exit node.
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "exit-with-target",
		"role":                "exit",
		"agent_addr":          "10.250.0.12:9223",
		"target_exit_node_id": exit1.ID,
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for exit node with target_exit_node_id, got %d", rec.Code)
	}

	// Reject non-positive or missing target_exit_node_id on relay.
	for _, badTarget := range []int64{0, -1, 99999} {
		if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
			"name":                fmt.Sprintf("relay-bad-%d", badTarget),
			"role":                "relay",
			"agent_addr":          "10.250.0.13:9223",
			"target_exit_node_id": badTarget,
		}, sess); rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for target_exit_node_id=%d, got %d", badTarget, rec.Code)
		}
	}

	// Create relay-1 with vision transport and explicit target_exit_node_id = exit1.ID.
	relayRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          "10.250.0.20:9223",
		"public_ipv4":         "203.0.113.20",
		"client_transport":    "vision",
		"target_exit_node_id": exit1.ID,
	}, sess)
	if relayRec.Code != http.StatusCreated {
		t.Fatalf("create relay-1 failed: %d %s", relayRec.Code, relayRec.Body.String())
	}
	var relay1 NodeDTO
	_ = json.Unmarshal(relayRec.Body.Bytes(), &relay1)
	if relay1.ClientTransport != "vision" || relay1.TargetExitNodeID == nil || *relay1.TargetExitNodeID != exit1.ID {
		t.Fatalf("unexpected relay1 DTO: %+v", relay1)
	}

	// Reject relay-2 targeting another relay (non-exit).
	if rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-2",
		"role":                "relay",
		"agent_addr":          "10.250.0.21:9223",
		"target_exit_node_id": relay1.ID,
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when target_exit_node_id points to a relay, got %d", rec.Code)
	}

	relay1IDStr := strconv.FormatInt(relay1.ID, 10)
	exit1IDStr := strconv.FormatInt(exit1.ID, 10)

	// Reject PATCH relay-1 targeting itself.
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, map[string]any{
		"target_exit_node_id": relay1.ID,
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when relay targets itself, got %d", rec.Code)
	}

	// Reject PATCH exit-1 switching to relay while enabled relay-1 pins it (409 conflict naming relay-1).
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+exit1IDStr, map[string]any{
		"role": "relay",
	}, sess); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "relay-1") {
		t.Fatalf("expected 409 naming relay-1 when switching pinned exit to relay, got %d %s", rec.Code, rec.Body.String())
	}

	// PATCH relay-1 without target_exit_node_id preserves existing binding.
	patchKeep := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, map[string]any{
		"host_label_base": "RelayA",
	}, sess)
	if patchKeep.Code != http.StatusOK {
		t.Fatalf("patch relay-1 label failed: %d %s", patchKeep.Code, patchKeep.Body.String())
	}
	var relay1AfterKeep NodeDTO
	_ = json.Unmarshal(patchKeep.Body.Bytes(), &relay1AfterKeep)
	if relay1AfterKeep.TargetExitNodeID == nil || *relay1AfterKeep.TargetExitNodeID != exit1.ID {
		t.Fatalf("expected target_exit_node_id preserved when omitted, got %+v", relay1AfterKeep)
	}

	// Reject switching relay-1 to role=exit without clearing target_exit_node_id to null.
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, map[string]any{
		"role": "exit",
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when switching bound relay to exit without null target, got %d", rec.Code)
	}

	// PATCH relay-1 with target_exit_node_id: null clears back to auto.
	patchClear := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, `{"target_exit_node_id":null,"client_transport":"xhttp"}`, sess)
	if patchClear.Code != http.StatusOK {
		t.Fatalf("patch clear target_exit_node_id failed: %d %s", patchClear.Code, patchClear.Body.String())
	}
	var relay1Cleared NodeDTO
	_ = json.Unmarshal(patchClear.Body.Bytes(), &relay1Cleared)
	if relay1Cleared.TargetExitNodeID != nil || relay1Cleared.ClientTransport != "xhttp" {
		t.Fatalf("expected cleared target_exit_node_id and xhttp, got %+v", relay1Cleared)
	}

	// Re-bind then switch role to exit while clearing target_exit_node_id to null atomically.
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, map[string]any{
		"target_exit_node_id": exit1.ID,
	}, sess); rec.Code != http.StatusOK {
		t.Fatalf("re-bind failed: %d", rec.Code)
	}
	patchRole := env.doReq(http.MethodPatch, "/api/v1/nodes/"+relay1IDStr, `{"role":"exit","target_exit_node_id":null}`, sess)
	if patchRole.Code != http.StatusOK {
		t.Fatalf("switching role with target_exit_node_id=null failed: %d %s", patchRole.Code, patchRole.Body.String())
	}
	var promotedExit NodeDTO
	_ = json.Unmarshal(patchRole.Body.Bytes(), &promotedExit)
	if promotedExit.Role != "exit" || promotedExit.TargetExitNodeID != nil {
		t.Fatalf("expected promoted exit with nil target, got %+v", promotedExit)
	}

	// Invalid client_transport on PATCH fails closed.
	if rec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+exit1IDStr, map[string]any{
		"client_transport": "",
	}, sess); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty client_transport on PATCH, got %d", rec.Code)
	}
}

func TestAlertRuleCertExpiryDaysMetric(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)

	createRec := env.doReq(http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "agent-cert-expiring",
		"metric":       "cert_expiry_days",
		"operator":     "<",
		"threshold":    14,
		"duration_sec": 0,
		"severity":     "warning",
		"enabled":      true,
	}, sess)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /alerts/rules cert_expiry_days failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var rule AlertRuleDTO
	if err := json.Unmarshal(createRec.Body.Bytes(), &rule); err != nil {
		t.Fatalf("decode alert rule: %v", err)
	}
	if rule.Metric != "cert_expiry_days" || rule.Threshold != 14 {
		t.Fatalf("unexpected alert rule: %+v", rule)
	}

	patchRec := env.doReq(http.MethodPatch, "/api/v1/alerts/rules/"+strconv.FormatInt(rule.ID, 10), map[string]any{
		"metric":    "cert_expiry_days",
		"threshold": 7,
		"severity":  "critical",
	}, sess)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /alerts/rules cert_expiry_days failed: %d %s", patchRec.Code, patchRec.Body.String())
	}
	var updated AlertRuleDTO
	_ = json.Unmarshal(patchRec.Body.Bytes(), &updated)
	if updated.Metric != "cert_expiry_days" || updated.Threshold != 7 || updated.Severity != "critical" {
		t.Fatalf("unexpected updated alert rule: %+v", updated)
	}
}

type fakeNotifyTester struct {
	sent  int
	err   error
	calls int
}

func (f *fakeNotifyTester) SendTestNotification(_ context.Context) (int, error) {
	f.calls++
	return f.sent, f.err
}

func TestNotifyTestEndpoint(t *testing.T) {
	// 1. Nil notifier -> 503 service_unavailable.
	envNil := newTestEnv(t)
	sessNil := envNil.login(t)

	if rec := envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", rec.Code)
	}
	if rec := envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, &clientSession{cookies: sessNil.cookies}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF, got %d", rec.Code)
	}
	if rec := envNil.doReq(http.MethodGet, "/api/v1/notify/test", nil, sessNil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET, got %d", rec.Code)
	}
	if rec := envNil.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{"extra": 1}, sessNil); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field, got %d", rec.Code)
	}
	rec503 := envNil.doReq(http.MethodPost, "/api/v1/notify/test", nil, sessNil)
	if rec503.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when notify is nil, got %d %s", rec503.Code, rec503.Body.String())
	}
	var errEnv ErrorEnvelope
	_ = json.Unmarshal(rec503.Body.Bytes(), &errEnv)
	if errEnv.Code != "service_unavailable" {
		t.Fatalf("expected service_unavailable code, got %+v", errEnv)
	}

	// 2. Success and failure (without leaking sensitive tokens) + rate limit.
	secretToken, err := crypto.RandomToken(16)
	if err != nil {
		t.Fatalf("random token: %v", err)
	}
	fake := &fakeNotifyTester{sent: 2}
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Notify = fake
		cfg.RateLimiter = auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      3, // 1 login + 2 notify/test calls
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        cfg.Now,
		})
	})
	sess := env.login(t)

	recOK := env.doReq(http.MethodPost, "/api/v1/notify/test", map[string]any{}, sess)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on notify test, got %d %s", recOK.Code, recOK.Body.String())
	}
	var okResp NotifyTestResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("decode notify test response: %v", err)
	}
	if !okResp.OK || okResp.SentTo != 2 || fake.calls != 1 {
		t.Fatalf("unexpected notify test response: %+v calls=%d", okResp, fake.calls)
	}

	// Delivery failure returns 502 bad_gateway and never leaks raw error/token.
	fake.sent = 0
	fake.err = errors.New("telegram upstream error containing secret=" + secretToken)
	rec502 := env.doReq(http.MethodPost, "/api/v1/notify/test", nil, sess)
	if rec502.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on notify delivery error, got %d %s", rec502.Code, rec502.Body.String())
	}
	if strings.Contains(rec502.Body.String(), secretToken) {
		t.Fatalf("502 response leaked secret token!")
	}
	errEnv = ErrorEnvelope{}
	_ = json.Unmarshal(rec502.Body.Bytes(), &errEnv)
	if errEnv.Code != "bad_gateway" {
		t.Fatalf("expected bad_gateway code, got %+v", errEnv)
	}

	// 3rd call hits rate limit -> 429.
	rec429 := env.doReq(http.MethodPost, "/api/v1/notify/test", nil, sess)
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got status=%d retry=%q", rec429.Code, rec429.Header().Get("Retry-After"))
	}

	// Verify audit entries exist and never leak secretToken.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?limit=50", nil, sess)
	auditBody := auditRec.Body.String()
	if strings.Contains(auditBody, secretToken) {
		t.Fatalf("audit log leaked secret token from notify error!")
	}
	if !strings.Contains(auditBody, `"notify.test"`) || !strings.Contains(auditBody, `"notify.test.failed"`) {
		t.Fatalf("expected notify.test and notify.test.failed audit entries, got %s", auditBody)
	}
}

func TestSystemBackupEndpoint(t *testing.T) {
	// Open a file-backed SQLite store in a 0700 subdirectory.
	dbDir := filepath.Join(t.TempDir(), "db")
	dbPath := filepath.Join(dbDir, "waygate.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	backupBaseDir := filepath.Join(t.TempDir(), "backups")
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	key := make([]byte, crypto.KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	box, err := crypto.NewBox(key)
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}

	srv, err := New(Config{
		Store:     st,
		Cipher:    box,
		BackupDir: backupBaseDir,
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      3, // 1 login + 2 backup calls
			Window:     time.Minute,
			MaxEntries: 64,
			Now:        nowFn,
		}),
		Now: nowFn,
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	tok, _ := crypto.RandomToken(18)
	adminPwd := "Bkp!" + tok
	if _, err := srv.Auth().CreateAdmin(context.Background(), "admin", adminPwd); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}
	env := &testEnv{srv: srv, st: st, box: box, now: now, adminPwd: adminPwd}
	sess := env.login(t)

	// Security & protocol checks.
	if rec := env.doReq(http.MethodPost, "/api/v1/system/backup", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated backup, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodPost, "/api/v1/system/backup", nil, &clientSession{cookies: sess.cookies}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 backup without CSRF, got %d", rec.Code)
	}
	if rec := env.doReq(http.MethodGet, "/api/v1/system/backup", nil, sess); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET backup, got %d", rec.Code)
	}

	// Successful download with empty body and NO Content-Type (matching web/src/api/client.ts).
	rec := env.doReqWithHeaders(http.MethodPost, "/api/v1/system/backup", nil, sess, map[string]string{
		"Accept": "application/octet-stream, application/json",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /system/backup failed: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("expected Content-Type application/octet-stream, got %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="waygate-backup.db"` {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff, got %q", xcto)
	}
	bodyBytes := rec.Body.Bytes()
	if cl := rec.Header().Get("Content-Length"); cl != strconv.Itoa(len(bodyBytes)) {
		t.Fatalf("Content-Length %q != actual body length %d", cl, len(bodyBytes))
	}
	const sqliteMagic = "SQLite format 3\x00"
	if len(bodyBytes) < len(sqliteMagic) || string(bodyBytes[:len(sqliteMagic)]) != sqliteMagic {
		t.Fatalf("backup payload does not start with SQLite magic header (len=%d)", len(bodyBytes))
	}

	// Verify downloaded snapshot opens cleanly as a valid SQLite Waygate DB with data intact.
	verifyDir := filepath.Join(t.TempDir(), "verify")
	if err := os.MkdirAll(verifyDir, 0o700); err != nil {
		t.Fatalf("mkdir verifyDir: %v", err)
	}
	verifyPath := filepath.Join(verifyDir, "restored.db")
	if err := os.WriteFile(verifyPath, bodyBytes, 0o600); err != nil {
		t.Fatalf("write restored.db: %v", err)
	}
	restoredStore, err := store.Open(verifyPath)
	if err != nil {
		t.Fatalf("store.Open restored backup: %v", err)
	}
	restoredAdmin, err := restoredStore.GetAdminByUsername(context.Background(), "admin")
	_ = restoredStore.Close()
	if err != nil || restoredAdmin.Username != "admin" {
		t.Fatalf("expected admin record in backup snapshot, got admin=%+v err=%v", restoredAdmin, err)
	}

	// Verify temporary staging directory inside backupBaseDir was cleaned up.
	entries, err := os.ReadDir(backupBaseDir)
	if err != nil {
		t.Fatalf("ReadDir backupBaseDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected backup staging dir cleaned up, found leftover entries: %v", entries)
	}

	// Verify audit entry was recorded with bytes.
	auditRec := env.doReq(http.MethodGet, "/api/v1/audit?action=system.backup", nil, sess)
	if auditRec.Code != http.StatusOK {
		t.Fatalf("GET /audit system.backup failed: %d", auditRec.Code)
	}
	var auditResp ListEnvelope[AuditDTO]
	_ = json.Unmarshal(auditRec.Body.Bytes(), &auditResp)
	if len(auditResp.Items) != 1 || !strings.Contains(string(auditResp.Items[0].Meta), strconv.Itoa(len(bodyBytes))) {
		t.Fatalf("expected system.backup audit entry with bytes=%d, got %+v", len(bodyBytes), auditResp.Items)
	}

	// Second call with empty JSON object `{}` succeeds; third call hits rate limit (429).
	if r2 := env.doReq(http.MethodPost, "/api/v1/system/backup", map[string]any{}, sess); r2.Code != http.StatusOK {
		t.Fatalf("second backup call failed: %d %s", r2.Code, r2.Body.String())
	}
	r3 := env.doReq(http.MethodPost, "/api/v1/system/backup", nil, sess)
	if r3.Code != http.StatusTooManyRequests || r3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After on backup rate limit, got status=%d retry=%q", r3.Code, r3.Header().Get("Retry-After"))
	}

	// Default BackupDir ("") uses os.TempDir() cleanly as well.
	envDefaultDir := newTestEnv(t)
	sessDefault := envDefaultDir.login(t)
	recDef := envDefaultDir.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessDefault)
	if recDef.Code != http.StatusOK || !bytes.HasPrefix(recDef.Body.Bytes(), []byte(sqliteMagic)) {
		t.Fatalf("default backup dir failed: status=%d len=%d", recDef.Code, recDef.Body.Len())
	}

	// Symlink BackupDir must fail closed.
	realTarget := filepath.Join(t.TempDir(), "real")
	if err := os.MkdirAll(realTarget, 0o700); err != nil {
		t.Fatalf("mkdir realTarget: %v", err)
	}
	symLinkDir := filepath.Join(t.TempDir(), "sym-backup")
	if err := os.Symlink(realTarget, symLinkDir); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	envSym := newTestEnv(t, func(cfg *Config) {
		cfg.BackupDir = symLinkDir
	})
	sessSym := envSym.login(t)
	if recSym := envSym.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessSym); recSym.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 fail-closed for symlink BackupDir, got %d", recSym.Code)
	}

	// Loose-permission BackupDir (0755) must fail closed.
	looseDir := filepath.Join(t.TempDir(), "loose-backup")
	if err := os.MkdirAll(looseDir, 0o755); err != nil {
		t.Fatalf("mkdir looseDir: %v", err)
	}
	if err := os.Chmod(looseDir, 0o755); err != nil {
		t.Fatalf("chmod looseDir: %v", err)
	}
	envLoose := newTestEnv(t, func(cfg *Config) {
		cfg.BackupDir = looseDir
	})
	sessLoose := envLoose.login(t)
	if recLoose := envLoose.doReq(http.MethodPost, "/api/v1/system/backup", nil, sessLoose); recLoose.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 fail-closed for loose-permission BackupDir, got %d", recLoose.Code)
	}
}

func TestNodeDisabledExitPinningAndRealityKeyValidation(t *testing.T) {
	env := newTestEnv(t)
	sess := env.login(t)

	// 1. Setup one enabled exit, one backup enabled exit, and one disabled exit.
	createNode := func(payload map[string]any) NodeDTO {
		t.Helper()
		rec := env.doReq(http.MethodPost, "/api/v1/nodes", payload, sess)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create node %v failed: %d %s", payload["name"], rec.Code, rec.Body.String())
		}
		var dto NodeDTO
		if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
			t.Fatalf("decode node %v: %v", payload["name"], err)
		}
		return dto
	}

	exitOn := createNode(map[string]any{
		"name":        "exit-on",
		"role":        "exit",
		"agent_addr":  "10.250.0.30:9223",
		"public_ipv4": "198.51.100.30",
		"enabled":     true,
	})
	exitBackup := createNode(map[string]any{
		"name":        "exit-backup",
		"role":        "exit",
		"agent_addr":  "10.250.0.31:9223",
		"public_ipv4": "198.51.100.31",
		"enabled":     true,
	})
	exitOff := createNode(map[string]any{
		"name":        "exit-off",
		"role":        "exit",
		"agent_addr":  "10.250.0.32:9223",
		"public_ipv4": "198.51.100.32",
		"enabled":     false,
	})

	// Creating an enabled relay pinned to a disabled exit fails closed with 400.
	rec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-bad-disabled-exit",
		"role":                "relay",
		"agent_addr":          "10.250.0.40:9223",
		"public_ipv4":         "203.0.113.40",
		"target_exit_node_id": exitOff.ID,
		"enabled":             true,
	}, sess)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "target_exit_node_id references a disabled exit node") {
		t.Fatalf("expected 400 for enabled relay targeting disabled exit, got %d %s", rec.Code, rec.Body.String())
	}

	// Creating a disabled relay referencing a disabled exit succeeds, but enabling it fails with 400.
	relayOff := createNode(map[string]any{
		"name":                "relay-off",
		"role":                "relay",
		"agent_addr":          "10.250.0.41:9223",
		"public_ipv4":         "203.0.113.41",
		"target_exit_node_id": exitOff.ID,
		"enabled":             false,
	})
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(relayOff.ID, 10), map[string]any{
		"enabled": true,
	}, sess)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "target_exit_node_id references a disabled exit node") {
		t.Fatalf("expected 400 when enabling relay targeting disabled exit, got %d %s", rec.Code, rec.Body.String())
	}

	// Create two enabled relays pinned to exit-on.
	relayPinA := createNode(map[string]any{
		"name":                "relay-pin-a",
		"role":                "relay",
		"agent_addr":          "10.250.0.42:9223",
		"public_ipv4":         "203.0.113.42",
		"target_exit_node_id": exitOn.ID,
		"enabled":             true,
	})
	relayPinB := createNode(map[string]any{
		"name":                "relay-pin-b",
		"role":                "relay",
		"agent_addr":          "10.250.0.43:9223",
		"public_ipv4":         "203.0.113.43",
		"target_exit_node_id": exitOn.ID,
		"enabled":             true,
	})

	// Repointing an enabled relay to a disabled exit fails closed with 400.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(relayPinA.ID, 10), map[string]any{
		"target_exit_node_id": exitOff.ID,
	}, sess)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "target_exit_node_id references a disabled exit node") {
		t.Fatalf("expected 400 repointing enabled relay to disabled exit, got %d %s", rec.Code, rec.Body.String())
	}

	// Disabling exit-on while enabled relays pin it fails with 409 naming both relays.
	exitOnIDStr := strconv.FormatInt(exitOn.ID, 10)
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitOnIDStr, map[string]any{
		"enabled": false,
	}, sess)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "relay-pin-a") || !strings.Contains(rec.Body.String(), "relay-pin-b") {
		t.Fatalf("expected 409 naming relay-pin-a and relay-pin-b when disabling pinned exit, got %d %s", rec.Code, rec.Body.String())
	}

	// Switching exit-on role to relay while enabled relays pin it also fails with 409 naming them.
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitOnIDStr, map[string]any{
		"role": "relay",
	}, sess)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "relay-pin-a") || !strings.Contains(rec.Body.String(), "relay-pin-b") {
		t.Fatalf("expected 409 naming pinning relays when changing pinned exit role, got %d %s", rec.Code, rec.Body.String())
	}

	// Disable relay-pin-a and repoint relay-pin-b to exit-backup; disabling exit-on must now succeed (200).
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(relayPinA.ID, 10), map[string]any{
		"enabled": false,
	}, sess); r.Code != http.StatusOK {
		t.Fatalf("disable relay-pin-a failed: %d %s", r.Code, r.Body.String())
	}
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(relayPinB.ID, 10), map[string]any{
		"target_exit_node_id": exitBackup.ID,
	}, sess); r.Code != http.StatusOK {
		t.Fatalf("repoint relay-pin-b failed: %d %s", r.Code, r.Body.String())
	}
	rec = env.doReq(http.MethodPatch, "/api/v1/nodes/"+exitOnIDStr, map[string]any{
		"enabled": false,
	}, sess)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling exit-on after unpinning/disabling relays, got %d %s", rec.Code, rec.Body.String())
	}
	var disabledExit NodeDTO
	_ = json.Unmarshal(rec.Body.Bytes(), &disabledExit)
	if disabledExit.Enabled {
		t.Fatalf("expected exit-on enabled=false, got %+v", disabledExit)
	}

	// Also verify clearing target_exit_node_id to null allows disabling exit-backup.
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(relayPinB.ID, 10), `{"target_exit_node_id":null}`, sess); r.Code != http.StatusOK {
		t.Fatalf("clear relay-pin-b target_exit_node_id failed: %d %s", r.Code, r.Body.String())
	}
	if r := env.doReq(http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(exitBackup.ID, 10), map[string]any{
		"enabled": false,
	}, sess); r.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling exit-backup after clearing relay pin, got %d %s", r.Code, r.Body.String())
	}

	// 2. REALITY private/public key trimming, validation, mismatch rejection, and auto-derivation.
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
			"role":                "exit",
			"agent_addr":          "10.250.0.50:9223",
			"reality_private_key": badKey,
		}, sess)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("POST with malformed reality_private_key %q status = %d, want 400", badKey, r.Code)
		}
	}

	// Mismatched reality_public_key rejected on POST -> 400.
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "mismatch-key-node",
		"role":                "exit",
		"agent_addr":          "10.250.0.51:9223",
		"reality_private_key": kp1.PrivateKey,
		"reality_public_key":  kp2.PublicKey,
	}, sess)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "reality_public_key does not match reality_private_key") {
		t.Fatalf("POST mismatched keypair = %d %s, want 400 mismatch", rec.Code, rec.Body.String())
	}

	// POST with whitespace-padded reality_private_key and omitted reality_public_key auto-derives pubkey & stores trimmed privkey.
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "autoderive-exit",
		"role":                "exit",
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
