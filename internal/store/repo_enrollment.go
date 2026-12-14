package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidJoinToken indicates a join token is unknown, expired, revoked, or already consumed.
var ErrInvalidJoinToken = errors.New("store: invalid or expired join token")

//nolint:gosec // G101: SQL column list for node_join_tokens, not a credential.
const nodeJoinTokenColumns = `
	id, token_hash, node_name,
	host_label_base, public_domain, public_ipv4, public_ipv6, enabled,
	ip_provider_id, ip_provider_meta_json::text, dns_provider_id, dns_provider_meta_json::text,
	created_by, expires_at, used_at, used_node_id, revoked_at, created_at`

func scanNodeJoinToken(scanner pgx.Row) (*NodeJoinToken, error) {
	var (
		t          NodeJoinToken
		enabledVal bool
	)
	if err := scanner.Scan(
		&t.ID, &t.TokenHash, &t.NodeName,
		&t.HostLabelBase, &t.PublicDomain, &t.PublicIPv4, &t.PublicIPv6, &enabledVal,
		&t.IPProviderID, &t.IPProviderMetaJSON, &t.DNSProviderID, &t.DNSProviderMetaJSON,
		&t.CreatedBy, &t.ExpiresAt,
		&t.UsedAt, &t.UsedNodeID, &t.RevokedAt, &t.CreatedAt,
	); err != nil {
		return nil, err
	}
	t.IPProviderMetaJSON = compactJSON(t.IPProviderMetaJSON)
	t.DNSProviderMetaJSON = compactJSON(t.DNSProviderMetaJSON)
	t.Enabled = &enabledVal
	t.ExpiresAt = utcTime(t.ExpiresAt)
	t.UsedAt = utcPtrTime(t.UsedAt)
	t.RevokedAt = utcPtrTime(t.RevokedAt)
	t.CreatedAt = utcTime(t.CreatedAt)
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
	} else {
		tok.CreatedAt = utcTime(tok.CreatedAt)
	}
	tok.ExpiresAt = utcTime(tok.ExpiresAt)
	return ipMeta, dnsMeta, tok.EffectiveEnabled(), nil
}

// CreateNodeJoinToken stores a hashed one-time enrollment token and optional node onboarding presets.
func (s *Store) CreateNodeJoinToken(ctx context.Context, tok *NodeJoinToken) error {
	ipMeta, dnsMeta, enabledVal, err := prepareNodeJoinToken(tok)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create node join token: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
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

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO node_join_tokens(
			token_hash, node_name,
			host_label_base, public_domain, public_ipv4, public_ipv6, enabled,
			ip_provider_id, ip_provider_meta_json, dns_provider_id, dns_provider_meta_json,
			created_by, expires_at, used_at, used_node_id, revoked_at, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11::jsonb, $12, $13, NULL, NULL, NULL, $14)
		RETURNING id`,
		strings.TrimSpace(tok.TokenHash),
		strings.TrimSpace(tok.NodeName),
		strings.TrimSpace(tok.HostLabelBase),
		strings.TrimSpace(tok.PublicDomain),
		strings.TrimSpace(tok.PublicIPv4),
		strings.TrimSpace(tok.PublicIPv6),
		enabledVal,
		tok.IPProviderID,
		ipMeta,
		tok.DNSProviderID,
		dnsMeta,
		strings.TrimSpace(tok.CreatedBy),
		tok.ExpiresAt,
		tok.CreatedAt,
	).Scan(&id); err != nil {
		return mapDBError("store: create node join token", err)
	}
	if err := tx.Commit(ctx); err != nil {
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
	row := s.pool.QueryRow(ctx, `SELECT `+nodeJoinTokenColumns+` FROM node_join_tokens WHERE id = $1`, id)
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
	rows, err := s.pool.Query(ctx, `
		SELECT `+nodeJoinTokenColumns+`
		FROM node_join_tokens
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, mapDBError("store: list node join tokens", err)
	}
	defer rows.Close()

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
	} else {
		now = utcTime(now)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE node_join_tokens
		SET revoked_at = $1
		WHERE id = $2 AND used_at IS NULL AND revoked_at IS NULL`,
		now, id)
	if err != nil {
		return mapDBError("store: revoke node join token", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	// Distinguish 404 vs 409 (already used or revoked).
	if _, gerr := s.GetNodeJoinTokenByID(ctx, id); gerr != nil {
		return gerr
	}
	return fmt.Errorf("store: join token already used or revoked: %w", ErrConflict)
}

func claimJoinTokenTx(ctx context.Context, tx pgx.Tx, trimmedHash string, now time.Time) (*NodeJoinToken, error) {
	// Atomic single-statement UPDATE ... RETURNING prevents TOCTOU double-use under MVCC concurrency.
	row := tx.QueryRow(ctx, `
		UPDATE node_join_tokens
		SET used_at = $1
		WHERE token_hash = $2
		  AND used_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > $1
		RETURNING `+nodeJoinTokenColumns,
		now, trimmedHash)
	tok, err := scanNodeJoinToken(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidJoinToken
		}
		return nil, mapDBError("store: consume join token", err)
	}
	return tok, nil
}

// ConsumeNodeJoinTokenAndCreateNode atomically validates and burns a single-use join token
// and inserts the newly enrolled reverse-tunnel node inside a single PostgreSQL transaction.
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
	} else {
		now = utcTime(now)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: begin consume join token: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	tok, err := claimJoinTokenTx(ctx, tx, trimmedHash, now)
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

	if _, err := tx.Exec(ctx, `UPDATE node_join_tokens SET used_node_id = $1 WHERE id = $2`, nodeID, tok.ID); err != nil {
		return nil, mapDBError("store: link join token to node", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("store: commit consume join token: %w", err)
	}
	committed = true
	return node, nil
}

// PruneExpiredNodeJoinTokens deletes join tokens whose expires_at is older than cutoff.
func (s *Store) PruneExpiredNodeJoinTokens(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		cutoff = nowUTC().Add(-24 * time.Hour)
	} else {
		cutoff = utcTime(cutoff)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM node_join_tokens WHERE expires_at < $1`, cutoff)
	if err != nil {
		return 0, mapDBError("store: prune expired join tokens", err)
	}
	return tag.RowsAffected(), nil
}
