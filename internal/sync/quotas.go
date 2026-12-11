package sync

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
)

// ApplyTrafficDeltas implements metrics.TrafficHandler by delegating to ApplyTrafficAndQuotas.
func (s *ClusterSyncer) ApplyTrafficDeltas(ctx context.Context, _ int64, ts int64, deltas []metrics.TrafficDelta) error {
	now := s.now().UTC()
	if ts > 0 {
		now = time.Unix(ts, 0).UTC()
	}
	return s.ApplyTrafficAndQuotas(ctx, deltas, now)
}

// ApplyNodeTraffic implements metrics.NodeTrafficHandler by atomically reconciling
// per-node cumulative baselines (and any legacy deltas), scheduled UTC quota resets,
// subscription traffic increments, and status transitions in one SQLite RW transaction,
// then triggering live user sync if any subscription's active status changed.
func (s *ClusterSyncer) ApplyNodeTraffic(ctx context.Context, ts int64, nodes []metrics.NodeTrafficSnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := s.now().UTC()
	if ts > 0 {
		now = time.Unix(ts, 0).UTC()
	}

	entries, legacyDeltas := convertNodeTrafficSnapshots(nodes)

	s.quotaMu.Lock()
	res, err := s.store.ApplyNodeTrafficBatch(ctx, entries, store.ApplyNodeTrafficBatchOptions{
		Now:                      now,
		ResolveSubscriptionEmail: resolveSubscriptionTrafficEmail,
		LegacyDeltas:             legacyDeltas,
	})
	s.quotaMu.Unlock()
	if err != nil {
		return fmt.Errorf("sync: apply node traffic batch: %w", err)
	}
	if res.ActiveStatusChanged {
		return s.SyncUsersLive(ctx)
	}
	return nil
}

func convertNodeTrafficSnapshots(
	nodes []metrics.NodeTrafficSnapshot,
) ([]store.NodeTrafficBatchEntry, []store.TrafficCounterEntry) {
	entries := make([]store.NodeTrafficBatchEntry, 0, len(nodes))
	var legacyDeltas []store.TrafficCounterEntry
	for _, n := range nodes {
		counters := make([]store.TrafficCounterEntry, 0, len(n.Counters))
		for _, c := range n.Counters {
			counters = append(counters, store.TrafficCounterEntry{
				Email:         c.Username,
				UplinkBytes:   c.UploadBytes,
				DownlinkBytes: c.DownloadBytes,
			})
		}
		if n.NodeID <= 0 {
			if n.Mode != metrics.TrafficAccountingModeCumulative {
				legacyDeltas = append(legacyDeltas, counters...)
			}
			continue
		}
		mode := store.NodeTrafficModeLegacy
		if n.Mode == metrics.TrafficAccountingModeCumulative {
			mode = store.NodeTrafficModeCumulative
		}
		entries = append(entries, store.NodeTrafficBatchEntry{
			NodeID:               n.NodeID,
			Mode:                 mode,
			InstanceID:           strings.TrimSpace(n.CoreInstanceID),
			Counters:             counters,
			MarkBaselineSeedNeed: n.MarkBaselineSeedNeed,
		})
	}
	return entries, legacyDeltas
}

func resolveSubscriptionTrafficEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	if email == "" || isProtectedTransitUser(email) {
		return "", false
	}
	if baseEmail, _, ok := xray.ParseChainUserEmail(email); ok {
		email = baseEmail
	}
	if email == "" || isProtectedTransitUser(email) {
		return "", false
	}
	return email, true
}

func isAllowedTrafficEmail(raw string) bool {
	_, ok := resolveSubscriptionTrafficEmail(raw)
	return ok
}

