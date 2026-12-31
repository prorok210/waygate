package chains

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

type resolvedProbeHop struct {
	hop          store.ChainHop
	node         store.Node
	gw           store.ExternalGateway
	parsed       *upstream.ParsedUpstream
	outboundJSON json.RawMessage
}

type chainProbeUpstreamContext struct {
	validURL         string
	egressGW         *store.ExternalGateway
	egressGWOutbound json.RawMessage
}

func (c *Service) ProbeChain(ctx context.Context, actor string, id int64, probeURL string) (*ChainProbeResult, error) {
	return c.ProbeChainWithOptions(ctx, actor, id, ChainProbeOptions{ProbeURL: probeURL})
}

func (c *Service) ProbeChainWithOptions(ctx context.Context, actor string, id int64, opts ChainProbeOptions) (*ChainProbeResult, error) {
	if c.Syncer == nil {
		return nil, errors.New("chain probe syncer is not configured")
	}
	ch, err := c.Store.GetChainByID(ctx, id)
	if err != nil {
		return nil, err
	}

	resolved, needsUpstream, err := c.loadResolvedProbeHops(ctx, ch)
	if err != nil {
		return nil, err
	}

	payloadOpts, err := c.resolveChainPayloadProbeOptions(ctx, opts)
	if err != nil {
		return nil, err
	}

	var upCtx chainProbeUpstreamContext
	if needsUpstream {
		upCtx, err = c.prepareChainProbeUpstream(ctx, ch, resolved, opts.ProbeURL)
		if err != nil {
			return nil, err
		}
	}

	res := &ChainProbeResult{
		ChainID:      ch.ID,
		OK:           true,
		PayloadProbe: payloadOpts.enabled,
		PayloadBytes: payloadOpts.payloadBytes,
		Hops:         make([]ChainHopProbeResult, 0, max(0, len(resolved)-1)),
	}

	anchorNode, pendingGWs, gwSegmentFailed := c.probeStepwiseTransitions(ctx, ch.EntryPort, ch.ClientInboundTag, resolved, upCtx.validURL, payloadOpts, res)
	if ch.EgressMode == topology.ChainModeGateway && upCtx.egressGW != nil {
		c.probeChainEgressGateway(ctx, anchorNode, upCtx.egressGW, upCtx.egressGWOutbound, pendingGWs, gwSegmentFailed, upCtx.validURL, res)
	}

	switch {
	case !res.OK:
		res.Status = "failed"
		res.Degraded = false
	case res.Degraded:
		res.Status = "degraded"
	default:
		res.Status = "ok"
	}

	probedAt := c.currentTime()
	res.ProbedAt = &probedAt
	totalRTT := computeChainProbeTotalRTT(res)
	probeErr := summarizeChainProbeError(res)
	persistCtx, cancelPersist := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelPersist()
	if uErr := c.Store.UpdateChainProbe(persistCtx, ch.ID, res.OK, res.Status, totalRTT, probeErr, probedAt); uErr != nil {
		return res, fmt.Errorf("persist chain probe result: %w", uErr)
	}

	c.recordAudit(ctx, actor, "chain.probe", id, map[string]any{
		"ok":            res.OK,
		"status":        res.Status,
		"degraded":      res.Degraded,
		"payload_probe": payloadOpts.enabled,
		"payload_bytes": payloadOpts.payloadBytes,
		"egress_mode":   ch.EgressMode,
		"hop_count":     len(resolved),
	})
	return res, nil
}

func computeChainProbeTotalRTT(res *ChainProbeResult) int64 {
	if res == nil || !res.OK {
		return 0
	}
	if res.GatewayProbe != nil && res.GatewayProbe.RTTMs > 0 {
		return res.GatewayProbe.RTTMs
	}
	var total int64
	for _, h := range res.Hops {
		if h.RTTMs > 0 {
			total += h.RTTMs
		}
	}
	return total
}

func summarizeChainProbeError(res *ChainProbeResult) string {
	if res == nil {
		return ""
	}
	const maxDiagRunes = 512
	if !res.OK {
		return redact.MaskDiagnostic(resolveChainProbeFailureText(res), maxDiagRunes)
	}
	if res.Degraded {
		return redact.MaskDiagnostic(resolveChainProbeDegradedText(res), maxDiagRunes)
	}
	return ""
}

func resolveChainProbeFailureText(res *ChainProbeResult) string {
	for _, h := range res.Hops {
		if h.OK || h.Skipped {
			continue
		}
		msg := strings.TrimSpace(h.Error)
		if msg == "" {
			msg = strings.TrimSpace(res.Error)
		}
		if msg == "" {
			return fmt.Sprintf("hop %d failed", h.HopOrder)
		}
		return fmt.Sprintf("hop %d: %s", h.HopOrder, msg)
	}
	if res.GatewayProbe != nil && !res.GatewayProbe.OK {
		if msg := strings.TrimSpace(res.GatewayProbe.Error); msg != "" {
			return msg
		}
	}
	return strings.TrimSpace(res.Error)
}

func resolveChainProbeDegradedText(res *ChainProbeResult) string {
	for _, h := range res.Hops {
		if h.OK && (h.Degraded || h.Status == "degraded") {
			if msg := strings.TrimSpace(h.Error); msg != "" {
				return msg
			}
		}
	}
	return strings.TrimSpace(res.Error)
}

