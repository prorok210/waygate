package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//nolint:gosec // SQL column list, not hardcoded credentials
const apiTokenSelectColumns = `id, admin_id, name, token_prefix, token_hash, role, scopes, allowed_cidrs, expires_at, last_used_at, revoked_at, created_at`

func scanAPIToken(scanner pgx.Row) (*APIToken, error) {
	var tok APIToken
	var scopes []string
	var cidrs []string
	if err := scanner.Scan(
		&tok.ID,
		&tok.AdminID,
		&tok.Name,
		&tok.TokenPrefix,
		&tok.TokenHash,
		&tok.Role,
		&scopes,
		&cidrs,
		&tok.ExpiresAt,
		&tok.LastUsedAt,
		&tok.RevokedAt,
		&tok.CreatedAt,
	); err != nil {
		return nil, err
	}
	if scopes == nil {
		scopes = []string{}
	}
	if cidrs == nil {
		cidrs = []string{}
	}
	tok.Scopes = scopes
	tok.AllowedCIDRs = cidrs
	tok.ExpiresAt = utcPtrTime(tok.ExpiresAt)
	tok.LastUsedAt = utcPtrTime(tok.LastUsedAt)
	tok.RevokedAt = utcPtrTime(tok.RevokedAt)
	tok.CreatedAt = utcTime(tok.CreatedAt)
	return &tok, nil
}

// CreateAPIToken persists a new scoped API token record (hashed token only).
func (s *Store) CreateAPIToken(ctx context.Context, tok *APIToken) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if tok == nil || tok.AdminID <= 0 || strings.TrimSpace(tok.Name) == "" || tok.TokenPrefix == "" || tok.TokenHash == "" {
		return fmt.Errorf("%w: admin_id, name, token_prefix, and token_hash are required", ErrInvalidInput)
	}
	role := strings.ToLower(strings.TrimSpace(tok.Role))
	if role == "" {
		role = AdminRoleOwner
	}
	if !ValidAdminRole(role) {
		return fmt.Errorf("%w: invalid api token role", ErrInvalidInput)
	}
	scopes := tok.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	cidrs := tok.AllowedCIDRs
	if cidrs == nil {
		cidrs = []string{}
	}
	createdAt := tok.CreatedAt
	if createdAt.IsZero() {
		createdAt = nowUTC()
	} else {
		createdAt = utcTime(createdAt)
	}
	exp := utcPtrTime(tok.ExpiresAt)

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO api_tokens(
			admin_id, name, token_prefix, token_hash, role, scopes, allowed_cidrs, expires_at, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		tok.AdminID,
		strings.TrimSpace(tok.Name),
		tok.TokenPrefix,
		tok.TokenHash,
		role,
		scopes,
		cidrs,
		exp,
		createdAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create api token", err)
	}
	tok.ID = id
	tok.Role = role
	tok.Scopes = scopes
	tok.AllowedCIDRs = cidrs
	tok.ExpiresAt = exp
	tok.CreatedAt = createdAt
	return nil
}

// GetAPITokenByHash fetches a scoped API token by its SHA-256 token hash.
func (s *Store) GetAPITokenByHash(ctx context.Context, tokenHash string) (*APIToken, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	row := s.pool.QueryRow(ctx, `
		SELECT `+apiTokenSelectColumns+`
		FROM api_tokens WHERE token_hash = $1`, tokenHash)
	tok, err := scanAPIToken(row)
	if err != nil {
		return nil, mapDBError("store: get api token by hash", err)
	}
	return tok, nil
}

// GetAPITokenByID fetches a scoped API token by ID.
func (s *Store) GetAPITokenByID(ctx context.Context, id int64) (*APIToken, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	row := s.pool.QueryRow(ctx, `
		SELECT `+apiTokenSelectColumns+`
		FROM api_tokens WHERE id = $1`, id)
	tok, err := scanAPIToken(row)
	if err != nil {
		return nil, mapDBError("store: get api token by id", err)
	}
	return tok, nil
}

// ListAPITokens returns API tokens ordered by created_at DESC, id DESC.
// When adminID > 0, results are restricted to that admin.
func (s *Store) ListAPITokens(ctx context.Context, adminID int64) ([]APIToken, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	var (
		rows pgx.Rows
		err  error
	)
	if adminID > 0 {
		rows, err = s.pool.Query(ctx, `
			SELECT `+apiTokenSelectColumns+`
			FROM api_tokens WHERE admin_id = $1
			ORDER BY created_at DESC, id DESC`, adminID)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT `+apiTokenSelectColumns+`
			FROM api_tokens
			ORDER BY created_at DESC, id DESC`)
	}
	if err != nil {
		return nil, mapDBError("store: list api tokens", err)
	}
	defer rows.Close()

	out := make([]APIToken, 0)
	for rows.Next() {
		tok, scanErr := scanAPIToken(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan api token: %w", scanErr)
		}
		out = append(out, *tok)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate api tokens: %w", err)
	}
	return out, nil
}

// TouchAPITokenLastUsed updates last_used_at for an active token.
func (s *Store) TouchAPITokenLastUsed(ctx context.Context, id int64, usedAt time.Time) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if usedAt.IsZero() {
		usedAt = nowUTC()
	} else {
		usedAt = utcTime(usedAt)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = $1 WHERE id = $2 AND revoked_at IS NULL`, usedAt, id)
	if err != nil {
		return mapDBError("store: touch api token last_used_at", err)
	}
	return requireAffected(tag)
}

// RevokeAPIToken marks an API token revoked. When adminID > 0, revocation is restricted to tokens owned by adminID.
func (s *Store) RevokeAPIToken(ctx context.Context, id, adminID int64, revokedAt time.Time) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if id <= 0 {
		return fmt.Errorf("%w: api token id must be > 0", ErrInvalidInput)
	}
	if revokedAt.IsZero() {
		revokedAt = nowUTC()
	} else {
		revokedAt = utcTime(revokedAt)
	}
	var (
		err error
		tag interface{ RowsAffected() int64 }
	)
	if adminID > 0 {
		tag, err = s.pool.Exec(ctx, `
			UPDATE api_tokens SET revoked_at = $1 WHERE id = $2 AND admin_id = $3 AND revoked_at IS NULL`,
			revokedAt, id, adminID)
	} else {
		tag, err = s.pool.Exec(ctx, `
			UPDATE api_tokens SET revoked_at = $1 WHERE id = $2 AND revoked_at IS NULL`,
			revokedAt, id)
	}
	if err != nil {
		return mapDBError("store: revoke api token", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
