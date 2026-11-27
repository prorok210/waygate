package server

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

var registerOpenAPIBodyDecodersOnce sync.Once

func ensureOpenAPIBodyDecoders() {
	registerOpenAPIBodyDecodersOnce.Do(func() {
		openapi3filter.RegisterBodyDecoder("application/octet-stream", openapi3filter.FileBodyDecoder)
	})
}

func loadAndValidateOpenAPISpec(t *testing.T) *openapi3.T {
	t.Helper()
	ensureOpenAPIBodyDecoders()

	specPath := filepath.Join("..", "..", "docs", "openapi.yaml")
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	require.NoError(t, err, "load OpenAPI spec %s", specPath)
	require.NoError(t, doc.Validate(context.Background()), "validate OpenAPI spec %s", specPath)
	return doc
}

func extractRegisteredAPIV1Paths(t *testing.T) map[string]struct{} {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "server.go", nil, 0)
	require.NoError(t, err, "parse server.go")

	paths := make(map[string]struct{})
	foundRegisterRoutes := false

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "registerRoutes" {
			foundRegisterRoutes = true
		} else if !strings.HasPrefix(fn.Name.Name, "register") || !strings.HasSuffix(fn.Name.Name, "Routes") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "HandleFunc" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			pattern, err := strconv.Unquote(lit.Value)
			require.NoError(t, err)
			if strings.HasPrefix(pattern, "/api/v1/") {
				paths[pattern] = struct{}{}
			}
			return true
		})
	}
	require.True(t, foundRegisterRoutes, "registerRoutes not found in server.go")
	return paths
}

func TestOpenAPISpecValidAndRouteParity(t *testing.T) {
	doc := loadAndValidateOpenAPISpec(t)

	serverPaths := extractRegisteredAPIV1Paths(t)
	specPaths := make(map[string]struct{}, doc.Paths.Len())
	for p := range doc.Paths.Map() {
		specPaths[p] = struct{}{}
	}
	require.Equal(t, serverPaths, specPaths, "docs/openapi.yaml paths must match 100% of /api/v1/* routes registered in server.go")

	// Also verify HTTP method parity for every documented route against a live Server.
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	allMethods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

	for tmplPath, pathItem := range doc.Paths.Map() {
		concretePath := strings.NewReplacer("{id}", "999999", "{slot}", "1").Replace(tmplPath)
		ops := pathItem.Operations()

		for _, method := range allMethods {
			_, documented := ops[method]
			var body any
			extra := map[string]string{}
			if documented {
				switch method {
				case http.MethodPost, http.MethodPatch, http.MethodPut:
					// Use a malformed/unsupported body or content-type so documented auth
					// endpoints fail fast (400/415) without triggering Argon2id or mutating session.
					if strings.HasPrefix(tmplPath, "/api/v1/auth/login") ||
						strings.HasPrefix(tmplPath, "/api/v1/auth/totp") ||
						tmplPath == "/api/v1/auth/change-password" ||
						tmplPath == "/api/v1/admins" ||
						tmplPath == "/api/v1/admins/{id}/reset-password" {
						extra["Content-Type"] = "text/plain"
						body = "probe"
					} else {
						body = map[string]any{"__parity_probe__": true}
					}
				}
			}

			rec := env.doReqWithHeaders(method, concretePath, body, sess, extra)
			if documented {
				assert.NotEqual(t, http.StatusMethodNotAllowed, rec.Code,
					"documented operation %s %s unexpectedly returned 405", method, tmplPath)
			} else {
				assert.Equal(t, http.StatusMethodNotAllowed, rec.Code,
					"undocumented operation %s %s should return 405, got %d (body=%s)", method, tmplPath, rec.Code, rec.Body.String())
				assert.NotEmpty(t, rec.Header().Get("Allow"),
					"405 response for %s %s must include Allow header", method, tmplPath)
			}
		}
	}
}

type contractHarness struct {
	t       *testing.T
	doc     *openapi3.T
	router  routers.Router
	opts    *openapi3filter.Options
	covered map[string]struct{}
}

func newContractHarness(t *testing.T, doc *openapi3.T) *contractHarness {
	t.Helper()
	router, err := gorillamux.NewRouter(doc)
	require.NoError(t, err, "build gorillamux OpenAPI router")
	return &contractHarness{
		t:      t,
		doc:    doc,
		router: router,
		opts: &openapi3filter.Options{
			AuthenticationFunc:    openapi3filter.NoopAuthenticationFunc,
			IncludeResponseStatus: true,
		},
		covered: make(map[string]struct{}),
	}
}

func (h *contractHarness) do(env *testEnv, method, path string, body any, sess *clientSession, wantStatus int) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.doWithHeaders(env, method, path, body, sess, nil, wantStatus)
}