type chainPayloadProbeConfig struct {
	enabled      bool
	payloadBytes int
	payloadURL   string
}

func (c *Service) resolveChainPayloadProbeOptions(ctx context.Context, opts ChainProbeOptions) (chainPayloadProbeConfig, error) {
	rawURL := strings.TrimSpace(opts.PayloadURL)
	enabled := opts.PayloadProbe || opts.PayloadBytes > 0 || rawURL != ""
	if !enabled {
		return chainPayloadProbeConfig{}, nil
	}
	payloadBytes := opts.PayloadBytes
	if payloadBytes == 0 {
		if c.DefaultTransitPayloadBytes >= proto.MinTransitPayloadBytes && c.DefaultTransitPayloadBytes <= proto.MaxTransitPayloadBytes {
			payloadBytes = c.DefaultTransitPayloadBytes
		} else {
			payloadBytes = proto.DefaultTransitPayloadBytes
		}
	}
	if payloadBytes < proto.MinTransitPayloadBytes || payloadBytes > proto.MaxTransitPayloadBytes {
		return chainPayloadProbeConfig{}, fmt.Errorf("%w: payload_bytes must be between %d and %d", store.ErrInvalidInput, proto.MinTransitPayloadBytes, proto.MaxTransitPayloadBytes)
	}
	if rawURL == "" {
		rawURL = strings.TrimSpace(c.DefaultTransitPayloadURL)
	}
	if rawURL != "" {
		validated, err := c.validateChainPayloadProbeURL(ctx, rawURL)
		if err != nil {
			return chainPayloadProbeConfig{}, err
		}
		rawURL = validated
	}
	return chainPayloadProbeConfig{
		enabled:      true,
		payloadBytes: payloadBytes,
		payloadURL:   rawURL,
	}, nil
}

func (c *Service) validateChainPayloadProbeURL(ctx context.Context, rawURL string) (string, error) {
	if strings.HasPrefix(rawURL, "/") {
		if len(rawURL) > 2048 || strings.HasPrefix(rawURL, "//") || strings.ContainsAny(rawURL, " \t\r\n\\") {
			return "", fmt.Errorf("%w: invalid relative payload_url", store.ErrInvalidInput)
		}
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || parsed.Scheme != "" || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") {
			return "", fmt.Errorf("%w: invalid relative payload_url", store.ErrInvalidInput)
		}
		return rawURL, nil
	}
	valOpts, err := buildGatewayValidateOpts(ctx, c.Store, c.ResolveIPs)
	if err != nil {
		return "", err
	}
	validURL, err := upstream.ValidateProbeURL(rawURL, valOpts)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(validURL)
	if err != nil || parsed.Scheme != "https" {
		return "", fmt.Errorf("%w: payload_url must use https:// or a relative /path", store.ErrInvalidInput)
	}
	return validURL, nil
}

func (c *Service) prepareChainProbeUpstream(
	ctx context.Context,
	ch *store.Chain,
	resolved []resolvedProbeHop,
	probeURL string,
) (chainProbeUpstreamContext, error) {
	if c.Cipher == nil {
		return chainProbeUpstreamContext{}, fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	valOpts, err := buildGatewayValidateOpts(ctx, c.Store, c.ResolveIPs)
	if err != nil {
		return chainProbeUpstreamContext{}, err
	}
	validURL, err := upstream.ValidateProbeURL(effectiveProbeURL(probeURL, c.DefaultProbeURL), valOpts)
	if err != nil {
		return chainProbeUpstreamContext{}, err
	}
	for i := range resolved {
		if !resolved[i].hop.IsGateway() {
			continue
		}
		tag := fmt.Sprintf("gw-c%d-h%d", ch.ID, resolved[i].hop.HopOrder)
		parsed, outboundJSON, dErr := decryptAndBuildGatewayOutbound(c.Cipher, resolved[i].gw, tag, valOpts)
		if dErr != nil {
			return chainProbeUpstreamContext{}, dErr
		}
		resolved[i].parsed = parsed
		resolved[i].outboundJSON = outboundJSON
	}
	upCtx := chainProbeUpstreamContext{validURL: validURL}
	if ch.EgressMode == topology.ChainModeGateway {
		if ch.GatewayID == nil || *ch.GatewayID <= 0 {
			return chainProbeUpstreamContext{}, fmt.Errorf("%w: gateway_id > 0 is required for gateway chain probe", store.ErrInvalidInput)
		}
		gw, gErr := c.Store.GetExternalGatewayByID(ctx, *ch.GatewayID)
		if gErr != nil {
			if errors.Is(gErr, store.ErrNotFound) {
				return chainProbeUpstreamContext{}, fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *ch.GatewayID)
			}
			return chainProbeUpstreamContext{}, gErr
		}
		_, outboundJSON, dErr := decryptAndBuildGatewayOutbound(c.Cipher, *gw, fmt.Sprintf("egress-c%d", ch.ID), valOpts)
		if dErr != nil {
			return chainProbeUpstreamContext{}, dErr
		}
		upCtx.egressGW = gw
		upCtx.egressGWOutbound = outboundJSON
	}
	return upCtx, nil
}

