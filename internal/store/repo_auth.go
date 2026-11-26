package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// CreateAdmin inserts a new admin record.
func (s *Store) CreateAdmin(ctx context.Context, a *Admin) error {
	if a == nil || a.Username == "" || a.PasswordHash == "" {
		return fmt.Errorf("%w: admin username and password_hash are required", ErrInvalidInput)
	}
	now := nowUTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	if a.UpdatedAt.IsZero() {
		a.UpdatedAt = a.CreatedAt
	}
	if a.RecoveryHashesJSON == "" {
		a.RecoveryHashesJSON = "[]"
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO admins(
			username, password_hash, totp_secret_enc, totp_enabled,
			recovery_hashes_json, created_at, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		a.Username,
		a.PasswordHash,
		a.TOTPSecretEnc,
		boolToInt(a.TOTPEnabled),
		a.RecoveryHashesJSON,
		formatTime(a.CreatedAt),
		formatTime(a.UpdatedAt),
	)
	if err != nil {
		return mapDBError("store: create admin", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create admin last insert id: %w", err)
	}
	a.ID = id
	a.TOTPLastStep = -1
	return nil
}

func scanAdmin(scanner interface{ Scan(...any) error }) (*Admin, error) {
	var (
		a          Admin
		totpInt    int
		createdRaw string
		updatedRaw string
	)
	if err := scanner.Scan(
		&a.ID, &a.Username, &a.PasswordHash, &a.TOTPSecretEnc, &totpInt,
		&a.TOTPLastStep, &a.RecoveryHashesJSON, &createdRaw, &updatedRaw,
	); err != nil {
		return nil, err
	}
	var err error
	a.TOTPEnabled = intToBool(totpInt)
	if a.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	if a.UpdatedAt, err = parseTime(updatedRaw); err != nil {
		return nil, err
	}
	return &a, nil
}

// GetAdminByID fetches an admin by primary key.
func (s *Store) GetAdminByID(ctx context.Context, id int64) (*Admin, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, username, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins WHERE id = ?`, id)
	a, err := scanAdmin(row)
	if err != nil {
		return nil, mapDBError("store: get admin by id", err)
	}
	return a, nil
}

// GetAdminByUsername fetches an admin by unique username.
func (s *Store) GetAdminByUsername(ctx context.Context, username string) (*Admin, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, username, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins WHERE username = ?`, username)
	a, err := scanAdmin(row)
	if err != nil {
		return nil, mapDBError("store: get admin by username", err)
	}
	return a, nil
}

// ListAdmins returns all admins ordered by ID ascending.
func (s *Store) ListAdmins(ctx context.Context) ([]Admin, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, username, password_hash, totp_secret_enc, totp_enabled,
		       totp_last_step, recovery_hashes_json, created_at, updated_at
		FROM admins ORDER BY id ASC`)
	if err != nil {
		return nil, mapDBError("store: list admins", err)
	}
	defer func() { _ = rows.Close() }()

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
	res, err := s.db.ExecContext(ctx, `
		UPDATE admins SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update admin password", err)
	}
	return requireAffected(res)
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
	}
	lastSeenAt = newSess.LastSeenAt
	if lastSeenAt.IsZero() {
		lastSeenAt = createdAt
	}
	return createdAt, lastSeenAt, nil
}