func (h *contractHarness) doWithHeaders(
	env *testEnv,
	method, path string,
	body any,
	sess *clientSession,
	extraHeaders map[string]string,
	wantStatus int,
) *httptest.ResponseRecorder {
	h.t.Helper()

	var rawBody []byte
	if body != nil {
		switch v := body.(type) {
		case string:
			rawBody = []byte(v)
		case []byte:
			rawBody = v
		default:
			var err error
			rawBody, err = json.Marshal(v)
			require.NoError(h.t, err, "marshal request body for %s %s", method, path)
		}
	}

	makeBody := func() io.ReadCloser {
		if rawBody == nil {
			return http.NoBody
		}
		return io.NopCloser(bytes.NewReader(rawBody))
	}

	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, makeBody())
	req.Host = "127.0.0.1:8090"
	req.RemoteAddr = "192.0.2.50:41234"
	if rawBody != nil {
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

	route, pathParams, err := h.router.FindRoute(req)
	require.NoError(h.t, err, "FindRoute failed for %s %s", method, path)

	reqInput := &openapi3filter.RequestValidationInput{
		Request:    req,
		PathParams: pathParams,
		Route:      route,
		Options:    h.opts,
	}
	require.NoError(h.t, openapi3filter.ValidateRequest(context.Background(), reqInput),
		"OpenAPI ValidateRequest failed for %s %s (body=%s)", method, path, string(rawBody))

	// Restore body consumed by ValidateRequest before invoking live server handler.
	req.Body = makeBody()

	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)

	require.Equal(h.t, wantStatus, rec.Code,
		"unexpected HTTP status for %s %s: body=%s", method, path, rec.Body.String())

	respInput := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: reqInput,
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Options:                h.opts,
	}
	respInput.SetBodyBytes(rec.Body.Bytes())

	require.NoError(h.t, openapi3filter.ValidateResponse(context.Background(), respInput),
		"OpenAPI ValidateResponse failed for %s %s (status=%d, body=%s)", method, path, rec.Code, rec.Body.String())

	h.covered[method+" "+route.Path] = struct{}{}
	return rec
}

func TestOpenAPIContractAllAdminResources(t *testing.T) {
	doc := loadAndValidateOpenAPISpec(t)
	h := newContractHarness(t, doc)

	t.Run("HealthAndAuth", func(t *testing.T) {
		testOpenAPIHealthAndAuth(t, h)
	})
	t.Run("Nodes", func(t *testing.T) {
		testOpenAPINodes(t, h)
	})
	t.Run("UsersAndSubscriptions", func(t *testing.T) {
		testOpenAPIUsersAndSubscriptions(t, h)
	})
	t.Run("MetricsAndAlerts", func(t *testing.T) {
		testOpenAPIMetricsAndAlerts(t, h)
	})
	t.Run("SlotsAndUpstreams", func(t *testing.T) {
		testOpenAPISlotsAndUpstreams(t, h)
	})
	t.Run("IPProvidersAndRotations", func(t *testing.T) {
		testOpenAPIIPProvidersAndRotations(t, h)
	})
	t.Run("AdminsAndSettings", func(t *testing.T) {
		testOpenAPIAdminsAndSettings(t, h)
	})
	t.Run("OpsAuditAndErrors", func(t *testing.T) {
		testOpenAPIOpsAuditAndErrors(t, h)
	})

	// Enforce 100% operation coverage across every documented method+path in docs/openapi.yaml.
	expectedOps := make(map[string]struct{})
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			expectedOps[method+" "+path] = struct{}{}
		}
	}
	assert.Equal(t, expectedOps, h.covered, "contract suite must exercise 100% of documented OpenAPI operations")
}

