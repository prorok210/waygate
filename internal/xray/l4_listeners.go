package xray

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

type clientGroupKey struct {
	inboundTag  string // "" = primary/default inbound; else named inbound slug
	isL4        bool
	port        int
	family      string
	acceptProxy bool
}

type clientListenerGroup struct {
	key        clientGroupKey
	inbound    resolvedClientInbound
	listenPort int
	specs      []inboundListenerSpec
	chains     []validatedChain
}

func resolveXrayTargetPort(node NodeConfig, entryPort int) int {
	if entryPort > 0 {
		return entryPort
	}
	if node.ExitSNIMux {
		if node.DirectPort > 0 {
			return node.DirectPort
		}
		return DefaultDirectPort
	}
	return DefaultPublicPort
}

type wg0PortKey struct {
	inboundTag string
	port       int
}

func resolveNodeClientGroups(vn validatedNode, chains []validatedChain, nodesByID map[int64]validatedNode) ([]clientListenerGroup, error) {
	byKey := make(map[clientGroupKey]*clientListenerGroup)
	keys := make([]clientGroupKey, 0)
	wg0Ports := make(map[wg0PortKey]netip.Addr)

	for _, c := range chains {
		if c.terminatingIdx < 0 || c.terminatingIdx >= len(c.hops) {
			continue
		}
		termHop := c.hops[c.terminatingIdx]
		if termHop.Kind != ChainHopKindNode || termHop.NodeID != vn.cfg.ID {
			continue
		}
		key, err := buildClientGroupKey(vn, c, nodesByID, wg0Ports)
		if err != nil {
			return nil, err
		}
		grp, exists := byKey[key]
		if !exists {
			grp = &clientListenerGroup{key: key, inbound: c.inbound}
			byKey[key] = grp
			keys = append(keys, key)
		}
		grp.chains = append(grp.chains, c)
	}

	coalesceDualL4Groups(byKey, &keys)
	if err := validateClientGroupCoexistence(vn.cfg.Name, keys); err != nil {
		return nil, err
	}
	sortClientGroupKeys(keys)

	groups := make([]clientListenerGroup, 0, len(keys))
	for _, k := range keys {
		grp := byKey[k]
		sort.Slice(grp.chains, func(i, j int) bool {
			return grp.chains[i].cfg.ID < grp.chains[j].cfg.ID
		})
		specs, listenPort, err := resolveGroupListenerSpecs(vn, *grp, wg0Ports)
		if err != nil {
			return nil, err
		}
		grp.specs = specs
		grp.listenPort = listenPort
		groups = append(groups, *grp)
	}
	return groups, nil
}

// validateClientGroupCoexistence rejects incompatible listener combinations on the same
// terminating node before generating wire inbounds (e.g., mixed HAProxy send_proxy_v2 on
// one inbound/port, or mixing direct public + non-wg0 public L4 on one named inbound).
func validateClientGroupCoexistence(nodeName string, keys []clientGroupKey) error {
	type inbPortKey struct {
		inboundTag string
		port       int
	}
	directByInb := make(map[string]int)
	l4ProxyByPort := make(map[inbPortKey]bool)
	for _, k := range keys {
		if !k.isL4 && k.inboundTag != "" {
			directByInb[k.inboundTag] = k.port
		}
		if k.isL4 {
			pk := inbPortKey{inboundTag: k.inboundTag, port: k.port}
			if prev, exists := l4ProxyByPort[pk]; exists && prev != k.acceptProxy {
				return fmt.Errorf(
					"xray: node %q inbound %q port %d mixes incompatible HAProxy send_proxy_v2 settings across L4 chains",
					nodeName, formatInboundScope(k.inboundTag), k.port,
				)
			}
			l4ProxyByPort[pk] = k.acceptProxy
		}
	}
	for _, k := range keys {
		if k.isL4 && k.inboundTag != "" && k.family != TransitFamilyWG0 {
			if _, hasDirect := directByInb[k.inboundTag]; hasDirect {
				return fmt.Errorf(
					"xray: node %q named client_inbound %q cannot serve both direct chains and non-wg0 HAProxy L4 chains on port %d (use wg0 transit or separate inbounds)",
					nodeName, k.inboundTag, k.port,
				)
			}
		}
	}
	return nil
}

func formatInboundScope(tag string) string {
	if tag == "" {
		return "default"
	}
	return tag
}

const l4FamilyDual = "dual"

