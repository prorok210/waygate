package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/xray"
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

func effectiveNodeCoreAndSNIMux(node store.Node) (coreType string, exitSNIMux bool, directPort int, serverNames []string) {
	coreType = normalizeNodeCoreType(node.CoreType)
	exitSNIMux = node.ExitSNIMux
	directPort = node.DirectPort
	realitySNI := strings.TrimSpace(node.RealitySNI)

	if raw := strings.TrimSpace(node.CoreConfigJSON); raw != "" && raw != "{}" && coreType == core.CoreTypeXray {
		var xc core.XrayCoreConfig
		if err := json.Unmarshal([]byte(raw), &xc); err == nil {
			if xc.ExitSNIMux != nil {
				exitSNIMux = *xc.ExitSNIMux
			}
			if xc.DirectPort > 0 {
				directPort = xc.DirectPort
			}
			if strings.TrimSpace(xc.RealitySNI) != "" {
				realitySNI = strings.TrimSpace(xc.RealitySNI)
			}
		}
	}
	if directPort <= 0 {
		directPort = xray.DefaultDirectPort
	}
	if normSNI := normalizeMirrorDomainInput(realitySNI); normSNI != "" {
		serverNames = []string{normSNI}
	}
	return coreType, exitSNIMux, directPort, serverNames
}

func buildNodeSNIMuxTarget(node store.Node) *proto.SNIMuxXrayTarget {
	coreType, exitSNIMux, directPort, serverNames := effectiveNodeCoreAndSNIMux(node)
	if coreType != core.CoreTypeXray || !exitSNIMux || len(serverNames) == 0 {
		return nil
	}
	return &proto.SNIMuxXrayTarget{
		Enabled:     true,
		TargetAddr:  net.JoinHostPort("127.0.0.1", strconv.Itoa(directPort)),
		ServerNames: serverNames,
	}
}

func needsAgentPrivilegedBind(listenMode string, listenPort int) bool {
	if listenPort <= 0 || listenPort >= 1024 {
		return false
	}
	return listenMode != store.MirrorListenModeHAProxySNI
}