func testOpenAPIHealthAndAuth(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)

	// GET /api/v1/health
	rec := h.do(env, http.MethodGet, "/api/v1/health", nil, nil, http.StatusOK)
	var health HealthResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &health))
	assert.Equal(t, "ok", health.Status)

	// POST /api/v1/auth/login (real Argon2id verification)
	loginRec := h.do(env, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": env.adminPwd,
	}, nil, http.StatusOK)
	var loginResp LoginResponse
	require.NoError(t, json.Unmarshal(loginRec.Body.Bytes(), &loginResp))
	require.True(t, loginResp.Authenticated)
	sess := &clientSession{cookies: loginRec.Result().Cookies(), csrf: loginResp.CSRFToken}

	// GET /api/v1/auth/me
	h.do(env, http.MethodGet, "/api/v1/auth/me", nil, sess, http.StatusOK)

	// Seed two additional sessions so we can test GET /sessions, DELETE /sessions/{id}, and POST /sessions/revoke-others.
	_ = env.fastLoginWithUA(t, "ContractExtra-1/1.0")
	_ = env.fastLoginWithUA(t, "ContractExtra-2/1.0")

	sessRec := h.do(env, http.MethodGet, "/api/v1/auth/sessions", nil, sess, http.StatusOK)
	var sessList ListEnvelope[auth.SessionInfo]
	require.NoError(t, json.Unmarshal(sessRec.Body.Bytes(), &sessList))
	require.Len(t, sessList.Items, 3)

	var nonCurrentID int64
	for _, item := range sessList.Items {
		if !item.Current {
			nonCurrentID = item.ID
			break
		}
	}
	require.Positive(t, nonCurrentID)

	// DELETE /api/v1/auth/sessions/{id}
	h.do(env, http.MethodDelete, "/api/v1/auth/sessions/"+strconv.FormatInt(nonCurrentID, 10), nil, sess, http.StatusOK)

	// POST /api/v1/auth/sessions/revoke-others
	revRec := h.do(env, http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, sess, http.StatusOK)
	var revResp RevokeOtherSessionsResponse
	require.NoError(t, json.Unmarshal(revRec.Body.Bytes(), &revResp))
	assert.Equal(t, int64(1), revResp.Revoked)

	// POST /api/v1/auth/change-password
	tok, err := crypto.RandomToken(14)
	require.NoError(t, err)
	newPwd := "Contract!" + tok
	cpRec := h.do(env, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"current_password": env.adminPwd,
		"new_password":     newPwd,
	}, sess, http.StatusOK)
	var cpResp ChangePasswordResponse
	require.NoError(t, json.Unmarshal(cpRec.Body.Bytes(), &cpResp))
	require.True(t, cpResp.OK)
	sess = &clientSession{cookies: cpRec.Result().Cookies(), csrf: cpResp.CSRFToken}

	// POST /api/v1/auth/totp/setup
	setupRec := h.do(env, http.MethodPost, "/api/v1/auth/totp/setup", nil, sess, http.StatusOK)
	var setupResp TOTPSetupResponse
	require.NoError(t, json.Unmarshal(setupRec.Body.Bytes(), &setupResp))
	require.NotEmpty(t, setupResp.Secret)

	// POST /api/v1/auth/totp/enable
	code1, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	enRec := h.do(env, http.MethodPost, "/api/v1/auth/totp/enable", map[string]any{
		"code": code1,
	}, sess, http.StatusOK)
	var enResp TOTPEnableResponse
	require.NoError(t, json.Unmarshal(enRec.Body.Bytes(), &enResp))
	require.True(t, enResp.TOTPEnabled)
	require.Len(t, enResp.RecoveryCodes, 8)
	rotatedSess := &clientSession{cookies: enRec.Result().Cookies(), csrf: enResp.CSRFToken}
	h.do(env, http.MethodGet, "/api/v1/auth/me", nil, rotatedSess, http.StatusOK)

	// POST /api/v1/auth/login (with TOTP enabled -> challenge) + POST /api/v1/auth/totp
	env.advance(35 * time.Second)
	chRec := h.do(env, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": newPwd,
	}, nil, http.StatusOK)
	var chResp LoginResponse
	require.NoError(t, json.Unmarshal(chRec.Body.Bytes(), &chResp))
	require.True(t, chResp.TOTPRequired)
	require.NotEmpty(t, chResp.ChallengeToken)

	code2, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	totpRec := h.do(env, http.MethodPost, "/api/v1/auth/totp", map[string]any{
		"challenge_token": chResp.ChallengeToken,
		"code":            code2,
	}, nil, http.StatusOK)
	var verifiedResp LoginResponse
	require.NoError(t, json.Unmarshal(totpRec.Body.Bytes(), &verifiedResp))
	require.True(t, verifiedResp.Authenticated)
	sess = &clientSession{cookies: totpRec.Result().Cookies(), csrf: verifiedResp.CSRFToken}

	// POST /api/v1/auth/totp/disable
	disRec := h.do(env, http.MethodPost, "/api/v1/auth/totp/disable", map[string]any{
		"password": newPwd,
		"code":     enResp.RecoveryCodes[0],
	}, sess, http.StatusOK)
	var disResp TOTPDisableResponse
	require.NoError(t, json.Unmarshal(disRec.Body.Bytes(), &disResp))
	require.False(t, disResp.TOTPEnabled)
	sess = &clientSession{cookies: disRec.Result().Cookies(), csrf: disResp.CSRFToken}

	// POST /api/v1/auth/logout
	h.do(env, http.MethodPost, "/api/v1/auth/logout", nil, sess, http.StatusOK)
}

