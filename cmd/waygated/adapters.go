package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

var (
	errPKINotInitialized = errors.New("waygated: mTLS PKI is not initialized; run 'waygated pki init'")

	_ server.NodeController = (*nodeControllerAdapter)(nil)
	_ interface {
		SyncUsersLive(context.Context) error
		EvictNodeClient(string)
		EvictNode(int64, string)
	} = (*nodeControllerAdapter)(nil)
	_ server.SubPreviewer            = (*subPreviewerAdapter)(nil)
	_ server.IPService               = (*ipServiceAdapter)(nil)
	_ server.GatewayService          = (*gatewayServiceAdapter)(nil)
	_ server.ChainService            = (*chainServiceAdapter)(nil)
	_ server.NotifyTester            = (*notify.TelegramBot)(nil)
	_ clustersync.AgentClientFactory = (*reloadableAgentClientFactory)(nil)
	_ metrics.SampleStore            = (*metricsStoreAdapter)(nil)
	_ metrics.AlertStore             = (*metricsStoreAdapter)(nil)
	_ notify.StatusProvider          = (*telegramStatusProvider)(nil)
	_ ipmgmt.CheckStore              = (*ipCheckStoreAdapter)(nil)
	_ ipmgmt.RotationStore           = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.RotationLister          = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.NodeUpdater             = (*ipNodeUpdaterAdapter)(nil)
	_ ipmgmt.ProviderResolver        = (*ipProviderResolverAdapter)(nil)
	_ server.ProviderResolver        = (*serverProviderResolverAdapter)(nil)
	_ ipmgmt.ClusterReconciler       = (*clustersync.ClusterSyncer)(nil)
)

// nodeControllerAdapter bridges ClusterSyncer to server.NodeController and exposes
// SyncUsersLive and EvictNodeClient so Admin API user/node mutations keep live Xray
// users synchronized and evict stale cached mTLS clients.
type nodeControllerAdapter struct {
	syncer      *clustersync.ClusterSyncer
	reconcileMu *sync.Mutex
}

func (a *nodeControllerAdapter) lockReconcile() func() {
	if a == nil || a.reconcileMu == nil {
		return func() {}
	}
	a.reconcileMu.Lock()
	return a.reconcileMu.Unlock
}

func (a *nodeControllerAdapter) SyncNode(ctx context.Context, nodeID int64) (string, error) {
	return a.syncer.SyncNode(ctx, nodeID)
}

func (a *nodeControllerAdapter) RestartNode(ctx context.Context, nodeID int64) (string, error) {
	return a.syncer.RestartNode(ctx, nodeID)
}

func (a *nodeControllerAdapter) ReconcileCluster(ctx context.Context) error {
	return a.syncer.ReconcileCluster(ctx)
}

func (a *nodeControllerAdapter) GetNodeHostInfo(ctx context.Context, nodeID int64) (*proto.HostInfoResponse, error) {
	return a.syncer.GetNodeHostInfo(ctx, nodeID)
}

func (a *nodeControllerAdapter) GetNodeConfig(ctx context.Context, nodeID int64, revealSecrets bool) (*clustersync.NodeConfigSnapshot, error) {
	return a.syncer.GetNodeConfig(ctx, nodeID, revealSecrets)
}

func (a *nodeControllerAdapter) PreviewNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigPreview, error) {
	return a.syncer.PreviewNodeConfig(ctx, nodeID, candidate)
}

func (a *nodeControllerAdapter) ValidateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigValidation, error) {
	return a.syncer.ValidateNodeConfig(ctx, nodeID, candidate)
}

func (a *nodeControllerAdapter) UpdateNodeConfig(ctx context.Context, nodeID int64, candidate clustersync.NodeConfigCandidate) (*clustersync.NodeConfigApplyResult, error) {
	unlock := a.lockReconcile()
	result, saved, syncEmptyCerts, err := a.syncer.PersistNodeConfig(ctx, nodeID, candidate)
	unlock()
	if err != nil || !candidate.Apply {
		return result, err
	}
	// Run ACME issuance outside reconcileMu and syncMu with a full ACME timeout budget.
	if saved != nil && saved.Enabled {
		if ierr := a.syncer.EnsureNodeTLSCertsDetached(ctx, *saved); ierr != nil {
			result.ApplyError = clustersync.SanitizeReconcileText(ierr.Error())
			return result, nil
		}
	}
	unlockApply := a.lockReconcile()
	defer unlockApply()
	a.syncer.ApplyPersistedNodeConfig(ctx, saved, result, syncEmptyCerts)
	return result, nil
}

func (a *nodeControllerAdapter) ResetNodeConfig(ctx context.Context, nodeID int64, apply bool) (*clustersync.NodeConfigApplyResult, error) {
	managed := core.ConfigModeManaged
	emptyTmpl := ""
	return a.UpdateNodeConfig(ctx, nodeID, clustersync.NodeConfigCandidate{
		ConfigMode:     &managed,
		ConfigTemplate: &emptyTmpl,
		Apply:          apply,
	})
}

func (a *nodeControllerAdapter) ProbeAgent(ctx context.Context, agentAddr string) (*clustersync.AgentProbeResult, error) {
	return a.syncer.ProbeAgent(ctx, agentAddr)
}

func (a *nodeControllerAdapter) SwitchNodeCore(ctx context.Context, nodeID int64, targetCoreType string) (*clustersync.CoreSwitchResult, error) {
	unlock := a.lockReconcile()
	defer unlock()
	return a.syncer.SwitchNodeCore(ctx, nodeID, targetCoreType)
}

// SwitchNodeCoreUnlocked invokes SwitchNodeCore without re-acquiring reconcileMu;
// callers MUST already hold reconcileMu (e.g., Server.handlePatchNode).
func (a *nodeControllerAdapter) SwitchNodeCoreUnlocked(ctx context.Context, nodeID int64, targetCoreType string) (*clustersync.CoreSwitchResult, error) {
	return a.syncer.SwitchNodeCore(ctx, nodeID, targetCoreType)
}

func (a *nodeControllerAdapter) InstallNodeCore(ctx context.Context, nodeID int64, req clustersync.CoreInstallRequest) (*clustersync.CoreInstallResult, error) {
	return a.syncer.InstallNodeCore(ctx, nodeID, req)
}

