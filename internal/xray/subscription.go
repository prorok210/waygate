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
		if !n.Enabled || (n.PublicIPv4 == "" && n.PublicIPv6 == "") {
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
	transport := ClientTransportXHTTP
	flow := ""
	epXHTTPPath := opts.XHTTPPath
	epXHTTPMode := opts.XHTTPMode
	epXPadding := opts.XPaddingBytes
	if node.ClientTransport == ClientTransportVision {
		transport = "tcp"
		flow = VLESSFlowVision
		epXHTTPPath = ""
		epXHTTPMode = ""
		epXPadding = ""
	}

	dualStack := node.PublicIPv4 != "" && node.PublicIPv6 != ""
	var out []SubscriptionEndpoint
	if node.PublicIPv4 != "" {
		out = append(out, SubscriptionEndpoint{
			Label:         baseLabel,
			NodeName:      node.Name,
			Role:          node.Role,
			Host:          node.PublicIPv4,
			Port:          port,
			SNI:           node.RealitySNI,
			PublicKey:     node.RealityPublicKey,
			ShortID:       node.RealityShortID,
			Fingerprint:   opts.Fingerprint,
			Transport:     transport,
			Flow:          flow,
			XHTTPPath:     epXHTTPPath,
			XHTTPMode:     epXHTTPMode,
			XPaddingBytes: epXPadding,
			Slot:          slot,
			Family:        "ipv4",
		})
	}
	if node.PublicIPv6 != "" {
		v6Label := baseLabel
		if dualStack {
			v6Label = baseLabel + " (IPv6)"
		}
		out = append(out, SubscriptionEndpoint{
			Label:         v6Label,
			NodeName:      node.Name,
			Role:          node.Role,
			Host:          node.PublicIPv6,
			Port:          port,
			SNI:           node.RealitySNI,
			PublicKey:     node.RealityPublicKey,
			ShortID:       node.RealityShortID,
			Fingerprint:   opts.Fingerprint,
			Transport:     transport,
			Flow:          flow,
			XHTTPPath:     epXHTTPPath,
			XHTTPMode:     epXHTTPMode,
			XPaddingBytes: epXPadding,
			Slot:          slot,
			Family:        "ipv6",
		})
	}
	return out
}
