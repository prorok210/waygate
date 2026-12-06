package agent

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/proto"
)

type sniMuxState struct {
	loopbackAddr string
	loopbackPS   *mirrorPortServer
	muxSrv       *sniMuxServer
}

type mirrorBindPlan struct {
	dedicatedPorts map[int]struct{}
	needMux        bool
	needHAProxy    bool
	haProxyPort    int
}

type preBoundMirrors struct {
	dedicated         map[int]net.Listener
	muxExtLn          net.Listener
	muxLoopbackLn     net.Listener
	haProxyLoopbackLn net.Listener
	haProxyPort       int
}

func (p *preBoundMirrors) closeAll() {
	if p == nil {
		return
	}
	closeRawListeners(p.dedicated)
	if p.muxExtLn != nil {
		_ = p.muxExtLn.Close()
	}
	if p.muxLoopbackLn != nil {
		_ = p.muxLoopbackLn.Close()
	}
	if p.haProxyLoopbackLn != nil {
		_ = p.haProxyLoopbackLn.Close()
	}
}

func (m *MirrorServer) planBindingsLocked(byPort map[int]map[string]*compiledMirror, reqHAProxyPort int) mirrorBindPlan {
	plan := mirrorBindPlan{
		dedicatedPorts: make(map[int]struct{}),
		haProxyPort:    m.resolveHAProxyMirrorPortLocked(reqHAProxyPort),
	}
	for port, portMap := range byPort {
		for _, cm := range portMap {
			switch cm.item.ListenMode {
			case proto.MirrorListenModeAgentSNIMux:
				plan.needMux = true
			case proto.MirrorListenModeHAProxySNI:
				plan.needHAProxy = true
			default:
				plan.dedicatedPorts[port] = struct{}{}
			}
		}
	}
	for _, entry := range m.acmeChallenges {
		mode := m.effectiveChallengeModeLocked(entry)
		switch mode {
		case proto.MirrorListenModeAgentSNIMux:
			plan.needMux = true
		case proto.MirrorListenModeHAProxySNI:
			plan.needHAProxy = true
		default:
			plan.dedicatedPorts[entry.port] = struct{}{}
		}
	}
	return plan
}

func (m *MirrorServer) effectiveChallengeModeLocked(entry acmeChallengeEntry) string {
	if entry.listenMode != "" {
		return entry.listenMode
	}
	if entry.port == 443 {
		if m.mux != nil || m.hasMirrorModeLocked(proto.MirrorListenModeAgentSNIMux) {
			return proto.MirrorListenModeAgentSNIMux
		}
		if m.haProxySrv != nil || m.hasMirrorModeLocked(proto.MirrorListenModeHAProxySNI) {
			return proto.MirrorListenModeHAProxySNI
		}
	}
	return proto.MirrorListenModeDedicatedPort
}

func (m *MirrorServer) hasMirrorModeLocked(mode string) bool {
	for _, cm := range m.orderedMirrors {
		if cm.item.ListenMode == mode {
			return true
		}
	}
	return false
}

func (m *MirrorServer) resolveHAProxyMirrorPortLocked(override int) int {
	if override > 0 {
		return override
	}
	if m.haProxyPort > 0 {
		return m.haProxyPort
	}
	if m.defaultHAProxyPort > 0 {
		return m.defaultHAProxyPort
	}
	return proto.DefaultHAProxyMirrorLoopbackPort
}

func (m *MirrorServer) dedicatedPortSetLocked() map[int]struct{} {
	ports := make(map[int]struct{}, len(m.listeners))
	for port := range m.listeners {
		ports[port] = struct{}{}
	}
	return ports
}

func (m *MirrorServer) bindMuxListeners(ctx context.Context) (extLn, loopLn net.Listener, err error) {
	loopLn, lerr := m.loopbackListenFn(ctx, "tcp", "127.0.0.1:0")
	if lerr != nil {
		return nil, nil, fmt.Errorf("%w: internal mux loopback: %s", ErrMirrorBind, SanitizeError(lerr))
	}
	extLn, eerr := m.listenFn(ctx, "tcp", m.bindAddress(443))
	if eerr != nil {
		_ = loopLn.Close()
		return nil, nil, fmt.Errorf("%w: port 443: %s", ErrMirrorBind, SanitizeError(eerr))
	}
	return extLn, loopLn, nil
}

