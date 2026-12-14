package xray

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
	resolvedOpts, ok := resolveSubscriptionOptions(opts)
	if !ok {
		return nil
	}
	nodesByID := indexValidNodesForSub(nodes)
	activeChainsByID := indexActiveChainsForSub(chains, nodesByID)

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
		if !isBindingActive(b) || strings.TrimSpace(b.ClientUUID) == "" {
			continue
		}
		vc, ok := activeChainsByID[b.ChainID]
		if !ok {
			continue
		}
		entry := nodesByID[vc.hops[0].NodeID]
		term := nodesByID[vc.hops[vc.terminatingIdx].NodeID]
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, term, vc.cfg, b.ClientUUID, nodesByID, resolvedOpts)...)
	}
	return endpoints
}

func indexValidNodesForSub(nodes []NodeConfig) map[int64]validatedNode {
	nodesByID := make(map[int64]validatedNode, len(nodes))
	for _, n := range nodes {
		if n.ID <= 0 {
			continue
		}
		if _, dup := nodesByID[n.ID]; dup {
			continue
		}
		vn, err := validateNodeRecord(n)
		if err != nil {
			continue
		}
		nodesByID[n.ID] = vn
	}
	return nodesByID
}

func indexActiveChainsForSub(chains []ChainConfig, nodesByID map[int64]validatedNode) map[int64]validatedChain {
	activeChainsByID := make(map[int64]validatedChain, len(chains))
	for _, c := range chains {
		if c.ID <= 0 || !c.Enabled || c.EgressMode == ChainModeBlackhole {
			continue
		}
		if c.EgressMode != ChainModeDirect && c.EgressMode != ChainModeGateway {
			continue
		}
		vc, err := validateActiveChain(c, nodesByID, false)
		if err != nil {
			continue
		}
		entryVN := nodesByID[vc.hops[0].NodeID]
		termVN := nodesByID[vc.hops[vc.terminatingIdx].NodeID]
		entry := entryVN.cfg
		if entry.PublicIPv4 == "" && entry.PublicIPv6 == "" && strings.TrimSpace(entry.PublicDomain) == "" &&
			entryVN.hints.cdnHost == "" && termVN.hints.cdnHost == "" {
			continue
		}
		activeChainsByID[c.ID] = vc
	}
	return activeChainsByID
}

