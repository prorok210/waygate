package sub

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultRateLimitPerMin is the sustained per-client request rate on the
	// subscription listener (requests per minute).
	DefaultRateLimitPerMin = 60
	// DefaultRateLimitBurst is the default token-bucket burst capacity per client key.
	DefaultRateLimitBurst = 40
	// DefaultRateLimitMaxEntries caps tracked client buckets in memory.
	DefaultRateLimitMaxEntries = 8192
)

type rateBucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

// subRateLimiter is a bounded, concurrency-safe per-IP token-bucket rate limiter
// for the public subscription listener. Memory is strictly capped at maxEntries,
// preferring eviction of fully refilled and non-throttled buckets before actively
// throttled entries.
type subRateLimiter struct {
	mu         sync.Mutex
	maxPerMin  int
	burst      int
	maxEntries int
	ratePerSec float64
	clock      func() time.Time
	buckets    map[string]*rateBucket
}

func newSubRateLimiter(maxPerMin, burst, maxEntries int, clock func() time.Time) *subRateLimiter {
	if maxPerMin <= 0 {
		maxPerMin = DefaultRateLimitPerMin
	}
	if burst <= 0 {
		burst = DefaultRateLimitBurst
	}
	if maxEntries <= 0 {
		maxEntries = DefaultRateLimitMaxEntries
	}
	if clock == nil {
		clock = time.Now
	}
	return &subRateLimiter{
		maxPerMin:  maxPerMin,
		burst:      burst,
		maxEntries: maxEntries,
		ratePerSec: float64(maxPerMin) / 60.0,
		clock:      clock,
		buckets:    make(map[string]*rateBucket),
	}
}

// Allow reports whether a request for key is permitted at the current clock time.
// When denied, retryAfter is at least 1 second.
func (rl *subRateLimiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	if rl == nil {
		return true, 0
	}
	if key == "" {
		key = "unknown"
	}

	now := rl.clock()
	burstCap := float64(rl.burst)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, exists := rl.buckets[key]
	if !exists {
		if len(rl.buckets) >= rl.maxEntries {
			rl.evictLocked(now, burstCap)
		}
		b = &rateBucket{
			tokens:     burstCap,
			lastRefill: now,
			lastSeen:   now,
		}
		rl.buckets[key] = b
	} else {
		b.tokens = rl.effectiveTokens(b, now, burstCap)
		b.lastRefill = now
		b.lastSeen = now
	}

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true, 0
	}

	waitSec := math.Ceil((1.0 - b.tokens) / rl.ratePerSec)
	if waitSec < 1 {
		waitSec = 1
	}
	return false, time.Duration(waitSec) * time.Second
}

// Len returns the current number of tracked buckets (primarily for tests).
func (rl *subRateLimiter) Len() int {
	if rl == nil {
		return 0
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.buckets)
}

func (rl *subRateLimiter) effectiveTokens(b *rateBucket, now time.Time, burstCap float64) float64 {
	tokens := b.tokens
	if elapsed := now.Sub(b.lastRefill).Seconds(); elapsed > 0 {
		tokens += elapsed * rl.ratePerSec
		if tokens > burstCap {
			tokens = burstCap
		}
	}
	return tokens
}

func (rl *subRateLimiter) evictLocked(now time.Time, burstCap float64) {
	// Pass 1: drop all fully refilled buckets (zero state loss).
	for k, b := range rl.buckets {
		if rl.effectiveTokens(b, now, burstCap) >= burstCap {
			delete(rl.buckets, k)
		}
	}
	if len(rl.buckets) < rl.maxEntries {
		return
	}

	// Pass 2: evict non-throttled buckets (effectiveTokens >= 1) before actively
	// throttled buckets (effectiveTokens < 1). Within each tier, evict the bucket
	// with the most remaining tokens (least abusive) and oldest lastSeen.
	for len(rl.buckets) >= rl.maxEntries {
		var (
			victimKey       string
			victimThrottled bool
			victimTokens    float64
			victimLastSeen  time.Time
			hasVictim       bool
		)
		for k, b := range rl.buckets {
			eff := rl.effectiveTokens(b, now, burstCap)
			throttled := eff < 1.0
			if !hasVictim || isBetterEvictionVictim(throttled, eff, b.lastSeen, k, victimThrottled, victimTokens, victimLastSeen, victimKey) {
				victimKey = k
				victimThrottled = throttled
				victimTokens = eff
				victimLastSeen = b.lastSeen
				hasVictim = true
			}
		}
		if !hasVictim {
			break
		}
		delete(rl.buckets, victimKey)
	}
}

