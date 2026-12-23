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

const testValidPostgresDSN = "postgres://waygate:test-pass@127.0.0.1:5432/waygate?sslmode=disable"

func defaultValidConfig() Config {
	cfg := Default()
	cfg.Database.SetURL(testValidPostgresDSN)
	return cfg
}

func envWithTestDB(extra map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		if extra != nil {
			if v, ok := extra[k]; ok {
				return v, true
			}
		}
		if k == "WAYGATE_DATABASE_URL" {
			return testValidPostgresDSN, true
		}
		return "", false
	}
}

func TestDefaultConfigValid(t *testing.T) {
	// Default() without Database.URL or URLFile fails closed.
	rawDefault := Default()
	require.ErrorIs(t, rawDefault.Validate(), ErrInvalidConfig, "Default() without DB URL must fail closed")

	cfg := defaultValidConfig()
	require.NoError(t, cfg.Validate(), "Default() with DB URL Validate()")

	assert.Equal(t, DefaultDataDir, cfg.DataDir)
	assert.Equal(t, testValidPostgresDSN, cfg.Database.URL())
	assert.Equal(t, DefaultDBMaxConns, cfg.Database.MaxConns)
	assert.Equal(t, DefaultDBMinConns, cfg.Database.MinConns)
	assert.Equal(t, DefaultDBMaxConnLifetimeSec, cfg.Database.MaxConnLifetimeSec)
	assert.Equal(t, DefaultDBMaxConnIdleSec, cfg.Database.MaxConnIdleSec)
	assert.Equal(t, DefaultDBConnectTimeoutSec, cfg.Database.ConnectTimeoutSec)
	assert.True(t, cfg.Database.AutoMigrate)
	assert.Equal(t, filepath.Join(DefaultDataDir, "master.key"), cfg.MasterKeyPath)
	assert.Equal(t, filepath.Join(DefaultDataDir, "pki"), cfg.PKIDir)
	assert.Equal(t, "127.0.0.1:8090", cfg.AdminListen)
	assert.Equal(t, "127.0.0.1:8091", cfg.SubListen)
	assert.Equal(t, 15*time.Second, cfg.MetricsInterval())
	assert.Equal(t, 14*24*time.Hour, cfg.MetricsRetention())
	assert.Equal(t, 60*time.Second, cfg.IPCheckInterval())
	assert.Equal(t, 15*time.Second, cfg.AgentTimeout())
	assert.Equal(t, 24*time.Hour, cfg.SessionTTL())
	assert.Equal(t, "https://api.ipify.org", cfg.ProbeURL)
	assert.Equal(t, "auto", cfg.SecureCookies)
	assert.False(t, cfg.TrustProxyClient)
	assert.Equal(t, DefaultTrustedProxies(), cfg.TrustedProxies)
	assert.False(t, cfg.Telegram.Enabled)
	assert.Equal(t, "https://api.telegram.org", cfg.Telegram.APIBaseURL)
	assert.Empty(t, cfg.Telegram.BotToken())

	// Load with empty path and empty env fails closed because database config is missing.
	_, err := LoadWithEnv("", func(string) (string, bool) { return "", false })
	require.ErrorIs(t, err, ErrInvalidConfig, "LoadWithEnv without DB URL")

	// Load with empty path and WAYGATE_DATABASE_URL returns valid defaults.
	loaded, err := LoadWithEnv("", envWithTestDB(nil))
	require.NoError(t, err, "LoadWithEnv with WAYGATE_DATABASE_URL")
	assert.Equal(t, DefaultAdminListen, loaded.AdminListen)
	assert.Equal(t, DefaultSubListen, loaded.SubListen)
	assert.Equal(t, testValidPostgresDSN, loaded.Database.URL())
}

func TestLoadStrictJSONAndUnknownFieldsRejected(t *testing.T) {
	dir := t.TempDir()
	noEnv := func(string) (string, bool) { return "", false }

	// Valid partial JSON inherits defaults and re-derives paths from data_dir.
	customDataDir := filepath.Join(dir, "state")
	validPath := filepath.Join(dir, "config.json")
	validJSON := fmt.Sprintf(`{
		"data_dir": %q,
		"admin_listen": "10.250.0.1:8090",
		"sub_listen": "[fd00:db8::1]:8091",
		"sub_base_url": "https://sub.example.com/",
		"sub_prefix": "s3cr3t-prefix",
		"profile_title": "Waygate Edge",
		"profile_update_hours": 6,
		"metrics_interval_sec": 30,
		"metrics_retention_days": 30,
		"ip_check_interval_sec": 120,
		"agent_timeout_sec": 10,
		"probe_url": "https://probe.example.com/ip",
		"session_ttl_hours": 48,
		"secure_cookies": "always",
		"trust_proxy_client": true
	}`, customDataDir)
	require.NoError(t, os.WriteFile(validPath, []byte(validJSON), 0o600), "write config")

	cfg, err := LoadWithEnv(validPath, envWithTestDB(nil))
	require.NoError(t, err, "LoadWithEnv valid JSON")
	assert.Equal(t, testValidPostgresDSN, cfg.Database.URL())
	assert.Equal(t, filepath.Join(customDataDir, "master.key"), cfg.MasterKeyPath)
	assert.Equal(t, filepath.Join(customDataDir, "pki"), cfg.PKIDir)
	assert.Equal(t, "https://sub.example.com", cfg.SubBaseURL)
	assert.True(t, cfg.TrustProxyClient)

	// Unknown top-level field rejected.
	badUnknown := filepath.Join(dir, "unknown.json")
	require.NoError(t, os.WriteFile(badUnknown, []byte(`{"unknown_option": true}`), 0o600), "write unknown.json")
	_, err = LoadWithEnv(badUnknown, noEnv)
	require.ErrorIs(t, err, ErrInvalidConfig, "unknown field")

	// Unknown nested telegram field rejected.
	badNested := filepath.Join(dir, "unknown-tg.json")
	require.NoError(t, os.WriteFile(badNested, []byte(`{"telegram": {"bot_token": "inline-secret"}}`), 0o600), "write unknown-tg.json")
	_, err = LoadWithEnv(badNested, noEnv)
	require.ErrorIs(t, err, ErrInvalidConfig, "unknown nested field")

	// Trailing data, empty, null, array rejected.
	for name, body := range map[string]string{
		"trailing": `{}{}`,
		"empty":    `   `,
		"null":     `null`,
		"array":    `[]`,
	} {
		p := filepath.Join(dir, name+".json")
		require.NoErrorf(t, os.WriteFile(p, []byte(body), 0o600), "write %s", name)
		_, err = LoadWithEnv(p, noEnv)
		require.ErrorIsf(t, err, ErrInvalidConfig, "case %s", name)
	}

	// Oversized config file (> 1 MiB) rejected.
	oversized := filepath.Join(dir, "huge.json")
	hugePayload := bytes.Repeat([]byte(" "), int(MaxConfigFileBytes)+2)
	require.NoError(t, os.WriteFile(oversized, hugePayload, 0o600), "write huge.json")
	_, err = LoadWithEnv(oversized, noEnv)
	require.ErrorIs(t, err, ErrFileTooLarge, ">1MiB config")
}

