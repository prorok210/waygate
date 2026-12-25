package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/webhooks"
)

type recordedWebhookEvent struct {
	EventType string
	Data      any
}

type fakeEventEmitter struct {
	mu     sync.Mutex
	events []recordedWebhookEvent
}

func (f *fakeEventEmitter) Emit(eventType string, data any) {
	f.mu.Lock()
	f.events = append(f.events, recordedWebhookEvent{EventType: eventType, Data: data})
	f.mu.Unlock()
}

func (f *fakeEventEmitter) snapshot() []recordedWebhookEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedWebhookEvent, len(f.events))
	copy(out, f.events)
	return out
}

type fakeWebhookTester struct {
	st *store.Store
}

func (f *fakeWebhookTester) DeliverTest(ctx context.Context, webhookID int64) (*store.EventWebhookDelivery, error) {
	if _, err := f.st.GetEventWebhookByID(ctx, webhookID); err != nil {
		return nil, err
	}
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	status := http.StatusOK
	dlv := &store.EventWebhookDelivery{
		WebhookID:     webhookID,
		EventID:       "11111111-1111-4111-8111-111111111111",
		EventType:     webhooks.EventTest,
		PayloadJSON:   `{"id":"11111111-1111-4111-8111-111111111111","type":"webhook.test"}`,
		Status:        store.WebhookDeliveryDelivered,
		Attempts:      1,
		NextAttemptAt: now,
		HTTPStatus:    &status,
		DeliveredAt:   &now,
		CreatedAt:     now,
	}
	if err := f.st.CreateEventWebhookDelivery(ctx, dlv); err != nil {
		return nil, err
	}
	return dlv, nil
}

func testOpenAPIWebhooks(t *testing.T, h *contractHarness) {
	t.Helper()
	var tester fakeWebhookTester
	env := newTestEnv(t, func(cfg *Config) {
		cfg.WebhookTester = &tester
	})
	tester.st = env.st
	sess := env.fastLogin(t)
	env.fastStepUp(t, sess)

	// POST /api/v1/webhooks
	createRec := h.do(env, http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name":            "contract-hook",
		"url":             "https://hooks.example.com/waygate",
		"events":          []string{"node.offline", "alert.fired"},
		"enabled":         true,
		"timeout_seconds": 10,
	}, sess, http.StatusCreated)
	var created CreateEventWebhookResponse
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	require.NotEmpty(t, created.Secret)
	assert.Equal(t, "no-store", createRec.Header().Get("Cache-Control"))
	idStr := strconv.FormatInt(created.Webhook.ID, 10)

	// GET /api/v1/webhooks (must not expose secret)
	listRec := h.do(env, http.MethodGet, "/api/v1/webhooks", nil, sess, http.StatusOK)
	assert.NotContains(t, listRec.Body.String(), created.Secret)

	// GET /api/v1/webhooks/{id} (must not expose secret)
	getRec := h.do(env, http.MethodGet, "/api/v1/webhooks/"+idStr, nil, sess, http.StatusOK)
	assert.NotContains(t, getRec.Body.String(), created.Secret)

	// PATCH /api/v1/webhooks/{id}
	h.do(env, http.MethodPatch, "/api/v1/webhooks/"+idStr, map[string]any{
		"enabled": false,
		"events":  []string{"node.offline", "node.online"},
	}, sess, http.StatusOK)

	// POST /api/v1/webhooks/{id}/rotate-secret
	rotRec := h.do(env, http.MethodPost, "/api/v1/webhooks/"+idStr+"/rotate-secret", map[string]any{}, sess, http.StatusOK)
	var rotated RotateEventWebhookSecretResponse
	require.NoError(t, json.Unmarshal(rotRec.Body.Bytes(), &rotated))
	assert.NotEmpty(t, rotated.Secret)
	assert.NotEqual(t, created.Secret, rotated.Secret)
	assert.Equal(t, "no-store", rotRec.Header().Get("Cache-Control"))

	// POST /api/v1/webhooks/{id}/test
	h.do(env, http.MethodPost, "/api/v1/webhooks/"+idStr+"/test", map[string]any{}, sess, http.StatusOK)

	// GET /api/v1/webhooks/{id}/deliveries
	h.do(env, http.MethodGet, "/api/v1/webhooks/"+idStr+"/deliveries?status=delivered&limit=10&offset=0", nil, sess, http.StatusOK)

	// DELETE /api/v1/webhooks/{id}
	h.do(env, http.MethodDelete, "/api/v1/webhooks/"+idStr, nil, sess, http.StatusOK)
}

