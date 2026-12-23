package sync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	defaultSubTopologyCacheTTL = 30 * time.Second
	subTopologyLoadTimeout     = 10 * time.Second
)

type subTopologyCacheEntry struct {
	revision    uint64
	loadedAt    time.Time
	xrayOpts    topology.SubscriptionOptions
	compiled    *topology.CompiledSubscriptionTopology
	groupChains []store.AccessGroupChain
	hasChains   bool
}

var (
	_ sub.Provider         = (*SubProvider)(nil)
	_ sub.DeviceTracker    = (*SubProvider)(nil)
	_ sub.HWIDModeProvider = (*SubProvider)(nil)
)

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
	Registry            *core.Registry
	SubBaseURL          string
	SubMirrorURLs       []string
	SubPrefix           string
	ProfileTitle        string
	ProfileUpdateHours  int
	GeneralSettingsFunc func() GeneralSettings
	PageConfigFunc      func() *sub.PageConfig
	XrayOptions         topology.SubscriptionOptions
	XrayOptionsFunc     func() topology.SubscriptionOptions
	RenderOptionsFunc   func() *sub.RenderOptions
	Clock               func() time.Time
	// TopologyCacheTTL bounds how long SubProvider caches cluster nodes and chains
	// in memory between explicit Invalidate calls (default 30s; negative disables caching).
	TopologyCacheTTL time.Duration
}

// SubProvider implements internal/sub.Provider backed by PostgreSQL store.Store and
// internal/topology.BuildSubscriptionEndpointsFromChains. It never decrypts node
// REALITY private keys or gateway secrets.
type SubProvider struct {
	store               *store.Store
	registry            *core.Registry
	baseURL             string
	mirrorURLs          []string
	prefix              string
	profileTitle        string
	profileUpdateHours  int
	generalSettingsFunc func() GeneralSettings
	pageConfigFunc      func() *sub.PageConfig
	xrayOpts            topology.SubscriptionOptions
	xrayOptionsFunc     func() topology.SubscriptionOptions
	renderOptionsFunc   func() *sub.RenderOptions
	now                 func() time.Time

	topoMu       sync.RWMutex
	topoTTL      time.Duration
	topoRev      uint64
	topoEntry    *subTopologyCacheEntry
	topoFlight   singleflight.Group
	topoLoads    atomic.Int64
	topoCompiles atomic.Int64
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
	topoTTL := cfg.TopologyCacheTTL
	if topoTTL == 0 {
		topoTTL = defaultSubTopologyCacheTTL
	}
	return &SubProvider{
		store:               cfg.Store,
		registry:            cfg.Registry,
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
		topoTTL:             topoTTL,
	}, nil
}

func (p *SubProvider) effectiveRegistry() *core.Registry {
	if p == nil {
		return effectiveCoreRegistry(nil)
	}
	return effectiveCoreRegistry(p.registry)
}

// Invalidate bumps the topology cache revision and drops any cached cluster
// topology snapshot so the next subscription fetch reloads fresh nodes and chains.
func (p *SubProvider) Invalidate() {
	if p == nil {
		return
	}
	p.topoMu.Lock()
	p.topoRev++
	p.topoEntry = nil
	p.topoMu.Unlock()
}

// TopologyCacheRevision returns the current monotonic invalidation revision counter.
func (p *SubProvider) TopologyCacheRevision() uint64 {
	if p == nil {
		return 0
	}
	p.topoMu.RLock()
	rev := p.topoRev
	p.topoMu.RUnlock()
	return rev
}

// TopologyCacheLoads returns the number of PostgreSQL topology loads performed by SubProvider.
func (p *SubProvider) TopologyCacheLoads() int64 {
	if p == nil {
		return 0
	}
	return p.topoLoads.Load()
}

