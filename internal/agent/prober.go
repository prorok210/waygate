package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
)

const (
	// DefaultProbeTimeoutSec is used when ProbeUpstreamRequest.TimeoutSec is 0.
	DefaultProbeTimeoutSec = 8

	// DefaultProbeURL is the default egress IP probe target when ProbeURL is omitted.
	DefaultProbeURL = "https://api.ipify.org"

	defaultMaxConcurrentProbes = 4
	defaultProbeDNSTimeout     = 3 * time.Second
	maxOutboundJSONBytes       = 256 << 10 // 256 KiB
	maxDialerChainLen          = 16
	maxProbeBodyBytes          = 4096
	maxProbeRedirects          = 3
	socksReadyPollInterval     = 20 * time.Millisecond
)

type lookupIPFunc func(ctx context.Context, host string) ([]netip.Addr, error)

var (
	// ErrInvalidProbeRequest indicates malformed outbound_json, invalid timeout_sec, or forbidden probe_url.
	ErrInvalidProbeRequest = errors.New("agent: invalid upstream probe request")

	// ErrProbeUnavailable indicates the isolated probe binary (xray) is unavailable on the host.
	ErrProbeUnavailable = errors.New("agent: upstream probe unavailable: xray binary not found")

	allowedProbeProtocols = map[string]struct{}{
		"vless":       {},
		"vmess":       {},
		"trojan":      {},
		"shadowsocks": {},
		"socks":       {},
		"http":        {},
		"wireguard":   {},
	}

	allowedProbeStreamNetworks = map[string]struct{}{
		"tcp":         {},
		"raw":         {},
		"ws":          {},
		"grpc":        {},
		"xhttp":       {},
		"splithttp":   {},
		"http":        {},
		"h2":          {},
		"httpupgrade": {},
		"kcp":         {},
		"quic":        {},
	}

	// Note: ::ffff:0:0/96 is intentionally omitted because Xray-core unmaps
	// IPv4-mapped addresses before CIDR matching and rejects prefix > 32.
	probeBlockedCIDRs = []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.88.99.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/96",
		"::ffff:0:0:0/96",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2002::/16",
		"fc00::/7",
		"fe80::/10",
		"fec0::/10",
		"ff00::/8",
	}
)

// ProbeProcess represents a running isolated probe process.
// Implementations must ensure Kill unblocks any in-progress Wait call.
type ProbeProcess interface {
	Kill() error
	Wait() error
}

// ProbeProcessLauncher starts an isolated Xray instance using the supplied temp config path
// and expected local SOCKS5 address (127.0.0.1:<port>).
type ProbeProcessLauncher interface {
	Start(ctx context.Context, configPath string, socksAddr string) (ProbeProcess, error)
}

// ProbeAvailabilityChecker is an optional interface implemented by ProbeProcessLauncher
// implementations that can report whether the underlying xray binary is present on the host.
type ProbeAvailabilityChecker interface {
	Available() bool
}

// ExecProbeLauncher starts a real native xray binary in an isolated temp directory.
type ExecProbeLauncher struct {
	XrayBin  string
	CoresDir string
}

func (l *ExecProbeLauncher) effectiveXrayBin() string {
	if l == nil {
		return "xray"
	}
	if strings.TrimSpace(l.CoresDir) != "" {
		if managed, ok := ResolveManagedXrayBinary(l.CoresDir); ok {
			return managed
		}
	}
	bin := strings.TrimSpace(l.XrayBin)
	if bin == "" {
		return "xray"
	}
	return bin
}

// Available reports whether the managed or configured xray binary can be resolved as an executable on the host.
func (l *ExecProbeLauncher) Available() bool {
	if l == nil {
		return false
	}
	bin := l.effectiveXrayBin()
	if validateExecutableToken(bin) != nil {
		return false
	}
	_, err := exec.LookPath(bin)
	return err == nil
}

type execProbeProcess struct {
	cmd *exec.Cmd
}

func (p *execProbeProcess) Kill() error {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	return killProbeProcessGroup(p.cmd)
}

func killProbeProcessGroup(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if pid := cmd.Process.Pid; pid > 0 {
		err := syscall.Kill(-pid, syscall.SIGKILL)
		if err == nil || errors.Is(err, syscall.ESRCH) {
			return nil
		}
	}
	err := cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (p *execProbeProcess) Wait() error {
	if p == nil || p.cmd == nil {
		return nil
	}
	return p.cmd.Wait()
}

// Start launches `xray run -c <configPath>` scoped to ctx.
func (l *ExecProbeLauncher) Start(ctx context.Context, configPath string, _ string) (ProbeProcess, error) {
	bin := l.effectiveXrayBin()
	if err := validateExecutableToken(bin); err != nil {
		return nil, fmt.Errorf("agent: invalid xray binary: %w", err)
	}
	cleanCfg, err := validateFilePath(configPath)
	if err != nil {
		return nil, err
	}
	if err := checkNoSymlinkPath(cleanCfg, false); err != nil {
		return nil, err
	}

	var cmd *exec.Cmd
	err = safeio.RetryTextFileBusy(ctx, func() error {
		//nolint:gosec // G204: bin and cleanCfg are validated via validateExecutableToken, validateFilePath, and checkNoSymlinkPath
		candidate := exec.CommandContext(ctx, bin, "run", "-c", cleanCfg)
		candidate.Dir = filepath.Dir(cleanCfg)
		candidate.Env = buildCoreChildEnv(os.Environ())
		candidate.Stdout = io.Discard
		candidate.Stderr = io.Discard
		candidate.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		candidate.Cancel = func() error {
			return killProbeProcessGroup(candidate)
		}
		if startErr := candidate.Start(); startErr != nil {
			return startErr
		}
		cmd = candidate
		return nil
	})
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %w", ErrProbeUnavailable, err)
		}
		return nil, fmt.Errorf("agent: start isolated xray probe process: %w", err)
	}
	return &execProbeProcess{cmd: cmd}, nil
}

// ProberConfig configures the isolated on-demand upstream prober.
type ProberConfig struct {
	Launcher            ProbeProcessLauncher
	DefaultProbeURL     string
	TempBaseDir         string
	MaxConcurrent       int
	AllowPrivateTargets bool        // Strictly for unit tests against local httptest servers; never expose via API.
	HTTPClientTLSConfig *tls.Config // Optional TLS config for HTTPS test targets.
	LookupIP            func(ctx context.Context, host string) ([]netip.Addr, error)
}

// Prober executes isolated on-demand upstream probes through a temporary local Xray
// SOCKS5 process without ever touching the active Xray configuration.
type Prober struct {
	launcher            ProbeProcessLauncher
	defaultProbeURL     string
	tempBaseDir         string
	allowPrivateTargets bool
	httpTLSConfig       *tls.Config
	lookupIP            func(ctx context.Context, host string) ([]netip.Addr, error)
	sem                 chan struct{}
}

var defaultProbeLookupIP = safeio.DefaultProbeLookupIP

