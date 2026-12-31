package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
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
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

var registerOpenAPIBodyDecodersOnce sync.Once

func ensureOpenAPIBodyDecoders() {
	registerOpenAPIBodyDecodersOnce.Do(func() {
		openapi3filter.RegisterBodyDecoder("application/octet-stream", openapi3filter.FileBodyDecoder)
		openapi3filter.RegisterBodyDecoder("text/event-stream", openapi3filter.PlainBodyDecoder)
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
			if !ok {
				return true
			}
			var patternArg ast.Expr
			switch sel.Sel.Name {
			case "HandleFunc":
				patternArg = call.Args[0]
			case "handleRoute":
				if len(call.Args) < 4 {
					return true
				}
				patternArg = call.Args[1]
			default:
				return true
			}
			lit, ok := patternArg.(*ast.BasicLit)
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
	t.Parallel()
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
		concretePath := strings.NewReplacer("{id}", "999999").Replace(tmplPath)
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
						tmplPath == "/api/v1/admins/{id}" ||
						tmplPath == "/api/v1/admins/{id}/reset-password" {
						extra["Content-Type"] = "text/plain"
						body = "probe"
					} else {
						body = map[string]any{"__parity_probe__": true}
					}
				}
			}

			var rec *httptest.ResponseRecorder
			if tmplPath == "/api/v1/events/stream" && method == http.MethodGet {
				sseCtx, sseCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				rec = env.doReqWithContext(sseCtx, method, concretePath, body, sess, extra)
				sseCancel()
			} else {
				rec = env.doReqWithHeaders(method, concretePath, body, sess, extra)
			}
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
	return h.doWithContext(context.Background(), env, method, path, body, sess, extraHeaders, wantStatus)
}

func (h *contractHarness) doWithContext(
	ctx context.Context,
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

	req := httptest.NewRequest(method, "http://127.0.0.1:8090"+path, makeBody()).WithContext(ctx)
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
	t.Parallel()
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
	t.Run("GatewaysAndChains", func(t *testing.T) {
		testOpenAPIGatewaysAndChains(t, h)
	})
	t.Run("RoutingProfiles", func(t *testing.T) {
		testOpenAPIRoutingProfiles(t, h)
	})
	t.Run("Mirrors", func(t *testing.T) {
		testOpenAPIMirrors(t, h)
	})
	t.Run("DNSProvidersAndIPChecks", func(t *testing.T) {
		testOpenAPIDNSProvidersAndIPChecks(t, h)
	})
	t.Run("AdminsAndSettings", func(t *testing.T) {
		testOpenAPIAdminsAndSettings(t, h)
	})
	t.Run("OpsAuditAndErrors", func(t *testing.T) {
		testOpenAPIOpsAuditAndErrors(t, h)
	})
	t.Run("Webhooks", func(t *testing.T) {
		testOpenAPIWebhooks(t, h)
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

func TestOpenAPISecurityRequirements(t *testing.T) {
	t.Parallel()
	doc := loadAndValidateOpenAPISpec(t)

	requireSchemeSets := func(path, method string, wantSets ...[]string) {
		t.Helper()
		item := doc.Paths.Find(path)
		require.NotNil(t, item, "missing path %s", path)
		op := item.GetOperation(method)
		require.NotNil(t, op, "missing operation %s %s", method, path)
		require.NotNil(t, op.Security, "missing security requirements on %s %s", method, path)
		require.Len(t, *op.Security, len(wantSets), "security requirement count mismatch on %s %s", method, path)

		for i, want := range wantSets {
			got := make([]string, 0, len((*op.Security)[i]))
			for k := range (*op.Security)[i] {
				got = append(got, k)
			}
			assert.ElementsMatch(t, want, got, "security schemes mismatch on %s %s[%d]", method, path, i)
		}
	}

	requireSchemes := func(path, method string, want ...string) {
		t.Helper()
		requireSchemeSets(path, method, want)
	}

	require.Contains(t, doc.Components.SecuritySchemes, "apiTokenBearer")
	requireSchemes("/api/v1/alerts/webhook/security", http.MethodPost, "webhookBearer")
	requireSchemes("/api/v1/alerts/webhook/security/status", http.MethodGet, "sessionCookie")
	requireSchemeSets("/api/v1/alerts/mutes", http.MethodGet, []string{"sessionCookie"}, []string{"apiTokenBearer"})
	requireSchemes("/api/v1/alerts/mutes", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/alerts/mutes/{id}", http.MethodDelete, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/events/stream", http.MethodGet, "sessionCookie")
	requireSchemeSets("/api/v1/cluster/pending", http.MethodGet, []string{"sessionCookie"}, []string{"apiTokenBearer"})
	requireSchemeSets("/api/v1/cluster/apply", http.MethodPost, []string{"sessionCookie", "csrfHeader"}, []string{"apiTokenBearer"})
	requireSchemes("/api/v1/nodes/{id}/core/install", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemeSets("/api/v1/nodes/{id}/core/install/status", http.MethodGet, []string{"sessionCookie"}, []string{"apiTokenBearer"})
	requireSchemes("/api/v1/system/database", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/system/proxy-check", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/system/encryption-health", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/auth/step-up", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/auth/step-up/lock", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/auth/totp/recovery-codes/regenerate", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/api-tokens", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/api-tokens", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/api-tokens/{id}", http.MethodDelete, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/admins/{id}", http.MethodPatch, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/nodes/{id}/config/reveal-secrets", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/nodes/{id}/pki/revoke", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/webhooks", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks/{id}", http.MethodGet, "sessionCookie")
	requireSchemes("/api/v1/webhooks/{id}", http.MethodPatch, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks/{id}", http.MethodDelete, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks/{id}/rotate-secret", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks/{id}/test", http.MethodPost, "sessionCookie", "csrfHeader")
	requireSchemes("/api/v1/webhooks/{id}/deliveries", http.MethodGet, "sessionCookie")

	// Verify exact parity between apiTokenBearer in OpenAPI and pat_policy.go (+ GET /api/v1/search),
	// and confirm zero undeclared tags or bare operations remain.
	declaredTags := make(map[string]struct{}, len(doc.Tags))
	for _, tag := range doc.Tags {
		declaredTags[tag.Name] = struct{}{}
	}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			assert.NotEmpty(t, strings.TrimSpace(op.Description), "operation %s %s must have a description", method, path)
			for _, tag := range op.Tags {
				_, ok := declaredTags[tag]
				assert.True(t, ok, "operation %s %s uses undeclared tag %q", method, path, tag)
			}
			_, patAllowed := patRouteScopes[path][method]
			if path == "/api/v1/search" && method == http.MethodGet {
				patAllowed = true
			}
			hasPATScheme := false
			if op.Security != nil {
				for _, req := range *op.Security {
					if _, ok := req["apiTokenBearer"]; ok {
						hasPATScheme = true
					}
				}
			}
			assert.Equal(t, patAllowed, hasPATScheme, "apiTokenBearer mismatch vs pat_policy.go on %s %s", method, path)
		}
	}

	readyItem := doc.Paths.Find("/api/v1/ready")
	require.NotNil(t, readyItem, "missing path /api/v1/ready")
	readyOp := readyItem.GetOperation(http.MethodGet)
	require.NotNil(t, readyOp, "missing GET /api/v1/ready")
	require.NotNil(t, readyOp.Security)
	assert.Empty(t, *readyOp.Security, "GET /api/v1/ready must be public (security: [])")
}

func testOpenAPIHealthAndAuth(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)

	// GET /api/v1/health
	rec := h.do(env, http.MethodGet, "/api/v1/health", nil, nil, http.StatusOK)
	var health HealthResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &health))
	assert.Equal(t, "ok", health.Status)

	// GET /api/v1/ready
	readyRec := h.do(env, http.MethodGet, "/api/v1/ready", nil, nil, http.StatusOK)
	var ready ReadyResponse
	require.NoError(t, json.Unmarshal(readyRec.Body.Bytes(), &ready))
	assert.Equal(t, "ready", ready.Status)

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

	// POST /api/v1/auth/step-up unlocks the 10-minute step-up window for TOTP enrollment.
	stepUpRec := h.do(env, http.MethodPost, "/api/v1/auth/step-up", map[string]any{
		"password": newPwd,
	}, sess, http.StatusOK)
	var stepUpResp StepUpResponse
	require.NoError(t, json.Unmarshal(stepUpRec.Body.Bytes(), &stepUpResp))
	require.True(t, stepUpResp.OK)
	require.False(t, stepUpResp.StepUpExpiresAt.IsZero())
	h.do(env, http.MethodGet, "/api/v1/auth/me", nil, sess, http.StatusOK)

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

	// POST /api/v1/auth/totp/recovery-codes/regenerate (requires step-up with TOTP now enabled)
	env.advance(35 * time.Second)
	regenStepCode, err := auth.GenerateTOTPCode(setupResp.Secret, env.currentTime())
	require.NoError(t, err)
	h.do(env, http.MethodPost, "/api/v1/auth/step-up", map[string]any{
		"password":  newPwd,
		"totp_code": regenStepCode,
	}, rotatedSess, http.StatusOK)
	regenRec := h.do(env, http.MethodPost, "/api/v1/auth/totp/recovery-codes/regenerate", map[string]any{}, rotatedSess, http.StatusOK)
	var regenResp TOTPRecoveryCodesResponse
	require.NoError(t, json.Unmarshal(regenRec.Body.Bytes(), &regenResp))
	require.Len(t, regenResp.RecoveryCodes, 8)

	// POST /api/v1/auth/step-up/lock
	lockRec := h.do(env, http.MethodPost, "/api/v1/auth/step-up/lock", map[string]any{}, rotatedSess, http.StatusOK)
	var lockResp StepUpLockResponse
	require.NoError(t, json.Unmarshal(lockRec.Body.Bytes(), &lockResp))
	require.True(t, lockResp.OK)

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

	// POST /api/v1/auth/totp/disable (using one of the regenerated recovery codes)
	disRec := h.do(env, http.MethodPost, "/api/v1/auth/totp/disable", map[string]any{
		"password": newPwd,
		"code":     regenResp.RecoveryCodes[0],
	}, sess, http.StatusOK)
	var disResp TOTPDisableResponse
	require.NoError(t, json.Unmarshal(disRec.Body.Bytes(), &disResp))
	require.False(t, disResp.TOTPEnabled)
	sess = &clientSession{cookies: disRec.Result().Cookies(), csrf: disResp.CSRFToken}

	// Passkeys endpoints (unconfigured contract coverage — full crypto lifecycle is tested in passkeys_test.go).
	h.do(env, http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": newPwd}, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/auth/passkeys", nil, sess, http.StatusOK)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, sess, http.StatusServiceUnavailable)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": "tok",
		"label":           "Contract Key",
		"credential":      map[string]any{"id": "x"},
	}, sess, http.StatusBadRequest)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/login/begin", map[string]any{}, nil, http.StatusServiceUnavailable)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": "tok",
		"credential":      map[string]any{"id": "x"},
	}, nil, http.StatusUnauthorized)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/step-up/begin", map[string]any{}, sess, http.StatusServiceUnavailable)
	h.do(env, http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
		"challenge_token": "tok",
		"credential":      map[string]any{"id": "x"},
	}, sess, http.StatusBadRequest)
	h.do(env, http.MethodDelete, "/api/v1/auth/passkeys/999999", nil, sess, http.StatusNotFound)

	// POST /api/v1/auth/logout
	h.do(env, http.MethodPost, "/api/v1/auth/logout", nil, sess, http.StatusOK)
}

