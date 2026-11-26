package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
)

var (
	errPKINotInitialized = errors.New("waygated: mTLS PKI is not initialized; run 'waygated pki init'")

	_ server.NodeController    = (*clustersync.ClusterSyncer)(nil)
	_ server.SubPreviewer      = (*subPreviewerAdapter)(nil)
	_ server.UpstreamService   = (*upstreamServiceAdapter)(nil)
	_ server.IPService         = (*ipServiceAdapter)(nil)
	_ upstream.Repository      = (*upstreamRepoAdapter)(nil)
	_ metrics.SampleStore      = (*metricsStoreAdapter)(nil)
	_ metrics.AlertStore       = (*metricsStoreAdapter)(nil)
	_ notify.StatusProvider    = (*telegramStatusProvider)(nil)
	_ ipmgmt.CheckStore        = (*ipCheckStoreAdapter)(nil)
	_ ipmgmt.RotationStore     = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.NodeUpdater       = (*ipNodeUpdaterAdapter)(nil)
	_ ipmgmt.ProviderResolver  = (*ipProviderResolverAdapter)(nil)
	_ ipmgmt.ClusterReconciler = (*clustersync.ClusterSyncer)(nil)
)

// uninitializedPKIClientFactory fails closed on agent RPCs when PKI files have not
// been generated yet, while allowing waygated serve to boot for initial onboarding.
type uninitializedPKIClientFactory struct{}

func (uninitializedPKIClientFactory) ClientForNode(_ store.Node) (clustersync.AgentClient, error) {
	return nil, errPKINotInitialized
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
	if transitUUID == "" || label == "" {
		if existing, err := r.store.GetEgressSlot(ctx, s.Slot); err == nil {
			if transitUUID == "" {
				transitUUID = existing.TransitUUID
			}
			if label == "" {
				label = existing.Label
			}
		}
	}
	if transitUUID == "" {
		u, err := generateUUIDv4()
		if err != nil {
			return err
		}
		transitUUID = u
	}
	if label == "" {
		if s.Slot == 0 {
			label = "Direct"
		} else {
			label = "Slot " + strconv.Itoa(s.Slot)
		}
	}

	return r.store.UpsertEgressSlot(ctx, &store.EgressSlot{
		Slot:             s.Slot,
		Mode:             s.Mode,
		ActiveUpstreamID: cloneInt64Ptr(s.ActiveUpstreamID),
		TransitUUID:      transitUUID,
		Label:            label,
		UpdatedAt:        s.UpdatedAt,
	})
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
	now   func() time.Time
}

func (s *upstreamServiceAdapter) CreateUpstream(ctx context.Context, actor string, slot int, name, rawInput string) (*store.Upstream, error) {
	created, err := s.mgr.Create(ctx, actor, slot, name, rawInput)
	if err != nil {
		return nil, err
	}
	// Ensure an egress_slots row exists in fail-closed blackhole mode so initial Apply
	// has a stable transit_uuid and records a blackhole baseline for one-click Rollback.
	if _, err := s.store.GetEgressSlot(ctx, slot); errors.Is(err, store.ErrNotFound) {
		tuuid, uErr := generateUUIDv4()
		if uErr != nil {
			return nil, uErr
		}
		if err := s.store.UpsertEgressSlot(ctx, &store.EgressSlot{
			Slot:        slot,
			Mode:        upstream.SlotModeBlackhole,
			TransitUUID: tuuid,
			Label:       "Slot " + strconv.Itoa(slot),
			UpdatedAt:   s.now().UTC(),
		}); err != nil {
			return nil, fmt.Errorf("waygated: seed egress slot %d: %w", slot, err)
		}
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
	sl, err := s.mgr.SetSlotMode(ctx, actor, slot, mode)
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
		sample, hasSample := latestNodeMetricSample(ctx, p.store, n.ID, now)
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
	now := p.now().UTC()
	out := make([]notify.NodeSummary, 0, len(nodes))
	for _, n := range nodes {
		sample, hasSample := latestNodeMetricSample(ctx, p.store, n.ID, now)
		ipHealthy := true
		if checks, cErr := p.store.GetLatestIPChecks(ctx, n.ID); cErr == nil && len(checks) > 0 {
			for _, c := range checks {
				if !matchesNodeActiveIP(n, c) {
					continue
				}
				if !c.OK {
					ipHealthy = false
					break
				}
			}
		}

		var memPct float64
		if hasSample && sample.MemTotalBytes > 0 {
			memPct = (float64(sample.MemUsedBytes) / float64(sample.MemTotalBytes)) * 100.0
			if memPct < 0 {
				memPct = 0
			} else if memPct > 100 {
				memPct = 100
			}
		}

		var lastSeenUnix int64
		if n.LastSeenAt != nil {
			lastSeenUnix = n.LastSeenAt.UTC().Unix()
		} else if hasSample {
			lastSeenUnix = sample.TS
		}

		reachable := (n.LastSeenAt != nil || hasSample) && (n.LastError == "" || (hasSample && sample.XrayUp))
		xrayUp := hasSample && sample.XrayUp
		out = append(out, notify.NodeSummary{
			NodeID:       n.ID,
			Name:         n.Name,
			Role:         n.Role,
			Reachable:    reachable,
			XrayUp:       xrayUp,
			TransitOK:    reachable && xrayUp,
			IPHealthy:    ipHealthy,
			CPUPct:       sample.CPUPct,
			MemUsedPct:   memPct,
			DiskUsedPct:  sample.DiskUsedPct,
			ActiveUsers:  sample.ActiveUsers,
			LastSeenUnix: lastSeenUnix,
		})
	}
	return out, nil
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

// ipNodeUpdaterAdapter bridges store.Store to ipmgmt.NodeUpdater.
type ipNodeUpdaterAdapter struct {
	store *store.Store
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
	if err := a.store.UpdateNodeIPs(ctx, nodeID, ipv4, ipv6); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ipmgmt.ErrNotFound
		}
		return err
	}
	return nil
}

