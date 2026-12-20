package core

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/xray"
)

// ResolvedHop describes a validated hop in a chain paired with its resolved node context and driver.
type ResolvedHop struct {
	Hop                            xray.ChainHopConfig
	Node                           *NodeContext
	Driver                         CoreDriver
	Capabilities                   CoreCapabilities
	ResolvedTransitInbound         *TransitInboundDescriptor
	ResolvedFallbackTransitInbound *TransitInboundDescriptor
}

// ResolvedChain holds a validated enabled non-blackhole chain with its terminating hop resolved.
type ResolvedChain struct {
	Chain             xray.ChainConfig
	Hops              []ResolvedHop
	EntryHopIdx       int
	TerminatingHopIdx int
	TerminatingNode   NodeContext
	ResolvedInbound   *ClientInboundDescriptor
}

// HAProxyEdge represents one L4 forwarding rule from an HAProxy node to its immediate downstream hop.
type HAProxyEdge struct {
	ChainID               int64
	ChainName             string
	EntryPort             int
	TransitFamily         string
	TargetAddr            string
	BackupTargetAddr      string
	TargetPort            int
	DownstreamSNI         string
	DownstreamAcceptProxy bool
	UpstreamSendsProxyV2  bool
	NextHopNodeID         int64
	NextHopName           string
	NextHopCoreType       string
	TerminatingNodeID     int64
	TerminatingNodeName   string
}

// ChainGraph contains the validated L4-aware topology across all enabled chains and nodes.
type ChainGraph struct {
	Chains               []ResolvedChain
	NodesByID            map[int64]NodeContext
	HAProxyEdgesByNodeID map[int64][]HAProxyEdge
}

// TopologicalNodeOrder returns nodes in reverse topological order (downstream before upstream),
// spanning both L4 passthrough (haproxy) and Xray hops as well as intermediate gateways.
func TopologicalNodeOrder(nodes []xray.NodeConfig, chains []xray.ChainConfig) []xray.NodeConfig {
	return xray.TopologicalNodeOrder(nodes, chains)
}

// ResolveChainGraph validates and compiles cluster nodes and chains using reg to resolve
// CoreDriver capabilities (e.g. SupportsClientTermination, SupportsL4Passthrough).
func ResolveChainGraph(reg *Registry, state xray.ClusterState) (*ChainGraph, error) {
	if reg == nil {
		reg = DefaultRegistry()
	}

	nodesByID, driversByNodeID, err := indexGraphNodes(reg, state.Nodes)
	if err != nil {
		return nil, err
	}

	resolvedChains, err := resolveGraphChains(state.Chains, nodesByID, driversByNodeID)
	if err != nil {
		return nil, err
	}

	edgesByNode := buildHAProxyEdges(resolvedChains)
	if err := validateHAProxyEdgesConsistency(nodesByID, edgesByNode); err != nil {
		return nil, err
	}
	if err := validateSharedNamedInboundCoexistence(resolvedChains, edgesByNode); err != nil {
		return nil, err
	}

	return &ChainGraph{
		Chains:               resolvedChains,
		NodesByID:            nodesByID,
		HAProxyEdgesByNodeID: edgesByNode,
	}, nil
}

