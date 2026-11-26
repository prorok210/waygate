package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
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

	syncMu  sync.Mutex
	quotaMu sync.Mutex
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

type renderedNodeConfig struct {
	node store.Node
	raw  []byte
	hash string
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

	loaded, err := s.loadClusterState(ctx, true, 0)
	if err != nil {
		return err
	}

	var exits []store.Node
	var relays []store.Node
	for _, n := range loaded.storeNodes {
		if !n.Enabled {
			continue
		}
		switch n.Role {
		case xray.RoleExit:
			exits = append(exits, n)
		case xray.RoleRelay:
			relays = append(relays, n)
		default:
			return fmt.Errorf("sync: node %q has unsupported role %q", n.Name, n.Role)
		}
	}
	sortNodesDeterministic(exits)
	sortNodesDeterministic(relays)

	if len(exits) == 0 && len(relays) == 0 {
		return nil
	}

	// Build and validate every enabled node's Xray JSON BEFORE pushing to any node (fail-closed).
	renderedExits := make([]renderedNodeConfig, 0, len(exits))
	for _, n := range exits {
		raw, _, err := xray.GenerateNodeConfig(loaded.state, n.Name)
		if err != nil {
			return fmt.Errorf("sync: build exit config for %q: %w", n.Name, err)
		}
		wireRaw, wireHash, err := canonicalWireConfig(raw)
		if err != nil {
			return fmt.Errorf("sync: canonicalize exit config for %q: %w", n.Name, err)
		}
		renderedExits = append(renderedExits, renderedNodeConfig{node: n, raw: wireRaw, hash: wireHash})
	}
	renderedRelays := make([]renderedNodeConfig, 0, len(relays))
	for _, n := range relays {
		raw, _, err := xray.GenerateNodeConfig(loaded.state, n.Name)
		if err != nil {
			return fmt.Errorf("sync: build relay config for %q: %w", n.Name, err)
		}
		wireRaw, wireHash, err := canonicalWireConfig(raw)
		if err != nil {
			return fmt.Errorf("sync: canonicalize relay config for %q: %w", n.Name, err)
		}
		renderedRelays = append(renderedRelays, renderedNodeConfig{node: n, raw: wireRaw, hash: wireHash})
	}

	// Push ALL exit nodes BEFORE any relay node. Abort before relays if any exit fails.
	var exitErrs []error
	for _, item := range renderedExits {
		if err := s.pushNodeConfig(ctx, item.node, item.raw, item.hash); err != nil {
			exitErrs = append(exitErrs, err)
		}
	}
	if len(exitErrs) > 0 {
		return errors.Join(exitErrs...)
	}

	var relayErrs []error
	for _, item := range renderedRelays {
		if err := s.pushNodeConfig(ctx, item.node, item.raw, item.hash); err != nil {
			relayErrs = append(relayErrs, err)
		}
	}
	return errors.Join(relayErrs...)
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
	raw, _, err := xray.GenerateNodeConfig(loaded.state, node.Name)
	if err != nil {
		return "", fmt.Errorf("sync: build config for node %q: %w", node.Name, err)
	}
	wireRaw, wireHash, err := canonicalWireConfig(raw)
	if err != nil {
		return "", fmt.Errorf("sync: canonicalize config for node %q: %w", node.Name, err)
	}
	if err := s.pushNodeConfig(ctx, *node, wireRaw, wireHash); err != nil {
		return "", err
	}
	return wireHash, nil
}

// SyncUsersLive pushes the live active user list per client inbound tag (slot-*, direct-*)
// to all enabled nodes via POST /agent/v1/xray/users/sync without restarting Xray and
// strictly excluding protected transit-v4/transit-v6/api inbounds and egress-* transit accounts.
func (s *ClusterSyncer) SyncUsersLive(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	loaded, err := s.loadClusterState(ctx, false, 0)
	if err != nil {
		return err
	}

	var enabled []store.Node
	for _, n := range loaded.storeNodes {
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

	var errs []error
	for _, node := range enabled {
		inboundLists, err := xray.BuildInboundUsers(loaded.state, node.Name)
		if err != nil {
			errs = append(errs, fmt.Errorf("sync: build live users for node %q: %w", node.Name, err))
			continue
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
			continue
		}

		client, err := s.clientFactory.ClientForNode(node)
		if err != nil {
			_ = s.recordNodeTransportError(ctx, node, err)
			errs = append(errs, err)
			continue
		}

		rpcCtx, cancel := s.withAgentTimeout(ctx)
		resp, err := client.SyncUsers(rpcCtx, &req)
		cancel()
		if err != nil {
			_ = s.recordNodeTransportError(ctx, node, err)
			errs = append(errs, fmt.Errorf("sync: live user sync on node %q: %w", node.Name, err))
			continue
		}

		now := s.now().UTC()
		if len(resp.Errors) > 0 {
			joined := sanitizeSyncText(strings.Join(resp.Errors, "; "))
			_ = s.store.UpdateNodeStatus(ctx, node.ID, now, node.LastXrayVersion, node.LastConfigHash, joined)
			errs = append(errs, fmt.Errorf("sync: live user sync partial errors on node %q: %s", node.Name, joined))
			continue
		}
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, node.LastXrayVersion, node.LastConfigHash, node.LastError)
	}

	return errors.Join(errs...)
}

