package topology

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// TransitProbeEndpoint describes a single outgoing transit or L4 passthrough probe target
// derived from cluster topology without coupling to any specific core driver.
type TransitProbeEndpoint struct {
	IP             string
	Host           string
	TargetFamily   string
	Port           int
	SNI            string
	ALPN           []string
	TCPOnly        bool
	ChainID        int64
	GatewayHops    []ChainHopConfig
	FromNodeID     int64
	TargetNodeName string
	GatewayPath    string
	PrimaryFamily  string
	FallbackFamily string
	Label          string
	Fallback       *TransitProbeEndpoint
	ExtraFallbacks []TransitProbeEndpoint
}

// CheckNodeActiveInbounds verifies that activeInbounds reported by a node agent covers all
// client, L4, HAProxy frontend, and transit inbounds required for node across chains.
func CheckNodeActiveInbounds(node NodeConfig, chains []ChainConfig, allNodes []NodeConfig, activeInbounds []string) bool {
	return CheckNodeActiveInboundsWithResolver(node, chains, allNodes, activeInbounds, nil)
}

// CheckNodeActiveInboundsWithResolver is like CheckNodeActiveInbounds using an explicit CoreNodeParserResolver.
func CheckNodeActiveInboundsWithResolver(node NodeConfig, chains []ChainConfig, allNodes []NodeConfig, activeInbounds []string, resolve CoreNodeParserResolver) bool {
	coreType := normalizeCoreTypeDefault(node.CoreType)
	configMode := normalizeConfigModeDefault(node.ConfigMode)
	if (coreType == CoreTypeHAProxy || coreType == CoreTypeXray || coreType == CoreTypeSingbox) && configMode == ConfigModeRaw {
		return len(activeInbounds) > 0
	}

	nodeByID := indexNodeConfigsByID(allNodes)
	nodeByID[node.ID] = node

	for _, c := range chains {
		if !checkNodeInboundsForChain(node, coreType, c, nodeByID, activeInbounds, resolve) {
			return false
		}
	}
	return true
}

func checkNodeInboundsForChain(
	node NodeConfig,
	coreType string,
	c ChainConfig,
	nodeByID map[int64]NodeConfig,
	activeInbounds []string,
	resolve CoreNodeParserResolver,
) bool {
	if !c.Enabled || c.EgressMode == ChainModeBlackhole {
		return true
	}
	hops := sortedChainHopsCopy(c.Hops)
	termIdx := ResolveChainTerminatingIdx(hops, nodeByID)
	for i, h := range hops {
		if !isNodeHop(h) || h.NodeID != node.ID {
			continue
		}
		if coreType == CoreTypeHAProxy {
			port := EffectiveHAProxyEntryPort(c.EntryPort, node)
			if !slices.Contains(activeInbounds, fmt.Sprintf("ft_port_%d", port)) {
				return false
			}
			continue
		}
		if i == termIdx && termIdx > 0 {
			if !HasL4ClientInboundForChainHop(activeInbounds, node, c.EntryPort, c.ClientInboundTag, h.TransitFamily) {
				return false
			}
			continue
		}
		if i <= termIdx && !HasEntryInboundForChain(coreType, activeInbounds, c.EntryPort, c.ClientInboundTag) {
			return false
		}
		if i > termIdx && !hasNodeHopTransitInbounds(activeInbounds, node, hops, i, nodeByID, resolve) {
			return false
		}
	}
	return true
}

func hasNodeHopTransitInbounds(
	activeInbounds []string,
	node NodeConfig,
	hops []ChainHopConfig,
	idx int,
	nodeByID map[int64]NodeConfig,
	resolve CoreNodeParserResolver,
) bool {
	h := hops[idx]
	effTag := ResolveEffectiveTransitTagWithResolver(prevHopNodeCoreType(hops, idx, nodeByID), node, h.TransitFamily, h.TransitInboundTag, resolve)
	if !HasTransitInboundForFamilyAndTag(activeInbounds, h.TransitFamily, effTag) {
		return false
	}
	fbTag := strings.TrimSpace(h.FallbackTransitInboundTag)
	if fbTag == "" {
		return true
	}
	fbFam := h.TransitFamily
	if IsPreferTransitFamily(fbFam) {
		fbFam = TransitFamilyIPv4
	}
	return HasTransitInboundForFamilyAndTag(activeInbounds, fbFam, fbTag)
}

