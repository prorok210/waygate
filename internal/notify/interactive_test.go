package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
)

func int64Ptr(v int64) *int64 {
	return &v
}

type recordedAPICall struct {
	method      string
	contentType string
	jsonBody    map[string]any
	photoBytes  []byte
	caption     string
	replyMarkup *InlineKeyboardMarkup
}

type mockControlProvider struct {
	mu          sync.Mutex
	calls       []string
	lastActor   TelegramActor
	overview    ClusterOverview
	nodes       []NodeSummary
	nodeDetail  NodeDetail
	points      []metrics.AggregatedPoint
	users       []UserSummary
	userDetail  UserDetail
	subDetail   SubscriptionDetail
	traffic     TrafficSummary
	chains      []ChainSummary
	chainDetail ChainDetail
	alertRules  []metrics.AlertRule
	longDetail  bool
	muteCalls   []time.Duration
}

func (m *mockControlProvider) record(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, name)
}

func (m *mockControlProvider) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func (m *mockControlProvider) ClusterOverview(context.Context) (ClusterOverview, error) {
	m.record("ClusterOverview")
	return m.overview, nil
}

func (m *mockControlProvider) ListNodes(context.Context) ([]NodeSummary, error) {
	m.record("ListNodes")
	return m.nodes, nil
}

func (m *mockControlProvider) NodeDetail(context.Context, int64) (NodeDetail, error) {
	m.record("NodeDetail")
	return m.nodeDetail, nil
}

func (m *mockControlProvider) NodeTimeseries(context.Context, int64, metrics.TimeseriesRange) ([]metrics.AggregatedPoint, error) {
	m.record("NodeTimeseries")
	return m.points, nil
}

func (m *mockControlProvider) ListUsers(context.Context, int, int) ([]UserSummary, int, error) {
	m.record("ListUsers")
	return m.users, len(m.users), nil
}

func (m *mockControlProvider) UserDetail(context.Context, int64) (UserDetail, error) {
	m.record("UserDetail")
	d := m.userDetail
	if m.longDetail {
		subs := make([]SubscriptionSummary, 25)
		for i := range subs {
			subs[i] = SubscriptionSummary{
				ID:                int64(100 + i),
				UserID:            d.User.ID,
				Username:          d.User.Username,
				Name:              fmt.Sprintf("subscription-profile-%02d-long-label", i),
				Status:            "active",
				TrafficUsedBytes:  512 << 20,
				TrafficLimitBytes: 1024 << 20,
			}
		}
		d.Subscriptions = subs
	}
	return d, nil
}

func (m *mockControlProvider) SubscriptionDetail(context.Context, int64) (SubscriptionDetail, error) {
	m.record("SubscriptionDetail")
	return m.subDetail, nil
}

func (m *mockControlProvider) ToggleSubscription(_ context.Context, actor TelegramActor, _ int64) (SubscriptionDetail, error) {
	m.mu.Lock()
	m.calls = append(m.calls, "ToggleSubscription")
	m.lastActor = actor
	if m.subDetail.Summary.Status == "active" {
		m.subDetail.Summary.Status = "disabled"
	} else {
		m.subDetail.Summary.Status = "active"
	}
	out := m.subDetail
	m.mu.Unlock()
	return out, nil
}

func (m *mockControlProvider) ResetSubscriptionTraffic(_ context.Context, actor TelegramActor, _ int64) (SubscriptionDetail, error) {
	m.mu.Lock()
	m.calls = append(m.calls, "ResetSubscriptionTraffic")
	m.lastActor = actor
	m.subDetail.Summary.TrafficUsedBytes = 0
	out := m.subDetail
	m.mu.Unlock()
	return out, nil
}

func (m *mockControlProvider) RotateSubscriptionToken(_ context.Context, actor TelegramActor, _ int64) (SubscriptionDetail, error) {
	m.mu.Lock()
	m.calls = append(m.calls, "RotateSubscriptionToken")
	m.lastActor = actor
	m.subDetail.SubURL = "https://sub.example.com/sub/rotated-tok"
	out := m.subDetail
	m.mu.Unlock()
	return out, nil
}

func (m *mockControlProvider) TrafficSummary(context.Context) (TrafficSummary, error) {
	m.record("TrafficSummary")
	return m.traffic, nil
}

func (m *mockControlProvider) ListChains(context.Context) ([]ChainSummary, error) {
	m.record("ListChains")
	return m.chains, nil
}

func (m *mockControlProvider) ChainDetail(context.Context, int64) (ChainDetail, error) {
	m.record("ChainDetail")
	return m.chainDetail, nil
}

func (m *mockControlProvider) ToggleChain(_ context.Context, actor TelegramActor, _ int64) (ChainDetail, error) {
	m.mu.Lock()
	m.calls = append(m.calls, "ToggleChain")
	m.lastActor = actor
	m.chainDetail.Summary.Enabled = !m.chainDetail.Summary.Enabled
	out := m.chainDetail
	m.mu.Unlock()
	return out, nil
}

func (m *mockControlProvider) ListAlertRules(context.Context) ([]metrics.AlertRule, error) {
	m.record("ListAlertRules")
	return m.alertRules, nil
}