func (c *Service) loadResolvedProbeHops(ctx context.Context, ch *store.Chain) ([]resolvedProbeHop, bool, error) {
	if len(ch.Hops) < 1 {
		return nil, false, fmt.Errorf("%w: chain has no hops", store.ErrInvalidInput)
	}
	hops := make([]store.ChainHop, len(ch.Hops))
	copy(hops, ch.Hops)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	if !hops[0].IsNode() || hops[0].NodeIDValue() <= 0 {
		return nil, false, fmt.Errorf("%w: hop 0 must be a managed node", store.ErrInvalidInput)
	}

	resolved := make([]resolvedProbeHop, len(hops))
	needsUpstream := ch.EgressMode == topology.ChainModeGateway
	for i, h := range hops {
		if h.IsGateway() {
			needsUpstream = true
			gwID := h.GatewayIDValue()
			if gwID <= 0 {
				return nil, false, fmt.Errorf("%w: hop %d gateway_id > 0 is required", store.ErrInvalidInput, h.HopOrder)
			}
			gw, err := c.Store.GetExternalGatewayByID(ctx, gwID)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return nil, false, fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, gwID)
				}
				return nil, false, err
			}
			resolved[i] = resolvedProbeHop{hop: h, gw: *gw}
			continue
		}
		nodeID := h.NodeIDValue()
		if nodeID <= 0 {
			return nil, false, fmt.Errorf("%w: hop %d node_id > 0 is required", store.ErrInvalidInput, h.HopOrder)
		}
		n, err := c.Store.GetNodeByID(ctx, nodeID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, false, fmt.Errorf("%w: hop %d references unknown node %d", store.ErrInvalidInput, h.HopOrder, nodeID)
			}
			return nil, false, err
		}
		if !n.Enabled {
			return nil, false, fmt.Errorf("%w: hop %d node %q is disabled", store.ErrInvalidInput, h.HopOrder, n.Name)
		}
		resolved[i] = resolvedProbeHop{hop: h, node: *n}
	}
	return resolved, needsUpstream, nil
}

func decryptAndBuildGatewayOutbound(
	cipher auth.Cipher,
	gw store.ExternalGateway,
	outboundTag string,
	valOpts upstream.ValidateOptions,
) (*upstream.ParsedUpstream, json.RawMessage, error) {
	plainCfg, err := crypto.DecryptField(cipher, gw.ConfigEnc, store.AADExternalGatewayConfig(gw.ID))
	if err != nil {
		return nil, nil, fmt.Errorf("decrypt external gateway %d: %w", gw.ID, err)
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return nil, nil, err
	}
	outboundJSON, err := parsed.BuildXrayOutbound(outboundTag)
	if err != nil {
		return nil, nil, err
	}
	return parsed, outboundJSON, nil
}

func (c *Service) probeStepwiseTransitions(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	resolved []resolvedProbeHop,
	validURL string,
	payloadCfg chainPayloadProbeConfig,
	res *ChainProbeResult,
) (store.Node, []json.RawMessage, bool) {
	anchorNode := resolved[0].node
	var pendingGWs []json.RawMessage
	gwSegmentFailed := false

	for i := 0; i < len(resolved)-1; i++ {
		from := resolved[i]
		to := resolved[i+1]

		var edge ChainHopProbeResult
		switch {
		case from.hop.IsNode() && to.hop.IsNode():
			tf := normalizedNodeTransitFamily(to.hop.TransitFamily)
			edge = c.probeSingleTransitEdgeWithDialers(ctx, entryPort, clientInboundTag, to.hop.HopOrder, anchorNode, from, to, tf, nil, payloadCfg)
			anchorNode = to.node
			pendingGWs = nil
			gwSegmentFailed = false

		case from.hop.IsNode() && to.hop.IsGateway():
			var failed bool
			edge, failed = c.probeGatewayHopTransition(ctx, anchorNode.ID, from, to, nil, false, validURL)
			gwSegmentFailed = failed
			pendingGWs = append(pendingGWs, to.outboundJSON)

		case from.hop.IsGateway() && to.hop.IsGateway():
			var failed bool
			edge, failed = c.probeGatewayHopTransition(ctx, anchorNode.ID, from, to, pendingGWs, gwSegmentFailed, validURL)
			gwSegmentFailed = failed
			pendingGWs = append(pendingGWs, to.outboundJSON)

		case from.hop.IsGateway() && to.hop.IsNode():
			edge = c.probeGatewayToNodeTransition(ctx, anchorNode, from, to, pendingGWs, gwSegmentFailed, payloadCfg)
			anchorNode = to.node
			pendingGWs = nil
			gwSegmentFailed = false
		}

		recordProbeEdgeOutcome(res, edge)
	}
	return anchorNode, pendingGWs, gwSegmentFailed
}

func recordProbeEdgeOutcome(res *ChainProbeResult, edge ChainHopProbeResult) {
	if !edge.OK {
		recordProbeFailure(res, edge.Error)
	} else if edge.Degraded {
		res.Degraded = true
		if res.OK && res.Error == "" && edge.Error != "" {
			res.Error = edge.Error
		}
	}
	res.Hops = append(res.Hops, edge)
}

func recordProbeFailure(res *ChainProbeResult, errMsg string) {
	if res.OK {
		res.OK = false
		res.Error = errMsg
		return
	}
	if res.Error == "" && errMsg != "" {
		res.Error = errMsg
	}
}

