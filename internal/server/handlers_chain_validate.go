package server

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/prorok210/waygate/internal/core"
	chainsvc "github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	issueSeverityError   = "error"
	issueSeverityWarning = "warning"
)

// ChainValidationIssueDTO describes one error or warning found during chain dry-run validation.
type ChainValidationIssueDTO struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Field    string `json:"field"`
	HopIndex *int   `json:"hop_index"`
}

// ValidateChainResponse is returned by POST /api/v1/chains/validate.
type ValidateChainResponse struct {
	Valid  bool                      `json:"valid"`
	Issues []ChainValidationIssueDTO `json:"issues"`
}

type validateChainHopInput struct {
	HopOrder                  *int    `json:"hop_order,omitempty"`
	Kind                      *string `json:"kind,omitempty"`
	NodeID                    *int64  `json:"node_id"`
	GatewayID                 *int64  `json:"gateway_id"`
	TransitFamily             *string `json:"transit_family,omitempty"`
	TransitInboundTag         *string `json:"transit_inbound_tag,omitempty"`
	FallbackTransitInboundTag *string `json:"fallback_transit_inbound_tag,omitempty"`
	TransitUUID               *string `json:"transit_uuid,omitempty"`
	PoolGroup                 *string `json:"pool_group,omitempty"`
	PoolStrategy              *string `json:"pool_strategy,omitempty"`
	TransitProtocol           *string `json:"transit_protocol,omitempty"`
}

type validateChainRequest struct {
	ChainID          *int64                   `json:"chain_id"`
	Name             *string                  `json:"name,omitempty"`
	Label            *string                  `json:"label,omitempty"`
	EntryPort        *int                     `json:"entry_port,omitempty"`
	EgressMode       *string                  `json:"egress_mode,omitempty"`
	GatewayID        *int64                   `json:"gateway_id"`
	Enabled          *bool                    `json:"enabled,omitempty"`
	ClientInboundTag *string                  `json:"client_inbound_tag,omitempty"`
	Hops             *[]validateChainHopInput `json:"hops,omitempty"`
}

func (s *Server) routeValidateChainTopology(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if requireJSONContentType(w, r) {
		return
	}
	var req validateChainRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	snap, err := s.store.LoadClusterSnapshot(r.Context())
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "failed to load cluster snapshot for chain validation", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to validate chain topology")
		return
	}
	issues := s.evaluateCandidateChainIssues(snap, &req)
	writeJSON(w, http.StatusOK, ValidateChainResponse{
		Valid:  !hasValidationErrors(issues),
		Issues: issues,
	})
}

func resolveValidationEgressMode(raw *string) (string, bool) {
	mode := topology.ChainModeDirect
	if raw != nil && strings.TrimSpace(*raw) != "" {
		mode = strings.ToLower(strings.TrimSpace(*raw))
	}
	ok := mode == topology.ChainModeDirect || mode == topology.ChainModeGateway || mode == topology.ChainModeBlackhole
	return mode, ok
}

func (s *Server) evaluateCandidateChainIssues(snap *store.ClusterSnapshot, req *validateChainRequest) []ChainValidationIssueDTO {
	issues := make([]ChainValidationIssueDTO, 0)
	enabled := req.Enabled == nil || *req.Enabled
	mode, ok := resolveValidationEgressMode(req.EgressMode)
	if !ok {
		return append(issues, newChainIssue(issueSeverityError, "invalid_egress_mode", "unsupported egress_mode", "egress_mode", nil))
	}
	if req.EntryPort != nil && (*req.EntryPort < 0 || *req.EntryPort > 65535) {
		issues = append(issues, newChainIssue(issueSeverityError, "invalid_entry_port", "entry_port must be between 0 and 65535", "entry_port", nil))
	}

	gwByID := indexStoreGateways(snap.Gateways)
	nodeByID := indexStoreNodes(snap.Nodes)
	issues = append(issues, validateCandidateEgressGateway(mode, req.GatewayID, gwByID)...)

	hops, hopIssues := parseCandidateHopsForValidation(req.Hops, enabled, mode, req.GatewayID, nodeByID, gwByID)
	issues = append(issues, hopIssues...)
	if hasValidationErrors(issues) || mode == topology.ChainModeBlackhole {
		return issues
	}

	cand := buildCandidateValidationChain(req, mode, enabled, hops)
	issues = append(issues, s.compileCandidateChainIssues(snap, cand, enabled)...)
	if mode == topology.ChainModeDirect && len(hops) == 1 {
		issues = append(issues, newChainIssue(issueSeverityWarning, "single_hop_direct", "single-hop direct egress has no relay or backup hop", "hops", nil))
	}
	return issues
}

