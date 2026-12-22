package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

var (
	// ErrInvalidConfig indicates missing or invalid syncer/provider dependencies.
	ErrInvalidConfig = errors.New("sync: invalid configuration")

	// ErrNodeDisabled indicates a requested sync operation targeted a disabled node.
	ErrNodeDisabled = errors.New("sync: node is disabled")

	// ErrCoreNotConfigured indicates an operation requires a configured proxy core (core_type != "none").
	ErrCoreNotConfigured = errors.New("sync: node core is not configured")

	// ErrCoreUnavailable indicates the target core binary or service is unavailable on the node agent.
	ErrCoreUnavailable = errors.New("sync: requested core is unavailable on agent")

	// ErrNoEnabledNode indicates no enabled node is available for probing.
	ErrNoEnabledNode = errors.New("sync: no enabled node available")

	// ErrProtectedInbound indicates an invariant violation attempting to live-sync a protected inbound.
	ErrProtectedInbound = errors.New("sync: protected inbound cannot be modified via live user sync")

	// ErrConfigApplyFailed indicates an agent rejected or rolled back an Xray configuration push.
	ErrConfigApplyFailed = errors.New("sync: agent rejected xray config")

	// ErrRestartFailed indicates an agent failed to restart Xray cleanly.
	ErrRestartFailed = errors.New("sync: agent failed to restart xray")
)

var (
	_ metrics.SnapshotFetcher    = (*ClusterSyncer)(nil)
	_ metrics.TrafficHandler     = (*ClusterSyncer)(nil)
	_ metrics.NodeTrafficHandler = (*ClusterSyncer)(nil)
)

const (
	defaultDNSResolveTimeout   = 3 * time.Second
	maxDNSResolveTimeout       = 10 * time.Second
	transitProbeRPCHeadroom    = 2 * time.Second
	maxConcurrentTransitProbes = 8
)

// NewBoundedDNSResolver returns an xray.IPResolver backed by net.DefaultResolver.LookupNetIP
// with a bounded per-lookup timeout so SSRF/loop DNS validation cannot hang indefinitely.
func NewBoundedDNSResolver(timeout time.Duration) xray.IPResolver {
	if timeout <= 0 {
		timeout = defaultDNSResolveTimeout
	}
	if timeout > maxDNSResolveTimeout {
		timeout = maxDNSResolveTimeout
	}
	return func(ctx context.Context, host string) ([]netip.Addr, error) {
		if ctx == nil {
			ctx = context.Background()
		}
		lookupCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupNetIP(lookupCtx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, errors.New("dns resolution returned no IP addresses")
		}
		return addrs, nil
	}
}

// CoreDefaults holds dynamic global client/core transport defaults.
type CoreDefaults struct {
	Fingerprint   string
	XHTTPPath     string
	XHTTPMode     string
	XPaddingBytes string
}

// SyncerConfig configures ClusterSyncer.
type SyncerConfig struct {
	Store           *store.Store
	Box             *crypto.Box
	ClientFactory   AgentClientFactory
	Registry        *core.Registry
	DefaultProbeURL string
	// TransitPayloadProbeInterval enables rate-limited background payload-transfer
	// transit probes when > 0 (0 disables background payload probing).
	TransitPayloadProbeInterval time.Duration
	// TransitPayloadProbeBytes sets the minimum payload bytes downloaded during
	// background payload probes (0 defaults to proto.DefaultTransitPayloadBytes).
	TransitPayloadProbeBytes int
	// TransitPayloadProbeURL optionally overrides the request host/path for
	// background payload probes.
	TransitPayloadProbeURL string
	AgentTimeout           time.Duration
	Clock                  func() time.Time
	APIPort                int
	HAProxyMirrorPort      int
	XHTTPPath              string
	XHTTPMode              string
	XPaddingBytes          string
	Fingerprint            string
	// CoreDefaultsFunc optionally returns live global core defaults (default_fingerprint,
	// xhttp_path, xhttp_mode, x_padding_bytes) from runtime settings, overriding static fields.
	CoreDefaultsFunc func() CoreDefaults
	// ResolveIPs is an optional DNS resolver hook used for fail-closed SSRF/loop
	// validation of external gateway hostnames and external REALITY destinations.
	// Left nil by default so offline unit tests never perform network I/O.
	ResolveIPs func(ctx context.Context, host string) ([]netip.Addr, error)
	// OnNodeStatus is an optional hook invoked when node config sync, restart,
	// transport error, or live user sync error state changes.
	OnNodeStatus func(ctx context.Context, update NodeStatusUpdate)
	// TunnelPeerIP optionally returns the remote peer IP address observed for a
	// reverse-tunnel node's active session as a fallback when host interfaces do
	// not directly carry a public IP (e.g. NAT-ed cloud VMs).
	TunnelPeerIP func(nodeID int64) string
	// Logger optionally receives structured reconcile error logs; defaults to slog.Default().
	Logger *slog.Logger
}

// NodeStatusUpdate describes a sanitized node status transition emitted by ClusterSyncer.
type NodeStatusUpdate struct {
	NodeID          int64
	Name            string
	Enabled         bool
	XrayUp          bool
	LastSeenAt      *time.Time
	LastXrayVersion string
	LastError       string
}

// ClusterSyncer bridges PostgreSQL persistence, encryption, multi-core config generation,
// gateway probing, metrics collection, traffic/quota enforcement, and mTLS agent RPCs.
type ClusterSyncer struct {
	store                  *store.Store
	box                    *crypto.Box
	clientFactory          AgentClientFactory
	registry               *core.Registry
	defaultProbeURL        string
	transitPayloadInterval time.Duration
	transitPayloadBytes    int
	transitPayloadURL      string
	agentTimeout           time.Duration
	now                    func() time.Time
	apiPort                int
	haproxyMirrorPort      int
	xhttpPath              string
	xhttpMode              string
	xPaddingBytes          string
	fingerprint            string
	coreDefaultsFunc       func() CoreDefaults
	resolveIPs             func(ctx context.Context, host string) ([]netip.Addr, error)
	onNodeStatus           func(ctx context.Context, update NodeStatusUpdate)
	tunnelPeerIP           func(nodeID int64) string
	logger                 *slog.Logger
	tlsCertMgr             *NodeTLSCertManager

	beforeStatusReloadHook func(userID int64) // test-only hook for deterministic TOCTOU tests
	coreDownload           coreDownloadHooks  // test-only hooks for proxy_via_cp download tests

	syncMu  sync.Mutex
	quotaMu sync.Mutex

	nodeStateMu          sync.Mutex
	appliedNodes         map[int64]nodeAppliedConfig
	completedInstallJobs map[int64]string
	agentTLSCertsDirs    map[int64]string

	releaseCacheMu sync.Mutex
	releaseCache   map[string]cachedCoreReleases

	payloadProbeMu    sync.Mutex
	payloadProbeCache map[payloadProbeCacheKey]payloadProbeCacheEntry
	payloadProbeSem   chan struct{}

	dnsCache *dnsResolveCache
}

type nodeAppliedConfig struct {
	agentAddr       string
	fullHash        string
	structuralHash  string
	chainRoutingSig string
	nodeStructSig   string
}

// NewClusterSyncer validates cfg fail-closed and constructs a ClusterSyncer.
func NewClusterSyncer(cfg SyncerConfig) (*ClusterSyncer, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	if cfg.Box == nil {
		return nil, fmt.Errorf("%w: crypto box is required", ErrInvalidConfig)
	}
	if cfg.ClientFactory == nil {
		return nil, fmt.Errorf("%w: agent client factory is required", ErrInvalidConfig)
	}
	reg := cfg.Registry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	timeout := cfg.AgentTimeout
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &ClusterSyncer{
		store:                  cfg.Store,
		box:                    cfg.Box,
		clientFactory:          cfg.ClientFactory,
		registry:               reg,
		defaultProbeURL:        strings.TrimSpace(cfg.DefaultProbeURL),
		transitPayloadInterval: cfg.TransitPayloadProbeInterval,
		transitPayloadBytes:    cfg.TransitPayloadProbeBytes,
		transitPayloadURL:      strings.TrimSpace(cfg.TransitPayloadProbeURL),
		agentTimeout:           timeout,
		now:                    clock,
		apiPort:                cfg.APIPort,
		haproxyMirrorPort:      cfg.HAProxyMirrorPort,
		xhttpPath:              cfg.XHTTPPath,
		xhttpMode:              cfg.XHTTPMode,
		xPaddingBytes:          cfg.XPaddingBytes,
		fingerprint:            cfg.Fingerprint,
		coreDefaultsFunc:       cfg.CoreDefaultsFunc,
		resolveIPs:             cfg.ResolveIPs,
		onNodeStatus:           cfg.OnNodeStatus,
		tunnelPeerIP:           cfg.TunnelPeerIP,
		logger:                 cfg.Logger,
		appliedNodes:           make(map[int64]nodeAppliedConfig),
		completedInstallJobs:   make(map[int64]string),
		agentTLSCertsDirs:      make(map[int64]string),
		releaseCache:           make(map[string]cachedCoreReleases),
		payloadProbeCache:      make(map[payloadProbeCacheKey]payloadProbeCacheEntry),
		payloadProbeSem:        make(chan struct{}, maxConcurrentBackgroundPayloadProbes),
		dnsCache:               newDNSResolveCache(cfg.ResolveIPs, clock),
	}, nil
}

// SetTLSCertManager attaches the control-plane managed ACME TLS cert manager so
// config pushes pre-sync managed TLS certificates before applying core configs.
func (s *ClusterSyncer) SetTLSCertManager(mgr *NodeTLSCertManager) {
	if s == nil {
		return
	}
	s.nodeStateMu.Lock()
	s.tlsCertMgr = mgr
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) getTLSCertManager() *NodeTLSCertManager {
	if s == nil {
		return nil
	}
	s.nodeStateMu.Lock()
	mgr := s.tlsCertMgr
	s.nodeStateMu.Unlock()
	return mgr
}

func (s *ClusterSyncer) recordNodeTLSCertsDir(nodeID int64, dir string) {
	trimmed := strings.TrimSpace(dir)
	if s == nil || nodeID <= 0 || trimmed == "" {
		return
	}
	clean, err := proto.ValidateTLSCertsDir(trimmed)
	if err != nil {
		return
	}
	s.nodeStateMu.Lock()
	if s.agentTLSCertsDirs == nil {
		s.agentTLSCertsDirs = make(map[int64]string)
	}
	s.agentTLSCertsDirs[nodeID] = clean
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) nodeTLSCertsDir(nodeID int64) string {
	if s == nil || nodeID <= 0 {
		return ""
	}
	s.nodeStateMu.Lock()
	dir := s.agentTLSCertsDirs[nodeID]
	s.nodeStateMu.Unlock()
	return dir
}

func (s *ClusterSyncer) needsTLSCertsDirPrime(node store.Node) bool {
	if s == nil || node.ID <= 0 || s.clientFactory == nil || s.nodeTLSCertsDir(node.ID) != "" {
		return false
	}
	nc := core.NodeContextFromNode(storeNodeToXrayNodeConfig(node))
	specs, err := core.ResolveNodeManagedTLSSpecs(s.registry, nc)
	return err == nil && len(specs) > 0
}

func needsSingboxBuildTagsPrime(node store.Node) bool {
	return normalizeNodeCoreType(node.CoreType) == core.CoreTypeSingbox && singboxBuildTagsFromNode(node) == nil
}

func (s *ClusterSyncer) primeNodeRuntimeInfo(ctx context.Context, node store.Node) (store.Node, bool, error) {
	if s == nil || node.ID <= 0 || s.clientFactory == nil {
		return node, false, nil
	}
	needCerts := s.needsTLSCertsDirPrime(node)
	needTags := needsSingboxBuildTagsPrime(node)
	if !needCerts && !needTags {
		return node, false, nil
	}
	_, health, herr := s.fetchNodeHealth(ctx, node, "runtime_info")
	if herr != nil {
		return node, false, herr
	}
	updated := node
	changed := needCerts && s.nodeTLSCertsDir(node.ID) != ""
	if needTags && health != nil {
		if installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores); hasInstalled {
			updated.InstalledCoresJSON = installedJSON
			if singboxBuildTagsFromNode(updated) != nil {
				changed = true
			}
		}
	}
	return updated, changed, nil
}

// Close releases any idle connections held by the underlying client factory
// and stops background DNS cache refresh workers.
func (s *ClusterSyncer) Close() {
	if s == nil {
		return
	}
	if s.dnsCache != nil {
		s.dnsCache.Close()
	}
	if s.clientFactory == nil {
		return
	}
	if closer, ok := s.clientFactory.(interface{ Close() }); ok {
		closer.Close()
	}
}

// EvictNodeClient evicts any cached mTLS agent client for addr when the underlying
// client factory supports eviction (e.g. after node address update or deletion),
// and drops tracked per-node structural hash state for that address.
func (s *ClusterSyncer) EvictNodeClient(addr string) {
	if s == nil || strings.TrimSpace(addr) == "" {
		return
	}
	s.evictAppliedConfigByAddr(addr)
	if s.clientFactory == nil {
		return
	}
	if evictor, ok := s.clientFactory.(interface{ Evict(string) }); ok {
		evictor.Evict(addr)
	}
}

// EvictNode evicts all cached client connections and per-node runtime state (applied
// hashes and TLS cert dirs) for both direct and reverse-mode nodes keyed by nodeID.
func (s *ClusterSyncer) EvictNode(nodeID int64, addr string) {
	if s == nil {
		return
	}
	if nodeID > 0 {
		s.nodeStateMu.Lock()
		delete(s.appliedNodes, nodeID)
		delete(s.agentTLSCertsDirs, nodeID)
		s.nodeStateMu.Unlock()
		if s.clientFactory != nil {
			if evictor, ok := s.clientFactory.(interface{ EvictNode(int64) }); ok {
				evictor.EvictNode(nodeID)
			}
		}
	}
	if strings.TrimSpace(addr) != "" {
		s.EvictNodeClient(addr)
	}
}

func (s *ClusterSyncer) recordAppliedConfigWithChains(nodeID int64, agentAddr, fullHash, structuralHash, chainRoutingSig, nodeStructSig string) {
	if s == nil || nodeID <= 0 || fullHash == "" || structuralHash == "" {
		return
	}
	s.nodeStateMu.Lock()
	if s.appliedNodes == nil {
		s.appliedNodes = make(map[int64]nodeAppliedConfig)
	}
	s.appliedNodes[nodeID] = nodeAppliedConfig{
		agentAddr:       strings.TrimSpace(agentAddr),
		fullHash:        strings.ToLower(strings.TrimSpace(fullHash)),
		structuralHash:  strings.ToLower(strings.TrimSpace(structuralHash)),
		chainRoutingSig: chainRoutingSig,
		nodeStructSig:   nodeStructSig,
	}
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) hasAppliedBaseline(nodeID int64, agentAddr string) bool {
	prev, ok := s.getAppliedConfig(nodeID)
	return ok && prev.agentAddr == strings.TrimSpace(agentAddr)
}

func (s *ClusterSyncer) getAppliedConfig(nodeID int64) (nodeAppliedConfig, bool) {
	if s == nil || nodeID <= 0 {
		return nodeAppliedConfig{}, false
	}
	s.nodeStateMu.Lock()
	defer s.nodeStateMu.Unlock()
	st, ok := s.appliedNodes[nodeID]
	return st, ok
}

func (s *ClusterSyncer) clearAppliedConfig(nodeID int64) {
	if s == nil || nodeID <= 0 {
		return
	}
	s.nodeStateMu.Lock()
	delete(s.appliedNodes, nodeID)
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) evictAppliedConfigByAddr(addr string) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return
	}
	s.nodeStateMu.Lock()
	for id, st := range s.appliedNodes {
		if st.agentAddr == trimmed {
			delete(s.appliedNodes, id)
			delete(s.agentTLSCertsDirs, id)
		}
	}
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) isUserOnlyDrift(node store.Node, reportedHash, desiredStructuralHash string) bool {
	if node.ID <= 0 || reportedHash == "" || desiredStructuralHash == "" {
		return false
	}
	if prev, ok := s.getAppliedConfig(node.ID); ok {
		return prev.agentAddr == nodeEndpointKey(node) &&
			strings.EqualFold(prev.fullHash, reportedHash) &&
			strings.EqualFold(prev.structuralHash, desiredStructuralHash)
	}
	return node.LastConfigHash != "" &&
		node.LastStructuralHash != "" &&
		strings.EqualFold(node.LastConfigHash, reportedHash) &&
		strings.EqualFold(node.LastStructuralHash, desiredStructuralHash)
}

