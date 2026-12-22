package notify

import (
	"context"
	"encoding/json"
	"errors"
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

type recordedMuteCall struct {
	actor  TelegramActor
	ruleID int64
	dur    time.Duration
}

type mockAlertMuter struct {
	mu    sync.Mutex
	calls []recordedMuteCall
	err   error
}

func (m *mockAlertMuter) MuteAlertRule(_ context.Context, actor TelegramActor, ruleID int64, dur time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, recordedMuteCall{actor: actor, ruleID: ruleID, dur: dur})
	return m.err
}

func (m *mockAlertMuter) Calls() []recordedMuteCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]recordedMuteCall, len(m.calls))
	copy(out, m.calls)
	return out
}

type recordedTGRequest struct {
	method string
	body   map[string]any
}

func newMockTelegramServer(t *testing.T) (*httptest.Server, *[]recordedTGRequest, *sync.Mutex) {
	t.Helper()
	var (
		mu   sync.Mutex
		reqs []recordedTGRequest
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		method := ""
		if len(parts) >= 2 {
			method = parts[len(parts)-1]
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		reqs = append(reqs, recordedTGRequest{method: method, body: body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &reqs, &mu
}

func TestAlertMuteCallbacksAndFromIDAuthorization(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	srv, reqs, mu := newMockTelegramServer(t)
	muter := &mockAlertMuter{}

	const (
		privateChatID int64 = 10001
		groupChatID   int64 = -100999888
		allowedUserID int64 = 10001
		otherUserID   int64 = 20002
	)

	// 1. Group chat WITH allowed_user_ids: only listed From.ID can mute/unmute; other users/bots/nil From silently ignored.
	botGroup, err := NewTelegramBot(TelegramConfig{
		Token:             "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890",
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{groupChatID, privateChatID},
		AllowedUserIDs:    []int64{allowedUserID},
		AlertMuter:        muter,
	}, nil)
	require.NoError(t, err)

	// SendAlert attaches Mute 1h / Mute 24h buttons to firing rule alerts.
	require.NoError(t, botGroup.SendAlert(ctx, metrics.AlertEvent{
		RuleID:   7,
		RuleName: "Node unreachable",
		Severity: metrics.SeverityCritical,
		State:    metrics.AlertStateFiring,
		Message:  "agent timeout",
		FiredAt:  time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
	}))
	mu.Lock()
	require.Len(t, *reqs, 2)
	for _, r := range *reqs {
		assert.Equal(t, "sendMessage", r.method)
		assert.NotNil(t, r.body["reply_markup"])
	}
	*reqs = nil
	mu.Unlock()

	// Unauthorized user in allowed group chat -> silently ignored, ZERO API calls or mute calls.
	require.NoError(t, botGroup.HandleUpdate(ctx, Update{
		UpdateID: 1,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-unauth",
			From:    &User{ID: otherUserID, Username: "intruder"},
			Message: &Message{MessageID: 10, Chat: Chat{ID: groupChatID}},
			Data:    "a:m:7:1h",
		},
	}))
	assert.Empty(t, muter.Calls())

	// Bot sender or missing From -> silently ignored.
	require.NoError(t, botGroup.HandleUpdate(ctx, Update{
		UpdateID: 2,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-bot",
			From:    &User{ID: allowedUserID, IsBot: true},
			Message: &Message{MessageID: 10, Chat: Chat{ID: groupChatID}},
			Data:    "a:m:7:1h",
		},
	}))
	require.NoError(t, botGroup.HandleUpdate(ctx, Update{
		UpdateID: 3,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-nil-from",
			Message: &Message{MessageID: 10, Chat: Chat{ID: groupChatID}},
			Data:    "a:m:7:1h",
		},
	}))
	assert.Empty(t, muter.Calls())

	// Legacy mutating callbacks (s:k, s:r, s:t, c:t, m:home) are rejected as unsupported!
	for _, legacy := range []string{"s:k:1", "s:r:1", "s:t:1", "c:t:2", "m:home", "n:c:1:cpu:1h", "a:m:7:999h"} {
		require.NoError(t, botGroup.HandleUpdate(ctx, Update{
			UpdateID: 4,
			CallbackQuery: &CallbackQuery{
				ID:      "cb-legacy",
				From:    &User{ID: allowedUserID, Username: "ops"},
				Message: &Message{MessageID: 10, Chat: Chat{ID: groupChatID}},
				Data:    legacy,
			},
		}))
	}
	assert.Empty(t, muter.Calls())

	// Authorized From.ID muting rule 7 for 1h -> succeeds, answers callback, swaps keyboard to Unmute.
	mu.Lock()
	*reqs = nil
	mu.Unlock()
	require.NoError(t, botGroup.HandleUpdate(ctx, Update{
		UpdateID: 5,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-mute-1h",
			From:    &User{ID: allowedUserID, Username: "ops"},
			Message: &Message{MessageID: 42, Chat: Chat{ID: groupChatID}},
			Data:    "a:m:7:1h",
		},
	}))
	calls := muter.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, int64(7), calls[0].ruleID)
	assert.Equal(t, time.Hour, calls[0].dur)
	assert.Equal(t, allowedUserID, calls[0].actor.UserID)
	assert.Equal(t, groupChatID, calls[0].actor.ChatID)

	mu.Lock()
	require.Len(t, *reqs, 2)
	assert.Equal(t, "answerCallbackQuery", (*reqs)[0].method)
	assert.Equal(t, "editMessageReplyMarkup", (*reqs)[1].method)
	*reqs = nil
	mu.Unlock()

	// Unmute rule 7 -> succeeds with dur=0.
	require.NoError(t, botGroup.HandleUpdate(ctx, Update{
		UpdateID: 6,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-unmute",
			From:    &User{ID: allowedUserID, Username: "ops"},
			Message: &Message{MessageID: 42, Chat: Chat{ID: groupChatID}},
			Data:    "a:u:7",
		},
	}))
	calls = muter.Calls()
	require.Len(t, calls, 2)
	assert.Equal(t, time.Duration(0), calls[1].dur)

	// 2. Group chat WITHOUT allowed_user_ids fails closed on alert mute callbacks & omits buttons in SendAlert.
	muterNoUsers := &mockAlertMuter{}
	botNoUsers, err := NewTelegramBot(TelegramConfig{
		Token:             "123456:ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890",
		BaseURL:           srv.URL,
		AllowLoopbackHTTP: true,
		AllowedChatIDs:    []int64{groupChatID, privateChatID},
		AlertMuter:        muterNoUsers,
	}, nil)
	require.NoError(t, err)

	mu.Lock()
	*reqs = nil
	mu.Unlock()
	require.NoError(t, botNoUsers.SendAlert(ctx, metrics.AlertEvent{
		RuleID: 9,
		State:  metrics.AlertStateFiring,
	}))
	mu.Lock()
	require.Len(t, *reqs, 2)
	// Sorted allowedChatList: groupChatID (-100999888) first has NO reply_markup; privateChatID (10001) HAS reply_markup.
	assert.Nil(t, (*reqs)[0].body["reply_markup"], "group chat without allowed_user_ids must not receive mute buttons")
	assert.NotNil(t, (*reqs)[1].body["reply_markup"], "private chat owner receives mute buttons")
	mu.Unlock()

	// Group chat callback without allowed_user_ids -> fails closed.
	require.NoError(t, botNoUsers.HandleUpdate(ctx, Update{
		UpdateID: 7,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-group-deny",
			From:    &User{ID: allowedUserID},
			Message: &Message{MessageID: 55, Chat: Chat{ID: groupChatID}},
			Data:    "a:m:9:24h",
		},
	}))
	assert.Empty(t, muterNoUsers.Calls())

	// Private chat mismatch From.ID != Chat.ID -> fails closed.
	require.NoError(t, botNoUsers.HandleUpdate(ctx, Update{
		UpdateID: 8,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-priv-mismatch",
			From:    &User{ID: otherUserID},
			Message: &Message{MessageID: 55, Chat: Chat{ID: privateChatID}},
			Data:    "a:m:9:24h",
		},
	}))
	assert.Empty(t, muterNoUsers.Calls())

	// Private chat owner From.ID == Chat.ID -> succeeds.
	require.NoError(t, botNoUsers.HandleUpdate(ctx, Update{
		UpdateID: 9,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-priv-owner",
			From:    &User{ID: privateChatID},
			Message: &Message{MessageID: 55, Chat: Chat{ID: privateChatID}},
			Data:    "a:m:9:24h",
		},
	}))
	require.Len(t, muterNoUsers.Calls(), 1)
	assert.Equal(t, 24*time.Hour, muterNoUsers.Calls()[0].dur)

	// Muter error returns sanitized error and answers callback with alert.
	muterNoUsers.err = errors.New("db unavailable 123456:ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890")
	cbErr := botNoUsers.HandleUpdate(ctx, Update{
		UpdateID: 10,
		CallbackQuery: &CallbackQuery{
			ID:      "cb-err",
			From:    &User{ID: privateChatID},
			Message: &Message{MessageID: 55, Chat: Chat{ID: privateChatID}},
			Data:    "a:m:9:1h",
		},
	})
	require.Error(t, cbErr)
	assert.NotContains(t, cbErr.Error(), "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}
