package sync

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// TelemetryFetcher collects node health, metrics, traffic deltas, host info, and runtime IP/core metadata.
type TelemetryFetcher struct {
	syncer *ClusterSyncer
}

func willAutoFillPublicIP(node store.Node, status store.NodeRuntimeStatus) bool {
	if !status.HasDetectedIPs {
		return false
	}
	hostAuth := node.DetectedIPSource == store.NodeDetectedIPSourceHostInterface
	isTunnelPeer := status.DetectedIPSource == store.NodeDetectedIPSourceTunnelPeer
	v4Fill := shouldAutoFillIPFamily(node.PublicIPv4, node.DetectedIPv4, status.DetectedIPv4, isTunnelPeer, hostAuth)
	v6Fill := shouldAutoFillIPFamily(node.PublicIPv6, node.DetectedIPv6, status.DetectedIPv6, isTunnelPeer, hostAuth)
	return v4Fill || v6Fill
}

func shouldAutoFillIPFamily(currentPublic, currentDetected, incomingDetected string, isTunnelPeer, hostAuth bool) bool {
	if strings.TrimSpace(currentPublic) != "" || strings.TrimSpace(incomingDetected) == "" {
		return false
	}
	return !isTunnelPeer || !hostAuth || strings.TrimSpace(currentDetected) == ""
}

func (t *TelemetryFetcher) persistNodeRuntimeStatusAndNotifyAutoIP(ctx context.Context, node store.Node, status store.NodeRuntimeStatus) {
	s := t.syncer
	if s == nil || s.store == nil || node.ID <= 0 {
		return
	}
	autoFill := willAutoFillPublicIP(node, status)
	if err := s.store.UpdateNodeAgentRuntimeStatus(ctx, node.ID, status); err == nil && autoFill {
		s.notifyTopologyChanged()
	}
}

