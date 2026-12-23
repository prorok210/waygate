package chains

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func isUntouchedPersistedHop0(hops []store.ChainHop, prev *store.Chain) bool {
	if len(hops) == 0 || prev == nil || len(prev.Hops) == 0 {
		return false
	}
	cur := hops[0]
	old := prev.Hops[0]
	return cur.ID > 0 && cur.ChainID == prev.ID &&
		strings.EqualFold(strings.TrimSpace(cur.TransitFamily), strings.TrimSpace(old.TransitFamily)) &&
		strings.TrimSpace(cur.TransitInboundTag) == strings.TrimSpace(old.TransitInboundTag) &&
		strings.TrimSpace(cur.FallbackTransitInboundTag) == strings.TrimSpace(old.FallbackTransitInboundTag)
}

func (c *Service) prepareAndValidateChain(ctx context.Context, chain *store.Chain) error {
	snap, err := c.Store.LoadClusterSnapshot(ctx)
	if err != nil {
		return fmt.Errorf("load cluster snapshot for chain validation: %w", err)
	}
	return prepareAndValidateChainWithSnapshotWithRegistry(c.effectiveRegistry(), snap, chain, nil)
}

func prepareAndValidateChainWithSnapshotWithRegistry(reg *core.Registry, snap *store.ClusterSnapshot, chain, prev *store.Chain) error {
	reg = effectiveRegistry(reg)
	if chain == nil {
		return fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	if strings.TrimSpace(chain.Name) == "" {
		return fmt.Errorf("%w: chain name is required", store.ErrInvalidInput)
	}
	if chain.EntryPort < 0 || chain.EntryPort > 65535 {
		return fmt.Errorf("%w: entry_port must be between 0 and 65535", store.ErrInvalidInput)
	}
	if len(chain.Hops) < 1 || len(chain.Hops) > store.MaxChainHops {
		return fmt.Errorf("%w: hops must contain between 1 and %d entries", store.ErrInvalidInput, store.MaxChainHops)
	}
	if tag := strings.TrimSpace(chain.ClientInboundTag); tag != "" {
		normTag, err := topology.ValidateClientInboundTag(tag)
		if err != nil {
			return fmt.Errorf("%w: %w", store.ErrInvalidInput, err)
		}
		chain.ClientInboundTag = normTag
	} else {
		chain.ClientInboundTag = ""
	}
	gwByID := indexGatewaysByID(snap.Gateways)
	nodeByID := indexNodesByID(snap.Nodes)
	if err := validateChainGatewayInSnapshot(gwByID, chain); err != nil {
		return err
	}

	hops := make([]store.ChainHop, len(chain.Hops))
	copy(hops, chain.Hops)
	if isUntouchedPersistedHop0(hops, prev) {
		hops[0].TransitFamily = ""
	}

	seenNodes := make(map[int64]bool, len(hops))
	seenGateways := make(map[int64]bool, len(hops))
	var prevNode *store.Node
	for i := range hops {
		prevIsGateway := i > 0 && hops[i-1].IsGateway()
		curNode, err := validateAndNormalizeSingleHopFromSnapshot(reg, nodeByID, gwByID, chain, i, &hops[i], prevIsGateway, prevNode, seenNodes, seenGateways)
		if err != nil {
			return err
		}
		prevNode = curNode
	}

	chain.Hops = hops
	return validateCandidateChainGraphInSnapshotWithRegistry(reg, snap.Nodes, snap.Chains, chain)
}

func indexNodesByID(nodes []store.Node) map[int64]store.Node {
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func indexGatewaysByID(gateways []store.ExternalGateway) map[int64]store.ExternalGateway {
	out := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		out[gw.ID] = gw
	}
	return out
}

func validateAndNormalizeSingleHopFromSnapshot(
	reg *core.Registry,
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
	chain *store.Chain,
	idx int,
	h *store.ChainHop,
	prevIsGateway bool,
	prevNode *store.Node,
	seenNodes map[int64]bool,
	seenGateways map[int64]bool,
) (*store.Node, error) {
	if h.HopOrder != idx {
		return nil, fmt.Errorf("%w: hops must have contiguous hop_order 0..%d", store.ErrInvalidInput, len(chain.Hops)-1)
	}
	kind, err := resolveChainHopKind(h)
	if err != nil {
		return nil, err
	}
	if idx == 0 && kind != store.ChainHopKindNode {
		return nil, fmt.Errorf("%w: hop 0 must be a managed node", store.ErrInvalidInput)
	}
	h.Kind = kind
	if kind == store.ChainHopKindGateway {
		return nil, validateAndNormalizeGatewayHopFromSnapshot(gwByID, chain, h, seenGateways)
	}
	return validateAndNormalizeNodeHopFromSnapshot(reg, nodeByID, chain, idx, h, prevIsGateway, prevNode, seenNodes)
}

func resolveChainHopKind(h *store.ChainHop) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(h.Kind))
	if kind == "" {
		switch {
		case h.NodeID != nil && h.GatewayID == nil:
			return store.ChainHopKindNode, nil
		case h.GatewayID != nil && h.NodeID == nil:
			return store.ChainHopKindGateway, nil
		default:
			return "", fmt.Errorf("%w: hop %d kind is required", store.ErrInvalidInput, h.HopOrder)
		}
	}
	if kind != store.ChainHopKindNode && kind != store.ChainHopKindGateway {
		return "", fmt.Errorf("%w: hop %d unsupported kind %q", store.ErrInvalidInput, h.HopOrder, h.Kind)
	}
	return kind, nil
}

