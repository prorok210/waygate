package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/prorok210/waygate/internal/crypto"
)

const (
	// Argon2id parameters required by docs/ARCHITECTURE.md.
	Argon2Time    uint32 = 3
	Argon2Memory  uint32 = 64 * 1024 // 64 MiB in KiB
	Argon2Threads uint8  = 2
	Argon2KeyLen  uint32 = 32
	Argon2SaltLen        = 16

	// DefaultArgon2MaxConcurrency bounds simultaneous 64 MiB Argon2id derivations
	// to 2 (128 MiB peak) to prevent memory-exhaustion (OOM) DoS under concurrent
	// authentication bursts.
	DefaultArgon2MaxConcurrency = 2

	// DefaultArgon2AcquireTimeout is the default maximum duration Manager waits to
	// acquire an Argon2id semaphore slot before failing fast with ErrAuthBusy.
	DefaultArgon2AcquireTimeout = 2 * time.Second

	// Password policy boundaries.
	MinPasswordLength = 12
	MaxPasswordBytes  = 1024

	// Defensive verification bounds against DoS via malformed hashes.
	minVerifyMemory uint32 = 8 * 1024
	maxVerifyMemory uint32 = 256 * 1024
	minVerifyTime   uint32 = 1
	maxVerifyTime   uint32 = 10
	minVerifyThread uint8  = 1
	maxVerifyThread uint8  = 8
	minVerifySalt          = 8
	maxVerifySalt          = 64
	minVerifyKey           = 16
	maxVerifyKey           = 64
)

var (
	// ErrWeakPassword indicates a password fails minimum strength requirements.
	ErrWeakPassword = errors.New("auth: password does not meet strength requirements")
	// ErrInvalidHash indicates a malformed or unsupported PHC password hash.
	ErrInvalidHash = errors.New("auth: invalid password hash format")
	// ErrAuthBusy indicates the Argon2id concurrency semaphore was saturated or the caller's context expired.
	ErrAuthBusy = errors.New("auth: authentication busy, retry later")
)

var (
	defaultArgon2Sem      atomic.Pointer[chan struct{}]
	defaultArgon2Override atomic.Bool
)

func init() {
	sem := make(chan struct{}, DefaultArgon2MaxConcurrency)
	defaultArgon2Sem.Store(&sem)
}

func getDefaultArgon2Sem() chan struct{} {
	return *defaultArgon2Sem.Load()
}

// SetArgon2MaxConcurrency updates the default package-level Argon2id concurrency limit
// (primarily for tests) and returns a restore function that reinstates the previous semaphore.
// Values <= 0 restore DefaultArgon2MaxConcurrency.
func SetArgon2MaxConcurrency(limit int) func() {
	if limit <= 0 {
		limit = DefaultArgon2MaxConcurrency
	}
	sem := make(chan struct{}, limit)
	prev := defaultArgon2Sem.Swap(&sem)
	prevOverride := defaultArgon2Override.Swap(true)
	return func() {
		defaultArgon2Sem.Store(prev)
		defaultArgon2Override.Store(prevOverride)
	}
}

func acquireArgon2Slot(ctx context.Context, sem chan struct{}, timeout time.Duration) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAuthBusy, err)
	}
	if sem == nil {
		sem = getDefaultArgon2Sem()
	}

	waitCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		waitCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-waitCtx.Done():
		return nil, fmt.Errorf("%w: %w", ErrAuthBusy, waitCtx.Err())
	}
}

// ValidatePasswordStrength enforces minimum admin password requirements fail-closed.
func ValidatePasswordStrength(password string) error {
	if len(password) > MaxPasswordBytes {
		return fmt.Errorf("%w: password exceeds %d bytes", ErrWeakPassword, MaxPasswordBytes)
	}
	if strings.ContainsRune(password, '\x00') {
		return fmt.Errorf("%w: password must not contain NUL bytes", ErrWeakPassword)
	}
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fmt.Errorf("%w: password must be at least %d characters", ErrWeakPassword, MinPasswordLength)
	}
	if strings.TrimSpace(password) == "" {
		return fmt.Errorf("%w: password must not be blank", ErrWeakPassword)
	}
	return nil
}