func TestSymlinkAndBotTokenPermissionEnforcement(t *testing.T) {
	dir := t.TempDir()
	noEnv := func(string) (string, bool) { return "", false }

	// 1. Symlink config file rejected.
	realCfg := filepath.Join(dir, "real-config.json")
	require.NoError(t, os.WriteFile(realCfg, []byte(`{}`), 0o600), "write real-config")
	symCfg := filepath.Join(dir, "sym-config.json")
	require.NoError(t, os.Symlink(realCfg, symCfg), "symlink config")
	_, err := LoadWithEnv(symCfg, noEnv)
	require.ErrorIs(t, err, ErrSymlink, "symlink config file")

	// 2. Symlink parent dir for config file rejected.
	realSubDir := filepath.Join(dir, "realdir")
	require.NoError(t, os.Mkdir(realSubDir, 0o700), "mkdir realdir")
	nestedCfg := filepath.Join(realSubDir, "config.json")
	require.NoError(t, os.WriteFile(nestedCfg, []byte(`{}`), 0o600), "write nested config")
	symDir := filepath.Join(dir, "symdir")
	require.NoError(t, os.Symlink(realSubDir, symDir), "symlink dir")
	_, err = LoadWithEnv(filepath.Join(symDir, "config.json"), noEnv)
	require.ErrorIs(t, err, ErrSymlink, "symlink parent dir")

	// 3. Valid 0600 bot token file succeeds and is redacted in String/GoString/LogValue.
	secretToken := "test-bot-token-not-real-value"
	tokenPath := filepath.Join(dir, "tg.token")
	require.NoError(t, os.WriteFile(tokenPath, []byte(secretToken+"\n"), 0o600), "write token")

	cfg := defaultValidConfig()
	cfg.SubPrefix = "super-secret-sub-prefix"
	cfg.Telegram.Enabled = true
	cfg.Telegram.BotTokenFile = tokenPath
	cfg.Telegram.AllowedChatIDs = []int64{10001, -1001234567890}
	require.NoError(t, cfg.Validate(), "Validate with valid 0600 bot token")
	assert.Equal(t, secretToken, cfg.Telegram.BotToken())

	// Verify bot token and sub prefix never leak in formatted outputs or slog records.
	outputs := []string{
		cfg.String(),
		fmt.Sprintf("%v", cfg),
		fmt.Sprintf("%#v", cfg),
		cfg.Telegram.String(),
		fmt.Sprintf("%#v", cfg.Telegram),
	}
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	logger.Info("loaded", "cfg", cfg, "tg", cfg.Telegram)
	outputs = append(outputs, logBuf.String())

	for i, out := range outputs {
		assert.NotContainsf(t, out, secretToken, "output[%d] leaked bot token", i)
		if i < 3 {
			assert.NotContainsf(t, out, cfg.SubPrefix, "output[%d] leaked sub_prefix", i)
		}
	}

	// 4. Mode 0400 bot token file is allowed (<= 0600).
	token0400 := filepath.Join(dir, "tg-0400.token")
	require.NoError(t, os.WriteFile(token0400, []byte(secretToken), 0o400), "write 0400 token")
	cfg0400 := defaultValidConfig()
	cfg0400.Telegram.Enabled = true
	cfg0400.Telegram.BotTokenFile = token0400
	cfg0400.Telegram.AllowedChatIDs = []int64{42}
	require.NoError(t, cfg0400.Validate(), "expected 0400 token file to be accepted")

	// 5. Overly permissive modes (0644, 0640, 0660, 0700) strictly rejected.
	for _, perm := range []os.FileMode{0o644, 0o640, 0o660, 0o700} {
		badPermPath := filepath.Join(dir, fmt.Sprintf("tg-%04o.token", perm))
		require.NoError(t, os.WriteFile(badPermPath, []byte(secretToken), 0o600), "write token")
		require.NoErrorf(t, os.Chmod(badPermPath, perm), "chmod %04o", perm)
		c := defaultValidConfig()
		c.Telegram.Enabled = true
		c.Telegram.BotTokenFile = badPermPath
		c.Telegram.AllowedChatIDs = []int64{42}
		err := c.Validate()
		require.ErrorIsf(t, err, ErrInsecurePermissions, "mode %04o", perm)
		assert.NotContains(t, err.Error(), secretToken, "error leaked token")
	}

	// 6. Symlink bot token file rejected.
	symToken := filepath.Join(dir, "sym-tg.token")
	require.NoError(t, os.Symlink(tokenPath, symToken), "symlink token")
	cSym := defaultValidConfig()
	cSym.Telegram.Enabled = true
	cSym.Telegram.BotTokenFile = symToken
	cSym.Telegram.AllowedChatIDs = []int64{42}
	require.ErrorIs(t, cSym.Validate(), ErrSymlink, "symlink bot token file")

	// 7. Malformed bot token content must not leak token value in error.
	badTokenVal := "test-bad/token?secret"
	badTokenFile := filepath.Join(dir, "bad-token.txt")
	require.NoError(t, os.WriteFile(badTokenFile, []byte(badTokenVal), 0o600), "write bad token")
	cBad := defaultValidConfig()
	cBad.Telegram.Enabled = true
	cBad.Telegram.BotTokenFile = badTokenFile
	cBad.Telegram.AllowedChatIDs = []int64{42}
	err = cBad.Validate()
	require.ErrorIs(t, err, ErrInvalidConfig, "bad token content")
	assert.NotContains(t, err.Error(), badTokenVal, "validation error leaked token content")
	assert.NotContains(t, err.Error(), "secret", "validation error leaked token content")

	// 8. Telegram enabled without bot_token_file or allowed_chat_ids fails closed.
	cNoChats := defaultValidConfig()
	cNoChats.Telegram.Enabled = true
	cNoChats.Telegram.BotTokenFile = tokenPath
	require.ErrorIs(t, cNoChats.Validate(), ErrInvalidConfig, "allowed_chat_ids empty")

	cNoFile := defaultValidConfig()
	cNoFile.Telegram.Enabled = true
	cNoFile.Telegram.AllowedChatIDs = []int64{42}
	require.ErrorIs(t, cNoFile.Validate(), ErrInvalidConfig, "bot_token_file empty")

	cZeroChat := defaultValidConfig()
	cZeroChat.Telegram.Enabled = true
	cZeroChat.Telegram.BotTokenFile = tokenPath
	cZeroChat.Telegram.AllowedChatIDs = []int64{0}
	require.ErrorIs(t, cZeroChat.Validate(), ErrInvalidConfig, "allowed_chat_ids contains 0")
}

func TestListenAddrValidationAndListenerIsolation(t *testing.T) {
	allowed := []string{
		"127.0.0.1:8090",
		"127.10.20.30:8090",
		"[::1]:8090",
		"10.250.0.1:8090",
		"10.250.0.2:8090",
		"172.28.240.2:8090",
		"[fd00:db8::1]:8090",
		"100.64.0.1:8090",
		":8090",
		"0.0.0.0:8090",
		"[::]:8090",
		"192.0.2.10:8090",
		"198.51.100.10:8090",
		"203.0.113.10:8090",
		"[2001:db8::1]:8090",
	}
	for _, addr := range allowed {
		require.NoErrorf(t, ValidateListenAddr(addr), "ValidateListenAddr(%q)", addr)
	}

	rejected := []string{
		"",
		"169.254.169.254:8090",
		"[fe80::1]:8090",
		"[::1%lo0]:8090",
		"224.0.0.1:8090",
		"[ff02::1]:8090",
		"[127.0.0.1]:8090",
		"[]:8090",
		"localhost:8090",
		"example.com:8090",
		":0",
		":08090",
		":70000",
		"127.0.0.1:0",
		"127.0.0.1:08090",
		"127.0.0.1:70000",
		"127.0.0.1:+8090",
		"127.0.0.1",
		" 127.0.0.1:8090",
		"127.0.0.1:8090\n",
		"http://127.0.0.1:8090",
	}
	for _, addr := range rejected {
		require.ErrorIsf(t, ValidateListenAddr(addr), ErrInvalidListenAddr, "ValidateListenAddr(%q)", addr)
		c1 := defaultValidConfig()
		c1.AdminListen = addr
		require.ErrorIsf(t, c1.Validate(), ErrInvalidListenAddr, "AdminListen=%q", addr)
		c2 := defaultValidConfig()
		c2.SubListen = addr
		require.ErrorIsf(t, c2.Validate(), ErrInvalidListenAddr, "SubListen=%q", addr)
	}

	// Strict physical listener isolation: equal or wildcard-colliding listeners rejected.
	equalPairs := [][2]string{
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{"127.0.0.1:8090", "[::ffff:127.0.0.1]:8090"},
		{"[::1]:8090", "[0:0:0:0:0:0:0:1]:8090"},
		{"10.250.0.1:8090", "10.250.0.1:8090"},
		{":8090", ":8090"},
		{":8090", "0.0.0.0:8090"},
		{":8090", "[::]:8090"},
		{":8090", "127.0.0.1:8090"},
		{"[::]:8090", "0.0.0.0:8090"},
		{"[::]:8090", "127.0.0.1:8090"},
		{"0.0.0.0:8090", "0.0.0.0:8090"},
		{"0.0.0.0:8090", "127.0.0.1:8090"},
	}
	for _, pair := range equalPairs {
		c := defaultValidConfig()
		c.AdminListen = pair[0]
		c.SubListen = pair[1]
		require.ErrorIsf(t, c.Validate(), ErrInvalidListenAddr, "conflicting listeners (%q, %q)", pair[0], pair[1])
	}

	// Distinct ports or non-colliding IPs succeed.
	distinctPairs := [][2]string{
		{":8090", ":8091"},
		{"0.0.0.0:8090", "0.0.0.0:8091"},
		{"[::]:8090", "[::]:8091"},
		{"198.51.100.10:8090", "198.51.100.10:8091"},
		{"127.0.0.1:8090", "10.250.0.1:8090"},
	}
	for _, pair := range distinctPairs {
		c := defaultValidConfig()
		c.AdminListen = pair[0]
		c.SubListen = pair[1]
		require.NoErrorf(t, c.Validate(), "distinct listeners (%q, %q)", pair[0], pair[1])
	}
}

