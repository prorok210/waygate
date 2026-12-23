package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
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

	// ErrDNSCacheMiss indicates strict in-transaction validation encountered a non-IP
	// hostname that was absent or expired in the syncer DNS cache; callers must refresh
	// DNS outside WithTopologyTx and retry once.
	ErrDNSCacheMiss = errors.New("sync: DNS cache miss during in-tx validation")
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
func NewBoundedDNSResolver(timeout time.Duration) topology.IPResolver {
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
	// OnTopologyChanged is an optional hook invoked when runtime discovery mutates
	// subscription-visible topology fields (such as auto-filling a node's public IPv4/IPv6).
	OnTopologyChanged func()
	// OnPendingChanged is an optional hook invoked when non-live cores (e.g. sing-box)
	// or multi-chain Xray nodes accumulate pending changes requiring apply/reload.
	OnPendingChanged func()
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
	onTopologyChangedMu    sync.RWMutex
	onTopologyChanged      func()
	onPendingChangedMu     sync.RWMutex
	onPendingChanged       func()
	tunnelPeerIP           func(nodeID int64) string
	logger                 *slog.Logger
	tlsCertMgr             *NodeTLSCertManager
	onTokenDeactivatedMu   sync.RWMutex
	onTokenDeactivated     func(token string)

	singboxReloadMu       sync.Mutex
	singboxReloadClosed   bool
	singboxAutoReload     bool
	singboxReloadDebounce time.Duration
	singboxReloadTimers   map[int64]*time.Timer
	singboxReloadCtx      context.Context
	singboxReloadCancel   context.CancelFunc
	singboxReloadWG       sync.WaitGroup

	transitCacheMu sync.RWMutex
	transitCache   map[int64]transitEvalResult

	beforeStatusReloadHook   func(userID int64) // test-only hook for deterministic TOCTOU tests
	beforePendingComputeHook func()             // test-only hook for deterministic singleflight tests
	coreDownload             coreDownloadHooks  // test-only hooks for proxy_via_cp download tests

	nodeLocksMu         sync.Mutex
	nodeLocks           map[int64]*nodeLockEntry
	compileCount        atomic.Int64
	renderCount         atomic.Int64
	pendingRev          atomic.Uint64
	pendingComputeCount atomic.Int64
	pendingCacheMu      sync.RWMutex
	pendingCache        *pendingCacheEntry
	pendingFlight       singleflight.Group
	quotaMu             sync.Mutex

	nodeStateMu          sync.Mutex
	appliedNodes         map[int64]nodeAppliedConfig
	pendingAppliedNodes  map[int64]nodeAppliedConfig
	completedInstallJobs map[int64]string
	agentTLSCertsDirs    map[int64]string

	releaseCacheMu sync.Mutex
	releaseCache   map[string]cachedCoreReleases

	payloadProbeMu    sync.Mutex
	payloadProbeCache map[payloadProbeCacheKey]payloadProbeCacheEntry
	payloadProbeSem   chan struct{}

	dnsCache *dnsResolveCache

	reconciler    *Reconciler
	telemetry     *TelemetryFetcher
	quotas        *QuotaEngine
	nodeConfig    *NodeConfigService
	coreInstaller *CoreInstaller
	prober        *Prober
}

