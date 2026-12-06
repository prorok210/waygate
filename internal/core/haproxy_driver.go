package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sort"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	// SNIRoutingAuto enables SNI inspection only when >1 chain shares (node, port).
	SNIRoutingAuto = "auto"
	// SNIRoutingAlways always emits SNI inspection even for a single chain on a port.
	SNIRoutingAlways = "always"
	// SNIRoutingOff disables SNI routing (fails closed if multiple chains share a port).
	SNIRoutingOff = "off"

	defaultHAProxyListenPort       = 443
	defaultHAProxyMaxConn          = 4096
	defaultHAProxyTimeoutConnectMS = 5000
	defaultHAProxyTimeoutClientSec = 300
	defaultHAProxyTimeoutServerSec = 300
	defaultHAProxyTimeoutTunnelSec = 3600
)

// HAProxyCoreConfig represents the structured JSON configuration for HAProxy L4 nodes.
type HAProxyCoreConfig struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
}

// HAProxyTemplateOverrides defines the allowlisted JSON template overrides supported in template mode.
type HAProxyTemplateOverrides struct {
	BindIPv4          *bool  `json:"bind_ipv4,omitempty"`
	BindIPv6          *bool  `json:"bind_ipv6,omitempty"`
	DefaultListenPort int    `json:"default_listen_port,omitempty"`
	SNIRoutingMode    string `json:"sni_routing_mode,omitempty"`
	SendProxyV2       *bool  `json:"send_proxy_v2,omitempty"`
	TCPKA             *bool  `json:"tcpka,omitempty"`
	SpliceAuto        *bool  `json:"splice_auto,omitempty"`
	DontLogNull       *bool  `json:"dontlognull,omitempty"`
	TCPLog            *bool  `json:"tcplog,omitempty"`
	MaxConn           int    `json:"maxconn,omitempty"`
	TimeoutConnectMS  int    `json:"timeout_connect_ms,omitempty"`
	TimeoutClientSec  int    `json:"timeout_client_sec,omitempty"`
	TimeoutServerSec  int    `json:"timeout_server_sec,omitempty"`
	TimeoutTunnelSec  int    `json:"timeout_tunnel_sec,omitempty"`
	NbThread          int    `json:"nbthread,omitempty"`
	Retries           *int   `json:"retries,omitempty"`
	Balance           string `json:"balance,omitempty"`
	OptionRedispatch  *bool  `json:"option_redispatch,omitempty"`
}

// EffectiveBindIPv4 returns whether IPv4 frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv4() bool { return boolOrDefault(c.BindIPv4, true) }

// EffectiveBindIPv6 returns whether IPv6 v6only frontend binding is enabled (default true).
func (c HAProxyCoreConfig) EffectiveBindIPv6() bool { return boolOrDefault(c.BindIPv6, true) }

// EffectiveDefaultListenPort returns the default frontend listen port (default 443).
func (c HAProxyCoreConfig) EffectiveDefaultListenPort() int {
	return intOrDefault(c.DefaultListenPort, defaultHAProxyListenPort)
}

// EffectiveSNIRoutingMode returns the normalized SNI routing mode (default "auto").
func (c HAProxyCoreConfig) EffectiveSNIRoutingMode() string {
	if c.SNIRoutingMode == "" {
		return SNIRoutingAuto
	}
	return c.SNIRoutingMode
}

// EffectiveSendProxyV2 returns whether backend server lines emit send-proxy-v2 (default false).
func (c HAProxyCoreConfig) EffectiveSendProxyV2() bool { return boolOrDefault(c.SendProxyV2, false) }

// EffectiveTCPKA returns whether option tcpka is emitted (default true).
func (c HAProxyCoreConfig) EffectiveTCPKA() bool { return boolOrDefault(c.TCPKA, true) }

// EffectiveSpliceAuto returns whether option splice-auto is emitted (default true).
func (c HAProxyCoreConfig) EffectiveSpliceAuto() bool { return boolOrDefault(c.SpliceAuto, true) }

// EffectiveDontLogNull returns whether option dontlognull is emitted (default true).
func (c HAProxyCoreConfig) EffectiveDontLogNull() bool { return boolOrDefault(c.DontLogNull, true) }

// EffectiveTCPLog returns whether option tcplog is emitted (default false).
func (c HAProxyCoreConfig) EffectiveTCPLog() bool { return boolOrDefault(c.TCPLog, false) }

// EffectiveMaxConn returns global maxconn (default 4096).
func (c HAProxyCoreConfig) EffectiveMaxConn() int {
	return intOrDefault(c.MaxConn, defaultHAProxyMaxConn)
}

