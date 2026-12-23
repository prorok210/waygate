package topology

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

type ClientGroupKey struct {
	InboundTag  string // "" = primary/default inbound; else named inbound slug
	IsL4        bool
	Port        int
	Family      string
	AcceptProxy bool
}

type ClientListenerGroup struct {
	Key        ClientGroupKey
	Inbound    ResolvedClientInbound
	ListenPort int
	Specs      []InboundListenerSpec
	Chains     []CompiledChain
}

func ResolveXrayTargetPort(node NodeConfig, entryPort int) int {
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

func ResolveNodeClientGroups(vn CompiledNode, chains []CompiledChain, nodesByID map[int64]CompiledNode) ([]ClientListenerGroup, error) {
	byKey := make(map[ClientGroupKey]*ClientListenerGroup)
	keys := make([]ClientGroupKey, 0)
	wg0Ports := make(map[wg0PortKey]netip.Addr)

	for _, c := range chains {
		if c.TerminatingIdx < 0 || c.TerminatingIdx >= len(c.Hops) {
			continue
		}
		termHop := c.Hops[c.TerminatingIdx]
		if termHop.Kind != ChainHopKindNode || termHop.NodeID != vn.Cfg.ID {
			continue
		}
		key, err := buildClientGroupKey(vn, c, nodesByID, wg0Ports)
		if err != nil {
			return nil, err
		}
		grp, exists := byKey[key]
		if !exists {
			grp = &ClientListenerGroup{Key: key, Inbound: c.Inbound}
			byKey[key] = grp
			keys = append(keys, key)
		}
		grp.Chains = append(grp.Chains, c)
	}

	coalesceDualL4Groups(byKey, &keys)
	if err := validateClientGroupCoexistence(vn.Cfg.Name, keys); err != nil {
		return nil, err
	}
	sortClientGroupKeys(keys)

	groups := make([]ClientListenerGroup, 0, len(keys))
	for _, k := range keys {
		grp := byKey[k]
		sort.Slice(grp.Chains, func(i, j int) bool {
			return grp.Chains[i].Cfg.ID < grp.Chains[j].Cfg.ID
		})
		specs, listenPort, err := resolveGroupListenerSpecs(vn, *grp, wg0Ports)
		if err != nil {
			return nil, err
		}
		grp.Specs = specs
		grp.ListenPort = listenPort
		groups = append(groups, *grp)
	}
	return groups, nil
}

// validateClientGroupCoexistence rejects incompatible listener combinations on the same
// terminating node before generating wire inbounds (e.g., mixed HAProxy send_proxy_v2 on
// one inbound/port, or mixing direct public + non-wg0 public L4 on one named inbound).
func validateClientGroupCoexistence(nodeName string, keys []ClientGroupKey) error {
	type inbPortKey struct {
		inboundTag string
		port       int
	}
	directByInb := make(map[string]int)
	l4ProxyByPort := make(map[inbPortKey]bool)
	for _, k := range keys {
		if !k.IsL4 && k.InboundTag != "" {
			directByInb[k.InboundTag] = k.Port
		}
		if k.IsL4 {
			pk := inbPortKey{inboundTag: k.InboundTag, port: k.Port}
			if prev, exists := l4ProxyByPort[pk]; exists && prev != k.AcceptProxy {
				return fmt.Errorf(
					"xray: node %q inbound %q port %d mixes incompatible HAProxy send_proxy_v2 settings across L4 chains",
					nodeName, FormatInboundScope(k.InboundTag), k.Port,
				)
			}
			l4ProxyByPort[pk] = k.AcceptProxy
		}
	}
	for _, k := range keys {
		if k.IsL4 && k.InboundTag != "" && k.Family != TransitFamilyWG0 {
			if _, hasDirect := directByInb[k.InboundTag]; hasDirect {
				return fmt.Errorf(
					"xray: node %q named client_inbound %q cannot serve both direct chains and non-wg0 HAProxy L4 chains on port %d (use wg0 transit or separate inbounds)",
					nodeName, k.InboundTag, k.Port,
				)
			}
		}
	}
	return nil
}

func FormatInboundScope(tag string) string {
	if tag == "" {
		return "default"
	}
	return tag
}

const l4FamilyDual = "dual"

// coalesceDualL4Groups folds single-family ipv4/ipv6 L4 groups into an existing dual-stack
// group on the same (inboundTag, port, acceptProxy) so dual-stack L4 listeners never collide
// with separate -v4 / -v6 binds or tags on the same terminating Xray node.
func coalesceDualL4Groups(byKey map[ClientGroupKey]*ClientListenerGroup, keys *[]ClientGroupKey) {
	kept := make([]ClientGroupKey, 0, len(*keys))
	for _, k := range *keys {
		if k.IsL4 && (k.Family == TransitFamilyIPv4 || k.Family == TransitFamilyIPv6) {
			dualKey := ClientGroupKey{
				InboundTag:  k.InboundTag,
				IsL4:        true,
				Port:        k.Port,
				Family:      l4FamilyDual,
				AcceptProxy: k.AcceptProxy,
			}
			if dualGrp, ok := byKey[dualKey]; ok {
				if grp := byKey[k]; grp != nil {
					dualGrp.Chains = append(dualGrp.Chains, grp.Chains...)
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

func buildClientGroupKey(vn CompiledNode, c CompiledChain, nodesByID map[int64]CompiledNode, wg0Ports map[wg0PortKey]netip.Addr) (ClientGroupKey, error) {
	inb := c.Inbound
	if c.TerminatingIdx == 0 {
		if inb.Tag != "" {
			return ClientGroupKey{InboundTag: inb.Tag, IsL4: false, Port: inb.Port}, nil
		}
		return ClientGroupKey{InboundTag: "", IsL4: false, Port: normalizeDirectClientPortKey(c.Cfg.EntryPort)}, nil
	}
	upstreamVN := nodesByID[c.Hops[c.TerminatingIdx-1].NodeID]
	edgeFamily := c.Hops[c.TerminatingIdx].TransitFamily
	if IsPreferTransitFamily(edgeFamily) {
		edgeFamily = l4FamilyDual
	}
	targetPort := EffectiveNodeXrayTargetPort(vn, c.Cfg.EntryPort)
	if inb.Tag != "" {
		targetPort = inb.Port
	}
	if targetPort < 1 || targetPort > 65535 {
		return ClientGroupKey{}, fmt.Errorf("xray: node %q has invalid target port %d", vn.Cfg.Name, targetPort)
	}
	acceptProxy := upstreamVN.Hints.HAProxy.SendProxyV2
	if inb.AcceptProxyProtocol != nil {
		acceptProxy = *inb.AcceptProxyProtocol
	}
	if edgeFamily == TransitFamilyWG0 {
		addr, err := netip.ParseAddr(strings.TrimSpace(vn.Cfg.WGIP))
		if err != nil || !addr.IsValid() {
			return ClientGroupKey{}, fmt.Errorf("xray: node %q requires valid wg_ip for wg0 L4 listener", vn.Cfg.Name)
		}
		wg0Ports[wg0PortKey{inboundTag: inb.Tag, port: targetPort}] = addr.Unmap()
	}
	return ClientGroupKey{
		InboundTag:  inb.Tag,
		IsL4:        true,
		Port:        targetPort,
		Family:      edgeFamily,
		AcceptProxy: acceptProxy,
	}, nil
}

func sortClientGroupKeys(keys []ClientGroupKey) {
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].InboundTag != keys[j].InboundTag {
			return keys[i].InboundTag < keys[j].InboundTag
		}
		if keys[i].IsL4 != keys[j].IsL4 {
			return !keys[i].IsL4
		}
		if keys[i].Port != keys[j].Port {
			return keys[i].Port < keys[j].Port
		}
		if keys[i].Family != keys[j].Family {
			return keys[i].Family < keys[j].Family
		}
		return !keys[i].AcceptProxy && keys[j].AcceptProxy
	})
}

func resolveGroupListenerSpecs(vn CompiledNode, grp ClientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]InboundListenerSpec, int, error) {
	if !grp.Key.IsL4 {
		return resolveDirectGroupSpecs(vn, grp, wg0Ports)
	}
	return resolveL4GroupSpecs(vn, grp, wg0Ports)
}

func resolveDirectGroupSpecs(vn CompiledNode, grp ClientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]InboundListenerSpec, int, error) {
	if grp.Inbound.Tag != "" {
		return resolveNamedDirectGroupSpecs(vn, grp.Inbound, wg0Ports)
	}
	portKey := grp.Key.Port
	specs, listenPort, err := resolveClientPortListeners(vn, portKey)
	if err != nil {
		return nil, 0, err
	}
	usesSNIMuxPort := EffectiveNodeSNIMux(vn) && (portKey == 0 || portKey == DefaultPublicPort)
	if vn.SecurityMode != SecurityModeNone {
		if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: "", port: listenPort}]; hasWG0 && !usesSNIMuxPort {
			specs, err = narrowDirectSpecsForWG0(vn, listenPort, portKey, "", wgAddr)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	if vn.SecurityMode == SecurityModeNone || !usesSNIMuxPort {
		for i := range specs {
			specs[i].Sockopt = MergeClientSockopt(specs[i].Sockopt, vn.Hints, vn.Hints.Sockopt.AcceptProxyProtocol)
		}
	}
	return specs, listenPort, nil
}

func resolveNamedDirectGroupSpecs(vn CompiledNode, inb ResolvedClientInbound, wg0Ports map[wg0PortKey]netip.Addr) ([]InboundListenerSpec, int, error) {
	prefix := NamedInboundWireTagPrefix(inb.Tag)
	port := inb.Port
	if inb.SecurityMode == SecurityModeNone {
		listen := FirstNonEmpty(inb.NoneListenAddr, DefaultNoneListenAddr)
		var sock *SockoptSettings
		if listen == "::1" {
			sock = &SockoptSettings{V6Only: true}
		}
		return []InboundListenerSpec{{
			Tag:     prefix,
			Listen:  listen,
			Port:    port,
			Sockopt: MergeClientSockopt(sock, vn.Hints, inb.AcceptProxyProtocol),
		}}, port, nil
	}
	if inb.BehindSNIMux {
		var specs []InboundListenerSpec
		if vn.HasV4 {
			specs = append(specs, InboundListenerSpec{
				Tag:     prefix + "--v4",
				Listen:  "127.0.0.1",
				Port:    port,
				Sockopt: &SockoptSettings{AcceptProxyProtocol: true},
			})
		}
		if vn.HasV6 {
			specs = append(specs, InboundListenerSpec{
				Tag:     prefix + "--v6",
				Listen:  "::1",
				Port:    port,
				Sockopt: &SockoptSettings{V6Only: true, AcceptProxyProtocol: true},
			})
		}
		return specs, port, nil
	}

	var specs []InboundListenerSpec
	var err error
	if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: inb.Tag, port: port}]; hasWG0 {
		specs, err = narrowDirectSpecsForWG0(vn, port, 0, inb.Tag, wgAddr)
		if err != nil {
			return nil, 0, err
		}
	} else {
		specs = buildNamedPublicDirectSpecs(vn, prefix, port)
	}
	for i := range specs {
		specs[i].Sockopt = MergeClientSockopt(specs[i].Sockopt, vn.Hints, inb.AcceptProxyProtocol)
	}
	return specs, port, nil
}

