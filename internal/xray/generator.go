package xray

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

var (
	// blockedPrivateDomains blocks loopback, mDNS, and internal hostnames before
	// IP resolution or any inboundTag forwarding rules.
	blockedPrivateDomains = []string{
		"localhost",
		"domain:localhost",
		"domain:local",
		"domain:internal",
		"domain:localdomain",
		"domain:arpa",
		"domain:home.arpa",
		"ip6-localhost",
		"ip6-loopback",
	}

	// blockedPrivateCIDRs is an explicit, geoip.dat-independent list of private,
	// loopback, link-local/IMDS, CGNAT, NAT64, IPv4-translated (SIIT), ULA,
	// multicast, and reserved IPv4/IPv6 ranges.
	// Note: ::ffff:0:0/96 (IPv4-mapped IPv6) is intentionally omitted because
	// Xray-core unmaps IPv4-mapped addresses to IPv4 before CIDR matching and
	// rejects IPv4-mapped CIDRs with prefix length > 32.
	blockedPrivateCIDRs = []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.88.99.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/96",
		"::ffff:0:0:0/96",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2002::/16",
		"fc00::/7",
		"fe80::/10",
		"fec0::/10",
		"ff00::/8",
	}
)

// baseRoutingRules returns the mandatory prefix of fail-closed routing rules shared
// by relay and exit nodes: API loopback rule followed by explicit local-domain,
// explicit private/reserved CIDR, and BitTorrent block rules before any forwarding rule.
func baseRoutingRules() []RoutingRule {
	return []RoutingRule{
		{Type: "field", InboundTag: []string{"api"}, OutboundTag: "api"},
		{Type: "field", Domain: append([]string(nil), blockedPrivateDomains...), OutboundTag: "block"},
		{Type: "field", IP: append([]string(nil), blockedPrivateCIDRs...), OutboundTag: "block"},
		{Type: "field", Protocol: []string{"bittorrent"}, OutboundTag: "block"},
	}
}

// ConfigHash returns the lowercase hex SHA-256 digest of a rendered Xray JSON configuration.
func ConfigHash(cfgJSON []byte) string {
	sum := sha256.Sum256(cfgJSON)
	return hex.EncodeToString(sum[:])
}

// MarshalDeterministic serializes an Xray Config into canonical, deterministically ordered JSON.
func MarshalDeterministic(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("xray: config is nil")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("xray: marshal config: %w", err)
	}
	return append(data, '\n'), nil
}

// GenerateNodeConfig builds, validates, and deterministically serializes the Xray JSON
// configuration for the named node, returning the JSON bytes and its SHA-256 ConfigHash.
func GenerateNodeConfig(state ClusterState, nodeName string) ([]byte, string, error) {
	cfg, err := BuildNodeConfig(state, nodeName)
	if err != nil {
		return nil, "", err
	}
	raw, err := MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", err
	}
	return raw, ConfigHash(raw), nil
}

// BuildNodeConfig builds the Xray Config for nodeName, dispatching to the graph
// chain compiler when state.Chains is populated or legacy role-based synthesis otherwise.
func BuildNodeConfig(state ClusterState, nodeName string) (*Config, error) {
	if len(state.Chains) > 0 {
		return buildGraphNodeConfig(state, nodeName)
	}
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	switch node.Role {
	case RoleNode, "":
		if _, err := validateNodeRecord(node); err != nil {
			return nil, err
		}
		td, err := resolveTransportDefaults(state)
		if err != nil {
			return nil, err
		}
		return buildMinimalFailClosedConfig(td.apiPort)
	case RoleRelay:
		return BuildRelayConfig(state, nodeName)
	case RoleExit:
		return BuildExitConfig(state, nodeName)
	default:
		return nil, fmt.Errorf("xray: unsupported node role %q", node.Role)
	}
}

type transportDefaults struct {
	apiPort   int
	xhttpPath string
	xhttpMode string
	xPadding  string
	fp        string
}

type relayExitTarget struct {
	node        NodeConfig
	hasV4       bool
	hasV6       bool
	transitPort int
}

type relayBuildContext struct {
	node            NodeConfig
	hasV4           bool
	hasV6           bool
	clientTransport string
	clientFlow      string
	realityDest     string
	exit            relayExitTarget
	defaults        transportDefaults
}

type exitPortPlan struct {
	transitPort    int
	directPort     int
	directListenV4 string
	directListenV6 string
}

// BuildRelayConfig builds a fail-closed Xray configuration for a relay node.
func BuildRelayConfig(state ClusterState, nodeName string) (*Config, error) {
	ctx, slots, usersBySlot, err := prepareRelayBuild(state, nodeName)
	if err != nil {
		return nil, err
	}

	usedPorts := map[int]string{ctx.defaults.apiPort: "api"}
	inbounds := []InboundConfig{buildAPIInbound(ctx.defaults.apiPort)}
	var outbounds []json.RawMessage
	rules := baseRoutingRules()

	for _, slot := range slots {
		if slot.Mode == SlotModeBlackhole {
			continue
		}
		port, err := resolveRelaySlotPort(ctx.node, slot.Slot, usedPorts)
		if err != nil {
			return nil, err
		}
		inbounds = append(inbounds, buildRelaySlotInbounds(ctx, slot.Slot, port, usersBySlot[slot.Slot])...)
		slotOutbounds, err := buildRelaySlotTransitOutbounds(ctx, slot)
		if err != nil {
			return nil, err
		}
		outbounds = append(outbounds, slotOutbounds...)
		rules = append(rules, buildRelaySlotRoutingRules(ctx, slot.Slot)...)
	}

	blockRaw, err := marshalBlackholeOutbound("block")
	if err != nil {
		return nil, err
	}
	outbounds = append(outbounds, blockRaw)

	// Fail-closed catch-all rule.
	rules = append(rules, RoutingRule{
		Type:        "field",
		Network:     "tcp,udp",
		OutboundTag: "block",
	})

	return assembleConfig(inbounds, outbounds, rules), nil
}

