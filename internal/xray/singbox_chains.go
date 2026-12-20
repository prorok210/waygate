package xray

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// SingboxCompiledNodePlan holds the validated topology, client groups, users, transit listeners,
// and egress targets required to render a sing-box node wire configuration.
type SingboxCompiledNodePlan struct {
	Node              NodeConfig
	Config            SingboxCoreConfig
	Fingerprint       string
	BlockPrivateIPs   bool
	TransitPort       int
	TransitTransport  string
	TransitWSPath     string
	TransitGRPC       string
	ClientGroups      []SingboxClientGroupPlan
	TransitInbounds   []SingboxTransitInboundPlan
	TransitRoutes     []SingboxTransitRoutePlan
	NextHopOutbounds  []SingboxNextHopOutboundPlan
	GatewayOutbounds  []SingboxGatewayOutboundPlan
	PreferBalancers   []SingboxBalancerPlan
	RequiresDirectOut bool
}

// SingboxClientGroupPlan represents one client-facing listener and its chain routing rules.
type SingboxClientGroupPlan struct {
	WireTag                  string
	Inbound                  SingboxInboundConfig
	Listen                   string
	Port                     int
	Users                    []VLESSClient
	RealityDestHost          string
	RealityDestPort          int
	RealityPrivateKey        string
	RealityShortIDs          []string
	PrimaryOutboundTag       string
	PrimaryIsBlackhole       bool
	SecondaryChainUserRoutes []SingboxUserRoutePlan
}

// SingboxUserRoutePlan routes a specific list of user emails on an inbound to a chain target.
type SingboxUserRoutePlan struct {
	Emails      []string
	OutboundTag string
	IsBlackhole bool
}

// SingboxTransitInboundPlan represents a sing-box transit listener (public REALITY/TLS/none or wg0 tcp).
type SingboxTransitInboundPlan struct {
	Tag               string
	Listen            string
	Port              int
	IsWG0             bool
	Protocol          string
	SecurityMode      string
	TLSCertSource     string
	TLSCertFile       string
	TLSKeyFile        string
	TLSSNI            string
	TLSALPN           []string
	Transport         string
	WSPath            string
	WSHost            string
	GRPCServiceName   string
	PaddingScheme     []string
	RealitySNI        string
	RealityPrivateKey string
	RealityShortIDs   []string
	RealityDestHost   string
	RealityDestPort   int
	Users             []VLESSClient
}

// SingboxTransitRoutePlan routes a single transit user to its downstream outbound or reject.
type SingboxTransitRoutePlan struct {
	InboundTags []string
	UserEmail   string
	OutboundTag string
	IsBlackhole bool
}

// SingboxNextHopOutboundPlan describes an outbound from a sing-box node to a downstream managed node.
type SingboxNextHopOutboundPlan struct {
	Tag                      string
	Address                  string
	Port                     int
	UUID                     string
	IsWG0                    bool
	Protocol                 string
	SecurityMode             string
	Transport                string
	WSPath                   string
	WSHost                   string
	GRPCServiceName          string
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	RealitySNI               string
	RealityPubKey            string
	RealityShortID           string
	TLSSNI                   string
	TLSALPN                  []string
	DomainStrategy           string
	Fingerprint              string
}

// SingboxGatewayOutboundPlan holds a canonicalized external gateway outbound attached to a chain hop or egress.
type SingboxGatewayOutboundPlan struct {
	Tag             string
	GatewayOutbound json.RawMessage
}

// SingboxBalancerPlan describes a urltest balancer between primary and fallback
// outbounds (dual-stack prefer families and/or a backup transit inbound).
//
// Upstream sing-box does not expose a strict priority-only fallback group outbound
// (unlike Xray's leastPing + fallbackTag). Ordering Outbounds with primary entries first,
// setting an explicit latency hysteresis Tolerance, and using a calmer probe Interval
// keeps the primary path sticky during normal jitter while failing over on outage or
// significant degradation.
type SingboxBalancerPlan struct {
	Tag       string
	Outbounds []string
	Interval  string
	Tolerance int
}

// BuildSingboxNodePlan validates cluster state and builds a deterministic SingboxCompiledNodePlan for nodeName.
func BuildSingboxNodePlan(state ClusterState, nodeName string) (*SingboxCompiledNodePlan, error) {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	compiled, err := compileClusterChains(state, true)
	if err != nil {
		return nil, err
	}
	vn, ok := compiled.nodesByID[node.ID]
	if !ok || vn.coreType != CoreTypeSingbox {
		return nil, fmt.Errorf("xray: node %q uses core_type %q (not singbox)", node.Name, vn.coreType)
	}
	cfg, err := ParseSingboxCoreConfig(vn.cfg.CoreConfigJSON)
	if err != nil {
		return nil, fmt.Errorf("xray: node %q: %w", vn.cfg.Name, err)
	}

	plan := &SingboxCompiledNodePlan{
		Node:             vn.cfg,
		Config:           cfg,
		Fingerprint:      vn.fingerprint,
		BlockPrivateIPs:  resolveSingboxBlockPrivateIPs(vn, compiled.chains),
		TransitPort:      cfg.EffectiveTransitPort(),
		TransitTransport: cfg.EffectiveTransitTransport(),
		TransitWSPath:    vn.hints.transitWSPath,
		TransitGRPC:      vn.hints.transitGRPCServiceName,
	}

	groups, err := resolveNodeClientGroups(vn, compiled.chains, compiled.nodesByID)
	if err != nil {
		return nil, err
	}
	transitEdges := collectTransitEdgesForNode(compiled.chains, node.ID)
	if len(groups) == 0 && len(transitEdges) == 0 {
		return plan, nil
	}

	acc := newSingboxPlanAccumulator(state, &compiled, vn, plan)
	if err := acc.initCanonicalPreferEdges(groups, transitEdges); err != nil {
		return nil, err
	}
	if err := acc.buildClientGroups(groups); err != nil {
		return nil, err
	}
	if err := acc.buildTransit(transitEdges); err != nil {
		return nil, err
	}
	sort.Slice(plan.PreferBalancers, func(i, j int) bool {
		return plan.PreferBalancers[i].Tag < plan.PreferBalancers[j].Tag
	})
	return plan, nil
}

