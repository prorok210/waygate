package redact

import (
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
)

var (
	// Proxy & secret URI schemes masked in full.
	reProxyURI = regexp.MustCompile(`(?i)\b(?:vless|vmess|trojan|ssr|ss|hysteria2|hy2|tuic|anytls|wireguard|wg|socks5h|socks5|socks|otpauth)://[^\s"'<>()\[\]{},;\\]*`)

	// PEM blocks (closed or truncated to end of string).
	rePEMBlock = regexp.MustCompile(`(?is)-----BEGIN\s+[A-Z0-9 _-]+-----(?:[\s\S]*?-----END\s+[A-Z0-9 _-]+-----|[\s\S]*)`)

	// Telegram bot token embedded in Bot API URL path.
	reTelegramBotToken = regexp.MustCompile(`(?i)/bot[0-9]{4,}:[A-Za-z0-9_-]{8,}`)

	// Waygate join token.
	reJoinToken = regexp.MustCompile(`\bwgj_[A-Za-z0-9_-]{8,}`)

	// Waygate personal access token (scoped API token).
	reAPIToken = regexp.MustCompile(`\bwg_pat_[A-Za-z0-9_-]{8,}`)

	// Waygate subscription bearer token embedded in /sub/<token> path.
	reSubTokenPath = regexp.MustCompile(`(/sub/)[A-Za-z0-9_-]{16,128}`)

	customSubPrefixMatcher atomic.Pointer[subPrefixMatcher]

	// Versioned encrypted envelopes (v2:<kid>:<b64> and v1:<b64>).
	// Requires >= 8 base64/base64url characters immediately after colon so prose like "v1: ready" is never redacted.
	reEncryptedV2 = regexp.MustCompile(`(^|[\s="'(,;\[])v2:[A-Za-z0-9._-]{1,32}:[A-Za-z0-9+/=_-]{8,}`)
	reEncryptedV1 = regexp.MustCompile(`(^|[\s="'(,;\[])v1:[A-Za-z0-9+/=_-]{8,}`)

	// Argon2 hashes (m=...,t=...,p=... contains commas).
	reArgon2Hash = regexp.MustCompile(`(?i)\$argon2(?:id|i|d)\$[^\s"';}\])]+`)

	// Auth schemes: Bearer <token>, Basic <token>.
	reAuthScheme = regexp.MustCompile(`(?i)\b(Bearer|Basic)([ \t]+)(\[redacted\]|\[REDACTED\]|[^\s"',;}\]\r\n]+)`)

	// Cookie / Set-Cookie HTTP headers.
	reCookieHeader = regexp.MustCompile(`(?im)((?:^|[\r\n,;])[ \t]*(?:Set-Cookie|Cookie):[ \t]*)([^\r\n]+)`)

	// Waygate secret HTTP headers (webhook bearer token and CSRF token).
	reWaygateSecretHeader = regexp.MustCompile(`(?im)((?:^|[\r\n,;\[{\s"'(])(?:X-Waygate-Webhook-Token|X-Waygate-CSRF)[ \t]*:[ \t]*)(\[redacted\]|\[REDACTED\]|\[[^\r\n\]]*\]|[^\s,;}\]"']+)`)

	// URL-encoded Authorization or Waygate secret headers (e.g. Authorization%3A%20my-secret).
	reEncodedAuthHeader = regexp.MustCompile(`(?i)(?:(?:proxy-|x-)?authorization|x-waygate-webhook-token|x-waygate-csrf)%3a(?:%20|\+|[ \t])*([^\s"'&,;}\]]+)`)

	// JSON secret key/value fields.
	reJSONSecretField = regexp.MustCompile(`(?i)("(?:privateKey|private_key|secretKey|secret_key|presharedKey|preshared_key|password|passwd|pass|token|secret|authorization|api_key|apikey|access_key|accesskey|seed|totp|waygate_session|waygate_csrf|x-waygate-webhook-token|x-waygate-csrf)"\s*:\s*)(?:"(?:\\.|[^"\\])*"|[^,\s}\]]+)`)

	// Key=value secret query parameters and assignments (including URL-encoded '=' as %3D).
	reKVSecret = regexp.MustCompile(`(?i)\b(api_key|apikey|access_key|accesskey|secret_key|secretkey|private_key|privatekey|preshared_key|presharedkey|password|passwd|secret|token|auth|totp|seed|waygate_session|waygate_csrf)(?:[ \t]*=[ \t]*|%3d)(\[redacted\]|\[REDACTED\]|[^\s&"',;}\]\r\n]+)`)

	// Explicit "private key <material>" phrase.
	rePrivateKeyPhrase = regexp.MustCompile(`(?i)\b(private[ _-]?key|preshared[ _-]?key)\b([ \t]*[:=]?[ \t]*)([^\r\n,;"'\}]*)`)
)

