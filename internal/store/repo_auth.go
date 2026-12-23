package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// CreateAdmin inserts a new admin record with a canonically lowercased username.
func (s *Store) CreateAdmin(ctx context.Context, a *Admin) error {
	if a == nil {
		return fmt.Errorf("%w: admin username and password_hash are required", ErrInvalidInput)
	}
	a.Username = strings.ToLower(strings.TrimSpace(a.Username))
	if a.Username == "" || a.PasswordHash == "" {
		return fmt.Errorf("%w: admin username and password_hash are required", ErrInvalidInput)
	}
	role := strings.ToLower(strings.TrimSpace(a.Role))
	if role == "" {
		role = AdminRoleOwner
	}
	if !ValidAdminRole(role) {
		return fmt.Errorf("%w: unsupported admin role %q", ErrInvalidInput, a.Role)
	}
	a.Role = role

	now := nowUTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	} else {
		a.CreatedAt = utcTime(a.CreatedAt)
	}
	if a.UpdatedAt.IsZero() {
		a.UpdatedAt = a.CreatedAt
	} else {
		a.UpdatedAt = utcTime(a.UpdatedAt)
	}
	if a.RecoveryHashesJSON == "" {
		a.RecoveryHashesJSON = "[]"
	}

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO admins(
			username, role, password_hash, totp_secret_enc, totp_enabled,
			recovery_hashes_json, created_at, updated_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		a.Username,
		a.Role,
		a.PasswordHash,
		a.TOTPSecretEnc,
		a.TOTPEnabled,
		a.RecoveryHashesJSON,
		a.CreatedAt,
		a.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create admin", err)
	}
	a.ID = id
	a.TOTPLastStep = -1
	return nil
}

func scanAdmin(scanner pgx.Row) (*Admin, error) {
	var a Admin
	if err := scanner.Scan(
		&a.ID, &a.Username, &a.Role, &a.PasswordHash, &a.TOTPSecretEnc, &a.TOTPEnabled,
		&a.TOTPLastStep, &a.RecoveryHashesJSON, &a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return nil, err
	}
	a.CreatedAt = utcTime(a.CreatedAt)
	a.UpdatedAt = utcTime(a.UpdatedAt)
	return &a, nil
}

// GetAdminByID fetches an admin by primary key.
func (s *Store) GetAdminByID(ctx context.Context, id int64) (*Admin, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, username, role, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins WHERE id = $1`, id)
	a, err := scanAdmin(row)
	if err != nil {
		return nil, mapDBError("store: get admin by id", err)
	}
	return a, nil
}

// GetAdminByUsername fetches an admin by unique username (case-insensitive).
func (s *Store) GetAdminByUsername(ctx context.Context, username string) (*Admin, error) {
	clean := strings.TrimSpace(username)
	row := s.pool.QueryRow(ctx, `
		SELECT id, username, role, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins WHERE LOWER(username) = LOWER($1)`, clean)
	a, err := scanAdmin(row)
	if err != nil {
		return nil, mapDBError("store: get admin by username", err)
	}
	return a, nil
}

// ListAdmins returns all admins ordered by ID ascending.
func (s *Store) ListAdmins(ctx context.Context) ([]Admin, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, username, role, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins ORDER BY id ASC`)
	if err != nil {
		return nil, mapDBError("store: list admins", err)
	}
	defer rows.Close()

	var out []Admin
	for rows.Next() {
		a, err := scanAdmin(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan admin: %w", err)
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate admins: %w", err)
	}
	return out, nil
}