func resolveSingboxBlockPrivateIPs(vn validatedNode, chains []validatedChain) bool {
	hasDirect := nodeHasFreedomEgress(vn.cfg.ID, chains)
	switch vn.hints.blockPrivateIPs {
	case SniffingModeOn, SniffingModeTrue:
		return true
	case SniffingModeOff, SniffingModeFalse:
		return false
	default:
		return hasDirect
	}
}

type singboxEdgeKey struct {
	chainID  int64
	hopOrder int
}

type singboxPreferKey struct {
	targetNodeID              int64
	transitInboundTag         string
	fallbackTransitInboundTag string
	transitFamily             string
	downstreamSig             string
}

type singboxCanonicalPrefer struct {
	balTag      string
	outPrefix   string
	transitUUID string
}

type singboxPreferCandidate struct {
	chain      validatedChain
	nextHopIdx int
}

type singboxPlanAccumulator struct {
	state           ClusterState
	compiled        *compiledCluster
	vn              validatedNode
	plan            *SingboxCompiledNodePlan
	clusterIPs      []netip.Addr
	seenOut         map[string]struct{}
	seenBal         map[string]struct{}
	usedNetPt       map[string]string
	preferKeyByEdge map[singboxEdgeKey]singboxPreferKey
	canonicalPrefer map[singboxPreferKey]singboxCanonicalPrefer
	balTagByEdge    map[singboxEdgeKey]string
}

func newSingboxPlanAccumulator(state ClusterState, compiled *compiledCluster, vn validatedNode, plan *SingboxCompiledNodePlan) *singboxPlanAccumulator {
	return &singboxPlanAccumulator{
		state:           state,
		compiled:        compiled,
		vn:              vn,
		plan:            plan,
		clusterIPs:      CollectClusterIPs(state.Nodes),
		seenOut:         make(map[string]struct{}),
		seenBal:         make(map[string]struct{}),
		usedNetPt:       make(map[string]string),
		preferKeyByEdge: make(map[singboxEdgeKey]singboxPreferKey),
		canonicalPrefer: make(map[singboxPreferKey]singboxCanonicalPrefer),
		balTagByEdge:    make(map[singboxEdgeKey]string),
	}
}

// initCanonicalPreferEdges groups outgoing prefer hops on this node by
// (target_node, transit_inbound, transit_family, downstream_signature) and
// selects the lowest (chain_id, hop_order) transit UUID deterministically so
// wire output does not depend on inbound iteration order. Chains with different
// downstream routes keep distinct balancers and transit UUIDs so per-chain
// routing on the target node stays isolated.
func (a *singboxPlanAccumulator) initCanonicalPreferEdges(groups []clientListenerGroup, transitEdges []transitEdge) error {
	var candidates []singboxPreferCandidate
	for _, g := range groups {
		for _, c := range g.chains {
			if nextIdx := c.terminatingIdx + 1; isSingboxPreferNodeHop(c, nextIdx) {
				candidates = append(candidates, singboxPreferCandidate{chain: c, nextHopIdx: nextIdx})
			}
		}
	}
	for _, edge := range transitEdges {
		if nextIdx := edge.hop.HopOrder + 1; isSingboxPreferNodeHop(edge.chain, nextIdx) {
			candidates = append(candidates, singboxPreferCandidate{chain: edge.chain, nextHopIdx: nextIdx})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		ci, hi := candidates[i].chain.cfg.ID, candidates[i].chain.hops[candidates[i].nextHopIdx].HopOrder
		cj, hj := candidates[j].chain.cfg.ID, candidates[j].chain.hops[candidates[j].nextHopIdx].HopOrder
		if ci != cj {
			return ci < cj
		}
		return hi < hj
	})
	for _, cand := range candidates {
		nextHop := cand.chain.hops[cand.nextHopIdx]
		key, err := singboxPreferDedupKey(cand.chain, cand.nextHopIdx)
		if err != nil {
			return err
		}
		edgeKey := singboxEdgeKey{chainID: cand.chain.cfg.ID, hopOrder: nextHop.HopOrder}
		a.preferKeyByEdge[edgeKey] = key
		canon, exists := a.canonicalPrefer[key]
		if !exists {
			balTag, outPrefix := singboxPreferBalancerTags(key)
			canon = singboxCanonicalPrefer{
				balTag:      balTag,
				outPrefix:   outPrefix,
				transitUUID: nextHop.TransitUUID,
			}
			a.canonicalPrefer[key] = canon
		}
		a.balTagByEdge[edgeKey] = canon.balTag
	}
	return nil
}

