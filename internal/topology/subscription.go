package topology

import (
	"net/netip"
	"sort"
	"strings"
)

// SubscriptionOptions overrides default XHTTP/fingerprint/spiderX metadata on generated endpoints.
type SubscriptionOptions struct {
	XHTTPPath     string
	XHTTPMode     string
	XPaddingBytes string
	Fingerprint   string
	SpiderX       string
}

// CompiledSubscriptionTopology holds pre-validated nodes and active chains for
// fast per-subscription endpoint generation without re-parsing node core configs
// or re-validating chains on every HTTP subscription fetch.
type CompiledSubscriptionTopology struct {
	opts             SubscriptionOptions
	nodesByID        map[int64]CompiledNode
	activeChainsByID map[int64]CompiledChain
}

// CompileSubscriptionTopology validates nodes and enabled non-blackhole chains once
// for reuse across subscription fetches sharing the same topology revision and options.
func CompileSubscriptionTopology(
	nodes []NodeConfig,
	chains []ChainConfig,
	opts SubscriptionOptions,
) (*CompiledSubscriptionTopology, bool) {
	return CompileSubscriptionTopologyWithResolver(nodes, chains, opts, nil)
}

// CompileSubscriptionTopologyWithResolver is like CompileSubscriptionTopology using an explicit CoreNodeParserResolver.
func CompileSubscriptionTopologyWithResolver(
	nodes []NodeConfig,
	chains []ChainConfig,
	opts SubscriptionOptions,
	resolve CoreNodeParserResolver,
) (*CompiledSubscriptionTopology, bool) {
	resolvedOpts, ok := resolveSubscriptionOptions(opts)
	if !ok {
		return nil, false
	}
	td := TransportDefaults{
		XHTTPPath: resolvedOpts.XHTTPPath,
		XHTTPMode: resolvedOpts.XHTTPMode,
		XPadding:  resolvedOpts.XPaddingBytes,
		FP:        resolvedOpts.Fingerprint,
		SpiderX:   resolvedOpts.SpiderX,
	}
	nodesByID := indexValidNodesForSub(nodes, resolve)
	activeChainsByID := indexActiveChainsForSub(chains, nodesByID, td, resolve)
	return &CompiledSubscriptionTopology{
		opts:             resolvedOpts,
		nodesByID:        nodesByID,
		activeChainsByID: activeChainsByID,
	}, true
}

// HasActiveChains reports whether at least one valid enabled non-blackhole chain
// is available for subscription endpoint generation.
func (c *CompiledSubscriptionTopology) HasActiveChains() bool {
	return c != nil && len(c.activeChainsByID) > 0
}

// TerminatingNode returns the pre-validated terminating node (including parsed core hints)
// for chainID, if chainID is active in this compiled topology.
func (c *CompiledSubscriptionTopology) TerminatingNode(chainID int64) (CompiledNode, bool) {
	if c == nil {
		return CompiledNode{}, false
	}
	vc, ok := c.activeChainsByID[chainID]
	if !ok || vc.TerminatingIdx < 0 || vc.TerminatingIdx >= len(vc.Hops) {
		return CompiledNode{}, false
	}
	termVN, ok := c.nodesByID[vc.Hops[vc.TerminatingIdx].NodeID]
	return termVN, ok
}