// UpdateAdminPassword updates an admin's password hash and updated_at timestamp.
func (s *Store) UpdateAdminPassword(ctx context.Context, id int64, passwordHash string) error {
	if passwordHash == "" {
		return fmt.Errorf("%w: password_hash must not be empty", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE admins SET password_hash = $1, updated_at = $2 WHERE id = $3`,
		passwordHash, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update admin password", err)
	}
	return requireAffected(tag)
}

func prepareRotatedSession(adminID int64, newSess *Session) (createdAt, lastSeenAt time.Time, err error) {
	if newSess == nil {
		return time.Time{}, time.Time{}, nil
	}
	if newSess.AdminID != adminID {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: new session admin_id must match admin_id", ErrInvalidInput)
	}
	if newSess.TokenHash == "" || newSess.CSRFToken == "" || newSess.ExpiresAt.IsZero() {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: session token_hash, csrf_token, and expires_at are required", ErrInvalidInput)
	}
	createdAt = newSess.CreatedAt
	if createdAt.IsZero() {
		createdAt = nowUTC()
	} else {
		createdAt = utcTime(createdAt)
	}
	lastSeenAt = newSess.LastSeenAt
	if lastSeenAt.IsZero() {
		lastSeenAt = createdAt
	} else {
		lastSeenAt = utcTime(lastSeenAt)
	}
	return createdAt, lastSeenAt, nil
}

func insertSessionTx(ctx context.Context, tx pgx.Tx, sess *Session, createdAt, lastSeenAt time.Time) (int64, error) {
	var id int64
	stepUpExp := utcPtrTime(sess.StepUpExpiresAt)
	err := tx.QueryRow(ctx, `
		INSERT INTO sessions(
			admin_id, token_hash, csrf_token, user_agent, expires_at, step_up_expires_at, last_seen_at, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		sess.AdminID,
		sess.TokenHash,
		sess.CSRFToken,
		sess.UserAgent,
		utcTime(sess.ExpiresAt),
		stepUpExp,
		lastSeenAt,
		createdAt,
	).Scan(&id)
	if err != nil {
		return 0, mapDBError("store: insert rotated session", err)
	}
	sess.StepUpExpiresAt = stepUpExp
	return id, nil
}

// ChangeAdminPasswordAndRotateSession atomically updates an admin's password hash,
// revokes all existing sessions for that admin, and optionally inserts a fresh session
// within a single PostgreSQL transaction.
func (s *Store) ChangeAdminPasswordAndRotateSession(ctx context.Context, adminID int64, passwordHash string, newSess *Session) error {
	if adminID <= 0 || passwordHash == "" {
		return fmt.Errorf("%w: admin id and password_hash are required", ErrInvalidInput)
	}
	createdAt, lastSeenAt, err := prepareRotatedSession(adminID, newSess)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin change admin password tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE admins SET password_hash = $1, updated_at = $2 WHERE id = $3`,
		passwordHash, nowUTC(), adminID)
	if err != nil {
		return mapDBError("store: change admin password", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE admin_id = $1`, adminID); err != nil {
		return mapDBError("store: delete admin sessions in password rotate tx", err)
	}

	var newSessID int64
	if newSess != nil {
		newSessID, err = insertSessionTx(ctx, tx, newSess, createdAt, lastSeenAt)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit change admin password tx: %w", err)
	}
	committed = true
	if newSess != nil {
		newSess.ID = newSessID
		newSess.CreatedAt = createdAt
		newSess.LastSeenAt = lastSeenAt
		newSess.ExpiresAt = utcTime(newSess.ExpiresAt)
	}
	return nil
}

// UpdateAdminTOTP updates an admin's encrypted TOTP secret, enabled flag, and recovery code hashes.
// When enabled is false (new setup or TOTP disable), totp_last_step is reset to -1 so fresh
// enrollment with a new secret is never blocked by an older secret's time-step watermark.
func (s *Store) UpdateAdminTOTP(ctx context.Context, id int64, secretEnc string, enabled bool, recoveryHashesJSON string) error {
	if recoveryHashesJSON == "" {
		recoveryHashesJSON = "[]"
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE admins
		SET totp_secret_enc = $1,
		    totp_enabled = $2,
		    recovery_hashes_json = $3,
		    totp_last_step = CASE WHEN NOT $2 THEN -1 ELSE totp_last_step END,
		    updated_at = $4
		WHERE id = $5`,
		secretEnc, enabled, recoveryHashesJSON, nowUTC(), id)
	if err != nil {
		return mapDBError("store: update admin totp", err)
	}
	return requireAffected(tag)
}

// UpdateAdminTOTPAndRotateSession atomically updates an admin's encrypted TOTP secret,
// enabled flag, recovery code hashes, and optional TOTP replay watermark, revokes all
// existing sessions for that admin, and optionally inserts a fresh session inside a
// single PostgreSQL transaction. Returns the number of revoked prior sessions.
func (s *Store) UpdateAdminTOTPAndRotateSession(
	ctx context.Context,
	adminID int64,
	secretEnc string,
	enabled bool,
	recoveryHashesJSON string,
	totpLastStep *int64,
	newSess *Session,
) (int64, error) {
	if adminID <= 0 {
		return 0, fmt.Errorf("%w: admin id must be > 0", ErrInvalidInput)
	}
	if totpLastStep != nil && *totpLastStep < 0 {
		return 0, fmt.Errorf("%w: totp_last_step must be >= 0", ErrInvalidInput)
	}
	if recoveryHashesJSON == "" {
		recoveryHashesJSON = "[]"
	}
	createdAt, lastSeenAt, err := prepareRotatedSession(adminID, newSess)
	if err != nil {
		return 0, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("store: begin update admin totp tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	tag, err := tx.Exec(ctx, `
		UPDATE admins
		SET totp_secret_enc = $1,
		    totp_enabled = $2,
		    recovery_hashes_json = $3,
		    totp_last_step = CASE
		        WHEN NOT $2 THEN -1
		        WHEN $4::bigint IS NOT NULL THEN GREATEST(totp_last_step, $4::bigint)
		        ELSE totp_last_step
		    END,
		    updated_at = $5
		WHERE id = $6`,
		secretEnc, enabled, recoveryHashesJSON, totpLastStep, nowUTC(), adminID)
	if err != nil {
		return 0, mapDBError("store: update admin totp in rotate tx", err)
	}
	if err := requireAffected(tag); err != nil {
		return 0, err
	}
	delTag, err := tx.Exec(ctx, `DELETE FROM sessions WHERE admin_id = $1`, adminID)
	if err != nil {
		return 0, mapDBError("store: delete admin sessions in totp rotate tx", err)
	}
	revoked := delTag.RowsAffected()

	var newSessID int64
	if newSess != nil {
		newSessID, err = insertSessionTx(ctx, tx, newSess, createdAt, lastSeenAt)
		if err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("store: commit update admin totp tx: %w", err)
	}
	committed = true
	if newSess != nil {
		newSess.ID = newSessID
		newSess.CreatedAt = createdAt
		newSess.LastSeenAt = lastSeenAt
		newSess.ExpiresAt = utcTime(newSess.ExpiresAt)
	}
	return revoked, nil
}

// AdvanceAdminTOTPLastStep atomically advances an admin's last accepted TOTP time step
// iff step is strictly greater than the persisted totp_last_step. It returns true when
// the step advanced (rowsAffected == 1) and false on replay or unknown admin.
func (s *Store) AdvanceAdminTOTPLastStep(ctx context.Context, adminID, step int64) (bool, error) {
	if adminID <= 0 || step < 0 {
		return false, fmt.Errorf("%w: admin id must be > 0 and step must be >= 0", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE admins
		SET totp_last_step = $1, updated_at = $2
		WHERE id = $3 AND totp_last_step < $1`,
		step, nowUTC(), adminID)
	if err != nil {
		return false, mapDBError("store: advance admin totp last step", err)
	}
	return tag.RowsAffected() == 1, nil
}

// DeleteAdmin deletes an admin by ID (cascading to sessions).
func (s *Store) DeleteAdmin(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM admins WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete admin", err)
	}
	return requireAffected(tag)
}