func (m *mockControlProvider) MuteAlertRule(_ context.Context, actor TelegramActor, ruleID int64, dur time.Duration) error {
	m.mu.Lock()
	m.calls = append(m.calls, "MuteAlertRule")
	m.lastActor = actor
	m.muteCalls = append(m.muteCalls, dur)
	for i := range m.alertRules {
		if m.alertRules[i].ID == ruleID {
			if dur == 0 {
				m.alertRules[i].MutedUntil = nil
			} else {
				until := time.Now().UTC().Add(dur)
				m.alertRules[i].MutedUntil = &until
			}
		}
	}
	m.mu.Unlock()
	return nil
}

func newInteractiveMockTGServer(t *testing.T, notModified bool) (*httptest.Server, *[]recordedAPICall, *sync.Mutex) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []recordedAPICall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := strings.TrimPrefix(r.URL.Path, "/bot"+testBotToken+"/")
		rec := recordedAPICall{method: method, contentType: r.Header.Get("Content-Type")}
		if strings.HasPrefix(rec.contentType, "multipart/form-data") {
			if err := r.ParseMultipartForm(12 << 20); err != nil {
				t.Errorf("parse multipart: %v", err)
				http.Error(w, "bad multipart", http.StatusBadRequest)
				return
			}
			rec.caption = r.FormValue("caption")
			if rawMarkup := r.FormValue("reply_markup"); rawMarkup != "" {
				var mk InlineKeyboardMarkup
				if err := json.Unmarshal([]byte(rawMarkup), &mk); err != nil {
					t.Errorf("decode markup: %v", err)
					http.Error(w, "bad markup", http.StatusBadRequest)
					return
				}
				rec.replyMarkup = &mk
			}
			f, _, err := r.FormFile("photo")
			if err != nil {
				t.Errorf("form file: %v", err)
				http.Error(w, "missing photo", http.StatusBadRequest)
				return
			}
			rec.photoBytes, err = io.ReadAll(f)
			_ = f.Close()
			if err != nil {
				t.Errorf("read photo: %v", err)
				http.Error(w, "read photo", http.StatusBadRequest)
				return
			}
		} else {
			raw, _ := io.ReadAll(r.Body)
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &rec.jsonBody)
			}
		}
		mu.Lock()
		calls = append(calls, rec)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if notModified && (method == "editMessageText" || method == "editMessageCaption") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`))
			return
		}
		if method == "answerCallbackQuery" {
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
			return
		}
		if method == "getUpdates" {
			_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":77,"date":2500000000,"chat":{"id":-1001987654321}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls, &mu
}

func TestCallbackQueryFailClosedAuthorization(t *testing.T) {
	t.Parallel()

	srv, calls, mu := newInteractiveMockTGServer(t, false)
	ctrl := &mockControlProvider{}
	status := &fakeStatusProvider{}

	const allowedChat int64 = -1001987654321
	const deniedChat int64 = 999888777

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		Control:           ctrl,
		HTTPTimeout:       2 * time.Second,
	}, status)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()
	rejected := []Update{
		{UpdateID: 1, CallbackQuery: &CallbackQuery{
			ID: "cb-denied-chat", From: &User{ID: 10, Username: "eve"},
			Message: &Message{MessageID: 5, Chat: Chat{ID: deniedChat}}, Data: "a:m:1:1h",
		}},
		{UpdateID: 2, CallbackQuery: &CallbackQuery{
			ID: "cb-nil-msg", From: &User{ID: 10, Username: "eve"},
			Message: nil, Data: "m:home",
		}},
		{UpdateID: 3, CallbackQuery: &CallbackQuery{
			ID: "cb-nil-from", From: nil,
			Message: &Message{MessageID: 5, Chat: Chat{ID: allowedChat}}, Data: "m:home",
		}},
		{UpdateID: 4, CallbackQuery: &CallbackQuery{
			ID: "cb-bot-from", From: &User{ID: 10, IsBot: true, Username: "other_bot"},
			Message: &Message{MessageID: 5, Chat: Chat{ID: allowedChat}}, Data: "s:t:1",
		}},
	}

	for _, upd := range rejected {
		require.NoError(t, bot.HandleUpdate(ctx, upd))
	}

	assert.Equal(t, 0, ctrl.callCount(), "ControlProvider must not be invoked on unauthorized/bot/invalid CallbackQuery")
	assert.Equal(t, 0, status.totalCalls(), "StatusProvider must not be invoked on unauthorized/bot/invalid CallbackQuery")

	mu.Lock()
	assert.Empty(t, *calls, "Zero API calls (even answerCallbackQuery) allowed for unauthorized/bot/nil CallbackQuery")
	mu.Unlock()

	// Outbound methods fail closed for unauthorized chat.
	require.Error(t, bot.SendMessageWithKeyboard(ctx, deniedChat, "hi", mainMenuKeyboard()))
	require.Error(t, bot.EditMessageText(ctx, deniedChat, 1, "hi", nil))
	require.Error(t, bot.EditMessageCaption(ctx, deniedChat, 1, "hi", nil))
	require.Error(t, bot.SendPhoto(ctx, deniedChat, "x.png", []byte("png"), "cap", nil))

	mu.Lock()
	assert.Empty(t, *calls)
	mu.Unlock()
}

func TestCallbackDataGrammarValidation(t *testing.T) {
	t.Parallel()

	valid := []string{
		"m:home", "m:tc",
		"n:l:0", "n:l:12", "n:v:1", "n:v:9223372036854775807",
		"n:c:7:cpu:1h", "n:c:7:ram:6h", "n:c:7:net:24h", "n:c:7:net:7d",
		"u:l:0", "u:v:42", "u:c:42",
		"s:v:10", "s:q:10", "s:c:10", "s:t:10", "s:r:10", "s:k:10",
		"c:l:0", "c:v:3", "c:t:3",
		"a:l:0", "a:m:5:1h", "a:m:5:24h", "a:u:5",
	}
	for _, raw := range valid {
		assert.LessOrEqual(t, len(raw), maxCallbackDataBytes)
		_, err := parseCallbackData(raw)
		require.NoError(t, err, "valid callback_data %q", raw)
	}

	invalid := []string{
		"", "m", "m:home:extra", "m:unknown",
		strings.Repeat("a", 65),
		"n:l:-1", "n:l:01", "n:l:+1", "n:v:0", "n:v:-5", "n:v:05",
		"n:c:1:disk:1h", "n:c:1:cpu:30m", "n:c:0:cpu:1h",
		"u:x:1", "s:z:1", "c:x:1",
		"a:m:1:12h", "a:m:0:1h", "a:u:0", "a:l:999999",
		"m:home\n", "m:home ", "x:y:1",
	}
	for _, raw := range invalid {
		_, err := parseCallbackData(raw)
		require.Error(t, err, "invalid callback_data %q", raw)
	}
}

func TestInteractiveMenuNavigationPhotosAndTransitions(t *testing.T) {
	t.Parallel()

	srv, calls, mu := newInteractiveMockTGServer(t, false)
	now := time.Unix(2500000000, 0).UTC()
	ctrl := &mockControlProvider{
		overview: ClusterOverview{TotalNodes: 1, OnlineNodes: 1, XrayUpNodes: 1, TotalUsers: 1, ActiveUsers: 1, TotalSubscriptions: 1, ActiveSubscriptions: 1, TotalChains: 1, EnabledChains: 1, ActiveAlerts: 1, CheckedAt: now.Unix()},
		nodes:    []NodeSummary{{NodeID: 1, Name: "edge-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 25}},
		nodeDetail: NodeDetail{
			Summary: NodeSummary{NodeID: 1, Name: "edge-1", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 25, MemUsedPct: 40, DiskUsedPct: 30, ActiveUsers: 3, LastSeenUnix: now.Unix()},
			Enabled: true, PublicIPv4: "198.51.100.10", WGIP: "10.250.0.1", LastXrayVersion: "1.8.24", NetRxBps: 2048, NetTxBps: 1024,
		},
		points: []metrics.AggregatedPoint{
			{Timestamp: now.Unix() - 120, CPUPct: 20, MemUsedPct: 35, MemUsedBytes: 350 << 20, MemTotalBytes: 1000 << 20, NetRxBps: 1000, NetTxBps: 500},
			{Timestamp: now.Unix(), CPUPct: 30, MemUsedPct: 40, MemUsedBytes: 400 << 20, MemTotalBytes: 1000 << 20, NetRxBps: 2000, NetTxBps: 1000},
		},
		users: []UserSummary{{ID: 1, Username: "alice", Status: "active", SubscriptionsCount: 1, ActiveSubscriptionsCount: 1, TotalTrafficUsedBytes: 512 << 20, TotalTrafficLimitBytes: 1024 << 20}},
		userDetail: UserDetail{
			User:          UserSummary{ID: 1, Username: "alice", Status: "active", SubscriptionsCount: 1, ActiveSubscriptionsCount: 1, TotalTrafficUsedBytes: 512 << 20, TotalTrafficLimitBytes: 1024 << 20},
			Subscriptions: []SubscriptionSummary{{ID: 10, UserID: 1, Username: "alice", Name: "alice-main", Status: "active", TrafficUsedBytes: 512 << 20, TrafficLimitBytes: 1024 << 20}},
		},
		subDetail: SubscriptionDetail{
			Summary:              SubscriptionSummary{ID: 10, UserID: 1, Username: "alice", Name: "alice-main", Status: "active", TrafficUsedBytes: 512 << 20, TrafficLimitBytes: 1024 << 20},
			SubURL:               "https://sub.example.com/sub/initial-tok",
			SubBaseURLConfigured: true,
			Chains:               []string{"chain-eu"},
		},
		traffic: TrafficSummary{
			Title:           "Cluster Traffic",
			Items:           []TrafficBarItem{{Label: "alice", UsedBytes: 512 << 20, LimitBytes: 1024 << 20}},
			TotalUsedBytes:  512 << 20,
			TotalLimitBytes: 1024 << 20,
		},
		chains: []ChainSummary{{ID: 2, Name: "chain-eu", EntryPort: 443, EgressMode: "direct", Enabled: true, HopCount: 1}},
		chainDetail: ChainDetail{
			Summary: ChainSummary{ID: 2, Name: "chain-eu", EntryPort: 443, EgressMode: "direct", Enabled: true, HopCount: 1},
			Hops:    []ChainHopDetail{{HopOrder: 0, Kind: "node", NodeID: int64Ptr(1), NodeName: "edge-1", TransitFamily: "ipv4"}},
		},
		alertRules: []metrics.AlertRule{{ID: 5, Name: "High CPU", Severity: metrics.SeverityWarning, Enabled: true}},
	}

	const allowedChat int64 = -1001987654321
	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		AllowMutations:    true,
		Control:           ctrl,
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()

	// /menu sends ClusterOverview with inline keyboard.
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 1,
		Message:  &Message{MessageID: 1, Date: now.Unix(), Chat: Chat{ID: allowedChat}, From: &User{ID: 77, Username: "admin1"}, Text: "/menu"},
	}))

	// Navigate text callbacks -> editMessageText + answerCallbackQuery.
	textCallbacks := []string{"m:home", "n:l:0", "n:v:1", "u:l:0", "u:v:1", "s:v:10", "s:t:10", "s:r:10", "s:k:10", "c:l:0", "c:v:2", "c:t:2", "a:l:0", "a:m:5:1h", "a:m:5:24h", "a:u:5"}
	for i, data := range textCallbacks {
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: int64(10 + i),
			CallbackQuery: &CallbackQuery{
				ID:      fmt.Sprintf("cb-%d", i),
				From:    &User{ID: 77, Username: "admin1"},
				Message: &Message{MessageID: 77, Chat: Chat{ID: allowedChat}},
				Data:    data,
			},
		}))
	}

	// Navigate photo callbacks (all 4 charts + QR) -> sendPhoto with valid PNG.
	photoCallbacks := []string{"m:tc", "n:c:1:cpu:1h", "n:c:1:ram:6h", "n:c:1:net:24h", "u:c:1", "s:q:10", "s:c:10"}
	for i, data := range photoCallbacks {
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: int64(100 + i),
			CallbackQuery: &CallbackQuery{
				ID:      fmt.Sprintf("cb-photo-%d", i),
				From:    &User{ID: 77, Username: "admin1"},
				Message: &Message{MessageID: 77, Chat: Chat{ID: allowedChat}},
				Data:    data,
			},
		}))
	}

	// From photo message -> short text uses editMessageCaption.
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 200,
		CallbackQuery: &CallbackQuery{
			ID:   "cb-photo-back",
			From: &User{ID: 77, Username: "admin1"},
			Message: &Message{
				MessageID: 88,
				Chat:      Chat{ID: allowedChat},
				Photo:     []PhotoSize{{FileID: "f1", Width: 800, Height: 420}},
			},
			Data: "n:v:1",
		},
	}))

	// From photo message -> >1024 rune text falls back to sendMessage.
	ctrl.longDetail = true
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 201,
		CallbackQuery: &CallbackQuery{
			ID:   "cb-photo-long",
			From: &User{ID: 77, Username: "admin1"},
			Message: &Message{
				MessageID: 89,
				Chat:      Chat{ID: allowedChat},
				Photo:     []PhotoSize{{FileID: "f2", Width: 800, Height: 420}},
			},
			Data: "u:v:1",
		},
	}))

	mu.Lock()
	defer mu.Unlock()

	var photoCount, editTextCount, editCapCount, sendMsgCount int
	for _, c := range *calls {
		switch c.method {
		case "sendPhoto":
			photoCount++
			_, err := png.Decode(bytes.NewReader(c.photoBytes))
			require.NoError(t, err, "sendPhoto upload must be valid PNG")
			assert.NotNil(t, c.replyMarkup)
		case "editMessageText":
			editTextCount++
		case "editMessageCaption":
			editCapCount++
		case "sendMessage":
			sendMsgCount++
		}
	}
	assert.Equal(t, len(photoCallbacks), photoCount)
	assert.Equal(t, len(textCallbacks), editTextCount)
	assert.Equal(t, 1, editCapCount)
	assert.Equal(t, 2, sendMsgCount, "expected /menu + photo>1024 fallback sendMessage")
	assert.Equal(t, TelegramActor{ChatID: allowedChat, UserID: 77, Username: "admin1"}, ctrl.lastActor)
	assert.Equal(t, []time.Duration{time.Hour, 24 * time.Hour, 0}, ctrl.muteCalls)
}

func TestMessageNotModifiedBenignAndAllowedUpdatesAndSendAlertButtons(t *testing.T) {
	t.Parallel()

	srv, calls, mu := newInteractiveMockTGServer(t, true)
	const allowedChat int64 = -1001987654321

	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		AllowMutations:    true,
		HTTPTimeout:       2 * time.Second,
		PollTimeout:       1 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()
	require.NoError(t, bot.EditMessageText(ctx, allowedChat, 10, "same", nil))
	require.NoError(t, bot.EditMessageCaption(ctx, allowedChat, 10, "same", nil))

	_, err = bot.GetUpdates(ctx, 0)
	require.NoError(t, err)

	// Firing alert includes Mute 1h / Mute 24h; resolved alert omits reply_markup.
	require.NoError(t, bot.SendAlert(ctx, metrics.AlertEvent{
		RuleID: 9, RuleName: "High Load", State: metrics.AlertStateFiring, Severity: metrics.SeverityCritical,
	}))
	require.NoError(t, bot.SendAlert(ctx, metrics.AlertEvent{
		RuleID: 9, RuleName: "High Load", State: metrics.AlertStateResolved, Severity: metrics.SeverityCritical,
	}))

	mu.Lock()
	defer mu.Unlock()

	var getUpdCall, firingAlertCall, resolvedAlertCall *recordedAPICall
	for i := range *calls {
		c := &(*calls)[i]
		if c.method == "getUpdates" {
			getUpdCall = c
		}
		if c.method == "sendMessage" {
			if txt, _ := c.jsonBody["text"].(string); strings.Contains(txt, "[FIRING]") {
				firingAlertCall = c
			} else if strings.Contains(txt, "[RESOLVED]") {
				resolvedAlertCall = c
			}
		}
	}
	require.NotNil(t, getUpdCall)
	assert.Equal(t, []any{"message", "callback_query"}, getUpdCall.jsonBody["allowed_updates"])

	require.NotNil(t, firingAlertCall)
	assert.NotNil(t, firingAlertCall.jsonBody["reply_markup"], "firing alert must include mute inline buttons")
	rawMarkup, _ := json.Marshal(firingAlertCall.jsonBody["reply_markup"])
	assert.Contains(t, string(rawMarkup), "a:m:9:1h")
	assert.Contains(t, string(rawMarkup), "a:m:9:24h")

	require.NotNil(t, resolvedAlertCall)
	assert.Nil(t, resolvedAlertCall.jsonBody["reply_markup"], "resolved alert must not include mute inline buttons")
}

func TestBotTokenRedactionOnInteractiveMethodsAndEmptyRoleFormatting(t *testing.T) {
	t.Parallel()

	echoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"ok":false,"error_code":401,"description":"bad /bot%s/sendPhoto %s"}`, testBotToken, testBotToken)
	}))
	defer echoSrv.Close()

	const allowedChat int64 = 100
	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           echoSrv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()
	for _, err := range []error{
		bot.SendPhoto(ctx, allowedChat, "chart.png", []byte("pngdata"), "cap", nil),
		bot.EditMessageText(ctx, allowedChat, 1, "text", nil),
		bot.EditMessageCaption(ctx, allowedChat, 1, "cap", nil),
		bot.AnswerCallbackQuery(ctx, "cb1", "ok", false),
	} {
		require.Error(t, err)
		assert.NotContains(t, err.Error(), testBotToken)
	}

	// Empty NodeSummary.Role omits (unknown) while non-empty Role preserves existing rendering.
	out := formatNodes([]NodeSummary{
		{NodeID: 1, Name: "node-a", Role: "", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true},
		{NodeID: 2, Name: "exit-b", Role: "exit", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true},
	})
	assert.NotContains(t, out, "unknown")
	assert.Contains(t, out, "<b>node-a</b> [<b>UP</b>]")
	assert.Contains(t, out, "<b>exit-b</b> (<code>exit</code>) [<b>UP</b>]")
}

