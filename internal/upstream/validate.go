package upstream

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// forbiddenPrefixes enumerates private, loopback, link-local, ULA, CGNAT,
// NAT64, multicast, unspecified, and reserved ranges that MUST be rejected
// as upstream destinations.
//
// RFC 5737 (192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24) and RFC 3849
// (2001:db8::/32) are intentionally NOT included so documentation/test IPs
// validate as external public addresses in unit tests.
var forbiddenPrefixes = []netip.Prefix{
	// IPv4 unspecified / "this network" (RFC 1122)
	netip.MustParsePrefix("0.0.0.0/8"),
	// IPv4 loopback (RFC 1122)
	netip.MustParsePrefix("127.0.0.0/8"),
	// IPv4 RFC 1918 private
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	// IPv4 link-local (RFC 3927)
	netip.MustParsePrefix("169.254.0.0/16"),
	// IPv4 CGNAT (RFC 6598)
	netip.MustParsePrefix("100.64.0.0/10"),
	// IPv4 IETF protocol assignments, deprecated 6to4 relay, & benchmarking
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	// IPv4 multicast (RFC 5771)
	netip.MustParsePrefix("224.0.0.0/4"),
	// IPv4 reserved / limited broadcast (RFC 1112 / RFC 919)
	netip.MustParsePrefix("240.0.0.0/4"),

	// IPv6 unspecified, loopback, and obsolete IPv4-compatible (::/96)
	netip.MustParsePrefix("::/96"),
	// IPv6 IPv4-translated SIIT (RFC 2765)
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	// IPv6 discard-only (RFC 6666)
	netip.MustParsePrefix("100::/64"),
	// IPv6 NAT64 well-known (RFC 6052) and local-use (RFC 8215)
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	// IPv6 Teredo (RFC 4380) and 6to4 (RFC 3056)
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
	// IPv6 ULA (RFC 4193)
	netip.MustParsePrefix("fc00::/7"),
	// IPv6 link-local (RFC 4291) and deprecated site-local (RFC 3879)
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fec0::/10"),
	// IPv6 multicast (RFC 4291)
	netip.MustParsePrefix("ff00::/8"),
}

// nestedProxyKeys lists normalized (lowercased, stripped of '_' and '-')
// parameter and field names indicative of nested proxy chains or relays.
var nestedProxyKeys = map[string]struct{}{
	"proxysettings":      {},
	"dialerproxy":        {},
	"chain":              {},
	"chains":             {},
	"proxychain":         {},
	"proxy":              {},
	"proxies":            {},
	"nextproxy":          {},
	"nexthop":            {},
	"relay":              {},
	"relayproxy":         {},
	"detour":             {},
	"upstream":           {},
	"upstreamproxy":      {},
	"httpproxy":          {},
	"socksproxy":         {},
	"sockoptdialerproxy": {},
	"downloadsettings":   {},
}

