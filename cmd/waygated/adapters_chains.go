package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

type gatewayServiceAdapter struct {
	store           *store.Store
	cipher          auth.Cipher
	syncer          *clustersync.ClusterSyncer
	audit           *auth.AuditLogger
	resolveIPs      func(context.Context, string) ([]netip.Addr, error)
	defaultProbeURL string
	probeTimeout    time.Duration
	revertTimeout   time.Duration
	now             func() time.Time
	reconcileMu     *sync.Mutex
}

func (g *gatewayServiceAdapter) CreateGateway(ctx context.Context, actor, name, rawConfig string) (*store.ExternalGateway, error) {
	parsed, valErr := parseAndValidateGateway(ctx, g.store, g.resolveIPs, rawConfig)
	if valErr != nil {
		return nil, valErr
	}
	gwName, err := resolveGatewayName(name, parsed)
	if err != nil {
		return nil, err
	}
	enc, summaryJSON, err := encryptAndSummarizeGateway(g.cipher, parsed)
	if err != nil {
		return nil, err
	}

	now := g.currentTime()
	gw := &store.ExternalGateway{
		Name:        gwName,
		Protocol:    parsed.Protocol,
		ConfigEnc:   enc,
		SummaryJSON: summaryJSON,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := g.store.CreateExternalGateway(ctx, gw); err != nil {
		return nil, err
	}
	g.recordAudit(ctx, actor, "gateway.create", gw.ID, gatewayAuditMeta(gw.Name, parsed.Summary))
	return gw, nil
}

func (g *gatewayServiceAdapter) GetGateway(ctx context.Context, id int64) (*store.ExternalGateway, error) {
	return g.store.GetExternalGatewayByID(ctx, id)
}

func (g *gatewayServiceAdapter) ListGateways(ctx context.Context) ([]store.ExternalGateway, error) {
	return g.store.ListExternalGateways(ctx)
}

func (g *gatewayServiceAdapter) UpdateGateway(ctx context.Context, actor string, id int64, req server.UpdateGatewayRequest) (*store.ExternalGateway, error) {
	var (
		hasName   bool
		cleanName string
		parsed    *upstream.ParsedUpstream
		enc       string
		sumJSON   string
	)
	if req.Name != nil {
		n, nErr := normalizeGatewayName(*req.Name)
		if nErr != nil {
			return nil, nErr
		}
		cleanName = n
		hasName = true
	}
	if req.RawConfig != nil {
		p, err := parseAndValidateGateway(ctx, g.store, g.resolveIPs, *req.RawConfig)
		if err != nil {
			return nil, err
		}
		e, sJSON, err := encryptAndSummarizeGateway(g.cipher, p)
		if err != nil {
			return nil, err
		}
		parsed = p
		enc = e
		sumJSON = sJSON
	}

	unlock := g.lockReconcile()
	defer unlock()

	gw, err := g.store.GetExternalGatewayByID(ctx, id)
	if err != nil {
		return nil, err
	}
	prev := *gw

	if hasName {
		gw.Name = cleanName
	}
	if parsed != nil {
		gw.Protocol = parsed.Protocol
		gw.ConfigEnc = enc
		gw.SummaryJSON = sumJSON
	}

	needReconcile := false
	if req.RawConfig != nil && g.syncer != nil {
		usedByEnabled, err := g.store.ListChainsUsingGateway(ctx, id, true)
		if err != nil {
			return nil, err
		}
		needReconcile = len(usedByEnabled) > 0
	}

	if err := g.persistGatewayWithOptionalReconcileLocked(ctx, gw, &prev, needReconcile); err != nil {
		return nil, err
	}

	meta := map[string]any{"name": gw.Name, "protocol": gw.Protocol}
	if parsed != nil {
		meta = gatewayAuditMeta(gw.Name, parsed.Summary)
	}
	g.recordAudit(ctx, actor, "gateway.update", id, meta)
	return g.store.GetExternalGatewayByID(ctx, id)
}

func (g *gatewayServiceAdapter) persistGatewayWithOptionalReconcileLocked(ctx context.Context, gw, prev *store.ExternalGateway, needReconcile bool) error {
	if err := g.store.UpdateExternalGateway(ctx, gw); err != nil {
		return err
	}
	if !needReconcile {
		return nil
	}
	if err := g.syncer.ReconcileCluster(ctx); err != nil {
		revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), g.effectiveRevertTimeout())
		defer cancel()
		if rbErr := g.store.UpdateExternalGateway(revertCtx, prev); rbErr != nil {
			return fmt.Errorf("%w: %w (rollback db: %w)", server.ErrChainRevertFailed, err, rbErr)
		}
		if rbRecErr := g.syncer.ReconcileCluster(revertCtx); rbRecErr != nil {
			return fmt.Errorf("%w: %w (rollback reconcile: %w)", server.ErrChainRevertFailed, err, rbRecErr)
		}
		return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, err)
	}
	return nil
}