func buildChainNodeEndpoints(
	entryVN validatedNode,
	termVN validatedNode,
	chain ChainConfig,
	clientUUID string,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	entry := entryVN.cfg
	base, label, ok := buildBaseSubscriptionEndpoint(entryVN, termVN, chain, clientUUID, nodesByID, opts)
	if !ok {
		return nil
	}

	cdnHost := firstSubNonEmpty(termVN.hints.cdnHost, entryVN.hints.cdnHost)
	if termVN.securityMode == SecurityModeNone {
		dialHost := firstSubNonEmpty(cdnHost, strings.TrimSpace(entry.PublicDomain))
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
	entryVN validatedNode,
	termVN validatedNode,
	chain ChainConfig,
	clientUUID string,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) (SubscriptionEndpoint, string, bool) {
	entry, term := entryVN.cfg, termVN.cfg
	label := firstSubNonEmpty(strings.TrimSpace(chain.Label), strings.TrimSpace(chain.Name), entry.Name)

	port := resolvePublishedSubscriptionPort(entryVN, termVN, chain)
	fp := firstSubNonEmpty(strings.ToLower(termVN.fingerprint), opts.Fingerprint)
	spx := firstSubNonEmpty(termVN.spiderX, opts.SpiderX)
	shortID := term.RealityShortID
	if shortID == "" && len(termVN.hints.shortIDs) > 0 {
		shortID = termVN.hints.shortIDs[0]
	}

	base := SubscriptionEndpoint{
		Label:          label,
		NodeName:       entry.Name,
		Port:           port,
		Security:       SecurityModeReality,
		SNI:            term.RealitySNI,
		PublicKey:      term.RealityPublicKey,
		ShortID:        shortID,
		Fingerprint:    fp,
		SpiderX:        spx,
		Transport:      termVN.clientTransport,
		XHTTPPath:      firstSubNonEmpty(termVN.hints.xhttpPath, opts.XHTTPPath),
		XHTTPMode:      firstSubNonEmpty(termVN.hints.xhttpMode, opts.XHTTPMode),
		XPaddingBytes:  firstSubNonEmpty(termVN.hints.xPaddingBytes, opts.XPaddingBytes),
		XMux:           cloneXHTTPXMux(termVN.hints.clientXMux),
		ClientUUID:     clientUUID,
		ChainID:        chain.ID,
		ChainLabel:     chain.Label,
		SourceCoreType: termVN.coreType,
		EntryCoreType:  entryVN.coreType,
	}

	cdnHost := firstSubNonEmpty(termVN.hints.cdnHost, entryVN.hints.cdnHost)
	applySubscriptionSecurityFields(&base, entryVN, termVN, cdnHost)
	applySubscriptionTransportFields(&base, termVN, cdnHost)

	if termVN.clientTransport == ClientTransportXHTTP && termVN.hints.xhttpDownload != nil && termVN.hints.xhttpDownload.enabled {
		ds, err := resolveXHTTPDownloadSettings(termVN, nodesByID, opts)
		if err != nil {
			return SubscriptionEndpoint{}, "", false
		}
		if len(ds) > 0 {
			base.XHTTPExtra = &SubscriptionXHTTPExtra{DownloadSettings: ds}
		}
	}
	return base, label, true
}

func resolvePublishedSubscriptionPort(entryVN, termVN validatedNode, chain ChainConfig) int {
	if cdnPort := firstPositiveInt(termVN.hints.cdnPort, entryVN.hints.cdnPort); cdnPort > 0 {
		return cdnPort
	}
	if termVN.securityMode == SecurityModeNone {
		return DefaultPublicPort
	}
	if chain.EntryPort > 0 {
		return chain.EntryPort
	}
	if entryVN.coreType == CoreTypeHAProxy && entryVN.hints.haDefaultPort > 0 {
		return entryVN.hints.haDefaultPort
	}
	return DefaultPublicPort
}

func applySubscriptionSecurityFields(base *SubscriptionEndpoint, entryVN, termVN validatedNode, cdnHost string) {
	if termVN.securityMode != SecurityModeTLS && termVN.securityMode != SecurityModeNone {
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
	base.SNI = firstSubNonEmpty(
		termVN.hints.tlsSNI,
		strings.ToLower(strings.TrimSpace(entryVN.cfg.PublicDomain)),
		cdnDomain,
	)
	if len(termVN.hints.tlsALPN) > 0 {
		base.ALPN = append([]string(nil), termVN.hints.tlsALPN...)
	}
}

func applySubscriptionTransportFields(base *SubscriptionEndpoint, termVN validatedNode, cdnHost string) {
	cdnHostFallback := ""
	if cdnHost != "" && base.SNI != "" && !strings.EqualFold(cdnHost, base.SNI) {
		cdnHostFallback = base.SNI
	}
	switch termVN.clientTransport {
	case ClientTransportVision:
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportWS:
		base.HTTPHost = firstSubNonEmpty(termVN.hints.wsHost, cdnHostFallback)
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportGRPC:
		base.HTTPHost = cdnHostFallback
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportHTTPUpgrade:
		base.HTTPHost = firstSubNonEmpty(termVN.hints.httpUpgradeHost, cdnHostFallback)
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	default:
		base.HTTPHost = firstSubNonEmpty(termVN.hints.xhttpHost, cdnHostFallback)
	}
}

func firstPositiveInt(vals ...int) int {
	for _, v := range vals {
		if v > 0 {
			return v
		}
	}
	return 0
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

func firstSubNonEmpty(vals ...string) string {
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
