package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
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

	// ErrNoEnabledExitNode indicates no enabled exit node is available for probing.
	ErrNoEnabledExitNode = errors.New("sync: no enabled exit node available")

	// ErrProtectedInbound indicates an invariant violation attempting to live-sync a protected inbound.
	ErrProtectedInbound = errors.New("sync: protected inbound cannot be modified via live user sync")

	// ErrConfigApplyFailed indicates an agent rejected or rolled back an Xray configuration push.
	ErrConfigApplyFailed = errors.New("sync: agent rejected xray config")

	// ErrRestartFailed indicates an agent failed to restart Xray cleanly.
	ErrRestartFailed = errors.New("sync: agent failed to restart xray")
)

var (
	_ upstream.ClusterReconciler = (*ClusterSyncer)(nil)
	_ upstream.ExitProber        = (*ClusterSyncer)(nil)
	_ metrics.SnapshotFetcher    = (*ClusterSyncer)(nil)
	_ metrics.TrafficHandler     = (*ClusterSyncer)(nil)
)

const (
	defaultDNSResolveTimeout = 3 * time.Second
	maxDNSResolveTimeout     = 10 * time.Second
	transitProbeRPCHeadroom  = 2 * time.Second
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

// SyncerConfig configures ClusterSyncer.
type SyncerConfig struct {
	Store             *store.Store
	Box               *crypto.Box
	ClientFactory     AgentClientFactory
	DefaultProbeURL   string
	AgentTimeout      time.Duration
	Clock             func() time.Time
	APIPort           int
	XHTTPPath         string
	XHTTPMode         string
	XPaddingBytes     string
	Fingerprint       string
	DefaultRelayLabel string
	DefaultExitLabel  string
	// DefaultLabelsFunc optionally provides live-updated default relay and exit labels
	// when a node's own HostLabelBase is empty.
	DefaultLabelsFunc func() (relayLabel, exitLabel string)
	// ResolveIPs is an optional DNS resolver hook used for fail-closed SSRF/loop
	// validation of active upstream hostnames and external REALITY destinations.
	// Left nil by default so offline unit tests never perform network I/O.
	ResolveIPs func(ctx context.Context, host string) ([]netip.Addr, error)
}

// ClusterSyncer bridges SQLite persistence, encryption, Xray config generation,
// upstream probing, metrics collection, traffic/quota enforcement, and mTLS agent RPCs.
type ClusterSyncer struct {
	store             *store.Store
	box               *crypto.Box
	clientFactory     AgentClientFactory
	defaultProbeURL   string
	agentTimeout      time.Duration
	now               func() time.Time
	apiPort           int
	xhttpPath         string
	xhttpMode         string
	xPaddingBytes     string
	fingerprint       string
	defaultRelayLabel string
	defaultExitLabel  string
	defaultLabelsFunc func() (relayLabel, exitLabel string)
	resolveIPs        func(ctx context.Context, host string) ([]netip.Addr, error)

	beforeStatusReloadHook func(userID int64) // test-only hook for deterministic TOCTOU tests

	syncMu  sync.Mutex
	quotaMu sync.Mutex

	nodeStateMu  sync.Mutex
	appliedNodes map[int64]nodeAppliedConfig
}

type nodeAppliedConfig struct {
	agentAddr            string
	fullHash             string
	structuralHash       string
	directSlotRoutingSig string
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
	timeout := cfg.AgentTimeout
	if timeout <= 0 {
		timeout = proto.DefaultClientTimeout
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &ClusterSyncer{
		store:             cfg.Store,
		box:               cfg.Box,
		clientFactory:     cfg.ClientFactory,
		defaultProbeURL:   strings.TrimSpace(cfg.DefaultProbeURL),
		agentTimeout:      timeout,
		now:               clock,
		apiPort:           cfg.APIPort,
		xhttpPath:         cfg.XHTTPPath,
		xhttpMode:         cfg.XHTTPMode,
		xPaddingBytes:     cfg.XPaddingBytes,
		fingerprint:       cfg.Fingerprint,
		defaultRelayLabel: cfg.DefaultRelayLabel,
		defaultExitLabel:  cfg.DefaultExitLabel,
		defaultLabelsFunc: cfg.DefaultLabelsFunc,
		resolveIPs:        cfg.ResolveIPs,
		appliedNodes:      make(map[int64]nodeAppliedConfig),
	}, nil
}

// Close releases any idle connections held by the underlying client factory.
func (s *ClusterSyncer) Close() {
	if s == nil || s.clientFactory == nil {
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

func (s *ClusterSyncer) recordAppliedConfig(nodeID int64, agentAddr, fullHash, structuralHash, directSlotRoutingSig string) {
	if s == nil || nodeID <= 0 || fullHash == "" || structuralHash == "" {
		return
	}
	s.nodeStateMu.Lock()
	if s.appliedNodes == nil {
		s.appliedNodes = make(map[int64]nodeAppliedConfig)
	}
	s.appliedNodes[nodeID] = nodeAppliedConfig{
		agentAddr:            strings.TrimSpace(agentAddr),
		fullHash:             strings.ToLower(strings.TrimSpace(fullHash)),
		structuralHash:       strings.ToLower(strings.TrimSpace(structuralHash)),
		directSlotRoutingSig: directSlotRoutingSig,
	}
	s.nodeStateMu.Unlock()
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
		}
	}
	s.nodeStateMu.Unlock()
}

func (s *ClusterSyncer) isUserOnlyDrift(nodeID int64, agentAddr, reportedHash, desiredStructuralHash string) bool {
	if nodeID <= 0 || reportedHash == "" || desiredStructuralHash == "" {
		return false
	}
	prev, ok := s.getAppliedConfig(nodeID)
	if !ok {
		return false
	}
	return prev.agentAddr == strings.TrimSpace(agentAddr) &&
		strings.EqualFold(prev.fullHash, reportedHash) &&
		strings.EqualFold(prev.structuralHash, desiredStructuralHash)
}

type renderedNodeConfig struct {
	node                 store.Node
	raw                  []byte
	hash                 string
	structuralHash       string
	directSlotRoutingSig string
}

// computeDirectSlotRoutingSig returns a deterministic signature of exit per-user
// direct routing rules for active allow_direct users assigned to slot >= 1,
// matching BuildExitConfig's routing.rules semantics. It returns "" when no active
// direct users are assigned to slot >= 1.
func computeDirectSlotRoutingSig(state xray.ClusterState) string {
	slotByNum := make(map[int]xray.EgressSlot, len(state.Slots))
	for _, sl := range state.Slots {
		slotByNum[sl.Slot] = sl
	}

	type ruleEntry struct {
		slot     int
		target   string
		username string
	}
	var entries []ruleEntry
	for _, u := range state.Users {
		if u.Status != xray.UserStatusActive || !u.AllowDirect || u.AssignedSlot < 1 {
			continue
		}
		target := "block"
		if sl, ok := slotByNum[u.AssignedSlot]; ok && (sl.Mode == xray.SlotModeDirect || sl.Mode == xray.SlotModeUpstream) {
			target = fmt.Sprintf("egress-%d", u.AssignedSlot)
		}
		entries = append(entries, ruleEntry{
			slot:     u.AssignedSlot,
			target:   target,
			username: u.Username,
		})
	}
	if len(entries) == 0 {
		return ""
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].slot != entries[j].slot {
			return entries[i].slot < entries[j].slot
		}
		if entries[i].username != entries[j].username {
			return entries[i].username < entries[j].username
		}
		return entries[i].target < entries[j].target
	})

	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%d:%s:%d:%s;", e.slot, e.target, len(e.username), e.username)
	}
	return b.String()
}