// EffectiveTimeoutConnectMS returns timeout connect in ms (default 5000).
func (c HAProxyCoreConfig) EffectiveTimeoutConnectMS() int {
	return intOrDefault(c.TimeoutConnectMS, defaultHAProxyTimeoutConnectMS)
}

// EffectiveTimeoutClientSec returns timeout client in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutClientSec() int {
	return intOrDefault(c.TimeoutClientSec, defaultHAProxyTimeoutClientSec)
}

// EffectiveTimeoutServerSec returns timeout server in seconds (default 300).
func (c HAProxyCoreConfig) EffectiveTimeoutServerSec() int {
	return intOrDefault(c.TimeoutServerSec, defaultHAProxyTimeoutServerSec)
}

// EffectiveTimeoutTunnelSec returns timeout tunnel in seconds (default 3600).
func (c HAProxyCoreConfig) EffectiveTimeoutTunnelSec() int {
	return intOrDefault(c.TimeoutTunnelSec, defaultHAProxyTimeoutTunnelSec)
}

func boolOrDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func intOrDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// HAProxyDriver implements CoreDriver for HAProxy L4 TCP passthrough & SNI routing nodes.
type HAProxyDriver struct{}

// NewHAProxyDriver constructs an HAProxyDriver.
func NewHAProxyDriver() *HAProxyDriver {
	return &HAProxyDriver{}
}

// Spec returns the static CoreSpec for HAProxyDriver.
func (d *HAProxyDriver) Spec() CoreSpec {
	return CoreSpec{
		Type:           CoreTypeHAProxy,
		DisplayName:    "HAProxy (L4)",
		ConfigFormat:   FormatHAProxy,
		TemplateFormat: FormatJSON,
		Capabilities: CoreCapabilities{
			SupportsClientTermination: false,
			SupportsL4Passthrough:     true,
			SupportsLiveUserSync:      false,
			SupportsTrafficStats:      false,
			SupportsGracefulReload:    true,
			SupportsRawTemplate:       true,
		},
	}
}

// NormalizeCoreConfig parses, validates, and canonically serializes HAProxyCoreConfig JSON.
func (d *HAProxyDriver) NormalizeCoreConfig(rawJSON string) (string, error) {
	cfg, err := parseHAProxyCoreConfig(rawJSON)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("core: marshal haproxy core config: %w", err)
	}
	return string(b), nil
}

// ValidateNode validates a NodeContext configured with core_type "haproxy".
func (d *HAProxyDriver) ValidateNode(nc NodeContext) error {
	if nc.EffectiveCoreType() != CoreTypeHAProxy {
		return fmt.Errorf("core: haproxy driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	if err := validateHAProxyToken("node name", nc.Node.Name); err != nil {
		return err
	}
	if _, err := parseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON()); err != nil {
		return err
	}
	if mode == ConfigModeTemplate {
		if _, err := parseHAProxyTemplateOverrides(nc.EffectiveConfigTemplate()); err != nil {
			return err
		}
	}
	if mode == ConfigModeRaw {
		if err := d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate())); err != nil {
			return err
		}
	}
	return nil
}

// ValidateWireConfig performs fail-closed size, control-char, and directive safety checks on raw haproxy.cfg.
func (d *HAProxyDriver) ValidateWireConfig(raw []byte) error {
	if len(raw) > MaxRawConfigBytes {
		return fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(raw), MaxRawConfigBytes)
	}
	text := string(raw)
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%w: haproxy config is empty", ErrInvalidRawConfig)
	}
	if strings.IndexByte(text, 0) >= 0 {
		return fmt.Errorf("%w: haproxy config contains NUL byte", ErrInvalidRawConfig)
	}
	if strings.ContainsRune(text, '\r') {
		return fmt.Errorf("%w: haproxy config must use LF line endings without CR", ErrInvalidRawConfig)
	}
	if strings.Contains(text, "`") || strings.Contains(text, "$(") {
		return fmt.Errorf("%w: haproxy config contains forbidden shell substitution tokens", ErrInvalidRawConfig)
	}

	hasListenerSection := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := validateRawHAProxyLine(line); err != nil {
			return err
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "frontend ") || strings.HasPrefix(lower, "listen ") {
			hasListenerSection = true
		}
	}
	if !hasListenerSection {
		return fmt.Errorf("%w: haproxy raw config must define at least one frontend or listen section", ErrInvalidRawConfig)
	}
	return nil
}

