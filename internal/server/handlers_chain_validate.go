package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/server/gen"
	chainsvc "github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func (s *Server) validateChainTopologyStrict(ctx context.Context, body *gen.ValidateChainRequest) (gen.ValidateChainTopologyResponseObject, error) {
	if body == nil {
		return gen.ValidateChainTopology400JSONResponse{BadRequestJSONResponse: badReqErr("request body is required")}, nil
	}
	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	issues := s.evaluateCandidateChainIssues(snap, body)
	return gen.ValidateChainTopology200JSONResponse{
		Valid:  !hasValidationErrors(issues),
		Issues: issues,
	}, nil
}

func resolveValidationEgressMode(raw *gen.ValidateChainRequestEgressMode) (string, bool) {
	mode := topology.ChainModeDirect
	if raw != nil && strings.TrimSpace(string(*raw)) != "" {
		mode = strings.ToLower(strings.TrimSpace(string(*raw)))
	}
	ok := mode == topology.ChainModeDirect || mode == topology.ChainModeGateway || mode == topology.ChainModeBlackhole
	return mode, ok
}

func (s *Server) evaluateCandidateChainIssues(snap *store.ClusterSnapshot, req *gen.ValidateChainRequest) []gen.ChainValidationIssueDTO {
	issues := make([]gen.ChainValidationIssueDTO, 0)
	enabled := req.Enabled == nil || *req.Enabled
	mode, ok := resolveValidationEgressMode(req.EgressMode)
	if !ok {
		return append(issues, newChainIssue(gen.Error, "invalid_egress_mode", "unsupported egress_mode", "egress_mode", nil))
	}
	if req.EntryPort != nil && (*req.EntryPort < 0 || *req.EntryPort > 65535) {
		issues = append(issues, newChainIssue(gen.Error, "invalid_entry_port", "entry_port must be between 0 and 65535", "entry_port", nil))
	}

	gwByID := indexStoreGateways(snap.Gateways)
	nodeByID := indexStoreNodes(snap.Nodes)
	issues = append(issues, validateCandidateEgressGateway(mode, req.GatewayId, gwByID)...)

	hops, hopIssues := parseCandidateHopsForValidation(req.Hops, enabled, mode, req.GatewayId, nodeByID, gwByID)
	issues = append(issues, hopIssues...)
	if hasValidationErrors(issues) || mode == topology.ChainModeBlackhole {
		return issues
	}

	cand := buildCandidateValidationChain(req, mode, enabled, hops)
	issues = append(issues, s.compileCandidateChainIssues(snap, cand, enabled)...)
	if mode == topology.ChainModeDirect && len(hops) == 1 {
		issues = append(issues, newChainIssue(gen.Warning, "single_hop_direct", "single-hop direct egress has no relay or backup hop", "hops", nil))
	}
	return issues
}

func buildCandidateValidationChain(req *gen.ValidateChainRequest, mode string, enabled bool, hops []store.ChainHop) store.Chain {
	cand := store.Chain{
		ID:               derefOptionalInt64(req.ChainId),
		Name:             strings.TrimSpace(derefOptionalString(req.Name)),
		Label:            strings.TrimSpace(derefOptionalString(req.Label)),
		EntryPort:        derefOptionalInt(req.EntryPort),
		EgressMode:       mode,
		GatewayID:        req.GatewayId,
		Enabled:          enabled,
		Hops:             hops,
		ClientInboundTag: strings.TrimSpace(derefOptionalString(req.ClientInboundTag)),
	}
	if cand.Name == "" {
		cand.Name = "validate-preview"
	}
	return cand
}

func (s *Server) compileCandidateChainIssues(snap *store.ClusterSnapshot, cand store.Chain, enabled bool) []gen.ChainValidationIssueDTO {
	reg := s.effectiveCoreRegistry()
	nodeConfigs := chainsvc.BuildValidationNodeConfigs(snap.Nodes, enabled)
	candID := nextPreviewChainID(cand.ID, snap.Chains)
	chainConfigs := chainsvc.BuildValidationChainConfigs(snap.Chains, cand, candID)
	if !enabled {
		cand.ID = candID
		cand.Enabled = true
		chainConfigs = chainsvc.BuildValidationChainConfigs(nil, cand, candID)
	}
	if _, err := core.CompileClusterWithOptions(reg, topology.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}, core.CompileOptions{}); err != nil {
		return []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "topology_compile_failed", err.Error(), "hops", nil)}
	}
	return nil
}

