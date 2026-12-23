package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	driverhaproxy "github.com/prorok210/waygate/internal/driver/haproxy"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const systemdCapNetBindDropInSnippet = `[Service]
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
AmbientCapabilities=CAP_NET_BIND_SERVICE`

// MirrorPreflightHint describes a structured actionable diagnostic returned by PreflightMirror.
type MirrorPreflightHint struct {
	Code     string `json:"code"`
	Severity string `json:"severity,omitempty"`
	Message  string `json:"message"`
	Hint     string `json:"hint,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

type nodeMirrorPorts struct {
	coreType                  string
	primaryInboundEnabled     bool
	exitSNIMux                bool
	directPort                int
	transitPort               int
	coverTLSPort              int
	haproxyDefaultPort        int
	namedClientPorts          map[int]string
	namedTransitPorts         map[int]string
	namedCoverTLSPorts        map[int]string
	namedTransitCoverTLSPorts map[int]string
	serverNames               []string
}

type nodePortCollision struct {
	code    string
	message string
	hint    string
}

func effectiveNodeMirrorPorts(node store.Node) nodeMirrorPorts {
	cfg := nodeMirrorPorts{
		coreType:              normalizeNodeCoreType(node.CoreType),
		primaryInboundEnabled: true,
		exitSNIMux:            node.ExitSNIMux,
		directPort:            node.DirectPort,
		transitPort:           node.TransitPort,
		coverTLSPort:          node.CoverTLSPort,
		haproxyDefaultPort:    topology.DefaultPublicPort,
	}
	realitySNI := strings.TrimSpace(node.RealitySNI)

	if raw := strings.TrimSpace(node.CoreConfigJSON); raw != "" && raw != "{}" {
		realitySNI = applyCoreConfigMirrorPorts(&cfg, raw, realitySNI)
	}
	if cfg.primaryInboundEnabled && cfg.directPort <= 0 {
		cfg.directPort = topology.DefaultDirectPort
	}
	if cfg.transitPort <= 0 {
		cfg.transitPort = topology.DefaultTransitPort
	}
	if normSNI := normalizeMirrorDomainInput(realitySNI); normSNI != "" {
		cfg.serverNames = []string{normSNI}
	}
	return cfg
}

func applyCoreConfigMirrorPorts(cfg *nodeMirrorPorts, raw, realitySNI string) string {
	switch cfg.coreType {
	case core.CoreTypeXray:
		var xc driverxray.XrayCoreConfig
		if err := json.Unmarshal([]byte(raw), &xc); err == nil {
			return applyXrayMirrorPorts(cfg, xc, realitySNI)
		}
	case core.CoreTypeHAProxy:
		var hc driverhaproxy.HAProxyCoreConfig
		if err := json.Unmarshal([]byte(raw), &hc); err == nil && hc.DefaultListenPort > 0 {
			cfg.haproxyDefaultPort = hc.DefaultListenPort
		}
	}
	return realitySNI
}

func applyXrayMirrorPorts(cfg *nodeMirrorPorts, xc driverxray.XrayCoreConfig, realitySNI string) string {
	cfg.primaryInboundEnabled = xc.EffectivePrimaryInboundEnabled()
	if xc.TransitPort > 0 {
		cfg.transitPort = xc.TransitPort
	}
	if cfg.primaryInboundEnabled {
		if xc.ExitSNIMux != nil {
			cfg.exitSNIMux = *xc.ExitSNIMux
		}
		if xc.DirectPort > 0 {
			cfg.directPort = xc.DirectPort
		}
		if xc.CoverTLSPort > 0 {
			cfg.coverTLSPort = xc.CoverTLSPort
		}
		if sni := strings.TrimSpace(xc.RealitySNI); sni != "" {
			realitySNI = sni
		}
		if strings.EqualFold(strings.TrimSpace(xc.SecurityMode), topology.SecurityModeTLS) {
			if tlsSNI := strings.TrimSpace(xc.TLSSNI); tlsSNI != "" {
				realitySNI = tlsSNI
			}
		}
	} else {
		cfg.exitSNIMux = false
		cfg.directPort = 0
		cfg.coverTLSPort = 0
		realitySNI = ""
	}
	primaryRealityMode := firstNonEmpty(strings.ToLower(strings.TrimSpace(xc.RealityMode)), topology.RealityModeSelfSteal)
	collectXrayNamedMirrorPorts(cfg, xc.ClientInbounds, primaryRealityMode)
	collectXrayNamedTransitMirrorPorts(cfg, xc.TransitInbounds, primaryRealityMode)
	return realitySNI
}

func collectXrayNamedTransitMirrorPorts(cfg *nodeMirrorPorts, inbounds []driverxray.XrayTransitInboundConfig, primaryRealityMode string) {
	for _, tin := range inbounds {
		if !tin.EffectiveEnabled() {
			continue
		}
		if tin.Port > 0 {
			if cfg.namedTransitPorts == nil {
				cfg.namedTransitPorts = make(map[int]string)
			}
			cfg.namedTransitPorts[tin.Port] = tin.Tag
		}
		sec := firstNonEmpty(strings.ToLower(strings.TrimSpace(tin.SecurityMode)), topology.SecurityModeReality)
		rm := firstNonEmpty(strings.ToLower(strings.TrimSpace(tin.RealityMode)), primaryRealityMode)
		if sec == topology.SecurityModeReality && rm == topology.RealityModeSelfSteal && tin.CoverTLSPort > 0 {
			if cfg.namedTransitCoverTLSPorts == nil {
				cfg.namedTransitCoverTLSPorts = make(map[int]string)
			}
			cfg.namedTransitCoverTLSPorts[tin.CoverTLSPort] = tin.Tag
		}
	}
}

func collectXrayNamedMirrorPorts(cfg *nodeMirrorPorts, inbounds []driverxray.XrayClientInboundConfig, primaryRealityMode string) {
	for _, inb := range inbounds {
		if !inb.EffectiveEnabled() {
			continue
		}
		if inb.Port > 0 {
			if cfg.namedClientPorts == nil {
				cfg.namedClientPorts = make(map[int]string)
			}
			cfg.namedClientPorts[inb.Port] = inb.Tag
		}
		sec := firstNonEmpty(strings.ToLower(strings.TrimSpace(inb.SecurityMode)), topology.SecurityModeReality)
		rm := firstNonEmpty(strings.ToLower(strings.TrimSpace(inb.RealityMode)), primaryRealityMode)
		if sec == topology.SecurityModeReality && rm == topology.RealityModeSelfSteal && inb.CoverTLSPort > 0 {
			if cfg.namedCoverTLSPorts == nil {
				cfg.namedCoverTLSPorts = make(map[int]string)
			}
			cfg.namedCoverTLSPorts[inb.CoverTLSPort] = inb.Tag
		}
	}
}

func needsAgentPrivilegedBind(listenMode string, listenPort int) bool {
	if listenPort <= 0 || listenPort >= 1024 {
		return false
	}
	return listenMode != store.MirrorListenModeHAProxySNI
}

func (m *MirrorManager) effectiveRegistry() *core.Registry {
	if m == nil {
		return effectiveCoreRegistry(nil)
	}
	return effectiveCoreRegistry(m.registry)
}

func checkStaticNodePortCollision(reg *core.Registry, node store.Node, cfg nodeMirrorPorts, listenPort int) *nodePortCollision {
	switch cfg.coreType {
	case core.CoreTypeXray:
		return checkXrayStaticPortCollision(node.Name, cfg, listenPort)
	case core.CoreTypeSingbox:
		return checkSingboxStaticPortCollision(reg, node, listenPort)
	case core.CoreTypeHAProxy:
		if listenPort == cfg.haproxyDefaultPort {
			return &nodePortCollision{
				code:    "port_conflicts_haproxy_port",
				message: fmt.Sprintf("port %d on haproxy node %q is occupied by HAProxy", listenPort, node.Name),
				hint:    "Select haproxy_sni to share :443 via HAProxy or choose a free dedicated_port (e.g. 8443 or 2096).",
			}
		}
	}
	return nil
}

func checkSingboxStaticPortCollision(reg *core.Registry, node store.Node, listenPort int) *nodePortCollision {
	reg = effectiveCoreRegistry(reg)
	nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
	if clientInbs, err := core.ResolveNodeClientInbounds(reg, nc); err == nil {
		for _, inb := range clientInbs {
			if !inb.Enabled || inb.Network == core.InboundNetworkUDP {
				continue
			}
			if inb.ListenPort == listenPort {
				return &nodePortCollision{
					code:    "port_conflicts_singbox_client_inbound_port",
					message: fmt.Sprintf("port %d on singbox node %q conflicts with sing-box client inbound %q", listenPort, node.Name, inb.Tag),
					hint:    "Choose a free unprivileged dedicated_port (e.g. 8443 or 2096) that does not collide with TCP sing-box inbounds.",
				}
			}
		}
	}
	if transitInbs, err := core.ResolveNodeTransitInbounds(reg, nc); err == nil {
		for _, tin := range transitInbs {
			if !tin.Enabled || tin.Network == core.InboundNetworkUDP {
				continue
			}
			if tin.ListenPort == listenPort {
				return &nodePortCollision{
					code:    "port_conflicts_singbox_transit_inbound_port",
					message: fmt.Sprintf("port %d on singbox node %q conflicts with sing-box transit inbound %q", listenPort, node.Name, tin.Tag),
					hint:    "Choose a free unprivileged dedicated_port (e.g. 8443 or 2096) that does not collide with TCP sing-box transit inbounds.",
				}
			}
		}
	}
	return nil
}

func proxyCoreOwnsTCPPort443(ctx context.Context, reg *core.Registry, st *store.Store, node store.Node) (string, bool) {
	ct := normalizeNodeCoreType(node.CoreType)
	switch ct {
	case core.CoreTypeNone:
		return "", false
	case core.CoreTypeHAProxy:
		return haproxyOwnsTCPPort443(ctx, st, node)
	default:
		if node.ExitSNIMux {
			return "external SNI proxy (exit_sni_mux=true)", true
		}
		nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
		if owner, owned := checkDriverInboundsOwnTCP443(reg, nc, ct); owned {
			return owner, true
		}
		return coverTLSOwnsTCPPort443(node, ct)
	}
}

func haproxyOwnsTCPPort443(ctx context.Context, st *store.Store, node store.Node) (string, bool) {
	if effectiveNodeMirrorPorts(node).haproxyDefaultPort == topology.DefaultPublicPort {
		return "haproxy", true
	}
	if st == nil || node.ID <= 0 {
		return "", false
	}
	chains, err := st.ListChainsUsingNode(ctx, node.ID, true)
	if err != nil {
		return "", false
	}
	for _, ch := range chains {
		if ch.EntryPort == 0 || ch.EntryPort == topology.DefaultPublicPort {
			return "haproxy chain frontend", true
		}
	}
	return "", false
}

func coverTLSOwnsTCPPort443(node store.Node, coreType string) (string, bool) {
	ports := effectiveNodeMirrorPorts(node)
	if ports.coverTLSPort == topology.DefaultPublicPort ||
		ports.namedCoverTLSPorts[topology.DefaultPublicPort] != "" ||
		ports.namedTransitCoverTLSPorts[topology.DefaultPublicPort] != "" {
		return coreType + " cover_tls_port", true
	}
	return "", false
}

func checkDriverInboundsOwnTCP443(reg *core.Registry, nc core.NodeContext, coreType string) (string, bool) {
	if clientInbs, err := core.ResolveNodeClientInbounds(reg, nc); err == nil {
		for _, inb := range clientInbs {
			if !inb.Enabled || inb.Network == core.InboundNetworkUDP {
				continue
			}
			if inb.BehindSNIMux {
				return "external SNI proxy (exit_sni_mux=true)", true
			}
			if inb.ListenPort == topology.DefaultPublicPort {
				return coreType + " client inbound", true
			}
		}
	}
	if transitInbs, err := core.ResolveNodeTransitInbounds(reg, nc); err == nil {
		for _, tin := range transitInbs {
			if !tin.Enabled || tin.Network == core.InboundNetworkUDP {
				continue
			}
			if tin.ListenPort == topology.DefaultPublicPort {
				return coreType + " transit inbound", true
			}
		}
	}
	return "", false
}

func checkXrayStaticPortCollision(nodeName string, cfg nodeMirrorPorts, listenPort int) *nodePortCollision {
	if cfg.primaryInboundEnabled && listenPort == topology.DefaultPublicPort {
		if cfg.exitSNIMux {
			return &nodePortCollision{
				code:    "port_conflicts_xray_443",
				message: fmt.Sprintf("port 443 on xray node %q is reserved for the external SNI proxy (exit_sni_mux=true)", nodeName),
				hint:    "Choose a free unprivileged dedicated_port (e.g. 2096) so waygate-agent stays outside the VPN data plane.",
			}
		}
		return &nodePortCollision{
			code:    "port_conflicts_xray_443",
			message: fmt.Sprintf("port 443 on xray node %q is occupied by Xray", nodeName),
			hint:    "Choose a free dedicated_port (e.g. 8443 or 2096) so waygate-agent stays outside the VPN data plane.",
		}
	}
	if cfg.primaryInboundEnabled && cfg.exitSNIMux && listenPort == cfg.directPort {
		return &nodePortCollision{
			code:    "port_conflicts_xray_direct_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray direct_port (exit_sni_mux=true)", listenPort, nodeName),
			hint:    "Choose a dedicated_port that does not collide with Xray direct_port (e.g. 2096).",
		}
	}
	if cfg.transitPort > 0 && listenPort == cfg.transitPort {
		return &nodePortCollision{
			code:    "port_conflicts_xray_transit_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray transit_port", listenPort, nodeName),
			hint:    "Choose a dedicated_port that does not collide with Xray transit_port.",
		}
	}
	if cfg.primaryInboundEnabled && cfg.coverTLSPort > 0 && listenPort == cfg.coverTLSPort {
		return &nodePortCollision{
			code:    "port_conflicts_xray_cover_tls_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray cover_tls_port", listenPort, nodeName),
			hint:    "Choose a dedicated_port that does not collide with Xray cover_tls_port.",
		}
	}
	return checkXrayNamedStaticPortCollision(nodeName, cfg, listenPort)
}

func checkXrayNamedStaticPortCollision(nodeName string, cfg nodeMirrorPorts, listenPort int) *nodePortCollision {
	if tag, hit := cfg.namedClientPorts[listenPort]; hit {
		return &nodePortCollision{
			code:    "port_conflicts_xray_client_inbound_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray client_inbound %q", listenPort, nodeName, tag),
			hint:    "Choose a dedicated_port that does not collide with any configured Xray client inbound.",
		}
	}
	if tag, hit := cfg.namedTransitPorts[listenPort]; hit {
		return &nodePortCollision{
			code:    "port_conflicts_xray_transit_inbound_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray transit_inbound %q", listenPort, nodeName, tag),
			hint:    "Choose a dedicated_port that does not collide with any configured Xray transit inbound.",
		}
	}
	if tag, hit := cfg.namedCoverTLSPorts[listenPort]; hit {
		return &nodePortCollision{
			code:    "port_conflicts_xray_cover_tls_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray client_inbound %q cover_tls_port", listenPort, nodeName, tag),
			hint:    "Choose a dedicated_port that does not collide with Xray cover_tls_port.",
		}
	}
	if tag, hit := cfg.namedTransitCoverTLSPorts[listenPort]; hit {
		return &nodePortCollision{
			code:    "port_conflicts_xray_cover_tls_port",
			message: fmt.Sprintf("port %d on xray node %q conflicts with Xray transit_inbound %q cover_tls_port", listenPort, nodeName, tag),
			hint:    "Choose a dedicated_port that does not collide with Xray cover_tls_port.",
		}
	}
	return nil
}

func (m *MirrorManager) checkChainEntryPortCollision(
	ctx context.Context,
	node store.Node,
	cfg nodeMirrorPorts,
	listenPort int,
) (*nodePortCollision, error) {
	if cfg.coreType != core.CoreTypeXray && cfg.coreType != core.CoreTypeHAProxy {
		return nil, nil
	}
	chains, err := m.store.ListChains(ctx)
	if err != nil || len(chains) == 0 {
		return nil, err
	}
	var nodeByID map[int64]store.Node
	for _, c := range chains {
		if !c.Enabled {
			continue
		}
		hops := sortedStoreChainHops(c.Hops)
		if len(hops) == 0 {
			continue
		}
		if col := m.matchChainEntryPortCollision(ctx, node, cfg, c, hops, listenPort, &nodeByID); col != nil {
			return col, nil
		}
	}
	return nil, nil
}

func (m *MirrorManager) matchChainEntryPortCollision(
	ctx context.Context,
	node store.Node,
	cfg nodeMirrorPorts,
	c store.Chain,
	hops []store.ChainHop,
	listenPort int,
	nodeByID *map[int64]store.Node,
) *nodePortCollision {
	if cfg.coreType == core.CoreTypeHAProxy {
		if !chainTouchesNodeID(hops, node.ID) {
			return nil
		}
		ep := c.EntryPort
		if ep == 0 {
			ep = cfg.haproxyDefaultPort
		}
		if listenPort == ep {
			return chainEntryCollision(node.Name, c.Name, listenPort)
		}
		return nil
	}
	if hops[0].IsNode() && hops[0].NodeIDValue() == node.ID {
		ep := effectiveXrayChainListenPort(m.effectiveRegistry(), node, c)
		if listenPort == ep {
			return chainEntryCollision(node.Name, c.Name, listenPort)
		}
	}
	if *nodeByID == nil {
		*nodeByID = m.loadNodeMapBestEffort(ctx)
	}
	if xrayHopPrecededByHAProxy(hops, node.ID, *nodeByID) {
		targetPort := resolveXrayL4TargetPortBestEffort(m.effectiveRegistry(), node, c.EntryPort, c.ClientInboundTag)
		if targetPort > 0 && listenPort == targetPort {
			return chainEntryCollision(node.Name, c.Name, listenPort)
		}
	}
	return nil
}

func (m *MirrorManager) loadNodeMapBestEffort(ctx context.Context) map[int64]store.Node {
	nodes, err := m.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return map[int64]store.Node{}
	}
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func xrayHopPrecededByHAProxy(hops []store.ChainHop, nodeID int64, nodeByID map[int64]store.Node) bool {
	for i := 1; i < len(hops); i++ {
		if !hops[i].IsNode() || hops[i].NodeIDValue() != nodeID {
			continue
		}
		if !hops[i-1].IsNode() {
			continue
		}
		if prev, ok := nodeByID[hops[i-1].NodeIDValue()]; ok && normalizeNodeCoreType(prev.CoreType) == core.CoreTypeHAProxy {
			return true
		}
	}
	return false
}

func chainEntryCollision(nodeName, chainName string, listenPort int) *nodePortCollision {
	return &nodePortCollision{
		code:    "port_conflicts_chain_entry_port",
		message: fmt.Sprintf("port %d on node %q conflicts with chain %q entry_port", listenPort, nodeName, chainName),
		hint:    "Choose a free dedicated_port that is not used by any chain on this node.",
	}
}

func (m *MirrorManager) checkDedicatedPortCollisions(
	ctx context.Context,
	node store.Node,
	cfg nodeMirrorPorts,
	listenPort int,
) (*nodePortCollision, error) {
	if col := checkStaticNodePortCollision(m.effectiveRegistry(), node, cfg, listenPort); col != nil {
		return col, nil
	}
	return m.checkChainEntryPortCollision(ctx, node, cfg, listenPort)
}

func (m *MirrorManager) validateNodeListenModeCompatibility(
	ctx context.Context,
	node store.Node,
	domain, listenMode string,
	listenPort int,
) error {
	cfg := effectiveNodeMirrorPorts(node)
	switch listenMode {
	case store.MirrorListenModeDedicatedPort:
		col, err := m.checkDedicatedPortCollisions(ctx, node, cfg, listenPort)
		if err != nil {
			return err
		}
		if col != nil {
			return fmt.Errorf("%w: %s", ErrMirrorConflict, col.message)
		}
	case store.MirrorListenModeHAProxySNI:
		if cfg.coreType != core.CoreTypeHAProxy {
			return fmt.Errorf("%w: listen_mode=haproxy_sni requires core_type=haproxy (node %q uses %s)", ErrMirrorInvalid, node.Name, cfg.coreType)
		}
		return m.checkHAProxyChainSNICollision(ctx, node.ID, domain)
	}
	return nil
}

func validateSiblingMirrorConflicts(
	nodeName string,
	siblings []store.SubscriptionMirror,
	excludeMirrorID int64,
	listenMode string,
	listenPort int,
) error {
	for _, sib := range siblings {
		if sib.ID == excludeMirrorID {
			continue
		}
		if listenPort == 443 && sib.ListenPort == 443 && sib.ListenMode != listenMode {
			return fmt.Errorf("%w: node %q port 443 is already used with listen_mode %q", ErrMirrorConflict, nodeName, sib.ListenMode)
		}
	}
	return nil
}

func (m *MirrorManager) validateMirrorNodeAndSiblings(
	ctx context.Context,
	node store.Node,
	excludeMirrorID int64,
	domain, listenMode string,
	listenPort int,
) error {
	if err := m.validateNodeListenModeCompatibility(ctx, node, domain, listenMode, listenPort); err != nil {
		return err
	}
	existing, err := m.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &node.ID})
	if err != nil {
		return err
	}
	return validateSiblingMirrorConflicts(node.Name, existing, excludeMirrorID, listenMode, listenPort)
}

func chainTouchesNodeID(hops []store.ChainHop, nodeID int64) bool {
	for _, h := range hops {
		if h.IsNode() && h.NodeIDValue() == nodeID {
			return true
		}
	}
	return false
}

func resolveXrayL4TargetPortBestEffort(reg *core.Registry, node store.Node, entryPort int, clientInboundTag string) int {
	port, err := topology.EffectiveChainL4TargetPortWithResolver(storeNodeToXrayNodeConfig(node), topology.ChainConfig{
		EntryPort:        entryPort,
		ClientInboundTag: clientInboundTag,
	}, effectiveCoreRegistry(reg).NodeParserResolver())
	if err == nil && port > 0 {
		return port
	}
	if entryPort > 0 {
		return entryPort
	}
	if node.ExitSNIMux {
		if node.DirectPort > 0 {
			return node.DirectPort
		}
		return topology.DefaultDirectPort
	}
	return topology.DefaultPublicPort
}

func effectiveXrayChainListenPort(reg *core.Registry, node store.Node, c store.Chain) int {
	if strings.TrimSpace(c.ClientInboundTag) != "" {
		return resolveXrayL4TargetPortBestEffort(reg, node, c.EntryPort, c.ClientInboundTag)
	}
	if c.EntryPort > 0 {
		return c.EntryPort
	}
	return topology.DefaultPublicPort
}

func chainTerminatingDownstreamSNIs(reg *core.Registry, c store.Chain, nodeID int64, nodeByID map[int64]store.Node) []string {
	if !c.Enabled || c.EgressMode == topology.ChainModeBlackhole {
		return nil
	}
	hops := sortedStoreChainHops(c.Hops)
	if !chainTouchesNodeID(hops, nodeID) {
		return nil
	}
	termIdx := resolveStoreChainTerminatingIdx(hops, nodeByID)
	if termIdx < 0 || termIdx >= len(hops) || !hops[termIdx].IsNode() {
		return nil
	}
	termNode, ok := nodeByID[hops[termIdx].NodeIDValue()]
	if !ok {
		return nil
	}
	if inbounds, err := core.ResolveNodeClientInbounds(effectiveCoreRegistry(reg), core.NodeContextFromNode(storeNodeToXrayNodeConfig(termNode))); err == nil {
		if desc, found := core.FindClientInbound(inbounds, c.ClientInboundTag); found {
			if normSNI := normalizeMirrorDomainInput(desc.SNI); normSNI != "" {
				return []string{normSNI}
			}
			return nil
		}
	}
	return effectiveNodeMirrorPorts(termNode).serverNames
}

func (m *MirrorManager) checkHAProxyChainSNICollision(ctx context.Context, nodeID int64, domain string) error {
	chains, err := m.store.ListChains(ctx)
	if err != nil || len(chains) == 0 {
		return err
	}
	nodes, err := m.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return err
	}
	nodeByID := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}
	normDomain := normalizeMirrorDomainInput(domain)
	for _, c := range chains {
		if containsFoldedDomain(chainTerminatingDownstreamSNIs(m.effectiveRegistry(), c, nodeID, nodeByID), normDomain) {
			return fmt.Errorf("%w: mirror domain %s conflicts with chain %q downstream SNI on :443", ErrMirrorConflict, normDomain, c.Name)
		}
	}
	return nil
}

func (m *MirrorManager) applyPreflightHAProxySNIHints(
	ctx context.Context,
	node store.Node,
	coreType, domain string,
	res *MirrorPreflightResult,
) {
	if coreType != core.CoreTypeHAProxy {
		msg := fmt.Sprintf("listen_mode haproxy_sni requires core_type=haproxy (node %q uses %s)", node.Name, coreType)
		res.Errors = append(res.Errors, msg)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "haproxy_required",
			Severity: "error",
			Message:  msg,
			Hint:     "Select dedicated_port instead.",
		})
		return
	}
	if normalizeNodeConfigMode(node.ConfigMode) == core.ConfigModeRaw {
		warn := fmt.Sprintf("haproxy node %q uses raw config_mode; ensure waygate_sub_mirror ACL and backend are configured manually", node.Name)
		res.Warnings = append(res.Warnings, warn)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "haproxy_raw_manual_acl",
			Severity: "warning",
			Message:  warn,
		})
	}
	if domain != "" {
		if cerr := m.checkHAProxyChainSNICollision(ctx, node.ID, domain); cerr != nil {
			res.Errors = append(res.Errors, cerr.Error())
			res.Hints = append(res.Hints, MirrorPreflightHint{
				Code:     "domain_conflicts_chain_sni",
				Severity: "error",
				Message:  cerr.Error(),
			})
		}
	}
}

func (m *MirrorManager) applyPreflightNodeModeAndHints(
	ctx context.Context,
	node store.Node,
	domain, listenMode string,
	listenPort int,
	res *MirrorPreflightResult,
) {
	cfg := effectiveNodeMirrorPorts(node)
	res.NodeCoreType = cfg.coreType
	if cfg.coreType == core.CoreTypeXray {
		exitMux := cfg.exitSNIMux
		res.ExitSNIMux = &exitMux
	}

	switch listenMode {
	case store.MirrorListenModeDedicatedPort:
		if listenPort > 0 {
			if col, err := m.checkDedicatedPortCollisions(ctx, node, cfg, listenPort); err == nil && col != nil {
				res.PortConflict = true
				res.Errors = append(res.Errors, col.message)
				res.Hints = append(res.Hints, MirrorPreflightHint{
					Code:     col.code,
					Severity: "error",
					Message:  col.message,
					Hint:     col.hint,
				})
			}
		}
	case store.MirrorListenModeHAProxySNI:
		m.applyPreflightHAProxySNIHints(ctx, node, cfg.coreType, domain, res)
	}

	if res.NodeOnline && needsAgentPrivilegedBind(listenMode, listenPort) && !res.CanBindPrivilegedPort {
		if cfg.coreType == core.CoreTypeNone {
			msg := fmt.Sprintf("node agent lacks CAP_NET_BIND_SERVICE permission to bind privileged port %d", listenPort)
			res.Errors = append(res.Errors, msg)
			res.Hints = append(res.Hints, MirrorPreflightHint{
				Code:     "missing_cap_net_bind_service",
				Severity: "error",
				Message:  msg,
				Hint:     "Add a systemd drop-in override granting CAP_NET_BIND_SERVICE to waygate-agent.service (for core_type=none nodes) and restart the agent, or choose a port 1024-65535.",
				Snippet:  systemdCapNetBindDropInSnippet,
			})
		} else if !res.PortConflict {
			msg := fmt.Sprintf("node agent lacks permission to bind privileged port %d", listenPort)
			res.Errors = append(res.Errors, msg)
			res.Hints = append(res.Hints, MirrorPreflightHint{
				Code:     "privileged_port_unprivileged_agent",
				Severity: "error",
				Message:  msg,
				Hint:     "Choose an unprivileged dedicated_port (1024-65535, e.g. 8443 or 2096).",
			})
		}
	}
}

func (m *MirrorManager) checkPreflightPortAndModeConflicts(
	ctx context.Context,
	nodeID, excludeMirrorID int64,
	domain, listenMode string,
	port int,
	res *MirrorPreflightResult,
) {
	if port <= 0 {
		return
	}
	existing, err := m.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return
	}
	for _, item := range existing {
		if excludeMirrorID > 0 && item.ID == excludeMirrorID {
			continue
		}
		if msg := mirrorPortConflictError(item, nodeID, domain, listenMode, port); msg != "" {
			res.PortConflict = true
			res.Errors = append(res.Errors, msg)
			return
		}
	}
}

func mirrorPortConflictError(
	item store.SubscriptionMirror,
	nodeID int64,
	domain, listenMode string,
	port int,
) string {
	if domain != "" && item.Domain == domain && item.ListenPort == port {
		return fmt.Sprintf("domain %s on port %d is already configured", domain, port)
	}
	if item.NodeID != nodeID {
		return ""
	}
	if port == 443 && item.ListenPort == 443 && item.ListenMode != listenMode {
		return fmt.Sprintf("port 443 on node already uses listen_mode %q", item.ListenMode)
	}
	return ""
}

func (m *MirrorManager) effectiveHAProxyMirrorPort() int {
	if m != nil && m.haproxyMirrorPort > 0 {
		return m.haproxyMirrorPort
	}
	return proto.DefaultHAProxyMirrorLoopbackPort
}

func loadHAProxyMirrorsFromStore(ctx context.Context, st *store.Store, backendPort int) (map[int64]core.HAProxyMirrorConfig, error) {
	if st == nil {
		return nil, nil
	}
	mirrors, err := st.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return nil, err
	}
	return buildHAProxyMirrorsMap(mirrors, backendPort), nil
}

func buildHAProxyMirrorsMap(mirrors []store.SubscriptionMirror, backendPort int) map[int64]core.HAProxyMirrorConfig {
	if backendPort <= 0 {
		backendPort = proto.DefaultHAProxyMirrorLoopbackPort
	}
	byNode := make(map[int64][]string)
	for _, mir := range mirrors {
		if !mir.Enabled || mir.ListenMode != store.MirrorListenModeHAProxySNI {
			continue
		}
		byNode[mir.NodeID] = append(byNode[mir.NodeID], mir.Domain)
	}
	if len(byNode) == 0 {
		return nil
	}
	out := make(map[int64]core.HAProxyMirrorConfig, len(byNode))
	for nodeID, domains := range byNode {
		sort.Strings(domains)
		out[nodeID] = core.HAProxyMirrorConfig{
			Domains:     domains,
			BackendAddr: "127.0.0.1",
			BackendPort: backendPort,
		}
	}
	return out
}

func containsFoldedDomain(list []string, candidate string) bool {
	target := normalizeMirrorDomainInput(candidate)
	if target == "" {
		return false
	}
	for _, item := range list {
		if normalizeMirrorDomainInput(item) == target {
			return true
		}
	}
	return false
}