func TestTrustedProxiesValidationAndEnv(t *testing.T) {
	dir := t.TempDir()

	// Default config includes loopback CIDRs.
	defCfg := defaultValidConfig()
	require.NoError(t, defCfg.Validate())
	assert.Equal(t, []string{"127.0.0.0/8", "::1/128"}, defCfg.TrustedProxies)
	defPrefixes, err := defCfg.ParsedTrustedProxies()
	require.NoError(t, err)
	require.Len(t, defPrefixes, 2)

	// JSON file custom trusted_proxies.
	customPath := filepath.Join(dir, "custom-proxies.json")
	require.NoError(t, os.WriteFile(customPath, []byte(`{
		"trust_proxy_client": true,
		"trusted_proxies": ["10.250.0.0/24", "fd00:db8::/48", "198.51.100.10/32"]
	}`), 0o600))
	cfg, err := LoadWithEnv(customPath, envWithTestDB(nil))
	require.NoError(t, err)
	assert.True(t, cfg.TrustProxyClient)
	assert.Equal(t, []string{"10.250.0.0/24", "fd00:db8::/48", "198.51.100.10/32"}, cfg.TrustedProxies)
	assert.Contains(t, cfg.String(), "TrustedProxies:")

	var logBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("cfg", "config", cfg)
	assert.Contains(t, logBuf.String(), "trusted_proxies=")

	// Explicit empty array [] is preserved as non-nil empty slice (fail-closed: trust no peer).
	emptyPath := filepath.Join(dir, "empty-proxies.json")
	require.NoError(t, os.WriteFile(emptyPath, []byte(`{
		"trust_proxy_client": true,
		"trusted_proxies": []
	}`), 0o600))
	emptyCfg, err := LoadWithEnv(emptyPath, envWithTestDB(nil))
	require.NoError(t, err)
	require.NotNil(t, emptyCfg.TrustedProxies)
	assert.Empty(t, emptyCfg.TrustedProxies)
	emptyPrefixes, err := emptyCfg.ParsedTrustedProxies()
	require.NoError(t, err)
	require.NotNil(t, emptyPrefixes)
	assert.Empty(t, emptyPrefixes)

	// WAYGATE_TRUSTED_PROXIES overrides JSON file.
	envCfg, err := LoadWithEnv(customPath, envWithTestDB(map[string]string{
		"WAYGATE_TRUSTED_PROXIES": "172.28.240.0/28, 2001:db8::/32",
	}))
	require.NoError(t, err)
	assert.Equal(t, []string{"172.28.240.0/28", "2001:db8::/32"}, envCfg.TrustedProxies)

	// Empty WAYGATE_TRUSTED_PROXIES clears defaults to non-nil empty slice.
	envEmptyCfg, err := LoadWithEnv(customPath, envWithTestDB(map[string]string{
		"WAYGATE_TRUSTED_PROXIES": "   ",
	}))
	require.NoError(t, err)
	require.NotNil(t, envEmptyCfg.TrustedProxies)
	assert.Empty(t, envEmptyCfg.TrustedProxies)

	// Invalid CIDRs fail closed.
	badCIDRs := []string{
		"",
		" 127.0.0.0/8",
		"127.0.0.0/8\n",
		"10.250.0.1",
		"10.250.0.5/24",
		"127.0.0.1/8",
		"fd00:db8::1/48",
		"not-a-cidr",
		"127.0.0.0/33",
		"::1/129",
		"0.0.0.0/0",
		"::/0",
		"::ffff:127.0.0.1/128",
		"fe80::1%eth0/64",
	}
	for _, bad := range badCIDRs {
		c := defaultValidConfig()
		c.TrustedProxies = []string{bad}
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "TrustedProxies=%q", bad)
	}

	// Trailing comma, /0 catch-all, control characters, and non-ASCII whitespace in WAYGATE_TRUSTED_PROXIES fail closed.
	for _, badEnv := range []string{
		"10.250.0.0/24,",
		"0.0.0.0/0",
		"::/0",
		"10.250.0.0/24\n",
		"\r\n",
		"10.250.0.0/24,\t127.0.0.0/8",
		"\u008510.250.0.0/24",
		"\u0085",
		"\u00a010.250.0.0/24",
	} {
		_, err = LoadWithEnv("", envWithTestDB(map[string]string{
			"WAYGATE_TRUSTED_PROXIES": badEnv,
		}))
		require.ErrorIsf(t, err, ErrInvalidConfig, "WAYGATE_TRUSTED_PROXIES=%q", badEnv)
	}
}

