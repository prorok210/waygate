package agent

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	// DefaultListenAddr is the default loopback mTLS address for waygate-agent.
	DefaultListenAddr = "127.0.0.1:9223"

	// DefaultXrayGRPCAddr is the default loopback Xray gRPC API endpoint.
	DefaultXrayGRPCAddr = "127.0.0.1:10085"
)

var (
	// ErrInvalidListenAddr indicates a forbidden or malformed agent bind address.
	ErrInvalidListenAddr = errors.New("agent: invalid listen address")

	// ErrInvalidLoopbackAddr indicates a non-loopback or malformed loopback-only address.
	ErrInvalidLoopbackAddr = errors.New("agent: invalid loopback address")

	// ErrInvalidProbeURL indicates a disallowed or malformed probe target URL.
	ErrInvalidProbeURL = errors.New("agent: invalid probe URL")
)

var (
	cgnatPrefix     = netip.MustParsePrefix("100.64.0.0/10")
	zeroNetPrefix   = netip.MustParsePrefix("0.0.0.0/8")
	reservedV4      = netip.MustParsePrefix("240.0.0.0/4")
	nat64WellKnown  = netip.MustParsePrefix("64:ff9b::/96")
	nat64LocalUse   = netip.MustParsePrefix("64:ff9b:1::/48")
	discardV6Prefix = netip.MustParsePrefix("100::/64")
)

// ValidateListenAddr enforces fail-closed listener binding: only literal loopback
// (127.0.0.0/8, ::1) or private/overlay management IPs (RFC 1918, ULA fc00::/7)
// with a valid TCP port (1..65535) are allowed. Wildcards (0.0.0.0, ::),
// public IPs, link-local, CGNAT, multicast, and hostnames are strictly rejected.
func ValidateListenAddr(addr string) error {
	ip, err := parseHostPortIP(addr, ErrInvalidListenAddr)
	if err != nil {
		return err
	}
	if ip.IsUnspecified() {
		return fmt.Errorf("%w: wildcard listen address is forbidden", ErrInvalidListenAddr)
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return nil
	}
	return fmt.Errorf("%w: listen IP %s must be loopback or RFC 1918 / ULA private management address", ErrInvalidListenAddr, ip)
}

// ValidateLoopbackAddr enforces that addr is a literal loopback IP (127.0.0.0/8 or ::1)
// with a valid port (1..65535). Used for plaintext local Xray gRPC API connections.
func ValidateLoopbackAddr(addr string) error {
	ip, err := parseHostPortIP(addr, ErrInvalidLoopbackAddr)
	if err != nil {
		return err
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("%w: address %s must be loopback", ErrInvalidLoopbackAddr, ip)
	}
	return nil
}

func parseHostPortIP(addr string, sentinel error) (netip.Addr, error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" || trimmed != addr || containsControl(trimmed) {
		return netip.Addr{}, fmt.Errorf("%w: empty or malformed address", sentinel)
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: must be host:port", sentinel)
	}
	if host == "" {
		return netip.Addr{}, fmt.Errorf("%w: empty host (wildcard bind) is forbidden", sentinel)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return netip.Addr{}, fmt.Errorf("%w: port must be 1..65535", sentinel)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: host must be a literal IP address", sentinel)
	}
	if ip.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("%w: zoned IP addresses are not allowed", sentinel)
	}
	return ip.Unmap(), nil
}

// ValidateProbeURL validates an on-demand upstream probe target URL.
// It requires http:// or https://, forbids credentials, control characters,
// and (unless allowPrivate is true for unit tests) rejects loopback, RFC 1918,
// ULA, link-local, CGNAT, NAT64, multicast, unspecified, and local hostnames.
func ValidateProbeURL(rawURL string, allowPrivate bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || trimmed != rawURL || containsControl(trimmed) {
		return nil, fmt.Errorf("%w: URL is empty or contains control characters", ErrInvalidProbeURL)
	}
	if len(trimmed) > 2048 {
		return nil, fmt.Errorf("%w: URL exceeds maximum length", ErrInvalidProbeURL)
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed URL", ErrInvalidProbeURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: scheme must be http or https", ErrInvalidProbeURL)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: credentials in probe URL are forbidden", ErrInvalidProbeURL)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("%w: host is required", ErrInvalidProbeURL)
	}
	if portStr := u.Port(); portStr != "" {
		port, perr := strconv.Atoi(portStr)
		if perr != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("%w: port must be 1..65535", ErrInvalidProbeURL)
		}
	}

	if allowPrivate {
		return u, nil
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return nil, fmt.Errorf("%w: zoned IP targets are forbidden", ErrInvalidProbeURL)
		}
		if !isAllowedPublicProbeIP(ip.Unmap()) {
			return nil, fmt.Errorf("%w: private, loopback, or reserved IP targets are forbidden", ErrInvalidProbeURL)
		}
		return u, nil
	}

	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if lowerHost == "" ||
		lowerHost == "localhost" ||
		lowerHost == "ip6-localhost" ||
		lowerHost == "ip6-loopback" ||
		strings.HasSuffix(lowerHost, ".localhost") ||
		strings.HasSuffix(lowerHost, ".local") ||
		strings.HasSuffix(lowerHost, ".localdomain") ||
		strings.HasSuffix(lowerHost, ".internal") ||
		strings.HasSuffix(lowerHost, ".arpa") ||
		!strings.Contains(lowerHost, ".") {
		return nil, fmt.Errorf("%w: local or single-label hostnames are forbidden", ErrInvalidProbeURL)
	}
	return u, nil
}

func isAllowedPublicProbeIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	if ip.IsUnspecified() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsInterfaceLocalMulticast() {
		return false
	}
	if cgnatPrefix.Contains(ip) ||
		zeroNetPrefix.Contains(ip) ||
		reservedV4.Contains(ip) ||
		nat64WellKnown.Contains(ip) ||
		nat64LocalUse.Contains(ip) ||
		discardV6Prefix.Contains(ip) {
		return false
	}
	return ip.IsGlobalUnicast()
}

func containsControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// SanitizeText removes control characters, collapses whitespace, truncates long text,
// and redacts strings that look like private keys, credentials, or stack traces.
func SanitizeText(s string, maxLen int) string {
	if s == "" || maxLen <= 0 {
		return ""
	}
	upper := strings.ToUpper(s)
	if strings.Contains(upper, "-----BEGIN ") ||
		strings.Contains(upper, "PRIVATE KEY") ||
		strings.Contains(upper, "PRIVATEKEY") ||
		strings.Contains(upper, "BEARER ") ||
		strings.Contains(s, "goroutine ") ||
		strings.Contains(s, "\n\t/") {
		return "[redacted]"
	}
	var b strings.Builder
	b.Grow(min(len(s), maxLen))
	prevSpace := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if r == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		if b.Len() >= maxLen {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// SanitizeError formats err into a bounded, secret-free error string suitable for API responses.
func SanitizeError(err error) string {
	if err == nil {
		return ""
	}
	return SanitizeText(err.Error(), 200)
}
