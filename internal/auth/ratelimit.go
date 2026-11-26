package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRateLimitMax        = 10
	DefaultRateLimitWindow     = time.Minute
	DefaultRateLimitMaxEntries = 4096
)

type rateWindowEntry struct {
	timestamps []time.Time
	lastSeen   time.Time
}

// RateLimiter is a bounded in-memory sliding-window rate limiter keyed by client IP.
// Memory usage is strictly capped at maxEntries via stale pruning and oldest-entry eviction.
type RateLimiter struct {
	mu         sync.Mutex
	limit      int
	window     time.Duration
	maxEntries int
	now        func() time.Time
	entries    map[string]*rateWindowEntry
}

// RateLimiterConfig configures a RateLimiter.
type RateLimiterConfig struct {
	Limit      int
	Window     time.Duration
	MaxEntries int
	Now        func() time.Time
}

// NewRateLimiter creates a bounded sliding-window RateLimiter with safe defaults.
func NewRateLimiter(cfg RateLimiterConfig) *RateLimiter {
	limit := cfg.Limit
	if limit <= 0 {
		limit = DefaultRateLimitMax
	}
	window := cfg.Window
	if window <= 0 {
		window = DefaultRateLimitWindow
	}
	maxEntries := cfg.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultRateLimitMaxEntries
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &RateLimiter{
		limit:      limit,
		window:     window,
		maxEntries: maxEntries,
		now:        nowFn,
		entries:    make(map[string]*rateWindowEntry),
	}
}

// Allow checks whether key is allowed to make a request at the current time.
// When denied, retryAfter indicates how long the caller must wait.
func (rl *RateLimiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	if rl == nil {
		return true, 0
	}
	if key == "" {
		key = "unknown"
	}

	now := rl.now()
	cutoff := now.Add(-rl.window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	entry, exists := rl.entries[key]
	if !exists {
		if len(rl.entries) >= rl.maxEntries {
			rl.evictLocked(cutoff)
		}
		entry = &rateWindowEntry{
			timestamps: make([]time.Time, 0, rl.limit),
		}
		rl.entries[key] = entry
	}

	// Compact expired timestamps within this key's sliding window.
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

// Len returns the current number of tracked client keys (primarily for tests/metrics).
func (rl *RateLimiter) Len() int {
	if rl == nil {
		return 0
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.entries)
}

func (rl *RateLimiter) evictLocked(cutoff time.Time) {
	// First pass: remove all entries whose latest activity is outside the active window.
	for k, e := range rl.entries {
		if !e.lastSeen.After(cutoff) {
			delete(rl.entries, k)
		}
	}
	// Second pass: if still at capacity, evict the single least-recently-seen entry.
	for len(rl.entries) >= rl.maxEntries {
		var oldestKey string
		var oldestSeen time.Time
		first := true
		for k, e := range rl.entries {
			if first || e.lastSeen.Before(oldestSeen) {
				oldestKey = k
				oldestSeen = e.lastSeen
				first = false
			}
		}
		if first {
			break
		}
		delete(rl.entries, oldestKey)
	}
}

// ClientIP extracts a normalized client IP key for rate limiting.
// By default (trustProxy=false), X-Forwarded-For / X-Real-IP headers are ignored
// so callers cannot spoof arbitrary IPs to bypass rate limiting.
// When trustProxy=true and RemoteAddr is loopback, X-Forwarded-For is scanned
// backwards across all header lines and comma-separated tokens (taking the rightmost
// valid IP from the last header line) so multiple header lines cannot be spoofed.
func ClientIP(r *http.Request, trustProxy bool) string {
	if r == nil {
		return "unknown"
	}
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if trustProxy && remoteIP.IsValid() && remoteIP.IsLoopback() {
		xffVals := r.Header.Values("X-Forwarded-For")
		for h := len(xffVals) - 1; h >= 0; h-- {
			parts := strings.Split(xffVals[h], ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip, err := netip.ParseAddr(strings.TrimSpace(parts[i])); err == nil && ip.IsValid() && ip.Zone() == "" {
					return ip.Unmap().String()
				}
			}
		}
		xriVals := r.Header.Values("X-Real-IP")
		for h := len(xriVals) - 1; h >= 0; h-- {
			if ip, err := netip.ParseAddr(strings.TrimSpace(xriVals[h])); err == nil && ip.IsValid() && ip.Zone() == "" {
				return ip.Unmap().String()
			}
		}
	}
	if remoteIP.IsValid() {
		return remoteIP.Unmap().String()
	}
	return "unknown"
}

func isLoopbackRemote(remoteAddr string) bool {
	ip := parseRemoteIP(remoteAddr)
	return ip.IsValid() && ip.IsLoopback()
}

func parseRemoteIP(remoteAddr string) netip.Addr {
	addr := strings.TrimSpace(remoteAddr)
	if addr == "" {
		return netip.Addr{}
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	ip, err := netip.ParseAddr(strings.Trim(addr, "[]"))
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}
