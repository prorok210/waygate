package agent

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	defaultTransitProbeTimeout = 5 * time.Second
	maxTransitProbeTimeout     = 10 * time.Second
	maxTransitProbeTimeoutSec  = 10
	maxConcurrentTransitProbes = 16
)

// ErrInvalidTransitProbeRequest indicates malformed or disallowed transit probe parameters.
var ErrInvalidTransitProbeRequest = errors.New("agent: invalid transit probe request")

// TransitProber performs active TCP + TLS 1.3 reachability probes toward a remote
// Exit node's transit endpoint.
type TransitProber interface {
	ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error)
}

// TransitProberConfig configures ActiveTransitProber.
type TransitProberConfig struct {
	DialContext         func(ctx context.Context, network, addr string) (net.Conn, error)
	AllowPrivateForTest bool
	DefaultTimeout      time.Duration
}

// ActiveTransitProber performs fail-closed TCP + TLS 1.3 ClientHello reachability probes.
type ActiveTransitProber struct {
	dialContext         func(ctx context.Context, network, addr string) (net.Conn, error)
	allowPrivateForTest bool
	defaultTimeout      time.Duration
	sem                 chan struct{}
}

var _ TransitProber = (*ActiveTransitProber)(nil)

// NewTransitProber constructs an ActiveTransitProber with fail-closed defaults.
func NewTransitProber(cfg TransitProberConfig) *ActiveTransitProber {
	defaultTimeout := cfg.DefaultTimeout
	if defaultTimeout <= 0 {
		defaultTimeout = defaultTransitProbeTimeout
	}
	if defaultTimeout > maxTransitProbeTimeout {
		defaultTimeout = maxTransitProbeTimeout
	}

	dialFn := cfg.DialContext
	if dialFn == nil {
		d := defaultTransitDialer()
		dialFn = d.DialContext
	}

	return &ActiveTransitProber{
		dialContext:         dialFn,
		allowPrivateForTest: cfg.AllowPrivateForTest,
		defaultTimeout:      defaultTimeout,
		sem:                 make(chan struct{}, maxConcurrentTransitProbes),
	}
}

// defaultTransitDialer constructs the default net.Dialer with zero Timeout so probeCtx
// (derived from req.TimeoutSec, 1..10s) governs the entire TCP dial + TLS handshake budget.
func defaultTransitDialer() *net.Dialer {
	return &net.Dialer{}
}

// ProbeTransit validates req fail-closed and performs a TCP dial + TLS 1.3 ClientHello
// handshake toward req.TargetIP:req.Port using req.SNI.
//
// Validation errors return a non-nil Go error wrapping ErrInvalidTransitProbeRequest (HTTP 400).
// Network/TLS reachability failures return (&ProbeTransitResponse{OK: false, ...}, nil).
func (p *ActiveTransitProber) ProbeTransit(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: transit prober is nil", ErrInvalidTransitProbeRequest)
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidTransitProbeRequest)
	}

	ip, err := validateTransitTargetIP(req.TargetIP, p.allowPrivateForTest)
	if err != nil {
		return nil, err
	}
	if req.Port < 1 || req.Port > 65535 {
		return nil, fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidTransitProbeRequest)
	}
	sni, err := validateTransitSNI(req.SNI)
	if err != nil {
		return nil, err
	}

	timeout := p.defaultTimeout
	if req.TimeoutSec != 0 {
		sec := req.TimeoutSec
		if sec < 1 {
			sec = 1
		}
		if sec > maxTransitProbeTimeoutSec {
			sec = maxTransitProbeTimeoutSec
		}
		timeout = time.Duration(sec) * time.Second
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-probeCtx.Done():
		return &proto.ProbeTransitResponse{
			OK:    false,
			RTTMs: time.Since(start).Milliseconds(),
			Error: SanitizeError(probeCtx.Err()),
		}, nil
	}

	addr := net.JoinHostPort(ip.String(), strconv.Itoa(req.Port))
	conn, err := p.dialContext(probeCtx, "tcp", addr)
	if err != nil {
		return &proto.ProbeTransitResponse{
			OK:    false,
			RTTMs: time.Since(start).Milliseconds(),
			Error: SanitizeError(err),
		}, nil
	}
	defer func() { _ = conn.Close() }()

	if deadline, ok := probeCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	// InsecureSkipVerify is intentional: this is strictly a liveness/reachability probe
	// testing TCP + TLS 1.3 ClientHello (matching internal/ipmgmt probing semantics).
	// Zero credentials, session tokens, or user data are transmitted over this connection.
	tlsConn := tls.Client(conn, &tls.Config{
		ServerName:         sni,
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, //nolint:gosec // liveness-only REALITY/TLS reachability probe; zero credentials/data sent
	})
	if err := tlsConn.HandshakeContext(probeCtx); err != nil {
		return &proto.ProbeTransitResponse{
			OK:    false,
			RTTMs: time.Since(start).Milliseconds(),
			Error: SanitizeError(err),
		}, nil
	}
	_ = tlsConn.Close()

	return &proto.ProbeTransitResponse{
		OK:    true,
		RTTMs: time.Since(start).Milliseconds(),
	}, nil
}

func validateTransitTargetIP(raw string, allowPrivateForTest bool) (netip.Addr, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || containsControl(trimmed) {
		return netip.Addr{}, fmt.Errorf("%w: target_ip must be a canonical IP literal", ErrInvalidTransitProbeRequest)
	}
	ip, err := netip.ParseAddr(trimmed)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: target_ip must be a literal IP address", ErrInvalidTransitProbeRequest)
	}
	if ip.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("%w: zoned IP address is forbidden", ErrInvalidTransitProbeRequest)
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() {
		return netip.Addr{}, fmt.Errorf("%w: unspecified IP address is forbidden", ErrInvalidTransitProbeRequest)
	}
	if !allowPrivateForTest && !isAllowedPublicProbeIP(ip) {
		return netip.Addr{}, fmt.Errorf("%w: private, loopback, or reserved target_ip is forbidden", ErrInvalidTransitProbeRequest)
	}
	return ip, nil
}

func validateTransitSNI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || len(trimmed) > 253 {
		return "", fmt.Errorf("%w: sni must be 1..253 non-whitespace characters", ErrInvalidTransitProbeRequest)
	}
	if hasInvalidTransitSNIChar(trimmed) {
		return "", fmt.Errorf("%w: sni contains whitespace or control characters", ErrInvalidTransitProbeRequest)
	}
	if _, err := netip.ParseAddr(trimmed); err == nil {
		return "", fmt.Errorf("%w: sni must be a hostname, not an IP literal", ErrInvalidTransitProbeRequest)
	}

	lower := strings.ToLower(trimmed)
	for _, lbl := range strings.Split(lower, ".") {
		if err := validateTransitSNILabel(lbl); err != nil {
			return "", err
		}
	}
	return lower, nil
}

func hasInvalidTransitSNIChar(s string) bool {
	for _, r := range s {
		if r <= 0x20 || r >= 0x7f {
			return true
		}
	}
	return false
}

func validateTransitSNILabel(lbl string) error {
	if len(lbl) == 0 || len(lbl) > 63 {
		return fmt.Errorf("%w: sni contains invalid hostname label", ErrInvalidTransitProbeRequest)
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return fmt.Errorf("%w: sni label must not start or end with '-'", ErrInvalidTransitProbeRequest)
	}
	for i := 0; i < len(lbl); i++ {
		if !isValidHostLabelChar(lbl[i]) {
			return fmt.Errorf("%w: sni contains invalid hostname character", ErrInvalidTransitProbeRequest)
		}
	}
	return nil
}
