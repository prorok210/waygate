package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
)

const defaultSSETestTimeout = 2 * time.Second

type sseFrame struct {
	Event string
	Data  string
}

func readNextSSEFrame(t *testing.T, reader *bufio.Reader) sseFrame {
	t.Helper()
	type result struct {
		frame sseFrame
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		var eventName string
		var dataLines []string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				ch <- result{err: err}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if eventName != "" || len(dataLines) > 0 {
					ch <- result{frame: sseFrame{Event: eventName, Data: strings.Join(dataLines, "\n")}}
					return
				}
				continue
			}
			if strings.HasPrefix(line, ":") || strings.HasPrefix(line, "retry:") {
				continue
			}
			if v, ok := strings.CutPrefix(line, "event:"); ok {
				eventName = strings.TrimSpace(v)
				continue
			}
			if v, ok := strings.CutPrefix(line, "data:"); ok {
				dataLines = append(dataLines, strings.TrimSpace(v))
			}
		}
	}()

	select {
	case res := <-ch:
		require.NoError(t, res.err, "read SSE frame")
		return res.frame
	case <-time.After(defaultSSETestTimeout):
		require.FailNow(t, "timed out waiting for SSE frame")
		return sseFrame{}
	}
}

func readUntilLine(t *testing.T, reader *bufio.Reader, substr string) {
	t.Helper()
	ch := make(chan error, 1)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				ch <- err
				return
			}
			if strings.Contains(line, substr) {
				ch <- nil
				return
			}
		}
	}()
	select {
	case err := <-ch:
		require.NoError(t, err, "read line containing %q", substr)
	case <-time.After(defaultSSETestTimeout):
		require.FailNowf(t, "sse line timeout", "timed out waiting for line containing %q", substr)
	}
}

func TestSSEHubCapNonBlockingEvictionAndClose(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        2,
		ClientBuffer:      2,
		HeartbeatInterval: 20 * time.Millisecond,
		RetryMS:           3000,
	})

	slow, err := hub.Subscribe()
	require.NoError(t, err)
	healthy, err := hub.Subscribe()
	require.NoError(t, err)
	assert.Equal(t, 2, hub.ClientCount())

	// Third subscriber is rejected with ErrSSETooManyClients.
	_, err = hub.Subscribe()
	require.ErrorIs(t, err, ErrSSETooManyClients)

	// Unsubscribe releases a slot; re-subscribing succeeds.
	hub.Unsubscribe(healthy)
	assert.Equal(t, 1, hub.ClientCount())
	healthy, err = hub.Subscribe()
	require.NoError(t, err)
	assert.Equal(t, 2, hub.ClientCount())

	// Fill slow's buffer (capacity 2) and send a 3rd message while healthy drains each frame.
	// Publish must not block and must evict slow while healthy receives all 3 messages.
	for i := 1; i <= 3; i++ {
		hub.PublishMetricTick(SSEMetricTickEvent{
			TS:                int64(1700000000 + i),
			ActiveAlertsCount: i,
			Nodes: []NodeMetricSummaryDTO{{
				NodeID: 1,
				Name:   "eu-1",
				CPUPct: math.NaN(), // must sanitize to 0 without failing json.Marshal
			}},
		})
		select {
		case frame := <-healthy.ch:
			assert.Contains(t, string(frame), "event: metric_tick")
		case <-time.After(time.Second):
			require.FailNowf(t, "missing frame", "healthy client missed frame %d", i)
		}
	}

	select {
	case <-slow.evicted:
	case <-time.After(time.Second):
		require.FailNow(t, "expected slow client to be evicted")
	}
	assert.Equal(t, 1, hub.ClientCount())

	// Idempotent Close must signal Done() and reject further subscriptions.
	hub.Close()
	hub.Close()
	select {
	case <-hub.Done():
	case <-time.After(time.Second):
		require.FailNow(t, "hub.Done() did not close")
	}
	assert.Equal(t, 0, hub.ClientCount())
	_, err = hub.Subscribe()
	require.ErrorIs(t, err, ErrSSEHubClosed)
}

