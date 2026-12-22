package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/core"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/xray"
)

var _ sub.Provider = (*SubProvider)(nil)

// GeneralSettings holds runtime-updatable subscription metadata.
type GeneralSettings struct {
	SubBaseURL         string
	SubMirrorURLs      []string
	SubPrefix          string
	ProfileTitle       string
	ProfileUpdateHours int
}

// SubProviderConfig configures SubProvider.
type SubProviderConfig struct {
	Store               *store.Store
	SubBaseURL          string
	SubMirrorURLs       []string
	SubPrefix           string
	ProfileTitle        string
	ProfileUpdateHours  int
	GeneralSettingsFunc func() GeneralSettings
	PageConfigFunc      func() *sub.PageConfig
	XrayOptions         xray.SubscriptionOptions
	XrayOptionsFunc     func() xray.SubscriptionOptions
	RenderOptionsFunc   func() *sub.RenderOptions
	Clock               func() time.Time
}

// SubProvider implements internal/sub.Provider backed by PostgreSQL store.Store and
// internal/xray.BuildSubscriptionEndpointsFromChains. It never decrypts node
// REALITY private keys or gateway secrets.
type SubProvider struct {
	store               *store.Store
	baseURL             string
	mirrorURLs          []string
	prefix              string
	profileTitle        string
	profileUpdateHours  int
	generalSettingsFunc func() GeneralSettings
	pageConfigFunc      func() *sub.PageConfig
	xrayOpts            xray.SubscriptionOptions
	xrayOptionsFunc     func() xray.SubscriptionOptions
	renderOptionsFunc   func() *sub.RenderOptions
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
	mirrorURLs, err := NormalizeSubMirrorURLs(cfg.SubMirrorURLs, baseURL)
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
		mirrorURLs:          mirrorURLs,
		prefix:              prefix,
		profileTitle:        title,
		profileUpdateHours:  updateHours,
		generalSettingsFunc: cfg.GeneralSettingsFunc,
		pageConfigFunc:      cfg.PageConfigFunc,
		xrayOpts:            cfg.XrayOptions,
		xrayOptionsFunc:     cfg.XrayOptionsFunc,
		renderOptionsFunc:   cfg.RenderOptionsFunc,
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

// NormalizeSubMirrorURLs validates and normalizes optional mirror base URLs fail-closed,
// rejecting invalid origins, empty entries, duplicates, duplicates of primaryBaseURL,
// and lists exceeding sub.MaxMirrorURLs.
func NormalizeSubMirrorURLs(raw []string, primaryBaseURL string) ([]string, error) {
	if len(raw) > sub.MaxMirrorURLs {
		return nil, fmt.Errorf("%w: sub_mirror_urls must not exceed %d entries", ErrInvalidConfig, sub.MaxMirrorURLs)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw)+1)
	if primaryBaseURL != "" {
		seen[strings.ToLower(primaryBaseURL)] = struct{}{}
	}
	out := make([]string, 0, len(raw))
	for i, entry := range raw {
		norm, err := NormalizeSubBaseURL(entry)
		if err != nil {
			return nil, fmt.Errorf("%w: sub_mirror_urls[%d]: %w", ErrInvalidConfig, i, err)
		}
		if norm == "" {
			return nil, fmt.Errorf("%w: sub_mirror_urls[%d] must not be empty", ErrInvalidConfig, i)
		}
		key := strings.ToLower(norm)
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("%w: sub_mirror_urls[%d] duplicates sub_base_url or another mirror", ErrInvalidConfig, i)
		}
		seen[key] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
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
		SubMirrorURLs:      append([]string(nil), p.mirrorURLs...),
		SubPrefix:          p.prefix,
		ProfileTitle:       p.profileTitle,
		ProfileUpdateHours: p.profileUpdateHours,
	}
	if p.generalSettingsFunc == nil {
		return gs, nil
	}
	dyn := p.generalSettingsFunc()
	baseURL, err := NormalizeSubBaseURL(dyn.SubBaseURL)
	if err != nil {
		return GeneralSettings{}, err
	}
	mirrorURLs, err := NormalizeSubMirrorURLs(dyn.SubMirrorURLs, baseURL)
	if err != nil {
		return GeneralSettings{}, err
	}
	prefix, err := NormalizeSubPrefix(dyn.SubPrefix)
	if err != nil {
		return GeneralSettings{}, err
	}
	gs.SubBaseURL = baseURL
	gs.SubMirrorURLs = mirrorURLs
	if prefix != "" {
		gs.SubPrefix = prefix
	}
	if title := strings.TrimSpace(dyn.ProfileTitle); title != "" {
		gs.ProfileTitle = title
	}
	if dyn.ProfileUpdateHours > 0 {
		gs.ProfileUpdateHours = dyn.ProfileUpdateHours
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

func (p *SubProvider) resolveXrayOptions() xray.SubscriptionOptions {
	opts := p.xrayOpts
	if p.xrayOptionsFunc != nil {
		dyn := p.xrayOptionsFunc()
		if dyn.Fingerprint != "" {
			opts.Fingerprint = dyn.Fingerprint
		}
		if dyn.XHTTPPath != "" {
			opts.XHTTPPath = dyn.XHTTPPath
		}
		if dyn.XHTTPMode != "" {
			opts.XHTTPMode = dyn.XHTTPMode
		}
		if dyn.XPaddingBytes != "" {
			opts.XPaddingBytes = dyn.XPaddingBytes
		}
		if dyn.SpiderX != "" {
			opts.SpiderX = dyn.SpiderX
		}
	}
	return opts
}

func (p *SubProvider) resolveRenderOptions() *sub.RenderOptions {
	if p == nil || p.renderOptionsFunc == nil {
		return nil
	}
	ro := p.renderOptionsFunc()
	if ro == nil {
		return nil
	}
	if ro.ClashTemplate == "" && ro.SingboxTemplate == "" && ro.XrayJSONTemplate == "" {
		return nil
	}
	copied := *ro
	return &copied
}

// GetProfileByToken loads the subscription + parent user for subToken from PostgreSQL,
// forces StatusDisabled fail-closed if the parent user is disabled, and (when active)
// builds deterministic public VLESS endpoints from enabled non-blackhole chains.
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
		RenderOptions:       p.resolveRenderOptions(),
		UpdateIntervalHours: gs.ProfileUpdateHours,
		SubscriptionURL:     buildSubscriptionURL(gs.SubBaseURL, gs.SubPrefix, s.SubToken),
		MirrorURLs:          buildSubscriptionMirrorURLs(gs.SubMirrorURLs, gs.SubPrefix, s.SubToken),
	}

	effective := sub.EffectiveStatus(profile, p.now().UTC())
	profile.Status = effective
	if effective != sub.StatusActive {
		// Fail closed: inactive profiles never include proxy endpoints.
		return profile, nil
	}

	eps, err := p.buildProfileEndpoints(ctx, s)
	if err != nil {
		return nil, err
	}
	profile.Endpoints = eps
	return profile, nil
}