func (g *gatewayServiceAdapter) DeleteGateway(ctx context.Context, actor string, id int64) error {
	if err := g.store.DeleteExternalGateway(ctx, id); err != nil {
		return err
	}
	g.recordAudit(ctx, actor, "gateway.delete", id, nil)
	return nil
}

func (g *gatewayServiceAdapter) ProbeGateway(ctx context.Context, actor string, id, nodeID int64, probeURL string) (upstream.ProbeResult, error) {
	if g.syncer == nil {
		return upstream.ProbeResult{}, errors.New("gateway probe syncer is not configured")
	}
	gw, err := g.store.GetExternalGatewayByID(ctx, id)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	res, validURL, err := probeGatewayThroughNode(ctx, g.store, g.cipher, g.syncer, g.resolveIPs, gw, nodeID, effectiveProbeURL(probeURL, g.defaultProbeURL), g.effectiveProbeTimeout(), fmt.Sprintf("egress-gw-%d", id), g.currentTime())
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	if uErr := g.store.UpdateExternalGatewayProbe(ctx, id, res.OK, res.RTTMs, res.EgressIP, res.ProbedAt, res.Error); uErr != nil {
		return res, fmt.Errorf("persist gateway probe result: %w", uErr)
	}
	g.recordAudit(ctx, actor, "gateway.probe", id, map[string]any{
		"node_id":   nodeID,
		"probe_url": validURL,
		"ok":        res.OK,
		"rtt_ms":    res.RTTMs,
	})
	return res, nil
}

func (g *gatewayServiceAdapter) lockReconcile() func() {
	if g.reconcileMu == nil {
		return func() {}
	}
	g.reconcileMu.Lock()
	return g.reconcileMu.Unlock
}

func (g *gatewayServiceAdapter) currentTime() time.Time {
	if g.now != nil {
		return g.now().UTC()
	}
	return time.Now().UTC()
}

func (g *gatewayServiceAdapter) effectiveProbeTimeout() time.Duration {
	if g.probeTimeout > 0 && g.probeTimeout <= upstream.MaxProbeTimeout {
		return g.probeTimeout
	}
	return upstream.DefaultProbeTimeout
}

func (g *gatewayServiceAdapter) effectiveRevertTimeout() time.Duration {
	if g.revertTimeout > 0 {
		return g.revertTimeout
	}
	return upstream.DefaultRevertTimeout
}

func (g *gatewayServiceAdapter) recordAudit(ctx context.Context, actor, action string, targetID int64, meta map[string]any) {
	if g.audit == nil {
		return
	}
	_ = g.audit.Record(ctx, actor, action, "gateway", strconv.FormatInt(targetID, 10), meta)
}

type chainServiceAdapter struct {
	store           *store.Store
	cipher          auth.Cipher
	syncer          *clustersync.ClusterSyncer
	audit           *auth.AuditLogger
	resolveIPs      func(context.Context, string) ([]netip.Addr, error)
	defaultProbeURL string
	probeTimeout    time.Duration
	revertTimeout   time.Duration
	now             func() time.Time
	reconcileMu     *sync.Mutex
}

