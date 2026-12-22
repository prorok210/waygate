package sync

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

var _ metrics.CyclePreparer = (*ClusterSyncer)(nil)

type collectCycleContextKey struct{}

type collectCycleSnapshot struct {
	nodes           []store.Node
	nodeByID        map[int64]store.Node
	nodeByName      map[string]store.Node
	chains          []store.Chain
	gateways        []store.ExternalGateway
	gwByID          map[int64]store.ExternalGateway
	clusterIPs      []netip.Addr
	mirrorsByNodeID map[int64][]store.SubscriptionMirror
	hasMirrors      bool
}

// PrepareCycle preloads cluster nodes, chains, external gateways, subscription mirrors,
// and gateway DNS cache entries once for an entire metrics.Collector.CollectOnce cycle
// and attaches the immutable read-only snapshot to the returned context so per-node
// FetchNodeSnapshot and SnapshotEnricher calls avoid O(N^2) repeated queries and DNS lookups.
func (s *ClusterSyncer) PrepareCycle(ctx context.Context) (context.Context, error) {
	if s == nil || s.store == nil {
		return ctx, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: preload cycle nodes: %w", err)
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: preload cycle chains: %w", err)
	}
	gateways, err := s.store.ListExternalGateways(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: preload cycle external gateways: %w", err)
	}
	mirrors, err := s.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: preload cycle mirrors: %w", err)
	}

	nodeByID := make(map[int64]store.Node, len(nodes))
	nodeByName := make(map[string]store.Node, len(nodes))
	for _, n := range nodes {
		nodeByID[n.ID] = n
		nodeByName[n.Name] = n
	}

	gwByID := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		gwByID[gw.ID] = gw
	}

	mirrorsByNodeID := make(map[int64][]store.SubscriptionMirror, len(mirrors))
	for _, mir := range mirrors {
		mirrorsByNodeID[mir.NodeID] = append(mirrorsByNodeID[mir.NodeID], mir)
	}

	var clusterIPs []netip.Addr
	if len(gateways) > 0 && len(nodes) > 0 {
		if nodeConfigs, _, bErr := s.buildClusterNodeConfigs(nodes, false, 0); bErr == nil {
			clusterIPs = topology.CollectClusterIPs(nodeConfigs)
		}
	}

	s.preloadCycleGatewayDNS(ctx, chains, gwByID, clusterIPs)

	cycle := &collectCycleSnapshot{
		nodes:           nodes,
		nodeByID:        nodeByID,
		nodeByName:      nodeByName,
		chains:          chains,
		gateways:        gateways,
		gwByID:          gwByID,
		clusterIPs:      clusterIPs,
		mirrorsByNodeID: mirrorsByNodeID,
		hasMirrors:      true,
	}
	return context.WithValue(ctx, collectCycleContextKey{}, cycle), nil
}

func (s *ClusterSyncer) preloadCycleGatewayDNS(
	ctx context.Context,
	chains []store.Chain,
	gwByID map[int64]store.ExternalGateway,
	clusterIPs []netip.Addr,
) {
	if s == nil || s.box == nil || s.dnsCache == nil || len(chains) == 0 || len(gwByID) == 0 {
		return
	}
	hosts := s.collectGatewayDNSHostsForCycle(chains, gwByID, clusterIPs)
	for _, host := range hosts {
		if ctx.Err() != nil {
			return
		}
		if _, hit, _ := s.dnsCache.LookupFreshCached(host); hit {
			continue
		}
		// ResolveFresh caches both positive and negative outcomes so per-node transit
		// evaluation reuses the preloaded DNS entry instead of repeating lookups.
		_, _ = s.dnsCache.ResolveFresh(ctx, host)
	}
}

