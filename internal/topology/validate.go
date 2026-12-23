package topology

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func ValidateShortID(sid string) error {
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

func ValidateOptionalNodeIPs(node NodeConfig) (bool, bool, error) {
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

// NormalizeCoreType validates and normalizes a node's core_type.
// Empty string defaults to CoreTypeXray ("xray"); "none", "xray", "haproxy", and "singbox" are accepted.
func NormalizeCoreType(coreType string) (string, error) {
	switch coreType {
	case "", CoreTypeXray:
		return CoreTypeXray, nil
	case CoreTypeNone:
		return CoreTypeNone, nil
	case CoreTypeHAProxy:
		return CoreTypeHAProxy, nil
	case CoreTypeSingbox:
		return CoreTypeSingbox, nil
	default:
		return "", fmt.Errorf("xray: unsupported core_type %q (allowed: %q, %q, %q, %q)", coreType, CoreTypeNone, CoreTypeXray, CoreTypeHAProxy, CoreTypeSingbox)
	}
}

// CoreSupportsClientTermination reports whether the given core type can terminate client proxy protocols.
func CoreSupportsClientTermination(coreType string) bool {
	return coreType == "" || coreType == CoreTypeXray || coreType == CoreTypeSingbox
}

// CoreSupportsL4Passthrough reports whether the given core type acts as an L4 passthrough relay.
func CoreSupportsL4Passthrough(coreType string) bool {
	return coreType == CoreTypeHAProxy
}

// NormalizeConfigMode validates and normalizes a node's config_mode.
// Empty string defaults to ConfigModeManaged ("managed").
func NormalizeConfigMode(mode string) (string, error) {
	switch mode {
	case "", ConfigModeManaged:
		return ConfigModeManaged, nil
	case ConfigModeTemplate:
		return ConfigModeTemplate, nil
	case ConfigModeRaw:
		return ConfigModeRaw, nil
	default:
		return "", fmt.Errorf("xray: unsupported config_mode %q (allowed: managed, template, raw)", mode)
	}
}

// NormalizeClientTransport validates and normalizes a node's legacy client_transport mode.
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

// NormalizeCoreClientTransport validates and normalizes an extended XrayCoreConfig client_transport.
// Accepts "xhttp", "vision", "ws", "grpc", and "httpupgrade" (empty defaults to "xhttp").
func NormalizeCoreClientTransport(transport string) (string, error) {
	switch transport {
	case "", ClientTransportXHTTP:
		return ClientTransportXHTTP, nil
	case ClientTransportVision, ClientTransportWS, ClientTransportGRPC, ClientTransportHTTPUpgrade:
		return transport, nil
	default:
		return "", fmt.Errorf("xray: unsupported core client_transport %q (allowed: xhttp, vision, ws, grpc, httpupgrade)", transport)
	}
}

// NormalizeTransitTransport validates and normalizes a node's transit_transport mode.
// Empty string defaults to TransitTransportXHTTP ("xhttp"); only "xhttp" and "vision"
// are accepted and any other value fails closed.
func NormalizeTransitTransport(transport string) (string, error) {
	switch transport {
	case "", TransitTransportXHTTP:
		return TransitTransportXHTTP, nil
	case TransitTransportVision:
		return TransitTransportVision, nil
	default:
		return "", fmt.Errorf("xray: unsupported transit_transport %q (allowed: %q, %q)", transport, TransitTransportXHTTP, TransitTransportVision)
	}
}

// NormalizeCoreTransitTransport validates and normalizes an Xray core_config transit_transport mode.
// Empty string defaults to TransitTransportXHTTP ("xhttp"); "xhttp", "vision", "ws", "grpc",
// and "httpupgrade" are accepted and any other value fails closed.
func NormalizeCoreTransitTransport(transport string) (string, error) {
	switch transport {
	case "", TransitTransportXHTTP:
		return TransitTransportXHTTP, nil
	case TransitTransportVision, TransitTransportWS, TransitTransportGRPC, TransitTransportHTTPUpgrade:
		return transport, nil
	default:
		return "", fmt.Errorf("xray: unsupported core transit_transport %q (allowed: xhttp, vision, ws, grpc, httpupgrade)", transport)
	}
}

// NormalizeSingboxTransitTransport validates and normalizes a sing-box node's transit_transport mode.
// Empty string defaults to TransitTransportVision ("vision"); "vision", "ws", and "grpc" are allowed,
// and "xhttp" is rejected fail-closed.
func NormalizeSingboxTransitTransport(transport string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "", TransitTransportVision:
		return TransitTransportVision, nil
	case TransitTransportWS:
		return TransitTransportWS, nil
	case TransitTransportGRPC:
		return TransitTransportGRPC, nil
	default:
		return "", fmt.Errorf("xray: unsupported singbox transit_transport %q (allowed: %q, %q, %q)", transport, TransitTransportVision, TransitTransportWS, TransitTransportGRPC)
	}
}

// NormalizeFingerprint validates an optional uTLS fingerprint identifier fail-closed.
// Empty string returns "" (callers fall back to cluster/DefaultFingerprint).
func NormalizeFingerprint(fp string) (string, error) {
	if fp == "" {
		return "", nil
	}
	if len(fp) > 32 {
		return "", fmt.Errorf("xray: fingerprint %q exceeds 32 characters", fp)
	}
	for i := 0; i < len(fp); i++ {
		c := fp[i]
		isValid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.'
		if !isValid {
			return "", fmt.Errorf("xray: invalid fingerprint %q", fp)
		}
	}
	return strings.ToLower(fp), nil
}

// NormalizeSpiderX validates an optional REALITY spiderX path fail-closed.
// Empty string returns "" (callers fall back to cluster/DefaultSpiderX).
func NormalizeSpiderX(spx string) (string, error) {
	if spx == "" {
		return "", nil
	}
	if len(spx) > 512 || ContainsAnyControl(spx) || strings.ContainsAny(spx, " \t") || !strings.HasPrefix(spx, "/") {
		return "", fmt.Errorf("xray: invalid spiderX %q (must start with '/' without whitespace or control characters)", spx)
	}
	return spx, nil
}

// NormalizeDomainStrategy validates and normalizes a node's routing.domainStrategy setting.
// Empty string and "auto" both normalize to "auto".
func NormalizeDomainStrategy(ds string) (string, error) {
	switch ds {
	case "", DomainStrategyAuto:
		return DomainStrategyAuto, nil
	case DomainStrategyAsIs, DomainStrategyIPIfNonMatch, DomainStrategyIPOnDemand:
		return ds, nil
	default:
		return "", fmt.Errorf("xray: unsupported domain_strategy %q (allowed: auto, AsIs, IPIfNonMatch, IPOnDemand)", ds)
	}
}

func normalizeToggleMode(val, fieldName string) (string, error) {
	switch val {
	case "", SniffingModeAuto:
		return SniffingModeAuto, nil
	case SniffingModeOn, SniffingModeTrue:
		return SniffingModeOn, nil
	case SniffingModeOff, SniffingModeFalse:
		return SniffingModeOff, nil
	default:
		return "", fmt.Errorf("xray: unsupported %s %q (allowed: auto, on, true, off, false)", fieldName, val)
	}
}

// NormalizeSniffingMode validates and normalizes a node's sniffing mode ("auto", "on"/"true", "off"/"false").
func NormalizeSniffingMode(mode string) (string, error) {
	return normalizeToggleMode(mode, "sniffing_mode")
}

// NormalizeBlockPrivateIPs validates and normalizes a node's private-IP blocking mode ("auto", "on"/"true", "off"/"false").
func NormalizeBlockPrivateIPs(mode string) (string, error) {
	return normalizeToggleMode(mode, "block_private_ips")
}

// NormalizeSniffingDestOverride validates an optional sniffing destOverride protocol list fail-closed.
func NormalizeSniffingDestOverride(vals []string) ([]string, error) {
	if len(vals) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(vals))
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		switch v {
		case "http", "tls", "quic", "fakedns", "fakedns+others":
			if _, dup := seen[v]; !dup {
				seen[v] = struct{}{}
				out = append(out, v)
			}
		default:
			return nil, fmt.Errorf("xray: unsupported sniffing destOverride %q", v)
		}
	}
	return out, nil
}

