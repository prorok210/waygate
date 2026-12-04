package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/sub"
)

var (
	// ErrInvalidConfig indicates a configuration validation or parsing failure.
	ErrInvalidConfig = errors.New("config: invalid configuration")

	// ErrInvalidListenAddr indicates a forbidden or malformed listen address.
	ErrInvalidListenAddr = errors.New("config: invalid listen address")
)

var forbiddenPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this network"
	netip.MustParsePrefix("10.0.0.0/8"),      // RFC 1918
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT (RFC 6598)
	netip.MustParsePrefix("127.0.0.0/8"),     // IPv4 loopback
	netip.MustParsePrefix("169.254.0.0/16"),  // IPv4 link-local / cloud metadata
	netip.MustParsePrefix("172.16.0.0/12"),   // RFC 1918
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.88.99.0/24"),  // Deprecated 6to4 relay
	netip.MustParsePrefix("192.168.0.0/16"),  // RFC 1918
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking (RFC 2544)
	netip.MustParsePrefix("224.0.0.0/4"),     // IPv4 multicast
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / broadcast
	netip.MustParsePrefix("::/96"),           // Unspecified, loopback, IPv4-compatible
	netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated SIIT
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use
	netip.MustParsePrefix("100::/64"),        // IPv6 discard-only
	netip.MustParsePrefix("2001::/32"),       // IPv6 Teredo (RFC 4380)
	netip.MustParsePrefix("2002::/16"),       // IPv6 6to4 (RFC 3056)
	netip.MustParsePrefix("fc00::/7"),        // IPv6 ULA
	netip.MustParsePrefix("fe80::/10"),       // IPv6 link-local
	netip.MustParsePrefix("fec0::/10"),       // Deprecated IPv6 site-local
	netip.MustParsePrefix("ff00::/8"),        // IPv6 multicast
}

func validateAgentTimeoutVsMetricsInterval(agentTimeoutSec, metricsIntervalSec int) error {
	if agentTimeoutSec > metricsIntervalSec {
		return fmt.Errorf("%w: agent_timeout_sec (%d) must not exceed metrics_interval_sec (%d)", ErrInvalidConfig, agentTimeoutSec, metricsIntervalSec)
	}
	return nil
}

type canonicalAddr struct {
	ip   netip.Addr
	port uint16
}

// ValidateListenAddr enforces fail-closed listener binding: only literal loopback
// (127.0.0.0/8, ::1) or RFC 1918 / ULA (fc00::/7) addresses with a valid TCP port
// (1..65535) are permitted. Wildcards (0.0.0.0, ::), public IPs, CGNAT, link-local,
// multicast, zoned IPs, and hostnames are strictly rejected.
func ValidateListenAddr(addr string) error {
	_, err := parsePrivateListenAddr(addr)
	return err
}

func parsePrivateListenAddr(addr string) (canonicalAddr, error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" || trimmed != addr || containsControl(trimmed) {
		return canonicalAddr{}, fmt.Errorf("%w: empty or malformed address", ErrInvalidListenAddr)
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		return canonicalAddr{}, fmt.Errorf("%w: must be host:port", ErrInvalidListenAddr)
	}
	if host == "" {
		return canonicalAddr{}, fmt.Errorf("%w: empty host (wildcard bind) is forbidden", ErrInvalidListenAddr)
	}
	port, err := parseStrictPort(portStr)
	if err != nil {
		return canonicalAddr{}, fmt.Errorf("%w: %w", ErrInvalidListenAddr, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return canonicalAddr{}, fmt.Errorf("%w: host must be a literal IP address", ErrInvalidListenAddr)
	}
	if ip.Zone() != "" {
		return canonicalAddr{}, fmt.Errorf("%w: zoned IP addresses are forbidden", ErrInvalidListenAddr)
	}
	unmapped := ip.Unmap()
	if unmapped.IsUnspecified() {
		return canonicalAddr{}, fmt.Errorf("%w: wildcard listen address is forbidden", ErrInvalidListenAddr)
	}
	if !unmapped.IsLoopback() && !unmapped.IsPrivate() {
		return canonicalAddr{}, fmt.Errorf("%w: listen IP must be loopback or RFC 1918 / ULA private address", ErrInvalidListenAddr)
	}
	return canonicalAddr{ip: unmapped, port: port}, nil
}

// ValidatePublicURL validates a public HTTP/HTTPS target URL (such as ProbeURL),
// strictly rejecting private, loopback, link-local, metadata, CGNAT, NAT64,
// reserved IP ranges, non-canonical numeric IP obfuscations, internal hostnames,
// credentials, control characters, and path traversal segments.
func ValidatePublicURL(raw string) error {
	return validateExternalURL(raw, false, false)
}

// validatePublicHTTPSOrigin validates a canonical HTTPS origin (scheme + public host[:port],
// optional empty or "/" path, no query/fragment/userinfo) used for SubBaseURL and SubMirrorURLs.
func validatePublicHTTPSOrigin(raw string) error {
	return validateExternalURL(raw, true, true)
}

