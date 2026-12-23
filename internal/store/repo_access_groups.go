package store

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const accessGroupSelectColumns = `
	ag.id, ag.name, ag.description, ag.default_traffic_limit_bytes, ag.default_reset_strategy,
	ag.created_at, ag.updated_at,
	(SELECT COUNT(*)::int FROM subscriptions s WHERE s.access_group_id = ag.id)`

func scanAccessGroup(scanner pgx.Row) (*AccessGroup, error) {
	var ag AccessGroup
	if err := scanner.Scan(
		&ag.ID,
		&ag.Name,
		&ag.Description,
		&ag.DefaultTrafficLimitBytes,
		&ag.DefaultResetStrategy,
		&ag.CreatedAt,
		&ag.UpdatedAt,
		&ag.SubscriptionCount,
	); err != nil {
		return nil, err
	}
	ag.CreatedAt = utcTime(ag.CreatedAt)
	ag.UpdatedAt = utcTime(ag.UpdatedAt)
	ag.ChainIDs = []int64{}
	return &ag, nil
}

func validateAccessGroupInput(g *AccessGroup) error {
	if g == nil || strings.TrimSpace(g.Name) == "" {
		return fmt.Errorf("%w: access group name is required", ErrInvalidInput)
	}
	if g.DefaultTrafficLimitBytes < 0 {
		return fmt.Errorf("%w: default_traffic_limit_bytes must be >= 0", ErrInvalidInput)
	}
	if g.DefaultResetStrategy == "" {
		g.DefaultResetStrategy = "none"
	}
	switch g.DefaultResetStrategy {
	case "none", "day", "week", "month":
	default:
		return fmt.Errorf("%w: invalid default_reset_strategy", ErrInvalidInput)
	}
	seen := make(map[int64]struct{}, len(g.ChainIDs))
	dedup := make([]int64, 0, len(g.ChainIDs))
	for _, cid := range g.ChainIDs {
		if cid <= 0 {
			return fmt.Errorf("%w: chain_ids must contain positive integers", ErrInvalidInput)
		}
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}
		dedup = append(dedup, cid)
	}
	slices.Sort(dedup)
	g.ChainIDs = dedup
	g.Name = strings.TrimSpace(g.Name)
	g.Description = strings.TrimSpace(g.Description)
	return nil
}

func replaceAccessGroupChainsTx(ctx context.Context, tx pgx.Tx, groupID int64, chainIDs []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM access_group_chains WHERE group_id = $1`, groupID); err != nil {
		return mapDBError("store: clear access group chains", err)
	}
	for _, cid := range chainIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO access_group_chains(group_id, chain_id) VALUES($1, $2)`,
			groupID, cid,
		); err != nil {
			return mapDBError("store: insert access group chain", err)
		}
	}
	return nil
}

// CreateAccessGroup inserts a new access group and its chain links atomically.
func (s *Store) CreateAccessGroup(ctx context.Context, g *AccessGroup) error {
	if err := validateAccessGroupInput(g); err != nil {
		return err
	}
	now := nowUTC()
	if g.CreatedAt.IsZero() {
		g.CreatedAt = now
	} else {
		g.CreatedAt = utcTime(g.CreatedAt)
	}
	if g.UpdatedAt.IsZero() {
		g.UpdatedAt = g.CreatedAt
	} else {
		g.UpdatedAt = utcTime(g.UpdatedAt)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin create access group", err)
	}
	committed := false
	defer func() {
		if !committed {
			rollbackTxDetached(ctx, tx)
		}
	}()

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO access_groups(
			name, description, default_traffic_limit_bytes, default_reset_strategy, created_at, updated_at
		) VALUES($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		g.Name, g.Description, g.DefaultTrafficLimitBytes, g.DefaultResetStrategy, g.CreatedAt, g.UpdatedAt,
	).Scan(&id); err != nil {
		return mapDBError("store: create access group", err)
	}
	if err := replaceAccessGroupChainsTx(ctx, tx, id, g.ChainIDs); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit create access group", err)
	}
	committed = true
	g.ID = id
	g.SubscriptionCount = 0
	return nil
}