type lockedAdminSummary struct {
	total      int
	ownerCount int
	targetRole string
	found      bool
}

func lockAdminsForInvariant(ctx context.Context, tx pgx.Tx, targetID int64) (lockedAdminSummary, error) {
	rows, err := tx.Query(ctx, `SELECT id, role FROM admins ORDER BY id ASC FOR UPDATE`)
	if err != nil {
		return lockedAdminSummary{}, mapDBError("store: lock admins", err)
	}
	defer rows.Close()

	var summary lockedAdminSummary
	for rows.Next() {
		var rowID int64
		var rowRole string
		if err := rows.Scan(&rowID, &rowRole); err != nil {
			return lockedAdminSummary{}, fmt.Errorf("store: scan locked admin row: %w", err)
		}
		summary.total++
		if rowRole == AdminRoleOwner {
			summary.ownerCount++
		}
		if rowID == targetID {
			summary.found = true
			summary.targetRole = rowRole
		}
	}
	if err := rows.Err(); err != nil {
		return lockedAdminSummary{}, fmt.Errorf("store: iterate locked admins: %w", err)
	}
	return summary, nil
}

// DeleteAdminIfNotLast atomically deletes an admin by ID iff more than one admin exists
// and deleting id does not remove the sole remaining owner, returning ErrNotFound when id
// does not exist, ErrLastAdmin when COUNT(*) <= 1, or ErrLastOwner when removing the sole owner.
func (s *Store) DeleteAdminIfNotLast(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: admin id must be > 0", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin delete admin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	// Lock all admin rows in deterministic ID order so concurrent deletes/demotions cannot
	// simultaneously observe count >= 2 and remove the last remaining admin or owner.
	summary, err := lockAdminsForInvariant(ctx, tx, id)
	if err != nil {
		return err
	}
	if !summary.found {
		return ErrNotFound
	}
	if summary.total <= 1 {
		return ErrLastAdmin
	}
	if summary.targetRole == AdminRoleOwner && summary.ownerCount <= 1 {
		return ErrLastOwner
	}

	tag, err := tx.Exec(ctx, `DELETE FROM admins WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete admin", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit delete admin tx: %w", err)
	}
	committed = true
	return nil
}

// UpdateAdminRole atomically updates an admin's RBAC role while preserving the last-owner invariant.
// Returns the previous role on success, ErrNotFound when id does not exist, or ErrLastOwner when
// demoting the sole remaining owner account.
func (s *Store) UpdateAdminRole(ctx context.Context, id int64, role string) (string, error) {
	if id <= 0 {
		return "", fmt.Errorf("%w: admin id must be > 0", ErrInvalidInput)
	}
	normRole := strings.ToLower(strings.TrimSpace(role))
	if !ValidAdminRole(normRole) {
		return "", fmt.Errorf("%w: unsupported admin role %q", ErrInvalidInput, role)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("store: begin update admin role tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	summary, err := lockAdminsForInvariant(ctx, tx, id)
	if err != nil {
		return "", err
	}
	if !summary.found {
		return "", ErrNotFound
	}
	if summary.targetRole == AdminRoleOwner && normRole != AdminRoleOwner && summary.ownerCount <= 1 {
		return "", ErrLastOwner
	}

	tag, err := tx.Exec(ctx, `UPDATE admins SET role = $1, updated_at = $2 WHERE id = $3`, normRole, nowUTC(), id)
	if err != nil {
		return "", mapDBError("store: update admin role", err)
	}
	if err := requireAffected(tag); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("store: commit update admin role tx: %w", err)
	}
	committed = true
	return summary.targetRole, nil
}

// CreateSession inserts a new admin session.
func (s *Store) CreateSession(ctx context.Context, sess *Session) error {
	if sess == nil || sess.AdminID <= 0 || sess.TokenHash == "" || sess.CSRFToken == "" {
		return fmt.Errorf("%w: session admin_id, token_hash, and csrf_token are required", ErrInvalidInput)
	}
	now := nowUTC()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	} else {
		sess.CreatedAt = utcTime(sess.CreatedAt)
	}
	if sess.LastSeenAt.IsZero() {
		sess.LastSeenAt = sess.CreatedAt
	} else {
		sess.LastSeenAt = utcTime(sess.LastSeenAt)
	}
	if sess.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: session expires_at is required", ErrInvalidInput)
	}
	sess.ExpiresAt = utcTime(sess.ExpiresAt)
	sess.StepUpExpiresAt = utcPtrTime(sess.StepUpExpiresAt)

	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sessions(
			admin_id, token_hash, csrf_token, user_agent, expires_at, step_up_expires_at, last_seen_at, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		sess.AdminID,
		sess.TokenHash,
		sess.CSRFToken,
		sess.UserAgent,
		sess.ExpiresAt,
		sess.StepUpExpiresAt,
		sess.LastSeenAt,
		sess.CreatedAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create session", err)
	}
	sess.ID = id
	return nil
}

const sessionSelectColumns = `id, admin_id, token_hash, csrf_token, user_agent, expires_at, step_up_expires_at, last_seen_at, created_at`

func scanSession(scanner pgx.Row) (*Session, error) {
	var sess Session
	if err := scanner.Scan(
		&sess.ID, &sess.AdminID, &sess.TokenHash, &sess.CSRFToken, &sess.UserAgent,
		&sess.ExpiresAt, &sess.StepUpExpiresAt, &sess.LastSeenAt, &sess.CreatedAt,
	); err != nil {
		return nil, err
	}
	sess.ExpiresAt = utcTime(sess.ExpiresAt)
	sess.StepUpExpiresAt = utcPtrTime(sess.StepUpExpiresAt)
	sess.LastSeenAt = utcTime(sess.LastSeenAt)
	sess.CreatedAt = utcTime(sess.CreatedAt)
	return &sess, nil
}

// GetSessionByTokenHash fetches a session by its SHA-256 token hash.
func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*Session, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions WHERE token_hash = $1`, tokenHash)
	sess, err := scanSession(row)
	if err != nil {
		return nil, mapDBError("store: get session by token hash", err)
	}
	return sess, nil
}