func TestAlertsMenuShowsActiveAlertsAndDegradedModeFallback(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC().Truncate(time.Second)
	nodeID := int64(1)
	firingAlert := metrics.AlertEvent{
		ID:       42,
		RuleID:   5,
		RuleName: "High CPU",
		NodeID:   &nodeID,
		NodeName: "edge-1",
		State:    metrics.AlertStateFiring,
		Severity: metrics.SeverityCritical,
		Value:    94.5,
		Message:  "cpu_pct > 80 on 198.51.100.10",
		FiredAt:  now,
	}

	t.Run("active_alerts_rendered_on_list_and_mute", func(t *testing.T) {
		t.Parallel()
		srv, calls, mu := newInteractiveMockTGServer(t, false)
		ctrl := &mockControlProvider{
			overview:   ClusterOverview{ActiveAlerts: 1, CheckedAt: now.Unix()},
			alertRules: []metrics.AlertRule{{ID: 5, Name: "High CPU", Severity: metrics.SeverityCritical, Enabled: true}},
		}
		status := &fakeStatusProvider{
			alerts: []metrics.AlertEvent{firingAlert},
		}

		const allowedChat int64 = -1001987654321
		bot, err := NewTelegramBot(TelegramConfig{
			Token:             testBotToken,
			BaseURL:           srv.URL,
			AllowLoopbackHTTP: true,
			AllowedChatIDs:    []int64{allowedChat},
			AllowMutations:    true,
			Control:           ctrl,
			HTTPTimeout:       2 * time.Second,
		}, status)
		require.NoError(t, err)
		defer bot.CloseIdleConnections()

		ctx := context.Background()
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: 1,
			CallbackQuery: &CallbackQuery{
				ID:      "cb-alerts-list",
				From:    &User{ID: 77, Username: "admin1"},
				Message: &Message{MessageID: 77, Chat: Chat{ID: allowedChat}},
				Data:    "a:l:0",
			},
		}))
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: 2,
			CallbackQuery: &CallbackQuery{
				ID:      "cb-alerts-mute",
				From:    &User{ID: 77, Username: "admin1"},
				Message: &Message{MessageID: 77, Chat: Chat{ID: allowedChat}},
				Data:    "a:m:5:1h",
			},
		}))

		mu.Lock()
		defer mu.Unlock()
		var editTexts []string
		for _, c := range *calls {
			if c.method == "editMessageText" {
				txt, _ := c.jsonBody["text"].(string)
				editTexts = append(editTexts, txt)
			}
		}
		require.Len(t, editTexts, 2)
		for _, txt := range editTexts {
			assert.Contains(t, txt, "Active Alerts (1)")
			assert.Contains(t, txt, "High CPU")
			assert.Contains(t, txt, "edge-1")
			assert.Contains(t, txt, "Alert Rules")
			assert.NotContains(t, txt, "No active firing alerts.")
		}
		assert.Contains(t, editTexts[1], "muted until")
	})

	t.Run("degraded_nil_or_error_status_never_claims_no_active_alerts", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name   string
			status StatusProvider
		}{
			{name: "nil_status", status: nil},
			{name: "error_status", status: &fakeStatusProvider{alertsErr: fmt.Errorf("db timeout")}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				srv, calls, mu := newInteractiveMockTGServer(t, false)
				ctrl := &mockControlProvider{
					overview:   ClusterOverview{ActiveAlerts: 2, CheckedAt: now.Unix()},
					alertRules: []metrics.AlertRule{{ID: 5, Name: "High CPU", Severity: metrics.SeverityCritical, Enabled: true}},
				}
				const allowedChat int64 = -1001987654321
				bot, err := NewTelegramBot(TelegramConfig{
					Token:             testBotToken,
					BaseURL:           srv.URL,
					AllowLoopbackHTTP: true,
					AllowedChatIDs:    []int64{allowedChat},
					Control:           ctrl,
					HTTPTimeout:       2 * time.Second,
				}, tc.status)
				require.NoError(t, err)
				defer bot.CloseIdleConnections()

				require.NoError(t, bot.HandleUpdate(context.Background(), Update{
					UpdateID: 1,
					CallbackQuery: &CallbackQuery{
						ID:      "cb-alerts-degraded",
						From:    &User{ID: 77, Username: "admin1"},
						Message: &Message{MessageID: 77, Chat: Chat{ID: allowedChat}},
						Data:    "a:l:0",
					},
				}))

				mu.Lock()
				var txt string
				for _, c := range *calls {
					if c.method == "editMessageText" {
						txt, _ = c.jsonBody["text"].(string)
					}
				}
				mu.Unlock()
				assert.Contains(t, txt, "Active Alerts (2)")
				assert.Contains(t, txt, "currently unavailable")
				assert.NotContains(t, txt, "No active firing alerts.")
			})
		}

		noCount := formatAlertsMenu(nil, false, 0, nil, now, 0, menuPageSize)
		assert.Contains(t, noCount, "currently unavailable")
		assert.NotContains(t, noCount, "No active firing alerts.")
	})
}

