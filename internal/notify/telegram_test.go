package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
)

const testBotToken = "test-bot-token-not-real"

type fakeStatusProvider struct {
	mu          sync.Mutex
	statusCalls int
	nodesCalls  int
	alertsCalls int
	cluster     ClusterStatus
	clusterErr  error
	nodes       []NodeSummary
	nodesErr    error
	alerts      []metrics.AlertEvent
	alertsErr   error
}

func (f *fakeStatusProvider) ClusterStatus(context.Context) (ClusterStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statusCalls++
	return f.cluster, f.clusterErr
}

func (f *fakeStatusProvider) NodesSummary(context.Context) ([]NodeSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nodesCalls++
	return f.nodes, f.nodesErr
}

func (f *fakeStatusProvider) ActiveAlerts(context.Context) ([]metrics.AlertEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alertsCalls++
	return f.alerts, f.alertsErr
}

func (f *fakeStatusProvider) totalCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statusCalls + f.nodesCalls + f.alertsCalls
}

type sentMessageRecord struct {
	ChatID                int64  `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

func TestTelegramConfigValidation(t *testing.T) {
	t.Parallel()

	badCases := []struct {
		name string
		cfg  TelegramConfig
	}{
		{"empty_token", TelegramConfig{}},
		{"token_with_slash", TelegramConfig{Token: "bad/token"}},
		{"token_with_space", TelegramConfig{Token: "bad token"}},
		{"token_with_query", TelegramConfig{Token: "bad?token"}},
		{"non_loopback_http", TelegramConfig{Token: testBotToken, BaseURL: "http://api.example.com"}},
		{"non_loopback_http_even_with_allow_loopback", TelegramConfig{Token: testBotToken, BaseURL: "http://api.example.com", AllowLoopbackHTTP: true}},
		{"loopback_http_default_rejected", TelegramConfig{Token: testBotToken, BaseURL: "http://127.0.0.1:8080"}},
		{"loopback_https_default_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://127.0.0.1"}},
		{"loopback_v6_https_default_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[::1]"}},
		{"metadata_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://169.254.169.254"}},
		{"metadata_https_rejected_even_with_allow_loopback", TelegramConfig{Token: testBotToken, BaseURL: "https://169.254.169.254", AllowLoopbackHTTP: true}},
		{"rfc1918_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://10.250.0.1"}},
		{"ula_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[fd00:db8::1]"}},
		{"v4_compat_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[::127.0.0.1]"}},
		{"v4_mapped_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[::ffff:127.0.0.1]"}},
		{"6to4_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[2002:c000:0201::1]"}},
		{"teredo_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://[2001::1]"}},
		{"obfuscated_short_loopback", TelegramConfig{Token: testBotToken, BaseURL: "https://127.1"}},
		{"obfuscated_octal_loopback", TelegramConfig{Token: testBotToken, BaseURL: "https://0177.0.0.1"}},
		{"obfuscated_hex_loopback", TelegramConfig{Token: testBotToken, BaseURL: "https://0x7f.0.0.1"}},
		{"obfuscated_metadata", TelegramConfig{Token: testBotToken, BaseURL: "https://169.254.43518"}},
		{"obfuscated_rfc1918", TelegramConfig{Token: testBotToken, BaseURL: "https://10.1"}},
		{"localhost_https_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://localhost"}},
		{"internal_suffix_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://tg.internal"}},
		{"localdomain_suffix_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://tg.localdomain"}},
		{"home_arpa_suffix_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://tg.home.arpa"}},
		{"arpa_suffix_rejected", TelegramConfig{Token: testBotToken, BaseURL: "https://1.0.0.127.in-addr.arpa"}},
		{"port_leading_plus", TelegramConfig{Token: testBotToken, BaseURL: "https://api.example.com:+443"}},
		{"port_leading_zero", TelegramConfig{Token: testBotToken, BaseURL: "https://api.example.com:0443"}},
		{"path_traversal", TelegramConfig{Token: testBotToken, BaseURL: "https://api.example.com/../secret"}},
		{"userinfo_in_url", TelegramConfig{Token: testBotToken, BaseURL: "https://user:pass@api.example.com"}},
		{"query_in_url", TelegramConfig{Token: testBotToken, BaseURL: "https://api.example.com?a=1"}},
		{"bad_scheme", TelegramConfig{Token: testBotToken, BaseURL: "file:///etc/passwd"}},
		{"negative_http_timeout", TelegramConfig{Token: testBotToken, HTTPTimeout: -time.Second}},
		{"poll_timeout_too_short", TelegramConfig{Token: testBotToken, PollTimeout: 500 * time.Millisecond}},
		{"poll_timeout_too_long", TelegramConfig{Token: testBotToken, PollTimeout: 61 * time.Second}},
		{"negative_backoff", TelegramConfig{Token: testBotToken, ErrorBackoff: -time.Second}},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewTelegramBot(tc.cfg, nil)
			require.Error(t, err, "NewTelegramBot(%s)", tc.name)
		})
	}

	// Valid defaults, public RFC 5737/3849 HTTPS, and explicit loopback HTTP for tests.
	_, err := NewTelegramBot(TelegramConfig{Token: testBotToken}, nil)
	require.NoError(t, err)
	_, err = NewTelegramBot(TelegramConfig{Token: testBotToken, BaseURL: "https://198.51.100.10:8443"}, nil)
	require.NoError(t, err)
	_, err = NewTelegramBot(TelegramConfig{Token: testBotToken, BaseURL: "http://127.0.0.1:8080", AllowLoopbackHTTP: true}, nil)
	require.NoError(t, err)
}

func TestSendAlertFormattingEscapingAndInt64Timestamps(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		sent []sentMessageRecord
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+testBotToken+"/sendMessage" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var rec sentMessageRecord
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			t.Errorf("decode sendMessage body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		sent = append(sent, rec)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":3000000001,"date":2500000000,"chat":{"id":-1001987654321}}}`))
	}))
	defer srv.Close()

	// Include a negative 64-bit supergroup chat ID and a standard chat ID, unsorted with duplicate.
	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{424242, -1001987654321, 424242},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	nodeID := int64(7)
	// Timestamp > 2^31-1 (Year 2049) to prove int64 timestamp handling.
	firedAt := time.Unix(2500000000, 0).UTC()
	resolvedAt := time.Unix(2500000300, 0).UTC()

	firingEvent := metrics.AlertEvent{
		ID:       1,
		RuleID:   10,
		RuleName: `CPU <script>alert("xss")</script> & 'quote'`,
		NodeID:   &nodeID,
		NodeName: "exit-1 <prod>",
		State:    metrics.AlertStateFiring,
		Severity: metrics.SeverityCritical,
		Value:    96.42,
		Message:  `cpu_pct > 90 on 192.0.2.10 & <bad>`,
		FiredAt:  firedAt,
	}

	require.NoError(t, bot.SendAlert(context.Background(), firingEvent))

	resolvedEvent := firingEvent
	resolvedEvent.State = metrics.AlertStateResolved
	resolvedEvent.Value = 41.25
	resolvedEvent.Message = "recovered cleanly"
	resolvedEvent.ResolvedAt = &resolvedAt

	require.NoError(t, bot.SendAlert(context.Background(), resolvedEvent))

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, sent, 4, "expected 4 sent messages (2 chats * 2 events)")
	// Sorted deterministic order: -1001987654321 first, then 424242.
	assert.Equal(t, int64(-1001987654321), sent[0].ChatID)
	assert.Equal(t, int64(424242), sent[1].ChatID)
	for _, rec := range sent {
		assert.Equal(t, "HTML", rec.ParseMode)
		assert.True(t, rec.DisableWebPagePreview)
		assert.LessOrEqual(t, len([]rune(rec.Text)), maxTelegramMessageRunes)
	}

	firingText := sent[0].Text
	assert.Contains(t, firingText, "[FIRING]")
	assert.Contains(t, firingText, "2049-03-22T04:26:40Z")
	assert.NotContains(t, firingText, "<script>")
	assert.NotContains(t, firingText, "<prod>")
	assert.NotContains(t, firingText, "<bad>")
	assert.Contains(t, firingText, "&lt;script&gt;")
	assert.Contains(t, firingText, "&amp;")

	resolvedText := sent[2].Text
	assert.Contains(t, resolvedText, "[RESOLVED]")
	assert.Contains(t, resolvedText, "2049-03-22T04:26:40Z")
	assert.Contains(t, resolvedText, "2049-03-22T04:31:40Z")

	// Adversarial oversized entity-dense alert must still fit <= 4096 runes.
	huge := FormatAlert(metrics.AlertEvent{
		RuleName: strings.Repeat(`"`, 1000),
		NodeName: strings.Repeat(`<`, 1000),
		Message:  strings.Repeat(`&`, 5000),
		State:    metrics.AlertStateFiring,
		Severity: metrics.SeverityWarning,
		FiredAt:  firedAt,
	})
	assert.LessOrEqual(t, len([]rune(huge)), maxTelegramMessageRunes)

	// Empty AllowedChatIDs fails closed.
	emptyBot, err := NewTelegramBot(TelegramConfig{Token: testBotToken, BaseURL: srv.URL, AllowLoopbackHTTP: true}, nil)
	require.NoError(t, err)
	require.ErrorIs(t, emptyBot.SendAlert(context.Background(), firingEvent), ErrNoAllowedChats)
}