// ListSessionsByAdminID returns all sessions for an admin ordered by created_at DESC.
func (s *Store) ListSessionsByAdminID(ctx context.Context, adminID int64) ([]Session, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions WHERE admin_id = $1 ORDER BY created_at DESC, id DESC`, adminID)
	if err != nil {
		return nil, mapDBError("store: list sessions", err)
	}
	defer rows.Close()

	var out []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan session: %w", err)
		}
		out = append(out, *sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate sessions: %w", err)
	}
	return out, nil
}

// ListActiveSessionsByAdminID returns non-expired sessions (expires_at > now) for an admin
// ordered by last_seen_at DESC, id DESC.
func (s *Store) ListActiveSessionsByAdminID(ctx context.Context, adminID int64, now time.Time) ([]Session, error) {
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions
		WHERE admin_id = $1 AND expires_at > $2
		ORDER BY last_seen_at DESC, id DESC`, adminID, now)
	if err != nil {
		return nil, mapDBError("store: list active sessions", err)
	}
	defer rows.Close()

	var out []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan active session: %w", err)
		}
		out = append(out, *sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate active sessions: %w", err)
	}
	return out, nil
}

// ReplaceAdminRecoveryCodes atomically replaces an admin's encrypted recovery code hashes
// inside a PostgreSQL transaction, verifying TOTP is enabled so a failed update never leaves 0 codes.
func (s *Store) ReplaceAdminRecoveryCodes(ctx context.Context, adminID int64, recoveryHashesJSON string) error {
	if adminID <= 0 {
		return fmt.Errorf("%w: admin id must be > 0", ErrInvalidInput)
	}
	if strings.TrimSpace(recoveryHashesJSON) == "" || strings.TrimSpace(recoveryHashesJSON) == "[]" {
		return fmt.Errorf("%w: recovery_hashes_json must not be empty", ErrInvalidInput)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin replace recovery codes tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var totpEnabled bool
	if err := tx.QueryRow(ctx, `SELECT totp_enabled FROM admins WHERE id = $1 FOR UPDATE`, adminID).Scan(&totpEnabled); err != nil {
		return mapDBError("store: lock admin for recovery code regenerate", err)
	}
	if !totpEnabled {
		return fmt.Errorf("%w: TOTP is not enabled for admin", ErrInvalidInput)
	}
	tag, err := tx.Exec(ctx, `UPDATE admins SET recovery_hashes_json = $1, updated_at = $2 WHERE id = $3`, recoveryHashesJSON, nowUTC(), adminID)
	if err != nil {
		return mapDBError("store: replace recovery codes", err)
	}
	if err := requireAffected(tag); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit replace recovery codes tx: %w", err)
	}
	committed = true
	return nil
}

