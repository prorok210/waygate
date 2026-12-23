package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ratelimit"
	"github.com/prorok210/waygate/internal/store"
)

const (
	// APITokenPrefix marks Waygate scoped personal access tokens.
	APITokenPrefix = "wg_pat_"
	// APITokenRandomBytes provides 256 bits of entropy per token.
	APITokenRandomBytes = 32
	// apiTokenDisplayPrefixLen keeps only 6 chars of the random suffix visible in UI listings.
	apiTokenDisplayPrefixLen = 6
	// DefaultAPITokenTouchInterval throttles last_used_at DB updates on active API tokens.
	DefaultAPITokenTouchInterval = 5 * time.Minute
	// MaxAPITokenNameLen bounds human-readable token names.
	MaxAPITokenNameLen = 64
	// MaxAPITokenCIDRs bounds optional allowed CIDR allowlists per token.
	MaxAPITokenCIDRs = 32
	// MaxAPITokenLifetimeDays bounds optional API token expiry duration.
	MaxAPITokenLifetimeDays = 365
)

// Supported scoped API token permissions (least-privilege allow-list).
const (
	ScopeReadNodes          = "read:nodes"
	ScopeWriteNodes         = "write:nodes"
	ScopeReadChains         = "read:chains"
	ScopeWriteChains        = "write:chains"
	ScopeReadGateways       = "read:gateways"
	ScopeReadUsers          = "read:users"
	ScopeWriteUsers         = "write:users"
	ScopeReadSubscriptions  = "read:subscriptions"
	ScopeWriteSubscriptions = "write:subscriptions"
	ScopeReadMirrors        = "read:mirrors"
	ScopeReadMetrics        = "read:metrics"
	ScopeReadAlerts         = "read:alerts"
	ScopeReadAudit          = "read:audit"
	ScopeClusterApply       = "cluster:apply"
)

// ValidAPITokenScopes lists every supported scoped API token permission in deterministic order.
var ValidAPITokenScopes = []string{
	ScopeReadNodes,
	ScopeWriteNodes,
	ScopeReadChains,
	ScopeWriteChains,
	ScopeReadGateways,
	ScopeReadUsers,
	ScopeWriteUsers,
	ScopeReadSubscriptions,
	ScopeWriteSubscriptions,
	ScopeReadMirrors,
	ScopeReadMetrics,
	ScopeReadAlerts,
	ScopeReadAudit,
	ScopeClusterApply,
}

var (
	// ErrInvalidAPITokenInput indicates malformed token creation parameters.
	ErrInvalidAPITokenInput = errors.New("auth: invalid API token input")
	// ErrAPITokenStoreUnsupported indicates the configured store does not persist API tokens.
	ErrAPITokenStoreUnsupported = errors.New("auth: API token store is not configured")
	// ErrAPITokenCIDRDenied indicates a valid PAT was presented from outside its allowed_cidrs.
	ErrAPITokenCIDRDenied = errors.New("auth: API token source IP not permitted")
)

type apiTokenStore interface {
	CreateAPIToken(ctx context.Context, tok *store.APIToken) error
	GetAPITokenByHash(ctx context.Context, tokenHash string) (*store.APIToken, error)
	GetAPITokenByID(ctx context.Context, id int64) (*store.APIToken, error)
	ListAPITokens(ctx context.Context, adminID int64) ([]store.APIToken, error)
	TouchAPITokenLastUsed(ctx context.Context, id int64, usedAt time.Time) error
	RevokeAPIToken(ctx context.Context, id, adminID int64, revokedAt time.Time) error
}

var _ apiTokenStore = (*store.Store)(nil)

