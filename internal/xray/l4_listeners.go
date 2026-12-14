package xray

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

type clientGroupKey struct {
	isL4        bool
	port        int
	family      string
	acceptProxy bool
}

type clientListenerGroup struct {
	key        clientGroupKey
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

func resolveNodeClientGroups(vn validatedNode, chains []validatedChain, nodesByID map[int64]validatedNode) ([]clientListenerGroup, error) {
	byKey := make(map[clientGroupKey]*clientListenerGroup)
	keys := make([]clientGroupKey, 0)
	wg0Ports := make(map[int]netip.Addr)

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
			grp = &clientListenerGroup{key: key}
			byKey[key] = grp
			keys = append(keys, key)
		}
		grp.chains = append(grp.chains, c)
	}

	coalesceDualL4Groups(byKey, &keys)
	sortClientGroupKeys(keys)

	groups := make([]clientListenerGroup, 0, len(keys))
	for _, k := range keys {
		grp := byKey[k]
		sort.Slice(grp.chains, func(i, j int) bool {
			return grp.chains[i].cfg.ID < grp.chains[j].cfg.ID
		})
		specs, listenPort, err := resolveGroupListenerSpecs(vn, k, wg0Ports)
		if err != nil {
			return nil, err
		}
		grp.specs = specs
		grp.listenPort = listenPort
		groups = append(groups, *grp)
	}
	return groups, nil
}

const l4FamilyDual = "dual"

