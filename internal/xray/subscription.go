package xray

import (
	"fmt"
	"sort"
	"strings"
)

// SubscriptionOptions overrides default XHTTP/fingerprint metadata on generated endpoints.
type SubscriptionOptions struct {
	XHTTPPath     string
	XHTTPMode     string
	XPaddingBytes string
	Fingerprint   string
}

// BuildSubscriptionEndpoints generates deterministic public endpoint descriptors
// for a user across enabled relay and exit nodes.
//
// Rules enforced fail-closed:
//   - Inactive users (status != "active") receive zero endpoints.
//   - Disabled nodes are never included and do not affect 1..N host numbering.
//   - Relay endpoints are published only when their resolved target (or primary) exit
//     node is enabled and has at least one public IP.
//   - Blackhole slots are never published.
//   - When 1 active host of a role exists, label is "<base>" ("Relay" / "Exit" by default);
//     when >1 active hosts of a role exist, labels are "<base> 1", "<base> 2", ...
//   - Exit nodes with exit_sni_mux=true advertise public port 443.
func BuildSubscriptionEndpoints(nodes []NodeConfig, slots []EgressSlot, user UserEntry) []SubscriptionEndpoint {
	return BuildSubscriptionEndpointsWithOptions(nodes, slots, user, SubscriptionOptions{})
}

// BuildSubscriptionEndpointsWithOptions is like BuildSubscriptionEndpoints with
// customizable XHTTP and REALITY fingerprint parameters.
func BuildSubscriptionEndpointsWithOptions(
	nodes []NodeConfig,
	slots []EgressSlot,
	user UserEntry,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	if user.Status != UserStatusActive {
		return nil
	}

	resolvedOpts := resolveSubscriptionOptions(opts)
	slotByNum := make(map[int]EgressSlot, len(slots))
	for _, s := range slots {
		slotByNum[s.Slot] = s
	}

	relays, exits := partitionSubscriptionNodes(nodes)
	var endpoints []SubscriptionEndpoint

	// 1. Relay endpoints for the user's assigned slot (only if slot exists and is active).
	if assignedSlot, ok := slotByNum[user.AssignedSlot]; ok && isActiveSlotMode(assignedSlot.Mode) {
		eligibleRelays := selectEligibleRelaysForSlot(nodes, relays, user.AssignedSlot)
		for idx, r := range eligibleRelays {
			port := relayPortForSlot(r, user.AssignedSlot)
			label := formatHostLabel(r.HostLabelBase, DefaultRelayLabelBase, idx+1, len(eligibleRelays))
			endpoints = append(endpoints, buildNodeEndpoints(r, label, port, user.AssignedSlot, resolvedOpts)...)
		}
	}

	// 2. Direct exit endpoints when user.AllowDirect is true.
	if user.AllowDirect && canPublishDirectExits(slotByNum, user.AssignedSlot) {
		for idx, e := range exits {
			// Public port is always 443 (both when exit_sni_mux=true behind sni_mux:443
			// and when exit_sni_mux=false directly on :443).
			label := formatHostLabel(e.HostLabelBase, DefaultExitLabelBase, idx+1, len(exits))
			endpoints = append(endpoints, buildNodeEndpoints(e, label, DefaultPublicPort, user.AssignedSlot, resolvedOpts)...)
		}
	}

	return endpoints
}

// BuildSubscriptionEndpointsFromChains generates deterministic public endpoint descriptors
// from enabled non-blackhole chains and active subscription bindings.
//
// Rules enforced fail-closed:
//   - Only active bindings (Status == "active", or Enabled == true when Status is empty)
//     with non-empty ClientUUID for enabled non-blackhole chains with all hop nodes enabled
//     and valid are published.
//   - Entry node (hop 0) determines host, port (443 when entry_port == 0, else entry_port),
//     REALITY parameters, and transport.
//   - Label defaults to chain.Label, falling back to chain.Name, then entry node name.
//   - When entry.PublicDomain is non-empty, a single domain endpoint is emitted.
//     Otherwise PublicIPv4 is emitted if non-empty, and PublicIPv6 is emitted ONLY when
//     entry.PublicIPv6 != "" AND (entry.PublishIPv6 || entry.PublicIPv4 == "").
func BuildSubscriptionEndpointsFromChains(
	nodes []NodeConfig,
	chains []ChainConfig,
	bindings []SubscriptionBinding,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	resolvedOpts := resolveSubscriptionOptions(opts)
	nodesByID := indexValidNodesForSub(nodes)
	activeChainsByID := indexActiveChainsForSub(chains, nodesByID)

	sortedBindings := make([]SubscriptionBinding, len(bindings))
	copy(sortedBindings, bindings)
	sort.Slice(sortedBindings, func(i, j int) bool {
		if sortedBindings[i].ChainID != sortedBindings[j].ChainID {
			return sortedBindings[i].ChainID < sortedBindings[j].ChainID
		}
		if sortedBindings[i].XrayEmail != sortedBindings[j].XrayEmail {
			return sortedBindings[i].XrayEmail < sortedBindings[j].XrayEmail
		}
		return sortedBindings[i].ClientUUID < sortedBindings[j].ClientUUID
	})

	var endpoints []SubscriptionEndpoint
	for _, b := range sortedBindings {
		if !isBindingActive(b) || strings.TrimSpace(b.ClientUUID) == "" {
			continue
		}
		vc, ok := activeChainsByID[b.ChainID]
		if !ok {
			continue
		}
		entry := nodesByID[vc.hops[0].NodeID].cfg
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, vc.cfg, b.ClientUUID, resolvedOpts)...)
	}
	return endpoints
}