func (m *MirrorServer) preBindPlan(ctx context.Context, plan mirrorBindPlan, existingDedicated map[int]struct{}, hasMux, hasHAProxy bool, curHAProxyPort int) (*preBoundMirrors, error) {
	out := &preBoundMirrors{
		dedicated:   make(map[int]net.Listener),
		haProxyPort: plan.haProxyPort,
	}
	for port := range plan.dedicatedPorts {
		if _, ok := existingDedicated[port]; ok {
			continue
		}
		ln, err := m.listenFn(ctx, "tcp", m.bindAddress(port))
		if err != nil {
			out.closeAll()
			return nil, fmt.Errorf("%w: port %d: %s", ErrMirrorBind, port, SanitizeError(err))
		}
		out.dedicated[port] = ln
	}

	if plan.needMux && !hasMux {
		extLn, loopLn, err := m.bindMuxListeners(ctx)
		if err != nil {
			out.closeAll()
			return nil, err
		}
		out.muxLoopbackLn = loopLn
		out.muxExtLn = extLn
	}

	if plan.needHAProxy && (!hasHAProxy || curHAProxyPort != plan.haProxyPort) {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(plan.haProxyPort))
		ln, err := m.loopbackListenFn(ctx, "tcp", addr)
		if err != nil {
			out.closeAll()
			return nil, fmt.Errorf("%w: haproxy loopback %s: %s", ErrMirrorBind, addr, SanitizeError(err))
		}
		out.haProxyLoopbackLn = ln
	}
	return out, nil
}

func (m *MirrorServer) startSNIMuxLocked(extLn, loopbackRawLn net.Listener) {
	m.muxErr = ""
	loopAddr := loopbackRawLn.Addr().String()
	proxyLn := newProxyV2Listener(loopbackRawLn)

	var state *sniMuxState
	loopbackPS := m.startHTTPOnListenerLocked(443, proxyLn, loopbackRawLn, func(err error) {
		m.mu.Lock()
		if m.mux == state && state != nil {
			m.muxErr = SanitizeError(err)
		}
		m.mu.Unlock()
	})
	muxSrv := newSNIMuxServer(extLn, nil, m.errorLog, func(err error) {
		m.mu.Lock()
		if m.mux == state && state != nil {
			m.muxErr = SanitizeError(err)
			m.mux = nil
		}
		m.mu.Unlock()
		m.errorLog.Printf("mirror sni_mux port 443 stopped: %s", SanitizeError(err))
	})
	state = &sniMuxState{
		loopbackAddr: loopAddr,
		loopbackPS:   loopbackPS,
		muxSrv:       muxSrv,
	}
	m.mux = state
	muxSrv.UpdateRoutes(m.buildSNIMuxRoutingTableLocked())
}

func (m *MirrorServer) startHAProxyLoopbackLocked(port int, rawLn net.Listener) {
	m.haProxyErr = ""
	m.haProxyPort = port
	proxyLn := newProxyV2Listener(rawLn)

	var ps *mirrorPortServer
	ps = m.startHTTPOnListenerLocked(443, proxyLn, rawLn, func(err error) {
		m.mu.Lock()
		if m.haProxySrv == ps {
			m.haProxySrv = nil
			m.haProxyErr = SanitizeError(err)
		}
		m.mu.Unlock()
	})
	m.haProxySrv = ps
}