// NewProber constructs a Prober with safe defaults.
func NewProber(cfg ProberConfig) (*Prober, error) {
	launcher := cfg.Launcher
	if launcher == nil {
		launcher = &ExecProbeLauncher{XrayBin: "xray"}
	}
	defaultURL := strings.TrimSpace(cfg.DefaultProbeURL)
	if defaultURL == "" {
		defaultURL = DefaultProbeURL
	}
	if _, err := ValidateProbeURL(defaultURL, cfg.AllowPrivateTargets); err != nil {
		return nil, fmt.Errorf("%w: default probe URL: %w", ErrInvalidProbeRequest, err)
	}
	maxConc := cfg.MaxConcurrent
	if maxConc <= 0 {
		maxConc = defaultMaxConcurrentProbes
	}
	var tlsCfg *tls.Config
	if cfg.HTTPClientTLSConfig != nil {
		tlsCfg = cfg.HTTPClientTLSConfig.Clone()
	}
	lookupIP := cfg.LookupIP
	if lookupIP == nil {
		lookupIP = defaultProbeLookupIP
	}
	return &Prober{
		launcher:            launcher,
		defaultProbeURL:     defaultURL,
		tempBaseDir:         cfg.TempBaseDir,
		allowPrivateTargets: cfg.AllowPrivateTargets,
		httpTLSConfig:       tlsCfg,
		lookupIP:            lookupIP,
		sem:                 make(chan struct{}, maxConc),
	}, nil
}

// Available reports whether the prober's underlying runtime (e.g. xray binary) is available.
func (p *Prober) Available() bool {
	if p == nil || p.launcher == nil {
		return false
	}
	if checker, ok := p.launcher.(ProbeAvailabilityChecker); ok {
		return checker.Available()
	}
	return true
}

// Probe validates req, creates a 0700 temp dir with a 0600 isolated Xray config, starts
// a temp process with a local ephemeral SOCKS5 inbound, issues the probe HTTP GET through
// pure-Go SOCKS5, and unconditionally kills the process and deletes the temp dir before returning.
//
// Validation errors wrap ErrInvalidProbeRequest (for HTTP 400). Missing xray binary wraps
// ErrProbeUnavailable (for HTTP 503). Probe execution failures (connection error, timeout,
// non-2xx/3xx status) return a structured ProbeUpstreamResponse with nil error.
func (p *Prober) Probe(ctx context.Context, req proto.ProbeUpstreamRequest) (proto.ProbeUpstreamResponse, error) {
	outboundObj, dialerObjs, parsedURL, timeout, err := p.prepareProbeRequest(req)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}
	if !p.Available() {
		return proto.ProbeUpstreamResponse{}, ErrProbeUnavailable
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Bound concurrent temp xray probe processes.
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-probeCtx.Done():
		return proto.ProbeUpstreamResponse{
			OK:    false,
			Error: "probe timed out waiting for concurrency slot",
		}, nil
	}

	if !p.allowPrivateTargets {
		pinnedOutbound, pinErr := p.resolveAndPinOutbound(probeCtx, outboundObj)
		if pinErr != nil {
			return proto.ProbeUpstreamResponse{}, pinErr
		}
		outboundObj = pinnedOutbound

		pinnedDialers, dialerPinErr := resolveAndPinOutboundChain(probeCtx, p.lookupIP, dialerObjs, ErrInvalidProbeRequest)
		if dialerPinErr != nil {
			return proto.ProbeUpstreamResponse{}, dialerPinErr
		}
		dialerObjs = pinnedDialers
	}

	return p.runIsolatedProbe(probeCtx, outboundObj, dialerObjs, parsedURL.String(), timeout)
}

func (p *Prober) prepareProbeRequest(req proto.ProbeUpstreamRequest) (map[string]any, []map[string]any, *url.URL, time.Duration, error) {
	outboundObj, err := parseAndValidateOutboundJSON(req.OutboundJSON, p.allowPrivateTargets)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	dialerObjs, err := validateOutboundChainWithSentinel(req.DialerChainJSON, p.allowPrivateTargets, ErrInvalidProbeRequest)
	if err != nil {
		return nil, nil, nil, 0, err
	}

	timeoutSec := req.TimeoutSec
	if timeoutSec == 0 {
		timeoutSec = DefaultProbeTimeoutSec
	}
	if timeoutSec < 1 || timeoutSec > proto.MaxProbeTimeoutSec {
		return nil, nil, nil, 0, fmt.Errorf("%w: timeout_sec must be between 1 and %d", ErrInvalidProbeRequest, proto.MaxProbeTimeoutSec)
	}
	timeout := min(time.Duration(timeoutSec)*time.Second, time.Duration(proto.MaxProbeTimeoutSec)*time.Second)

	probeURL := strings.TrimSpace(req.ProbeURL)
	if probeURL == "" {
		probeURL = p.defaultProbeURL
	}
	parsedURL, err := ValidateProbeURL(probeURL, p.allowPrivateTargets)
	if err != nil {
		return nil, nil, nil, 0, fmt.Errorf("%w: %w", ErrInvalidProbeRequest, err)
	}
	return outboundObj, dialerObjs, parsedURL, timeout, nil
}

type probeRuntimeError struct {
	prefix string
	err    error
}

func (e *probeRuntimeError) Error() string {
	return e.prefix + ": " + SanitizeError(e.err)
}

func (e *probeRuntimeError) Unwrap() error {
	return e.err
}

func (p *Prober) runIsolatedProbe(
	probeCtx context.Context,
	outboundObj map[string]any,
	dialerObjs []map[string]any,
	targetURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	resp, err := withIsolatedXrayProxy(
		probeCtx,
		p.launcher,
		p.tempBaseDir,
		"waygate-probe-",
		func(port int) ([]byte, error) {
			return buildIsolatedProbeConfigWithDialers(port, outboundObj, dialerObjs, p.allowPrivateTargets)
		},
		func(socksAddr string) (proto.ProbeUpstreamResponse, error) {
			return p.executeProbeHTTP(probeCtx, socksAddr, targetURL, timeout), nil
		},
	)
	if err != nil {
		if errors.Is(err, ErrProbeUnavailable) {
			return proto.ProbeUpstreamResponse{}, err
		}
		var rtErr *probeRuntimeError
		if errors.As(err, &rtErr) {
			return proto.ProbeUpstreamResponse{
				OK:    false,
				Error: rtErr.Error(),
			}, nil
		}
		return proto.ProbeUpstreamResponse{}, err
	}
	return resp, nil
}