func directSlotRoutingSigForNode(state xray.ClusterState, role string) string {
	if role != xray.RoleExit {
		return ""
	}
	return computeDirectSlotRoutingSig(state)
}

// renderNodeConfig builds both the full canonical Xray config and its structural hash.
// The structural hash strips ONLY live-synced client lists from non-transit client
// inbounds (slot-*, direct-*) while preserving routing.rules (including per-slot direct
// user routing rules on exit nodes) and static transit-* clients, so changes that cannot
// be applied via live gRPC HandlerService trigger a real Xray restart.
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
	return strings.HasPrefix(lower, "slot-") ||
		strings.HasPrefix(lower, "direct-") ||
		strings.HasPrefix(lower, "client-")
}

func partitionEnabledNodes(nodes []store.Node) (exits, relays []store.Node, err error) {
	for _, n := range nodes {
		if !n.Enabled {
			continue
		}
		switch n.Role {
		case xray.RoleExit:
			exits = append(exits, n)
		case xray.RoleRelay:
			relays = append(relays, n)
		default:
			return nil, nil, fmt.Errorf("sync: node %q has unsupported role %q", n.Name, n.Role)
		}
	}
	sortNodesDeterministic(exits)
	sortNodesDeterministic(relays)
	return exits, relays, nil
}

