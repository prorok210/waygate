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
	_ ipmgmt.RotationStore           = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.RotationLister          = (*ipRotationStoreAdapter)(nil)
	_ ipmgmt.NodeUpdater             = (*ipNodeUpdaterAdapter)(nil)
	_ ipmgmt.ProviderResolver        = (*ipProviderResolverAdapter)(nil)
	_ server.ProviderResolver        = (*serverProviderResolverAdapter)(nil)
	_ ipmgmt.ClusterReconciler       = (*clustersync.ClusterSyncer)(nil)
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