func withIsolatedXrayProxy[T any](
	probeCtx context.Context,
	launcher ProbeProcessLauncher,
	tempBaseDir string,
	dirPrefix string,
	buildCfg func(port int) ([]byte, error),
	fn func(socksAddr string) (T, error),
) (T, error) {
	var zero T
	tmpDir, err := mkdirTemp0700(tempBaseDir, dirPrefix)
	if err != nil {
		return zero, fmt.Errorf("agent: create probe temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	port, err := allocateLoopbackPort(probeCtx)
	if err != nil {
		return zero, fmt.Errorf("agent: allocate probe port: %w", err)
	}
	socksAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	isolatedConfigBytes, err := buildCfg(port)
	if err != nil {
		return zero, err
	}
	cfgPath := filepath.Join(tmpDir, "config.json")
	if err := writeFileAtomic0600(cfgPath, isolatedConfigBytes); err != nil {
		return zero, fmt.Errorf("agent: write isolated probe config: %w", err)
	}

	proc, err := launcher.Start(probeCtx, cfgPath, socksAddr)
	if err != nil {
		return zero, &probeRuntimeError{prefix: "failed to start isolated probe process", err: err}
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- proc.Wait()
	}()
	reaped := false
	defer func() {
		if !reaped {
			_ = proc.Kill()
			waitErr := <-waitDone
			_ = waitErr // process was intentionally killed during cleanup
			reaped = true
		}
	}()

	if err := waitForSOCKSReady(probeCtx, socksAddr, waitDone, &reaped); err != nil {
		return zero, &probeRuntimeError{prefix: "probe proxy failed to become ready", err: err}
	}
	return fn(socksAddr)
}

func (p *Prober) executeProbeHTTP(probeCtx context.Context, socksAddr, targetURL string, timeout time.Duration) proto.ProbeUpstreamResponse {
	var reqTLSConfig *tls.Config
	if p.httpTLSConfig != nil {
		reqTLSConfig = p.httpTLSConfig.Clone()
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if !strings.HasPrefix(network, "tcp") {
				return nil, fmt.Errorf("unsupported network %q for SOCKS5 probe", network)
			}
			return dialSOCKS5(dctx, socksAddr, addr)
		},
		TLSClientConfig:       reqTLSConfig,
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	defer transport.CloseIdleConnections()

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= maxProbeRedirects {
				return errors.New("too many redirects")
			}
			if _, verr := ValidateProbeURL(r.URL.String(), p.allowPrivateTargets); verr != nil {
				return errors.New("redirect target forbidden")
			}
			return nil
		},
	}

	httpReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return proto.ProbeUpstreamResponse{
			OK:    false,
			Error: "failed to build probe HTTP request",
		}
	}
	httpReq.Header.Set("User-Agent", "waygate-agent-probe/1")

	start := time.Now()
	resp, err := httpClient.Do(httpReq)
	rttMs := time.Since(start).Milliseconds()
	if err != nil {
		return proto.ProbeUpstreamResponse{
			OK:    false,
			RTTMs: rttMs,
			Error: "probe request failed: " + SanitizeError(err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyBytes))
	egressIP := extractValidIP(string(body))
	ok := resp.StatusCode >= 200 && resp.StatusCode < 400

	result := proto.ProbeUpstreamResponse{
		OK:         ok,
		RTTMs:      rttMs,
		EgressIP:   egressIP,
		StatusCode: resp.StatusCode,
	}
	if !ok {
		result.Error = fmt.Sprintf("probe endpoint returned HTTP %d", resp.StatusCode)
	}
	return result
}

func parseAndValidateOutboundJSON(raw json.RawMessage, allowPrivateTargets bool) (map[string]any, error) {
	return parseAndValidateOutboundJSONWithSentinel(raw, "outbound_json", allowPrivateTargets, ErrInvalidProbeRequest)
}

func validateOutboundChainWithSentinel(raws []json.RawMessage, allowPrivateTargets bool, sentinelErr error) ([]map[string]any, error) {
	if len(raws) > maxDialerChainLen {
		return nil, fmt.Errorf("%w: dialer_chain_json exceeds maximum length of %d", sentinelErr, maxDialerChainLen)
	}
	if len(raws) == 0 {
		return nil, nil
	}
	dialers := make([]map[string]any, 0, len(raws))
	for i, raw := range raws {
		obj, err := parseAndValidateOutboundJSONWithSentinel(raw, fmt.Sprintf("dialer_chain_json[%d]", i), allowPrivateTargets, sentinelErr)
		if err != nil {
			return nil, err
		}
		dialers = append(dialers, obj)
	}
	return dialers, nil
}

func parseAndValidateOutboundJSONWithSentinel(raw json.RawMessage, fieldLabel string, allowPrivateTargets bool, sentinelErr error) (map[string]any, error) {
	obj, err := decodeOutboundJSONObject(raw, fieldLabel, sentinelErr)
	if err != nil {
		return nil, err
	}
	protoLower, err := normalizeAndValidateOutboundProtocol(obj, fieldLabel, sentinelErr)
	if err != nil {
		return nil, err
	}
	if key, found := findForbiddenProxyChainKey(obj); found {
		return nil, fmt.Errorf("%w: %s must not contain forbidden key %q", sentinelErr, fieldLabel, SanitizeText(key, 64))
	}
	if err := validateOutboundStreamNetwork(obj); err != nil {
		return nil, fmt.Errorf("%w: %w", sentinelErr, err)
	}
	if _, _, _, err := lookupMapKeyCI(obj, "tag"); err != nil {
		return nil, fmt.Errorf("%w: %w", sentinelErr, err)
	}
	if !allowPrivateTargets {
		if err := validateOutboundDestinations(protoLower, obj); err != nil {
			return nil, fmt.Errorf("%w: %w", sentinelErr, err)
		}
	}
	return obj, nil
}

func decodeOutboundJSONObject(raw json.RawMessage, fieldLabel string, sentinelErr error) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: %s is required", sentinelErr, fieldLabel)
	}
	if len(trimmed) > maxOutboundJSONBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", sentinelErr, fieldLabel, maxOutboundJSONBytes)
	}
	if trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, fmt.Errorf("%w: %s must be a valid JSON object", sentinelErr, fieldLabel)
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil || len(obj) == 0 {
		return nil, fmt.Errorf("%w: %s must be a non-empty JSON object", sentinelErr, fieldLabel)
	}
	return obj, nil
}

func normalizeAndValidateOutboundProtocol(obj map[string]any, fieldLabel string, sentinelErr error) (string, error) {
	protoKey, rawProto, foundProto, err := lookupMapKeyCI(obj, "protocol")
	if err != nil {
		return "", fmt.Errorf("%w: %w", sentinelErr, err)
	}
	protoVal, ok := rawProto.(string)
	if !foundProto || !ok || strings.TrimSpace(protoVal) == "" || strings.TrimSpace(protoVal) != protoVal || containsControl(protoVal) || len(protoVal) > 32 {
		return "", fmt.Errorf("%w: %s must specify a valid protocol string", sentinelErr, fieldLabel)
	}
	protoLower := strings.ToLower(protoVal)
	if _, allowed := allowedProbeProtocols[protoLower]; !allowed {
		return "", fmt.Errorf("%w: unsupported outbound protocol %q", sentinelErr, SanitizeText(protoVal, 32))
	}
	if protoKey != "protocol" {
		delete(obj, protoKey)
	}
	obj["protocol"] = protoLower
	return protoLower, nil
}

func validateOutboundStreamNetwork(obj map[string]any) error {
	_, rawStream, foundStream, err := lookupMapKeyCI(obj, "streamSettings")
	if err != nil {
		return err
	}
	if !foundStream || rawStream == nil {
		return nil
	}
	stream, ok := rawStream.(map[string]any)
	if !ok {
		return errors.New("outbound streamSettings must be an object")
	}
	netKey, rawNet, foundNet, err := lookupMapKeyCI(stream, "network")
	if err != nil {
		return err
	}
	if !foundNet || rawNet == nil {
		return nil
	}
	netVal, ok := rawNet.(string)
	if !ok {
		return errors.New("outbound streamSettings.network must be a string")
	}
	if netVal == "" {
		return nil
	}
	if strings.TrimSpace(netVal) != netVal || containsControl(netVal) || len(netVal) > 32 {
		return errors.New("outbound streamSettings.network is malformed")
	}
	netLower := strings.ToLower(netVal)
	if _, allowed := allowedProbeStreamNetworks[netLower]; !allowed {
		return fmt.Errorf("unsupported outbound streamSettings.network %q", SanitizeText(netVal, 32))
	}
	if netKey != "network" {
		delete(stream, netKey)
	}
	stream["network"] = netLower
	return nil
}

