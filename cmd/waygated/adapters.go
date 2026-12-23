package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/notify"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/service/chains"
	"github.com/prorok210/waygate/internal/service/cluster"
	"github.com/prorok210/waygate/internal/service/subpreview"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

var (
	errPKINotInitialized = cluster.ErrPKINotInitialized

	_ server.NodeController          = (*cluster.NodeController)(nil)
	_ server.SubPreviewer            = (*subpreview.Previewer)(nil)
	_ server.IPService               = (*cluster.IPService)(nil)
	_ server.GatewayService          = (*chains.GatewayService)(nil)
	_ server.ChainService            = (*chains.Service)(nil)
	_ server.NotifyTester            = (*notify.TelegramBot)(nil)
	_ clustersync.AgentClientFactory = (*cluster.ReloadableAgentClientFactory)(nil)
	_ metrics.SampleStore            = (*cluster.MetricsStore)(nil)
	_ metrics.AlertStore             = (*cluster.MetricsStore)(nil)
	_ notify.StatusProvider          = (*telegramStatusProvider)(nil)
	_ ipmgmt.CheckStore              = (*ipCheckStoreAdapter)(nil)
	_ server.ProviderResolver        = (*ipProviderResolverAdapter)(nil)
	_ cluster.ProviderByIDResolver   = (*ipProviderResolverAdapter)(nil)
)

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
	users, err := p.store.ListUsers(ctx, store.UserFilter{Status: topology.UserStatusActive})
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
		IPHealthy:       clustersync.IsNodeIPHealthy(ctx, p.store, &n),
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
	return cluster.ListEnrichedFiringAlerts(ctx, p.store)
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

// ipProviderResolverAdapter loads and decrypts configured providers from PostgreSQL,
// injecting a shared hardened HTTP client so NewProvider never leaks transports per call.
type ipProviderResolverAdapter struct {
	store      *store.Store
	box        *crypto.Box
	registry   *ipmgmt.Registry
	httpClient *http.Client
	opts       []ipmgmt.ProviderOption
}

func (a *ipProviderResolverAdapter) ResolveProviderByID(ctx context.Context, providerID int64) (ipmgmt.Provider, error) {
	p, err := a.store.GetProviderByID(ctx, providerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	return a.ResolveProvider(ctx, *p)
}

func (a *ipProviderResolverAdapter) ResolveProvider(ctx context.Context, p store.Provider) (ipmgmt.Provider, error) {
	cfgMap := map[string]string{}
	if p.ConfigEnc != "" {
		if a.box == nil {
			return nil, fmt.Errorf("waygated: encryption box is required to decrypt provider %d config", p.ID)
		}
		plain, err := a.box.DecryptStringV2(p.ConfigEnc, store.AADProviderConfig(p.ID))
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

func latestNodeMetricSample(ctx context.Context, st *store.Store, nodeID int64) (store.MetricSample, bool) {
	sample, err := st.GetLatestMetricSample(ctx, nodeID)
	if err != nil || sample == nil {
		return store.MetricSample{}, false
	}
	return *sample, true
}

func toMonitoredNodeWithChains(n store.Node, chains []store.Chain, forceEnabled bool) ipmgmt.MonitoredNode {
	return cluster.ToMonitoredNodeWithCluster(n, chains, nil, forceEnabled)
}

func toMonitoredNodeWithCluster(n store.Node, chains []store.Chain, allNodes []store.Node, forceEnabled bool) ipmgmt.MonitoredNode {
	return cluster.ToMonitoredNodeWithCluster(n, chains, allNodes, forceEnabled)
}

// ResolveNodeProbePorts delegates to clustersync.ResolveNodeProbePorts.
func ResolveNodeProbePorts(nodeID int64, chains []store.Chain) []int {
	return clustersync.ResolveNodeProbePorts(nodeID, chains)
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