type renderedNodeConfig struct {
	node            store.Node
	coreType        string
	caps            core.CoreCapabilities
	raw             []byte
	hash            string
	structuralHash  string
	legacyRaw       []byte
	legacyHash      string
	chainRoutingSig string
	nodeStructSig   string
}

func (s *ClusterSyncer) effectiveCoreDefaults() CoreDefaults {
	d := CoreDefaults{
		Fingerprint:   s.fingerprint,
		XHTTPPath:     s.xhttpPath,
		XHTTPMode:     s.xhttpMode,
		XPaddingBytes: s.xPaddingBytes,
	}
	if s.coreDefaultsFunc != nil {
		dyn := s.coreDefaultsFunc()
		if dyn.Fingerprint != "" {
			d.Fingerprint = dyn.Fingerprint
		}
		if dyn.XHTTPPath != "" {
			d.XHTTPPath = dyn.XHTTPPath
		}
		if dyn.XHTTPMode != "" {
			d.XHTTPMode = dyn.XHTTPMode
		}
		if dyn.XPaddingBytes != "" {
			d.XPaddingBytes = dyn.XPaddingBytes
		}
	}
	return d
}

func (s *ClusterSyncer) resolveNodeDriver(node store.Node) (core.CoreDriver, core.CoreSpec, error) {
	reg := s.registry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	coreType := normalizeNodeCoreType(node.CoreType)
	drv, ok := reg.Get(coreType)
	if !ok {
		return nil, core.CoreSpec{}, fmt.Errorf("%w: unsupported core_type %q for node %q", ErrInvalidConfig, coreType, node.Name)
	}
	return drv, drv.Spec(), nil
}

func (s *ClusterSyncer) renderClusterNodeConfig(loaded *loadedCluster, node store.Node) (renderedNodeConfig, error) {
	drv, spec, err := s.resolveNodeDriver(node)
	if err != nil {
		return renderedNodeConfig{}, err
	}
	reg := s.registry
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	rctx := core.RenderContext{
		State:                  loaded.state,
		NodeName:               node.Name,
		Nodes:                  loaded.nodeContexts,
		Graph:                  loaded.graph,
		HAProxyMirrorsByNodeID: loaded.haproxyMirrors,
		Registry:               reg,
	}
	res, err := drv.Render(rctx)
	if err != nil {
		return renderedNodeConfig{}, err
	}
	wireRaw := res.WireConfig
	wireHash := res.FullHash
	var legacyRaw []byte
	var legacyHash string
	if spec.Type == core.CoreTypeXray {
		if lRaw, lHash, cerr := canonicalWireConfig(res.WireConfig); cerr == nil {
			wireRaw = lRaw
			wireHash = lHash
			legacyRaw = lRaw
			legacyHash = lHash
		}
	}
	chainSig := xray.ComputeNodeChainRoutingSig(loaded.state, node.Name)
	return renderedNodeConfig{
		node:            node,
		coreType:        spec.Type,
		caps:            spec.Capabilities,
		raw:             wireRaw,
		hash:            wireHash,
		structuralHash:  res.StructuralHash,
		legacyRaw:       legacyRaw,
		legacyHash:      legacyHash,
		chainRoutingSig: chainSig,
		nodeStructSig:   computeNodeStructuralSigWithMirrors(node, loaded.state, chainSig, loaded.haproxyMirrors[node.ID]),
	}, nil
}

func (s *ClusterSyncer) effectiveHAProxyMirrorPort() int {
	if s != nil && s.haproxyMirrorPort > 0 {
		return s.haproxyMirrorPort
	}
	return proto.DefaultHAProxyMirrorLoopbackPort
}

func hashMatchesItem(reportedHash string, item renderedNodeConfig) bool {
	h := strings.TrimSpace(reportedHash)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, item.hash) {
		return true
	}
	return item.legacyHash != "" && strings.EqualFold(h, item.legacyHash)
}

func healthCoreRunning(health *proto.HealthResponse, coreType string) bool {
	if health == nil {
		return false
	}
	if normalizeNodeCoreType(coreType) == core.CoreTypeXray {
		return health.CoreRunning || health.XrayRunning
	}
	return health.CoreRunning
}

func healthCoreVersion(health *proto.HealthResponse) string {
	if health == nil {
		return ""
	}
	return firstNonEmpty(health.CoreVersion, health.XrayVersion)
}

func isLegacyEndpointNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *proto.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// renderNodeConfig builds both the full canonical Xray config and its structural hash.
// The structural hash strips ONLY live-synced client lists from non-transit client
// inbounds (client, client-*) while preserving routing.rules (including multi-chain
// user routing rules) and static transit-* clients, so changes that cannot be applied
// via live gRPC HandlerService trigger a real Xray restart.
//
//nolint:unparam // 4-tuple return preserved for existing test assertions
func renderNodeConfig(state xray.ClusterState, nodeName string) (wireRaw []byte, wireHash string, structuralHash string, err error) {
	cfg, err := xray.BuildNodeConfig(state, nodeName)
	if err != nil {
		return nil, "", "", err
	}
	raw, err := xray.MarshalDeterministic(cfg)
	if err != nil {
		return nil, "", "", err
	}
	wireRaw, wireHash, err = canonicalWireConfig(raw)
	if err != nil {
		return nil, "", "", err
	}

	structCfg := *cfg
	structCfg.Inbounds = make([]xray.InboundConfig, len(cfg.Inbounds))
	for i, inb := range cfg.Inbounds {
		if isLiveClientInboundTag(inb.Tag) {
			switch st := inb.Settings.(type) {
			case xray.VLESSInboundSettings:
				st.Clients = []xray.VLESSClient{}
				inb.Settings = st
			case *xray.VLESSInboundSettings:
				if st != nil {
					copied := *st
					copied.Clients = []xray.VLESSClient{}
					inb.Settings = &copied
				}
			}
		}
		structCfg.Inbounds[i] = inb
	}

	structRaw, err := xray.MarshalDeterministic(&structCfg)
	if err != nil {
		return nil, "", "", err
	}
	_, structuralHash, err = canonicalWireConfig(structRaw)
	if err != nil {
		return nil, "", "", err
	}
	return wireRaw, wireHash, structuralHash, nil
}

func isLiveClientInboundTag(tag string) bool {
	if isProtectedInboundTag(tag) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(tag))
	return lower == "client" || strings.HasPrefix(lower, "client-")
}

func collectEnabledTopoNodes(storeNodes []store.Node, stateNodes []xray.NodeConfig, chains []xray.ChainConfig) []store.Node {
	byID := make(map[int64]store.Node, len(storeNodes))
	for _, n := range storeNodes {
		byID[n.ID] = n
	}
	ordered := xray.TopologicalNodeOrder(stateNodes, chains)
	out := make([]store.Node, 0, len(ordered))
	for _, nc := range ordered {
		sn, ok := byID[nc.ID]
		if !ok || !sn.Enabled || normalizeNodeCoreType(sn.CoreType) == core.CoreTypeNone {
			continue
		}
		out = append(out, sn)
	}
	return out
}

func (s *ClusterSyncer) renderGraphNodes(loaded *loadedCluster, nodes []store.Node) ([]renderedNodeConfig, error) {
	rendered := make([]renderedNodeConfig, 0, len(nodes))
	for _, n := range nodes {
		item, err := s.renderClusterNodeConfig(loaded, n)
		if err != nil {
			wrapped := fmt.Errorf("sync: build graph config for %q: %w", n.Name, err)
			return nil, &ReconcileError{
				NodeID:   n.ID,
				NodeName: n.Name,
				Stage:    ReconcileStageValidate,
				Reason:   SanitizeReconcileText(err.Error()),
				Err:      wrapped,
			}
		}
		rendered = append(rendered, item)
	}
	return rendered, nil
}

func hasFailedDownstreamHop(nodeID int64, chains []xray.ChainConfig, failedNodes map[int64]bool) bool {
	if len(failedNodes) == 0 {
		return false
	}
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		hops := sortedChainHops(c.Hops)
		nodeIDs := make([]int64, 0, len(hops))
		for _, h := range hops {
			if h.Kind == xray.ChainHopKindGateway {
				continue
			}
			nodeIDs = append(nodeIDs, h.NodeID)
		}
		for i := 0; i < len(nodeIDs)-1; i++ {
			if nodeIDs[i] == nodeID && nodeIDs[i+1] > 0 && failedNodes[nodeIDs[i+1]] {
				return true
			}
		}
	}
	return false
}

func sortedChainHops(raw []xray.ChainHopConfig) []xray.ChainHopConfig {
	hops := make([]xray.ChainHopConfig, len(raw))
	copy(hops, raw)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	return hops
}

func (s *ClusterSyncer) pushTopoConfigsLocked(ctx context.Context, loaded *loadedCluster, items []renderedNodeConfig) error {
	for _, item := range items {
		if err := s.reconcileTopoNodeLocked(ctx, loaded, item); err != nil {
			return err
		}
	}
	return nil
}

type topoMatchKind uint8

const (
	topoMatchChanged topoMatchKind = iota
	topoMatchWireBaseline
	topoMatchWirePersisted
	topoMatchUserOnlyDrift
)

func (s *ClusterSyncer) classifyTopoNodeMatch(item renderedNodeConfig) (topoMatchKind, string) {
	prev, hasApplied := s.getAppliedConfig(item.node.ID)
	hasBaseline := hasApplied && prev.agentAddr == nodeEndpointKey(item.node)

	if hasBaseline {
		if hashMatchesItem(prev.fullHash, item) {
			return topoMatchWireBaseline, prev.fullHash
		}
		if strings.EqualFold(prev.structuralHash, item.structuralHash) {
			return topoMatchUserOnlyDrift, prev.fullHash
		}
		return topoMatchChanged, ""
	}
	persistedHash := strings.TrimSpace(item.node.LastConfigHash)
	if persistedHash != "" && hashMatchesItem(persistedHash, item) {
		return topoMatchWirePersisted, persistedHash
	}
	persistedStruct := strings.TrimSpace(item.node.LastStructuralHash)
	if persistedHash != "" && persistedStruct != "" && item.caps.SupportsLiveUserSync &&
		item.structuralHash != "" && strings.EqualFold(persistedStruct, item.structuralHash) {
		return topoMatchUserOnlyDrift, persistedHash
	}
	return topoMatchChanged, ""
}

func (s *ClusterSyncer) reconcileTopoNodeLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) error {
	matchKind, prevFullHash := s.classifyTopoNodeMatch(item)
	if matchKind == topoMatchChanged {
		updatedNode, primed, err := s.primeNodeRuntimeInfo(ctx, item.node)
		if err != nil {
			return err
		}
		if primed {
			s.updateLoadedClusterNodeInPlace(loaded, updatedNode)
			updatedItem, rerr := s.renderClusterNodeConfig(loaded, updatedNode)
			if rerr != nil {
				return rerr
			}
			item = updatedItem
		}
		_, _, err = s.pushItemWithOptions(ctx, item, false)
		return err
	}

	client, health, err := s.fetchNodeHealth(ctx, item.node, "reconcile")
	if err != nil {
		return err
	}
	if !healthCoreRunning(health, item.coreType) {
		_, _, err := s.pushItemWithClient(ctx, client, item, false)
		return err
	}
	return s.reconcileHealthyTopoNodeLocked(ctx, loaded, client, item, health, matchKind, prevFullHash)
}

func (s *ClusterSyncer) updateLoadedClusterNodeInPlace(loaded *loadedCluster, updatedNode store.Node) {
	if loaded == nil {
		return
	}
	tlsDir := s.nodeTLSCertsDir(updatedNode.ID)
	for i := range loaded.storeNodes {
		if loaded.storeNodes[i].ID == updatedNode.ID {
			loaded.storeNodes[i] = updatedNode
			break
		}
	}
	for i := range loaded.state.Nodes {
		if loaded.state.Nodes[i].ID == updatedNode.ID {
			loaded.state.Nodes[i].TLSCertsDir = tlsDir
			break
		}
	}
	if nctx, ok := loaded.nodeContexts[updatedNode.ID]; ok {
		nctx.Node.TLSCertsDir = tlsDir
		if normalizeNodeCoreType(updatedNode.CoreType) == core.CoreTypeSingbox {
			nctx.BuildTags = singboxBuildTagsFromNode(updatedNode)
		}
		loaded.nodeContexts[updatedNode.ID] = nctx
	}
}

func (s *ClusterSyncer) effectiveRegistry() *core.Registry {
	if s != nil && s.registry != nil {
		return s.registry
	}
	return core.DefaultRegistry()
}

func (s *ClusterSyncer) reconcileHealthyTopoNodeLocked(
	ctx context.Context,
	loaded *loadedCluster,
	client AgentClient,
	item renderedNodeConfig,
	health *proto.HealthResponse,
	matchKind topoMatchKind,
	prevFullHash string,
) error {
	healthHash := strings.TrimSpace(health.ConfigHash)
	wireVerified := (matchKind == topoMatchWireBaseline && (healthHash == "" || hashMatchesItem(healthHash, item))) ||
		(matchKind == topoMatchWirePersisted && hashMatchesItem(healthHash, item))
	if wireVerified {
		s.markNodeConverged(ctx, item, health, firstNonEmpty(healthHash, prevFullHash))
		return nil
	}

	if matchKind == topoMatchUserOnlyDrift && item.caps.SupportsLiveUserSync {
		if hashMatchesItem(healthHash, item) {
			if err := s.pushNodeUsersLiveLocked(ctx, loaded, item.node, true); err != nil {
				return err
			}
			s.markNodeConverged(ctx, item, health, healthHash)
			return nil
		}
		if healthHash == "" || strings.EqualFold(healthHash, prevFullHash) {
			if err := s.pushNodeUsersLiveLocked(ctx, loaded, item.node, false); err != nil {
				return err
			}
			_, _, err := s.pushItemWithClient(ctx, client, item, true)
			return err
		}
	}

	_, _, err := s.pushItemWithClient(ctx, client, item, false)
	return err
}

func (s *ClusterSyncer) markNodeConverged(ctx context.Context, item renderedNodeConfig, health *proto.HealthResponse, matchedHash string) {
	effectiveHash := firstNonEmpty(matchedHash, item.hash)
	s.recordAppliedConfigWithChains(item.node.ID, nodeEndpointKey(item.node), effectiveHash, item.structuralHash, item.chainRoutingSig, item.nodeStructSig)
	now := s.now().UTC()
	ver := firstNonEmpty(healthCoreVersion(health), item.node.LastCoreVersion, item.node.LastXrayVersion)
	_ = s.store.UpdateNodeRuntimeStatus(ctx, item.node.ID, now, ver, effectiveHash)
	if item.structuralHash != "" && !strings.EqualFold(item.node.LastStructuralHash, item.structuralHash) {
		_ = s.store.UpdateNodeStructuralHash(ctx, item.node.ID, item.structuralHash)
	}
}

func newNodeApplyError(node store.Node, reason string, err error) *ReconcileError {
	return &ReconcileError{
		NodeID:   node.ID,
		NodeName: node.Name,
		Stage:    ReconcileStageApply,
		Reason:   reason,
		Err:      err,
	}
}

func (s *ClusterSyncer) fetchNodeHealth(ctx context.Context, node store.Node, op string) (AgentClient, *proto.HealthResponse, error) {
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return nil, nil, newNodeApplyError(node, ConciseTransportReason(err), err)
	}
	if client == nil {
		nerr := fmt.Errorf("sync: %s client factory returned nil client for node %q", op, node.Name)
		_ = s.recordNodeTransportError(ctx, node, nerr)
		return nil, nil, newNodeApplyError(node, SanitizeReconcileText(nerr.Error()), nerr)
	}
	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		wrapped := fmt.Errorf("sync: %s health check node %q: %w", op, node.Name, err)
		return nil, nil, newNodeApplyError(node, ConciseTransportReason(err), wrapped)
	}
	s.recordNodeTLSCertsDir(node.ID, health.TLSCertsDir)
	s.maybePersistNodeInstalledCores(ctx, node, health)
	return client, health, nil
}