const (
	MaxTransitTCPKeepAliveSec   int   = 86_400
	maxTransitXMuxHKeepAliveSec int64 = 86_400
	maxTransitTCPKeepAliveSec   int   = MaxTransitTCPKeepAliveSec
	maxTransitXMuxRangeVal      int64 = 1_000_000
)

// NormalizeXHTTPXMux validates an optional XHTTP xmux configuration fail-closed.
// Returns nil when xm is nil; returns a non-nil empty struct when xm is non-nil with all zero fields
// so callers can distinguish "unset (use default)" from "explicitly disabled".
func NormalizeXHTTPXMux(xm *XHTTPXMuxSettings) (*XHTTPXMuxSettings, error) {
	if xm == nil {
		return nil, nil
	}
	cp := *xm
	for _, f := range []struct {
		name string
		val  string
	}{
		{"xmux.maxConcurrency", cp.MaxConcurrency},
		{"xmux.maxConnections", cp.MaxConnections},
		{"xmux.cMaxReuseTimes", cp.CMaxReuseTimes},
		{"xmux.hMaxRequestTimes", cp.HMaxRequestTimes},
		{"xmux.hMaxReusableSecs", cp.HMaxReusableSecs},
	} {
		if err := validateXMuxRangeValue(f.name, f.val); err != nil {
			return nil, err
		}
	}
	if cp.HKeepAlivePeriod < 0 || cp.HKeepAlivePeriod > maxTransitXMuxHKeepAliveSec {
		return nil, fmt.Errorf("xray: invalid xmux.hKeepAlivePeriod %d (must be 0..%d)", cp.HKeepAlivePeriod, maxTransitXMuxHKeepAliveSec)
	}
	return &cp, nil
}