// TouchSession updates last_seen_at for a session.
func (s *Store) TouchSession(ctx context.Context, id int64, seenAt time.Time) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	} else {
		seenAt = utcTime(seenAt)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $1 WHERE id = $2`, seenAt, id)
	if err != nil {
		return mapDBError("store: touch session", err)
	}
	return requireAffected(tag)
}

// TouchSessionAndExtend updates last_seen_at and extends expires_at atomically for sliding session TTLs.
func (s *Store) TouchSessionAndExtend(ctx context.Context, id int64, seenAt, expiresAt time.Time) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	} else {
		seenAt = utcTime(seenAt)
	}
	if expiresAt.IsZero() {
		return fmt.Errorf("%w: session expires_at is required", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $1, expires_at = $2 WHERE id = $3`, seenAt, utcTime(expiresAt), id)
	if err != nil {
		return mapDBError("store: touch and extend session", err)
	}
	return requireAffected(tag)
}

// ClearSessionStepUpExpiresAt immediately clears step-up elevation on a specific session belonging to adminID.
func (s *Store) ClearSessionStepUpExpiresAt(ctx context.Context, sessionID, adminID int64) error {
	if sessionID <= 0 || adminID <= 0 {
		return fmt.Errorf("%w: session_id and admin_id are required", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE sessions SET step_up_expires_at = NULL WHERE id = $1 AND admin_id = $2`,
		sessionID, adminID)
	if err != nil {
		return mapDBError("store: clear session step_up_expires_at", err)
	}
	return requireAffected(tag)
}

// AdminUnlockNotifyChannel is the PostgreSQL LISTEN/NOTIFY channel emitted by CLI break-glass unlocks.
const AdminUnlockNotifyChannel = "waygate_admin_unlocks"

const adminUnlockChannelExpr = `CASE WHEN current_schema() = 'public' THEN '` + AdminUnlockNotifyChannel + `' ELSE 'waygate_adm_unl_' || left(md5(current_schema()), 16) END`

// NotifyAdminUnlock publishes a break-glass unlock notification so running waygated instances clear in-memory backoff counters.
func (s *Store) NotifyAdminUnlock(ctx context.Context, username string) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	clean := strings.ToLower(strings.TrimSpace(username))
	if clean == "" {
		return fmt.Errorf("%w: username is required", ErrInvalidInput)
	}
	_, err := s.pool.Exec(ctx, `SELECT pg_notify(`+adminUnlockChannelExpr+`, $1)`, clean)
	if err != nil {
		return mapDBError("store: notify admin unlock", err)
	}
	return nil
}

// WatchAdminUnlocks listens on PostgreSQL LISTEN/NOTIFY for break-glass unlock events until ctx is canceled.
func (s *Store) WatchAdminUnlocks(ctx context.Context, onUnlock func(username string)) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if onUnlock == nil {
		return nil
	}
	const reconnectBackoff = time.Second
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_ = s.listenAdminUnlocksOnce(ctx, onUnlock)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		timer := time.NewTimer(reconnectBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Store) listenAdminUnlocksOnce(ctx context.Context, onUnlock func(username string)) error {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = conn.Conn().Close(closeCtx)
		cancel()
		conn.Release()
	}()
	var channel string
	if err := conn.QueryRow(ctx, `SELECT `+adminUnlockChannelExpr).Scan(&channel); err != nil {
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
		if notif != nil && strings.TrimSpace(notif.Payload) != "" {
			onUnlock(strings.ToLower(strings.TrimSpace(notif.Payload)))
		}
	}
}

// SetSessionStepUpExpiresAt records a step-up authentication grace-window expiry on a
// specific session belonging to adminID. Returns ErrNotFound when the session does not
// exist or belongs to a different admin.
func (s *Store) SetSessionStepUpExpiresAt(ctx context.Context, sessionID, adminID int64, expiresAt time.Time) error {
	if sessionID <= 0 || adminID <= 0 || expiresAt.IsZero() {
		return fmt.Errorf("%w: session_id, admin_id, and expires_at are required", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE sessions SET step_up_expires_at = $1 WHERE id = $2 AND admin_id = $3`,
		utcTime(expiresAt), sessionID, adminID)
	if err != nil {
		return mapDBError("store: set session step_up_expires_at", err)
	}
	return requireAffected(tag)
}

// DeleteSessionByID removes a single session by ID.
func (s *Store) DeleteSessionByID(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, id)
	if err != nil {
		return mapDBError("store: delete session", err)
	}
	return requireAffected(tag)
}

