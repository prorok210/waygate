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
)

func TestGenerateRealityKeypair_FormatRoundTripAndUniqueness(t *testing.T) {
	seenPriv := make(map[string]struct{}, 16)
	seenPub := make(map[string]struct{}, 16)
	seenSID := make(map[string]struct{}, 16)

	for i := 0; i < 16; i++ {
		kp, err := GenerateRealityKeypair()
		if err != nil {
			t.Fatalf("GenerateRealityKeypair() #%d failed: %v", i, err)
		}

		// Raw URL-safe base64 without padding: 32 bytes -> exactly 43 chars.
		if len(kp.PrivateKey) != 43 {
			t.Fatalf("PrivateKey len = %d, want 43", len(kp.PrivateKey))
		}
		if len(kp.PublicKey) != 43 {
			t.Fatalf("PublicKey len = %d, want 43", len(kp.PublicKey))
		}
		for _, field := range []struct {
			name string
			val  string
		}{
			{"PrivateKey", kp.PrivateKey},
			{"PublicKey", kp.PublicKey},
		} {
			if strings.ContainsAny(field.val, "=+/ \t\r\n") {
				t.Errorf("%s contains non-raw-base64url characters", field.name)
			}
			raw, err := base64.RawURLEncoding.Strict().DecodeString(field.val)
			if err != nil {
				t.Errorf("%s failed strict raw base64url decode: %v", field.name, err)
			}
			if len(raw) != 32 {
				t.Errorf("%s decoded len = %d, want 32", field.name, len(raw))
			}
		}

		// ShortID: 8 random bytes -> 16 lowercase hex characters.
		if len(kp.ShortID) != 16 {
			t.Fatalf("ShortID len = %d, want 16 (%q)", len(kp.ShortID), kp.ShortID)
		}
		if kp.ShortID != strings.ToLower(kp.ShortID) {
			t.Errorf("ShortID must be lowercase hex, got %q", kp.ShortID)
		}
		if sidBytes, err := hex.DecodeString(kp.ShortID); err != nil || len(sidBytes) != 8 {
			t.Errorf("ShortID %q is not valid 8-byte hex: err=%v len=%d", kp.ShortID, err, len(sidBytes))
		}
		if err := validateShortID(kp.ShortID); err != nil {
			t.Errorf("ShortID %q failed validateShortID: %v", kp.ShortID, err)
		}

		// Round-trip public key derivation.
		derived, err := DeriveRealityPublicKey(kp.PrivateKey)
		if err != nil {
			t.Fatalf("DeriveRealityPublicKey failed: %v", err)
		}
		if derived != kp.PublicKey {
			t.Fatalf("derived public key %q != generated public key %q", derived, kp.PublicKey)
		}

		// Uniqueness across generations.
		if _, dup := seenPriv[kp.PrivateKey]; dup {
			t.Fatalf("duplicate private key generated")
		}
		if _, dup := seenPub[kp.PublicKey]; dup {
			t.Fatalf("duplicate public key generated")
		}
		if _, dup := seenSID[kp.ShortID]; dup {
			t.Fatalf("duplicate short_id generated")
		}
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
			if err != nil {
				t.Fatalf("decode privHex: %v", err)
			}
			wantPubBytes, err := hex.DecodeString(tc.pubHex)
			if err != nil {
				t.Fatalf("decode pubHex: %v", err)
			}

			privB64 := base64.RawURLEncoding.EncodeToString(privBytes)
			wantPubB64 := base64.RawURLEncoding.EncodeToString(wantPubBytes)

			gotPubB64, err := DeriveRealityPublicKey(privB64)
			if err != nil {
				t.Fatalf("DeriveRealityPublicKey failed: %v", err)
			}
			if gotPubB64 != wantPubB64 {
				t.Fatalf("DeriveRealityPublicKey = %q, want %q", gotPubB64, wantPubB64)
			}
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
			if err == nil {
				t.Fatalf("expected error for %s, got pub=%q", tc.name, got)
			}
			if got != "" {
				t.Errorf("expected empty pub on error, got %q", got)
			}
			if len(tc.in) >= 16 && strings.Contains(err.Error(), tc.in) {
				t.Errorf("error message leaked input private key: %v", err)
			}
		})
	}
}

