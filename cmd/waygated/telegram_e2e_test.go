package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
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
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

type tgInteractiveAPIRecord struct {
	method         string
	chatID         int64
	messageID      int64
	text           string
	caption        string
	callbackID     string
	photoBytes     []byte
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
		case "sendPhoto":
			m.handleSendPhoto(t, w, r)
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
		case "sendMessage", "editMessageText", "editMessageCaption":
			var req struct {
				ChatID      int64                        `json:"chat_id"`
				MessageID   int64                        `json:"message_id"`
				Text        string                       `json:"text"`
				Caption     string                       `json:"caption"`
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
				caption:     req.Caption,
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

	// Mirror real Telegram Bot API getUpdates semantics: drop updates confirmed by
	// offset (< confirmedOffset) and return unconfirmed updates without deleting them
	// prematurely so a canceled in-flight poll during reload can never consume an
	// update before the new bot receives and acknowledges it.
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

func (m *tgInteractiveMockServer) handleSendPhoto(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		http.Error(w, "bad multipart", http.StatusBadRequest)
		return
	}
	chatID, _ := strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
	caption := r.FormValue("caption")
	var markup *notify.InlineKeyboardMarkup
	if raw := r.FormValue("reply_markup"); raw != "" {
		var mk notify.InlineKeyboardMarkup
		if err := json.Unmarshal([]byte(raw), &mk); err == nil {
			markup = &mk
		}
	}
	f, _, err := r.FormFile("photo")
	if err != nil {
		http.Error(w, "missing photo", http.StatusBadRequest)
		return
	}
	rawPhoto, _ := io.ReadAll(f)
	_ = f.Close()

	m.mu.Lock()
	m.nextMsgID++
	msgID := m.nextMsgID
	m.calls = append(m.calls, tgInteractiveAPIRecord{
		method:      "sendPhoto",
		chatID:      chatID,
		caption:     caption,
		photoBytes:  rawPhoto,
		replyMarkup: markup,
	})
	m.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true,
		"result": map[string]any{
			"message_id": msgID,
			"date":       time.Now().UTC().Unix(),
			"chat":       map[string]any{"id": chatID},
		},
	})
}