func insertSessionTx(ctx context.Context, tx *sql.Tx, sess *Session, createdAt, lastSeenAt time.Time) (int64, error) {
	insRes, err := tx.ExecContext(ctx, `
		INSERT INTO sessions(
			admin_id, token_hash, csrf_token, user_agent, expires_at, last_seen_at, created_at
		) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		sess.AdminID,
		sess.TokenHash,
		sess.CSRFToken,
		sess.UserAgent,
		formatTime(sess.ExpiresAt),
		formatTime(lastSeenAt),
		formatTime(createdAt),
	)
	if err != nil {
		return 0, mapDBError("store: insert rotated session", err)
	}
	id, err := insRes.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("store: insert rotated session last insert id: %w", err)
	}
	return id, nil
}

// ChangeAdminPasswordAndRotateSession atomically updates an admin's password hash,
// revokes all existing sessions for that admin, and optionally inserts a fresh session
// within a single SQLite transaction.
func (s *Store) ChangeAdminPasswordAndRotateSession(ctx context.Context, adminID int64, passwordHash string, newSess *Session) error {
	if adminID <= 0 || passwordHash == "" {
		return fmt.Errorf("%w: admin id and password_hash are required", ErrInvalidInput)
	}
	createdAt, lastSeenAt, err := prepareRotatedSession(adminID, newSess)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin change admin password tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	res, err := tx.ExecContext(ctx, `
		UPDATE admins SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, formatTime(nowUTC()), adminID)
	if err != nil {
		return mapDBError("store: change admin password", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, adminID); err != nil {
		return mapDBError("store: delete admin sessions in password rotate tx", err)
	}

	var newSessID int64
	if newSess != nil {
		newSessID, err = insertSessionTx(ctx, tx, newSess, createdAt, lastSeenAt)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit change admin password tx: %w", err)
	}
	committed = true
	if newSess != nil {
		newSess.ID = newSessID
		newSess.CreatedAt = createdAt
		newSess.LastSeenAt = lastSeenAt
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
	enabledInt := boolToInt(enabled)
	res, err := s.db.ExecContext(ctx, `
		UPDATE admins
		SET totp_secret_enc = ?,
		    totp_enabled = ?,
		    recovery_hashes_json = ?,
		    totp_last_step = CASE WHEN ? = 0 THEN -1 ELSE totp_last_step END,
		    updated_at = ?
		WHERE id = ?`,
		secretEnc, enabledInt, recoveryHashesJSON, enabledInt, formatTime(nowUTC()), id)
	if err != nil {
		return mapDBError("store: update admin totp", err)
	}
	return requireAffected(res)
}

// AdvanceAdminTOTPLastStep atomically advances an admin's last accepted TOTP time step
// iff step is strictly greater than the persisted totp_last_step. It returns true when
// the step advanced (rowsAffected == 1) and false on replay or unknown admin.
func (s *Store) AdvanceAdminTOTPLastStep(ctx context.Context, adminID, step int64) (bool, error) {
	if adminID <= 0 || step < 0 {
		return false, fmt.Errorf("%w: admin id must be > 0 and step must be >= 0", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE admins
		SET totp_last_step = ?, updated_at = ?
		WHERE id = ? AND totp_last_step < ?`,
		step, formatTime(nowUTC()), adminID, step)
	if err != nil {
		return false, mapDBError("store: advance admin totp last step", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: advance admin totp last step rows affected: %w", err)
	}
	return n == 1, nil
}

// DeleteAdmin deletes an admin by ID (cascading to sessions).
func (s *Store) DeleteAdmin(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM admins WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete admin", err)
	}
	return requireAffected(res)
}

// DeleteAdminIfNotLast atomically deletes an admin by ID iff more than one admin exists,
// returning ErrNotFound when id does not exist or ErrLastAdmin when COUNT(*) <= 1.
func (s *Store) DeleteAdminIfNotLast(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: admin id must be > 0", ErrInvalidInput)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete admin tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var targetID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM admins WHERE id = ?`, id).Scan(&targetID); err != nil {
		return mapDBError("store: check admin exists for delete", err)
	}

	var total int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins`).Scan(&total); err != nil {
		return mapDBError("store: count admins for delete", err)
	}
	if total <= 1 {
		return ErrLastAdmin
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM admins WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete admin", err)
	}
	if err := requireAffected(res); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete admin tx: %w", err)
	}
	committed = true
	return nil
}

// CreateSession inserts a new admin session.
func (s *Store) CreateSession(ctx context.Context, sess *Session) error {
	if sess == nil || sess.AdminID <= 0 || sess.TokenHash == "" || sess.CSRFToken == "" {
		return fmt.Errorf("%w: session admin_id, token_hash, and csrf_token are required", ErrInvalidInput)
	}
	now := nowUTC()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	if sess.LastSeenAt.IsZero() {
		sess.LastSeenAt = sess.CreatedAt
	}
	if sess.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: session expires_at is required", ErrInvalidInput)
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions(
			admin_id, token_hash, csrf_token, user_agent, expires_at, last_seen_at, created_at
		) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		sess.AdminID,
		sess.TokenHash,
		sess.CSRFToken,
		sess.UserAgent,
		formatTime(sess.ExpiresAt),
		formatTime(sess.LastSeenAt),
		formatTime(sess.CreatedAt),
	)
	if err != nil {
		return mapDBError("store: create session", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("store: create session last insert id: %w", err)
	}
	sess.ID = id
	return nil
}

const sessionSelectColumns = `id, admin_id, token_hash, csrf_token, user_agent, expires_at, last_seen_at, created_at`

func scanSession(scanner interface{ Scan(...any) error }) (*Session, error) {
	var (
		sess       Session
		expiresRaw string
		seenRaw    string
		createdRaw string
	)
	if err := scanner.Scan(
		&sess.ID, &sess.AdminID, &sess.TokenHash, &sess.CSRFToken, &sess.UserAgent,
		&expiresRaw, &seenRaw, &createdRaw,
	); err != nil {
		return nil, err
	}
	var err error
	if sess.ExpiresAt, err = parseTime(expiresRaw); err != nil {
		return nil, err
	}
	if sess.LastSeenAt, err = parseTime(seenRaw); err != nil {
		return nil, err
	}
	if sess.CreatedAt, err = parseTime(createdRaw); err != nil {
		return nil, err
	}
	return &sess, nil
}

// GetSessionByTokenHash fetches a session by its SHA-256 token hash.
func (s *Store) GetSessionByTokenHash(ctx context.Context, tokenHash string) (*Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions WHERE token_hash = ?`, tokenHash)
	sess, err := scanSession(row)
	if err != nil {
		return nil, mapDBError("store: get session by token hash", err)
	}
	return sess, nil
}

// ListSessionsByAdminID returns all sessions for an admin ordered by created_at DESC.
func (s *Store) ListSessionsByAdminID(ctx context.Context, adminID int64) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions WHERE admin_id = ? ORDER BY created_at DESC, id DESC`, adminID)
	if err != nil {
		return nil, mapDBError("store: list sessions", err)
	}
	defer func() { _ = rows.Close() }()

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
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+sessionSelectColumns+`
		FROM sessions
		WHERE admin_id = ? AND expires_at > ?
		ORDER BY last_seen_at DESC, id DESC`, adminID, formatTime(now))
	if err != nil {
		return nil, mapDBError("store: list active sessions", err)
	}
	defer func() { _ = rows.Close() }()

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

// TouchSession updates last_seen_at for a session.
func (s *Store) TouchSession(ctx context.Context, id int64, seenAt time.Time) error {
	if seenAt.IsZero() {
		seenAt = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, formatTime(seenAt), id)
	if err != nil {
		return mapDBError("store: touch session", err)
	}
	return requireAffected(res)
}

// DeleteSessionByID removes a single session by ID.
func (s *Store) DeleteSessionByID(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return mapDBError("store: delete session", err)
	}
	return requireAffected(res)
}

// DeleteSessionByIDForAdmin removes a single session iff it belongs to adminID.
// Returns ErrNotFound when no matching row exists so an admin can never revoke
// another admin's session.
func (s *Store) DeleteSessionByIDForAdmin(ctx context.Context, sessionID, adminID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND admin_id = ?`, sessionID, adminID)
	if err != nil {
		return mapDBError("store: delete session for admin", err)
	}
	return requireAffected(res)
}