func TestSanitizeSSETextRedactsSecretsAndNormalizesControlChars(t *testing.T) {
	t.Parallel()

	assert.Empty(t, SanitizeSSEText("", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("Bearer super-secret-token", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("-----BEGIN PRIVATE KEY-----\nabc", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("PrivateKey = abcdef", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("Bearer\nsplit-secret", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("Authorization: my-secret", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("Authorization: Bearer tok", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("https://user:pass@example.com/hook", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("https://user@example.com", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("socks5h://proxy.example.com:1080", 256))
	assert.Equal(t, "[redacted]", SanitizeSSEText("socks5h://user:pass@proxy.example.com:1080", 256))
	assert.Equal(t, "acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN", SanitizeSSEText("acme wait dns-01 authorization: status 400: DNS problem: NXDOMAIN", 256))
	assert.Equal(t, "acme register account: admin@example.com https://acme-v02.api.letsencrypt.org/acme/new-acct", SanitizeSSEText("acme register account: admin@example.com https://acme-v02.api.letsencrypt.org/acme/new-acct", 256))
	assert.Equal(t, "dial tcp 10.250.0.10:9223: i/o timeout", SanitizeSSEText("dial tcp\n10.250.0.10:9223:\t i/o timeout", 256))
	assert.Equal(t, "hello", SanitizeSSEText("hello world", 5))
}

func TestEventsStreamAuthMethodCapAndHeaders(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        1,
		ClientBuffer:      8,
		HeartbeatInterval: 50 * time.Millisecond,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	sess := env.fastLogin(t)

	// 1. Unauthenticated request returns 401 JSON.
	unauthRec := env.doReq(http.MethodGet, "/api/v1/events/stream", nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauthRec.Code)

	// 2. Non-GET methods return 405 + Allow: GET.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := env.doReq(method, "/api/v1/events/stream", nil, sess)
		assert.Equalf(t, http.StatusMethodNotAllowed, rec.Code, "method=%s", method)
		assert.Equalf(t, http.MethodGet, rec.Header().Get("Allow"), "method=%s", method)
	}

	// 3. Authenticated GET opens SSE stream with required headers and prelude.
	ts := httptest.NewServer(env.srv)
	defer ts.Close()

	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	req1, err := http.NewRequestWithContext(ctx1, http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	for _, c := range sess.cookies {
		req1.AddCookie(c)
	}
	resp1, err := (&http.Client{}).Do(req1)
	require.NoError(t, err)
	defer func() { _ = resp1.Body.Close() }()

	require.Equal(t, http.StatusOK, resp1.StatusCode)
	assert.Equal(t, "text/event-stream; charset=utf-8", resp1.Header.Get("Content-Type"))
	assert.Equal(t, "no-cache", resp1.Header.Get("Cache-Control"))
	assert.Equal(t, "no", resp1.Header.Get("X-Accel-Buffering"))
	assert.Equal(t, "nosniff", resp1.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", resp1.Header.Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", resp1.Header.Get("Referrer-Policy"))

	reader := bufio.NewReader(resp1.Body)
	readUntilLine(t, reader, "retry: 3000")
	readUntilLine(t, reader, ": connected")

	// 4. Exceeding MaxClients returns 429 + Retry-After + rate_limited code.
	req2, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	for _, c := range sess.cookies {
		req2.AddCookie(c)
	}
	resp2, err := (&http.Client{}).Do(req2)
	require.NoError(t, err)
	body2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	require.Equal(t, http.StatusTooManyRequests, resp2.StatusCode)
	assert.NotEmpty(t, resp2.Header.Get("Retry-After"))
	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(body2, &errEnv))
	assert.Equal(t, "rate_limited", errEnv.Code)

	// 5. After first client disconnects, slot is freed and next client connects.
	cancel1()
	_ = resp1.Body.Close()
	require.Eventually(t, func() bool {
		return hub.ClientCount() == 0
	}, 2*time.Second, 10*time.Millisecond)

	ctx3, cancel3 := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel3()
	req3, err := http.NewRequestWithContext(ctx3, http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
	require.NoError(t, err)
	for _, c := range sess.cookies {
		req3.AddCookie(c)
	}
	resp3, err := (&http.Client{}).Do(req3)
	require.NoError(t, err)
	_ = resp3.Body.Close()
	require.Equal(t, http.StatusOK, resp3.StatusCode)
}

func TestEventsStreamRealTCPWriteTimeoutBypassAndKeepalive(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        4,
		ClientBuffer:      8,
		HeartbeatInterval: 25 * time.Millisecond,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	sess := env.fastLogin(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	httpSrv := &http.Server{
		Handler:           env.srv,
		ReadHeaderTimeout: 2 * time.Second,
		WriteTimeout:      60 * time.Millisecond, // must be bypassed by ResponseController.SetWriteDeadline(time.Time{})
	}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = httpSrv.Serve(ln)
	}()
	t.Cleanup(func() {
		hub.Close()
		_ = httpSrv.Close()
		<-serveDone
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ln.Addr().String()+"/api/v1/events/stream", nil)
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

	// Stay connected past WriteTimeout (60ms) and receive keepalive + live event.
	time.Sleep(110 * time.Millisecond)
	readUntilLine(t, reader, ": keepalive")

	hub.PublishMetricTick(SSEMetricTickEvent{
		TS:                1700000123,
		ActiveAlertsCount: 1,
		Nodes: []NodeMetricSummaryDTO{{
			NodeID: 1,
			Name:   "eu-1",
			XrayUp: true,
			CPUPct: 12.5,
		}},
	})
	frame := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventMetricTick, frame.Event)
	var got SSEMetricTickEvent
	require.NoError(t, json.Unmarshal([]byte(frame.Data), &got))
	assert.Equal(t, int64(1700000123), got.TS)
	assert.Equal(t, 1, got.ActiveAlertsCount)
	require.Len(t, got.Nodes, 1)
	assert.Equal(t, "eu-1", got.Nodes[0].Name)
}

func TestEventsStreamNodeMutationsSyncRestartAndSecurityWebhook(t *testing.T) {
	t.Parallel()

	const webhookSecret = "sse-webhook-secret-value"
	mockNodes := NewMockNodeController(t)
	mockNotifier := NewMockAlertNotifier(t)
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.Anything).Return(nil).Once()

	whCfg := config.SecurityWebhookConfig{
		Enabled:         true,
		RateLimitPerMin: 30,
	}
	whCfg.SetSecret(webhookSecret)

	env := newTestEnv(t, func(cfg *Config) {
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

	// 1. Create node -> node_status "created" (never leaks reality private key).
	kp, err := xray.GenerateRealityKeypair()
	require.NoError(t, err)
	createRec := env.doReq(http.MethodPost, "/api/v1/nodes", map[string]any{
		"name":                "sse-node-1",
		"agent_addr":          "10.250.0.31:9223",
		"public_ipv4":         "198.51.100.31",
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

	f1 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventNodeStatus, f1.Event)
	assert.NotContains(t, f1.Data, kp.PrivateKey)
	var ns1 SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(f1.Data), &ns1))
	assert.Equal(t, "created", ns1.Action)
	assert.Equal(t, created.ID, ns1.NodeID)
	assert.Equal(t, "sse-node-1", ns1.Name)
	f1Pending := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventClusterPending, f1Pending.Event)

	// 2. Patch node -> node_status "updated" + cluster_pending.
	patchRec := env.doReq(http.MethodPatch, "/api/v1/nodes/"+nodeIDStr, map[string]any{
		"enabled": false,
	}, sess)
	require.Equal(t, http.StatusOK, patchRec.Code)
	f2 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventNodeStatus, f2.Event)
	var ns2 SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(f2.Data), &ns2))
	assert.Equal(t, "updated", ns2.Action)
	assert.False(t, ns2.Enabled)
	f2Pending := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventClusterPending, f2Pending.Event)

	// 3. SyncNode failure with sensitive error string -> sanitized node_status "updated".
	mockNodes.EXPECT().SyncNode(mock.Anything, created.ID).Return("", errors.New("Bearer leaked-agent-token")).Once()
	syncRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/sync", map[string]any{}, sess)
	require.Equal(t, http.StatusBadGateway, syncRec.Code)
	f3 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventNodeStatus, f3.Event)
	assert.NotContains(t, f3.Data, "leaked-agent-token")
	var ns3 SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(f3.Data), &ns3))
	assert.Equal(t, "updated", ns3.Action)
	assert.Equal(t, "[redacted]", ns3.LastError)

	// 4. RestartNode success -> node_status "updated" + cluster_pending.
	mockNodes.EXPECT().RestartNode(mock.Anything, created.ID).Return("25.3.6", nil).Once()
	restartRec := env.doReq(http.MethodPost, "/api/v1/nodes/"+nodeIDStr+"/restart", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, restartRec.Code)
	f4 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventNodeStatus, f4.Event)
	var ns4 SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(f4.Data), &ns4))
	assert.Equal(t, "updated", ns4.Action)
	f4Pending := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventClusterPending, f4Pending.Event)

	// 5. Security webhook -> alert_transition with rule_id: null, source: "webhook", secret-free.
	whRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"node":       "sse-node-1",
		"username":   "ops",
		"remote_ip":  "198.51.100.42",
		"severity":   "warning",
		"message":    "SSH login from 198.51.100.42",
	}, nil, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, whRec.Code)
	f5 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventAlertTransition, f5.Event)
	assert.NotContains(t, f5.Data, webhookSecret)
	var at5 SSEAlertTransitionEvent
	require.NoError(t, json.Unmarshal([]byte(f5.Data), &at5))
	assert.Nil(t, at5.Event.RuleID)
	assert.Equal(t, store.AlertSourceWebhook, at5.Event.Source)
	assert.Equal(t, "security:ssh_login", at5.Event.RuleName)
	assert.Equal(t, "198.51.100.42", at5.Event.Meta["remote_ip"])

	// 6. Delete node -> node_status "deleted" + cluster_pending.
	delRec := env.doReq(http.MethodDelete, "/api/v1/nodes/"+nodeIDStr, nil, sess)
	require.Equal(t, http.StatusOK, delRec.Code)
	f6 := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventNodeStatus, f6.Event)
	var ns6 SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(f6.Data), &ns6))
	assert.Equal(t, "deleted", ns6.Action)
	assert.False(t, ns6.Enabled)
	f6Pending := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventClusterPending, f6Pending.Event)
}

