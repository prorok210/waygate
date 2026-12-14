// Package ipmgmt provides IPv4/IPv6 health monitoring, cloud/DNS provider
// adapters, and a resumable fail-closed IP rotation state machine.
package ipmgmt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	// FamilyIPv4 identifies an IPv4 address family.
	FamilyIPv4 = "ipv4"
	// FamilyIPv6 identifies an IPv6 address family.
	FamilyIPv6 = "ipv6"

	// DefaultProbePort is the default TCP/TLS port used for IP health probes.
	DefaultProbePort = 443
)

var (
	// ErrInvalidIP indicates an address failed syntactic or public-range validation.
	ErrInvalidIP = errors.New("invalid or forbidden IP address")
	// ErrInvalidConfig indicates provider or monitor configuration failed validation.
	ErrInvalidConfig = errors.New("invalid configuration")
	// ErrNotFound indicates a requested resource was not found.
	ErrNotFound = errors.New("resource not found")
	// ErrUnsupported indicates a provider does not support the requested operation.
	ErrUnsupported = errors.New("operation not supported by provider")
)

var forbiddenPrefixes = []netip.Prefix{
	// IPv4 non-public / special-use ranges (RFC 5737 doc ranges intentionally allowed).
	netip.MustParsePrefix("0.0.0.0/8"),      // "This host" / unspecified network (RFC 1122)
	netip.MustParsePrefix("10.0.0.0/8"),     // RFC 1918
	netip.MustParsePrefix("100.64.0.0/10"),  // CGNAT / Shared Address Space (RFC 6598)
	netip.MustParsePrefix("127.0.0.0/8"),    // Loopback
	netip.MustParsePrefix("169.254.0.0/16"), // Link-local
	netip.MustParsePrefix("172.16.0.0/12"),  // RFC 1918
	netip.MustParsePrefix("192.0.0.0/24"),   // IETF Protocol Assignments (RFC 6890)
	netip.MustParsePrefix("192.88.99.0/24"), // Deprecated 6to4 Relay Anycast (RFC 7526)
	netip.MustParsePrefix("192.168.0.0/16"), // RFC 1918
	netip.MustParsePrefix("198.18.0.0/15"),  // Benchmarking (RFC 2544)
	netip.MustParsePrefix("224.0.0.0/4"),    // Multicast
	netip.MustParsePrefix("240.0.0.0/4"),    // Reserved + limited broadcast 255.255.255.255/32

	// IPv6 non-public / special-use ranges (RFC 3849 2001:db8::/32 intentionally allowed).
	netip.MustParsePrefix("::/96"),           // Deprecated IPv4-compatible IPv6 & :: / ::1
	netip.MustParsePrefix("::ffff:0:0/96"),   // IPv4-mapped IPv6
	netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated SIIT (RFC 2765)
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known prefix (RFC 6052)
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use prefix (RFC 8215)
	netip.MustParsePrefix("100::/64"),        // Discard-only (RFC 6666)
	netip.MustParsePrefix("2001::/32"),       // Teredo (RFC 4380)
	netip.MustParsePrefix("2002::/16"),       // 6to4 (RFC 3056)
	netip.MustParsePrefix("fc00::/7"),        // ULA (RFC 4193)
	netip.MustParsePrefix("fe80::/10"),       // Link-local
	netip.MustParsePrefix("fec0::/10"),       // Deprecated site-local
	netip.MustParsePrefix("ff00::/8"),        // Multicast
}

// ValidatePublicIP parses and validates an IPv4 or IPv6 address fail-closed.
// It rejects RFC 1918, loopback, ULA, link-local, CGNAT, NAT64, multicast,
// unspecified, reserved, zoned, and IPv4-mapped IPv6 addresses, while allowing
// valid global unicast addresses as well as RFC 5737 and RFC 3849 test ranges.
func ValidatePublicIP(raw string) (netip.Addr, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Addr{}, "", fmt.Errorf("%w: empty address", ErrInvalidIP)
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return netip.Addr{}, "", fmt.Errorf("%w: parse failed", ErrInvalidIP)
	}
	if addr.Zone() != "" {
		return netip.Addr{}, "", fmt.Errorf("%w: zoned address rejected", ErrInvalidIP)
	}
	if addr.Is4In6() {
		return netip.Addr{}, "", fmt.Errorf("%w: IPv4-mapped IPv6 address rejected", ErrInvalidIP)
	}
	if isForbiddenSpecialAddr(addr) {
		return netip.Addr{}, "", fmt.Errorf("%w: address %s is in a forbidden range", ErrInvalidIP, addr.String())
	}
	for _, prefix := range forbiddenPrefixes {
		if prefix.Contains(addr) {
			return netip.Addr{}, "", fmt.Errorf("%w: address %s is in reserved range %s", ErrInvalidIP, addr.String(), prefix.String())
		}
	}
	if !addr.IsGlobalUnicast() {
		return netip.Addr{}, "", fmt.Errorf("%w: address %s is not global unicast", ErrInvalidIP, addr.String())
	}
	if addr.Is4() {
		return addr, FamilyIPv4, nil
	}
	return addr, FamilyIPv6, nil
}

