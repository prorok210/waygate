package agent

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	maxConcurrentPayloadProbes = 4
	transitPayloadReadBufSize  = 8 << 10 // 8 KiB fixed scratch buffer per probe
)

type transitPayloadSpec struct {
	enabled       bool
	minBytes      int
	host          string
	tlsServerName string
	path          string
	rawQuery      string
}

func resolveTransitPayloadSpec(req proto.ProbeTransitRequest, sni string, allowPrivate bool) (transitPayloadSpec, error) {
	rawURL := req.PayloadURL
	trimmedURL := strings.TrimSpace(rawURL)
	if req.PayloadBytes == 0 && trimmedURL == "" {
		return transitPayloadSpec{}, nil
	}
	if req.PayloadBytes != 0 && (req.PayloadBytes < proto.MinTransitPayloadBytes || req.PayloadBytes > proto.MaxTransitPayloadBytes) {
		return transitPayloadSpec{}, fmt.Errorf(
			"%w: payload_bytes must be 0 or between %d and %d",
			ErrInvalidTransitProbeRequest,
			proto.MinTransitPayloadBytes,
			proto.MaxTransitPayloadBytes,
		)
	}
	minBytes := req.PayloadBytes
	if minBytes == 0 {
		minBytes = proto.DefaultTransitPayloadBytes
	}

	spec := transitPayloadSpec{
		enabled:       true,
		minBytes:      minBytes,
		host:          sni,
		tlsServerName: sni,
		path:          "/",
	}
	if trimmedURL != "" {
		if err := applyTransitPayloadURL(&spec, rawURL, trimmedURL, sni, allowPrivate); err != nil {
			return transitPayloadSpec{}, err
		}
	}
	return spec, nil
}

func applyTransitPayloadURL(spec *transitPayloadSpec, rawURL, trimmedURL, sni string, allowPrivate bool) error {
	if strings.HasPrefix(trimmedURL, "/") {
		parsed, err := validateRelativePayloadPath(rawURL)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidTransitProbeRequest, err)
		}
		spec.path = parsed.Path
		spec.rawQuery = parsed.RawQuery
		return nil
	}
	parsed, err := ValidateProbeURL(rawURL, allowPrivate)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidTransitProbeRequest, err)
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("%w: payload_url must use https:// or a relative /path", ErrInvalidTransitProbeRequest)
	}
	if host := parsed.Hostname(); host != "" && net.ParseIP(host) == nil {
		spec.tlsServerName = host
		spec.host = parsed.Host
	} else if sni != "" {
		spec.tlsServerName = sni
		spec.host = sni
	} else {
		spec.host = parsed.Host
	}
	if parsed.Path != "" {
		spec.path = parsed.Path
	}
	spec.rawQuery = parsed.RawQuery
	return nil
}

func validateRelativePayloadPath(raw string) (*url.URL, error) {
	if len(raw) == 0 || len(raw) > 2048 || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return nil, errors.New("payload_url relative path must start with a single /")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] <= 0x20 || raw[i] == 0x7f || raw[i] == '\\' {
			return nil, errors.New("payload_url contains invalid characters")
		}
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.Path == "" || !strings.HasPrefix(parsed.Path, "/") {
		return nil, errors.New("invalid relative payload_url path")
	}
	return parsed, nil
}

func (p *ActiveTransitProber) acquirePayloadSlot(probeCtx context.Context, start time.Time) (func(), *proto.ProbeTransitResponse) {
	select {
	case p.payloadSem <- struct{}{}:
		return func() { <-p.payloadSem }, nil
	case <-probeCtx.Done():
		return nil, &proto.ProbeTransitResponse{
			OK:    false,
			RTTMs: time.Since(start).Milliseconds(),
			Error: "agent payload probe concurrency limit reached",
		}
	}
}