// ResolveChainTerminatingIdx returns the index of the first non-HAProxy managed node hop in hops.
func ResolveChainTerminatingIdx(hops []ChainHopConfig, nodeByID map[int64]NodeConfig) int {
	for i, h := range hops {
		if !isNodeHop(h) {
			continue
		}
		n, ok := nodeByID[h.NodeID]
		if !ok || normalizeCoreTypeDefault(n.CoreType) != CoreTypeHAProxy {
			return i
		}
	}
	return 0
}

// EffectiveHAProxyEntryPort returns the effective HAProxy frontend listen port for entryPort on n.
func EffectiveHAProxyEntryPort(entryPort int, n NodeConfig) int {
	if entryPort > 0 {
		return entryPort
	}
	if strings.TrimSpace(n.CoreConfigJSON) != "" {
		var parsed struct {
			DefaultListenPort int `json:"default_listen_port"`
		}
		if err := json.Unmarshal([]byte(n.CoreConfigJSON), &parsed); err == nil && parsed.DefaultListenPort > 0 {
			return parsed.DefaultListenPort
		}
	}
	return DefaultPublicPort
}

// ResolveXrayL4TargetPortBestEffort resolves the downstream target port on a terminating node for an L4 chain.
func ResolveXrayL4TargetPortBestEffort(node NodeConfig, entryPort int, clientInboundTag string) int {
	return ResolveXrayL4TargetPortBestEffortWithResolver(node, entryPort, clientInboundTag, nil)
}

// ResolveXrayL4TargetPortBestEffortWithResolver is like ResolveXrayL4TargetPortBestEffort using an explicit CoreNodeParserResolver.
func ResolveXrayL4TargetPortBestEffortWithResolver(node NodeConfig, entryPort int, clientInboundTag string, resolve CoreNodeParserResolver) int {
	port, err := EffectiveChainL4TargetPortWithResolver(node, ChainConfig{
		EntryPort:        entryPort,
		ClientInboundTag: clientInboundTag,
	}, resolve)
	if err == nil && port > 0 {
		return port
	}
	return ResolveXrayTargetPort(node, entryPort)
}

// ResolveL4ProbePort resolves the TCP probe target port for an outgoing L4 edge from an HAProxy node.
func ResolveL4ProbePort(entryPort int, clientInboundTag string, nextNode NodeConfig) int {
	return ResolveL4ProbePortWithResolver(entryPort, clientInboundTag, nextNode, nil)
}

// ResolveL4ProbePortWithResolver is like ResolveL4ProbePort using an explicit CoreNodeParserResolver.
func ResolveL4ProbePortWithResolver(entryPort int, clientInboundTag string, nextNode NodeConfig, resolve CoreNodeParserResolver) int {
	if normalizeCoreTypeDefault(nextNode.CoreType) == CoreTypeHAProxy {
		return EffectiveHAProxyEntryPort(entryPort, nextNode)
	}
	return ResolveXrayL4TargetPortBestEffortWithResolver(nextNode, entryPort, clientInboundTag, resolve)
}

// HasL4ClientInboundForChainHop reports whether activeInbounds contains the required L4 client listener(s).
func HasL4ClientInboundForChainHop(activeInbounds []string, node NodeConfig, entryPort int, clientInboundTag, family string) bool {
	if tag := strings.TrimSpace(clientInboundTag); tag != "" {
		prefix := NamedInboundWireTagPrefix(tag)
		return matchFamilyTags(activeInbounds, family, prefix+"--l4", prefix+"--l4-v4", prefix+"--l4-v6", prefix+"--l4-wg")
	}
	targetPort := ResolveXrayTargetPort(node, entryPort)
	return matchFamilyTags(
		activeInbounds,
		family,
		l4ClientTagForPort("client-l4", targetPort),
		l4ClientTagForPort("client-l4-v4", targetPort),
		l4ClientTagForPort("client-l4-v6", targetPort),
		l4ClientTagForPort("client-l4-wg", targetPort),
	)
}

func matchFamilyTags(activeInbounds []string, family, dualTag, v4Tag, v6Tag, wgTag string) bool {
	switch family {
	case TransitFamilyWG0:
		return slices.Contains(activeInbounds, wgTag)
	case TransitFamilyIPv6:
		return slices.Contains(activeInbounds, v6Tag) || slices.Contains(activeInbounds, dualTag)
	case "", TransitFamilyIPv4:
		return slices.Contains(activeInbounds, v4Tag) || slices.Contains(activeInbounds, dualTag)
	case TransitFamilyIPv6Prefer, TransitFamilyIPv4Prefer:
		return slices.Contains(activeInbounds, dualTag) ||
			(slices.Contains(activeInbounds, v4Tag) && slices.Contains(activeInbounds, v6Tag))
	default:
		return false
	}
}

