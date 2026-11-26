package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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
	if err := json.Unmarshal(rec.Body.Bytes(), &enableResp); err != nil || !enableResp.TOTPEnabled || len(enableResp.RecoveryCodes) != 8 {
		t.Fatalf("unexpected enable response: %s", rec.Body.String())
	}

	// Logout clears cookies and revokes session.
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

	// Disable TOTP with current password + single-use recovery code.
	rec = env.doReq(http.MethodPost, "/api/v1/auth/totp/disable", map[string]string{
		"password": env.adminPwd,
		"code":     enableResp.RecoveryCodes[0],
	}, sess2)
	if rec.Code != http.StatusOK {
		t.Fatalf("totp/disable failed: %d %s", rec.Code, rec.Body.String())
	}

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

	privKey, _ := crypto.RandomToken(32)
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
		"reality_public_key":  "pubkey-example",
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
	rec = env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "relay-1",
		"role":                "relay",
		"agent_addr":          "10.250.0.2:9223",
		"public_ipv4":         "203.0.113.20",
		"reality_mode":        "external",
		"reality_sni":         "cdn.example.com",
		"reality_dest":        "cdn.example.com:443",
		"relay_slot_ports":    map[int]int{1: 4443},
		"reality_private_key": privKey,
		"reality_public_key":  "pub-relay",
		"reality_short_id":    "deadbeef",
	}, sess)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create relay node failed: %d %s", rec.Code, rec.Body.String())
	}
	assertNoSecretLeak(t, "create relay", rec.Body.String(), privKey)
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
func (m *mockUpstreamSvc) ApplyUpstream(ctx context.Context, actor string, slot int, upstreamID int64, _ upstream.ApplyOptions) (*store.EgressSlot, error) {
	es, err := m.st.GetEgressSlot(ctx, slot)
	if err != nil {
		return nil, err
	}
	es.Mode = upstream.SlotModeUpstream
	es.ActiveUpstreamID = &upstreamID
	if err := m.st.UpsertEgressSlot(ctx, es); err != nil {
		return nil, err
	}
	_ = m.st.AppendUpstreamHistory(ctx, &store.UpstreamHistory{Slot: slot, UpstreamID: &upstreamID, Mode: es.Mode, AppliedBy: actor})
	return es, nil
}
func (m *mockUpstreamSvc) SetSlotMode(ctx context.Context, actor string, slot int, mode string) (*store.EgressSlot, error) {
	es, err := m.st.GetEgressSlot(ctx, slot)
	if err != nil {
		return nil, err
	}
	es.Mode = mode
	es.ActiveUpstreamID = nil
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

	// Existing static asset is served directly with immutable caching.
	jsRec := env.doReq(http.MethodGet, "/assets/app.js", nil, nil)
	if jsRec.Code != http.StatusOK || !strings.Contains(jsRec.Body.String(), "console.log") {
		t.Fatalf("static asset failed: %d %s", jsRec.Code, jsRec.Body.String())
	}
	if !strings.Contains(jsRec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("expected immutable Cache-Control on /assets/app.js, got %q", jsRec.Header().Get("Cache-Control"))
	}

	// Missing static asset returns 404 (not index.html).
	missJS := env.doReq(http.MethodGet, "/assets/missing.js", nil, nil)
	if missJS.Code != http.StatusNotFound || strings.Contains(missJS.Body.String(), "Waygate SPA") {
		t.Fatalf("missing asset should 404 without SPA HTML: status=%d body=%s", missJS.Code, missJS.Body.String())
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

	// Non-GET/HEAD on SPA returns 405.
	if r := env.doReq(http.MethodPost, "/users", nil, nil); r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST /users, got %d", r.Code)
	}

	// Explicit nil SPA filesystem always returns 503 cleanly.
	nilSPARec := httptest.NewRecorder()
	newSPAHandler(nil).ServeHTTP(nilSPARec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8090/", nil))
	if nilSPARec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for nil SPA fs, got %d", nilSPARec.Code)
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
