package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const routingProfileSelectColumns = `
	rp.id, rp.name, rp.core_type, rp.description, rp.rules_json::text, rp.enabled,
	(SELECT COUNT(*)::int FROM node_routing_profiles nrp WHERE nrp.profile_id = rp.id) AS bound_nodes,
	rp.created_at, rp.updated_at`

func scanRoutingProfile(scanner pgx.Row) (*RoutingProfile, error) {
	var p RoutingProfile
	if err := scanner.Scan(
		&p.ID, &p.Name, &p.CoreType, &p.Description, &p.RulesJSON, &p.Enabled,
		&p.BoundNodes, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if p.RulesJSON == "" {
		p.RulesJSON = "[]"
	}
	p.RulesJSON = compactJSON(p.RulesJSON)
	p.CreatedAt = utcTime(p.CreatedAt)
	p.UpdatedAt = utcTime(p.UpdatedAt)
	return &p, nil
}

func validateRoutingProfileFields(p *RoutingProfile) error {
	if p == nil || strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("%w: routing profile name is required", ErrInvalidInput)
	}
	if p.CoreType != "xray" && p.CoreType != "haproxy" && p.CoreType != "singbox" {
		return fmt.Errorf("%w: routing profile core_type must be 'xray', 'haproxy', or 'singbox'", ErrInvalidInput)
	}
	if strings.TrimSpace(p.RulesJSON) == "" {
		p.RulesJSON = "[]"
	}
	return nil
}

// CreateRoutingProfile inserts a new routing profile row.
func (s *Store) CreateRoutingProfile(ctx context.Context, p *RoutingProfile) error {
	if err := validateRoutingProfileFields(p); err != nil {
		return err
	}
	now := nowUTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	p.RulesJSON = compactJSON(p.RulesJSON)
	var id int64
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO routing_profiles(name, core_type, description, rules_json, enabled, created_at, updated_at)
		VALUES($1, $2, $3, $4::jsonb, $5, $6, $7)
		RETURNING id`,
		p.Name, p.CoreType, p.Description, p.RulesJSON, p.Enabled, p.CreatedAt, p.UpdatedAt,
	).Scan(&id); err != nil {
		return mapDBError("store: create routing profile", err)
	}
	p.ID = id
	return nil
}

// GetRoutingProfileByID fetches a routing profile by ID.
func (s *Store) GetRoutingProfileByID(ctx context.Context, id int64) (*RoutingProfile, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+routingProfileSelectColumns+` FROM routing_profiles rp WHERE rp.id = $1`, id)
	p, err := scanRoutingProfile(row)
	if err != nil {
		return nil, mapDBError("store: get routing profile by id", err)
	}
	return p, nil
}

// ListRoutingProfiles lists all routing profiles ordered by name ASC, id ASC.
func (s *Store) ListRoutingProfiles(ctx context.Context) ([]RoutingProfile, error) {
	return listRoutingProfilesQuery(ctx, s.pool)
}

func listRoutingProfilesQuery(ctx context.Context, q pgQuerier) ([]RoutingProfile, error) {
	rows, err := q.Query(ctx, `SELECT `+routingProfileSelectColumns+` FROM routing_profiles rp ORDER BY rp.name ASC, rp.id ASC`)
	if err != nil {
		return nil, mapDBError("store: list routing profiles", err)
	}
	defer rows.Close()
	out := make([]RoutingProfile, 0)
	for rows.Next() {
		p, err := scanRoutingProfile(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan routing profile: %w", err)
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate routing profiles: %w", err)
	}
	return out, nil
}

// UpdateRoutingProfile updates mutable fields of an existing routing profile.
// Changing core_type while bound to nodes is rejected with ErrConflict.
func (s *Store) UpdateRoutingProfile(ctx context.Context, p *RoutingProfile) error {
	if p == nil || p.ID <= 0 {
		return fmt.Errorf("%w: routing profile id must be > 0", ErrInvalidInput)
	}
	if err := validateRoutingProfileFields(p); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin update routing profile", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var existingCoreType string
	if err := tx.QueryRow(ctx, `SELECT core_type FROM routing_profiles WHERE id = $1 FOR UPDATE`, p.ID).Scan(&existingCoreType); err != nil {
		return mapDBError("store: lock routing profile for update", err)
	}
	if existingCoreType != p.CoreType {
		var bound int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM node_routing_profiles WHERE profile_id = $1`, p.ID).Scan(&bound); err != nil {
			return mapDBError("store: check routing profile bindings", err)
		}
		if bound > 0 {
			return fmt.Errorf("store: update routing profile: %w: cannot change core_type while bound to %d node(s)", ErrConflict, bound)
		}
	}

	p.UpdatedAt = nowUTC()
	p.RulesJSON = compactJSON(p.RulesJSON)
	tag, err := tx.Exec(ctx, `
		UPDATE routing_profiles
		SET name = $1, core_type = $2, description = $3, rules_json = $4::jsonb, enabled = $5, updated_at = $6
		WHERE id = $7`,
		p.Name, p.CoreType, p.Description, p.RulesJSON, p.Enabled, p.UpdatedAt, p.ID,
	)
	if err != nil {
		return mapDBError("store: update routing profile", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit update routing profile", err)
	}
	committed = true
	return nil
}