// ipProviderResolverAdapter loads and decrypts configured providers from SQLite.
type ipProviderResolverAdapter struct {
	store *store.Store
	box   *crypto.Box
	opts  []ipmgmt.ProviderOption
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
	return ipmgmt.NewProvider(p.Kind, cfgMap, a.opts...)
}

// ipServiceAdapter implements internal/server.IPService backed by ipmgmt.Monitor & RotationManager.
type ipServiceAdapter struct {
	store    *store.Store
	monitor  *ipmgmt.Monitor
	rotation *ipmgmt.RotationManager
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
		NodeID:     req.NodeID,
		ProviderID: cloneInt64Ptr(req.ProviderID),
		NewIPv4:    strings.TrimSpace(req.NewIPv4),
		NewIPv6:    strings.TrimSpace(req.NewIPv6),
	}

	if req.ProviderID != nil {
		prov, err := s.store.GetProviderByID(ctx, *req.ProviderID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, ipmgmt.ErrNotFound
			}
			return nil, err
		}
		switch prov.Kind {
		case ipmgmt.ProviderKindCloudflare:
			// Cloudflare is a DNS provider; keep IP allocation manual and attach DNS updates.
			planReq.DNSProviderID = cloneInt64Ptr(req.ProviderID)
			planReq.ProviderID = nil
		case ipmgmt.ProviderKindHetzner, ipmgmt.ProviderKindSprintbox:
			if planReq.NewIPv4 == "" && planReq.NewIPv6 == "" {
				node, err := s.store.GetNodeByID(ctx, req.NodeID)
				if err != nil {
					if errors.Is(err, store.ErrNotFound) {
						return nil, ipmgmt.ErrNotFound
					}
					return nil, err
				}
				planReq.AllocateIPv4 = strings.TrimSpace(node.PublicIPv4) != ""
				planReq.AllocateIPv6 = strings.TrimSpace(node.PublicIPv6) != ""
				if !planReq.AllocateIPv4 && !planReq.AllocateIPv6 {
					planReq.AllocateIPv4 = true
				}
			}
		}
	}

	domain := strings.TrimSpace(req.Domain)
	if domain != "" {
		if planReq.DNSProviderID == nil {
			if providers, err := s.store.ListProviders(ctx); err == nil {
				for _, p := range providers {
					if p.Kind == ipmgmt.ProviderKindCloudflare {
						id := p.ID
						planReq.DNSProviderID = &id
						break
					}
				}
			}
		}
		if planReq.DNSProviderID != nil {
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
		} else {
			planReq.ProbeSNI = domain
		}
	}

	rot, err := s.rotation.Plan(ctx, actor, planReq)
	if err != nil {
		return nil, err
	}
	return ipmgmtToStoreRotation(*rot), nil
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
	return ipmgmtToStoreRotation(*rot), nil
}

// adminHTTPMiddleware wraps the Admin/UI server to enforce SecureCookies policy and
// push live Xray user changes via ClusterSyncer.SyncUsersLive immediately after
// committed Admin API user mutations (create, patch, delete).
type adminHTTPMiddleware struct {
	next          http.Handler
	syncer        *clustersync.ClusterSyncer
	syncTimeout   time.Duration
	secureCookies string
	logger        *slog.Logger
}

