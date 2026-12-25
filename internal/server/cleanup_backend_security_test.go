package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
)

func TestStandbyWriteFenceBlocksMutationsAllowsReads(t *testing.T) {
	t.Parallel()
	var leader atomic.Bool
	leader.Store(true)

	env := newTestEnv(t, func(cfg *Config) {
		cfg.IsLeader = leader.Load
	})
	// Login while leader so session creation succeeds before switching to standby.
	sess := env.login(t)
	leader.Store(false)

	// Health, ready, OPTIONS, and authenticated GET reads must continue working in standby.
	healthRec := env.doReq(http.MethodGet, "/api/v1/health", nil, nil)
	assert.Equal(t, http.StatusOK, healthRec.Code)

	readyRec := env.doReq(http.MethodGet, "/api/v1/ready", nil, nil)
	assert.Equal(t, http.StatusOK, readyRec.Code)

	getRec := env.doReq(http.MethodGet, "/api/v1/nodes", nil, sess)
	assert.Equal(t, http.StatusOK, getRec.Code)

	optRec := env.doReq(http.MethodOptions, "/api/v1/nodes", nil, sess)
	assert.NotEqual(t, http.StatusServiceUnavailable, optRec.Code)

	// Every mutating method must fail closed with 503 standby_read_only and Retry-After: 2.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/nodes", map[string]any{"name": "n1"}},
		{http.MethodPatch, "/api/v1/nodes/1", map[string]any{"enabled": false}},
		{http.MethodPut, "/api/v1/settings/general", map[string]any{}},
		{http.MethodDelete, "/api/v1/nodes/1", nil},
	} {
		rec := env.doReq(tc.method, tc.path, tc.body, sess)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, "%s %s", tc.method, tc.path)
		assert.Equal(t, "2", rec.Header().Get("Retry-After"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")

		var errEnv ErrorEnvelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errEnv))
		assert.Equal(t, "standby_read_only", errEnv.Code)
		assert.Equal(t, "control plane replica is in standby mode", errEnv.Error)
	}

	// Promoting to leader re-enables mutations (reaches handler validation, not standby fence).
	leader.Store(true)
	leaderRec := env.doReq(http.MethodDelete, "/api/v1/nodes/999999", nil, sess)
	assert.Equal(t, http.StatusNotFound, leaderRec.Code)
}

func TestShouldInvalidateMirrorOnPatchIncludesHWIDFields(t *testing.T) {
	t.Parallel()
	gid := int64(42)
	base := store.Subscription{
		Status:        "active",
		UserStatus:    "active",
		AccessGroupID: &gid,
		HWIDMode:      store.HWIDModeOff,
		MaxDevices:    0,
	}

	same := base
	assert.False(t, shouldInvalidateMirrorOnPatch(base, &same, false))

	modeChanged := base
	modeChanged.HWIDMode = store.HWIDModeEnforce
	assert.True(t, shouldInvalidateMirrorOnPatch(base, &modeChanged, false))

	maxDevChanged := base
	maxDevChanged.MaxDevices = 3
	assert.True(t, shouldInvalidateMirrorOnPatch(base, &maxDevChanged, false))
}

func TestMirrorSubProxyPerNodeRateLimitIgnoresSpoofedXFF(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "rl-mirror-node",
		AgentAddr:  "10.250.0.70:9223",
		PublicIPv4: "198.51.100.70",
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	mirror := &store.SubscriptionMirror{
		NodeID:     node.ID,
		Domain:     "mirror-rl.example.com",
		ListenPort: 443,
		Enabled:    true,
	}
	_, err := st.CreateMirror(ctx, mirror)
	require.NoError(t, err)

	subHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	now := time.Date(2026, 12, 23, 19, 0, 0, 0, time.UTC)
	lim := ratelimit.New(ratelimit.Config{
		Limit:  2,
		Window: time.Minute,
		Now:    func() time.Time { return now },
	})
	proxyHandler := newMirrorSubProxyHandlerWithLimiter(node.ID, st, subHandler, func() sub.DynamicHandlerConfig {
		return sub.DynamicHandlerConfig{Prefix: "sub"}
	}, lim)

	for i, xff := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		req := httptest.NewRequest(http.MethodGet, "https://mirror-rl.example.com/healthz", nil)
		req.Host = "mirror-rl.example.com"
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, req)
		if i < 2 {
			assert.Equal(t, http.StatusOK, rec.Code, "request %d should succeed", i)
		} else {
			assert.Equal(t, http.StatusTooManyRequests, rec.Code, "request %d must hit per-node limit despite new XFF", i)
			assert.NotEmpty(t, rec.Header().Get("Retry-After"))
		}
	}
}

