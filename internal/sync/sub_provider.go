package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
)

var _ sub.Provider = (*SubProvider)(nil)

// GeneralSettings holds runtime-updatable subscription metadata and default node labels.
type GeneralSettings struct {
	SubBaseURL         string
	SubPrefix          string
	ProfileTitle       string
	ProfileUpdateHours int
	DefaultRelayLabel  string
	DefaultExitLabel   string
}

// SubProviderConfig configures SubProvider.
type SubProviderConfig struct {
	Store               *store.Store
	SubBaseURL          string
	SubPrefix           string
	ProfileTitle        string
	ProfileUpdateHours  int
	DefaultRelayLabel   string
	DefaultExitLabel    string
	GeneralSettingsFunc func() GeneralSettings
	PageConfigFunc      func() *sub.PageConfig
	XrayOptions         xray.SubscriptionOptions
	Clock               func() time.Time
}

// SubProvider implements internal/sub.Provider backed by SQLite store.Store and
// internal/xray.BuildSubscriptionEndpointsWithOptions. It never decrypts node
// REALITY private keys or upstream secrets.
type SubProvider struct {
	store               *store.Store
	baseURL             string
	prefix              string
	profileTitle        string
	profileUpdateHours  int
	defaultRelayLabel   string
	defaultExitLabel    string
	generalSettingsFunc func() GeneralSettings
	pageConfigFunc      func() *sub.PageConfig
	xrayOpts            xray.SubscriptionOptions
	now                 func() time.Time
}

// NewSubProvider validates cfg and constructs a read-only subscription Provider.
func NewSubProvider(cfg SubProviderConfig) (*SubProvider, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	baseURL, err := NormalizeSubBaseURL(cfg.SubBaseURL)
	if err != nil {
		return nil, err
	}
	prefix, err := NormalizeSubPrefix(cfg.SubPrefix)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(cfg.ProfileTitle)
	if title == "" {
		title = "Waygate"
	}
	updateHours := cfg.ProfileUpdateHours
	if updateHours <= 0 {
		updateHours = 12
	}
	clock := cfg.Clock
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	return &SubProvider{
		store:               cfg.Store,
		baseURL:             baseURL,
		prefix:              prefix,
		profileTitle:        title,
		profileUpdateHours:  updateHours,
		defaultRelayLabel:   strings.TrimSpace(cfg.DefaultRelayLabel),
		defaultExitLabel:    strings.TrimSpace(cfg.DefaultExitLabel),
		generalSettingsFunc: cfg.GeneralSettingsFunc,
		pageConfigFunc:      cfg.PageConfigFunc,
		xrayOpts:            cfg.XrayOptions,
		now:                 clock,
	}, nil
}

// NormalizeSubBaseURL validates and normalizes an http/https origin without path,
// query, fragment, userinfo, or control characters (allowing empty string).
// Delegates non-empty validation to sub.ValidateBaseURL so Admin/config writes and
// the subscription listener stay strictly aligned.
func NormalizeSubBaseURL(raw string) (string, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: sub_base_url contains control characters", ErrInvalidConfig)
		}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	normalized, err := sub.ValidateBaseURL(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return normalized, nil
}

// NormalizeSubPrefix validates and normalizes a subscription URL prefix fail-closed,
// rejecting reserved segments including "api" (allowing empty string).
func NormalizeSubPrefix(raw string) (string, error) {
	prefix := strings.TrimSpace(raw)
	if prefix == "" {
		return "", nil
	}
	normPrefix, err := sub.ValidatePrefix(prefix)
	if err != nil {
		return "", fmt.Errorf("%w: invalid sub_prefix: %w", ErrInvalidConfig, err)
	}
	for _, seg := range strings.Split(normPrefix, "/") {
		if strings.EqualFold(seg, "api") {
			return "", fmt.Errorf("%w: sub_prefix must not contain api segment", ErrInvalidConfig)
		}
	}
	return normPrefix, nil
}

func (p *SubProvider) resolveGeneralSettings() (GeneralSettings, error) {
	gs := GeneralSettings{
		SubBaseURL:         p.baseURL,
		SubPrefix:          p.prefix,
		ProfileTitle:       p.profileTitle,
		ProfileUpdateHours: p.profileUpdateHours,
		DefaultRelayLabel:  p.defaultRelayLabel,
		DefaultExitLabel:   p.defaultExitLabel,
	}
	if p.generalSettingsFunc == nil {
		return gs, nil
	}
	dyn := p.generalSettingsFunc()
	baseURL, err := NormalizeSubBaseURL(dyn.SubBaseURL)
	if err != nil {
		return GeneralSettings{}, err
	}
	prefix, err := NormalizeSubPrefix(dyn.SubPrefix)
	if err != nil {
		return GeneralSettings{}, err
	}
	gs.SubBaseURL = baseURL
	if prefix != "" {
		gs.SubPrefix = prefix
	}
	if title := strings.TrimSpace(dyn.ProfileTitle); title != "" {
		gs.ProfileTitle = title
	}
	if dyn.ProfileUpdateHours > 0 {
		gs.ProfileUpdateHours = dyn.ProfileUpdateHours
	}
	if relay := strings.TrimSpace(dyn.DefaultRelayLabel); relay != "" {
		gs.DefaultRelayLabel = relay
	}
	if exit := strings.TrimSpace(dyn.DefaultExitLabel); exit != "" {
		gs.DefaultExitLabel = exit
	}
	return gs, nil
}