func isForbiddenSpecialAddr(addr netip.Addr) bool {
	return addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsInterfaceLocalMulticast()
}

// ValidatePublicIPFamily validates that raw is a valid public IP belonging to
// expectedFamily ("ipv4" or "ipv6").
func ValidatePublicIPFamily(raw, expectedFamily string) (netip.Addr, error) {
	if expectedFamily != FamilyIPv4 && expectedFamily != FamilyIPv6 {
		return netip.Addr{}, fmt.Errorf("%w: unsupported address family %q", ErrInvalidIP, expectedFamily)
	}
	addr, family, err := ValidatePublicIP(raw)
	if err != nil {
		return netip.Addr{}, err
	}
	if family != expectedFamily {
		return netip.Addr{}, fmt.Errorf("%w: expected %s, got %s", ErrInvalidIP, expectedFamily, family)
	}
	return addr, nil
}

// ValidateFamily returns an error unless family is "ipv4" or "ipv6".
func ValidateFamily(family string) error {
	if family != FamilyIPv4 && family != FamilyIPv6 {
		return fmt.Errorf("%w: unsupported address family %q", ErrInvalidConfig, family)
	}
	return nil
}

// ValidatePort validates a TCP/UDP port number (1..65535).
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%w: port %d out of range [1..65535]", ErrInvalidConfig, port)
	}
	return nil
}

// validateStrictPort validates a canonical base-10 TCP/UDP port string in 1..65535,
// rejecting leading '+'/'-'/'0', whitespace, and non-ASCII digits.
func validateStrictPort(raw string) error {
	if raw == "" || len(raw) > 5 || raw[0] == '0' {
		return fmt.Errorf("%w: port must be a canonical integer in [1..65535]", ErrInvalidConfig)
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return fmt.Errorf("%w: port must be numeric", ErrInvalidConfig)
		}
	}
	p, err := strconv.Atoi(raw)
	if err != nil || ValidatePort(p) != nil {
		return fmt.Errorf("%w: port out of range [1..65535]", ErrInvalidConfig)
	}
	return nil
}

// ValidateFQDN validates and normalizes a DNS hostname (lowercase, no trailing dot).
// It rejects empty names, raw IP addresses, non-canonical numeric/octal/hex IPv4
// obfuscations (e.g. 127.1, 0177.0.0.1, 0x7f.0.0.1), non-alphabetic/non-punycode TLDs,
// localhost, ip6-localhost, ip6-loopback, .localhost, .local, .localdomain, .internal,
// .home.arpa, .arpa, and invalid RFC 1123 labels.
func ValidateFQDN(raw string) (string, error) {
	return validateFQDNInternal(raw, false)
}

// ValidateTXTFQDN validates a DNS TXT record name (e.g. "_acme-challenge.sub.example.com"),
// allowing RFC 8552 underscore labels in non-TLD segments while enforcing all
// local-suffix, numeric-IP, and public-TLD restrictions from ValidateFQDN.
func ValidateTXTFQDN(raw string) (string, error) {
	return validateFQDNInternal(raw, true)
}

func validateFQDNInternal(raw string, allowUnderscore bool) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	name = strings.TrimSuffix(name, ".")
	if name == "" || len(name) > 253 {
		return "", fmt.Errorf("%w: invalid FQDN length", ErrInvalidConfig)
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return "", fmt.Errorf("%w: FQDN must not be a raw IP address", ErrInvalidConfig)
	}
	if isForbiddenLocalHostname(name) {
		return "", fmt.Errorf("%w: forbidden local/internal hostname %q", ErrInvalidConfig, name)
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("%w: FQDN must contain at least two labels", ErrInvalidConfig)
	}
	if err := validateFQDNLabels(labels, name, allowUnderscore); err != nil {
		return "", err
	}
	return name, nil
}