func validateReportedPublicIP(raw, family string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	addr, err := ipmgmt.ValidatePublicIPFamily(trimmed, family)
	if err != nil {
		return ""
	}
	return addr.String()
}

func (s *ClusterSyncer) resolveReportedDetectedIPs(nodeID int64, health *proto.HealthResponse) (ipv4, ipv6, source string, ok bool) {
	if health != nil {
		ipv4 = validateReportedPublicIP(health.DetectedIPv4, ipmgmt.FamilyIPv4)
		ipv6 = validateReportedPublicIP(health.DetectedIPv6, ipmgmt.FamilyIPv6)
		if ipv4 != "" || ipv6 != "" {
			source = store.NodeDetectedIPSourceHostInterface
		}
	}
	if ipv4 != "" && ipv6 != "" {
		return ipv4, ipv6, source, true
	}
	s.applyTunnelPeerFallback(nodeID, &ipv4, &ipv6, &source)
	return ipv4, ipv6, source, source != ""
}

func (s *ClusterSyncer) applyTunnelPeerFallback(nodeID int64, ipv4, ipv6, source *string) {
	if s == nil || s.tunnelPeerIP == nil || nodeID <= 0 {
		return
	}
	peerRaw := strings.TrimSpace(s.tunnelPeerIP(nodeID))
	if peerRaw == "" {
		return
	}
	addr, family, err := ipmgmt.ValidatePublicIP(peerRaw)
	if err != nil {
		return
	}
	switch {
	case family == ipmgmt.FamilyIPv4 && *ipv4 == "":
		*ipv4 = addr.String()
	case family == ipmgmt.FamilyIPv6 && *ipv6 == "":
		*ipv6 = addr.String()
	default:
		return
	}
	if *source == "" {
		*source = store.NodeDetectedIPSourceTunnelPeer
	}
}

func (s *ClusterSyncer) maybePersistNodeInstalledCores(ctx context.Context, node store.Node, health *proto.HealthResponse) {
	if s == nil || s.store == nil || node.ID <= 0 || health == nil {
		return
	}
	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	coresChanged := hasInstalled && canonicalJSONForHash(installedJSON) != canonicalJSONForHash(node.InstalledCoresJSON)

	detV4, detV6, detSource, hasDetected := s.resolveReportedDetectedIPs(node.ID, health)
	ipChanged := hasDetected && (detV4 != node.DetectedIPv4 || detV6 != node.DetectedIPv6 || detSource != node.DetectedIPSource ||
		(node.PublicIPv4 == "" && detV4 != "") || (node.PublicIPv6 == "" && detV6 != ""))

	if !coresChanged && !ipChanged {
		return
	}
	ver := firstNonEmpty(healthCoreVersion(health), node.LastCoreVersion, node.LastXrayVersion)
	hash := firstNonEmpty(health.ConfigHash, node.LastConfigHash)
	_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:         s.now().UTC(),
		AgentVersion:       strings.TrimSpace(health.AgentVersion),
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		LastConfigHash:     hash,
		InstalledCoresJSON: installedJSON,
		HasInstalledCores:  coresChanged,
		CoreRunning:        healthCoreRunning(health, normalizeNodeCoreType(node.CoreType)),
		DetectedIPv4:       detV4,
		DetectedIPv6:       detV6,
		DetectedIPSource:   detSource,
		HasDetectedIPs:     hasDetected,
	})
}

func (s *ClusterSyncer) effectiveLogger() *slog.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

func (s *ClusterSyncer) logReconcileError(ctx context.Context, recErr *ReconcileError) {
	if recErr == nil {
		return
	}
	logger := s.effectiveLogger()
	if ctx == nil {
		ctx = context.Background()
	}
	logger.ErrorContext(ctx, "cluster reconcile failed",
		slog.Int64("node_id", recErr.NodeID),
		slog.String("node_name", SanitizeReconcileTextMax(recErr.NodeName, maxReconcileNodeNameRunes)),
		slog.String("stage", string(recErr.effectiveStage())),
		slog.String("err", recErr.LogError()),
	)
	recErr.SetLoggedBy(logger)
}

// ReconcileCluster loads enabled nodes, subscriptions, chains, and gateways
// from PostgreSQL, decrypts secrets via crypto.Box, validates and builds all per-core
// configs fail-closed BEFORE pushing to any node, pushes in reverse topological order
// via /agent/v1/core/config (or legacy /agent/v1/xray/config fallback), and persists
// node status fields in PostgreSQL.
func (s *ClusterSyncer) ReconcileCluster(ctx context.Context) error {
	if err := s.EnsureClusterTLSCerts(ctx); err != nil {
		recErr := ensureReconcileError(err)
		s.logReconcileError(ctx, recErr)
		return recErr
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := s.reconcileClusterLocked(ctx); err != nil {
		recErr := ensureReconcileError(err)
		s.logReconcileError(ctx, recErr)
		return recErr
	}
	return nil
}

func (s *ClusterSyncer) reconcileClusterLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return &ReconcileError{
			Stage:  ReconcileStageApply,
			Reason: SanitizeReconcileText(err.Error()),
			Err:    err,
		}
	}

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
	}
	topoNodes := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	if len(topoNodes) == 0 {
		return nil
	}
	rendered, err := s.renderGraphNodes(loaded, topoNodes)
	if err != nil {
		return err
	}
	return s.pushTopoConfigsLocked(ctx, loaded, rendered)
}

// SyncNode builds and pushes the core configuration for a single enabled node
// and persists its updated status fields in PostgreSQL.
func (s *ClusterSyncer) SyncNode(ctx context.Context, nodeID int64) (string, error) {
	if nodeID <= 0 {
		return "", fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := s.ensureNodeTLSCertsByIDUnlocked(ctx, nodeID); err != nil {
		return "", err
	}

	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return "", fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}
	if !node.Enabled {
		return "", fmt.Errorf("%w: %s", ErrNodeDisabled, node.Name)
	}
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return "", fmt.Errorf("%w: %s", ErrCoreNotConfigured, node.Name)
	}
	primedNode, _, err := s.primeNodeRuntimeInfo(ctx, *node)
	if err != nil {
		return "", err
	}

	loaded, err := s.loadClusterState(ctx, true, primedNode.ID)
	if err != nil {
		return "", err
	}
	item, err := s.renderClusterNodeConfig(loaded, primedNode)
	if err != nil {
		return "", fmt.Errorf("sync: build config for node %q: %w", node.Name, err)
	}
	_, appliedHash, err := s.pushItemWithOptions(ctx, item, false)
	if err != nil {
		return "", err
	}
	return appliedHash, nil
}

// SyncUsersLive pushes the live active user list per client inbound tag (client, client-*)
// to all enabled nodes via POST /agent/v1/xray/users/sync without restarting Xray and
// strictly excluding protected transit-* and api inbounds and chain-* transit accounts.
func (s *ClusterSyncer) SyncUsersLive(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	return s.syncUsersLiveLocked(ctx)
}

func (s *ClusterSyncer) maybeApplyDriftedConfigOnRestartLocked(ctx context.Context, node store.Node) (bool, string, error) {
	if !node.Enabled || !s.hasAppliedBaseline(node.ID, nodeEndpointKey(node)) {
		return false, "", nil
	}
	loaded, err := s.loadClusterState(ctx, false, 0)
	if err != nil {
		return false, "", fmt.Errorf("sync: load cluster state before restart on node %q: %w", node.Name, err)
	}
	desiredChainSig := xray.ComputeNodeChainRoutingSig(loaded.state, node.Name)
	desiredStructSig := computeNodeStructuralSigWithMirrors(node, loaded.state, desiredChainSig, loaded.haproxyMirrors[node.ID])
	if !s.nodeHasStructuralDrift(node, desiredChainSig, desiredStructSig) {
		return false, "", nil
	}
	ver, err := s.syncNodeFullConfigLocked(ctx, node)
	return true, ver, err
}

func (s *ClusterSyncer) nodeHasStructuralDrift(node store.Node, desiredChainRoutingSig, desiredNodeStructSig string) bool {
	prev, ok := s.getAppliedConfig(node.ID)
	if !ok || prev.agentAddr != nodeEndpointKey(node) {
		return false
	}
	if prev.chainRoutingSig != desiredChainRoutingSig {
		return true
	}
	return prev.nodeStructSig != "" && prev.nodeStructSig != desiredNodeStructSig
}

func (s *ClusterSyncer) nodeNeedsFullConfigForRouting(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	node store.Node,
	desiredChainRoutingSig, desiredNodeStructSig string,
) bool {
	prev, ok := s.getAppliedConfig(node.ID)
	hasBaseline := ok && prev.agentAddr == nodeEndpointKey(node)

	if hasBaseline {
		if prev.chainRoutingSig != desiredChainRoutingSig {
			return true
		}
		return prev.nodeStructSig != "" && prev.nodeStructSig != desiredNodeStructSig
	}
	if desiredChainRoutingSig == "" {
		return false
	}
	if strings.TrimSpace(node.LastStructuralHash) == "" {
		return true
	}
	var (
		decrypted *loadedCluster
		err       error
	)
	if snap != nil {
		decrypted, err = s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{
			decryptSecrets:    true,
			onlyNodeID:        node.ID,
			allowUnconfigured: true,
			nonBlockingDNS:    true,
		})
	} else {
		decrypted, err = s.loadClusterState(ctx, true, node.ID)
	}
	if err != nil {
		return true
	}
	item, err := s.renderClusterNodeConfig(decrypted, node)
	if err != nil {
		return true
	}
	return !strings.EqualFold(node.LastStructuralHash, item.structuralHash)
}

func (s *ClusterSyncer) syncNodeFullConfigLocked(ctx context.Context, node store.Node) (string, error) {
	decrypted, err := s.loadClusterState(ctx, true, node.ID)
	if err != nil {
		return "", fmt.Errorf("sync: load decrypted node state for %q: %w", node.Name, err)
	}
	item, err := s.renderClusterNodeConfig(decrypted, node)
	if err != nil {
		return "", fmt.Errorf("sync: build node config for %q: %w", node.Name, err)
	}
	ver, _, err := s.pushItemWithOptions(ctx, item, false)
	return ver, err
}

func (s *ClusterSyncer) syncUsersLiveLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	loaded, err := s.buildLoadedClusterFromSnapshot(ctx, snap, loadClusterOpts{decryptSecrets: false})
	if err != nil {
		return err
	}

	enabled := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)

	var errs []error
	for _, node := range enabled {
		if err := s.syncSingleNodeUsersOrDriftLocked(ctx, snap, loaded, node); err != nil {
			if errors.Is(err, ErrProtectedInbound) {
				return err
			}
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (s *ClusterSyncer) syncSingleNodeUsersOrDriftLocked(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	node store.Node,
) error {
	_, spec, derr := s.resolveNodeDriver(node)
	if derr != nil {
		return derr
	}
	if !spec.Capabilities.SupportsLiveUserSync {
		// Non-live cores (e.g. sing-box) require an explicit restart/reload; surface via PendingChanges.
		return nil
	}
	nodeChainSig := xray.ComputeNodeChainRoutingSig(loaded.state, node.Name)
	nodeStructSig := computeNodeStructuralSigWithMirrors(node, loaded.state, nodeChainSig, loaded.haproxyMirrors[node.ID])
	if s.nodeNeedsFullConfigForRouting(ctx, snap, node, nodeChainSig, nodeStructSig) {
		// Structural / multi-chain routing change requires explicit Apply; do not restart silently.
		return nil
	}
	return s.pushNodeUsersLiveLocked(ctx, loaded, node, true)
}

func (s *ClusterSyncer) pushNodeUsersLiveLocked(ctx context.Context, loaded *loadedCluster, node store.Node, clearErrorOnSuccess bool) error {
	_, spec, derr := s.resolveNodeDriver(node)
	if derr != nil {
		return derr
	}
	if !spec.Capabilities.SupportsLiveUserSync {
		return nil
	}

	inboundLists, err := xray.BuildInboundUsers(loaded.state, node.Name)
	if err != nil {
		return fmt.Errorf("sync: build live users for node %q: %w", node.Name, err)
	}

	req := proto.SyncUsersRequest{
		Inbounds: make([]proto.InboundUsers, 0, len(inboundLists)),
	}
	for _, il := range inboundLists {
		if isProtectedInboundTag(il.Tag) {
			return fmt.Errorf("%w: %s", ErrProtectedInbound, il.Tag)
		}
		users := make([]proto.XrayUser, 0, len(il.Users))
		for _, u := range il.Users {
			if isProtectedTransitUser(u.Email) {
				return fmt.Errorf("%w: protected transit account %s", ErrProtectedInbound, u.Email)
			}
			users = append(users, proto.XrayUser{
				UUID:  u.UUID,
				Email: u.Email,
				Flow:  u.Flow,
			})
		}
		req.Inbounds = append(req.Inbounds, proto.InboundUsers{
			Tag:   il.Tag,
			Users: users,
		})
	}

	if len(req.Inbounds) == 0 {
		return nil
	}

	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return newNodeApplyError(node, ConciseTransportReason(err), err)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.SyncUsers(rpcCtx, &req)
	cancel()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		wrapped := fmt.Errorf("sync: live user sync on node %q: %w", node.Name, err)
		return newNodeApplyError(node, ConciseTransportReason(err), wrapped)
	}

	if len(resp.Errors) > 0 {
		joined := sanitizeSyncText(strings.Join(resp.Errors, "; "))
		_ = s.store.UpdateNodeLastError(ctx, node.ID, joined)
		s.emitNodeStatusFromModel(ctx, node, true, node.LastSeenAt, node.LastXrayVersion, joined)
		wrapped := fmt.Errorf("sync: live user sync partial errors on node %q: %s", node.Name, joined)
		return newNodeApplyError(node, joined, wrapped)
	}

	if clearErrorOnSuccess {
		_ = s.store.UpdateNodeLastError(ctx, node.ID, "")
		if node.LastError != "" {
			s.emitNodeStatusFromModel(ctx, node, true, node.LastSeenAt, node.LastXrayVersion, "")
		}
	}
	return nil
}

// ReconcileDrift checks every enabled node's reported config_hash and Xray runtime state
// against the desired cluster state in reverse topological order, pushing updated Xray
// configs whenever config hash drift or stopped Xray is detected, and reconciling live
// client users via HandlerService so restarted or drifted nodes never lose active users
// or resurrect revoked accounts.
func (s *ClusterSyncer) ReconcileDrift(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
	}
	return s.reconcileGraphDriftLocked(ctx, loaded)
}

