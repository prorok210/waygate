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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

var (
	errPKINotInitialized = errors.New("waygated: mTLS PKI is not initialized; run 'waygated pki init'")

	_ server.NodeController = (*nodeControllerAdapter)(nil)
	_ interface {
		SyncUsersLive(context.Context) error
		EvictNodeClient(string)
	} = (*nodeControllerAdapter)(nil)
	_ server.SubPreviewer    = (*subPreviewerAdapter)(nil)
	_ server.UpstreamService = (*upstreamServiceAdapter)(nil)
	_ interface {
		SetSlotModeWithOptions(context.Context, string, int, string, upstream.SetModeOptions) (*store.EgressSlot, error)
	} = (*upstreamServiceAdapter)(nil)
	_ server.IPService               = (*ipServiceAdapter)(nil)
	_ server.GatewayService          = (*gatewayServiceAdapter)(nil)
	_ server.ChainService            = (*chainServiceAdapter)(nil)
	_ server.NotifyTester            = (*notify.TelegramBot)(nil)
	_ clustersync.AgentClientFactory = (*reloadableAgentClientFactory)(nil)
	_ upstream.Repository            = (*upstreamRepoAdapter)(nil)
	_ metrics.SampleStore            = (*metricsStoreAdapter)(nil)
	_ metrics.AlertStore             = (*metricsStoreAdapter)(nil)
	_ notify.StatusProvider          = (*telegramStatusProvider)(nil)
	_ ipmgmt.CheckStore              = (*ipCheckStoreAdapter)(nil)
	_ ipmgmt.RotationStore           = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.RotationLister          = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.NodeUpdater             = (*ipNodeUpdaterAdapter)(nil)
	_ ipmgmt.ProviderResolver        = (*ipProviderResolverAdapter)(nil)
	_ ipmgmt.ClusterReconciler       = (*clustersync.ClusterSyncer)(nil)
)

// nodeControllerAdapter bridges ClusterSyncer to server.NodeController and exposes
// SyncUsersLive and EvictNodeClient so Admin API user/node mutations keep live Xray
// users synchronized and evict stale cached mTLS clients.
type nodeControllerAdapter struct {
	syncer *clustersync.ClusterSyncer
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

func (a *nodeControllerAdapter) SyncUsersLive(ctx context.Context) error {
	return a.syncer.SyncUsersLive(ctx)
}

func (a *nodeControllerAdapter) EvictNodeClient(addr string) {
	if a == nil || a.syncer == nil {
		return
	}
	a.syncer.EvictNodeClient(addr)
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

// upstreamRepoAdapter bridges internal/store.Store to internal/upstream.Repository.
type upstreamRepoAdapter struct {
	store *store.Store
}

func (r *upstreamRepoAdapter) GetSlot(ctx context.Context, slot int) (upstream.Slot, error) {
	es, err := r.store.GetEgressSlot(ctx, slot)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return upstream.Slot{}, upstream.ErrNotFound
		}
		return upstream.Slot{}, err
	}
	return storeToUpstreamSlot(*es), nil
}

func (r *upstreamRepoAdapter) UpsertSlot(ctx context.Context, s upstream.Slot) error {
	transitUUID := strings.TrimSpace(s.TransitUUID)
	label := strings.TrimSpace(s.Label)

	existing, gErr := r.store.GetEgressSlot(ctx, s.Slot)
	existed := gErr == nil
	if gErr != nil && !errors.Is(gErr, store.ErrNotFound) {
		return gErr
	}
	if existed && transitUUID == "" {
		transitUUID = existing.TransitUUID
	}
	if transitUUID == "" {
		u, err := generateUUIDv4()
		if err != nil {
			return err
		}
		transitUUID = u
	}
	if !existed && label == "" {
		if s.Slot == 0 {
			label = "Direct"
		} else {
			label = "Slot " + strconv.Itoa(s.Slot)
		}
	}

	if err := r.store.UpsertEgressSlot(ctx, &store.EgressSlot{
		Slot:             s.Slot,
		Mode:             s.Mode,
		ActiveUpstreamID: cloneInt64Ptr(s.ActiveUpstreamID),
		TransitUUID:      transitUUID,
		Label:            label,
		UpdatedAt:        s.UpdatedAt,
	}); err != nil {
		return err
	}
	return r.syncLegacyChainsForSlot(ctx, s)
}