func TestEventsStreamDisconnectNoGoroutineLeak(t *testing.T) {
	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        16,
		ClientBuffer:      8,
		HeartbeatInterval: 20 * time.Millisecond,
	})
	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	sess := env.fastLogin(t)

	ts := httptest.NewServer(env.srv)
	defer ts.Close()

	// Warm up HTTP client pool and measure baseline goroutines.
	baseline := runtime.NumGoroutine()

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
			defer cancel()
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events/stream", nil)
			if reqErr != nil {
				return
			}
			for _, c := range sess.cookies {
				req.AddCookie(c)
			}
			resp, doErr := (&http.Client{}).Do(req)
			if doErr != nil {
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
		}()
	}
	wg.Wait()
	hub.Close()

	require.Eventually(t, func() bool {
		return hub.ClientCount() == 0 && runtime.NumGoroutine() <= baseline+2
	}, 2*time.Second, 20*time.Millisecond, "SSE disconnect/close leaked goroutines")
}

func TestEventsStreamStalledTCPReaderTimesOutAndShutdownFast(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{
		MaxClients:        4,
		ClientBuffer:      32,
		HeartbeatInterval: 20 * time.Millisecond,
		FrameWriteTimeout: 200 * time.Millisecond,
	})
	assert.Equal(t, 200*time.Millisecond, hub.FrameWriteTimeout())

	env := newTestEnv(t, func(cfg *Config) {
		cfg.SSEHub = hub
	})
	sess := env.fastLogin(t)

	handlerExited := make(chan struct{})
	var exitOnce sync.Once
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test-Stall") == "1" {
			defer exitOnce.Do(func() { close(handlerExited) })
		}
		env.srv.ServeHTTP(w, r)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	httpSrv := &http.Server{
		Handler:           wrapped,
		ReadHeaderTimeout: 2 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	httpSrv.RegisterOnShutdown(env.srv.Close)

	baseline := runtime.NumGoroutine()
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = httpSrv.Serve(ln)
	}()
	t.Cleanup(func() {
		hub.Close()
		_ = httpSrv.Close()
		<-serveDone
	})

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	tcpConn, ok := conn.(*net.TCPConn)
	require.True(t, ok, "expected *net.TCPConn")
	require.NoError(t, tcpConn.SetReadBuffer(4096))

	var cookiePairs []string
	for _, c := range sess.cookies {
		cookiePairs = append(cookiePairs, c.Name+"="+c.Value)
	}
	rawReq := "GET /api/v1/events/stream HTTP/1.1\r\n" +
		"Host: " + ln.Addr().String() + "\r\n" +
		"X-Test-Stall: 1\r\n" +
		"Cookie: " + strings.Join(cookiePairs, "; ") + "\r\n\r\n"
	_, err = tcpConn.Write([]byte(rawReq))
	require.NoError(t, err)

	reader := bufio.NewReader(tcpConn)
	readUntilLine(t, reader, "HTTP/1.1 200 OK")
	readUntilLine(t, reader, ": connected")

	// Stop reading from tcpConn while flooding ~8KB frames to saturate kernel TCP buffers
	// and block writeSSEFrame until FrameWriteTimeout fires.
	bigNodes := make([]NodeMetricSummaryDTO, 20)
	errFiller := strings.Repeat("stall-padding-", 15)
	for i := range bigNodes {
		bigNodes[i] = NodeMetricSummaryDTO{
			NodeID:          int64(i + 1),
			Name:            "stall-node-" + strconv.Itoa(i+1),
			Enabled:         true,
			XrayUp:          true,
			LastXrayVersion: "25.3.6",
			LastError:       errFiller,
		}
	}
	tick := SSEMetricTickEvent{
		TS:                1700000555,
		ActiveAlertsCount: 1,
		Nodes:             bigNodes,
	}

	floodDeadline := time.Now().Add(2 * time.Second)
	for i := 0; i < 512 && time.Now().Before(floodDeadline); i++ {
		hub.PublishMetricTick(tick)
		if hub.ClientCount() == 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Ensure at least a burst was pushed even if eviction happened early.
	for i := 0; i < 64; i++ {
		hub.PublishMetricTick(tick)
	}

	shutStart := time.Now()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutCancel()
	require.NoError(t, httpSrv.Shutdown(shutCtx), "httpSrv.Shutdown stalled on blocked SSE TCP writer")
	assert.Less(t, time.Since(shutStart), 2*time.Second, "Shutdown exceeded bounded frame write timeout")

	select {
	case <-handlerExited:
	case <-time.After(time.Second):
		require.FailNow(t, "SSE handler did not exit after Shutdown")
	}
	assert.Equal(t, 0, hub.ClientCount())
	<-serveDone

	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baseline+2
	}, 2*time.Second, 20*time.Millisecond, "stalled SSE reader leaked goroutines")
}