func (s *ClusterSyncer) reconcileGraphDriftLocked(ctx context.Context, loaded *loadedCluster) error {
	topoNodes := collectEnabledTopoNodes(loaded.storeNodes, loaded.state.Nodes, loaded.state.Chains)
	if len(topoNodes) == 0 {
		return nil
	}
	rendered, err := s.renderGraphNodes(loaded, topoNodes)
	if err != nil {
		return err
	}
	failedNodes := make(map[int64]bool)
	var errs []error
	for _, item := range rendered {
		if hasFailedDownstreamHop(item.node.ID, loaded.state.Chains, failedNodes) {
			failedNodes[item.node.ID] = true
			errs = append(errs, fmt.Errorf("sync: skipping drift reconcile for node %q because downstream hop failed", item.node.Name))
			continue
		}
		if err := s.reconcileNodeDriftLocked(ctx, loaded, item); err != nil {
			if errors.Is(err, ErrProtectedInbound) {
				return err
			}
			failedNodes[item.node.ID] = true
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *ClusterSyncer) reconcileNodeDriftLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) error {
	client, health, err := s.fetchNodeHealth(ctx, item.node, "drift")
	if err != nil {
		return err
	}

	now := s.now().UTC()
	ver := firstNonEmpty(healthCoreVersion(health), item.node.LastCoreVersion, item.node.LastXrayVersion)
	reportedHash := firstNonEmpty(health.ConfigHash, item.node.LastConfigHash)
	_ = s.store.UpdateNodeRuntimeStatus(ctx, item.node.ID, now, ver, reportedHash)

	healthHash := strings.TrimSpace(health.ConfigHash)
	hashDrifted := !hashMatchesItem(healthHash, item)
	coreDown := !healthCoreRunning(health, item.coreType)

	if !coreDown && !hashDrifted {
		// Disk config matches desired config and core is running: seed/refresh tracked
		// structural baseline (e.g. after waygated cold boot) and reconcile live users only.
		s.markNodeConverged(ctx, item, health, firstNonEmpty(healthHash, item.hash))
		if item.caps.SupportsLiveUserSync {
			return s.pushNodeUsersLiveLocked(ctx, loaded, item.node, true)
		}
		return nil
	}

	// When core is running and structural configuration is unchanged (only live-synced
	// client lists drifted since the last known disk hash), reconcile live users via gRPC
	// and persist the updated config on disk with NoRestart: true so user CRUD and
	// quota transitions never trigger disruptive restarts.
	if !coreDown && hashDrifted && item.caps.SupportsLiveUserSync && s.isUserOnlyDrift(item.node, healthHash, item.structuralHash) {
		if err := s.pushNodeUsersLiveLocked(ctx, loaded, item.node, false); err != nil {
			return err
		}
		_, _, err = s.pushItemWithOptions(ctx, item, true)
		return err
	}

	hasPendingStructural := s.isRenderedNodePending(item)

	// Structural drift on a running node: never silently push or restart; wait for explicit Apply,
	// except when no structural edits are pending and the agent has no config on disk yet (e.g. replaced agent).
	if !coreDown {
		if !hasPendingStructural && healthHash == "" {
			_, _, err = s.pushItemWithClient(ctx, client, item, false)
			return err
		}
		return nil
	}

	// Core is stopped (crashed core or fresh agent after agent_addr switch):
	// if no unapplied structural edits are pending, converge and start it immediately;
	// if structural edits are pending explicit approval, restart only the existing disk config.
	if !hasPendingStructural {
		_, _, err = s.pushItemWithClient(ctx, client, item, false)
		return err
	}

	return s.recoverStoppedCoreLocked(ctx, client, loaded, item, healthHash, ver, hashDrifted)
}

func (s *ClusterSyncer) recoverStoppedCoreLocked(
	ctx context.Context,
	client AgentClient,
	loaded *loadedCluster,
	item renderedNodeConfig,
	healthHash, ver string,
	hashDrifted bool,
) error {
	// Never silently push pending CP edits when recovering a stopped core.
	// If no config exists on disk yet, leave the node in Pending for explicit Apply.
	if healthHash == "" {
		return nil
	}
	_, spec, err := s.resolveNodeDriver(item.node)
	if err != nil {
		return err
	}
	rVer, restarted, msg, err := s.restartCoreWithFallback(ctx, client, item.node, spec)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return fmt.Errorf("sync: recover stopped core on node %q: %w", item.node.Name, err)
	}
	now := s.now().UTC()
	recVer := firstNonEmpty(rVer, ver)
	if !restarted {
		msg = sanitizeSyncText(msg)
		if msg == "" {
			msg = fmt.Sprintf("%s restart reported failure", spec.Type)
		}
		_ = s.store.UpdateNodeLastError(ctx, item.node.ID, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, recVer, msg)
		return fmt.Errorf("%w: node %q: %s", ErrRestartFailed, item.node.Name, msg)
	}
	_ = s.store.UpdateNodeRuntimeStatus(ctx, item.node.ID, now, recVer, healthHash)
	_ = s.store.UpdateNodeLastError(ctx, item.node.ID, "")
	s.emitNodeStatusFromModel(ctx, item.node, true, &now, recVer, "")
	if item.caps.SupportsLiveUserSync && (!hashDrifted || s.isUserOnlyDrift(item.node, healthHash, item.structuralHash)) {
		return s.pushNodeUsersLiveLocked(ctx, loaded, item.node, true)
	}
	return nil
}

// RestartNode triggers POST /agent/v1/core/restart (falling back to /agent/v1/xray/restart
// on legacy xray agents) serialized under syncMu, persists updated runtime status in PostgreSQL,
// and re-syncs live users on enabled nodes with SupportsLiveUserSync.
func (s *ClusterSyncer) RestartNode(ctx context.Context, nodeID int64) (string, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if nodeID <= 0 {
		return "", fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return "", fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}
	if normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return "", fmt.Errorf("%w: %s", ErrCoreNotConfigured, node.Name)
	}
	_, spec, err := s.resolveNodeDriver(*node)
	if err != nil {
		return "", err
	}
	if applied, ver, aerr := s.maybeApplyDriftedConfigOnRestartLocked(ctx, *node); applied || aerr != nil {
		return ver, aerr
	}
	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", err
	}

	ver, restarted, msg, err := s.restartCoreWithFallback(ctx, client, *node, spec)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", fmt.Errorf("sync: restart node %q: %w", node.Name, err)
	}
	return s.persistAndResyncAfterRestartLocked(ctx, *node, spec, ver, restarted, msg)
}

func (s *ClusterSyncer) persistAndResyncAfterRestartLocked(
	ctx context.Context,
	node store.Node,
	spec core.CoreSpec,
	ver string,
	restarted bool,
	msg string,
) (string, error) {
	now := s.now().UTC()
	ver = firstNonEmpty(ver, node.LastCoreVersion, node.LastXrayVersion)
	if !restarted {
		msg = sanitizeSyncText(msg)
		if msg == "" {
			msg = fmt.Sprintf("%s restart reported failure", spec.Type)
		}
		_ = s.store.UpdateNodeRuntimeStatus(ctx, node.ID, now, ver, node.LastConfigHash)
		_ = s.store.UpdateNodeLastError(ctx, node.ID, msg)
		s.emitNodeStatusFromModel(ctx, node, false, &now, ver, msg)
		return ver, fmt.Errorf("%w: node %q: %s", ErrRestartFailed, node.Name, msg)
	}

	if err := s.store.UpdateNodeRuntimeStatus(ctx, node.ID, now, ver, node.LastConfigHash); err != nil {
		return ver, fmt.Errorf("sync: update node %q runtime status after restart: %w", node.Name, err)
	}
	if err := s.store.UpdateNodeLastError(ctx, node.ID, ""); err != nil {
		return ver, fmt.Errorf("sync: clear node %q error after restart: %w", node.Name, err)
	}
	s.emitNodeStatusFromModel(ctx, node, true, &now, ver, "")

	if node.Enabled && spec.Capabilities.SupportsLiveUserSync {
		loaded, lerr := s.loadClusterState(ctx, false, 0)
		if lerr != nil {
			return ver, fmt.Errorf("sync: load cluster state after restart on node %q: %w", node.Name, lerr)
		}
		if serr := s.pushNodeUsersLiveLocked(ctx, loaded, node, true); serr != nil {
			return ver, fmt.Errorf("sync: resync live users after restart on node %q: %w", node.Name, serr)
		}
	}
	return ver, nil
}

func (s *ClusterSyncer) restartCoreWithFallback(
	ctx context.Context,
	client AgentClient,
	node store.Node,
	spec core.CoreSpec,
) (ver string, restarted bool, errMsg string, err error) {
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, rerr := coreClient.RestartCore(rpcCtx, &proto.RestartCoreRequest{
			GracefulReload: spec.Capabilities.SupportsGracefulReload,
		})
		cancel()
		if rerr == nil {
			return resp.CoreVersion, resp.Restarted, resp.Error, nil
		}
		if !isLegacyEndpointNotFoundError(rerr) || spec.Type != core.CoreTypeXray {
			return "", false, "", rerr
		}
	} else if spec.Type != core.CoreTypeXray {
		return "", false, "", fmt.Errorf("agent client for %q node %q does not support /agent/v1/core/restart", spec.Type, node.Name)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, rerr := client.RestartXray(rpcCtx)
	cancel()
	if rerr != nil {
		return "", false, "", rerr
	}
	return resp.XrayVersion, resp.Restarted, resp.Error, nil
}

// GetNodeHostInfo queries GET /agent/v1/hostinfo on the target node's mTLS agent
// without locking syncMu or overwriting node.LastError.
func (s *ClusterSyncer) GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error) {
	if s == nil || s.store == nil || s.clientFactory == nil {
		return nil, fmt.Errorf("%w: cluster syncer is not configured", ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: nodeID must be positive", ErrInvalidConfig)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("sync: load node %d: %w", nodeID, err)
	}

	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		return nil, fmt.Errorf("sync: client for node %q: %w", node.Name, err)
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	defer cancel()

	resp, err := client.GetHostInfo(rpcCtx)
	if err != nil {
		return nil, fmt.Errorf("sync: get hostinfo node %q: %w", node.Name, err)
	}
	if resp == nil {
		return nil, fmt.Errorf("sync: get hostinfo node %q: empty response", node.Name)
	}
	return resp, nil
}

// ProbeUpstreamOnNode selects nodeID (if > 0, verifying it is enabled) or, when
// nodeID == 0, picks the deterministic first enabled node,
// and executes POST /agent/v1/probe/upstream with outboundJSON.
func (s *ClusterSyncer) ProbeUpstreamOnNode(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	return s.ProbeUpstreamOnNodeWithDialers(ctx, nodeID, outboundJSON, nil, probeURL, timeout)
}

// ProbeUpstreamOnNodeWithDialers selects nodeID (or the deterministic first enabled node
// when nodeID == 0) and executes POST /agent/v1/probe/upstream with outboundJSON chained
// through dialerChainJSON (ordered forward [G1, ..., Gk]).
func (s *ClusterSyncer) ProbeUpstreamOnNodeWithDialers(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	dialerChainJSON []json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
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

	probeNode, err := s.selectProbeNode(ctx, nodeID)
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

func (s *ClusterSyncer) selectProbeNode(ctx context.Context, nodeID int64) (store.Node, error) {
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
func (s *ClusterSyncer) ProbeTransitEdge(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
) (*proto.ProbeTransitResponse, error) {
	return s.ProbeTransitEdgeWithDialers(ctx, fromNode, targetIP, port, sni, nil)
}

// ProbeTransitEdgeWithDialers asks fromNode's agent to probe targetIP:port with TLS SNI,
// optionally dialing through ordered gateway outbound(s) in dialers ([G1, ..., Gk]).
func (s *ClusterSyncer) ProbeTransitEdgeWithDialers(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return s.ProbeTransitEdgeWithMode(ctx, fromNode, targetIP, port, sni, "", dialers)
}

// ProbeTransitEdgeWithMode asks fromNode's agent to probe targetIP:port in the
// specified mode ("" / "tls" or "tcp"), optionally dialing through ordered
// gateway outbound(s) in dialers ([G1, ..., Gk]) when in TLS mode.
func (s *ClusterSyncer) ProbeTransitEdgeWithMode(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	mode string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return s.ProbeTransitEdgeWithRequest(ctx, fromNode, proto.ProbeTransitRequest{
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
func (s *ClusterSyncer) ProbeTransitEdgeWithRequest(
	ctx context.Context,
	fromNode store.Node,
	req proto.ProbeTransitRequest,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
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
	timeoutSec, rpcTimeout := s.transitProbeBudget(ctx)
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

// ListNodes returns cluster nodes as metrics.NodeTarget entries (satisfies metrics.SnapshotFetcher).
func (s *ClusterSyncer) ListNodes(ctx context.Context) ([]metrics.NodeTarget, error) {
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, fmt.Errorf("sync: list nodes: %w", err)
	}
	out := make([]metrics.NodeTarget, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, metrics.NodeTarget{
			ID:               n.ID,
			Name:             n.Name,
			Enabled:          n.Enabled,
			CoreUnconfigured: normalizeNodeCoreType(n.CoreType) == core.CoreTypeNone,
		})
	}
	return out, nil
}

// FetchSnapshot delegates to FetchNodeSnapshot to satisfy metrics.SnapshotFetcher.
func (s *ClusterSyncer) FetchSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	return s.FetchNodeSnapshot(ctx, target)
}

// FetchNodeSnapshot queries GET /agent/v1/health and GET /agent/v1/metrics on the
// target node's mTLS agent and returns a normalized metrics.NodeSnapshot including
// per-user traffic deltas (excluding static egress-* transit accounts).
func (s *ClusterSyncer) FetchNodeSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return metrics.NodeSnapshot{}, err
	}

	node, err := s.loadSnapshotNode(ctx, target)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	coreType := normalizeNodeCoreType(node.CoreType)
	var spec core.CoreSpec
	if coreType != core.CoreTypeNone {
		_, spec, err = s.resolveNodeDriver(*node)
		if err != nil {
			return metrics.NodeSnapshot{}, err
		}
	}

	health, mresp, err := s.fetchAgentHealthAndMetrics(ctx, node, client)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	now := s.now().UTC()
	ts := mresp.Timestamp
	if ts <= 0 {
		ts = now.Unix()
	}

	return s.buildAndPersistNodeSnapshot(ctx, node, client, coreType, spec, health, mresp, now, ts)
}

func snapshotCoreRuntimeMeta(
	coreType string,
	spec core.CoreSpec,
	node *store.Node,
	health *proto.HealthResponse,
) (coreUnconfigured, coreRunning bool, ver, hash string) {
	if coreType == core.CoreTypeNone {
		return true, false, "", ""
	}
	return false,
		healthCoreRunning(health, spec.Type),
		firstNonEmpty(healthCoreVersion(health), node.LastCoreVersion, node.LastXrayVersion),
		firstNonEmpty(health.ConfigHash, node.LastConfigHash)
}

func (s *ClusterSyncer) buildAndPersistNodeSnapshot(
	ctx context.Context,
	node *store.Node,
	client AgentClient,
	coreType string,
	spec core.CoreSpec,
	health *proto.HealthResponse,
	mresp *proto.MetricsResponse,
	now time.Time,
	ts int64,
) (metrics.NodeSnapshot, error) {
	coreUnconfigured, coreRunning, ver, hash := snapshotCoreRuntimeMeta(coreType, spec, node, health)
	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	agentVersion := strings.TrimSpace(health.AgentVersion)
	statsMode, hasStatsMode := normalizeReportedTrafficStatsMode(coreUnconfigured, health, mresp)
	detV4, detV6, detSource, hasDetected := s.resolveReportedDetectedIPs(node.ID, health)
	_ = s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, store.NodeRuntimeStatus{
		LastSeenAt:          now,
		AgentVersion:        agentVersion,
		LastXrayVersion:     ver,
		LastCoreVersion:     ver,
		LastConfigHash:      hash,
		InstalledCoresJSON:  installedJSON,
		HasInstalledCores:   hasInstalled,
		CoreRunning:         coreRunning,
		TrafficStatsMode:    statsMode,
		HasTrafficStatsMode: hasStatsMode,
		DetectedIPv4:        detV4,
		DetectedIPv6:        detV6,
		DetectedIPSource:    detSource,
		HasDetectedIPs:      hasDetected,
	})

	traffic, activeUsers, trafficSnap, onlineIPs, err := s.collectSnapshotTrafficAndOnlineIPs(
		ctx, node.ID, coreUnconfigured, coreRunning, spec, health, mresp, now, ts,
	)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	transitEval := transitEvalResult{ok: true}
	if !coreUnconfigured {
		var terr error
		transitEval, terr = s.evaluateSnapshotTransitStatus(ctx, node, health, client)
		if terr != nil {
			return metrics.NodeSnapshot{}, terr
		}
	}

	snap := metrics.NodeSnapshot{
		NodeID:           node.ID,
		NodeName:         node.Name,
		Timestamp:        ts,
		Reachable:        true,
		XrayUp:           coreRunning,
		CoreRunning:      coreRunning,
		CoreUnconfigured: coreUnconfigured,
		AgentVersion:     agentVersion,
		InstalledCores:   slices.Clone(health.InstalledCores),
		TransitOK:        transitEval.ok,
		TransitDegraded:  transitEval.degraded,
		TransitDetail:    transitEval.detail,
		IPHealthy:        s.evaluateIPHealthy(ctx, node),
		ActiveUsers:      activeUsers,
		CPUPct:           mresp.System.CPUPct,
		MemUsedBytes:     mresp.System.MemUsedBytes,
		MemTotalBytes:    mresp.System.MemTotalBytes,
		NetRxBps:         mresp.System.NetRxBps,
		NetTxBps:         mresp.System.NetTxBps,
		DiskUsedPct:      mresp.System.DiskUsedPct,
		Load1:            mresp.System.Load1,
		CertExpiryDays:   resolveCertExpiryDays(health, s.clientFactory, now),
		UserTraffic:      traffic,
		TrafficSnapshot:  trafficSnap,
		UserOnlineIPs:    onlineIPs,
	}
	return snap, nil
}

// PopulateMirrorSnapshotMetrics enriches snap with per-node mirror_down and
// mirror_cert_expiry_days signals derived from enabled subscription mirrors.
func PopulateMirrorSnapshotMetrics(ctx context.Context, st *store.Store, now time.Time, snap *metrics.NodeSnapshot) {
	if st == nil || snap == nil || snap.NodeID <= 0 {
		return
	}
	mirrors, err := st.ListMirrors(ctx, store.MirrorFilter{NodeID: &snap.NodeID})
	if err != nil {
		return
	}
	enabledCount := 0
	anyDown := false
	var minExpiry *float64
	for _, mir := range mirrors {
		if !mir.Enabled {
			continue
		}
		enabledCount++
		if mir.Status == store.MirrorStatusError {
			anyDown = true
		}
		if mir.CertNotAfter != nil {
			days := mir.CertNotAfter.Sub(now).Hours() / 24.0
			if minExpiry == nil || days < *minExpiry {
				d := days
				minExpiry = &d
			}
		}
	}
	if enabledCount == 0 {
		snap.MirrorsUnconfigured = true
		snap.MirrorDown = nil
		snap.MirrorCertExpiryDays = nil
		return
	}
	snap.MirrorsUnconfigured = false
	snap.MirrorDown = &anyDown
	snap.MirrorCertExpiryDays = minExpiry
}

func (s *ClusterSyncer) loadSnapshotNode(ctx context.Context, target metrics.NodeTarget) (*store.Node, error) {
	var (
		node *store.Node
		err  error
	)
	switch {
	case target.ID > 0:
		node, err = s.store.GetNodeByID(ctx, target.ID)
	case strings.TrimSpace(target.Name) != "":
		node, err = s.store.GetNodeByName(ctx, target.Name)
	default:
		return nil, fmt.Errorf("%w: target node ID or name is required", ErrInvalidConfig)
	}
	if err != nil {
		return nil, fmt.Errorf("sync: load node for snapshot: %w", err)
	}
	return node, nil
}

func (s *ClusterSyncer) fetchAgentHealthAndMetrics(ctx context.Context, node *store.Node, client AgentClient) (*proto.HealthResponse, *proto.MetricsResponse, error) {
	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		return nil, nil, fmt.Errorf("sync: health check node %q: %w", node.Name, err)
	}
	s.recordNodeTLSCertsDir(node.ID, health.TLSCertsDir)

	metricsCtx, cancelMetrics := s.withAgentTimeout(ctx)
	mresp, err := client.Metrics(metricsCtx)
	cancelMetrics()
	if err != nil {
		return nil, nil, fmt.Errorf("sync: fetch metrics node %q: %w", node.Name, err)
	}
	return health, mresp, nil
}

