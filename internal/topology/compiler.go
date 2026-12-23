package topology

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/upstream"
)

// ComputeNodeChainRoutingSig computes a deterministic signature covering the secondary-chain
// user lists on multi-chain (node, port) pairs for nodeName. Changes to secondary-chain user
// lists alter Xray routing.rules and therefore require a node restart instead of live user sync.
func ComputeNodeChainRoutingSig(state ClusterState, nodeName string) string {
	return ComputeNodeChainRoutingSigWithOptions(state, nodeName, CompileOptions{})
}

// ComputeNodeChainRoutingSigWithOptions computes the routing signature using explicit CompileOptions.
func ComputeNodeChainRoutingSigWithOptions(state ClusterState, nodeName string, opts CompileOptions) string {
	node, err := FindNode(state.Nodes, nodeName)
	if err != nil || !node.Enabled {
		return ""
	}
	compiled, err := CompileClusterWithOptions(state, opts)
	if err != nil {
		return ""
	}
	return compiled.NodeChainRoutingSig(nodeName)
}

// NodeChainRoutingSig computes the routing signature for nodeName using an already-compiled
// cluster snapshot without re-compiling the cluster.
func (cc *CompiledCluster) NodeChainRoutingSig(nodeName string) string {
	if cc == nil {
		return ""
	}
	vn, ok := cc.NodeByName(nodeName)
	if !ok || !vn.Cfg.Enabled {
		return ""
	}
	if vn.CoreType == CoreTypeHAProxy || vn.CoreType == CoreTypeNone {
		return ""
	}

	groups, err := cc.NodeClientGroups(vn.Cfg.ID)
	if err != nil || len(groups) == 0 {
		return ""
	}

	var b strings.Builder
	for _, g := range groups {
		if len(g.Chains) <= 1 {
			continue
		}
		// Chains #2..K (index 1..) generate per-User routing rules when they have active users.
		for _, c := range g.Chains[1:] {
			users := cc.UsersByChain[c.Cfg.ID]
			if len(users) == 0 {
				continue
			}
			appendChainRoutingSig(&b, g.Key, c, users)
		}
	}
	return b.String()
}

func appendChainRoutingSig(b *strings.Builder, key ClientGroupKey, c CompiledChain, users []VLESSClient) {
	target := ClientChainTarget(c).SigValue()
	fmt.Fprintf(b, "%s:%t:%d:%s:%t:%d:%s:%s:%d:", key.InboundTag, key.IsL4, key.Port, key.Family, key.AcceptProxy, c.Cfg.ID, target, c.Cfg.EgressMode, c.Cfg.GatewayID)
	if c.Cfg.EgressMode == ChainModeGateway && c.Cfg.GatewayID <= 0 && c.Cfg.GatewayConfig != nil {
		b.WriteString(gatewayConfigSigHash(c.Cfg.GatewayConfig))
		b.WriteByte(':')
	}
	for _, h := range c.Hops {
		fmt.Fprintf(b, "%d:%s:%d:%d:%s:%s:%s:", h.HopOrder, h.Kind, h.NodeID, h.GatewayID, h.TransitFamily, h.TransitInboundTag, h.FallbackTransitInboundTag)
		if h.Kind == ChainHopKindGateway && h.GatewayID <= 0 && h.GatewayConfig != nil {
			b.WriteString(gatewayConfigSigHash(h.GatewayConfig))
			b.WriteByte(':')
		}
	}
	for _, u := range users {
		fmt.Fprintf(b, "%d:%s;", len(u.Email), u.Email)
	}
}