func testOpenAPINodes(t *testing.T, h *contractHarness) {
	t.Helper()
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
	})
	sess := env.fastLogin(t)

	// POST /api/v1/nodes/reality-keygen
	kgRec := h.do(env, http.MethodPost, "/api/v1/nodes/reality-keygen", nil, sess, http.StatusOK)
	var kp RealityKeypairDTO
	require.NoError(t, json.Unmarshal(kgRec.Body.Bytes(), &kp))

	// POST /api/v1/nodes (exit + relay)
	exitRec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "contract-exit-1",
		"role":                "exit",
		"agent_addr":          "10.250.0.10:9223",
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"reality_mode":        "self_steal",
		"reality_sni":         "exit.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"host_label_base":     "Exit",
		"client_transport":    "xhttp",
		"enabled":             true,
	}, sess, http.StatusCreated)
	var exitNode NodeDTO
	require.NoError(t, json.Unmarshal(exitRec.Body.Bytes(), &exitNode))

	relayRec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "contract-relay-1",
		"role":                "relay",
		"agent_addr":          "10.250.0.11:9223",
		"public_ipv4":         "203.0.113.11",
		"relay_slot_ports":    map[string]int{"1": 8445},
		"client_transport":    "vision",
		"target_exit_node_id": exitNode.ID,
		"enabled":             true,
	}, sess, http.StatusCreated)
	var relayNode NodeDTO
	require.NoError(t, json.Unmarshal(relayRec.Body.Bytes(), &relayNode))

	// GET /api/v1/nodes
	h.do(env, http.MethodGet, "/api/v1/nodes", nil, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/nodes?role=relay&enabled=true", nil, sess, http.StatusOK)

	// PATCH /api/v1/nodes/{id}
	relayIDStr := strconv.FormatInt(relayNode.ID, 10)
	h.do(env, http.MethodPatch, "/api/v1/nodes/"+relayIDStr, map[string]any{
		"host_label_base":     "Relay-Updated",
		"target_exit_node_id": nil,
	}, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/sync & /restart
	nc.EXPECT().SyncNode(mock.Anything, relayNode.ID).Return("sha256:contract123", nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+relayIDStr+"/sync", nil, sess, http.StatusOK)

	nc.EXPECT().RestartNode(mock.Anything, relayNode.ID).Return("25.1.1", nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+relayIDStr+"/restart", nil, sess, http.StatusOK)

	// DELETE /api/v1/nodes/{id}
	h.do(env, http.MethodDelete, "/api/v1/nodes/"+relayIDStr, nil, sess, http.StatusOK)
}

func testOpenAPIUsersAndSubscriptions(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// POST /api/v1/users (with atomic initial_subscription)
	createRec := h.do(env, http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "contract-alice",
		"display_name": "Contract Alice",
		"telegram_id":  "@contract_alice",
		"status":       "active",
		"note":         "contract test user",
		"initial_subscription": map[string]any{
			"name":                   "phone",
			"status":                 "active",
			"traffic_limit_bytes":    1073741824,
			"traffic_reset_strategy": "month",
			"expire_at":              "2027-01-01T00:00:00Z",
			"assigned_slot":          1,
			"allow_direct":           true,
			"note":                   "initial device",
		},
	}, sess, http.StatusCreated)
	var user UserDetailDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &user))
	uidStr := strconv.FormatInt(user.ID, 10)
	require.Len(t, user.Subscriptions, 1)

	// GET /api/v1/users
	h.do(env, http.MethodGet, "/api/v1/users?status=active&search=contract", nil, sess, http.StatusOK)

	// GET /api/v1/users/{id}
	h.do(env, http.MethodGet, "/api/v1/users/"+uidStr, nil, sess, http.StatusOK)

	// PATCH /api/v1/users/{id}
	h.do(env, http.MethodPatch, "/api/v1/users/"+uidStr, map[string]any{
		"display_name": "Contract Alice Updated",
		"note":         "updated",
	}, sess, http.StatusOK)

	// POST /api/v1/subscriptions
	createSubRec := h.do(env, http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id":                user.ID,
		"name":                   "laptop",
		"status":                 "active",
		"traffic_limit_bytes":    2147483648,
		"traffic_reset_strategy": "week",
		"expire_at":              "2027-02-01T00:00:00Z",
		"assigned_slot":          0,
		"allow_direct":           true,
		"note":                   "second device",
	}, sess, http.StatusCreated)
	var subDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(createSubRec.Body.Bytes(), &subDTO))
	sidStr := strconv.FormatInt(subDTO.ID, 10)

	// GET /api/v1/subscriptions
	h.do(env, http.MethodGet, "/api/v1/subscriptions?user_id="+uidStr+"&status=active&slot=0", nil, sess, http.StatusOK)

	// GET /api/v1/subscriptions/{id}
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr, nil, sess, http.StatusOK)

	// PATCH /api/v1/subscriptions/{id}
	h.do(env, http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"expire_at":     nil,
		"reset_traffic": true,
		"note":          "updated device",
	}, sess, http.StatusOK)

	// POST /api/v1/subscriptions/{id}/rotate-token
	h.do(env, http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", nil, sess, http.StatusOK)

	// GET /api/v1/subscriptions/{id}/subscription
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr+"/subscription", nil, sess, http.StatusOK)

	// DELETE /api/v1/subscriptions/{id}
	h.do(env, http.MethodDelete, "/api/v1/subscriptions/"+sidStr, nil, sess, http.StatusOK)

	// DELETE /api/v1/users/{id}
	h.do(env, http.MethodDelete, "/api/v1/users/"+uidStr, nil, sess, http.StatusOK)
}

