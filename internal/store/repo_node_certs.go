package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrNodeCertSuperseded indicates a newer active certificate already exists for the node.
	ErrNodeCertSuperseded = errors.New("store: node certificate superseded by newer active certificate")
	// ErrNodeCertRevoked indicates the presented certificate serial has already been revoked.
	ErrNodeCertRevoked = errors.New("store: node certificate has been revoked")
)

// unknownCertIssuedAt is a non-dominating sentinel used when a caller records a certificate
// serial without knowing its X.509 NotBefore timestamp.
var unknownCertIssuedAt = time.Unix(0, 0).UTC()

// NodeCertificate represents a row in the node_certificates ledger tracking issued
// mTLS client certificate serials per node.
type NodeCertificate struct {
	SerialHex string
	NodeID    int64
	IssuedAt  time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

func recordNodeCertificateTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	rawSerial string,
	issuedAt time.Time,
	expiresAt time.Time,
) (NodeCertificate, error) {
	normSerial, err := NormalizeCertSerialHex(rawSerial)
	if err != nil {
		return NodeCertificate{}, err
	}
	if nodeID <= 0 {
		return NodeCertificate{}, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	if issuedAt.IsZero() {
		issuedAt = unknownCertIssuedAt
	} else {
		issuedAt = utcTime(issuedAt)
	}
	expiresAt = utcTime(expiresAt)

	var (
		existingNodeID int64
		existingIssued time.Time
		existingExp    time.Time
		existingRev    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT node_id, issued_at, expires_at, revoked_at
		FROM node_certificates
		WHERE serial_hex = $1
		FOR UPDATE`, normSerial).Scan(&existingNodeID, &existingIssued, &existingExp, &existingRev)
	if err == nil {
		if existingNodeID != nodeID {
			return NodeCertificate{}, fmt.Errorf("%w: certificate serial already belongs to another node", ErrConflict)
		}
		nextExp := utcTime(existingExp)
		if expiresAt.After(nextExp) {
			nextExp = expiresAt
			if _, updErr := tx.Exec(ctx, `
				UPDATE node_certificates SET expires_at = $1 WHERE serial_hex = $2`,
				nextExp, normSerial); updErr != nil {
				return NodeCertificate{}, mapDBError("store: update node certificate expiry", updErr)
			}
		}
		return NodeCertificate{
			SerialHex: normSerial,
			NodeID:    nodeID,
			IssuedAt:  utcTime(existingIssued),
			ExpiresAt: nextExp,
			RevokedAt: utcPtrTime(existingRev),
		}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return NodeCertificate{}, mapDBError("store: lookup node certificate", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO node_certificates(serial_hex, node_id, issued_at, expires_at, revoked_at)
		VALUES($1, $2, $3, $4, NULL)`,
		normSerial, nodeID, issuedAt, expiresAt); err != nil {
		return NodeCertificate{}, mapDBError("store: insert node certificate", err)
	}
	return NodeCertificate{
		SerialHex: normSerial,
		NodeID:    nodeID,
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
	}, nil
}

// GetNodeCertificate fetches a certificate ledger row by normalized serial hex.
func (s *Store) GetNodeCertificate(ctx context.Context, serialHex string) (*NodeCertificate, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	normSerial, err := NormalizeCertSerialHex(serialHex)
	if err != nil {
		return nil, err
	}
	var c NodeCertificate
	err = s.pool.QueryRow(ctx, `
		SELECT serial_hex, node_id, issued_at, expires_at, revoked_at
		FROM node_certificates
		WHERE serial_hex = $1`, normSerial).Scan(&c.SerialHex, &c.NodeID, &c.IssuedAt, &c.ExpiresAt, &c.RevokedAt)
	if err != nil {
		return nil, mapDBError("store: get node certificate", err)
	}
	c.IssuedAt = utcTime(c.IssuedAt)
	c.ExpiresAt = utcTime(c.ExpiresAt)
	c.RevokedAt = utcPtrTime(c.RevokedAt)
	return &c, nil
}

// ListNodeCertificates returns all certificate ledger entries for nodeID ordered newest first.
func (s *Store) ListNodeCertificates(ctx context.Context, nodeID int64) ([]NodeCertificate, error) {
	return s.listNodeCertificates(ctx, nodeID, false)
}

// ListActiveNodeCertificates returns all non-revoked certificate ledger entries for nodeID ordered newest first.
func (s *Store) ListActiveNodeCertificates(ctx context.Context, nodeID int64) ([]NodeCertificate, error) {
	return s.listNodeCertificates(ctx, nodeID, true)
}

func (s *Store) listNodeCertificates(ctx context.Context, nodeID int64, activeOnly bool) ([]NodeCertificate, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	query := `
		SELECT serial_hex, node_id, issued_at, expires_at, revoked_at
		FROM node_certificates
		WHERE node_id = $1`
	if activeOnly {
		query += ` AND revoked_at IS NULL`
	}
	query += ` ORDER BY expires_at DESC, issued_at DESC, serial_hex ASC`

	rows, err := s.pool.Query(ctx, query, nodeID)
	if err != nil {
		return nil, mapDBError("store: list node certificates", err)
	}
	defer rows.Close()

	out := make([]NodeCertificate, 0)
	for rows.Next() {
		var c NodeCertificate
		if err := rows.Scan(&c.SerialHex, &c.NodeID, &c.IssuedAt, &c.ExpiresAt, &c.RevokedAt); err != nil {
			return nil, mapDBError("store: scan node certificate", err)
		}
		c.IssuedAt = utcTime(c.IssuedAt)
		c.ExpiresAt = utcTime(c.ExpiresAt)
		c.RevokedAt = utcPtrTime(c.RevokedAt)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError("store: iterate node certificates", err)
	}
	return out, nil
}

type nodeCertQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func hasNewerActiveNodeCertificateTx(ctx context.Context, q nodeCertQuerier, nodeID int64, normSerial string) (bool, *NodeCertificate, error) {
	var curIssued, curExpires time.Time
	hasCurrent := true
	err := q.QueryRow(ctx, `
		SELECT issued_at, expires_at
		FROM node_certificates
		WHERE serial_hex = $1 AND node_id = $2`, normSerial, nodeID).Scan(&curIssued, &curExpires)
	if errors.Is(err, pgx.ErrNoRows) {
		hasCurrent = false
	} else if err != nil {
		return false, nil, mapDBError("store: lookup current node certificate", err)
	}

	var newer NodeCertificate
	if !hasCurrent {
		err = q.QueryRow(ctx, `
			SELECT serial_hex, node_id, issued_at, expires_at, revoked_at
			FROM node_certificates
			WHERE node_id = $1 AND revoked_at IS NULL AND serial_hex <> $2
			ORDER BY expires_at DESC, issued_at DESC, serial_hex ASC
			LIMIT 1`, nodeID, normSerial).Scan(&newer.SerialHex, &newer.NodeID, &newer.IssuedAt, &newer.ExpiresAt, &newer.RevokedAt)
	} else {
		err = q.QueryRow(ctx, `
			SELECT serial_hex, node_id, issued_at, expires_at, revoked_at
			FROM node_certificates
			WHERE node_id = $1
			  AND revoked_at IS NULL
			  AND serial_hex <> $2
			  AND (expires_at > $3 OR (expires_at = $3 AND issued_at > $4))
			ORDER BY expires_at DESC, issued_at DESC, serial_hex ASC
			LIMIT 1`, nodeID, normSerial, utcTime(curExpires), utcTime(curIssued)).Scan(
			&newer.SerialHex, &newer.NodeID, &newer.IssuedAt, &newer.ExpiresAt, &newer.RevokedAt,
		)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, mapDBError("store: check newer node certificate", err)
	}
	newer.IssuedAt = utcTime(newer.IssuedAt)
	newer.ExpiresAt = utcTime(newer.ExpiresAt)
	newer.RevokedAt = utcPtrTime(newer.RevokedAt)
	return true, &newer, nil
}

// HasNewerActiveNodeCertificate reports whether nodeID has another non-revoked certificate
// newer than currentSerialHex. If currentSerialHex is absent from node_certificates while
// another non-revoked certificate exists for nodeID, it fails closed and returns true.
func (s *Store) HasNewerActiveNodeCertificate(ctx context.Context, nodeID int64, currentSerialHex string) (bool, *NodeCertificate, error) {
	if s == nil || s.pool == nil {
		return false, nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return false, nil, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	normSerial, err := NormalizeCertSerialHex(currentSerialHex)
	if err != nil {
		return false, nil, err
	}
	return hasNewerActiveNodeCertificateTx(ctx, s.pool, nodeID, normSerial)
}

func verifyRenewPrevCertTx(ctx context.Context, tx pgx.Tx, nodeID int64, normPrev string) error {
	var revOne int
	err := tx.QueryRow(ctx, `SELECT 1 FROM revoked_cert_serials WHERE serial_hex = $1`, normPrev).Scan(&revOne)
	if err == nil {
		return ErrNodeCertRevoked
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return mapDBError("store: check previous cert revoked in renew tx", err)
	}

	var (
		existingNodeID int64
		existingRev    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT node_id, revoked_at FROM node_certificates WHERE serial_hex = $1 FOR UPDATE`, normPrev).Scan(&existingNodeID, &existingRev)
	if err == nil {
		if existingNodeID != nodeID {
			return fmt.Errorf("%w: certificate serial belongs to another node", ErrConflict)
		}
		if existingRev != nil {
			return ErrNodeCertRevoked
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return mapDBError("store: load previous cert in renew tx", err)
	}

	hasNewer, _, err := hasNewerActiveNodeCertificateTx(ctx, tx, nodeID, normPrev)
	if err != nil {
		return err
	}
	if hasNewer {
		return ErrNodeCertSuperseded
	}
	return nil
}

// RecordRenewedNodeCert atomically validates that prevSerialHex is still eligible (owned by
// nodeID, unrevoked, and not superseded by any newer active cert) under a node row lock before
// recording newSerialHex in node_certificates and advancing nodes.last_cert_*.
func (s *Store) RecordRenewedNodeCert(
	ctx context.Context,
	nodeID int64,
	prevSerialHex, newSerialHex string,
	issuedAt, expiresAt time.Time,
) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	if expiresAt.IsZero() {
		return fmt.Errorf("%w: certificate expires_at is required", ErrInvalidInput)
	}
	normPrev, err := NormalizeCertSerialHex(prevSerialHex)
	if err != nil {
		return err
	}
	normNew, err := NormalizeCertSerialHex(newSerialHex)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin record renewed node cert tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var (
		curSerial string
		curExp    *time.Time
	)
	if err := tx.QueryRow(ctx, `
		SELECT last_cert_serial_hex, last_cert_expires_at
		FROM nodes WHERE id = $1 FOR UPDATE`, nodeID).Scan(&curSerial, &curExp); err != nil {
		return mapDBError("store: lock node for cert renewal", err)
	}
	if err := verifyRenewPrevCertTx(ctx, tx, nodeID, normPrev); err != nil {
		return err
	}
	expUTC := utcTime(expiresAt)
	if err := upsertNodeCertMetadataTx(ctx, tx, nodeID, curSerial, curExp, normNew, issuedAt, &expUTC); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit record renewed node cert tx: %w", err)
	}
	committed = true
	return nil
}

func upsertNodeCertMetadataTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	currentSerial string,
	currentExp *time.Time,
	normSerial string,
	issuedAt time.Time,
	expiresAt *time.Time,
) error {
	var (
		hasCertRec bool
		certRec    NodeCertificate
	)
	if expiresAt == nil {
		if strings.TrimSpace(currentSerial) == "" {
			return fmt.Errorf("%w: certificate expires_at is required for new node certificate", ErrInvalidInput)
		}
		return nil
	}
	exp := utcTime(*expiresAt)
	rec, err := recordNodeCertificateTx(ctx, tx, nodeID, normSerial, issuedAt, exp)
	if err != nil {
		return err
	}
	hasCertRec = true
	certRec = rec

	shouldAdvance, nextExp := shouldAdvanceNodeCert(ctx, tx, nodeID, currentSerial, currentExp, normSerial, expiresAt, hasCertRec, certRec)
	if !shouldAdvance {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE nodes
		SET last_cert_serial_hex = $1,
		    last_cert_expires_at = $2,
		    updated_at = $3
		WHERE id = $4`,
		normSerial, utcPtrTime(nextExp), nowUTC(), nodeID); err != nil {
		return mapDBError("store: update node cert metadata", err)
	}
	return nil
}

func shouldAdvanceNodeCert(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	currentSerial string,
	currentExp *time.Time,
	normSerial string,
	expiresAt *time.Time,
	hasCertRec bool,
	certRec NodeCertificate,
) (bool, *time.Time) {
	if strings.TrimSpace(currentSerial) == "" {
		return true, utcPtrTime(expiresAt)
	}
	if strings.EqualFold(currentSerial, normSerial) {
		if expiresAt == nil {
			return false, currentExp
		}
		exp := utcTime(*expiresAt)
		if currentExp == nil || exp.After(utcTime(*currentExp)) {
			return true, &exp
		}
		return false, currentExp
	}
	if expiresAt == nil {
		return false, currentExp
	}
	exp := utcTime(*expiresAt)
	if currentExp == nil || exp.After(utcTime(*currentExp)) {
		return true, &exp
	}
	if exp.Before(utcTime(*currentExp)) || !hasCertRec {
		return false, currentExp
	}
	// Equal expires_at: only advance when the incoming cert has a strictly newer issued_at.
	var curIssued time.Time
	normCurrent, err := NormalizeCertSerialHex(currentSerial)
	if err != nil {
		return false, currentExp
	}
	err = tx.QueryRow(ctx, `
		SELECT issued_at FROM node_certificates WHERE serial_hex = $1 AND node_id = $2`,
		normCurrent, nodeID).Scan(&curIssued)
	if err == nil && certRec.IssuedAt.After(utcTime(curIssued)) {
		return true, &exp
	}
	return false, currentExp
}

func revokedCertUpsertSQL(preserveExisting bool) string {
	if preserveExisting {
		return `
			INSERT INTO revoked_cert_serials(serial_hex, subject_cn, reason, revoked_by, revoked_at, expires_at)
			VALUES($1, $2, $3, $4, $5, $6)
			ON CONFLICT (serial_hex) DO UPDATE SET
				subject_cn = CASE WHEN revoked_cert_serials.subject_cn <> '' THEN revoked_cert_serials.subject_cn ELSE EXCLUDED.subject_cn END,
				reason     = CASE WHEN revoked_cert_serials.reason <> '' THEN revoked_cert_serials.reason ELSE EXCLUDED.reason END,
				expires_at = COALESCE(revoked_cert_serials.expires_at, EXCLUDED.expires_at)`
	}
	return `
		INSERT INTO revoked_cert_serials(serial_hex, subject_cn, reason, revoked_by, revoked_at, expires_at)
		VALUES($1, $2, $3, $4, $5, $6)
		ON CONFLICT (serial_hex) DO UPDATE SET
			subject_cn = CASE WHEN EXCLUDED.subject_cn <> '' THEN EXCLUDED.subject_cn ELSE revoked_cert_serials.subject_cn END,
			reason     = CASE WHEN EXCLUDED.reason <> '' THEN EXCLUDED.reason ELSE revoked_cert_serials.reason END,
			revoked_by = EXCLUDED.revoked_by,
			revoked_at = EXCLUDED.revoked_at,
			expires_at = COALESCE(EXCLUDED.expires_at, revoked_cert_serials.expires_at)`
}

func execRevokeSerialEntryTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	entry *RevokedCertSerial,
	revokedAt time.Time,
	preserveExisting bool,
) error {
	serial, err := NormalizeCertSerialHex(entry.SerialHex)
	if err != nil {
		return err
	}
	if nodeID > 0 {
		var existingNodeID int64
		lookupErr := tx.QueryRow(ctx, `
			SELECT node_id FROM node_certificates WHERE serial_hex = $1 FOR UPDATE`, serial).Scan(&existingNodeID)
		if lookupErr == nil && existingNodeID != nodeID {
			return fmt.Errorf("%w: certificate serial belongs to another node", ErrConflict)
		}
		if lookupErr != nil && !errors.Is(lookupErr, pgx.ErrNoRows) {
			return mapDBError("store: verify node certificate ownership", lookupErr)
		}
	}
	revokedBy := strings.TrimSpace(entry.RevokedBy)
	if revokedBy == "" {
		revokedBy = "system"
	}
	ts := entry.RevokedAt
	if ts.IsZero() {
		ts = revokedAt
	} else {
		ts = utcTime(ts)
	}
	if _, err := tx.Exec(ctx, revokedCertUpsertSQL(preserveExisting),
		serial,
		strings.TrimSpace(entry.SubjectCN),
		strings.TrimSpace(entry.Reason),
		revokedBy,
		ts,
		utcPtrTime(entry.ExpiresAt),
	); err != nil {
		return mapDBError("store: revoke cert serial in ledger", err)
	}
	if nodeID > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE node_certificates
			SET revoked_at = COALESCE(revoked_at, $1)
			WHERE serial_hex = $2 AND node_id = $3`, ts, serial, nodeID); err != nil {
			return mapDBError("store: mark node certificate revoked", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE node_certificates
			SET revoked_at = COALESCE(revoked_at, $1)
			WHERE serial_hex = $2`, ts, serial); err != nil {
			return mapDBError("store: mark certificate revoked", err)
		}
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify(`+pkiRevocationChannelExpr+`, $1)`, serial); err != nil {
		return mapDBError("store: notify cert revocation", err)
	}
	entry.SerialHex = serial
	entry.RevokedBy = revokedBy
	entry.RevokedAt = ts
	return nil
}

func revokeSerialListTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	serials []RevokedCertSerial,
	revokedAt time.Time,
	preserveExisting bool,
) error {
	for i := range serials {
		if err := execRevokeSerialEntryTx(ctx, tx, nodeID, &serials[i], revokedAt, preserveExisting); err != nil {
			return err
		}
	}
	return nil
}

// RevokeNodeCertSerial revokes a single certificate serial scoped to nodeID, returning ErrConflict
// if serial_hex is recorded in node_certificates under a different node.
func (s *Store) RevokeNodeCertSerial(ctx context.Context, nodeID int64, entry *RevokedCertSerial) error {
	if entry == nil {
		return fmt.Errorf("%w: revoked cert entry is required", ErrInvalidInput)
	}
	revokedAt, err := validateNodeCertCallArgs(s, nodeID, entry.RevokedAt)
	if err != nil {
		return err
	}
	if _, err := NormalizeCertSerialHex(entry.SerialHex); err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin revoke node cert serial tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	entries := []RevokedCertSerial{*entry}
	if err := revokeSerialListTx(ctx, tx, nodeID, entries, revokedAt, false); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit revoke node cert serial tx: %w", err)
	}
	committed = true
	entry.SerialHex = entries[0].SerialHex
	entry.RevokedBy = entries[0].RevokedBy
	entry.RevokedAt = entries[0].RevokedAt
	return nil
}

func recordInitialNodeCertTx(ctx context.Context, tx pgx.Tx, nodeID int64, node *Node) error {
	if node == nil || node.LastCertSerialHex == "" || node.LastCertExpiresAt == nil {
		return nil
	}
	_, err := recordNodeCertificateTx(ctx, tx, nodeID, node.LastCertSerialHex, node.CreatedAt, *node.LastCertExpiresAt)
	return err
}

func validateNodeCertCallArgs(s *Store, nodeID int64, revokedAt time.Time) (time.Time, error) {
	if s == nil || s.pool == nil {
		return time.Time{}, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if nodeID <= 0 {
		return time.Time{}, fmt.Errorf("%w: node_id must be > 0", ErrInvalidInput)
	}
	if revokedAt.IsZero() {
		return nowUTC(), nil
	}
	return utcTime(revokedAt), nil
}

func collectOlderActiveCertsTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	subjectCN, normSerial string,
	curIssued, curExpires time.Time,
	revokedAt time.Time,
) ([]RevokedCertSerial, []string, error) {
	// Abort if any other non-revoked cert for this node is newer (prevents an old cert
	// reconnecting out of order from revoking a freshly renewed certificate).
	var newerExists int
	err := tx.QueryRow(ctx, `
		SELECT 1
		FROM node_certificates
		WHERE node_id = $1
		  AND revoked_at IS NULL
		  AND serial_hex <> $2
		  AND (expires_at > $3 OR (expires_at = $3 AND issued_at > $4))
		LIMIT 1`, nodeID, normSerial, utcTime(curExpires), utcTime(curIssued)).Scan(&newerExists)
	if err == nil {
		return nil, nil, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, mapDBError("store: check newer certs in supersede tx", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT serial_hex, expires_at
		FROM node_certificates
		WHERE node_id = $1 AND revoked_at IS NULL AND serial_hex <> $2
		ORDER BY issued_at ASC, serial_hex ASC`, nodeID, normSerial)
	if err != nil {
		return nil, nil, mapDBError("store: select older active node certs", err)
	}
	defer rows.Close()

	var (
		toRevoke []RevokedCertSerial
		serials  []string
		reason   = "superseded by certificate " + normSerial
	)
	for rows.Next() {
		var (
			serial string
			exp    time.Time
		)
		if scanErr := rows.Scan(&serial, &exp); scanErr != nil {
			return nil, nil, mapDBError("store: scan older active node cert", scanErr)
		}
		expUTC := utcTime(exp)
		toRevoke = append(toRevoke, RevokedCertSerial{
			SerialHex: serial,
			SubjectCN: strings.TrimSpace(subjectCN),
			Reason:    reason,
			RevokedBy: "system",
			RevokedAt: revokedAt,
			ExpiresAt: &expUTC,
		})
		serials = append(serials, serial)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, mapDBError("store: iterate older active node certs", err)
	}
	return toRevoke, serials, nil
}