func (t *TelemetryFetcher) needsTLSCertsDirPrime(node store.Node) bool {
	s := t.syncer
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

type healthFetchOp string

const (
	healthFetchOpDrift       healthFetchOp = "drift"
	healthFetchOpReconcile   healthFetchOp = "reconcile"
	healthFetchOpRuntimeInfo healthFetchOp = "runtime_info"
)

func (t *TelemetryFetcher) primeNodeRuntimeInfo(ctx context.Context, node store.Node) (store.Node, bool, error) {
	s := t.syncer
	if s == nil || node.ID <= 0 || s.clientFactory == nil {
		return node, false, nil
	}
	needCerts := t.needsTLSCertsDirPrime(node)
	needTags := needsSingboxBuildTagsPrime(node)
	if !needCerts && !needTags {
		return node, false, nil
	}
	_, health, herr := t.fetchNodeHealth(ctx, node, healthFetchOpRuntimeInfo)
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

func (t *TelemetryFetcher) fetchNodeHealth(ctx context.Context, node store.Node, op healthFetchOp) (AgentClient, *proto.HealthResponse, error) {
	s := t.syncer
	staleCand := s.captureStaleHealthErrorCandidate(node)
	recordErr := func(rctx context.Context, rnode store.Node, rerr error) error {
		if op == healthFetchOpDrift {
			return s.recordNodeHealthTransportError(rctx, rnode, rerr)
		}
		return s.recordNodeTransportError(rctx, rnode, fmt.Errorf("sync: %s: %w", op, rerr))
	}
	client, err := s.clientFactory.ClientForNode(node)
	if err != nil {
		_ = recordErr(ctx, node, err)
		return nil, nil, newNodeApplyError(node, ConciseTransportReason(err), err)
	}
	if client == nil {
		nerr := fmt.Errorf("sync: %s client factory returned nil client for node %q", op, node.Name)
		_ = recordErr(ctx, node, nerr)
		return nil, nil, newNodeApplyError(node, SanitizeReconcileText(nerr.Error()), nerr)
	}
	healthCtx, cancelHealth := s.withAgentTimeout(ctx)
	health, err := client.Health(healthCtx)
	cancelHealth()
	if err != nil {
		_ = recordErr(ctx, node, err)
		wrapped := fmt.Errorf("sync: %s health check node %q: %w", op, node.Name, err)
		return nil, nil, newNodeApplyError(node, ConciseTransportReason(err), wrapped)
	}
	s.recordNodeTLSCertsDir(node.ID, health.TLSCertsDir)
	t.maybePersistNodeInstalledCores(ctx, node, health)
	now := s.now().UTC()
	ver := firstNonEmpty(healthCoreVersion(health), node.LastCoreVersion, node.LastXrayVersion)
	s.clearStaleHealthError(ctx, node, staleCand, healthCoreRunning(health, normalizeNodeCoreType(node.CoreType)), &now, ver)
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

func (t *TelemetryFetcher) resolveReportedDetectedIPs(nodeID int64, health *proto.HealthResponse) (ipv4, ipv6, source string, ok bool) {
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
	t.applyTunnelPeerFallback(nodeID, &ipv4, &ipv6, &source)
	return ipv4, ipv6, source, source != ""
}

func (t *TelemetryFetcher) applyTunnelPeerFallback(nodeID int64, ipv4, ipv6, source *string) {
	s := t.syncer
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

func (t *TelemetryFetcher) maybePersistNodeInstalledCores(ctx context.Context, node store.Node, health *proto.HealthResponse) {
	s := t.syncer
	if s == nil || s.store == nil || node.ID <= 0 || health == nil {
		return
	}
	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	coresChanged := hasInstalled && canonicalJSONForHash(installedJSON) != canonicalJSONForHash(node.InstalledCoresJSON)

	detV4, detV6, detSource, hasDetected := t.resolveReportedDetectedIPs(node.ID, health)
	ipChanged := hasDetected && (detV4 != node.DetectedIPv4 || detV6 != node.DetectedIPv6 || detSource != node.DetectedIPSource ||
		(node.PublicIPv4 == "" && detV4 != "") || (node.PublicIPv6 == "" && detV6 != ""))

	if !coresChanged && !ipChanged {
		return
	}
	ver := firstNonEmpty(healthCoreVersion(health), node.LastCoreVersion, node.LastXrayVersion)
	observedHash := firstNonEmpty(health.ConfigHash, node.ObservedConfigHash)
	t.persistNodeRuntimeStatusAndNotifyAutoIP(ctx, node, store.NodeRuntimeStatus{
		LastSeenAt:         s.now().UTC(),
		AgentVersion:       strings.TrimSpace(health.AgentVersion),
		LastXrayVersion:    ver,
		LastCoreVersion:    ver,
		ObservedConfigHash: observedHash,
		InstalledCoresJSON: installedJSON,
		HasInstalledCores:  coresChanged,
		CoreRunning:        healthCoreRunning(health, normalizeNodeCoreType(node.CoreType)),
		DetectedIPv4:       detV4,
		DetectedIPv6:       detV6,
		DetectedIPSource:   detSource,
		HasDetectedIPs:     hasDetected,
	})
}

// GetNodeHostInfo queries GET /agent/v1/hostinfo on the target node's mTLS agent
// without locking syncMu or overwriting node.LastError.
func (t *TelemetryFetcher) GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error) {
	s := t.syncer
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

// ListNodes returns cluster nodes as metrics.NodeTarget entries (satisfies metrics.SnapshotFetcher).
func (t *TelemetryFetcher) ListNodes(ctx context.Context) ([]metrics.NodeTarget, error) {
	s := t.syncer
	var (
		nodes []store.Node
		err   error
	)
	if cycle := collectCycleSnapshotFromContext(ctx); cycle != nil {
		nodes = cycle.nodes
	} else {
		nodes, err = s.store.ListNodes(ctx, store.NodeFilter{})
		if err != nil {
			return nil, fmt.Errorf("sync: list nodes: %w", err)
		}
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
func (t *TelemetryFetcher) FetchSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	return t.FetchNodeSnapshot(ctx, target)
}

// FetchNodeSnapshot queries GET /agent/v1/health and GET /agent/v1/metrics on the
// target node's mTLS agent and returns a normalized metrics.NodeSnapshot including
// per-user traffic deltas (excluding static egress-* transit accounts).
func (t *TelemetryFetcher) FetchNodeSnapshot(ctx context.Context, target metrics.NodeTarget) (metrics.NodeSnapshot, error) {
	s := t.syncer
	if err := ctx.Err(); err != nil {
		return metrics.NodeSnapshot{}, err
	}

	node, err := t.loadSnapshotNode(ctx, target)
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
		_, spec, err = s.getNodeConfig().resolveNodeDriver(*node)
		if err != nil {
			return metrics.NodeSnapshot{}, err
		}
	}

	staleCand := s.captureStaleHealthErrorCandidate(*node)
	health, mresp, err := t.fetchAgentHealthAndMetrics(ctx, node, client)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	now := s.now().UTC()
	ts := mresp.Timestamp
	if ts <= 0 {
		ts = now.Unix()
	}

	return t.buildAndPersistNodeSnapshot(ctx, node, client, coreType, spec, health, mresp, staleCand, now, ts)
}

func snapshotCoreRuntimeMeta(
	coreType string,
	spec core.CoreSpec,
	node *store.Node,
	health *proto.HealthResponse,
) (coreUnconfigured, coreRunning bool, ver, observedHash string) {
	if coreType == core.CoreTypeNone {
		return true, false, "", ""
	}
	return false,
		healthCoreRunning(health, spec.Type),
		firstNonEmpty(healthCoreVersion(health), node.LastCoreVersion, node.LastXrayVersion),
		firstNonEmpty(health.ConfigHash, node.ObservedConfigHash)
}

func (t *TelemetryFetcher) buildAndPersistNodeSnapshot(
	ctx context.Context,
	node *store.Node,
	client AgentClient,
	coreType string,
	spec core.CoreSpec,
	health *proto.HealthResponse,
	mresp *proto.MetricsResponse,
	staleCand staleHealthError,
	now time.Time,
	ts int64,
) (metrics.NodeSnapshot, error) {
	s := t.syncer
	coreUnconfigured, coreRunning, ver, observedHash := snapshotCoreRuntimeMeta(coreType, spec, node, health)
	installedJSON, hasInstalled := encodeInstalledCoresJSON(health.InstalledCores)
	agentVersion := strings.TrimSpace(health.AgentVersion)
	statsMode, hasStatsMode := normalizeReportedTrafficStatsMode(coreUnconfigured, health, mresp)
	detV4, detV6, detSource, hasDetected := t.resolveReportedDetectedIPs(node.ID, health)
	t.persistNodeRuntimeStatusAndNotifyAutoIP(ctx, *node, store.NodeRuntimeStatus{
		LastSeenAt:          now,
		AgentVersion:        agentVersion,
		LastXrayVersion:     ver,
		LastCoreVersion:     ver,
		ObservedConfigHash:  observedHash,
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
	s.clearStaleHealthError(ctx, *node, staleCand, coreRunning, &now, ver)

	traffic, activeUsers, trafficSnap, onlineIPs, err := t.collectSnapshotTrafficAndOnlineIPs(
		ctx, node.ID, coreUnconfigured, coreRunning, spec, health, mresp, now, ts,
	)
	if err != nil {
		return metrics.NodeSnapshot{}, err
	}

	transitEval, err := s.getProber().resolveSnapshotTransitEval(ctx, node, health, client, coreUnconfigured)
	if err != nil {
		return metrics.NodeSnapshot{}, err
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
		IPHealthy:        s.getProber().evaluateIPHealthy(ctx, node),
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
// When called within a PrepareCycle context, it reads from the preloaded mirror map
// without issuing per-node PostgreSQL queries.
func PopulateMirrorSnapshotMetrics(ctx context.Context, st *store.Store, now time.Time, snap *metrics.NodeSnapshot) {
	if snap == nil || snap.NodeID <= 0 {
		return
	}
	var (
		mirrors []store.SubscriptionMirror
		err     error
	)
	if cycle := collectCycleSnapshotFromContext(ctx); cycle != nil && cycle.hasMirrors {
		mirrors = cycle.mirrorsByNodeID[snap.NodeID]
	} else {
		if st == nil {
			return
		}
		mirrors, err = st.ListMirrors(ctx, store.MirrorFilter{NodeID: &snap.NodeID})
		if err != nil {
			return
		}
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

func (t *TelemetryFetcher) loadSnapshotNode(ctx context.Context, target metrics.NodeTarget) (*store.Node, error) {
	s := t.syncer
	if cycle := collectCycleSnapshotFromContext(ctx); cycle != nil {
		if node, ok := cycle.findNode(target); ok {
			return node, nil
		}
	}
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

func (t *TelemetryFetcher) fetchAgentHealthAndMetrics(ctx context.Context, node *store.Node, client AgentClient) (*proto.HealthResponse, *proto.MetricsResponse, error) {
	s := t.syncer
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

func (t *TelemetryFetcher) collectSnapshotTrafficAndOnlineIPs(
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
		traffic, activeUsers, trafficSnap, err = t.extractNodeTrafficSnapshot(ctx, nodeID, coreRunning, mresp, now)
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

func (t *TelemetryFetcher) extractNodeTrafficSnapshot(
	ctx context.Context,
	nodeID int64,
	coreRunning bool,
	mresp *proto.MetricsResponse,
	now time.Time,
) ([]metrics.TrafficDelta, int, *metrics.NodeTrafficSnapshot, error) {
	if strings.EqualFold(strings.TrimSpace(mresp.TrafficAccountingMode), proto.TrafficAccountingModeCumulative) {
		return t.extractCumulativeTrafficSnapshot(ctx, nodeID, mresp, now)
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

func (t *TelemetryFetcher) extractCumulativeTrafficSnapshot(
	ctx context.Context,
	nodeID int64,
	mresp *proto.MetricsResponse,
	now time.Time,
) ([]metrics.TrafficDelta, int, *metrics.NodeTrafficSnapshot, error) {
	s := t.syncer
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

const maxOnlineIPsPerSubscription = 16

func extractUserOnlineIPs(entries []proto.UserOnlineIP, fallbackTS int64) []metrics.UserOnlineIP {
	if len(entries) == 0 {
		return nil
	}
	type userIPKey struct {
		username string
		ip       string
	}
	byKey := make(map[userIPKey]metrics.UserOnlineIP, len(entries))
	for _, item := range entries {
		norm, ok := normalizeUserOnlineIP(item, fallbackTS)
		if !ok {
			continue
		}
		key := userIPKey{username: norm.Username, ip: norm.IP}
		prev, exists := byKey[key]
		if !exists || norm.LastSeen > prev.LastSeen {
			byKey[key] = norm
		}
	}
	if len(byKey) == 0 {
		return nil
	}
	grouped := make(map[string][]metrics.UserOnlineIP)
	for _, item := range byKey {
		grouped[item.Username] = append(grouped[item.Username], item)
	}
	emails := make([]string, 0, len(grouped))
	for email := range grouped {
		emails = append(emails, email)
	}
	sort.Strings(emails)
	out := make([]metrics.UserOnlineIP, 0, len(byKey))
	for _, email := range emails {
		list := grouped[email]
		sort.Slice(list, func(i, j int) bool {
			if list[i].LastSeen != list[j].LastSeen {
				return list[i].LastSeen > list[j].LastSeen
			}
			return list[i].IP < list[j].IP
		})
		if len(list) > maxOnlineIPsPerSubscription {
			list = list[:maxOnlineIPsPerSubscription]
		}
		out = append(out, list...)
	}
	return out
}

func normalizeUserOnlineIP(item proto.UserOnlineIP, fallbackTS int64) (metrics.UserOnlineIP, bool) {
	email := strings.TrimSpace(item.Email)
	if email == "" || isProtectedTransitUser(email) {
		return metrics.UserOnlineIP{}, false
	}
	if baseEmail, _, ok := topology.ParseChainUserEmail(email); ok {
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