func (c *chainServiceAdapter) CreateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error) {
	unlock := c.lockReconcile()
	defer unlock()

	if err := c.prepareAndValidateChain(ctx, chain); err != nil {
		return nil, err
	}

	if err := c.store.CreateChain(ctx, chain); err != nil {
		return nil, err
	}
	if chain.Enabled && c.syncer != nil {
		if err := c.syncer.ReconcileCluster(ctx); err != nil {
			if rbErr := c.rollbackCreatedChain(ctx, chain.ID); rbErr != nil {
				return nil, fmt.Errorf("%w: %w (%w)", server.ErrChainRevertFailed, err, rbErr)
			}
			return nil, fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, err)
		}
	}
	c.recordAudit(ctx, actor, "chain.create", chain.ID, chainAuditMeta(chain))
	return c.store.GetChainByID(ctx, chain.ID)
}

func (c *chainServiceAdapter) rollbackCreatedChain(ctx context.Context, chainID int64) error {
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.effectiveRevertTimeout())
	defer cancel()
	if err := c.store.DeleteChain(revertCtx, chainID); err != nil {
		return fmt.Errorf("rollback delete: %w", err)
	}
	if err := c.syncer.ReconcileCluster(revertCtx); err != nil {
		return fmt.Errorf("reconcile rollback: %w", err)
	}
	return nil
}

func (c *chainServiceAdapter) GetChain(ctx context.Context, id int64) (*store.Chain, error) {
	return c.store.GetChainByID(ctx, id)
}

func (c *chainServiceAdapter) ListChains(ctx context.Context) ([]store.Chain, error) {
	return c.store.ListChains(ctx)
}

func (c *chainServiceAdapter) UpdateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error) {
	if chain == nil {
		return nil, fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}

	unlock := c.lockReconcile()
	defer unlock()

	prev, err := c.store.GetChainByID(ctx, chain.ID)
	if err != nil {
		return nil, err
	}
	if err := c.prepareAndValidateChain(ctx, chain); err != nil {
		return nil, err
	}

	if err := c.store.UpdateChain(ctx, chain); err != nil {
		return nil, err
	}
	if (prev.Enabled || chain.Enabled) && c.syncer != nil {
		if err := c.syncer.ReconcileCluster(ctx); err != nil {
			if rbErr := c.rollbackUpdatedChain(ctx, prev); rbErr != nil {
				return nil, fmt.Errorf("%w: %w (%w)", server.ErrChainRevertFailed, err, rbErr)
			}
			return nil, fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, err)
		}
	}
	c.recordAudit(ctx, actor, "chain.update", chain.ID, chainAuditMeta(chain))
	return c.store.GetChainByID(ctx, chain.ID)
}

func (c *chainServiceAdapter) rollbackUpdatedChain(ctx context.Context, prev *store.Chain) error {
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.effectiveRevertTimeout())
	defer cancel()
	if err := c.store.UpdateChain(revertCtx, prev); err != nil {
		return fmt.Errorf("restore db: %w", err)
	}
	if err := c.syncer.ReconcileCluster(revertCtx); err != nil {
		return fmt.Errorf("reconcile rollback: %w", err)
	}
	return nil
}

func (c *chainServiceAdapter) DeleteChain(ctx context.Context, actor string, id int64) error {
	unlock := c.lockReconcile()
	defer unlock()

	prev, err := c.store.GetChainByID(ctx, id)
	if err != nil {
		return err
	}
	bindings, err := c.snapshotChainBindings(ctx, id)
	if err != nil {
		return err
	}
	if err := c.store.DeleteChain(ctx, id); err != nil {
		return err
	}
	if prev.Enabled && c.syncer != nil {
		if err := c.syncer.ReconcileCluster(ctx); err != nil {
			if rbErr := c.rollbackDeletedChain(ctx, prev, bindings); rbErr != nil {
				return fmt.Errorf("%w: %w (%w)", server.ErrChainRevertFailed, err, rbErr)
			}
			return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, err)
		}
	}
	c.recordAudit(ctx, actor, "chain.delete", id, chainAuditMeta(prev))
	return nil
}