func isSingboxPreferNodeHop(c validatedChain, nextIdx int) bool {
	return nextIdx < len(c.hops) &&
		c.hops[nextIdx].Kind == ChainHopKindNode &&
		HopUsesBalancer(c.hops[nextIdx])
}

func singboxPreferDedupKey(c validatedChain, nextHopIdx int) (singboxPreferKey, error) {
	sig, err := singboxDownstreamSignature(c, nextHopIdx)
	if err != nil {
		return singboxPreferKey{}, err
	}
	nextHop := c.hops[nextHopIdx]
	return singboxPreferKey{
		targetNodeID:              nextHop.NodeID,
		transitInboundTag:         strings.TrimSpace(nextHop.TransitInboundTag),
		fallbackTransitInboundTag: strings.TrimSpace(nextHop.FallbackTransitInboundTag),
		transitFamily:             nextHop.TransitFamily,
		downstreamSig:             sig,
	}, nil
}

func singboxDownstreamSignature(c validatedChain, nextHopIdx int) (string, error) {
	var parts []string
	for j := nextHopIdx + 1; j < len(c.hops); j++ {
		h := c.hops[j]
		if h.Kind == ChainHopKindGateway {
			canonical, err := canonicalizeUpstreamOutbound("gw", h.GatewayOutbound)
			if err != nil {
				return "", err
			}
			sum := sha256.Sum256(canonical)
			parts = append(parts, fmt.Sprintf("gw:%d:%s", h.GatewayID, hex.EncodeToString(sum[:])))
			continue
		}
		fb := strings.TrimSpace(h.FallbackTransitInboundTag)
		if fb != "" {
			parts = append(parts, fmt.Sprintf("node:%d:%s:%s:fb:%s", h.NodeID, strings.TrimSpace(h.TransitInboundTag), h.TransitFamily, fb))
		} else {
			parts = append(parts, fmt.Sprintf("node:%d:%s:%s", h.NodeID, strings.TrimSpace(h.TransitInboundTag), h.TransitFamily))
		}
	}
	switch c.cfg.EgressMode {
	case ChainModeGateway:
		canonical, err := canonicalizeUpstreamOutbound("egress", c.cfg.GatewayOutbound)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(canonical)
		parts = append(parts, fmt.Sprintf("egress:gateway:%d:%s", c.cfg.GatewayID, hex.EncodeToString(sum[:])))
	default:
		parts = append(parts, "egress:"+c.cfg.EgressMode)
	}
	return strings.Join(parts, "|"), nil
}

func singboxPreferBalancerTags(spec singboxPreferKey) (balTag, outPrefix string) {
	var famShort string
	switch spec.transitFamily {
	case TransitFamilyIPv6Prefer:
		famShort = "v6p"
	case TransitFamilyIPv4Prefer:
		famShort = "v4p"
	case TransitFamilyIPv6:
		famShort = "v6"
	default:
		famShort = "v4"
	}
	raw := fmt.Sprintf("%d\x00%s\x00%s\x00%s", spec.targetNodeID, spec.transitInboundTag, spec.transitFamily, spec.downstreamSig)
	if spec.fallbackTransitInboundTag != "" {
		raw += "\x00fb:" + spec.fallbackTransitInboundTag
	}
	sum := sha256.Sum256([]byte(raw))
	shortHash := hex.EncodeToString(sum[:6])
	balTag = fmt.Sprintf("bal-n%d-%s-%s", spec.targetNodeID, famShort, shortHash)
	outPrefix = fmt.Sprintf("hop-n%d-%s-%s", spec.targetNodeID, famShort, shortHash)
	return balTag, outPrefix
}

func (a *singboxPlanAccumulator) buildClientGroups(groups []clientListenerGroup) error {
	for _, g := range groups {
		grpPlan, err := a.buildSingleClientGroup(g)
		if err != nil {
			return err
		}
		a.plan.ClientGroups = append(a.plan.ClientGroups, grpPlan)
	}
	return nil
}

