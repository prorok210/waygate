package server

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/ratelimit"
)

type cryptoDiagnosticsProvider interface {
	KeyID() string
	StrictV2() bool
	KeyringSize() int
}

const encryptionHealthQueryTimeout = 3 * time.Second

func buildProxyCheckWarnings(
	fwdForPresent bool,
	fwdProto string,
	trustProxyClient bool,
	viaTrustedProxy bool,
	effectiveHTTPS bool,
	secureCookies string,
) []string {
	warnings := make([]string, 0)
	if (fwdForPresent || fwdProto != "") && (!trustProxyClient || !viaTrustedProxy) {
		warnings = append(warnings, "forwarded_headers_untrusted")
	}
	if trustProxyClient && viaTrustedProxy && !fwdForPresent && fwdProto == "" {
		warnings = append(warnings, "trust_proxy_without_forwarded_headers")
	}
	if !effectiveHTTPS {
		warnings = append(warnings, "insecure_transport")
	}
	if strings.EqualFold(secureCookies, auth.SecureCookiesNever) {
		warnings = append(warnings, "secure_cookies_never")
	}
	if strings.EqualFold(secureCookies, auth.SecureCookiesAlways) && !effectiveHTTPS {
		warnings = append(warnings, "secure_cookies_always_over_http")
	}
	return warnings
}

func formatIPOrUnknown(r *http.Request, trustProxy bool, trustedProxies []netip.Prefix, remoteOnly bool) string {
	addr := ratelimit.ParseRemoteIP(r.RemoteAddr)
	if !remoteOnly {
		addr = ratelimit.ExactClientAddr(r, trustProxy, trustedProxies...)
	}
	if addr.IsValid() {
		return addr.String()
	}
	return "unknown"
}

func (s *Server) routeSystemProxyCheck(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	viaTrustedProxy := ratelimit.IsTrustedProxyRemote(r.RemoteAddr, s.trustedProxies)
	fwdProto := ratelimit.RightmostForwardedProto(r)
	fwdForPresent := len(r.Header.Values("X-Forwarded-For")) > 0 || len(r.Header.Values("X-Real-IP")) > 0
	effectiveHTTPS := auth.IsSecureRequest(r, s.trustProxyClient, s.trustedProxies...)
	secureCookieResolved := auth.ResolveSecureCookie(r, s.cookieOptions())
	warnings := buildProxyCheckWarnings(fwdForPresent, fwdProto, s.trustProxyClient, viaTrustedProxy, effectiveHTTPS, s.secureCookies)

	status := "ok"
	if len(warnings) > 0 {
		status = "warning"
	}

	trustedCount := len(s.trustedProxies)
	if s.trustedProxies == nil {
		trustedCount = len(auth.DefaultTrustedProxyPrefixes())
	}

	writeJSON(w, http.StatusOK, ProxyTLSSelfCheckResponse{
		Status:               status,
		DetectedClientIP:     formatIPOrUnknown(r, s.trustProxyClient, s.trustedProxies, false),
		RemoteAddr:           formatIPOrUnknown(r, s.trustProxyClient, s.trustedProxies, true),
		TrustProxyClient:     s.trustProxyClient,
		ViaTrustedProxy:      viaTrustedProxy,
		TrustedProxiesCount:  trustedCount,
		DirectTLS:            r.TLS != nil,
		ForwardedProto:       fwdProto,
		ForwardedForPresent:  fwdForPresent,
		EffectiveHTTPS:       effectiveHTTPS,
		SecureCookiesPolicy:  s.secureCookies,
		SecureCookieResolved: secureCookieResolved,
		Warnings:             warnings,
	})
}

func (s *Server) routeSystemEncryptionHealth(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}

	resp := EncryptionHealthResponse{
		Status:           "ok",
		Configured:       s.cipher != nil,
		LegacyV1ByColumn: map[string]int{},
		Warnings:         make([]string, 0),
	}
	if prov, ok := s.cipher.(cryptoDiagnosticsProvider); ok && s.cipher != nil {
		resp.ActiveKeyID = prov.KeyID()
		resp.StrictV2 = prov.StrictV2()
		resp.KeyringKeyCount = prov.KeyringSize()
	}

	if !resp.Configured {
		resp.Warnings = append(resp.Warnings, "cipher_unavailable")
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), encryptionHealthQueryTimeout)
		defer cancel()
		legacyTotal, byCol, err := s.store.CountLegacyV1EncryptedRows(ctx)
		if err != nil {
			writeStoreError(w, err, "", "failed to inspect encryption health")
			return
		}
		resp.LegacyV1Rows = legacyTotal
		if byCol != nil {
			resp.LegacyV1ByColumn = byCol
		}
		if legacyTotal > 0 {
			resp.Warnings = append(resp.Warnings, "legacy_v1_present")
		}
		if !resp.StrictV2 {
			resp.Warnings = append(resp.Warnings, "strict_v2_disabled")
		}
		if resp.KeyringKeyCount > 1 {
			resp.Warnings = append(resp.Warnings, "multiple_keyring_keys")
		}
	}

	if len(resp.Warnings) > 0 {
		resp.Status = "warning"
	}
	writeJSON(w, http.StatusOK, resp)
}