func (c *chainServiceAdapter) snapshotChainBindings(ctx context.Context, chainID int64) ([]store.SubscriptionChain, error) {
	all, err := c.store.ListAllSubscriptionChains(ctx)
	if err != nil {
		return nil, err
	}
	var out []store.SubscriptionChain
	for _, b := range all {
		if b.ChainID == chainID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (c *chainServiceAdapter) rollbackDeletedChain(ctx context.Context, prev *store.Chain, bindings []store.SubscriptionChain) error {
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.effectiveRevertTimeout())
	defer cancel()
	if err := c.store.RestoreChainWithBindings(revertCtx, prev, bindings); err != nil {
		return fmt.Errorf("restore deleted chain: %w", err)
	}
	if err := c.syncer.ReconcileCluster(revertCtx); err != nil {
		return fmt.Errorf("reconcile rollback: %w", err)
	}
	return nil
}

func (c *chainServiceAdapter) ProbeChain(ctx context.Context, actor string, id int64, probeURL string) (*server.ChainProbeResult, error) {
	if c.syncer == nil {
		return nil, errors.New("chain probe syncer is not configured")
	}
	ch, err := c.store.GetChainByID(ctx, id)
	if err != nil {
		return nil, err
	}
	nodes, err := c.loadValidatedHopNodes(ctx, ch, true)
	if err != nil {
		return nil, err
	}

	res := &server.ChainProbeResult{
		ChainID: ch.ID,
		OK:      true,
		Hops:    make([]server.ChainHopProbeResult, 0, max(0, len(ch.Hops)-1)),
	}
	c.probeTransitEdges(ctx, ch, nodes, res)
	if err := c.probeChainGateway(ctx, ch, nodes[len(nodes)-1], probeURL, res); err != nil {
		return nil, err
	}

	c.recordAudit(ctx, actor, "chain.probe", id, map[string]any{
		"ok":          res.OK,
		"egress_mode": ch.EgressMode,
		"hop_count":   len(ch.Hops),
	})
	return res, nil
}

func (c *chainServiceAdapter) probeTransitEdges(ctx context.Context, ch *store.Chain, nodes []store.Node, res *server.ChainProbeResult) {
	for i := 0; i < len(ch.Hops)-1; i++ {
		from := nodes[i]
		to := nodes[i+1]
		tf := strings.ToLower(strings.TrimSpace(ch.Hops[i+1].TransitFamily))
		if tf == "" {
			tf = xray.TransitFamilyIPv4
		}
		edge := c.probeSingleTransitEdge(ctx, ch.Hops[i+1].HopOrder, from, to, tf)
		if !edge.OK {
			res.OK = false
			if res.Error == "" && edge.Error != "" {
				res.Error = edge.Error
			}
		}
		res.Hops = append(res.Hops, edge)
	}
}

func (c *chainServiceAdapter) probeSingleTransitEdge(ctx context.Context, hopOrder int, from, to store.Node, tf string) server.ChainHopProbeResult {
	port := to.TransitPort
	if port <= 0 {
		port = xray.DefaultTransitPort
	}
	edge := server.ChainHopProbeResult{
		HopOrder:      hopOrder,
		FromNodeID:    from.ID,
		FromNodeName:  from.Name,
		ToNodeID:      to.ID,
		ToNodeName:    to.Name,
		TransitFamily: tf,
	}
	if tf == xray.TransitFamilyWG0 {
		edge.Target = net.JoinHostPort(to.WGIP, strconv.Itoa(port))
		if strings.TrimSpace(to.WGIP) == "" {
			edge.OK = false
			edge.Error = fmt.Sprintf("node %q has no wg_ip for wg0 transit", to.Name)
			return edge
		}
		edge.OK = true
		edge.Skipped = true
		return edge
	}

	targetIP := strings.TrimSpace(to.PublicIPv4)
	if tf == xray.TransitFamilyIPv6 {
		targetIP = strings.TrimSpace(to.PublicIPv6)
	}
	edge.Target = net.JoinHostPort(targetIP, strconv.Itoa(port))
	if targetIP == "" {
		edge.OK = false
		edge.Error = fmt.Sprintf("node %q has no %s address for transit", to.Name, tf)
		return edge
	}

	resp, err := c.syncer.ProbeTransitEdge(ctx, from, targetIP, port, strings.TrimSpace(to.RealitySNI))
	if err != nil {
		edge.OK = false
		edge.Error = sanitizeShortError(err.Error())
		return edge
	}
	edge.OK = resp.OK
	edge.RTTMs = resp.RTTMs
	edge.Error = sanitizeShortError(resp.Error)
	return edge
}

func (c *chainServiceAdapter) probeChainGateway(ctx context.Context, ch *store.Chain, finalNode store.Node, probeURL string, res *server.ChainProbeResult) error {
	if ch.EgressMode != xray.ChainModeGateway {
		return nil
	}
	if ch.GatewayID == nil || *ch.GatewayID <= 0 {
		return fmt.Errorf("%w: gateway_id > 0 is required for gateway chain probe", store.ErrInvalidInput)
	}
	gw, err := c.store.GetExternalGatewayByID(ctx, *ch.GatewayID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *ch.GatewayID)
		}
		return err
	}
	gwRes, _, pErr := probeGatewayThroughNode(
		ctx, c.store, c.cipher, c.syncer, c.resolveIPs, gw,
		finalNode.ID, effectiveProbeURL(probeURL, c.defaultProbeURL),
		c.effectiveProbeTimeout(), fmt.Sprintf("egress-c%d", ch.ID), c.currentTime(),
	)
	if pErr != nil {
		if errors.Is(pErr, store.ErrInvalidInput) || isGatewayConfigErr(pErr) {
			return pErr
		}
		failed := upstream.ProbeResult{
			OK:       false,
			Error:    sanitizeShortError(pErr.Error()),
			ProbedAt: c.currentTime(),
		}
		res.GatewayProbe = &failed
		res.OK = false
		if res.Error == "" {
			res.Error = failed.Error
		}
		return nil
	}
	_ = c.store.UpdateExternalGatewayProbe(ctx, gw.ID, gwRes.OK, gwRes.RTTMs, gwRes.EgressIP, gwRes.ProbedAt, gwRes.Error)
	res.GatewayProbe = &gwRes
	if !gwRes.OK {
		res.OK = false
		if res.Error == "" {
			res.Error = gwRes.Error
		}
	}
	return nil
}

