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

	xhttpPath := opts.XHTTPPath
	if xhttpPath == "" {
		xhttpPath = DefaultXHTTPPath
	}
	xhttpMode := opts.XHTTPMode
	if xhttpMode == "" {
		xhttpMode = DefaultXHTTPMode
	}
	xPadding := opts.XPaddingBytes
	if xPadding == "" {
		xPadding = DefaultXPaddingBytes
	}
	fp := opts.Fingerprint
	if fp == "" {
		fp = DefaultFingerprint
	}

	slotByNum := make(map[int]EgressSlot, len(slots))
	for _, s := range slots {
		slotByNum[s.Slot] = s
	}

	var relays []NodeConfig
	var exits []NodeConfig
	for _, n := range nodes {
		if !n.Enabled {
			continue
		}
		if n.PublicIPv4 == "" && n.PublicIPv6 == "" {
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

	var endpoints []SubscriptionEndpoint

	// 1. Relay endpoints for the user's assigned slot (only if slot exists and is active).
	if assignedSlot, ok := slotByNum[user.AssignedSlot]; ok && isActiveSlotMode(assignedSlot.Mode) {
		// Keep only relays that have a valid port for the user's assigned slot and
		// resolve to an enabled target/primary exit node with at least one public IP.
		var eligibleRelays []NodeConfig
		for _, r := range relays {
			if relayPortForSlot(r, user.AssignedSlot) <= 0 {
				continue
			}
			targetExit, err := selectExitNodeForRelay(nodes, r)
			if err != nil {
				continue
			}
			if strings.TrimSpace(targetExit.PublicIPv4) == "" && strings.TrimSpace(targetExit.PublicIPv6) == "" {
				continue
			}
			eligibleRelays = append(eligibleRelays, r)
		}
		for idx, r := range eligibleRelays {
			port := relayPortForSlot(r, user.AssignedSlot)
			label := formatHostLabel(r.HostLabelBase, DefaultRelayLabelBase, idx+1, len(eligibleRelays))
			endpoints = append(endpoints, buildNodeEndpoints(r, label, port, user.AssignedSlot, xhttpPath, xhttpMode, xPadding, fp)...)
		}
	}

	// 2. Direct exit endpoints when user.AllowDirect is true:
	//    - AssignedSlot == 0: publish when slot 0 is absent or not blackhole (existing behavior).
	//    - AssignedSlot >= 1: publish ONLY if assignedSlot exists in slots and is active (not blackhole).
	//    - AssignedSlot < 0: fail closed (never publish).
	if user.AllowDirect {
		allowDirect := false
		if user.AssignedSlot == 0 {
			slot0, hasSlot0 := slotByNum[0]
			allowDirect = !hasSlot0 || slot0.Mode != SlotModeBlackhole
		} else if user.AssignedSlot >= 1 {
			assignedSlot, hasAssigned := slotByNum[user.AssignedSlot]
			allowDirect = hasAssigned && isActiveSlotMode(assignedSlot.Mode)
		}
		if allowDirect {
			for idx, e := range exits {
				// Public port is always 443 (both when exit_sni_mux=true behind sni_mux:443
				// and when exit_sni_mux=false directly on :443).
				label := formatHostLabel(e.HostLabelBase, DefaultExitLabelBase, idx+1, len(exits))
				endpoints = append(endpoints, buildNodeEndpoints(e, label, DefaultPublicPort, user.AssignedSlot, xhttpPath, xhttpMode, xPadding, fp)...)
			}
		}
	}

	return endpoints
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
	xhttpPath, xhttpMode, xPadding, fp string,
) []SubscriptionEndpoint {
	transport := ClientTransportXHTTP
	flow := ""
	epXHTTPPath := xhttpPath
	epXHTTPMode := xhttpMode
	epXPadding := xPadding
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
			Fingerprint:   fp,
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
			Fingerprint:   fp,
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