// ApplyTrafficAndQuotas processes scheduled UTC period quota resets (day/week/month),
// adds uplink + downlink traffic deltas per user in SQLite, automatically transitions
// users to "limited" (traffic_limit_bytes > 0 && used >= limit) or "expired"
// (expire_at != nil && !now.Before(*expire_at)), restores "limited" users to "active"
// after a scheduled quota reset (unless expired or manually disabled), and triggers
// SyncUsersLive(ctx) whenever any user's active status changed.
//
// Period boundaries are evaluated in UTC:
//   - "day":   resets when UTC calendar date advances past last_reset_at (or created_at).
//   - "week":  resets when UTC ISO week (Monday 00:00 UTC) advances past last_reset_at (or created_at).
//   - "month": resets when UTC calendar (year, month) advances past last_reset_at (or created_at).
func (s *ClusterSyncer) ApplyTrafficAndQuotas(ctx context.Context, deltas []metrics.TrafficDelta, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if now.IsZero() {
		now = s.now().UTC()
	} else {
		now = now.UTC()
	}

	deltaByEmail := make(map[string]int64, len(deltas))
	for _, d := range deltas {
		email := strings.TrimSpace(d.Username)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		if baseEmail, _, ok := xray.ParseChainUserEmail(email); ok {
			email = baseEmail
		}
		if isProtectedTransitUser(email) {
			continue
		}
		var total int64
		if d.UploadBytes > 0 {
			total = saturatingAddInt64(total, d.UploadBytes)
		}
		if d.DownloadBytes > 0 {
			total = saturatingAddInt64(total, d.DownloadBytes)
		}
		if total > 0 {
			deltaByEmail[email] = saturatingAddInt64(deltaByEmail[email], total)
		}
	}

	activeStatusChanged, err := s.applyTrafficAndQuotasLocked(ctx, deltaByEmail, now)
	if err != nil {
		return err
	}
	if activeStatusChanged {
		return s.SyncUsersLive(ctx)
	}
	return nil
}

func (s *ClusterSyncer) applyTrafficAndQuotasLocked(ctx context.Context, deltaByEmail map[string]int64, now time.Time) (bool, error) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()

	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return false, fmt.Errorf("sync: list subscriptions for traffic and quotas: %w", err)
	}

	activeStatusChanged := false
	for _, sub := range subs {
		changed, err := s.processSubscriptionQuotaLocked(ctx, sub, deltaByEmail[sub.XrayEmail], now)
		if err != nil {
			return false, err
		}
		if changed {
			activeStatusChanged = true
		}
	}
	return activeStatusChanged, nil
}

func (s *ClusterSyncer) processSubscriptionQuotaLocked(ctx context.Context, sub store.Subscription, delta int64, now time.Time) (bool, error) {
	prevStatus := sub.Status

	// 1. Process scheduled quota resets before applying new traffic deltas.
	resetApplied, exists, err := s.applyScheduledResetLocked(ctx, &sub, now)
	if err != nil || !exists {
		return false, err
	}

	// 2. Apply incremental uplink + downlink bytes for this subscription.
	exists, err = s.applySubscriptionTrafficDeltaLocked(ctx, &sub, delta)
	if err != nil || !exists {
		return false, err
	}

	// 3. Evaluate automatic status transitions (never auto-enable manually disabled subscriptions).
	if evaluateSubscriptionQuotaStatus(sub, now, resetApplied) == prevStatus {
		return false, nil
	}
	return s.reconcileSubscriptionStatusLocked(ctx, sub, now, resetApplied)
}

func (s *ClusterSyncer) applyScheduledResetLocked(ctx context.Context, sub *store.Subscription, now time.Time) (resetApplied bool, exists bool, err error) {
	if !shouldResetTraffic(*sub, now) {
		return false, true, nil
	}
	if err := s.store.ResetSubscriptionTraffic(ctx, sub.ID, now); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("sync: reset traffic for subscription %q: %w", sub.XrayEmail, err)
	}
	sub.TrafficUsedBytes = 0
	resetCopy := now
	sub.LastResetAt = &resetCopy
	return true, true, nil
}

