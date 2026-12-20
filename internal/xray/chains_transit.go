package xray

import (
	"fmt"
	"sort"
	"strings"
)

type transitEdgeOwner struct {
	chainID  int64
	hopOrder int
}

type transitEdgeGroup struct {
	tag       string
	wirePfx   string
	inbound   resolvedTransitInbound
	edges     []transitEdge
	needV4    bool
	needV6    bool
	needWG0   bool
	realityTo string
}

func (b *graphNodeBuilder) groupTransitEdges() ([]transitEdgeGroup, error) {
	if len(b.transitEdges) == 0 {
		return nil, nil
	}
	byTag := make(map[string][]transitEdge)
	for _, edge := range b.transitEdges {
		tag := strings.TrimSpace(edge.hop.TransitInboundTag)
		byTag[tag] = append(byTag[tag], edge)
		if fbTag := strings.TrimSpace(edge.hop.FallbackTransitInboundTag); fbTag != "" {
			fbEdge := edge
			if IsPreferTransitFamily(fbEdge.hop.TransitFamily) {
				fbEdge.hop.TransitFamily = TransitFamilyIPv4
			}
			byTag[fbTag] = append(byTag[fbTag], fbEdge)
		}
	}
	tags := make([]string, 0, len(byTag))
	for tag := range byTag {
		tags = append(tags, tag)
	}
	sort.Slice(tags, func(i, j int) bool {
		if tags[i] == "" {
			return true
		}
		if tags[j] == "" {
			return false
		}
		return tags[i] < tags[j]
	})

	groups := make([]transitEdgeGroup, 0, len(tags))
	for _, tag := range tags {
		tin, err := resolveNodeTransitInbound(b.vn, tag, b.compiled.defaults)
		if err != nil {
			return nil, err
		}
		if !tin.enabled {
			return nil, fmt.Errorf("xray: node %q transit_inbound %q is disabled", b.vn.cfg.Name, tin.tag)
		}
		edges := byTag[tag]
		needV4, needV6, needWG0 := inspectTransitFamilies(edges)
		pfx := "transit"
		if tag != "" {
			pfx = NamedTransitInboundWireTagPrefix(tag)
		}
		groups = append(groups, transitEdgeGroup{
			tag:     tag,
			wirePfx: pfx,
			inbound: tin,
			edges:   edges,
			needV4:  needV4,
			needV6:  needV6,
			needWG0: needWG0,
		})
	}
	return groups, nil
}

func hasPrimaryPublicRealityGroup(groups []transitEdgeGroup) bool {
	for _, g := range groups {
		if g.tag == "" && (g.needV4 || g.needV6) && g.inbound.securityMode == SecurityModeReality {
			return true
		}
	}
	return false
}

func (b *graphNodeBuilder) prepareRealityAndTransitGroups(
	groups []transitEdgeGroup,
	primaryTransitPort int,
	needPrimaryTransitReality, needPrimaryReality bool,
) (string, error) {
	realityDest, err := b.prepareRealityAndTransitPorts(primaryTransitPort, needPrimaryTransitReality, needPrimaryReality)
	if err != nil {
		return "", err
	}
	clusterIPs := CollectClusterIPs(b.state.Nodes)
	apiPort := b.compiled.defaults.apiPort

	for i := range groups {
		g := &groups[i]
		if g.tag == "" {
			g.realityTo = realityDest
			continue
		}
		if prev, exists := b.usedPorts[g.inbound.port]; exists {
			return "", fmt.Errorf("xray: node %q port %d collision between %s and %s", b.vn.cfg.Name, g.inbound.port, prev, g.wirePfx)
		}
		b.usedPorts[g.inbound.port] = g.wirePfx
		if g.inbound.securityMode == SecurityModeReality {
			dest, destErr := resolveTransitInboundRealityDest(b.vn, g.inbound, clusterIPs)
			if destErr != nil {
				return "", destErr
			}
			g.realityTo = dest
			if err := checkTransitInboundCoverPortConflict(b.vn.cfg.Name, g.inbound, apiPort, "api"); err != nil {
				return "", err
			}
		}
	}
	if err := b.checkTransitGroupCoverPortCollisions(groups); err != nil {
		return "", err
	}
	return realityDest, nil
}

func (b *graphNodeBuilder) checkTransitGroupCoverPortCollisions(groups []transitEdgeGroup) error {
	for _, g := range groups {
		if g.tag == "" || g.inbound.securityMode != SecurityModeReality {
			continue
		}
		for _, other := range groups {
			if err := checkTransitInboundCoverPortConflict(b.vn.cfg.Name, g.inbound, other.inbound.port, other.wirePfx); err != nil {
				return err
			}
		}
		for _, cg := range b.clientGroups {
			if err := checkTransitInboundCoverPortConflict(b.vn.cfg.Name, g.inbound, cg.listenPort, fmt.Sprintf("client port %d", cg.listenPort)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *graphNodeBuilder) appendTransitGroups(groups []transitEdgeGroup, _ string) error {
	if len(groups) == 0 {
		return nil
	}
	seenTransitUUIDs := make(map[string]transitEdgeOwner, len(b.transitEdges))
	appendedTargets := make(map[transitEdgeOwner]struct{}, len(b.transitEdges))
	for _, g := range groups {
		if err := b.appendSingleTransitGroup(g, seenTransitUUIDs, appendedTargets); err != nil {
			return err
		}
	}
	return nil
}

func (b *graphNodeBuilder) appendSingleTransitGroup(
	g transitEdgeGroup,
	seenTransitUUIDs map[string]transitEdgeOwner,
	appendedTargets map[transitEdgeOwner]struct{},
) error {
	tin := g.inbound
	publicFlow := clientFlowForTransport(tin.transport)
	publicClients, wgXHTTPClients, wgTCPClients, err := b.partitionGroupTransitClients(g.edges, publicFlow, seenTransitUUIDs)
	if err != nil {
		return err
	}

	specs, err := resolveTransitListenersWithPrefix(
		b.vn.cfg, tin.port, g.needV4, g.needV6, g.needWG0, tin.securityMode, tin.noneListenAddr, g.wirePfx,
	)
	if err != nil {
		return err
	}

	transitTags, err := b.appendResolvedTransitInboundsForGroup(specs, g, publicClients, wgXHTTPClients, wgTCPClients)
	if err != nil {
		return err
	}
	for _, edge := range g.edges {
		owner := transitEdgeOwner{chainID: edge.chain.cfg.ID, hopOrder: edge.hop.HopOrder}
		if _, done := appendedTargets[owner]; !done {
			if err := b.appendChainTargetOutbound(edge.chain, edge.hop.HopOrder); err != nil {
				return err
			}
			appendedTargets[owner] = struct{}{}
		}
		userEmail := fmt.Sprintf("transit-c%d-h%d", edge.chain.cfg.ID, edge.hop.HopOrder)
		target := chainHopTarget(edge.chain, edge.hop.HopOrder)
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), transitTags...),
			User:        []string{userEmail},
			OutboundTag: target.outboundTag,
			BalancerTag: target.balancerTag,
		})
	}
	return nil
}