func testOpenAPINodes(t *testing.T, h *contractHarness) {
	t.Helper()
	nc := NewMockNodeController(t)
	ipSvc := NewMockIPService(t)
	tlsSvc := NewMockNodeTLSCertService(t)
	tlsSvc.EXPECT().ValidateNodeManagedTLSCerts(mock.Anything, mock.Anything).Return(nil).Maybe()
	tlsSvc.EXPECT().ReconcileNodeDesiredCerts(mock.Anything, mock.Anything).Return(nil, int64(0), nil).Maybe()
	pkiDir := filepath.Join(t.TempDir(), "pki")
	require.NoError(t, pki.EnsureDir(pkiDir))
	ca, caErr := pki.InitCA()
	require.NoError(t, caErr)
	require.NoError(t, pki.SaveCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"), ca))

	env := newTestEnv(t, func(cfg *Config) {
		cfg.Nodes = nc
		cfg.IP = ipSvc
		cfg.TLSCerts = tlsSvc
		cfg.PKIDir = pkiDir
		cfg.AgentTunnelEnabled = true
		cfg.AgentTunnelPublicURL = "tls://tunnel.example.com:9443"
	})
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	// POST /api/v1/node-join-tokens, GET /api/v1/node-join-tokens, DELETE /api/v1/node-join-tokens/{id}
	jtRec := h.do(env, http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":   "contract-rev-1",
		"ttl_minutes": 15,
	}, sess, http.StatusCreated)
	var jtResp CreateNodeJoinTokenResponse
	require.NoError(t, json.Unmarshal(jtRec.Body.Bytes(), &jtResp))
	assert.True(t, jtResp.TunnelEnabled)
	assert.NotEmpty(t, jtResp.Token)

	h.do(env, http.MethodGet, "/api/v1/node-join-tokens", nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/node-join-tokens/"+strconv.FormatInt(jtResp.ID, 10), nil, sess, http.StatusOK)

	// Create DNS provider for node-binding contract validation.
	dnsProvRec := h.do(env, http.MethodPost, "/api/v1/providers", map[string]any{
		"name": "contract-dns-prov",
		"kind": "cloudflare",
		"config": map[string]any{
			"api_token": "cf-contract-token-value",
			"zone_id":   "zone-contract-1",
		},
	}, sess, http.StatusCreated)
	var dnsProv ProviderDTO
	require.NoError(t, json.Unmarshal(dnsProvRec.Body.Bytes(), &dnsProv))

	// POST /api/v1/node-join-tokens with full onboarding presets
	jtPresetRec := h.do(env, http.MethodPost, "/api/v1/node-join-tokens", map[string]any{
		"node_name":         "contract-rev-preset",
		"ttl_minutes":       30,
		"host_label_base":   "Contract",
		"public_domain":     "preset.example.com",
		"public_ipv4":       "198.51.100.70",
		"public_ipv6":       "2001:db8::70",
		"enabled":           false,
		"dns_provider_id":   dnsProv.ID,
		"dns_provider_meta": map[string]any{"record_name": "preset.example.com"},
	}, sess, http.StatusCreated)
	var jtPresetResp CreateNodeJoinTokenResponse
	require.NoError(t, json.Unmarshal(jtPresetRec.Body.Bytes(), &jtPresetResp))
	h.do(env, http.MethodGet, "/api/v1/node-join-tokens", nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/node-join-tokens/"+strconv.FormatInt(jtPresetResp.ID, 10), nil, sess, http.StatusOK)

	// POST /api/v1/nodes/probe-agent
	nc.EXPECT().ProbeAgent(mock.Anything, "10.250.0.10:9223").Return(&clustersync.AgentProbeResult{
		AgentAddr:      "10.250.0.10:9223",
		Reachable:      true,
		AgentVersion:   "0.2.0",
		CoreType:       core.CoreTypeNone,
		CoreRunning:    false,
		CoreConfigured: false,
		InstalledCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"},
		},
		Capabilities: &proto.CoreCapabilities{SupportsCoreSwitch: true, SupportsCoreInstall: true, SupportsUpstreamProbe: true},
		Hostname:     "edge1.example.com",
		OS:           "linux",
		Distro:       "Ubuntu 24.04",
		Arch:         "amd64",
		DetectedIPv4: "198.51.100.10",
		DetectedIPv6: "2001:db8::10",
		DetectedWGIP: "10.250.0.10",
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/probe-agent", map[string]any{
		"agent_addr": "10.250.0.10:9223",
	}, sess, http.StatusOK)

	// POST /api/v1/nodes/reality-keygen
	kgRec := h.do(env, http.MethodPost, "/api/v1/nodes/reality-keygen", nil, sess, http.StatusOK)
	var kp RealityKeypairDTO
	require.NoError(t, json.Unmarshal(kgRec.Body.Bytes(), &kp))

	// POST /api/v1/nodes (universal nodes with provider bindings)
	node1Rec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "contract-node-1",
		"agent_addr":          "10.250.0.10:9223",
		"public_ipv4":         "198.51.100.10",
		"public_ipv6":         "2001:db8::10",
		"public_domain":       "edge1.example.com",
		"reality_mode":        "self_steal",
		"reality_sni":         "edge1.example.com",
		"cover_tls_port":      9443,
		"exit_sni_mux":        true,
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
		"host_label_base":     "Edge",
		"client_transport":    "xhttp",
		"transit_transport":   "xhttp",
		"dns_provider_id":     dnsProv.ID,
		"dns_provider_meta":   map[string]any{"record_name": "edge1.example.com"},
		"enabled":             true,
	}, sess, http.StatusCreated)
	var node1 NodeDTO
	require.NoError(t, json.Unmarshal(node1Rec.Body.Bytes(), &node1))
	assert.Equal(t, "edge1.example.com", node1.PublicDomain)
	require.NotNil(t, node1.DNSProviderID)
	assert.Equal(t, dnsProv.ID, *node1.DNSProviderID)

	node2Rec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":              "contract-node-2",
		"agent_addr":        "10.250.0.11:9223",
		"public_ipv4":       "203.0.113.11",
		"client_transport":  "vision",
		"transit_transport": "vision",
		"enabled":           true,
	}, sess, http.StatusCreated)
	var node2 NodeDTO
	require.NoError(t, json.Unmarshal(node2Rec.Body.Bytes(), &node2))
	assert.Equal(t, "xhttp", node1.TransitTransport)
	assert.Equal(t, "vision", node2.TransitTransport)

	// GET /api/v1/cores
	h.do(env, http.MethodGet, "/api/v1/cores", nil, sess, http.StatusOK)

	// GET /api/v1/nodes
	h.do(env, http.MethodGet, "/api/v1/nodes", nil, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/nodes?enabled=true", nil, sess, http.StatusOK)

	// PATCH /api/v1/nodes/{id} (including setting and clearing DNS provider bindings; no silent SyncNode)
	node1IDStr := strconv.FormatInt(node1.ID, 10)
	node2IDStr := strconv.FormatInt(node2.ID, 10)
	h.do(env, http.MethodPatch, "/api/v1/nodes/"+node2IDStr, map[string]any{
		"public_domain":     "edge2.example.com",
		"host_label_base":   "Edge-Updated",
		"transit_transport": "xhttp",
		"dns_provider_id":   dnsProv.ID,
	}, sess, http.StatusOK)
	h.do(env, http.MethodPatch, "/api/v1/nodes/"+node2IDStr, map[string]any{
		"dns_provider_id":   nil,
		"dns_provider_meta": map[string]any{},
	}, sess, http.StatusOK)

	// GET /api/v1/nodes/{id}/detail
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node1IDStr+"/detail", nil, sess, http.StatusOK)

	// GET /api/v1/nodes/{id}/hostinfo
	nc.EXPECT().GetNodeHostInfo(mock.Anything, node1.ID).Return(&proto.HostInfoResponse{
		Timestamp:     1700000000,
		Hostname:      "edge-host-1",
		OS:            "linux",
		Distro:        "Debian 12",
		Kernel:        "6.1.0",
		Arch:          "amd64",
		UptimeSec:     3600,
		CPU:           proto.HostCPUInfo{Model: "AMD EPYC", Cores: 2},
		Memory:        proto.HostMemoryInfo{RAMTotalBytes: 2 << 30, RAMUsedBytes: 1 << 30, RAMAvailBytes: 1 << 30},
		Disks:         []proto.HostDiskInfo{{Mountpoint: "/", Device: "/dev/sda1", FSType: "ext4", TotalBytes: 20 << 30, UsedBytes: 5 << 30, AvailBytes: 15 << 30, UsedPct: 25.0}},
		Interfaces:    []proto.HostInterfaceInfo{{Name: "eth0", IPv4: []string{"198.51.100.10"}, IPv6: []string{"2001:db8::10"}, MTU: 1500, State: "up"}},
		DetectedIPv4:  "198.51.100.10",
		DetectedIPv6:  "2001:db8::10",
		TCPCongestion: "bbr",
		Connections:   proto.HostConnectionsInfo{TCP: 12, UDP: 4, Total: 16},
	}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node1IDStr+"/hostinfo", nil, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/dns/sync
	ipSvc.EXPECT().SyncNodeDNS(mock.Anything, mock.Anything, node1.ID).Return(&NodeDNSSyncResponse{
		OK:           true,
		NodeID:       node1.ID,
		ProviderID:   2,
		ProviderName: "cf-dns",
		ProviderKind: "cloudflare",
		Domain:       "edge1.example.com",
		ZoneID:       "zone-1",
		Changes: []NodeDNSRecordChangeDTO{
			{
				Type:            "A",
				Name:            "edge1.example.com",
				Action:          "updated",
				ZoneID:          "zone-1",
				RecordID:        "rec-1",
				PreviousContent: "192.0.2.10",
				Content:         "203.0.113.55",
				TTL:             120,
				Proxied:         false,
			},
			{
				Type:     "AAAA",
				Name:     "edge1.example.com",
				Action:   "unchanged",
				ZoneID:   "zone-1",
				RecordID: "rec-2",
				Content:  "2001:db8::55",
				TTL:      120,
				Proxied:  false,
			},
		},
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/dns/sync", map[string]any{}, sess, http.StatusOK)

	// GET/PUT /api/v1/nodes/{id}/config & preview/validate/reset
	nc.EXPECT().GetNodeConfig(mock.Anything, node1.ID, false).Return(&clustersync.NodeConfigSnapshot{
		NodeID:         node1.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeManaged,
		CoreConfig:     json.RawMessage(`{}`),
		ConfigTemplate: "",
		RenderedConfig: `{"log":{"loglevel":"warning"}}`,
		DeployedConfig: `{"log":{"loglevel":"warning"}}`,
		RenderedHash:   "abc",
		DeployedHash:   "abc",
		InSync:         true,
		SecretsMasked:  true,
	}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node1IDStr+"/config", nil, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/config/reveal-secrets (requires active step-up window)
	env.fastStepUp(t, sess)
	nc.EXPECT().GetNodeConfig(mock.Anything, node1.ID, true).Return(&clustersync.NodeConfigSnapshot{
		NodeID:         node1.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeManaged,
		CoreConfig:     json.RawMessage(`{}`),
		ConfigTemplate: "",
		RenderedConfig: `{"log":{"loglevel":"warning"}}`,
		DeployedConfig: `{"log":{"loglevel":"warning"}}`,
		RenderedHash:   "abc",
		DeployedHash:   "abc",
		InSync:         true,
		SecretsMasked:  false,
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/config/reveal-secrets", map[string]any{}, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/pki/revoke (owner + active step-up window)
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/pki/revoke", map[string]any{
		"serial_hex": "deadbeef1234",
		"reason":     "contract test",
	}, sess, http.StatusOK)

	nc.EXPECT().PreviewNodeConfig(mock.Anything, node1.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(&clustersync.NodeConfigPreview{
		NodeID:         node1.ID,
		CoreType:       core.CoreTypeXray,
		ConfigMode:     core.ConfigModeTemplate,
		CoreConfig:     json.RawMessage(`{"security_mode":"tls","tls_cert_file":"/etc/ssl/a.crt","tls_key_file":"/etc/ssl/a.key"}`),
		RenderedConfig: `{"log":{"loglevel":"info"}}`,
		RenderedHash:   "def",
		StructuralHash: "ghi",
		ConfigFormat:   core.FormatJSON,
		SecretsMasked:  true,
		SubscriptionPreviews: &clustersync.NodeSubscriptionPreviews{
			VLESS:          "vless://00000000-0000-4000-8000-000000000001@198.51.100.10:443?encryption=none&security=tls&sni=exit.example.com&type=xhttp#node-1",
			Clash:          "proxies:\n  - name: node-1\n",
			SingBox:        `{"outbounds":[]}`,
			Xray:           `{"outbounds":[]}`,
			EndpointsCount: 1,
			Synthetic:      true,
		},
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/config/preview", map[string]any{
		"config_mode":     "template",
		"config_template": `{"log":{"loglevel":"info"}}`,
	}, sess, http.StatusOK)

	agentValid := true
	nc.EXPECT().ValidateNodeConfig(mock.Anything, node1.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(&clustersync.NodeConfigValidation{
		Valid:        true,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeManaged,
		AgentChecked: true,
		AgentValid:   &agentValid,
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/config/validate", map[string]any{
		"dry_run_agent": true,
	}, sess, http.StatusOK)

	storedN1, sErr := env.st.GetNodeByID(context.Background(), node1.ID)
	require.NoError(t, sErr)
	nc.EXPECT().UpdateNodeConfig(mock.Anything, node1.ID, mock.AnythingOfType("sync.NodeConfigCandidate")).Return(&clustersync.NodeConfigApplyResult{
		Node:         storedN1,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeTemplate,
		CoreConfig:   json.RawMessage(`{}`),
		RenderedHash: "jkl",
		Applied:      true,
		AppliedHash:  "jkl",
	}, nil).Once()
	h.do(env, http.MethodPut, "/api/v1/nodes/"+node1IDStr+"/config", map[string]any{
		"config_mode":     "template",
		"config_template": `{"log":{"loglevel":"info"}}`,
		"apply":           true,
	}, sess, http.StatusOK)

	nc.EXPECT().ResetNodeConfig(mock.Anything, node1.ID, true).Return(&clustersync.NodeConfigApplyResult{
		Node:         storedN1,
		CoreType:     core.CoreTypeXray,
		ConfigMode:   core.ConfigModeManaged,
		CoreConfig:   json.RawMessage(`{}`),
		RenderedHash: "mno",
		Applied:      true,
		AppliedHash:  "mno",
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node1IDStr+"/config/reset", map[string]any{
		"apply": true,
	}, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/core/switch
	switchedNode := store.Node{
		ID:                 node2.ID,
		Name:               node2.Name,
		AgentAddr:          node2.AgentAddr,
		CoreType:           core.CoreTypeNone,
		CoreConfigJSON:     "{}",
		ConfigMode:         core.ConfigModeManaged,
		RealityMode:        topology.RealityModeSelfSteal,
		ClientTransport:    topology.ClientTransportXHTTP,
		TransitTransport:   topology.TransitTransportXHTTP,
		InstalledCoresJSON: `[{"type":"xray","available":true,"version":"25.5.1"}]`,
		Enabled:            true,
		CreatedAt:          time.Now().UTC(),
		UpdatedAt:          time.Now().UTC(),
	}
	nc.EXPECT().SwitchNodeCore(mock.Anything, node2.ID, core.CoreTypeNone).Return(&clustersync.CoreSwitchResult{
		Node:             &switchedNode,
		NodeID:           node2.ID,
		PreviousCoreType: core.CoreTypeXray,
		CoreType:         core.CoreTypeNone,
		StoppedPrevious:  true,
		Active:           false,
		InstalledCores: []proto.InstalledCoreInfo{
			{Type: proto.CoreTypeXray, Available: true, Version: "25.5.1"},
		},
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node2IDStr+"/core/switch", map[string]any{
		"core_type": "none",
	}, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/core/install & GET /api/v1/nodes/{id}/core/install/status
	contractSHA := strings.Repeat("a", 64)
	nc.EXPECT().InstallNodeCore(mock.Anything, node2.ID, mock.AnythingOfType("sync.CoreInstallRequest")).Return(&clustersync.CoreInstallResult{
		JobID:    "inst-contract-01",
		CoreType: proto.CoreTypeXray,
		Version:  "v25.5.1",
		State:    proto.CoreInstallStateDownloading,
		Delivery: clustersync.CoreInstallDeliveryDirect,
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node2IDStr+"/core/install", map[string]any{
		"core_type": "xray",
		"version":   "v25.5.1",
		"sha256":    contractSHA,
		"delivery":  "direct",
		"reinstall": false,
	}, sess, http.StatusAccepted)

	nc.EXPECT().GetNodeCoreInstallStatus(mock.Anything, node2.ID).Return(&proto.InstallCoreStatusResponse{
		JobID:           "inst-contract-01",
		CoreType:        proto.CoreTypeXray,
		State:           proto.CoreInstallStateSucceeded,
		Version:         "v25.5.1",
		PreviousVersion: "v25.4.0",
		Reinstall:       false,
		ProgressPct:     100,
		StartedAt:       "2026-12-04T12:00:00Z",
		FinishedAt:      "2026-12-04T12:00:12Z",
	}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node2IDStr+"/core/install/status", nil, sess, http.StatusOK)

	// GET /api/v1/nodes/{id}/core/releases
	nc.EXPECT().ListNodeCoreReleases(mock.Anything, node2.ID, proto.CoreTypeSingbox, false, false).Return(&clustersync.CoreReleaseCatalog{
		CoreType:  proto.CoreTypeSingbox,
		Arch:      "amd64",
		Repo:      "SagerNet/sing-box",
		FetchedAt: "2026-12-18T12:00:00Z",
		Items: []clustersync.CoreReleaseItem{{
			Version:     "1.12.2",
			Tag:         "v1.12.2",
			PublishedAt: "2026-12-10T10:00:00Z",
			Latest:      true,
			AssetName:   "sing-box-1.12.2-linux-amd64.tar.gz",
			SHA256:      contractSHA,
			DownloadURL: "https://github.com/SagerNet/sing-box/releases/download/v1.12.2/sing-box-1.12.2-linux-amd64.tar.gz",
			SizeBytes:   14_820_352,
		}},
	}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node2IDStr+"/core/releases?core_type=singbox", nil, sess, http.StatusOK)

	// POST /api/v1/nodes/{id}/sync & /restart
	nc.EXPECT().SyncNode(mock.Anything, node2.ID).Return("sha256:contract123", nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node2IDStr+"/sync", nil, sess, http.StatusOK)

	nc.EXPECT().RestartNode(mock.Anything, node2.ID).Return("25.1.1", nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node2IDStr+"/restart", nil, sess, http.StatusOK)

	// GET /api/v1/cluster/pending & POST /api/v1/cluster/apply
	nc.EXPECT().GetClusterPendingChanges(mock.Anything).Return(&clustersync.ClusterPendingChanges{
		HasPending:      true,
		PendingCount:    1,
		DisruptiveCount: 1,
		Nodes: []clustersync.PendingNodeChange{
			{
				NodeID:      node2.ID,
				NodeName:    node2.Name,
				CoreType:    core.CoreTypeXray,
				RestartMode: clustersync.RestartModeRestart,
				Disruptive:  true,
				Reason:      clustersync.PendingReasonConfigChanged,
			},
		},
	}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/cluster/pending", nil, sess, http.StatusOK)

	nc.EXPECT().ApplyClusterChanges(mock.Anything).Return(&clustersync.ClusterApplyResult{
		AppliedNodes: []int64{node2.ID},
		AppliedCount: 1,
		Pending: &clustersync.ClusterPendingChanges{
			HasPending: false,
			Nodes:      []clustersync.PendingNodeChange{},
		},
	}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/cluster/apply", nil, sess, http.StatusOK)

	// GET /api/v1/nodes/{id}/tls-certs & POST /api/v1/nodes/{id}/tls-certs/{certId}/renew
	certNow := time.Now().UTC().Truncate(time.Second)
	certExp := certNow.Add(90 * 24 * time.Hour)
	sampleCert := store.NodeTLSCert{
		ID:                42,
		NodeID:            node2.ID,
		Domain:            "edge.example.com",
		ChallengeType:     store.NodeTLSChallengeDNS01,
		Status:            store.NodeTLSCertStatusValid,
		CertPEM:           "CERT",
		KeyPEMEnc:         []byte("enc"),
		NotBefore:         &certNow,
		NotAfter:          &certExp,
		Issuer:            "Let's Encrypt",
		FingerprintSHA256: strings.Repeat("a", 64),
		LastRenewedAt:     &certNow,
		CreatedAt:         certNow,
		UpdatedAt:         certNow,
	}
	tlsSvc.EXPECT().ListNodeCerts(mock.Anything, node2.ID).Return([]store.NodeTLSCert{sampleCert}, nil).Once()
	h.do(env, http.MethodGet, "/api/v1/nodes/"+node2IDStr+"/tls-certs", nil, sess, http.StatusOK)

	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node2.ID, int64(42)).Return(&sampleCert, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/nodes/"+node2IDStr+"/tls-certs/42/renew", nil, sess, http.StatusOK)

	// DELETE /api/v1/nodes/{id}
	h.do(env, http.MethodDelete, "/api/v1/nodes/"+node2IDStr, nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/nodes/"+node1IDStr, nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(dnsProv.ID, 10), nil, sess, http.StatusOK)
}

func testOpenAPIUsersAndSubscriptions(t *testing.T, h *contractHarness) {
	t.Helper()
	tracker := NewConnectedIPTracker()
	env := newTestEnv(t, func(c *Config) {
		c.ConnectedIPs = tracker
	})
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
			"note":                   "initial device",
		},
	}, sess, http.StatusCreated)
	var user UserDetailDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &user))
	uidStr := strconv.FormatInt(user.ID, 10)
	require.Len(t, user.Subscriptions, 1)

	tracker.UpdateFromSnapshots([]metrics.NodeSnapshot{
		{
			NodeID:    1,
			Reachable: true,
			XrayUp:    true,
			Timestamp: 1710001050,
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: user.Subscriptions[0].XrayEmail, IP: "198.51.100.72", LastSeen: 1710001050},
				{Username: user.Subscriptions[0].XrayEmail, IP: "203.0.113.44", LastSeen: 1710001000},
			},
		},
	}, 1710001050)

	// GET /api/v1/users (legacy search alias + q/limit/offset pagination)
	h.do(env, http.MethodGet, "/api/v1/users?status=active&search=contract", nil, sess, http.StatusOK)
	usersPageRec := h.do(env, http.MethodGet, "/api/v1/users?status=active&q=contract&limit=10&offset=0", nil, sess, http.StatusOK)
	var usersPage struct {
		Items []UserDTO `json:"items"`
		Total int       `json:"total"`
	}
	require.NoError(t, json.Unmarshal(usersPageRec.Body.Bytes(), &usersPage))
	assert.Equal(t, 1, usersPage.Total)
	assert.Len(t, usersPage.Items, 1)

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
		"note":                   "second device",
	}, sess, http.StatusCreated)
	var subDTO SubscriptionDTO
	require.NoError(t, json.Unmarshal(createSubRec.Body.Bytes(), &subDTO))
	sidStr := strconv.FormatInt(subDTO.ID, 10)

	// GET /api/v1/subscriptions
	subsPageRec := h.do(env, http.MethodGet, "/api/v1/subscriptions?user_id="+uidStr+"&status=active&q=laptop&limit=10&offset=0", nil, sess, http.StatusOK)
	var subsPage struct {
		Items []SubscriptionDTO `json:"items"`
		Total int               `json:"total"`
	}
	require.NoError(t, json.Unmarshal(subsPageRec.Body.Bytes(), &subsPage))
	assert.Equal(t, 1, subsPage.Total)
	assert.Len(t, subsPage.Items, 1)

	// GET /api/v1/subscriptions/{id}
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr, nil, sess, http.StatusOK)

	// PATCH /api/v1/subscriptions/{id} (including normalizing empty name -> "default")
	patchSubRec := h.do(env, http.MethodPatch, "/api/v1/subscriptions/"+sidStr, map[string]any{
		"name":          "",
		"expire_at":     nil,
		"reset_traffic": true,
		"note":          "updated device",
	}, sess, http.StatusOK)
	var patchedSub SubscriptionDTO
	require.NoError(t, json.Unmarshal(patchSubRec.Body.Bytes(), &patchedSub))
	assert.Equal(t, "default", patchedSub.Name)

	// Empty subscription name normalizes to "default" on initial_subscription and POST /api/v1/subscriptions.
	emptyInitUserRec := h.do(env, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "contract-empty-init",
		"initial_subscription": map[string]any{
			"name": "",
		},
	}, sess, http.StatusCreated)
	var emptyInitUser UserDetailDTO
	require.NoError(t, json.Unmarshal(emptyInitUserRec.Body.Bytes(), &emptyInitUser))
	require.Len(t, emptyInitUser.Subscriptions, 1)
	assert.Equal(t, "default", emptyInitUser.Subscriptions[0].Name)
	h.do(env, http.MethodDelete, "/api/v1/users/"+strconv.FormatInt(emptyInitUser.ID, 10), nil, sess, http.StatusOK)

	emptySubUserRec := h.do(env, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "contract-empty-sub",
	}, sess, http.StatusCreated)
	var emptySubUser UserDetailDTO
	require.NoError(t, json.Unmarshal(emptySubUserRec.Body.Bytes(), &emptySubUser))
	emptySubRec := h.do(env, http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"user_id": emptySubUser.ID,
		"name":    "",
	}, sess, http.StatusCreated)
	var emptySub SubscriptionDTO
	require.NoError(t, json.Unmarshal(emptySubRec.Body.Bytes(), &emptySub))
	assert.Equal(t, "default", emptySub.Name)
	h.do(env, http.MethodDelete, "/api/v1/users/"+strconv.FormatInt(emptySubUser.ID, 10), nil, sess, http.StatusOK)

	// POST /api/v1/subscriptions/{id}/rotate-token (link-only + default full credential rotation)
	h.do(env, http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", map[string]any{
		"rotate_credentials": false,
	}, sess, http.StatusOK)
	h.do(env, http.MethodPost, "/api/v1/subscriptions/"+sidStr+"/rotate-token", nil, sess, http.StatusOK)

	// GET /api/v1/subscriptions/{id}/subscription
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr+"/subscription", nil, sess, http.StatusOK)

	// Access groups CRUD (GET/POST /api/v1/access-groups, GET/PATCH/DELETE /api/v1/access-groups/{id})
	agRec := h.do(env, http.MethodPost, "/api/v1/access-groups", map[string]any{
		"name":                        "contract-squad",
		"description":                 "Contract test squad",
		"default_traffic_limit_bytes": int64(10 << 30),
		"default_reset_strategy":      "month",
		"chain_ids":                   []int64{},
	}, sess, http.StatusCreated)
	var agDTO AccessGroupDTO
	require.NoError(t, json.Unmarshal(agRec.Body.Bytes(), &agDTO))
	agIDStr := strconv.FormatInt(agDTO.ID, 10)
	h.do(env, http.MethodGet, "/api/v1/access-groups", nil, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/access-groups/"+agIDStr, nil, sess, http.StatusOK)
	h.do(env, http.MethodPatch, "/api/v1/access-groups/"+agIDStr, map[string]any{"description": "Updated"}, sess, http.StatusOK)

	// POST /api/v1/subscriptions/bulk
	h.do(env, http.MethodPost, "/api/v1/subscriptions/bulk", map[string]any{
		"subscription_ids": []int64{subDTO.ID},
		"action":           "assign_access_group",
		"access_group_id":  agDTO.ID,
	}, sess, http.StatusOK)
	h.do(env, http.MethodPost, "/api/v1/subscriptions/bulk", map[string]any{
		"subscription_ids": []int64{subDTO.ID},
		"action":           "assign_access_group",
		"access_group_id":  nil,
	}, sess, http.StatusOK)

	// GET/DELETE /api/v1/subscriptions/{id}/devices
	subForDev, err := env.st.GetSubscriptionByID(context.Background(), subDTO.ID)
	require.NoError(t, err)
	fakeHash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	devRes, err := env.st.CheckAndRecordSubscriptionDevice(context.Background(), subForDev.SubToken, fakeHash, fakeHash[:8], "Test", "Happ/1.0", env.currentTime())
	require.NoError(t, err)
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr+"/devices", nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/subscriptions/"+sidStr+"/devices/"+strconv.FormatInt(devRes.Device.ID, 10), nil, sess, http.StatusOK)

	// GET /api/v1/subscriptions/{id}/ip-history and /api/v1/users/{id}/ip-history
	_, err = env.st.RecordSubscriptionIPObservations(context.Background(), []store.SubscriptionIPObservation{
		{
			XrayEmail:  subForDev.XrayEmail,
			IP:         "198.51.100.72",
			NodeID:     0,
			ObservedAt: env.currentTime(),
		},
	})
	require.NoError(t, err)
	h.do(env, http.MethodGet, "/api/v1/subscriptions/"+sidStr+"/ip-history?limit=10&offset=0", nil, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/users/"+uidStr+"/ip-history?limit=10&offset=0", nil, sess, http.StatusOK)

	// DELETE /api/v1/access-groups/{id}
	h.do(env, http.MethodDelete, "/api/v1/access-groups/"+agIDStr, nil, sess, http.StatusOK)

	// GET /api/v1/search
	h.do(env, http.MethodGet, "/api/v1/search?q=contract&limit=5", nil, sess, http.StatusOK)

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
		Name:       "metrics-node",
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
	rulesRec := h.do(env, http.MethodGet, "/api/v1/alerts/rules", nil, sess, http.StatusOK)
	var rulesList struct {
		Items []AlertRuleDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rulesRec.Body.Bytes(), &rulesList))
	var builtinRuleID int64
	for _, r := range rulesList.Items {
		if r.IsBuiltin {
			builtinRuleID = r.ID
			break
		}
	}
	require.Positive(t, builtinRuleID, "expected at least one seeded built-in alert rule")

	// DELETE /api/v1/alerts/rules/{id} on built-in rule -> 409 Conflict
	h.do(env, http.MethodDelete, "/api/v1/alerts/rules/"+strconv.FormatInt(builtinRuleID, 10), nil, sess, http.StatusConflict)

	// PATCH /api/v1/alerts/rules/{id}
	h.do(env, http.MethodPatch, "/api/v1/alerts/rules/"+ruleIDStr, map[string]any{
		"threshold":   90.0,
		"severity":    "critical",
		"muted_until": nil,
	}, sess, http.StatusOK)

	// POST /api/v1/alerts/mutes
	muteRec := h.do(env, http.MethodPost, "/api/v1/alerts/mutes", map[string]any{
		"rule_id": rule.ID,
		"node_id": node.ID,
		"preset":  "1h",
		"reason":  "contract check mute",
	}, sess, http.StatusCreated)
	var createdMute AlertMuteDTO
	require.NoError(t, json.Unmarshal(muteRec.Body.Bytes(), &createdMute))

	// GET /api/v1/alerts/mutes
	h.do(env, http.MethodGet, "/api/v1/alerts/mutes", nil, sess, http.StatusOK)

	// DELETE /api/v1/alerts/mutes/{id}
	h.do(env, http.MethodDelete, "/api/v1/alerts/mutes/"+strconv.FormatInt(createdMute.ID, 10), nil, sess, http.StatusOK)

	// Seed alert event and GET /api/v1/alerts/events?source=rule
	require.NoError(t, env.st.CreateAlertEvent(ctx, &store.AlertEvent{
		RuleID:  rule.ID,
		NodeID:  &node.ID,
		State:   "firing",
		Value:   93.4,
		Message: "cpu_pct 93.40 >= 90.00",
	}))
	h.do(env, http.MethodGet, "/api/v1/alerts/events?source=rule&state=firing&limit=20", nil, sess, http.StatusOK)

	// GET /api/v1/alerts/webhook/security/status (disabled) & POST (503)
	h.do(env, http.MethodGet, "/api/v1/alerts/webhook/security/status", nil, sess, http.StatusOK)
	h.doWithHeaders(env, http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"host":       "metrics-node",
	}, nil, map[string]string{
		"Authorization":  "Bearer contract-disabled-token",
		"Origin":         "",
		"Sec-Fetch-Site": "",
	}, http.StatusServiceUnavailable)

	// Enabled security webhook env: status -> 200, invalid auth -> 401, valid auth -> 202, events?source=webhook -> 200
	const webhookSecret = "contract-webhook-secret-token-value"
	mockNotifier := NewMockAlertNotifier(t)
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.MatchedBy(func(ev metrics.AlertEvent) bool {
		return ev.RuleID == 0 && ev.RuleName == "security:ssh_login" && ev.State == metrics.AlertStateResolved
	})).Return(nil).Once()

	whCfg := config.SecurityWebhookConfig{
		Enabled:         true,
		RateLimitPerMin: 30,
	}
	whCfg.SetSecret(webhookSecret)
	whEnv := newTestEnv(t, func(cfg *Config) {
		cfg.AlertNotifier = mockNotifier
		cfg.SecurityWebhook = whCfg
	})
	whSess := whEnv.fastLogin(t)
	whNode := &store.Node{
		Name:       "wh-node",
		AgentAddr:  "10.250.0.21:9223",
		PublicIPv4: "198.51.100.21",
		Enabled:    true,
	}
	require.NoError(t, whEnv.st.CreateNode(ctx, whNode))

	h.do(whEnv, http.MethodGet, "/api/v1/alerts/webhook/security/status", nil, whSess, http.StatusOK)
	h.doWithHeaders(whEnv, http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"node":       "wh-node",
	}, nil, map[string]string{
		"Authorization":  "Bearer wrong-secret",
		"Origin":         "",
		"Sec-Fetch-Site": "",
	}, http.StatusUnauthorized)

	h.doWithHeaders(whEnv, http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"host":       "wh-node.example.com",
		"node":       "wh-node",
		"username":   "ops",
		"remote_ip":  "198.51.100.42",
		"severity":   "warning",
		"message":    "SSH login accepted for ops from 198.51.100.42",
		"meta":       map[string]string{"service": "sshd"},
	}, nil, map[string]string{
		"Authorization":  "Bearer " + webhookSecret,
		"Origin":         "",
		"Sec-Fetch-Site": "",
	}, http.StatusAccepted)

	whEventsRec := h.do(whEnv, http.MethodGet, "/api/v1/alerts/events?source=webhook&limit=20", nil, whSess, http.StatusOK)
	var whEventsResp struct {
		Items []AlertEventDTO `json:"items"`
	}
	require.NoError(t, json.Unmarshal(whEventsRec.Body.Bytes(), &whEventsResp))
	require.Len(t, whEventsResp.Items, 1)
	assert.Nil(t, whEventsResp.Items[0].RuleID)
	assert.Equal(t, store.AlertSourceWebhook, whEventsResp.Items[0].Source)
	assert.Equal(t, "198.51.100.42", whEventsResp.Items[0].Meta["remote_ip"])

	// GET /api/v1/events/stream (401 unauthenticated, 200 SSE stream, 429 cap exceeded)
	h.do(env, http.MethodGet, "/api/v1/events/stream", nil, nil, http.StatusUnauthorized)
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer sseCancel()
	sseRec := h.doWithContext(sseCtx, env, http.MethodGet, "/api/v1/events/stream", nil, sess, map[string]string{
		"Accept": "text/event-stream",
	}, http.StatusOK)
	assert.True(t, strings.HasPrefix(sseRec.Header().Get("Content-Type"), "text/event-stream"))
	assert.Equal(t, "no-cache", sseRec.Header().Get("Cache-Control"))
	assert.Equal(t, "no", sseRec.Header().Get("X-Accel-Buffering"))
	assert.Contains(t, sseRec.Body.String(), "retry: 3000")
	assert.Contains(t, sseRec.Body.String(), ": connected")

	capHub := NewSSEHub(SSEHubConfig{MaxClients: 1})
	heldClient, subErr := capHub.Subscribe()
	require.NoError(t, subErr)
	defer capHub.Unsubscribe(heldClient)
	capEnv := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = capHub
	})
	capSess := capEnv.fastLogin(t)
	capRec := h.do(capEnv, http.MethodGet, "/api/v1/events/stream", nil, capSess, http.StatusTooManyRequests)
	assert.NotEmpty(t, capRec.Header().Get("Retry-After"))

	// DELETE /api/v1/alerts/rules/{id}
	h.do(env, http.MethodDelete, "/api/v1/alerts/rules/"+ruleIDStr, nil, sess, http.StatusOK)
}