// TopologyCompileCount returns the number of subscription topology compilations performed by SubProvider.
func (p *SubProvider) TopologyCompileCount() int64 {
	if p == nil {
		return 0
	}
	return p.topoCompiles.Load()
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

func (p *SubProvider) resolveXrayOptions() topology.SubscriptionOptions {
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
	if s.UserStatus != topology.UserStatusActive {
		status = sub.StatusDisabled
	}

	activeDevices := 0
	if s.MaxDevices > 0 && s.HWIDMode != "" && s.HWIDMode != store.HWIDModeOff {
		if counts, cerr := p.store.CountSubscriptionDevicesBySubIDs(ctx, []int64{s.ID}); cerr == nil {
			activeDevices = counts[s.ID]
		}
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
		MaxDevices:          s.MaxDevices,
		ActiveDevices:       activeDevices,
		HWIDMode:            s.HWIDMode,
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

func subTopologyFlightKey(rev uint64, opts topology.SubscriptionOptions) string {
	return fmt.Sprintf("%d|%s|%s|%s|%s|%s",
		rev,
		opts.XHTTPPath,
		opts.XHTTPMode,
		opts.XPaddingBytes,
		opts.Fingerprint,
		opts.SpiderX,
	)
}

func (p *SubProvider) loadCachedTopology(ctx context.Context, xrayOpts topology.SubscriptionOptions) (*subTopologyCacheEntry, error) {
	now := p.now().UTC()
	p.topoMu.RLock()
	rev := p.topoRev
	entry := p.topoEntry
	ttl := p.topoTTL
	p.topoMu.RUnlock()

	if ttl > 0 && entry != nil && entry.revision == rev && entry.xrayOpts == xrayOpts && now.Sub(entry.loadedAt) < ttl {
		return entry, nil
	}
	if ttl < 0 {
		return p.fetchAndCompileTopology(ctx, rev, xrayOpts, false)
	}

	flightKey := subTopologyFlightKey(rev, xrayOpts)
	ch := p.topoFlight.DoChan(flightKey, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), subTopologyLoadTimeout)
		defer cancel()
		return p.fetchAndCompileTopology(loadCtx, rev, xrayOpts, true)
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		loaded, _ := res.Val.(*subTopologyCacheEntry)
		return loaded, nil
	}
}

func (p *SubProvider) fetchAndCompileTopology(
	ctx context.Context,
	rev uint64,
	xrayOpts topology.SubscriptionOptions,
	cacheResult bool,
) (*subTopologyCacheEntry, error) {
	chains, err := p.store.ListChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list chains for subscription: %w", err)
	}
	groupChains, err := p.store.ListAllAccessGroupChains(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync: list access group chains for subscription: %w", err)
	}
	var nodeConfigs []topology.NodeConfig
	if len(chains) > 0 {
		nodes, err := p.store.ListNodes(ctx, store.NodeFilter{EnabledOnly: true})
		if err != nil {
			return nil, fmt.Errorf("sync: list enabled nodes for subscription: %w", err)
		}
		nodeConfigs = buildSubNodeConfigs(nodes)
	}
	chainConfigs := buildSubChainConfigs(chains)
	p.topoLoads.Add(1)

	var compiled *topology.CompiledSubscriptionTopology
	if len(chainConfigs) > 0 {
		if c, ok := topology.CompileSubscriptionTopologyWithResolver(nodeConfigs, chainConfigs, xrayOpts, p.effectiveRegistry().NodeParserResolver()); ok {
			compiled = c
		}
		p.topoCompiles.Add(1)
	}

	entry := &subTopologyCacheEntry{
		revision:    rev,
		loadedAt:    p.now().UTC(),
		xrayOpts:    xrayOpts,
		compiled:    compiled,
		groupChains: groupChains,
		hasChains:   len(chainConfigs) > 0,
	}
	if cacheResult {
		p.topoMu.Lock()
		if p.topoRev == rev {
			p.topoEntry = entry
		}
		p.topoMu.Unlock()
	}
	return entry, nil
}

func (p *SubProvider) buildProfileEndpoints(ctx context.Context, s *store.Subscription) ([]sub.Endpoint, error) {
	xrayOpts := p.resolveXrayOptions()
	entry, err := p.loadCachedTopology(ctx, xrayOpts)
	if err != nil {
		return nil, err
	}
	if entry == nil || !entry.hasChains || entry.compiled == nil || !entry.compiled.HasActiveChains() {
		return nil, nil
	}
	subChains, scErr := p.store.ListSubscriptionChains(ctx, s.ID)
	if scErr != nil {
		return nil, fmt.Errorf("sync: list subscription chains: %w", scErr)
	}
	effective := mergeEffectiveSubscriptionChains([]store.Subscription{*s}, subChains, entry.groupChains)
	if len(effective) == 0 {
		return nil, nil
	}

	bindings := make([]topology.SubscriptionBinding, 0, len(effective))
	for _, sc := range effective {
		bindings = append(bindings, topology.SubscriptionBinding{
			XrayEmail:  s.XrayEmail,
			SubToken:   s.SubToken,
			ChainID:    sc.ChainID,
			ClientUUID: sc.ClientUUID,
			Status:     topology.UserStatusActive,
			Enabled:    true,
		})
	}
	xrayEps := entry.compiled.BuildEndpoints(bindings)
	return buildSubEndpointsFromCompiled(xrayEps, entry.compiled, xrayOpts), nil
}

func buildSubEndpointsFromCompiled(
	xrayEps []topology.SubscriptionEndpoint,
	compiled *topology.CompiledSubscriptionTopology,
	xrayOpts topology.SubscriptionOptions,
) []sub.Endpoint {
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
		enrichEndpointFromCompiledCore(&subEP, ep.ChainID, compiled, xrayOpts)
		eps = append(eps, subEP)
	}
	return eps
}

func mapXrayXHTTPExtraToSub(src *topology.SubscriptionXHTTPExtra) *sub.XHTTPExtra {
	if src == nil || len(src.DownloadSettings) == 0 {
		return nil
	}
	return &sub.XHTTPExtra{
		DownloadSettings: src.DownloadSettings,
	}
}

