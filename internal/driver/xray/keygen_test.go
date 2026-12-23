package xray

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
)

func TestGenerateRealityKeypair_FormatRoundTripAndUniqueness(t *testing.T) {
	seenPriv := make(map[string]struct{}, 16)
	seenPub := make(map[string]struct{}, 16)
	seenSID := make(map[string]struct{}, 16)

	for i := 0; i < 16; i++ {
		kp, err := GenerateRealityKeypair()
		require.NoErrorf(t, err, "GenerateRealityKeypair() #%d", i)

		// Raw URL-safe base64 without padding: 32 bytes -> exactly 43 chars.
		require.Len(t, kp.PrivateKey, 43)
		require.Len(t, kp.PublicKey, 43)
		for _, field := range []struct {
			name string
			val  string
		}{
			{"PrivateKey", kp.PrivateKey},
			{"PublicKey", kp.PublicKey},
		} {
			assert.Falsef(t, strings.ContainsAny(field.val, "=+/ \t\r\n"), "%s contains non-raw-base64url characters", field.name)
			raw, err := base64.RawURLEncoding.Strict().DecodeString(field.val)
			require.NoErrorf(t, err, "%s strict raw base64url decode", field.name)
			assert.Lenf(t, raw, 32, "%s decoded len", field.name)
		}

		// ShortID: 8 random bytes -> 16 lowercase hex characters.
		require.Len(t, kp.ShortID, 16)
		assert.Equal(t, strings.ToLower(kp.ShortID), kp.ShortID, "ShortID must be lowercase hex")
		sidBytes, err := hex.DecodeString(kp.ShortID)
		require.NoErrorf(t, err, "ShortID %q hex decode", kp.ShortID)
		assert.Len(t, sidBytes, 8)
		require.NoErrorf(t, topology.ValidateShortID(kp.ShortID), "ShortID %q validateShortID", kp.ShortID)

		// Round-trip public key derivation.
		derived, err := DeriveRealityPublicKey(kp.PrivateKey)
		require.NoError(t, err, "DeriveRealityPublicKey")
		assert.Equal(t, kp.PublicKey, derived)

		// Uniqueness across generations.
		assert.NotContains(t, seenPriv, kp.PrivateKey, "duplicate private key generated")
		assert.NotContains(t, seenPub, kp.PublicKey, "duplicate public key generated")
		assert.NotContains(t, seenSID, kp.ShortID, "duplicate short_id generated")
		seenPriv[kp.PrivateKey] = struct{}{}
		seenPub[kp.PublicKey] = struct{}{}
		seenSID[kp.ShortID] = struct{}{}
	}
}

func TestDeriveRealityPublicKey_RFC7748TestVectors(t *testing.T) {
	// RFC 7748 Section 6.1 X25519 Diffie-Hellman test vectors (Alice and Bob).
	vectors := []struct {
		name    string
		privHex string
		pubHex  string
	}{
		{
			name:    "rfc7748_alice",
			privHex: "77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a",
			pubHex:  "8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a",
		},
		{
			name:    "rfc7748_bob",
			privHex: "5dab087e624a8a4b79e17f8b83800ee66f3bb1292618b6fd1c2f8b27ff88e0eb",
			pubHex:  "de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f",
		},
	}

	for _, tc := range vectors {
		t.Run(tc.name, func(t *testing.T) {
			privBytes, err := hex.DecodeString(tc.privHex)
			require.NoError(t, err, "decode privHex")
			wantPubBytes, err := hex.DecodeString(tc.pubHex)
			require.NoError(t, err, "decode pubHex")

			privB64 := base64.RawURLEncoding.EncodeToString(privBytes)
			wantPubB64 := base64.RawURLEncoding.EncodeToString(wantPubBytes)

			gotPubB64, err := DeriveRealityPublicKey(privB64)
			require.NoError(t, err, "DeriveRealityPublicKey")
			assert.Equal(t, wantPubB64, gotPubB64)
		})
	}
}

func TestDeriveRealityPublicKey_RejectsInvalidAndNeverEchoesInput(t *testing.T) {
	// Standard base64 containing '+' and '/' (32 bytes starting with 0xfb, 0xff).
	rawStd := make([]byte, 32)
	rawStd[0] = 0xfb
	rawStd[1] = 0xff
	stdNoPad := base64.RawStdEncoding.EncodeToString(rawStd)
	stdPadded := base64.URLEncoding.EncodeToString(rawStd)

	// Non-canonical raw base64url (trailing unused bits set in 43rd char).
	validB64 := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	nonCanonical := validB64[:42] + "B" // 'A' = 0b000000, 'B' = 0b000001 (non-zero trailing bit)

	cases := []struct {
		name string
		in   string
	}{
		{"empty", ""},
		{"too_short", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"too_long_padded", stdPadded},
		{"std_base64_chars", stdNoPad},
		{"non_canonical_trailing_bits", nonCanonical},
		{"leading_space", " " + validB64[:42]},
		{"embedded_newline", validB64[:20] + "\n" + validB64[21:]},
		{"embedded_cr", validB64[:20] + "\r" + validB64[21:]},
		{"invalid_chars", strings.Repeat("!", 43)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DeriveRealityPublicKey(tc.in)
			require.Errorf(t, err, "expected error for %s", tc.name)
			assert.Empty(t, got, "expected empty pub on error")
			if len(tc.in) >= 16 {
				assert.NotContains(t, err.Error(), tc.in, "error message leaked input private key")
			}
		})
	}
}

