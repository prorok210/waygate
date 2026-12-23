package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/prorok210/waygate/internal/auth"
)

const rolePublic = ""

type routePolicy map[string]string

type authContextKey struct{}

func (s *Server) handleRoute(m *http.ServeMux, pattern string, policy routePolicy, handler http.HandlerFunc) {
	if s.routePolicies == nil {
		s.routePolicies = make(map[string]routePolicy)
	}
	copied := make(routePolicy, len(policy))
	allowedMethods := make([]string, 0, len(policy))
	isPublic := len(policy) > 0
	for method, role := range policy {
		copied[method] = role
		allowedMethods = append(allowedMethods, method)
		if role != rolePublic {
			isPublic = false
		}
	}
	slices.Sort(allowedMethods)
	s.routePolicies[pattern] = copied

	m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		minRole, listed := copied[r.Method]
		if !listed {
			s.handleUnlistedMethod(w, r, pattern, isPublic, allowedMethods)
			return
		}
		if minRole == rolePublic {
			handler(w, r)
			return
		}
		ac, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		if !s.enforcePATPolicy(w, r, ac, pattern) {
			return
		}
		if !s.requireRole(w, ac, minRole) {
			return
		}
		ctx := context.WithValue(r.Context(), authContextKey{}, ac)
		handler(w, r.WithContext(ctx))
	})
}

func (s *Server) handleUnlistedMethod(w http.ResponseWriter, r *http.Request, pattern string, isPublic bool, allowedMethods []string) {
	if !isPublic {
		ac, ok := s.requireAuth(w, r)
		if !ok {
			return
		}
		if ac.IsPAT && isStrictlyDeniedPATRoute(pattern) {
			s.auditPATDenied(r, ac, pattern, "privileged_route_denied", "")
			writeError(w, http.StatusForbidden, "forbidden", "API tokens cannot access privileged authentication, settings, or raw config routes")
			return
		}
	}
	writeMethodNotAllowed(w, allowedMethods...)
}

// requireRole enforces that ac.Admin.Role meets or exceeds minRole fail-closed.
func (s *Server) requireRole(w http.ResponseWriter, ac *auth.AuthContext, minRole string) bool {
	if ac != nil && auth.RoleAtLeast(ac.Admin.Role, minRole) {
		return true
	}
	writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions for this operation")
	return false
}

// maskSubscriptionDTOForViewer removes bearer tokens, live URLs, and client UUIDs
// so read-only viewers can inspect subscription metadata and traffic without
// exfiltrating live VPN credentials.
func maskSubscriptionDTOForViewer(dto SubscriptionDTO) SubscriptionDTO {
	dto.SubToken = ""
	dto.SubURL = ""
	dto.MirrorURLs = []string{}
	dto.VLESSUUID = ""
	if len(dto.Chains) > 0 {
		masked := make([]SubscriptionChainDTO, len(dto.Chains))
		copy(masked, dto.Chains)
		for i := range masked {
			masked[i].ClientUUID = ""
		}
		dto.Chains = masked
	}
	return dto
}
