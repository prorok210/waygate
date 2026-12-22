package ipmgmt

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// NodeDNSUpdateRequest describes a node-scoped DNS A/AAAA update.
// Callers in higher layers populate DNSMeta from persisted provider metadata JSON.
type NodeDNSUpdateRequest struct {
	PublicDomain string            `json:"public_domain,omitempty"`
	DNSMeta      map[string]string `json:"dns_meta,omitempty"`
	ZoneID       string            `json:"zone_id,omitempty"`
	IPv4         string            `json:"ipv4,omitempty"`
	IPv6         string            `json:"ipv6,omitempty"`
	TTL          int               `json:"ttl,omitempty"`
	Proxied      *bool             `json:"proxied,omitempty"`
	Secrets      []string          `json:"-"`
}

// NodeDNSUpdateResult summarizes applied DNS record mutations and rollback status.
type NodeDNSUpdateResult struct {
	Domain     string            `json:"domain"`
	ZoneID     string            `json:"zone_id,omitempty"`
	Changes    []DNSRecordChange `json:"changes,omitempty"`
	RolledBack bool              `json:"rolled_back,omitempty"`
}

// ParseProviderMetaJSON decodes a JSON object of string metadata into a map,
// failing closed on non-object JSON or control characters.
func ParseProviderMetaJSON(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]string{}, nil
	}
	if !strings.HasPrefix(trimmed, "{") {
		return nil, fmt.Errorf("%w: provider metadata must be a JSON object", ErrInvalidConfig)
	}
	var out map[string]string
	if err := decodeExternalJSON([]byte(trimmed), &out); err != nil {
		return nil, fmt.Errorf("%w: invalid provider metadata JSON: %w", ErrInvalidConfig, err)
	}
	if out == nil {
		return map[string]string{}, nil
	}
	for k, v := range out {
		if hasControlChars(k) || hasControlChars(v) {
			return nil, fmt.Errorf("%w: provider metadata contains control characters", ErrInvalidConfig)
		}
	}
	return out, nil
}

// UpdateNodeDNSRecords validates node domain/IP inputs fail-closed, updates A
// and/or AAAA records via dnsProv, performs best-effort rollback on partial
// failures, and scrubs caller-supplied secrets while preserving sentinel errors.
func UpdateNodeDNSRecords(ctx context.Context, dnsProv DNSProvider, req NodeDNSUpdateRequest) (*NodeDNSUpdateResult, error) {
	if dnsProv == nil || !dnsProv.Capabilities().CanManageDNS {
		return nil, fmt.Errorf("%w: %w: provider does not support DNS management", ErrUnsupported, ErrInvalidConfig)
	}

	fqdn, zoneID, records, err := prepareNodeDNSUpdate(req)
	if err != nil {
		return nil, sanitizeErrorPreservingSentinels(err, req.Secrets...)
	}

	changes, err := dnsProv.UpdateRecords(ctx, DNSUpdateRequest{
		ZoneID:  zoneID,
		Records: records,
	})
	res := &NodeDNSUpdateResult{
		Domain:  fqdn,
		ZoneID:  zoneID,
		Changes: changes,
	}
	if err != nil {
		if len(changes) > 0 {
			res.RolledBack = rollbackPartialDNSChanges(ctx, dnsProv, zoneID, changes)
		}
		return res, sanitizeErrorPreservingSentinels(err, req.Secrets...)
	}
	return res, nil
}

func prepareNodeDNSUpdate(req NodeDNSUpdateRequest) (string, string, []DNSRecord, error) {
	rawDomain := strings.TrimSpace(req.DNSMeta["record_name"])
	if rawDomain == "" {
		rawDomain = strings.TrimSpace(req.PublicDomain)
	}
	if rawDomain == "" {
		return "", "", nil, fmt.Errorf("%w: domain or dns_meta record_name is required", ErrInvalidConfig)
	}
	fqdn, err := ValidateFQDN(rawDomain)
	if err != nil {
		return "", "", nil, err
	}

	zoneID, err := resolveNodeDNSZoneID(req)
	if err != nil {
		return "", "", nil, err
	}
	ttl, err := resolveNodeDNSTTL(req)
	if err != nil {
		return "", "", nil, err
	}
	proxied, err := resolveNodeDNSProxied(req)
	if err != nil {
		return "", "", nil, err
	}

	records, err := buildNodeDNSRecords(fqdn, req.IPv4, req.IPv6, ttl, proxied)
	if err != nil {
		return "", "", nil, err
	}
	return fqdn, zoneID, records, nil
}

