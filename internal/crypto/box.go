package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
)

const (
	// KeySize is the required AES-256 key length in bytes.
	KeySize = 32

	// VersionPrefix prefixes legacy v1 encrypted strings stored in PostgreSQL *_enc columns.
	VersionPrefix = "v1:"

	// Version2Prefix prefixes v2 key-ID-tagged AAD-bound encrypted strings ("v2:<kid>:<base64>").
	Version2Prefix = "v2:"

	// BytesV2Prefix prefixes v2 key-ID-tagged AAD-bound BYTEA ciphertexts ("WGV2:<kid>:<raw>").
	BytesV2Prefix = "WGV2:"

	// KeyIDHexLen is the canonical lowercase hex length of derived key IDs (32-bit digest prefix).
	KeyIDHexLen = 8

	// maxRandomTokenBytes bounds RandomToken allocations to prevent misuse.
	maxRandomTokenBytes = 1 << 20
)

var (
	// ErrInvalidKey indicates a missing, malformed, or wrong-length encryption key.
	ErrInvalidKey = errors.New("crypto: invalid key")

	// ErrInvalidCiphertext indicates truncated, malformed, or unauthenticated ciphertext.
	ErrInvalidCiphertext = errors.New("crypto: invalid ciphertext")

	// ErrEmptyAAD indicates an empty or malformed AAD context passed to a v2 AAD-bound operation.
	ErrEmptyAAD = errors.New("crypto: AAD is required for v2 encryption")

	// ErrUnknownKeyID indicates the ciphertext references a key ID not present in the Box keyring.
	ErrUnknownKeyID = errors.New("crypto: unknown key id")

	// ErrLegacyV1Rejected indicates a legacy v1/raw ciphertext was rejected because strict_v2 is enabled.
	ErrLegacyV1Rejected = errors.New("crypto: legacy v1 ciphertext rejected in strict_v2 mode")

	// ErrSymlink indicates that a symlink was encountered on a secret path or parent directory.
	ErrSymlink = errors.New("crypto: refusing to follow symlink")

	// ErrInsecurePermissions indicates file permissions looser than 0600 or unexpected ownership.
	ErrInsecurePermissions = errors.New("crypto: insecure key file permissions")
)

// Box provides authenticated symmetric encryption using AES-256-GCM with
// a fresh 12-byte cryptographically random nonce per encryption, key-ID-tagged
// v2 envelopes with mandatory AAD, and optional multi-key decryption for rotation.
// Box is safe for concurrent use by multiple goroutines.
type Box struct {
	primaryKID string
	aead       cipher.AEAD
	keysByKID  map[string]cipher.AEAD
	legacyKeys []cipher.AEAD
	strictV2   atomic.Bool
}

// ComputeKeyID derives a deterministic, non-secret 8-character lowercase hex key ID
// from a 32-byte AES-256 master key using domain-separated SHA-256.
func ComputeKeyID(key []byte) (string, error) {
	if len(key) != KeySize {
		return "", fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidKey, KeySize, len(key))
	}
	h := sha256.New()
	_, _ = h.Write([]byte("waygate-kid-v1:"))
	_, _ = h.Write(key)
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	kid := hex.EncodeToString(sum[:KeyIDHexLen/2])
	SecureZero(sum[:])
	return kid, nil
}

// NewBox constructs an AES-256-GCM Box from a single 32-byte primary key.
func NewBox(key []byte) (*Box, error) {
	return NewBoxWithKeyring(key)
}

// NewBoxStrict constructs an AES-256-GCM Box with strict_v2 enabled so legacy v1/raw
// ciphertexts are rejected fail-closed from initialization.
func NewBoxStrict(primaryKey []byte, previousKeys ...[]byte) (*Box, error) {
	box, err := NewBoxWithKeyring(primaryKey, previousKeys...)
	if err != nil {
		return nil, err
	}
	box.SetStrictV2(true)
	return box, nil
}

