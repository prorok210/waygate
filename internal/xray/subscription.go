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
		entry := nodesByID[vc.hops[0].NodeID].cfg
		endpoints = append(endpoints, buildChainNodeEndpoints(entry, vc.cfg, b.ClientUUID, resolvedOpts)...)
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
	entry NodeConfig,
	chain ChainConfig,
	clientUUID string,
	opts SubscriptionOptions,
) []SubscriptionEndpoint {
	label := strings.TrimSpace(chain.Label)
	if label == "" {
		label = strings.TrimSpace(chain.Name)
	}
	if label == "" {
		label = entry.Name
	}

	port := chain.EntryPort
	if port == 0 {
		port = DefaultPublicPort
	}

	fp := opts.Fingerprint
	if entry.Fingerprint != "" {
		fp = strings.ToLower(entry.Fingerprint)
	}
	spx := opts.SpiderX
	if entry.SpiderX != "" {
		spx = entry.SpiderX
	}

	base := SubscriptionEndpoint{
		Label:         label,
		NodeName:      entry.Name,
		Port:          port,
		SNI:           entry.RealitySNI,
		PublicKey:     entry.RealityPublicKey,
		ShortID:       entry.RealityShortID,
		Fingerprint:   fp,
		SpiderX:       spx,
		Transport:     ClientTransportXHTTP,
		XHTTPPath:     opts.XHTTPPath,
		XHTTPMode:     opts.XHTTPMode,
		XPaddingBytes: opts.XPaddingBytes,
		ClientUUID:    clientUUID,
		ChainID:       chain.ID,
		ChainLabel:    chain.Label,
	}
	if entry.ClientTransport == ClientTransportVision {
		base.Transport = "tcp"
		base.Flow = VLESSFlowVision
		base.XHTTPPath = ""
		base.XHTTPMode = ""
		base.XPaddingBytes = ""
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
