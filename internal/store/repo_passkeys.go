package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrWebAuthnLimitReached indicates the admin reached the maximum allowed passkey count.
	ErrWebAuthnLimitReached = errors.New("store: maximum webauthn credentials reached")
	// ErrWebAuthnSignCountRegression indicates an assertion sign_count did not strictly advance.
	ErrWebAuthnSignCountRegression = errors.New("store: webauthn sign_count regression")
	// ErrWebAuthnChallengeLimitReached indicates the global active unexpired challenge cap was reached.
	ErrWebAuthnChallengeLimitReached = errors.New("store: maximum active webauthn challenges reached")
)

// MaxActiveWebAuthnChallenges bounds concurrent unexpired rows in webauthn_challenges.
const MaxActiveWebAuthnChallenges = 2048

// MaxActiveWebAuthnLoginChallenges bounds concurrent unexpired unauthenticated login challenges
// so login floods reserve headroom for authenticated register and step_up ceremonies.
const MaxActiveWebAuthnLoginChallenges = 1536

//nolint:gosec // SQL column list, not hardcoded credentials
const webAuthnCredentialSelectColumns = `id, admin_id, credential_id, public_key, sign_count, transports, backup_eligible, backup_state, aaguid, label, attestation_type, created_at, last_used_at`

const webAuthnChallengeSelectColumns = `id, challenge_hash, purpose, admin_id, session_id, session_data_json, expires_at, created_at`

const maxInlineExpiredChallengeCleanup = 128

func validWebAuthnPurpose(purpose string) bool {
	switch purpose {
	case WebAuthnPurposeRegister, WebAuthnPurposeLogin, WebAuthnPurposeStepUp:
		return true
	default:
		return false
	}
}

func scanWebAuthnCredential(scanner pgx.Row) (*WebAuthnCredential, error) {
	var cred WebAuthnCredential
	var signCount int64
	var transports []string
	if err := scanner.Scan(
		&cred.ID,
		&cred.AdminID,
		&cred.CredentialID,
		&cred.PublicKey,
		&signCount,
		&transports,
		&cred.BackupEligible,
		&cred.BackupState,
		&cred.AAGUID,
		&cred.Label,
		&cred.AttestationType,
		&cred.CreatedAt,
		&cred.LastUsedAt,
	); err != nil {
		return nil, err
	}
	if signCount < 0 || signCount > math.MaxUint32 {
		return nil, fmt.Errorf("store: invalid webauthn sign_count %d", signCount)
	}
	cred.SignCount = uint32(signCount)
	if transports == nil {
		transports = []string{}
	}
	cred.Transports = transports
	cred.CreatedAt = utcTime(cred.CreatedAt)
	cred.LastUsedAt = utcPtrTime(cred.LastUsedAt)
	return &cred, nil
}

func scanWebAuthnChallenge(scanner pgx.Row) (*WebAuthnChallenge, error) {
	var ch WebAuthnChallenge
	if err := scanner.Scan(
		&ch.ID,
		&ch.ChallengeHash,
		&ch.Purpose,
		&ch.AdminID,
		&ch.SessionID,
		&ch.SessionDataJSON,
		&ch.ExpiresAt,
		&ch.CreatedAt,
	); err != nil {
		return nil, err
	}
	ch.ExpiresAt = utcTime(ch.ExpiresAt)
	ch.CreatedAt = utcTime(ch.CreatedAt)
	return &ch, nil
}

