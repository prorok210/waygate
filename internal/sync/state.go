package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
)

const maxPersistedErrorRunes = 256

type loadedCluster struct {
	state          topology.ClusterState
	storeNodes     []store.Node
	nodeContexts   map[int64]core.NodeContext
	compiled       *topology.CompiledCluster
	haproxyMirrors map[int64]core.HAProxyMirrorConfig
	registry       *core.Registry
}

func (lc *loadedCluster) nodeChainRoutingSig(nodeName string) string {
	if lc == nil {
		return ""
	}
	if lc.compiled != nil {
		return lc.compiled.NodeChainRoutingSig(nodeName)
	}
	return topology.ComputeNodeChainRoutingSigWithOptions(lc.state, nodeName, topology.CompileOptions{
		ResolveNodeParser: effectiveCoreRegistry(lc.registry).NodeParserResolver(),
	})
}

func (lc *loadedCluster) buildInboundUsers(nodeName string) ([]topology.InboundUserList, error) {
	if lc != nil && lc.compiled != nil {
		return lc.compiled.BuildNodeInboundUsers(nodeName)
	}
	var reg *core.Registry
	if lc != nil {
		reg = lc.registry
	}
	return xray.BuildInboundUsersWithOptions(lc.state, nodeName, topology.CompileOptions{
		ResolveNodeParser: effectiveCoreRegistry(reg).NodeParserResolver(),
	})
}

type dnsValidationMode uint8

const (
	dnsValidationBlocking dnsValidationMode = iota
	dnsValidationNonBlockingBestEffort
	dnsValidationRequireCached
)

type loadClusterOpts struct {
	decryptSecrets    bool
	onlyNodeID        int64
	allowUnconfigured bool
	dnsMode           dnsValidationMode
}

// loadClusterState loads cluster nodes, subscriptions, and chains, and (when decryptSecrets is true)
// decrypts REALITY private keys and external gateway configs via crypto.Box.
// If onlyNodeID > 0, only that node's REALITY private key is decrypted (for single-node sync);
// otherwise all enabled nodes' REALITY private keys are decrypted (for full cluster reconcile).
func (s *ClusterSyncer) loadClusterState(ctx context.Context, decryptSecrets bool, onlyNodeID int64) (*loadedCluster, error) {
	return s.loadClusterStateWithOpts(ctx, decryptSecrets, onlyNodeID, false)
}

func (s *ClusterSyncer) loadClusterStateWithOpts(ctx context.Context, decryptSecrets bool, onlyNodeID int64, allowUnconfigured bool) (*loadedCluster, error) {
	return s.loadClusterStateWithConfig(ctx, loadClusterOpts{
		decryptSecrets:    decryptSecrets,
		onlyNodeID:        onlyNodeID,
		allowUnconfigured: allowUnconfigured,
	})
}

func (s *ClusterSyncer) loadClusterStateWithConfig(ctx context.Context, opts loadClusterOpts) (*loadedCluster, error) {
	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	return s.buildLoadedClusterFromSnapshot(ctx, snap, opts)
}

func (s *ClusterSyncer) buildLoadedClusterFromSnapshot(ctx context.Context, snap *store.ClusterSnapshot, opts loadClusterOpts) (*loadedCluster, error) {
	if snap == nil {
		return nil, fmt.Errorf("%w: cluster snapshot is required", ErrInvalidConfig)
	}
	nodeConfigs, nodeContexts, err := s.buildClusterNodeConfigsWithOpts(snap.Nodes, opts.decryptSecrets, opts.onlyNodeID, opts.allowUnconfigured)
	if err != nil {
		return nil, err
	}

	clusterIPs := topology.CollectClusterIPs(nodeConfigs)
	if opts.decryptSecrets && s.resolveIPs != nil {
		if err := s.validateExternalRealityDests(ctx, nodeConfigs, clusterIPs, opts.onlyNodeID, opts.dnsMode); err != nil {
			return nil, err
		}
	}

	now := s.now().UTC()
	var (
		chainConfigs []topology.ChainConfig
		bindings     []topology.SubscriptionBinding
	)
	if len(snap.Chains) > 0 {
		chainConfigs, err = s.buildClusterChainConfigs(ctx, snap.Chains, snap.Gateways, clusterIPs, opts.decryptSecrets, opts.dnsMode)
		if err != nil {
			return nil, err
		}
		effectiveBindings := mergeEffectiveSubscriptionChains(snap.Subscriptions, snap.SubscriptionChains, snap.AccessGroupChains)
		bindings = buildSubscriptionBindings(snap.Subscriptions, effectiveBindings, now)
	}

	defaults := s.effectiveCoreDefaults()
	routingProfiles, nodeRoutingProfiles, rpErr := convertStoreRoutingProfiles(snap.RoutingProfiles, snap.NodeRoutingProfiles)
	if rpErr != nil {
		return nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "invalid routing profile configuration",
			Err:    rpErr,
		}
	}
	state := topology.ClusterState{
		Nodes:               nodeConfigs,
		Chains:              chainConfigs,
		Bindings:            bindings,
		APIPort:             s.apiPort,
		XHTTPPath:           defaults.XHTTPPath,
		XHTTPMode:           defaults.XHTTPMode,
		XPaddingBytes:       defaults.XPaddingBytes,
		Fingerprint:         defaults.Fingerprint,
		RoutingProfiles:     routingProfiles,
		NodeRoutingProfiles: nodeRoutingProfiles,
	}
	rpGateways, rpGWErr := s.resolveRoutingProfileGateways(ctx, state, snap.Gateways, clusterIPs, opts.decryptSecrets, opts.dnsMode)
	if rpGWErr != nil {
		return nil, rpGWErr
	}
	state.RoutingGatewayConfigs = rpGateways
	compiled, err := s.compileLoadedClusterOnce(&state, nodeContexts, opts)
	if err != nil {
		return nil, err
	}

	return &loadedCluster{
		state:          state,
		storeNodes:     snap.Nodes,
		nodeContexts:   nodeContexts,
		compiled:       compiled,
		haproxyMirrors: buildHAProxyMirrorsMap(snap.Mirrors, s.effectiveHAProxyMirrorPort()),
		registry:       s.effectiveRegistry(),
	}, nil
}

