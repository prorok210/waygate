package cluster

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// StoreNodeToGraphConfig projects a store.Node into a topology.NodeConfig.
func StoreNodeToGraphConfig(n store.Node) topology.NodeConfig {
	return topology.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         NormalizeCoreTypeForDiff(n.CoreType),
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       NormalizeConfigModeForDiff(n.ConfigMode),
		PublicIPv4:       n.PublicIPv4,
		PublicIPv6:       n.PublicIPv6,
		PublicDomain:     n.PublicDomain,
		PublishIPv6:      n.PublishIPv6,
		WGIP:             n.WGIP,
		RealityMode:      n.RealityMode,
		RealitySNI:       n.RealitySNI,
		RealityDest:      n.RealityDest,
		CoverTLSPort:     n.CoverTLSPort,
		ExitSNIMux:       n.ExitSNIMux,
		DirectPort:       n.DirectPort,
		TransitPort:      n.TransitPort,
		ClientTransport:  n.ClientTransport,
		TransitTransport: n.TransitTransport,
		RealityPublicKey: n.RealityPublicKey,
		RealityShortID:   n.RealityShortID,
		HostLabelBase:    n.HostLabelBase,
		Enabled:          n.Enabled,
	}
}

// BuildCandidateGraphNodes returns node configs with candidate replacing or appended to allNodes.
func BuildCandidateGraphNodes(allNodes []store.Node, candidate store.Node) []topology.NodeConfig {
	nodeConfigs := make([]topology.NodeConfig, 0, len(allNodes)+1)
	seen := false
	for _, n := range allNodes {
		if n.ID == candidate.ID {
			nodeConfigs = append(nodeConfigs, StoreNodeToGraphConfig(candidate))
			seen = true
			continue
		}
		nodeConfigs = append(nodeConfigs, StoreNodeToGraphConfig(n))
	}
	if !seen {
		nodeConfigs = append(nodeConfigs, StoreNodeToGraphConfig(candidate))
	}
	return nodeConfigs
}

// CheckNodeEnabledChainAddressConflicts checks whether candidate node address removals break active chains.
func CheckNodeEnabledChainAddressConflicts(node *store.Node, chains []store.Chain) string {
	return CheckNodeEnabledChainAddressConflictsWithRegistry(nil, node, chains)
}

// CheckNodeEnabledChainAddressConflictsWithRegistry behaves like CheckNodeEnabledChainAddressConflicts using reg.
func CheckNodeEnabledChainAddressConflictsWithRegistry(reg *core.Registry, node *store.Node, chains []store.Chain) string {
	reg = effectiveRegistry(reg)
	for _, c := range chains {
		hops := append([]store.ChainHop(nil), c.Hops...)
		slices.SortFunc(hops, func(a, b store.ChainHop) int {
			return cmp.Compare(a.HopOrder, b.HopOrder)
		})
		for i, h := range hops {
			if !h.IsNode() || h.NodeID == nil || *h.NodeID != node.ID {
				continue
			}
			if reason := checkNodeHopAddressConflict(reg, node, c, h); reason != "" {
				return reason
			}
			if reason := checkNodeOutgoingHopAddressConflict(node, c.Name, hops, i); reason != "" {
				return reason
			}
		}
	}
	return ""
}

// FindDedicatedMirrorPortCollision reports any port collision between dedicated-port mirrors and candidate node listeners.
func FindDedicatedMirrorPortCollision(
	candidate *store.Node,
	mirrors []store.SubscriptionMirror,
	inbounds []core.ClientInboundDescriptor,
	transitInbounds []core.TransitInboundDescriptor,
) string {
	transitPort := resolveCandidateTransitPort(candidate)
	for _, mir := range mirrors {
		if !mir.Enabled || mir.ListenMode != store.MirrorListenModeDedicatedPort {
			continue
		}
		if mir.ListenPort == transitPort {
			return fmt.Sprintf("mirror %q dedicated port %d collides with transit_port (%d)", mir.Domain, mir.ListenPort, transitPort)
		}
		if scope := findInboundPortOwner(inbounds, mir.ListenPort); scope != "" {
			return fmt.Sprintf("mirror %q dedicated port %d collides with client_inbound %q port %d", mir.Domain, mir.ListenPort, scope, mir.ListenPort)
		}
		if scope := findTransitInboundPortOwner(transitInbounds, mir.ListenPort); scope != "" {
			return fmt.Sprintf("mirror %q dedicated port %d collides with transit_inbound %q port %d", mir.Domain, mir.ListenPort, scope, mir.ListenPort)
		}
	}
	return ""
}