func TestSubPrefixProbeURLAndOtherFieldValidation(t *testing.T) {
	// Valid SubPrefix values.
	for _, p := range []string{"", "sub-secret-01", "/sub-secret-01", "v1/sub_secret"} {
		c := defaultValidConfig()
		c.SubPrefix = p
		require.NoErrorf(t, c.Validate(), "SubPrefix=%q", p)
	}
	// Rejected SubPrefix values.
	for _, p := range []string{
		"..",
		"a/../b",
		"/api",
		"api",
		"/api/v1",
		"sub/api",
		"/admin",
		"/healthz",
		"bad/prefix/",
		"bad\nprefix",
		"bad prefix",
	} {
		c := defaultValidConfig()
		c.SubPrefix = p
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "SubPrefix=%q", p)
	}

	// Valid ProbeURL values.
	for _, u := range []string{
		"https://api.ipify.org",
		"https://probe.example.com/ip",
		"http://probe.example.com:8080/check",
		"https://198.51.100.10/ip",
		"https://[2001:db8::10]/ip",
	} {
		c := defaultValidConfig()
		c.ProbeURL = u
		require.NoErrorf(t, c.Validate(), "ProbeURL=%q", u)
	}
	// Rejected ProbeURL values (SSRF, loopback, private, reserved, obfuscated IPs, traversal).
	for _, u := range []string{
		"",
		"ftp://probe.example.com",
		"https://user:pass@probe.example.com",
		"https://127.0.0.1/ip",
		"https://[::1]/ip",
		"https://[::ffff:127.0.0.1]/ip",
		"https://[::127.0.0.1]/ip",
		"https://10.250.0.1/ip",
		"https://172.28.240.1/ip",
		"https://192.168.1.1/ip",
		"https://169.254.169.254/latest/meta-data",
		"https://100.64.0.1/ip",
		"https://192.0.0.1/ip",
		"https://192.88.99.1/ip",
		"https://198.18.0.1/ip",
		"https://[fd00:db8::1]/ip",
		"https://[fe80::1]/ip",
		"https://[fec0::1]/ip",
		"https://[64:ff9b::198.51.100.1]/ip",
		"https://[2001::1]/ip",
		"https://[2002:c000:0201::1]/ip",
		"http://127.1/ip",
		"http://0177.0.0.1/ip",
		"http://0x7f.0.0.1/ip",
		"http://0x7f.0x0.0x0.0x1/ip",
		"https://localhost/ip",
		"https://sub.localhost/ip",
		"https://meta.internal/ip",
		"https://printer.local/ip",
		"https://intranet/ip",
		"https://probe.example.com/../secret",
		"https://probe.example.com/%2e%2e/secret",
	} {
		c := defaultValidConfig()
		c.ProbeURL = u
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "ProbeURL=%q", u)
	}

	// SubBaseURL and Telegram APIBaseURL SSRF / HTTPS enforcement.
	for _, bad := range []string{
		"http://sub.example.com",
		"https://127.0.0.1",
		"https://10.250.0.1",
		"https://169.254.169.254",
		"https://admin.internal",
		"https://sub.example.com/extra",
		"https://user:pass@sub.example.com",
		"https://sub.example.com:",
		"https://sub.example.com.",
		"https://[2001:db8::10]:",
	} {
		c := defaultValidConfig()
		c.SubBaseURL = bad
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "SubBaseURL=%q", bad)
	}
	for _, bad := range []string{
		"http://api.telegram.org",
		"https://127.0.0.1",
		"https://10.250.0.1",
		"https://169.254.169.254",
		"https://tg.internal",
		"https://api.telegram.org/bot/../x",
		"https://api.telegram.org?x=1",
	} {
		c := defaultValidConfig()
		c.Telegram.APIBaseURL = bad
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "Telegram.APIBaseURL=%q", bad)
	}

	// Numeric range boundaries & secure_cookies.
	invalidMutators := []struct {
		name   string
		mutate func(*Config)
	}{
		{"metrics_interval_low", func(c *Config) { c.MetricsIntervalSec = 4 }},
		{"metrics_interval_high", func(c *Config) { c.MetricsIntervalSec = 301 }},
		{"metrics_retention_low", func(c *Config) { c.MetricsRetentionDays = 0 }},
		{"metrics_retention_high", func(c *Config) { c.MetricsRetentionDays = 366 }},
		{"ip_check_low", func(c *Config) { c.IPCheckIntervalSec = 9 }},
		{"ip_check_high", func(c *Config) { c.IPCheckIntervalSec = 3601 }},
		{"agent_timeout_low", func(c *Config) { c.AgentTimeoutSec = 0 }},
		{"agent_timeout_high", func(c *Config) { c.AgentTimeoutSec = 61 }},
		{"agent_timeout_gt_metrics_interval_default", func(c *Config) { c.MetricsIntervalSec = 15; c.AgentTimeoutSec = 20 }},
		{"agent_timeout_gt_metrics_interval_low_poll", func(c *Config) { c.MetricsIntervalSec = 10; c.AgentTimeoutSec = 15 }},
		{"session_ttl_low", func(c *Config) { c.SessionTTLHours = 0 }},
		{"session_ttl_high", func(c *Config) { c.SessionTTLHours = 721 }},
		{"profile_update_low", func(c *Config) { c.ProfileUpdateHours = 0 }},
		{"secure_cookies_invalid", func(c *Config) { c.SecureCookies = "lax" }},
		{"db_url_file_equals_master_key", func(c *Config) { c.Database.SetURL(""); c.Database.URLFile = c.MasterKeyPath }},
	}
	for _, tc := range invalidMutators {
		c := defaultValidConfig()
		tc.mutate(&c)
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "case %s", tc.name)
	}

	// Valid aligned boundary combinations for metrics_interval_sec (5..300) and agent_timeout_sec (<= metrics_interval_sec).
	for _, pair := range [][2]int{{5, 5}, {15, 15}, {60, 15}, {300, 60}} {
		c := defaultValidConfig()
		c.MetricsIntervalSec = pair[0]
		c.AgentTimeoutSec = pair[1]
		require.NoErrorf(t, c.Validate(), "valid timing pair (metrics=%d, timeout=%d)", pair[0], pair[1])
	}
}

