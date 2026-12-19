package agent

import (
	"bytes"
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
	Launcher            ProbeProcessLauncher
	TempBaseDir         string
	LookupIP            func(ctx context.Context, host string) ([]netip.Addr, error)
}

// ActiveTransitProber performs fail-closed TCP + TLS 1.3 ClientHello reachability probes
// and optional bounded payload transfer probes.
type ActiveTransitProber struct {
	dialContext         func(ctx context.Context, network, addr string) (net.Conn, error)
	allowPrivateForTest bool
	defaultTimeout      time.Duration
	sem                 chan struct{}
	payloadSem          chan struct{}
	launcher            ProbeProcessLauncher
	tempBaseDir         string
	lookupIP            lookupIPFunc
	xraySem             chan struct{}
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
	launcher := cfg.Launcher
	if launcher == nil {
		launcher = &ExecProbeLauncher{XrayBin: "xray"}
	}
	lookupIP := cfg.LookupIP
	if lookupIP == nil {
		lookupIP = defaultProbeLookupIP
	}

	return &ActiveTransitProber{
		dialContext:         dialFn,
		allowPrivateForTest: cfg.AllowPrivateForTest,
		defaultTimeout:      defaultTimeout,
		sem:                 make(chan struct{}, maxConcurrentTransitProbes),
		payloadSem:          make(chan struct{}, maxConcurrentPayloadProbes),
		launcher:            launcher,
		tempBaseDir:         cfg.TempBaseDir,
		lookupIP:            lookupIP,
		xraySem:             make(chan struct{}, defaultMaxConcurrentProbes),
	}
}

// defaultTransitDialer constructs the default net.Dialer with zero Timeout so probeCtx
// (derived from req.TimeoutSec, 1..10s) governs the entire TCP dial + TLS handshake budget.
func defaultTransitDialer() *net.Dialer {
	return &net.Dialer{}
}

// ProbeTransit validates req fail-closed and performs either a TCP dial + TLS 1.3
// ClientHello handshake ("tls" / "") or a raw TCP dial ("tcp") toward req.TargetIP:req.Port.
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

	mode, err := normalizeTransitProbeMode(req.Mode)
	if err != nil {
		return nil, err
	}
	if req.Port < 1 || req.Port > 65535 {
		return nil, fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidTransitProbeRequest)
	}

	switch mode {
	case proto.TransitProbeModeTCP:
		return p.probeTransitTCP(ctx, req)
	case proto.TransitProbeModeTLS:
		return p.probeTransitTLS(ctx, req)
	default:
		return nil, fmt.Errorf("%w: unsupported transit probe mode", ErrInvalidTransitProbeRequest)
	}
}

func (p *ActiveTransitProber) probeTransitTCP(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	if strings.TrimSpace(req.TargetHost) != "" {
		return nil, fmt.Errorf("%w: target_host is not supported in tcp probe mode", ErrInvalidTransitProbeRequest)
	}
	if len(req.DialerOutboundJSON) > 0 || len(req.DialerChainJSON) > 0 {
		return nil, fmt.Errorf("%w: dialers are not supported in tcp probe mode", ErrInvalidTransitProbeRequest)
	}
	if req.PayloadBytes != 0 || strings.TrimSpace(req.PayloadURL) != "" {
		return nil, fmt.Errorf("%w: payload probing is not supported in tcp probe mode", ErrInvalidTransitProbeRequest)
	}
	ip, err := validateTCPTransitTargetIP(req.TargetIP, p.allowPrivateForTest)
	if err != nil {
		return nil, err
	}
	timeout := p.resolveTransitTimeout(req.TimeoutSec)
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return p.probeTransitDirectTCP(probeCtx, ip, req.Port)
}

func (p *ActiveTransitProber) probeTransitTLS(ctx context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
	sni, err := validateTransitSNI(req.SNI)
	if err != nil {
		return nil, err
	}
	dialers, err := p.parseTransitDialers(req)
	if err != nil {
		return nil, err
	}
	payloadSpec, err := resolveTransitPayloadSpec(req, sni, p.allowPrivateForTest)
	if err != nil {
		return nil, err
	}
	timeout := p.resolveTransitTimeout(req.TimeoutSec)
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ip, failResp, err := p.resolveTransitTargetIP(probeCtx, req)
	if err != nil {
		return nil, err
	}
	if failResp != nil {
		return failResp, nil
	}

	if len(dialers) == 0 {
		return p.probeTransitDirect(probeCtx, ip, req.Port, sni, req.ALPN, payloadSpec)
	}
	return p.probeTransitViaDialers(probeCtx, ip, req.Port, sni, req.ALPN, dialers, payloadSpec)
}