func isForbiddenLocalHostname(name string) bool {
	if name == "localhost" || name == "ip6-localhost" || name == "ip6-loopback" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".localdomain", ".internal", ".home.arpa", ".arpa"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func validateFQDNLabels(labels []string, name string, allowUnderscore bool) error {
	allNumeric := true
	for i, label := range labels {
		allowLabelUnderscore := allowUnderscore && i < len(labels)-1
		isNumeric, err := validateDNSLabel(label, name, allowLabelUnderscore)
		if err != nil {
			return err
		}
		if !isNumeric {
			allNumeric = false
		}
	}
	if allNumeric {
		return fmt.Errorf("%w: numeric IP-like hostname %q is forbidden", ErrInvalidConfig, name)
	}
	tld := labels[len(labels)-1]
	if _, err := strconv.ParseUint(tld, 0, 64); err == nil {
		return fmt.Errorf("%w: numeric TLD in %q is forbidden", ErrInvalidConfig, name)
	}
	if !isValidPublicTLD(tld) {
		return fmt.Errorf("%w: invalid top-level domain in %q", ErrInvalidConfig, name)
	}
	return nil
}

func validateDNSLabel(label, name string, allowUnderscore bool) (bool, error) {
	if len(label) == 0 || len(label) > 63 {
		return false, fmt.Errorf("%w: invalid DNS label length in %q", ErrInvalidConfig, name)
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false, fmt.Errorf("%w: DNS label must not start or end with hyphen", ErrInvalidConfig)
	}
	for i := 0; i < len(label); i++ {
		if !isValidDNSLabelChar(label[i], allowUnderscore) {
			return false, fmt.Errorf("%w: invalid character in DNS name", ErrInvalidConfig)
		}
	}
	_, err := strconv.ParseUint(label, 0, 64)
	return err == nil, nil
}

func isValidDNSLabelChar(c byte, allowUnderscore bool) bool {
	if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
		return true
	}
	return allowUnderscore && c == '_'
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

// ValidateBaseURL validates a provider API base URL fail-closed against SSRF
// and credential exfiltration.
// Unless allowLoopbackHTTP is true and the host is a loopback address (to
// support local httptest servers via WithBaseURL), the URL must use https://
// and its host must be either a valid public IP (ValidatePublicIP) or a valid
// public FQDN (ValidateFQDN). Path traversal (".."), userinfo, query, and
// fragment components are always rejected.
func ValidateBaseURL(raw string, allowLoopbackHTTP bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || hasControlChars(trimmed) {
		return "", fmt.Errorf("%w: empty or malformed base_url", ErrInvalidConfig)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid base_url", ErrInvalidConfig)
	}
	host, err := validateBaseURLComponents(u)
	if err != nil {
		return "", err
	}

	scheme := strings.ToLower(u.Scheme)
	if allowLoopbackHTTP && isLoopbackHost(host) {
		if scheme != "http" && scheme != "https" {
			return "", fmt.Errorf("%w: unsupported base_url scheme %q", ErrInvalidConfig, u.Scheme)
		}
		return strings.TrimRight(u.String(), "/"), nil
	}

	if scheme != "https" {
		return "", fmt.Errorf("%w: base_url must use https", ErrInvalidConfig)
	}
	if err := validatePublicBaseURLHost(host); err != nil {
		return "", err
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func validateBaseURLComponents(u *url.URL) (string, error) {
	if u.User != nil {
		return "", fmt.Errorf("%w: base_url must not contain userinfo", ErrInvalidConfig)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: base_url must not contain query or fragment", ErrInvalidConfig)
	}
	if hasPathTraversal(u.Path) || hasPathTraversal(u.EscapedPath()) || hasPathTraversal(u.RawPath) {
		return "", fmt.Errorf("%w: base_url path must not contain traversal segments", ErrInvalidConfig)
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("%w: base_url missing host", ErrInvalidConfig)
	}
	if portStr := u.Port(); portStr != "" {
		if err := validateStrictPort(portStr); err != nil {
			return "", fmt.Errorf("%w: invalid base_url port %q", ErrInvalidConfig, portStr)
		}
	}
	return host, nil
}

func validatePublicBaseURLHost(host string) error {
	if _, err := netip.ParseAddr(host); err == nil {
		if _, _, err := ValidatePublicIP(host); err != nil {
			return fmt.Errorf("%w: base_url host rejected: %w", ErrInvalidConfig, err)
		}
		return nil
	}
	if strings.ContainsAny(host, ":%[]") {
		return fmt.Errorf("%w: malformed base_url host", ErrInvalidConfig)
	}
	if _, err := ValidateFQDN(host); err != nil {
		return fmt.Errorf("%w: base_url host rejected: %w", ErrInvalidConfig, err)
	}
	return nil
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

// validateAPIToken checks that a secret API token is non-empty and free of
// control characters or whitespace that could cause header injection.
func validateAPIToken(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: api_token is required", ErrInvalidConfig)
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c <= 0x20 || c == 0x7f {
			return "", fmt.Errorf("%w: api_token contains forbidden whitespace or control characters", ErrInvalidConfig)
		}
	}
	return trimmed, nil
}

// validateSafePathID checks that an API resource ID placed in a URL path segment
// contains only safe characters ([A-Za-z0-9_-]) and cannot inject path segments.
func validateSafePathID(raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 128 {
		return "", fmt.Errorf("%w: invalid %s", ErrInvalidConfig, field)
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '_'
		if !ok {
			return "", fmt.Errorf("%w: %s contains disallowed character", ErrInvalidConfig, field)
		}
	}
	return trimmed, nil
}

// validateNumericID checks that an API resource ID is a positive base-10 integer.
func validateNumericID(raw, field string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 19 {
		return 0, fmt.Errorf("%w: invalid numeric %s", ErrInvalidConfig, field)
	}
	var val int64
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: %s must be a positive integer", ErrInvalidConfig, field)
		}
		digit := int64(c - '0')
		if val > (1<<63-1-digit)/10 {
			return 0, fmt.Errorf("%w: %s overflows int64", ErrInvalidConfig, field)
		}
		val = val*10 + digit
	}
	if val <= 0 {
		return 0, fmt.Errorf("%w: %s must be > 0", ErrInvalidConfig, field)
	}
	return val, nil
}

// validateAllowedConfigKeys fails closed if cfg contains unexpected keys.
func validateAllowedConfigKeys(cfg map[string]string, allowed map[string]struct{}) error {
	for k := range cfg {
		if _, ok := allowed[k]; !ok {
			return fmt.Errorf("%w: unknown config key %q", ErrInvalidConfig, k)
		}
	}
	return nil
}

// sanitizeString replaces any sensitive secrets (and URL credentials) with [REDACTED].
func sanitizeString(s string, secrets ...string) string {
	out := s
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		out = strings.ReplaceAll(out, secret, "[REDACTED]")
		escaped := url.QueryEscape(secret)
		if escaped != secret {
			out = strings.ReplaceAll(out, escaped, "[REDACTED]")
		}
	}
	out = strings.ReplaceAll(out, "\r", " ")
	out = strings.ReplaceAll(out, "\n", " ")
	return strings.TrimSpace(out)
}

