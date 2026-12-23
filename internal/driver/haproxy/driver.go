package haproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sort"
	"strings"
	"unicode"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/topology"
)

// CoreConfig aliases core.HAProxyCoreConfig.
type CoreConfig = core.HAProxyCoreConfig

// TemplateOverrides aliases core.HAProxyTemplateOverrides.
type TemplateOverrides = core.HAProxyTemplateOverrides

var (
	_ core.CoreDriver                  = (*Driver)(nil)
	_ core.L4EdgeValidator             = (*Driver)(nil)
	_ core.ConfigRedactor              = (*Driver)(nil)
	_ core.ExpectedInboundTagsProvider = (*Driver)(nil)
	_ core.TopologyNodeParserProvider  = (*Driver)(nil)
)

// Driver implements core.CoreDriver for HAProxy L4 TCP passthrough & SNI routing nodes.
type Driver struct{}

// New constructs an HAProxy core driver.
func New() *Driver {
	return &Driver{}
}

// ValidateL4Edges validates port/SNI uniqueness and proxy protocol consistency across HAProxy edges.
func (d *Driver) ValidateL4Edges(nc core.NodeContext, edges []core.HAProxyEdge) error {
	haCfg, err := core.ParseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON())
	if err != nil {
		return err
	}
	byPort, ports := groupHAProxyEdgesByPort(edges)
	for _, port := range ports {
		if err := validateHAProxyNodePortEdges(nc.Node.Name, port, haCfg, byPort[port]); err != nil {
			return err
		}
	}
	return nil
}

func validateHAProxyNodePortEdges(nodeName string, port int, haCfg core.HAProxyCoreConfig, edgesOnPort []core.HAProxyEdge) error {
	if _, err := checkConsistentUpstreamProxy(nodeName, port, edgesOnPort); err != nil {
		return err
	}
	sniMode := haCfg.EffectiveSNIRoutingMode()
	if len(edgesOnPort) > 1 && sniMode == core.SNIRoutingOff {
		return fmt.Errorf("core: haproxy node %q port %d has %d chains with sni_routing_mode=off", nodeName, port, len(edgesOnPort))
	}
	if sniMode == core.SNIRoutingAlways || (sniMode == core.SNIRoutingAuto && len(edgesOnPort) > 1) {
		if err := checkUniqueEdgeSNIs(nodeName, port, edgesOnPort); err != nil {
			return err
		}
	}
	for _, e := range edgesOnPort {
		if err := validateProxyV2Consistency(nodeName, haCfg, e); err != nil {
			return err
		}
	}
	return nil
}

func checkUniqueEdgeSNIs(nodeName string, port int, edgesOnPort []core.HAProxyEdge) error {
	seenSNI := make(map[string]int64, len(edgesOnPort))
	for _, e := range edgesOnPort {
		if err := validateHAProxySNI(nodeName, port, e.DownstreamSNI); err != nil {
			return err
		}
		lower := strings.ToLower(e.DownstreamSNI)
		if prevID, dup := seenSNI[lower]; dup {
			return fmt.Errorf("core: duplicate SNI %q on haproxy node %q port %d (chains %d and %d)", e.DownstreamSNI, nodeName, port, prevID, e.ChainID)
		}
		seenSNI[lower] = e.ChainID
	}
	return nil
}

// RedactConfig returns a defensive copy of HAProxy configuration bytes (no secret keys exist in L4 haproxy.cfg).
func (d *Driver) RedactConfig(raw []byte) ([]byte, error) {
	return append([]byte(nil), raw...), nil
}

// ExpectedInboundTags returns nil because HAProxy does not support live client user sync.
func (d *Driver) ExpectedInboundTags([]byte) ([]string, error) {
	return nil, nil
}

// Spec returns the static core.CoreSpec for HAProxyDriver.
func (d *Driver) Spec() core.CoreSpec {
	return core.CoreSpec{
		Type:           core.CoreTypeHAProxy,
		DisplayName:    "HAProxy (L4)",
		ConfigFormat:   core.FormatHAProxy,
		TemplateFormat: core.FormatJSON,
		Capabilities: core.CoreCapabilities{
			SupportsClientTermination: false,
			SupportsL4Passthrough:     true,
			SupportsLiveUserSync:      false,
			SupportsTrafficStats:      false,
			SupportsGracefulReload:    true,
			SupportsRawTemplate:       true,
		},
	}
}

// NormalizeCoreConfig parses, validates, and canonically serializes core.HAProxyCoreConfig JSON.
func (d *Driver) NormalizeCoreConfig(rawJSON string) (string, error) {
	cfg, err := core.ParseHAProxyCoreConfig(rawJSON)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("core: marshal haproxy core config: %w", err)
	}
	return string(b), nil
}