func renderNodesForRole(state xray.ClusterState, nodes []store.Node, roleLabel, directSlotSig string) ([]renderedNodeConfig, error) {
	rendered := make([]renderedNodeConfig, 0, len(nodes))
	for _, n := range nodes {
		wireRaw, wireHash, structHash, err := renderNodeConfig(state, n.Name)
		if err != nil {
			return nil, fmt.Errorf("sync: build %s config for %q: %w", roleLabel, n.Name, err)
		}
		rendered = append(rendered, renderedNodeConfig{
			node:                 n,
			raw:                  wireRaw,
			hash:                 wireHash,
			structuralHash:       structHash,
			directSlotRoutingSig: directSlotSig,
		})
	}
	return rendered, nil
}

func (s *ClusterSyncer) prepareEnabledClusterConfigs(ctx context.Context) (*loadedCluster, []renderedNodeConfig, []renderedNodeConfig, error) {
	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	exits, relays, err := partitionEnabledNodes(loaded.storeNodes)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(exits) == 0 && len(relays) == 0 {
		return loaded, nil, nil, nil
	}

	// Build and validate every enabled node's Xray JSON BEFORE pushing to any node (fail-closed).
	directSlotSig := computeDirectSlotRoutingSig(loaded.state)
	renderedExits, err := renderNodesForRole(loaded.state, exits, "exit", directSlotSig)
	if err != nil {
		return nil, nil, nil, err
	}
	renderedRelays, err := renderNodesForRole(loaded.state, relays, "relay", "")
	if err != nil {
		return nil, nil, nil, err
	}
	return loaded, renderedExits, renderedRelays, nil
}