func prepareRelayBuild(state ClusterState, nodeName string) (relayBuildContext, []EgressSlot, map[int][]UserEntry, error) {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	if node.Role != RoleRelay {
		return relayBuildContext{}, nil, nil, fmt.Errorf("xray: node %q has role %q, expected %q", node.Name, node.Role, RoleRelay)
	}
	hasV4, hasV6, err := validateNodeIPs(node)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	clientTransport, err := NormalizeClientTransport(node.ClientTransport)
	if err != nil {
		return relayBuildContext{}, nil, nil, fmt.Errorf("xray: relay node %q: %w", node.Name, err)
	}

	realityDest, err := resolveRealityDest(node, CollectClusterIPs(state.Nodes))
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	if err := validateServerRealityParams(node); err != nil {
		return relayBuildContext{}, nil, nil, err
	}

	exitTarget, err := resolveRelayExitTarget(state.Nodes, node)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	slots, err := normalizeSlots(state.Slots)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	usersBySlot, err := groupActiveUsersBySlot(state.Users)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	td, err := resolveTransportDefaults(state)
	if err != nil {
		return relayBuildContext{}, nil, nil, err
	}
	if (node.RealityMode == "" || node.RealityMode == RealityModeSelfSteal) && node.CoverTLSPort == td.apiPort {
		return relayBuildContext{}, nil, nil, fmt.Errorf("xray: relay node %q cover_tls_port (%d) must not equal api port (%d)", node.Name, node.CoverTLSPort, td.apiPort)
	}

	return relayBuildContext{
		node:            node,
		hasV4:           hasV4,
		hasV6:           hasV6,
		clientTransport: clientTransport,
		clientFlow:      clientFlowForTransport(clientTransport),
		realityDest:     realityDest,
		exit:            exitTarget,
		defaults:        td,
	}, slots, usersBySlot, nil
}

func resolveRelayExitTarget(nodes []NodeConfig, relay NodeConfig) (relayExitTarget, error) {
	exitNode, err := selectExitNodeForRelay(nodes, relay)
	if err != nil {
		return relayExitTarget{}, err
	}
	exitHasV4, exitHasV6, err := validateNodeIPs(exitNode)
	if err != nil {
		return relayExitTarget{}, err
	}
	if err := ValidateSNI(exitNode.RealitySNI); err != nil {
		return relayExitTarget{}, fmt.Errorf("xray: exit node %q: %w", exitNode.Name, err)
	}
	if strings.TrimSpace(exitNode.RealityPublicKey) == "" {
		return relayExitTarget{}, fmt.Errorf("xray: exit node %q missing reality_public_key", exitNode.Name)
	}
	if err := validateShortID(exitNode.RealityShortID); err != nil {
		return relayExitTarget{}, fmt.Errorf("xray: exit node %q: %w", exitNode.Name, err)
	}
	exitTransitPort := exitNode.TransitPort
	if exitTransitPort == 0 {
		exitTransitPort = DefaultTransitPort
	}
	if exitTransitPort < 1 || exitTransitPort > 65535 {
		return relayExitTarget{}, fmt.Errorf("xray: exit node %q has invalid transit_port %d", exitNode.Name, exitTransitPort)
	}
	return relayExitTarget{
		node:        exitNode,
		hasV4:       exitHasV4,
		hasV6:       exitHasV6,
		transitPort: exitTransitPort,
	}, nil
}

func resolveRelaySlotPort(node NodeConfig, slot int, usedPorts map[int]string) (int, error) {
	port := DefaultPublicPort
	if slot != 0 {
		port = node.RelaySlotPorts[slot]
		if port < 1 || port > 65535 {
			return 0, fmt.Errorf("xray: relay node %q missing valid relay_slot_ports entry for active slot %d", node.Name, slot)
		}
	}
	if prev, exists := usedPorts[port]; exists {
		return 0, fmt.Errorf("xray: relay node %q port %d collision between %s and slot-%d", node.Name, port, prev, slot)
	}
	usedPorts[port] = fmt.Sprintf("slot-%d", slot)
	return port, nil
}

func buildRelaySlotInbounds(ctx relayBuildContext, slot, port int, users []UserEntry) []InboundConfig {
	clients := toVLESSClients(users, ctx.clientFlow)
	var out []InboundConfig
	if ctx.hasV4 {
		out = append(out, buildVLESSInbound(
			fmt.Sprintf("slot-%d-v4", slot), "0.0.0.0", port, clients, ctx.clientTransport,
			ctx.realityDest, ctx.node.RealitySNI, ctx.node.RealityPrivateKey, ctx.node.RealityShortID,
			ctx.defaults.xhttpMode, ctx.defaults.xhttpPath, ctx.defaults.xPadding, nil,
		))
	}
	if ctx.hasV6 {
		out = append(out, buildVLESSInbound(
			fmt.Sprintf("slot-%d-v6", slot), "::", port, clients, ctx.clientTransport,
			ctx.realityDest, ctx.node.RealitySNI, ctx.node.RealityPrivateKey, ctx.node.RealityShortID,
			ctx.defaults.xhttpMode, ctx.defaults.xhttpPath, ctx.defaults.xPadding, &SockoptSettings{V6Only: true},
		))
	}
	return out
}