func testOpenAPIDNSProvidersAndIPChecks(t *testing.T, h *contractHarness) {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"tok","status":"active"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/zones":
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[{"id":"zone-contract-001","name":"example.com","status":"active"}]}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/zones/"):
			zoneID := strings.TrimPrefix(r.URL.Path, "/zones/")
			_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":{"id":"` + zoneID + `","name":"example.com","status":"active"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	reg := ipmgmt.NewRegistry()
	mockIP := NewMockIPService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.IP = mockIP
		cfg.ProviderCatalog = reg
		cfg.ProviderResolver = testHTTPProviderResolver{
			cipher:  cfg.Cipher,
			catalog: reg,
			baseURL: ts.URL,
			client:  ts.Client(),
		}
	})
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)
	ctx := context.Background()

	// GET /api/v1/providers/catalog
	catRec := h.do(env, http.MethodGet, "/api/v1/providers/catalog", nil, sess, http.StatusOK)
	var catResp ListEnvelope[ProviderDescriptorDTO]
	require.NoError(t, json.Unmarshal(catRec.Body.Bytes(), &catResp))
	require.Len(t, catResp.Items, 1)
	assert.Equal(t, "cloudflare", catResp.Items[0].Kind)
	assert.True(t, catResp.Items[0].Capabilities.CanManageDNS)
	assert.True(t, catResp.Items[0].Capabilities.CanManageTXT)

	h.do(env, http.MethodGet, "/api/v1/providers/catalog?category=dns", nil, sess, http.StatusOK)

	// POST /api/v1/providers (Cloudflare DNS)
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
	assert.Equal(t, "cloudflare", prov.Kind)
	assert.Equal(t, "dns", prov.Category)
	exerciseOpenAPIProviderEditTestAndZones(t, h, env, sess, prov)

	// GET /api/v1/providers
	h.do(env, http.MethodGet, "/api/v1/providers?category=dns", nil, sess, http.StatusOK)

	node := &store.Node{
		Name:       "ip-node-1",
		AgentAddr:  "10.250.0.30:9223",
		PublicIPv4: "198.51.100.30",
		Enabled:    true,
	}
	require.NoError(t, env.st.CreateNode(ctx, node))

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

	// DELETE /api/v1/providers/{id}
	h.do(env, http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(prov.ID, 10), nil, sess, http.StatusOK)
}