func (p *SubProvider) buildProfileEndpoints(ctx context.Context, s *store.Subscription) ([]sub.Endpoint, error) {
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains for subscription: %w", err)
	}
	if len(chains) == 0 {
		return nil, nil
	}

	nodes, err := p.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
	if err != nil {
		return nil, fmt.Errorf("sync: list enabled nodes for subscription: %w", err)
	}
	subChains, scErr := p.store.ListSubscriptionChains(ctx, s.ID)
	if scErr != nil {
		return nil, fmt.Errorf("sync: list subscription chains: %w", scErr)
	}
	if len(subChains) == 0 {
		return nil, nil
	}

	nodeConfigs := buildSubNodeConfigs(nodes)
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
	xrayOpts := p.resolveXrayOptions()
	xrayEps := xray.BuildSubscriptionEndpointsFromChains(nodeConfigs, chainConfigs, bindings, xrayOpts)
	return buildSubEndpointsFromXray(xrayEps, chainConfigs, nodeConfigs, xrayOpts), nil
}

func buildSubEndpointsFromXray(
	xrayEps []xray.SubscriptionEndpoint,
	chainConfigs []xray.ChainConfig,
	nodeConfigs []xray.NodeConfig,
	xrayOpts xray.SubscriptionOptions,
) []sub.Endpoint {
	chainByID := make(map[int64]xray.ChainConfig, len(chainConfigs))
	for _, cc := range chainConfigs {
		chainByID[cc.ID] = cc
	}
	nodeCfgByID := make(map[int64]xray.NodeConfig, len(nodeConfigs))
	for _, nc := range nodeConfigs {
		nodeCfgByID[nc.ID] = nc
	}

	eps := make([]sub.Endpoint, 0, len(xrayEps))
	for _, ep := range xrayEps {
		sec := ep.Security
		if sec == "" {
			sec = sub.SecurityReality
		}
		var alpn []string
		if len(ep.ALPN) > 0 {
			alpn = append([]string(nil), ep.ALPN...)
		}
		proto := ep.Protocol
		if proto == "" {
			proto = sub.ProtocolVLESS
		}
		subEP := sub.Endpoint{
			Protocol:                 proto,
			Label:                    ep.Label,
			Host:                     ep.Host,
			Port:                     ep.Port,
			SNI:                      ep.SNI,
			ALPN:                     alpn,
			PublicKey:                ep.PublicKey,
			ShortID:                  ep.ShortID,
			Fingerprint:              ep.Fingerprint,
			SpiderX:                  ep.SpiderX,
			Transport:                ep.Transport,
			HTTPHost:                 ep.HTTPHost,
			Encryption:               "none",
			Flow:                     ep.Flow,
			Security:                 sec,
			XHTTPPath:                ep.XHTTPPath,
			XHTTPMode:                ep.XHTTPMode,
			XPaddingBytes:            ep.XPaddingBytes,
			XMux:                     mapXrayXMuxToSub(ep.XMux),
			XHTTPExtra:               mapXrayXHTTPExtraToSub(ep.XHTTPExtra),
			Family:                   ep.Family,
			ClientUUID:               ep.ClientUUID,
			Password:                 ep.Password,
			TLSInsecure:              ep.TLSInsecure,
			PortHopping:              ep.PortHopping,
			Obfs:                     ep.Obfs,
			ObfsPassword:             ep.ObfsPassword,
			UpMbps:                   ep.UpMbps,
			DownMbps:                 ep.DownMbps,
			CongestionControl:        ep.CongestionControl,
			UDPRelayMode:             ep.UDPRelayMode,
			ZeroRTTHandshake:         ep.ZeroRTTHandshake,
			IdleSessionCheckInterval: ep.IdleSessionCheckInterval,
			IdleSessionTimeout:       ep.IdleSessionTimeout,
			MinIdleSession:           ep.MinIdleSession,
			SourceCoreType:           ep.SourceCoreType,
			EntryCoreType:            ep.EntryCoreType,
		}
		enrichEndpointFromTerminatingCore(&subEP, chainByID[ep.ChainID], nodeCfgByID, xrayOpts)
		eps = append(eps, subEP)
	}
	return eps
}