func (s *ClusterSyncer) compileLoadedClusterOnce(
	state *topology.ClusterState,
	nodeContexts map[int64]core.NodeContext,
	opts loadClusterOpts,
) (*topology.CompiledCluster, error) {
	reg := s.effectiveRegistry()
	// Sync structured core_config_json into legacy NodeConfig fields ONCE per cluster snapshot
	// so every node render hits the O(1) CompiledCluster fast-path without O(N^2) JSON re-marshaling.
	syncedNodes := make([]topology.NodeConfig, len(state.Nodes))
	copy(syncedNodes, state.Nodes)
	for i := range syncedNodes {
		if !syncedNodes[i].Enabled || normalizeNodeCoreType(syncedNodes[i].CoreType) == core.CoreTypeNone {
			continue
		}
		if err := core.SyncNodeConfig(reg, &syncedNodes[i]); err != nil {
			return nil, err
		}
	}
	syncedState := *state
	syncedState.Nodes = syncedNodes
	requireGateways := opts.decryptSecrets && opts.onlyNodeID == 0
	cc, err := core.CompileClusterWithOptions(reg, syncedState, core.CompileOptions{
		RequireGateways: requireGateways,
	})
	if err != nil {
		return nil, err
	}
	state.Nodes = syncedNodes
	for _, n := range syncedNodes {
		if nc, ok := nodeContexts[n.ID]; ok {
			nc.Node = n
			nc.CoreType = n.CoreType
			nc.CoreConfigJSON = n.CoreConfigJSON
			nc.ConfigMode = n.ConfigMode
			nc.ConfigTemplate = n.ConfigTemplate
			nodeContexts[n.ID] = nc
		}
	}
	s.compileCount.Add(1)
	return cc, nil
}

func (s *ClusterSyncer) loadGraphChainState(
	ctx context.Context,
	chains []store.Chain,
	subs []store.Subscription,
	clusterIPs []netip.Addr,
	decryptSecrets bool,
	now time.Time,
) ([]topology.ChainConfig, []topology.SubscriptionBinding, error) {
	gateways, err := s.store.ListExternalGateways(ctx)
	if err != nil {
		return nil, nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: list external gateways: %w", err),
		}
	}
	subChains, err := s.store.ListAllSubscriptionChains(ctx)
	if err != nil {
		return nil, nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: list subscription chains: %w", err),
		}
	}
	groupChains, err := s.store.ListAllAccessGroupChains(ctx)
	if err != nil {
		return nil, nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: list access group chains: %w", err),
		}
	}
	chainConfigs, err := s.buildClusterChainConfigs(ctx, chains, gateways, clusterIPs, decryptSecrets, dnsValidationBlocking)
	if err != nil {
		return nil, nil, err
	}
	effectiveBindings := mergeEffectiveSubscriptionChains(subs, subChains, groupChains)
	return chainConfigs, buildSubscriptionBindings(subs, effectiveBindings, now), nil
}