func (c *Service) probeGatewayHopTransition(
	ctx context.Context,
	anchorNodeID int64,
	from resolvedProbeHop,
	to resolvedProbeHop,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	validURL string,
) (ChainHopProbeResult, bool) {
	edge := newTransitionProbeResult(to.hop.HopOrder, from, to, topology.TransitFamilyAuto)
	if from.hop.IsGateway() {
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
	}
	edge.Target = formatGatewayTarget(to.parsed.Summary)
	if gwSegmentFailed {
		edge.OK = false
		edge.Status = "skipped"
		edge.Skipped = true
		edge.Error = "skipped: previous gateway hop failed"
		return edge, true
	}
	gwRes, pErr := c.probeGatewayOutboundWithDialers(ctx, anchorNodeID, to.outboundJSON, pendingGWs, validURL)
	if pErr != nil {
		edge.OK = false
		edge.Status = "failed"
		edge.Error = sanitizeShortError(pErr.Error())
		return edge, true
	}
	edge.OK = gwRes.OK
	edge.RTTMs = gwRes.RTTMs
	edge.Error = gwRes.Error
	if !gwRes.OK {
		edge.Status = "failed"
		return edge, true
	}
	edge.Status = "ok"
	edge.ActiveFamily = topology.TransitFamilyAuto
	_ = c.Store.UpdateExternalGatewayProbe(ctx, to.gw.ID, gwRes.OK, gwRes.RTTMs, gwRes.EgressIP, gwRes.ProbedAt, gwRes.Error)
	return edge, false
}

func (c *Service) probeGatewayToNodeTransition(
	ctx context.Context,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	payloadCfg chainPayloadProbeConfig,
) ChainHopProbeResult {
	tf := normalizedNodeTransitFamily(to.hop.TransitFamily)
	switch {
	case tf == topology.TransitFamilyWG0:
		edge := newTransitionProbeResult(to.hop.HopOrder, from, to, tf)
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
		edge.Target = formatNodeTransitTargetForInbound(c.effectiveRegistry(), to.node, tf, to.hop.TransitInboundTag)
		edge.OK = false
		edge.Status = "failed"
		edge.Error = "wg0 transit cannot follow a gateway hop"
		return edge
	case gwSegmentFailed:
		edge := newTransitionProbeResult(to.hop.HopOrder, from, to, tf)
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
		edge.Target = formatNodeTransitTargetForInbound(c.effectiveRegistry(), to.node, tf, to.hop.TransitInboundTag)
		edge.OK = false
		edge.Status = "skipped"
		edge.Skipped = true
		edge.Error = "skipped: previous gateway hop failed"
		return edge
	default:
		edge := c.probeSingleTransitEdgeWithDialers(ctx, 0, "", to.hop.HopOrder, anchorNode, from, to, tf, pendingGWs, payloadCfg)
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
		return edge
	}
}

type transitProbeOutcome struct {
	targetAddr   string
	ok           bool
	rttMs        int64
	errMsg       string
	failureStage string
	bytesRead    int64
	payloadStall bool
}

func (c *Service) probeSingleTransitEdgeWithDialers(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	hopOrder int,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	tf string,
	dialers []json.RawMessage,
	payloadCfg chainPayloadProbeConfig,
) ChainHopProbeResult {
	isHAProxy := strings.EqualFold(strings.TrimSpace(anchorNode.CoreType), core.CoreTypeHAProxy)
	fbTag := strings.TrimSpace(to.hop.FallbackTransitInboundTag)
	if !isHAProxy && tf != topology.TransitFamilyWG0 && fbTag != "" {
		if topology.IsPreferTransitFamily(tf) {
			return c.probePreferWithFallbackInboundEdge(ctx, entryPort, clientInboundTag, hopOrder, anchorNode, from, to, tf, fbTag, dialers, payloadCfg)
		}
		return c.probeFallbackTransitInboundEdge(ctx, entryPort, clientInboundTag, hopOrder, anchorNode, from, to, tf, fbTag, dialers, payloadCfg)
	}
	if topology.IsPreferTransitFamily(tf) {
		return c.probePreferTransitEdgeWithDialers(ctx, entryPort, clientInboundTag, hopOrder, anchorNode, from, to, tf, dialers, payloadCfg)
	}
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	out := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, tf, dialers, payloadCfg)
	edge.Target = out.targetAddr
	edge.OK = out.ok
	edge.RTTMs = out.rttMs
	edge.Error = out.errMsg
	edge.FailureStage = out.failureStage
	edge.BytesRead = out.bytesRead
	edge.PayloadStall = out.payloadStall
	if out.ok {
		edge.Status = "ok"
		edge.ActiveFamily = tf
	} else {
		edge.Status = "failed"
	}
	return edge
}

