package redact

import (
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Placeholder is the canonical redaction marker for Secret types and audit logs.
	Placeholder = "[REDACTED]"

	// DiagnosticPlaceholder is the canonical inline redaction marker for error/SSE diagnostics.
	DiagnosticPlaceholder = "[redacted]"

	// DefaultMaxRunes bounds sanitized strings when callers do not pass an explicit cap.
	DefaultMaxRunes = 256
)

// Secret wraps sensitive string values so fmt, JSON, text, and slog serializers
// never accidentally emit the underlying plaintext.
type Secret string

// String implements fmt.Stringer with guaranteed redaction.
func (Secret) String() string { return Placeholder }

// GoString implements fmt.GoStringer with guaranteed redaction.
func (Secret) GoString() string { return Placeholder }

// MarshalJSON implements json.Marshaler with guaranteed redaction.
func (Secret) MarshalJSON() ([]byte, error) {
	return json.Marshal(Placeholder)
}

// MarshalText implements encoding.TextMarshaler with guaranteed redaction.
func (Secret) MarshalText() ([]byte, error) {
	return []byte(Placeholder), nil
}

// LogValue implements slog.LogValuer with guaranteed redaction.
func (Secret) LogValue() slog.Value {
	return slog.StringValue(Placeholder)
}

// Unwrap returns the underlying plaintext value explicitly.
func (s Secret) Unwrap() string { return string(s) }

// IsEmpty reports whether the wrapped secret is empty.
func (s Secret) IsEmpty() bool { return len(s) == 0 }

var keyNormalizer = strings.NewReplacer("_", "", "-", "", ".", "")

var sensitiveKeyFragments = []string{
	"password",
	"passwd",
	"passphrase",
	"secret",
	"token",
	"privatekey",
	"privkey",
	"preshared",
	"recovery",
	"totp",
	"otp",
	"cookie",
	"authorization",
	"apikey",
	"accesskey",
	"secretkey",
	"configenc",
	"passwordhash",
	"tokenhash",
	"seed",
	"credential",
	"bearer",
	"rawconfig",
	"rawinput",
	"vlessuuid",
	"subtoken",
	"csrf",
}

// safeMetadataSuffixes identify keys that represent non-secret telemetry
// (booleans, counters, timestamps, or status flags) rather than secret material.
var safeMetadataSuffixes = []string{
	"_configured",
	"_enabled",
	"_disabled",
	"_count",
	"_issued",
	"_len",
	"_length",
	"_ttl",
	"_minutes",
	"_seconds",
	"_hours",
	"_days",
	"_at",
	"_present",
	"_set",
	"_changed",
	"_rotated",
	"_required",
	"_verified",
	"_used",
	"_remaining",
	"_revoked",
	"_status",
	"_mode",
}

// IsSensitiveKey reports whether key matches a known secret-bearing key pattern.
func IsSensitiveKey(key string) bool {
	norm := keyNormalizer.Replace(strings.ToLower(strings.TrimSpace(key)))
	if norm == "" {
		return false
	}
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(norm, frag) {
			return true
		}
	}
	return false
}

// IsForbiddenMetaKey reports whether key is forbidden in plaintext provider metadata maps.
func IsForbiddenMetaKey(key string) bool {
	return IsSensitiveKey(key)
}

// IsSafeMetadataKey reports whether key explicitly names a non-secret status flag or counter.
func IsSafeMetadataKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	for _, sfx := range safeMetadataSuffixes {
		if strings.HasSuffix(lower, sfx) {
			return true
		}
	}
	return strings.HasPrefix(lower, "has_") || strings.HasPrefix(lower, "is_")
}

// ShouldRedactKeyValue determines whether an audit metadata key/value pair must be
// replaced with Placeholder. Booleans and numeric counters on safe metadata keys
// (e.g. bot_token_configured: true, recovery_codes_issued: 8) are preserved so
// audit trails keep diagnostic fidelity without leaking secret values.
func ShouldRedactKeyValue(key string, val any) bool {
	if !IsSensitiveKey(key) {
		return false
	}
	switch val.(type) {
	case bool:
		// A boolean flag conveys presence/state only, never secret material.
		return false
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		// Preserve numeric counters/TTL metadata (e.g. recovery_codes_issued, token_ttl_minutes),
		// while still redacting raw numeric codes (e.g. totp_code, otp).
		return !IsSafeMetadataKey(key)
	default:
		return true
	}
}

// ContainsSecret reports whether val looks like or embeds secret material
// (PEM blocks, tokens, credentials, proxy URIs, URL userinfo, or auth headers),
// checking both raw and URL-unescaped representations.
func ContainsSecret(val string) bool {
	if matchesSecretRaw(val) {
		return true
	}
	if unescaped, err := url.QueryUnescape(val); err == nil && unescaped != val && matchesSecretRaw(unescaped) {
		return true
	}
	if unescaped, err := url.PathUnescape(val); err == nil && unescaped != val && matchesSecretRaw(unescaped) {
		return true
	}
	return false
}

// MaskDiagnostic surgically masks embedded secrets in error/log/SSE text using
// DiagnosticPlaceholder while preserving non-secret diagnostic stages, HTTP status
// codes, endpoints, and hostnames. Stack traces are redacted in full.
func MaskDiagnostic(raw string, maxRunes int) string {
	return maskText(raw, maxRunes, DiagnosticPlaceholder)
}

// MaskAuditString surgically masks embedded secrets in audit string values using
// Placeholder. Standalone secrets become Placeholder; mixed diagnostics keep context
// while stripping control characters cleanly.
func MaskAuditString(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = DefaultMaxRunes
	}
	if containsStackTrace(trimmed) {
		return Placeholder
	}
	// If the string contains no secret material at all, preserve historical
	// audit scalar behavior (strip control chars without injecting spaces).
	if !ContainsSecret(trimmed) {
		return stripControlRunes(trimmed, maxRunes)
	}
	return maskText(trimmed, maxRunes, Placeholder)
}

func stripControlRunes(raw string, maxRunes int) string {
	var b strings.Builder
	b.Grow(len(raw))
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		if count >= maxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

func maskText(raw string, maxRunes int, marker string) string {
	if raw == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = DefaultMaxRunes
	}
	if containsStackTrace(raw) {
		return marker
	}

	masked := applySurgicalMasks(raw, marker)
	cleaned := collapseWhitespaceAndControl(masked)
	if cleaned == "" {
		return ""
	}
	// Second pass catches markers that became contiguous only after control-char
	// collapsing (for example "Bearer\nsplit-secret").
	cleaned = applySurgicalMasks(cleaned, marker)
	cleaned = collapseWhitespaceAndControl(cleaned)
	if cleaned == "" {
		return ""
	}
	return truncateRunesSafe(cleaned, maxRunes, marker)
}

func containsStackTrace(s string) bool {
	return strings.Contains(s, "goroutine ") || strings.Contains(s, "\n\t/")
}

func collapseWhitespaceAndControl(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) {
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
	return strings.TrimSpace(b.String())
}

func truncateRunesSafe(s string, maxRunes int, marker string) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	cut := strings.TrimSpace(string(runes[:maxRunes]))
	// Avoid slicing halfway through a redaction marker.
	if openIdx := strings.LastIndexByte(cut, '['); openIdx >= 0 && strings.LastIndexByte(cut, ']') < openIdx {
		prefix := strings.TrimSpace(cut[:openIdx])
		if prefix != "" && utf8.RuneCountInString(prefix)+1+utf8.RuneCountInString(marker) <= maxRunes {
			return prefix + " " + marker
		}
		if prefix != "" {
			return prefix
		}
		return marker
	}
	return cut
}