func TestHandleUpdateCommandsAuthorizationAndReadOnly(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		sent []sentMessageRecord
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rec sentMessageRecord
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		sent = append(sent, rec)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":2500000000,"chat":{"id":1001}}}`))
	}))
	defer srv.Close()

	nodeID := int64(2)
	provider := &fakeStatusProvider{
		cluster: ClusterStatus{
			TotalNodes:   2,
			OnlineNodes:  2,
			XrayUpNodes:  1,
			ActiveUsers:  15,
			ActiveAlerts: 1,
			CheckedAt:    2500000000,
		},
		nodes: []NodeSummary{
			{
				NodeID: 1, Name: "exit-1 <main>", Role: "exit",
				Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true,
				CPUPct: 22.5, MemUsedPct: 45.0, DiskUsedPct: 31.2, ActiveUsers: 10,
				LastSeenUnix: 2500000000,
			},
			{
				NodeID: 2, Name: "relay-1", Role: "relay",
				Reachable: true, XrayUp: false, TransitOK: true, IPHealthy: true,
				CPUPct: 12.0, MemUsedPct: 30.0, DiskUsedPct: 20.0, ActiveUsers: 5,
				LastSeenUnix: 2500000000,
			},
		},
		alerts: []metrics.AlertEvent{
			{
				ID: 9, RuleID: 3, RuleName: "Xray Down", NodeID: &nodeID, NodeName: "relay-1",
				State: metrics.AlertStateFiring, Severity: metrics.SeverityCritical,
				Value: 1, Message: "xray process stopped on 198.51.100.2",
				FiredAt: time.Unix(2500000000, 0).UTC(),
			},
		},
	}

	const allowedChat int64 = -1001987654321
	const unauthorizedChat int64 = 999888777

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		BotUsername:       "waygate_test_bot",
		AllowedChatIDs:    []int64{allowedChat},
		HTTPTimeout:       2 * time.Second,
	}, provider)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()

	// 1. Unauthorized chat MUST be silently ignored: 0 messages sent, 0 provider calls.
	for _, cmd := range []string{"/start", "/help", "/status", "/nodes", "/alerts"} {
		err := bot.HandleUpdate(ctx, Update{
			UpdateID: 1,
			Message: &Message{
				MessageID: 1,
				Date:      2500000000,
				Chat:      Chat{ID: unauthorizedChat},
				Text:      cmd,
			},
		})
		require.NoError(t, err, "unauthorized %s", cmd)
	}
	assert.Equal(t, 0, provider.totalCalls(), "StatusProvider must not be called for unauthorized chat")
	mu.Lock()
	assert.Empty(t, sent, "unauthorized chat must receive 0 replies")
	mu.Unlock()

	// Direct SendMessage to unauthorized chat also fails closed.
	require.Error(t, bot.SendMessage(ctx, unauthorizedChat, "nope"), "SendMessage to unauthorized chat must fail closed")

	// 2. Non-command text, bot messages, and commands for @other_bot are silently ignored.
	ignoredUpdates := []Update{
		{UpdateID: 2, Message: nil},
		{UpdateID: 3, Message: &Message{Chat: Chat{ID: allowedChat}, Text: "plain chat message"}},
		{UpdateID: 4, Message: &Message{Chat: Chat{ID: allowedChat}, From: &User{ID: 5, IsBot: true}, Text: "/status"}},
		{UpdateID: 5, Message: &Message{Chat: Chat{ID: allowedChat}, Text: "/status@other_bot"}},
	}
	for _, upd := range ignoredUpdates {
		require.NoError(t, bot.HandleUpdate(ctx, upd), "ignored update %d", upd.UpdateID)
	}
	mu.Lock()
	assert.Empty(t, sent, "ignored updates must produce 0 messages")
	mu.Unlock()

	// 3. All 5 read-only commands + @botname suffix + unknown/mutating command rejection.
	cmdTests := []struct {
		text     string
		contains []string
	}{
		{"/start", []string{"Waygate Monitoring Bot", "/status", "/nodes", "/alerts"}},
		{"/help@waygate_test_bot", []string{"Available Read-Only Commands", "/status"}},
		{"/status@WAYGATE_TEST_BOT", []string{"Cluster Status", "2/2", "1/2", "Active users: <code>15</code>", "2049-03-22T04:26:40Z"}},
		{"/nodes", []string{"exit-1 &lt;main&gt;", "[<b>UP</b>]", "relay-1", "[<b>DEGRADED</b>]", "Xray: <code>fail</code>"}},
		{"/alerts@waygate_test_bot", []string{"Active Alerts (1)", "Xray Down", "relay-1", "198.51.100.2"}},
		{"/restart exit-1", []string{"Unknown command", "read-only"}},
	}

	for i, tc := range cmdTests {
		err := bot.HandleUpdate(ctx, Update{
			UpdateID: int64(10 + i),
			Message: &Message{
				MessageID: int64(10 + i),
				Date:      2500000000,
				Chat:      Chat{ID: allowedChat},
				Text:      tc.text,
			},
		})
		require.NoError(t, err, "HandleUpdate(%q)", tc.text)
	}

	mu.Lock()
	require.Len(t, sent, len(cmdTests))
	for i, tc := range cmdTests {
		got := sent[i].Text
		for _, want := range tc.contains {
			assert.Contains(t, got, want, "command %q", tc.text)
		}
	}
	mu.Unlock()

	// 4. Provider error must NOT leak internal error details into Telegram chat.
	provider.mu.Lock()
	provider.clusterErr = errors.New("sqlite internal secret path /var/lib/waygate/waygate.db")
	provider.mu.Unlock()

	err = bot.HandleUpdate(ctx, Update{
		UpdateID: 99,
		Message:  &Message{Chat: Chat{ID: allowedChat}, Text: "/status"},
	})
	require.Error(t, err, "expected provider error to be returned to caller")
	mu.Lock()
	lastReply := sent[len(sent)-1].Text
	mu.Unlock()
	assert.NotContains(t, lastReply, "sqlite")
	assert.NotContains(t, lastReply, "waygate.db")
}

