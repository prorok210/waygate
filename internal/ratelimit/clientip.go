package ratelimit

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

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
// When trustProxy is false, forwarded headers are ignored fail-closed.
// When trustProxy is true and RemoteAddr belongs to trustedProxies (defaulting to loopback
// when nil), X-Forwarded-For is walked right-to-left past trusted proxy hops fail-closed
// (matching mirror_proxy.go), falling back to a valid rightmost X-Real-IP header only when
// X-Forwarded-For is absent.
func ClientIP(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) string {
	if r == nil {
		return "unknown"
	}
	remoteIP := ParseRemoteIP(r.RemoteAddr)
	if trustProxy && IsTrustedProxyIP(remoteIP, trustedProxies) {
		if len(r.Header.Values("X-Forwarded-For")) > 0 {
			if ip, ok := extractClientXFF(r.Header, trustedProxies); ok {
				return FormatClientIPKey(ip)
			}
			if remoteIP.IsValid() {
				return FormatClientIPKey(remoteIP)
			}
			return "unknown"
		}
		if xri, ok := extractRightmostXRealIP(r.Header); ok {
			return FormatClientIPKey(xri)
		}
	}
	if remoteIP.IsValid() {
		return FormatClientIPKey(remoteIP)
	}
	return "unknown"
}

// ExactClientAddr extracts the trusted-proxy-aware client IP address without IPv6 /64 bucketing
// (used for CIDR allow-lists and diagnostics). Returns an invalid netip.Addr when unavailable.
func ExactClientAddr(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) netip.Addr {
	if r == nil {
		return netip.Addr{}
	}
	remoteIP := ParseRemoteIP(r.RemoteAddr)
	if trustProxy && IsTrustedProxyIP(remoteIP, trustedProxies) {
		if len(r.Header.Values("X-Forwarded-For")) > 0 {
			if ip, ok := extractClientXFF(r.Header, trustedProxies); ok {
				return ip.Unmap()
			}
			if remoteIP.IsValid() {
				return remoteIP.Unmap()
			}
			return netip.Addr{}
		}
		if xri, ok := extractRightmostXRealIP(r.Header); ok {
			return xri.Unmap()
		}
	}
	if remoteIP.IsValid() {
		return remoteIP.Unmap()
	}
	return netip.Addr{}
}

// RightmostForwardedProto returns the rightmost non-empty X-Forwarded-Proto token, or "".
func RightmostForwardedProto(r *http.Request) string {
	if r == nil {
		return ""
	}
	vals := r.Header.Values("X-Forwarded-Proto")
	if len(vals) == 0 {
		return ""
	}
	parts := strings.Split(vals[len(vals)-1], ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if tok := strings.TrimSpace(parts[i]); tok != "" {
			return strings.ToLower(tok)
		}
	}
	return ""
}

// IsSecureRequest reports whether r arrived over direct TLS or via a trusted reverse proxy
// advertising X-Forwarded-Proto: https (rightmost value wins, fail-closed on trailing empty value).
func IsSecureRequest(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if !trustProxy || !IsTrustedProxyRemote(r.RemoteAddr, trustedProxies) {
		return false
	}
	vals := r.Header.Values("X-Forwarded-Proto")
	if len(vals) == 0 {
		return false
	}
	parts := strings.Split(vals[len(vals)-1], ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if tok := strings.TrimSpace(parts[i]); tok != "" {
			return strings.EqualFold(tok, "https")
		}
	}
	return false
}

// IsTrustedProxyRemote reports whether remoteAddr belongs to trustedProxies (defaulting to loopback when nil).
func IsTrustedProxyRemote(remoteAddr string, trustedProxies []netip.Prefix) bool {
	return IsTrustedProxyIP(ParseRemoteIP(remoteAddr), trustedProxies)
}

// IsTrustedProxyIP reports whether ip belongs to trustedProxies (defaulting to loopback when nil).
func IsTrustedProxyIP(ip netip.Addr, trustedProxies []netip.Prefix) bool {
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

// ParseRemoteIP extracts an unmapped IP address from an http.Request.RemoteAddr string.
func ParseRemoteIP(remoteAddr string) netip.Addr {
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

func extractRightmostXRealIP(h http.Header) (netip.Addr, bool) {
	xriVals := h.Values("X-Real-IP")
	if len(xriVals) == 0 {
		return netip.Addr{}, false
	}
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
				if lastTrusted.IsValid() {
					return lastTrusted, true
				}
				return netip.Addr{}, false
			}
			ip = ip.Unmap()
			if !IsTrustedProxyIP(ip, trustedProxies) {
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