func (m *MirrorServer) buildSNIMuxRoutingTableLocked() *sniMuxRoutingTable {
	if m.mux == nil {
		return &sniMuxRoutingTable{}
	}
	mirrorDomains := make(map[string]struct{})
	for _, cm := range m.orderedMirrors {
		if cm.item.ListenMode == proto.MirrorListenModeAgentSNIMux {
			mirrorDomains[cm.item.Domain] = struct{}{}
		}
	}
	challengeDomains := make(map[string]struct{})
	now := m.clock().UTC()
	for domain, entry := range m.acmeChallenges {
		if !now.Before(entry.expiresAt) || entry.port != 443 {
			continue
		}
		if m.effectiveChallengeModeLocked(entry) == proto.MirrorListenModeAgentSNIMux {
			challengeDomains[domain] = struct{}{}
		}
	}
	tbl := &sniMuxRoutingTable{
		mirrorDomains:    mirrorDomains,
		challengeDomains: challengeDomains,
		mirrorTargetAddr: m.mux.loopbackAddr,
	}
	if m.sniMuxTarget != nil && m.sniMuxTarget.Enabled {
		tbl.xrayEnabled = true
		tbl.xrayTargetAddr = strings.TrimSpace(m.sniMuxTarget.TargetAddr)
		tbl.xrayServerNames = make(map[string]struct{}, len(m.sniMuxTarget.ServerNames))
		for _, sni := range m.sniMuxTarget.ServerNames {
			norm := normalizeMirrorDomain(sni)
			if norm != "" {
				tbl.xrayServerNames[norm] = struct{}{}
			}
		}
	}
	return tbl
}

func (m *MirrorServer) refreshSNIMuxRoutesLocked() {
	if m.mux != nil && m.mux.muxSrv != nil {
		m.mux.muxSrv.UpdateRoutes(m.buildSNIMuxRoutingTableLocked())
	}
}

func stopModeRuntime(staleMux *sniMuxState, staleServers []*mirrorPortServer) {
	if staleMux != nil {
		if staleMux.muxSrv != nil {
			staleMux.muxSrv.Close()
		}
		if staleMux.loopbackPS != nil {
			staleServers = append(staleServers, staleMux.loopbackPS)
		}
	}
	shutdownPortServers(staleServers)
}

func normalizeMirrorItemsAndCheckMux(
	items []proto.MirrorSyncItem,
	sniMux *proto.SNIMuxXrayTarget,
) ([]*compiledMirror, map[int]map[string]*compiledMirror, error) {
	compiled, byPort, err := compileMirrorsStrict(items)
	if err != nil {
		return nil, nil, err
	}
	if err := checkSingleModeOn443(byPort[443]); err != nil {
		return nil, nil, err
	}
	hasMux, hasHAProxy := scanMirrorMuxModes(compiled)
	if hasMux && hasHAProxy {
		return nil, nil, fmt.Errorf("%w: cannot combine agent_sni_mux and haproxy_sni mirrors on the same node", ErrMirrorValidation)
	}
	if hasMux {
		if err := checkMuxSNICollisions(byPort[443], sniMux); err != nil {
			return nil, nil, err
		}
	}
	return compiled, byPort, nil
}

func checkSingleModeOn443(port443 map[string]*compiledMirror) error {
	mode443 := ""
	for _, cm := range port443 {
		if mode443 == "" {
			mode443 = cm.item.ListenMode
			continue
		}
		if mode443 != cm.item.ListenMode {
			return fmt.Errorf("%w: conflicting mirror listen modes on port 443 (%s vs %s)", ErrMirrorValidation, mode443, cm.item.ListenMode)
		}
	}
	return nil
}

func scanMirrorMuxModes(compiled []*compiledMirror) (hasMux, hasHAProxy bool) {
	for _, cm := range compiled {
		switch cm.item.ListenMode {
		case proto.MirrorListenModeAgentSNIMux:
			hasMux = true
		case proto.MirrorListenModeHAProxySNI:
			hasHAProxy = true
		}
	}
	return hasMux, hasHAProxy
}

func checkMuxSNICollisions(port443 map[string]*compiledMirror, sniMux *proto.SNIMuxXrayTarget) error {
	if sniMux == nil || !sniMux.Enabled {
		return nil
	}
	for _, sni := range sniMux.ServerNames {
		norm := normalizeMirrorDomain(sni)
		if cm, dup := port443[norm]; dup && cm.item.ListenMode == proto.MirrorListenModeAgentSNIMux {
			return fmt.Errorf("%w: mirror domain %s conflicts with Xray reality_sni", ErrMirrorValidation, norm)
		}
	}
	return nil
}
