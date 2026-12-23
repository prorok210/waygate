package singbox

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

// CompiledNodePlan holds the validated topology, client groups, users, transit listeners,
// and egress targets required to render a sing-box node wire configuration.
type CompiledNodePlan struct {
	Node               topology.NodeConfig
	Config             CoreConfig
	Fingerprint        string
	BlockPrivateIPs    bool
	TransitPort        int
	TransitTransport   string
	TransitWSPath      string
	TransitGRPC        string
	ClientGroups       []ClientGroupPlan
	TransitInbounds    []TransitInboundPlan
	TransitRoutes      []TransitRoutePlan
	NextHopOutbounds   []NextHopOutboundPlan
	GatewayOutbounds   []GatewayOutboundPlan
	RoutingRules       []map[string]any
	ReferencedRuleSets []string
	PreferBalancers    []BalancerPlan
	RequiresDirectOut  bool
}

// ClientGroupPlan represents one client-facing listener and its chain routing rules.
type ClientGroupPlan struct {
	WireTag                  string
	Inbound                  InboundConfig
	Listen                   string
	Port                     int
	Users                    []topology.VLESSClient
	RealityDestHost          string
	RealityDestPort          int
	RealityPrivateKey        string
	RealityShortIDs          []string
	PrimaryOutboundTag       string
	PrimaryIsBlackhole       bool
	SecondaryChainUserRoutes []UserRoutePlan
}

// UserRoutePlan routes a specific list of user emails on an inbound to a chain target.
type UserRoutePlan struct {
	Emails      []string
	OutboundTag string
	IsBlackhole bool
}

// TransitInboundPlan represents a sing-box transit listener (public REALITY/TLS/none or wg0 tcp).
type TransitInboundPlan struct {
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
	Fallback          *AnyTLSFallbackConfig
	Obfs              string
	ObfsPassword      string
	UpMbps            int
	DownMbps          int
	RealitySNI        string
	RealityPrivateKey string
	RealityShortIDs   []string
	RealityDestHost   string
	RealityDestPort   int
	Users             []topology.VLESSClient
}

// TransitRoutePlan routes a single transit user to its downstream outbound or reject.
type TransitRoutePlan struct {
	InboundTags []string
	UserEmail   string
	OutboundTag string
	IsBlackhole bool
}

// NextHopOutboundPlan describes an outbound from a sing-box node to a downstream managed node.
type NextHopOutboundPlan struct {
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
	Obfs                     string
	ObfsPassword             string
	UpMbps                   int
	DownMbps                 int
	RealitySNI               string
	RealityPubKey            string
	RealityShortID           string
	TLSSNI                   string
	TLSALPN                  []string
	DomainStrategy           string
	Fingerprint              string
}

// GatewayOutboundPlan holds a canonicalized external gateway config attached to a chain hop or egress.
type GatewayOutboundPlan struct {
	Tag           string
	GatewayConfig *upstream.NormalizedConfig
}

// BalancerPlan describes a urltest balancer between primary and fallback
// outbounds (dual-stack prefer families and/or a backup transit inbound).
//
// Upstream sing-box does not expose a strict priority-only fallback group outbound
// (unlike Xray's leastPing + fallbackTag). Ordering Outbounds with primary entries first,
// setting an explicit latency hysteresis Tolerance, and using a calmer probe Interval
// keeps the primary path sticky during normal jitter while failing over on outage or
// significant degradation.
type BalancerPlan struct {
	Tag       string
	Outbounds []string
	Interval  string
	Tolerance int
}

// BuildSingboxNodePlan compiles cluster state and builds the sing-box node plan for nodeName.
func BuildSingboxNodePlan(state topology.ClusterState, nodeName string) (*CompiledNodePlan, error) {
	return BuildSingboxNodePlanWithOptions(state, nodeName, topology.CompileOptions{
		RequireGatewayConfig: true,
		ResolveNodeParser:    NewParserResolver(),
	})
}

// BuildSingboxNodePlanWithOptions compiles cluster state with explicit CompileOptions and builds the sing-box node plan for nodeName.
func BuildSingboxNodePlanWithOptions(state topology.ClusterState, nodeName string, opts topology.CompileOptions) (*CompiledNodePlan, error) {
	if _, err := topology.FindNode(state.Nodes, nodeName); err != nil {
		return nil, err
	}
	if opts.ResolveNodeParser == nil {
		opts.ResolveNodeParser = NewParserResolver()
	}
	compiled, err := topology.CompileClusterWithOptions(state, opts)
	if err != nil {
		return nil, err
	}
	return BuildSingboxNodePlanFromCompiled(state, &compiled, nodeName)
}