func buildNamedPublicDirectSpecs(vn CompiledNode, prefix string, port int) []InboundListenerSpec {
	switch {
	case vn.HasV4 && vn.HasV6:
		return []InboundListenerSpec{{Tag: prefix, Listen: "::", Port: port}}
	case vn.HasV4:
		return []InboundListenerSpec{{Tag: prefix + "--v4", Listen: "0.0.0.0", Port: port}}
	case vn.HasV6:
		return []InboundListenerSpec{{Tag: prefix + "--v6", Listen: "::", Port: port, Sockopt: &SockoptSettings{V6Only: true}}}
	default:
		return nil
	}
}

func resolveLoopbackNoneClientListeners(vn CompiledNode, portKey int) ([]InboundListenerSpec, int, error) {
	port := portKey
	baseTag := fmt.Sprintf("client-p%d", portKey)
	if portKey == 0 {
		p, err := EffectiveDirectPort(vn.Cfg)
		if err != nil {
			return nil, 0, err
		}
		port = p
		baseTag = "client"
	}
	listen := vn.Hints.TLS.NoneListenAddr
	if listen == "" {
		listen = DefaultNoneListenAddr
	}
	var sock *SockoptSettings
	if listen == "::1" {
		sock = &SockoptSettings{V6Only: true}
	}
	return []InboundListenerSpec{
		{
			Tag:     baseTag,
			Listen:  listen,
			Port:    port,
			Sockopt: sock,
		},
	}, port, nil
}

