package tunnel

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	wgcrypto "github.com/prorok210/waygate/internal/crypto"
)

const enrollEnvelopeVersionV1 = "v1-ecdh-p256-aes256gcm"

// EnrollInfoResponse is served by GET /agent/enroll so wss:// clients behind an L7 TLS proxy
// can verify the control plane's pinned internal CA and encrypt the join token end-to-end
// to the control plane's tunnel server public key before transmitting any secret.
type EnrollInfoResponse struct {
	CACertPEM     string `json:"ca_cert_pem"`
	EnrollCertPEM string `json:"enroll_cert_pem"`
}

// EncryptedEnrollEnvelope wraps a JSON EnrollRequest encrypted end-to-end using
// ephemeral ECDH P-256 + HKDF-SHA256 + AES-256-GCM bound to the pinned CA fingerprint.
type EncryptedEnrollEnvelope struct {
	Version         string `json:"version"`
	EphemeralPubKey string `json:"ephemeral_pub_key"`
	Nonce           string `json:"nonce"`
	Ciphertext      string `json:"ciphertext"`
}

type encryptedEnrollRequestWire struct {
	EncryptedEnvelope *EncryptedEnrollEnvelope `json:"encrypted_envelope"`
}

// SealEnrollRequest encrypts plaintext JSON EnrollRequest end-to-end to serverPub
// authenticated with caFP (lowercase 64-char SHA-256 hex).
func SealEnrollRequest(plaintext []byte, serverPub *ecdsa.PublicKey, caFP string) (*EncryptedEnrollEnvelope, error) {
	if len(plaintext) == 0 || serverPub == nil || strings.TrimSpace(caFP) == "" {
		return nil, errors.New("tunnel: invalid enrollment encryption inputs")
	}
	srvECDH, err := serverPub.ECDH()
	if err != nil {
		return nil, fmt.Errorf("tunnel: convert server enrollment public key: %w", err)
	}
	ephPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("tunnel: generate ephemeral enrollment key: %w", err)
	}
	shared, err := ephPriv.ECDH(srvECDH)
	if err != nil {
		return nil, fmt.Errorf("tunnel: compute enrollment ECDH secret: %w", err)
	}
	defer wgcrypto.SecureZero(shared)

	ephPubBytes := ephPriv.PublicKey().Bytes()
	aesKey, err := deriveEnrollAEADKey(shared, caFP, ephPubBytes, srvECDH.Bytes())
	if err != nil {
		return nil, err
	}
	defer wgcrypto.SecureZero(aesKey)

	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, fmt.Errorf("tunnel: init enrollment cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("tunnel: init enrollment AEAD: %w", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("tunnel: generate enrollment nonce: %w", err)
	}
	aad := enrollEnvelopeAAD(caFP)
	ct := aead.Seal(nil, nonce, plaintext, aad)
	return &EncryptedEnrollEnvelope{
		Version:         enrollEnvelopeVersionV1,
		EphemeralPubKey: base64.StdEncoding.EncodeToString(ephPubBytes),
		Nonce:           base64.StdEncoding.EncodeToString(nonce),
		Ciphertext:      base64.StdEncoding.EncodeToString(ct),
	}, nil
}

// OpenEnrollRequest decrypts an EncryptedEnrollEnvelope using waygated's ECDSA P-256 tunnel private key.
func OpenEnrollRequest(env *EncryptedEnrollEnvelope, serverPriv crypto.PrivateKey, caFP string) ([]byte, error) {
	if env == nil || env.Version != enrollEnvelopeVersionV1 {
		return nil, errors.New("unsupported encrypted enrollment envelope version")
	}
	ecPriv, ok := serverPriv.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("server enrollment key is not ECDSA P-256")
	}
	srvECDH, err := ecPriv.ECDH()
	if err != nil {
		return nil, errors.New("server enrollment key conversion failed")
	}
	ephPubBytes, err := base64.StdEncoding.DecodeString(env.EphemeralPubKey)
	if err != nil {
		return nil, errors.New("malformed ephemeral enrollment public key")
	}
	ephPub, err := ecdh.P256().NewPublicKey(ephPubBytes)
	if err != nil {
		return nil, errors.New("invalid ephemeral enrollment public key")
	}
	shared, err := srvECDH.ECDH(ephPub)
	if err != nil {
		return nil, errors.New("enrollment key exchange failed")
	}
	defer wgcrypto.SecureZero(shared)

	aesKey, err := deriveEnrollAEADKey(shared, caFP, ephPubBytes, srvECDH.PublicKey().Bytes())
	if err != nil {
		return nil, err
	}
	defer wgcrypto.SecureZero(aesKey)

	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, errors.New("malformed enrollment nonce")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, errors.New("malformed enrollment ciphertext")
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, errors.New("enrollment cipher init failed")
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("enrollment AEAD init failed")
	}
	if len(nonce) != aead.NonceSize() {
		return nil, errors.New("invalid enrollment nonce length")
	}
	plain, err := aead.Open(nil, nonce, ct, enrollEnvelopeAAD(caFP))
	if err != nil {
		return nil, errors.New("encrypted enrollment envelope authentication failed")
	}
	return plain, nil
}

func deriveEnrollAEADKey(shared []byte, caFP string, ephPub, srvPub []byte) ([]byte, error) {
	info := make([]byte, 0, len(enrollEnvelopeVersionV1)+1+len(ephPub)+len(srvPub))
	info = append(info, enrollEnvelopeVersionV1...)
	info = append(info, ':')
	info = append(info, ephPub...)
	info = append(info, srvPub...)
	return hkdf.Key(sha256.New, shared, []byte(caFP), string(info), 32)
}

func enrollEnvelopeAAD(caFP string) []byte {
	return []byte(enrollEnvelopeVersionV1 + ":" + caFP)
}