func TestSSEHubPublishSanitizesAllFields(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{MaxClients: 4, ClientBuffer: 8})
	client, err := hub.Subscribe()
	require.NoError(t, err)
	defer hub.Unsubscribe(client)

	// 1. PublishAlertTransition must clone Meta (never mutate caller's map) and redact secret keys/values + RuleName/NodeName/Message.
	callerMeta := map[string]string{
		"node":      "Bearer sneaky-node-secret-999",
		"host":      "api_key=host-secret",
		"username":  "Bearer sneaky-user-secret-888",
		"api_token": "plain-opaque-secret",
		"safe_key":  "safe-value\nwith-newline",
	}
	hub.PublishAlertTransition(SSEAlertTransitionEvent{
		TS:                1700000700,
		ActiveAlertsCount: 1,
		Event: AlertEventDTO{
			ID:       11,
			RuleName: "Bearer rule-secret",
			NodeName: "Bearer node-name-secret",
			Source:   store.AlertSourceWebhook,
			State:    "firing",
			Severity: "warning",
			Value:    math.NaN(),
			Message:  "Bearer msg-secret",
			Meta:     callerMeta,
			FiredAt:  time.Date(2026, 11, 28, 22, 0, 0, 0, time.UTC),
		},
	})

	// Caller map must be untouched.
	assert.Equal(t, "Bearer sneaky-node-secret-999", callerMeta["node"])
	assert.Equal(t, "plain-opaque-secret", callerMeta["api_token"])

	rawAlert := <-client.ch
	alertStr := string(rawAlert)
	for _, secret := range []string{"sneaky-node-secret-999", "host-secret", "sneaky-user-secret-888", "plain-opaque-secret", "rule-secret", "node-name-secret", "msg-secret"} {
		assert.NotContains(t, alertStr, secret)
	}
	jsonPart := strings.TrimPrefix(strings.TrimSpace(strings.SplitN(alertStr, "data: ", 2)[1]), "")
	var gotAlert SSEAlertTransitionEvent
	require.NoError(t, json.Unmarshal([]byte(jsonPart), &gotAlert))
	assert.Equal(t, "[redacted]", gotAlert.Event.RuleName)
	assert.Equal(t, "[redacted]", gotAlert.Event.NodeName)
	assert.Equal(t, "[redacted]", gotAlert.Event.Message)
	assert.Equal(t, "[redacted]", gotAlert.Event.Meta["node"])
	assert.Equal(t, "[redacted]", gotAlert.Event.Meta["host"])
	assert.Equal(t, "[redacted]", gotAlert.Event.Meta["username"])
	assert.Equal(t, "[redacted]", gotAlert.Event.Meta["api_token"])
	assert.Equal(t, "safe-value with-newline", gotAlert.Event.Meta["safe_key"])

	// 2. PublishMetricTick & PublishNodeStatus sanitize Name, LastXrayVersion, and LastError.
	hub.PublishMetricTick(SSEMetricTickEvent{
		TS: 1700000701,
		Nodes: []NodeMetricSummaryDTO{{
			NodeID:          1,
			Name:            "Bearer name-secret",
			LastXrayVersion: "api_key=ver-secret",
			LastError:       "Bearer err-secret",
			CPUPct:          math.Inf(1),
		}},
	})
	rawTick := string(<-client.ch)
	for _, secret := range []string{"name-secret", "ver-secret", "err-secret"} {
		assert.NotContains(t, rawTick, secret)
	}
	var gotTick SSEMetricTickEvent
	require.NoError(t, json.Unmarshal([]byte(strings.SplitN(rawTick, "data: ", 2)[1]), &gotTick))
	require.Len(t, gotTick.Nodes, 1)
	assert.Equal(t, "[redacted]", gotTick.Nodes[0].Name)
	assert.Equal(t, "[redacted]", gotTick.Nodes[0].LastXrayVersion)
	assert.Equal(t, "[redacted]", gotTick.Nodes[0].LastError)

	hub.PublishNodeStatus(SSENodeStatusEvent{
		TS:              1700000702,
		Action:          "updated",
		NodeID:          1,
		Name:            "Bearer name-secret",
		LastXrayVersion: "api_key=ver-secret",
		LastError:       "Bearer err-secret",
	})
	rawStatus := string(<-client.ch)
	for _, secret := range []string{"name-secret", "ver-secret", "err-secret"} {
		assert.NotContains(t, rawStatus, secret)
	}
	var gotStatus SSENodeStatusEvent
	require.NoError(t, json.Unmarshal([]byte(strings.SplitN(rawStatus, "data: ", 2)[1]), &gotStatus))
	assert.Equal(t, "[redacted]", gotStatus.Name)
	assert.Equal(t, "[redacted]", gotStatus.LastXrayVersion)
	assert.Equal(t, "[redacted]", gotStatus.LastError)
}