func (a *singboxPlanAccumulator) buildSingleClientGroup(g clientListenerGroup) (SingboxClientGroupPlan, error) {
	inbCfg := a.inboundConfigFromGroup(g)
	netName := SingboxInboundNetwork(inbCfg.Protocol)
	port := g.listenPort
	if port == 0 {
		port = DefaultPublicPort
	}
	netPortKey := fmt.Sprintf("%s:%d", netName, port)
	if prev, dup := a.usedNetPt[netPortKey]; dup {
		return SingboxClientGroupPlan{}, fmt.Errorf("xray: node %q %s port %d collision between %s and %s", a.vn.cfg.Name, netName, port, prev, inbCfg.Tag)
	}
	a.usedNetPt[netPortKey] = inbCfg.Tag

	listen := g.inbound.listen
	if listen == "" {
		if g.inbound.securityMode == SecurityModeNone {
			listen = DefaultNoneListenAddr
		} else {
			listen = "::"
		}
	}
	wireTag := "client-in"
	if inbCfg.Tag != "" && inbCfg.Tag != "default" {
		wireTag = NamedInboundWireTagPrefix(inbCfg.Tag)
	}
	if len(g.chains) > 1 {
		wireTag = fmt.Sprintf("%s-p%d", wireTag, port)
	}

	flow := ""
	if inbCfg.Protocol == ClientProtocolVLESS && inbCfg.Transport == ClientTransportVision {
		flow = VLESSFlowVision
	}
	clients, err := mergePortClients(g.chains, a.compiled.usersByChain, flow, a.vn.cfg.Name, port)
	if err != nil {
		return SingboxClientGroupPlan{}, err
	}

	grpPlan := SingboxClientGroupPlan{
		WireTag: wireTag,
		Inbound: inbCfg,
		Listen:  listen,
		Port:    port,
		Users:   clients,
	}
	if err := a.populateClientReality(&grpPlan, g.inbound); err != nil {
		return SingboxClientGroupPlan{}, err
	}
	if err := a.populateClientRoutes(&grpPlan, g.chains); err != nil {
		return SingboxClientGroupPlan{}, err
	}
	return grpPlan, nil
}

func (a *singboxPlanAccumulator) inboundConfigFromGroup(g clientListenerGroup) SingboxInboundConfig {
	inb := g.inbound
	proto := inb.protocol
	if proto == "" {
		proto = ClientProtocolVLESS
	}
	tag := inb.tag
	if tag == "" {
		tag = "default"
	}
	return SingboxInboundConfig{
		Tag:                      tag,
		Label:                    inb.label,
		Protocol:                 proto,
		Port:                     g.listenPort,
		Listen:                   inb.listen,
		SecurityMode:             inb.securityMode,
		TLSCertSource:            inb.tlsCertSource,
		TLSACMEChallenge:         inb.tlsACMEChallenge,
		TLSCertFile:              inb.tlsCertFile,
		TLSKeyFile:               inb.tlsKeyFile,
		TLSSNI:                   inb.tlsSNI,
		TLSALPN:                  append([]string(nil), inb.tlsALPN...),
		TLSInsecure:              inb.tlsInsecure,
		RealityMode:              inb.realityMode,
		RealitySNI:               inb.realitySNI,
		RealityDest:              inb.realityDest,
		CoverTLSPort:             inb.coverTLSPort,
		ShortIDs:                 append([]string(nil), inb.shortIDs...),
		ClientFingerprint:        inb.fingerprint,
		Transport:                inb.transport,
		WSPath:                   inb.wsPath,
		WSHost:                   inb.wsHost,
		GRPCServiceName:          inb.grpcServiceName,
		AcceptProxyProtocol:      inb.acceptProxyProtocol,
		Masquerade:               inb.masquerade.Clone(),
		Obfs:                     inb.obfs,
		ObfsPassword:             inb.obfsPassword,
		PortHopping:              inb.portHopping,
		UpMbps:                   inb.upMbps,
		DownMbps:                 inb.downMbps,
		IgnoreClientBandwidth:    inb.ignoreClientBandwidth,
		CongestionControl:        inb.congestionControl,
		AuthTimeout:              inb.authTimeout,
		ZeroRTTHandshake:         inb.zeroRTTHandshake,
		Heartbeat:                inb.heartbeat,
		PaddingScheme:            append([]string(nil), inb.paddingScheme...),
		IdleSessionCheckInterval: inb.idleSessionCheckInterval,
		IdleSessionTimeout:       inb.idleSessionTimeout,
		MinIdleSession:           inb.minIdleSession,
	}
}

func (a *singboxPlanAccumulator) populateClientReality(grp *SingboxClientGroupPlan, inb resolvedClientInbound) error {
	if grp.Inbound.SecurityMode != SecurityModeReality {
		return nil
	}
	dest, err := resolveInboundRealityDest(a.vn, inb, a.clusterIPs)
	if err != nil {
		return err
	}
	host, port, err := parseHostPortWithDefault(dest, DefaultPublicPort)
	if err != nil {
		return fmt.Errorf("xray: node %q invalid reality_dest %q: %w", a.vn.cfg.Name, dest, err)
	}
	sids := append([]string(nil), inb.shortIDs...)
	if len(sids) == 0 && a.vn.cfg.RealityShortID != "" {
		sids = []string{a.vn.cfg.RealityShortID}
	}
	grp.RealityDestHost = host
	grp.RealityDestPort = port
	grp.RealityPrivateKey = a.vn.cfg.RealityPrivateKey
	grp.RealityShortIDs = sids
	if grp.Inbound.RealitySNI == "" {
		grp.Inbound.RealitySNI = a.vn.cfg.RealitySNI
	}
	return nil
}