func normalizeKeyName(k string) string {
	var b strings.Builder
	b.Grow(len(k))
	for _, r := range strings.ToLower(strings.TrimSpace(k)) {
		if r == '_' || r == '-' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isNestedProxyKey(k string) bool {
	_, ok := nestedProxyKeys[normalizeKeyName(k)]
	return ok
}

// validateIP enforces fail-closed IP destination rules, including IPv4-mapped
// IPv6 unmapping, forbidden range checks, and cluster node IP rejection.
func validateIP(addr netip.Addr, clusterIPs []netip.Addr) (netip.Addr, error) {
	if !addr.IsValid() {
		return netip.Addr{}, fmt.Errorf("%w: invalid IP address", ErrForbiddenAddress)
	}
	if addr.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("%w: zoned IP addresses are forbidden", ErrForbiddenAddress)
	}

	unmapped := addr.Unmap()
	if isNonPublicAddr(unmapped) {
		return netip.Addr{}, fmt.Errorf("%w: non-public IP address", ErrForbiddenAddress)
	}
	if inForbiddenPrefix(unmapped) {
		return netip.Addr{}, fmt.Errorf("%w: IP address in forbidden range", ErrForbiddenAddress)
	}

	// If original was an IPv4-in-IPv6 prefix (e.g. NAT64 or 6to4), also check original address.
	if addr.Is6() && !addr.Is4In6() && inForbiddenPrefix(addr) {
		return netip.Addr{}, fmt.Errorf("%w: IPv6 address in forbidden range", ErrForbiddenAddress)
	}

	if matchesClusterIP(unmapped, clusterIPs) {
		return netip.Addr{}, fmt.Errorf("%w: destination matches cluster IP", ErrClusterIPForbidden)
	}
	return unmapped, nil
}

func isNonPublicAddr(ip netip.Addr) bool {
	return ip.IsUnspecified() ||
		ip.IsLoopback() ||
		ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsPrivate()
}

func inForbiddenPrefix(ip netip.Addr) bool {
	for _, pfx := range forbiddenPrefixes {
		if pfx.Contains(ip) {
			return true
		}
	}
	return false
}

func matchesClusterIP(unmapped netip.Addr, clusterIPs []netip.Addr) bool {
	for _, cip := range clusterIPs {
		if cip.IsValid() && unmapped == cip.Unmap() {
			return true
		}
	}
	return false
}

// validateHostname validates a DNS hostname (non-IP) against RFC 1123 syntax
// and forbidden internal suffixes (localhost, *.localhost, *.local, *.internal).
func validateHostname(host string) (string, error) {
	if host == "" {
		return "", fmt.Errorf("%w: empty host", ErrForbiddenAddress)
	}
	if hasControlChars(host) || strings.ContainsAny(host, " \t\r\n") {
		return "", fmt.Errorf("%w: invalid characters in host", ErrForbiddenAddress)
	}

	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "" || len(h) > 253 {
		return "", fmt.Errorf("%w: invalid hostname length", ErrForbiddenAddress)
	}
	if isForbiddenInternalHostname(h) {
		return "", fmt.Errorf("%w: local/internal hostname is forbidden", ErrForbiddenAddress)
	}

	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("%w: single-label hostname is forbidden", ErrForbiddenAddress)
	}

	allNumeric := true
	for _, label := range labels {
		isNum, err := validateHostnameLabel(label)
		if err != nil {
			return "", err
		}
		if !isNum {
			allNumeric = false
		}
	}
	if allNumeric {
		return "", fmt.Errorf("%w: numeric IP-like hostname is forbidden", ErrForbiddenAddress)
	}

	// Reject numeric/octal/hex TLDs and require alphabetic or punycode (xn--) TLD
	// to block obfuscated IP forms like 127.1, 0177.0.0.1, or 0x7f.0.0.1.
	tld := labels[len(labels)-1]
	if _, err := strconv.ParseUint(tld, 0, 64); err == nil {
		return "", fmt.Errorf("%w: numeric TLD is forbidden", ErrForbiddenAddress)
	}
	if !isValidPublicTLD(tld) {
		return "", fmt.Errorf("%w: invalid TLD", ErrForbiddenAddress)
	}

	return h, nil
}