var httpAuthSchemes = []string{
	"bearer",
	"basic",
	"digest",
	"apikey",
	"api-key",
	"aws4-hmac-sha256",
	"ntlm",
	"negotiate",
	"oauth",
	"hawk",
	"hoba",
	"scram-sha-256",
	"vapid",
}

type subPrefixMatcher struct {
	prefix string
	re     *regexp.Regexp
}

// SetSubPrefix dynamically registers a custom subscription URL prefix so tokens embedded
// in "/<prefix>/<token>" paths are redacted alongside the default "/sub/" prefix.
// It is safe for concurrent use and performs zero allocations when unchanged.
func SetSubPrefix(prefix string) {
	norm := strings.Trim(strings.TrimSpace(prefix), "/")
	if norm == "" || strings.EqualFold(norm, "sub") {
		if customSubPrefixMatcher.Load() != nil {
			customSubPrefixMatcher.Store(nil)
		}
		return
	}
	if cur := customSubPrefixMatcher.Load(); cur != nil && cur.prefix == norm {
		return
	}
	re, err := regexp.Compile(`(?i)(/` + regexp.QuoteMeta(norm) + `/)[A-Za-z0-9_-]{16,128}`)
	if err != nil {
		return
	}
	customSubPrefixMatcher.Store(&subPrefixMatcher{prefix: norm, re: re})
}

// CurrentSubPrefix returns the currently registered custom subscription prefix, if any.
func CurrentSubPrefix() string {
	if cur := customSubPrefixMatcher.Load(); cur != nil {
		return cur.prefix
	}
	return ""
}

func applySurgicalMasks(raw, marker string) string {
	out := raw
	out = rePEMBlock.ReplaceAllString(out, marker)
	out = maskJSONClientsArray(out, marker)
	out = reJSONSecretField.ReplaceAllString(out, `$1"`+marker+`"`)
	out = reProxyURI.ReplaceAllString(out, marker)
	out = maskAllURLUserinfo(out, marker)
	out = reTelegramBotToken.ReplaceAllString(out, "/bot"+marker)
	out = reJoinToken.ReplaceAllString(out, marker)
	out = reAPIToken.ReplaceAllString(out, marker)
	out = reSubTokenPath.ReplaceAllString(out, "${1}"+marker)
	if m := customSubPrefixMatcher.Load(); m != nil {
		out = m.re.ReplaceAllString(out, "${1}"+marker)
	}
	out = reEncryptedV2.ReplaceAllString(out, "${1}"+marker)
	out = reEncryptedV1.ReplaceAllString(out, "${1}"+marker)
	out = reArgon2Hash.ReplaceAllString(out, marker)
	out = reEncodedAuthHeader.ReplaceAllString(out, "Authorization: "+marker)
	out = maskAuthorizationHeaders(out, marker)
	out = reWaygateSecretHeader.ReplaceAllString(out, "${1}"+marker)
	out = reCookieHeader.ReplaceAllString(out, "${1}"+marker)
	out = reAuthScheme.ReplaceAllString(out, "${1}${2}"+marker)
	out = reKVSecret.ReplaceAllString(out, "${1}="+marker)
	out = maskPrivateKeyPhrases(out, marker)
	out = collapseStandaloneMasked(out, marker)
	return out
}

func maskPrivateKeyPhrases(s, marker string) string {
	return rePrivateKeyPhrase.ReplaceAllStringFunc(s, func(match string) string {
		if strings.Contains(match, marker) {
			return match
		}
		// Keep JSON key names already masked by reJSONSecretField (e.g. "privateKey":"[redacted]").
		if strings.Contains(s, `"`+match+`"`) {
			return match
		}
		return marker
	})
}

func maskJSONClientsArray(s, marker string) string {
	const needle = `"clients":`
	lower := strings.ToLower(s)
	offset := 0
	var b strings.Builder
	for {
		rel := strings.Index(lower[offset:], needle)
		if rel < 0 {
			if offset == 0 {
				return s
			}
			b.WriteString(s[offset:])
			return b.String()
		}
		idx := offset + rel
		valStart := idx + len(needle)
		for valStart < len(s) && (s[valStart] == ' ' || s[valStart] == '\t' || s[valStart] == '\r' || s[valStart] == '\n') {
			valStart++
		}
		if valStart >= len(s) || s[valStart] != '[' {
			b.WriteString(s[offset : idx+len(needle)])
			offset = idx + len(needle)
			continue
		}
		end := findBalancedBracketEnd(s, valStart)
		b.WriteString(s[offset:valStart])
		b.WriteString(`"` + marker + `"`)
		offset = end
	}
}

