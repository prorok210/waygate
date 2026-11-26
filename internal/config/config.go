package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Default configuration values for waygated.
const (
	DefaultDataDir              = "/var/lib/waygate"
	DefaultAdminListen          = "127.0.0.1:8090"
	DefaultSubListen            = "127.0.0.1:8091"
	DefaultProfileTitle         = "Waygate"
	DefaultProfileUpdateHours   = 12
	DefaultMetricsIntervalSec   = 15
	DefaultMetricsRetentionDays = 14
	DefaultIPCheckIntervalSec   = 60
	DefaultAgentTimeoutSec      = 15
	DefaultProbeURL             = "https://api.ipify.org"
	DefaultSessionTTLHours      = 24
	DefaultSecureCookies        = "auto"
	DefaultRelayLabel           = "Relay"
	DefaultExitLabel            = "Exit"
	DefaultTelegramAPIBaseURL   = "https://api.telegram.org"

	MinProfileUpdateHours   = 1
	MaxProfileUpdateHours   = 720
	MinMetricsIntervalSec   = 5
	MaxMetricsIntervalSec   = 300
	MinMetricsRetentionDays = 1
	MaxMetricsRetentionDays = 365
	MinIPCheckIntervalSec   = 10
	MaxIPCheckIntervalSec   = 3600
	MinAgentTimeoutSec      = 1
	MaxAgentTimeoutSec      = 60
	MinSessionTTLHours      = 1
	MaxSessionTTLHours      = 720

	redactedValue = "[REDACTED]"
)

// TelegramConfig holds Telegram bot alert and read-only command settings.
// The loaded bot token is stored unexported and is strictly omitted from JSON,
// String(), GoString(), LogValue(), and error messages.
type TelegramConfig struct {
	Enabled        bool    `json:"enabled"`
	BotTokenFile   string  `json:"bot_token_file"`
	AllowedChatIDs []int64 `json:"allowed_chat_ids"`
	APIBaseURL     string  `json:"api_base_url"`

	botToken string
}

// BotToken returns the bot token loaded from BotTokenFile (empty when disabled).
func (t *TelegramConfig) BotToken() string {
	if t == nil {
		return ""
	}
	return t.botToken
}

// LoadBotToken reads BotTokenFile symlink-safely (Lstat + O_NOFOLLOW, regular file,
// mode <= 0600, bounded read <= 4 KiB), validates the token format without leaking
// it in errors, caches it internally, and returns it.
func (t *TelegramConfig) LoadBotToken() (string, error) {
	if t == nil {
		return "", fmt.Errorf("%w: telegram config is nil", ErrInvalidConfig)
	}
	if strings.TrimSpace(t.BotTokenFile) == "" {
		return "", fmt.Errorf("%w: telegram.bot_token_file is required when telegram is enabled", ErrInvalidConfig)
	}
	raw, err := readFileNoSymlink(t.BotTokenFile, MaxBotTokenFileBytes, true)
	if err != nil {
		return "", fmt.Errorf("config: load telegram bot token file: %w", err)
	}
	token := strings.TrimRight(string(raw), "\r\n")
	if err := validateBotToken(token); err != nil {
		return "", err
	}
	t.botToken = token
	return token, nil
}

// String formats TelegramConfig safely with the bot token redacted.
func (t TelegramConfig) String() string {
	return fmt.Sprintf("TelegramConfig{Enabled:%t, BotTokenFile:%q, AllowedChatCount:%d, APIBaseURL:%q, BotToken:%s}",
		t.Enabled, t.BotTokenFile, len(t.AllowedChatIDs), t.APIBaseURL, redactedValue)
}

// GoString formats TelegramConfig safely for %#v without exposing secrets.
func (t TelegramConfig) GoString() string {
	return t.String()
}

