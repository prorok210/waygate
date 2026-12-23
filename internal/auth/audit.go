package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
)

const (
	redactedPlaceholder = redact.Placeholder
	maxAuditStringRunes = 256
	maxAuditDepth       = 6
)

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

	cleanActor := redact.MaskAuditString(actor, maxAuditStringRunes)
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
		if redact.ShouldRedactKeyValue(cleanKey, derefAuditScalar(v)) {
			out[cleanKey] = redactedPlaceholder
			continue
		}
		out[cleanKey] = sanitizeValue(v, depth+1)
	}
	return out
}

func derefAuditScalar(v any) any {
	for depth := 0; depth < maxAuditDepth && v != nil; depth++ {
		rv := reflect.ValueOf(v)
		if rv.Kind() != reflect.Pointer {
			return v
		}
		if rv.IsNil() {
			return nil
		}
		elem := rv.Elem()
		if !elem.CanInterface() {
			return nil
		}
		v = elem.Interface()
	}
	return v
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
		if redact.IsSensitiveKey(cleanKey) {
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

func sanitizeAuditString(raw string) string {
	return redact.MaskAuditString(raw, maxAuditStringRunes)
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