type nodeAppliedConfig struct {
	agentAddr       string
	fullHash        string
	structuralHash  string
	chainRoutingSig string
	nodeStructSig   string
	usersHash       string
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
	reg := effectiveCoreRegistry(cfg.Registry)
	timeout := cfg.AgentTimeout
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	singboxCtx, singboxCancel := context.WithCancel(context.Background())
	cs := &ClusterSyncer{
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
		onTopologyChanged:      cfg.OnTopologyChanged,
		onPendingChanged:       cfg.OnPendingChanged,
		tunnelPeerIP:           cfg.TunnelPeerIP,
		logger:                 cfg.Logger,
		appliedNodes:           make(map[int64]nodeAppliedConfig),
		pendingAppliedNodes:    make(map[int64]nodeAppliedConfig),
		completedInstallJobs:   make(map[int64]string),
		agentTLSCertsDirs:      make(map[int64]string),
		releaseCache:           make(map[string]cachedCoreReleases),
		payloadProbeCache:      make(map[payloadProbeCacheKey]payloadProbeCacheEntry),
		payloadProbeSem:        make(chan struct{}, maxConcurrentBackgroundPayloadProbes),
		dnsCache:               newDNSResolveCache(cfg.ResolveIPs, clock),
		singboxReloadTimers:    make(map[int64]*time.Timer),
		singboxReloadCtx:       singboxCtx,
		singboxReloadCancel:    singboxCancel,
		transitCache:           make(map[int64]transitEvalResult),
	}
	cs.reconciler = &Reconciler{syncer: cs}
	cs.telemetry = &TelemetryFetcher{syncer: cs}
	cs.quotas = &QuotaEngine{syncer: cs}
	cs.nodeConfig = &NodeConfigService{syncer: cs}
	cs.coreInstaller = &CoreInstaller{syncer: cs}
	cs.prober = &Prober{syncer: cs}
	return cs, nil
}

// SetOnTopologyChanged registers a callback invoked when runtime discovery updates
// subscription-visible topology fields (such as host-native auto-filled node IPs).
func (s *ClusterSyncer) SetOnTopologyChanged(fn func()) {
	if s == nil {
		return
	}
	s.onTopologyChangedMu.Lock()
	s.onTopologyChanged = fn
	s.onTopologyChangedMu.Unlock()
}