func (s *ClusterSyncer) pushConfigBatchLocked(ctx context.Context, items []renderedNodeConfig) error {
	var errs []error
	for _, item := range items {
		if err := s.pushNodeConfigWithOptions(ctx, item.node, item.raw, item.hash, item.structuralHash, item.directSlotRoutingSig, false); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// ReconcileCluster loads enabled nodes, users, egress slots, and active upstreams
// from SQLite, decrypts secrets via crypto.Box, validates and builds all Xray JSON
// configs fail-closed BEFORE pushing to any node, pushes all exit nodes BEFORE any
// relay nodes via PUT /agent/v1/xray/config with SHA-256 ExpectedHash, and persists
// node status fields in SQLite.
func (s *ClusterSyncer) ReconcileCluster(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	_, renderedExits, renderedRelays, err := s.prepareEnabledClusterConfigs(ctx)
	if err != nil {
		return err
	}
	if len(renderedExits) == 0 && len(renderedRelays) == 0 {
		return nil
	}

	// Push ALL exit nodes BEFORE any relay node. Abort before relays if any exit fails.
	if err := s.pushConfigBatchLocked(ctx, renderedExits); err != nil {
		return err
	}
	return s.pushConfigBatchLocked(ctx, renderedRelays)
}

// SyncNode builds and pushes the Xray configuration for a single enabled node
// and persists its updated status fields in SQLite.
func (s *ClusterSyncer) SyncNode(ctx context.Context, nodeID int64) (string, error) {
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
	if !node.Enabled {
		return "", fmt.Errorf("%w: %s", ErrNodeDisabled, node.Name)
	}

	loaded, err := s.loadClusterState(ctx, true, node.ID)
	if err != nil {
		return "", err
	}
	wireRaw, wireHash, structHash, err := renderNodeConfig(loaded.state, node.Name)
	if err != nil {
		return "", fmt.Errorf("sync: build config for node %q: %w", node.Name, err)
	}
	directSlotSig := directSlotRoutingSigForNode(loaded.state, node.Role)
	if err := s.pushNodeConfigWithOptions(ctx, *node, wireRaw, wireHash, structHash, directSlotSig, false); err != nil {
		return "", err
	}
	return wireHash, nil
}

// SyncUsersLive pushes the live active user list per client inbound tag (slot-*, direct-*)
// to all enabled nodes via POST /agent/v1/xray/users/sync without restarting Xray and
// strictly excluding protected transit-v4/transit-v6/api inbounds and egress-* transit accounts.
// When an enabled exit node's per-user direct routing rules (assigned_slot >= 1) changed
// relative to its applied baseline (or baseline is unknown while direct slot >= 1 users exist),
// SyncUsersLive lazily loads decrypted exit state and pushes a full config update with restart
// so direct routing rules never fall open to egress-0.
func (s *ClusterSyncer) SyncUsersLive(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	return s.syncUsersLiveLocked(ctx)
}

func collectSortedEnabledNodes(nodes []store.Node) []store.Node {
	var enabled []store.Node
	for _, n := range nodes {
		if n.Enabled {
			enabled = append(enabled, n)
		}
	}
	// Sync exits before relays in deterministic name order.
	sort.Slice(enabled, func(i, j int) bool {
		if enabled[i].Role != enabled[j].Role {
			return enabled[i].Role == xray.RoleExit
		}
		if enabled[i].Name != enabled[j].Name {
			return enabled[i].Name < enabled[j].Name
		}
		return enabled[i].ID < enabled[j].ID
	})
	return enabled
}

func (s *ClusterSyncer) exitNeedsFullConfigForDirectRouting(node store.Node, desiredDirectSlotSig string) bool {
	if node.Role != xray.RoleExit {
		return false
	}
	prev, ok := s.getAppliedConfig(node.ID)
	hasBaseline := ok && prev.agentAddr == strings.TrimSpace(node.AgentAddr)
	return (!hasBaseline && desiredDirectSlotSig != "") ||
		(hasBaseline && prev.directSlotRoutingSig != desiredDirectSlotSig)
}

func (s *ClusterSyncer) syncExitFullConfigLocked(ctx context.Context, node store.Node) error {
	decrypted, err := s.loadClusterState(ctx, true, node.ID)
	if err != nil {
		return fmt.Errorf("sync: load decrypted exit state for %q: %w", node.Name, err)
	}
	wireRaw, wireHash, structHash, err := renderNodeConfig(decrypted.state, node.Name)
	if err != nil {
		return fmt.Errorf("sync: build exit config for %q: %w", node.Name, err)
	}
	decryptedDirectSig := computeDirectSlotRoutingSig(decrypted.state)
	return s.pushNodeConfigWithOptions(ctx, node, wireRaw, wireHash, structHash, decryptedDirectSig, false)
}

func (s *ClusterSyncer) syncUsersLiveLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	loaded, err := s.loadClusterState(ctx, false, 0)
	if err != nil {
		return err
	}

	enabled := collectSortedEnabledNodes(loaded.storeNodes)
	desiredDirectSlotSig := computeDirectSlotRoutingSig(loaded.state)

	var errs []error
	for _, node := range enabled {
		if s.exitNeedsFullConfigForDirectRouting(node, desiredDirectSlotSig) {
			if perr := s.syncExitFullConfigLocked(ctx, node); perr != nil {
				errs = append(errs, perr)
			}
			continue
		}
		if err := s.pushNodeUsersLiveLocked(ctx, loaded, node, true); err != nil {
			if errors.Is(err, ErrProtectedInbound) {
				return err
			}
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (s *ClusterSyncer) pushNodeUsersLiveLocked(ctx context.Context, loaded *loadedCluster, node store.Node, clearErrorOnSuccess bool) error {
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
		return err
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.SyncUsers(rpcCtx, &req)
	cancel()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return fmt.Errorf("sync: live user sync on node %q: %w", node.Name, err)
	}

	if len(resp.Errors) > 0 {
		joined := sanitizeSyncText(strings.Join(resp.Errors, "; "))
		_ = s.store.UpdateNodeLastError(ctx, node.ID, joined)
		return fmt.Errorf("sync: live user sync partial errors on node %q: %s", node.Name, joined)
	}

	if clearErrorOnSuccess {
		_ = s.store.UpdateNodeLastError(ctx, node.ID, "")
	}
	return nil
}

// ReconcileDrift checks every enabled node's reported config_hash and Xray runtime state
// against the desired cluster state (exits strictly before relays), pushing updated Xray
// configs whenever config hash drift or stopped Xray is detected, and reconciling live
// client users via HandlerService so restarted or drifted nodes never lose active users
// or resurrect revoked accounts.
func (s *ClusterSyncer) ReconcileDrift(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	loaded, renderedExits, renderedRelays, err := s.prepareEnabledClusterConfigs(ctx)
	if err != nil {
		return err
	}
	if len(renderedExits) == 0 && len(renderedRelays) == 0 {
		return nil
	}

	// Reconcile ALL exit nodes strictly BEFORE any relay node.
	if err := s.reconcileDriftBatchLocked(ctx, loaded, renderedExits); err != nil {
		return err
	}
	return s.reconcileDriftBatchLocked(ctx, loaded, renderedRelays)
}

func (s *ClusterSyncer) reconcileDriftBatchLocked(ctx context.Context, loaded *loadedCluster, items []renderedNodeConfig) error {
	var errs []error
	for _, item := range items {
		if err := s.reconcileNodeDriftLocked(ctx, loaded, item); err != nil {
			if errors.Is(err, ErrProtectedInbound) {
				return err
			}
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *ClusterSyncer) reconcileNodeDriftLocked(ctx context.Context, loaded *loadedCluster, item renderedNodeConfig) error {
	client, err := s.clientFactory.ClientForNode(item.node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return err
	}

	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, item.node, err)
		return fmt.Errorf("sync: drift health check node %q: %w", item.node.Name, err)
	}

	now := s.now().UTC()
	ver := firstNonEmpty(health.XrayVersion, item.node.LastXrayVersion)
	reportedHash := firstNonEmpty(health.ConfigHash, item.node.LastConfigHash)
	_ = s.store.UpdateNodeRuntimeStatus(ctx, item.node.ID, now, ver, reportedHash)

	healthHash := strings.TrimSpace(health.ConfigHash)
	hashDrifted := !strings.EqualFold(healthHash, item.hash)
	xrayDown := !health.XrayRunning

	if !xrayDown && !hashDrifted {
		// Disk config matches desired config and Xray is running: seed/refresh tracked
		// structural baseline (e.g. after waygated cold boot) and reconcile live users only.
		s.recordAppliedConfig(item.node.ID, item.node.AgentAddr, item.hash, item.structuralHash, item.directSlotRoutingSig)
		return s.pushNodeUsersLiveLocked(ctx, loaded, item.node, true)
	}

	// When Xray is running and structural configuration is unchanged (only live-synced
	// client lists drifted since the last known disk hash), reconcile live users via gRPC
	// and persist the updated config.json on disk with NoRestart: true so user CRUD and
	// quota transitions never trigger disruptive Xray restarts.
	if !xrayDown && hashDrifted && s.isUserOnlyDrift(item.node.ID, item.node.AgentAddr, healthHash, item.structuralHash) {
		if err := s.pushNodeUsersLiveLocked(ctx, loaded, item.node, false); err != nil {
			return err
		}
		return s.pushNodeConfigWithOptions(ctx, item.node, item.raw, item.hash, item.structuralHash, item.directSlotRoutingSig, true)
	}

	// Xray is stopped, structural config changed, or disk baseline is unknown: push full config with restart.
	if err := s.pushNodeConfigWithOptions(ctx, item.node, item.raw, item.hash, item.structuralHash, item.directSlotRoutingSig, false); err != nil {
		return err
	}
	// pushNodeConfigWithOptions already persisted exact last_error ("" or apply warning).
	return s.pushNodeUsersLiveLocked(ctx, loaded, item.node, false)
}

// RestartNode triggers POST /agent/v1/xray/restart on the specified node serialized under
// syncMu, persists updated runtime status in SQLite, and immediately re-syncs live users
// on enabled nodes so restarted Xray never drops active users or resurrects revoked users.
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
	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", err
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.RestartXray(rpcCtx)
	cancel()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, *node, err)
		return "", fmt.Errorf("sync: restart node %q: %w", node.Name, err)
	}

	now := s.now().UTC()
	ver := firstNonEmpty(resp.XrayVersion, node.LastXrayVersion)
	if !resp.Restarted {
		msg := sanitizeSyncText(resp.Error)
		if msg == "" {
			msg = "xray restart reported failure"
		}
		_ = s.store.UpdateNodeRuntimeStatus(ctx, node.ID, now, ver, node.LastConfigHash)
		_ = s.store.UpdateNodeLastError(ctx, node.ID, msg)
		return ver, fmt.Errorf("%w: node %q: %s", ErrRestartFailed, node.Name, msg)
	}

	if err := s.store.UpdateNodeRuntimeStatus(ctx, node.ID, now, ver, node.LastConfigHash); err != nil {
		return ver, fmt.Errorf("sync: update node %q runtime status after restart: %w", node.Name, err)
	}
	if err := s.store.UpdateNodeLastError(ctx, node.ID, ""); err != nil {
		return ver, fmt.Errorf("sync: clear node %q error after restart: %w", node.Name, err)
	}

	if node.Enabled {
		loaded, lerr := s.loadClusterState(ctx, false, 0)
		if lerr != nil {
			return ver, fmt.Errorf("sync: load cluster state after restart on node %q: %w", node.Name, lerr)
		}
		if serr := s.pushNodeUsersLiveLocked(ctx, loaded, *node, true); serr != nil {
			return ver, fmt.Errorf("sync: resync live users after restart on node %q: %w", node.Name, serr)
		}
	}
	return ver, nil
}

