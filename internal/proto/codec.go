package proto

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	// DefaultMaxBodyBytes is the default upper bound for agent JSON requests and responses.
	DefaultMaxBodyBytes int64 = 4 << 20 // 4 MiB

	// MaxCoreConfigBodyBytes is the upper bound for core config payloads, config file reads,
	// live user sync payloads, and loopback h2cgrpc/clash_api responses.
	MaxCoreConfigBodyBytes int64 = 32 << 20 // 32 MiB

	// DefaultGzipThresholdBytes is the minimum payload size at which optional gzip
	// compression is applied to HTTP JSON bodies.
	DefaultGzipThresholdBytes = 64 << 10 // 64 KiB

	// maxErrorBodyBytes bounds error envelope reads from agent HTTP responses.
	maxErrorBodyBytes int64 = 16 << 10 // 16 KiB

	// gzipMaxOverheadSlack bounds extra framing bytes permitted on compressed inputs
	// alongside maxBytes so valid incompressible payloads fit while huge streams fail fast.
	gzipMaxOverheadSlack int64 = 16 << 10 // 16 KiB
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

	// ErrUnsupportedEncoding indicates an unsupported Content-Encoding header value.
	ErrUnsupportedEncoding = errors.New("proto: unsupported content encoding")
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

// EncodeGzip compresses data using gzip and returns the compressed bytes.
func EncodeGzip(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		_ = gw.Close()
		return nil, fmt.Errorf("proto: gzip write failed: %w", err)
	}
	if err := gw.Close(); err != nil {
		return nil, fmt.Errorf("proto: gzip close failed: %w", err)
	}
	return buf.Bytes(), nil
}

// DecodeStrictWithEncoding decodes a single strict JSON value from r honoring an optional
// Content-Encoding ("", "identity", or "gzip") while strictly bounding both compressed
// input bytes and decompressed output bytes against maxBytes.
func DecodeStrictWithEncoding(r io.Reader, contentEncoding string, dst any, maxBytes int64) error {
	if r == nil || dst == nil {
		return fmt.Errorf("%w: nil reader or destination", ErrInvalidJSON)
	}
	if maxBytes <= 0 {
		return fmt.Errorf("%w: maxBytes must be positive", ErrInvalidJSON)
	}
	enc := strings.ToLower(strings.TrimSpace(contentEncoding))
	switch enc {
	case "", "identity":
		return DecodeStrict(r, dst, maxBytes)
	case "gzip":
		maxCompressed := maxBytes + (maxBytes >> 10) + gzipMaxOverheadSlack
		limitedRaw := &io.LimitedReader{R: r, N: maxCompressed + 1}
		gzr, err := gzip.NewReader(limitedRaw)
		if err != nil {
			if limitedRaw.N == 0 {
				return ErrBodyTooLarge
			}
			return fmt.Errorf("%w: invalid gzip body", ErrInvalidJSON)
		}
		defer func() { _ = gzr.Close() }()
		if err := DecodeStrict(gzr, dst, maxBytes); err != nil {
			if limitedRaw.N == 0 {
				return ErrBodyTooLarge
			}
			return err
		}
		return nil
	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedEncoding, sanitizeText(enc, 32))
	}
}

// DecodeStrictHTTP decodes a strict JSON HTTP request body honoring Content-Encoding: gzip.
func DecodeStrictHTTP(r *http.Request, dst any, maxBytes int64) error {
	if r == nil {
		return fmt.Errorf("%w: nil request", ErrInvalidJSON)
	}
	return DecodeStrictWithEncoding(r.Body, r.Header.Get("Content-Encoding"), dst, maxBytes)
}

// DecodeStrictResponse decodes a strict JSON HTTP response body honoring Content-Encoding: gzip.
func DecodeStrictResponse(resp *http.Response, dst any, maxBytes int64) error {
	if resp == nil {
		return fmt.Errorf("%w: nil response", ErrInvalidJSON)
	}
	return DecodeStrictWithEncoding(resp.Body, resp.Header.Get("Content-Encoding"), dst, maxBytes)
}

// AcceptsGzip reports whether the HTTP request permits gzip Content-Encoding in responses.
func AcceptsGzip(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		segments := strings.Split(part, ";")
		if !strings.EqualFold(strings.TrimSpace(segments[0]), "gzip") {
			continue
		}
		for _, param := range segments[1:] {
			qKey, qVal, ok := strings.Cut(strings.TrimSpace(param), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(qKey), "q") {
				continue
			}
			q, err := strconv.ParseFloat(strings.TrimSpace(qVal), 64)
			return err == nil && q > 0
		}
		return true
	}
	return false
}

// EncodeJSONForRequest compresses buf with gzip when r accepts gzip and buf is large enough
// to benefit from compression, returning the bytes to write and whether gzip was applied.
func EncodeJSONForRequest(r *http.Request, buf []byte) ([]byte, bool) {
	if !AcceptsGzip(r) || len(buf) < DefaultGzipThresholdBytes {
		return buf, false
	}
	compressed, err := EncodeGzip(buf)
	if err != nil || len(compressed) >= len(buf) {
		return buf, false
	}
	return compressed, true
}

// WriteJSON marshals v as JSON and writes it to w with strict security headers.
// Marshaling completes before headers are written so encode errors never commit a 2xx status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	WriteJSONForRequest(w, nil, status, v)
}

// WriteJSONForRequest marshals v as JSON and writes it to w with optional gzip compression
// when r advertises Accept-Encoding: gzip and the response meets DefaultGzipThresholdBytes.
func WriteJSONForRequest(w http.ResponseWriter, r *http.Request, status int, v any) {
	buf, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		buf = []byte(`{"code":"internal_error","error":"failed to encode response"}`)
	}
	buf = append(buf, '\n')
	out, gzipped := EncodeJSONForRequest(r, buf)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r != nil {
		w.Header().Add("Vary", "Accept-Encoding")
	}
	if gzipped {
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.WriteHeader(status)
	_, _ = w.Write(out)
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