func normalizeReportedTrafficStatsMode(coreUnconfigured bool, health *proto.HealthResponse, mresp *proto.MetricsResponse) (string, bool) {
	if coreUnconfigured {
		return "", true
	}
	raw := firstNonEmpty(strings.TrimSpace(mresp.TrafficStatsMode), strings.TrimSpace(health.TrafficStatsMode))
	switch strings.ToLower(raw) {
	case proto.TrafficStatsModeV2RayAPI, proto.TrafficStatsModeClashAPI, proto.TrafficStatsModeUnavailable:
		return strings.ToLower(raw), true
	default:
		return "", false
	}
}

func (s *ClusterSyncer) collectSnapshotTrafficAndOnlineIPs(
	ctx context.Context,
	nodeID int64,
	coreUnconfigured, coreRunning bool,
	spec core.CoreSpec,
	health *proto.HealthResponse,
	mresp *proto.MetricsResponse,
	now time.Time,
	ts int64,
) ([]metrics.TrafficDelta, int, *metrics.NodeTrafficSnapshot, []metrics.UserOnlineIP, error) {
	if coreUnconfigured || strings.TrimSpace(mresp.TrafficError) != "" || !spec.Capabilities.SupportsTrafficStats {
		return nil, 0, nil, nil, nil
	}
	var (
		traffic     []metrics.TrafficDelta
		activeUsers int
		trafficSnap *metrics.NodeTrafficSnapshot
		err         error
	)
	if health.Capabilities == nil || health.Capabilities.SupportsTrafficStats {
		traffic, activeUsers, trafficSnap, err = s.extractNodeTrafficSnapshot(ctx, nodeID, coreRunning, mresp, now)
		if err != nil {
			return nil, 0, nil, nil, err
		}
	}
	var onlineIPs []metrics.UserOnlineIP
	if len(mresp.UserOnlineIPs) > 0 {
		onlineIPs = extractUserOnlineIPs(mresp.UserOnlineIPs, ts)
	}
	return traffic, activeUsers, trafficSnap, onlineIPs, nil
}

func (s *ClusterSyncer) extractNodeTrafficSnapshot(
	ctx context.Context,
	nodeID int64,
	coreRunning bool,
	mresp *proto.MetricsResponse,
	now time.Time,
) ([]metrics.TrafficDelta, int, *metrics.NodeTrafficSnapshot, error) {
	if strings.EqualFold(strings.TrimSpace(mresp.TrafficAccountingMode), proto.TrafficAccountingModeCumulative) {
		return s.extractCumulativeTrafficSnapshot(ctx, nodeID, mresp, now)
	}
	traffic, activeUsers := extractUserTrafficDeltas(mresp.UserTraffic)
	if !coreRunning && len(traffic) == 0 {
		return traffic, activeUsers, nil, nil
	}
	return traffic, activeUsers, &metrics.NodeTrafficSnapshot{
		NodeID:               nodeID,
		Mode:                 metrics.TrafficAccountingModeLegacy,
		Counters:             traffic,
		MarkBaselineSeedNeed: coreRunning,
	}, nil
}

func (s *ClusterSyncer) extractCumulativeTrafficSnapshot(
	ctx context.Context,
	nodeID int64,
	mresp *proto.MetricsResponse,
	now time.Time,
) ([]metrics.TrafficDelta, int, *metrics.NodeTrafficSnapshot, error) {
	rawTotals := make([]store.TrafficCounterEntry, 0, len(mresp.UserTrafficTotals))
	metricTotals := make([]metrics.TrafficDelta, 0, len(mresp.UserTrafficTotals))
	for _, ut := range mresp.UserTrafficTotals {
		email := strings.TrimSpace(ut.Email)
		if !isAllowedTrafficEmail(email) {
			continue
		}
		up := max(ut.UplinkBytes, 0)
		down := max(ut.DownlinkBytes, 0)
		rawTotals = append(rawTotals, store.TrafficCounterEntry{
			Email:         email,
			UplinkBytes:   up,
			DownlinkBytes: down,
		})
		metricTotals = append(metricTotals, metrics.TrafficDelta{
			Username:      email,
			UploadBytes:   up,
			DownloadBytes: down,
		})
	}

	snap := &metrics.NodeTrafficSnapshot{
		NodeID:         nodeID,
		Mode:           metrics.TrafficAccountingModeCumulative,
		CoreInstanceID: strings.TrimSpace(mresp.CoreInstanceID),
		Counters:       metricTotals,
	}

	state, hasState, baselines, err := s.store.LoadNodeTrafficBaselineState(ctx, nodeID)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("sync: load traffic baselines for node %d: %w", nodeID, err)
	}
	rec := store.ReconcileNodeCumulativeCounters(
		nodeID,
		state,
		hasState,
		baselines,
		snap.CoreInstanceID,
		rawTotals,
		now,
		isAllowedTrafficEmail,
	)
	traffic, activeUsers := convertReconciledDeltas(rec.Deltas)
	return traffic, activeUsers, snap, nil
}

func convertReconciledDeltas(entries []store.TrafficCounterEntry) ([]metrics.TrafficDelta, int) {
	traffic := make([]metrics.TrafficDelta, 0, len(entries))
	activeSet := make(map[string]struct{}, len(entries))
	for _, d := range entries {
		up := max(d.UplinkBytes, 0)
		down := max(d.DownlinkBytes, 0)
		if up == 0 && down == 0 {
			continue
		}
		traffic = append(traffic, metrics.TrafficDelta{
			Username:      d.Email,
			UploadBytes:   up,
			DownloadBytes: down,
		})
		if baseEmail, ok := resolveSubscriptionTrafficEmail(d.Email); ok {
			activeSet[baseEmail] = struct{}{}
		}
	}
	return traffic, len(activeSet)
}

func extractUserTrafficDeltas(entries []proto.UserTrafficDelta) ([]metrics.TrafficDelta, int) {
	traffic := make([]metrics.TrafficDelta, 0, len(entries))
	activeSet := make(map[string]struct{}, len(entries))
	for _, ut := range entries {
		email := strings.TrimSpace(ut.Email)
		baseEmail, ok := resolveSubscriptionTrafficEmail(email)
		if !ok {
			continue
		}
		up := max(ut.UplinkBytes, 0)
		down := max(ut.DownlinkBytes, 0)
		if up > 0 || down > 0 {
			activeSet[baseEmail] = struct{}{}
		}
		traffic = append(traffic, metrics.TrafficDelta{
			Username:      email,
			UploadBytes:   up,
			DownloadBytes: down,
		})
	}
	return traffic, len(activeSet)
}

func extractUserOnlineIPs(entries []proto.UserOnlineIP, fallbackTS int64) []metrics.UserOnlineIP {
	if len(entries) == 0 {
		return nil
	}
	byEmail := make(map[string]metrics.UserOnlineIP, len(entries))
	for _, item := range entries {
		norm, ok := normalizeUserOnlineIP(item, fallbackTS)
		if !ok {
			continue
		}
		prev, exists := byEmail[norm.Username]
		if !exists || norm.LastSeen > prev.LastSeen || (norm.LastSeen == prev.LastSeen && norm.IP < prev.IP) {
			byEmail[norm.Username] = norm
		}
	}
	if len(byEmail) == 0 {
		return nil
	}
	emails := make([]string, 0, len(byEmail))
	for email := range byEmail {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	out := make([]metrics.UserOnlineIP, 0, len(emails))
	for _, email := range emails {
		out = append(out, byEmail[email])
	}
	return out
}

func normalizeUserOnlineIP(item proto.UserOnlineIP, fallbackTS int64) (metrics.UserOnlineIP, bool) {
	email := strings.TrimSpace(item.Email)
	if email == "" || isProtectedTransitUser(email) {
		return metrics.UserOnlineIP{}, false
	}
	if baseEmail, _, ok := xray.ParseChainUserEmail(email); ok {
		email = baseEmail
	}
	if email == "" || isProtectedTransitUser(email) {
		return metrics.UserOnlineIP{}, false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(item.IP))
	if err != nil {
		return metrics.UserOnlineIP{}, false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsUnspecified() {
		return metrics.UserOnlineIP{}, false
	}
	lastSeen := item.LastSeen
	if lastSeen <= 0 {
		lastSeen = fallbackTS
	}
	return metrics.UserOnlineIP{
		Username: email,
		IP:       addr.String(),
		LastSeen: lastSeen,
	}, true
}

func (s *ClusterSyncer) pushItemWithOptions(ctx context.Context, item renderedNodeConfig, noRestart bool) (string, string, error) {
	client, err := s.clientFactory.ClientForNode(item.node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return "", "", newNodeApplyError(item.node, ConciseTransportReason(err), err)
	}
	if client == nil {
		nerr := fmt.Errorf("sync: client factory returned nil client for node %q", item.node.Name)
		_ = s.recordNodeTransportError(ctx, item.node, nerr)
		return "", "", newNodeApplyError(item.node, SanitizeReconcileText(nerr.Error()), nerr)
	}
	return s.pushItemWithClient(ctx, client, item, noRestart)
}

func (s *ClusterSyncer) pushItemWithClient(ctx context.Context, client AgentClient, item renderedNodeConfig, noRestart bool) (string, string, error) {
	if err := s.ensureNodeTLSCertsBeforeApply(ctx, item.node); err != nil {
		s.clearAppliedConfig(item.node.ID)
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return "", "", &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   sanitizeSyncText(err.Error()),
			Err:      err,
		}
	}
	expectedHash, ver, applied, rolledBack, respHash, respErr, err := s.applyCoreConfigWithFallback(ctx, client, item, noRestart)
	if err != nil {
		s.clearAppliedConfig(item.node.ID)
		_ = s.recordNodeTransportError(ctx, item.node, err)
		wrapped := fmt.Errorf("sync: push config to node %q: %w", item.node.Name, err)
		return "", "", &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    classifyTransportErrorStage(err),
			Reason:   ConciseTransportReason(err),
			Err:      wrapped,
		}
	}

	now := s.now().UTC()
	ver = firstNonEmpty(ver, item.node.LastCoreVersion, item.node.LastXrayVersion)
	appliedHash := firstNonEmpty(respHash, item.node.LastConfigHash)

	if !applied {
		if prev, ok := s.getAppliedConfig(item.node.ID); ok && !strings.EqualFold(prev.fullHash, strings.TrimSpace(respHash)) {
			s.clearAppliedConfig(item.node.ID)
		}
		msg := sanitizeSyncText(respErr)
		if msg == "" {
			msg = fmt.Sprintf("agent rejected %s config", item.coreType)
		}
		_ = s.store.UpdateNodeStatus(ctx, item.node.ID, now, ver, appliedHash, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, ver, msg)
		wrapped := fmt.Errorf("%w: node %q (rolled_back=%t): %s", ErrConfigApplyFailed, item.node.Name, rolledBack, msg)
		return ver, appliedHash, &ReconcileError{
			NodeID:     item.node.ID,
			NodeName:   item.node.Name,
			Stage:      ClassifyAgentApplyStage(respErr, rolledBack),
			Reason:     ConciseAgentApplyReason(respErr, item.coreType),
			RolledBack: rolledBack,
			Err:        wrapped,
		}
	}
	if !strings.EqualFold(respHash, expectedHash) {
		s.clearAppliedConfig(item.node.ID)
		msg := "agent applied config hash mismatch"
		_ = s.store.UpdateNodeStatus(ctx, item.node.ID, now, ver, appliedHash, msg)
		s.emitNodeStatusFromModel(ctx, item.node, false, &now, ver, msg)
		wrapped := fmt.Errorf("%w: node %q: %s", ErrConfigApplyFailed, item.node.Name, msg)
		return ver, appliedHash, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   msg,
			Err:      wrapped,
		}
	}

	s.recordAppliedConfigWithChains(item.node.ID, nodeEndpointKey(item.node), expectedHash, item.structuralHash, item.chainRoutingSig, item.nodeStructSig)

	warnErr := sanitizeSyncText(respErr)
	if err := s.store.UpdateNodeAppliedStatus(ctx, item.node.ID, now, ver, expectedHash, item.structuralHash, warnErr); err != nil {
		wrapped := fmt.Errorf("sync: persist status for node %q: %w", item.node.Name, err)
		return ver, expectedHash, &ReconcileError{
			NodeID:   item.node.ID,
			NodeName: item.node.Name,
			Stage:    ReconcileStageApply,
			Reason:   "failed to persist node status",
			Err:      wrapped,
		}
	}
	s.emitNodeStatusFromModel(ctx, item.node, true, &now, ver, warnErr)
	return ver, expectedHash, nil
}

func (s *ClusterSyncer) ensureNodeTLSCertsBeforeApply(ctx context.Context, node store.Node) error {
	return s.syncPersistedNodeTLSCertsBeforeApply(ctx, node, false)
}

func (s *ClusterSyncer) syncPersistedNodeTLSCertsBeforeApply(ctx context.Context, node store.Node, syncIfEmpty bool) error {
	mgr := s.getTLSCertManager()
	if mgr == nil {
		return nil
	}
	return mgr.SyncNodeCertsFromStore(ctx, node, true, syncIfEmpty)
}

// EnsureClusterTLSCerts issues any missing or expired managed TLS certificates across
// all enabled nodes WITHOUT holding syncMu so slow ACME/DNS-01 challenges never block
// cluster synchronization or UI reads.
func (s *ClusterSyncer) EnsureClusterTLSCerts(ctx context.Context) error {
	mgr := s.getTLSCertManager()
	if mgr == nil || s.store == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	nodes, ok := s.listEnabledNodesForTLSPreIssue(ctx)
	if !ok {
		return nil
	}
	for _, n := range nodes {
		if normalizeNodeCoreType(n.CoreType) == core.CoreTypeNone || isUnconfiguredInitialCoreSwitchNode(n) {
			continue
		}
		if err := s.ensureNodeTLSCertsIssuedUnlocked(ctx, mgr, n); err != nil {
			return err
		}
	}
	return nil
}