type pagedUsersControlProvider struct {
	*mockControlProvider
}

func (p *pagedUsersControlProvider) ListUsers(_ context.Context, offset, limit int) ([]UserSummary, int, error) {
	p.record("ListUsers")
	total := len(p.users)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []UserSummary{}, total, nil
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return p.users[offset:end], total, nil
}

func TestPaginationClampingAndStaleUsersPage(t *testing.T) {
	t.Parallel()

	nodes := make([]NodeSummary, 7)
	for i := range nodes {
		nodes[i] = NodeSummary{NodeID: int64(i + 1), Name: fmt.Sprintf("node-%d", i+1), Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true}
	}
	assert.Contains(t, formatNodesPage(nodes, 9, 5), "<b>Nodes</b> (page 2/2, total 7)")
	nKb := nodesListKeyboard(nodes, 9, 5)
	rawNKb, err := json.Marshal(nKb)
	require.NoError(t, err)
	assert.Contains(t, string(rawNKb), `"callback_data":"n:l:0"`)
	assert.Contains(t, string(rawNKb), `"callback_data":"n:l:1"`)
	assert.NotContains(t, string(rawNKb), `"callback_data":"n:l:8"`)
	assert.NotContains(t, string(rawNKb), `"callback_data":"n:l:9"`)

	chains := make([]ChainSummary, 6)
	for i := range chains {
		chains[i] = ChainSummary{ID: int64(i + 1), Name: fmt.Sprintf("chain-%d", i+1), EntryPort: 443 + i, EgressMode: "direct", Enabled: true, HopCount: 1}
	}
	assert.Contains(t, formatChainsPage(chains, 5, 5), "<b>Chains</b> (page 2/2, total 6)")
	cKb := chainsListKeyboard(chains, 5, 5)
	rawCKb, err := json.Marshal(cKb)
	require.NoError(t, err)
	assert.Contains(t, string(rawCKb), `"callback_data":"c:l:0"`)
	assert.Contains(t, string(rawCKb), `"callback_data":"c:l:1"`)
	assert.NotContains(t, string(rawCKb), `"callback_data":"c:l:5"`)

	now := time.Unix(2500000000, 0).UTC()
	rules := make([]metrics.AlertRule, 6)
	for i := range rules {
		rules[i] = metrics.AlertRule{ID: int64(i + 1), Name: fmt.Sprintf("rule-%d", i+1), Severity: metrics.SeverityWarning, Enabled: true}
	}
	assert.Contains(t, formatAlertsMenu(nil, true, 0, rules, now, 7, 5), "<b>Alert Rules</b> (page 2/2)")
	aKb := alertsMenuKeyboard(rules, now, 7, 5, true)
	rawAKb, err := json.Marshal(aKb)
	require.NoError(t, err)
	assert.Contains(t, string(rawAKb), `"callback_data":"a:l:0"`)
	assert.Contains(t, string(rawAKb), `"callback_data":"a:l:1"`)
	assert.NotContains(t, string(rawAKb), `"callback_data":"a:l:7"`)

	// Direct formatUsersPage / usersListKeyboard when total > 0 && len(users) == 0 on stale page.
	staleText := formatUsersPage(nil, 6, 5, 5)
	assert.Contains(t, staleText, "<b>Users</b> (page 2/2, total 6)")
	assert.NotContains(t, staleText, "No users configured.")
	uKb := usersListKeyboard(nil, 6, 5, 5)
	rawUKb, err := json.Marshal(uKb)
	require.NoError(t, err)
	assert.Contains(t, string(rawUKb), `"text":"Prev","callback_data":"u:l:0"`)
	assert.Contains(t, string(rawUKb), `"text":"Refresh","callback_data":"u:l:1"`)

	// Route u:l:5 when only 6 users remain -> re-queries page 1 and displays user-6 + Prev button.
	users := make([]UserSummary, 6)
	for i := range users {
		users[i] = UserSummary{ID: int64(i + 1), Username: fmt.Sprintf("user-%d", i+1), Status: "active"}
	}
	ctrl := &pagedUsersControlProvider{mockControlProvider: &mockControlProvider{users: users}}
	resp, err := routeCallback(context.Background(), ctrl, nil, TelegramActor{ChatID: 1, UserID: 1}, callbackAction{scope: "u", action: "l", page: 5}, false)
	require.NoError(t, err)
	assert.Contains(t, resp.text, "<b>Users</b> (page 2/2, total 6)")
	assert.Contains(t, resp.text, "user-6")
	rawRespKb, err := json.Marshal(resp.markup)
	require.NoError(t, err)
	assert.Contains(t, string(rawRespKb), `"text":"Prev","callback_data":"u:l:0"`)
	assert.Contains(t, string(rawRespKb), `"text":"Refresh","callback_data":"u:l:1"`)

	// Muting or unmuting a rule on page 2 (index >= menuPageSize) must keep the menu on that rule's page.
	page2Rules := make([]metrics.AlertRule, 8)
	for i := range page2Rules {
		page2Rules[i] = metrics.AlertRule{
			ID:       int64(i + 1),
			Name:     fmt.Sprintf("rule-%d", i+1),
			Severity: metrics.SeverityWarning,
			Enabled:  true,
		}
	}
	alertCtrl := &mockControlProvider{
		alertRules: page2Rules,
	}
	muteResp, err := routeCallback(context.Background(), alertCtrl, nil, TelegramActor{ChatID: 1, UserID: 1}, callbackAction{
		scope:   "a",
		action:  "m",
		id:      8,
		muteDur: time.Hour,
	}, true)
	require.NoError(t, err)
	assert.Contains(t, muteResp.text, "<b>Alert Rules</b> (page 2/2)")
	assert.Contains(t, muteResp.text, "rule-8")
	assert.Contains(t, muteResp.text, "muted until")
}

