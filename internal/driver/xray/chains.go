package xray

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

func resolveNodeSniffing(vn topology.CompiledNode, hasFreedomEgress bool, forceDomainSniff bool) *SniffingConfig {
	dest := vn.SniffingDestOverride
	if len(dest) == 0 {
		dest = defaultSniffingDestOverride
	}
	enabled := topology.ResolveNodeToggle(vn.SniffingMode, hasFreedomEgress)
	if forceDomainSniff && (vn.SniffingMode == "" || vn.SniffingMode == topology.SniffingModeAuto) {
		enabled = true
	}
	return &SniffingConfig{
		Enabled:      enabled,
		DestOverride: append([]string(nil), dest...),
		RouteOnly:    vn.Cfg.SniffingRouteOnly,
	}
}

// BuildNodeConfigFromCompiled builds an Xray node Config from an already-compiled
// ClusterState snapshot without recompiling the cluster graph.
func BuildNodeConfigFromCompiled(state topology.ClusterState, compiled *topology.CompiledCluster, nodeName string) (*Config, error) {
	if compiled == nil {
		return buildGraphNodeConfig(state, nodeName)
	}
	vn, ok := compiled.NodeByName(nodeName)
	if !ok {
		return nil, fmt.Errorf("xray: node %q not found", nodeName)
	}
	if vn.CoreType != topology.CoreTypeXray {
		return nil, fmt.Errorf("xray: node %q uses core_type %q (not xray)", vn.Cfg.Name, vn.CoreType)
	}
	if err := topology.ValidateNodeXHTTPDownload(vn, compiled.NodesByID, compiled.Defaults); err != nil {
		return nil, err
	}

	clientGroups, err := compiled.NodeClientGroups(vn.Cfg.ID)
	if err != nil {
		return nil, err
	}
	transitEdges := compiled.NodeTransitEdges(vn.Cfg.ID)

	// Unused node: minimal fail-closed config (api inbound + block outbound + base rules + catch-all).
	if len(clientGroups) == 0 && len(transitEdges) == 0 {
		return buildMinimalFailClosedConfig(compiled.Defaults.APIPort, topology.ResolveNodeDomainStrategy(vn, false))
	}

	hasFreedomEgress := compiled.NodeHasFreedomEgress(vn.Cfg.ID)
	domainStrategy := topology.ResolveNodeDomainStrategy(vn, hasFreedomEgress)
	blockPrivateIPs := topology.ResolveNodeToggle(vn.BlockPrivateIPs, hasFreedomEgress)

	b := &graphNodeBuilder{
		state:            state,
		compiled:         *compiled,
		vn:               vn,
		clientGroups:     clientGroups,
		transitEdges:     transitEdges,
		usedPorts:        map[int]string{compiled.Defaults.APIPort: "api"},
		bindRegistry:     map[int]*topology.PortBindState{},
		seenInbTags:      map[string]struct{}{},
		inbounds:         []InboundConfig{buildAPIInbound(compiled.Defaults.APIPort)},
		rules:            baseRoutingRules(blockPrivateIPs),
		seenOutTags:      make(map[string]struct{}),
		seenBalTags:      make(map[string]struct{}),
		domainStrategy:   domainStrategy,
		sniffing:         resolveNodeSniffing(vn, hasFreedomEgress, topology.NodeHasDomainRoutingRules(state, vn.Cfg.ID)),
		transitXMux:      topology.ResolveTransitXMux(vn, compiled.Defaults),
		transitKeepAlive: topology.ResolveTransitKeepAlive(vn, compiled.Defaults),
	}
	if err := b.registerPortBind("api", "127.0.0.1", compiled.Defaults.APIPort, false); err != nil {
		return nil, err
	}
	return b.build()
}

// BuildNodeConfigWithOptions compiles state with explicit topology options and builds an Xray Config.
func BuildNodeConfigWithOptions(state topology.ClusterState, nodeName string, opts topology.CompileOptions) (*Config, error) {
	if _, err := topology.FindNode(state.Nodes, nodeName); err != nil {
		return nil, err
	}
	compiled, err := topology.CompileClusterWithOptions(state, opts)
	if err != nil {
		return nil, err
	}
	return BuildNodeConfigFromCompiled(state, &compiled, nodeName)
}

func buildGraphNodeConfig(state topology.ClusterState, nodeName string) (*Config, error) {
	return BuildNodeConfigWithOptions(state, nodeName, topology.CompileOptions{RequireGatewayConfig: true})
}

func buildMinimalFailClosedConfig(apiPort int, domainStrategy string) (*Config, error) {
	blockRaw, err := marshalBlackholeOutbound("block")
	if err != nil {
		return nil, err
	}
	rules := baseRoutingRules(true)
	rules = append(rules, RoutingRule{
		Type:        "field",
		Network:     "tcp,udp",
		OutboundTag: "block",
	})
	return assembleConfig([]InboundConfig{buildAPIInbound(apiPort)}, []json.RawMessage{blockRaw}, rules, domainStrategy), nil
}