// GetAccessGroupByID fetches a single access group with its bound chain IDs and subscription count.
func (s *Store) GetAccessGroupByID(ctx context.Context, id int64) (*AccessGroup, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+accessGroupSelectColumns+`
		FROM access_groups ag WHERE ag.id = $1`, id)
	ag, err := scanAccessGroup(row)
	if err != nil {
		return nil, mapDBError("store: get access group", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT chain_id FROM access_group_chains WHERE group_id = $1 ORDER BY chain_id ASC`, id)
	if err != nil {
		return nil, mapDBError("store: list access group chains", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int64
		if scanErr := rows.Scan(&cid); scanErr != nil {
			return nil, fmt.Errorf("store: scan access group chain: %w", scanErr)
		}
		ag.ChainIDs = append(ag.ChainIDs, cid)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate access group chains: %w", err)
	}
	return ag, nil
}

// ListAccessGroups returns all access groups ordered by name ASC, id ASC with chain IDs hydrated.
func (s *Store) ListAccessGroups(ctx context.Context) ([]AccessGroup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+accessGroupSelectColumns+`
		FROM access_groups ag
		ORDER BY ag.name ASC, ag.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list access groups", err)
	}
	out := make([]AccessGroup, 0)
	byIdx := make(map[int64]int)
	for rows.Next() {
		ag, scanErr := scanAccessGroup(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("store: scan access group: %w", scanErr)
		}
		byIdx[ag.ID] = len(out)
		out = append(out, *ag)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate access groups: %w", err)
	}
	if len(out) == 0 {
		return out, nil
	}
	links, err := listAllAccessGroupChainsQuery(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		if idx, ok := byIdx[l.GroupID]; ok {
			out[idx].ChainIDs = append(out[idx].ChainIDs, l.ChainID)
		}
	}
	return out, nil
}

// UpdateAccessGroup updates an access group and replaces its chain links atomically.
func (s *Store) UpdateAccessGroup(ctx context.Context, g *AccessGroup) error {
	if g == nil || g.ID <= 0 {
		return fmt.Errorf("%w: access group id is required", ErrInvalidInput)
	}
	if err := validateAccessGroupInput(g); err != nil {
		return err
	}
	g.UpdatedAt = nowUTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin update access group", err)
	}
	committed := false
	defer func() {
		if !committed {
			rollbackTxDetached(ctx, tx)
		}
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE access_groups
		SET name = $1, description = $2, default_traffic_limit_bytes = $3,
		    default_reset_strategy = $4, updated_at = $5
		WHERE id = $6`,
		g.Name, g.Description, g.DefaultTrafficLimitBytes, g.DefaultResetStrategy, g.UpdatedAt, g.ID,
	)
	if err != nil {
		return mapDBError("store: update access group", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := replaceAccessGroupChainsTx(ctx, tx, g.ID, g.ChainIDs); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit update access group", err)
	}
	committed = true
	return nil
}

// DeleteAccessGroup removes an access group, returning ErrConflict when any subscription references it.
func (s *Store) DeleteAccessGroup(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM access_groups WHERE id = $1`, id)
	if err != nil {
		return mapDeleteDBError("store: delete access group", err)
	}
	return requireAffected(tag)
}

func listAllAccessGroupChainsQuery(ctx context.Context, q pgQuerier) ([]AccessGroupChain, error) {
	rows, err := q.Query(ctx, `
		SELECT group_id, chain_id FROM access_group_chains ORDER BY group_id ASC, chain_id ASC`)
	if err != nil {
		return nil, mapDBError("store: list all access group chains", err)
	}
	defer rows.Close()

	out := make([]AccessGroupChain, 0)
	for rows.Next() {
		var link AccessGroupChain
		if err := rows.Scan(&link.GroupID, &link.ChainID); err != nil {
			return nil, fmt.Errorf("store: scan access group chain link: %w", err)
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate access group chain links: %w", err)
	}
	return out, nil
}

// ListAllAccessGroupChains returns all access group to chain bindings ordered deterministically.
func (s *Store) ListAllAccessGroupChains(ctx context.Context) ([]AccessGroupChain, error) {
	return listAllAccessGroupChainsQuery(ctx, s.pool)
}

// ListSubscriptionTokensByAccessGroupID returns sub_token values for subscriptions assigned to groupID.
func (s *Store) ListSubscriptionTokensByAccessGroupID(ctx context.Context, groupID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT sub_token FROM subscriptions WHERE access_group_id = $1 ORDER BY id ASC`, groupID)
	if err != nil {
		return nil, mapDBError("store: list subscription tokens by access group", err)
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var tok string
		if scanErr := rows.Scan(&tok); scanErr != nil {
			return nil, fmt.Errorf("store: scan subscription token: %w", scanErr)
		}
		out = append(out, tok)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscription tokens: %w", err)
	}
	return out, nil
}