func validateAndNormalizeGatewayHopFromSnapshot(
	gwByID map[int64]store.ExternalGateway,
	chain *store.Chain,
	h *store.ChainHop,
	seenGateways map[int64]bool,
) error {
	if h.NodeID != nil {
		return fmt.Errorf("%w: gateway hop %d must not set node_id", store.ErrInvalidInput, h.HopOrder)
	}
	if h.GatewayID == nil || *h.GatewayID <= 0 {
		return fmt.Errorf("%w: gateway hop %d requires gateway_id > 0", store.ErrInvalidInput, h.HopOrder)
	}
	gwID := *h.GatewayID
	if seenGateways[gwID] {
		return fmt.Errorf("%w: duplicate gateway_id %d in chain hops", store.ErrInvalidInput, gwID)
	}
	if chain.EgressMode == topology.ChainModeGateway && chain.GatewayID != nil && *chain.GatewayID == gwID {
		return fmt.Errorf("%w: hop %d gateway_id %d duplicates chain egress gateway_id", store.ErrInvalidInput, h.HopOrder, gwID)
	}
	seenGateways[gwID] = true

	if _, ok := gwByID[gwID]; !ok {
		return fmt.Errorf("%w: hop %d references unknown gateway %d", store.ErrInvalidInput, h.HopOrder, gwID)
	}
	tf := strings.ToLower(strings.TrimSpace(h.TransitFamily))
	if tf != "" && tf != topology.TransitFamilyAuto {
		return fmt.Errorf("%w: gateway hop %d transit_family must be 'auto'", store.ErrInvalidInput, h.HopOrder)
	}
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return fmt.Errorf("%w: gateway hop %d must not set transit_inbound_tag", store.ErrInvalidInput, h.HopOrder)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return fmt.Errorf("%w: gateway hop %d must not set fallback_transit_inbound_tag", store.ErrInvalidInput, h.HopOrder)
	}
	h.TransitFamily = topology.TransitFamilyAuto
	h.TransitInboundTag = ""
	h.FallbackTransitInboundTag = ""
	h.TransitUUID = ""
	return nil
}