func validateHAProxyEdgesConsistency(nodesByID map[int64]NodeContext, edgesByNode map[int64][]HAProxyEdge) error {
	for nodeID, edges := range edgesByNode {
		nc := nodesByID[nodeID]
		if nc.EffectiveConfigMode() == ConfigModeRaw {
			continue
		}
		haCfg, err := parseHAProxyCoreConfig(nc.EffectiveCoreConfigJSON())
		if err != nil {
			return err
		}
		byPort, ports := groupHAProxyEdgesByPort(edges)
		for _, port := range ports {
			if err := validateHAProxyNodePortEdges(nc.Node.Name, port, haCfg, byPort[port]); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateHAProxyNodePortEdges(nodeName string, port int, haCfg HAProxyCoreConfig, edgesOnPort []HAProxyEdge) error {
	if _, err := checkConsistentUpstreamProxy(nodeName, port, edgesOnPort); err != nil {
		return err
	}
	sniMode := haCfg.EffectiveSNIRoutingMode()
	if len(edgesOnPort) > 1 && sniMode == SNIRoutingOff {
		return fmt.Errorf("core: haproxy node %q port %d has %d chains with sni_routing_mode=off", nodeName, port, len(edgesOnPort))
	}
	if sniMode == SNIRoutingAlways || (sniMode == SNIRoutingAuto && len(edgesOnPort) > 1) {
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

func checkUniqueEdgeSNIs(nodeName string, port int, edgesOnPort []HAProxyEdge) error {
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

func indexGraphNodes(reg *Registry, nodes []xray.NodeConfig) (map[int64]NodeContext, map[int64]CoreDriver, error) {
	nodesByID := make(map[int64]NodeContext, len(nodes))
	driversByID := make(map[int64]CoreDriver, len(nodes))
	for _, raw := range nodes {
		if raw.ID <= 0 {
			return nil, nil, fmt.Errorf("core: node %q has invalid id %d", raw.Name, raw.ID)
		}
		if _, dup := nodesByID[raw.ID]; dup {
			return nil, nil, fmt.Errorf("core: duplicate node id %d", raw.ID)
		}
		nc := NodeContextFromNode(raw)
		if nc.EffectiveCoreType() == CoreTypeNone {
			nodesByID[raw.ID] = nc
			continue
		}
		drv, err := reg.Resolve(nc.EffectiveCoreType())
		if err != nil {
			return nil, nil, fmt.Errorf("core: node %q: %w", raw.Name, err)
		}
		if raw.Enabled {
			if err := drv.ValidateNode(nc); err != nil {
				return nil, nil, err
			}
		}
		nodesByID[raw.ID] = nc
		driversByID[raw.ID] = drv
	}
	return nodesByID, driversByID, nil
}

func resolveGraphChains(
	rawChains []xray.ChainConfig,
	nodesByID map[int64]NodeContext,
	driversByID map[int64]CoreDriver,
) ([]ResolvedChain, error) {
	seenIDs := make(map[int64]struct{}, len(rawChains))
	out := make([]ResolvedChain, 0, len(rawChains))

	for _, c := range rawChains {
		if c.ID <= 0 {
			return nil, fmt.Errorf("core: chain %q has invalid id %d", c.Name, c.ID)
		}
		if _, dup := seenIDs[c.ID]; dup {
			return nil, fmt.Errorf("core: duplicate chain id %d", c.ID)
		}
		seenIDs[c.ID] = struct{}{}

		if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole {
			continue
		}
		if c.EgressMode != xray.ChainModeDirect && c.EgressMode != xray.ChainModeGateway {
			return nil, fmt.Errorf("core: chain %d has invalid egress_mode %q", c.ID, c.EgressMode)
		}
		rc, err := resolveSingleGraphChain(c, nodesByID, driversByID)
		if err != nil {
			return nil, err
		}
		out = append(out, rc)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Chain.ID < out[j].Chain.ID
	})
	return out, nil
}

func resolveSingleGraphChain(
	c xray.ChainConfig,
	nodesByID map[int64]NodeContext,
	driversByID map[int64]CoreDriver,
) (ResolvedChain, error) {
	if c.EntryPort < 0 || c.EntryPort > 65535 {
		return ResolvedChain{}, fmt.Errorf("core: chain %d has invalid entry_port %d", c.ID, c.EntryPort)
	}
	if len(c.Hops) < 1 || len(c.Hops) > xray.MaxChainHops {
		return ResolvedChain{}, fmt.Errorf("core: chain %d must have 1..%d hops (got %d)", c.ID, xray.MaxChainHops, len(c.Hops))
	}

	hops := make([]xray.ChainHopConfig, len(c.Hops))
	copy(hops, c.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})

	resolvedHops, termIdx, err := buildResolvedHops(c.ID, hops, nodesByID, driversByID)
	if err != nil {
		return ResolvedChain{}, err
	}
	resolvedInbound, allInbounds, err := resolveChainTargetInbound(c, resolvedHops[termIdx])
	if err != nil {
		return ResolvedChain{}, err
	}
	if err := validateResolvedChainTopology(c.ID, resolvedHops, termIdx, resolvedInbound); err != nil {
		return ResolvedChain{}, err
	}
	if err := validateResolvedChainInboundRules(c, termIdx, resolvedHops, resolvedInbound, allInbounds); err != nil {
		return ResolvedChain{}, err
	}

	return ResolvedChain{
		Chain:             c,
		Hops:              resolvedHops,
		EntryHopIdx:       0,
		TerminatingHopIdx: termIdx,
		TerminatingNode:   *resolvedHops[termIdx].Node,
		ResolvedInbound:   resolvedInbound,
	}, nil
}

func resolveChainTargetInbound(c xray.ChainConfig, termHop ResolvedHop) (*ClientInboundDescriptor, []ClientInboundDescriptor, error) {
	if termHop.Node == nil || termHop.Driver == nil {
		return nil, nil, nil
	}
	provider, ok := termHop.Driver.(ClientInboundProvider)
	if !ok {
		if strings.TrimSpace(c.ClientInboundTag) != "" {
			return nil, nil, fmt.Errorf("core: chain %d cannot select client_inbound_tag %q on core_type %q", c.ID, c.ClientInboundTag, termHop.Node.EffectiveCoreType())
		}
		return nil, nil, nil
	}
	inbounds, err := provider.ClientInbounds(*termHop.Node)
	if err != nil {
		return nil, nil, err
	}
	desc, found := FindClientInbound(inbounds, c.ClientInboundTag)
	if !found {
		return nil, nil, fmt.Errorf("core: chain %d references unknown client_inbound_tag %q on node %q", c.ID, c.ClientInboundTag, termHop.Node.Node.Name)
	}
	if !desc.Enabled {
		return nil, nil, fmt.Errorf("core: chain %d references disabled client_inbound_tag %q on node %q", c.ID, desc.Tag, termHop.Node.Node.Name)
	}
	return &desc, inbounds, nil
}

func validateResolvedChainInboundRules(
	c xray.ChainConfig,
	termIdx int,
	resolvedHops []ResolvedHop,
	inb *ClientInboundDescriptor,
	allInbounds []ClientInboundDescriptor,
) error {
	termNode := resolvedHops[termIdx].Node
	if termIdx > 0 && inb != nil && !inb.SupportsL4Passthrough {
		scope := firstNonEmpty(inb.Tag, "default")
		return fmt.Errorf("core: chain %d cannot route L4 passthrough to terminating node %q inbound %q (security_mode %q, behind_sni_mux=%t, network=%s)", c.ID, termNode.Node.Name, scope, inb.SecurityMode, inb.BehindSNIMux, inb.Network)
	}
	if termIdx == 0 && resolvedHops[0].Node != nil {
		transitInbounds, err := resolveHopTransitInboundsForPortCheck(resolvedHops[0])
		if err != nil {
			return err
		}
		return validateDirectChainInboundPort(c, *resolvedHops[0].Node, inb, allInbounds, transitInbounds)
	}
	if termIdx > 0 && strings.TrimSpace(c.ClientInboundTag) == "" {
		transitInbounds, err := resolveHopTransitInboundsForPortCheck(resolvedHops[termIdx])
		if err != nil {
			return err
		}
		return validateL4PrimaryInboundPortCollision(c, termNode, allInbounds, transitInbounds)
	}
	return nil
}

func resolveHopTransitInboundsForPortCheck(hop ResolvedHop) ([]TransitInboundDescriptor, error) {
	if hop.Node == nil || hop.Driver == nil {
		return nil, nil
	}
	provider, ok := hop.Driver.(TransitInboundProvider)
	if !ok {
		return nil, nil
	}
	return provider.TransitInbounds(*hop.Node)
}

func validateL4PrimaryInboundPortCollision(
	c xray.ChainConfig,
	termNode *NodeContext,
	allInbounds []ClientInboundDescriptor,
	transitInbounds []TransitInboundDescriptor,
) error {
	targetPort := resolvePrimaryL4TargetPort(termNode.Node, c.EntryPort)
	for _, extra := range allInbounds {
		if !extra.IsDefault && extra.Enabled && extra.Network != InboundNetworkUDP && extra.ListenPort == targetPort {
			return fmt.Errorf("core: chain %d L4 target port %d collides with named client_inbound %q on node %q", c.ID, targetPort, extra.Tag, termNode.Node.Name)
		}
	}
	if err := checkChainPortAgainstTransitInbounds(c.ID, "L4 target port", targetPort, termNode.Node.Name, transitInbounds); err != nil {
		return err
	}
	return nil
}

func checkChainPortAgainstTransitInbounds(
	chainID int64,
	portLabel string,
	port int,
	nodeName string,
	transitInbounds []TransitInboundDescriptor,
) error {
	for _, tin := range transitInbounds {
		if !tin.IsDefault && tin.Enabled && tin.ListenPort == port {
			return fmt.Errorf("core: chain %d %s %d collides with named transit_inbound %q on node %q", chainID, portLabel, port, tin.Tag, nodeName)
		}
	}
	return nil
}

func resolvePrimaryL4TargetPort(node xray.NodeConfig, entryPort int) int {
	if entryPort > 0 {
		return entryPort
	}
	if node.ExitSNIMux {
		if node.DirectPort > 0 {
			return node.DirectPort
		}
		return xray.DefaultDirectPort
	}
	return xray.DefaultPublicPort
}

func validateDirectChainInboundPort(
	c xray.ChainConfig,
	entryNode NodeContext,
	inb *ClientInboundDescriptor,
	allInbounds []ClientInboundDescriptor,
	transitInbounds []TransitInboundDescriptor,
) error {
	if strings.TrimSpace(c.ClientInboundTag) != "" {
		if c.EntryPort != 0 {
			return fmt.Errorf("core: chain %d entry_port must be 0 when targeting named client_inbound %q directly (the inbound controls port %d)", c.ID, c.ClientInboundTag, inb.ListenPort)
		}
		return nil
	}
	if err := validateGraphSNIMuxEntryPort(c.ID, c.EntryPort, entryNode); err != nil {
		return err
	}
	if c.EntryPort <= 0 {
		return nil
	}
	entryNet := InboundNetworkTCP
	if inb != nil && inb.Network != "" {
		entryNet = inb.Network
	}
	if err := checkDirectEntryPortAgainstClientInbounds(c, entryNode, entryNet, allInbounds); err != nil {
		return err
	}
	if entryNet == InboundNetworkTCP {
		return checkChainPortAgainstTransitInbounds(c.ID, "entry_port", c.EntryPort, entryNode.Node.Name, transitInbounds)
	}
	return nil
}

func checkDirectEntryPortAgainstClientInbounds(
	c xray.ChainConfig,
	entryNode NodeContext,
	entryNet string,
	allInbounds []ClientInboundDescriptor,
) error {
	for _, extra := range allInbounds {
		if extra.IsDefault && entryNode.EffectiveCoreType() == CoreTypeSingbox && c.EntryPort == extra.ListenPort {
			continue
		}
		if !extra.IsDefault && extra.Enabled && extra.Network == entryNet && extra.ListenPort == c.EntryPort {
			return fmt.Errorf("core: chain %d entry_port %d collides with named client_inbound %q on node %q", c.ID, c.EntryPort, extra.Tag, entryNode.Node.Name)
		}
	}
	return nil
}

type namedInboundKey struct {
	nodeID int64
	tag    string
}

type l4ProxyKey struct {
	nodeID     int64
	inboundTag string
	targetPort int
}

func validateSharedNamedInboundCoexistence(resolvedChains []ResolvedChain, edgesByNode map[int64][]HAProxyEdge) error {
	directNamed := make(map[namedInboundKey]int64)
	chainByID := make(map[int64]ResolvedChain, len(resolvedChains))
	for _, rc := range resolvedChains {
		chainByID[rc.Chain.ID] = rc
		if rc.TerminatingHopIdx == 0 && rc.Chain.ClientInboundTag != "" {
			directNamed[namedInboundKey{nodeID: rc.TerminatingNode.Node.ID, tag: rc.Chain.ClientInboundTag}] = rc.Chain.ID
		}
	}

	seenProxy := make(map[l4ProxyKey]bool)
	for _, edges := range edgesByNode {
		for _, e := range edges {
			if err := validateHAProxyEdgeCoexistence(e, chainByID, directNamed, seenProxy); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateHAProxyEdgeCoexistence(
	e HAProxyEdge,
	chainByID map[int64]ResolvedChain,
	directNamed map[namedInboundKey]int64,
	seenProxy map[l4ProxyKey]bool,
) error {
	if e.NextHopCoreType == CoreTypeHAProxy {
		return nil
	}
	rc, ok := chainByID[e.ChainID]
	if !ok {
		return nil
	}
	tag := rc.Chain.ClientInboundTag
	if tag != "" && e.TransitFamily != xray.TransitFamilyWG0 {
		if directID, hasDirect := directNamed[namedInboundKey{nodeID: e.TerminatingNodeID, tag: tag}]; hasDirect {
			return fmt.Errorf(
				"core: named client_inbound %q on node %q cannot serve both direct chain %d and non-wg0 HAProxy chain %d on port %d",
				tag, e.TerminatingNodeName, directID, e.ChainID, e.TargetPort,
			)
		}
	}
	pk := l4ProxyKey{nodeID: e.TerminatingNodeID, inboundTag: tag, targetPort: e.TargetPort}
	if prev, exists := seenProxy[pk]; exists && prev != e.DownstreamAcceptProxy {
		return fmt.Errorf(
			"core: terminating node %q inbound %q port %d mixes incompatible HAProxy send_proxy_v2 settings across L4 chains",
			e.TerminatingNodeName, firstNonEmpty(tag, "default"), e.TargetPort,
		)
	}
	seenProxy[pk] = e.DownstreamAcceptProxy
	return nil
}

func buildResolvedHops(
	chainID int64,
	hops []xray.ChainHopConfig,
	nodesByID map[int64]NodeContext,
	driversByID map[int64]CoreDriver,
) ([]ResolvedHop, int, error) {
	resolved := make([]ResolvedHop, len(hops))
	seenNodes := make(map[int64]struct{}, len(hops))
	seenGateways := make(map[int64]struct{}, len(hops))
	termIdx := -1

	for i, h := range hops {
		if h.HopOrder != i {
			return nil, -1, fmt.Errorf("core: chain %d hops must have contiguous hop_order 0..%d", chainID, len(hops)-1)
		}
		rh, err := resolveSingleHop(chainID, i, h, seenNodes, seenGateways, nodesByID, driversByID)
		if err != nil {
			return nil, -1, err
		}
		if termIdx == -1 && rh.Node != nil && rh.Capabilities.SupportsClientTermination {
			termIdx = i
		}
		resolved[i] = rh
	}

	if termIdx == -1 {
		return nil, -1, fmt.Errorf("core: chain %d has no client-terminating hop", chainID)
	}
	return resolved, termIdx, nil
}

func resolveSingleHop(
	chainID int64,
	idx int,
	h xray.ChainHopConfig,
	seenNodes map[int64]struct{},
	seenGateways map[int64]struct{},
	nodesByID map[int64]NodeContext,
	driversByID map[int64]CoreDriver,
) (ResolvedHop, error) {
	if h.Kind == "" {
		h.Kind = xray.ChainHopKindNode
	}
	if idx == 0 && h.Kind != xray.ChainHopKindNode {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop 0 must be a managed node", chainID)
	}
	if h.Kind == xray.ChainHopKindGateway {
		return resolveGatewayHop(chainID, h, seenGateways)
	}
	if h.Kind != xray.ChainHopKindNode {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d invalid kind %q", chainID, h.HopOrder, h.Kind)
	}
	if _, dup := seenNodes[h.NodeID]; dup {
		return ResolvedHop{}, fmt.Errorf("core: chain %d contains duplicate node_id %d", chainID, h.NodeID)
	}
	seenNodes[h.NodeID] = struct{}{}

	nc, ok := nodesByID[h.NodeID]
	if !ok {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d references missing node_id %d", chainID, h.HopOrder, h.NodeID)
	}
	if !nc.Node.Enabled {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d references disabled node %q", chainID, h.HopOrder, nc.Node.Name)
	}
	if nc.EffectiveCoreType() == CoreTypeNone {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d references unconfigured node %q (core_type=%s)", chainID, h.HopOrder, nc.Node.Name, CoreTypeNone)
	}
	drv := driversByID[h.NodeID]
	if drv == nil {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d node %q has no resolved core driver", chainID, h.HopOrder, nc.Node.Name)
	}
	if h.TransitFamily == "" {
		h.TransitFamily = xray.TransitFamilyIPv4
	}
	if err := normalizeHopTransitInboundTags(chainID, idx, &h); err != nil {
		return ResolvedHop{}, err
	}
	ncCopy := nc
	return ResolvedHop{
		Hop:          h,
		Node:         &ncCopy,
		Driver:       drv,
		Capabilities: drv.Spec().Capabilities,
	}, nil
}

func normalizeHopTransitInboundTags(chainID int64, idx int, h *xray.ChainHopConfig) error {
	tag, err := normalizeNodeHopTransitInboundTag(chainID, idx, h.HopOrder, h.TransitFamily, h.TransitInboundTag, "transit_inbound_tag")
	if err != nil {
		return err
	}
	fbTag, err := normalizeNodeHopTransitInboundTag(chainID, idx, h.HopOrder, h.TransitFamily, h.FallbackTransitInboundTag, "fallback_transit_inbound_tag")
	if err != nil {
		return err
	}
	if fbTag != "" && fbTag == tag {
		return fmt.Errorf("core: chain %d hop %d fallback_transit_inbound_tag %q must differ from transit_inbound_tag", chainID, h.HopOrder, fbTag)
	}
	h.TransitInboundTag = tag
	h.FallbackTransitInboundTag = fbTag
	return nil
}

func resolveGatewayHop(chainID int64, h xray.ChainHopConfig, seenGateways map[int64]struct{}) (ResolvedHop, error) {
	if h.GatewayID <= 0 {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d requires positive gateway_id", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d gateway hop must not specify transit_inbound_tag", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return ResolvedHop{}, fmt.Errorf("core: chain %d hop %d gateway hop must not specify fallback_transit_inbound_tag", chainID, h.HopOrder)
	}
	if _, dup := seenGateways[h.GatewayID]; dup {
		return ResolvedHop{}, fmt.Errorf("core: chain %d contains duplicate gateway_id %d", chainID, h.GatewayID)
	}
	seenGateways[h.GatewayID] = struct{}{}
	return ResolvedHop{Hop: h}, nil
}

func normalizeNodeHopTransitInboundTag(chainID int64, idx, hopOrder int, family, raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	tag, err := xray.ValidateTransitInboundTag(trimmed)
	if err != nil {
		return "", fmt.Errorf("core: chain %d hop %d %s: %w", chainID, hopOrder, field, err)
	}
	if idx == 0 {
		return "", fmt.Errorf("core: chain %d hop 0 must not specify %s", chainID, field)
	}
	if family == xray.TransitFamilyWG0 {
		return "", fmt.Errorf("core: chain %d hop %d cannot specify %s when transit_family is %q", chainID, hopOrder, field, xray.TransitFamilyWG0)
	}
	return tag, nil
}

func validateResolvedChainTopology(chainID int64, hops []ResolvedHop, termIdx int, resolvedInbound *ClientInboundDescriptor) error {
	for i, rh := range hops {
		if rh.Node == nil {
			continue
		}
		if rh.Capabilities.SupportsL4Passthrough && !rh.Capabilities.SupportsClientTermination {
			if i == len(hops)-1 {
				return fmt.Errorf("core: chain %d cannot use %s node %q as egress/last hop", chainID, rh.Node.EffectiveCoreType(), rh.Node.Node.Name)
			}
			if i > termIdx {
				return fmt.Errorf("core: chain %d cannot place %s node %q after terminating hop %d", chainID, rh.Node.EffectiveCoreType(), rh.Node.Node.Name, termIdx)
			}
			if i+1 < len(hops) && hops[i+1].Node == nil {
				return fmt.Errorf("core: chain %d cannot place gateway hop directly after %s hop %d", chainID, rh.Node.EffectiveCoreType(), i)
			}
		}
		if i == 0 {
			if strings.TrimSpace(rh.Node.Node.PublicIPv4) == "" && strings.TrimSpace(rh.Node.Node.PublicIPv6) == "" && !nodeAllowsLoopbackOnlyHop0(rh.Node, termIdx == 0, resolvedInbound) {
				return fmt.Errorf("core: chain %d hop 0 node %q requires public IPv4 or IPv6", chainID, rh.Node.Node.Name)
			}
			continue
		}
		if err := validateGraphEdge(chainID, hops[i-1], &hops[i], i > termIdx); err != nil {
			return err
		}
	}
	return nil
}

func nodeAllowsLoopbackOnlyHop0(rn *NodeContext, isDirectTermination bool, resolvedInbound *ClientInboundDescriptor) bool {
	if rn == nil || !isDirectTermination {
		return false
	}
	if resolvedInbound != nil {
		return resolvedInbound.SecurityMode == xray.SecurityModeNone &&
			(strings.TrimSpace(resolvedInbound.CDNHost) != "" || strings.TrimSpace(rn.Node.PublicDomain) != "")
	}
	if rn.EffectiveCoreType() != CoreTypeXray {
		return false
	}
	cfg, err := XrayCoreConfigFromNode(rn.Node)
	if err != nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.SecurityMode), xray.SecurityModeNone) {
		return false
	}
	return strings.TrimSpace(cfg.CDNHost) != "" || strings.TrimSpace(rn.Node.PublicDomain) != ""
}

func validateGraphEdge(chainID int64, prev ResolvedHop, cur *ResolvedHop, requireTransitUUID bool) error {
	if cur.Node == nil {
		return nil
	}
	if prev.Node == nil && cur.Hop.TransitFamily == xray.TransitFamilyWG0 {
		return fmt.Errorf("core: chain %d hop %d cannot use wg0 immediately after gateway", chainID, cur.Hop.HopOrder)
	}
	if requireTransitUUID && strings.TrimSpace(cur.Hop.TransitUUID) == "" {
		return fmt.Errorf("core: chain %d hop %d missing transit_uuid", chainID, cur.Hop.HopOrder)
	}
	if requireTransitUUID {
		if err := resolveAndAttachTransitInbound(chainID, prev, cur); err != nil {
			return err
		}
	} else {
		if cur.Hop.TransitInboundTag != "" {
			return fmt.Errorf("core: chain %d hop %d cannot specify transit_inbound_tag before client termination", chainID, cur.Hop.HopOrder)
		}
		if cur.Hop.FallbackTransitInboundTag != "" {
			return fmt.Errorf("core: chain %d hop %d cannot specify fallback_transit_inbound_tag before client termination", chainID, cur.Hop.HopOrder)
		}
	}
	if err := validateCrossCoreGraphEdge(chainID, prev, *cur, requireTransitUUID); err != nil {
		return err
	}
	return validateGraphEdgeTransitFamily(chainID, prev, *cur)
}

func resolveAndAttachTransitInbound(chainID int64, prev ResolvedHop, cur *ResolvedHop) error {
	if cur.Node == nil || cur.Driver == nil {
		return nil
	}
	provider, ok := cur.Driver.(TransitInboundProvider)
	if !ok {
		if cur.Hop.TransitInboundTag != "" {
			return fmt.Errorf("core: chain %d hop %d cannot select transit_inbound_tag %q on core_type %q", chainID, cur.Hop.HopOrder, cur.Hop.TransitInboundTag, cur.Node.EffectiveCoreType())
		}
		if cur.Hop.FallbackTransitInboundTag != "" {
			return fmt.Errorf("core: chain %d hop %d cannot select fallback_transit_inbound_tag %q on core_type %q", chainID, cur.Hop.HopOrder, cur.Hop.FallbackTransitInboundTag, cur.Node.EffectiveCoreType())
		}
		return nil
	}
	inbounds, err := provider.TransitInbounds(*cur.Node)
	if err != nil {
		return err
	}
	prevCoreType := ""
	if prev.Node != nil {
		prevCoreType = prev.Node.EffectiveCoreType()
	}
	desc, found := ResolveEffectiveTransitInbound(
		inbounds,
		prevCoreType,
		cur.Node.EffectiveCoreType(),
		cur.Hop.TransitFamily,
		cur.Hop.TransitInboundTag,
	)
	if !found {
		return fmt.Errorf("core: chain %d hop %d references unknown transit_inbound_tag %q on node %q", chainID, cur.Hop.HopOrder, cur.Hop.TransitInboundTag, cur.Node.Node.Name)
	}
	if !desc.Enabled {
		return fmt.Errorf("core: chain %d hop %d references disabled transit_inbound_tag %q on node %q", chainID, cur.Hop.HopOrder, desc.Tag, cur.Node.Node.Name)
	}
	cur.ResolvedTransitInbound = &desc
	if fbTag := cur.Hop.FallbackTransitInboundTag; fbTag != "" {
		fbDesc, fbFound := FindTransitInbound(inbounds, fbTag)
		if !fbFound {
			return fmt.Errorf("core: chain %d hop %d references unknown fallback_transit_inbound_tag %q on node %q", chainID, cur.Hop.HopOrder, fbTag, cur.Node.Node.Name)
		}
		if !fbDesc.Enabled {
			return fmt.Errorf("core: chain %d hop %d references disabled fallback_transit_inbound_tag %q on node %q", chainID, cur.Hop.HopOrder, fbDesc.Tag, cur.Node.Node.Name)
		}
		if fbDesc.Tag == desc.Tag {
			return fmt.Errorf("core: chain %d hop %d fallback_transit_inbound_tag %q must differ from primary transit inbound", chainID, cur.Hop.HopOrder, fbTag)
		}
		cur.ResolvedFallbackTransitInbound = &fbDesc
	}
	return nil
}

func validateCrossCoreGraphEdge(chainID int64, prev, cur ResolvedHop, isTransit bool) error {
	if !isTransit || prev.Node == nil || cur.Node == nil || cur.Hop.TransitFamily == xray.TransitFamilyWG0 {
		return nil
	}
	prevType := prev.Node.EffectiveCoreType()
	curType := cur.Node.EffectiveCoreType()
	isSingboxToXray := prevType == CoreTypeSingbox && curType == CoreTypeXray
	isXrayToSingbox := prevType == CoreTypeXray && curType == CoreTypeSingbox
	if !isSingboxToXray && !isXrayToSingbox {
		return nil
	}
	if err := validateCrossCoreTransitDescriptor(chainID, prev, cur, cur.ResolvedTransitInbound); err != nil {
		return err
	}
	if cur.ResolvedFallbackTransitInbound != nil {
		return validateCrossCoreTransitDescriptor(chainID, prev, cur, cur.ResolvedFallbackTransitInbound)
	}
	return nil
}

func validateCrossCoreTransitDescriptor(chainID int64, prev, cur ResolvedHop, tin *TransitInboundDescriptor) error {
	scope := "primary"
	if tin != nil && tin.Tag != "" {
		scope = fmt.Sprintf("transit_inbound %q", tin.Tag)
	}
	if prev.Node.EffectiveCoreType() == CoreTypeXray && cur.Node.EffectiveCoreType() == CoreTypeSingbox {
		if tin != nil && strings.EqualFold(strings.TrimSpace(tin.Protocol), xray.ClientProtocolAnyTLS) {
			return fmt.Errorf(
				"core: chain %d hop %d from xray node %q to singbox node %q (%s) does not support transit protocol %q (allowed only on singbox -> singbox edges)",
				chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Node.Node.Name, scope, xray.ClientProtocolAnyTLS,
			)
		}
		return nil
	}
	protocol := xray.ClientProtocolVLESS
	transport := ""
	if tin != nil {
		protocol = tin.Protocol
		transport = tin.Transport
	} else {
		xCfg, err := XrayCoreConfigFromNode(cur.Node.NormalizedNode())
		if err != nil {
			return err
		}
		transport = xCfg.TransitTransport
	}
	if _, ok := xray.CompatibleSingboxToXrayTransitInboundPriority(protocol, transport); ok {
		return nil
	}
	detail := firstNonEmpty(transport, protocol)
	return fmt.Errorf(
		"core: chain %d hop %d from singbox node %q to xray node %q (%s) requires transit_transport vision, ws, or grpc (got %q) or %s",
		chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Node.Node.Name, scope, detail, xray.TransitFamilyWG0,
	)
}

func validateGraphEdgeTransitFamily(chainID int64, prev, cur ResolvedHop) error {
	if cur.Hop.TransitFamily == xray.TransitFamilyWG0 {
		if strings.TrimSpace(cur.Node.Node.WGIP) == "" {
			return fmt.Errorf("core: chain %d hop %d requires wg_ip on node %q", chainID, cur.Hop.HopOrder, cur.Node.Node.Name)
		}
		return nil
	}
	if err := validateSingleGraphTransitInboundFamily(chainID, prev, cur, cur.ResolvedTransitInbound); err != nil {
		return err
	}
	if cur.ResolvedFallbackTransitInbound != nil {
		fbCur := cur
		if xray.IsPreferTransitFamily(fbCur.Hop.TransitFamily) {
			fbCur.Hop.TransitFamily = xray.TransitFamilyIPv4
		}
		return validateSingleGraphTransitInboundFamily(chainID, prev, fbCur, cur.ResolvedFallbackTransitInbound)
	}
	return nil
}

func validateSingleGraphTransitInboundFamily(chainID int64, prev, cur ResolvedHop, tin *TransitInboundDescriptor) error {
	if tin != nil {
		handled, err := validateGraphResolvedTransitTarget(chainID, prev, cur, *tin)
		if err != nil || handled {
			return err
		}
	} else if cur.Node.EffectiveCoreType() == CoreTypeXray {
		handled, err := validateGraphXrayTransitTarget(chainID, prev, cur)
		if err != nil || handled {
			return err
		}
	}
	return validateGraphStandardTransitFamily(chainID, prev, cur)
}

func validateGraphResolvedTransitTarget(chainID int64, prev, cur ResolvedHop, tin TransitInboundDescriptor) (bool, error) {
	if prev.Node != nil && (tin.SecurityMode == xray.SecurityModeTLS || tin.SecurityMode == xray.SecurityModeNone) {
		cdnDomain := ""
		if tin.CDNHost != "" && !xray.IsPublicEndpointIP(tin.CDNHost) {
			cdnDomain = tin.CDNHost
		}
		tlsSNI := firstNonEmpty(tin.SNI, strings.ToLower(strings.TrimSpace(cur.Node.Node.PublicDomain)), cdnDomain)
		if tlsSNI == "" {
			return false, fmt.Errorf("core: chain %d hop %d requires transit_sni or public_domain on node %q for %s transit", chainID, cur.Hop.HopOrder, cur.Node.Node.Name, tin.SecurityMode)
		}
	}
	if tin.SecurityMode == xray.SecurityModeNone || tin.CDNHost != "" {
		return true, validateGraphCDNOrNoneEdge(chainID, prev, cur, tin.CDNHost)
	}
	return false, nil
}

func validateGraphXrayTransitTarget(chainID int64, prev, cur ResolvedHop) (bool, error) {
	xCfg, err := XrayCoreConfigFromNode(cur.Node.NormalizedNode())
	if err != nil {
		return false, err
	}
	if prev.Node != nil {
		if err := validateGraphXrayPublicTransitSNI(chainID, cur, xCfg); err != nil {
			return false, err
		}
	}
	if xCfg.TransitSecurityMode == xray.SecurityModeNone || xCfg.TransitCDNHost != "" {
		return true, validateGraphXrayCDNOrNoneEdge(chainID, prev, cur, xCfg)
	}
	return false, nil
}

func validateGraphStandardTransitFamily(chainID int64, prev, cur ResolvedHop) error {
	switch cur.Hop.TransitFamily {
	case xray.TransitFamilyIPv4:
		if strings.TrimSpace(cur.Node.Node.PublicIPv4) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv4 on node %q", chainID, cur.Hop.HopOrder, cur.Node.Node.Name)
		}
	case xray.TransitFamilyIPv6:
		if strings.TrimSpace(cur.Node.Node.PublicIPv6) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on node %q", chainID, cur.Hop.HopOrder, cur.Node.Node.Name)
		}
		if prev.Node != nil && strings.TrimSpace(prev.Node.Node.PublicIPv6) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on preceding node %q", chainID, cur.Hop.HopOrder, prev.Node.Node.Name)
		}
	case xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4Prefer:
		return validateGraphPreferEdge(chainID, prev, cur)
	default:
		return fmt.Errorf("core: chain %d hop %d invalid transit_family %q", chainID, cur.Hop.HopOrder, cur.Hop.TransitFamily)
	}
	return nil
}

func validateGraphXrayPublicTransitSNI(chainID int64, cur ResolvedHop, xCfg XrayCoreConfig) error {
	if xCfg.TransitSecurityMode != xray.SecurityModeTLS && xCfg.TransitSecurityMode != xray.SecurityModeNone {
		return nil
	}
	cdnDomain := ""
	if xCfg.TransitCDNHost != "" && !xray.IsPublicEndpointIP(xCfg.TransitCDNHost) {
		cdnDomain = xCfg.TransitCDNHost
	}
	tlsSNI := firstNonEmpty(xCfg.TransitSNI, strings.ToLower(strings.TrimSpace(cur.Node.Node.PublicDomain)), cdnDomain)
	if tlsSNI == "" {
		return fmt.Errorf("core: chain %d hop %d requires transit_sni or public_domain on node %q for %s transit", chainID, cur.Hop.HopOrder, cur.Node.Node.Name, xCfg.TransitSecurityMode)
	}
	return nil
}

func validateGraphXrayCDNOrNoneEdge(chainID int64, prev, cur ResolvedHop, xCfg XrayCoreConfig) error {
	return validateGraphCDNOrNoneEdge(chainID, prev, cur, xCfg.TransitCDNHost)
}

func validateGraphCDNOrNoneEdge(chainID int64, prev, cur ResolvedHop, cdnHost string) error {
	dialHost := firstNonEmpty(cdnHost, strings.TrimSpace(cur.Node.Node.PublicDomain))
	if dialHost == "" {
		return fmt.Errorf("core: chain %d hop %d requires transit_cdn_host or public_domain on node %q for transit_security_mode %q", chainID, cur.Hop.HopOrder, cur.Node.Node.Name, xray.SecurityModeNone)
	}
	if err := validateGraphPrevNodeFamilies(chainID, prev, cur); err != nil {
		return err
	}
	addr, err := netip.ParseAddr(dialHost)
	if err != nil {
		switch cur.Hop.TransitFamily {
		case xray.TransitFamilyIPv4, xray.TransitFamilyIPv6, xray.TransitFamilyIPv4Prefer, xray.TransitFamilyIPv6Prefer:
			return nil
		default:
			return fmt.Errorf("core: chain %d hop %d invalid transit_family %q", chainID, cur.Hop.HopOrder, cur.Hop.TransitFamily)
		}
	}
	addr = addr.Unmap()
	switch cur.Hop.TransitFamily {
	case xray.TransitFamilyIPv4:
		if !addr.Is4() {
			return fmt.Errorf("core: chain %d hop %d transit_cdn_host %q on node %q is not IPv4", chainID, cur.Hop.HopOrder, dialHost, cur.Node.Node.Name)
		}
	case xray.TransitFamilyIPv6:
		if !addr.Is6() {
			return fmt.Errorf("core: chain %d hop %d transit_cdn_host %q on node %q is not IPv6", chainID, cur.Hop.HopOrder, dialHost, cur.Node.Node.Name)
		}
	case xray.TransitFamilyIPv4Prefer, xray.TransitFamilyIPv6Prefer:
		return fmt.Errorf("core: chain %d hop %d transit_cdn_host %q on node %q is a single IP literal and cannot use %s", chainID, cur.Hop.HopOrder, dialHost, cur.Node.Node.Name, cur.Hop.TransitFamily)
	default:
		return fmt.Errorf("core: chain %d hop %d invalid transit_family %q", chainID, cur.Hop.HopOrder, cur.Hop.TransitFamily)
	}
	return nil
}

func validateGraphPrevNodeFamilies(chainID int64, prev, cur ResolvedHop) error {
	if prev.Node == nil {
		return nil
	}
	switch cur.Hop.TransitFamily {
	case xray.TransitFamilyIPv6:
		if strings.TrimSpace(prev.Node.Node.PublicIPv6) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on preceding node %q", chainID, cur.Hop.HopOrder, prev.Node.Node.Name)
		}
	case xray.TransitFamilyIPv4Prefer, xray.TransitFamilyIPv6Prefer:
		if strings.TrimSpace(prev.Node.Node.PublicIPv4) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv4 on preceding node %q for %s transit", chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Hop.TransitFamily)
		}
		if strings.TrimSpace(prev.Node.Node.PublicIPv6) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on preceding node %q for %s transit", chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Hop.TransitFamily)
		}
	}
	return nil
}