func (a *singboxPlanAccumulator) populateClientRoutes(grp *SingboxClientGroupPlan, chains []validatedChain) error {
	for _, c := range chains {
		if err := a.ensureChainTarget(c, c.terminatingIdx); err != nil {
			return err
		}
	}
	grp.PrimaryOutboundTag, grp.PrimaryIsBlackhole = a.routeTargetForChain(chains[0], chains[0].terminatingIdx)

	for _, c := range chains[1:] {
		users := a.compiled.usersByChain[c.cfg.ID]
		if len(users) == 0 {
			continue
		}
		emails := make([]string, len(users))
		for i, u := range users {
			emails[i] = u.Email
		}
		obTag, isBlackhole := a.routeTargetForChain(c, c.terminatingIdx)
		grp.SecondaryChainUserRoutes = append(grp.SecondaryChainUserRoutes, SingboxUserRoutePlan{
			Emails:      emails,
			OutboundTag: obTag,
			IsBlackhole: isBlackhole,
		})
	}
	return nil
}

func (a *singboxPlanAccumulator) routeTargetForChain(c validatedChain, curHopOrder int) (string, bool) {
	if nextIdx := curHopOrder + 1; isSingboxPreferNodeHop(c, nextIdx) {
		edgeKey := singboxEdgeKey{chainID: c.cfg.ID, hopOrder: c.hops[nextIdx].HopOrder}
		if balTag, ok := a.balTagByEdge[edgeKey]; ok {
			return balTag, false
		}
	}
	t := chainHopTarget(c, curHopOrder)
	if curHopOrder == len(c.hops)-1 && c.cfg.EgressMode == ChainModeDirect && t.balancerTag == "" {
		return "direct", false
	}
	return resolveSingboxRouteTarget(t)
}

func resolveSingboxRouteTarget(t chainRouteTarget) (string, bool) {
	if t.balancerTag != "" {
		return t.balancerTag, false
	}
	if t.outboundTag == "block" {
		return "", true
	}
	return t.outboundTag, false
}

func (a *singboxPlanAccumulator) buildTransit(edges []transitEdge) error {
	if len(edges) == 0 {
		return nil
	}
	byTag := make(map[string][]transitEdge)
	for _, edge := range edges {
		tag := strings.TrimSpace(edge.hop.TransitInboundTag)
		byTag[tag] = append(byTag[tag], edge)
		if fbTag := strings.TrimSpace(edge.hop.FallbackTransitInboundTag); fbTag != "" {
			fbEdge := edge
			if IsPreferTransitFamily(fbEdge.hop.TransitFamily) {
				fbEdge.hop.TransitFamily = TransitFamilyIPv4
			}
			byTag[fbTag] = append(byTag[fbTag], fbEdge)
		}
	}
	tags := make([]string, 0, len(byTag))
	for tag := range byTag {
		tags = append(tags, tag)
	}
	sort.Slice(tags, func(i, j int) bool {
		if tags[i] == "" {
			return true
		}
		if tags[j] == "" {
			return false
		}
		return tags[i] < tags[j]
	})

	seenUUIDs := make(map[string]singboxEdgeKey, len(edges))
	for _, tag := range tags {
		if err := a.buildTransitGroup(tag, byTag[tag], seenUUIDs); err != nil {
			return err
		}
	}
	return nil
}

func (a *singboxPlanAccumulator) buildTransitGroup(tag string, edges []transitEdge, seenUUIDs map[string]singboxEdgeKey) error {
	tin, port, wirePfx, err := a.claimTransitGroupPort(tag)
	if err != nil {
		return err
	}
	publicClients, wgClients, err := a.collectTransitGroupClients(edges, tin.protocol, tin.transport, seenUUIDs)
	if err != nil {
		return err
	}
	needV4, needV6, needWG0 := inspectTransitFamilies(edges)
	secMode, noneListen := resolveGroupSecurity(tag, tin)
	specs, err := resolveTransitListenersWithPrefix(a.vn.cfg, port, needV4, needV6, needWG0, secMode, noneListen, wirePfx)
	if err != nil {
		return err
	}
	transitTags, err := a.appendTransitInboundPlansForGroup(specs, tag, tin, publicClients, wgClients, needV4 || needV6)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if err := a.ensureChainTarget(edge.chain, edge.hop.HopOrder); err != nil {
			return err
		}
		obTag, isBlackhole := a.routeTargetForChain(edge.chain, edge.hop.HopOrder)
		a.plan.TransitRoutes = append(a.plan.TransitRoutes, SingboxTransitRoutePlan{
			InboundTags: append([]string(nil), transitTags...),
			UserEmail:   fmt.Sprintf("transit-c%d-h%d", edge.chain.cfg.ID, edge.hop.HopOrder),
			OutboundTag: obTag,
			IsBlackhole: isBlackhole,
		})
	}
	return nil
}

func (a *singboxPlanAccumulator) claimTransitGroupPort(tag string) (resolvedTransitInbound, int, string, error) {
	tin, err := resolveNodeTransitInbound(a.vn, tag, a.compiled.defaults)
	if err != nil {
		return resolvedTransitInbound{}, 0, "", err
	}
	if !tin.enabled {
		return resolvedTransitInbound{}, 0, "", fmt.Errorf("xray: node %q transit_inbound %q is disabled", a.vn.cfg.Name, tin.tag)
	}
	port := a.plan.TransitPort
	wirePfx := "transit"
	if tag != "" {
		port = tin.port
		wirePfx = NamedTransitInboundWireTagPrefix(tag)
	}
	netKey := fmt.Sprintf("tcp:%d", port)
	if prev := a.usedNetPt[netKey]; prev != "" {
		return resolvedTransitInbound{}, 0, "", fmt.Errorf("xray: node %q tcp port %d collision between %s and %s", a.vn.cfg.Name, port, prev, wirePfx)
	}
	a.usedNetPt[netKey] = wirePfx
	return tin, port, wirePfx, nil
}