// LogValue implements slog.LogValuer with secret redaction.
func (t TelegramConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("enabled", t.Enabled),
		slog.String("bot_token_file", t.BotTokenFile),
		slog.Int("allowed_chats", len(t.AllowedChatIDs)),
		slog.String("api_base_url", t.APIBaseURL),
		slog.String("bot_token", redactedValue),
	)
}

// Config defines all runtime configuration parameters for waygated.
type Config struct {
	DataDir       string `json:"data_dir"`
	DBPath        string `json:"db_path"`
	MasterKeyPath string `json:"master_key_path"`
	PKIDir        string `json:"pki_dir"`

	AdminListen string `json:"admin_listen"`
	SubListen   string `json:"sub_listen"`

	SubBaseURL         string `json:"sub_base_url"`
	SubPrefix          string `json:"sub_prefix"`
	ProfileTitle       string `json:"profile_title"`
	ProfileUpdateHours int    `json:"profile_update_hours"`

	MetricsIntervalSec   int    `json:"metrics_interval_sec"`
	MetricsRetentionDays int    `json:"metrics_retention_days"`
	IPCheckIntervalSec   int    `json:"ip_check_interval_sec"`
	AgentTimeoutSec      int    `json:"agent_timeout_sec"`
	ProbeURL             string `json:"probe_url"`

	SessionTTLHours  int    `json:"session_ttl_hours"`
	SecureCookies    string `json:"secure_cookies"`
	TrustProxyClient bool   `json:"trust_proxy_client"`

	DefaultRelayLabel string `json:"default_relay_label"`
	DefaultExitLabel  string `json:"default_exit_label"`

	Telegram TelegramConfig `json:"telegram"`
}

// Default returns a valid Config populated with safe, fail-closed defaults.
func Default() Config {
	return Config{
		DataDir:              DefaultDataDir,
		DBPath:               filepath.Join(DefaultDataDir, "waygate.db"),
		MasterKeyPath:        filepath.Join(DefaultDataDir, "master.key"),
		PKIDir:               filepath.Join(DefaultDataDir, "pki"),
		AdminListen:          DefaultAdminListen,
		SubListen:            DefaultSubListen,
		ProfileTitle:         DefaultProfileTitle,
		ProfileUpdateHours:   DefaultProfileUpdateHours,
		MetricsIntervalSec:   DefaultMetricsIntervalSec,
		MetricsRetentionDays: DefaultMetricsRetentionDays,
		IPCheckIntervalSec:   DefaultIPCheckIntervalSec,
		AgentTimeoutSec:      DefaultAgentTimeoutSec,
		ProbeURL:             DefaultProbeURL,
		SessionTTLHours:      DefaultSessionTTLHours,
		SecureCookies:        DefaultSecureCookies,
		TrustProxyClient:     false,
		DefaultRelayLabel:    DefaultRelayLabel,
		DefaultExitLabel:     DefaultExitLabel,
		Telegram: TelegramConfig{
			APIBaseURL: DefaultTelegramAPIBaseURL,
		},
	}
}

// Load reads an optional JSON config file (when path != ""), applies WAYGATE_*
// environment overrides, populates derived defaults, and validates fail-closed.
func Load(path string) (*Config, error) {
	return LoadWithEnv(path, os.LookupEnv)
}

