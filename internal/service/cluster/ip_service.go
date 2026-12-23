package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

// NodeDNSRecordChangeDTO describes one DNS record outcome from POST /api/v1/nodes/{id}/dns/sync.
type NodeDNSRecordChangeDTO struct {
	Type            string `json:"type"`
	Name            string `json:"name"`
	Action          string `json:"action"`
	ZoneID          string `json:"zone_id"`
	RecordID        string `json:"record_id"`
	PreviousContent string `json:"previous_content,omitempty"`
	Content         string `json:"content"`
	TTL             int    `json:"ttl"`
	Proxied         bool   `json:"proxied"`
}

// NodeDNSSyncResponse is returned by POST /api/v1/nodes/{id}/dns/sync.
type NodeDNSSyncResponse struct {
	OK           bool                     `json:"ok"`
	NodeID       int64                    `json:"node_id"`
	ProviderID   int64                    `json:"provider_id"`
	ProviderName string                   `json:"provider_name"`
	ProviderKind string                   `json:"provider_kind"`
	Domain       string                   `json:"domain"`
	ZoneID       string                   `json:"zone_id,omitempty"`
	Changes      []NodeDNSRecordChangeDTO `json:"changes"`
}

// ProviderByIDResolver resolves a configured provider by its database ID.
type ProviderByIDResolver interface {
	ResolveProviderByID(ctx context.Context, providerID int64) (ipmgmt.Provider, error)
}

// IPService executes on-demand IP health checks and node-bound DNS record synchronization.
type IPService struct {
	Store     *store.Store
	Box       *crypto.Box
	Monitor   *ipmgmt.Monitor
	Providers ProviderByIDResolver
	Audit     *auth.AuditLogger
	Registry  *core.Registry

	nodeOpsMu sync.Mutex
	nodeBusy  map[int64]bool
}

