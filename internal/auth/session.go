package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ratelimit"
)

const (
	// Cookie and header names frozen by the Waygate security contract.
	SessionCookieName = "waygate_session"
	CSRFCookieName    = "waygate_csrf"
	CSRFHeaderName    = "X-Waygate-CSRF"

	// SecureCookies policy modes matching config.SecurityConfig.SecureCookies.
	SecureCookiesAuto   = "auto"
	SecureCookiesAlways = "always"
	SecureCookiesNever  = "never"

	// Token sizes and default lifetimes.
	SessionTokenBytes            = 32
	CSRFTokenBytes               = 32
	ChallengeTokenBytes          = 32
	DefaultSessionTTL            = 24 * time.Hour
	DefaultSessionMaxTTL         = 7 * 24 * time.Hour
	DefaultSessionTouchInterval  = 5 * time.Minute
	DefaultChallengeTTL          = 5 * time.Minute
	DefaultStepUpGraceWindow     = 10 * time.Minute
	MaxUserAgentRunes            = 256
	maxPendingChallenges         = 1024
	maxPendingChallengesPerAdmin = 8
	maxChallengeAttempts         = 5
)

// SessionInfo is the secret-free representation of an active admin session.
// It never exposes TokenHash or CSRFToken.
type SessionInfo struct {
	ID         int64     `json:"id"`
	Current    bool      `json:"current"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// SanitizeUserAgent trims whitespace, strips control characters (including CR/LF
// and Unicode line/paragraph separators), and caps the result to MaxUserAgentRunes runes.
func SanitizeUserAgent(ua string) string {
	trimmed := strings.TrimSpace(ua)
	if trimmed == "" {
		return ""
	}
	capHint := len(trimmed)
	if capHint > MaxUserAgentRunes {
		capHint = MaxUserAgentRunes
	}
	var b strings.Builder
	b.Grow(capHint)
	count := 0
	started := false
	for _, r := range trimmed {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			continue
		}
		if !started && unicode.IsSpace(r) {
			continue
		}
		if count >= MaxUserAgentRunes {
			break
		}
		started = true
		b.WriteRune(r)
		count++
	}
	return strings.TrimRightFunc(b.String(), unicode.IsSpace)
}

// CookieOptions controls how session and CSRF cookie Secure flags are computed.
type CookieOptions struct {
	// SecurePolicy is "auto" (default), "always", or "never".
	SecurePolicy string
	// TrustProxy enables inspecting X-Forwarded-Proto when RemoteAddr matches TrustedProxies.
	TrustProxy bool
	// TrustedProxies restricts which immediate peer IPs are trusted when TrustProxy is true.
	// Nil defaults to loopback (127.0.0.0/8, ::1/128); an explicit non-nil empty slice trusts no peer.
	TrustedProxies []netip.Prefix
}

var (
	// ErrUnauthenticated indicates missing, invalid, or expired authentication state.
	ErrUnauthenticated = errors.New("auth: authentication required")
	// ErrInvalidChallenge indicates a missing, expired, or already-consumed TOTP login challenge.
	ErrInvalidChallenge = errors.New("auth: invalid or expired login challenge")
	// ErrStepUpRequired indicates a sensitive operation requires recent step-up re-authentication.
	ErrStepUpRequired = errors.New("auth: step-up verification required")
)

// HashToken computes the hex-encoded SHA-256 hash of a raw bearer/session/challenge token.
// Only this digest is persisted in PostgreSQL sessions.token_hash or in-memory challenge maps.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// IsSecureRequest reports whether the incoming request arrived over HTTPS directly
// or, when trustProxy is true and RemoteAddr belongs to trustedProxies (defaulting
// to loopback 127.0.0.0/8 and ::1/128 when omitted/nil), via a reverse proxy
// advertising X-Forwarded-Proto: https. Only the rightmost comma-separated token
// from the last X-Forwarded-Proto header entry is inspected to prevent client spoofing.
func IsSecureRequest(r *http.Request, trustProxy bool, trustedProxies ...netip.Prefix) bool {
	return ratelimit.IsSecureRequest(r, trustProxy, trustedProxies...)
}

// ResolveSecureCookie computes the cookie Secure attribute according to opts.SecurePolicy
// ("auto" | "always" | "never"). Empty or unknown policies fall back to "auto".
func ResolveSecureCookie(r *http.Request, opts CookieOptions) bool {
	switch strings.ToLower(strings.TrimSpace(opts.SecurePolicy)) {
	case SecureCookiesAlways:
		return true
	case SecureCookiesNever:
		return false
	default:
		return IsSecureRequest(r, opts.TrustProxy, opts.TrustedProxies...)
	}
}

func setCookieReplace(w http.ResponseWriter, c *http.Cookie) {
	if c == nil {
		return
	}
	v := c.String()
	if v == "" {
		return
	}
	prefix := c.Name + "="
	existing := w.Header().Values("Set-Cookie")
	if len(existing) == 0 {
		w.Header().Add("Set-Cookie", v)
		return
	}
	w.Header().Del("Set-Cookie")
	for _, h := range existing {
		if !strings.HasPrefix(h, prefix) {
			w.Header().Add("Set-Cookie", h)
		}
	}
	w.Header().Add("Set-Cookie", v)
}

// SetSessionCookie writes the HttpOnly SameSite=Strict session cookie, replacing any prior
// Set-Cookie header for the same cookie name on w.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, sessionToken string, expiresAt time.Time, now time.Time, opts CookieOptions) {
	secure := ResolveSecureCookie(r, opts)
	maxAge := int(expiresAt.Sub(now).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}

	//nolint:gosec // G124: Secure follows CookieOptions policy (auto/always/never) so loopback HTTP and HTTPS proxies both work safely.
	setCookieReplace(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// SetSessionCookies writes the HttpOnly session cookie and readable CSRF cookie.
func SetSessionCookies(w http.ResponseWriter, r *http.Request, sessionToken, csrfToken string, expiresAt time.Time, now time.Time, opts CookieOptions) {
	SetSessionCookie(w, r, sessionToken, expiresAt, now, opts)
	SetCSRFCookie(w, r, csrfToken, expiresAt, now, opts)
}

// SetCSRFCookie writes the non-HttpOnly SameSite=Strict CSRF cookie, replacing any prior
// Set-Cookie header for the same cookie name on w.
func SetCSRFCookie(w http.ResponseWriter, r *http.Request, csrfToken string, expiresAt time.Time, now time.Time, opts CookieOptions) {
	secure := ResolveSecureCookie(r, opts)
	maxAge := int(expiresAt.Sub(now).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	//nolint:gosec // G124: Double-submit CSRF cookie intentionally sets HttpOnly=false for SPA header echoing; Secure follows CookieOptions policy.
	setCookieReplace(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    csrfToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearSessionCookies expires both session and CSRF cookies immediately, replacing any prior
// Set-Cookie headers for those cookie names on w.
func ClearSessionCookies(w http.ResponseWriter, r *http.Request, opts CookieOptions) {
	secure := ResolveSecureCookie(r, opts)
	epoch := time.Unix(0, 0).UTC()

	//nolint:gosec // G124: Clearing cookie mirrors CookieOptions Secure policy to match the original cookie scope.
	setCookieReplace(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  epoch,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
	//nolint:gosec // G124: Clearing CSRF cookie mirrors original HttpOnly=false and CookieOptions Secure policy.
	setCookieReplace(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    "",
		Path:     "/",
		Expires:  epoch,
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

type pendingChallenge struct {
	adminID   int64
	expiresAt time.Time
	createdAt time.Time
	attempts  int
	inFlight  bool
}

// challengeStore manages bounded, short-lived, single-use TOTP login challenges keyed by SHA-256 hash.
type challengeStore struct {
	mu          sync.Mutex
	ttl         time.Duration
	maxEntries  int
	maxPerAdmin int
	entries     map[string]*pendingChallenge
}

func newChallengeStore(ttl time.Duration, maxEntries int) *challengeStore {
	if ttl <= 0 {
		ttl = DefaultChallengeTTL
	}
	if maxEntries <= 0 {
		maxEntries = maxPendingChallenges
	}
	return &challengeStore{
		ttl:         ttl,
		maxEntries:  maxEntries,
		maxPerAdmin: maxPendingChallengesPerAdmin,
		entries:     make(map[string]*pendingChallenge),
	}
}

func (c *challengeStore) issue(adminID int64, now time.Time) (string, error) {
	token, err := crypto.RandomToken(ChallengeTokenBytes)
	if err != nil {
		return "", err
	}
	hash := HashToken(token)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.pruneExpiredLocked(now)
	for c.countForAdminLocked(adminID) >= c.maxPerAdmin {
		if !c.evictOldestForAdminLocked(adminID) {
			return "", ErrAuthBusy
		}
	}
	if len(c.entries) >= c.maxEntries {
		c.evictOldestLocked()
	}
	c.entries[hash] = &pendingChallenge{
		adminID:   adminID,
		expiresAt: now.Add(c.ttl),
		createdAt: now,
	}
	return token, nil
}

// acquire reserves a valid, unexpired challenge for exclusive verification so
// concurrent requests with the same challenge token cannot both redeem it.
func (c *challengeStore) acquire(token string, now time.Time) (tokenHash string, adminID int64, err error) {
	if strings.TrimSpace(token) == "" {
		return "", 0, ErrInvalidChallenge
	}
	hash := HashToken(token)

	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[hash]
	if !ok {
		return "", 0, ErrInvalidChallenge
	}
	if !now.Before(entry.expiresAt) {
		delete(c.entries, hash)
		return "", 0, ErrInvalidChallenge
	}
	if entry.inFlight {
		return "", 0, ErrInvalidChallenge
	}
	entry.inFlight = true
	return hash, entry.adminID, nil
}

// exists reports whether tokenHash is still pending (not revoked or consumed).
func (c *challengeStore) exists(tokenHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.entries[tokenHash]
	return ok
}

// consume permanently removes a redeemed challenge (enforcing single-use).
// It returns false if the challenge was already revoked (e.g. via password reset or TOTP disable).
func (c *challengeStore) consume(tokenHash string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[tokenHash]; !ok {
		return false
	}
	delete(c.entries, tokenHash)
	return true
}

// revokeAdmin invalidates all pending TOTP login challenges belonging to adminID.
func (c *challengeStore) revokeAdmin(adminID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if e.adminID == adminID {
			delete(c.entries, k)
		}
	}
}

// releaseInFlight clears the in-flight reservation without counting a TOTP attempt
// (used when a pre-verification guard such as per-account TOTP backoff rejects the request).
func (c *challengeStore) releaseInFlight(tokenHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[tokenHash]; ok {
		entry.inFlight = false
	}
}

// releaseAfterFailure releases an in-flight lock after a bad TOTP code and
// permanently invalidates the challenge once maxChallengeAttempts is reached.
func (c *challengeStore) releaseAfterFailure(tokenHash string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[tokenHash]
	if !ok {
		return
	}
	entry.inFlight = false
	entry.attempts++
	if entry.attempts >= maxChallengeAttempts {
		delete(c.entries, tokenHash)
	}
}

func (c *challengeStore) countForAdminLocked(adminID int64) int {
	count := 0
	for _, e := range c.entries {
		if e.adminID == adminID {
			count++
		}
	}
	return count
}

func (c *challengeStore) evictOldestForAdminLocked(adminID int64) bool {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, e := range c.entries {
		if e.adminID != adminID || e.inFlight {
			continue
		}
		if first || e.createdAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.createdAt
			first = false
		}
	}
	if first {
		return false
	}
	delete(c.entries, oldestKey)
	return true
}

func (c *challengeStore) pruneExpiredLocked(now time.Time) {
	for k, e := range c.entries {
		if !e.inFlight && !now.Before(e.expiresAt) {
			delete(c.entries, k)
		}
	}
}

func (c *challengeStore) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, e := range c.entries {
		if e.inFlight {
			continue
		}
		if first || e.createdAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.createdAt
			first = false
		}
	}
	if !first {
		delete(c.entries, oldestKey)
	}
}