func TestMultiLineEscapeFieldHTMLTagSafety(t *testing.T) {
	t.Parallel()

	detail := NodeDetail{
		Summary: NodeSummary{NodeID: 1, Name: "edge\n<b>1</b>", Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true},
		Enabled: true,
		LastError: "dial tcp 198.51.100.1:443:\nconnect: connection refused\r\n" +
			strings.Repeat("x", 100),
	}
	rendered := formatNodeDetail(detail)
	assert.NotContains(t, rendered, "connect: connection refused\r")
	assert.NotContains(t, rendered, "198.51.100.1:443:\n")
	assert.Contains(t, rendered, "&lt;b&gt;1&lt;/b&gt;")

	// Multi-line alert rule/message combined with extra rules trimmed via fitMessageHTML preserves balanced tags.
	now := time.Unix(2500000000, 0).UTC()
	nid := int64(1)
	alert := metrics.AlertEvent{
		ID:       1,
		RuleID:   1,
		RuleName: "Multi\nLine\r\nRule",
		NodeID:   &nid,
		NodeName: "node\n1",
		State:    metrics.AlertStateFiring,
		Severity: metrics.SeverityCritical,
		Value:    99,
		Message:  "err line 1\nerr line 2\r\nerr line 3 " + strings.Repeat("a", 200),
		FiredAt:  now,
	}
	rules := make([]metrics.AlertRule, 80)
	for i := range rules {
		rules[i] = metrics.AlertRule{ID: int64(i + 1), Name: fmt.Sprintf("Rule\n%02d", i+1), Severity: metrics.SeverityWarning, Enabled: true}
	}
	fitted := formatAlertsMenu([]metrics.AlertEvent{alert}, true, 1, rules, now, 0, 80)
	assert.LessOrEqual(t, len([]rune(fitted)), maxTelegramMessageRunes)
	assert.Equal(t, strings.Count(fitted, "<b>"), strings.Count(fitted, "</b>"))
	assert.Equal(t, strings.Count(fitted, "<code>"), strings.Count(fitted, "</code>"))
}