func l4ClientTagForPort(prefix string, targetPort int) string {
	if targetPort == DefaultPublicPort {
		return prefix
	}
	return fmt.Sprintf("%s-p%d", prefix, targetPort)
}

// HasEntryInboundForChain reports whether activeInbounds contains the expected direct client entry listener.
func HasEntryInboundForChain(coreType string, activeInbounds []string, entryPort int, clientInboundTag string) bool {
	if normalizeCoreTypeDefault(coreType) == CoreTypeSingbox {
		return hasSingboxEntryInbound(activeInbounds, entryPort, clientInboundTag)
	}
	if tag := strings.TrimSpace(clientInboundTag); tag != "" {
		prefix := NamedInboundWireTagPrefix(tag)
		return slices.Contains(activeInbounds, prefix) ||
			slices.Contains(activeInbounds, prefix+"--v4") ||
			slices.Contains(activeInbounds, prefix+"--v6")
	}
	return HasEntryInboundForPort(activeInbounds, entryPort)
}

func hasSingboxEntryInbound(activeInbounds []string, entryPort int, clientInboundTag string) bool {
	if tag := strings.TrimSpace(clientInboundTag); tag != "" {
		prefix := NamedInboundWireTagPrefix(tag)
		return slices.Contains(activeInbounds, prefix) ||
			slices.Contains(activeInbounds, fmt.Sprintf("%s-p%d", prefix, entryPort)) ||
			hasTagWithPrefix(activeInbounds, prefix+"-p")
	}
	return slices.Contains(activeInbounds, "client-in") ||
		hasTagWithPrefix(activeInbounds, "client-in-")
}

func hasTagWithPrefix(activeInbounds []string, prefix string) bool {
	for _, inb := range activeInbounds {
		if strings.HasPrefix(inb, prefix) {
			return true
		}
	}
	return false
}

// HasEntryInboundForPort reports whether activeInbounds contains the primary Xray client listener for entryPort.
func HasEntryInboundForPort(activeInbounds []string, entryPort int) bool {
	if entryPort == 0 || entryPort == DefaultPublicPort {
		return slices.Contains(activeInbounds, "client") ||
			slices.Contains(activeInbounds, "client-v4") ||
			slices.Contains(activeInbounds, "client-v6")
	}
	dual := fmt.Sprintf("client-p%d", entryPort)
	v4 := fmt.Sprintf("client-p%d-v4", entryPort)
	v6 := fmt.Sprintf("client-p%d-v6", entryPort)
	return slices.Contains(activeInbounds, dual) ||
		slices.Contains(activeInbounds, v4) ||
		slices.Contains(activeInbounds, v6)
}

// HasTransitInboundForFamilyAndTag reports whether activeInbounds contains the transit listener for (family, transitInboundTag).
func HasTransitInboundForFamilyAndTag(activeInbounds []string, family, transitInboundTag string) bool {
	prefix := "transit"
	if trimmed := strings.TrimSpace(transitInboundTag); trimmed != "" {
		prefix = NamedTransitInboundWireTagPrefix(trimmed)
	}
	v4 := prefix + "-v4"
	v6 := prefix + "-v6"
	switch family {
	case "", TransitFamilyIPv4:
		return slices.Contains(activeInbounds, prefix) || slices.Contains(activeInbounds, v4)
	case TransitFamilyIPv6:
		return slices.Contains(activeInbounds, prefix) || slices.Contains(activeInbounds, v6)
	case TransitFamilyIPv6Prefer, TransitFamilyIPv4Prefer:
		return slices.Contains(activeInbounds, prefix) ||
			(slices.Contains(activeInbounds, v4) && slices.Contains(activeInbounds, v6))
	case TransitFamilyWG0:
		return slices.Contains(activeInbounds, "transit-wg") || slices.Contains(activeInbounds, "transit-wg-tcp")
	default:
		return false
	}
}

// ResolveEffectiveTransitTag resolves the effective transit inbound tag on nextNode for an edge
// arriving from prevCoreType (auto-selecting compatible named transit inbound for sing-box -> Xray).
func ResolveEffectiveTransitTag(prevCoreType string, nextNode NodeConfig, family, rawTag string) string {
	return ResolveEffectiveTransitTagWithResolver(prevCoreType, nextNode, family, rawTag, nil)
}