func (s *ClusterSyncer) collectGatewayDNSHostsForCycle(
	chains []store.Chain,
	gwByID map[int64]store.ExternalGateway,
	clusterIPs []netip.Addr,
) []string {
	gwIDs := collectEnabledChainGatewayIDs(chains)
	if len(gwIDs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(gwIDs))
	hosts := make([]string, 0, len(gwIDs))
	valOpts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
	for _, gwID := range gwIDs {
		host, ok := s.extractGatewayDNSHost(gwByID[gwID], valOpts)
		if !ok {
			continue
		}
		normHost := normalizeDNSCacheHost(host)
		if _, dup := seen[normHost]; dup {
			continue
		}
		seen[normHost] = struct{}{}
		hosts = append(hosts, host)
	}
	return hosts
}

func (s *ClusterSyncer) extractGatewayDNSHost(gw store.ExternalGateway, valOpts upstream.ValidateOptions) (string, bool) {
	if gw.ID <= 0 || gw.ConfigEnc == "" {
		return "", false
	}
	plainCfg, err := s.box.DecryptStringV2(gw.ConfigEnc, store.AADExternalGatewayConfig(gw.ID))
	if err != nil {
		return "", false
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return "", false
	}
	host := strings.TrimSpace(parsed.Summary.Host)
	if host == "" {
		return "", false
	}
	if _, parseErr := netip.ParseAddr(host); parseErr == nil {
		return "", false
	}
	return host, true
}

func collectEnabledChainGatewayIDs(chains []store.Chain) []int64 {
	seen := make(map[int64]struct{})
	var ids []int64
	add := func(id int64) {
		if id <= 0 {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, ch := range chains {
		if !ch.Enabled || ch.EgressMode == topology.ChainModeBlackhole {
			continue
		}
		if ch.GatewayID != nil {
			add(*ch.GatewayID)
		}
		for _, h := range ch.Hops {
			if h.IsGateway() {
				add(h.GatewayIDValue())
			}
		}
	}
	return ids
}

func collectCycleSnapshotFromContext(ctx context.Context) *collectCycleSnapshot {
	if ctx == nil {
		return nil
	}
	cycle, _ := ctx.Value(collectCycleContextKey{}).(*collectCycleSnapshot)
	return cycle
}

func (c *collectCycleSnapshot) findNode(target metrics.NodeTarget) (*store.Node, bool) {
	if c == nil {
		return nil, false
	}
	if target.ID > 0 {
		if n, ok := c.nodeByID[target.ID]; ok {
			cp := n
			return &cp, true
		}
		return nil, false
	}
	name := strings.TrimSpace(target.Name)
	if name == "" {
		return nil, false
	}
	if n, ok := c.nodeByName[name]; ok {
		cp := n
		return &cp, true
	}
	return nil, false
}

func filterEnabledChainsUsingNode(chains []store.Chain, nodeID int64) []store.Chain {
	if nodeID <= 0 || len(chains) == 0 {
		return nil
	}
	var out []store.Chain
	for _, ch := range chains {
		if !ch.Enabled {
			continue
		}
		for _, h := range ch.Hops {
			if h.IsNode() && h.NodeIDValue() == nodeID {
				out = append(out, ch)
				break
			}
		}
	}
	return out
}

func (s *ClusterSyncer) resolveCycleTransitNodes(ctx context.Context, cycle *collectCycleSnapshot) ([]store.Node, error) {
	if cycle != nil {
		return cycle.nodes, nil
	}
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list nodes for transit check: %w", err)
	}
	return allNodes, nil
}

func (s *ClusterSyncer) resolveCycleGatewayLookup(
	ctx context.Context,
	cycle *collectCycleSnapshot,
	allNodes []store.Node,
) (map[int64]store.ExternalGateway, []netip.Addr, error) {
	if cycle != nil {
		return cycle.gwByID, cycle.clusterIPs, nil
	}
	gateways, err := s.store.ListExternalGateways(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("sync: list external gateways for transit check: %w", err)
	}
	nodeConfigs, _, err := s.buildClusterNodeConfigs(allNodes, false, 0)
	if err != nil {
		return nil, nil, err
	}
	gwByID := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		gwByID[gw.ID] = gw
	}
	return gwByID, topology.CollectClusterIPs(nodeConfigs), nil
}