func (c *Service) probeFallbackTransitInboundEdge(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	hopOrder int,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	tf string,
	fbTag string,
	dialers []json.RawMessage,
	payloadCfg chainPayloadProbeConfig,
) ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryTag := strings.TrimSpace(to.hop.TransitInboundTag)
	if desc, ok := resolveEffectiveTransitInboundDescriptor(c.effectiveRegistry(), &anchorNode, to.node, tf, primaryTag); ok && desc.Tag != "" {
		primaryTag = desc.Tag
	}
	primaryLabel := firstNonEmptyProbeLabel(primaryTag, "primary")
	primaryDesc := "primary"
	if primaryTag != "" {
		primaryDesc = "primary " + primaryTag
	}

	primary := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, tf, dialers, payloadCfg)
	fallback := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, fbTag, tf, dialers, payloadCfg)

	edge.TransitInboundTag = primaryTag
	edge.FallbackTransitInboundTag = fbTag
	assignPrimaryProbeOutcome(&edge, primary)
	assignFallbackProbeOutcome(&edge, fallback)

	switch {
	case primary.ok:
		applyHealthyPrimaryEdge(&edge, primary, tf, primaryLabel)
	case fallback.ok:
		applyDegradedFallbackEdge(&edge, fallback, tf, fbTag,
			fmt.Sprintf("%s failed (%s); using fallback %s", primaryDesc, primary.errMsg, fbTag))
	default:
		applyFailedPairEdge(&edge, primary, fallback,
			fmt.Sprintf("%s failed (%s); fallback %s failed (%s)", primaryDesc, primary.errMsg, fbTag, fallback.errMsg))
	}
	return edge
}

func (c *Service) probePreferWithFallbackInboundEdge(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	hopOrder int,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	tf string,
	fbTag string,
	dialers []json.RawMessage,
	payloadCfg chainPayloadProbeConfig,
) ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryFam := topology.PrimaryTransitFamily(tf)
	secondaryFam := topology.FallbackTransitFamily(tf)
	primaryTag := strings.TrimSpace(to.hop.TransitInboundTag)
	if desc, ok := resolveEffectiveTransitInboundDescriptor(c.effectiveRegistry(), &anchorNode, to.node, tf, primaryTag); ok && desc.Tag != "" {
		primaryTag = desc.Tag
	}
	primaryLabel := firstNonEmptyProbeLabel(primaryTag, "primary")

	primaryP := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, primaryFam, dialers, payloadCfg)
	primaryS := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, secondaryFam, dialers, payloadCfg)
	backup := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, fbTag, topology.TransitFamilyIPv4, dialers, payloadCfg)

	edge.TransitInboundTag = primaryTag
	edge.FallbackTransitInboundTag = fbTag
	assignPrimaryProbeOutcome(&edge, primaryP)

	switch {
	case primaryP.ok:
		assignFallbackProbeOutcome(&edge, backup)
		applyHealthyPrimaryEdge(&edge, primaryP, primaryFam, primaryLabel)
	case primaryS.ok:
		assignFallbackProbeOutcome(&edge, primaryS)
		applyDegradedFallbackEdge(&edge, primaryS, secondaryFam, primaryLabel,
			fmt.Sprintf("primary %s failed (%s); using fallback %s", primaryFam, primaryP.errMsg, secondaryFam))
	case backup.ok:
		assignFallbackProbeOutcome(&edge, backup)
		applyDegradedFallbackEdge(&edge, backup, topology.TransitFamilyIPv4, fbTag,
			fmt.Sprintf("primary %s/%s failed (%s); using fallback %s", primaryFam, secondaryFam, primaryP.errMsg, fbTag))
	default:
		assignFallbackProbeOutcome(&edge, backup)
		applyFailedPairEdge(&edge, primaryP, backup,
			fmt.Sprintf("primary %s/%s failed (%s); fallback %s failed (%s)", primaryFam, secondaryFam, primaryP.errMsg, fbTag, backup.errMsg))
		if primaryS.failureStage == proto.TransitProbeStagePayload {
			edge.FailureStage = proto.TransitProbeStagePayload
		}
		edge.PayloadStall = edge.PayloadStall || primaryS.payloadStall
		edge.BytesRead = max(edge.BytesRead, primaryS.bytesRead)
	}
	return edge
}

