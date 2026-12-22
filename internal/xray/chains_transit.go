package xray

import (
	"fmt"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

type transitEdgeOwner struct {
	chainID  int64
	hopOrder int
}

type transitEdgeGroup struct {
	tag       string
	wirePfx   string
	inbound   topology.ResolvedTransitInbound
	edges     []topology.TransitEdge
	needV4    bool
	needV6    bool
	needWG0   bool
	realityTo string
}

func (b *graphNodeBuilder) groupTransitEdges() ([]transitEdgeGroup, error) {
	if len(b.transitEdges) == 0 {
		return nil, nil
	}
	byTag := make(map[string][]topology.TransitEdge)
	for _, edge := range b.transitEdges {
		tag := strings.TrimSpace(edge.Hop.TransitInboundTag)
		byTag[tag] = append(byTag[tag], edge)
		if fbTag := strings.TrimSpace(edge.Hop.FallbackTransitInboundTag); fbTag != "" {
			fbEdge := edge
			if topology.IsPreferTransitFamily(fbEdge.Hop.TransitFamily) {
				fbEdge.Hop.TransitFamily = topology.TransitFamilyIPv4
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
		tin, err := topology.ResolveNodeTransitInbound(b.vn, tag, b.compiled.Defaults)
		if err != nil {
			return nil, err
		}
		if !tin.Enabled {
			return nil, fmt.Errorf("xray: node %q transit_inbound %q is disabled", b.vn.Cfg.Name, tin.Tag)
		}
		edges := byTag[tag]
		needV4, needV6, needWG0 := topology.InspectTransitFamilies(edges)
		pfx := "transit"
		if tag != "" {
			pfx = topology.NamedTransitInboundWireTagPrefix(tag)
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
		if g.tag == "" && (g.needV4 || g.needV6) && g.inbound.SecurityMode == topology.SecurityModeReality {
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
	clusterIPs := topology.CollectClusterIPs(b.state.Nodes)
	apiPort := b.compiled.Defaults.APIPort

	for i := range groups {
		g := &groups[i]
		if g.tag == "" {
			g.realityTo = realityDest
			continue
		}
		if prev, exists := b.usedPorts[g.inbound.Port]; exists {
			return "", fmt.Errorf("xray: node %q port %d collision between %s and %s", b.vn.Cfg.Name, g.inbound.Port, prev, g.wirePfx)
		}
		b.usedPorts[g.inbound.Port] = g.wirePfx
		if g.inbound.SecurityMode == topology.SecurityModeReality {
			dest, destErr := topology.ResolveTransitInboundRealityDest(b.vn, g.inbound, clusterIPs)
			if destErr != nil {
				return "", destErr
			}
			g.realityTo = dest
			if err := topology.CheckTransitInboundCoverPortConflict(b.vn.Cfg.Name, g.inbound, apiPort, "api"); err != nil {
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
		if g.tag == "" || g.inbound.SecurityMode != topology.SecurityModeReality {
			continue
		}
		for _, other := range groups {
			if err := topology.CheckTransitInboundCoverPortConflict(b.vn.Cfg.Name, g.inbound, other.inbound.Port, other.wirePfx); err != nil {
				return err
			}
		}
		for _, cg := range b.clientGroups {
			if err := topology.CheckTransitInboundCoverPortConflict(b.vn.Cfg.Name, g.inbound, cg.ListenPort, fmt.Sprintf("client port %d", cg.ListenPort)); err != nil {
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
	publicFlow := topology.ClientFlowForTransport(tin.Transport)
	publicClients, wgXHTTPClients, wgTCPClients, err := b.partitionGroupTransitClients(g.edges, publicFlow, seenTransitUUIDs)
	if err != nil {
		return err
	}

	specs, err := topology.ResolveTransitListenersWithPrefix(
		b.vn.Cfg, tin.Port, g.needV4, g.needV6, g.needWG0, tin.SecurityMode, tin.NoneListenAddr, g.wirePfx,
	)
	if err != nil {
		return err
	}

	transitTags, err := b.appendResolvedTransitInboundsForGroup(specs, g, publicClients, wgXHTTPClients, wgTCPClients)
	if err != nil {
		return err
	}
	for _, edge := range g.edges {
		owner := transitEdgeOwner{chainID: edge.Chain.Cfg.ID, hopOrder: edge.Hop.HopOrder}
		if _, done := appendedTargets[owner]; !done {
			if err := b.appendChainTargetOutbound(edge.Chain, edge.Hop.HopOrder); err != nil {
				return err
			}
			appendedTargets[owner] = struct{}{}
		}
		userEmail := fmt.Sprintf("transit-c%d-h%d", edge.Chain.Cfg.ID, edge.Hop.HopOrder)
		target := topology.ChainHopTarget(edge.Chain, edge.Hop.HopOrder)
		b.rules = append(b.rules, RoutingRule{
			Type:        "field",
			InboundTag:  append([]string(nil), transitTags...),
			User:        []string{userEmail},
			OutboundTag: target.OutboundTag,
			BalancerTag: target.BalancerTag,
		})
	}
	return nil
}

func (b *graphNodeBuilder) partitionGroupTransitClients(
	edges []topology.TransitEdge,
	publicFlow string,
	seenTransitUUIDs map[string]transitEdgeOwner,
) (publicClients, wgXHTTPClients, wgTCPClients []topology.VLESSClient, err error) {
	publicClients = make([]topology.VLESSClient, 0, len(edges))
	for _, edge := range edges {
		owner := transitEdgeOwner{chainID: edge.Chain.Cfg.ID, hopOrder: edge.Hop.HopOrder}
		if prevOwner, dup := seenTransitUUIDs[edge.Hop.TransitUUID]; dup && prevOwner != owner {
			return nil, nil, nil, fmt.Errorf("xray: duplicate transit_uuid on node %q", b.vn.Cfg.Name)
		}
		seenTransitUUIDs[edge.Hop.TransitUUID] = owner
		client := topology.VLESSClient{
			ID:    edge.Hop.TransitUUID,
			Email: fmt.Sprintf("transit-c%d-h%d", edge.Chain.Cfg.ID, edge.Hop.HopOrder),
			Level: 0,
		}
		if edge.Hop.TransitFamily == topology.TransitFamilyWG0 {
			if topology.IsSingboxTransitEdge(edge, b.compiled.NodesByID) {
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
	specs []topology.TransitListenerSpec,
	g transitEdgeGroup,
	publicClients, wgXHTTPClients, wgTCPClients []topology.VLESSClient,
) ([]string, error) {
	td := b.compiled.Defaults
	tin := g.inbound
	transitTags := make([]string, 0, len(specs)+1)
	for _, spec := range specs {
		v6Only := spec.Sockopt != nil && spec.Sockopt.V6Only
		if err := b.registerPortBind(spec.Tag, spec.Listen, spec.Port, v6Only); err != nil {
			return nil, err
		}
		if spec.IsWG0 {
			tags, err := b.appendWG0TransitInbounds(spec, tin.Port, wgXHTTPClients, wgTCPClients)
			if err != nil {
				return nil, err
			}
			transitTags = append(transitTags, tags...)
			continue
		}
		var transitXMux *topology.XHTTPXMuxSettings
		transitSockopt := spec.Sockopt
		if tin.Transport != topology.TransitTransportVision {
			transitXMux = b.transitXMux
			if tin.Tag != "" && tin.TransitXMux != nil {
				transitXMux = tin.TransitXMux
			}
			transitSockopt = mergeSockoptKeepAlive(spec.Sockopt, "", b.transitKeepAlive)
		}
		shortIDs := tin.ShortIDs
		if len(shortIDs) == 0 {
			shortIDs = []string{b.vn.Cfg.RealityShortID}
		}
		b.inbounds = append(b.inbounds, buildVLESSInboundWithOptions(vlessInboundOptions{
			tag:             spec.Tag,
			listen:          spec.Listen,
			port:            spec.Port,
			clients:         publicClients,
			transport:       tin.Transport,
			securityMode:    tin.SecurityMode,
			dest:            g.realityTo,
			sni:             tin.RealitySNI,
			privateKey:      b.vn.Cfg.RealityPrivateKey,
			shortIDs:        shortIDs,
			tlsCertFile:     tin.TLSCertFile,
			tlsKeyFile:      tin.TLSKeyFile,
			tlsSNI:          tin.TLSSNI,
			tlsALPN:         tin.TLSALPN,
			xhttpMode:       topology.FirstNonEmpty(tin.XHTTPMode, td.XHTTPMode),
			xhttpPath:       topology.FirstNonEmpty(tin.XHTTPPath, td.XHTTPPath),
			xhttpHost:       tin.XHTTPHost,
			xPadding:        td.XPadding,
			xmux:            transitXMux,
			wsPath:          tin.WSPath,
			wsHost:          tin.WSHost,
			grpcServiceName: tin.GRPCServiceName,
			httpUpgradePath: tin.HTTPUpgradePath,
			httpUpgradeHost: tin.HTTPUpgradeHost,
			sockopt:         transitSockopt,
			sniffing:        b.sniffing,
		}))
		transitTags = append(transitTags, spec.Tag)
	}
	return transitTags, nil
}