// coalesceDualL4Groups folds single-family ipv4/ipv6 L4 groups into an existing dual-stack
// group on the same (port, acceptProxy) so dual-stack client-l4 listeners never collide with
// separate client-l4-v4 / client-l4-v6 binds or tags on the same terminating Xray node.
func coalesceDualL4Groups(byKey map[clientGroupKey]*clientListenerGroup, keys *[]clientGroupKey) {
	kept := make([]clientGroupKey, 0, len(*keys))
	for _, k := range *keys {
		if k.isL4 && (k.family == TransitFamilyIPv4 || k.family == TransitFamilyIPv6) {
			dualKey := clientGroupKey{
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

func buildClientGroupKey(vn validatedNode, c validatedChain, nodesByID map[int64]validatedNode, wg0Ports map[int]netip.Addr) (clientGroupKey, error) {
	if c.terminatingIdx == 0 {
		return clientGroupKey{isL4: false, port: normalizeDirectClientPortKey(c.cfg.EntryPort)}, nil
	}
	upstreamVN := nodesByID[c.hops[c.terminatingIdx-1].NodeID]
	edgeFamily := c.hops[c.terminatingIdx].TransitFamily
	if IsPreferTransitFamily(edgeFamily) {
		edgeFamily = l4FamilyDual
	}
	targetPort := resolveXrayTargetPort(vn.cfg, c.cfg.EntryPort)
	if targetPort < 1 || targetPort > 65535 {
		return clientGroupKey{}, fmt.Errorf("xray: node %q has invalid target port %d", vn.cfg.Name, targetPort)
	}
	acceptProxy := upstreamVN.hints.haSendProxyV2
	if vn.hints.acceptProxyProtocol != nil {
		acceptProxy = *vn.hints.acceptProxyProtocol
	}
	if edgeFamily == TransitFamilyWG0 {
		addr, err := netip.ParseAddr(strings.TrimSpace(vn.cfg.WGIP))
		if err != nil || !addr.IsValid() {
			return clientGroupKey{}, fmt.Errorf("xray: node %q requires valid wg_ip for wg0 L4 listener", vn.cfg.Name)
		}
		wg0Ports[targetPort] = addr.Unmap()
	}
	return clientGroupKey{
		isL4:        true,
		port:        targetPort,
		family:      edgeFamily,
		acceptProxy: acceptProxy,
	}, nil
}

func sortClientGroupKeys(keys []clientGroupKey) {
	sort.Slice(keys, func(i, j int) bool {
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

func resolveGroupListenerSpecs(vn validatedNode, key clientGroupKey, wg0Ports map[int]netip.Addr) ([]inboundListenerSpec, int, error) {
	if !key.isL4 {
		return resolveDirectGroupSpecs(vn, key.port, wg0Ports)
	}
	return resolveL4GroupSpecs(vn, key, wg0Ports)
}

func resolveDirectGroupSpecs(vn validatedNode, portKey int, wg0Ports map[int]netip.Addr) ([]inboundListenerSpec, int, error) {
	specs, listenPort, err := resolveClientPortListeners(vn, portKey)
	if err != nil {
		return nil, 0, err
	}
	if vn.securityMode != SecurityModeNone {
		if wgAddr, hasWG0 := wg0Ports[listenPort]; hasWG0 && !isSNIMuxClientPort(vn.cfg, portKey) {
			specs, err = narrowDirectSpecsForWG0(vn, listenPort, portKey, wgAddr)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	if vn.securityMode == SecurityModeNone || !isSNIMuxClientPort(vn.cfg, portKey) {
		for i := range specs {
			specs[i].sockopt = mergeClientSockopt(specs[i].sockopt, vn.hints)
		}
	}
	return specs, listenPort, nil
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

func narrowDirectSpecsForWG0(vn validatedNode, port, portKey int, wgAddr netip.Addr) ([]inboundListenerSpec, error) {
	portKey = normalizeDirectClientPortKey(portKey)
	baseTag := fmt.Sprintf("client-p%d", portKey)
	if portKey == 0 {
		baseTag = "client"
	}
	var specs []inboundListenerSpec
	if vn.hasV4 {
		v4Listen := "0.0.0.0"
		if wgAddr.Is4() {
			v4Listen = strings.TrimSpace(vn.cfg.PublicIPv4)
			if v4Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv4 to coexist with IPv4 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		specs = append(specs, inboundListenerSpec{tag: baseTag + "-v4", listen: v4Listen, port: port})
	}
	if vn.hasV6 {
		v6Listen := "::"
		if wgAddr.Is6() {
			v6Listen = strings.TrimSpace(vn.cfg.PublicIPv6)
			if v6Listen == "" {
				return nil, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		specs = append(specs, inboundListenerSpec{tag: baseTag + "-v6", listen: v6Listen, port: port, sockopt: &SockoptSettings{V6Only: true}})
	}
	return specs, nil
}

func l4InboundTag(prefix string, port int) string {
	if port == DefaultPublicPort {
		return prefix
	}
	return fmt.Sprintf("%s-p%d", prefix, port)
}

func resolveL4GroupSpecs(vn validatedNode, key clientGroupKey, wg0Ports map[int]netip.Addr) ([]inboundListenerSpec, int, error) {
	port := key.port
	var spec inboundListenerSpec
	switch key.family {
	case TransitFamilyWG0:
		wgAddr := wg0Ports[port]
		var sock *SockoptSettings
		if wgAddr.Is6() || key.acceptProxy {
			sock = &SockoptSettings{V6Only: wgAddr.Is6(), AcceptProxyProtocol: key.acceptProxy}
		}
		spec = inboundListenerSpec{
			tag:     l4InboundTag("client-l4-wg", port),
			listen:  strings.TrimSpace(vn.cfg.WGIP),
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints),
		}
	case TransitFamilyIPv4:
		listen := "0.0.0.0"
		if wgAddr, ok := wg0Ports[port]; ok && wgAddr.Is4() {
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
			tag:     l4InboundTag("client-l4-v4", port),
			listen:  listen,
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints),
		}
	case TransitFamilyIPv6:
		listen := "::"
		if wgAddr, ok := wg0Ports[port]; ok && wgAddr.Is6() {
			listen = strings.TrimSpace(vn.cfg.PublicIPv6)
			if listen == "" {
				return nil, 0, fmt.Errorf("xray: node %q requires public_ipv6 to coexist with IPv6 wg0 on port %d", vn.cfg.Name, port)
			}
		}
		sock := &SockoptSettings{V6Only: true, AcceptProxyProtocol: key.acceptProxy}
		spec = inboundListenerSpec{
			tag:     l4InboundTag("client-l4-v6", port),
			listen:  listen,
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints),
		}
	case l4FamilyDual:
		return resolveDualL4GroupSpecs(vn, key, wg0Ports)
	default:
		return nil, 0, fmt.Errorf("xray: unsupported L4 listener family %q", key.family)
	}
	return []inboundListenerSpec{spec}, port, nil
}

func resolveDualL4GroupSpecs(vn validatedNode, key clientGroupKey, wg0Ports map[int]netip.Addr) ([]inboundListenerSpec, int, error) {
	port := key.port
	if wgAddr, hasWG0 := wg0Ports[port]; hasWG0 {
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
				tag:     l4InboundTag("client-l4-v4", port),
				listen:  v4Listen,
				port:    port,
				sockopt: mergeClientSockopt(v4Sock, vn.hints),
			},
			{
				tag:     l4InboundTag("client-l4-v6", port),
				listen:  v6Listen,
				port:    port,
				sockopt: mergeClientSockopt(v6Sock, vn.hints),
			},
		}, port, nil
	}
	var sock *SockoptSettings
	if key.acceptProxy {
		sock = &SockoptSettings{AcceptProxyProtocol: true}
	}
	return []inboundListenerSpec{
		{
			tag:     l4InboundTag("client-l4", port),
			listen:  "::",
			port:    port,
			sockopt: mergeClientSockopt(sock, vn.hints),
		},
	}, port, nil
}