func validateRawHAProxyLine(line string) error {
	for i := 0; i < len(line); i++ {
		if line[i] < 0x20 && line[i] != '\t' || line[i] == 0x7f {
			return fmt.Errorf("%w: haproxy config contains forbidden control character", ErrInvalidRawConfig)
		}
	}
	lower := strings.ToLower(line)
	for _, forbidden := range []string{
		"lua-load",
		"lua-load-per-thread",
		"lua-prepend-path",
		"external-check",
		"stats socket",
		"chroot",
		"http-request lua",
		"tcp-request content lua",
	} {
		if strings.HasPrefix(lower, forbidden) || strings.Contains(lower, " "+forbidden) || strings.Contains(lower, "\t"+forbidden) {
			return fmt.Errorf("%w: forbidden haproxy directive %q", ErrInvalidRawConfig, forbidden)
		}
	}
	return nil
}

// Render builds HAProxy wire configuration in managed, template, or raw mode.
func (d *HAProxyDriver) Render(ctx RenderContext) (RenderedConfig, error) {
	reg := ctx.Registry
	if reg == nil {
		reg = DefaultRegistry()
	}
	nc, err := findTargetNodeContext(ctx, CoreTypeHAProxy)
	if err != nil {
		return RenderedConfig{}, err
	}
	mode, err := normalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return RenderedConfig{}, err
	}
	if mode == ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	haCfg, err := parseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON())
	if err != nil {
		return RenderedConfig{}, err
	}
	var tmpl HAProxyTemplateOverrides
	if mode == ConfigModeTemplate {
		tmpl, err = parseHAProxyTemplateOverrides(nc.EffectiveConfigTemplate())
		if err != nil {
			return RenderedConfig{}, err
		}
		applyHAProxyTemplateOverrides(&haCfg, tmpl)
		if err := validateHAProxyCoreConfig(&haCfg); err != nil {
			return RenderedConfig{}, err
		}
	}

	graph := ctx.Graph
	if graph == nil {
		graph, err = ResolveChainGraph(reg, ctx.State)
		if err != nil {
			return RenderedConfig{}, err
		}
	}

	edges := graph.HAProxyEdgesByNodeID[nc.Node.ID]
	mirrorCfg := normalizeHAProxyMirrorConfig(ctx.HAProxyMirrorsByNodeID[nc.Node.ID])
	cfgText, err := renderHAProxyConfigText(nc, haCfg, tmpl, edges, mirrorCfg)
	if err != nil {
		return RenderedConfig{}, err
	}
	wire := []byte(cfgText)
	redacted := append([]byte(nil), wire...)
	hash := sha256Hex(wire)
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             FormatHAProxy,
	}, nil
}

func (d *HAProxyDriver) renderRawMode(rawText string) (RenderedConfig, error) {
	wire := []byte(rawText)
	if err := d.ValidateWireConfig(wire); err != nil {
		return RenderedConfig{}, err
	}
	if !strings.HasSuffix(rawText, "\n") {
		wire = append(append([]byte(nil), wire...), '\n')
	}
	redacted := append([]byte(nil), wire...)
	hash := sha256Hex(wire)
	return RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             FormatHAProxy,
	}, nil
}

func findTargetNodeContext(ctx RenderContext, expectedCoreType string) (NodeContext, error) {
	for _, n := range ctx.State.Nodes {
		if n.Name != ctx.NodeName {
			continue
		}
		nc := NodeContextFromNode(n)
		if ctx.Nodes != nil {
			if override, ok := ctx.Nodes[n.ID]; ok {
				nc = override
			}
		}
		if nc.EffectiveCoreType() != expectedCoreType {
			return NodeContext{}, fmt.Errorf("core: node %q uses core_type %q (expected %q)", n.Name, nc.EffectiveCoreType(), expectedCoreType)
		}
		return nc, nil
	}
	return NodeContext{}, fmt.Errorf("core: node %q not found in cluster state", ctx.NodeName)
}

