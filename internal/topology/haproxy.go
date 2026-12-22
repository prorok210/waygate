package topology

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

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

// EffectiveNodeSNIMux reports whether exit_sni_mux is enabled on vn, honoring CoreConfigJSON overrides.
func EffectiveNodeSNIMux(vn CompiledNode) bool {
	if vn.Hints.ExitSNIMux != nil {
		return *vn.Hints.ExitSNIMux
	}
	return vn.Cfg.ExitSNIMux
}

// EffectiveNodeDirectPort returns the effective local SNI-mux backend port for vn.
func EffectiveNodeDirectPort(vn CompiledNode) (int, error) {
	if vn.Hints.DirectPort > 0 {
		return vn.Hints.DirectPort, nil
	}
	return EffectiveDirectPort(vn.Cfg)
}

// EffectiveNodeXrayTargetPort returns the downstream port targeted on vn for an L4 chain with entryPort.
func EffectiveNodeXrayTargetPort(vn CompiledNode, entryPort int) int {
	if entryPort > 0 {
		return entryPort
	}
	if EffectiveNodeSNIMux(vn) {
		if vn.Hints.DirectPort > 0 {
			return vn.Hints.DirectPort
		}
		if vn.Cfg.DirectPort > 0 {
			return vn.Cfg.DirectPort
		}
		return DefaultDirectPort
	}
	return DefaultPublicPort
}

// ValidateNodeSNIMuxEntryPort rejects direct chain entry_port collisions with reserved direct_port
// when exit_sni_mux is enabled either on vn.Cfg or in vn.Hints (CoreConfigJSON).
func ValidateNodeSNIMuxEntryPort(chainID int64, entryPort int, vn CompiledNode) error {
	if !EffectiveNodeSNIMux(vn) || entryPort == 0 || entryPort == DefaultPublicPort {
		return nil
	}
	directPort, err := EffectiveNodeDirectPort(vn)
	if err != nil {
		return err
	}
	if entryPort == directPort {
		return fmt.Errorf(
			"xray: chain %d entry_port %d collides with direct_port (%d) reserved for behind_sni_mux on node %q (use entry_port 0 or %d for sni_mux, or choose another dedicated port)",
			chainID, entryPort, directPort, vn.Cfg.Name, DefaultPublicPort,
		)
	}
	return nil
}

// EffectiveChainTerminatingSNI returns the client-facing TLS/REALITY SNI terminated by c.
func EffectiveChainTerminatingSNI(c CompiledChain, termVN CompiledNode) string {
	inb := c.Inbound
	sec := FirstNonEmpty(inb.SecurityMode, termVN.SecurityMode)
	if strings.EqualFold(sec, SecurityModeTLS) {
		return FirstNonEmpty(strings.TrimSpace(inb.TLSSNI), strings.ToLower(strings.TrimSpace(termVN.Cfg.PublicDomain)))
	}
	if strings.EqualFold(sec, SecurityModeNone) {
		cdnDomain := ""
		if inb.CDNHost != "" && !inb.CDNHostIsIP {
			cdnDomain = inb.CDNHost
		}
		return FirstNonEmpty(strings.TrimSpace(inb.TLSSNI), strings.ToLower(strings.TrimSpace(termVN.Cfg.PublicDomain)), cdnDomain)
	}
	return FirstNonEmpty(strings.TrimSpace(inb.RealitySNI), strings.TrimSpace(termVN.Hints.RealitySNI), strings.TrimSpace(termVN.Cfg.RealitySNI))
}

