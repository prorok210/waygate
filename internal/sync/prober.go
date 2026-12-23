package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

// Prober executes upstream, transit-edge, background transit-cycle, and IP health probes.
//
// Lock invariant: transit.mu and payload.mu are leaf locks guarding only in-memory caches.
type Prober struct {
	syncer  *ClusterSyncer
	transit transitProbeCache
	payload payloadProbeState
}

type transitProbeCache struct {
	mu      sync.RWMutex
	entries map[int64]transitEvalResult
}

func (c *transitProbeCache) get(nodeID int64) (transitEvalResult, bool) {
	c.mu.RLock()
	res, ok := c.entries[nodeID]
	c.mu.RUnlock()
	return res, ok
}

func (c *transitProbeCache) set(nodeID int64, res transitEvalResult) {
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[int64]transitEvalResult)
	}
	c.entries[nodeID] = res
	c.mu.Unlock()
}

func (c *transitProbeCache) delete(nodeID int64) {
	c.mu.Lock()
	delete(c.entries, nodeID)
	c.mu.Unlock()
}

func newProber(syncer *ClusterSyncer) *Prober {
	return &Prober{
		syncer: syncer,
		payload: payloadProbeState{
			sem: make(chan struct{}, maxConcurrentBackgroundPayloadProbes),
		},
	}
}

func (p *Prober) evictTransitNode(nodeID int64) {
	if p == nil || nodeID <= 0 {
		return
	}
	p.transit.delete(nodeID)
}

// ProbeUpstreamOnNode selects nodeID (if > 0, verifying it is enabled) or, when
// nodeID == 0, picks the deterministic first enabled node,
// and executes POST /agent/v1/probe/upstream with outboundJSON.
func (p *Prober) ProbeUpstreamOnNode(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	return p.ProbeUpstreamOnNodeWithDialers(ctx, nodeID, outboundJSON, nil, probeURL, timeout)
}

// ProbeUpstreamOnNodeWithDialers selects nodeID (or the deterministic first enabled node
// when nodeID == 0) and executes POST /agent/v1/probe/upstream with outboundJSON chained
// through dialerChainJSON (ordered forward [G1, ..., Gk]).
func (p *Prober) ProbeUpstreamOnNodeWithDialers(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	dialerChainJSON []json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	s := p.syncer
	if err := ctx.Err(); err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}
	if nodeID < 0 {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: nodeID must be >= 0", ErrInvalidConfig)
	}
	trimmedOutbound := bytes.TrimSpace(outboundJSON)
	if len(trimmedOutbound) == 0 || !json.Valid(trimmedOutbound) {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: valid outbound_json is required", ErrInvalidConfig)
	}
	var cleanDialers []json.RawMessage
	if len(dialerChainJSON) > 0 {
		cleanDialers = make([]json.RawMessage, 0, len(dialerChainJSON))
		for i, raw := range dialerChainJSON {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) == 0 || !json.Valid(trimmed) {
				return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: valid dialer_chain_json[%d] is required", ErrInvalidConfig, i)
			}
			cleanDialers = append(cleanDialers, json.RawMessage(trimmed))
		}
	}

	probeNode, err := p.selectProbeNode(ctx, nodeID)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}

	client, err := s.clientFactory.ClientForNode(probeNode)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}

	effectiveURL := strings.TrimSpace(probeURL)
	if effectiveURL == "" {
		effectiveURL = s.defaultProbeURL
	}

	timeoutSec := clampProbeTimeoutSec(timeout)
	rpcTimeout := s.agentTimeout
	if timeout > 0 && timeout+2*time.Second > rpcTimeout {
		rpcTimeout = timeout + 2*time.Second
	}
	rpcCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	resp, err := client.ProbeUpstream(rpcCtx, &proto.ProbeUpstreamRequest{
		OutboundJSON:    json.RawMessage(trimmedOutbound),
		DialerChainJSON: cleanDialers,
		ProbeURL:        effectiveURL,
		TimeoutSec:      timeoutSec,
	})
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("sync: probe upstream on node %q: %w", probeNode.Name, err)
	}
	return *resp, nil
}

func (p *Prober) selectProbeNode(ctx context.Context, nodeID int64) (store.Node, error) {
	s := p.syncer
	if nodeID > 0 {
		node, err := s.store.GetNodeByID(ctx, nodeID)
		if err != nil {
			return store.Node{}, fmt.Errorf("sync: load node %d: %w", nodeID, err)
		}
		if !node.Enabled {
			return store.Node{}, fmt.Errorf("%w: %s", ErrNodeDisabled, node.Name)
		}
		if !nodeSupportsUpstreamProbe(*node) {
			return store.Node{}, fmt.Errorf("%w: node %q (core_type=%s) does not support upstream probing", ErrCoreNotConfigured, node.Name, normalizeNodeCoreType(node.CoreType))
		}
		return *node, nil
	}
	enabled, err := s.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return store.Node{}, fmt.Errorf("sync: list enabled nodes: %w", err)
	}
	if len(enabled) == 0 {
		return store.Node{}, ErrNoEnabledNode
	}
	sortNodesDeterministic(enabled)
	for _, n := range enabled {
		if normalizeNodeCoreType(n.CoreType) == core.CoreTypeXray {
			return n, nil
		}
	}
	for _, n := range enabled {
		if nodeHasInstalledCore(n, proto.CoreTypeXray) {
			return n, nil
		}
	}
	return store.Node{}, fmt.Errorf("%w: no enabled node capable of upstream probing", ErrNoEnabledNode)
}

func clampProbeTimeoutSec(timeout time.Duration) int {
	if timeout <= 0 {
		return 0
	}
	sec := int(timeout / time.Second)
	if sec < 1 {
		sec = 1
	}
	if sec > proto.MaxProbeTimeoutSec {
		sec = proto.MaxProbeTimeoutSec
	}
	return sec
}

