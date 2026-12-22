package sync

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

var _ metrics.CyclePreparer = (*ClusterSyncer)(nil)

type collectCycleContextKey struct{}

type collectCycleSnapshot struct {
	nodes      []store.Node
	nodeByID   map[int64]store.Node
	nodeByName map[string]store.Node
	chains     []store.Chain
	gateways   []store.ExternalGateway
	gwByID     map[int64]store.ExternalGateway
	clusterIPs []netip.Addr
}

// PrepareCycle preloads cluster nodes, chains, and external gateways once for an
// entire metrics.Collector.CollectOnce cycle and attaches the immutable read-only
// snapshot to the returned context so per-node FetchNodeSnapshot calls avoid O(N^2)
// repeated topology queries.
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

	var clusterIPs []netip.Addr
	if len(gateways) > 0 && len(nodes) > 0 {
		if nodeConfigs, _, bErr := s.buildClusterNodeConfigs(nodes, false, 0); bErr == nil {
			clusterIPs = topology.CollectClusterIPs(nodeConfigs)
		}
	}

	cycle := &collectCycleSnapshot{
		nodes:      nodes,
		nodeByID:   nodeByID,
		nodeByName: nodeByName,
		chains:     chains,
		gateways:   gateways,
		gwByID:     gwByID,
		clusterIPs: clusterIPs,
	}
	return context.WithValue(ctx, collectCycleContextKey{}, cycle), nil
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