func narrowDirectSpecsForWG0(vn CompiledNode, port, portKey int, inboundTag string, wgAddr netip.Addr) ([]InboundListenerSpec, error) {
	v4Tag, v6Tag := directSplitTags(portKey, inboundTag)
	var specs []InboundListenerSpec
	if vn.HasV4 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(vn.Cfg.PublicIPv4)
			if v4Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		specs = append(specs, InboundListenerSpec{Tag: v4Tag, Listen: v4Listen, Port: port})
	}
	if vn.HasV6 {
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(vn.Cfg.PublicIPv6)
			if v6Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		specs = append(specs, InboundListenerSpec{Tag: v6Tag, Listen: v6Listen, Port: port, Sockopt: &SockoptSettings{V6Only: true}})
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

func resolveL4GroupSpecs(vn CompiledNode, grp ClientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]InboundListenerSpec, int, error) {
	key := grp.Key
	port := key.Port
	wgKey := wg0PortKey{inboundTag: key.InboundTag, port: port}
	acceptPtr := grp.Inbound.AcceptProxyProtocol
	var spec InboundListenerSpec
	switch key.Family {
	case TransitFamilyWG0:
		wgAddr := wg0Ports[wgKey]
		var sock *SockoptSettings
		if wgAddr.Is6() || key.AcceptProxy {
			sock = &SockoptSettings{V6Only: wgAddr.Is6(), AcceptProxyProtocol: key.AcceptProxy}
		}
		spec = InboundListenerSpec{
			Tag:     l4InboundTag(key.InboundTag, "wg", port),
			Listen:  strings.TrimSpace(vn.Cfg.WGIP),
			Port:    port,
			Sockopt: MergeClientSockopt(sock, vn.Hints, acceptPtr),
		}
	case TransitFamilyIPv4:
		listen := "0.0.0.0"
		if wgAddr, ok := wg0Ports[wgKey]; ok && wgAddr.Is4() {
			listen = strings.TrimSpace(vn.Cfg.PublicIPv4)
			if listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		var sock *SockoptSettings
		if key.AcceptProxy {
			sock = &SockoptSettings{AcceptProxyProtocol: true}
		}
		spec = InboundListenerSpec{
			Tag:     l4InboundTag(key.InboundTag, "v4", port),
			Listen:  listen,
			Port:    port,
			Sockopt: MergeClientSockopt(sock, vn.Hints, acceptPtr),
		}
	case TransitFamilyIPv6:
		listen := "::"
		if wgAddr, ok := wg0Ports[wgKey]; ok && wgAddr.Is6() {
			listen = strings.TrimSpace(vn.Cfg.PublicIPv6)
			if listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		sock := &SockoptSettings{V6Only: true, AcceptProxyProtocol: key.AcceptProxy}
		spec = InboundListenerSpec{
			Tag:     l4InboundTag(key.InboundTag, "v6", port),
			Listen:  listen,
			Port:    port,
			Sockopt: MergeClientSockopt(sock, vn.Hints, acceptPtr),
		}
	case l4FamilyDual:
		return resolveDualL4GroupSpecs(vn, grp, wg0Ports)
	default:
		return nil, 0, fmt.Errorf("xray: unsupported L4 listener family %q", key.Family)
	}
	return []InboundListenerSpec{spec}, port, nil
}

func resolveDualL4GroupSpecs(vn CompiledNode, grp ClientListenerGroup, wg0Ports map[wg0PortKey]netip.Addr) ([]InboundListenerSpec, int, error) {
	key := grp.Key
	port := key.Port
	acceptPtr := grp.Inbound.AcceptProxyProtocol
	if wgAddr, hasWG0 := wg0Ports[wg0PortKey{inboundTag: key.InboundTag, port: port}]; hasWG0 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(vn.Cfg.PublicIPv4)
			if v4Listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(vn.Cfg.PublicIPv6)
			if v6Listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.Cfg.Name, port)
			}
		}
		var v4Sock *SockoptSettings
		if key.AcceptProxy {
			v4Sock = &SockoptSettings{AcceptProxyProtocol: true}
		}
		v6Sock := &SockoptSettings{V6Only: true, AcceptProxyProtocol: key.AcceptProxy}
		return []InboundListenerSpec{
			{
				Tag:     l4InboundTag(key.InboundTag, "v4", port),
				Listen:  v4Listen,
				Port:    port,
				Sockopt: MergeClientSockopt(v4Sock, vn.Hints, acceptPtr),
			},
			{
				Tag:     l4InboundTag(key.InboundTag, "v6", port),
				Listen:  v6Listen,
				Port:    port,
				Sockopt: MergeClientSockopt(v6Sock, vn.Hints, acceptPtr),
			},
		}, port, nil
	}
	var sock *SockoptSettings
	if key.AcceptProxy {
		sock = &SockoptSettings{AcceptProxyProtocol: true}
	}
	return []InboundListenerSpec{
		{
			Tag:     l4InboundTag(key.InboundTag, "", port),
			Listen:  "::",
			Port:    port,
			Sockopt: MergeClientSockopt(sock, vn.Hints, acceptPtr),
		},
	}, port, nil
}

