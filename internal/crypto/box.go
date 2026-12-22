package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
)

const (
	// KeySize is the required AES-256 key length in bytes.
	KeySize = 32

	// VersionPrefix prefixes versioned encrypted strings stored in PostgreSQL *_enc columns.
	VersionPrefix = "v1:"

	// maxRandomTokenBytes bounds RandomToken allocations to prevent misuse.
	maxRandomTokenBytes = 1 << 20
)

var (
	// ErrInvalidKey indicates a missing, malformed, or wrong-length encryption key.
	ErrInvalidKey = errors.New("crypto: invalid key")

	// ErrInvalidCiphertext indicates truncated, malformed, or unauthenticated ciphertext.
	ErrInvalidCiphertext = errors.New("crypto: invalid ciphertext")

	// ErrSymlink indicates that a symlink was encountered on a secret path or parent directory.
	ErrSymlink = errors.New("crypto: refusing to follow symlink")

	// ErrInsecurePermissions indicates file permissions looser than 0600.
	ErrInsecurePermissions = errors.New("crypto: insecure key file permissions")
)

// Box provides authenticated symmetric encryption using AES-256-GCM with
// a fresh 12-byte cryptographically random nonce per encryption.
// Box is safe for concurrent use by multiple goroutines.
type Box struct {
	aead cipher.AEAD
}

// NewBox constructs an AES-256-GCM Box from a 32-byte key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidKey, KeySize, len(key))
	}

	keyCopy := make([]byte, KeySize)
	copy(keyCopy, key)
	defer SecureZero(keyCopy)

	block, err := aes.NewCipher(keyCopy)
	if err != nil {
		return nil, fmt.Errorf("%w: cipher init failed", ErrInvalidKey)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: gcm init failed", ErrInvalidKey)
	}

	return &Box{aead: aead}, nil
}

// Encrypt seals plaintext using AES-256-GCM (with empty AAD) and returns nonce || ciphertext || tag.
func (b *Box) Encrypt(plaintext []byte) ([]byte, error) {
	return b.EncryptWithAAD(plaintext, nil)
}

// EncryptWithAAD seals plaintext using AES-256-GCM with additional authenticated data
// and returns nonce || ciphertext || tag.
func (b *Box) EncryptWithAAD(plaintext, aad []byte) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, ErrInvalidKey
	}

	nonceSize := b.aead.NonceSize()
	out := make([]byte, nonceSize, nonceSize+len(plaintext)+b.aead.Overhead())
	if _, err := io.ReadFull(rand.Reader, out); err != nil {
		return nil, fmt.Errorf("crypto: failed to generate nonce: %w", err)
	}

	return b.aead.Seal(out, out, plaintext, aad), nil
}

// Decrypt authenticates and decrypts a ciphertext produced by Encrypt.
func (b *Box) Decrypt(ciphertext []byte) ([]byte, error) {
	return b.DecryptWithAAD(ciphertext, nil)
}

// DecryptWithAAD authenticates and decrypts a ciphertext produced by EncryptWithAAD
// using the exact same additional authenticated data.
func (b *Box) DecryptWithAAD(ciphertext, aad []byte) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, ErrInvalidKey
	}

	nonceSize := b.aead.NonceSize()
	if len(ciphertext) < nonceSize+b.aead.Overhead() {
		return nil, ErrInvalidCiphertext
	}

	nonce := ciphertext[:nonceSize]
	sealed := ciphertext[nonceSize:]

	plaintext, err := b.aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	if plaintext == nil {
		return []byte{}, nil
	}
	return plaintext, nil
}

// EncryptString encrypts plaintext and formats it as "v1:" + standard base64(nonce||ciphertext||tag).
func (b *Box) EncryptString(plaintext string) (string, error) {
	pt := []byte(plaintext)
	defer SecureZero(pt)
	raw, err := b.EncryptWithAAD(pt, nil)
	if err != nil {
		return "", err
	}
	return VersionPrefix + base64.StdEncoding.EncodeToString(raw), nil
}

// DecryptString parses and decrypts a versioned string produced by EncryptString.
func (b *Box) DecryptString(encoded string) (string, error) {
	if !strings.HasPrefix(encoded, VersionPrefix) {
		return "", ErrInvalidCiphertext
	}
	raw, err := base64.StdEncoding.DecodeString(encoded[len(VersionPrefix):])
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	pt, err := b.DecryptWithAAD(raw, nil)
	if err != nil {
		return "", err
	}
	defer SecureZero(pt)
	return string(pt), nil
}

// EncryptStringWithAAD encrypts plaintext while authenticating VersionPrefix + aad
// as GCM additional authenticated data and formats the result as "v1:" + base64(nonce||ciphertext||tag).
func (b *Box) EncryptStringWithAAD(plaintext, aad string) (string, error) {
	pt := []byte(plaintext)
	defer SecureZero(pt)
	raw, err := b.EncryptWithAAD(pt, versionedStringAAD(aad))
	if err != nil {
		return "", err
	}
	return VersionPrefix + base64.StdEncoding.EncodeToString(raw), nil
}

// DecryptStringWithAAD parses and decrypts a versioned string produced by EncryptStringWithAAD,
// authenticating VersionPrefix + aad.
func (b *Box) DecryptStringWithAAD(encoded, aad string) (string, error) {
	if !strings.HasPrefix(encoded, VersionPrefix) {
		return "", ErrInvalidCiphertext
	}
	raw, err := base64.StdEncoding.DecodeString(encoded[len(VersionPrefix):])
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	pt, err := b.DecryptWithAAD(raw, versionedStringAAD(aad))
	if err != nil {
		return "", err
	}
	defer SecureZero(pt)
	return string(pt), nil
}

func versionedStringAAD(aad string) []byte {
	return []byte(VersionPrefix + aad)
}

// SecureZero overwrites every byte of b with zero.
func SecureZero(b []byte) {
	clear(b)
	runtime.KeepAlive(b)
}

// RandomToken generates numBytes of cryptographically secure random bytes and
// returns them encoded with URL-safe base64 without padding.
func RandomToken(numBytes int) (string, error) {
	if numBytes <= 0 || numBytes > maxRandomTokenBytes {
		return "", fmt.Errorf("crypto: invalid random token length %d", numBytes)
	}
	buf := make([]byte, numBytes)
	defer SecureZero(buf)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("crypto: failed to read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