// coalesceDualL4Groups folds single-family ipv4/ipv6 L4 groups into an existing dual-stack
// group on the same (inboundTag, port, acceptProxy) so dual-stack L4 listeners never collide
// with separate -v4 / -v6 binds or tags on the same terminating Xray node.
func coalesceDualL4Groups(byKey map[clientGroupKey]*clientListenerGroup, keys *[]clientGroupKey) {
	kept := make([]clientGroupKey, 0, len(*keys))
	for _, k := range *keys {
		if k.isL4 && (k.family == TransitFamilyIPv4 || k.family == TransitFamilyIPv6) {
			dualKey := clientGroupKey{
				inboundTag:  k.inboundTag,
				isL4:        true,
				port:        k.port,
				family:      l4FamilyDual,
				acceptProxy: k.acceptProxy,
			}
			if dualGrp, ok := byKey[dualKey]; ok {
				if grp := byKey[k]; grp != nil {
					dualGrp.chains = append(dualGrp.chains, grp.chains...)
				}
				delete(byKey, k)
				continue
			}
		}
		kept = append(kept, k)
	}
	*keys = kept
}

// normalizeDirectClientPortKey folds explicit DefaultPublicPort (443) into 0 so
// entry_port 0 (auto) and entry_port 443 share one direct client listener group
// and inbound tag ("client" / "client-v4" / "client-v6") on all Xray nodes.
func normalizeDirectClientPortKey(port int) int {
	if port == DefaultPublicPort {
		return 0
	}
	return port
}

func buildClientGroupKey(vn validatedNode, c validatedChain, nodesByID map[int64]validatedNode, wg0Ports map[wg0PortKey]netip.Addr) (clientGroupKey, error) {
	inb := c.inbound
	if c.terminatingIdx == 0 {
		if inb.tag != "" {
			return clientGroupKey{inboundTag: inb.tag, isL4: false, port: inb.port}, nil
		}
		return clientGroupKey{inboundTag: "", isL4: false, port: normalizeDirectClientPortKey(c.cfg.EntryPort)}, nil
	}
	upstreamVN := nodesByID[c.hops[c.terminatingIdx-1].NodeID]
	edgeFamily := c.hops[c.terminatingIdx].TransitFamily
	if IsPreferTransitFamily(edgeFamily) {
		edgeFamily = l4FamilyDual
	}
	targetPort := resolveXrayTargetPort(vn.cfg, c.cfg.EntryPort)
	if inb.tag != "" {
		targetPort = inb.port
	}
	if targetPort < 1 || targetPort > 65535 {
		return clientGroupKey{}, fmt.Errorf("xray: node %q has invalid target port %d", vn.cfg.Name, targetPort)
	}
	acceptProxy := upstreamVN.hints.haSendProxyV2
	if inb.acceptProxyProtocol != nil {
		acceptProxy = *inb.acceptProxyProtocol
	}
	if edgeFamily == TransitFamilyWG0 {
		addr, err := netip.ParseAddr(strings.TrimSpace(vn.cfg.WGIP))
		if err != nil || !addr.IsValid() {
			return clientGroupKey{}, fmt.Errorf("xray: node %q requires valid wg_ip for wg0 L4 listener", vn.cfg.Name)
		}
		wg0Ports[wg0PortKey{inboundTag: inb.tag, port: targetPort}] = addr.Unmap()
	}
	return clientGroupKey{
		inboundTag:  inb.tag,
		isL4:        true,
		port:        targetPort,
		family:      edgeFamily,
		acceptProxy: acceptProxy,
	}, nil
}

func sortClientGroupKeys(keys []clientGroupKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].inboundTag != keys[j].inboundTag {
			return keys[i].inboundTag < keys[j].inboundTag
		}
		if keys[i].isL4 != keys[j].isL4 {
			return !keys[i].isL4
		}
		if keys[i].port != keys[j].port {
			return keys[i].port < keys[j].port
		}
		if keys[i].family != keys[j].family {
			return keys[i].family < keys[j].family
		}
		return !keys[i].acceptProxy && keys[j].acceptProxy
	})
}

func resolveGroupListenerSpecs(vn validatedNode, grp clientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]inboundListenerSpec, int, error) {
	if !grp.key.isL4 {
		return resolveDirectGroupSpecs(vn, grp, wg0Ports)
	}
	return resolveL4GroupSpecs(vn, grp, wg0Ports)
}

func resolveDirectGroupSpecs(vn validatedNode, grp clientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]inboundListenerSpec, int, error) {
	if grp.inbound.tag != "" {
		return resolveNamedDirectGroupSpecs(vn, grp.inbound, wg0Ports)
	}
	portKey := grp.key.port
	specs, listenPort, err := resolveClientPortListeners(vn, portKey)
	if err != nil {
		return nil, 0, err
	}
	if vn.securityMode != SecurityModeNone {
		if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: "", port: listenPort}]; hasWG0 && !isSNIMuxClientPort(vn.cfg, portKey) {
			specs, err = narrowDirectSpecsForWG0(vn, listenPort, portKey, "", wgAddr)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	if vn.securityMode == SecurityModeNone || !isSNIMuxClientPort(vn.cfg, portKey) {
		for i := range specs {
			specs[i].sockopt = mergeClientSockopt(specs[i].sockopt, vn.hints, vn.hints.acceptProxyProtocol)
		}
	}
	return specs, listenPort, nil
}

