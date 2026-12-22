package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/prorok210/waygate/internal/certs"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
)

const (
	appSettingMirrorsKey = "mirrors"
	maxBoundMirrorZones  = 64

	mirrorStrategyWordPair   = "word_pair"
	mirrorStrategyWordNumber = "word_number"
	mirrorStrategyPrefixWord = "prefix_word"

	mirrorDefaultTLSAuto = "auto"
)

var (
	mirrorPrefixLabelRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$`)
	mirrorZoneLabelRE   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
)

// BoundMirrorZoneInput represents a DNS zone bound to a configured DNS provider for mirrors.
type BoundMirrorZoneInput struct {
	DNSProviderID int64  `json:"dns_provider_id"`
	ZoneID        string `json:"zone_id"`
	ZoneName      string `json:"zone_name"`
	IsDefault     bool   `json:"is_default"`
}

// BoundMirrorZoneDTO enriches a persisted bound mirror DNS zone with live provider metadata.
type BoundMirrorZoneDTO struct {
	DNSProviderID   int64  `json:"dns_provider_id"`
	ZoneID          string `json:"zone_id"`
	ZoneName        string `json:"zone_name"`
	IsDefault       bool   `json:"is_default"`
	ProviderName    string `json:"provider_name,omitempty"`
	ProviderKind    string `json:"provider_kind,omitempty"`
	CanManageTXT    bool   `json:"can_manage_txt,omitempty"`
	ProviderMissing bool   `json:"provider_missing,omitempty"`
}

// MirrorSettingsDTO holds bound DNS zones and deployment defaults for subscription mirrors.
type MirrorSettingsDTO struct {
	Zones               []BoundMirrorZoneDTO `json:"zones"`
	SubdomainStrategy   string               `json:"subdomain_strategy"`
	SubdomainPrefix     string               `json:"subdomain_prefix"`
	DefaultTLSMode      string               `json:"default_tls_mode"`
	DefaultACMEProvider string               `json:"default_acme_provider"`
	DefaultACMEEmail    string               `json:"default_acme_email"`
	DefaultAutoDNS      bool                 `json:"default_auto_dns"`
	DefaultDNSProxied   bool                 `json:"default_dns_proxied"`
}

// UpdateMirrorSettingsRequest updates bound DNS zones and deployment defaults for mirrors.
type UpdateMirrorSettingsRequest struct {
	Zones               []BoundMirrorZoneInput `json:"zones"`
	SubdomainStrategy   string                 `json:"subdomain_strategy"`
	SubdomainPrefix     string                 `json:"subdomain_prefix"`
	DefaultTLSMode      string                 `json:"default_tls_mode"`
	DefaultACMEProvider string                 `json:"default_acme_provider"`
	DefaultACMEEmail    string                 `json:"default_acme_email"`
	DefaultAutoDNS      bool                   `json:"default_auto_dns"`
	DefaultDNSProxied   bool                   `json:"default_dns_proxied"`
}

type persistedMirrorSettings struct {
	Zones               []BoundMirrorZoneInput `json:"zones"`
	SubdomainStrategy   string                 `json:"subdomain_strategy"`
	SubdomainPrefix     string                 `json:"subdomain_prefix"`
	DefaultTLSMode      string                 `json:"default_tls_mode"`
	DefaultACMEProvider string                 `json:"default_acme_provider"`
	DefaultACMEEmail    string                 `json:"default_acme_email"`
	DefaultAutoDNS      bool                   `json:"default_auto_dns"`
	DefaultDNSProxied   bool                   `json:"default_dns_proxied"`
}

func defaultPersistedMirrorSettings() persistedMirrorSettings {
	return persistedMirrorSettings{
		Zones:               []BoundMirrorZoneInput{},
		SubdomainStrategy:   mirrorStrategyWordPair,
		SubdomainPrefix:     "",
		DefaultTLSMode:      mirrorDefaultTLSAuto,
		DefaultACMEProvider: certs.ProviderLetsEncrypt,
		DefaultACMEEmail:    "",
		DefaultAutoDNS:      true,
		DefaultDNSProxied:   false,
	}
}

// SetProviderCatalog binds a ProviderCatalog used to hydrate mirror zone capabilities.
func (m *RuntimeSettingsManager) SetProviderCatalog(cat ProviderCatalog) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.providerCatalog = cat
	m.mu.Unlock()
}

func (m *RuntimeSettingsManager) loadPersistedMirrorSettings(ctx context.Context) error {
	row, err := m.store.GetAppSetting(ctx, appSettingMirrorsKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load mirrors app setting: %w", err)
	}
	var saved persistedMirrorSettings
	if err := json.Unmarshal([]byte(row.ValueJSON), &saved); err != nil {
		return fmt.Errorf("decode mirrors app setting: %w", err)
	}
	m.mirrorSettings = normalizePersistedMirrorSettings(saved)
	return nil
}

func normalizePersistedMirrorSettings(in persistedMirrorSettings) persistedMirrorSettings {
	out := defaultPersistedMirrorSettings()
	if in.SubdomainStrategy != "" {
		out.SubdomainStrategy = in.SubdomainStrategy
	}
	out.SubdomainPrefix = strings.ToLower(strings.TrimSpace(in.SubdomainPrefix))
	if in.DefaultTLSMode != "" {
		out.DefaultTLSMode = in.DefaultTLSMode
	}
	if in.DefaultACMEProvider != "" {
		out.DefaultACMEProvider = in.DefaultACMEProvider
	}
	out.DefaultACMEEmail = strings.ToLower(strings.TrimSpace(in.DefaultACMEEmail))
	out.DefaultAutoDNS = in.DefaultAutoDNS
	out.DefaultDNSProxied = in.DefaultAutoDNS && in.DefaultDNSProxied
	if len(in.Zones) > 0 {
		out.Zones = append([]BoundMirrorZoneInput(nil), in.Zones...)
	}
	return out
}

// GetMirrorSettings returns active mirror settings hydrated with live DNS provider metadata.
func (m *RuntimeSettingsManager) GetMirrorSettings(ctx context.Context) (MirrorSettingsDTO, error) {
	m.mu.RLock()
	cur := m.mirrorSettings
	cur.Zones = append([]BoundMirrorZoneInput(nil), cur.Zones...)
	cat := m.providerCatalog
	m.mu.RUnlock()

	return m.hydrateMirrorSettings(ctx, cur, cat)
}

// UpdateMirrorSettings validates, persists, and returns hydrated mirror settings.
func (m *RuntimeSettingsManager) UpdateMirrorSettings(ctx context.Context, req UpdateMirrorSettingsRequest) (MirrorSettingsDTO, error) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	provByID, err := m.listDNSProvidersByID(ctx)
	if err != nil {
		return MirrorSettingsDTO{}, err
	}

	validated, err := validateMirrorSettingsRequest(req, provByID)
	if err != nil {
		return MirrorSettingsDTO{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
	}

	raw, err := json.Marshal(validated)
	if err != nil {
		return MirrorSettingsDTO{}, err
	}
	if err := m.store.UpsertAppSetting(ctx, &store.AppSetting{
		Key:       appSettingMirrorsKey,
		ValueJSON: string(raw),
	}); err != nil {
		return MirrorSettingsDTO{}, err
	}

	m.mu.Lock()
	m.mirrorSettings = validated
	cat := m.providerCatalog
	m.mu.Unlock()

	return m.hydrateMirrorSettings(ctx, validated, cat)
}

func (m *RuntimeSettingsManager) listDNSProvidersByID(ctx context.Context) (map[int64]store.Provider, error) {
	providers, err := m.store.ListProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list dns providers: %w", err)
	}
	provByID := make(map[int64]store.Provider, len(providers))
	for _, p := range providers {
		if strings.EqualFold(strings.TrimSpace(p.Category), "dns") {
			provByID[p.ID] = p
		}
	}
	return provByID, nil
}

func (m *RuntimeSettingsManager) hydrateMirrorSettings(
	ctx context.Context,
	cur persistedMirrorSettings,
	cat ProviderCatalog,
) (MirrorSettingsDTO, error) {
	provByID, err := m.listDNSProvidersByID(ctx)
	if err != nil {
		return MirrorSettingsDTO{}, err
	}
	if cat == nil {
		cat = ipmgmt.DefaultCatalog()
	}

	zones := make([]BoundMirrorZoneDTO, 0, len(cur.Zones))
	for _, z := range cur.Zones {
		dto := BoundMirrorZoneDTO{
			DNSProviderID: z.DNSProviderID,
			ZoneID:        z.ZoneID,
			ZoneName:      z.ZoneName,
			IsDefault:     z.IsDefault,
		}
		prov, ok := provByID[z.DNSProviderID]
		if !ok {
			dto.ProviderMissing = true
		} else {
			dto.ProviderName = prov.Name
			dto.ProviderKind = prov.Kind
			dto.CanManageTXT = providerKindSupportsTXT(cat, prov.Kind)
		}
		zones = append(zones, dto)
	}

	return MirrorSettingsDTO{
		Zones:               zones,
		SubdomainStrategy:   cur.SubdomainStrategy,
		SubdomainPrefix:     cur.SubdomainPrefix,
		DefaultTLSMode:      cur.DefaultTLSMode,
		DefaultACMEProvider: cur.DefaultACMEProvider,
		DefaultACMEEmail:    cur.DefaultACMEEmail,
		DefaultAutoDNS:      cur.DefaultAutoDNS,
		DefaultDNSProxied:   cur.DefaultDNSProxied,
	}, nil
}

func providerKindSupportsTXT(cat ProviderCatalog, kind string) bool {
	if cat != nil {
		if desc, ok := cat.GetDescriptor(kind); ok {
			return desc.Capabilities.CanManageTXT
		}
	}
	return strings.EqualFold(strings.TrimSpace(kind), "cloudflare")
}

func validateMirrorSettingsRequest(
	req UpdateMirrorSettingsRequest,
	provByID map[int64]store.Provider,
) (persistedMirrorSettings, error) {
	zones, hasCloudflareZone, err := validateBoundMirrorZones(req.Zones, provByID)
	if err != nil {
		return persistedMirrorSettings{}, err
	}
	strategy, prefix, err := validateMirrorNamingStrategy(req.SubdomainStrategy, req.SubdomainPrefix)
	if err != nil {
		return persistedMirrorSettings{}, err
	}
	tlsMode, acmeProv, acmeEmail, err := validateMirrorTLSDefaults(
		req.DefaultTLSMode,
		req.DefaultACMEProvider,
		req.DefaultACMEEmail,
	)
	if err != nil {
		return persistedMirrorSettings{}, err
	}
	proxied := req.DefaultAutoDNS && hasCloudflareZone &&
		tlsMode != store.MirrorTLSModeACMEALPN01 && req.DefaultDNSProxied

	return persistedMirrorSettings{
		Zones:               zones,
		SubdomainStrategy:   strategy,
		SubdomainPrefix:     prefix,
		DefaultTLSMode:      tlsMode,
		DefaultACMEProvider: acmeProv,
		DefaultACMEEmail:    acmeEmail,
		DefaultAutoDNS:      req.DefaultAutoDNS,
		DefaultDNSProxied:   proxied,
	}, nil
}

func validateBoundMirrorZones(
	rawZones []BoundMirrorZoneInput,
	provByID map[int64]store.Provider,
) ([]BoundMirrorZoneInput, bool, error) {
	if len(rawZones) > maxBoundMirrorZones {
		return nil, false, fmt.Errorf("zones must not exceed %d entries", maxBoundMirrorZones)
	}
	out := make([]BoundMirrorZoneInput, 0, len(rawZones))
	seen := make(map[string]struct{}, len(rawZones))
	hasDefault := false
	hasCloudflare := false

	for i, z := range rawZones {
		prov, ok := provByID[z.DNSProviderID]
		if !ok {
			return nil, false, fmt.Errorf("zones[%d].dns_provider_id %d not found or is not a DNS provider", i, z.DNSProviderID)
		}
		zoneName, err := normalizeAndValidateZoneName(z.ZoneName)
		if err != nil {
			return nil, false, fmt.Errorf("zones[%d].zone_name: %w", i, err)
		}
		zoneID, err := validateBoundZoneID(z.ZoneID)
		if err != nil {
			return nil, false, fmt.Errorf("zones[%d].zone_id: %w", i, err)
		}
		dedupKey := fmt.Sprintf("%d|%s|%s", z.DNSProviderID, zoneID, zoneName)
		if _, dup := seen[dedupKey]; dup {
			continue
		}
		seen[dedupKey] = struct{}{}

		isDef := z.IsDefault && !hasDefault
		if isDef {
			hasDefault = true
		}
		if strings.EqualFold(prov.Kind, "cloudflare") {
			hasCloudflare = true
		}
		out = append(out, BoundMirrorZoneInput{
			DNSProviderID: z.DNSProviderID,
			ZoneID:        zoneID,
			ZoneName:      zoneName,
			IsDefault:     isDef,
		})
	}
	if len(out) > 0 && !hasDefault {
		out[0].IsDefault = true
	}
	return out, hasCloudflare, nil
}

func validateMirrorNamingStrategy(rawStrategy, rawPrefix string) (string, string, error) {
	strategy := strings.TrimSpace(rawStrategy)
	if strategy == "" {
		strategy = mirrorStrategyWordPair
	}
	switch strategy {
	case mirrorStrategyWordPair, mirrorStrategyWordNumber, mirrorStrategyPrefixWord:
	default:
		return "", "", fmt.Errorf("unsupported subdomain_strategy %q", strategy)
	}

	prefix := strings.ToLower(strings.TrimSpace(rawPrefix))
	if strategy == mirrorStrategyPrefixWord {
		if prefix == "" {
			return "", "", errors.New("subdomain_prefix is required for prefix_word strategy")
		}
		if !mirrorPrefixLabelRE.MatchString(prefix) {
			return "", "", errors.New("subdomain_prefix must be 1..32 lowercase letters, digits, or hyphens")
		}
	} else if prefix != "" && !mirrorPrefixLabelRE.MatchString(prefix) {
		return "", "", errors.New("subdomain_prefix must be 1..32 lowercase letters, digits, or hyphens")
	}
	return strategy, prefix, nil
}

func validateMirrorTLSDefaults(rawTLS, rawACMEProv, rawEmail string) (string, string, string, error) {
	tlsMode := strings.TrimSpace(rawTLS)
	if tlsMode == "" {
		tlsMode = mirrorDefaultTLSAuto
	}
	switch tlsMode {
	case mirrorDefaultTLSAuto, store.MirrorTLSModeACMEDNS01, store.MirrorTLSModeACMEALPN01, store.MirrorTLSModeCustomPEM:
	default:
		return "", "", "", fmt.Errorf("unsupported default_tls_mode %q", tlsMode)
	}

	acmeProv := strings.ToLower(strings.TrimSpace(rawACMEProv))
	if acmeProv == "" {
		acmeProv = certs.ProviderLetsEncrypt
	}
	if _, err := certs.DirectoryURLForProvider(acmeProv); err != nil {
		return "", "", "", err
	}

	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email != "" {
		if len(email) > 254 || hasSettingsControlChars(email) {
			return "", "", "", errors.New("invalid default_acme_email")
		}
		addr, err := mail.ParseAddress(email)
		if err != nil || !strings.EqualFold(addr.Address, email) || !strings.Contains(email, "@") {
			return "", "", "", errors.New("invalid default_acme_email")
		}
	}
	return tlsMode, acmeProv, email, nil
}

func normalizeAndValidateZoneName(raw string) (string, error) {
	clean := strings.Trim(strings.ToLower(strings.TrimSpace(raw)), ".")
	if clean == "" || len(clean) > 240 || !strings.Contains(clean, ".") {
		return "", errors.New("must be a valid root domain name")
	}
	labels := strings.Split(clean, ".")
	last := labels[len(labels)-1]
	hasAlpha := false
	for _, r := range last {
		if r >= 'a' && r <= 'z' {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha {
		return "", errors.New("must be a valid root domain name")
	}
	for _, lbl := range labels {
		if !mirrorZoneLabelRE.MatchString(lbl) {
			return "", errors.New("must be a valid root domain name")
		}
	}
	return clean, nil
}

func validateBoundZoneID(raw string) (string, error) {
	zoneID := strings.TrimSpace(raw)
	if zoneID == "" {
		return "", nil
	}
	if len(zoneID) > 128 || hasSettingsControlChars(zoneID) || strings.ContainsAny(zoneID, "/?#\\ \t\r\n") {
		return "", errors.New("invalid zone_id")
	}
	return zoneID, nil
}