// APITokenInfo is the secret-free representation of a scoped API token.
type APITokenInfo struct {
	ID           int64      `json:"id"`
	AdminID      int64      `json:"admin_id"`
	Name         string     `json:"name"`
	TokenPrefix  string     `json:"token_prefix"`
	Role         string     `json:"role"`
	Scopes       []string   `json:"scopes"`
	AllowedCIDRs []string   `json:"allowed_cidrs"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// CreateAPITokenParams captures validated input for issuing a scoped API token.
type CreateAPITokenParams struct {
	AdminID      int64
	Actor        string
	Name         string
	Role         string
	Scopes       []string
	AllowedCIDRs []string
	ExpiresAt    *time.Time
}

// GenerateAPIToken creates a cryptographically random wg_pat_<b64url> token (256 bits entropy)
// along with its short non-secret display prefix and SHA-256 hex digest.
func GenerateAPIToken() (rawToken, displayPrefix, tokenHash string, err error) {
	buf := make([]byte, APITokenRandomBytes)
	defer crypto.SecureZero(buf)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", "", fmt.Errorf("auth: generate API token: %w", err)
	}
	suffix := base64.RawURLEncoding.EncodeToString(buf)
	rawToken = APITokenPrefix + suffix
	displayPrefix = APITokenPrefix + suffix[:apiTokenDisplayPrefixLen]
	tokenHash = HashToken(rawToken)
	return rawToken, displayPrefix, tokenHash, nil
}

// ExtractBearerToken extracts a Bearer token from the Authorization header.
// It returns (token, true) whenever an Authorization header starts with "Bearer " (case-insensitive),
// even if empty/invalid, so callers never silently fall back to cookies.
func ExtractBearerToken(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authHdr) >= 7 && strings.EqualFold(authHdr[:7], "Bearer ") {
		return strings.TrimSpace(authHdr[7:]), true
	}
	return "", false
}

// ValidateAPITokenName normalizes and validates a human-readable API token label.
func ValidateAPITokenName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > MaxAPITokenNameLen {
		return "", fmt.Errorf("%w: name must be 1..%d characters", ErrInvalidAPITokenInput, MaxAPITokenNameLen)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: name must not contain control characters", ErrInvalidAPITokenInput)
		}
	}
	return name, nil
}

// ValidateAPITokenScopes validates and deduplicates requested API token scopes.
func ValidateAPITokenScopes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: at least one scope is required", ErrInvalidAPITokenInput)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		scope := strings.TrimSpace(item)
		if !slices.Contains(ValidAPITokenScopes, scope) {
			return nil, fmt.Errorf("%w: unsupported scope %q", ErrInvalidAPITokenInput, scope)
		}
		if _, dup := seen[scope]; dup {
			continue
		}
		seen[scope] = struct{}{}
		out = append(out, scope)
	}
	return out, nil
}

func parseAPITokenCIDREntry(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		pfx, err := netip.ParsePrefix(s)
		if err != nil || !pfx.IsValid() || pfx.Bits() == 0 || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() {
			return netip.Prefix{}, fmt.Errorf("%w: invalid CIDR %q (non-/0 IPv4/IPv6 CIDR required)", ErrInvalidAPITokenInput, s)
		}
		return pfx.Masked(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil || !addr.IsValid() || addr.Zone() != "" || addr.Is4In6() {
		return netip.Prefix{}, fmt.Errorf("%w: invalid IP or CIDR %q (non-/0 IPv4/IPv6 address or CIDR required)", ErrInvalidAPITokenInput, s)
	}
	return netip.PrefixFrom(addr, addr.BitLen()).Masked(), nil
}

// ValidateAPITokenCIDRs validates and canonicalizes optional CIDR allowlist entries.
func ValidateAPITokenCIDRs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	if len(raw) > MaxAPITokenCIDRs {
		return nil, fmt.Errorf("%w: allowed_cidrs must not exceed %d entries", ErrInvalidAPITokenInput, MaxAPITokenCIDRs)
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		s := strings.TrimSpace(entry)
		if s == "" {
			continue
		}
		pfx, err := parseAPITokenCIDREntry(s)
		if err != nil {
			return nil, err
		}
		canon := pfx.String()
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		out = append(out, canon)
	}
	return out, nil
}

func clientAddrAllowedByCIDRs(addr netip.Addr, cidrs []string) bool {
	if len(cidrs) == 0 {
		return true
	}
	if !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, raw := range cidrs {
		pfx, err := netip.ParsePrefix(raw)
		if err != nil || !pfx.IsValid() {
			continue
		}
		if pfx.Contains(unmapped) {
			return true
		}
	}
	return false
}

// HasScope reports whether ac grants scope. Session-authenticated requests return true
// (subject to RBAC role checks); PAT requests return true only if scope is explicitly listed.
func (ac *AuthContext) HasScope(scope string) bool {
	if ac == nil {
		return false
	}
	if !ac.IsPAT {
		return true
	}
	return slices.Contains(ac.APITokenScopes, scope)
}

// CreateAPIToken validates input, persists a hashed wg_pat_ token, audits creation (never logging
// the raw token), and returns (plaintextToken, info, nil) once.
func (m *Manager) CreateAPIToken(ctx context.Context, p CreateAPITokenParams) (string, *APITokenInfo, error) {
	ts, ok := m.store.(apiTokenStore)
	if !ok {
		return "", nil, ErrAPITokenStoreUnsupported
	}
	if p.AdminID <= 0 {
		return "", nil, fmt.Errorf("%w: admin_id is required", ErrInvalidAPITokenInput)
	}
	role, err := m.resolveAPITokenRoleForCreator(ctx, p.AdminID, p.Role)
	if err != nil {
		return "", nil, err
	}
	name, err := ValidateAPITokenName(p.Name)
	if err != nil {
		return "", nil, err
	}
	scopes, err := ValidateAPITokenScopes(p.Scopes)
	if err != nil {
		return "", nil, err
	}
	cidrs, err := ValidateAPITokenCIDRs(p.AllowedCIDRs)
	if err != nil {
		return "", nil, err
	}
	now := m.Now()
	var exp *time.Time
	if p.ExpiresAt != nil {
		t := p.ExpiresAt.UTC()
		if !t.After(now) {
			return "", nil, fmt.Errorf("%w: expires_at must be in the future", ErrInvalidAPITokenInput)
		}
		if t.After(now.Add(MaxAPITokenLifetimeDays * 24 * time.Hour)) {
			return "", nil, fmt.Errorf("%w: expires_at must not exceed %d days", ErrInvalidAPITokenInput, MaxAPITokenLifetimeDays)
		}
		exp = &t
	}

	rawToken, prefix, hash, err := GenerateAPIToken()
	if err != nil {
		return "", nil, err
	}
	rec := &store.APIToken{
		AdminID:      p.AdminID,
		Name:         name,
		TokenPrefix:  prefix,
		TokenHash:    hash,
		Role:         role,
		Scopes:       scopes,
		AllowedCIDRs: cidrs,
		ExpiresAt:    exp,
		CreatedAt:    now,
	}
	if err := ts.CreateAPIToken(ctx, rec); err != nil {
		return "", nil, err
	}
	actor := strings.TrimSpace(p.Actor)
	if actor == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "auth.api_token.create", "api_token", strconv.FormatInt(rec.ID, 10), map[string]any{
		"name":          rec.Name,
		"token_prefix":  rec.TokenPrefix,
		"role":          rec.Role,
		"scopes":        rec.Scopes,
		"allowed_cidrs": rec.AllowedCIDRs,
		"has_expiry":    rec.ExpiresAt != nil,
	})
	return rawToken, apiTokenToInfo(*rec), nil
}

// ListAPITokens returns secret-free metadata for API tokens (all if adminID == 0).
func (m *Manager) ListAPITokens(ctx context.Context, adminID int64) ([]APITokenInfo, error) {
	ts, ok := m.store.(apiTokenStore)
	if !ok {
		return nil, ErrAPITokenStoreUnsupported
	}
	rows, err := ts.ListAPITokens(ctx, adminID)
	if err != nil {
		return nil, err
	}
	out := make([]APITokenInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, *apiTokenToInfo(r))
	}
	return out, nil
}

// RevokeAPIToken revokes an API token and records a secret-free audit log entry.
func (m *Manager) RevokeAPIToken(ctx context.Context, tokenID, adminID int64, actor string) error {
	ts, ok := m.store.(apiTokenStore)
	if !ok {
		return ErrAPITokenStoreUnsupported
	}
	if err := ts.RevokeAPIToken(ctx, tokenID, adminID, m.Now()); err != nil {
		return err
	}
	if strings.TrimSpace(actor) == "" {
		actor = "system"
	}
	_ = m.audit.Record(ctx, actor, "auth.api_token.revoke", "api_token", strconv.FormatInt(tokenID, 10), nil)
	return nil
}

func (m *Manager) authenticatePAT(ctx context.Context, rawToken string, clientAddr netip.Addr) (*AuthContext, error) {
	ts, ok := m.store.(apiTokenStore)
	if !ok || !strings.HasPrefix(rawToken, APITokenPrefix) {
		return nil, ErrUnauthenticated
	}
	tok, err := ts.GetAPITokenByHash(ctx, HashToken(rawToken))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUnauthenticated
		}
		return nil, err
	}
	now := m.Now()
	if tok.RevokedAt != nil {
		return nil, ErrUnauthenticated
	}
	if tok.ExpiresAt != nil && !now.Before(*tok.ExpiresAt) {
		return nil, ErrUnauthenticated
	}
	if !clientAddrAllowedByCIDRs(clientAddr, tok.AllowedCIDRs) {
		_ = m.audit.Record(ctx, "pat:"+tok.TokenPrefix, "auth.api_token.denied", "api_token", strconv.FormatInt(tok.ID, 10), map[string]any{
			"reason":    "cidr_denied",
			"client_ip": ratelimit.FormatClientIPKey(clientAddr),
		})
		return nil, ErrAPITokenCIDRDenied
	}
	admin, err := m.store.GetAdminByID(ctx, tok.AdminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, ErrUnauthenticated
		}
		return nil, err
	}
	effectiveRole, err := effectivePATRole(admin.Role, tok.Role)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) >= DefaultAPITokenTouchInterval {
		_ = ts.TouchAPITokenLastUsed(ctx, tok.ID, now)
	}
	scopes := make([]string, len(tok.Scopes))
	copy(scopes, tok.Scopes)
	return &AuthContext{
		Admin: AdminIdentity{
			ID:          admin.ID,
			Username:    admin.Username,
			Role:        effectiveRole,
			TOTPEnabled: admin.TOTPEnabled,
		},
		IsPAT:          true,
		APITokenID:     tok.ID,
		APITokenName:   tok.Name,
		APITokenPrefix: tok.TokenPrefix,
		APITokenScopes: scopes,
	}, nil
}

func (m *Manager) resolveAPITokenRoleForCreator(ctx context.Context, adminID int64, rawRole string) (string, error) {
	admin, err := m.store.GetAdminByID(ctx, adminID)
	if err != nil {
		return "", err
	}
	adminRole, err := ValidateAdminRole(admin.Role)
	if err != nil {
		return "", fmt.Errorf("%w: creator has invalid role", ErrInvalidAPITokenInput)
	}
	role := strings.ToLower(strings.TrimSpace(rawRole))
	if role == "" {
		role = RoleOwner
	}
	role, err = ValidateAdminRole(role)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidAPITokenInput, err)
	}
	if !RoleAtLeast(adminRole, role) {
		return "", fmt.Errorf("%w: token role %q cannot exceed creator role %q", ErrInvalidAPITokenInput, role, adminRole)
	}
	return role, nil
}

// effectivePATRole caps effective privileges at min(admin's current role, token's role)
// so demoting the issuing admin immediately lowers the token's ceiling as well.
func effectivePATRole(rawAdminRole, rawTokenRole string) (string, error) {
	adminRole, err := ValidateAdminRole(rawAdminRole)
	if err != nil {
		return "", err
	}
	tokRole, err := ValidateAdminRole(rawTokenRole)
	if err != nil {
		return "", err
	}
	if !RoleAtLeast(adminRole, tokRole) {
		return adminRole, nil
	}
	return tokRole, nil
}

func apiTokenToInfo(tok store.APIToken) *APITokenInfo {
	scopes := make([]string, len(tok.Scopes))
	copy(scopes, tok.Scopes)
	cidrs := make([]string, len(tok.AllowedCIDRs))
	copy(cidrs, tok.AllowedCIDRs)
	return &APITokenInfo{
		ID:           tok.ID,
		AdminID:      tok.AdminID,
		Name:         tok.Name,
		TokenPrefix:  tok.TokenPrefix,
		Role:         tok.Role,
		Scopes:       scopes,
		AllowedCIDRs: cidrs,
		ExpiresAt:    tok.ExpiresAt,
		LastUsedAt:   tok.LastUsedAt,
		RevokedAt:    tok.RevokedAt,
		CreatedAt:    tok.CreatedAt,
	}
}