func (m *MirrorManager) validateNodeListenModeCompatibility(
	ctx context.Context,
	node store.Node,
	domain, listenMode string,
) error {
	coreType, exitSNIMux, _, serverNames := effectiveNodeCoreAndSNIMux(node)
	switch listenMode {
	case store.MirrorListenModeAgentSNIMux:
		if coreType == core.CoreTypeHAProxy {
			return fmt.Errorf("%w: node %q uses haproxy; select listen_mode=haproxy_sni instead", ErrMirrorInvalid, node.Name)
		}
		if coreType == core.CoreTypeXray && !exitSNIMux {
			return fmt.Errorf("%w: xray node %q requires exit_sni_mux=true for agent_sni_mux on :443", ErrMirrorInvalid, node.Name)
		}
		if coreType == core.CoreTypeXray && containsFoldedDomain(serverNames, domain) {
			return fmt.Errorf("%w: mirror domain %s conflicts with node reality_sni", ErrMirrorConflict, domain)
		}
	case store.MirrorListenModeHAProxySNI:
		if coreType != core.CoreTypeHAProxy {
			return fmt.Errorf("%w: listen_mode=haproxy_sni requires core_type=haproxy (node %q uses %s)", ErrMirrorInvalid, node.Name, coreType)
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
		if (listenMode == store.MirrorListenModeHAProxySNI && sib.ListenMode == store.MirrorListenModeAgentSNIMux) ||
			(listenMode == store.MirrorListenModeAgentSNIMux && sib.ListenMode == store.MirrorListenModeHAProxySNI) {
			return fmt.Errorf("%w: cannot combine %s and %s on node %q", ErrMirrorConflict, listenMode, sib.ListenMode, nodeName)
		}
		if listenPort == 443 && sib.ListenPort == 443 && sib.ListenMode != listenMode {
			return fmt.Errorf("%w: node %q port 443 is already used with listen_mode %q", ErrMirrorConflict, nodeName, sib.ListenMode)
		}
		if listenMode == store.MirrorListenModeDedicatedPort && sib.ListenPort == listenPort && sib.Enabled {
			return fmt.Errorf("%w: node %q dedicated port %d is already assigned to mirror %s", ErrMirrorConflict, nodeName, listenPort, sib.Domain)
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
	if err := m.validateNodeListenModeCompatibility(ctx, node, domain, listenMode); err != nil {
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

func chainTerminatingDownstreamSNIs(c store.Chain, nodeID int64, nodeByID map[int64]store.Node) []string {
	if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole {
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
	_, _, _, snis := effectiveNodeCoreAndSNIMux(termNode)
	return snis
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
		if containsFoldedDomain(chainTerminatingDownstreamSNIs(c, nodeID, nodeByID), normDomain) {
			return fmt.Errorf("%w: mirror domain %s conflicts with chain %q downstream SNI on :443", ErrMirrorConflict, normDomain, c.Name)
		}
	}
	return nil
}

func applyPreflightAgentSNIMuxHints(
	nodeName, coreType string,
	exitSNIMux bool,
	serverNames []string,
	domain string,
	res *MirrorPreflightResult,
) {
	switch {
	case coreType == core.CoreTypeHAProxy:
		msg := fmt.Sprintf("node %q uses haproxy; select haproxy_sni instead of agent_sni_mux", nodeName)
		res.Errors = append(res.Errors, msg)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "use_haproxy_sni",
			Severity: "error",
			Message:  msg,
			Hint:     "Switch listen_mode to haproxy_sni so HAProxy forwards mirror SNI traffic on :443.",
		})
	case coreType == core.CoreTypeXray && !exitSNIMux:
		msg := fmt.Sprintf("xray node %q has exit_sni_mux disabled; agent_sni_mux cannot share :443 while Xray binds :443 directly", nodeName)
		res.Errors = append(res.Errors, msg)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "xray_exit_sni_mux_disabled",
			Severity: "error",
			Message:  msg,
			Hint:     "Enable exit_sni_mux=true in Node Config so Xray listens on 127.0.0.1:<direct_port> with AcceptProxyProtocol and waygate-agent owns :443.",
		})
	case coreType == core.CoreTypeXray && domain != "" && containsFoldedDomain(serverNames, domain):
		msg := fmt.Sprintf("mirror domain %s conflicts with node reality_sni", domain)
		res.Errors = append(res.Errors, msg)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "domain_conflicts_reality_sni",
			Severity: "error",
			Message:  msg,
			Hint:     "Choose a separate subscription mirror domain that differs from reality_sni.",
		})
	}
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
			Hint:     "Select agent_sni_mux (for Xray/none nodes) or dedicated_port instead.",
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
	coreType, exitSNIMux, _, serverNames := effectiveNodeCoreAndSNIMux(node)
	res.NodeCoreType = coreType
	if coreType == core.CoreTypeXray {
		res.ExitSNIMux = &exitSNIMux
	}

	switch listenMode {
	case store.MirrorListenModeAgentSNIMux:
		applyPreflightAgentSNIMuxHints(node.Name, coreType, exitSNIMux, serverNames, domain, res)
	case store.MirrorListenModeHAProxySNI:
		m.applyPreflightHAProxySNIHints(ctx, node, coreType, domain, res)
	}

	if res.NodeOnline && needsAgentPrivilegedBind(listenMode, listenPort) && !res.CanBindPrivilegedPort {
		msg := fmt.Sprintf("node agent lacks CAP_NET_BIND_SERVICE permission to bind privileged port %d", listenPort)
		res.Errors = append(res.Errors, msg)
		res.Hints = append(res.Hints, MirrorPreflightHint{
			Code:     "missing_cap_net_bind_service",
			Severity: "error",
			Message:  msg,
			Hint:     "Add a systemd drop-in override granting CAP_NET_BIND_SERVICE to waygate-agent.service and restart the agent.",
			Snippet:  systemdCapNetBindDropInSnippet,
		})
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
	if listenMode == store.MirrorListenModeDedicatedPort && item.ListenPort == port && item.Enabled {
		return fmt.Sprintf("dedicated port %d is already used by mirror %s on this node", port, item.Domain)
	}
	return ""
}

func (m *MirrorManager) syncHAProxyIfNeeded(ctx context.Context, node store.Node, mirrors []store.SubscriptionMirror) error {
	if normalizeNodeCoreType(node.CoreType) != core.CoreTypeHAProxy || m.syncNodeCore == nil {
		return nil
	}
	for _, mir := range mirrors {
		if mir.ListenMode == store.MirrorListenModeHAProxySNI {
			return m.syncNodeCore(ctx, node.ID)
		}
	}
	return nil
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
		return nil, nil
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
	return out, nil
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