func buildRelaySlotTransitOutbounds(ctx relayBuildContext, slot EgressSlot) ([]json.RawMessage, error) {
	outTagV4, outTagV6 := transitOutboundTags(slot.Slot)
	var out []json.RawMessage
	if ctx.exit.hasV4 {
		raw, err := marshalTransitOutbound(
			outTagV4, ctx.exit.node.PublicIPv4, ctx.exit.transitPort, slot.TransitUUID,
			ctx.defaults.fp, ctx.exit.node.RealitySNI, ctx.exit.node.RealityPublicKey, ctx.exit.node.RealityShortID,
			ctx.defaults.xhttpMode, ctx.defaults.xhttpPath, ctx.defaults.xPadding,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	if ctx.exit.hasV6 {
		raw, err := marshalTransitOutbound(
			outTagV6, ctx.exit.node.PublicIPv6, ctx.exit.transitPort, slot.TransitUUID,
			ctx.defaults.fp, ctx.exit.node.RealitySNI, ctx.exit.node.RealityPublicKey, ctx.exit.node.RealityShortID,
			ctx.defaults.xhttpMode, ctx.defaults.xhttpPath, ctx.defaults.xPadding,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}

func buildRelaySlotRoutingRules(ctx relayBuildContext, slot int) []RoutingRule {
	outTagV4, outTagV6 := transitOutboundTags(slot)
	var rules []RoutingRule
	if ctx.hasV4 {
		target := outTagV4
		if !ctx.exit.hasV4 {
			target = outTagV6
		}
		rules = append(rules, RoutingRule{
			Type:        "field",
			InboundTag:  []string{fmt.Sprintf("slot-%d-v4", slot)},
			OutboundTag: target,
		})
	}
	if ctx.hasV6 {
		target := outTagV6
		if !ctx.exit.hasV6 {
			target = outTagV4
		}
		rules = append(rules, RoutingRule{
			Type:        "field",
			InboundTag:  []string{fmt.Sprintf("slot-%d-v6", slot)},
			OutboundTag: target,
		})
	}
	return rules
}

// BuildExitConfig builds a fail-closed Xray configuration for an exit node.
func BuildExitConfig(state ClusterState, nodeName string) (*Config, error) {
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	if err := validateExitNodeRole(node); err != nil {
		return nil, err
	}
	hasV4, hasV6, err := validateNodeIPs(node)
	if err != nil {
		return nil, err
	}
	clientTransport, err := NormalizeClientTransport(node.ClientTransport)
	if err != nil {
		return nil, fmt.Errorf("xray: exit node %q: %w", node.Name, err)
	}
	realityDest, err := resolveRealityDest(node, CollectClusterIPs(state.Nodes))
	if err != nil {
		return nil, err
	}
	if err := validateServerRealityParams(node); err != nil {
		return nil, err
	}
	slots, err := normalizeSlots(state.Slots)
	if err != nil {
		return nil, err
	}
	directUsers, err := collectDirectActiveUsers(state.Users)
	if err != nil {
		return nil, err
	}
	td, err := resolveTransportDefaults(state)
	if err != nil {
		return nil, err
	}
	ports, err := resolveExitPorts(node, td.apiPort)
	if err != nil {
		return nil, err
	}

	inbounds, transitTags, directTags := buildExitInbounds(
		node, hasV4, hasV6, ports, td, clientTransport, realityDest, slots, directUsers,
	)
	outbounds, slotByNum, slot0Mode, err := buildExitOutbounds(slots)
	if err != nil {
		return nil, err
	}
	rules := buildExitRoutingRules(slots, slotByNum, slot0Mode, directUsers, directTags, transitTags)
	return assembleConfig(inbounds, outbounds, rules), nil
}

func validateExitNodeRole(node NodeConfig) error {
	if node.Role != RoleExit {
		return fmt.Errorf("xray: node %q has role %q, expected %q", node.Name, node.Role, RoleExit)
	}
	if node.TargetExitNodeID != 0 {
		return fmt.Errorf("xray: exit node %q must not set target_exit_node_id", node.Name)
	}
	return nil
}

func resolveExitPorts(node NodeConfig, apiPort int) (exitPortPlan, error) {
	transitPort := node.TransitPort
	if transitPort == 0 {
		transitPort = DefaultTransitPort
	}
	if transitPort < 1 || transitPort > 65535 {
		return exitPortPlan{}, fmt.Errorf("xray: exit node %q has invalid transit_port %d", node.Name, transitPort)
	}

	plan := exitPortPlan{
		transitPort:    transitPort,
		directPort:     DefaultPublicPort,
		directListenV4: "0.0.0.0",
		directListenV6: "::",
	}
	if node.ExitSNIMux {
		directPort := node.DirectPort
		if directPort == 0 {
			directPort = DefaultDirectPort
		}
		if directPort < 1 || directPort > 65535 {
			return exitPortPlan{}, fmt.Errorf("xray: exit node %q has invalid direct_port %d", node.Name, directPort)
		}
		plan.directPort = directPort
		plan.directListenV4 = "127.0.0.1"
		plan.directListenV6 = "::1"
	}

	if plan.transitPort == apiPort || plan.directPort == apiPort || plan.transitPort == plan.directPort {
		return exitPortPlan{}, fmt.Errorf("xray: exit node %q has colliding ports (api=%d, direct=%d, transit=%d)", node.Name, apiPort, plan.directPort, plan.transitPort)
	}
	if err := validateExitCoverPort(node, apiPort, plan.directPort); err != nil {
		return exitPortPlan{}, err
	}
	return plan, nil
}

func validateExitCoverPort(node NodeConfig, apiPort, directPort int) error {
	if node.RealityMode != "" && node.RealityMode != RealityModeSelfSteal {
		return nil
	}
	if node.CoverTLSPort == apiPort {
		return fmt.Errorf("xray: exit node %q cover_tls_port (%d) must not equal api port (%d)", node.Name, node.CoverTLSPort, apiPort)
	}
	if node.ExitSNIMux && node.CoverTLSPort == directPort {
		return fmt.Errorf("xray: exit node %q cover_tls_port (%d) must not equal direct_port (%d) when exit_sni_mux is enabled", node.Name, node.CoverTLSPort, directPort)
	}
	return nil
}

func buildExitInbounds(
	node NodeConfig,
	hasV4, hasV6 bool,
	ports exitPortPlan,
	td transportDefaults,
	clientTransport, realityDest string,
	slots []EgressSlot,
	directUsers []UserEntry,
) ([]InboundConfig, []string, []string) {
	// Build static egress-<slot> transit clients (never overwritten by user sync;
	// transit inbounds always remain strictly on XHTTP + REALITY with empty flow).
	transitClients := make([]VLESSClient, 0, len(slots))
	for _, slot := range slots {
		transitClients = append(transitClients, VLESSClient{
			ID:    slot.TransitUUID,
			Email: fmt.Sprintf("egress-%d", slot.Slot),
			Level: 0,
		})
	}
	directClients := toVLESSClients(directUsers, clientFlowForTransport(clientTransport))

	inbounds := []InboundConfig{buildAPIInbound(td.apiPort)}
	var transitTags []string
	var directTags []string

	if hasV4 {
		inbounds = append(inbounds, buildVLESSInbound(
			"transit-v4", "0.0.0.0", ports.transitPort, transitClients, ClientTransportXHTTP,
			realityDest, node.RealitySNI, node.RealityPrivateKey, node.RealityShortID,
			td.xhttpMode, td.xhttpPath, td.xPadding, nil,
		))
		transitTags = append(transitTags, "transit-v4")
	}
	if hasV6 {
		inbounds = append(inbounds, buildVLESSInbound(
			"transit-v6", "::", ports.transitPort, transitClients, ClientTransportXHTTP,
			realityDest, node.RealitySNI, node.RealityPrivateKey, node.RealityShortID,
			td.xhttpMode, td.xhttpPath, td.xPadding, &SockoptSettings{V6Only: true},
		))
		transitTags = append(transitTags, "transit-v6")
	}
	if hasV4 {
		var sockopt *SockoptSettings
		if node.ExitSNIMux {
			sockopt = &SockoptSettings{AcceptProxyProtocol: true}
		}
		inbounds = append(inbounds, buildVLESSInbound(
			"direct-v4", ports.directListenV4, ports.directPort, directClients, clientTransport,
			realityDest, node.RealitySNI, node.RealityPrivateKey, node.RealityShortID,
			td.xhttpMode, td.xhttpPath, td.xPadding, sockopt,
		))
		directTags = append(directTags, "direct-v4")
	}
	if hasV6 {
		sockopt := &SockoptSettings{
			V6Only:              true,
			AcceptProxyProtocol: node.ExitSNIMux,
		}
		inbounds = append(inbounds, buildVLESSInbound(
			"direct-v6", ports.directListenV6, ports.directPort, directClients, clientTransport,
			realityDest, node.RealitySNI, node.RealityPrivateKey, node.RealityShortID,
			td.xhttpMode, td.xhttpPath, td.xPadding, sockopt,
		))
		directTags = append(directTags, "direct-v6")
	}
	return inbounds, transitTags, directTags
}

func buildExitOutbounds(slots []EgressSlot) ([]json.RawMessage, map[int]EgressSlot, string, error) {
	outbounds := make([]json.RawMessage, 0, len(slots)+1)
	slotByNum := make(map[int]EgressSlot, len(slots))
	slot0Mode := SlotModeDirect

	for _, slot := range slots {
		slotByNum[slot.Slot] = slot
		if slot.Slot == 0 {
			slot0Mode = slot.Mode
		}
		raw, err := marshalSlotOutbound(slot)
		if err != nil {
			return nil, nil, "", err
		}
		outbounds = append(outbounds, raw)
	}
	blockRaw, err := marshalBlackholeOutbound("block")
	if err != nil {
		return nil, nil, "", err
	}
	outbounds = append(outbounds, blockRaw)
	return outbounds, slotByNum, slot0Mode, nil
}

func marshalSlotOutbound(slot EgressSlot) (json.RawMessage, error) {
	tag := fmt.Sprintf("egress-%d", slot.Slot)
	switch slot.Mode {
	case SlotModeDirect:
		return marshalFreedomOutbound(tag)
	case SlotModeUpstream:
		raw, err := canonicalizeUpstreamOutbound(tag, slot.UpstreamOutbound)
		if err != nil {
			return nil, fmt.Errorf("xray: slot %d upstream outbound: %w", slot.Slot, err)
		}
		return raw, nil
	case SlotModeBlackhole:
		return marshalBlackholeOutbound(tag)
	default:
		return nil, fmt.Errorf("xray: slot %d has invalid mode %q", slot.Slot, slot.Mode)
	}
}

func buildExitRoutingRules(
	slots []EgressSlot,
	slotByNum map[int]EgressSlot,
	slot0Mode string,
	directUsers []UserEntry,
	directTags, transitTags []string,
) []RoutingRule {
	rules := baseRoutingRules()
	rules = append(rules, buildDirectSlotRoutingRules(slotByNum, directUsers, directTags)...)

	directTarget := "egress-0"
	if slot0Mode == SlotModeBlackhole {
		directTarget = "block"
	}
	rules = append(rules, RoutingRule{
		Type:        "field",
		InboundTag:  append([]string(nil), directTags...),
		OutboundTag: directTarget,
	})

	for _, slot := range slots {
		egressTag := fmt.Sprintf("egress-%d", slot.Slot)
		target := egressTag
		if slot.Mode == SlotModeBlackhole {
			target = "block"
		}
		rules = append(rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), transitTags...),
			User:        []string{egressTag},
			OutboundTag: target,
		})
	}

	// Fail-closed catch-all rule.
	rules = append(rules, RoutingRule{
		Type:        "field",
		Network:     "tcp,udp",
		OutboundTag: "block",
	})
	return rules
}

// buildDirectSlotRoutingRules routes direct users assigned to non-zero egress slots ahead
// of the default direct->egress-0 rule. Blackhole or unknown slots fail closed to "block".
func buildDirectSlotRoutingRules(slotByNum map[int]EgressSlot, directUsers []UserEntry, directTags []string) []RoutingRule {
	directUsersBySlot := make(map[int][]string)
	var directSlotNums []int
	for _, u := range directUsers {
		if u.AssignedSlot < 1 {
			continue
		}
		if _, exists := directUsersBySlot[u.AssignedSlot]; !exists {
			directSlotNums = append(directSlotNums, u.AssignedSlot)
		}
		directUsersBySlot[u.AssignedSlot] = append(directUsersBySlot[u.AssignedSlot], u.Username)
	}
	sort.Ints(directSlotNums)

	rules := make([]RoutingRule, 0, len(directSlotNums))
	for _, slotNum := range directSlotNums {
		target := "block"
		if slot, ok := slotByNum[slotNum]; ok && slot.Mode != SlotModeBlackhole {
			target = fmt.Sprintf("egress-%d", slotNum)
		}
		rules = append(rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), directTags...),
			User:        directUsersBySlot[slotNum],
			OutboundTag: target,
		})
	}
	return rules
}

