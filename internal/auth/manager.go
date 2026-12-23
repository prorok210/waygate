package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/store"
)

const (
	// RoleOwner grants full control-plane privileges.
	RoleOwner = store.AdminRoleOwner
	// RoleOperator grants operational privileges (nodes, chains, gateways, users, mirrors, DNS, alerts).
	RoleOperator = store.AdminRoleOperator
	// RoleViewer grants read-only access without secret reveals or mutations.
	RoleViewer = store.AdminRoleViewer

	// MaxStepUpFailuresPerSession bounds consecutive failed step-up attempts before revoking a session.
	MaxStepUpFailuresPerSession = 8
	maxStepUpFailuresPerSession = MaxStepUpFailuresPerSession
	maxStepUpFailureSessions    = 4096
	stepUpRevocationTimeout     = 5 * time.Second
)

var (
	// ErrInvalidCredentials indicates wrong username/password or verification code.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	// ErrTOTPAlreadyEnabled indicates TOTP 2FA is already active on the admin account.
	ErrTOTPAlreadyEnabled = errors.New("auth: TOTP is already enabled")
	// ErrTOTPNotSetup indicates TOTP setup has not been initiated prior to enable.
	ErrTOTPNotSetup = errors.New("auth: TOTP setup is required before enabling")
	// ErrTOTPNotEnabled indicates TOTP is not enabled on the admin account.
	ErrTOTPNotEnabled = errors.New("auth: TOTP is not enabled")
	// ErrTOTPBackoff indicates repeated failed TOTP verifications triggered per-account backoff.
	ErrTOTPBackoff = errors.New("auth: too many TOTP verification failures")
	// ErrStepUpSessionRevoked indicates the session was revoked after consecutive failed step-up attempts.
	ErrStepUpSessionRevoked = errors.New("auth: session revoked after repeated failed step-up attempts")
	// ErrInvalidUsername indicates a malformed admin username.
	ErrInvalidUsername = errors.New("auth: invalid username")
	// ErrInvalidRole indicates an unsupported admin RBAC role.
	ErrInvalidRole = errors.New("auth: invalid role")
	// ErrEncryptionRequired indicates an encryption box is missing for TOTP operations.
	ErrEncryptionRequired = errors.New("auth: encryption box is required")
)

// TOTPBackoffError wraps ErrTOTPBackoff with the remaining cooldown duration.
type TOTPBackoffError struct {
	RetryAfter time.Duration
}

func (e *TOTPBackoffError) Error() string {
	return ErrTOTPBackoff.Error()
}

func (e *TOTPBackoffError) Unwrap() error {
	return ErrTOTPBackoff
}

// StepUpFailureError wraps a step-up verification failure with the remaining attempts
// before session revocation and any newly triggered progressive cooldown delay.
type StepUpFailureError struct {
	Err               error
	AttemptsRemaining int
	RetryAfter        time.Duration
}

func (e *StepUpFailureError) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *StepUpFailureError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// TOTPBackoffHook is invoked when repeated TOTP verification failures trigger per-account backoff.
type TOTPBackoffHook func(ctx context.Context, admin AdminIdentity, clientIP string, retryAfter time.Duration)

// ValidateAdminRole normalizes and validates an admin RBAC role.
func ValidateAdminRole(raw string) (string, error) {
	role := strings.ToLower(strings.TrimSpace(raw))
	if !store.ValidAdminRole(role) {
		return "", fmt.Errorf("%w: must be 'owner', 'operator', or 'viewer'", ErrInvalidRole)
	}
	return role, nil
}

func roleRank(role string) int {
	switch role {
	case RoleOwner:
		return 3
	case RoleOperator:
		return 2
	case RoleViewer:
		return 1
	default:
		return 0
	}
}

// RoleAtLeast reports whether actual meets or exceeds the required RBAC role.
// Unknown or empty roles fail closed and return false.
func RoleAtLeast(actual, required string) bool {
	reqRank := roleRank(required)
	if reqRank == 0 {
		return false
	}
	return roleRank(actual) >= reqRank
}

// Store is the minimal persistence interface required by Manager.
type Store interface {
	AuditStore
	CreateAdmin(ctx context.Context, a *store.Admin) error
	GetAdminByID(ctx context.Context, id int64) (*store.Admin, error)
	GetAdminByUsername(ctx context.Context, username string) (*store.Admin, error)
	UpdateAdminPassword(ctx context.Context, id int64, passwordHash string) error
	UpdateAdminTOTP(ctx context.Context, id int64, secretEnc string, enabled bool, recoveryHashesJSON string) error

	CreateSession(ctx context.Context, sess *store.Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*store.Session, error)
	ListActiveSessionsByAdminID(ctx context.Context, adminID int64, now time.Time) ([]store.Session, error)
	TouchSession(ctx context.Context, id int64, seenAt time.Time) error
	DeleteSessionByIDForAdmin(ctx context.Context, sessionID, adminID int64) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	DeleteSessionsByAdminID(ctx context.Context, adminID int64) (int64, error)
	DeleteOtherSessionsByAdminID(ctx context.Context, adminID, keepSessionID int64) (int64, error)
	DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error)
}

var _ Store = (*store.Store)(nil)

// totpReplayStore is an optional extension interface satisfied by *store.Store
// to persist TOTP replay watermarks in PostgreSQL across process restarts.
type totpReplayStore interface {
	AdvanceAdminTOTPLastStep(ctx context.Context, adminID, step int64) (bool, error)
}

var _ totpReplayStore = (*store.Store)(nil)

// passwordRotateStore is an optional extension interface satisfied by *store.Store
// to atomically update an admin's password hash, revoke existing sessions, and
// optionally insert a fresh session inside a single PostgreSQL transaction.
type passwordRotateStore interface {
	ChangeAdminPasswordAndRotateSession(ctx context.Context, adminID int64, passwordHash string, newSess *store.Session) error
}

var _ passwordRotateStore = (*store.Store)(nil)

// totpRotateStore is an optional extension interface satisfied by *store.Store
// to atomically update an admin's TOTP state, revoke existing sessions, and
// optionally insert a fresh session inside a single PostgreSQL transaction.
type totpRotateStore interface {
	UpdateAdminTOTPAndRotateSession(
		ctx context.Context,
		adminID int64,
		secretEnc string,
		enabled bool,
		recoveryHashesJSON string,
		totpLastStep *int64,
		newSess *store.Session,
	) (int64, error)
}

var _ totpRotateStore = (*store.Store)(nil)

// sessionStepUpStore is an optional extension interface satisfied by *store.Store
// to persist session-scoped step-up grace window expirations across requests/restarts.
type sessionStepUpStore interface {
	SetSessionStepUpExpiresAt(ctx context.Context, sessionID, adminID int64, expiresAt time.Time) error
}

var _ sessionStepUpStore = (*store.Store)(nil)

type sessionStepUpClearStore interface {
	ClearSessionStepUpExpiresAt(ctx context.Context, sessionID, adminID int64) error
}

var _ sessionStepUpClearStore = (*store.Store)(nil)

type sessionExtendStore interface {
	TouchSessionAndExtend(ctx context.Context, id int64, seenAt, expiresAt time.Time) error
}

var _ sessionExtendStore = (*store.Store)(nil)

type recoveryCodesStore interface {
	ReplaceAdminRecoveryCodes(ctx context.Context, adminID int64, recoveryHashesJSON string) error
}

var _ recoveryCodesStore = (*store.Store)(nil)

// adminRoleStore is an optional extension interface satisfied by *store.Store
// to atomically update an admin's RBAC role while enforcing the last-owner invariant.
type adminRoleStore interface {
	UpdateAdminRole(ctx context.Context, id int64, role string) (string, error)
}

var _ adminRoleStore = (*store.Store)(nil)

// Cipher encrypts and decrypts sensitive TOTP secrets and recovery hashes stored in PostgreSQL.
type Cipher interface {
	EncryptString(plaintext string) (string, error)
	DecryptString(encoded string) (string, error)
}

// ManagerConfig configures the authentication and session manager.
type ManagerConfig struct {
	Store                Store
	Cipher               Cipher
	SessionTTL           time.Duration
	SessionMaxTTL        time.Duration
	SessionTouchInterval time.Duration
	ChallengeTTL         time.Duration
	StepUpGraceWindow    time.Duration
	Issuer               string
	WebAuthnRPID         string
	WebAuthnRPOrigins    []string
	WebAuthnRPName       string
	Now                  func() time.Time
	Argon2MaxConcurrency int
	Argon2AcquireTimeout time.Duration
	TOTPBackoff          *ratelimit.AccountBackoff
	OnTOTPBackoff        TOTPBackoffHook
}

// AdminIdentity is the safe, secret-free representation of an authenticated admin.
type AdminIdentity struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
}

// AuthContext holds the verified session (or scoped API token) and admin identity for a request.
//
//nolint:revive // AuthContext is part of the exported cross-package API consumed by internal/server.
type AuthContext struct {
	Admin           AdminIdentity
	Session         store.Session
	SessionExtended bool
	IsPAT           bool
	APITokenID      int64
	APITokenName    string
	APITokenPrefix  string
	APITokenScopes  []string
}

// LoginResult is returned by Login and CompleteTOTP.
type LoginResult struct {
	Authenticated  bool
	TOTPRequired   bool
	ChallengeToken string
	SessionToken   string
	CSRFToken      string
	ExpiresAt      time.Time
	Admin          AdminIdentity
}

// TOTPSetupResult is returned by BeginTOTPSetup.
type TOTPSetupResult struct {
	Secret     string
	OTPAuthURI string
}