// HashPassword validates password strength and returns an Argon2id PHC string:
// $argon2id$v=19$m=65536,t=3,p=2$<b64salt>$<b64hash>.
func HashPassword(password string) (string, error) {
	return HashPasswordContext(context.Background(), password)
}

// HashPasswordContext validates password strength, acquires a bounded Argon2id concurrency slot
// respecting ctx (returning ErrAuthBusy on cancellation/saturation), and returns a PHC hash string.
func HashPasswordContext(ctx context.Context, password string) (string, error) {
	return hashPasswordWithSem(ctx, password, getDefaultArgon2Sem(), 0)
}

func hashPasswordWithSem(ctx context.Context, password string, sem chan struct{}, timeout time.Duration) (string, error) {
	if err := ValidatePasswordStrength(password); err != nil {
		return "", err
	}

	release, err := acquireArgon2Slot(ctx, sem, timeout)
	if err != nil {
		return "", err
	}
	defer release()

	salt := make([]byte, Argon2SaltLen)
	defer crypto.SecureZero(salt)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("auth: generate password salt: %w", err)
	}

	pwdBytes := []byte(password)
	defer crypto.SecureZero(pwdBytes)

	hash := argon2.IDKey(pwdBytes, salt, Argon2Time, Argon2Memory, Argon2Threads, Argon2KeyLen)
	defer crypto.SecureZero(hash)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		Argon2Memory,
		Argon2Time,
		Argon2Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword verifies a plaintext password against a PHC Argon2id hash in constant time.
func VerifyPassword(password, encodedHash string) (bool, error) {
	return VerifyPasswordContext(context.Background(), password, encodedHash)
}

// VerifyPasswordContext verifies a plaintext password against a PHC Argon2id hash in constant time
// while guarding Argon2id memory allocation behind the bounded concurrency semaphore.
func VerifyPasswordContext(ctx context.Context, password, encodedHash string) (bool, error) {
	return verifyPasswordWithSem(ctx, password, encodedHash, getDefaultArgon2Sem(), 0)
}

func verifyPasswordWithSem(ctx context.Context, password, encodedHash string, sem chan struct{}, timeout time.Duration) (bool, error) {
	if password == "" || len(password) > MaxPasswordBytes || strings.ContainsRune(password, '\x00') {
		return false, nil
	}

	params, salt, expectedHash, err := parsePHCArgon2id(encodedHash)
	if err != nil {
		return false, err
	}
	defer crypto.SecureZero(salt)
	defer crypto.SecureZero(expectedHash)

	release, err := acquireArgon2Slot(ctx, sem, timeout)
	if err != nil {
		return false, err
	}
	defer release()

	pwdBytes := []byte(password)
	defer crypto.SecureZero(pwdBytes)

	if len(expectedHash) < minVerifyKey || len(expectedHash) > maxVerifyKey {
		return false, ErrInvalidHash
	}
	derived := argon2.IDKey(pwdBytes, salt, params.timeCost, params.memory, params.threads, uint32(len(expectedHash))) // #nosec G115 -- bounded to [minVerifyKey, maxVerifyKey] above
	defer crypto.SecureZero(derived)

	if subtle.ConstantTimeCompare(derived, expectedHash) == 1 {
		return true, nil
	}
	return false, nil
}

type argon2Params struct {
	memory   uint32
	timeCost uint32
	threads  uint8
}

func parsePHCArgon2id(encoded string) (argon2Params, []byte, []byte, error) {
	// Expected: $argon2id$v=19$m=65536,t=3,p=2$<salt>$<hash>
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}
	if err := parseArgon2Version(parts[2]); err != nil {
		return argon2Params{}, nil, nil, err
	}
	p, err := parseArgon2Params(parts[3])
	if err != nil {
		return argon2Params{}, nil, nil, err
	}
	salt, hash, err := decodeArgon2SaltAndHash(parts[4], parts[5])
	if err != nil {
		return argon2Params{}, nil, nil, err
	}
	return p, salt, hash, nil
}