func (m *adminHTTPMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	outWriter := w
	if m.secureCookies == "always" || m.secureCookies == "never" {
		outWriter = &cookiePolicyWriter{ResponseWriter: w, mode: m.secureCookies}
	}

	if m.syncer == nil || !isLiveUserMutationRoute(r.Method, r.URL.Path) {
		m.next.ServeHTTP(outWriter, r)
		return
	}

	rec := newBufferedResponseWriter()
	m.next.ServeHTTP(rec, r)

	if rec.status == http.StatusOK || rec.status == http.StatusCreated {
		timeout := m.syncTimeout
		if timeout <= 0 {
			timeout = 10 * time.Second
		}
		syncCtx, cancel := context.WithTimeout(r.Context(), timeout)
		if err := m.syncer.SyncUsersLive(syncCtx); err != nil && m.logger != nil {
			m.logger.Warn("live user sync after user mutation reported errors", "method", r.Method, "error", err.Error())
		}
		cancel()
	}

	rec.flushTo(outWriter)
}

func isLiveUserMutationRoute(method, path string) bool {
	if method == http.MethodPost && path == "/api/v1/users" {
		return true
	}
	if method == http.MethodPatch || method == http.MethodDelete {
		const prefix = "/api/v1/users/"
		if strings.HasPrefix(path, prefix) {
			rest := path[len(prefix):]
			return rest != "" && !strings.Contains(rest, "/")
		}
	}
	return false
}

type bufferedResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newBufferedResponseWriter() *bufferedResponseWriter {
	return &bufferedResponseWriter{
		header: make(http.Header),
		status: http.StatusOK,
	}
}

func (b *bufferedResponseWriter) Header() http.Header {
	return b.header
}

func (b *bufferedResponseWriter) WriteHeader(code int) {
	b.status = code
}

func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	return b.body.Write(p)
}

func (b *bufferedResponseWriter) flushTo(dst http.ResponseWriter) {
	for k, vals := range b.header {
		for _, v := range vals {
			dst.Header().Add(k, v)
		}
	}
	dst.WriteHeader(b.status)
	_, _ = dst.Write(b.body.Bytes())
}

type cookiePolicyWriter struct {
	http.ResponseWriter
	mode        string
	wroteHeader bool
}

func (c *cookiePolicyWriter) WriteHeader(code int) {
	if !c.wroteHeader {
		c.rewriteCookies()
		c.wroteHeader = true
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *cookiePolicyWriter) Write(p []byte) (int, error) {
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	return c.ResponseWriter.Write(p)
}

func (c *cookiePolicyWriter) rewriteCookies() {
	cookies := c.Header().Values("Set-Cookie")
	if len(cookies) == 0 {
		return
	}
	c.Header().Del("Set-Cookie")
	for _, raw := range cookies {
		parts := strings.Split(raw, ";")
		switch c.mode {
		case "always":
			hasSecure := false
			for _, part := range parts {
				if strings.EqualFold(strings.TrimSpace(part), "secure") {
					hasSecure = true
					break
				}
			}
			if !hasSecure {
				raw += "; Secure"
			}
		case "never":
			kept := make([]string, 0, len(parts))
			for _, part := range parts {
				if strings.EqualFold(strings.TrimSpace(part), "secure") {
					continue
				}
				kept = append(kept, part)
			}
			raw = strings.Join(kept, ";")
		}
		c.Header().Add("Set-Cookie", raw)
	}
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
	ip := strings.TrimSpace(check.IP)
	if ip == "" {
		return false
	}
	if check.Family == ipmgmt.FamilyIPv4 && strings.TrimSpace(n.PublicIPv4) != "" && ip == strings.TrimSpace(n.PublicIPv4) {
		return true
	}
	if check.Family == ipmgmt.FamilyIPv6 && strings.TrimSpace(n.PublicIPv6) != "" && ip == strings.TrimSpace(n.PublicIPv6) {
		return true
	}
	return false
}

type latestMetricSampleGetter interface {
	GetLatestMetricSample(ctx context.Context, nodeID int64) (*store.MetricSample, error)
}

func latestNodeMetricSample(ctx context.Context, st *store.Store, nodeID int64, now time.Time) (store.MetricSample, bool) {
	if getter, ok := any(st).(latestMetricSampleGetter); ok {
		sample, err := getter.GetLatestMetricSample(ctx, nodeID)
		if err == nil && sample != nil {
			return *sample, true
		}
		return store.MetricSample{}, false
	}
	toTS := now.Unix() + 60
	for _, lookback := range []time.Duration{time.Hour, 24 * time.Hour, 15 * 24 * time.Hour} {
		fromTS := now.Add(-lookback).Unix()
		if fromTS < 0 {
			fromTS = 0
		}
		samples, err := st.ListMetricSamples(ctx, nodeID, fromTS, toTS)
		if err == nil && len(samples) > 0 {
			return samples[len(samples)-1], true
		}
	}
	return store.MetricSample{}, false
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
