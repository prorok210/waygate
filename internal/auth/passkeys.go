package auth

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
)

const (
	// MaxPasskeysPerAdmin bounds registered FIDO2 passkeys per admin account.
	MaxPasskeysPerAdmin = 32
	// MaxPasskeyLabelRunes bounds human-readable passkey labels.
	MaxPasskeyLabelRunes = 64
	// DefaultPasskeyChallengeTTL bounds single-use WebAuthn ceremony lifetime.
	DefaultPasskeyChallengeTTL = 5 * time.Minute
	passkeyChallengeTokenBytes = 32
	passkeyCeremonyTimeout     = DefaultPasskeyChallengeTTL
)

var (
	// ErrPasskeysDisabled indicates WebAuthn RP ID / origins are not configured or unsupported by the store.
	ErrPasskeysDisabled = errors.New("auth: passkeys are not configured")
	// ErrInvalidPasskeyLabel indicates an empty, oversized, or control-character passkey label.
	ErrInvalidPasskeyLabel = errors.New("auth: invalid passkey label")
	// ErrInvalidPasskeyChallenge indicates a missing, expired, mismatched, or already-consumed WebAuthn challenge.
	ErrInvalidPasskeyChallenge = errors.New("auth: invalid or expired passkey challenge")
	// ErrPasskeyVerificationFailed indicates WebAuthn attestation or assertion verification failed.
	ErrPasskeyVerificationFailed = errors.New("auth: passkey verification failed")
	// ErrPasskeyCloneDetected indicates an authenticator sign-count regression / clone signal.
	ErrPasskeyCloneDetected = errors.New("auth: passkey clone warning detected")
	// ErrPasskeyLimitReached indicates the admin reached MaxPasskeysPerAdmin.
	ErrPasskeyLimitReached = errors.New("auth: maximum number of passkeys reached")
	// ErrNoPasskeysRegistered indicates step-up was initiated for an admin without registered passkeys.
	ErrNoPasskeysRegistered = errors.New("auth: no passkeys registered")
	// ErrPasskeyChallengeLimitReached indicates the global active WebAuthn challenge cap was hit.
	ErrPasskeyChallengeLimitReached = errors.New("auth: too many active passkey challenges")
)

// PasskeyLoginFailureError wraps a passkey login verification or clone failure
// after the target admin account has been resolved from the assertion userHandle,
// allowing the HTTP layer to record per-account login backoff without blocking
// valid discoverable passkey sign-ins during unrelated password-spray lockouts.
type PasskeyLoginFailureError struct {
	Username string
	Err      error
}

func (e *PasskeyLoginFailureError) Error() string {
	return e.Err.Error()
}

func (e *PasskeyLoginFailureError) Unwrap() error {
	return e.Err
}

type webAuthnStore interface {
	CreateWebAuthnCredentialWithLimit(ctx context.Context, cred *store.WebAuthnCredential, maxPerAdmin int) error
	ListWebAuthnCredentialsByAdminID(ctx context.Context, adminID int64) ([]store.WebAuthnCredential, error)
	CountWebAuthnCredentialsByAdminID(ctx context.Context, adminID int64) (int, error)
	UpdateWebAuthnCredentialUsage(
		ctx context.Context,
		id, adminID int64,
		newSignCount uint32,
		backupEligible, backupState bool,
		usedAt time.Time,
	) error
	DeleteWebAuthnCredentialForAdmin(ctx context.Context, id, adminID int64) error
	CreateWebAuthnChallenge(ctx context.Context, ch *store.WebAuthnChallenge, now time.Time) error
	ConsumeWebAuthnChallenge(
		ctx context.Context,
		challengeHash, purpose string,
		adminID, sessionID *int64,
		now time.Time,
	) (*store.WebAuthnChallenge, error)
	DeleteExpiredWebAuthnChallenges(ctx context.Context, now time.Time) (int64, error)
}

var _ webAuthnStore = (*store.Store)(nil)