// ProbeTransitEdge asks fromNode's agent to probe targetIP:port with TLS SNI.
func (p *Prober) ProbeTransitEdge(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
) (*proto.ProbeTransitResponse, error) {
	return p.ProbeTransitEdgeWithDialers(ctx, fromNode, targetIP, port, sni, nil)
}

// ProbeTransitEdgeWithDialers asks fromNode's agent to probe targetIP:port with TLS SNI,
// optionally dialing through ordered gateway outbound(s) in dialers ([G1, ..., Gk]).
func (p *Prober) ProbeTransitEdgeWithDialers(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return p.ProbeTransitEdgeWithMode(ctx, fromNode, targetIP, port, sni, "", dialers)
}

// ProbeTransitEdgeWithMode asks fromNode's agent to probe targetIP:port in the
// specified mode ("" / "tls" or "tcp"), optionally dialing through ordered
// gateway outbound(s) in dialers ([G1, ..., Gk]) when in TLS mode.
func (p *Prober) ProbeTransitEdgeWithMode(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	mode string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return p.ProbeTransitEdgeWithRequest(ctx, fromNode, proto.ProbeTransitRequest{
		TargetIP: targetIP,
		Port:     port,
		SNI:      sni,
		Mode:     mode,
	}, dialers)
}

// ProbeTransitEdgeWithRequest asks fromNode's agent to probe the transit target
// described by req (supporting either TargetIP or TargetHost + TargetFamily + ALPN),
// optionally dialing through ordered gateway outbound(s) in dialers ([G1, ..., Gk])
// when in TLS mode.
func (p *Prober) ProbeTransitEdgeWithRequest(
	ctx context.Context,
	fromNode store.Node,
	req proto.ProbeTransitRequest,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	s := p.syncer
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch req.Mode {
	case "", proto.TransitProbeModeTLS:
	case proto.TransitProbeModeTCP:
		if len(dialers) > 0 {
			return nil, fmt.Errorf("%w: dialers are not supported in tcp transit probe mode", ErrInvalidConfig)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported transit probe mode %q", ErrInvalidConfig, req.Mode)
	}
	var cleanDialers []json.RawMessage
	if len(dialers) > 0 {
		cleanDialers = make([]json.RawMessage, 0, len(dialers))
		for i, raw := range dialers {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) == 0 || !json.Valid(trimmed) {
				return nil, fmt.Errorf("%w: valid dialer[%d] is required", ErrInvalidConfig, i)
			}
			cleanDialers = append(cleanDialers, json.RawMessage(trimmed))
		}
	}
	client, err := s.clientFactory.ClientForNode(fromNode)
	if err != nil {
		return nil, err
	}
	prober, ok := client.(TransitProbeClient)
	if !ok {
		return nil, fmt.Errorf("sync: node %q agent client does not support transit probing", fromNode.Name)
	}
	timeoutSec, rpcTimeout := p.transitProbeBudget(ctx)
	if rpcTimeout <= 0 {
		return nil, context.DeadlineExceeded
	}
	probeCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	req.TimeoutSec = timeoutSec
	if len(cleanDialers) == 1 {
		req.DialerOutboundJSON = cleanDialers[0]
		req.DialerChainJSON = nil
	} else if len(cleanDialers) > 1 {
		req.DialerOutboundJSON = nil
		req.DialerChainJSON = cleanDialers
	}
	return prober.ProbeTransit(probeCtx, req)
}

type transitProbeTarget struct {
	FromNodeID     int64
	IP             string
	Host           string
	TargetFamily   string
	Port           int
	SNI            string
	ALPN           []string
	Mode           string
	Label          string
	GatewayPath    string
	DialerChain    []json.RawMessage
	Fallback       *transitProbeTarget
	ExtraFallbacks []transitProbeTarget
	PrimaryFamily  string
	FallbackFamily string
	TargetNodeName string
}

type transitEvalResult struct {
	ok       bool
	degraded bool
	detail   string
}

func (p *Prober) resolveSnapshotTransitEval(
	ctx context.Context,
	node *store.Node,
	health *proto.HealthResponse,
	client AgentClient,
	coreUnconfigured bool,
) (transitEvalResult, error) {
	if coreUnconfigured {
		return transitEvalResult{ok: true}, nil
	}
	if metrics.SkipInlineTransitProbes(ctx) {
		return p.cachedTransitEval(node.ID), nil
	}
	res, err := p.evaluateSnapshotTransitStatus(ctx, node, health, client)
	if err != nil {
		return transitEvalResult{}, err
	}
	p.storeCachedTransitEval(node.ID, res)
	return res, nil
}

func (p *Prober) cachedTransitEval(nodeID int64) transitEvalResult {
	res, ok := p.transit.get(nodeID)
	if !ok {
		return transitEvalResult{ok: true}
	}
	return res
}

func (p *Prober) storeCachedTransitEval(nodeID int64, res transitEvalResult) {
	if nodeID <= 0 {
		return
	}
	p.transit.set(nodeID, res)
}