// ResolveEffectiveTransitTagWithResolver is like ResolveEffectiveTransitTag using an explicit CoreNodeParserResolver.
func ResolveEffectiveTransitTagWithResolver(prevCoreType string, nextNode NodeConfig, family, rawTag string, resolve CoreNodeParserResolver) string {
	trimmed := strings.TrimSpace(rawTag)
	if trimmed != "" ||
		normalizeCoreTypeDefault(prevCoreType) != CoreTypeSingbox ||
		normalizeCoreTypeDefault(nextNode.CoreType) != CoreTypeXray ||
		family == TransitFamilyWG0 {
		return trimmed
	}
	hints, err := ParseNodeCoreHintsWithResolver(nextNode, resolve)
	if err != nil {
		return trimmed
	}
	vn := CompiledNode{
		Cfg:                 nextNode,
		CoreType:            CoreTypeXray,
		Hints:               hints,
		TransitTransport:    FirstNonEmpty(hints.Transit.Transport, nextNode.TransitTransport, TransitTransportXHTTP),
		TransitSecurityMode: FirstNonEmpty(hints.Transit.SecurityMode, SecurityModeReality),
	}
	tin, err := resolveEffectiveNodeTransitInbound(CoreTypeSingbox, vn, family, trimmed, TransportDefaults{})
	if err != nil {
		return trimmed
	}
	return tin.Tag
}

type probeEdgeKey struct {
	nextNodeID                int64
	family                    string
	port                      int
	transitInboundTag         string
	fallbackTransitInboundTag string
	gatewayPath               string
}

// CollectOutgoingProbeTargets collects deduplicated outgoing transit / L4 probe targets for nodeID across chains.
func CollectOutgoingProbeTargets(nodeID int64, chains []ChainConfig, allNodes []NodeConfig) ([]TransitProbeEndpoint, bool) {
	return CollectOutgoingProbeTargetsWithResolver(nodeID, chains, allNodes, nil)
}

// CollectOutgoingProbeTargetsWithResolver is like CollectOutgoingProbeTargets using an explicit CoreNodeParserResolver.
func CollectOutgoingProbeTargetsWithResolver(nodeID int64, chains []ChainConfig, allNodes []NodeConfig, resolve CoreNodeParserResolver) ([]TransitProbeEndpoint, bool) {
	nodeByID := indexNodeConfigsByID(allNodes)
	seenEdges := make(map[probeEdgeKey]struct{})
	var targets []TransitProbeEndpoint

	for _, c := range chains {
		if !c.Enabled || c.EgressMode == ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		if !collectChainOutgoingProbeTargets(nodeID, c, nodeByID, seenEdges, &targets, resolve) {
			return nil, false
		}
	}
	return targets, true
}

func collectChainOutgoingProbeTargets(
	nodeID int64,
	c ChainConfig,
	nodeByID map[int64]NodeConfig,
	seenEdges map[probeEdgeKey]struct{},
	targets *[]TransitProbeEndpoint,
	resolve CoreNodeParserResolver,
) bool {
	hops := sortedChainHopsCopy(c.Hops)
	for i := 0; i < len(hops)-1; i++ {
		if !isNodeHop(hops[i]) || hops[i].NodeID != nodeID {
			continue
		}
		if !collectSingleOutgoingProbeEdge(c, hops, i, nodeByID, seenEdges, targets, resolve) {
			return false
		}
	}
	return true
}

func collectSingleOutgoingProbeEdge(
	c ChainConfig,
	hops []ChainHopConfig,
	startIdx int,
	nodeByID map[int64]NodeConfig,
	seenEdges map[probeEdgeKey]struct{},
	targets *[]TransitProbeEndpoint,
	resolve CoreNodeParserResolver,
) bool {
	gwIDs, gwHops, nextIdx, ok := scanFollowingGatewayChainHops(hops, startIdx)
	if !ok {
		return false
	}
	if nextIdx >= len(hops) {
		return true
	}
	nextHop := hops[nextIdx]
	if !isNodeHop(nextHop) || nextHop.NodeID <= 0 {
		return false
	}
	fam := effectiveProbeTransitFamily(nextHop.TransitFamily)
	if len(gwIDs) > 0 && fam == TransitFamilyWG0 {
		return false
	}
	nextNode, exists := nodeByID[nextHop.NodeID]
	if !exists || !nextNode.Enabled {
		return false
	}
	srcNode := nodeByID[hops[startIdx].NodeID]
	transitTag, fbTag, edgePort := resolveProbeEdgeMeta(srcNode, nextNode, fam, nextHop, c.EntryPort, c.ClientInboundTag, resolve)
	key := probeEdgeKey{
		nextNodeID:                nextHop.NodeID,
		family:                    fam,
		port:                      edgePort,
		transitInboundTag:         transitTag,
		fallbackTransitInboundTag: fbTag,
		gatewayPath:               formatGatewayPathIDs(gwIDs),
	}
	if _, dup := seenEdges[key]; dup {
		return true
	}
	seenEdges[key] = struct{}{}

	target, appendTarget, ok := resolveOutgoingProbeEndpoint(c.ID, c.EntryPort, c.ClientInboundTag, srcNode, nextNode, fam, transitTag, fbTag, gwHops, resolve)
	if !ok {
		return false
	}
	if appendTarget {
		stampProbeEndpointMeta(&target, c.ID, srcNode.ID, key.gatewayPath, gwHops)
		if target.TargetNodeName == "" {
			target.TargetNodeName = nextNode.Name
		}
		*targets = append(*targets, target)
	}
	return true
}