func (a *nodeControllerAdapter) GetNodeCoreInstallStatus(ctx context.Context, nodeID int64) (*proto.InstallCoreStatusResponse, error) {
	return a.syncer.GetNodeCoreInstallStatus(ctx, nodeID)
}

func (a *nodeControllerAdapter) ListNodeCoreReleases(ctx context.Context, nodeID int64, coreType string, includePrerelease, forceRefresh bool) (*clustersync.CoreReleaseCatalog, error) {
	return a.syncer.ListNodeCoreReleases(ctx, nodeID, coreType, includePrerelease, forceRefresh)
}

func (a *nodeControllerAdapter) GetClusterPendingChanges(ctx context.Context) (*clustersync.ClusterPendingChanges, error) {
	return a.syncer.PendingChanges(ctx)
}

func (a *nodeControllerAdapter) ApplyClusterChanges(ctx context.Context) (*clustersync.ClusterApplyResult, error) {
	// Pre-issue missing/expired ACME certificates ONCE before acquiring reconcileMu
	// so slow external ACME/DNS-01 challenges never stall unrelated cluster mutations.
	if err := a.syncer.EnsureClusterTLSCerts(ctx); err != nil {
		return nil, err
	}
	unlock := a.lockReconcile()
	defer unlock()
	return a.syncer.ApplyPendingChangesAfterTLSPreIssue(ctx)
}

func (a *nodeControllerAdapter) SyncUsersLive(ctx context.Context) error {
	return a.syncer.SyncUsersLive(ctx)
}

func (a *nodeControllerAdapter) EvictNodeClient(addr string) {
	if a == nil || a.syncer == nil {
		return
	}
	a.syncer.EvictNodeClient(addr)
}

func (a *nodeControllerAdapter) EvictNode(nodeID int64, addr string) {
	if a == nil || a.syncer == nil {
		return
	}
	a.syncer.EvictNode(nodeID, addr)
}

func (a *nodeControllerAdapter) EmitsNodeStatus() bool {
	return a != nil && a.syncer != nil
}

// reloadableAgentClientFactory wraps an optional MTLSClientFactory backed by
// pki.ClientTLSReloader so SIGHUP hot-reload can atomically rotate credentials
// or activate freshly initialized PKI without dropping active listeners.
type reloadableAgentClientFactory struct {
	pkiDir  string
	timeout time.Duration

	reloadMu sync.Mutex
	mu       sync.RWMutex
	factory  *clustersync.MTLSClientFactory
}

func newReloadableAgentClientFactory(pkiDir string, timeout time.Duration, initial *clustersync.MTLSClientFactory) *reloadableAgentClientFactory {
	return &reloadableAgentClientFactory{
		pkiDir:  filepath.Clean(pkiDir),
		timeout: timeout,
		factory: initial,
	}
}

func (r *reloadableAgentClientFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	if r == nil {
		return nil, errPKINotInitialized
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f == nil {
		return nil, errPKINotInitialized
	}
	return f.ClientForNode(node)
}

func (r *reloadableAgentClientFactory) Evict(addr string) {
	if r == nil {
		return
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f != nil {
		f.Evict(addr)
	}
}

func (r *reloadableAgentClientFactory) Close() {
	if r == nil {
		return
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f != nil {
		f.Close()
	}
}

func (r *reloadableAgentClientFactory) MinExpiryDays(now time.Time) *float64 {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f == nil {
		return nil
	}
	return f.MinExpiryDays(now)
}

func (r *reloadableAgentClientFactory) Reload() error {
	if r == nil {
		return errors.New("waygated: reloadable PKI factory is nil")
	}
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	if err := checkNoSymlinkComponents(r.pkiDir, false); err != nil {
		return fmt.Errorf("waygated: pki_dir: %w", err)
	}

	r.mu.RLock()
	cur := r.factory
	r.mu.RUnlock()

	if cur != nil {
		return cur.ReloadReloader()
	}

	caPath := filepath.Join(r.pkiDir, "ca.crt")
	certPath := filepath.Join(r.pkiDir, "waygated.crt")
	keyPath := filepath.Join(r.pkiDir, "waygated.key")

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		return fmt.Errorf("waygated: load mTLS PKI from %s: %w", r.pkiDir, err)
	}
	nextFactory, err := clustersync.NewMTLSClientFactoryFromReloader(reloader, r.timeout)
	if err != nil {
		return fmt.Errorf("waygated: init mTLS client factory: %w", err)
	}

	r.mu.Lock()
	r.factory = nextFactory
	r.mu.Unlock()
	return nil
}

// subPreviewerAdapter builds canonical subscription URLs and renders inline SVG QR codes.
type subPreviewerAdapter struct {
	baseURL string
	prefix  string
}

func (p subPreviewerAdapter) BuildSubURL(subToken string) string {
	prefix := strings.Trim(strings.TrimSpace(p.prefix), "/")
	if prefix == "" {
		prefix = "sub"
	}
	base := strings.TrimRight(strings.TrimSpace(p.baseURL), "/")
	if base == "" {
		return "/" + prefix + "/" + subToken
	}
	return base + "/" + prefix + "/" + subToken
}

func (p subPreviewerAdapter) RenderQRSVG(subURL string) (string, error) {
	return sub.RenderQRSVG(subURL)
}

// metricsStoreAdapter bridges internal/store.Store to metrics.SampleStore, metrics.AlertStore,
// and metrics.AlertMuteStore.
type metricsStoreAdapter struct {
	store *store.Store
}

var (
	_ metrics.SampleStore           = (*metricsStoreAdapter)(nil)
	_ metrics.BatchSampleStore      = (*metricsStoreAdapter)(nil)
	_ metrics.AggregatedSampleStore = (*metricsStoreAdapter)(nil)
	_ metrics.AlertStore            = (*metricsStoreAdapter)(nil)
	_ metrics.AlertMuteStore        = (*metricsStoreAdapter)(nil)
)

func toStoreMetricSample(s metrics.Sample) store.MetricSample {
	return store.MetricSample{
		NodeID:        s.NodeID,
		TS:            s.Timestamp,
		CPUPct:        s.CPUPct,
		MemUsedBytes:  clampUint64ToInt64(s.MemUsedBytes),
		MemTotalBytes: clampUint64ToInt64(s.MemTotalBytes),
		NetRxBps:      clampUint64ToInt64(s.NetRxBps),
		NetTxBps:      clampUint64ToInt64(s.NetTxBps),
		DiskUsedPct:   s.DiskUsedPct,
		Load1:         s.Load1,
		XrayUp:        s.XrayUp,
		ActiveUsers:   s.ActiveUsers,
	}
}

func (m *metricsStoreAdapter) InsertSample(ctx context.Context, s metrics.Sample) error {
	row := toStoreMetricSample(s)
	return m.store.InsertMetricSample(ctx, &row)
}

func (m *metricsStoreAdapter) InsertSamples(ctx context.Context, samples []metrics.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	rows := make([]store.MetricSample, len(samples))
	for i, s := range samples {
		rows[i] = toStoreMetricSample(s)
	}
	return m.store.InsertMetricSamples(ctx, rows)
}

func (m *metricsStoreAdapter) QueryAggregatedSamples(ctx context.Context, nodeID, fromTS, toTS, bucketSec int64) ([]metrics.AggregatedPoint, error) {
	rows, err := m.store.QueryAggregatedMetrics(ctx, nodeID, fromTS, toTS, bucketSec)
	if err != nil {
		return nil, err
	}
	pts := make([]metrics.AggregatedPoint, 0, len(rows))
	for _, r := range rows {
		memUsed := clampInt64ToUint64(r.AvgMemUsedBytes)
		memTotal := clampInt64ToUint64(r.MaxMemTotalBytes)
		memPct := 0.0
		if memTotal > 0 {
			memPct = (float64(memUsed) / float64(memTotal)) * 100.0
		}
		pts = append(pts, metrics.AggregatedPoint{
			Timestamp:     r.BucketTS,
			SampleCount:   r.SampleCount,
			CPUPct:        r.AvgCPUPct,
			MemUsedBytes:  memUsed,
			MemTotalBytes: memTotal,
			MemUsedPct:    memPct,
			NetRxBps:      clampInt64ToUint64(r.AvgNetRxBps),
			NetTxBps:      clampInt64ToUint64(r.AvgNetTxBps),
			DiskUsedPct:   r.AvgDiskUsedPct,
			Load1:         r.AvgLoad1,
			XrayUpRatio:   r.XrayUpRatio,
			ActiveUsers:   r.MaxActiveUsers,
		})
	}
	return pts, nil
}

func (m *metricsStoreAdapter) ListSamples(ctx context.Context, nodeID int64, fromTS, toTS int64) ([]metrics.Sample, error) {
	rows, err := m.store.ListMetricSamples(ctx, nodeID, fromTS, toTS)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.Sample, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.Sample{
			ID:            r.ID,
			NodeID:        r.NodeID,
			Timestamp:     r.TS,
			CPUPct:        r.CPUPct,
			MemUsedBytes:  clampInt64ToUint64(r.MemUsedBytes),
			MemTotalBytes: clampInt64ToUint64(r.MemTotalBytes),
			NetRxBps:      clampInt64ToUint64(r.NetRxBps),
			NetTxBps:      clampInt64ToUint64(r.NetTxBps),
			DiskUsedPct:   r.DiskUsedPct,
			Load1:         r.Load1,
			XrayUp:        r.XrayUp,
			ActiveUsers:   r.ActiveUsers,
		})
	}
	return out, nil
}

