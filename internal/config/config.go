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

	"github.com/prorok210/waygate/internal/sub"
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
	ProvidersDir  string `json:"providers_dir"`

	AdminListen string `json:"admin_listen"`
	SubListen   string `json:"sub_listen"`

	SubBaseURL          string `json:"sub_base_url"`
	SubPrefix           string `json:"sub_prefix"`
	ProfileTitle        string `json:"profile_title"`
	ProfileUpdateHours  int    `json:"profile_update_hours"`
	SubPageTemplateFile string `json:"sub_page_template_file"`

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
	if err := c.validatePaths(); err != nil {
		return err
	}
	if err := c.validateListeners(); err != nil {
		return err
	}
	if err := c.validateSubscriptionAndProfile(); err != nil {
		return err
	}
	if err := c.validatePollingAndProbe(); err != nil {
		return err
	}
	if err := c.validateAuthAndLabels(); err != nil {
		return err
	}
	return c.validateTelegram()
}

func (c *Config) validatePaths() error {
	for _, field := range []struct {
		name string
		val  string
	}{
		{"data_dir", c.DataDir},
		{"db_path", c.DBPath},
		{"master_key_path", c.MasterKeyPath},
		{"pki_dir", c.PKIDir},
	} {
		if err := validateConfigPathField(field.name, field.val); err != nil {
			return err
		}
	}
	if c.ProvidersDir != "" {
		if err := validateConfigPathField("providers_dir", c.ProvidersDir); err != nil {
			return err
		}
		c.ProvidersDir = filepath.Clean(c.ProvidersDir)
	}
	if filepath.Clean(c.DBPath) == filepath.Clean(c.MasterKeyPath) {
		return fmt.Errorf("%w: db_path and master_key_path must differ", ErrInvalidConfig)
	}
	return nil
}

func (c *Config) validateListeners() error {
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
	return nil
}

func (c *Config) validateSubscriptionAndProfile() error {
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
	if err := validatePrintableText("profile_title", c.ProfileTitle, 128); err != nil {
		return err
	}
	if err := validateIntRange("profile_update_hours", c.ProfileUpdateHours, MinProfileUpdateHours, MaxProfileUpdateHours); err != nil {
		return err
	}
	if c.SubPageTemplateFile != "" {
		if _, err := c.LoadSubPageTemplate(); err != nil {
			return err
		}
	}
	return nil
}

// LoadSubPageTemplate reads SubPageTemplateFile symlink-safely (Lstat + O_NOFOLLOW,
// regular file, bounded <= 256 KiB) and validates it as a Go html/template override.
// When SubPageTemplateFile is empty, it returns ("", nil).
func (c *Config) LoadSubPageTemplate() (string, error) {
	if c == nil {
		return "", fmt.Errorf("%w: config is nil", ErrInvalidConfig)
	}
	if c.SubPageTemplateFile == "" {
		return "", nil
	}
	if err := validateConfigPathField("sub_page_template_file", c.SubPageTemplateFile); err != nil {
		return "", err
	}
	raw, err := readFileNoSymlink(c.SubPageTemplateFile, MaxSubPageTemplateBytes, false)
	if err != nil {
		return "", fmt.Errorf("config: load sub_page_template_file: %w", err)
	}
	tpl := string(raw)
	if err := sub.ValidateCustomTemplate(tpl); err != nil {
		return "", fmt.Errorf("%w: sub_page_template_file: %w", ErrInvalidConfig, err)
	}
	return tpl, nil
}

func (c *Config) validatePollingAndProbe() error {
	if err := validateIntRange("metrics_interval_sec", c.MetricsIntervalSec, MinMetricsIntervalSec, MaxMetricsIntervalSec); err != nil {
		return err
	}
	if err := validateIntRange("metrics_retention_days", c.MetricsRetentionDays, MinMetricsRetentionDays, MaxMetricsRetentionDays); err != nil {
		return err
	}
	if err := validateIntRange("ip_check_interval_sec", c.IPCheckIntervalSec, MinIPCheckIntervalSec, MaxIPCheckIntervalSec); err != nil {
		return err
	}
	if err := validateIntRange("agent_timeout_sec", c.AgentTimeoutSec, MinAgentTimeoutSec, MaxAgentTimeoutSec); err != nil {
		return err
	}
	if err := validateAgentTimeoutVsMetricsInterval(c.AgentTimeoutSec, c.MetricsIntervalSec); err != nil {
		return err
	}
	if err := ValidatePublicURL(c.ProbeURL); err != nil {
		return fmt.Errorf("probe_url: %w", err)
	}
	return nil
}

