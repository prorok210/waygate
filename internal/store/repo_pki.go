package store

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PKIRevocationNotifyChannel is the PostgreSQL LISTEN/NOTIFY channel emitted on certificate revocations.
const PKIRevocationNotifyChannel = "waygate_pki_revocations"

// NormalizeCertSerialHex normalizes a certificate serial hex string (removing colons/spaces and
// lowercasing) and verifies it contains non-empty valid hexadecimal characters.
func NormalizeCertSerialHex(raw string) (string, error) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, ":", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.TrimPrefix(cleaned, "0x")
	cleaned = strings.TrimLeft(cleaned, "0")
	if cleaned == "" {
		return "", fmt.Errorf("%w: certificate serial hex is required", ErrInvalidInput)
	}
	if len(cleaned) > 64 {
		return "", fmt.Errorf("%w: certificate serial hex exceeds maximum length", ErrInvalidInput)
	}
	check := cleaned
	if len(check)%2 == 1 {
		check = "0" + check
	}
	if _, err := hex.DecodeString(check); err != nil {
		return "", fmt.Errorf("%w: invalid certificate serial hex", ErrInvalidInput)
	}
	return cleaned, nil
}

// RevokeCertSerial records a certificate serial number in revoked_cert_serials (idempotent upsert).
func (s *Store) RevokeCertSerial(ctx context.Context, entry *RevokedCertSerial) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if entry == nil {
		return fmt.Errorf("%w: revoked cert entry is required", ErrInvalidInput)
	}
	serial, err := NormalizeCertSerialHex(entry.SerialHex)
	if err != nil {
		return err
	}
	revokedBy := strings.TrimSpace(entry.RevokedBy)
	if revokedBy == "" {
		revokedBy = "system"
	}
	revokedAt := entry.RevokedAt
	if revokedAt.IsZero() {
		revokedAt = nowUTC()
	} else {
		revokedAt = utcTime(revokedAt)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO revoked_cert_serials(serial_hex, subject_cn, reason, revoked_by, revoked_at, expires_at)
		VALUES($1, $2, $3, $4, $5, $6)
		ON CONFLICT (serial_hex) DO UPDATE SET
			subject_cn = CASE WHEN EXCLUDED.subject_cn <> '' THEN EXCLUDED.subject_cn ELSE revoked_cert_serials.subject_cn END,
			reason     = CASE WHEN EXCLUDED.reason <> '' THEN EXCLUDED.reason ELSE revoked_cert_serials.reason END,
			revoked_by = EXCLUDED.revoked_by,
			revoked_at = EXCLUDED.revoked_at,
			expires_at = COALESCE(EXCLUDED.expires_at, revoked_cert_serials.expires_at)`,
		serial,
		strings.TrimSpace(entry.SubjectCN),
		strings.TrimSpace(entry.Reason),
		revokedBy,
		revokedAt,
		utcPtrTime(entry.ExpiresAt),
	)
	if err != nil {
		return mapDBError("store: revoke cert serial", err)
	}
	entry.SerialHex = serial
	entry.RevokedBy = revokedBy
	entry.RevokedAt = revokedAt
	_, _ = s.pool.Exec(ctx, `SELECT pg_notify(`+pkiRevocationChannelExpr+`, $1)`, serial)
	return nil
}

const pkiRevocationChannelExpr = `CASE WHEN current_schema() = 'public' THEN '` + PKIRevocationNotifyChannel + `' ELSE 'waygate_pki_rev_' || left(md5(current_schema()), 16) END`

// IsCertSerialRevoked reports whether serialHex is present in revoked_cert_serials.
func (s *Store) IsCertSerialRevoked(ctx context.Context, serialHex string) (bool, error) {
	if s == nil || s.pool == nil {
		return false, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	serial, err := NormalizeCertSerialHex(serialHex)
	if err != nil {
		return false, err
	}
	var one int
	err = s.pool.QueryRow(ctx, `SELECT 1 FROM revoked_cert_serials WHERE serial_hex = $1`, serial).Scan(&one)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, mapDBError("store: check revoked cert serial", err)
	}
	return true, nil
}

// ListRevokedCertSerials returns all revoked certificate serials ordered by most recently revoked.
func (s *Store) ListRevokedCertSerials(ctx context.Context) ([]RevokedCertSerial, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT serial_hex, subject_cn, reason, revoked_by, revoked_at, expires_at
		FROM revoked_cert_serials
		ORDER BY revoked_at DESC, serial_hex ASC`)
	if err != nil {
		return nil, mapDBError("store: list revoked cert serials", err)
	}
	defer rows.Close()

	out := make([]RevokedCertSerial, 0)
	for rows.Next() {
		var r RevokedCertSerial
		if err := rows.Scan(&r.SerialHex, &r.SubjectCN, &r.Reason, &r.RevokedBy, &r.RevokedAt, &r.ExpiresAt); err != nil {
			return nil, mapDBError("store: scan revoked cert serial", err)
		}
		r.RevokedAt = utcTime(r.RevokedAt)
		r.ExpiresAt = utcPtrTime(r.ExpiresAt)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("store: iterate revoked cert serials", err)
	}
	return out, nil
}

// WatchRevokedCertSerials listens on PostgreSQL LISTEN/NOTIFY channel waygate_pki_revocations
// and invokes onSerial for every newly revoked certificate serial until ctx is canceled.
func (s *Store) WatchRevokedCertSerials(ctx context.Context, onSerial func(serialHex string)) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if onSerial == nil {
		return nil
	}
	const reconnectBackoff = time.Second
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := s.listenRevocationsOnce(ctx, onSerial)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_ = err
		timer := time.NewTimer(reconnectBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Store) listenRevocationsOnce(ctx context.Context, onSerial func(serialHex string)) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer func() {
		// Close the underlying connection before releasing so pgxpool destroys it
		// instead of returning a LISTEN-subscribed session to the idle pool.
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = conn.Conn().Close(closeCtx)
		cancel()
		conn.Release()
	}()

	var channel string
	if err := conn.QueryRow(ctx, `SELECT `+pkiRevocationChannelExpr).Scan(&channel); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `LISTEN `+pgx.Identifier{channel}.Sanitize()); err != nil {
		return err
	}
	for {
		notif, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if notif == nil {
			continue
		}
		if serial, normErr := NormalizeCertSerialHex(notif.Payload); normErr == nil {
			onSerial(serial)
		}
	}
}