func isForbiddenInternalHostname(h string) bool {
	switch h {
	case "localhost", "ip6-localhost", "ip6-loopback":
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".localdomain", ".home.arpa", ".arpa"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}

func validateHostnameLabel(label string) (bool, error) {
	if len(label) == 0 || len(label) > 63 {
		return false, fmt.Errorf("%w: invalid hostname label length", ErrForbiddenAddress)
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false, fmt.Errorf("%w: hostname label cannot start or end with hyphen", ErrForbiddenAddress)
	}
	for i := 0; i < len(label); i++ {
		if !isHostnameByte(label[i]) {
			return false, fmt.Errorf("%w: invalid character in hostname", ErrForbiddenAddress)
		}
	}
	_, err := strconv.ParseUint(label, 0, 64)
	return err == nil, nil
}

func isHostnameByte(c byte) bool {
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

// validateTargetHost validates either an IP literal or a DNS hostname fail-closed.
func validateTargetHost(rawHost string, opts ValidateOptions) (string, error) {
	host := strings.TrimSpace(rawHost)
	if host == "" {
		return "", fmt.Errorf("%w: empty host", ErrForbiddenAddress)
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return validateBracketedIPv6Host(host[1:len(host)-1], opts.ClusterIPs)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		clean, err := validateIP(addr, opts.ClusterIPs)
		if err != nil {
			return "", err
		}
		return clean.String(), nil
	}
	// Reject IPv6 addresses with zone identifiers even if ParseAddr failed or succeeded.
	if strings.Contains(host, "%") || strings.Contains(host, ":") {
		return "", fmt.Errorf("%w: invalid host literal", ErrForbiddenAddress)
	}

	cleanHost, err := validateHostname(host)
	if err != nil {
		return "", err
	}
	if err := validateResolvedHostIPs(cleanHost, opts); err != nil {
		return "", err
	}
	return cleanHost, nil
}

func validateBracketedIPv6Host(inner string, clusterIPs []netip.Addr) (string, error) {
	if inner == "" {
		return "", fmt.Errorf("%w: empty bracketed host", ErrForbiddenAddress)
	}
	addr, err := netip.ParseAddr(inner)
	if err != nil {
		return "", fmt.Errorf("%w: invalid IPv6 literal", ErrForbiddenAddress)
	}
	clean, err := validateIP(addr, clusterIPs)
	if err != nil {
		return "", err
	}
	return clean.String(), nil
}

func validateResolvedHostIPs(cleanHost string, opts ValidateOptions) error {
	if opts.ResolveIPs == nil {
		return nil
	}
	ips, err := opts.ResolveIPs(cleanHost)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("%w: hostname resolution failed", ErrForbiddenAddress)
	}
	for _, ip := range ips {
		if _, err := validateIP(ip, opts.ClusterIPs); err != nil {
			return err
		}
	}
	return nil
}

// validatePort parses and checks TCP/UDP port strictly in [1, 65535]
// with no leading '+' or '0'.
func validatePortString(raw string) (int, error) {
	if raw == "" || len(raw) > 5 || raw[0] == '0' || !isAllDigits(raw) {
		return 0, fmt.Errorf("%w: port must be a valid integer in 1..65535", ErrInvalidPort)
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p <= 0 || p > 65535 {
		return 0, fmt.Errorf("%w: port out of range 1..65535", ErrInvalidPort)
	}
	return p, nil
}

func validatePortInt(p int) error {
	if p <= 0 || p > 65535 {
		return fmt.Errorf("%w: port out of range 1..65535", ErrInvalidPort)
	}
	return nil
}

// validateSNI validates an optional TLS/REALITY SNI hostname.
func validateSNI(sni string) (string, error) {
	if sni == "" {
		return "", nil
	}
	if _, err := netip.ParseAddr(sni); err == nil {
		return "", fmt.Errorf("%w: SNI must be a hostname, not an IP literal", ErrInvalidConfig)
	}
	clean, err := validateHostname(sni)
	if err != nil {
		return "", fmt.Errorf("%w: invalid SNI", ErrInvalidConfig)
	}
	return clean, nil
}

// validateUUID verifies canonical 36-character RFC 4122 UUID format without echoing the input.
func validateUUID(raw string) (string, error) {
	if len(raw) != 36 {
		return "", fmt.Errorf("%w: malformed UUID", ErrInvalidCredentials)
	}
	if raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return "", fmt.Errorf("%w: malformed UUID", ErrInvalidCredentials)
	}
	for i := 0; i < len(raw); i++ {
		if isUUIDDashIndex(i) {
			continue
		}
		if !isHexByte(raw[i]) {
			return "", fmt.Errorf("%w: malformed UUID", ErrInvalidCredentials)
		}
	}
	return strings.ToLower(raw), nil
}

func isUUIDDashIndex(i int) bool {
	return i == 8 || i == 13 || i == 18 || i == 23
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// validateWireGuardKey verifies a standard base64-encoded 32-byte WireGuard key
// and rejects all-zero keys without echoing the key in any error.
func validateWireGuardKey(raw string, fieldName string) (string, error) {
	if len(raw) != 44 || raw[43] != '=' {
		return "", fmt.Errorf("%w: invalid WireGuard %s length", ErrInvalidCredentials, fieldName)
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("%w: invalid WireGuard %s encoding", ErrInvalidCredentials, fieldName)
	}
	var allZero byte
	for _, b := range decoded {
		allZero |= b
	}
	if allZero == 0 {
		return "", fmt.Errorf("%w: all-zero WireGuard %s is forbidden", ErrInvalidCredentials, fieldName)
	}
	return base64.StdEncoding.EncodeToString(decoded), nil
}

// validateRealityPublicKey verifies a 32-byte X25519 REALITY public key and
// normalizes it to RawURLEncoding (Xray-core standard).
func validateRealityPublicKey(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%w: missing REALITY public key", ErrInvalidCredentials)
	}
	decoded, err := decodeFlexibleBase64(raw)
	if err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("%w: invalid REALITY public key", ErrInvalidCredentials)
	}
	var allZero byte
	for _, b := range decoded {
		allZero |= b
	}
	if allZero == 0 {
		return "", fmt.Errorf("%w: all-zero REALITY public key is forbidden", ErrInvalidCredentials)
	}
	return base64.RawURLEncoding.EncodeToString(decoded), nil
}

// validateShortID verifies an Xray REALITY shortId (even-length hex, up to 16 hex chars / 8 bytes).
func validateShortID(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if len(raw) > 16 || len(raw)%2 != 0 {
		return "", fmt.Errorf("%w: invalid REALITY shortId", ErrInvalidConfig)
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return "", fmt.Errorf("%w: invalid REALITY shortId hex", ErrInvalidConfig)
	}
	return strings.ToLower(raw), nil
}