func exerciseOpenAPIProviderEditTestAndZones(
	t *testing.T,
	h *contractHarness,
	env *testEnv,
	sess *clientSession,
	prov ProviderDTO,
) {
	t.Helper()

	idStr := strconv.FormatInt(prov.ID, 10)
	candSecret := "example-cf-candidate-token"

	// POST /api/v1/providers/test (new candidate config)
	testNewRec := h.do(env, http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": candSecret,
			"zone_id":   "zone-contract-001",
		},
	}, sess, http.StatusOK)
	var testNewResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(testNewRec.Body.Bytes(), &testNewResp))
	assert.True(t, testNewResp.OK)
	assertNoSecretLeak(t, "POST /providers/test new", testNewRec.Body.String(), candSecret)

	// POST /api/v1/providers/test (editing existing provider while preserving stored secret)
	testEditRec := h.do(env, http.MethodPost, "/api/v1/providers/test", map[string]any{
		"kind":        "cloudflare",
		"provider_id": prov.ID,
		"config": map[string]string{
			"zone_id": "zone-contract-002",
		},
	}, sess, http.StatusOK)
	var testEditResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(testEditRec.Body.Bytes(), &testEditResp))
	assert.True(t, testEditResp.OK)
	assertNoSecretLeak(t, "POST /providers/test edit", testEditRec.Body.String(), "example-contract-token")

	// PATCH /api/v1/providers/{id} (rename + update non-secret field while keeping secret)
	patchRec := h.do(env, http.MethodPatch, "/api/v1/providers/"+idStr, map[string]any{
		"name": "contract-cf-edited",
		"config": map[string]string{
			"zone_id": "zone-contract-002",
		},
	}, sess, http.StatusOK)
	var patched ProviderDTO
	require.NoError(t, json.Unmarshal(patchRec.Body.Bytes(), &patched))
	assert.Equal(t, "contract-cf-edited", patched.Name)
	assert.Equal(t, map[string]string{"zone_id": "zone-contract-002"}, patched.PublicConfig)
	assert.Contains(t, patched.ConfiguredKeys, "api_token")
	assertNoSecretLeak(t, "PATCH /providers/{id}", patchRec.Body.String(), "example-contract-token")

	// POST /api/v1/providers/{id}/test
	testSavedRec := h.do(env, http.MethodPost, "/api/v1/providers/"+idStr+"/test", nil, sess, http.StatusOK)
	var testSavedResp ProviderTestResponse
	require.NoError(t, json.Unmarshal(testSavedRec.Body.Bytes(), &testSavedResp))
	assert.True(t, testSavedResp.OK)
	assertNoSecretLeak(t, "POST /providers/{id}/test", testSavedRec.Body.String(), "example-contract-token")

	// POST /api/v1/providers (omitted name -> sequential auto-generated name)
	autoNameRec := h.do(env, http.MethodPost, "/api/v1/providers", map[string]any{
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": candSecret,
			"zone_id":   "zone-contract-001",
		},
	}, sess, http.StatusCreated)
	var autoProv ProviderDTO
	require.NoError(t, json.Unmarshal(autoNameRec.Body.Bytes(), &autoProv))
	assert.Equal(t, "cloudflare-1", autoProv.Name)
	h.do(env, http.MethodDelete, "/api/v1/providers/"+strconv.FormatInt(autoProv.ID, 10), nil, sess, http.StatusOK)

	// POST /api/v1/providers/zones (Cloudflare returns 200 with zones; unknown kind validates 400 error contract)
	zonesRec := h.do(env, http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind": "cloudflare",
		"config": map[string]string{
			"api_token": candSecret,
		},
	}, sess, http.StatusOK)
	var zonesResp ProviderZonesResponse
	require.NoError(t, json.Unmarshal(zonesRec.Body.Bytes(), &zonesResp))
	require.Len(t, zonesResp.Items, 1)
	assert.Equal(t, "example.com", zonesResp.Items[0].Name)

	h.do(env, http.MethodPost, "/api/v1/providers/zones", map[string]any{
		"kind": "unknown-kind",
		"config": map[string]string{
			"api_token": candSecret,
		},
	}, sess, http.StatusBadRequest)
}