func validateCandidateEgressGateway(mode string, gwID *int64, gwByID map[int64]store.ExternalGateway) []gen.ChainValidationIssueDTO {
	if mode == topology.ChainModeGateway {
		if gwID == nil || *gwID <= 0 {
			return []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "missing_gateway_id", "gateway_id is required when egress_mode is 'gateway'", "gateway_id", nil)}
		}
		if _, ok := gwByID[*gwID]; !ok {
			return []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "unknown_gateway", "external gateway not found", "gateway_id", nil)}
		}
		return nil
	}
	if gwID != nil {
		return []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "unexpected_gateway_id", "gateway_id is only allowed when egress_mode is 'gateway'", "gateway_id", nil)}
	}
	return nil
}

func parseCandidateHopsForValidation(
	rawHops *[]gen.ChainHopInput,
	enabled bool,
	mode string,
	egressGW *int64,
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
) ([]store.ChainHop, []gen.ChainValidationIssueDTO) {
	if rawHops == nil || len(*rawHops) == 0 {
		return nil, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "empty_hops", "hops must contain at least 1 entry", "hops", nil)}
	}
	if len(*rawHops) > store.MaxChainHops {
		return nil, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "too_many_hops", fmt.Sprintf("hops must not exceed %d entries", store.MaxChainHops), "hops", nil)}
	}
	seenNodes := make(map[int64]bool)
	seenGWs := make(map[int64]bool)
	hops := make([]store.ChainHop, 0, len(*rawHops))
	issues := make([]gen.ChainValidationIssueDTO, 0)
	for i, rh := range *rawHops {
		idx := i
		hop, hIssues := validateOneCandidateHop(i, rh, enabled, mode, egressGW, nodeByID, gwByID, seenNodes, seenGWs)
		issues = append(issues, hIssues...)
		if len(hIssues) == 0 {
			hop.HopOrder = idx
			hops = append(hops, hop)
		}
	}
	return hops, issues
}

func validateOneCandidateHop(
	idx int,
	rh gen.ChainHopInput,
	enabled bool,
	mode string,
	egressGW *int64,
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
	seenNodes map[int64]bool,
	seenGWs map[int64]bool,
) (store.ChainHop, []gen.ChainValidationIssueDTO) {
	kind := ""
	if rh.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(string(*rh.Kind)))
	}
	if kind == "" {
		if rh.NodeId != nil && rh.GatewayId == nil {
			kind = store.ChainHopKindNode
		} else if rh.GatewayId != nil && rh.NodeId == nil {
			kind = store.ChainHopKindGateway
		}
	}
	if idx == 0 && kind != store.ChainHopKindNode {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "hop0_must_be_node", "hop 0 must be a managed node", "hops", &idx)}
	}
	if kind == store.ChainHopKindGateway {
		return validateCandidateGatewayHop(idx, rh, mode, egressGW, gwByID, seenGWs)
	}
	if kind == store.ChainHopKindNode {
		return validateCandidateNodeHop(idx, rh, enabled, nodeByID, seenNodes)
	}
	return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "invalid_hop_kind", "hop kind must be 'node' or 'gateway'", "hops", &idx)}
}

func validateCandidateGatewayHop(
	idx int,
	rh gen.ChainHopInput,
	mode string,
	egressGW *int64,
	gwByID map[int64]store.ExternalGateway,
	seenGWs map[int64]bool,
) (store.ChainHop, []gen.ChainValidationIssueDTO) {
	if rh.GatewayId == nil || *rh.GatewayId <= 0 {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "missing_hop_gateway", "gateway hop requires gateway_id > 0", "gateway_id", &idx)}
	}
	gwID := *rh.GatewayId
	if seenGWs[gwID] || (mode == topology.ChainModeGateway && egressGW != nil && *egressGW == gwID) {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "duplicate_gateway", "duplicate gateway_id in chain", "gateway_id", &idx)}
	}
	seenGWs[gwID] = true
	if _, ok := gwByID[gwID]; !ok {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "unknown_hop_gateway", "gateway hop references unknown gateway", "gateway_id", &idx)}
	}
	return store.ChainHop{
		HopOrder:      idx,
		Kind:          store.ChainHopKindGateway,
		GatewayID:     &gwID,
		TransitFamily: topology.TransitFamilyAuto,
	}, nil
}