func (s *ClusterSyncer) buildClusterChainConfigs(
	ctx context.Context,
	chains []store.Chain,
	gateways []store.ExternalGateway,
	clusterIPs []netip.Addr,
	decryptSecrets bool,
	dnsMode dnsValidationMode,
) ([]topology.ChainConfig, error) {
	gwByID := make(map[int64]store.ExternalGateway, len(gateways))
	for _, gw := range gateways {
		gwByID[gw.ID] = gw
	}
	parsedByGW := make(map[int64]*upstream.ParsedUpstream)

	out := make([]topology.ChainConfig, 0, len(chains))
	for _, c := range chains {
		cc := topology.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        derefInt64(c.GatewayID),
			Enabled:          c.Enabled,
			Hops:             make([]topology.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			kind := h.Kind
			if h.IsGateway() {
				kind = topology.ChainHopKindGateway
			} else if h.IsNode() {
				kind = topology.ChainHopKindNode
			}
			var gwConfig *upstream.NormalizedConfig
			if decryptSecrets && c.Enabled && c.EgressMode != topology.ChainModeBlackhole && h.IsGateway() {
				tag := fmt.Sprintf("gw-c%d-h%d", c.ID, h.HopOrder)
				resolved, err := s.resolveGatewaySpecByID(ctx, c.ID, h.GatewayIDValue(), tag, gwByID, parsedByGW, clusterIPs, dnsMode)
				if err != nil {
					return nil, err
				}
				gwConfig = resolved
			}
			cc.Hops[i] = topology.ChainHopConfig{
				HopOrder:                  h.HopOrder,
				Kind:                      kind,
				NodeID:                    h.NodeIDValue(),
				GatewayID:                 h.GatewayIDValue(),
				GatewayConfig:             gwConfig,
				TransitFamily:             h.TransitFamily,
				TransitInboundTag:         h.TransitInboundTag,
				FallbackTransitInboundTag: h.FallbackTransitInboundTag,
				TransitUUID:               h.TransitUUID,
				PoolGroup:                 h.PoolGroup,
				PoolStrategy:              h.PoolStrategy,
				TransitProtocol:           h.TransitProtocol,
			}
		}
		if decryptSecrets && c.Enabled && c.EgressMode == topology.ChainModeGateway {
			gwConfig, err := s.resolveGatewaySpecByID(
				ctx,
				c.ID,
				derefInt64(c.GatewayID),
				fmt.Sprintf("egress-c%d", c.ID),
				gwByID,
				parsedByGW,
				clusterIPs,
				dnsMode,
			)
			if err != nil {
				return nil, err
			}
			cc.GatewayConfig = gwConfig
		}
		out = append(out, cc)
	}
	return out, nil
}

func (s *ClusterSyncer) resolveGatewaySpecByID(
	ctx context.Context,
	chainID int64,
	gwID int64,
	tag string,
	gwByID map[int64]store.ExternalGateway,
	parsedByGW map[int64]*upstream.ParsedUpstream,
	clusterIPs []netip.Addr,
	dnsMode dnsValidationMode,
) (*upstream.NormalizedConfig, error) {
	if gwID <= 0 {
		return nil, fmt.Errorf("sync: chain %d gateway %q has no gateway_id", chainID, tag)
	}
	gw, ok := gwByID[gwID]
	if !ok {
		return nil, fmt.Errorf("sync: chain %d references missing gateway %d", chainID, gwID)
	}
	parsed, cached := parsedByGW[gw.ID]
	if !cached {
		if gw.ConfigEnc == "" {
			return nil, &ReconcileError{
				Stage:  ReconcileStageValidate,
				Reason: "gateway config decryption failed",
				Err:    fmt.Errorf("sync: gateway %d for chain %d missing encrypted config", gw.ID, chainID),
			}
		}
		plainCfg, err := s.box.DecryptStringV2(gw.ConfigEnc, store.AADExternalGatewayConfig(gw.ID))
		if err != nil {
			return nil, &ReconcileError{
				Stage:  ReconcileStageValidate,
				Reason: "gateway config decryption failed",
				Err:    fmt.Errorf("sync: decrypt gateway %d config for chain %d failed", gw.ID, chainID),
			}
		}
		parsed, err = s.parseGatewayConfigForSync(ctx, plainCfg, clusterIPs, dnsMode)
		if err != nil {
			return nil, fmt.Errorf("sync: validate gateway %d for chain %d: %w", gw.ID, chainID, err)
		}
		if gw.Protocol != "" && parsed.Protocol != gw.Protocol {
			return nil, fmt.Errorf("sync: gateway %d protocol mismatch", gw.ID)
		}
		parsedByGW[gw.ID] = parsed
	}
	spec, err := parsed.Spec()
	if err != nil {
		return nil, fmt.Errorf("sync: extract gateway spec %q for chain %d: %w", tag, chainID, err)
	}
	return spec, nil
}

func (s *ClusterSyncer) resolveGatewayOutboundByID(
	ctx context.Context,
	chainID int64,
	gwID int64,
	tag string,
	gwByID map[int64]store.ExternalGateway,
	parsedByGW map[int64]*upstream.ParsedUpstream,
	clusterIPs []netip.Addr,
	dnsMode dnsValidationMode,
) (json.RawMessage, error) {
	spec, err := s.resolveGatewaySpecByID(ctx, chainID, gwID, tag, gwByID, parsedByGW, clusterIPs, dnsMode)
	if err != nil {
		return nil, err
	}
	outboundJSON, err := spec.BuildXrayOutbound(tag)
	if err != nil {
		return nil, fmt.Errorf("sync: build gateway outbound %q for chain %d: %w", tag, chainID, err)
	}
	return outboundJSON, nil
}

