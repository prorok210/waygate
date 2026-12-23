package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
)

const (
	// maxJSONBodyBytes strictly bounds request payloads to 1 MiB.
	maxJSONBodyBytes int64 = 1 << 20
)

var (
	errPayloadTooLarge = errors.New("request body exceeds 1 MiB limit")
	errInvalidJSON     = errors.New("invalid JSON request body")
)

// ErrorEnvelope is the canonical JSON error format across all /api/v1/* endpoints.
// Optional diagnostic fields (NodeID, NodeName, Stage, Reason, AppliedNodes,
// AppliedCount, FailedNodes, SkippedNodes, RolledBackNodes, RollbackFailedNodes)
// are populated only on authenticated 502 reconcile_failed responses.
type ErrorEnvelope struct {
	Code                string  `json:"code"`
	Error               string  `json:"error"`
	NodeID              int64   `json:"node_id,omitempty"`
	NodeName            string  `json:"node_name,omitempty"`
	Stage               string  `json:"stage,omitempty"`
	Reason              string  `json:"reason,omitempty"`
	AppliedNodes        []int64 `json:"applied_nodes,omitempty"`
	AppliedCount        *int    `json:"applied_count,omitempty"`
	FailedNodes         []int64 `json:"failed_nodes,omitempty"`
	SkippedNodes        []int64 `json:"skipped_nodes,omitempty"`
	RolledBackNodes     []int64 `json:"rolled_back_nodes,omitempty"`
	RollbackFailedNodes []int64 `json:"rollback_failed_nodes,omitempty"`
}

// ListEnvelope wraps every list response array in {"items": [...]}.
type ListEnvelope[T any] struct {
	Items []T `json:"items"`
}

// PagedListEnvelope wraps paginated list responses with the total unpaginated count.
type PagedListEnvelope[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

// OKResponse is returned by logout and DELETE endpoints.
type OKResponse struct {
	OK bool `json:"ok"`
}

// OptionalTime distinguishes an omitted JSON field from an explicit null or RFC3339 timestamp.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// UnmarshalJSON parses null or RFC3339 / RFC3339Nano timestamp strings.
func (o *OptionalTime) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		o.Value = nil
		return nil
	}
	var raw string
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return errors.New("timestamp must be an RFC3339 string or null")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		o.Value = nil
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		utc := t.UTC()
		o.Value = &utc
		return nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return errors.New("invalid RFC3339 timestamp")
	}
	utc := t.UTC()
	o.Value = &utc
	return nil
}

// OptionalInt64 distinguishes an omitted JSON field from an explicit null or integer value.
type OptionalInt64 struct {
	Set   bool
	Value *int64
}

// UnmarshalJSON parses null or a 64-bit integer.
func (o *OptionalInt64) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		o.Value = nil
		return nil
	}
	var v int64
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return errors.New("value must be an integer or null")
	}
	o.Value = &v
	return nil
}

// OptionalStringMap distinguishes an omitted JSON field from a JSON object replacement.
// Explicit JSON null and null map values are rejected so Go matches non-nullable OpenAPI map schemas.
type OptionalStringMap struct {
	Set   bool
	Value map[string]string
}

// UnmarshalJSON parses a non-null JSON object with non-null string values.
func (o *OptionalStringMap) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return errors.New("metadata must be a JSON object")
	}
	var raw map[string]*string
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return errors.New("metadata must be a JSON object of strings")
	}
	cleaned := make(map[string]string, len(raw))
	for k, v := range raw {
		if v == nil {
			return errors.New("metadata values must be non-null strings")
		}
		cleaned[k] = *v
	}
	o.Value = cleaned
	return nil
}

func setBaseSecurityHeaders(h http.Header) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
}

func setAPISecurityHeaders(h http.Header) {
	setBaseSecurityHeaders(h)
	h.Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	setAPISecurityHeaders(w.Header())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"internal_error","error":"failed to encode response"}` + "\n"))
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, ErrorEnvelope{
		Code:  code,
		Error: msg,
	})
}

func writeList[T any](w http.ResponseWriter, items []T) {
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, ListEnvelope[T]{Items: items})
}

func writePagedList[T any](w http.ResponseWriter, items []T, total int) {
	if items == nil {
		items = []T{}
	}
	if total < 0 {
		total = 0
	}
	writeJSON(w, http.StatusOK, PagedListEnvelope[T]{Items: items, Total: total})
}

func writeMethodNotAllowed(w http.ResponseWriter, allowed ...string) {
	if len(allowed) > 0 {
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	}
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}

func writeServiceUnavailable(w http.ResponseWriter, msg string) {
	if msg == "" {
		msg = "runtime service is not configured"
	}
	writeError(w, http.StatusServiceUnavailable, "service_unavailable", msg)
}

func writeStoreError(w http.ResponseWriter, err error, notFoundMsg, conflictMsg string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		if notFoundMsg == "" {
			notFoundMsg = "resource not found"
		}
		writeError(w, http.StatusNotFound, "not_found", notFoundMsg)
	case errors.Is(err, store.ErrConflict):
		if conflictMsg == "" {
			conflictMsg = "resource already exists"
		}
		writeError(w, http.StatusConflict, "conflict", conflictMsg)
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid input")
	default:
		if err != nil {
			slog.Error("store operation failed", slog.String("error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes)))
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

// decodeStrictJSON decodes a bounded JSON object with DisallowUnknownFields and rejects trailing tokens.
// If allowEmpty is true, an empty body leaves dst untouched and succeeds.
func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	return decodeStrictJSONWithLimit(w, r, dst, allowEmpty, maxJSONBodyBytes)
}

func decodeStrictJSONWithLimit(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool, maxBytes int64) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return errInvalidJSON
	}

	if maxBytes <= 0 {
		maxBytes = maxJSONBodyBytes
	}
	limited := http.MaxBytesReader(w, r.Body, maxBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errPayloadTooLarge
		}
		return errInvalidJSON
	}

	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		if allowEmpty {
			return nil
		}
		return errInvalidJSON
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return errInvalidJSON
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %w", errInvalidJSON, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("%w: trailing data after JSON object", errInvalidJSON)
	}
	return nil
}

func handleDecodeError(w http.ResponseWriter, err error) {
	handleDecodeErrorWithLimitMsg(w, err, "request body exceeds 1 MiB limit")
}

func handleDecodeErrorWithLimitMsg(w http.ResponseWriter, err error, limitMsg string) {
	if errors.Is(err, errPayloadTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", limitMsg)
		return
	}
	writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON request body")
}

func parsePositiveID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid numeric id")
	}
	return id, nil
}

func parseClampedLimit(raw string, def, maxLimit int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return 0, errors.New("limit must be a positive integer")
	}
	if n > maxLimit {
		return maxLimit, nil
	}
	return n, nil
}

func parseOptionalBoundedLimit(raw string, maxLimit int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 || n > maxLimit {
		return 0, fmt.Errorf("limit must be an integer between 1 and %d", maxLimit)
	}
	return n, nil
}

func parseNonNegativeInt(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 0 {
		return 0, errors.New("value must be a non-negative integer")
	}
	return n, nil
}

func rawJSONObjectOrEmpty(raw string) json.RawMessage {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(trimmed)
}