func gatewayConfigSigHash(cfg *upstream.NormalizedConfig) string {
	canonical, err := cfg.CanonicalJSON()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

type CompiledNode struct {
	Cfg                  NodeConfig
	CoreType             string
	Hints                NodeHints
	HasV4                bool
	HasV6                bool
	SecurityMode         string
	ClientTransport      string
	TransitTransport     string
	TransitSecurityMode  string
	Fingerprint          string
	SpiderX              string
	DomainStrategy       string
	SniffingMode         string
	SniffingDestOverride []string
	BlockPrivateIPs      string
	TransitXMux          *XHTTPXMuxSettings
	TransitKeepAlive     *int
}

// CoreCapabilities describes the topology-relevant routing capabilities of a core type.
type CoreCapabilities struct {
	SupportsClientTermination bool
	SupportsL4Passthrough     bool
}

// CoreCapabilityResolver looks up capabilities for a core type (used by core.Registry).
type CoreCapabilityResolver func(coreType string) (CoreCapabilities, bool)

// CompileOptions configures optional extensions for CompileClusterWithOptions.
type CompileOptions struct {
	RequireGatewayConfig bool
	ResolveCapabilities  CoreCapabilityResolver
	ResolveNodeParser    CoreNodeParserResolver
}

func coreSupportsClientTerminationWithOpts(coreType string, opts CompileOptions) bool {
	if opts.ResolveCapabilities != nil {
		if caps, ok := opts.ResolveCapabilities(coreType); ok {
			return caps.SupportsClientTermination
		}
	}
	return CoreSupportsClientTermination(coreType)
}

func coreSupportsL4PassthroughWithOpts(coreType string, opts CompileOptions) bool {
	if opts.ResolveCapabilities != nil {
		if caps, ok := opts.ResolveCapabilities(coreType); ok {
			return caps.SupportsL4Passthrough
		}
	}
	return CoreSupportsL4Passthrough(coreType)
}

type CompiledChain struct {
	Cfg                     ChainConfig
	Hops                    []ChainHopConfig // sorted by HopOrder 0..len-1
	TerminatingIdx          int              // index of first hop with client termination capability
	Inbound                 ResolvedClientInbound
	resolvedTransit         map[int]ResolvedTransitInbound
	resolvedFallbackTransit map[int]ResolvedTransitInbound
}

// ResolvedTransitInbound returns the effective primary transit inbound resolved for hopOrder.
func (c CompiledChain) ResolvedTransitInbound(hopOrder int) (ResolvedTransitInbound, bool) {
	if c.resolvedTransit == nil {
		return ResolvedTransitInbound{}, false
	}
	tin, ok := c.resolvedTransit[hopOrder]
	return tin, ok
}

// ResolvedFallbackTransitInbound returns the fallback transit inbound resolved for hopOrder.
func (c CompiledChain) ResolvedFallbackTransitInbound(hopOrder int) (ResolvedTransitInbound, bool) {
	if c.resolvedFallbackTransit == nil {
		return ResolvedTransitInbound{}, false
	}
	tin, ok := c.resolvedFallbackTransit[hopOrder]
	return tin, ok
}

type CompiledCluster struct {
	NodesByID            map[int64]CompiledNode
	NodesByName          map[string]int64
	Chains               []CompiledChain // enabled, non-blackhole chains sorted by ID ASC
	UsersByChain         map[int64][]VLESSClient
	Defaults             TransportDefaults
	ClientChainsByNode   map[int64][]CompiledChain
	TransitEdgesByNode   map[int64][]TransitEdge
	FreedomEgressNodes   map[int64]bool
	HAProxyEdgesByNodeID map[int64][]HAProxyEdge
}

// NodeByName looks up a compiled node by exact node name in O(1).
func (cc *CompiledCluster) NodeByName(name string) (CompiledNode, bool) {
	if cc == nil {
		return CompiledNode{}, false
	}
	id, ok := cc.NodesByName[name]
	if !ok {
		return CompiledNode{}, false
	}
	vn, ok := cc.NodesByID[id]
	return vn, ok
}

// NodeClientGroups resolves client listener groups for nodeID using only chains terminating
// on nodeID (indexed during CompileCluster).
func (cc *CompiledCluster) NodeClientGroups(nodeID int64) ([]ClientListenerGroup, error) {
	if cc == nil {
		return nil, nil
	}
	vn, ok := cc.NodesByID[nodeID]
	if !ok {
		return nil, fmt.Errorf("xray: node id %d not found in compiled cluster", nodeID)
	}
	chains := cc.ClientChainsByNode[nodeID]
	if len(chains) == 0 {
		return nil, nil
	}
	return ResolveNodeClientGroups(vn, chains, cc.NodesByID)
}

// NodeTransitEdges returns pre-indexed incoming transit edges for nodeID in deterministic
// (chain ID, hop order) order.
func (cc *CompiledCluster) NodeTransitEdges(nodeID int64) []TransitEdge {
	if cc == nil {
		return nil
	}
	return cc.TransitEdgesByNode[nodeID]
}

// NodeHasFreedomEgress reports whether nodeID is the final managed node of any direct-egress chain.
func (cc *CompiledCluster) NodeHasFreedomEgress(nodeID int64) bool {
	if cc == nil {
		return false
	}
	return cc.FreedomEgressNodes[nodeID]
}

func isBuiltInCore(coreType string) bool {
	switch coreType {
	case "", CoreTypeXray, CoreTypeHAProxy, CoreTypeSingbox:
		return true
	}
	return false
}

func isParsedCore(coreType string, resolve CoreNodeParserResolver) bool {
	if coreType == CoreTypeNone {
		return true
	}
	if resolve == nil {
		return false
	}
	parser, hasParser := resolve(coreType)
	return hasParser && parser != nil
}

func validateNodeRecordWithOptions(n NodeConfig, opts CompileOptions) (CompiledNode, error) {
	coreType, err := NormalizeCoreType(n.CoreType)
	hasCustomCap := false
	if err != nil {
		customType := strings.ToLower(strings.TrimSpace(n.CoreType))
		if opts.ResolveCapabilities == nil || customType == "" {
			return CompiledNode{}, fmt.Errorf("topology: node %q: %w", n.Name, err)
		}
		if _, ok := opts.ResolveCapabilities(customType); !ok {
			return CompiledNode{}, fmt.Errorf("topology: node %q: %w", n.Name, err)
		}
		coreType = customType
		hasCustomCap = true
	}
	if !n.Enabled || coreType == CoreTypeNone {
		return CompiledNode{Cfg: n, CoreType: coreType}, nil
	}
	hasV4, hasV6, err := ValidateOptionalNodeIPs(n)
	if err != nil {
		return CompiledNode{}, err
	}
	if err := ValidateWGIP(n.WGIP); err != nil {
		return CompiledNode{}, fmt.Errorf("topology: node %q: %w", n.Name, err)
	}
	var parser CoreNodeParser
	var hasParser bool
	if opts.ResolveNodeParser != nil {
		parser, hasParser = opts.ResolveNodeParser(coreType)
	}
	if !hasParser || parser == nil {
		if hasCustomCap && !isBuiltInCore(coreType) {
			return CompiledNode{
				Cfg:      n,
				CoreType: coreType,
				Hints: NodeHints{
					CoreType:              coreType,
					SecurityMode:          SecurityModeReality,
					PrimaryInboundEnabled: true,
					Transit: NodeTransitHints{
						SecurityMode: SecurityModeReality,
					},
				},
				HasV4:        hasV4,
				HasV6:        hasV6,
				SecurityMode: SecurityModeReality,
			}, nil
		}
		return CompiledNode{}, fmt.Errorf("topology: node %q: no core node parser registered for core_type %q", n.Name, coreType)
	}
	hints, err := parser.ParseHints(n)
	if err != nil {
		return CompiledNode{}, err
	}
	vn := CompiledNode{
		Cfg:      n,
		CoreType: coreType,
		Hints:    hints,
		HasV4:    hasV4,
		HasV6:    hasV6,
	}
	return parser.ValidateNode(vn)
}

func CompileCluster(state ClusterState, requireGatewayOutbound bool) (CompiledCluster, error) {
	return CompileClusterWithOptions(state, CompileOptions{
		RequireGatewayConfig: requireGatewayOutbound,
	})
}

func CompileClusterWithOptions(state ClusterState, opts CompileOptions) (CompiledCluster, error) {
	td, err := ResolveTransportDefaults(state)
	if err != nil {
		return CompiledCluster{}, err
	}

	nodesByID := make(map[int64]CompiledNode, len(state.Nodes))
	nodesByName := make(map[string]int64, len(state.Nodes))
	for _, n := range state.Nodes {
		if n.ID <= 0 {
			return CompiledCluster{}, fmt.Errorf("xray: node %q has invalid id %d", n.Name, n.ID)
		}
		if _, dup := nodesByID[n.ID]; dup {
			return CompiledCluster{}, fmt.Errorf("xray: duplicate node id %d", n.ID)
		}
		vn, err := validateNodeRecordWithOptions(n, opts)
		if err != nil {
			return CompiledCluster{}, err
		}
		nodesByID[n.ID] = vn
		nodesByName[n.Name] = n.ID
	}

	activeChains, activeChainIDs, err := validateEnabledChains(state.Chains, nodesByID, td, opts)
	if err != nil {
		return CompiledCluster{}, err
	}

	haProxyEdgesByNode := buildHAProxyEdges(activeChains, nodesByID)
	if err := validateHAProxyEdges(nodesByID, haProxyEdgesByNode); err != nil {
		return CompiledCluster{}, err
	}
	if err := validateSharedNamedInboundCoexistence(activeChains, haProxyEdgesByNode); err != nil {
		return CompiledCluster{}, err
	}

	usersByChain, err := collectActiveChainBindings(state.Bindings, activeChainIDs)
	if err != nil {
		return CompiledCluster{}, err
	}

	clientChainsByNode, transitEdgesByNode, freedomEgressNodes := indexCompiledChains(activeChains)

	return CompiledCluster{
		NodesByID:            nodesByID,
		NodesByName:          nodesByName,
		Chains:               activeChains,
		UsersByChain:         usersByChain,
		Defaults:             td,
		ClientChainsByNode:   clientChainsByNode,
		TransitEdgesByNode:   transitEdgesByNode,
		FreedomEgressNodes:   freedomEgressNodes,
		HAProxyEdgesByNodeID: haProxyEdgesByNode,
	}, nil
}

func indexCompiledChains(activeChains []CompiledChain) (
	map[int64][]CompiledChain,
	map[int64][]TransitEdge,
	map[int64]bool,
) {
	clientChainsByNode := make(map[int64][]CompiledChain)
	transitEdgesByNode := make(map[int64][]TransitEdge)
	freedomEgressNodes := make(map[int64]bool)

	for _, c := range activeChains {
		if c.TerminatingIdx >= 0 && c.TerminatingIdx < len(c.Hops) {
			termHop := c.Hops[c.TerminatingIdx]
			if termHop.Kind == ChainHopKindNode {
				clientChainsByNode[termHop.NodeID] = append(clientChainsByNode[termHop.NodeID], c)
			}
		}
		for _, h := range c.Hops {
			if h.HopOrder > c.TerminatingIdx && h.Kind == ChainHopKindNode {
				transitEdgesByNode[h.NodeID] = append(transitEdgesByNode[h.NodeID], TransitEdge{Chain: c, Hop: h})
			}
		}
		markChainFreedomEgressNodes(c, freedomEgressNodes)
	}
	return clientChainsByNode, transitEdgesByNode, freedomEgressNodes
}

func markChainFreedomEgressNodes(c CompiledChain, freedomEgressNodes map[int64]bool) {
	if c.Cfg.EgressMode != ChainModeDirect || len(c.Hops) == 0 {
		return
	}
	lastIdx := len(c.Hops) - 1
	if c.Hops[lastIdx].Kind != ChainHopKindNode {
		return
	}
	startIdx := lastIdx
	if g := c.Hops[lastIdx].PoolGroup; g != "" {
		for startIdx > 0 && c.Hops[startIdx-1].PoolGroup == g {
			startIdx--
		}
	}
	for i := startIdx; i <= lastIdx; i++ {
		if c.Hops[i].Kind == ChainHopKindNode {
			freedomEgressNodes[c.Hops[i].NodeID] = true
		}
	}
}

func validateEnabledChains(rawChains []ChainConfig, nodesByID map[int64]CompiledNode, td TransportDefaults, opts CompileOptions) ([]CompiledChain, map[int64]struct{}, error) {
	seenChainIDs := make(map[int64]struct{}, len(rawChains))
	activeChainIDs := make(map[int64]struct{}, len(rawChains))
	var activeChains []CompiledChain

	for _, c := range rawChains {
		if c.ID <= 0 {
			return nil, nil, fmt.Errorf("xray: chain %q has invalid id %d", c.Name, c.ID)
		}
		if _, dup := seenChainIDs[c.ID]; dup {
			return nil, nil, fmt.Errorf("xray: duplicate chain id %d", c.ID)
		}
		seenChainIDs[c.ID] = struct{}{}

		if !c.Enabled {
			continue
		}
		switch c.EgressMode {
		case ChainModeDirect, ChainModeGateway:
		case ChainModeBlackhole:
			continue
		default:
			return nil, nil, fmt.Errorf("xray: chain %d (%q) has invalid egress_mode %q", c.ID, c.Name, c.EgressMode)
		}

		vc, err := validateActiveChain(c, nodesByID, td, opts)
		if err != nil {
			return nil, nil, err
		}
		activeChainIDs[c.ID] = struct{}{}
		activeChains = append(activeChains, vc)
	}

	sort.Slice(activeChains, func(i, j int) bool {
		return activeChains[i].Cfg.ID < activeChains[j].Cfg.ID
	})
	return activeChains, activeChainIDs, nil
}

func validateActiveChain(c ChainConfig, nodesByID map[int64]CompiledNode, td TransportDefaults, opts CompileOptions) (CompiledChain, error) {
	if c.EntryPort < 0 || c.EntryPort > 65535 {
		return CompiledChain{}, fmt.Errorf("xray: chain %d has invalid entry_port %d", c.ID, c.EntryPort)
	}
	if len(c.Hops) < 1 || len(c.Hops) > MaxChainHops {
		return CompiledChain{}, fmt.Errorf("xray: chain %d must have 1..%d hops (got %d)", c.ID, MaxChainHops, len(c.Hops))
	}

	hops := make([]ChainHopConfig, len(c.Hops))
	copy(hops, c.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})

	seenNodes := make(map[int64]struct{}, len(hops))
	seenGateways := make(map[int64]int, len(hops))
	for i := range hops {
		if err := validateChainHopEntry(c.ID, i, len(hops), &hops[i], seenNodes, seenGateways, nodesByID, opts.RequireGatewayConfig); err != nil {
			return CompiledChain{}, err
		}
	}
	if err := validateChainPoolsAndProtocols(c.ID, hops, nodesByID); err != nil {
		return CompiledChain{}, err
	}

	terminatingIdx, inb, resolvedTransit, resolvedFallback, err := resolveAndValidateChainTopology(c, hops, nodesByID, td, opts)
	if err != nil {
		return CompiledChain{}, err
	}
	if err := validateChainEntryReachabilityAndPort(c, hops, terminatingIdx, nodesByID, inb); err != nil {
		return CompiledChain{}, err
	}
	if err := validateChainEgressConfig(c, seenGateways, opts.RequireGatewayConfig); err != nil {
		return CompiledChain{}, err
	}

	return CompiledChain{
		Cfg:                     c,
		Hops:                    hops,
		TerminatingIdx:          terminatingIdx,
		Inbound:                 inb,
		resolvedTransit:         resolvedTransit,
		resolvedFallbackTransit: resolvedFallback,
	}, nil
}

func resolveAndValidateChainTopology(
	c ChainConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]CompiledNode,
	td TransportDefaults,
	opts CompileOptions,
) (int, ResolvedClientInbound, map[int]ResolvedTransitInbound, map[int]ResolvedTransitInbound, error) {
	terminatingIdx := -1
	for i, h := range hops {
		if h.Kind == ChainHopKindNode && coreSupportsClientTerminationWithOpts(nodesByID[h.NodeID].CoreType, opts) {
			terminatingIdx = i
			break
		}
	}
	if terminatingIdx == -1 {
		return -1, ResolvedClientInbound{}, nil, nil, fmt.Errorf("xray: chain %d has no client-terminating hop", c.ID)
	}
	termVN := nodesByID[hops[terminatingIdx].NodeID]
	if !isParsedCore(termVN.CoreType, opts.ResolveNodeParser) && strings.TrimSpace(c.ClientInboundTag) != "" {
		return -1, ResolvedClientInbound{}, nil, nil, fmt.Errorf("xray: chain %d cannot select client_inbound_tag %q on core_type %q", c.ID, c.ClientInboundTag, termVN.CoreType)
	}
	inb, err := ResolveNodeClientInbound(termVN, c.ClientInboundTag, td)
	if err != nil {
		return -1, ResolvedClientInbound{}, nil, nil, fmt.Errorf("xray: chain %d: %w", c.ID, err)
	}
	if !inb.Enabled {
		return -1, ResolvedClientInbound{}, nil, nil, fmt.Errorf("xray: chain %d references disabled client_inbound_tag %q on node %q", c.ID, inb.Tag, termVN.Cfg.Name)
	}

	resolvedTransit := make(map[int]ResolvedTransitInbound)
	resolvedFallback := make(map[int]ResolvedTransitInbound)
	for i := range hops {
		if hops[i].Kind != ChainHopKindNode {
			continue
		}
		if err := validateResolvedChainHop(c.ID, i, terminatingIdx, hops, nodesByID, inb, td, opts, resolvedTransit, resolvedFallback); err != nil {
			return -1, ResolvedClientInbound{}, nil, nil, err
		}
	}
	return terminatingIdx, inb, resolvedTransit, resolvedFallback, nil
}

func validateChainEntryReachabilityAndPort(
	c ChainConfig,
	hops []ChainHopConfig,
	terminatingIdx int,
	nodesByID map[int64]CompiledNode,
	inb ResolvedClientInbound,
) error {
	entryVN := nodesByID[hops[0].NodeID]
	if !entryVN.HasV4 && !entryVN.HasV6 {
		hasNoneExternalHost := terminatingIdx == 0 && inb.SecurityMode == SecurityModeNone && (inb.CDNHost != "" || strings.TrimSpace(entryVN.Cfg.PublicDomain) != "")
		if !hasNoneExternalHost {
			return fmt.Errorf("xray: chain %d hop 0 node %q must have at least one public IPv4 or IPv6 address", c.ID, entryVN.Cfg.Name)
		}
	}
	if terminatingIdx != 0 {
		if inb.Tag == "" {
			return validateL4PrimaryTargetPortCollision(c, nodesByID[hops[terminatingIdx].NodeID])
		}
		return nil
	}
	if inb.Tag != "" {
		if c.EntryPort != 0 && (entryVN.CoreType != CoreTypeSingbox || c.ClientInboundTag != "" || c.EntryPort != inb.Port) {
			return fmt.Errorf("xray: chain %d entry_port must be 0 when targeting named client_inbound %q directly (the inbound controls port %d)", c.ID, inb.Tag, inb.Port)
		}
		return nil
	}
	if err := ValidateNodeSNIMuxEntryPort(c.ID, c.EntryPort, entryVN); err != nil {
		return err
	}
	return validateDirectPrimaryPortCollision(c, entryVN, inb)
}