func lookupMapKeyCI(m map[string]any, target string) (string, any, bool, error) {
	var (
		matchedKey string
		matchedVal any
		found      bool
	)
	for k, v := range m {
		if strings.EqualFold(k, target) {
			if found {
				return "", nil, false, fmt.Errorf("duplicate case-insensitive key %q", target)
			}
			matchedKey = k
			matchedVal = v
			found = true
		}
	}
	return matchedKey, matchedVal, found, nil
}

func validateOutboundDestinations(protocol string, obj map[string]any) error {
	_, rawSettings, foundSettings, err := lookupMapKeyCI(obj, "settings")
	if err != nil {
		return err
	}
	settings, ok := rawSettings.(map[string]any)
	if !foundSettings || !ok || len(settings) == 0 {
		return errors.New("outbound settings object is required")
	}

	hosts, err := extractProtocolDestinationHosts(protocol, settings)
	if err != nil {
		return err
	}
	for _, h := range hosts {
		if err := validatePublicDestinationHost(h); err != nil {
			return err
		}
	}
	return nil
}

func extractProtocolDestinationHosts(protocol string, settings map[string]any) ([]string, error) {
	switch protocol {
	case "vless", "vmess":
		return extractListAndFlatHosts(settings, "vnext", protocol)
	case "trojan", "shadowsocks", "socks", "http":
		return extractListAndFlatHosts(settings, "servers", protocol)
	case "wireguard":
		return extractWireGuardPeerHosts(settings)
	default:
		return nil, fmt.Errorf("unsupported outbound protocol %q", protocol)
	}
}

func extractListAndFlatHosts(settings map[string]any, listKey, protocol string) ([]string, error) {
	listHosts, hasList, err := extractSettingsAddressList(settings, listKey)
	if err != nil {
		return nil, err
	}
	flatHost, hasFlat, err := extractSettingsFlatAddress(settings)
	if err != nil {
		return nil, err
	}
	var hosts []string
	if hasList {
		hosts = append(hosts, listHosts...)
	}
	if hasFlat {
		hosts = append(hosts, flatHost)
	}
	if len(hosts) == 0 {
		return nil, fmt.Errorf("%s outbound settings must specify %s[].address", protocol, listKey)
	}
	return hosts, nil
}

func extractSettingsAddressList(settings map[string]any, listKey string) ([]string, bool, error) {
	_, rawList, found, err := lookupMapKeyCI(settings, listKey)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	items, ok := rawList.([]any)
	if !ok || len(items) == 0 {
		return nil, true, fmt.Errorf("outbound settings.%s must be a non-empty array", listKey)
	}
	hosts := make([]string, 0, len(items))
	for i, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, true, fmt.Errorf("outbound settings.%s[%d] must be an object", listKey, i)
		}
		_, rawAddr, hasAddr, err := lookupMapKeyCI(entry, "address")
		if err != nil {
			return nil, true, err
		}
		addr, ok := rawAddr.(string)
		if !hasAddr || !ok || strings.TrimSpace(addr) == "" {
			return nil, true, fmt.Errorf("outbound settings.%s[%d].address must be a non-empty string", listKey, i)
		}
		hosts = append(hosts, addr)
	}
	return hosts, true, nil
}

func extractSettingsFlatAddress(settings map[string]any) (string, bool, error) {
	_, rawAddr, found, err := lookupMapKeyCI(settings, "address")
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, nil
	}
	addr, ok := rawAddr.(string)
	if !ok || strings.TrimSpace(addr) == "" {
		return "", true, errors.New("outbound settings.address must be a non-empty string")
	}
	return addr, true, nil
}

func extractWireGuardPeerHosts(settings map[string]any) ([]string, error) {
	_, rawPeers, found, err := lookupMapKeyCI(settings, "peers")
	if err != nil {
		return nil, err
	}
	peers, ok := rawPeers.([]any)
	if !found || !ok || len(peers) == 0 {
		return nil, errors.New("wireguard outbound settings.peers must be a non-empty array")
	}
	hosts := make([]string, 0, len(peers))
	for i, item := range peers {
		host, err := extractWireGuardPeerHost(item, i)
		if err != nil {
			return nil, err
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

func extractWireGuardPeerHost(item any, idx int) (string, error) {
	peer, ok := item.(map[string]any)
	if !ok {
		return "", fmt.Errorf("wireguard outbound settings.peers[%d] must be an object", idx)
	}
	_, rawEndpoint, hasEndpoint, err := lookupMapKeyCI(peer, "endpoint")
	if err != nil {
		return "", err
	}
	ep, ok := rawEndpoint.(string)
	if !hasEndpoint || !ok || strings.TrimSpace(ep) == "" || strings.TrimSpace(ep) != ep || containsControl(ep) {
		return "", fmt.Errorf("wireguard outbound settings.peers[%d].endpoint must be a valid host:port", idx)
	}
	host, portStr, err := net.SplitHostPort(ep)
	if err != nil || host == "" {
		return "", fmt.Errorf("wireguard outbound settings.peers[%d].endpoint must be host:port", idx)
	}
	if _, err := parseStrictPort(portStr); err != nil {
		return "", fmt.Errorf("wireguard outbound settings.peers[%d].endpoint: %w", idx, err)
	}
	return host, nil
}

func validatePublicDestinationHost(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || containsControl(trimmed) {
		return errors.New("outbound destination host is empty or malformed")
	}
	host := trimmed
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
		if host == "" {
			return errors.New("empty bracketed outbound destination host")
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return errors.New("invalid bracketed IPv6 outbound destination")
		}
		if ip.Zone() != "" {
			return errors.New("zoned IP outbound destination is forbidden")
		}
		if !isAllowedPublicProbeIP(ip) {
			return errors.New("private, loopback, or reserved outbound IP destination is forbidden")
		}
		return nil
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return errors.New("zoned IP outbound destination is forbidden")
		}
		if !isAllowedPublicProbeIP(ip) {
			return errors.New("private, loopback, or reserved outbound IP destination is forbidden")
		}
		return nil
	}
	if strings.ContainsAny(host, ":%/") {
		return errors.New("invalid outbound destination host literal")
	}
	lowerHost := strings.TrimSuffix(strings.ToLower(host), ".")
	if err := validatePublicFQDN(lowerHost); err != nil {
		return err
	}
	return nil
}

func isForbiddenOutboundKey(k string) bool {
	trimmed := strings.TrimSpace(k)
	return strings.EqualFold(trimmed, "proxySettings") ||
		strings.EqualFold(trimmed, "dialerProxy") ||
		strings.EqualFold(trimmed, "downloadSettings") ||
		strings.EqualFold(trimmed, "certificateFile") ||
		strings.EqualFold(trimmed, "keyFile") ||
		strings.EqualFold(trimmed, "masterKeyLog") ||
		strings.EqualFold(trimmed, "dsSettings")
}

func findForbiddenProxyChainKey(v any) (string, bool) {
	switch cur := v.(type) {
	case map[string]any:
		for k, val := range cur {
			if isForbiddenOutboundKey(k) {
				return k, true
			}
			if badKey, found := findForbiddenProxyChainKey(val); found {
				return badKey, true
			}
		}
	case []any:
		for _, item := range cur {
			if badKey, found := findForbiddenProxyChainKey(item); found {
				return badKey, true
			}
		}
	}
	return "", false
}

func cloneJSONValue(v any) any {
	switch cur := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(cur))
		for k, val := range cur {
			out[k] = cloneJSONValue(val)
		}
		return out
	case []any:
		out := make([]any, len(cur))
		for i, item := range cur {
			out[i] = cloneJSONValue(item)
		}
		return out
	default:
		return cur
	}
}