func (s *ClusterSyncer) parseGatewayConfigForSync(
	ctx context.Context,
	plainCfg string,
	clusterIPs []netip.Addr,
	dnsMode dnsValidationMode,
) (*upstream.ParsedUpstream, error) {
	valOpts := upstream.ValidateOptions{ClusterIPs: clusterIPs}
	if dnsMode == dnsValidationBlocking && s.resolveIPs != nil {
		valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return s.resolveExternalIPs(ctx, host)
		}
		return upstream.ParseNormalized(plainCfg, valOpts)
	}
	parsed, err := upstream.ParseNormalized(plainCfg, valOpts)
	if err != nil {
		return nil, err
	}
	if s.resolveIPs == nil {
		return parsed, nil
	}
	resolver, err := s.cachedHostResolver(parsed.Summary.Host, dnsMode)
	if err != nil {
		return nil, err
	}
	if resolver != nil {
		valOpts.ResolveIPs = func(host string) ([]netip.Addr, error) {
			return resolver(ctx, host)
		}
		return upstream.ParseNormalized(plainCfg, valOpts)
	}
	return parsed, nil
}

func (s *ClusterSyncer) resolveExternalIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if s.dnsCache != nil {
		return s.dnsCache.ResolveFresh(ctx, host)
	}
	if s.resolveIPs != nil {
		return s.resolveIPs(ctx, host)
	}
	return nil, nil
}

func (s *ClusterSyncer) cachedHostResolver(host string, dnsMode dnsValidationMode) (topology.IPResolver, error) {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return nil, nil
	}
	if _, err := netip.ParseAddr(trimmed); err == nil {
		return nil, nil
	}
	switch dnsMode {
	case dnsValidationNonBlockingBestEffort:
		if s.dnsCache == nil {
			return nil, nil
		}
		ips, hit, err := s.dnsCache.LookupNonBlocking(trimmed)
		if !hit {
			return nil, nil
		}
		return func(context.Context, string) ([]netip.Addr, error) {
			return ips, err
		}, nil
	case dnsValidationRequireCached:
		if s.dnsCache == nil {
			return nil, fmt.Errorf("%w: %s", ErrDNSCacheMiss, trimmed)
		}
		ips, hit, err := s.dnsCache.LookupFreshCached(trimmed)
		if !hit {
			return nil, fmt.Errorf("%w: %s", ErrDNSCacheMiss, trimmed)
		}
		return func(context.Context, string) ([]netip.Addr, error) {
			return ips, err
		}, nil
	default:
		return nil, nil
	}
}

func buildSubscriptionBindings(subs []store.Subscription, subChains []store.SubscriptionChain, now time.Time) []topology.SubscriptionBinding {
	subByID := make(map[int64]store.Subscription, len(subs))
	for _, sub := range subs {
		subByID[sub.ID] = sub
	}
	out := make([]topology.SubscriptionBinding, 0, len(subChains))
	for _, sc := range subChains {
		sub, ok := subByID[sc.SubscriptionID]
		if !ok {
			continue
		}
		email := strings.TrimSpace(sub.XrayEmail)
		if email == "" || isProtectedTransitUser(email) {
			continue
		}
		status := effectiveSubscriptionStatus(sub, now)
		out = append(out, topology.SubscriptionBinding{
			XrayEmail:  email,
			SubToken:   sub.SubToken,
			ChainID:    sc.ChainID,
			ClientUUID: sc.ClientUUID,
			Status:     status,
			Enabled:    status == topology.UserStatusActive,
		})
	}
	return out
}

func (s *ClusterSyncer) buildClusterNodeConfigs(allNodes []store.Node, decryptSecrets bool, onlyNodeID int64) ([]topology.NodeConfig, map[int64]core.NodeContext, error) {
	return s.buildClusterNodeConfigsWithOpts(allNodes, decryptSecrets, onlyNodeID, false)
}