func validateCreateWebAuthnCredential(s *Store, cred *WebAuthnCredential) (label string, transports []string, createdAt time.Time, err error) {
	if s == nil || s.pool == nil {
		return "", nil, time.Time{}, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if cred == nil || cred.AdminID <= 0 || len(cred.CredentialID) == 0 || len(cred.PublicKey) == 0 || strings.TrimSpace(cred.Label) == "" {
		return "", nil, time.Time{}, fmt.Errorf("%w: admin_id, credential_id, public_key, and label are required", ErrInvalidInput)
	}
	transports = cred.Transports
	if transports == nil {
		transports = []string{}
	}
	createdAt = cred.CreatedAt
	if createdAt.IsZero() {
		createdAt = nowUTC()
	} else {
		createdAt = utcTime(createdAt)
	}
	return strings.TrimSpace(cred.Label), transports, createdAt, nil
}

// CreateWebAuthnCredentialWithLimit atomically locks the admin row, checks maxPerAdmin
// (when > 0), and inserts a new passkey credential inside a single PostgreSQL transaction.
func (s *Store) CreateWebAuthnCredentialWithLimit(ctx context.Context, cred *WebAuthnCredential, maxPerAdmin int) error {
	label, transports, createdAt, err := validateCreateWebAuthnCredential(s, cred)
	if err != nil {
		return err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create webauthn credential tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var lockedID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM admins WHERE id = $1 FOR UPDATE`, cred.AdminID).Scan(&lockedID); err != nil {
		return mapDBError("store: lock admin for webauthn credential", err)
	}
	if maxPerAdmin > 0 {
		var existing int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM admin_webauthn_credentials WHERE admin_id = $1`, cred.AdminID).Scan(&existing); err != nil {
			return mapDBError("store: count webauthn credentials in tx", err)
		}
		if existing >= maxPerAdmin {
			return ErrWebAuthnLimitReached
		}
	}

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO admin_webauthn_credentials(
			admin_id, credential_id, public_key, sign_count, transports,
			backup_eligible, backup_state, aaguid, label, attestation_type, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		cred.AdminID,
		cred.CredentialID,
		cred.PublicKey,
		int64(cred.SignCount),
		transports,
		cred.BackupEligible,
		cred.BackupState,
		strings.TrimSpace(cred.AAGUID),
		label,
		strings.TrimSpace(cred.AttestationType),
		createdAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create webauthn credential", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit create webauthn credential tx: %w", err)
	}
	committed = true
	cred.ID = id
	cred.Transports = transports
	cred.Label = label
	cred.CreatedAt = createdAt
	return nil
}

// CreateWebAuthnCredential persists a new FIDO2/WebAuthn passkey for an admin without a per-admin cap.
func (s *Store) CreateWebAuthnCredential(ctx context.Context, cred *WebAuthnCredential) error {
	return s.CreateWebAuthnCredentialWithLimit(ctx, cred, 0)
}

// ListWebAuthnCredentialsByAdminID returns all passkeys owned by adminID ordered by created_at DESC, id DESC.
func (s *Store) ListWebAuthnCredentialsByAdminID(ctx context.Context, adminID int64) ([]WebAuthnCredential, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if adminID <= 0 {
		return nil, fmt.Errorf("%w: admin_id must be > 0", ErrInvalidInput)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+webAuthnCredentialSelectColumns+`
		FROM admin_webauthn_credentials
		WHERE admin_id = $1
		ORDER BY created_at DESC, id DESC`, adminID)
	if err != nil {
		return nil, mapDBError("store: list webauthn credentials", err)
	}
	defer rows.Close()

	out := make([]WebAuthnCredential, 0)
	for rows.Next() {
		cred, scanErr := scanWebAuthnCredential(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("store: scan webauthn credential: %w", scanErr)
		}
		out = append(out, *cred)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate webauthn credentials: %w", err)
	}
	return out, nil
}

