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
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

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
	maxProbeBodyBytes          = 4096
	maxProbeRedirects          = 3
	socksReadyPollInterval     = 20 * time.Millisecond
)

var (
	// ErrInvalidProbeRequest indicates malformed outbound_json, invalid timeout_sec, or forbidden probe_url.
	ErrInvalidProbeRequest = errors.New("agent: invalid upstream probe request")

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
		"::ffff:0:0/96",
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

// ExecProbeLauncher starts a real native xray binary in an isolated temp directory.
type ExecProbeLauncher struct {
	XrayBin string
}

type execProbeProcess struct {
	cmd *exec.Cmd
}

func (p *execProbeProcess) Kill() error {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	err := p.cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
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
	bin := strings.TrimSpace(l.XrayBin)
	if bin == "" {
		bin = "xray"
	}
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

	cmd := exec.CommandContext(ctx, bin, "run", "-c", cleanCfg)
	cmd.Dir = filepath.Dir(cleanCfg)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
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

func defaultProbeLookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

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
		return nil, fmt.Errorf("%w: default probe URL: %v", ErrInvalidProbeRequest, err)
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

// Probe validates req, creates a 0700 temp dir with a 0600 isolated Xray config, starts
// a temp process with a local ephemeral SOCKS5 inbound, issues the probe HTTP GET through
// pure-Go SOCKS5, and unconditionally kills the process and deletes the temp dir before returning.
//
// Validation errors wrap ErrInvalidProbeRequest (for HTTP 400). Probe execution failures
// (connection error, timeout, non-2xx/3xx status) return a structured ProbeUpstreamResponse with nil error.
func (p *Prober) Probe(ctx context.Context, req proto.ProbeUpstreamRequest) (proto.ProbeUpstreamResponse, error) {
	outboundObj, err := parseAndValidateOutboundJSON(req.OutboundJSON, p.allowPrivateTargets)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}

	timeoutSec := req.TimeoutSec
	if timeoutSec == 0 {
		timeoutSec = DefaultProbeTimeoutSec
	}
	if timeoutSec < 1 || timeoutSec > proto.MaxProbeTimeoutSec {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: timeout_sec must be between 1 and %d", ErrInvalidProbeRequest, proto.MaxProbeTimeoutSec)
	}
	timeout := min(time.Duration(timeoutSec)*time.Second, time.Duration(proto.MaxProbeTimeoutSec)*time.Second)

	probeURL := strings.TrimSpace(req.ProbeURL)
	if probeURL == "" {
		probeURL = p.defaultProbeURL
	}
	parsedURL, err := ValidateProbeURL(probeURL, p.allowPrivateTargets)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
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
		pinnedOutbound, err := p.resolveAndPinOutbound(probeCtx, outboundObj)
		if err != nil {
			return proto.ProbeUpstreamResponse{}, err
		}
		outboundObj = pinnedOutbound
	}

	tmpDir, err := mkdirTemp0700(p.tempBaseDir, "waygate-probe-")
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("agent: create probe temp dir: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	port, err := allocateLoopbackPort()
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("agent: allocate probe port: %w", err)
	}
	socksAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	isolatedConfigBytes, err := buildIsolatedProbeConfig(port, outboundObj, p.allowPrivateTargets)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}
	cfgPath := filepath.Join(tmpDir, "config.json")
	if err := writeFileAtomic0600(cfgPath, isolatedConfigBytes); err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("agent: write isolated probe config: %w", err)
	}

	proc, err := p.launcher.Start(probeCtx, cfgPath, socksAddr)
	if err != nil {
		return proto.ProbeUpstreamResponse{
			OK:    false,
			Error: "failed to start isolated probe process: " + SanitizeError(err),
		}, nil
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- proc.Wait()
	}()
	reaped := false
	defer func() {
		if !reaped {
			_ = proc.Kill()
			<-waitDone
			reaped = true
		}
	}()

	if err := waitForSOCKSReady(probeCtx, socksAddr, waitDone, &reaped); err != nil {
		return proto.ProbeUpstreamResponse{
			OK:    false,
			Error: "probe proxy failed to become ready: " + SanitizeError(err),
		}, nil
	}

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

	httpReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return proto.ProbeUpstreamResponse{
			OK:    false,
			Error: "failed to build probe HTTP request",
		}, nil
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
		}, nil
	}
	defer resp.Body.Close()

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
	return result, nil
}