func (s *ClusterSyncer) buildClusterNodeConfigsWithOpts(
	allNodes []store.Node,
	decryptSecrets bool,
	onlyNodeID int64,
	allowUnconfigured bool,
) ([]topology.NodeConfig, map[int64]core.NodeContext, error) {
	nodeConfigs := make([]topology.NodeConfig, 0, len(allNodes))
	nodeContexts := make(map[int64]core.NodeContext, len(allNodes))
	for _, n := range allNodes {
		privKey, err := s.maybeDecryptNodeKey(n, decryptSecrets, onlyNodeID, allowUnconfigured)
		if err != nil {
			return nil, nil, &ReconcileError{
				NodeID:   n.ID,
				NodeName: n.Name,
				Stage:    ReconcileStageValidate,
				Reason:   "node key decryption failed",
				Err:      err,
			}
		}
		tmpl, _, err := s.maybeDecryptNodeTemplate(n, decryptSecrets, onlyNodeID)
		if err != nil {
			return nil, nil, &ReconcileError{
				NodeID:   n.ID,
				NodeName: n.Name,
				Stage:    ReconcileStageValidate,
				Reason:   "node config template decryption failed",
				Err:      err,
			}
		}

		coreType := normalizeNodeCoreType(n.CoreType)
		configMode := normalizeNodeConfigMode(n.ConfigMode)

		nc := topology.NodeConfig{
			ID:                n.ID,
			Name:              n.Name,
			CoreType:          coreType,
			CoreConfigJSON:    n.CoreConfigJSON,
			ConfigMode:        configMode,
			ConfigTemplate:    tmpl,
			TLSCertsDir:       s.nodeTLSCertsDir(n.ID),
			PublicIPv4:        n.PublicIPv4,
			PublicIPv6:        n.PublicIPv6,
			PublicDomain:      n.PublicDomain,
			PublishIPv6:       n.PublishIPv6,
			WGIP:              n.WGIP,
			RealityMode:       n.RealityMode,
			RealitySNI:        n.RealitySNI,
			RealityDest:       n.RealityDest,
			CoverTLSPort:      n.CoverTLSPort,
			ExitSNIMux:        n.ExitSNIMux,
			DirectPort:        n.DirectPort,
			TransitPort:       n.TransitPort,
			ClientTransport:   n.ClientTransport,
			TransitTransport:  n.TransitTransport,
			RealityPrivateKey: privKey,
			RealityPublicKey:  n.RealityPublicKey,
			RealityShortID:    n.RealityShortID,
			HostLabelBase:     n.HostLabelBase,
			Enabled:           n.Enabled,
		}
		nctx := core.NodeContextFromNode(nc)
		if coreType == core.CoreTypeSingbox {
			nctx.BuildTags = singboxBuildTagsFromNode(n)
		}
		nodeConfigs = append(nodeConfigs, nc)
		nodeContexts[n.ID] = nctx
	}
	return nodeConfigs, nodeContexts, nil
}

func normalizeNodeCoreType(raw string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if ct == "" {
		return core.CoreTypeXray
	}
	return ct
}

func normalizeNodeConfigMode(raw string) string {
	cm := strings.ToLower(strings.TrimSpace(raw))
	if cm == "" {
		return core.ConfigModeManaged
	}
	return cm
}

func (s *ClusterSyncer) maybeDecryptNodeKey(
	n store.Node,
	decryptSecrets bool,
	onlyNodeID int64,
	allowUnconfigured bool,
) (string, error) {
	needKey := decryptSecrets && ((onlyNodeID > 0 && n.ID == onlyNodeID) || (onlyNodeID == 0 && n.Enabled))
	if !needKey {
		return "", nil
	}
	coreType := normalizeNodeCoreType(n.CoreType)
	configMode := normalizeNodeConfigMode(n.ConfigMode)
	if n.RealityPrivateKeyEnc == "" {
		if isUnconfiguredInitialCoreSwitchNode(s.effectiveRegistry(), n) {
			if allowUnconfigured {
				return "", nil
			}
			return "", fmt.Errorf("sync: node %q missing encrypted reality private key", n.Name)
		}
		if (coreType == core.CoreTypeXray || coreType == core.CoreTypeSingbox) && configMode != core.ConfigModeRaw && nodeRequiresRealityPrivateKeyForCore(s.effectiveRegistry(), coreType, n.CoreConfigJSON) {
			return "", fmt.Errorf("sync: node %q missing encrypted reality private key", n.Name)
		}
		return "", nil
	}
	plainKey, err := s.box.DecryptStringV2(n.RealityPrivateKeyEnc, store.AADNodeRealityPrivateKey(n.ID))
	if err != nil {
		return "", fmt.Errorf("sync: decrypt reality private key for node %q failed", n.Name)
	}
	return plainKey, nil
}

func nodeRequiresRealityPrivateKeyForCore(reg *core.Registry, coreType, coreConfigJSON string) bool {
	return topology.NodeHasEnabledRealityInboundWithResolver(topology.NodeConfig{
		CoreType:       coreType,
		CoreConfigJSON: coreConfigJSON,
	}, effectiveCoreRegistry(reg).NodeParserResolver())
}

func (s *ClusterSyncer) maybeDecryptNodeTemplate(n store.Node, decryptSecrets bool, onlyNodeID int64) (string, bool, error) {
	needTemplate := decryptSecrets && ((onlyNodeID > 0 && n.ID == onlyNodeID) || (onlyNodeID == 0 && n.Enabled))
	if !needTemplate {
		return "", false, nil
	}
	if strings.TrimSpace(n.ConfigTemplateEnc) == "" {
		return "", true, nil
	}
	plain, err := s.box.DecryptStringV2(n.ConfigTemplateEnc, store.AADNodeConfigTemplate(n.ID))
	if err != nil {
		return "", false, fmt.Errorf("sync: decrypt config template for node %q failed", n.Name)
	}
	return plain, true, nil
}