type graphNodeBuilder struct {
	state               topology.ClusterState
	compiled            topology.CompiledCluster
	vn                  topology.CompiledNode
	clientGroups        []topology.ClientListenerGroup
	transitEdges        []topology.TransitEdge
	usedPorts           map[int]string
	bindRegistry        map[int]*topology.PortBindState
	seenInbTags         map[string]struct{}
	inbounds            []InboundConfig
	outbounds           []json.RawMessage
	balancers           []BalancerConfig
	observatorySubjects []string
	rules               []RoutingRule
	seenOutTags         map[string]struct{}
	seenBalTags         map[string]struct{}
	domainStrategy      string
	sniffing            *SniffingConfig
	transitXMux         *topology.XHTTPXMuxSettings
	transitKeepAlive    int
}

func (b *graphNodeBuilder) registerPortBind(tag, listen string, port int, v6Only bool) error {
	if _, dup := b.seenInbTags[tag]; dup {
		return fmt.Errorf("xray: node %q duplicate inbound tag %q", b.vn.Cfg.Name, tag)
	}
	b.seenInbTags[tag] = struct{}{}
	if tag != "api" && port == b.compiled.Defaults.APIPort {
		return fmt.Errorf("xray: node %q listener %s port %d collides with api_port (%d)", b.vn.Cfg.Name, tag, port, b.compiled.Defaults.APIPort)
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(listen))
	if err != nil || !addr.IsValid() {
		return fmt.Errorf("xray: node %q listener %s has invalid listen address %q", b.vn.Cfg.Name, tag, listen)
	}
	addr = addr.Unmap()
	state := b.bindRegistry[port]
	if state == nil {
		state = &topology.PortBindState{Scope: "listener"}
		b.bindRegistry[port] = state
	}
	return topology.RecordPortBind(state, b.vn.Cfg.Name, topology.TransitListenerSpec{
		Tag:     tag,
		Listen:  listen,
		Port:    port,
		Sockopt: &topology.SockoptSettings{V6Only: v6Only},
	}, addr)
}

func (b *graphNodeBuilder) build() (*Config, error) {
	transitPort, err := topology.EffectiveNodeTransitPort(b.vn)
	if err != nil {
		return nil, err
	}
	groups, err := b.groupTransitEdges()
	if err != nil {
		return nil, err
	}
	needPrimaryTransitReality := hasPrimaryPublicRealityGroup(groups)
	needPrimaryReality := b.hasPrimaryRealityClientGroup() || needPrimaryTransitReality
	realityDest, err := b.prepareRealityAndTransitGroups(groups, transitPort, needPrimaryTransitReality, needPrimaryReality)
	if err != nil {
		return nil, err
	}

	if err := b.appendRoutingProfileRules(b.compiled.NodeHasFreedomEgress(b.vn.Cfg.ID)); err != nil {
		return nil, err
	}
	if err := b.appendClientSections(realityDest, transitPort, needPrimaryReality); err != nil {
		return nil, err
	}
	if err := b.appendTransitGroups(groups, realityDest); err != nil {
		return nil, err
	}

	blockRaw, err := marshalBlackholeOutbound("block")
	if err != nil {
		return nil, err
	}
	b.outbounds = append(b.outbounds, blockRaw)
	if err := topology.ValidateDialerProxyGraph(b.outbounds); err != nil {
		return nil, err
	}
	b.rules = append(b.rules, RoutingRule{
		Type:        "field",
		Network:     "tcp,udp",
		OutboundTag: "block",
	})
	cfg := assembleConfig(b.inbounds, b.outbounds, b.rules, b.domainStrategy)
	if len(b.balancers) > 0 {
		sort.Slice(b.balancers, func(i, j int) bool {
			return b.balancers[i].Tag < b.balancers[j].Tag
		})
		cfg.Routing.Balancers = b.balancers
		cfg.Observatory = buildObservatoryConfig(b.observatorySubjects)
	}
	return cfg, nil
}

func buildObservatoryConfig(rawSubjects []string) *ObservatoryConfig {
	seen := make(map[string]struct{}, len(rawSubjects))
	subjects := make([]string, 0, len(rawSubjects))
	for _, s := range rawSubjects {
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		subjects = append(subjects, s)
	}
	sort.Strings(subjects)
	return &ObservatoryConfig{
		SubjectSelector:   subjects,
		ProbeURL:          topology.DefaultObservatoryProbeURL,
		ProbeInterval:     topology.DefaultObservatoryProbeInterval,
		EnableConcurrency: true,
	}
}

func (b *graphNodeBuilder) prepareRealityAndTransitPorts(transitPort int, needTransitReality, needReality bool) (string, error) {
	var realityDest string
	if needReality {
		var err error
		realityDest, err = topology.ResolveRealityDest(b.vn.Cfg, topology.CollectClusterIPs(b.state.Nodes))
		if err != nil {
			return "", err
		}
		if err := topology.ValidateServerRealityParams(b.vn.Cfg); err != nil {
			return "", err
		}
		if err := b.checkSelfStealCoverPort(b.compiled.Defaults.APIPort, "api"); err != nil {
			return "", err
		}
	}

	if len(b.transitEdges) > 0 {
		if prev, exists := b.usedPorts[transitPort]; exists {
			return "", fmt.Errorf("xray: node %q port %d collision between %s and transit", b.vn.Cfg.Name, transitPort, prev)
		}
		b.usedPorts[transitPort] = "transit"
		if needTransitReality {
			if err := b.checkSelfStealCoverPort(transitPort, "transit_port"); err != nil {
				return "", err
			}
		}
	}
	return realityDest, nil
}