func (p *SubProvider) resolvePageConfig() *sub.PageConfig {
	if p.pageConfigFunc == nil {
		return nil
	}
	pc := p.pageConfigFunc()
	if pc == nil {
		return nil
	}
	cp := *pc
	if pc.EnabledApps != nil {
		cp.EnabledApps = append([]string(nil), pc.EnabledApps...)
	}
	return &cp
}

// GetProfileByToken loads the subscription + parent user for subToken from SQLite,
// forces StatusDisabled fail-closed if the parent user is disabled, and (when active)
// builds deterministic public VLESS endpoints excluding disabled nodes and blackhole slots.
func (p *SubProvider) GetProfileByToken(ctx context.Context, subToken string) (*sub.Profile, error) {
	if !sub.ValidateSubToken(subToken) {
		return nil, sub.ErrNotFound
	}

	s, err := p.store.GetSubscriptionBySubToken(ctx, subToken)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, sub.ErrNotFound
		}
		return nil, fmt.Errorf("sync: lookup subscription by sub token: %w", err)
	}

	gs, err := p.resolveGeneralSettings()
	if err != nil {
		return nil, err
	}

	status := mapStoreUserStatus(s.Status)
	if s.UserStatus != xray.UserStatusActive {
		status = sub.StatusDisabled
	}

	profile := &sub.Profile{
		Username:            s.Username,
		OwnerDisplayName:    s.UserDisplayName,
		SubscriptionName:    s.Name,
		VLESSUUID:           s.VLESSUUID,
		SubToken:            s.SubToken,
		Status:              status,
		TrafficLimitBytes:   s.TrafficLimitBytes,
		TrafficUsedBytes:    s.TrafficUsedBytes,
		ExpireAt:            s.ExpireAt,
		ProfileTitle:        gs.ProfileTitle,
		PageConfig:          p.resolvePageConfig(),
		UpdateIntervalHours: gs.ProfileUpdateHours,
		SubscriptionURL:     buildSubscriptionURL(gs.SubBaseURL, gs.SubPrefix, s.SubToken),
	}

	effective := sub.EffectiveStatus(profile, p.now().UTC())
	profile.Status = effective
	if effective != sub.StatusActive {
		// Fail closed: inactive profiles never include proxy endpoints.
		return profile, nil
	}

	eps, err := p.buildProfileEndpoints(ctx, s, gs)
	if err != nil {
		return nil, err
	}
	profile.Endpoints = eps
	return profile, nil
}

func (p *SubProvider) buildProfileEndpoints(ctx context.Context, s *store.Subscription, gs GeneralSettings) ([]sub.Endpoint, error) {
	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return nil, fmt.Errorf("sync: list enabled nodes for subscription: %w", err)
	}
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains for subscription: %w", err)
	}

	nodeConfigs, err := buildSubNodeConfigs(nodes, gs.DefaultRelayLabel, gs.DefaultExitLabel)
	if err != nil {
		return nil, err
	}

	var xrayEps []xray.SubscriptionEndpoint
	if len(chains) > 0 {
		subChains, scErr := p.store.ListSubscriptionChains(ctx, s.ID)
		if scErr != nil {
			return nil, fmt.Errorf("sync: list subscription chains: %w", scErr)
		}
		chainConfigs := buildSubChainConfigs(chains)
		bindings := make([]xray.SubscriptionBinding, 0, len(subChains))
		for _, sc := range subChains {
			bindings = append(bindings, xray.SubscriptionBinding{
				XrayEmail:  s.XrayEmail,
				SubToken:   s.SubToken,
				ChainID:    sc.ChainID,
				ClientUUID: sc.ClientUUID,
				Status:     xray.UserStatusActive,
				Enabled:    true,
			})
		}
		xrayEps = xray.BuildSubscriptionEndpointsFromChains(nodeConfigs, chainConfigs, bindings, p.xrayOpts)
	} else {
		slots, slErr := p.store.ListEgressSlots(ctx)
		if slErr != nil {
			return nil, fmt.Errorf("sync: list egress slots for subscription: %w", slErr)
		}
		slotConfigs := buildSubSlotConfigs(slots)
		xrayEps = xray.BuildSubscriptionEndpointsWithOptions(
			nodeConfigs,
			slotConfigs,
			xray.UserEntry{
				Username:     s.XrayEmail,
				VLESSUUID:    s.VLESSUUID,
				Status:       xray.UserStatusActive,
				AssignedSlot: s.AssignedSlot,
				AllowDirect:  s.AllowDirect,
			},
			p.xrayOpts,
		)
	}

	eps := make([]sub.Endpoint, 0, len(xrayEps))
	for _, ep := range xrayEps {
		eps = append(eps, sub.Endpoint{
			Label:         ep.Label,
			Role:          ep.Role,
			Host:          ep.Host,
			Port:          ep.Port,
			SNI:           ep.SNI,
			PublicKey:     ep.PublicKey,
			ShortID:       ep.ShortID,
			Fingerprint:   ep.Fingerprint,
			Transport:     ep.Transport,
			Flow:          ep.Flow,
			XHTTPPath:     ep.XHTTPPath,
			XHTTPMode:     ep.XHTTPMode,
			XPaddingBytes: ep.XPaddingBytes,
			Slot:          ep.Slot,
			Family:        ep.Family,
			ClientUUID:    ep.ClientUUID,
		})
	}
	return eps, nil
}