func resolveNodeDNSZoneID(req NodeDNSUpdateRequest) (string, error) {
	zoneID := strings.TrimSpace(req.ZoneID)
	if zoneID == "" {
		zoneID = strings.TrimSpace(req.DNSMeta["zone_id"])
	}
	if zoneID == "" {
		return "", nil
	}
	return validateSafePathID(zoneID, "zone_id")
}

func resolveNodeDNSTTL(req NodeDNSUpdateRequest) (int, error) {
	ttl := req.TTL
	if ttl == 0 {
		if raw := strings.TrimSpace(req.DNSMeta["ttl"]); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return 0, fmt.Errorf("%w: invalid dns_meta ttl %q", ErrInvalidConfig, raw)
			}
			ttl = parsed
		}
	}
	if ttl != 0 && ttl != 1 && (ttl < 60 || ttl > 86400) {
		return 0, fmt.Errorf("%w: invalid DNS TTL %d (must be 0, 1, or 60..86400)", ErrInvalidConfig, ttl)
	}
	return ttl, nil
}

func resolveNodeDNSProxied(req NodeDNSUpdateRequest) (*bool, error) {
	if req.Proxied != nil {
		return req.Proxied, nil
	}
	raw := strings.ToLower(strings.TrimSpace(req.DNSMeta["proxied"]))
	if raw == "" {
		return nil, nil
	}
	switch raw {
	case "true":
		v := true
		return &v, nil
	case "false":
		v := false
		return &v, nil
	default:
		return nil, fmt.Errorf("%w: invalid dns_meta proxied %q (must be true or false)", ErrInvalidConfig, req.DNSMeta["proxied"])
	}
}

func buildNodeDNSRecords(fqdn, rawIPv4, rawIPv6 string, ttl int, proxied *bool) ([]DNSRecord, error) {
	v4 := strings.TrimSpace(rawIPv4)
	v6 := strings.TrimSpace(rawIPv6)
	if v4 == "" && v6 == "" {
		return nil, fmt.Errorf("%w: at least one of ipv4 or ipv6 is required", ErrInvalidConfig)
	}

	records := make([]DNSRecord, 0, 2)
	if v4 != "" {
		addr4, err := ValidatePublicIPFamily(v4, FamilyIPv4)
		if err != nil {
			return nil, fmt.Errorf("ipv4: %w", err)
		}
		records = append(records, DNSRecord{
			Type:    "A",
			Name:    fqdn,
			Content: addr4.String(),
			TTL:     ttl,
			Proxied: proxied,
		})
	}
	if v6 != "" {
		addr6, err := ValidatePublicIPFamily(v6, FamilyIPv6)
		if err != nil {
			return nil, fmt.Errorf("ipv6: %w", err)
		}
		records = append(records, DNSRecord{
			Type:    "AAAA",
			Name:    fqdn,
			Content: addr6.String(),
			TTL:     ttl,
			Proxied: proxied,
		})
	}
	return records, nil
}

func canonicalIPMatch(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if ta == "" || tb == "" {
		return ta == "" && tb == ""
	}
	pa, errA := netip.ParseAddr(ta)
	pb, errB := netip.ParseAddr(tb)
	if errA == nil && errB == nil {
		return pa.Unmap() == pb.Unmap()
	}
	return strings.EqualFold(ta, tb)
}

// DNSRecordChangeAction classifies a DNSRecordChange as "created", "unchanged", or "updated".
func DNSRecordChangeAction(ch DNSRecordChange) string {
	if ch.Created {
		return "created"
	}
	if ch.Unchanged || (canonicalIPMatch(ch.PreviousContent, ch.NewContent) &&
		ch.PreviousTTL == ch.NewTTL &&
		ch.PreviousProxied == ch.NewProxied) {
		return "unchanged"
	}
	return "updated"
}

func rollbackPartialDNSChanges(ctx context.Context, dnsProv DNSProvider, defaultZoneID string, changes []DNSRecordChange) bool {
	allOK := true
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		if ch.Unchanged {
			continue
		}
		zid := ch.ZoneID
		if zid == "" {
			zid = defaultZoneID
		}
		if _, err := dnsProv.UpdateRecords(ctx, DNSUpdateRequest{
			ZoneID:  zid,
			Records: []DNSRecord{buildDNSRestoreRecord(ch)},
		}); err != nil {
			allOK = false
		}
	}
	return allOK
}

func buildDNSRestoreRecord(ch DNSRecordChange) DNSRecord {
	if ch.Created {
		return DNSRecord{
			Type:   ch.Type,
			Name:   ch.Name,
			Delete: true,
		}
	}
	prevProxied := ch.PreviousProxied
	return DNSRecord{
		Type:    ch.Type,
		Name:    ch.Name,
		Content: ch.PreviousContent,
		TTL:     ch.PreviousTTL,
		Proxied: &prevProxied,
	}
}