func (a *singboxPlanAccumulator) collectTransitGroupClients(edges []transitEdge, protocol, transport string, seenUUIDs map[string]singboxEdgeKey) ([]VLESSClient, []VLESSClient, error) {
	publicFlow := ""
	if firstSubNonEmpty(protocol, ClientProtocolVLESS) == ClientProtocolVLESS && transport == TransitTransportVision {
		publicFlow = VLESSFlowVision
	}
	var publicClients, wgClients []VLESSClient
	for _, edge := range edges {
		edgeKey := singboxEdgeKey{chainID: edge.chain.cfg.ID, hopOrder: edge.hop.HopOrder}
		if prevOwner, dup := seenUUIDs[edge.hop.TransitUUID]; dup && prevOwner != edgeKey {
			return nil, nil, fmt.Errorf("xray: duplicate transit_uuid on node %q", a.vn.cfg.Name)
		}
		seenUUIDs[edge.hop.TransitUUID] = edgeKey
		c := VLESSClient{
			ID:    edge.hop.TransitUUID,
			Email: fmt.Sprintf("transit-c%d-h%d", edge.chain.cfg.ID, edge.hop.HopOrder),
		}
		if edge.hop.TransitFamily == TransitFamilyWG0 {
			wgClients = append(wgClients, c)
		} else {
			c.Flow = publicFlow
			publicClients = append(publicClients, c)
		}
	}
	return publicClients, wgClients, nil
}

func resolveGroupSecurity(tag string, tin resolvedTransitInbound) (string, string) {
	if tag == "" {
		return SecurityModeReality, ""
	}
	return tin.securityMode, tin.noneListenAddr
}

func (a *singboxPlanAccumulator) appendTransitInboundPlansForGroup(
	specs []transitListenerSpec,
	tag string,
	tin resolvedTransitInbound,
	publicClients, wgClients []VLESSClient,
	needPublic bool,
) ([]string, error) {
	secMode := SecurityModeReality
	if tag != "" {
		secMode = tin.securityMode
	}
	var rHost string
	var rPort int
	var sids []string
	if needPublic && secMode == SecurityModeReality {
		var dest string
		var err error
		if tag == "" {
			dest, err = resolveRealityDest(a.vn.cfg, a.clusterIPs)
			if err != nil {
				return nil, err
			}
			if err := validateServerRealityParams(a.vn.cfg); err != nil {
				return nil, err
			}
			if a.vn.cfg.RealityShortID != "" {
				sids = []string{a.vn.cfg.RealityShortID}
			}
		} else {
			dest, err = resolveTransitInboundRealityDest(a.vn, tin, a.clusterIPs)
			if err != nil {
				return nil, err
			}
			sids = append([]string(nil), tin.shortIDs...)
		}
		rHost, rPort, err = parseHostPortWithDefault(dest, DefaultPublicPort)
		if err != nil {
			return nil, err
		}
	}

	tags := make([]string, 0, len(specs))
	for _, spec := range specs {
		inb := SingboxTransitInboundPlan{
			Tag:    spec.tag,
			Listen: spec.listen,
			Port:   spec.port,
			IsWG0:  spec.isWG0,
		}
		if spec.isWG0 {
			inb.Users = wgClients
		} else {
			a.populatePublicTransitInboundPlan(&inb, tin, secMode, publicClients, rHost, rPort, sids)
		}
		a.plan.TransitInbounds = append(a.plan.TransitInbounds, inb)
		tags = append(tags, spec.tag)
	}
	return tags, nil
}

func (a *singboxPlanAccumulator) populatePublicTransitInboundPlan(
	inb *SingboxTransitInboundPlan,
	tin resolvedTransitInbound,
	secMode string,
	publicClients []VLESSClient,
	rHost string,
	rPort int,
	sids []string,
) {
	proto := firstSubNonEmpty(tin.protocol, ClientProtocolVLESS)
	inb.Users = publicClients
	inb.Protocol = proto
	inb.SecurityMode = secMode
	inb.TLSCertSource = tin.tlsCertSource
	inb.TLSCertFile = tin.tlsCertFile
	inb.TLSKeyFile = tin.tlsKeyFile
	inb.TLSSNI = tin.tlsSNI
	inb.TLSALPN = append([]string(nil), tin.tlsALPN...)
	if proto == ClientProtocolAnyTLS {
		inb.PaddingScheme = append([]string(nil), tin.paddingScheme...)
		return
	}
	inb.Transport = tin.transport
	inb.WSPath = firstSubNonEmpty(tin.wsPath, SingboxDefaultTransitWSPath)
	inb.WSHost = tin.wsHost
	inb.GRPCServiceName = firstSubNonEmpty(tin.grpcServiceName, SingboxDefaultTransitGRPC)
	inb.RealitySNI = tin.realitySNI
	inb.RealityPrivateKey = a.vn.cfg.RealityPrivateKey
	inb.RealityShortIDs = sids
	inb.RealityDestHost = rHost
	inb.RealityDestPort = rPort
}