func buildSubChainConfigs(chains []store.Chain) []xray.ChainConfig {
	out := make([]xray.ChainConfig, 0, len(chains))
	for _, c := range chains {
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		cc := xray.ChainConfig{
			ID:         c.ID,
			Name:       c.Name,
			Label:      c.Label,
			EntryPort:  c.EntryPort,
			EgressMode: c.EgressMode,
			GatewayID:  gwID,
			Enabled:    c.Enabled,
			Hops:       make([]xray.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			cc.Hops[i] = xray.ChainHopConfig{
				HopOrder:      h.HopOrder,
				NodeID:        h.NodeID,
				TransitFamily: h.TransitFamily,
				TransitUUID:   h.TransitUUID,
			}
		}
		out = append(out, cc)
	}
	return out
}

func buildSubNodeConfigs(nodes []store.Node, defaultRelayLabel, defaultExitLabel string) ([]xray.NodeConfig, error) {
	nodeConfigs := make([]xray.NodeConfig, 0, len(nodes))
	for _, n := range nodes {
		slotPorts, err := parseRelaySlotPorts(n.RelaySlotPortsJSON)
		if err != nil {
			return nil, fmt.Errorf("sync: parse relay_slot_ports for node %q: %w", n.Name, err)
		}
		labelBase := n.HostLabelBase
		if strings.TrimSpace(labelBase) == "" {
			switch n.Role {
			case xray.RoleRelay:
				labelBase = defaultRelayLabel
			case xray.RoleExit:
				labelBase = defaultExitLabel
			}
		}
		nodeConfigs = append(nodeConfigs, xray.NodeConfig{
			ID:               n.ID,
			Name:             n.Name,
			Role:             n.Role,
			PublicIPv4:       n.PublicIPv4,
			PublicIPv6:       n.PublicIPv6,
			PublicDomain:     n.PublicDomain,
			PublishIPv6:      n.PublishIPv6,
			WGIP:             n.WGIP,
			RealitySNI:       n.RealitySNI,
			ExitSNIMux:       n.ExitSNIMux,
			DirectPort:       n.DirectPort,
			TransitPort:      n.TransitPort,
			RelaySlotPorts:   slotPorts,
			ClientTransport:  n.ClientTransport,
			TargetExitNodeID: derefInt64(n.TargetExitNodeID),
			RealityPublicKey: n.RealityPublicKey,
			RealityShortID:   n.RealityShortID,
			HostLabelBase:    labelBase,
			Enabled:          n.Enabled,
		})
	}
	return nodeConfigs, nil
}

func buildSubSlotConfigs(slots []store.EgressSlot) []xray.EgressSlot {
	slotConfigs := make([]xray.EgressSlot, 0, len(slots))
	for _, sl := range slots {
		slotConfigs = append(slotConfigs, xray.EgressSlot{
			Slot:        sl.Slot,
			Mode:        sl.Mode,
			TransitUUID: sl.TransitUUID,
			Label:       sl.Label,
		})
	}
	return slotConfigs
}

func buildSubscriptionURL(baseURL, prefix, subToken string) string {
	if baseURL == "" || prefix == "" {
		return ""
	}
	return baseURL + "/" + prefix + "/" + subToken
}

func mapStoreUserStatus(raw string) sub.UserStatus {
	switch raw {
	case xray.UserStatusActive:
		return sub.StatusActive
	case xray.UserStatusDisabled:
		return sub.StatusDisabled
	case xray.UserStatusExpired:
		return sub.StatusExpired
	case xray.UserStatusLimited:
		return sub.StatusLimited
	default:
		return sub.StatusDisabled
	}
}