// ProbeUpstreamOnExit selects the primary enabled exit node (deterministic by name ASC)
// and executes POST /agent/v1/probe/upstream with outboundJSON.
func (s *ClusterSyncer) ProbeUpstreamOnExit(
	ctx context.Context,
	outboundJSON json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (proto.ProbeUpstreamResponse, error) {
	if err := ctx.Err(); err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}
	trimmedOutbound := bytes.TrimSpace(outboundJSON)
	if len(trimmedOutbound) == 0 || !json.Valid(trimmedOutbound) {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("%w: valid outbound_json is required", ErrInvalidConfig)
	}

	exits, err := s.store.ListNodes(ctx, store.NodeFilter{Role: xray.RoleExit, EnabledOnly: true})
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("sync: list enabled exit nodes: %w", err)
	}
	if len(exits) == 0 {
		return proto.ProbeUpstreamResponse{}, ErrNoEnabledExitNode
	}
	exitNode := exits[0]

	client, err := s.clientFactory.ClientForNode(exitNode)
	if err != nil {
		return proto.ProbeUpstreamResponse{}, err
	}

	effectiveURL := strings.TrimSpace(probeURL)
	if effectiveURL == "" {
		effectiveURL = s.defaultProbeURL
	}

	timeoutSec := 0
	if timeout > 0 {
		sec := int(timeout / time.Second)
		if sec < 1 {
			sec = 1
		}
		if sec > proto.MaxProbeTimeoutSec {
			sec = proto.MaxProbeTimeoutSec
		}
		timeoutSec = sec
	}

	rpcTimeout := s.agentTimeout
	if timeout > 0 && timeout+2*time.Second > rpcTimeout {
		rpcTimeout = timeout + 2*time.Second
	}
	rpcCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	resp, err := client.ProbeUpstream(rpcCtx, &proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(trimmedOutbound),
		ProbeURL:     effectiveURL,
		TimeoutSec:   timeoutSec,
	})
	if err != nil {
		return proto.ProbeUpstreamResponse{}, fmt.Errorf("sync: probe upstream on exit %q: %w", exitNode.Name, err)
	}
	return *resp, nil
}