func renderHAProxyConfigText(
	nc NodeContext,
	haCfg HAProxyCoreConfig,
	tmpl HAProxyTemplateOverrides,
	edges []HAProxyEdge,
	mirrorCfg HAProxyMirrorConfig,
) (string, error) {
	if err := validateHAProxyToken("node name", nc.Node.Name); err != nil {
		return "", err
	}
	var b strings.Builder
	writeHAProxyGlobal(&b, haCfg, tmpl)
	writeHAProxyDefaults(&b, haCfg, tmpl)

	if len(edges) == 0 && len(mirrorCfg.Domains) == 0 {
		return b.String(), nil
	}

	edgesByPort, ports := groupHAProxyEdgesByPort(edges)
	if len(mirrorCfg.Domains) > 0 {
		if _, has443 := edgesByPort[defaultHAProxyListenPort]; !has443 {
			ports = append(ports, defaultHAProxyListenPort)
			sort.Ints(ports)
		}
	}
	for _, port := range ports {
		var portMirrors []string
		if port == defaultHAProxyListenPort {
			portMirrors = mirrorCfg.Domains
		}
		if err := writeHAProxyFrontend(&b, nc.Node.Name, port, haCfg, edgesByPort[port], portMirrors); err != nil {
			return "", err
		}
	}

	sortedEdges := make([]HAProxyEdge, len(edges))
	copy(sortedEdges, edges)
	sort.Slice(sortedEdges, func(i, j int) bool {
		return sortedEdges[i].ChainID < sortedEdges[j].ChainID
	})
	for _, edge := range sortedEdges {
		if err := writeHAProxyBackend(&b, nc.Node.Name, haCfg, tmpl, edge); err != nil {
			return "", err
		}
	}
	if len(mirrorCfg.Domains) > 0 {
		if err := writeHAProxyMirrorBackend(&b, nc.Node.Name, mirrorCfg); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

func normalizeHAProxyMirrorConfig(raw HAProxyMirrorConfig) HAProxyMirrorConfig {
	if len(raw.Domains) == 0 {
		return HAProxyMirrorConfig{}
	}
	seen := make(map[string]struct{}, len(raw.Domains))
	domains := make([]string, 0, len(raw.Domains))
	for _, d := range raw.Domains {
		norm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		domains = append(domains, norm)
	}
	sort.Strings(domains)
	if len(domains) == 0 {
		return HAProxyMirrorConfig{}
	}
	addr := strings.TrimSpace(raw.BackendAddr)
	if addr == "" {
		addr = "127.0.0.1"
	}
	port := raw.BackendPort
	if port <= 0 {
		port = proto.DefaultHAProxyMirrorLoopbackPort
	}
	return HAProxyMirrorConfig{
		Domains:     domains,
		BackendAddr: addr,
		BackendPort: port,
	}
}

func writeHAProxyGlobal(b *strings.Builder, cfg HAProxyCoreConfig, tmpl HAProxyTemplateOverrides) {
	b.WriteString("global\n")
	fmt.Fprintf(b, "    maxconn %d\n", cfg.EffectiveMaxConn())
	if tmpl.NbThread > 0 {
		fmt.Fprintf(b, "    nbthread %d\n", tmpl.NbThread)
	}
	b.WriteByte('\n')
}

func writeHAProxyDefaults(b *strings.Builder, cfg HAProxyCoreConfig, tmpl HAProxyTemplateOverrides) {
	b.WriteString("defaults\n")
	b.WriteString("    mode tcp\n")
	if cfg.EffectiveTCPKA() {
		b.WriteString("    option tcpka\n")
	}
	if cfg.EffectiveSpliceAuto() {
		b.WriteString("    option splice-auto\n")
	}
	if cfg.EffectiveDontLogNull() {
		b.WriteString("    option dontlognull\n")
	}
	if cfg.EffectiveTCPLog() {
		b.WriteString("    option tcplog\n")
	}
	if tmpl.OptionRedispatch != nil && *tmpl.OptionRedispatch {
		b.WriteString("    option redispatch\n")
	}
	if tmpl.Retries != nil {
		fmt.Fprintf(b, "    retries %d\n", *tmpl.Retries)
	}
	fmt.Fprintf(b, "    timeout connect %dms\n", cfg.EffectiveTimeoutConnectMS())
	fmt.Fprintf(b, "    timeout client %ds\n", cfg.EffectiveTimeoutClientSec())
	fmt.Fprintf(b, "    timeout server %ds\n", cfg.EffectiveTimeoutServerSec())
	fmt.Fprintf(b, "    timeout tunnel %ds\n", cfg.EffectiveTimeoutTunnelSec())
	b.WriteByte('\n')
}

func groupHAProxyEdgesByPort(edges []HAProxyEdge) (map[int][]HAProxyEdge, []int) {
	byPort := make(map[int][]HAProxyEdge)
	for _, e := range edges {
		byPort[e.EntryPort] = append(byPort[e.EntryPort], e)
	}
	ports := make([]int, 0, len(byPort))
	for p := range byPort {
		ports = append(ports, p)
		sort.Slice(byPort[p], func(i, j int) bool {
			return byPort[p][i].ChainID < byPort[p][j].ChainID
		})
	}
	sort.Ints(ports)
	return byPort, ports
}

func resolveHAProxyFrontendSNI(
	nodeName string,
	port int,
	cfg HAProxyCoreConfig,
	edgesOnPort []HAProxyEdge,
	mirrorDomains []string,
) (bool, error) {
	sniMode := cfg.EffectiveSNIRoutingMode()
	if len(mirrorDomains) > 0 && sniMode == SNIRoutingOff {
		return false, fmt.Errorf("core: haproxy node %q port %d has haproxy_sni mirrors with sni_routing_mode=off", nodeName, port)
	}
	if len(edgesOnPort) > 1 && sniMode == SNIRoutingOff {
		return false, fmt.Errorf("core: haproxy node %q port %d has %d chains with sni_routing_mode=off", nodeName, port, len(edgesOnPort))
	}
	return len(mirrorDomains) > 0 || sniMode == SNIRoutingAlways || (sniMode == SNIRoutingAuto && len(edgesOnPort) > 1), nil
}

func writeHAProxyFrontend(
	b *strings.Builder,
	nodeName string,
	port int,
	cfg HAProxyCoreConfig,
	edgesOnPort []HAProxyEdge,
	mirrorDomains []string,
) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("core: haproxy node %q has invalid entry_port %d", nodeName, port)
	}
	acceptProxy, err := checkConsistentUpstreamProxy(nodeName, port, edgesOnPort)
	if err != nil {
		return err
	}
	useSNI, err := resolveHAProxyFrontendSNI(nodeName, port, cfg, edgesOnPort, mirrorDomains)
	if err != nil {
		return err
	}

	fmt.Fprintf(b, "frontend ft_port_%d\n", port)
	proxySuffix := ""
	if acceptProxy {
		proxySuffix = " accept-proxy"
	}
	if cfg.EffectiveBindIPv4() {
		fmt.Fprintf(b, "    bind 0.0.0.0:%d%s\n", port, proxySuffix)
	}
	if cfg.EffectiveBindIPv6() {
		fmt.Fprintf(b, "    bind :::%d v6only%s\n", port, proxySuffix)
	}
	b.WriteString("    mode tcp\n")

	if useSNI {
		if err := writeFrontendSNIRouting(b, nodeName, port, edgesOnPort, mirrorDomains); err != nil {
			return err
		}
	} else if len(edgesOnPort) > 0 {
		fmt.Fprintf(b, "    default_backend bk_chain_%d\n", edgesOnPort[0].ChainID)
	}
	b.WriteByte('\n')
	return nil
}