func firstNonEmptyProbeLabel(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func assignPrimaryProbeOutcome(edge *ChainHopProbeResult, out transitProbeOutcome) {
	edge.PrimaryTarget = out.targetAddr
	edge.PrimaryOK = probeBoolPtr(out.ok)
	edge.PrimaryRTTMs = out.rttMs
	edge.PrimaryError = out.errMsg
	edge.PrimaryFailureStage = out.failureStage
	edge.PrimaryBytesRead = out.bytesRead
	edge.PrimaryPayloadStall = out.payloadStall
}

func assignFallbackProbeOutcome(edge *ChainHopProbeResult, out transitProbeOutcome) {
	edge.FallbackTarget = out.targetAddr
	edge.FallbackOK = probeBoolPtr(out.ok)
	edge.FallbackRTTMs = out.rttMs
	edge.FallbackError = out.errMsg
	edge.FallbackFailureStage = out.failureStage
	edge.FallbackBytesRead = out.bytesRead
	edge.FallbackPayloadStall = out.payloadStall
}

func applyHealthyPrimaryEdge(edge *ChainHopProbeResult, primary transitProbeOutcome, activeFam, activeInbound string) {
	edge.OK = true
	edge.Degraded = false
	edge.Status = "ok"
	edge.ActiveFamily = activeFam
	edge.ActiveTransitInboundTag = activeInbound
	edge.Target = primary.targetAddr
	edge.RTTMs = primary.rttMs
	edge.BytesRead = primary.bytesRead
}

func applyDegradedFallbackEdge(edge *ChainHopProbeResult, fb transitProbeOutcome, activeFam, activeInbound, errMsg string) {
	edge.OK = true
	edge.Degraded = true
	edge.Status = "degraded"
	edge.ActiveFamily = activeFam
	edge.ActiveTransitInboundTag = activeInbound
	edge.Target = fb.targetAddr
	edge.RTTMs = fb.rttMs
	edge.BytesRead = fb.bytesRead
	edge.Error = sanitizeShortError(errMsg)
}

func applyFailedPairEdge(edge *ChainHopProbeResult, primary, fallback transitProbeOutcome, errMsg string) {
	edge.OK = false
	edge.Degraded = false
	edge.Status = "failed"
	edge.Target = primary.targetAddr
	edge.RTTMs = 0
	edge.FailureStage = pickPreferFailureStage(primary, fallback)
	edge.PayloadStall = primary.payloadStall || fallback.payloadStall
	edge.BytesRead = max(primary.bytesRead, fallback.bytesRead)
	edge.Error = sanitizeShortError(errMsg)
}

func (c *Service) probePreferTransitEdgeWithDialers(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	hopOrder int,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	tf string,
	dialers []json.RawMessage,
	payloadCfg chainPayloadProbeConfig,
) ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryFam := topology.PrimaryTransitFamily(tf)
	fallbackFam := topology.FallbackTransitFamily(tf)

	primary := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, primaryFam, dialers, payloadCfg)
	fallback := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, fallbackFam, dialers, payloadCfg)

	edge.PrimaryTarget = primary.targetAddr
	edge.PrimaryOK = probeBoolPtr(primary.ok)
	edge.PrimaryRTTMs = primary.rttMs
	edge.PrimaryError = primary.errMsg
	edge.PrimaryFailureStage = primary.failureStage
	edge.PrimaryBytesRead = primary.bytesRead
	edge.PrimaryPayloadStall = primary.payloadStall
	edge.FallbackTarget = fallback.targetAddr
	edge.FallbackOK = probeBoolPtr(fallback.ok)
	edge.FallbackRTTMs = fallback.rttMs
	edge.FallbackError = fallback.errMsg
	edge.FallbackFailureStage = fallback.failureStage
	edge.FallbackBytesRead = fallback.bytesRead
	edge.FallbackPayloadStall = fallback.payloadStall

	switch {
	case primary.ok:
		edge.OK = true
		edge.Degraded = false
		edge.Status = "ok"
		edge.ActiveFamily = primaryFam
		edge.Target = primary.targetAddr
		edge.RTTMs = primary.rttMs
		edge.BytesRead = primary.bytesRead
	case fallback.ok:
		edge.OK = true
		edge.Degraded = true
		edge.Status = "degraded"
		edge.ActiveFamily = fallbackFam
		edge.Target = fallback.targetAddr
		edge.RTTMs = fallback.rttMs
		edge.BytesRead = fallback.bytesRead
		edge.Error = sanitizeShortError(fmt.Sprintf("primary %s failed (%s); using fallback %s", primaryFam, primary.errMsg, fallbackFam))
	default:
		edge.OK = false
		edge.Degraded = false
		edge.Status = "failed"
		edge.Target = primary.targetAddr
		edge.RTTMs = 0
		edge.FailureStage = pickPreferFailureStage(primary, fallback)
		edge.PayloadStall = primary.payloadStall || fallback.payloadStall
		edge.BytesRead = max(primary.bytesRead, fallback.bytesRead)
		edge.Error = sanitizeShortError(fmt.Sprintf("primary %s failed (%s); fallback %s failed (%s)", primaryFam, primary.errMsg, fallbackFam, fallback.errMsg))
	}
	return edge
}

func pickPreferFailureStage(primary, fallback transitProbeOutcome) string {
	if primary.failureStage == proto.TransitProbeStagePayload || fallback.failureStage == proto.TransitProbeStagePayload {
		return proto.TransitProbeStagePayload
	}
	if primary.failureStage != "" {
		return primary.failureStage
	}
	return fallback.failureStage
}

func (c *Service) probeConcreteTransitTarget(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	anchorNode store.Node,
	to resolvedProbeHop,
	inboundTag string,
	concreteFamily string,
	dialers []json.RawMessage,
	payloadCfg chainPayloadProbeConfig,
) transitProbeOutcome {
	req, addr, resolveErr := resolveTransitProbeTargetWithRegistry(c.effectiveRegistry(), entryPort, clientInboundTag, anchorNode, to, inboundTag, concreteFamily, dialers)
	if resolveErr != "" {
		return transitProbeOutcome{targetAddr: addr, errMsg: resolveErr}
	}
	if payloadCfg.enabled && req.Mode != proto.TransitProbeModeTCP {
		req.PayloadBytes = payloadCfg.payloadBytes
		req.PayloadURL = payloadCfg.payloadURL
	}
	resp, err := c.Syncer.ProbeTransitEdgeWithRequest(ctx, anchorNode, req, dialers)
	if err != nil {
		return transitProbeOutcome{targetAddr: addr, errMsg: sanitizeShortError(err.Error())}
	}
	if resp == nil {
		return transitProbeOutcome{targetAddr: addr, errMsg: "probe returned empty response"}
	}
	errStr := sanitizeShortError(resp.Error)
	if !resp.OK && errStr == "" {
		errStr = "probe reported failure"
	}
	return transitProbeOutcome{
		targetAddr:   addr,
		ok:           resp.OK,
		rttMs:        resp.RTTMs,
		errMsg:       errStr,
		failureStage: resp.FailureStage,
		bytesRead:    resp.BytesRead,
		payloadStall: resp.PayloadStall,
	}
}