func TestRunLongPollingInt64AndCleanShutdown(t *testing.T) {
	t.Parallel()

	var (
		mu          sync.Mutex
		pollOffsets []int64
		sent        []sentMessageRecord
		pollCount   atomic.Int32
	)
	const allowedChat int64 = -1001987654321

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + testBotToken + "/getUpdates":
			var req getUpdatesRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			pollOffsets = append(pollOffsets, req.Offset)
			mu.Unlock()

			n := pollCount.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				// Return transient 500 to verify backoff + OnError recovery.
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"ok":false,"error_code":500,"description":"transient failure"}`))
				return
			}
			if n == 2 {
				// Return 2 updates with >2^31 int64 Date & UpdateID: one unauthorized, one authorized.
				_, _ = w.Write([]byte(`{
					"ok": true,
					"result": [
						{
							"update_id": 5000000001,
							"message": {
								"message_id": 3000000001,
								"date": 2500000000,
								"chat": {"id": 123456789},
								"text": "/status"
							}
						},
						{
							"update_id": 5000000002,
							"message": {
								"message_id": 3000000002,
								"date": 2500000010,
								"chat": {"id": -1001987654321},
								"text": "/help"
							}
						}
					]
				}`))
				return
			}
			// Subsequent polls: return empty slice and wait briefly for cancellation.
			select {
			case <-r.Context().Done():
			case <-time.After(20 * time.Millisecond):
				_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
			}
		case "/bot" + testBotToken + "/sendMessage":
			var rec sentMessageRecord
			_ = json.NewDecoder(r.Body).Decode(&rec)
			mu.Lock()
			sent = append(sent, rec)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1,"date":2500000011,"chat":{"id":-1001987654321}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var (
		errMu    sync.Mutex
		bgErrors []error
	)
	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		HTTPTimeout:       2 * time.Second,
		PollTimeout:       1 * time.Second,
		ErrorBackoff:      10 * time.Millisecond,
		OnError: func(e error) {
			errMu.Lock()
			bgErrors = append(bgErrors, e)
			errMu.Unlock()
		},
	}, nil)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- bot.Run(ctx)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for pollCount.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()

	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(2 * time.Second):
		require.FailNow(t, "Run did not exit promptly on cancel")
	}

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, sent, 1)
	assert.Equal(t, allowedChat, sent[0].ChatID)
	assert.Contains(t, sent[0].Text, "Available Read-Only Commands")
	require.GreaterOrEqual(t, len(pollOffsets), 3)
	assert.Equal(t, int64(5000000003), pollOffsets[2])

	errMu.Lock()
	defer errMu.Unlock()
	require.NotEmpty(t, bgErrors, "expected transient 500 error to be reported via OnError")
	for _, e := range bgErrors {
		assert.NotContains(t, e.Error(), testBotToken)
	}
}

func TestBotTokenNeverLeaked(t *testing.T) {
	t.Parallel()

	assertNoToken := func(t *testing.T, label string, err error) {
		t.Helper()
		require.Error(t, err, label)
		assert.NotContains(t, err.Error(), testBotToken, "%s err.Error()", label)
		assert.NotContains(t, fmt.Sprintf("%+v", err), testBotToken, "%s %%+v", label)
		var urlErr *url.Error
		assert.NotErrorAs(t, err, &urlErr, "%s raw *url.Error leaked", label)
	}

	// 1. Struct String / GoString / slog formatting.
	cfg := TelegramConfig{
		Token:          testBotToken,
		BaseURL:        "https://api.example.com",
		AllowedChatIDs: []int64{100},
	}
	bot, err := NewTelegramBot(cfg, nil)
	require.NoError(t, err)

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	logger.Info("bot_state", "bot", bot, "cfg", cfg)

	formatted := []string{
		cfg.String(),
		fmt.Sprintf("%v", cfg),
		fmt.Sprintf("%#v", cfg),
		bot.String(),
		fmt.Sprintf("%v", bot),
		fmt.Sprintf("%#v", bot),
		logBuf.String(),
	}
	for i, s := range formatted {
		assert.NotContains(t, s, testBotToken, "formatted[%d]", i)
	}

	// 2. Connection refused (closed httptest server).
	closedSrv := httptest.NewServer(http.NotFoundHandler())
	closedURL := closedSrv.URL
	closedSrv.Close()

	closedBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           closedURL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer closedBot.CloseIdleConnections()
	assertNoToken(t, "connection_refused", closedBot.SendMessage(context.Background(), 100, "ping"))

	// 3. HTTP timeout error.
	slowSrv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(500 * time.Millisecond):
		}
	}))
	defer slowSrv.Close()

	slowBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           slowSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       50 * time.Millisecond,
	}, nil)
	require.NoError(t, err)
	defer slowBot.CloseIdleConnections()
	assertNoToken(t, "http_timeout", slowBot.SendMessage(context.Background(), 100, "ping"))

	// 4. Redirect rejected and token scrubbed.
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/leak", http.StatusFound)
	}))
	defer redirSrv.Close()

	redirBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           redirSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer redirBot.CloseIdleConnections()
	assertNoToken(t, "redirect", redirBot.SendMessage(context.Background(), 100, "ping"))

	// 5. API error response echoing token in description.
	echoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"ok":false,"error_code":401,"description":"invalid token /bot%s/sendMessage (%s)"}`, testBotToken, testBotToken)
	}))
	defer echoSrv.Close()

	echoBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           echoSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer echoBot.CloseIdleConnections()
	assertNoToken(t, "api_echo_401", echoBot.SendMessage(context.Background(), 100, "ping"))

	// 6. Oversized response body fails closed.
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxSendResponseBytes+128))
	}))
	defer bigSrv.Close()

	bigBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           bigSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bigBot.CloseIdleConnections()
	assertNoToken(t, "oversized_body", bigBot.SendMessage(context.Background(), 100, "ping"))
}

