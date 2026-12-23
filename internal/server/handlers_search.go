package server

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server/gen"
	"github.com/prorok210/waygate/internal/store"
)

const (
	defaultSearchLimit = 8
	maxSearchLimit     = 20
	maxSearchQueryLen  = 128
)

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

func (s *Server) searchEntitiesStrict(ctx context.Context, ac *auth.AuthContext, params gen.SearchEntitiesParams) (gen.SearchEntitiesResponseObject, error) {
	opts, allowed := searchScopesForAuth(ac)
	if !allowed {
		return gen.SearchEntities403JSONResponse{
			ForbiddenJSONResponse: forbiddenErr("insufficient_scope", "API token lacks any read scope required for search"),
		}, nil
	}

	var q string
	if params.Q != nil {
		q = strings.TrimSpace(*params.Q)
	}
	if utf8.RuneCountInString(q) > maxSearchQueryLen {
		return gen.SearchEntities400JSONResponse{
			BadRequestJSONResponse: badReqErr("search query exceeds 128 characters"),
		}, nil
	}
	limit := defaultSearchLimit
	if params.Limit != nil {
		if *params.Limit < 1 || *params.Limit > maxSearchLimit {
			return gen.SearchEntities400JSONResponse{
				BadRequestJSONResponse: badReqErr("limit must be between 1 and 20"),
			}, nil
		}
		limit = *params.Limit
	}

	opts.Query = q
	opts.Limit = limit
	res, err := s.store.Search(ctx, opts)
	if err != nil {
		return nil, err
	}
	return gen.SearchEntities200JSONResponse(toSearchResponse(q, res)), nil
}

func toSearchResponse(query string, res *store.SearchResults) gen.SearchResponse {
	out := gen.SearchResponse{
		Query:         query,
		Nodes:         make([]gen.SearchNodeDTO, 0, len(res.Nodes)),
		Chains:        make([]gen.SearchChainDTO, 0, len(res.Chains)),
		Gateways:      make([]gen.SearchGatewayDTO, 0, len(res.Gateways)),
		Users:         make([]gen.SearchUserDTO, 0, len(res.Users)),
		Subscriptions: make([]gen.SearchSubscriptionDTO, 0, len(res.Subscriptions)),
	}
	for _, n := range res.Nodes {
		endpoint := n.PublicIPv4
		if endpoint == "" {
			endpoint = n.PublicHost
		}
		if endpoint == "" {
			endpoint = n.AgentAddr
		}
		out.Nodes = append(out.Nodes, gen.SearchNodeDTO{
			Id:       n.ID,
			Name:     n.Name,
			Endpoint: endpoint,
			CoreType: n.CoreType,
			Enabled:  n.Enabled,
		})
	}
	for _, c := range res.Chains {
		out.Chains = append(out.Chains, gen.SearchChainDTO{
			Id:        c.ID,
			Name:      c.Name,
			Label:     c.Label,
			EntryPort: c.EntryPort,
			HopCount:  c.HopCount,
			Enabled:   c.Enabled,
		})
	}
	for _, gw := range res.Gateways {
		out.Gateways = append(out.Gateways, gen.SearchGatewayDTO{
			Id:       gw.ID,
			Name:     gw.Name,
			Protocol: gw.Protocol,
			Endpoint: gw.LastProbeEgress,
		})
	}
	for _, u := range res.Users {
		out.Users = append(out.Users, gen.SearchUserDTO{
			Id:          u.ID,
			Username:    u.Username,
			DisplayName: u.DisplayName,
			Status:      u.Status,
		})
	}
	for _, sub := range res.Subscriptions {
		out.Subscriptions = append(out.Subscriptions, gen.SearchSubscriptionDTO{
			Id:       sub.ID,
			UserId:   sub.UserID,
			Username: sub.Username,
			Name:     sub.Name,
			Status:   sub.Status,
		})
	}
	return out
}