type outboundHostPinner struct {
	lookupIP        lookupIPFunc
	sentinelErr     error
	cache           map[string]netip.Addr
	firstPinnedHost string
}

func (p *Prober) resolveAndPinOutbound(ctx context.Context, outboundObj map[string]any) (map[string]any, error) {
	return resolveAndPinOutboundWithLookup(ctx, outboundObj, p.lookupIP, ErrInvalidProbeRequest)
}

func resolveAndPinOutboundChain(ctx context.Context, lookupIP lookupIPFunc, dialers []map[string]any, sentinelErr error) ([]map[string]any, error) {
	if len(dialers) == 0 {
		return nil, nil
	}
	pinned := make([]map[string]any, 0, len(dialers))
	for _, d := range dialers {
		p, err := resolveAndPinOutboundWithLookup(ctx, d, lookupIP, sentinelErr)
		if err != nil {
			return nil, err
		}
		pinned = append(pinned, p)
	}
	return pinned, nil
}

func resolveAndPinOutboundWithLookup(ctx context.Context, outboundObj map[string]any, lookupIP lookupIPFunc, sentinelErr error) (map[string]any, error) {
	cloned, ok := cloneJSONValue(outboundObj).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: outbound must be a JSON object", sentinelErr)
	}

	protoLower, settingsKey, settings, err := extractOutboundProtoAndSettings(cloned, sentinelErr)
	if err != nil {
		return nil, err
	}
	if lookupIP == nil {
		lookupIP = defaultProbeLookupIP
	}

	pinner := &outboundHostPinner{
		lookupIP:    lookupIP,
		sentinelErr: sentinelErr,
		cache:       make(map[string]netip.Addr),
	}
	if err := pinner.pinProtocolSettings(ctx, protoLower, settings); err != nil {
		return nil, err
	}
	cloned[settingsKey] = settings

	if pinner.firstPinnedHost != "" {
		if err := preservePinnedHostHeaders(cloned, pinner.firstPinnedHost); err != nil {
			return nil, fmt.Errorf("%w: %w", sentinelErr, err)
		}
	}
	return cloned, nil
}

func extractOutboundProtoAndSettings(cloned map[string]any, sentinelErr error) (string, string, map[string]any, error) {
	_, rawProto, foundProto, err := lookupMapKeyCI(cloned, "protocol")
	if err != nil {
		return "", "", nil, fmt.Errorf("%w: %w", sentinelErr, err)
	}
	protoStr, ok := rawProto.(string)
	if !foundProto || !ok {
		return "", "", nil, fmt.Errorf("%w: outbound protocol is required", sentinelErr)
	}

	settingsKey, rawSettings, foundSettings, err := lookupMapKeyCI(cloned, "settings")
	if err != nil {
		return "", "", nil, fmt.Errorf("%w: %w", sentinelErr, err)
	}
	settings, ok := rawSettings.(map[string]any)
	if !foundSettings || !ok {
		return "", "", nil, fmt.Errorf("%w: outbound settings object is required", sentinelErr)
	}
	return strings.ToLower(strings.TrimSpace(protoStr)), settingsKey, settings, nil
}

func (hp *outboundHostPinner) pinProtocolSettings(ctx context.Context, protoLower string, settings map[string]any) error {
	switch protoLower {
	case "vless", "vmess":
		if err := hp.pinAddressList(ctx, settings, "vnext"); err != nil {
			return err
		}
		return hp.pinFlatAddress(ctx, settings)
	case "trojan", "shadowsocks", "socks", "http":
		if err := hp.pinAddressList(ctx, settings, "servers"); err != nil {
			return err
		}
		return hp.pinFlatAddress(ctx, settings)
	case "wireguard":
		return hp.pinWireGuardPeers(ctx, settings)
	default:
		return fmt.Errorf("%w: unsupported outbound protocol %q", hp.sentinelErr, SanitizeText(protoLower, 32))
	}
}

func (hp *outboundHostPinner) resolveHost(ctx context.Context, raw string) (string, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || containsControl(trimmed) {
		return "", false, fmt.Errorf("%w: outbound destination host is empty or malformed", hp.sentinelErr)
	}
	// Literal IPv4/IPv6 (bracketed or bare) needs no DNS lookup; re-verify public IP policy.
	unbracketed := trimmed
	if strings.HasPrefix(unbracketed, "[") && strings.HasSuffix(unbracketed, "]") {
		unbracketed = unbracketed[1 : len(unbracketed)-1]
	}
	if ip, perr := netip.ParseAddr(unbracketed); perr == nil {
		if ip.Zone() != "" || !isAllowedPublicProbeIP(ip) {
			return "", false, fmt.Errorf("%w: private, loopback, or reserved outbound IP destination is forbidden", hp.sentinelErr)
		}
		return raw, false, nil
	}

	origHost := strings.TrimSuffix(trimmed, ".")
	lookupKey := strings.ToLower(origHost)
	if err := validatePublicFQDN(lookupKey); err != nil {
		return "", false, fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}

	chosen, err := hp.lookupAndValidateHost(ctx, lookupKey)
	if err != nil {
		return "", false, err
	}
	if hp.firstPinnedHost == "" {
		hp.firstPinnedHost = origHost
	}
	return chosen.String(), true, nil
}

func (hp *outboundHostPinner) lookupAndValidateHost(ctx context.Context, lookupKey string) (netip.Addr, error) {
	if cached, ok := hp.cache[lookupKey]; ok {
		return cached, nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, defaultProbeDNSTimeout)
	ips, lerr := hp.lookupIP(lookupCtx, lookupKey)
	cancel()
	if lerr != nil || len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: outbound destination hostname resolution failed", hp.sentinelErr)
	}
	for _, ip := range ips {
		if !ip.IsValid() || ip.Zone() != "" || !isAllowedPublicProbeIP(ip) {
			return netip.Addr{}, fmt.Errorf("%w: outbound destination resolved to private, loopback, or reserved IP", hp.sentinelErr)
		}
	}
	chosen := ips[0].Unmap()
	hp.cache[lookupKey] = chosen
	return chosen, nil
}

