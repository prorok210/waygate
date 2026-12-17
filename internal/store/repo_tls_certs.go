package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const nodeTLSCertColumns = `
	id, node_id, domain, challenge_type, dns_provider_id, status,
	cert_pem, key_pem_enc, not_before, not_after, issuer,
	fingerprint_sha256, last_error, last_renewed_at, created_at, updated_at
`

func scanNodeTLSCert(row pgx.Row) (*NodeTLSCert, error) {
	var c NodeTLSCert
	err := row.Scan(
		&c.ID,
		&c.NodeID,
		&c.Domain,
		&c.ChallengeType,
		&c.DNSProviderID,
		&c.Status,
		&c.CertPEM,
		&c.KeyPEMEnc,
		&c.NotBefore,
		&c.NotAfter,
		&c.Issuer,
		&c.FingerprintSHA256,
		&c.LastError,
		&c.LastRenewedAt,
		&c.CreatedAt,
		&c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateNodeTLSCert inserts a managed node TLS certificate row.
func (s *Store) CreateNodeTLSCert(ctx context.Context, cert *NodeTLSCert) (*NodeTLSCert, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	in, err := normalizeNodeTLSCertInput(cert)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	row := s.pool.QueryRow(ctx, `
		INSERT INTO node_tls_certs (
			node_id, domain, challenge_type, dns_provider_id, status,
			cert_pem, key_pem_enc, not_before, not_after, issuer,
			fingerprint_sha256, last_error, last_renewed_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15
		)
		RETURNING`+nodeTLSCertColumns,
		in.NodeID, in.Domain, in.ChallengeType, in.DNSProviderID, in.Status,
		in.CertPEM, in.KeyPEMEnc, utcPtrTime(in.NotBefore), utcPtrTime(in.NotAfter), in.Issuer,
		in.FingerprintSHA256, in.LastError, utcPtrTime(in.LastRenewedAt), now, now,
	)
	out, err := scanNodeTLSCert(row)
	if err != nil {
		return nil, mapDBError("create node tls cert", err)
	}
	return out, nil
}

// UpsertNodeTLSCert ensures a tracking row exists for (node_id, domain) and updates
// its desired challenge_type and dns_provider_id without clearing existing cert material.
func (s *Store) UpsertNodeTLSCert(ctx context.Context, cert *NodeTLSCert) (*NodeTLSCert, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	in, err := normalizeNodeTLSCertInput(cert)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	row := s.pool.QueryRow(ctx, `
		INSERT INTO node_tls_certs (
			node_id, domain, challenge_type, dns_provider_id, status,
			cert_pem, key_pem_enc, not_before, not_after, issuer,
			fingerprint_sha256, last_error, last_renewed_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15
		)
		ON CONFLICT (node_id, domain) DO UPDATE SET
			challenge_type  = EXCLUDED.challenge_type,
			dns_provider_id = EXCLUDED.dns_provider_id,
			updated_at      = EXCLUDED.updated_at
		RETURNING`+nodeTLSCertColumns,
		in.NodeID, in.Domain, in.ChallengeType, in.DNSProviderID, in.Status,
		in.CertPEM, in.KeyPEMEnc, utcPtrTime(in.NotBefore), utcPtrTime(in.NotAfter), in.Issuer,
		in.FingerprintSHA256, in.LastError, utcPtrTime(in.LastRenewedAt), now, now,
	)
	out, err := scanNodeTLSCert(row)
	if err != nil {
		return nil, mapDBError("upsert node tls cert", err)
	}
	return out, nil
}

// GetNodeTLSCert loads a managed node TLS certificate by primary key.
func (s *Store) GetNodeTLSCert(ctx context.Context, id int64) (*NodeTLSCert, error) {
	if s == nil || s.pool == nil || id <= 0 {
		return nil, ErrNotFound
	}
	row := s.pool.QueryRow(ctx, `SELECT`+nodeTLSCertColumns+`FROM node_tls_certs WHERE id = $1`, id)
	out, err := scanNodeTLSCert(row)
	if err != nil {
		return nil, mapDBError("get node tls cert", err)
	}
	return out, nil
}

// GetNodeTLSCertByDomain loads a managed node TLS certificate by (node_id, domain).
func (s *Store) GetNodeTLSCertByDomain(ctx context.Context, nodeID int64, domain string) (*NodeTLSCert, error) {
	normDomain := strings.ToLower(strings.TrimSpace(domain))
	if s == nil || s.pool == nil || nodeID <= 0 || normDomain == "" {
		return nil, ErrNotFound
	}
	row := s.pool.QueryRow(ctx,
		`SELECT`+nodeTLSCertColumns+`FROM node_tls_certs WHERE node_id = $1 AND domain = $2`,
		nodeID, normDomain,
	)
	out, err := scanNodeTLSCert(row)
	if err != nil {
		return nil, mapDBError("get node tls cert by domain", err)
	}
	return out, nil
}

// ListNodeTLSCerts returns all managed TLS certificates configured for nodeID ordered by domain.
func (s *Store) ListNodeTLSCerts(ctx context.Context, nodeID int64) ([]NodeTLSCert, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: positive node_id is required", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT`+nodeTLSCertColumns+`FROM node_tls_certs WHERE node_id = $1 ORDER BY domain ASC, id ASC`,
		nodeID,
	)
	if err != nil {
		return nil, mapDBError("list node tls certs", err)
	}
	defer rows.Close()
	return collectNodeTLSCertRows(rows)
}

// ListAllNodeTLSCerts returns all managed TLS certificates across all nodes.
func (s *Store) ListAllNodeTLSCerts(ctx context.Context) ([]NodeTLSCert, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT`+nodeTLSCertColumns+`FROM node_tls_certs ORDER BY node_id ASC, domain ASC, id ASC`,
	)
	if err != nil {
		return nil, mapDBError("list all node tls certs", err)
	}
	defer rows.Close()
	return collectNodeTLSCertRows(rows)
}

func collectNodeTLSCertRows(rows pgx.Rows) ([]NodeTLSCert, error) {
	var out []NodeTLSCert
	for rows.Next() {
		item, err := scanNodeTLSCert(rows)
		if err != nil {
			return nil, mapDBError("scan node tls cert", err)
		}
		out = append(out, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("iterate node tls certs", err)
	}
	return out, nil
}

// UpdateNodeTLSCert updates the full state and certificate material of an existing row.
func (s *Store) UpdateNodeTLSCert(ctx context.Context, cert *NodeTLSCert) (*NodeTLSCert, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if cert == nil || cert.ID <= 0 {
		return nil, fmt.Errorf("%w: positive id is required", ErrInvalidInput)
	}
	in, err := normalizeNodeTLSCertInput(cert)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	row := s.pool.QueryRow(ctx, `
		UPDATE node_tls_certs SET
			challenge_type     = $2,
			dns_provider_id    = $3,
			status             = $4,
			cert_pem           = $5,
			key_pem_enc        = $6,
			not_before         = $7,
			not_after          = $8,
			issuer             = $9,
			fingerprint_sha256 = $10,
			last_error         = $11,
			last_renewed_at    = $12,
			updated_at         = $13
		WHERE id = $1
		RETURNING`+nodeTLSCertColumns,
		cert.ID, in.ChallengeType, in.DNSProviderID, in.Status,
		in.CertPEM, in.KeyPEMEnc, utcPtrTime(in.NotBefore), utcPtrTime(in.NotAfter),
		in.Issuer, in.FingerprintSHA256, in.LastError, utcPtrTime(in.LastRenewedAt), now,
	)
	out, err := scanNodeTLSCert(row)
	if err != nil {
		return nil, mapDBError("update node tls cert", err)
	}
	return out, nil
}

// UpdateNodeTLSCertStatus updates status and last_error without touching certificate PEM material.
func (s *Store) UpdateNodeTLSCertStatus(ctx context.Context, id int64, status, lastError string) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if id <= 0 {
		return ErrNotFound
	}
	normStatus := strings.ToLower(strings.TrimSpace(status))
	switch normStatus {
	case NodeTLSCertStatusPending, NodeTLSCertStatusValid, NodeTLSCertStatusExpiring, NodeTLSCertStatusError:
	default:
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidInput, status)
	}
	now := nowUTC()
	tag, err := s.pool.Exec(ctx,
		`UPDATE node_tls_certs SET status = $2, last_error = $3, updated_at = $4 WHERE id = $1`,
		id, normStatus, strings.TrimSpace(lastError), now,
	)
	if err != nil {
		return mapDBError("update node tls cert status", err)
	}
	return requireAffected(tag)
}

// DeleteNodeTLSCert deletes a single node TLS certificate row by ID.
func (s *Store) DeleteNodeTLSCert(ctx context.Context, id int64) error {
	if s == nil || s.pool == nil || id <= 0 {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM node_tls_certs WHERE id = $1`, id)
	if err != nil {
		return mapDBError("delete node tls cert", err)
	}
	return requireAffected(tag)
}

// PruneNodeTLSCertsExceptDomains removes certificates for nodeID whose domain is not in keepDomains.
func (s *Store) PruneNodeTLSCertsExceptDomains(ctx context.Context, nodeID int64, keepDomains []string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return 0, fmt.Errorf("%w: positive node_id is required", ErrInvalidInput)
	}
	norm := make([]string, 0, len(keepDomains))
	for _, d := range keepDomains {
		if trimmed := strings.ToLower(strings.TrimSpace(d)); trimmed != "" {
			norm = append(norm, trimmed)
		}
	}
	if len(norm) == 0 {
		tag, err := s.pool.Exec(ctx, `DELETE FROM node_tls_certs WHERE node_id = $1`, nodeID)
		if err != nil {
			return 0, mapDBError("prune node tls certs", err)
		}
		return tag.RowsAffected(), nil
	}
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM node_tls_certs WHERE node_id = $1 AND NOT (domain = ANY($2))`,
		nodeID, norm,
	)
	if err != nil {
		return 0, mapDBError("prune node tls certs", err)
	}
	return tag.RowsAffected(), nil
}