func resolveNamedDirectGroupSpecs(vn validatedNode, inb resolvedClientInbound, wg0Ports map[wg0PortKey]netip.Addr) ([]inboundListenerSpec, int, error) {
	prefix := NamedInboundWireTagPrefix(inb.tag)
	port := inb.port
	if inb.securityMode == SecurityModeNone {
		listen := firstSubNonEmpty(inb.noneListenAddr, DefaultNoneListenAddr)
		var sock *SockoptSettings
		if listen == "::1" {
			sock = &SockoptSettings{V6Only: true}
		}
		return []inboundListenerSpec{{
			tag:     prefix,
			listen:  listen,
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints, inb.acceptProxyProtocol),
		}}, port, nil
	}
	if inb.behindSNIMux {
		var specs []inboundListenerSpec
		if vn.hasV4 {
			specs = append(specs, inboundListenerSpec{
				tag:     prefix + "--v4",
				listen:  "127.0.0.1",
				port:    port,
				sockopt: &SockoptSettings{AcceptProxyProtocol: true},
			})
		}
		if vn.hasV6 {
			specs = append(specs, inboundListenerSpec{
				tag:     prefix + "--v6",
				listen:  "::1",
				port:    port,
				sockopt: &SockoptSettings{V6Only: true, AcceptProxyProtocol: true},
			})
		}
		return specs, port, nil
	}

	var specs []inboundListenerSpec
	var err error
	if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: inb.tag, port: port}]; hasWG0 {
		specs, err = narrowDirectSpecsForWG0(vn, port, 0, inb.tag, wgAddr)
		if err != nil {
			return nil, 0, err
		}
	} else {
		specs = buildNamedPublicDirectSpecs(vn, prefix, port)
	}
	for i := range specs {
		specs[i].sockopt = mergeClientSockopt(specs[i].sockopt, vn.hints, inb.acceptProxyProtocol)
	}
	return specs, port, nil
}

func buildNamedPublicDirectSpecs(vn validatedNode, prefix string, port int) []inboundListenerSpec {
	switch {
	case vn.hasV4 && vn.hasV6:
		return []inboundListenerSpec{{tag: prefix, listen: "::", port: port}}
	case vn.hasV4:
		return []inboundListenerSpec{{tag: prefix + "--v4", listen: "0.0.0.0", port: port}}
	case vn.hasV6:
		return []inboundListenerSpec{{tag: prefix + "--v6", listen: "::", port: port, sockopt: &SockoptSettings{V6Only: true}}}
	default:
		return nil
	}
}

func resolveLoopbackNoneClientListeners(vn validatedNode, portKey int) ([]inboundListenerSpec, int, error) {
	port := portKey
	baseTag := fmt.Sprintf("client-p%d", portKey)
	if portKey == 0 {
		p, err := effectiveDirectPort(vn.cfg)
		if err != nil {
			return nil, 0, err
		}
		port = p
		baseTag = "client"
	}
	listen := vn.hints.noneListenAddr
	if listen == "" {
		listen = DefaultNoneListenAddr
	}
	var sock *SockoptSettings
	if listen == "::1" {
		sock = &SockoptSettings{V6Only: true}
	}
	return []inboundListenerSpec{
		{
			tag:     baseTag,
			listen:  listen,
			port:    port,
			sockopt: sock,
		},
	}, port, nil
}

func narrowDirectSpecsForWG0(vn validatedNode, port, portKey int, inboundTag string, wgAddr netip.Addr) ([]inboundListenerSpec, error) {
	v4Tag, v6Tag := directSplitTags(portKey, inboundTag)
	var specs []inboundListenerSpec
	if vn.hasV4 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(vn.cfg.PublicIPv4)
			if v4Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		specs = append(specs, inboundListenerSpec{tag: v4Tag, listen: v4Listen, port: port})
	}
	if vn.hasV6 {
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(vn.cfg.PublicIPv6)
			if v6Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		specs = append(specs, inboundListenerSpec{tag: v6Tag, listen: v6Listen, port: port, sockopt: &SockoptSettings{V6Only: true}})
	}
	return specs, nil
}