func (s *ClusterSyncer) validateExternalRealityDests(
	ctx context.Context,
	nodeConfigs []topology.NodeConfig,
	clusterIPs []netip.Addr,
	onlyNodeID int64,
	dnsMode dnsValidationMode,
) error {
	for _, nc := range nodeConfigs {
		ct := normalizeNodeCoreType(nc.CoreType)
		if ct != core.CoreTypeXray && ct != core.CoreTypeSingbox {
			continue
		}
		needValidate := (onlyNodeID > 0 && nc.ID == onlyNodeID) || (onlyNodeID == 0 && nc.Enabled)
		if !needValidate {
			continue
		}
		for _, dest := range topology.CollectNodeExternalRealityDestsWithResolver(nc, s.effectiveRegistry().NodeParserResolver()) {
			resolver, err := s.externalDestResolver(dest, dnsMode)
			if err == nil {
				err = topology.ValidateExternalDestWithResolver(ctx, dest, clusterIPs, resolver)
			}
			if err != nil {
				wrapped := fmt.Errorf("sync: validate external reality_dest %q for node %q: %w", dest, nc.Name, err)
				return &ReconcileError{
					NodeID:   nc.ID,
					NodeName: nc.Name,
					Stage:    ReconcileStageValidate,
					Reason:   SanitizeReconcileText(err.Error()),
					Err:      wrapped,
				}
			}
		}
	}
	return nil
}

func splitExternalDestHost(dest string) (string, bool) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(dest))
	if err != nil {
		return "", false
	}
	return host, true
}

func (s *ClusterSyncer) externalDestResolver(dest string, dnsMode dnsValidationMode) (topology.IPResolver, error) {
	if dnsMode == dnsValidationBlocking {
		return s.resolveExternalIPs, nil
	}
	host, ok := splitExternalDestHost(dest)
	if !ok {
		return nil, nil
	}
	return s.cachedHostResolver(host, dnsMode)
}

func effectiveSubscriptionStatus(sub store.Subscription, now time.Time) string {
	// Fail-closed: if the parent User is disabled (or not active), drop all subscriptions immediately.
	if sub.UserStatus != topology.UserStatusActive {
		return topology.UserStatusDisabled
	}
	switch sub.Status {
	case topology.UserStatusDisabled:
		return topology.UserStatusDisabled
	case topology.UserStatusExpired:
		return topology.UserStatusExpired
	case topology.UserStatusLimited:
		return topology.UserStatusLimited
	case topology.UserStatusActive:
	default:
		return topology.UserStatusDisabled
	}
	if sub.ExpireAt != nil && !sub.ExpireAt.IsZero() && !now.Before(sub.ExpireAt.UTC()) {
		return topology.UserStatusExpired
	}
	if sub.TrafficLimitBytes > 0 && sub.TrafficUsedBytes >= sub.TrafficLimitBytes {
		return topology.UserStatusLimited
	}
	return topology.UserStatusActive
}

// FormatSubscriptionXrayEmail returns a deterministic, sanitized "<username>/<sub-name>"
// identifier suitable for Xray's email field, guaranteed non-empty and never prefixed
// with "transit-" or "egress-".
func FormatSubscriptionXrayEmail(username, subName string) string {
	cleanUser := sanitizeXrayEmailSegment(username, "user")
	lowerUser := strings.ToLower(cleanUser)
	if lowerUser == "transit" || lowerUser == "egress" || lowerUser == "chain" ||
		strings.HasPrefix(lowerUser, "transit-") ||
		strings.HasPrefix(lowerUser, "egress-") ||
		strings.HasPrefix(lowerUser, "chain-") {
		cleanUser = "u-" + cleanUser
	}
	cleanSub := sanitizeXrayEmailSegment(subName, "sub")
	combined := cleanUser + "/" + cleanSub
	if len(combined) > 128 {
		combined = strings.TrimRight(combined[:128], "-.")
		if !strings.Contains(combined, "/") {
			combined = cleanUser[:min(len(cleanUser), 60)] + "/sub"
		}
	}
	return combined
}

