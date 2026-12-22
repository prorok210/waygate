package main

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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

const (
	postCommitSyncTimeout  = 60 * time.Second
	postCommitAuditTimeout = 10 * time.Second
)

func detachedTimeoutContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

type gatewayServiceAdapter struct {
	store            *store.Store
	cipher           auth.Cipher
	syncer           *clustersync.ClusterSyncer
	audit            *auth.AuditLogger
	resolveIPs       func(context.Context, string) ([]netip.Addr, error)
	defaultProbeURL  string
	probeTimeout     time.Duration
	now              func() time.Time
	reconcileMu      *sync.Mutex
	onPendingChanged func()
}

func (g *gatewayServiceAdapter) notifyPendingChanged() {
	if g != nil && g.onPendingChanged != nil {
		g.onPendingChanged()
	}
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

type parsedGatewayUpdate struct {
	hasName   bool
	cleanName string
	parsed    *upstream.ParsedUpstream
	enc       string
	sumJSON   string
}

func (g *gatewayServiceAdapter) parseGatewayUpdateRequest(ctx context.Context, req server.UpdateGatewayRequest) (parsedGatewayUpdate, error) {
	var out parsedGatewayUpdate
	if req.Name != nil {
		n, nErr := normalizeGatewayName(*req.Name)
		if nErr != nil {
			return out, nErr
		}
		out.cleanName = n
		out.hasName = true
	}
	if req.RawConfig != nil {
		p, err := parseAndValidateGateway(ctx, g.store, g.resolveIPs, *req.RawConfig)
		if err != nil {
			return out, err
		}
		e, sJSON, err := encryptAndSummarizeGateway(g.cipher, p)
		if err != nil {
			return out, err
		}
		out.parsed = p
		out.enc = e
		out.sumJSON = sJSON
	}
	return out, nil
}

func (g *gatewayServiceAdapter) UpdateGateway(ctx context.Context, actor string, id int64, req server.UpdateGatewayRequest) (*store.ExternalGateway, error) {
	upd, err := g.parseGatewayUpdateRequest(ctx, req)
	if err != nil {
		return nil, err
	}

	unlock := g.lockReconcile()
	defer unlock()

	savedGW, needReconcile, err := g.commitValidatedGatewayUpdate(ctx, id, req.RawConfig != nil, upd)
	if err != nil {
		return nil, err
	}
	if needReconcile {
		g.notifyPendingChanged()
	}

	meta := map[string]any{"name": savedGW.Name, "protocol": savedGW.Protocol}
	if upd.parsed != nil {
		meta = gatewayAuditMeta(savedGW.Name, upd.parsed.Summary)
	}
	g.recordAudit(ctx, actor, "gateway.update", id, meta)
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return g.store.GetExternalGatewayByID(readCtx, id)
}

func (g *gatewayServiceAdapter) commitValidatedGatewayUpdate(
	ctx context.Context,
	id int64,
	hasRawConfig bool,
	upd parsedGatewayUpdate,
) (*store.ExternalGateway, bool, error) {
	var (
		savedGW       *store.ExternalGateway
		needReconcile bool
	)
	err := g.store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
		snap, err := ttx.LoadSnapshot(txCtx)
		if err != nil {
			return err
		}
		gw, ok := findGatewayInSnapshot(snap.Gateways, id)
		if !ok {
			return store.ErrNotFound
		}
		if upd.hasName {
			gw.Name = upd.cleanName
		}
		if upd.parsed != nil {
			gw.Protocol = upd.parsed.Protocol
			gw.ConfigEnc = upd.enc
			gw.SummaryJSON = upd.sumJSON
		}
		needReconcile = hasRawConfig && g.syncer != nil && snapshotHasEnabledChainUsingGateway(snap.Chains, id)
		if needReconcile {
			candSnap := cloneSnapshotWithGateway(snap, gw)
			valCtx, cancelVal := detachedTimeoutContext(txCtx, postCommitSyncTimeout)
			valErr := g.syncer.ValidateClusterSnapshot(valCtx, candSnap)
			cancelVal()
			if valErr != nil {
				return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, valErr)
			}
		}
		if err := ttx.UpdateExternalGateway(txCtx, &gw); err != nil {
			return err
		}
		savedGW = &gw
		return nil
	})
	return savedGW, needReconcile, err
}

func findGatewayInSnapshot(gateways []store.ExternalGateway, id int64) (store.ExternalGateway, bool) {
	for _, gw := range gateways {
		if gw.ID == id {
			return gw, true
		}
	}
	return store.ExternalGateway{}, false
}

func snapshotHasEnabledChainUsingGateway(chains []store.Chain, gwID int64) bool {
	for i := range chains {
		ch := &chains[i]
		if !ch.Enabled {
			continue
		}
		if ch.GatewayID != nil && *ch.GatewayID == gwID {
			return true
		}
		for _, h := range ch.Hops {
			if h.IsGateway() && h.GatewayIDValue() == gwID {
				return true
			}
		}
	}
	return false
}

func cloneSnapshotWithGateway(snap *store.ClusterSnapshot, updated store.ExternalGateway) *store.ClusterSnapshot {
	cp := *snap
	cp.Gateways = make([]store.ExternalGateway, len(snap.Gateways))
	for i, gw := range snap.Gateways {
		if gw.ID == updated.ID {
			cp.Gateways[i] = updated
		} else {
			cp.Gateways[i] = gw
		}
	}
	return &cp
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

func (g *gatewayServiceAdapter) ProbeRawGateway(ctx context.Context, actor, rawConfig string, nodeID int64, probeURL string) (upstream.ProbeResult, error) {
	if g.syncer == nil {
		return upstream.ProbeResult{}, errors.New("gateway probe syncer is not configured")
	}
	valOpts, err := buildGatewayValidateOpts(ctx, g.store, g.resolveIPs)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	parsed, err := upstream.ParseAndValidate(rawConfig, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	res, validURL, err := probeParsedGatewayThroughNode(ctx, g.syncer, parsed, valOpts, nodeID, effectiveProbeURL(probeURL, g.defaultProbeURL), g.effectiveProbeTimeout(), "egress-gw-preview", g.currentTime())
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	g.recordAuditTarget(ctx, actor, "gateway.probe_raw", "", map[string]any{
		"protocol":  parsed.Summary.Protocol,
		"host":      parsed.Summary.Host,
		"port":      parsed.Summary.Port,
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

func (g *gatewayServiceAdapter) recordAudit(ctx context.Context, actor, action string, targetID int64, meta map[string]any) {
	g.recordAuditTarget(ctx, actor, action, strconv.FormatInt(targetID, 10), meta)
}

func (g *gatewayServiceAdapter) recordAuditTarget(ctx context.Context, actor, action, target string, meta map[string]any) {
	if g.audit == nil {
		return
	}
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = g.audit.Record(auditCtx, actor, action, "gateway", target, meta)
}

type chainServiceAdapter struct {
	store                      *store.Store
	cipher                     auth.Cipher
	syncer                     *clustersync.ClusterSyncer
	audit                      *auth.AuditLogger
	resolveIPs                 func(context.Context, string) ([]netip.Addr, error)
	defaultProbeURL            string
	defaultTransitPayloadURL   string
	defaultTransitPayloadBytes int
	probeTimeout               time.Duration
	revertTimeout              time.Duration
	now                        func() time.Time
	reconcileMu                *sync.Mutex
	onChainsChanged            func(context.Context)
	onPendingChanged           func()
}

func (c *chainServiceAdapter) notifyPendingChanged() {
	if c != nil && c.onPendingChanged != nil {
		c.onPendingChanged()
	}
}

func (c *chainServiceAdapter) notifyChainsChanged(ctx context.Context) {
	if c == nil || c.onChainsChanged == nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.effectiveRevertTimeout())
	defer cancel()
	c.onChainsChanged(notifyCtx)
}

func (c *chainServiceAdapter) CreateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error) {
	if chain == nil {
		return nil, fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	unlock := c.lockReconcile()
	defer unlock()

	if err := c.store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
		snap, err := ttx.LoadSnapshot(txCtx)
		if err != nil {
			return err
		}
		if err := prepareAndValidateChainWithSnapshot(snap, chain, nil); err != nil {
			return err
		}
		if chain.Enabled && c.syncer != nil {
			candSnap := cloneSnapshotWithCreatedChain(snap, *chain)
			valCtx, cancelVal := detachedTimeoutContext(txCtx, postCommitSyncTimeout)
			valErr := c.syncer.ValidateClusterSnapshot(valCtx, candSnap)
			cancelVal()
			if valErr != nil {
				return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, valErr)
			}
		}
		return ttx.CreateChain(txCtx, chain)
	}); err != nil {
		return nil, err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.create", chain.ID, chainAuditMeta(chain))
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return c.store.GetChainByID(readCtx, chain.ID)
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

	if err := c.store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
		snap, err := ttx.LoadSnapshot(txCtx)
		if err != nil {
			return err
		}
		prev, ok := findChainInSnapshot(snap.Chains, chain.ID)
		if !ok {
			return store.ErrNotFound
		}
		if err := prepareAndValidateChainWithSnapshot(snap, chain, &prev); err != nil {
			return err
		}
		uuidPlan, err := planChainUUIDReallocationsFromSnapshot(snap, chain)
		if err != nil {
			return err
		}
		if (prev.Enabled || chain.Enabled) && c.syncer != nil {
			candSnap := cloneSnapshotWithUpdatedChain(snap, *chain, uuidPlan)
			valCtx, cancelVal := detachedTimeoutContext(txCtx, postCommitSyncTimeout)
			valErr := c.syncer.ValidateClusterSnapshot(valCtx, candSnap)
			cancelVal()
			if valErr != nil {
				return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, valErr)
			}
		}
		return ttx.UpdateChainWithBindings(txCtx, chain, toStoreBindingUpdates(uuidPlan))
	}); err != nil {
		return nil, err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.update", chain.ID, chainAuditMeta(chain))
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return c.store.GetChainByID(readCtx, chain.ID)
}