func validateL4PrimaryTargetPortCollision(c ChainConfig, termVN CompiledNode) error {
	targetPort := EffectiveNodeXrayTargetPort(termVN, c.EntryPort)
	for _, extra := range termVN.Hints.ClientInbounds {
		if extra.Enabled && ClientInboundNetwork(extra.Protocol) != InboundNetworkUDP && extra.Port == targetPort {
			return fmt.Errorf("xray: chain %d L4 target port %d collides with named client_inbound %q on node %q", c.ID, targetPort, extra.Tag, termVN.Cfg.Name)
		}
	}
	for _, tin := range termVN.Hints.TransitInbounds {
		if tin.Enabled && tin.Port == targetPort {
			return fmt.Errorf("xray: chain %d L4 target port %d collides with named transit_inbound %q on node %q", c.ID, targetPort, tin.Tag, termVN.Cfg.Name)
		}
	}
	return nil
}

func validateDirectPrimaryPortCollision(c ChainConfig, entryVN CompiledNode, inb ResolvedClientInbound) error {
	if c.EntryPort <= 0 {
		return nil
	}
	entryNet := ClientInboundNetwork(inb.Protocol)
	for _, extra := range entryVN.Hints.ClientInbounds {
		if extra.Enabled && ClientInboundNetwork(extra.Protocol) == entryNet && extra.Port == c.EntryPort {
			return fmt.Errorf("xray: chain %d entry_port %d collides with named client_inbound %q on node %q", c.ID, c.EntryPort, extra.Tag, entryVN.Cfg.Name)
		}
	}
	if entryNet == InboundNetworkTCP {
		for _, tin := range entryVN.Hints.TransitInbounds {
			if tin.Enabled && tin.Port == c.EntryPort {
				return fmt.Errorf("xray: chain %d entry_port %d collides with named transit_inbound %q on node %q", c.ID, c.EntryPort, tin.Tag, entryVN.Cfg.Name)
			}
		}
	}
	return nil
}

func validateResolvedChainHop(
	chainID int64,
	idx, terminatingIdx int,
	hops []ChainHopConfig,
	nodesByID map[int64]CompiledNode,
	inb ResolvedClientInbound,
	td TransportDefaults,
	opts CompileOptions,
	resolvedTransit map[int]ResolvedTransitInbound,
	resolvedFallback map[int]ResolvedTransitInbound,
) error {
	h := &hops[idx]
	vn := nodesByID[h.NodeID]
	if coreSupportsL4PassthroughWithOpts(vn.CoreType, opts) && !coreSupportsClientTerminationWithOpts(vn.CoreType, opts) {
		if err := validateHAProxyHopPlacement(chainID, idx, terminatingIdx, hops, vn); err != nil {
			return err
		}
		if idx > 0 {
			return validatePreTerminationL4Edge(chainID, idx, *h, hops, nodesByID)
		}
		return nil
	}
	if idx > terminatingIdx {
		return validatePostTerminationTransitHop(chainID, idx, h, hops, nodesByID, vn, td, resolvedTransit, resolvedFallback, opts)
	}
	if idx == terminatingIdx && idx > 0 {
		return validateL4TerminatingHop(chainID, idx, *h, hops, nodesByID, vn, inb)
	}
	return nil
}

func validatePreTerminationL4Edge(chainID int64, idx int, h ChainHopConfig, hops []ChainHopConfig, nodesByID map[int64]CompiledNode) error {
	if h.TransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop %d cannot specify transit_inbound_tag before client termination", chainID, h.HopOrder)
	}
	if h.FallbackTransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop %d cannot specify fallback_transit_inbound_tag before client termination", chainID, h.HopOrder)
	}
	var prevNode *NodeConfig
	if idx > 0 && hops[idx-1].Kind == ChainHopKindNode {
		cfg := nodesByID[hops[idx-1].NodeID].Cfg
		prevNode = &cfg
	}
	return validateStandardIPTransitFamily(chainID, h, prevNode, nodesByID[h.NodeID].Cfg)
}

func validateL4TerminatingHop(
	chainID int64,
	idx int,
	h ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]CompiledNode,
	vn CompiledNode,
	inb ResolvedClientInbound,
) error {
	if err := validatePreTerminationL4Edge(chainID, idx, h, hops, nodesByID); err != nil {
		return err
	}
	if vn.CoreType == CoreTypeSingbox && (inb.Protocol == ClientProtocolHysteria2 || inb.Protocol == ClientProtocolTUIC) {
		return fmt.Errorf("xray: chain %d cannot route L4 passthrough to UDP/QUIC protocol %q on singbox node %q", chainID, inb.Protocol, vn.Cfg.Name)
	}
	if inb.SecurityMode == SecurityModeNone {
		return fmt.Errorf("xray: chain %d cannot route L4 passthrough to terminating node %q inbound %q with security_mode %q", chainID, vn.Cfg.Name, FormatInboundScope(inb.Tag), SecurityModeNone)
	}
	if inb.Tag != "" && inb.BehindSNIMux {
		return fmt.Errorf("xray: chain %d cannot route L4 passthrough to terminating node %q inbound %q with behind_sni_mux enabled", chainID, vn.Cfg.Name, inb.Tag)
	}
	prevVN := nodesByID[hops[idx-1].NodeID]
	return validateL4ToXrayProxyProtocol(chainID, prevVN, vn, inb)
}

func validatePostTerminationTransitTags(chainID int64, h ChainHopConfig, vn CompiledNode, resolve CoreNodeParserResolver) error {
	if h.TransitFamily == TransitFamilyWG0 {
		if h.TransitInboundTag != "" {
			return fmt.Errorf("xray: chain %d hop %d cannot specify transit_inbound_tag when transit_family is %q", chainID, h.HopOrder, TransitFamilyWG0)
		}
		if h.FallbackTransitInboundTag != "" {
			return fmt.Errorf("xray: chain %d hop %d cannot specify fallback_transit_inbound_tag when transit_family is %q", chainID, h.HopOrder, TransitFamilyWG0)
		}
	}
	if !isParsedCore(vn.CoreType, resolve) {
		if h.TransitInboundTag != "" {
			return fmt.Errorf("xray: chain %d hop %d cannot select transit_inbound_tag %q on core_type %q", chainID, h.HopOrder, h.TransitInboundTag, vn.CoreType)
		}
		if h.FallbackTransitInboundTag != "" {
			return fmt.Errorf("xray: chain %d hop %d cannot select fallback_transit_inbound_tag %q on core_type %q", chainID, h.HopOrder, h.FallbackTransitInboundTag, vn.CoreType)
		}
	}
	return nil
}

func validateTransitUUID(chainID int64, hopOrder int, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed != raw || ContainsAnyControl(raw) {
		return fmt.Errorf("xray: chain %d hop %d missing valid transit_uuid", chainID, hopOrder)
	}
	return nil
}

func validatePostTerminationTransitHop(
	chainID int64,
	idx int,
	h *ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]CompiledNode,
	vn CompiledNode,
	td TransportDefaults,
	resolvedTransit map[int]ResolvedTransitInbound,
	resolvedFallback map[int]ResolvedTransitInbound,
	opts CompileOptions,
) error {
	if err := validateTransitUUID(chainID, h.HopOrder, h.TransitUUID); err != nil {
		return err
	}
	var prevHop *ChainHopConfig
	if idx > 0 {
		prevHop = &hops[idx-1]
	}
	prevNode, prevCoreType, err := resolvePrevTransitHopNode(chainID, prevHop, h, nodesByID)
	if err != nil {
		return err
	}
	if err := validatePostTerminationTransitTags(chainID, *h, vn, opts.ResolveNodeParser); err != nil {
		return err
	}
	if !isParsedCore(vn.CoreType, opts.ResolveNodeParser) {
		return validateStandardIPTransitFamily(chainID, *h, prevNode, vn.Cfg)
	}
	tin, err := resolveEffectiveNodeTransitInbound(prevCoreType, vn, h.TransitFamily, h.TransitInboundTag, td)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d references unknown transit_inbound_tag %q on node %q: %w", chainID, h.HopOrder, h.TransitInboundTag, vn.Cfg.Name, err)
	}
	if !tin.Enabled {
		return fmt.Errorf("xray: chain %d hop %d references disabled transit_inbound %q on node %q", chainID, h.HopOrder, tin.Tag, vn.Cfg.Name)
	}
	resolvedTransit[h.HopOrder] = tin
	if h.TransitInboundTag == "" && tin.Tag != "" {
		h.TransitInboundTag = tin.Tag
	}
	if err := validateCrossCoreSingleTransitInbound(chainID, idx, *h, hops, nodesByID, vn, tin, opts.RequireGatewayConfig); err != nil {
		return err
	}
	if err := validateChainTransitFamily(chainID, *h, prevNode, vn, tin); err != nil {
		return err
	}
	if h.FallbackTransitInboundTag == "" {
		return nil
	}
	fbTin, err := validateFallbackTransitHop(chainID, idx, h, hops, prevNode, nodesByID, vn, tin, td, opts.RequireGatewayConfig)
	if err != nil {
		return err
	}
	resolvedFallback[h.HopOrder] = fbTin
	return nil
}

func validateFallbackTransitHop(
	chainID int64,
	idx int,
	h *ChainHopConfig,
	hops []ChainHopConfig,
	prevNode *NodeConfig,
	nodesByID map[int64]CompiledNode,
	vn CompiledNode,
	primaryTin ResolvedTransitInbound,
	td TransportDefaults,
	requireSecrets bool,
) (ResolvedTransitInbound, error) {
	fbTin, err := ResolveNodeTransitInbound(vn, h.FallbackTransitInboundTag, td)
	if err != nil {
		return ResolvedTransitInbound{}, fmt.Errorf("xray: chain %d hop %d references unknown fallback_transit_inbound_tag %q on node %q: %w", chainID, h.HopOrder, h.FallbackTransitInboundTag, vn.Cfg.Name, err)
	}
	if !fbTin.Enabled {
		return ResolvedTransitInbound{}, fmt.Errorf("xray: chain %d hop %d references disabled fallback_transit_inbound_tag %q on node %q", chainID, h.HopOrder, fbTin.Tag, vn.Cfg.Name)
	}
	if fbTin.Tag == primaryTin.Tag {
		return ResolvedTransitInbound{}, fmt.Errorf("xray: chain %d hop %d fallback_transit_inbound_tag %q must differ from primary transit inbound", chainID, h.HopOrder, fbTin.Tag)
	}
	if err := validateCrossCoreSingleTransitInbound(chainID, idx, *h, hops, nodesByID, vn, fbTin, requireSecrets); err != nil {
		return ResolvedTransitInbound{}, err
	}
	fbHop := *h
	if IsPreferTransitFamily(fbHop.TransitFamily) {
		fbHop.TransitFamily = TransitFamilyIPv4
	}
	if err := validateChainTransitFamily(chainID, fbHop, prevNode, vn, fbTin); err != nil {
		return ResolvedTransitInbound{}, err
	}
	return fbTin, nil
}

