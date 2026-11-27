package xray

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// IPResolver resolves a validated DNS hostname to its IP addresses for SSRF/loop protection.
type IPResolver func(ctx context.Context, host string) ([]netip.Addr, error)

var (
	// ErrInvalidExternalDest is returned when an external REALITY destination fails fail-closed validation.
	ErrInvalidExternalDest = errors.New("xray: invalid external reality dest")

	forbiddenPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),       // "This" network (RFC 1122)
		netip.MustParsePrefix("10.0.0.0/8"),      // RFC 1918
		netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT (RFC 6598)
		netip.MustParsePrefix("127.0.0.0/8"),     // IPv4 loopback
		netip.MustParsePrefix("169.254.0.0/16"),  // IPv4 link-local
		netip.MustParsePrefix("172.16.0.0/12"),   // RFC 1918
		netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
		netip.MustParsePrefix("192.88.99.0/24"),  // Deprecated 6to4 relay anycast (RFC 7526)
		netip.MustParsePrefix("192.168.0.0/16"),  // RFC 1918
		netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking (RFC 2544)
		netip.MustParsePrefix("224.0.0.0/4"),     // IPv4 multicast
		netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / broadcast
		netip.MustParsePrefix("::/96"),           // IPv6 unspecified, loopback, and obsolete IPv4-compatible
		netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated SIIT (RFC 2765)
		netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known (RFC 6052)
		netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use (RFC 8215)
		netip.MustParsePrefix("100::/64"),        // IPv6 discard-only (RFC 6666)
		netip.MustParsePrefix("2001::/32"),       // IPv6 Teredo (RFC 4380)
		netip.MustParsePrefix("2002::/16"),       // IPv6 6to4 (RFC 3056)
		netip.MustParsePrefix("fc00::/7"),        // IPv6 ULA (RFC 4193)
		netip.MustParsePrefix("fe80::/10"),       // IPv6 link-local
		netip.MustParsePrefix("fec0::/10"),       // Deprecated IPv6 site-local (RFC 3879)
		netip.MustParsePrefix("ff00::/8"),        // IPv6 multicast
	}

	forbiddenHostSuffixes = []string{
		".localhost",
		".local",
		".internal",
		".localdomain",
		".home.arpa",
		".arpa",
	}
)

// ValidateExternalDest strictly validates an external REALITY destination ("host:port").
// It fails closed on:
//   - invalid host:port syntax or invalid ports (<=0 or >65535)
//   - loopback, RFC 1918, ULA (fc00::/7), link-local, CGNAT (100.64.0.0/10),
//     NAT64 (64:ff9b::/96, 64:ff9b:1::/48), multicast, unspecified, reserved ranges,
//     and IPv4-mapped IPv6 variants of any forbidden range
//   - localhost, *.localhost, *.local, *.internal, single-label hosts, or numeric/hex IP obfuscations
//   - any IP address belonging to clusterIPs
func ValidateExternalDest(dest string, clusterIPs []netip.Addr) error {
	_, _, err := validateExternalDestSyntax(dest, clusterIPs)
	return err
}

// ValidateExternalDestWithResolver runs syntactic ValidateExternalDest and, when
// dest uses a DNS hostname and resolve is non-nil, resolves the hostname fail-closed
// and verifies that every resolved IP address is public/allowed and not in clusterIPs.
func ValidateExternalDestWithResolver(
	ctx context.Context,
	dest string,
	clusterIPs []netip.Addr,
	resolve IPResolver,
) error {
	host, isIP, err := validateExternalDestSyntax(dest, clusterIPs)
	if err != nil {
		return err
	}
	if isIP || resolve == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: DNS resolution canceled: %w", ErrInvalidExternalDest, err)
	}
	addrs, err := resolve(ctx, strings.ToLower(host))
	if err != nil {
		return fmt.Errorf("%w: hostname resolution failed: %w", ErrInvalidExternalDest, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("%w: hostname resolved to no IP addresses", ErrInvalidExternalDest)
	}
	for _, addr := range addrs {
		if err := validateExternalIP(addr, clusterIPs); err != nil {
			return err
		}
	}
	return nil
}