func checkConsistentUpstreamProxy(nodeName string, port int, edgesOnPort []HAProxyEdge) (bool, error) {
	if len(edgesOnPort) == 0 {
		return false, nil
	}
	first := edgesOnPort[0].UpstreamSendsProxyV2
	for _, e := range edgesOnPort[1:] {
		if e.UpstreamSendsProxyV2 != first {
			return false, fmt.Errorf("core: haproxy node %q port %d mixes upstream send_proxy_v2 and plain TCP chains", nodeName, port)
		}
	}
	return first, nil
}

func writeFrontendSNIRouting(
	b *strings.Builder,
	nodeName string,
	port int,
	edgesOnPort []HAProxyEdge,
	mirrorDomains []string,
) error {
	seenSNI := make(map[string]int64, len(edgesOnPort))
	for _, e := range edgesOnPort {
		if err := validateHAProxySNI(nodeName, port, e.DownstreamSNI); err != nil {
			return err
		}
		lowerSNI := strings.ToLower(e.DownstreamSNI)
		if prevChainID, dup := seenSNI[lowerSNI]; dup {
			return fmt.Errorf("core: duplicate SNI %q on haproxy node %q port %d (chains %d and %d)", e.DownstreamSNI, nodeName, port, prevChainID, e.ChainID)
		}
		seenSNI[lowerSNI] = e.ChainID
	}
	for _, dom := range mirrorDomains {
		if err := validateHAProxySNI(nodeName, port, dom); err != nil {
			return err
		}
		if chainID, dup := seenSNI[strings.ToLower(dom)]; dup {
			return fmt.Errorf("core: haproxy node %q port %d mirror domain %q conflicts with chain %d SNI", nodeName, port, dom, chainID)
		}
	}

	b.WriteString("    tcp-request inspect-delay 5s\n")
	b.WriteString("    tcp-request content accept if { req_ssl_hello_type 1 }\n")
	if len(mirrorDomains) > 0 {
		for _, dom := range mirrorDomains {
			fmt.Fprintf(b, "    acl waygate_sub_mirror_sni req.ssl_sni -i %s\n", dom)
		}
		b.WriteString("    use_backend waygate_sub_mirror if waygate_sub_mirror_sni\n")
	}
	for _, e := range edgesOnPort {
		fmt.Fprintf(b, "    use_backend bk_chain_%d if { req.ssl_sni -i %s }\n", e.ChainID, e.DownstreamSNI)
	}
	if len(edgesOnPort) > 0 {
		fmt.Fprintf(b, "    default_backend bk_chain_%d\n", edgesOnPort[0].ChainID)
	}
	return nil
}