// RunTransitProbeCycle probes outgoing transit edges across all enabled nodes using
// bounded concurrency on its own cadence (decoupled from 15s metrics polling) and
// updates the in-memory transitEvalResult cache read by FetchNodeSnapshot.
func (p *Prober) RunTransitProbeCycle(ctx context.Context) error {
	s := p.syncer
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cycleCtx, err := s.PrepareCycle(ctx)
	if err != nil {
		return err
	}
	cycle := collectCycleSnapshotFromContext(cycleCtx)
	if cycle == nil {
		return nil
	}
	var enabled []store.Node
	for _, n := range cycle.nodes {
		if n.Enabled && normalizeNodeCoreType(n.CoreType) != core.CoreTypeNone {
			enabled = append(enabled, n)
		}
	}
	if len(enabled) == 0 {
		return nil
	}

	var (
		eg      errgroup.Group
		errsMu  sync.Mutex
		allErrs []error
	)
	eg.SetLimit(maxConcurrentTransitProbes)
	for _, node := range enabled {
		n := node
		eg.Go(func() error {
			if err := p.probeOneNodeTransitForCycle(cycleCtx, n); err != nil && cycleCtx.Err() == nil {
				errsMu.Lock()
				allErrs = append(allErrs, err)
				errsMu.Unlock()
			}
			return nil
		})
	}
	_ = eg.Wait()
	return errors.Join(allErrs...)
}

func (p *Prober) probeOneNodeTransitForCycle(ctx context.Context, node store.Node) error {
	s := p.syncer
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil || client == nil {
		return err
	}
	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		return err
	}
	res, err := p.evaluateSnapshotTransitStatus(ctx, &node, health, client)
	if err != nil {
		return err
	}
	p.storeCachedTransitEval(node.ID, res)
	return nil
}

func (p *Prober) evaluateSnapshotTransitStatus(ctx context.Context, node *store.Node, health *proto.HealthResponse, client AgentClient) (transitEvalResult, error) {
	s := p.syncer
	var (
		chains []store.Chain
		err    error
	)
	if cycle := collectCycleSnapshotFromContext(ctx); cycle != nil {
		chains = cycle.chains
	} else {
		chains, err = s.store.ListChains(ctx)
		if err != nil {
			return transitEvalResult{}, fmt.Errorf("sync: list chains for snapshot: %w", err)
		}
	}
	return p.evaluateGraphTransitStatus(ctx, node, health, chains, client)
}

func (p *Prober) evaluateGraphTransitStatus(
	ctx context.Context,
	node *store.Node,
	health *proto.HealthResponse,
	chains []store.Chain,
	client AgentClient,
) (transitEvalResult, error) {
	s := p.syncer
	if health == nil || !healthCoreRunning(health, node.CoreType) {
		return transitEvalResult{}, nil
	}
	cycle := collectCycleSnapshotFromContext(ctx)
	allNodes, err := s.resolveCycleTransitNodes(ctx, cycle)
	if err != nil {
		return transitEvalResult{}, err
	}
	reg := s.effectiveRegistry()
	if !checkGraphNodeInboundsForCoreWithRegistry(reg, node, chains, allNodes, health.ActiveInbounds) {
		return transitEvalResult{}, nil
	}

	var resolveDialer dialerOutboundResolver
	if nodeHasGatewayHopBetweenNodes(node.ID, chains) {
		gwByID, clusterIPs, gErr := s.resolveCycleGatewayLookup(ctx, cycle, allNodes)
		if gErr != nil {
			return transitEvalResult{}, gErr
		}
		parsedByGW := make(map[int64]*upstream.ParsedUpstream)
		resolveDialer = func(chainID int64, hop store.ChainHop) (json.RawMessage, error) {
			tag := fmt.Sprintf("gw-c%d-h%d", chainID, hop.HopOrder)
			if cycle != nil && s.dnsCache != nil {
				out, rerr := s.resolveGatewayOutboundByID(ctx, chainID, hop.GatewayIDValue(), tag, gwByID, parsedByGW, clusterIPs, dnsValidationRequireCached)
				if !errors.Is(rerr, ErrDNSCacheMiss) {
					return out, rerr
				}
			}
			return s.resolveGatewayOutboundByID(ctx, chainID, hop.GatewayIDValue(), tag, gwByID, parsedByGW, clusterIPs, dnsValidationBlocking)
		}
	}

	targets, ok := collectGraphOutgoingProbeTargetsWithRegistry(reg, node.ID, chains, allNodes, resolveDialer)
	if !ok {
		return transitEvalResult{}, nil
	}
	if len(targets) == 0 {
		return transitEvalResult{ok: true}, nil
	}
	prober, hasProber := client.(TransitProbeClient)
	if !hasProber {
		return transitEvalResult{ok: true}, nil
	}
	return p.runTransitTargetProbesDetailed(ctx, prober, targets), nil
}

func storeNodesToTopology(nodes []store.Node) []topology.NodeConfig {
	out := make([]topology.NodeConfig, len(nodes))
	for i, n := range nodes {
		out[i] = storeNodeToXrayNodeConfig(n)
	}
	return out
}

