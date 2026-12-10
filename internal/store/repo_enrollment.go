package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrInvalidJoinToken indicates a join token is unknown, expired, revoked, or already consumed.
var ErrInvalidJoinToken = errors.New("store: invalid or expired join token")

//nolint:gosec // G101: SQL column list for node_join_tokens, not a credential.
const nodeJoinTokenColumns = `
	id, token_hash, node_name,
	host_label_base, public_domain, public_ipv4, public_ipv6, enabled,
	ip_provider_id, ip_provider_meta_json, dns_provider_id, dns_provider_meta_json,
	created_by, expires_at, used_at, used_node_id, revoked_at, created_at`

func scanNodeJoinToken(scanner interface{ Scan(...any) error }) (*NodeJoinToken, error) {
	var (
		t             NodeJoinToken
		enabledInt    int
		ipProviderID  sql.NullInt64
		dnsProviderID sql.NullInt64
		expiresRaw    string
		usedNS        sql.NullString
		usedNodeID    sql.NullInt64
		revokedNS     sql.NullString
		createdRaw    string
	)
	if err := scanner.Scan(
		&t.ID, &t.TokenHash, &t.NodeName,
		&t.HostLabelBase, &t.PublicDomain, &t.PublicIPv4, &t.PublicIPv6, &enabledInt,
		&ipProviderID, &t.IPProviderMetaJSON, &dnsProviderID, &t.DNSProviderMetaJSON,
		&t.CreatedBy, &expiresRaw,
		&usedNS, &usedNodeID, &revokedNS, &createdRaw,
	); err != nil {
		return nil, err
	}
	enabledVal := intToBool(enabledInt)
	t.Enabled = &enabledVal
	t.IPProviderID = ptrInt64(ipProviderID)
	t.DNSProviderID = ptrInt64(dnsProviderID)
	var err error
	if t.ExpiresAt, err = parseTime(expiresRaw); err != nil {
		return nil, err
	}
	if t.UsedAt, err = parseNullTime(usedNS); err != nil {
		return nil, err
	}
	t.UsedNodeID = ptrInt64(usedNodeID)
	if t.RevokedAt, err = parseNullTime(revokedNS); err != nil {
		return nil, err
	}
	if t.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	return &t, nil
}

func prepareNodeJoinToken(tok *NodeJoinToken) (ipMeta, dnsMeta string, enabledVal bool, err error) {
	if tok == nil || strings.TrimSpace(tok.TokenHash) == "" {
		return "", "", false, fmt.Errorf("%w: token_hash is required", ErrInvalidInput)
	}
	if tok.ExpiresAt.IsZero() {
		return "", "", false, fmt.Errorf("%w: expires_at is required", ErrInvalidInput)
	}
	ipMeta, err = normalizeNodeJSONObject("ip_provider_meta_json", tok.IPProviderMetaJSON)
	if err != nil {
		return "", "", false, err
	}
	dnsMeta, err = normalizeNodeJSONObject("dns_provider_meta_json", tok.DNSProviderMetaJSON)
	if err != nil {
		return "", "", false, err
	}
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = nowUTC()
	}
	return ipMeta, dnsMeta, tok.EffectiveEnabled(), nil
}

// CreateNodeJoinToken stores a hashed one-time enrollment token and optional node onboarding presets.
func (s *Store) CreateNodeJoinToken(ctx context.Context, tok *NodeJoinToken) error {
	ipMeta, dnsMeta, enabledVal, err := prepareNodeJoinToken(tok)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin create node join token: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := validateNodeProviderBindingTx(ctx, tx, "ip_provider_id", tok.IPProviderID, "vm"); err != nil {
		return err
	}
	if err := validateNodeProviderBindingTx(ctx, tx, "dns_provider_id", tok.DNSProviderID, "dns"); err != nil {
		return err
	}
	if err := validateNodeServerBindingUniqueTx(ctx, tx, tok.IPProviderID, ipMeta, 0); err != nil {
		return err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO node_join_tokens(
			token_hash, node_name,
			host_label_base, public_domain, public_ipv4, public_ipv6, enabled,
			ip_provider_id, ip_provider_meta_json, dns_provider_id, dns_provider_meta_json,
			created_by, expires_at, used_at, used_node_id, revoked_at, created_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, NULL, ?)`,
		strings.TrimSpace(tok.TokenHash),
		strings.TrimSpace(tok.NodeName),
		strings.TrimSpace(tok.HostLabelBase),
		strings.TrimSpace(tok.PublicDomain),
		strings.TrimSpace(tok.PublicIPv4),
		strings.TrimSpace(tok.PublicIPv6),
		boolToInt(enabledVal),
		nullInt64(tok.IPProviderID),
		ipMeta,
		nullInt64(tok.DNSProviderID),
		dnsMeta,
		strings.TrimSpace(tok.CreatedBy),
		formatTime(tok.ExpiresAt.UTC()),
		formatTime(tok.CreatedAt.UTC()),
	)
	if err != nil {
		return mapDBError("store: create node join token", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create node join token last insert id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit create node join token: %w", err)
	}
	committed = true
	tok.ID = id
	tok.Enabled = &enabledVal
	tok.IPProviderMetaJSON = ipMeta
	tok.DNSProviderMetaJSON = dnsMeta
	return nil
}

// GetNodeJoinTokenByID fetches a join token metadata record by ID.
func (s *Store) GetNodeJoinTokenByID(ctx context.Context, id int64) (*NodeJoinToken, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+nodeJoinTokenColumns+` FROM node_join_tokens WHERE id = ?`, id)
	tok, err := scanNodeJoinToken(row)
	if err != nil {
		return nil, mapDBError("store: get node join token", err)
	}
	return tok, nil
}

// ListNodeJoinTokens lists recent join tokens ordered newest first.
func (s *Store) ListNodeJoinTokens(ctx context.Context, limit int) ([]NodeJoinToken, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.reader().QueryContext(ctx, `
		SELECT `+nodeJoinTokenColumns+`
		FROM node_join_tokens
		ORDER BY created_at DESC, id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, mapDBError("store: list node join tokens", err)
	}
	defer func() { _ = rows.Close() }()

	var out []NodeJoinToken
	for rows.Next() {
		tok, err := scanNodeJoinToken(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan node join token: %w", err)
		}
		out = append(out, *tok)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate node join tokens: %w", err)
	}
	return out, nil
}

