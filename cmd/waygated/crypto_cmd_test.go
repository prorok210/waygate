package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
)

func TestCLICryptoRotateKeyEndToEnd(t *testing.T) {
	t.Parallel()
	lookupEnv, dsn := testDBEnv(t, nil)
	tmpDir := t.TempDir()
	require.NoError(t, os.Chmod(tmpDir, 0o700))
	masterKeyPath := filepath.Join(tmpDir, "master.key")
	newKeyPath := filepath.Join(tmpDir, "master-next.key")
	cfgPath := filepath.Join(tmpDir, "waygated.json")

	oldKey, err := crypto.LoadOrCreateKey(masterKeyPath)
	require.NoError(t, err)
	oldBox, err := crypto.NewBox(oldKey)
	require.NoError(t, err)

	cfgBytes, err := json.Marshal(map[string]any{
		"master_key_path": masterKeyPath,
		"pki_dir":         filepath.Join(tmpDir, "pki"),
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, cfgBytes, 0o600))

	ctx := context.Background()
	st, err := store.Open(ctx, store.OpenOptions{DSN: dsn, AutoMigrate: true})
	require.NoError(t, err)

	legacyEnc, err := oldBox.EncryptString(`{"api_token":"secret-cf"}`)
	require.NoError(t, err)
	prov := &store.Provider{Name: "cf-cli", Kind: "cloudflare", Category: "dns", ConfigEnc: legacyEnc}
	require.NoError(t, st.CreateProvider(ctx, prov))
	require.NoError(t, st.Close())

	// 1. Dry-run with --new-key-file does not write the new key file or mutate DB.
	var stdout, stderr bytes.Buffer
	code := run([]string{"crypto", "rotate-key", "--config", cfgPath, "--new-key-file", newKeyPath, "--dry-run", "--json"}, nil, &stdout, &stderr, lookupEnv)
	require.Equal(t, 0, code, "stderr=%s", stderr.String())
	_, statErr := os.Lstat(newKeyPath)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	var dryRep store.RotateKeyReport
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &dryRep))
	assert.True(t, dryRep.DryRun)
	assert.Equal(t, 1, dryRep.TotalRotated)
	assert.Equal(t, 1, dryRep.LegacyV1Remaining)

	// 2. Real rotation to --new-key-file creates 0600 key and re-encrypts DB rows.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"crypto", "rotate-key", "--config", cfgPath, "--new-key-file", newKeyPath, "--json"}, nil, &stdout, &stderr, lookupEnv)
	require.Equal(t, 0, code, "stderr=%s", stderr.String())
	var realRep store.RotateKeyReport
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &realRep))
	assert.Equal(t, 0, realRep.LegacyV1Remaining)

	fi, err := os.Lstat(newKeyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	newKey, err := crypto.LoadKey(newKeyPath)
	require.NoError(t, err)
	newBox, err := crypto.NewBox(newKey)
	require.NoError(t, err)

	st, err = store.Open(ctx, store.OpenOptions{DSN: dsn, AutoMigrate: false})
	require.NoError(t, err)
	gotProv, err := st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	kid, ok := crypto.ParseV2KeyID(gotProv.ConfigEnc)
	require.True(t, ok)
	assert.Equal(t, newBox.KeyID(), kid)
	plain, err := newBox.DecryptStringV2(gotProv.ConfigEnc, store.AADProviderConfig(prov.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"api_token":"secret-cf"}`, plain)

	// 3. --in-place rotation against newKeyPath creates backup + replaces key atomically.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"crypto", "rotate-key", "--config", cfgPath, "--master-key", newKeyPath, "--in-place"}, nil, &stdout, &stderr, lookupEnv)
	require.Equal(t, 0, code, "stderr=%s", stderr.String())
	assert.Contains(t, stdout.String(), "crypto.strict_v2=true", "expected strict_v2 recommendation when 0 legacy v1 rows remain")
	backupPath := newKeyPath + ".prev." + newBox.KeyID()
	_, err = os.Lstat(backupPath)
	require.NoError(t, err)
	stagedMatches, err := filepath.Glob(newKeyPath + ".new.*")
	require.NoError(t, err)
	assert.Empty(t, stagedMatches, "staged .new.<kid> key file must be atomically promoted and not left behind")

	finalKey, err := crypto.LoadKey(newKeyPath)
	require.NoError(t, err)
	finalBox, err := crypto.NewBox(finalKey)
	require.NoError(t, err)
	assert.NotEqual(t, newBox.KeyID(), finalBox.KeyID())

	st, err = store.Open(ctx, store.OpenOptions{DSN: dsn, AutoMigrate: false})
	require.NoError(t, err)
	gotProv, err = st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	plain, err = finalBox.DecryptStringV2(gotProv.ConfigEnc, store.AADProviderConfig(prov.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"api_token":"secret-cf"}`, plain)
}