// PasskeyInfo is the safe, secret-free representation of a registered admin passkey.
// It never exposes public keys or raw credential IDs.
type PasskeyInfo struct {
	ID             int64      `json:"id"`
	Label          string     `json:"label"`
	Transports     []string   `json:"transports"`
	BackupEligible bool       `json:"backup_eligible"`
	BackupState    bool       `json:"backup_state"`
	AAGUID         string     `json:"aaguid"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

func initWebAuthn(cfg ManagerConfig) (*webauthn.WebAuthn, error) {
	rpID := strings.TrimSpace(cfg.WebAuthnRPID)
	if rpID == "" && len(cfg.WebAuthnRPOrigins) == 0 {
		return nil, nil
	}
	if rpID == "" || len(cfg.WebAuthnRPOrigins) == 0 {
		return nil, errors.New("auth: webauthn_rp_id and webauthn_rp_origins must both be configured")
	}
	rpName := strings.TrimSpace(cfg.WebAuthnRPName)
	if rpName == "" {
		rpName = "Waygate"
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID:                  rpID,
		RPDisplayName:         rpName,
		RPOrigins:             cfg.WebAuthnRPOrigins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce:    false,
				Timeout:    passkeyCeremonyTimeout,
				TimeoutUVD: passkeyCeremonyTimeout,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce:    false,
				Timeout:    passkeyCeremonyTimeout,
				TimeoutUVD: passkeyCeremonyTimeout,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("auth: init webauthn: %w", err)
	}
	return wa, nil
}

// PasskeysEnabled reports whether WebAuthn passkeys are configured and backed by a capable store.
func (m *Manager) PasskeysEnabled() bool {
	if m == nil || m.webauthn == nil {
		return false
	}
	_, ok := m.store.(webAuthnStore)
	return ok
}

func (m *Manager) requirePasskeys() (*webauthn.WebAuthn, webAuthnStore, error) {
	if m == nil || m.webauthn == nil {
		return nil, nil, ErrPasskeysDisabled
	}
	ps, ok := m.store.(webAuthnStore)
	if !ok {
		return nil, nil, ErrPasskeysDisabled
	}
	return m.webauthn, ps, nil
}

func encodePasskeyUserHandle(adminID int64) []byte {
	var buf [8]byte
	//nolint:gosec // adminID is guaranteed > 0 before encoding.
	binary.BigEndian.PutUint64(buf[:], uint64(adminID))
	return buf[:]
}

func decodePasskeyUserHandle(handle []byte) (int64, error) {
	if len(handle) != 8 {
		return 0, ErrPasskeyVerificationFailed
	}
	raw := binary.BigEndian.Uint64(handle)
	if raw == 0 || raw > math.MaxInt64 {
		return 0, ErrPasskeyVerificationFailed
	}
	return int64(raw), nil
}

type webAuthnAdminUser struct {
	admin *store.Admin
	creds []webauthn.Credential
}

func (u *webAuthnAdminUser) WebAuthnID() []byte {
	return encodePasskeyUserHandle(u.admin.ID)
}

func (u *webAuthnAdminUser) WebAuthnName() string {
	return u.admin.Username
}

func (u *webAuthnAdminUser) WebAuthnDisplayName() string {
	return u.admin.Username
}

func (u *webAuthnAdminUser) WebAuthnCredentials() []webauthn.Credential {
	return u.creds
}

func toWebAuthnCredential(row store.WebAuthnCredential) webauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(row.Transports))
	for _, t := range row.Transports {
		if strings.TrimSpace(t) != "" {
			transports = append(transports, protocol.AuthenticatorTransport(t))
		}
	}
	var aaguid []byte
	if clean := strings.ReplaceAll(strings.TrimSpace(row.AAGUID), "-", ""); clean != "" {
		if decoded, err := hex.DecodeString(clean); err == nil {
			aaguid = decoded
		}
	}
	return webauthn.Credential{
		ID:              row.CredentialID,
		PublicKey:       row.PublicKey,
		AttestationType: row.AttestationType,
		Transport:       transports,
		Flags: webauthn.CredentialFlags{
			BackupEligible: row.BackupEligible,
			BackupState:    row.BackupState,
		},
		Authenticator: webauthn.Authenticator{
			AAGUID:    aaguid,
			SignCount: row.SignCount,
		},
	}
}

func formatAAGUID(raw []byte) string {
	if len(raw) == 16 {
		return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
	}
	return hex.EncodeToString(raw)
}

func sanitizePasskeyLabel(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > MaxPasskeyLabelRunes {
		return "", ErrInvalidPasskeyLabel
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", ErrInvalidPasskeyLabel
		}
	}
	return trimmed, nil
}

func toPasskeyInfo(row store.WebAuthnCredential) PasskeyInfo {
	transports := row.Transports
	if transports == nil {
		transports = []string{}
	}
	return PasskeyInfo{
		ID:             row.ID,
		Label:          row.Label,
		Transports:     transports,
		BackupEligible: row.BackupEligible,
		BackupState:    row.BackupState,
		AAGUID:         row.AAGUID,
		CreatedAt:      row.CreatedAt.UTC(),
		LastUsedAt:     row.LastUsedAt,
	}
}

func (m *Manager) loadWebAuthnUser(ctx context.Context, ps webAuthnStore, adminID int64) (*webAuthnAdminUser, []store.WebAuthnCredential, error) {
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := ps.ListWebAuthnCredentialsByAdminID(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		creds = append(creds, toWebAuthnCredential(row))
	}
	return &webAuthnAdminUser{admin: admin, creds: creds}, rows, nil
}

func (m *Manager) savePasskeyChallenge(
	ctx context.Context,
	ps webAuthnStore,
	purpose string,
	adminID *int64,
	sessionID *int64,
	sess *webauthn.SessionData,
) (string, error) {
	token, err := crypto.RandomToken(passkeyChallengeTokenBytes)
	if err != nil {
		return "", fmt.Errorf("auth: generate passkey challenge token: %w", err)
	}
	rawJSON, err := json.Marshal(sess)
	if err != nil {
		return "", fmt.Errorf("auth: marshal webauthn session data: %w", err)
	}
	now := m.Now()
	expiresAt := now.Add(DefaultPasskeyChallengeTTL)
	if err := ps.CreateWebAuthnChallenge(ctx, &store.WebAuthnChallenge{
		ChallengeHash:   HashToken(token),
		Purpose:         purpose,
		AdminID:         adminID,
		SessionID:       sessionID,
		SessionDataJSON: string(rawJSON),
		ExpiresAt:       expiresAt,
		CreatedAt:       now,
	}, now); err != nil {
		if errors.Is(err, store.ErrWebAuthnChallengeLimitReached) {
			return "", ErrPasskeyChallengeLimitReached
		}
		return "", fmt.Errorf("auth: persist passkey challenge: %w", err)
	}
	return token, nil
}

func (m *Manager) consumePasskeyChallenge(
	ctx context.Context,
	ps webAuthnStore,
	token, purpose string,
	adminID, sessionID *int64,
) (webauthn.SessionData, error) {
	if strings.TrimSpace(token) == "" {
		return webauthn.SessionData{}, ErrInvalidPasskeyChallenge
	}
	ch, err := ps.ConsumeWebAuthnChallenge(ctx, HashToken(token), purpose, adminID, sessionID, m.Now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return webauthn.SessionData{}, ErrInvalidPasskeyChallenge
		}
		return webauthn.SessionData{}, fmt.Errorf("auth: consume passkey challenge: %w", err)
	}
	var sess webauthn.SessionData
	if err := json.Unmarshal([]byte(ch.SessionDataJSON), &sess); err != nil {
		return webauthn.SessionData{}, ErrInvalidPasskeyChallenge
	}
	return sess, nil
}

// ListPasskeys returns all registered passkeys for adminID without public keys or raw credential IDs.
func (m *Manager) ListPasskeys(ctx context.Context, adminID int64) ([]PasskeyInfo, error) {
	ps, ok := m.store.(webAuthnStore)
	if !ok {
		return []PasskeyInfo{}, nil
	}
	rows, err := ps.ListWebAuthnCredentialsByAdminID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	out := make([]PasskeyInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, toPasskeyInfo(row))
	}
	return out, nil
}

// CountPasskeys returns the number of passkeys registered for adminID.
func (m *Manager) CountPasskeys(ctx context.Context, adminID int64) (int, error) {
	ps, ok := m.store.(webAuthnStore)
	if !ok {
		return 0, nil
	}
	return ps.CountWebAuthnCredentialsByAdminID(ctx, adminID)
}

// DeletePasskey deletes a passkey strictly owned by adminID and records an audit event.
func (m *Manager) DeletePasskey(ctx context.Context, adminID, id int64, actor string) error {
	ps, ok := m.store.(webAuthnStore)
	if !ok {
		return ErrPasskeysDisabled
	}
	if err := ps.DeleteWebAuthnCredentialForAdmin(ctx, id, adminID); err != nil {
		return err
	}
	_ = m.audit.Record(ctx, actor, "auth.passkey.deleted", "passkey", strconv.FormatInt(id, 10), map[string]any{
		"admin_id": adminID,
	})
	return nil
}

// BeginPasskeyRegistration starts a step-up-gated WebAuthn passkey registration ceremony.
func (m *Manager) BeginPasskeyRegistration(ctx context.Context, adminID, sessionID int64) (string, *protocol.CredentialCreation, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return "", nil, err
	}
	user, rows, err := m.loadWebAuthnUser(ctx, ps, adminID)
	if err != nil {
		return "", nil, err
	}
	if len(rows) >= MaxPasskeysPerAdmin {
		return "", nil, ErrPasskeyLimitReached
	}
	exclusions := make([]protocol.CredentialDescriptor, 0, len(user.creds))
	for i := range user.creds {
		exclusions = append(exclusions, user.creds[i].Descriptor())
	}
	creation, sess, err := wa.BeginRegistration(user, webauthn.WithExclusions(exclusions))
	if err != nil {
		return "", nil, fmt.Errorf("auth: begin passkey registration: %w", err)
	}
	token, err := m.savePasskeyChallenge(ctx, ps, store.WebAuthnPurposeRegister, &adminID, &sessionID, sess)
	if err != nil {
		return "", nil, err
	}
	return token, creation, nil
}

// FinishPasskeyRegistration verifies an attestation response and persists the new passkey.
func (m *Manager) FinishPasskeyRegistration(
	ctx context.Context,
	adminID, sessionID int64,
	actor, challengeToken, label string,
	parsed *protocol.ParsedCredentialCreationData,
) (*PasskeyInfo, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return nil, err
	}
	cleanLabel, err := sanitizePasskeyLabel(label)
	if err != nil {
		return nil, err
	}
	sess, err := m.consumePasskeyChallenge(ctx, ps, challengeToken, store.WebAuthnPurposeRegister, &adminID, &sessionID)
	if err != nil {
		return nil, err
	}
	user, rows, err := m.loadWebAuthnUser(ctx, ps, adminID)
	if err != nil {
		return nil, err
	}
	if len(rows) >= MaxPasskeysPerAdmin {
		return nil, ErrPasskeyLimitReached
	}
	cred, err := wa.CreateCredential(user, sess, parsed)
	if err != nil {
		_ = m.audit.Record(ctx, actor, "auth.passkey.register_failed", "admin", strconv.FormatInt(adminID, 10), map[string]any{
			"reason": "verification_failed",
		})
		return nil, fmt.Errorf("%w: %w", ErrPasskeyVerificationFailed, err)
	}
	transports := make([]string, 0, len(cred.Transport))
	for _, tr := range cred.Transport {
		transports = append(transports, string(tr))
	}
	row := &store.WebAuthnCredential{
		AdminID:         adminID,
		CredentialID:    cred.ID,
		PublicKey:       cred.PublicKey,
		SignCount:       cred.Authenticator.SignCount,
		Transports:      transports,
		BackupEligible:  cred.Flags.BackupEligible,
		BackupState:     cred.Flags.BackupState,
		AAGUID:          formatAAGUID(cred.Authenticator.AAGUID),
		Label:           cleanLabel,
		AttestationType: cred.AttestationType,
		CreatedAt:       m.Now(),
	}
	if err := ps.CreateWebAuthnCredentialWithLimit(ctx, row, MaxPasskeysPerAdmin); err != nil {
		if errors.Is(err, store.ErrWebAuthnLimitReached) {
			return nil, ErrPasskeyLimitReached
		}
		return nil, err
	}
	_ = m.audit.Record(ctx, actor, "auth.passkey.registered", "passkey", strconv.FormatInt(row.ID, 10), map[string]any{
		"admin_id":        adminID,
		"label":           row.Label,
		"backup_eligible": row.BackupEligible,
		"backup_state":    row.BackupState,
	})
	info := toPasskeyInfo(*row)
	return &info, nil
}

// BeginPasskeyLogin starts a passwordless discoverable passkey login ceremony.
func (m *Manager) BeginPasskeyLogin(ctx context.Context) (string, *protocol.CredentialAssertion, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return "", nil, err
	}
	assertion, sess, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return "", nil, fmt.Errorf("auth: begin passkey login: %w", err)
	}
	token, err := m.savePasskeyChallenge(ctx, ps, store.WebAuthnPurposeLogin, nil, nil, sess)
	if err != nil {
		return "", nil, err
	}
	return token, assertion, nil
}

// FinishPasskeyLogin verifies a discoverable WebAuthn assertion, guards against cloned
// authenticators and replay, updates sign_count/last_used_at, and issues a session.
func (m *Manager) FinishPasskeyLogin(
	ctx context.Context,
	challengeToken, clientIP, userAgent string,
	parsed *protocol.ParsedCredentialAssertionData,
) (*LoginResult, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return nil, err
	}
	sess, err := m.consumePasskeyChallenge(ctx, ps, challengeToken, store.WebAuthnPurposeLogin, nil, nil)
	if err != nil {
		m.recordLoginFailure(ctx, "anonymous", "auth", "", "invalid_passkey_challenge", clientIP)
		return nil, err
	}
	var matchedRow *store.WebAuthnCredential
	var matchedAdmin *store.Admin
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		adminID, decErr := decodePasskeyUserHandle(userHandle)
		if decErr != nil {
			return nil, decErr
		}
		user, rows, loadErr := m.loadWebAuthnUser(ctx, ps, adminID)
		if loadErr != nil {
			return nil, loadErr
		}
		row := findCredentialByRawID(rows, rawID)
		if row == nil {
			return nil, ErrPasskeyVerificationFailed
		}
		matchedRow = row
		matchedAdmin = user.admin
		return user, nil
	}
	_, cred, err := wa.ValidatePasskeyLogin(handler, sess, parsed)
	if err != nil || matchedRow == nil || matchedAdmin == nil {
		return nil, m.handlePasskeyLoginFailure(ctx, matchedAdmin, clientIP, ErrPasskeyVerificationFailed)
	}
	if err := m.recordPasskeyAssertionUse(ctx, ps, matchedAdmin, matchedRow, cred, "login", clientIP); err != nil {
		return nil, m.handlePasskeyLoginFailure(ctx, matchedAdmin, clientIP, err)
	}

	_, _ = m.store.DeleteExpiredSessions(ctx, m.Now())
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	currentAdmin, err := m.store.GetAdminByID(ctx, matchedAdmin.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	var stepUpExpiresAt *time.Time
	// Read the ceremony's own authenticator data UV flag (not latched cred.Flags.UserVerified).
	if parsed != nil && parsed.Response.AuthenticatorData.Flags.HasUserVerified() {
		exp := m.Now().Add(m.stepUpTTL)
		stepUpExpiresAt = &exp
	}
	res, err := m.issueSessionWithStepUp(ctx, currentAdmin, userAgent, stepUpExpiresAt)
	if err != nil {
		return nil, err
	}
	_ = m.audit.Record(ctx, currentAdmin.Username, "auth.login.success", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
		"method":     "passkey",
		"passkey_id": matchedRow.ID,
		"client_ip":  clientIP,
	})
	return res, nil
}

// BeginPasskeyStepUp starts a 1-touch WebAuthn step-up ceremony scoped to adminID and sessionID.
func (m *Manager) BeginPasskeyStepUp(ctx context.Context, adminID, sessionID int64) (string, *protocol.CredentialAssertion, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return "", nil, err
	}
	user, rows, err := m.loadWebAuthnUser(ctx, ps, adminID)
	if err != nil {
		return "", nil, err
	}
	if len(rows) == 0 {
		return "", nil, ErrNoPasskeysRegistered
	}
	assertion, sess, err := wa.BeginLogin(
		user,
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return "", nil, fmt.Errorf("auth: begin passkey step-up: %w", err)
	}
	token, err := m.savePasskeyChallenge(ctx, ps, store.WebAuthnPurposeStepUp, &adminID, &sessionID, sess)
	if err != nil {
		return "", nil, err
	}
	return token, assertion, nil
}

// FinishPasskeyStepUp verifies a step-up assertion obeying stepUpBackoff and session ownership,
// updates credential usage, extends sessions.step_up_expires_at, and records an audit entry.
func (m *Manager) FinishPasskeyStepUp(
	ctx context.Context,
	adminID, sessionID int64,
	actor, challengeToken, clientIP string,
	parsed *protocol.ParsedCredentialAssertionData,
) (time.Time, error) {
	wa, ps, err := m.requirePasskeys()
	if err != nil {
		return time.Time{}, err
	}
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return time.Time{}, err
	}
	if backoffErr := m.checkStepUpBackoff(ctx, admin, clientIP); backoffErr != nil {
		return time.Time{}, backoffErr
	}
	sess, err := m.consumePasskeyChallenge(ctx, ps, challengeToken, store.WebAuthnPurposeStepUp, &adminID, &sessionID)
	if err != nil {
		return time.Time{}, m.handleInvalidPasskeyStepUpChallenge(ctx, admin, actor, clientIP, err)
	}
	user, rows, err := m.loadWebAuthnUser(ctx, ps, adminID)
	if err != nil {
		return time.Time{}, err
	}
	cred, err := wa.ValidateLogin(user, sess, parsed)
	if err != nil {
		return time.Time{}, m.handlePasskeyStepUpFailure(ctx, sessionID, admin, "passkey_verification_failed", clientIP, ErrPasskeyVerificationFailed)
	}
	matchedRow := findCredentialByRawID(rows, cred.ID)
	if matchedRow == nil {
		return time.Time{}, m.handlePasskeyStepUpFailure(ctx, sessionID, admin, "credential_not_owned", clientIP, ErrPasskeyVerificationFailed)
	}
	if err := m.recordPasskeyAssertionUse(ctx, ps, admin, matchedRow, cred, "step_up", clientIP); err != nil {
		if errors.Is(err, ErrPasskeyCloneDetected) || errors.Is(err, ErrPasskeyVerificationFailed) {
			return time.Time{}, m.handlePasskeyStepUpFailure(ctx, sessionID, admin, "clone_or_sign_count_error", clientIP, err)
		}
		return time.Time{}, fmt.Errorf("auth: update passkey usage during step-up: %w", err)
	}

	expiresAt := m.Now().Add(m.stepUpTTL)
	if suStore, ok := m.store.(sessionStepUpStore); ok {
		if err := suStore.SetSessionStepUpExpiresAt(ctx, sessionID, admin.ID, expiresAt); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return time.Time{}, ErrUnauthenticated
			}
			return time.Time{}, fmt.Errorf("auth: persist passkey step-up window: %w", err)
		}
	}
	m.resetStepUpBackoff(admin.ID)
	m.resetStepUpFailures(sessionID)
	_ = m.audit.Record(ctx, actor, "auth.step_up.verified", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"method":     "passkey",
		"passkey_id": matchedRow.ID,
		"action":     "session.step_up",
	})
	return expiresAt, nil
}

// RecordPasskeyStepUpFailure checks step-up backoff and records a failed passkey
// step-up attempt (such as a malformed assertion payload rejected before
// FinishPasskeyStepUp) against both per-account backoff and session revocation.
func (m *Manager) RecordPasskeyStepUpFailure(ctx context.Context, adminID, sessionID int64, clientIP, reason string) error {
	if _, _, err := m.requirePasskeys(); err != nil {
		return err
	}
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return err
	}
	if backoffErr := m.checkStepUpBackoff(ctx, admin, clientIP); backoffErr != nil {
		return backoffErr
	}
	return m.handlePasskeyStepUpFailure(ctx, sessionID, admin, reason, clientIP, ErrPasskeyVerificationFailed)
}

func (m *Manager) handlePasskeyLoginFailure(ctx context.Context, matchedAdmin *store.Admin, clientIP string, err error) error {
	if matchedAdmin == nil {
		m.recordLoginFailure(ctx, "anonymous", "auth", "", "passkey_verification_failed", clientIP)
		return err
	}
	var reason string
	switch {
	case errors.Is(err, ErrPasskeyCloneDetected):
		reason = "passkey_clone_detected"
	case errors.Is(err, ErrPasskeyVerificationFailed):
		reason = "passkey_verification_failed"
	default:
		return err
	}
	m.recordLoginFailure(ctx, matchedAdmin.Username, "admin", strconv.FormatInt(matchedAdmin.ID, 10), reason, clientIP)
	return &PasskeyLoginFailureError{Username: matchedAdmin.Username, Err: err}
}

func (m *Manager) handleInvalidPasskeyStepUpChallenge(ctx context.Context, admin *store.Admin, actor, clientIP string, err error) error {
	if errors.Is(err, ErrInvalidPasskeyChallenge) {
		alertAdmin, alertDelay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
		if alertAdmin != nil && alertDelay > 0 {
			m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
		}
	}
	_ = m.audit.Record(ctx, actor, "auth.step_up.failed", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"reason": "invalid_challenge",
		"action": "session.step_up",
	})
	return err
}

func (m *Manager) handlePasskeyStepUpFailure(
	ctx context.Context,
	sessionID int64,
	admin *store.Admin,
	reason, clientIP string,
	retErr error,
) error {
	alertAdmin, alertDelay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, reason, "session.step_up")
	if revErr != nil {
		return revErr
	}
	if sessionID > 0 {
		return &StepUpFailureError{Err: retErr, AttemptsRemaining: remaining, RetryAfter: alertDelay}
	}
	return retErr
}

func (m *Manager) recordPasskeyAssertionUse(
	ctx context.Context,
	ps webAuthnStore,
	admin *store.Admin,
	row *store.WebAuthnCredential,
	cred *webauthn.Credential,
	flow, clientIP string,
) error {
	if cred.Authenticator.CloneWarning {
		_ = m.audit.Record(ctx, admin.Username, "auth.passkey.clone_detected", "passkey", strconv.FormatInt(row.ID, 10), map[string]any{
			"admin_id":  admin.ID,
			"flow":      flow,
			"client_ip": clientIP,
			"old_count": row.SignCount,
			"new_count": cred.Authenticator.SignCount,
		})
		return ErrPasskeyCloneDetected
	}
	if err := ps.UpdateWebAuthnCredentialUsage(
		ctx,
		row.ID,
		admin.ID,
		cred.Authenticator.SignCount,
		cred.Flags.BackupEligible,
		cred.Flags.BackupState,
		m.Now(),
	); err != nil {
		if errors.Is(err, store.ErrWebAuthnSignCountRegression) {
			_ = m.audit.Record(ctx, admin.Username, "auth.passkey.clone_detected", "passkey", strconv.FormatInt(row.ID, 10), map[string]any{
				"admin_id":  admin.ID,
				"flow":      flow,
				"client_ip": clientIP,
				"reason":    "sign_count_regression",
			})
			return ErrPasskeyCloneDetected
		}
		if errors.Is(err, store.ErrNotFound) {
			return ErrPasskeyVerificationFailed
		}
		return err
	}
	return nil
}

func findCredentialByRawID(rows []store.WebAuthnCredential, rawID []byte) *store.WebAuthnCredential {
	for i := range rows {
		if bytes.Equal(rows[i].CredentialID, rawID) {
			return &rows[i]
		}
	}
	return nil
}