func TestEnvironmentVariableOverrides(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "bot.token")
	require.NoError(t, os.WriteFile(tokenPath, []byte("test-env-override-bot-token\n"), 0o600), "write token")
	cfgPath := filepath.Join(dir, "waygated.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
		"admin_listen": "127.0.0.1:8090",
		"sub_listen": "127.0.0.1:8091",
		"metrics_interval_sec": 20
	}`), 0o600), "write config")

	envDataDir := filepath.Join(dir, "env-data")
	env := map[string]string{
		"WAYGATE_DATA_DIR":                  envDataDir,
		"WAYGATE_DATABASE_URL":              testValidPostgresDSN,
		"WAYGATE_DB_MAX_CONNS":              "40",
		"WAYGATE_DB_MIN_CONNS":              "5",
		"WAYGATE_DB_MAX_CONN_LIFETIME_SEC":  "900",
		"WAYGATE_DB_MAX_CONN_IDLE_SEC":      "120",
		"WAYGATE_DB_CONNECT_TIMEOUT_SEC":    "15",
		"WAYGATE_DB_AUTO_MIGRATE":           "false",
		"WAYGATE_ADMIN_LISTEN":              "10.250.0.10:9090",
		"WAYGATE_SUB_LISTEN":                "10.250.0.10:9091",
		"WAYGATE_SUB_BASE_URL":              "https://sub.example.com",
		"WAYGATE_SUB_PREFIX":                "env-secret-prefix",
		"WAYGATE_PROFILE_TITLE":             "Env Profile",
		"WAYGATE_PROFILE_UPDATE_HOURS":      "8",
		"WAYGATE_METRICS_INTERVAL_SEC":      "25",
		"WAYGATE_METRICS_RETENTION_DAYS":    "21",
		"WAYGATE_IP_CHECK_INTERVAL_SEC":     "90",
		"WAYGATE_AGENT_TIMEOUT_SEC":         "12",
		"WAYGATE_PROBE_URL":                 "https://probe.example.com/ip",
		"WAYGATE_SESSION_TTL_HOURS":         "12",
		"WAYGATE_SECURE_COOKIES":            "never",
		"WAYGATE_TRUST_PROXY_CLIENT":        "true",
		"WAYGATE_TELEGRAM_ENABLED":          "true",
		"WAYGATE_TELEGRAM_BOT_TOKEN_FILE":   tokenPath,
		"WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS": "111, -222, 333",
		"WAYGATE_TELEGRAM_API_BASE_URL":     "https://tg.example.com",
	}
	lookup := func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}

	cfg, err := LoadWithEnv(cfgPath, lookup)
	require.NoError(t, err, "LoadWithEnv with overrides")
	assert.Equal(t, envDataDir, cfg.DataDir)
	assert.Equal(t, testValidPostgresDSN, cfg.Database.URL())
	assert.Equal(t, 40, cfg.Database.MaxConns)
	assert.Equal(t, 5, cfg.Database.MinConns)
	assert.Equal(t, 900, cfg.Database.MaxConnLifetimeSec)
	assert.Equal(t, 120, cfg.Database.MaxConnIdleSec)
	assert.Equal(t, 15, cfg.Database.ConnectTimeoutSec)
	assert.False(t, cfg.Database.AutoMigrate)
	assert.Equal(t, filepath.Join(envDataDir, "master.key"), cfg.MasterKeyPath)
	assert.Equal(t, filepath.Join(envDataDir, "pki"), cfg.PKIDir)
	assert.Equal(t, "10.250.0.10:9090", cfg.AdminListen)
	assert.Equal(t, "10.250.0.10:9091", cfg.SubListen)
	assert.Equal(t, "https://sub.example.com", cfg.SubBaseURL)
	assert.Equal(t, "env-secret-prefix", cfg.SubPrefix)
	assert.Equal(t, "Env Profile", cfg.ProfileTitle)
	assert.Equal(t, 8, cfg.ProfileUpdateHours)
	assert.Equal(t, 25, cfg.MetricsIntervalSec)
	assert.Equal(t, 21, cfg.MetricsRetentionDays)
	assert.Equal(t, 90, cfg.IPCheckIntervalSec)
	assert.Equal(t, 12, cfg.AgentTimeoutSec)
	assert.Equal(t, 12, cfg.SessionTTLHours)
	assert.Equal(t, "never", cfg.SecureCookies)
	assert.True(t, cfg.TrustProxyClient)
	assert.True(t, cfg.Telegram.Enabled)
	require.Len(t, cfg.Telegram.AllowedChatIDs, 3)
	assert.Equal(t, int64(-222), cfg.Telegram.AllowedChatIDs[1])
	assert.Equal(t, "https://tg.example.com", cfg.Telegram.APIBaseURL)
	assert.Equal(t, "test-env-override-bot-token", cfg.Telegram.BotToken())

	// Verify env WAYGATE_TRUST_PROXY_CLIENT=false overrides JSON trust_proxy_client=true and formatting includes field.
	jsonTruePath := filepath.Join(dir, "trust-proxy-true.json")
	require.NoError(t, os.WriteFile(jsonTruePath, []byte(`{"trust_proxy_client": true}`), 0o600), "write trust-proxy-true.json")
	overrideFalse, err := LoadWithEnv(jsonTruePath, envWithTestDB(map[string]string{
		"WAYGATE_TRUST_PROXY_CLIENT": "false",
	}))
	require.NoError(t, err, "LoadWithEnv trust_proxy_client=false override")
	assert.False(t, overrideFalse.TrustProxyClient, "expected WAYGATE_TRUST_PROXY_CLIENT=false to override JSON true")
	assert.Contains(t, cfg.String(), "TrustProxyClient:true")

	var logBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("cfg", "config", cfg)
	assert.Contains(t, logBuf.String(), "trust_proxy_client=true")

	// Invalid env integer/bool/chat IDs fail closed.
	for key, badVal := range map[string]string{
		"WAYGATE_METRICS_INTERVAL_SEC":      "not-a-number",
		"WAYGATE_TRUST_PROXY_CLIENT":        "maybe",
		"WAYGATE_TELEGRAM_ENABLED":          "maybe",
		"WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS": "123,abc",
		"WAYGATE_TRUSTED_PROXIES":           "not-a-cidr",
		"WAYGATE_ADMIN_LISTEN":              "example.com:8090",
	} {
		_, err := LoadWithEnv("", envWithTestDB(map[string]string{key: badVal}))
		require.Errorf(t, err, "expected error for invalid %s=%q", key, badVal)
	}
}

func TestSubPageTemplateFileValidationAndLoading(t *testing.T) {
	dir := t.TempDir()

	// Empty SubPageTemplateFile succeeds and LoadSubPageTemplate returns empty.
	emptyCfg := defaultValidConfig()
	tpl, err := emptyCfg.LoadSubPageTemplate()
	require.NoError(t, err)
	assert.Empty(t, tpl)

	// Valid custom template file loads via JSON & WAYGATE_SUB_PAGE_TEMPLATE_FILE.
	validTpl := "<!DOCTYPE html><html><head><title>{{.Title}}</title></head><body>{{if .IsActive}}{{.SubscriptionURL}}{{else}}{{.InactiveNotice}}{{end}}</body></html>"
	tplPath := filepath.Join(dir, "sub-page.html")
	require.NoError(t, os.WriteFile(tplPath, []byte(validTpl), 0o600))

	cfg, err := LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SUB_PAGE_TEMPLATE_FILE": tplPath,
	}))
	require.NoError(t, err)
	assert.Equal(t, tplPath, cfg.SubPageTemplateFile)
	loaded, err := cfg.LoadSubPageTemplate()
	require.NoError(t, err)
	assert.Equal(t, validTpl, loaded)

	// Symlink template file rejected fail-closed.
	symPath := filepath.Join(dir, "sym-sub-page.html")
	require.NoError(t, os.Symlink(tplPath, symPath))
	symCfg := defaultValidConfig()
	symCfg.SubPageTemplateFile = symPath
	require.ErrorIs(t, symCfg.Validate(), ErrSymlink)

	// Oversized template file (> 256 KiB) rejected fail-closed.
	hugePath := filepath.Join(dir, "huge-sub-page.html")
	require.NoError(t, os.WriteFile(hugePath, bytes.Repeat([]byte("a"), int(MaxSubPageTemplateBytes)+1), 0o600))
	hugeCfg := defaultValidConfig()
	hugeCfg.SubPageTemplateFile = hugePath
	require.ErrorIs(t, hugeCfg.Validate(), ErrFileTooLarge)

	// Invalid Go html/template rejected fail-closed.
	badTplPath := filepath.Join(dir, "bad-sub-page.html")
	require.NoError(t, os.WriteFile(badTplPath, []byte("<html>{{.UnknownField}}</html>"), 0o600))
	badTplCfg := defaultValidConfig()
	badTplCfg.SubPageTemplateFile = badTplPath
	require.ErrorIs(t, badTplCfg.Validate(), ErrInvalidConfig)

	// Control characters / NUL in path rejected fail-closed.
	for _, badPath := range []string{"/tmp/bad\x00.html", "/tmp/bad\n.html", " /tmp/leadingspace.html"} {
		c := defaultValidConfig()
		c.SubPageTemplateFile = badPath
		require.ErrorIs(t, c.Validate(), ErrInvalidConfig)
	}
}

func TestSecurityWebhookConfigValidationAndRedaction(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o700))

	// 1. Default config has security_webhook disabled with rate_limit_per_min = 30.
	def := defaultValidConfig()
	assert.False(t, def.SecurityWebhook.Enabled)
	assert.Equal(t, DefaultSecurityWebhookRateLimitPerMin, def.SecurityWebhook.RateLimitPerMin)
	assert.Empty(t, def.SecurityWebhook.Secret())
	require.NoError(t, def.Validate())

	// Even if secret was set while disabled, Validate clears it.
	disabledWithInline := defaultValidConfig()
	disabledWithInline.SecurityWebhook.SetSecret("super-secret-value-123456")
	require.NoError(t, disabledWithInline.Validate())
	assert.Empty(t, disabledWithInline.SecurityWebhook.Secret())

	// 2. Enabled with neither secret_file nor inline secret fails.
	cNoSecret := defaultValidConfig()
	cNoSecret.SecurityWebhook.Enabled = true
	require.ErrorIs(t, cNoSecret.Validate(), ErrInvalidConfig)

	// 3. Valid secret_file with mode 0600 passes, caches secret, and redacts everywhere.
	const testSecret = "whsec-test-value-at-least-16-bytes!"
	secretPath := filepath.Join(dir, "webhook.secret")
	require.NoError(t, os.WriteFile(secretPath, []byte(testSecret+"\n"), 0o600))

	jsonCfgPath := filepath.Join(dir, "waygated.json")
	require.NoError(t, os.WriteFile(jsonCfgPath, []byte(fmt.Sprintf(`{
		"security_webhook": {
			"enabled": true,
			"secret_file": %q,
			"rate_limit_per_min": 60
		}
	}`, secretPath)), 0o600))

	cfg, err := LoadWithEnv(jsonCfgPath, envWithTestDB(nil))
	require.NoError(t, err)
	assert.True(t, cfg.SecurityWebhook.Enabled)
	assert.Equal(t, 60, cfg.SecurityWebhook.RateLimitPerMin)
	assert.Equal(t, testSecret, cfg.SecurityWebhook.Secret())

	// Validate() must remain idempotent after LoadWithEnv (and on struct value copies as NewApp uses).
	require.NoError(t, cfg.Validate())
	cfgCopy := *cfg
	require.NoError(t, cfgCopy.Validate())
	assert.Equal(t, testSecret, cfgCopy.SecurityWebhook.Secret())

	// Calling SetSecret on a secret_file-loaded config must fail mutual-exclusivity check on Validate().
	cfgWithInline := *cfg
	cfgWithInline.SecurityWebhook.SetSecret("another-inline-secret-value")
	require.ErrorIs(t, cfgWithInline.Validate(), ErrInvalidConfig)

	// Clearing SecretFile after LoadWithEnv must discard stale file-loaded secret instead of treating it as inline.
	cfgClearedFile := *cfg
	cfgClearedFile.SecurityWebhook.SecretFile = ""
	require.ErrorIs(t, cfgClearedFile.Validate(), ErrInvalidConfig)
	assert.Empty(t, cfgClearedFile.SecurityWebhook.Secret())

	// Simultaneous JSON secret_file + WAYGATE_SECURITY_WEBHOOK_SECRET env override must fail.
	_, err = LoadWithEnv(jsonCfgPath, envWithTestDB(map[string]string{
		"WAYGATE_SECURITY_WEBHOOK_SECRET": "env-inline-webhook-secret",
	}))
	require.ErrorIs(t, err, ErrInvalidConfig)

	// JSON marshaling must never emit the secret.
	encoded, err := json.Marshal(cfg)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), testSecret)

	// String(), GoString(), and slog LogValue() must redact the secret.
	assert.NotContains(t, cfg.String(), testSecret)
	assert.NotContains(t, fmt.Sprintf("%#v", cfg), testSecret)
	assert.Contains(t, cfg.SecurityWebhook.String(), redactedValue)
	var logBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("cfg", "config", cfg)
	assert.NotContains(t, logBuf.String(), testSecret)
	assert.Contains(t, logBuf.String(), "security_webhook.secret="+redactedValue)

	// 4. Reject mode > 0600 on secret_file.
	loosePath := filepath.Join(dir, "loose.secret")
	require.NoError(t, os.WriteFile(loosePath, []byte(testSecret), 0o644))
	cLoose := defaultValidConfig()
	cLoose.SecurityWebhook.Enabled = true
	cLoose.SecurityWebhook.SecretFile = loosePath
	require.ErrorIs(t, cLoose.Validate(), ErrInsecurePermissions)

	// 5. Reject symlink secret_file.
	linkPath := filepath.Join(dir, "link.secret")
	require.NoError(t, os.Symlink(secretPath, linkPath))
	cLink := defaultValidConfig()
	cLink.SecurityWebhook.Enabled = true
	cLink.SecurityWebhook.SecretFile = linkPath
	require.ErrorIs(t, cLink.Validate(), ErrSymlink)

	// 6. Reject mutually exclusive secret_file + inline secret.
	cBoth := defaultValidConfig()
	cBoth.SecurityWebhook.Enabled = true
	cBoth.SecurityWebhook.SecretFile = secretPath
	cBoth.SecurityWebhook.SetSecret(testSecret)
	require.ErrorIs(t, cBoth.Validate(), ErrInvalidConfig)

	// 7. Reject short (< 16 bytes), oversized (> 512 bytes), or whitespace/non-ASCII secret without leaking it.
	for _, badSecret := range []string{
		"short-secret",
		"has space in secret value",
		"has\ttab\tin\tsecret",
		"non-ascii-\xc3\xa9-secret-value",
		strings.Repeat("a", MaxSecurityWebhookSecretBytes+1),
	} {
		badFile := filepath.Join(dir, "bad.secret")
		require.NoError(t, os.WriteFile(badFile, []byte(badSecret), 0o600))
		cBad := defaultValidConfig()
		cBad.SecurityWebhook.Enabled = true
		cBad.SecurityWebhook.SecretFile = badFile
		err := cBad.Validate()
		require.ErrorIs(t, err, ErrInvalidConfig)
		assert.NotContains(t, err.Error(), badSecret)
	}

	// 8. Rate limit bounds [1, 600].
	for _, badRL := range []int{0, -1, 601} {
		cRL := defaultValidConfig()
		cRL.SecurityWebhook.RateLimitPerMin = badRL
		require.ErrorIs(t, cRL.Validate(), ErrInvalidConfig)
	}

	// 9. Reject unknown fields inside security_webhook JSON.
	badJSONPath := filepath.Join(dir, "bad-unknown.json")
	require.NoError(t, os.WriteFile(badJSONPath, []byte(`{"security_webhook":{"enabled":false,"extra_field":1}}`), 0o600))
	_, err = LoadWithEnv(badJSONPath, envWithTestDB(nil))
	require.ErrorIs(t, err, ErrInvalidConfig)

	// 10. WAYGATE_SECURITY_WEBHOOK_* environment overrides.
	envSecret := "env-webhook-secret-value-12345"
	envCfg, err := LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SECURITY_WEBHOOK_ENABLED":            "true",
		"WAYGATE_SECURITY_WEBHOOK_SECRET":             envSecret,
		"WAYGATE_SECURITY_WEBHOOK_RATE_LIMIT_PER_MIN": "120",
	}))
	require.NoError(t, err)
	assert.True(t, envCfg.SecurityWebhook.Enabled)
	assert.Equal(t, envSecret, envCfg.SecurityWebhook.Secret())
	assert.Equal(t, 120, envCfg.SecurityWebhook.RateLimitPerMin)
	assert.NotContains(t, envCfg.String(), envSecret)

	// Invalid env bool / int rejected.
	_, err = LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SECURITY_WEBHOOK_ENABLED": "not-a-bool",
	}))
	require.ErrorIs(t, err, ErrInvalidConfig)

	_, err = LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SECURITY_WEBHOOK_RATE_LIMIT_PER_MIN": "abc",
	}))
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestSubMirrorURLsAndTrustedProxiesConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "mirrors.json")
	raw := `{
		"sub_base_url": "https://Sub.Example.com/",
		"sub_mirror_urls": ["https://Sub-RU.Example.com/", "https://sub-eu.example.com:8443/"],
		"trust_proxy_client": true,
		"trusted_proxies": ["127.0.0.0/8", "::1/128", "10.250.0.0/24"]
	}`
	require.NoError(t, os.WriteFile(cfgPath, []byte(raw), 0o600))

	cfg, err := LoadWithEnv(cfgPath, envWithTestDB(nil))
	require.NoError(t, err)
	assert.Equal(t, "https://sub.example.com", cfg.SubBaseURL)
	assert.Equal(t, []string{"https://sub-ru.example.com", "https://sub-eu.example.com:8443"}, cfg.SubMirrorURLs)
	assert.Equal(t, []string{"127.0.0.0/8", "::1/128", "10.250.0.0/24"}, cfg.TrustedProxies)
	prefixes, err := cfg.ParsedTrustedProxies()
	require.NoError(t, err)
	assert.Len(t, prefixes, 3)
	assert.Contains(t, cfg.String(), "sub-ru.example.com")
	assert.Contains(t, cfg.String(), "10.250.0.0/24")

	// Env overrides for WAYGATE_SUB_MIRROR_URLS and WAYGATE_TRUSTED_PROXIES.
	envCfg, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_SUB_MIRROR_URLS": "https://m1.example.com/, https://m2.example.com",
		"WAYGATE_TRUSTED_PROXIES": "10.250.0.0/24,fd00:db8::/48",
	}))
	require.NoError(t, err)
	assert.Equal(t, []string{"https://m1.example.com", "https://m2.example.com"}, envCfg.SubMirrorURLs)
	assert.Equal(t, []string{"10.250.0.0/24", "fd00:db8::/48"}, envCfg.TrustedProxies)

	// Empty env string clears both lists explicitly.
	clearedCfg, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_SUB_MIRROR_URLS": "",
		"WAYGATE_TRUSTED_PROXIES": "",
	}))
	require.NoError(t, err)
	assert.Empty(t, clearedCfg.SubMirrorURLs)
	assert.Empty(t, clearedCfg.TrustedProxies)
	clearedPfx, err := clearedCfg.ParsedTrustedProxies()
	require.NoError(t, err)
	assert.NotNil(t, clearedPfx)
	assert.Empty(t, clearedPfx)

	// Invalid sub_mirror_urls rejected fail-closed.
	for _, badMirrors := range [][]string{
		{"http://sub-ru.example.com"},
		{"https://sub-ru.example.com/sub"},
		{"https://127.0.0.1"},
		{"https://10.250.0.2"},
		{"https://sub.example.com"},
		{"https://sub.example.com:443"},
		{"https://m1.example.com", "https://M1.example.com/"},
		{"https://m1.example.com", "https://m1.example.com:443"},
		{""},
	} {
		c := defaultValidConfig()
		c.SubBaseURL = "https://sub.example.com"
		c.SubMirrorURLs = badMirrors
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "bad mirrors %v", badMirrors)
	}

	// Default :443 port canonicalizes to bare HTTPS origin.
	cPort443 := defaultValidConfig()
	cPort443.SubBaseURL = "https://sub.example.com:443/"
	cPort443.SubMirrorURLs = []string{"https://sub-ru.example.com:443/"}
	require.NoError(t, cPort443.Validate())
	assert.Equal(t, "https://sub.example.com", cPort443.SubBaseURL)
	assert.Equal(t, []string{"https://sub-ru.example.com"}, cPort443.SubMirrorURLs)

	// Exceeding MaxSubMirrorURLs rejected fail-closed.
	tooMany := make([]string, MaxSubMirrorURLs+1)
	for i := range tooMany {
		tooMany[i] = "https://m" + string(rune('a'+i)) + ".example.com"
	}
	cTooMany := defaultValidConfig()
	cTooMany.SubMirrorURLs = tooMany
	require.ErrorIs(t, cTooMany.Validate(), ErrInvalidConfig)

	// Invalid trusted_proxies rejected fail-closed.
	for _, badCIDRs := range [][]string{
		{"10.250.0.1"},
		{"not-a-cidr"},
		{" 10.250.0.0/24"},
		{"::ffff:10.250.0.0/120"},
		{"fe80::1%eth0/64"},
	} {
		c := defaultValidConfig()
		c.TrustedProxies = badCIDRs
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "bad trusted_proxies %v", badCIDRs)
	}
}

func TestAgentTunnelConfigValidationAndEnv(t *testing.T) {
	dir := t.TempDir()

	// Valid JSON with agent_tunnel_listen + agent_tunnel_public_url (tls:// and wss://).
	for _, tc := range []struct {
		name      string
		listen    string
		publicURL string
		wantURL   string
	}{
		{"tls_fqdn", "0.0.0.0:9443", "tls://tunnel.example.com:9443/", "tls://tunnel.example.com:9443"},
		{"tls_ip", "198.51.100.10:9443", "tls://198.51.100.10:9443", "tls://198.51.100.10:9443"},
		{"wss_fqdn_path", "127.0.0.1:9443", "wss://tunnel.example.com/agent/tunnel/", "wss://tunnel.example.com/agent/tunnel"},
		{"wss_port", "[::1]:9443", "wss://tunnel.example.com:8443/agent/tunnel", "wss://tunnel.example.com:8443/agent/tunnel"},
		{"listen_without_public_url", "0.0.0.0:9443", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := defaultValidConfig()
			c.AgentTunnelListen = tc.listen
			c.AgentTunnelPublicURL = tc.publicURL
			require.NoError(t, c.Validate())
			assert.Equal(t, tc.wantURL, c.AgentTunnelPublicURL)
		})
	}

	// Env overrides for WAYGATE_AGENT_TUNNEL_LISTEN and WAYGATE_AGENT_TUNNEL_PUBLIC_URL.
	cfgPath := filepath.Join(dir, "tunnel.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
		"agent_tunnel_listen": "127.0.0.1:9443",
		"agent_tunnel_public_url": "tls://old.example.com:9443"
	}`), 0o600))
	envCfg, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_AGENT_TUNNEL_LISTEN":     "0.0.0.0:9444",
		"WAYGATE_AGENT_TUNNEL_PUBLIC_URL": "wss://new.example.com/agent/tunnel",
	}))
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0:9444", envCfg.AgentTunnelListen)
	assert.Equal(t, "wss://new.example.com/agent/tunnel", envCfg.AgentTunnelPublicURL)
	assert.Contains(t, envCfg.String(), `AgentTunnelListen:"0.0.0.0:9444"`)

	// Listener collisions with admin_listen and sub_listen fail closed.
	for _, collide := range []struct {
		admin  string
		sub    string
		tunnel string
	}{
		{"127.0.0.1:8090", "127.0.0.1:8091", "127.0.0.1:8090"},
		{"127.0.0.1:8090", "127.0.0.1:8091", "0.0.0.0:8090"},
		{"127.0.0.1:8090", "127.0.0.1:8091", "127.0.0.1:8091"},
		{"127.0.0.1:8090", "127.0.0.1:8091", ":8091"},
	} {
		c := defaultValidConfig()
		c.AdminListen = collide.admin
		c.SubListen = collide.sub
		c.AgentTunnelListen = collide.tunnel
		require.ErrorIsf(t, c.Validate(), ErrInvalidListenAddr, "collision (%s, %s, %s)", collide.admin, collide.sub, collide.tunnel)
	}

	// Malformed agent_tunnel_listen fails closed.
	for _, badListen := range []string{"example.com:9443", "169.254.169.254:9443", "127.0.0.1:0"} {
		c := defaultValidConfig()
		c.AgentTunnelListen = badListen
		require.ErrorIsf(t, c.Validate(), ErrInvalidListenAddr, "bad AgentTunnelListen=%q", badListen)
	}

	// Invalid agent_tunnel_public_url values fail closed.
	for _, badURL := range []string{
		"http://tunnel.example.com:9443",
		"https://tunnel.example.com:9443",
		"ws://tunnel.example.com/agent/tunnel",
		"tls://tunnel.example.com",
		"tls://tunnel.example.com:9443/extra",
		"tls://user:pass@tunnel.example.com:9443",
		"wss://tunnel.example.com/agent/tunnel?token=secret",
		"wss://tunnel.example.com/agent/../secret",
		"tls://0.0.0.0:9443",
		"tls://169.254.169.254:9443",
		"tls://localhost:9443",
		" tls://tunnel.example.com:9443",
	} {
		c := defaultValidConfig()
		c.AgentTunnelListen = "0.0.0.0:9443"
		c.AgentTunnelPublicURL = badURL
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "bad AgentTunnelPublicURL=%q", badURL)
	}
}