func validateAndNormalizeNodeHopFromSnapshot(
	reg *core.Registry,
	nodeByID map[int64]store.Node,
	chain *store.Chain,
	idx int,
	h *store.ChainHop,
	prevIsGateway bool,
	prevNode *store.Node,
	seenNodes map[int64]bool,
) (*store.Node, error) {
	if h.GatewayID != nil {
		return nil, fmt.Errorf("%w: node hop %d must not set gateway_id", store.ErrInvalidInput, h.HopOrder)
	}
	if h.NodeID == nil || *h.NodeID <= 0 {
		return nil, fmt.Errorf("%w: node hop %d requires node_id > 0", store.ErrInvalidInput, h.HopOrder)
	}
	nodeID := *h.NodeID
	if seenNodes[nodeID] {
		return nil, fmt.Errorf("%w: duplicate node_id %d in chain hops", store.ErrInvalidInput, nodeID)
	}
	seenNodes[nodeID] = true

	n, ok := nodeByID[nodeID]
	if !ok {
		return nil, fmt.Errorf("%w: hop %d references unknown node %d", store.ErrInvalidInput, h.HopOrder, nodeID)
	}
	if chain.Enabled && !n.Enabled {
		return nil, fmt.Errorf("%w: hop %d node %q is disabled", store.ErrInvalidInput, h.HopOrder, n.Name)
	}

	normTag, err := normalizeAdapterTransitInboundTag(h.TransitInboundTag)
	if err != nil {
		return nil, err
	}
	h.TransitInboundTag = normTag
	normFBTag, err := normalizeAdapterTransitInboundTag(h.FallbackTransitInboundTag)
	if err != nil {
		return nil, err
	}
	h.FallbackTransitInboundTag = normFBTag
	tf, err := validateNodeHopTransit(reg, prevNode, n, idx, h.TransitFamily, h.TransitInboundTag, h.FallbackTransitInboundTag, prevIsGateway, chain.Enabled)
	if err != nil {
		return nil, err
	}
	h.TransitFamily = tf
	if idx == 0 {
		h.TransitUUID = ""
		return &n, nil
	}
	if strings.TrimSpace(h.TransitUUID) == "" {
		tuuid, err := generateUUIDv4()
		if err != nil {
			return nil, fmt.Errorf("generate hop transit_uuid: %w", err)
		}
		h.TransitUUID = tuuid
	}
	return &n, nil
}

func validateCandidateChainGraphInSnapshotWithRegistry(reg *core.Registry, allNodes []store.Node, allChains []store.Chain, chain *store.Chain) error {
	if chain == nil || chain.EgressMode == topology.ChainModeBlackhole {
		return nil
	}

	reg = effectiveRegistry(reg)
	nodeConfigs := buildValidationNodeConfigs(allNodes, chain.Enabled)
	candID := nextCandidateChainID(chain.ID, allChains)

	var chainConfigs []topology.ChainConfig
	if !chain.Enabled {
		candCopy := *chain
		candCopy.ID = candID
		candCopy.Enabled = true
		chainConfigs = []topology.ChainConfig{storeChainToXrayChain(candCopy)}
	} else {
		// For enabled chains, validate full enabled cluster graph so cross-chain HAProxy SNI/port
		// conflicts and core capabilities are checked fail-closed before persistence.
		chainConfigs = buildValidationChainConfigs(allChains, *chain, candID)
	}

	if _, err := core.CompileClusterWithOptions(reg, topology.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}, core.CompileOptions{}); err != nil {
		return fmt.Errorf("%w: %w", store.ErrInvalidInput, err)
	}
	return nil
}

// BuildValidationNodeConfigs converts store nodes to graph-validation NodeConfigs.
func BuildValidationNodeConfigs(allNodes []store.Node, chainEnabled bool) []topology.NodeConfig {
	return buildValidationNodeConfigs(allNodes, chainEnabled)
}

// BuildValidationChainConfigs merges a candidate chain into existing store chains for graph validation.
func BuildValidationChainConfigs(allChains []store.Chain, cand store.Chain, candID int64) []topology.ChainConfig {
	return buildValidationChainConfigs(allChains, cand, candID)
}

func buildValidationNodeConfigs(allNodes []store.Node, chainEnabled bool) []topology.NodeConfig {
	nodeConfigs := make([]topology.NodeConfig, 0, len(allNodes))
	for _, n := range allNodes {
		nc := storeNodeToGraphNodeConfig(n)
		if !chainEnabled {
			// When validating structure/core-compatibility of a disabled chain, allow disabled
			// nodes and fill synthetic RFC placeholder addresses so IP/key readiness is checked
			// only upon enabling or probing.
			nc.Enabled = true
			if strings.TrimSpace(nc.PublicIPv4) == "" {
				nc.PublicIPv4 = "198.51.100.1"
			}
			if strings.TrimSpace(nc.PublicIPv6) == "" {
				nc.PublicIPv6 = "2001:db8::1"
			}
			if strings.TrimSpace(nc.WGIP) == "" {
				nc.WGIP = "10.250.0.1"
			}
			if strings.TrimSpace(nc.RealitySNI) == "" {
				nc.RealitySNI = "example.com"
			}
		}
		nodeConfigs = append(nodeConfigs, nc)
	}
	return nodeConfigs
}

