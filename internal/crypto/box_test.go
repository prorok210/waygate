package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func randomKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, KeySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return k
}

func TestBoxEncryptDecryptRoundTrip(t *testing.T) {
	key := randomKey(t)
	box, err := NewBox(key)
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}

	// Mutating caller slice after NewBox must not affect Box.
	SecureZero(key)

	cases := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: []byte{}},
		{name: "short", data: []byte("hello waygate")},
		{name: "binary", data: []byte{0x00, 0xff, 0x01, 0xfe, 0x7f, 0x80}},
		{name: "large", data: bytes.Repeat([]byte("example.com:443;"), 2048)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ct1, err := box.Encrypt(tc.data)
			if err != nil {
				t.Fatalf("Encrypt: %v", err)
			}
			ct2, err := box.Encrypt(tc.data)
			if err != nil {
				t.Fatalf("Encrypt second: %v", err)
			}
			if bytes.Equal(ct1, ct2) {
				t.Fatalf("expected unique random nonces across encryptions")
			}

			got, err := box.Decrypt(ct1)
			if err != nil {
				t.Fatalf("Decrypt: %v", err)
			}
			if !bytes.Equal(got, tc.data) {
				t.Fatalf("round-trip mismatch: got %q, want %q", got, tc.data)
			}
		})
	}
}

func TestBoxEncryptDecryptString(t *testing.T) {
	box, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}

	for _, plain := range []string{"", "secret-config-value", "unicode-ключ-🔑"} {
		enc, err := box.EncryptString(plain)
		if err != nil {
			t.Fatalf("EncryptString(%q): %v", plain, err)
		}
		if !strings.HasPrefix(enc, VersionPrefix) {
			t.Fatalf("expected %q prefix, got %q", VersionPrefix, enc)
		}
		if _, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, VersionPrefix)); err != nil {
			t.Fatalf("encoded payload is not valid standard base64: %v", err)
		}

		dec, err := box.DecryptString(enc)
		if err != nil {
			t.Fatalf("DecryptString: %v", err)
		}
		if dec != plain {
			t.Fatalf("got %q, want %q", dec, plain)
		}
	}
}

func TestBoxTamperWrongKeyAndInvalidInputs(t *testing.T) {
	box1, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox 1: %v", err)
	}
	box2, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox 2: %v", err)
	}

	if _, err := NewBox(make([]byte, 16)); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for 16-byte key, got %v", err)
	}
	if _, err := NewBox(make([]byte, 33)); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for 33-byte key, got %v", err)
	}

	ct, err := box1.Encrypt([]byte("sensitive-payload"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	// Wrong key must fail.
	if _, err := box2.Decrypt(ct); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("wrong key: expected ErrInvalidCiphertext, got %v", err)
	}

	// Flipping any byte (nonce, ciphertext, or tag) must fail authentication.
	for i := range ct {
		tampered := append([]byte(nil), ct...)
		tampered[i] ^= 0x01
		if _, err := box1.Decrypt(tampered); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("tampered byte %d: expected ErrInvalidCiphertext, got %v", i, err)
		}
	}

	// Truncated ciphertext must fail.
	if _, err := box1.Decrypt(ct[:10]); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("truncated: expected ErrInvalidCiphertext, got %v", err)
	}

	// Invalid string formats must fail.
	badStrings := []string{
		"",
		"v2:AAAA",
		"v1:!!!not-base64!!!",
		"v1:" + base64.StdEncoding.EncodeToString([]byte("short")),
	}
	for _, s := range badStrings {
		if _, err := box1.DecryptString(s); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("DecryptString(%q): expected ErrInvalidCiphertext, got %v", s, err)
		}
	}

	// Nil Box fails closed.
	var nilBox *Box
	if _, err := nilBox.Encrypt([]byte("x")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil Encrypt: expected ErrInvalidKey, got %v", err)
	}
	if _, err := nilBox.Decrypt(ct); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil Decrypt: expected ErrInvalidKey, got %v", err)
	}
}