func validateGraphPreferEdge(chainID int64, prev, cur ResolvedHop) error {
	if strings.TrimSpace(cur.Node.Node.PublicIPv4) == "" {
		return fmt.Errorf("core: chain %d hop %d requires public_ipv4 on node %q for %s transit", chainID, cur.Hop.HopOrder, cur.Node.Node.Name, cur.Hop.TransitFamily)
	}
	if strings.TrimSpace(cur.Node.Node.PublicIPv6) == "" {
		return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on node %q for %s transit", chainID, cur.Hop.HopOrder, cur.Node.Node.Name, cur.Hop.TransitFamily)
	}
	if prev.Node != nil {
		if strings.TrimSpace(prev.Node.Node.PublicIPv4) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv4 on preceding node %q for %s transit", chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Hop.TransitFamily)
		}
		if strings.TrimSpace(prev.Node.Node.PublicIPv6) == "" {
			return fmt.Errorf("core: chain %d hop %d requires public_ipv6 on preceding node %q for %s transit", chainID, cur.Hop.HopOrder, prev.Node.Node.Name, cur.Hop.TransitFamily)
		}
	}
	return nil
}

func buildHAProxyEdges(chains []ResolvedChain) map[int64][]HAProxyEdge {
	edgesByNode := make(map[int64][]HAProxyEdge)
	for _, rc := range chains {
		termSNI := effectiveChainTerminatingSNI(rc)
		for i, rh := range rc.Hops {
			if rh.Node == nil || rh.Node.EffectiveCoreType() != CoreTypeHAProxy {
				continue
			}
			edgesByNode[rh.Node.Node.ID] = append(edgesByNode[rh.Node.Node.ID], buildSingleHAProxyEdge(rc, i, termSNI))
		}
	}

	for nodeID := range edgesByNode {
		sort.Slice(edgesByNode[nodeID], func(i, j int) bool {
			if edgesByNode[nodeID][i].EntryPort != edgesByNode[nodeID][j].EntryPort {
				return edgesByNode[nodeID][i].EntryPort < edgesByNode[nodeID][j].EntryPort
			}
			return edgesByNode[nodeID][i].ChainID < edgesByNode[nodeID][j].ChainID
		})
	}
	return edgesByNode
}