func TestHandleTOTPBackoffAlertDeduplicatesEventsAndWebhooks(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 19, 15, 0, 0, time.UTC)
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	notifier := NewMockAlertNotifier(t)

	env := newTestEnv(t, func(cfg *Config) {
		cfg.Now = func() time.Time { return now }
		cfg.Logger = logger
		cfg.AlertNotifier = notifier
	})

	// Subscribe to SSEHub so publishWebhookAlertTransition emits observable alert transitions.
	sseClient, err := env.srv.SSEHub().Subscribe()
	require.NoError(t, err)
	defer env.srv.SSEHub().Unsubscribe(sseClient)

	drainSSE := func() int {
		count := 0
		for {
			select {
			case <-sseClient.ch:
				count++
			default:
				return count
			}
		}
	}

	// Only 2 notifications expected: first burst and after 5-minute window elapses.
	notifier.EXPECT().SendAlert(mock.Anything, mock.Anything).Return(nil).Times(2)

	admin := auth.AdminIdentity{ID: 7, Username: "owner-totp", Role: auth.RoleOwner, TOTPEnabled: true}
	env.srv.handleTOTPBackoffAlert(context.Background(), admin, "198.51.100.44", 30*time.Second)

	now = now.Add(30 * time.Second)
	env.srv.handleTOTPBackoffAlert(context.Background(), admin, "198.51.100.44", 60*time.Second)

	// Warn log is emitted on every attempt.
	assert.Equal(t, 2, strings.Count(logBuf.String(), "repeated TOTP verification failures triggered account backoff"))

	// Alert event and SSE alert transition are deduplicated to 1 within the 5-minute window.
	events, err := env.st.ListAlertEvents(context.Background(), "", 10)
	require.NoError(t, err)
	assert.Len(t, events, 1)
	assert.Equal(t, 1, drainSSE())

	// After the 5-minute dedup window, alert event + SSE transition + notifier fire again.
	now = now.Add(totpBackoffAlertDedupWindow)
	env.srv.handleTOTPBackoffAlert(context.Background(), admin, "198.51.100.44", 90*time.Second)
	events, err = env.st.ListAlertEvents(context.Background(), "", 10)
	require.NoError(t, err)
	assert.Len(t, events, 2)
	assert.Equal(t, 1, drainSSE())
}

func TestSSESessionReverifyAndMaxTTLEnforcement(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 19, 30, 0, 0, time.UTC)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.Now = func() time.Time { return now }
	})
	authMgr, err := auth.NewManager(auth.ManagerConfig{
		Store:         env.st,
		Cipher:        env.box,
		SessionTTL:    time.Hour,
		SessionMaxTTL: 2 * time.Hour,
		Now:           func() time.Time { return now },
	})
	require.NoError(t, err)
	env.srv.auth = authMgr

	admin := &store.Admin{
		Username:           "sse-owner",
		Role:               auth.RoleOwner,
		PasswordHash:       "dummy-hash",
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, env.st.CreateAdmin(context.Background(), admin))

	sess := &store.Session{
		AdminID:    admin.ID,
		TokenHash:  "sse-token-hash-001",
		CSRFToken:  "sse-csrf-001",
		CreatedAt:  now,
		ExpiresAt:  now.Add(3 * time.Hour), // beyond SessionMaxTTL on purpose
		LastSeenAt: now,
	}
	require.NoError(t, env.st.CreateSession(context.Background(), sess))

	ac := &auth.AuthContext{
		Admin:   auth.AdminIdentity{ID: admin.ID, Username: admin.Username, Role: admin.Role},
		Session: *sess,
	}
	checkFn := env.srv.makeSSESessionExpiryCheck(ac)
	require.NotNil(t, checkFn)

	// Within SessionMaxTTL -> active.
	_, status := checkFn(context.Background(), now.Add(time.Hour))
	assert.Equal(t, sseSessionCheckActive, status)

	// Past CreatedAt + SessionMaxTTL -> expired even though ExpiresAt is still in the future.
	_, status = checkFn(context.Background(), now.Add(2*time.Hour))
	assert.Equal(t, sseSessionCheckExpired, status)

	// Periodic re-verification closes stream before expiresAt once reverifyInterval elapses.
	client := &SSEClient{expiresAt: now.Add(time.Hour)}
	var checks int
	revokedCheck := func(_ context.Context, _ time.Time) (time.Time, sseSessionCheckStatus) {
		checks++
		return time.Time{}, sseSessionCheckExpired
	}
	tracker, alreadyExpired := newSSEExpiryTrackerWithReverify(client, func() time.Time { return now }, revokedCheck, 2*time.Minute)
	require.False(t, alreadyExpired)
	defer tracker.stop()

	rec := httptest.NewRecorder()
	rc := http.NewResponseController(rec)
	// Before reverifyInterval -> does not hit DB.
	now = now.Add(time.Minute)
	assert.False(t, tracker.handle(context.Background(), rec, rc, time.Second))
	assert.Equal(t, 0, checks)

	// At reverifyInterval -> verifies and closes stream with session_expired even before expiresAt.
	now = now.Add(time.Minute)
	assert.True(t, tracker.handle(context.Background(), rec, rc, time.Second))
	assert.Equal(t, 1, checks)
	assert.Contains(t, rec.Body.String(), "session_expired")
}

func TestResolvePatchRealityKeyFailsClosedOnDecryptError(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	node := &store.Node{
		ID:                   99,
		Name:                 "decrypt-fail-node",
		RealityPublicKey:     "pub-key-placeholder",
		RealityPrivateKeyEnc: "v2:corrupted-ciphertext",
	}
	pub := "new-pub-key"
	req := patchNodeRequest{RealityPublicKey: &pub}

	rec := httptest.NewRecorder()
	priv, ok := env.srv.resolvePatchRealityKey(rec, node, req)
	assert.False(t, ok, "corrupted reality_private_key_enc must fail closed instead of silently skipping verification")
	assert.Empty(t, priv)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errEnv))
	assert.Equal(t, "internal_error", errEnv.Code)
	assert.Equal(t, "failed to verify stored reality private key", errEnv.Error)
}