func (s *ClusterSyncer) listEnabledNodesForTLSPreIssue(ctx context.Context) ([]store.Node, bool) {
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		// Defer authoritative DB failure handling to the subsequent locked loadClusterState phase.
		return nil, false
	}
	return nodes, true
}

// EnsureNodeTLSCertsDetached issues any missing or expired managed TLS certificates for
// node using a detached ACME-sized timeout budget WITHOUT holding syncMu.
func (s *ClusterSyncer) EnsureNodeTLSCertsDetached(ctx context.Context, node store.Node) error {
	mgr := s.getTLSCertManager()
	if mgr == nil || !node.Enabled || normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return nil
	}
	issueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.acmePreIssueTimeout(mgr))
	defer cancel()
	return s.ensureNodeTLSCertsIssuedUnlocked(issueCtx, mgr, node)
}

func (s *ClusterSyncer) ensureNodeTLSCertsByIDUnlocked(ctx context.Context, nodeID int64) error {
	mgr := s.getTLSCertManager()
	if mgr == nil || s.store == nil || nodeID <= 0 {
		return nil
	}
	node, ok := s.getNodeForTLSPreIssue(ctx, nodeID)
	if !ok {
		return nil
	}
	return s.ensureNodeTLSCertsIssuedUnlocked(ctx, mgr, node)
}

func (s *ClusterSyncer) getNodeForTLSPreIssue(ctx context.Context, nodeID int64) (store.Node, bool) {
	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil || !node.Enabled || normalizeNodeCoreType(node.CoreType) == core.CoreTypeNone {
		return store.Node{}, false
	}
	return *node, true
}

func (s *ClusterSyncer) ensureNodeTLSCertsIssuedUnlocked(ctx context.Context, mgr *NodeTLSCertManager, node store.Node) error {
	if _, err := mgr.EnsureNodeCertsIssued(ctx, node); err != nil {
		s.clearAppliedConfig(node.ID)
		_ = s.recordNodeTransportError(ctx, node, err)
		return &ReconcileError{
			NodeID:   node.ID,
			NodeName: node.Name,
			Stage:    ReconcileStageApply,
			Reason:   sanitizeSyncText(err.Error()),
			Err:      err,
		}
	}
	return nil
}

func (s *ClusterSyncer) acmePreIssueTimeout(mgr *NodeTLSCertManager) time.Duration {
	issueTimeout := defaultNodeTLSIssueTimeout
	if mgr != nil && mgr.ACMEIssueTimeout() > 0 {
		issueTimeout = mgr.ACMEIssueTimeout()
	}
	return max(issueTimeout+30*time.Second, defaultDetachedApplyTimeout)
}

func (s *ClusterSyncer) applyCoreConfigWithFallback(
	ctx context.Context,
	client AgentClient,
	item renderedNodeConfig,
	noRestart bool,
) (expectedHash, ver string, applied, rolledBack bool, respHash, respErr string, err error) {
	if coreClient, ok := client.(CoreAgentClient); ok {
		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, aerr := coreClient.ApplyCoreConfig(rpcCtx, &proto.ApplyCoreConfigRequest{
			CoreType:       item.coreType,
			Config:         string(item.raw),
			ExpectedHash:   item.hash,
			NoRestart:      noRestart,
			GracefulReload: item.caps.SupportsGracefulReload,
		})
		cancel()
		if aerr == nil {
			return item.hash, resp.CoreVersion, resp.Applied, resp.RolledBack, resp.ConfigHash, resp.Error, nil
		}
		if !isLegacyEndpointNotFoundError(aerr) || item.coreType != core.CoreTypeXray {
			return "", "", false, false, "", "", aerr
		}
	} else if item.coreType != core.CoreTypeXray {
		return "", "", false, false, "", "", fmt.Errorf("agent client for %q node %q does not support /agent/v1/core/config", item.coreType, item.node.Name)
	}

	if len(item.legacyRaw) == 0 || item.legacyHash == "" {
		return "", "", false, false, "", "", fmt.Errorf("missing legacy xray payload for node %q", item.node.Name)
	}
	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, lerr := client.ApplyConfig(rpcCtx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(item.legacyRaw),
		ExpectedHash: item.legacyHash,
		NoRestart:    noRestart,
	})
	cancel()
	if lerr != nil {
		return "", "", false, false, "", "", lerr
	}
	return item.legacyHash, resp.XrayVersion, resp.Applied, resp.RolledBack, resp.ConfigHash, resp.Error, nil
}

// recordNodeTransportError records last_error on a node without fabricating a fresh
// last_seen_at timestamp or overwriting concurrent administrative config columns.
func (s *ClusterSyncer) recordNodeTransportError(ctx context.Context, node store.Node, err error) error {
	sanitized := sanitizeSyncError(err)
	uErr := s.store.UpdateNodeLastError(ctx, node.ID, sanitized)
	ver := firstNonEmpty(node.LastCoreVersion, node.LastXrayVersion)
	s.emitNodeStatusFromModel(ctx, node, false, node.LastSeenAt, ver, sanitized)
	return uErr
}

func (s *ClusterSyncer) emitNodeStatusFromModel(ctx context.Context, node store.Node, xrayUp bool, lastSeen *time.Time, xrayVer, lastErr string) {
	if s == nil || s.onNodeStatus == nil {
		return
	}
	var seenCopy *time.Time
	if lastSeen != nil {
		t := *lastSeen
		seenCopy = &t
	}
	s.onNodeStatus(ctx, NodeStatusUpdate{
		NodeID:          node.ID,
		Name:            node.Name,
		Enabled:         node.Enabled,
		XrayUp:          xrayUp,
		LastSeenAt:      seenCopy,
		LastXrayVersion: xrayVer,
		LastError:       sanitizeSyncText(lastErr),
	})
}

func (s *ClusterSyncer) withAgentTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.agentTimeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, s.agentTimeout)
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

func (s *ClusterSyncer) evaluateSnapshotTransitStatus(ctx context.Context, node *store.Node, health *proto.HealthResponse, client AgentClient) (transitEvalResult, error) {
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return transitEvalResult{}, fmt.Errorf("sync: list chains for snapshot: %w", err)
	}
	return s.evaluateGraphTransitStatus(ctx, node, health, chains, client)
}

