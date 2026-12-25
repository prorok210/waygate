package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
)

type tgInteractiveAPIRecord struct {
	method         string
	chatID         int64
	messageID      int64
	text           string
	callbackID     string
	replyMarkup    *notify.InlineKeyboardMarkup
	allowedUpdates []string
}

type tgInteractiveMockServer struct {
	srv *httptest.Server

	mu              sync.Mutex
	calls           []tgInteractiveAPIRecord
	pendingUpd      []map[string]any
	confirmedOffset int64
	updNotify       chan struct{}
	nextMsgID       int64
}

func newTGInteractiveMockServer(t *testing.T, expectedToken string) *tgInteractiveMockServer {
	t.Helper()
	m := &tgInteractiveMockServer{
		updNotify: make(chan struct{}, 32),
		nextMsgID: 100,
	}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/bot" + expectedToken + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		method := strings.TrimPrefix(r.URL.Path, prefix)
		w.Header().Set("Content-Type", "application/json")

		switch method {
		case "getUpdates":
			m.handleGetUpdates(w, r)
		case "answerCallbackQuery":
			var req struct {
				CallbackQueryID string `json:"callback_query_id"`
				Text            string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			m.mu.Lock()
			m.calls = append(m.calls, tgInteractiveAPIRecord{method: method, callbackID: req.CallbackQueryID, text: req.Text})
			m.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		case "sendMessage", "editMessageText", "editMessageReplyMarkup":
			var req struct {
				ChatID      int64                        `json:"chat_id"`
				MessageID   int64                        `json:"message_id"`
				Text        string                       `json:"text"`
				ReplyMarkup *notify.InlineKeyboardMarkup `json:"reply_markup"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			m.mu.Lock()
			m.nextMsgID++
			msgID := m.nextMsgID
			m.calls = append(m.calls, tgInteractiveAPIRecord{
				method:      method,
				chatID:      req.ChatID,
				messageID:   req.MessageID,
				text:        req.Text,
				replyMarkup: req.ReplyMarkup,
			})
			m.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true,
				"result": map[string]any{
					"message_id": msgID,
					"date":       time.Now().UTC().Unix(),
					"chat":       map[string]any{"id": req.ChatID},
				},
			})
		default:
			http.Error(w, "unknown method", http.StatusNotFound)
		}
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *tgInteractiveMockServer) handleGetUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Offset         int64    `json:"offset"`
		AllowedUpdates []string `json:"allowed_updates"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	m.mu.Lock()
	if req.Offset > m.confirmedOffset {
		m.confirmedOffset = req.Offset
	}
	m.calls = append(m.calls, tgInteractiveAPIRecord{method: "getUpdates", allowedUpdates: append([]string(nil), req.AllowedUpdates...)})
	m.mu.Unlock()

	peekPending := func() []map[string]any {
		m.mu.Lock()
		defer m.mu.Unlock()
		var out, keep []map[string]any
		for _, u := range m.pendingUpd {
			id, ok := u["update_id"].(int64)
			if !ok {
				continue
			}
			if id < m.confirmedOffset {
				continue
			}
			keep = append(keep, u)
			out = append(out, u)
		}
		m.pendingUpd = keep
		return out
	}

	if updates := peekPending(); len(updates) > 0 {
		if r.Context().Err() != nil {
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": updates})
		return
	}
	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		return
	case <-m.updNotify:
		if r.Context().Err() != nil {
			return
		}
		updates := peekPending()
		if updates == nil {
			updates = []map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": updates})
	case <-timer.C:
		if r.Context().Err() != nil {
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": []any{}})
	}
}

func (m *tgInteractiveMockServer) EnqueueCommand(updateID, chatID, userID int64, text string) {
	m.mu.Lock()
	m.pendingUpd = append(m.pendingUpd, map[string]any{
		"update_id": updateID,
		"message": map[string]any{
			"message_id": updateID,
			"date":       time.Now().UTC().Unix(),
			"chat":       map[string]any{"id": chatID, "type": "supergroup"},
			"from":       map[string]any{"id": userID, "is_bot": false, "username": "operator"},
			"text":       text,
		},
	})
	m.mu.Unlock()
	select {
	case m.updNotify <- struct{}{}:
	default:
	}
}

func (m *tgInteractiveMockServer) EnqueueCallback(updateID, chatID, messageID, userID int64, isBot bool, cbID, data string) {
	m.mu.Lock()
	m.pendingUpd = append(m.pendingUpd, map[string]any{
		"update_id": updateID,
		"callback_query": map[string]any{
			"id":   cbID,
			"from": map[string]any{"id": userID, "is_bot": isBot, "username": "operator"},
			"message": map[string]any{
				"message_id": messageID,
				"date":       time.Now().UTC().Unix(),
				"chat":       map[string]any{"id": chatID, "type": "supergroup"},
			},
			"data": data,
		},
	})
	m.mu.Unlock()
	select {
	case m.updNotify <- struct{}{}:
	default:
	}
}

func (m *tgInteractiveMockServer) WaitForCall(t *testing.T, timeout time.Duration, pred func(tgInteractiveAPIRecord) bool) tgInteractiveAPIRecord {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		for _, c := range m.calls {
			if pred(c) {
				m.mu.Unlock()
				return c
			}
		}
		m.mu.Unlock()
		time.Sleep(15 * time.Millisecond)
	}
	require.FailNow(t, "timed out waiting for expected Telegram API call")
	return tgInteractiveAPIRecord{}
}

func (m *tgInteractiveMockServer) WaitForOffset(t *testing.T, timeout time.Duration, minOffset int64) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		got := m.confirmedOffset
		m.mu.Unlock()
		if got >= minOffset {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	require.FailNowf(t, "timed out waiting for Telegram getUpdates offset", "wanted offset >= %d", minOffset)
}

func (m *tgInteractiveMockServer) Calls() []tgInteractiveAPIRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]tgInteractiveAPIRecord, len(m.calls))
	copy(out, m.calls)
	return out
}

func TestTelegramBotReadOnlyAndAlertMuteE2E(t *testing.T) {
	t.Parallel()
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	subPrefix := "sub-tg-e2e"

	tgToken := "test-tg-readonly-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	tgTokenFile := filepath.Join(baseDir, "telegram.token")
	require.NoError(t, os.WriteFile(tgTokenFile, []byte(tgToken+"\n"), 0o600))

	const (
		allowedChatID int64 = -1001987654321
		secondChatID  int64 = -1001987654399
		deniedChatID  int64 = 99001122
		tgUserID      int64 = 5001
	)
	mockTG := newTGInteractiveMockServer(t, tgToken)

	cfgPath := writeTestConfigFile(t, baseDir, map[string]any{
		"data_dir":             dataDir,
		"sub_base_url":         "https://sub.example.com",
		"sub_prefix":           subPrefix,
		"probe_url":            "http://198.51.100.99/ip",
		"metrics_interval_sec": 300,
		"telegram": map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedChatID},
			"allowed_user_ids": []int64{tgUserID},
		},
	})

	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--config", cfgPath}, nil, &out, &errBuf, noEnv))
	pwd := randomTestPassword(t)
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(pwd+"\n"), &out, &errBuf, noEnv))

	cfg, err := config.LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	var clockMu sync.Mutex
	curTime := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	clockFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	app, err := NewApp(cfg,
		WithListeners(adminLn, subLn),
		WithClock(clockFn),
		WithTelegramBaseURL(mockTG.srv.URL),
		WithTelegramPollTimeout(time.Second),
		WithResolveIPs(offlineTestResolver),
	)
	require.NoError(t, err)

	ctx := context.Background()
	st := app.Store()

	node := &store.Node{
		Name:             "node-eu",
		AgentAddr:        "127.0.0.1:1",
		PublicIPv4:       "198.51.100.10",
		PublicDomain:     "node-eu.example.com",
		WGIP:             "10.250.0.1",
		RealityMode:      "self_steal",
		RealitySNI:       "node-eu.example.com",
		RealityDest:      "127.0.0.1:8443",
		CoverTLSPort:     443,
		DirectPort:       14443,
		TransitPort:      14444,
		ClientTransport:  "xhttp",
		RealityPublicKey: "test-pub-key",
		RealityShortID:   "a1b2c3d4",
		Enabled:          true,
		LastSeenAt:       ptrTime(clockFn()),
		LastXrayVersion:  "1.8.24",
	}
	require.NoError(t, st.CreateNode(ctx, node))

	require.NoError(t, st.InsertMetricSample(ctx, &store.MetricSample{
		NodeID:        node.ID,
		TS:            clockFn().Unix(),
		CPUPct:        45,
		MemUsedBytes:  400 << 20,
		MemTotalBytes: 1024 << 20,
		NetRxBps:      100000,
		NetTxBps:      50000,
		DiskUsedPct:   35,
		Load1:         0.5,
		XrayUp:        true,
		ActiveUsers:   2,
	}))

	rule := &store.AlertRule{
		Name:        "High CPU",
		Metric:      metrics.MetricCPUPct,
		Operator:    metrics.OpGT,
		Threshold:   80,
		DurationSec: 0,
		Severity:    metrics.SeverityCritical,
		Enabled:     true,
	}
	require.NoError(t, st.CreateAlertRule(ctx, rule))

	sseClient, err := app.SSEHub().Subscribe()
	require.NoError(t, err)
	t.Cleanup(func() { app.SSEHub().Unsubscribe(sseClient) })

	appCtx, appCancel := context.WithCancel(ctx)
	require.NoError(t, app.Start(appCtx))
	t.Cleanup(func() {
		appCancel()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		assert.NoError(t, app.Close(shutCtx))
	})

	// 1. Verify getUpdates includes both "message" and "callback_query".
	pollCall := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "getUpdates"
	})
	assert.Equal(t, []string{"message", "callback_query"}, pollCall.allowedUpdates)

	// 2. Unauthorized chat, bot, and unlisted group user CallbackQuery must be rejected without mutating state.
	mockTG.EnqueueCallback(9, allowedChatID, 1, 9003, false, "cb-unlisted-user", "a:m:"+strconv.FormatInt(rule.ID, 10)+":1h")
	mockTG.EnqueueCallback(10, deniedChatID, 1, 9001, false, "cb-denied", "a:m:"+strconv.FormatInt(rule.ID, 10)+":1h")
	mockTG.EnqueueCallback(11, allowedChatID, 1, 9002, true, "cb-bot", "a:m:"+strconv.FormatInt(rule.ID, 10)+":1h")

	// 3. Read-only commands: /status, /nodes, /help work cleanly.
	mockTG.EnqueueCommand(12, allowedChatID, tgUserID, "/status")
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && c.chatID == allowedChatID && strings.Contains(c.text, "Cluster Status")
	})

	mockTG.EnqueueCommand(13, allowedChatID, tgUserID, "/nodes")
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && c.chatID == allowedChatID && strings.Contains(c.text, "node-eu")
	})

	// Unlisted group user was denied; rule must still be unmuted.
	unmutedRule, err := st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.Nil(t, unmutedRule.MutedUntil)
	for _, c := range mockTG.Calls() {
		assert.NotEqual(t, deniedChatID, c.chatID)
		assert.NotEqual(t, "cb-denied", c.callbackID)
		assert.NotEqual(t, "cb-bot", c.callbackID)
	}

	// 4. Removed mutating callbacks (s:t:, s:k:, c:t:) are rejected with Unsupported action.
	mockTG.EnqueueCallback(20, allowedChatID, 101, tgUserID, false, "cb-legacy-sub", "s:t:1")
	legacyAns := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-legacy-sub"
	})
	assert.Contains(t, legacyAns.text, "Unsupported")

	// Wait for the initial startup collector cycle (including persistAndEvaluateSnapshots) to finish
	// before triggering synthetic AlertEngine evaluations so the background collector never races them.
	waitForStartupMetricTick(t, sseClient, 10*time.Second)

	// 5. Alert firing -> Mute 1h callback (From.ID verified) -> muted_until persisted + audit_log -> AlertEngine suppresses notifications.
	_, err = app.AlertEngine().Evaluate(ctx, []metrics.NodeSnapshot{{
		NodeID: node.ID, NodeName: node.Name, Timestamp: clockFn().Unix(),
		Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 95,
	}})
	require.NoError(t, err)
	firingAlertMsg := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && strings.Contains(c.text, "[FIRING]") && strings.Contains(c.text, "High CPU")
	})
	require.NotNil(t, firingAlertMsg.replyMarkup)

	// /alerts command shows the live firing alert.
	mockTG.EnqueueCommand(30, allowedChatID, tgUserID, "/alerts")
	alertsMsg := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && strings.Contains(c.text, "Active Alerts") && strings.Contains(c.text, "High CPU")
	})
	assert.Contains(t, alertsMsg.text, "node-eu")

	// Mute 1h via alert inline button.
	mockTG.EnqueueCallback(40, allowedChatID, 101, tgUserID, false, "cb-alert-mute", "a:m:"+strconv.FormatInt(rule.ID, 10)+":1h")
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-alert-mute" && strings.Contains(c.text, "muted for 1h")
	})
	mutedRule, err := st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	require.NotNil(t, mutedRule.MutedUntil)
	assert.True(t, mutedRule.MutedUntil.After(clockFn()))

	// Resolve while muted -> AlertEngine must NOT send [RESOLVED] notification while muted.
	beforeNotifyCount := countSendMessagesContaining(mockTG.Calls(), "[RESOLVED]")
	mutedRule.Enabled = false
	require.NoError(t, st.UpdateAlertRule(ctx, mutedRule))
	_, err = app.AlertEngine().Evaluate(ctx, []metrics.NodeSnapshot{{
		NodeID: node.ID, NodeName: node.Name, Timestamp: clockFn().Unix(),
		Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 10,
	}})
	require.NoError(t, err)
	assert.Equal(t, beforeNotifyCount, countSendMessagesContaining(mockTG.Calls(), "[RESOLVED]"))

	// Verify audit_log entry for alert_rule.mute with Telegram actor and zero bot token leakage.
	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Actor: "telegram:" + strconv.FormatInt(tgUserID, 10), Limit: 20})
	require.NoError(t, err)
	require.NotEmpty(t, logs)
	assert.Equal(t, "alert_rule.mute", logs[0].Action)
	assert.Contains(t, logs[0].MetaJSON, `"source":"telegram"`)
	assert.NotContains(t, logs[0].MetaJSON, tgToken)

	// 6. Hot-reload Telegram settings and verify AlertMuter remains wired across reloads.
	mockTG.WaitForOffset(t, 5*time.Second, 41)
	allowedUsers := []int64{tgUserID}
	_, err = app.settingsMgr.UpdateTelegramSettings(ctx, server.UpdateTelegramSettingsRequest{
		Enabled:        true,
		AllowedChatIDs: []int64{allowedChatID, secondChatID},
		AllowedUserIDs: &allowedUsers,
		APIBaseURL:     mockTG.srv.URL,
	})
	require.NoError(t, err)

	mockTG.EnqueueCallback(50, secondChatID, 200, tgUserID, false, "cb-unmute-reload", "a:u:"+strconv.FormatInt(rule.ID, 10))
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-unmute-reload" && strings.Contains(c.text, "unmuted")
	})
	reloadedRule, err := st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	assert.Nil(t, reloadedRule.MutedUntil)
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func countSendMessagesContaining(calls []tgInteractiveAPIRecord, substr string) int {
	n := 0
	for _, c := range calls {
		if c.method == "sendMessage" && strings.Contains(c.text, substr) {
			n++
		}
	}
	return n
}

func waitForStartupMetricTick(t *testing.T, client *server.SSEClient, timeout time.Duration) {
	t.Helper()
	wantHeader := []byte("event: " + server.SSEEventMetricTick + "\n")
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case frame := <-client.Events():
			if bytes.Contains(frame, wantHeader) {
				return
			}
		case <-timer.C:
			require.FailNowf(t, "timed out waiting for startup SSE metric_tick", "timeout=%v", timeout)
		}
	}
}