func buildSingleHAProxyEdge(rc ResolvedChain, hopIdx int, termSNI string) HAProxyEdge {
	rh := rc.Hops[hopIdx]
	nextHop := rc.Hops[hopIdx+1]
	haCfg, _ := parseHAProxyCoreConfig(rh.Node.EffectiveCoreConfigJSON())
	entryPort := rc.Chain.EntryPort
	if entryPort == 0 {
		entryPort = haCfg.EffectiveDefaultListenPort()
	}

	downstreamAcceptProxy := haCfg.EffectiveSendProxyV2()
	if nextHop.Node.EffectiveCoreType() != CoreTypeHAProxy {
		if rc.ResolvedInbound != nil && rc.ResolvedInbound.AcceptProxyProtocol != nil {
			downstreamAcceptProxy = *rc.ResolvedInbound.AcceptProxyProtocol
		} else if rc.ResolvedInbound == nil && nextHop.Node.EffectiveCoreType() == CoreTypeXray {
			if xCfg, err := XrayCoreConfigFromNode(nextHop.Node.NormalizedNode()); err == nil &&
				xCfg.Sockopt != nil && xCfg.Sockopt.AcceptProxyProtocol != nil {
				downstreamAcceptProxy = *xCfg.Sockopt.AcceptProxyProtocol
			}
		}
	}

	upstreamProxyV2 := false
	if hopIdx > 0 && rc.Hops[hopIdx-1].Node != nil && rc.Hops[hopIdx-1].Node.EffectiveCoreType() == CoreTypeHAProxy {
		prevCfg, _ := parseHAProxyCoreConfig(rc.Hops[hopIdx-1].Node.EffectiveCoreConfigJSON())
		upstreamProxyV2 = prevCfg.EffectiveSendProxyV2()
	}

	primaryFamily := xray.PrimaryTransitFamily(nextHop.Hop.TransitFamily)
	backupAddr := ""
	if xray.IsPreferTransitFamily(nextHop.Hop.TransitFamily) {
		backupAddr = edgeTargetAddr(*nextHop.Node, xray.FallbackTransitFamily(nextHop.Hop.TransitFamily))
	}

	return HAProxyEdge{
		ChainID:               rc.Chain.ID,
		ChainName:             rc.Chain.Name,
		EntryPort:             entryPort,
		TransitFamily:         nextHop.Hop.TransitFamily,
		TargetAddr:            edgeTargetAddr(*nextHop.Node, primaryFamily),
		BackupTargetAddr:      backupAddr,
		TargetPort:            edgeTargetPort(rc, *nextHop.Node),
		DownstreamSNI:         termSNI,
		DownstreamAcceptProxy: downstreamAcceptProxy,
		UpstreamSendsProxyV2:  upstreamProxyV2,
		NextHopNodeID:         nextHop.Node.Node.ID,
		NextHopName:           nextHop.Node.Node.Name,
		NextHopCoreType:       nextHop.Node.EffectiveCoreType(),
		TerminatingNodeID:     rc.TerminatingNode.Node.ID,
		TerminatingNodeName:   rc.TerminatingNode.Node.Name,
	}
}

