package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/store"
)

const (
	redactedPlaceholder = "[REDACTED]"
	maxAuditStringRunes = 256
	maxAuditDepth       = 6
)

var sensitiveKeyFragments = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"private_key",
	"privkey",
	"preshared",
	"recovery",
	"totp",
	"otp",
	"cookie",
	"authorization",
	"api_key",
	"apikey",
	"config_enc",
	"password_hash",
	"token_hash",
	"seed",
	"credential",
	"bearer",
	"raw_config",
	"raw_input",
	"vless_uuid",
	"sub_token",
	"csrf",
}

var sensitiveValuePrefixes = []string{
	"$argon2id$",
	"$argon2i$",
	"v1:",
	"otpauth://",
	"vless://",
	"vmess://",
	"trojan://",
	"ss://",
	"socks://",
	"socks5://",
	"socks5h://",
	"bearer ",
}

var sensitiveValueSubstrings = []string{
	"privatekey",
	"presharedkey",
	"-----begin ",
	"password=",
	"secret=",
	"token=",
}

// AuditStore is the minimal persistence interface required by AuditLogger.
type AuditStore interface {
	AppendAuditLog(ctx context.Context, entry *store.AuditLog) error
}

// AuditLogger writes immutable audit entries to PostgreSQL with strict secret redaction.
// It also implements upstream.AuditRecorder via RecordAudit.
type AuditLogger struct {
	store AuditStore
	now   func() time.Time
}

// NewAuditLogger constructs an AuditLogger backed by s.
func NewAuditLogger(s AuditStore, nowFn func() time.Time) *AuditLogger {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &AuditLogger{store: s, now: nowFn}
}

// Record sanitizes and persists an audit log entry.
func (l *AuditLogger) Record(ctx context.Context, actor, action, targetKind, targetID string, meta map[string]any) error {
	if l == nil || l.store == nil {
		return nil
	}

	cleanActor := sanitizeAuditScalar(actor)
	if cleanActor == "" {
		cleanActor = "system"
	}
	cleanAction := sanitizeAuditScalar(action)
	if cleanAction == "" {
		return fmt.Errorf("auth: audit action is required")
	}

	sanitizedMeta := SanitizeAuditMeta(meta)
	metaJSON := "{}"
	if len(sanitizedMeta) > 0 {
		raw, err := json.Marshal(sanitizedMeta)
		if err != nil {
			return fmt.Errorf("auth: marshal audit meta: %w", err)
		}
		metaJSON = string(raw)
	}

	entry := &store.AuditLog{
		Actor:      cleanActor,
		Action:     cleanAction,
		TargetKind: sanitizeAuditScalar(targetKind),
		TargetID:   sanitizeAuditScalar(targetID),
		MetaJSON:   metaJSON,
		CreatedAt:  l.now().UTC(),
	}
	return l.store.AppendAuditLog(ctx, entry)
}

// RecordAudit satisfies upstream.AuditRecorder and ipmgmt audit interfaces.
func (l *AuditLogger) RecordAudit(ctx context.Context, actor, action, targetKind, targetID string, meta map[string]any) error {
	return l.Record(ctx, actor, action, targetKind, targetID, meta)
}

// SanitizeAuditMeta returns a deep-sanitized copy of meta where any secret-bearing
// keys or secret-like string values are replaced with "[REDACTED]".
func SanitizeAuditMeta(meta map[string]any) map[string]any {
	if len(meta) == 0 {
		return map[string]any{}
	}
	return sanitizeMap(meta, 0)
}

func sanitizeMap(m map[string]any, depth int) map[string]any {
	if depth >= maxAuditDepth {
		return map[string]any{"truncated": true}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		cleanKey := sanitizeAuditScalar(k)
		if cleanKey == "" {
			continue
		}
		if isSensitiveKey(cleanKey) {
			out[cleanKey] = redactedPlaceholder
			continue
		}
		out[cleanKey] = sanitizeValue(v, depth+1)
	}
	return out
}

func sanitizeValue(v any, depth int) any {
	if depth >= maxAuditDepth {
		return "[TRUNCATED]"
	}
	switch val := v.(type) {
	case nil:
		return nil
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return val
	case string:
		return sanitizeAuditString(val)
	case []string:
		return sanitizeStringSlice(val)
	case map[string]any:
		return sanitizeMap(val, depth)
	case map[string]string:
		return sanitizeStringMap(val)
	case []any:
		return sanitizeAnySlice(val, depth+1)
	default:
		return sanitizeFallbackValue(v, depth)
	}
}

func sanitizeFallbackValue(v any, depth int) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		if s, ok := v.(fmt.Stringer); ok {
			return sanitizeAuditString(s.String())
		}
		elem := rv.Elem()
		if !elem.CanInterface() {
			return nil
		}
		return sanitizeValue(elem.Interface(), depth+1)
	}
	if s, ok := v.(fmt.Stringer); ok {
		return sanitizeAuditString(s.String())
	}
	return sanitizeAuditString(fmt.Sprintf("%v", v))
}

func sanitizeStringSlice(vals []string) []string {
	out := make([]string, len(vals))
	for i, s := range vals {
		out[i] = sanitizeAuditString(s)
	}
	return out
}

func sanitizeStringMap(vals map[string]string) map[string]string {
	out := make(map[string]string, len(vals))
	for k, s := range vals {
		cleanKey := sanitizeAuditScalar(k)
		if cleanKey == "" {
			continue
		}
		if isSensitiveKey(cleanKey) {
			out[cleanKey] = redactedPlaceholder
		} else {
			out[cleanKey] = sanitizeAuditString(s)
		}
	}
	return out
}

func sanitizeAnySlice(vals []any, depth int) []any {
	out := make([]any, len(vals))
	for i, elem := range vals {
		out[i] = sanitizeValue(elem, depth)
	}
	return out
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func sanitizeAuditString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	for _, pfx := range sensitiveValuePrefixes {
		if strings.HasPrefix(lower, pfx) {
			return redactedPlaceholder
		}
	}
	for _, sub := range sensitiveValueSubstrings {
		if strings.Contains(lower, sub) {
			return redactedPlaceholder
		}
	}
	// Redact URLs with embedded credentials (e.g. http://user:pass@host).
	if containsURLUserinfo(lower) {
		return redactedPlaceholder
	}
	return sanitizeAuditScalar(trimmed)
}

func containsURLUserinfo(s string) bool {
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
	end := len(afterScheme)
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
			end = i
			break
		}
		if isURLAuthorityTerminator(c) {
			end = i
			break
		}
	}
	return strings.LastIndexByte(afterScheme[:end], '@') > 0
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

func sanitizeAuditScalar(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	count := 0
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		if count >= maxAuditStringRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}