// MergeClientSockopt applies node-level TCP keepalive, fast open, and proxy protocol hints
// onto an optional base SockoptSettings, returning nil if all fields are zero.
func MergeClientSockopt(base *SockoptSettings, hints NodeHints, acceptProxy *bool) *SockoptSettings {
	var cp SockoptSettings
	if base != nil {
		cp = *base
	}
	if hints.Sockopt.TCPKeepAlive != nil && *hints.Sockopt.TCPKeepAlive > 0 {
		cp.TCPKeepAliveInterval = *hints.Sockopt.TCPKeepAlive
	}
	if hints.Sockopt.TCPKeepAliveIdle != nil && *hints.Sockopt.TCPKeepAliveIdle > 0 {
		cp.TCPKeepAliveIdle = *hints.Sockopt.TCPKeepAliveIdle
	}
	if hints.Sockopt.TCPFastOpen != nil {
		v := *hints.Sockopt.TCPFastOpen
		cp.TCPFastOpen = &v
	}
	if acceptProxy != nil && !cp.AcceptProxyProtocol {
		cp.AcceptProxyProtocol = *acceptProxy
	}
	if isZeroSockopt(cp) {
		return nil
	}
	return &cp
}

func isZeroSockopt(s SockoptSettings) bool {
	return !s.V6Only && !s.AcceptProxyProtocol && s.DialerProxy == "" && s.DomainStrategy == "" &&
		s.TCPKeepAliveInterval == 0 && s.TCPKeepAliveIdle == 0 && s.TCPFastOpen == nil
}