func (b *graphNodeBuilder) checkSelfStealCoverPort(port int, label string) error {
	mode := b.vn.Cfg.RealityMode
	if mode != "" && mode != topology.RealityModeSelfSteal {
		return nil
	}
	if b.vn.Cfg.CoverTLSPort == port {
		return fmt.Errorf("xray: node %q cover_tls_port (%d) must not equal %s (%d)", b.vn.Cfg.Name, b.vn.Cfg.CoverTLSPort, label, port)
	}
	return nil
}

func (b *graphNodeBuilder) hasPrimaryRealityClientGroup() bool {
	for _, g := range b.clientGroups {
		if g.Inbound.Tag == "" && g.Inbound.SecurityMode == topology.SecurityModeReality {
			return true
		}
	}
	return false
}

func (b *graphNodeBuilder) appendClientSections(primaryRealityDest string, transitPort int, needPrimaryReality bool) error {
	clusterIPs := topology.CollectClusterIPs(b.state.Nodes)
	apiPort := b.compiled.Defaults.APIPort

	groupDests := make([]string, len(b.clientGroups))
	for i, g := range b.clientGroups {
		dest, err := b.validateAndResolveClientGroup(g, primaryRealityDest, transitPort, apiPort, needPrimaryReality, clusterIPs)
		if err != nil {
			return err
		}
		groupDests[i] = dest
	}
	if err := b.checkCrossGroupCoverPortCollisions(); err != nil {
		return err
	}

	for i, g := range b.clientGroups {
		if err := b.appendSingleClientGroup(g, groupDests[i]); err != nil {
			return err
		}
	}
	return nil
}