// Manager coordinates Argon2id authentication, PostgreSQL sessions, TOTP 2FA,
// recovery codes, and secret-free audit logging.
type Manager struct {
	store                Store
	cipher               Cipher
	sessionTTL           time.Duration
	sessionMaxTTL        time.Duration
	sessionTouchInterval time.Duration
	stepUpTTL            time.Duration
	issuer               string
	now                  func() time.Time
	audit                *AuditLogger
	challenges           *challengeStore
	replay               *totpReplayGuard
	totpBackoff          *ratelimit.AccountBackoff
	stepUpBackoff        *ratelimit.AccountBackoff
	webauthn             *webauthn.WebAuthn
	hashSem              chan struct{}
	hashAcquireTimeout   time.Duration

	hookMu        sync.RWMutex
	onTOTPBackoff TOTPBackoffHook

	stepUpFailMu    sync.Mutex
	stepUpFailures  map[int64]int
	stepUpFailAdmin map[int64]int64

	totpMu sync.Mutex // serializes TOTP/recovery-code state transitions per process
}

// NewManager validates configuration and constructs a Manager.
func resolveSessionTimings(cfg ManagerConfig) (sessionTTL, sessionMaxTTL, touchInterval, stepUpTTL time.Duration) {
	sessionTTL = cfg.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = DefaultSessionTTL
	}
	sessionMaxTTL = cfg.SessionMaxTTL
	if sessionMaxTTL <= 0 {
		sessionMaxTTL = DefaultSessionMaxTTL
	}
	if sessionMaxTTL < sessionTTL {
		sessionMaxTTL = sessionTTL
	}
	touchInterval = cfg.SessionTouchInterval
	if touchInterval <= 0 {
		touchInterval = DefaultSessionTouchInterval
	}
	stepUpTTL = cfg.StepUpGraceWindow
	if stepUpTTL <= 0 {
		stepUpTTL = DefaultStepUpGraceWindow
	}
	return sessionTTL, sessionMaxTTL, touchInterval, stepUpTTL
}

func NewManager(cfg ManagerConfig) (*Manager, error) {
	if cfg.Store == nil {
		return nil, errors.New("auth: store is required")
	}
	sessionTTL, sessionMaxTTL, sessionTouchInterval, stepUpTTL := resolveSessionTimings(cfg)
	issuer := strings.TrimSpace(cfg.Issuer)
	if issuer == "" {
		issuer = TOTPIssuer
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	var hashSem chan struct{}
	switch {
	case cfg.Argon2MaxConcurrency > 0:
		hashSem = make(chan struct{}, cfg.Argon2MaxConcurrency)
	case defaultArgon2Override.Load():
		hashSem = getDefaultArgon2Sem()
	default:
		hashSem = make(chan struct{}, DefaultArgon2MaxConcurrency)
	}
	hashAcquireTimeout := cfg.Argon2AcquireTimeout
	if hashAcquireTimeout <= 0 {
		hashAcquireTimeout = DefaultArgon2AcquireTimeout
	}
	// Pre-initialize the runtime dummy password hash eagerly so the first
	// unknown-username login does not suffer a 2x Argon2id timing anomaly.
	_, _ = ensureDummyHash()

	totpBackoff := cfg.TOTPBackoff
	if totpBackoff == nil {
		totpBackoff = ratelimit.NewAccountBackoff(ratelimit.AccountBackoffConfig{
			Threshold:  5,
			BaseDelay:  10 * time.Second,
			Multiplier: 3,
			MaxDelay:   5 * time.Minute,
			Now:        nowFn,
		})
	}

	stepUpBackoff := ratelimit.NewAccountBackoff(ratelimit.AccountBackoffConfig{
		Threshold:  3,
		BaseDelay:  2 * time.Second,
		Multiplier: 3,
		MaxDelay:   5 * time.Minute,
		Now:        nowFn,
	})

	wa, err := initWebAuthn(cfg)
	if err != nil {
		return nil, err
	}

	return &Manager{
		store:                cfg.Store,
		cipher:               cfg.Cipher,
		sessionTTL:           sessionTTL,
		sessionMaxTTL:        sessionMaxTTL,
		sessionTouchInterval: sessionTouchInterval,
		stepUpTTL:            stepUpTTL,
		issuer:               issuer,
		now:                  nowFn,
		audit:                NewAuditLogger(cfg.Store, nowFn),
		challenges:           newChallengeStore(cfg.ChallengeTTL, maxPendingChallenges),
		replay:               newTOTPReplayGuard(),
		totpBackoff:          totpBackoff,
		stepUpBackoff:        stepUpBackoff,
		webauthn:             wa,
		onTOTPBackoff:        cfg.OnTOTPBackoff,
		stepUpFailures:       make(map[int64]int),
		stepUpFailAdmin:      make(map[int64]int64),
		hashSem:              hashSem,
		hashAcquireTimeout:   hashAcquireTimeout,
	}, nil
}

// SetOnTOTPBackoff registers an optional callback invoked when repeated TOTP failures trigger backoff.
func (m *Manager) SetOnTOTPBackoff(hook TOTPBackoffHook) {
	if m == nil {
		return
	}
	m.hookMu.Lock()
	m.onTOTPBackoff = hook
	m.hookMu.Unlock()
}

func (m *Manager) notifyTOTPBackoff(ctx context.Context, admin *store.Admin, clientIP string, retryAfter time.Duration) {
	m.hookMu.RLock()
	hook := m.onTOTPBackoff
	m.hookMu.RUnlock()
	if hook == nil || admin == nil {
		return
	}
	hook(ctx, AdminIdentity{
		ID:          admin.ID,
		Username:    admin.Username,
		Role:        admin.Role,
		TOTPEnabled: admin.TOTPEnabled,
	}, clientIP, retryAfter)
}

// Audit returns the Manager's redacting audit logger.
func (m *Manager) Audit() *AuditLogger {
	return m.audit
}

// Now returns the Manager's current UTC time.
func (m *Manager) Now() time.Time {
	return m.now().UTC()
}

// SessionMaxTTL returns the configured absolute maximum session lifetime.
func (m *Manager) SessionMaxTTL() time.Duration {
	if m == nil {
		return 0
	}
	return m.sessionMaxTTL
}

// CreateAdmin validates username & password strength, hashes the password with Argon2id,
// persists the admin record with the owner role, and writes a sanitized audit log entry attributed to "system".
func (m *Manager) CreateAdmin(ctx context.Context, username, password string) (*AdminIdentity, error) {
	return m.CreateAdminWithActorAndRole(ctx, "system", username, password, RoleOwner)
}

// CreateAdminWithActor behaves like CreateAdmin while attributing the audit entry to actor
// (defaulting to "system" when empty), avoiding duplicate system/operator audit records.
func (m *Manager) CreateAdminWithActor(ctx context.Context, actor, username, password string) (*AdminIdentity, error) {
	return m.CreateAdminWithActorAndRole(ctx, actor, username, password, RoleOwner)
}

// CreateAdminWithActorAndRole validates username, role, and password strength, hashes the password
// with Argon2id, persists the admin record, and writes a secret-free audit log entry.
func (m *Manager) CreateAdminWithActorAndRole(ctx context.Context, actor, username, password, role string) (*AdminIdentity, error) {
	cleanUser, err := ValidateAdminUsername(username)
	if err != nil {
		return nil, err
	}
	cleanRole := role
	if strings.TrimSpace(cleanRole) == "" {
		cleanRole = RoleOwner
	}
	cleanRole, err = ValidateAdminRole(cleanRole)
	if err != nil {
		return nil, err
	}
	hash, err := hashPasswordWithSem(ctx, password, m.hashSem, m.hashAcquireTimeout)
	if err != nil {
		return nil, err
	}
	now := m.Now()
	admin := &store.Admin{
		Username:           cleanUser,
		Role:               cleanRole,
		PasswordHash:       hash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := m.store.CreateAdmin(ctx, admin); err != nil {
		return nil, err
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "admin.create", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"username": admin.Username,
		"role":     admin.Role,
	})
	return &AdminIdentity{
		ID:          admin.ID,
		Username:    admin.Username,
		Role:        admin.Role,
		TOTPEnabled: admin.TOTPEnabled,
	}, nil
}

// UpdateAdminRoleWithActor updates an admin's RBAC role while preserving the last-owner invariant,
// returning the previous role on success.
func (m *Manager) UpdateAdminRoleWithActor(ctx context.Context, actor string, adminID int64, role string) (string, error) {
	cleanRole, err := ValidateAdminRole(role)
	if err != nil {
		return "", err
	}
	rs, ok := m.store.(adminRoleStore)
	if !ok {
		return "", errors.New("auth: store does not support role updates")
	}
	prevRole, err := rs.UpdateAdminRole(ctx, adminID, cleanRole)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "admin.role.update", "admin", strconv.FormatInt(adminID, 10), map[string]any{
		"previous_role": prevRole,
		"role":          cleanRole,
	})
	return prevRole, nil
}

// ResetAdminPassword enforces strong password policy, rotates the Argon2id hash,
// revokes all pending TOTP login challenges, and revokes all active sessions for that admin.
func (m *Manager) ResetAdminPassword(ctx context.Context, adminID int64, newPassword string) error {
	return m.ResetAdminPasswordWithActor(ctx, "system", adminID, newPassword, nil)
}

// ResetAdminPasswordWithActor behaves like ResetAdminPassword while attributing the audit
// entry to actor (defaulting to "system" when empty) and attaching optional safe metadata.
func (m *Manager) ResetAdminPasswordWithActor(ctx context.Context, actor string, adminID int64, newPassword string, meta map[string]any) error {
	hash, err := hashPasswordWithSem(ctx, newPassword, m.hashSem, m.hashAcquireTimeout)
	if err != nil {
		return err
	}

	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	if rotStore, ok := m.store.(passwordRotateStore); ok {
		if err := rotStore.ChangeAdminPasswordAndRotateSession(ctx, adminID, hash, nil); err != nil {
			return err
		}
		m.challenges.revokeAdmin(adminID)
	} else {
		if err := m.store.UpdateAdminPassword(ctx, adminID, hash); err != nil {
			return err
		}
		m.challenges.revokeAdmin(adminID)
		if _, err := m.store.DeleteSessionsByAdminID(ctx, adminID); err != nil {
			return fmt.Errorf("auth: revoke sessions on password reset: %w", err)
		}
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "admin.password.reset", "admin", strconv.FormatInt(adminID, 10), meta)
	return nil
}