func (s *ClusterSyncer) applySubscriptionTrafficDeltaLocked(ctx context.Context, sub *store.Subscription, delta int64) (exists bool, err error) {
	if delta <= 0 {
		return true, nil
	}
	safeDelta := delta
	if sub.TrafficUsedBytes > math.MaxInt64-safeDelta {
		safeDelta = math.MaxInt64 - sub.TrafficUsedBytes
	}
	if safeDelta <= 0 {
		return true, nil
	}
	if err := s.store.AddSubscriptionTraffic(ctx, sub.ID, safeDelta); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: add traffic for subscription %q: %w", sub.XrayEmail, err)
	}
	sub.TrafficUsedBytes += safeDelta
	return true, nil
}

func (s *ClusterSyncer) reconcileSubscriptionStatusLocked(ctx context.Context, sub store.Subscription, now time.Time, resetApplied bool) (bool, error) {
	if s.beforeStatusReloadHook != nil {
		s.beforeStatusReloadHook(sub.ID)
	}
	fresh, err := s.store.GetSubscriptionByID(ctx, sub.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: reload subscription %q for status update: %w", sub.XrayEmail, err)
	}
	// Never overwrite a concurrent administrative "disabled" status transition.
	if fresh.Status == xray.UserStatusDisabled {
		return false, nil
	}
	// Re-evaluate against the freshly reloaded record in case limits/expiry/status changed concurrently.
	freshTarget := evaluateSubscriptionQuotaStatus(*fresh, now, resetApplied)
	if freshTarget == fresh.Status {
		return false, nil
	}
	prevFreshStatus := fresh.Status
	fresh.Status = freshTarget
	if err := s.store.UpdateSubscription(ctx, fresh); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: update status for subscription %q: %w", sub.XrayEmail, err)
	}
	prevEffectiveActive := fresh.UserStatus == xray.UserStatusActive && prevFreshStatus == xray.UserStatusActive
	newEffectiveActive := fresh.UserStatus == xray.UserStatusActive && freshTarget == xray.UserStatusActive
	return prevEffectiveActive != newEffectiveActive, nil
}

func evaluateSubscriptionQuotaStatus(sub store.Subscription, now time.Time, resetApplied bool) string {
	if sub.Status == xray.UserStatusDisabled {
		return xray.UserStatusDisabled
	}
	if sub.ExpireAt != nil && !sub.ExpireAt.IsZero() && !now.Before(sub.ExpireAt.UTC()) {
		return xray.UserStatusExpired
	}
	if sub.Status == xray.UserStatusExpired {
		return xray.UserStatusExpired
	}
	if sub.TrafficLimitBytes > 0 && sub.TrafficUsedBytes >= sub.TrafficLimitBytes {
		return xray.UserStatusLimited
	}
	if resetApplied && sub.Status == xray.UserStatusLimited {
		return xray.UserStatusActive
	}
	return sub.Status
}

func shouldResetTraffic(sub store.Subscription, now time.Time) bool {
	if sub.TrafficResetStrategy == "" || sub.TrafficResetStrategy == "none" {
		return false
	}
	var ref time.Time
	if sub.LastResetAt != nil && !sub.LastResetAt.IsZero() {
		ref = sub.LastResetAt.UTC()
	} else {
		ref = sub.CreatedAt.UTC()
	}
	if ref.IsZero() || now.Before(ref) {
		return false
	}

	switch sub.TrafficResetStrategy {
	case "day":
		return startOfUTCDay(now).After(startOfUTCDay(ref))
	case "week":
		return startOfUTCWeek(now).After(startOfUTCWeek(ref))
	case "month":
		return startOfUTCMonth(now).After(startOfUTCMonth(ref))
	default:
		return false
	}
}

func startOfUTCDay(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func startOfUTCWeek(t time.Time) time.Time {
	day := startOfUTCDay(t)
	// ISO week starts on Monday.
	offset := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -offset)
}

func startOfUTCMonth(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func saturatingAddInt64(a, b int64) int64 {
	if b <= 0 {
		return a
	}
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}