// LoadWithEnv is like Load but uses a caller-supplied environment lookup function.
func LoadWithEnv(path string, lookupEnv func(string) (string, bool)) (*Config, error) {
	var raw rawConfig
	if strings.TrimSpace(path) != "" {
		data, err := readFileNoSymlink(path, MaxConfigFileBytes, false)
		if err != nil {
			return nil, fmt.Errorf("config: read file: %w", err)
		}
		if err := decodeStrictJSON(data, &raw); err != nil {
			return nil, err
		}
	}

	if lookupEnv != nil {
		if err := applyEnvOverrides(&raw, lookupEnv); err != nil {
			return nil, err
		}
	}

	cfg := materializeConfig(raw)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate enforces all fail-closed invariants on Config.
// When Telegram.Enabled is true, it also reads and validates Telegram.BotTokenFile
// with symlink refusal and mode <= 0600 enforcement.
func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("%w: config is nil", ErrInvalidConfig)
	}

	if err := validateConfigPathField("data_dir", c.DataDir); err != nil {
		return err
	}
	if err := validateConfigPathField("db_path", c.DBPath); err != nil {
		return err
	}
	if err := validateConfigPathField("master_key_path", c.MasterKeyPath); err != nil {
		return err
	}
	if err := validateConfigPathField("pki_dir", c.PKIDir); err != nil {
		return err
	}
	if filepath.Clean(c.DBPath) == filepath.Clean(c.MasterKeyPath) {
		return fmt.Errorf("%w: db_path and master_key_path must differ", ErrInvalidConfig)
	}

	adminAddr, err := parsePrivateListenAddr(c.AdminListen)
	if err != nil {
		return fmt.Errorf("admin_listen: %w", err)
	}
	subAddr, err := parsePrivateListenAddr(c.SubListen)
	if err != nil {
		return fmt.Errorf("sub_listen: %w", err)
	}
	if adminAddr == subAddr {
		return fmt.Errorf("%w: admin_listen and sub_listen must be distinct listeners", ErrInvalidListenAddr)
	}

	if c.SubBaseURL != "" {
		if err := validatePublicHTTPSOrigin(c.SubBaseURL); err != nil {
			return fmt.Errorf("sub_base_url: %w", err)
		}
		c.SubBaseURL = strings.TrimRight(c.SubBaseURL, "/")
	}
	if c.SubPrefix != "" {
		if err := validateSubPrefix(c.SubPrefix); err != nil {
			return err
		}
	}

	if strings.TrimSpace(c.ProfileTitle) == "" || containsControl(c.ProfileTitle) || utf8.RuneCountInString(c.ProfileTitle) > 128 {
		return fmt.Errorf("%w: profile_title must be 1..128 printable characters", ErrInvalidConfig)
	}
	if c.ProfileUpdateHours < MinProfileUpdateHours || c.ProfileUpdateHours > MaxProfileUpdateHours {
		return fmt.Errorf("%w: profile_update_hours must be between %d and %d", ErrInvalidConfig, MinProfileUpdateHours, MaxProfileUpdateHours)
	}

	if c.MetricsIntervalSec < MinMetricsIntervalSec || c.MetricsIntervalSec > MaxMetricsIntervalSec {
		return fmt.Errorf("%w: metrics_interval_sec must be between %d and %d", ErrInvalidConfig, MinMetricsIntervalSec, MaxMetricsIntervalSec)
	}
	if c.MetricsRetentionDays < MinMetricsRetentionDays || c.MetricsRetentionDays > MaxMetricsRetentionDays {
		return fmt.Errorf("%w: metrics_retention_days must be between %d and %d", ErrInvalidConfig, MinMetricsRetentionDays, MaxMetricsRetentionDays)
	}
	if c.IPCheckIntervalSec < MinIPCheckIntervalSec || c.IPCheckIntervalSec > MaxIPCheckIntervalSec {
		return fmt.Errorf("%w: ip_check_interval_sec must be between %d and %d", ErrInvalidConfig, MinIPCheckIntervalSec, MaxIPCheckIntervalSec)
	}
	if c.AgentTimeoutSec < MinAgentTimeoutSec || c.AgentTimeoutSec > MaxAgentTimeoutSec {
		return fmt.Errorf("%w: agent_timeout_sec must be between %d and %d", ErrInvalidConfig, MinAgentTimeoutSec, MaxAgentTimeoutSec)
	}
	if err := validateAgentTimeoutVsMetricsInterval(c.AgentTimeoutSec, c.MetricsIntervalSec); err != nil {
		return err
	}
	if err := ValidatePublicURL(c.ProbeURL); err != nil {
		return fmt.Errorf("probe_url: %w", err)
	}

	if c.SessionTTLHours < MinSessionTTLHours || c.SessionTTLHours > MaxSessionTTLHours {
		return fmt.Errorf("%w: session_ttl_hours must be between %d and %d", ErrInvalidConfig, MinSessionTTLHours, MaxSessionTTLHours)
	}
	c.SecureCookies = strings.ToLower(strings.TrimSpace(c.SecureCookies))
	switch c.SecureCookies {
	case "auto", "always", "never":
	default:
		return fmt.Errorf("%w: secure_cookies must be auto, always, or never", ErrInvalidConfig)
	}

	if strings.TrimSpace(c.DefaultRelayLabel) == "" || containsControl(c.DefaultRelayLabel) || utf8.RuneCountInString(c.DefaultRelayLabel) > 64 {
		return fmt.Errorf("%w: default_relay_label must be 1..64 printable characters", ErrInvalidConfig)
	}
	if strings.TrimSpace(c.DefaultExitLabel) == "" || containsControl(c.DefaultExitLabel) || utf8.RuneCountInString(c.DefaultExitLabel) > 64 {
		return fmt.Errorf("%w: default_exit_label must be 1..64 printable characters", ErrInvalidConfig)
	}

	if c.Telegram.APIBaseURL == "" {
		c.Telegram.APIBaseURL = DefaultTelegramAPIBaseURL
	}
	if err := validatePublicHTTPSBaseURL(c.Telegram.APIBaseURL); err != nil {
		return fmt.Errorf("telegram.api_base_url: %w", err)
	}
	c.Telegram.APIBaseURL = strings.TrimRight(c.Telegram.APIBaseURL, "/")

	if c.Telegram.Enabled {
		if len(c.Telegram.AllowedChatIDs) == 0 {
			return fmt.Errorf("%w: telegram.allowed_chat_ids must have at least one chat ID when telegram is enabled", ErrInvalidConfig)
		}
		for _, id := range c.Telegram.AllowedChatIDs {
			if id == 0 {
				return fmt.Errorf("%w: telegram.allowed_chat_ids must not contain 0", ErrInvalidConfig)
			}
		}
		if _, err := c.Telegram.LoadBotToken(); err != nil {
			return err
		}
	} else {
		c.Telegram.botToken = ""
	}

	return nil
}