// HasActiveStepUp reports whether sess carries an unexpired step-up verification grace window.
func (m *Manager) HasActiveStepUp(sess store.Session) bool {
	if sess.StepUpExpiresAt == nil {
		return false
	}
	return m.Now().Before(*sess.StepUpExpiresAt)
}

// StepUpSecondsRemaining returns the remaining step-up elevation TTL in seconds (rounded up), or 0.
func (m *Manager) StepUpSecondsRemaining(sess store.Session) int {
	if sess.StepUpExpiresAt == nil {
		return 0
	}
	rem := sess.StepUpExpiresAt.Sub(m.Now())
	if rem <= 0 {
		return 0
	}
	return int(math.Ceil(rem.Seconds()))
}

// ClearStepUp immediately clears step-up elevation on sessionID owned by adminID and audits the lock.
func (m *Manager) ClearStepUp(ctx context.Context, sessionID, adminID int64, actor string) error {
	cs, ok := m.store.(sessionStepUpClearStore)
	if !ok {
		return errors.New("auth: store does not support clearing step-up elevation")
	}
	if err := cs.ClearSessionStepUpExpiresAt(ctx, sessionID, adminID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrUnauthenticated
		}
		return err
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "auth.step_up.locked", "session", strconv.FormatInt(sessionID, 10), map[string]any{
		"admin_id": adminID,
	})
	return nil
}

// UnlockAdmin clears in-memory TOTP, step-up backoff, and per-session step-up failure counters for adminID.
func (m *Manager) UnlockAdmin(adminID int64) {
	if m == nil || adminID <= 0 {
		return
	}
	m.resetTOTPBackoff(adminID)
	m.resetStepUpBackoff(adminID)
	m.challenges.revokeAdmin(adminID)
	m.stepUpFailMu.Lock()
	for sessID, ownerID := range m.stepUpFailAdmin {
		if ownerID == adminID {
			delete(m.stepUpFailures, sessID)
			delete(m.stepUpFailAdmin, sessID)
		}
	}
	m.stepUpFailMu.Unlock()
}

// VerifyStepUp re-authenticates adminID using their password and (when TOTP 2FA is enabled)
// either a live TOTP code (with persistent replay guard) or a single-use recovery code.
// On success, when sessionID > 0 and the store supports step-up persistence, it records
// a bounded grace window (default 10m) on the session and returns its UTC expiry timestamp.
func (m *Manager) VerifyStepUp(ctx context.Context, sessionID, adminID int64, password, totpCode, action string) (time.Time, error) {
	return m.VerifyStepUpWithIP(ctx, sessionID, adminID, password, totpCode, action, "")
}

// VerifyStepUpWithIP behaves like VerifyStepUp while attributing TOTP throttling and
// backoff alert telemetry to clientIP.
func (m *Manager) VerifyStepUpWithIP(ctx context.Context, sessionID, adminID int64, password, totpCode, action, clientIP string) (time.Time, error) {
	if strings.TrimSpace(action) == "" {
		action = "session.step_up"
	}
	verifiedAdmin, alertAdmin, alertDelay, err := m.verifyStepUpPreLock(ctx, sessionID, adminID, password, totpCode, action, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	if err != nil {
		return time.Time{}, err
	}

	expiresAt, alertAdmin, alertDelay, err := m.completeStepUpLocked(ctx, sessionID, verifiedAdmin, totpCode, action, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	return expiresAt, err
}

func (m *Manager) completeStepUpLocked(
	ctx context.Context,
	sessionID int64,
	verifiedAdmin *store.Admin,
	totpCode, action, clientIP string,
) (time.Time, *store.Admin, time.Duration, error) {
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	currentAdmin, method, alertAdmin, alertDelay, err := m.verifyStepUpLocked(ctx, sessionID, verifiedAdmin, totpCode, action, clientIP)
	if err != nil {
		return time.Time{}, alertAdmin, alertDelay, err
	}

	expiresAt := m.Now().Add(m.stepUpTTL)
	if sessionID > 0 {
		if suStore, ok := m.store.(sessionStepUpStore); ok {
			if err := suStore.SetSessionStepUpExpiresAt(ctx, sessionID, currentAdmin.ID, expiresAt); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return time.Time{}, nil, 0, ErrUnauthenticated
				}
				return time.Time{}, nil, 0, fmt.Errorf("auth: persist step-up window: %w", err)
			}
		}
		m.resetStepUpFailures(sessionID)
	}

	_ = m.audit.Record(ctx, currentAdmin.Username, "auth.step_up.verified", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
		"method": method,
		"action": action,
	})
	return expiresAt, nil, 0, nil
}

func (m *Manager) checkTOTPBackoff(ctx context.Context, admin *store.Admin, clientIP string) error {
	backoffKey := strconv.FormatInt(admin.ID, 10)
	if allowed, retryAfter := m.totpBackoff.Check(backoffKey); !allowed {
		_ = m.audit.Record(ctx, admin.Username, "auth.totp.throttled", "admin", backoffKey, map[string]any{
			"client_ip":       clientIP,
			"retry_after_sec": int(retryAfter.Seconds()),
		})
		return &TOTPBackoffError{RetryAfter: retryAfter}
	}
	return nil
}

func (m *Manager) recordTOTPBackoffFailure(ctx context.Context, admin *store.Admin, clientIP string) (*store.Admin, time.Duration) {
	backoffKey := strconv.FormatInt(admin.ID, 10)
	delay := m.totpBackoff.RecordFailure(backoffKey)
	if delay <= 0 {
		return nil, 0
	}
	_ = m.audit.Record(ctx, admin.Username, "auth.totp.backoff_triggered", "admin", backoffKey, map[string]any{
		"client_ip":       clientIP,
		"retry_after_sec": int(delay.Seconds()),
	})
	return admin, delay
}

func (m *Manager) resetTOTPBackoff(adminID int64) {
	m.totpBackoff.Reset(strconv.FormatInt(adminID, 10))
}

func (m *Manager) checkStepUpBackoff(ctx context.Context, admin *store.Admin, clientIP string) error {
	// Honor cross-session per-account TOTP backoff tripped by login, password change, or TOTP disable.
	if err := m.checkTOTPBackoff(ctx, admin, clientIP); err != nil {
		return err
	}
	backoffKey := strconv.FormatInt(admin.ID, 10)
	if allowed, retryAfter := m.stepUpBackoff.Check(backoffKey); !allowed {
		_ = m.audit.Record(ctx, admin.Username, "auth.step_up.throttled", "admin", backoffKey, map[string]any{
			"client_ip":       clientIP,
			"retry_after_sec": int(math.Ceil(retryAfter.Seconds())),
		})
		return &TOTPBackoffError{RetryAfter: retryAfter}
	}
	return nil
}

func (m *Manager) recordStepUpBackoffFailure(ctx context.Context, admin *store.Admin, clientIP string) (*store.Admin, time.Duration) {
	backoffKey := strconv.FormatInt(admin.ID, 10)
	delay := m.stepUpBackoff.RecordFailure(backoffKey)
	if delay <= 0 {
		return nil, 0
	}
	_ = m.audit.Record(ctx, admin.Username, "auth.step_up.backoff_triggered", "admin", backoffKey, map[string]any{
		"client_ip":       clientIP,
		"retry_after_sec": int(math.Ceil(delay.Seconds())),
	})
	return admin, delay
}

func (m *Manager) resetStepUpBackoff(adminID int64) {
	if m.stepUpBackoff != nil {
		m.stepUpBackoff.Reset(strconv.FormatInt(adminID, 10))
	}
}

func (m *Manager) recordStepUpFailure(ctx context.Context, sessionID int64, admin *store.Admin, reason, action string) (int, error) {
	baseCtx := ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(baseCtx), stepUpRevocationTimeout)
	defer cancel()

	_ = m.audit.Record(revokeCtx, admin.Username, "auth.step_up.failed", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"reason": reason,
		"action": action,
	})
	if sessionID <= 0 {
		return 0, nil
	}
	failures := m.incrementStepUpFailures(sessionID, admin.ID)
	if failures < maxStepUpFailuresPerSession {
		return maxStepUpFailuresPerSession - failures, nil
	}
	delErr := m.store.DeleteSessionByIDForAdmin(revokeCtx, sessionID, admin.ID)
	deleted := delErr == nil || errors.Is(delErr, store.ErrNotFound)
	if deleted {
		m.resetStepUpFailures(sessionID)
	}
	_ = m.audit.Record(revokeCtx, admin.Username, "auth.step_up.session_revoked", "session", strconv.FormatInt(sessionID, 10), map[string]any{
		"admin_id": admin.ID,
		"failures": failures,
		"reason":   reason,
		"action":   action,
		"deleted":  deleted,
	})
	return 0, ErrStepUpSessionRevoked
}

func (m *Manager) incrementStepUpFailures(sessionID, adminID int64) int {
	m.stepUpFailMu.Lock()
	defer m.stepUpFailMu.Unlock()
	if m.stepUpFailures == nil {
		m.stepUpFailures = make(map[int64]int)
	}
	if m.stepUpFailAdmin == nil {
		m.stepUpFailAdmin = make(map[int64]int64)
	}
	if _, ok := m.stepUpFailures[sessionID]; !ok && len(m.stepUpFailures) >= maxStepUpFailureSessions {
		for k := range m.stepUpFailures {
			delete(m.stepUpFailures, k)
			delete(m.stepUpFailAdmin, k)
			break
		}
	}
	m.stepUpFailures[sessionID]++
	if adminID > 0 {
		m.stepUpFailAdmin[sessionID] = adminID
	}
	return m.stepUpFailures[sessionID]
}

