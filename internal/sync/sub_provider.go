package sync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
)

var _ sub.Provider = (*SubProvider)(nil)

// SubProviderConfig configures SubProvider.
type SubProviderConfig struct {
	Store              *store.Store
	SubBaseURL         string
	SubPrefix          string
	ProfileTitle       string
	ProfileUpdateHours int
	DefaultRelayLabel  string
	DefaultExitLabel   string
	XrayOptions        xray.SubscriptionOptions
	Clock              func() time.Time
}

// SubProvider implements internal/sub.Provider backed by SQLite store.Store and
// internal/xray.BuildSubscriptionEndpointsWithOptions. It never decrypts node
// REALITY private keys or upstream secrets.
type SubProvider struct {
	store              *store.Store
	baseURL            string
	prefix             string
	profileTitle       string
	profileUpdateHours int
	defaultRelayLabel  string
	defaultExitLabel   string
	xrayOpts           xray.SubscriptionOptions
	now                func() time.Time
}

// NewSubProvider validates cfg and constructs a read-only subscription Provider.
func NewSubProvider(cfg SubProviderConfig) (*SubProvider, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: store is required", ErrInvalidConfig)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.SubBaseURL), "/")
	if baseURL != "" {
		for _, r := range baseURL {
			if r < 0x20 || r == 0x7f {
				return nil, fmt.Errorf("%w: sub_base_url contains control characters", ErrInvalidConfig)
			}
		}
		u, err := url.Parse(baseURL)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid sub_base_url", ErrInvalidConfig)
		}
		scheme := strings.ToLower(u.Scheme)
		if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("%w: sub_base_url must be a clean http/https origin", ErrInvalidConfig)
		}
		baseURL = scheme + "://" + u.Host
	}
	prefix := strings.TrimSpace(cfg.SubPrefix)
	if prefix != "" {
		normPrefix, err := sub.ValidatePrefix(prefix)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid sub_prefix: %v", ErrInvalidConfig, err)
		}
		for _, seg := range strings.Split(normPrefix, "/") {
			if strings.EqualFold(seg, "api") {
				return nil, fmt.Errorf("%w: sub_prefix must not contain api segment", ErrInvalidConfig)
			}
		}
		prefix = normPrefix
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
		store:              cfg.Store,
		baseURL:            baseURL,
		prefix:             prefix,
		profileTitle:       title,
		profileUpdateHours: updateHours,
		defaultRelayLabel:  strings.TrimSpace(cfg.DefaultRelayLabel),
		defaultExitLabel:   strings.TrimSpace(cfg.DefaultExitLabel),
		xrayOpts:           cfg.XrayOptions,
		now:                clock,
	}, nil
}

// GetProfileByToken loads the user for subToken from SQLite, evaluates their effective
// subscription status fail-closed, and (when active) builds deterministic public VLESS
// endpoints excluding disabled nodes and blackhole egress slots.
func (p *SubProvider) GetProfileByToken(ctx context.Context, subToken string) (*sub.Profile, error) {
	if !sub.ValidateSubToken(subToken) {
		return nil, sub.ErrNotFound
	}

	u, err := p.store.GetUserBySubToken(ctx, subToken)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, sub.ErrNotFound
		}
		return nil, fmt.Errorf("sync: lookup user by sub token: %w", err)
	}

	profile := &sub.Profile{
		Username:            u.Username,
		VLESSUUID:           u.VLESSUUID,
		SubToken:            u.SubToken,
		Status:              mapStoreUserStatus(u.Status),
		TrafficLimitBytes:   u.TrafficLimitBytes,
		TrafficUsedBytes:    u.TrafficUsedBytes,
		ExpireAt:            u.ExpireAt,
		ProfileTitle:        p.profileTitle,
		UpdateIntervalHours: p.profileUpdateHours,
		SubscriptionURL:     p.buildSubscriptionURL(u.SubToken),
	}

	now := p.now().UTC()
	effective := sub.EffectiveStatus(profile, now)
	profile.Status = effective
	if effective != sub.StatusActive {
		// Fail closed: inactive profiles never include proxy endpoints.
		return profile, nil
	}

	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return nil, fmt.Errorf("sync: list enabled nodes for subscription: %w", err)
	}
	slots, err := p.store.ListEgressSlots(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list egress slots for subscription: %w", err)
	}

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
				labelBase = p.defaultRelayLabel
			case xray.RoleExit:
				labelBase = p.defaultExitLabel
			}
		}
		nodeConfigs = append(nodeConfigs, xray.NodeConfig{
			ID:               n.ID,
			Name:             n.Name,
			Role:             n.Role,
			PublicIPv4:       n.PublicIPv4,
			PublicIPv6:       n.PublicIPv6,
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

	slotConfigs := make([]xray.EgressSlot, 0, len(slots))
	for _, sl := range slots {
		slotConfigs = append(slotConfigs, xray.EgressSlot{
			Slot:        sl.Slot,
			Mode:        sl.Mode,
			TransitUUID: sl.TransitUUID,
			Label:       sl.Label,
		})
	}

	xrayEps := xray.BuildSubscriptionEndpointsWithOptions(
		nodeConfigs,
		slotConfigs,
		xray.UserEntry{
			Username:     u.Username,
			VLESSUUID:    u.VLESSUUID,
			Status:       xray.UserStatusActive,
			AssignedSlot: u.AssignedSlot,
			AllowDirect:  u.AllowDirect,
		},
		p.xrayOpts,
	)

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
		})
	}
	profile.Endpoints = eps
	return profile, nil
}

func (p *SubProvider) buildSubscriptionURL(subToken string) string {
	if p.baseURL == "" {
		return ""
	}
	if p.prefix == "" {
		return p.baseURL + "/" + subToken
	}
	return p.baseURL + "/" + p.prefix + "/" + subToken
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