func validateCandidateNodeHop(
	idx int,
	rh gen.ChainHopInput,
	enabled bool,
	nodeByID map[int64]store.Node,
	seenNodes map[int64]bool,
) (store.ChainHop, []gen.ChainValidationIssueDTO) {
	if rh.NodeId == nil || *rh.NodeId <= 0 {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "missing_hop_node", "node hop requires node_id > 0", "node_id", &idx)}
	}
	nodeID := *rh.NodeId
	if seenNodes[nodeID] {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "duplicate_node", "duplicate node_id in chain hops", "node_id", &idx)}
	}
	seenNodes[nodeID] = true
	n, ok := nodeByID[nodeID]
	if !ok {
		return store.ChainHop{}, []gen.ChainValidationIssueDTO{newChainIssue(gen.Error, "unknown_hop_node", "node hop references unknown node", "node_id", &idx)}
	}
	var issues []gen.ChainValidationIssueDTO
	if !n.Enabled {
		if enabled {
			issues = append(issues, newChainIssue(gen.Error, "disabled_node", fmt.Sprintf("node %q is disabled", n.Name), "node_id", &idx))
		} else {
			issues = append(issues, newChainIssue(gen.Warning, "disabled_node", fmt.Sprintf("node %q is currently disabled", n.Name), "node_id", &idx))
		}
	}
	tf := topology.TransitFamilyIPv4
	if rh.TransitFamily != nil && strings.TrimSpace(string(*rh.TransitFamily)) != "" {
		tf = strings.ToLower(strings.TrimSpace(string(*rh.TransitFamily)))
	}
	if idx == 0 && rh.TransitFamily != nil && strings.TrimSpace(string(*rh.TransitFamily)) != "" {
		issues = append(issues, newChainIssue(gen.Error, "hop0_transit_family", "hop 0 must not set transit_family", "transit_family", &idx))
	}
	hop := store.ChainHop{
		HopOrder:                  idx,
		Kind:                      store.ChainHopKindNode,
		NodeID:                    &nodeID,
		TransitFamily:             tf,
		TransitInboundTag:         strings.TrimSpace(derefOptionalString(rh.TransitInboundTag)),
		FallbackTransitInboundTag: strings.TrimSpace(derefOptionalString(rh.FallbackTransitInboundTag)),
		TransitUUID:               strings.TrimSpace(derefOptionalString(rh.TransitUuid)),
	}
	if idx > 0 && hop.TransitUUID == "" {
		hop.TransitUUID = fmt.Sprintf("00000000-0000-4000-8000-%012d", idx)
	}
	if hasValidationErrors(issues) {
		return store.ChainHop{}, issues
	}
	return hop, issues
}

func newChainIssue(sev gen.ValidationIssueSeverity, code, msg, field string, hopIdx *int) gen.ChainValidationIssueDTO {
	var idxCopy *int
	if hopIdx != nil {
		v := *hopIdx
		idxCopy = &v
	}
	return gen.ChainValidationIssueDTO{
		Severity: sev,
		Code:     code,
		Message:  msg,
		Field:    field,
		HopIndex: idxCopy,
	}
}

func hasValidationErrors(issues []gen.ChainValidationIssueDTO) bool {
	for _, iss := range issues {
		if iss.Severity == gen.Error {
			return true
		}
	}
	return false
}

func indexStoreNodes(nodes []store.Node) map[int64]store.Node {
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func indexStoreGateways(gws []store.ExternalGateway) map[int64]store.ExternalGateway {
	out := make(map[int64]store.ExternalGateway, len(gws))
	for _, gw := range gws {
		out[gw.ID] = gw
	}
	return out
}

func nextPreviewChainID(id int64, allChains []store.Chain) int64 {
	if id > 0 {
		return id
	}
	var maxID int64
	for _, c := range allChains {
		if c.ID > maxID {
			maxID = c.ID
		}
	}
	return maxID + 1
}

func derefOptionalInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefOptionalInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func derefOptionalString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
