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

func TestBoxV2EnvelopeMandatoryAADAndKeyringRotation(t *testing.T) {
	k1 := randomKey(t)
	k2 := randomKey(t)
	box1, err := NewBox(k1)
	require.NoError(t, err)
	box2, err := NewBox(k2)
	require.NoError(t, err)
	require.NotEqual(t, box1.KeyID(), box2.KeyID())
	require.Len(t, box1.KeyID(), KeyIDHexLen)

	// Empty AAD must fail closed.
	_, err = box1.EncryptStringV2("secret", "")
	require.ErrorIs(t, err, ErrEmptyAAD)
	_, err = box1.EncryptStringV2("secret", "   ")
	require.ErrorIs(t, err, ErrEmptyAAD)
	_, err = box1.EncryptBytesV2([]byte("secret"), "")
	require.ErrorIs(t, err, ErrEmptyAAD)
	assert.Empty(t, FormatRowAAD("admins", "totp_secret_enc", 0))
	assert.Equal(t, "admins:totp_secret_enc:42", FormatRowAAD("admins", "totp_secret_enc", 42))

	// Encrypt v2 string with row-bound AAD.
	aad1 := FormatRowAAD("admins", "totp_secret_enc", 1)
	aad2 := FormatRowAAD("admins", "totp_secret_enc", 2)
	encV2, err := box1.EncryptStringV2("JBSWY3DPEHPK3PXP", aad1)
	require.NoError(t, err)
	kid, ok := ParseV2KeyID(encV2)
	require.True(t, ok)
	assert.Equal(t, box1.KeyID(), kid)

	// Decrypt with matching AAD succeeds; transplanted AAD (row 2) fails!
	plain, err := box1.DecryptStringV2(encV2, aad1)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", plain)
	_, err = box1.DecryptStringV2(encV2, aad2)
	require.ErrorIs(t, err, ErrInvalidCiphertext)

	// Single-key box2 rejects unknown kid from box1.
	_, err = box2.DecryptStringV2(encV2, aad1)
	require.ErrorIs(t, err, ErrInvalidCiphertext)
	require.ErrorIs(t, err, ErrUnknownKeyID)

	// Transparently reads legacy v1 strings during upgrade.
	legacyV1, err := box1.EncryptString("legacy-secret-value")
	require.NoError(t, err)
	gotLegacy, err := box1.DecryptStringV2(legacyV1, aad1)
	require.NoError(t, err)
	assert.Equal(t, "legacy-secret-value", gotLegacy)

	// Dual-key keyring (primary=k2, previous=k1) reads both v1(k1) and v2(k1), and writes v2(k2).
	keyring, err := NewBoxWithKeyring(k2, k1)
	require.NoError(t, err)
	assert.Equal(t, box2.KeyID(), keyring.KeyID())

	gotFromK1V2, err := keyring.DecryptStringV2(encV2, aad1)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", gotFromK1V2)

	gotFromK1V1, err := keyring.DecryptStringV2(legacyV1, aad1)
	require.NoError(t, err)
	assert.Equal(t, "legacy-secret-value", gotFromK1V1)

	reencV2, err := keyring.EncryptStringV2(gotFromK1V2, aad1)
	require.NoError(t, err)
	newKID, ok := ParseV2KeyID(reencV2)
	require.True(t, ok)
	assert.Equal(t, box2.KeyID(), newKID)
	gotFromK2Only, err := box2.DecryptStringV2(reencV2, aad1)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", gotFromK2Only)

	// Binary WGV2:<kid>: envelope + legacy fallback + transplantation rejection.
	rawLegacy, err := box1.EncryptWithAAD([]byte("pem-key-bytes"), []byte("node_tls_certs.key_pem"))
	require.NoError(t, err)
	rowAAD := FormatRowAAD("node_tls_certs", "key_pem_enc", 7)
	gotLegacyBytes, err := keyring.DecryptBytesV2(rawLegacy, rowAAD, "node_tls_certs.key_pem")
	require.NoError(t, err)
	assert.Equal(t, []byte("pem-key-bytes"), gotLegacyBytes)

	encBytesV2, err := keyring.EncryptBytesV2([]byte("pem-key-bytes"), rowAAD)
	require.NoError(t, err)
	bkid, bok := ParseBytesV2KeyID(encBytesV2)
	require.True(t, bok)
	assert.Equal(t, box2.KeyID(), bkid)

	gotV2Bytes, err := box2.DecryptBytesV2(encBytesV2, rowAAD, "node_tls_certs.key_pem")
	require.NoError(t, err)
	assert.Equal(t, []byte("pem-key-bytes"), gotV2Bytes)

	_, err = box2.DecryptBytesV2(encBytesV2, FormatRowAAD("node_tls_certs", "key_pem_enc", 8), "node_tls_certs.key_pem")
	require.ErrorIs(t, err, ErrInvalidCiphertext)
}

