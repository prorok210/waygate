package notify

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	redactedToken     = "[REDACTED]"
	maxSanitizedRunes = 256
)

var botPathRegex = regexp.MustCompile(`/bot[^/\s"'<>]+`)

var forbiddenPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this network"
	netip.MustParsePrefix("10.0.0.0/8"),      // RFC 1918
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT (RFC 6598)
	netip.MustParsePrefix("127.0.0.0/8"),     // IPv4 loopback
	netip.MustParsePrefix("169.254.0.0/16"),  // IPv4 link-local / cloud metadata
	netip.MustParsePrefix("172.16.0.0/12"),   // RFC 1918
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.88.99.0/24"),  // Deprecated 6to4 relay anycast (RFC 7526)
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
	netip.MustParsePrefix("fec0::/10"),       // Deprecated IPv6 site-local (RFC 3879)
	netip.MustParsePrefix("ff00::/8"),        // IPv6 multicast
}

func validateBotToken(token string) error {
	if token == "" {
		return errors.New("telegram bot token is required")
	}
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if ch <= 0x20 || ch >= 0x7f {
			return errors.New("telegram bot token contains invalid whitespace or control character")
		}
		switch ch {
		case '/', '\\', '?', '#', '@', '%', '&', '"', '\'':
			return errors.New("telegram bot token contains disallowed URL character")
		}
	}
	return nil
}

// validateBaseURL validates the Telegram API base URL fail-closed against SSRF
// and bot-token exfiltration. Unless allowLoopbackHTTP is true and the host is
// a loopback address (for local tests), the URL must use https:// and target a
// valid public IP or public RFC 1123 FQDN (rejecting loopback, private, metadata,
// reserved IP ranges, non-canonical numeric IPv4 obfuscations, and internal suffixes).
func validateBaseURL(raw string, allowLoopbackHTTP bool) (string, bool, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || hasControlChars(raw) || len(raw) > 2048 {
		return "", false, errors.New("invalid telegram base URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false, errors.New("invalid telegram base URL")
	}
	if u.User != nil {
		return "", false, errors.New("telegram base URL must not contain userinfo")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", false, errors.New("telegram base URL must not contain query or fragment")
	}
	if hasPathTraversal(u.Path) || hasPathTraversal(u.EscapedPath()) || hasPathTraversal(u.RawPath) {
		return "", false, errors.New("telegram base URL path must not contain traversal segments")
	}
	host := u.Hostname()
	if host == "" {
		return "", false, errors.New("telegram base URL must include a host")
	}
	if portStr := u.Port(); portStr != "" {
		if _, err := parseStrictPort(portStr); err != nil {
			return "", false, errors.New("telegram base URL port must be 1..65535")
		}
	}

	scheme := strings.ToLower(u.Scheme)
	if allowLoopbackHTTP && isLoopbackHost(host) {
		if scheme != "http" && scheme != "https" {
			return "", false, fmt.Errorf("unsupported telegram base URL scheme %q", u.Scheme)
		}
		return strings.TrimRight(u.String(), "/"), true, nil
	}

	if scheme != "https" {
		if scheme == "http" {
			return "", false, errors.New("telegram base URL requires https (loopback http requires AllowLoopbackHTTP)")
		}
		return "", false, fmt.Errorf("unsupported telegram base URL scheme %q", u.Scheme)
	}

	if addr, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !isAllowedPublicIP(addr) {
			return "", false, errors.New("telegram base URL target IP is private, loopback, or reserved")
		}
	} else {
		if strings.ContainsAny(host, ":%[]") {
			return "", false, errors.New("malformed telegram base URL host")
		}
		lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
		if err := validatePublicFQDN(lowerHost); err != nil {
			return "", false, fmt.Errorf("telegram base URL host rejected: %w", err)
		}
	}

	cleaned := strings.TrimRight(u.String(), "/")
	return cleaned, false, nil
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
	if lowerHost == "localhost" ||
		lowerHost == "ip6-localhost" ||
		lowerHost == "ip6-loopback" ||
		strings.HasSuffix(lowerHost, ".localhost") ||
		strings.HasSuffix(lowerHost, ".local") ||
		strings.HasSuffix(lowerHost, ".localdomain") ||
		strings.HasSuffix(lowerHost, ".internal") ||
		strings.HasSuffix(lowerHost, ".home.arpa") ||
		strings.HasSuffix(lowerHost, ".arpa") {
		return errors.New("local or internal hostnames are forbidden")
	}
	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return errors.New("single-label hostnames are forbidden")
	}
	allNumeric := true
	for _, lbl := range labels {
		if len(lbl) == 0 || len(lbl) > 63 {
			return errors.New("invalid RFC 1123 hostname label length")
		}
		if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
			return errors.New("hostname label must not start or end with '-'")
		}
		for i := 0; i < len(lbl); i++ {
			c := lbl[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return errors.New("hostname label contains invalid characters")
			}
		}
		if _, err := strconv.ParseUint(lbl, 0, 64); err != nil {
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

func parseStrictPort(raw string) (int, error) {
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
	return n, nil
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

// sanitizeString strips any representation of token and /bot<secret> URL paths from s,
// removes ASCII control characters and Unicode line separators (collapsing spaces), and
// caps the result to 256 runes.
func sanitizeString(s, token string) string {
	if s == "" {
		return ""
	}
	if token != "" {
		s = strings.ReplaceAll(s, token, redactedToken)
		if pe := url.PathEscape(token); pe != "" && pe != token {
			s = strings.ReplaceAll(s, pe, redactedToken)
		}
		if qe := url.QueryEscape(token); qe != "" && qe != token {
			s = strings.ReplaceAll(s, qe, redactedToken)
		}
	}
	s = botPathRegex.ReplaceAllString(s, "/bot"+redactedToken)

	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' {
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
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(cleaned) > maxSanitizedRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxSanitizedRunes]))
	}
	return cleaned
}

// sanitizeError converts err into a fresh error guaranteed not to contain the bot token
// or wrap a *url.Error holding the full secret-bearing URL.
func sanitizeError(op string, err error, token string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("telegram %s: %w", op, context.Canceled)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("telegram %s: %w", op, context.DeadlineExceeded)
	}

	var msg string
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		msg = sanitizeString(urlErr.Err.Error(), token)
	} else {
		msg = sanitizeString(err.Error(), token)
	}
	if msg == "" {
		msg = "request failed"
	}
	return fmt.Errorf("telegram %s: %s", op, msg)
}
