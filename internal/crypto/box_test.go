package crypto

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func randomKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, KeySize)
	_, err := rand.Read(k)
	require.NoError(t, err, "rand.Read")
	return k
}

func TestBoxEncryptDecryptRoundTrip(t *testing.T) {
	key := randomKey(t)
	box, err := NewBox(key)
	require.NoError(t, err, "NewBox")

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
			require.NoError(t, err, "Encrypt")
			ct2, err := box.Encrypt(tc.data)
			require.NoError(t, err, "Encrypt second")
			assert.NotEqual(t, ct1, ct2, "expected unique random nonces across encryptions")

			got, err := box.Decrypt(ct1)
			require.NoError(t, err, "Decrypt")
			assert.Equal(t, tc.data, got)
		})
	}
}

func TestBoxEncryptDecryptString(t *testing.T) {
	box, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox")

	for _, plain := range []string{"", "secret-config-value", "unicode-ключ-🔑"} {
		enc, err := box.EncryptString(plain)
		require.NoErrorf(t, err, "EncryptString(%q)", plain)
		assert.Truef(t, strings.HasPrefix(enc, VersionPrefix), "expected %q prefix, got %q", VersionPrefix, enc)
		_, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, VersionPrefix))
		require.NoError(t, err, "encoded payload is not valid standard base64")

		dec, err := box.DecryptString(enc)
		require.NoError(t, err, "DecryptString")
		assert.Equal(t, plain, dec)
	}
}

func TestBoxTamperWrongKeyAndInvalidInputs(t *testing.T) {
	box1, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox 1")
	box2, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox 2")

	_, err = NewBox(make([]byte, 16))
	require.ErrorIs(t, err, ErrInvalidKey, "16-byte key")
	_, err = NewBox(make([]byte, 33))
	require.ErrorIs(t, err, ErrInvalidKey, "33-byte key")

	ct, err := box1.Encrypt([]byte("sensitive-payload"))
	require.NoError(t, err, "Encrypt")

	// Wrong key must fail.
	_, err = box2.Decrypt(ct)
	require.ErrorIs(t, err, ErrInvalidCiphertext, "wrong key")

	// Flipping any byte (nonce, ciphertext, or tag) must fail authentication.
	for i := range ct {
		tampered := append([]byte(nil), ct...)
		tampered[i] ^= 0x01
		_, err = box1.Decrypt(tampered)
		require.ErrorIsf(t, err, ErrInvalidCiphertext, "tampered byte %d", i)
	}

	// Truncated ciphertext must fail.
	_, err = box1.Decrypt(ct[:10])
	require.ErrorIs(t, err, ErrInvalidCiphertext, "truncated")

	// Invalid string formats must fail.
	badStrings := []string{
		"",
		"v2:AAAA",
		"v1:!!!not-base64!!!",
		"v1:" + base64.StdEncoding.EncodeToString([]byte("short")),
	}
	for _, s := range badStrings {
		_, err = box1.DecryptString(s)
		require.ErrorIsf(t, err, ErrInvalidCiphertext, "DecryptString(%q)", s)
	}

	// Nil Box fails closed.
	var nilBox *Box
	_, err = nilBox.Encrypt([]byte("x"))
	require.ErrorIs(t, err, ErrInvalidKey, "nil Encrypt")
	_, err = nilBox.Decrypt(ct)
	require.ErrorIs(t, err, ErrInvalidKey, "nil Decrypt")
}