func (c *chainServiceAdapter) prepareAndValidateChain(ctx context.Context, chain *store.Chain) error {
	if chain == nil {
		return fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	if len(chain.Hops) < 1 || len(chain.Hops) > 4 {
		return fmt.Errorf("%w: hops must contain between 1 and 4 entries", store.ErrInvalidInput)
	}
	if err := c.validateChainGateway(ctx, chain); err != nil {
		return err
	}
	nodes, err := c.loadValidatedHopNodes(ctx, chain, chain.Enabled)
	if err != nil {
		return err
	}
	for i := range chain.Hops {
		if err := ensureHopTransitConfig(&chain.Hops[i], nodes, i, chain.Enabled); err != nil {
			return err
		}
	}
	return nil
}

func (c *chainServiceAdapter) validateChainGateway(ctx context.Context, chain *store.Chain) error {
	if chain.EgressMode != xray.ChainModeGateway {
		return nil
	}
	if chain.GatewayID == nil || *chain.GatewayID <= 0 {
		return fmt.Errorf("%w: gateway_id > 0 is required when egress_mode is 'gateway'", store.ErrInvalidInput)
	}
	if _, err := c.store.GetExternalGatewayByID(ctx, *chain.GatewayID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *chain.GatewayID)
		}
		return err
	}
	return nil
}

func (c *chainServiceAdapter) loadValidatedHopNodes(ctx context.Context, chain *store.Chain, requireEnabled bool) ([]store.Node, error) {
	nodes := make([]store.Node, len(chain.Hops))
	seen := make(map[int64]bool, len(chain.Hops))
	for i, h := range chain.Hops {
		if h.HopOrder != i {
			return nil, fmt.Errorf("%w: hops must have contiguous hop_order 0..%d", store.ErrInvalidInput, len(chain.Hops)-1)
		}
		if seen[h.NodeID] {
			return nil, fmt.Errorf("%w: duplicate node_id %d in chain hops", store.ErrInvalidInput, h.NodeID)
		}
		seen[h.NodeID] = true

		n, err := c.store.GetNodeByID(ctx, h.NodeID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, fmt.Errorf("%w: hop %d references unknown node %d", store.ErrInvalidInput, h.HopOrder, h.NodeID)
			}
			return nil, err
		}
		if requireEnabled && !n.Enabled {
			return nil, fmt.Errorf("%w: hop %d node %q is disabled", store.ErrInvalidInput, h.HopOrder, n.Name)
		}
		nodes[i] = *n
	}
	return nodes, nil
}