// DeleteSessionByTokenHash removes a session matching tokenHash.
func (s *Store) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return mapDBError("store: delete session by token hash", err)
	}
	return requireAffected(res)
}

// DeleteSessionsByAdminID removes all sessions belonging to an admin.
func (s *Store) DeleteSessionsByAdminID(ctx context.Context, adminID int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ?`, adminID)
	if err != nil {
		return 0, mapDBError("store: delete admin sessions", err)
	}
	return res.RowsAffected()
}

// DeleteOtherSessionsByAdminID removes all sessions belonging to adminID except keepSessionID
// and returns the number of deleted sessions.
func (s *Store) DeleteOtherSessionsByAdminID(ctx context.Context, adminID, keepSessionID int64) (int64, error) {
	if adminID <= 0 || keepSessionID <= 0 {
		return 0, fmt.Errorf("%w: admin_id and keep_session_id must be > 0", ErrInvalidInput)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE admin_id = ? AND id != ?`, adminID, keepSessionID)
	if err != nil {
		return 0, mapDBError("store: delete other admin sessions", err)
	}
	return res.RowsAffected()
}

// DeleteExpiredSessions prunes all sessions with expires_at <= now and returns the deleted count.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		now = nowUTC()
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now))
	if err != nil {
		return 0, mapDBError("store: delete expired sessions", err)
	}
	return res.RowsAffected()
}

func requireAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