func (m *metricsStoreAdapter) DeleteSamplesBefore(ctx context.Context, cutoffTS int64) (int64, error) {
	return m.store.PruneMetricSamples(ctx, cutoffTS)
}

func (m *metricsStoreAdapter) ListAlertRules(ctx context.Context) ([]metrics.AlertRule, error) {
	rows, err := m.store.ListAlertRules(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.AlertRule, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.AlertRule{
			ID:          r.ID,
			Name:        r.Name,
			Metric:      r.Metric,
			Operator:    r.Operator,
			Threshold:   r.Threshold,
			DurationSec: r.DurationSec,
			Severity:    r.Severity,
			Enabled:     r.Enabled,
			MutedUntil:  cloneTimePtr(r.MutedUntil),
		})
	}
	return out, nil
}

func (m *metricsStoreAdapter) ListActiveAlertEvents(ctx context.Context) ([]metrics.AlertEvent, error) {
	return listEnrichedFiringAlerts(ctx, m.store)
}

func (m *metricsStoreAdapter) CreateAlertEvent(ctx context.Context, event metrics.AlertEvent) (int64, error) {
	ev := &store.AlertEvent{
		RuleID:     event.RuleID,
		NodeID:     cloneInt64Ptr(event.NodeID),
		Source:     store.AlertSourceRule,
		RuleName:   event.RuleName,
		Severity:   event.Severity,
		State:      event.State,
		Value:      event.Value,
		Message:    event.Message,
		MetaJSON:   "{}",
		FiredAt:    event.FiredAt,
		ResolvedAt: cloneTimePtr(event.ResolvedAt),
	}
	if err := m.store.CreateAlertEvent(ctx, ev); err != nil {
		return 0, err
	}
	return ev.ID, nil
}

func (m *metricsStoreAdapter) ResolveAlertEvent(ctx context.Context, eventID int64, resolvedAt time.Time, _ float64, _ string) error {
	return m.store.ResolveAlertEvent(ctx, eventID, resolvedAt)
}

func (m *metricsStoreAdapter) ListAlertMutes(ctx context.Context) ([]metrics.AlertMute, error) {
	rows, err := m.store.ListAlertMutes(ctx, false, time.Time{})
	if err != nil {
		return nil, err
	}
	out := make([]metrics.AlertMute, 0, len(rows))
	for _, r := range rows {
		out = append(out, metrics.AlertMute{
			ID:         r.ID,
			RuleID:     cloneInt64Ptr(r.RuleID),
			NodeID:     cloneInt64Ptr(r.NodeID),
			Mode:       r.Mode,
			MutedUntil: cloneTimePtr(r.MutedUntil),
		})
	}
	return out, nil
}

func (m *metricsStoreAdapter) ClearUntilResolvedMutes(ctx context.Context, ruleID int64, nodeID *int64) error {
	_, err := m.store.ClearUntilResolvedMutes(ctx, ruleID, nodeID)
	return err
}

// telegramStatusProvider supplies strictly read-only cluster status views for Telegram commands.
type telegramStatusProvider struct {
	store          *store.Store
	latestSnapshot func(nodeID int64) (metrics.NodeSnapshot, bool)
	now            func() time.Time
}