func (b *graphNodeBuilder) validateAndResolveClientGroup(
	g topology.ClientListenerGroup,
	primaryRealityDest string,
	transitPort, apiPort int,
	needPrimaryReality bool,
	clusterIPs []netip.Addr,
) (string, error) {
	if g.ListenPort == transitPort {
		return "", fmt.Errorf("xray: node %q client port %d collides with transit_port (%d)", b.vn.Cfg.Name, g.ListenPort, transitPort)
	}
	for _, tin := range b.vn.Hints.TransitInbounds {
		if tin.Enabled && g.ListenPort == tin.Port {
			return "", fmt.Errorf("xray: node %q client port %d collides with transit_inbound %q (%d)", b.vn.Cfg.Name, g.ListenPort, tin.Tag, tin.Port)
		}
	}
	if prev, exists := b.usedPorts[g.ListenPort]; exists {
		return "", fmt.Errorf("xray: node %q client port %d collides with %s (%d)", b.vn.Cfg.Name, g.ListenPort, prev, g.ListenPort)
	}
	if g.ListenPort == apiPort {
		return "", fmt.Errorf("xray: node %q client port %d collides with api_port (%d)", b.vn.Cfg.Name, g.ListenPort, apiPort)
	}
	if needPrimaryReality {
		if err := b.checkSelfStealCoverPort(g.ListenPort, fmt.Sprintf("client port %d", g.ListenPort)); err != nil {
			return "", err
		}
	}
	if g.Inbound.SecurityMode != topology.SecurityModeReality {
		return "", nil
	}
	if g.Inbound.Tag == "" {
		return primaryRealityDest, nil
	}
	dest, err := topology.ResolveInboundRealityDest(b.vn, g.Inbound, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := topology.CheckInboundCoverPortConflict(b.vn.Cfg.Name, g.Inbound, apiPort, "api"); err != nil {
		return "", err
	}
	if len(b.transitEdges) > 0 {
		if err := topology.CheckInboundCoverPortConflict(b.vn.Cfg.Name, g.Inbound, transitPort, "transit_port"); err != nil {
			return "", err
		}
	}
	return dest, nil
}

func (b *graphNodeBuilder) checkCrossGroupCoverPortCollisions() error {
	for _, src := range b.clientGroups {
		if src.Inbound.SecurityMode != topology.SecurityModeReality {
			continue
		}
		for _, dst := range b.clientGroups {
			if err := topology.CheckInboundCoverPortConflict(b.vn.Cfg.Name, src.Inbound, dst.ListenPort, fmt.Sprintf("client port %d", dst.ListenPort)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *graphNodeBuilder) appendSingleClientGroup(g topology.ClientListenerGroup, realityDest string) error {
	inb := g.Inbound
	for _, spec := range g.Specs {
		v6Only := spec.Sockopt != nil && spec.Sockopt.V6Only
		if err := b.registerPortBind(spec.Tag, spec.Listen, spec.Port, v6Only); err != nil {
			return err
		}
	}

	flow := topology.ClientFlowForTransport(inb.Transport)
	clients, err := topology.MergePortClients(g.Chains, b.compiled.UsersByChain, flow, b.vn.Cfg.Name, g.ListenPort)
	if err != nil {
		return err
	}

	clientTags := make([]string, 0, len(g.Specs))
	for _, spec := range g.Specs {
		b.inbounds = append(b.inbounds, buildVLESSInboundWithOptions(vlessInboundOptions{
			tag:                 spec.Tag,
			listen:              spec.Listen,
			port:                spec.Port,
			clients:             clients,
			transport:           inb.Transport,
			securityMode:        inb.SecurityMode,
			dest:                realityDest,
			sni:                 inb.RealitySNI,
			privateKey:          b.vn.Cfg.RealityPrivateKey,
			shortIDs:            inb.ShortIDs,
			tlsCertFile:         inb.TLSCertFile,
			tlsKeyFile:          inb.TLSKeyFile,
			tlsSNI:              inb.TLSSNI,
			tlsALPN:             inb.TLSALPN,
			tlsRejectUnknownSNI: inb.TLSRejectUnknownSNI,
			xhttpMode:           inb.XHTTPMode,
			xhttpPath:           inb.XHTTPPath,
			xhttpHost:           inb.XHTTPHost,
			xPadding:            inb.XPaddingBytes,
			xmux:                inb.ClientXMux,
			wsPath:              inb.WSPath,
			wsHost:              inb.WSHost,
			grpcServiceName:     inb.GRPCServiceName,
			httpUpgradePath:     inb.HTTPUpgradePath,
			httpUpgradeHost:     inb.HTTPUpgradeHost,
			sockopt:             spec.Sockopt,
			sniffing:            b.sniffing,
		}))
		clientTags = append(clientTags, spec.Tag)
	}

	for _, c := range g.Chains {
		if err := b.appendChainTargetOutbound(c, c.TerminatingIdx); err != nil {
			return err
		}
	}

	b.appendClientPortRoutingRules(g.Chains, clientTags)
	return nil
}

func (b *graphNodeBuilder) appendClientPortRoutingRules(chainsOnPort []topology.CompiledChain, clientTags []string) {
	if len(chainsOnPort) == 1 {
		target := topology.ClientChainTarget(chainsOnPort[0])
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), clientTags...),
			OutboundTag: target.OutboundTag,
			BalancerTag: target.BalancerTag,
		})
		return
	}

	// Chains #2..K (ordered by ID ASC) get per-User routing rules ahead of primary chain #1,
	// ONLY when they have at least 1 active user (never emit empty User: []!).
	for _, c := range chainsOnPort[1:] {
		users := b.compiled.UsersByChain[c.Cfg.ID]
		if len(users) == 0 {
			continue
		}
		emails := make([]string, len(users))
		for i, u := range users {
			emails[i] = u.Email
		}
		target := topology.ClientChainTarget(c)
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), clientTags...),
			User:        emails,
			OutboundTag: target.OutboundTag,
			BalancerTag: target.BalancerTag,
		})
	}
	primaryTarget := topology.ClientChainTarget(chainsOnPort[0])
	b.rules = append(b.rules, RoutingRule{
		Type:        "field",
		InboundTag:  append([]string(nil), clientTags...),
		OutboundTag: primaryTarget.OutboundTag,
		BalancerTag: primaryTarget.BalancerTag,
	})
}

func (b *graphNodeBuilder) appendOutboundUnique(tag string, raw json.RawMessage) error {
	if _, exists := b.seenOutTags[tag]; exists {
		return fmt.Errorf("xray: duplicate outbound tag %q on node %q", tag, b.vn.Cfg.Name)
	}
	b.seenOutTags[tag] = struct{}{}
	b.outbounds = append(b.outbounds, raw)
	return nil
}

func (b *graphNodeBuilder) appendBalancerUnique(bal BalancerConfig) error {
	if _, exists := b.seenBalTags[bal.Tag]; exists {
		return fmt.Errorf("xray: duplicate balancer tag %q on node %q", bal.Tag, b.vn.Cfg.Name)
	}
	b.seenBalTags[bal.Tag] = struct{}{}
	b.balancers = append(b.balancers, bal)
	return nil
}

func (b *graphNodeBuilder) appendGatewaySegment(c topology.CompiledChain, startIdx int) (int, string, error) {
	lastGWTag := ""
	r := startIdx
	for ; r < len(c.Hops) && c.Hops[r].Kind == topology.ChainHopKindGateway; r++ {
		gwTag := fmt.Sprintf("gw-c%d-h%d", c.Cfg.ID, c.Hops[r].HopOrder)
		if c.Hops[r].GatewayConfig == nil {
			return 0, "", fmt.Errorf("xray: chain %d hop %d gateway config is required", c.Cfg.ID, c.Hops[r].HopOrder)
		}
		raw, err := c.Hops[r].GatewayConfig.BuildXrayOutbound(gwTag)
		if err != nil {
			return 0, "", fmt.Errorf("xray: chain %d hop %d gateway outbound: %w", c.Cfg.ID, c.Hops[r].HopOrder, err)
		}
		if lastGWTag != "" {
			raw, err = InjectOutboundDialerProxy(raw, lastGWTag)
			if err != nil {
				return 0, "", fmt.Errorf("xray: chain %d hop %d dialerProxy: %w", c.Cfg.ID, c.Hops[r].HopOrder, err)
			}
		}
		if err := b.appendOutboundUnique(gwTag, raw); err != nil {
			return 0, "", err
		}
		lastGWTag = gwTag
	}
	return r, lastGWTag, nil
}