func ensureHopTransitConfig(hop *store.ChainHop, nodes []store.Node, idx int, requireEnabled bool) error {
	tf := strings.ToLower(strings.TrimSpace(hop.TransitFamily))
	if tf == "" {
		tf = xray.TransitFamilyIPv4
	}
	hop.TransitFamily = tf
	if idx == 0 {
		hop.TransitUUID = ""
		return nil
	}
	if requireEnabled {
		if err := validateTransitFamilyNodes(nodes[idx], tf); err != nil {
			return err
		}
	}
	if strings.TrimSpace(hop.TransitUUID) == "" {
		tuuid, err := generateUUIDv4()
		if err != nil {
			return fmt.Errorf("generate hop transit_uuid: %w", err)
		}
		hop.TransitUUID = tuuid
	}
	return nil
}

func validateTransitFamilyNodes(to store.Node, tf string) error {
	switch tf {
	case xray.TransitFamilyIPv4:
		if strings.TrimSpace(to.PublicIPv4) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv4 for ipv4 transit", store.ErrInvalidInput, to.Name)
		}
	case xray.TransitFamilyIPv6:
		if strings.TrimSpace(to.PublicIPv6) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv6 for ipv6 transit", store.ErrInvalidInput, to.Name)
		}
	case xray.TransitFamilyWG0:
		if strings.TrimSpace(to.WGIP) == "" {
			return fmt.Errorf("%w: hop node %q requires wg_ip for wg0 transit", store.ErrInvalidInput, to.Name)
		}
	default:
		return fmt.Errorf("%w: unsupported transit_family %q", store.ErrInvalidInput, tf)
	}
	return nil
}

func (c *chainServiceAdapter) lockReconcile() func() {
	if c.reconcileMu == nil {
		return func() {}
	}
	c.reconcileMu.Lock()
	return c.reconcileMu.Unlock
}

func (c *chainServiceAdapter) currentTime() time.Time {
	if c.now != nil {
		return c.now().UTC()
	}
	return time.Now().UTC()
}

func (c *chainServiceAdapter) effectiveProbeTimeout() time.Duration {
	if c.probeTimeout > 0 && c.probeTimeout <= upstream.MaxProbeTimeout {
		return c.probeTimeout
	}
	return upstream.DefaultProbeTimeout
}

func (c *chainServiceAdapter) effectiveRevertTimeout() time.Duration {
	if c.revertTimeout > 0 {
		return c.revertTimeout
	}
	return upstream.DefaultRevertTimeout
}

func (c *chainServiceAdapter) recordAudit(ctx context.Context, actor, action string, targetID int64, meta map[string]any) {
	if c.audit == nil {
		return
	}
	_ = c.audit.Record(ctx, actor, action, "chain", strconv.FormatInt(targetID, 10), meta)
}

func parseAndValidateGateway(
	ctx context.Context,
	st *store.Store,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
	rawConfig string,
) (*upstream.ParsedUpstream, error) {
	valOpts, err := buildGatewayValidateOpts(ctx, st, resolveIPs)
	if err != nil {
		return nil, err
	}
	return upstream.ParseAndValidate(rawConfig, valOpts)
}

func buildGatewayValidateOpts(
	ctx context.Context,
	st *store.Store,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
) (upstream.ValidateOptions, error) {
	clusterIPs, err := collectClusterIPs(ctx, st)
	if err != nil {
		return upstream.ValidateOptions{}, err
	}
	opts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
	if resolveIPs != nil {
		opts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return resolveIPs(ctx, host)
		}
	}
	return opts, nil
}

