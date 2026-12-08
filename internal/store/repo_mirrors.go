package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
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
	m.acme_dns_creds_enc,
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
	if err := validateMirrorModel(m); err != nil {
		return nil, err
	}
	now := formatTime(nowUTC())

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, mapDBError("create mirror begin tx", err)
	}
	defer func() { _ = tx.Rollback() }()

	var nodeExists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE id = ?`, m.NodeID).Scan(&nodeExists); err != nil {
		return nil, mapDBError("create mirror check node", err)
	}
	if nodeExists == 0 {
		return nil, ErrNotFound
	}

	var totalCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM subscription_mirrors`).Scan(&totalCount); err != nil {
		return nil, mapDBError("create mirror count", err)
	}
	if totalCount >= MaxSubscriptionMirrors {
		return nil, ErrMirrorLimitReached
	}
	if err := validateNodeProviderBindingTx(ctx, tx, "dns_provider_id", m.DNSProviderID, "dns"); err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO subscription_mirrors (
			node_id, domain, listen_mode, listen_port, tls_mode,
			cert_pem, key_pem_enc, cert_not_after, cert_issuer, cert_fingerprint,
			acme_provider, acme_email, acme_dns_provider, acme_dns_creds_enc,
			acme_last_renew_at, acme_last_error,
			dns_provider_id, dns_zone_id, dns_zone_name, auto_dns, dns_proxied,
			enabled, status, last_check_at, last_latency_ms, consecutive_failures, last_error,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.NodeID, m.Domain, m.ListenMode, m.ListenPort, m.TLSMode,
		m.CertPEM, m.KeyPEMEnc, formatNullTime(m.CertNotAfter), m.CertIssuer, m.CertFingerprint,
		m.ACMEProvider, m.ACMEEmail, m.ACMEDNSProvider, m.ACMEDNSCredsEnc,
		formatNullTime(m.ACMELastRenewAt), m.ACMELastError,
		nullInt64(m.DNSProviderID), strings.TrimSpace(m.DNSZoneID), strings.TrimSpace(m.DNSZoneName), boolToInt(m.AutoDNS), boolToInt(m.DNSProxied),
		boolToInt(m.Enabled), m.Status, formatNullTime(m.LastCheckAt), m.LastLatencyMs, m.ConsecutiveFailures, m.LastError,
		now, now,
	)
	if err != nil {
		return nil, mapDBError("create mirror insert", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, mapDBError("create mirror last_insert_id", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, mapDBError("create mirror commit", err)
	}
	return s.GetMirror(ctx, id)
}

// GetMirror returns a single subscription mirror joined with node metadata.
func (s *Store) GetMirror(ctx context.Context, id int64) (*SubscriptionMirror, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: mirror id must be positive", ErrInvalidInput)
	}
	row := s.reader().QueryRowContext(ctx, `
		SELECT `+mirrorSelectColumns+`
		FROM subscription_mirrors m
		JOIN nodes n ON n.id = m.node_id
		WHERE m.id = ?`, id)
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
		clauses = append(clauses, "m.node_id = ?")
		args = append(args, *filter.NodeID)
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		clauses = append(clauses, "m.status = ?")
		args = append(args, st)
	}
	if filter.Enabled != nil {
		clauses = append(clauses, "m.enabled = ?")
		args = append(args, boolToInt(*filter.Enabled))
	}

	query := `
		SELECT ` + mirrorSelectColumns + `
		FROM subscription_mirrors m
		JOIN nodes n ON n.id = m.node_id`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY m.id ASC"

	rows, err := s.reader().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapDBError("list mirrors", err)
	}
	defer func() { _ = rows.Close() }()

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
	now := formatTime(nowUTC())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, mapDBError("update mirror begin tx", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateNodeProviderBindingTx(ctx, tx, "dns_provider_id", m.DNSProviderID, "dns"); err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE subscription_mirrors
		SET node_id = ?,
			domain = ?,
			listen_mode = ?,
			listen_port = ?,
			tls_mode = ?,
			cert_pem = ?,
			key_pem_enc = ?,
			cert_not_after = ?,
			cert_issuer = ?,
			cert_fingerprint = ?,
			acme_provider = ?,
			acme_email = ?,
			acme_dns_provider = ?,
			acme_dns_creds_enc = ?,
			acme_last_renew_at = ?,
			acme_last_error = ?,
			dns_provider_id = ?,
			dns_zone_id = ?,
			dns_zone_name = ?,
			auto_dns = ?,
			dns_proxied = ?,
			enabled = ?,
			status = ?,
			last_check_at = ?,
			last_latency_ms = ?,
			consecutive_failures = ?,
			last_error = ?,
			updated_at = ?
		WHERE id = ?`,
		m.NodeID, m.Domain, m.ListenMode, m.ListenPort, m.TLSMode,
		m.CertPEM, m.KeyPEMEnc, formatNullTime(m.CertNotAfter), m.CertIssuer, m.CertFingerprint,
		m.ACMEProvider, m.ACMEEmail, m.ACMEDNSProvider, m.ACMEDNSCredsEnc,
		formatNullTime(m.ACMELastRenewAt), m.ACMELastError,
		nullInt64(m.DNSProviderID), strings.TrimSpace(m.DNSZoneID), strings.TrimSpace(m.DNSZoneName), boolToInt(m.AutoDNS), boolToInt(m.DNSProxied),
		boolToInt(m.Enabled), m.Status, formatNullTime(m.LastCheckAt), m.LastLatencyMs, m.ConsecutiveFailures, m.LastError,
		now, m.ID,
	)
	if err != nil {
		return nil, mapDBError("update mirror", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, mapDBError("update mirror rows affected", err)
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return nil, mapDBError("update mirror commit", err)
	}
	return s.GetMirror(ctx, m.ID)
}

// UpdateMirrorRuntime updates healthcheck probe metrics and failure hysteresis state.
func (s *Store) UpdateMirrorRuntime(ctx context.Context, id int64, u MirrorRuntimeUpdate) error {
	if id <= 0 || strings.TrimSpace(u.Status) == "" {
		return fmt.Errorf("%w: invalid mirror runtime update", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE subscription_mirrors
		SET status = ?,
			last_check_at = ?,
			last_latency_ms = ?,
			consecutive_failures = ?,
			last_error = ?,
			updated_at = ?
		WHERE id = ?`,
		u.Status,
		formatNullTime(u.LastCheckAt),
		u.LastLatencyMs,
		u.ConsecutiveFailures,
		u.LastError,
		formatTime(nowUTC()),
		id,
	)
	if err != nil {
		return mapDBError("update mirror runtime", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return mapDBError("update mirror runtime rows affected", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteMirror removes a subscription mirror by ID.
func (s *Store) DeleteMirror(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: mirror id must be positive", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM subscription_mirrors WHERE id = ?`, id)
	if err != nil {
		return mapDBError("delete mirror", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return mapDBError("delete mirror rows affected", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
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

type mirrorScanner interface {
	Scan(dest ...any) error
}

func scanSubscriptionMirror(row mirrorScanner) (*SubscriptionMirror, error) {
	var (
		out             SubscriptionMirror
		nodeEnabled     int
		dnsProviderID   sql.NullInt64
		autoDNS         int
		dnsProxied      int
		enabled         int
		certNotAfter    sql.NullString
		acmeLastRenewAt sql.NullString
		lastCheckAt     sql.NullString
		createdRaw      string
		updatedRaw      string
	)
	err := row.Scan(
		&out.ID,
		&out.NodeID,
		&out.NodeName,
		&nodeEnabled,
		&out.NodeConnectionMode,
		&out.Domain,
		&out.ListenMode,
		&out.ListenPort,
		&out.TLSMode,
		&out.CertPEM,
		&out.KeyPEMEnc,
		&certNotAfter,
		&out.CertIssuer,
		&out.CertFingerprint,
		&out.ACMEProvider,
		&out.ACMEEmail,
		&out.ACMEDNSProvider,
		&out.ACMEDNSCredsEnc,
		&acmeLastRenewAt,
		&out.ACMELastError,
		&dnsProviderID,
		&out.DNSZoneID,
		&out.DNSZoneName,
		&autoDNS,
		&dnsProxied,
		&enabled,
		&out.Status,
		&lastCheckAt,
		&out.LastLatencyMs,
		&out.ConsecutiveFailures,
		&out.LastError,
		&createdRaw,
		&updatedRaw,
	)
	if err != nil {
		return nil, err
	}
	out.NodeEnabled = intToBool(nodeEnabled)
	out.DNSProviderID = ptrInt64(dnsProviderID)
	out.AutoDNS = intToBool(autoDNS)
	out.DNSProxied = intToBool(dnsProxied)
	out.Enabled = intToBool(enabled)

	if out.CertNotAfter, err = parseNullTime(certNotAfter); err != nil {
		return nil, err
	}
	if out.ACMELastRenewAt, err = parseNullTime(acmeLastRenewAt); err != nil {
		return nil, err
	}
	if out.LastCheckAt, err = parseNullTime(lastCheckAt); err != nil {
		return nil, err
	}
	if out.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if out.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &out, nil
}