func isBetterEvictionVictim(
	candThrottled bool, candTokens float64, candSeen time.Time, candKey string,
	curThrottled bool, curTokens float64, curSeen time.Time, curKey string,
) bool {
	// Always prefer evicting a non-throttled bucket over an actively throttled one.
	if candThrottled != curThrottled {
		return !candThrottled
	}
	// Within the same tier, prefer evicting the older entry first, then more remaining tokens.
	if !candSeen.Equal(curSeen) {
		return candSeen.Before(curSeen)
	}
	if candTokens != curTokens {
		return candTokens > curTokens
	}
	return candKey < curKey
}

var defaultSubTrustedProxyPrefixes = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
}

func isTrustedSubProxy(ip netip.Addr, trustedProxies []netip.Prefix) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	prefixes := trustedProxies
	if prefixes == nil {
		prefixes = defaultSubTrustedProxyPrefixes
	}
	for _, pfx := range prefixes {
		if pfx.Contains(ip) {
			return true
		}
	}
	return false
}

// clientRateKey extracts the normalized rate-limit key for r.
// IPv4 addresses are keyed individually; IPv6 addresses are bucketed to /64 so
// address rotation within a /64 allocation cannot bypass rate limits.
// When trustProxy is true and r.RemoteAddr matches trustedProxies (defaulting
// to loopback 127.0.0.0/8 and ::1/128 when nil), a rightmost valid untrusted
// X-Real-IP is preferred first; if X-Real-IP is absent or itself belongs to
// trustedProxies (multi-hop reverse proxy), the rightmost untrusted valid IP in
// X-Forwarded-For across all header lines is used. Proxy headers are ignored when
// trustProxy is false or r.RemoteAddr is not in trustedProxies.
func clientRateKey(r *http.Request, trustProxy bool, trustedProxies []netip.Prefix) string {
	if r == nil {
		return "unknown"
	}
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if trustProxy && isTrustedSubProxy(remoteIP, trustedProxies) {
		var trustedFallback netip.Addr
		if xri, ok := extractRightmostXRealIP(r.Header); ok {
			if !isTrustedSubProxy(xri, trustedProxies) {
				return bucketClientIP(xri)
			}
			trustedFallback = xri
		}
		if xff, untrusted, ok := extractRightmostUntrustedXFF(r.Header, trustedProxies); ok {
			if untrusted || !trustedFallback.IsValid() {
				return bucketClientIP(xff)
			}
		}
		if trustedFallback.IsValid() {
			return bucketClientIP(trustedFallback)
		}
	}
	if remoteIP.IsValid() {
		return bucketClientIP(remoteIP)
	}
	return "unknown"
}

func extractRightmostXRealIP(h http.Header) (netip.Addr, bool) {
	vals := h.Values("X-Real-IP")
	for i := len(vals) - 1; i >= 0; i-- {
		if ip, ok := parseHeaderIP(vals[i]); ok {
			return ip, true
		}
	}
	return netip.Addr{}, false
}

func extractRightmostUntrustedXFF(h http.Header, trustedProxies []netip.Prefix) (netip.Addr, bool, bool) {
	vals := h.Values("X-Forwarded-For")
	var fallback netip.Addr
	for i := len(vals) - 1; i >= 0; i-- {
		parts := strings.Split(vals[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if ip, ok := parseHeaderIP(parts[j]); ok {
				if !isTrustedSubProxy(ip, trustedProxies) {
					return ip, true, true
				}
				fallback = ip
			}
		}
	}
	return fallback, false, fallback.IsValid()
}

func parseHeaderIP(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	ip, err := netip.ParseAddr(s)
	if err != nil || !ip.IsValid() || ip.Zone() != "" {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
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

func bucketClientIP(ip netip.Addr) string {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return "unknown"
	}
	if ip.Is6() {
		prefix, err := ip.Prefix(64)
		if err == nil {
			return prefix.Masked().String()
		}
	}
	return ip.String()
}
