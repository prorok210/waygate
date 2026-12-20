package xray

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
)

// FormatChainUserEmail formats a subscription's Xray user email for a specific chain entry hop
// ("<xrayEmail>#c<chainID>") so traffic counters are attributed per-chain without double counting.
func FormatChainUserEmail(xrayEmail string, chainID int64) string {
	return fmt.Sprintf("%s#c%d", xrayEmail, chainID)
}

// ParseChainUserEmail splits a chain-scoped Xray user email ("<baseEmail>#c<chainID>")
// back into its base subscription email and positive chain ID.
func ParseChainUserEmail(email string) (baseEmail string, chainID int64, ok bool) {
	idx := strings.LastIndex(email, "#c")
	if idx <= 0 {
		return "", 0, false
	}
	idStr := email[idx+2:]
	if len(idStr) == 0 || idStr[0] < '1' || idStr[0] > '9' {
		return "", 0, false
	}
	for i := 0; i < len(idStr); i++ {
		if idStr[i] < '0' || idStr[i] > '9' {
			return "", 0, false
		}
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return email[:idx], id, true
}

// TopologicalNodeOrder returns nodes ordered in reverse topological order across enabled
// non-blackhole chains: downstream hops with higher hop_order appear before upstream hops,
// with ties broken deterministically by Name ASC, ID ASC.
func TopologicalNodeOrder(nodes []NodeConfig, chains []ChainConfig) []NodeConfig {
	n := len(nodes)
	if n == 0 {
		return nil
	}

	adj, inDegree := buildReverseTopoGraph(nodes, chains)
	cmpIdx := func(a, b int) bool {
		if nodes[a].Name != nodes[b].Name {
			return nodes[a].Name < nodes[b].Name
		}
		return nodes[a].ID < nodes[b].ID
	}

	used := make([]bool, n)
	ready := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if inDegree[i] == 0 {
			ready = append(ready, i)
		}
	}

	out := make([]NodeConfig, 0, n)
	for len(out) < n {
		if len(ready) == 0 {
			ready = append(ready, pickCycleBreakerNode(used, inDegree, cmpIdx))
		}
		sort.Slice(ready, func(i, j int) bool { return cmpIdx(ready[i], ready[j]) })
		cur := ready[0]
		ready = ready[1:]
		if used[cur] {
			continue
		}
		used[cur] = true
		out = append(out, nodes[cur])

		for next := range adj[cur] {
			if !used[next] {
				inDegree[next]--
				if inDegree[next] == 0 {
					ready = append(ready, next)
				}
			}
		}
	}
	return out
}

func buildReverseTopoGraph(nodes []NodeConfig, chains []ChainConfig) ([]map[int]struct{}, []int) {
	n := len(nodes)
	idxByNodeID := make(map[int64]int, n)
	for i, nd := range nodes {
		if nd.ID > 0 {
			if _, exists := idxByNodeID[nd.ID]; !exists {
				idxByNodeID[nd.ID] = i
			}
		}
	}

	adj := make([]map[int]struct{}, n)
	inDegree := make([]int, n)
	for i := range adj {
		adj[i] = make(map[int]struct{})
	}

	for _, c := range chains {
		if !c.Enabled || c.EgressMode == ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		addChainReverseEdges(c.Hops, idxByNodeID, adj, inDegree)
	}
	return adj, inDegree
}

func addChainReverseEdges(rawHops []ChainHopConfig, idxByNodeID map[int64]int, adj []map[int]struct{}, inDegree []int) {
	hops := make([]ChainHopConfig, len(rawHops))
	copy(hops, rawHops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})

	// Filter to non-gateway hops in HopOrder (preserving -1 for missing managed node IDs)
	// so intermediate gateway hops do not break reverse-topological edges between consecutive managed nodes.
	nodeIndices := make([]int, 0, len(hops))
	for _, h := range hops {
		if h.Kind == ChainHopKindGateway {
			continue
		}
		if idx, ok := idxByNodeID[h.NodeID]; ok {
			nodeIndices = append(nodeIndices, idx)
		} else {
			nodeIndices = append(nodeIndices, -1)
		}
	}
	for i := 0; i < len(nodeIndices)-1; i++ {
		upIdx, downIdx := nodeIndices[i], nodeIndices[i+1]
		if upIdx < 0 || downIdx < 0 || upIdx == downIdx {
			continue
		}
		if _, exists := adj[downIdx][upIdx]; !exists {
			adj[downIdx][upIdx] = struct{}{}
			inDegree[upIdx]++
		}
	}
}

func pickCycleBreakerNode(used []bool, inDegree []int, cmpIdx func(a, b int) bool) int {
	best := -1
	for i := range used {
		if used[i] {
			continue
		}
		if best == -1 || inDegree[i] < inDegree[best] || (inDegree[i] == inDegree[best] && cmpIdx(i, best)) {
			best = i
		}
	}
	return best
}

// ComputeNodeChainRoutingSig computes a deterministic signature covering the secondary-chain
// user lists on multi-chain (node, port) pairs for nodeName. Changes to secondary-chain user
// lists alter Xray routing.rules and therefore require a node restart instead of live user sync.
func ComputeNodeChainRoutingSig(state ClusterState, nodeName string) string {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil || !node.Enabled {
		return ""
	}
	compiled, err := compileClusterChains(state, false)
	if err != nil {
		return ""
	}
	vn := compiled.nodesByID[node.ID]
	if vn.coreType == CoreTypeHAProxy || vn.coreType == CoreTypeNone {
		return ""
	}

	groups, err := resolveNodeClientGroups(vn, compiled.chains, compiled.nodesByID)
	if err != nil || len(groups) == 0 {
		return ""
	}

	var b strings.Builder
	for _, g := range groups {
		if len(g.chains) <= 1 {
			continue
		}
		// Chains #2..K (index 1..) generate per-User routing rules when they have active users.
		for _, c := range g.chains[1:] {
			users := compiled.usersByChain[c.cfg.ID]
			if len(users) == 0 {
				continue
			}
			appendChainRoutingSig(&b, g.key, c, users)
		}
	}
	return b.String()
}

func appendChainRoutingSig(b *strings.Builder, key clientGroupKey, c validatedChain, users []VLESSClient) {
	target := clientChainTarget(c).sigValue()
	fmt.Fprintf(b, "%s:%t:%d:%s:%t:%d:%s:%s:%d:", key.inboundTag, key.isL4, key.port, key.family, key.acceptProxy, c.cfg.ID, target, c.cfg.EgressMode, c.cfg.GatewayID)
	if c.cfg.EgressMode == ChainModeGateway && c.cfg.GatewayID <= 0 && len(bytes.TrimSpace(c.cfg.GatewayOutbound)) > 0 {
		b.WriteString(gatewayOutboundSigHash("egress-sig", c.cfg.GatewayOutbound))
		b.WriteByte(':')
	}
	for _, h := range c.hops {
		fmt.Fprintf(b, "%d:%s:%d:%d:%s:%s:%s:", h.HopOrder, h.Kind, h.NodeID, h.GatewayID, h.TransitFamily, h.TransitInboundTag, h.FallbackTransitInboundTag)
		if h.Kind == ChainHopKindGateway && h.GatewayID <= 0 && len(bytes.TrimSpace(h.GatewayOutbound)) > 0 {
			b.WriteString(gatewayOutboundSigHash("gw-sig", h.GatewayOutbound))
			b.WriteByte(':')
		}
	}
	for _, u := range users {
		fmt.Fprintf(b, "%d:%s;", len(u.Email), u.Email)
	}
}

