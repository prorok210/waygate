package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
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
)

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
	if err := ValidatePasswordStrength(password); err != nil {
		return "", err
	}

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
	if password == "" || len(password) > MaxPasswordBytes || strings.ContainsRune(password, '\x00') {
		return false, nil
	}

	params, salt, expectedHash, err := parsePHCArgon2id(encodedHash)
	if err != nil {
		return false, err
	}
	defer crypto.SecureZero(salt)
	defer crypto.SecureZero(expectedHash)

	pwdBytes := []byte(password)
	defer crypto.SecureZero(pwdBytes)

	derived := argon2.IDKey(pwdBytes, salt, params.timeCost, params.memory, params.threads, uint32(len(expectedHash)))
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

	if !strings.HasPrefix(parts[2], "v=") {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}
	ver, err := strconv.Atoi(parts[2][2:])
	if err != nil || ver != argon2.Version {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}

	paramParts := strings.Split(parts[3], ",")
	if len(paramParts) != 3 {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}

	var p argon2Params
	var seenM, seenT, seenP bool
	for _, kv := range paramParts {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			return argon2Params{}, nil, nil, ErrInvalidHash
		}
		k, v := kv[:eq], kv[eq+1:]
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return argon2Params{}, nil, nil, ErrInvalidHash
		}
		switch k {
		case "m":
			if seenM || uint32(n) < minVerifyMemory || uint32(n) > maxVerifyMemory {
				return argon2Params{}, nil, nil, ErrInvalidHash
			}
			p.memory = uint32(n)
			seenM = true
		case "t":
			if seenT || uint32(n) < minVerifyTime || uint32(n) > maxVerifyTime {
				return argon2Params{}, nil, nil, ErrInvalidHash
			}
			p.timeCost = uint32(n)
			seenT = true
		case "p":
			if seenP || n < uint64(minVerifyThread) || n > uint64(maxVerifyThread) {
				return argon2Params{}, nil, nil, ErrInvalidHash
			}
			p.threads = uint8(n)
			seenP = true
		default:
			return argon2Params{}, nil, nil, ErrInvalidHash
		}
	}
	if !seenM || !seenT || !seenP {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < minVerifySalt || len(salt) > maxVerifySalt {
		return argon2Params{}, nil, nil, ErrInvalidHash
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) < minVerifyKey || len(hash) > maxVerifyKey {
		crypto.SecureZero(salt)
		return argon2Params{}, nil, nil, ErrInvalidHash
	}

	return p, salt, hash, nil
}

var (
	dummyHashOnce sync.Once
	dummyHashVal  string
)

// verifyDummyPassword runs an Argon2id derivation against a lazily generated dummy hash
// so invalid-username login attempts take comparable CPU time to valid-username attempts.
func verifyDummyPassword(password string) {
	dummyHashOnce.Do(func() {
		// Dynamically generated at runtime; never hardcoded in source.
		rnd, err := crypto.RandomToken(24)
		if err != nil {
			return
		}
		h, err := HashPassword(rnd)
		if err == nil {
			dummyHashVal = h
		}
	})
	if dummyHashVal != "" {
		_, _ = VerifyPassword(password, dummyHashVal)
	}
}