func (b *graphNodeBuilder) appendChainEgressOutbound(c topology.CompiledChain, dialerTag string) error {
	tag := fmt.Sprintf("egress-c%d", c.Cfg.ID)
	switch c.Cfg.EgressMode {
	case topology.ChainModeDirect:
		if dialerTag != "" {
			return nil
		}
		raw, err := marshalFreedomOutbound(tag)
		if err != nil {
			return err
		}
		return b.appendOutboundUnique(tag, raw)
	case topology.ChainModeGateway:
		if c.Cfg.GatewayConfig == nil {
			return fmt.Errorf("xray: chain %d gateway config is required", c.Cfg.ID)
		}
		raw, err := c.Cfg.GatewayConfig.BuildXrayOutbound(tag)
		if err != nil {
			return err
		}
		if dialerTag != "" {
			raw, err = InjectOutboundDialerProxy(raw, dialerTag)
			if err != nil {
				return err
			}
		}
		return b.appendOutboundUnique(tag, raw)
	default:
		return fmt.Errorf("xray: chain %d unsupported egress_mode %q", c.Cfg.ID, c.Cfg.EgressMode)
	}
}

func (b *graphNodeBuilder) appendChainTargetOutbound(c topology.CompiledChain, curHopOrder int) error {
	startIdx := curHopOrder + 1
	if curHopOrder >= 0 && curHopOrder < len(c.Hops) && c.Hops[curHopOrder].PoolGroup != "" {
		startIdx = topology.HopPoolEndIdx(c.Hops, curHopOrder) + 1
	}
	nextIdx, lastGWTag, err := b.appendGatewaySegment(c, startIdx)
	if err != nil {
		return err
	}
	if nextIdx < len(c.Hops) {
		nextHop := c.Hops[nextIdx]
		if nextHop.PoolGroup != "" {
			endIdx := topology.HopPoolEndIdx(c.Hops, nextIdx)
			if endIdx > nextIdx {
				return b.appendPoolNextHopOutbounds(c.Cfg.ID, c.Hops, nextIdx, endIdx, lastGWTag)
			}
		}
		nextVN := b.compiled.NodesByID[nextHop.NodeID]
		if topology.HopUsesBalancer(nextHop) {
			return b.appendBalancedNextHopOutbounds(c.Cfg.ID, nextHop, nextVN, lastGWTag)
		}
		tag := fmt.Sprintf("hop-c%d-h%d", c.Cfg.ID, nextHop.HopOrder)
		raw, err := b.buildNextHopOutbound(tag, nextHop, nextVN, lastGWTag)
		if err != nil {
			return err
		}
		return b.appendOutboundUnique(tag, raw)
	}
	return b.appendChainEgressOutbound(c, lastGWTag)
}

func (b *graphNodeBuilder) appendBalancedNextHopOutbounds(chainID int64, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, dialerTag string) error {
	fbTag := strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	if topology.IsPreferTransitFamily(nextHop.TransitFamily) {
		if fbTag == "" {
			return b.appendPreferNextHopOutbounds(chainID, nextHop, nextVN, dialerTag)
		}
		return b.appendPreferWithFallbackInboundOutbounds(chainID, nextHop, nextVN, fbTag, dialerTag)
	}
	return b.appendFallbackInboundOutbounds(chainID, nextHop, nextVN, fbTag, dialerTag)
}

func (b *graphNodeBuilder) appendFallbackInboundOutbounds(chainID int64, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, fbInboundTag, dialerTag string) error {
	primaryTag := fmt.Sprintf("hop-c%d-h%d-pri", chainID, nextHop.HopOrder)
	fallbackTag := fmt.Sprintf("hop-c%d-h%d-fb", chainID, nextHop.HopOrder)

	primaryRaw, err := b.buildPublicNextHopOutboundForInbound(primaryTag, nextHop, nextVN, nextHop.TransitInboundTag, nextHop.TransitFamily, dialerTag)
	if err != nil {
		return err
	}
	fallbackRaw, err := b.buildPublicNextHopOutboundForInbound(fallbackTag, nextHop, nextVN, fbInboundTag, nextHop.TransitFamily, dialerTag)
	if err != nil {
		return err
	}
	if err := b.appendOutboundUnique(primaryTag, primaryRaw); err != nil {
		return err
	}
	if err := b.appendOutboundUnique(fallbackTag, fallbackRaw); err != nil {
		return err
	}
	balTag := fmt.Sprintf("bal-c%d-h%d", chainID, nextHop.HopOrder)
	if err := b.appendBalancerUnique(BalancerConfig{
		Tag:         balTag,
		Selector:    []string{primaryTag},
		Strategy:    &BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: fallbackTag,
	}); err != nil {
		return err
	}
	b.observatorySubjects = append(b.observatorySubjects, primaryTag)
	return nil
}