// String formats Config safely with secret fields redacted.
func (c Config) String() string {
	subPrefixDisplay := ""
	if c.SubPrefix != "" {
		subPrefixDisplay = redactedValue
	}
	return fmt.Sprintf(
		"Config{DataDir:%q, DBPath:%q, MasterKeyPath:%q, PKIDir:%q, AdminListen:%q, SubListen:%q, SubBaseURL:%q, SubPrefix:%q, ProfileTitle:%q, ProfileUpdateHours:%d, MetricsIntervalSec:%d, MetricsRetentionDays:%d, IPCheckIntervalSec:%d, AgentTimeoutSec:%d, ProbeURL:%q, SessionTTLHours:%d, SecureCookies:%q, TrustProxyClient:%t, DefaultRelayLabel:%q, DefaultExitLabel:%q, Telegram:%s}",
		c.DataDir, c.DBPath, c.MasterKeyPath, c.PKIDir,
		c.AdminListen, c.SubListen, c.SubBaseURL, subPrefixDisplay,
		c.ProfileTitle, c.ProfileUpdateHours,
		c.MetricsIntervalSec, c.MetricsRetentionDays, c.IPCheckIntervalSec,
		c.AgentTimeoutSec, c.ProbeURL,
		c.SessionTTLHours, c.SecureCookies, c.TrustProxyClient,
		c.DefaultRelayLabel, c.DefaultExitLabel,
		c.Telegram.String(),
	)
}