// sanitizeError scrubs secret values from an error while preserving sentinel
// errors when err is nil.
func sanitizeError(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	msg := sanitizeString(err.Error(), secrets...)
	if msg == "" {
		msg = "sanitized error"
	}
	return errors.New(msg)
}

// sanitizeErrorPreservingSentinels scrubs secrets from err while preserving
// wrapped sentinel errors (ErrUnsupported, ErrInvalidConfig, ErrInvalidIP,
// ErrNotFound, context.Canceled, context.DeadlineExceeded).
func sanitizeErrorPreservingSentinels(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	raw := err.Error()
	scrubbed := sanitizeString(raw, secrets...)
	if scrubbed == "" {
		scrubbed = "sanitized error"
	}
	// If scrubbing did not change the message (no secrets and no CR/LF), keep original chain intact.
	if scrubbed == raw {
		return err
	}
	known := []error{
		ErrUnsupported,
		ErrInvalidConfig,
		ErrInvalidIP,
		ErrNotFound,
		context.Canceled,
		context.DeadlineExceeded,
	}
	var matched []error
	for _, s := range known {
		if errors.Is(err, s) {
			matched = append(matched, s)
		}
	}
	if len(matched) == 0 {
		return errors.New(scrubbed)
	}
	args := make([]any, 0, len(matched)+1)
	formatParts := make([]string, 0, len(matched)+1)
	for _, s := range matched {
		formatParts = append(formatParts, "%w")
		args = append(args, s)
	}
	formatParts = append(formatParts, "%s")
	args = append(args, scrubbed)
	return fmt.Errorf(strings.Join(formatParts, ": "), args...)
}

// decodeStrictJSON decodes a single JSON object into dst with DisallowUnknownFields
// and rejects trailing tokens. Used for internal persisted state (plan_json, rollback_json).
func decodeStrictJSON(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("strict JSON decode: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("strict JSON decode: unexpected trailing data")
	}
	return nil
}

// decodeExternalJSON decodes a bounded third-party API JSON payload into dst,
// rejecting trailing garbage while tolerating additive fields from upstream APIs.
func decodeExternalJSON(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("JSON decode: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("JSON decode: unexpected trailing data")
	}
	return nil
}

