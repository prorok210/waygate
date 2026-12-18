package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

const tgChainRevertTimeout = 10 * time.Second

var _ notify.ControlProvider = (*telegramControlProvider)(nil)

func (a *App) wireTelegramControl() {
	if a == nil || a.telegramMgr == nil {
		return
	}
	var audit *auth.AuditLogger
	if a.authMgr != nil {
		audit = a.authMgr.Audit()
	}
	a.telegramMgr.SetControlProvider(&telegramControlProvider{
		store:            a.store,
		syncer:           a.syncer,
		settings:         a.settingsMgr,
		audit:            audit,
		latestSnapshot:   a.latestNodeSnapshot,
		reconcileMu:      a.sharedReconcileMu(),
		onChainsChanged:  a.reconcileIPMonitorTargets,
		onPendingChanged: a.publishClusterPending,
		now:              a.clock,
	})
}

type telegramControlProvider struct {
	store            *store.Store
	syncer           *clustersync.ClusterSyncer
	settings         *server.RuntimeSettingsManager
	audit            *auth.AuditLogger
	latestSnapshot   func(nodeID int64) (metrics.NodeSnapshot, bool)
	reconcileMu      *sync.Mutex
	onChainsChanged  func(context.Context)
	onPendingChanged func()
	now              func() time.Time
}

func (p *telegramControlProvider) notifyPendingChanged() {
	if p != nil && p.onPendingChanged != nil {
		p.onPendingChanged()
	}
}

func (p *telegramControlProvider) notifyChainsChanged(ctx context.Context) {
	if p == nil || p.onChainsChanged == nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tgChainRevertTimeout)
	defer cancel()
	p.onChainsChanged(notifyCtx)
}

func (p *telegramControlProvider) ClusterOverview(ctx context.Context) (notify.ClusterOverview, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return notify.ClusterOverview{}, err
	}
	users, err := p.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		return notify.ClusterOverview{}, err
	}
	subs, err := p.store.ListSubscriptions(ctx, store.SubscriptionFilter{})
	if err != nil {
		return notify.ClusterOverview{}, err
	}
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return notify.ClusterOverview{}, err
	}
	firing, err := p.store.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000)
	if err != nil {
		return notify.ClusterOverview{}, err
	}

	online, xrayUp := p.countNodeHealth(ctx, nodes)
	activeUsers := countActiveUsers(users)
	activeSubs := countActiveSubscriptions(subs)
	enabledChains := countEnabledChains(chains)

	return notify.ClusterOverview{
		TotalNodes:          len(nodes),
		OnlineNodes:         online,
		XrayUpNodes:         xrayUp,
		TotalUsers:          len(users),
		ActiveUsers:         activeUsers,
		TotalSubscriptions:  len(subs),
		ActiveSubscriptions: activeSubs,
		TotalChains:         len(chains),
		EnabledChains:       enabledChains,
		ActiveAlerts:        len(firing),
		CheckedAt:           p.currentTime().Unix(),
	}, nil
}

func (p *telegramControlProvider) ListNodes(ctx context.Context) ([]notify.NodeSummary, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	out := make([]notify.NodeSummary, 0, len(nodes))
	for _, n := range nodes {
		sample, hasSample := tgLatestNodeMetricSample(ctx, p.store, n.ID)
		out = append(out, p.toNodeSummary(ctx, n, sample, hasSample))
	}
	return out, nil
}