// GoString formats Config safely for %#v without exposing secrets.
func (c Config) GoString() string {
	return c.String()
}

// LogValue implements slog.LogValuer with secret redaction.
func (c Config) LogValue() slog.Value {
	subPrefixDisplay := ""
	if c.SubPrefix != "" {
		subPrefixDisplay = redactedValue
	}
	return slog.GroupValue(
		slog.String("data_dir", c.DataDir),
		slog.String("admin_listen", c.AdminListen),
		slog.String("sub_listen", c.SubListen),
		slog.String("sub_base_url", c.SubBaseURL),
		slog.String("sub_prefix", subPrefixDisplay),
		slog.Int("metrics_interval_sec", c.MetricsIntervalSec),
		slog.Int("metrics_retention_days", c.MetricsRetentionDays),
		slog.Int("ip_check_interval_sec", c.IPCheckIntervalSec),
		slog.Int("agent_timeout_sec", c.AgentTimeoutSec),
		slog.String("probe_url", c.ProbeURL),
		slog.Int("session_ttl_hours", c.SessionTTLHours),
		slog.String("secure_cookies", c.SecureCookies),
		slog.Bool("trust_proxy_client", c.TrustProxyClient),
		slog.Any("telegram", c.Telegram),
	)
}

// MetricsInterval returns MetricsIntervalSec as a time.Duration.
func (c *Config) MetricsInterval() time.Duration {
	return time.Duration(c.MetricsIntervalSec) * time.Second
}

// MetricsRetention returns MetricsRetentionDays as a time.Duration.
func (c *Config) MetricsRetention() time.Duration {
	return time.Duration(c.MetricsRetentionDays) * 24 * time.Hour
}

// IPCheckInterval returns IPCheckIntervalSec as a time.Duration.
func (c *Config) IPCheckInterval() time.Duration {
	return time.Duration(c.IPCheckIntervalSec) * time.Second
}

// AgentTimeout returns AgentTimeoutSec as a time.Duration.
func (c *Config) AgentTimeout() time.Duration {
	return time.Duration(c.AgentTimeoutSec) * time.Second
}

// SessionTTL returns SessionTTLHours as a time.Duration.
func (c *Config) SessionTTL() time.Duration {
	return time.Duration(c.SessionTTLHours) * time.Hour
}

type rawTelegramConfig struct {
	Enabled        *bool    `json:"enabled"`
	BotTokenFile   *string  `json:"bot_token_file"`
	AllowedChatIDs *[]int64 `json:"allowed_chat_ids"`
	APIBaseURL     *string  `json:"api_base_url"`
}

type rawConfig struct {
	DataDir              *string            `json:"data_dir"`
	DBPath               *string            `json:"db_path"`
	MasterKeyPath        *string            `json:"master_key_path"`
	PKIDir               *string            `json:"pki_dir"`
	AdminListen          *string            `json:"admin_listen"`
	SubListen            *string            `json:"sub_listen"`
	SubBaseURL           *string            `json:"sub_base_url"`
	SubPrefix            *string            `json:"sub_prefix"`
	ProfileTitle         *string            `json:"profile_title"`
	ProfileUpdateHours   *int               `json:"profile_update_hours"`
	MetricsIntervalSec   *int               `json:"metrics_interval_sec"`
	MetricsRetentionDays *int               `json:"metrics_retention_days"`
	IPCheckIntervalSec   *int               `json:"ip_check_interval_sec"`
	AgentTimeoutSec      *int               `json:"agent_timeout_sec"`
	ProbeURL             *string            `json:"probe_url"`
	SessionTTLHours      *int               `json:"session_ttl_hours"`
	SecureCookies        *string            `json:"secure_cookies"`
	TrustProxyClient     *bool              `json:"trust_proxy_client"`
	DefaultRelayLabel    *string            `json:"default_relay_label"`
	DefaultExitLabel     *string            `json:"default_exit_label"`
	Telegram             *rawTelegramConfig `json:"telegram"`
}