func (b *graphNodeBuilder) appendPreferWithFallbackInboundOutbounds(chainID int64, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, fbInboundTag, dialerTag string) error {
	primaryFam := topology.PrimaryTransitFamily(nextHop.TransitFamily)
	secondaryFam := topology.FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, topology.TransitFamilyTagSuffix(primaryFam))
	secondaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, topology.TransitFamilyTagSuffix(secondaryFam))
	fallbackTag := fmt.Sprintf("hop-c%d-h%d-fb", chainID, nextHop.HopOrder)

	primaryRaw, err := b.buildPublicNextHopOutboundForInbound(primaryTag, nextHop, nextVN, nextHop.TransitInboundTag, primaryFam, dialerTag)
	if err != nil {
		return err
	}
	secondaryRaw, err := b.buildPublicNextHopOutboundForInbound(secondaryTag, nextHop, nextVN, nextHop.TransitInboundTag, secondaryFam, dialerTag)
	if err != nil {
		return err
	}
	fallbackRaw, err := b.buildPublicNextHopOutboundForInbound(fallbackTag, nextHop, nextVN, fbInboundTag, topology.TransitFamilyIPv4, dialerTag)
	if err != nil {
		return err
	}
	if err := b.appendOutboundUnique(primaryTag, primaryRaw); err != nil {
		return err
	}
	if err := b.appendOutboundUnique(secondaryTag, secondaryRaw); err != nil {
		return err
	}
	if err := b.appendOutboundUnique(fallbackTag, fallbackRaw); err != nil {
		return err
	}
	balTag := fmt.Sprintf("bal-c%d-h%d", chainID, nextHop.HopOrder)
	if err := b.appendBalancerUnique(BalancerConfig{
		Tag:         balTag,
		Selector:    []string{primaryTag, secondaryTag},
		Strategy:    &BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: fallbackTag,
	}); err != nil {
		return err
	}
	b.observatorySubjects = append(b.observatorySubjects, primaryTag, secondaryTag)
	return nil
}

func (b *graphNodeBuilder) appendPreferNextHopOutbounds(chainID int64, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, dialerTag string) error {
	primaryFam := topology.PrimaryTransitFamily(nextHop.TransitFamily)
	fallbackFam := topology.FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, topology.TransitFamilyTagSuffix(primaryFam))
	fallbackTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, topology.TransitFamilyTagSuffix(fallbackFam))

	primaryRaw, err := b.buildPublicNextHopOutbound(primaryTag, nextHop, nextVN, primaryFam, dialerTag)
	if err != nil {
		return err
	}
	fallbackRaw, err := b.buildPublicNextHopOutbound(fallbackTag, nextHop, nextVN, fallbackFam, dialerTag)
	if err != nil {
		return err
	}
	if err := b.appendOutboundUnique(primaryTag, primaryRaw); err != nil {
		return err
	}
	if err := b.appendOutboundUnique(fallbackTag, fallbackRaw); err != nil {
		return err
	}
	balTag := fmt.Sprintf("bal-c%d-h%d", chainID, nextHop.HopOrder)
	if err := b.appendBalancerUnique(BalancerConfig{
		Tag:         balTag,
		Selector:    []string{primaryTag},
		Strategy:    &BalancerStrategyConfig{Type: "leastPing"},
		FallbackTag: fallbackTag,
	}); err != nil {
		return err
	}
	b.observatorySubjects = append(b.observatorySubjects, primaryTag)
	return nil
}

func (b *graphNodeBuilder) buildNextHopOutbound(tag string, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, dialerTag string) (json.RawMessage, error) {
	switch nextHop.TransitFamily {
	case topology.TransitFamilyIPv4, topology.TransitFamilyIPv6:
		return b.buildPublicNextHopOutbound(tag, nextHop, nextVN, nextHop.TransitFamily, dialerTag)
	case topology.TransitFamilyWG0:
		if dialerTag != "" {
			return nil, errors.New("xray: wg0 transit cannot use dialerProxy")
		}
		nextPort, err := topology.EffectiveNodeTransitPort(nextVN)
		if err != nil {
			return nil, err
		}
		if nextVN.CoreType == topology.CoreTypeSingbox {
			return marshalWG0TCPTransitOutbound(tag, nextVN.Cfg.WGIP, nextPort, nextHop.TransitUUID, b.transitKeepAlive)
		}
		td := b.compiled.Defaults
		return marshalWG0TransitOutbound(
			tag, nextVN.Cfg.WGIP, nextPort, nextHop.TransitUUID,
			td.XHTTPMode, td.XHTTPPath, td.XPadding, b.transitXMux, b.transitKeepAlive,
		)
	default:
		return nil, fmt.Errorf("xray: invalid transit_family %q", nextHop.TransitFamily)
	}
}

func (b *graphNodeBuilder) buildPublicNextHopOutbound(tag string, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, concreteFamily, dialerTag string) (json.RawMessage, error) {
	return b.buildPublicNextHopOutboundForInbound(tag, nextHop, nextVN, nextHop.TransitInboundTag, concreteFamily, dialerTag)
}