func TestLegacyRemovedConfigFieldsIgnoredOnDecode(t *testing.T) {
	dir := t.TempDir()
	noEnv := func(string) (string, bool) { return "", false }

	// Existing waygated.json files containing removed providers_dir and telegram.allow_mutations
	// must continue booting cleanly after upgrade without enabling removed features.
	legacyCfgPath := filepath.Join(dir, "waygated-legacy.json")
	legacyJSON := `{
		"data_dir": "/var/lib/waygate",
		"database": {
			"url": "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable"
		},
		"providers_dir": "/var/lib/waygate/providers",
		"telegram": {
			"enabled": false,
			"allow_mutations": true
		}
	}`
	require.NoError(t, os.WriteFile(legacyCfgPath, []byte(legacyJSON), 0o600))

	cfg, err := LoadWithEnv(legacyCfgPath, noEnv)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate", cfg.DataDir)
	assert.False(t, cfg.Telegram.Enabled)

	// DisallowUnknownFields remains enforced for genuinely unknown keys.
	unknownCfgPath := filepath.Join(dir, "waygated-unknown.json")
	unknownJSON := `{
		"database": {
			"url": "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable"
		},
		"providers_dir": "/var/lib/waygate/providers",
		"unknown_key": true
	}`
	require.NoError(t, os.WriteFile(unknownCfgPath, []byte(unknownJSON), 0o600))
	_, err = LoadWithEnv(unknownCfgPath, noEnv)
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestCryptoStrictV2ConfigAndEnv(t *testing.T) {
	dir := t.TempDir()
	noEnv := func(string) (string, bool) { return "", false }

	cfg := Default()
	assert.False(t, cfg.Crypto.StrictV2)

	cfgPath := filepath.Join(dir, "crypto-strict.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
		"database": {
			"url": "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable"
		},
		"crypto": {
			"strict_v2": true
		}
	}`), 0o600))

	loaded, err := LoadWithEnv(cfgPath, noEnv)
	require.NoError(t, err)
	assert.True(t, loaded.Crypto.StrictV2)
	assert.True(t, loaded.Crypto.StrictV2Explicit)
	assert.Contains(t, loaded.String(), "Crypto:CryptoConfig{StrictV2:true}")

	explicitFalsePath := filepath.Join(dir, "crypto-strict-false.json")
	require.NoError(t, os.WriteFile(explicitFalsePath, []byte(`{
		"database": {
			"url": "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable"
		},
		"crypto": {
			"strict_v2": false
		}
	}`), 0o600))
	loadedFalse, err := LoadWithEnv(explicitFalsePath, noEnv)
	require.NoError(t, err)
	assert.False(t, loadedFalse.Crypto.StrictV2)
	assert.True(t, loadedFalse.Crypto.StrictV2Explicit)

	omittedPath := filepath.Join(dir, "crypto-omitted.json")
	require.NoError(t, os.WriteFile(omittedPath, []byte(`{
		"database": {
			"url": "postgres://waygate:waygate@127.0.0.1:5432/waygate?sslmode=disable"
		},
		"crypto": {}
	}`), 0o600))
	loadedOmitted, err := LoadWithEnv(omittedPath, noEnv)
	require.NoError(t, err)
	assert.False(t, loadedOmitted.Crypto.StrictV2)
	assert.False(t, loadedOmitted.Crypto.StrictV2Explicit)

	overridden, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_CRYPTO_STRICT_V2": "false",
	}))
	require.NoError(t, err)
	assert.False(t, overridden.Crypto.StrictV2)
	assert.True(t, overridden.Crypto.StrictV2Explicit)

	_, err = LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_CRYPTO_STRICT_V2": "not-a-bool",
	}))
	require.ErrorIs(t, err, ErrInvalidConfig)
}

func TestAllowedCustomAPIOriginsConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "custom-origins.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
		"allowed_custom_api_origins": [
			"https://TG-Proxy.Example.com:443/",
			"https://cf-proxy.example.com:8443"
		]
	}`), 0o600))

	cfg, err := LoadWithEnv(cfgPath, envWithTestDB(nil))
	require.NoError(t, err)
	assert.Equal(t, []string{
		"https://tg-proxy.example.com",
		"https://cf-proxy.example.com:8443",
	}, cfg.AllowedCustomAPIOrigins)
	assert.Contains(t, cfg.String(), "https://tg-proxy.example.com")

	// Env override and explicit clear.
	envCfg, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_ALLOWED_CUSTOM_API_ORIGINS": "https://proxy1.example.com/, https://proxy2.example.com:9443",
	}))
	require.NoError(t, err)
	assert.Equal(t, []string{"https://proxy1.example.com", "https://proxy2.example.com:9443"}, envCfg.AllowedCustomAPIOrigins)

	clearedCfg, err := LoadWithEnv(cfgPath, envWithTestDB(map[string]string{
		"WAYGATE_ALLOWED_CUSTOM_API_ORIGINS": "",
	}))
	require.NoError(t, err)
	assert.Empty(t, clearedCfg.AllowedCustomAPIOrigins)

	// ExtractHTTPSOrigin preserves canonical origin from full API base URLs.
	origin, err := ExtractHTTPSOrigin("https://API.Cloudflare.com:443/client/v4")
	require.NoError(t, err)
	assert.Equal(t, "https://api.cloudflare.com", origin)

	// IPv6 literals are canonicalized to RFC 5952 compressed form and deduplicated across spellings.
	ipv6WithPort, err := NormalizeHTTPSOrigin("https://[2001:db8:0:0::1]:8443/")
	require.NoError(t, err)
	assert.Equal(t, "https://[2001:db8::1]:8443", ipv6WithPort)

	ipv6DefaultPort, err := NormalizeHTTPSOrigin("https://[2001:0db8:0000:0000:0000:0000:0000:0001]:443/")
	require.NoError(t, err)
	assert.Equal(t, "https://[2001:db8::1]", ipv6DefaultPort)

	ipv6Extracted, err := ExtractHTTPSOrigin("https://[2001:db8:0:0::1]/client/v4")
	require.NoError(t, err)
	assert.Equal(t, "https://[2001:db8::1]", ipv6Extracted)

	// Invalid entries rejected fail-closed.
	for _, bad := range [][]string{
		{"http://proxy.example.com"},
		{"https://proxy.example.com/path"},
		{"https://127.0.0.1"},
		{"https://10.250.0.1"},
		{"https://169.254.169.254"},
		{"https://user:pass@proxy.example.com"},
		{"https://proxy.example.com?foo=bar"},
		{"https://proxy.example.com", "https://PROXY.example.com:443/"},
		{"https://[2001:db8:0:0::1]:8443", "https://[2001:db8::1]:8443"},
		{"https://[2001:db8:0:0::1]", "https://[2001:db8::1]:443"},
		{""},
	} {
		c := defaultValidConfig()
		c.AllowedCustomAPIOrigins = bad
		require.ErrorIsf(t, c.Validate(), ErrInvalidConfig, "bad origins %v", bad)
	}

	tooMany := make([]string, MaxAllowedCustomAPIOrigins+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("https://p%d.example.com", i)
	}
	cTooMany := defaultValidConfig()
	cTooMany.AllowedCustomAPIOrigins = tooMany
	require.ErrorIs(t, cTooMany.Validate(), ErrInvalidConfig)
}

