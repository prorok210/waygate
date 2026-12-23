package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

type chainHopInput struct {
	HopOrder                  *int   `json:"hop_order"`
	Kind                      string `json:"kind"`
	NodeID                    *int64 `json:"node_id"`
	GatewayID                 *int64 `json:"gateway_id"`
	TransitFamily             string `json:"transit_family"`
	TransitInboundTag         string `json:"transit_inbound_tag"`
	FallbackTransitInboundTag string `json:"fallback_transit_inbound_tag"`
	TransitUUID               string `json:"transit_uuid"`
	PoolGroup                 string `json:"pool_group"`
	PoolStrategy              string `json:"pool_strategy"`
	TransitProtocol           string `json:"transit_protocol"`
}

type createChainRequest struct {
	Name             string          `json:"name"`
	Label            string          `json:"label"`
	EntryPort        int             `json:"entry_port"`
	ClientInboundTag string          `json:"client_inbound_tag"`
	EgressMode       string          `json:"egress_mode"`
	GatewayID        *int64          `json:"gateway_id"`
	Enabled          *bool           `json:"enabled"`
	Hops             []chainHopInput `json:"hops"`
}

type patchChainRequest struct {
	Name             *string         `json:"name"`
	Label            *string         `json:"label"`
	EntryPort        *int            `json:"entry_port"`
	ClientInboundTag *string         `json:"client_inbound_tag"`
	EgressMode       *string         `json:"egress_mode"`
	GatewayID        OptionalInt64   `json:"gateway_id"`
	Enabled          *bool           `json:"enabled"`
	Hops             []chainHopInput `json:"hops"`
}

type probeChainRequest struct {
	ProbeURL     string `json:"probe_url"`
	PayloadProbe bool   `json:"payload_probe"`
	PayloadBytes int    `json:"payload_bytes"`
	PayloadURL   string `json:"payload_url"`
}