func gatewayOutboundSigHash(tag string, raw json.RawMessage) string {
	canonical, err := canonicalizeUpstreamOutbound(tag, raw)
	if err != nil {
		canonical = bytes.TrimSpace(raw)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

type validatedNode struct {
	cfg                  NodeConfig
	coreType             string
	hints                parsedNodeHints
	hasV4                bool
	hasV6                bool
	securityMode         string
	clientTransport      string
	transitTransport     string
	transitSecurityMode  string
	fingerprint          string
	spiderX              string
	domainStrategy       string
	sniffingMode         string
	sniffingDestOverride []string
	blockPrivateIPs      string
	transitXMux          *XHTTPXMuxSettings
	transitKeepAlive     *int
}

type validatedChain struct {
	cfg            ChainConfig
	hops           []ChainHopConfig // sorted by HopOrder 0..len-1
	terminatingIdx int              // index of first hop with client termination capability
	inbound        resolvedClientInbound
}

type compiledCluster struct {
	nodesByID    map[int64]validatedNode
	chains       []validatedChain // enabled, non-blackhole chains sorted by ID ASC
	usersByChain map[int64][]VLESSClient
	defaults     transportDefaults
}

func validateNodeRecord(n NodeConfig) (validatedNode, error) {
	coreType, err := NormalizeCoreType(n.CoreType)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if !n.Enabled || coreType == CoreTypeNone {
		return validatedNode{cfg: n, coreType: coreType}, nil
	}
	hints, err := parseNodeCoreHints(n)
	if err != nil {
		return validatedNode{}, err
	}
	hasV4, hasV6, err := validateOptionalNodeIPs(n)
	if err != nil {
		return validatedNode{}, err
	}
	if err := ValidateWGIP(n.WGIP); err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	vn := validatedNode{
		cfg:      n,
		coreType: coreType,
		hints:    hints,
		hasV4:    hasV4,
		hasV6:    hasV6,
	}
	if coreType == CoreTypeHAProxy {
		return vn, nil
	}
	if coreType == CoreTypeSingbox {
		return validateSingboxNodeFields(vn)
	}
	return validateXrayNodeFields(vn)
}

func validateXrayNodeFields(vn validatedNode) (validatedNode, error) {
	n := vn.cfg
	hints := vn.hints
	ct, tt, err := resolveValidatedXrayTransports(n, hints)
	if err != nil {
		return validatedNode{}, err
	}
	fp, spx, err := resolveValidatedXrayClientParams(n, hints)
	if err != nil {
		return validatedNode{}, err
	}
	secMode := firstSubNonEmpty(hints.securityMode, SecurityModeReality)
	tSecMode := firstSubNonEmpty(hints.transitSecurityMode, SecurityModeReality)
	if err := validateXrayNodeSecurityCombos(n.Name, ct, tt, secMode, tSecMode, hints.xhttpDownload, hints.primaryInboundEnabled); err != nil {
		return validatedNode{}, err
	}
	vn.securityMode = secMode
	vn.clientTransport = ct
	vn.transitTransport = tt
	vn.transitSecurityMode = tSecMode
	vn.fingerprint = fp
	vn.spiderX = spx
	return validateXrayNodePolicyFields(vn)
}

func resolveValidatedXrayTransports(n NodeConfig, hints parsedNodeHints) (ct, tt string, err error) {
	ct, err = NormalizeClientTransport(n.ClientTransport)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.clientTransport != "" {
		ct = hints.clientTransport
	}
	tt, err = NormalizeTransitTransport(n.TransitTransport)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.transitTransport != "" {
		tt = hints.transitTransport
	}
	return ct, tt, nil
}

func resolveValidatedXrayClientParams(n NodeConfig, hints parsedNodeHints) (fp, spx string, err error) {
	fp, err = NormalizeFingerprint(n.Fingerprint)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.fingerprint != "" {
		fp = hints.fingerprint
	}
	spx, err = NormalizeSpiderX(n.SpiderX)
	if err != nil {
		return "", "", fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.spiderX != "" {
		spx = hints.spiderX
	}
	return fp, spx, nil
}

func validateXrayNodeSecurityCombos(
	nodeName, ct, tt, secMode, tSecMode string,
	dl *parsedXHTTPDownload,
	primaryEnabled bool,
) error {
	if primaryEnabled && secMode == SecurityModeNone && ct == ClientTransportVision {
		return fmt.Errorf("xray: node %q cannot use client_transport %q with security_mode %q", nodeName, ct, secMode)
	}
	if tSecMode == SecurityModeNone && tt == TransitTransportVision {
		return fmt.Errorf("xray: node %q cannot use transit_transport %q with transit_security_mode %q", nodeName, tt, tSecMode)
	}
	if primaryEnabled && dl != nil && dl.enabled && ct != ClientTransportXHTTP {
		return fmt.Errorf("xray: node %q xhttp_download requires client_transport %q (got %q)", nodeName, ClientTransportXHTTP, ct)
	}
	return nil
}

func validateXrayNodePolicyFields(vn validatedNode) (validatedNode, error) {
	n := vn.cfg
	hints := vn.hints
	ds, err := NormalizeDomainStrategy(n.DomainStrategy)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	sm, err := NormalizeSniffingMode(n.SniffingMode)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	sdo, err := NormalizeSniffingDestOverride(n.SniffingDestOverride)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	bpi, err := NormalizeBlockPrivateIPs(n.BlockPrivateIPs)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	xmux, err := NormalizeXHTTPXMux(n.TransitXHTTPXMux)
	if err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	if hints.transitXMux != nil {
		xmux = hints.transitXMux
	}
	if err := ValidateTransitTCPKeepAliveInterval(n.TransitTCPKeepAliveInterval); err != nil {
		return validatedNode{}, fmt.Errorf("xray: node %q: %w", n.Name, err)
	}
	var kaPtr *int
	if n.TransitTCPKeepAliveInterval != nil {
		v := *n.TransitTCPKeepAliveInterval
		kaPtr = &v
	} else if hints.tcpKeepAlive != nil {
		v := *hints.tcpKeepAlive
		kaPtr = &v
	}
	vn.domainStrategy = ds
	vn.sniffingMode = sm
	vn.sniffingDestOverride = sdo
	vn.blockPrivateIPs = bpi
	vn.transitXMux = xmux
	vn.transitKeepAlive = kaPtr
	return vn, nil
}

func compileClusterChains(state ClusterState, requireGatewayOutbound bool) (compiledCluster, error) {
	td, err := resolveTransportDefaults(state)
	if err != nil {
		return compiledCluster{}, err
	}

	nodesByID := make(map[int64]validatedNode, len(state.Nodes))
	for _, n := range state.Nodes {
		if n.ID <= 0 {
			return compiledCluster{}, fmt.Errorf("xray: node %q has invalid id %d", n.Name, n.ID)
		}
		if _, dup := nodesByID[n.ID]; dup {
			return compiledCluster{}, fmt.Errorf("xray: duplicate node id %d", n.ID)
		}
		vn, err := validateNodeRecord(n)
		if err != nil {
			return compiledCluster{}, err
		}
		nodesByID[n.ID] = vn
	}

	activeChains, activeChainIDs, err := validateEnabledChains(state.Chains, nodesByID, td, requireGatewayOutbound)
	if err != nil {
		return compiledCluster{}, err
	}

	usersByChain, err := collectActiveChainBindings(state.Bindings, activeChainIDs)
	if err != nil {
		return compiledCluster{}, err
	}

	return compiledCluster{
		nodesByID:    nodesByID,
		chains:       activeChains,
		usersByChain: usersByChain,
		defaults:     td,
	}, nil
}

func validateEnabledChains(rawChains []ChainConfig, nodesByID map[int64]validatedNode, td transportDefaults, requireGatewayOutbound bool) ([]validatedChain, map[int64]struct{}, error) {
	seenChainIDs := make(map[int64]struct{}, len(rawChains))
	activeChainIDs := make(map[int64]struct{}, len(rawChains))
	var activeChains []validatedChain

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

		vc, err := validateActiveChain(c, nodesByID, td, requireGatewayOutbound)
		if err != nil {
			return nil, nil, err
		}
		activeChainIDs[c.ID] = struct{}{}
		activeChains = append(activeChains, vc)
	}

	sort.Slice(activeChains, func(i, j int) bool {
		return activeChains[i].cfg.ID < activeChains[j].cfg.ID
	})
	return activeChains, activeChainIDs, nil
}

func validateActiveChain(c ChainConfig, nodesByID map[int64]validatedNode, td transportDefaults, requireGatewayOutbound bool) (validatedChain, error) {
	if c.EntryPort < 0 || c.EntryPort > 65535 {
		return validatedChain{}, fmt.Errorf("xray: chain %d has invalid entry_port %d", c.ID, c.EntryPort)
	}
	if len(c.Hops) < 1 || len(c.Hops) > MaxChainHops {
		return validatedChain{}, fmt.Errorf("xray: chain %d must have 1..%d hops (got %d)", c.ID, MaxChainHops, len(c.Hops))
	}

	hops := make([]ChainHopConfig, len(c.Hops))
	copy(hops, c.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})

	seenNodes := make(map[int64]struct{}, len(hops))
	seenGateways := make(map[int64]int, len(hops))
	var prevHop *ChainHopConfig
	for i := range hops {
		if i > 0 {
			prevHop = &hops[i-1]
		}
		if err := validateChainHopEntry(c.ID, i, len(hops), prevHop, &hops[i], seenNodes, seenGateways, nodesByID, td, requireGatewayOutbound); err != nil {
			return validatedChain{}, err
		}
	}

	terminatingIdx, inb, err := resolveAndValidateL4Topology(c, hops, nodesByID, td)
	if err != nil {
		return validatedChain{}, err
	}
	if err := validateChainEntryReachabilityAndPort(c, hops, terminatingIdx, nodesByID, inb); err != nil {
		return validatedChain{}, err
	}
	if err := validateChainEgressConfig(c, seenGateways, requireGatewayOutbound); err != nil {
		return validatedChain{}, err
	}

	return validatedChain{cfg: c, hops: hops, terminatingIdx: terminatingIdx, inbound: inb}, nil
}

func resolveAndValidateL4Topology(c ChainConfig, hops []ChainHopConfig, nodesByID map[int64]validatedNode, td transportDefaults) (int, resolvedClientInbound, error) {
	terminatingIdx := -1
	for i, h := range hops {
		if h.Kind == ChainHopKindNode && CoreSupportsClientTermination(nodesByID[h.NodeID].coreType) {
			terminatingIdx = i
			break
		}
	}
	if terminatingIdx == -1 {
		return -1, resolvedClientInbound{}, fmt.Errorf("xray: chain %d has no client-terminating hop", c.ID)
	}
	termVN := nodesByID[hops[terminatingIdx].NodeID]
	inb, err := resolveNodeClientInbound(termVN, c.ClientInboundTag, td)
	if err != nil {
		return -1, resolvedClientInbound{}, fmt.Errorf("xray: chain %d: %w", c.ID, err)
	}
	if !inb.enabled {
		return -1, resolvedClientInbound{}, fmt.Errorf("xray: chain %d references disabled client_inbound %q on node %q", c.ID, inb.tag, termVN.cfg.Name)
	}

	for i, h := range hops {
		if h.Kind != ChainHopKindNode {
			continue
		}
		if err := validateL4ChainHop(c.ID, i, terminatingIdx, h, hops, nodesByID, inb, td); err != nil {
			return -1, resolvedClientInbound{}, err
		}
	}
	return terminatingIdx, inb, nil
}

func validateChainEntryReachabilityAndPort(
	c ChainConfig,
	hops []ChainHopConfig,
	terminatingIdx int,
	nodesByID map[int64]validatedNode,
	inb resolvedClientInbound,
) error {
	entryVN := nodesByID[hops[0].NodeID]
	if !entryVN.hasV4 && !entryVN.hasV6 {
		hasNoneExternalHost := terminatingIdx == 0 && inb.securityMode == SecurityModeNone && (inb.cdnHost != "" || strings.TrimSpace(entryVN.cfg.PublicDomain) != "")
		if !hasNoneExternalHost {
			return fmt.Errorf("xray: chain %d hop 0 node %q must have at least one public IPv4 or IPv6 address", c.ID, entryVN.cfg.Name)
		}
	}
	if terminatingIdx != 0 {
		if inb.tag == "" {
			return validateL4PrimaryTargetPortCollision(c, nodesByID[hops[terminatingIdx].NodeID])
		}
		return nil
	}
	if inb.tag != "" {
		if c.EntryPort != 0 && (entryVN.coreType != CoreTypeSingbox || c.ClientInboundTag != "" || c.EntryPort != inb.port) {
			return fmt.Errorf("xray: chain %d entry_port must be 0 when targeting named client_inbound %q directly (the inbound controls port %d)", c.ID, inb.tag, inb.port)
		}
		return nil
	}
	if err := validateSNIMuxEntryPort(c.ID, c.EntryPort, entryVN.cfg); err != nil {
		return err
	}
	return validateDirectPrimaryPortCollision(c, entryVN)
}

func validateL4PrimaryTargetPortCollision(c ChainConfig, termVN validatedNode) error {
	targetPort := resolveXrayTargetPort(termVN.cfg, c.EntryPort)
	for _, extra := range termVN.hints.clientInbounds {
		if extra.enabled && extra.port == targetPort {
			return fmt.Errorf("xray: chain %d L4 target port %d collides with named client_inbound %q on node %q", c.ID, targetPort, extra.tag, termVN.cfg.Name)
		}
	}
	for _, tin := range termVN.hints.transitInbounds {
		if tin.enabled && tin.port == targetPort {
			return fmt.Errorf("xray: chain %d L4 target port %d collides with named transit_inbound %q on node %q", c.ID, targetPort, tin.tag, termVN.cfg.Name)
		}
	}
	return nil
}

func validateDirectPrimaryPortCollision(c ChainConfig, entryVN validatedNode) error {
	if c.EntryPort <= 0 {
		return nil
	}
	for _, extra := range entryVN.hints.clientInbounds {
		if extra.enabled && extra.port == c.EntryPort {
			return fmt.Errorf("xray: chain %d entry_port %d collides with named client_inbound %q on node %q", c.ID, c.EntryPort, extra.tag, entryVN.cfg.Name)
		}
	}
	for _, tin := range entryVN.hints.transitInbounds {
		if tin.enabled && tin.port == c.EntryPort {
			return fmt.Errorf("xray: chain %d entry_port %d collides with named transit_inbound %q on node %q", c.ID, c.EntryPort, tin.tag, entryVN.cfg.Name)
		}
	}
	return nil
}

func validateL4ChainHop(
	chainID int64,
	idx, terminatingIdx int,
	h ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]validatedNode,
	inb resolvedClientInbound,
	td transportDefaults,
) error {
	vn := nodesByID[h.NodeID]
	if CoreSupportsL4Passthrough(vn.coreType) {
		return validateHAProxyHopPlacement(chainID, idx, terminatingIdx, hops, vn)
	}
	if idx > terminatingIdx {
		trimmed := strings.TrimSpace(h.TransitUUID)
		if trimmed == "" || trimmed != h.TransitUUID || containsAnyControl(h.TransitUUID) {
			return fmt.Errorf("xray: chain %d hop %d missing valid transit_uuid", chainID, h.HopOrder)
		}
		if err := validateCrossCoreTransitHop(chainID, idx, h, hops, nodesByID, vn, td); err != nil {
			return err
		}
		return nil
	}
	if idx == terminatingIdx && idx > 0 {
		if vn.coreType == CoreTypeSingbox && (inb.protocol == ClientProtocolHysteria2 || inb.protocol == ClientProtocolTUIC) {
			return fmt.Errorf("xray: chain %d cannot route L4 passthrough to UDP/QUIC protocol %q on singbox node %q", chainID, inb.protocol, vn.cfg.Name)
		}
		if inb.securityMode == SecurityModeNone {
			return fmt.Errorf("xray: chain %d cannot route L4 passthrough to terminating node %q inbound %q with security_mode %q", chainID, vn.cfg.Name, formatInboundScope(inb.tag), SecurityModeNone)
		}
		if inb.tag != "" && inb.behindSNIMux {
			return fmt.Errorf("xray: chain %d cannot route L4 passthrough to terminating node %q inbound %q with behind_sni_mux enabled", chainID, vn.cfg.Name, inb.tag)
		}
		prevVN := nodesByID[hops[idx-1].NodeID]
		return validateL4ToXrayProxyProtocol(chainID, prevVN, vn, inb)
	}
	return nil
}