func parseArgon2Version(raw string) error {
	if !strings.HasPrefix(raw, "v=") {
		return ErrInvalidHash
	}
	ver, err := strconv.Atoi(raw[2:])
	if err != nil || ver != argon2.Version {
		return ErrInvalidHash
	}
	return nil
}

func parseArgon2Params(raw string) (argon2Params, error) {
	paramParts := strings.Split(raw, ",")
	if len(paramParts) != 3 {
		return argon2Params{}, ErrInvalidHash
	}
	var p argon2Params
	seen := make(map[string]bool, 3)
	for _, kv := range paramParts {
		k, n, err := parseArgon2ParamKV(kv)
		if err != nil || seen[k] {
			return argon2Params{}, ErrInvalidHash
		}
		if err := applyArgon2Param(&p, k, n); err != nil {
			return argon2Params{}, err
		}
		seen[k] = true
	}
	if len(seen) != 3 {
		return argon2Params{}, ErrInvalidHash
	}
	return p, nil
}

func applyArgon2Param(p *argon2Params, key string, val uint32) error {
	switch key {
	case "m":
		if val < minVerifyMemory || val > maxVerifyMemory {
			return ErrInvalidHash
		}
		p.memory = val
	case "t":
		if val < minVerifyTime || val > maxVerifyTime {
			return ErrInvalidHash
		}
		p.timeCost = val
	case "p":
		if val < uint32(minVerifyThread) || val > uint32(maxVerifyThread) {
			return ErrInvalidHash
		}
		p.threads = uint8(val)
	default:
		return ErrInvalidHash
	}
	return nil
}

func parseArgon2ParamKV(kv string) (string, uint32, error) {
	eq := strings.IndexByte(kv, '=')
	if eq <= 0 {
		return "", 0, ErrInvalidHash
	}
	n, err := strconv.ParseUint(kv[eq+1:], 10, 32)
	if err != nil {
		return "", 0, ErrInvalidHash
	}
	return kv[:eq], uint32(n), nil
}

func decodeArgon2SaltAndHash(saltB64, hashB64 string) ([]byte, []byte, error) {
	salt, err := base64.RawStdEncoding.DecodeString(saltB64)
	if err != nil || len(salt) < minVerifySalt || len(salt) > maxVerifySalt {
		return nil, nil, ErrInvalidHash
	}
	hash, err := base64.RawStdEncoding.DecodeString(hashB64)
	if err != nil || len(hash) < minVerifyKey || len(hash) > maxVerifyKey {
		crypto.SecureZero(salt)
		return nil, nil, ErrInvalidHash
	}
	return salt, hash, nil
}

var (
	dummyHashOnce sync.Once
	dummyHashVal  string
)

// ensureDummyHash initializes the runtime dummy Argon2id hash once.
// NewManager invokes it eagerly so the first unknown-username login performs a single
// Argon2id derivation instead of paying a 2x timing anomaly.
func ensureDummyHash() (hash string, initializedNow bool) {
	dummyHashOnce.Do(func() {
		// Dynamically generated at runtime; never hardcoded in source.
		rnd, err := crypto.RandomToken(24)
		if err != nil {
			return
		}
		h, err := HashPasswordContext(context.Background(), rnd)
		if err == nil {
			dummyHashVal = h
			initializedNow = true
		}
	})
	return dummyHashVal, initializedNow
}

// verifyDummyPasswordWithSem runs a single Argon2id derivation against the runtime dummy hash
// so invalid-username login attempts take comparable CPU time to valid-username attempts
// while respecting the concurrency semaphore and caller context.
func verifyDummyPasswordWithSem(ctx context.Context, password string, sem chan struct{}, timeout time.Duration) error {
	if password == "" || len(password) > MaxPasswordBytes || strings.ContainsRune(password, '\x00') {
		return nil
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%w: %w", ErrAuthBusy, err)
		}
	}
	h, initializedNow := ensureDummyHash()
	if initializedNow || h == "" {
		// If lazy initialization ran during this call, a full Argon2id derivation
		// already executed; return immediately without paying a second derivation.
		return nil
	}
	_, err := verifyPasswordWithSem(ctx, password, h, sem, timeout)
	return err
}