func (hp *outboundHostPinner) pinAddressList(ctx context.Context, settings map[string]any, listKey string) error {
	actualListKey, rawList, found, err := lookupMapKeyCI(settings, listKey)
	if err != nil {
		return fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}
	if !found {
		return nil
	}
	items, ok := rawList.([]any)
	if !ok {
		return fmt.Errorf("%w: outbound settings.%s must be an array", hp.sentinelErr, listKey)
	}
	for i, item := range items {
		if err := hp.pinAddressEntry(ctx, item, listKey, i); err != nil {
			return err
		}
	}
	settings[actualListKey] = items
	return nil
}

func (hp *outboundHostPinner) pinAddressEntry(ctx context.Context, item any, listKey string, idx int) error {
	entry, ok := item.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: outbound settings.%s[%d] must be an object", hp.sentinelErr, listKey, idx)
	}
	addrKey, rawAddr, hasAddr, err := lookupMapKeyCI(entry, "address")
	if err != nil {
		return fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}
	addr, ok := rawAddr.(string)
	if !hasAddr || !ok {
		return fmt.Errorf("%w: outbound settings.%s[%d].address must be a string", hp.sentinelErr, listKey, idx)
	}
	pinnedAddr, pinned, err := hp.resolveHost(ctx, addr)
	if err != nil {
		return err
	}
	if pinned {
		entry[addrKey] = pinnedAddr
	}
	return nil
}

func (hp *outboundHostPinner) pinFlatAddress(ctx context.Context, settings map[string]any) error {
	addrKey, rawAddr, found, err := lookupMapKeyCI(settings, "address")
	if err != nil {
		return fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}
	if !found {
		return nil
	}
	addr, ok := rawAddr.(string)
	if !ok {
		return fmt.Errorf("%w: outbound settings.address must be a string", hp.sentinelErr)
	}
	pinnedAddr, pinned, err := hp.resolveHost(ctx, addr)
	if err != nil {
		return err
	}
	if pinned {
		settings[addrKey] = pinnedAddr
	}
	return nil
}

func (hp *outboundHostPinner) pinWireGuardPeers(ctx context.Context, settings map[string]any) error {
	peersKey, rawPeers, found, err := lookupMapKeyCI(settings, "peers")
	if err != nil {
		return fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}
	peers, ok := rawPeers.([]any)
	if !found || !ok || len(peers) == 0 {
		return fmt.Errorf("%w: wireguard outbound settings.peers must be a non-empty array", hp.sentinelErr)
	}
	for i, item := range peers {
		if err := hp.pinOneWireGuardPeer(ctx, item, i); err != nil {
			return err
		}
	}
	settings[peersKey] = peers
	return nil
}

func (hp *outboundHostPinner) pinOneWireGuardPeer(ctx context.Context, item any, idx int) error {
	peer, ok := item.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: wireguard outbound settings.peers[%d] must be an object", hp.sentinelErr, idx)
	}
	epKey, rawEndpoint, hasEndpoint, err := lookupMapKeyCI(peer, "endpoint")
	if err != nil {
		return fmt.Errorf("%w: %w", hp.sentinelErr, err)
	}
	ep, ok := rawEndpoint.(string)
	if !hasEndpoint || !ok {
		return fmt.Errorf("%w: wireguard outbound settings.peers[%d].endpoint must be a string", hp.sentinelErr, idx)
	}
	host, portStr, err := net.SplitHostPort(ep)
	if err != nil || host == "" {
		return fmt.Errorf("%w: wireguard outbound settings.peers[%d].endpoint must be host:port", hp.sentinelErr, idx)
	}
	pinnedAddr, pinned, err := hp.resolveHost(ctx, host)
	if err != nil {
		return err
	}
	if pinned {
		peer[epKey] = net.JoinHostPort(pinnedAddr, portStr)
	}
	return nil
}

func preservePinnedHostHeaders(outbound map[string]any, origHost string) error {
	streamKey, rawStream, foundStream, err := lookupMapKeyCI(outbound, "streamSettings")
	if err != nil || !foundStream || rawStream == nil {
		return err
	}
	stream, ok := rawStream.(map[string]any)
	if !ok {
		return errors.New("outbound streamSettings must be an object")
	}

	security, err := lookupLowerStringField(stream, "security")
	if err != nil {
		return err
	}
	network, err := lookupLowerStringField(stream, "network")
	if err != nil {
		return err
	}

	if err := ensureNestedStringField(stream, "tlsSettings", "serverName", origHost, security == "tls"); err != nil {
		return err
	}
	if err := ensureNestedStringField(stream, "realitySettings", "serverName", origHost, security == "reality"); err != nil {
		return err
	}
	if err := preserveWSHostHeader(stream, network, origHost); err != nil {
		return err
	}
	if err := ensureNestedStringField(stream, "xhttpSettings", "host", origHost, network == "xhttp"); err != nil {
		return err
	}
	if err := ensureNestedStringField(stream, "splithttpSettings", "host", origHost, network == "splithttp"); err != nil {
		return err
	}
	if err := ensureNestedStringField(stream, "httpupgradeSettings", "host", origHost, network == "httpupgrade"); err != nil {
		return err
	}
	if err := preserveHTTP2HostHeader(stream, network, origHost); err != nil {
		return err
	}
	if err := ensureNestedStringField(stream, "grpcSettings", "authority", origHost, network == "grpc"); err != nil {
		return err
	}

	outbound[streamKey] = stream
	return nil
}

func lookupLowerStringField(m map[string]any, key string) (string, error) {
	_, raw, found, err := lookupMapKeyCI(m, key)
	if err != nil || !found {
		return "", err
	}
	if s, ok := raw.(string); ok {
		return strings.ToLower(strings.TrimSpace(s)), nil
	}
	return "", nil
}

func getOrCreateSubObject(parent map[string]any, subObjKey string, createIfMissing bool) (string, map[string]any, bool, error) {
	actualSubKey, rawSub, foundSub, err := lookupMapKeyCI(parent, subObjKey)
	if err != nil {
		return "", nil, false, err
	}
	if !foundSub || rawSub == nil {
		if !createIfMissing {
			return "", nil, false, nil
		}
		return subObjKey, make(map[string]any), true, nil
	}
	sub, ok := rawSub.(map[string]any)
	if !ok {
		return "", nil, false, fmt.Errorf("streamSettings.%s must be an object", subObjKey)
	}
	return actualSubKey, sub, true, nil
}

func ensureNestedStringField(parent map[string]any, subObjKey, fieldName, fallback string, createIfMissing bool) error {
	actualSubKey, sub, ok, err := getOrCreateSubObject(parent, subObjKey, createIfMissing)
	if err != nil || !ok {
		return err
	}
	actualFieldKey, rawVal, foundField, err := lookupMapKeyCI(sub, fieldName)
	if err != nil {
		return err
	}
	if foundField {
		if s, ok := rawVal.(string); ok && strings.TrimSpace(s) != "" {
			return nil
		}
		if actualFieldKey != fieldName {
			delete(sub, actualFieldKey)
		}
	}
	sub[fieldName] = fallback
	parent[actualSubKey] = sub
	return nil
}

