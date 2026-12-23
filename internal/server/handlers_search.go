package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/store"
)

const (
	defaultSearchLimit = 8
	maxSearchLimit     = 20
	maxSearchQueryLen  = 128
)

// SearchNodeDTO is a compact node search hit.
type SearchNodeDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	CoreType string `json:"core_type"`
	Enabled  bool   `json:"enabled"`
}

// SearchChainDTO is a compact routing chain search hit.
type SearchChainDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	EntryPort int    `json:"entry_port"`
	HopCount  int    `json:"hop_count"`
	Enabled   bool   `json:"enabled"`
}

// SearchGatewayDTO is a compact external gateway search hit.
type SearchGatewayDTO struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Endpoint string `json:"endpoint"`
}

// SearchUserDTO is a compact VPN user search hit.
type SearchUserDTO struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Status      string `json:"status"`
}

// SearchSubscriptionDTO is a compact subscription search hit.
type SearchSubscriptionDTO struct {
	ID       int64  `json:"id"`
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Status   string `json:"status"`
}

// SearchResponse is returned by GET /api/v1/search.
type SearchResponse struct {
	Query         string                  `json:"query"`
	Nodes         []SearchNodeDTO         `json:"nodes"`
	Chains        []SearchChainDTO        `json:"chains"`
	Gateways      []SearchGatewayDTO      `json:"gateways"`
	Users         []SearchUserDTO         `json:"users"`
	Subscriptions []SearchSubscriptionDTO `json:"subscriptions"`
}

func searchScopesForAuth(ac *auth.AuthContext) (store.SearchOptions, bool) {
	if ac == nil || !ac.IsPAT {
		return store.SearchOptions{
			Nodes:         true,
			Chains:        true,
			Gateways:      true,
			Users:         true,
			Subscriptions: true,
		}, true
	}
	opts := store.SearchOptions{
		Nodes:         ac.HasScope(auth.ScopeReadNodes),
		Chains:        ac.HasScope(auth.ScopeReadChains),
		Gateways:      ac.HasScope(auth.ScopeReadGateways),
		Users:         ac.HasScope(auth.ScopeReadUsers),
		Subscriptions: ac.HasScope(auth.ScopeReadSubscriptions),
	}
	hasAny := opts.Nodes || opts.Chains || opts.Gateways || opts.Users || opts.Subscriptions
	return opts, hasAny
}

func singleQueryParam(values url.Values, name string) (string, bool, error) {
	rawVals, ok := values[name]
	if !ok || len(rawVals) == 0 {
		return "", false, nil
	}
	if len(rawVals) > 1 {
		return "", false, fmt.Errorf("duplicate query parameter %q", name)
	}
	return rawVals[0], true, nil
}

func (s *Server) routeSearchEntities(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	opts, allowed := searchScopesForAuth(ac)
	if !allowed {
		writeError(w, http.StatusForbidden, "insufficient_scope", "API token lacks any read scope required for search")
		return
	}

	values := r.URL.Query()
	rawQ, hasQ, err := singleQueryParam(values, "q")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	var q string
	if hasQ {
		q = strings.TrimSpace(rawQ)
	}
	if utf8.RuneCountInString(q) > maxSearchQueryLen {
		writeError(w, http.StatusBadRequest, "bad_request", "search query exceeds 128 characters")
		return
	}

	rawLimit, hasLimit, err := singleQueryParam(values, "limit")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	limit := defaultSearchLimit
	if hasLimit && strings.TrimSpace(rawLimit) != "" {
		parsed, convErr := strconv.Atoi(strings.TrimSpace(rawLimit))
		if convErr != nil || parsed < 1 || parsed > maxSearchLimit {
			writeError(w, http.StatusBadRequest, "bad_request", "limit must be between 1 and 20")
			return
		}
		limit = parsed
	}

	opts.Query = q
	opts.Limit = limit
	res, err := s.store.Search(r.Context(), opts)
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "search query failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to search entities")
		return
	}
	writeJSON(w, http.StatusOK, toSearchResponse(q, res))
}

func toSearchResponse(query string, res *store.SearchResults) SearchResponse {
	out := SearchResponse{
		Query:         query,
		Nodes:         make([]SearchNodeDTO, 0, len(res.Nodes)),
		Chains:        make([]SearchChainDTO, 0, len(res.Chains)),
		Gateways:      make([]SearchGatewayDTO, 0, len(res.Gateways)),
		Users:         make([]SearchUserDTO, 0, len(res.Users)),
		Subscriptions: make([]SearchSubscriptionDTO, 0, len(res.Subscriptions)),
	}
	for _, n := range res.Nodes {
		endpoint := n.PublicIPv4
		if endpoint == "" {
			endpoint = n.PublicHost
		}
		if endpoint == "" {
			endpoint = n.AgentAddr
		}
		out.Nodes = append(out.Nodes, SearchNodeDTO{
			ID:       n.ID,
			Name:     n.Name,
			Endpoint: endpoint,
			CoreType: n.CoreType,
			Enabled:  n.Enabled,
		})
	}
	for _, c := range res.Chains {
		out.Chains = append(out.Chains, SearchChainDTO{
			ID:        c.ID,
			Name:      c.Name,
			Label:     c.Label,
			EntryPort: c.EntryPort,
			HopCount:  c.HopCount,
			Enabled:   c.Enabled,
		})
	}
	for _, gw := range res.Gateways {
		out.Gateways = append(out.Gateways, SearchGatewayDTO{
			ID:       gw.ID,
			Name:     gw.Name,
			Protocol: gw.Protocol,
			Endpoint: gw.LastProbeEgress,
		})
	}
	for _, u := range res.Users {
		out.Users = append(out.Users, SearchUserDTO{
			ID:          u.ID,
			Username:    u.Username,
			DisplayName: u.DisplayName,
			Status:      u.Status,
		})
	}
	for _, sub := range res.Subscriptions {
		out.Subscriptions = append(out.Subscriptions, SearchSubscriptionDTO{
			ID:       sub.ID,
			UserID:   sub.UserID,
			Username: sub.Username,
			Name:     sub.Name,
			Status:   sub.Status,
		})
	}
	return out
}
