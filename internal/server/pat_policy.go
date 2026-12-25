package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
)

// patRouteScopes defines the explicit least-privilege allow-list mapping (pattern, method)
// to the single required scoped API token permission.
// Any route NOT listed here (including /auth/*, /admins*, /api-tokens*, /settings*,
// raw/template node config writes/resets/reveals, and PKI revocation) is STRICTLY DENIED
// (403 + audit event) for PATs by default.
var patRouteScopes = map[string]map[string]string{
	"/api/v1/cluster/pending": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/cluster/apply": {
		http.MethodPost: auth.ScopeClusterApply,
	},
	"/api/v1/cores": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes": {
		http.MethodGet:  auth.ScopeReadNodes,
		http.MethodPost: auth.ScopeWriteNodes,
	},
	"/api/v1/nodes/{id}": {
		http.MethodPatch:  auth.ScopeWriteNodes,
		http.MethodDelete: auth.ScopeWriteNodes,
	},
	"/api/v1/nodes/{id}/detail": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes/{id}/hostinfo": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes/{id}/tls-certs": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes/{id}/core/install/status": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes/{id}/core/releases": {
		http.MethodGet: auth.ScopeReadNodes,
	},
	"/api/v1/nodes/{id}/sync": {
		http.MethodPost: auth.ScopeWriteNodes,
	},
	"/api/v1/nodes/{id}/restart": {
		http.MethodPost: auth.ScopeWriteNodes,
	},
	"/api/v1/nodes/{id}/dns/sync": {
		http.MethodPost: auth.ScopeWriteNodes,
	},
	"/api/v1/nodes/{id}/routing-profiles": {
		http.MethodGet: auth.ScopeReadNodes,
		http.MethodPut: auth.ScopeWriteNodes,
	},
	"/api/v1/routing-profiles": {
		http.MethodGet:  auth.ScopeReadChains,
		http.MethodPost: auth.ScopeWriteChains,
	},
	"/api/v1/routing-profiles/{id}": {
		http.MethodGet:    auth.ScopeReadChains,
		http.MethodPatch:  auth.ScopeWriteChains,
		http.MethodDelete: auth.ScopeWriteChains,
	},
	"/api/v1/chains": {
		http.MethodGet:  auth.ScopeReadChains,
		http.MethodPost: auth.ScopeWriteChains,
	},
	"/api/v1/chains/{id}": {
		http.MethodGet:    auth.ScopeReadChains,
		http.MethodPatch:  auth.ScopeWriteChains,
		http.MethodDelete: auth.ScopeWriteChains,
	},
	"/api/v1/chains/{id}/probe": {
		http.MethodPost: auth.ScopeReadChains,
	},
	"/api/v1/chains/validate": {
		http.MethodPost: auth.ScopeReadChains,
	},
	"/api/v1/gateways": {
		http.MethodGet: auth.ScopeReadGateways,
	},
	"/api/v1/gateways/{id}": {
		http.MethodGet: auth.ScopeReadGateways,
	},
	"/api/v1/users": {
		http.MethodGet:  auth.ScopeReadUsers,
		http.MethodPost: auth.ScopeWriteUsers,
	},
	"/api/v1/users/{id}": {
		http.MethodGet:    auth.ScopeReadUsers,
		http.MethodPatch:  auth.ScopeWriteUsers,
		http.MethodDelete: auth.ScopeWriteUsers,
	},
	"/api/v1/users/{id}/ip-history": {
		http.MethodGet: auth.ScopeReadUsers,
	},
	"/api/v1/subscriptions": {
		http.MethodGet:  auth.ScopeReadSubscriptions,
		http.MethodPost: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/subscriptions/{id}": {
		http.MethodGet:    auth.ScopeReadSubscriptions,
		http.MethodPatch:  auth.ScopeWriteSubscriptions,
		http.MethodDelete: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/subscriptions/{id}/rotate-token": {
		http.MethodPost: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/subscriptions/{id}/subscription": {
		http.MethodGet: auth.ScopeReadSubscriptions,
	},
	"/api/v1/subscriptions/bulk": {
		http.MethodPost: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/subscriptions/{id}/devices": {
		http.MethodGet: auth.ScopeReadSubscriptions,
	},
	"/api/v1/subscriptions/{id}/ip-history": {
		http.MethodGet: auth.ScopeReadSubscriptions,
	},
	"/api/v1/subscriptions/{id}/devices/{deviceId}": {
		http.MethodDelete: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/access-groups": {
		http.MethodGet:  auth.ScopeReadSubscriptions,
		http.MethodPost: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/access-groups/{id}": {
		http.MethodGet:    auth.ScopeReadSubscriptions,
		http.MethodPatch:  auth.ScopeWriteSubscriptions,
		http.MethodDelete: auth.ScopeWriteSubscriptions,
	},
	"/api/v1/mirrors": {
		http.MethodGet: auth.ScopeReadMirrors,
	},
	"/api/v1/mirrors/{id}": {
		http.MethodGet: auth.ScopeReadMirrors,
	},
	"/api/v1/metrics/summary": {
		http.MethodGet: auth.ScopeReadMetrics,
	},
	"/api/v1/metrics/timeseries": {
		http.MethodGet: auth.ScopeReadMetrics,
	},
	"/api/v1/ip/checks": {
		http.MethodGet: auth.ScopeReadMetrics,
	},
	"/api/v1/alerts/rules": {
		http.MethodGet: auth.ScopeReadAlerts,
	},
	"/api/v1/alerts/events": {
		http.MethodGet: auth.ScopeReadAlerts,
	},
	"/api/v1/alerts/mutes": {
		http.MethodGet: auth.ScopeReadAlerts,
	},
	"/api/v1/audit": {
		http.MethodGet: auth.ScopeReadAudit,
	},
}

