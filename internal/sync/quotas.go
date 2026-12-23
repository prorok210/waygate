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
	"github.com/prorok210/waygate/internal/topology"
)

// ApplyTrafficDeltas implements metrics.TrafficHandler by delegating to ApplyTrafficAndQuotas.
func (s *ClusterSyncer) ApplyTrafficDeltas(ctx context.Context, _ int64, ts int64, deltas []metrics.TrafficDelta) error {
	now := s.now().UTC()
	if ts > 0 {
		now = time.Unix(ts, 0).UTC()
	}
	return s.ApplyTrafficAndQuotas(ctx, deltas, now)
}

// SetOnTokenDeactivated registers an optional callback invoked whenever background
// traffic quota or expiration processing deactivates a subscription token.
func (s *ClusterSyncer) SetOnTokenDeactivated(fn func(token string)) {
	if s == nil {
		return
	}
	s.onTokenDeactivatedMu.Lock()
	s.onTokenDeactivated = fn
	s.onTokenDeactivatedMu.Unlock()
}

func (s *ClusterSyncer) notifyDeactivatedTokens(tokens []string) {
	if s == nil || len(tokens) == 0 {
		return
	}
	s.onTokenDeactivatedMu.RLock()
	fn := s.onTokenDeactivated
	s.onTokenDeactivatedMu.RUnlock()
	if fn == nil {
		return
	}
	for _, tok := range tokens {
		if tok != "" {
			fn(tok)
		}
	}
}

// ApplyNodeTraffic implements metrics.NodeTrafficHandler by atomically reconciling
// per-node cumulative baselines (and any legacy deltas), scheduled UTC quota resets,
// subscription traffic increments, and status transitions in one PostgreSQL transaction,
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

	res, err := s.applyNodeTrafficBatchLocked(ctx, entries, legacyDeltas, now)
	if err != nil {
		return fmt.Errorf("sync: apply node traffic batch: %w", err)
	}
	s.notifyDeactivatedTokens(res.DeactivatedTokens)
	if res.ActiveStatusChanged {
		return s.syncUsersLiveWithRevoked(ctx, res.DeactivatedEmails)
	}
	return nil
}

func (s *ClusterSyncer) applyNodeTrafficBatchLocked(
	ctx context.Context,
	entries []store.NodeTrafficBatchEntry,
	legacyDeltas []store.TrafficCounterEntry,
	now time.Time,
) (store.ApplyNodeTrafficBatchResult, error) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()
	return s.store.ApplyNodeTrafficBatch(ctx, entries, store.ApplyNodeTrafficBatchOptions{
		Now:                      now,
		ResolveSubscriptionEmail: resolveSubscriptionTrafficEmail,
		LegacyDeltas:             legacyDeltas,
	})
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
	if baseEmail, _, ok := topology.ParseChainUserEmail(email); ok {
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
// adds uplink + downlink traffic deltas per user in PostgreSQL, automatically transitions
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
		email, ok := resolveSubscriptionTrafficEmail(d.Username)
		if !ok {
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

	activeStatusChanged, deactivatedTokens, deactivatedEmails, err := s.applyTrafficAndQuotasLocked(ctx, deltaByEmail, now)
	if err != nil {
		return err
	}
	s.notifyDeactivatedTokens(deactivatedTokens)
	if activeStatusChanged {
		return s.syncUsersLiveWithRevoked(ctx, deactivatedEmails)
	}
	return nil
}

func (s *ClusterSyncer) applyTrafficAndQuotasLocked(ctx context.Context, deltaByEmail map[string]int64, now time.Time) (bool, []string, []string, error) {
	s.quotaMu.Lock()
	defer s.quotaMu.Unlock()

	subs, err := s.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return false, nil, nil, fmt.Errorf("sync: list subscriptions for traffic and quotas: %w", err)
	}

	activeStatusChanged := false
	var deactivatedTokens []string
	var deactivatedEmails []string
	for _, sub := range subs {
		changed, deactivated, err := s.processSubscriptionQuotaLocked(ctx, sub, deltaByEmail[sub.XrayEmail], now)
		if err != nil {
			return false, nil, nil, err
		}
		if changed {
			activeStatusChanged = true
		}
		if deactivated {
			if sub.SubToken != "" {
				deactivatedTokens = append(deactivatedTokens, sub.SubToken)
			}
			if sub.XrayEmail != "" {
				deactivatedEmails = append(deactivatedEmails, sub.XrayEmail)
			}
		}
	}
	return activeStatusChanged, deactivatedTokens, deactivatedEmails, nil
}

func (s *ClusterSyncer) processSubscriptionQuotaLocked(ctx context.Context, sub store.Subscription, delta int64, now time.Time) (bool, bool, error) {
	prevStatus := sub.Status

	// 1. Process scheduled quota resets before applying new traffic deltas.
	resetApplied, exists, err := s.applyScheduledResetLocked(ctx, &sub, now)
	if err != nil || !exists {
		return false, false, err
	}

	// 2. Apply incremental uplink + downlink bytes for this subscription.
	exists, err = s.applySubscriptionTrafficDeltaLocked(ctx, &sub, delta)
	if err != nil || !exists {
		return false, false, err
	}

	// 3. Evaluate automatic status transitions (never auto-enable manually disabled subscriptions).
	if store.EvaluateSubscriptionQuotaStatus(sub, now, resetApplied) == prevStatus {
		return false, false, nil
	}
	return s.reconcileSubscriptionStatusLocked(ctx, sub, now, resetApplied)
}

func (s *ClusterSyncer) applyScheduledResetLocked(ctx context.Context, sub *store.Subscription, now time.Time) (resetApplied bool, exists bool, err error) {
	if !store.ShouldResetSubscriptionTraffic(*sub, now) {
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

func (s *ClusterSyncer) reconcileSubscriptionStatusLocked(ctx context.Context, sub store.Subscription, now time.Time, resetApplied bool) (bool, bool, error) {
	if s.beforeStatusReloadHook != nil {
		s.beforeStatusReloadHook(sub.ID)
	}
	fresh, err := s.store.GetSubscriptionByID(ctx, sub.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("sync: reload subscription %q for status update: %w", sub.XrayEmail, err)
	}
	// Never overwrite a concurrent administrative "disabled" status transition.
	if fresh.Status == topology.UserStatusDisabled {
		return false, false, nil
	}
	// Re-evaluate against the freshly reloaded record in case limits/expiry/status changed concurrently.
	freshTarget := store.EvaluateSubscriptionQuotaStatus(*fresh, now, resetApplied)
	if freshTarget == fresh.Status {
		return false, false, nil
	}
	prevFreshStatus := fresh.Status
	fresh.Status = freshTarget
	if err := s.store.UpdateSubscription(ctx, fresh); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("sync: update status for subscription %q: %w", sub.XrayEmail, err)
	}
	prevEffectiveActive := fresh.UserStatus == topology.UserStatusActive && prevFreshStatus == topology.UserStatusActive
	newEffectiveActive := fresh.UserStatus == topology.UserStatusActive && freshTarget == topology.UserStatusActive
	return prevEffectiveActive != newEffectiveActive, prevEffectiveActive && !newEffectiveActive, nil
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
