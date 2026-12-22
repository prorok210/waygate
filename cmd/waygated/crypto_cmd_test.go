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

	// 2. Real rotation to --new-key-file creates 0600 key and re-encrypts DB rows.
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"crypto", "rotate-key", "--config", cfgPath, "--new-key-file", newKeyPath, "--json"}, nil, &stdout, &stderr, lookupEnv)
	require.Equal(t, 0, code, "stderr=%s", stderr.String())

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
	backupPath := newKeyPath + ".prev." + newBox.KeyID()
	_, err = os.Lstat(backupPath)
	require.NoError(t, err)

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

func TestWarnInsecureRemotePostgresDSN(t *testing.T) {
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
