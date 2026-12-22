package h2cgrpc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Code represents a standard gRPC status code per the gRPC over HTTP/2 specification.
type Code uint32

const (
	CodeOK                 Code = 0
	CodeCanceled           Code = 1
	CodeUnknown            Code = 2
	CodeInvalidArgument    Code = 3
	CodeDeadlineExceeded   Code = 4
	CodeNotFound           Code = 5
	CodeAlreadyExists      Code = 6
	CodePermissionDenied   Code = 7
	CodeResourceExhausted  Code = 8
	CodeFailedPrecondition Code = 9
	CodeAborted            Code = 10
	CodeOutOfRange         Code = 11
	CodeUnimplemented      Code = 12
	CodeInternal           Code = 13
	CodeUnavailable        Code = 14
	CodeDataLoss           Code = 15
	CodeUnauthenticated    Code = 16
)

const (
	grpcFrameHeaderLen   = 5
	defaultMaxRecvBytes  = 4 << 20
	defaultDialTimeout   = 3 * time.Second
	defaultIdleTimeout   = 90 * time.Second
	maxGRPCTimeoutDigits = 99_999_999
)

var grpcCodeNames = [...]string{
	CodeOK:                 "OK",
	CodeCanceled:           "Canceled",
	CodeUnknown:            "Unknown",
	CodeInvalidArgument:    "InvalidArgument",
	CodeDeadlineExceeded:   "DeadlineExceeded",
	CodeNotFound:           "NotFound",
	CodeAlreadyExists:      "AlreadyExists",
	CodePermissionDenied:   "PermissionDenied",
	CodeResourceExhausted:  "ResourceExhausted",
	CodeFailedPrecondition: "FailedPrecondition",
	CodeAborted:            "Aborted",
	CodeOutOfRange:         "OutOfRange",
	CodeUnimplemented:      "Unimplemented",
	CodeInternal:           "Internal",
	CodeUnavailable:        "Unavailable",
	CodeDataLoss:           "DataLoss",
	CodeUnauthenticated:    "Unauthenticated",
}

// String returns the canonical gRPC code name.
func (c Code) String() string {
	if int(c) < len(grpcCodeNames) {
		return grpcCodeNames[c]
	}
	return fmt.Sprintf("Code(%d)", uint32(c))
}

// StatusError represents a non-OK gRPC status returned by the server or mapped from transport/HTTP errors.
type StatusError struct {
	Code    Code
	Message string
}

// NewStatusError creates a typed gRPC status error.
func NewStatusError(code Code, msg string) error {
	if code == CodeOK {
		return nil
	}
	return &StatusError{Code: code, Message: msg}
}

// StatusErrorf formats a typed gRPC status error.
func StatusErrorf(code Code, format string, args ...any) error {
	return NewStatusError(code, fmt.Sprintf(format, args...))
}

// Error implements the error interface.
func (e *StatusError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return fmt.Sprintf("rpc error: code = %s", e.Code)
	}
	return fmt.Sprintf("rpc error: code = %s desc = %s", e.Code, e.Message)
}

// StatusCode extracts the gRPC status code from err if it wraps a *StatusError.
func StatusCode(err error) (Code, bool) {
	if err == nil {
		return CodeOK, false
	}
	var st *StatusError
	if errors.As(err, &st) && st != nil {
		return st.Code, true
	}
	return CodeOK, false
}

// Client is a minimal unary gRPC client speaking cleartext HTTP/2 (h2c) over Go's stdlib net/http.
// It is intended strictly for local loopback proxy core APIs (Xray HandlerService/StatsService,
// sing-box v2ray_api).
type Client struct {
	target       string
	maxRecvBytes int64
	transport    *http.Transport
	httpClient   *http.Client
}