// DeleteSessionByIDForAdmin removes a single session iff it belongs to adminID.
// Returns ErrNotFound when no matching row exists so an admin can never revoke
// another admin's session.
func (s *Store) DeleteSessionByIDForAdmin(ctx context.Context, sessionID, adminID int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1 AND admin_id = $2`, sessionID, adminID)
	if err != nil {
		return mapDBError("store: delete session for admin", err)
	}
	return requireAffected(tag)
}

// DeleteSessionByTokenHash removes a session matching tokenHash.
func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return mapDBError("store: delete session by token hash", err)
	}
	return requireAffected(tag)
}

// DeleteSessionsByAdminID removes all sessions belonging to an admin.
func (s *Store) DeleteSessionsByAdminID(ctx context.Context, adminID int64) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE admin_id = $1`, adminID)
	if err != nil {
		return 0, mapDBError("store: delete admin sessions", err)
	}
	return tag.RowsAffected(), nil
}

// DeleteOtherSessionsByAdminID removes all sessions belonging to adminID except keepSessionID
// and returns the number of deleted sessions.
func (s *Store) DeleteOtherSessionsByAdminID(ctx context.Context, adminID, keepSessionID int64) (int64, error) {
	if adminID <= 0 || keepSessionID <= 0 {
		return 0, fmt.Errorf("%w: admin_id and keep_session_id must be > 0", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE admin_id = $1 AND id <> $2`, adminID, keepSessionID)
	if err != nil {
		return 0, mapDBError("store: delete other admin sessions", err)
	}
	return tag.RowsAffected(), nil
}

// DeleteExpiredSessions prunes all sessions with expires_at <= now and returns the deleted count.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, mapDBError("store: delete expired sessions", err)
	}
	return tag.RowsAffected(), nil
}