func validateCrossCoreSingleTransitInbound(
	chainID int64,
	idx int,
	h ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]CompiledNode,
	vn CompiledNode,
	tin ResolvedTransitInbound,
	requireSecrets bool,
) error {
	if err := validateSingboxTransitReality(chainID, h, vn, tin, requireSecrets); err != nil {
		return err
	}
	if idx <= 0 || hops[idx-1].Kind != ChainHopKindNode {
		return nil
	}
	prevVN := nodesByID[hops[idx-1].NodeID]
	if h.TransitFamily == TransitFamilyWG0 {
		return nil
	}
	scope := "primary"
	if tin.Tag != "" {
		scope = fmt.Sprintf("transit_inbound %q", tin.Tag)
	}
	if prevVN.CoreType == CoreTypeXray && vn.CoreType == CoreTypeSingbox &&
		strings.EqualFold(strings.TrimSpace(tin.Protocol), ClientProtocolAnyTLS) {
		return fmt.Errorf(
			"xray: chain %d hop %d from xray node %q to singbox node %q (%s) does not support transit protocol %q (allowed only on singbox -> singbox edges)",
			chainID, h.HopOrder, prevVN.Cfg.Name, vn.Cfg.Name, scope, ClientProtocolAnyTLS,
		)
	}
	if prevVN.CoreType == CoreTypeSingbox && vn.CoreType == CoreTypeXray {
		if _, ok := CompatibleSingboxToXrayTransitInboundPriority(tin.Protocol, tin.Transport); !ok {
			detail := FirstNonEmpty(tin.Transport, tin.Protocol)
			return fmt.Errorf(
				"xray: chain %d hop %d from singbox node %q to xray node %q (%s) requires transit_transport vision, ws, or grpc (got %q) or %s",
				chainID, h.HopOrder, prevVN.Cfg.Name, vn.Cfg.Name, scope, detail, TransitFamilyWG0,
			)
		}
	}
	return nil
}

func validateSingboxTransitReality(chainID int64, h ChainHopConfig, vn CompiledNode, tin ResolvedTransitInbound, requireSecrets bool) error {
	if vn.CoreType != CoreTypeSingbox || h.TransitFamily == TransitFamilyWG0 {
		return nil
	}
	if tin.Tag != "" && tin.SecurityMode != SecurityModeReality {
		return nil
	}
	pseudo := vn.Cfg
	if tin.Tag != "" {
		pseudo.RealityMode = tin.RealityMode
		pseudo.RealitySNI = tin.RealitySNI
		pseudo.RealityDest = tin.RealityDest
		pseudo.CoverTLSPort = tin.CoverTLSPort
	}
	if requireSecrets {
		if err := ValidateServerRealityParams(pseudo); err != nil {
			return fmt.Errorf("xray: chain %d hop %d singbox transit node %q: %w", chainID, h.HopOrder, vn.Cfg.Name, err)
		}
		return nil
	}
	if err := ValidateSNI(pseudo.RealitySNI); err != nil {
		return fmt.Errorf("xray: chain %d hop %d singbox transit node %q: %w", chainID, h.HopOrder, vn.Cfg.Name, err)
	}
	if err := ValidateShortID(pseudo.RealityShortID); err != nil {
		return fmt.Errorf("xray: chain %d hop %d singbox transit node %q: %w", chainID, h.HopOrder, vn.Cfg.Name, err)
	}
	return nil
}

func validateHAProxyHopPlacement(chainID int64, idx, terminatingIdx int, hops []ChainHopConfig, vn CompiledNode) error {
	if idx == len(hops)-1 {
		return fmt.Errorf("xray: chain %d cannot use %s node %q as egress/last hop", chainID, vn.CoreType, vn.Cfg.Name)
	}
	if idx > terminatingIdx {
		return fmt.Errorf("xray: chain %d cannot place %s node %q after terminating hop %d", chainID, vn.CoreType, vn.Cfg.Name, terminatingIdx)
	}
	if idx+1 < len(hops) && hops[idx+1].Kind == ChainHopKindGateway {
		return fmt.Errorf("xray: chain %d cannot place gateway hop %d directly after %s hop %d", chainID, hops[idx+1].HopOrder, vn.CoreType, idx)
	}
	return nil
}

func validateL4ToXrayProxyProtocol(chainID int64, upstreamHA, termXray CompiledNode, inb ResolvedClientInbound) error {
	if inb.AcceptProxyProtocol == nil {
		return nil
	}
	if upstreamHA.Hints.HAProxy.SendProxyV2 && !*inb.AcceptProxyProtocol {
		return fmt.Errorf("xray: chain %d upstream haproxy %q has send_proxy_v2 enabled but terminating node %q inbound %q disables accept_proxy_protocol", chainID, upstreamHA.Cfg.Name, termXray.Cfg.Name, FormatInboundScope(inb.Tag))
	}
	ignoreLegacyMux := inb.Tag == "" && EffectiveNodeSNIMux(termXray)
	if !upstreamHA.Hints.HAProxy.SendProxyV2 && *inb.AcceptProxyProtocol && !ignoreLegacyMux {
		return fmt.Errorf("xray: chain %d terminating node %q inbound %q requires accept_proxy_protocol but upstream haproxy %q has send_proxy_v2 disabled", chainID, termXray.Cfg.Name, FormatInboundScope(inb.Tag), upstreamHA.Cfg.Name)
	}
	return nil
}

func validateChainEgressConfig(c ChainConfig, seenGateways map[int64]int, requireGatewayConfig bool) error {
	if c.EgressMode != ChainModeGateway {
		return nil
	}
	if c.GatewayID > 0 {
		if dupHop, dup := seenGateways[c.GatewayID]; dup {
			return fmt.Errorf("xray: chain %d egress gateway_id %d duplicates hop %d", c.ID, c.GatewayID, dupHop)
		}
	}
	if requireGatewayConfig || c.GatewayConfig != nil {
		if c.GatewayConfig == nil {
			return fmt.Errorf("xray: chain %d gateway config is required", c.ID)
		}
		if _, err := c.GatewayConfig.Validate(upstream.ValidateOptions{}); err != nil {
			return fmt.Errorf("xray: chain %d gateway config: %w", c.ID, err)
		}
		return nil
	}
	if c.GatewayID <= 0 {
		return fmt.Errorf("xray: chain %d in gateway mode requires gateway_id", c.ID)
	}
	return nil
}

func normalizeChainHopKind(kind string) (string, error) {
	switch kind {
	case "", ChainHopKindNode:
		return ChainHopKindNode, nil
	case ChainHopKindGateway:
		return ChainHopKindGateway, nil
	default:
		return "", fmt.Errorf("invalid hop kind %q", kind)
	}
}

func validateChainHopEntry(
	chainID int64,
	idx, totalHops int,
	h *ChainHopConfig,
	seenNodes map[int64]struct{},
	seenGateways map[int64]int,
	nodesByID map[int64]CompiledNode,
	requireGatewayOutbound bool,
) error {
	if h.HopOrder != idx {
		return fmt.Errorf("xray: chain %d hops must have contiguous hop_order 0..%d", chainID, totalHops-1)
	}
	kind, err := normalizeChainHopKind(h.Kind)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	h.Kind = kind

	if h.HopOrder == 0 && h.Kind != ChainHopKindNode {
		return fmt.Errorf("xray: chain %d hop 0 must be a managed node", chainID)
	}
	if h.Kind == ChainHopKindGateway {
		return validateChainGatewayHop(chainID, h, seenGateways, requireGatewayOutbound)
	}
	return validateChainNodeHop(chainID, h, seenNodes, nodesByID)
}

func validateChainGatewayHop(
	chainID int64,
	h *ChainHopConfig,
	seenGateways map[int64]int,
	requireGatewayOutbound bool,
) error {
	if h.GatewayID <= 0 {
		return fmt.Errorf("xray: chain %d hop %d gateway hop requires positive gateway_id", chainID, h.HopOrder)
	}
	if h.NodeID != 0 {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify node_id", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.TransitUUID) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify transit_uuid", chainID, h.HopOrder)
	}
	if err := rejectGatewayHopExtraFields(chainID, h); err != nil {
		return err
	}
	if prevHop, dup := seenGateways[h.GatewayID]; dup {
		return fmt.Errorf("xray: chain %d contains duplicate gateway_id %d (hops %d and %d)", chainID, h.GatewayID, prevHop, h.HopOrder)
	}
	seenGateways[h.GatewayID] = h.HopOrder

	if h.TransitFamily != "" && h.TransitFamily != TransitFamilyAuto {
		return fmt.Errorf("xray: chain %d hop %d gateway hop has invalid transit_family %q (must be %q)", chainID, h.HopOrder, h.TransitFamily, TransitFamilyAuto)
	}
	h.TransitFamily = TransitFamilyAuto

	if requireGatewayOutbound || h.GatewayConfig != nil {
		if h.GatewayConfig == nil {
			return fmt.Errorf("xray: chain %d hop %d gateway config is required", chainID, h.HopOrder)
		}
		if _, err := h.GatewayConfig.Validate(upstream.ValidateOptions{}); err != nil {
			return fmt.Errorf("xray: chain %d hop %d gateway config: %w", chainID, h.HopOrder, err)
		}
	}
	return nil
}

func validateChainNodeHop(
	chainID int64,
	h *ChainHopConfig,
	seenNodes map[int64]struct{},
	nodesByID map[int64]CompiledNode,
) error {
	vn, err := validateChainNodeHopTarget(chainID, h, seenNodes, nodesByID)
	if err != nil {
		return err
	}

	tf, err := normalizeChainTransitFamily(h.TransitFamily)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	h.TransitFamily = tf

	tag, tagErr := normalizeOptionalHopTransitInboundTag(h.TransitInboundTag)
	if tagErr != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, tagErr)
	}
	h.TransitInboundTag = tag

	fbTag, fbTagErr := normalizeOptionalHopTransitInboundTag(h.FallbackTransitInboundTag)
	if fbTagErr != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, fbTagErr)
	}
	h.FallbackTransitInboundTag = fbTag

	if err := applyNodeHopPoolAndProtocol(chainID, h); err != nil {
		return err
	}

	if h.HopOrder == 0 {
		return validateEntryNodeHop(chainID, h, vn)
	}
	if h.TransitUUID != "" && (strings.TrimSpace(h.TransitUUID) != h.TransitUUID || ContainsAnyControl(h.TransitUUID)) {
		return fmt.Errorf("xray: chain %d hop %d has invalid transit_uuid", chainID, h.HopOrder)
	}
	return nil
}