func directSplitTags(portKey int, inboundTag string) (string, string) {
	if inboundTag != "" {
		prefix := NamedInboundWireTagPrefix(inboundTag)
		return prefix + "--v4", prefix + "--v6"
	}
	portKey = normalizeDirectClientPortKey(portKey)
	baseTag := fmt.Sprintf("client-p%d", portKey)
	if portKey == 0 {
		baseTag = "client"
	}
	return baseTag + "-v4", baseTag + "-v6"
}

func l4InboundTag(inboundTag, familySuffix string, port int) string {
	if inboundTag != "" {
		prefix := NamedInboundWireTagPrefix(inboundTag)
		if familySuffix == "" {
			return prefix + "--l4"
		}
		return prefix + "--l4-" + familySuffix
	}
	base := "client-l4"
	if familySuffix != "" {
		base = "client-l4-" + familySuffix
	}
	if port == DefaultPublicPort {
		return base
	}
	return fmt.Sprintf("%s-p%d", base, port)
}

func resolveL4GroupSpecs(vn validatedNode, grp clientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]inboundListenerSpec, int, error) {
	key := grp.key
	port := key.port
	wgKey := wg0PortKey{inboundTag: key.inboundTag, port: port}
	acceptPtr := grp.inbound.acceptProxyProtocol
	var spec inboundListenerSpec
	switch key.family {
	case TransitFamilyWG0:
		wgAddr := wg0Ports[wgKey]
		var sock *SockoptSettings
		if wgAddr.Is6() || key.acceptProxy {
			sock = &SockoptSettings{V6Only: wgAddr.Is6(), AcceptProxyProtocol: key.acceptProxy}
		}
		spec = inboundListenerSpec{
			tag:     l4InboundTag(key.inboundTag, "wg", port),
			listen:  strings.TrimSpace(vn.cfg.WGIP),
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints, acceptPtr),
		}
	case TransitFamilyIPv4:
		listen := "0.0.0.0"
		if wgAddr, ok := wg0Ports[wgKey]; ok && wgAddr.Is4() {
			listen = strings.TrimSpace(vn.cfg.PublicIPv4)
			if listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		var sock *SockoptSettings
		if key.acceptProxy {
			sock = &SockoptSettings{AcceptProxyProtocol: true}
		}
		spec = inboundListenerSpec{
			tag:     l4InboundTag(key.inboundTag, "v4", port),
			listen:  listen,
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints, acceptPtr),
		}
	case TransitFamilyIPv6:
		listen := "::"
		if wgAddr, ok := wg0Ports[wgKey]; ok && wgAddr.Is6() {
			listen = strings.TrimSpace(vn.cfg.PublicIPv6)
			if listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		sock := &SockoptSettings{V6Only: true, AcceptProxyProtocol: key.acceptProxy}
		spec = inboundListenerSpec{
			tag:     l4InboundTag(key.inboundTag, "v6", port),
			listen:  listen,
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints, acceptPtr),
		}
	case l4FamilyDual:
		return resolveDualL4GroupSpecs(vn, grp, wg0Ports)
	default:
		return nil, 0, fmt.Errorf("xray: unsupported L4 listener family %q", key.family)
	}
	return []inboundListenerSpec{spec}, port, nil
}

func resolveDualL4GroupSpecs(vn validatedNode, grp clientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]inboundListenerSpec, int, error) {
	key := grp.key
	port := key.port
	acceptPtr := grp.inbound.acceptProxyProtocol
	if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: key.inboundTag, port: port}]; hasWG0 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(vn.cfg.PublicIPv4)
			if v4Listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(vn.cfg.PublicIPv6)
			if v6Listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		var v4Sock *SockoptSettings
		if key.acceptProxy {
			v4Sock = &SockoptSettings{AcceptProxyProtocol: true}
		}
		v6Sock := &SockoptSettings{V6Only: true, AcceptProxyProtocol: key.acceptProxy}
		return []inboundListenerSpec{
			{
				tag:     l4InboundTag(key.inboundTag, "v4", port),
				listen:  v4Listen,
				port:    port,
				sockopt: mergeClientSockopt(v4Sock, vn.hints, acceptPtr),
			},
			{
				tag:     l4InboundTag(key.inboundTag, "v6", port),
				listen:  v6Listen,
				port:    port,
				sockopt: mergeClientSockopt(v6Sock, vn.hints, acceptPtr),
			},
		}, port, nil
	}
	var sock *SockoptSettings
	if key.acceptProxy {
		sock = &SockoptSettings{AcceptProxyProtocol: true}
	}
	return []inboundListenerSpec{
		{
			tag:     l4InboundTag(key.inboundTag, "", port),
			listen:  "::",
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints, acceptPtr),
		},
	}, port, nil
}