func indexValidNodesForSub(nodes []NodeConfig) map[int64]validatedNode {
	nodesByID := make(map[int64]validatedNode, len(nodes))
	for _, n := range nodes {
		if n.ID <= 0 {
			continue
		}
		if _, dup := nodesByID[n.ID]; dup {
			continue
		}
		vn, err := validateNodeRecord(n)
		if err != nil {
			continue
		}
		nodesByID[n.ID] = vn
	}
	return nodesByID
}

func indexActiveChainsForSub(chains []ChainConfig, nodesByID map[int64]validatedNode) map[int64]validatedChain {
	activeChainsByID := make(map[int64]validatedChain, len(chains))
	for _, c := range chains {
		if c.ID <= 0 || !c.Enabled || c.EgressMode == ChainModeBlackhole {
			continue
		}
		if c.EgressMode != ChainModeDirect && c.EgressMode != ChainModeGateway {
			continue
		}
		vc, err := validateActiveChain(c, nodesByID, false)
		if err != nil {
			continue
		}
		entry := nodesByID[vc.hops[0].NodeID].cfg
		if entry.PublicIPv4 == "" && entry.PublicIPv6 == "" && strings.TrimSpace(entry.PublicDomain) == "" {
			continue
		}
		activeChainsByID[c.ID] = vc
	}
	return activeChainsByID
}

func buildChainNodeEndpoints(
	entry NodeConfig,
	chain ChainConfig,
	clientUUID string,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	label := strings.TrimSpace(chain.Label)
	if label == "" {
		label = strings.TrimSpace(chain.Name)
	}
	if label == "" {
		label = entry.Name
	}

	port := chain.EntryPort
	if port == 0 {
		port = DefaultPublicPort
	}

	role := entry.Role
	if role == "" {
		role = RoleNode
	}

	base := SubscriptionEndpoint{
		Label:         label,
		NodeName:      entry.Name,
		Role:          role,
		Port:          port,
		SNI:           entry.RealitySNI,
		PublicKey:     entry.RealityPublicKey,
		ShortID:       entry.RealityShortID,
		Fingerprint:   opts.Fingerprint,
		Transport:     ClientTransportXHTTP,
		XHTTPPath:     opts.XHTTPPath,
		XHTTPMode:     opts.XHTTPMode,
		XPaddingBytes: opts.XPaddingBytes,
		ClientUUID:    clientUUID,
		ChainID:       chain.ID,
		ChainLabel:    chain.Label,
	}
	if entry.ClientTransport == ClientTransportVision {
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath = ""
		base.XHTTPMode = ""
		base.XPaddingBytes = ""
	}

	if domain := strings.TrimSpace(entry.PublicDomain); domain != "" {
		ep := base
		ep.Host = domain
		return []SubscriptionEndpoint{ep}
	}

	emitV4 := entry.PublicIPv4 != ""
	emitV6 := entry.PublicIPv6 != "" && (entry.PublishIPv6 || entry.PublicIPv4 == "")
	var out []SubscriptionEndpoint
	if emitV4 {
		ep := base
		ep.Host = entry.PublicIPv4
		ep.Family = "ipv4"
		out = append(out, ep)
	}
	if emitV6 {
		ep := base
		if emitV4 {
			ep.Label = label + " (IPv6)"
		}
		ep.Host = entry.PublicIPv6
		ep.Family = "ipv6"
		out = append(out, ep)
	}
	return out
}

func resolveSubscriptionOptions(opts SubscriptionOptions) SubscriptionOptions {
	if opts.XHTTPPath == "" {
		opts.XHTTPPath = DefaultXHTTPPath
	}
	if opts.XHTTPMode == "" {
		opts.XHTTPMode = DefaultXHTTPMode
	}
	if opts.XPaddingBytes == "" {
		opts.XPaddingBytes = DefaultXPaddingBytes
	}
	if opts.Fingerprint == "" {
		opts.Fingerprint = DefaultFingerprint
	}
	return opts
}