func (p *telegramControlProvider) NodeDetail(ctx context.Context, nodeID int64) (notify.NodeDetail, error) {
	n, err := p.store.GetNodeByID(ctx, nodeID)
	if err != nil {
		return notify.NodeDetail{}, err
	}
	sample, hasSample := tgLatestNodeMetricSample(ctx, p.store, n.ID)
	summary := p.toNodeSummary(ctx, *n, sample, hasSample)
	_, _, transitDetail := resolveLiveNodeTransitStatus(n.ID, summary.Reachable, summary.XrayUp, p.latestSnapshot)

	checks, _ := p.store.GetLatestIPChecks(ctx, n.ID)
	ipChecks := make([]notify.NodeIPCheck, 0, len(checks))
	for _, c := range checks {
		ipChecks = append(ipChecks, notify.NodeIPCheck{
			IP:     c.IP,
			Family: c.Family,
			OK:     c.OK,
			RTTMs:  c.RTTMs,
			Detail: c.Detail,
		})
	}

	return notify.NodeDetail{
		Summary:         summary,
		Enabled:         n.Enabled,
		PublicIPv4:      n.PublicIPv4,
		PublicIPv6:      n.PublicIPv6,
		PublicDomain:    n.PublicDomain,
		WGIP:            n.WGIP,
		LastXrayVersion: n.LastXrayVersion,
		LastError:       n.LastError,
		TransitDetail:   transitDetail,
		NetRxBps:        tgClampInt64Uint64(sample.NetRxBps),
		NetTxBps:        tgClampInt64Uint64(sample.NetTxBps),
		Load1:           sample.Load1,
		IPChecks:        ipChecks,
	}, nil
}

func (p *telegramControlProvider) NodeTimeseries(ctx context.Context, nodeID int64, rng metrics.TimeseriesRange) ([]metrics.AggregatedPoint, error) {
	if _, err := p.store.GetNodeByID(ctx, nodeID); err != nil {
		return nil, err
	}
	dur, err := rng.Duration()
	if err != nil {
		return nil, err
	}
	bucketSec, err := rng.BucketSeconds()
	if err != nil {
		return nil, err
	}
	now := p.currentTime()
	toTS := now.Unix()
	fromTS := now.Add(-dur).Unix()

	rows, err := p.store.QueryAggregatedMetrics(ctx, nodeID, fromTS, toTS, bucketSec)
	if err != nil {
		return nil, err
	}
	pts := make([]metrics.AggregatedPoint, 0, len(rows))
	for _, r := range rows {
		memUsed := tgClampInt64Uint64(r.AvgMemUsedBytes)
		memTotal := tgClampInt64Uint64(r.MaxMemTotalBytes)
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
			NetRxBps:      tgClampInt64Uint64(r.AvgNetRxBps),
			NetTxBps:      tgClampInt64Uint64(r.AvgNetTxBps),
			DiskUsedPct:   r.AvgDiskUsedPct,
			Load1:         r.AvgLoad1,
			XrayUpRatio:   r.XrayUpRatio,
			ActiveUsers:   r.MaxActiveUsers,
		})
	}
	return pts, nil
}

func (p *telegramControlProvider) ListUsers(ctx context.Context, offset, limit int) ([]notify.UserSummary, int, error) {
	all, err := p.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		return nil, 0, err
	}
	total := len(all)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []notify.UserSummary{}, total, nil
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	out := make([]notify.UserSummary, 0, end-offset)
	for _, u := range all[offset:end] {
		out = append(out, toNotifyUserSummary(u))
	}
	return out, total, nil
}

func (p *telegramControlProvider) UserDetail(ctx context.Context, userID int64) (notify.UserDetail, error) {
	u, err := p.store.GetUserByID(ctx, userID)
	if err != nil {
		return notify.UserDetail{}, err
	}
	subs, err := p.store.ListSubscriptions(ctx, store.SubscriptionFilter{UserID: &userID})
	if err != nil {
		return notify.UserDetail{}, err
	}

	var activeCount int
	var totalUsed, totalLimit int64
	subSummaries := make([]notify.SubscriptionSummary, 0, len(subs))
	for _, s := range subs {
		if s.Status == xray.UserStatusActive {
			activeCount++
		}
		totalUsed += s.TrafficUsedBytes
		totalLimit += s.TrafficLimitBytes
		subSummaries = append(subSummaries, toNotifySubscriptionSummary(s))
	}

	return notify.UserDetail{
		User: notify.UserSummary{
			ID:                       u.ID,
			Username:                 u.Username,
			DisplayName:              u.DisplayName,
			Status:                   u.Status,
			SubscriptionsCount:       len(subs),
			ActiveSubscriptionsCount: activeCount,
			TotalTrafficUsedBytes:    totalUsed,
			TotalTrafficLimitBytes:   totalLimit,
		},
		Subscriptions: subSummaries,
	}, nil
}