func validateSubMirrorURLs(raw []string, primaryBaseURL string) ([]string, error) {
	if len(raw) > MaxSubMirrorURLs {
		return nil, fmt.Errorf("%w: sub_mirror_urls must not exceed %d entries", ErrInvalidConfig, MaxSubMirrorURLs)
	}
	seen := make(map[string]struct{}, len(raw)+1)
	if primaryBaseURL != "" {
		seen[strings.ToLower(primaryBaseURL)] = struct{}{}
	}
	out := make([]string, 0, len(raw))
	for i, entry := range raw {
		if err := validatePublicHTTPSOrigin(entry); err != nil {
			return nil, fmt.Errorf("sub_mirror_urls[%d]: %w", i, err)
		}
		norm, err := sub.ValidateBaseURL(entry)
		if err != nil {
			return nil, fmt.Errorf("sub_mirror_urls[%d]: %w: %w", i, ErrInvalidConfig, err)
		}
		key := strings.ToLower(norm)
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("%w: sub_mirror_urls[%d] duplicates sub_base_url or another mirror", ErrInvalidConfig, i)
		}
		seen[key] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

// ParseTrustedProxies validates and parses a slice of CIDR strings into canonical masked netip.Prefix entries.
func ParseTrustedProxies(raw []string) ([]netip.Prefix, error) {
	if len(raw) > MaxTrustedProxies {
		return nil, fmt.Errorf("%w: trusted_proxies must not exceed %d entries", ErrInvalidConfig, MaxTrustedProxies)
	}
	if raw == nil {
		return nil, nil
	}
	prefixes := make([]netip.Prefix, 0, len(raw))
	for i, entry := range raw {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" || trimmed != entry || containsControl(trimmed) {
			return nil, fmt.Errorf("%w: trusted_proxies[%d] must be a valid CIDR without whitespace or control characters", ErrInvalidConfig, i)
		}
		pfx, err := netip.ParsePrefix(trimmed)
		if err != nil || !pfx.IsValid() || pfx.Addr().Zone() != "" {
			return nil, fmt.Errorf("%w: trusted_proxies[%d] must be a valid CIDR prefix", ErrInvalidConfig, i)
		}
		if pfx.Addr().Is4In6() {
			return nil, fmt.Errorf("%w: trusted_proxies[%d] IPv4-mapped IPv6 CIDR is forbidden", ErrInvalidConfig, i)
		}
		prefixes = append(prefixes, pfx.Masked())
	}
	return prefixes, nil
}

// validatePublicHTTPSBaseURL validates a public HTTPS API base URL (such as Telegram.APIBaseURL),
// requiring https://, public IP or RFC 1123 FQDN, no userinfo/query/fragment, and no path traversal.
func validatePublicHTTPSBaseURL(raw string) error {
	return validateExternalURL(raw, true, false)
}

func validateExternalURL(raw string, requireHTTPS bool, originOnly bool) error {
	if raw == "" || strings.TrimSpace(raw) != raw || containsControl(raw) {
		return fmt.Errorf("%w: URL must be non-empty without whitespace or control characters", ErrInvalidConfig)
	}
	if len(raw) > 2048 {
		return fmt.Errorf("%w: URL exceeds maximum length", ErrInvalidConfig)
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: malformed URL", ErrInvalidConfig)
	}
	if err := validateExternalURLStructure(u, requireHTTPS, originOnly); err != nil {
		return err
	}
	if strings.HasSuffix(u.Host, ":") {
		return fmt.Errorf("%w: URL host has empty port", ErrInvalidConfig)
	}
	if portStr := u.Port(); portStr != "" {
		if _, err := parseStrictPort(portStr); err != nil {
			return fmt.Errorf("%w: URL %w", ErrInvalidConfig, err)
		}
	}
	if originOnly && strings.HasSuffix(u.Hostname(), ".") {
		return fmt.Errorf("%w: origin host must not have trailing dot", ErrInvalidConfig)
	}
	return validateExternalURLHost(u.Hostname())
}

func validateExternalURLStructure(u *url.URL, requireHTTPS, originOnly bool) error {
	if err := validateExternalURLScheme(u.Scheme, requireHTTPS); err != nil {
		return err
	}
	if u.User != nil {
		return fmt.Errorf("%w: credentials in URL are forbidden", ErrInvalidConfig)
	}
	if err := validateExternalURLPathAndQuery(u, requireHTTPS, originOnly); err != nil {
		return err
	}
	if hasPathTraversal(u.Path) || hasPathTraversal(u.RawPath) {
		return fmt.Errorf("%w: URL path contains forbidden traversal sequence", ErrInvalidConfig)
	}
	return nil
}

func validateExternalURLScheme(rawScheme string, requireHTTPS bool) error {
	scheme := strings.ToLower(rawScheme)
	if requireHTTPS {
		if scheme != "https" {
			return fmt.Errorf("%w: URL must use https scheme", ErrInvalidConfig)
		}
		return nil
	}
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: URL must use http or https scheme", ErrInvalidConfig)
	}
	return nil
}