func testOpenAPIAdminsAndSettings(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// GET /api/v1/admins
	admRec := h.do(env, http.MethodGet, "/api/v1/admins", nil, sess, http.StatusOK)
	var admList ListEnvelope[AdminDTO]
	require.NoError(t, json.Unmarshal(admRec.Body.Bytes(), &admList))
	require.NotEmpty(t, admList.Items)

	// Step-up once for admin CRUD operations.
	env.fastStepUp(t, sess)

	// DELETE /api/v1/admins/{selfID} returns 409 conflict on self-deletion.
	h.do(env, http.MethodDelete, "/api/v1/admins/"+strconv.FormatInt(admList.Items[0].ID, 10), nil, sess, http.StatusConflict)

	// POST /api/v1/admins
	tok1, err := crypto.RandomToken(12)
	require.NoError(t, err)
	tok2, err := crypto.RandomToken(12)
	require.NoError(t, err)
	createAdmRec := h.do(env, http.MethodPost, "/api/v1/admins", map[string]any{
		"username": "contract-operator",
		"password": "Op!" + tok1,
		"role":     auth.RoleOperator,
	}, sess, http.StatusCreated)
	var createdAdm AdminDTO
	require.NoError(t, json.Unmarshal(createAdmRec.Body.Bytes(), &createdAdm))
	assert.Equal(t, auth.RoleOperator, createdAdm.Role)
	aidStr := strconv.FormatInt(createdAdm.ID, 10)

	// PATCH /api/v1/admins/{id} (role change + last-owner guard)
	patchRoleRec := h.do(env, http.MethodPatch, "/api/v1/admins/"+aidStr, map[string]any{
		"role": auth.RoleViewer,
	}, sess, http.StatusOK)
	var patchedAdm AdminDTO
	require.NoError(t, json.Unmarshal(patchRoleRec.Body.Bytes(), &patchedAdm))
	assert.Equal(t, auth.RoleViewer, patchedAdm.Role)
	h.do(env, http.MethodPatch, "/api/v1/admins/"+strconv.FormatInt(admList.Items[0].ID, 10), map[string]any{
		"role": auth.RoleOperator,
	}, sess, http.StatusConflict)

	// POST /api/v1/admins/{id}/reset-password
	h.do(env, http.MethodPost, "/api/v1/admins/"+aidStr+"/reset-password", map[string]any{
		"new_password":     "Reset!" + tok2,
		"current_password": env.adminPwd,
	}, sess, http.StatusOK)

	// DELETE /api/v1/admins/{id}
	h.do(env, http.MethodDelete, "/api/v1/admins/"+aidStr, nil, sess, http.StatusOK)

	// GET/PUT /api/v1/settings
	h.do(env, http.MethodGet, "/api/v1/settings", nil, sess, http.StatusOK)
	h.do(env, http.MethodPut, "/api/v1/settings", map[string]any{
		"default_fingerprint": "chrome",
		"xhttp_path":          "/edge",
	}, sess, http.StatusOK)

	// GET/PUT /api/v1/settings/general
	h.do(env, http.MethodGet, "/api/v1/settings/general", nil, sess, http.StatusOK)
	h.do(env, http.MethodPut, "/api/v1/settings/general", map[string]any{
		"profile_title":        "Waygate Contract",
		"profile_update_hours": 24,
		"sub_base_url":         "https://vpn.example.com",
		"sub_mirror_urls":      []string{"https://sub-ru.example.com"},
		"sub_prefix":           "/connect",
	}, sess, http.StatusOK)

	// GET/PUT /api/v1/settings/mirrors
	h.do(env, http.MethodGet, "/api/v1/settings/mirrors", nil, sess, http.StatusOK)
	h.do(env, http.MethodPut, "/api/v1/settings/mirrors", map[string]any{
		"zones":                 []any{},
		"subdomain_strategy":    "word_pair",
		"subdomain_prefix":      "",
		"default_tls_mode":      "auto",
		"default_acme_provider": "letsencrypt",
		"default_acme_email":    "ops@example.com",
		"default_auto_dns":      true,
		"default_dns_proxied":   false,
	}, sess, http.StatusOK)

	// GET/PUT /api/v1/settings/telegram
	env.fastStepUp(t, sess)
	h.do(env, http.MethodGet, "/api/v1/settings/telegram", nil, sess, http.StatusOK)
	tgTok, err := crypto.RandomToken(16)
	require.NoError(t, err)
	h.do(env, http.MethodPut, "/api/v1/settings/telegram", map[string]any{
		"enabled":          true,
		"bot_token":        "123456:" + tgTok,
		"allowed_chat_ids": []int64{10001},
		"allowed_user_ids": []int64{5001},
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
	h.do(env, http.MethodPut, "/api/v1/settings/subscription-page", map[string]any{
		"title": "Bad\nTitle",
	}, sess, http.StatusBadRequest)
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
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Notify = mockNotify
	})
	sess := env.fastLogin(t)

	mockNotify.EXPECT().SendTestNotification(mock.Anything).Return(2, nil).Once()
	notifyRec := h.do(env, http.MethodPost, "/api/v1/notify/test", map[string]any{}, sess, http.StatusOK)
	var notifyResp NotifyTestResponse
	require.NoError(t, json.Unmarshal(notifyRec.Body.Bytes(), &notifyResp))
	assert.True(t, notifyResp.OK)
	assert.Equal(t, 2, notifyResp.SentTo)

	// 3. GET /api/v1/system/database -> 200 PostgreSQL status & pool stats
	dbRec := h.do(env, http.MethodGet, "/api/v1/system/database", nil, sess, http.StatusOK)
	var dbResp SystemDatabaseResponse
	require.NoError(t, json.Unmarshal(dbRec.Body.Bytes(), &dbResp))
	assert.Equal(t, "postgresql", dbResp.Engine)
	assert.Equal(t, "ok", dbResp.Status)
	assert.NotEmpty(t, dbResp.ServerVersion)
	assert.GreaterOrEqual(t, dbResp.SchemaVersion, 1)

	// 3b. GET /api/v1/system/proxy-check & GET /api/v1/system/encryption-health
	h.do(env, http.MethodGet, "/api/v1/system/proxy-check", nil, sess, http.StatusOK)
	h.do(env, http.MethodGet, "/api/v1/system/encryption-health", nil, sess, http.StatusOK)

	// 3c. POST/GET/DELETE /api/v1/api-tokens (owner-only, step-up on create)
	env.fastStepUp(t, sess)
	patCreateRec := h.do(env, http.MethodPost, "/api/v1/api-tokens", map[string]any{
		"name":   "contract-pat",
		"scopes": []string{"read:nodes", "read:metrics"},
	}, sess, http.StatusCreated)
	var patCreated CreateAPITokenResponse
	require.NoError(t, json.Unmarshal(patCreateRec.Body.Bytes(), &patCreated))
	require.True(t, strings.HasPrefix(patCreated.Token, "wg_pat_"))
	h.do(env, http.MethodGet, "/api/v1/api-tokens", nil, sess, http.StatusOK)
	h.do(env, http.MethodDelete, "/api/v1/api-tokens/"+strconv.FormatInt(patCreated.APIToken.ID, 10), nil, sess, http.StatusOK)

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

func testOpenAPIRoutingProfiles(t *testing.T, h *contractHarness) {
	t.Helper()
	env := newTestEnv(t)
	sess := env.fastLogin(t)

	// Create an Xray node so node routing-profile bindings can be exercised.
	nodeRec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "contract-rp-xray",
		"agent_addr":  "10.250.0.61:9223",
		"public_ipv4": "198.51.100.61",
		"core_type":   "xray",
		"enabled":     true,
	}, sess, http.StatusCreated)
	var node NodeDTO
	require.NoError(t, json.Unmarshal(nodeRec.Body.Bytes(), &node))

	// POST /api/v1/routing-profiles
	createRec := h.do(env, http.MethodPost, "/api/v1/routing-profiles", map[string]any{
		"name":        "contract-rp-ads",
		"core_type":   "xray",
		"description": "contract profile",
		"enabled":     true,
		"rules": []map[string]any{
			{"name": "block-ads", "action": "block", "domains": []string{"geosite:category-ads"}},
		},
	}, sess, http.StatusCreated)
	var created RoutingProfileDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	require.Positive(t, created.ID)

	// GET /api/v1/routing-profiles
	h.do(env, http.MethodGet, "/api/v1/routing-profiles", nil, sess, http.StatusOK)

	// GET /api/v1/routing-profiles/{id}
	profilePath := "/api/v1/routing-profiles/" + strconv.FormatInt(created.ID, 10)
	h.do(env, http.MethodGet, profilePath, nil, sess, http.StatusOK)

	// PATCH /api/v1/routing-profiles/{id}
	h.do(env, http.MethodPatch, profilePath, map[string]any{
		"description": "updated contract profile",
	}, sess, http.StatusOK)

	// PUT /api/v1/nodes/{id}/routing-profiles
	nodeBindingsPath := "/api/v1/nodes/" + strconv.FormatInt(node.ID, 10) + "/routing-profiles"
	h.do(env, http.MethodPut, nodeBindingsPath, map[string]any{
		"bindings": []map[string]any{{"profile_id": created.ID, "priority": 10}},
	}, sess, http.StatusOK)

	// GET /api/v1/nodes/{id}/routing-profiles
	h.do(env, http.MethodGet, nodeBindingsPath, nil, sess, http.StatusOK)

	// Unbind before deleting.
	h.do(env, http.MethodPut, nodeBindingsPath, map[string]any{
		"bindings": []map[string]any{},
	}, sess, http.StatusOK)

	// DELETE /api/v1/routing-profiles/{id}
	h.do(env, http.MethodDelete, profilePath, nil, sess, http.StatusNoContent)
}