func (p *telegramControlProvider) SubscriptionDetail(ctx context.Context, subID int64) (notify.SubscriptionDetail, error) {
	subRec, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	return p.buildSubscriptionDetail(ctx, subRec)
}

func (p *telegramControlProvider) ToggleSubscription(ctx context.Context, actor notify.TelegramActor, subID int64) (notify.SubscriptionDetail, error) {
	subRec, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	prevStatus := subRec.Status
	switch subRec.Status {
	case xray.UserStatusActive:
		subRec.Status = xray.UserStatusDisabled
	case xray.UserStatusDisabled:
		subRec.Status = xray.UserStatusActive
	default:
		return notify.SubscriptionDetail{}, fmt.Errorf("cannot toggle subscription in status %q", subRec.Status)
	}
	if err := p.store.UpdateSubscription(ctx, subRec); err != nil {
		return notify.SubscriptionDetail{}, err
	}

	liveSyncOK := p.trySyncUsersLive(ctx)
	p.recordAudit(ctx, actor, "subscription.update", "subscription", strconv.FormatInt(subID, 10), map[string]any{
		"user_id":         subRec.UserID,
		"xray_email":      subRec.XrayEmail,
		"previous_status": prevStatus,
		"status":          subRec.Status,
		"live_sync_ok":    liveSyncOK,
	})
	updated, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	return p.buildSubscriptionDetail(ctx, updated)
}

func (p *telegramControlProvider) ResetSubscriptionTraffic(ctx context.Context, actor notify.TelegramActor, subID int64) (notify.SubscriptionDetail, error) {
	subRec, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	now := p.currentTime()
	prevUsed := subRec.TrafficUsedBytes
	prevStatus := subRec.Status
	subRec.TrafficUsedBytes = 0
	subRec.LastResetAt = &now
	if subRec.Status == xray.UserStatusLimited && (subRec.ExpireAt == nil || now.Before(subRec.ExpireAt.UTC())) {
		subRec.Status = xray.UserStatusActive
	}
	if err := p.store.UpdateSubscription(ctx, subRec); err != nil {
		return notify.SubscriptionDetail{}, err
	}

	liveSyncOK := true
	if subRec.Status == xray.UserStatusActive && subRec.UserStatus == xray.UserStatusActive {
		liveSyncOK = p.trySyncUsersLive(ctx)
	}
	p.recordAudit(ctx, actor, "subscription.reset_traffic", "subscription", strconv.FormatInt(subID, 10), map[string]any{
		"user_id":             subRec.UserID,
		"xray_email":          subRec.XrayEmail,
		"previous_used_bytes": prevUsed,
		"previous_status":     prevStatus,
		"status":              subRec.Status,
		"live_sync_ok":        liveSyncOK,
	})
	updated, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	return p.buildSubscriptionDetail(ctx, updated)
}

func (p *telegramControlProvider) RotateSubscriptionToken(ctx context.Context, actor notify.TelegramActor, subID int64) (notify.SubscriptionDetail, error) {
	subRec, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	newToken, err := crypto.RandomToken(16)
	if err != nil {
		return notify.SubscriptionDetail{}, fmt.Errorf("generate subscription token: %w", err)
	}
	if err := p.store.RotateSubscriptionToken(ctx, subID, newToken); err != nil {
		return notify.SubscriptionDetail{}, err
	}
	p.recordAudit(ctx, actor, "subscription.rotate_token", "subscription", strconv.FormatInt(subID, 10), map[string]any{
		"user_id":    subRec.UserID,
		"xray_email": subRec.XrayEmail,
	})
	updated, err := p.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	return p.buildSubscriptionDetail(ctx, updated)
}