func TestRealityKeypair_RedactsPrivateKeyInFmtAndSlog(t *testing.T) {
	kp, err := GenerateRealityKeypair()
	if err != nil {
		t.Fatalf("GenerateRealityKeypair: %v", err)
	}

	// Verify JSON marshaling still serializes all fields for explicit API/CLI responses.
	rawJSON, err := json.Marshal(kp)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var decoded RealityKeypair
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if decoded != kp {
		t.Fatalf("JSON round-trip mismatch: got %+v, want %+v", decoded, kp)
	}

	// Verify fmt verbs redact PrivateKey on both value and pointer.
	formats := []string{
		fmt.Sprintf("%s", kp),
		fmt.Sprintf("%v", kp),
		fmt.Sprintf("%+v", kp),
		fmt.Sprintf("%#v", kp),
		fmt.Sprintf("%s", &kp),
		fmt.Sprintf("%v", &kp),
		fmt.Sprintf("%+v", &kp),
		fmt.Sprintf("%#v", &kp),
	}
	for i, formatted := range formats {
		if strings.Contains(formatted, kp.PrivateKey) {
			t.Errorf("fmt output #%d leaked PrivateKey: %s", i, formatted)
		}
		if !strings.Contains(formatted, "[REDACTED]") {
			t.Errorf("fmt output #%d missing [REDACTED]: %s", i, formatted)
		}
		if !strings.Contains(formatted, kp.PublicKey) || !strings.Contains(formatted, kp.ShortID) {
			t.Errorf("fmt output #%d missing public metadata: %s", i, formatted)
		}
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
			if strings.Contains(out, kp.PrivateKey) {
				t.Fatalf("slog (%s) leaked PrivateKey: %s", tc.name, out)
			}
			if !strings.Contains(out, "[REDACTED]") {
				t.Errorf("slog (%s) missing [REDACTED]: %s", tc.name, out)
			}
			if !strings.Contains(out, kp.PublicKey) || !strings.Contains(out, kp.ShortID) {
				t.Errorf("slog (%s) missing public metadata: %s", tc.name, out)
			}
		})
	}
}

func TestGenerateRealityKeypair_RFC7748ClampingAndZeroBytes(t *testing.T) {
	for i := 0; i < 64; i++ {
		kp, err := GenerateRealityKeypair()
		if err != nil {
			t.Fatalf("GenerateRealityKeypair() #%d failed: %v", i, err)
		}
		rawPriv, err := base64.RawURLEncoding.Strict().DecodeString(kp.PrivateKey)
		if err != nil {
			t.Fatalf("decode PrivateKey #%d: %v", i, err)
		}
		if len(rawPriv) != 32 {
			t.Fatalf("decoded PrivateKey #%d len = %d, want 32", i, len(rawPriv))
		}
		if rawPriv[0]&0x07 != 0 {
			t.Fatalf("key #%d rawPriv[0]=0x%02x does not clear lowest 3 bits per RFC 7748", i, rawPriv[0])
		}
		if rawPriv[31]&0x80 != 0 {
			t.Fatalf("key #%d rawPriv[31]=0x%02x does not clear bit 255 per RFC 7748", i, rawPriv[31])
		}
		if rawPriv[31]&0x40 != 0x40 {
			t.Fatalf("key #%d rawPriv[31]=0x%02x does not set bit 254 per RFC 7748", i, rawPriv[31])
		}

		derived, err := DeriveRealityPublicKey(kp.PrivateKey)
		if err != nil {
			t.Fatalf("DeriveRealityPublicKey #%d failed: %v", i, err)
		}
		if derived != kp.PublicKey {
			t.Fatalf("key #%d derived public key %q != generated %q", i, derived, kp.PublicKey)
		}
	}

	// Verify zeroBytes wipes slices cleanly and handles nil/empty inputs safely.
	zeroBytes(nil)
	zeroBytes([]byte{})
	secret := []byte{0xde, 0xad, 0xbe, 0xef, 0x42}
	zeroBytes(secret)
	for i, b := range secret {
		if b != 0 {
			t.Fatalf("secret[%d] = 0x%02x after zeroBytes, want 0", i, b)
		}
	}
}