func writeHAProxyMirrorBackend(b *strings.Builder, nodeName string, mirrorCfg HAProxyMirrorConfig) error {
	if err := validateHAProxyToken("mirror backend_addr", mirrorCfg.BackendAddr); err != nil {
		return fmt.Errorf("core: haproxy node %q mirror backend: %w", nodeName, err)
	}
	if mirrorCfg.BackendPort < 1 || mirrorCfg.BackendPort > 65535 {
		return fmt.Errorf("core: haproxy node %q has invalid mirror backend port %d", nodeName, mirrorCfg.BackendPort)
	}
	family := xray.TransitFamilyIPv4
	if addr, err := netip.ParseAddr(mirrorCfg.BackendAddr); err == nil && addr.Is6() {
		family = xray.TransitFamilyIPv6
	}
	target, err := formatHAProxyTarget(mirrorCfg.BackendAddr, mirrorCfg.BackendPort, family)
	if err != nil {
		return fmt.Errorf("core: haproxy node %q mirror backend: %w", nodeName, err)
	}
	b.WriteString("backend waygate_sub_mirror\n")
	b.WriteString("    mode tcp\n")
	fmt.Fprintf(b, "    server srv_waygate_sub_mirror %s send-proxy-v2\n\n", target)
	return nil
}

func writeHAProxyBackend(
	b *strings.Builder,
	nodeName string,
	cfg HAProxyCoreConfig,
	tmpl HAProxyTemplateOverrides,
	edge HAProxyEdge,
) error {
	if err := validateHAProxyToken("next_hop name", edge.NextHopName); err != nil {
		return err
	}
	if err := validateHAProxyToken("target_addr", edge.TargetAddr); err != nil {
		return err
	}
	if edge.TargetPort < 1 || edge.TargetPort > 65535 {
		return fmt.Errorf("core: haproxy node %q chain %d has invalid target_port %d", nodeName, edge.ChainID, edge.TargetPort)
	}
	if err := validateProxyV2Consistency(nodeName, cfg, edge); err != nil {
		return err
	}

	proxyFlag := ""
	if cfg.EffectiveSendProxyV2() {
		proxyFlag = " send-proxy-v2"
	}

	if xray.IsPreferTransitFamily(edge.TransitFamily) {
		return writeHAProxyPreferBackend(b, nodeName, tmpl, edge, proxyFlag)
	}

	target, err := formatHAProxyTarget(edge.TargetAddr, edge.TargetPort, edge.TransitFamily)
	if err != nil {
		return fmt.Errorf("core: haproxy node %q chain %d: %w", nodeName, edge.ChainID, err)
	}

	fmt.Fprintf(b, "backend bk_chain_%d\n", edge.ChainID)
	b.WriteString("    mode tcp\n")
	if tmpl.Balance != "" {
		fmt.Fprintf(b, "    balance %s\n", tmpl.Balance)
	}
	fmt.Fprintf(b, "    server srv_%s_c%d %s%s\n\n", edge.NextHopName, edge.ChainID, target, proxyFlag)
	return nil
}

func writeHAProxyPreferBackend(
	b *strings.Builder,
	nodeName string,
	tmpl HAProxyTemplateOverrides,
	edge HAProxyEdge,
	proxyFlag string,
) error {
	if err := validateHAProxyToken("backup_target_addr", edge.BackupTargetAddr); err != nil {
		return err
	}
	primaryFamily := xray.PrimaryTransitFamily(edge.TransitFamily)
	fallbackFamily := xray.FallbackTransitFamily(edge.TransitFamily)

	primaryTarget, err := formatHAProxyTarget(edge.TargetAddr, edge.TargetPort, primaryFamily)
	if err != nil {
		return fmt.Errorf("core: haproxy node %q chain %d primary: %w", nodeName, edge.ChainID, err)
	}
	backupTarget, err := formatHAProxyTarget(edge.BackupTargetAddr, edge.TargetPort, fallbackFamily)
	if err != nil {
		return fmt.Errorf("core: haproxy node %q chain %d backup: %w", nodeName, edge.ChainID, err)
	}

	primarySuffix := "v4"
	backupSuffix := "v6"
	if primaryFamily == xray.TransitFamilyIPv6 {
		primarySuffix = "v6"
		backupSuffix = "v4"
	}

	fmt.Fprintf(b, "backend bk_chain_%d\n", edge.ChainID)
	b.WriteString("    mode tcp\n")
	if tmpl.Balance != "" {
		fmt.Fprintf(b, "    balance %s\n", tmpl.Balance)
	}
	if tmpl.OptionRedispatch == nil {
		b.WriteString("    option redispatch\n")
	}
	if tmpl.Retries == nil {
		b.WriteString("    retries 2\n")
	}
	fmt.Fprintf(b, "    server srv_%s_c%d_%s %s check inter 5s fall 2 rise 2%s\n", edge.NextHopName, edge.ChainID, primarySuffix, primaryTarget, proxyFlag)
	fmt.Fprintf(b, "    server srv_%s_c%d_%s %s check inter 5s fall 2 rise 2 backup%s\n\n", edge.NextHopName, edge.ChainID, backupSuffix, backupTarget, proxyFlag)
	return nil
}