// RevokeNodeJoinToken marks an unused join token as revoked.
func (s *Store) RevokeNodeJoinToken(ctx context.Context, id int64, now time.Time) error {
	if now.IsZero() {
		now = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE node_join_tokens
		SET revoked_at = ?
		WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL`,
		formatTime(now.UTC()), id)
	if err != nil {
		return mapDBError("store: revoke node join token", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: revoke node join token affected rows: %w", err)
	}
	if affected == 1 {
		return nil
	}
	// Distinguish 404 vs 409 (already used or revoked).
	if _, gerr := s.GetNodeJoinTokenByID(ctx, id); gerr != nil {
		return gerr
	}
	return fmt.Errorf("store: join token already used or revoked: %w", ErrConflict)
}

func claimJoinTokenTx(ctx context.Context, tx *sql.Tx, trimmedHash, nowFormatted string) (*NodeJoinToken, error) {
	// Atomic single-statement consume prevents TOCTOU double-use under concurrency.
	res, err := tx.ExecContext(ctx, `
		UPDATE node_join_tokens
		SET used_at = ?
		WHERE token_hash = ?
		  AND used_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > ?`,
		nowFormatted, trimmedHash, nowFormatted)
	if err != nil {
		return nil, mapDBError("store: consume join token", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("store: consume join token affected rows: %w", err)
	}
	if affected != 1 {
		return nil, ErrInvalidJoinToken
	}
	row := tx.QueryRowContext(ctx, `SELECT `+nodeJoinTokenColumns+` FROM node_join_tokens WHERE token_hash = ?`, trimmedHash)
	tok, err := scanNodeJoinToken(row)
	if err != nil {
		return nil, mapDBError("store: reload consumed join token", err)
	}
	return tok, nil
}

// ConsumeNodeJoinTokenAndCreateNode atomically validates and burns a single-use join token
// and inserts the newly enrolled reverse-tunnel node inside a single SQLite write transaction.
// resolveNode builds the node to insert from the locked token's metadata (e.g. bound node_name).
func (s *Store) ConsumeNodeJoinTokenAndCreateNode(
	ctx context.Context,
	tokenHash string,
	now time.Time,
	buildNode func(tok NodeJoinToken) (*Node, error),
) (*Node, error) {
	trimmedHash := strings.TrimSpace(tokenHash)
	if trimmedHash == "" || buildNode == nil {
		return nil, ErrInvalidJoinToken
	}
	if now.IsZero() {
		now = nowUTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("store: begin consume join token: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	tok, err := claimJoinTokenTx(ctx, tx, trimmedHash, formatTime(now.UTC()))
	if err != nil {
		return nil, err
	}

	node, err := buildNode(*tok)
	if err != nil {
		return nil, err
	}
	if err := prepareNewNode(node); err != nil {
		return nil, err
	}
	if err := validateNodeProviderBindingsTx(ctx, tx, node); err != nil {
		return nil, err
	}
	if err := validateNodeServerBindingUniqueTx(ctx, tx, node.IPProviderID, node.IPProviderMetaJSON, 0); err != nil {
		return nil, err
	}
	nodeID, err := insertNodeTx(ctx, tx, node)
	if err != nil {
		return nil, err
	}
	node.ID = nodeID

	if _, err := tx.ExecContext(ctx, `UPDATE node_join_tokens SET used_node_id = ? WHERE id = ?`, nodeID, tok.ID); err != nil {
		return nil, mapDBError("store: link join token to node", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: commit consume join token: %w", err)
	}
	committed = true
	return node, nil
}

// PruneExpiredNodeJoinTokens deletes join tokens whose expires_at is older than cutoff.
func (s *Store) PruneExpiredNodeJoinTokens(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		cutoff = nowUTC().Add(-24 * time.Hour)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM node_join_tokens WHERE expires_at < ?`, formatTime(cutoff.UTC()))
	if err != nil {
		return 0, mapDBError("store: prune expired join tokens", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: prune expired join tokens affected: %w", err)
	}
	return n, nil
}