func findChainInSnapshot(chains []store.Chain, id int64) (store.Chain, bool) {
	for i := range chains {
		if chains[i].ID == id {
			return chains[i], true
		}
	}
	return store.Chain{}, false
}

func cloneSnapshotWithCreatedChain(snap *store.ClusterSnapshot, cand store.Chain) *store.ClusterSnapshot {
	cp := *snap
	cand.ID = nextCandidateChainID(0, snap.Chains)
	cp.Chains = make([]store.Chain, 0, len(snap.Chains)+1)
	cp.Chains = append(cp.Chains, snap.Chains...)
	cp.Chains = append(cp.Chains, cand)
	return &cp
}

func cloneSnapshotWithUpdatedChain(snap *store.ClusterSnapshot, updated store.Chain, plan []subscriptionBindingChange) *store.ClusterSnapshot {
	cp := *snap
	cp.Chains = make([]store.Chain, len(snap.Chains))
	for i := range snap.Chains {
		if snap.Chains[i].ID == updated.ID {
			cp.Chains[i] = updated
		} else {
			cp.Chains[i] = snap.Chains[i]
		}
	}
	if len(plan) == 0 {
		return &cp
	}
	replacedBySub := make(map[int64][]store.SubscriptionChain, len(plan))
	for _, ch := range plan {
		replacedBySub[ch.subID] = ch.nextBindings
	}
	nextBindings := make([]store.SubscriptionChain, 0, len(snap.SubscriptionChains))
	emitted := make(map[int64]bool, len(plan))
	for _, sc := range snap.SubscriptionChains {
		if repl, ok := replacedBySub[sc.SubscriptionID]; ok {
			if !emitted[sc.SubscriptionID] {
				nextBindings = append(nextBindings, repl...)
				emitted[sc.SubscriptionID] = true
			}
			continue
		}
		nextBindings = append(nextBindings, sc)
	}
	cp.SubscriptionChains = nextBindings
	return &cp
}

func cloneSnapshotWithoutChain(snap *store.ClusterSnapshot, chainID int64) *store.ClusterSnapshot {
	cp := *snap
	cp.Chains = make([]store.Chain, 0, len(snap.Chains))
	for i := range snap.Chains {
		if snap.Chains[i].ID != chainID {
			cp.Chains = append(cp.Chains, snap.Chains[i])
		}
	}
	cp.SubscriptionChains = make([]store.SubscriptionChain, 0, len(snap.SubscriptionChains))
	for _, sc := range snap.SubscriptionChains {
		if sc.ChainID != chainID {
			cp.SubscriptionChains = append(cp.SubscriptionChains, sc)
		}
	}
	return &cp
}

func toStoreBindingUpdates(plan []subscriptionBindingChange) []store.SubscriptionBindingsUpdate {
	if len(plan) == 0 {
		return nil
	}
	out := make([]store.SubscriptionBindingsUpdate, len(plan))
	for i, ch := range plan {
		out[i] = store.SubscriptionBindingsUpdate{
			SubscriptionID: ch.subID,
			Bindings:       ch.nextBindings,
		}
	}
	return out
}

type chainEntryPortKey struct {
	nodeID int64
	bucket string
}

type subscriptionBindingChange struct {
	subID        int64
	origBindings []store.SubscriptionChain
	nextBindings []store.SubscriptionChain
}

func resolveAdapterTerminatingNodeID(c *store.Chain, nodeByID map[int64]store.Node) int64 {
	if c == nil || len(c.Hops) == 0 {
		return 0
	}
	hops := append([]store.ChainHop(nil), c.Hops...)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	for _, h := range hops {
		if !h.IsNode() || h.NodeID == nil || *h.NodeID <= 0 {
			continue
		}
		if nodeByID != nil {
			if n, ok := nodeByID[*h.NodeID]; ok && strings.EqualFold(strings.TrimSpace(n.CoreType), core.CoreTypeHAProxy) {
				continue
			}
		}
		return *h.NodeID
	}
	if hops[0].IsNode() && hops[0].NodeID != nil {
		return *hops[0].NodeID
	}
	return 0
}

func adapterChainEntryPortKey(c *store.Chain, nodeByID map[int64]store.Node) (chainEntryPortKey, bool) {
	termNodeID := resolveAdapterTerminatingNodeID(c, nodeByID)
	if termNodeID <= 0 {
		return chainEntryPortKey{}, false
	}
	if tag := strings.TrimSpace(c.ClientInboundTag); tag != "" {
		return chainEntryPortKey{nodeID: termNodeID, bucket: "tag:" + tag}, true
	}
	port := c.EntryPort
	if port == 0 {
		port = xray.DefaultPublicPort
	}
	return chainEntryPortKey{nodeID: termNodeID, bucket: "port:" + strconv.Itoa(port)}, true
}

func planChainUUIDReallocationsFromSnapshot(snap *store.ClusterSnapshot, updated *store.Chain) ([]subscriptionBindingChange, error) {
	nodeByID := make(map[int64]store.Node, len(snap.Nodes))
	for _, n := range snap.Nodes {
		nodeByID[n.ID] = n
	}

	targetKey, ok := adapterChainEntryPortKey(updated, nodeByID)
	if !ok {
		return nil, nil
	}

	samePortOthers := findOtherChainsOnEntryPort(snap.Chains, updated.ID, targetKey, nodeByID)
	bindingsBySub, usedUUIDs, updatedBindings := partitionBindingsForCollisionCheck(snap.SubscriptionChains, samePortOthers, updated.ID)
	if len(updatedBindings) == 0 {
		return nil, nil
	}
	return buildUUIDReallocationPlan(updated.ID, bindingsBySub, usedUUIDs, updatedBindings)
}

func findOtherChainsOnEntryPort(allChains []store.Chain, excludeID int64, targetKey chainEntryPortKey, nodeByID map[int64]store.Node) map[int64]bool {
	samePortOthers := make(map[int64]bool)
	for i := range allChains {
		ch := &allChains[i]
		if ch.ID == excludeID {
			continue
		}
		if k, ok := adapterChainEntryPortKey(ch, nodeByID); ok && k == targetKey {
			samePortOthers[ch.ID] = true
		}
	}
	return samePortOthers
}