// normalizeProviderIP parses a provider-returned IP or CIDR (such as Hetzner's
// IPv6 /64 allocation string) and validates it as a public IP of expectedFamily.
// Routed IPv6 allocations with prefix length <= 64 ending in :: are normalized
// to the ::1 host address.
func normalizeProviderIP(raw, expectedFamily string) (string, error) {
	return normalizeProviderIPWithHostPolicy(raw, expectedFamily, true)
}

// normalizeProviderIPPreserveAddr parses a provider-returned IP or CIDR and
// validates it as a public IP of expectedFamily without rewriting :: to ::1.
func normalizeProviderIPPreserveAddr(raw, expectedFamily string) (string, error) {
	return normalizeProviderIPWithHostPolicy(raw, expectedFamily, false)
}

func normalizeProviderIPWithHostPolicy(raw, expectedFamily string, pickFirstHostInRoutedV6 bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: empty IP from provider", ErrInvalidIP)
	}
	if strings.Contains(trimmed, "/") {
		prefix, err := netip.ParsePrefix(trimmed)
		if err != nil {
			return "", fmt.Errorf("%w: invalid CIDR from provider", ErrInvalidIP)
		}
		addr := prefix.Addr()
		if pickFirstHostInRoutedV6 && addr.Is6() && prefix.Bits() <= 64 {
			// For routed IPv6 /64 allocations (e.g. "2001:db8::/64"), pick ::1 host address.
			b := addr.As16()
			if b[15] == 0 {
				b[15] = 1
				addr = netip.AddrFrom16(b)
			}
		}
		trimmed = addr.String()
	}
	addr, err := ValidatePublicIPFamily(trimmed, expectedFamily)
	if err != nil {
		return "", err
	}
	return addr.String(), nil
}

const maxCloudServerFieldLen = 256

func sanitizeCloudField(field, raw string, maxLen int, secrets ...string) (string, error) {
	cleaned := strings.TrimSpace(sanitizeString(raw, secrets...))
	if hasControlChars(cleaned) {
		return "", fmt.Errorf("%w: cloud server %s contains control characters", ErrInvalidConfig, field)
	}
	if maxLen > 0 && len(cleaned) > maxLen {
		return "", fmt.Errorf("%w: cloud server %s exceeds max length %d", ErrInvalidConfig, field, maxLen)
	}
	return cleaned, nil
}

// validateCloudServer sanitizes discovered VM fields and fail-closed validates
// any non-empty public IPv4/IPv6 addresses returned by an external provider.
func validateCloudServer(srv *CloudServer, secrets ...string) error {
	if srv == nil {
		return fmt.Errorf("%w: cloud server is nil", ErrInvalidConfig)
	}
	fields := []struct {
		name   string
		ptr    *string
		maxLen int
	}{
		{"id", &srv.ID, 128},
		{"name", &srv.Name, maxCloudServerFieldLen},
		{"status", &srv.Status, 64},
		{"datacenter", &srv.Datacenter, maxCloudServerFieldLen},
		{"location", &srv.Location, maxCloudServerFieldLen},
		{"server_type", &srv.ServerType, maxCloudServerFieldLen},
		{"primary_ipv4_id", &srv.PrimaryIPv4ID, 128},
		{"primary_ipv6_id", &srv.PrimaryIPv6ID, 128},
	}
	for _, f := range fields {
		cleaned, err := sanitizeCloudField(f.name, *f.ptr, f.maxLen, secrets...)
		if err != nil {
			return err
		}
		*f.ptr = cleaned
	}
	if srv.ID == "" {
		return fmt.Errorf("%w: cloud server id is required", ErrInvalidConfig)
	}
	if srv.Name == "" {
		srv.Name = srv.ID
	}
	srv.Status = strings.ToLower(srv.Status)
	if srv.Status == "" {
		srv.Status = "unknown"
	}

	ipChecks := []struct {
		ptr    *string
		family string
	}{
		{&srv.PublicIPv4, FamilyIPv4},
		{&srv.PublicIPv6, FamilyIPv6},
	}
	for _, chk := range ipChecks {
		raw := strings.TrimSpace(*chk.ptr)
		if raw == "" {
			*chk.ptr = ""
			continue
		}
		norm, err := normalizeProviderIP(raw, chk.family)
		if err != nil {
			return fmt.Errorf("cloud server %q invalid public_%s: %w", srv.ID, chk.family, err)
		}
		*chk.ptr = norm
	}
	return nil
}

// joinIPPort formats host:port with IPv6 bracketing.
func joinIPPort(ip string, port int) string {
	return net.JoinHostPort(ip, fmt.Sprintf("%d", port))
}