func (a *singboxPlanAccumulator) ensureChainTarget(c validatedChain, curHopOrder int) error {
	if curHopOrder+1 < len(c.hops) {
		nextHop := c.hops[curHopOrder+1]
		if nextHop.Kind == ChainHopKindGateway {
			tag := fmt.Sprintf("gw-c%d-h%d", c.cfg.ID, nextHop.HopOrder)
			return a.addGatewayOutbound(tag, nextHop.GatewayOutbound)
		}
		nextVN := a.compiled.nodesByID[nextHop.NodeID]
		if HopUsesBalancer(nextHop) {
			return a.addPreferNextHopOutbounds(c.cfg.ID, nextHop, nextVN)
		}
		tag := fmt.Sprintf("hop-c%d-h%d", c.cfg.ID, nextHop.HopOrder)
		return a.addNextHopOutbound(tag, nextHop, nextVN, nextHop.TransitFamily)
	}
	switch c.cfg.EgressMode {
	case ChainModeDirect:
		a.plan.RequiresDirectOut = true
		return nil
	case ChainModeBlackhole:
		return nil
	case ChainModeGateway:
		tag := fmt.Sprintf("egress-c%d", c.cfg.ID)
		return a.addGatewayOutbound(tag, c.cfg.GatewayOutbound)
	default:
		return fmt.Errorf("xray: unsupported egress_mode %q", c.cfg.EgressMode)
	}
}

func (a *singboxPlanAccumulator) addGatewayOutbound(tag string, raw json.RawMessage) error {
	if _, dup := a.seenOut[tag]; dup {
		return nil
	}
	canonical, err := canonicalizeUpstreamOutbound(tag, raw)
	if err != nil {
		return err
	}
	a.seenOut[tag] = struct{}{}
	a.plan.GatewayOutbounds = append(a.plan.GatewayOutbounds, SingboxGatewayOutboundPlan{
		Tag:             tag,
		GatewayOutbound: canonical,
	})
	return nil
}

func (a *singboxPlanAccumulator) addPreferNextHopOutbounds(chainID int64, nextHop ChainHopConfig, nextVN validatedNode) error {
	edgeKey := singboxEdgeKey{chainID: chainID, hopOrder: nextHop.HopOrder}
	key, ok := a.preferKeyByEdge[edgeKey]
	if !ok {
		return fmt.Errorf("xray: missing canonical prefer balancer metadata for chain %d hop %d", chainID, nextHop.HopOrder)
	}
	canon := a.canonicalPrefer[key]
	if _, dup := a.seenBal[canon.balTag]; dup {
		return nil
	}
	outbounds, err := a.buildSingboxBalancerMembers(canon, nextHop, nextVN)
	if err != nil {
		return err
	}
	a.seenBal[canon.balTag] = struct{}{}
	a.plan.PreferBalancers = append(a.plan.PreferBalancers, SingboxBalancerPlan{
		Tag:       canon.balTag,
		Outbounds: outbounds,
		Interval:  a.plan.Config.EffectiveURLTestInterval(),
		Tolerance: a.plan.Config.EffectiveURLTestTolerance(),
	})
	return nil
}

func (a *singboxPlanAccumulator) buildSingboxBalancerMembers(canon singboxCanonicalPrefer, nextHop ChainHopConfig, nextVN validatedNode) ([]string, error) {
	fbTag := strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	if !IsPreferTransitFamily(nextHop.TransitFamily) {
		primaryTag := canon.outPrefix + "-pri"
		fallbackTag := canon.outPrefix + "-fb"
		if err := a.addNextHopOutboundForInboundWithUUID(primaryTag, nextHop.TransitInboundTag, nextVN, nextHop.TransitFamily, canon.transitUUID); err != nil {
			return nil, err
		}
		if err := a.addNextHopOutboundForInboundWithUUID(fallbackTag, fbTag, nextVN, nextHop.TransitFamily, canon.transitUUID); err != nil {
			return nil, err
		}
		return []string{primaryTag, fallbackTag}, nil
	}
	primaryFam := PrimaryTransitFamily(nextHop.TransitFamily)
	fallbackFam := FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("%s-%s", canon.outPrefix, transitFamilyTagSuffix(primaryFam))
	secondaryTag := fmt.Sprintf("%s-%s", canon.outPrefix, transitFamilyTagSuffix(fallbackFam))
	if err := a.addNextHopOutboundForInboundWithUUID(primaryTag, nextHop.TransitInboundTag, nextVN, primaryFam, canon.transitUUID); err != nil {
		return nil, err
	}
	if err := a.addNextHopOutboundForInboundWithUUID(secondaryTag, nextHop.TransitInboundTag, nextVN, fallbackFam, canon.transitUUID); err != nil {
		return nil, err
	}
	if fbTag == "" {
		return []string{primaryTag, secondaryTag}, nil
	}
	fallbackTag := canon.outPrefix + "-fb"
	if err := a.addNextHopOutboundForInboundWithUUID(fallbackTag, fbTag, nextVN, TransitFamilyIPv4, canon.transitUUID); err != nil {
		return nil, err
	}
	return []string{primaryTag, secondaryTag, fallbackTag}, nil
}