func TestWebhooksRBACStepUpSSRFAndPATDenial(t *testing.T) {
	t.Parallel()
	emitter := &fakeEventEmitter{}
	var tester fakeWebhookTester
	nc := NewMockNodeController(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.EventEmitter = emitter
		cfg.WebhookTester = &tester
		cfg.Nodes = nc
	})
	tester.st = env.st

	ownerSess := env.fastLogin(t)

	// Step-up required for mutations.
	rec := env.doReq(http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name":   "no-step-up",
		"url":    "https://hooks.example.com/hook",
		"events": []string{"node.offline"},
	}, ownerSess)
	require.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "step_up_required")

	// SSRF URL rejected even with step-up.
	env.fastStepUp(t, ownerSess)
	for _, badURL := range []string{
		"http://hooks.example.com/hook",
		"https://user:pass@hooks.example.com/hook",
		"https://127.0.0.1/hook",
		"https://169.254.169.254/latest/meta-data/",
		"https://[::ffff:127.0.0.1]/hook",
	} {
		badRec := env.doReq(http.MethodPost, "/api/v1/webhooks", map[string]any{
			"name":   "bad-hook",
			"url":    badURL,
			"events": []string{"node.offline"},
		}, ownerSess)
		assert.Equal(t, http.StatusBadRequest, badRec.Code, "URL must be rejected: %s", badURL)
	}

	// Valid create succeeds and emits audit without secret.
	createRec := env.doReq(http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name":   "prod-hook",
		"url":    "https://hooks.example.com/events",
		"events": []string{"user.created", "cluster.apply_failed"},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, createRec.Code)
	var created CreateEventWebhookResponse
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &created))
	idStr := strconv.FormatInt(created.Webhook.ID, 10)

	// Viewer and operator cannot read or mutate webhook routes.
	for _, role := range []string{auth.RoleViewer, auth.RoleOperator} {
		pwd := "RoleTest!" + strconv.Itoa(len(role)) + "abcdef1234"
		_, err := env.srv.Auth().CreateAdminWithActorAndRole(context.Background(), "admin", role+"user", pwd, role)
		require.NoError(t, err)
		roleSess := env.loginAs(t, role+"user", pwd, "WebhookRBACTest/1.0")
		assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/webhooks", nil, roleSess).Code)
		assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/webhooks/"+idStr, nil, roleSess).Code)
		assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodGet, "/api/v1/webhooks/"+idStr+"/deliveries", nil, roleSess).Code)
		assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/webhooks/"+idStr+"/test", map[string]any{}, roleSess).Code)
		assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodDelete, "/api/v1/webhooks/"+idStr, nil, roleSess).Code)
	}

	// PAT cannot access /api/v1/webhooks* even with owner role.
	rawPAT, _, err := env.srv.Auth().CreateAPIToken(context.Background(), auth.CreateAPITokenParams{
		AdminID: 1,
		Actor:   "admin",
		Name:    "pat-webhook-deny",
		Role:    auth.RoleOwner,
		Scopes:  []string{auth.ScopeReadNodes, auth.ScopeClusterApply},
	})
	require.NoError(t, err)
	patRec := env.doReqWithHeaders(http.MethodGet, "/api/v1/webhooks", nil, nil, map[string]string{
		"Authorization": "Bearer " + rawPAT,
	})
	assert.Equal(t, http.StatusForbidden, patRec.Code)

	// Verify domain event emissions on user.created, subscription.created, subscription.deleted, user.deleted, cluster.apply_failed.
	uRec := env.doReq(http.MethodPost, "/api/v1/users", map[string]any{
		"username":     "webhook-user",
		"display_name": "Webhook User",
		"initial_subscription": map[string]any{
			"name": "default",
		},
	}, ownerSess)
	require.Equal(t, http.StatusCreated, uRec.Code)
	var uDetail UserDetailDTO
	require.NoError(t, json.Unmarshal(uRec.Body.Bytes(), &uDetail))
	require.Len(t, uDetail.Subscriptions, 1)

	assert.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/subscriptions/"+strconv.FormatInt(uDetail.Subscriptions[0].ID, 10), nil, ownerSess).Code)
	assert.Equal(t, http.StatusOK, env.doReq(http.MethodDelete, "/api/v1/users/"+strconv.FormatInt(uDetail.ID, 10), nil, ownerSess).Code)

	nc.EXPECT().ApplyClusterChanges(mock.Anything).Return(&clustersync.ClusterApplyResult{
		FailedNodes: []int64{1},
	}, errors.New("agent unreachable")).Once()
	assert.Equal(t, http.StatusBadGateway, env.doReq(http.MethodPost, "/api/v1/cluster/apply", map[string]any{}, ownerSess).Code)

	var seenTypes []string
	for _, ev := range emitter.snapshot() {
		seenTypes = append(seenTypes, ev.EventType)
	}
	assert.Contains(t, seenTypes, webhooks.EventUserCreated)
	assert.Contains(t, seenTypes, webhooks.EventSubscriptionCreated)
	assert.Contains(t, seenTypes, webhooks.EventSubscriptionDeleted)
	assert.Contains(t, seenTypes, webhooks.EventUserDeleted)
	assert.Contains(t, seenTypes, webhooks.EventClusterApplyFailed)

	// Audit log contains webhook.create without leaking signing secret.
	audits, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Action: "webhook.create"})
	require.NoError(t, err)
	require.Len(t, audits, 1)
	assert.NotContains(t, audits[0].MetaJSON, created.Secret)

	// Test rate limit triggers 429 on 11th call within one minute.
	for i := range 10 {
		assert.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/webhooks/"+idStr+"/test", map[string]any{}, ownerSess).Code, "call %d", i+1)
	}
	assert.Equal(t, http.StatusTooManyRequests, env.doReq(http.MethodPost, "/api/v1/webhooks/"+idStr+"/test", map[string]any{}, ownerSess).Code)

	// Unauthenticated 401, missing CSRF 403, invalid ID/pagination/status 400, not-found 404, duplicate name 409.
	assert.Equal(t, http.StatusUnauthorized, env.doReq(http.MethodGet, "/api/v1/webhooks", nil, nil).Code)
	noCSRFSess := &clientSession{cookies: ownerSess.cookies}
	assert.Equal(t, http.StatusForbidden, env.doReq(http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name":   "csrf-missing",
		"url":    "https://hooks.example.com/csrf",
		"events": []string{"node.offline"},
	}, noCSRFSess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/webhooks/not-a-number", nil, ownerSess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/webhooks/"+idStr+"/deliveries?status=bogus", nil, ownerSess).Code)
	assert.Equal(t, http.StatusBadRequest, env.doReq(http.MethodGet, "/api/v1/webhooks/"+idStr+"/deliveries?limit=999", nil, ownerSess).Code)
	assert.Equal(t, http.StatusNotFound, env.doReq(http.MethodGet, "/api/v1/webhooks/999999", nil, ownerSess).Code)
	assert.Equal(t, http.StatusConflict, env.doReq(http.MethodPost, "/api/v1/webhooks", map[string]any{
		"name":   "PROD-HOOK",
		"url":    "https://hooks.example.com/dup",
		"events": []string{"node.offline"},
	}, ownerSess).Code)

	// Verify node.cert_revoked emission on PKI revoke.
	node := &store.Node{
		Name:           "wh-pki-node",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-wh-pki",
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(context.Background(), node))
	revRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+strconv.FormatInt(node.ID, 10)+"/pki/revoke", map[string]any{
		"serial_hex": "a1b2c3d4",
		"reason":     "key compromise test",
	}, ownerSess)
	require.Equal(t, http.StatusOK, revRec.Code)
	var afterRevokeTypes []string
	for _, ev := range emitter.snapshot() {
		afterRevokeTypes = append(afterRevokeTypes, ev.EventType)
	}
	assert.Contains(t, afterRevokeTypes, webhooks.EventNodeCertRevoked)
}
