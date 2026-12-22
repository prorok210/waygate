package certs

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/prorok210/waygate/internal/ipmgmt"
)

// NormalizeDomain trims whitespace, lowercases, and strips any trailing dot from a domain name.
func NormalizeDomain(raw string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
}

// ValidateZoneBinding validates optional DNS zone ID and zone name metadata and checks
// that domain (when non-empty) belongs to zoneName.
func ValidateZoneBinding(domain, rawZoneID, rawZoneName string) (zoneID, zoneName string, err error) {
	zoneID = strings.TrimSpace(rawZoneID)
	if zoneID != "" {
		if len(zoneID) > 128 || strings.ContainsAny(zoneID, "/?#\\ \t\r\n") {
			return "", "", fmt.Errorf("%w: invalid dns_zone_id", ErrInvalidConfig)
		}
		for _, r := range zoneID {
			if r < 0x20 || r == 0x7f {
				return "", "", fmt.Errorf("%w: invalid dns_zone_id", ErrInvalidConfig)
			}
		}
	}

	zoneName = strings.Trim(strings.ToLower(strings.TrimSpace(rawZoneName)), ".")
	if zoneName != "" {
		canonZone, verr := ipmgmt.ValidateFQDN(zoneName)
		if verr != nil {
			return "", "", fmt.Errorf("%w: invalid dns_zone_name", ErrInvalidConfig)
		}
		zoneName = canonZone
		canonDomain := NormalizeDomain(domain)
		if canonDomain != "" && canonDomain != zoneName && !strings.HasSuffix(canonDomain, "."+zoneName) {
			return "", "", fmt.Errorf("%w: domain %s does not belong to dns_zone_name %s", ErrInvalidConfig, canonDomain, zoneName)
		}
	}
	return zoneID, zoneName, nil
}

// MatchLongestDNSZone finds the most specific DNS zone in zones that owns domain.
func MatchLongestDNSZone(domain string, zones []ipmgmt.DNSZone) (ipmgmt.DNSZone, bool) {
	canonDomain := NormalizeDomain(domain)
	var (
		best    ipmgmt.DNSZone
		bestLen int
		found   bool
	)
	for _, z := range zones {
		zName := NormalizeDomain(z.Name)
		if zName == "" {
			continue
		}
		if canonDomain == zName || strings.HasSuffix(canonDomain, "."+zName) {
			if len(zName) > bestLen {
				best = z
				bestLen = len(zName)
				found = true
			}
		}
	}
	return best, found
}

// ParseNodeDNSZoneMeta extracts zone_id and zone_name from a node's DNSProviderMetaJSON blob.
func ParseNodeDNSZoneMeta(metaJSON string) (zoneID, zoneName string) {
	trimmed := strings.TrimSpace(metaJSON)
	if trimmed == "" || trimmed == "{}" {
		return "", ""
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(trimmed), &meta); err != nil {
		return "", ""
	}
	return strings.TrimSpace(meta["zone_id"]), strings.TrimSpace(meta["zone_name"])
}