// BuildInboundUsers returns the expected live client users per inbound tag for nodeName
// so waygated can synchronize users via Xray gRPC HandlerService without touching static
// transit-v4/transit-v6/transit-wg clients.
func BuildInboundUsers(state ClusterState, nodeName string) ([]InboundUserList, error) {
	if len(state.Chains) > 0 {
		return buildGraphInboundUsers(state, nodeName)
	}
	node, err := findNode(state.Nodes, nodeName)
	if err != nil {
		return nil, err
	}
	if node.Role == RoleNode || node.Role == "" {
		if _, err := validateNodeRecord(node); err != nil {
			return nil, err
		}
		return []InboundUserList{}, nil
	}
	hasV4, hasV6, err := validateNodeIPs(node)
	if err != nil {
		return nil, err
	}
	clientTransport, err := NormalizeClientTransport(node.ClientTransport)
	if err != nil {
		return nil, fmt.Errorf("xray: node %q: %w", node.Name, err)
	}
	clientFlow := clientFlowForTransport(clientTransport)
	slots, err := normalizeSlots(state.Slots)
	if err != nil {
		return nil, err
	}

	switch node.Role {
	case RoleRelay:
		return buildRelayInboundUsers(state.Users, slots, hasV4, hasV6, clientFlow)
	case RoleExit:
		return buildExitInboundUsers(state.Users, slots, hasV4, hasV6, clientFlow)
	default:
		return nil, fmt.Errorf("xray: unsupported node role %q", node.Role)
	}
}