func (s *ClusterSyncer) notifyTopologyChanged() {
	if s == nil {
		return
	}
	s.InvalidatePendingCache()
	s.onTopologyChangedMu.RLock()
	fn := s.onTopologyChanged
	s.onTopologyChangedMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SetOnPendingChanged registers a callback invoked when pending config changes arise
// on non-live cores (e.g. sing-box) or multi-chain Xray nodes after user/quota transitions.
func (s *ClusterSyncer) SetOnPendingChanged(fn func()) {
	if s == nil {
		return
	}
	s.onPendingChangedMu.Lock()
	s.onPendingChanged = fn
	s.onPendingChangedMu.Unlock()
}

func (s *ClusterSyncer) notifyPendingChanged() {
	if s == nil {
		return
	}
	s.InvalidatePendingCache()
	s.onPendingChangedMu.RLock()
	fn := s.onPendingChanged
	s.onPendingChangedMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SetSingboxAutoReloadPolicy enables or disables policy-driven debounced reloads on
// sing-box nodes after quota/expiry user revocations when no structural drift is present.
// Disabling cancels any already-armed reload timers immediately.
func (s *ClusterSyncer) SetSingboxAutoReloadPolicy(enabled bool, debounce time.Duration) {
	if s == nil {
		return
	}
	if debounce <= 0 {
		debounce = 5 * time.Second
	}
	s.singboxReloadMu.Lock()
	s.singboxAutoReload = enabled
	s.singboxReloadDebounce = debounce
	if !enabled {
		for id, timer := range s.singboxReloadTimers {
			timer.Stop()
			delete(s.singboxReloadTimers, id)
		}
	}
	s.singboxReloadMu.Unlock()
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
	s.InvalidatePendingCache()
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

// Close releases any idle connections held by the underlying client factory
// and stops background DNS cache refresh workers and pending reload timers.
func (s *ClusterSyncer) Close() {
	if s == nil {
		return
	}
	s.singboxReloadMu.Lock()
	s.singboxReloadClosed = true
	if s.singboxReloadCancel != nil {
		s.singboxReloadCancel()
	}
	for id, timer := range s.singboxReloadTimers {
		timer.Stop()
		delete(s.singboxReloadTimers, id)
	}
	s.singboxReloadMu.Unlock()
	s.singboxReloadWG.Wait()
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
		delete(s.pendingAppliedNodes, nodeID)
		delete(s.agentTLSCertsDirs, nodeID)
		s.nodeStateMu.Unlock()
		s.transitCacheMu.Lock()
		delete(s.transitCache, nodeID)
		s.transitCacheMu.Unlock()
		s.singboxReloadMu.Lock()
		if timer, ok := s.singboxReloadTimers[nodeID]; ok {
			timer.Stop()
			delete(s.singboxReloadTimers, nodeID)
		}
		s.singboxReloadMu.Unlock()
		if s.clientFactory != nil {
			if evictor, ok := s.clientFactory.(interface{ EvictNode(int64) }); ok {
				evictor.EvictNode(nodeID)
			}
		}
	}
	if strings.TrimSpace(addr) != "" {
		s.EvictNodeClient(addr)
	}
	s.InvalidatePendingCache()
}

func (s *ClusterSyncer) recordAppliedConfigWithChains(nodeID int64, agentAddr, fullHash, structuralHash, chainRoutingSig, nodeStructSig string) {
	s.recordAppliedConfig(nodeID, nodeAppliedConfig{
		agentAddr:       agentAddr,
		fullHash:        fullHash,
		structuralHash:  structuralHash,
		chainRoutingSig: chainRoutingSig,
		nodeStructSig:   nodeStructSig,
	})
}

func (s *ClusterSyncer) recordAppliedConfig(nodeID int64, cfg nodeAppliedConfig) {
	if s == nil || nodeID <= 0 || cfg.fullHash == "" || cfg.structuralHash == "" {
		return
	}
	cfg.agentAddr = strings.TrimSpace(cfg.agentAddr)
	cfg.fullHash = strings.ToLower(strings.TrimSpace(cfg.fullHash))
	cfg.structuralHash = strings.ToLower(strings.TrimSpace(cfg.structuralHash))
	s.nodeStateMu.Lock()
	if s.appliedNodes == nil {
		s.appliedNodes = make(map[int64]nodeAppliedConfig)
	}
	s.appliedNodes[nodeID] = cfg
	delete(s.pendingAppliedNodes, nodeID)
	s.nodeStateMu.Unlock()
	s.InvalidatePendingCache()
}

func (s *ClusterSyncer) stashPendingAppliedConfig(nodeID int64, cfg nodeAppliedConfig) {
	if s == nil || nodeID <= 0 || cfg.agentAddr == "" {
		return
	}
	s.nodeStateMu.Lock()
	if s.pendingAppliedNodes == nil {
		s.pendingAppliedNodes = make(map[int64]nodeAppliedConfig)
	}
	s.pendingAppliedNodes[nodeID] = cfg
	s.nodeStateMu.Unlock()
	s.InvalidatePendingCache()
}

func (s *ClusterSyncer) getPendingAppliedConfig(nodeID int64) (nodeAppliedConfig, bool) {
	if s == nil || nodeID <= 0 {
		return nodeAppliedConfig{}, false
	}
	s.nodeStateMu.Lock()
	defer s.nodeStateMu.Unlock()
	st, ok := s.pendingAppliedNodes[nodeID]
	return st, ok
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
	s.InvalidatePendingCache()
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
	for id, st := range s.pendingAppliedNodes {
		if st.agentAddr == trimmed {
			delete(s.pendingAppliedNodes, id)
		}
	}
	s.nodeStateMu.Unlock()
	s.InvalidatePendingCache()
}

const (
	topoMatchChanged topoMatchKind = iota
	topoMatchWireBaseline
	topoMatchWirePersisted
	topoMatchUserOnlyDrift
)

func effectiveCoreRegistry(reg *core.Registry) *core.Registry {
	if reg != nil {
		return reg
	}
	return driver.DefaultRegistry()
}

func (s *ClusterSyncer) effectiveRegistry() *core.Registry {
	if s == nil {
		return effectiveCoreRegistry(nil)
	}
	return effectiveCoreRegistry(s.registry)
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

func (s *ClusterSyncer) getReconciler() *Reconciler {
	if s != nil && s.reconciler != nil {
		return s.reconciler
	}
	return &Reconciler{syncer: s}
}

func (s *ClusterSyncer) getTelemetry() *TelemetryFetcher {
	if s != nil && s.telemetry != nil {
		return s.telemetry
	}
	return &TelemetryFetcher{syncer: s}
}

func (s *ClusterSyncer) getQuotas() *QuotaEngine {
	if s != nil && s.quotas != nil {
		return s.quotas
	}
	return &QuotaEngine{syncer: s}
}

func (s *ClusterSyncer) getNodeConfig() *NodeConfigService {
	if s != nil && s.nodeConfig != nil {
		return s.nodeConfig
	}
	return &NodeConfigService{syncer: s}
}

func (s *ClusterSyncer) getCoreInstaller() *CoreInstaller {
	if s != nil && s.coreInstaller != nil {
		return s.coreInstaller
	}
	return &CoreInstaller{syncer: s}
}

func (s *ClusterSyncer) getProber() *Prober {
	if s != nil && s.prober != nil {
		return s.prober
	}
	return &Prober{syncer: s}
}

func (s *ClusterSyncer) scheduleSingboxQuotaReload(nodeID int64) {
	s.getReconciler().scheduleSingboxQuotaReload(nodeID)
}

func (s *ClusterSyncer) ReconcileCluster(ctx context.Context) error {
	return s.getReconciler().ReconcileCluster(ctx)
}

func (s *ClusterSyncer) SyncNode(ctx context.Context, nodeID int64) (string, error) {
	return s.getReconciler().SyncNode(ctx, nodeID)
}

func (s *ClusterSyncer) SyncUsersLive(ctx context.Context) error {
	return s.getReconciler().SyncUsersLive(ctx)
}

func (s *ClusterSyncer) syncSingleNodeUsersOrDriftLocked(
	ctx context.Context,
	snap *store.ClusterSnapshot,
	loaded *loadedCluster,
	node store.Node,
	revokedEmails []string,
) error {
	return s.getReconciler().syncSingleNodeUsersOrDriftLocked(ctx, snap, loaded, node, revokedEmails)
}

func (s *ClusterSyncer) ReconcileDrift(ctx context.Context) error {
	return s.getReconciler().ReconcileDrift(ctx)
}

func (s *ClusterSyncer) reconcileNodeDriftLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) error {
	return s.getReconciler().reconcileNodeDriftLocked(ctx, loaded, item)
}

func (s *ClusterSyncer) RestartNode(ctx context.Context, nodeID int64) (string, error) {
	return s.getReconciler().RestartNode(ctx, nodeID)
}

func (s *ClusterSyncer) restartCoreWithFallback(
	ctx context.Context,
	client AgentClient,
	node store.Node,
	spec core.CoreSpec,
) (ver string, restarted bool, errMsg string, err error) {
	return s.getReconciler().restartCoreWithFallback(ctx, client, node, spec)
}

func (s *ClusterSyncer) pushItemWithOptions(ctx context.Context, item renderedNodeConfig, noRestart bool) (string, string, error) {
	return s.getReconciler().pushItemWithOptions(ctx, item, noRestart)
}

func (s *ClusterSyncer) EnsureClusterTLSCerts(ctx context.Context) error {
	return s.getReconciler().EnsureClusterTLSCerts(ctx)
}

func (s *ClusterSyncer) EnsureNodeTLSCertsDetached(ctx context.Context, node store.Node) error {
	return s.getReconciler().EnsureNodeTLSCertsDetached(ctx, node)
}

func (s *ClusterSyncer) GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error) {
	return s.getTelemetry().GetNodeHostInfo(ctx, nodeID)
}

func (s *ClusterSyncer) ListNodes(ctx context.Context) ([]metrics.NodeTarget, error) {
	return s.getTelemetry().ListNodes(ctx)
}

func (s *ClusterSyncer) FetchSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	return s.getTelemetry().FetchSnapshot(ctx, target)
}

