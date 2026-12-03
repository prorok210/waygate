package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const externalGatewaySelectColumns = `
	id, name, protocol, config_enc, summary_json,
	last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
	last_probe_at, last_probe_error, created_at, updated_at`

func prepareNewExternalGateway(gw *ExternalGateway) error {
	if gw == nil || gw.Name == "" || gw.Protocol == "" || gw.ConfigEnc == "" {
		return fmt.Errorf("%w: external gateway name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if gw.SummaryJSON == "" {
		gw.SummaryJSON = "{}"
	}
	now := nowUTC()
	if gw.CreatedAt.IsZero() {
		gw.CreatedAt = now
	}
	if gw.UpdatedAt.IsZero() {
		gw.UpdatedAt = gw.CreatedAt
	}
	return nil
}

func scanExternalGateway(scanner interface{ Scan(...any) error }) (*ExternalGateway, error) {
	var (
		gw         ExternalGateway
		probeOK    sql.NullInt64
		probeAtNS  sql.NullString
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&gw.ID, &gw.Name, &gw.Protocol, &gw.ConfigEnc, &gw.SummaryJSON,
		&probeOK, &gw.LastProbeRTTMs, &gw.LastProbeEgressIP,
		&probeAtNS, &gw.LastProbeError, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	gw.LastProbeOK = ptrBoolFromNullInt(probeOK)
	if gw.LastProbeAt, err = parseNullTime(probeAtNS); err != nil {
		return nil, err
	}
	if gw.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if gw.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &gw, nil
}

// CreateExternalGateway inserts a new external gateway configuration.
func (s *Store) CreateExternalGateway(ctx context.Context, gw *ExternalGateway) error {
	if err := prepareNewExternalGateway(gw); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO external_gateways(
			name, protocol, config_enc, summary_json,
			last_probe_ok, last_probe_rtt_ms, last_probe_egress_ip,
			last_probe_at, last_probe_error, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		gw.Name, gw.Protocol, gw.ConfigEnc, gw.SummaryJSON,
		nullBoolToInt(gw.LastProbeOK), gw.LastProbeRTTMs, gw.LastProbeEgressIP,
		formatNullTime(gw.LastProbeAt), gw.LastProbeError, formatTime(gw.CreatedAt), formatTime(gw.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: create external gateway", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create external gateway last insert id: %w", err)
	}
	gw.ID = id
	return nil
}

// GetExternalGatewayByID fetches an external gateway by ID.
func (s *Store) GetExternalGatewayByID(ctx context.Context, id int64) (*ExternalGateway, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways WHERE id = ?`, id)
	gw, err := scanExternalGateway(row)
	if err != nil {
		return nil, mapDBError("store: get external gateway by id", err)
	}
	return gw, nil
}

// GetExternalGatewayByName fetches an external gateway by unique name.
func (s *Store) GetExternalGatewayByName(ctx context.Context, name string) (*ExternalGateway, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways WHERE name = ?`, name)
	gw, err := scanExternalGateway(row)
	if err != nil {
		return nil, mapDBError("store: get external gateway by name", err)
	}
	return gw, nil
}

// ListExternalGateways returns all external gateways ordered deterministically by name ASC, id ASC.
func (s *Store) ListExternalGateways(ctx context.Context) ([]ExternalGateway, error) {
	rows, err := s.reader().QueryContext(ctx,
		`SELECT `+externalGatewaySelectColumns+` FROM external_gateways ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, mapDBError("store: list external gateways", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ExternalGateway
	for rows.Next() {
		gw, err := scanExternalGateway(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan external gateway: %w", err)
		}
		out = append(out, *gw)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate external gateways: %w", err)
	}
	return out, nil
}

// UpdateExternalGateway updates mutable configuration fields of an external gateway.
func (s *Store) UpdateExternalGateway(ctx context.Context, gw *ExternalGateway) error {
	if gw == nil || gw.ID <= 0 || gw.Name == "" || gw.Protocol == "" || gw.ConfigEnc == "" {
		return fmt.Errorf("%w: external gateway id, name, protocol, and config_enc are required", ErrInvalidInput)
	}
	if gw.SummaryJSON == "" {
		gw.SummaryJSON = "{}"
	}
	gw.UpdatedAt = nowUTC()

	res, err := s.db.ExecContext(ctx, `
		UPDATE external_gateways
		SET name = ?, protocol = ?, config_enc = ?, summary_json = ?, updated_at = ?
		WHERE id = ?`,
		gw.Name, gw.Protocol, gw.ConfigEnc, gw.SummaryJSON, formatTime(gw.UpdatedAt), gw.ID,
	)
	if err != nil {
		return mapDBError("store: update external gateway", err)
	}
	return requireAffected(res)
}

// UpdateExternalGatewayProbe records the latest probe result for an external gateway.
func (s *Store) UpdateExternalGatewayProbe(
	ctx context.Context,
	id int64,
	ok bool,
	rttMs int64,
	egressIP string,
	probedAt time.Time,
	probeErr string,
) error {
	if probedAt.IsZero() {
		probedAt = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE external_gateways
		SET last_probe_ok = ?, last_probe_rtt_ms = ?, last_probe_egress_ip = ?,
		    last_probe_at = ?, last_probe_error = ?, updated_at = ?
		WHERE id = ?`,
		boolToInt(ok), rttMs, egressIP, formatTime(probedAt), probeErr, formatTime(nowUTC()), id,
	)
	if err != nil {
		return mapDBError("store: update external gateway probe", err)
	}
	return requireAffected(res)
}

// DeleteExternalGateway deletes an external gateway by ID, returning ErrConflict if used by any chain.
func (s *Store) DeleteExternalGateway(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete external gateway: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var refCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM chains c
		WHERE c.gateway_id = ?
		   OR EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.gateway_id = ?)`,
		id, id,
	).Scan(&refCount); err != nil {
		return mapDBError("store: check external gateway references", err)
	}
	if refCount > 0 {
		return fmt.Errorf("store: delete external gateway: %w: gateway is referenced by %d chain(s)", ErrConflict, refCount)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM external_gateways WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete external gateway", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete external gateway: %w", err)
	}
	committed = true
	return nil
}

const chainSelectColumns = `
	c.id, c.name, c.label, c.entry_port, c.egress_mode, c.gateway_id,
	c.enabled, c.created_at, c.updated_at`

func normalizeTransitFamily(family string) (string, error) {
	if family == "" {
		return "ipv4", nil
	}
	switch family {
	case "ipv4", "ipv6", "ipv6_prefer", "ipv4_prefer", "wg0":
		return family, nil
	default:
		return "", fmt.Errorf("%w: transit_family must be 'ipv4', 'ipv6', 'ipv6_prefer', 'ipv4_prefer', or 'wg0'", ErrInvalidInput)
	}
}

func validateChainEgress(mode string, gatewayID *int64) error {
	switch mode {
	case "direct", "blackhole":
		if gatewayID != nil {
			return fmt.Errorf("%w: gateway_id is only allowed when egress_mode is 'gateway'", ErrInvalidInput)
		}
		return nil
	case "gateway":
		if gatewayID == nil || *gatewayID <= 0 {
			return fmt.Errorf("%w: gateway_id > 0 is required when egress_mode is 'gateway'", ErrInvalidInput)
		}
		return nil
	default:
		return fmt.Errorf("%w: egress_mode must be 'direct', 'gateway', or 'blackhole'", ErrInvalidInput)
	}
}

func validateAndNormalizeNodeHop(idx int, prev *ChainHop, h *ChainHop, seenNodes map[int64]bool) error {
	if h.GatewayID != nil {
		return fmt.Errorf("%w: hop %d gateway_id must be nil for node hop", ErrInvalidInput, idx)
	}
	if h.NodeID == nil || *h.NodeID <= 0 {
		return fmt.Errorf("%w: hop %d node_id must be > 0", ErrInvalidInput, idx)
	}
	if seenNodes[*h.NodeID] {
		return fmt.Errorf("%w: duplicate node_id %d in chain", ErrInvalidInput, *h.NodeID)
	}
	seenNodes[*h.NodeID] = true

	tf, err := normalizeTransitFamily(h.TransitFamily)
	if err != nil {
		return err
	}
	if idx > 0 && prev != nil && prev.Kind == ChainHopKindGateway && tf == "wg0" {
		return fmt.Errorf("%w: hop %d transit_family cannot be 'wg0' immediately after a gateway hop", ErrInvalidInput, idx)
	}
	h.TransitFamily = tf

	if idx == 0 {
		if strings.TrimSpace(h.TransitUUID) != "" {
			return fmt.Errorf("%w: hop 0 transit_uuid must be empty", ErrInvalidInput)
		}
		h.TransitUUID = ""
		return nil
	}
	if strings.TrimSpace(h.TransitUUID) == "" {
		return fmt.Errorf("%w: hop %d transit_uuid is required", ErrInvalidInput, idx)
	}
	return nil
}

func validateAndNormalizeGatewayHop(
	idx int,
	h *ChainHop,
	seenGateways map[int64]bool,
	egressMode string,
	chainGatewayID *int64,
) error {
	if h.NodeID != nil {
		return fmt.Errorf("%w: hop %d node_id must be nil for gateway hop", ErrInvalidInput, idx)
	}
	if h.GatewayID == nil || *h.GatewayID <= 0 {
		return fmt.Errorf("%w: hop %d gateway_id must be > 0", ErrInvalidInput, idx)
	}
	if seenGateways[*h.GatewayID] {
		return fmt.Errorf("%w: duplicate gateway_id %d in chain", ErrInvalidInput, *h.GatewayID)
	}
	if egressMode == "gateway" && chainGatewayID != nil && *chainGatewayID == *h.GatewayID {
		return fmt.Errorf("%w: hop %d gateway_id %d duplicates chain egress gateway_id", ErrInvalidInput, idx, *h.GatewayID)
	}
	seenGateways[*h.GatewayID] = true
	h.TransitFamily = "auto"
	h.TransitUUID = ""
	return nil
}

func validateAndNormalizeChainHops(hops []ChainHop, egressMode string, chainGatewayID *int64) error {
	if len(hops) < 1 || len(hops) > MaxChainHops {
		return fmt.Errorf("%w: chain must have between 1 and %d hops", ErrInvalidInput, MaxChainHops)
	}
	seenNodes := make(map[int64]bool, len(hops))
	seenGateways := make(map[int64]bool, len(hops))
	for i := range hops {
		if hops[i].HopOrder != i {
			return fmt.Errorf("%w: chain hops must have contiguous hop_order 0..%d", ErrInvalidInput, len(hops)-1)
		}
		if hops[i].Kind == "" {
			hops[i].Kind = ChainHopKindNode
		}
		if i == 0 && hops[i].Kind != ChainHopKindNode {
			return fmt.Errorf("%w: hop 0 must have kind %q", ErrInvalidInput, ChainHopKindNode)
		}
		var prev *ChainHop
		if i > 0 {
			prev = &hops[i-1]
		}
		switch hops[i].Kind {
		case ChainHopKindNode:
			if err := validateAndNormalizeNodeHop(i, prev, &hops[i], seenNodes); err != nil {
				return err
			}
		case ChainHopKindGateway:
			if err := validateAndNormalizeGatewayHop(i, &hops[i], seenGateways, egressMode, chainGatewayID); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: hop %d kind must be %q or %q", ErrInvalidInput, i, ChainHopKindNode, ChainHopKindGateway)
		}
	}
	return nil
}

func validateAndPrepareChain(c *Chain, requireID bool) error {
	if c == nil || c.Name == "" {
		return fmt.Errorf("%w: chain name is required", ErrInvalidInput)
	}
	if requireID && c.ID <= 0 {
		return fmt.Errorf("%w: chain id must be > 0", ErrInvalidInput)
	}
	if c.EntryPort < 0 || c.EntryPort > 65535 {
		return fmt.Errorf("%w: entry_port must be between 0 and 65535", ErrInvalidInput)
	}
	if c.EgressMode == "" {
		c.EgressMode = "direct"
	}
	if err := validateChainEgress(c.EgressMode, c.GatewayID); err != nil {
		return err
	}
	return validateAndNormalizeChainHops(c.Hops, c.EgressMode, c.GatewayID)
}

func insertChainHopsTx(ctx context.Context, tx *sql.Tx, chainID int64, hops []ChainHop) error {
	for i := range hops {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO chain_hops(chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid)
			VALUES(?, ?, ?, ?, ?, ?, ?)`,
			chainID, hops[i].HopOrder, hops[i].Kind, nullInt64(hops[i].NodeID), nullInt64(hops[i].GatewayID),
			hops[i].TransitFamily, hops[i].TransitUUID,
		)
		if err != nil {
			return mapDBError("store: insert chain hop", err)
		}
		hopID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("store: insert chain hop last insert id: %w", err)
		}
		hops[i].ID = hopID
		hops[i].ChainID = chainID
	}
	return nil
}