func (m *Manager) resetStepUpFailures(sessionID int64) {
	if sessionID <= 0 {
		return
	}
	m.stepUpFailMu.Lock()
	delete(m.stepUpFailures, sessionID)
	delete(m.stepUpFailAdmin, sessionID)
	m.stepUpFailMu.Unlock()
}

func (m *Manager) verifyStepUpPreLock(ctx context.Context, sessionID, adminID int64, password, totpCode, action, clientIP string) (*store.Admin, *store.Admin, time.Duration, error) {
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, 0, ErrUnauthenticated
		}
		return nil, nil, 0, err
	}
	if admin.TOTPEnabled && m.cipher == nil {
		return nil, nil, 0, ErrEncryptionRequired
	}
	if backoffErr := m.checkStepUpBackoff(ctx, admin, clientIP); backoffErr != nil {
		return nil, nil, 0, backoffErr
	}

	pwdOK, err := verifyPasswordWithSem(ctx, password, admin.PasswordHash, m.hashSem, m.hashAcquireTimeout)
	if err != nil && errors.Is(err, ErrAuthBusy) {
		return nil, nil, 0, err
	}
	if err != nil || !pwdOK {
		_, delay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, "invalid_password", action)
		if revErr != nil {
			return nil, nil, 0, revErr
		}
		return nil, nil, 0, wrapStepUpFailure(sessionID, ErrInvalidCredentials, remaining, delay)
	}
	if admin.TOTPEnabled && strings.TrimSpace(totpCode) == "" {
		alertAdmin, alertDelay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, "invalid_code", action)
		if revErr != nil {
			return nil, alertAdmin, alertDelay, revErr
		}
		return nil, alertAdmin, alertDelay, wrapStepUpFailure(sessionID, ErrInvalidTOTPCode, remaining, alertDelay)
	}
	return admin, nil, 0, nil
}

func (m *Manager) verifyStepUpLocked(ctx context.Context, sessionID int64, verifiedAdmin *store.Admin, totpCode, action, clientIP string) (*store.Admin, string, *store.Admin, time.Duration, error) {
	currentAdmin, err := m.store.GetAdminByID(ctx, verifiedAdmin.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", nil, 0, ErrUnauthenticated
		}
		return nil, "", nil, 0, err
	}
	if subtle.ConstantTimeCompare([]byte(currentAdmin.PasswordHash), []byte(verifiedAdmin.PasswordHash)) != 1 {
		_, delay := m.recordStepUpBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, "invalid_password", action)
		if revErr != nil {
			return nil, "", nil, 0, revErr
		}
		if sessionID > 0 {
			return nil, "", nil, 0, &StepUpFailureError{Err: ErrInvalidCredentials, AttemptsRemaining: remaining, RetryAfter: delay}
		}
		return nil, "", nil, 0, ErrInvalidCredentials
	}
	if !currentAdmin.TOTPEnabled {
		m.resetStepUpBackoff(currentAdmin.ID)
		return currentAdmin, "password", nil, 0, nil
	}
	if m.cipher == nil {
		return nil, "", nil, 0, ErrEncryptionRequired
	}
	if backoffErr := m.checkStepUpBackoff(ctx, currentAdmin, clientIP); backoffErr != nil {
		return nil, "", nil, 0, backoffErr
	}
	secondFactor, verifyErr := m.verifySecondFactorLocked(ctx, currentAdmin, totpCode, m.Now())
	if verifyErr != nil {
		reason := "invalid_code"
		if errors.Is(verifyErr, ErrTOTPReplay) {
			reason = "totp_replayed"
		}
		alertAdmin, alertDelay := m.recordStepUpBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, reason, action)
		if revErr != nil {
			return nil, "", alertAdmin, alertDelay, revErr
		}
		if sessionID > 0 {
			return nil, "", alertAdmin, alertDelay, &StepUpFailureError{Err: verifyErr, AttemptsRemaining: remaining, RetryAfter: alertDelay}
		}
		return nil, "", alertAdmin, alertDelay, verifyErr
	}
	m.resetStepUpBackoff(currentAdmin.ID)
	return currentAdmin, "password+" + secondFactor, nil, 0, nil
}

// Login validates credentials. If TOTP is disabled, it issues a full PostgreSQL session.
// If TOTP is enabled, it returns a short-lived single-use challenge token without issuing a session.
func (m *Manager) Login(ctx context.Context, username, password, clientIP string) (*LoginResult, error) {
	return m.LoginWithUserAgent(ctx, username, password, clientIP, "")
}

// LoginWithUserAgent behaves like Login while persisting a sanitized User-Agent on the
// issued PostgreSQL session when TOTP is disabled.
func (m *Manager) LoginWithUserAgent(ctx context.Context, username, password, clientIP, userAgent string) (*LoginResult, error) {
	admin, err := m.verifyLoginCredentials(ctx, strings.TrimSpace(username), password, clientIP)
	if err != nil {
		return nil, err
	}

	// Opportunistically prune expired sessions before taking m.totpMu.
	_, _ = m.store.DeleteExpiredSessions(ctx, m.Now())

	// Serialize the final credential check and challenge/session issuance against
	// concurrent password changes, password resets, and TOTP state transitions.
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	return m.finalizeLoginLocked(ctx, admin, clientIP, userAgent)
}

func (m *Manager) recordLoginFailure(ctx context.Context, actor, targetKind, targetID, reason, clientIP string) {
	_ = m.audit.Record(ctx, actor, "auth.login.failed", targetKind, targetID, map[string]any{
		"reason":    reason,
		"client_ip": clientIP,
	})
}

func (m *Manager) verifyLoginCredentials(ctx context.Context, cleanUser, password, clientIP string) (*store.Admin, error) {
	if cleanUser == "" || password == "" {
		if err := verifyDummyPasswordWithSem(ctx, password, m.hashSem, m.hashAcquireTimeout); errors.Is(err, ErrAuthBusy) {
			return nil, err
		}
		m.recordLoginFailure(ctx, "anonymous", "auth", "", "missing_credentials", clientIP)
		return nil, ErrInvalidCredentials
	}

	admin, err := m.store.GetAdminByUsername(ctx, cleanUser)
	if err != nil {
		if dummyErr := verifyDummyPasswordWithSem(ctx, password, m.hashSem, m.hashAcquireTimeout); errors.Is(dummyErr, ErrAuthBusy) {
			return nil, dummyErr
		}
		m.recordLoginFailure(ctx, sanitizeAuditScalar(cleanUser), "auth", "", "invalid_credentials", clientIP)
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	ok, err := verifyPasswordWithSem(ctx, password, admin.PasswordHash, m.hashSem, m.hashAcquireTimeout)
	if err != nil && errors.Is(err, ErrAuthBusy) {
		return nil, err
	}
	if err != nil || !ok {
		m.recordLoginFailure(ctx, admin.Username, "admin", strconv.FormatInt(admin.ID, 10), "invalid_credentials", clientIP)
		return nil, ErrInvalidCredentials
	}
	return admin, nil
}

func (m *Manager) finalizeLoginLocked(ctx context.Context, verifiedAdmin *store.Admin, clientIP, userAgent string) (*LoginResult, error) {
	currentAdmin, err := m.store.GetAdminByID(ctx, verifiedAdmin.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			m.recordLoginFailure(ctx, verifiedAdmin.Username, "admin", strconv.FormatInt(verifiedAdmin.ID, 10), "invalid_credentials", clientIP)
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(currentAdmin.PasswordHash), []byte(verifiedAdmin.PasswordHash)) != 1 {
		m.recordLoginFailure(ctx, currentAdmin.Username, "admin", strconv.FormatInt(currentAdmin.ID, 10), "invalid_credentials", clientIP)
		return nil, ErrInvalidCredentials
	}

	if currentAdmin.TOTPEnabled {
		challenge, err := m.challenges.issue(currentAdmin.ID, m.Now())
		if err != nil {
			return nil, fmt.Errorf("auth: issue TOTP challenge: %w", err)
		}
		_ = m.audit.Record(ctx, currentAdmin.Username, "auth.login.challenge", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
			"client_ip": clientIP,
		})
		return &LoginResult{
			Authenticated:  false,
			TOTPRequired:   true,
			ChallengeToken: challenge,
		}, nil
	}

	res, err := m.issueSession(ctx, currentAdmin, userAgent)
	if err != nil {
		return nil, err
	}
	_ = m.audit.Record(ctx, currentAdmin.Username, "auth.login.success", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
		"method":    "password",
		"client_ip": clientIP,
	})
	return res, nil
}

// CompleteTOTP verifies a pending login challenge with either a live TOTP code (with replay guard)
// or a single-use recovery code, then consumes the challenge and issues a full session.
func (m *Manager) CompleteTOTP(ctx context.Context, challengeToken, code, clientIP string) (*LoginResult, error) {
	return m.CompleteTOTPWithUserAgent(ctx, challengeToken, code, clientIP, "")
}

// CompleteTOTPWithUserAgent behaves like CompleteTOTP while persisting a sanitized User-Agent
// on the issued PostgreSQL session.
func (m *Manager) CompleteTOTPWithUserAgent(ctx context.Context, challengeToken, code, clientIP, userAgent string) (*LoginResult, error) {
	if m.cipher == nil {
		return nil, ErrEncryptionRequired
	}
	now := m.Now()
	tokenHash, adminID, err := m.challenges.acquire(challengeToken, now)
	if err != nil {
		_ = m.audit.Record(ctx, "anonymous", "auth.totp.failed", "auth", "", map[string]any{
			"reason":    "invalid_challenge",
			"client_ip": clientIP,
		})
		return nil, ErrInvalidChallenge
	}

	// Keep m.totpMu held across verification, challenge consumption, and session
	// issuance so concurrent password changes/resets cannot race with session
	// creation. Lock order is strictly m.totpMu -> challenges.mu.
	res, alertAdmin, alertDelay, err := m.completeTOTPLocked(ctx, tokenHash, adminID, code, clientIP, userAgent, now)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	return res, err
}