func (p *telegramControlProvider) TrafficSummary(ctx context.Context) (notify.TrafficSummary, error) {
	users, err := p.store.ListUsers(ctx, store.UserFilter{})
	if err != nil {
		return notify.TrafficSummary{}, err
	}
	sort.Slice(users, func(i, j int) bool {
		if users[i].TotalTrafficUsedBytes != users[j].TotalTrafficUsedBytes {
			return users[i].TotalTrafficUsedBytes > users[j].TotalTrafficUsedBytes
		}
		return users[i].Username < users[j].Username
	})

	var totalUsed, totalLimit int64
	items := make([]notify.TrafficBarItem, 0, len(users))
	for _, u := range users {
		totalUsed += u.TotalTrafficUsedBytes
		totalLimit += u.TotalTrafficLimitBytes
		items = append(items, notify.TrafficBarItem{
			Label:      u.Username,
			UsedBytes:  u.TotalTrafficUsedBytes,
			LimitBytes: u.TotalTrafficLimitBytes,
		})
	}
	return notify.TrafficSummary{
		Title:           "Cluster Traffic by User",
		Items:           items,
		TotalUsedBytes:  totalUsed,
		TotalLimitBytes: totalLimit,
	}, nil
}

func (p *telegramControlProvider) ListChains(ctx context.Context) ([]notify.ChainSummary, error) {
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]notify.ChainSummary, 0, len(chains))
	for _, c := range chains {
		out = append(out, notify.ChainSummary{
			ID:         c.ID,
			Name:       c.Name,
			Label:      c.Label,
			EntryPort:  c.EntryPort,
			EgressMode: c.EgressMode,
			Enabled:    c.Enabled,
			HopCount:   len(c.Hops),
		})
	}
	return out, nil
}

func (p *telegramControlProvider) ChainDetail(ctx context.Context, chainID int64) (notify.ChainDetail, error) {
	ch, err := p.store.GetChainByID(ctx, chainID)
	if err != nil {
		return notify.ChainDetail{}, err
	}
	return p.buildChainDetail(ctx, ch)
}

func (p *telegramControlProvider) ToggleChain(ctx context.Context, actor notify.TelegramActor, chainID int64) (notify.ChainDetail, error) {
	if p.reconcileMu != nil {
		p.reconcileMu.Lock()
		defer p.reconcileMu.Unlock()
	}

	prev, err := p.store.GetChainByID(ctx, chainID)
	if err != nil {
		return notify.ChainDetail{}, err
	}
	next := *prev
	next.Hops = append([]store.ChainHop(nil), prev.Hops...)
	next.Enabled = !prev.Enabled

	if next.Enabled && next.EgressMode != xray.ChainModeBlackhole {
		if err := p.validateEnabledChainGraph(ctx, next); err != nil {
			return notify.ChainDetail{}, err
		}
	}

	if err := p.store.UpdateChain(ctx, &next); err != nil {
		return notify.ChainDetail{}, err
	}
	if (prev.Enabled || next.Enabled) && p.syncer != nil {
		if err := p.syncer.ValidateCluster(ctx); err != nil {
			if rbErr := p.rollbackChain(ctx, prev); rbErr != nil {
				p.notifyChainsChanged(ctx)
				return notify.ChainDetail{}, fmt.Errorf("chain validation failed (%w) and rollback failed (%w)", err, rbErr)
			}
			return notify.ChainDetail{}, fmt.Errorf("chain validation failed (rolled back): %w", err)
		}
	}

	p.notifyChainsChanged(ctx)
	p.notifyPendingChanged()
	p.recordAudit(ctx, actor, "chain.update", "chain", strconv.FormatInt(chainID, 10), map[string]any{
		"name":             next.Name,
		"previous_enabled": prev.Enabled,
		"enabled":          next.Enabled,
	})
	updated, err := p.store.GetChainByID(ctx, chainID)
	if err != nil {
		return notify.ChainDetail{}, err
	}
	return p.buildChainDetail(ctx, updated)
}

func (p *telegramControlProvider) validateEnabledChainGraph(ctx context.Context, cand store.Chain) error {
	allNodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return fmt.Errorf("load cluster nodes for chain validation: %w", err)
	}
	allChains, err := p.store.ListChains(ctx)
	if err != nil {
		return fmt.Errorf("load cluster chains for validation: %w", err)
	}
	// Keep chainEnabled=false so structural/inbound-port checks run without rejecting
	// chains whose nodes are currently disabled (matching TestTelegramInteractiveBotFullE2E).
	nodeConfigs := buildValidationNodeConfigs(allNodes, false)
	chainConfigs := buildValidationChainConfigs(allChains, cand, cand.ID)
	if _, err := core.ResolveChainGraph(core.DefaultRegistry(), xray.ClusterState{
		Nodes:  nodeConfigs,
		Chains: chainConfigs,
	}); err != nil {
		return fmt.Errorf("cannot enable chain %q: %w", cand.Name, err)
	}
	return nil
}

