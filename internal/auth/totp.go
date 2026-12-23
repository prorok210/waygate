package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // G505: RFC 6238 TOTP requires HMAC-SHA1 for authenticator app compatibility.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
)

const (
	// TOTP RFC 6238 parameters.
	TOTPIssuer    = "Waygate"
	TOTPDigits    = 6
	TOTPPeriodSec = 30
	TOTPSkewSteps = 1
	TOTPSecretLen = 20 // 160-bit secret per RFC 4226/6238 for HMAC-SHA1

	// Recovery code settings.
	RecoveryCodeCount        = 8
	RecoveryCodeLength       = 16
	legacyRecoveryCodeLength = 8
	recoverySaltLen          = 16
	// Unambiguous Base32-like alphabet (32 symbols = 5 bits/char => 80 bits per 16-char code).
	recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	// ErrInvalidTOTPSecret indicates a malformed Base32 TOTP secret.
	ErrInvalidTOTPSecret = errors.New("auth: invalid TOTP secret")
	// ErrInvalidTOTPCode indicates a TOTP or recovery code failed verification.
	ErrInvalidTOTPCode = errors.New("auth: invalid verification code")
	// ErrTOTPReplay indicates a TOTP code for this or an earlier time-step was already used.
	ErrTOTPReplay = errors.New("auth: TOTP code already used")
)

var totpBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret creates a cryptographically random 160-bit Base32 secret (no padding).
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, TOTPSecretLen)
	defer crypto.SecureZero(buf)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("auth: generate TOTP secret: %w", err)
	}
	return totpBase32.EncodeToString(buf), nil
}

// BuildOTPAuthURI builds a standard RFC 6238 otpauth:// provisioning URI.
func BuildOTPAuthURI(issuer, account, secret string) string {
	if strings.TrimSpace(issuer) == "" {
		issuer = TOTPIssuer
	}
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", strings.ToUpper(strings.TrimSpace(secret)))
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	// Produce deterministic key ordering with secret and issuer first.
	rawQuery := fmt.Sprintf(
		"secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		url.QueryEscape(q.Get("secret")),
		url.QueryEscape(q.Get("issuer")),
	)
	return "otpauth://totp/" + label + "?" + rawQuery
}

// GenerateTOTPCode computes the 6-digit RFC 6238 TOTP code for secret at time at.
func GenerateTOTPCode(secret string, at time.Time) (string, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}
	defer crypto.SecureZero(key)

	step := at.UTC().Unix() / TOTPPeriodSec
	return hotpSHA1(key, step), nil
}

// VerifyTOTPCode validates a 6-digit TOTP code against secret within the ±1 step skew window.
// On success, it returns the matched time step (for replay protection) and ok=true.
func VerifyTOTPCode(secret, code string, at time.Time) (int64, bool, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return 0, false, err
	}
	defer crypto.SecureZero(key)

	normalized := strings.TrimSpace(code)
	if len(normalized) != TOTPDigits {
		return 0, false, nil
	}
	for i := 0; i < len(normalized); i++ {
		if normalized[i] < '0' || normalized[i] > '9' {
			return 0, false, nil
		}
	}

	currentStep := at.UTC().Unix() / TOTPPeriodSec
	codeBytes := []byte(normalized)

	var matchedStep int64
	matched := false
	for delta := int64(-TOTPSkewSteps); delta <= TOTPSkewSteps; delta++ {
		step := currentStep + delta
		if step < 0 {
			continue
		}
		candidate := hotpSHA1(key, step)
		if subtle.ConstantTimeCompare(codeBytes, []byte(candidate)) == 1 {
			matchedStep = step
			matched = true
		}
	}
	return matchedStep, matched, nil
}

func decodeTOTPSecret(secret string) ([]byte, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	clean = strings.TrimRight(clean, "=")
	if clean == "" {
		return nil, ErrInvalidTOTPSecret
	}
	key, err := totpBase32.DecodeString(clean)
	if err != nil || len(key) < 10 {
		return nil, ErrInvalidTOTPSecret
	}
	return key, nil
}

func hotpSHA1(key []byte, counter int64) string {
	var msg [8]byte
	if counter < 0 {
		counter = 0
	}
	binary.BigEndian.PutUint64(msg[:], uint64(counter)) // #nosec G115 -- counter is clamped to >= 0 above

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	return fmt.Sprintf("%06d", code%1000000)
}

// totpReplayGuard tracks the highest accepted TOTP time step per admin ID to prevent
// reuse of a TOTP code within the same or earlier time step.
type totpReplayGuard struct {
	mu       sync.Mutex
	lastStep map[int64]int64
}

func newTOTPReplayGuard() *totpReplayGuard {
	return &totpReplayGuard{
		lastStep: make(map[int64]int64),
	}
}

// checkAndMark atomically checks whether step is strictly greater than any previously
// accepted step for adminID and records it if so.
func (g *totpReplayGuard) checkAndMark(adminID int64, step int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if prev, ok := g.lastStep[adminID]; ok && step <= prev {
		return false
	}
	g.lastStep[adminID] = step
	return true
}

