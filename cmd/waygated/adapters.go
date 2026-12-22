package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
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
	"github.com/prorok210/waygate/internal/xray"
)

var (
	errPKINotInitialized = cluster.ErrPKINotInitialized

	_ server.NodeController          = (*cluster.NodeController)(nil)
	_ server.SubPreviewer            = (*subpreview.Previewer)(nil)
	_ server.IPService               = (*ipServiceAdapter)(nil)
	_ server.GatewayService          = (*chains.GatewayService)(nil)
	_ server.ChainService            = (*chains.Service)(nil)
	_ server.NotifyTester            = (*notify.TelegramBot)(nil)
	_ clustersync.AgentClientFactory = (*cluster.ReloadableAgentClientFactory)(nil)
	_ metrics.SampleStore            = (*cluster.MetricsStore)(nil)
	_ metrics.AlertStore             = (*cluster.MetricsStore)(nil)
	_ notify.StatusProvider          = (*telegramStatusProvider)(nil)
	_ ipmgmt.CheckStore              = (*ipCheckStoreAdapter)(nil)
	_ server.ProviderResolver        = (*serverProviderResolverAdapter)(nil)
)

func buildValidationNodeConfigs(allNodes []store.Node, chainEnabled bool) []xray.NodeConfig {
	return chains.BuildValidationNodeConfigs(allNodes, chainEnabled)
}

func buildValidationChainConfigs(allChains []store.Chain, cand store.Chain, candID int64) []xray.ChainConfig {
	return chains.BuildValidationChainConfigs(allChains, cand, candID)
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

// ipServiceAdapter implements internal/server.IPService backed by ipmgmt.Monitor & DNS providers.
type ipServiceAdapter struct {
	store     *store.Store
	box       *crypto.Box
	monitor   *ipmgmt.Monitor
	providers *ipProviderResolverAdapter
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

// Conversion & shared helper functions.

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
