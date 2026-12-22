package notify

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
)

const maxCallbackDataBytes = 64

type alertMuteAction struct {
	unmute  bool
	ruleID  int64
	muteDur time.Duration
	label   string
}

func parseAlertMuteCallback(data string) (alertMuteAction, error) {
	if len(data) == 0 || len(data) > maxCallbackDataBytes {
		return alertMuteAction{}, errors.New("callback data length out of bounds")
	}
	parts := strings.Split(data, ":")
	if len(parts) < 3 || parts[0] != "a" {
		return alertMuteAction{}, errors.New("unsupported callback")
	}
	ruleID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || ruleID <= 0 {
		return alertMuteAction{}, errors.New("invalid alert rule id")
	}
	switch parts[1] {
	case "m":
		if len(parts) != 4 {
			return alertMuteAction{}, errors.New("missing mute duration")
		}
		switch parts[3] {
		case "1h":
			return alertMuteAction{ruleID: ruleID, muteDur: time.Hour, label: "1h"}, nil
		case "24h":
			return alertMuteAction{ruleID: ruleID, muteDur: 24 * time.Hour, label: "24h"}, nil
		default:
			return alertMuteAction{}, errors.New("unsupported mute duration")
		}
	case "u":
		if len(parts) != 3 {
			return alertMuteAction{}, errors.New("invalid unmute callback")
		}
		return alertMuteAction{unmute: true, ruleID: ruleID}, nil
	default:
		return alertMuteAction{}, errors.New("unsupported callback action")
	}
}

func (b *TelegramBot) dispatchCommand(ctx context.Context, chatID int64, cmd string) (string, *InlineKeyboardMarkup, error) {
	switch cmd {
	case "/start":
		return formatStart(), nil, nil
	case "/help":
		return formatHelp(), nil, nil
	case "/status":
		text, err := b.handleStatusCommand(ctx)
		return text, nil, err
	case "/nodes":
		text, err := b.handleNodesCommand(ctx)
		return text, nil, err
	case "/alerts":
		text, alerts, err := b.handleAlertsCommand(ctx)
		if err != nil || b.getAlertMuter() == nil || !b.canChatMuteAlerts(chatID) {
			return text, nil, err
		}
		return text, alertsMuteKeyboard(alerts), nil
	default:
		return formatUnknownCommand(), nil, nil
	}
}

// canChatMuteAlerts reports whether chatID is eligible for inline alert-mute controls.
// Private chats (chatID > 0) authorize the chat owner via From.ID == chatID;
// group/supergroup chats (chatID < 0) require explicit allowed_user_ids.
func (b *TelegramBot) canChatMuteAlerts(chatID int64) bool {
	if !b.IsAllowedChat(chatID) {
		return false
	}
	if len(b.allowedUsers) > 0 {
		return true
	}
	return chatID > 0
}

// isAuthorizedAlertMuter verifies From.ID fail-closed before executing any alert mute/unmute callback.
func (b *TelegramBot) isAuthorizedAlertMuter(chatID int64, from *User) bool {
	if !b.IsAllowedChat(chatID) {
		return false
	}
	if from == nil || from.IsBot || from.ID <= 0 {
		return false
	}
	if len(b.allowedUsers) > 0 {
		_, ok := b.allowedUsers[from.ID]
		return ok
	}
	// Group chats (chatID < 0) without allowed_user_ids fail closed to prevent
	// unverified group members from muting cluster alerts.
	return chatID > 0 && from.ID == chatID
}

func (b *TelegramBot) handleCallbackQuery(ctx context.Context, cb *CallbackQuery) error {
	// Fail-closed authorization BEFORE any answerCallbackQuery, store, or audit call.
	if cb == nil || cb.Message == nil || !b.isAuthorizedAlertMuter(cb.Message.Chat.ID, cb.From) {
		return nil
	}

	act, err := parseAlertMuteCallback(cb.Data)
	if err != nil {
		return b.AnswerCallbackQuery(ctx, cb.ID, "Unsupported action", false)
	}

	muter := b.getAlertMuter()
	if muter == nil {
		return b.AnswerCallbackQuery(ctx, cb.ID, "Alert muting is unavailable", false)
	}

	actor := TelegramActor{
		ChatID:   cb.Message.Chat.ID,
		UserID:   cb.From.ID,
		Username: cb.From.Username,
	}

	var (
		dur        time.Duration
		toast      string
		nextMarkup *InlineKeyboardMarkup
	)
	if act.unmute {
		dur = 0
		toast = "Alert rule unmuted"
		nextMarkup = alertFiringKeyboard(act.ruleID)
	} else {
		dur = act.muteDur
		toast = fmt.Sprintf("Alert rule muted for %s", act.label)
		nextMarkup = alertMutedKeyboard(act.ruleID)
	}

	if err := muter.MuteAlertRule(ctx, actor, act.ruleID, dur); err != nil {
		_ = b.AnswerCallbackQuery(ctx, cb.ID, "Failed to update alert mute", true)
		return sanitizeError("callback", err, b.token)
	}

	ansErr := b.AnswerCallbackQuery(ctx, cb.ID, toast, false)
	var editErr error
	if cb.Message.MessageID > 0 {
		editErr = b.EditMessageReplyMarkup(ctx, cb.Message.Chat.ID, cb.Message.MessageID, nextMarkup)
	}
	return errors.Join(ansErr, editErr)
}

func alertFiringKeyboard(ruleID int64) *InlineKeyboardMarkup {
	if ruleID <= 0 {
		return nil
	}
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Mute 1h", CallbackData: fmt.Sprintf("a:m:%d:1h", ruleID)},
				{Text: "Mute 24h", CallbackData: fmt.Sprintf("a:m:%d:24h", ruleID)},
			},
		},
	}
}

func alertMutedKeyboard(ruleID int64) *InlineKeyboardMarkup {
	if ruleID <= 0 {
		return nil
	}
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "Unmute", CallbackData: fmt.Sprintf("a:u:%d", ruleID)},
			},
		},
	}
}

func alertsMuteKeyboard(alerts []metrics.AlertEvent) *InlineKeyboardMarkup {
	const maxRuleRows = 5
	seen := make(map[int64]struct{}, maxRuleRows)
	rows := make([][]InlineKeyboardButton, 0, maxRuleRows)
	for _, ev := range alerts {
		if ev.RuleID <= 0 {
			continue
		}
		if _, dup := seen[ev.RuleID]; dup {
			continue
		}
		seen[ev.RuleID] = struct{}{}
		name := ev.RuleName
		if name == "" {
			name = fmt.Sprintf("rule-%d", ev.RuleID)
		}
		rows = append(rows, []InlineKeyboardButton{
			{Text: fmt.Sprintf("Mute 1h: %s", truncateRunes(name, 16)), CallbackData: fmt.Sprintf("a:m:%d:1h", ev.RuleID)},
			{Text: "24h", CallbackData: fmt.Sprintf("a:m:%d:24h", ev.RuleID)},
		})
		if len(rows) >= maxRuleRows {
			break
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return &InlineKeyboardMarkup{InlineKeyboard: rows}
}