func (p *telegramStatusProvider) ClusterStatus(ctx context.Context) (notify.ClusterStatus, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return notify.ClusterStatus{}, err
	}
	users, err := p.store.ListUsers(ctx, store.UserFilter{Status: xray.UserStatusActive})
	if err != nil {
		return notify.ClusterStatus{}, err
	}
	firing, err := p.store.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000)
	if err != nil {
		return notify.ClusterStatus{}, err
	}
	mirrors, err := p.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return notify.ClusterStatus{}, err
	}

	now := time.Now().UTC()
	if p.now != nil {
		now = p.now().UTC()
	}
	online := 0
	xrayUp := 0
	for _, n := range nodes {
		sample, hasSample := latestNodeMetricSample(ctx, p.store, n.ID)
		if n.LastSeenAt != nil || hasSample {
			if n.LastError == "" || (hasSample && sample.XrayUp) {
				online++
			}
		}
		if hasSample && sample.XrayUp {
			xrayUp++
		}
	}
	totalMirrors, activeMirrors, downMirrors, expiringMirrors := summarizeMirrorsStatus(mirrors, now)

	return notify.ClusterStatus{
		TotalNodes:      len(nodes),
		OnlineNodes:     online,
		XrayUpNodes:     xrayUp,
		ActiveUsers:     len(users),
		ActiveAlerts:    len(firing),
		TotalMirrors:    totalMirrors,
		ActiveMirrors:   activeMirrors,
		DownMirrors:     downMirrors,
		ExpiringMirrors: expiringMirrors,
		CheckedAt:       now.Unix(),
	}, nil
}

func summarizeMirrorsStatus(mirrors []store.SubscriptionMirror, now time.Time) (total, active, down, expiring int) {
	const expiryWarnWindow = 14 * 24 * time.Hour
	for _, m := range mirrors {
		if !m.Enabled {
			continue
		}
		total++
		switch m.Status {
		case store.MirrorStatusActive:
			active++
		case store.MirrorStatusError:
			down++
		}
		if m.CertNotAfter != nil && m.CertNotAfter.Sub(now) < expiryWarnWindow {
			expiring++
		}
	}
	return total, active, down, expiring
}

func (p *telegramStatusProvider) NodesSummary(ctx context.Context) ([]notify.NodeSummary, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	out := make([]notify.NodeSummary, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, p.buildNodeSummary(ctx, n))
	}
	return out, nil
}

func (p *telegramStatusProvider) buildNodeSummary(ctx context.Context, n store.Node) notify.NodeSummary {
	sample, hasSample := latestNodeMetricSample(ctx, p.store, n.ID)
	reachable := (n.LastSeenAt != nil || hasSample) && (n.LastError == "" || (hasSample && sample.XrayUp))
	xrayUp := hasSample && sample.XrayUp
	transitOK, transitDegraded, _ := resolveLiveNodeTransitStatus(n.ID, reachable, xrayUp, p.latestSnapshot)
	return notify.NodeSummary{
		NodeID:          n.ID,
		Name:            n.Name,
		Role:            "node",
		Reachable:       reachable,
		XrayUp:          xrayUp,
		TransitOK:       transitOK,
		TransitDegraded: transitDegraded,
		IPHealthy:       p.isNodeIPHealthy(ctx, n),
		CPUPct:          sample.CPUPct,
		MemUsedPct:      calcMemUsedPct(sample, hasSample),
		DiskUsedPct:     sample.DiskUsedPct,
		ActiveUsers:     sample.ActiveUsers,
		LastSeenUnix:    resolveNodeLastSeenUnix(n, sample, hasSample),
	}
}

func resolveLiveNodeTransitStatus(
	nodeID int64,
	reachable, xrayUp bool,
	latestSnapshot func(nodeID int64) (metrics.NodeSnapshot, bool),
) (transitOK, transitDegraded bool, detail string) {
	if latestSnapshot != nil {
		if snap, ok := latestSnapshot(nodeID); ok {
			return snap.TransitOK, snap.TransitDegraded, snap.TransitDetail
		}
	}
	return reachable && xrayUp, false, ""
}

func (p *telegramStatusProvider) isNodeIPHealthy(ctx context.Context, n store.Node) bool {
	return isNodeIPHealthyWithStore(ctx, p.store, n)
}

func isNodeIPHealthyWithStore(ctx context.Context, st *store.Store, n store.Node) bool {
	return clustersync.IsNodeIPHealthy(ctx, st, &n)
}

func calcMemUsedPct(sample store.MetricSample, hasSample bool) float64 {
	if !hasSample || sample.MemTotalBytes <= 0 {
		return 0
	}
	pct := (float64(sample.MemUsedBytes) / float64(sample.MemTotalBytes)) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func resolveNodeLastSeenUnix(n store.Node, sample store.MetricSample, hasSample bool) int64 {
	if n.LastSeenAt != nil {
		return n.LastSeenAt.UTC().Unix()
	}
	if hasSample {
		return sample.TS
	}
	return 0
}

func (p *telegramStatusProvider) ActiveAlerts(ctx context.Context) ([]metrics.AlertEvent, error) {
	return listEnrichedFiringAlerts(ctx, p.store)
}

// ipCheckStoreAdapter persists IP check results in PostgreSQL.
type ipCheckStoreAdapter struct {
	store *store.Store
}

func (a *ipCheckStoreAdapter) RecordIPCheck(ctx context.Context, res ipmgmt.CheckResult) error {
	return a.store.InsertIPCheck(ctx, &store.IPCheck{
		NodeID:    res.NodeID,
		IP:        res.IP,
		Family:    res.Family,
		Port:      res.Port,
		OK:        res.OK,
		RTTMs:     res.RTTMs,
		Detail:    res.Detail,
		CheckedAt: res.CheckedAt,
	})
}

// ipRotationStoreAdapter bridges store.Store to ipmgmt.RotationStore.
type ipRotationStoreAdapter struct {
	store *store.Store
}

func (a *ipRotationStoreAdapter) CreateRotation(ctx context.Context, rot *ipmgmt.Rotation) (int64, error) {
	sr := ipmgmtToStoreRotation(*rot)
	if err := a.store.CreateIPRotation(ctx, sr); err != nil {
		return 0, err
	}
	return sr.ID, nil
}

func (a *ipRotationStoreAdapter) GetRotation(ctx context.Context, id int64) (*ipmgmt.Rotation, error) {
	sr, err := a.store.GetIPRotationByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	return storeToIPMgmtRotation(*sr), nil
}

func (a *ipRotationStoreAdapter) UpdateRotation(ctx context.Context, rot *ipmgmt.Rotation) error {
	sr := ipmgmtToStoreRotation(*rot)
	if err := a.store.UpdateIPRotation(ctx, sr); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ipmgmt.ErrNotFound
		}
		return err
	}
	return nil
}