func TestBoxConcurrentUse(t *testing.T) {
	box, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox")

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for range 50 {
				enc, err := box.EncryptString("concurrent-payload")
				if !assert.NoErrorf(t, err, "goroutine %d EncryptString", id) {
					return
				}
				dec, err := box.DecryptString(enc)
				if !assert.NoErrorf(t, err, "goroutine %d DecryptString", id) {
					return
				}
				if !assert.Equalf(t, "concurrent-payload", dec, "goroutine %d DecryptString", id) {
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
	require.NoError(t, err, "LoadOrCreateKey create")
	require.Len(t, key1, KeySize)

	// Check directory mode 0700 and file mode 0600.
	dirInfo, err := os.Stat(keyDir)
	require.NoError(t, err, "stat dir")
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())
	fileInfo, err := os.Stat(keyPath)
	require.NoError(t, err, "stat key")
	assert.Equal(t, os.FileMode(0o600), fileInfo.Mode().Perm())

	// Calling LoadOrCreateKey again must return the exact same key.
	key2, err := LoadOrCreateKey(keyPath)
	require.NoError(t, err, "LoadOrCreateKey reload")
	assert.Equal(t, key1, key2, "LoadOrCreateKey returned a different key on reload")

	// LoadKey also returns the exact same key, and 0400 is accepted.
	require.NoError(t, os.Chmod(keyPath, 0o400), "chmod 0400")
	key3, err := LoadKey(keyPath)
	require.NoError(t, err, "LoadKey 0400")
	assert.Equal(t, key1, key3, "LoadKey mismatch")

	// Overly permissive modes (> 0600) must be rejected.
	for _, badMode := range []os.FileMode{0o640, 0o644, 0o660, 0o700} {
		require.NoErrorf(t, os.Chmod(keyPath, badMode), "chmod %04o", badMode)
		_, err = LoadKey(keyPath)
		require.ErrorIsf(t, err, ErrInsecurePermissions, "LoadKey mode %04o", badMode)
		_, err = LoadOrCreateKey(keyPath)
		require.ErrorIsf(t, err, ErrInsecurePermissions, "LoadOrCreateKey mode %04o", badMode)
	}
	_ = os.Chmod(keyPath, 0o600)

	// Invalid key length must fail.
	badLenPath := filepath.Join(base, "badlen.key")
	require.NoError(t, os.WriteFile(badLenPath, make([]byte, 16), 0o600), "write badlen")
	_, err = LoadKey(badLenPath)
	require.ErrorIs(t, err, ErrInvalidKey, "bad key length")

	// Pre-existing leaf secret directory with mode looser than 0700 must be rejected.
	for _, badDirMode := range []os.FileMode{0o750, 0o755} {
		looseDir := filepath.Join(base, "loose-"+badDirMode.String())
		require.NoError(t, os.Mkdir(looseDir, 0o700), "mkdir loose")
		require.NoErrorf(t, os.Chmod(looseDir, badDirMode), "chmod loose %04o", badDirMode)
		_, err = LoadOrCreateKey(filepath.Join(looseDir, "master.key"))
		require.ErrorIsf(t, err, ErrInsecurePermissions, "LoadOrCreateKey(dir mode %04o)", badDirMode)
	}

	// Existing 0600 key inside a directory later broadened to 0755 must also be rejected by LoadOrCreateKey.
	require.NoError(t, os.Chmod(keyDir, 0o755), "chmod keyDir 0755")
	_, err = LoadOrCreateKey(keyPath)
	require.ErrorIs(t, err, ErrInsecurePermissions, "LoadOrCreateKey(broadened dir 0755)")
	_ = os.Chmod(keyDir, 0o700)
}

func TestKeyFileSymlinkRejection(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	require.NoError(t, os.Mkdir(realDir, 0o700), "mkdir")
	realKey := filepath.Join(realDir, "master.key")
	_, err := LoadOrCreateKey(realKey)
	require.NoError(t, err, "create real key")

	// 1. Target file is a symlink to an existing valid key.
	linkKey := filepath.Join(base, "link.key")
	require.NoError(t, os.Symlink(realKey, linkKey), "symlink file")
	_, err = LoadKey(linkKey)
	require.ErrorIs(t, err, ErrSymlink, "LoadKey symlink target")
	_, err = LoadOrCreateKey(linkKey)
	require.ErrorIs(t, err, ErrSymlink, "LoadOrCreateKey symlink target")

	// 2. Target file is a dangling symlink.
	danglingLink := filepath.Join(base, "dangling.key")
	require.NoError(t, os.Symlink(filepath.Join(base, "nonexistent.key"), danglingLink), "symlink dangling")
	_, err = LoadOrCreateKey(danglingLink)
	require.ErrorIs(t, err, ErrSymlink, "LoadOrCreateKey dangling symlink")
	_, err = os.Lstat(filepath.Join(base, "nonexistent.key"))
	require.ErrorIs(t, err, os.ErrNotExist, "dangling symlink target should not have been created")

	// 3. Parent directory is a symlink.
	linkDir := filepath.Join(base, "linkdir")
	require.NoError(t, os.Symlink(realDir, linkDir), "symlink dir")
	_, err = LoadKey(filepath.Join(linkDir, "master.key"))
	require.ErrorIs(t, err, ErrSymlink, "LoadKey symlink parent")
	_, err = LoadOrCreateKey(filepath.Join(linkDir, "new.key"))
	require.ErrorIs(t, err, ErrSymlink, "LoadOrCreateKey symlink parent")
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
		require.NoErrorf(t, errs[i], "worker %d failed", i)
		require.Lenf(t, results[i], KeySize, "worker %d key len", i)
		assert.Equalf(t, results[0], results[i], "worker %d observed different key than worker 0", i)
	}
}

func TestSecureZeroAndRandomToken(t *testing.T) {
	buf := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	SecureZero(buf)
	for i, b := range buf {
		assert.Zerof(t, b, "SecureZero left non-zero byte at %d", i)
	}

	// 16 bytes -> 22 base64url chars without padding (128-bit sub_token).
	tok1, err := RandomToken(16)
	require.NoError(t, err, "RandomToken(16)")
	tok2, err := RandomToken(16)
	require.NoError(t, err, "RandomToken(16) second")
	assert.NotEqual(t, tok1, tok2, "RandomToken returned identical values")
	assert.NotContains(t, tok1, "=", "RandomToken must be URL-safe base64 without padding")
	assert.Falsef(t, strings.ContainsAny(tok1, "+/"), "RandomToken must be URL-safe base64 without padding, got %q", tok1)
	decoded, err := base64.RawURLEncoding.DecodeString(tok1)
	require.NoError(t, err)
	assert.Len(t, decoded, 16)

	// 32 bytes -> 43 base64url chars (session token).
	sess, err := RandomToken(32)
	require.NoError(t, err, "RandomToken(32)")
	decodedSess, err := base64.RawURLEncoding.DecodeString(sess)
	require.NoError(t, err)
	assert.Len(t, decodedSess, 32)

	_, err = RandomToken(0)
	require.Error(t, err, "RandomToken(0) should fail")
	_, err = RandomToken(-5)
	require.Error(t, err, "RandomToken(-5) should fail")
}