// NewBoxWithKeyring constructs an AES-256-GCM Box that encrypts with primaryKey
// and can transparently decrypt ciphertexts sealed under primaryKey or any key
// in previousKeys (supporting zero-downtime key rotation and v1->v2 upgrades).
func NewBoxWithKeyring(primaryKey []byte, previousKeys ...[]byte) (*Box, error) {
	primaryAEAD, primaryKID, err := newGCMForKey(primaryKey)
	if err != nil {
		return nil, err
	}

	keysByKID := make(map[string]cipher.AEAD, 1+len(previousKeys))
	keysByKID[primaryKID] = primaryAEAD
	legacyKeys := make([]cipher.AEAD, 0, 1+len(previousKeys))
	legacyKeys = append(legacyKeys, primaryAEAD)

	for _, prev := range previousKeys {
		if len(prev) == 0 {
			continue
		}
		aead, kid, err := newGCMForKey(prev)
		if err != nil {
			return nil, err
		}
		if _, dup := keysByKID[kid]; dup {
			continue
		}
		keysByKID[kid] = aead
		legacyKeys = append(legacyKeys, aead)
	}

	return &Box{
		primaryKID: primaryKID,
		aead:       primaryAEAD,
		keysByKID:  keysByKID,
		legacyKeys: legacyKeys,
	}, nil
}

func newGCMForKey(key []byte) (cipher.AEAD, string, error) {
	if len(key) != KeySize {
		return nil, "", fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidKey, KeySize, len(key))
	}

	keyCopy := make([]byte, KeySize)
	copy(keyCopy, key)
	defer SecureZero(keyCopy)

	kid, err := ComputeKeyID(keyCopy)
	if err != nil {
		return nil, "", err
	}
	block, err := aes.NewCipher(keyCopy)
	if err != nil {
		return nil, "", fmt.Errorf("%w: cipher init failed", ErrInvalidKey)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, "", fmt.Errorf("%w: gcm init failed", ErrInvalidKey)
	}
	return aead, kid, nil
}

// KeyID returns the deterministic key ID of the active primary key.
func (b *Box) KeyID() string {
	if b == nil {
		return ""
	}
	return b.primaryKID
}

// SetStrictV2 configures whether legacy v1/raw ciphertexts are rejected on decryption.
func (b *Box) SetStrictV2(strict bool) {
	if b == nil {
		return
	}
	b.strictV2.Store(strict)
}

// StrictV2 reports whether legacy v1/raw ciphertexts are rejected on decryption.
func (b *Box) StrictV2() bool {
	if b == nil {
		return false
	}
	return b.strictV2.Load()
}

// KeyringSize returns the total number of distinct encryption keys loaded in this Box keyring.
func (b *Box) KeyringSize() int {
	if b == nil {
		return 0
	}
	return len(b.keysByKID)
}

// FormatAAD builds a canonical "<table>:<column>:<row_id>" AAD string.
// Returns "" if any component is empty so callers fail closed on EncryptStringV2 / EncryptBytesV2.
func FormatAAD(table, column, rowID string) string {
	t := strings.TrimSpace(table)
	c := strings.TrimSpace(column)
	r := strings.TrimSpace(rowID)
	if t == "" || c == "" || r == "" {
		return ""
	}
	return t + ":" + c + ":" + r
}

// FormatRowAAD builds a canonical "<table>:<column>:<row_id>" AAD string for positive int64 primary keys.
func FormatRowAAD(table, column string, rowID int64) string {
	if rowID <= 0 {
		return ""
	}
	return FormatAAD(table, column, strconv.FormatInt(rowID, 10))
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
	return sealAEAD(b.aead, plaintext, aad)
}