// ValidateXPaddingBytes validates an XHTTP xPaddingBytes range or integer string.
func ValidateXPaddingBytes(raw string) error {
	return validateXMuxRangeValue("x_padding_bytes", raw)
}

func validateXMuxRangeValue(name, raw string) error {
	if raw == "" {
		return nil
	}
	if strings.TrimSpace(raw) != raw || ContainsAnyControl(raw) {
		return fmt.Errorf("xray: invalid %s %q", name, raw)
	}
	parts := strings.Split(raw, "-")
	if len(parts) > 2 {
		return fmt.Errorf("xray: invalid %s %q", name, raw)
	}
	var prev int64
	for i, p := range parts {
		if p == "" {
			return fmt.Errorf("xray: invalid %s %q", name, raw)
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 0 || n > maxTransitXMuxRangeVal {
			return fmt.Errorf("xray: invalid %s %q", name, raw)
		}
		if i == 1 && n < prev {
			return fmt.Errorf("xray: invalid %s range %q (min > max)", name, raw)
		}
		prev = n
	}
	return nil
}

// ValidateTransitTCPKeepAliveInterval validates an optional TCP keepalive interval in seconds fail-closed.
func ValidateTransitTCPKeepAliveInterval(v *int) error {
	if v == nil {
		return nil
	}
	if *v < 0 || *v > maxTransitTCPKeepAliveSec {
		return fmt.Errorf("xray: invalid transit_tcp_keepalive_interval %d (must be 0..%d)", *v, maxTransitTCPKeepAliveSec)
	}
	return nil
}

// ValidateDialerProxyGraph verifies that every outbound in outbounds is a valid JSON object
// with a unique non-empty tag, that every streamSettings.sockopt.dialerProxy reference is
// well-formed and resolves to an existing outbound tag in outbounds, and that the dialerProxy
// dependency graph contains zero self-loops or cycles.
func ValidateDialerProxyGraph(outbounds []json.RawMessage) error {
	tags := make([]string, 0, len(outbounds))
	dialerByTag := make(map[string]string, len(outbounds))
	for i, raw := range outbounds {
		tag, dp, err := parseOutboundDialerEdge(i, raw)
		if err != nil {
			return err
		}
		if _, dup := dialerByTag[tag]; dup {
			return fmt.Errorf("xray: duplicate outbound tag %q", tag)
		}
		tags = append(tags, tag)
		dialerByTag[tag] = dp
	}
	for _, tag := range tags {
		dp := dialerByTag[tag]
		if dp == "" {
			continue
		}
		if dp == tag {
			return fmt.Errorf("xray: outbound %q dialerProxy forms self-loop", tag)
		}
		if _, exists := dialerByTag[dp]; !exists {
			return fmt.Errorf("xray: outbound %q dialerProxy references unknown tag %q", tag, dp)
		}
	}
	return checkDialerProxyCycle(tags, dialerByTag)
}

func parseOutboundDialerEdge(idx int, raw json.RawMessage) (string, string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "", "", fmt.Errorf("xray: outbound[%d] JSON is empty", idx)
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return "", "", fmt.Errorf("xray: outbound[%d] must be a valid JSON object", idx)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", "", fmt.Errorf("xray: outbound[%d] must be a single JSON object", idx)
	}
	tagVal, hasTag, err := LookupCaseInsensitiveField(obj, "tag")
	if err != nil {
		return "", "", fmt.Errorf("xray: outbound[%d]: %w", idx, err)
	}
	tag, ok := tagVal.(string)
	if !hasTag || !ok || strings.TrimSpace(tag) == "" || strings.TrimSpace(tag) != tag || ContainsAnyControl(tag) {
		return "", "", fmt.Errorf("xray: outbound[%d] missing valid tag", idx)
	}
	dp, err := extractDialerProxy(tag, obj)
	if err != nil {
		return "", "", err
	}
	return tag, dp, nil
}