func TestGetUpdatesInt64PrecisionAndLongListTruncation(t *testing.T) {
	t.Parallel()

	// Values beyond both int32 (>2^31-1) and float64 exact integer range (>2^53).
	const (
		wantUpdateID  int64 = 9007199254740993 // 2^53 + 1
		wantMessageID int64 = 3000000005
		wantDateUnix  int64 = 2500000007 // Year 2049 (> 2^31-1)
		wantChatID    int64 = -1001987654321
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"ok": true,
			"result": [{
				"update_id": %d,
				"message": {
					"message_id": %d,
					"date": %d,
					"chat": {"id": %d, "type": "supergroup"},
					"text": "/status"
				}
			}]
		}`, wantUpdateID, wantMessageID, wantDateUnix, wantChatID)
	}))
	defer srv.Close()

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{wantChatID},
		HTTPTimeout:       2 * time.Second,
		PollTimeout:       1 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	updates, err := bot.GetUpdates(context.Background(), 0)
	require.NoError(t, err)
	require.Len(t, updates, 1)
	require.NotNil(t, updates[0].Message)
	u := updates[0]
	assert.Equal(t, wantUpdateID, u.UpdateID)
	assert.Equal(t, wantMessageID, u.Message.MessageID)
	assert.Equal(t, wantDateUnix, u.Message.Date)
	assert.Equal(t, wantChatID, u.Message.Chat.ID)

	// Empty and oversized /nodes and /alerts formatting stay valid and <= 4096 runes.
	assert.Contains(t, formatNodes(nil), "No nodes configured.")
	assert.Contains(t, formatAlerts(nil), "No active alerts.")

	manyNodes := make([]NodeSummary, 80)
	for i := range manyNodes {
		manyNodes[i] = NodeSummary{
			NodeID: int64(i + 1), Name: fmt.Sprintf("relay-%02d", i+1), Role: "relay",
			Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true,
			LastSeenUnix: wantDateUnix,
		}
	}
	nodesOut := formatNodes(manyNodes)
	assert.LessOrEqual(t, len([]rune(nodesOut)), maxTelegramMessageRunes)
	assert.Contains(t, nodesOut, "more node(s)")

	manyAlerts := make([]metrics.AlertEvent, 80)
	for i := range manyAlerts {
		nid := int64(i + 1)
		manyAlerts[i] = metrics.AlertEvent{
			ID: int64(i + 1), RuleID: 1, RuleName: "High CPU", NodeID: &nid,
			NodeName: fmt.Sprintf("relay-%02d", i+1), State: metrics.AlertStateFiring,
			Severity: metrics.SeverityCritical, Value: 95.0,
			Message: "cpu threshold exceeded on 203.0.113.10",
			FiredAt: time.Unix(wantDateUnix, 0).UTC(),
		}
	}
	alertsOut := formatAlerts(manyAlerts)
	assert.LessOrEqual(t, len([]rune(alertsOut)), maxTelegramMessageRunes)
	assert.Contains(t, alertsOut, "more alert(s)")
}

func TestTelegramTransportNoProxyAndDialTimeDNSRebindingGuard(t *testing.T) {
	t.Parallel()

	// 1. Both apiClient and pollClient transports MUST disable environment proxies (Proxy == nil).
	bot, err := NewTelegramBot(TelegramConfig{
		Token:          testBotToken,
		BaseURL:        "https://api.example.com",
		AllowedChatIDs: []int64{100},
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	apiTr, ok := bot.apiClient.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, apiTr.Proxy, "apiClient transport Proxy must be nil")
	pollTr, ok := bot.pollClient.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, pollTr.Proxy, "pollClient transport Proxy must be nil")

	// 2. Dial-time DNS rebinding: ANY resolved non-public IP MUST fail closed before dialing!
	rebindCases := []struct {
		name string
		ips  []netip.Addr
	}{
		{"loopback_v4", []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{"metadata_v4", []netip.Addr{netip.MustParseAddr("169.254.169.254")}},
		{"rfc1918_v4", []netip.Addr{netip.MustParseAddr("10.250.0.1")}},
		{"ula_v6", []netip.Addr{netip.MustParseAddr("fd00:db8::1")}},
		{"mixed_public_and_loopback", []netip.Addr{netip.MustParseAddr("198.51.100.10"), netip.MustParseAddr("127.0.0.1")}},
		{"v4_mapped_loopback", []netip.Addr{netip.MustParseAddr("::ffff:127.0.0.1")}},
		{"siit_v4_translated", []netip.Addr{netip.MustParseAddr("::ffff:0:192.0.2.1")}},
		{"6to4_v6", []netip.Addr{netip.MustParseAddr("2002:c000:0201::1")}},
		{"teredo_v6", []netip.Addr{netip.MustParseAddr("2001::1")}},
		{"empty_dns", nil},
	}

	for _, tc := range rebindCases {
		t.Run("rebind_"+tc.name, func(t *testing.T) {
			t.Parallel()
			dialFn := newSafeDialContext(false, func(_ context.Context, _, _ string) ([]netip.Addr, error) {
				return tc.ips, nil
			})
			conn, err := dialFn(context.Background(), "tcp", "rebind.example.com:443")
			if conn != nil {
				_ = conn.Close()
			}
			require.Error(t, err, "case %s: expected dial-time SSRF rejection", tc.name)
		})
	}

	// 3. End-to-end SendMessage against a public FQDN whose DNS rebinds to loopback MUST fail closed
	// without hitting loopback or leaking the bot token.
	var hits atomic.Int32
	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer localSrv.Close()

	rebindBot, err := NewTelegramBot(TelegramConfig{
		Token:          testBotToken,
		BaseURL:        "https://rebind.example.com",
		AllowedChatIDs: []int64{100},
		HTTPTimeout:    2 * time.Second,
		lookupNetIP: func(_ context.Context, _, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	}, nil)
	require.NoError(t, err)
	defer rebindBot.CloseIdleConnections()

	sendErr := rebindBot.SendMessage(context.Background(), 100, "hello")
	require.Error(t, sendErr, "expected DNS-rebound SendMessage to fail closed")
	assert.NotContains(t, sendErr.Error(), testBotToken)
	assert.Equal(t, int32(0), hits.Load(), "rebound request must not hit local server")
}

func TestSendTestNotificationMultiChatEmptyAndFailure(t *testing.T) {
	t.Parallel()

	// 1. Success across multiple chats (including negative 64-bit supergroup ID, sorted deterministic order).
	var (
		mu   sync.Mutex
		sent []sentMessageRecord
	)
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+testBotToken+"/sendMessage" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var rec sentMessageRecord
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		sent = append(sent, rec)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":101,"date":2500000000,"chat":{"id":42}}}`))
	}))
	defer okSrv.Close()

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           okSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{424242, -1001987654321, 424242},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	count, err := bot.SendTestNotification(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	mu.Lock()
	require.Len(t, sent, 2)
	assert.Equal(t, int64(-1001987654321), sent[0].ChatID)
	assert.Equal(t, int64(424242), sent[1].ChatID)
	wantText := "<b>Waygate</b>\nTest notification: Telegram alerts are configured and reachable."
	for _, rec := range sent {
		assert.Equal(t, wantText, rec.Text)
		assert.Equal(t, "HTML", rec.ParseMode)
		assert.True(t, rec.DisableWebPagePreview)
	}
	mu.Unlock()

	// 2. Empty allowlist fails closed with (0, ErrNoAllowedChats).
	emptyBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           okSrv.URL,
		AllowLoopbackHTTP: true,
	}, nil)
	require.NoError(t, err)
	defer emptyBot.CloseIdleConnections()

	n, err := emptyBot.SendTestNotification(context.Background())
	require.ErrorIs(t, err, ErrNoAllowedChats)
	assert.Equal(t, 0, n)

	var nilBot *TelegramBot
	n, err = nilBot.SendTestNotification(context.Background())
	require.ErrorIs(t, err, ErrNoAllowedChats)
	assert.Equal(t, 0, n)

	// 3. Partial and complete delivery failures return accurate sentCount and sanitized errors (no token leak).
	partialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rec sentMessageRecord
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if rec.ChatID == 200 {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by user /bot` + testBotToken + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":102,"date":2500000000,"chat":{"id":100}}}`))
	}))
	defer partialSrv.Close()

	partialBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           partialSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100, 200},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer partialBot.CloseIdleConnections()

	partialCount, partialErr := partialBot.SendTestNotification(context.Background())
	require.Error(t, partialErr)
	assert.Equal(t, 1, partialCount)
	assert.NotContains(t, partialErr.Error(), testBotToken)

	// Complete delivery failure (unreachable server).
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	failURL := failSrv.URL
	failSrv.Close()

	failBot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           failURL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100, 200},
		HTTPTimeout:       time.Second,
	}, nil)
	require.NoError(t, err)
	defer failBot.CloseIdleConnections()

	failCount, failErr := failBot.SendTestNotification(context.Background())
	require.Error(t, failErr)
	assert.Equal(t, 0, failCount)
	assert.NotContains(t, failErr.Error(), testBotToken)

	// Canceled context fails closed cleanly.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	n, err = bot.SendTestNotification(canceledCtx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 0, n)
}