func (p *telegramControlProvider) ListAlertRules(ctx context.Context) ([]metrics.AlertRule, error) {
	rows, err := p.store.ListAlertRules(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]metrics.AlertRule, 0, len(rows))
	for _, r := range rows {
		var muted *time.Time
		if r.MutedUntil != nil {
			t := *r.MutedUntil
			muted = &t
		}
		out = append(out, metrics.AlertRule{
			ID:          r.ID,
			Name:        r.Name,
			Metric:      r.Metric,
			Operator:    r.Operator,
			Threshold:   r.Threshold,
			DurationSec: r.DurationSec,
			Severity:    r.Severity,
			Enabled:     r.Enabled,
			MutedUntil:  muted,
		})
	}
	return out, nil
}

func (p *telegramControlProvider) MuteAlertRule(ctx context.Context, actor notify.TelegramActor, ruleID int64, dur time.Duration) error {
	if dur != 0 && dur != time.Hour && dur != 24*time.Hour {
		return errors.New("unsupported mute duration")
	}
	rule, err := p.store.GetAlertRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}

	var (
		mutedUntil *time.Time
		action     = "alert_rule.unmute"
		meta       = map[string]any{"rule_name": rule.Name}
	)
	if dur > 0 {
		until := p.currentTime().Add(dur)
		mutedUntil = &until
		action = "alert_rule.mute"
		meta["duration"] = dur.String()
		meta["muted_until"] = until.Format(time.RFC3339)
	}
	if err := p.store.SetAlertRuleMute(ctx, ruleID, mutedUntil); err != nil {
		return err
	}
	if err := p.store.DeleteRuleWideAlertMutes(ctx, ruleID); err != nil {
		return err
	}
	if dur > 0 {
		createdBy := "telegram"
		if actor.UserID != 0 {
			createdBy = fmt.Sprintf("telegram:%d", actor.UserID)
		}
		if err := p.store.CreateAlertMute(ctx, &store.AlertMute{
			RuleID:     &ruleID,
			Mode:       store.AlertMuteModeDuration,
			MutedUntil: mutedUntil,
			Reason:     fmt.Sprintf("Muted via Telegram for %s", dur),
			CreatedBy:  createdBy,
		}); err != nil {
			return err
		}
	}
	p.recordAudit(ctx, actor, action, "alert_rule", strconv.FormatInt(ruleID, 10), meta)
	return nil
}

func (p *telegramControlProvider) rollbackChain(ctx context.Context, prev *store.Chain) error {
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tgChainRevertTimeout)
	defer cancel()
	if err := p.store.UpdateChain(revertCtx, prev); err != nil {
		return fmt.Errorf("restore db: %w", err)
	}
	return nil
}

func (p *telegramControlProvider) buildSubscriptionDetail(ctx context.Context, subRec *store.Subscription) (notify.SubscriptionDetail, error) {
	bindings, err := p.store.ListSubscriptionChains(ctx, subRec.ID)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return notify.SubscriptionDetail{}, err
	}
	chainByID := make(map[int64]store.Chain, len(chains))
	for _, c := range chains {
		chainByID[c.ID] = c
	}
	chainNames := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if c, ok := chainByID[b.ChainID]; ok {
			chainNames = append(chainNames, c.Name)
		} else {
			chainNames = append(chainNames, fmt.Sprintf("chain-%d", b.ChainID))
		}
	}

	var subURL string
	var baseConfigured bool
	if p.settings != nil {
		subURL = p.settings.BuildSubURL(subRec.SubToken)
		baseConfigured = p.settings.CurrentGeneralSettings().SubBaseURL != ""
	}
	return notify.SubscriptionDetail{
		Summary:              toNotifySubscriptionSummary(*subRec),
		SubURL:               subURL,
		SubBaseURLConfigured: baseConfigured,
		TrafficResetStrategy: subRec.TrafficResetStrategy,
		LastResetAt:          subRec.LastResetAt,
		Chains:               chainNames,
	}, nil
}