func extractDialerProxy(tag string, obj map[string]any) (string, error) {
	streamVal, hasStream, err := LookupCaseInsensitiveField(obj, "streamSettings")
	if err != nil {
		return "", fmt.Errorf("xray: outbound %q: %w", tag, err)
	}
	if !hasStream || streamVal == nil {
		return "", nil
	}
	streamMap, ok := streamVal.(map[string]any)
	if !ok {
		return "", fmt.Errorf("xray: outbound %q streamSettings must be a JSON object", tag)
	}
	sockoptVal, hasSockopt, err := LookupCaseInsensitiveField(streamMap, "sockopt")
	if err != nil {
		return "", fmt.Errorf("xray: outbound %q streamSettings: %w", tag, err)
	}
	if !hasSockopt || sockoptVal == nil {
		return "", nil
	}
	sockoptMap, ok := sockoptVal.(map[string]any)
	if !ok {
		return "", fmt.Errorf("xray: outbound %q streamSettings.sockopt must be a JSON object", tag)
	}
	dpVal, hasDP, err := LookupCaseInsensitiveField(sockoptMap, "dialerProxy")
	if err != nil {
		return "", fmt.Errorf("xray: outbound %q streamSettings.sockopt: %w", tag, err)
	}
	if !hasDP {
		return "", nil
	}
	dp, ok := dpVal.(string)
	if !ok {
		return "", fmt.Errorf("xray: outbound %q streamSettings.sockopt.dialerProxy must be a string", tag)
	}
	if dp == "" {
		return "", nil
	}
	if strings.TrimSpace(dp) != dp || ContainsAnyControl(dp) {
		return "", fmt.Errorf("xray: outbound %q has invalid dialerProxy tag", tag)
	}
	return dp, nil
}

// LookupCaseInsensitiveField finds key in m using ASCII/Unicode case-insensitive
// matching (mirroring Go encoding/json) and fails closed on case-colliding duplicates.
func LookupCaseInsensitiveField(m map[string]any, key string) (any, bool, error) {
	var found any
	var matched bool
	for k, v := range m {
		if !strings.EqualFold(k, key) {
			continue
		}
		if matched {
			return nil, false, fmt.Errorf("duplicate %s key %q", key, k)
		}
		found = v
		matched = true
	}
	return found, matched, nil
}

func checkDialerProxyCycle(tags []string, dialerByTag map[string]string) error {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(tags))
	for _, start := range tags {
		if state[start] != unvisited {
			continue
		}
		path := make([]string, 0, 4)
		for cur := start; cur != ""; cur = dialerByTag[cur] {
			if state[cur] == visited {
				break
			}
			if state[cur] == visiting {
				return fmt.Errorf("xray: dialerProxy cycle detected involving %q", cur)
			}
			state[cur] = visiting
			path = append(path, cur)
		}
		for _, node := range path {
			state[node] = visited
		}
	}
	return nil
}

func ResolveRealityDest(node NodeConfig, clusterIPs []netip.Addr) (string, error) {
	mode := node.RealityMode
	if mode == "" {
		mode = RealityModeSelfSteal
	}
	switch mode {
	case RealityModeSelfSteal:
		if node.CoverTLSPort < 1 || node.CoverTLSPort > 65535 {
			return "", fmt.Errorf("xray: node %q in self_steal mode requires valid cover_tls_port (1..65535)", node.Name)
		}
		return fmt.Sprintf("127.0.0.1:%d", node.CoverTLSPort), nil
	case RealityModeExternal:
		if err := ValidateExternalDest(node.RealityDest, clusterIPs); err != nil {
			return "", fmt.Errorf("xray: node %q: %w", node.Name, err)
		}
		return node.RealityDest, nil
	default:
		return "", fmt.Errorf("xray: node %q has invalid reality_mode %q", node.Name, node.RealityMode)
	}
}

func ValidateServerRealityParams(node NodeConfig) error {
	if err := ValidateSNI(node.RealitySNI); err != nil {
		return fmt.Errorf("xray: node %q: %w", node.Name, err)
	}
	if strings.TrimSpace(node.RealityPrivateKey) == "" {
		return fmt.Errorf("xray: node %q missing reality private key", node.Name)
	}
	if err := ValidateShortID(node.RealityShortID); err != nil {
		return fmt.Errorf("xray: node %q: %w", node.Name, err)
	}
	return nil
}