func TestBoxConcurrentUse(t *testing.T) {
	box, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for range 50 {
				enc, err := box.EncryptString("concurrent-payload")
				if err != nil {
					t.Errorf("goroutine %d EncryptString: %v", id, err)
					return
				}
				dec, err := box.DecryptString(enc)
				if err != nil || dec != "concurrent-payload" {
					t.Errorf("goroutine %d DecryptString: %q, %v", id, dec, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestLoadOrCreateKeyAndPermissions(t *testing.T) {
	base := t.TempDir()
	keyDir := filepath.Join(base, "secrets", "nested")
	keyPath := filepath.Join(keyDir, "master.key")

	key1, err := LoadOrCreateKey(keyPath)
	if err != nil {
		t.Fatalf("LoadOrCreateKey create: %v", err)
	}
	if len(key1) != KeySize {
		t.Fatalf("expected %d-byte key, got %d", KeySize, len(key1))
	}

	// Check directory mode 0700 and file mode 0600.
	dirInfo, err := os.Stat(keyDir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %04o, want 0700", dirInfo.Mode().Perm())
	}
	fileInfo, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat key: %v", err)
	}
	if fileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %04o, want 0600", fileInfo.Mode().Perm())
	}

	// Calling LoadOrCreateKey again must return the exact same key.
	key2, err := LoadOrCreateKey(keyPath)
	if err != nil {
		t.Fatalf("LoadOrCreateKey reload: %v", err)
	}
	if !bytes.Equal(key1, key2) {
		t.Fatalf("LoadOrCreateKey returned a different key on reload")
	}

	// LoadKey also returns the exact same key, and 0400 is accepted.
	if err := os.Chmod(keyPath, 0o400); err != nil {
		t.Fatalf("chmod 0400: %v", err)
	}
	key3, err := LoadKey(keyPath)
	if err != nil {
		t.Fatalf("LoadKey 0400: %v", err)
	}
	if !bytes.Equal(key1, key3) {
		t.Fatalf("LoadKey mismatch")
	}

	// Overly permissive modes (> 0600) must be rejected.
	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		if err := os.Chmod(keyPath, badMode); err != nil {
			t.Fatalf("chmod %04o: %v", badMode, err)
		}
		if _, err := LoadKey(keyPath); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("LoadKey mode %04o: expected ErrInsecurePermissions, got %v", badMode, err)
		}
		if _, err := LoadOrCreateKey(keyPath); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("LoadOrCreateKey mode %04o: expected ErrInsecurePermissions, got %v", badMode, err)
		}
	}
	_ = os.Chmod(keyPath, 0o600)

	// Invalid key length must fail.
	badLenPath := filepath.Join(base, "badlen.key")
	if err := os.WriteFile(badLenPath, make([]byte, 16), 0o600); err != nil {
		t.Fatalf("write badlen: %v", err)
	}
	if _, err := LoadKey(badLenPath); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("bad key length: expected ErrInvalidKey, got %v", err)
	}

	// Pre-existing leaf secret directory with mode looser than 0700 must be rejected.
	for _, badDirMode := range []os.FileMode{0o750, 0o755} {
		looseDir := filepath.Join(base, "loose-"+badDirMode.String())
		if err := os.Mkdir(looseDir, 0o700); err != nil {
			t.Fatalf("mkdir loose: %v", err)
		}
		if err := os.Chmod(looseDir, badDirMode); err != nil {
			t.Fatalf("chmod loose %04o: %v", badDirMode, err)
		}
		if _, err := LoadOrCreateKey(filepath.Join(looseDir, "master.key")); !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("LoadOrCreateKey(dir mode %04o) err = %v, want ErrInsecurePermissions", badDirMode, err)
		}
	}

	// Existing 0600 key inside a directory later broadened to 0755 must also be rejected by LoadOrCreateKey.
	if err := os.Chmod(keyDir, 0o755); err != nil {
		t.Fatalf("chmod keyDir 0755: %v", err)
	}
	if _, err := LoadOrCreateKey(keyPath); !errors.Is(err, ErrInsecurePermissions) {
		t.Fatalf("LoadOrCreateKey(broadened dir 0755) err = %v, want ErrInsecurePermissions", err)
	}
	_ = os.Chmod(keyDir, 0o700)
}

func TestKeyFileSymlinkRejection(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	realKey := filepath.Join(realDir, "master.key")
	if _, err := LoadOrCreateKey(realKey); err != nil {
		t.Fatalf("create real key: %v", err)
	}

	// 1. Target file is a symlink to an existing valid key.
	linkKey := filepath.Join(base, "link.key")
	if err := os.Symlink(realKey, linkKey); err != nil {
		t.Fatalf("symlink file: %v", err)
	}
	if _, err := LoadKey(linkKey); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadKey symlink target: expected ErrSymlink, got %v", err)
	}
	if _, err := LoadOrCreateKey(linkKey); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadOrCreateKey symlink target: expected ErrSymlink, got %v", err)
	}

	// 2. Target file is a dangling symlink.
	danglingLink := filepath.Join(base, "dangling.key")
	if err := os.Symlink(filepath.Join(base, "nonexistent.key"), danglingLink); err != nil {
		t.Fatalf("symlink dangling: %v", err)
	}
	if _, err := LoadOrCreateKey(danglingLink); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadOrCreateKey dangling symlink: expected ErrSymlink, got %v", err)
	}
	if _, err := os.Lstat(filepath.Join(base, "nonexistent.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dangling symlink target should not have been created")
	}

	// 3. Parent directory is a symlink.
	linkDir := filepath.Join(base, "linkdir")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if _, err := LoadKey(filepath.Join(linkDir, "master.key")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadKey symlink parent: expected ErrSymlink, got %v", err)
	}
	if _, err := LoadOrCreateKey(filepath.Join(linkDir, "new.key")); !errors.Is(err, ErrSymlink) {
		t.Fatalf("LoadOrCreateKey symlink parent: expected ErrSymlink, got %v", err)
	}
}