func storeChainsToTopology(chains []store.Chain) []topology.ChainConfig {
	out := make([]topology.ChainConfig, len(chains))
	for i, c := range chains {
		hops := make([]topology.ChainHopConfig, len(c.Hops))
		for j, h := range c.Hops {
			kind := h.Kind
			if kind == "" {
				if h.IsGateway() {
					kind = topology.ChainHopKindGateway
				} else {
					kind = topology.ChainHopKindNode
				}
			}
			hops[j] = topology.ChainHopConfig{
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
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		out[i] = topology.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        gwID,
			Enabled:          c.Enabled,
			Hops:             hops,
		}
	}
	return out
}

func checkGraphNodeInboundsForCore(node *store.Node, chains []store.Chain, allNodes []store.Node, activeInbounds []string) bool {
	return checkGraphNodeInboundsForCoreWithRegistry(nil, node, chains, allNodes, activeInbounds)
}

func checkGraphNodeInboundsForCoreWithRegistry(reg *core.Registry, node *store.Node, chains []store.Chain, allNodes []store.Node, activeInbounds []string) bool {
	if node == nil {
		return false
	}
	resolve := effectiveCoreRegistry(reg).NodeParserResolver()
	return topology.CheckNodeActiveInboundsWithResolver(
		storeNodeToXrayNodeConfig(*node),
		storeChainsToTopology(chains),
		storeNodesToTopology(allNodes),
		activeInbounds,
		resolve,
	)
}

func resolveStoreChainTerminatingIdx(hops []store.ChainHop, nodeByID map[int64]store.Node) int {
	topoNodes := make(map[int64]topology.NodeConfig, len(nodeByID))
	for id, n := range nodeByID {
		topoNodes[id] = storeNodeToXrayNodeConfig(n)
	}
	topoHops := make([]topology.ChainHopConfig, len(hops))
	for i, h := range hops {
		kind := topology.ChainHopKindNode
		if h.IsGateway() {
			kind = topology.ChainHopKindGateway
		}
		topoHops[i] = topology.ChainHopConfig{HopOrder: h.HopOrder, Kind: kind, NodeID: h.NodeIDValue(), GatewayID: h.GatewayIDValue()}
	}
	return topology.ResolveChainTerminatingIdx(topoHops, topoNodes)
}

func effectiveHAProxyEntryPort(entryPort int, n store.Node) int {
	return topology.EffectiveHAProxyEntryPort(entryPort, storeNodeToXrayNodeConfig(n))
}

func hasL4ClientInboundForHop(activeInbounds []string, node store.Node, entryPort int, family string) bool {
	return topology.HasL4ClientInboundForChainHop(activeInbounds, storeNodeToXrayNodeConfig(node), entryPort, "", family)
}

func hasEntryInboundForPort(activeInbounds []string, entryPort int) bool {
	return topology.HasEntryInboundForPort(activeInbounds, entryPort)
}

func hasTransitInboundForFamily(activeInbounds []string, family string) bool {
	return topology.HasTransitInboundForFamilyAndTag(activeInbounds, family, "")
}

type dialerOutboundResolver func(chainID int64, hop store.ChainHop) (json.RawMessage, error)

func nodeHasGatewayHopBetweenNodes(nodeID int64, chains []store.Chain) bool {
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == topology.ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		hops := sortedStoreChainHops(c.Hops)
		for i := 0; i < len(hops); i++ {
			if !hops[i].IsNode() || hops[i].NodeIDValue() != nodeID {
				continue
			}
			j := i + 1
			hasGW := false
			for j < len(hops) && hops[j].IsGateway() {
				hasGW = true
				j++
			}
			if hasGW && j < len(hops) {
				return true
			}
		}
	}
	return false
}

func sortedStoreChainHops(raw []store.ChainHop) []store.ChainHop {
	hops := make([]store.ChainHop, len(raw))
	copy(hops, raw)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	return hops
}

func collectGraphOutgoingProbeTargets(nodeID int64, chains []store.Chain, allNodes []store.Node) ([]transitProbeTarget, bool) {
	return collectGraphOutgoingProbeTargetsWithRegistry(nil, nodeID, chains, allNodes, nil)
}

func collectGraphOutgoingProbeTargetsWithDialers(
	nodeID int64,
	chains []store.Chain,
	allNodes []store.Node,
	resolveDialer dialerOutboundResolver,
) ([]transitProbeTarget, bool) {
	return collectGraphOutgoingProbeTargetsWithRegistry(nil, nodeID, chains, allNodes, resolveDialer)
}

func collectGraphOutgoingProbeTargetsWithRegistry(
	reg *core.Registry,
	nodeID int64,
	chains []store.Chain,
	allNodes []store.Node,
	resolveDialer dialerOutboundResolver,
) ([]transitProbeTarget, bool) {
	resolve := effectiveCoreRegistry(reg).NodeParserResolver()
	rawTargets, ok := topology.CollectOutgoingProbeTargetsWithResolver(nodeID, storeChainsToTopology(chains), storeNodesToTopology(allNodes), resolve)
	if !ok {
		return nil, false
	}
	out := make([]transitProbeTarget, 0, len(rawTargets))
	for _, ep := range rawTargets {
		t, convOK := convertTopologyProbeEndpoint(ep, resolveDialer)
		if !convOK {
			return nil, false
		}
		out = append(out, t)
	}
	return out, true
}

func convertTopologyProbeEndpoint(ep topology.TransitProbeEndpoint, resolveDialer dialerOutboundResolver) (transitProbeTarget, bool) {
	var dialers []json.RawMessage
	if len(ep.GatewayHops) > 0 {
		var err error
		dialers, err = resolveTopologyHopDialerChain(ep.ChainID, ep.GatewayHops, resolveDialer)
		if err != nil {
			return transitProbeTarget{}, false
		}
	}
	return mapTopologyProbeEndpointWithDialers(ep, dialers), true
}

func mapTopologyProbeEndpointWithDialers(ep topology.TransitProbeEndpoint, dialers []json.RawMessage) transitProbeTarget {
	mode := ""
	if ep.TCPOnly {
		mode = proto.TransitProbeModeTCP
	}
	out := transitProbeTarget{
		IP:             ep.IP,
		Host:           ep.Host,
		TargetFamily:   ep.TargetFamily,
		Port:           ep.Port,
		SNI:            ep.SNI,
		ALPN:           append([]string(nil), ep.ALPN...),
		Mode:           mode,
		DialerChain:    dialers,
		FromNodeID:     ep.FromNodeID,
		TargetNodeName: ep.TargetNodeName,
		GatewayPath:    ep.GatewayPath,
		PrimaryFamily:  ep.PrimaryFamily,
		FallbackFamily: ep.FallbackFamily,
		Label:          ep.Label,
	}
	if ep.Fallback != nil {
		fb := mapTopologyProbeEndpointWithDialers(*ep.Fallback, dialers)
		out.Fallback = &fb
	}
	if len(ep.ExtraFallbacks) > 0 {
		out.ExtraFallbacks = make([]transitProbeTarget, len(ep.ExtraFallbacks))
		for i, extra := range ep.ExtraFallbacks {
			out.ExtraFallbacks[i] = mapTopologyProbeEndpointWithDialers(extra, dialers)
		}
	}
	return out
}