func (r *upstreamRepoAdapter) syncLegacyChainsForSlot(ctx context.Context, s upstream.Slot) error {
	chains, err := r.store.ListChains(ctx)
	if err != nil {
		return err
	}
	if len(chains) == 0 {
		return nil
	}

	var exitNodeIDs map[int64]bool
	if s.Slot == 0 {
		nodes, err := r.store.ListNodes(ctx, store.NodeFilter{})
		if err != nil {
			return err
		}
		exitNodeIDs = make(map[int64]bool, len(nodes))
		for _, n := range nodes {
			if n.Role == xray.RoleExit {
				exitNodeIDs[n.ID] = true
			}
		}
	}

	var targets []*store.Chain
	for i := range chains {
		c := chains[i]
		if chainMatchesLegacySlot(c, s.Slot, exitNodeIDs) {
			cp := c
			targets = append(targets, &cp)
		}
	}
	if len(targets) == 0 {
		return nil
	}

	egressMode, gatewayID, err := r.resolveChainEgressForSlot(ctx, s)
	if err != nil {
		return err
	}
	for _, c := range targets {
		if c.EgressMode == egressMode && equalInt64Ptr(c.GatewayID, gatewayID) {
			continue
		}
		c.EgressMode = egressMode
		c.GatewayID = cloneInt64Ptr(gatewayID)
		if err := r.store.UpdateChain(ctx, c); err != nil {
			return fmt.Errorf("sync legacy slot %d chain %d: %w", s.Slot, c.ID, err)
		}
	}
	return nil
}

func chainMatchesLegacySlot(c store.Chain, slot int, exitNodeIDs map[int64]bool) bool {
	if c.LegacySlot != nil {
		return *c.LegacySlot == slot
	}
	return slot == 0 && len(c.Hops) == 1 && exitNodeIDs[c.Hops[0].NodeID]
}

func (r *upstreamRepoAdapter) resolveChainEgressForSlot(ctx context.Context, s upstream.Slot) (string, *int64, error) {
	switch s.Mode {
	case xray.SlotModeDirect:
		return xray.ChainModeDirect, nil, nil
	case xray.SlotModeBlackhole:
		return xray.ChainModeBlackhole, nil, nil
	case xray.SlotModeUpstream:
		if s.ActiveUpstreamID == nil || *s.ActiveUpstreamID <= 0 {
			return xray.ChainModeBlackhole, nil, nil
		}
		up, err := r.store.GetUpstreamByID(ctx, *s.ActiveUpstreamID)
		if err != nil {
			return "", nil, fmt.Errorf("sync legacy slot %d upstream %d: %w", s.Slot, *s.ActiveUpstreamID, err)
		}
		gwID, err := r.ensureExternalGatewayForUpstream(ctx, *up)
		if err != nil {
			return "", nil, err
		}
		return xray.ChainModeGateway, &gwID, nil
	default:
		return "", nil, fmt.Errorf("unsupported slot mode %q", s.Mode)
	}
}

func (r *upstreamRepoAdapter) ensureExternalGatewayForUpstream(ctx context.Context, up store.Upstream) (int64, error) {
	if gw, err := r.store.GetExternalGatewayByID(ctx, up.ID); err == nil {
		if gw.ConfigEnc == up.ConfigEnc && gw.Protocol == up.Protocol {
			return gw.ID, nil
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return 0, err
	}

	compatName := fmt.Sprintf("slot-%d-upstream-%d", up.Slot, up.ID)
	if id, found, err := r.findOrSyncCompatGateway(ctx, compatName, up, true); err != nil || found {
		return id, err
	}
	if id, found, err := r.findOrSyncCompatGateway(ctx, up.Name, up, false); err != nil || found {
		return id, err
	}

	gw := &store.ExternalGateway{
		Name:        compatName,
		Protocol:    up.Protocol,
		ConfigEnc:   up.ConfigEnc,
		SummaryJSON: up.SummaryJSON,
	}
	if err := r.store.CreateExternalGateway(ctx, gw); err != nil {
		return 0, err
	}
	return gw.ID, nil
}

func (r *upstreamRepoAdapter) findOrSyncCompatGateway(ctx context.Context, name string, up store.Upstream, syncIfChanged bool) (int64, bool, error) {
	gw, err := r.store.GetExternalGatewayByName(ctx, name)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if !syncIfChanged {
		if gw.ConfigEnc == up.ConfigEnc && gw.Protocol == up.Protocol {
			return gw.ID, true, nil
		}
		return 0, false, nil
	}
	if gw.ConfigEnc != up.ConfigEnc || gw.Protocol != up.Protocol || gw.SummaryJSON != up.SummaryJSON {
		gw.Protocol = up.Protocol
		gw.ConfigEnc = up.ConfigEnc
		gw.SummaryJSON = up.SummaryJSON
		if uErr := r.store.UpdateExternalGateway(ctx, gw); uErr != nil {
			return 0, false, uErr
		}
	}
	return gw.ID, true, nil
}

func equalInt64Ptr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (r *upstreamRepoAdapter) GetUpstream(ctx context.Context, id int64) (upstream.Upstream, error) {
	u, err := r.store.GetUpstreamByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return upstream.Upstream{}, upstream.ErrNotFound
		}
		return upstream.Upstream{}, err
	}
	return storeToUpstreamModel(*u), nil
}