func validateExternalDestSyntax(dest string, clusterIPs []netip.Addr) (host string, isIP bool, err error) {
	if dest == "" || strings.TrimSpace(dest) != dest {
		return "", false, fmt.Errorf("%w: destination must be non-empty without surrounding whitespace", ErrInvalidExternalDest)
	}
	if strings.ContainsAny(dest, " \t\r\n/\\@?#") || strings.Contains(dest, "://") {
		return "", false, fmt.Errorf("%w: destination must be host:port without scheme or path", ErrInvalidExternalDest)
	}

	host, portStr, err := net.SplitHostPort(dest)
	if err != nil {
		return "", false, fmt.Errorf("%w: invalid host:port format", ErrInvalidExternalDest)
	}
	if err := validatePortString(portStr); err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrInvalidExternalDest, err)
	}
	if host == "" {
		return "", false, fmt.Errorf("%w: host must not be empty", ErrInvalidExternalDest)
	}

	// Reject any IPv6 zone identifier immediately.
	if strings.ContainsRune(host, '%') {
		return "", false, fmt.Errorf("%w: scoped IP zones are not permitted", ErrInvalidExternalDest)
	}

	if addr, parseErr := netip.ParseAddr(host); parseErr == nil {
		if err := validateExternalIP(addr, clusterIPs); err != nil {
			return "", false, err
		}
		return host, true, nil
	}

	// Not a literal IP: must be a valid public multi-label DNS hostname.
	if err := validateExternalHostname(host); err != nil {
		return "", false, err
	}
	return host, false, nil
}

func validatePortString(portStr string) error {
	if portStr == "" || len(portStr) > 5 {
		return errors.New("invalid port")
	}
	if portStr[0] == '0' {
		return errors.New("port must not have leading zeros")
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return errors.New("port must be numeric")
		}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("port out of range 1..65535")
	}
	return nil
}

func validateExternalIP(addr netip.Addr, clusterIPs []netip.Addr) error {
	if !addr.IsValid() || addr.Zone() != "" {
		return fmt.Errorf("%w: invalid IP address", ErrInvalidExternalDest)
	}
	unmapped := addr.Unmap()
	if unmapped.IsLoopback() ||
		unmapped.IsPrivate() ||
		unmapped.IsLinkLocalUnicast() ||
		unmapped.IsLinkLocalMulticast() ||
		unmapped.IsMulticast() ||
		unmapped.IsUnspecified() {
		return fmt.Errorf("%w: forbidden IP range", ErrInvalidExternalDest)
	}
	for _, pfx := range forbiddenPrefixes {
		if pfx.Contains(unmapped) {
			return fmt.Errorf("%w: IP lies in forbidden prefix %s", ErrInvalidExternalDest, pfx)
		}
	}
	for _, cip := range clusterIPs {
		if cip.IsValid() && cip.Unmap() == unmapped {
			return fmt.Errorf("%w: destination IP matches a cluster node IP", ErrInvalidExternalDest)
		}
	}
	return nil
}

func validateExternalHostname(host string) error {
	if strings.ContainsAny(host, ":[]") {
		return fmt.Errorf("%w: invalid hostname characters", ErrInvalidExternalDest)
	}
	lower := strings.ToLower(host)
	if strings.HasPrefix(lower, ".") || strings.HasSuffix(lower, ".") {
		return fmt.Errorf("%w: hostname must not start or end with a dot", ErrInvalidExternalDest)
	}
	if len(lower) > 253 {
		return fmt.Errorf("%w: hostname exceeds 253 characters", ErrInvalidExternalDest)
	}
	if err := checkForbiddenHostname(lower); err != nil {
		return err
	}

	labels := strings.Split(lower, ".")
	if len(labels) < 2 {
		return fmt.Errorf("%w: hostname must be a fully qualified domain name", ErrInvalidExternalDest)
	}
	if err := validateDNSLabels(labels); err != nil {
		return err
	}

	// TLD must be alphabetic (or punycode xn--...) to block numeric/octal/hex IPv4 obfuscation
	// such as 127.1, 0177.0.0.1, or 0x7f.0.0.1.
	tld := labels[len(labels)-1]
	if !isValidPublicTLD(tld) {
		return fmt.Errorf("%w: invalid top-level domain", ErrInvalidExternalDest)
	}
	return nil
}

func checkForbiddenHostname(lower string) error {
	if lower == "localhost" {
		return fmt.Errorf("%w: localhost is forbidden", ErrInvalidExternalDest)
	}
	for _, suffix := range forbiddenHostSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return fmt.Errorf("%w: internal hostname suffix %q is forbidden", ErrInvalidExternalDest, suffix)
		}
	}
	return nil
}

func validateDNSLabels(labels []string) error {
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return fmt.Errorf("%w: invalid DNS label length", ErrInvalidExternalDest)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("%w: DNS label must not start or end with hyphen", ErrInvalidExternalDest)
		}
		for i := 0; i < len(label); i++ {
			if !isDNSLabelChar(label[i]) {
				return fmt.Errorf("%w: invalid character in hostname", ErrInvalidExternalDest)
			}
		}
	}
	return nil
}