func TestCLICryptoRotateKeyCrashSafeStaging(t *testing.T) {
	t.Parallel()
	lookupEnv, dsn := testDBEnv(t, nil)
	tmpDir := t.TempDir()
	require.NoError(t, os.Chmod(tmpDir, 0o700))
	masterKeyPath := filepath.Join(tmpDir, "master.key")
	cfgPath := filepath.Join(tmpDir, "waygated.json")

	oldKey, err := crypto.LoadOrCreateKey(masterKeyPath)
	require.NoError(t, err)
	oldBox, err := crypto.NewBox(oldKey)
	require.NoError(t, err)

	cfgBytes, err := json.Marshal(map[string]any{
		"master_key_path": masterKeyPath,
		"pki_dir":         filepath.Join(tmpDir, "pki"),
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgPath, cfgBytes, 0o600))

	ctx := context.Background()
	st, err := store.Open(ctx, store.OpenOptions{DSN: dsn, AutoMigrate: true})
	require.NoError(t, err)
	enc, err := oldBox.EncryptString(`{"api_token":"crash-safe-secret"}`)
	require.NoError(t, err)
	prov := &store.Provider{Name: "cf-stage-test", Kind: "cloudflare", Category: "dns", ConfigEnc: enc}
	require.NoError(t, st.CreateProvider(ctx, prov))
	require.NoError(t, st.Close())

	// 1. Staging failure (--new-key-file pointing at a symlink) aborts BEFORE rotating DB.
	symlinkTarget := filepath.Join(tmpDir, "real-target.key")
	symlinkNewKey := filepath.Join(tmpDir, "symlink-new.key")
	require.NoError(t, os.Symlink(symlinkTarget, symlinkNewKey))

	var stdout, stderr bytes.Buffer
	code := run([]string{"crypto", "rotate-key", "--config", cfgPath, "--new-key-file", symlinkNewKey}, nil, &stdout, &stderr, lookupEnv)
	require.NotEqual(t, 0, code, "rotation must abort when staging target is a symlink")

	// DB must remain untouched and decryptable with the original key.
	st, err = store.Open(ctx, store.OpenOptions{DSN: dsn, AutoMigrate: false})
	require.NoError(t, err)
	gotProv, err := st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	assert.Equal(t, enc, gotProv.ConfigEnc, "DB ciphertext must be untouched after staging failure")
	plain, err := crypto.DecryptField(oldBox, gotProv.ConfigEnc, store.AADProviderConfig(prov.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"api_token":"crash-safe-secret"}`, plain)

	// 2. DB failure cleans up staged .new.<kid> file cleanly while leaving DB untouched.
	badProv := &store.Provider{Name: "cf-corrupt", Kind: "cloudflare", Category: "dns", ConfigEnc: "v2:deadbeef:not-valid-base64!!!"}
	require.NoError(t, st.CreateProvider(ctx, badProv))
	require.NoError(t, st.Close())

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"crypto", "rotate-key", "--config", cfgPath, "--in-place"}, nil, &stdout, &stderr, lookupEnv)
	require.NotEqual(t, 0, code, "rotation must fail on corrupt DB ciphertext")

	stagedMatches, err := filepath.Glob(masterKeyPath + ".new.*")
	require.NoError(t, err)
	assert.Empty(t, stagedMatches, "staged .new.<kid> key file must be removed when DB rotation rolls back")

	// 3. Post-commit finalize error reports the exact stagedNewPath for operator recovery.
	missingStaged := filepath.Join(tmpDir, "master.key.new.aabbccdd")
	err = finalizeRotatedKeyFiles(rotateKeyCLIOptions{inPlace: true}, masterKeyPath, stagedRotationKeyFiles{
		stagedNewPath: missingStaged,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), missingStaged)
}

func TestWarnInsecureRemotePostgresDSN(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	warnInsecureRemotePostgresDSN(logger, "postgres://waygate:pass@127.0.0.1:5432/waygate?sslmode=disable")
	assert.Empty(t, buf.String(), "loopback sslmode=disable must not warn")

	warnInsecureRemotePostgresDSN(logger, "postgres://waygate:pass@203.0.113.10:5432/waygate?sslmode=verify-full")
	assert.Empty(t, buf.String(), "remote sslmode=verify-full must not warn")

	warnInsecureRemotePostgresDSN(logger, "postgres://waygate:pass@203.0.113.10:5432/waygate?sslmode=disable")
	assert.Contains(t, buf.String(), "sslmode=disable")
	assert.Contains(t, buf.String(), "203.0.113.10")
}