func validateChainNodeHopTarget(
	chainID int64,
	h *ChainHopConfig,
	seenNodes map[int64]struct{},
	nodesByID map[int64]CompiledNode,
) (CompiledNode, error) {
	if h.NodeID <= 0 {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d requires positive node_id", chainID, h.HopOrder)
	}
	if h.GatewayID != 0 {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d node hop must not specify gateway_id", chainID, h.HopOrder)
	}
	if h.GatewayConfig != nil {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d node hop must not specify gateway_config", chainID, h.HopOrder)
	}
	if _, dup := seenNodes[h.NodeID]; dup {
		return CompiledNode{}, fmt.Errorf("xray: chain %d contains duplicate node_id %d", chainID, h.NodeID)
	}
	seenNodes[h.NodeID] = struct{}{}

	vn, exists := nodesByID[h.NodeID]
	if !exists {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d references missing node_id %d", chainID, h.HopOrder, h.NodeID)
	}
	if !vn.Cfg.Enabled {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d references disabled node %q", chainID, h.HopOrder, vn.Cfg.Name)
	}
	if vn.CoreType == CoreTypeNone {
		return CompiledNode{}, fmt.Errorf("xray: chain %d hop %d references unconfigured node %q (core_type=%s)", chainID, h.HopOrder, vn.Cfg.Name, CoreTypeNone)
	}
	return vn, nil
}

func normalizeOptionalHopTransitInboundTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	return ValidateTransitInboundTag(trimmed)
}

func validateEntryNodeHop(chainID int64, h *ChainHopConfig, _ CompiledNode) error {
	if strings.TrimSpace(h.TransitUUID) != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify transit_uuid", chainID)
	}
	if h.TransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify transit_inbound_tag", chainID)
	}
	if h.FallbackTransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify fallback_transit_inbound_tag", chainID)
	}
	if h.PoolGroup != "" || h.PoolStrategy != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify pool_group or pool_strategy", chainID)
	}
	if h.TransitProtocol != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify transit_protocol", chainID)
	}
	return nil
}

func rejectGatewayHopExtraFields(chainID int64, h *ChainHopConfig) error {
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify transit_inbound_tag", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify fallback_transit_inbound_tag", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.PoolGroup) != "" || strings.TrimSpace(h.PoolStrategy) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify pool_group or pool_strategy", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.TransitProtocol) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify transit_protocol", chainID, h.HopOrder)
	}
	return nil
}

func applyNodeHopPoolAndProtocol(chainID int64, h *ChainHopConfig) error {
	pg, err := NormalizePoolGroup(h.PoolGroup)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	ps, err := NormalizePoolStrategy(h.PoolStrategy)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	if pg != "" && ps == "" {
		ps = PoolStrategyURLTest
	}
	if pg == "" && ps != "" {
		return fmt.Errorf("xray: chain %d hop %d pool_strategy requires pool_group", chainID, h.HopOrder)
	}
	tp, err := NormalizeHopTransitProtocol(h.TransitProtocol)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	h.PoolGroup = pg
	h.PoolStrategy = ps
	h.TransitProtocol = tp
	return nil
}

func validateChainPoolsAndProtocols(chainID int64, hops []ChainHopConfig, nodesByID map[int64]CompiledNode) error {
	if err := validateChainPoolGroups(chainID, hops, nodesByID); err != nil {
		return err
	}
	if err := validateChainAnyTLSHops(chainID, hops, nodesByID); err != nil {
		return err
	}
	return validateChainHysteria2Hops(chainID, hops, nodesByID)
}

func validateChainPoolGroups(chainID int64, hops []ChainHopConfig, nodesByID map[int64]CompiledNode) error {
	seenGroups := make(map[string]struct{})
	for i := 0; i < len(hops); {
		if hops[i].PoolGroup == "" {
			i++
			continue
		}
		end, err := validateSinglePoolGroup(chainID, hops, i, seenGroups, nodesByID)
		if err != nil {
			return err
		}
		i = end + 1
	}
	return nil
}

func validateSinglePoolGroup(chainID int64, hops []ChainHopConfig, start int, seenGroups map[string]struct{}, nodesByID map[int64]CompiledNode) (int, error) {
	g := hops[start].PoolGroup
	if _, dup := seenGroups[g]; dup {
		return 0, fmt.Errorf("xray: chain %d pool_group %q must consist of contiguous hops", chainID, g)
	}
	seenGroups[g] = struct{}{}
	end := HopPoolEndIdx(hops, start)
	if end-start+1 < 2 {
		return 0, fmt.Errorf("xray: chain %d pool_group %q must contain at least 2 contiguous node hops", chainID, g)
	}
	strategy := hops[start].PoolStrategy
	for k := start; k <= end; k++ {
		if hops[k].Kind != ChainHopKindNode {
			return 0, fmt.Errorf("xray: chain %d pool_group %q may contain only node hops", chainID, g)
		}
		if hops[k].PoolStrategy != strategy {
			return 0, fmt.Errorf("xray: chain %d pool_group %q hops must share pool_strategy", chainID, g)
		}
	}
	if start > 0 && hops[start-1].Kind == ChainHopKindNode && nodesByID[hops[start-1].NodeID].CoreType == CoreTypeHAProxy {
		return 0, fmt.Errorf("xray: chain %d pool_group %q is not supported immediately after haproxy node %q", chainID, g, nodesByID[hops[start-1].NodeID].Cfg.Name)
	}
	if strategy == PoolStrategyFailover && end-start+1 > 2 && start > 0 && hops[start-1].Kind == ChainHopKindNode {
		prevVN := nodesByID[hops[start-1].NodeID]
		if prevVN.CoreType == CoreTypeXray {
			return 0, fmt.Errorf("xray: chain %d failover pool %q supports at most 2 hops on xray node %q (got %d); use urltest for 3+ hops", chainID, g, prevVN.Cfg.Name, end-start+1)
		}
	}
	return end, nil
}

func validateChainAnyTLSHops(chainID int64, hops []ChainHopConfig, nodesByID map[int64]CompiledNode) error {
	for i := 1; i < len(hops); i++ {
		h := hops[i]
		if h.Kind != ChainHopKindNode || h.TransitProtocol != ClientProtocolAnyTLS {
			continue
		}
		targetVN := nodesByID[h.NodeID]
		if targetVN.CoreType != CoreTypeSingbox {
			return fmt.Errorf("xray: chain %d hop %d anytls transit requires singbox target node (got %q)", chainID, h.HopOrder, targetVN.CoreType)
		}
		prevIdx := i - 1
		if h.PoolGroup != "" {
			for prevIdx > 0 && hops[prevIdx].PoolGroup == h.PoolGroup {
				prevIdx--
			}
		}
		if hops[prevIdx].Kind == ChainHopKindNode {
			prevVN := nodesByID[hops[prevIdx].NodeID]
			if prevVN.CoreType == CoreTypeXray {
				return fmt.Errorf("xray: chain %d hop %d anytls transit is not supported from xray upstream node %q", chainID, h.HopOrder, prevVN.Cfg.Name)
			}
		}
	}
	return nil
}

func validateChainHysteria2Hops(chainID int64, hops []ChainHopConfig, nodesByID map[int64]CompiledNode) error {
	for i := 1; i < len(hops); i++ {
		h := hops[i]
		if h.Kind != ChainHopKindNode || h.TransitProtocol != ClientProtocolHysteria2 {
			continue
		}
		if err := validateSingleHysteria2Hop(chainID, hops, i, nodesByID); err != nil {
			return err
		}
	}
	return nil
}

func validateSingleHysteria2Hop(chainID int64, hops []ChainHopConfig, idx int, nodesByID map[int64]CompiledNode) error {
	h := hops[idx]
	if h.TransitFamily == TransitFamilyWG0 {
		return fmt.Errorf("xray: chain %d hop %d hysteria2 transit is incompatible with wg0 family", chainID, h.HopOrder)
	}
	targetVN := nodesByID[h.NodeID]
	if targetVN.CoreType != CoreTypeSingbox {
		return fmt.Errorf("xray: chain %d hop %d hysteria2 transit requires singbox target node (got %q)", chainID, h.HopOrder, targetVN.CoreType)
	}
	prevIdx := idx - 1
	if h.PoolGroup != "" {
		for prevIdx > 0 && hops[prevIdx].PoolGroup == h.PoolGroup {
			prevIdx--
		}
	}
	if hops[prevIdx].Kind != ChainHopKindNode {
		return fmt.Errorf("xray: chain %d hop %d hysteria2 transit requires a singbox upstream node hop", chainID, h.HopOrder)
	}
	prevVN := nodesByID[hops[prevIdx].NodeID]
	if prevVN.CoreType != CoreTypeSingbox {
		return fmt.Errorf("xray: chain %d hop %d hysteria2 transit requires singbox upstream node (got %q)", chainID, h.HopOrder, prevVN.CoreType)
	}
	return nil
}

func resolvePrevTransitHopNode(chainID int64, prevHop, h *ChainHopConfig, nodesByID map[int64]CompiledNode) (*NodeConfig, string, error) {
	if prevHop == nil {
		return nil, "", nil
	}
	if prevHop.Kind == ChainHopKindGateway && h.TransitFamily == TransitFamilyWG0 {
		return nil, "", fmt.Errorf("xray: chain %d hop %d cannot use wg0 transit immediately after a gateway hop", chainID, h.HopOrder)
	}
	if prevHop.Kind == ChainHopKindNode {
		prevVN := nodesByID[prevHop.NodeID]
		prevCfg := prevVN.Cfg
		return &prevCfg, prevVN.CoreType, nil
	}
	return nil, "", nil
}

func normalizeChainTransitFamily(family string) (string, error) {
	switch family {
	case "", TransitFamilyIPv4:
		return TransitFamilyIPv4, nil
	case TransitFamilyIPv6:
		return TransitFamilyIPv6, nil
	case TransitFamilyIPv6Prefer:
		return TransitFamilyIPv6Prefer, nil
	case TransitFamilyIPv4Prefer:
		return TransitFamilyIPv4Prefer, nil
	case TransitFamilyWG0:
		return TransitFamilyWG0, nil
	default:
		return "", fmt.Errorf("invalid transit_family %q", family)
	}
}

func validateStandardIPTransitFamily(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopNode NodeConfig) error {
	switch h.TransitFamily {
	case TransitFamilyWG0:
		if strings.TrimSpace(hopNode.WGIP) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires wg_ip on node %q for wg0 transit", chainID, h.HopOrder, hopNode.Name)
		}
	case TransitFamilyIPv4:
		if strings.TrimSpace(hopNode.PublicIPv4) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv4 on node %q for ipv4 transit", chainID, h.HopOrder, hopNode.Name)
		}
	case TransitFamilyIPv6:
		if strings.TrimSpace(hopNode.PublicIPv6) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on node %q for ipv6 transit", chainID, h.HopOrder, hopNode.Name)
		}
		if prevNode != nil && strings.TrimSpace(prevNode.PublicIPv6) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on preceding node %q for ipv6 transit", chainID, h.HopOrder, prevNode.Name)
		}
	case TransitFamilyIPv6Prefer, TransitFamilyIPv4Prefer:
		return validatePreferTransitAddresses(chainID, h, prevNode, hopNode)
	}
	return nil
}