// ProbeOutbound adapts ProbeUpstreamOnExit to satisfy upstream.ExitProber.
func (s *ClusterSyncer) ProbeOutbound(
	ctx context.Context,
	outboundJSON json.RawMessage,
	probeURL string,
	timeout time.Duration,
) (upstream.ProbeResult, error) {
	resp, err := s.ProbeUpstreamOnExit(ctx, outboundJSON, probeURL, timeout)
	if err != nil {
		return upstream.ProbeResult{}, err
	}
	return upstream.ProbeResult{
		OK:       resp.OK,
		RTTMs:    resp.RTTMs,
		EgressIP: resp.EgressIP,
		Error:    resp.Error,
		ProbedAt: s.now().UTC(),
	}, nil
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
			ID:      n.ID,
			Name:    n.Name,
			Role:    n.Role,
			Enabled: n.Enabled,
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

	health, mresp, err := s.fetchAgentHealthAndMetrics(ctx, node, client)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	now := s.now().UTC()
	ts := mresp.Timestamp
	if ts <= 0 {
		ts = now.Unix()
	}

	// Best-effort refresh of node runtime metadata without touching last_error or admin config columns.
	ver := firstNonEmpty(health.XrayVersion, node.LastXrayVersion)
	hash := firstNonEmpty(health.ConfigHash, node.LastConfigHash)
	_ = s.store.UpdateNodeRuntimeStatus(ctx, node.ID, now, ver, hash)

	traffic, activeUsers := extractUserTrafficDeltas(mresp.UserTraffic)

	transitOK := evaluateTransitOK(node.Role, health)
	if node.Role == xray.RoleRelay && transitOK {
		if prober, ok := client.(TransitProbeClient); ok {
			transitOK = s.probeRelayTransit(ctx, node, prober)
		}
	}

	return metrics.NodeSnapshot{
		NodeID:         node.ID,
		NodeName:       node.Name,
		Timestamp:      ts,
		Reachable:      true,
		XrayUp:         health.XrayRunning,
		TransitOK:      transitOK,
		IPHealthy:      s.evaluateIPHealthy(ctx, node),
		ActiveUsers:    activeUsers,
		CPUPct:         mresp.System.CPUPct,
		MemUsedBytes:   mresp.System.MemUsedBytes,
		MemTotalBytes:  mresp.System.MemTotalBytes,
		NetRxBps:       mresp.System.NetRxBps,
		NetTxBps:       mresp.System.NetTxBps,
		DiskUsedPct:    mresp.System.DiskUsedPct,
		Load1:          mresp.System.Load1,
		CertExpiryDays: resolveCertExpiryDays(health, s.clientFactory, now),
		UserTraffic:    traffic,
	}, nil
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

	metricsCtx, cancelMetrics := s.withAgentTimeout(ctx)
	mresp, err := client.Metrics(metricsCtx)
	cancelMetrics()
	if err != nil {
		return nil, nil, fmt.Errorf("sync: fetch metrics node %q: %w", node.Name, err)
	}
	return health, mresp, nil
}