func TestSessionMaxTTLHoursValidationAndEnv(t *testing.T) {
	cfg := defaultValidConfig()
	assert.Equal(t, DefaultSessionMaxTTLHours, cfg.SessionMaxTTLHours)
	assert.Equal(t, time.Duration(DefaultSessionMaxTTLHours)*time.Hour, cfg.SessionMaxTTL())

	// Env override sets both idle and absolute max TTL.
	loaded, err := LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SESSION_TTL_HOURS":     "12",
		"WAYGATE_SESSION_MAX_TTL_HOURS": "72",
	}))
	require.NoError(t, err)
	assert.Equal(t, 12*time.Hour, loaded.SessionTTL())
	assert.Equal(t, 72*time.Hour, loaded.SessionMaxTTL())

	// Explicit session_max_ttl_hours smaller than session_ttl_hours fails closed.
	_, err = LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SESSION_TTL_HOURS":     "48",
		"WAYGATE_SESSION_MAX_TTL_HOURS": "24",
	}))
	require.ErrorIs(t, err, ErrInvalidConfig)

	// Legacy configs that raise session_ttl_hours above default 168h without setting session_max_ttl_hours auto-clamp.
	clamped, err := LoadWithEnv("", envWithTestDB(map[string]string{
		"WAYGATE_SESSION_TTL_HOURS": "240",
	}))
	require.NoError(t, err)
	assert.Equal(t, 240*time.Hour, clamped.SessionTTL())
	assert.Equal(t, 240*time.Hour, clamped.SessionMaxTTL())

	// Out-of-range session_max_ttl_hours fails closed.
	bad := defaultValidConfig()
	bad.SessionMaxTTLHours = MaxSessionMaxTTLHours + 1
	require.ErrorIs(t, bad.Validate(), ErrInvalidConfig)

	badZero := defaultValidConfig()
	badZero.SessionMaxTTLHours = 0
	require.ErrorIs(t, badZero.Validate(), ErrInvalidConfig)
}