func validateChainTransitFamily(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopVN CompiledNode, tin ResolvedTransitInbound) error {
	hopNode := hopVN.Cfg
	if h.TransitFamily == TransitFamilyWG0 {
		return validateStandardIPTransitFamily(chainID, h, prevNode, hopNode)
	}
	if prevNode != nil {
		if err := validateChainPublicTransitSNI(chainID, h.HopOrder, hopVN, tin); err != nil {
			return err
		}
	}
	if tin.SecurityMode == SecurityModeNone || tin.CDNHost != "" {
		return validateChainCDNOrNoneTransitFamily(chainID, h, prevNode, hopVN, tin)
	}
	return validateStandardIPTransitFamily(chainID, h, prevNode, hopNode)
}

func validateChainPublicTransitSNI(chainID int64, hopOrder int, hopVN CompiledNode, tin ResolvedTransitInbound) error {
	if tin.SecurityMode != SecurityModeTLS && tin.SecurityMode != SecurityModeNone {
		return nil
	}
	cdnDomain := ""
	if tin.CDNHost != "" && !tin.CDNHostIsIP {
		cdnDomain = tin.CDNHost
	}
	tlsSNI := FirstNonEmpty(tin.TLSSNI, strings.ToLower(strings.TrimSpace(hopVN.Cfg.PublicDomain)), cdnDomain)
	if tlsSNI == "" {
		return fmt.Errorf("xray: chain %d hop %d requires transit_sni or public_domain on node %q for %s transit", chainID, hopOrder, hopVN.Cfg.Name, tin.SecurityMode)
	}
	return nil
}

func validateChainCDNOrNoneTransitFamily(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopVN CompiledNode, tin ResolvedTransitInbound) error {
	hopNode := hopVN.Cfg
	dialHost := FirstNonEmpty(tin.CDNHost, strings.TrimSpace(hopNode.PublicDomain))
	if dialHost == "" {
		return fmt.Errorf("xray: chain %d hop %d requires transit_cdn_host or public_domain on node %q for transit_security_mode %q", chainID, h.HopOrder, hopNode.Name, SecurityModeNone)
	}
	if err := validateChainPrevNodeIPFamilies(chainID, h, prevNode); err != nil {
		return err
	}
	addr, parseErr := netip.ParseAddr(dialHost)
	if parseErr == nil {
		return validateChainCDNLiteralIPFamily(chainID, h, dialHost, hopNode.Name, addr.Unmap())
	}
	return nil
}

func validateChainCDNLiteralIPFamily(chainID int64, h ChainHopConfig, dialHost, nodeName string, addr netip.Addr) error {
	switch h.TransitFamily {
	case TransitFamilyIPv4:
		if !addr.Is4() {
			return fmt.Errorf("xray: chain %d hop %d transit_cdn_host %q on node %q is not IPv4 for ipv4 transit", chainID, h.HopOrder, dialHost, nodeName)
		}
	case TransitFamilyIPv6:
		if !addr.Is6() {
			return fmt.Errorf("xray: chain %d hop %d transit_cdn_host %q on node %q is not IPv6 for ipv6 transit", chainID, h.HopOrder, dialHost, nodeName)
		}
	case TransitFamilyIPv4Prefer, TransitFamilyIPv6Prefer:
		return fmt.Errorf("xray: chain %d hop %d transit_cdn_host %q on node %q is a single IP literal and cannot use %s", chainID, h.HopOrder, dialHost, nodeName, h.TransitFamily)
	}
	return nil
}

func validateChainPrevNodeIPFamilies(chainID int64, h ChainHopConfig, prevNode *NodeConfig) error {
	if prevNode == nil {
		return nil
	}
	switch h.TransitFamily {
	case TransitFamilyIPv6:
		if strings.TrimSpace(prevNode.PublicIPv6) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on preceding node %q for ipv6 transit", chainID, h.HopOrder, prevNode.Name)
		}
	case TransitFamilyIPv4Prefer, TransitFamilyIPv6Prefer:
		if strings.TrimSpace(prevNode.PublicIPv4) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv4 on preceding node %q for %s transit", chainID, h.HopOrder, prevNode.Name, h.TransitFamily)
		}
		if strings.TrimSpace(prevNode.PublicIPv6) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on preceding node %q for %s transit", chainID, h.HopOrder, prevNode.Name, h.TransitFamily)
		}
	}
	return nil
}

func validatePreferTransitAddresses(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopNode NodeConfig) error {
	if hopNode.PublicIPv4 == "" {
		return fmt.Errorf("xray: chain %d hop %d requires public_ipv4 on node %q for %s transit", chainID, h.HopOrder, hopNode.Name, h.TransitFamily)
	}
	if hopNode.PublicIPv6 == "" {
		return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on node %q for %s transit", chainID, h.HopOrder, hopNode.Name, h.TransitFamily)
	}
	if prevNode != nil {
		if strings.TrimSpace(prevNode.PublicIPv4) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv4 on preceding node %q for %s transit", chainID, h.HopOrder, prevNode.Name, h.TransitFamily)
		}
		if strings.TrimSpace(prevNode.PublicIPv6) == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv6 on preceding node %q for %s transit", chainID, h.HopOrder, prevNode.Name, h.TransitFamily)
		}
	}
	return nil
}

func collectActiveChainBindings(bindings []SubscriptionBinding, activeChainIDs map[int64]struct{}) (map[int64][]VLESSClient, error) {
	usersByChain := make(map[int64][]VLESSClient)
	seenEmailPerChain := make(map[int64]map[string]struct{})

	for _, b := range bindings {
		if !IsBindingActive(b) {
			continue
		}
		if _, ok := activeChainIDs[b.ChainID]; !ok {
			continue
		}
		email, uuid, err := validateActiveBindingFields(b)
		if err != nil {
			return nil, err
		}
		if seenEmailPerChain[b.ChainID] == nil {
			seenEmailPerChain[b.ChainID] = make(map[string]struct{})
		}
		if _, dup := seenEmailPerChain[b.ChainID][email]; dup {
			return nil, fmt.Errorf("xray: duplicate active binding for %q on chain %d", email, b.ChainID)
		}
		seenEmailPerChain[b.ChainID][email] = struct{}{}

		usersByChain[b.ChainID] = append(usersByChain[b.ChainID], VLESSClient{
			ID:    uuid,
			Email: FormatChainUserEmail(email, b.ChainID),
			Level: 0,
		})
	}

	for cid, list := range usersByChain {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Email != list[j].Email {
				return list[i].Email < list[j].Email
			}
			return list[i].ID < list[j].ID
		})
		usersByChain[cid] = list
	}
	return usersByChain, nil
}

func validateActiveBindingFields(b SubscriptionBinding) (string, string, error) {
	email := strings.TrimSpace(b.XrayEmail)
	uuid := strings.TrimSpace(b.ClientUUID)
	if email == "" || email != b.XrayEmail || ContainsAnyControl(email) {
		return "", "", fmt.Errorf("xray: active chain binding for chain %d requires valid xray_email", b.ChainID)
	}
	if uuid == "" || uuid != b.ClientUUID || ContainsAnyControl(uuid) {
		return "", "", fmt.Errorf("xray: active chain binding %q for chain %d requires valid client_uuid", email, b.ChainID)
	}
	lowerEmail := strings.ToLower(email)
	if strings.HasPrefix(lowerEmail, "egress-") ||
		strings.HasPrefix(lowerEmail, "transit-") ||
		strings.HasPrefix(lowerEmail, "chain-") {
		return "", "", fmt.Errorf("xray: binding email %q uses reserved prefix", email)
	}
	return email, uuid, nil
}

func IsBindingActive(b SubscriptionBinding) bool {
	if b.Status != "" {
		return b.Status == UserStatusActive
	}
	return b.Enabled
}

func ContainsAnyControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

type TransitEdge struct {
	Chain CompiledChain
	Hop   ChainHopConfig
}

func CollectTransitEdgesForNode(chains []CompiledChain, nodeID int64) []TransitEdge {
	var edges []TransitEdge
	for _, c := range chains {
		for _, h := range c.Hops {
			if h.HopOrder > c.TerminatingIdx && h.Kind == ChainHopKindNode && h.NodeID == nodeID {
				edges = append(edges, TransitEdge{Chain: c, Hop: h})
				break
			}
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Chain.Cfg.ID != edges[j].Chain.Cfg.ID {
			return edges[i].Chain.Cfg.ID < edges[j].Chain.Cfg.ID
		}
		return edges[i].Hop.HopOrder < edges[j].Hop.HopOrder
	})
	return edges
}

type ChainRouteTarget struct {
	OutboundTag string
	BalancerTag string
}

func (t ChainRouteTarget) SigValue() string {
	if t.BalancerTag != "" {
		return "bal:" + t.BalancerTag
	}
	return t.OutboundTag
}

func ClientChainTarget(c CompiledChain) ChainRouteTarget {
	return ChainHopTarget(c, c.TerminatingIdx)
}

func ChainHopTarget(c CompiledChain, curHopOrder int) ChainRouteTarget {
	if firstIdx, lastIdx, ok := NextHopPoolRange(c.Hops, curHopOrder); ok {
		if lastIdx > firstIdx || HopUsesBalancer(c.Hops[firstIdx]) {
			return ChainRouteTarget{BalancerTag: fmt.Sprintf("bal-c%d-h%d", c.Cfg.ID, c.Hops[firstIdx].HopOrder)}
		}
		return ChainRouteTarget{OutboundTag: fmt.Sprintf("hop-c%d-h%d", c.Cfg.ID, c.Hops[firstIdx].HopOrder)}
	}
	if c.Cfg.EgressMode == ChainModeDirect && curHopOrder < len(c.Hops)-1 {
		last := c.Hops[len(c.Hops)-1]
		return ChainRouteTarget{OutboundTag: fmt.Sprintf("gw-c%d-h%d", c.Cfg.ID, last.HopOrder)}
	}
	return ChainRouteTarget{OutboundTag: fmt.Sprintf("egress-c%d", c.Cfg.ID)}
}

func EffectiveNodeTransitPort(vn CompiledNode) (int, error) {
	if vn.Hints.Transit.Port > 0 {
		return vn.Hints.Transit.Port, nil
	}
	return EffectiveTransitPort(vn.Cfg)
}

func EffectiveTransitPort(node NodeConfig) (int, error) {
	p := node.TransitPort
	if p == 0 {
		p = DefaultTransitPort
	}
	if p < 1 || p > 65535 {
		return 0, fmt.Errorf("xray: node %q has invalid transit_port %d", node.Name, p)
	}
	return p, nil
}

func EffectiveDirectPort(node NodeConfig) (int, error) {
	p := node.DirectPort
	if p == 0 {
		p = DefaultDirectPort
	}
	if p < 1 || p > 65535 {
		return 0, fmt.Errorf("xray: node %q has invalid direct_port %d", node.Name, p)
	}
	return p, nil
}

// isSNIMuxClientPort reports whether direct client entry portKey on node routes
// through the local sni_mux backend (direct_port with acceptProxyProtocol: true).
// Both entry_port == 0 (auto) and entry_port == 443 (DefaultPublicPort) map to
// sni_mux when behind_sni_mux / exit_sni_mux is enabled.
func IsSNIMuxClientPort(node NodeConfig, portKey int) bool {
	return node.ExitSNIMux && (portKey == 0 || portKey == DefaultPublicPort)
}