func (a *singboxPlanAccumulator) addNextHopOutbound(tag string, nextHop ChainHopConfig, nextVN validatedNode, family string) error {
	return a.addNextHopOutboundForInboundWithUUID(tag, nextHop.TransitInboundTag, nextVN, family, nextHop.TransitUUID)
}

func (a *singboxPlanAccumulator) addNextHopOutboundForInboundWithUUID(tag, inboundTag string, nextVN validatedNode, family, transitUUID string) error {
	if _, dup := a.seenOut[tag]; dup {
		return nil
	}
	nextPort, err := effectiveNodeTransitPort(nextVN)
	if err != nil {
		return err
	}
	if family == TransitFamilyWG0 {
		if nextVN.coreType == CoreTypeXray && a.xrayTargetHasXrayWG0Edge(nextVN.cfg.ID) {
			nextPort++
			if nextPort > 65535 {
				return fmt.Errorf("xray: node %q wg0 tcp transit port %d exceeds 65535", nextVN.cfg.Name, nextPort)
			}
		}
		a.seenOut[tag] = struct{}{}
		a.plan.NextHopOutbounds = append(a.plan.NextHopOutbounds, SingboxNextHopOutboundPlan{
			Tag:     tag,
			Address: nextVN.cfg.WGIP,
			Port:    nextPort,
			UUID:    transitUUID,
			IsWG0:   true,
		})
		return nil
	}

	tin, err := resolveNodeTransitInbound(nextVN, inboundTag, a.compiled.defaults)
	if err != nil {
		return err
	}
	ep, err := resolvePublicTransitDialEndpoint(nextVN, tin, family)
	if err != nil {
		return err
	}
	nextNode := nextVN.cfg
	fp := firstSubNonEmpty(a.plan.Fingerprint, nextVN.fingerprint, DefaultFingerprint)
	if tin.tag != "" {
		fp = firstSubNonEmpty(tin.fingerprint, fp)
	}
	a.seenOut[tag] = struct{}{}
	proto := firstSubNonEmpty(tin.protocol, ClientProtocolVLESS)
	nh := SingboxNextHopOutboundPlan{
		Tag:            tag,
		Address:        ep.address,
		Port:           ep.port,
		UUID:           transitUUID,
		Protocol:       proto,
		SecurityMode:   ep.securityMode,
		TLSSNI:         ep.tlsSNI,
		TLSALPN:        ep.tlsALPN,
		DomainStrategy: ep.domainStrategy,
		Fingerprint:    fp,
	}
	if proto == ClientProtocolAnyTLS {
		nh.IdleSessionCheckInterval = tin.idleSessionCheckInterval
		nh.IdleSessionTimeout = tin.idleSessionTimeout
		nh.MinIdleSession = tin.minIdleSession
	} else {
		nh.Transport = tin.transport
		nh.WSPath = tin.wsPath
		nh.WSHost = tin.wsHost
		nh.GRPCServiceName = tin.grpcServiceName
		nh.RealitySNI = tin.realitySNI
		nh.RealityPubKey = nextNode.RealityPublicKey
		nh.RealityShortID = firstTransitShortID(tin.shortIDs, nextNode.RealityShortID)
	}
	a.plan.NextHopOutbounds = append(a.plan.NextHopOutbounds, nh)
	return nil
}

func (a *singboxPlanAccumulator) xrayTargetHasXrayWG0Edge(targetNodeID int64) bool {
	edges := collectTransitEdgesForNode(a.compiled.chains, targetNodeID)
	for _, e := range edges {
		if e.hop.TransitFamily == TransitFamilyWG0 && !isSingboxTransitEdge(e, a.compiled.nodesByID) {
			return true
		}
	}
	return false
}

func parseHostPortWithDefault(raw string, defPort int) (string, int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", 0, fmt.Errorf("empty host:port")
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		if !strings.Contains(trimmed, ":") {
			return trimmed, defPort, nil
		}
		return "", 0, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port %q", portStr)
	}
	return host, port, nil
}

// ResolveSingboxClientInbounds returns the parsed client inbounds for a sing-box node config.
func ResolveSingboxClientInbounds(n NodeConfig) ([]SingboxInboundConfig, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return nil, err
	}
	if len(cfg.ClientInbounds) == 0 {
		fp := strings.ToLower(strings.TrimSpace(n.Fingerprint))
		if fp == "" {
			fp = DefaultFingerprint
		}
		return []SingboxInboundConfig{{
			Tag:               "default",
			Protocol:          ClientProtocolVLESS,
			Port:              DefaultPublicPort,
			SecurityMode:      SecurityModeReality,
			Transport:         ClientTransportVision,
			RealityMode:       firstSubNonEmpty(n.RealityMode, RealityModeSelfSteal),
			RealitySNI:        n.RealitySNI,
			RealityDest:       n.RealityDest,
			CoverTLSPort:      n.CoverTLSPort,
			ClientFingerprint: fp,
		}}, nil
	}
	sortOut := make([]SingboxInboundConfig, len(cfg.ClientInbounds))
	copy(sortOut, cfg.ClientInbounds)
	sort.SliceStable(sortOut, func(i, j int) bool {
		return i < j
	})
	return sortOut, nil
}