// BuildEndpoints builds deterministic public endpoint descriptors for bindings
// against this pre-compiled subscription topology.
func (c *CompiledSubscriptionTopology) BuildEndpoints(bindings []SubscriptionBinding) []SubscriptionEndpoint {
	if c == nil || len(c.activeChainsByID) == 0 || len(bindings) == 0 {
		return nil
	}
	sortedBindings := make([]SubscriptionBinding, len(bindings))
	copy(sortedBindings, bindings)
	sort.Slice(sortedBindings, func(i, j int) bool {
		if sortedBindings[i].ChainID != sortedBindings[j].ChainID {
			return sortedBindings[i].ChainID < sortedBindings[j].ChainID
		}
		if sortedBindings[i].XrayEmail != sortedBindings[j].XrayEmail {
			return sortedBindings[i].XrayEmail < sortedBindings[j].XrayEmail
		}
		return sortedBindings[i].ClientUUID < sortedBindings[j].ClientUUID
	})

	var endpoints []SubscriptionEndpoint
	for _, b := range sortedBindings {
		if !IsBindingActive(b) || strings.TrimSpace(b.ClientUUID) == "" {
			continue
		}
		vc, ok := c.activeChainsByID[b.ChainID]
		if !ok {
			continue
		}
		entry := c.nodesByID[vc.Hops[0].NodeID]
		term := c.nodesByID[vc.Hops[vc.TerminatingIdx].NodeID]
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, term, vc, b.ClientUUID, c.nodesByID, c.opts)...)
	}
	return endpoints
}

// BuildSubscriptionEndpointsFromChains generates deterministic public endpoint descriptors
// from enabled non-blackhole chains and active subscription bindings.
//
// Rules enforced fail-closed:
//   - Only active bindings (Status == "active", or Enabled == true when Status is empty)
//     with non-empty ClientUUID for enabled non-blackhole chains (1..16 hops, including
//     polymorphic gateway hops) with all hop nodes enabled and valid are published.
//   - Entry node (hop 0) determines host, port (443 when entry_port == 0, else entry_port),
//     REALITY parameters, and transport.
//   - Label defaults to chain.Label, falling back to chain.Name, then entry node name.
//   - When entry.PublicDomain is non-empty, a single domain endpoint is emitted.
//     Otherwise PublicIPv4 is emitted if non-empty, and PublicIPv6 is emitted ONLY when
//     entry.PublicIPv6 != "" AND (entry.PublishIPv6 || entry.PublicIPv4 == "").
func BuildSubscriptionEndpointsFromChains(
	nodes []NodeConfig,
	chains []ChainConfig,
	bindings []SubscriptionBinding,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	return BuildSubscriptionEndpointsFromChainsWithResolver(nodes, chains, bindings, opts, nil)
}

// BuildSubscriptionEndpointsFromChainsWithResolver is like BuildSubscriptionEndpointsFromChains
// using an explicit CoreNodeParserResolver.
func BuildSubscriptionEndpointsFromChainsWithResolver(
	nodes []NodeConfig,
	chains []ChainConfig,
	bindings []SubscriptionBinding,
	opts SubscriptionOptions,
	resolve CoreNodeParserResolver,
) []SubscriptionEndpoint {
	compiled, ok := CompileSubscriptionTopologyWithResolver(nodes, chains, opts, resolve)
	if !ok {
		return nil
	}
	return compiled.BuildEndpoints(bindings)
}

func indexValidNodesForSub(nodes []NodeConfig, resolve CoreNodeParserResolver) map[int64]CompiledNode {
	nodesByID := make(map[int64]CompiledNode, len(nodes))
	for _, n := range nodes {
		if n.ID <= 0 {
			continue
		}
		if _, dup := nodesByID[n.ID]; dup {
			continue
		}
		vn, err := validateNodeRecordWithOptions(n, CompileOptions{ResolveNodeParser: resolve})
		if err != nil {
			continue
		}
		nodesByID[n.ID] = vn
	}
	return nodesByID
}

func indexActiveChainsForSub(chains []ChainConfig, nodesByID map[int64]CompiledNode, td TransportDefaults, resolve CoreNodeParserResolver) map[int64]CompiledChain {
	activeChainsByID := make(map[int64]CompiledChain, len(chains))
	for _, c := range chains {
		if c.ID <= 0 || !c.Enabled || c.EgressMode == ChainModeBlackhole {
			continue
		}
		if c.EgressMode != ChainModeDirect && c.EgressMode != ChainModeGateway {
			continue
		}
		vc, err := validateActiveChain(c, nodesByID, td, CompileOptions{ResolveNodeParser: resolve})
		if err != nil {
			continue
		}
		entryVN := nodesByID[vc.Hops[0].NodeID]
		entry := entryVN.Cfg
		if entry.PublicIPv4 == "" && entry.PublicIPv6 == "" && strings.TrimSpace(entry.PublicDomain) == "" &&
			entryVN.Hints.TLS.CDNHost == "" && vc.Inbound.CDNHost == "" {
			continue
		}
		activeChainsByID[c.ID] = vc
	}
	return activeChainsByID
}

