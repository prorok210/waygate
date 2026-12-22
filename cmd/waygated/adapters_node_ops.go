package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
)

func (s *ipServiceAdapter) acquireNodeOp(nodeID int64) (func(), error) {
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

func (s *ipServiceAdapter) SyncNodeDNS(ctx context.Context, actor string, nodeID int64) (*server.NodeDNSSyncResponse, error) {
	if s == nil || s.store == nil || s.providers == nil {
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
	return &server.NodeDNSSyncResponse{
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

func (s *ipServiceAdapter) recordNodeDNSSyncFailure(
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

func mapNodeDNSChanges(res *ipmgmt.NodeDNSUpdateResult) ([]server.NodeDNSRecordChangeDTO, string) {
	changes := make([]server.NodeDNSRecordChangeDTO, 0, len(res.Changes))
	zoneID := res.ZoneID
	for _, ch := range res.Changes {
		if zoneID == "" && ch.ZoneID != "" {
			zoneID = ch.ZoneID
		}
		changes = append(changes, server.NodeDNSRecordChangeDTO{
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

func (s *ipServiceAdapter) prepareNodeDNSSync(ctx context.Context, actor string, nodeID int64) (*preparedNodeDNSSync, error) {
	node, err := s.store.GetNodeByID(ctx, nodeID)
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
	provRec, err := s.store.GetProviderByID(ctx, *node.DNSProviderID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ipmgmt.ErrNotFound
		}
		return nil, err
	}
	dnsSecrets := s.collectProviderSecrets(ctx, provRec.ID)
	prov, err := s.providers.ResolveProvider(ctx, provRec.ID)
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

func (s *ipServiceAdapter) collectProviderSecrets(ctx context.Context, providerID int64) []string {
	if s.store == nil || s.box == nil || providerID <= 0 {
		return nil
	}
	p, err := s.store.GetProviderByID(ctx, providerID)
	if err != nil || p == nil || p.ConfigEnc == "" {
		return nil
	}
	plain, err := s.box.DecryptStringV2(p.ConfigEnc, store.AADProviderConfig(p.ID))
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

func (s *ipServiceAdapter) recordNodeAudit(ctx context.Context, actor, action string, nodeID int64, meta map[string]any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, actor, action, "node", strconv.FormatInt(nodeID, 10), meta)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