func resolveTopologyHopDialerChain(chainID int64, gwHops []topology.ChainHopConfig, resolveDialer dialerOutboundResolver) ([]json.RawMessage, error) {
	if resolveDialer == nil {
		return nil, errors.New("dialer resolver unavailable")
	}
	dialers := make([]json.RawMessage, 0, len(gwHops))
	for _, gh := range gwHops {
		gwID := gh.GatewayID
		outbound, err := resolveDialer(chainID, store.ChainHop{
			HopOrder:  gh.HopOrder,
			Kind:      gh.Kind,
			GatewayID: &gwID,
		})
		if err != nil {
			return nil, err
		}
		dialers = append(dialers, outbound)
	}
	return dialers, nil
}

func resolveEffectiveTransitTagForSync(prevCoreType string, nextNode store.Node, family, rawTag string) string {
	return topology.ResolveEffectiveTransitTagWithResolver(prevCoreType, storeNodeToXrayNodeConfig(nextNode), family, rawTag, effectiveCoreRegistry(nil).NodeParserResolver())
}

func resolveHopProbePortForKey(nextNode store.Node, transitInboundTag, family string) int {
	return topology.ResolveHopProbePortWithResolver(storeNodeToXrayNodeConfig(nextNode), transitInboundTag, family, effectiveCoreRegistry(nil).NodeParserResolver())
}

func buildHopProbeTarget(nextNode store.Node, family string) (transitProbeTarget, bool, bool) {
	return buildHopProbeTargetForInbound(nextNode, "", family)
}

func buildHopProbeTargetForInbound(nextNode store.Node, transitInboundTag, family string) (transitProbeTarget, bool, bool) {
	ep, need, ok := topology.ResolveHopProbeEndpointWithResolver(storeNodeToXrayNodeConfig(nextNode), transitInboundTag, family, effectiveCoreRegistry(nil).NodeParserResolver())
	if !ok || !need {
		return transitProbeTarget{}, need, ok
	}
	return mapTopologyProbeEndpointWithDialers(ep, nil), true, true
}

func buildTransitProbeRequest(t transitProbeTarget, timeoutSec int) proto.ProbeTransitRequest {
	req := proto.ProbeTransitRequest{
		TargetIP:     t.IP,
		TargetHost:   t.Host,
		TargetFamily: t.TargetFamily,
		Port:         t.Port,
		SNI:          t.SNI,
		ALPN:         t.ALPN,
		Mode:         t.Mode,
		TimeoutSec:   timeoutSec,
	}
	if len(t.DialerChain) == 1 {
		req.DialerOutboundJSON = t.DialerChain[0]
	} else if len(t.DialerChain) > 1 {
		req.DialerChainJSON = t.DialerChain
	}
	return req
}

func (p *Prober) runTransitTargetProbes(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) bool {
	return p.runTransitTargetProbesDetailed(ctx, prober, targets).ok
}

func (p *Prober) runTransitTargetProbesDetailed(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) transitEvalResult {
	if ctx.Err() != nil {
		return transitEvalResult{}
	}
	timeoutSec, rpcTimeout := p.transitProbeBudget(ctx)
	if rpcTimeout <= 0 {
		return transitEvalResult{}
	}
	probeCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	if len(targets) == 1 {
		ok, degraded, detail := p.probeTransitTargetWithFallback(probeCtx, prober, targets[0], timeoutSec, rpcTimeout)
		if !ok || ctx.Err() != nil {
			return transitEvalResult{}
		}
		return transitEvalResult{ok: true, degraded: degraded, detail: sanitizeSyncText(detail)}
	}

	failed, degradedDetails := p.runBoundedTransitProbes(probeCtx, cancel, prober, targets, timeoutSec, rpcTimeout)
	if failed || ctx.Err() != nil {
		return transitEvalResult{}
	}
	if len(degradedDetails) > 0 {
		sort.Strings(degradedDetails)
		return transitEvalResult{
			ok:       true,
			degraded: true,
			detail:   sanitizeSyncText(strings.Join(degradedDetails, "; ")),
		}
	}
	return transitEvalResult{ok: true}
}

func (p *Prober) runBoundedTransitProbes(
	probeCtx context.Context,
	cancel context.CancelFunc,
	prober TransitProbeClient,
	targets []transitProbeTarget,
	timeoutSec int,
	rpcTimeout time.Duration,
) (bool, []string) {
	var (
		wg              sync.WaitGroup
		failed          atomic.Bool
		degradedMu      sync.Mutex
		degradedDetails []string
	)
	sem := make(chan struct{}, min(len(targets), maxConcurrentTransitProbes))
probeLoop:
	for _, tgt := range targets {
		select {
		case sem <- struct{}{}:
		case <-probeCtx.Done():
			break probeLoop
		}
		wg.Add(1)
		go func(t transitProbeTarget) {
			defer wg.Done()
			defer func() { <-sem }()
			if probeCtx.Err() != nil {
				return
			}
			ok, degraded, detail := p.probeTransitTargetWithFallback(probeCtx, prober, t, timeoutSec, rpcTimeout)
			if !ok {
				failed.Store(true)
				cancel()
				return
			}
			if degraded && detail != "" {
				degradedMu.Lock()
				degradedDetails = append(degradedDetails, detail)
				degradedMu.Unlock()
			}
		}(tgt)
	}
	wg.Wait()
	return failed.Load(), degradedDetails
}