func buildCandidateValidationChain(req *validateChainRequest, mode string, enabled bool, hops []store.ChainHop) store.Chain {
	cand := store.Chain{
		ID:               derefOptionalInt64(req.ChainID),
		Name:             strings.TrimSpace(derefOptionalString(req.Name)),
		Label:            strings.TrimSpace(derefOptionalString(req.Label)),
		EntryPort:        derefOptionalInt(req.EntryPort),
		EgressMode:       mode,
		GatewayID:        req.GatewayID,
		Enabled:          enabled,
		Hops:             hops,
		ClientInboundTag: strings.TrimSpace(derefOptionalString(req.ClientInboundTag)),
	}
	if cand.Name == "" {
		cand.Name = "validate-preview"
	}
	return cand
}

func (s *Server) compileCandidateChainIssues(snap *store.ClusterSnapshot, cand store.Chain, enabled bool) []ChainValidationIssueDTO {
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
		return []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "topology_compile_failed", err.Error(), "hops", nil)}
	}
	return nil
}

func validateCandidateEgressGateway(mode string, gwID *int64, gwByID map[int64]store.ExternalGateway) []ChainValidationIssueDTO {
	if mode == topology.ChainModeGateway {
		if gwID == nil || *gwID <= 0 {
			return []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "missing_gateway_id", "gateway_id is required when egress_mode is 'gateway'", "gateway_id", nil)}
		}
		if _, ok := gwByID[*gwID]; !ok {
			return []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "unknown_gateway", "external gateway not found", "gateway_id", nil)}
		}
		return nil
	}
	if gwID != nil {
		return []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "unexpected_gateway_id", "gateway_id is only allowed when egress_mode is 'gateway'", "gateway_id", nil)}
	}
	return nil
}

func parseCandidateHopsForValidation(
	rawHops *[]validateChainHopInput,
	enabled bool,
	mode string,
	egressGW *int64,
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
) ([]store.ChainHop, []ChainValidationIssueDTO) {
	if rawHops == nil || len(*rawHops) == 0 {
		return nil, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "empty_hops", "hops must contain at least 1 entry", "hops", nil)}
	}
	if len(*rawHops) > store.MaxChainHops {
		return nil, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "too_many_hops", fmt.Sprintf("hops must not exceed %d entries", store.MaxChainHops), "hops", nil)}
	}
	seenNodes := make(map[int64]bool)
	seenGWs := make(map[int64]bool)
	hops := make([]store.ChainHop, 0, len(*rawHops))
	issues := make([]ChainValidationIssueDTO, 0)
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
	rh validateChainHopInput,
	enabled bool,
	mode string,
	egressGW *int64,
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
	seenNodes map[int64]bool,
	seenGWs map[int64]bool,
) (store.ChainHop, []ChainValidationIssueDTO) {
	kind := ""
	if rh.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*rh.Kind))
	}
	if kind == "" {
		if rh.NodeID != nil && rh.GatewayID == nil {
			kind = store.ChainHopKindNode
		} else if rh.GatewayID != nil && rh.NodeID == nil {
			kind = store.ChainHopKindGateway
		}
	}
	if idx == 0 && kind != store.ChainHopKindNode {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "hop0_must_be_node", "hop 0 must be a managed node", "hops", &idx)}
	}
	if kind == store.ChainHopKindGateway {
		return validateCandidateGatewayHop(idx, rh, mode, egressGW, gwByID, seenGWs)
	}
	if kind == store.ChainHopKindNode {
		return validateCandidateNodeHop(idx, rh, enabled, nodeByID, seenNodes)
	}
	return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "invalid_hop_kind", "hop kind must be 'node' or 'gateway'", "hops", &idx)}
}