// BuildSingboxNodePlanFromCompiled builds the sing-box node plan from an already-compiled
// topology.CompiledCluster without recompiling the cluster graph.
func BuildSingboxNodePlanFromCompiled(state topology.ClusterState, compiled *topology.CompiledCluster, nodeName string) (*CompiledNodePlan, error) {
	if compiled == nil {
		return BuildSingboxNodePlan(state, nodeName)
	}
	vn, ok := compiled.NodeByName(nodeName)
	if !ok {
		return nil, fmt.Errorf("singbox: node %q not found", nodeName)
	}
	if vn.CoreType != topology.CoreTypeSingbox {
		return nil, fmt.Errorf("singbox: node %q uses core_type %q (not singbox)", vn.Cfg.Name, vn.CoreType)
	}
	cfg, err := ParseSingboxCoreConfig(vn.Cfg.CoreConfigJSON)
	if err != nil {
		return nil, fmt.Errorf("singbox: node %q: %w", vn.Cfg.Name, err)
	}

	plan := &CompiledNodePlan{
		Node:             vn.Cfg,
		Config:           cfg,
		Fingerprint:      vn.Fingerprint,
		BlockPrivateIPs:  resolveSingboxBlockPrivateIPs(vn, compiled.NodeHasFreedomEgress(vn.Cfg.ID)),
		TransitPort:      cfg.EffectiveTransitPort(),
		TransitTransport: cfg.EffectiveTransitTransport(),
		TransitWSPath:    vn.Hints.Transit.WSPath,
		TransitGRPC:      vn.Hints.Transit.GRPCServiceName,
	}

	groups, err := compiled.NodeClientGroups(vn.Cfg.ID)
	if err != nil {
		return nil, err
	}
	transitEdges := compiled.NodeTransitEdges(vn.Cfg.ID)
	if len(groups) == 0 && len(transitEdges) == 0 {
		return plan, nil
	}

	acc := newSingboxPlanAccumulator(state, compiled, vn, plan)
	if err := acc.initCanonicalPreferEdges(groups, transitEdges); err != nil {
		return nil, err
	}
	if err := acc.buildClientGroups(groups); err != nil {
		return nil, err
	}
	if err := acc.buildTransit(transitEdges); err != nil {
		return nil, err
	}
	if err := acc.appendRoutingProfiles(compiled.NodeHasFreedomEgress(vn.Cfg.ID)); err != nil {
		return nil, err
	}
	sort.Slice(plan.PreferBalancers, func(i, j int) bool {
		return plan.PreferBalancers[i].Tag < plan.PreferBalancers[j].Tag
	})
	return plan, nil
}