func probeGatewayThroughNode(
	ctx context.Context,
	st *store.Store,
	cipher auth.Cipher,
	syncer *clustersync.ClusterSyncer,
	resolveIPs func(context.Context, string) ([]netip.Addr, error),
	gw *store.ExternalGateway,
	nodeID int64,
	probeURL string,
	timeout time.Duration,
	outboundTag string,
	now time.Time,
) (upstream.ProbeResult, string, error) {
	if cipher == nil {
		return upstream.ProbeResult{}, "", fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	valOpts, err := buildGatewayValidateOpts(ctx, st, resolveIPs)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	validURL, err := upstream.ValidateProbeURL(probeURL, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	plainCfg, err := cipher.DecryptString(gw.ConfigEnc)
	if err != nil {
		return upstream.ProbeResult{}, "", fmt.Errorf("decrypt external gateway %d: %w", gw.ID, err)
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	outboundJSON, err := parsed.BuildXrayOutbound(outboundTag)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := syncer.ProbeUpstreamOnNode(probeCtx, nodeID, outboundJSON, validURL, timeout)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	res := upstream.ProbeResult{
		OK:       resp.OK,
		RTTMs:    max(resp.RTTMs, 0),
		EgressIP: sanitizeProbeEgressIP(resp.EgressIP),
		Error:    sanitizeShortError(resp.Error),
		ProbedAt: now,
	}
	if !res.OK && res.Error == "" {
		res.Error = "probe reported failure"
	}
	return res, validURL, nil
}

func encryptAndSummarizeGateway(cipher auth.Cipher, parsed *upstream.ParsedUpstream) (string, string, error) {
	if cipher == nil {
		return "", "", fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	enc, err := cipher.EncryptString(parsed.NormalizedConfig)
	if err != nil {
		return "", "", fmt.Errorf("encrypt gateway config: %w", err)
	}
	summaryBytes, err := json.Marshal(parsed.Summary)
	if err != nil {
		return "", "", fmt.Errorf("serialize gateway summary: %w", err)
	}
	return enc, string(summaryBytes), nil
}

func resolveGatewayName(raw string, parsed *upstream.ParsedUpstream) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" && parsed != nil {
		name = strings.TrimSpace(parsed.Name)
	}
	if name == "" && parsed != nil {
		name = parsed.Protocol + "-" + parsed.Summary.Host
	}
	return normalizeGatewayName(name)
}

func normalizeGatewayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > upstream.MaxNameRunes || hasASCIIControlChars(name) {
		return "", fmt.Errorf("%w: invalid gateway name", store.ErrInvalidInput)
	}
	return name, nil
}

func hasASCIIControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func effectiveProbeURL(probeURL, fallback string) string {
	if trimmed := strings.TrimSpace(probeURL); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(fallback)
}

func gatewayAuditMeta(name string, summary upstream.Summary) map[string]any {
	meta := map[string]any{
		"name":     name,
		"protocol": summary.Protocol,
		"host":     summary.Host,
		"port":     summary.Port,
	}
	if summary.Transport != "" {
		meta["transport"] = summary.Transport
	}
	if summary.Security != "" {
		meta["security"] = summary.Security
	}
	if summary.SNI != "" {
		meta["sni"] = summary.SNI
	}
	return meta
}

func chainAuditMeta(ch *store.Chain) map[string]any {
	if ch == nil {
		return nil
	}
	meta := map[string]any{
		"name":        ch.Name,
		"egress_mode": ch.EgressMode,
		"entry_port":  ch.EntryPort,
		"enabled":     ch.Enabled,
		"hop_count":   len(ch.Hops),
	}
	if ch.GatewayID != nil {
		meta["gateway_id"] = *ch.GatewayID
	}
	return meta
}

func sanitizeProbeEgressIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return ""
	}
	return addr.Unmap().String()
}

func sanitizeShortError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(trimmed), 256))
	count := 0
	for _, r := range trimmed {
		if count >= 256 {
			break
		}
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
		count++
	}
	return strings.TrimSpace(b.String())
}

func isGatewayConfigErr(err error) bool {
	return errors.Is(err, upstream.ErrInvalidConfig) ||
		errors.Is(err, upstream.ErrUnsupportedProtocol) ||
		errors.Is(err, upstream.ErrForbiddenAddress) ||
		errors.Is(err, upstream.ErrClusterIPForbidden) ||
		errors.Is(err, upstream.ErrNestedProxyChain) ||
		errors.Is(err, upstream.ErrInvalidCredentials) ||
		errors.Is(err, upstream.ErrInvalidPort) ||
		errors.Is(err, upstream.ErrInvalidTag)
}
