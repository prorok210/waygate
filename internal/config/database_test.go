package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDatabaseConfigEnvPrecedenceAndJSON(t *testing.T) {
	dir := t.TempDir()
	urlFile := filepath.Join(dir, "database.url")
	const (
		inlineDSN   = "postgres://waygate:json-pass@127.0.0.1:5432/waygate_json?sslmode=disable"
		fileDSN     = "postgres://waygate:file-pass@127.0.0.1:5432/waygate_file?sslmode=disable"
		fallbackDSN = "postgres://waygate:fallback-pass@127.0.0.1:5432/waygate_fallback?sslmode=disable"
		primaryDSN  = "postgres://waygate:primary-pass@127.0.0.1:5432/waygate_primary?sslmode=require"
	)
	require.NoError(t, os.WriteFile(urlFile, []byte(fileDSN+"\n"), 0o600))

	// 1. JSON inline database.url + pool overrides.
	jsonInlinePath := filepath.Join(dir, "inline.json")
	require.NoError(t, os.WriteFile(jsonInlinePath, []byte(fmt.Sprintf(`{
		"database": {
			"url": %q,
			"max_conns": 32,
			"min_conns": 4,
			"max_conn_lifetime_sec": 600,
			"max_conn_idle_sec": 120,
			"connect_timeout_sec": 8,
			"auto_migrate": false
		}
	}`, inlineDSN)), 0o600))

	cfg, err := LoadWithEnv(jsonInlinePath, nil)
	require.NoError(t, err)
	assert.Equal(t, inlineDSN, cfg.Database.URL())
	assert.Empty(t, cfg.Database.URLFile)
	assert.Equal(t, 32, cfg.Database.MaxConns)
	assert.Equal(t, 4, cfg.Database.MinConns)
	assert.Equal(t, 600*time.Second, cfg.Database.MaxConnLifetime())
	assert.Equal(t, 120*time.Second, cfg.Database.MaxConnIdleTime())
	assert.Equal(t, 8*time.Second, cfg.Database.ConnectTimeout())
	assert.False(t, cfg.Database.AutoMigrate)

	// 2. JSON database.url_file overrides cleanly with WAYGATE_DATABASE_URL env (no mutual-exclusion conflict across layers).
	jsonFilePath := filepath.Join(dir, "file.json")
	require.NoError(t, os.WriteFile(jsonFilePath, []byte(fmt.Sprintf(`{
		"database": {"url_file": %q}
	}`, urlFile)), 0o600))

	cfgFromFile, err := LoadWithEnv(jsonFilePath, nil)
	require.NoError(t, err)
	assert.Equal(t, urlFile, cfgFromFile.Database.URLFile)
	assert.Empty(t, cfgFromFile.Database.URL())
	loadedDSN, err := cfgFromFile.Database.LoadURL()
	require.NoError(t, err)
	assert.Equal(t, fileDSN, loadedDSN)
	assert.Equal(t, fileDSN, cfgFromFile.Database.URL())
	// Validate remains idempotent after LoadURL().
	require.NoError(t, cfgFromFile.Validate())

	cfgEnvOverride, err := LoadWithEnv(jsonFilePath, func(k string) (string, bool) {
		switch k {
		case "WAYGATE_DATABASE_URL":
			return primaryDSN, true
		case "DATABASE_URL":
			return fallbackDSN, true
		default:
			return "", false
		}
	})
	require.NoError(t, err)
	assert.Equal(t, primaryDSN, cfgEnvOverride.Database.URL())
	assert.Empty(t, cfgEnvOverride.Database.URLFile)

	// 3. DATABASE_URL works as fallback when WAYGATE_DATABASE_URL and WAYGATE_DATABASE_URL_FILE are unset.
	cfgFallback, err := LoadWithEnv(jsonFilePath, func(k string) (string, bool) {
		if k == "DATABASE_URL" {
			return fallbackDSN, true
		}
		return "", false
	})
	require.NoError(t, err)
	assert.Equal(t, fallbackDSN, cfgFallback.Database.URL())
	assert.Empty(t, cfgFallback.Database.URLFile)

	// 4. WAYGATE_DATABASE_URL_FILE takes precedence over DATABASE_URL and overrides JSON url.
	cfgEnvFile, err := LoadWithEnv(jsonInlinePath, func(k string) (string, bool) {
		switch k {
		case "WAYGATE_DATABASE_URL_FILE":
			return urlFile, true
		case "DATABASE_URL":
			return fallbackDSN, true
		default:
			return "", false
		}
	})
	require.NoError(t, err)
	assert.Equal(t, urlFile, cfgEnvFile.Database.URLFile)
	assert.Empty(t, cfgEnvFile.Database.URL())

	// 5. Setting both WAYGATE_DATABASE_URL and WAYGATE_DATABASE_URL_FILE in env fails closed.
	_, err = LoadWithEnv("", func(k string) (string, bool) {
		switch k {
		case "WAYGATE_DATABASE_URL":
			return primaryDSN, true
		case "WAYGATE_DATABASE_URL_FILE":
			return urlFile, true
		default:
			return "", false
		}
	})
	require.ErrorIs(t, err, ErrInvalidConfig)

	// 6. Setting both url and url_file in JSON fails closed.
	bothJSONPath := filepath.Join(dir, "both.json")
	require.NoError(t, os.WriteFile(bothJSONPath, []byte(fmt.Sprintf(`{
		"database": {"url": %q, "url_file": %q}
	}`, inlineDSN, urlFile)), 0o600))
	_, err = LoadWithEnv(bothJSONPath, nil)
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestDatabaseConfigValidationRedactionAndURLFileHardening(t *testing.T) {
	dir := t.TempDir()
	const secretPass = "super-secret-pg-password-98765"
	dsn := "postgres://waygate:" + secretPass + "@127.0.0.1:5432/waygate?sslmode=require"

	cfg := Default()
	cfg.Database.SetURL(dsn)
	require.NoError(t, cfg.Validate())

	// Redaction across JSON, String(), GoString(), and slog.LogValuer.
	rawJSON, err := json.Marshal(cfg)
	require.NoError(t, err)
	assert.NotContains(t, string(rawJSON), secretPass)
	assert.NotContains(t, cfg.String(), secretPass)
	assert.NotContains(t, fmt.Sprintf("%#v", cfg), secretPass)
	assert.NotContains(t, cfg.Database.String(), secretPass)
	assert.NotContains(t, fmt.Sprintf("%#v", cfg.Database), secretPass)
	assert.Contains(t, cfg.Database.String(), redactedValue)

	var logBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("db", "cfg", cfg, "db", cfg.Database)
	assert.NotContains(t, logBuf.String(), secretPass)
	assert.Contains(t, logBuf.String(), redactedValue)

	// Invalid inline DSN must never echo password in error message.
	badDSN := "postgres://waygate:" + secretPass + "@[::1:invalid-port/waygate"
	badCfg := Default()
	badCfg.Database.SetURL(badDSN)
	err = badCfg.Validate()
	require.ErrorIs(t, err, ErrInvalidConfig)
	assert.NotContains(t, err.Error(), secretPass)

	// Pool bounds fail closed.
	poolCases := []struct {
		name   string
		mutate func(*DatabaseConfig)
	}{
		{"max_conns_zero", func(d *DatabaseConfig) { d.MaxConns = 0 }},
		{"max_conns_one", func(d *DatabaseConfig) { d.MaxConns = 1 }},
		{"max_conns_over", func(d *DatabaseConfig) { d.MaxConns = MaxDBMaxConns + 1 }},
		{"min_conns_neg", func(d *DatabaseConfig) { d.MinConns = -1 }},
		{"min_gt_max", func(d *DatabaseConfig) { d.MaxConns = 4; d.MinConns = 5 }},
		{"lifetime_low", func(d *DatabaseConfig) { d.MaxConnLifetimeSec = MinDBMaxConnLifetimeSec - 1 }},
		{"lifetime_high", func(d *DatabaseConfig) { d.MaxConnLifetimeSec = MaxDBMaxConnLifetimeSec + 1 }},
		{"idle_low", func(d *DatabaseConfig) { d.MaxConnIdleSec = MinDBMaxConnIdleSec - 1 }},
		{"idle_high", func(d *DatabaseConfig) { d.MaxConnIdleSec = MaxDBMaxConnIdleSec + 1 }},
		{"connect_low", func(d *DatabaseConfig) { d.ConnectTimeoutSec = MinDBConnectTimeoutSec - 1 }},
		{"connect_high", func(d *DatabaseConfig) { d.ConnectTimeoutSec = MaxDBConnectTimeoutSec + 1 }},
	}
	for _, tc := range poolCases {
		c := defaultValidConfig()
		tc.mutate(&c.Database)
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "pool case %s", tc.name)
	}

	// URLFile hardening: 0400/0600 allowed; 0644, symlink, oversized, invalid DSN rejected without leaking password.
	okFile := filepath.Join(dir, "db-0400.url")
	require.NoError(t, os.WriteFile(okFile, []byte(dsn+"\n"), 0o400))
	cOK := Default()
	cOK.Database.URLFile = okFile
	require.NoError(t, cOK.Validate())
	gotDSN, err := cOK.Database.LoadURL()
	require.NoError(t, err)
	assert.Equal(t, dsn, gotDSN)

	looseFile := filepath.Join(dir, "db-0644.url")
	require.NoError(t, os.WriteFile(looseFile, []byte(dsn), 0o600))
	require.NoError(t, os.Chmod(looseFile, 0o644))
	cLoose := Default()
	cLoose.Database.URLFile = looseFile
	_, err = cLoose.Database.LoadURL()
	require.ErrorIs(t, err, ErrInsecurePermissions)
	assert.NotContains(t, err.Error(), secretPass)

	symFile := filepath.Join(dir, "db-sym.url")
	require.NoError(t, os.Symlink(okFile, symFile))
	cSym := Default()
	cSym.Database.URLFile = symFile
	_, err = cSym.Database.LoadURL()
	require.ErrorIs(t, err, ErrSymlink)

	hugeFile := filepath.Join(dir, "db-huge.url")
	require.NoError(t, os.WriteFile(hugeFile, []byte(strings.Repeat("a", int(MaxDatabaseURLFileBytes)+1)), 0o600))
	cHuge := Default()
	cHuge.Database.URLFile = hugeFile
	_, err = cHuge.Database.LoadURL()
	require.ErrorIs(t, err, ErrFileTooLarge)

	badFile := filepath.Join(dir, "db-bad.url")
	require.NoError(t, os.WriteFile(badFile, []byte(badDSN), 0o600))
	cBad := Default()
	cBad.Database.URLFile = badFile
	_, err = cBad.Database.LoadURL()
	require.ErrorIs(t, err, ErrInvalidConfig)
	assert.NotContains(t, err.Error(), secretPass)

	// Invalid env integers/booleans for DB pool settings fail closed.
	for envKey, badVal := range map[string]string{
		"WAYGATE_DB_MAX_CONNS":             "not-int",
		"WAYGATE_DB_MIN_CONNS":             "abc",
		"WAYGATE_DB_MAX_CONN_LIFETIME_SEC": "xyz",
		"WAYGATE_DB_MAX_CONN_IDLE_SEC":     "xyz",
		"WAYGATE_DB_CONNECT_TIMEOUT_SEC":   "xyz",
		"WAYGATE_DB_AUTO_MIGRATE":          "maybe",
	} {
		_, err = LoadWithEnv("", envWithTestDB(map[string]string{envKey: badVal}))
		require.ErrorIsf(t, err, ErrInvalidConfig, "%s=%q", envKey, badVal)
	}
}