func (p *ActiveTransitProber) resolveTransitTargetIP(probeCtx context.Context, req proto.ProbeTransitRequest) (netip.Addr, *proto.ProbeTransitResponse, error) {
	hasIP := strings.TrimSpace(req.TargetIP) != ""
	hasHost := strings.TrimSpace(req.TargetHost) != ""
	if hasIP && hasHost {
		return netip.Addr{}, nil, fmt.Errorf("%w: target_ip and target_host cannot both be set", ErrInvalidTransitProbeRequest)
	}
	if !hasHost {
		ip, err := validateTransitTargetIP(req.TargetIP, p.allowPrivateForTest)
		return ip, nil, err
	}
	trimmed := strings.TrimSpace(req.TargetHost)
	if trimmed != req.TargetHost || containsControl(trimmed) {
		return netip.Addr{}, nil, fmt.Errorf("%w: target_host must not have surrounding whitespace or control characters", ErrInvalidTransitProbeRequest)
	}
	lookupKey := strings.ToLower(strings.TrimSuffix(trimmed, "."))
	if err := validatePublicFQDN(lookupKey); err != nil {
		return netip.Addr{}, nil, fmt.Errorf("%w: %w", ErrInvalidTransitProbeRequest, err)
	}
	if req.TargetFamily != "" && req.TargetFamily != "ipv4" && req.TargetFamily != "ipv6" {
		return netip.Addr{}, nil, fmt.Errorf("%w: unsupported target_family", ErrInvalidTransitProbeRequest)
	}
	start := time.Now()
	lookupCtx, cancel := context.WithTimeout(probeCtx, defaultProbeDNSTimeout)
	ips, lerr := p.lookupIP(lookupCtx, lookupKey)
	cancel()
	if lerr != nil || len(ips) == 0 {
		return netip.Addr{}, &proto.ProbeTransitResponse{ //nolint:nilerr // reachability failures return ProbeTransitResponse{OK: false}
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        "target_host DNS resolution failed",
			FailureStage: proto.TransitProbeStageHandshake,
		}, nil
	}
	return p.pickResolvedTransitTargetIP(ips, req.TargetFamily, start)
}

func (p *ActiveTransitProber) pickResolvedTransitTargetIP(ips []netip.Addr, targetFamily string, start time.Time) (netip.Addr, *proto.ProbeTransitResponse, error) {
	var picked netip.Addr
	for _, raw := range ips {
		ip := raw.Unmap()
		if !ip.IsValid() || ip.Zone() != "" || (!p.allowPrivateForTest && !isAllowedPublicProbeIP(ip)) {
			return netip.Addr{}, nil, fmt.Errorf("%w: target_host resolved to private, loopback, or reserved IP", ErrInvalidTransitProbeRequest)
		}
		if picked.IsValid() {
			continue
		}
		if targetFamily == "ipv4" && !ip.Is4() {
			continue
		}
		if targetFamily == "ipv6" && !ip.Is6() {
			continue
		}
		picked = ip
	}
	if !picked.IsValid() {
		return netip.Addr{}, &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        "no public IP matching requested address family",
			FailureStage: proto.TransitProbeStageHandshake,
		}, nil
	}
	return picked, nil, nil
}

func normalizeTransitProbeMode(raw string) (string, error) {
	switch raw {
	case "", proto.TransitProbeModeTLS:
		return proto.TransitProbeModeTLS, nil
	case proto.TransitProbeModeTCP:
		return proto.TransitProbeModeTCP, nil
	default:
		return "", fmt.Errorf("%w: unsupported transit probe mode", ErrInvalidTransitProbeRequest)
	}
}