func decodeStrictJSON(data []byte, dst *rawConfig) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return fmt.Errorf("%w: empty JSON config file", ErrInvalidConfig)
	}
	if bytes.Equal(trimmed, []byte("null")) || trimmed[0] != '{' {
		return fmt.Errorf("%w: config file must contain a JSON object", ErrInvalidConfig)
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: decode JSON: %v", ErrInvalidConfig, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: unexpected trailing data after JSON config object", ErrInvalidConfig)
	}
	return nil
}

func applyEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	setStr := func(env string, target **string) {
		if v, ok := lookup(env); ok {
			val := v
			*target = &val
		}
	}
	setInt := func(env string, target **int) error {
		v, ok := lookup(env)
		if !ok {
			return nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid integer in %s", ErrInvalidConfig, env)
		}
		*target = &n
		return nil
	}

	setStr("WAYGATE_DATA_DIR", &raw.DataDir)
	setStr("WAYGATE_DB_PATH", &raw.DBPath)
	setStr("WAYGATE_MASTER_KEY_PATH", &raw.MasterKeyPath)
	setStr("WAYGATE_PKI_DIR", &raw.PKIDir)
	setStr("WAYGATE_ADMIN_LISTEN", &raw.AdminListen)
	setStr("WAYGATE_SUB_LISTEN", &raw.SubListen)
	setStr("WAYGATE_SUB_BASE_URL", &raw.SubBaseURL)
	setStr("WAYGATE_SUB_PREFIX", &raw.SubPrefix)
	setStr("WAYGATE_PROFILE_TITLE", &raw.ProfileTitle)
	setStr("WAYGATE_PROBE_URL", &raw.ProbeURL)
	setStr("WAYGATE_SECURE_COOKIES", &raw.SecureCookies)
	setStr("WAYGATE_DEFAULT_RELAY_LABEL", &raw.DefaultRelayLabel)
	setStr("WAYGATE_DEFAULT_EXIT_LABEL", &raw.DefaultExitLabel)

	if err := setInt("WAYGATE_PROFILE_UPDATE_HOURS", &raw.ProfileUpdateHours); err != nil {
		return err
	}
	if err := setInt("WAYGATE_METRICS_INTERVAL_SEC", &raw.MetricsIntervalSec); err != nil {
		return err
	}
	if err := setInt("WAYGATE_METRICS_RETENTION_DAYS", &raw.MetricsRetentionDays); err != nil {
		return err
	}
	if err := setInt("WAYGATE_IP_CHECK_INTERVAL_SEC", &raw.IPCheckIntervalSec); err != nil {
		return err
	}
	if err := setInt("WAYGATE_AGENT_TIMEOUT_SEC", &raw.AgentTimeoutSec); err != nil {
		return err
	}
	if err := setInt("WAYGATE_SESSION_TTL_HOURS", &raw.SessionTTLHours); err != nil {
		return err
	}
	if v, ok := lookup("WAYGATE_TRUST_PROXY_CLIENT"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid boolean in WAYGATE_TRUST_PROXY_CLIENT", ErrInvalidConfig)
		}
		raw.TrustProxyClient = &b
	}

	ensureTG := func() *rawTelegramConfig {
		if raw.Telegram == nil {
			raw.Telegram = &rawTelegramConfig{}
		}
		return raw.Telegram
	}
	if v, ok := lookup("WAYGATE_TELEGRAM_ENABLED"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid boolean in WAYGATE_TELEGRAM_ENABLED", ErrInvalidConfig)
		}
		ensureTG().Enabled = &b
	}
	if v, ok := lookup("WAYGATE_TELEGRAM_BOT_TOKEN_FILE"); ok {
		val := v
		ensureTG().BotTokenFile = &val
	}
	if v, ok := lookup("WAYGATE_TELEGRAM_API_BASE_URL"); ok {
		val := v
		ensureTG().APIBaseURL = &val
	}
	if v, ok := lookup("WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS"); ok {
		ids, err := parseChatIDList(v)
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS: %v", ErrInvalidConfig, err)
		}
		ensureTG().AllowedChatIDs = &ids
	}

	return nil
}

