package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
)

func TestRequireAuthSlidingSessionRefreshesCSRFCookie(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t)
	sess := env.fastLogin(t)

	var origSessCookie string
	for _, c := range sess.cookies {
		if c.Name == auth.SessionCookieName {
			origSessCookie = c.Value
		}
	}
	require.NotEmpty(t, origSessCookie)
	require.NotEmpty(t, sess.csrf)

	findCookie := func(rec *httptest.ResponseRecorder, name string) *http.Cookie {
		resp := rec.Result()
		defer func() { _ = resp.Body.Close() }()
		for _, c := range resp.Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}

	// Advance past SessionTouchInterval (5m) and call a non-/auth/me route that relies solely on requireAuth.
	env.advance(10 * time.Minute)
	expectedExp := env.currentTime().Add(auth.DefaultSessionTTL).UTC().Truncate(time.Second)

	rec := env.doReq(http.MethodGet, "/api/v1/nodes", nil, sess)
	require.Equal(t, http.StatusOK, rec.Code)

	sessCookie := findCookie(rec, auth.SessionCookieName)
	csrfCookie := findCookie(rec, auth.CSRFCookieName)
	require.NotNil(t, sessCookie, "session cookie must refresh on sliding extension")
	require.NotNil(t, csrfCookie, "CSRF cookie must refresh alongside session cookie on sliding extension")

	assert.Equal(t, origSessCookie, sessCookie.Value)
	assert.Equal(t, sess.csrf, csrfCookie.Value)
	assert.False(t, csrfCookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, csrfCookie.SameSite)
	assert.Equal(t, "/", csrfCookie.Path)
	assert.True(t, sessCookie.Expires.Equal(expectedExp), "session expires got %v, want %v", sessCookie.Expires, expectedExp)
	assert.True(t, csrfCookie.Expires.Equal(expectedExp), "csrf expires got %v, want %v", csrfCookie.Expires, expectedExp)
	assert.Equal(t, int(auth.DefaultSessionTTL.Seconds()), csrfCookie.MaxAge)
}

func TestEventsStreamHonorsSlidingSessionExpiry(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        8,
		HeartbeatInterval: 40 * time.Millisecond,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	ts := httptest.NewServer(env.srv)
	defer ts.Close()

	sess := env.fastLogin(t)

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

	rd := bufio.NewReader(resp.Body)
	readUntilLine(t, rd, ": connected")

	// Slide the DB session forward at +12h (so DB expires_at becomes +36h while the SSE
	// stream's initial snapshot expires_at is still +24h).
	env.advance(12 * time.Hour)
	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meRec.Code)

	// Advance to +25h (past initial 24h snapshot, still before live +36h expiry).
	env.advance(13 * time.Hour)
	hub.PublishClusterPending(env.currentTime().Unix())
	frame := readNextSSEFrame(t, rd)
	assert.Equal(t, SSEEventClusterPending, frame.Event, "SSE stream must stay open when DB session slid forward")

	// Advance past the slid +36h expiry (no further activity) -> genuinely expired -> emits session_expired.
	env.advance(12 * time.Hour)
	readUntilLine(t, rd, "event: session_expired")
	readUntilLine(t, rd, `"reason":"session_expired"`)
}

func TestStreamSSELoopCheckExpiryOutcomes(t *testing.T) {
	t.Parallel()

	t.Run("revoked_session_emits_session_expired", func(t *testing.T) {
		hub := NewSSEHub(SSEHubConfig{HeartbeatInterval: 20 * time.Millisecond})
		defer hub.Close()
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		client, err := hub.SubscribeWithMeta(SSEClientMeta{ExpiresAt: now.Add(-time.Second)})
		require.NoError(t, err)
		defer hub.Unsubscribe(client)

		rec := httptest.NewRecorder()
		rc := http.NewResponseController(rec)
		streamSSELoop(
			context.Background(),
			rec,
			rc,
			hub,
			client,
			func() time.Time { return now },
			func(context.Context, time.Time) (time.Time, sseSessionCheckStatus) {
				return time.Time{}, sseSessionCheckExpired
			},
		)
		assert.Contains(t, rec.Body.String(), "event: session_expired")
	})

	t.Run("transient_check_error_closes_without_session_expired", func(t *testing.T) {
		hub := NewSSEHub(SSEHubConfig{HeartbeatInterval: 20 * time.Millisecond})
		defer hub.Close()
		now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
		client, err := hub.SubscribeWithMeta(SSEClientMeta{ExpiresAt: now.Add(-time.Second)})
		require.NoError(t, err)
		defer hub.Unsubscribe(client)

		rec := httptest.NewRecorder()
		rc := http.NewResponseController(rec)
		streamSSELoop(
			context.Background(),
			rec,
			rc,
			hub,
			client,
			func() time.Time { return now },
			func(context.Context, time.Time) (time.Time, sseSessionCheckStatus) {
				return time.Time{}, sseSessionCheckFailed
			},
		)
		assert.NotContains(t, rec.Body.String(), "event: session_expired")
	})
}