func (m *Manager) completeTOTPLocked(
	ctx context.Context,
	tokenHash string,
	adminID int64,
	code, clientIP, userAgent string,
	now time.Time,
) (*LoginResult, *store.Admin, time.Duration, error) {
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	if !m.challenges.exists(tokenHash) {
		return nil, nil, 0, ErrInvalidChallenge
	}

	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil || !admin.TOTPEnabled || admin.TOTPSecretEnc == "" {
		m.challenges.consume(tokenHash)
		return nil, nil, 0, ErrInvalidChallenge
	}

	backoffKey := strconv.FormatInt(admin.ID, 10)
	if allowed, retryAfter := m.totpBackoff.Check(backoffKey); !allowed {
		m.challenges.releaseInFlight(tokenHash)
		_ = m.audit.Record(ctx, admin.Username, "auth.totp.throttled", "admin", backoffKey, map[string]any{
			"client_ip":       clientIP,
			"retry_after_sec": int(retryAfter.Seconds()),
		})
		return nil, nil, 0, &TOTPBackoffError{RetryAfter: retryAfter}
	}

	method, verifyErr := m.verifySecondFactorLocked(ctx, admin, code, now)
	if verifyErr != nil {
		m.challenges.releaseAfterFailure(tokenHash)
		delay := m.totpBackoff.RecordFailure(backoffKey)
		_ = m.audit.Record(ctx, admin.Username, "auth.totp.failed", "admin", backoffKey, map[string]any{
			"reason":    "invalid_code",
			"client_ip": clientIP,
		})
		if delay > 0 {
			_ = m.audit.Record(ctx, admin.Username, "auth.totp.backoff_triggered", "admin", backoffKey, map[string]any{
				"client_ip":       clientIP,
				"retry_after_sec": int(delay.Seconds()),
			})
			return nil, admin, delay, verifyErr
		}
		return nil, nil, 0, verifyErr
	}

	// Consume challenge strictly before issuing session (single-use guarantee).
	// If the challenge was revoked concurrently (e.g. password reset or TOTP disable),
	// fail closed without issuing a session.
	if !m.challenges.consume(tokenHash) {
		return nil, nil, 0, ErrInvalidChallenge
	}
	m.totpBackoff.Reset(backoffKey)

	res, err := m.issueSession(ctx, admin, userAgent)
	if err != nil {
		return nil, nil, 0, err
	}
	_ = m.audit.Record(ctx, admin.Username, "auth.login.success", "admin", backoffKey, map[string]any{
		"method":    method,
		"client_ip": clientIP,
	})
	return res, nil, 0, nil
}

// AuthenticateRequest validates either a scoped Bearer PAT or the session cookie
// against PostgreSQL and returns the authenticated admin and session/token metadata.
func (m *Manager) AuthenticateRequest(ctx context.Context, r *http.Request) (*AuthContext, error) {
	return m.AuthenticateRequestWithClientAddr(ctx, r, ratelimit.ExactClientAddr(r, false))
}

// AuthenticateRequestWithClientAddr behaves like AuthenticateRequest while checking
// PAT allowed_cidrs against the caller-resolved trusted-proxy-aware client address.
func (m *Manager) AuthenticateRequestWithClientAddr(ctx context.Context, r *http.Request, clientAddr netip.Addr) (*AuthContext, error) {
	if r == nil {
		return nil, ErrUnauthenticated
	}
	// If an Authorization: Bearer header is explicitly supplied, never silently fall back to cookies.
	if rawBearer, hasBearer := ExtractBearerToken(r); hasBearer {
		return m.authenticatePAT(ctx, rawBearer, clientAddr)
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil, ErrUnauthenticated
	}

	tokenHash := HashToken(cookie.Value)
	sess, err := m.store.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUnauthenticated
		}
		return nil, err
	}

	now := m.Now()
	absExpiresAt := sess.CreatedAt.Add(m.sessionMaxTTL)
	if !now.Before(sess.ExpiresAt) || !now.Before(absExpiresAt) {
		_ = m.store.DeleteSessionByTokenHash(ctx, tokenHash)
		return nil, ErrUnauthenticated
	}

	admin, err := m.store.GetAdminByID(ctx, sess.AdminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUnauthenticated
		}
		return nil, err
	}

	// Throttle DB last_seen_at / sliding expires_at writes to reduce read-traffic write amplification.
	extended := m.refreshSessionSlidingTTL(ctx, sess, now, absExpiresAt)

	return &AuthContext{
		Admin: AdminIdentity{
			ID:          admin.ID,
			Username:    admin.Username,
			Role:        admin.Role,
			TOTPEnabled: admin.TOTPEnabled,
		},
		Session:         *sess,
		SessionExtended: extended,
	}, nil
}

func (m *Manager) refreshSessionSlidingTTL(ctx context.Context, sess *store.Session, now, absExpiresAt time.Time) bool {
	if now.Sub(sess.LastSeenAt) < m.sessionTouchInterval {
		return false
	}
	nextExpiresAt := now.Add(m.sessionTTL)
	if nextExpiresAt.After(absExpiresAt) {
		nextExpiresAt = absExpiresAt
	}
	if nextExpiresAt.Before(sess.ExpiresAt) {
		nextExpiresAt = sess.ExpiresAt
	}
	if extStore, ok := m.store.(sessionExtendStore); ok {
		if err := extStore.TouchSessionAndExtend(ctx, sess.ID, now, nextExpiresAt); err == nil {
			extended := nextExpiresAt.After(sess.ExpiresAt)
			sess.LastSeenAt = now
			sess.ExpiresAt = nextExpiresAt
			return extended
		}
		return false
	}
	if err := m.store.TouchSession(ctx, sess.ID, now); err == nil {
		sess.LastSeenAt = now
	}
	return false
}

// Logout revokes the session identified by the session cookie.
func (m *Manager) Logout(ctx context.Context, r *http.Request, actor string) error {
	if r != nil {
		if cookie, err := r.Cookie(SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			_ = m.store.DeleteSessionByTokenHash(ctx, HashToken(cookie.Value))
		}
	}
	_ = m.audit.Record(ctx, actor, "auth.logout", "auth", "", nil)
	return nil
}

// CleanupExpiredSessions deletes expired sessions and expired WebAuthn challenges from PostgreSQL.
func (m *Manager) CleanupExpiredSessions(ctx context.Context) (int64, error) {
	now := m.Now()
	if ps, ok := m.store.(webAuthnStore); ok {
		_, _ = ps.DeleteExpiredWebAuthnChallenges(ctx, now)
	}
	return m.store.DeleteExpiredSessions(ctx, now)
}

// ListSessions returns active (non-expired) sessions for adminID ordered by most recently seen,
// marking the session matching currentSessionID as Current=true. Never exposes token_hash or csrf_token.
func (m *Manager) ListSessions(ctx context.Context, adminID, currentSessionID int64) ([]SessionInfo, error) {
	sessions, err := m.store.ListActiveSessionsByAdminID(ctx, adminID, m.Now())
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, SessionInfo{
			ID:         s.ID,
			Current:    currentSessionID > 0 && s.ID == currentSessionID,
			UserAgent:  s.UserAgent,
			CreatedAt:  s.CreatedAt,
			LastSeenAt: s.LastSeenAt,
			ExpiresAt:  s.ExpiresAt,
		})
	}
	return out, nil
}

// RevokeSession deletes a specific session owned by adminID and records an audit entry.
// Returns store.ErrNotFound when the session does not exist or belongs to a different admin.
func (m *Manager) RevokeSession(ctx context.Context, adminID int64, actor string, sessionID int64) error {
	if err := m.store.DeleteSessionByIDForAdmin(ctx, sessionID, adminID); err != nil {
		return err
	}
	m.resetStepUpFailures(sessionID)
	_ = m.audit.Record(ctx, actor, "auth.session.revoke", "session", strconv.FormatInt(sessionID, 10), map[string]any{
		"admin_id": adminID,
	})
	return nil
}

// RevokeOtherSessions revokes all sessions for adminID except currentSessionID and records an audit entry.
func (m *Manager) RevokeOtherSessions(ctx context.Context, adminID, currentSessionID int64, actor string) (int64, error) {
	revoked, err := m.store.DeleteOtherSessionsByAdminID(ctx, adminID, currentSessionID)
	if err != nil {
		return 0, err
	}
	_ = m.audit.Record(ctx, actor, "auth.sessions.revoke_others", "admin", strconv.FormatInt(adminID, 10), map[string]any{
		"revoked":         revoked,
		"kept_session_id": currentSessionID,
	})
	return revoked, nil
}

// ChangePassword validates newPassword strength, verifies currentPassword (and TOTP/recovery
// code when 2FA is enabled), updates the Argon2id password hash, revokes all pending TOTP
// challenges and existing sessions, issues a fresh session + CSRF pair with sanitized userAgent,
// and records a secret-free audit entry.
func (m *Manager) ChangePassword(ctx context.Context, adminID int64, currentPassword, newPassword, totpCode, userAgent string) (*LoginResult, error) {
	return m.ChangePasswordForSession(ctx, 0, adminID, currentPassword, newPassword, totpCode, userAgent, "")
}