func partitionBindingsForCollisionCheck(
	allBindings []store.SubscriptionChain,
	samePortOthers map[int64]bool,
	updatedChainID int64,
) (map[int64][]store.SubscriptionChain, map[string]bool, []store.SubscriptionChain) {
	bindingsBySub := make(map[int64][]store.SubscriptionChain)
	usedUUIDs := make(map[string]bool)
	var updatedBindings []store.SubscriptionChain
	for _, b := range allBindings {
		bindingsBySub[b.SubscriptionID] = append(bindingsBySub[b.SubscriptionID], b)
		if samePortOthers[b.ChainID] {
			usedUUIDs[b.ClientUUID] = true
		}
		if b.ChainID == updatedChainID {
			updatedBindings = append(updatedBindings, b)
		}
	}
	return bindingsBySub, usedUUIDs, updatedBindings
}

func buildUUIDReallocationPlan(
	updatedChainID int64,
	bindingsBySub map[int64][]store.SubscriptionChain,
	usedUUIDs map[string]bool,
	updatedBindings []store.SubscriptionChain,
) ([]subscriptionBindingChange, error) {
	var plan []subscriptionBindingChange
	for _, b := range updatedBindings {
		if !usedUUIDs[b.ClientUUID] {
			usedUUIDs[b.ClientUUID] = true
			continue
		}
		fresh, err := allocateUniqueBindingUUID(usedUUIDs)
		if err != nil {
			return nil, fmt.Errorf("reallocate client_uuid for chain %d subscription %d: %w", updatedChainID, b.SubscriptionID, err)
		}
		usedUUIDs[fresh] = true
		orig := cloneSubscriptionBindings(bindingsBySub[b.SubscriptionID])
		next := replaceChainBindingUUID(bindingsBySub[b.SubscriptionID], updatedChainID, fresh)
		plan = append(plan, subscriptionBindingChange{
			subID:        b.SubscriptionID,
			origBindings: orig,
			nextBindings: next,
		})
	}
	return plan, nil
}

func replaceChainBindingUUID(in []store.SubscriptionChain, chainID int64, newUUID string) []store.SubscriptionChain {
	next := cloneSubscriptionBindings(in)
	for i := range next {
		if next[i].ChainID == chainID {
			next[i].ClientUUID = newUUID
			break
		}
	}
	return next
}

func allocateUniqueBindingUUID(used map[string]bool) (string, error) {
	for i := 0; i < 8; i++ {
		fresh, err := generateUUIDv4()
		if err != nil {
			return "", err
		}
		if !used[fresh] {
			return fresh, nil
		}
	}
	return "", errors.New("failed to allocate unique client_uuid")
}

func cloneSubscriptionBindings(in []store.SubscriptionChain) []store.SubscriptionChain {
	out := make([]store.SubscriptionChain, len(in))
	copy(out, in)
	return out
}

func (c *chainServiceAdapter) DeleteChain(ctx context.Context, actor string, id int64) error {
	unlock := c.lockReconcile()
	defer unlock()

	var deletedPrev *store.Chain
	if err := c.store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
		snap, err := ttx.LoadSnapshot(txCtx)
		if err != nil {
			return err
		}
		prev, ok := findChainInSnapshot(snap.Chains, id)
		if !ok {
			return store.ErrNotFound
		}
		if prev.Enabled && c.syncer != nil {
			candSnap := cloneSnapshotWithoutChain(snap, id)
			valCtx, cancelVal := detachedTimeoutContext(txCtx, postCommitSyncTimeout)
			valErr := c.syncer.ValidateClusterSnapshot(valCtx, candSnap)
			cancelVal()
			if valErr != nil {
				return fmt.Errorf("%w: %w", server.ErrChainReconcileFailed, valErr)
			}
		}
		if err := ttx.DeleteChain(txCtx, id); err != nil {
			return err
		}
		deletedPrev = &prev
		return nil
	}); err != nil {
		return err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.delete", id, chainAuditMeta(deletedPrev))
	return nil
}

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

func (c *chainServiceAdapter) ProbeChain(ctx context.Context, actor string, id int64, probeURL string) (*server.ChainProbeResult, error) {
	return c.ProbeChainWithOptions(ctx, actor, id, server.ChainProbeOptions{ProbeURL: probeURL})
}