func parseAndValidateOutboundJSON(raw json.RawMessage, allowPrivateTargets bool) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: outbound_json is required", ErrInvalidProbeRequest)
	}
	if len(trimmed) > maxOutboundJSONBytes {
		return nil, fmt.Errorf("%w: outbound_json exceeds %d bytes", ErrInvalidProbeRequest, maxOutboundJSONBytes)
	}
	if trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, fmt.Errorf("%w: outbound_json must be a valid JSON object", ErrInvalidProbeRequest)
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil || len(obj) == 0 {
		return nil, fmt.Errorf("%w: outbound_json must be a non-empty JSON object", ErrInvalidProbeRequest)
	}
	protoKey, rawProto, foundProto, err := lookupMapKeyCI(obj, "protocol")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	protoVal, ok := rawProto.(string)
	if !foundProto || !ok || strings.TrimSpace(protoVal) == "" || strings.TrimSpace(protoVal) != protoVal || containsControl(protoVal) || len(protoVal) > 32 {
		return nil, fmt.Errorf("%w: outbound_json must specify a valid protocol string", ErrInvalidProbeRequest)
	}
	protoLower := strings.ToLower(protoVal)
	if _, allowed := allowedProbeProtocols[protoLower]; !allowed {
		return nil, fmt.Errorf("%w: unsupported outbound protocol %q", ErrInvalidProbeRequest, SanitizeText(protoVal, 32))
	}
	if protoKey != "protocol" {
		delete(obj, protoKey)
	}
	obj["protocol"] = protoLower

	if key, found := findForbiddenProxyChainKey(obj); found {
		return nil, fmt.Errorf("%w: outbound_json must not contain forbidden key %q", ErrInvalidProbeRequest, SanitizeText(key, 64))
	}
	if err := validateOutboundStreamNetwork(obj); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	if _, _, _, err := lookupMapKeyCI(obj, "tag"); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	if !allowPrivateTargets {
		if err := validateOutboundDestinations(protoLower, obj); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}
	}
	return obj, nil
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

	var hosts []string
	switch protocol {
	case "vless", "vmess":
		vnextHosts, hasVnext, err := extractSettingsAddressList(settings, "vnext")
		if err != nil {
			return err
		}
		flatHost, hasFlat, err := extractSettingsFlatAddress(settings)
		if err != nil {
			return err
		}
		if hasVnext {
			hosts = append(hosts, vnextHosts...)
		}
		if hasFlat {
			hosts = append(hosts, flatHost)
		}
		if len(hosts) == 0 {
			return fmt.Errorf("%s outbound settings must specify vnext[].address", protocol)
		}
	case "trojan", "shadowsocks", "socks", "http":
		serverHosts, hasServers, err := extractSettingsAddressList(settings, "servers")
		if err != nil {
			return err
		}
		flatHost, hasFlat, err := extractSettingsFlatAddress(settings)
		if err != nil {
			return err
		}
		if hasServers {
			hosts = append(hosts, serverHosts...)
		}
		if hasFlat {
			hosts = append(hosts, flatHost)
		}
		if len(hosts) == 0 {
			return fmt.Errorf("%s outbound settings must specify servers[].address", protocol)
		}
	case "wireguard":
		peerHosts, err := extractWireGuardPeerHosts(settings)
		if err != nil {
			return err
		}
		hosts = append(hosts, peerHosts...)
	default:
		return fmt.Errorf("unsupported outbound protocol %q", protocol)
	}

	for _, h := range hosts {
		if err := validatePublicDestinationHost(h); err != nil {
			return err
		}
	}
	return nil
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
		peer, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("wireguard outbound settings.peers[%d] must be an object", i)
		}
		_, rawEndpoint, hasEndpoint, err := lookupMapKeyCI(peer, "endpoint")
		if err != nil {
			return nil, err
		}
		ep, ok := rawEndpoint.(string)
		if !hasEndpoint || !ok || strings.TrimSpace(ep) == "" || strings.TrimSpace(ep) != ep || containsControl(ep) {
			return nil, fmt.Errorf("wireguard outbound settings.peers[%d].endpoint must be a valid host:port", i)
		}
		host, portStr, err := net.SplitHostPort(ep)
		if err != nil || host == "" {
			return nil, fmt.Errorf("wireguard outbound settings.peers[%d].endpoint must be host:port", i)
		}
		if _, err := parseStrictPort(portStr); err != nil {
			return nil, fmt.Errorf("wireguard outbound settings.peers[%d].endpoint: %v", i, err)
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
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

func (p *Prober) resolveAndPinOutbound(ctx context.Context, outboundObj map[string]any) (map[string]any, error) {
	cloned, ok := cloneJSONValue(outboundObj).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: outbound_json must be a JSON object", ErrInvalidProbeRequest)
	}

	_, rawProto, foundProto, err := lookupMapKeyCI(cloned, "protocol")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	protoStr, ok := rawProto.(string)
	if !foundProto || !ok {
		return nil, fmt.Errorf("%w: outbound protocol is required", ErrInvalidProbeRequest)
	}
	protoLower := strings.ToLower(strings.TrimSpace(protoStr))

	settingsKey, rawSettings, foundSettings, err := lookupMapKeyCI(cloned, "settings")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	settings, ok := rawSettings.(map[string]any)
	if !foundSettings || !ok {
		return nil, fmt.Errorf("%w: outbound settings object is required", ErrInvalidProbeRequest)
	}

	resolvedCache := make(map[string]netip.Addr)
	var firstPinnedHost string

	resolveHost := func(raw string) (string, bool, error) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed != raw || containsControl(trimmed) {
			return "", false, fmt.Errorf("%w: outbound destination host is empty or malformed", ErrInvalidProbeRequest)
		}
		// Literal IPv4/IPv6 (bracketed or bare) needs no DNS lookup; re-verify public IP policy.
		unbracketed := trimmed
		if strings.HasPrefix(unbracketed, "[") && strings.HasSuffix(unbracketed, "]") {
			unbracketed = unbracketed[1 : len(unbracketed)-1]
		}
		if ip, perr := netip.ParseAddr(unbracketed); perr == nil {
			if ip.Zone() != "" || !isAllowedPublicProbeIP(ip) {
				return "", false, fmt.Errorf("%w: private, loopback, or reserved outbound IP destination is forbidden", ErrInvalidProbeRequest)
			}
			return raw, false, nil
		}

		origHost := strings.TrimSuffix(trimmed, ".")
		lookupKey := strings.ToLower(origHost)
		if err := validatePublicFQDN(lookupKey); err != nil {
			return "", false, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}

		chosen, cached := resolvedCache[lookupKey]
		if !cached {
			lookupCtx, cancel := context.WithTimeout(ctx, defaultProbeDNSTimeout)
			ips, lerr := p.lookupIP(lookupCtx, lookupKey)
			cancel()
			if lerr != nil || len(ips) == 0 {
				return "", false, fmt.Errorf("%w: outbound destination hostname resolution failed", ErrInvalidProbeRequest)
			}
			for _, ip := range ips {
				if !ip.IsValid() || ip.Zone() != "" || !isAllowedPublicProbeIP(ip) {
					return "", false, fmt.Errorf("%w: outbound destination resolved to private, loopback, or reserved IP", ErrInvalidProbeRequest)
				}
			}
			chosen = ips[0].Unmap()
			resolvedCache[lookupKey] = chosen
		}
		if firstPinnedHost == "" {
			firstPinnedHost = origHost
		}
		return chosen.String(), true, nil
	}

	pinAddressList := func(listKey string) error {
		actualListKey, rawList, found, err := lookupMapKeyCI(settings, listKey)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}
		if !found {
			return nil
		}
		items, ok := rawList.([]any)
		if !ok {
			return fmt.Errorf("%w: outbound settings.%s must be an array", ErrInvalidProbeRequest, listKey)
		}
		for i, item := range items {
			entry, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%w: outbound settings.%s[%d] must be an object", ErrInvalidProbeRequest, listKey, i)
			}
			addrKey, rawAddr, hasAddr, err := lookupMapKeyCI(entry, "address")
			if err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
			}
			addr, ok := rawAddr.(string)
			if !hasAddr || !ok {
				return fmt.Errorf("%w: outbound settings.%s[%d].address must be a string", ErrInvalidProbeRequest, listKey, i)
			}
			pinnedAddr, pinned, err := resolveHost(addr)
			if err != nil {
				return err
			}
			if pinned {
				entry[addrKey] = pinnedAddr
			}
		}
		settings[actualListKey] = items
		return nil
	}

	pinFlatAddress := func() error {
		addrKey, rawAddr, found, err := lookupMapKeyCI(settings, "address")
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}
		if !found {
			return nil
		}
		addr, ok := rawAddr.(string)
		if !ok {
			return fmt.Errorf("%w: outbound settings.address must be a string", ErrInvalidProbeRequest)
		}
		pinnedAddr, pinned, err := resolveHost(addr)
		if err != nil {
			return err
		}
		if pinned {
			settings[addrKey] = pinnedAddr
		}
		return nil
	}

	switch protoLower {
	case "vless", "vmess":
		if err := pinAddressList("vnext"); err != nil {
			return nil, err
		}
		if err := pinFlatAddress(); err != nil {
			return nil, err
		}
	case "trojan", "shadowsocks", "socks", "http":
		if err := pinAddressList("servers"); err != nil {
			return nil, err
		}
		if err := pinFlatAddress(); err != nil {
			return nil, err
		}
	case "wireguard":
		peersKey, rawPeers, found, err := lookupMapKeyCI(settings, "peers")
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}
		peers, ok := rawPeers.([]any)
		if !found || !ok || len(peers) == 0 {
			return nil, fmt.Errorf("%w: wireguard outbound settings.peers must be a non-empty array", ErrInvalidProbeRequest)
		}
		for i, item := range peers {
			peer, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%w: wireguard outbound settings.peers[%d] must be an object", ErrInvalidProbeRequest, i)
			}
			epKey, rawEndpoint, hasEndpoint, err := lookupMapKeyCI(peer, "endpoint")
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
			}
			ep, ok := rawEndpoint.(string)
			if !hasEndpoint || !ok {
				return nil, fmt.Errorf("%w: wireguard outbound settings.peers[%d].endpoint must be a string", ErrInvalidProbeRequest, i)
			}
			host, portStr, err := net.SplitHostPort(ep)
			if err != nil || host == "" {
				return nil, fmt.Errorf("%w: wireguard outbound settings.peers[%d].endpoint must be host:port", ErrInvalidProbeRequest, i)
			}
			pinnedAddr, pinned, err := resolveHost(host)
			if err != nil {
				return nil, err
			}
			if pinned {
				peer[epKey] = net.JoinHostPort(pinnedAddr, portStr)
			}
		}
		settings[peersKey] = peers
	default:
		return nil, fmt.Errorf("%w: unsupported outbound protocol %q", ErrInvalidProbeRequest, SanitizeText(protoLower, 32))
	}

	cloned[settingsKey] = settings

	if firstPinnedHost != "" {
		if err := preservePinnedHostHeaders(cloned, firstPinnedHost); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
		}
	}

	return cloned, nil
}