func preserveWSHostHeader(stream map[string]any, network, origHost string) error {
	wsKey, ws, ok, err := getOrCreateSubObject(stream, "wsSettings", network == "ws")
	if err != nil || !ok {
		return err
	}
	wsHostKey, rawHost, foundWSHost, err := lookupMapKeyCI(ws, "host")
	if err != nil {
		return err
	}
	hasExplicit, err := hasExplicitWSHost(ws, foundWSHost, rawHost)
	if err != nil {
		return err
	}
	if !hasExplicit {
		if foundWSHost && wsHostKey != "host" {
			delete(ws, wsHostKey)
		}
		ws["host"] = origHost
	}
	stream[wsKey] = ws
	return nil
}

func hasExplicitWSHost(ws map[string]any, foundWSHost bool, rawHost any) (bool, error) {
	if foundWSHost {
		if s, ok := rawHost.(string); ok && strings.TrimSpace(s) != "" {
			return true, nil
		}
	}
	_, rawHeaders, found, err := lookupMapKeyCI(ws, "headers")
	if err != nil || !found {
		return false, err
	}
	headers, ok := rawHeaders.(map[string]any)
	if !ok {
		return false, nil
	}
	_, rawHdrHost, foundHost, err := lookupMapKeyCI(headers, "Host")
	if err != nil || !foundHost {
		return false, err
	}
	s, ok := rawHdrHost.(string)
	return ok && strings.TrimSpace(s) != "", nil
}

func preserveHTTP2HostHeader(stream map[string]any, network, origHost string) error {
	httpKey, hs, ok, err := getOrCreateSubObject(stream, "httpSettings", network == "http" || network == "h2")
	if err != nil || !ok {
		return err
	}
	httpHostKey, rawHost, foundHTTPHost, err := lookupMapKeyCI(hs, "host")
	if err != nil {
		return err
	}
	if !foundHTTPHost || !hasNonEmptyHTTPHost(rawHost) {
		if foundHTTPHost && httpHostKey != "host" {
			delete(hs, httpHostKey)
		}
		hs["host"] = []any{origHost}
	}
	stream[httpKey] = hs
	return nil
}

func hasNonEmptyHTTPHost(rawHost any) bool {
	switch hv := rawHost.(type) {
	case []any:
		for _, item := range hv {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				return true
			}
		}
	case string:
		return strings.TrimSpace(hv) != ""
	}
	return false
}

func enforceWireGuardNoKernelTun(candidate map[string]any) error {
	_, rawProto, foundProto, err := lookupMapKeyCI(candidate, "protocol")
	if err != nil {
		return err
	}
	protoStr, ok := rawProto.(string)
	if !foundProto || !ok || !strings.EqualFold(strings.TrimSpace(protoStr), "wireguard") {
		return nil
	}
	settingsKey, rawSettings, foundSettings, err := lookupMapKeyCI(candidate, "settings")
	if err != nil {
		return err
	}
	var settings map[string]any
	if !foundSettings {
		settingsKey = "settings"
		settings = make(map[string]any)
	} else {
		settings, ok = rawSettings.(map[string]any)
		if !ok {
			return errors.New("wireguard outbound settings must be an object")
		}
	}
	existingKey, _, foundKey, err := lookupMapKeyCI(settings, "noKernelTun")
	if err != nil {
		return err
	}
	if foundKey && existingKey != "noKernelTun" {
		delete(settings, existingKey)
	}
	settings["noKernelTun"] = true
	candidate[settingsKey] = settings
	return nil
}

func ensureObjectFieldCI(parent map[string]any, canonicalKey, errPrefix string) (map[string]any, error) {
	actualKey, rawVal, found, err := lookupMapKeyCI(parent, canonicalKey)
	if err != nil {
		return nil, err
	}
	if !found || rawVal == nil {
		if found && actualKey != canonicalKey {
			delete(parent, actualKey)
		}
		return make(map[string]any), nil
	}
	obj, ok := rawVal.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an object", errPrefix)
	}
	if actualKey != canonicalKey {
		delete(parent, actualKey)
	}
	return obj, nil
}

func injectProbeDialerProxy(outboundMap map[string]any, dialerTag string) error {
	if outboundMap == nil {
		return errors.New("outbound object is nil")
	}
	if strings.TrimSpace(dialerTag) == "" {
		return errors.New("dialer tag is required")
	}
	stream, err := ensureObjectFieldCI(outboundMap, "streamSettings", "outbound streamSettings")
	if err != nil {
		return err
	}
	sockopt, err := ensureObjectFieldCI(stream, "sockopt", "outbound streamSettings.sockopt")
	if err != nil {
		return err
	}
	dpKey, _, foundDP, err := lookupMapKeyCI(sockopt, "dialerProxy")
	if err != nil {
		return err
	}
	if foundDP && dpKey != "dialerProxy" {
		delete(sockopt, dpKey)
	}
	sockopt["dialerProxy"] = dialerTag
	stream["sockopt"] = sockopt
	outboundMap["streamSettings"] = stream
	return nil
}

func normalizeProbeOutbound(rawObj map[string]any, tag string) (map[string]any, error) {
	candidate, ok := cloneJSONValue(rawObj).(map[string]any)
	if !ok {
		return nil, errors.New("outbound must be a JSON object")
	}
	tagKey, _, foundTag, err := lookupMapKeyCI(candidate, "tag")
	if err != nil {
		return nil, err
	}
	if foundTag && tagKey != "tag" {
		delete(candidate, tagKey)
	}
	candidate["tag"] = tag
	if err := enforceWireGuardNoKernelTun(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

func buildChainedDialerOutbounds(dialerObjs []map[string]any) ([]any, string, error) {
	if len(dialerObjs) == 0 {
		return nil, "", nil
	}
	outbounds := make([]any, 0, len(dialerObjs))
	var prevTag string
	for i, dialerObj := range dialerObjs {
		tag := fmt.Sprintf("probe-dialer-%d", i)
		candidate, err := normalizeProbeOutbound(dialerObj, tag)
		if err != nil {
			return nil, "", err
		}
		if prevTag != "" {
			if err := injectProbeDialerProxy(candidate, prevTag); err != nil {
				return nil, "", err
			}
		}
		outbounds = append(outbounds, candidate)
		prevTag = tag
	}
	return outbounds, prevTag, nil
}

func buildIsolatedProbeConfig(port int, outboundObj map[string]any, allowPrivateTargets bool) ([]byte, error) {
	return buildIsolatedProbeConfigWithDialers(port, outboundObj, nil, allowPrivateTargets)
}

func buildIsolatedProbeConfigWithDialers(
	port int,
	outboundObj map[string]any,
	dialerObjs []map[string]any,
	allowPrivateTargets bool,
) ([]byte, error) {
	candidate, err := normalizeProbeOutbound(outboundObj, "probe-outbound")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProbeRequest, err)
	}
	dialerOutbounds, lastDialerTag, err := buildChainedDialerOutbounds(dialerObjs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProbeRequest, err)
	}
	if lastDialerTag != "" {
		if err := injectProbeDialerProxy(candidate, lastDialerTag); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidProbeRequest, err)
		}
	}
	outbounds := make([]any, 0, 1+len(dialerOutbounds))
	outbounds = append(outbounds, candidate)
	outbounds = append(outbounds, dialerOutbounds...)
	return buildIsolatedProbeConfigForOutbounds(port, outbounds, "probe-outbound", allowPrivateTargets)
}