func sealAEAD(aead cipher.AEAD, plaintext, aad []byte) ([]byte, error) {
	nonceSize := aead.NonceSize()
	out := make([]byte, nonceSize, nonceSize+len(plaintext)+aead.Overhead())
	if _, err := io.ReadFull(rand.Reader, out); err != nil {
		return nil, fmt.Errorf("crypto: failed to generate nonce: %w", err)
	}
	return aead.Seal(out, out, plaintext, aad), nil
}

// Decrypt authenticates and decrypts a ciphertext produced by Encrypt.
func (b *Box) Decrypt(ciphertext []byte) ([]byte, error) {
	return b.DecryptWithAAD(ciphertext, nil)
}

// DecryptWithAAD authenticates and decrypts a ciphertext produced by EncryptWithAAD
// using the exact same additional authenticated data across the Box keyring.
func (b *Box) DecryptWithAAD(ciphertext, aad []byte) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, ErrInvalidKey
	}
	for _, aead := range b.legacyKeys {
		pt, err := openAEAD(aead, ciphertext, aad)
		if err == nil {
			return pt, nil
		}
	}
	return nil, ErrInvalidCiphertext
}

func openAEAD(aead cipher.AEAD, ciphertext, aad []byte) ([]byte, error) {
	nonceSize := aead.NonceSize()
	if len(ciphertext) < nonceSize+aead.Overhead() {
		return nil, ErrInvalidCiphertext
	}
	nonce := ciphertext[:nonceSize]
	sealed := ciphertext[nonceSize:]

	plaintext, err := aead.Open(nil, nonce, sealed, aad)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	if plaintext == nil {
		return []byte{}, nil
	}
	return plaintext, nil
}

// EncryptString encrypts plaintext and formats it as legacy "v1:" + standard base64(nonce||ciphertext||tag).
// Prefer EncryptStringV2 with table/column/row AAD for all database *_enc writes.
func (b *Box) EncryptString(plaintext string) (string, error) {
	pt := []byte(plaintext)
	defer SecureZero(pt)
	raw, err := b.EncryptWithAAD(pt, nil)
	if err != nil {
		return "", err
	}
	return VersionPrefix + base64.StdEncoding.EncodeToString(raw), nil
}

// DecryptString parses and decrypts a legacy "v1:" string produced by EncryptString.
func (b *Box) DecryptString(encoded string) (string, error) {
	if b == nil || b.aead == nil {
		return "", ErrInvalidKey
	}
	if b.strictV2.Load() {
		return "", fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrLegacyV1Rejected)
	}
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
	if b == nil || b.aead == nil {
		return "", ErrInvalidKey
	}
	if b.strictV2.Load() {
		return "", fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrLegacyV1Rejected)
	}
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

// EncryptStringV2 encrypts plaintext into the v2 envelope format "v2:<kid>:<base64(nonce||ct||tag)>"
// with mandatory non-empty AAD bound to (table, column, row_id).
func (b *Box) EncryptStringV2(plaintext, aad string) (string, error) {
	if b == nil || b.aead == nil {
		return "", ErrInvalidKey
	}
	cleanAAD := strings.TrimSpace(aad)
	if cleanAAD == "" {
		return "", ErrEmptyAAD
	}
	pt := []byte(plaintext)
	defer SecureZero(pt)

	fullAAD := []byte(Version2Prefix + b.primaryKID + ":" + cleanAAD)
	raw, err := sealAEAD(b.aead, pt, fullAAD)
	if err != nil {
		return "", err
	}
	return Version2Prefix + b.primaryKID + ":" + base64.StdEncoding.EncodeToString(raw), nil
}

// DecryptStringV2 decrypts a "v2:<kid>:<base64>" envelope authenticating the mandatory AAD,
// and transparently reads legacy "v1:<base64>" rows during upgrades and key rotations.
func (b *Box) DecryptStringV2(encoded, aad string) (string, error) {
	if b == nil || b.aead == nil {
		return "", ErrInvalidKey
	}
	cleanAAD := strings.TrimSpace(aad)
	if cleanAAD == "" {
		return "", ErrEmptyAAD
	}
	if strings.HasPrefix(encoded, Version2Prefix) {
		return b.decryptV2String(encoded, cleanAAD)
	}
	if strings.HasPrefix(encoded, VersionPrefix) {
		if b.strictV2.Load() {
			return "", fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrLegacyV1Rejected)
		}
		return b.decryptLegacyV1String(encoded, cleanAAD)
	}
	return "", ErrInvalidCiphertext
}