func (r *upstreamRepoAdapter) CreateUpstream(ctx context.Context, u upstream.Upstream) (upstream.Upstream, error) {
	su := &store.Upstream{
		Slot:              u.Slot,
		Name:              u.Name,
		Protocol:          u.Protocol,
		ConfigEnc:         u.ConfigEnc,
		SummaryJSON:       u.SummaryJSON,
		LastProbeOK:       cloneBoolPtr(u.LastProbeOK),
		LastProbeEgressIP: u.LastProbeEgressIP,
		LastProbeAt:       cloneTimePtr(u.LastProbeAt),
		LastProbeError:    u.LastProbeError,
		CreatedAt:         u.CreatedAt,
	}
	if u.LastProbeRTTMs != nil {
		su.LastProbeRTTMs = *u.LastProbeRTTMs
	}
	if err := r.store.CreateUpstream(ctx, su); err != nil {
		return upstream.Upstream{}, err
	}
	return storeToUpstreamModel(*su), nil
}

func (r *upstreamRepoAdapter) UpdateUpstreamProbe(ctx context.Context, id int64, res upstream.ProbeResult) error {
	if err := r.store.UpdateUpstreamProbe(ctx, id, res.OK, res.RTTMs, res.EgressIP, res.ProbedAt, res.Error); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return upstream.ErrNotFound
		}
		return err
	}
	return nil
}

func (r *upstreamRepoAdapter) AppendHistory(ctx context.Context, entry upstream.HistoryEntry) (upstream.HistoryEntry, error) {
	sh := &store.UpstreamHistory{
		Slot:       entry.Slot,
		UpstreamID: cloneInt64Ptr(entry.UpstreamID),
		Mode:       entry.Mode,
		AppliedBy:  entry.AppliedBy,
		AppliedAt:  entry.AppliedAt,
	}
	if err := r.store.AppendUpstreamHistory(ctx, sh); err != nil {
		return upstream.HistoryEntry{}, err
	}
	return storeToUpstreamHistory(*sh), nil
}

func (r *upstreamRepoAdapter) ListHistory(ctx context.Context, slot int, limit int) ([]upstream.HistoryEntry, error) {
	rows, err := r.store.ListUpstreamHistory(ctx, slot, limit)
	if err != nil {
		return nil, err
	}
	out := make([]upstream.HistoryEntry, 0, len(rows))
	for _, h := range rows {
		out = append(out, storeToUpstreamHistory(h))
	}
	return out, nil
}

// upstreamServiceAdapter implements internal/server.UpstreamService backed by upstream.Manager.
type upstreamServiceAdapter struct {
	mgr   *upstream.Manager
	store *store.Store
	audit *auth.AuditLogger
}

func (s *upstreamServiceAdapter) CreateUpstream(ctx context.Context, actor string, slot int, name, rawInput string) (*store.Upstream, error) {
	created, err := s.mgr.Create(ctx, actor, slot, name, rawInput)
	if err != nil {
		return nil, err
	}
	return s.store.GetUpstreamByID(ctx, created.ID)
}