func buildIsolatedTransitProbeConfig(
	port int,
	dialerObjs []map[string]any,
	allowPrivateTargets bool,
) ([]byte, error) {
	dialerOutbounds, lastDialerTag, err := buildChainedDialerOutbounds(dialerObjs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTransitProbeRequest, err)
	}
	if lastDialerTag == "" {
		return nil, fmt.Errorf("%w: at least one dialer outbound is required", ErrInvalidTransitProbeRequest)
	}
	return buildIsolatedProbeConfigForOutbounds(port, dialerOutbounds, lastDialerTag, allowPrivateTargets)
}

func buildIsolatedProbeConfigForOutbounds(
	port int,
	proxyOutbounds []any,
	routeOutboundTag string,
	allowPrivateTargets bool,
) ([]byte, error) {
	outbounds := make([]any, 0, len(proxyOutbounds)+1)
	outbounds = append(outbounds, proxyOutbounds...)
	outbounds = append(outbounds, map[string]any{
		"tag":      "block",
		"protocol": "blackhole",
	})

	domainStrategy := "AsIs"
	rules := make([]any, 0, 2)
	if !allowPrivateTargets {
		domainStrategy = "IPOnDemand"
		rules = append(rules, map[string]any{
			"type":        "field",
			"ip":          slices.Clone(probeBlockedCIDRs),
			"outboundTag": "block",
		})
	}
	rules = append(rules, map[string]any{
		"type":        "field",
		"inboundTag":  []string{"probe-socks"},
		"outboundTag": routeOutboundTag,
	})

	cfg := map[string]any{
		"log": map[string]any{
			"loglevel": "warning",
		},
		"inbounds": []any{
			map[string]any{
				"tag":      "probe-socks",
				"listen":   "127.0.0.1",
				"port":     port,
				"protocol": "socks",
				"settings": map[string]any{
					"auth": "noauth",
					"udp":  false,
				},
			},
		},
		"outbounds": outbounds,
		"routing": map[string]any{
			"domainStrategy": domainStrategy,
			"rules":          rules,
		},
	}
	return json.Marshal(cfg)
}

func allocateLoopbackPort(ctx context.Context) (int, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	_ = ln.Close()
	if !ok || addr.Port < 1 {
		return 0, errors.New("failed to determine ephemeral loopback port")
	}
	return addr.Port, nil
}

func waitForSOCKSReady(ctx context.Context, socksAddr string, waitDone <-chan error, reaped *bool) error {
	dialer := &net.Dialer{Timeout: 200 * time.Millisecond}
	ticker := time.NewTicker(socksReadyPollInterval)
	defer ticker.Stop()

	for {
		conn, err := dialer.DialContext(ctx, "tcp", socksAddr)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		select {
		case exitErr := <-waitDone:
			*reaped = true
			if exitErr != nil {
				return fmt.Errorf("process exited prematurely: %w", exitErr)
			}
			return errors.New("process exited before SOCKS port became ready")
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func extractValidIP(body string) string {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || len(trimmed) > 64 {
		return ""
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return ""
	}
	return addr.Unmap().String()
}

// dialSOCKS5 establishes a TCP tunnel through a local no-auth SOCKS5 proxy (RFC 1928).
func dialSOCKS5(ctx context.Context, proxyAddr, targetAddr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("socks5: invalid target address: %w", err)
	}
	portNum, err := parseStrictPort(portStr)
	if err != nil {
		return nil, errors.New("socks5: invalid target port")
	}
	req, err := buildSOCKS5ConnectRequest(host, portNum)
	if err != nil {
		return nil, err
	}

	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("socks5: dial proxy: %w", err)
	}

	ok := false
	defer func() {
		if !ok {
			_ = conn.Close()
		}
	}()

	if deadline, has := ctx.Deadline(); has {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, fmt.Errorf("socks5: set deadline: %w", err)
		}
	}
	if err := negotiateSOCKS5NoAuth(conn); err != nil {
		return nil, err
	}
	if _, err := conn.Write(req); err != nil {
		return nil, fmt.Errorf("socks5: write connect request: %w", err)
	}
	if err := readSOCKS5ConnectReply(conn); err != nil {
		return nil, err
	}

	// Clear handshake deadline so the caller's HTTP transport/context governs data I/O.
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("socks5: clear deadline: %w", err)
	}
	ok = true
	return conn, nil
}

func negotiateSOCKS5NoAuth(conn net.Conn) error {
	// RFC 1928 method negotiation: VER=5, NMETHODS=1, METHOD=0 (NO AUTH).
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return fmt.Errorf("socks5: write greeting: %w", err)
	}
	var methodResp [2]byte
	if _, err := io.ReadFull(conn, methodResp[:]); err != nil {
		return fmt.Errorf("socks5: read greeting reply: %w", err)
	}
	if methodResp[0] != 0x05 || methodResp[1] != 0x00 {
		return fmt.Errorf("socks5: unsupported auth response (%d, %d)", methodResp[0], methodResp[1])
	}
	return nil
}

func buildSOCKS5ConnectRequest(host string, portNum int) ([]byte, error) {
	if portNum < 1 || portNum > math.MaxUint16 {
		return nil, errors.New("socks5: invalid target port")
	}
	// RFC 1928 CONNECT request.
	req := make([]byte, 0, 4+len(host)+3)
	req = append(req, 0x05, 0x01, 0x00)
	if ip, perr := netip.ParseAddr(host); perr == nil {
		unmapped := ip.Unmap()
		if unmapped.Is4() {
			req = append(req, 0x01)
			b4 := unmapped.As4()
			req = append(req, b4[:]...)
		} else {
			req = append(req, 0x04)
			b16 := unmapped.As16()
			req = append(req, b16[:]...)
		}
	} else {
		hostLen := len(host)
		if hostLen == 0 || hostLen > math.MaxUint8 {
			return nil, errors.New("socks5: invalid target hostname length")
		}
		req = append(req, 0x03, uint8(hostLen))
		req = append(req, host...)
	}
	var portBuf [2]byte
	binary.BigEndian.PutUint16(portBuf[:], uint16(portNum))
	req = append(req, portBuf[:]...)
	return req, nil
}

func readSOCKS5ConnectReply(conn net.Conn) error {
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return fmt.Errorf("socks5: read connect reply header: %w", err)
	}
	if hdr[0] != 0x05 {
		return fmt.Errorf("socks5: unexpected reply version %d", hdr[0])
	}
	if hdr[1] != 0x00 {
		return fmt.Errorf("socks5: connect rejected with code %d", hdr[1])
	}

	// Drain BND.ADDR + BND.PORT per ATYP.
	var drainLen int
	switch hdr[3] {
	case 0x01:
		drainLen = 4 + 2
	case 0x04:
		drainLen = 16 + 2
	case 0x03:
		var lenBuf [1]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return fmt.Errorf("socks5: read bound domain length: %w", err)
		}
		drainLen = int(lenBuf[0]) + 2
	default:
		return fmt.Errorf("socks5: unsupported reply address type %d", hdr[3])
	}
	if _, err := io.CopyN(io.Discard, conn, int64(drainLen)); err != nil {
		return fmt.Errorf("socks5: drain bound address: %w", err)
	}
	return nil
}