func nextCandidateChainID(id int64, allChains []store.Chain) int64 {
	if id > 0 {
		return id
	}
	var maxID int64
	for _, ch := range allChains {
		if ch.ID > maxID {
			maxID = ch.ID
		}
	}
	return maxID + 1
}

func buildValidationChainConfigs(allChains []store.Chain, cand store.Chain, candID int64) []topology.ChainConfig {
	chainConfigs := make([]topology.ChainConfig, 0, len(allChains)+1)
	replaced := false
	cand.ID = candID
	for _, ch := range allChains {
		if ch.ID == candID {
			chainConfigs = append(chainConfigs, storeChainToXrayChain(cand))
			replaced = true
		} else {
			chainConfigs = append(chainConfigs, storeChainToXrayChain(ch))
		}
	}
	if !replaced {
		chainConfigs = append(chainConfigs, storeChainToXrayChain(cand))
	}
	return chainConfigs
}

func storeNodeToGraphNodeConfig(n store.Node) topology.NodeConfig {
	coreType := strings.ToLower(strings.TrimSpace(n.CoreType))
	if coreType == "" {
		coreType = core.CoreTypeXray
	}
	configMode := strings.ToLower(strings.TrimSpace(n.ConfigMode))
	if configMode == "" {
		configMode = core.ConfigModeManaged
	}
	return topology.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         coreType,
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       configMode,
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

func storeChainToXrayChain(c store.Chain) topology.ChainConfig {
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
	return cc
}

func effectiveL4TargetPortForInbound(reg *core.Registry, entryPort int, clientInboundTag string, to store.Node) int {
	if strings.EqualFold(strings.TrimSpace(to.CoreType), core.CoreTypeHAProxy) {
		return effectiveL4TargetPort(entryPort, to)
	}
	if port, err := topology.EffectiveChainL4TargetPortWithResolver(storeNodeToGraphNodeConfig(to), topology.ChainConfig{
		EntryPort:        entryPort,
		ClientInboundTag: clientInboundTag,
	}, effectiveRegistry(reg).NodeParserResolver()); err == nil && port > 0 {
		return port
	}
	return effectiveL4TargetPort(entryPort, to)
}

func effectiveL4TargetPort(entryPort int, to store.Node) int {
	if entryPort > 0 {
		return entryPort
	}
	if strings.EqualFold(strings.TrimSpace(to.CoreType), core.CoreTypeHAProxy) {
		if strings.TrimSpace(to.CoreConfigJSON) != "" {
			var parsed struct {
				DefaultListenPort int `json:"default_listen_port"`
			}
			if err := json.Unmarshal([]byte(to.CoreConfigJSON), &parsed); err == nil && parsed.DefaultListenPort > 0 {
				return parsed.DefaultListenPort
			}
		}
		return topology.DefaultPublicPort
	}
	if to.ExitSNIMux {
		if to.DirectPort > 0 {
			return to.DirectPort
		}
		return topology.DefaultDirectPort
	}
	return topology.DefaultPublicPort
}

func normalizeAdapterTransitInboundTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	normTag, tagErr := topology.ValidateTransitInboundTag(trimmed)
	if tagErr != nil {
		return "", fmt.Errorf("%w: %w", store.ErrInvalidInput, tagErr)
	}
	return normTag, nil
}

func validateNodeHopTransit(reg *core.Registry, from *store.Node, to store.Node, idx int, rawFamily, transitInboundTag, fallbackTransitInboundTag string, prevIsGateway, requireEnabled bool) (string, error) {
	if idx == 0 {
		return validateNodeHop0Transit(rawFamily, transitInboundTag, fallbackTransitInboundTag)
	}
	tf := normalizedNodeTransitFamily(rawFamily)
	if err := validateNodeHopTransitPair(idx, tf, transitInboundTag, fallbackTransitInboundTag, prevIsGateway); err != nil {
		return "", err
	}
	if !requireEnabled {
		return tf, nil
	}
	if err := validateTransitFamilyNodes(reg, from, to, tf, transitInboundTag); err != nil {
		return "", err
	}
	if fallbackTransitInboundTag != "" {
		fbFam := tf
		if topology.IsPreferTransitFamily(fbFam) {
			fbFam = topology.TransitFamilyIPv4
		}
		if err := validateTransitFamilyNodes(reg, from, to, fbFam, fallbackTransitInboundTag); err != nil {
			return "", err
		}
	}
	return tf, nil
}

