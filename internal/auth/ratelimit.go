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
// IPv6 address keys are normalized to their /64 prefix so /64 address rotation cannot bypass limits.
// When denied, retryAfter indicates how long the caller must wait.
func (rl *RateLimiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	if rl == nil {
		return true, 0
	}
	key = normalizeRateLimitKey(key)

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

func activeTimestampCount(e *rateWindowEntry, cutoff time.Time) int {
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

func (rl *RateLimiter) findEvictionVictimLocked(cutoff time.Time) (string, bool) {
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

func (rl *RateLimiter) evictLocked(cutoff time.Time) {
	// First pass: remove all entries whose active timestamps have expired.
	for k, e := range rl.entries {
		if !e.lastSeen.After(cutoff) || activeTimestampCount(e, cutoff) == 0 {
			delete(rl.entries, k)
		}
	}
	// Second pass: if still at capacity, prefer evicting non-throttled lowest-count
	// buckets before evicting actively rate-limited buckets (breaking ties by oldest lastSeen).
	for len(rl.entries) >= rl.maxEntries {
		victimKey, found := rl.findEvictionVictimLocked(cutoff)
		if !found {
			break
		}
		delete(rl.entries, victimKey)
	}
}

var defaultTrustedProxyPrefixes = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
}

// DefaultTrustedProxyPrefixes returns a fresh copy of the default loopback CIDR
// prefixes trusted when trustProxy is true and no explicit trustedProxies are given.
func DefaultTrustedProxyPrefixes() []netip.Prefix {
	return append([]netip.Prefix(nil), defaultTrustedProxyPrefixes...)
}

// ClientIP extracts a normalized client IP key for rate limiting and audit logging.
// IPv6 addresses are bucketed to their /64 prefix so /64 address rotation cannot bypass limits.
// By default (trustProxy=false), X-Real-IP / X-Forwarded-For headers are ignored
// so callers cannot spoof arbitrary IPs to bypass rate limiting.
// When trustProxy=true and RemoteAddr belongs to trustedProxies (defaulting to
// loopback 127.0.0.0/8 and ::1/128 when omitted/nil), a valid proxy-overwritten
// X-Real-IP header is preferred first (last header line wins) unless that value
// itself matches trustedProxies (multi-hop proxy chain), in which case
// X-Forwarded-For is walked right-to-left past intermediate trustedProxies hops
// across all header lines and comma-separated tokens (stopping fail-closed on
// any empty, malformed, or zoned token).
func ClientIP(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) string {
	if r == nil {
		return "unknown"
	}
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if trustProxy && isTrustedProxyIP(remoteIP, trustedProxies) {
		if xri, ok := extractRightmostXRealIP(r.Header); ok {
			if !isTrustedProxyIP(xri, trustedProxies) {
				return formatClientIPKey(xri)
			}
			if ip, ok := extractClientXFF(r.Header, trustedProxies); ok {
				return formatClientIPKey(ip)
			}
			return formatClientIPKey(xri)
		}
		if ip, ok := extractClientXFF(r.Header, trustedProxies); ok {
			return formatClientIPKey(ip)
		}
	}
	if remoteIP.IsValid() {
		return formatClientIPKey(remoteIP)
	}
	return "unknown"
}

func extractRightmostXRealIP(h http.Header) (netip.Addr, bool) {
	xriVals := h.Values("X-Real-IP")
	if len(xriVals) == 0 {
		return netip.Addr{}, false
	}
	// Only inspect the rightmost X-Real-IP header line fail-closed so an invalid
	// or empty proxy-appended line never falls back to an earlier spoofed header.
	ip, err := netip.ParseAddr(strings.TrimSpace(xriVals[len(xriVals)-1]))
	if err != nil || !ip.IsValid() || ip.Zone() != "" {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}

func extractClientXFF(h http.Header, trustedProxies []netip.Prefix) (netip.Addr, bool) {
	xffVals := h.Values("X-Forwarded-For")
	var lastTrusted netip.Addr
	for idx := len(xffVals) - 1; idx >= 0; idx-- {
		parts := strings.Split(xffVals[idx], ",")
		for i := len(parts) - 1; i >= 0; i-- {
			token := strings.TrimSpace(parts[i])
			ip, err := netip.ParseAddr(token)
			if err != nil || !ip.IsValid() || ip.Zone() != "" {
				// Stop fail-closed at any empty, malformed, or zoned token so we
				// never walk past a proxy-appended hop into attacker-spoofed entries.
				if lastTrusted.IsValid() {
					return lastTrusted, true
				}
				return netip.Addr{}, false
			}
			ip = ip.Unmap()
			if !isTrustedProxyIP(ip, trustedProxies) {
				return ip, true
			}
			lastTrusted = ip
		}
	}
	if lastTrusted.IsValid() {
		return lastTrusted, true
	}
	return netip.Addr{}, false
}
func formatClientIPKey(ip netip.Addr) string {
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

func normalizeRateLimitKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "unknown"
	}
	if ip, err := netip.ParseAddr(trimmed); err == nil && ip.IsValid() && ip.Zone() == "" {
		return formatClientIPKey(ip)
	}
	return trimmed
}

func isTrustedProxyRemote(remoteAddr string, trustedProxies []netip.Prefix) bool {
	return isTrustedProxyIP(parseRemoteIP(remoteAddr), trustedProxies)
}

func isTrustedProxyIP(ip netip.Addr, trustedProxies []netip.Prefix) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	prefixes := trustedProxies
	if prefixes == nil {
		prefixes = defaultTrustedProxyPrefixes
	}
	for _, pfx := range prefixes {
		if !pfx.IsValid() || pfx.Bits() == 0 || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() || pfx != pfx.Masked() {
			continue
		}
		if pfx.Contains(ip) {
			return true
		}
	}
	return false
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
	if err != nil || !ip.IsValid() || ip.Zone() != "" {
		return netip.Addr{}
	}
	return ip.Unmap()
}