func (a *ipRotationStoreAdapter) ListRotationsByNode(ctx context.Context, nodeID int64, limit int) ([]*ipmgmt.Rotation, error) {
	nid := nodeID
	rows, err := a.store.ListIPRotations(ctx, &nid, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*ipmgmt.Rotation, 0, len(rows))
	for _, r := range rows {
		out = append(out, storeToIPMgmtRotation(r))
	}
	return out, nil
}

// ipNodeUpdaterAdapter bridges store.Store to ipmgmt.NodeUpdater and resets
// retired (node_id, ip) failure counters in ipmgmt.Monitor whenever a node's IP changes.
type ipNodeUpdaterAdapter struct {
	store   *store.Store
	monitor *ipmgmt.Monitor
}

func (a *ipNodeUpdaterAdapter) GetNode(ctx context.Context, nodeID int64) (*ipmgmt.NodeRecord, error) {
	n, err := a.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	return &ipmgmt.NodeRecord{
		ID:         n.ID,
		Name:       n.Name,
		PublicIPv4: n.PublicIPv4,
		PublicIPv6: n.PublicIPv6,
		RealitySNI: n.RealitySNI,
		Enabled:    n.Enabled,
	}, nil
}

func (a *ipNodeUpdaterAdapter) UpdateNodeIPs(ctx context.Context, nodeID int64, ipv4, ipv6 string) error {
	var oldIPv4, oldIPv6 string
	if a.monitor != nil {
		if prev, gErr := a.store.GetNodeByID(ctx, nodeID); gErr == nil && prev != nil {
			oldIPv4 = strings.TrimSpace(prev.PublicIPv4)
			oldIPv6 = strings.TrimSpace(prev.PublicIPv6)
		}
	}
	if err := a.store.UpdateNodeIPs(ctx, nodeID, ipv4, ipv6); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ipmgmt.ErrNotFound
		}
		return err
	}
	if a.monitor != nil {
		resetRetiredMonitorTargets(a.monitor, nodeID, oldIPv4, ipv4, oldIPv6, ipv6)
	}
	return nil
}

func resetRetiredMonitorTargets(monitor *ipmgmt.Monitor, nodeID int64, oldIPv4, newIPv4, oldIPv6, newIPv6 string) {
	if monitor == nil || nodeID <= 0 {
		return
	}
	oldV4 := strings.TrimSpace(oldIPv4)
	newV4 := strings.TrimSpace(newIPv4)
	if oldV4 != "" && oldV4 != newV4 {
		monitor.ResetTarget(nodeID, oldV4)
	}
	oldV6 := strings.TrimSpace(oldIPv6)
	newV6 := strings.TrimSpace(newIPv6)
	if oldV6 != "" && oldV6 != newV6 {
		monitor.ResetTarget(nodeID, oldV6)
	}
}

// ipProviderResolverAdapter loads and decrypts configured providers from PostgreSQL,
// injecting a shared hardened HTTP client so NewProvider never leaks transports per call.
type ipProviderResolverAdapter struct {
	store      *store.Store
	box        *crypto.Box
	registry   *ipmgmt.Registry
	httpClient *http.Client
	opts       []ipmgmt.ProviderOption
}

func (a *ipProviderResolverAdapter) ResolveProvider(ctx context.Context, providerID int64) (ipmgmt.Provider, error) {
	p, err := a.store.GetProviderByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	return a.ResolveProviderRecord(ctx, *p)
}

func (a *ipProviderResolverAdapter) ResolveProviderRecord(ctx context.Context, p store.Provider) (ipmgmt.Provider, error) {
	cfgMap := map[string]string{}
	if p.ConfigEnc != "" {
		if a.box == nil {
			return nil, fmt.Errorf("waygated: encryption box is required to decrypt provider %d config", p.ID)
		}
		plain, err := a.box.DecryptString(p.ConfigEnc)
		if err != nil {
			return nil, fmt.Errorf("waygated: decrypt provider %d config failed", p.ID)
		}
		rawBuf := []byte(plain)
		uErr := json.Unmarshal(rawBuf, &cfgMap)
		crypto.SecureZero(rawBuf)
		if uErr != nil {
			return nil, fmt.Errorf("waygated: parse provider %d config failed", p.ID)
		}
	}
	return a.ResolveProviderConfig(ctx, p.Kind, cfgMap)
}

func (a *ipProviderResolverAdapter) ResolveProviderConfig(ctx context.Context, kind string, cfgMap map[string]string) (ipmgmt.Provider, error) {
	opts := make([]ipmgmt.ProviderOption, 0, len(a.opts)+1)
	if a.httpClient != nil {
		opts = append(opts, ipmgmt.WithHTTPClient(a.httpClient))
	}
	opts = append(opts, a.opts...)
	if a.registry != nil {
		return a.registry.NewProviderContext(ctx, kind, cfgMap, opts...)
	}
	return ipmgmt.NewProvider(kind, cfgMap, opts...)
}

type serverProviderResolverAdapter struct {
	inner *ipProviderResolverAdapter
}

func (a *serverProviderResolverAdapter) ResolveProvider(ctx context.Context, p store.Provider) (ipmgmt.Provider, error) {
	if a == nil || a.inner == nil {
		return nil, errors.New("waygated: provider resolver is not configured")
	}
	return a.inner.ResolveProviderRecord(ctx, p)
}

func (a *serverProviderResolverAdapter) ResolveProviderConfig(ctx context.Context, kind string, cfgMap map[string]string) (ipmgmt.Provider, error) {
	if a == nil || a.inner == nil {
		return nil, errors.New("waygated: provider resolver is not configured")
	}
	return a.inner.ResolveProviderConfig(ctx, kind, cfgMap)
}