// ChangePasswordForSession behaves like ChangePassword while enforcing per-session step-up
// failure revocation and per-account TOTP backoff attributed to clientIP.
func (m *Manager) ChangePasswordForSession(ctx context.Context, sessionID, adminID int64, currentPassword, newPassword, totpCode, userAgent, clientIP string) (*LoginResult, error) {
	if err := ValidatePasswordStrength(newPassword); err != nil {
		return nil, err
	}

	admin, alertAdmin, alertDelay, err := m.verifyChangePasswordPreLock(ctx, sessionID, adminID, currentPassword, totpCode, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	if err != nil {
		return nil, err
	}

	// Hash the new password before acquiring m.totpMu or consuming any single-use TOTP/recovery
	// code so ErrAuthBusy or context cancellation cannot burn a recovery code or replay step.
	newHash, err := hashPasswordWithSem(ctx, newPassword, m.hashSem, m.hashAcquireTimeout)
	if err != nil {
		return nil, err
	}

	freshSession, alertAdmin, alertDelay, err := m.completeChangePasswordLocked(ctx, sessionID, admin, newHash, totpCode, userAgent, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	return freshSession, err
}

func (m *Manager) completeChangePasswordLocked(
	ctx context.Context,
	sessionID int64,
	admin *store.Admin,
	newHash, totpCode, userAgent, clientIP string,
) (*LoginResult, *store.Admin, time.Duration, error) {
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	currentAdmin, method, alertAdmin, alertDelay, err := m.verifyChangePasswordLocked(ctx, sessionID, admin, totpCode, clientIP)
	if err != nil {
		return nil, alertAdmin, alertDelay, err
	}

	newSess, freshSession, err := m.prepareSession(currentAdmin, userAgent)
	if err != nil {
		return nil, nil, 0, err
	}
	if err := m.persistPasswordRotationLocked(ctx, currentAdmin.ID, newHash, newSess); err != nil {
		return nil, nil, 0, err
	}
	m.resetStepUpFailures(sessionID)

	_ = m.audit.Record(ctx, currentAdmin.Username, "auth.password.change", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
		"method": method,
	})
	return freshSession, nil, 0, nil
}

func (m *Manager) recordPasswordChangeFailure(ctx context.Context, admin *store.Admin, reason string) {
	_ = m.audit.Record(ctx, admin.Username, "auth.password.change.failed", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"reason": reason,
	})
}

func wrapStepUpFailure(sessionID int64, err error, remaining int, retryAfter time.Duration) error {
	if sessionID <= 0 || err == nil {
		return err
	}
	return &StepUpFailureError{
		Err:               err,
		AttemptsRemaining: remaining,
		RetryAfter:        retryAfter,
	}
}

func (m *Manager) verifyChangePasswordPreLock(ctx context.Context, sessionID, adminID int64, currentPassword, totpCode, clientIP string) (*store.Admin, *store.Admin, time.Duration, error) {
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, nil, 0, err
	}
	if admin.TOTPEnabled && m.cipher == nil {
		return nil, nil, 0, ErrEncryptionRequired
	}
	if backoffErr := m.checkStepUpBackoff(ctx, admin, clientIP); backoffErr != nil {
		return nil, nil, 0, backoffErr
	}

	pwdOK, err := verifyPasswordWithSem(ctx, currentPassword, admin.PasswordHash, m.hashSem, m.hashAcquireTimeout)
	if err != nil && errors.Is(err, ErrAuthBusy) {
		return nil, nil, 0, err
	}
	if err != nil || !pwdOK {
		m.recordPasswordChangeFailure(ctx, admin, "invalid_password")
		_, delay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, "invalid_password", "auth.password.change")
		if revErr != nil {
			return nil, nil, 0, revErr
		}
		return nil, nil, 0, wrapStepUpFailure(sessionID, ErrInvalidCredentials, remaining, delay)
	}
	if admin.TOTPEnabled && strings.TrimSpace(totpCode) == "" {
		m.recordPasswordChangeFailure(ctx, admin, "invalid_code")
		alertAdmin, alertDelay := m.recordTOTPBackoffFailure(ctx, admin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, "invalid_code", "auth.password.change")
		if revErr != nil {
			return nil, alertAdmin, alertDelay, revErr
		}
		return nil, alertAdmin, alertDelay, wrapStepUpFailure(sessionID, ErrInvalidTOTPCode, remaining, alertDelay)
	}
	return admin, nil, 0, nil
}

func (m *Manager) verifyChangePasswordLocked(ctx context.Context, sessionID int64, verifiedAdmin *store.Admin, totpCode, clientIP string) (*store.Admin, string, *store.Admin, time.Duration, error) {
	currentAdmin, err := m.store.GetAdminByID(ctx, verifiedAdmin.ID)
	if err != nil {
		return nil, "", nil, 0, err
	}
	if subtle.ConstantTimeCompare([]byte(currentAdmin.PasswordHash), []byte(verifiedAdmin.PasswordHash)) != 1 {
		m.recordPasswordChangeFailure(ctx, currentAdmin, "invalid_password")
		_, delay := m.recordStepUpBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, "invalid_password", "auth.password.change")
		if revErr != nil {
			return nil, "", nil, 0, revErr
		}
		return nil, "", nil, 0, wrapStepUpFailure(sessionID, ErrInvalidCredentials, remaining, delay)
	}

	if !currentAdmin.TOTPEnabled {
		m.resetStepUpBackoff(currentAdmin.ID)
		return currentAdmin, "password", nil, 0, nil
	}
	if m.cipher == nil {
		return nil, "", nil, 0, ErrEncryptionRequired
	}
	if backoffErr := m.checkTOTPBackoff(ctx, currentAdmin, clientIP); backoffErr != nil {
		return nil, "", nil, 0, backoffErr
	}
	secondFactor, verifyErr := m.verifySecondFactorLocked(ctx, currentAdmin, totpCode, m.Now())
	if verifyErr != nil {
		reason := "invalid_code"
		if errors.Is(verifyErr, ErrTOTPReplay) {
			reason = "totp_replayed"
		}
		m.recordPasswordChangeFailure(ctx, currentAdmin, reason)
		alertAdmin, alertDelay := m.recordTOTPBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, reason, "auth.password.change")
		if revErr != nil {
			return nil, "", alertAdmin, alertDelay, revErr
		}
		return nil, "", alertAdmin, alertDelay, wrapStepUpFailure(sessionID, verifyErr, remaining, alertDelay)
	}
	m.resetTOTPBackoff(currentAdmin.ID)
	m.resetStepUpBackoff(currentAdmin.ID)
	return currentAdmin, "password+" + secondFactor, nil, 0, nil
}

func (m *Manager) persistPasswordRotationLocked(ctx context.Context, adminID int64, newHash string, newSess *store.Session) error {
	if rotStore, ok := m.store.(passwordRotateStore); ok {
		if err := rotStore.ChangeAdminPasswordAndRotateSession(ctx, adminID, newHash, newSess); err != nil {
			return fmt.Errorf("auth: rotate password and session: %w", err)
		}
		m.challenges.revokeAdmin(adminID)
		return nil
	}
	if err := m.store.UpdateAdminPassword(ctx, adminID, newHash); err != nil {
		return err
	}
	m.challenges.revokeAdmin(adminID)
	if _, err := m.store.DeleteSessionsByAdminID(ctx, adminID); err != nil {
		return fmt.Errorf("auth: revoke sessions on password change: %w", err)
	}
	if err := m.store.CreateSession(ctx, newSess); err != nil {
		return fmt.Errorf("auth: persist session: %w", err)
	}
	return nil
}

// BeginTOTPSetup generates a new TOTP secret, encrypts it with Cipher, stores it as
// pending (totp_enabled=false), and returns the secret + otpauth:// URI.
func (m *Manager) BeginTOTPSetup(ctx context.Context, adminID int64) (*TOTPSetupResult, error) {
	if m.cipher == nil {
		return nil, ErrEncryptionRequired
	}
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if admin.TOTPEnabled {
		return nil, ErrTOTPAlreadyEnabled
	}

	secret, err := GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	enc, err := crypto.EncryptField(m.cipher, secret, store.AADAdminTOTPSecret(admin.ID))
	if err != nil {
		return nil, fmt.Errorf("auth: encrypt TOTP secret: %w", err)
	}
	if err := m.store.UpdateAdminTOTP(ctx, admin.ID, enc, false, "[]"); err != nil {
		return nil, err
	}
	m.replay.clear(admin.ID)

	_ = m.audit.Record(ctx, admin.Username, "auth.totp.setup", "admin", strconv.FormatInt(admin.ID, 10), nil)
	return &TOTPSetupResult{
		Secret:     secret,
		OTPAuthURI: BuildOTPAuthURI(m.issuer, admin.Username, secret),
	}, nil
}

// EnableTOTP verifies a live 6-digit TOTP code against the pending encrypted secret,
// enables TOTP on the admin account, revokes all existing sessions for that admin,
// generates 8 recovery codes (stored as salted SHA-256), and returns the plaintext
// recovery codes ONCE.
func (m *Manager) EnableTOTP(ctx context.Context, adminID int64, code string) ([]string, error) {
	codes, _, err := m.enableTOTP(ctx, adminID, code, false, "")
	return codes, err
}

// EnableTOTPAndRotateSession enables TOTP, revokes all existing sessions for the admin,
// and atomically issues a fresh session + CSRF token pair for the current caller.
func (m *Manager) EnableTOTPAndRotateSession(ctx context.Context, adminID int64, code string) ([]string, *LoginResult, error) {
	return m.EnableTOTPAndRotateSessionWithUserAgent(ctx, adminID, code, "")
}

// EnableTOTPAndRotateSessionWithUserAgent behaves like EnableTOTPAndRotateSession while
// persisting a sanitized User-Agent on the freshly issued session.
func (m *Manager) EnableTOTPAndRotateSessionWithUserAgent(ctx context.Context, adminID int64, code, userAgent string) ([]string, *LoginResult, error) {
	return m.enableTOTP(ctx, adminID, code, true, userAgent)
}

