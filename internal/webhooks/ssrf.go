package webhooks

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxWebhookURLLength = 2048

var forbiddenPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this network"
	netip.MustParsePrefix("10.0.0.0/8"),      // RFC 1918
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT (RFC 6598)
	netip.MustParsePrefix("127.0.0.0/8"),     // IPv4 loopback
	netip.MustParsePrefix("169.254.0.0/16"),  // IPv4 link-local / cloud metadata (169.254.169.254)
	netip.MustParsePrefix("172.16.0.0/12"),   // RFC 1918
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.88.99.0/24"),  // Deprecated 6to4 relay anycast
	netip.MustParsePrefix("192.168.0.0/16"),  // RFC 1918
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking (RFC 2544)
	netip.MustParsePrefix("224.0.0.0/4"),     // IPv4 multicast
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / broadcast
	netip.MustParsePrefix("::/96"),           // Unspecified, loopback, IPv4-compatible IPv6
	netip.MustParsePrefix("::ffff:0:0/96"),   // IPv4-mapped IPv6
	netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated SIIT (RFC 2765)
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known (RFC 6052)
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use (RFC 8215)
	netip.MustParsePrefix("100::/64"),        // IPv6 discard-only (RFC 6666)
	netip.MustParsePrefix("2001::/32"),       // IPv6 Teredo (RFC 4380)
	netip.MustParsePrefix("2002::/16"),       // IPv6 6to4 (RFC 3056)
	netip.MustParsePrefix("fc00::/7"),        // IPv6 ULA (RFC 4193)
	netip.MustParsePrefix("fe80::/10"),       // IPv6 link-local
	netip.MustParsePrefix("fec0::/10"),       // Deprecated IPv6 site-local
	netip.MustParsePrefix("ff00::/8"),        // IPv6 multicast
}

// ValidateTargetURL validates an outbound webhook target URL fail-closed against SSRF.
// It requires https://, forbids embedded credentials, fragments, traversal segments,
// private/loopback/link-local/CGNAT/ULA/IPv4-mapped/metadata IPs, and internal hostnames.
func ValidateTargetURL(raw string) (string, error) {
	return validateTargetURL(raw, false)
}

func validateTargetURL(raw string, allowLoopback bool) (string, error) {
	u, host, err := parseTargetURLShape(raw)
	if err != nil {
		return "", err
	}
	scheme := strings.ToLower(u.Scheme)
	if allowLoopback && isLoopbackHost(host) {
		if scheme != "http" && scheme != "https" {
			return "", fmt.Errorf("unsupported webhook URL scheme %q", u.Scheme)
		}
		return u.String(), nil
	}
	if scheme != "https" {
		if scheme == "http" {
			return "", errors.New("webhook URL must use https://")
		}
		return "", fmt.Errorf("unsupported webhook URL scheme %q", u.Scheme)
	}
	if addr, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !isAllowedPublicIP(addr) {
			return "", errors.New("webhook target IP is private, loopback, or reserved")
		}
		return u.String(), nil
	}
	if strings.ContainsAny(host, ":%[]") {
		return "", errors.New("malformed webhook URL host")
	}
	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return "", fmt.Errorf("webhook target host rejected: %w", err)
	}
	return u.String(), nil
}

func parseTargetURLShape(raw string) (*url.URL, string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || hasControlChars(raw) || len(raw) > maxWebhookURLLength {
		return nil, "", errors.New("invalid webhook URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", errors.New("invalid webhook URL")
	}
	if u.User != nil {
		return nil, "", errors.New("webhook URL must not contain credentials")
	}
	if u.Fragment != "" {
		return nil, "", errors.New("webhook URL must not contain a fragment")
	}
	if hasPathTraversal(u.Path) || hasPathTraversal(u.EscapedPath()) || hasPathTraversal(u.RawPath) {
		return nil, "", errors.New("webhook URL path must not contain traversal segments")
	}
	host := u.Hostname()
	if host == "" {
		return nil, "", errors.New("webhook URL must include a host")
	}
	if portStr := u.Port(); portStr != "" {
		if err := validateStrictPort(portStr); err != nil {
			return nil, "", errors.New("webhook URL port must be between 1 and 65535")
		}
	}
	return u, host, nil
}

func isAllowedPublicIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" || ip.Is4In6() {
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
	for _, pfx := range forbiddenPublicPrefixes {
		if pfx.Contains(ip) {
			return false
		}
	}
	return ip.IsGlobalUnicast()
}