func findBalancedBracketEnd(s string, openIdx int) int {
	depth := 0
	inStr := false
	escaped := false
	for i := openIdx; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inStr {
			switch c {
			case '\\':
				escaped = true
			case '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

func maskAuthorizationHeaders(s, marker string) string {
	const needle = "authorization:"
	lower := strings.ToLower(s)
	offset := 0
	var b strings.Builder
	changed := false
	for {
		rel := strings.Index(lower[offset:], needle)
		if rel < 0 {
			if !changed {
				return s
			}
			b.WriteString(s[offset:])
			return b.String()
		}
		idx := offset + rel
		afterColon := idx + len(needle)
		if !isAuthorizationHeaderMatch(lower, idx, afterColon) {
			b.WriteString(s[offset:afterColon])
			offset = afterColon
			continue
		}
		changed = true
		valEnd := findAuthHeaderValueEnd(s, afterColon)
		b.WriteString(s[offset:afterColon])
		if afterColon < len(s) && s[afterColon] == '[' {
			b.WriteString("[" + marker + "]")
		} else {
			b.WriteString(" " + marker)
		}
		offset = valEnd
	}
}

func findAuthHeaderValueEnd(s string, afterColon int) int {
	if afterColon < len(s) && s[afterColon] == '[' {
		// Go map[Authorization:[secret]] syntax.
		if end := strings.IndexByte(s[afterColon:], ']'); end >= 0 {
			return afterColon + end + 1
		}
		return len(s)
	}
	bracketDepth := 0
	for i := afterColon; i < len(s); i++ {
		c := s[i]
		switch c {
		case '[':
			bracketDepth++
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
				continue
			}
			return i
		case '\r', '\n', ';', ',', '}':
			return i
		}
	}
	return len(s)
}

func maskAllURLUserinfo(s, marker string) string {
	offset := 0
	var b strings.Builder
	changed := false
	for {
		rel := strings.Index(s[offset:], "://")
		if rel < 0 {
			if !changed {
				return s
			}
			b.WriteString(s[offset:])
			return b.String()
		}
		authStart := offset + rel + 3
		authEnd := findURLAuthorityEnd(s[authStart:])
		authority := s[authStart : authStart+authEnd]

		atIdx := strings.LastIndexByte(authority, '@')
		encodedAtIdx := lastIndexEncodedAt(authority)
		switch {
		case atIdx > 0:
			changed = true
			b.WriteString(s[offset:authStart])
			b.WriteString(marker)
			b.WriteString(authority[atIdx:])
			offset = authStart + authEnd
		case encodedAtIdx > 0:
			changed = true
			b.WriteString(s[offset:authStart])
			b.WriteString(marker)
			b.WriteByte('@')
			b.WriteString(authority[encodedAtIdx+3:])
			offset = authStart + authEnd
		default:
			b.WriteString(s[offset:authStart])
			offset = authStart
		}
	}
}

func lastIndexEncodedAt(s string) int {
	lower := strings.ToLower(s)
	return strings.LastIndex(lower, "%40")
}

func collapseStandaloneMasked(s, marker string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == marker {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	lowerMarker := strings.ToLower(marker)
	// Collapse a standalone credentialed URL (single token with no surrounding context)
	// to marker, while preserving host/path in mixed diagnostic messages.
	if !strings.ContainsAny(trimmed, " \t\r\n") && strings.Contains(lower, "://"+lowerMarker+"@") {
		return marker
	}
	standalonePatterns := []string{
		"bearer " + lowerMarker,
		"basic " + lowerMarker,
		"authorization: " + lowerMarker,
		"proxy-authorization: " + lowerMarker,
		"x-authorization: " + lowerMarker,
		"cookie: " + lowerMarker,
		"set-cookie: " + lowerMarker,
		"api_key=" + lowerMarker,
		"apikey=" + lowerMarker,
		"access_key=" + lowerMarker,
		"accesskey=" + lowerMarker,
		"privatekey=" + lowerMarker,
		"private_key=" + lowerMarker,
		"presharedkey=" + lowerMarker,
		"preshared_key=" + lowerMarker,
		"password=" + lowerMarker,
		"secret=" + lowerMarker,
		"token=" + lowerMarker,
		"waygate_session=" + lowerMarker,
		"waygate_csrf=" + lowerMarker,
		"x-waygate-webhook-token: " + lowerMarker,
		"x-waygate-csrf: " + lowerMarker,
	}
	for _, pat := range standalonePatterns {
		if lower == pat {
			return marker
		}
	}
	return s
}

var secretRawRegexps = []*regexp.Regexp{
	rePEMBlock,
	reProxyURI,
	reTelegramBotToken,
	reJoinToken,
	reAPIToken,
	reSubTokenPath,
	reEncryptedV2,
	reEncryptedV1,
	reArgon2Hash,
	reAuthScheme,
	reWaygateSecretHeader,
	reKVSecret,
	reJSONSecretField,
	reEncodedAuthHeader,
}

func matchesSecretRaw(val string) bool {
	if containsStackTrace(val) {
		return true
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return false
	}
	for _, re := range secretRawRegexps {
		if re.MatchString(trimmed) {
			return true
		}
	}
	if m := customSubPrefixMatcher.Load(); m != nil && m.re.MatchString(trimmed) {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, sub := range []string{"-----begin ", "-----end ", "private key", "private_key", "privatekey", "presharedkey", "preshared_key", "cookie:", "set-cookie:", `"clients":`} {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return containsAuthorizationHeader(lower) || ContainsURLUserinfo(lower)
}

// ContainsAuthorizationHeader reports whether s contains an HTTP Authorization header
// (for example "Authorization: Bearer ...", "Authorization: <secret>", or "Proxy-Authorization: ...")
// while avoiding false positives on prose phrases like "acme wait dns-01 authorization: ...".
func ContainsAuthorizationHeader(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	if lower == "" {
		return false
	}
	if containsAuthorizationHeader(lower) {
		return true
	}
	if unescaped, err := url.QueryUnescape(lower); err == nil && unescaped != lower {
		return containsAuthorizationHeader(unescaped)
	}
	return false
}

func containsAuthorizationHeader(lower string) bool {
	const needle = "authorization:"
	offset := 0
	for {
		rel := strings.Index(lower[offset:], needle)
		if rel < 0 {
			return false
		}
		idx := offset + rel
		if isAuthorizationHeaderMatch(lower, idx, idx+len(needle)) {
			return true
		}
		offset = idx + len(needle)
	}
}

func isAuthorizationHeaderMatch(lower string, start, afterColon int) bool {
	if isAuthHeaderPrefixBoundary(lower, start) {
		return true
	}
	if hasAuthSchemePrefix(lower[afterColon:]) {
		return true
	}
	return precededByHeaderWord(lower[:start])
}

func isAuthHeaderPrefixBoundary(lower string, start int) bool {
	if start == 0 {
		return true
	}
	if lower[start-1] == '-' {
		return true
	}
	i := start - 1
	for i >= 0 && (lower[i] == ' ' || lower[i] == '\t') {
		i--
	}
	if i < 0 {
		return true
	}
	switch lower[i] {
	case '\n', '\r', ':', ';', ',', '[', ']', '{', '(', '"', '\'', '=', '<', '|':
		return true
	default:
		return false
	}
}

func precededByHeaderWord(prefix string) bool {
	trimmed := strings.TrimRight(prefix, " \t")
	if trimmed == "" || len(trimmed) == len(prefix) {
		return false
	}
	wordStart := len(trimmed)
	for wordStart > 0 && isASCIIWordByte(trimmed[wordStart-1]) {
		wordStart--
	}
	word := trimmed[wordStart:]
	return word == "header" || word == "headers"
}

func isASCIIWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func hasAuthSchemePrefix(afterColon string) bool {
	rest := strings.TrimLeft(afterColon, " \t")
	if rest == "" {
		return false
	}
	for _, scheme := range httpAuthSchemes {
		if strings.HasPrefix(rest, scheme) && len(rest) > len(scheme) &&
			(rest[len(scheme)] == ' ' || rest[len(scheme)] == '\t') {
			return true
		}
	}
	return false
}

// ContainsURLUserinfo reports whether s contains a URL whose authority component
// includes embedded userinfo (e.g. "https://user@host" or "https://user:pass@host"),
// without matching unrelated email addresses elsewhere in the string.
func ContainsURLUserinfo(s string) bool {
	rest := s
	for {
		idx := strings.Index(rest, "://")
		if idx < 0 {
			return false
		}
		after := rest[idx+3:]
		if authorityHasUserinfo(after) {
			return true
		}
		rest = after
	}
}

func authorityHasUserinfo(afterScheme string) bool {
	end := findURLAuthorityEnd(afterScheme)
	authority := afterScheme[:end]
	return strings.LastIndexByte(authority, '@') > 0 || lastIndexEncodedAt(authority) > 0
}

func findURLAuthorityEnd(afterScheme string) int {
	inBrackets := false
	for i := 0; i < len(afterScheme); i++ {
		c := afterScheme[i]
		if c == '[' {
			inBrackets = true
			continue
		}
		if c == ']' {
			if inBrackets {
				inBrackets = false
				continue
			}
			return i
		}
		if isURLAuthorityTerminator(c) {
			return i
		}
	}
	return len(afterScheme)
}

func isURLAuthorityTerminator(c byte) bool {
	if c <= 0x20 || c == 0x7f {
		return true
	}
	switch c {
	case '/', '?', '#', '"', '\'', '<', '>', '(', ')', '{', '}', ',', ';', '\\':
		return true
	default:
		return false
	}
}
