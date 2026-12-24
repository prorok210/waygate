package main

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	defaultIPHistoryFlushInterval         = 60 * time.Second
	defaultIPHistoryThrottleTTL           = 10 * time.Minute
	defaultSubscriptionIPHistoryRetention = 30 * 24 * time.Hour
)

type ipHistoryThrottleKey struct {
	email string
	ip    string
}

type ipHistoryThrottleEntry struct {
	lastFlushedAt time.Time
	lastNodeID    int64
}

// ipHistoryRecorder throttles repeated sightings of the same (subscription, IP, node)
// pair before flushing batched upserts to PostgreSQL.
type ipHistoryRecorder struct {
	mu            sync.Mutex
	flushInterval time.Duration
	throttleTTL   time.Duration
	seen          map[ipHistoryThrottleKey]ipHistoryThrottleEntry
}

func newIPHistoryRecorder(flushInterval time.Duration) *ipHistoryRecorder {
	if flushInterval <= 0 {
		flushInterval = defaultIPHistoryFlushInterval
	}
	return &ipHistoryRecorder{
		flushInterval: flushInterval,
		throttleTTL:   max(defaultIPHistoryThrottleTTL, 5*flushInterval),
		seen:          make(map[ipHistoryThrottleKey]ipHistoryThrottleEntry),
	}
}

func collectObservedSnapshotIPs(snapshots []metrics.NodeSnapshot, nowUTC time.Time) map[ipHistoryThrottleKey]store.SubscriptionIPObservation {
	best := make(map[ipHistoryThrottleKey]store.SubscriptionIPObservation)
	for _, snap := range snapshots {
		if !snap.Reachable || !snap.XrayUp || len(snap.UserOnlineIPs) == 0 {
			continue
		}
		mergeObservedSnapshotIPs(best, snap, nowUTC.Unix())
	}
	return best
}

func mergeObservedSnapshotIPs(best map[ipHistoryThrottleKey]store.SubscriptionIPObservation, snap metrics.NodeSnapshot, nowUnix int64) {
	fallbackTS := snap.Timestamp
	if fallbackTS <= 0 {
		fallbackTS = nowUnix
	}
	for _, entry := range snap.UserOnlineIPs {
		email := normalizeObservedSubscriptionEmail(entry.Username)
		if email == "" {
			continue
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(entry.IP))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if addr.IsLoopback() || addr.IsUnspecified() {
			continue
		}
		ts := entry.LastSeen
		if ts <= 0 {
			ts = fallbackTS
		}
		obs := store.SubscriptionIPObservation{
			XrayEmail:  email,
			IP:         addr.String(),
			NodeID:     snap.NodeID,
			ObservedAt: time.Unix(ts, 0).UTC(),
		}
		key := ipHistoryThrottleKey{email: email, ip: obs.IP}
		prev, exists := best[key]
		if !exists || obs.ObservedAt.After(prev.ObservedAt) || (obs.ObservedAt.Equal(prev.ObservedAt) && obs.NodeID > prev.NodeID) {
			best[key] = obs
		}
	}
}

func (r *ipHistoryRecorder) CollectDue(snapshots []metrics.NodeSnapshot, now time.Time) []store.SubscriptionIPObservation {
	if r == nil || len(snapshots) == 0 {
		return nil
	}
	nowUTC := now.UTC()
	best := collectObservedSnapshotIPs(snapshots, nowUTC)

	r.mu.Lock()
	defer r.mu.Unlock()

	evictBefore := nowUTC.Add(-r.throttleTTL)
	for k, v := range r.seen {
		if v.lastFlushedAt.Before(evictBefore) {
			delete(r.seen, k)
		}
	}

	if len(best) == 0 {
		return nil
	}

	due := make([]store.SubscriptionIPObservation, 0, len(best))
	for key, obs := range best {
		prev, exists := r.seen[key]
		if !exists || prev.lastNodeID != obs.NodeID || nowUTC.Sub(prev.lastFlushedAt) >= r.flushInterval {
			due = append(due, obs)
		}
	}
	return due
}

func (r *ipHistoryRecorder) MarkFlushed(observations []store.SubscriptionIPObservation, now time.Time) {
	if r == nil || len(observations) == 0 {
		return
	}
	nowUTC := now.UTC()
	r.mu.Lock()
	for _, obs := range observations {
		r.seen[ipHistoryThrottleKey{email: obs.XrayEmail, ip: obs.IP}] = ipHistoryThrottleEntry{
			lastFlushedAt: nowUTC,
			lastNodeID:    obs.NodeID,
		}
	}
	r.mu.Unlock()
}

func normalizeObservedSubscriptionEmail(raw string) string {
	email := strings.TrimSpace(raw)
	if email == "" {
		return ""
	}
	if base, _, ok := topology.ParseChainUserEmail(email); ok {
		email = strings.TrimSpace(base)
	}
	return email
}

func (a *App) recordObservedIPHistory(ctx context.Context, snapshots []metrics.NodeSnapshot, ts int64) {
	if a == nil || a.store == nil || a.ipHistory == nil {
		return
	}
	now := time.Unix(ts, 0).UTC()
	if ts <= 0 {
		now = a.clock().UTC()
	}
	due := a.ipHistory.CollectDue(snapshots, now)
	if len(due) == 0 {
		return
	}
	if _, err := a.store.RecordSubscriptionIPObservations(ctx, due); err != nil {
		if ctx.Err() == nil {
			a.logger.Warn("subscription ip history persistence failed", "count", len(due), "error", err.Error())
		}
		return
	}
	a.ipHistory.MarkFlushed(due, now)
}