func (m *tgInteractiveMockServer) EnqueueCommand(updateID, chatID, userID int64, text string) {
	m.mu.Lock()
	m.pendingUpd = append(m.pendingUpd, map[string]any{
		"update_id": updateID,
		"message": map[string]any{
			"message_id": updateID,
			"date":       time.Now().UTC().Unix(),
			"chat":       map[string]any{"id": chatID, "type": "private"},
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
				"chat":       map[string]any{"id": chatID, "type": "private"},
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

func TestTelegramInteractiveBotFullE2E(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	subPrefix := "sub-tg-e2e"

	tgToken := "test-tg-interactive-" + strconv.FormatInt(time.Now().UnixNano(), 10)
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
		"data_dir":     dataDir,
		"sub_base_url": "https://sub.example.com",
		"sub_prefix":   subPrefix,
		"probe_url":    "http://198.51.100.99/ip",
		"telegram": map[string]any{
			"enabled":          true,
			"bot_token_file":   tgTokenFile,
			"allowed_chat_ids": []int64{allowedChatID},
			"allowed_user_ids": []int64{tgUserID},
			"allow_mutations":  true,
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
	_ = pkiDir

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

	// Seed node, metric samples, user, subscription, chain, alert rule without any legacy fields.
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

	for i := 0; i < 3; i++ {
		require.NoError(t, st.InsertMetricSample(ctx, &store.MetricSample{
			NodeID:        node.ID,
			TS:            clockFn().Add(-time.Duration(2-i) * time.Minute).Unix(),
			CPUPct:        20 + float64(i*15),
			MemUsedBytes:  400 << 20,
			MemTotalBytes: 1024 << 20,
			NetRxBps:      int64(100000 * (i + 1)),
			NetTxBps:      int64(50000 * (i + 1)),
			DiskUsedPct:   35,
			Load1:         0.5,
			XrayUp:        true,
			ActiveUsers:   2,
		}))
	}

	user := &store.User{Username: "alice", DisplayName: "Alice", Status: xray.UserStatusActive}
	require.NoError(t, st.CreateUser(ctx, user))

	vlessUUID := "11111111-2222-4333-8444-555555555555"
	initialSubToken, err := crypto.RandomToken(16)
	require.NoError(t, err)
	subRec := &store.Subscription{
		UserID:            user.ID,
		Name:              "alice-main",
		XrayEmail:         "alice-main@example.com",
		VLESSUUID:         vlessUUID,
		SubToken:          initialSubToken,
		Status:            xray.UserStatusActive,
		TrafficLimitBytes: 10 << 30,
		TrafficUsedBytes:  2 << 30,
	}
	require.NoError(t, st.CreateSubscription(ctx, subRec))

	chain := &store.Chain{
		Name:       "chain-eu",
		Label:      "EU Direct",
		EntryPort:  20443,
		EgressMode: "direct",
		Enabled:    false,
		Hops: []store.ChainHop{
			{HopOrder: 0, NodeID: &node.ID, TransitFamily: "ipv4"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, chain))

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

	// 2. Unauthorized chat, bot, and unlisted group user CallbackQuery must be ignored with 0 API calls and 0 audit rows.
	mockTG.EnqueueCallback(9, allowedChatID, 1, 9003, false, "cb-unlisted-user", "s:t:1")
	mockTG.EnqueueCallback(10, deniedChatID, 1, 9001, false, "cb-denied", "a:m:1:1h")
	mockTG.EnqueueCallback(11, allowedChatID, 1, 9002, true, "cb-bot", "s:t:1")

	// 3. /menu opens Cluster Overview with InlineKeyboard.
	mockTG.EnqueueCommand(12, allowedChatID, tgUserID, "/menu")
	menuMsg := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && c.chatID == allowedChatID && strings.Contains(c.text, "Cluster Overview")
	})
	require.NotNil(t, menuMsg.replyMarkup)
	for _, c := range mockTG.Calls() {
		assert.NotEqual(t, deniedChatID, c.chatID)
		assert.NotEqual(t, "cb-denied", c.callbackID)
		assert.NotEqual(t, "cb-bot", c.callbackID)
		assert.NotEqual(t, "cb-unlisted-user", c.callbackID)
	}

	// 4. Node detail + CPU/RAM/Net/Traffic PNG charts.
	mockTG.EnqueueCallback(20, allowedChatID, 101, tgUserID, false, "cb-node-v", "n:v:"+strconv.FormatInt(node.ID, 10))
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "editMessageText" && strings.Contains(c.text, "node-eu")
	})

	for idx, cbData := range []string{
		"n:c:" + strconv.FormatInt(node.ID, 10) + ":cpu:1h",
		"n:c:" + strconv.FormatInt(node.ID, 10) + ":ram:1h",
		"n:c:" + strconv.FormatInt(node.ID, 10) + ":net:1h",
		"m:tc",
	} {
		cbID := "cb-chart-" + strconv.Itoa(idx)
		mockTG.EnqueueCallback(int64(21+idx), allowedChatID, 101, tgUserID, false, cbID, cbData)
		mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
			return c.method == "answerCallbackQuery" && c.callbackID == cbID
		})
	}
	photoCount := 0
	for _, c := range mockTG.Calls() {
		if c.method == "sendPhoto" && strings.Contains(c.caption, "Traffic") || (c.method == "sendPhoto" && strings.Contains(c.caption, "node-eu")) {
			cfgImg, err := png.DecodeConfig(bytes.NewReader(c.photoBytes))
			require.NoError(t, err)
			assert.Equal(t, 800, cfgImg.Width)
			assert.Equal(t, 420, cfgImg.Height)
			photoCount++
		}
	}
	assert.Equal(t, 4, photoCount)

	// 5. Subscription QR PNG + Toggle + Reset Traffic + Rotate Token + audit_log verification.
	subIDStr := strconv.FormatInt(subRec.ID, 10)
	mockTG.EnqueueCallback(30, allowedChatID, 101, tgUserID, false, "cb-sub-qr", "s:q:"+subIDStr)
	qrCall := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendPhoto" && strings.Contains(c.caption, "Subscription QR")
	})
	qrCfg, err := png.DecodeConfig(bytes.NewReader(qrCall.photoBytes))
	require.NoError(t, err)
	assert.Equal(t, qrCfg.Width, qrCfg.Height)

	mockTG.EnqueueCallback(31, allowedChatID, 101, tgUserID, false, "cb-sub-toggle", "s:t:"+subIDStr)
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-sub-toggle"
	})
	updatedSub, err := st.GetSubscriptionByID(ctx, subRec.ID)
	require.NoError(t, err)
	assert.Equal(t, xray.UserStatusDisabled, updatedSub.Status)

	mockTG.EnqueueCallback(32, allowedChatID, 101, tgUserID, false, "cb-sub-reset", "s:r:"+subIDStr)
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-sub-reset"
	})
	updatedSub, err = st.GetSubscriptionByID(ctx, subRec.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), updatedSub.TrafficUsedBytes)

	mockTG.EnqueueCallback(33, allowedChatID, 101, tgUserID, false, "cb-sub-rotate", "s:k:"+subIDStr)
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-sub-rotate"
	})
	updatedSub, err = st.GetSubscriptionByID(ctx, subRec.ID)
	require.NoError(t, err)
	assert.NotEqual(t, initialSubToken, updatedSub.SubToken)

	// 6. Chain toggle fail-closed rollback when node is enabled & unreachable, then success when node disabled.
	chainIDStr := strconv.FormatInt(chain.ID, 10)
	mockTG.EnqueueCallback(40, allowedChatID, 101, tgUserID, false, "cb-chain-fail", "c:t:"+chainIDStr)
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-chain-fail"
	})
	chAfterFail, err := st.GetChainByID(ctx, chain.ID)
	require.NoError(t, err)
	assert.False(t, chAfterFail.Enabled, "failed ReconcileCluster must roll back chain.Enabled fail-closed")

	// Disable node so ReconcileCluster has zero enabled nodes and succeeds, then toggle chain.
	node.Enabled = false
	require.NoError(t, st.UpdateNode(ctx, node))
	mockTG.EnqueueCallback(41, allowedChatID, 101, tgUserID, false, "cb-chain-ok", "c:t:"+chainIDStr)
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-chain-ok"
	})
	chAfterOK, err := st.GetChainByID(ctx, chain.ID)
	require.NoError(t, err)
	assert.True(t, chAfterOK.Enabled)

	// 7. Alert firing -> Mute 1h callback -> muted_until persisted -> AlertEngine suppresses notifications.
	node.Enabled = true
	require.NoError(t, st.UpdateNode(ctx, node))
	_, err = app.AlertEngine().Evaluate(ctx, []metrics.NodeSnapshot{{
		NodeID: node.ID, NodeName: node.Name, Timestamp: clockFn().Unix(),
		Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 95,
	}})
	require.NoError(t, err)
	firingAlertMsg := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "sendMessage" && strings.Contains(c.text, "[FIRING]") && strings.Contains(c.text, "High CPU")
	})
	require.NotNil(t, firingAlertMsg.replyMarkup)

	// Interactive Alerts menu (a:l:0) and Mute 1h (a:m:...) must both render the live firing alert.
	mockTG.EnqueueCallback(49, allowedChatID, 101, tgUserID, false, "cb-alert-list", "a:l:0")
	alertListEdit := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "editMessageText" && strings.Contains(c.text, "Alert Rules") && strings.Contains(c.text, "Active Alerts (1)")
	})
	assert.Contains(t, alertListEdit.text, "High CPU")
	assert.Contains(t, alertListEdit.text, "node-eu")
	assert.NotContains(t, alertListEdit.text, "No active firing alerts.")

	mockTG.EnqueueCallback(50, allowedChatID, 101, tgUserID, false, "cb-alert-mute", "a:m:"+strconv.FormatInt(rule.ID, 10)+":1h")
	alertMuteEdit := mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "editMessageText" && strings.Contains(c.text, "muted until")
	})
	assert.Contains(t, alertMuteEdit.text, "Active Alerts (1)")
	assert.Contains(t, alertMuteEdit.text, "High CPU")
	assert.NotContains(t, alertMuteEdit.text, "No active firing alerts.")
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "answerCallbackQuery" && c.callbackID == "cb-alert-mute"
	})
	mutedRule, err := st.GetAlertRuleByID(ctx, rule.ID)
	require.NoError(t, err)
	require.NotNil(t, mutedRule.MutedUntil)
	assert.True(t, mutedRule.MutedUntil.After(clockFn()))

	// Resolve via disabling rule while muted -> AlertEngine must NOT send notification while muted.
	beforeNotifyCount := countSendMessagesContaining(mockTG.Calls(), "[RESOLVED]")
	mutedRule.Enabled = false
	require.NoError(t, st.UpdateAlertRule(ctx, mutedRule))
	_, err = app.AlertEngine().Evaluate(ctx, []metrics.NodeSnapshot{{
		NodeID: node.ID, NodeName: node.Name, Timestamp: clockFn().Unix(),
		Reachable: true, XrayUp: true, TransitOK: true, IPHealthy: true, CPUPct: 10,
	}})
	require.NoError(t, err)
	assert.Equal(t, beforeNotifyCount, countSendMessagesContaining(mockTG.Calls(), "[RESOLVED]"))

	// 8. Verify audit_log entries for all 5 mutations with Telegram actor and zero secret tokens.
	logs, err := st.ListAuditLogs(ctx, store.AuditLogFilter{Actor: "telegram:" + strconv.FormatInt(tgUserID, 10), Limit: 50})
	require.NoError(t, err)
	actions := make(map[string]store.AuditLog)
	for _, l := range logs {
		actions[l.Action] = l
		assert.NotContains(t, l.MetaJSON, updatedSub.SubToken)
		assert.NotContains(t, l.MetaJSON, tgToken)
		assert.Contains(t, l.MetaJSON, `"source":"telegram"`)
	}
	for _, wantAction := range []string{
		"subscription.update",
		"subscription.reset_traffic",
		"subscription.rotate_token",
		"chain.update",
		"alert_rule.mute",
	} {
		_, ok := actions[wantAction]
		assert.True(t, ok, "expected audit_log entry for %s", wantAction)
	}

	// 9. Hot-reload Telegram settings and verify ControlProvider remains wired.
	// Wait for the previous bot to acknowledge update 50 before reloading so the
	// fresh bot instance (starting at offset 0) does not replay already-handled updates.
	mockTG.WaitForOffset(t, 5*time.Second, 51)
	_, err = app.settingsMgr.UpdateTelegramSettings(ctx, server.UpdateTelegramSettingsRequest{
		Enabled:        true,
		AllowedChatIDs: []int64{allowedChatID, secondChatID},
		APIBaseURL:     mockTG.srv.URL,
	})
	require.NoError(t, err)

	mockTG.EnqueueCallback(60, secondChatID, 200, tgUserID, false, "cb-after-reload", "m:home")
	mockTG.WaitForCall(t, 5*time.Second, func(c tgInteractiveAPIRecord) bool {
		return c.method == "editMessageText" && c.chatID == secondChatID && strings.Contains(c.text, "Cluster Overview")
	})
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