func testOpenAPIMetricsAndAlerts(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "metrics-exit",
		Role:       xray.RoleExit,
		AgentAddr:  "10.250.0.20:9223",
		PublicIPv4: "198.51.100.20",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	nowTS := env.currentTime().Unix()
	require.NoError(t, env.st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID:        node.ID,
		TS:            nowTS - 60,
		CPUPct:        22.5,
		MemUsedBytes:  512000,
		MemTotalBytes: 2048000,
		NetRxBps:      1000,
		NetTxBps:      2000,
		DiskUsedPct:   35.0,
		Load1:         0.3,
		XrayUp:        true,
		ActiveUsers:   2,
	}))

	// GET /api/v1/metrics/summary
	h.do(env, http.MethodGet, "/api/v1/metrics/summary", nil, sess, http.StatusOK)

	// GET /api/v1/metrics/timeseries
	h.do(env, http.MethodGet, "/api/v1/metrics/timeseries?node_id="+strconv.FormatInt(node.ID, 10)+"&range=1h", nil, sess, http.StatusOK)

	// POST /api/v1/alerts/rules
	ruleRec := h.do(env, http.MethodPost, "/api/v1/alerts/rules", map[string]any{
		"name":         "Contract CPU Alert",
		"metric":       "cpu_pct",
		"operator":     ">=",
		"threshold":    80.0,
		"duration_sec": 60,
		"severity":     "warning",
		"enabled":      true,
	}, sess, http.StatusCreated)
	var rule AlertRuleDTO
	require.NoError(t, json.Unmarshal(ruleRec.Body.Bytes(), &rule))
	ruleIDStr := strconv.FormatInt(rule.ID, 10)

	// GET /api/v1/alerts/rules
	h.do(env, http.MethodGet, "/api/v1/alerts/rules", nil, sess, http.StatusOK)

	// PATCH /api/v1/alerts/rules/{id}
	h.do(env, http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{
		"threshold":   90.0,
		"severity":    "critical",
		"muted_until": nil,
	}, sess, http.StatusOK)

	// Seed alert event and GET /api/v1/alerts/events
	require.NoError(t, env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID:  rule.ID,
		NodeID:  &node.ID,
		State:   "firing",
		Value:   93.4,
		Message: "cpu_pct 93.40 >= 90.00",
	}))
	h.do(env, http.MethodGet, "/api/v1/alerts/events?state=firing&limit=20", nil, sess, http.StatusOK)

	// DELETE /api/v1/alerts/rules/{id}
	h.do(env, http.MethodDelete, "/api/v1/alerts/rules/"+ruleIDStr, nil, sess, http.StatusOK)
}

func testOpenAPISlotsAndUpstreams(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)
	ctx := context.Background()

	// POST /api/v1/slots/{slot}/upstreams (default DB path without UpstreamService)
	rawVLESS := "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#Contract-EU"
	upRec := h.do(env, http.MethodPost, "/api/v1/slots/1/upstreams", map[string]any{
		"name":       "Contract-EU",
		"raw_config": rawVLESS,
	}, sess, http.StatusCreated)
	var up UpstreamDTO
	require.NoError(t, json.Unmarshal(upRec.Body.Bytes(), &up))
	upIDStr := strconv.FormatInt(up.ID, 10)

	// Wire generated MockUpstreamService for probe, apply, rollback, and delete.
	mockUp := NewMockUpstreamService(t)
	env.srv.upstreams = mockUp

	now := env.currentTime()
	mockUp.EXPECT().ProbeUpstream(mock.Anything, 1, up.ID, "https://probe.example.com/generate_204").
		RunAndReturn(func(callCtx context.Context, _ int, upstreamID int64, _ string) (upstream.ProbeResult, error) {
			_ = env.st.UpdateUpstreamProbe(callCtx, upstreamID, true, 31, "198.51.100.77", now, "")
			return upstream.ProbeResult{OK: true, RTTMs: 31, EgressIP: "198.51.100.77", ProbedAt: now}, nil
		}).Once()

	// POST /api/v1/slots/{slot}/upstreams/{id}/probe
	h.do(env, http.MethodPost, "/api/v1/slots/1/upstreams/"+upIDStr+"/probe", map[string]any{
		"probe_url": "https://probe.example.com/generate_204",
	}, sess, http.StatusOK)

	// POST /api/v1/slots/{slot}/apply
	mockUp.EXPECT().ApplyUpstream(mock.Anything, "admin", 1, up.ID, mock.Anything).
		RunAndReturn(func(callCtx context.Context, actor string, slot int, upstreamID int64, opts upstream.ApplyOptions) (*store.EgressSlot, error) {
			es, err := env.st.GetEgressSlot(callCtx, slot)
			if err != nil {
				return nil, err
			}
			es.Mode = upstream.SlotModeUpstream
			es.ActiveUpstreamID = &upstreamID
			if opts.Label != nil {
				es.Label = *opts.Label
			}
			if err := env.st.UpsertEgressSlot(callCtx, es); err != nil {
				return nil, err
			}
			_ = env.st.AppendUpstreamHistory(callCtx, &store.UpstreamHistory{
				Slot:       slot,
				UpstreamID: &upstreamID,
				Mode:       es.Mode,
				AppliedBy:  actor,
			})
			return es, nil
		}).Once()
	h.do(env, http.MethodPost, "/api/v1/slots/1/apply", map[string]any{
		"mode":        "upstream",
		"upstream_id": up.ID,
		"label":       "EU Exit",
	}, sess, http.StatusOK)

	// GET /api/v1/slots
	h.do(env, http.MethodGet, "/api/v1/slots", nil, sess, http.StatusOK)

	// PATCH /api/v1/slots/{slot}
	h.do(env, http.MethodPatch, "/api/v1/slots/1", map[string]any{
		"label": "DE Residential",
	}, sess, http.StatusOK)

	// POST /api/v1/slots/{slot}/rollback
	mockUp.EXPECT().RollbackSlot(mock.Anything, "admin", 1).
		RunAndReturn(func(callCtx context.Context, actor string, slot int) (*store.EgressSlot, error) {
			es, err := env.st.GetEgressSlot(callCtx, slot)
			if err != nil {
				return nil, err
			}
			es.Mode = upstream.SlotModeBlackhole
			es.ActiveUpstreamID = nil
			if err := env.st.UpsertEgressSlot(callCtx, es); err != nil {
				return nil, err
			}
			_ = env.st.AppendUpstreamHistory(callCtx, &store.UpstreamHistory{
				Slot:      slot,
				Mode:      es.Mode,
				AppliedBy: actor,
			})
			return es, nil
		}).Once()
	h.do(env, http.MethodPost, "/api/v1/slots/1/rollback", nil, sess, http.StatusOK)

	// DELETE /api/v1/slots/{slot}/upstreams/{id}
	mockUp.EXPECT().DeleteUpstream(mock.Anything, "admin", 1, up.ID).
		RunAndReturn(func(callCtx context.Context, _ string, _ int, upstreamID int64) error {
			return env.st.DeleteUpstream(callCtx, upstreamID)
		}).Once()
	h.do(env, http.MethodDelete, "/api/v1/slots/1/upstreams/"+upIDStr, nil, sess, http.StatusOK)
	_ = ctx
}