func (s *ClusterSyncer) FetchNodeSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	return s.getTelemetry().FetchNodeSnapshot(ctx, target)
}

func (s *ClusterSyncer) ProbeUpstreamOnNode(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	return s.getProber().ProbeUpstreamOnNode(ctx, nodeID, outboundJSON, probeURL, timeout)
}

func (s *ClusterSyncer) ProbeUpstreamOnNodeWithDialers(
	ctx context.Context,
	nodeID int64,
	outboundJSON json.RawMessage,
	dialerChainJSON []json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	return s.getProber().ProbeUpstreamOnNodeWithDialers(ctx, nodeID, outboundJSON, dialerChainJSON, probeURL, timeout)
}

func (s *ClusterSyncer) ProbeTransitEdge(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
) (*proto.ProbeTransitResponse, error) {
	return s.getProber().ProbeTransitEdge(ctx, fromNode, targetIP, port, sni)
}

func (s *ClusterSyncer) ProbeTransitEdgeWithDialers(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return s.getProber().ProbeTransitEdgeWithDialers(ctx, fromNode, targetIP, port, sni, dialers)
}

func (s *ClusterSyncer) ProbeTransitEdgeWithMode(
	ctx context.Context,
	fromNode store.Node,
	targetIP string,
	port int,
	sni string,
	mode string,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return s.getProber().ProbeTransitEdgeWithMode(ctx, fromNode, targetIP, port, sni, mode, dialers)
}