func TestSaveKeyAtomicPermissionsAndSymlinkRefusal(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "secrets", "master.key")
	k1 := randomKey(t)
	k2 := randomKey(t)

	require.NoError(t, SaveKeyAtomic(keyPath, k1))
	loaded1, err := LoadKey(keyPath)
	require.NoError(t, err)
	assert.Equal(t, k1, loaded1)

	info, err := os.Lstat(keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Atomic replace updates contents while maintaining 0600 permissions.
	require.NoError(t, SaveKeyAtomic(keyPath, k2))
	loaded2, err := LoadKey(keyPath)
	require.NoError(t, err)
	assert.Equal(t, k2, loaded2)

	// Symlink target must be refused fail-closed.
	symTarget := filepath.Join(dir, "secrets", "real.key")
	require.NoError(t, SaveKeyAtomic(symTarget, k1))
	symPath := filepath.Join(dir, "secrets", "link.key")
	require.NoError(t, os.Symlink(symTarget, symPath))
	err = SaveKeyAtomic(symPath, k2)
	require.ErrorIs(t, err, ErrSymlink)
}

func TestBoxStrictV2RejectsLegacyCiphertexts(t *testing.T) {
	t.Parallel()

	key, err := GenerateKey()
	require.NoError(t, err)
	box, err := NewBox(key)
	require.NoError(t, err)
	assert.False(t, box.StrictV2())

	v1Str, err := box.EncryptString("legacy-secret")
	require.NoError(t, err)
	v2Str, err := box.EncryptStringV2("modern-secret", "admins:totp_secret_enc:1")
	require.NoError(t, err)
	rawLegacyBytes, err := box.EncryptWithAAD([]byte("legacy-bytes"), []byte("legacy-aad"))
	require.NoError(t, err)
	v2Bytes, err := box.EncryptBytesV2([]byte("modern-bytes"), "node_tls_certs:key_pem_enc:1")
	require.NoError(t, err)

	// Default mode allows both v1 and v2.
	pt, err := box.DecryptStringV2(v1Str, "admins:totp_secret_enc:1")
	require.NoError(t, err)
	assert.Equal(t, "legacy-secret", pt)

	bpt, err := box.DecryptBytesV2(rawLegacyBytes, "node_tls_certs:key_pem_enc:1", "legacy-aad")
	require.NoError(t, err)
	assert.Equal(t, []byte("legacy-bytes"), bpt)

	// Enable strict_v2: v2 succeeds, legacy v1/raw is rejected fail-closed.
	box.SetStrictV2(true)
	assert.True(t, box.StrictV2())

	pt, err = box.DecryptStringV2(v2Str, "admins:totp_secret_enc:1")
	require.NoError(t, err)
	assert.Equal(t, "modern-secret", pt)

	bpt, err = box.DecryptBytesV2(v2Bytes, "node_tls_certs:key_pem_enc:1", "legacy-aad")
	require.NoError(t, err)
	assert.Equal(t, []byte("modern-bytes"), bpt)

	_, err = box.DecryptStringV2(v1Str, "admins:totp_secret_enc:1")
	require.ErrorIs(t, err, ErrLegacyV1Rejected)
	require.ErrorIs(t, err, ErrInvalidCiphertext)

	_, err = box.DecryptString(v1Str)
	require.ErrorIs(t, err, ErrLegacyV1Rejected)

	_, err = box.DecryptBytesV2(rawLegacyBytes, "node_tls_certs:key_pem_enc:1", "legacy-aad")
	require.ErrorIs(t, err, ErrLegacyV1Rejected)
	require.ErrorIs(t, err, ErrInvalidCiphertext)
}

func TestNewBoxStrictAndLegacyHelpers(t *testing.T) {
	t.Parallel()

	key, err := GenerateKey()
	require.NoError(t, err)
	strictBox, err := NewBoxStrict(key)
	require.NoError(t, err)
	assert.True(t, strictBox.StrictV2())

	v1Str, err := strictBox.EncryptString("legacy")
	require.NoError(t, err)
	assert.True(t, IsLegacyV1String(v1Str))
	assert.False(t, IsLegacyV1String("v2:01234567:payload"))

	assert.True(t, IsLegacyRawBytes([]byte("raw-bytes")))
	assert.False(t, IsLegacyRawBytes([]byte(BytesV2Prefix+"01234567:raw")))
	assert.False(t, IsLegacyRawBytes(nil))

	_, err = strictBox.DecryptStringV2(v1Str, "admins:totp_secret_enc:1")
	require.ErrorIs(t, err, ErrLegacyV1Rejected)
}