// RunChecks executes IP health checks for nodeID (or all nodes when nodeID <= 0) and returns
// persisted store.IPCheck records with their database IDs attached.
func (s *IPService) RunChecks(ctx context.Context, nodeID int64) ([]store.IPCheck, error) {
	results, err := s.executeIPChecks(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return s.attachIPCheckIDs(ctx, results), nil
}

func (s *IPService) executeIPChecks(ctx context.Context, nodeID int64) ([]ipmgmt.CheckResult, error) {
	if nodeID > 0 {
		n, err := s.Store.GetNodeByID(ctx, nodeID)
		if err != nil {
			return nil, err
		}
		chains, err := s.Store.ListChainsUsingNode(ctx, nodeID, true)
		if err != nil {
			return nil, err
		}
		allNodes, err := s.Store.ListNodes(ctx, store.NodeFilter{})
		if err != nil {
			return nil, err
		}
		return s.Monitor.CheckNode(ctx, ToMonitoredNodeWithClusterAndRegistry(s.Registry, *n, chains, allNodes, true))
	}
	nodes, err := s.Store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	chains, err := s.Store.ListChains(ctx)
	if err != nil {
		return nil, err
	}
	monitored := make([]ipmgmt.MonitoredNode, 0, len(nodes))
	for _, n := range nodes {
		monitored = append(monitored, ToMonitoredNodeWithClusterAndRegistry(s.Registry, n, chains, nodes, false))
	}
	return s.Monitor.RunOnce(ctx, monitored)
}

func (s *IPService) attachIPCheckIDs(ctx context.Context, results []ipmgmt.CheckResult) []store.IPCheck {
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
			if recent, lErr := s.Store.ListIPChecks(ctx, res.NodeID, queryLimit); lErr == nil {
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

// ToMonitoredNodeWithCluster projects a store.Node and its chain topology into an ipmgmt.MonitoredNode.
func ToMonitoredNodeWithCluster(n store.Node, chains []store.Chain, allNodes []store.Node, forceEnabled bool) ipmgmt.MonitoredNode {
	return ToMonitoredNodeWithClusterAndRegistry(nil, n, chains, allNodes, forceEnabled)
}

// ToMonitoredNodeWithClusterAndRegistry behaves like ToMonitoredNodeWithCluster using reg.
func ToMonitoredNodeWithClusterAndRegistry(reg *core.Registry, n store.Node, chains []store.Chain, allNodes []store.Node, forceEnabled bool) ipmgmt.MonitoredNode {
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
	targets := clustersync.ResolveNodeProbeTargetsWithRegistry(effectiveRegistry(reg), n, chains, allNodes)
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

func (s *IPService) acquireNodeOp(nodeID int64) (func(), error) {
	if nodeID <= 0 {
		return func() {}, nil
	}
	s.nodeOpsMu.Lock()
	if s.nodeBusy == nil {
		s.nodeBusy = make(map[int64]bool)
	}
	if s.nodeBusy[nodeID] {
		s.nodeOpsMu.Unlock()
		return nil, fmt.Errorf("%w: concurrent DNS sync already in progress for node %d", store.ErrConflict, nodeID)
	}
	s.nodeBusy[nodeID] = true
	s.nodeOpsMu.Unlock()
	return func() {
		s.nodeOpsMu.Lock()
		delete(s.nodeBusy, nodeID)
		s.nodeOpsMu.Unlock()
	}, nil
}

type preparedNodeDNSSync struct {
	node         *store.Node
	provider     *store.Provider
	dnsProv      ipmgmt.DNSProvider
	dnsMeta      map[string]string
	targetDomain string
	ipv4         string
	ipv6         string
	secrets      []string
}

// SyncNodeDNS updates A/AAAA DNS records for nodeID using its bound DNS provider with rollback on partial failure.
func (s *IPService) SyncNodeDNS(ctx context.Context, actor string, nodeID int64) (*NodeDNSSyncResponse, error) {
	if s == nil || s.Store == nil || s.Providers == nil {
		return nil, fmt.Errorf("%w: IP service is not configured", ipmgmt.ErrInvalidConfig)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be positive", ipmgmt.ErrInvalidConfig)
	}

	release, err := s.acquireNodeOp(nodeID)
	if err != nil {
		return nil, err
	}
	defer release()

	prep, err := s.prepareNodeDNSSync(ctx, actor, nodeID)
	if err != nil {
		return nil, err
	}

	res, err := ipmgmt.UpdateNodeDNSRecords(ctx, prep.dnsProv, buildNodeDNSUpdateRequest(prep))
	if err != nil {
		s.recordNodeDNSSyncFailure(ctx, actor, nodeID, prep, res, err)
		return nil, err
	}

	changes, zoneID := mapNodeDNSChanges(res)
	s.recordNodeAudit(ctx, actor, "node.dns.sync", nodeID, map[string]any{
		"provider_id":   prep.provider.ID,
		"provider_kind": prep.provider.Kind,
		"domain":        res.Domain,
		"zone_id":       zoneID,
		"changes":       changes,
	})
	return &NodeDNSSyncResponse{
		OK:           true,
		NodeID:       nodeID,
		ProviderID:   prep.provider.ID,
		ProviderName: prep.provider.Name,
		ProviderKind: prep.provider.Kind,
		Domain:       res.Domain,
		ZoneID:       zoneID,
		Changes:      changes,
	}, nil
}

func buildNodeDNSUpdateRequest(prep *preparedNodeDNSSync) ipmgmt.NodeDNSUpdateRequest {
	var proxiedOverride *bool
	if prep.dnsProv.Kind() == ipmgmt.ProviderKindCloudflare && strings.TrimSpace(prep.dnsMeta["proxied"]) == "" {
		falseVal := false
		proxiedOverride = &falseVal
	}
	return ipmgmt.NodeDNSUpdateRequest{
		PublicDomain: prep.node.PublicDomain,
		DNSMeta:      prep.dnsMeta,
		IPv4:         prep.ipv4,
		IPv6:         prep.ipv6,
		Proxied:      proxiedOverride,
		Secrets:      prep.secrets,
	}
}

func (s *IPService) recordNodeDNSSyncFailure(
	ctx context.Context,
	actor string,
	nodeID int64,
	prep *preparedNodeDNSSync,
	res *ipmgmt.NodeDNSUpdateResult,
	err error,
) {
	domain := prep.targetDomain
	rolledBack := false
	if res != nil {
		if res.Domain != "" {
			domain = res.Domain
		}
		rolledBack = res.RolledBack
	}
	s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
		"provider_id":   prep.provider.ID,
		"provider_kind": prep.provider.Kind,
		"domain":        domain,
		"rolled_back":   rolledBack,
		"error":         sanitizeProviderMessage(err, prep.secrets...),
	})
}

func mapNodeDNSChanges(res *ipmgmt.NodeDNSUpdateResult) ([]NodeDNSRecordChangeDTO, string) {
	changes := make([]NodeDNSRecordChangeDTO, 0, len(res.Changes))
	zoneID := res.ZoneID
	for _, ch := range res.Changes {
		if zoneID == "" && ch.ZoneID != "" {
			zoneID = ch.ZoneID
		}
		changes = append(changes, NodeDNSRecordChangeDTO{
			Type:            ch.Type,
			Name:            ch.Name,
			Action:          ipmgmt.DNSRecordChangeAction(ch),
			ZoneID:          ch.ZoneID,
			RecordID:        ch.RecordID,
			PreviousContent: ch.PreviousContent,
			Content:         ch.NewContent,
			TTL:             ch.NewTTL,
			Proxied:         ch.NewProxied,
		})
	}
	return changes, zoneID
}

func (s *IPService) prepareNodeDNSSync(ctx context.Context, actor string, nodeID int64) (*preparedNodeDNSSync, error) {
	node, err := s.Store.GetNodeByID(ctx, nodeID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	if node.DNSProviderID == nil || *node.DNSProviderID <= 0 {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "node has no bound DNS provider",
		})
		return nil, fmt.Errorf("%w: node %q has no bound dns_provider_id", ipmgmt.ErrInvalidConfig, node.Name)
	}
	dnsMeta, err := ipmgmt.ParseProviderMetaJSON(node.DNSProviderMetaJSON)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "invalid dns_provider_meta_json",
		})
		return nil, err
	}
	targetDomain := firstNonEmptyString(dnsMeta["record_name"], node.PublicDomain)
	if targetDomain == "" {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"error": "node has no target DNS domain",
		})
		return nil, fmt.Errorf("%w: node %q has no public_domain or dns_meta record_name", ipmgmt.ErrInvalidConfig, node.Name)
	}
	ipv4, ipv6, err := resolveNodeDNSSyncIPs(node)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"domain": targetDomain,
			"error":  sanitizeProviderMessage(err),
		})
		return nil, err
	}
	provRec, err := s.Store.GetProviderByID(ctx, *node.DNSProviderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	dnsSecrets := s.collectProviderSecrets(ctx, provRec.ID)
	prov, err := s.Providers.ResolveProviderByID(ctx, provRec.ID)
	if err != nil {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"provider_id":   provRec.ID,
			"provider_kind": provRec.Kind,
			"domain":        targetDomain,
			"error":         sanitizeProviderMessage(err, dnsSecrets...),
		})
		return nil, err
	}
	dnsProv, ok := prov.(ipmgmt.DNSProvider)
	if !prov.Capabilities().CanManageDNS || !ok {
		s.recordNodeAudit(ctx, actor, "node.dns.sync.failed", nodeID, map[string]any{
			"provider_id":   provRec.ID,
			"provider_kind": provRec.Kind,
			"domain":        targetDomain,
			"error":         "provider does not support DNS management",
		})
		return nil, fmt.Errorf("%w: provider %q does not support DNS management", ipmgmt.ErrUnsupported, prov.Kind())
	}
	return &preparedNodeDNSSync{
		node:         node,
		provider:     provRec,
		dnsProv:      dnsProv,
		dnsMeta:      dnsMeta,
		targetDomain: targetDomain,
		ipv4:         ipv4,
		ipv6:         ipv6,
		secrets:      dnsSecrets,
	}, nil
}