func buildHAProxyEdges(chains []CompiledChain, nodesByID map[int64]CompiledNode) map[int64][]HAProxyEdge {
	edgesByNode := make(map[int64][]HAProxyEdge)
	for _, c := range chains {
		if c.TerminatingIdx < 0 || c.TerminatingIdx >= len(c.Hops) {
			continue
		}
		termVN := nodesByID[c.Hops[c.TerminatingIdx].NodeID]
		termSNI := EffectiveChainTerminatingSNI(c, termVN)
		for i, h := range c.Hops {
			if h.Kind != ChainHopKindNode || i+1 >= len(c.Hops) {
				continue
			}
			curVN := nodesByID[h.NodeID]
			if curVN.CoreType != CoreTypeHAProxy {
				continue
			}
			edgesByNode[curVN.Cfg.ID] = append(edgesByNode[curVN.Cfg.ID], buildSingleHAProxyEdge(c, i, curVN, termVN, termSNI, nodesByID))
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

func buildSingleHAProxyEdge(
	c CompiledChain,
	hopIdx int,
	curVN, termVN CompiledNode,
	termSNI string,
	nodesByID map[int64]CompiledNode,
) HAProxyEdge {
	nextHop := c.Hops[hopIdx+1]
	nextVN := nodesByID[nextHop.NodeID]

	entryPort := c.Cfg.EntryPort
	if entryPort == 0 {
		entryPort = curVN.Hints.HADefaultPort
		if entryPort <= 0 {
			entryPort = DefaultPublicPort
		}
	}

	downstreamAcceptProxy := curVN.Hints.HASendProxyV2
	if nextVN.CoreType != CoreTypeHAProxy && c.Inbound.AcceptProxyProtocol != nil {
		downstreamAcceptProxy = *c.Inbound.AcceptProxyProtocol
	}

	upstreamProxyV2 := false
	if hopIdx > 0 && c.Hops[hopIdx-1].Kind == ChainHopKindNode {
		prevVN := nodesByID[c.Hops[hopIdx-1].NodeID]
		if prevVN.CoreType == CoreTypeHAProxy {
			upstreamProxyV2 = prevVN.Hints.HASendProxyV2
		}
	}

	primaryFamily := PrimaryTransitFamily(nextHop.TransitFamily)
	backupAddr := ""
	if IsPreferTransitFamily(nextHop.TransitFamily) {
		backupAddr = haproxyEdgeTargetAddr(nextVN.Cfg, FallbackTransitFamily(nextHop.TransitFamily))
	}

	return HAProxyEdge{
		ChainID:               c.Cfg.ID,
		ChainName:             c.Cfg.Name,
		EntryPort:             entryPort,
		TransitFamily:         nextHop.TransitFamily,
		TargetAddr:            haproxyEdgeTargetAddr(nextVN.Cfg, primaryFamily),
		BackupTargetAddr:      backupAddr,
		TargetPort:            haproxyEdgeTargetPort(c, nextVN),
		DownstreamSNI:         termSNI,
		DownstreamAcceptProxy: downstreamAcceptProxy,
		UpstreamSendsProxyV2:  upstreamProxyV2,
		NextHopNodeID:         nextVN.Cfg.ID,
		NextHopName:           nextVN.Cfg.Name,
		NextHopCoreType:       nextVN.CoreType,
		TerminatingNodeID:     termVN.Cfg.ID,
		TerminatingNodeName:   termVN.Cfg.Name,
	}
}

func haproxyEdgeTargetAddr(n NodeConfig, family string) string {
	switch family {
	case TransitFamilyIPv6:
		return strings.TrimSpace(n.PublicIPv6)
	case TransitFamilyWG0:
		return strings.TrimSpace(n.WGIP)
	default:
		return strings.TrimSpace(n.PublicIPv4)
	}
}

func haproxyEdgeTargetPort(c CompiledChain, nextVN CompiledNode) int {
	entryPort := c.Cfg.EntryPort
	if nextVN.CoreType == CoreTypeHAProxy {
		if entryPort > 0 {
			return entryPort
		}
		if nextVN.Hints.HADefaultPort > 0 {
			return nextVN.Hints.HADefaultPort
		}
		return DefaultPublicPort
	}
	if c.Inbound.Port > 0 && (c.Cfg.ClientInboundTag != "" || nextVN.CoreType == CoreTypeSingbox) {
		return c.Inbound.Port
	}
	if entryPort > 0 {
		return entryPort
	}
	return EffectiveNodeXrayTargetPort(nextVN, 0)
}

func validateHAProxyEdges(nodesByID map[int64]CompiledNode, edgesByNode map[int64][]HAProxyEdge, rawModeNodeIDs map[int64]bool) error {
	nodeIDs := make([]int64, 0, len(edgesByNode))
	for id := range edgesByNode {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })

	for _, nodeID := range nodeIDs {
		vn := nodesByID[nodeID]
		if strings.EqualFold(strings.TrimSpace(vn.Cfg.ConfigMode), ConfigModeRaw) || rawModeNodeIDs[nodeID] {
			continue
		}
		if err := validateHAProxyNodeEdges(vn, edgesByNode[nodeID]); err != nil {
			return err
		}
	}
	return nil
}

func validateHAProxyNodeEdges(vn CompiledNode, edges []HAProxyEdge) error {
	byPort := make(map[int][]HAProxyEdge)
	for _, e := range edges {
		byPort[e.EntryPort] = append(byPort[e.EntryPort], e)
	}
	ports := make([]int, 0, len(byPort))
	for p := range byPort {
		ports = append(ports, p)
	}
	sort.Ints(ports)

	sniMode := FirstNonEmpty(vn.Hints.HASNIRoutingMode, SNIRoutingAuto)
	for _, port := range ports {
		if err := validateHAProxyPortEdges(vn, port, sniMode, byPort[port]); err != nil {
			return err
		}
	}
	return nil
}

func validateHAProxyPortEdges(vn CompiledNode, port int, sniMode string, edgesOnPort []HAProxyEdge) error {
	if len(edgesOnPort) == 0 {
		return nil
	}
	firstUpstream := edgesOnPort[0].UpstreamSendsProxyV2
	for _, e := range edgesOnPort[1:] {
		if e.UpstreamSendsProxyV2 != firstUpstream {
			return fmt.Errorf("core: haproxy node %q port %d mixes upstream send_proxy_v2 and plain TCP chains", vn.Cfg.Name, port)
		}
	}
	if len(edgesOnPort) > 1 && sniMode == SNIRoutingOff {
		return fmt.Errorf("core: haproxy node %q port %d has %d chains with sni_routing_mode=off", vn.Cfg.Name, port, len(edgesOnPort))
	}
	if sniMode == SNIRoutingAlways || (sniMode == SNIRoutingAuto && len(edgesOnPort) > 1) {
		if err := validateUniqueHAProxyEdgeSNIs(vn.Cfg.Name, port, edgesOnPort); err != nil {
			return err
		}
	}
	for _, e := range edgesOnPort {
		if err := validateHAProxyEdgeProxyV2(vn, e); err != nil {
			return err
		}
	}
	return nil
}

func validateUniqueHAProxyEdgeSNIs(nodeName string, port int, edgesOnPort []HAProxyEdge) error {
	seenSNI := make(map[string]int64, len(edgesOnPort))
	for _, e := range edgesOnPort {
		if err := validateHAProxyToken("downstream_sni", e.DownstreamSNI); err != nil {
			return fmt.Errorf("core: haproxy node %q port %d: %w", nodeName, port, err)
		}
		if err := ValidateSNI(e.DownstreamSNI); err != nil {
			return fmt.Errorf("core: haproxy node %q port %d: %w", nodeName, port, err)
		}
		lower := strings.ToLower(e.DownstreamSNI)
		if prevID, dup := seenSNI[lower]; dup {
			return fmt.Errorf("core: duplicate SNI %q on haproxy node %q port %d (chains %d and %d)", e.DownstreamSNI, nodeName, port, prevID, e.ChainID)
		}
		seenSNI[lower] = e.ChainID
	}
	return nil
}

func validateHAProxyEdgeProxyV2(vn CompiledNode, edge HAProxyEdge) error {
	if vn.Hints.HASendProxyV2 && !edge.DownstreamAcceptProxy {
		return fmt.Errorf("core: haproxy node %q chain %d sets send_proxy_v2=true but downstream %q has accept_proxy_protocol=false", vn.Cfg.Name, edge.ChainID, edge.NextHopName)
	}
	if !vn.Hints.HASendProxyV2 && edge.DownstreamAcceptProxy && edge.NextHopCoreType == CoreTypeXray {
		return fmt.Errorf("core: haproxy node %q chain %d sets send_proxy_v2=false but downstream %q requires accept_proxy_protocol=true", vn.Cfg.Name, edge.ChainID, edge.NextHopName)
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

type namedInboundKey struct {
	nodeID int64
	tag    string
}

type l4ProxyKey struct {
	nodeID     int64
	inboundTag string
	targetPort int
}

func validateSharedNamedInboundCoexistence(chains []CompiledChain, edgesByNode map[int64][]HAProxyEdge) error {
	directNamed := make(map[namedInboundKey]int64)
	chainByID := make(map[int64]CompiledChain, len(chains))
	for _, c := range chains {
		chainByID[c.Cfg.ID] = c
		if c.TerminatingIdx == 0 && c.Cfg.ClientInboundTag != "" && len(c.Hops) > 0 {
			directNamed[namedInboundKey{nodeID: c.Hops[0].NodeID, tag: c.Cfg.ClientInboundTag}] = c.Cfg.ID
		}
	}

	nodeIDs := make([]int64, 0, len(edgesByNode))
	for id := range edgesByNode {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })

	seenProxy := make(map[l4ProxyKey]bool)
	for _, nodeID := range nodeIDs {
		for _, e := range edgesByNode[nodeID] {
			if err := validateHAProxyEdgeCoexistence(e, chainByID, directNamed, seenProxy); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateHAProxyEdgeCoexistence(
	e HAProxyEdge,
	chainByID map[int64]CompiledChain,
	directNamed map[namedInboundKey]int64,
	seenProxy map[l4ProxyKey]bool,
) error {
	if e.NextHopCoreType == CoreTypeHAProxy {
		return nil
	}
	c, ok := chainByID[e.ChainID]
	if !ok {
		return nil
	}
	tag := c.Cfg.ClientInboundTag
	if tag != "" && e.TransitFamily != TransitFamilyWG0 {
		if directID, hasDirect := directNamed[namedInboundKey{nodeID: e.TerminatingNodeID, tag: tag}]; hasDirect {
			return fmt.Errorf(
				"core: named client_inbound %q on node %q cannot serve both direct chains and non-wg0 HAProxy L4 chains (chains %d and %d on port %d)",
				tag, e.TerminatingNodeName, directID, e.ChainID, e.TargetPort,
			)
		}
	}
	pk := l4ProxyKey{nodeID: e.TerminatingNodeID, inboundTag: tag, targetPort: e.TargetPort}
	if prev, exists := seenProxy[pk]; exists && prev != e.DownstreamAcceptProxy {
		return fmt.Errorf(
			"core: terminating node %q inbound %q port %d mixes incompatible HAProxy send_proxy_v2 settings across L4 chains",
			e.TerminatingNodeName, FormatInboundScope(tag), e.TargetPort,
		)
	}
	seenProxy[pk] = e.DownstreamAcceptProxy
	return nil
}