func resolveHopProbeEndpointMeta(
	reg *core.Registry,
	entryPort int,
	clientInboundTag string,
	anchorNode store.Node,
	to resolvedProbeHop,
	inboundTag string,
	tf string,
) (int, *core.TransitInboundDescriptor, bool) {
	isL4Passthrough := strings.EqualFold(strings.TrimSpace(anchorNode.CoreType), core.CoreTypeHAProxy)
	if isL4Passthrough {
		return effectiveL4TargetPortForInbound(reg, entryPort, clientInboundTag, to.node), nil, true
	}
	port := effectiveNodeTransitPort(to.node)
	if tf == topology.TransitFamilyWG0 {
		return port, nil, false
	}
	resolved, ok := resolveEffectiveTransitInboundDescriptor(reg, &anchorNode, to.node, tf, inboundTag)
	if !ok {
		return port, nil, false
	}
	if resolved.PublishedPort > 0 {
		port = resolved.PublishedPort
	}
	return port, &resolved, false
}

func resolveTransitProbeTargetWithRegistry(
	reg *core.Registry,
	entryPort int,
	clientInboundTag string,
	anchorNode store.Node,
	to resolvedProbeHop,
	inboundTag string,
	tf string,
	dialers []json.RawMessage,
) (req proto.ProbeTransitRequest, targetAddr, errMsg string) {
	port, tin, isL4Passthrough := resolveHopProbeEndpointMeta(reg, entryPort, clientInboundTag, anchorNode, to, inboundTag, tf)

	var host string
	switch tf {
	case topology.TransitFamilyWG0:
		host = strings.TrimSpace(to.node.WGIP)
		targetAddr = net.JoinHostPort(host, strconv.Itoa(port))
		if len(dialers) > 0 {
			return proto.ProbeTransitRequest{}, targetAddr, "wg0 transit cannot use gateway dialers"
		}
		if host == "" {
			return proto.ProbeTransitRequest{}, targetAddr, fmt.Sprintf("node %q has no wg_ip for wg0 transit", to.node.Name)
		}
		return proto.ProbeTransitRequest{TargetIP: host, Port: port, Mode: proto.TransitProbeModeTCP}, targetAddr, ""
	case topology.TransitFamilyIPv6:
		host = strings.TrimSpace(to.node.PublicIPv6)
	default:
		host = strings.TrimSpace(to.node.PublicIPv4)
	}

	host = overrideTransitProbeHost(host, tin, to.node)
	targetAddr = net.JoinHostPort(host, strconv.Itoa(port))
	if host == "" {
		return proto.ProbeTransitRequest{}, targetAddr, fmt.Sprintf("node %q has no %s address for transit", to.node.Name, tf)
	}
	req = proto.ProbeTransitRequest{Port: port}
	populateTransitProbeTargetHostAndTLS(&req, host, tf, isL4Passthrough, tin, to.node)
	return req, targetAddr, ""
}

func populateTransitProbeTargetHostAndTLS(
	req *proto.ProbeTransitRequest,
	host, tf string,
	isL4Passthrough bool,
	tin *core.TransitInboundDescriptor,
	node store.Node,
) {
	if _, err := netip.ParseAddr(host); err == nil {
		req.TargetIP = host
	} else {
		req.TargetHost = host
		if tf == topology.TransitFamilyIPv6 || tf == topology.TransitFamilyIPv4 {
			req.TargetFamily = tf
		}
	}
	switch {
	case isL4Passthrough:
		req.Mode = proto.TransitProbeModeTCP
	case tin != nil && tin.SNI != "":
		req.SNI = strings.TrimSpace(tin.SNI)
	default:
		req.SNI = strings.TrimSpace(node.RealitySNI)
	}
	if req.Mode != proto.TransitProbeModeTCP && tin != nil && len(tin.ALPN) > 0 {
		req.ALPN = append([]string(nil), tin.ALPN...)
	}
}

func overrideTransitProbeHost(targetIP string, tin *core.TransitInboundDescriptor, node store.Node) string {
	if tin == nil {
		return targetIP
	}
	if tin.CDNHost != "" {
		return strings.TrimSpace(tin.CDNHost)
	}
	if tin.SecurityMode == topology.SecurityModeNone && strings.TrimSpace(node.PublicDomain) != "" {
		return strings.TrimSpace(node.PublicDomain)
	}
	return targetIP
}

func resolveNodeTransitInboundDescriptor(reg *core.Registry, n store.Node, tag string) (core.TransitInboundDescriptor, bool) {
	return resolveEffectiveTransitInboundDescriptor(reg, nil, n, "", tag)
}

func resolveEffectiveTransitInboundDescriptor(reg *core.Registry, from *store.Node, to store.Node, tf, tag string) (core.TransitInboundDescriptor, bool) {
	descs, err := core.ResolveNodeTransitInbounds(effectiveRegistry(reg), core.NodeContextFromNode(storeNodeToGraphNodeConfig(to)))
	if err != nil {
		return core.TransitInboundDescriptor{}, false
	}
	prevCoreType := ""
	if from != nil {
		prevCoreType = core.NodeContextFromNode(storeNodeToGraphNodeConfig(*from)).EffectiveCoreType()
	}
	curCoreType := core.NodeContextFromNode(storeNodeToGraphNodeConfig(to)).EffectiveCoreType()
	return core.ResolveEffectiveTransitInbound(descs, prevCoreType, curCoreType, tf, tag)
}