func buildRelayInboundUsers(users []UserEntry, slots []EgressSlot, hasV4, hasV6 bool, clientFlow string) ([]InboundUserList, error) {
	usersBySlot, err := groupActiveUsersBySlot(users)
	if err != nil {
		return nil, err
	}
	var out []InboundUserList
	for _, slot := range slots {
		if slot.Mode == SlotModeBlackhole {
			continue
		}
		iu := toInboundUsers(usersBySlot[slot.Slot], clientFlow)
		if hasV4 {
			out = append(out, InboundUserList{Tag: fmt.Sprintf("slot-%d-v4", slot.Slot), Users: iu})
		}
		if hasV6 {
			out = append(out, InboundUserList{Tag: fmt.Sprintf("slot-%d-v6", slot.Slot), Users: iu})
		}
	}
	return out, nil
}

func buildExitInboundUsers(users []UserEntry, slots []EgressSlot, hasV4, hasV6 bool, clientFlow string) ([]InboundUserList, error) {
	directUsers, err := collectDirectActiveUsers(users)
	if err != nil {
		return nil, err
	}
	slotByNum := make(map[int]EgressSlot, len(slots))
	for _, slot := range slots {
		slotByNum[slot.Slot] = slot
	}
	allowedDirect := make([]UserEntry, 0, len(directUsers))
	for _, u := range directUsers {
		slot, ok := slotByNum[u.AssignedSlot]
		if !ok || !isActiveSlotMode(slot.Mode) {
			continue
		}
		allowedDirect = append(allowedDirect, u)
	}
	iu := toInboundUsers(allowedDirect, clientFlow)
	var out []InboundUserList
	if hasV4 {
		out = append(out, InboundUserList{Tag: "direct-v4", Users: iu})
	}
	if hasV6 {
		out = append(out, InboundUserList{Tag: "direct-v6", Users: iu})
	}
	return out, nil
}