func mapXrayXHTTPExtraToSub(src *xray.SubscriptionXHTTPExtra) *sub.XHTTPExtra {
	if src == nil || len(src.DownloadSettings) == 0 {
		return nil
	}
	return &sub.XHTTPExtra{
		DownloadSettings: src.DownloadSettings,
	}
}

func enrichEndpointFromTerminatingCore(
	subEP *sub.Endpoint,
	chain xray.ChainConfig,
	nodeCfgByID map[int64]xray.NodeConfig,
	opts xray.SubscriptionOptions,
) {
	if subEP == nil || subEP.Protocol != sub.ProtocolVLESS {
		return
	}
	termID := findTerminatingNodeID(chain, nodeCfgByID)
	if termID <= 0 {
		return
	}
	nc, ok := nodeCfgByID[termID]
	if !ok || normalizeNodeCoreType(nc.CoreType) != core.CoreTypeXray {
		return
	}
	termNode := &nc

	xCfg, err := driverxray.CoreConfigFromNode(*termNode)
	if err != nil {
		return
	}
	if subEP.Security == sub.SecurityReality && subEP.SpiderX == "" {
		subEP.SpiderX = firstNonEmpty(xCfg.SpiderX, opts.SpiderX)
	}
	if sock := mapCoreSockoptToSub(xCfg); sock != nil {
		subEP.Sockopt = sock
	}
}