func validateExternalURLPathAndQuery(u *url.URL, requireHTTPS, originOnly bool) error {
	if originOnly {
		if u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return fmt.Errorf("%w: base URL must contain only scheme and host", ErrInvalidConfig)
		}
		return nil
	}
	if requireHTTPS && (u.RawQuery != "" || u.Fragment != "") {
		return fmt.Errorf("%w: API base URL must not contain query or fragment", ErrInvalidConfig)
	}
	return nil
}

func validateExternalURLHost(host string) error {
	if host == "" {
		return fmt.Errorf("%w: URL host is required", ErrInvalidConfig)
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		if ip.Zone() != "" {
			return fmt.Errorf("%w: zoned IP targets are forbidden", ErrInvalidConfig)
		}
		if !isAllowedPublicIP(ip.Unmap()) {
			return fmt.Errorf("%w: private, loopback, or reserved IP targets are forbidden", ErrInvalidConfig)
		}
		return nil
	}
	if strings.ContainsAny(host, ":%[]") {
		return fmt.Errorf("%w: malformed URL host", ErrInvalidConfig)
	}

	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return nil
}

func isAllowedPublicIP(ip netip.Addr) bool {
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
	if isForbiddenInternalHostname(lowerHost) {
		return errors.New("local or internal hostnames are forbidden")
	}

	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return errors.New("single-label hostnames are forbidden")
	}

	allNumeric := true
	for _, lbl := range labels {
		numeric, err := validateHostnameLabel(lbl)
		if err != nil {
			return err
		}
		if !numeric {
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

func isForbiddenInternalHostname(lowerHost string) bool {
	if lowerHost == "localhost" || lowerHost == "ip6-localhost" || lowerHost == "ip6-loopback" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".localdomain", ".internal", ".home.arpa", ".arpa"} {
		if strings.HasSuffix(lowerHost, suffix) {
			return true
		}
	}
	return false
}

func validateHostnameLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("invalid RFC 1123 hostname label length")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		if !isHostnameLabelChar(lbl[i]) {
			return false, errors.New("hostname label contains invalid characters")
		}
	}
	_, err := strconv.ParseUint(lbl, 0, 64)
	return err == nil, nil
}

func isHostnameLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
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

func validateSubPrefix(prefix string) error {
	normalized, err := sub.ValidatePrefix(prefix)
	if err != nil {
		return fmt.Errorf("%w: invalid sub_prefix: %w", ErrInvalidConfig, err)
	}
	for _, seg := range strings.Split(normalized, "/") {
		if strings.EqualFold(seg, "api") {
			return fmt.Errorf("%w: sub_prefix must not contain api segment", ErrInvalidConfig)
		}
	}
	return nil
}

func validateBotToken(token string) error {
	if token == "" {
		return fmt.Errorf("%w: telegram bot token is empty", ErrInvalidConfig)
	}
	if len(token) > 256 {
		return fmt.Errorf("%w: telegram bot token exceeds maximum length", ErrInvalidConfig)
	}
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if ch <= 0x20 || ch >= 0x7f {
			return fmt.Errorf("%w: telegram bot token contains invalid whitespace or control character", ErrInvalidConfig)
		}
		switch ch {
		case '/', '\\', '?', '#', '@', '%', '&', '"', '\'':
			return fmt.Errorf("%w: telegram bot token contains disallowed character", ErrInvalidConfig)
		}
	}
	return nil
}

func validateWebhookSecret(secret string) error {
	if len(secret) < MinSecurityWebhookSecretBytes {
		return fmt.Errorf("%w: security webhook secret must be at least %d bytes", ErrInvalidConfig, MinSecurityWebhookSecretBytes)
	}
	if len(secret) > MaxSecurityWebhookSecretBytes {
		return fmt.Errorf("%w: security webhook secret must not exceed %d bytes", ErrInvalidConfig, MaxSecurityWebhookSecretBytes)
	}
	for i := 0; i < len(secret); i++ {
		ch := secret[i]
		if ch <= 0x20 || ch >= 0x7f {
			return fmt.Errorf("%w: security webhook secret must contain printable non-whitespace ASCII characters", ErrInvalidConfig)
		}
	}
	return nil
}

func validateConfigPathField(name, val string) error {
	if val == "" || strings.TrimSpace(val) != val || containsControl(val) || strings.ContainsRune(val, 0) {
		return fmt.Errorf("%w: %s must be non-empty without whitespace or control characters", ErrInvalidConfig, name)
	}
	return nil
}

func parseStrictPort(raw string) (uint16, error) {
	if raw == "" || len(raw) > 5 || raw[0] == '0' {
		return 0, errors.New("port must be 1..65535")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, errors.New("port must be numeric")
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("port must be 1..65535")
	}
	return uint16(n), nil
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

func containsControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