func assembleConfig(inbounds []InboundConfig, outbounds []json.RawMessage, rules []RoutingRule) *Config {
	return &Config{
		Log: LogConfig{LogLevel: "warning"},
		API: APIConfig{
			Tag:      "api",
			Services: []string{"HandlerService", "StatsService", "LoggerService"},
		},
		Stats: struct{}{},
		Policy: PolicyConfig{
			Levels: map[string]LevelPolicy{
				"0": {
					StatsUserUplink:   true,
					StatsUserDownlink: true,
				},
			},
			System: SystemPolicy{
				StatsInboundUplink:    true,
				StatsInboundDownlink:  true,
				StatsOutboundUplink:   true,
				StatsOutboundDownlink: true,
			},
		},
		Inbounds:  inbounds,
		Outbounds: outbounds,
		Routing: RoutingConfig{
			DomainStrategy: "IPOnDemand",
			Rules:          rules,
		},
	}
}

func buildAPIInbound(apiPort int) InboundConfig {
	return InboundConfig{
		Tag:      "api",
		Listen:   "127.0.0.1",
		Port:     apiPort,
		Protocol: "dokodemo-door",
		Settings: DokodemoSettings{Address: "127.0.0.1"},
	}
}

func buildVLESSInbound(
	tag, listen string,
	port int,
	clients []VLESSClient,
	clientTransport string,
	dest, sni, privateKey, shortID string,
	xhttpMode, xhttpPath, xPadding string,
	sockopt *SockoptSettings,
) InboundConfig {
	if clients == nil {
		clients = []VLESSClient{}
	}
	stream := &StreamSettings{
		Network:  "xhttp",
		Security: "reality",
		RealitySettings: &RealityServerSettings{
			Show:        false,
			Dest:        dest,
			Xver:        0,
			ServerNames: []string{sni},
			PrivateKey:  privateKey,
			ShortIDs:    []string{shortID},
		},
		Sockopt: sockopt,
	}
	if clientTransport == ClientTransportVision {
		stream.Network = "tcp"
	} else {
		stream.XHTTPSettings = &XHTTPSettings{
			Mode:          xhttpMode,
			Path:          xhttpPath,
			XPaddingBytes: xPadding,
		}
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
		StreamSettings: stream,
		Sniffing: &SniffingConfig{
			Enabled:      true,
			DestOverride: []string{"http", "tls", "quic"},
		},
	}
}

func resolveRealityDest(node NodeConfig, clusterIPs []netip.Addr) (string, error) {
	mode := node.RealityMode
	if mode == "" {
		mode = RealityModeSelfSteal
	}
	switch mode {
	case RealityModeSelfSteal:
		if node.CoverTLSPort < 1 || node.CoverTLSPort > 65535 {
			return "", fmt.Errorf("xray: node %q in self_steal mode requires valid cover_tls_port (1..65535)", node.Name)
		}
		return fmt.Sprintf("127.0.0.1:%d", node.CoverTLSPort), nil
	case RealityModeExternal:
		if err := ValidateExternalDest(node.RealityDest, clusterIPs); err != nil {
			return "", fmt.Errorf("xray: node %q: %w", node.Name, err)
		}
		return node.RealityDest, nil
	default:
		return "", fmt.Errorf("xray: node %q has invalid reality_mode %q", node.Name, node.RealityMode)
	}
}

func validateServerRealityParams(node NodeConfig) error {
	if err := ValidateSNI(node.RealitySNI); err != nil {
		return fmt.Errorf("xray: node %q: %w", node.Name, err)
	}
	if strings.TrimSpace(node.RealityPrivateKey) == "" {
		return fmt.Errorf("xray: node %q missing reality private key", node.Name)
	}
	if err := validateShortID(node.RealityShortID); err != nil {
		return fmt.Errorf("xray: node %q: %w", node.Name, err)
	}
	return nil
}

func findNode(nodes []NodeConfig, name string) (NodeConfig, error) {
	if name == "" {
		return NodeConfig{}, errors.New("xray: node name is required")
	}
	for _, n := range nodes {
		if n.Name == name {
			return n, nil
		}
	}
	return NodeConfig{}, fmt.Errorf("xray: node %q not found in cluster state", name)
}