// RevokeOlderActiveNodeCertificates automatically revokes all older non-revoked certificates
// for nodeID once the node connects using its newest active certificate (currentSerialHex).
// If currentSerialHex is unknown, already revoked, or superseded by a newer active certificate,
// it performs no revocations and returns nil, nil.
func (s *Store) RevokeOlderActiveNodeCertificates(
	ctx context.Context,
	nodeID int64,
	subjectCN string,
	currentSerialHex string,
	revokedAt time.Time,
) ([]string, error) {
	revokedAt, err := validateNodeCertCallArgs(s, nodeID, revokedAt)
	if err != nil {
		return nil, err
	}
	normSerial, err := NormalizeCertSerialHex(currentSerialHex)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: begin revoke older certs tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var lockedNodeID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM nodes WHERE id = $1 FOR UPDATE`, nodeID).Scan(&lockedNodeID); err != nil {
		return nil, mapDBError("store: lock node for cert supersede", err)
	}

	var curIssued, curExpires time.Time
	err = tx.QueryRow(ctx, `
		SELECT issued_at, expires_at
		FROM node_certificates
		WHERE serial_hex = $1 AND node_id = $2 AND revoked_at IS NULL`,
		normSerial, nodeID).Scan(&curIssued, &curExpires)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapDBError("store: load current node cert in supersede tx", err)
	}

	toRevoke, serials, err := collectOlderActiveCertsTx(ctx, tx, nodeID, subjectCN, normSerial, curIssued, curExpires, revokedAt)
	if err != nil || len(toRevoke) == 0 {
		return nil, err
	}
	if err := revokeSerialListTx(ctx, tx, nodeID, toRevoke, revokedAt, true); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("store: commit revoke older certs tx: %w", err)
	}
	committed = true
	return serials, nil
}

func collectActiveNodeCertsForRevokeTx(
	ctx context.Context,
	tx pgx.Tx,
	nodeID int64,
	subjectCN, reason, revokedBy string,
	revokedAt time.Time,
) ([]RevokedCertSerial, []string, map[string]struct{}, error) {
	rows, err := tx.Query(ctx, `
		SELECT serial_hex, expires_at
		FROM node_certificates
		WHERE node_id = $1 AND revoked_at IS NULL
		ORDER BY issued_at DESC, expires_at DESC, serial_hex ASC`, nodeID)
	if err != nil {
		return nil, nil, nil, mapDBError("store: list active node certs for revoke", err)
	}
	defer rows.Close()

	seen := make(map[string]struct{})
	var entries []RevokedCertSerial
	var serials []string
	for rows.Next() {
		var (
			serial string
			exp    time.Time
		)
		if scanErr := rows.Scan(&serial, &exp); scanErr != nil {
			return nil, nil, nil, mapDBError("store: scan active node cert for revoke", scanErr)
		}
		norm, normErr := NormalizeCertSerialHex(serial)
		if normErr != nil {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		expUTC := utcTime(exp)
		entries = append(entries, RevokedCertSerial{
			SerialHex: norm,
			SubjectCN: strings.TrimSpace(subjectCN),
			Reason:    strings.TrimSpace(reason),
			RevokedBy: revokedBy,
			RevokedAt: revokedAt,
			ExpiresAt: &expUTC,
		})
		serials = append(serials, norm)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, mapDBError("store: iterate active node certs for revoke", err)
	}
	return entries, serials, seen, nil
}

func appendExtraRevokeSerials(
	entries []RevokedCertSerial,
	serials []string,
	seen map[string]struct{},
	subjectCN, reason, revokedBy string,
	revokedAt time.Time,
	extraSerials []string,
) ([]RevokedCertSerial, []string, error) {
	for _, raw := range extraSerials {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		norm, err := NormalizeCertSerialHex(raw)
		if err != nil {
			return nil, nil, err
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		entries = append(entries, RevokedCertSerial{
			SerialHex: norm,
			SubjectCN: strings.TrimSpace(subjectCN),
			Reason:    strings.TrimSpace(reason),
			RevokedBy: revokedBy,
			RevokedAt: revokedAt,
		})
		serials = append(serials, norm)
	}
	return entries, serials, nil
}

// RevokeAllNodeCertificates revokes all non-revoked certificates recorded in node_certificates
// for nodeID together with any additional fallback serials (e.g. active tunnel peer cert or
// local direct-mode cert file not yet recorded in the ledger), atomically updating
// node_certificates, revoked_cert_serials, and emitting PG NOTIFY for each serial.
func (s *Store) RevokeAllNodeCertificates(
	ctx context.Context,
	nodeID int64,
	subjectCN string,
	reason string,
	revokedBy string,
	revokedAt time.Time,
	extraSerials ...string,
) ([]string, error) {
	revokedAt, err := validateNodeCertCallArgs(s, nodeID, revokedAt)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: begin revoke all node certs tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var lockedNodeID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM nodes WHERE id = $1 FOR UPDATE`, nodeID).Scan(&lockedNodeID); err != nil {
		return nil, mapDBError("store: lock node for revoke all certs", err)
	}

	entries, serials, seen, err := collectActiveNodeCertsForRevokeTx(ctx, tx, nodeID, subjectCN, reason, revokedBy, revokedAt)
	if err != nil {
		return nil, err
	}
	entries, serials, err = appendExtraRevokeSerials(entries, serials, seen, subjectCN, reason, revokedBy, revokedAt, extraSerials)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	if err := revokeSerialListTx(ctx, tx, nodeID, entries, revokedAt, true); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("store: commit revoke all node certs tx: %w", err)
	}
	committed = true
	return serials, nil
}