// validateFingerprint checks a uTLS fingerprint identifier.
func validateFingerprint(fp string) (string, error) {
	if fp == "" {
		return "", nil
	}
	if len(fp) > 32 {
		return "", fmt.Errorf("%w: invalid TLS fingerprint", ErrInvalidConfig)
	}
	for i := 0; i < len(fp); i++ {
		if !isFingerprintByte(fp[i]) {
			return "", fmt.Errorf("%w: invalid TLS fingerprint", ErrInvalidConfig)
		}
	}
	return strings.ToLower(fp), nil
}

func isFingerprintByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.'
}

func validatePath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if len(p) > 512 || hasControlChars(p) {
		return "", fmt.Errorf("%w: invalid transport path", ErrInvalidConfig)
	}
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("%w: transport path must start with /", ErrInvalidConfig)
	}
	return p, nil
}

func validateTransportHost(h string) (string, error) {
	if h == "" {
		return "", nil
	}
	if len(h) > 253 || hasControlChars(h) {
		return "", fmt.Errorf("%w: invalid transport host", ErrInvalidConfig)
	}
	if _, err := netip.ParseAddr(h); err == nil {
		return "", fmt.Errorf("%w: transport host header must be a hostname", ErrInvalidConfig)
	}
	clean, err := validateHostname(h)
	if err != nil {
		return "", fmt.Errorf("%w: invalid transport host header", ErrInvalidConfig)
	}
	return clean, nil
}

func validateServiceName(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if len(s) > 256 || hasControlChars(s) || strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("%w: invalid gRPC serviceName", ErrInvalidConfig)
	}
	return s, nil
}

func validateALPN(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 8 {
		return nil, fmt.Errorf("%w: too many ALPN values", ErrInvalidConfig)
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || len(p) > 32 || hasControlChars(p) {
			return nil, fmt.Errorf("%w: invalid ALPN value", ErrInvalidConfig)
		}
		out = append(out, p)
	}
	return out, nil
}

// validateTag validates an Xray outbound tag (e.g. "egress-1").
func validateTag(tag string) error {
	if tag == "" || len(tag) > MaxTagLen {
		return fmt.Errorf("%w: tag length must be 1..%d", ErrInvalidTag, MaxTagLen)
	}
	for i := 0; i < len(tag); i++ {
		c := tag[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 && !isAlphaNum {
			return fmt.Errorf("%w: tag must start with alphanumeric character", ErrInvalidTag)
		}
		if !isAlphaNum && c != '-' && c != '_' && c != '.' {
			return fmt.Errorf("%w: tag contains forbidden character", ErrInvalidTag)
		}
	}
	return nil
}

// ValidateProbeURL validates a probe destination URL fail-closed.
func ValidateProbeURL(raw string, opts ValidateOptions) (string, error) {
	return validateProbeURL(raw, opts)
}

// validateProbeURL validates a probe destination URL fail-closed.
func validateProbeURL(raw string, opts ValidateOptions) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || hasControlChars(trimmed) {
		return "", fmt.Errorf("%w: invalid probe URL", ErrInvalidConfig)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: malformed probe URL", ErrInvalidConfig)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("%w: probe URL must use http or https", ErrInvalidConfig)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: probe URL must not contain credentials", ErrInvalidConfig)
	}
	if _, err := validateTargetHost(u.Hostname(), opts); err != nil {
		return "", err
	}
	if p := u.Port(); p != "" {
		if _, err := validatePortString(p); err != nil {
			return "", err
		}
	}
	return trimmed, nil
}

// sanitizeName cleans a display name, removing control characters and clamping length.
func sanitizeName(raw string, fallback string) string {
	cleaned := collapseSanitizedNameRunes(raw)
	if cleaned == "" {
		return fallback
	}
	if utf8.RuneCountInString(cleaned) > MaxNameRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:MaxNameRunes]))
	}
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

func collapseSanitizedNameRunes(raw string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range raw {
		if !utf8.ValidRune(r) || r == unicode.ReplacementChar {
			continue
		}
		if isCollapsibleNameSpace(r) {
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimSpace(b.String())
}

func isCollapsibleNameSpace(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' {
		return true
	}
	return !unicode.IsControl(r) && unicode.IsSpace(r)
}

func defaultDisplayName(protocol, host string, port int) string {
	if strings.Contains(host, ":") {
		return fmt.Sprintf("%s-[%s]:%d", protocol, host, port)
	}
	return fmt.Sprintf("%s-%s:%d", protocol, host, port)
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decodeFlexibleBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("%w: empty base64 payload", ErrInvalidConfig)
	}
	encodings := []*base64.Encoding{
		base64.StdEncoding.Strict(),
		base64.RawStdEncoding.Strict(),
		base64.URLEncoding.Strict(),
		base64.RawURLEncoding.Strict(),
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("%w: invalid base64 payload", ErrInvalidConfig)
}