func isStrictlyDeniedPATRoute(pattern string) bool {
	return strings.HasPrefix(pattern, "/api/v1/auth/") ||
		strings.HasPrefix(pattern, "/api/v1/admins") ||
		strings.HasPrefix(pattern, "/api/v1/api-tokens") ||
		strings.HasPrefix(pattern, "/api/v1/settings") ||
		strings.HasPrefix(pattern, "/api/v1/webhooks") ||
		strings.HasPrefix(pattern, "/api/v1/nodes/{id}/config") ||
		pattern == "/api/v1/nodes/{id}/pki/revoke"
}

func (s *Server) enforcePATPolicy(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, pattern string) bool {
	if ac == nil || !ac.IsPAT {
		return true
	}
	if isStrictlyDeniedPATRoute(pattern) {
		s.auditPATDenied(r, ac, pattern, "privileged_route_denied", "")
		writeError(w, http.StatusForbidden, "forbidden", "API tokens cannot access privileged authentication, settings, or raw config routes")
		return false
	}
	if pattern == "/api/v1/search" && r.Method == http.MethodGet {
		if _, hasAny := searchScopesForAuth(ac); !hasAny {
			s.auditPATDenied(r, ac, pattern, "missing_scope", "read_*")
			writeError(w, http.StatusForbidden, "insufficient_scope", "API token lacks any read scope required for search")
			return false
		}
		return true
	}
	methods, ok := patRouteScopes[pattern]
	if !ok {
		s.auditPATDenied(r, ac, pattern, "route_not_allowed_for_pat", "")
		writeError(w, http.StatusForbidden, "forbidden", "API tokens are not permitted on this endpoint")
		return false
	}
	requiredScope, ok := methods[r.Method]
	if !ok || requiredScope == "" {
		s.auditPATDenied(r, ac, pattern, "method_not_allowed_for_pat", "")
		writeError(w, http.StatusForbidden, "forbidden", "API tokens are not permitted for this method")
		return false
	}
	if !ac.HasScope(requiredScope) {
		s.auditPATDenied(r, ac, pattern, "missing_scope", requiredScope)
		writeError(w, http.StatusForbidden, "insufficient_scope", "API token lacks required scope: "+requiredScope)
		return false
	}
	return true
}

func (s *Server) enforcePATNodeConfigMode(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, configMode string) bool {
	if ac == nil || !ac.IsPAT {
		return true
	}
	cm := strings.ToLower(strings.TrimSpace(configMode))
	if cm == "raw" || cm == "template" {
		s.auditPATDenied(r, ac, r.URL.Path, "raw_or_template_config_denied", "")
		writeError(w, http.StatusForbidden, "forbidden", "API tokens cannot modify raw or template configured nodes")
		return false
	}
	return true
}

func (s *Server) auditPATDenied(r *http.Request, ac *auth.AuthContext, pattern, reason, requiredScope string) {
	if s == nil || s.auth == nil || ac == nil {
		return
	}
	meta := map[string]any{
		"token_id":     ac.APITokenID,
		"token_prefix": ac.APITokenPrefix,
		"admin_id":     ac.Admin.ID,
		"method":       r.Method,
		"route":        pattern,
		"reason":       reason,
		"client_ip":    s.clientIP(r),
	}
	if requiredScope != "" {
		meta["required_scope"] = requiredScope
	}
	_ = s.auth.Audit().Record(r.Context(), "pat:"+ac.APITokenPrefix, "auth.api_token.denied", "api_token", strconv.FormatInt(ac.APITokenID, 10), meta)
}