func (c *Service) probeGatewayOutboundWithDialers(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	dialerChainJSON []json.RawMessage,
	validURL string,
) (upstream.ProbeResult, error) {
	timeout := c.effectiveProbeTimeout()
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := c.Syncer.ProbeUpstreamOnNodeWithDialers(probeCtx, nodeID, outboundJSON, dialerChainJSON, validURL, timeout)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	res := upstream.ProbeResult{
		OK:       resp.OK,
		RTTMs:    max(resp.RTTMs, 0),
		EgressIP: sanitizeProbeEgressIP(resp.EgressIP),
		Error:    sanitizeShortError(resp.Error),
		ProbedAt: c.currentTime(),
	}
	if !res.OK && res.Error == "" {
		res.Error = "probe reported failure"
	}
	return res, nil
}

func (c *Service) probeChainEgressGateway(
	ctx context.Context,
	anchorNode store.Node,
	gw *store.ExternalGateway,
	egressOutbound json.RawMessage,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	validURL string,
	res *ChainProbeResult,
) {
	if len(pendingGWs) > 0 && gwSegmentFailed {
		failed := upstream.ProbeResult{
			OK:       false,
			Error:    "skipped: previous gateway hop failed",
			ProbedAt: c.currentTime(),
		}
		res.GatewayProbe = &failed
		recordProbeFailure(res, failed.Error)
		return
	}
	gwRes, pErr := c.probeGatewayOutboundWithDialers(ctx, anchorNode.ID, egressOutbound, pendingGWs, validURL)
	if pErr != nil {
		failed := upstream.ProbeResult{
			OK:       false,
			Error:    sanitizeShortError(pErr.Error()),
			ProbedAt: c.currentTime(),
		}
		res.GatewayProbe = &failed
		recordProbeFailure(res, failed.Error)
		return
	}
	_ = c.Store.UpdateExternalGatewayProbe(ctx, gw.ID, gwRes.OK, gwRes.RTTMs, gwRes.EgressIP, gwRes.ProbedAt, gwRes.Error)
	res.GatewayProbe = &gwRes
	if !gwRes.OK {
		recordProbeFailure(res, gwRes.Error)
	}
}

func newTransitionProbeResult(hopOrder int, from, to resolvedProbeHop, tf string) ChainHopProbeResult {
	edge := ChainHopProbeResult{
		HopOrder:      hopOrder,
		TransitFamily: tf,
	}
	if from.hop.IsGateway() {
		edge.FromKind = store.ChainHopKindGateway
		edge.FromGatewayID = probeInt64Ptr(from.gw.ID)
		edge.FromGatewayName = probeStrPtr(from.gw.Name)
	} else {
		edge.FromKind = store.ChainHopKindNode
		edge.FromNodeID = probeInt64Ptr(from.node.ID)
		edge.FromNodeName = probeStrPtr(from.node.Name)
	}
	if to.hop.IsGateway() {
		edge.ToKind = store.ChainHopKindGateway
		edge.ToGatewayID = probeInt64Ptr(to.gw.ID)
		edge.ToGatewayName = probeStrPtr(to.gw.Name)
	} else {
		edge.ToKind = store.ChainHopKindNode
		edge.ToNodeID = probeInt64Ptr(to.node.ID)
		edge.ToNodeName = probeStrPtr(to.node.Name)
	}
	return edge
}

func normalizedNodeTransitFamily(raw string) string {
	tf := strings.ToLower(strings.TrimSpace(raw))
	if tf == "" {
		return topology.TransitFamilyIPv4
	}
	return tf
}

func effectiveNodeTransitPort(n store.Node) int {
	if n.TransitPort > 0 {
		return n.TransitPort
	}
	return topology.DefaultTransitPort
}

func formatNodeTransitTargetForInbound(reg *core.Registry, n store.Node, tf, tag string) string {
	portNum := effectiveNodeTransitPort(n)
	host := ""
	if tf != topology.TransitFamilyWG0 {
		if tin, ok := resolveNodeTransitInboundDescriptor(reg, n, tag); ok {
			if tin.PublishedPort > 0 {
				portNum = tin.PublishedPort
			}
			host = overrideTransitProbeHost("", &tin, n)
		}
	}
	port := strconv.Itoa(portNum)
	if host != "" {
		return net.JoinHostPort(host, port)
	}
	switch topology.PrimaryTransitFamily(tf) {
	case topology.TransitFamilyIPv6:
		return net.JoinHostPort(strings.TrimSpace(n.PublicIPv6), port)
	case topology.TransitFamilyWG0:
		return net.JoinHostPort(strings.TrimSpace(n.WGIP), port)
	default:
		return net.JoinHostPort(strings.TrimSpace(n.PublicIPv4), port)
	}
}

func formatGatewayTarget(summary upstream.Summary) string {
	if strings.TrimSpace(summary.Host) == "" || summary.Port <= 0 {
		return ""
	}
	return net.JoinHostPort(strings.TrimSpace(summary.Host), strconv.Itoa(summary.Port))
}

func probeInt64Ptr(v int64) *int64 {
	return &v
}

func probeStrPtr(v string) *string {
	return &v
}

func probeBoolPtr(v bool) *bool {
	return &v
}