func (b *Box) decryptV2String(encoded, cleanAAD string) (string, error) {
	rest := encoded[len(Version2Prefix):]
	kid, b64, ok := strings.Cut(rest, ":")
	if !ok || !isValidKeyID(kid) || b64 == "" {
		return "", ErrInvalidCiphertext
	}
	aead, exists := b.keysByKID[kid]
	if !exists {
		return "", fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrUnknownKeyID)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	fullAAD := []byte(Version2Prefix + kid + ":" + cleanAAD)
	pt, err := openAEAD(aead, raw, fullAAD)
	if err != nil {
		return "", err
	}
	defer SecureZero(pt)
	return string(pt), nil
}

func (b *Box) decryptLegacyV1String(encoded, cleanAAD string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded[len(VersionPrefix):])
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	if pt, err := b.DecryptWithAAD(raw, nil); err == nil {
		defer SecureZero(pt)
		return string(pt), nil
	}
	pt, err := b.DecryptWithAAD(raw, versionedStringAAD(cleanAAD))
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	defer SecureZero(pt)
	return string(pt), nil
}

// ParseV2KeyID returns the key ID if encoded is a well-formed "v2:<kid>:<payload>" string.
func ParseV2KeyID(encoded string) (string, bool) {
	if !strings.HasPrefix(encoded, Version2Prefix) {
		return "", false
	}
	rest := encoded[len(Version2Prefix):]
	kid, payload, ok := strings.Cut(rest, ":")
	if !ok || !isValidKeyID(kid) || payload == "" {
		return "", false
	}
	return kid, true
}

// EncryptBytesV2 seals binary plaintext into "WGV2:<kid>:<nonce||ct||tag>" with mandatory non-empty AAD.
func (b *Box) EncryptBytesV2(plaintext []byte, aad string) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, ErrInvalidKey
	}
	cleanAAD := strings.TrimSpace(aad)
	if cleanAAD == "" {
		return nil, ErrEmptyAAD
	}
	header := BytesV2Prefix + b.primaryKID + ":"
	fullAAD := []byte(header + cleanAAD)
	raw, err := sealAEAD(b.aead, plaintext, fullAAD)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(header)+len(raw))
	out = append(out, header...)
	out = append(out, raw...)
	return out, nil
}

// DecryptBytesV2 decrypts a "WGV2:<kid>:<raw>" binary envelope authenticating aad,
// and transparently reads legacy raw AES-GCM BYTEA rows sealed with legacyAAD (or aad).
func (b *Box) DecryptBytesV2(ciphertext []byte, aad, legacyAAD string) ([]byte, error) {
	if b == nil || b.aead == nil {
		return nil, ErrInvalidKey
	}
	cleanAAD := strings.TrimSpace(aad)
	if cleanAAD == "" {
		return nil, ErrEmptyAAD
	}
	if bytes.HasPrefix(ciphertext, []byte(BytesV2Prefix)) {
		return b.decryptV2Bytes(ciphertext, cleanAAD)
	}
	if b.strictV2.Load() {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrLegacyV1Rejected)
	}
	fallbackAAD := strings.TrimSpace(legacyAAD)
	if fallbackAAD == "" {
		fallbackAAD = cleanAAD
	}
	if pt, err := b.DecryptWithAAD(ciphertext, []byte(fallbackAAD)); err == nil {
		return pt, nil
	}
	if fallbackAAD != cleanAAD {
		return b.DecryptWithAAD(ciphertext, []byte(cleanAAD))
	}
	return nil, ErrInvalidCiphertext
}