func TestBoxAADEncryptDecryptAndDomainSeparation(t *testing.T) {
	box1, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox 1")
	box2, err := NewBox(randomKey(t))
	require.NoError(t, err, "NewBox 2")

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
			require.NoError(t, err, "EncryptWithAAD")
			got, err := box1.DecryptWithAAD(ct, tc.aad)
			require.NoError(t, err, "DecryptWithAAD")
			assert.Equal(t, tc.data, got)
			_, err = box1.DecryptWithAAD(ct, append(append([]byte(nil), tc.aad...), 'x'))
			require.ErrorIs(t, err, ErrInvalidCiphertext, "wrong AAD")
			_, err = box2.DecryptWithAAD(ct, tc.aad)
			require.ErrorIs(t, err, ErrInvalidCiphertext, "wrong key")
		})
	}

	// Legacy Encrypt (nil AAD) must fail DecryptWithAAD when non-empty AAD is required.
	legacyCT, err := box1.Encrypt([]byte("legacy-secret"))
	require.NoError(t, err, "Encrypt")
	_, err = box1.DecryptWithAAD(legacyCT, []byte("domain"))
	require.ErrorIs(t, err, ErrInvalidCiphertext, "legacy ciphertext with non-empty AAD")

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
		require.NoErrorf(t, err, "EncryptStringWithAAD(%q, %q)", tc.plain, tc.aad)
		assert.Truef(t, strings.HasPrefix(enc, VersionPrefix), "expected %q prefix, got %q", VersionPrefix, enc)
		dec, err := box1.DecryptStringWithAAD(enc, tc.aad)
		require.NoError(t, err, "DecryptStringWithAAD")
		assert.Equal(t, tc.plain, dec)
		// Wrong AAD fails closed.
		_, err = box1.DecryptStringWithAAD(enc, tc.aad+"-other")
		require.ErrorIs(t, err, ErrInvalidCiphertext, "wrong string AAD")
		// Legacy DecryptString (no AAD) MUST reject EncryptStringWithAAD even when aad == ""
		// because EncryptStringWithAAD authenticates VersionPrefix ("v1:").
		_, err = box1.DecryptString(enc)
		require.ErrorIs(t, err, ErrInvalidCiphertext, "DecryptString on AAD ciphertext")
		// Tampered version prefix fails closed.
		_, err = box1.DecryptStringWithAAD("v2:"+strings.TrimPrefix(enc, VersionPrefix), tc.aad)
		require.ErrorIs(t, err, ErrInvalidCiphertext, "tampered prefix")
	}

	// Legacy EncryptString ciphertext must fail DecryptStringWithAAD even with empty AAD.
	legacyEnc, err := box1.EncryptString("legacy-string")
	require.NoError(t, err, "EncryptString")
	_, err = box1.DecryptStringWithAAD(legacyEnc, "")
	require.ErrorIs(t, err, ErrInvalidCiphertext, "DecryptStringWithAAD on legacy string")

	// Nil Box fails closed on AAD methods.
	var nilBox *Box
	_, err = nilBox.EncryptWithAAD([]byte("x"), []byte("a"))
	require.ErrorIs(t, err, ErrInvalidKey, "nil EncryptWithAAD")
	_, err = nilBox.DecryptWithAAD(legacyCT, []byte("a"))
	require.ErrorIs(t, err, ErrInvalidKey, "nil DecryptWithAAD")
	_, err = nilBox.EncryptStringWithAAD("x", "a")
	require.ErrorIs(t, err, ErrInvalidKey, "nil EncryptStringWithAAD")
	_, err = nilBox.DecryptStringWithAAD(legacyEnc, "a")
	require.ErrorIs(t, err, ErrInvalidKey, "nil DecryptStringWithAAD")

	// Concurrent -race safety for AAD string helpers.
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			aad := "domain:worker"
			for range 30 {
				enc, err := box1.EncryptStringWithAAD("concurrent-aad-secret", aad)
				if !assert.NoErrorf(t, err, "worker %d EncryptStringWithAAD", id) {
					return
				}
				dec, err := box1.DecryptStringWithAAD(enc, aad)
				if !assert.NoErrorf(t, err, "worker %d DecryptStringWithAAD", id) {
					return
				}
				if !assert.Equalf(t, "concurrent-aad-secret", dec, "worker %d DecryptStringWithAAD", id) {
					return
				}
			}
		}(i)
	}
	wg.Wait()
}