func (p *Prober) probeTransitTargetWithFallback(
	probeCtx context.Context,
	prober TransitProbeClient,
	t transitProbeTarget,
	timeoutSec int,
	rpcTimeout time.Duration,
) (ok bool, degraded bool, detail string) {
	s := p.syncer
	if t.Fallback == nil && len(t.ExtraFallbacks) == 0 {
		res := s.probeSingleTransitEdge(probeCtx, prober, t, timeoutSec)
		return res.ok, res.payloadDegraded, res.detail
	}

	primaryTimeoutSec := max(1, timeoutSec/2)
	primaryRPCTimeout := rpcTimeout / 2
	if primaryRPCTimeout <= 0 {
		primaryRPCTimeout = rpcTimeout
	}
	primaryCtx, primaryCancel := context.WithTimeout(probeCtx, primaryRPCTimeout)
	primary := s.probeSingleTransitEdge(primaryCtx, prober, t, primaryTimeoutSec)
	primaryCancel()
	if primary.ok && !primary.payloadDegraded {
		return true, false, ""
	}
	if probeCtx.Err() != nil {
		return false, false, ""
	}

	fallbacks := make([]transitProbeTarget, 0, 1+len(t.ExtraFallbacks))
	if t.Fallback != nil {
		fallbacks = append(fallbacks, *t.Fallback)
	}
	fallbacks = append(fallbacks, t.ExtraFallbacks...)
	return p.evaluateTransitFallbacks(probeCtx, prober, t, primary, fallbacks)
}

func (p *Prober) evaluateTransitFallbacks(
	probeCtx context.Context,
	prober TransitProbeClient,
	primaryTarget transitProbeTarget,
	primary singleTransitOutcome,
	fallbacks []transitProbeTarget,
) (ok bool, degraded bool, detail string) {
	s := p.syncer
	targetName := firstNonEmpty(strings.TrimSpace(primaryTarget.TargetNodeName), primaryTarget.IP, primaryTarget.Host)
	primaryLabel := firstNonEmpty(primaryTarget.Label, primaryTarget.PrimaryFamily)

	var (
		hasDegraded bool
		degradedFB  transitProbeTarget
		degradedRes singleTransitOutcome
	)
	for i, fb := range fallbacks {
		if probeCtx.Err() != nil {
			return false, false, ""
		}
		fbTimeoutSec, _ := p.transitProbeBudget(probeCtx)
		if remaining := len(fallbacks) - i; remaining > 1 {
			fbTimeoutSec = max(1, fbTimeoutSec/remaining)
		}
		res := s.probeSingleTransitEdge(probeCtx, prober, fb, fbTimeoutSec)
		if !res.ok {
			continue
		}
		fbLabel := firstNonEmpty(fb.Label, primaryTarget.FallbackFamily)
		if !res.payloadDegraded {
			return true, true, formatTransitFallbackDetail(primaryLabel, fbLabel, targetName, primary, res)
		}
		if !hasDegraded {
			hasDegraded = true
			degradedFB = fb
			degradedRes = res
		}
	}
	if hasDegraded {
		fbLabel := firstNonEmpty(degradedFB.Label, primaryTarget.FallbackFamily)
		return true, true, formatTransitFallbackDetail(primaryLabel, fbLabel, targetName, primary, degradedRes)
	}
	return false, false, ""
}

func formatTransitFallbackDetail(primaryLabel, fbLabel, targetName string, primary, fallback singleTransitOutcome) string {
	primarySubject := "primary " + primaryLabel
	if primaryLabel == "primary" {
		primarySubject = "primary"
	}
	if primary.payloadDegraded {
		if fallback.payloadDegraded {
			return fmt.Sprintf("%s and fallback %s payload degraded to %s (%s)", primarySubject, fbLabel, targetName, fallback.detail)
		}
		return fmt.Sprintf("%s payload degraded to %s (%s); using fallback %s", primarySubject, targetName, primary.detail, fbLabel)
	}
	if fallback.payloadDegraded {
		return fmt.Sprintf("%s transit failed to %s; fallback %s payload degraded (%s)", primarySubject, targetName, fbLabel, fallback.detail)
	}
	return fmt.Sprintf("%s transit failed to %s; using fallback %s", primarySubject, targetName, fbLabel)
}

// transitProbeBudget derives a single deadline-aware probe TimeoutSec (reserving
// RPC overhead headroom) and shared RPC timeout bounded by both s.agentTimeout
// and ctx.Deadline().
func (p *Prober) transitProbeBudget(ctx context.Context) (timeoutSec int, rpcTimeout time.Duration) {
	s := p.syncer
	effective := s.agentTimeout
	if effective <= 0 {
		effective = proto.DefaultClientTimeout
	}
	if deadline, ok := ctx.Deadline(); ok {
		rem := time.Until(deadline)
		if rem <= 0 {
			return 1, 0
		}
		if rem < effective {
			effective = rem
		}
	}

	probeBudget := effective - transitProbeRPCHeadroom
	sec := int(probeBudget / time.Second)
	if sec < 1 {
		sec = 1
	}
	if sec > proto.MaxProbeTimeoutSec {
		sec = proto.MaxProbeTimeoutSec
	}

	rpcTimeout = time.Duration(sec)*time.Second + transitProbeRPCHeadroom
	if effective < rpcTimeout {
		rpcTimeout = effective
	}
	return sec, rpcTimeout
}

type ipHealthStore interface {
	ListChainsUsingNode(ctx context.Context, nodeID int64, enabledOnly bool) ([]store.Chain, error)
	ListIPChecks(ctx context.Context, nodeID int64, limit int) ([]store.IPCheck, error)
}