func validateCrossCoreTransitHop(
	chainID int64,
	idx int,
	h ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]validatedNode,
	vn validatedNode,
	td transportDefaults,
) error {
	prevCoreType := ""
	if idx > 0 && hops[idx-1].Kind == ChainHopKindNode {
		prevCoreType = nodesByID[hops[idx-1].NodeID].coreType
	}
	tin, err := resolveEffectiveNodeTransitInbound(prevCoreType, vn, h.TransitFamily, h.TransitInboundTag, td)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	if err := validateCrossCoreSingleTransitInbound(chainID, idx, h, hops, nodesByID, vn, tin); err != nil {
		return err
	}
	if fbTag := strings.TrimSpace(h.FallbackTransitInboundTag); fbTag != "" {
		fbTin, err := resolveNodeTransitInbound(vn, fbTag, td)
		if err != nil {
			return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
		}
		if fbTin.tag == tin.tag {
			return fmt.Errorf("xray: chain %d hop %d fallback_transit_inbound_tag %q matches primary transit inbound", chainID, h.HopOrder, fbTag)
		}
		if err := validateCrossCoreSingleTransitInbound(chainID, idx, h, hops, nodesByID, vn, fbTin); err != nil {
			return err
		}
	}
	return nil
}

func validateCrossCoreSingleTransitInbound(
	chainID int64,
	idx int,
	h ChainHopConfig,
	hops []ChainHopConfig,
	nodesByID map[int64]validatedNode,
	vn validatedNode,
	tin resolvedTransitInbound,
) error {
	if err := validateSingboxTransitReality(chainID, h, vn, tin); err != nil {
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
	if tin.tag != "" {
		scope = fmt.Sprintf("transit_inbound %q", tin.tag)
	}
	if prevVN.coreType == CoreTypeXray && vn.coreType == CoreTypeSingbox &&
		strings.EqualFold(strings.TrimSpace(tin.protocol), ClientProtocolAnyTLS) {
		return fmt.Errorf(
			"xray: chain %d hop %d from xray node %q to singbox node %q (%s) does not support transit protocol %q (allowed only on singbox -> singbox edges)",
			chainID, h.HopOrder, prevVN.cfg.Name, vn.cfg.Name, scope, ClientProtocolAnyTLS,
		)
	}
	if prevVN.coreType == CoreTypeSingbox && vn.coreType == CoreTypeXray {
		if _, ok := CompatibleSingboxToXrayTransitInboundPriority(tin.protocol, tin.transport); !ok {
			detail := firstSubNonEmpty(tin.transport, tin.protocol)
			return fmt.Errorf(
				"xray: chain %d hop %d from singbox node %q to xray node %q (%s) requires transit_transport vision, ws, or grpc (got %q) or %s",
				chainID, h.HopOrder, prevVN.cfg.Name, vn.cfg.Name, scope, detail, TransitFamilyWG0,
			)
		}
	}
	return nil
}

func validateSingboxTransitReality(chainID int64, h ChainHopConfig, vn validatedNode, tin resolvedTransitInbound) error {
	if vn.coreType != CoreTypeSingbox || h.TransitFamily == TransitFamilyWG0 {
		return nil
	}
	if tin.tag != "" && tin.securityMode != SecurityModeReality {
		return nil
	}
	pseudo := vn.cfg
	if tin.tag != "" {
		pseudo.RealityMode = tin.realityMode
		pseudo.RealitySNI = tin.realitySNI
		pseudo.RealityDest = tin.realityDest
		pseudo.CoverTLSPort = tin.coverTLSPort
	}
	if err := validateServerRealityParams(pseudo); err != nil {
		return fmt.Errorf("xray: chain %d hop %d singbox transit node %q: %w", chainID, h.HopOrder, vn.cfg.Name, err)
	}
	return nil
}

func validateHAProxyHopPlacement(chainID int64, idx, terminatingIdx int, hops []ChainHopConfig, vn validatedNode) error {
	if idx == len(hops)-1 {
		return fmt.Errorf("xray: chain %d cannot use %s node %q as egress/last hop", chainID, vn.coreType, vn.cfg.Name)
	}
	if idx > terminatingIdx {
		return fmt.Errorf("xray: chain %d cannot place %s node %q after terminating hop %d", chainID, vn.coreType, vn.cfg.Name, terminatingIdx)
	}
	if idx+1 < len(hops) && hops[idx+1].Kind == ChainHopKindGateway {
		return fmt.Errorf("xray: chain %d cannot place gateway hop %d directly after %s hop %d", chainID, hops[idx+1].HopOrder, vn.coreType, idx)
	}
	return nil
}

func validateL4ToXrayProxyProtocol(chainID int64, upstreamHA, termXray validatedNode, inb resolvedClientInbound) error {
	if inb.acceptProxyProtocol == nil {
		return nil
	}
	if upstreamHA.hints.haSendProxyV2 && !*inb.acceptProxyProtocol {
		return fmt.Errorf("xray: chain %d upstream haproxy %q has send_proxy_v2 enabled but terminating node %q inbound %q disables accept_proxy_protocol", chainID, upstreamHA.cfg.Name, termXray.cfg.Name, formatInboundScope(inb.tag))
	}
	ignoreLegacyMux := inb.tag == "" && termXray.cfg.ExitSNIMux
	if !upstreamHA.hints.haSendProxyV2 && *inb.acceptProxyProtocol && !ignoreLegacyMux {
		return fmt.Errorf("xray: chain %d terminating node %q inbound %q requires accept_proxy_protocol but upstream haproxy %q has send_proxy_v2 disabled", chainID, termXray.cfg.Name, formatInboundScope(inb.tag), upstreamHA.cfg.Name)
	}
	return nil
}

func validateChainEgressConfig(c ChainConfig, seenGateways map[int64]int, requireGatewayOutbound bool) error {
	if c.EgressMode != ChainModeGateway {
		return nil
	}
	if c.GatewayID > 0 {
		if dupHop, dup := seenGateways[c.GatewayID]; dup {
			return fmt.Errorf("xray: chain %d egress gateway_id %d duplicates hop %d", c.ID, c.GatewayID, dupHop)
		}
	}
	if requireGatewayOutbound || len(bytes.TrimSpace(c.GatewayOutbound)) > 0 {
		tag := fmt.Sprintf("egress-c%d", c.ID)
		if _, err := canonicalizeUpstreamOutbound(tag, c.GatewayOutbound); err != nil {
			return fmt.Errorf("xray: chain %d gateway outbound: %w", c.ID, err)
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
	prevHop *ChainHopConfig,
	h *ChainHopConfig,
	seenNodes map[int64]struct{},
	seenGateways map[int64]int,
	nodesByID map[int64]validatedNode,
	td transportDefaults,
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
	return validateChainNodeHop(chainID, prevHop, h, seenNodes, nodesByID, td)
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
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify transit_inbound_tag", chainID, h.HopOrder)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return fmt.Errorf("xray: chain %d hop %d gateway hop must not specify fallback_transit_inbound_tag", chainID, h.HopOrder)
	}
	if prevHop, dup := seenGateways[h.GatewayID]; dup {
		return fmt.Errorf("xray: chain %d contains duplicate gateway_id %d (hops %d and %d)", chainID, h.GatewayID, prevHop, h.HopOrder)
	}
	seenGateways[h.GatewayID] = h.HopOrder

	if h.TransitFamily != "" && h.TransitFamily != TransitFamilyAuto {
		return fmt.Errorf("xray: chain %d hop %d gateway hop has invalid transit_family %q (must be %q)", chainID, h.HopOrder, h.TransitFamily, TransitFamilyAuto)
	}
	h.TransitFamily = TransitFamilyAuto

	if requireGatewayOutbound || len(bytes.TrimSpace(h.GatewayOutbound)) > 0 {
		tag := fmt.Sprintf("gw-c%d-h%d", chainID, h.HopOrder)
		if _, err := canonicalizeUpstreamOutbound(tag, h.GatewayOutbound); err != nil {
			return fmt.Errorf("xray: chain %d hop %d gateway outbound: %w", chainID, h.HopOrder, err)
		}
	}
	return nil
}

func validateChainNodeHop(
	chainID int64,
	prevHop *ChainHopConfig,
	h *ChainHopConfig,
	seenNodes map[int64]struct{},
	nodesByID map[int64]validatedNode,
	td transportDefaults,
) error {
	if h.NodeID <= 0 {
		return fmt.Errorf("xray: chain %d hop %d requires positive node_id", chainID, h.HopOrder)
	}
	if h.GatewayID != 0 {
		return fmt.Errorf("xray: chain %d hop %d node hop must not specify gateway_id", chainID, h.HopOrder)
	}
	if len(bytes.TrimSpace(h.GatewayOutbound)) > 0 {
		return fmt.Errorf("xray: chain %d hop %d node hop must not specify gateway_outbound", chainID, h.HopOrder)
	}
	if _, dup := seenNodes[h.NodeID]; dup {
		return fmt.Errorf("xray: chain %d contains duplicate node_id %d", chainID, h.NodeID)
	}
	seenNodes[h.NodeID] = struct{}{}

	vn, exists := nodesByID[h.NodeID]
	if !exists {
		return fmt.Errorf("xray: chain %d hop %d references missing node_id %d", chainID, h.HopOrder, h.NodeID)
	}
	if !vn.cfg.Enabled {
		return fmt.Errorf("xray: chain %d hop %d references disabled node %q", chainID, h.HopOrder, vn.cfg.Name)
	}
	if vn.coreType == CoreTypeNone {
		return fmt.Errorf("xray: chain %d hop %d references unconfigured node %q (core_type=%s)", chainID, h.HopOrder, vn.cfg.Name, CoreTypeNone)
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

	if h.HopOrder == 0 {
		return validateEntryNodeHop(chainID, h, vn)
	}
	return validateChainNodeHopTransit(chainID, prevHop, h, nodesByID, td)
}

func normalizeOptionalHopTransitInboundTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	return ValidateTransitInboundTag(trimmed)
}

func validateEntryNodeHop(chainID int64, h *ChainHopConfig, _ validatedNode) error {
	if strings.TrimSpace(h.TransitUUID) != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify transit_uuid", chainID)
	}
	if h.TransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify transit_inbound_tag", chainID)
	}
	if h.FallbackTransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop 0 must not specify fallback_transit_inbound_tag", chainID)
	}
	return nil
}