func testOpenAPIGatewaysAndChains(t *testing.T, h *contractHarness) {
	t.Helper()
	mockGW := NewMockGatewayService(t)
	mockChains := NewMockChainService(t)
	mockNC := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Gateways = mockGW
		cfg.Chains = mockChains
		cfg.Nodes = mockNC
	})
	sess := env.fastLogin(t)
	ctx := context.Background()

	// Create two universal nodes (omitting role so default "node" is tested, plus publish_ipv6/wg_ip/behind_sni_mux).
	n1Rec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":           "contract-u-1",
		"agent_addr":     "10.250.0.41:9223",
		"public_ipv4":    "198.51.100.41",
		"public_ipv6":    "2001:db8::41",
		"publish_ipv6":   true,
		"wg_ip":          "10.250.0.41",
		"behind_sni_mux": false,
		"enabled":        true,
	}, sess, http.StatusCreated)
	var n1 NodeDTO
	require.NoError(t, json.Unmarshal(n1Rec.Body.Bytes(), &n1))

	n2Rec := h.do(env, http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":        "contract-u-2",
		"agent_addr":  "10.250.0.42:9223",
		"public_ipv4": "203.0.113.42",
		"wg_ip":       "10.250.0.42",
		"enabled":     true,
	}, sess, http.StatusCreated)
	var n2 NodeDTO
	require.NoError(t, json.Unmarshal(n2Rec.Body.Bytes(), &n2))

	// POST /api/v1/gateways
	const rawGW = "vless://11111111-2222-4333-8444-555555555555@203.0.113.55:443?type=tcp&security=tls&sni=up.example.com#ContractGW"
	mockGW.EXPECT().CreateGateway(mock.Anything, "admin", "contract-gw", rawGW).
		RunAndReturn(func(callCtx context.Context, _ string, name, raw string) (*store.ExternalGateway, error) {
			parsed, err := upstream.ParseAndValidate(raw, upstream.ValidateOptions{})
			if err != nil {
				return nil, err
			}
			enc, err := env.box.EncryptString(parsed.NormalizedConfig)
			if err != nil {
				return nil, err
			}
			sum, err := json.Marshal(parsed.Summary)
			if err != nil {
				return nil, err
			}
			gw := &store.ExternalGateway{
				Name:        name,
				Protocol:    parsed.Protocol,
				ConfigEnc:   enc,
				SummaryJSON: string(sum),
			}
			if err := env.st.CreateExternalGateway(callCtx, gw); err != nil {
				return nil, err
			}
			return gw, nil
		}).Once()
	gwRec := h.do(env, http.MethodPost, "/api/v1/gateways", map[string]any{
		"name":       "contract-gw",
		"raw_config": rawGW,
	}, sess, http.StatusCreated)
	var gwDTO GatewayDTO
	require.NoError(t, json.Unmarshal(gwRec.Body.Bytes(), &gwDTO))
	gwIDStr := strconv.FormatInt(gwDTO.ID, 10)

	// GET /api/v1/gateways & GET /api/v1/gateways/{id}
	mockGW.EXPECT().ListGateways(mock.Anything).
		RunAndReturn(func(callCtx context.Context) ([]store.ExternalGateway, error) {
			return env.st.ListExternalGateways(callCtx)
		}).Once()
	h.do(env, http.MethodGet, "/api/v1/gateways", nil, sess, http.StatusOK)

	mockGW.EXPECT().GetGateway(mock.Anything, gwDTO.ID).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.ExternalGateway, error) {
			return env.st.GetExternalGatewayByID(callCtx, id)
		}).Once()
	h.do(env, http.MethodGet, "/api/v1/gateways/"+gwIDStr, nil, sess, http.StatusOK)

	// PATCH /api/v1/gateways/{id}
	mockGW.EXPECT().UpdateGateway(mock.Anything, "admin", gwDTO.ID, mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, id int64, req UpdateGatewayRequest) (*store.ExternalGateway, error) {
			cur, err := env.st.GetExternalGatewayByID(callCtx, id)
			if err != nil {
				return nil, err
			}
			if req.Name != nil {
				cur.Name = *req.Name
			}
			if err := env.st.UpdateExternalGateway(callCtx, cur); err != nil {
				return nil, err
			}
			return cur, nil
		}).Once()
	h.do(env, http.MethodPatch, "/api/v1/gateways/"+gwIDStr, map[string]any{
		"name": "contract-gw-renamed",
	}, sess, http.StatusOK)

	// POST /api/v1/gateways/probe (dry-run before persistence)
	mockGW.EXPECT().ProbeRawGateway(mock.Anything, "admin", "vless://11111111-2222-4333-8444-555555555555@198.51.100.55:443?type=tcp&security=tls&sni=up.example.com#preview", n1.ID, "https://probe.example.com/generate_204").
		Return(upstream.ProbeResult{
			OK:       true,
			RTTMs:    19,
			EgressIP: "198.51.100.55",
			ProbedAt: env.currentTime(),
		}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/gateways/probe", map[string]any{
		"raw_config": "vless://11111111-2222-4333-8444-555555555555@198.51.100.55:443?type=tcp&security=tls&sni=up.example.com#preview",
		"node_id":    n1.ID,
		"probe_url":  "https://probe.example.com/generate_204",
	}, sess, http.StatusOK)

	// POST /api/v1/gateways/{id}/probe
	mockGW.EXPECT().ProbeGateway(mock.Anything, "admin", gwDTO.ID, n1.ID, "https://probe.example.com/generate_204").
		Return(upstream.ProbeResult{
			OK:       true,
			RTTMs:    24,
			EgressIP: "198.51.100.77",
			ProbedAt: env.currentTime(),
		}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/gateways/"+gwIDStr+"/probe", map[string]any{
		"node_id":   n1.ID,
		"probe_url": "https://probe.example.com/generate_204",
	}, sess, http.StatusOK)

	// POST /api/v1/chains
	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, c *store.Chain) (*store.Chain, error) {
			c.Hops[1].TransitUUID = "11111111-2222-4333-8444-555555555555"
			if err := env.st.CreateChain(callCtx, c); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, c.ID)
		}).Once()
	chRec := h.do(env, http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "contract-chain-1",
		"label":       "Contract Route",
		"entry_port":  443,
		"egress_mode": "gateway",
		"gateway_id":  gwDTO.ID,
		"enabled":     true,
		"hops": []map[string]any{
			{"node_id": n1.ID},
			{"node_id": n2.ID, "transit_family": "wg0"},
		},
	}, sess, http.StatusCreated)
	var chainDTO ChainDTO
	require.NoError(t, json.Unmarshal(chRec.Body.Bytes(), &chainDTO))
	chainIDStr := strconv.FormatInt(chainDTO.ID, 10)

	// GET /api/v1/chains & GET /api/v1/chains/{id}
	mockChains.EXPECT().ListChains(mock.Anything).
		RunAndReturn(func(callCtx context.Context) ([]store.Chain, error) {
			return env.st.ListChains(callCtx)
		}).Once()
	h.do(env, http.MethodGet, "/api/v1/chains", nil, sess, http.StatusOK)

	mockChains.EXPECT().GetChain(mock.Anything, chainDTO.ID).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Once()
	h.do(env, http.MethodGet, "/api/v1/chains/"+chainIDStr, nil, sess, http.StatusOK)

	// PATCH /api/v1/chains/{id}
	mockChains.EXPECT().GetChain(mock.Anything, chainDTO.ID).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Once()
	mockChains.EXPECT().UpdateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, c *store.Chain) (*store.Chain, error) {
			if err := env.st.UpdateChain(callCtx, c); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, c.ID)
		}).Once()
	h.do(env, http.MethodPatch, "/api/v1/chains/"+chainIDStr, map[string]any{
		"label": "Updated Route",
	}, sess, http.StatusOK)

	// POST /api/v1/chains/{id}/probe — persist populated last_probe_* and validate both
	// ChainProbeResultDTO.probed_at and subsequent ChainDTO last_probe_* fields against OpenAPI.
	probeAt := env.currentTime()
	mockChains.EXPECT().ProbeChain(mock.Anything, "admin", chainDTO.ID, "").
		RunAndReturn(func(callCtx context.Context, _ string, id int64, _ string) (*ChainProbeResult, error) {
			if err := env.st.UpdateChainProbe(callCtx, id, true, "ok", 31, "", probeAt); err != nil {
				return nil, err
			}
			return &ChainProbeResult{
				ChainID:  id,
				OK:       true,
				Status:   "ok",
				ProbedAt: &probeAt,
				Hops: []ChainHopProbeResult{
					{
						HopOrder:      1,
						FromKind:      "node",
						ToKind:        "node",
						FromNodeID:    &n1.ID,
						FromNodeName:  &n1.Name,
						ToNodeID:      &n2.ID,
						ToNodeName:    &n2.Name,
						TransitFamily: "wg0",
						Target:        "10.250.0.42:8444",
						OK:            true,
						RTTMs:         0,
						Skipped:       true,
					},
				},
				GatewayProbe: &upstream.ProbeResult{
					OK:       true,
					RTTMs:    31,
					EgressIP: "198.51.100.77",
					ProbedAt: probeAt,
				},
			}, nil
		}).Once()
	h.do(env, http.MethodPost, "/api/v1/chains/"+chainIDStr+"/probe", map[string]any{}, sess, http.StatusOK)

	// Re-fetch GET /api/v1/chains and GET /api/v1/chains/{id} with populated last_probe_* fields.
	mockChains.EXPECT().ListChains(mock.Anything).
		RunAndReturn(func(callCtx context.Context) ([]store.Chain, error) {
			return env.st.ListChains(callCtx)
		}).Once()
	h.do(env, http.MethodGet, "/api/v1/chains", nil, sess, http.StatusOK)

	mockChains.EXPECT().GetChain(mock.Anything, chainDTO.ID).
		RunAndReturn(func(callCtx context.Context, id int64) (*store.Chain, error) {
			return env.st.GetChainByID(callCtx, id)
		}).Once()
	probedChainRec := h.do(env, http.MethodGet, "/api/v1/chains/"+chainIDStr, nil, sess, http.StatusOK)
	var probedChainDTO ChainDTO
	require.NoError(t, json.Unmarshal(probedChainRec.Body.Bytes(), &probedChainDTO))
	require.NotNil(t, probedChainDTO.LastProbeOK)
	assert.True(t, *probedChainDTO.LastProbeOK)
	assert.Equal(t, "ok", probedChainDTO.LastProbeStatus)
	assert.Equal(t, int64(31), probedChainDTO.LastProbeRTTMs)
	assert.NotNil(t, probedChainDTO.LastProbeAt)

	// POST /api/v1/chains/validate
	h.do(env, http.MethodPost, "/api/v1/chains/validate", map[string]any{
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": n1.ID},
		},
	}, sess, http.StatusOK)

	// Bind chain via subscription create & patch to verify OpenAPI contract for chain_ids/chains.
	uRec := h.do(env, http.MethodPost, "/api/v1/users", map[string]any{
		"username": "contract-chain-user",
		"initial_subscription": map[string]any{
			"chain_ids": []int64{chainDTO.ID},
		},
	}, sess, http.StatusCreated)
	var uDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &uDetail))
	require.Len(t, uDetail.Subscriptions, 1)
	assert.Equal(t, []int64{chainDTO.ID}, uDetail.Subscriptions[0].ChainIDs)

	h.do(env, http.MethodPatch, "/api/v1/subscriptions/"+strconv.FormatInt(uDetail.Subscriptions[0].ID, 10), map[string]any{
		"chain_ids": []int64{},
	}, sess, http.StatusOK)

	// DELETE /api/v1/nodes/{id} & PATCH /api/v1/nodes/{id} return 409 conflict while referenced by an enabled chain.
	h.do(env, http.MethodDelete, "/api/v1/nodes/"+strconv.FormatInt(n1.ID, 10), nil, sess, http.StatusConflict)
	h.do(env, http.MethodPatch, "/api/v1/nodes/"+strconv.FormatInt(n1.ID, 10), map[string]any{
		"enabled": false,
	}, sess, http.StatusConflict)

	// DELETE /api/v1/gateways/{id} returns 409 conflict while referenced by a chain.
	mockGW.EXPECT().DeleteGateway(mock.Anything, "admin", gwDTO.ID).
		RunAndReturn(func(callCtx context.Context, _ string, id int64) error {
			return env.st.DeleteExternalGateway(callCtx, id)
		}).Once()
	h.do(env, http.MethodDelete, "/api/v1/gateways/"+gwIDStr, nil, sess, http.StatusConflict)

	// DELETE /api/v1/chains/{id} & DELETE /api/v1/gateways/{id}
	mockChains.EXPECT().DeleteChain(mock.Anything, "admin", chainDTO.ID).
		RunAndReturn(func(callCtx context.Context, _ string, id int64) error {
			return env.st.DeleteChain(callCtx, id)
		}).Once()
	h.do(env, http.MethodDelete, "/api/v1/chains/"+chainIDStr, nil, sess, http.StatusOK)

	mockGW.EXPECT().DeleteGateway(mock.Anything, "admin", gwDTO.ID).
		RunAndReturn(func(callCtx context.Context, _ string, id int64) error {
			return env.st.DeleteExternalGateway(callCtx, id)
		}).Once()
	h.do(env, http.MethodDelete, "/api/v1/gateways/"+gwIDStr, nil, sess, http.StatusOK)

	// Polymorphic Node -> Gateway -> Gateway -> Node chain & stepwise probe OpenAPI contract validation.
	gwPoly1 := &store.ExternalGateway{Name: "poly-contract-gw1", Protocol: "socks", ConfigEnc: "v1:stub"}
	gwPoly2 := &store.ExternalGateway{Name: "poly-contract-gw2", Protocol: "vless", ConfigEnc: "v1:stub"}
	require.NoError(t, env.st.CreateExternalGateway(ctx, gwPoly1))
	require.NoError(t, env.st.CreateExternalGateway(ctx, gwPoly2))

	mockChains.EXPECT().CreateChain(mock.Anything, "admin", mock.Anything).
		RunAndReturn(func(callCtx context.Context, _ string, c *store.Chain) (*store.Chain, error) {
			c.Hops[3].TransitUUID = "11111111-2222-4333-8444-555555555566"
			if err := env.st.CreateChain(callCtx, c); err != nil {
				return nil, err
			}
			return env.st.GetChainByID(callCtx, c.ID)
		}).Once()
	polyRec := h.do(env, http.MethodPost, "/api/v1/chains", map[string]any{
		"name":        "contract-poly-chain",
		"label":       "Poly Route",
		"entry_port":  8445,
		"egress_mode": "direct",
		"enabled":     true,
		"hops": []map[string]any{
			{"hop_order": 0, "kind": "node", "node_id": n1.ID},
			{"hop_order": 1, "kind": "gateway", "gateway_id": gwPoly1.ID, "transit_family": "auto"},
			{"hop_order": 2, "kind": "gateway", "gateway_id": gwPoly2.ID, "transit_family": "auto"},
			{"hop_order": 3, "kind": "node", "node_id": n2.ID, "transit_family": "ipv4"},
		},
	}, sess, http.StatusCreated)
	var polyDTO ChainDTO
	require.NoError(t, json.Unmarshal(polyRec.Body.Bytes(), &polyDTO))
	polyIDStr := strconv.FormatInt(polyDTO.ID, 10)

	mockChains.EXPECT().ProbeChain(mock.Anything, "admin", polyDTO.ID, "").
		Return(&ChainProbeResult{
			ChainID: polyDTO.ID,
			OK:      false,
			Hops: []ChainHopProbeResult{
				{
					HopOrder:      1,
					FromKind:      "node",
					ToKind:        "gateway",
					FromNodeID:    &n1.ID,
					FromNodeName:  &n1.Name,
					ToGatewayID:   &gwPoly1.ID,
					ToGatewayName: &gwPoly1.Name,
					TransitFamily: "auto",
					Target:        "203.0.113.51:1080",
					OK:            false,
					RTTMs:         0,
					Error:         "gw1 dial timeout",
				},
				{
					HopOrder:        2,
					FromKind:        "gateway",
					ToKind:          "gateway",
					FromGatewayID:   &gwPoly1.ID,
					FromGatewayName: &gwPoly1.Name,
					ToGatewayID:     &gwPoly2.ID,
					ToGatewayName:   &gwPoly2.Name,
					ViaGatewayID:    &gwPoly1.ID,
					ViaGatewayName:  gwPoly1.Name,
					TransitFamily:   "auto",
					Target:          "203.0.113.52:443",
					OK:              false,
					RTTMs:           0,
					Skipped:         true,
					Error:           "skipped: previous gateway hop failed",
				},
				{
					HopOrder:        3,
					FromKind:        "gateway",
					ToKind:          "node",
					FromGatewayID:   &gwPoly2.ID,
					FromGatewayName: &gwPoly2.Name,
					ToNodeID:        &n2.ID,
					ToNodeName:      &n2.Name,
					ViaGatewayID:    &gwPoly2.ID,
					ViaGatewayName:  gwPoly2.Name,
					TransitFamily:   "ipv4",
					Target:          "198.51.100.42:8444",
					OK:              false,
					RTTMs:           0,
					Skipped:         true,
					Error:           "skipped: previous gateway hop failed",
				},
			},
			Error: "gw1 dial timeout",
		}, nil).Once()
	h.do(env, http.MethodPost, "/api/v1/chains/"+polyIDStr+"/probe", map[string]any{}, sess, http.StatusOK)

	// DELETE /api/v1/gateways/{id} returns 409 while referenced ONLY via chain_hops.gateway_id.
	mockGW.EXPECT().DeleteGateway(mock.Anything, "admin", gwPoly1.ID).
		RunAndReturn(func(callCtx context.Context, _ string, id int64) error {
			return env.st.DeleteExternalGateway(callCtx, id)
		}).Once()
	h.do(env, http.MethodDelete, "/api/v1/gateways/"+strconv.FormatInt(gwPoly1.ID, 10), nil, sess, http.StatusConflict)
	_ = ctx
}