func (m *Manager) enableTOTP(ctx context.Context, adminID int64, code string, rotateSession bool, userAgent string) ([]string, *LoginResult, error) {
	if m.cipher == nil {
		return nil, nil, ErrEncryptionRequired
	}
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, nil, err
	}
	if admin.TOTPEnabled {
		return nil, nil, ErrTOTPAlreadyEnabled
	}
	if admin.TOTPSecretEnc == "" {
		return nil, nil, ErrTOTPNotSetup
	}

	secret, err := crypto.DecryptField(m.cipher, admin.TOTPSecretEnc, store.AADAdminTOTPSecret(admin.ID))
	if err != nil {
		return nil, nil, fmt.Errorf("auth: decrypt pending TOTP secret: %w", err)
	}

	step, ok, err := VerifyTOTPCode(secret, code, m.Now())
	if err != nil || !ok {
		return nil, nil, ErrInvalidTOTPCode
	}

	recoveryCodes, hashesJSON, err := GenerateRecoveryCodes()
	if err != nil {
		return nil, nil, err
	}
	encHashes, err := crypto.EncryptField(m.cipher, hashesJSON, store.AADAdminRecoveryHashes(admin.ID))
	if err != nil {
		return nil, nil, fmt.Errorf("auth: encrypt recovery hashes: %w", err)
	}
	admin.TOTPEnabled = true
	var (
		newSess      *store.Session
		freshSession *LoginResult
	)
	if rotateSession {
		newSess, freshSession, err = m.prepareSession(admin, userAgent)
		if err != nil {
			return nil, nil, err
		}
	}

	revoked, err := m.persistEnableTOTPLocked(ctx, admin, encHashes, step, newSess)
	if err != nil {
		return nil, nil, err
	}

	_ = m.audit.Record(ctx, admin.Username, "auth.totp.enable", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"recovery_codes_issued": len(recoveryCodes),
		"sessions_revoked":      revoked,
	})
	return recoveryCodes, freshSession, nil
}

func (m *Manager) persistEnableTOTPLocked(
	ctx context.Context,
	admin *store.Admin,
	encHashes string,
	step int64,
	newSess *store.Session,
) (int64, error) {
	if rotStore, ok := m.store.(totpRotateStore); ok {
		revoked, err := rotStore.UpdateAdminTOTPAndRotateSession(ctx, admin.ID, admin.TOTPSecretEnc, true, encHashes, &step, newSess)
		if err != nil {
			return 0, fmt.Errorf("auth: enable TOTP and rotate session: %w", err)
		}
		m.replay.checkAndMark(admin.ID, step)
		return revoked, nil
	}
	if err := m.store.UpdateAdminTOTP(ctx, admin.ID, admin.TOTPSecretEnc, true, encHashes); err != nil {
		return 0, err
	}
	if _, err := m.advanceTOTPReplayStep(ctx, admin.ID, step); err != nil {
		return 0, err
	}
	revoked, err := m.store.DeleteSessionsByAdminID(ctx, admin.ID)
	if err != nil {
		return 0, fmt.Errorf("auth: revoke sessions on TOTP enable: %w", err)
	}
	if newSess != nil {
		if err := m.store.CreateSession(ctx, newSess); err != nil {
			return 0, fmt.Errorf("auth: persist session: %w", err)
		}
	}
	return revoked, nil
}

// DisableTOTP verifies the admin's current password AND a valid live TOTP or recovery code,
// clears the TOTP secret and recovery hashes, and revokes all existing sessions for that admin.
func (m *Manager) DisableTOTP(ctx context.Context, adminID int64, currentPassword, code string) error {
	_, err := m.disableTOTP(ctx, 0, adminID, currentPassword, code, false, "", "")
	return err
}

// DisableTOTPAndRotateSession disables TOTP, revokes all existing sessions for the admin,
// and atomically issues a fresh session + CSRF token pair for the current caller.
func (m *Manager) DisableTOTPAndRotateSession(ctx context.Context, adminID int64, currentPassword, code string) (*LoginResult, error) {
	return m.DisableTOTPAndRotateSessionWithUserAgent(ctx, adminID, currentPassword, code, "")
}

// DisableTOTPAndRotateSessionWithUserAgent behaves like DisableTOTPAndRotateSession while
// persisting a sanitized User-Agent on the freshly issued session.
func (m *Manager) DisableTOTPAndRotateSessionWithUserAgent(ctx context.Context, adminID int64, currentPassword, code, userAgent string) (*LoginResult, error) {
	return m.disableTOTP(ctx, 0, adminID, currentPassword, code, true, userAgent, "")
}

// DisableTOTPAndRotateSessionForSession behaves like DisableTOTPAndRotateSessionWithUserAgent
// while enforcing per-session step-up failure revocation and per-account TOTP backoff.
func (m *Manager) DisableTOTPAndRotateSessionForSession(ctx context.Context, sessionID, adminID int64, currentPassword, code, userAgent, clientIP string) (*LoginResult, error) {
	return m.disableTOTP(ctx, sessionID, adminID, currentPassword, code, true, userAgent, clientIP)
}

func (m *Manager) disableTOTP(ctx context.Context, sessionID, adminID int64, currentPassword, code string, rotateSession bool, userAgent, clientIP string) (*LoginResult, error) {
	admin, err := m.verifyDisableTOTPPreLock(ctx, sessionID, adminID, currentPassword, clientIP)
	if err != nil {
		return nil, err
	}

	freshSession, alertAdmin, alertDelay, err := m.completeDisableTOTPLocked(ctx, sessionID, admin, code, rotateSession, userAgent, clientIP)
	if alertAdmin != nil && alertDelay > 0 {
		m.notifyTOTPBackoff(ctx, alertAdmin, clientIP, alertDelay)
	}
	return freshSession, err
}

func (m *Manager) completeDisableTOTPLocked(
	ctx context.Context,
	sessionID int64,
	admin *store.Admin,
	code string,
	rotateSession bool,
	userAgent, clientIP string,
) (*LoginResult, *store.Admin, time.Duration, error) {
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	currentAdmin, method, alertAdmin, alertDelay, err := m.verifyDisableTOTPLocked(ctx, sessionID, admin, code, clientIP)
	if err != nil {
		return nil, alertAdmin, alertDelay, err
	}

	currentAdmin.TOTPEnabled = false
	var (
		newSess      *store.Session
		freshSession *LoginResult
	)
	if rotateSession {
		newSess, freshSession, err = m.prepareSession(currentAdmin, userAgent)
		if err != nil {
			return nil, nil, 0, err
		}
	}

	revoked, err := m.persistDisableTOTPLocked(ctx, currentAdmin.ID, newSess)
	if err != nil {
		return nil, nil, 0, err
	}
	m.resetStepUpFailures(sessionID)

	_ = m.audit.Record(ctx, currentAdmin.Username, "auth.totp.disable", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
		"method":           method,
		"sessions_revoked": revoked,
	})
	return freshSession, nil, 0, nil
}

func (m *Manager) persistDisableTOTPLocked(ctx context.Context, adminID int64, newSess *store.Session) (int64, error) {
	if rotStore, ok := m.store.(totpRotateStore); ok {
		revoked, err := rotStore.UpdateAdminTOTPAndRotateSession(ctx, adminID, "", false, "[]", nil, newSess)
		if err != nil {
			return 0, fmt.Errorf("auth: disable TOTP and rotate session: %w", err)
		}
		m.replay.clear(adminID)
		m.challenges.revokeAdmin(adminID)
		return revoked, nil
	}
	if err := m.store.UpdateAdminTOTP(ctx, adminID, "", false, "[]"); err != nil {
		return 0, err
	}
	m.replay.clear(adminID)
	m.challenges.revokeAdmin(adminID)

	revoked, err := m.store.DeleteSessionsByAdminID(ctx, adminID)
	if err != nil {
		return 0, fmt.Errorf("auth: revoke sessions on TOTP disable: %w", err)
	}
	if newSess != nil {
		if err := m.store.CreateSession(ctx, newSess); err != nil {
			return 0, fmt.Errorf("auth: persist session: %w", err)
		}
	}
	return revoked, nil
}

func (m *Manager) verifyDisableTOTPPreLock(ctx context.Context, sessionID, adminID int64, currentPassword, clientIP string) (*store.Admin, error) {
	if m.cipher == nil {
		return nil, ErrEncryptionRequired
	}
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if !admin.TOTPEnabled {
		return nil, ErrTOTPNotEnabled
	}
	if backoffErr := m.checkStepUpBackoff(ctx, admin, clientIP); backoffErr != nil {
		return nil, backoffErr
	}

	// Verify password before acquiring m.totpMu so Argon2id concurrency never blocks
	// unrelated TOTP state transitions.
	pwdOK, err := verifyPasswordWithSem(ctx, currentPassword, admin.PasswordHash, m.hashSem, m.hashAcquireTimeout)
	if err != nil && errors.Is(err, ErrAuthBusy) {
		return nil, err
	}
	if err != nil || !pwdOK {
		_ = m.audit.Record(ctx, admin.Username, "auth.totp.disable.failed", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
			"reason": "invalid_password",
		})
		_, delay := m.recordStepUpBackoffFailure(ctx, admin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, admin, "invalid_password", "auth.totp.disable")
		if revErr != nil {
			return nil, revErr
		}
		return nil, wrapStepUpFailure(sessionID, ErrInvalidCredentials, remaining, delay)
	}
	return admin, nil
}