// CreateChain atomically creates a Chain and its 1..16 ordered hops.
func (s *Store) CreateChain(ctx context.Context, c *Chain) error {
	if err := validateAndPrepareChain(c, false); err != nil {
		return err
	}
	now := nowUTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = c.CreatedAt
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin create chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO chains(name, label, entry_port, egress_mode, gateway_id, enabled, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Label, c.EntryPort, c.EgressMode, nullInt64(c.GatewayID),
		boolToInt(c.Enabled), formatTime(c.CreatedAt), formatTime(c.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: create chain", err)
	}
	chainID, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create chain last insert id: %w", err)
	}
	if err := insertChainHopsTx(ctx, tx, chainID, c.Hops); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit create chain: %w", err)
	}
	committed = true
	c.ID = chainID
	return nil
}

func scanChain(scanner interface{ Scan(...any) error }) (*Chain, error) {
	var (
		c          Chain
		gwID       sql.NullInt64
		enabledInt int
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&c.ID, &c.Name, &c.Label, &c.EntryPort, &c.EgressMode, &gwID,
		&enabledInt, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	c.GatewayID = ptrInt64(gwID)
	c.Enabled = intToBool(enabledInt)
	if c.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if c.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &c, nil
}

type queryable interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func scanChainHop(scanner interface{ Scan(...any) error }) (ChainHop, error) {
	var (
		h         ChainHop
		nodeID    sql.NullInt64
		gatewayID sql.NullInt64
	)
	if err := scanner.Scan(
		&h.ID, &h.ChainID, &h.HopOrder, &h.Kind, &nodeID, &gatewayID, &h.TransitFamily, &h.TransitUUID,
	); err != nil {
		return ChainHop{}, err
	}
	h.NodeID = ptrInt64(nodeID)
	h.GatewayID = ptrInt64(gatewayID)
	return h, nil
}

func fetchChainHops(ctx context.Context, q queryable, chainID int64) ([]ChainHop, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid
		FROM chain_hops
		WHERE chain_id = ?
		ORDER BY hop_order ASC`, chainID)
	if err != nil {
		return nil, mapDBError("store: list chain hops", err)
	}
	defer func() { _ = rows.Close() }()

	var hops []ChainHop
	for rows.Next() {
		h, err := scanChainHop(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan chain hop: %w", err)
		}
		hops = append(hops, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate chain hops: %w", err)
	}
	return hops, nil
}

func (s *Store) getChainByQuery(ctx context.Context, op, query string, arg any) (*Chain, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("%s: begin read tx: %w", op, err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, query, arg)
	c, err := scanChain(row)
	if err != nil {
		return nil, mapDBError(op, err)
	}
	hops, err := fetchChainHops(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	c.Hops = hops
	return c, nil
}

// GetChainByID fetches a chain and its ordered hops by ID.
func (s *Store) GetChainByID(ctx context.Context, id int64) (*Chain, error) {
	return s.getChainByQuery(ctx, "store: get chain by id",
		`SELECT `+chainSelectColumns+` FROM chains c WHERE c.id = ?`, id)
}

// GetChainByName fetches a chain and its ordered hops by unique name.
func (s *Store) GetChainByName(ctx context.Context, name string) (*Chain, error) {
	return s.getChainByQuery(ctx, "store: get chain by name",
		`SELECT `+chainSelectColumns+` FROM chains c WHERE c.name = ?`, name)
}

func hydrateChainsHops(ctx context.Context, q queryable, chains []Chain) error {
	if len(chains) == 0 {
		return nil
	}
	idxByID := make(map[int64]int, len(chains))
	for i := range chains {
		idxByID[chains[i].ID] = i
	}
	rows, err := q.QueryContext(ctx, `
		SELECT id, chain_id, hop_order, kind, node_id, gateway_id, transit_family, transit_uuid
		FROM chain_hops
		ORDER BY chain_id ASC, hop_order ASC`)
	if err != nil {
		return mapDBError("store: list all chain hops", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		h, err := scanChainHop(rows)
		if err != nil {
			return fmt.Errorf("store: scan chain hop: %w", err)
		}
		if idx, ok := idxByID[h.ChainID]; ok {
			chains[idx].Hops = append(chains[idx].Hops, h)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate all chain hops: %w", err)
	}
	return nil
}

type chainListFilter struct {
	nodeID      *int64
	gatewayID   *int64
	enabledOnly bool
}

func buildChainListQuery(filter chainListFilter) (string, []any) {
	var (
		b        strings.Builder
		args     []any
		hasWhere bool
	)
	b.WriteString(`SELECT `)
	b.WriteString(chainSelectColumns)
	b.WriteString(` FROM chains c`)

	addClause := func(clause string, clauseArgs ...any) {
		if hasWhere {
			b.WriteString(` AND `)
		} else {
			b.WriteString(` WHERE `)
			hasWhere = true
		}
		b.WriteString(clause)
		args = append(args, clauseArgs...)
	}

	if filter.nodeID != nil {
		addClause(`EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.node_id = ?)`, *filter.nodeID)
	}
	if filter.gatewayID != nil {
		addClause(
			`(c.gateway_id = ? OR EXISTS (SELECT 1 FROM chain_hops ch WHERE ch.chain_id = c.id AND ch.gateway_id = ?))`,
			*filter.gatewayID, *filter.gatewayID,
		)
	}
	if filter.enabledOnly {
		addClause(`c.enabled = 1`)
	}
	b.WriteString(` ORDER BY c.name ASC, c.id ASC`)
	return b.String(), args
}

func (s *Store) listChainsWithFilter(ctx context.Context, op string, filter chainListFilter) ([]Chain, error) {
	tx, err := s.reader().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("%s: begin read tx: %w", op, err)
	}
	defer func() { _ = tx.Rollback() }()

	query, args := buildChainListQuery(filter)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(op, err)
	}
	var out []Chain
	for rows.Next() {
		c, scanErr := scanChain(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("%s: scan chain: %w", op, scanErr)
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("%s: iterate chains: %w", op, err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("%s: close chains rows: %w", op, err)
	}

	if err := hydrateChainsHops(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListChains returns all chains with their ordered hops, sorted by name ASC, id ASC.
func (s *Store) ListChains(ctx context.Context) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains", chainListFilter{})
}

// ListChainsUsingNode returns chains containing a hop referencing nodeID.
func (s *Store) ListChainsUsingNode(ctx context.Context, nodeID int64, enabledOnly bool) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains using node", chainListFilter{
		nodeID:      &nodeID,
		enabledOnly: enabledOnly,
	})
}

// ListChainsUsingGateway returns chains referencing gatewayID.
func (s *Store) ListChainsUsingGateway(ctx context.Context, gatewayID int64, enabledOnly bool) ([]Chain, error) {
	return s.listChainsWithFilter(ctx, "store: list chains using gateway", chainListFilter{
		gatewayID:   &gatewayID,
		enabledOnly: enabledOnly,
	})
}

// UpdateChain atomically updates a chain's metadata and replaces all of its hops.
func (s *Store) UpdateChain(ctx context.Context, c *Chain) error {
	if err := validateAndPrepareChain(c, true); err != nil {
		return err
	}
	c.UpdatedAt = nowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin update chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	res, err := tx.ExecContext(ctx, `
		UPDATE chains
		SET name = ?, label = ?, entry_port = ?, egress_mode = ?, gateway_id = ?,
		    enabled = ?, updated_at = ?
		WHERE id = ?`,
		c.Name, c.Label, c.EntryPort, c.EgressMode, nullInt64(c.GatewayID),
		boolToInt(c.Enabled), formatTime(c.UpdatedAt), c.ID,
	)
	if err != nil {
		return mapDBError("store: update chain", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM chain_hops WHERE chain_id = ?`, c.ID); err != nil {
		return mapDBError("store: clear chain hops", err)
	}
	if err := insertChainHopsTx(ctx, tx, c.ID, c.Hops); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit update chain: %w", err)
	}
	committed = true
	return nil
}