func (b *Box) decryptV2Bytes(ciphertext []byte, cleanAAD string) ([]byte, error) {
	rest := ciphertext[len(BytesV2Prefix):]
	colonIdx := bytes.IndexByte(rest, ':')
	if colonIdx <= 0 || colonIdx+1 >= len(rest) {
		return nil, ErrInvalidCiphertext
	}
	kid := string(rest[:colonIdx])
	if !isValidKeyID(kid) {
		return nil, ErrInvalidCiphertext
	}
	aead, exists := b.keysByKID[kid]
	if !exists {
		return nil, fmt.Errorf("%w: %w", ErrInvalidCiphertext, ErrUnknownKeyID)
	}
	fullAAD := []byte(BytesV2Prefix + kid + ":" + cleanAAD)
	return openAEAD(aead, rest[colonIdx+1:], fullAAD)
}

// ParseBytesV2KeyID returns the key ID if ciphertext carries a valid "WGV2:<kid>:" header.
func ParseBytesV2KeyID(ciphertext []byte) (string, bool) {
	if !bytes.HasPrefix(ciphertext, []byte(BytesV2Prefix)) {
		return "", false
	}
	rest := ciphertext[len(BytesV2Prefix):]
	colonIdx := bytes.IndexByte(rest, ':')
	if colonIdx <= 0 || colonIdx+1 >= len(rest) {
		return "", false
	}
	kid := string(rest[:colonIdx])
	if !isValidKeyID(kid) {
		return "", false
	}
	return kid, true
}

// StringCipher is the minimal string encryption interface shared across auth, server, and services.
type StringCipher interface {
	EncryptString(plaintext string) (string, error)
	DecryptString(encoded string) (string, error)
}

type v2StringCipher interface {
	EncryptStringV2(plaintext, aad string) (string, error)
	DecryptStringV2(encoded, aad string) (string, error)
}

// IsEncryptedString reports whether raw carries a known Waygate string envelope prefix ("v1:" or "v2:").
func IsEncryptedString(raw string) bool {
	return strings.HasPrefix(raw, Version2Prefix) || strings.HasPrefix(raw, VersionPrefix)
}

// IsLegacyV1String reports whether raw uses the legacy "v1:" string envelope prefix.
func IsLegacyV1String(raw string) bool {
	return strings.HasPrefix(raw, VersionPrefix)
}

// IsLegacyRawBytes reports whether non-empty ciphertext lacks the "WGV2:" envelope prefix.
func IsLegacyRawBytes(ciphertext []byte) bool {
	return len(ciphertext) > 0 && !bytes.HasPrefix(ciphertext, []byte(BytesV2Prefix))
}

// EncryptField seals plaintext with mandatory row-bound AAD into the v2 envelope when c supports it,
// falling back to legacy EncryptString only for minimal test doubles.
func EncryptField(c StringCipher, plaintext, aad string) (string, error) {
	if c == nil {
		return "", ErrInvalidKey
	}
	if v2, ok := c.(v2StringCipher); ok {
		return v2.EncryptStringV2(plaintext, aad)
	}
	return c.EncryptString(plaintext)
}

// DecryptField opens a v2 (AAD-authenticated) or legacy v1 string envelope when c supports v2,
// falling back to DecryptString only for minimal test doubles.
func DecryptField(c StringCipher, encoded, aad string) (string, error) {
	if c == nil {
		return "", ErrInvalidKey
	}
	if v2, ok := c.(v2StringCipher); ok {
		return v2.DecryptStringV2(encoded, aad)
	}
	return c.DecryptString(encoded)
}

func isValidKeyID(kid string) bool {
	if len(kid) == 0 || len(kid) > 32 {
		return false
	}
	for i := 0; i < len(kid); i++ {
		c := kid[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !isAlphaNum {
			return false
		}
	}
	return true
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
