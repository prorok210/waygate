package sync

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// QuotaEngine reconciles cumulative and delta traffic accounting, scheduled UTC resets, and quota status transitions.
//
// Lock invariant: mu serializes ApplyNodeTrafficBatch PostgreSQL transactions and is released
// before triggering live user sync or acquiring ClusterSyncer.nodeLocks.
type QuotaEngine struct {
	syncer *ClusterSyncer
	mu     sync.Mutex
}

// ApplyTrafficDeltas implements metrics.TrafficHandler by delegating to the atomic batched ApplyNodeTraffic path.
func (q *QuotaEngine) ApplyTrafficDeltas(ctx context.Context, _ int64, ts int64, deltas []metrics.TrafficDelta) error {
	var nodes []metrics.NodeTrafficSnapshot
	if len(deltas) > 0 {
		nodes = []metrics.NodeTrafficSnapshot{{
			NodeID:   0,
			Mode:     metrics.TrafficAccountingModeLegacy,
			Counters: deltas,
		}}
	}
	return q.ApplyNodeTraffic(ctx, ts, nodes)
}

// SetOnTokenDeactivated registers an optional callback invoked whenever background
// traffic quota or expiration processing deactivates a subscription token.
func (q *QuotaEngine) SetOnTokenDeactivated(fn func(token string)) {
	s := q.syncer
	if s == nil {
		return
	}
	s.hooks.setOnTokenDeactivated(fn)
}

func (q *QuotaEngine) notifyDeactivatedTokens(tokens []string) {
	s := q.syncer
	if s == nil || len(tokens) == 0 {
		return
	}
	fn := s.hooks.tokenDeactivatedFn()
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
func (q *QuotaEngine) ApplyNodeTraffic(ctx context.Context, ts int64, nodes []metrics.NodeTrafficSnapshot) error {
	s := q.syncer
	if err := ctx.Err(); err != nil {
		return err
	}
	now := s.now().UTC()
	if ts > 0 {
		now = time.Unix(ts, 0).UTC()
	}

	entries, legacyDeltas := convertNodeTrafficSnapshots(nodes)

	res, err := q.applyNodeTrafficBatchLocked(ctx, entries, legacyDeltas, now)
	if err != nil {
		return fmt.Errorf("sync: apply node traffic batch: %w", err)
	}
	q.notifyDeactivatedTokens(res.DeactivatedTokens)
	if res.ActiveStatusChanged {
		return s.getReconciler().syncUsersLiveWithRevoked(ctx, res.DeactivatedEmails)
	}
	return nil
}

func (q *QuotaEngine) applyNodeTrafficBatchLocked(
	ctx context.Context,
	entries []store.NodeTrafficBatchEntry,
	legacyDeltas []store.TrafficCounterEntry,
	now time.Time,
) (store.ApplyNodeTrafficBatchResult, error) {
	s := q.syncer
	q.mu.Lock()
	defer q.mu.Unlock()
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