// RestartNode triggers POST /agent/v1/xray/restart on the specified node and persists
// the updated status and Xray version in SQLite.
func (s *ClusterSyncer) RestartNode(ctx context.Context, nodeID int64) (string, error) {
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
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, node.LastConfigHash, msg)
		return ver, fmt.Errorf("%w: node %q: %s", ErrRestartFailed, node.Name, msg)
	}

	if err := s.store.UpdateNodeStatus(ctx, node.ID, now, ver, node.LastConfigHash, ""); err != nil {
		return ver, fmt.Errorf("sync: update node %q status after restart: %w", node.Name, err)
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

	var (
		node *store.Node
		err  error
	)
	if target.ID > 0 {
		node, err = s.store.GetNodeByID(ctx, target.ID)
	} else if strings.TrimSpace(target.Name) != "" {
		node, err = s.store.GetNodeByName(ctx, target.Name)
	} else {
		return metrics.NodeSnapshot{}, fmt.Errorf("%w: target node ID or name is required", ErrInvalidConfig)
	}
	if err != nil {
		return metrics.NodeSnapshot{}, fmt.Errorf("sync: load node for snapshot: %w", err)
	}

	client, err := s.clientFactory.ClientForNode(*node)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		return metrics.NodeSnapshot{}, fmt.Errorf("sync: health check node %q: %w", node.Name, err)
	}

	metricsCtx, cancelMetrics := s.withAgentTimeout(ctx)
	mresp, err := client.Metrics(metricsCtx)
	cancelMetrics()
	if err != nil {
		return metrics.NodeSnapshot{}, fmt.Errorf("sync: fetch metrics node %q: %w", node.Name, err)
	}

	now := s.now().UTC()
	ts := mresp.Timestamp
	if ts <= 0 {
		ts = now.Unix()
	}

	// Best-effort refresh of node runtime metadata without clobbering config sync last_error.
	ver := firstNonEmpty(health.XrayVersion, node.LastXrayVersion)
	hash := firstNonEmpty(health.ConfigHash, node.LastConfigHash)
	_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, hash, node.LastError)

	traffic := make([]metrics.TrafficDelta, 0, len(mresp.UserTraffic))
	activeUsers := 0
	for _, ut := range mresp.UserTraffic {
		if strings.TrimSpace(ut.Email) == "" || isProtectedTransitUser(ut.Email) {
			continue
		}
		up := ut.UplinkBytes
		if up < 0 {
			up = 0
		}
		down := ut.DownlinkBytes
		if down < 0 {
			down = 0
		}
		if up > 0 || down > 0 {
			activeUsers++
		}
		traffic = append(traffic, metrics.TrafficDelta{
			Username:      ut.Email,
			UploadBytes:   up,
			DownloadBytes: down,
		})
	}

	transitOK := evaluateTransitOK(node.Role, health)
	ipHealthy := s.evaluateIPHealthy(ctx, node)

	return metrics.NodeSnapshot{
		NodeID:        node.ID,
		NodeName:      node.Name,
		Timestamp:     ts,
		Reachable:     true,
		XrayUp:        health.XrayRunning,
		TransitOK:     transitOK,
		IPHealthy:     ipHealthy,
		ActiveUsers:   activeUsers,
		CPUPct:        mresp.System.CPUPct,
		MemUsedBytes:  mresp.System.MemUsedBytes,
		MemTotalBytes: mresp.System.MemTotalBytes,
		NetRxBps:      mresp.System.NetRxBps,
		NetTxBps:      mresp.System.NetTxBps,
		DiskUsedPct:   mresp.System.DiskUsedPct,
		Load1:         mresp.System.Load1,
		UserTraffic:   traffic,
	}, nil
}

func (s *ClusterSyncer) pushNodeConfig(ctx context.Context, node store.Node, rawCfg []byte, cfgHash string) error {
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = s.recordNodeTransportError(ctx, node, err)
		return err
	}

	rpcCtx, cancel := s.withAgentTimeout(ctx)
	resp, err := client.ApplyConfig(rpcCtx, &proto.ApplyConfigRequest{
		ConfigJSON:   json.RawMessage(rawCfg),
		ExpectedHash: cfgHash,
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
		msg := sanitizeSyncText(resp.Error)
		if msg == "" {
			msg = "agent rejected xray config"
		}
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, appliedHash, msg)
		return fmt.Errorf("%w: node %q (rolled_back=%t): %s", ErrConfigApplyFailed, node.Name, resp.RolledBack, msg)
	}
	if !strings.EqualFold(resp.ConfigHash, cfgHash) {
		msg := "agent applied config hash mismatch"
		_ = s.store.UpdateNodeStatus(ctx, node.ID, now, ver, appliedHash, msg)
		return fmt.Errorf("%w: node %q: %s", ErrConfigApplyFailed, node.Name, msg)
	}

	warnErr := sanitizeSyncText(resp.Error)
	if err := s.store.UpdateNodeStatus(ctx, node.ID, now, ver, cfgHash, warnErr); err != nil {
		return fmt.Errorf("sync: persist status for node %q: %w", node.Name, err)
	}
	return nil
}

// recordNodeTransportError records last_error on a node without fabricating a fresh
// last_seen_at timestamp when the agent was unreachable.
func (s *ClusterSyncer) recordNodeTransportError(ctx context.Context, node store.Node, err error) error {
	fresh, gerr := s.store.GetNodeByID(ctx, node.ID)
	if gerr != nil {
		return gerr
	}
	fresh.LastError = sanitizeSyncError(err)
	return s.store.UpdateNode(ctx, fresh)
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