func parseChatIDList(raw string) ([]int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			return nil, errors.New("empty chat ID entry")
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, errors.New("chat ID must be a 64-bit integer")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func materializeConfig(raw rawConfig) Config {
	cfg := Default()

	if raw.DataDir != nil {
		cfg.DataDir = *raw.DataDir
		// Re-derive default paths under custom DataDir unless explicitly overridden below.
		cfg.DBPath = filepath.Join(cfg.DataDir, "waygate.db")
		cfg.MasterKeyPath = filepath.Join(cfg.DataDir, "master.key")
		cfg.PKIDir = filepath.Join(cfg.DataDir, "pki")
	}
	if raw.DBPath != nil {
		cfg.DBPath = *raw.DBPath
	}
	if raw.MasterKeyPath != nil {
		cfg.MasterKeyPath = *raw.MasterKeyPath
	}
	if raw.PKIDir != nil {
		cfg.PKIDir = *raw.PKIDir
	}

	if raw.AdminListen != nil {
		cfg.AdminListen = *raw.AdminListen
	}
	if raw.SubListen != nil {
		cfg.SubListen = *raw.SubListen
	}
	if raw.SubBaseURL != nil {
		cfg.SubBaseURL = *raw.SubBaseURL
	}
	if raw.SubPrefix != nil {
		cfg.SubPrefix = *raw.SubPrefix
	}
	if raw.ProfileTitle != nil {
		cfg.ProfileTitle = *raw.ProfileTitle
	}
	if raw.ProfileUpdateHours != nil {
		cfg.ProfileUpdateHours = *raw.ProfileUpdateHours
	}
	if raw.MetricsIntervalSec != nil {
		cfg.MetricsIntervalSec = *raw.MetricsIntervalSec
	}
	if raw.MetricsRetentionDays != nil {
		cfg.MetricsRetentionDays = *raw.MetricsRetentionDays
	}
	if raw.IPCheckIntervalSec != nil {
		cfg.IPCheckIntervalSec = *raw.IPCheckIntervalSec
	}
	if raw.AgentTimeoutSec != nil {
		cfg.AgentTimeoutSec = *raw.AgentTimeoutSec
	}
	if raw.ProbeURL != nil {
		cfg.ProbeURL = *raw.ProbeURL
	}
	if raw.SessionTTLHours != nil {
		cfg.SessionTTLHours = *raw.SessionTTLHours
	}
	if raw.SecureCookies != nil {
		cfg.SecureCookies = *raw.SecureCookies
	}
	if raw.TrustProxyClient != nil {
		cfg.TrustProxyClient = *raw.TrustProxyClient
	}
	if raw.DefaultRelayLabel != nil {
		cfg.DefaultRelayLabel = *raw.DefaultRelayLabel
	}
	if raw.DefaultExitLabel != nil {
		cfg.DefaultExitLabel = *raw.DefaultExitLabel
	}

	if raw.Telegram != nil {
		if raw.Telegram.Enabled != nil {
			cfg.Telegram.Enabled = *raw.Telegram.Enabled
		}
		if raw.Telegram.BotTokenFile != nil {
			cfg.Telegram.BotTokenFile = *raw.Telegram.BotTokenFile
		}
		if raw.Telegram.AllowedChatIDs != nil {
			cfg.Telegram.AllowedChatIDs = append([]int64(nil), (*raw.Telegram.AllowedChatIDs)...)
		}
		if raw.Telegram.APIBaseURL != nil {
			cfg.Telegram.APIBaseURL = *raw.Telegram.APIBaseURL
		}
	}

	return cfg
}