func (s *ClusterSyncer) evaluateGraphTransitStatus(
	ctx context.Context,
	node *store.Node,
	health *proto.HealthResponse,
	chains []store.Chain,
	client AgentClient,
) (transitEvalResult, error) {
	if health == nil || !healthCoreRunning(health, node.CoreType) {
		return transitEvalResult{}, nil
	}
	allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return transitEvalResult{}, fmt.Errorf("sync: list nodes for transit check: %w", err)
	}
	reg := s.effectiveRegistry()
	if !checkGraphNodeInboundsForCoreWithRegistry(reg, node, chains, allNodes, health.ActiveInbounds) {
		return transitEvalResult{}, nil
	}

	var resolveDialer dialerOutboundResolver
	if nodeHasGatewayHopBetweenNodes(node.ID, chains) {
		gateways, err := s.store.ListExternalGateways(ctx)
		if err != nil {
			return transitEvalResult{}, fmt.Errorf("sync: list external gateways for transit check: %w", err)
		}
		nodeConfigs, _, err := s.buildClusterNodeConfigs(allNodes, false, 0)
		if err != nil {
			return transitEvalResult{}, err
		}
		clusterIPs := xray.CollectClusterIPs(nodeConfigs)
		gwByID := make(map[int64]store.ExternalGateway, len(gateways))
		for _, gw := range gateways {
			gwByID[gw.ID] = gw
		}
		parsedByGW := make(map[int64]*upstream.ParsedUpstream)
		resolveDialer = func(chainID int64, hop store.ChainHop) (json.RawMessage, error) {
			tag := fmt.Sprintf("gw-c%d-h%d", chainID, hop.HopOrder)
			return s.resolveGatewayOutboundByID(ctx, chainID, hop.GatewayIDValue(), tag, gwByID, parsedByGW, clusterIPs, false)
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
	return s.runTransitTargetProbesDetailed(ctx, prober, targets), nil
}

func checkGraphNodeInboundsForCore(node *store.Node, chains []store.Chain, allNodes []store.Node, activeInbounds []string) bool {
	return checkGraphNodeInboundsForCoreWithRegistry(core.DefaultRegistry(), node, chains, allNodes, activeInbounds)
}

func checkGraphNodeInboundsForCoreWithRegistry(reg *core.Registry, node *store.Node, chains []store.Chain, allNodes []store.Node, activeInbounds []string) bool {
	if node == nil {
		return false
	}
	coreType := normalizeNodeCoreType(node.CoreType)
	if (coreType == core.CoreTypeHAProxy || coreType == core.CoreTypeXray || coreType == core.CoreTypeSingbox) && normalizeNodeConfigMode(node.ConfigMode) == core.ConfigModeRaw {
		return len(activeInbounds) > 0
	}

	nodeByID := make(map[int64]store.Node, len(allNodes)+1)
	for _, n := range allNodes {
		nodeByID[n.ID] = n
	}
	nodeByID[node.ID] = *node

	for _, c := range chains {
		if !checkNodeInboundsForSingleChain(reg, node, coreType, c, nodeByID, activeInbounds) {
			return false
		}
	}
	return true
}

func checkNodeInboundsForSingleChain(
	reg *core.Registry,
	node *store.Node,
	coreType string,
	c store.Chain,
	nodeByID map[int64]store.Node,
	activeInbounds []string,
) bool {
	if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole {
		return true
	}
	hops := sortedStoreChainHops(c.Hops)
	termIdx := resolveStoreChainTerminatingIdx(hops, nodeByID)
	for i, h := range hops {
		if !h.IsNode() || h.NodeIDValue() != node.ID {
			continue
		}
		if coreType == core.CoreTypeHAProxy {
			port := effectiveHAProxyEntryPort(c.EntryPort, *node)
			if !slices.Contains(activeInbounds, fmt.Sprintf("ft_port_%d", port)) {
				return false
			}
			continue
		}
		if i == termIdx && termIdx > 0 {
			if !hasL4ClientInboundForChainHop(activeInbounds, *node, c.EntryPort, c.ClientInboundTag, h.TransitFamily) {
				return false
			}
			continue
		}
		if i <= termIdx && !hasEntryInboundForChain(coreType, activeInbounds, c.EntryPort, c.ClientInboundTag) {
			return false
		}
		if i > termIdx && !hasNodeHopTransitInbounds(reg, activeInbounds, *node, hops, i, nodeByID) {
			return false
		}
	}
	return true
}

func hasNodeHopTransitInbounds(
	reg *core.Registry,
	activeInbounds []string,
	node store.Node,
	hops []store.ChainHop,
	idx int,
	nodeByID map[int64]store.Node,
) bool {
	h := hops[idx]
	effTag := resolveEffectiveTransitTagForSyncWithRegistry(reg, prevHopCoreType(hops, idx, nodeByID), node, h.TransitFamily, h.TransitInboundTag)
	if !hasTransitInboundForFamilyAndTag(activeInbounds, h.TransitFamily, effTag) {
		return false
	}
	fbTag := strings.TrimSpace(h.FallbackTransitInboundTag)
	if fbTag == "" {
		return true
	}
	fbFam := h.TransitFamily
	if xray.IsPreferTransitFamily(fbFam) {
		fbFam = xray.TransitFamilyIPv4
	}
	return hasTransitInboundForFamilyAndTag(activeInbounds, fbFam, fbTag)
}

func resolveStoreChainTerminatingIdx(hops []store.ChainHop, nodeByID map[int64]store.Node) int {
	for i, h := range hops {
		if !h.IsNode() {
			continue
		}
		n, ok := nodeByID[h.NodeIDValue()]
		if !ok || normalizeNodeCoreType(n.CoreType) != core.CoreTypeHAProxy {
			return i
		}
	}
	return 0
}

func effectiveHAProxyEntryPort(entryPort int, n store.Node) int {
	if entryPort > 0 {
		return entryPort
	}
	if strings.TrimSpace(n.CoreConfigJSON) != "" {
		var parsed struct {
			DefaultListenPort int `json:"default_listen_port"`
		}
		if err := json.Unmarshal([]byte(n.CoreConfigJSON), &parsed); err == nil && parsed.DefaultListenPort > 0 {
			return parsed.DefaultListenPort
		}
	}
	return xray.DefaultPublicPort
}

func hasL4ClientInboundForChainHop(activeInbounds []string, node store.Node, entryPort int, clientInboundTag, family string) bool {
	tag := strings.TrimSpace(clientInboundTag)
	if tag != "" {
		prefix := xray.NamedInboundWireTagPrefix(tag)
		dualTag := prefix + "--l4"
		v4Tag := prefix + "--l4-v4"
		v6Tag := prefix + "--l4-v6"
		switch family {
		case xray.TransitFamilyWG0:
			return slices.Contains(activeInbounds, prefix+"--l4-wg")
		case xray.TransitFamilyIPv6:
			return slices.Contains(activeInbounds, v6Tag) || slices.Contains(activeInbounds, dualTag)
		case "", xray.TransitFamilyIPv4:
			return slices.Contains(activeInbounds, v4Tag) || slices.Contains(activeInbounds, dualTag)
		case xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4Prefer:
			return slices.Contains(activeInbounds, dualTag) ||
				(slices.Contains(activeInbounds, v4Tag) && slices.Contains(activeInbounds, v6Tag))
		default:
			return false
		}
	}
	return hasL4ClientInboundForHop(activeInbounds, node, entryPort, family)
}

func hasL4ClientInboundForHop(activeInbounds []string, node store.Node, entryPort int, family string) bool {
	targetPort := entryPort
	if targetPort <= 0 {
		if node.ExitSNIMux {
			if node.DirectPort > 0 {
				targetPort = node.DirectPort
			} else {
				targetPort = xray.DefaultDirectPort
			}
		} else {
			targetPort = xray.DefaultPublicPort
		}
	}
	dualTag := l4ClientTagForPort("client-l4", targetPort)
	v4Tag := l4ClientTagForPort("client-l4-v4", targetPort)
	v6Tag := l4ClientTagForPort("client-l4-v6", targetPort)
	switch family {
	case xray.TransitFamilyWG0:
		return slices.Contains(activeInbounds, l4ClientTagForPort("client-l4-wg", targetPort))
	case xray.TransitFamilyIPv6:
		return slices.Contains(activeInbounds, v6Tag) || slices.Contains(activeInbounds, dualTag)
	case "", xray.TransitFamilyIPv4:
		return slices.Contains(activeInbounds, v4Tag) || slices.Contains(activeInbounds, dualTag)
	case xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4Prefer:
		return slices.Contains(activeInbounds, dualTag) ||
			(slices.Contains(activeInbounds, v4Tag) && slices.Contains(activeInbounds, v6Tag))
	default:
		return false
	}
}

func l4ClientTagForPort(prefix string, targetPort int) string {
	if targetPort == xray.DefaultPublicPort {
		return prefix
	}
	return fmt.Sprintf("%s-p%d", prefix, targetPort)
}

func hasEntryInboundForChain(coreType string, activeInbounds []string, entryPort int, clientInboundTag string) bool {
	if coreType == core.CoreTypeSingbox {
		return hasSingboxEntryInbound(activeInbounds, entryPort, clientInboundTag)
	}
	if tag := strings.TrimSpace(clientInboundTag); tag != "" {
		prefix := xray.NamedInboundWireTagPrefix(tag)
		return slices.Contains(activeInbounds, prefix) ||
			slices.Contains(activeInbounds, prefix+"--v4") ||
			slices.Contains(activeInbounds, prefix+"--v6")
	}
	return hasEntryInboundForPort(activeInbounds, entryPort)
}

func hasSingboxEntryInbound(activeInbounds []string, entryPort int, clientInboundTag string) bool {
	if tag := strings.TrimSpace(clientInboundTag); tag != "" {
		prefix := xray.NamedInboundWireTagPrefix(tag)
		return slices.Contains(activeInbounds, prefix) ||
			slices.Contains(activeInbounds, fmt.Sprintf("%s-p%d", prefix, entryPort)) ||
			hasSingboxTagWithPrefix(activeInbounds, prefix+"-p")
	}
	return slices.Contains(activeInbounds, "client-in") ||
		hasSingboxTagWithPrefix(activeInbounds, "client-in-")
}

func hasSingboxTagWithPrefix(activeInbounds []string, prefix string) bool {
	for _, inb := range activeInbounds {
		if strings.HasPrefix(inb, prefix) {
			return true
		}
	}
	return false
}

func hasEntryInboundForPort(activeInbounds []string, entryPort int) bool {
	if entryPort == 0 || entryPort == xray.DefaultPublicPort {
		return slices.Contains(activeInbounds, "client") ||
			slices.Contains(activeInbounds, "client-v4") ||
			slices.Contains(activeInbounds, "client-v6")
	}
	dual := fmt.Sprintf("client-p%d", entryPort)
	v4 := fmt.Sprintf("client-p%d-v4", entryPort)
	v6 := fmt.Sprintf("client-p%d-v6", entryPort)
	return slices.Contains(activeInbounds, dual) ||
		slices.Contains(activeInbounds, v4) ||
		slices.Contains(activeInbounds, v6)
}

func hasTransitInboundForFamily(activeInbounds []string, family string) bool {
	return hasTransitInboundForFamilyAndTag(activeInbounds, family, "")
}

func hasTransitInboundForFamilyAndTag(activeInbounds []string, family, transitInboundTag string) bool {
	prefix := "transit"
	if trimmed := strings.TrimSpace(transitInboundTag); trimmed != "" {
		prefix = xray.NamedTransitInboundWireTagPrefix(trimmed)
	}
	v4 := prefix + "-v4"
	v6 := prefix + "-v6"
	switch family {
	case "", xray.TransitFamilyIPv4:
		return slices.Contains(activeInbounds, prefix) || slices.Contains(activeInbounds, v4)
	case xray.TransitFamilyIPv6:
		return slices.Contains(activeInbounds, prefix) || slices.Contains(activeInbounds, v6)
	case xray.TransitFamilyIPv6Prefer, xray.TransitFamilyIPv4Prefer:
		return slices.Contains(activeInbounds, prefix) ||
			(slices.Contains(activeInbounds, v4) && slices.Contains(activeInbounds, v6))
	case xray.TransitFamilyWG0:
		return slices.Contains(activeInbounds, "transit-wg") || slices.Contains(activeInbounds, "transit-wg-tcp")
	default:
		return false
	}
}

type dialerOutboundResolver func(chainID int64, hop store.ChainHop) (json.RawMessage, error)

type transitEdgeKey struct {
	nextNodeID                int64
	family                    string
	port                      int
	transitInboundTag         string
	fallbackTransitInboundTag string
	gatewayPath               string
}

func nodeHasGatewayHopBetweenNodes(nodeID int64, chains []store.Chain) bool {
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole || len(c.Hops) < 2 {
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

func formatGatewayPathKey(gwIDs []int64) string {
	if len(gwIDs) == 0 {
		return ""
	}
	var b strings.Builder
	for i, id := range gwIDs {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(id, 10))
	}
	return b.String()
}

func collectGraphOutgoingProbeTargets(nodeID int64, chains []store.Chain, allNodes []store.Node) ([]transitProbeTarget, bool) {
	return collectGraphOutgoingProbeTargetsWithRegistry(core.DefaultRegistry(), nodeID, chains, allNodes, nil)
}

func collectGraphOutgoingProbeTargetsWithDialers(
	nodeID int64,
	chains []store.Chain,
	allNodes []store.Node,
	resolveDialer dialerOutboundResolver,
) ([]transitProbeTarget, bool) {
	return collectGraphOutgoingProbeTargetsWithRegistry(core.DefaultRegistry(), nodeID, chains, allNodes, resolveDialer)
}

func collectGraphOutgoingProbeTargetsWithRegistry(
	reg *core.Registry,
	nodeID int64,
	chains []store.Chain,
	allNodes []store.Node,
	resolveDialer dialerOutboundResolver,
) ([]transitProbeTarget, bool) {
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	nodeByID := make(map[int64]store.Node, len(allNodes))
	for _, n := range allNodes {
		nodeByID[n.ID] = n
	}

	seenEdges := make(map[transitEdgeKey]struct{})
	var targets []transitProbeTarget

	for _, c := range chains {
		if !c.Enabled || c.EgressMode == xray.ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		if !collectChainOutgoingProbeTargetsWithRegistry(reg, nodeID, c, nodeByID, seenEdges, &targets, resolveDialer) {
			return nil, false
		}
	}
	return targets, true
}

func collectChainOutgoingProbeTargets(
	nodeID int64,
	c store.Chain,
	nodeByID map[int64]store.Node,
	seenEdges map[transitEdgeKey]struct{},
	targets *[]transitProbeTarget,
	resolveDialer dialerOutboundResolver,
) bool {
	return collectChainOutgoingProbeTargetsWithRegistry(core.DefaultRegistry(), nodeID, c, nodeByID, seenEdges, targets, resolveDialer)
}

func collectChainOutgoingProbeTargetsWithRegistry(
	reg *core.Registry,
	nodeID int64,
	c store.Chain,
	nodeByID map[int64]store.Node,
	seenEdges map[transitEdgeKey]struct{},
	targets *[]transitProbeTarget,
	resolveDialer dialerOutboundResolver,
) bool {
	hops := sortedStoreChainHops(c.Hops)
	for i := 0; i < len(hops)-1; i++ {
		if !hops[i].IsNode() || hops[i].NodeIDValue() != nodeID {
			continue
		}
		if !collectSingleOutgoingEdge(reg, c.ID, c.EntryPort, c.ClientInboundTag, hops, i, nodeByID, seenEdges, targets, resolveDialer) {
			return false
		}
	}
	return true
}

func resolveEdgeTransitMeta(
	reg *core.Registry,
	srcNode, nextNode store.Node,
	fam string,
	nextHop store.ChainHop,
	entryPort int,
	clientInboundTag string,
) (string, string, int) {
	srcCore := normalizeNodeCoreType(srcNode.CoreType)
	transitInboundTag := resolveEffectiveTransitTagForSyncWithRegistry(reg, srcCore, nextNode, fam, nextHop.TransitInboundTag)
	if srcCore == core.CoreTypeHAProxy {
		return transitInboundTag, "", resolveL4ProbePort(entryPort, clientInboundTag, nextNode)
	}
	fbInboundTag := ""
	if fam != xray.TransitFamilyWG0 {
		fbInboundTag = strings.TrimSpace(nextHop.FallbackTransitInboundTag)
	}
	return transitInboundTag, fbInboundTag, resolveHopProbePortForKeyWithRegistry(reg, nextNode, transitInboundTag, fam)
}

func stampProbeTargetMeta(target *transitProbeTarget, fromNodeID int64, gatewayPath string) {
	target.FromNodeID = fromNodeID
	target.GatewayPath = gatewayPath
	if target.Fallback != nil {
		target.Fallback.FromNodeID = fromNodeID
		target.Fallback.GatewayPath = gatewayPath
	}
	for i := range target.ExtraFallbacks {
		target.ExtraFallbacks[i].FromNodeID = fromNodeID
		target.ExtraFallbacks[i].GatewayPath = gatewayPath
	}
}

func collectSingleOutgoingEdge(
	reg *core.Registry,
	chainID int64,
	entryPort int,
	clientInboundTag string,
	hops []store.ChainHop,
	startIdx int,
	nodeByID map[int64]store.Node,
	seenEdges map[transitEdgeKey]struct{},
	targets *[]transitProbeTarget,
	resolveDialer dialerOutboundResolver,
) bool {
	gwIDs, gwHops, nextIdx, ok := scanFollowingGatewayHops(hops, startIdx)
	if !ok {
		return false
	}
	if nextIdx >= len(hops) {
		// Trailing gateway hops have no downstream managed node to probe via transit.
		return true
	}
	nextHop := hops[nextIdx]
	if !nextHop.IsNode() || nextHop.NodeIDValue() <= 0 {
		return false
	}
	fam := effectiveTransitFamily(nextHop.TransitFamily)
	if len(gwIDs) > 0 && fam == xray.TransitFamilyWG0 {
		return false
	}
	nextNodeID := nextHop.NodeIDValue()
	nextNode, exists := nodeByID[nextNodeID]
	if !exists || !nextNode.Enabled {
		return false
	}
	srcNode := nodeByID[hops[startIdx].NodeIDValue()]
	transitInboundTag, fbInboundTag, edgePort := resolveEdgeTransitMeta(reg, srcNode, nextNode, fam, nextHop, entryPort, clientInboundTag)
	key := transitEdgeKey{
		nextNodeID:                nextNodeID,
		family:                    fam,
		port:                      edgePort,
		transitInboundTag:         transitInboundTag,
		fallbackTransitInboundTag: fbInboundTag,
		gatewayPath:               formatGatewayPathKey(gwIDs),
	}
	if _, dup := seenEdges[key]; dup {
		return true
	}
	seenEdges[key] = struct{}{}

	target, appendTarget, ok := resolveOutgoingEdgeTarget(reg, chainID, entryPort, clientInboundTag, srcNode, nextNode, fam, transitInboundTag, fbInboundTag, gwHops, resolveDialer)
	if !ok {
		return false
	}
	if appendTarget {
		stampProbeTargetMeta(&target, srcNode.ID, key.gatewayPath)
		if target.TargetNodeName == "" {
			target.TargetNodeName = nextNode.Name
		}
		*targets = append(*targets, target)
	}
	return true
}

func effectiveTransitFamily(fam string) string {
	if fam == "" {
		return xray.TransitFamilyIPv4
	}
	return fam
}

func resolveOutgoingEdgeTarget(
	reg *core.Registry,
	chainID int64,
	entryPort int,
	clientInboundTag string,
	srcNode store.Node,
	nextNode store.Node,
	fam string,
	transitInboundTag string,
	fbInboundTag string,
	gwHops []store.ChainHop,
	resolveDialer dialerOutboundResolver,
) (transitProbeTarget, bool, bool) {
	if normalizeNodeCoreType(srcNode.CoreType) == core.CoreTypeHAProxy {
		if len(gwHops) > 0 {
			return transitProbeTarget{}, false, false
		}
		if xray.IsPreferTransitFamily(fam) {
			return buildPreferL4PassthroughProbeTarget(entryPort, clientInboundTag, nextNode, fam)
		}
		target, ok := buildL4PassthroughProbeTarget(entryPort, clientInboundTag, nextNode, fam)
		return target, ok, ok
	}
	if fbInboundTag != "" {
		return buildFallbackInboundProbeTarget(reg, chainID, nextNode, transitInboundTag, fbInboundTag, fam, gwHops, resolveDialer)
	}
	if xray.IsPreferTransitFamily(fam) {
		return buildPreferHopProbeTargetForInbound(reg, chainID, nextNode, transitInboundTag, fam, gwHops, resolveDialer)
	}
	target, needProbe, ok := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, transitInboundTag, fam)
	if !ok || !needProbe {
		return transitProbeTarget{}, false, ok
	}
	if len(gwHops) > 0 {
		dialers, err := resolveHopDialerChain(chainID, gwHops, resolveDialer)
		if err != nil {
			return transitProbeTarget{}, false, false
		}
		target.DialerChain = dialers
	}
	return target, true, true
}

func buildFallbackInboundProbeTarget(
	reg *core.Registry,
	chainID int64,
	nextNode store.Node,
	primaryTag, fallbackTag, fam string,
	gwHops []store.ChainHop,
	resolveDialer dialerOutboundResolver,
) (transitProbeTarget, bool, bool) {
	var (
		dialers []json.RawMessage
		err     error
	)
	if len(gwHops) > 0 {
		dialers, err = resolveHopDialerChain(chainID, gwHops, resolveDialer)
		if err != nil {
			return transitProbeTarget{}, false, false
		}
	}
	if xray.IsPreferTransitFamily(fam) {
		primary, need, ok := buildPreferHopProbeTargetForInbound(reg, chainID, nextNode, primaryTag, fam, gwHops, resolveDialer)
		if !ok || !need || primary.Fallback == nil {
			return transitProbeTarget{}, false, false
		}
		backup, needFB, okFB := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, fallbackTag, xray.TransitFamilyIPv4)
		if !okFB || !needFB {
			return transitProbeTarget{}, false, false
		}
		backup.Label = fallbackTag
		backup.DialerChain = dialers
		primary.Label = primary.PrimaryFamily
		primary.Fallback.Label = primary.FallbackFamily
		primary.ExtraFallbacks = []transitProbeTarget{backup}
		return primary, true, true
	}
	primary, need1, ok1 := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, primaryTag, fam)
	backup, need2, ok2 := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, fallbackTag, fam)
	if !ok1 || !ok2 || !need1 || !need2 {
		return transitProbeTarget{}, false, false
	}
	primary.DialerChain = dialers
	backup.DialerChain = dialers
	primary.Label = firstNonEmpty(primaryTag, "primary")
	backup.Label = fallbackTag
	primary.Fallback = &backup
	primary.PrimaryFamily = primary.Label
	primary.FallbackFamily = backup.Label
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

func buildPreferL4PassthroughProbeTarget(entryPort int, clientInboundTag string, nextNode store.Node, fam string) (transitProbeTarget, bool, bool) {
	primaryFam := xray.PrimaryTransitFamily(fam)
	fallbackFam := xray.FallbackTransitFamily(fam)
	primary, ok1 := buildL4PassthroughProbeTarget(entryPort, clientInboundTag, nextNode, primaryFam)
	fallback, ok2 := buildL4PassthroughProbeTarget(entryPort, clientInboundTag, nextNode, fallbackFam)
	if !ok1 || !ok2 {
		return transitProbeTarget{}, false, false
	}
	primary.Fallback = &fallback
	primary.PrimaryFamily = primaryFam
	primary.FallbackFamily = fallbackFam
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

func buildPreferHopProbeTargetForInbound(
	reg *core.Registry,
	chainID int64,
	nextNode store.Node,
	transitInboundTag string,
	fam string,
	gwHops []store.ChainHop,
	resolveDialer dialerOutboundResolver,
) (transitProbeTarget, bool, bool) {
	primaryFam := xray.PrimaryTransitFamily(fam)
	fallbackFam := xray.FallbackTransitFamily(fam)
	primary, need1, ok1 := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, transitInboundTag, primaryFam)
	fallback, need2, ok2 := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, transitInboundTag, fallbackFam)
	if !ok1 || !ok2 || !need1 || !need2 {
		return transitProbeTarget{}, false, false
	}
	if len(gwHops) > 0 {
		dialers, err := resolveHopDialerChain(chainID, gwHops, resolveDialer)
		if err != nil {
			return transitProbeTarget{}, false, false
		}
		primary.DialerChain = dialers
		fallback.DialerChain = dialers
	}
	primary.Fallback = &fallback
	primary.PrimaryFamily = primaryFam
	primary.FallbackFamily = fallbackFam
	primary.TargetNodeName = nextNode.Name
	return primary, true, true
}

func resolveL4ProbePort(entryPort int, clientInboundTag string, nextNode store.Node) int {
	if normalizeNodeCoreType(nextNode.CoreType) == core.CoreTypeHAProxy {
		return effectiveHAProxyEntryPort(entryPort, nextNode)
	}
	return resolveXrayL4TargetPortBestEffort(nextNode, entryPort, clientInboundTag)
}

func buildL4PassthroughProbeTarget(entryPort int, clientInboundTag string, nextNode store.Node, family string) (transitProbeTarget, bool) {
	var ip string
	switch family {
	case xray.TransitFamilyIPv6:
		ip = strings.TrimSpace(nextNode.PublicIPv6)
	case xray.TransitFamilyWG0:
		ip = strings.TrimSpace(nextNode.WGIP)
	default:
		ip = strings.TrimSpace(nextNode.PublicIPv4)
	}
	if ip == "" {
		return transitProbeTarget{}, false
	}
	port := resolveL4ProbePort(entryPort, clientInboundTag, nextNode)
	return transitProbeTarget{
		IP:   ip,
		Port: port,
		Mode: proto.TransitProbeModeTCP,
	}, true
}

func scanFollowingGatewayHops(hops []store.ChainHop, startIdx int) ([]int64, []store.ChainHop, int, bool) {
	var gwIDs []int64
	var gwHops []store.ChainHop
	j := startIdx + 1
	for j < len(hops) && hops[j].IsGateway() {
		gwID := hops[j].GatewayIDValue()
		if gwID <= 0 {
			return nil, nil, 0, false
		}
		gwIDs = append(gwIDs, gwID)
		gwHops = append(gwHops, hops[j])
		j++
	}
	return gwIDs, gwHops, j, true
}