func validateChainNodeHopTransit(
	chainID int64,
	prevHop *ChainHopConfig,
	h *ChainHopConfig,
	nodesByID map[int64]validatedNode,
	td transportDefaults,
) error {
	prevNode, prevCoreType, err := resolvePrevTransitHopNode(chainID, prevHop, h, nodesByID)
	if err != nil {
		return err
	}
	if h.TransitFamily == TransitFamilyWG0 && h.TransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop %d cannot specify transit_inbound_tag when transit_family is %q", chainID, h.HopOrder, TransitFamilyWG0)
	}
	if h.TransitFamily == TransitFamilyWG0 && h.FallbackTransitInboundTag != "" {
		return fmt.Errorf("xray: chain %d hop %d cannot specify fallback_transit_inbound_tag when transit_family is %q", chainID, h.HopOrder, TransitFamilyWG0)
	}
	hopVN := nodesByID[h.NodeID]
	tin, err := resolveEffectiveNodeTransitInbound(prevCoreType, hopVN, h.TransitFamily, h.TransitInboundTag, td)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	if !tin.enabled {
		return fmt.Errorf("xray: chain %d hop %d references disabled transit_inbound %q on node %q", chainID, h.HopOrder, tin.tag, hopVN.cfg.Name)
	}
	if h.TransitInboundTag == "" && tin.tag != "" {
		h.TransitInboundTag = tin.tag
	}
	if err := validateChainTransitHop(*h, prevNode, hopVN, tin, chainID); err != nil {
		return err
	}
	if h.FallbackTransitInboundTag == "" {
		return nil
	}
	return validateFallbackChainNodeHopTransit(chainID, h, prevNode, hopVN, tin, td)
}

func resolvePrevTransitHopNode(chainID int64, prevHop, h *ChainHopConfig, nodesByID map[int64]validatedNode) (*NodeConfig, string, error) {
	if prevHop == nil {
		return nil, "", nil
	}
	if prevHop.Kind == ChainHopKindGateway && h.TransitFamily == TransitFamilyWG0 {
		return nil, "", fmt.Errorf("xray: chain %d hop %d cannot use wg0 transit immediately after a gateway hop", chainID, h.HopOrder)
	}
	if prevHop.Kind == ChainHopKindNode {
		prevVN := nodesByID[prevHop.NodeID]
		prevCfg := prevVN.cfg
		return &prevCfg, prevVN.coreType, nil
	}
	return nil, "", nil
}