func resolveNodeDNSSyncIPs(node *store.Node) (ipv4, ipv6 string, err error) {
	ipv4 = strings.TrimSpace(node.PublicIPv4)
	if node.PublishIPv6 {
		ipv6 = strings.TrimSpace(node.PublicIPv6)
	}
	if ipv4 == "" && ipv6 == "" {
		if strings.TrimSpace(node.PublicIPv6) != "" && !node.PublishIPv6 {
			return "", "", fmt.Errorf("%w: node has no publishable IP (enable publish_ipv6 or set public_ipv4)", ipmgmt.ErrInvalidConfig)
		}
		return "", "", fmt.Errorf("%w: node has no public_ipv4 or publishable public_ipv6", ipmgmt.ErrInvalidConfig)
	}
	return ipv4, ipv6, nil
}

func (s *IPService) collectProviderSecrets(ctx context.Context, providerID int64) []string {
	if s.Store == nil || s.Box == nil || providerID <= 0 {
		return nil
	}
	p, err := s.Store.GetProviderByID(ctx, providerID)
	if err != nil || p == nil || p.ConfigEnc == "" {
		return nil
	}
	plain, err := s.Box.DecryptStringV2(p.ConfigEnc, store.AADProviderConfig(p.ID))
	if err != nil {
		return nil
	}
	buf := []byte(plain)
	defer crypto.SecureZero(buf)

	var cfg map[string]string
	if err := json.Unmarshal(buf, &cfg); err != nil {
		return nil
	}
	var secrets []string
	for k, v := range cfg {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" && isSensitiveConfigKey(k) {
			secrets = append(secrets, trimmed)
		}
	}
	return secrets
}

func isSensitiveConfigKey(key string) bool {
	lowerKey := strings.ToLower(key)
	if lowerKey == "auth_scheme" || lowerKey == "auth_login" {
		return false
	}
	for _, frag := range []string{"token", "secret", "password", "key", "auth"} {
		if strings.Contains(lowerKey, frag) {
			return true
		}
	}
	return false
}

func sanitizeProviderMessage(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, sec := range secrets {
		if sec != "" {
			msg = strings.ReplaceAll(msg, sec, "[REDACTED]")
		}
	}
	if len(msg) > 256 {
		msg = msg[:256]
	}
	return msg
}

func (s *IPService) recordNodeAudit(ctx context.Context, actor, action string, nodeID int64, meta map[string]any) {
	if s.Audit == nil {
		return
	}
	_ = s.Audit.Record(ctx, actor, action, "node", strconv.FormatInt(nodeID, 10), meta)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