func TestSanitizeStringControlCharsLengthCapAndTokenRedaction(t *testing.T) {
	t.Parallel()

	const tok = "123456:ABC-DEF_secret+token"

	// 1. Strips ASCII control chars (<0x20, 0x7f) and Unicode line separators (\u2028, \u2029),
	//    collapsing consecutive spaces while preserving full bot token redaction.
	raw := "\x00\tBad Request:\r\nforged\x1fline\x7f\u2028next\u2029path /bot" + tok + "/sendMessage raw=" + tok + " esc=" + url.QueryEscape(tok) + "  "
	got := sanitizeString(raw, tok)
	assert.NotContains(t, got, tok)
	assert.NotContains(t, got, url.QueryEscape(tok))
	assert.NotContains(t, got, url.PathEscape(tok))
	for _, r := range got {
		assert.False(t, r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029', "retained control rune %U in %q", r, got)
	}
	assert.NotContains(t, got, "  ")
	assert.False(t, strings.HasPrefix(got, " "))
	assert.False(t, strings.HasSuffix(got, " "))
	assert.Contains(t, got, "Bad Request: forged line next path /bot[REDACTED]/sendMessage raw=[REDACTED]")

	// 2. Control-char-only input reduces to empty string.
	assert.Empty(t, sanitizeString("\x00\r\n\t\x7f\u2028\u2029", tok))

	// 3. Length cap to 256 runes works cleanly on multi-byte UTF-8 and NEVER leaks a partial token
	//    straddling the 256-rune boundary.
	boundaryInput := strings.Repeat("я", 250) + tok + strings.Repeat("z", 100)
	capped := sanitizeString(boundaryInput, tok)
	assert.True(t, utf8.ValidString(capped))
	assert.LessOrEqual(t, utf8.RuneCountInString(capped), maxSanitizedRunes)
	assert.NotContains(t, capped, "123456")
	assert.NotContains(t, capped, tok)

	// 4. End-to-end Telegram API error description strips control chars, caps length, and redacts token.
	evilDesc := "line1\r\nline2\u2028line3\u2029/bot" + testBotToken + " " + strings.Repeat("x", 400)
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		desc := evilDesc
		if mode.Load() == 1 {
			desc = "\r\n\t\u2028\u2029"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          false,
			"error_code":  400,
			"description": desc,
		})
	}))
	defer srv.Close()

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{100},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	sendErr := bot.SendMessage(context.Background(), 100, "hello")
	require.Error(t, sendErr)
	msg := sendErr.Error()
	assert.NotContains(t, msg, testBotToken)
	for _, r := range msg {
		assert.False(t, r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029', "API error retained control rune %U: %q", r, msg)
	}
	const prefix = "telegram sendMessage: http 400: "
	assert.True(t, strings.HasPrefix(msg, prefix), "unexpected error prefix: %q", msg)
	assert.LessOrEqual(t, utf8.RuneCountInString(strings.TrimPrefix(msg, prefix)), maxSanitizedRunes)

	// Control-char-only description falls back cleanly without empty trailing ": ".
	mode.Store(1)
	ctrlOnlyErr := bot.SendMessage(context.Background(), 100, "hello")
	require.Error(t, ctrlOnlyErr)
	assert.Contains(t, ctrlOnlyErr.Error(), "unexpected http status 400")
}

func TestFormatStatusIncludesMirrorsWithoutURLs(t *testing.T) {
	t.Parallel()

	withoutMirrors := formatStatus(ClusterStatus{
		TotalNodes:   2,
		OnlineNodes:  2,
		XrayUpNodes:  2,
		ActiveUsers:  5,
		ActiveAlerts: 0,
		CheckedAt:    2500000000,
	})
	assert.NotContains(t, withoutMirrors, "Mirrors active")

	withMirrors := formatStatus(ClusterStatus{
		TotalNodes:      2,
		OnlineNodes:     2,
		XrayUpNodes:     2,
		ActiveUsers:     5,
		ActiveAlerts:    1,
		TotalMirrors:    4,
		ActiveMirrors:   3,
		DownMirrors:     1,
		ExpiringMirrors: 2,
		CheckedAt:       2500000000,
	})
	assert.Contains(t, withMirrors, "Mirrors active: <code>3/4</code>")
	assert.Contains(t, withMirrors, "<code>1 down</code>")
	assert.Contains(t, withMirrors, "Certs &lt;14d: <code>2</code>")
	assert.NotContains(t, withMirrors, "https://")
}