func effectiveChainTerminatingSNI(rc ResolvedChain) string {
	if rc.ResolvedInbound != nil && strings.TrimSpace(rc.ResolvedInbound.SNI) != "" {
		return strings.TrimSpace(rc.ResolvedInbound.SNI)
	}
	return effectiveNodeSNI(rc.TerminatingNode)
}

func effectiveNodeSNI(nc NodeContext) string {
	if xCfg, err := XrayCoreConfigFromNode(nc.NormalizedNode()); err == nil {
		if xCfg.SecurityMode == xray.SecurityModeTLS {
			return firstNonEmpty(strings.TrimSpace(xCfg.TLSSNI), strings.TrimSpace(nc.Node.PublicDomain))
		}
		if sni := strings.TrimSpace(xCfg.RealitySNI); sni != "" {
			return sni
		}
	}
	return strings.TrimSpace(nc.Node.RealitySNI)
}

func edgeTargetAddr(nc NodeContext, family string) string {
	switch family {
	case xray.TransitFamilyIPv6:
		return strings.TrimSpace(nc.Node.PublicIPv6)
	case xray.TransitFamilyWG0:
		return strings.TrimSpace(nc.Node.WGIP)
	default:
		return strings.TrimSpace(nc.Node.PublicIPv4)
	}
}