func preservePinnedHostHeaders(outbound map[string]any, origHost string) error {
	streamKey, rawStream, foundStream, err := lookupMapKeyCI(outbound, "streamSettings")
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

	security := ""
	if _, rawSec, hasSec, err := lookupMapKeyCI(stream, "security"); err != nil {
		return err
	} else if hasSec {
		if s, ok := rawSec.(string); ok {
			security = strings.ToLower(strings.TrimSpace(s))
		}
	}

	network := ""
	if _, rawNet, hasNet, err := lookupMapKeyCI(stream, "network"); err != nil {
		return err
	} else if hasNet {
		if s, ok := rawNet.(string); ok {
			network = strings.ToLower(strings.TrimSpace(s))
		}
	}

	ensureStringField := func(parent map[string]any, subObjKey, fieldName, fallback string, createIfMissing bool) error {
		actualSubKey, rawSub, foundSub, err := lookupMapKeyCI(parent, subObjKey)
		if err != nil {
			return err
		}
		var sub map[string]any
		if !foundSub || rawSub == nil {
			if !createIfMissing {
				return nil
			}
			actualSubKey = subObjKey
			sub = make(map[string]any)
		} else {
			var ok bool
			sub, ok = rawSub.(map[string]any)
			if !ok {
				return fmt.Errorf("streamSettings.%s must be an object", subObjKey)
			}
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

	// Preserve TLS / REALITY SNI (serverName).
	if security == "tls" {
		if err := ensureStringField(stream, "tlsSettings", "serverName", origHost, true); err != nil {
			return err
		}
	} else {
		if err := ensureStringField(stream, "tlsSettings", "serverName", origHost, false); err != nil {
			return err
		}
	}
	if security == "reality" {
		if err := ensureStringField(stream, "realitySettings", "serverName", origHost, true); err != nil {
			return err
		}
	} else {
		if err := ensureStringField(stream, "realitySettings", "serverName", origHost, false); err != nil {
			return err
		}
	}

	// Preserve WS Host (respecting either wsSettings.host or legacy wsSettings.headers.Host).
	wsKey, rawWS, hasWS, err := lookupMapKeyCI(stream, "wsSettings")
	if err != nil {
		return err
	}
	if network == "ws" || (hasWS && rawWS != nil) {
		var ws map[string]any
		if !hasWS || rawWS == nil {
			wsKey = "wsSettings"
			ws = make(map[string]any)
		} else {
			var ok bool
			ws, ok = rawWS.(map[string]any)
			if !ok {
				return errors.New("streamSettings.wsSettings must be an object")
			}
		}
		hasExplicitWSHost := false
		wsHostKey, rawHost, foundWSHost, err := lookupMapKeyCI(ws, "host")
		if err != nil {
			return err
		}
		if foundWSHost {
			if s, ok := rawHost.(string); ok && strings.TrimSpace(s) != "" {
				hasExplicitWSHost = true
			}
		}
		if !hasExplicitWSHost {
			if _, rawHeaders, found, err := lookupMapKeyCI(ws, "headers"); err != nil {
				return err
			} else if found {
				if headers, ok := rawHeaders.(map[string]any); ok {
					if _, rawHdrHost, foundHost, err := lookupMapKeyCI(headers, "Host"); err != nil {
						return err
					} else if foundHost {
						if s, ok := rawHdrHost.(string); ok && strings.TrimSpace(s) != "" {
							hasExplicitWSHost = true
						}
					}
				}
			}
		}
		if !hasExplicitWSHost {
			if foundWSHost && wsHostKey != "host" {
				delete(ws, wsHostKey)
			}
			ws["host"] = origHost
		}
		stream[wsKey] = ws
	}

	// Preserve XHTTP / SplitHTTP / HTTPUpgrade Host.
	if err := ensureStringField(stream, "xhttpSettings", "host", origHost, network == "xhttp"); err != nil {
		return err
	}
	if err := ensureStringField(stream, "splithttpSettings", "host", origHost, network == "splithttp"); err != nil {
		return err
	}
	if err := ensureStringField(stream, "httpupgradeSettings", "host", origHost, network == "httpupgrade"); err != nil {
		return err
	}

	// Preserve HTTP/2 (httpSettings.host is []string in Xray).
	httpKey, rawHTTP, hasHTTP, err := lookupMapKeyCI(stream, "httpSettings")
	if err != nil {
		return err
	}
	if network == "http" || network == "h2" || (hasHTTP && rawHTTP != nil) {
		var hs map[string]any
		if !hasHTTP || rawHTTP == nil {
			httpKey = "httpSettings"
			hs = make(map[string]any)
		} else {
			var ok bool
			hs, ok = rawHTTP.(map[string]any)
			if !ok {
				return errors.New("streamSettings.httpSettings must be an object")
			}
		}
		hasExplicitHTTPHost := false
		httpHostKey, rawHost, foundHTTPHost, err := lookupMapKeyCI(hs, "host")
		if err != nil {
			return err
		}
		if foundHTTPHost {
			switch hv := rawHost.(type) {
			case []any:
				for _, item := range hv {
					if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
						hasExplicitHTTPHost = true
						break
					}
				}
			case string:
				if strings.TrimSpace(hv) != "" {
					hasExplicitHTTPHost = true
				}
			}
		}
		if !hasExplicitHTTPHost {
			if foundHTTPHost && httpHostKey != "host" {
				delete(hs, httpHostKey)
			}
			hs["host"] = []any{origHost}
		}
		stream[httpKey] = hs
	}

	// Preserve gRPC authority when empty.
	if err := ensureStringField(stream, "grpcSettings", "authority", origHost, network == "grpc"); err != nil {
		return err
	}

	outbound[streamKey] = stream
	return nil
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

func buildIsolatedProbeConfig(port int, outboundObj map[string]any, allowPrivateTargets bool) ([]byte, error) {
	candidate, ok := cloneJSONValue(outboundObj).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: outbound_json must be a JSON object", ErrInvalidProbeRequest)
	}
	tagKey, _, foundTag, err := lookupMapKeyCI(candidate, "tag")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}
	if foundTag && tagKey != "tag" {
		delete(candidate, tagKey)
	}
	candidate["tag"] = "probe-outbound"
	if err := enforceWireGuardNoKernelTun(candidate); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProbeRequest, err)
	}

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
		"outboundTag": "probe-outbound",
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
		"outbounds": []any{
			candidate,
			map[string]any{
				"tag":      "block",
				"protocol": "blackhole",
			},
		},
		"routing": map[string]any{
			"domainStrategy": domainStrategy,
			"rules":          rules,
		},
	}
	return json.Marshal(cfg)
}

func allocateLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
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

	// RFC 1928 method negotiation: VER=5, NMETHODS=1, METHOD=0 (NO AUTH).
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return nil, fmt.Errorf("socks5: write greeting: %w", err)
	}
	var methodResp [2]byte
	if _, err := io.ReadFull(conn, methodResp[:]); err != nil {
		return nil, fmt.Errorf("socks5: read greeting reply: %w", err)
	}
	if methodResp[0] != 0x05 || methodResp[1] != 0x00 {
		return nil, fmt.Errorf("socks5: unsupported auth response (%d, %d)", methodResp[0], methodResp[1])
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
		if len(host) == 0 || len(host) > 255 {
			return nil, errors.New("socks5: invalid target hostname length")
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	var portBuf [2]byte
	binary.BigEndian.PutUint16(portBuf[:], uint16(portNum))
	req = append(req, portBuf[:]...)

	if _, err := conn.Write(req); err != nil {
		return nil, fmt.Errorf("socks5: write connect request: %w", err)
	}

	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return nil, fmt.Errorf("socks5: read connect reply header: %w", err)
	}
	if hdr[0] != 0x05 {
		return nil, fmt.Errorf("socks5: unexpected reply version %d", hdr[0])
	}
	if hdr[1] != 0x00 {
		return nil, fmt.Errorf("socks5: connect rejected with code %d", hdr[1])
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
			return nil, fmt.Errorf("socks5: read bound domain length: %w", err)
		}
		drainLen = int(lenBuf[0]) + 2
	default:
		return nil, fmt.Errorf("socks5: unsupported reply address type %d", hdr[3])
	}
	if _, err := io.CopyN(io.Discard, conn, int64(drainLen)); err != nil {
		return nil, fmt.Errorf("socks5: drain bound address: %w", err)
	}

	// Clear handshake deadline so the caller's HTTP transport/context governs data I/O.
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("socks5: clear deadline: %w", err)
	}
	ok = true
	return conn, nil
}
