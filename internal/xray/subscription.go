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
	td := transportDefaults{
		xhttpPath: resolvedOpts.XHTTPPath,
		xhttpMode: resolvedOpts.XHTTPMode,
		xPadding:  resolvedOpts.XPaddingBytes,
		fp:        resolvedOpts.Fingerprint,
		spiderX:   resolvedOpts.SpiderX,
	}
	nodesByID := indexValidNodesForSub(nodes)
	activeChainsByID := indexActiveChainsForSub(chains, nodesByID, td)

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
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, term, vc, b.ClientUUID, nodesByID, resolvedOpts)...)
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

func indexActiveChainsForSub(chains []ChainConfig, nodesByID map[int64]validatedNode, td transportDefaults) map[int64]validatedChain {
	activeChainsByID := make(map[int64]validatedChain, len(chains))
	for _, c := range chains {
		if c.ID <= 0 || !c.Enabled || c.EgressMode == ChainModeBlackhole {
			continue
		}
		if c.EgressMode != ChainModeDirect && c.EgressMode != ChainModeGateway {
			continue
		}
		vc, err := validateActiveChain(c, nodesByID, td, false)
		if err != nil {
			continue
		}
		entryVN := nodesByID[vc.hops[0].NodeID]
		entry := entryVN.cfg
		if entry.PublicIPv4 == "" && entry.PublicIPv6 == "" && strings.TrimSpace(entry.PublicDomain) == "" &&
			entryVN.hints.cdnHost == "" && vc.inbound.cdnHost == "" {
			continue
		}
		activeChainsByID[c.ID] = vc
	}
	return activeChainsByID
}

