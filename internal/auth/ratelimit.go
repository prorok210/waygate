package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/prorok210/waygate/internal/ratelimit"
)

const (
	DefaultRateLimitMax        = ratelimit.DefaultMax
	DefaultRateLimitWindow     = ratelimit.DefaultWindow
	DefaultRateLimitMaxEntries = ratelimit.DefaultMaxEntries
)

// RateLimiter is a bounded in-memory sliding-window rate limiter keyed by client IP.
type RateLimiter = ratelimit.Limiter

// RateLimiterConfig configures a RateLimiter.
type RateLimiterConfig = ratelimit.Config

// NewRateLimiter creates a bounded sliding-window RateLimiter with safe defaults.
func NewRateLimiter(cfg RateLimiterConfig) *RateLimiter {
	return ratelimit.New(cfg)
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
	return ratelimit.FormatClientIPKey(ip)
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