func TestFormatChainDetailPolymorphicHops(t *testing.T) {
	t.Parallel()

	rendered := formatChainDetail(ChainDetail{
		Summary: ChainSummary{
			ID:         7,
			Name:       "poly-chain",
			EntryPort:  443,
			EgressMode: "direct",
			Enabled:    true,
			HopCount:   5,
		},
		Hops: []ChainHopDetail{
			{HopOrder: 0, Kind: "node", NodeID: int64Ptr(1), NodeName: "edge-1", TransitFamily: "ipv4"},
			{HopOrder: 1, Kind: "gateway", GatewayID: int64Ptr(10), GatewayName: "gw-ext", TransitFamily: "auto"},
			{HopOrder: 2, Kind: "gateway", GatewayID: int64Ptr(11), TransitFamily: "auto"},
			{HopOrder: 3, Kind: "gateway", TransitFamily: "auto"},
			{HopOrder: 4, Kind: "node", TransitFamily: "ipv6"},
		},
	})

	assert.Contains(t, rendered, "1. <b>edge-1</b> (<code>ipv4</code>)")
	assert.Contains(t, rendered, "2. [gw] <b>gw-ext</b> (<code>auto</code>)")
	assert.Contains(t, rendered, "3. [gw] <b>gateway-11</b> (<code>auto</code>)")
	assert.Contains(t, rendered, "4. [gw] <b>gateway</b> (<code>auto</code>)")
	assert.Contains(t, rendered, "5. <b>node</b> (<code>ipv6</code>)")
}