func (p *ActiveTransitProber) resolveTransitTimeout(timeoutSec int) time.Duration {
	timeout := p.defaultTimeout
	if timeoutSec == 0 {
		return timeout
	}
	sec := timeoutSec
	if sec < 1 {
		sec = 1
	}
	if sec > maxTransitProbeTimeoutSec {
		sec = maxTransitProbeTimeoutSec
	}
	return time.Duration(sec) * time.Second
}

func (p *ActiveTransitProber) parseTransitDialers(req proto.ProbeTransitRequest) ([]map[string]any, error) {
	hasSingle := len(bytes.TrimSpace(req.DialerOutboundJSON)) > 0
	hasChain := len(req.DialerChainJSON) > 0
	if hasSingle && hasChain {
		return nil, fmt.Errorf("%w: dialer_outbound_json and dialer_chain_json cannot both be set", ErrInvalidTransitProbeRequest)
	}
	if hasSingle {
		obj, err := parseAndValidateOutboundJSONWithSentinel(
			req.DialerOutboundJSON,
			"dialer_outbound_json",
			p.allowPrivateForTest,
			ErrInvalidTransitProbeRequest,
		)
		if err != nil {
			return nil, err
		}
		return []map[string]any{obj}, nil
	}
	if hasChain {
		return validateOutboundChainWithSentinel(req.DialerChainJSON, p.allowPrivateForTest, ErrInvalidTransitProbeRequest)
	}
	return nil, nil
}

func (p *ActiveTransitProber) probeTransitDirect(
	probeCtx context.Context,
	ip netip.Addr,
	port int,
	sni string,
	alpn []string,
	payloadSpec transitPayloadSpec,
) (*proto.ProbeTransitResponse, error) {
	start := time.Now()
	if payloadSpec.enabled {
		release, failResp := p.acquirePayloadSlot(probeCtx, start)
		if failResp != nil {
			return failResp, nil
		}
		defer release()
	}
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-probeCtx.Done():
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        SanitizeError(probeCtx.Err()),
			FailureStage: proto.TransitProbeStageHandshake,
		}, nil
	}

	addr := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	if payloadSpec.enabled {
		return performTransitPayloadProbe(probeCtx, p.dialContext, addr, sni, alpn, payloadSpec, start), nil
	}
	conn, err := p.dialContext(probeCtx, "tcp", addr)
	if err != nil {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        SanitizeError(err),
			FailureStage: proto.TransitProbeStageHandshake,
		}, nil
	}
	defer func() { _ = conn.Close() }()

	return performTransitTLSHandshake(probeCtx, conn, sni, alpn, start), nil
}

func (p *ActiveTransitProber) probeTransitDirectTCP(
	probeCtx context.Context,
	ip netip.Addr,
	port int,
) (*proto.ProbeTransitResponse, error) {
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

	addr := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	conn, err := p.dialContext(probeCtx, "tcp", addr)
	if err != nil {
		return &proto.ProbeTransitResponse{
			OK:    false,
			RTTMs: time.Since(start).Milliseconds(),
			Error: SanitizeError(err),
		}, nil
	}
	_ = conn.Close()

	return &proto.ProbeTransitResponse{
		OK:    true,
		RTTMs: time.Since(start).Milliseconds(),
	}, nil
}