// UpdateRoutingProfileLocked atomically locks an existing routing profile row with FOR UPDATE,
// invokes mergeFn to produce the mutated fields, verifies referenced external gateways in the
// same transaction (preventing pool deadlocks), enforces bound core_type immutability,
// and persists the update in the same transaction to prevent lost-update races.
func (s *Store) UpdateRoutingProfileLocked(ctx context.Context, id int64, mergeFn func(existing *RoutingProfile) ([]int64, error)) (*RoutingProfile, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: routing profile id must be > 0", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("store: begin locked update routing profile", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	existing, err := scanRoutingProfile(tx.QueryRow(ctx, `SELECT `+routingProfileSelectColumns+` FROM routing_profiles rp WHERE rp.id = $1 FOR UPDATE`, id))
	if err != nil {
		return nil, mapDBError("store: lock routing profile", err)
	}
	existingCoreType := existing.CoreType

	gatewayIDs, err := mergeFn(existing)
	if err != nil {
		return nil, err
	}
	if err := validateRoutingProfileFields(existing); err != nil {
		return nil, err
	}
	for _, gwID := range gatewayIDs {
		var exists int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM external_gateways WHERE id = $1`, gwID).Scan(&exists); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("%w: referenced external gateway %d not found", ErrInvalidInput, gwID)
			}
			return nil, mapDBError("store: verify routing profile gateway", err)
		}
	}
	if existingCoreType != existing.CoreType && existing.BoundNodes > 0 {
		return nil, fmt.Errorf("store: update routing profile: %w: cannot change core_type while bound to %d node(s)", ErrConflict, existing.BoundNodes)
	}

	existing.UpdatedAt = nowUTC()
	existing.RulesJSON = compactJSON(existing.RulesJSON)
	tag, err := tx.Exec(ctx, `
		UPDATE routing_profiles
		SET name = $1, core_type = $2, description = $3, rules_json = $4::jsonb, enabled = $5, updated_at = $6
		WHERE id = $7`,
		existing.Name, existing.CoreType, existing.Description, existing.RulesJSON, existing.Enabled, existing.UpdatedAt, existing.ID,
	)
	if err != nil {
		return nil, mapDBError("store: update routing profile", err)
	}
	if err := requireAffected(tag); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("store: commit locked update routing profile", err)
	}
	committed = true
	return existing, nil
}

// DeleteRoutingProfile deletes a routing profile by ID, returning ErrConflict when bound to any node.
func (s *Store) DeleteRoutingProfile(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin delete routing profile", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var exists int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM routing_profiles WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return mapDBError("store: lock routing profile for delete", err)
	}
	var bound int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM node_routing_profiles WHERE profile_id = $1`, id).Scan(&bound); err != nil {
		return mapDBError("store: check routing profile references", err)
	}
	if bound > 0 {
		return fmt.Errorf("store: delete routing profile: %w: profile is bound to %d node(s)", ErrConflict, bound)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM routing_profiles WHERE id = $1`, id)
	if err != nil {
		return mapDeleteDBError("store: delete routing profile", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit delete routing profile", err)
	}
	committed = true
	return nil
}

// ListNodeRoutingProfiles lists bindings for a single node ordered by (priority ASC, profile_id ASC).
func (s *Store) ListNodeRoutingProfiles(ctx context.Context, nodeID int64) ([]NodeRoutingProfile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT node_id, profile_id, priority
		FROM node_routing_profiles
		WHERE node_id = $1
		ORDER BY priority ASC, profile_id ASC`, nodeID)
	if err != nil {
		return nil, mapDBError("store: list node routing profiles", err)
	}
	defer rows.Close()
	out := make([]NodeRoutingProfile, 0)
	for rows.Next() {
		var b NodeRoutingProfile
		if err := rows.Scan(&b.NodeID, &b.ProfileID, &b.Priority); err != nil {
			return nil, fmt.Errorf("store: scan node routing profile: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node routing profiles: %w", err)
	}
	return out, nil
}

func listAllNodeRoutingProfilesQuery(ctx context.Context, q pgQuerier) ([]NodeRoutingProfile, error) {
	rows, err := q.Query(ctx, `
		SELECT node_id, profile_id, priority
		FROM node_routing_profiles
		ORDER BY node_id ASC, priority ASC, profile_id ASC`)
	if err != nil {
		return nil, mapDBError("store: list all node routing profiles", err)
	}
	defer rows.Close()
	out := make([]NodeRoutingProfile, 0)
	for rows.Next() {
		var b NodeRoutingProfile
		if err := rows.Scan(&b.NodeID, &b.ProfileID, &b.Priority); err != nil {
			return nil, fmt.Errorf("store: scan node routing profile: %w", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate all node routing profiles: %w", err)
	}
	return out, nil
}

// ReplaceNodeRoutingProfiles atomically replaces all routing profile bindings on nodeID
// after locking the node row and validating core_type compatibility for every profile.
func (s *Store) ReplaceNodeRoutingProfiles(ctx context.Context, nodeID int64, bindings []NodeRoutingProfile) error {
	if nodeID <= 0 {
		return fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapDBError("store: begin replace node routing profiles", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var nodeCoreType string
	if err := tx.QueryRow(ctx, `SELECT core_type FROM nodes WHERE id = $1 FOR UPDATE`, nodeID).Scan(&nodeCoreType); err != nil {
		return mapDBError("store: lock node for routing profiles", err)
	}
	if err := validateAndReplaceBindingsTx(ctx, tx, nodeID, nodeCoreType, bindings); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return mapDBError("store: commit replace node routing profiles", err)
	}
	committed = true
	return nil
}

func validateAndReplaceBindingsTx(ctx context.Context, tx pgx.Tx, nodeID int64, nodeCoreType string, bindings []NodeRoutingProfile) error {
	profileIDs, err := collectUniqueBindingProfileIDs(bindings)
	if err != nil {
		return err
	}
	if err := verifyBindingProfileCoreTypesTx(ctx, tx, nodeCoreType, profileIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM node_routing_profiles WHERE node_id = $1`, nodeID); err != nil {
		return mapDBError("store: clear node routing profiles", err)
	}
	for _, b := range bindings {
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_routing_profiles(node_id, profile_id, priority)
			VALUES($1, $2, $3)`,
			nodeID, b.ProfileID, b.Priority,
		); err != nil {
			return mapDBError("store: insert node routing profile", err)
		}
	}
	return nil
}

func collectUniqueBindingProfileIDs(bindings []NodeRoutingProfile) ([]int64, error) {
	seen := make(map[int64]struct{}, len(bindings))
	profileIDs := make([]int64, 0, len(bindings))
	for _, b := range bindings {
		if b.ProfileID <= 0 {
			return nil, fmt.Errorf("%w: profile_id must be > 0", ErrInvalidInput)
		}
		if b.Priority < 0 || b.Priority > 10000 {
			return nil, fmt.Errorf("%w: priority must be between 0 and 10000", ErrInvalidInput)
		}
		if _, dup := seen[b.ProfileID]; dup {
			return nil, fmt.Errorf("%w: duplicate profile_id %d in node bindings", ErrInvalidInput, b.ProfileID)
		}
		seen[b.ProfileID] = struct{}{}
		profileIDs = append(profileIDs, b.ProfileID)
	}
	slices.Sort(profileIDs)
	return profileIDs, nil
}

func verifyBindingProfileCoreTypesTx(ctx context.Context, tx pgx.Tx, nodeCoreType string, profileIDs []int64) error {
	if len(profileIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT id, core_type FROM routing_profiles WHERE id = ANY($1) ORDER BY id ASC FOR SHARE`, profileIDs)
	if err != nil {
		return mapDBError("store: lookup routing profiles for binding", err)
	}
	found := make(map[int64]string, len(profileIDs))
	for rows.Next() {
		var pid int64
		var pct string
		if scanErr := rows.Scan(&pid, &pct); scanErr != nil {
			rows.Close()
			return fmt.Errorf("store: scan routing profile core_type: %w", scanErr)
		}
		found[pid] = pct
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate routing profile core_types: %w", err)
	}
	for _, pid := range profileIDs {
		pct, ok := found[pid]
		if !ok {
			return fmt.Errorf("%w: routing profile %d not found", ErrNotFound, pid)
		}
		if pct != nodeCoreType {
			return fmt.Errorf("%w: routing profile %d core_type %q is incompatible with node core_type %q", ErrInvalidInput, pid, pct, nodeCoreType)
		}
	}
	return nil
}

// ListNodeIDsByRoutingProfile returns node IDs currently bound to profileID.
func (s *Store) ListNodeIDsByRoutingProfile(ctx context.Context, profileID int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT node_id FROM node_routing_profiles WHERE profile_id = $1 ORDER BY node_id ASC`, profileID)
	if err != nil {
		return nil, mapDBError("store: list nodes by routing profile", err)
	}
	defer rows.Close()
	out := make([]int64, 0)
	for rows.Next() {
		var nid int64
		if err := rows.Scan(&nid); err != nil {
			return nil, fmt.Errorf("store: scan node id: %w", err)
		}
		out = append(out, nid)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node ids: %w", err)
	}
	return out, nil
}