// NextSubscriptionXrayEmail generates a unique Xray email for (username, subName),
// appending "-<n>" on collision against existing subscriptions in store.
func NextSubscriptionXrayEmail(ctx context.Context, st *store.Store, username, subName string) (string, error) {
	if st == nil {
		return "", fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	base := FormatSubscriptionXrayEmail(username, subName)
	_, err := st.GetSubscriptionByXrayEmail(ctx, base)
	if errors.Is(err, store.ErrNotFound) {
		return base, nil
	}
	if err != nil {
		return "", fmt.Errorf("sync: check xray_email availability: %w", err)
	}
	for n := 2; n <= 10000; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		_, err := st.GetSubscriptionByXrayEmail(ctx, candidate)
		if errors.Is(err, store.ErrNotFound) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("sync: check xray_email availability: %w", err)
		}
	}
	return "", fmt.Errorf("sync: unable to allocate unique xray_email for %q", base)
}

func isAllowedXraySegmentByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		c == '_' || c == '.' || c == '@'
}

func sanitizeXrayEmailSegment(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	var b strings.Builder
	prevDash := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if isAllowedXraySegmentByte(c) {
			b.WriteByte(c)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	cleaned := strings.Trim(b.String(), "-.")
	if len(cleaned) > 60 {
		cleaned = strings.TrimRight(cleaned[:60], "-.")
	}
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

func isProtectedInboundTag(tag string) bool {
	lower := strings.ToLower(strings.TrimSpace(tag))
	return strings.HasPrefix(lower, "transit") || lower == "api"
}

func isProtectedTransitUser(email string) bool {
	lower := strings.ToLower(strings.TrimSpace(email))
	return strings.HasPrefix(lower, "egress-") ||
		strings.HasPrefix(lower, "transit-") ||
		strings.HasPrefix(lower, "chain-")
}

func sanitizeSyncError(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeSyncText(err.Error())
}

func sanitizeSyncText(s string) string {
	return SanitizeReconcileTextMax(s, maxPersistedErrorRunes)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// computeNodeStructuralSigWithMirrors computes a deterministic, secret-free fingerprint of all
// proxy structural fields affecting node (transport, ports, REALITY params, IPs,
// encrypted private key digest, cluster transport defaults, active chain topology,
// and HAProxy SNI mirror domains touching the node). Its output is invariant to decryptSecrets
// so RestartNode and SyncUsersLive can reliably detect structural drift without decrypting secrets.
func computeNodeStructuralSigWithMirrorsAndRegistry(
	reg *core.Registry,
	node store.Node,
	state topology.ClusterState,
	chainRoutingSig string,
	haMirrors core.HAProxyMirrorConfig,
) string {
	h := sha256.New()
	writeField := func(k, v string) {
		_, _ = io.WriteString(h, k)
		_, _ = io.WriteString(h, "=")
		_, _ = io.WriteString(h, v)
		_, _ = io.WriteString(h, "\n")
	}

	transport := strings.ToLower(strings.TrimSpace(node.ClientTransport))
	if transport == "" {
		transport = topology.ClientTransportXHTTP
	}
	transitTransport := strings.ToLower(strings.TrimSpace(node.TransitTransport))
	if transitTransport == "" {
		transitTransport = topology.TransitTransportXHTTP
	}
	realityMode := strings.ToLower(strings.TrimSpace(node.RealityMode))
	if realityMode == "" {
		realityMode = topology.RealityModeSelfSteal
	}
	privKeyDigest := sha256.Sum256([]byte(node.RealityPrivateKeyEnc))
	tmplDigest := sha256.Sum256([]byte(node.ConfigTemplateEnc))

	writeField("node_id", strconv.FormatInt(node.ID, 10))
	writeField("enabled", strconv.FormatBool(node.Enabled))
	writeField("core_type", normalizeNodeCoreType(node.CoreType))
	writeField("config_mode", normalizeNodeConfigMode(node.ConfigMode))
	writeField("core_config_json", canonicalJSONForHash(node.CoreConfigJSON))
	writeField("config_template_sha256", hex.EncodeToString(tmplDigest[:]))
	writeField("client_transport", transport)
	writeField("transit_transport", transitTransport)
	writeField("reality_mode", realityMode)
	writeField("reality_sni", strings.TrimSpace(node.RealitySNI))
	writeField("reality_dest", strings.TrimSpace(node.RealityDest))
	writeField("cover_tls_port", strconv.Itoa(node.CoverTLSPort))
	writeField("exit_sni_mux", strconv.FormatBool(node.ExitSNIMux))
	writeField("direct_port", strconv.Itoa(node.DirectPort))
	writeField("transit_port", strconv.Itoa(node.TransitPort))
	writeField("public_ipv4", strings.TrimSpace(node.PublicIPv4))
	writeField("public_ipv6", strings.TrimSpace(node.PublicIPv6))
	writeField("wg_ip", strings.TrimSpace(node.WGIP))
	writeField("reality_pub", strings.TrimSpace(node.RealityPublicKey))
	writeField("reality_sid", strings.TrimSpace(node.RealityShortID))
	writeField("reality_priv_sha256", hex.EncodeToString(privKeyDigest[:]))
	writeField("api_port", strconv.Itoa(state.APIPort))
	writeField("xhttp_path", strings.TrimSpace(state.XHTTPPath))
	writeField("xhttp_mode", strings.TrimSpace(state.XHTTPMode))
	writeField("xpadding_bytes", strings.TrimSpace(state.XPaddingBytes))
	writeField("fingerprint", strings.TrimSpace(state.Fingerprint))
	writeField("chain_routing_sig", chainRoutingSig)
	writeOptionalNodeSigExtras(reg, writeField, node, haMirrors)
	writeRelevantChainTopologySig(writeField, node.ID, state)
	return hex.EncodeToString(h.Sum(nil))
}

func writeOptionalNodeSigExtras(reg *core.Registry, writeField func(string, string), node store.Node, haMirrors core.HAProxyMirrorConfig) {
	if len(haMirrors.Domains) > 0 {
		domains := append([]string(nil), haMirrors.Domains...)
		sort.Strings(domains)
		port := haMirrors.BackendPort
		if port <= 0 {
			port = proto.DefaultHAProxyMirrorLoopbackPort
		}
		writeField("haproxy_mirrors", fmt.Sprintf("%s:%d:%s", haMirrors.BackendAddr, port, strings.Join(domains, ",")))
	}
	nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
	nc.BuildTags = singboxBuildTagsFromNode(node)
	for _, field := range core.ResolveStructuralSigExtras(effectiveCoreRegistry(reg), nc) {
		writeField(field.Key, field.Value)
	}
}

func singboxBuildTagsFromNode(n store.Node) *proto.CoreBuildTags {
	raw := strings.TrimSpace(n.InstalledCoresJSON)
	if raw == "" || raw == "[]" {
		return nil
	}
	var cores []proto.InstalledCoreInfo
	if err := json.Unmarshal([]byte(raw), &cores); err != nil {
		return nil
	}
	for _, c := range cores {
		if strings.EqualFold(strings.TrimSpace(c.Type), proto.CoreTypeSingbox) && c.BuildTags != nil {
			cp := *c.BuildTags
			return &cp
		}
	}
	return nil
}

func writeRelevantChainTopologySig(writeField func(string, string), nodeID int64, state topology.ClusterState) {
	nodeByID := make(map[int64]topology.NodeConfig, len(state.Nodes))
	for _, nc := range state.Nodes {
		nodeByID[nc.ID] = nc
	}

	relevantChains := make([]topology.ChainConfig, 0, len(state.Chains))
	for _, c := range state.Chains {
		if c.Enabled && chainTouchesNode(c, nodeID) {
			relevantChains = append(relevantChains, c)
		}
	}
	sort.Slice(relevantChains, func(i, j int) bool {
		return relevantChains[i].ID < relevantChains[j].ID
	})

	for _, c := range relevantChains {
		writeField("chain", fmt.Sprintf("%d:%d:%s:%s:%d", c.ID, c.EntryPort, c.ClientInboundTag, c.EgressMode, c.GatewayID))
		for _, hop := range sortedChainHops(c.Hops) {
			writeField("hop", fmt.Sprintf("%d:%s:%d:%d:%s:%s:%s:%s",
				hop.HopOrder, hop.Kind, hop.NodeID, hop.GatewayID, hop.TransitFamily, hop.TransitInboundTag, hop.FallbackTransitInboundTag, hop.TransitUUID))
			if hop.NodeID > 0 && hop.NodeID != nodeID {
				if peer, ok := nodeByID[hop.NodeID]; ok {
					peerTransitTransport := strings.ToLower(strings.TrimSpace(peer.TransitTransport))
					if peerTransitTransport == "" {
						peerTransitTransport = topology.TransitTransportXHTTP
					}
					writeField("peer", fmt.Sprintf("%d:%t:%s:%d:%s:%s:%s:%s:%d:%s:%s:%s:%s:%s",
						peer.ID,
						peer.Enabled,
						normalizeNodeCoreType(peer.CoreType),
						peer.DirectPort,
						canonicalJSONForHash(peer.CoreConfigJSON),
						strings.TrimSpace(peer.PublicIPv4),
						strings.TrimSpace(peer.PublicIPv6),
						strings.TrimSpace(peer.WGIP),
						peer.TransitPort,
						peerTransitTransport,
						strings.TrimSpace(peer.RealitySNI),
						strings.TrimSpace(peer.RealityPublicKey),
						strings.TrimSpace(peer.RealityShortID),
						strconv.FormatBool(peer.ExitSNIMux),
					))
				}
			}
		}
	}
}

func chainTouchesNode(c topology.ChainConfig, nodeID int64) bool {
	for _, hop := range c.Hops {
		if hop.Kind != topology.ChainHopKindGateway && hop.NodeID == nodeID {
			return true
		}
	}
	return false
}

func canonicalJSONForHash(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "{}"
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return trimmed
	}
	b, err := json.Marshal(v)
	if err != nil {
		return trimmed
	}
	return string(b)
}