// CountWebAuthnCredentialsByAdminID returns the number of passkeys registered for adminID.
func (s *Store) CountWebAuthnCredentialsByAdminID(ctx context.Context, adminID int64) (int, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if adminID <= 0 {
		return 0, fmt.Errorf("%w: admin_id must be > 0", ErrInvalidInput)
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM admin_webauthn_credentials WHERE admin_id = $1`, adminID).Scan(&count); err != nil {
		return 0, mapDBError("store: count webauthn credentials", err)
	}
	return count, nil
}

// UpdateWebAuthnCredentialUsage atomically locks the credential row, distinguishes missing
// rows (ErrNotFound) from sign_count regressions (ErrWebAuthnSignCountRegression), and
// updates sign_count, backup flags, and last_used_at.
func (s *Store) UpdateWebAuthnCredentialUsage(
	ctx context.Context,
	id int64,
	adminID int64,
	newSignCount uint32,
	backupEligible bool,
	backupState bool,
	usedAt time.Time,
) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if id <= 0 || adminID <= 0 {
		return fmt.Errorf("%w: id and admin_id must be > 0", ErrInvalidInput)
	}
	if usedAt.IsZero() {
		usedAt = nowUTC()
	} else {
		usedAt = utcTime(usedAt)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin update webauthn usage tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	var storedCount int64
	err = tx.QueryRow(ctx, `
		SELECT sign_count
		FROM admin_webauthn_credentials
		WHERE id = $1 AND admin_id = $2
		FOR UPDATE`, id, adminID).Scan(&storedCount)
	if err != nil {
		return mapDBError("store: lock webauthn credential for usage update", err)
	}
	newCount := int64(newSignCount)
	if (storedCount != 0 || newCount != 0) && newCount <= storedCount {
		return ErrWebAuthnSignCountRegression
	}

	if _, err := tx.Exec(ctx, `
		UPDATE admin_webauthn_credentials
		SET sign_count = $1,
		    backup_eligible = $2,
		    backup_state = $3,
		    last_used_at = $4
		WHERE id = $5 AND admin_id = $6`,
		newCount, backupEligible, backupState, usedAt, id, adminID); err != nil {
		return mapDBError("store: update webauthn credential usage", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit update webauthn usage tx: %w", err)
	}
	committed = true
	return nil
}

// DeleteWebAuthnCredentialForAdmin removes a passkey strictly owned by adminID.
func (s *Store) DeleteWebAuthnCredentialForAdmin(ctx context.Context, id, adminID int64) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if id <= 0 || adminID <= 0 {
		return fmt.Errorf("%w: id and admin_id must be > 0", ErrInvalidInput)
	}
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM admin_webauthn_credentials WHERE id = $1 AND admin_id = $2`,
		id, adminID)
	if err != nil {
		return mapDBError("store: delete webauthn credential", err)
	}
	return requireAffected(tag)
}

// CreateWebAuthnChallenge performs bounded expired-row cleanup, enforces the global active
// unexpired challenge cap (MaxActiveWebAuthnChallenges), and stores a single-use challenge.
func (s *Store) CreateWebAuthnChallenge(ctx context.Context, ch *WebAuthnChallenge, now time.Time) error {
	return s.createWebAuthnChallengeWithLimit(ctx, ch, now, MaxActiveWebAuthnChallenges)
}

func validateAndNormalizeChallengeInput(s *Store, ch *WebAuthnChallenge, now time.Time) (normNow, createdAt, expiresAt time.Time, err error) {
	if s == nil || s.pool == nil {
		return time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if ch == nil || strings.TrimSpace(ch.ChallengeHash) == "" || !validWebAuthnPurpose(ch.Purpose) || strings.TrimSpace(ch.SessionDataJSON) == "" || ch.ExpiresAt.IsZero() {
		return time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: valid challenge_hash, purpose, session_data_json, and expires_at are required", ErrInvalidInput)
	}
	if (ch.AdminID != nil) != (ch.SessionID != nil) {
		return time.Time{}, time.Time{}, time.Time{}, fmt.Errorf("%w: admin_id and session_id must both be set or both be nil", ErrInvalidInput)
	}
	if now.IsZero() {
		normNow = nowUTC()
	} else {
		normNow = utcTime(now)
	}
	createdAt = ch.CreatedAt
	if createdAt.IsZero() {
		createdAt = normNow
	} else {
		createdAt = utcTime(createdAt)
	}
	return normNow, createdAt, utcTime(ch.ExpiresAt), nil
}

func checkWebAuthnChallengeCapsTx(ctx context.Context, tx pgx.Tx, purpose string, now time.Time, maxActive int) error {
	if maxActive <= 0 {
		return nil
	}
	var activeCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM webauthn_challenges WHERE expires_at > $1`, now).Scan(&activeCount); err != nil {
		return mapDBError("store: count active webauthn challenges", err)
	}
	if activeCount >= maxActive {
		return ErrWebAuthnChallengeLimitReached
	}
	if purpose == WebAuthnPurposeLogin {
		loginCap := min(maxActive, MaxActiveWebAuthnLoginChallenges)
		var loginCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM webauthn_challenges WHERE expires_at > $1 AND purpose = $2`,
			now, WebAuthnPurposeLogin).Scan(&loginCount); err != nil {
			return mapDBError("store: count active login webauthn challenges", err)
		}
		if loginCount >= loginCap {
			return ErrWebAuthnChallengeLimitReached
		}
	}
	return nil
}