func (m *Manager) verifyDisableTOTPLocked(ctx context.Context, sessionID int64, verifiedAdmin *store.Admin, code, clientIP string) (*store.Admin, string, *store.Admin, time.Duration, error) {
	currentAdmin, err := m.store.GetAdminByID(ctx, verifiedAdmin.ID)
	if err != nil {
		return nil, "", nil, 0, err
	}
	if !currentAdmin.TOTPEnabled {
		return nil, "", nil, 0, ErrTOTPNotEnabled
	}
	if subtle.ConstantTimeCompare([]byte(currentAdmin.PasswordHash), []byte(verifiedAdmin.PasswordHash)) != 1 {
		_ = m.audit.Record(ctx, currentAdmin.Username, "auth.totp.disable.failed", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
			"reason": "invalid_password",
		})
		_, delay := m.recordStepUpBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, "invalid_password", "auth.totp.disable")
		if revErr != nil {
			return nil, "", nil, 0, revErr
		}
		return nil, "", nil, 0, wrapStepUpFailure(sessionID, ErrInvalidCredentials, remaining, delay)
	}
	if backoffErr := m.checkTOTPBackoff(ctx, currentAdmin, clientIP); backoffErr != nil {
		return nil, "", nil, 0, backoffErr
	}
	method, err := m.verifySecondFactorLocked(ctx, currentAdmin, code, m.Now())
	if err != nil {
		reason := "invalid_code"
		if errors.Is(err, ErrTOTPReplay) {
			reason = "totp_replayed"
		}
		_ = m.audit.Record(ctx, currentAdmin.Username, "auth.totp.disable.failed", "admin", strconv.FormatInt(currentAdmin.ID, 10), map[string]any{
			"reason": reason,
		})
		alertAdmin, alertDelay := m.recordTOTPBackoffFailure(ctx, currentAdmin, clientIP)
		remaining, revErr := m.recordStepUpFailure(ctx, sessionID, currentAdmin, reason, "auth.totp.disable")
		if revErr != nil {
			return nil, "", alertAdmin, alertDelay, revErr
		}
		return nil, "", alertAdmin, alertDelay, wrapStepUpFailure(sessionID, err, remaining, alertDelay)
	}
	m.resetTOTPBackoff(currentAdmin.ID)
	m.resetStepUpBackoff(currentAdmin.ID)
	return currentAdmin, method, nil, 0, nil
}

// verifySecondFactorLocked checks a live TOTP code (with persistent replay guard)
// or consumes an encrypted (or legacy plaintext) recovery code.
// Caller MUST hold m.totpMu.
func (m *Manager) verifySecondFactorLocked(ctx context.Context, admin *store.Admin, code string, now time.Time) (string, error) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return "", ErrInvalidTOTPCode
	}

	secret, err := crypto.DecryptField(m.cipher, admin.TOTPSecretEnc, store.AADAdminTOTPSecret(admin.ID))
	if err != nil {
		return "", fmt.Errorf("auth: decrypt TOTP secret: %w", err)
	}

	if step, ok, err := VerifyTOTPCode(secret, trimmed, now); err == nil && ok {
		advanced, err := m.advanceTOTPReplayStep(ctx, admin.ID, step)
		if err != nil {
			return "", err
		}
		if !advanced {
			return "", ErrTOTPReplay
		}
		return "totp", nil
	}

	hashesJSON, err := m.decodeRecoveryHashes(admin.ID, admin.RecoveryHashesJSON)
	if err != nil {
		return "", err
	}

	remainingJSON, matched, err := ConsumeRecoveryCode(hashesJSON, trimmed)
	if err != nil {
		return "", err
	}
	if matched {
		encRemaining, err := crypto.EncryptField(m.cipher, remainingJSON, store.AADAdminRecoveryHashes(admin.ID))
		if err != nil {
			return "", fmt.Errorf("auth: encrypt remaining recovery hashes: %w", err)
		}
		if err := m.store.UpdateAdminTOTP(ctx, admin.ID, admin.TOTPSecretEnc, admin.TOTPEnabled, encRemaining); err != nil {
			return "", err
		}
		admin.RecoveryHashesJSON = encRemaining
		return "recovery_code", nil
	}

	return "", ErrInvalidTOTPCode
}

func (m *Manager) advanceTOTPReplayStep(ctx context.Context, adminID, step int64) (bool, error) {
	if rs, ok := m.store.(totpReplayStore); ok {
		advanced, err := rs.AdvanceAdminTOTPLastStep(ctx, adminID, step)
		if err != nil {
			return false, fmt.Errorf("auth: persist TOTP replay step: %w", err)
		}
		if !advanced {
			return false, nil
		}
		m.replay.checkAndMark(adminID, step)
		return true, nil
	}
	return m.replay.checkAndMark(adminID, step), nil
}

func (m *Manager) decodeRecoveryHashes(adminID int64, stored string) (string, error) {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" || trimmed == "[]" {
		return "[]", nil
	}
	if crypto.IsEncryptedString(trimmed) {
		if m.cipher == nil {
			return "", ErrEncryptionRequired
		}
		plain, err := crypto.DecryptField(m.cipher, trimmed, store.AADAdminRecoveryHashes(adminID))
		if err != nil {
			return "", fmt.Errorf("auth: decrypt recovery hashes: %w", err)
		}
		return plain, nil
	}
	// Backwards-compatible fallback for legacy plaintext JSON rows.
	return trimmed, nil
}

// GetRecoveryCodesRemaining returns the count of unused TOTP recovery codes for adminID (0 if TOTP is disabled).
func (m *Manager) GetRecoveryCodesRemaining(ctx context.Context, adminID int64) (int, error) {
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return 0, err
	}
	if !admin.TOTPEnabled {
		return 0, nil
	}
	hashesJSON, err := m.decodeRecoveryHashes(admin.ID, admin.RecoveryHashesJSON)
	if err != nil {
		return 0, err
	}
	return CountRecoveryCodes(hashesJSON)
}

// RegenerateRecoveryCodes atomically replaces an admin's TOTP recovery codes inside a DB transaction,
// returns the new plaintext codes ONCE, and records an audit event without plaintext codes.
func (m *Manager) RegenerateRecoveryCodes(ctx context.Context, adminID int64) ([]string, error) {
	if m.cipher == nil {
		return nil, ErrEncryptionRequired
	}
	m.totpMu.Lock()
	defer m.totpMu.Unlock()

	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if !admin.TOTPEnabled {
		return nil, ErrTOTPNotEnabled
	}

	codes, hashesJSON, err := GenerateRecoveryCodes()
	if err != nil {
		return nil, err
	}
	encHashes, err := crypto.EncryptField(m.cipher, hashesJSON, store.AADAdminRecoveryHashes(admin.ID))
	if err != nil {
		return nil, fmt.Errorf("auth: encrypt recovery hashes: %w", err)
	}
	if rcStore, ok := m.store.(recoveryCodesStore); ok {
		if err := rcStore.ReplaceAdminRecoveryCodes(ctx, admin.ID, encHashes); err != nil {
			return nil, fmt.Errorf("auth: replace recovery codes: %w", err)
		}
	} else if err := m.store.UpdateAdminTOTP(ctx, admin.ID, admin.TOTPSecretEnc, admin.TOTPEnabled, encHashes); err != nil {
		return nil, err
	}
	_ = m.audit.Record(ctx, admin.Username, "auth.totp.recovery_codes.regenerate", "admin", strconv.FormatInt(admin.ID, 10), map[string]any{
		"recovery_codes_issued": len(codes),
	})
	return codes, nil
}

func (m *Manager) prepareSession(admin *store.Admin, userAgent string) (*store.Session, *LoginResult, error) {
	sessionToken, err := crypto.RandomToken(SessionTokenBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: generate session token: %w", err)
	}
	csrfToken, err := crypto.RandomToken(CSRFTokenBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: generate CSRF token: %w", err)
	}

	now := m.Now()
	expiresAt := now.Add(m.sessionTTL)
	sess := &store.Session{
		AdminID:    admin.ID,
		TokenHash:  HashToken(sessionToken),
		CSRFToken:  csrfToken,
		UserAgent:  SanitizeUserAgent(userAgent),
		ExpiresAt:  expiresAt,
		LastSeenAt: now,
		CreatedAt:  now,
	}
	res := &LoginResult{
		Authenticated: true,
		TOTPRequired:  false,
		SessionToken:  sessionToken,
		CSRFToken:     csrfToken,
		ExpiresAt:     expiresAt,
		Admin: AdminIdentity{
			ID:          admin.ID,
			Username:    admin.Username,
			Role:        admin.Role,
			TOTPEnabled: admin.TOTPEnabled,
		},
	}
	return sess, res, nil
}

func (m *Manager) issueSession(ctx context.Context, admin *store.Admin, userAgent string) (*LoginResult, error) {
	return m.issueSessionWithStepUp(ctx, admin, userAgent, nil)
}

func (m *Manager) issueSessionWithStepUp(ctx context.Context, admin *store.Admin, userAgent string, stepUpExpiresAt *time.Time) (*LoginResult, error) {
	sess, res, err := m.prepareSession(admin, userAgent)
	if err != nil {
		return nil, err
	}
	if stepUpExpiresAt != nil {
		ts := stepUpExpiresAt.UTC()
		sess.StepUpExpiresAt = &ts
	}
	if err := m.store.CreateSession(ctx, sess); err != nil {
		return nil, fmt.Errorf("auth: persist session: %w", err)
	}
	return res, nil
}

// ValidateAdminUsername enforces clean, safe admin usernames and normalizes them to lowercase.
func ValidateAdminUsername(raw string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if len(u) < 2 || len(u) > 64 {
		return "", fmt.Errorf("%w: length must be 2..64", ErrInvalidUsername)
	}
	for _, r := range u {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("%w: must not contain whitespace or control chars", ErrInvalidUsername)
		}
		if !isAllowedUsernameRune(r) {
			return "", fmt.Errorf("%w: unsupported character", ErrInvalidUsername)
		}
	}
	return u, nil
}

func isAllowedUsernameRune(r rune) bool {
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
		return true
	}
	return r == '_' || r == '-' || r == '.' || r == '@'
}
