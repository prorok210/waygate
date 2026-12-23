package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/crypto"
)

const (
	// SecretPrefix identifies Waygate outbound webhook signing secrets.
	SecretPrefix = "whsec_"

	// SignaturePrefix prefixes the hex-encoded HMAC-SHA256 digest in X-Waygate-Signature-256.
	SignaturePrefix = "sha256="

	secretRandomBytes = 32
)

// GenerateSecret returns a cryptographically random webhook signing secret.
func GenerateSecret() (string, error) {
	tok, err := crypto.RandomToken(secretRandomBytes)
	if err != nil {
		return "", fmt.Errorf("webhooks: generate signing secret: %w", err)
	}
	return SecretPrefix + tok, nil
}

// SignPayload computes "sha256=<hex>" using HMAC-SHA256 over "<unixTimestamp>.<rawBody>".
func SignPayload(secret string, unixTimestamp int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(unixTimestamp, 10)))
	_, _ = mac.Write([]byte{'.'})
	_, _ = mac.Write(rawBody)
	return SignaturePrefix + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature checks an X-Waygate-Signature-256 header in constant time.
func VerifySignature(secret string, unixTimestamp int64, rawBody []byte, header string) bool {
	if secret == "" || !strings.HasPrefix(header, SignaturePrefix) {
		return false
	}
	expected := SignPayload(secret, unixTimestamp, rawBody)
	return hmac.Equal([]byte(expected), []byte(header))
}