func (s *Store) createWebAuthnChallengeWithLimit(ctx context.Context, ch *WebAuthnChallenge, now time.Time, maxActive int) error {
	normNow, createdAt, expiresAt, err := validateAndNormalizeChallengeInput(s, ch, now)
	if err != nil {
		return err
	}
	now = normNow

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin create webauthn challenge tx: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	// Serialize concurrent inserts per schema so bursts cannot overshoot caps under MVCC.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('waygate:webauthn_challenges'), hashtext(current_schema()))`); err != nil {
		return mapDBError("store: lock webauthn challenge cap", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM webauthn_challenges
		WHERE id IN (
			SELECT id FROM webauthn_challenges WHERE expires_at <= $1 LIMIT $2
		)`, now, maxInlineExpiredChallengeCleanup); err != nil {
		return mapDBError("store: prune expired webauthn challenges", err)
	}
	if err := checkWebAuthnChallengeCapsTx(ctx, tx, ch.Purpose, now, maxActive); err != nil {
		return err
	}

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO webauthn_challenges(
			challenge_hash, purpose, admin_id, session_id, session_data_json, expires_at, created_at
		) VALUES($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		ch.ChallengeHash,
		ch.Purpose,
		ch.AdminID,
		ch.SessionID,
		ch.SessionDataJSON,
		expiresAt,
		createdAt,
	).Scan(&id)
	if err != nil {
		return mapDBError("store: create webauthn challenge", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit create webauthn challenge tx: %w", err)
	}
	committed = true
	ch.ID = id
	ch.ExpiresAt = expiresAt
	ch.CreatedAt = createdAt
	return nil
}

// ConsumeWebAuthnChallenge atomically deletes and returns a valid unexpired single-use challenge
// bound to purpose (and to adminID/sessionID when provided). Replay is impossible by construction.
func (s *Store) ConsumeWebAuthnChallenge(
	ctx context.Context,
	challengeHash string,
	purpose string,
	adminID *int64,
	sessionID *int64,
	now time.Time,
) (*WebAuthnChallenge, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if strings.TrimSpace(challengeHash) == "" || !validWebAuthnPurpose(purpose) {
		return nil, fmt.Errorf("%w: valid challenge_hash and purpose are required", ErrInvalidInput)
	}
	if (adminID != nil) != (sessionID != nil) {
		return nil, fmt.Errorf("%w: admin_id and session_id must both be set or both be nil", ErrInvalidInput)
	}
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	var row pgx.Row
	if adminID != nil && sessionID != nil {
		row = s.pool.QueryRow(ctx, `
			DELETE FROM webauthn_challenges
			WHERE challenge_hash = $1
			  AND purpose = $2
			  AND admin_id = $3
			  AND session_id = $4
			  AND expires_at > $5
			RETURNING `+webAuthnChallengeSelectColumns,
			challengeHash, purpose, *adminID, *sessionID, now)
	} else {
		row = s.pool.QueryRow(ctx, `
			DELETE FROM webauthn_challenges
			WHERE challenge_hash = $1
			  AND purpose = $2
			  AND admin_id IS NULL
			  AND session_id IS NULL
			  AND expires_at > $3
			RETURNING `+webAuthnChallengeSelectColumns,
			challengeHash, purpose, now)
	}
	ch, err := scanWebAuthnChallenge(row)
	if err != nil {
		return nil, mapDBError("store: consume webauthn challenge", err)
	}
	return ch, nil
}

// DeleteExpiredWebAuthnChallenges removes expired WebAuthn ceremony rows.
func (s *Store) DeleteExpiredWebAuthnChallenges(ctx context.Context, now time.Time) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if now.IsZero() {
		now = nowUTC()
	} else {
		now = utcTime(now)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM webauthn_challenges WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, mapDBError("store: delete expired webauthn challenges", err)
	}
	return tag.RowsAffected(), nil
}
