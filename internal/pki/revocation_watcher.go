package pki

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultRevocationSyncInterval is the fallback periodic reconciliation cadence for
	// live certificate revocation enforcement when a LISTEN/NOTIFY signal is missed.
	DefaultRevocationSyncInterval = 15 * time.Second
	// DefaultRevocationQueryTimeout bounds each revocation list lookup during startup
	// seeding and periodic synchronization.
	DefaultRevocationQueryTimeout = 5 * time.Second
)

// NormalizeCertSerialHex strips delimiters, optional 0x prefix, and leading zeros,
// returning a canonical lowercase hexadecimal serial string (or empty if zero/blank).
func NormalizeCertSerialHex(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, ":", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.TrimPrefix(cleaned, "0x")
	return strings.TrimLeft(cleaned, "0")
}

// RevocationWatcherConfig configures a live certificate revocation watcher shared by
// reverse-tunnel session enforcement and direct-mode mTLS client cache eviction.
type RevocationWatcherConfig struct {
	ListRevoked  func(ctx context.Context) ([]string, error)
	Watch        func(ctx context.Context, onSerial func(serialHex string)) error
	SyncInterval time.Duration
	QueryTimeout time.Duration
	// OnRevoked is invoked once per newly observed revoked certificate serial (from
	// either live Watch notifications or periodic ListRevoked reconciliation).
	OnRevoked func(serialHex string)
	// OnSyncSet is optionally invoked on every periodic sync pass with the full
	// normalized set of revoked serials so callers can reconcile live sessions.
	OnSyncSet func(revokedSet map[string]struct{})
}

// RevocationWatcher coordinates real-time revocation notifications and periodic
// watermark-based reconciliation against a single authoritative serial source.
type RevocationWatcher struct {
	listRevoked  func(ctx context.Context) ([]string, error)
	watch        func(ctx context.Context, onSerial func(serialHex string)) error
	syncInterval time.Duration
	queryTimeout time.Duration
	onRevoked    func(serialHex string)
	onSyncSet    func(revokedSet map[string]struct{})

	mu   sync.Mutex
	seen map[string]struct{}
}

// NewRevocationWatcher constructs a RevocationWatcher with safe default intervals.
func NewRevocationWatcher(cfg RevocationWatcherConfig) *RevocationWatcher {
	syncInterval := cfg.SyncInterval
	if syncInterval <= 0 {
		syncInterval = DefaultRevocationSyncInterval
	}
	queryTimeout := cfg.QueryTimeout
	if queryTimeout <= 0 {
		queryTimeout = DefaultRevocationQueryTimeout
	}
	return &RevocationWatcher{
		listRevoked:  cfg.ListRevoked,
		watch:        cfg.Watch,
		syncInterval: syncInterval,
		queryTimeout: queryTimeout,
		onRevoked:    cfg.OnRevoked,
		onSyncSet:    cfg.OnSyncSet,
		seen:         make(map[string]struct{}),
	}
}

// Seed populates the initial watermark of already-revoked serials so pre-existing
// revocations do not trigger spurious OnRevoked callbacks on startup.
func (w *RevocationWatcher) Seed(ctx context.Context) {
	if w == nil || w.listRevoked == nil {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, w.queryTimeout)
	serials, err := w.listRevoked(checkCtx)
	cancel()
	if err != nil {
		return
	}
	w.mu.Lock()
	for _, raw := range serials {
		if norm := NormalizeCertSerialHex(raw); norm != "" {
			w.seen[norm] = struct{}{}
		}
	}
	w.mu.Unlock()
}

// Apply handles a single live revocation notification (e.g. from PostgreSQL LISTEN/NOTIFY).
func (w *RevocationWatcher) Apply(serialHex string) {
	if w == nil {
		return
	}
	norm := NormalizeCertSerialHex(serialHex)
	if norm == "" {
		return
	}
	w.mu.Lock()
	w.seen[norm] = struct{}{}
	w.mu.Unlock()

	if w.onRevoked != nil {
		w.onRevoked(norm)
	}
}

// SyncOnce fetches the current revoked serial list, invokes OnSyncSet with the full
// normalized set, and invokes OnRevoked for every serial not previously observed.
func (w *RevocationWatcher) SyncOnce(ctx context.Context) {
	if w == nil || w.listRevoked == nil {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, w.queryTimeout)
	serials, err := w.listRevoked(checkCtx)
	cancel()
	if err != nil || len(serials) == 0 {
		return
	}

	revokedSet := make(map[string]struct{}, len(serials))
	var newlyRevoked []string
	w.mu.Lock()
	for _, raw := range serials {
		norm := NormalizeCertSerialHex(raw)
		if norm == "" {
			continue
		}
		revokedSet[norm] = struct{}{}
		if _, seen := w.seen[norm]; !seen {
			w.seen[norm] = struct{}{}
			newlyRevoked = append(newlyRevoked, norm)
		}
	}
	w.mu.Unlock()

	if w.onSyncSet != nil {
		w.onSyncSet(revokedSet)
	}
	if w.onRevoked != nil {
		for _, norm := range newlyRevoked {
			w.onRevoked(norm)
		}
	}
}

// Run executes the live Watch loop and periodic SyncOnce ticker concurrently until ctx
// is canceled, waiting for both loops to exit cleanly before returning.
func (w *RevocationWatcher) Run(ctx context.Context) {
	if w == nil {
		return
	}
	var wg sync.WaitGroup
	if w.watch != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = w.watch(ctx, w.Apply)
		}()
	}
	if w.listRevoked != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(w.syncInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					w.SyncOnce(ctx)
				}
			}
		}()
	}
	wg.Wait()
}