func (b *graphNodeBuilder) buildPublicNextHopOutboundForInbound(tag string, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, inboundTag, concreteFamily, dialerTag string) (json.RawMessage, error) {
	td := b.compiled.Defaults
	tin, err := topology.ResolveNodeTransitInbound(nextVN, inboundTag, td)
	if err != nil {
		return nil, err
	}
	ep, err := topology.ResolvePublicTransitDialEndpoint(nextVN, tin, concreteFamily)
	if err != nil {
		return nil, err
	}
	nextNode := nextVN.Cfg
	fp := topology.FirstNonEmpty(b.vn.Fingerprint, nextVN.Fingerprint, td.FP)
	spx := topology.FirstNonEmpty(b.vn.SpiderX, nextVN.SpiderX, td.SpiderX)
	if tin.Tag != "" {
		fp = topology.FirstNonEmpty(tin.Fingerprint, fp)
		spx = topology.FirstNonEmpty(tin.SpiderX, spx)
	}
	xmux := b.transitXMux
	if tin.Tag != "" && tin.TransitXMux != nil {
		xmux = tin.TransitXMux
	}
	return marshalTransitOutbound(transitOutboundOptions{
		tag:              tag,
		address:          ep.Address,
		port:             ep.Port,
		transitUUID:      nextHop.TransitUUID,
		transitTransport: tin.Transport,
		securityMode:     ep.SecurityMode,
		fp:               fp,
		spx:              spx,
		realitySNI:       tin.RealitySNI,
		realityPublicKey: nextNode.RealityPublicKey,
		realityShortID:   topology.FirstTransitShortID(tin.ShortIDs, nextNode.RealityShortID),
		tlsSNI:           ep.TLSSNI,
		tlsALPN:          ep.TLSALPN,
		xhttpMode:        topology.FirstNonEmpty(tin.XHTTPMode, td.XHTTPMode),
		xhttpPath:        topology.FirstNonEmpty(tin.XHTTPPath, td.XHTTPPath),
		xhttpHost:        tin.XHTTPHost,
		xPadding:         td.XPadding,
		xmux:             xmux,
		dialerTag:        dialerTag,
		domainStrategy:   ep.DomainStrategy,
		tcpKeepAlive:     b.transitKeepAlive,
		wsPath:           tin.WSPath,
		wsHost:           tin.WSHost,
		grpcServiceName:  tin.GRPCServiceName,
		httpUpgradePath:  tin.HTTPUpgradePath,
		httpUpgradeHost:  tin.HTTPUpgradeHost,
	})
}

func buildWG0TransitInbound(
	tag, listen string,
	port int,
	clients []topology.VLESSClient,
	xhttpMode, xhttpPath, xPadding string,
	xmux *topology.XHTTPXMuxSettings,
	tcpKeepAlive int,
	sniffing *SniffingConfig,
) InboundConfig {
	if clients == nil {
		clients = []topology.VLESSClient{}
	}
	var baseSockopt *topology.SockoptSettings
	if addr, err := netip.ParseAddr(listen); err == nil && addr.Is6() {
		baseSockopt = &topology.SockoptSettings{V6Only: true}
	}
	return InboundConfig{
		Tag:      tag,
		Listen:   listen,
		Port:     port,
		Protocol: "vless",
		Settings: VLESSInboundSettings{
			Clients:    clients,
			Decryption: "none",
		},
		StreamSettings: &StreamSettings{
			Network:  "xhttp",
			Security: "none",
			XHTTPSettings: &XHTTPSettings{
				Mode:          xhttpMode,
				Path:          xhttpPath,
				XPaddingBytes: xPadding,
				XMux:          topology.CloneXHTTPXMux(xmux),
			},
			Sockopt: mergeSockoptKeepAlive(baseSockopt, "", tcpKeepAlive),
		},
		Sniffing: cloneSniffingConfig(sniffing),
	}
}

func marshalWG0TransitOutbound(
	tag, address string,
	port int,
	transitUUID string,
	xhttpMode, xhttpPath, xPadding string,
	xmux *topology.XHTTPXMuxSettings,
	tcpKeepAlive int,
) (json.RawMessage, error) {
	type vnextUser struct {
		ID         string `json:"id"`
		Encryption string `json:"encryption"`
	}
	type vnextEntry struct {
		Address string      `json:"address"`
		Port    int         `json:"port"`
		Users   []vnextUser `json:"users"`
	}
	type vlessOutboundSettings struct {
		Vnext []vnextEntry `json:"vnext"`
	}
	obj := struct {
		Tag            string                  `json:"tag"`
		Protocol       string                  `json:"protocol"`
		Settings       vlessOutboundSettings   `json:"settings"`
		StreamSettings *OutboundStreamSettings `json:"streamSettings"`
	}{
		Tag:      tag,
		Protocol: "vless",
		Settings: vlessOutboundSettings{
			Vnext: []vnextEntry{
				{
					Address: address,
					Port:    port,
					Users: []vnextUser{
						{
							ID:         transitUUID,
							Encryption: "none",
						},
					},
				},
			},
		},
		StreamSettings: &OutboundStreamSettings{
			Network:  "xhttp",
			Security: "none",
			XHTTPSettings: &XHTTPSettings{
				Mode:          xhttpMode,
				Path:          xhttpPath,
				XPaddingBytes: xPadding,
				XMux:          topology.CloneXHTTPXMux(xmux),
			},
			Sockopt: mergeSockoptKeepAlive(nil, "", tcpKeepAlive),
		},
	}
	return json.Marshal(obj)
}