func (s *ClusterSyncer) ProbeTransitEdgeWithRequest(
	ctx context.Context,
	fromNode store.Node,
	req proto.ProbeTransitRequest,
	dialers []json.RawMessage,
) (*proto.ProbeTransitResponse, error) {
	return s.getProber().ProbeTransitEdgeWithRequest(ctx, fromNode, req, dialers)
}

func (s *ClusterSyncer) RunTransitProbeCycle(ctx context.Context) error {
	return s.getProber().RunTransitProbeCycle(ctx)
}

func (s *ClusterSyncer) runTransitTargetProbes(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) bool {
	return s.getProber().runTransitTargetProbes(ctx, prober, targets)
}

func (s *ClusterSyncer) runTransitTargetProbesDetailed(ctx context.Context, prober TransitProbeClient, targets []transitProbeTarget) transitEvalResult {
	return s.getProber().runTransitTargetProbesDetailed(ctx, prober, targets)
}

func (s *ClusterSyncer) transitProbeBudget(ctx context.Context) (timeoutSec int, rpcTimeout time.Duration) {
	return s.getProber().transitProbeBudget(ctx)
}

func (s *ClusterSyncer) evaluateIPHealthy(ctx context.Context, node *store.Node) bool {
	return s.getProber().evaluateIPHealthy(ctx, node)
}

func (s *ClusterSyncer) effectiveCoreDefaults() CoreDefaults {
	return s.getNodeConfig().effectiveCoreDefaults()
}

func (s *ClusterSyncer) resolveNodeDriver(node store.Node) (core.CoreDriver, core.CoreSpec, error) {
	return s.getNodeConfig().resolveNodeDriver(node)
}

func (s *ClusterSyncer) renderClusterNodeConfig(loaded *loadedCluster, node store.Node) (renderedNodeConfig, error) {
	return s.getNodeConfig().renderClusterNodeConfig(loaded, node)
}

func (s *ClusterSyncer) effectiveHAProxyMirrorPort() int {
	return s.getNodeConfig().effectiveHAProxyMirrorPort()
}

func (s *ClusterSyncer) renderGraphNodes(loaded *loadedCluster, nodes []store.Node) ([]renderedNodeConfig, error) {
	return s.getNodeConfig().renderGraphNodes(loaded, nodes)
}

