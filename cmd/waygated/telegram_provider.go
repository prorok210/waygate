package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/store"
)

var _ notify.AlertMuter = (*telegramAlertMuter)(nil)

func (a *App) wireTelegramAlertMuter() {
	if a == nil || a.telegramMgr == nil {
		return
	}
	var audit *auth.AuditLogger
	if a.authMgr != nil {
		audit = a.authMgr.Audit()
	}
	a.telegramMgr.SetAlertMuter(&telegramAlertMuter{
		store: a.store,
		audit: audit,
		now:   a.clock,
	})
}

type telegramAlertMuter struct {
	store *store.Store
	audit *auth.AuditLogger
	now   func() time.Time
}

func (m *telegramAlertMuter) MuteAlertRule(ctx context.Context, actor notify.TelegramActor, ruleID int64, dur time.Duration) error {
	if dur != 0 && dur != time.Hour && dur != 24*time.Hour {
		return errors.New("unsupported mute duration")
	}
	rule, err := m.store.GetAlertRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}

	var (
		mutedUntil *time.Time
		action     = "alert_rule.unmute"
		meta       = map[string]any{"rule_name": rule.Name}
	)
	if dur > 0 {
		until := m.currentTime().Add(dur)
		mutedUntil = &until
		action = "alert_rule.mute"
		meta["duration"] = dur.String()
		meta["muted_until"] = until.Format(time.RFC3339)
	}
	if err := m.store.SetAlertRuleMute(ctx, ruleID, mutedUntil); err != nil {
		return err
	}
	if err := m.store.DeleteRuleWideAlertMutes(ctx, ruleID); err != nil {
		return err
	}
	if dur > 0 {
		createdBy := "telegram"
		if actor.UserID != 0 {
			createdBy = fmt.Sprintf("telegram:%d", actor.UserID)
		}
		if err := m.store.CreateAlertMute(ctx, &store.AlertMute{
			RuleID:     &ruleID,
			Mode:       store.AlertMuteModeDuration,
			MutedUntil: mutedUntil,
			Reason:     fmt.Sprintf("Muted via Telegram for %s", dur),
			CreatedBy:  createdBy,
		}); err != nil {
			return err
		}
	}
	m.recordAudit(ctx, actor, action, "alert_rule", strconv.FormatInt(ruleID, 10), meta)
	return nil
}

func (m *telegramAlertMuter) recordAudit(ctx context.Context, actor notify.TelegramActor, action, targetKind, targetID string, extra map[string]any) {
	if m.audit == nil {
		return
	}
	actorStr := fmt.Sprintf("telegram:chat:%d", actor.ChatID)
	if actor.UserID != 0 {
		actorStr = fmt.Sprintf("telegram:%d", actor.UserID)
	}
	meta := map[string]any{
		"source":            "telegram",
		"telegram_chat_id":  actor.ChatID,
		"telegram_user_id":  actor.UserID,
		"telegram_username": actor.Username,
	}
	for k, v := range extra {
		meta[k] = v
	}
	_ = m.audit.Record(ctx, actorStr, action, targetKind, targetID, meta)
}

func (m *telegramAlertMuter) currentTime() time.Time {
	if m.now != nil {
		return m.now().UTC()
	}
	return time.Now().UTC()
}