func buildChainNodeEndpoints(
	entryVN CompiledNode,
	termVN CompiledNode,
	vc CompiledChain,
	clientUUID string,
	nodesByID map[int64]CompiledNode,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	entry := entryVN.Cfg
	inb := vc.Inbound
	base, label, ok := buildBaseSubscriptionEndpoint(entryVN, termVN, vc, clientUUID, nodesByID, opts)
	if !ok {
		return nil
	}

	cdnHost := inb.CDNHost
	if cdnHost == "" && inb.Tag == "" {
		cdnHost = entryVN.Hints.TLS.CDNHost
	}
	if inb.SecurityMode == SecurityModeNone {
		dialHost := FirstNonEmpty(cdnHost, strings.TrimSpace(entry.PublicDomain))
		if dialHost == "" {
			return nil
		}
		ep := base
		ep.Host = dialHost
		ep.Family = detectEndpointIPFamily(dialHost)
		return []SubscriptionEndpoint{ep}
	}

	if cdnHost != "" {
		ep := base
		ep.Host = cdnHost
		ep.Family = detectEndpointIPFamily(cdnHost)
		return []SubscriptionEndpoint{ep}
	}

	if domain := strings.TrimSpace(entry.PublicDomain); domain != "" {
		ep := base
		ep.Host = domain
		return []SubscriptionEndpoint{ep}
	}

	emitV4 := entry.PublicIPv4 != ""
	emitV6 := entry.PublicIPv6 != "" && (entry.PublishIPv6 || entry.PublicIPv4 == "")
	var out []SubscriptionEndpoint
	if emitV4 {
		ep := base
		ep.Host = entry.PublicIPv4
		ep.Family = "ipv4"
		out = append(out, ep)
	}
	if emitV6 {
		ep := base
		if emitV4 {
			ep.Label = label + " (IPv6)"
		}
		ep.Host = entry.PublicIPv6
		ep.Family = "ipv6"
		out = append(out, ep)
	}
	return out
}