func resolveProbeEdgeMeta(
	srcNode, nextNode NodeConfig,
	fam string,
	nextHop ChainHopConfig,
	entryPort int,
	clientInboundTag string,
	resolve CoreNodeParserResolver,
) (string, string, int) {
	srcCore := normalizeCoreTypeDefault(srcNode.CoreType)
	transitTag := ResolveEffectiveTransitTagWithResolver(srcCore, nextNode, fam, nextHop.TransitInboundTag, resolve)
	if srcCore == CoreTypeHAProxy {
		return transitTag, "", ResolveL4ProbePortWithResolver(entryPort, clientInboundTag, nextNode, resolve)
	}
	fbTag := ""
	if fam != TransitFamilyWG0 {
		fbTag = strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	}
	return transitTag, fbTag, ResolveHopProbePortWithResolver(nextNode, transitTag, fam, resolve)
}

// ResolveHopProbePort resolves the effective probe port for a transit hop key.
func ResolveHopProbePort(nextNode NodeConfig, transitInboundTag, family string) int {
	return ResolveHopProbePortWithResolver(nextNode, transitInboundTag, family, nil)
}

// ResolveHopProbePortWithResolver is like ResolveHopProbePort using an explicit CoreNodeParserResolver.
func ResolveHopProbePortWithResolver(nextNode NodeConfig, transitInboundTag, family string, resolve CoreNodeParserResolver) int {
	if target, need, ok := ResolveHopProbeEndpointWithResolver(nextNode, transitInboundTag, PrimaryTransitFamily(family), resolve); ok && need {
		return target.Port
	}
	if nextNode.TransitPort > 0 {
		return nextNode.TransitPort
	}
	return DefaultTransitPort
}

func stampProbeEndpointMeta(target *TransitProbeEndpoint, chainID, fromNodeID int64, gatewayPath string, gwHops []ChainHopConfig) {
	target.ChainID = chainID
	target.FromNodeID = fromNodeID
	target.GatewayPath = gatewayPath
	if len(gwHops) > 0 {
		target.GatewayHops = append([]ChainHopConfig(nil), gwHops...)
	}
	if target.Fallback != nil {
		stampProbeEndpointMeta(target.Fallback, chainID, fromNodeID, gatewayPath, gwHops)
	}
	for i := range target.ExtraFallbacks {
		stampProbeEndpointMeta(&target.ExtraFallbacks[i], chainID, fromNodeID, gatewayPath, gwHops)
	}
}

func resolveOutgoingProbeEndpoint(
	chainID int64,
	entryPort int,
	clientInboundTag string,
	srcNode, nextNode NodeConfig,
	fam, transitTag, fbTag string,
	gwHops []ChainHopConfig,
	resolve CoreNodeParserResolver,
) (TransitProbeEndpoint, bool, bool) {
	if normalizeCoreTypeDefault(srcNode.CoreType) == CoreTypeHAProxy {
		if len(gwHops) > 0 {
			return TransitProbeEndpoint{}, false, false
		}
		if IsPreferTransitFamily(fam) {
			return buildPreferL4ProbeEndpoint(entryPort, clientInboundTag, nextNode, fam, resolve)
		}
		target, ok := buildL4ProbeEndpoint(entryPort, clientInboundTag, nextNode, fam, resolve)
		return target, ok, ok
	}
	if fbTag != "" {
		return buildFallbackInboundProbeEndpoint(nextNode, transitTag, fbTag, fam, resolve)
	}
	if IsPreferTransitFamily(fam) {
		return buildPreferHopProbeEndpoint(nextNode, transitTag, fam, resolve)
	}
	_ = chainID
	return ResolveHopProbeEndpointWithResolver(nextNode, transitTag, fam, resolve)
}