// DeleteChain deletes a chain by ID (cascading to chain_hops and subscription_chains).
func (s *Store) DeleteChain(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM chains WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete chain", err)
	}
	return requireAffected(res)
}

// RestoreChainWithBindings atomically re-inserts a previously deleted Chain with its
// original ID, hops, and subscription bindings (used for fail-closed delete rollback).
func (s *Store) RestoreChainWithBindings(ctx context.Context, c *Chain, bindings []SubscriptionChain) error {
	if err := validateAndPrepareChain(c, true); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin restore chain: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chains(id, name, label, entry_port, egress_mode, gateway_id, enabled, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Name, c.Label, c.EntryPort, c.EgressMode, nullInt64(c.GatewayID),
		boolToInt(c.Enabled), formatTime(c.CreatedAt), formatTime(c.UpdatedAt),
	); err != nil {
		return mapDBError("store: restore chain", err)
	}
	if err := insertChainHopsTx(ctx, tx, c.ID, c.Hops); err != nil {
		return err
	}
	for i := range bindings {
		created := bindings[i].CreatedAt
		if created.IsZero() {
			created = nowUTC()
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
			VALUES(?, ?, ?, ?)`,
			bindings[i].SubscriptionID, c.ID, bindings[i].ClientUUID, formatTime(created),
		); err != nil {
			return mapDBError("store: restore subscription chain binding", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit restore chain: %w", err)
	}
	committed = true
	return nil
}

func validateSubscriptionBindings(subID int64, bindings []SubscriptionChain) error {
	if subID <= 0 {
		return fmt.Errorf("%w: subscription_id must be > 0", ErrInvalidInput)
	}
	seenChains := make(map[int64]bool, len(bindings))
	for i := range bindings {
		if bindings[i].ChainID <= 0 {
			return fmt.Errorf("%w: binding chain_id must be > 0", ErrInvalidInput)
		}
		if strings.TrimSpace(bindings[i].ClientUUID) == "" {
			return fmt.Errorf("%w: binding client_uuid is required", ErrInvalidInput)
		}
		if seenChains[bindings[i].ChainID] {
			return fmt.Errorf("%w: duplicate chain_id %d in subscription bindings", ErrInvalidInput, bindings[i].ChainID)
		}
		seenChains[bindings[i].ChainID] = true
	}
	return nil
}

// SetSubscriptionChains atomically replaces all chain bindings for a subscription.
func (s *Store) SetSubscriptionChains(ctx context.Context, subID int64, bindings []SubscriptionChain) error {
	if err := validateSubscriptionBindings(subID, bindings); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin set subscription chains: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM subscriptions WHERE id = ?`, subID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return mapDBError("store: lookup subscription", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM subscription_chains WHERE subscription_id = ?`, subID); err != nil {
		return mapDBError("store: clear subscription chains", err)
	}

	now := nowUTC()
	for i := range bindings {
		bindings[i].SubscriptionID = subID
		if bindings[i].CreatedAt.IsZero() {
			bindings[i].CreatedAt = now
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO subscription_chains(subscription_id, chain_id, client_uuid, created_at)
			VALUES(?, ?, ?, ?)`,
			subID, bindings[i].ChainID, bindings[i].ClientUUID, formatTime(bindings[i].CreatedAt),
		); err != nil {
			return mapDBError("store: insert subscription chain", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit set subscription chains: %w", err)
	}
	committed = true
	return nil
}

func listSubscriptionChainsQuery(ctx context.Context, q queryable, where string, args ...any) ([]SubscriptionChain, error) {
	query := `SELECT subscription_id, chain_id, client_uuid, created_at FROM subscription_chains`
	if where != "" {
		query += ` WHERE ` + where
	}
	query += ` ORDER BY subscription_id ASC, chain_id ASC`

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("store: list subscription chains", err)
	}
	defer func() { _ = rows.Close() }()

	var out []SubscriptionChain
	for rows.Next() {
		var (
			sc         SubscriptionChain
			createdRaw string
		)
		if err := rows.Scan(&sc.SubscriptionID, &sc.ChainID, &sc.ClientUUID, &createdRaw); err != nil {
			return nil, fmt.Errorf("store: scan subscription chain: %w", err)
		}
		var parseErr error
		if sc.CreatedAt, parseErr = parseTime(createdRaw); parseErr != nil {
			return nil, parseErr
		}
		out = append(out, sc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate subscription chains: %w", err)
	}
	return out, nil
}

// ListSubscriptionChains returns all chain bindings for a subscription ordered by chain_id ASC.
func (s *Store) ListSubscriptionChains(ctx context.Context, subID int64) ([]SubscriptionChain, error) {
	return listSubscriptionChainsQuery(ctx, s.reader(), "subscription_id = ?", subID)
}

// ListAllSubscriptionChains returns all subscription-to-chain bindings ordered by subscription_id ASC, chain_id ASC.
func (s *Store) ListAllSubscriptionChains(ctx context.Context) ([]SubscriptionChain, error) {
	return listSubscriptionChainsQuery(ctx, s.reader(), "")
}