func isDNSLabelChar(c byte) bool {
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

// ValidateSNI checks that a REALITY serverName is a clean DNS hostname.
func ValidateSNI(sni string) error {
	if sni == "" || strings.TrimSpace(sni) != sni {
		return errors.New("xray: reality_sni must be non-empty")
	}
	if _, err := netip.ParseAddr(sni); err == nil {
		return errors.New("xray: reality_sni must be a domain name, not an IP literal")
	}
	if err := validateExternalHostname(sni); err != nil {
		return fmt.Errorf("xray: invalid reality_sni: %w", err)
	}
	return nil
}

// ValidatePublicDomain checks that an optional node public_domain is a clean DNS hostname
// (never an IP literal, scheme, port, path, or control characters) and returns the normalized lowercase domain.
func ValidatePublicDomain(raw string) (string, error) {
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "", errors.New("xray: invalid public_domain: contains control character")
		}
	}
	domain := strings.ToLower(strings.TrimSpace(raw))
	if domain == "" {
		return "", nil
	}
	if _, err := netip.ParseAddr(domain); err == nil {
		return "", errors.New("xray: public_domain must be a domain name, not an IP literal")
	}
	if err := validateExternalHostname(domain); err != nil {
		return "", fmt.Errorf("xray: invalid public_domain: %w", err)
	}
	return domain, nil
}

// CollectClusterIPs extracts all valid public IPv4/IPv6 addresses from cluster nodes
// (unmapped and deduplicated) for external REALITY destination validation.
func CollectClusterIPs(nodes []NodeConfig) []netip.Addr {
	seen := make(map[netip.Addr]struct{}, len(nodes)*2)
	var out []netip.Addr
	add := func(raw string) {
		if raw == "" {
			return
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !addr.IsValid() || addr.Zone() != "" {
			return
		}
		u := addr.Unmap()
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	for _, n := range nodes {
		add(n.PublicIPv4)
		add(n.PublicIPv6)
	}
	return out
}

func validateShortID(sid string) error {
	if sid == "" {
		return nil
	}
	if len(sid) > 16 || len(sid)%2 != 0 {
		return errors.New("xray: reality_short_id must be even-length hex up to 16 characters")
	}
	for i := 0; i < len(sid); i++ {
		if !isHexChar(sid[i]) {
			return errors.New("xray: reality_short_id must be valid hex")
		}
	}
	return nil
}

func isHexChar(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func validateOptionalNodeIPs(node NodeConfig) (bool, bool, error) {
	hasV4 := node.PublicIPv4 != ""
	hasV6 := node.PublicIPv6 != ""
	if hasV4 {
		a, err := netip.ParseAddr(node.PublicIPv4)
		if err != nil || !a.Is4() {
			return false, false, fmt.Errorf("xray: node %q has invalid public_ipv4", node.Name)
		}
	}
	if hasV6 {
		a, err := netip.ParseAddr(node.PublicIPv6)
		if err != nil || !a.Is6() || a.Is4In6() || a.Zone() != "" {
			return false, false, fmt.Errorf("xray: node %q has invalid public_ipv6", node.Name)
		}
	}
	return hasV4, hasV6, nil
}

func validateNodeIPs(node NodeConfig) (bool, bool, error) {
	hasV4, hasV6, err := validateOptionalNodeIPs(node)
	if err != nil {
		return false, false, err
	}
	if !hasV4 && !hasV6 {
		return false, false, fmt.Errorf("xray: node %q must have at least one public IPv4 or IPv6 address", node.Name)
	}
	return hasV4, hasV6, nil
}

var wgIPAllowedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fd00::/8"),
}

// ValidateWGIP validates an optional WireGuard wg0 overlay IP address fail-closed.
// An empty string is allowed; any non-empty value must be a valid IP literal without
// a zone inside strictly private/CGNAT/ULA ranges (10.0.0.0/8, 172.16.0.0/12,
// 192.168.0.0/16, 100.64.0.0/10, fd00::/8).
func ValidateWGIP(raw string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsRune(raw, '%') {
		return errors.New("xray: wg_ip must be a plain IP literal without whitespace or zone")
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil || !addr.IsValid() || addr.Zone() != "" || addr.Is4In6() {
		return errors.New("xray: wg_ip is not a valid IPv4 or IPv6 address")
	}
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() {
		return errors.New("xray: wg_ip must not be unspecified, loopback, link-local, or multicast")
	}
	for _, pfx := range wgIPAllowedPrefixes {
		if pfx.Contains(addr) {
			return nil
		}
	}
	return errors.New("xray: wg_ip must lie in private, CGNAT, or ULA range")
}

// NormalizeClientTransport validates and normalizes a node's client_transport mode.
// Empty string defaults to ClientTransportXHTTP ("xhttp"); only "xhttp" and "vision"
// are accepted and any other value fails closed.
func NormalizeClientTransport(transport string) (string, error) {
	switch transport {
	case "", ClientTransportXHTTP:
		return ClientTransportXHTTP, nil
	case ClientTransportVision:
		return ClientTransportVision, nil
	default:
		return "", fmt.Errorf("xray: unsupported client_transport %q (allowed: %q, %q)", transport, ClientTransportXHTTP, ClientTransportVision)
	}
}