func (g *totpReplayGuard) clear(adminID int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.lastStep, adminID)
}

type recoveryHashEntry struct {
	Salt string `json:"salt"`
	Hash string `json:"hash"`
}

// GenerateRecoveryCodes generates RecoveryCodeCount (8) one-time 80-bit recovery codes
// formatted as "XXXX-XXXX-XXXX-XXXX", along with their salted SHA-256 JSON representation.
func GenerateRecoveryCodes() ([]string, string, error) {
	codes := make([]string, 0, RecoveryCodeCount)
	entries := make([]recoveryHashEntry, 0, RecoveryCodeCount)
	alphaLen := big.NewInt(int64(len(recoveryAlphabet)))

	for i := 0; i < RecoveryCodeCount; i++ {
		var raw [RecoveryCodeLength]byte
		for j := 0; j < RecoveryCodeLength; j++ {
			n, err := rand.Int(rand.Reader, alphaLen)
			if err != nil {
				crypto.SecureZero(raw[:])
				return nil, "", fmt.Errorf("auth: generate recovery code: %w", err)
			}
			raw[j] = recoveryAlphabet[n.Int64()]
		}
		formatted := string(raw[0:4]) + "-" + string(raw[4:8]) + "-" + string(raw[8:12]) + "-" + string(raw[12:16])

		salt := make([]byte, recoverySaltLen)
		if _, err := io.ReadFull(rand.Reader, salt); err != nil {
			crypto.SecureZero(raw[:])
			return nil, "", fmt.Errorf("auth: generate recovery salt: %w", err)
		}
		digest := hashRecoveryCode(salt, string(raw[:]))
		crypto.SecureZero(raw[:])
		entries = append(entries, recoveryHashEntry{
			Salt: base64.RawStdEncoding.EncodeToString(salt),
			Hash: hex.EncodeToString(digest[:]),
		})
		crypto.SecureZero(salt)
		codes = append(codes, formatted)
	}

	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, "", fmt.Errorf("auth: marshal recovery hashes: %w", err)
	}
	return codes, string(encoded), nil
}

// ConsumeRecoveryCode checks candidate against the stored JSON salted hashes in constant time.
// If matched, it returns (remainingJSON, true, nil) with the matched code removed.
func ConsumeRecoveryCode(hashesJSON, candidate string) (string, bool, error) {
	normalized, ok := normalizeRecoveryCode(candidate)
	if !ok {
		return hashesJSON, false, nil
	}
	if strings.TrimSpace(hashesJSON) == "" || strings.TrimSpace(hashesJSON) == "[]" {
		return "[]", false, nil
	}

	var entries []recoveryHashEntry
	if err := json.Unmarshal([]byte(hashesJSON), &entries); err != nil {
		return "", false, fmt.Errorf("auth: decode recovery hashes: %w", err)
	}

	matchIdx := -1
	for i, e := range entries {
		salt, err := base64.RawStdEncoding.DecodeString(e.Salt)
		if err != nil || len(salt) == 0 {
			continue
		}
		expected, err := hex.DecodeString(e.Hash)
		if err != nil || len(expected) != sha256.Size {
			crypto.SecureZero(salt)
			continue
		}
		got := hashRecoveryCode(salt, normalized)
		crypto.SecureZero(salt)
		if subtle.ConstantTimeCompare(got[:], expected) == 1 && matchIdx == -1 {
			matchIdx = i
		}
	}

	if matchIdx == -1 {
		return hashesJSON, false, nil
	}

	remaining := make([]recoveryHashEntry, 0, len(entries)-1)
	remaining = append(remaining, entries[:matchIdx]...)
	remaining = append(remaining, entries[matchIdx+1:]...)

	out, err := json.Marshal(remaining)
	if err != nil {
		return "", false, fmt.Errorf("auth: encode remaining recovery hashes: %w", err)
	}
	return string(out), true, nil
}

// CountRecoveryCodes returns the number of unused recovery code hashes stored in hashesJSON.
func CountRecoveryCodes(hashesJSON string) (int, error) {
	trimmed := strings.TrimSpace(hashesJSON)
	if trimmed == "" || trimmed == "[]" {
		return 0, nil
	}
	var entries []recoveryHashEntry
	if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
		return 0, fmt.Errorf("auth: decode recovery hashes: %w", err)
	}
	return len(entries), nil
}

func normalizeRecoveryCode(raw string) (string, bool) {
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	cleaned := strings.NewReplacer("-", "", " ", "").Replace(trimmed)
	if len(cleaned) != RecoveryCodeLength && len(cleaned) != legacyRecoveryCodeLength {
		return "", false
	}
	for i := 0; i < len(cleaned); i++ {
		if !strings.ContainsRune(recoveryAlphabet, rune(cleaned[i])) {
			return "", false
		}
	}
	return cleaned, true
}

func hashRecoveryCode(salt []byte, normalizedCode string) [sha256.Size]byte {
	h := sha256.New()
	_, _ = h.Write(salt)
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(normalizedCode))
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}