func (s *upstreamServiceAdapter) DeleteUpstream(ctx context.Context, actor string, slot int, upstreamID int64) error {
	u, err := s.store.GetUpstreamByID(ctx, upstreamID)
	if err != nil {
		return err
	}
	if u.Slot != slot {
		return upstream.ErrSlotMismatch
	}
	if es, err := s.store.GetEgressSlot(ctx, slot); err == nil {
		if es.ActiveUpstreamID != nil && *es.ActiveUpstreamID == upstreamID {
			return fmt.Errorf("%w: cannot delete active upstream", store.ErrConflict)
		}
	}
	if err := s.store.DeleteUpstream(ctx, upstreamID); err != nil {
		return err
	}
	if s.audit != nil {
		_ = s.audit.Record(ctx, actor, "upstream.delete", "upstream", strconv.FormatInt(upstreamID, 10), map[string]any{
			"slot": slot,
		})
	}
	return nil
}

func (s *upstreamServiceAdapter) ProbeUpstream(ctx context.Context, slot int, upstreamID int64, probeURL string) (upstream.ProbeResult, error) {
	return s.mgr.Probe(ctx, slot, upstreamID, probeURL)
}

func (s *upstreamServiceAdapter) ApplyUpstream(ctx context.Context, actor string, slot int, upstreamID int64, opts upstream.ApplyOptions) (*store.EgressSlot, error) {
	sl, err := s.mgr.Apply(ctx, actor, slot, upstreamID, opts)
	if err != nil {
		return nil, err
	}
	if stored, gErr := s.store.GetEgressSlot(ctx, slot); gErr == nil {
		return stored, nil
	}
	return upstreamToStoreSlot(sl), nil
}

func (s *upstreamServiceAdapter) SetSlotMode(ctx context.Context, actor string, slot int, mode string) (*store.EgressSlot, error) {
	return s.SetSlotModeWithOptions(ctx, actor, slot, mode, upstream.SetModeOptions{})
}

func (s *upstreamServiceAdapter) SetSlotModeWithOptions(ctx context.Context, actor string, slot int, mode string, opts upstream.SetModeOptions) (*store.EgressSlot, error) {
	sl, err := s.mgr.SetSlotModeWithOptions(ctx, actor, slot, mode, opts)
	if err != nil {
		return nil, err
	}
	if stored, gErr := s.store.GetEgressSlot(ctx, slot); gErr == nil {
		return stored, nil
	}
	return upstreamToStoreSlot(sl), nil
}

func (s *upstreamServiceAdapter) RollbackSlot(ctx context.Context, actor string, slot int) (*store.EgressSlot, error) {
	sl, err := s.mgr.Rollback(ctx, actor, slot)
	if err != nil {
		return nil, err
	}
	if stored, gErr := s.store.GetEgressSlot(ctx, slot); gErr == nil {
		return stored, nil
	}
	return upstreamToStoreSlot(sl), nil
}

// metricsStoreAdapter bridges internal/store.Store to metrics.SampleStore and metrics.AlertStore.
type metricsStoreAdapter struct {
	store *store.Store
}