func ValidateSNIMuxEntryPort(chainID int64, entryPort int, entryNode NodeConfig) error {
	if !entryNode.ExitSNIMux || entryPort == 0 || entryPort == DefaultPublicPort {
		return nil
	}
	directPort, err := EffectiveDirectPort(entryNode)
	if err != nil {
		return err
	}
	if entryPort == directPort {
		return fmt.Errorf(
			"xray: chain %d entry_port %d collides with direct_port (%d) reserved for behind_sni_mux on node %q (use entry_port 0 or %d for sni_mux, or choose another dedicated port)",
			chainID, entryPort, directPort, entryNode.Name, DefaultPublicPort,
		)
	}
	return nil
}

type InboundListenerSpec struct {
	Tag     string
	Listen  string
	Port    int
	Sockopt *SockoptSettings
}

func resolveClientPortListeners(vn CompiledNode, portKey int) ([]InboundListenerSpec, int, error) {
	portKey = normalizeDirectClientPortKey(portKey)
	if vn.SecurityMode == SecurityModeNone {
		return resolveLoopbackNoneClientListeners(vn, portKey)
	}
	if EffectiveNodeSNIMux(vn) && (portKey == 0 || portKey == DefaultPublicPort) {
		p, err := EffectiveNodeDirectPort(vn)
		if err != nil {
			return nil, 0, err
		}
		var specs []InboundListenerSpec
		if vn.HasV4 {
			specs = append(specs, InboundListenerSpec{
				Tag:     "client-v4",
				Listen:  "127.0.0.1",
				Port:    p,
				Sockopt: &SockoptSettings{AcceptProxyProtocol: true},
			})
		}
		if vn.HasV6 {
			specs = append(specs, InboundListenerSpec{
				Tag:     "client-v6",
				Listen:  "::1",
				Port:    p,
				Sockopt: &SockoptSettings{V6Only: true, AcceptProxyProtocol: true},
			})
		}
		return specs, p, nil
	}

	port := portKey
	baseTag := fmt.Sprintf("client-p%d", portKey)
	if portKey == 0 {
		port = DefaultPublicPort
		baseTag = "client"
	}

	var specs []InboundListenerSpec
	switch {
	case vn.HasV4 && vn.HasV6:
		specs = append(specs, InboundListenerSpec{
			Tag:     baseTag,
			Listen:  "::",
			Port:    port,
			Sockopt: nil,
		})
	case vn.HasV4:
		specs = append(specs, InboundListenerSpec{
			Tag:     baseTag + "-v4",
			Listen:  "0.0.0.0",
			Port:    port,
			Sockopt: nil,
		})
	case vn.HasV6:
		specs = append(specs, InboundListenerSpec{
			Tag:     baseTag + "-v6",
			Listen:  "::",
			Port:    port,
			Sockopt: &SockoptSettings{V6Only: true},
		})
	}
	return specs, port, nil
}

func MergePortClients(chainsOnPort []CompiledChain, usersByChain map[int64][]VLESSClient, flow, nodeName string, portKey int) ([]VLESSClient, error) {
	seenUUIDs := make(map[string]int64)
	var clients []VLESSClient
	for _, c := range chainsOnPort {
		for _, u := range usersByChain[c.Cfg.ID] {
			if prevChainID, dup := seenUUIDs[u.ID]; dup {
				return nil, fmt.Errorf("xray: duplicate client_uuid on node %q port %d between chains %d and %d", nodeName, portKey, prevChainID, c.Cfg.ID)
			}
			seenUUIDs[u.ID] = c.Cfg.ID
			u.Flow = flow
			clients = append(clients, u)
		}
	}
	sort.Slice(clients, func(i, j int) bool {
		if clients[i].Email != clients[j].Email {
			return clients[i].Email < clients[j].Email
		}
		return clients[i].ID < clients[j].ID
	})
	return clients, nil
}

func BuildGraphInboundUsers(state ClusterState, nodeName string) ([]InboundUserList, error) {
	return BuildGraphInboundUsersWithOptions(state, nodeName, CompileOptions{})
}

func BuildGraphInboundUsersWithOptions(state ClusterState, nodeName string, opts CompileOptions) ([]InboundUserList, error) {
	if _, err := FindNode(state.Nodes, nodeName); err != nil {
		return nil, err
	}
	compiled, err := CompileClusterWithOptions(state, opts)
	if err != nil {
		return nil, err
	}
	return compiled.BuildNodeInboundUsers(nodeName)
}

// BuildNodeInboundUsers computes per-inbound user lists for an Xray node from an already-compiled
// cluster snapshot without recompiling.
func (cc *CompiledCluster) BuildNodeInboundUsers(nodeName string) ([]InboundUserList, error) {
	vn, ok := cc.NodeByName(nodeName)
	if !ok {
		return nil, fmt.Errorf("xray: node %q not found", nodeName)
	}
	if vn.CoreType != CoreTypeXray {
		return nil, fmt.Errorf("xray: node %q uses core_type %q (not xray)", vn.Cfg.Name, vn.CoreType)
	}
	if err := ValidateNodeXHTTPDownload(vn, cc.NodesByID, cc.Defaults); err != nil {
		return nil, err
	}
	groups, err := cc.NodeClientGroups(vn.Cfg.ID)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return []InboundUserList{}, nil
	}

	var out []InboundUserList
	for _, g := range groups {
		flow := ClientFlowForTransport(g.Inbound.Transport)
		clients, err := MergePortClients(g.Chains, cc.UsersByChain, flow, vn.Cfg.Name, g.ListenPort)
		if err != nil {
			return nil, err
		}
		iu := make([]InboundUser, len(clients))
		for i, c := range clients {
			iu[i] = InboundUser{UUID: c.ID, Email: c.Email, Flow: c.Flow}
		}
		for _, spec := range g.Specs {
			out = append(out, InboundUserList{Tag: spec.Tag, Users: iu})
		}
	}
	return out, nil
}

func NodeHasFreedomEgress(nodeID int64, chains []CompiledChain) bool {
	for _, c := range chains {
		if c.Cfg.EgressMode != ChainModeDirect || len(c.Hops) == 0 {
			continue
		}
		last := c.Hops[len(c.Hops)-1]
		if last.Kind == ChainHopKindNode && last.NodeID == nodeID {
			return true
		}
	}
	return false
}

func ResolveNodeDomainStrategy(vn CompiledNode, hasFreedomEgress bool) string {
	switch vn.DomainStrategy {
	case "", DomainStrategyAuto:
		if hasFreedomEgress {
			return DomainStrategyIPOnDemand
		}
		return DomainStrategyAsIs
	default:
		return vn.DomainStrategy
	}
}

func ResolveNodeToggle(mode string, autoDefault bool) bool {
	switch mode {
	case SniffingModeOn, SniffingModeTrue:
		return true
	case SniffingModeOff, SniffingModeFalse:
		return false
	default:
		return autoDefault
	}
}

func ResolveTransitXMux(vn CompiledNode, td TransportDefaults) *XHTTPXMuxSettings {
	xm := vn.TransitXMux
	if xm == nil {
		xm = td.TransitXMux
	}
	if xm != nil {
		if IsEmptyXHTTPXMux(xm) {
			return nil
		}
		return CloneXHTTPXMux(xm)
	}
	return &XHTTPXMuxSettings{HKeepAlivePeriod: DefaultTransitHKeepAlivePeriod}
}

func ResolveTransitKeepAlive(vn CompiledNode, td TransportDefaults) int {
	if vn.TransitKeepAlive != nil {
		return *vn.TransitKeepAlive
	}
	if td.TransitKeepAlive != nil {
		return *td.TransitKeepAlive
	}
	return DefaultTransitTCPKeepAliveInterval
}

func TransitFamilyTagSuffix(concreteFamily string) string {
	if concreteFamily == TransitFamilyIPv6 {
		return "v6"
	}
	return "v4"
}

type TransitDialEndpoint struct {
	Address        string
	Port           int
	SecurityMode   string
	DomainStrategy string
	TLSSNI         string
	TLSALPN        []string
}

func ResolvePublicTransitDialEndpoint(nextVN CompiledNode, tin ResolvedTransitInbound, concreteFamily string) (TransitDialEndpoint, error) {
	secMode := FirstNonEmpty(tin.SecurityMode, SecurityModeReality)
	port := tin.Port
	if tin.CDNPort > 0 {
		port = tin.CDNPort
	} else if secMode == SecurityModeNone {
		port = DefaultPublicPort
	}

	addr, err := resolvePublicTransitDialAddr(nextVN, tin, secMode, concreteFamily)
	if err != nil {
		return TransitDialEndpoint{}, err
	}
	ep := TransitDialEndpoint{
		Address:        addr,
		Port:           port,
		SecurityMode:   secMode,
		DomainStrategy: DomainStrategyForDialAddr(addr, concreteFamily),
	}
	if err := populateTransitDialSecurity(&ep, nextVN, tin); err != nil {
		return TransitDialEndpoint{}, err
	}
	return ep, nil
}

func resolvePublicTransitDialAddr(nextVN CompiledNode, tin ResolvedTransitInbound, secMode, concreteFamily string) (string, error) {
	if tin.CDNHost != "" {
		return tin.CDNHost, nil
	}
	if secMode == SecurityModeNone {
		addr := strings.TrimSpace(nextVN.Cfg.PublicDomain)
		if addr == "" {
			return "", fmt.Errorf("xray: next hop node %q with transit_security_mode %q requires transit_cdn_host or public_domain", nextVN.Cfg.Name, secMode)
		}
		return addr, nil
	}
	if concreteFamily == TransitFamilyIPv6 {
		return nextVN.Cfg.PublicIPv6, nil
	}
	return nextVN.Cfg.PublicIPv4, nil
}

func DomainStrategyForDialAddr(addr, concreteFamily string) string {
	if _, err := netip.ParseAddr(addr); err == nil {
		return ""
	}
	if concreteFamily == TransitFamilyIPv4 {
		return "UseIPv4"
	}
	if concreteFamily == TransitFamilyIPv6 {
		return "UseIPv6"
	}
	return ""
}

func populateTransitDialSecurity(ep *TransitDialEndpoint, nextVN CompiledNode, tin ResolvedTransitInbound) error {
	nextNode := nextVN.Cfg
	if ep.SecurityMode == SecurityModeTLS || ep.SecurityMode == SecurityModeNone {
		cdnDomain := ""
		if tin.CDNHost != "" && !tin.CDNHostIsIP {
			cdnDomain = tin.CDNHost
		}
		tlsSNI := FirstNonEmpty(tin.TLSSNI, strings.ToLower(strings.TrimSpace(nextNode.PublicDomain)), cdnDomain)
		if tlsSNI == "" {
			return fmt.Errorf("xray: next hop node %q tls transit requires transit_sni or public_domain", nextNode.Name)
		}
		ep.TLSSNI = tlsSNI
		ep.TLSALPN = append([]string(nil), tin.TLSALPN...)
		return nil
	}
	if err := ValidateSNI(tin.RealitySNI); err != nil {
		return fmt.Errorf("xray: next hop node %q: %w", nextNode.Name, err)
	}
	if strings.TrimSpace(nextNode.RealityPublicKey) == "" {
		return fmt.Errorf("xray: next hop node %q missing reality_public_key", nextNode.Name)
	}
	shortID := FirstTransitShortID(tin.ShortIDs, nextNode.RealityShortID)
	if err := ValidateShortID(shortID); err != nil {
		return fmt.Errorf("xray: next hop node %q: %w", nextNode.Name, err)
	}
	return nil
}

