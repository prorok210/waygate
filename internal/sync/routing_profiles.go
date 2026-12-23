package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

func convertStoreRoutingProfiles(
	profiles []store.RoutingProfile,
	bindings []store.NodeRoutingProfile,
) ([]topology.RoutingProfileConfig, map[int64][]topology.NodeRoutingProfileBinding, error) {
	if len(profiles) == 0 && len(bindings) == 0 {
		return nil, nil, nil
	}
	outProfiles := make([]topology.RoutingProfileConfig, 0, len(profiles))
	for _, p := range profiles {
		var rules []topology.RoutingRuleConfig
		if p.RulesJSON != "" && p.RulesJSON != "[]" {
			if err := json.Unmarshal([]byte(p.RulesJSON), &rules); err != nil {
				return nil, nil, fmt.Errorf("routing profile %q rules_json: %w", p.Name, err)
			}
		}
		cfg := topology.RoutingProfileConfig{
			ID:          p.ID,
			Name:        p.Name,
			CoreType:    p.CoreType,
			Description: p.Description,
			Rules:       rules,
			Enabled:     p.Enabled,
		}
		if err := topology.ValidateRoutingProfile(&cfg); err != nil {
			return nil, nil, fmt.Errorf("routing profile %q: %w", p.Name, err)
		}
		outProfiles = append(outProfiles, cfg)
	}
	outBindings := make(map[int64][]topology.NodeRoutingProfileBinding)
	for _, b := range bindings {
		outBindings[b.NodeID] = append(outBindings[b.NodeID], topology.NodeRoutingProfileBinding{
			NodeID:    b.NodeID,
			ProfileID: b.ProfileID,
			Priority:  b.Priority,
		})
	}
	return outProfiles, outBindings, nil
}

func collectBoundRoutingProfileGatewayIDs(state topology.ClusterState) map[int64]struct{} {
	boundProfileIDs := make(map[int64]struct{})
	for _, bindings := range state.NodeRoutingProfiles {
		for _, b := range bindings {
			if b.ProfileID > 0 {
				boundProfileIDs[b.ProfileID] = struct{}{}
			}
		}
	}
	needed := make(map[int64]struct{})
	for _, p := range state.RoutingProfiles {
		if !p.Enabled || (p.CoreType != topology.RoutingCoreTypeXray && p.CoreType != topology.RoutingCoreTypeSingbox) {
			continue
		}
		if _, isBound := boundProfileIDs[p.ID]; !isBound {
			continue
		}
		for _, r := range p.Rules {
			if r.Action == topology.RoutingActionGateway && r.GatewayID > 0 {
				needed[r.GatewayID] = struct{}{}
			}
		}
	}
	return needed
}

func (s *ClusterSyncer) resolveRoutingProfileGateways(
	ctx context.Context,
	state topology.ClusterState,
	gateways []store.ExternalGateway,
	clusterIPs []netip.Addr,
	decryptSecrets bool,
	dnsMode dnsValidationMode,
) (map[int64]*upstream.NormalizedConfig, error) {
	if !decryptSecrets || len(state.RoutingProfiles) == 0 || len(state.NodeRoutingProfiles) == 0 {
		return nil, nil
	}
	needed := collectBoundRoutingProfileGatewayIDs(state)
	if len(needed) == 0 {
		return nil, nil
	}
	gwByID := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		gwByID[gw.ID] = gw
	}
	parsedByGW := make(map[int64]*upstream.ParsedUpstream)
	resolved := make(map[int64]*upstream.NormalizedConfig, len(needed))
	for gwID := range needed {
		tag := fmt.Sprintf("rp-gw-%d", gwID)
		cfg, err := s.resolveGatewaySpecByID(ctx, 0, gwID, tag, gwByID, parsedByGW, clusterIPs, dnsMode)
		if err != nil {
			return nil, err
		}
		resolved[gwID] = cfg
	}
	return resolved, nil
}