// ValidateNode validates a core.NodeContext configured with core_type "haproxy".
func (d *Driver) ValidateNode(nc core.NodeContext) error {
	if nc.EffectiveCoreType() != core.CoreTypeHAProxy {
		return fmt.Errorf("core: haproxy driver cannot validate core_type %q", nc.EffectiveCoreType())
	}
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return err
	}
	if err := validateHAProxyToken("node name", nc.Node.Name); err != nil {
		return err
	}
	if _, err := core.ParseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON()); err != nil {
		return err
	}
	if mode == core.ConfigModeTemplate {
		if _, err := parseHAProxyTemplateOverrides(nc.EffectiveConfigTemplate()); err != nil {
			return err
		}
	}
	if mode == core.ConfigModeRaw {
		if err := d.ValidateWireConfig([]byte(nc.EffectiveConfigTemplate())); err != nil {
			return err
		}
	}
	return nil
}

// ValidateWireConfig performs fail-closed size, control-char, and strict allowlist
// section/directive validation on raw haproxy.cfg.
func (d *Driver) ValidateWireConfig(raw []byte) error {
	return validateRawHAProxyConfig(raw)
}

// Render builds HAProxy wire configuration in managed, template, or raw mode.
func (d *Driver) Render(ctx core.RenderContext) (core.RenderedConfig, error) {
	reg := ctx.Registry
	if ctx.Compiled == nil && reg == nil {
		return core.RenderedConfig{}, fmt.Errorf("%w: driver registry is required to render haproxy without precompiled cluster", core.ErrUnknownCoreType)
	}
	nc, err := core.FindTargetNodeContext(ctx, core.CoreTypeHAProxy)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	mode, err := core.NormalizeConfigMode(nc.EffectiveConfigMode())
	if err != nil {
		return core.RenderedConfig{}, err
	}
	if mode == core.ConfigModeRaw {
		return d.renderRawMode(nc.EffectiveConfigTemplate())
	}

	haCfg, err := core.ParseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON())
	if err != nil {
		return core.RenderedConfig{}, err
	}
	var tmpl core.HAProxyTemplateOverrides
	if mode == core.ConfigModeTemplate {
		tmpl, err = parseHAProxyTemplateOverrides(nc.EffectiveConfigTemplate())
		if err != nil {
			return core.RenderedConfig{}, err
		}
		applyHAProxyTemplateOverrides(&haCfg, tmpl)
		if err := core.ValidateHAProxyCoreConfig(&haCfg); err != nil {
			return core.RenderedConfig{}, err
		}
	}

	compiled := ctx.Compiled
	if compiled == nil {
		compiled, err = core.CompileCluster(reg, ctx.State, false)
		if err != nil {
			return core.RenderedConfig{}, err
		}
	}

	edges := compiled.HAProxyEdgesByNodeID[nc.Node.ID]
	mirrorCfg := normalizeHAProxyMirrorConfig(ctx.HAProxyMirrorsByNodeID[nc.Node.ID])
	routingProfiles := topology.ResolveNodeRoutingProfiles(ctx.State, nc.Node.ID, topology.RoutingCoreTypeHAProxy)
	cfgText, err := renderHAProxyConfigText(nc, haCfg, tmpl, edges, mirrorCfg, routingProfiles)
	if err != nil {
		return core.RenderedConfig{}, err
	}
	wire := []byte(cfgText)
	redacted := append([]byte(nil), wire...)
	hash := core.SHA256Hex(wire)
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             core.FormatHAProxy,
	}, nil
}

func (d *Driver) renderRawMode(rawText string) (core.RenderedConfig, error) {
	wire := []byte(rawText)
	if err := d.ValidateWireConfig(wire); err != nil {
		return core.RenderedConfig{}, err
	}
	if !strings.HasSuffix(rawText, "\n") {
		wire = append(append([]byte(nil), wire...), '\n')
	}
	redacted := append([]byte(nil), wire...)
	hash := core.SHA256Hex(wire)
	return core.RenderedConfig{
		WireConfig:         wire,
		RedactedWireConfig: redacted,
		FullHash:           hash,
		StructuralHash:     hash,
		Format:             core.FormatHAProxy,
	}, nil
}