func validateProxyV2Consistency(nodeName string, cfg HAProxyCoreConfig, edge HAProxyEdge) error {
	if cfg.EffectiveSendProxyV2() && !edge.DownstreamAcceptProxy {
		return fmt.Errorf("core: haproxy node %q chain %d sets send_proxy_v2=true but downstream %q has accept_proxy_protocol=false", nodeName, edge.ChainID, edge.NextHopName)
	}
	if !cfg.EffectiveSendProxyV2() && edge.DownstreamAcceptProxy && edge.NextHopCoreType == CoreTypeXray {
		return fmt.Errorf("core: haproxy node %q chain %d sets send_proxy_v2=false but downstream %q requires accept_proxy_protocol=true", nodeName, edge.ChainID, edge.NextHopName)
	}
	return nil
}

func formatHAProxyTarget(addrStr string, port int, family string) (string, error) {
	addr, err := netip.ParseAddr(addrStr)
	if err != nil || !addr.IsValid() || addr.Zone() != "" || addr.Is4In6() {
		return "", fmt.Errorf("invalid target IP %q", addrStr)
	}
	switch family {
	case xray.TransitFamilyIPv6:
		if !addr.Is6() {
			return "", fmt.Errorf("ipv6 transit_family requires IPv6 target address, got %q", addrStr)
		}
		return fmt.Sprintf("[%s]:%d", addr.String(), port), nil
	case xray.TransitFamilyIPv4:
		if !addr.Is4() {
			return "", fmt.Errorf("ipv4 transit_family requires IPv4 target address, got %q", addrStr)
		}
		return fmt.Sprintf("%s:%d", addr.String(), port), nil
	case xray.TransitFamilyWG0:
		if addr.Is6() {
			return fmt.Sprintf("[%s]:%d", addr.String(), port), nil
		}
		return fmt.Sprintf("%s:%d", addr.String(), port), nil
	default:
		return "", fmt.Errorf("unsupported transit_family %q", family)
	}
}

func validateHAProxySNI(nodeName string, port int, sni string) error {
	if err := validateHAProxyToken("downstream_sni", sni); err != nil {
		return fmt.Errorf("core: haproxy node %q port %d: %w", nodeName, port, err)
	}
	if err := xray.ValidateSNI(sni); err != nil {
		return fmt.Errorf("core: haproxy node %q port %d: %w", nodeName, port, err)
	}
	return nil
}

func validateHAProxyToken(kind, val string) error {
	if val == "" {
		return fmt.Errorf("haproxy %s must be non-empty", kind)
	}
	for _, r := range val {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return fmt.Errorf("haproxy %s %q contains forbidden control or whitespace character", kind, val)
		}
		switch r {
		case ';', '#', '\'', '"', '`', '{', '}', '\\':
			return fmt.Errorf("haproxy %s %q contains forbidden character %q", kind, val, r)
		}
	}
	return nil
}

func parseHAProxyCoreConfig(rawJSON string) (HAProxyCoreConfig, error) {
	var cfg HAProxyCoreConfig
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed != "" && trimmed != "{}" {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return HAProxyCoreConfig{}, fmt.Errorf("core: invalid haproxy core_config_json: %w", err)
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			return HAProxyCoreConfig{}, errors.New("core: haproxy core_config_json must be a single JSON object")
		}
	}
	if err := validateHAProxyCoreConfig(&cfg); err != nil {
		return HAProxyCoreConfig{}, err
	}
	return cfg, nil
}