func selectExitNodeForRelay(nodes []NodeConfig, relay NodeConfig) (NodeConfig, error) {
	if relay.TargetExitNodeID < 0 {
		return NodeConfig{}, fmt.Errorf("xray: relay node %q has invalid target_exit_node_id %d", relay.Name, relay.TargetExitNodeID)
	}
	if relay.TargetExitNodeID == 0 {
		return selectPrimaryExitNode(nodes)
	}
	var matches []NodeConfig
	for _, n := range nodes {
		if n.ID == relay.TargetExitNodeID {
			matches = append(matches, n)
		}
	}
	if len(matches) == 0 {
		return NodeConfig{}, fmt.Errorf("xray: relay node %q target_exit_node_id %d not found in cluster state", relay.Name, relay.TargetExitNodeID)
	}
	if len(matches) > 1 {
		return NodeConfig{}, fmt.Errorf("xray: relay node %q target_exit_node_id %d is ambiguous (duplicate node ID)", relay.Name, relay.TargetExitNodeID)
	}
	target := matches[0]
	if target.Role != RoleExit {
		return NodeConfig{}, fmt.Errorf("xray: relay node %q target_exit_node_id %d (%q) has role %q, expected %q", relay.Name, relay.TargetExitNodeID, target.Name, target.Role, RoleExit)
	}
	if !target.Enabled {
		return NodeConfig{}, fmt.Errorf("xray: relay node %q target_exit_node_id %d (%q) is disabled", relay.Name, relay.TargetExitNodeID, target.Name)
	}
	return target, nil
}

func selectPrimaryExitNode(nodes []NodeConfig) (NodeConfig, error) {
	var exits []NodeConfig
	for _, n := range nodes {
		if n.Role == RoleExit && n.Enabled {
			exits = append(exits, n)
		}
	}
	if len(exits) == 0 {
		return NodeConfig{}, errors.New("xray: no enabled exit node found for relay transit")
	}
	sort.Slice(exits, func(i, j int) bool {
		return exits[i].Name < exits[j].Name
	})
	return exits[0], nil
}

func normalizeSlots(in []EgressSlot) ([]EgressSlot, error) {
	if len(in) == 0 {
		return nil, errors.New("xray: at least egress slot 0 must be configured")
	}
	out := make([]EgressSlot, len(in))
	copy(out, in)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Slot < out[j].Slot
	})

	seenSlots := make(map[int]struct{}, len(out))
	seenUUIDs := make(map[string]struct{}, len(out))
	hasSlot0 := false
	for _, s := range out {
		if s.Slot < 0 {
			return nil, fmt.Errorf("xray: invalid negative slot %d", s.Slot)
		}
		if _, dup := seenSlots[s.Slot]; dup {
			return nil, fmt.Errorf("xray: duplicate egress slot %d", s.Slot)
		}
		seenSlots[s.Slot] = struct{}{}
		if s.Slot == 0 {
			hasSlot0 = true
		}
		if strings.TrimSpace(s.TransitUUID) == "" {
			return nil, fmt.Errorf("xray: egress slot %d missing transit_uuid", s.Slot)
		}
		if _, dup := seenUUIDs[s.TransitUUID]; dup {
			return nil, fmt.Errorf("xray: duplicate transit_uuid on slot %d", s.Slot)
		}
		seenUUIDs[s.TransitUUID] = struct{}{}
		switch s.Mode {
		case SlotModeDirect, SlotModeUpstream, SlotModeBlackhole:
		default:
			return nil, fmt.Errorf("xray: egress slot %d has invalid mode %q", s.Slot, s.Mode)
		}
	}
	if !hasSlot0 {
		return nil, errors.New("xray: egress slot 0 is required")
	}
	return out, nil
}

func groupActiveUsersBySlot(users []UserEntry) (map[int][]UserEntry, error) {
	sorted, err := filterAndSortActiveUsers(users)
	if err != nil {
		return nil, err
	}
	bySlot := make(map[int][]UserEntry)
	for _, u := range sorted {
		if u.AssignedSlot < 0 {
			return nil, fmt.Errorf("xray: user %q has invalid assigned_slot %d", u.Username, u.AssignedSlot)
		}
		bySlot[u.AssignedSlot] = append(bySlot[u.AssignedSlot], u)
	}
	return bySlot, nil
}

func collectDirectActiveUsers(users []UserEntry) ([]UserEntry, error) {
	sorted, err := filterAndSortActiveUsers(users)
	if err != nil {
		return nil, err
	}
	var out []UserEntry
	for _, u := range sorted {
		if u.AllowDirect {
			out = append(out, u)
		}
	}
	return out, nil
}