func (p *ActiveTransitProber) probeTransitViaDialers(
	probeCtx context.Context,
	ip netip.Addr,
	port int,
	sni string,
	alpn []string,
	dialers []map[string]any,
	payloadSpec transitPayloadSpec,
) (*proto.ProbeTransitResponse, error) {
	start := time.Now()
	if payloadSpec.enabled {
		release, failResp := p.acquirePayloadSlot(probeCtx, start)
		if failResp != nil {
			return failResp, nil
		}
		defer release()
	}
	select {
	case p.xraySem <- struct{}{}:
		defer func() { <-p.xraySem }()
	case <-probeCtx.Done():
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        SanitizeError(probeCtx.Err()),
			FailureStage: proto.TransitProbeStageHandshake,
		}, nil
	}

	if !p.allowPrivateForTest {
		pinned, err := resolveAndPinOutboundChain(probeCtx, p.lookupIP, dialers, ErrInvalidTransitProbeRequest)
		if err != nil {
			return nil, err
		}
		dialers = pinned
	}

	addr := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	resp, err := withIsolatedXrayProxy(
		probeCtx,
		p.launcher,
		p.tempBaseDir,
		"waygate-transit-probe-",
		func(socksPort int) ([]byte, error) {
			return buildIsolatedTransitProbeConfig(socksPort, dialers, p.allowPrivateForTest)
		},
		func(socksAddr string) (*proto.ProbeTransitResponse, error) {
			dialStart := time.Now()
			if payloadSpec.enabled {
				socksDial := func(dctx context.Context, _, targetAddr string) (net.Conn, error) {
					return dialSOCKS5(dctx, socksAddr, targetAddr)
				}
				return performTransitPayloadProbe(probeCtx, socksDial, addr, sni, alpn, payloadSpec, dialStart), nil
			}
			conn, dialErr := dialSOCKS5(probeCtx, socksAddr, addr)
			if dialErr != nil {
				return &proto.ProbeTransitResponse{
					OK:           false,
					RTTMs:        time.Since(dialStart).Milliseconds(),
					Error:        SanitizeError(dialErr),
					FailureStage: proto.TransitProbeStageHandshake,
				}, nil
			}
			defer func() { _ = conn.Close() }()
			return performTransitTLSHandshake(probeCtx, conn, sni, alpn, dialStart), nil
		},
	)
	if err != nil {
		var rtErr *probeRuntimeError
		if errors.As(err, &rtErr) {
			return &proto.ProbeTransitResponse{
				OK:           false,
				RTTMs:        time.Since(start).Milliseconds(),
				Error:        rtErr.Error(),
				FailureStage: proto.TransitProbeStageHandshake,
			}, nil
		}
		return nil, err
	}
	return resp, nil
}

func performTransitTLSHandshake(probeCtx context.Context, conn net.Conn, sni string, alpn []string, start time.Time) *proto.ProbeTransitResponse {
	if deadline, ok := probeCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	// InsecureSkipVerify is intentional: this is strictly a liveness/reachability probe
	// testing TCP + TLS 1.3 ClientHello (matching internal/ipmgmt probing semantics).
	// Zero credentials, session tokens, or user data are transmitted over this connection.
	tlsConn := tls.Client(conn, &tls.Config{
		ServerName:         sni,
		NextProtos:         alpn,
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, //nolint:gosec // liveness-only REALITY/TLS reachability probe; zero credentials/data sent
	})
	if err := tlsConn.HandshakeContext(probeCtx); err != nil {
		return &proto.ProbeTransitResponse{
			OK:           false,
			RTTMs:        time.Since(start).Milliseconds(),
			Error:        SanitizeError(err),
			FailureStage: proto.TransitProbeStageHandshake,
		}
	}
	_ = tlsConn.Close()

	return &proto.ProbeTransitResponse{
		OK:    true,
		RTTMs: time.Since(start).Milliseconds(),
	}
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

var allowedTCPTransitPrefixes = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fc00::/7"),
}

var ipv4BroadcastAddr = netip.AddrFrom4([4]byte{255, 255, 255, 255})

func validateTCPTransitTargetIP(raw string, allowPrivateForTest bool) (netip.Addr, error) {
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
	if ip.Is4In6() {
		return netip.Addr{}, fmt.Errorf("%w: IPv4-mapped IPv6 address is forbidden", ErrInvalidTransitProbeRequest)
	}
	if isDisallowedSpecialTCPIP(ip) {
		return netip.Addr{}, fmt.Errorf("%w: unspecified, link-local, multicast, or broadcast target_ip is forbidden", ErrInvalidTransitProbeRequest)
	}
	if !allowPrivateForTest && (ip.IsLoopback() || !isAllowedTCPTransitOverlayIP(ip)) {
		return netip.Addr{}, fmt.Errorf("%w: tcp transit target_ip must be a private overlay IP (RFC 1918, CGNAT, or ULA)", ErrInvalidTransitProbeRequest)
	}
	return ip, nil
}

func isDisallowedSpecialTCPIP(ip netip.Addr) bool {
	return ip.IsUnspecified() ||
		ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip == ipv4BroadcastAddr
}

func isAllowedTCPTransitOverlayIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" || ip.Is4In6() {
		return false
	}
	for _, prefix := range allowedTCPTransitPrefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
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