// ipServiceAdapter implements internal/server.IPService backed by ipmgmt.Monitor & RotationManager.
type ipServiceAdapter struct {
	store     *store.Store
	box       *crypto.Box
	monitor   *ipmgmt.Monitor
	rotation  *ipmgmt.RotationManager
	registry  *ipmgmt.Registry
	providers *ipProviderResolverAdapter
	syncer    *clustersync.ClusterSyncer
	audit     *auth.AuditLogger

	nodeOpsMu sync.Mutex
	nodeBusy  map[int64]bool
}

func (s *ipServiceAdapter) RunChecks(ctx context.Context, nodeID int64) ([]store.IPCheck, error) {
	results, err := s.executeIPChecks(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return s.attachIPCheckIDs(ctx, results), nil
}

func (s *ipServiceAdapter) executeIPChecks(ctx context.Context, nodeID int64) ([]ipmgmt.CheckResult, error) {
	if nodeID > 0 {
		n, err := s.store.GetNodeByID(ctx, nodeID)
		if err != nil {
			return nil, err
		}
		chains, err := s.store.ListChainsUsingNode(ctx, nodeID, true)
		if err != nil {
			return nil, err
		}
		allNodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
		if err != nil {
			return nil, err
		}
		return s.monitor.CheckNode(ctx, toMonitoredNodeWithCluster(*n, chains, allNodes, true))
	}
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, err
	}
	monitored := make([]ipmgmt.MonitoredNode, 0, len(nodes))
	for _, n := range nodes {
		monitored = append(monitored, toMonitoredNodeWithCluster(n, chains, nodes, false))
	}
	return s.monitor.RunOnce(ctx, monitored)
}

func (s *ipServiceAdapter) attachIPCheckIDs(ctx context.Context, results []ipmgmt.CheckResult) []store.IPCheck {
	queryLimit := max(len(results)*2, 50)
	latestByNode := make(map[int64][]store.IPCheck)
	matchedIDs := make(map[int64]bool, len(results))
	out := make([]store.IPCheck, 0, len(results))
	for _, res := range results {
		row := store.IPCheck{
			NodeID:    res.NodeID,
			IP:        res.IP,
			Family:    res.Family,
			Port:      res.Port,
			OK:        res.OK,
			RTTMs:     res.RTTMs,
			Detail:    res.Detail,
			CheckedAt: res.CheckedAt,
		}
		cached, ok := latestByNode[res.NodeID]
		if !ok {
			if recent, lErr := s.store.ListIPChecks(ctx, res.NodeID, queryLimit); lErr == nil {
				cached = recent
			}
			latestByNode[res.NodeID] = cached
		}
		if matchedID := matchPersistedIPCheckID(cached, matchedIDs, row); matchedID > 0 {
			row.ID = matchedID
			matchedIDs[matchedID] = true
		}
		out = append(out, row)
	}
	return out
}

func matchPersistedIPCheckID(cached []store.IPCheck, matchedIDs map[int64]bool, row store.IPCheck) int64 {
	for _, c := range cached {
		if !matchedIDs[c.ID] && c.IP == row.IP && c.Family == row.Family && c.Port == row.Port && c.CheckedAt.Equal(row.CheckedAt) {
			return c.ID
		}
	}
	for _, c := range cached {
		if !matchedIDs[c.ID] && c.IP == row.IP && c.Family == row.Family && c.Port == row.Port {
			return c.ID
		}
	}
	return 0
}

func (s *ipServiceAdapter) PlanRotation(ctx context.Context, actor string, req server.PlanRotationRequest) (*store.IPRotation, error) {
	if req.NodeID > 0 {
		release, err := s.acquireNodeOp(req.NodeID)
		if err != nil {
			return nil, err
		}
		defer release()
	}

	planReq := ipmgmt.PlanRequest{
		NodeID:        req.NodeID,
		ProviderID:    cloneInt64Ptr(req.ProviderID),
		DNSProviderID: cloneInt64Ptr(req.DNSProviderID),
		NewIPv4:       strings.TrimSpace(req.NewIPv4),
		NewIPv6:       strings.TrimSpace(req.NewIPv6),
		AllocateIPv4:  req.AllocateIPv4,
		AllocateIPv6:  req.AllocateIPv6,
	}

	if err := s.applyPlanProviderDefaults(ctx, req, &planReq); err != nil {
		return nil, err
	}
	s.applyPlanDomainSettings(ctx, strings.TrimSpace(req.Domain), &planReq)
	if err := s.applyPlanMirrorAutoDNS(ctx, req.NodeID, &planReq); err != nil {
		return nil, err
	}

	rot, err := s.rotation.Plan(ctx, actor, planReq)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*rot), nil
}

func (s *ipServiceAdapter) applyPlanProviderDefaults(ctx context.Context, req server.PlanRotationRequest, planReq *ipmgmt.PlanRequest) error {
	if req.ProviderID == nil {
		return nil
	}
	prov, err := s.store.GetProviderByID(ctx, *req.ProviderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ipmgmt.ErrNotFound
		}
		return err
	}
	isDNS, canAlloc := s.classifyProvider(*prov)
	if isDNS {
		// Backwards-compatible shorthand when a DNS provider is supplied in
		// provider_id without explicit dns_provider_id or cloud IP allocation.
		if planReq.DNSProviderID == nil && !planReq.AllocateIPv4 && !planReq.AllocateIPv6 {
			planReq.DNSProviderID = cloneInt64Ptr(req.ProviderID)
			planReq.ProviderID = nil
		}
		return nil
	}
	if canAlloc {
		return s.applyCloudAllocateDefaults(ctx, req.NodeID, planReq)
	}
	return nil
}

func (s *ipServiceAdapter) classifyProvider(prov store.Provider) (isDNS bool, canAllocate bool) {
	if s.registry != nil {
		if desc, ok := s.registry.GetDescriptor(prov.Kind); ok {
			return desc.Capabilities.CanManageDNS || desc.Category == ipmgmt.CategoryDNS, desc.Capabilities.CanAllocateIP
		}
	}
	switch prov.Kind {
	case ipmgmt.ProviderKindCloudflare:
		return true, false
	case ipmgmt.ProviderKindHetzner:
		return false, true
	default:
		return prov.Category == "dns", false
	}
}