func TestLoadOrCreateKeyConcurrent(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "concurrent", "master.key")
	const workers = 12
	results := make([][]byte, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			results[idx], errs[idx] = LoadOrCreateKey(keyPath)
		}(i)
	}
	close(start)
	wg.Wait()

	for i := range workers {
		if errs[i] != nil {
			t.Fatalf("worker %d failed: %v", i, errs[i])
		}
		if len(results[i]) != KeySize {
			t.Fatalf("worker %d got key len %d", i, len(results[i]))
		}
		if !bytes.Equal(results[0], results[i]) {
			t.Fatalf("worker %d observed different key than worker 0", i)
		}
	}
}

func TestSecureZeroAndRandomToken(t *testing.T) {
	buf := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	SecureZero(buf)
	for i, b := range buf {
		if b != 0 {
			t.Fatalf("SecureZero left non-zero byte at %d: %d", i, b)
		}
	}

	// 16 bytes -> 22 base64url chars without padding (128-bit sub_token).
	tok1, err := RandomToken(16)
	if err != nil {
		t.Fatalf("RandomToken(16): %v", err)
	}
	tok2, err := RandomToken(16)
	if err != nil {
		t.Fatalf("RandomToken(16) second: %v", err)
	}
	if tok1 == tok2 {
		t.Fatalf("RandomToken returned identical values")
	}
	if strings.Contains(tok1, "=") || strings.ContainsAny(tok1, "+/") {
		t.Fatalf("RandomToken must be URL-safe base64 without padding, got %q", tok1)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(tok1)
	if err != nil || len(decoded) != 16 {
		t.Fatalf("RandomToken decoded len=%d err=%v", len(decoded), err)
	}

	// 32 bytes -> 43 base64url chars (session token).
	sess, err := RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken(32): %v", err)
	}
	if decodedSess, err := base64.RawURLEncoding.DecodeString(sess); err != nil || len(decodedSess) != 32 {
		t.Fatalf("RandomToken(32) decoded len=%d err=%v", len(decodedSess), err)
	}

	if _, err := RandomToken(0); err == nil {
		t.Fatalf("RandomToken(0) should fail")
	}
	if _, err := RandomToken(-5); err == nil {
		t.Fatalf("RandomToken(-5) should fail")
	}
}