var sseEventOpenAPISchemas = map[string]string{
	SSEEventMetricTick:          "SSEMetricTickEvent",
	SSEEventNodeStatus:          "SSENodeStatusEvent",
	SSEEventAlertTransition:     "SSEAlertTransitionEvent",
	SSEEventMirrorsUpdated:      "SSEMirrorsUpdatedEvent",
	SSEEventNodeTLSCertsUpdated: "SSENodeTLSCertsUpdatedEvent",
	SSEEventClusterPending:      "SSEClusterPendingEvent",
	SSEEventSessionExpired:      "SSESessionExpiredEvent",
}

func validateOpenAPISchemaJSON(t *testing.T, doc *openapi3.T, schemaName string, rawJSON []byte) {
	t.Helper()
	require.NotNil(t, doc)
	require.NotNil(t, doc.Components)
	schemaRef, ok := doc.Components.Schemas[schemaName]
	require.True(t, ok, "OpenAPI schema %q not found in components.schemas", schemaName)
	require.NotNil(t, schemaRef)
	require.NotNil(t, schemaRef.Value, "OpenAPI schema %q has nil Value", schemaName)

	var decoded any
	dec := json.NewDecoder(bytes.NewReader(rawJSON))
	dec.UseNumber()
	require.NoError(t, dec.Decode(&decoded), "decode JSON for OpenAPI schema %q: %s", schemaName, string(rawJSON))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing JSON data for schema %q", schemaName)

	require.NoError(
		t,
		schemaRef.Value.VisitJSON(decoded, openapi3.VisitAsResponse(), openapi3.MultiErrors()),
		"SSE JSON payload does not match OpenAPI schema %q: %s",
		schemaName,
		string(rawJSON),
	)
}