func buildBaseSubscriptionEndpoint(
	entryVN CompiledNode,
	termVN CompiledNode,
	vc CompiledChain,
	clientUUID string,
	nodesByID map[int64]CompiledNode,
	opts SubscriptionOptions,
) (SubscriptionEndpoint, string, bool) {
	entry, term := entryVN.Cfg, termVN.Cfg
	chain := vc.Cfg
	inb := vc.Inbound
	label := FirstNonEmpty(strings.TrimSpace(chain.Label), strings.TrimSpace(chain.Name), entry.Name)

	port := resolvePublishedSubscriptionPort(entryVN, termVN, vc)
	fp := FirstNonEmpty(strings.ToLower(inb.Fingerprint), opts.Fingerprint)
	spx := FirstNonEmpty(inb.SpiderX, opts.SpiderX)
	shortID := firstSliceElem(inb.ShortIDs)
	if shortID == "" {
		shortID = term.RealityShortID
	}

	base := SubscriptionEndpoint{
		Label:          label,
		NodeName:       entry.Name,
		Protocol:       inb.Protocol,
		Port:           port,
		Security:       SecurityModeReality,
		SNI:            inb.RealitySNI,
		PublicKey:      term.RealityPublicKey,
		ShortID:        shortID,
		Fingerprint:    fp,
		SpiderX:        spx,
		Transport:      inb.Transport,
		XHTTPPath:      FirstNonEmpty(inb.XHTTPPath, opts.XHTTPPath),
		XHTTPMode:      FirstNonEmpty(inb.XHTTPMode, opts.XHTTPMode),
		XPaddingBytes:  FirstNonEmpty(inb.XPaddingBytes, opts.XPaddingBytes),
		XMux:           CloneXHTTPXMux(inb.ClientXMux),
		ClientUUID:     clientUUID,
		ChainID:        chain.ID,
		ChainLabel:     chain.Label,
		SourceCoreType: termVN.CoreType,
		EntryCoreType:  entryVN.CoreType,
	}

	cdnHost := inb.CDNHost
	if cdnHost == "" && inb.Tag == "" {
		cdnHost = entryVN.Hints.TLS.CDNHost
	}
	if applySingboxNonVLESSFields(&base, entryVN, inb, clientUUID) {
		return base, label, true
	}
	applySubscriptionSecurityFields(&base, entryVN, inb, cdnHost)
	applySubscriptionTransportFields(&base, inb, cdnHost)

	if inb.Transport == ClientTransportXHTTP && inb.XHTTPDownload != nil && inb.XHTTPDownload.Enabled {
		ds, err := ResolveInboundXHTTPDownloadSettings(termVN, inb, nodesByID, opts)
		if err != nil {
			return SubscriptionEndpoint{}, "", false
		}
		if len(ds) > 0 {
			base.XHTTPExtra = &SubscriptionXHTTPExtra{DownloadSettings: ds}
		}
	}
	return base, label, true
}

func resolvePublishedSubscriptionPort(entryVN, termVN CompiledNode, vc CompiledChain) int {
	inb := vc.Inbound
	chain := vc.Cfg
	if inb.CDNPort > 0 {
		return inb.CDNPort
	}
	if inb.Tag == "" && entryVN.Hints.TLS.CDNPort > 0 {
		return entryVN.Hints.TLS.CDNPort
	}
	if inb.SecurityMode == SecurityModeNone {
		return DefaultPublicPort
	}
	if vc.TerminatingIdx == 0 && inb.Tag != "" {
		if inb.BehindSNIMux {
			return DefaultPublicPort
		}
		return inb.Port
	}
	if chain.EntryPort > 0 {
		return chain.EntryPort
	}
	if entryVN.CoreType == CoreTypeHAProxy && entryVN.Hints.HAProxy.DefaultPort > 0 {
		return entryVN.Hints.HAProxy.DefaultPort
	}
	if vc.TerminatingIdx == 0 && termVN.CoreType == CoreTypeSingbox && inb.Port > 0 {
		return inb.Port
	}
	_ = termVN
	return DefaultPublicPort
}

func applySubscriptionSecurityFields(base *SubscriptionEndpoint, entryVN CompiledNode, inb ResolvedClientInbound, cdnHost string) {
	if inb.SecurityMode != SecurityModeTLS && inb.SecurityMode != SecurityModeNone {
		return
	}
	base.Security = SecurityModeTLS
	base.PublicKey = ""
	base.ShortID = ""
	base.SpiderX = ""
	cdnDomain := ""
	if cdnHost != "" && !IsPublicEndpointIP(cdnHost) {
		cdnDomain = cdnHost
	}
	base.SNI = FirstNonEmpty(
		inb.TLSSNI,
		strings.ToLower(strings.TrimSpace(entryVN.Cfg.PublicDomain)),
		cdnDomain,
	)
	if len(inb.TLSALPN) > 0 {
		base.ALPN = append([]string(nil), inb.TLSALPN...)
	}
}

