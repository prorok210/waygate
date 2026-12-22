package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const mirrorSelectColumns = `
	m.id,
	m.node_id,
	n.name,
	n.enabled,
	n.connection_mode,
	m.domain,
	m.listen_mode,
	m.listen_port,
	m.tls_mode,
	m.cert_pem,
	m.key_pem_enc,
	m.cert_not_after,
	m.cert_issuer,
	m.cert_fingerprint,
	m.acme_provider,
	m.acme_email,
	m.acme_dns_provider,
	m.acme_last_renew_at,
	m.acme_last_error,
	m.dns_provider_id,
	m.dns_zone_id,
	m.dns_zone_name,
	m.auto_dns,
	m.dns_proxied,
	m.enabled,
	m.status,
	m.last_check_at,
	m.last_latency_ms,
	m.consecutive_failures,
	m.last_error,
	m.created_at,
	m.updated_at
`

// CreateMirror inserts a subscription mirror atomically while enforcing MaxSubscriptionMirrors.
func (s *Store) CreateMirror(ctx context.Context, m *SubscriptionMirror) (*SubscriptionMirror, error) {
	return s.CreateMirrorWithSeal(ctx, m, nil)
}

// CreateMirrorWithSeal inserts a subscription mirror atomically and, when sealKey is non-nil,
// seals key_pem_enc using the newly assigned mirror ID within the same transaction.
func (s *Store) CreateMirrorWithSeal(
	ctx context.Context,
	m *SubscriptionMirror,
	sealKey func(mirrorID int64) ([]byte, error),
) (*SubscriptionMirror, error) {
	if err := validateMirrorModel(m); err != nil {
		return nil, err
	}
	now := nowUTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("create mirror begin tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialize mirror limit checks per schema under concurrent PostgreSQL writers.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('waygate:mirrors_limit'), hashtext(current_schema()))`); err != nil {
		return nil, mapDBError("create mirror lock", err)
	}

	var nodeExists int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE id = $1`, m.NodeID).Scan(&nodeExists); err != nil {
		return nil, mapDBError("create mirror check node", err)
	}
	if nodeExists == 0 {
		return nil, ErrNotFound
	}

	var totalCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM subscription_mirrors`).Scan(&totalCount); err != nil {
		return nil, mapDBError("create mirror count", err)
	}
	if totalCount >= MaxSubscriptionMirrors {
		return nil, ErrMirrorLimitReached
	}
	if err := validateDNSProviderBindingTx(ctx, tx, m.DNSProviderID); err != nil {
		return nil, err
	}

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO subscription_mirrors (
			node_id, domain, listen_mode, listen_port, tls_mode,
			cert_pem, key_pem_enc, cert_not_after, cert_issuer, cert_fingerprint,
			acme_provider, acme_email, acme_dns_provider,
			acme_last_renew_at, acme_last_error,
			dns_provider_id, dns_zone_id, dns_zone_name, auto_dns, dns_proxied,
			enabled, status, last_check_at, last_latency_ms, consecutive_failures, last_error,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28)
		RETURNING id`,
		m.NodeID, m.Domain, m.ListenMode, m.ListenPort, m.TLSMode,
		m.CertPEM, m.KeyPEMEnc, utcPtrTime(m.CertNotAfter), m.CertIssuer, m.CertFingerprint,
		m.ACMEProvider, m.ACMEEmail, m.ACMEDNSProvider,
		utcPtrTime(m.ACMELastRenewAt), m.ACMELastError,
		m.DNSProviderID, strings.TrimSpace(m.DNSZoneID), strings.TrimSpace(m.DNSZoneName), m.AutoDNS, m.DNSProxied,
		m.Enabled, m.Status, utcPtrTime(m.LastCheckAt), m.LastLatencyMs, m.ConsecutiveFailures, m.LastError,
		now, now,
	).Scan(&id); err != nil {
		return nil, mapDBError("create mirror insert", err)
	}
	if sealKey != nil {
		encKey, sealErr := sealKey(id)
		if sealErr != nil {
			return nil, sealErr
		}
		if _, updErr := tx.Exec(ctx, `UPDATE subscription_mirrors SET key_pem_enc = $1 WHERE id = $2`, encKey, id); updErr != nil {
			return nil, mapDBError("create mirror seal key", updErr)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("create mirror commit", err)
	}
	return s.GetMirror(ctx, id)
}

// GetMirror returns a single subscription mirror joined with node metadata.
func (s *Store) GetMirror(ctx context.Context, id int64) (*SubscriptionMirror, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: mirror id must be positive", ErrInvalidInput)
	}
	row := s.pool.QueryRow(ctx, `
		SELECT `+mirrorSelectColumns+`
		FROM subscription_mirrors m
		JOIN nodes n ON n.id = m.node_id
		WHERE m.id = $1`, id)
	out, err := scanSubscriptionMirror(row)
	if err != nil {
		return nil, mapDBError("get mirror", err)
	}
	return out, nil
}

// ListMirrors lists subscription mirrors matching filter sorted by id ascending.
func (s *Store) ListMirrors(ctx context.Context, filter MirrorFilter) ([]SubscriptionMirror, error) {
	var clauses []string
	var args []any

	if filter.NodeID != nil {
		args = append(args, *filter.NodeID)
		clauses = append(clauses, fmt.Sprintf("m.node_id = $%d", len(args)))
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		args = append(args, st)
		clauses = append(clauses, fmt.Sprintf("m.status = $%d", len(args)))
	}
	if filter.Enabled != nil {
		args = append(args, *filter.Enabled)
		clauses = append(clauses, fmt.Sprintf("m.enabled = $%d", len(args)))
	}

	query := `
		SELECT ` + mirrorSelectColumns + `
		FROM subscription_mirrors m
		JOIN nodes n ON n.id = m.node_id`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY m.id ASC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("list mirrors", err)
	}
	defer rows.Close()

	out := make([]SubscriptionMirror, 0)
	for rows.Next() {
		item, err := scanSubscriptionMirror(rows)
		if err != nil {
			return nil, mapDBError("scan mirror", err)
		}
		out = append(out, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("iterate mirrors", err)
	}
	return out, nil
}

// UpdateMirror persists editable mirror configuration, TLS assets, and status fields.
func (s *Store) UpdateMirror(ctx context.Context, m *SubscriptionMirror) (*SubscriptionMirror, error) {
	if m == nil || m.ID <= 0 {
		return nil, fmt.Errorf("%w: mirror id is required", ErrInvalidInput)
	}
	if err := validateMirrorModel(m); err != nil {
		return nil, err
	}
	now := nowUTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("update mirror begin tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := validateDNSProviderBindingTx(ctx, tx, m.DNSProviderID); err != nil {
		return nil, err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE subscription_mirrors
		SET node_id = $1,
			domain = $2,
			listen_mode = $3,
			listen_port = $4,
			tls_mode = $5,
			cert_pem = $6,
			key_pem_enc = $7,
			cert_not_after = $8,
			cert_issuer = $9,
			cert_fingerprint = $10,
			acme_provider = $11,
			acme_email = $12,
			acme_dns_provider = $13,
			acme_last_renew_at = $14,
			acme_last_error = $15,
			dns_provider_id = $16,
			dns_zone_id = $17,
			dns_zone_name = $18,
			auto_dns = $19,
			dns_proxied = $20,
			enabled = $21,
			status = $22,
			last_check_at = $23,
			last_latency_ms = $24,
			consecutive_failures = $25,
			last_error = $26,
			updated_at = $27
		WHERE id = $28`,
		m.NodeID, m.Domain, m.ListenMode, m.ListenPort, m.TLSMode,
		m.CertPEM, m.KeyPEMEnc, utcPtrTime(m.CertNotAfter), m.CertIssuer, m.CertFingerprint,
		m.ACMEProvider, m.ACMEEmail, m.ACMEDNSProvider,
		utcPtrTime(m.ACMELastRenewAt), m.ACMELastError,
		m.DNSProviderID, strings.TrimSpace(m.DNSZoneID), strings.TrimSpace(m.DNSZoneName), m.AutoDNS, m.DNSProxied,
		m.Enabled, m.Status, utcPtrTime(m.LastCheckAt), m.LastLatencyMs, m.ConsecutiveFailures, m.LastError,
		now, m.ID,
	)
	if err != nil {
		return nil, mapDBError("update mirror", err)
	}
	if err := requireAffected(tag); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("update mirror commit", err)
	}
	return s.GetMirror(ctx, m.ID)
}