func (s *ipServiceAdapter) applyCloudAllocateDefaults(ctx context.Context, nodeID int64, planReq *ipmgmt.PlanRequest) error {
	if planReq.NewIPv4 != "" || planReq.NewIPv6 != "" || planReq.AllocateIPv4 || planReq.AllocateIPv6 {
		return nil
	}
	node, err := s.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ipmgmt.ErrNotFound
		}
		return err
	}
	planReq.AllocateIPv4 = strings.TrimSpace(node.PublicIPv4) != ""
	planReq.AllocateIPv6 = strings.TrimSpace(node.PublicIPv6) != ""
	if !planReq.AllocateIPv4 && !planReq.AllocateIPv6 {
		planReq.AllocateIPv4 = true
	}
	return nil
}

func (s *ipServiceAdapter) applyPlanDomainSettings(ctx context.Context, domain string, planReq *ipmgmt.PlanRequest) {
	if domain == "" {
		return
	}
	if planReq.DNSProviderID == nil {
		planReq.DNSProviderID = s.findCloudflareProviderID(ctx)
	}
	if planReq.DNSProviderID == nil {
		planReq.ProbeSNI = domain
		return
	}
	if planReq.NewIPv4 != "" || planReq.AllocateIPv4 {
		planReq.DNSRecords = append(planReq.DNSRecords, ipmgmt.DNSPlanRecord{
			Name:   domain,
			Family: ipmgmt.FamilyIPv4,
		})
	}
	if planReq.NewIPv6 != "" || planReq.AllocateIPv6 {
		planReq.DNSRecords = append(planReq.DNSRecords, ipmgmt.DNSPlanRecord{
			Name:   domain,
			Family: ipmgmt.FamilyIPv6,
		})
	}
}

func appendMirrorPlanDNSRecord(
	planReq *ipmgmt.PlanRequest,
	seen map[string]struct{},
	domain, zoneID, family string,
	providerID int64,
	proxied bool,
) {
	key := domain + "|" + family
	if _, ok := seen[key]; ok {
		return
	}
	seen[key] = struct{}{}
	pID := providerID
	pFlag := proxied
	planReq.DNSRecords = append(planReq.DNSRecords, ipmgmt.DNSPlanRecord{
		DNSProviderID: &pID,
		ZoneID:        strings.TrimSpace(zoneID),
		Name:          domain,
		Family:        family,
		Proxied:       &pFlag,
	})
}

func appendMirrorAutoDNSRecords(
	planReq *ipmgmt.PlanRequest,
	seen map[string]struct{},
	mir store.SubscriptionMirror,
	updateV4, updateV6 bool,
) {
	if !mir.AutoDNS || mir.DNSProviderID == nil || *mir.DNSProviderID <= 0 {
		return
	}
	domain := strings.ToLower(strings.TrimSpace(mir.Domain))
	if updateV4 {
		appendMirrorPlanDNSRecord(planReq, seen, domain, mir.DNSZoneID, ipmgmt.FamilyIPv4, *mir.DNSProviderID, mir.DNSProxied)
	}
	if updateV6 {
		appendMirrorPlanDNSRecord(planReq, seen, domain, mir.DNSZoneID, ipmgmt.FamilyIPv6, *mir.DNSProviderID, mir.DNSProxied)
	}
}

func (s *ipServiceAdapter) applyPlanMirrorAutoDNS(ctx context.Context, nodeID int64, planReq *ipmgmt.PlanRequest) error {
	if nodeID <= 0 || planReq == nil {
		return nil
	}
	updateV4 := planReq.NewIPv4 != "" || planReq.AllocateIPv4
	updateV6 := planReq.NewIPv6 != "" || planReq.AllocateIPv6
	if !updateV4 && !updateV6 {
		return nil
	}
	mirrors, err := s.store.ListMirrors(ctx, store.MirrorFilter{NodeID: &nodeID})
	if err != nil {
		return err
	}

	seen := make(map[string]struct{}, len(planReq.DNSRecords))
	for _, dr := range planReq.DNSRecords {
		seen[strings.ToLower(dr.Name)+"|"+dr.Family] = struct{}{}
	}
	for _, mir := range mirrors {
		appendMirrorAutoDNSRecords(planReq, seen, mir, updateV4, updateV6)
	}
	return nil
}

func (s *ipServiceAdapter) findCloudflareProviderID(ctx context.Context) *int64 {
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil
	}
	var fallbackDNS *int64
	for _, p := range providers {
		if p.Kind == ipmgmt.ProviderKindCloudflare {
			id := p.ID
			return &id
		}
		if fallbackDNS == nil && p.Category == "dns" {
			id := p.ID
			fallbackDNS = &id
		}
	}
	return fallbackDNS
}

func (s *ipServiceAdapter) GateRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
	release, err := s.acquireRotationNodeOp(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	res, err := s.rotation.Gate(ctx, actor, rotationID)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*res.Rotation), nil
}

func (s *ipServiceAdapter) CutoverRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
	release, err := s.acquireRotationNodeOp(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	rot, err := s.rotation.Cutover(ctx, actor, rotationID)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*rot), nil
}

func (s *ipServiceAdapter) VerifyRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
	release, err := s.acquireRotationNodeOp(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	res, err := s.rotation.Verify(ctx, actor, rotationID)
	if res != nil && res.Rotation != nil && s.monitor != nil {
		rot := res.Rotation
		switch {
		case rot.State == ipmgmt.StateCompleted:
			if strings.TrimSpace(rot.NewIPv4) != "" {
				resetRetiredMonitorTargets(s.monitor, rot.NodeID, rot.OldIPv4, rot.NewIPv4, "", "")
			}
			if strings.TrimSpace(rot.NewIPv6) != "" {
				resetRetiredMonitorTargets(s.monitor, rot.NodeID, "", "", rot.OldIPv6, rot.NewIPv6)
			}
		case res.RolledBack:
			resetRetiredMonitorTargets(s.monitor, rot.NodeID, rot.NewIPv4, rot.OldIPv4, rot.NewIPv6, rot.OldIPv6)
		}
	}
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*res.Rotation), nil
}