func findTransitInboundPortOwner(inbounds []core.TransitInboundDescriptor, port int) string {
	for _, tin := range inbounds {
		if !tin.IsDefault && tin.ListenPort == port {
			return tin.Tag
		}
	}
	return ""
}

func resolveCandidateTransitPort(candidate *store.Node) int {
	var xc driverxray.XrayCoreConfig
	if raw := strings.TrimSpace(candidate.CoreConfigJSON); raw != "" && raw != "{}" {
		_ = json.Unmarshal([]byte(raw), &xc)
	}
	transitPort := candidate.TransitPort
	if xc.TransitPort > 0 {
		transitPort = xc.TransitPort
	}
	if transitPort <= 0 {
		return topology.DefaultTransitPort
	}
	return transitPort
}

func findInboundPortOwner(inbounds []core.ClientInboundDescriptor, port int) string {
	for _, inb := range inbounds {
		if inb.ListenPort == port {
			if inb.Tag == "" {
				return "primary"
			}
			return inb.Tag
		}
	}
	return ""
}

// CheckNodeRoutingProfileCoreTypeConflict rejects changing a node's core_type while
// routing profiles are still bound to that node.
func CheckNodeRoutingProfileCoreTypeConflict(ctx context.Context, st *store.Store, prevCoreType, nextCoreType string, nodeID int64) (string, error) {
	if NormalizeCoreTypeForDiff(prevCoreType) == NormalizeCoreTypeForDiff(nextCoreType) {
		return "", nil
	}
	bindings, err := st.ListNodeRoutingProfiles(ctx, nodeID)
	if err != nil {
		return "", fmt.Errorf("failed to load node routing profile bindings: %w", err)
	}
	if len(bindings) > 0 {
		return fmt.Sprintf("cannot change core_type from %q to %q while %d routing profile(s) are bound to this node", prevCoreType, nextCoreType, len(bindings)), nil
	}
	return "", nil
}