func TestOpenAPISSEEventPayloadsMatchSchemas(t *testing.T) {
	t.Parallel()

	doc := loadAndValidateOpenAPISpec(t)

	const webhookSecret = "openapi-sse-webhook-secret"
	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        4,
		ClientBuffer:      16,
		HeartbeatInterval: time.Second,
	})
	mockNodes := NewMockNodeController(t)
	mockNotifier := NewMockAlertNotifier(t)
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.Anything).Return(nil).Once()

	whCfg := config.SecurityWebhookConfig{
		Enabled:         true,
		RateLimitPerMin: 30,
	}
	whCfg.SetSecret(webhookSecret)

	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
		cfg.Nodes = mockNodes
		cfg.AlertNotifier = mockNotifier
		cfg.SecurityWebhook = whCfg
	})
	sess := env.fastLogin(t)

	ts := httptest.NewServer(env.srv)
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	for _, c := range sess.cookies {
		req.AddCookie(c)
	}
	resp, err := (&http.Client{}).Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	readUntilLine(t, reader, ": connected")

	assertLiveFrameMatchesOpenAPI := func(expectedEvent string) {
		t.Helper()
		fr := readNextSSEFrame(t, reader)
		assert.Equal(t, expectedEvent, fr.Event)
		schemaName, known := sseEventOpenAPISchemas[fr.Event]
		require.True(t, known, "unexpected SSE event %q", fr.Event)
		validateOpenAPISchemaJSON(t, doc, schemaName, []byte(fr.Data))
	}

	// 1. node_status: created (last_seen_at == nil), updated via PATCH, updated with last_seen_at != nil, deleted.
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "openapi-sse-node",
		"agent_addr":          "10.250.0.51:9223",
		"public_ipv4":         "198.51.100.51",
		"reality_sni":         "www.example.com",
		"reality_dest":        "www.example.com:443",
		"reality_private_key": kp.PrivateKey,
		"reality_public_key":  kp.PublicKey,
		"reality_short_id":    kp.ShortID,
	}, sess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var created NodeDTO
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	nodeIDStr := strconv.FormatInt(created.ID, 10)
	assertLiveFrameMatchesOpenAPI(SSEEventNodeStatus)
	assertLiveFrameMatchesOpenAPI(SSEEventClusterPending)

	patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{"enabled": false}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code)
	assertLiveFrameMatchesOpenAPI(SSEEventNodeStatus)
	assertLiveFrameMatchesOpenAPI(SSEEventClusterPending)

	seenAt := time.Date(2026, 11, 28, 22, 45, 0, 0, time.UTC)
	hub.PublishNodeStatus(SSENodeStatusEvent{
		TS:              1700000800,
		Action:          "updated",
		NodeID:          created.ID,
		Name:            created.Name,
		Enabled:         true,
		XrayUp:          true,
		LastSeenAt:      &seenAt,
		LastXrayVersion: "25.3.6",
		LastError:       "",
	})
	assertLiveFrameMatchesOpenAPI(SSEEventNodeStatus)

	// 2. metric_tick: empty nodes slice + populated nodes (nullable last_seen_at, NaN sanitized).
	hub.PublishMetricTick(SSEMetricTickEvent{
		TS:                1700000801,
		ActiveAlertsCount: 0,
		Nodes:             nil,
	})
	assertLiveFrameMatchesOpenAPI(SSEEventMetricTick)

	hub.PublishMetricTick(SSEMetricTickEvent{
		TS:                1700000802,
		ActiveAlertsCount: 1,
		Nodes: []NodeMetricSummaryDTO{
			{
				NodeID:          created.ID,
				Name:            created.Name,
				Enabled:         true,
				XrayUp:          true,
				ActiveUsers:     3,
				CPUPct:          math.NaN(),
				MemUsedBytes:    256 << 20,
				MemTotalBytes:   1024 << 20,
				NetRxBps:        1024,
				NetTxBps:        2048,
				DiskUsedPct:     12.5,
				Load1:           0.3,
				LastSeenAt:      &seenAt,
				LastXrayVersion: "25.3.6",
				LastError:       "",
			},
			{
				NodeID:          created.ID + 1,
				Name:            "openapi-sse-node-offline",
				Enabled:         true,
				XrayUp:          false,
				LastSeenAt:      nil,
				LastXrayVersion: "",
				LastError:       "dial timeout",
			},
		},
	})
	assertLiveFrameMatchesOpenAPI(SSEEventMetricTick)

	// 3. alert_transition: webhook (source="webhook", rule_id=null, resolved_at!=nil) + rule (source="rule", rule_id!=null, resolved_at=null).
	whRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"node":       created.Name,
		"username":   "ops",
		"remote_ip":  "198.51.100.52",
		"severity":   "warning",
		"message":    "SSH login from 198.51.100.52",
	}, nil, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, whRec.Code)
	assertLiveFrameMatchesOpenAPI(SSEEventAlertTransition)

	ruleID := int64(7)
	nodeID := created.ID
	hub.PublishAlertTransition(SSEAlertTransitionEvent{
		TS:                1700000803,
		ActiveAlertsCount: 1,
		Event: AlertEventDTO{
			ID:         99,
			RuleID:     &ruleID,
			RuleName:   "Node Down",
			NodeID:     &nodeID,
			NodeName:   created.Name,
			Source:     store.AlertSourceRule,
			State:      metrics.AlertStateFiring,
			Severity:   metrics.SeverityCritical,
			Value:      1,
			Message:    "node unreachable",
			Meta:       map[string]string{},
			FiredAt:    seenAt,
			ResolvedAt: nil,
		},
	})
	assertLiveFrameMatchesOpenAPI(SSEEventAlertTransition)

	delRec := env.doReq(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, sess)
	require.Equal(t, http.StatusOK, delRec.Code)
	assertLiveFrameMatchesOpenAPI(SSEEventNodeStatus)
	assertLiveFrameMatchesOpenAPI(SSEEventClusterPending)

	// 4. mirrors.updated, node_tls_certs.updated, and session_expired SSE payloads match OpenAPI schemas.
	env.srv.sseHub.PublishMirrorsUpdated(1700000000)
	assertLiveFrameMatchesOpenAPI(SSEEventMirrorsUpdated)
	env.srv.sseHub.PublishNodeTLSCertsUpdated(created.ID, 1700000000)
	assertLiveFrameMatchesOpenAPI(SSEEventNodeTLSCertsUpdated)
	env.srv.sseHub.DisconnectAdmin(env.adminID, "role_changed")
	assertLiveFrameMatchesOpenAPI(SSEEventSessionExpired)

	// 4. Negative sanity check: ensure VisitJSON actively rejects missing required fields and invalid date-time formats.
	tickSchema := doc.Components.Schemas["SSEMetricTickEvent"].Value
	var badMissingRequired any
	decBad1 := json.NewDecoder(strings.NewReader(`{"ts": 1700000000}`))
	decBad1.UseNumber()
	require.NoError(t, decBad1.Decode(&badMissingRequired))
	require.Error(t, tickSchema.VisitJSON(badMissingRequired, openapi3.VisitAsResponse(), openapi3.MultiErrors()))

	statusSchema := doc.Components.Schemas["SSENodeStatusEvent"].Value
	var badDateTime any
	decBad2 := json.NewDecoder(strings.NewReader(`{"ts":1700000000,"action":"updated","node_id":1,"name":"n1","enabled":true,"xray_up":true,"last_seen_at":"not-a-timestamp","last_xray_version":"1.0","last_error":""}`))
	decBad2.UseNumber()
	require.NoError(t, decBad2.Decode(&badDateTime))
	require.Error(t, statusSchema.VisitJSON(badDateTime, openapi3.VisitAsResponse(), openapi3.MultiErrors()))
}