func validateHAProxyCoreConfig(cfg *HAProxyCoreConfig) error {
	if !cfg.EffectiveBindIPv4() && !cfg.EffectiveBindIPv6() {
		return errors.New("core: haproxy must enable at least one of bind_ipv4 or bind_ipv6")
	}
	if cfg.DefaultListenPort < 0 || cfg.DefaultListenPort > 65535 {
		return fmt.Errorf("core: haproxy invalid default_listen_port %d", cfg.DefaultListenPort)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.SNIRoutingMode)) {
	case "", SNIRoutingAuto:
		cfg.SNIRoutingMode = SNIRoutingAuto
	case SNIRoutingAlways:
		cfg.SNIRoutingMode = SNIRoutingAlways
	case SNIRoutingOff:
		cfg.SNIRoutingMode = SNIRoutingOff
	default:
		return fmt.Errorf("core: haproxy unsupported sni_routing_mode %q", cfg.SNIRoutingMode)
	}
	return validateHAProxyLimitsAndTimeouts(cfg)
}

func validateHAProxyLimitsAndTimeouts(cfg *HAProxyCoreConfig) error {
	bounds := []struct {
		name string
		val  int
		max  int
	}{
		{"maxconn", cfg.MaxConn, 1_000_000},
		{"timeout_connect_ms", cfg.TimeoutConnectMS, 600_000},
		{"timeout_client_sec", cfg.TimeoutClientSec, 86_400},
		{"timeout_server_sec", cfg.TimeoutServerSec, 86_400},
		{"timeout_tunnel_sec", cfg.TimeoutTunnelSec, 86_400},
	}
	for _, b := range bounds {
		if b.val < 0 || b.val > b.max {
			return fmt.Errorf("core: haproxy invalid %s %d", b.name, b.val)
		}
	}
	return nil
}

func parseHAProxyTemplateOverrides(rawTemplate string) (HAProxyTemplateOverrides, error) {
	if len(rawTemplate) > MaxTemplateBytes {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(rawTemplate), MaxTemplateBytes)
	}
	trimmed := strings.TrimSpace(rawTemplate)
	if trimmed == "" {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: haproxy template JSON is empty", ErrInvalidTemplate)
	}
	var tmpl HAProxyTemplateOverrides
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tmpl); err != nil {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: %w", ErrInvalidTemplate, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: trailing tokens after JSON object", ErrInvalidTemplate)
	}
	if tmpl.NbThread < 0 || tmpl.NbThread > 64 {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: invalid nbthread %d", ErrInvalidTemplate, tmpl.NbThread)
	}
	if tmpl.Retries != nil && (*tmpl.Retries < 0 || *tmpl.Retries > 10) {
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: invalid retries %d", ErrInvalidTemplate, *tmpl.Retries)
	}
	switch tmpl.Balance {
	case "", "roundrobin", "leastconn", "source", "first":
	default:
		return HAProxyTemplateOverrides{}, fmt.Errorf("%w: unsupported balance %q", ErrInvalidTemplate, tmpl.Balance)
	}
	return tmpl, nil
}

func applyHAProxyTemplateOverrides(dst *HAProxyCoreConfig, tmpl HAProxyTemplateOverrides) {
	if tmpl.BindIPv4 != nil {
		dst.BindIPv4 = tmpl.BindIPv4
	}
	if tmpl.BindIPv6 != nil {
		dst.BindIPv6 = tmpl.BindIPv6
	}
	if tmpl.DefaultListenPort != 0 {
		dst.DefaultListenPort = tmpl.DefaultListenPort
	}
	if tmpl.SNIRoutingMode != "" {
		dst.SNIRoutingMode = tmpl.SNIRoutingMode
	}
	if tmpl.SendProxyV2 != nil {
		dst.SendProxyV2 = tmpl.SendProxyV2
	}
	if tmpl.TCPKA != nil {
		dst.TCPKA = tmpl.TCPKA
	}
	if tmpl.SpliceAuto != nil {
		dst.SpliceAuto = tmpl.SpliceAuto
	}
	if tmpl.DontLogNull != nil {
		dst.DontLogNull = tmpl.DontLogNull
	}
	if tmpl.TCPLog != nil {
		dst.TCPLog = tmpl.TCPLog
	}
	if tmpl.MaxConn != 0 {
		dst.MaxConn = tmpl.MaxConn
	}
	if tmpl.TimeoutConnectMS != 0 {
		dst.TimeoutConnectMS = tmpl.TimeoutConnectMS
	}
	if tmpl.TimeoutClientSec != 0 {
		dst.TimeoutClientSec = tmpl.TimeoutClientSec
	}
	if tmpl.TimeoutServerSec != 0 {
		dst.TimeoutServerSec = tmpl.TimeoutServerSec
	}
	if tmpl.TimeoutTunnelSec != 0 {
		dst.TimeoutTunnelSec = tmpl.TimeoutTunnelSec
	}
}