func TestRealityKeypair_RedactsPrivateKeyInFmtAndSlog(t *testing.T) {
	kp, err := GenerateRealityKeypair()
	require.NoError(t, err, "GenerateRealityKeypair")

	// Verify JSON marshaling still serializes all fields for explicit API/CLI responses.
	rawJSON, err := json.Marshal(kp)
	require.NoError(t, err, "json.Marshal")
	var decoded RealityKeypair
	require.NoError(t, json.Unmarshal(rawJSON, &decoded), "json.Unmarshal")
	assert.Equal(t, kp, decoded, "JSON round-trip mismatch")

	// Verify fmt verbs redact PrivateKey on both value and pointer.
	formats := []string{
		kp.String(),
		fmt.Sprint(kp),
		fmt.Sprintf("%v", kp),
		fmt.Sprintf("%+v", kp),
		fmt.Sprintf("%#v", kp),
		(&kp).String(),
		fmt.Sprint(&kp),
		fmt.Sprintf("%v", &kp),
		fmt.Sprintf("%+v", &kp),
		fmt.Sprintf("%#v", &kp),
	}
	for i, formatted := range formats {
		assert.NotContainsf(t, formatted, kp.PrivateKey, "fmt output #%d leaked PrivateKey", i)
		assert.Containsf(t, formatted, "[REDACTED]", "fmt output #%d missing [REDACTED]", i)
		assert.Containsf(t, formatted, kp.PublicKey, "fmt output #%d missing public key", i)
		assert.Containsf(t, formatted, kp.ShortID, "fmt output #%d missing short ID", i)
	}

	// Verify slog TextHandler and JSONHandler redact PrivateKey on both value and pointer.
	for _, tc := range []struct {
		name    string
		handler func(*bytes.Buffer) slog.Handler
	}{
		{"text", func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) }},
		{"json", func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) }},
	} {
		t.Run("slog_"+tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(tc.handler(&buf))
			logger.Info("generated", "kp_val", kp, "kp_ptr", &kp)
			out := buf.String()
			assert.NotContainsf(t, out, kp.PrivateKey, "slog (%s) leaked PrivateKey", tc.name)
			assert.Containsf(t, out, "[REDACTED]", "slog (%s) missing [REDACTED]", tc.name)
			assert.Containsf(t, out, kp.PublicKey, "slog (%s) missing public key", tc.name)
			assert.Containsf(t, out, kp.ShortID, "slog (%s) missing short ID", tc.name)
		})
	}
}

func TestGenerateRealityKeypair_RFC7748ClampingAndZeroBytes(t *testing.T) {
	for i := 0; i < 64; i++ {
		kp, err := GenerateRealityKeypair()
		require.NoErrorf(t, err, "GenerateRealityKeypair() #%d", i)
		rawPriv, err := base64.RawURLEncoding.Strict().DecodeString(kp.PrivateKey)
		require.NoErrorf(t, err, "decode PrivateKey #%d", i)
		require.Lenf(t, rawPriv, 32, "decoded PrivateKey #%d", i)
		assert.Zerof(t, rawPriv[0]&0x07, "key #%d rawPriv[0]=0x%02x does not clear lowest 3 bits per RFC 7748", i, rawPriv[0])
		assert.Zerof(t, rawPriv[31]&0x80, "key #%d rawPriv[31]=0x%02x does not clear bit 255 per RFC 7748", i, rawPriv[31])
		assert.Equalf(t, byte(0x40), rawPriv[31]&0x40, "key #%d rawPriv[31]=0x%02x does not set bit 254 per RFC 7748", i, rawPriv[31])

		derived, err := DeriveRealityPublicKey(kp.PrivateKey)
		require.NoErrorf(t, err, "DeriveRealityPublicKey #%d", i)
		assert.Equalf(t, kp.PublicKey, derived, "key #%d derived public key", i)
	}

	// Verify zeroBytes wipes slices cleanly and handles nil/empty inputs safely.
	zeroBytes(nil)
	zeroBytes([]byte{})
	secret := []byte{0xde, 0xad, 0xbe, 0xef, 0x42}
	zeroBytes(secret)
	for i, b := range secret {
		assert.Zerof(t, b, "secret[%d] after zeroBytes", i)
	}
}