func (b *graphNodeBuilder) partitionGroupTransitClients(
	edges []transitEdge,
	publicFlow string,
	seenTransitUUIDs map[string]transitEdgeOwner,
) (publicClients, wgXHTTPClients, wgTCPClients []VLESSClient, err error) {
	publicClients = make([]VLESSClient, 0, len(edges))
	for _, edge := range edges {
		owner := transitEdgeOwner{chainID: edge.chain.cfg.ID, hopOrder: edge.hop.HopOrder}
		if prevOwner, dup := seenTransitUUIDs[edge.hop.TransitUUID]; dup && prevOwner != owner {
			return nil, nil, nil, fmt.Errorf("xray: duplicate transit_uuid on node %q", b.vn.cfg.Name)
		}
		seenTransitUUIDs[edge.hop.TransitUUID] = owner
		client := VLESSClient{
			ID:    edge.hop.TransitUUID,
			Email: fmt.Sprintf("transit-c%d-h%d", edge.chain.cfg.ID, edge.hop.HopOrder),
			Level: 0,
		}
		if edge.hop.TransitFamily == TransitFamilyWG0 {
			if isSingboxTransitEdge(edge, b.compiled.nodesByID) {
				wgTCPClients = append(wgTCPClients, client)
			} else {
				wgXHTTPClients = append(wgXHTTPClients, client)
			}
			continue
		}
		client.Flow = publicFlow
		publicClients = append(publicClients, client)
	}
	return publicClients, wgXHTTPClients, wgTCPClients, nil
}

func (b *graphNodeBuilder) appendResolvedTransitInboundsForGroup(
	specs []transitListenerSpec,
	g transitEdgeGroup,
	publicClients, wgXHTTPClients, wgTCPClients []VLESSClient,
) ([]string, error) {
	td := b.compiled.defaults
	tin := g.inbound
	transitTags := make([]string, 0, len(specs)+1)
	for _, spec := range specs {
		v6Only := spec.sockopt != nil && spec.sockopt.V6Only
		if err := b.registerPortBind(spec.tag, spec.listen, spec.port, v6Only); err != nil {
			return nil, err
		}
		if spec.isWG0 {
			tags, err := b.appendWG0TransitInbounds(spec, tin.port, wgXHTTPClients, wgTCPClients)
			if err != nil {
				return nil, err
			}
			transitTags = append(transitTags, tags...)
			continue
		}
		var transitXMux *XHTTPXMuxSettings
		transitSockopt := spec.sockopt
		if tin.transport != TransitTransportVision {
			transitXMux = b.transitXMux
			if tin.tag != "" && tin.transitXMux != nil {
				transitXMux = tin.transitXMux
			}
			transitSockopt = mergeSockoptKeepAlive(spec.sockopt, "", b.transitKeepAlive)
		}
		shortIDs := tin.shortIDs
		if len(shortIDs) == 0 {
			shortIDs = []string{b.vn.cfg.RealityShortID}
		}
		b.inbounds = append(b.inbounds, buildVLESSInboundWithOptions(vlessInboundOptions{
			tag:             spec.tag,
			listen:          spec.listen,
			port:            spec.port,
			clients:         publicClients,
			transport:       tin.transport,
			securityMode:    tin.securityMode,
			dest:            g.realityTo,
			sni:             tin.realitySNI,
			privateKey:      b.vn.cfg.RealityPrivateKey,
			shortIDs:        shortIDs,
			tlsCertFile:     tin.tlsCertFile,
			tlsKeyFile:      tin.tlsKeyFile,
			tlsSNI:          tin.tlsSNI,
			tlsALPN:         tin.tlsALPN,
			xhttpMode:       firstSubNonEmpty(tin.xhttpMode, td.xhttpMode),
			xhttpPath:       firstSubNonEmpty(tin.xhttpPath, td.xhttpPath),
			xhttpHost:       tin.xhttpHost,
			xPadding:        td.xPadding,
			xmux:            transitXMux,
			wsPath:          tin.wsPath,
			wsHost:          tin.wsHost,
			grpcServiceName: tin.grpcServiceName,
			httpUpgradePath: tin.httpUpgradePath,
			httpUpgradeHost: tin.httpUpgradeHost,
			sockopt:         transitSockopt,
			sniffing:        b.sniffing,
		}))
		transitTags = append(transitTags, spec.tag)
	}
	return transitTags, nil
}