func validateCandidateGatewayHop(
	idx int,
	rh validateChainHopInput,
	mode string,
	egressGW *int64,
	gwByID map[int64]store.ExternalGateway,
	seenGWs map[int64]bool,
) (store.ChainHop, []ChainValidationIssueDTO) {
	if rh.GatewayID == nil || *rh.GatewayID <= 0 {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "missing_hop_gateway", "gateway hop requires gateway_id > 0", "gateway_id", &idx)}
	}
	gwID := *rh.GatewayID
	if seenGWs[gwID] || (mode == topology.ChainModeGateway && egressGW != nil && *egressGW == gwID) {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "duplicate_gateway", "duplicate gateway_id in chain", "gateway_id", &idx)}
	}
	seenGWs[gwID] = true
	if _, ok := gwByID[gwID]; !ok {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "unknown_hop_gateway", "gateway hop references unknown gateway", "gateway_id", &idx)}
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
	rh validateChainHopInput,
	enabled bool,
	nodeByID map[int64]store.Node,
	seenNodes map[int64]bool,
) (store.ChainHop, []ChainValidationIssueDTO) {
	if rh.NodeID == nil || *rh.NodeID <= 0 {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "missing_hop_node", "node hop requires node_id > 0", "node_id", &idx)}
	}
	nodeID := *rh.NodeID
	if seenNodes[nodeID] {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "duplicate_node", "duplicate node_id in chain hops", "node_id", &idx)}
	}
	seenNodes[nodeID] = true
	n, ok := nodeByID[nodeID]
	if !ok {
		return store.ChainHop{}, []ChainValidationIssueDTO{newChainIssue(issueSeverityError, "unknown_hop_node", "node hop references unknown node", "node_id", &idx)}
	}
	var issues []ChainValidationIssueDTO
	if !n.Enabled {
		if enabled {
			issues = append(issues, newChainIssue(issueSeverityError, "disabled_node", fmt.Sprintf("node %q is disabled", n.Name), "node_id", &idx))
		} else {
			issues = append(issues, newChainIssue(issueSeverityWarning, "disabled_node", fmt.Sprintf("node %q is currently disabled", n.Name), "node_id", &idx))
		}
	}
	tf := topology.TransitFamilyIPv4
	if rh.TransitFamily != nil && strings.TrimSpace(*rh.TransitFamily) != "" {
		tf = strings.ToLower(strings.TrimSpace(*rh.TransitFamily))
	}
	if idx == 0 && rh.TransitFamily != nil && strings.TrimSpace(*rh.TransitFamily) != "" {
		issues = append(issues, newChainIssue(issueSeverityError, "hop0_transit_family", "hop 0 must not set transit_family", "transit_family", &idx))
	}
	hop := store.ChainHop{
		HopOrder:                  idx,
		Kind:                      store.ChainHopKindNode,
		NodeID:                    &nodeID,
		TransitFamily:             tf,
		TransitInboundTag:         strings.TrimSpace(derefOptionalString(rh.TransitInboundTag)),
		FallbackTransitInboundTag: strings.TrimSpace(derefOptionalString(rh.FallbackTransitInboundTag)),
		TransitUUID:               strings.TrimSpace(derefOptionalString(rh.TransitUUID)),
	}
	if idx > 0 && hop.TransitUUID == "" {
		hop.TransitUUID = fmt.Sprintf("00000000-0000-4000-8000-%012d", idx)
	}
	if hasValidationErrors(issues) {
		return store.ChainHop{}, issues
	}
	return hop, issues
}

func newChainIssue(sev, code, msg, field string, hopIdx *int) ChainValidationIssueDTO {
	var idxCopy *int
	if hopIdx != nil {
		v := *hopIdx
		idxCopy = &v
	}
	return ChainValidationIssueDTO{
		Severity: sev,
		Code:     code,
		Message:  msg,
		Field:    field,
		HopIndex: idxCopy,
	}
}

func hasValidationErrors(issues []ChainValidationIssueDTO) bool {
	for _, iss := range issues {
		if iss.Severity == issueSeverityError {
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