func (p *telegramControlProvider) buildChainDetail(ctx context.Context, ch *store.Chain) (notify.ChainDetail, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return notify.ChainDetail{}, err
	}
	nodeNames := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		nodeNames[n.ID] = n.Name
	}
	gateways, err := p.store.ListExternalGateways(ctx)
	if err != nil {
		return notify.ChainDetail{}, err
	}
	gwNames := make(map[int64]string, len(gateways))
	for _, gw := range gateways {
		gwNames[gw.ID] = gw.Name
	}

	hops := make([]notify.ChainHopDetail, 0, len(ch.Hops))
	for _, h := range ch.Hops {
		if h.IsGateway() {
			gwID := h.GatewayIDValue()
			name := gwNames[gwID]
			if name == "" {
				name = fmt.Sprintf("gateway-%d", gwID)
			}
			var gwIDPtr *int64
			if h.GatewayID != nil {
				v := *h.GatewayID
				gwIDPtr = &v
			}
			hops = append(hops, notify.ChainHopDetail{
				HopOrder:      h.HopOrder,
				Kind:          store.ChainHopKindGateway,
				GatewayID:     gwIDPtr,
				GatewayName:   name,
				TransitFamily: h.TransitFamily,
			})
			continue
		}
		nodeID := h.NodeIDValue()
		name := nodeNames[nodeID]
		if name == "" {
			name = fmt.Sprintf("node-%d", nodeID)
		}
		var nodeIDPtr *int64
		if h.NodeID != nil {
			v := *h.NodeID
			nodeIDPtr = &v
		}
		hops = append(hops, notify.ChainHopDetail{
			HopOrder:      h.HopOrder,
			Kind:          store.ChainHopKindNode,
			NodeID:        nodeIDPtr,
			NodeName:      name,
			TransitFamily: h.TransitFamily,
		})
	}

	detail := notify.ChainDetail{
		Summary: notify.ChainSummary{
			ID:         ch.ID,
			Name:       ch.Name,
			Label:      ch.Label,
			EntryPort:  ch.EntryPort,
			EgressMode: ch.EgressMode,
			Enabled:    ch.Enabled,
			HopCount:   len(ch.Hops),
		},
		Hops: hops,
	}
	if ch.GatewayID != nil && *ch.GatewayID > 0 {
		if gw, gwErr := p.store.GetExternalGatewayByID(ctx, *ch.GatewayID); gwErr == nil {
			detail.GatewayName = gw.Name
			detail.GatewayProtocol = gw.Protocol
			detail.GatewayProbeOK = gw.LastProbeOK
		}
	}
	return detail, nil
}

func (p *telegramControlProvider) countNodeHealth(ctx context.Context, nodes []store.Node) (online, xrayUp int) {
	for _, n := range nodes {
		sample, hasSample := tgLatestNodeMetricSample(ctx, p.store, n.ID)
		if (n.LastSeenAt != nil || hasSample) && (n.LastError == "" || (hasSample && sample.XrayUp)) {
			online++
		}
		if hasSample && sample.XrayUp {
			xrayUp++
		}
	}
	return online, xrayUp
}

func (p *telegramControlProvider) toNodeSummary(ctx context.Context, n store.Node, sample store.MetricSample, hasSample bool) notify.NodeSummary {
	reachable := (n.LastSeenAt != nil || hasSample) && (n.LastError == "" || (hasSample && sample.XrayUp))
	xrayUp := hasSample && sample.XrayUp
	transitOK, transitDegraded, _ := resolveLiveNodeTransitStatus(n.ID, reachable, xrayUp, p.latestSnapshot)
	return notify.NodeSummary{
		NodeID:          n.ID,
		Name:            n.Name,
		Reachable:       reachable,
		XrayUp:          xrayUp,
		TransitOK:       transitOK,
		TransitDegraded: transitDegraded,
		IPHealthy:       tgIsNodeIPHealthy(ctx, p.store, n),
		CPUPct:          sample.CPUPct,
		MemUsedPct:      tgCalcMemUsedPct(sample, hasSample),
		DiskUsedPct:     sample.DiskUsedPct,
		ActiveUsers:     sample.ActiveUsers,
		LastSeenUnix:    tgResolveNodeLastSeenUnix(n, sample, hasSample),
	}
}