func resolveHopDialerChain(chainID int64, gwHops []store.ChainHop, resolveDialer dialerOutboundResolver) ([]json.RawMessage, error) {
	if resolveDialer == nil {
		return nil, errors.New("dialer resolver unavailable")
	}
	dialers := make([]json.RawMessage, 0, len(gwHops))
	for _, gh := range gwHops {
		outbound, err := resolveDialer(chainID, gh)
		if err != nil {
			return nil, err
		}
		dialers = append(dialers, outbound)
	}
	return dialers, nil
}

func prevHopCoreType(hops []store.ChainHop, idx int, nodeByID map[int64]store.Node) string {
	if idx <= 0 || !hops[idx-1].IsNode() {
		return ""
	}
	prevNode, ok := nodeByID[hops[idx-1].NodeIDValue()]
	if !ok {
		return ""
	}
	return normalizeNodeCoreType(prevNode.CoreType)
}

func resolveEffectiveTransitTagForSync(prevCoreType string, nextNode store.Node, family, rawTag string) string {
	return resolveEffectiveTransitTagForSyncWithRegistry(core.DefaultRegistry(), prevCoreType, nextNode, family, rawTag)
}

func resolveEffectiveTransitTagForSyncWithRegistry(reg *core.Registry, prevCoreType string, nextNode store.Node, family, rawTag string) string {
	trimmed := strings.TrimSpace(rawTag)
	if trimmed != "" || prevCoreType != core.CoreTypeSingbox || normalizeNodeCoreType(nextNode.CoreType) != core.CoreTypeXray || family == xray.TransitFamilyWG0 {
		return trimmed
	}
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	inbounds, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(storeNodeToXrayNodeConfig(nextNode)))
	if err != nil {
		return trimmed
	}
	desc, ok := core.ResolveEffectiveTransitInbound(inbounds, prevCoreType, core.CoreTypeXray, family, trimmed)
	if !ok {
		return trimmed
	}
	return desc.Tag
}

func resolveHopProbePortForKey(nextNode store.Node, transitInboundTag, family string) int {
	return resolveHopProbePortForKeyWithRegistry(core.DefaultRegistry(), nextNode, transitInboundTag, family)
}

func resolveHopProbePortForKeyWithRegistry(reg *core.Registry, nextNode store.Node, transitInboundTag, family string) int {
	if target, need, ok := buildHopProbeTargetForInboundWithRegistry(reg, nextNode, transitInboundTag, xray.PrimaryTransitFamily(family)); ok && need {
		return target.Port
	}
	if nextNode.TransitPort > 0 {
		return nextNode.TransitPort
	}
	return xray.DefaultTransitPort
}

func buildHopProbeTarget(nextNode store.Node, family string) (transitProbeTarget, bool, bool) {
	return buildHopProbeTargetForInbound(nextNode, "", family)
}

func buildHopProbeTargetForInbound(nextNode store.Node, transitInboundTag, family string) (transitProbeTarget, bool, bool) {
	return buildHopProbeTargetForInboundWithRegistry(core.DefaultRegistry(), nextNode, transitInboundTag, family)
}

func buildHopProbeTargetForInboundWithRegistry(reg *core.Registry, nextNode store.Node, transitInboundTag, family string) (transitProbeTarget, bool, bool) {
	tag := strings.TrimSpace(transitInboundTag)
	if tag != "" {
		return buildNamedHopProbeTargetWithRegistry(reg, nextNode, tag, family)
	}
	ct := normalizeNodeCoreType(nextNode.CoreType)
	if ct == core.CoreTypeSingbox {
		return buildSingboxPrimaryHopProbeTarget(nextNode, family)
	}
	var xCfg core.XrayCoreConfig
	if ct == core.CoreTypeXray {
		raw := strings.TrimSpace(nextNode.CoreConfigJSON)
		if raw != "" && raw != "{}" {
			_ = json.Unmarshal([]byte(raw), &xCfg)
		}
	}
	transitPort := nextNode.TransitPort
	if xCfg.TransitPort > 0 {
		transitPort = xCfg.TransitPort
	}
	if transitPort == 0 {
		transitPort = xray.DefaultTransitPort
	}
	if transitPort < 1 || transitPort > 65535 {
		return transitProbeTarget{}, false, false
	}
	if family == xray.TransitFamilyWG0 {
		ip := strings.TrimSpace(nextNode.WGIP)
		if ip == "" {
			return transitProbeTarget{}, false, false
		}
		return transitProbeTarget{IP: ip, Port: transitPort, Mode: proto.TransitProbeModeTCP}, true, true
	}
	return buildPublicHopProbeTarget(nextNode, xCfg, transitPort, family)
}

func buildSingboxPrimaryHopProbeTarget(nextNode store.Node, family string) (transitProbeTarget, bool, bool) {
	cfg, err := core.ParseSingboxCoreConfig(nextNode.CoreConfigJSON)
	if err != nil {
		return transitProbeTarget{}, false, false
	}
	port := cfg.EffectiveTransitPort()
	if family == xray.TransitFamilyWG0 {
		ip := strings.TrimSpace(nextNode.WGIP)
		if ip == "" {
			return transitProbeTarget{}, false, false
		}
		return transitProbeTarget{IP: ip, Port: port, Mode: proto.TransitProbeModeTCP}, true, true
	}
	sni := strings.TrimSpace(nextNode.RealitySNI)
	if sni == "" {
		return transitProbeTarget{}, false, false
	}
	target := transitProbeTarget{Port: port, SNI: sni}
	if !populateHopProbeEndpoint(&target, nextNode, core.XrayCoreConfig{}, xray.SecurityModeReality, family) {
		return transitProbeTarget{}, false, false
	}
	return target, true, true
}

func buildNamedHopProbeTargetWithRegistry(reg *core.Registry, nextNode store.Node, tag, family string) (transitProbeTarget, bool, bool) {
	if family == xray.TransitFamilyWG0 {
		return transitProbeTarget{}, false, false
	}
	if reg == nil {
		reg = core.DefaultRegistry()
	}
	inbounds, err := core.ResolveNodeTransitInbounds(reg, core.NodeContextFromNode(storeNodeToXrayNodeConfig(nextNode)))
	if err != nil {
		return transitProbeTarget{}, false, false
	}
	desc, found := core.FindTransitInbound(inbounds, tag)
	if !found || !desc.Enabled {
		return transitProbeTarget{}, false, false
	}
	port := desc.PublishedPort
	if port < 1 || port > 65535 {
		return transitProbeTarget{}, false, false
	}
	sni := desc.SNI
	if sni == "" && (desc.SecurityMode == xray.SecurityModeTLS || desc.SecurityMode == xray.SecurityModeNone) {
		cdnDomain := ""
		if desc.CDNHost != "" && !xray.IsPublicEndpointIP(desc.CDNHost) {
			cdnDomain = strings.ToLower(desc.CDNHost)
		}
		sni = firstNonEmpty(strings.ToLower(strings.TrimSpace(nextNode.PublicDomain)), cdnDomain)
	}
	if sni == "" {
		return transitProbeTarget{}, false, false
	}
	pseudo := core.XrayCoreConfig{
		TransitSecurityMode: desc.SecurityMode,
		TransitCDNHost:      desc.CDNHost,
		TransitCDNPort:      desc.CDNPort,
		TransitSNI:          desc.SNI,
		TransitALPN:         desc.ALPN,
	}
	target := transitProbeTarget{
		Port: port,
		SNI:  sni,
		ALPN: append([]string(nil), desc.ALPN...),
	}
	if !populateHopProbeEndpoint(&target, nextNode, pseudo, desc.SecurityMode, family) {
		return transitProbeTarget{}, false, false
	}
	return target, true, true
}

func buildPublicHopProbeTarget(nextNode store.Node, xCfg core.XrayCoreConfig, transitPort int, family string) (transitProbeTarget, bool, bool) {
	secMode := strings.ToLower(strings.TrimSpace(xCfg.TransitSecurityMode))
	if secMode == "" {
		secMode = xray.SecurityModeReality
	}
	port := transitPort
	if xCfg.TransitCDNPort > 0 {
		port = xCfg.TransitCDNPort
	} else if secMode == xray.SecurityModeNone {
		port = xray.DefaultPublicPort
	}
	if port < 1 || port > 65535 {
		return transitProbeTarget{}, false, false
	}

	sni := resolveHopProbeSNI(nextNode, xCfg, secMode)
	if sni == "" {
		return transitProbeTarget{}, false, false
	}

	target := transitProbeTarget{
		Port: port,
		SNI:  sni,
		ALPN: append([]string(nil), xCfg.TransitALPN...),
	}
	if !populateHopProbeEndpoint(&target, nextNode, xCfg, secMode, family) {
		return transitProbeTarget{}, false, false
	}
	return target, true, true
}

func resolveHopProbeSNI(nextNode store.Node, xCfg core.XrayCoreConfig, secMode string) string {
	if secMode == xray.SecurityModeTLS || secMode == xray.SecurityModeNone {
		cdnHost := strings.TrimSpace(xCfg.TransitCDNHost)
		cdnDomain := ""
		if cdnHost != "" && !xray.IsPublicEndpointIP(cdnHost) {
			cdnDomain = strings.ToLower(cdnHost)
		}
		return firstNonEmpty(
			strings.ToLower(strings.TrimSpace(xCfg.TransitSNI)),
			strings.ToLower(strings.TrimSpace(nextNode.PublicDomain)),
			cdnDomain,
		)
	}
	return firstNonEmpty(strings.TrimSpace(nextNode.RealitySNI), strings.TrimSpace(xCfg.RealitySNI))
}

func populateHopProbeEndpoint(target *transitProbeTarget, nextNode store.Node, xCfg core.XrayCoreConfig, secMode, family string) bool {
	if family != xray.TransitFamilyIPv4 && family != xray.TransitFamilyIPv6 {
		return false
	}
	cdnHost := strings.TrimSpace(xCfg.TransitCDNHost)
	if cdnHost != "" {
		if addr, err := netip.ParseAddr(cdnHost); err == nil {
			addr = addr.Unmap()
			if (family == xray.TransitFamilyIPv4 && !addr.Is4()) || (family == xray.TransitFamilyIPv6 && !addr.Is6()) {
				return false
			}
			target.IP = addr.String()
			return true
		}
		target.Host = cdnHost
		target.TargetFamily = family
		return true
	}
	if secMode == xray.SecurityModeNone {
		domain := strings.TrimSpace(nextNode.PublicDomain)
		if domain == "" {
			return false
		}
		target.Host = domain
		target.TargetFamily = family
		return true
	}
	ip := strings.TrimSpace(nextNode.PublicIPv4)
	if family == xray.TransitFamilyIPv6 {
		ip = strings.TrimSpace(nextNode.PublicIPv6)
	}
	if ip == "" {
		return false
	}
	target.IP = ip
	return true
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

func (s *ClusterSyncer) runTransitTargetProbes(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) bool {
	return s.runTransitTargetProbesDetailed(ctx, prober, targets).ok
}

func (s *ClusterSyncer) runTransitTargetProbesDetailed(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) transitEvalResult {
	if ctx.Err() != nil {
		return transitEvalResult{}
	}
	timeoutSec, rpcTimeout := s.transitProbeBudget(ctx)
	if rpcTimeout <= 0 {
		return transitEvalResult{}
	}
	probeCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	if len(targets) == 1 {
		ok, degraded, detail := s.probeTransitTargetWithFallback(probeCtx, prober, targets[0], timeoutSec, rpcTimeout)
		if !ok || ctx.Err() != nil {
			return transitEvalResult{}
		}
		return transitEvalResult{ok: true, degraded: degraded, detail: sanitizeSyncText(detail)}
	}

	failed, degradedDetails := s.runBoundedTransitProbes(probeCtx, cancel, prober, targets, timeoutSec, rpcTimeout)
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

func (s *ClusterSyncer) runBoundedTransitProbes(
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
			ok, degraded, detail := s.probeTransitTargetWithFallback(probeCtx, prober, t, timeoutSec, rpcTimeout)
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

func (s *ClusterSyncer) probeTransitTargetWithFallback(
	probeCtx context.Context,
	prober TransitProbeClient,
	t transitProbeTarget,
	timeoutSec int,
	rpcTimeout time.Duration,
) (ok bool, degraded bool, detail string) {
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
	return s.evaluateTransitFallbacks(probeCtx, prober, t, primary, fallbacks)
}

func (s *ClusterSyncer) evaluateTransitFallbacks(
	probeCtx context.Context,
	prober TransitProbeClient,
	primaryTarget transitProbeTarget,
	primary singleTransitOutcome,
	fallbacks []transitProbeTarget,
) (ok bool, degraded bool, detail string) {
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
		fbTimeoutSec, _ := s.transitProbeBudget(probeCtx)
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
func (s *ClusterSyncer) transitProbeBudget(ctx context.Context) (timeoutSec int, rpcTimeout time.Duration) {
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

type certExpiryReporter interface {
	MinExpiryDays(now time.Time) *float64
}

func resolveCertExpiryDays(health *proto.HealthResponse, factory AgentClientFactory, now time.Time) *float64 {
	var minDays *float64
	consider := func(v *float64) {
		if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
			return
		}
		val := *v
		if minDays == nil || val < *minDays {
			minDays = &val
		}
	}
	if health != nil {
		consider(health.CertExpiryDays)
	}
	if reporter, ok := factory.(certExpiryReporter); ok && reporter != nil {
		consider(reporter.MinExpiryDays(now))
	}
	return minDays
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
	return ResolveNodeProbeTargetsWithRegistry(core.DefaultRegistry(), node, chains, allNodes)
}

// ResolveNodeProbeTargetsWithRegistry behaves like ResolveNodeProbeTargets using reg.
func ResolveNodeProbeTargetsWithRegistry(reg *core.Registry, node store.Node, chains []store.Chain, allNodes []store.Node) []NodeProbeTarget {
	if reg == nil {
		reg = core.DefaultRegistry()
	}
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
		port, sni, ok := resolveChainNodeProbeTarget(node, coreType, ownInbounds, c, nodeByID)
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
	if !c.Enabled || strings.EqualFold(strings.TrimSpace(c.EgressMode), xray.ChainModeBlackhole) {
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
			if snis := chainTerminatingDownstreamSNIs(c, node.ID, nodeByID); len(snis) > 0 {
				sni = snis[0]
			}
		}
		return port, sni, true
	}
	if len(ownInbounds) > 0 {
		desc, found := core.FindClientInbound(ownInbounds, c.ClientInboundTag)
		if found {
			if desc.SecurityMode == xray.SecurityModeNone || desc.Network == core.InboundNetworkUDP {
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
	if !c.Enabled || strings.EqualFold(strings.TrimSpace(c.EgressMode), xray.ChainModeBlackhole) {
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
	return evaluateIPHealthyWithStoreAndRegistry(ctx, st, core.DefaultRegistry(), node)
}

func (s *ClusterSyncer) evaluateIPHealthy(ctx context.Context, node *store.Node) bool {
	if s == nil || s.store == nil {
		return true
	}
	return evaluateIPHealthyWithStoreAndRegistry(ctx, s.store, s.effectiveRegistry(), node)
}

func evaluateIPHealthyWithStore(ctx context.Context, st ipHealthStore, node *store.Node) bool {
	return evaluateIPHealthyWithStoreAndRegistry(ctx, st, core.DefaultRegistry(), node)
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
	if chains, err := st.ListChainsUsingNode(ctx, node.ID, true); err == nil {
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

// canonicalWireConfig normalizes raw Xray JSON to the exact compact wire encoding
// emitted by encoding/json for json.RawMessage so the SHA-256 ExpectedHash computed
// by waygated always matches the bytes decoded and hashed by waygate-agent.
func canonicalWireConfig(raw []byte) ([]byte, string, error) {
	wire, err := json.Marshal(json.RawMessage(raw))
	if err != nil {
		return nil, "", fmt.Errorf("encode wire config JSON: %w", err)
	}
	return wire, xray.ConfigHash(wire), nil
}

func sortNodesDeterministic(nodes []store.Node) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Name != nodes[j].Name {
			return nodes[i].Name < nodes[j].Name
		}
		return nodes[i].ID < nodes[j].ID
	})
}
