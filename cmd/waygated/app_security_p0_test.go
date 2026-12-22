package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func TestAutoMigrateLegacyV1AndEnforceStrictV2(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	st := storetest.Open(t)
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	require.False(t, box.StrictV2())

	// Seed a legacy v1 encrypted provider config.
	v1Cipher, err := box.EncryptString(`{"api_token":"legacy-token"}`)
	require.NoError(t, err)
	require.True(t, crypto.IsLegacyV1String(v1Cipher))
	prov := &store.Provider{
		Name:      "legacy-cf",
		Kind:      "cloudflare",
		Category:  "dns",
		ConfigEnc: v1Cipher,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, st.CreateProvider(ctx, prov))

	// Auto-migration upgrades the v1 row to v2 and enforces strict_v2=true.
	autoMigrateLegacyV1AndEnforceStrictV2(ctx, st, box, nil)
	assert.True(t, box.StrictV2())

	got, err := st.GetProviderByID(ctx, prov.ID)
	require.NoError(t, err)
	assert.False(t, crypto.IsLegacyV1String(got.ConfigEnc))
	_, isV2 := crypto.ParseV2KeyID(got.ConfigEnc)
	assert.True(t, isV2)

	plain, err := box.DecryptStringV2(got.ConfigEnc, store.AADProviderConfig(prov.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"api_token":"legacy-token"}`, plain)

	// Old v1 ciphertext is now rejected fail-closed by box.
	_, err = box.DecryptStringV2(v1Cipher, store.AADProviderConfig(prov.ID))
	require.ErrorIs(t, err, crypto.ErrLegacyV1Rejected)

	// When a row cannot be decrypted with the active keyring, strict_v2 remains disabled safely.
	otherKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	otherBox, err := crypto.NewBox(otherKey)
	require.NoError(t, err)
	autoMigrateLegacyV1AndEnforceStrictV2(ctx, st, otherBox, nil)
	assert.False(t, otherBox.StrictV2())

	// Explicit env override WAYGATE_CRYPTO_STRICT_V2=false disables auto-enforcement.
	assert.True(t, strictV2ExplicitlyDisabled(func(k string) (string, bool) {
		if k == "WAYGATE_CRYPTO_STRICT_V2" {
			return "false", true
		}
		return "", false
	}))
	assert.False(t, strictV2ExplicitlyDisabled(func(string) (string, bool) { return "", false }))
	assert.False(t, strictV2ExplicitlyDisabled(func(k string) (string, bool) {
		if k == "WAYGATE_CRYPTO_STRICT_V2" {
			return "true", true
		}
		return "", false
	}))

	// Explicit config.json {"crypto":{"strict_v2":false}} disables auto-enforcement even without env override.
	noEnv := func(string) (string, bool) { return "", false }
	assert.True(t, shouldAutoEnforceStrictV2(config.CryptoConfig{}, noEnv))
	assert.False(t, shouldAutoEnforceStrictV2(config.CryptoConfig{StrictV2: false, StrictV2Explicit: true}, noEnv))
	assert.False(t, shouldAutoEnforceStrictV2(config.CryptoConfig{StrictV2: true, StrictV2Explicit: true}, noEnv))
	assert.False(t, shouldAutoEnforceStrictV2(config.CryptoConfig{}, func(k string) (string, bool) {
		if k == "WAYGATE_CRYPTO_STRICT_V2" {
			return "false", true
		}
		return "", false
	}))

	// Zero-v1 database automatically enforces strict_v2=true at startup.
	cleanStore := storetest.Open(t)
	cleanKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	cleanBox, err := crypto.NewBox(cleanKey)
	require.NoError(t, err)
	require.False(t, cleanBox.StrictV2())
	autoMigrateLegacyV1AndEnforceStrictV2(ctx, cleanStore, cleanBox, nil)
	assert.True(t, cleanBox.StrictV2())

	// Legacy raw BYTEA helper distinguishes unprefixed legacy bytes from WGV2 envelopes.
	assert.True(t, crypto.IsLegacyRawBytes([]byte("legacy-raw")))
	assert.False(t, crypto.IsLegacyRawBytes([]byte(crypto.BytesV2Prefix+"01234567:payload")))
	assert.False(t, crypto.IsLegacyRawBytes(nil))
}