func (m *metricsStoreAdapter) InsertSample(ctx context.Context, s metrics.Sample) error {
	return m.store.InsertMetricSample(ctx, &store.MetricSample{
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
	})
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
		State:      event.State,
		Value:      event.Value,
		Message:    event.Message,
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

// telegramStatusProvider supplies strictly read-only cluster status views for Telegram commands.
type telegramStatusProvider struct {
	store *store.Store
	now   func() time.Time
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
	firing, err := p.store.ListAlertEvents(ctx, metrics.AlertStateFiring, 1000)
	if err != nil {
		return notify.ClusterStatus{}, err
	}

	now := p.now().UTC()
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

	return notify.ClusterStatus{
		TotalNodes:   len(nodes),
		OnlineNodes:  online,
		XrayUpNodes:  xrayUp,
		ActiveUsers:  len(users),
		ActiveAlerts: len(firing),
		CheckedAt:    now.Unix(),
	}, nil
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
	return notify.NodeSummary{
		NodeID:       n.ID,
		Name:         n.Name,
		Role:         n.Role,
		Reachable:    reachable,
		XrayUp:       xrayUp,
		TransitOK:    reachable && xrayUp,
		IPHealthy:    p.isNodeIPHealthy(ctx, n),
		CPUPct:       sample.CPUPct,
		MemUsedPct:   calcMemUsedPct(sample, hasSample),
		DiskUsedPct:  sample.DiskUsedPct,
		ActiveUsers:  sample.ActiveUsers,
		LastSeenUnix: resolveNodeLastSeenUnix(n, sample, hasSample),
	}
}

func (p *telegramStatusProvider) isNodeIPHealthy(ctx context.Context, n store.Node) bool {
	checks, err := p.store.GetLatestIPChecks(ctx, n.ID)
	if err != nil || len(checks) == 0 {
		return true
	}
	for _, c := range checks {
		if matchesNodeActiveIP(n, c) && !c.OK {
			return false
		}
	}
	return true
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

// ipCheckStoreAdapter persists IP check results in SQLite.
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
		Role:       n.Role,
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

// ipProviderResolverAdapter loads and decrypts configured providers from SQLite,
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

	cfgMap := map[string]string{}
	if p.ConfigEnc != "" {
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
	opts := make([]ipmgmt.ProviderOption, 0, len(a.opts)+1)
	if a.httpClient != nil {
		opts = append(opts, ipmgmt.WithHTTPClient(a.httpClient))
	}
	opts = append(opts, a.opts...)
	if a.registry != nil {
		return a.registry.NewProviderContext(ctx, p.Kind, cfgMap, opts...)
	}
	return ipmgmt.NewProvider(p.Kind, cfgMap, opts...)
}

// ipServiceAdapter implements internal/server.IPService backed by ipmgmt.Monitor & RotationManager.
type ipServiceAdapter struct {
	store    *store.Store
	monitor  *ipmgmt.Monitor
	rotation *ipmgmt.RotationManager
	registry *ipmgmt.Registry
}

func (s *ipServiceAdapter) RunChecks(ctx context.Context, nodeID int64) ([]store.IPCheck, error) {
	var (
		results []ipmgmt.CheckResult
		err     error
	)
	if nodeID > 0 {
		n, gErr := s.store.GetNodeByID(ctx, nodeID)
		if gErr != nil {
			return nil, gErr
		}
		results, err = s.monitor.CheckNode(ctx, toMonitoredNode(*n, true))
	} else {
		nodes, lErr := s.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
		if lErr != nil {
			return nil, lErr
		}
		monitored := make([]ipmgmt.MonitoredNode, 0, len(nodes))
		for _, n := range nodes {
			monitored = append(monitored, toMonitoredNode(n, false))
		}
		results, err = s.monitor.RunOnce(ctx, monitored)
	}
	if err != nil {
		return nil, err
	}

	latestByNode := make(map[int64][]store.IPCheck)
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
			if latest, lErr := s.store.GetLatestIPChecks(ctx, res.NodeID); lErr == nil {
				cached = latest
			}
			latestByNode[res.NodeID] = cached
		}
		for _, c := range cached {
			if c.IP == row.IP && c.Family == row.Family {
				row.ID = c.ID
				break
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *ipServiceAdapter) PlanRotation(ctx context.Context, actor string, req server.PlanRotationRequest) (*store.IPRotation, error) {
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
	case ipmgmt.ProviderKindHetzner, ipmgmt.ProviderKindSprintbox:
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
	res, err := s.rotation.Gate(ctx, actor, rotationID)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*res.Rotation), nil
}

func (s *ipServiceAdapter) CutoverRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
	rot, err := s.rotation.Cutover(ctx, actor, rotationID)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*rot), nil
}

func (s *ipServiceAdapter) VerifyRotation(ctx context.Context, actor string, rotationID int64) (*store.IPRotation, error) {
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

func ensureDefaultEgressSlot(ctx context.Context, st *store.Store, now time.Time) error {
	if _, err := st.GetEgressSlot(ctx, 0); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("waygated: check egress slot 0: %w", err)
	}
	tuuid, err := generateUUIDv4()
	if err != nil {
		return err
	}
	if err := st.UpsertEgressSlot(ctx, &store.EgressSlot{
		Slot:        0,
		Mode:        xray.SlotModeDirect,
		TransitUUID: tuuid,
		Label:       "Direct",
		UpdatedAt:   now.UTC(),
	}); err != nil {
		return fmt.Errorf("waygated: seed default egress slot 0: %w", err)
	}
	return nil
}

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
	events, err := st.ListAlertEvents(ctx, metrics.AlertStateFiring, 1000)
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
		nodeName := ""
		if ev.NodeID != nil {
			nodeName = nodeNameByID[*ev.NodeID]
		}
		out = append(out, metrics.AlertEvent{
			ID:         ev.ID,
			RuleID:     ev.RuleID,
			RuleName:   rule.Name,
			NodeID:     cloneInt64Ptr(ev.NodeID),
			NodeName:   nodeName,
			State:      ev.State,
			Severity:   rule.Severity,
			Value:      ev.Value,
			Message:    ev.Message,
			FiredAt:    ev.FiredAt,
			ResolvedAt: cloneTimePtr(ev.ResolvedAt),
		})
	}
	return out, nil
}