func partitionSubscriptionNodes(nodes []NodeConfig) (relays, exits []NodeConfig) {
	for _, n := range nodes {
		if !n.Enabled || (n.PublicIPv4 == "" && n.PublicIPv6 == "" && strings.TrimSpace(n.PublicDomain) == "") {
			continue
		}
		if _, err := NormalizeClientTransport(n.ClientTransport); err != nil {
			continue
		}
		switch n.Role {
		case RoleRelay:
			relays = append(relays, n)
		case RoleExit:
			exits = append(exits, n)
		}
	}
	sort.Slice(relays, func(i, j int) bool { return relays[i].Name < relays[j].Name })
	sort.Slice(exits, func(i, j int) bool { return exits[i].Name < exits[j].Name })
	return relays, exits
}

// selectEligibleRelaysForSlot keeps only relays that have a valid port for slot and
// resolve to an enabled target/primary exit node with at least one public IP.
func selectEligibleRelaysForSlot(allNodes, relays []NodeConfig, slot int) []NodeConfig {
	var eligible []NodeConfig
	for _, r := range relays {
		if relayPortForSlot(r, slot) <= 0 {
			continue
		}
		targetExit, err := selectExitNodeForRelay(allNodes, r)
		if err != nil {
			continue
		}
		if strings.TrimSpace(targetExit.PublicIPv4) == "" && strings.TrimSpace(targetExit.PublicIPv6) == "" {
			continue
		}
		eligible = append(eligible, r)
	}
	return eligible
}

// canPublishDirectExits evaluates direct exit eligibility:
//   - AssignedSlot == 0: publish when slot 0 is absent or not blackhole (existing behavior).
//   - AssignedSlot >= 1: publish ONLY if assignedSlot exists in slots and is active (not blackhole).
//   - AssignedSlot < 0: fail closed (never publish).
func canPublishDirectExits(slotByNum map[int]EgressSlot, assignedSlot int) bool {
	if assignedSlot == 0 {
		slot0, hasSlot0 := slotByNum[0]
		return !hasSlot0 || slot0.Mode != SlotModeBlackhole
	}
	if assignedSlot >= 1 {
		slot, hasAssigned := slotByNum[assignedSlot]
		return hasAssigned && isActiveSlotMode(slot.Mode)
	}
	return false
}

func isActiveSlotMode(mode string) bool {
	return mode == SlotModeDirect || mode == SlotModeUpstream
}

func relayPortForSlot(node NodeConfig, slot int) int {
	if slot == 0 {
		return DefaultPublicPort
	}
	p := node.RelaySlotPorts[slot]
	if p < 1 || p > 65535 {
		return 0
	}
	return p
}

func formatHostLabel(customBase, defaultBase string, index, total int) string {
	base := strings.TrimSpace(customBase)
	if base == "" {
		base = defaultBase
	}
	if total <= 1 {
		return base
	}
	return fmt.Sprintf("%s %d", base, index)
}

func buildNodeEndpoints(
	node NodeConfig,
	baseLabel string,
	port int,
	slot int,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	base := SubscriptionEndpoint{
		Label:         baseLabel,
		NodeName:      node.Name,
		Role:          node.Role,
		Port:          port,
		SNI:           node.RealitySNI,
		PublicKey:     node.RealityPublicKey,
		ShortID:       node.RealityShortID,
		Fingerprint:   opts.Fingerprint,
		Transport:     ClientTransportXHTTP,
		XHTTPPath:     opts.XHTTPPath,
		XHTTPMode:     opts.XHTTPMode,
		XPaddingBytes: opts.XPaddingBytes,
		Slot:          slot,
	}
	if node.ClientTransport == ClientTransportVision {
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath = ""
		base.XHTTPMode = ""
		base.XPaddingBytes = ""
	}

	if domain := strings.TrimSpace(node.PublicDomain); domain != "" {
		ep := base
		ep.Host = domain
		return []SubscriptionEndpoint{ep}
	}

	dualStack := node.PublicIPv4 != "" && node.PublicIPv6 != ""
	var out []SubscriptionEndpoint
	if node.PublicIPv4 != "" {
		ep := base
		ep.Host = node.PublicIPv4
		ep.Family = "ipv4"
		out = append(out, ep)
	}
	if node.PublicIPv6 != "" {
		ep := base
		if dualStack {
			ep.Label = baseLabel + " (IPv6)"
		}
		ep.Host = node.PublicIPv6
		ep.Family = "ipv6"
		out = append(out, ep)
	}
	return out
}