func validateNodeHop0Transit(rawFamily, transitInboundTag, fallbackTransitInboundTag string) (string, error) {
	if strings.TrimSpace(rawFamily) != "" {
		return "", fmt.Errorf("%w: hop 0 must not set transit_family: transit_family applies to the incoming transit edge and must be set on the target hop (hop_order >= 1)", store.ErrInvalidInput)
	}
	if transitInboundTag != "" {
		return "", fmt.Errorf("%w: hop 0 must not set transit_inbound_tag", store.ErrInvalidInput)
	}
	if fallbackTransitInboundTag != "" {
		return "", fmt.Errorf("%w: hop 0 must not set fallback_transit_inbound_tag", store.ErrInvalidInput)
	}
	return topology.TransitFamilyIPv4, nil
}

func validateNodeHopTransitPair(idx int, tf, transitInboundTag, fallbackTransitInboundTag string, prevIsGateway bool) error {
	switch tf {
	case topology.TransitFamilyIPv4,
		topology.TransitFamilyIPv6,
		topology.TransitFamilyIPv6Prefer,
		topology.TransitFamilyIPv4Prefer,
		topology.TransitFamilyWG0:
	default:
		return fmt.Errorf("%w: unsupported transit_family %q", store.ErrInvalidInput, tf)
	}
	if tf == topology.TransitFamilyWG0 && transitInboundTag != "" {
		return fmt.Errorf("%w: hop %d transit_inbound_tag must be empty when transit_family is 'wg0'", store.ErrInvalidInput, idx)
	}
	if tf == topology.TransitFamilyWG0 && fallbackTransitInboundTag != "" {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must be empty when transit_family is 'wg0'", store.ErrInvalidInput, idx)
	}
	if fallbackTransitInboundTag != "" && fallbackTransitInboundTag == transitInboundTag {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must differ from transit_inbound_tag", store.ErrInvalidInput, idx)
	}
	if prevIsGateway && tf == topology.TransitFamilyWG0 {
		return fmt.Errorf("%w: hop %d wg0 transit cannot immediately follow a gateway hop", store.ErrInvalidInput, idx)
	}
	return nil
}

func validateChainGatewayInSnapshot(gwByID map[int64]store.ExternalGateway, chain *store.Chain) error {
	switch chain.EgressMode {
	case topology.ChainModeGateway:
		if chain.GatewayID == nil || *chain.GatewayID <= 0 {
			return fmt.Errorf("%w: gateway_id > 0 is required when egress_mode is 'gateway'", store.ErrInvalidInput)
		}
		if _, ok := gwByID[*chain.GatewayID]; !ok {
			return fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *chain.GatewayID)
		}
		return nil
	case topology.ChainModeDirect, topology.ChainModeBlackhole:
		if chain.GatewayID != nil {
			return fmt.Errorf("%w: gateway_id is only allowed when egress_mode is 'gateway'", store.ErrInvalidInput)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported egress_mode %q", store.ErrInvalidInput, chain.EgressMode)
	}
}

func validateTransitFamilyNodes(reg *core.Registry, from *store.Node, to store.Node, tf, transitInboundTag string) error {
	if tf != topology.TransitFamilyWG0 {
		if tin, ok := resolveEffectiveTransitInboundDescriptor(reg, from, to, tf, transitInboundTag); ok {
			if tin.SecurityMode == topology.SecurityModeNone || tin.CDNHost != "" {
				return nil
			}
		}
	}
	switch tf {
	case topology.TransitFamilyIPv4:
		if strings.TrimSpace(to.PublicIPv4) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv4 for ipv4 transit", store.ErrInvalidInput, to.Name)
		}
	case topology.TransitFamilyIPv6:
		if strings.TrimSpace(to.PublicIPv6) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv6 for ipv6 transit", store.ErrInvalidInput, to.Name)
		}
		if from != nil && strings.TrimSpace(from.PublicIPv6) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv6 for ipv6 transit to %q", store.ErrInvalidInput, from.Name, to.Name)
		}
	case topology.TransitFamilyIPv6Prefer, topology.TransitFamilyIPv4Prefer:
		return validatePreferTransitNodes(from, to, tf)
	case topology.TransitFamilyWG0:
		if strings.TrimSpace(to.WGIP) == "" {
			return fmt.Errorf("%w: hop node %q requires wg_ip for wg0 transit", store.ErrInvalidInput, to.Name)
		}
	default:
		return fmt.Errorf("%w: unsupported transit_family %q", store.ErrInvalidInput, tf)
	}
	return nil
}