func matchesNodeActiveIP(n store.Node, check store.IPCheck) bool {
	checkAddr, err := netip.ParseAddr(strings.TrimSpace(check.IP))
	if err != nil || !checkAddr.IsValid() || checkAddr.Zone() != "" {
		return false
	}
	checkAddr = checkAddr.Unmap()

	switch strings.ToLower(strings.TrimSpace(check.Family)) {
	case ipmgmt.FamilyIPv4:
		nodeAddr, err := netip.ParseAddr(strings.TrimSpace(n.PublicIPv4))
		return err == nil && nodeAddr.IsValid() && nodeAddr.Zone() == "" && checkAddr == nodeAddr.Unmap()
	case ipmgmt.FamilyIPv6:
		nodeAddr, err := netip.ParseAddr(strings.TrimSpace(n.PublicIPv6))
		return err == nil && nodeAddr.IsValid() && nodeAddr.Zone() == "" && checkAddr == nodeAddr.Unmap()
	default:
		return false
	}
}

func latestNodeMetricSample(ctx context.Context, st *store.Store, nodeID int64) (store.MetricSample, bool) {
	sample, err := st.GetLatestMetricSample(ctx, nodeID)
	if err != nil || sample == nil {
		return store.MetricSample{}, false
	}
	return *sample, true
}

func toMonitoredNode(n store.Node, forceEnabled bool) ipmgmt.MonitoredNode {
	enabled := n.Enabled
	if forceEnabled {
		enabled = true
	}
	return ipmgmt.MonitoredNode{
		ID:         n.ID,
		Name:       n.Name,
		PublicIPv4: n.PublicIPv4,
		PublicIPv6: n.PublicIPv6,
		Port:       ipmgmt.DefaultProbePort,
		SNI:        n.RealitySNI,
		Enabled:    enabled,
	}
}

func storeToUpstreamSlot(es store.EgressSlot) upstream.Slot {
	return upstream.Slot{
		Slot:             es.Slot,
		Mode:             es.Mode,
		ActiveUpstreamID: cloneInt64Ptr(es.ActiveUpstreamID),
		TransitUUID:      es.TransitUUID,
		Label:            es.Label,
		UpdatedAt:        es.UpdatedAt,
	}
}

func upstreamToStoreSlot(s upstream.Slot) *store.EgressSlot {
	return &store.EgressSlot{
		Slot:             s.Slot,
		Mode:             s.Mode,
		ActiveUpstreamID: cloneInt64Ptr(s.ActiveUpstreamID),
		TransitUUID:      s.TransitUUID,
		Label:            s.Label,
		UpdatedAt:        s.UpdatedAt,
	}
}

func storeToUpstreamModel(u store.Upstream) upstream.Upstream {
	var summary upstream.Summary
	if u.SummaryJSON != "" {
		_ = json.Unmarshal([]byte(u.SummaryJSON), &summary)
	}
	var rttPtr *int64
	if u.LastProbeAt != nil {
		v := u.LastProbeRTTMs
		rttPtr = &v
	}
	return upstream.Upstream{
		ID:                u.ID,
		Slot:              u.Slot,
		Name:              u.Name,
		Protocol:          u.Protocol,
		ConfigEnc:         u.ConfigEnc,
		Summary:           summary,
		SummaryJSON:       u.SummaryJSON,
		LastProbeOK:       cloneBoolPtr(u.LastProbeOK),
		LastProbeRTTMs:    rttPtr,
		LastProbeEgressIP: u.LastProbeEgressIP,
		LastProbeAt:       cloneTimePtr(u.LastProbeAt),
		LastProbeError:    u.LastProbeError,
		CreatedAt:         u.CreatedAt,
	}
}

func storeToUpstreamHistory(h store.UpstreamHistory) upstream.HistoryEntry {
	return upstream.HistoryEntry{
		ID:         h.ID,
		Slot:       h.Slot,
		UpstreamID: cloneInt64Ptr(h.UpstreamID),
		Mode:       h.Mode,
		AppliedBy:  h.AppliedBy,
		AppliedAt:  h.AppliedAt,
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

func cloneBoolPtr(p *bool) *bool {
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