func (p *telegramControlProvider) trySyncUsersLive(ctx context.Context) bool {
	if p.syncer == nil {
		return true
	}
	return p.syncer.SyncUsersLive(ctx) == nil
}

func (p *telegramControlProvider) recordAudit(ctx context.Context, actor notify.TelegramActor, action, targetKind, targetID string, extra map[string]any) {
	if p.audit == nil {
		return
	}
	actorStr := fmt.Sprintf("telegram:chat:%d", actor.ChatID)
	if actor.UserID != 0 {
		actorStr = fmt.Sprintf("telegram:%d", actor.UserID)
	}
	meta := map[string]any{
		"source":            "telegram",
		"telegram_chat_id":  actor.ChatID,
		"telegram_user_id":  actor.UserID,
		"telegram_username": actor.Username,
	}
	for k, v := range extra {
		meta[k] = v
	}
	_ = p.audit.Record(ctx, actorStr, action, targetKind, targetID, meta)
}

func (p *telegramControlProvider) currentTime() time.Time {
	if p.now != nil {
		return p.now().UTC()
	}
	return time.Now().UTC()
}

func toNotifyUserSummary(u store.UserSummary) notify.UserSummary {
	return notify.UserSummary{
		ID:                       u.ID,
		Username:                 u.Username,
		DisplayName:              u.DisplayName,
		Status:                   u.Status,
		SubscriptionsCount:       u.SubscriptionsCount,
		ActiveSubscriptionsCount: u.ActiveSubscriptionsCount,
		TotalTrafficUsedBytes:    u.TotalTrafficUsedBytes,
		TotalTrafficLimitBytes:   u.TotalTrafficLimitBytes,
	}
}

func toNotifySubscriptionSummary(s store.Subscription) notify.SubscriptionSummary {
	return notify.SubscriptionSummary{
		ID:                s.ID,
		UserID:            s.UserID,
		Username:          s.Username,
		Name:              s.Name,
		Status:            s.Status,
		TrafficLimitBytes: s.TrafficLimitBytes,
		TrafficUsedBytes:  s.TrafficUsedBytes,
		ExpireAt:          s.ExpireAt,
	}
}

func countActiveUsers(users []store.UserSummary) int {
	n := 0
	for _, u := range users {
		if u.Status == xray.UserStatusActive {
			n++
		}
	}
	return n
}

func countActiveSubscriptions(subs []store.Subscription) int {
	n := 0
	for _, s := range subs {
		if s.Status == xray.UserStatusActive {
			n++
		}
	}
	return n
}

func countEnabledChains(chains []store.Chain) int {
	n := 0
	for _, c := range chains {
		if c.Enabled {
			n++
		}
	}
	return n
}

func tgLatestNodeMetricSample(ctx context.Context, st *store.Store, nodeID int64) (store.MetricSample, bool) {
	s, err := st.GetLatestMetricSample(ctx, nodeID)
	if err != nil || s == nil {
		return store.MetricSample{}, false
	}
	return *s, true
}

func tgIsNodeIPHealthy(ctx context.Context, st *store.Store, n store.Node) bool {
	return isNodeIPHealthyWithStore(ctx, st, n)
}

func tgCalcMemUsedPct(sample store.MetricSample, hasSample bool) float64 {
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

func tgResolveNodeLastSeenUnix(n store.Node, sample store.MetricSample, hasSample bool) int64 {
	if n.LastSeenAt != nil {
		return n.LastSeenAt.UTC().Unix()
	}
	if hasSample {
		return sample.TS
	}
	return 0
}

func tgClampInt64Uint64(v int64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}