func TestEventsStreamSecurityWebhookRejectsSecretsAndRedactsMessage(t *testing.T) {
	t.Parallel()

	const webhookSecret = "sse-webhook-reg-secret"
	mockNotifier := NewMockAlertNotifier(t)
	mockNotifier.EXPECT().SendAlert(mock.Anything, mock.Anything).Return(nil).Once()

	whCfg := config.SecurityWebhookConfig{
		Enabled:         true,
		RateLimitPerMin: 30,
	}
	whCfg.SetSecret(webhookSecret)

	env := newTestEnv(t, func(cfg *Config) {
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

	// Reject credential-like node, host, and username with 400 and emit no SSE event.
	badPayloads := []map[string]any{
		{"event_type": "ssh_login", "node": "Bearer sneaky-node-secret-999", "message": "ok"},
		{"event_type": "ssh_login", "host": "api_key=host-secret", "message": "ok"},
		{"event_type": "ssh_login", "host": "edge-sec", "username": "Bearer sneaky-user-secret-888", "message": "ok"},
	}
	for _, body := range badPayloads {
		rec := env.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/webhook/security", body, nil, map[string]string{
			"Authorization": "Bearer " + webhookSecret,
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	}

	// Clean node/username with secret-like message returns 202 and redacts message on SSE wire.
	okRec := env.doReqWithHeaders(http.MethodPost, "/api/v1/alerts/webhook/security", map[string]any{
		"event_type": "ssh_login",
		"node":       "edge-sec",
		"username":   "ops",
		"message":    "Bearer msg-secret-777",
	}, nil, map[string]string{
		"Authorization": "Bearer " + webhookSecret,
	})
	require.Equal(t, http.StatusAccepted, okRec.Code)

	fr := readNextSSEFrame(t, reader)
	assert.Equal(t, SSEEventAlertTransition, fr.Event)
	assert.NotContains(t, fr.Data, "msg-secret-777")
	assert.NotContains(t, fr.Data, "sneaky-node-secret-999")
	assert.NotContains(t, fr.Data, "host-secret")
	assert.NotContains(t, fr.Data, "sneaky-user-secret-888")

	var got SSEAlertTransitionEvent
	require.NoError(t, json.Unmarshal([]byte(fr.Data), &got))
	assert.Equal(t, "[redacted]", got.Event.Message)
	assert.Equal(t, "edge-sec", got.Event.Meta["node"])
	assert.Equal(t, "ops", got.Event.Meta["username"])
}

func TestSSEHubPublishNodeTLSCertsUpdated(t *testing.T) {
	t.Parallel()

	hub := NewSSEHub(SSEHubConfig{MaxClients: 4, ClientBuffer: 8})
	client, err := hub.Subscribe()
	require.NoError(t, err)
	defer hub.Unsubscribe(client)

	hub.PublishNodeTLSCertsUpdated(42, 1700001234)
	raw := string(<-client.ch)
	assert.Contains(t, raw, "event: "+SSEEventNodeTLSCertsUpdated+"\n")
	parts := strings.SplitN(raw, "data: ", 2)
	require.Len(t, parts, 2)

	var got SSENodeTLSCertsUpdatedEvent
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(parts[1])), &got))
	assert.Equal(t, int64(42), got.NodeID)
	assert.Equal(t, int64(1700001234), got.Timestamp)
}