func validateFallbackChainNodeHopTransit(
	chainID int64,
	h *ChainHopConfig,
	prevNode *NodeConfig,
	hopVN validatedNode,
	primaryTin resolvedTransitInbound,
	td transportDefaults,
) error {
	fbTin, err := resolveNodeTransitInbound(hopVN, h.FallbackTransitInboundTag, td)
	if err != nil {
		return fmt.Errorf("xray: chain %d hop %d: %w", chainID, h.HopOrder, err)
	}
	if !fbTin.enabled {
		return fmt.Errorf("xray: chain %d hop %d references disabled fallback_transit_inbound_tag %q on node %q", chainID, h.HopOrder, fbTin.tag, hopVN.cfg.Name)
	}
	if fbTin.tag == primaryTin.tag {
		return fmt.Errorf("xray: chain %d hop %d fallback_transit_inbound_tag %q must differ from primary transit inbound", chainID, h.HopOrder, fbTin.tag)
	}
	fbHop := *h
	if IsPreferTransitFamily(fbHop.TransitFamily) {
		fbHop.TransitFamily = TransitFamilyIPv4
	}
	return validateChainTransitHop(fbHop, prevNode, hopVN, fbTin, chainID)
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

func validateChainTransitHop(h ChainHopConfig, prevNode *NodeConfig, hopVN validatedNode, tin resolvedTransitInbound, chainID int64) error {
	if h.TransitUUID != "" && (strings.TrimSpace(h.TransitUUID) != h.TransitUUID || containsAnyControl(h.TransitUUID)) {
		return fmt.Errorf("xray: chain %d hop %d has invalid transit_uuid", chainID, h.HopOrder)
	}
	if prevNode != nil && CoreSupportsClientTermination(prevNode.CoreType) {
		if strings.TrimSpace(h.TransitUUID) == "" {
			return fmt.Errorf("xray: chain %d hop %d missing valid transit_uuid", chainID, h.HopOrder)
		}
	}
	return validateChainTransitFamily(chainID, h, prevNode, hopVN, tin)
}

func validateChainTransitFamily(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopVN validatedNode, tin resolvedTransitInbound) error {
	hopNode := hopVN.cfg
	if h.TransitFamily == TransitFamilyWG0 {
		if hopNode.WGIP == "" {
			return fmt.Errorf("xray: chain %d hop %d requires wg_ip on node %q for wg0 transit", chainID, h.HopOrder, hopNode.Name)
		}
		return nil
	}
	if prevNode != nil {
		if err := validateChainPublicTransitSNI(chainID, h.HopOrder, hopVN, tin); err != nil {
			return err
		}
	}
	if tin.securityMode == SecurityModeNone || tin.cdnHost != "" {
		return validateChainCDNOrNoneTransitFamily(chainID, h, prevNode, hopVN, tin)
	}
	switch h.TransitFamily {
	case TransitFamilyIPv4:
		if hopNode.PublicIPv4 == "" {
			return fmt.Errorf("xray: chain %d hop %d requires public_ipv4 on node %q for ipv4 transit", chainID, h.HopOrder, hopNode.Name)
		}
	case TransitFamilyIPv6:
		if hopNode.PublicIPv6 == "" {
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

func validateChainPublicTransitSNI(chainID int64, hopOrder int, hopVN validatedNode, tin resolvedTransitInbound) error {
	if tin.securityMode != SecurityModeTLS && tin.securityMode != SecurityModeNone {
		return nil
	}
	cdnDomain := ""
	if tin.cdnHost != "" && !tin.cdnHostIsIP {
		cdnDomain = tin.cdnHost
	}
	tlsSNI := firstSubNonEmpty(tin.tlsSNI, strings.ToLower(strings.TrimSpace(hopVN.cfg.PublicDomain)), cdnDomain)
	if tlsSNI == "" {
		return fmt.Errorf("xray: chain %d hop %d requires transit_sni or public_domain on node %q for %s transit", chainID, hopOrder, hopVN.cfg.Name, tin.securityMode)
	}
	return nil
}

func validateChainCDNOrNoneTransitFamily(chainID int64, h ChainHopConfig, prevNode *NodeConfig, hopVN validatedNode, tin resolvedTransitInbound) error {
	hopNode := hopVN.cfg
	dialHost := firstSubNonEmpty(tin.cdnHost, strings.TrimSpace(hopNode.PublicDomain))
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
		if !isBindingActive(b) {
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
	if email == "" || email != b.XrayEmail || containsAnyControl(email) {
		return "", "", fmt.Errorf("xray: active chain binding for chain %d requires valid xray_email", b.ChainID)
	}
	if uuid == "" || uuid != b.ClientUUID || containsAnyControl(uuid) {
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

func isBindingActive(b SubscriptionBinding) bool {
	if b.Status != "" {
		return b.Status == UserStatusActive
	}
	return b.Enabled
}

func containsAnyControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

type transitEdge struct {
	chain validatedChain
	hop   ChainHopConfig
}

func collectTransitEdgesForNode(chains []validatedChain, nodeID int64) []transitEdge {
	var edges []transitEdge
	for _, c := range chains {
		for _, h := range c.hops {
			if h.HopOrder > c.terminatingIdx && h.Kind == ChainHopKindNode && h.NodeID == nodeID {
				edges = append(edges, transitEdge{chain: c, hop: h})
				break
			}
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].chain.cfg.ID != edges[j].chain.cfg.ID {
			return edges[i].chain.cfg.ID < edges[j].chain.cfg.ID
		}
		return edges[i].hop.HopOrder < edges[j].hop.HopOrder
	})
	return edges
}

type chainRouteTarget struct {
	outboundTag string
	balancerTag string
}

func (t chainRouteTarget) sigValue() string {
	if t.balancerTag != "" {
		return "bal:" + t.balancerTag
	}
	return t.outboundTag
}

func clientChainTarget(c validatedChain) chainRouteTarget {
	return chainHopTarget(c, c.terminatingIdx)
}

func chainHopTarget(c validatedChain, curHopOrder int) chainRouteTarget {
	for i := curHopOrder + 1; i < len(c.hops); i++ {
		if c.hops[i].Kind == ChainHopKindNode {
			if HopUsesBalancer(c.hops[i]) {
				return chainRouteTarget{balancerTag: fmt.Sprintf("bal-c%d-h%d", c.cfg.ID, c.hops[i].HopOrder)}
			}
			return chainRouteTarget{outboundTag: fmt.Sprintf("hop-c%d-h%d", c.cfg.ID, c.hops[i].HopOrder)}
		}
	}
	if c.cfg.EgressMode == ChainModeDirect && curHopOrder < len(c.hops)-1 {
		last := c.hops[len(c.hops)-1]
		return chainRouteTarget{outboundTag: fmt.Sprintf("gw-c%d-h%d", c.cfg.ID, last.HopOrder)}
	}
	return chainRouteTarget{outboundTag: fmt.Sprintf("egress-c%d", c.cfg.ID)}
}

func effectiveNodeTransitPort(vn validatedNode) (int, error) {
	if vn.hints.transitPort > 0 {
		return vn.hints.transitPort, nil
	}
	return effectiveTransitPort(vn.cfg)
}

func effectiveTransitPort(node NodeConfig) (int, error) {
	p := node.TransitPort
	if p == 0 {
		p = DefaultTransitPort
	}
	if p < 1 || p > 65535 {
		return 0, fmt.Errorf("xray: node %q has invalid transit_port %d", node.Name, p)
	}
	return p, nil
}

func effectiveDirectPort(node NodeConfig) (int, error) {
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
func isSNIMuxClientPort(node NodeConfig, portKey int) bool {
	return node.ExitSNIMux && (portKey == 0 || portKey == DefaultPublicPort)
}

func validateSNIMuxEntryPort(chainID int64, entryPort int, entryNode NodeConfig) error {
	if !entryNode.ExitSNIMux || entryPort == 0 || entryPort == DefaultPublicPort {
		return nil
	}
	directPort, err := effectiveDirectPort(entryNode)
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

type inboundListenerSpec struct {
	tag     string
	listen  string
	port    int
	sockopt *SockoptSettings
}

func resolveClientPortListeners(vn validatedNode, portKey int) ([]inboundListenerSpec, int, error) {
	portKey = normalizeDirectClientPortKey(portKey)
	if vn.securityMode == SecurityModeNone {
		return resolveLoopbackNoneClientListeners(vn, portKey)
	}
	if isSNIMuxClientPort(vn.cfg, portKey) {
		p, err := effectiveDirectPort(vn.cfg)
		if err != nil {
			return nil, 0, err
		}
		var specs []inboundListenerSpec
		if vn.hasV4 {
			specs = append(specs, inboundListenerSpec{
				tag:     "client-v4",
				listen:  "127.0.0.1",
				port:    p,
				sockopt: &SockoptSettings{AcceptProxyProtocol: true},
			})
		}
		if vn.hasV6 {
			specs = append(specs, inboundListenerSpec{
				tag:     "client-v6",
				listen:  "::1",
				port:    p,
				sockopt: &SockoptSettings{V6Only: true, AcceptProxyProtocol: true},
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

	var specs []inboundListenerSpec
	switch {
	case vn.hasV4 && vn.hasV6:
		specs = append(specs, inboundListenerSpec{
			tag:     baseTag,
			listen:  "::",
			port:    port,
			sockopt: nil,
		})
	case vn.hasV4:
		specs = append(specs, inboundListenerSpec{
			tag:     baseTag + "-v4",
			listen:  "0.0.0.0",
			port:    port,
			sockopt: nil,
		})
	case vn.hasV6:
		specs = append(specs, inboundListenerSpec{
			tag:     baseTag + "-v6",
			listen:  "::",
			port:    port,
			sockopt: &SockoptSettings{V6Only: true},
		})
	}
	return specs, port, nil
}

func mergePortClients(chainsOnPort []validatedChain, usersByChain map[int64][]VLESSClient, flow, nodeName string, portKey int) ([]VLESSClient, error) {
	seenUUIDs := make(map[string]int64)
	var clients []VLESSClient
	for _, c := range chainsOnPort {
		for _, u := range usersByChain[c.cfg.ID] {
			if prevChainID, dup := seenUUIDs[u.ID]; dup {
				return nil, fmt.Errorf("xray: duplicate client_uuid on node %q port %d between chains %d and %d", nodeName, portKey, prevChainID, c.cfg.ID)
			}
			seenUUIDs[u.ID] = c.cfg.ID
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

func buildGraphInboundUsers(state ClusterState, nodeName string) ([]InboundUserList, error) {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	compiled, err := compileClusterChains(state, false)
	if err != nil {
		return nil, err
	}
	vn := compiled.nodesByID[node.ID]
	if vn.coreType != CoreTypeXray {
		return nil, fmt.Errorf("xray: node %q uses core_type %q (not xray)", vn.cfg.Name, vn.coreType)
	}
	if err := validateNodeXHTTPDownload(vn, compiled.nodesByID, compiled.defaults); err != nil {
		return nil, err
	}
	groups, err := resolveNodeClientGroups(vn, compiled.chains, compiled.nodesByID)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return []InboundUserList{}, nil
	}

	var out []InboundUserList
	for _, g := range groups {
		flow := clientFlowForTransport(g.inbound.transport)
		clients, err := mergePortClients(g.chains, compiled.usersByChain, flow, vn.cfg.Name, g.listenPort)
		if err != nil {
			return nil, err
		}
		iu := make([]InboundUser, len(clients))
		for i, c := range clients {
			iu[i] = InboundUser{UUID: c.ID, Email: c.Email, Flow: c.Flow}
		}
		for _, spec := range g.specs {
			out = append(out, InboundUserList{Tag: spec.tag, Users: iu})
		}
	}
	return out, nil
}

func nodeHasFreedomEgress(nodeID int64, chains []validatedChain) bool {
	for _, c := range chains {
		if c.cfg.EgressMode != ChainModeDirect || len(c.hops) == 0 {
			continue
		}
		last := c.hops[len(c.hops)-1]
		if last.Kind == ChainHopKindNode && last.NodeID == nodeID {
			return true
		}
	}
	return false
}

func resolveNodeDomainStrategy(vn validatedNode, hasFreedomEgress bool) string {
	switch vn.domainStrategy {
	case "", DomainStrategyAuto:
		if hasFreedomEgress {
			return DomainStrategyIPOnDemand
		}
		return DomainStrategyAsIs
	default:
		return vn.domainStrategy
	}
}

func resolveNodeToggle(mode string, autoDefault bool) bool {
	switch mode {
	case SniffingModeOn, SniffingModeTrue:
		return true
	case SniffingModeOff, SniffingModeFalse:
		return false
	default:
		return autoDefault
	}
}

func resolveNodeSniffing(vn validatedNode, hasFreedomEgress bool) *SniffingConfig {
	dest := vn.sniffingDestOverride
	if len(dest) == 0 {
		dest = defaultSniffingDestOverride
	}
	return &SniffingConfig{
		Enabled:      resolveNodeToggle(vn.sniffingMode, hasFreedomEgress),
		DestOverride: append([]string(nil), dest...),
		RouteOnly:    vn.cfg.SniffingRouteOnly,
	}
}

func resolveTransitXMux(vn validatedNode, td transportDefaults) *XHTTPXMuxSettings {
	xm := vn.transitXMux
	if xm == nil {
		xm = td.transitXMux
	}
	if xm != nil {
		if isEmptyXHTTPXMux(xm) {
			return nil
		}
		return cloneXHTTPXMux(xm)
	}
	return &XHTTPXMuxSettings{HKeepAlivePeriod: DefaultTransitHKeepAlivePeriod}
}

func resolveTransitKeepAlive(vn validatedNode, td transportDefaults) int {
	if vn.transitKeepAlive != nil {
		return *vn.transitKeepAlive
	}
	if td.transitKeepAlive != nil {
		return *td.transitKeepAlive
	}
	return DefaultTransitTCPKeepAliveInterval
}

func buildGraphNodeConfig(state ClusterState, nodeName string) (*Config, error) {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	compiled, err := compileClusterChains(state, true)
	if err != nil {
		return nil, err
	}
	vn := compiled.nodesByID[node.ID]
	if vn.coreType != CoreTypeXray {
		return nil, fmt.Errorf("xray: node %q uses core_type %q (not xray)", vn.cfg.Name, vn.coreType)
	}
	if err := validateNodeXHTTPDownload(vn, compiled.nodesByID, compiled.defaults); err != nil {
		return nil, err
	}

	clientGroups, err := resolveNodeClientGroups(vn, compiled.chains, compiled.nodesByID)
	if err != nil {
		return nil, err
	}
	transitEdges := collectTransitEdgesForNode(compiled.chains, node.ID)

	// Unused node: minimal fail-closed config (api inbound + block outbound + base rules + catch-all).
	if len(clientGroups) == 0 && len(transitEdges) == 0 {
		return buildMinimalFailClosedConfig(compiled.defaults.apiPort, resolveNodeDomainStrategy(vn, false))
	}

	hasFreedomEgress := nodeHasFreedomEgress(node.ID, compiled.chains)
	domainStrategy := resolveNodeDomainStrategy(vn, hasFreedomEgress)
	blockPrivateIPs := resolveNodeToggle(vn.blockPrivateIPs, hasFreedomEgress)

	b := &graphNodeBuilder{
		state:            state,
		compiled:         compiled,
		vn:               vn,
		clientGroups:     clientGroups,
		transitEdges:     transitEdges,
		usedPorts:        map[int]string{compiled.defaults.apiPort: "api"},
		bindRegistry:     map[int]*portBindState{},
		seenInbTags:      map[string]struct{}{},
		inbounds:         []InboundConfig{buildAPIInbound(compiled.defaults.apiPort)},
		rules:            baseRoutingRules(blockPrivateIPs),
		seenOutTags:      make(map[string]struct{}),
		seenBalTags:      make(map[string]struct{}),
		domainStrategy:   domainStrategy,
		sniffing:         resolveNodeSniffing(vn, hasFreedomEgress),
		transitXMux:      resolveTransitXMux(vn, compiled.defaults),
		transitKeepAlive: resolveTransitKeepAlive(vn, compiled.defaults),
	}
	if err := b.registerPortBind("api", "127.0.0.1", compiled.defaults.apiPort, false); err != nil {
		return nil, err
	}
	return b.build()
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
	state               ClusterState
	compiled            compiledCluster
	vn                  validatedNode
	clientGroups        []clientListenerGroup
	transitEdges        []transitEdge
	usedPorts           map[int]string
	bindRegistry        map[int]*portBindState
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
	transitXMux         *XHTTPXMuxSettings
	transitKeepAlive    int
}

func (b *graphNodeBuilder) registerPortBind(tag, listen string, port int, v6Only bool) error {
	if _, dup := b.seenInbTags[tag]; dup {
		return fmt.Errorf("xray: node %q duplicate inbound tag %q", b.vn.cfg.Name, tag)
	}
	b.seenInbTags[tag] = struct{}{}
	if tag != "api" && port == b.compiled.defaults.apiPort {
		return fmt.Errorf("xray: node %q listener %s port %d collides with api_port (%d)", b.vn.cfg.Name, tag, port, b.compiled.defaults.apiPort)
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(listen))
	if err != nil || !addr.IsValid() {
		return fmt.Errorf("xray: node %q listener %s has invalid listen address %q", b.vn.cfg.Name, tag, listen)
	}
	addr = addr.Unmap()
	state := b.bindRegistry[port]
	if state == nil {
		state = &portBindState{scope: "listener"}
		b.bindRegistry[port] = state
	}
	return recordPortBind(state, b.vn.cfg.Name, transitListenerSpec{
		tag:     tag,
		listen:  listen,
		port:    port,
		sockopt: &SockoptSettings{V6Only: v6Only},
	}, addr)
}

func (b *graphNodeBuilder) build() (*Config, error) {
	transitPort, err := effectiveNodeTransitPort(b.vn)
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
	if err := ValidateDialerProxyGraph(b.outbounds); err != nil {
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
		ProbeURL:          DefaultObservatoryProbeURL,
		ProbeInterval:     DefaultObservatoryProbeInterval,
		EnableConcurrency: true,
	}
}

func (b *graphNodeBuilder) prepareRealityAndTransitPorts(transitPort int, needTransitReality, needReality bool) (string, error) {
	var realityDest string
	if needReality {
		var err error
		realityDest, err = resolveRealityDest(b.vn.cfg, CollectClusterIPs(b.state.Nodes))
		if err != nil {
			return "", err
		}
		if err := validateServerRealityParams(b.vn.cfg); err != nil {
			return "", err
		}
		if err := b.checkSelfStealCoverPort(b.compiled.defaults.apiPort, "api"); err != nil {
			return "", err
		}
	}

	if len(b.transitEdges) > 0 {
		if prev, exists := b.usedPorts[transitPort]; exists {
			return "", fmt.Errorf("xray: node %q port %d collision between %s and transit", b.vn.cfg.Name, transitPort, prev)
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
	mode := b.vn.cfg.RealityMode
	if mode != "" && mode != RealityModeSelfSteal {
		return nil
	}
	if b.vn.cfg.CoverTLSPort == port {
		return fmt.Errorf("xray: node %q cover_tls_port (%d) must not equal %s (%d)", b.vn.cfg.Name, b.vn.cfg.CoverTLSPort, label, port)
	}
	return nil
}

func (b *graphNodeBuilder) hasPrimaryRealityClientGroup() bool {
	for _, g := range b.clientGroups {
		if g.inbound.tag == "" && g.inbound.securityMode == SecurityModeReality {
			return true
		}
	}
	return false
}

func (b *graphNodeBuilder) appendClientSections(primaryRealityDest string, transitPort int, needPrimaryReality bool) error {
	clusterIPs := CollectClusterIPs(b.state.Nodes)
	apiPort := b.compiled.defaults.apiPort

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
	g clientListenerGroup,
	primaryRealityDest string,
	transitPort, apiPort int,
	needPrimaryReality bool,
	clusterIPs []netip.Addr,
) (string, error) {
	if g.listenPort == transitPort {
		return "", fmt.Errorf("xray: node %q client port %d collides with transit_port (%d)", b.vn.cfg.Name, g.listenPort, transitPort)
	}
	for _, tin := range b.vn.hints.transitInbounds {
		if tin.enabled && g.listenPort == tin.port {
			return "", fmt.Errorf("xray: node %q client port %d collides with transit_inbound %q (%d)", b.vn.cfg.Name, g.listenPort, tin.tag, tin.port)
		}
	}
	if prev, exists := b.usedPorts[g.listenPort]; exists {
		return "", fmt.Errorf("xray: node %q client port %d collides with %s (%d)", b.vn.cfg.Name, g.listenPort, prev, g.listenPort)
	}
	if g.listenPort == apiPort {
		return "", fmt.Errorf("xray: node %q client port %d collides with api_port (%d)", b.vn.cfg.Name, g.listenPort, apiPort)
	}
	if needPrimaryReality {
		if err := b.checkSelfStealCoverPort(g.listenPort, fmt.Sprintf("client port %d", g.listenPort)); err != nil {
			return "", err
		}
	}
	if g.inbound.securityMode != SecurityModeReality {
		return "", nil
	}
	if g.inbound.tag == "" {
		return primaryRealityDest, nil
	}
	dest, err := resolveInboundRealityDest(b.vn, g.inbound, clusterIPs)
	if err != nil {
		return "", err
	}
	if err := checkInboundCoverPortConflict(b.vn.cfg.Name, g.inbound, apiPort, "api"); err != nil {
		return "", err
	}
	if len(b.transitEdges) > 0 {
		if err := checkInboundCoverPortConflict(b.vn.cfg.Name, g.inbound, transitPort, "transit_port"); err != nil {
			return "", err
		}
	}
	return dest, nil
}

func (b *graphNodeBuilder) checkCrossGroupCoverPortCollisions() error {
	for _, src := range b.clientGroups {
		if src.inbound.securityMode != SecurityModeReality {
			continue
		}
		for _, dst := range b.clientGroups {
			if err := checkInboundCoverPortConflict(b.vn.cfg.Name, src.inbound, dst.listenPort, fmt.Sprintf("client port %d", dst.listenPort)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *graphNodeBuilder) appendSingleClientGroup(g clientListenerGroup, realityDest string) error {
	inb := g.inbound
	for _, spec := range g.specs {
		v6Only := spec.sockopt != nil && spec.sockopt.V6Only
		if err := b.registerPortBind(spec.tag, spec.listen, spec.port, v6Only); err != nil {
			return err
		}
	}

	flow := clientFlowForTransport(inb.transport)
	clients, err := mergePortClients(g.chains, b.compiled.usersByChain, flow, b.vn.cfg.Name, g.listenPort)
	if err != nil {
		return err
	}

	clientTags := make([]string, 0, len(g.specs))
	for _, spec := range g.specs {
		b.inbounds = append(b.inbounds, buildVLESSInboundWithOptions(vlessInboundOptions{
			tag:                 spec.tag,
			listen:              spec.listen,
			port:                spec.port,
			clients:             clients,
			transport:           inb.transport,
			securityMode:        inb.securityMode,
			dest:                realityDest,
			sni:                 inb.realitySNI,
			privateKey:          b.vn.cfg.RealityPrivateKey,
			shortIDs:            inb.shortIDs,
			tlsCertFile:         inb.tlsCertFile,
			tlsKeyFile:          inb.tlsKeyFile,
			tlsSNI:              inb.tlsSNI,
			tlsALPN:             inb.tlsALPN,
			tlsRejectUnknownSNI: inb.tlsRejectUnknownSNI,
			xhttpMode:           inb.xhttpMode,
			xhttpPath:           inb.xhttpPath,
			xhttpHost:           inb.xhttpHost,
			xPadding:            inb.xPaddingBytes,
			xmux:                inb.clientXMux,
			wsPath:              inb.wsPath,
			wsHost:              inb.wsHost,
			grpcServiceName:     inb.grpcServiceName,
			httpUpgradePath:     inb.httpUpgradePath,
			httpUpgradeHost:     inb.httpUpgradeHost,
			sockopt:             spec.sockopt,
			sniffing:            b.sniffing,
		}))
		clientTags = append(clientTags, spec.tag)
	}

	for _, c := range g.chains {
		if err := b.appendChainTargetOutbound(c, c.terminatingIdx); err != nil {
			return err
		}
	}

	b.appendClientPortRoutingRules(g.chains, clientTags)
	return nil
}

func (b *graphNodeBuilder) appendClientPortRoutingRules(chainsOnPort []validatedChain, clientTags []string) {
	if len(chainsOnPort) == 1 {
		target := clientChainTarget(chainsOnPort[0])
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), clientTags...),
			OutboundTag: target.outboundTag,
			BalancerTag: target.balancerTag,
		})
		return
	}

	// Chains #2..K (ordered by ID ASC) get per-User routing rules ahead of primary chain #1,
	// ONLY when they have at least 1 active user (never emit empty User: []!).
	for _, c := range chainsOnPort[1:] {
		users := b.compiled.usersByChain[c.cfg.ID]
		if len(users) == 0 {
			continue
		}
		emails := make([]string, len(users))
		for i, u := range users {
			emails[i] = u.Email
		}
		target := clientChainTarget(c)
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), clientTags...),
			User:        emails,
			OutboundTag: target.outboundTag,
			BalancerTag: target.balancerTag,
		})
	}
	primaryTarget := clientChainTarget(chainsOnPort[0])
	b.rules = append(b.rules, RoutingRule{
		Type:        "field",
		InboundTag:  append([]string(nil), clientTags...),
		OutboundTag: primaryTarget.outboundTag,
		BalancerTag: primaryTarget.balancerTag,
	})
}

func (b *graphNodeBuilder) appendOutboundUnique(tag string, raw json.RawMessage) error {
	if _, exists := b.seenOutTags[tag]; exists {
		return fmt.Errorf("xray: duplicate outbound tag %q on node %q", tag, b.vn.cfg.Name)
	}
	b.seenOutTags[tag] = struct{}{}
	b.outbounds = append(b.outbounds, raw)
	return nil
}

func (b *graphNodeBuilder) appendBalancerUnique(bal BalancerConfig) error {
	if _, exists := b.seenBalTags[bal.Tag]; exists {
		return fmt.Errorf("xray: duplicate balancer tag %q on node %q", bal.Tag, b.vn.cfg.Name)
	}
	b.seenBalTags[bal.Tag] = struct{}{}
	b.balancers = append(b.balancers, bal)
	return nil
}

func (b *graphNodeBuilder) appendGatewaySegment(c validatedChain, startIdx int) (int, string, error) {
	lastGWTag := ""
	r := startIdx
	for ; r < len(c.hops) && c.hops[r].Kind == ChainHopKindGateway; r++ {
		gwTag := fmt.Sprintf("gw-c%d-h%d", c.cfg.ID, c.hops[r].HopOrder)
		raw, err := canonicalizeUpstreamOutbound(gwTag, c.hops[r].GatewayOutbound)
		if err != nil {
			return 0, "", fmt.Errorf("xray: chain %d hop %d gateway outbound: %w", c.cfg.ID, c.hops[r].HopOrder, err)
		}
		if lastGWTag != "" {
			raw, err = InjectOutboundDialerProxy(raw, lastGWTag)
			if err != nil {
				return 0, "", fmt.Errorf("xray: chain %d hop %d dialerProxy: %w", c.cfg.ID, c.hops[r].HopOrder, err)
			}
		}
		if err := b.appendOutboundUnique(gwTag, raw); err != nil {
			return 0, "", err
		}
		lastGWTag = gwTag
	}
	return r, lastGWTag, nil
}

func (b *graphNodeBuilder) appendChainEgressOutbound(c validatedChain, dialerTag string) error {
	tag := fmt.Sprintf("egress-c%d", c.cfg.ID)
	switch c.cfg.EgressMode {
	case ChainModeDirect:
		if dialerTag != "" {
			return nil
		}
		raw, err := marshalFreedomOutbound(tag)
		if err != nil {
			return err
		}
		return b.appendOutboundUnique(tag, raw)
	case ChainModeGateway:
		raw, err := canonicalizeUpstreamOutbound(tag, c.cfg.GatewayOutbound)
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
		return fmt.Errorf("xray: chain %d unsupported egress_mode %q", c.cfg.ID, c.cfg.EgressMode)
	}
}

func (b *graphNodeBuilder) appendChainTargetOutbound(c validatedChain, curHopOrder int) error {
	nextIdx, lastGWTag, err := b.appendGatewaySegment(c, curHopOrder+1)
	if err != nil {
		return err
	}
	if nextIdx < len(c.hops) {
		nextHop := c.hops[nextIdx]
		nextVN := b.compiled.nodesByID[nextHop.NodeID]
		if HopUsesBalancer(nextHop) {
			return b.appendBalancedNextHopOutbounds(c.cfg.ID, nextHop, nextVN, lastGWTag)
		}
		tag := fmt.Sprintf("hop-c%d-h%d", c.cfg.ID, nextHop.HopOrder)
		raw, err := b.buildNextHopOutbound(tag, nextHop, nextVN, lastGWTag)
		if err != nil {
			return err
		}
		return b.appendOutboundUnique(tag, raw)
	}
	return b.appendChainEgressOutbound(c, lastGWTag)
}

func transitFamilyTagSuffix(concreteFamily string) string {
	if concreteFamily == TransitFamilyIPv6 {
		return "v6"
	}
	return "v4"
}

func (b *graphNodeBuilder) appendBalancedNextHopOutbounds(chainID int64, nextHop ChainHopConfig, nextVN validatedNode, dialerTag string) error {
	fbTag := strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	if IsPreferTransitFamily(nextHop.TransitFamily) {
		if fbTag == "" {
			return b.appendPreferNextHopOutbounds(chainID, nextHop, nextVN, dialerTag)
		}
		return b.appendPreferWithFallbackInboundOutbounds(chainID, nextHop, nextVN, fbTag, dialerTag)
	}
	return b.appendFallbackInboundOutbounds(chainID, nextHop, nextVN, fbTag, dialerTag)
}

func (b *graphNodeBuilder) appendFallbackInboundOutbounds(chainID int64, nextHop ChainHopConfig, nextVN validatedNode, fbInboundTag, dialerTag string) error {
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

func (b *graphNodeBuilder) appendPreferWithFallbackInboundOutbounds(chainID int64, nextHop ChainHopConfig, nextVN validatedNode, fbInboundTag, dialerTag string) error {
	primaryFam := PrimaryTransitFamily(nextHop.TransitFamily)
	secondaryFam := FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, transitFamilyTagSuffix(primaryFam))
	secondaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, transitFamilyTagSuffix(secondaryFam))
	fallbackTag := fmt.Sprintf("hop-c%d-h%d-fb", chainID, nextHop.HopOrder)

	primaryRaw, err := b.buildPublicNextHopOutboundForInbound(primaryTag, nextHop, nextVN, nextHop.TransitInboundTag, primaryFam, dialerTag)
	if err != nil {
		return err
	}
	secondaryRaw, err := b.buildPublicNextHopOutboundForInbound(secondaryTag, nextHop, nextVN, nextHop.TransitInboundTag, secondaryFam, dialerTag)
	if err != nil {
		return err
	}
	fallbackRaw, err := b.buildPublicNextHopOutboundForInbound(fallbackTag, nextHop, nextVN, fbInboundTag, TransitFamilyIPv4, dialerTag)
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

func (b *graphNodeBuilder) appendPreferNextHopOutbounds(chainID int64, nextHop ChainHopConfig, nextVN validatedNode, dialerTag string) error {
	primaryFam := PrimaryTransitFamily(nextHop.TransitFamily)
	fallbackFam := FallbackTransitFamily(nextHop.TransitFamily)
	primaryTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, transitFamilyTagSuffix(primaryFam))
	fallbackTag := fmt.Sprintf("hop-c%d-h%d-%s", chainID, nextHop.HopOrder, transitFamilyTagSuffix(fallbackFam))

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

func (b *graphNodeBuilder) buildNextHopOutbound(tag string, nextHop ChainHopConfig, nextVN validatedNode, dialerTag string) (json.RawMessage, error) {
	switch nextHop.TransitFamily {
	case TransitFamilyIPv4, TransitFamilyIPv6:
		return b.buildPublicNextHopOutbound(tag, nextHop, nextVN, nextHop.TransitFamily, dialerTag)
	case TransitFamilyWG0:
		if dialerTag != "" {
			return nil, errors.New("xray: wg0 transit cannot use dialerProxy")
		}
		nextPort, err := effectiveNodeTransitPort(nextVN)
		if err != nil {
			return nil, err
		}
		if nextVN.coreType == CoreTypeSingbox {
			return marshalWG0TCPTransitOutbound(tag, nextVN.cfg.WGIP, nextPort, nextHop.TransitUUID, b.transitKeepAlive)
		}
		td := b.compiled.defaults
		return marshalWG0TransitOutbound(
			tag, nextVN.cfg.WGIP, nextPort, nextHop.TransitUUID,
			td.xhttpMode, td.xhttpPath, td.xPadding, b.transitXMux, b.transitKeepAlive,
		)
	default:
		return nil, fmt.Errorf("xray: invalid transit_family %q", nextHop.TransitFamily)
	}
}

type transitDialEndpoint struct {
	address        string
	port           int
	securityMode   string
	domainStrategy string
	tlsSNI         string
	tlsALPN        []string
}

func resolvePublicTransitDialEndpoint(nextVN validatedNode, tin resolvedTransitInbound, concreteFamily string) (transitDialEndpoint, error) {
	secMode := firstSubNonEmpty(tin.securityMode, SecurityModeReality)
	port := tin.port
	if tin.cdnPort > 0 {
		port = tin.cdnPort
	} else if secMode == SecurityModeNone {
		port = DefaultPublicPort
	}

	addr, err := resolvePublicTransitDialAddr(nextVN, tin, secMode, concreteFamily)
	if err != nil {
		return transitDialEndpoint{}, err
	}
	ep := transitDialEndpoint{
		address:        addr,
		port:           port,
		securityMode:   secMode,
		domainStrategy: domainStrategyForDialAddr(addr, concreteFamily),
	}
	if err := populateTransitDialSecurity(&ep, nextVN, tin); err != nil {
		return transitDialEndpoint{}, err
	}
	return ep, nil
}

func resolvePublicTransitDialAddr(nextVN validatedNode, tin resolvedTransitInbound, secMode, concreteFamily string) (string, error) {
	if tin.cdnHost != "" {
		return tin.cdnHost, nil
	}
	if secMode == SecurityModeNone {
		addr := strings.TrimSpace(nextVN.cfg.PublicDomain)
		if addr == "" {
			return "", fmt.Errorf("xray: next hop node %q with transit_security_mode %q requires transit_cdn_host or public_domain", nextVN.cfg.Name, secMode)
		}
		return addr, nil
	}
	if concreteFamily == TransitFamilyIPv6 {
		return nextVN.cfg.PublicIPv6, nil
	}
	return nextVN.cfg.PublicIPv4, nil
}

func domainStrategyForDialAddr(addr, concreteFamily string) string {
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

func populateTransitDialSecurity(ep *transitDialEndpoint, nextVN validatedNode, tin resolvedTransitInbound) error {
	nextNode := nextVN.cfg
	if ep.securityMode == SecurityModeTLS || ep.securityMode == SecurityModeNone {
		cdnDomain := ""
		if tin.cdnHost != "" && !tin.cdnHostIsIP {
			cdnDomain = tin.cdnHost
		}
		tlsSNI := firstSubNonEmpty(tin.tlsSNI, strings.ToLower(strings.TrimSpace(nextNode.PublicDomain)), cdnDomain)
		if tlsSNI == "" {
			return fmt.Errorf("xray: next hop node %q tls transit requires transit_sni or public_domain", nextNode.Name)
		}
		ep.tlsSNI = tlsSNI
		ep.tlsALPN = append([]string(nil), tin.tlsALPN...)
		return nil
	}
	if err := ValidateSNI(tin.realitySNI); err != nil {
		return fmt.Errorf("xray: next hop node %q: %w", nextNode.Name, err)
	}
	if strings.TrimSpace(nextNode.RealityPublicKey) == "" {
		return fmt.Errorf("xray: next hop node %q missing reality_public_key", nextNode.Name)
	}
	shortID := firstTransitShortID(tin.shortIDs, nextNode.RealityShortID)
	if err := validateShortID(shortID); err != nil {
		return fmt.Errorf("xray: next hop node %q: %w", nextNode.Name, err)
	}
	return nil
}

func (b *graphNodeBuilder) buildPublicNextHopOutbound(tag string, nextHop ChainHopConfig, nextVN validatedNode, concreteFamily, dialerTag string) (json.RawMessage, error) {
	return b.buildPublicNextHopOutboundForInbound(tag, nextHop, nextVN, nextHop.TransitInboundTag, concreteFamily, dialerTag)
}

func (b *graphNodeBuilder) buildPublicNextHopOutboundForInbound(tag string, nextHop ChainHopConfig, nextVN validatedNode, inboundTag, concreteFamily, dialerTag string) (json.RawMessage, error) {
	td := b.compiled.defaults
	tin, err := resolveNodeTransitInbound(nextVN, inboundTag, td)
	if err != nil {
		return nil, err
	}
	ep, err := resolvePublicTransitDialEndpoint(nextVN, tin, concreteFamily)
	if err != nil {
		return nil, err
	}
	nextNode := nextVN.cfg
	fp := firstSubNonEmpty(b.vn.fingerprint, nextVN.fingerprint, td.fp)
	spx := firstSubNonEmpty(b.vn.spiderX, nextVN.spiderX, td.spiderX)
	if tin.tag != "" {
		fp = firstSubNonEmpty(tin.fingerprint, fp)
		spx = firstSubNonEmpty(tin.spiderX, spx)
	}
	xmux := b.transitXMux
	if tin.tag != "" && tin.transitXMux != nil {
		xmux = tin.transitXMux
	}
	return marshalTransitOutbound(transitOutboundOptions{
		tag:              tag,
		address:          ep.address,
		port:             ep.port,
		transitUUID:      nextHop.TransitUUID,
		transitTransport: tin.transport,
		securityMode:     ep.securityMode,
		fp:               fp,
		spx:              spx,
		realitySNI:       tin.realitySNI,
		realityPublicKey: nextNode.RealityPublicKey,
		realityShortID:   firstTransitShortID(tin.shortIDs, nextNode.RealityShortID),
		tlsSNI:           ep.tlsSNI,
		tlsALPN:          ep.tlsALPN,
		xhttpMode:        firstSubNonEmpty(tin.xhttpMode, td.xhttpMode),
		xhttpPath:        firstSubNonEmpty(tin.xhttpPath, td.xhttpPath),
		xhttpHost:        tin.xhttpHost,
		xPadding:         td.xPadding,
		xmux:             xmux,
		dialerTag:        dialerTag,
		domainStrategy:   ep.domainStrategy,
		tcpKeepAlive:     b.transitKeepAlive,
		wsPath:           tin.wsPath,
		wsHost:           tin.wsHost,
		grpcServiceName:  tin.grpcServiceName,
		httpUpgradePath:  tin.httpUpgradePath,
		httpUpgradeHost:  tin.httpUpgradeHost,
	})
}

func inspectTransitFamilies(edges []transitEdge) (needV4, needV6, needWG0 bool) {
	for _, e := range edges {
		switch e.hop.TransitFamily {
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

type transitListenerSpec struct {
	tag     string
	listen  string
	port    int
	sockopt *SockoptSettings
	isWG0   bool
}

func resolveTransitListenersWithPrefix(
	node NodeConfig,
	transitPort int,
	needV4, needV6, needWG0 bool,
	transitSecurityMode, transitNoneListenAddr, tagPrefix string,
) ([]transitListenerSpec, error) {
	if tagPrefix == "" {
		tagPrefix = "transit"
	}
	if transitSecurityMode == SecurityModeNone {
		return resolveNoneTransitListenersWithPrefix(node, transitPort, needV4 || needV6, needWG0, transitNoneListenAddr, tagPrefix)
	}
	if !needWG0 {
		specs := resolvePublicOnlyTransitListenersWithPrefix(transitPort, needV4, needV6, tagPrefix)
		if err := validateTransitListenersNoCollision(node.Name, specs); err != nil {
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
	if err := validateTransitListenersNoCollision(node.Name, specs); err != nil {
		return nil, err
	}
	return specs, nil
}

func resolveNoneTransitListenersWithPrefix(
	node NodeConfig,
	transitPort int,
	needPublic, needWG0 bool,
	transitNoneListenAddr, tagPrefix string,
) ([]transitListenerSpec, error) {
	var specs []transitListenerSpec
	if needPublic {
		listen := firstSubNonEmpty(strings.TrimSpace(transitNoneListenAddr), DefaultNoneListenAddr)
		var sockopt *SockoptSettings
		if listen == "::1" {
			sockopt = &SockoptSettings{V6Only: true}
		}
		specs = append(specs, transitListenerSpec{
			tag:     tagPrefix,
			listen:  listen,
			port:    transitPort,
			sockopt: sockopt,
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
		specs = append(specs, transitListenerSpec{
			tag:     tagPrefix + "-wg",
			listen:  strings.TrimSpace(node.WGIP),
			port:    transitPort,
			sockopt: wgSockopt,
			isWG0:   true,
		})
	}
	if err := validateTransitListenersNoCollision(node.Name, specs); err != nil {
		return nil, err
	}
	return specs, nil
}

func resolvePublicOnlyTransitListenersWithPrefix(transitPort int, needV4, needV6 bool, tagPrefix string) []transitListenerSpec {
	switch {
	case needV4 && needV6:
		return []transitListenerSpec{{tag: tagPrefix, listen: "::", port: transitPort}}
	case needV4:
		return []transitListenerSpec{{tag: tagPrefix + "-v4", listen: "0.0.0.0", port: transitPort}}
	case needV6:
		return []transitListenerSpec{{tag: tagPrefix + "-v6", listen: "::", port: transitPort, sockopt: &SockoptSettings{V6Only: true}}}
	default:
		return nil
	}
}

func resolveMixedTransitListenersWithPrefix(node NodeConfig, transitPort int, needV4, needV6 bool, wgAddr netip.Addr, tagPrefix string) ([]transitListenerSpec, error) {
	var specs []transitListenerSpec
	if needV4 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(node.PublicIPv4)
			if v4Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 transit on port %d", node.Name, transitPort)
			}
		}
		specs = append(specs, transitListenerSpec{tag: tagPrefix + "-v4", listen: v4Listen, port: transitPort})
	}
	if needV6 {
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(node.PublicIPv6)
			if v6Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 transit on port %d", node.Name, transitPort)
			}
		}
		specs = append(specs, transitListenerSpec{
			tag:     tagPrefix + "-v6",
			listen:  v6Listen,
			port:    transitPort,
			sockopt: &SockoptSettings{V6Only: true},
		})
	}
	var wgSockopt *SockoptSettings
	if wgAddr.Is6() {
		wgSockopt = &SockoptSettings{V6Only: true}
	}
	specs = append(specs, transitListenerSpec{
		tag:     tagPrefix + "-wg",
		listen:  strings.TrimSpace(node.WGIP),
		port:    transitPort,
		sockopt: wgSockopt,
		isWG0:   true,
	})
	return specs, nil
}

type portBindState struct {
	scope           string
	wildcardV4Tag   string
	wildcardV6Tag   string
	firstSpecV4Tag  string
	firstSpecV4Addr netip.Addr
	firstSpecV6Tag  string
	firstSpecV6Addr netip.Addr
	specificV4      map[netip.Addr]string
	specificV6      map[netip.Addr]string
}

func (s *portBindState) portLabel() string {
	if s.scope != "" {
		return s.scope + " port"
	}
	return "listener port"
}

func (s *portBindState) bindV4Wildcard(nodeName string, port int, tag string) error {
	if s.wildcardV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 wildcard collision between %s and %s", nodeName, s.portLabel(), port, s.wildcardV4Tag, tag)
	}
	if s.firstSpecV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 collision between %s (%s) and wildcard %s", nodeName, s.portLabel(), port, s.firstSpecV4Tag, s.firstSpecV4Addr, tag)
	}
	s.wildcardV4Tag = tag
	return nil
}

func (s *portBindState) bindV4Specific(nodeName string, port int, addr netip.Addr, tag string) error {
	if s.wildcardV4Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv4 collision between wildcard %s and %s (%s)", nodeName, s.portLabel(), port, s.wildcardV4Tag, tag, addr)
	}
	if existingTag, dup := s.specificV4[addr]; dup {
		return fmt.Errorf("xray: node %q %s %d duplicate IPv4 listen address %s between %s and %s", nodeName, s.portLabel(), port, addr, existingTag, tag)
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

func (s *portBindState) bindV6Wildcard(nodeName string, port int, tag string) error {
	if s.wildcardV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 wildcard collision between %s and %s", nodeName, s.portLabel(), port, s.wildcardV6Tag, tag)
	}
	if s.firstSpecV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 collision between %s (%s) and wildcard %s", nodeName, s.portLabel(), port, s.firstSpecV6Tag, s.firstSpecV6Addr, tag)
	}
	s.wildcardV6Tag = tag
	return nil
}

func (s *portBindState) bindV6Specific(nodeName string, port int, addr netip.Addr, tag string) error {
	if s.wildcardV6Tag != "" {
		return fmt.Errorf("xray: node %q %s %d IPv6 collision between wildcard %s and %s (%s)", nodeName, s.portLabel(), port, s.wildcardV6Tag, tag, addr)
	}
	if existingTag, dup := s.specificV6[addr]; dup {
		return fmt.Errorf("xray: node %q %s %d duplicate IPv6 listen address %s between %s and %s", nodeName, s.portLabel(), port, addr, existingTag, tag)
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

func validateTransitListenersNoCollision(nodeName string, specs []transitListenerSpec) error {
	byPort := make(map[int]*portBindState)
	for _, spec := range specs {
		addr, err := netip.ParseAddr(strings.TrimSpace(spec.listen))
		if err != nil || !addr.IsValid() {
			return fmt.Errorf("xray: node %q transit listener %s has invalid listen address %q", nodeName, spec.tag, spec.listen)
		}
		addr = addr.Unmap()
		state := byPort[spec.port]
		if state == nil {
			state = &portBindState{scope: "transit"}
			byPort[spec.port] = state
		}
		if err := recordPortBind(state, nodeName, spec, addr); err != nil {
			return err
		}
	}
	return nil
}

func recordPortBind(state *portBindState, nodeName string, spec transitListenerSpec, addr netip.Addr) error {
	v6Only := spec.sockopt != nil && spec.sockopt.V6Only
	if addr.Is4() {
		if addr.IsUnspecified() {
			return state.bindV4Wildcard(nodeName, spec.port, spec.tag)
		}
		return state.bindV4Specific(nodeName, spec.port, addr, spec.tag)
	}
	if addr.IsUnspecified() {
		if !v6Only {
			if err := state.bindV4Wildcard(nodeName, spec.port, spec.tag); err != nil {
				return err
			}
		}
		return state.bindV6Wildcard(nodeName, spec.port, spec.tag)
	}
	return state.bindV6Specific(nodeName, spec.port, addr, spec.tag)
}

func buildWG0TransitInbound(
	tag, listen string,
	port int,
	clients []VLESSClient,
	xhttpMode, xhttpPath, xPadding string,
	xmux *XHTTPXMuxSettings,
	tcpKeepAlive int,
	sniffing *SniffingConfig,
) InboundConfig {
	if clients == nil {
		clients = []VLESSClient{}
	}
	var baseSockopt *SockoptSettings
	if addr, err := netip.ParseAddr(listen); err == nil && addr.Is6() {
		baseSockopt = &SockoptSettings{V6Only: true}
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
				XMux:          cloneXHTTPXMux(xmux),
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
	xmux *XHTTPXMuxSettings,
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
				XMux:          cloneXHTTPXMux(xmux),
			},
			Sockopt: mergeSockoptKeepAlive(nil, "", tcpKeepAlive),
		},
	}
	return json.Marshal(obj)
}

func isSingboxTransitEdge(edge transitEdge, nodesByID map[int64]validatedNode) bool {
	idx := edge.hop.HopOrder - 1
	if idx < 0 || idx >= len(edge.chain.hops) {
		return false
	}
	prev := edge.chain.hops[idx]
	if prev.Kind != ChainHopKindNode {
		return false
	}
	return nodesByID[prev.NodeID].coreType == CoreTypeSingbox
}

func (b *graphNodeBuilder) appendWG0TransitInbounds(
	spec transitListenerSpec,
	transitPort int,
	wgXHTTPClients, wgTCPClients []VLESSClient,
) ([]string, error) {
	td := b.compiled.defaults
	switch {
	case len(wgXHTTPClients) > 0 && len(wgTCPClients) == 0:
		b.inbounds = append(b.inbounds, buildWG0TransitInbound(
			spec.tag, spec.listen, spec.port, wgXHTTPClients,
			td.xhttpMode, td.xhttpPath, td.xPadding,
			b.transitXMux, b.transitKeepAlive, b.sniffing,
		))
		return []string{spec.tag}, nil
	case len(wgXHTTPClients) == 0 && len(wgTCPClients) > 0:
		b.inbounds = append(b.inbounds, buildWG0TCPTransitInbound(
			spec.tag, spec.listen, spec.port, wgTCPClients, b.transitKeepAlive, b.sniffing,
		))
		return []string{spec.tag}, nil
	default:
		wgTCPPort := transitPort + 1
		if wgTCPPort > 65535 {
			return nil, fmt.Errorf("xray: node %q wg0 tcp transit port %d exceeds 65535", b.vn.cfg.Name, wgTCPPort)
		}
		if prev, exists := b.usedPorts[wgTCPPort]; exists {
			return nil, fmt.Errorf("xray: node %q port %d collision between %s and transit-wg-tcp", b.vn.cfg.Name, wgTCPPort, prev)
		}
		for _, g := range b.clientGroups {
			if g.listenPort == wgTCPPort {
				return nil, fmt.Errorf("xray: node %q client port %d collides with transit-wg-tcp (%d)", b.vn.cfg.Name, g.listenPort, wgTCPPort)
			}
		}
		b.usedPorts[wgTCPPort] = "transit-wg-tcp"
		b.inbounds = append(b.inbounds,
			buildWG0TransitInbound(
				spec.tag, spec.listen, spec.port, wgXHTTPClients,
				td.xhttpMode, td.xhttpPath, td.xPadding,
				b.transitXMux, b.transitKeepAlive, b.sniffing,
			),
			buildWG0TCPTransitInbound(
				"transit-wg-tcp", spec.listen, wgTCPPort, wgTCPClients, b.transitKeepAlive, b.sniffing,
			),
		)
		return []string{spec.tag, "transit-wg-tcp"}, nil
	}
}

func buildWG0TCPTransitInbound(
	tag, listen string,
	port int,
	clients []VLESSClient,
	tcpKeepAlive int,
	sniffing *SniffingConfig,
) InboundConfig {
	if clients == nil {
		clients = []VLESSClient{}
	}
	var baseSockopt *SockoptSettings
	if addr, err := netip.ParseAddr(listen); err == nil && addr.Is6() {
		baseSockopt = &SockoptSettings{V6Only: true}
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