func resolveSingboxBlockPrivateIPs(vn topology.CompiledNode, hasDirect bool) bool {
	switch vn.Hints.BlockPrivateIPs {
	case topology.SniffingModeOn, topology.SniffingModeTrue:
		return true
	case topology.SniffingModeOff, topology.SniffingModeFalse:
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
	chain      topology.CompiledChain
	nextHopIdx int
}

type singboxPlanAccumulator struct {
	state           topology.ClusterState
	compiled        *topology.CompiledCluster
	vn              topology.CompiledNode
	plan            *CompiledNodePlan
	clusterIPs      []netip.Addr
	seenOut         map[string]struct{}
	seenBal         map[string]struct{}
	usedNetPt       map[string]string
	preferKeyByEdge map[singboxEdgeKey]singboxPreferKey
	canonicalPrefer map[singboxPreferKey]singboxCanonicalPrefer
	balTagByEdge    map[singboxEdgeKey]string
}

func newSingboxPlanAccumulator(state topology.ClusterState, compiled *topology.CompiledCluster, vn topology.CompiledNode, plan *CompiledNodePlan) *singboxPlanAccumulator {
	return &singboxPlanAccumulator{
		state:           state,
		compiled:        compiled,
		vn:              vn,
		plan:            plan,
		clusterIPs:      topology.CollectClusterIPs(state.Nodes),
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
func (a *singboxPlanAccumulator) initCanonicalPreferEdges(groups []topology.ClientListenerGroup, transitEdges []topology.TransitEdge) error {
	var candidates []singboxPreferCandidate
	for _, g := range groups {
		for _, c := range g.Chains {
			if nextIdx := c.TerminatingIdx + 1; isSingboxPreferNodeHop(c, nextIdx) {
				candidates = append(candidates, singboxPreferCandidate{chain: c, nextHopIdx: nextIdx})
			}
		}
	}
	for _, edge := range transitEdges {
		if nextIdx := edge.Hop.HopOrder + 1; isSingboxPreferNodeHop(edge.Chain, nextIdx) {
			candidates = append(candidates, singboxPreferCandidate{chain: edge.Chain, nextHopIdx: nextIdx})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		ci, hi := candidates[i].chain.Cfg.ID, candidates[i].chain.Hops[candidates[i].nextHopIdx].HopOrder
		cj, hj := candidates[j].chain.Cfg.ID, candidates[j].chain.Hops[candidates[j].nextHopIdx].HopOrder
		if ci != cj {
			return ci < cj
		}
		return hi < hj
	})
	for _, cand := range candidates {
		nextHop := cand.chain.Hops[cand.nextHopIdx]
		key, err := singboxPreferDedupKey(cand.chain, cand.nextHopIdx)
		if err != nil {
			return err
		}
		edgeKey := singboxEdgeKey{chainID: cand.chain.Cfg.ID, hopOrder: nextHop.HopOrder}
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

func isSingboxPreferNodeHop(c topology.CompiledChain, nextIdx int) bool {
	return nextIdx < len(c.Hops) &&
		c.Hops[nextIdx].Kind == topology.ChainHopKindNode &&
		c.Hops[nextIdx].PoolGroup == "" &&
		topology.HopUsesBalancer(c.Hops[nextIdx])
}

func singboxPreferDedupKey(c topology.CompiledChain, nextHopIdx int) (singboxPreferKey, error) {
	sig, err := singboxDownstreamSignature(c, nextHopIdx)
	if err != nil {
		return singboxPreferKey{}, err
	}
	nextHop := c.Hops[nextHopIdx]
	return singboxPreferKey{
		targetNodeID:              nextHop.NodeID,
		transitInboundTag:         strings.TrimSpace(nextHop.TransitInboundTag),
		fallbackTransitInboundTag: strings.TrimSpace(nextHop.FallbackTransitInboundTag),
		transitFamily:             nextHop.TransitFamily,
		downstreamSig:             sig,
	}, nil
}

func singboxDownstreamSignature(c topology.CompiledChain, nextHopIdx int) (string, error) {
	var parts []string
	for j := nextHopIdx + 1; j < len(c.Hops); j++ {
		h := c.Hops[j]
		if h.Kind == topology.ChainHopKindGateway {
			canonical, err := h.GatewayConfig.CanonicalJSON()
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
	switch c.Cfg.EgressMode {
	case topology.ChainModeGateway:
		canonical, err := c.Cfg.GatewayConfig.CanonicalJSON()
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(canonical)
		parts = append(parts, fmt.Sprintf("egress:gateway:%d:%s", c.Cfg.GatewayID, hex.EncodeToString(sum[:])))
	default:
		parts = append(parts, "egress:"+c.Cfg.EgressMode)
	}
	return strings.Join(parts, "|"), nil
}

func singboxPreferBalancerTags(spec singboxPreferKey) (balTag, outPrefix string) {
	var famShort string
	switch spec.transitFamily {
	case topology.TransitFamilyIPv6Prefer:
		famShort = "v6p"
	case topology.TransitFamilyIPv4Prefer:
		famShort = "v4p"
	case topology.TransitFamilyIPv6:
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

func (a *singboxPlanAccumulator) buildClientGroups(groups []topology.ClientListenerGroup) error {
	for _, g := range groups {
		grpPlan, err := a.buildSingleClientGroup(g)
		if err != nil {
			return err
		}
		a.plan.ClientGroups = append(a.plan.ClientGroups, grpPlan)
	}
	return nil
}

func (a *singboxPlanAccumulator) buildSingleClientGroup(g topology.ClientListenerGroup) (ClientGroupPlan, error) {
	inbCfg := a.inboundConfigFromGroup(g)
	netName := InboundNetwork(inbCfg.Protocol)
	port := g.ListenPort
	if port == 0 {
		port = topology.DefaultPublicPort
	}
	netPortKey := fmt.Sprintf("%s:%d", netName, port)
	if prev, dup := a.usedNetPt[netPortKey]; dup {
		return ClientGroupPlan{}, fmt.Errorf("xray: node %q %s port %d collision between %s and %s", a.vn.Cfg.Name, netName, port, prev, inbCfg.Tag)
	}
	a.usedNetPt[netPortKey] = inbCfg.Tag

	listen := g.Inbound.Listen
	if listen == "" {
		if g.Inbound.SecurityMode == topology.SecurityModeNone {
			listen = topology.DefaultNoneListenAddr
		} else {
			listen = "::"
		}
	}
	wireTag := "client-in"
	if inbCfg.Tag != "" && inbCfg.Tag != "default" {
		wireTag = topology.NamedInboundWireTagPrefix(inbCfg.Tag)
	}
	if len(g.Chains) > 1 {
		wireTag = fmt.Sprintf("%s-p%d", wireTag, port)
	}

	flow := ""
	if inbCfg.Protocol == topology.ClientProtocolVLESS && inbCfg.Transport == topology.ClientTransportVision {
		flow = topology.VLESSFlowVision
	}
	clients, err := topology.MergePortClients(g.Chains, a.compiled.UsersByChain, flow, a.vn.Cfg.Name, port)
	if err != nil {
		return ClientGroupPlan{}, err
	}

	grpPlan := ClientGroupPlan{
		WireTag: wireTag,
		Inbound: inbCfg,
		Listen:  listen,
		Port:    port,
		Users:   clients,
	}
	if err := a.populateClientReality(&grpPlan, g.Inbound); err != nil {
		return ClientGroupPlan{}, err
	}
	if err := a.populateClientRoutes(&grpPlan, g.Chains); err != nil {
		return ClientGroupPlan{}, err
	}
	return grpPlan, nil
}

func (a *singboxPlanAccumulator) inboundConfigFromGroup(g topology.ClientListenerGroup) InboundConfig {
	inb := g.Inbound
	proto := inb.Protocol
	if proto == "" {
		proto = topology.ClientProtocolVLESS
	}
	tag := inb.Tag
	if tag == "" {
		tag = "default"
	}
	return InboundConfig{
		Tag:                      tag,
		Label:                    inb.Label,
		Protocol:                 proto,
		Port:                     g.ListenPort,
		Listen:                   inb.Listen,
		SecurityMode:             inb.SecurityMode,
		TLSCertSource:            inb.TLSCertSource,
		TLSACMEChallenge:         inb.TLSACMEChallenge,
		TLSCertFile:              inb.TLSCertFile,
		TLSKeyFile:               inb.TLSKeyFile,
		TLSSNI:                   inb.TLSSNI,
		TLSALPN:                  append([]string(nil), inb.TLSALPN...),
		TLSInsecure:              inb.TLSInsecure,
		RealityMode:              inb.RealityMode,
		RealitySNI:               inb.RealitySNI,
		RealityDest:              inb.RealityDest,
		CoverTLSPort:             inb.CoverTLSPort,
		ShortIDs:                 append([]string(nil), inb.ShortIDs...),
		ClientFingerprint:        inb.Fingerprint,
		Transport:                inb.Transport,
		WSPath:                   inb.WSPath,
		WSHost:                   inb.WSHost,
		GRPCServiceName:          inb.GRPCServiceName,
		AcceptProxyProtocol:      inb.AcceptProxyProtocol,
		Masquerade:               cloneAnyMasquerade(inb.Masquerade),
		Obfs:                     inb.Obfs,
		ObfsPassword:             inb.ObfsPassword,
		PortHopping:              inb.PortHopping,
		UpMbps:                   inb.UpMbps,
		DownMbps:                 inb.DownMbps,
		IgnoreClientBandwidth:    inb.IgnoreClientBandwidth,
		CongestionControl:        inb.CongestionControl,
		AuthTimeout:              inb.AuthTimeout,
		ZeroRTTHandshake:         inb.ZeroRTTHandshake,
		Heartbeat:                inb.Heartbeat,
		PaddingScheme:            append([]string(nil), inb.PaddingScheme...),
		IdleSessionCheckInterval: inb.IdleSessionCheckInterval,
		IdleSessionTimeout:       inb.IdleSessionTimeout,
		MinIdleSession:           inb.MinIdleSession,
		Fallback:                 anyTLSFallbackFromParts(inb.FallbackServer, inb.FallbackServerPort),
	}
}

func anyTLSFallbackFromParts(server string, port int) *AnyTLSFallbackConfig {
	if server == "" || port <= 0 {
		return nil
	}
	return &AnyTLSFallbackConfig{Server: server, ServerPort: port}
}

func (a *singboxPlanAccumulator) populateClientReality(grp *ClientGroupPlan, inb topology.ResolvedClientInbound) error {
	if grp.Inbound.SecurityMode != topology.SecurityModeReality {
		return nil
	}
	dest, err := topology.ResolveInboundRealityDest(a.vn, inb, a.clusterIPs)
	if err != nil {
		return err
	}
	host, port, err := parseHostPortWithDefault(dest, topology.DefaultPublicPort)
	if err != nil {
		return fmt.Errorf("xray: node %q invalid reality_dest %q: %w", a.vn.Cfg.Name, dest, err)
	}
	sids := append([]string(nil), inb.ShortIDs...)
	if len(sids) == 0 && a.vn.Cfg.RealityShortID != "" {
		sids = []string{a.vn.Cfg.RealityShortID}
	}
	grp.RealityDestHost = host
	grp.RealityDestPort = port
	grp.RealityPrivateKey = a.vn.Cfg.RealityPrivateKey
	grp.RealityShortIDs = sids
	if grp.Inbound.RealitySNI == "" {
		grp.Inbound.RealitySNI = a.vn.Cfg.RealitySNI
	}
	return nil
}

func (a *singboxPlanAccumulator) populateClientRoutes(grp *ClientGroupPlan, chains []topology.CompiledChain) error {
	for _, c := range chains {
		if err := a.ensureChainTarget(c, c.TerminatingIdx); err != nil {
			return err
		}
	}
	grp.PrimaryOutboundTag, grp.PrimaryIsBlackhole = a.routeTargetForChain(chains[0], chains[0].TerminatingIdx)

	for _, c := range chains[1:] {
		users := a.compiled.UsersByChain[c.Cfg.ID]
		if len(users) == 0 {
			continue
		}
		emails := make([]string, len(users))
		for i, u := range users {
			emails[i] = u.Email
		}
		obTag, isBlackhole := a.routeTargetForChain(c, c.TerminatingIdx)
		grp.SecondaryChainUserRoutes = append(grp.SecondaryChainUserRoutes, UserRoutePlan{
			Emails:      emails,
			OutboundTag: obTag,
			IsBlackhole: isBlackhole,
		})
	}
	return nil
}

func (a *singboxPlanAccumulator) routeTargetForChain(c topology.CompiledChain, curHopOrder int) (string, bool) {
	if firstIdx, lastIdx, ok := topology.NextHopPoolRange(c.Hops, curHopOrder); ok && lastIdx > firstIdx {
		return fmt.Sprintf("bal-c%d-h%d", c.Cfg.ID, c.Hops[firstIdx].HopOrder), false
	}
	if nextIdx := curHopOrder + 1; isSingboxPreferNodeHop(c, nextIdx) {
		edgeKey := singboxEdgeKey{chainID: c.Cfg.ID, hopOrder: c.Hops[nextIdx].HopOrder}
		if balTag, ok := a.balTagByEdge[edgeKey]; ok {
			return balTag, false
		}
	}
	t := topology.ChainHopTarget(c, curHopOrder)
	if curHopOrder == len(c.Hops)-1 && c.Cfg.EgressMode == topology.ChainModeDirect && t.BalancerTag == "" {
		return "direct", false
	}
	return resolveSingboxRouteTarget(t)
}

func resolveSingboxRouteTarget(t topology.ChainRouteTarget) (string, bool) {
	if t.BalancerTag != "" {
		return t.BalancerTag, false
	}
	if t.OutboundTag == "block" {
		return "", true
	}
	return t.OutboundTag, false
}

func (a *singboxPlanAccumulator) buildTransit(edges []topology.TransitEdge) error {
	if len(edges) == 0 {
		return nil
	}
	byTag := make(map[string][]topology.TransitEdge)
	for _, edge := range edges {
		tag := strings.TrimSpace(edge.Hop.TransitInboundTag)
		byTag[tag] = append(byTag[tag], edge)
		if fbTag := strings.TrimSpace(edge.Hop.FallbackTransitInboundTag); fbTag != "" {
			fbEdge := edge
			if topology.IsPreferTransitFamily(fbEdge.Hop.TransitFamily) {
				fbEdge.Hop.TransitFamily = topology.TransitFamilyIPv4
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

func (a *singboxPlanAccumulator) buildTransitGroup(tag string, edges []topology.TransitEdge, seenUUIDs map[string]singboxEdgeKey) error {
	tin, port, wirePfx, err := a.claimTransitGroupPort(tag)
	if err != nil {
		return err
	}
	publicClients, wgClients, err := a.collectTransitGroupClients(edges, tin.Protocol, tin.Transport, seenUUIDs)
	if err != nil {
		return err
	}
	needV4, needV6, needWG0 := topology.InspectTransitFamilies(edges)
	secMode, noneListen := resolveGroupSecurity(tag, tin)
	specs, err := topology.ResolveTransitListenersWithPrefix(a.vn.Cfg, port, needV4, needV6, needWG0, secMode, noneListen, wirePfx)
	if err != nil {
		return err
	}
	transitTags, err := a.appendTransitInboundPlansForGroup(specs, tag, tin, publicClients, wgClients, needV4 || needV6)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if err := a.ensureChainTarget(edge.Chain, edge.Hop.HopOrder); err != nil {
			return err
		}
		obTag, isBlackhole := a.routeTargetForChain(edge.Chain, edge.Hop.HopOrder)
		a.plan.TransitRoutes = append(a.plan.TransitRoutes, TransitRoutePlan{
			InboundTags: append([]string(nil), transitTags...),
			UserEmail:   fmt.Sprintf("transit-c%d-h%d", edge.Chain.Cfg.ID, edge.Hop.HopOrder),
			OutboundTag: obTag,
			IsBlackhole: isBlackhole,
		})
	}
	return nil
}

func (a *singboxPlanAccumulator) claimTransitGroupPort(tag string) (topology.ResolvedTransitInbound, int, string, error) {
	tin, err := topology.ResolveNodeTransitInbound(a.vn, tag, a.compiled.Defaults)
	if err != nil {
		return topology.ResolvedTransitInbound{}, 0, "", err
	}
	if !tin.Enabled {
		return topology.ResolvedTransitInbound{}, 0, "", fmt.Errorf("xray: node %q transit_inbound %q is disabled", a.vn.Cfg.Name, tin.Tag)
	}
	port := a.plan.TransitPort
	wirePfx := "transit"
	if tag != "" {
		port = tin.Port
		wirePfx = topology.NamedTransitInboundWireTagPrefix(tag)
	}
	netProto := InboundNetwork(tin.Protocol)
	netKey := fmt.Sprintf("%s:%d", netProto, port)
	if prev := a.usedNetPt[netKey]; prev != "" {
		return topology.ResolvedTransitInbound{}, 0, "", fmt.Errorf("singbox: node %q %s port %d collision between %s and %s", a.vn.Cfg.Name, netProto, port, prev, wirePfx)
	}
	a.usedNetPt[netKey] = wirePfx
	return tin, port, wirePfx, nil
}

func (a *singboxPlanAccumulator) collectTransitGroupClients(edges []topology.TransitEdge, protocol, transport string, seenUUIDs map[string]singboxEdgeKey) ([]topology.VLESSClient, []topology.VLESSClient, error) {
	publicFlow := ""
	if topology.FirstNonEmpty(protocol, topology.ClientProtocolVLESS) == topology.ClientProtocolVLESS && transport == topology.TransitTransportVision {
		publicFlow = topology.VLESSFlowVision
	}
	var publicClients, wgClients []topology.VLESSClient
	for _, edge := range edges {
		edgeKey := singboxEdgeKey{chainID: edge.Chain.Cfg.ID, hopOrder: edge.Hop.HopOrder}
		if prevOwner, dup := seenUUIDs[edge.Hop.TransitUUID]; dup && prevOwner != edgeKey {
			return nil, nil, fmt.Errorf("xray: duplicate transit_uuid on node %q", a.vn.Cfg.Name)
		}
		seenUUIDs[edge.Hop.TransitUUID] = edgeKey
		c := topology.VLESSClient{
			ID:    edge.Hop.TransitUUID,
			Email: fmt.Sprintf("transit-c%d-h%d", edge.Chain.Cfg.ID, edge.Hop.HopOrder),
		}
		if edge.Hop.TransitFamily == topology.TransitFamilyWG0 {
			wgClients = append(wgClients, c)
		} else {
			c.Flow = publicFlow
			publicClients = append(publicClients, c)
		}
	}
	return publicClients, wgClients, nil
}

func resolveGroupSecurity(tag string, tin topology.ResolvedTransitInbound) (string, string) {
	if tag == "" {
		return topology.SecurityModeReality, ""
	}
	return tin.SecurityMode, tin.NoneListenAddr
}

func (a *singboxPlanAccumulator) appendTransitInboundPlansForGroup(
	specs []topology.TransitListenerSpec,
	tag string,
	tin topology.ResolvedTransitInbound,
	publicClients, wgClients []topology.VLESSClient,
	needPublic bool,
) ([]string, error) {
	secMode := topology.SecurityModeReality
	if tag != "" {
		secMode = tin.SecurityMode
	}
	var rHost string
	var rPort int
	var sids []string
	if needPublic && secMode == topology.SecurityModeReality {
		var dest string
		var err error
		if tag == "" {
			dest, err = topology.ResolveRealityDest(a.vn.Cfg, a.clusterIPs)
			if err != nil {
				return nil, err
			}
			if err := topology.ValidateServerRealityParams(a.vn.Cfg); err != nil {
				return nil, err
			}
			if a.vn.Cfg.RealityShortID != "" {
				sids = []string{a.vn.Cfg.RealityShortID}
			}
		} else {
			dest, err = topology.ResolveTransitInboundRealityDest(a.vn, tin, a.clusterIPs)
			if err != nil {
				return nil, err
			}
			sids = append([]string(nil), tin.ShortIDs...)
		}
		rHost, rPort, err = parseHostPortWithDefault(dest, topology.DefaultPublicPort)
		if err != nil {
			return nil, err
		}
	}

	tags := make([]string, 0, len(specs))
	for _, spec := range specs {
		inb := TransitInboundPlan{
			Tag:    spec.Tag,
			Listen: spec.Listen,
			Port:   spec.Port,
			IsWG0:  spec.IsWG0,
		}
		if spec.IsWG0 {
			inb.Users = wgClients
		} else {
			a.populatePublicTransitInboundPlan(&inb, tin, secMode, publicClients, rHost, rPort, sids)
		}
		a.plan.TransitInbounds = append(a.plan.TransitInbounds, inb)
		tags = append(tags, spec.Tag)
	}
	return tags, nil
}

func (a *singboxPlanAccumulator) populatePublicTransitInboundPlan(
	inb *TransitInboundPlan,
	tin topology.ResolvedTransitInbound,
	secMode string,
	publicClients []topology.VLESSClient,
	rHost string,
	rPort int,
	sids []string,
) {
	proto := topology.FirstNonEmpty(tin.Protocol, topology.ClientProtocolVLESS)
	inb.Users = publicClients
	inb.Protocol = proto
	inb.SecurityMode = secMode
	inb.TLSCertSource = tin.TLSCertSource
	inb.TLSCertFile = tin.TLSCertFile
	inb.TLSKeyFile = tin.TLSKeyFile
	inb.TLSSNI = tin.TLSSNI
	inb.TLSALPN = append([]string(nil), tin.TLSALPN...)
	if proto == topology.ClientProtocolAnyTLS {
		inb.PaddingScheme = append([]string(nil), tin.PaddingScheme...)
		inb.Fallback = anyTLSFallbackFromParts(tin.FallbackServer, tin.FallbackServerPort)
		return
	}
	if proto == topology.ClientProtocolHysteria2 {
		inb.Obfs = tin.Obfs
		inb.ObfsPassword = tin.ObfsPassword
		inb.UpMbps = tin.UpMbps
		inb.DownMbps = tin.DownMbps
		return
	}
	inb.Transport = tin.Transport
	inb.WSPath = topology.FirstNonEmpty(tin.WSPath, SingboxDefaultTransitWSPath)
	inb.WSHost = tin.WSHost
	inb.GRPCServiceName = topology.FirstNonEmpty(tin.GRPCServiceName, SingboxDefaultTransitGRPC)
	inb.RealitySNI = tin.RealitySNI
	inb.RealityPrivateKey = a.vn.Cfg.RealityPrivateKey
	inb.RealityShortIDs = sids
	inb.RealityDestHost = rHost
	inb.RealityDestPort = rPort
}

func (a *singboxPlanAccumulator) ensureChainTarget(c topology.CompiledChain, curHopOrder int) error {
	startIdx := curHopOrder + 1
	if curHopOrder >= 0 && curHopOrder < len(c.Hops) && c.Hops[curHopOrder].PoolGroup != "" {
		startIdx = topology.HopPoolEndIdx(c.Hops, curHopOrder) + 1
	}
	if startIdx < len(c.Hops) {
		nextHop := c.Hops[startIdx]
		if nextHop.Kind == topology.ChainHopKindGateway {
			tag := fmt.Sprintf("gw-c%d-h%d", c.Cfg.ID, nextHop.HopOrder)
			return a.addGatewayOutbound(tag, nextHop.GatewayConfig)
		}
		if nextHop.PoolGroup != "" {
			endIdx := topology.HopPoolEndIdx(c.Hops, startIdx)
			if endIdx > startIdx {
				return a.addPoolNextHopOutbounds(c.Cfg.ID, c.Hops, startIdx, endIdx)
			}
		}
		nextVN := a.compiled.NodesByID[nextHop.NodeID]
		if topology.HopUsesBalancer(nextHop) {
			return a.addPreferNextHopOutbounds(c.Cfg.ID, nextHop, nextVN)
		}
		tag := fmt.Sprintf("hop-c%d-h%d", c.Cfg.ID, nextHop.HopOrder)
		return a.addNextHopOutbound(tag, nextHop, nextVN, nextHop.TransitFamily)
	}
	switch c.Cfg.EgressMode {
	case topology.ChainModeDirect:
		a.plan.RequiresDirectOut = true
		return nil
	case topology.ChainModeBlackhole:
		return nil
	case topology.ChainModeGateway:
		tag := fmt.Sprintf("egress-c%d", c.Cfg.ID)
		return a.addGatewayOutbound(tag, c.Cfg.GatewayConfig)
	default:
		return fmt.Errorf("xray: unsupported egress_mode %q", c.Cfg.EgressMode)
	}
}

func (a *singboxPlanAccumulator) addPoolNextHopOutbounds(chainID int64, hops []topology.ChainHopConfig, firstIdx, lastIdx int) error {
	balTag := fmt.Sprintf("bal-c%d-h%d", chainID, hops[firstIdx].HopOrder)
	if _, dup := a.seenBal[balTag]; dup {
		return nil
	}
	outbounds := make([]string, 0, lastIdx-firstIdx+1)
	for i := firstIdx; i <= lastIdx; i++ {
		nh := hops[i]
		nextVN := a.compiled.NodesByID[nh.NodeID]
		tag := fmt.Sprintf("hop-c%d-h%d", chainID, nh.HopOrder)
		if err := a.addNextHopOutbound(tag, nh, nextVN, nh.TransitFamily); err != nil {
			return err
		}
		outbounds = append(outbounds, tag)
	}
	tolerance := a.plan.Config.EffectiveURLTestTolerance()
	if strings.EqualFold(strings.TrimSpace(hops[firstIdx].PoolStrategy), topology.PoolStrategyFailover) {
		// High latency hysteresis keeps the primary hop sticky during normal jitter
		// while still failing over when the primary degrades or becomes unreachable.
		tolerance = max(tolerance, 10000)
	}
	a.seenBal[balTag] = struct{}{}
	a.plan.PreferBalancers = append(a.plan.PreferBalancers, BalancerPlan{
		Tag:       balTag,
		Outbounds: outbounds,
		Interval:  a.plan.Config.EffectiveURLTestInterval(),
		Tolerance: tolerance,
	})
	return nil
}

func (a *singboxPlanAccumulator) addGatewayOutbound(tag string, cfg *upstream.NormalizedConfig) error {
	if _, dup := a.seenOut[tag]; dup {
		return nil
	}
	norm, err := cfg.Validate(upstream.ValidateOptions{})
	if err != nil {
		return err
	}
	a.seenOut[tag] = struct{}{}
	a.plan.GatewayOutbounds = append(a.plan.GatewayOutbounds, GatewayOutboundPlan{
		Tag:           tag,
		GatewayConfig: norm,
	})
	return nil
}

func (a *singboxPlanAccumulator) addPreferNextHopOutbounds(chainID int64, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode) error {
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
	a.plan.PreferBalancers = append(a.plan.PreferBalancers, BalancerPlan{
		Tag:       canon.balTag,
		Outbounds: outbounds,
		Interval:  a.plan.Config.EffectiveURLTestInterval(),
		Tolerance: a.plan.Config.EffectiveURLTestTolerance(),
	})
	return nil
}

func (a *singboxPlanAccumulator) buildSingboxBalancerMembers(canon singboxCanonicalPrefer, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode) ([]string, error) {
	fbTag := strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	if !topology.IsPreferTransitFamily(nextHop.TransitFamily) {
		primaryTag := canon.outPrefix + "-pri"
		fallbackTag := canon.outPrefix + "-fb"
		if err := a.validateHopTransitProtocol(nextHop, nextVN, nextHop.TransitFamily); err != nil {
			return nil, err
		}
		if err := a.addNextHopOutboundForInboundWithUUID(primaryTag, nextHop.TransitInboundTag, nextVN, nextHop.TransitFamily, canon.transitUUID); err != nil {
			return nil, err
		}
		if err := a.addNextHopOutboundForInboundWithUUID(fallbackTag, fbTag, nextVN, nextHop.TransitFamily, canon.transitUUID); err != nil {
			return nil, err
		}
		return []string{primaryTag, fallbackTag}, nil
	}
	primaryFam := topology.PrimaryTransitFamily(nextHop.TransitFamily)
	fallbackFam := topology.FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("%s-%s", canon.outPrefix, topology.TransitFamilyTagSuffix(primaryFam))
	secondaryTag := fmt.Sprintf("%s-%s", canon.outPrefix, topology.TransitFamilyTagSuffix(fallbackFam))
	if err := a.validateHopTransitProtocol(nextHop, nextVN, primaryFam); err != nil {
		return nil, err
	}
	if err := a.addNextHopOutboundForInboundWithUUID(primaryTag, nextHop.TransitInboundTag, nextVN, primaryFam, canon.transitUUID); err != nil {
		return nil, err
	}
	if err := a.addNextHopOutboundForInboundWithUUID(secondaryTag, nextHop.TransitInboundTag, nextVN, fallbackFam, canon.transitUUID); err != nil {
		return nil, err
	}
	if fbTag == "" {
		return []string{primaryTag, secondaryTag}, nil
	}
	if err := a.validateInboundTransitProtocol(nextHop, fbTag, nextVN, topology.TransitFamilyIPv4); err != nil {
		return nil, err
	}
	fallbackTag := canon.outPrefix + "-fb"
	if err := a.addNextHopOutboundForInboundWithUUID(fallbackTag, fbTag, nextVN, topology.TransitFamilyIPv4, canon.transitUUID); err != nil {
		return nil, err
	}
	return []string{primaryTag, secondaryTag, fallbackTag}, nil
}

func (a *singboxPlanAccumulator) validateHopTransitProtocol(nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, family string) error {
	if err := a.validateInboundTransitProtocol(nextHop, nextHop.TransitInboundTag, nextVN, family); err != nil {
		return err
	}
	if fbTag := strings.TrimSpace(nextHop.FallbackTransitInboundTag); fbTag != "" {
		return a.validateInboundTransitProtocol(nextHop, fbTag, nextVN, family)
	}
	return nil
}

func (a *singboxPlanAccumulator) validateInboundTransitProtocol(nextHop topology.ChainHopConfig, inboundTag string, nextVN topology.CompiledNode, family string) error {
	if family == topology.TransitFamilyWG0 || nextHop.TransitProtocol == "" {
		return nil
	}
	tin, err := topology.ResolveNodeTransitInbound(nextVN, inboundTag, a.compiled.Defaults)
	if err != nil {
		return err
	}
	proto := topology.FirstNonEmpty(tin.Protocol, topology.ClientProtocolVLESS)
	if !strings.EqualFold(nextHop.TransitProtocol, proto) {
		return fmt.Errorf("singbox: chain hop %d transit_protocol %q does not match resolved inbound %q protocol %q", nextHop.HopOrder, nextHop.TransitProtocol, tin.Tag, proto)
	}
	return nil
}

func (a *singboxPlanAccumulator) addNextHopOutbound(tag string, nextHop topology.ChainHopConfig, nextVN topology.CompiledNode, family string) error {
	if err := a.validateHopTransitProtocol(nextHop, nextVN, family); err != nil {
		return err
	}
	return a.addNextHopOutboundForInboundWithUUID(tag, nextHop.TransitInboundTag, nextVN, family, nextHop.TransitUUID)
}

func (a *singboxPlanAccumulator) addNextHopOutboundForInboundWithUUID(tag, inboundTag string, nextVN topology.CompiledNode, family, transitUUID string) error {
	if _, dup := a.seenOut[tag]; dup {
		return nil
	}
	nextPort, err := topology.EffectiveNodeTransitPort(nextVN)
	if err != nil {
		return err
	}
	if family == topology.TransitFamilyWG0 {
		if nextVN.CoreType == topology.CoreTypeXray && a.xrayTargetHasXrayWG0Edge(nextVN.Cfg.ID) {
			nextPort++
			if nextPort > 65535 {
				return fmt.Errorf("xray: node %q wg0 tcp transit port %d exceeds 65535", nextVN.Cfg.Name, nextPort)
			}
		}
		a.seenOut[tag] = struct{}{}
		a.plan.NextHopOutbounds = append(a.plan.NextHopOutbounds, NextHopOutboundPlan{
			Tag:     tag,
			Address: nextVN.Cfg.WGIP,
			Port:    nextPort,
			UUID:    transitUUID,
			IsWG0:   true,
		})
		return nil
	}

	tin, err := topology.ResolveNodeTransitInbound(nextVN, inboundTag, a.compiled.Defaults)
	if err != nil {
		return err
	}
	ep, err := topology.ResolvePublicTransitDialEndpoint(nextVN, tin, family)
	if err != nil {
		return err
	}
	nextNode := nextVN.Cfg
	fp := topology.FirstNonEmpty(a.plan.Fingerprint, nextVN.Fingerprint, topology.DefaultFingerprint)
	if tin.Tag != "" {
		fp = topology.FirstNonEmpty(tin.Fingerprint, fp)
	}
	a.seenOut[tag] = struct{}{}
	proto := topology.FirstNonEmpty(tin.Protocol, topology.ClientProtocolVLESS)
	nh := NextHopOutboundPlan{
		Tag:            tag,
		Address:        ep.Address,
		Port:           ep.Port,
		UUID:           transitUUID,
		Protocol:       proto,
		SecurityMode:   ep.SecurityMode,
		TLSSNI:         ep.TLSSNI,
		TLSALPN:        ep.TLSALPN,
		DomainStrategy: ep.DomainStrategy,
		Fingerprint:    fp,
	}
	switch proto {
	case topology.ClientProtocolAnyTLS:
		nh.IdleSessionCheckInterval = tin.IdleSessionCheckInterval
		nh.IdleSessionTimeout = tin.IdleSessionTimeout
		nh.MinIdleSession = tin.MinIdleSession
	case topology.ClientProtocolHysteria2:
		nh.Obfs = tin.Obfs
		nh.ObfsPassword = tin.ObfsPassword
		nh.UpMbps = tin.UpMbps
		nh.DownMbps = tin.DownMbps
	default:
		nh.Transport = tin.Transport
		nh.WSPath = tin.WSPath
		nh.WSHost = tin.WSHost
		nh.GRPCServiceName = tin.GRPCServiceName
		nh.RealitySNI = tin.RealitySNI
		nh.RealityPubKey = nextNode.RealityPublicKey
		nh.RealityShortID = topology.FirstTransitShortID(tin.ShortIDs, nextNode.RealityShortID)
	}
	a.plan.NextHopOutbounds = append(a.plan.NextHopOutbounds, nh)
	return nil
}

func (a *singboxPlanAccumulator) xrayTargetHasXrayWG0Edge(targetNodeID int64) bool {
	edges := topology.CollectTransitEdgesForNode(a.compiled.Chains, targetNodeID)
	for _, e := range edges {
		if e.Hop.TransitFamily == topology.TransitFamilyWG0 && !topology.IsSingboxTransitEdge(e, a.compiled.NodesByID) {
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
func ResolveSingboxClientInbounds(n topology.NodeConfig) ([]InboundConfig, error) {
	cfg, err := ParseSingboxCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return nil, err
	}
	if len(cfg.ClientInbounds) == 0 {
		fp := strings.ToLower(strings.TrimSpace(n.Fingerprint))
		if fp == "" {
			fp = topology.DefaultFingerprint
		}
		return []InboundConfig{{
			Tag:               "default",
			Protocol:          topology.ClientProtocolVLESS,
			Port:              topology.DefaultPublicPort,
			SecurityMode:      topology.SecurityModeReality,
			Transport:         topology.ClientTransportVision,
			RealityMode:       topology.FirstNonEmpty(n.RealityMode, topology.RealityModeSelfSteal),
			RealitySNI:        n.RealitySNI,
			RealityDest:       n.RealityDest,
			CoverTLSPort:      n.CoverTLSPort,
			ClientFingerprint: fp,
		}}, nil
	}
	sortOut := make([]InboundConfig, len(cfg.ClientInbounds))
	copy(sortOut, cfg.ClientInbounds)
	sort.SliceStable(sortOut, func(i, j int) bool {
		return i < j
	})
	return sortOut, nil
}

func cloneAnyMasquerade(raw any) *Masquerade {
	if m, ok := raw.(*Masquerade); ok && m != nil {
		return m.Clone()
	}
	return nil
}