// NewClient constructs a cleartext HTTP/2 (h2c) gRPC client targeting addr ("host:port").
// Callers MUST validate that addr is strictly loopback before calling NewClient.
func NewClient(target string, maxRecvBytes int64) (*Client, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return nil, errors.New("h2cgrpc: target address is required")
	}
	if maxRecvBytes <= 0 {
		maxRecvBytes = defaultMaxRecvBytes
	}

	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	tr := &http.Transport{
		Protocols: &protocols,
		DialContext: (&net.Dialer{
			Timeout:   defaultDialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		DisableCompression:  true,
		MaxIdleConns:        4,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     defaultIdleTimeout,
	}

	return &Client{
		target:       trimmed,
		maxRecvBytes: maxRecvBytes,
		transport:    tr,
		httpClient: &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Close closes idle HTTP/2 connections held by the client.
func (c *Client) Close() error {
	if c == nil || c.transport == nil {
		return nil
	}
	c.transport.CloseIdleConnections()
	return nil
}

// Invoke sends a single unary gRPC request framed with the 5-byte length-prefixed header
// over HTTP/2 cleartext (h2c) and returns the unframed protobuf response payload.
func (c *Client) Invoke(ctx context.Context, fullMethod string, reqPayload []byte) ([]byte, error) {
	if c == nil || c.httpClient == nil {
		return nil, errors.New("h2cgrpc: client is not initialized")
	}
	if !strings.HasPrefix(fullMethod, "/") {
		return nil, fmt.Errorf("h2cgrpc: invalid method %q", fullMethod)
	}
	framedReq, err := FrameMessage(reqPayload)
	if err != nil {
		return nil, err
	}

	endpoint := "http://" + c.target + fullMethod
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(framedReq))
	if err != nil {
		return nil, fmt.Errorf("h2cgrpc: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	req.Header.Set("Grpc-Encoding", "identity")
	req.Header.Set("Grpc-Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "waygate-agent-h2c/1")
	if deadline, ok := ctx.Deadline(); ok {
		if timeoutHdr := formatGRPCTimeout(time.Until(deadline)); timeoutHdr != "" {
			req.Header.Set("Grpc-Timeout", timeoutHdr)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, mapTransportError(ctx, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	return c.decodeResponse(ctx, resp)
}

func (c *Client) decodeResponse(ctx context.Context, resp *http.Response) ([]byte, error) {
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &StatusError{
			Code:    mapHTTPStatusToGRPCCode(resp.StatusCode),
			Message: fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode),
		}
	}
	if ct := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type"))); !isGRPCContentType(ct) {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &StatusError{
			Code:    CodeUnknown,
			Message: fmt.Sprintf("unexpected content-type %q", ct),
		}
	}

	maxWire := c.maxRecvBytes + grpcFrameHeaderLen
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWire+1))
	if err != nil {
		return nil, mapTransportError(ctx, err)
	}
	if int64(len(body)) > maxWire {
		return nil, &StatusError{
			Code:    CodeResourceExhausted,
			Message: fmt.Sprintf("received message larger than max (%d bytes)", c.maxRecvBytes),
		}
	}

	statusStr, msgStr, hasStatus := readGRPCStatus(resp)
	if !hasStatus {
		return nil, &StatusError{
			Code:    CodeInternal,
			Message: "missing grpc-status trailer",
		}
	}
	codeNum, perr := strconv.ParseUint(strings.TrimSpace(statusStr), 10, 32)
	if perr != nil {
		return nil, &StatusError{
			Code:    CodeInternal,
			Message: fmt.Sprintf("invalid grpc-status %q", statusStr),
		}
	}
	code := Code(codeNum)
	if code != CodeOK {
		return nil, &StatusError{
			Code:    code,
			Message: decodeGRPCMessage(msgStr),
		}
	}

	if len(body) == 0 {
		return nil, nil
	}
	payload, uerr := UnframeMessage(body, c.maxRecvBytes)
	if uerr != nil {
		return nil, &StatusError{
			Code:    CodeInternal,
			Message: uerr.Error(),
		}
	}
	return payload, nil
}

// FrameMessage encodes payload into the 5-byte gRPC length-prefixed message frame (uncompressed).
func FrameMessage(payload []byte) ([]byte, error) {
	if uint64(len(payload)) > math.MaxUint32 {
		return nil, errors.New("h2cgrpc: request payload exceeds uint32 frame limit")
	}
	out := make([]byte, grpcFrameHeaderLen+len(payload))
	out[0] = 0 // compression flag = 0 (uncompressed)
	//nolint:gosec // G115: len(payload) checked against math.MaxUint32 above
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[grpcFrameHeaderLen:], payload)
	return out, nil
}

// UnframeMessage validates and extracts the single protobuf message from a gRPC response body.
func UnframeMessage(frame []byte, maxPayloadBytes int64) ([]byte, error) {
	if len(frame) < grpcFrameHeaderLen {
		return nil, fmt.Errorf("truncated gRPC frame header (%d bytes)", len(frame))
	}
	if frame[0] != 0 {
		return nil, fmt.Errorf("unsupported gRPC compression flag %d", frame[0])
	}
	length := binary.BigEndian.Uint32(frame[1:5])
	if maxPayloadBytes > 0 && int64(length) > maxPayloadBytes {
		return nil, fmt.Errorf("gRPC message length %d exceeds limit %d", length, maxPayloadBytes)
	}
	expectedTotal := grpcFrameHeaderLen + int(length)
	if len(frame) < expectedTotal {
		return nil, fmt.Errorf("truncated gRPC message body: got %d bytes, want %d", len(frame)-grpcFrameHeaderLen, length)
	}
	if len(frame) > expectedTotal {
		return nil, fmt.Errorf("unexpected trailing bytes in unary gRPC response (%d extra bytes)", len(frame)-expectedTotal)
	}
	out := make([]byte, int(length))
	copy(out, frame[grpcFrameHeaderLen:expectedTotal])
	return out, nil
}

func isGRPCContentType(ct string) bool {
	if ct == "application/grpc" {
		return true
	}
	if !strings.HasPrefix(ct, "application/grpc") {
		return false
	}
	next := ct[len("application/grpc")]
	return next == '+' || next == ';'
}

func readGRPCStatus(resp *http.Response) (string, string, bool) {
	if vals := resp.Trailer.Values("Grpc-Status"); len(vals) > 0 {
		return vals[0], resp.Trailer.Get("Grpc-Message"), true
	}
	if vals := resp.Header.Values("Grpc-Status"); len(vals) > 0 {
		return vals[0], resp.Header.Get("Grpc-Message"), true
	}
	return "", "", false
}

func decodeGRPCMessage(raw string) string {
	if raw == "" || !strings.ContainsRune(raw, '%') {
		return raw
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}

// EncodeGRPCMessage percent-encodes a gRPC status message per the gRPC over HTTP/2 specification.
func EncodeGRPCMessage(msg string) string {
	if msg == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(msg))
	for i := 0; i < len(msg); i++ {
		ch := msg[i]
		if ch < 0x20 || ch > 0x7e || ch == '%' {
			fmt.Fprintf(&b, "%%%02X", ch)
		} else {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func formatGRPCTimeout(d time.Duration) string {
	if d <= 0 {
		return "1n"
	}
	if ns := d.Nanoseconds(); ns <= maxGRPCTimeoutDigits {
		return strconv.FormatInt(ns, 10) + "n"
	}
	if us := d.Microseconds(); us <= maxGRPCTimeoutDigits {
		return strconv.FormatInt(us, 10) + "u"
	}
	if ms := d.Milliseconds(); ms <= maxGRPCTimeoutDigits {
		return strconv.FormatInt(ms, 10) + "m"
	}
	secs := int64(d / time.Second)
	if secs <= maxGRPCTimeoutDigits {
		return strconv.FormatInt(secs, 10) + "S"
	}
	return strconv.FormatInt(maxGRPCTimeoutDigits, 10) + "S"
}

func mapTransportError(ctx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &StatusError{Code: CodeDeadlineExceeded, Message: err.Error()}
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return &StatusError{Code: CodeCanceled, Message: err.Error()}
	}
	return &StatusError{Code: CodeUnavailable, Message: err.Error()}
}

func mapHTTPStatusToGRPCCode(status int) Code {
	switch status {
	case http.StatusBadRequest:
		return CodeInternal
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusForbidden:
		return CodePermissionDenied
	case http.StatusNotFound:
		return CodeUnimplemented
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return CodeUnavailable
	default:
		return CodeUnknown
	}
}