func validatePreferTransitNodes(from *store.Node, to store.Node, tf string) error {
	if strings.TrimSpace(to.PublicIPv4) == "" {
		return fmt.Errorf("%w: hop node %q requires public_ipv4 for %s transit", store.ErrInvalidInput, to.Name, tf)
	}
	if strings.TrimSpace(to.PublicIPv6) == "" {
		return fmt.Errorf("%w: hop node %q requires public_ipv6 for %s transit", store.ErrInvalidInput, to.Name, tf)
	}
	if from != nil {
		if strings.TrimSpace(from.PublicIPv4) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv4 for %s transit to %q", store.ErrInvalidInput, from.Name, tf, to.Name)
		}
		if strings.TrimSpace(from.PublicIPv6) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv6 for %s transit to %q", store.ErrInvalidInput, from.Name, tf, to.Name)
		}
	}
	return nil
}

func (c *Service) lockReconcile() func() {
	if c.ReconcileMu == nil {
		return func() {}
	}
	c.ReconcileMu.Lock()
	return c.ReconcileMu.Unlock
}

func (c *Service) currentTime() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *Service) effectiveProbeTimeout() time.Duration {
	if c.ProbeTimeout > 0 && c.ProbeTimeout <= upstream.MaxProbeTimeout {
		return c.ProbeTimeout
	}
	return upstream.DefaultProbeTimeout
}

func (c *Service) effectiveRevertTimeout() time.Duration {
	if c.RevertTimeout > 0 {
		return c.RevertTimeout
	}
	return upstream.DefaultRevertTimeout
}

func (c *Service) recordAudit(ctx context.Context, actor, action string, targetID int64, meta map[string]any) {
	if c.Audit == nil {
		return
	}
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = c.Audit.Record(auditCtx, actor, action, "chain", strconv.FormatInt(targetID, 10), meta)
}

func chainAuditMeta(ch *store.Chain) map[string]any {
	if ch == nil {
		return nil
	}
	meta := map[string]any{
		"name":        ch.Name,
		"egress_mode": ch.EgressMode,
		"entry_port":  ch.EntryPort,
		"enabled":     ch.Enabled,
		"hop_count":   len(ch.Hops),
	}
	if ch.GatewayID != nil {
		meta["gateway_id"] = *ch.GatewayID
	}
	return meta
}

func sanitizeProbeEgressIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return ""
	}
	return addr.Unmap().String()
}

func sanitizeShortError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(trimmed), 256))
	count := 0
	for _, r := range trimmed {
		if count >= 256 {
			break
		}
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
		count++
	}
	return strings.TrimSpace(b.String())
}

// WrapChainRevertError wraps a chain apply failure with a rollback failure.
func WrapChainRevertError(initialErr, rbErr error) error {
	return wrapChainRevertError(initialErr, rbErr)
}

func wrapChainRevertError(initialErr, rbErr error) error {
	var (
		nodeID   int64
		nodeName string
		reason   string
	)
	var rbRecErr *clustersync.ReconcileError
	if errors.As(rbErr, &rbRecErr) && rbRecErr != nil {
		nodeID = rbRecErr.NodeID
		nodeName = rbRecErr.NodeName
		reason = rbRecErr.Reason
		if reason == "" {
			reason = "cluster rollback failed"
		}
	} else {
		reason = "database rollback failed"
	}
	var initRecErr *clustersync.ReconcileError
	if errors.As(initialErr, &initRecErr) && initRecErr != nil {
		if nodeID == 0 {
			nodeID = initRecErr.NodeID
		}
		if nodeName == "" {
			nodeName = initRecErr.NodeName
		}
	}
	rollbackRecErr := &clustersync.ReconcileError{
		NodeID:   nodeID,
		NodeName: nodeName,
		Stage:    clustersync.ReconcileStageRollback,
		Reason:   reason,
		Err:      fmt.Errorf("%w (%w)", initialErr, rbErr),
	}
	return fmt.Errorf("%w: %w", ErrChainRevertFailed, rollbackRecErr)
}

func generateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