// CheckNodeTransitInboundRefs verifies no chain references a removed/disabled transit inbound on candidate.
func CheckNodeTransitInboundRefs(reg *core.Registry, candidate *store.Node, chains []store.Chain) (string, error) {
	reg = effectiveRegistry(reg)
	inbounds, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(StoreNodeToGraphConfig(*candidate)))
	if err != nil {
		return "", err
	}
	for _, c := range chains {
		for _, h := range c.Hops {
			if !h.IsNode() || h.NodeID == nil || *h.NodeID != candidate.ID {
				continue
			}
			for _, rawTag := range []string{h.TransitInboundTag, h.FallbackTransitInboundTag} {
				tag := strings.TrimSpace(rawTag)
				if tag == "" {
					continue
				}
				desc, found := core.FindTransitInbound(inbounds, tag)
				if !found {
					return fmt.Sprintf("cannot remove or rename transit_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
				}
				if !desc.Enabled {
					return fmt.Sprintf("cannot disable transit_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
				}
			}
		}
	}
	return "", nil
}

// CheckNodeClientInboundRefs verifies no chain references a removed/disabled client inbound on candidate.
func CheckNodeClientInboundRefs(
	ctx context.Context,
	st *store.Store,
	reg *core.Registry,
	candidate *store.Node,
	chains []store.Chain,
) (string, error) {
	allNodes, err := st.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return "", err
	}
	prevByID := make(map[int64]store.Node, len(allNodes))
	candByID := make(map[int64]store.Node, len(allNodes)+1)
	for _, n := range allNodes {
		prevByID[n.ID] = n
		candByID[n.ID] = n
	}
	candByID[candidate.ID] = *candidate

	reg = effectiveRegistry(reg)
	inbounds, err := core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(StoreNodeToGraphConfig(*candidate)))
	if err != nil {
		return "", err
	}

	isXray := core.NodeContextFromNode(StoreNodeToGraphConfig(*candidate)).EffectiveCoreType() == core.CoreTypeXray
	for _, c := range chains {
		tag := strings.TrimSpace(c.ClientInboundTag)
		if resolveTerminatingNodeID(c.Hops, prevByID) != candidate.ID && resolveTerminatingNodeID(c.Hops, candByID) != candidate.ID {
			continue
		}
		if tag == "" {
			if isXray {
				if _, found := core.FindClientInbound(inbounds, ""); !found {
					return fmt.Sprintf("cannot disable primary client inbound on node %q while chain %q references it", candidate.Name, c.Name), nil
				}
			}
			continue
		}
		desc, found := core.FindClientInbound(inbounds, tag)
		if !found {
			return fmt.Sprintf("cannot remove or rename client_inbound %q on node %q while chain %q references it", tag, candidate.Name, c.Name), nil
		}
		if !desc.Enabled && c.Enabled && c.EgressMode != topology.ChainModeBlackhole {
			return fmt.Sprintf("cannot disable client_inbound %q on node %q while enabled chain %q references it", tag, candidate.Name, c.Name), nil
		}
	}
	return "", nil
}

func resolveTerminatingNodeID(hops []store.ChainHop, nodeByID map[int64]store.Node) int64 {
	if len(hops) == 0 {
		return 0
	}
	sorted := append([]store.ChainHop(nil), hops...)
	slices.SortFunc(sorted, func(a, b store.ChainHop) int {
		return cmp.Compare(a.HopOrder, b.HopOrder)
	})
	for _, h := range sorted {
		if !h.IsNode() || h.NodeID == nil || *h.NodeID <= 0 {
			continue
		}
		if n, ok := nodeByID[*h.NodeID]; ok && NormalizeCoreTypeForDiff(n.CoreType) == core.CoreTypeHAProxy {
			continue
		}
		return *h.NodeID
	}
	if sorted[0].IsNode() && sorted[0].NodeID != nil {
		return *sorted[0].NodeID
	}
	return 0
}

// ValidateCandidateClusterGraph compiles the full cluster graph with candidate substituted to reject breaking changes.
func ValidateCandidateClusterGraph(ctx context.Context, st *store.Store, reg *core.Registry, candidate *store.Node) error {
	allNodes, err := st.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return fmt.Errorf("failed to load cluster nodes: %w", err)
	}
	allChains, err := st.ListChains(ctx)
	if err != nil {
		return fmt.Errorf("failed to load cluster chains: %w", err)
	}
	reg = effectiveRegistry(reg)
	nodeConfigs := BuildCandidateGraphNodes(allNodes, *candidate)

	chainConfigs := make([]topology.ChainConfig, 0, len(allChains))
	for _, c := range allChains {
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		cc := topology.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        gwID,
			Enabled:          c.Enabled,
			Hops:             make([]topology.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			kind := h.Kind
			if kind == "" {
				if h.IsGateway() {
					kind = topology.ChainHopKindGateway
				} else {
					kind = topology.ChainHopKindNode
				}
			}
			cc.Hops[i] = topology.ChainHopConfig{
				HopOrder:                  h.HopOrder,
				Kind:                      kind,
				NodeID:                    h.NodeIDValue(),
				GatewayID:                 h.GatewayIDValue(),
				TransitFamily:             h.TransitFamily,
				TransitInboundTag:         h.TransitInboundTag,
				FallbackTransitInboundTag: h.FallbackTransitInboundTag,
				TransitUUID:               h.TransitUUID,
				PoolGroup:                 h.PoolGroup,
				PoolStrategy:              h.PoolStrategy,
				TransitProtocol:           h.TransitProtocol,
			}
		}
		chainConfigs = append(chainConfigs, cc)
	}

	if _, err := core.CompileClusterWithOptions(reg, topology.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}, core.CompileOptions{}); err != nil {
		return fmt.Errorf("node change breaks active chain topology: %w", err)
	}
	return nil
}