func enrichEndpointFromCompiledCore(
	subEP *sub.Endpoint,
	chainID int64,
	compiled *topology.CompiledSubscriptionTopology,
	opts topology.SubscriptionOptions,
) {
	if subEP == nil || subEP.Protocol != sub.ProtocolVLESS || compiled == nil {
		return
	}
	termVN, ok := compiled.TerminatingNode(chainID)
	if !ok || normalizeNodeCoreType(termVN.CoreType) != core.CoreTypeXray {
		return
	}
	if subEP.Security == sub.SecurityReality && subEP.SpiderX == "" {
		subEP.SpiderX = firstNonEmpty(termVN.Hints.SpiderX, termVN.Cfg.SpiderX, opts.SpiderX)
	}
	if sock := mapHintsSockoptToSub(termVN.Hints); sock != nil {
		subEP.Sockopt = sock
	}
}

func mapXrayXMuxToSub(src *topology.XHTTPXMuxSettings) *sub.XHTTPXMux {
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

func mapHintsSockoptToSub(hints topology.NodeHints) *sub.ClientSockopt {
	var out sub.ClientSockopt
	hasField := false
	if hints.Sockopt.TCPKeepAlive != nil && *hints.Sockopt.TCPKeepAlive > 0 {
		out.TCPKeepAliveInterval = *hints.Sockopt.TCPKeepAlive
		hasField = true
	}
	if hints.Sockopt.TCPKeepAliveIdle != nil && *hints.Sockopt.TCPKeepAliveIdle > 0 {
		out.TCPKeepAliveIdle = *hints.Sockopt.TCPKeepAliveIdle
		hasField = true
	}
	if hints.Sockopt.TCPFastOpen != nil {
		v := *hints.Sockopt.TCPFastOpen
		out.TCPFastOpen = &v
		hasField = true
	}
	if !hasField {
		return nil
	}
	return &out
}

func buildSubChainConfigs(chains []store.Chain) []topology.ChainConfig {
	out := make([]topology.ChainConfig, 0, len(chains))
	for _, c := range chains {
		var gwID int64
		if c.GatewayID != nil {
			gwID = *c.GatewayID
		}
		cc := topology.ChainConfig{
			ID:               c.ID,
			Name:             c.Name,
			Label:            c.Label,
			EntryPort:        c.EntryPort,
			ClientInboundTag: c.ClientInboundTag,
			EgressMode:       c.EgressMode,
			GatewayID:        gwID,
			Enabled:          c.Enabled,
			Hops:             make([]topology.ChainHopConfig, len(c.Hops)),
		}
		for i, h := range c.Hops {
			kind := h.Kind
			if h.IsGateway() {
				kind = topology.ChainHopKindGateway
			} else if h.IsNode() {
				kind = topology.ChainHopKindNode
			}
			cc.Hops[i] = topology.ChainHopConfig{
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

func buildSubNodeConfigs(nodes []store.Node) []topology.NodeConfig {
	nodeConfigs := make([]topology.NodeConfig, 0, len(nodes))
	for _, n := range nodes {
		nodeConfigs = append(nodeConfigs, topology.NodeConfig{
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

// GetHWIDMode returns the subscription's configured hwid_mode ("off", "warn", or "enforce")
// so internal/sub can enforce missing X-HWID rejections on non-HTML proxy config formats.
func (p *SubProvider) GetHWIDMode(ctx context.Context, subToken string) (string, error) {
	if p == nil || p.store == nil {
		return store.HWIDModeOff, nil
	}
	subRow, err := p.store.GetSubscriptionBySubToken(ctx, subToken)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", sub.ErrNotFound
		}
		return "", fmt.Errorf("sync: get subscription hwid_mode: %w", err)
	}
	return subRow.HWIDMode, nil
}

// CheckAndRecordDevice tracks a hashed HWID against subscription limits atomically.
func (p *SubProvider) CheckAndRecordDevice(ctx context.Context, subToken, hwidHash, hwidPrefix, userAgent string, now time.Time) (sub.DeviceCheckResult, error) {
	if p == nil || p.store == nil {
		return sub.DeviceCheckResult{Allowed: true}, nil
	}
	res, err := p.store.CheckAndRecordSubscriptionDevice(ctx, subToken, hwidHash, hwidPrefix, "", userAgent, now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return sub.DeviceCheckResult{}, sub.ErrNotFound
		}
		return sub.DeviceCheckResult{}, fmt.Errorf("sync: check subscription device: %w", err)
	}
	var warning string
	if res.Exceeded && res.HWIDMode == store.HWIDModeWarn {
		warning = sub.WarningDeviceLimitExceeded
	}
	return sub.DeviceCheckResult{
		Allowed:  res.Allowed,
		Warning:  warning,
		Count:    res.TotalDevices,
		MaxCount: res.MaxDevices,
	}, nil
}

func mapStoreUserStatus(raw string) sub.UserStatus {
	switch raw {
	case topology.UserStatusActive:
		return sub.StatusActive
	case topology.UserStatusDisabled:
		return sub.StatusDisabled
	case topology.UserStatusExpired:
		return sub.StatusExpired
	case topology.UserStatusLimited:
		return sub.StatusLimited
	default:
		return sub.StatusDisabled
	}
}