type activeIPCheckKey struct {
	ip     string
	family string
	port   int
}

// NodeProbeTarget describes a public TCP/TLS entry port and its associated SNI
// to probe during external IP reachability checks.
type NodeProbeTarget struct {
	Port int
	SNI  string
}

// ResolveNodeProbeTargets returns the deduplicated sorted public TCP/TLS probe targets
// (port + SNI) that node exposes across enabled, non-blackhole chains where it serves
// as hop 0. Loopback-only (security_mode="none") and UDP-only inbounds are skipped.
func ResolveNodeProbeTargets(node store.Node, chains []store.Chain, allNodes []store.Node) []NodeProbeTarget {
	return ResolveNodeProbeTargetsWithRegistry(effectiveCoreRegistry(nil), node, chains, allNodes)
}

// ResolveNodeProbeTargetsWithRegistry behaves like ResolveNodeProbeTargets using reg.
func ResolveNodeProbeTargetsWithRegistry(reg *core.Registry, node store.Node, chains []store.Chain, allNodes []store.Node) []NodeProbeTarget {
	reg = effectiveCoreRegistry(reg)
	coreType := normalizeNodeCoreType(node.CoreType)
	if node.ID <= 0 || len(chains) == 0 || coreType == core.CoreTypeNone {
		return nil
	}
	nodeByID := buildProbeNodeIndex(node, allNodes)
	var ownInbounds []core.ClientInboundDescriptor
	if coreType == core.CoreTypeXray || coreType == core.CoreTypeSingbox {
		ownInbounds, _ = core.ResolveNodeClientInbounds(reg, core.NodeContextFromNode(minimalXrayNodeConfig(node)))
	}

	byPort := make(map[int]string)
	for _, c := range chains {
		if !isActiveProbeEntryChain(c, node.ID) {
			continue
		}
		port, sni, ok := resolveChainNodeProbeTarget(reg, node, coreType, ownInbounds, c, nodeByID)
		if !ok || port < 1 || port > 65535 {
			continue
		}
		if prev, exists := byPort[port]; !exists || (prev == "" && sni != "") {
			byPort[port] = sni
		}
	}
	return sortedProbeTargetsFromMap(byPort)
}

func buildProbeNodeIndex(node store.Node, allNodes []store.Node) map[int64]store.Node {
	if len(allNodes) == 0 {
		return nil
	}
	nodeByID := make(map[int64]store.Node, len(allNodes)+1)
	for _, n := range allNodes {
		nodeByID[n.ID] = n
	}
	nodeByID[node.ID] = node
	return nodeByID
}

func isActiveProbeEntryChain(c store.Chain, nodeID int64) bool {
	if !c.Enabled || strings.EqualFold(strings.TrimSpace(c.EgressMode), topology.ChainModeBlackhole) {
		return false
	}
	hops := sortedStoreChainHops(c.Hops)
	return len(hops) > 0 && hops[0].IsNode() && hops[0].NodeIDValue() == nodeID
}

func sortedProbeTargetsFromMap(byPort map[int]string) []NodeProbeTarget {
	if len(byPort) == 0 {
		return nil
	}
	targets := make([]NodeProbeTarget, 0, len(byPort))
	for port, sni := range byPort {
		targets = append(targets, NodeProbeTarget{Port: port, SNI: sni})
	}
	sort.Slice(targets, func(i, j int) bool {
		return targets[i].Port < targets[j].Port
	})
	return targets
}

func resolveChainNodeProbeTarget(
	reg *core.Registry,
	node store.Node,
	coreType string,
	ownInbounds []core.ClientInboundDescriptor,
	c store.Chain,
	nodeByID map[int64]store.Node,
) (int, string, bool) {
	if coreType == core.CoreTypeHAProxy {
		port := effectiveHAProxyEntryPort(c.EntryPort, node)
		sni := ""
		if nodeByID != nil {
			if snis := chainTerminatingDownstreamSNIs(reg, c, node.ID, nodeByID); len(snis) > 0 {
				sni = snis[0]
			}
		}
		return port, sni, true
	}
	if len(ownInbounds) > 0 {
		desc, found := core.FindClientInbound(ownInbounds, c.ClientInboundTag)
		if found {
			if desc.SecurityMode == topology.SecurityModeNone || desc.Network == core.InboundNetworkUDP {
				return 0, "", false
			}
			port := c.EntryPort
			switch {
			case coreType == core.CoreTypeSingbox && desc.ListenPort > 0:
				port = desc.ListenPort
			case strings.TrimSpace(c.ClientInboundTag) != "":
				if desc.BehindSNIMux {
					port = ipmgmt.DefaultProbePort
				} else {
					port = desc.ListenPort
				}
			case port == 0:
				port = ipmgmt.DefaultProbePort
			}
			return port, desc.SNI, true
		}
	}
	port := c.EntryPort
	if port == 0 {
		port = ipmgmt.DefaultProbePort
	}
	return port, strings.TrimSpace(node.RealitySNI), true
}

// ResolveNodeProbePorts returns the deduplicated sorted public entry ports that
// nodeID exposes across enabled, non-blackhole chains where it serves as hop 0.
// Chains with entry_port == 0 map to ipmgmt.DefaultProbePort (443) even when the
// node uses exit_sni_mux, never DirectPort (8443) or TransitPort (8444).
func ResolveNodeProbePorts(nodeID int64, chains []store.Chain) []int {
	if nodeID <= 0 || len(chains) == 0 {
		return nil
	}
	seen := make(map[int]struct{})
	var ports []int
	for _, c := range chains {
		port, ok := resolveChainEntryProbePort(c, nodeID)
		if !ok {
			continue
		}
		if _, exists := seen[port]; exists {
			continue
		}
		seen[port] = struct{}{}
		ports = append(ports, port)
	}
	if len(ports) == 0 {
		return nil
	}
	sort.Ints(ports)
	return ports
}