func filterAndSortActiveUsers(users []UserEntry) ([]UserEntry, error) {
	var active []UserEntry
	seenUUIDs := make(map[string]struct{}, len(users))
	seenNames := make(map[string]struct{}, len(users))
	for _, u := range users {
		if u.Status != UserStatusActive {
			continue
		}
		if strings.TrimSpace(u.Username) == "" || strings.TrimSpace(u.VLESSUUID) == "" {
			return nil, errors.New("xray: active user requires non-empty username and vless_uuid")
		}
		if u.AssignedSlot < 0 {
			return nil, fmt.Errorf("xray: user %q has invalid assigned_slot %d", u.Username, u.AssignedSlot)
		}
		if _, dup := seenNames[u.Username]; dup {
			return nil, fmt.Errorf("xray: duplicate active username %q", u.Username)
		}
		if _, dup := seenUUIDs[u.VLESSUUID]; dup {
			return nil, fmt.Errorf("xray: duplicate active vless_uuid for user %q", u.Username)
		}
		seenNames[u.Username] = struct{}{}
		seenUUIDs[u.VLESSUUID] = struct{}{}
		active = append(active, u)
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].Username != active[j].Username {
			return active[i].Username < active[j].Username
		}
		return active[i].VLESSUUID < active[j].VLESSUUID
	})
	return active, nil
}

func clientFlowForTransport(transport string) string {
	if transport == ClientTransportVision {
		return VLESSFlowVision
	}
	return ""
}

func toVLESSClients(users []UserEntry, flow string) []VLESSClient {
	out := make([]VLESSClient, 0, len(users))
	for _, u := range users {
		out = append(out, VLESSClient{
			ID:    u.VLESSUUID,
			Email: u.Username,
			Level: 0,
			Flow:  flow,
		})
	}
	return out
}

func toInboundUsers(users []UserEntry, flow string) []InboundUser {
	out := make([]InboundUser, 0, len(users))
	for _, u := range users {
		out = append(out, InboundUser{
			UUID:  u.VLESSUUID,
			Email: u.Username,
			Flow:  flow,
		})
	}
	return out
}

func resolveTransportDefaults(state ClusterState) (transportDefaults, error) {
	apiPort := state.APIPort
	if apiPort == 0 {
		apiPort = DefaultAPIPort
	}
	if apiPort < 1 || apiPort > 65535 {
		return transportDefaults{}, fmt.Errorf("xray: invalid api_port %d", apiPort)
	}
	path := state.XHTTPPath
	if path == "" {
		path = DefaultXHTTPPath
	}
	mode := state.XHTTPMode
	if mode == "" {
		mode = DefaultXHTTPMode
	}
	padding := state.XPaddingBytes
	if padding == "" {
		padding = DefaultXPaddingBytes
	}
	fp := state.Fingerprint
	if fp == "" {
		fp = DefaultFingerprint
	}
	return transportDefaults{
		apiPort:   apiPort,
		xhttpPath: path,
		xhttpMode: mode,
		xPadding:  padding,
		fp:        fp,
	}, nil
}

func transitOutboundTags(slot int) (string, string) {
	if slot == 0 {
		return "transit-v4", "transit-v6"
	}
	return fmt.Sprintf("transit-slot-%d-v4", slot), fmt.Sprintf("transit-slot-%d-v6", slot)
}

func marshalFreedomOutbound(tag string) (json.RawMessage, error) {
	obj := struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
		Settings struct {
			DomainStrategy string `json:"domainStrategy"`
		} `json:"settings"`
	}{
		Tag:      tag,
		Protocol: "freedom",
	}
	obj.Settings.DomainStrategy = "UseIP"
	return json.Marshal(obj)
}

func marshalBlackholeOutbound(tag string) (json.RawMessage, error) {
	obj := struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
		Settings struct {
			Response struct {
				Type string `json:"type"`
			} `json:"response"`
		} `json:"settings"`
	}{
		Tag:      tag,
		Protocol: "blackhole",
	}
	obj.Settings.Response.Type = "none"
	return json.Marshal(obj)
}

func marshalTransitOutbound(
	tag, address string,
	port int,
	transitUUID, fp, sni, publicKey, shortID string,
	xhttpMode, xhttpPath, xPadding string,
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
			Security: "reality",
			RealitySettings: &RealityClientSettings{
				Show:        false,
				Fingerprint: fp,
				ServerName:  sni,
				PublicKey:   publicKey,
				ShortID:     shortID,
				SpiderX:     "/",
			},
			XHTTPSettings: &XHTTPSettings{
				Mode:          xhttpMode,
				Path:          xhttpPath,
				XPaddingBytes: xPadding,
			},
		},
	}
	return json.Marshal(obj)
}

func canonicalizeUpstreamOutbound(tag string, raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, errors.New("upstream outbound JSON is empty")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return nil, errors.New("upstream outbound must be a valid JSON object")
	}
	proto, _ := obj["protocol"].(string)
	if strings.TrimSpace(proto) == "" {
		return nil, errors.New("upstream outbound missing protocol")
	}
	// Enforce deterministic slot egress tag regardless of input tag.
	obj["tag"] = tag
	// Reject nested proxy chains fail-closed anywhere in the outbound JSON tree.
	if err := rejectNestedProxyChains(obj); err != nil {
		return nil, err
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("canonicalize upstream outbound: %w", err)
	}
	return out, nil
}

func rejectNestedProxyChains(v any) error {
	switch cur := v.(type) {
	case map[string]any:
		for k, val := range cur {
			if strings.EqualFold(k, "proxySettings") || strings.EqualFold(k, "dialerProxy") {
				return fmt.Errorf("upstream outbound must not contain forbidden proxy chain field %q", k)
			}
			if err := rejectNestedProxyChains(val); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range cur {
			if err := rejectNestedProxyChains(elem); err != nil {
				return err
			}
		}
	}
	return nil
}