func extractUserTrafficDeltas(entries []proto.UserTrafficDelta) ([]metrics.TrafficDelta, int) {
	traffic := make([]metrics.TrafficDelta, 0, len(entries))
	activeUsers := 0
	for _, ut := range entries {
		if strings.TrimSpace(ut.Email) == "" || isProtectedTransitUser(ut.Email) {
			continue
		}
		up := max(ut.UplinkBytes, 0)
		down := max(ut.DownlinkBytes, 0)
		if up > 0 || down > 0 {
			activeUsers++
		}
		traffic = append(traffic, metrics.TrafficDelta{
			Username:      ut.Email,
			UploadBytes:   up,
			DownloadBytes: down,
		})
	}
	return traffic, activeUsers
}

func (s *ClusterSyncer) pushNodeConfigWithOptions(ctx context.Context, node store.Node, rawCfg []byte, cfgHash, structuralHash, directSlotRoutingSig string, noRestart bool) error {
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return err
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.ApplyConfig(rpcCtx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(rawCfg),
		ExpectedHash: cfgHash,
		NoRestart:    noRestart,
	})
	cancel()
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return fmt.Errorf("sync: push config to node %q: %w", node.Name, err)
	}

	now := s.now().UTC()
	ver := firstNonEmpty(resp.XrayVersion, node.LastXrayVersion)
	appliedHash := firstNonEmpty(resp.ConfigHash, node.LastConfigHash)

	if !resp.Applied {
		if prev, ok := s.getAppliedConfig(node.ID); ok && !strings.EqualFold(prev.fullHash, strings.TrimSpace(resp.ConfigHash)) {
			s.clearAppliedConfig(node.ID)
		}
		msg := sanitizeSyncText(resp.Error)
		if msg == "" {
			msg = "agent rejected xray config"
		}
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, appliedHash, msg)
		return fmt.Errorf("%w: node %q (rolled_back=%t): %s", ErrConfigApplyFailed, node.Name, resp.RolledBack, msg)
	}
	if !strings.EqualFold(resp.ConfigHash, cfgHash) {
		s.clearAppliedConfig(node.ID)
		msg := "agent applied config hash mismatch"
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, appliedHash, msg)
		return fmt.Errorf("%w: node %q: %s", ErrConfigApplyFailed, node.Name, msg)
	}

	s.recordAppliedConfig(node.ID, node.AgentAddr, cfgHash, structuralHash, directSlotRoutingSig)

	warnErr := sanitizeSyncText(resp.Error)
	if err := s.store.UpdateNodeStatus(ctx, node.ID, now, ver, cfgHash, warnErr); err != nil {
		return fmt.Errorf("sync: persist status for node %q: %w", node.Name, err)
	}
	return nil
}

// recordNodeTransportError records last_error on a node without fabricating a fresh
// last_seen_at timestamp or overwriting concurrent administrative config columns.
func (s *ClusterSyncer) recordNodeTransportError(ctx context.Context, node store.Node, err error) error {
	return s.store.UpdateNodeLastError(ctx, node.ID, sanitizeSyncError(err))
}

func (s *ClusterSyncer) withAgentTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.agentTimeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, s.agentTimeout)
}