func validatePublicFQDN(lowerHost string) error {
	if lowerHost == "" || len(lowerHost) > 253 {
		return errors.New("invalid hostname length")
	}
	if isForbiddenInternalHost(lowerHost) {
		return errors.New("local or internal hostnames are forbidden")
	}
	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return errors.New("single-label hostnames are forbidden")
	}
	allNumeric := true
	for _, lbl := range labels {
		isNum, err := validateFQDNLabel(lbl)
		if err != nil {
			return err
		}
		if !isNum {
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
	if !isValidPublicTLD(tld) {
		return errors.New("invalid top-level domain")
	}
	return nil
}

func isForbiddenInternalHost(lowerHost string) bool {
	switch lowerHost {
	case "localhost", "ip6-localhost", "ip6-loopback", "metadata.google.internal":
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".localdomain", ".internal", ".home.arpa", ".arpa"} {
		if strings.HasSuffix(lowerHost, suffix) {
			return true
		}
	}
	return false
}

func validateFQDNLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("invalid RFC 1123 hostname label length")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		c := lbl[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false, errors.New("hostname label contains invalid characters")
		}
	}
	_, err := strconv.ParseUint(lbl, 0, 64)
	return err == nil, nil
}

func isValidPublicTLD(tld string) bool {
	if strings.HasPrefix(tld, "xn--") {
		return len(tld) >= 6 && len(tld) <= 63
	}
	if len(tld) < 2 || len(tld) > 63 {
		return false
	}
	for i := 0; i < len(tld); i++ {
		if tld[i] < 'a' || tld[i] > 'z' {
			return false
		}
	}
	return true
}

func validateStrictPort(raw string) error {
	if raw == "" || len(raw) > 5 || raw[0] == '0' {
		return errors.New("port must be 1..65535")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return errors.New("port must be numeric")
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("port must be 1..65535")
	}
	return nil
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func hasPathTraversal(p string) bool {
	if p == "" {
		return false
	}
	lower := strings.ToLower(p)
	return strings.Contains(lower, "..") ||
		strings.Contains(lower, "%2e") ||
		strings.Contains(lower, "\\") ||
		strings.Contains(lower, "%5c") ||
		strings.Contains(lower, "%00")
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Zone() != "" {
		return false
	}
	return addr.IsLoopback()
}

type lookupNetIPFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

func newHardenedClient(timeout time.Duration, allowLoopback bool, lookup lookupNetIPFunc) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           newSafeDialContext(allowLoopback, lookup),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("redirects are not allowed for webhook deliveries")
		},
	}
}

func newSafeDialContext(allowLoopback bool, lookup lookupNetIPFunc) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errors.New("malformed dial target")
		}
		if err := validateStrictPort(portStr); err != nil {
			return nil, errors.New("invalid dial port")
		}
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			return dialLiteralIP(ctx, dialer, network, portStr, ip, allowLoopback)
		}
		ipNet := ipNetworkForDial(network)
		if allowLoopback && strings.EqualFold(host, "localhost") {
			return dialLoopbackHost(ctx, dialer, lookup, network, ipNet, host, portStr)
		}
		return dialPublicFQDN(ctx, dialer, lookup, network, ipNet, host, portStr)
	}
}

func ipNetworkForDial(network string) string {
	switch network {
	case "tcp4", "udp4", "ip4":
		return "ip4"
	case "tcp6", "udp6", "ip6":
		return "ip6"
	default:
		return "ip"
	}
}

func dialLiteralIP(ctx context.Context, dialer *net.Dialer, network, portStr string, ip netip.Addr, allowLoopback bool) (net.Conn, error) {
	if ip.Zone() != "" {
		return nil, errors.New("zoned dial IP is forbidden")
	}
	if !allowLoopback || !ip.IsLoopback() {
		if !isAllowedPublicIP(ip) {
			return nil, errors.New("dial target IP is private, loopback, or reserved")
		}
	}
	return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
}

func dialLoopbackHost(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("loopback DNS resolution failed")
	}
	for _, ip := range ips {
		if !ip.IsValid() || ip.Zone() != "" || !ip.IsLoopback() {
			return nil, errors.New("localhost resolved to non-loopback address")
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialPublicFQDN(ctx context.Context, dialer *net.Dialer, lookup lookupNetIPFunc, network, ipNet, host, portStr string) (net.Conn, error) {
	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return nil, fmt.Errorf("dial target host rejected: %w", err)
	}
	ips, err := lookup(ctx, ipNet, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("DNS resolution failed")
	}
	// Verify every resolved IP before dialing any address to defeat DNS rebinding.
	for _, ip := range ips {
		if !isAllowedPublicIP(ip) {
			return nil, errors.New("resolved IP is private, loopback, or reserved")
		}
	}
	return dialValidatedIPs(ctx, dialer, network, portStr, ips)
}

func dialValidatedIPs(ctx context.Context, dialer *net.Dialer, network, portStr string, ips []netip.Addr) (net.Conn, error) {
	var lastErr error
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		return nil, errors.New("no reachable validated IP")
	}
	return nil, lastErr
}