// UpdateMirrorRuntime updates healthcheck probe metrics and failure hysteresis state.
func (s *Store) UpdateMirrorRuntime(ctx context.Context, id int64, u MirrorRuntimeUpdate) error {
	if id <= 0 || strings.TrimSpace(u.Status) == "" {
		return fmt.Errorf("%w: invalid mirror runtime update", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE subscription_mirrors
		SET status = $1,
			last_check_at = $2,
			last_latency_ms = $3,
			consecutive_failures = $4,
			last_error = $5,
			updated_at = $6
		WHERE id = $7`,
		u.Status,
		utcPtrTime(u.LastCheckAt),
		u.LastLatencyMs,
		u.ConsecutiveFailures,
		u.LastError,
		nowUTC(),
		id,
	)
	if err != nil {
		return mapDBError("update mirror runtime", err)
	}
	return requireAffected(tag)
}

// DeleteMirror removes a subscription mirror by ID.
func (s *Store) DeleteMirror(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: mirror id must be positive", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM subscription_mirrors WHERE id = $1`, id)
	if err != nil {
		return mapDBError("delete mirror", err)
	}
	return requireAffected(tag)
}

func validateMirrorModel(m *SubscriptionMirror) error {
	if m == nil {
		return fmt.Errorf("%w: mirror payload is required", ErrInvalidInput)
	}
	if m.NodeID <= 0 {
		return fmt.Errorf("%w: node_id must be positive", ErrInvalidInput)
	}
	if strings.TrimSpace(m.Domain) == "" {
		return fmt.Errorf("%w: domain is required", ErrInvalidInput)
	}
	if m.ListenMode == "" {
		m.ListenMode = MirrorListenModeDedicatedPort
	}
	if m.TLSMode == "" {
		m.TLSMode = MirrorTLSModeCustomPEM
	}
	if m.ListenPort < 1 || m.ListenPort > 65535 {
		return fmt.Errorf("%w: listen_port must be in 1..65535", ErrInvalidInput)
	}
	if m.Status == "" {
		m.Status = MirrorStatusProvisioning
	}
	return nil
}

func scanSubscriptionMirror(row pgx.Row) (*SubscriptionMirror, error) {
	var out SubscriptionMirror
	err := row.Scan(
		&out.ID,
		&out.NodeID,
		&out.NodeName,
		&out.NodeEnabled,
		&out.NodeConnectionMode,
		&out.Domain,
		&out.ListenMode,
		&out.ListenPort,
		&out.TLSMode,
		&out.CertPEM,
		&out.KeyPEMEnc,
		&out.CertNotAfter,
		&out.CertIssuer,
		&out.CertFingerprint,
		&out.ACMEProvider,
		&out.ACMEEmail,
		&out.ACMEDNSProvider,
		&out.ACMELastRenewAt,
		&out.ACMELastError,
		&out.DNSProviderID,
		&out.DNSZoneID,
		&out.DNSZoneName,
		&out.AutoDNS,
		&out.DNSProxied,
		&out.Enabled,
		&out.Status,
		&out.LastCheckAt,
		&out.LastLatencyMs,
		&out.ConsecutiveFailures,
		&out.LastError,
		&out.CreatedAt,
		&out.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	out.CertNotAfter = utcPtrTime(out.CertNotAfter)
	out.ACMELastRenewAt = utcPtrTime(out.ACMELastRenewAt)
	out.LastCheckAt = utcPtrTime(out.LastCheckAt)
	out.CreatedAt = utcTime(out.CreatedAt)
	out.UpdatedAt = utcTime(out.UpdatedAt)
	return &out, nil
}