func buildChainNodeEndpoints(
	entryVN validatedNode,
	termVN validatedNode,
	vc validatedChain,
	clientUUID string,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	entry := entryVN.cfg
	inb := vc.inbound
	base, label, ok := buildBaseSubscriptionEndpoint(entryVN, termVN, vc, clientUUID, nodesByID, opts)
	if !ok {
		return nil
	}

	cdnHost := inb.cdnHost
	if cdnHost == "" && inb.tag == "" {
		cdnHost = entryVN.hints.cdnHost
	}
	if inb.securityMode == SecurityModeNone {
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
	vc validatedChain,
	clientUUID string,
	nodesByID map[int64]validatedNode,
	opts SubscriptionOptions,
) (SubscriptionEndpoint, string, bool) {
	entry, term := entryVN.cfg, termVN.cfg
	chain := vc.cfg
	inb := vc.inbound
	label := firstSubNonEmpty(strings.TrimSpace(chain.Label), strings.TrimSpace(chain.Name), entry.Name)

	port := resolvePublishedSubscriptionPort(entryVN, termVN, vc)
	fp := firstSubNonEmpty(strings.ToLower(inb.fingerprint), opts.Fingerprint)
	spx := firstSubNonEmpty(inb.spiderX, opts.SpiderX)
	shortID := firstSliceElem(inb.shortIDs)
	if shortID == "" {
		shortID = term.RealityShortID
	}

	base := SubscriptionEndpoint{
		Label:          label,
		NodeName:       entry.Name,
		Protocol:       inb.protocol,
		Port:           port,
		Security:       SecurityModeReality,
		SNI:            inb.realitySNI,
		PublicKey:      term.RealityPublicKey,
		ShortID:        shortID,
		Fingerprint:    fp,
		SpiderX:        spx,
		Transport:      inb.transport,
		XHTTPPath:      firstSubNonEmpty(inb.xhttpPath, opts.XHTTPPath),
		XHTTPMode:      firstSubNonEmpty(inb.xhttpMode, opts.XHTTPMode),
		XPaddingBytes:  firstSubNonEmpty(inb.xPaddingBytes, opts.XPaddingBytes),
		XMux:           cloneXHTTPXMux(inb.clientXMux),
		ClientUUID:     clientUUID,
		ChainID:        chain.ID,
		ChainLabel:     chain.Label,
		SourceCoreType: termVN.coreType,
		EntryCoreType:  entryVN.coreType,
	}

	cdnHost := inb.cdnHost
	if cdnHost == "" && inb.tag == "" {
		cdnHost = entryVN.hints.cdnHost
	}
	if applySingboxNonVLESSFields(&base, entryVN, inb, clientUUID) {
		return base, label, true
	}
	applySubscriptionSecurityFields(&base, entryVN, inb, cdnHost)
	applySubscriptionTransportFields(&base, inb, cdnHost)

	if inb.transport == ClientTransportXHTTP && inb.xhttpDownload != nil && inb.xhttpDownload.enabled {
		ds, err := resolveInboundXHTTPDownloadSettings(termVN, inb, nodesByID, opts)
		if err != nil {
			return SubscriptionEndpoint{}, "", false
		}
		if len(ds) > 0 {
			base.XHTTPExtra = &SubscriptionXHTTPExtra{DownloadSettings: ds}
		}
	}
	return base, label, true
}

func resolvePublishedSubscriptionPort(entryVN, termVN validatedNode, vc validatedChain) int {
	inb := vc.inbound
	chain := vc.cfg
	if inb.cdnPort > 0 {
		return inb.cdnPort
	}
	if inb.tag == "" && entryVN.hints.cdnPort > 0 {
		return entryVN.hints.cdnPort
	}
	if inb.securityMode == SecurityModeNone {
		return DefaultPublicPort
	}
	if vc.terminatingIdx == 0 && inb.tag != "" {
		if inb.behindSNIMux {
			return DefaultPublicPort
		}
		return inb.port
	}
	if chain.EntryPort > 0 {
		return chain.EntryPort
	}
	if entryVN.coreType == CoreTypeHAProxy && entryVN.hints.haDefaultPort > 0 {
		return entryVN.hints.haDefaultPort
	}
	if vc.terminatingIdx == 0 && termVN.coreType == CoreTypeSingbox && inb.port > 0 {
		return inb.port
	}
	_ = termVN
	return DefaultPublicPort
}

func applySubscriptionSecurityFields(base *SubscriptionEndpoint, entryVN validatedNode, inb resolvedClientInbound, cdnHost string) {
	if inb.securityMode != SecurityModeTLS && inb.securityMode != SecurityModeNone {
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
		inb.tlsSNI,
		strings.ToLower(strings.TrimSpace(entryVN.cfg.PublicDomain)),
		cdnDomain,
	)
	if len(inb.tlsALPN) > 0 {
		base.ALPN = append([]string(nil), inb.tlsALPN...)
	}
}

func applySubscriptionTransportFields(base *SubscriptionEndpoint, inb resolvedClientInbound, cdnHost string) {
	cdnHostFallback := ""
	if cdnHost != "" && base.SNI != "" && !strings.EqualFold(cdnHost, base.SNI) {
		cdnHostFallback = base.SNI
	}
	switch inb.transport {
	case ClientTransportVision:
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportWS:
		wsPath := firstSubNonEmpty(inb.wsPath, DefaultWSPath)
		base.HTTPHost = firstSubNonEmpty(inb.wsHost, cdnHostFallback)
		base.XHTTPPath = wsPath
		base.WSPath = wsPath
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	case ClientTransportGRPC:
		svc := firstSubNonEmpty(inb.grpcServiceName, DefaultGRPCServiceName)
		base.HTTPHost = cdnHostFallback
		base.XHTTPPath = svc
		base.GRPCServiceName = svc
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	case ClientTransportHTTPUpgrade:
		base.HTTPHost = firstSubNonEmpty(inb.httpUpgradeHost, cdnHostFallback)
		base.XHTTPPath = firstSubNonEmpty(inb.httpUpgradePath, DefaultHTTPUpgradePath)
		base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", nil
	default:
		base.HTTPHost = firstSubNonEmpty(inb.xhttpHost, cdnHostFallback)
	}
}

func applySingboxNonVLESSFields(base *SubscriptionEndpoint, entryVN validatedNode, inb resolvedClientInbound, clientUUID string) bool {
	if inb.protocol == "" || inb.protocol == ClientProtocolVLESS {
		return false
	}
	base.Protocol = inb.protocol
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
	base.SNI = firstSubNonEmpty(inb.tlsSNI, strings.ToLower(strings.TrimSpace(entryVN.cfg.PublicDomain)))
	if len(inb.tlsALPN) > 0 {
		base.ALPN = append([]string(nil), inb.tlsALPN...)
	}
	base.TLSInsecure = inb.tlsInsecure
	switch inb.protocol {
	case ClientProtocolHysteria2:
		base.Fingerprint = ""
		base.PortHopping = inb.portHopping
		base.Obfs = inb.obfs
		base.ObfsPassword = inb.obfsPassword
		base.UpMbps = inb.upMbps
		base.DownMbps = inb.downMbps
	case ClientProtocolTUIC:
		base.Fingerprint = ""
		base.CongestionControl = firstSubNonEmpty(inb.congestionControl, SingboxDefaultCongestionCtrl)
		base.UDPRelayMode = "native"
		base.ZeroRTTHandshake = inb.zeroRTTHandshake
	case ClientProtocolAnyTLS:
		base.IdleSessionCheckInterval = inb.idleSessionCheckInterval
		base.IdleSessionTimeout = inb.idleSessionTimeout
		base.MinIdleSession = inb.minIdleSession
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
