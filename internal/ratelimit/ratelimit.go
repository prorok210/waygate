package ratelimit

import (
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultMax is the default maximum number of allowed attempts per window.
	DefaultMax = 10
	// DefaultWindow is the default sliding window duration.
	DefaultWindow = time.Minute
	// DefaultMaxEntries is the default cap on tracked keys.
	DefaultMaxEntries = 4096
)

type windowEntry struct {
	timestamps []time.Time
	lastSeen   time.Time
}

// Limiter is a bounded in-memory sliding-window rate limiter keyed by client IP.
// Memory usage is strictly capped at maxEntries via stale pruning and oldest-entry eviction.
type Limiter struct {
	mu         sync.Mutex
	limit      int
	window     time.Duration
	maxEntries int
	now        func() time.Time
	entries    map[string]*windowEntry
}

// Config configures a Limiter.
type Config struct {
	Limit      int
	Window     time.Duration
	MaxEntries int
	Now        func() time.Time
}

// New creates a bounded sliding-window Limiter with safe defaults.
func New(cfg Config) *Limiter {
	limit := cfg.Limit
	if limit <= 0 {
		limit = DefaultMax
	}
	window := cfg.Window
	if window <= 0 {
		window = DefaultWindow
	}
	maxEntries := cfg.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Limiter{
		limit:      limit,
		window:     window,
		maxEntries: maxEntries,
		now:        nowFn,
		entries:    make(map[string]*windowEntry),
	}
}

// Allow checks whether key is allowed to make a request at the current time.
// IPv6 address keys are normalized to their /64 prefix so /64 address rotation cannot bypass limits.
// When denied, retryAfter indicates how long the caller must wait.
func (rl *Limiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	if rl == nil {
		return true, 0
	}
	key = normalizeKey(key)

	now := rl.now()
	cutoff := now.Add(-rl.window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, exists := rl.entries[key]
	if !exists {
		if len(rl.entries) >= rl.maxEntries {
			rl.evictLocked(cutoff)
		}
		entry = &windowEntry{
			timestamps: make([]time.Time, 0, rl.limit),
		}
		rl.entries[key] = entry
	}

	kept := entry.timestamps[:0]
	for _, ts := range entry.timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	entry.timestamps = kept
	entry.lastSeen = now

	if len(entry.timestamps) >= rl.limit {
		wait := entry.timestamps[0].Add(rl.window).Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}

	entry.timestamps = append(entry.timestamps, now)
	return true, 0
}

// Reset clears rate-limit history for key.
func (rl *Limiter) Reset(key string) {
	if rl == nil {
		return
	}
	key = normalizeKey(key)
	rl.mu.Lock()
	delete(rl.entries, key)
	rl.mu.Unlock()
}

// Len returns the current number of tracked client keys (primarily for tests/metrics).
func (rl *Limiter) Len() int {
	if rl == nil {
		return 0
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.entries)
}

func activeTimestampCount(e *windowEntry, cutoff time.Time) int {
	n := 0
	for _, ts := range e.timestamps {
		if ts.After(cutoff) {
			n++
		}
	}
	return n
}

type evictionCandidate struct {
	key       string
	throttled bool
	count     int
	lastSeen  time.Time
}

func (c evictionCandidate) evictBefore(other evictionCandidate) bool {
	if c.throttled != other.throttled {
		return !c.throttled
	}
	if c.count != other.count {
		return c.count < other.count
	}
	if !c.lastSeen.Equal(other.lastSeen) {
		return c.lastSeen.Before(other.lastSeen)
	}
	return c.key < other.key
}

func (rl *Limiter) findEvictionVictimLocked(cutoff time.Time) (string, bool) {
	var victim evictionCandidate
	found := false
	for k, e := range rl.entries {
		cnt := activeTimestampCount(e, cutoff)
		cand := evictionCandidate{
			key:       k,
			throttled: cnt >= rl.limit,
			count:     cnt,
			lastSeen:  e.lastSeen,
		}
		if !found || cand.evictBefore(victim) {
			victim = cand
			found = true
		}
	}
	return victim.key, found
}

func (rl *Limiter) evictLocked(cutoff time.Time) {
	for k, e := range rl.entries {
		if !e.lastSeen.After(cutoff) || activeTimestampCount(e, cutoff) == 0 {
			delete(rl.entries, k)
		}
	}
	for len(rl.entries) >= rl.maxEntries {
		victimKey, found := rl.findEvictionVictimLocked(cutoff)
		if !found {
			break
		}
		delete(rl.entries, victimKey)
	}
}

// FormatClientIPKey normalizes an IP address into a rate-limit key, bucketing IPv6
// addresses to their /64 prefix.
func FormatClientIPKey(ip netip.Addr) string {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return "unknown"
	}
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.Masked().String()
		}
	}
	return ip.String()
}

func normalizeKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "unknown"
	}
	if ip, err := netip.ParseAddr(trimmed); err == nil && ip.IsValid() && ip.Zone() == "" {
		return FormatClientIPKey(ip)
	}
	return trimmed
}