func buildTransitPayloadRequest(probeCtx context.Context, trace *httptrace.ClientTrace, spec transitPayloadSpec) (*http.Request, error) {
	targetURL := (&url.URL{
		Scheme:   "https",
		Host:     spec.host,
		Path:     spec.path,
		RawQuery: spec.rawQuery,
	}).String()
	httpReq, err := http.NewRequestWithContext(httptrace.WithClientTrace(probeCtx, trace), http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Host = spec.host
	httpReq.Header.Set("User-Agent", "waygate-agent-probe/1")
	httpReq.Header.Set("Accept-Encoding", "identity")
	return httpReq, nil
}

func performTransitPayloadProbe(
	probeCtx context.Context,
	dialFn func(ctx context.Context, network, addr string) (net.Conn, error),
	pinnedAddr string,
	sni string,
	alpn []string,
	spec transitPayloadSpec,
	start time.Time,
) *proto.ProbeTransitResponse {
	var handshakeDone atomic.Bool
	trace := &httptrace.ClientTrace{
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				handshakeDone.Store(true)
			}
		},
	}

	serverName := spec.tlsServerName
	if serverName == "" {
		serverName = sni
	}
	transport := newTransitPayloadTransport(dialFn, pinnedAddr, serverName, alpn, remainingContextBudget(probeCtx))
	defer transport.CloseIdleConnections()

	httpClient := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	httpReq, err := buildTransitPayloadRequest(probeCtx, trace, spec)
	if err != nil {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        "failed to build payload probe request",
			FailureStage: proto.TransitProbeStageHandshake,
		}
	}

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return classifyPayloadRequestError(handshakeDone.Load(), int64(spec.minBytes), err, start)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        fmt.Sprintf("payload probe returned HTTP %d", resp.StatusCode),
			FailureStage: proto.TransitProbeStagePayload,
			PayloadStall: false,
		}
	}

	bytesRead, readErr := readBoundedPayload(resp.Body, int64(spec.minBytes))
	if readErr != nil {
		return classifyPayloadReadFailure(resp.ContentLength, bytesRead, int64(spec.minBytes), readErr, start)
	}

	return &proto.ProbeTransitResponse{
		OK:        true,
		RTTMs:     time.Since(start).Milliseconds(),
		BytesRead: bytesRead,
	}
}

func classifyPayloadReadFailure(contentLen, bytesRead, minBytes int64, readErr error, start time.Time) *proto.ProbeTransitResponse {
	if errors.Is(readErr, io.EOF) && (contentLen < 0 || bytesRead == contentLen) {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        fmt.Sprintf("payload response too short (%d/%d bytes); configure a larger payload_url", bytesRead, minBytes),
			FailureStage: proto.TransitProbeStagePayload,
			BytesRead:    bytesRead,
			PayloadStall: false,
		}
	}
	return &proto.ProbeTransitResponse{
		OK:           false,
		RTTMs:        time.Since(start).Milliseconds(),
		Error:        formatPayloadTransferError(bytesRead, minBytes, readErr),
		FailureStage: proto.TransitProbeStagePayload,
		BytesRead:    bytesRead,
		PayloadStall: true,
	}
}

func newTransitPayloadTransport(
	dialFn func(ctx context.Context, network, addr string) (net.Conn, error),
	pinnedAddr string,
	sni string,
	alpn []string,
	timeout time.Duration,
) *http.Transport {
	return &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
			return dialFn(dctx, "tcp", pinnedAddr)
		},
		// InsecureSkipVerify is intentional: this is a transit reachability and payload
		// continuity probe; zero credentials, tokens, or user data are transmitted.
		TLSClientConfig: &tls.Config{
			ServerName:         sni,
			NextProtos:         slices.Clone(alpn),
			MinVersion:         tls.VersionTLS13,
			InsecureSkipVerify: true, //nolint:gosec // liveness/throughput probe only; zero credentials or user data sent
		},
		DisableKeepAlives:     true,
		DisableCompression:    true,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
}

func remainingContextBudget(ctx context.Context) time.Duration {
	if deadline, ok := ctx.Deadline(); ok {
		if rem := time.Until(deadline); rem > 0 {
			return rem
		}
		return time.Millisecond
	}
	return defaultTransitProbeTimeout
}

func classifyPayloadRequestError(handshakeOK bool, minBytes int64, err error, start time.Time) *proto.ProbeTransitResponse {
	if !handshakeOK {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        SanitizeError(err),
			FailureStage: proto.TransitProbeStageHandshake,
		}
	}
	return &proto.ProbeTransitResponse{
		OK:           false,
		RTTMs:        time.Since(start).Milliseconds(),
		Error:        formatPayloadTransferError(0, minBytes, err),
		FailureStage: proto.TransitProbeStagePayload,
		BytesRead:    0,
		PayloadStall: true,
	}
}

func readBoundedPayload(r io.Reader, minBytes int64) (int64, error) {
	buf := make([]byte, transitPayloadReadBufSize)
	var total int64
	for total < minBytes {
		toRead := min(int64(len(buf)), minBytes-total)
		n, err := r.Read(buf[:toRead])
		if n > 0 {
			total += int64(n)
		}
		if total >= minBytes {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func formatPayloadTransferError(bytesRead, minBytes int64, err error) string {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return fmt.Sprintf("payload transfer stalled after %d/%d bytes: %s", bytesRead, minBytes, SanitizeError(err))
	}
	return fmt.Sprintf("payload transfer interrupted after %d/%d bytes: %s", bytesRead, minBytes, SanitizeError(err))
}