func (s *Server) routeChains(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListChains(w, r)
	case http.MethodPost:
		s.handleCreateChain(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListChains(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var (
		chains []store.Chain
		err    error
	)
	if s.chains != nil {
		chains, err = s.chains.ListChains(ctx)
	} else {
		chains, err = s.store.ListChains(ctx)
	}
	if err != nil {
		s.writeChainError(w, r, err)
		return
	}
	nodeNames := s.nodeNameMap(ctx)
	gatewayNames := s.gatewayNameMap(ctx)
	items := make([]ChainDTO, 0, len(chains))
	for _, c := range chains {
		items = append(items, chainToDTO(c, nodeNames, gatewayNames))
	}
	writeList(w, items)
}

func (s *Server) handleCreateChain(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createChainRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	chain, err := buildChainFromCreateRequest(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if s.chains == nil {
		writeServiceUnavailable(w, "chain service is not configured")
		return
	}
	ctx := r.Context()
	created, err := s.chains.CreateChain(ctx, ac.Admin.Username, chain)
	if err != nil {
		s.writeChainError(w, r, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelPost()
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusCreated, chainToDTO(*created, s.nodeNameMap(postCtx), s.gatewayNameMap(postCtx)))
}

func (s *Server) routeChainByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid chain id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleGetChain(w, r, id)
	case http.MethodPatch:
		s.handlePatchChain(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteChain(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handleGetChain(w http.ResponseWriter, r *http.Request, id int64) {
	ctx := r.Context()
	var (
		c   *store.Chain
		err error
	)
	if s.chains != nil {
		c, err = s.chains.GetChain(ctx, id)
	} else {
		c, err = s.store.GetChainByID(ctx, id)
	}
	if err != nil {
		s.writeChainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, chainToDTO(*c, s.nodeNameMap(ctx), s.gatewayNameMap(ctx)))
}

func (s *Server) handlePatchChain(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchChainRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.chains == nil {
		writeServiceUnavailable(w, "chain service is not configured")
		return
	}
	ctx := r.Context()
	existing, err := s.chains.GetChain(ctx, id)
	if err != nil {
		s.writeChainError(w, r, err)
		return
	}
	prevHops := append([]store.ChainHop(nil), existing.Hops...)
	prevTag := strings.TrimSpace(existing.ClientInboundTag)
	if err := applyPatchChainRequest(existing, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Hops != nil && req.ClientInboundTag == nil && prevTag != "" {
		changed, err := s.terminatingNodeChanged(ctx, prevHops, existing.Hops)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		if changed {
			writeError(w, http.StatusBadRequest, "bad_request", "changing the terminating node requires explicitly setting or clearing client_inbound_tag")
			return
		}
	}
	updated, err := s.chains.UpdateChain(ctx, ac.Admin.Username, existing)
	if err != nil {
		s.writeChainError(w, r, err)
		return
	}
	postCtx, cancelPost := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelPost()
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, chainToDTO(*updated, s.nodeNameMap(postCtx), s.gatewayNameMap(postCtx)))
}

func (s *Server) handleDeleteChain(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if s.chains == nil {
		writeServiceUnavailable(w, "chain service is not configured")
		return
	}
	if err := s.chains.DeleteChain(r.Context(), ac.Admin.Username, id); err != nil {
		s.writeChainError(w, r, err)
		return
	}
	s.publishClusterPendingUpdated()
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeChainProbe(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid chain id")
		return
	}
	var req probeChainRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.chains == nil {
		writeServiceUnavailable(w, "chain probe service is not configured")
		return
	}
	opts, err := parseChainProbeOptions(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var res *ChainProbeResult
	if opts.PayloadProbe {
		pp, ok := s.chains.(ChainPayloadProber)
		if !ok {
			writeServiceUnavailable(w, "chain payload probe is not supported")
			return
		}
		res, err = pp.ProbeChainWithOptions(r.Context(), ac.Admin.Username, id, opts)
	} else {
		res, err = s.chains.ProbeChain(r.Context(), ac.Admin.Username, id, opts.ProbeURL)
	}
	if err != nil {
		writeChainProbeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func parseChainProbeOptions(req probeChainRequest) (ChainProbeOptions, error) {
	if req.PayloadBytes != 0 && (req.PayloadBytes < proto.MinTransitPayloadBytes || req.PayloadBytes > proto.MaxTransitPayloadBytes) {
		return ChainProbeOptions{}, fmt.Errorf("payload_bytes must be between %d and %d", proto.MinTransitPayloadBytes, proto.MaxTransitPayloadBytes)
	}
	payloadURL := strings.TrimSpace(req.PayloadURL)
	if err := validateChainPayloadURL(payloadURL); err != nil {
		return ChainProbeOptions{}, err
	}
	enabled := req.PayloadProbe || req.PayloadBytes > 0 || payloadURL != ""
	payloadBytes := req.PayloadBytes
	if enabled && payloadBytes == 0 {
		payloadBytes = proto.DefaultTransitPayloadBytes
	}
	return ChainProbeOptions{
		ProbeURL:     strings.TrimSpace(req.ProbeURL),
		PayloadProbe: enabled,
		PayloadBytes: payloadBytes,
		PayloadURL:   payloadURL,
	}, nil
}

func validateChainPayloadURL(payloadURL string) error {
	if payloadURL == "" {
		return nil
	}
	if hasControlChars(payloadURL) || len(payloadURL) > 2048 {
		return errors.New("invalid payload_url")
	}
	if strings.HasPrefix(payloadURL, "/") {
		if strings.HasPrefix(payloadURL, "//") || strings.ContainsAny(payloadURL, " \t\\") {
			return errors.New("invalid payload_url")
		}
		parsed, err := url.ParseRequestURI(payloadURL)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") {
			return errors.New("invalid payload_url")
		}
		return nil
	}
	parsed, err := url.Parse(payloadURL)
	if err != nil || parsed.Scheme != "https" || strings.TrimSpace(parsed.Host) == "" {
		return errors.New("payload_url must use https:// or a relative /path")
	}
	return nil
}

func buildChainFromCreateRequest(req createChainRequest) (*store.Chain, error) {
	name, err := validateSafeName(req.Name, 128, "name")
	if err != nil {
		return nil, err
	}
	label, err := validateChainLabel(req.Label)
	if err != nil {
		return nil, err
	}
	if req.EntryPort < 0 || req.EntryPort > 65535 {
		return nil, errors.New("entry_port must be between 0 and 65535")
	}
	inbTag, err := validateOptionalChainClientInboundTag(req.ClientInboundTag)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(req.EgressMode))
	if mode == "" {
		mode = topology.ChainModeDirect
	}
	if err := validateChainEgressInput(mode, req.GatewayID); err != nil {
		return nil, err
	}
	gatewayID := cloneInt64Ptr(req.GatewayID)
	hops, err := parseChainHopInputs(req.Hops, nil, mode, gatewayID)
	if err != nil {
		return nil, err
	}
	return &store.Chain{
		Name:             name,
		Label:            label,
		EntryPort:        req.EntryPort,
		ClientInboundTag: inbTag,
		EgressMode:       mode,
		GatewayID:        gatewayID,
		Enabled:          defaultBoolPtr(req.Enabled, true),
		Hops:             hops,
	}, nil
}

func applyPatchChainRequest(c *store.Chain, req patchChainRequest) error {
	if err := applyPatchChainMeta(c, req); err != nil {
		return err
	}
	if err := applyPatchChainEgress(c, req); err != nil {
		return err
	}
	if req.Hops != nil {
		hops, err := parseChainHopInputs(req.Hops, c.Hops, c.EgressMode, c.GatewayID)
		if err != nil {
			return err
		}
		c.Hops = hops
		return nil
	}
	if c.EgressMode == topology.ChainModeGateway && c.GatewayID != nil {
		for _, h := range c.Hops {
			if h.IsGateway() && h.GatewayID != nil && *h.GatewayID == *c.GatewayID {
				return errors.New("hop gateway_id duplicates chain gateway_id")
			}
		}
	}
	return nil
}

func applyPatchChainMeta(c *store.Chain, req patchChainRequest) error {
	if req.Name != nil {
		name, err := validateSafeName(*req.Name, 128, "name")
		if err != nil {
			return err
		}
		c.Name = name
	}
	if req.Label != nil {
		label, err := validateChainLabel(*req.Label)
		if err != nil {
			return err
		}
		c.Label = label
	}
	if req.EntryPort != nil {
		if *req.EntryPort < 0 || *req.EntryPort > 65535 {
			return errors.New("entry_port must be between 0 and 65535")
		}
		c.EntryPort = *req.EntryPort
	}
	if req.ClientInboundTag != nil {
		inbTag, err := validateOptionalChainClientInboundTag(*req.ClientInboundTag)
		if err != nil {
			return err
		}
		c.ClientInboundTag = inbTag
	}
	if req.Enabled != nil {
		c.Enabled = *req.Enabled
	}
	return nil
}

func validateOptionalChainClientInboundTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	return topology.ValidateClientInboundTag(trimmed)
}

func (s *Server) terminatingNodeChanged(ctx context.Context, prevHops, nextHops []store.ChainHop) (bool, error) {
	if s.store == nil {
		return false, nil
	}
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return false, err
	}
	byID := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	prevTerm := resolveChainTerminatingNodeID(prevHops, byID)
	nextTerm := resolveChainTerminatingNodeID(nextHops, byID)
	return prevTerm != nextTerm, nil
}

func resolveChainTerminatingNodeID(hops []store.ChainHop, nodeByID map[int64]store.Node) int64 {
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
		if nodeByID != nil {
			if n, ok := nodeByID[*h.NodeID]; ok && normalizeCoreTypeForDiff(n.CoreType) == core.CoreTypeHAProxy {
				continue
			}
		}
		return *h.NodeID
	}
	return 0
}

func applyPatchChainEgress(c *store.Chain, req patchChainRequest) error {
	if req.EgressMode != nil {
		c.EgressMode = strings.ToLower(strings.TrimSpace(*req.EgressMode))
		if c.EgressMode != topology.ChainModeGateway && !req.GatewayID.Set {
			c.GatewayID = nil
		}
	}
	if req.GatewayID.Set {
		c.GatewayID = cloneInt64Ptr(req.GatewayID.Value)
	}
	return validateChainEgressInput(c.EgressMode, c.GatewayID)
}

func validateChainLabel(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > 64 || hasControlChars(trimmed) || strings.ContainsAny(trimmed, "\r\n\t") {
		return "", errors.New("label must be <= 64 printable characters")
	}
	return trimmed, nil
}

func validateChainEgressInput(mode string, gatewayID *int64) error {
	switch mode {
	case topology.ChainModeDirect, topology.ChainModeBlackhole:
		if gatewayID != nil {
			return errors.New("gateway_id is only allowed when egress_mode is 'gateway'")
		}
		return nil
	case topology.ChainModeGateway:
		if gatewayID == nil || *gatewayID <= 0 {
			return errors.New("gateway_id > 0 is required when egress_mode is 'gateway'")
		}
		return nil
	default:
		return errors.New("egress_mode must be 'direct', 'gateway', or 'blackhole'")
	}
}

func parseChainHopInputs(
	raw []chainHopInput,
	existing []store.ChainHop,
	egressMode string,
	chainGatewayID *int64,
) ([]store.ChainHop, error) {
	if len(raw) < 1 || len(raw) > store.MaxChainHops {
		return nil, errors.New("hops must contain between 1 and 16 entries")
	}
	existingUUIDByEdge := make(map[int]string, len(existing))
	existingNodeByOrder := make(map[int]int64, len(existing))
	for _, eh := range existing {
		if eh.IsNode() && eh.NodeID != nil {
			existingUUIDByEdge[eh.HopOrder] = eh.TransitUUID
			existingNodeByOrder[eh.HopOrder] = *eh.NodeID
		}
	}

	seenNodes := make(map[int64]bool, len(raw))
	seenGateways := make(map[int64]bool, len(raw))
	out := make([]store.ChainHop, len(raw))
	for i, in := range raw {
		prevIsGateway := i > 0 && out[i-1].IsGateway()
		hop, err := parseSingleChainHop(
			i,
			in,
			prevIsGateway,
			egressMode,
			chainGatewayID,
			seenNodes,
			seenGateways,
			existingUUIDByEdge,
			existingNodeByOrder,
		)
		if err != nil {
			return nil, err
		}
		out[i] = hop
	}
	return out, nil
}

func parseSingleChainHop(
	idx int,
	in chainHopInput,
	prevIsGateway bool,
	egressMode string,
	chainGatewayID *int64,
	seenNodes map[int64]bool,
	seenGateways map[int64]bool,
	existingUUIDByEdge map[int]string,
	existingNodeByOrder map[int]int64,
) (store.ChainHop, error) {
	if in.HopOrder != nil && *in.HopOrder != idx {
		return store.ChainHop{}, errors.New("hops must have contiguous hop_order 0..N-1")
	}
	kind, err := inferAndValidateHopKind(idx, in)
	if err != nil {
		return store.ChainHop{}, err
	}
	if kind == store.ChainHopKindGateway {
		return parseGatewayHopInput(idx, in, egressMode, chainGatewayID, seenGateways)
	}
	return parseNodeHopInput(idx, in, prevIsGateway, seenNodes, existingUUIDByEdge, existingNodeByOrder)
}

func inferAndValidateHopKind(idx int, in chainHopInput) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		if in.GatewayID != nil && in.NodeID == nil {
			kind = store.ChainHopKindGateway
		} else {
			kind = store.ChainHopKindNode
		}
	}
	if kind != store.ChainHopKindNode && kind != store.ChainHopKindGateway {
		return "", errors.New("hop kind must be 'node' or 'gateway'")
	}
	if idx == 0 && kind != store.ChainHopKindNode {
		return "", errors.New("hop 0 must be a managed node")
	}
	return kind, nil
}

func parseGatewayHopInput(
	idx int,
	in chainHopInput,
	egressMode string,
	chainGatewayID *int64,
	seenGateways map[int64]bool,
) (store.ChainHop, error) {
	if in.NodeID != nil {
		return store.ChainHop{}, errors.New("gateway hop must not set node_id")
	}
	if in.GatewayID == nil || *in.GatewayID <= 0 {
		return store.ChainHop{}, errors.New("gateway hop gateway_id must be > 0")
	}
	gwID := *in.GatewayID
	if seenGateways[gwID] {
		return store.ChainHop{}, errors.New("chain hops must not contain duplicate gateway_id values")
	}
	if egressMode == topology.ChainModeGateway && chainGatewayID != nil && *chainGatewayID == gwID {
		return store.ChainHop{}, errors.New("hop gateway_id duplicates chain gateway_id")
	}
	seenGateways[gwID] = true

	tf := strings.ToLower(strings.TrimSpace(in.TransitFamily))
	if tf != "" && tf != topology.TransitFamilyAuto {
		return store.ChainHop{}, errors.New("gateway hop transit_family must be 'auto'")
	}
	if strings.TrimSpace(in.TransitUUID) != "" {
		return store.ChainHop{}, errors.New("gateway hop must not set transit_uuid")
	}
	if strings.TrimSpace(in.TransitInboundTag) != "" {
		return store.ChainHop{}, errors.New("gateway hop must not set transit_inbound_tag")
	}
	if strings.TrimSpace(in.FallbackTransitInboundTag) != "" {
		return store.ChainHop{}, errors.New("gateway hop must not set fallback_transit_inbound_tag")
	}
	if err := rejectGatewayHopPoolOrProtocol(in); err != nil {
		return store.ChainHop{}, err
	}
	return store.ChainHop{
		HopOrder:                  idx,
		Kind:                      store.ChainHopKindGateway,
		GatewayID:                 cloneInt64Ptr(in.GatewayID),
		TransitFamily:             topology.TransitFamilyAuto,
		TransitInboundTag:         "",
		FallbackTransitInboundTag: "",
		TransitUUID:               "",
	}, nil
}

func parseNodeHopInput(
	idx int,
	in chainHopInput,
	prevIsGateway bool,
	seenNodes map[int64]bool,
	existingUUIDByEdge map[int]string,
	existingNodeByOrder map[int]int64,
) (store.ChainHop, error) {
	if in.GatewayID != nil {
		return store.ChainHop{}, errors.New("node hop must not set gateway_id")
	}
	if in.NodeID == nil || *in.NodeID <= 0 {
		return store.ChainHop{}, errors.New("hop node_id must be > 0")
	}
	nodeID := *in.NodeID
	if seenNodes[nodeID] {
		return store.ChainHop{}, errors.New("chain hops must not contain duplicate node_id values")
	}
	seenNodes[nodeID] = true

	tf, err := parseChainHopTransitFamily(idx, in.TransitFamily)
	if err != nil {
		return store.ChainHop{}, err
	}
	if prevIsGateway && tf == topology.TransitFamilyWG0 {
		return store.ChainHop{}, errors.New("wg0 transit cannot immediately follow a gateway hop")
	}
	transitTag, err := parseChainHopTransitInboundTag(idx, tf, in.TransitInboundTag, "transit_inbound_tag")
	if err != nil {
		return store.ChainHop{}, err
	}
	fallbackTransitTag, err := parseChainHopTransitInboundTag(idx, tf, in.FallbackTransitInboundTag, "fallback_transit_inbound_tag")
	if err != nil {
		return store.ChainHop{}, err
	}
	if fallbackTransitTag != "" && fallbackTransitTag == transitTag {
		return store.ChainHop{}, errors.New("fallback_transit_inbound_tag must differ from transit_inbound_tag")
	}
	tuuid, err := parseChainHopTransitUUID(idx, nodeID, in.TransitUUID, existingUUIDByEdge, existingNodeByOrder)
	if err != nil {
		return store.ChainHop{}, err
	}
	poolGroup, poolStrategy, transitProto, err := parseNodeHopPoolAndProtocol(in)
	if err != nil {
		return store.ChainHop{}, err
	}
	return store.ChainHop{
		HopOrder:                  idx,
		Kind:                      store.ChainHopKindNode,
		NodeID:                    cloneInt64Ptr(in.NodeID),
		TransitFamily:             tf,
		TransitInboundTag:         transitTag,
		FallbackTransitInboundTag: fallbackTransitTag,
		TransitUUID:               tuuid,
		PoolGroup:                 poolGroup,
		PoolStrategy:              poolStrategy,
		TransitProtocol:           transitProto,
	}, nil
}

func rejectGatewayHopPoolOrProtocol(in chainHopInput) error {
	if strings.TrimSpace(in.PoolGroup) != "" || strings.TrimSpace(in.PoolStrategy) != "" {
		return errors.New("gateway hop must not set pool_group or pool_strategy")
	}
	if strings.TrimSpace(in.TransitProtocol) != "" {
		return errors.New("gateway hop must not set transit_protocol")
	}
	return nil
}

func parseNodeHopPoolAndProtocol(in chainHopInput) (poolGroup, poolStrategy, transitProto string, err error) {
	poolGroup, err = topology.NormalizePoolGroup(in.PoolGroup)
	if err != nil {
		return "", "", "", err
	}
	poolStrategy, err = topology.NormalizePoolStrategy(in.PoolStrategy)
	if err != nil {
		return "", "", "", err
	}
	transitProto, err = topology.NormalizeHopTransitProtocol(in.TransitProtocol)
	if err != nil {
		return "", "", "", err
	}
	return poolGroup, poolStrategy, transitProto, nil
}

func parseChainHopTransitInboundTag(idx int, tf, raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if idx == 0 {
		return "", fmt.Errorf("hop 0 must not set %s", field)
	}
	if tf == topology.TransitFamilyWG0 {
		return "", fmt.Errorf("%s must be empty when transit_family is 'wg0'", field)
	}
	return topology.ValidateTransitInboundTag(trimmed)
}

func parseChainHopTransitFamily(idx int, raw string) (string, error) {
	tf := strings.ToLower(strings.TrimSpace(raw))
	if idx == 0 {
		if tf != "" {
			return "", errors.New("hop 0 must not set transit_family: transit_family applies to the incoming transit edge and must be set on the target hop (hop_order >= 1)")
		}
		return "", nil
	}
	if tf == "" {
		return topology.TransitFamilyIPv4, nil
	}
	switch tf {
	case topology.TransitFamilyIPv4,
		topology.TransitFamilyIPv6,
		topology.TransitFamilyIPv6Prefer,
		topology.TransitFamilyIPv4Prefer,
		topology.TransitFamilyWG0:
		return tf, nil
	default:
		return "", errors.New("transit_family must be 'ipv4', 'ipv6', 'ipv6_prefer', 'ipv4_prefer', or 'wg0'")
	}
}

func parseChainHopTransitUUID(
	order int,
	nodeID int64,
	raw string,
	existingUUIDByEdge map[int]string,
	existingNodeByOrder map[int]int64,
) (string, error) {
	if order == 0 {
		return "", nil
	}
	tuuid := strings.TrimSpace(raw)
	if tuuid != "" && (hasControlChars(tuuid) || strings.ContainsAny(tuuid, " \t\r\n")) {
		return "", errors.New("invalid transit_uuid")
	}
	if tuuid == "" && existingNodeByOrder[order] == nodeID {
		return existingUUIDByEdge[order], nil
	}
	return tuuid, nil
}

func writeChainError(w http.ResponseWriter, err error) {
	(*Server)(nil).writeChainError(w, nil, err)
}

func (s *Server) writeChainError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "chain not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "chain with this name already exists")
	case errors.Is(err, ErrChainRevertFailed), errors.Is(err, ErrChainReconcileFailed):
		s.writeReconcileError(w, r, err)
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case isUpstreamValidationError(err):
		writeUpstreamError(w, err)
	default:
		if err != nil {
			ctx := context.Background()
			if r != nil {
				ctx = r.Context()
			}
			s.effectiveLogger().ErrorContext(ctx, "chain operation failed",
				slog.String("error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes)),
			)
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "chain operation failed")
	}
}

func writeChainProbeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, upstream.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "chain not found")
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case isUpstreamValidationError(err):
		writeUpstreamError(w, err)
	default:
		writeError(w, http.StatusBadGateway, "bad_gateway", "chain probe failed")
	}
}