func edgeTargetPort(rc ResolvedChain, nextNC NodeContext) int {
	entryPort := rc.Chain.EntryPort
	if nextNC.EffectiveCoreType() == CoreTypeHAProxy {
		if entryPort > 0 {
			return entryPort
		}
		haCfg, _ := parseHAProxyCoreConfig(nextNC.EffectiveCoreConfigJSON())
		return haCfg.EffectiveDefaultListenPort()
	}
	if rc.ResolvedInbound != nil && rc.ResolvedInbound.ListenPort > 0 && (rc.Chain.ClientInboundTag != "" || nextNC.EffectiveCoreType() == CoreTypeSingbox) {
		return rc.ResolvedInbound.ListenPort
	}
	if entryPort > 0 {
		return entryPort
	}
	n := nextNC.NormalizedNode()
	if xCfg, err := XrayCoreConfigFromNode(n); err == nil {
		if xCfg.ExitSNIMux != nil && *xCfg.ExitSNIMux {
			if xCfg.DirectPort > 0 {
				return xCfg.DirectPort
			}
			return xray.DefaultDirectPort
		}
	}
	if n.ExitSNIMux {
		if n.DirectPort > 0 {
			return n.DirectPort
		}
		return xray.DefaultDirectPort
	}
	return xray.DefaultPublicPort
}

func validateGraphSNIMuxEntryPort(chainID int64, entryPort int, entryNC NodeContext) error {
	if entryPort == 0 || entryPort == xray.DefaultPublicPort {
		return nil
	}
	entryNode := entryNC.NormalizedNode()
	exitSNIMux := entryNode.ExitSNIMux
	directPort := entryNode.DirectPort
	if xCfg, err := XrayCoreConfigFromNode(entryNode); err == nil {
		if xCfg.ExitSNIMux != nil {
			exitSNIMux = *xCfg.ExitSNIMux
		}
		if xCfg.DirectPort > 0 {
			directPort = xCfg.DirectPort
		}
	}
	if !exitSNIMux {
		return nil
	}
	if directPort == 0 {
		directPort = xray.DefaultDirectPort
	}
	if entryPort == directPort {
		return fmt.Errorf(
			"core: chain %d entry_port %d collides with direct_port (%d) reserved for behind_sni_mux on node %q (use entry_port 0 or %d for sni_mux, or choose another dedicated port)",
			chainID, entryPort, directPort, entryNode.Name, xray.DefaultPublicPort,
		)
	}
	return nil
}
