package xray

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"strings"
)

const (
	realityKeyByteLen     = 32
	realityKeyEncodedLen  = 43 // base64.RawURLEncoding.EncodedLen(32)
	realityShortIDByteLen = 8
	redactedSecretValue   = "[REDACTED]"
)

// RealityKeypair holds a newly generated X25519 keypair and random hex short ID
// formatted for Xray REALITY configuration (matching `xray x25519`).
type RealityKeypair struct {
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	ShortID    string `json:"short_id"`
}

// String formats RealityKeypair while redacting PrivateKey.
func (k RealityKeypair) String() string {
	return fmt.Sprintf("RealityKeypair{PrivateKey:%s, PublicKey:%q, ShortID:%q}", redactedSecretValue, k.PublicKey, k.ShortID)
}

// GoString formats RealityKeypair for %#v while redacting PrivateKey.
func (k RealityKeypair) GoString() string {
	return fmt.Sprintf("xray.RealityKeypair{PrivateKey:%q, PublicKey:%q, ShortID:%q}", redactedSecretValue, k.PublicKey, k.ShortID)
}

// LogValue implements slog.LogValuer while redacting PrivateKey.
func (k RealityKeypair) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("private_key", redactedSecretValue),
		slog.String("public_key", k.PublicKey),
		slog.String("short_id", k.ShortID),
	)
}

// GenerateRealityKeypair generates a fresh X25519 REALITY keypair and 8-byte
// random hex short ID using pure-Go crypto/ecdh and crypto/rand.
func GenerateRealityKeypair() (RealityKeypair, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return RealityKeypair{}, fmt.Errorf("xray: generate reality x25519 key: %w", err)
	}

	rawPriv := priv.Bytes()
	defer zeroBytes(rawPriv)

	// Clamp scalar per RFC 7748 so the encoded private key matches `xray x25519` byte-for-byte.
	// X25519 public key derivation applies identical clamping internally, so rawPub is unchanged.
	rawPriv[0] &= 248
	rawPriv[31] = (rawPriv[31] & 127) | 64

	rawPub := priv.PublicKey().Bytes()

	var shortIDBytes [realityShortIDByteLen]byte
	if _, err := io.ReadFull(rand.Reader, shortIDBytes[:]); err != nil {
		return RealityKeypair{}, fmt.Errorf("xray: generate reality short_id: %w", err)
	}

	return RealityKeypair{
		PrivateKey: base64.RawURLEncoding.EncodeToString(rawPriv),
		PublicKey:  base64.RawURLEncoding.EncodeToString(rawPub),
		ShortID:    hex.EncodeToString(shortIDBytes[:]),
	}, nil
}

// DeriveRealityPublicKey validates a raw base64url-encoded (no padding) 32-byte
// X25519 private key and returns its corresponding raw base64url public key.
// Returned errors never echo privateKey.
func DeriveRealityPublicKey(privateKey string) (string, error) {
	if len(privateKey) != realityKeyEncodedLen || strings.ContainsAny(privateKey, "\r\n") {
		return "", errors.New("xray: reality private key must be 43-character raw base64url (32 bytes)")
	}

	rawPriv, err := base64.RawURLEncoding.Strict().DecodeString(privateKey)
	if err != nil {
		return "", errors.New("xray: reality private key is not valid raw base64url")
	}
	defer zeroBytes(rawPriv)

	if len(rawPriv) != realityKeyByteLen {
		return "", errors.New("xray: reality private key must decode to exactly 32 bytes")
	}

	priv, err := ecdh.X25519().NewPrivateKey(rawPriv)
	if err != nil {
		return "", fmt.Errorf("xray: invalid x25519 private key: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

func zeroBytes(b []byte) {
	if len(b) == 0 {
		return
	}
	clear(b)
	runtime.KeepAlive(b)
}