func mapXrayXMuxToSub(src *xray.XHTTPXMuxSettings) *sub.XHTTPXMux {
	if src == nil {
		return nil
	}
	return &sub.XHTTPXMux{
		MaxConcurrency:   src.MaxConcurrency,
		MaxConnections:   src.MaxConnections,
		CMaxReuseTimes:   src.CMaxReuseTimes,
		HMaxRequestTimes: src.HMaxRequestTimes,
		HMaxReusableSecs: src.HMaxReusableSecs,
		HKeepAlivePeriod: int(src.HKeepAlivePeriod),
	}
}

func mapCoreSockoptToSub(xCfg core.XrayCoreConfig) *sub.ClientSockopt {
	if xCfg.Sockopt == nil {
		return nil
	}
	var out sub.ClientSockopt
	hasField := false
	if xCfg.Sockopt.TCPKeepAliveInterval != nil && *xCfg.Sockopt.TCPKeepAliveInterval > 0 {
		out.TCPKeepAliveInterval = *xCfg.Sockopt.TCPKeepAliveInterval
		hasField = true
	}
	if xCfg.Sockopt.TCPKeepAliveIdle != nil && *xCfg.Sockopt.TCPKeepAliveIdle > 0 {
		out.TCPKeepAliveIdle = *xCfg.Sockopt.TCPKeepAliveIdle
		hasField = true
	}
	if xCfg.Sockopt.TCPFastOpen != nil {
		v := *xCfg.Sockopt.TCPFastOpen
		out.TCPFastOpen = &v
		hasField = true
	}
	if !hasField {
		return nil
	}
	return &out
}

func buildSubChainConfigs(chains []store.Chain) []xray.ChainConfig {
	out := make([]xray.ChainConfig, 0, len(chains))
	for _, c := range chains {
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		cc := xray.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        gwID,
			Enabled:          c.Enabled,
			Hops:             make([]xray.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			kind := h.Kind
			if h.IsGateway() {
				kind = xray.ChainHopKindGateway
			} else if h.IsNode() {
				kind = xray.ChainHopKindNode
			}
			cc.Hops[i] = xray.ChainHopConfig{
				HopOrder:                  h.HopOrder,
				Kind:                      kind,
				NodeID:                    h.NodeIDValue(),
				GatewayID:                 h.GatewayIDValue(),
				TransitFamily:             h.TransitFamily,
				TransitInboundTag:         h.TransitInboundTag,
				FallbackTransitInboundTag: h.FallbackTransitInboundTag,
				TransitUUID:               h.TransitUUID,
			}
		}
		out = append(out, cc)
	}
	return out
}

func buildSubNodeConfigs(nodes []store.Node) []xray.NodeConfig {
	nodeConfigs := make([]xray.NodeConfig, 0, len(nodes))
	for _, n := range nodes {
		nodeConfigs = append(nodeConfigs, xray.NodeConfig{
			ID:               n.ID,
			Name:             n.Name,
			CoreType:         normalizeNodeCoreType(n.CoreType),
			CoreConfigJSON:   n.CoreConfigJSON,
			ConfigMode:       normalizeNodeConfigMode(n.ConfigMode),
			PublicIPv4:       n.PublicIPv4,
			PublicIPv6:       n.PublicIPv6,
			PublicDomain:     n.PublicDomain,
			PublishIPv6:      n.PublishIPv6,
			WGIP:             n.WGIP,
			RealitySNI:       n.RealitySNI,
			ExitSNIMux:       n.ExitSNIMux,
			DirectPort:       n.DirectPort,
			TransitPort:      n.TransitPort,
			ClientTransport:  n.ClientTransport,
			TransitTransport: n.TransitTransport,
			RealityPublicKey: n.RealityPublicKey,
			RealityShortID:   n.RealityShortID,
			HostLabelBase:    n.HostLabelBase,
			Enabled:          n.Enabled,
		})
	}
	return nodeConfigs
}

func buildSubscriptionURL(baseURL, prefix, subToken string) string {
	if baseURL == "" || prefix == "" {
		return ""
	}
	return baseURL + "/" + prefix + "/" + subToken
}

func buildSubscriptionMirrorURLs(mirrorBaseURLs []string, prefix, subToken string) []string {
	if len(mirrorBaseURLs) == 0 || prefix == "" {
		return nil
	}
	out := make([]string, 0, len(mirrorBaseURLs))
	for _, baseURL := range mirrorBaseURLs {
		if u := buildSubscriptionURL(baseURL, prefix, subToken); u != "" {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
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