func (s *ClusterSyncer) classifyTopoNodeMatch(item renderedNodeConfig) (topoMatchKind, string) {
	return s.getNodeConfig().classifyTopoNodeMatch(item)
}

func (s *ClusterSyncer) ApplyTrafficDeltas(ctx context.Context, arg1 int64, ts int64, deltas []metrics.TrafficDelta) error {
	return s.getQuotas().ApplyTrafficDeltas(ctx, arg1, ts, deltas)
}

func (s *ClusterSyncer) SetOnTokenDeactivated(fn func(token string)) {
	s.getQuotas().SetOnTokenDeactivated(fn)
}

func (s *ClusterSyncer) ApplyNodeTraffic(ctx context.Context, ts int64, nodes []metrics.NodeTrafficSnapshot) error {
	return s.getQuotas().ApplyNodeTraffic(ctx, ts, nodes)
}

func (s *ClusterSyncer) ApplyTrafficAndQuotas(ctx context.Context, deltas []metrics.TrafficDelta, now time.Time) error {
	return s.getQuotas().ApplyTrafficAndQuotas(ctx, deltas, now)
}

func (s *ClusterSyncer) InstallNodeCore(ctx context.Context, nodeID int64, req CoreInstallRequest) (*CoreInstallResult, error) {
	return s.getCoreInstaller().InstallNodeCore(ctx, nodeID, req)
}

func (s *ClusterSyncer) GetNodeCoreInstallStatus(ctx context.Context, nodeID int64) (*proto.InstallCoreStatusResponse, error) {
	return s.getCoreInstaller().GetNodeCoreInstallStatus(ctx, nodeID)
}

func (s *ClusterSyncer) safeCPDownloadDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return s.getCoreInstaller().safeCPDownloadDialContext(ctx, network, addr)
}

func (s *ClusterSyncer) GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*NodeConfigSnapshot, error) {
	return s.getNodeConfig().GetNodeConfig(ctx, nodeID, revealSecrets)
}

func (s *ClusterSyncer) PreviewNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigPreview, error) {
	return s.getNodeConfig().PreviewNodeConfig(ctx, nodeID, candidate)
}

func (s *ClusterSyncer) ValidateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigValidation, error) {
	return s.getNodeConfig().ValidateNodeConfig(ctx, nodeID, candidate)
}

func (s *ClusterSyncer) UpdateNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigApplyResult, error) {
	return s.getNodeConfig().UpdateNodeConfig(ctx, nodeID, candidate)
}

func (s *ClusterSyncer) PersistNodeConfig(ctx context.Context, nodeID int64, candidate NodeConfigCandidate) (*NodeConfigApplyResult, *store.Node, bool, error) {
	return s.getNodeConfig().PersistNodeConfig(ctx, nodeID, candidate)
}

func (s *ClusterSyncer) ApplyPersistedNodeConfig(ctx context.Context, saved *store.Node, result *NodeConfigApplyResult, syncEmptyCerts bool) {
	s.getNodeConfig().ApplyPersistedNodeConfig(ctx, saved, result, syncEmptyCerts)
}

func (s *ClusterSyncer) ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*NodeConfigApplyResult, error) {
	return s.getNodeConfig().ResetNodeConfig(ctx, nodeID, apply)
}

func (s *ClusterSyncer) buildDryRunWireConfig(prep *preparedCandidate) (string, error) {
	return s.getNodeConfig().buildDryRunWireConfig(prep)
}

func (s *ClusterSyncer) ValidateNodeCandidateAgainstChains(ctx context.Context, candidate store.Node) error {
	return s.getNodeConfig().ValidateNodeCandidateAgainstChains(ctx, candidate)
}

func (s *ClusterSyncer) prepareAndRenderCandidate(
	ctx context.Context,
	base store.Node,
	cand *NodeConfigCandidate,
	validateChainGraph bool,
) (*preparedCandidate, error) {
	return s.getNodeConfig().prepareAndRenderCandidate(ctx, base, cand, validateChainGraph)
}