func resolveChainEntryProbePort(c store.Chain, nodeID int64) (int, bool) {
	if !c.Enabled || strings.EqualFold(strings.TrimSpace(c.EgressMode), topology.ChainModeBlackhole) {
		return 0, false
	}
	isEntry := false
	for _, h := range c.Hops {
		if h.HopOrder == 0 && h.IsNode() && h.NodeIDValue() == nodeID {
			isEntry = true
			break
		}
	}
	if !isEntry {
		return 0, false
	}
	port := c.EntryPort
	if port == 0 {
		port = ipmgmt.DefaultProbePort
	}
	if port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

// IsNodeIPHealthy evaluates whether all active (canonical IP, family, entry port)
// pairs on node have passing latest IP check results. Idle, transit-only,
// disabled/blackhole-only, or unconfigured-IP nodes return true.
func IsNodeIPHealthy(ctx context.Context, st *store.Store, node *store.Node) bool {
	if st == nil {
		return true
	}
	return evaluateIPHealthyWithStoreAndRegistry(ctx, st, effectiveCoreRegistry(nil), node)
}

func (p *Prober) evaluateIPHealthy(ctx context.Context, node *store.Node) bool {
	s := p.syncer
	if s == nil || s.store == nil {
		return true
	}
	return evaluateIPHealthyWithStoreAndRegistry(ctx, s.store, s.effectiveRegistry(), node)
}

func evaluateIPHealthyWithStore(ctx context.Context, st ipHealthStore, node *store.Node) bool {
	return evaluateIPHealthyWithStoreAndRegistry(ctx, st, effectiveCoreRegistry(nil), node)
}

func evaluateIPHealthyWithStoreAndRegistry(ctx context.Context, st ipHealthStore, reg *core.Registry, node *store.Node) bool {
	if st == nil || node == nil || normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return true
	}
	activeV4, hasV4 := parseCanonicalIP(node.PublicIPv4)
	activeV6, hasV6 := parseCanonicalIP(node.PublicIPv6)
	if !hasV4 && !hasV6 {
		return true
	}

	var activePorts map[int]struct{}
	var (
		chains    []store.Chain
		chainsErr error
	)
	if cycle := collectCycleSnapshotFromContext(ctx); cycle != nil {
		chains = filterEnabledChainsUsingNode(cycle.chains, node.ID)
	} else {
		chains, chainsErr = st.ListChainsUsingNode(ctx, node.ID, true)
	}
	if chainsErr == nil {
		targets := ResolveNodeProbeTargetsWithRegistry(reg, *node, chains, nil)
		if len(targets) == 0 {
			return true
		}
		activePorts = make(map[int]struct{}, len(targets))
		for _, target := range targets {
			activePorts[target.Port] = struct{}{}
		}
	}

	checks, err := st.ListIPChecks(ctx, node.ID, max(len(activePorts)*20, 200))
	if err != nil || len(checks) == 0 {
		return true
	}
	return !hasFailingActiveIPCheck(checks, activeV4, hasV4, activeV6, hasV6, activePorts)
}

func hasFailingActiveIPCheck(
	checks []store.IPCheck,
	activeV4 netip.Addr,
	hasV4 bool,
	activeV6 netip.Addr,
	hasV6 bool,
	activePorts map[int]struct{},
) bool {
	latestByKey := make(map[activeIPCheckKey]store.IPCheck)
	for _, c := range checks {
		checkIP, fam, ok := canonicalActiveIPCheckIdentity(c, activeV4, hasV4, activeV6, hasV6)
		if !ok {
			continue
		}
		if activePorts != nil {
			if _, active := activePorts[c.Port]; !active {
				continue
			}
		}
		key := activeIPCheckKey{
			ip:     checkIP.String(),
			family: fam,
			port:   c.Port,
		}
		if cur, exists := latestByKey[key]; !exists || isNewerIPCheck(c, cur) {
			latestByKey[key] = c
		}
	}
	for _, latest := range latestByKey {
		if !latest.OK {
			return true
		}
	}
	return false
}

func parseCanonicalIP(raw string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func canonicalActiveIPCheckIdentity(
	c store.IPCheck,
	activeV4 netip.Addr,
	hasV4 bool,
	activeV6 netip.Addr,
	hasV6 bool,
) (netip.Addr, string, bool) {
	checkIP, ok := parseCanonicalIP(c.IP)
	if !ok {
		return netip.Addr{}, "", false
	}
	fam := strings.ToLower(strings.TrimSpace(c.Family))
	switch fam {
	case ipmgmt.FamilyIPv4:
		if hasV4 && checkIP == activeV4 {
			return checkIP, fam, true
		}
		return netip.Addr{}, "", false
	case ipmgmt.FamilyIPv6:
		if hasV6 && checkIP == activeV6 {
			return checkIP, fam, true
		}
		return netip.Addr{}, "", false
	case "":
		if hasV4 && checkIP == activeV4 {
			return checkIP, ipmgmt.FamilyIPv4, true
		}
		if hasV6 && checkIP == activeV6 {
			return checkIP, ipmgmt.FamilyIPv6, true
		}
		return netip.Addr{}, "", false
	default:
		return netip.Addr{}, "", false
	}
}

func isNewerIPCheck(candidate, current store.IPCheck) bool {
	if !candidate.CheckedAt.Equal(current.CheckedAt) {
		return candidate.CheckedAt.After(current.CheckedAt)
	}
	return candidate.ID > current.ID
}