func TestBoxAADEncryptDecryptAndDomainSeparation(t *testing.T) {
	box1, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox 1: %v", err)
	}
	box2, err := NewBox(randomKey(t))
	if err != nil {
		t.Fatalf("NewBox 2: %v", err)
	}

	// Raw byte AAD round-trip across empty, short, binary, and large inputs.
	byteCases := []struct {
		name string
		data []byte
		aad  []byte
	}{
		{name: "empty_data_with_aad", data: []byte{}, aad: []byte("table:col:1")},
		{name: "short_with_aad", data: []byte("secret-payload"), aad: []byte("admins.totp_secret:42")},
		{name: "binary_with_aad", data: []byte{0x00, 0x01, 0xfe, 0xff}, aad: []byte{0xde, 0xad, 0xbe, 0xef}},
		{name: "large_with_aad", data: bytes.Repeat([]byte("example.com;"), 1024), aad: []byte("upstreams.config:7")},
		{name: "empty_aad", data: []byte("no-aad"), aad: nil},
	}
	for _, tc := range byteCases {
		t.Run(tc.name, func(t *testing.T) {
			ct, err := box1.EncryptWithAAD(tc.data, tc.aad)
			if err != nil {
				t.Fatalf("EncryptWithAAD: %v", err)
			}
			got, err := box1.DecryptWithAAD(ct, tc.aad)
			if err != nil {
				t.Fatalf("DecryptWithAAD: %v", err)
			}
			if !bytes.Equal(got, tc.data) {
				t.Fatalf("round-trip mismatch: got %q, want %q", got, tc.data)
			}
			if _, err := box1.DecryptWithAAD(ct, append(append([]byte(nil), tc.aad...), 'x')); !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("wrong AAD expected ErrInvalidCiphertext, got %v", err)
			}
			if _, err := box2.DecryptWithAAD(ct, tc.aad); !errors.Is(err, ErrInvalidCiphertext) {
				t.Fatalf("wrong key expected ErrInvalidCiphertext, got %v", err)
			}
		})
	}

	// Legacy Encrypt (nil AAD) must fail DecryptWithAAD when non-empty AAD is required.
	legacyCT, err := box1.Encrypt([]byte("legacy-secret"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := box1.DecryptWithAAD(legacyCT, []byte("domain")); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("legacy ciphertext with non-empty AAD: expected ErrInvalidCiphertext, got %v", err)
	}

	// String AAD helpers authenticate "v1:" + aad and isolate from legacy EncryptString/DecryptString.
	for _, tc := range []struct {
		plain string
		aad   string
	}{
		{"", "empty-plain"},
		{"totp-secret-value", "admins.totp_secret:1"},
		{"unicode-секрет", ""},
	} {
		enc, err := box1.EncryptStringWithAAD(tc.plain, tc.aad)
		if err != nil {
			t.Fatalf("EncryptStringWithAAD(%q, %q): %v", tc.plain, tc.aad, err)
		}
		if !strings.HasPrefix(enc, VersionPrefix) {
			t.Fatalf("expected %q prefix, got %q", VersionPrefix, enc)
		}
		dec, err := box1.DecryptStringWithAAD(enc, tc.aad)
		if err != nil {
			t.Fatalf("DecryptStringWithAAD: %v", err)
		}
		if dec != tc.plain {
			t.Fatalf("got %q, want %q", dec, tc.plain)
		}
		// Wrong AAD fails closed.
		if _, err := box1.DecryptStringWithAAD(enc, tc.aad+"-other"); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("wrong string AAD expected ErrInvalidCiphertext, got %v", err)
		}
		// Legacy DecryptString (no AAD) MUST reject EncryptStringWithAAD even when aad == ""
		// because EncryptStringWithAAD authenticates VersionPrefix ("v1:").
		if _, err := box1.DecryptString(enc); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("DecryptString on AAD ciphertext expected ErrInvalidCiphertext, got %v", err)
		}
		// Tampered version prefix fails closed.
		if _, err := box1.DecryptStringWithAAD("v2:"+strings.TrimPrefix(enc, VersionPrefix), tc.aad); !errors.Is(err, ErrInvalidCiphertext) {
			t.Fatalf("tampered prefix expected ErrInvalidCiphertext, got %v", err)
		}
	}

	// Legacy EncryptString ciphertext must fail DecryptStringWithAAD even with empty AAD.
	legacyEnc, err := box1.EncryptString("legacy-string")
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if _, err := box1.DecryptStringWithAAD(legacyEnc, ""); !errors.Is(err, ErrInvalidCiphertext) {
		t.Fatalf("DecryptStringWithAAD on legacy string expected ErrInvalidCiphertext, got %v", err)
	}

	// Nil Box fails closed on AAD methods.
	var nilBox *Box
	if _, err := nilBox.EncryptWithAAD([]byte("x"), []byte("a")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil EncryptWithAAD: expected ErrInvalidKey, got %v", err)
	}
	if _, err := nilBox.DecryptWithAAD(legacyCT, []byte("a")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil DecryptWithAAD: expected ErrInvalidKey, got %v", err)
	}
	if _, err := nilBox.EncryptStringWithAAD("x", "a"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil EncryptStringWithAAD: expected ErrInvalidKey, got %v", err)
	}
	if _, err := nilBox.DecryptStringWithAAD(legacyEnc, "a"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil DecryptStringWithAAD: expected ErrInvalidKey, got %v", err)
	}

	// Concurrent -race safety for AAD string helpers.
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			aad := "domain:worker"
			for range 30 {
				enc, err := box1.EncryptStringWithAAD("concurrent-aad-secret", aad)
				if err != nil {
					t.Errorf("worker %d EncryptStringWithAAD: %v", id, err)
					return
				}
				dec, err := box1.DecryptStringWithAAD(enc, aad)
				if err != nil || dec != "concurrent-aad-secret" {
					t.Errorf("worker %d DecryptStringWithAAD: %q, %v", id, dec, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}