func FindNode(nodes []NodeConfig, name string) (NodeConfig, error) {
	if name == "" {
		return NodeConfig{}, errors.New("xray: node name is required")
	}
	for _, n := range nodes {
		if n.Name == name {
			return n, nil
		}
	}
	return NodeConfig{}, fmt.Errorf("xray: node %q not found in cluster state", name)
}

func ClientFlowForTransport(transport string) string {
	if transport == ClientTransportVision {
		return VLESSFlowVision
	}
	return ""
}

func ResolveTransportDefaults(state ClusterState) (TransportDefaults, error) {
	apiPort := state.APIPort
	if apiPort == 0 {
		apiPort = DefaultAPIPort
	}
	if apiPort < 1 || apiPort > 65535 {
		return TransportDefaults{}, fmt.Errorf("xray: invalid api_port %d", apiPort)
	}
	path := state.XHTTPPath
	if path == "" {
		path = DefaultXHTTPPath
	}
	mode := state.XHTTPMode
	if mode == "" {
		mode = DefaultXHTTPMode
	}
	padding := state.XPaddingBytes
	if padding == "" {
		padding = DefaultXPaddingBytes
	}
	fp, err := NormalizeFingerprint(state.Fingerprint)
	if err != nil {
		return TransportDefaults{}, err
	}
	if fp == "" {
		fp = DefaultFingerprint
	}
	spx, err := NormalizeSpiderX(state.SpiderX)
	if err != nil {
		return TransportDefaults{}, err
	}
	if spx == "" {
		spx = DefaultSpiderX
	}
	xmux, err := NormalizeXHTTPXMux(state.TransitXHTTPXMux)
	if err != nil {
		return TransportDefaults{}, err
	}
	if err := ValidateTransitTCPKeepAliveInterval(state.TransitTCPKeepAliveInterval); err != nil {
		return TransportDefaults{}, err
	}
	var kaPtr *int
	if state.TransitTCPKeepAliveInterval != nil {
		v := *state.TransitTCPKeepAliveInterval
		kaPtr = &v
	}
	return TransportDefaults{
		APIPort:          apiPort,
		XHTTPPath:        path,
		XHTTPMode:        mode,
		XPadding:         padding,
		FP:               fp,
		SpiderX:          spx,
		TransitXMux:      xmux,
		TransitKeepAlive: kaPtr,
	}, nil
}

func CloneXHTTPXMux(xm *XHTTPXMuxSettings) *XHTTPXMuxSettings {
	if xm == nil {
		return nil
	}
	cp := *xm
	return &cp
}

func IsEmptyXHTTPXMux(xm *XHTTPXMuxSettings) bool {
	return xm == nil || (xm.MaxConcurrency == "" &&
		xm.MaxConnections == "" &&
		xm.CMaxReuseTimes == "" &&
		xm.HMaxRequestTimes == "" &&
		xm.HMaxReusableSecs == "" &&
		xm.HKeepAlivePeriod == 0)
}

func ParseCanonicalOutboundMap(raw json.RawMessage) (map[string]any, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, errors.New("upstream outbound JSON is empty")
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, errors.New("upstream outbound must be a valid JSON object")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("upstream outbound must be a single JSON object")
	}
	proto, _ := obj["protocol"].(string)
	if strings.TrimSpace(proto) == "" {
		return nil, errors.New("upstream outbound missing protocol")
	}
	// Reject nested proxy chains fail-closed anywhere in the outbound JSON tree.
	if err := RejectNestedProxyChains(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func CanonicalizeUpstreamOutbound(tag string, raw json.RawMessage) (json.RawMessage, error) {
	obj, err := ParseCanonicalOutboundMap(raw)
	if err != nil {
		return nil, err
	}
	// Enforce deterministic slot egress tag regardless of input tag.
	obj["tag"] = tag
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("canonicalize upstream outbound: %w", err)
	}
	return out, nil
}

func RejectNestedProxyChains(v any) error {
	switch cur := v.(type) {
	case map[string]any:
		for k, val := range cur {
			if strings.EqualFold(k, "proxySettings") || strings.EqualFold(k, "dialerProxy") {
				return fmt.Errorf("upstream outbound must not contain forbidden proxy chain field %q", k)
			}
			if err := RejectNestedProxyChains(val); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range cur {
			if err := RejectNestedProxyChains(elem); err != nil {
				return err
			}
		}
	}
	return nil
}