func (b *graphNodeBuilder) appendWG0TransitInbounds(
	spec topology.TransitListenerSpec,
	transitPort int,
	wgXHTTPClients, wgTCPClients []topology.VLESSClient,
) ([]string, error) {
	td := b.compiled.Defaults
	switch {
	case len(wgXHTTPClients) > 0 && len(wgTCPClients) == 0:
		b.inbounds = append(b.inbounds, buildWG0TransitInbound(
			spec.Tag, spec.Listen, spec.Port, wgXHTTPClients,
			td.XHTTPMode, td.XHTTPPath, td.XPadding,
			b.transitXMux, b.transitKeepAlive, b.sniffing,
		))
		return []string{spec.Tag}, nil
	case len(wgXHTTPClients) == 0 && len(wgTCPClients) > 0:
		b.inbounds = append(b.inbounds, buildWG0TCPTransitInbound(
			spec.Tag, spec.Listen, spec.Port, wgTCPClients, b.transitKeepAlive, b.sniffing,
		))
		return []string{spec.Tag}, nil
	default:
		wgTCPPort := transitPort + 1
		if wgTCPPort > 65535 {
			return nil, fmt.Errorf("xray: node %q wg0 tcp transit port %d exceeds 65535", b.vn.Cfg.Name, wgTCPPort)
		}
		if prev, exists := b.usedPorts[wgTCPPort]; exists {
			return nil, fmt.Errorf("xray: node %q port %d collision between %s and transit-wg-tcp", b.vn.Cfg.Name, wgTCPPort, prev)
		}
		for _, g := range b.clientGroups {
			if g.ListenPort == wgTCPPort {
				return nil, fmt.Errorf("xray: node %q client port %d collides with transit-wg-tcp (%d)", b.vn.Cfg.Name, g.ListenPort, wgTCPPort)
			}
		}
		b.usedPorts[wgTCPPort] = "transit-wg-tcp"
		b.inbounds = append(b.inbounds,
			buildWG0TransitInbound(
				spec.Tag, spec.Listen, spec.Port, wgXHTTPClients,
				td.XHTTPMode, td.XHTTPPath, td.XPadding,
				b.transitXMux, b.transitKeepAlive, b.sniffing,
			),
			buildWG0TCPTransitInbound(
				"transit-wg-tcp", spec.Listen, wgTCPPort, wgTCPClients, b.transitKeepAlive, b.sniffing,
			),
		)
		return []string{spec.Tag, "transit-wg-tcp"}, nil
	}
}

func buildWG0TCPTransitInbound(
	tag, listen string,
	port int,
	clients []topology.VLESSClient,
	tcpKeepAlive int,
	sniffing *SniffingConfig,
) InboundConfig {
	if clients == nil {
		clients = []topology.VLESSClient{}
	}
	var baseSockopt *topology.SockoptSettings
	if addr, err := netip.ParseAddr(listen); err == nil && addr.Is6() {
		baseSockopt = &topology.SockoptSettings{V6Only: true}
	}
	return InboundConfig{
		Tag:      tag,
		Listen:   listen,
		Port:     port,
		Protocol: "vless",
		Settings: VLESSInboundSettings{
			Clients:    clients,
			Decryption: "none",
		},
		StreamSettings: &StreamSettings{
			Network:  "tcp",
			Security: "none",
			Sockopt:  mergeSockoptKeepAlive(baseSockopt, "", tcpKeepAlive),
		},
		Sniffing: cloneSniffingConfig(sniffing),
	}
}

func marshalWG0TCPTransitOutbound(tag, address string, port int, transitUUID string, tcpKeepAlive int) (json.RawMessage, error) {
	type vnextUser struct {
		ID         string `json:"id"`
		Encryption string `json:"encryption"`
	}
	type vnextEntry struct {
		Address string      `json:"address"`
		Port    int         `json:"port"`
		Users   []vnextUser `json:"users"`
	}
	type vlessOutboundSettings struct {
		Vnext []vnextEntry `json:"vnext"`
	}
	obj := struct {
		Tag            string                  `json:"tag"`
		Protocol       string                  `json:"protocol"`
		Settings       vlessOutboundSettings   `json:"settings"`
		StreamSettings *OutboundStreamSettings `json:"streamSettings"`
	}{
		Tag:      tag,
		Protocol: "vless",
		Settings: vlessOutboundSettings{
			Vnext: []vnextEntry{{
				Address: address,
				Port:    port,
				Users: []vnextUser{{
					ID:         transitUUID,
					Encryption: "none",
				}},
			}},
		},
		StreamSettings: &OutboundStreamSettings{
			Network:  "tcp",
			Security: "none",
			Sockopt:  mergeSockoptKeepAlive(nil, "", tcpKeepAlive),
		},
	}
	return json.Marshal(obj)
}
