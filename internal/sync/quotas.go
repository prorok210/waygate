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

	deltaByUser := make(map[string]int64, len(deltas))
	for _, d := range deltas {
		username := strings.TrimSpace(d.Username)
		if username == "" || isProtectedTransitUser(username) {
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
			deltaByUser[username] = saturatingAddInt64(deltaByUser[username], total)
		}
	}

	activeStatusChanged, err := s.applyTrafficAndQuotasLocked(ctx, deltaByUser, now)
	if err != nil {
		return err
	}
	if activeStatusChanged {
		return s.SyncUsersLive(ctx)
	}
	return nil
}

func (s *ClusterSyncer) applyTrafficAndQuotasLocked(ctx context.Context, deltaByUser map[string]int64, now time.Time) (bool, error) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()

	users, err := s.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		return false, fmt.Errorf("sync: list users for traffic and quotas: %w", err)
	}

	activeStatusChanged := false
	for _, u := range users {
		changed, err := s.processUserQuotaLocked(ctx, u, deltaByUser[u.Username], now)
		if err != nil {
			return false, err
		}
		if changed {
			activeStatusChanged = true
		}
	}
	return activeStatusChanged, nil
}

func (s *ClusterSyncer) processUserQuotaLocked(ctx context.Context, u store.User, delta int64, now time.Time) (bool, error) {
	prevStatus := u.Status

	// 1. Process scheduled quota resets before applying new traffic deltas.
	resetApplied, exists, err := s.applyScheduledResetLocked(ctx, &u, now)
	if err != nil || !exists {
		return false, err
	}

	// 2. Apply incremental uplink + downlink bytes for this user.
	exists, err = s.applyUserTrafficDeltaLocked(ctx, &u, delta)
	if err != nil || !exists {
		return false, err
	}

	// 3. Evaluate automatic status transitions (never auto-enable manually disabled users).
	if evaluateQuotaStatus(u, now, resetApplied) == prevStatus {
		return false, nil
	}
	return s.reconcileUserStatusLocked(ctx, u, now, resetApplied)
}

func (s *ClusterSyncer) applyScheduledResetLocked(ctx context.Context, u *store.User, now time.Time) (resetApplied bool, exists bool, err error) {
	if !shouldResetTraffic(*u, now) {
		return false, true, nil
	}
	if err := s.store.ResetUserTraffic(ctx, u.ID, now); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("sync: reset traffic for user %q: %w", u.Username, err)
	}
	u.TrafficUsedBytes = 0
	resetCopy := now
	u.LastResetAt = &resetCopy
	return true, true, nil
}

func (s *ClusterSyncer) applyUserTrafficDeltaLocked(ctx context.Context, u *store.User, delta int64) (exists bool, err error) {
	if delta <= 0 {
		return true, nil
	}
	safeDelta := delta
	if u.TrafficUsedBytes > math.MaxInt64-safeDelta {
		safeDelta = math.MaxInt64 - u.TrafficUsedBytes
	}
	if safeDelta <= 0 {
		return true, nil
	}
	if err := s.store.AddUserTraffic(ctx, u.ID, safeDelta); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: add traffic for user %q: %w", u.Username, err)
	}
	u.TrafficUsedBytes += safeDelta
	return true, nil
}

func (s *ClusterSyncer) reconcileUserStatusLocked(ctx context.Context, u store.User, now time.Time, resetApplied bool) (bool, error) {
	if s.beforeStatusReloadHook != nil {
		s.beforeStatusReloadHook(u.ID)
	}
	fresh, err := s.store.GetUserByID(ctx, u.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: reload user %q for status update: %w", u.Username, err)
	}
	// Never overwrite a concurrent administrative "disabled" status transition.
	if fresh.Status == xray.UserStatusDisabled {
		return false, nil
	}
	// Re-evaluate against the freshly reloaded record in case limits/expiry/status changed concurrently.
	freshTarget := evaluateQuotaStatus(*fresh, now, resetApplied)
	if freshTarget == fresh.Status {
		return false, nil
	}
	prevFreshStatus := fresh.Status
	fresh.Status = freshTarget
	if err := s.store.UpdateUser(ctx, fresh); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("sync: update status for user %q: %w", u.Username, err)
	}
	return (prevFreshStatus == xray.UserStatusActive) != (freshTarget == xray.UserStatusActive), nil
}

func evaluateQuotaStatus(u store.User, now time.Time, resetApplied bool) string {
	if u.Status == xray.UserStatusDisabled {
		return xray.UserStatusDisabled
	}
	if u.ExpireAt != nil && !u.ExpireAt.IsZero() && !now.Before(u.ExpireAt.UTC()) {
		return xray.UserStatusExpired
	}
	if u.Status == xray.UserStatusExpired {
		return xray.UserStatusExpired
	}
	if u.TrafficLimitBytes > 0 && u.TrafficUsedBytes >= u.TrafficLimitBytes {
		return xray.UserStatusLimited
	}
	if resetApplied && u.Status == xray.UserStatusLimited {
		return xray.UserStatusActive
	}
	return u.Status
}

func shouldResetTraffic(u store.User, now time.Time) bool {
	if u.TrafficResetStrategy == "" || u.TrafficResetStrategy == "none" {
		return false
	}
	var ref time.Time
	if u.LastResetAt != nil && !u.LastResetAt.IsZero() {
		ref = u.LastResetAt.UTC()
	} else {
		ref = u.CreatedAt.UTC()
	}
	if ref.IsZero() || now.Before(ref) {
		return false
	}

	switch u.TrafficResetStrategy {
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
