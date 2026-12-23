package core

import (
	"fmt"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/topology"
)

// HAProxyEdge aliases topology.HAProxyEdge so core drivers and callers share one L4 edge type.
type HAProxyEdge = topology.HAProxyEdge

// TopologicalNodeOrder returns nodes in reverse topological order (downstream before upstream),
// spanning both L4 passthrough (haproxy) and proxy hops as well as intermediate gateways.
func TopologicalNodeOrder(nodes []topology.NodeConfig, chains []topology.ChainConfig) []topology.NodeConfig {
	return topology.TopologicalNodeOrder(nodes, chains)
}

// CompileOptions configures optional extensions for CompileClusterWithOptions.
type CompileOptions struct {
	RequireGateways bool
}

// CompileCluster validates cluster nodes through the registered CoreDrivers and compiles
// the cluster topology via the single topology compiler (topology.CompileClusterWithOptions).
func CompileCluster(reg *Registry, state topology.ClusterState, requireGateways bool) (*topology.CompiledCluster, error) {
	return CompileClusterWithOptions(reg, state, CompileOptions{
		RequireGateways: requireGateways,
	})
}

// CompileClusterWithOptions validates cluster nodes through the registered CoreDrivers
// and compiles the cluster topology with explicit CompileOptions.
func CompileClusterWithOptions(reg *Registry, state topology.ClusterState, opts CompileOptions) (*topology.CompiledCluster, error) {
	if reg == nil {
		return nil, fmt.Errorf("%w: driver registry is required", ErrUnknownCoreType)
	}

	nodesByID, driversByNodeID, err := validateRegisteredNodes(reg, state.Nodes)
	if err != nil {
		return nil, err
	}

	resolveCaps := func(coreType string) (topology.CoreCapabilities, bool) {
		if coreType == CoreTypeNone {
			return topology.CoreCapabilities{}, false
		}
		drv, err := reg.Resolve(coreType)
		if err != nil {
			return topology.CoreCapabilities{}, false
		}
		caps := drv.Spec().Capabilities
		return topology.CoreCapabilities{
			SupportsClientTermination: caps.SupportsClientTermination,
			SupportsL4Passthrough:     caps.SupportsL4Passthrough,
		}, true
	}

	compiled, err := topology.CompileClusterWithOptions(state, topology.CompileOptions{
		RequireGatewayConfig: opts.RequireGateways,
		ResolveCapabilities:  resolveCaps,
		ResolveNodeParser:    reg.NodeParserResolver(),
	})
	if err != nil {
		return nil, err
	}

	if err := validateDriverL4Edges(nodesByID, driversByNodeID, compiled.HAProxyEdgesByNodeID); err != nil {
		return nil, err
	}

	return &compiled, nil
}

func validateRegisteredNodes(reg *Registry, nodes []topology.NodeConfig) (map[int64]NodeContext, map[int64]CoreDriver, error) {
	nodesByID := make(map[int64]NodeContext, len(nodes))
	driversByID := make(map[int64]CoreDriver, len(nodes))
	for _, raw := range nodes {
		if raw.ID <= 0 {
			return nil, nil, fmt.Errorf("core: node %q has invalid id %d", raw.Name, raw.ID)
		}
		if _, dup := nodesByID[raw.ID]; dup {
			return nil, nil, fmt.Errorf("core: duplicate node id %d", raw.ID)
		}
		nc := NodeContextFromNode(raw)
		if nc.EffectiveCoreType() == CoreTypeNone {
			nodesByID[raw.ID] = nc
			continue
		}
		drv, err := reg.Resolve(nc.EffectiveCoreType())
		if err != nil {
			return nil, nil, fmt.Errorf("core: node %q: %w", raw.Name, err)
		}
		if raw.Enabled {
			valCtx := nc
			if (valCtx.EffectiveConfigMode() == ConfigModeRaw || valCtx.EffectiveConfigMode() == ConfigModeTemplate) &&
				strings.TrimSpace(valCtx.EffectiveConfigTemplate()) == "" {
				// Template/raw payload was intentionally left undecrypted for graph-only compilation
				// or single-node secret isolation; validate structural node metadata while keeping
				// nc.ConfigMode intact for raw-mode graph and L4 edge semantics.
				valCtx.ConfigMode = ConfigModeManaged
				valCtx.Node.ConfigMode = ConfigModeManaged
			}
			if err := drv.ValidateNode(valCtx); err != nil {
				return nil, nil, err
			}
		}
		nodesByID[raw.ID] = nc
		driversByID[raw.ID] = drv
	}
	return nodesByID, driversByID, nil
}

func validateDriverL4Edges(
	nodesByID map[int64]NodeContext,
	driversByNodeID map[int64]CoreDriver,
	edgesByNode map[int64][]HAProxyEdge,
) error {
	nodeIDs := make([]int64, 0, len(edgesByNode))
	for id := range edgesByNode {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })

	for _, nodeID := range nodeIDs {
		nc := nodesByID[nodeID]
		if nc.EffectiveConfigMode() == ConfigModeRaw {
			continue
		}
		if validator, ok := driversByNodeID[nodeID].(L4EdgeValidator); ok {
			if err := validator.ValidateL4Edges(nc, edgesByNode[nodeID]); err != nil {
				return err
			}
		}
	}
	return nil
}
