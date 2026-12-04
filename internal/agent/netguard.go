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

var blockedProbePrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
}

// ValidateListenAddr validates the waygate-agent mTLS listener bind address fail-closed.
// Wildcard binds (:port, 0.0.0.0:port, [::]:port) and any valid literal IPv4/IPv6
// address (loopback, RFC 1918, ULA, CGNAT, or public) with a strict TCP port (1..65535)
// are allowed because the listener enforces strict TLS 1.3 mTLS client verification.
// Empty/malformed addresses, control characters, invalid ports, hostnames, zoned IPs,
// bracketed IPv4, link-local, and multicast addresses are rejected.
func ValidateListenAddr(addr string) error {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" || trimmed != addr || containsControl(trimmed) || strings.ContainsAny(trimmed, " \t\r\n/\\@?#") {
		return fmt.Errorf("%w: empty or malformed address", ErrInvalidListenAddr)
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		return fmt.Errorf("%w: must be host:port or :port", ErrInvalidListenAddr)
	}
	if _, err := parseStrictPort(portStr); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidListenAddr, err)
	}
	if host == "" {
		if strings.HasPrefix(trimmed, "[") {
			return fmt.Errorf("%w: empty bracketed host is invalid", ErrInvalidListenAddr)
		}
		return nil
	}
	return validateListenHostIP(trimmed, host)
}

func validateListenHostIP(rawAddr, host string) error {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: host must be a literal IP address or empty wildcard", ErrInvalidListenAddr)
	}
	if ip.Zone() != "" {
		return fmt.Errorf("%w: zoned IP addresses are not allowed", ErrInvalidListenAddr)
	}
	if ip.Is4() && strings.HasPrefix(rawAddr, "[") {
		return fmt.Errorf("%w: IPv4 address must not be bracketed", ErrInvalidListenAddr)
	}
	unmapped := ip.Unmap()
	if unmapped.IsMulticast() || unmapped.IsLinkLocalMulticast() || unmapped.IsInterfaceLocalMulticast() || unmapped.IsLinkLocalUnicast() {
		return fmt.Errorf("%w: multicast and link-local listen addresses are forbidden", ErrInvalidListenAddr)
	}
	return nil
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
	if _, err := parseStrictPort(portStr); err != nil {
		return netip.Addr{}, fmt.Errorf("%w: %w", sentinel, err)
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
	u, host, err := parseProbeURLStructure(rawURL)
	if err != nil {
		return nil, err
	}
	if allowPrivate {
		return u, nil
	}
	if err := validatePublicProbeHost(host); err != nil {
		return nil, err
	}
	return u, nil
}

func parseProbeURLStructure(rawURL string) (*url.URL, string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || trimmed != rawURL || containsControl(trimmed) {
		return nil, "", fmt.Errorf("%w: URL is empty or contains control characters", ErrInvalidProbeURL)
	}
	if len(trimmed) > 2048 {
		return nil, "", fmt.Errorf("%w: URL exceeds maximum length", ErrInvalidProbeURL)
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, "", fmt.Errorf("%w: malformed URL", ErrInvalidProbeURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, "", fmt.Errorf("%w: scheme must be http or https", ErrInvalidProbeURL)
	}
	if u.User != nil {
		return nil, "", fmt.Errorf("%w: credentials in probe URL are forbidden", ErrInvalidProbeURL)
	}
	host := u.Hostname()
	if host == "" {
		return nil, "", fmt.Errorf("%w: host is required", ErrInvalidProbeURL)
	}
	if strings.HasSuffix(u.Host, ":") {
		return nil, "", fmt.Errorf("%w: port must be 1..65535", ErrInvalidProbeURL)
	}
	if portStr := u.Port(); portStr != "" {
		if _, perr := parseStrictPort(portStr); perr != nil {
			return nil, "", fmt.Errorf("%w: %w", ErrInvalidProbeURL, perr)
		}
	}
	return u, host, nil
}

func validatePublicProbeHost(host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return fmt.Errorf("%w: zoned IP targets are forbidden", ErrInvalidProbeURL)
		}
		if !isAllowedPublicProbeIP(ip.Unmap()) {
			return fmt.Errorf("%w: private, loopback, or reserved IP targets are forbidden", ErrInvalidProbeURL)
		}
		return nil
	}

	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidProbeURL, err)
	}
	return nil
}

func validatePublicFQDN(lowerHost string) error {
	if lowerHost == "" || len(lowerHost) > 253 {
		return errors.New("invalid probe hostname length")
	}
	if isForbiddenLocalProbeHost(lowerHost) {
		return errors.New("local or reserved hostnames are forbidden")
	}

	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return errors.New("single-label hostnames are forbidden")
	}

	allNumeric := true
	for _, lbl := range labels {
		isNumeric, err := validateProbeHostLabel(lbl)
		if err != nil {
			return err
		}
		if !isNumeric {
			allNumeric = false
		}
	}
	if allNumeric {
		return errors.New("numeric IP-like hostnames are forbidden")
	}

	tld := labels[len(labels)-1]
	if _, err := strconv.ParseUint(tld, 0, 64); err == nil {
		return errors.New("numeric TLD labels are forbidden")
	}
	if !hasASCIIAlpha(tld) {
		return errors.New("final TLD label must contain an ASCII letter")
	}
	return nil
}

func isForbiddenLocalProbeHost(lowerHost string) bool {
	if lowerHost == "localhost" || lowerHost == "ip6-localhost" || lowerHost == "ip6-loopback" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".localdomain", ".internal", ".arpa"} {
		if strings.HasSuffix(lowerHost, suffix) {
			return true
		}
	}
	return false
}

func isValidHostLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

func validateProbeHostLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("invalid RFC 1123 hostname label length")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		if !isValidHostLabelChar(lbl[i]) {
			return false, errors.New("hostname label contains invalid characters")
		}
	}
	_, err := strconv.ParseUint(lbl, 0, 64)
	return err == nil, nil
}

func hasASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			return true
		}
	}
	return false
}

func parseStrictPort(portStr string) (int, error) {
	if portStr == "" || len(portStr) > 5 || portStr[0] == '0' {
		return 0, errors.New("port must be 1..65535 without leading zeros or sign")
	}
	var port int
	for i := 0; i < len(portStr); i++ {
		c := portStr[i]
		if c < '0' || c > '9' {
			return 0, errors.New("port must be 1..65535")
		}
		port = port*10 + int(c-'0')
	}
	if port < 1 || port > 65535 {
		return 0, errors.New("port must be 1..65535")
	}
	return port, nil
}

func isAllowedPublicProbeIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if isSpecialNonPublicIP(ip) {
		return false
	}
	for _, prefix := range blockedProbePrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return ip.IsGlobalUnicast()
}

func isSpecialNonPublicIP(ip netip.Addr) bool {
	return ip.IsUnspecified() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsInterfaceLocalMulticast()
}

func containsControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func containsSensitiveMarker(s string) bool {
	upper := strings.ToUpper(s)
	return strings.Contains(upper, "-----BEGIN ") ||
		strings.Contains(upper, "PRIVATE KEY") ||
		strings.Contains(upper, "PRIVATEKEY") ||
		strings.Contains(upper, "BEARER ") ||
		strings.Contains(s, "goroutine ") ||
		strings.Contains(s, "\n\t/")
}

// SanitizeText removes control characters, collapses whitespace, truncates long text,
// and redacts strings that look like private keys, credentials, or stack traces.
func SanitizeText(s string, maxLen int) string {
	if s == "" || maxLen <= 0 {
		return ""
	}
	if containsSensitiveMarker(s) {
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