func testOpenAPIIPProvidersAndRotations(t *testing.T, h *contractHarness) {
	t.Helper()
	pluginDir := filepath.Join(t.TempDir(), "providers.d")
	require.NoError(t, os.MkdirAll(pluginDir, 0o750))
	pluginBin := filepath.Join(pluginDir, "example-vm")
	buildCmd := exec.Command("go", "build", "-o", pluginBin, "../../cmd/waygate-provider-example")
	out, buildErr := buildCmd.CombinedOutput()
	require.NoError(t, buildErr, "build example plugin: %s", string(out))
	require.NoError(t, os.Chmod(pluginBin, 0o750))

	reg := ipmgmt.NewRegistry()
	require.NoError(t, reg.LoadPluginsDir(context.Background(), pluginDir))

	mockIP := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = mockIP
		cfg.ProviderCatalog = reg
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	// GET /api/v1/providers/catalog
	catRec := h.do(env, http.MethodGet, "/api/v1/providers/catalog", nil, sess, http.StatusOK)
	var catResp ListEnvelope[ProviderDescriptorDTO]
	require.NoError(t, json.Unmarshal(catRec.Body.Bytes(), &catResp))
	assert.GreaterOrEqual(t, len(catResp.Items), 5)

	h.do(env, http.MethodGet, "/api/v1/providers/catalog?category=vm", nil, sess, http.StatusOK)

	// POST /api/v1/providers (external plugin provider)
	pluginProvRec := h.do(env, http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "contract-plugin-vm",
		"kind": "example-vm",
		"config": map[string]string{
			"api_token": "example-plugin-contract-token",
			"region":    "eu-central",
		},
	}, sess, http.StatusCreated)
	var pluginProv ProviderDTO
	require.NoError(t, json.Unmarshal(pluginProvRec.Body.Bytes(), &pluginProv))
	assert.Equal(t, "example-vm", pluginProv.Kind)
	assert.Equal(t, "vm", pluginProv.Category)
	h.do(env, http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(pluginProv.ID, 10), nil, sess, http.StatusOK)

	node := &store.Node{
		Name:       "ip-exit-1",
		Role:       xray.RoleExit,
		AgentAddr:  "10.250.0.30:9223",
		PublicIPv4: "198.51.100.30",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

	// POST /api/v1/providers
	provRec := h.do(env, http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "contract-cf",
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": "example-contract-token",
			"zone_id":   "zone-contract-001",
		},
	}, sess, http.StatusCreated)
	var prov ProviderDTO
	require.NoError(t, json.Unmarshal(provRec.Body.Bytes(), &prov))

	// GET /api/v1/providers
	h.do(env, http.MethodGet, "/api/v1/providers?category=dns", nil, sess, http.StatusOK)

	// POST /api/v1/ip/checks/run
	mockIP.EXPECT().RunChecks(mock.Anything, node.ID).
		RunAndReturn(func(callCtx context.Context, nodeID int64) ([]store.IPCheck, error) {
			c := &store.IPCheck{
				NodeID:    nodeID,
				IP:        "198.51.100.30",
				Family:    "ipv4",
				Port:      443,
				OK:        true,
				RTTMs:     14,
				Detail:    "ok",
				CheckedAt: env.currentTime(),
			}
			if err := env.st.InsertIPCheck(callCtx, c); err != nil {
				return nil, err
			}
			return []store.IPCheck{*c}, nil
		}).Once()
	h.do(env, http.MethodPost, "/api/v1/ip/checks/run", map[string]any{"node_id": node.ID}, sess, http.StatusOK)

	// GET /api/v1/ip/checks
	h.do(env, http.MethodGet, "/api/v1/ip/checks?node_id="+strconv.FormatInt(node.ID, 10)+"&limit=10", nil, sess, http.StatusOK)

	// POST /api/v1/ip/rotations/plan
	mockIP.EXPECT().PlanRotation(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, req PlanRotationRequest) (*store.IPRotation, error) {
			rot := &store.IPRotation{
				NodeID:       req.NodeID,
				ProviderID:   req.ProviderID,
				State:        "planned",
				OldIPv4:      "198.51.100.30",
				NewIPv4:      req.NewIPv4,
				PlanJSON:     `{"steps":["gate","cutover","verify"]}`,
				RollbackJSON: `{"restore_ipv4":"198.51.100.30"}`,
			}
			if err := env.st.CreateIPRotation(callCtx, rot); err != nil {
				return nil, err
			}
			return rot, nil
		}).Once()
	planRec := h.do(env, http.MethodPost, "/api/v1/ip/rotations/plan", map[string]any{
		"node_id":         node.ID,
		"dns_provider_id": prov.ID,
		"new_ipv4":        "203.0.113.30",
		"domain":          "exit.example.com",
	}, sess, http.StatusCreated)
	var rot IPRotationDTO
	require.NoError(t, json.Unmarshal(planRec.Body.Bytes(), &rot))
	rotIDStr := strconv.FormatInt(rot.ID, 10)

	// GET /api/v1/ip/rotations
	h.do(env, http.MethodGet, "/api/v1/ip/rotations?node_id="+strconv.FormatInt(node.ID, 10)+"&limit=10", nil, sess, http.StatusOK)

	// POST /api/v1/ip/rotations/{id}/{gate,cutover,verify,rollback}
	transition := func(state string) func(context.Context, string, int64) (*store.IPRotation, error) {
		return func(callCtx context.Context, _ string, id int64) (*store.IPRotation, error) {
			cur, err := env.st.GetIPRotationByID(callCtx, id)
			if err != nil {
				return nil, err
			}
			cur.State = state
			if err := env.st.UpdateIPRotation(callCtx, cur); err != nil {
				return nil, err
			}
			return cur, nil
		}
	}
	mockIP.EXPECT().GateRotation(mock.Anything, "admin", rot.ID).RunAndReturn(transition("gated")).Once()
	h.do(env, http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/gate", nil, sess, http.StatusOK)

	mockIP.EXPECT().CutoverRotation(mock.Anything, "admin", rot.ID).RunAndReturn(transition("verifying")).Once()
	h.do(env, http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/cutover", nil, sess, http.StatusOK)

	mockIP.EXPECT().VerifyRotation(mock.Anything, "admin", rot.ID).RunAndReturn(transition("completed")).Once()
	h.do(env, http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/verify", nil, sess, http.StatusOK)

	mockIP.EXPECT().RollbackRotation(mock.Anything, "admin", rot.ID).RunAndReturn(transition("rolled_back")).Once()
	h.do(env, http.MethodPost, "/api/v1/ip/rotations/"+rotIDStr+"/rollback", nil, sess, http.StatusOK)

	// DELETE /api/v1/providers/{id}
	h.do(env, http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(prov.ID, 10), nil, sess, http.StatusOK)
}

func testOpenAPIAdminsAndSettings(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// GET /api/v1/admins
	h.do(env, http.MethodGet, "/api/v1/admins", nil, sess, http.StatusOK)

	// POST /api/v1/admins
	tok1, err := crypto.RandomToken(12)
	require.NoError(t, err)
	tok2, err := crypto.RandomToken(12)
	require.NoError(t, err)
	createAdmRec := h.do(env, http.MethodPost, "/api/v1/admins", map[string]any{
		"username": "contract-operator",
		"password": "Op!" + tok1,
	}, sess, http.StatusCreated)
	var createdAdm AdminDTO
	require.NoError(t, json.Unmarshal(createAdmRec.Body.Bytes(), &createdAdm))
	aidStr := strconv.FormatInt(createdAdm.ID, 10)

	// POST /api/v1/admins/{id}/reset-password
	h.do(env, http.MethodPost, "/api/v1/admins/"+aidStr+"/reset-password", map[string]any{
		"new_password":     "Reset!" + tok2,
		"current_password": env.adminPwd,
	}, sess, http.StatusOK)

	// DELETE /api/v1/admins/{id}
	h.do(env, http.MethodDelete, "/api/v1/admins/"+aidStr, nil, sess, http.StatusOK)

	// GET/PUT /api/v1/settings/general
	h.do(env, http.MethodGet, "/api/v1/settings/general", nil, sess, http.StatusOK)
	h.do(env, http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Waygate Contract",
		"profile_update_hours": 24,
		"sub_base_url":         "https://vpn.example.com",
		"sub_prefix":           "/connect",
		"default_relay_label":  "Edge",
		"default_exit_label":   "Core",
	}, sess, http.StatusOK)

	// GET/PUT /api/v1/settings/telegram
	h.do(env, http.MethodGet, "/api/v1/settings/telegram", nil, sess, http.StatusOK)
	tgTok, err := crypto.RandomToken(16)
	require.NoError(t, err)
	h.do(env, http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:" + tgTok,
		"allowed_chat_ids": []int64{10001},
		"api_base_url":     "https://api.telegram.org",
	}, sess, http.StatusOK)

	// GET/PUT/preview/reset /api/v1/settings/subscription-page
	h.do(env, http.MethodGet, "/api/v1/settings/subscription-page", nil, sess, http.StatusOK)
	h.do(env, http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title":                   "Custom Sub Title",
		"subtitle":                "Fast access",
		"support_url":             "https://support.example.com",
		"announcement":            "Planned maintenance",
		"default_lang":            "en",
		"default_theme":           "system",
		"enabled_apps":            []string{"v2rayng", "clash"},
		"custom_template_enabled": true,
		"custom_template_html":    "<!DOCTYPE html><html><body>{{.Title}}</body></html>",
	}, sess, http.StatusOK)
	h.do(env, http.MethodPost, "/api/v1/settings/subscription-page/preview", map[string]any{}, sess, http.StatusOK)
	h.do(env, http.MethodPost, "/api/v1/settings/subscription-page/reset", map[string]any{}, sess, http.StatusOK)
}