func (s *ipServiceAdapter) RollbackRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
	release, err := s.acquireRotationNodeOp(ctx, rotationID)
	if err != nil {
		return nil, err
	}
	defer release()

	rot, err := s.rotation.Rollback(ctx, actor, rotationID)
	if err != nil {
		return nil, err
	}
	if rot != nil && s.monitor != nil && rot.State == ipmgmt.StateRolledBack {
		resetRetiredMonitorTargets(s.monitor, rot.NodeID, rot.NewIPv4, rot.OldIPv4, rot.NewIPv6, rot.OldIPv6)
	}
	return ipmgmtToStoreRotation(*rot), nil
}

// Conversion & shared helper functions.

func collectClusterIPs(ctx context.Context, st *store.Store) ([]netip.Addr, error) {
	nodes, err := st.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	cfgs := make([]xray.NodeConfig, 0, len(nodes))
	for _, n := range nodes {
		cfgs = append(cfgs, xray.NodeConfig{
			PublicIPv4: n.PublicIPv4,
			PublicIPv6: n.PublicIPv6,
		})
	}
	return xray.CollectClusterIPs(cfgs), nil
}

func listEnrichedFiringAlerts(ctx context.Context, st *store.Store) ([]metrics.AlertEvent, error) {
	events, err := st.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000)
	if err != nil {
		return nil, err
	}
	rules, _ := st.ListAlertRules(ctx, false)
	ruleByID := make(map[int64]store.AlertRule, len(rules))
	for _, r := range rules {
		ruleByID[r.ID] = r
	}
	nodes, _ := st.ListNodes(ctx, store.NodeFilter{})
	nodeNameByID := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		nodeNameByID[n.ID] = n.Name
	}

	out := make([]metrics.AlertEvent, 0, len(events))
	for _, ev := range events {
		rule := ruleByID[ev.RuleID]
		ruleName := rule.Name
		if ruleName == "" {
			ruleName = ev.RuleName
		}
		severity := rule.Severity
		if severity == "" {
			severity = ev.Severity
		}
		nodeName := ""
		if ev.NodeID != nil {
			nodeName = nodeNameByID[*ev.NodeID]
		}
		out = append(out, metrics.AlertEvent{
			ID:         ev.ID,
			RuleID:     ev.RuleID,
			RuleName:   ruleName,
			NodeID:     cloneInt64Ptr(ev.NodeID),
			NodeName:   nodeName,
			State:      ev.State,
			Severity:   severity,
			Value:      ev.Value,
			Message:    ev.Message,
			FiredAt:    ev.FiredAt,
			ResolvedAt: cloneTimePtr(ev.ResolvedAt),
		})
	}
	return out, nil
}

func latestNodeMetricSample(ctx context.Context, st *store.Store, nodeID int64) (store.MetricSample, bool) {
	sample, err := st.GetLatestMetricSample(ctx, nodeID)
	if err != nil || sample == nil {
		return store.MetricSample{}, false
	}
	return *sample, true
}

// ResolveNodeProbePorts returns the deduplicated sorted public entry ports that
// nodeID exposes across enabled, non-blackhole chains where it serves as hop 0.
// Chains with entry_port == 0 map to ipmgmt.DefaultProbePort (443) even when the
// node uses exit_sni_mux, never DirectPort (8443) or TransitPort (8444).
func ResolveNodeProbePorts(nodeID int64, chains []store.Chain) []int {
	return clustersync.ResolveNodeProbePorts(nodeID, chains)
}

func toMonitoredNodeWithChains(n store.Node, chains []store.Chain, forceEnabled bool) ipmgmt.MonitoredNode {
	return toMonitoredNodeWithCluster(n, chains, nil, forceEnabled)
}

func toMonitoredNodeWithCluster(n store.Node, chains []store.Chain, allNodes []store.Node, forceEnabled bool) ipmgmt.MonitoredNode {
	enabled := n.Enabled
	if forceEnabled {
		enabled = true
	}
	coreType := strings.ToLower(strings.TrimSpace(n.CoreType))
	if coreType == core.CoreTypeNone {
		return ipmgmt.MonitoredNode{
			ID:         n.ID,
			Name:       n.Name,
			CoreType:   core.CoreTypeNone,
			PublicIPv4: n.PublicIPv4,
			PublicIPv6: n.PublicIPv6,
			ChainAware: true,
			Enabled:    enabled,
		}
	}
	targets := clustersync.ResolveNodeProbeTargets(n, chains, allNodes)
	ports := make([]int, 0, len(targets))
	portTargets := make([]ipmgmt.PortProbeTarget, 0, len(targets))
	for _, t := range targets {
		ports = append(ports, t.Port)
		portTargets = append(portTargets, ipmgmt.PortProbeTarget{
			Port: t.Port,
			SNI:  t.SNI,
		})
	}
	primaryPort := 0
	if len(ports) > 0 {
		primaryPort = ports[0]
	}
	return ipmgmt.MonitoredNode{
		ID:          n.ID,
		Name:        n.Name,
		CoreType:    coreType,
		PublicIPv4:  n.PublicIPv4,
		PublicIPv6:  n.PublicIPv6,
		Port:        primaryPort,
		Ports:       ports,
		PortTargets: portTargets,
		ChainAware:  true,
		SNI:         n.RealitySNI,
		Enabled:     enabled,
	}
}

func ipmgmtToStoreRotation(r ipmgmt.Rotation) *store.IPRotation {
	return &store.IPRotation{
		ID:           r.ID,
		NodeID:       r.NodeID,
		ProviderID:   cloneInt64Ptr(r.ProviderID),
		State:        string(r.State),
		OldIPv4:      r.OldIPv4,
		NewIPv4:      r.NewIPv4,
		OldIPv6:      r.OldIPv6,
		NewIPv6:      r.NewIPv6,
		PlanJSON:     r.PlanJSON,
		RollbackJSON: r.RollbackJSON,
		Error:        r.Error,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func storeToIPMgmtRotation(r store.IPRotation) *ipmgmt.Rotation {
	return &ipmgmt.Rotation{
		ID:           r.ID,
		NodeID:       r.NodeID,
		ProviderID:   cloneInt64Ptr(r.ProviderID),
		State:        ipmgmt.RotationState(r.State),
		OldIPv4:      r.OldIPv4,
		NewIPv4:      r.NewIPv4,
		OldIPv6:      r.OldIPv6,
		NewIPv6:      r.NewIPv6,
		PlanJSON:     r.PlanJSON,
		RollbackJSON: r.RollbackJSON,
		Error:        r.Error,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func clampInt64ToUint64(v int64) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v)
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneTimePtr(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