func buildFallbackInboundProbeEndpoint(
	nextNode NodeConfig,
	primaryTag, fallbackTag, fam string,
	resolve CoreNodeParserResolver,
) (TransitProbeEndpoint, bool, bool) {
	if IsPreferTransitFamily(fam) {
		primary, need, ok := buildPreferHopProbeEndpoint(nextNode, primaryTag, fam, resolve)
		if !ok || !need || primary.Fallback == nil {
			return TransitProbeEndpoint{}, false, false
		}
		backup, needFB, okFB := ResolveHopProbeEndpointWithResolver(nextNode, fallbackTag, TransitFamilyIPv4, resolve)
		if !okFB || !needFB {
			return TransitProbeEndpoint{}, false, false
		}
		backup.Label = fallbackTag
		primary.Label = primary.PrimaryFamily
		primary.Fallback.Label = primary.FallbackFamily
		primary.ExtraFallbacks = []TransitProbeEndpoint{backup}
		return primary, true, true
	}
	primary, need1, ok1 := ResolveHopProbeEndpointWithResolver(nextNode, primaryTag, fam, resolve)
	backup, need2, ok2 := ResolveHopProbeEndpointWithResolver(nextNode, fallbackTag, fam, resolve)
	if !ok1 || !ok2 || !need1 || !need2 {
		return TransitProbeEndpoint{}, false, false
	}
	primary.Label = FirstNonEmpty(primaryTag, "primary")
	backup.Label = fallbackTag
	primary.Fallback = &backup
	primary.PrimaryFamily = primary.Label
	primary.FallbackFamily = backup.Label
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

func buildPreferL4ProbeEndpoint(entryPort int, clientInboundTag string, nextNode NodeConfig, fam string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool, bool) {
	primaryFam := PrimaryTransitFamily(fam)
	fallbackFam := FallbackTransitFamily(fam)
	primary, ok1 := buildL4ProbeEndpoint(entryPort, clientInboundTag, nextNode, primaryFam, resolve)
	fallback, ok2 := buildL4ProbeEndpoint(entryPort, clientInboundTag, nextNode, fallbackFam, resolve)
	if !ok1 || !ok2 {
		return TransitProbeEndpoint{}, false, false
	}
	primary.Fallback = &fallback
	primary.PrimaryFamily = primaryFam
	primary.FallbackFamily = fallbackFam
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

func buildL4ProbeEndpoint(entryPort int, clientInboundTag string, nextNode NodeConfig, family string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool) {
	ip := haproxyEdgeTargetAddr(nextNode, family)
	if ip == "" {
		return TransitProbeEndpoint{}, false
	}
	return TransitProbeEndpoint{
		IP:      ip,
		Port:    ResolveL4ProbePortWithResolver(entryPort, clientInboundTag, nextNode, resolve),
		TCPOnly: true,
	}, true
}

func buildPreferHopProbeEndpoint(nextNode NodeConfig, transitInboundTag, fam string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool, bool) {
	primaryFam := PrimaryTransitFamily(fam)
	fallbackFam := FallbackTransitFamily(fam)
	primary, need1, ok1 := ResolveHopProbeEndpointWithResolver(nextNode, transitInboundTag, primaryFam, resolve)
	fallback, need2, ok2 := ResolveHopProbeEndpointWithResolver(nextNode, transitInboundTag, fallbackFam, resolve)
	if !ok1 || !ok2 || !need1 || !need2 {
		return TransitProbeEndpoint{}, false, false
	}
	primary.Fallback = &fallback
	primary.PrimaryFamily = primaryFam
	primary.FallbackFamily = fallbackFam
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

// ResolveHopProbeEndpoint resolves the probe target for a single transit hop to nextNode.
func ResolveHopProbeEndpoint(nextNode NodeConfig, transitInboundTag, family string) (TransitProbeEndpoint, bool, bool) {
	return ResolveHopProbeEndpointWithResolver(nextNode, transitInboundTag, family, nil)
}

// ResolveHopProbeEndpointWithResolver is like ResolveHopProbeEndpoint using an explicit CoreNodeParserResolver.
func ResolveHopProbeEndpointWithResolver(nextNode NodeConfig, transitInboundTag, family string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool, bool) {
	tag := strings.TrimSpace(transitInboundTag)
	if tag != "" {
		return resolveNamedHopProbeEndpoint(nextNode, tag, family, resolve)
	}
	ct := normalizeCoreTypeDefault(nextNode.CoreType)
	if ct == CoreTypeSingbox {
		return resolveSingboxPrimaryHopProbeEndpoint(nextNode, family, resolve)
	}
	hints, err := ParseNodeCoreHintsWithResolver(nextNode, resolve)
	if err != nil {
		return TransitProbeEndpoint{}, false, false
	}
	transitPort := nextNode.TransitPort
	if hints.Transit.Port > 0 {
		transitPort = hints.Transit.Port
	}
	if transitPort == 0 {
		transitPort = DefaultTransitPort
	}
	if transitPort < 1 || transitPort > 65535 {
		return TransitProbeEndpoint{}, false, false
	}
	if family == TransitFamilyWG0 {
		ip := strings.TrimSpace(nextNode.WGIP)
		if ip == "" {
			return TransitProbeEndpoint{}, false, false
		}
		return TransitProbeEndpoint{IP: ip, Port: transitPort, TCPOnly: true}, true, true
	}
	return buildPublicHopProbeEndpoint(nextNode, hints.Transit.SecurityMode, hints.Transit.TLS.CDNHost, hints.Transit.TLS.CDNPort, hints.Transit.TLS.SNI, hints.RealitySNI, hints.Transit.TLS.ALPN, transitPort, family)
}

func resolveSingboxPrimaryHopProbeEndpoint(nextNode NodeConfig, family string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool, bool) {
	hints, err := ParseNodeCoreHintsWithResolver(nextNode, resolve)
	if err != nil {
		return TransitProbeEndpoint{}, false, false
	}
	port := hints.Transit.Port
	if port == 0 {
		port = DefaultTransitPort
	}
	if port < 1 || port > 65535 {
		return TransitProbeEndpoint{}, false, false
	}
	if family == TransitFamilyWG0 {
		ip := strings.TrimSpace(nextNode.WGIP)
		if ip == "" {
			return TransitProbeEndpoint{}, false, false
		}
		return TransitProbeEndpoint{IP: ip, Port: port, TCPOnly: true}, true, true
	}
	sni := strings.TrimSpace(nextNode.RealitySNI)
	if sni == "" {
		return TransitProbeEndpoint{}, false, false
	}
	target := TransitProbeEndpoint{Port: port, SNI: sni}
	if !populateHopProbeAddr(&target, nextNode, "", SecurityModeReality, family) {
		return TransitProbeEndpoint{}, false, false
	}
	return target, true, true
}

func resolveNamedHopProbeEndpoint(nextNode NodeConfig, tag, family string, resolve CoreNodeParserResolver) (TransitProbeEndpoint, bool, bool) {
	if family == TransitFamilyWG0 {
		return TransitProbeEndpoint{}, false, false
	}
	hints, err := ParseNodeCoreHintsWithResolver(nextNode, resolve)
	if err != nil {
		return TransitProbeEndpoint{}, false, false
	}
	vn := CompiledNode{
		Cfg:                 nextNode,
		CoreType:            normalizeCoreTypeDefault(nextNode.CoreType),
		Hints:               hints,
		TransitSecurityMode: FirstNonEmpty(hints.Transit.SecurityMode, SecurityModeReality),
	}
	tin, err := ResolveNodeTransitInbound(vn, tag, TransportDefaults{})
	if err != nil || !tin.Enabled {
		return TransitProbeEndpoint{}, false, false
	}
	secMode := FirstNonEmpty(tin.SecurityMode, SecurityModeReality)
	return buildPublicHopProbeEndpoint(nextNode, secMode, tin.CDNHost, tin.CDNPort, tin.TLSSNI, tin.RealitySNI, tin.TLSALPN, tin.Port, family)
}

func buildPublicHopProbeEndpoint(
	nextNode NodeConfig,
	secMode, cdnHost string,
	cdnPort int,
	tlsSNI, realitySNI string,
	alpn []string,
	transitPort int,
	family string,
) (TransitProbeEndpoint, bool, bool) {
	secMode = strings.ToLower(strings.TrimSpace(secMode))
	if secMode == "" {
		secMode = SecurityModeReality
	}
	port := transitPort
	if cdnPort > 0 {
		port = cdnPort
	} else if secMode == SecurityModeNone {
		port = DefaultPublicPort
	}
	if port < 1 || port > 65535 {
		return TransitProbeEndpoint{}, false, false
	}

	sni := resolveHopProbeSNI(nextNode, secMode, cdnHost, tlsSNI, realitySNI)
	if sni == "" {
		return TransitProbeEndpoint{}, false, false
	}

	target := TransitProbeEndpoint{
		Port: port,
		SNI:  sni,
		ALPN: append([]string(nil), alpn...),
	}
	if !populateHopProbeAddr(&target, nextNode, cdnHost, secMode, family) {
		return TransitProbeEndpoint{}, false, false
	}
	return target, true, true
}

func resolveHopProbeSNI(nextNode NodeConfig, secMode, cdnHost, tlsSNI, realitySNI string) string {
	if secMode == SecurityModeTLS || secMode == SecurityModeNone {
		cdnHost = strings.TrimSpace(cdnHost)
		cdnDomain := ""
		if cdnHost != "" && !IsPublicEndpointIP(cdnHost) {
			cdnDomain = strings.ToLower(cdnHost)
		}
		return FirstNonEmpty(
			strings.ToLower(strings.TrimSpace(tlsSNI)),
			strings.ToLower(strings.TrimSpace(nextNode.PublicDomain)),
			cdnDomain,
		)
	}
	return FirstNonEmpty(strings.TrimSpace(realitySNI), strings.TrimSpace(nextNode.RealitySNI))
}

func populateHopProbeAddr(target *TransitProbeEndpoint, nextNode NodeConfig, cdnHost, secMode, family string) bool {
	if family != TransitFamilyIPv4 && family != TransitFamilyIPv6 {
		return false
	}
	cdnHost = strings.TrimSpace(cdnHost)
	if cdnHost != "" {
		if addr, err := netip.ParseAddr(cdnHost); err == nil {
			addr = addr.Unmap()
			if (family == TransitFamilyIPv4 && !addr.Is4()) || (family == TransitFamilyIPv6 && !addr.Is6()) {
				return false
			}
			target.IP = addr.String()
			return true
		}
		target.Host = cdnHost
		target.TargetFamily = family
		return true
	}
	if secMode == SecurityModeNone {
		domain := strings.TrimSpace(nextNode.PublicDomain)
		if domain == "" {
			return false
		}
		target.Host = domain
		target.TargetFamily = family
		return true
	}
	ip := strings.TrimSpace(nextNode.PublicIPv4)
	if family == TransitFamilyIPv6 {
		ip = strings.TrimSpace(nextNode.PublicIPv6)
	}
	if ip == "" {
		return false
	}
	target.IP = ip
	return true
}

func indexNodeConfigsByID(nodes []NodeConfig) map[int64]NodeConfig {
	out := make(map[int64]NodeConfig, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func sortedChainHopsCopy(raw []ChainHopConfig) []ChainHopConfig {
	hops := make([]ChainHopConfig, len(raw))
	copy(hops, raw)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	return hops
}

func isNodeHop(h ChainHopConfig) bool {
	return h.Kind == "" || h.Kind == ChainHopKindNode
}

func prevHopNodeCoreType(hops []ChainHopConfig, idx int, nodeByID map[int64]NodeConfig) string {
	if idx <= 0 || !isNodeHop(hops[idx-1]) {
		return ""
	}
	prevNode, ok := nodeByID[hops[idx-1].NodeID]
	if !ok {
		return ""
	}
	return normalizeCoreTypeDefault(prevNode.CoreType)
}

func scanFollowingGatewayChainHops(hops []ChainHopConfig, startIdx int) ([]int64, []ChainHopConfig, int, bool) {
	var gwIDs []int64
	var gwHops []ChainHopConfig
	j := startIdx + 1
	for j < len(hops) && hops[j].Kind == ChainHopKindGateway {
		if hops[j].GatewayID <= 0 {
			return nil, nil, 0, false
		}
		gwIDs = append(gwIDs, hops[j].GatewayID)
		gwHops = append(gwHops, hops[j])
		j++
	}
	return gwIDs, gwHops, j, true
}

func formatGatewayPathIDs(gwIDs []int64) string {
	if len(gwIDs) == 0 {
		return ""
	}
	var b strings.Builder
	for i, id := range gwIDs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	return b.String()
}

func effectiveProbeTransitFamily(fam string) string {
	if fam == "" {
		return TransitFamilyIPv4
	}
	return fam
}

func normalizeCoreTypeDefault(raw string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if ct == "" {
		return CoreTypeXray
	}
	return ct
}

func normalizeConfigModeDefault(raw string) string {
	cm := strings.ToLower(strings.TrimSpace(raw))
	if cm == "" {
		return ConfigModeManaged
	}
	return cm
}