func evaluateTransitOK(role string, health *proto.HealthResponse) bool {
	if health == nil || !health.XrayRunning {
		return false
	}
	switch role {
	case xray.RoleExit:
		return slices.Contains(health.ActiveInbounds, "transit-v4") || slices.Contains(health.ActiveInbounds, "transit-v6")
	case xray.RoleRelay:
		for _, tag := range health.ActiveInbounds {
			if strings.HasPrefix(tag, "slot-") {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func (s *ClusterSyncer) resolveRelayTargetExit(ctx context.Context, relay *store.Node) (*store.Node, bool) {
	if relay.TargetExitNodeID != nil && *relay.TargetExitNodeID < 0 {
		return nil, false
	}
	exits, err := s.store.ListNodes(ctx, store.NodeFilter{Role: xray.RoleExit, EnabledOnly: true})
	if err != nil || len(exits) == 0 {
		return nil, false
	}
	sortNodesDeterministic(exits)

	if relay.TargetExitNodeID == nil || *relay.TargetExitNodeID == 0 {
		return &exits[0], true
	}
	for i := range exits {
		if exits[i].ID == *relay.TargetExitNodeID {
			return &exits[i], true
		}
	}
	return nil, false
}

func (s *ClusterSyncer) probeRelayTransit(ctx context.Context, relay *store.Node, prober TransitProbeClient) bool {
	if relay == nil || prober == nil || ctx.Err() != nil {
		return false
	}
	exitNode, ok := s.resolveRelayTargetExit(ctx, relay)
	if !ok {
		return false
	}

	transitPort := exitNode.TransitPort
	if transitPort == 0 {
		transitPort = xray.DefaultTransitPort
	}
	sni := strings.TrimSpace(exitNode.RealitySNI)
	if transitPort < 1 || transitPort > 65535 || sni == "" {
		return false
	}

	targetIPs := selectTransitProbeTargets(relay, exitNode)
	if len(targetIPs) == 0 {
		return false
	}

	timeoutSec, rpcTimeout := s.transitProbeBudget(ctx)
	if rpcTimeout <= 0 {
		return false
	}

	probeCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	return runTransitProbes(probeCtx, cancel, prober, targetIPs, transitPort, sni, timeoutSec) && ctx.Err() == nil
}

func runTransitProbes(
	probeCtx context.Context,
	cancel context.CancelFunc,
	prober TransitProbeClient,
	targetIPs []string,
	transitPort int,
	sni string,
	timeoutSec int,
) bool {
	if len(targetIPs) == 1 {
		resp, err := prober.ProbeTransit(probeCtx, proto.ProbeTransitRequest{
			TargetIP:   targetIPs[0],
			Port:       transitPort,
			SNI:        sni,
			TimeoutSec: timeoutSec,
		})
		return err == nil && resp != nil && resp.OK
	}

	var (
		wg     sync.WaitGroup
		failed atomic.Bool
	)
	for _, targetIP := range targetIPs {
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			resp, err := prober.ProbeTransit(probeCtx, proto.ProbeTransitRequest{
				TargetIP:   ip,
				Port:       transitPort,
				SNI:        sni,
				TimeoutSec: timeoutSec,
			})
			if err != nil || resp == nil || !resp.OK {
				failed.Store(true)
				cancel()
			}
		}(targetIP)
	}
	wg.Wait()
	return !failed.Load()
}

func parseOptionalFamilyIP(raw string, wantV4 bool) (addr netip.Addr, present bool, valid bool) {
	if strings.TrimSpace(raw) == "" {
		return netip.Addr{}, false, true
	}
	ip, ok := parseCanonicalIP(raw)
	if !ok || (wantV4 && !ip.Is4()) || (!wantV4 && !ip.Is6()) {
		return netip.Addr{}, false, false
	}
	return ip, true, true
}

func selectTransitProbeTargets(relay, exitNode *store.Node) []string {
	if relay == nil || exitNode == nil {
		return nil
	}
	_, relayHasV4, ok1 := parseOptionalFamilyIP(relay.PublicIPv4, true)
	_, relayHasV6, ok2 := parseOptionalFamilyIP(relay.PublicIPv6, false)
	exitV4, exitHasV4, ok3 := parseOptionalFamilyIP(exitNode.PublicIPv4, true)
	exitV6, exitHasV6, ok4 := parseOptionalFamilyIP(exitNode.PublicIPv6, false)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil
	}

	var targets []string
	addTarget := func(primary netip.Addr, hasPrimary bool, fallback netip.Addr, hasFallback bool) {
		var chosen string
		switch {
		case hasPrimary:
			chosen = primary.String()
		case hasFallback:
			chosen = fallback.String()
		default:
			return
		}
		if !slices.Contains(targets, chosen) {
			targets = append(targets, chosen)
		}
	}
	if relayHasV4 {
		addTarget(exitV4, exitHasV4, exitV6, exitHasV6)
	}
	if relayHasV6 {
		addTarget(exitV6, exitHasV6, exitV4, exitHasV4)
	}
	return targets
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

func (s *ClusterSyncer) evaluateIPHealthy(ctx context.Context, node *store.Node) bool {
	if node == nil {
		return true
	}
	activeV4, hasV4 := parseCanonicalIP(node.PublicIPv4)
	activeV6, hasV6 := parseCanonicalIP(node.PublicIPv6)
	if !hasV4 && !hasV6 {
		return true
	}
	checks, err := s.store.GetLatestIPChecks(ctx, node.ID)
	if err != nil || len(checks) == 0 {
		return true
	}
	for _, c := range checks {
		if !ipCheckMatchesActiveNodeIP(c, activeV4, hasV4, activeV6, hasV6) {
			continue
		}
		if !c.OK {
			return false
		}
	}
	return true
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

func ipCheckMatchesActiveNodeIP(c store.IPCheck, activeV4 netip.Addr, hasV4 bool, activeV6 netip.Addr, hasV6 bool) bool {
	checkIP, ok := parseCanonicalIP(c.IP)
	if !ok {
		return false
	}
	fam := strings.ToLower(strings.TrimSpace(c.Family))
	switch fam {
	case "ipv4":
		return hasV4 && checkIP == activeV4
	case "ipv6":
		return hasV6 && checkIP == activeV6
	case "":
		return (hasV4 && checkIP == activeV4) || (hasV6 && checkIP == activeV6)
	default:
		return false
	}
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