func (c *chainServiceAdapter) ProbeChainWithOptions(ctx context.Context, actor string, id int64, opts server.ChainProbeOptions) (*server.ChainProbeResult, error) {
	if c.syncer == nil {
		return nil, errors.New("chain probe syncer is not configured")
	}
	ch, err := c.store.GetChainByID(ctx, id)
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

	res := &server.ChainProbeResult{
		ChainID:      ch.ID,
		OK:           true,
		PayloadProbe: payloadOpts.enabled,
		PayloadBytes: payloadOpts.payloadBytes,
		Hops:         make([]server.ChainHopProbeResult, 0, max(0, len(resolved)-1)),
	}

	anchorNode, pendingGWs, gwSegmentFailed := c.probeStepwiseTransitions(ctx, ch.EntryPort, ch.ClientInboundTag, resolved, upCtx.validURL, payloadOpts, res)
	if ch.EgressMode == xray.ChainModeGateway && upCtx.egressGW != nil {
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

type chainPayloadProbeConfig struct {
	enabled      bool
	payloadBytes int
	payloadURL   string
}

func (c *chainServiceAdapter) resolveChainPayloadProbeOptions(ctx context.Context, opts server.ChainProbeOptions) (chainPayloadProbeConfig, error) {
	rawURL := strings.TrimSpace(opts.PayloadURL)
	enabled := opts.PayloadProbe || opts.PayloadBytes > 0 || rawURL != ""
	if !enabled {
		return chainPayloadProbeConfig{}, nil
	}
	payloadBytes := opts.PayloadBytes
	if payloadBytes == 0 {
		if c.defaultTransitPayloadBytes >= proto.MinTransitPayloadBytes && c.defaultTransitPayloadBytes <= proto.MaxTransitPayloadBytes {
			payloadBytes = c.defaultTransitPayloadBytes
		} else {
			payloadBytes = proto.DefaultTransitPayloadBytes
		}
	}
	if payloadBytes < proto.MinTransitPayloadBytes || payloadBytes > proto.MaxTransitPayloadBytes {
		return chainPayloadProbeConfig{}, fmt.Errorf("%w: payload_bytes must be between %d and %d", store.ErrInvalidInput, proto.MinTransitPayloadBytes, proto.MaxTransitPayloadBytes)
	}
	if rawURL == "" {
		rawURL = strings.TrimSpace(c.defaultTransitPayloadURL)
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

func (c *chainServiceAdapter) validateChainPayloadProbeURL(ctx context.Context, rawURL string) (string, error) {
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
	valOpts, err := buildGatewayValidateOpts(ctx, c.store, c.resolveIPs)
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

func (c *chainServiceAdapter) prepareChainProbeUpstream(
	ctx context.Context,
	ch *store.Chain,
	resolved []resolvedProbeHop,
	probeURL string,
) (chainProbeUpstreamContext, error) {
	if c.cipher == nil {
		return chainProbeUpstreamContext{}, fmt.Errorf("%w: encryption key is not configured", upstream.ErrInvalidConfig)
	}
	valOpts, err := buildGatewayValidateOpts(ctx, c.store, c.resolveIPs)
	if err != nil {
		return chainProbeUpstreamContext{}, err
	}
	validURL, err := upstream.ValidateProbeURL(effectiveProbeURL(probeURL, c.defaultProbeURL), valOpts)
	if err != nil {
		return chainProbeUpstreamContext{}, err
	}
	for i := range resolved {
		if !resolved[i].hop.IsGateway() {
			continue
		}
		tag := fmt.Sprintf("gw-c%d-h%d", ch.ID, resolved[i].hop.HopOrder)
		parsed, outboundJSON, dErr := decryptAndBuildGatewayOutbound(c.cipher, resolved[i].gw, tag, valOpts)
		if dErr != nil {
			return chainProbeUpstreamContext{}, dErr
		}
		resolved[i].parsed = parsed
		resolved[i].outboundJSON = outboundJSON
	}
	upCtx := chainProbeUpstreamContext{validURL: validURL}
	if ch.EgressMode == xray.ChainModeGateway {
		if ch.GatewayID == nil || *ch.GatewayID <= 0 {
			return chainProbeUpstreamContext{}, fmt.Errorf("%w: gateway_id > 0 is required for gateway chain probe", store.ErrInvalidInput)
		}
		gw, gErr := c.store.GetExternalGatewayByID(ctx, *ch.GatewayID)
		if gErr != nil {
			if errors.Is(gErr, store.ErrNotFound) {
				return chainProbeUpstreamContext{}, fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *ch.GatewayID)
			}
			return chainProbeUpstreamContext{}, gErr
		}
		_, outboundJSON, dErr := decryptAndBuildGatewayOutbound(c.cipher, *gw, fmt.Sprintf("egress-c%d", ch.ID), valOpts)
		if dErr != nil {
			return chainProbeUpstreamContext{}, dErr
		}
		upCtx.egressGW = gw
		upCtx.egressGWOutbound = outboundJSON
	}
	return upCtx, nil
}

func (c *chainServiceAdapter) loadResolvedProbeHops(ctx context.Context, ch *store.Chain) ([]resolvedProbeHop, bool, error) {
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
	needsUpstream := ch.EgressMode == xray.ChainModeGateway
	for i, h := range hops {
		if h.IsGateway() {
			needsUpstream = true
			gwID := h.GatewayIDValue()
			if gwID <= 0 {
				return nil, false, fmt.Errorf("%w: hop %d gateway_id > 0 is required", store.ErrInvalidInput, h.HopOrder)
			}
			gw, err := c.store.GetExternalGatewayByID(ctx, gwID)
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
		n, err := c.store.GetNodeByID(ctx, nodeID)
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
	plainCfg, err := cipher.DecryptString(gw.ConfigEnc)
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

func (c *chainServiceAdapter) probeStepwiseTransitions(
	ctx context.Context,
	entryPort int,
	clientInboundTag string,
	resolved []resolvedProbeHop,
	validURL string,
	payloadCfg chainPayloadProbeConfig,
	res *server.ChainProbeResult,
) (store.Node, []json.RawMessage, bool) {
	anchorNode := resolved[0].node
	var pendingGWs []json.RawMessage
	gwSegmentFailed := false

	for i := 0; i < len(resolved)-1; i++ {
		from := resolved[i]
		to := resolved[i+1]

		var edge server.ChainHopProbeResult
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

func recordProbeEdgeOutcome(res *server.ChainProbeResult, edge server.ChainHopProbeResult) {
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

func recordProbeFailure(res *server.ChainProbeResult, errMsg string) {
	if res.OK {
		res.OK = false
		res.Error = errMsg
		return
	}
	if res.Error == "" && errMsg != "" {
		res.Error = errMsg
	}
}

func (c *chainServiceAdapter) probeGatewayHopTransition(
	ctx context.Context,
	anchorNodeID int64,
	from resolvedProbeHop,
	to resolvedProbeHop,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	validURL string,
) (server.ChainHopProbeResult, bool) {
	edge := newTransitionProbeResult(to.hop.HopOrder, from, to, xray.TransitFamilyAuto)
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
	edge.ActiveFamily = xray.TransitFamilyAuto
	_ = c.store.UpdateExternalGatewayProbe(ctx, to.gw.ID, gwRes.OK, gwRes.RTTMs, gwRes.EgressIP, gwRes.ProbedAt, gwRes.Error)
	return edge, false
}

func (c *chainServiceAdapter) probeGatewayToNodeTransition(
	ctx context.Context,
	anchorNode store.Node,
	from resolvedProbeHop,
	to resolvedProbeHop,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	payloadCfg chainPayloadProbeConfig,
) server.ChainHopProbeResult {
	tf := normalizedNodeTransitFamily(to.hop.TransitFamily)
	switch {
	case tf == xray.TransitFamilyWG0:
		edge := newTransitionProbeResult(to.hop.HopOrder, from, to, tf)
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
		edge.Target = formatNodeTransitTargetForInbound(to.node, tf, to.hop.TransitInboundTag)
		edge.OK = false
		edge.Status = "failed"
		edge.Error = "wg0 transit cannot follow a gateway hop"
		return edge
	case gwSegmentFailed:
		edge := newTransitionProbeResult(to.hop.HopOrder, from, to, tf)
		edge.ViaGatewayID = probeInt64Ptr(from.gw.ID)
		edge.ViaGatewayName = from.gw.Name
		edge.Target = formatNodeTransitTargetForInbound(to.node, tf, to.hop.TransitInboundTag)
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

func (c *chainServiceAdapter) probeSingleTransitEdgeWithDialers(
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
) server.ChainHopProbeResult {
	isHAProxy := strings.EqualFold(strings.TrimSpace(anchorNode.CoreType), core.CoreTypeHAProxy)
	fbTag := strings.TrimSpace(to.hop.FallbackTransitInboundTag)
	if !isHAProxy && tf != xray.TransitFamilyWG0 && fbTag != "" {
		if xray.IsPreferTransitFamily(tf) {
			return c.probePreferWithFallbackInboundEdge(ctx, entryPort, clientInboundTag, hopOrder, anchorNode, from, to, tf, fbTag, dialers, payloadCfg)
		}
		return c.probeFallbackTransitInboundEdge(ctx, entryPort, clientInboundTag, hopOrder, anchorNode, from, to, tf, fbTag, dialers, payloadCfg)
	}
	if xray.IsPreferTransitFamily(tf) {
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

func (c *chainServiceAdapter) probeFallbackTransitInboundEdge(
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
) server.ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryTag := strings.TrimSpace(to.hop.TransitInboundTag)
	if desc, ok := resolveEffectiveTransitInboundDescriptor(&anchorNode, to.node, tf, primaryTag); ok && desc.Tag != "" {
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

func (c *chainServiceAdapter) probePreferWithFallbackInboundEdge(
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
) server.ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryFam := xray.PrimaryTransitFamily(tf)
	secondaryFam := xray.FallbackTransitFamily(tf)
	primaryTag := strings.TrimSpace(to.hop.TransitInboundTag)
	if desc, ok := resolveEffectiveTransitInboundDescriptor(&anchorNode, to.node, tf, primaryTag); ok && desc.Tag != "" {
		primaryTag = desc.Tag
	}
	primaryLabel := firstNonEmptyProbeLabel(primaryTag, "primary")

	primaryP := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, primaryFam, dialers, payloadCfg)
	primaryS := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, to.hop.TransitInboundTag, secondaryFam, dialers, payloadCfg)
	backup := c.probeConcreteTransitTarget(ctx, entryPort, clientInboundTag, anchorNode, to, fbTag, xray.TransitFamilyIPv4, dialers, payloadCfg)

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
		applyDegradedFallbackEdge(&edge, backup, xray.TransitFamilyIPv4, fbTag,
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

func assignPrimaryProbeOutcome(edge *server.ChainHopProbeResult, out transitProbeOutcome) {
	edge.PrimaryTarget = out.targetAddr
	edge.PrimaryOK = probeBoolPtr(out.ok)
	edge.PrimaryRTTMs = out.rttMs
	edge.PrimaryError = out.errMsg
	edge.PrimaryFailureStage = out.failureStage
	edge.PrimaryBytesRead = out.bytesRead
	edge.PrimaryPayloadStall = out.payloadStall
}

func assignFallbackProbeOutcome(edge *server.ChainHopProbeResult, out transitProbeOutcome) {
	edge.FallbackTarget = out.targetAddr
	edge.FallbackOK = probeBoolPtr(out.ok)
	edge.FallbackRTTMs = out.rttMs
	edge.FallbackError = out.errMsg
	edge.FallbackFailureStage = out.failureStage
	edge.FallbackBytesRead = out.bytesRead
	edge.FallbackPayloadStall = out.payloadStall
}

func applyHealthyPrimaryEdge(edge *server.ChainHopProbeResult, primary transitProbeOutcome, activeFam, activeInbound string) {
	edge.OK = true
	edge.Degraded = false
	edge.Status = "ok"
	edge.ActiveFamily = activeFam
	edge.ActiveTransitInboundTag = activeInbound
	edge.Target = primary.targetAddr
	edge.RTTMs = primary.rttMs
	edge.BytesRead = primary.bytesRead
}

func applyDegradedFallbackEdge(edge *server.ChainHopProbeResult, fb transitProbeOutcome, activeFam, activeInbound, errMsg string) {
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

func applyFailedPairEdge(edge *server.ChainHopProbeResult, primary, fallback transitProbeOutcome, errMsg string) {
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

func (c *chainServiceAdapter) probePreferTransitEdgeWithDialers(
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
) server.ChainHopProbeResult {
	edge := newTransitionProbeResult(hopOrder, from, to, tf)
	primaryFam := xray.PrimaryTransitFamily(tf)
	fallbackFam := xray.FallbackTransitFamily(tf)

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

func (c *chainServiceAdapter) probeConcreteTransitTarget(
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
	req, addr, resolveErr := resolveTransitProbeTarget(entryPort, clientInboundTag, anchorNode, to, inboundTag, concreteFamily, dialers)
	if resolveErr != "" {
		return transitProbeOutcome{targetAddr: addr, errMsg: resolveErr}
	}
	if payloadCfg.enabled && req.Mode != proto.TransitProbeModeTCP {
		req.PayloadBytes = payloadCfg.payloadBytes
		req.PayloadURL = payloadCfg.payloadURL
	}
	resp, err := c.syncer.ProbeTransitEdgeWithRequest(ctx, anchorNode, req, dialers)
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
	entryPort int,
	clientInboundTag string,
	anchorNode store.Node,
	to resolvedProbeHop,
	inboundTag string,
	tf string,
) (int, *core.TransitInboundDescriptor, bool) {
	isL4Passthrough := strings.EqualFold(strings.TrimSpace(anchorNode.CoreType), core.CoreTypeHAProxy)
	if isL4Passthrough {
		return effectiveL4TargetPortForInbound(entryPort, clientInboundTag, to.node), nil, true
	}
	port := effectiveNodeTransitPort(to.node)
	if tf == xray.TransitFamilyWG0 {
		return port, nil, false
	}
	resolved, ok := resolveEffectiveTransitInboundDescriptor(&anchorNode, to.node, tf, inboundTag)
	if !ok {
		return port, nil, false
	}
	if resolved.PublishedPort > 0 {
		port = resolved.PublishedPort
	}
	return port, &resolved, false
}

func resolveTransitProbeTarget(
	entryPort int,
	clientInboundTag string,
	anchorNode store.Node,
	to resolvedProbeHop,
	inboundTag string,
	tf string,
	dialers []json.RawMessage,
) (req proto.ProbeTransitRequest, targetAddr, errMsg string) {
	port, tin, isL4Passthrough := resolveHopProbeEndpointMeta(entryPort, clientInboundTag, anchorNode, to, inboundTag, tf)

	var host string
	switch tf {
	case xray.TransitFamilyWG0:
		host = strings.TrimSpace(to.node.WGIP)
		targetAddr = net.JoinHostPort(host, strconv.Itoa(port))
		if len(dialers) > 0 {
			return proto.ProbeTransitRequest{}, targetAddr, "wg0 transit cannot use gateway dialers"
		}
		if host == "" {
			return proto.ProbeTransitRequest{}, targetAddr, fmt.Sprintf("node %q has no wg_ip for wg0 transit", to.node.Name)
		}
		return proto.ProbeTransitRequest{TargetIP: host, Port: port, Mode: proto.TransitProbeModeTCP}, targetAddr, ""
	case xray.TransitFamilyIPv6:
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
		if tf == xray.TransitFamilyIPv6 || tf == xray.TransitFamilyIPv4 {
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
	if tin.SecurityMode == xray.SecurityModeNone && strings.TrimSpace(node.PublicDomain) != "" {
		return strings.TrimSpace(node.PublicDomain)
	}
	return targetIP
}

func resolveNodeTransitInboundDescriptor(n store.Node, tag string) (core.TransitInboundDescriptor, bool) {
	return resolveEffectiveTransitInboundDescriptor(nil, n, "", tag)
}

func resolveEffectiveTransitInboundDescriptor(from *store.Node, to store.Node, tf, tag string) (core.TransitInboundDescriptor, bool) {
	descs, err := core.ResolveNodeTransitInbounds(core.DefaultRegistry(), core.NodeContextFromNode(storeNodeToGraphNodeConfig(to)))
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

func (c *chainServiceAdapter) probeGatewayOutboundWithDialers(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	dialerChainJSON []json.RawMessage,
	validURL string,
) (upstream.ProbeResult, error) {
	timeout := c.effectiveProbeTimeout()
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resp, err := c.syncer.ProbeUpstreamOnNodeWithDialers(probeCtx, nodeID, outboundJSON, dialerChainJSON, validURL, timeout)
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

func (c *chainServiceAdapter) probeChainEgressGateway(
	ctx context.Context,
	anchorNode store.Node,
	gw *store.ExternalGateway,
	egressOutbound json.RawMessage,
	pendingGWs []json.RawMessage,
	gwSegmentFailed bool,
	validURL string,
	res *server.ChainProbeResult,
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
	_ = c.store.UpdateExternalGatewayProbe(ctx, gw.ID, gwRes.OK, gwRes.RTTMs, gwRes.EgressIP, gwRes.ProbedAt, gwRes.Error)
	res.GatewayProbe = &gwRes
	if !gwRes.OK {
		recordProbeFailure(res, gwRes.Error)
	}
}

func newTransitionProbeResult(hopOrder int, from, to resolvedProbeHop, tf string) server.ChainHopProbeResult {
	edge := server.ChainHopProbeResult{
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
		return xray.TransitFamilyIPv4
	}
	return tf
}

func effectiveNodeTransitPort(n store.Node) int {
	if n.TransitPort > 0 {
		return n.TransitPort
	}
	return xray.DefaultTransitPort
}

func formatNodeTransitTargetForInbound(n store.Node, tf, tag string) string {
	portNum := effectiveNodeTransitPort(n)
	host := ""
	if tf != xray.TransitFamilyWG0 {
		if tin, ok := resolveNodeTransitInboundDescriptor(n, tag); ok {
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
	switch xray.PrimaryTransitFamily(tf) {
	case xray.TransitFamilyIPv6:
		return net.JoinHostPort(strings.TrimSpace(n.PublicIPv6), port)
	case xray.TransitFamilyWG0:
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

func isUntouchedPersistedHop0(hops []store.ChainHop, prev *store.Chain) bool {
	if len(hops) == 0 || prev == nil || len(prev.Hops) == 0 {
		return false
	}
	cur := hops[0]
	old := prev.Hops[0]
	return cur.ID > 0 && cur.ChainID == prev.ID &&
		strings.EqualFold(strings.TrimSpace(cur.TransitFamily), strings.TrimSpace(old.TransitFamily)) &&
		strings.TrimSpace(cur.TransitInboundTag) == strings.TrimSpace(old.TransitInboundTag) &&
		strings.TrimSpace(cur.FallbackTransitInboundTag) == strings.TrimSpace(old.FallbackTransitInboundTag)
}

func (c *chainServiceAdapter) prepareAndValidateChain(ctx context.Context, chain *store.Chain) error {
	snap, err := c.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return fmt.Errorf("load cluster snapshot for chain validation: %w", err)
	}
	return prepareAndValidateChainWithSnapshot(snap, chain, nil)
}

func prepareAndValidateChainWithSnapshot(snap *store.ClusterSnapshot, chain, prev *store.Chain) error {
	if chain == nil {
		return fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	if strings.TrimSpace(chain.Name) == "" {
		return fmt.Errorf("%w: chain name is required", store.ErrInvalidInput)
	}
	if chain.EntryPort < 0 || chain.EntryPort > 65535 {
		return fmt.Errorf("%w: entry_port must be between 0 and 65535", store.ErrInvalidInput)
	}
	if len(chain.Hops) < 1 || len(chain.Hops) > store.MaxChainHops {
		return fmt.Errorf("%w: hops must contain between 1 and %d entries", store.ErrInvalidInput, store.MaxChainHops)
	}
	if tag := strings.TrimSpace(chain.ClientInboundTag); tag != "" {
		normTag, err := xray.ValidateClientInboundTag(tag)
		if err != nil {
			return fmt.Errorf("%w: %w", store.ErrInvalidInput, err)
		}
		chain.ClientInboundTag = normTag
	} else {
		chain.ClientInboundTag = ""
	}
	gwByID := indexGatewaysByID(snap.Gateways)
	nodeByID := indexNodesByID(snap.Nodes)
	if err := validateChainGatewayInSnapshot(gwByID, chain); err != nil {
		return err
	}

	hops := make([]store.ChainHop, len(chain.Hops))
	copy(hops, chain.Hops)
	if isUntouchedPersistedHop0(hops, prev) {
		hops[0].TransitFamily = ""
	}

	seenNodes := make(map[int64]bool, len(hops))
	seenGateways := make(map[int64]bool, len(hops))
	var prevNode *store.Node
	for i := range hops {
		prevIsGateway := i > 0 && hops[i-1].IsGateway()
		curNode, err := validateAndNormalizeSingleHopFromSnapshot(nodeByID, gwByID, chain, i, &hops[i], prevIsGateway, prevNode, seenNodes, seenGateways)
		if err != nil {
			return err
		}
		prevNode = curNode
	}

	chain.Hops = hops
	return validateCandidateChainGraphInSnapshot(snap.Nodes, snap.Chains, chain)
}

func indexNodesByID(nodes []store.Node) map[int64]store.Node {
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out
}

func indexGatewaysByID(gateways []store.ExternalGateway) map[int64]store.ExternalGateway {
	out := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		out[gw.ID] = gw
	}
	return out
}

func validateAndNormalizeSingleHopFromSnapshot(
	nodeByID map[int64]store.Node,
	gwByID map[int64]store.ExternalGateway,
	chain *store.Chain,
	idx int,
	h *store.ChainHop,
	prevIsGateway bool,
	prevNode *store.Node,
	seenNodes map[int64]bool,
	seenGateways map[int64]bool,
) (*store.Node, error) {
	if h.HopOrder != idx {
		return nil, fmt.Errorf("%w: hops must have contiguous hop_order 0..%d", store.ErrInvalidInput, len(chain.Hops)-1)
	}
	kind, err := resolveChainHopKind(h)
	if err != nil {
		return nil, err
	}
	if idx == 0 && kind != store.ChainHopKindNode {
		return nil, fmt.Errorf("%w: hop 0 must be a managed node", store.ErrInvalidInput)
	}
	h.Kind = kind
	if kind == store.ChainHopKindGateway {
		return nil, validateAndNormalizeGatewayHopFromSnapshot(gwByID, chain, h, seenGateways)
	}
	return validateAndNormalizeNodeHopFromSnapshot(nodeByID, chain, idx, h, prevIsGateway, prevNode, seenNodes)
}

func resolveChainHopKind(h *store.ChainHop) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(h.Kind))
	if kind == "" {
		switch {
		case h.NodeID != nil && h.GatewayID == nil:
			return store.ChainHopKindNode, nil
		case h.GatewayID != nil && h.NodeID == nil:
			return store.ChainHopKindGateway, nil
		default:
			return "", fmt.Errorf("%w: hop %d kind is required", store.ErrInvalidInput, h.HopOrder)
		}
	}
	if kind != store.ChainHopKindNode && kind != store.ChainHopKindGateway {
		return "", fmt.Errorf("%w: hop %d unsupported kind %q", store.ErrInvalidInput, h.HopOrder, h.Kind)
	}
	return kind, nil
}

func validateAndNormalizeGatewayHopFromSnapshot(
	gwByID map[int64]store.ExternalGateway,
	chain *store.Chain,
	h *store.ChainHop,
	seenGateways map[int64]bool,
) error {
	if h.NodeID != nil {
		return fmt.Errorf("%w: gateway hop %d must not set node_id", store.ErrInvalidInput, h.HopOrder)
	}
	if h.GatewayID == nil || *h.GatewayID <= 0 {
		return fmt.Errorf("%w: gateway hop %d requires gateway_id > 0", store.ErrInvalidInput, h.HopOrder)
	}
	gwID := *h.GatewayID
	if seenGateways[gwID] {
		return fmt.Errorf("%w: duplicate gateway_id %d in chain hops", store.ErrInvalidInput, gwID)
	}
	if chain.EgressMode == xray.ChainModeGateway && chain.GatewayID != nil && *chain.GatewayID == gwID {
		return fmt.Errorf("%w: hop %d gateway_id %d duplicates chain egress gateway_id", store.ErrInvalidInput, h.HopOrder, gwID)
	}
	seenGateways[gwID] = true

	if _, ok := gwByID[gwID]; !ok {
		return fmt.Errorf("%w: hop %d references unknown gateway %d", store.ErrInvalidInput, h.HopOrder, gwID)
	}
	tf := strings.ToLower(strings.TrimSpace(h.TransitFamily))
	if tf != "" && tf != xray.TransitFamilyAuto {
		return fmt.Errorf("%w: gateway hop %d transit_family must be 'auto'", store.ErrInvalidInput, h.HopOrder)
	}
	if strings.TrimSpace(h.TransitInboundTag) != "" {
		return fmt.Errorf("%w: gateway hop %d must not set transit_inbound_tag", store.ErrInvalidInput, h.HopOrder)
	}
	if strings.TrimSpace(h.FallbackTransitInboundTag) != "" {
		return fmt.Errorf("%w: gateway hop %d must not set fallback_transit_inbound_tag", store.ErrInvalidInput, h.HopOrder)
	}
	h.TransitFamily = xray.TransitFamilyAuto
	h.TransitInboundTag = ""
	h.FallbackTransitInboundTag = ""
	h.TransitUUID = ""
	return nil
}

func validateAndNormalizeNodeHopFromSnapshot(
	nodeByID map[int64]store.Node,
	chain *store.Chain,
	idx int,
	h *store.ChainHop,
	prevIsGateway bool,
	prevNode *store.Node,
	seenNodes map[int64]bool,
) (*store.Node, error) {
	if h.GatewayID != nil {
		return nil, fmt.Errorf("%w: node hop %d must not set gateway_id", store.ErrInvalidInput, h.HopOrder)
	}
	if h.NodeID == nil || *h.NodeID <= 0 {
		return nil, fmt.Errorf("%w: node hop %d requires node_id > 0", store.ErrInvalidInput, h.HopOrder)
	}
	nodeID := *h.NodeID
	if seenNodes[nodeID] {
		return nil, fmt.Errorf("%w: duplicate node_id %d in chain hops", store.ErrInvalidInput, nodeID)
	}
	seenNodes[nodeID] = true

	n, ok := nodeByID[nodeID]
	if !ok {
		return nil, fmt.Errorf("%w: hop %d references unknown node %d", store.ErrInvalidInput, h.HopOrder, nodeID)
	}
	if chain.Enabled && !n.Enabled {
		return nil, fmt.Errorf("%w: hop %d node %q is disabled", store.ErrInvalidInput, h.HopOrder, n.Name)
	}

	normTag, err := normalizeAdapterTransitInboundTag(h.TransitInboundTag)
	if err != nil {
		return nil, err
	}
	h.TransitInboundTag = normTag
	normFBTag, err := normalizeAdapterTransitInboundTag(h.FallbackTransitInboundTag)
	if err != nil {
		return nil, err
	}
	h.FallbackTransitInboundTag = normFBTag
	tf, err := validateNodeHopTransit(prevNode, n, idx, h.TransitFamily, h.TransitInboundTag, h.FallbackTransitInboundTag, prevIsGateway, chain.Enabled)
	if err != nil {
		return nil, err
	}
	h.TransitFamily = tf
	if idx == 0 {
		h.TransitUUID = ""
		return &n, nil
	}
	if strings.TrimSpace(h.TransitUUID) == "" {
		tuuid, err := generateUUIDv4()
		if err != nil {
			return nil, fmt.Errorf("generate hop transit_uuid: %w", err)
		}
		h.TransitUUID = tuuid
	}
	return &n, nil
}

func validateCandidateChainGraphInSnapshot(allNodes []store.Node, allChains []store.Chain, chain *store.Chain) error {
	if chain == nil || chain.EgressMode == xray.ChainModeBlackhole {
		return nil
	}

	reg := core.DefaultRegistry()
	nodeConfigs := buildValidationNodeConfigs(allNodes, chain.Enabled)
	candID := nextCandidateChainID(chain.ID, allChains)

	var chainConfigs []xray.ChainConfig
	if !chain.Enabled {
		candCopy := *chain
		candCopy.ID = candID
		candCopy.Enabled = true
		chainConfigs = []xray.ChainConfig{storeChainToXrayChain(candCopy)}
	} else {
		// For enabled chains, validate full enabled cluster graph so cross-chain HAProxy SNI/port
		// conflicts and core capabilities are checked fail-closed before persistence.
		chainConfigs = buildValidationChainConfigs(allChains, *chain, candID)
	}

	if _, err := core.ResolveChainGraph(reg, xray.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}); err != nil {
		return fmt.Errorf("%w: %w", store.ErrInvalidInput, err)
	}
	return nil
}

func buildValidationNodeConfigs(allNodes []store.Node, chainEnabled bool) []xray.NodeConfig {
	nodeConfigs := make([]xray.NodeConfig, 0, len(allNodes))
	for _, n := range allNodes {
		nc := storeNodeToGraphNodeConfig(n)
		if !chainEnabled {
			// When validating structure/core-compatibility of a disabled chain, allow disabled
			// nodes and fill synthetic RFC placeholder addresses so IP/key readiness is checked
			// only upon enabling or probing.
			nc.Enabled = true
			if strings.TrimSpace(nc.PublicIPv4) == "" {
				nc.PublicIPv4 = "198.51.100.1"
			}
			if strings.TrimSpace(nc.PublicIPv6) == "" {
				nc.PublicIPv6 = "2001:db8::1"
			}
			if strings.TrimSpace(nc.WGIP) == "" {
				nc.WGIP = "10.250.0.1"
			}
			if strings.TrimSpace(nc.RealitySNI) == "" {
				nc.RealitySNI = "example.com"
			}
		}
		nodeConfigs = append(nodeConfigs, nc)
	}
	return nodeConfigs
}

func nextCandidateChainID(id int64, allChains []store.Chain) int64 {
	if id > 0 {
		return id
	}
	var maxID int64
	for _, ch := range allChains {
		if ch.ID > maxID {
			maxID = ch.ID
		}
	}
	return maxID + 1
}

func buildValidationChainConfigs(allChains []store.Chain, cand store.Chain, candID int64) []xray.ChainConfig {
	chainConfigs := make([]xray.ChainConfig, 0, len(allChains)+1)
	replaced := false
	cand.ID = candID
	for _, ch := range allChains {
		if ch.ID == candID {
			chainConfigs = append(chainConfigs, storeChainToXrayChain(cand))
			replaced = true
		} else {
			chainConfigs = append(chainConfigs, storeChainToXrayChain(ch))
		}
	}
	if !replaced {
		chainConfigs = append(chainConfigs, storeChainToXrayChain(cand))
	}
	return chainConfigs
}

func storeNodeToGraphNodeConfig(n store.Node) xray.NodeConfig {
	coreType := strings.ToLower(strings.TrimSpace(n.CoreType))
	if coreType == "" {
		coreType = core.CoreTypeXray
	}
	return xray.NodeConfig{
		ID:               n.ID,
		Name:             n.Name,
		CoreType:         coreType,
		CoreConfigJSON:   n.CoreConfigJSON,
		ConfigMode:       core.ConfigModeManaged,
		PublicIPv4:       n.PublicIPv4,
		PublicIPv6:       n.PublicIPv6,
		PublicDomain:     n.PublicDomain,
		PublishIPv6:      n.PublishIPv6,
		WGIP:             n.WGIP,
		RealityMode:      n.RealityMode,
		RealitySNI:       n.RealitySNI,
		RealityDest:      n.RealityDest,
		CoverTLSPort:     n.CoverTLSPort,
		ExitSNIMux:       n.ExitSNIMux,
		DirectPort:       n.DirectPort,
		TransitPort:      n.TransitPort,
		ClientTransport:  n.ClientTransport,
		TransitTransport: n.TransitTransport,
		RealityPublicKey: n.RealityPublicKey,
		RealityShortID:   n.RealityShortID,
		HostLabelBase:    n.HostLabelBase,
		Enabled:          n.Enabled,
	}
}

func storeChainToXrayChain(c store.Chain) xray.ChainConfig {
	var gwID int64
	if c.GatewayID != nil {
		gwID = *c.GatewayID
	}
	cc := xray.ChainConfig{
		ID:               c.ID,
		Name:             c.Name,
		Label:            c.Label,
		EntryPort:        c.EntryPort,
		ClientInboundTag: c.ClientInboundTag,
		EgressMode:       c.EgressMode,
		GatewayID:        gwID,
		Enabled:          c.Enabled,
		Hops:             make([]xray.ChainHopConfig, len(c.Hops)),
	}
	for i, h := range c.Hops {
		kind := h.Kind
		if kind == "" {
			if h.IsGateway() {
				kind = xray.ChainHopKindGateway
			} else {
				kind = xray.ChainHopKindNode
			}
		}
		cc.Hops[i] = xray.ChainHopConfig{
			HopOrder:                  h.HopOrder,
			Kind:                      kind,
			NodeID:                    h.NodeIDValue(),
			GatewayID:                 h.GatewayIDValue(),
			TransitFamily:             h.TransitFamily,
			TransitInboundTag:         h.TransitInboundTag,
			FallbackTransitInboundTag: h.FallbackTransitInboundTag,
			TransitUUID:               h.TransitUUID,
		}
	}
	return cc
}

func effectiveL4TargetPortForInbound(entryPort int, clientInboundTag string, to store.Node) int {
	if strings.EqualFold(strings.TrimSpace(to.CoreType), core.CoreTypeHAProxy) {
		return effectiveL4TargetPort(entryPort, to)
	}
	if port, err := xray.EffectiveChainL4TargetPort(storeNodeToGraphNodeConfig(to), xray.ChainConfig{
		EntryPort:        entryPort,
		ClientInboundTag: clientInboundTag,
	}); err == nil && port > 0 {
		return port
	}
	return effectiveL4TargetPort(entryPort, to)
}

func effectiveL4TargetPort(entryPort int, to store.Node) int {
	if entryPort > 0 {
		return entryPort
	}
	if strings.EqualFold(strings.TrimSpace(to.CoreType), core.CoreTypeHAProxy) {
		if strings.TrimSpace(to.CoreConfigJSON) != "" {
			var parsed struct {
				DefaultListenPort int `json:"default_listen_port"`
			}
			if err := json.Unmarshal([]byte(to.CoreConfigJSON), &parsed); err == nil && parsed.DefaultListenPort > 0 {
				return parsed.DefaultListenPort
			}
		}
		return xray.DefaultPublicPort
	}
	if to.ExitSNIMux {
		if to.DirectPort > 0 {
			return to.DirectPort
		}
		return xray.DefaultDirectPort
	}
	return xray.DefaultPublicPort
}

func normalizeAdapterTransitInboundTag(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	normTag, tagErr := xray.ValidateTransitInboundTag(trimmed)
	if tagErr != nil {
		return "", fmt.Errorf("%w: %w", store.ErrInvalidInput, tagErr)
	}
	return normTag, nil
}

func validateNodeHopTransit(from *store.Node, to store.Node, idx int, rawFamily, transitInboundTag, fallbackTransitInboundTag string, prevIsGateway, requireEnabled bool) (string, error) {
	if idx == 0 {
		return validateNodeHop0Transit(rawFamily, transitInboundTag, fallbackTransitInboundTag)
	}
	tf := normalizedNodeTransitFamily(rawFamily)
	if err := validateNodeHopTransitPair(idx, tf, transitInboundTag, fallbackTransitInboundTag, prevIsGateway); err != nil {
		return "", err
	}
	if !requireEnabled {
		return tf, nil
	}
	if err := validateTransitFamilyNodes(from, to, tf, transitInboundTag); err != nil {
		return "", err
	}
	if fallbackTransitInboundTag != "" {
		fbFam := tf
		if xray.IsPreferTransitFamily(fbFam) {
			fbFam = xray.TransitFamilyIPv4
		}
		if err := validateTransitFamilyNodes(from, to, fbFam, fallbackTransitInboundTag); err != nil {
			return "", err
		}
	}
	return tf, nil
}

func validateNodeHop0Transit(rawFamily, transitInboundTag, fallbackTransitInboundTag string) (string, error) {
	if strings.TrimSpace(rawFamily) != "" {
		return "", fmt.Errorf("%w: hop 0 must not set transit_family: transit_family applies to the incoming transit edge and must be set on the target hop (hop_order >= 1)", store.ErrInvalidInput)
	}
	if transitInboundTag != "" {
		return "", fmt.Errorf("%w: hop 0 must not set transit_inbound_tag", store.ErrInvalidInput)
	}
	if fallbackTransitInboundTag != "" {
		return "", fmt.Errorf("%w: hop 0 must not set fallback_transit_inbound_tag", store.ErrInvalidInput)
	}
	return xray.TransitFamilyIPv4, nil
}

func validateNodeHopTransitPair(idx int, tf, transitInboundTag, fallbackTransitInboundTag string, prevIsGateway bool) error {
	switch tf {
	case xray.TransitFamilyIPv4,
		xray.TransitFamilyIPv6,
		xray.TransitFamilyIPv6Prefer,
		xray.TransitFamilyIPv4Prefer,
		xray.TransitFamilyWG0:
	default:
		return fmt.Errorf("%w: unsupported transit_family %q", store.ErrInvalidInput, tf)
	}
	if tf == xray.TransitFamilyWG0 && transitInboundTag != "" {
		return fmt.Errorf("%w: hop %d transit_inbound_tag must be empty when transit_family is 'wg0'", store.ErrInvalidInput, idx)
	}
	if tf == xray.TransitFamilyWG0 && fallbackTransitInboundTag != "" {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must be empty when transit_family is 'wg0'", store.ErrInvalidInput, idx)
	}
	if fallbackTransitInboundTag != "" && fallbackTransitInboundTag == transitInboundTag {
		return fmt.Errorf("%w: hop %d fallback_transit_inbound_tag must differ from transit_inbound_tag", store.ErrInvalidInput, idx)
	}
	if prevIsGateway && tf == xray.TransitFamilyWG0 {
		return fmt.Errorf("%w: hop %d wg0 transit cannot immediately follow a gateway hop", store.ErrInvalidInput, idx)
	}
	return nil
}

func validateChainGatewayInSnapshot(gwByID map[int64]store.ExternalGateway, chain *store.Chain) error {
	switch chain.EgressMode {
	case xray.ChainModeGateway:
		if chain.GatewayID == nil || *chain.GatewayID <= 0 {
			return fmt.Errorf("%w: gateway_id > 0 is required when egress_mode is 'gateway'", store.ErrInvalidInput)
		}
		if _, ok := gwByID[*chain.GatewayID]; !ok {
			return fmt.Errorf("%w: external gateway %d not found", store.ErrInvalidInput, *chain.GatewayID)
		}
		return nil
	case xray.ChainModeDirect, xray.ChainModeBlackhole:
		if chain.GatewayID != nil {
			return fmt.Errorf("%w: gateway_id is only allowed when egress_mode is 'gateway'", store.ErrInvalidInput)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported egress_mode %q", store.ErrInvalidInput, chain.EgressMode)
	}
}

func validateTransitFamilyNodes(from *store.Node, to store.Node, tf, transitInboundTag string) error {
	if tf != xray.TransitFamilyWG0 {
		if tin, ok := resolveEffectiveTransitInboundDescriptor(from, to, tf, transitInboundTag); ok {
			if tin.SecurityMode == xray.SecurityModeNone || tin.CDNHost != "" {
				return nil
			}
		}
	}
	switch tf {
	case xray.TransitFamilyIPv4:
		if strings.TrimSpace(to.PublicIPv4) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv4 for ipv4 transit", store.ErrInvalidInput, to.Name)
		}
	case xray.TransitFamilyIPv6:
		if strings.TrimSpace(to.PublicIPv6) == "" {
			return fmt.Errorf("%w: hop node %q requires public_ipv6 for ipv6 transit", store.ErrInvalidInput, to.Name)
		}
		if from != nil && strings.TrimSpace(from.PublicIPv6) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv6 for ipv6 transit to %q", store.ErrInvalidInput, from.Name, to.Name)
		}
	case xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4Prefer:
		return validatePreferTransitNodes(from, to, tf)
	case xray.TransitFamilyWG0:
		if strings.TrimSpace(to.WGIP) == "" {
			return fmt.Errorf("%w: hop node %q requires wg_ip for wg0 transit", store.ErrInvalidInput, to.Name)
		}
	default:
		return fmt.Errorf("%w: unsupported transit_family %q", store.ErrInvalidInput, tf)
	}
	return nil
}

func validatePreferTransitNodes(from *store.Node, to store.Node, tf string) error {
	if strings.TrimSpace(to.PublicIPv4) == "" {
		return fmt.Errorf("%w: hop node %q requires public_ipv4 for %s transit", store.ErrInvalidInput, to.Name, tf)
	}
	if strings.TrimSpace(to.PublicIPv6) == "" {
		return fmt.Errorf("%w: hop node %q requires public_ipv6 for %s transit", store.ErrInvalidInput, to.Name, tf)
	}
	if from != nil {
		if strings.TrimSpace(from.PublicIPv4) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv4 for %s transit to %q", store.ErrInvalidInput, from.Name, tf, to.Name)
		}
		if strings.TrimSpace(from.PublicIPv6) == "" {
			return fmt.Errorf("%w: preceding node %q requires public_ipv6 for %s transit to %q", store.ErrInvalidInput, from.Name, tf, to.Name)
		}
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
	auditCtx, cancel := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancel()
	_ = c.audit.Record(auditCtx, actor, action, "chain", strconv.FormatInt(targetID, 10), meta)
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
	plainCfg, err := cipher.DecryptString(gw.ConfigEnc)
	if err != nil {
		return upstream.ProbeResult{}, "", fmt.Errorf("decrypt external gateway %d: %w", gw.ID, err)
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return upstream.ProbeResult{}, "", err
	}
	return probeParsedGatewayThroughNode(ctx, syncer, parsed, valOpts, nodeID, probeURL, timeout, outboundTag, now)
}

func probeParsedGatewayThroughNode(
	ctx context.Context,
	syncer *clustersync.ClusterSyncer,
	parsed *upstream.ParsedUpstream,
	valOpts upstream.ValidateOptions,
	nodeID int64,
	probeURL string,
	timeout time.Duration,
	outboundTag string,
	now time.Time,
) (upstream.ProbeResult, string, error) {
	validURL, err := upstream.ValidateProbeURL(probeURL, valOpts)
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

func wrapChainRevertError(initialErr, rbErr error) error {
	var (
		nodeID   int64
		nodeName string
		reason   string
	)
	var rbRecErr *clustersync.ReconcileError
	if errors.As(rbErr, &rbRecErr) && rbRecErr != nil {
		nodeID = rbRecErr.NodeID
		nodeName = rbRecErr.NodeName
		reason = rbRecErr.Reason
		if reason == "" {
			reason = "cluster rollback failed"
		}
	} else {
		reason = "database rollback failed"
	}
	var initRecErr *clustersync.ReconcileError
	if errors.As(initialErr, &initRecErr) && initRecErr != nil {
		if nodeID == 0 {
			nodeID = initRecErr.NodeID
		}
		if nodeName == "" {
			nodeName = initRecErr.NodeName
		}
	}
	rollbackRecErr := &clustersync.ReconcileError{
		NodeID:   nodeID,
		NodeName: nodeName,
		Stage:    clustersync.ReconcileStageRollback,
		Reason:   reason,
		Err:      fmt.Errorf("%w (%w)", initialErr, rbErr),
	}
	return fmt.Errorf("%w: %w", server.ErrChainRevertFailed, rollbackRecErr)
}
