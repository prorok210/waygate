package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const (
	// DefaultMaxBodyBytes is the default upper bound for agent JSON requests and responses.
	DefaultMaxBodyBytes int64 = 4 << 20 // 4 MiB

	// maxErrorBodyBytes bounds error envelope reads from agent HTTP responses.
	maxErrorBodyBytes int64 = 16 << 10 // 16 KiB
)

var (
	// ErrBodyTooLarge indicates a JSON payload exceeded the configured byte limit.
	ErrBodyTooLarge = errors.New("proto: JSON body exceeds size limit")

	// ErrEmptyBody indicates a missing or whitespace-only JSON payload.
	ErrEmptyBody = errors.New("proto: empty JSON body")

	// ErrTrailingData indicates unexpected tokens or data after the top-level JSON value.
	ErrTrailingData = errors.New("proto: unexpected trailing data after JSON value")

	// ErrInvalidJSON indicates malformed JSON, unknown fields, or type mismatch.
	ErrInvalidJSON = errors.New("proto: invalid JSON")
)

// DecodeStrict reads at most maxBytes from r and decodes a single JSON value into dst.
// It enforces DisallowUnknownFields, rejects empty bodies, rejects top-level null,
// rejects trailing tokens/garbage, and fails closed when maxBytes <= 0.
func DecodeStrict(r io.Reader, dst any, maxBytes int64) error {
	if r == nil || dst == nil {
		return fmt.Errorf("%w: nil reader or destination", ErrInvalidJSON)
	}
	if maxBytes <= 0 {
		return fmt.Errorf("%w: maxBytes must be positive", ErrInvalidJSON)
	}

	lr := &io.LimitedReader{R: r, N: maxBytes + 1}
	data, err := io.ReadAll(lr)
	if err != nil {
		return fmt.Errorf("proto: read body failed: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return ErrBodyTooLarge
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return ErrEmptyBody
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("%w: null payload is not allowed", ErrInvalidJSON)
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidJSON, sanitizeJSONErr(err))
	}

	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return ErrTrailingData
	}
	return nil
}

// WriteJSON marshals v as JSON and writes it to w with strict security headers.
// Marshaling completes before headers are written so encode errors never commit a 2xx status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	buf, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		buf = []byte(`{"code":"internal_error","error":"failed to encode response"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(append(buf, '\n'))
}

// WriteError writes a sanitized ErrorResponse JSON payload with the given HTTP status code.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, ErrorResponse{
		Code:  sanitizeText(code, 64),
		Error: sanitizeText(message, 256),
	})
}

func sanitizeJSONErr(err error) string {
	var synErr *json.SyntaxError
	if errors.As(err, &synErr) {
		return fmt.Sprintf("syntax error at byte offset %d", synErr.Offset)
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		if typeErr.Field != "" {
			return fmt.Sprintf("invalid type for field %q", sanitizeText(typeErr.Field, 64))
		}
		return "unexpected JSON value type"
	}
	// Preserve DisallowUnknownFields field name while sanitizing any control chars/length.
	return sanitizeText(err.Error(), 160)
}
