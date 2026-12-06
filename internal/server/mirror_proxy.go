package server

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
)

// NewMirrorSubProxyHandler returns an isolated HTTP handler bound strictly to nodeID for
// reverse-tunnel subscription proxy streams initiated by waygate-agent.
// It exposes zero Admin API routes, permits only GET/HEAD on /healthz and /<sub_prefix>/*,
// verifies host/origin ownership against enabled mirrors belonging to nodeID, and forwards
// to an isolated subHandler over a loopback trusted-proxy hop.
func NewMirrorSubProxyHandler(
	nodeID int64,
	st *store.Store,
	subHandler http.Handler,
	dynCfgFn func() sub.DynamicHandlerConfig,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if nodeID <= 0 || st == nil || subHandler == nil {
			http.Error(w, "mirror sub proxy unavailable", http.StatusServiceUnavailable)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		subPrefix := "sub"
		if dynCfgFn != nil {
			if p := strings.Trim(strings.TrimSpace(dynCfgFn().Prefix), "/"); p != "" {
				subPrefix = p
			}
		}
		if !isAllowedMirrorProxyPath(r.URL.Path, subPrefix) {
			http.NotFound(w, r)
			return
		}

		reqHost, reqPort, ok := parseMirrorProxyHostAndOrigin(r)
		if !ok {
			http.Error(w, "invalid mirror host or origin", http.StatusForbidden)
			return
		}

		matched, err := findAuthorizedNodeMirror(r, st, nodeID, reqHost, reqPort)
		if err != nil {
			http.Error(w, "mirror ownership lookup failed", http.StatusServiceUnavailable)
			return
		}
		if matched == nil {
			http.Error(w, "mirror is disabled or not owned by this node", http.StatusForbidden)
			return
		}

		fwdReq := cloneMirrorSubRequest(r, matched.Domain, matched.ListenPort)
		subHandler.ServeHTTP(w, fwdReq)
	})
}

func isAllowedMirrorProxyPath(reqPath, subPrefix string) bool {
	if reqPath == "" || strings.Contains(reqPath, "..") || strings.ContainsRune(reqPath, '\\') {
		return false
	}
	if reqPath == "/healthz" {
		return true
	}
	base := "/" + subPrefix
	return reqPath == base || strings.HasPrefix(reqPath, base+"/")
}

func parseMirrorProxyHostAndOrigin(r *http.Request) (host string, port int, ok bool) {
	rawHost := strings.TrimSpace(r.Host)
	if rawHost == "" {
		return "", 0, false
	}
	host = rawHost
	if h, p, err := net.SplitHostPort(rawHost); err == nil {
		host = h
		parsed, perr := strconv.Atoi(p)
		if perr != nil || parsed < 1 || parsed > 65535 {
			return "", 0, false
		}
		port = parsed
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return "", 0, false
	}

	if originRaw := strings.TrimSpace(r.Header.Get("X-Waygate-Mirror-Origin")); originRaw != "" {
		originPort, originOK := matchMirrorOriginHeader(originRaw, host, port)
		if !originOK {
			return "", 0, false
		}
		if port == 0 {
			port = originPort
		}
	}
	return host, port, true
}

func matchMirrorOriginHeader(originRaw, host string, curPort int) (int, bool) {
	u, err := url.Parse(originRaw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return 0, false
	}
	originHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(u.Hostname())), ".")
	if originHost == "" || originHost != host {
		return 0, false
	}
	originPortStr := u.Port()
	if originPortStr == "" {
		return 0, true
	}
	originPort, perr := strconv.Atoi(originPortStr)
	if perr != nil || originPort < 1 || originPort > 65535 {
		return 0, false
	}
	if curPort != 0 && curPort != 443 && curPort != originPort {
		return 0, false
	}
	return originPort, true
}

func findAuthorizedNodeMirror(
	r *http.Request,
	st *store.Store,
	nodeID int64,
	domain string,
	port int,
) (*store.SubscriptionMirror, error) {
	mirrors, err := st.ListMirrors(r.Context(), store.MirrorFilter{NodeID: &nodeID})
	if err != nil {
		return nil, err
	}
	for i := range mirrors {
		m := &mirrors[i]
		if !m.NodeEnabled || !m.Enabled {
			continue
		}
		if !strings.EqualFold(m.Domain, domain) {
			continue
		}
		if port == 0 || port == 443 || m.ListenPort == port {
			return m, nil
		}
	}
	return nil, nil
}

func cloneMirrorSubRequest(r *http.Request, domain string, listenPort int) *http.Request {
	fwd := r.Clone(r.Context())
	fwd.RemoteAddr = "127.0.0.1:0"

	canonHost := domain
	if listenPort != 443 && listenPort > 0 {
		canonHost = net.JoinHostPort(domain, strconv.Itoa(listenPort))
	}
	fwd.Host = canonHost

	fwd.Header.Del("Forwarded")
	fwd.Header.Del("X-Real-IP")
	fwd.Header.Del("X-Waygate-Mirror-Origin")
	fwd.Header.Set("X-Forwarded-Proto", "https")
	fwd.Header.Set("X-Forwarded-Host", canonHost)

	if clientIP := parseValidForwardedClientIP(r.Header.Get("X-Forwarded-For")); clientIP != "" {
		fwd.Header.Set("X-Forwarded-For", clientIP)
	} else {
		fwd.Header.Del("X-Forwarded-For")
	}
	return fwd
}

func parseValidForwardedClientIP(rawXFF string) string {
	for part := range strings.SplitSeq(rawXFF, ",") {
		trimmed := strings.TrimSpace(part)
		if ip := net.ParseIP(trimmed); ip != nil {
			return ip.String()
		}
	}
	return ""
}