func renderHAProxyConfigText(
	nc core.NodeContext,
	haCfg core.HAProxyCoreConfig,
	tmpl core.HAProxyTemplateOverrides,
	edges []core.HAProxyEdge,
	mirrorCfg core.HAProxyMirrorConfig,
	routingProfiles []topology.RoutingProfileConfig,
) (string, error) {
	if err := validateHAProxyToken("node name", nc.Node.Name); err != nil {
		return "", err
	}
	rateLimits, cidrRejects, sniRejects, sniBackends, err := collectHAProxyRoutingRules(routingProfiles)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	writeHAProxyGlobal(&b, haCfg, tmpl)
	writeHAProxyDefaults(&b, haCfg, tmpl)

	if len(edges) == 0 && len(mirrorCfg.Domains) == 0 {
		return b.String(), nil
	}
	if err := validateHAProxyBackendTargets(nc.Node.Name, edges, sniBackends); err != nil {
		return "", err
	}

	edgesByPort, ports := groupHAProxyEdgesByPort(edges)
	if len(mirrorCfg.Domains) > 0 {
		if _, has443 := edgesByPort[topology.DefaultPublicPort]; !has443 {
			ports = append(ports, topology.DefaultPublicPort)
			sort.Ints(ports)
		}
	}
	for _, port := range ports {
		var portMirrors []string
		if port == topology.DefaultPublicPort {
			portMirrors = mirrorCfg.Domains
		}
		if err := writeHAProxyFrontend(&b, nc.Node.Name, port, haCfg, edgesByPort[port], portMirrors, rateLimits, cidrRejects, sniRejects, sniBackends); err != nil {
			return "", err
		}
	}

	sortedEdges := make([]core.HAProxyEdge, len(edges))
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

func normalizeHAProxyMirrorConfig(raw core.HAProxyMirrorConfig) core.HAProxyMirrorConfig {
	if len(raw.Domains) == 0 {
		return core.HAProxyMirrorConfig{}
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
		return core.HAProxyMirrorConfig{}
	}
	addr := strings.TrimSpace(raw.BackendAddr)
	if addr == "" {
		addr = "127.0.0.1"
	}
	port := raw.BackendPort
	if port <= 0 {
		port = proto.DefaultHAProxyMirrorLoopbackPort
	}
	return core.HAProxyMirrorConfig{
		Domains:     domains,
		BackendAddr: addr,
		BackendPort: port,
	}
}

func writeHAProxyGlobal(b *strings.Builder, cfg core.HAProxyCoreConfig, tmpl core.HAProxyTemplateOverrides) {
	b.WriteString("global\n")
	fmt.Fprintf(b, "    maxconn %d\n", cfg.EffectiveMaxConn())
	if tmpl.NbThread > 0 {
		fmt.Fprintf(b, "    nbthread %d\n", tmpl.NbThread)
	}
	b.WriteByte('\n')
}

func writeHAProxyDefaults(b *strings.Builder, cfg core.HAProxyCoreConfig, tmpl core.HAProxyTemplateOverrides) {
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

func groupHAProxyEdgesByPort(edges []core.HAProxyEdge) (map[int][]core.HAProxyEdge, []int) {
	byPort := make(map[int][]core.HAProxyEdge)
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
	cfg core.HAProxyCoreConfig,
	edgesOnPort []core.HAProxyEdge,
	mirrorDomains []string,
) (bool, error) {
	sniMode := cfg.EffectiveSNIRoutingMode()
	if len(mirrorDomains) > 0 && sniMode == core.SNIRoutingOff {
		return false, fmt.Errorf("core: haproxy node %q port %d has haproxy_sni mirrors with sni_routing_mode=off", nodeName, port)
	}
	if len(edgesOnPort) > 1 && sniMode == core.SNIRoutingOff {
		return false, fmt.Errorf("core: haproxy node %q port %d has %d chains with sni_routing_mode=off", nodeName, port, len(edgesOnPort))
	}
	return len(mirrorDomains) > 0 || sniMode == core.SNIRoutingAlways || (sniMode == core.SNIRoutingAuto && len(edgesOnPort) > 1), nil
}

func writeHAProxyFrontend(
	b *strings.Builder,
	nodeName string,
	port int,
	cfg core.HAProxyCoreConfig,
	edgesOnPort []core.HAProxyEdge,
	mirrorDomains []string,
	rateLimits []topology.RoutingRuleConfig,
	cidrRejects []topology.RoutingRuleConfig,
	sniRejects []topology.RoutingRuleConfig,
	sniBackends []topology.RoutingRuleConfig,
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
	if len(sniRejects) > 0 || len(sniBackends) > 0 {
		useSNI = true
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
	writeHAProxyPreSNIRules(b, rateLimits, cidrRejects)

	if useSNI {
		if err := writeFrontendSNIRouting(b, nodeName, port, edgesOnPort, mirrorDomains, sniRejects, sniBackends); err != nil {
			return err
		}
	} else if len(edgesOnPort) > 0 {
		fmt.Fprintf(b, "    default_backend bk_chain_%d\n", edgesOnPort[0].ChainID)
	}
	b.WriteByte('\n')
	return nil
}

func checkConsistentUpstreamProxy(nodeName string, port int, edgesOnPort []core.HAProxyEdge) (bool, error) {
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
	edgesOnPort []core.HAProxyEdge,
	mirrorDomains []string,
	sniRejects []topology.RoutingRuleConfig,
	sniBackends []topology.RoutingRuleConfig,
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
	// Evaluate SNI reject rules before `content accept`, which stops tcp-request content evaluation on match.
	if err := writeHAProxySNIRejectRules(b, nodeName, port, sniRejects); err != nil {
		return err
	}
	b.WriteString("    tcp-request content accept if { req_ssl_hello_type 1 }\n")
	if err := writeHAProxySNIBackendRules(b, nodeName, port, edgesOnPort, sniBackends); err != nil {
		return err
	}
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

func writeHAProxyMirrorBackend(b *strings.Builder, nodeName string, mirrorCfg core.HAProxyMirrorConfig) error {
	if err := validateHAProxyToken("mirror backend_addr", mirrorCfg.BackendAddr); err != nil {
		return fmt.Errorf("core: haproxy node %q mirror backend: %w", nodeName, err)
	}
	if mirrorCfg.BackendPort < 1 || mirrorCfg.BackendPort > 65535 {
		return fmt.Errorf("core: haproxy node %q has invalid mirror backend port %d", nodeName, mirrorCfg.BackendPort)
	}
	family := topology.TransitFamilyIPv4
	if addr, err := netip.ParseAddr(mirrorCfg.BackendAddr); err == nil && addr.Is6() {
		family = topology.TransitFamilyIPv6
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
	cfg core.HAProxyCoreConfig,
	tmpl core.HAProxyTemplateOverrides,
	edge core.HAProxyEdge,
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

	if topology.IsPreferTransitFamily(edge.TransitFamily) {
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
	tmpl core.HAProxyTemplateOverrides,
	edge core.HAProxyEdge,
	proxyFlag string,
) error {
	if err := validateHAProxyToken("backup_target_addr", edge.BackupTargetAddr); err != nil {
		return err
	}
	primaryFamily := topology.PrimaryTransitFamily(edge.TransitFamily)
	fallbackFamily := topology.FallbackTransitFamily(edge.TransitFamily)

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
	if primaryFamily == topology.TransitFamilyIPv6 {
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

func validateProxyV2Consistency(nodeName string, cfg core.HAProxyCoreConfig, edge core.HAProxyEdge) error {
	if cfg.EffectiveSendProxyV2() && !edge.DownstreamAcceptProxy {
		return fmt.Errorf("core: haproxy node %q chain %d sets send_proxy_v2=true but downstream %q has accept_proxy_protocol=false", nodeName, edge.ChainID, edge.NextHopName)
	}
	if !cfg.EffectiveSendProxyV2() && edge.DownstreamAcceptProxy && edge.NextHopCoreType == core.CoreTypeXray {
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
	case topology.TransitFamilyIPv6:
		if !addr.Is6() {
			return "", fmt.Errorf("ipv6 transit_family requires IPv6 target address, got %q", addrStr)
		}
		return fmt.Sprintf("[%s]:%d", addr.String(), port), nil
	case topology.TransitFamilyIPv4:
		if !addr.Is4() {
			return "", fmt.Errorf("ipv4 transit_family requires IPv4 target address, got %q", addrStr)
		}
		return fmt.Sprintf("%s:%d", addr.String(), port), nil
	case topology.TransitFamilyWG0:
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
	if err := topology.ValidateSNI(sni); err != nil {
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

func parseHAProxyTemplateOverrides(rawTemplate string) (core.HAProxyTemplateOverrides, error) {
	if len(rawTemplate) > core.MaxTemplateBytes {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: %d bytes > limit %d", core.ErrConfigTooLarge, len(rawTemplate), core.MaxTemplateBytes)
	}
	trimmed := strings.TrimSpace(rawTemplate)
	if trimmed == "" {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: haproxy template JSON is empty", core.ErrInvalidTemplate)
	}
	var tmpl core.HAProxyTemplateOverrides
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tmpl); err != nil {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: %w", core.ErrInvalidTemplate, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: trailing tokens after JSON object", core.ErrInvalidTemplate)
	}
	if tmpl.NbThread < 0 || tmpl.NbThread > 64 {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: invalid nbthread %d", core.ErrInvalidTemplate, tmpl.NbThread)
	}
	if tmpl.Retries != nil && (*tmpl.Retries < 0 || *tmpl.Retries > 10) {
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: invalid retries %d", core.ErrInvalidTemplate, *tmpl.Retries)
	}
	switch tmpl.Balance {
	case "", "roundrobin", "leastconn", "source", "first":
	default:
		return core.HAProxyTemplateOverrides{}, fmt.Errorf("%w: unsupported balance %q", core.ErrInvalidTemplate, tmpl.Balance)
	}
	return tmpl, nil
}

func applyHAProxyTemplateOverrides(dst *core.HAProxyCoreConfig, tmpl core.HAProxyTemplateOverrides) {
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

// ValidateToken validates an HAProxy config token against control/injection characters.
func ValidateToken(kind, val string) error { return validateHAProxyToken(kind, val) }
