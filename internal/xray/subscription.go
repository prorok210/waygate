package xray

import (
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
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, term, vc.cfg, b.ClientUUID, resolvedOpts)...)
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
		entry := nodesByID[vc.hops[0].NodeID].cfg
		if entry.PublicIPv4 == "" && entry.PublicIPv6 == "" && strings.TrimSpace(entry.PublicDomain) == "" {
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
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	entry := entryVN.cfg
	base, label := buildBaseSubscriptionEndpoint(entryVN, termVN, chain, clientUUID, opts)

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
	opts SubscriptionOptions,
) (SubscriptionEndpoint, string) {
	entry, term := entryVN.cfg, termVN.cfg
	label := firstSubNonEmpty(strings.TrimSpace(chain.Label), strings.TrimSpace(chain.Name), entry.Name)

	port := chain.EntryPort
	if port == 0 {
		if entryVN.coreType == CoreTypeHAProxy && entryVN.hints.haDefaultPort > 0 {
			port = entryVN.hints.haDefaultPort
		} else {
			port = DefaultPublicPort
		}
	}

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
	switch termVN.clientTransport {
	case ClientTransportVision:
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	case ClientTransportWS, ClientTransportGRPC, ClientTransportHTTPUpgrade:
		base.XHTTPPath, base.XHTTPMode, base.XPaddingBytes, base.XMux = "", "", "", nil
	}
	return base, label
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
