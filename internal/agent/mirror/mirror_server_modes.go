package mirror

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/agent/safeio"
	"github.com/prorok210/waygate/internal/proto"
)

type mirrorBindPlan struct {
	dedicatedPorts map[int]struct{}
	needHAProxy    bool
	haProxyPort    int
}

type preBoundMirrors struct {
	dedicated         map[int]net.Listener
	haProxyLoopbackLn net.Listener
	haProxyPort       int
}

func (p *preBoundMirrors) closeAll() {
	if p == nil {
		return
	}
	closeRawListeners(p.dedicated)
	if p.haProxyLoopbackLn != nil {
		_ = p.haProxyLoopbackLn.Close()
	}
}

func (m *Server) planBindingsLocked(byPort map[int]map[string]*compiledMirror, reqHAProxyPort int) mirrorBindPlan {
	plan := mirrorBindPlan{
		dedicatedPorts: make(map[int]struct{}),
		haProxyPort:    m.resolveHAProxyMirrorPortLocked(reqHAProxyPort),
	}
	for port, portMap := range byPort {
		for _, cm := range portMap {
			if cm.item.ListenMode == proto.MirrorListenModeHAProxySNI {
				plan.needHAProxy = true
			} else {
				plan.dedicatedPorts[port] = struct{}{}
			}
		}
	}
	for _, entry := range m.acmeChallenges {
		mode := m.effectiveChallengeModeLocked(entry)
		if mode == proto.MirrorListenModeHAProxySNI {
			plan.needHAProxy = true
		} else {
			plan.dedicatedPorts[entry.port] = struct{}{}
		}
	}
	return plan
}

func (m *Server) effectiveChallengeModeLocked(entry acmeChallengeEntry) string {
	if entry.listenMode != "" {
		return entry.listenMode
	}
	if entry.port == 443 && (m.haProxySrv != nil || m.hasMirrorModeLocked(proto.MirrorListenModeHAProxySNI)) {
		return proto.MirrorListenModeHAProxySNI
	}
	return proto.MirrorListenModeDedicatedPort
}

func (m *Server) hasMirrorModeLocked(mode string) bool {
	for _, cm := range m.orderedMirrors {
		if cm.item.ListenMode == mode {
			return true
		}
	}
	return false
}

func (m *Server) resolveHAProxyMirrorPortLocked(override int) int {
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

func (m *Server) dedicatedPortSetLocked() map[int]struct{} {
	ports := make(map[int]struct{}, len(m.listeners))
	for port := range m.listeners {
		ports[port] = struct{}{}
	}
	return ports
}

func (m *Server) preBindPlan(ctx context.Context, plan mirrorBindPlan, existingDedicated map[int]struct{}, hasHAProxy bool, curHAProxyPort int) (*preBoundMirrors, error) {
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
			return nil, formatMirrorBindError(port, fmt.Sprintf("port %d", port), err)
		}
		out.dedicated[port] = ln
	}

	if plan.needHAProxy && (!hasHAProxy || curHAProxyPort != plan.haProxyPort) {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(plan.haProxyPort))
		ln, err := m.loopbackListenFn(ctx, "tcp", addr)
		if err != nil {
			out.closeAll()
			return nil, formatMirrorBindError(plan.haProxyPort, "haproxy loopback "+addr, err)
		}
		out.haProxyLoopbackLn = ln
	}
	return out, nil
}

func formatMirrorBindError(port int, target string, err error) error {
	msg := safeio.SanitizeError(err)
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "address already in use"):
		return fmt.Errorf("%w: %s: %s (port is already bound by another service or proxy core)", ErrMirrorBind, target, msg)
	case strings.Contains(lower, "permission denied") && port > 0 && port < 1024:
		return fmt.Errorf("%w: %s: %s (grant CAP_NET_BIND_SERVICE or choose a port >= 1024 / haproxy_sni)", ErrMirrorBind, target, msg)
	default:
		return fmt.Errorf("%w: %s: %s", ErrMirrorBind, target, msg)
	}
}

func (m *Server) startHAProxyLoopbackLocked(port int, rawLn net.Listener) {
	m.haProxyErr = ""
	m.haProxyPort = port
	proxyLn := newProxyV2Listener(rawLn)

	var ps *mirrorPortServer
	ps = m.startHTTPOnListenerLocked(443, proxyLn, rawLn, func(err error) {
		m.mu.Lock()
		if m.haProxySrv == ps {
			m.haProxySrv = nil
			m.haProxyErr = safeio.SanitizeError(err)
		}
		m.mu.Unlock()
	})
	m.haProxySrv = ps
}

func normalizeMirrorItems(items []proto.MirrorSyncItem) ([]*compiledMirror, map[int]map[string]*compiledMirror, error) {
	compiled, byPort, err := compileMirrorsStrict(items)
	if err != nil {
		return nil, nil, err
	}
	if err := checkSingleModeOn443(byPort[443]); err != nil {
		return nil, nil, err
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
