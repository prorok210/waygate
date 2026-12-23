package store

import (
	"context"
	"fmt"
	"strings"
)

// SearchOptions specifies which entity categories and maximum rows per category to search.
type SearchOptions struct {
	Query         string
	Limit         int
	Nodes         bool
	Chains        bool
	Gateways      bool
	Users         bool
	Subscriptions bool
}

// Search performs bounded, escaped ILIKE queries across enabled entity categories.
// Callers enforce RBAC/PAT scopes by toggling the category booleans in opts.
func (s *Store) Search(ctx context.Context, opts SearchOptions) (*SearchResults, error) {
	out := &SearchResults{
		Nodes:         []SearchNodeItem{},
		Chains:        []SearchChainItem{},
		Gateways:      []SearchGatewayItem{},
		Users:         []SearchUserItem{},
		Subscriptions: []SearchSubscriptionItem{},
	}
	q := strings.TrimSpace(opts.Query)
	if q == "" {
		return out, nil
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 8
	}
	if limit > 20 {
		limit = 20
	}
	pattern := escapeILIKEPattern(q)

	var err error
	if opts.Nodes {
		if out.Nodes, err = s.searchNodes(ctx, pattern, limit); err != nil {
			return nil, err
		}
	}
	if opts.Chains {
		if out.Chains, err = s.searchChains(ctx, pattern, limit); err != nil {
			return nil, err
		}
	}
	if opts.Gateways {
		if out.Gateways, err = s.searchGateways(ctx, pattern, limit); err != nil {
			return nil, err
		}
	}
	if opts.Users {
		if out.Users, err = s.searchUsers(ctx, pattern, limit); err != nil {
			return nil, err
		}
	}
	if opts.Subscriptions {
		if out.Subscriptions, err = s.searchSubscriptions(ctx, pattern, limit, opts.Users); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) searchNodes(ctx context.Context, pattern string, limit int) ([]SearchNodeItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, public_ipv4, public_domain, agent_addr, core_type, enabled
		FROM nodes
		WHERE name ILIKE $1 ESCAPE '\'
		   OR public_ipv4 ILIKE $1 ESCAPE '\'
		   OR public_domain ILIKE $1 ESCAPE '\'
		   OR agent_addr ILIKE $1 ESCAPE '\'
		   OR core_type ILIKE $1 ESCAPE '\'
		ORDER BY name ASC, id ASC
		LIMIT $2`, pattern, limit)
	if err != nil {
		return nil, mapDBError("store: search nodes", err)
	}
	defer rows.Close()

	out := make([]SearchNodeItem, 0)
	for rows.Next() {
		var it SearchNodeItem
		if err := rows.Scan(&it.ID, &it.Name, &it.PublicIPv4, &it.PublicHost, &it.AgentAddr, &it.CoreType, &it.Enabled); err != nil {
			return nil, fmt.Errorf("store: scan search node: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search nodes: %w", err)
	}
	return out, nil
}

func (s *Store) searchChains(ctx context.Context, pattern string, limit int) ([]SearchChainItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.name, c.label, c.entry_port,
		       (SELECT COUNT(*)::int FROM chain_hops h WHERE h.chain_id = c.id),
		       c.enabled
		FROM chains c
		WHERE c.name ILIKE $1 ESCAPE '\'
		   OR c.label ILIKE $1 ESCAPE '\'
		ORDER BY c.name ASC, c.id ASC
		LIMIT $2`, pattern, limit)
	if err != nil {
		return nil, mapDBError("store: search chains", err)
	}
	defer rows.Close()

	out := make([]SearchChainItem, 0)
	for rows.Next() {
		var it SearchChainItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Label, &it.EntryPort, &it.HopCount, &it.Enabled); err != nil {
			return nil, fmt.Errorf("store: scan search chain: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search chains: %w", err)
	}
	return out, nil
}

func (s *Store) searchGateways(ctx context.Context, pattern string, limit int) ([]SearchGatewayItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, protocol, last_probe_egress_ip
		FROM external_gateways
		WHERE name ILIKE $1 ESCAPE '\'
		   OR protocol ILIKE $1 ESCAPE '\'
		   OR last_probe_egress_ip ILIKE $1 ESCAPE '\'
		ORDER BY name ASC, id ASC
		LIMIT $2`, pattern, limit)
	if err != nil {
		return nil, mapDBError("store: search gateways", err)
	}
	defer rows.Close()

	out := make([]SearchGatewayItem, 0)
	for rows.Next() {
		var it SearchGatewayItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Protocol, &it.LastProbeEgress); err != nil {
			return nil, fmt.Errorf("store: scan search gateway: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search gateways: %w", err)
	}
	return out, nil
}

func (s *Store) searchUsers(ctx context.Context, pattern string, limit int) ([]SearchUserItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, display_name, status
		FROM users
		WHERE username ILIKE $1 ESCAPE '\'
		   OR display_name ILIKE $1 ESCAPE '\'
		   OR telegram_id ILIKE $1 ESCAPE '\'
		ORDER BY username ASC, id ASC
		LIMIT $2`, pattern, limit)
	if err != nil {
		return nil, mapDBError("store: search users", err)
	}
	defer rows.Close()

	out := make([]SearchUserItem, 0)
	for rows.Next() {
		var it SearchUserItem
		if err := rows.Scan(&it.ID, &it.Username, &it.DisplayName, &it.Status); err != nil {
			return nil, fmt.Errorf("store: scan search user: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search users: %w", err)
	}
	return out, nil
}

const (
	searchSubscriptionsWithDisplayNameSQL = `
		SELECT s.id, s.user_id, u.username, s.name, s.status
		FROM subscriptions s
		JOIN users u ON u.id = s.user_id
		WHERE s.name ILIKE $1 ESCAPE '\'
		   OR u.username ILIKE $1 ESCAPE '\'
		   OR u.display_name ILIKE $1 ESCAPE '\'
		   OR s.xray_email ILIKE $1 ESCAPE '\'
		ORDER BY u.username ASC, s.name ASC, s.id ASC
		LIMIT $2`
	searchSubscriptionsWithoutDisplayNameSQL = `
		SELECT s.id, s.user_id, u.username, s.name, s.status
		FROM subscriptions s
		JOIN users u ON u.id = s.user_id
		WHERE s.name ILIKE $1 ESCAPE '\'
		   OR u.username ILIKE $1 ESCAPE '\'
		   OR s.xray_email ILIKE $1 ESCAPE '\'
		ORDER BY u.username ASC, s.name ASC, s.id ASC
		LIMIT $2`
)

func (s *Store) searchSubscriptions(ctx context.Context, pattern string, limit int, includeUserDisplayName bool) ([]SearchSubscriptionItem, error) {
	query := searchSubscriptionsWithoutDisplayNameSQL
	if includeUserDisplayName {
		query = searchSubscriptionsWithDisplayNameSQL
	}
	rows, err := s.pool.Query(ctx, query, pattern, limit)
	if err != nil {
		return nil, mapDBError("store: search subscriptions", err)
	}
	defer rows.Close()

	out := make([]SearchSubscriptionItem, 0)
	for rows.Next() {
		var it SearchSubscriptionItem
		if err := rows.Scan(&it.ID, &it.UserID, &it.Username, &it.Name, &it.Status); err != nil {
			return nil, fmt.Errorf("store: scan search subscription: %w", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate search subscriptions: %w", err)
	}
	return out, nil
}