func InspectTransitFamilies(edges []TransitEdge) (needV4, needV6, needWG0 bool) {
	for _, e := range edges {
		switch e.Hop.TransitFamily {
		case TransitFamilyIPv4:
			needV4 = true
		case TransitFamilyIPv6:
			needV6 = true
		case TransitFamilyIPv6Prefer, TransitFamilyIPv4Prefer:
			needV4 = true
			needV6 = true
		case TransitFamilyWG0:
			needWG0 = true
		}
	}
	return needV4, needV6, needWG0
}

type TransitListenerSpec struct {
	Tag     string
	Listen  string
	Port    int
	Sockopt *SockoptSettings
	IsWG0   bool
}

func ResolveTransitListenersWithPrefix(
	node NodeConfig,
	transitPort int,
	needV4, needV6, needWG0 bool,
	transitSecurityMode, transitNoneListenAddr, tagPrefix string,
) ([]TransitListenerSpec, error) {
	if tagPrefix == "" {
		tagPrefix = "transit"
	}
	if transitSecurityMode == SecurityModeNone {
		return resolveNoneTransitListenersWithPrefix(node, transitPort, needV4 || needV6, needWG0, transitNoneListenAddr, tagPrefix)
	}
	if !needWG0 {
		specs := resolvePublicOnlyTransitListenersWithPrefix(transitPort, needV4, needV6, tagPrefix)
		if err := ValidateTransitListenersNoCollision(node.Name, specs); err != nil {
			return nil, err
		}
		return specs, nil
	}

	wgAddr, err := netip.ParseAddr(strings.TrimSpace(node.WGIP))
	if err != nil || !wgAddr.IsValid() {
		return nil, fmt.Errorf("xray: node %q requires valid wg_ip for wg0 transit", node.Name)
	}
	wgAddr = wgAddr.Unmap()

	specs, err := resolveMixedTransitListenersWithPrefix(node, transitPort, needV4, needV6, wgAddr, tagPrefix)
	if err != nil {
		return nil, err
	}
	if err := ValidateTransitListenersNoCollision(node.Name, specs); err != nil {
		return nil, err
	}
	return specs, nil
}

func resolveNoneTransitListenersWithPrefix(
	node NodeConfig,
	transitPort int,
	needPublic, needWG0 bool,
	transitNoneListenAddr, tagPrefix string,
) ([]TransitListenerSpec, error) {
	var specs []TransitListenerSpec
	if needPublic {
		listen := FirstNonEmpty(strings.TrimSpace(transitNoneListenAddr), DefaultNoneListenAddr)
		var sockopt *SockoptSettings
		if listen == "::1" {
			sockopt = &SockoptSettings{V6Only: true}
		}
		specs = append(specs, TransitListenerSpec{
			Tag:     tagPrefix,
			Listen:  listen,
			Port:    transitPort,
			Sockopt: sockopt,
		})
	}
	if needWG0 {
		wgAddr, err := netip.ParseAddr(strings.TrimSpace(node.WGIP))
		if err != nil || !wgAddr.IsValid() {
			return nil, fmt.Errorf("xray: node %q requires valid wg_ip for wg0 transit", node.Name)
		}
		var wgSockopt *SockoptSettings
		if wgAddr.Unmap().Is6() {
			wgSockopt = &SockoptSettings{V6Only: true}
		}
		specs = append(specs, TransitListenerSpec{
			Tag:     tagPrefix + "-wg",
			Listen:  strings.TrimSpace(node.WGIP),
			Port:    transitPort,
			Sockopt: wgSockopt,
			IsWG0:   true,
		})
	}
	if err := ValidateTransitListenersNoCollision(node.Name, specs); err != nil {
		return nil, err
	}
	return specs, nil
}

func resolvePublicOnlyTransitListenersWithPrefix(transitPort int, needV4, needV6 bool, tagPrefix string) []TransitListenerSpec {
	switch {
	case needV4 && needV6:
		return []TransitListenerSpec{{Tag: tagPrefix, Listen: "::", Port: transitPort}}
	case needV4:
		return []TransitListenerSpec{{Tag: tagPrefix + "-v4", Listen: "0.0.0.0", Port: transitPort}}
	case needV6:
		return []TransitListenerSpec{{Tag: tagPrefix + "-v6", Listen: "::", Port: transitPort, Sockopt: &SockoptSettings{V6Only: true}}}
	default:
		return nil
	}
}

func resolveMixedTransitListenersWithPrefix(node NodeConfig, transitPort int, needV4, needV6 bool, wgAddr netip.Addr, tagPrefix string) ([]TransitListenerSpec, error) {
	var specs []TransitListenerSpec
	if needV4 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(node.PublicIPv4)
			if v4Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 transit on port %d", node.Name, transitPort)
			}
		}
		specs = append(specs, TransitListenerSpec{Tag: tagPrefix + "-v4", Listen: v4Listen, Port: transitPort})
	}
	if needV6 {
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(node.PublicIPv6)
			if v6Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 transit on port %d", node.Name, transitPort)
			}
		}
		specs = append(specs, TransitListenerSpec{
			Tag:     tagPrefix + "-v6",
			Listen:  v6Listen,
			Port:    transitPort,
			Sockopt: &SockoptSettings{V6Only: true},
		})
	}
	var wgSockopt *SockoptSettings
	if wgAddr.Is6() {
		wgSockopt = &SockoptSettings{V6Only: true}
	}
	specs = append(specs, TransitListenerSpec{
		Tag:     tagPrefix + "-wg",
		Listen:  strings.TrimSpace(node.WGIP),
		Port:    transitPort,
		Sockopt: wgSockopt,
		IsWG0:   true,
	})
	return specs, nil
}

type PortBindState struct {
	Scope           string
	wildcardV4Tag   string
	wildcardV6Tag   string
	firstSpecV4Tag  string
	firstSpecV4Addr netip.Addr
	firstSpecV6Tag  string
	firstSpecV6Addr netip.Addr
	specificV4      map[netip.Addr]string
	specificV6      map[netip.Addr]string
}

func (s *PortBindState) PortLabel() string {
	if s.Scope != "" {
		return s.Scope + " port"
	}
	return "listener port"
}

func (s *PortBindState) BindV4Wildcard(nodeName string, port int, tag string) error {
	if s.wildcardV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 wildcard collision between %s and %s", nodeName, s.PortLabel(), port, s.wildcardV4Tag, tag)
	}
	if s.firstSpecV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 collision between %s (%s) and wildcard %s", nodeName, s.PortLabel(), port, s.firstSpecV4Tag, s.firstSpecV4Addr, tag)
	}
	s.wildcardV4Tag = tag
	return nil
}

func (s *PortBindState) BindV4Specific(nodeName string, port int, addr netip.Addr, tag string) error {
	if s.wildcardV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 collision between wildcard %s and %s (%s)", nodeName, s.PortLabel(), port, s.wildcardV4Tag, tag, addr)
	}
	if existingTag, dup := s.specificV4[addr]; dup {
		return fmt.Errorf("xray: node %q %s %d duplicate IPv4 listen address %s between %s and %s", nodeName, s.PortLabel(), port, addr, existingTag, tag)
	}
	if s.specificV4 == nil {
		s.specificV4 = make(map[netip.Addr]string)
	}
	if s.firstSpecV4Tag == "" {
		s.firstSpecV4Tag = tag
		s.firstSpecV4Addr = addr
	}
	s.specificV4[addr] = tag
	return nil
}

func (s *PortBindState) BindV6Wildcard(nodeName string, port int, tag string) error {
	if s.wildcardV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 wildcard collision between %s and %s", nodeName, s.PortLabel(), port, s.wildcardV6Tag, tag)
	}
	if s.firstSpecV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 collision between %s (%s) and wildcard %s", nodeName, s.PortLabel(), port, s.firstSpecV6Tag, s.firstSpecV6Addr, tag)
	}
	s.wildcardV6Tag = tag
	return nil
}

func (s *PortBindState) BindV6Specific(nodeName string, port int, addr netip.Addr, tag string) error {
	if s.wildcardV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 collision between wildcard %s and %s (%s)", nodeName, s.PortLabel(), port, s.wildcardV6Tag, tag, addr)
	}
	if existingTag, dup := s.specificV6[addr]; dup {
		return fmt.Errorf("xray: node %q %s %d duplicate IPv6 listen address %s between %s and %s", nodeName, s.PortLabel(), port, addr, existingTag, tag)
	}
	if s.specificV6 == nil {
		s.specificV6 = make(map[netip.Addr]string)
	}
	if s.firstSpecV6Tag == "" {
		s.firstSpecV6Tag = tag
		s.firstSpecV6Addr = addr
	}
	s.specificV6[addr] = tag
	return nil
}

func ValidateTransitListenersNoCollision(nodeName string, specs []TransitListenerSpec) error {
	byPort := make(map[int]*PortBindState)
	for _, spec := range specs {
		addr, err := netip.ParseAddr(strings.TrimSpace(spec.Listen))
		if err != nil || !addr.IsValid() {
			return fmt.Errorf("xray: node %q transit listener %s has invalid listen address %q", nodeName, spec.Tag, spec.Listen)
		}
		addr = addr.Unmap()
		state := byPort[spec.Port]
		if state == nil {
			state = &PortBindState{Scope: "transit"}
			byPort[spec.Port] = state
		}
		if err := RecordPortBind(state, nodeName, spec, addr); err != nil {
			return err
		}
	}
	return nil
}

func RecordPortBind(state *PortBindState, nodeName string, spec TransitListenerSpec, addr netip.Addr) error {
	v6Only := spec.Sockopt != nil && spec.Sockopt.V6Only
	if addr.Is4() {
		if addr.IsUnspecified() {
			return state.BindV4Wildcard(nodeName, spec.Port, spec.Tag)
		}
		return state.BindV4Specific(nodeName, spec.Port, addr, spec.Tag)
	}
	if addr.IsUnspecified() {
		if !v6Only {
			if err := state.BindV4Wildcard(nodeName, spec.Port, spec.Tag); err != nil {
				return err
			}
		}
		return state.BindV6Wildcard(nodeName, spec.Port, spec.Tag)
	}
	return state.BindV6Specific(nodeName, spec.Port, addr, spec.Tag)
}

func IsSingboxTransitEdge(edge TransitEdge, nodesByID map[int64]CompiledNode) bool {
	idx := edge.Hop.HopOrder - 1
	if idx < 0 || idx >= len(edge.Chain.Hops) {
		return false
	}
	prev := edge.Chain.Hops[idx]
	if prev.Kind != ChainHopKindNode {
		return false
	}
	return nodesByID[prev.NodeID].CoreType == CoreTypeSingbox
}