func testOpenAPIOpsAuditAndErrors(t *testing.T, h *contractHarness) {
	t.Helper()

	// 1. POST /api/v1/notify/test -> 503 when unconfigured
	envNilNotify := newTestEnv(t)
	sessNil := envNilNotify.fastLogin(t)
	h.do(envNilNotify, http.MethodPost, "/api/v1/notify/test", nil, sessNil, http.StatusServiceUnavailable)

	// 2. POST /api/v1/notify/test -> 200 when configured
	mockNotify := NewMockNotifyTester(t)
	backupDir := filepath.Join(t.TempDir(), "contract-backups")
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Notify = mockNotify
		cfg.BackupDir = backupDir
	})
	sess := env.fastLogin(t)

	mockNotify.EXPECT().SendTestNotification(mock.Anything).Return(2, nil).Once()
	notifyRec := h.do(env, http.MethodPost, "/api/v1/notify/test", map[string]any{}, sess, http.StatusOK)
	var notifyResp NotifyTestResponse
	require.NoError(t, json.Unmarshal(notifyRec.Body.Bytes(), &notifyResp))
	assert.True(t, notifyResp.OK)
	assert.Equal(t, 2, notifyResp.SentTo)

	// 3. POST /api/v1/system/backup -> 200 application/octet-stream SQLite binary
	bkpRec := h.doWithHeaders(env, http.MethodPost, "/api/v1/system/backup", nil, sess, map[string]string{
		"Accept": "application/octet-stream, application/json",
	}, http.StatusOK)
	assert.Equal(t, "application/octet-stream", bkpRec.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(bkpRec.Body.Bytes(), []byte("SQLite format 3\x00")))

	// 4. GET /api/v1/audit
	h.do(env, http.MethodGet, "/api/v1/audit?actor=admin&limit=20&offset=0", nil, sess, http.StatusOK)

	// 5. Error envelopes: 400, 401, 403, 404, 409 validated end-to-end against ErrorEnvelope schema.
	// 400 Bad Request (valid request schema, rejected by business rule: reserved username)
	h.do(env, http.MethodPost, "/api/v1/users", map[string]any{"username": "egress"}, sess, http.StatusBadRequest)

	// 401 Unauthorized (missing session cookie)
	h.do(env, http.MethodGet, "/api/v1/nodes", nil, nil, http.StatusUnauthorized)

	// 403 Forbidden (valid session cookie, missing CSRF token)
	noCSRF := &clientSession{cookies: sess.cookies, csrf: ""}
	h.do(env, http.MethodPost, "/api/v1/users", map[string]any{"username": "csrf-blocked"}, noCSRF, http.StatusForbidden)

	// 404 Not Found
	h.do(env, http.MethodDelete, "/api/v1/users/999999", nil, sess, http.StatusNotFound)

	// 409 Conflict (duplicate username)
	h.do(env, http.MethodPost, "/api/v1/users", map[string]any{"username": "dup-user"}, sess, http.StatusCreated)
	h.do(env, http.MethodPost, "/api/v1/users", map[string]any{"username": "dup-user"}, sess, http.StatusConflict)
}