func checkNodeOutgoingHopAddressConflict(node *store.Node, chainName string, hops []store.ChainHop, idx int) string {
	if idx+1 >= len(hops) {
		return ""
	}
	next := hops[idx+1]
	if next.HopOrder != hops[idx].HopOrder+1 || !next.IsNode() {
		return ""
	}
	switch next.TransitFamily {
	case topology.TransitFamilyIPv6:
		if strings.TrimSpace(node.PublicIPv6) == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses ipv6 transit from this node", chainName)
		}
	case topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer:
		if strings.TrimSpace(node.PublicIPv4) == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses %s transit from this node", chainName, next.TransitFamily)
		}
		if strings.TrimSpace(node.PublicIPv6) == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses %s transit from this node", chainName, next.TransitFamily)
		}
	}
	return ""
}

func nodeAllowsLoopbackOnlyHop0(reg *core.Registry, node *store.Node, clientInboundTag string) bool {
	if node == nil {
		return false
	}
	coreType := strings.ToLower(strings.TrimSpace(node.CoreType))
	if coreType != "" && coreType != core.CoreTypeXray {
		return false
	}
	inbounds, err := core.ResolveNodeClientInbounds(effectiveRegistry(reg), core.NodeContextFromNode(StoreNodeToGraphConfig(*node)))
	if err == nil {
		if desc, found := core.FindClientInbound(inbounds, clientInboundTag); found {
			if !strings.EqualFold(strings.TrimSpace(desc.SecurityMode), topology.SecurityModeNone) {
				return false
			}
			return strings.TrimSpace(desc.CDNHost) != "" || strings.TrimSpace(node.PublicDomain) != ""
		}
	}
	if strings.TrimSpace(clientInboundTag) != "" {
		return false
	}
	var cfg driverxray.XrayCoreConfig
	if strings.TrimSpace(node.CoreConfigJSON) != "" {
		_ = json.Unmarshal([]byte(node.CoreConfigJSON), &cfg)
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.SecurityMode), topology.SecurityModeNone) {
		return false
	}
	return strings.TrimSpace(cfg.CDNHost) != "" || strings.TrimSpace(node.PublicDomain) != ""
}

func checkNodeHopAddressConflict(reg *core.Registry, node *store.Node, c store.Chain, h store.ChainHop) string {
	chainName := c.Name
	if h.HopOrder == 0 {
		if node.PublicIPv4 == "" && node.PublicIPv6 == "" && !nodeAllowsLoopbackOnlyHop0(reg, node, c.ClientInboundTag) {
			return fmt.Sprintf("cannot remove all public IPs while node is entry hop of enabled chain %q", chainName)
		}
		return ""
	}
	switch h.TransitFamily {
	case "", topology.TransitFamilyIPv4:
		if node.PublicIPv4 == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses ipv4 transit", chainName)
		}
	case topology.TransitFamilyIPv6:
		if node.PublicIPv6 == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses ipv6 transit", chainName)
		}
	case topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer:
		if node.PublicIPv4 == "" {
			return fmt.Sprintf("cannot remove public_ipv4 while enabled chain %q uses %s transit", chainName, h.TransitFamily)
		}
		if node.PublicIPv6 == "" {
			return fmt.Sprintf("cannot remove public_ipv6 while enabled chain %q uses %s transit", chainName, h.TransitFamily)
		}
	case topology.TransitFamilyWG0:
		if node.WGIP == "" {
			return fmt.Sprintf("cannot remove wg_ip while enabled chain %q uses wg0 transit", chainName)
		}
	}
	return ""
}