func applySubscriptionTransportFields(base *SubscriptionEndpoint, inb ResolvedClientInbound, cdnHost string) {
	cdnHostFallback := ""
	if cdnHost != "" && base.SNI != "" && !strings.EqualFold(cdnHost, base.SNI) {
		cdnHostFallback = base.SNI
	}
	switch inb.Transport {
	case ClientTransportVision:
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportWS:
		wsPath := FirstNonEmpty(inb.WSPath, DefaultWSPath)
		base.HTTPHost = FirstNonEmpty(inb.WSHost, cdnHostFallback)
		base.XHTTPPath = wsPath
		base.WSPath = wsPath
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	case ClientTransportGRPC:
		svc := FirstNonEmpty(inb.GRPCServiceName, DefaultGRPCServiceName)
		base.HTTPHost = cdnHostFallback
		base.XHTTPPath = svc
		base.GRPCServiceName = svc
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	case ClientTransportHTTPUpgrade:
		base.HTTPHost = FirstNonEmpty(inb.HTTPUpgradeHost, cdnHostFallback)
		base.XHTTPPath = FirstNonEmpty(inb.HTTPUpgradePath, DefaultHTTPUpgradePath)
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	default:
		base.HTTPHost = FirstNonEmpty(inb.XHTTPHost, cdnHostFallback)
	}
}

func applySingboxNonVLESSFields(base *SubscriptionEndpoint, entryVN CompiledNode, inb ResolvedClientInbound, clientUUID string) bool {
	if inb.Protocol == "" || inb.Protocol == ClientProtocolVLESS {
		return false
	}
	base.Protocol = inb.Protocol
	base.Security = SecurityModeTLS
	base.PublicKey = ""
	base.ShortID = ""
	base.SpiderX = ""
	base.Transport = ""
	base.Flow = ""
	base.XHTTPPath = ""
	base.XHTTPMode = ""
	base.XPaddingBytes = ""
	base.XMux = nil
	base.XHTTPExtra = nil
	base.Password = clientUUID
	base.SNI = FirstNonEmpty(inb.TLSSNI, strings.ToLower(strings.TrimSpace(entryVN.Cfg.PublicDomain)))
	if len(inb.TLSALPN) > 0 {
		base.ALPN = append([]string(nil), inb.TLSALPN...)
	}
	base.TLSInsecure = inb.TLSInsecure
	switch inb.Protocol {
	case ClientProtocolHysteria2:
		base.Fingerprint = ""
		base.PortHopping = inb.PortHopping
		base.Obfs = inb.Obfs
		base.ObfsPassword = inb.ObfsPassword
		base.UpMbps = inb.UpMbps
		base.DownMbps = inb.DownMbps
	case ClientProtocolTUIC:
		base.Fingerprint = ""
		base.CongestionControl = FirstNonEmpty(inb.CongestionControl, DefaultCongestionControl)
		base.UDPRelayMode = "native"
		base.ZeroRTTHandshake = inb.ZeroRTTHandshake
	case ClientProtocolAnyTLS:
		base.IdleSessionCheckInterval = inb.IdleSessionCheckInterval
		base.IdleSessionTimeout = inb.IdleSessionTimeout
		base.MinIdleSession = inb.MinIdleSession
	}
	return true
}

func detectEndpointIPFamily(host string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return ""
	}
	if addr.Unmap().Is4() {
		return "ipv4"
	}
	return "ipv6"
}

func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func resolveSubscriptionOptions(opts SubscriptionOptions) (SubscriptionOptions, bool) {
	if opts.XHTTPPath == "" {
		opts.XHTTPPath = DefaultXHTTPPath
	}
	if opts.XHTTPMode == "" {
		opts.XHTTPMode = DefaultXHTTPMode
	}
	if opts.XPaddingBytes == "" {
		opts.XPaddingBytes = DefaultXPaddingBytes
	}
	fp, err := NormalizeFingerprint(opts.Fingerprint)
	if err != nil {
		return SubscriptionOptions{}, false
	}
	if fp == "" {
		fp = DefaultFingerprint
	}
	opts.Fingerprint = fp
	spx, err := NormalizeSpiderX(opts.SpiderX)
	if err != nil {
		return SubscriptionOptions{}, false
	}
	if spx == "" {
		spx = DefaultSpiderX
	}
	opts.SpiderX = spx
	return opts, true
}