func (c *Config) validateAuthAndLabels() error {
	if err := validateIntRange("session_ttl_hours", c.SessionTTLHours, MinSessionTTLHours, MaxSessionTTLHours); err != nil {
		return err
	}
	c.SecureCookies = strings.ToLower(strings.TrimSpace(c.SecureCookies))
	switch c.SecureCookies {
	case "auto", "always", "never":
	default:
		return fmt.Errorf("%w: secure_cookies must be auto, always, or never", ErrInvalidConfig)
	}
	if err := validatePrintableText("default_relay_label", c.DefaultRelayLabel, 64); err != nil {
		return err
	}
	return validatePrintableText("default_exit_label", c.DefaultExitLabel, 64)
}

func (c *Config) validateTelegram() error {
	if c.Telegram.APIBaseURL == "" {
		c.Telegram.APIBaseURL = DefaultTelegramAPIBaseURL
	}
	if err := validatePublicHTTPSBaseURL(c.Telegram.APIBaseURL); err != nil {
		return fmt.Errorf("telegram.api_base_url: %w", err)
	}
	c.Telegram.APIBaseURL = strings.TrimRight(c.Telegram.APIBaseURL, "/")

	if !c.Telegram.Enabled {
		c.Telegram.botToken = ""
		return nil
	}
	if len(c.Telegram.AllowedChatIDs) == 0 {
		return fmt.Errorf("%w: telegram.allowed_chat_ids must have at least one chat ID when telegram is enabled", ErrInvalidConfig)
	}
	for _, id := range c.Telegram.AllowedChatIDs {
		if id == 0 {
			return fmt.Errorf("%w: telegram.allowed_chat_ids must not contain 0", ErrInvalidConfig)
		}
	}
	_, err := c.Telegram.LoadBotToken()
	return err
}

func validateIntRange(name string, val, minVal, maxVal int) error {
	if val < minVal || val > maxVal {
		return fmt.Errorf("%w: %s must be between %d and %d", ErrInvalidConfig, name, minVal, maxVal)
	}
	return nil
}

func validatePrintableText(name, val string, maxRunes int) error {
	if strings.TrimSpace(val) == "" || containsControl(val) || utf8.RuneCountInString(val) > maxRunes {
		return fmt.Errorf("%w: %s must be 1..%d printable characters", ErrInvalidConfig, name, maxRunes)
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
		"Config{DataDir:%q, DBPath:%q, MasterKeyPath:%q, PKIDir:%q, ProvidersDir:%q, AdminListen:%q, SubListen:%q, SubBaseURL:%q, SubPrefix:%q, ProfileTitle:%q, ProfileUpdateHours:%d, SubPageTemplateFile:%q, MetricsIntervalSec:%d, MetricsRetentionDays:%d, IPCheckIntervalSec:%d, AgentTimeoutSec:%d, ProbeURL:%q, SessionTTLHours:%d, SecureCookies:%q, TrustProxyClient:%t, DefaultRelayLabel:%q, DefaultExitLabel:%q, Telegram:%s}",
		c.DataDir, c.DBPath, c.MasterKeyPath, c.PKIDir, c.ProvidersDir,
		c.AdminListen, c.SubListen, c.SubBaseURL, subPrefixDisplay,
		c.ProfileTitle, c.ProfileUpdateHours, c.SubPageTemplateFile,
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
		slog.String("providers_dir", c.ProvidersDir),
		slog.String("admin_listen", c.AdminListen),
		slog.String("sub_listen", c.SubListen),
		slog.String("sub_base_url", c.SubBaseURL),
		slog.String("sub_prefix", subPrefixDisplay),
		slog.String("sub_page_template_file", c.SubPageTemplateFile),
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
	ProvidersDir         *string            `json:"providers_dir"`
	AdminListen          *string            `json:"admin_listen"`
	SubListen            *string            `json:"sub_listen"`
	SubBaseURL           *string            `json:"sub_base_url"`
	SubPrefix            *string            `json:"sub_prefix"`
	ProfileTitle         *string            `json:"profile_title"`
	ProfileUpdateHours   *int               `json:"profile_update_hours"`
	SubPageTemplateFile  *string            `json:"sub_page_template_file"`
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
		return fmt.Errorf("%w: decode JSON: %w", ErrInvalidConfig, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: unexpected trailing data after JSON config object", ErrInvalidConfig)
	}
	return nil
}

func applyEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	applyStringEnvOverrides(raw, lookup)
	if err := applyIntEnvOverrides(raw, lookup); err != nil {
		return err
	}
	if err := applyBoolEnvOverride("WAYGATE_TRUST_PROXY_CLIENT", &raw.TrustProxyClient, lookup); err != nil {
		return err
	}
	return applyTelegramEnvOverrides(raw, lookup)
}

func applyStringEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) {
	bindings := []struct {
		env    string
		target **string
	}{
		{"WAYGATE_DATA_DIR", &raw.DataDir},
		{"WAYGATE_DB_PATH", &raw.DBPath},
		{"WAYGATE_MASTER_KEY_PATH", &raw.MasterKeyPath},
		{"WAYGATE_PKI_DIR", &raw.PKIDir},
		{"WAYGATE_PROVIDERS_DIR", &raw.ProvidersDir},
		{"WAYGATE_ADMIN_LISTEN", &raw.AdminListen},
		{"WAYGATE_SUB_LISTEN", &raw.SubListen},
		{"WAYGATE_SUB_BASE_URL", &raw.SubBaseURL},
		{"WAYGATE_SUB_PREFIX", &raw.SubPrefix},
		{"WAYGATE_PROFILE_TITLE", &raw.ProfileTitle},
		{"WAYGATE_SUB_PAGE_TEMPLATE_FILE", &raw.SubPageTemplateFile},
		{"WAYGATE_PROBE_URL", &raw.ProbeURL},
		{"WAYGATE_SECURE_COOKIES", &raw.SecureCookies},
		{"WAYGATE_DEFAULT_RELAY_LABEL", &raw.DefaultRelayLabel},
		{"WAYGATE_DEFAULT_EXIT_LABEL", &raw.DefaultExitLabel},
	}
	for _, b := range bindings {
		if v, ok := lookup(b.env); ok {
			val := v
			*b.target = &val
		}
	}
}

func applyIntEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	bindings := []struct {
		env    string
		target **int
	}{
		{"WAYGATE_PROFILE_UPDATE_HOURS", &raw.ProfileUpdateHours},
		{"WAYGATE_METRICS_INTERVAL_SEC", &raw.MetricsIntervalSec},
		{"WAYGATE_METRICS_RETENTION_DAYS", &raw.MetricsRetentionDays},
		{"WAYGATE_IP_CHECK_INTERVAL_SEC", &raw.IPCheckIntervalSec},
		{"WAYGATE_AGENT_TIMEOUT_SEC", &raw.AgentTimeoutSec},
		{"WAYGATE_SESSION_TTL_HOURS", &raw.SessionTTLHours},
	}
	for _, b := range bindings {
		v, ok := lookup(b.env)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid integer in %s", ErrInvalidConfig, b.env)
		}
		*b.target = &n
	}
	return nil
}

func applyBoolEnvOverride(env string, target **bool, lookup func(string) (string, bool)) error {
	v, ok := lookup(env)
	if !ok {
		return nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return fmt.Errorf("%w: invalid boolean in %s", ErrInvalidConfig, env)
	}
	*target = &b
	return nil
}

func applyTelegramEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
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
			return fmt.Errorf("%w: invalid WAYGATE_TELEGRAM_ALLOWED_CHAT_IDS: %w", ErrInvalidConfig, err)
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

func applyOpt[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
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
	applyOpt(&cfg.DBPath, raw.DBPath)
	applyOpt(&cfg.MasterKeyPath, raw.MasterKeyPath)
	applyOpt(&cfg.PKIDir, raw.PKIDir)
	applyOpt(&cfg.ProvidersDir, raw.ProvidersDir)
	applyOpt(&cfg.AdminListen, raw.AdminListen)
	applyOpt(&cfg.SubListen, raw.SubListen)
	applyOpt(&cfg.SubBaseURL, raw.SubBaseURL)
	applyOpt(&cfg.SubPrefix, raw.SubPrefix)
	applyOpt(&cfg.ProfileTitle, raw.ProfileTitle)
	applyOpt(&cfg.ProfileUpdateHours, raw.ProfileUpdateHours)
	applyOpt(&cfg.SubPageTemplateFile, raw.SubPageTemplateFile)
	applyOpt(&cfg.MetricsIntervalSec, raw.MetricsIntervalSec)
	applyOpt(&cfg.MetricsRetentionDays, raw.MetricsRetentionDays)
	applyOpt(&cfg.IPCheckIntervalSec, raw.IPCheckIntervalSec)
	applyOpt(&cfg.AgentTimeoutSec, raw.AgentTimeoutSec)
	applyOpt(&cfg.ProbeURL, raw.ProbeURL)
	applyOpt(&cfg.SessionTTLHours, raw.SessionTTLHours)
	applyOpt(&cfg.SecureCookies, raw.SecureCookies)
	applyOpt(&cfg.TrustProxyClient, raw.TrustProxyClient)
	applyOpt(&cfg.DefaultRelayLabel, raw.DefaultRelayLabel)
	applyOpt(&cfg.DefaultExitLabel, raw.DefaultExitLabel)

	if raw.Telegram != nil {
		applyTelegramRaw(&cfg.Telegram, raw.Telegram)
	}
	return cfg
}

func applyTelegramRaw(dst *TelegramConfig, src *rawTelegramConfig) {
	applyOpt(&dst.Enabled, src.Enabled)
	applyOpt(&dst.BotTokenFile, src.BotTokenFile)
	if src.AllowedChatIDs != nil {
		dst.AllowedChatIDs = append([]int64(nil), (*src.AllowedChatIDs)...)
	}
	applyOpt(&dst.APIBaseURL, src.APIBaseURL)
}