func TestTelegramAllowedUsersAndDefaultReadOnlyMutations(t *testing.T) {
	t.Parallel()

	srv, calls, mu := newInteractiveMockTGServer(t, false)
	now := time.Unix(2500000000, 0).UTC()
	const allowedChat int64 = -1001987654321
	const allowedUser int64 = 77
	const deniedUser int64 = 88

	// Invalid AllowedUserIDs fail closed on construction.
	_, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		AllowedUserIDs:    []int64{0},
	}, nil)
	require.Error(t, err)

	ctrl := &mockControlProvider{
		overview: ClusterOverview{ActiveAlerts: 1, CheckedAt: now.Unix()},
		subDetail: SubscriptionDetail{
			Summary: SubscriptionSummary{ID: 10, UserID: 1, Username: "alice", Name: "main", Status: "active"},
		},
		chainDetail: ChainDetail{
			Summary: ChainSummary{ID: 2, Name: "chain-eu", Enabled: true},
		},
		alertRules: []metrics.AlertRule{{ID: 5, Name: "High CPU", Severity: metrics.SeverityCritical, Enabled: true}},
	}

	// Default AllowMutations is false; AllowedUserIDs restricts senders inside allowed group chats.
	bot, err := NewTelegramBot(TelegramConfig{
		Token:             testBotToken,
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{allowedChat},
		AllowedUserIDs:    []int64{allowedUser},
		Control:           ctrl,
		HTTPTimeout:       2 * time.Second,
	}, nil)
	require.NoError(t, err)
	defer bot.CloseIdleConnections()

	ctx := context.Background()

	// Unlisted user and missing sender in an allowed chat must be silently ignored.
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 1,
		Message:  &Message{MessageID: 1, Chat: Chat{ID: allowedChat}, From: &User{ID: deniedUser, Username: "mallory"}, Text: "/menu"},
	}))
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 2,
		Message:  &Message{MessageID: 2, Chat: Chat{ID: allowedChat}, From: nil, Text: "/menu"},
	}))
	require.NoError(t, bot.HandleUpdate(ctx, Update{
		UpdateID: 3,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-denied-user",
			From:    &User{ID: deniedUser, Username: "mallory"},
			Message: &Message{MessageID: 10, Chat: Chat{ID: allowedChat}},
			Data:    "m:home",
		},
	}))
	assert.Equal(t, 0, ctrl.callCount())
	mu.Lock()
	assert.Empty(t, *calls)
	mu.Unlock()

	// Firing alert in default read-only mode omits Mute buttons.
	require.NoError(t, bot.SendAlert(ctx, metrics.AlertEvent{
		RuleID: 5, RuleName: "High CPU", State: metrics.AlertStateFiring, Severity: metrics.SeverityCritical,
	}))
	// Read-only detail views omit mutating buttons.
	for i, data := range []string{"s:v:10", "c:v:2", "a:l:0"} {
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: int64(10 + i),
			CallbackQuery: &CallbackQuery{
				ID:      fmt.Sprintf("cb-view-%d", i),
				From:    &User{ID: allowedUser, Username: "admin1"},
				Message: &Message{MessageID: 20, Chat: Chat{ID: allowedChat}},
				Data:    data,
			},
		}))
	}
	mu.Lock()
	for _, c := range *calls {
		if c.method == "sendMessage" || c.method == "editMessageText" {
			rawMarkup, _ := json.Marshal(c.jsonBody["reply_markup"])
			for _, forbidden := range []string{"s:t:", "s:r:", "s:k:", "c:t:", "a:m:", "a:u:"} {
				assert.NotContains(t, string(rawMarkup), forbidden, "read-only keyboard must omit mutating callback %s", forbidden)
			}
		}
	}
	mu.Unlock()

	// All mutating callbacks are rejected fail-closed before touching ControlProvider.
	beforeCalls := ctrl.callCount()
	for i, data := range []string{"s:t:10", "s:r:10", "s:k:10", "c:t:2", "a:m:5:1h", "a:u:5"} {
		require.NoError(t, bot.HandleUpdate(ctx, Update{
			UpdateID: int64(30 + i),
			CallbackQuery: &CallbackQuery{
				ID:      fmt.Sprintf("cb-mut-%d", i),
				From:    &User{ID: allowedUser, Username: "admin1"},
				Message: &Message{MessageID: 20, Chat: Chat{ID: allowedChat}},
				Data:    data,
			},
		}))
	}
	assert.Equal(t, beforeCalls, ctrl.callCount(), "ControlProvider must not be called when allow_mutations is false")
}
