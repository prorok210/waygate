package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultConfigValid(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() failed: %v", err)
	}

	if cfg.DataDir != DefaultDataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, DefaultDataDir)
	}
	if cfg.DBPath != filepath.Join(DefaultDataDir, "waygate.db") {
		t.Fatalf("DBPath = %q", cfg.DBPath)
	}
	if cfg.MasterKeyPath != filepath.Join(DefaultDataDir, "master.key") {
		t.Fatalf("MasterKeyPath = %q", cfg.MasterKeyPath)
	}
	if cfg.PKIDir != filepath.Join(DefaultDataDir, "pki") {
		t.Fatalf("PKIDir = %q", cfg.PKIDir)
	}
	if cfg.AdminListen != "127.0.0.1:8090" || cfg.SubListen != "127.0.0.1:8091" {
		t.Fatalf("unexpected listen defaults: admin=%q sub=%q", cfg.AdminListen, cfg.SubListen)
	}
	if cfg.MetricsInterval() != 15*time.Second || cfg.MetricsRetention() != 14*24*time.Hour {
		t.Fatalf("unexpected metrics durations: interval=%v retention=%v", cfg.MetricsInterval(), cfg.MetricsRetention())
	}
	if cfg.IPCheckInterval() != 60*time.Second || cfg.AgentTimeout() != 15*time.Second || cfg.SessionTTL() != 24*time.Hour {
		t.Fatalf("unexpected durations: ip=%v agent=%v sess=%v", cfg.IPCheckInterval(), cfg.AgentTimeout(), cfg.SessionTTL())
	}
	if cfg.ProbeURL != "https://api.ipify.org" || cfg.SecureCookies != "auto" || cfg.TrustProxyClient {
		t.Fatalf("unexpected defaults: probe=%q cookies=%q trustProxy=%v", cfg.ProbeURL, cfg.SecureCookies, cfg.TrustProxyClient)
	}
	if cfg.DefaultRelayLabel != "Relay" || cfg.DefaultExitLabel != "Exit" {
		t.Fatalf("unexpected labels: relay=%q exit=%q", cfg.DefaultRelayLabel, cfg.DefaultExitLabel)
	}
	if cfg.Telegram.Enabled || cfg.Telegram.APIBaseURL != "https://api.telegram.org" || cfg.Telegram.BotToken() != "" {
		t.Fatalf("unexpected telegram defaults: %+v", cfg.Telegram)
	}

	// Load with empty path and empty env returns valid defaults.
	loaded, err := LoadWithEnv("", func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("LoadWithEnv empty failed: %v", err)
	}
	if loaded.AdminListen != DefaultAdminListen || loaded.SubListen != DefaultSubListen {
		t.Fatalf("unexpected loaded defaults: %+v", loaded)
	}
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
		"trust_proxy_client": true,
		"default_relay_label": "Entry",
		"default_exit_label": "Egress"
	}`, customDataDir)
	if err := os.WriteFile(validPath, []byte(validJSON), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadWithEnv(validPath, noEnv)
	if err != nil {
		t.Fatalf("LoadWithEnv valid JSON failed: %v", err)
	}
	if cfg.DBPath != filepath.Join(customDataDir, "waygate.db") {
		t.Fatalf("expected derived DBPath under custom data_dir, got %q", cfg.DBPath)
	}
	if cfg.MasterKeyPath != filepath.Join(customDataDir, "master.key") {
		t.Fatalf("expected derived MasterKeyPath, got %q", cfg.MasterKeyPath)
	}
	if cfg.PKIDir != filepath.Join(customDataDir, "pki") {
		t.Fatalf("expected derived PKIDir, got %q", cfg.PKIDir)
	}
	if cfg.SubBaseURL != "https://sub.example.com" {
		t.Fatalf("expected trimmed SubBaseURL, got %q", cfg.SubBaseURL)
	}
	if cfg.DefaultRelayLabel != "Entry" || cfg.DefaultExitLabel != "Egress" || !cfg.TrustProxyClient {
		t.Fatalf("unexpected custom labels/proxy: %q / %q / trustProxy=%v", cfg.DefaultRelayLabel, cfg.DefaultExitLabel, cfg.TrustProxyClient)
	}

	// Unknown top-level field rejected.
	badUnknown := filepath.Join(dir, "unknown.json")
	if err := os.WriteFile(badUnknown, []byte(`{"unknown_option": true}`), 0o600); err != nil {
		t.Fatalf("write unknown.json: %v", err)
	}
	if _, err := LoadWithEnv(badUnknown, noEnv); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown field, got %v", err)
	}

	// Unknown nested telegram field rejected.
	badNested := filepath.Join(dir, "unknown-tg.json")
	if err := os.WriteFile(badNested, []byte(`{"telegram": {"bot_token": "inline-secret"}}`), 0o600); err != nil {
		t.Fatalf("write unknown-tg.json: %v", err)
	}
	if _, err := LoadWithEnv(badNested, noEnv); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown nested field, got %v", err)
	}

	// Trailing data, empty, null, array rejected.
	for name, body := range map[string]string{
		"trailing": `{}{}`,
		"empty":    `   `,
		"null":     `null`,
		"array":    `[]`,
	} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		if _, err := LoadWithEnv(p, noEnv); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("case %s: expected ErrInvalidConfig, got %v", name, err)
		}
	}

	// Oversized config file (> 1 MiB) rejected.
	oversized := filepath.Join(dir, "huge.json")
	hugePayload := bytes.Repeat([]byte(" "), int(MaxConfigFileBytes)+2)
	if err := os.WriteFile(oversized, hugePayload, 0o600); err != nil {
		t.Fatalf("write huge.json: %v", err)
	}
	if _, err := LoadWithEnv(oversized, noEnv); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge for >1MiB config, got %v", err)
	}
}

func TestSymlinkAndBotTokenPermissionEnforcement(t *testing.T) {
	dir := t.TempDir()
	noEnv := func(string) (string, bool) { return "", false }

	// 1. Symlink config file rejected.
	realCfg := filepath.Join(dir, "real-config.json")
	if err := os.WriteFile(realCfg, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write real-config: %v", err)
	}
	symCfg := filepath.Join(dir, "sym-config.json")
	if err := os.Symlink(realCfg, symCfg); err != nil {
		t.Fatalf("symlink config: %v", err)
	}
	if _, err := LoadWithEnv(symCfg, noEnv); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink for symlink config file, got %v", err)
	}

	// 2. Symlink parent dir for config file rejected.
	realSubDir := filepath.Join(dir, "realdir")
	if err := os.Mkdir(realSubDir, 0o700); err != nil {
		t.Fatalf("mkdir realdir: %v", err)
	}
	nestedCfg := filepath.Join(realSubDir, "config.json")
	if err := os.WriteFile(nestedCfg, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write nested config: %v", err)
	}
	symDir := filepath.Join(dir, "symdir")
	if err := os.Symlink(realSubDir, symDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	if _, err := LoadWithEnv(filepath.Join(symDir, "config.json"), noEnv); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink for symlink parent dir, got %v", err)
	}

	// 3. Valid 0600 bot token file succeeds and is redacted in String/GoString/LogValue.
	secretToken := "test-bot-token-not-real-value"
	tokenPath := filepath.Join(dir, "tg.token")
	if err := os.WriteFile(tokenPath, []byte(secretToken+"\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	cfg := Default()
	cfg.SubPrefix = "super-secret-sub-prefix"
	cfg.Telegram.Enabled = true
	cfg.Telegram.BotTokenFile = tokenPath
	cfg.Telegram.AllowedChatIDs = []int64{10001, -1001234567890}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate with valid 0600 bot token failed: %v", err)
	}
	if cfg.Telegram.BotToken() != secretToken {
		t.Fatalf("BotToken mismatch: got len=%d want len=%d", len(cfg.Telegram.BotToken()), len(secretToken))
	}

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
		if strings.Contains(out, secretToken) {
			t.Fatalf("output[%d] leaked bot token: %s", i, out)
		}
		if i < 3 && strings.Contains(out, cfg.SubPrefix) {
			t.Fatalf("output[%d] leaked sub_prefix: %s", i, out)
		}
	}

	// 4. Mode 0400 bot token file is allowed (<= 0600).
	token0400 := filepath.Join(dir, "tg-0400.token")
	if err := os.WriteFile(token0400, []byte(secretToken), 0o400); err != nil {
		t.Fatalf("write 0400 token: %v", err)
	}
	cfg0400 := Default()
	cfg0400.Telegram.Enabled = true
	cfg0400.Telegram.BotTokenFile = token0400
	cfg0400.Telegram.AllowedChatIDs = []int64{42}
	if err := cfg0400.Validate(); err != nil {
		t.Fatalf("expected 0400 token file to be accepted, got %v", err)
	}

	// 5. Overly permissive modes (0644, 0640, 0660, 0700) strictly rejected.
	for _, perm := range []os.FileMode{0o644, 0o640, 0o660, 0o700} {
		badPermPath := filepath.Join(dir, fmt.Sprintf("tg-%04o.token", perm))
		if err := os.WriteFile(badPermPath, []byte(secretToken), 0o600); err != nil {
			t.Fatalf("write token: %v", err)
		}
		if err := os.Chmod(badPermPath, perm); err != nil {
			t.Fatalf("chmod %04o: %v", perm, err)
		}
		c := Default()
		c.Telegram.Enabled = true
		c.Telegram.BotTokenFile = badPermPath
		c.Telegram.AllowedChatIDs = []int64{42}
		err := c.Validate()
		if !errors.Is(err, ErrInsecurePermissions) {
			t.Fatalf("mode %04o: expected ErrInsecurePermissions, got %v", perm, err)
		}
		if strings.Contains(err.Error(), secretToken) {
			t.Fatalf("error leaked token: %v", err)
		}
	}

	// 6. Symlink bot token file rejected.
	symToken := filepath.Join(dir, "sym-tg.token")
	if err := os.Symlink(tokenPath, symToken); err != nil {
		t.Fatalf("symlink token: %v", err)
	}
	cSym := Default()
	cSym.Telegram.Enabled = true
	cSym.Telegram.BotTokenFile = symToken
	cSym.Telegram.AllowedChatIDs = []int64{42}
	if err := cSym.Validate(); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink for symlink bot token file, got %v", err)
	}

	// 7. Malformed bot token content must not leak token value in error.
	badTokenVal := "test-bad/token?secret"
	badTokenFile := filepath.Join(dir, "bad-token.txt")
	if err := os.WriteFile(badTokenFile, []byte(badTokenVal), 0o600); err != nil {
		t.Fatalf("write bad token: %v", err)
	}
	cBad := Default()
	cBad.Telegram.Enabled = true
	cBad.Telegram.BotTokenFile = badTokenFile
	cBad.Telegram.AllowedChatIDs = []int64{42}
	err := cBad.Validate()
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for bad token content, got %v", err)
	}
	if strings.Contains(err.Error(), badTokenVal) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("validation error leaked token content: %v", err)
	}

	// 8. Telegram enabled without bot_token_file or allowed_chat_ids fails closed.
	cNoChats := Default()
	cNoChats.Telegram.Enabled = true
	cNoChats.Telegram.BotTokenFile = tokenPath
	if err := cNoChats.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig when allowed_chat_ids empty, got %v", err)
	}

	cNoFile := Default()
	cNoFile.Telegram.Enabled = true
	cNoFile.Telegram.AllowedChatIDs = []int64{42}
	if err := cNoFile.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig when bot_token_file empty, got %v", err)
	}

	cZeroChat := Default()
	cZeroChat.Telegram.Enabled = true
	cZeroChat.Telegram.BotTokenFile = tokenPath
	cZeroChat.Telegram.AllowedChatIDs = []int64{0}
	if err := cZeroChat.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig when allowed_chat_ids contains 0, got %v", err)
	}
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
	}
	for _, addr := range allowed {
		if err := ValidateListenAddr(addr); err != nil {
			t.Fatalf("ValidateListenAddr(%q) failed unexpectedly: %v", addr, err)
		}
	}

	rejected := []string{
		"",
		":8090",
		"0.0.0.0:8090",
		"[::]:8090",
		"192.0.2.10:8090",
		"198.51.100.10:8090",
		"203.0.113.10:8090",
		"[2001:db8::1]:8090",
		"169.254.169.254:8090",
		"100.64.0.1:8090",
		"[fe80::1]:8090",
		"[::1%lo0]:8090",
		"224.0.0.1:8090",
		"localhost:8090",
		"example.com:8090",
		"127.0.0.1:0",
		"127.0.0.1:08090",
		"127.0.0.1:70000",
		"127.0.0.1",
		" 127.0.0.1:8090",
	}
	for _, addr := range rejected {
		if err := ValidateListenAddr(addr); !errors.Is(err, ErrInvalidListenAddr) {
			t.Fatalf("ValidateListenAddr(%q) = %v, want ErrInvalidListenAddr", addr, err)
		}
		c1 := Default()
		c1.AdminListen = addr
		if err := c1.Validate(); !errors.Is(err, ErrInvalidListenAddr) {
			t.Fatalf("AdminListen=%q expected ErrInvalidListenAddr, got %v", addr, err)
		}
		c2 := Default()
		c2.SubListen = addr
		if err := c2.Validate(); !errors.Is(err, ErrInvalidListenAddr) {
			t.Fatalf("SubListen=%q expected ErrInvalidListenAddr, got %v", addr, err)
		}
	}

	// Strict physical listener isolation: equal listeners rejected (including canonical forms).
	equalPairs := [][2]string{
		{"127.0.0.1:8090", "127.0.0.1:8090"},
		{"127.0.0.1:8090", "[::ffff:127.0.0.1]:8090"},
		{"[::1]:8090", "[0:0:0:0:0:0:0:1]:8090"},
		{"10.250.0.1:8090", "10.250.0.1:8090"},
	}
	for _, pair := range equalPairs {
		c := Default()
		c.AdminListen = pair[0]
		c.SubListen = pair[1]
		if err := c.Validate(); !errors.Is(err, ErrInvalidListenAddr) {
			t.Fatalf("equal listeners (%q, %q): expected ErrInvalidListenAddr, got %v", pair[0], pair[1], err)
		}
	}
}

func TestSubPrefixProbeURLAndOtherFieldValidation(t *testing.T) {
	// Valid SubPrefix values.
	for _, p := range []string{"", "sub-secret-01", "/sub-secret-01", "v1/sub_secret"} {
		c := Default()
		c.SubPrefix = p
		if err := c.Validate(); err != nil {
			t.Fatalf("SubPrefix=%q expected valid, got %v", p, err)
		}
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
		c := Default()
		c.SubPrefix = p
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("SubPrefix=%q expected ErrInvalidConfig, got %v", p, err)
		}
	}

	// Valid ProbeURL values.
	for _, u := range []string{
		"https://api.ipify.org",
		"https://probe.example.com/ip",
		"http://probe.example.com:8080/check",
		"https://198.51.100.10/ip",
		"https://[2001:db8::10]/ip",
	} {
		c := Default()
		c.ProbeURL = u
		if err := c.Validate(); err != nil {
			t.Fatalf("ProbeURL=%q expected valid, got %v", u, err)
		}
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
		c := Default()
		c.ProbeURL = u
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("ProbeURL=%q expected ErrInvalidConfig, got %v", u, err)
		}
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
	} {
		c := Default()
		c.SubBaseURL = bad
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("SubBaseURL=%q expected ErrInvalidConfig, got %v", bad, err)
		}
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
		c := Default()
		c.Telegram.APIBaseURL = bad
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("Telegram.APIBaseURL=%q expected ErrInvalidConfig, got %v", bad, err)
		}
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
		{"db_equals_master_key", func(c *Config) { c.DBPath = c.MasterKeyPath }},
		{"empty_relay_label", func(c *Config) { c.DefaultRelayLabel = "" }},
		{"empty_exit_label", func(c *Config) { c.DefaultExitLabel = " " }},
	}
	for _, tc := range invalidMutators {
		c := Default()
		tc.mutate(&c)
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("%s: expected ErrInvalidConfig, got %v", tc.name, err)
		}
	}

	// Valid aligned boundary combinations for metrics_interval_sec (5..300) and agent_timeout_sec (<= metrics_interval_sec).
	for _, pair := range [][2]int{{5, 5}, {15, 15}, {60, 15}, {300, 60}} {
		c := Default()
		c.MetricsIntervalSec = pair[0]
		c.AgentTimeoutSec = pair[1]
		if err := c.Validate(); err != nil {
			t.Fatalf("valid timing pair (metrics=%d, timeout=%d) rejected: %v", pair[0], pair[1], err)
		}
	}
}

func TestEnvironmentVariableOverrides(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "bot.token")
	if err := os.WriteFile(tokenPath, []byte("test-env-override-bot-token\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}
	cfgPath := filepath.Join(dir, "waygated.json")
	if err := os.WriteFile(cfgPath, []byte(`{
		"admin_listen": "127.0.0.1:8090",
		"sub_listen": "127.0.0.1:8091",
		"metrics_interval_sec": 20
	}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	envDataDir := filepath.Join(dir, "env-data")
	env := map[string]string{
		"WAYGATE_DATA_DIR":                  envDataDir,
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
		"WAYGATE_DEFAULT_RELAY_LABEL":       "RelayEnv",
		"WAYGATE_DEFAULT_EXIT_LABEL":        "ExitEnv",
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
	if err != nil {
		t.Fatalf("LoadWithEnv with overrides failed: %v", err)
	}
	if cfg.DataDir != envDataDir || cfg.DBPath != filepath.Join(envDataDir, "waygate.db") || cfg.MasterKeyPath != filepath.Join(envDataDir, "master.key") || cfg.PKIDir != filepath.Join(envDataDir, "pki") {
		t.Fatalf("unexpected derived paths from WAYGATE_DATA_DIR: %+v", cfg)
	}
	if cfg.AdminListen != "10.250.0.10:9090" || cfg.SubListen != "10.250.0.10:9091" {
		t.Fatalf("unexpected listen overrides: %q / %q", cfg.AdminListen, cfg.SubListen)
	}
	if cfg.SubBaseURL != "https://sub.example.com" || cfg.SubPrefix != "env-secret-prefix" {
		t.Fatalf("unexpected sub overrides: %q / %q", cfg.SubBaseURL, cfg.SubPrefix)
	}
	if cfg.ProfileTitle != "Env Profile" || cfg.ProfileUpdateHours != 8 {
		t.Fatalf("unexpected profile overrides: %q / %d", cfg.ProfileTitle, cfg.ProfileUpdateHours)
	}
	if cfg.MetricsIntervalSec != 25 || cfg.MetricsRetentionDays != 21 || cfg.IPCheckIntervalSec != 90 || cfg.AgentTimeoutSec != 12 {
		t.Fatalf("unexpected interval overrides: %+v", cfg)
	}
	if cfg.SessionTTLHours != 12 || cfg.SecureCookies != "never" || !cfg.TrustProxyClient || cfg.DefaultRelayLabel != "RelayEnv" || cfg.DefaultExitLabel != "ExitEnv" {
		t.Fatalf("unexpected misc overrides: %+v", cfg)
	}
	if !cfg.Telegram.Enabled || len(cfg.Telegram.AllowedChatIDs) != 3 || cfg.Telegram.AllowedChatIDs[1] != -222 || cfg.Telegram.APIBaseURL != "https://tg.example.com" || cfg.Telegram.BotToken() != "test-env-override-bot-token" {
		t.Fatalf("unexpected telegram overrides: %+v", cfg.Telegram)
	}

	// Verify env WAYGATE_TRUST_PROXY_CLIENT=false overrides JSON trust_proxy_client=true and formatting includes field.
	jsonTruePath := filepath.Join(dir, "trust-proxy-true.json")
	if err := os.WriteFile(jsonTruePath, []byte(`{"trust_proxy_client": true}`), 0o600); err != nil {
		t.Fatalf("write trust-proxy-true.json: %v", err)
	}
	overrideFalse, err := LoadWithEnv(jsonTruePath, func(k string) (string, bool) {
		if k == "WAYGATE_TRUST_PROXY_CLIENT" {
			return "false", true
		}
		return "", false
	})
	if err != nil {
		t.Fatalf("LoadWithEnv trust_proxy_client=false override failed: %v", err)
	}
	if overrideFalse.TrustProxyClient {
		t.Fatalf("expected WAYGATE_TRUST_PROXY_CLIENT=false to override JSON true")
	}
	if !strings.Contains(cfg.String(), "TrustProxyClient:true") {
		t.Fatalf("Config.String() missing TrustProxyClient: %s", cfg.String())
	}
	var logBuf bytes.Buffer
	slog.New(slog.NewTextHandler(&logBuf, nil)).Info("cfg", "config", cfg)
	if !strings.Contains(logBuf.String(), "trust_proxy_client=true") {
		t.Fatalf("Config.LogValue() missing trust_proxy_client=true: %s", logBuf.String())
	}

	// Invalid env integer/bool/chat IDs fail closed.
	for key, badVal := range map[string]string{
		"WAYGATE_METRICS_INTERVAL_SEC":      "not-a-number",
		"WAYGATE_TRUST_PROXY_CLIENT":        "maybe",
		"WAYGATE_TELEGRAM_ENABLED":          "maybe",
		"WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS": "123,abc",
		"WAYGATE_ADMIN_LISTEN":              "0.0.0.0:8090",
	} {
		badLookup := func(k string) (string, bool) {
			if k == key {
				return badVal, true
			}
			return "", false
		}
		if _, err := LoadWithEnv("", badLookup); err == nil {
			t.Fatalf("expected error for invalid %s=%q", key, badVal)
		}
	}
}
