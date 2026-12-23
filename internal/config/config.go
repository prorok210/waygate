package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/sub"
)

// Default configuration values for waygated.
const (
	DefaultDataDir                        = "/var/lib/waygate"
	DefaultAdminListen                    = "127.0.0.1:8090"
	DefaultSubListen                      = "127.0.0.1:8091"
	DefaultProfileTitle                   = "Waygate"
	DefaultProfileUpdateHours             = 12
	DefaultMetricsIntervalSec             = 15
	DefaultMetricsRetentionDays           = 14
	DefaultIPCheckIntervalSec             = 60
	DefaultAgentTimeoutSec                = 15
	DefaultProbeURL                       = "https://api.ipify.org"
	DefaultSessionTTLHours                = 24
	DefaultSessionMaxTTLHours             = 168 // 7 days absolute max session lifetime
	DefaultSecureCookies                  = "auto"
	DefaultWebAuthnRPName                 = "Waygate"
	DefaultTelegramAPIBaseURL             = "https://api.telegram.org"
	DefaultSecurityWebhookRateLimitPerMin = 30

	MinProfileUpdateHours             = 1
	MaxProfileUpdateHours             = 720
	MinMetricsIntervalSec             = 5
	MaxMetricsIntervalSec             = 300
	MinMetricsRetentionDays           = 1
	MaxMetricsRetentionDays           = 365
	MinIPCheckIntervalSec             = 10
	MaxIPCheckIntervalSec             = 3600
	MinTransitPayloadProbeIntervalSec = 60
	MaxTransitPayloadProbeIntervalSec = 86400
	MinAgentTimeoutSec                = 1
	MaxAgentTimeoutSec                = 60
	MinSessionTTLHours                = 1
	MaxSessionTTLHours                = 720
	MaxSessionMaxTTLHours             = 2160 // 90 days absolute ceiling
	MinSecurityWebhookRateLimitPerMin = 1
	MaxSecurityWebhookRateLimitPerMin = 600
	MinSecurityWebhookSecretBytes     = 16
	MaxSecurityWebhookSecretBytes     = 512
	MaxSubMirrorURLs                  = 64
	MaxTrustedProxies                 = 64
	MaxAllowedCustomAPIOrigins        = 32
	MaxWebAuthnRPOrigins              = 16
	MaxWebAuthnRPNameRunes            = 128

	redactedValue = "[REDACTED]"
)

// TelegramConfig holds Telegram bot alert and read-only command settings.
// The loaded bot token is stored unexported and is strictly omitted from JSON,
// String(), GoString(), LogValue(), and error messages.
type TelegramConfig struct {
	Enabled        bool    `json:"enabled"`
	BotTokenFile   string  `json:"bot_token_file"`
	AllowedChatIDs []int64 `json:"allowed_chat_ids"`
	AllowedUserIDs []int64 `json:"allowed_user_ids"`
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
	return fmt.Sprintf("TelegramConfig{Enabled:%t, BotTokenFile:%q, AllowedChatCount:%d, AllowedUserCount:%d, APIBaseURL:%q, BotToken:%s}",
		t.Enabled, t.BotTokenFile, len(t.AllowedChatIDs), len(t.AllowedUserIDs), t.APIBaseURL, redactedValue)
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
		slog.Int("allowed_users", len(t.AllowedUserIDs)),
		slog.String("api_base_url", t.APIBaseURL),
		slog.String("bot_token", redactedValue),
	)
}

// SecurityWebhookConfig holds optional inbound security webhook settings.
// The webhook secret is stored unexported and is strictly omitted from JSON,
// String(), GoString(), LogValue(), and error messages.
type SecurityWebhookConfig struct {
	Enabled         bool   `json:"enabled"`
	SecretFile      string `json:"secret_file"`
	RateLimitPerMin int    `json:"rate_limit_per_min"`

	secret         string
	secretFromFile bool
}

// Secret returns the loaded or configured webhook secret (empty when disabled).
func (w *SecurityWebhookConfig) Secret() string {
	if w == nil {
		return ""
	}
	return w.secret
}

// SetSecret sets the unexported inline webhook secret programmatically.
func (w *SecurityWebhookConfig) SetSecret(secret string) {
	if w == nil {
		return
	}
	w.secret = secret
	w.secretFromFile = false
}

// LoadSecret reads SecretFile symlink-safely (Lstat + O_NOFOLLOW, regular file,
// mode <= 0600, bounded read <= 4 KiB), validates the secret format without
// leaking it in errors, caches it internally, and returns it.
func (w *SecurityWebhookConfig) LoadSecret() (string, error) {
	if w == nil {
		return "", fmt.Errorf("%w: security_webhook config is nil", ErrInvalidConfig)
	}
	if strings.TrimSpace(w.SecretFile) == "" {
		return "", fmt.Errorf("%w: security_webhook.secret_file is required", ErrInvalidConfig)
	}
	raw, err := readFileNoSymlink(w.SecretFile, MaxWebhookSecretFileBytes, true)
	if err != nil {
		return "", fmt.Errorf("config: load security_webhook secret file: %w", err)
	}
	secret := strings.TrimRight(string(raw), "\r\n")
	if err := validateWebhookSecret(secret); err != nil {
		return "", err
	}
	w.secret = secret
	w.secretFromFile = true
	return secret, nil
}

// String formats SecurityWebhookConfig safely with the webhook secret redacted.
func (w SecurityWebhookConfig) String() string {
	return fmt.Sprintf("SecurityWebhookConfig{Enabled:%t, SecretFile:%q, RateLimitPerMin:%d, Secret:%s}",
		w.Enabled, w.SecretFile, w.RateLimitPerMin, redactedValue)
}

// GoString formats SecurityWebhookConfig safely for %#v without exposing secrets.
func (w SecurityWebhookConfig) GoString() string {
	return w.String()
}

// LogValue implements slog.LogValuer with secret redaction.
func (w SecurityWebhookConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("enabled", w.Enabled),
		slog.String("secret_file", w.SecretFile),
		slog.Int("rate_limit_per_min", w.RateLimitPerMin),
		slog.String("secret", redactedValue),
	)
}

// CryptoConfig defines symmetric database encryption runtime behavior.
type CryptoConfig struct {
	StrictV2         bool `json:"strict_v2"`
	StrictV2Explicit bool `json:"-"`
}

// String formats CryptoConfig safely.
func (c CryptoConfig) String() string {
	return fmt.Sprintf("CryptoConfig{StrictV2:%t}", c.StrictV2)
}

// GoString formats CryptoConfig safely for %#v.
func (c CryptoConfig) GoString() string {
	return c.String()
}

// LogValue implements slog.LogValuer.
func (c CryptoConfig) LogValue() slog.Value {
	return slog.GroupValue(slog.Bool("strict_v2", c.StrictV2))
}

// Config defines all runtime configuration parameters for waygated.
type Config struct {
	DataDir       string         `json:"data_dir"`
	Database      DatabaseConfig `json:"database"`
	MasterKeyPath string         `json:"master_key_path"`
	Crypto        CryptoConfig   `json:"crypto"`
	PKIDir        string         `json:"pki_dir"`

	AdminListen          string `json:"admin_listen"`
	SubListen            string `json:"sub_listen"`
	AgentTunnelListen    string `json:"agent_tunnel_listen"`
	AgentTunnelPublicURL string `json:"agent_tunnel_public_url"`

	SubBaseURL          string   `json:"sub_base_url"`
	SubMirrorURLs       []string `json:"sub_mirror_urls"`
	SubPrefix           string   `json:"sub_prefix"`
	ProfileTitle        string   `json:"profile_title"`
	ProfileUpdateHours  int      `json:"profile_update_hours"`
	SubPageTemplateFile string   `json:"sub_page_template_file"`

	MetricsIntervalSec             int    `json:"metrics_interval_sec"`
	MetricsRetentionDays           int    `json:"metrics_retention_days"`
	IPCheckIntervalSec             int    `json:"ip_check_interval_sec"`
	AgentTimeoutSec                int    `json:"agent_timeout_sec"`
	ProbeURL                       string `json:"probe_url"`
	TransitPayloadProbeIntervalSec int    `json:"transit_payload_probe_interval_sec,omitempty"`
	TransitPayloadProbeBytes       int    `json:"transit_payload_probe_bytes,omitempty"`
	TransitPayloadProbeURL         string `json:"transit_payload_probe_url,omitempty"`

	SessionTTLHours         int      `json:"session_ttl_hours"`
	SessionMaxTTLHours      int      `json:"session_max_ttl_hours"`
	SecureCookies           string   `json:"secure_cookies"`
	WebAuthnRPID            string   `json:"webauthn_rp_id,omitempty"`
	WebAuthnRPOrigins       []string `json:"webauthn_rp_origins,omitempty"`
	WebAuthnRPName          string   `json:"webauthn_rp_name,omitempty"`
	TrustProxyClient        bool     `json:"trust_proxy_client"`
	TrustedProxies          []string `json:"trusted_proxies"`
	AllowUnsafeRawConfig    bool     `json:"allow_unsafe_raw_config"`
	AllowedCustomAPIOrigins []string `json:"allowed_custom_api_origins"`

	Telegram        TelegramConfig        `json:"telegram"`
	SecurityWebhook SecurityWebhookConfig `json:"security_webhook"`
}

// DefaultTrustedProxies returns a fresh copy of the default loopback CIDR list
// trusted when trust_proxy_client is enabled.
func DefaultTrustedProxies() []string {
	return []string{"127.0.0.0/8", "::1/128"}
}

// Default returns a Config populated with safe, fail-closed defaults.
// Callers must still supply Database.URL (or Database.URLFile) before Validate().
func Default() Config {
	return Config{
		DataDir:              DefaultDataDir,
		Database:             DefaultDatabaseConfig(),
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
		SessionMaxTTLHours:   DefaultSessionMaxTTLHours,
		SecureCookies:        DefaultSecureCookies,
		WebAuthnRPName:       DefaultWebAuthnRPName,
		TrustProxyClient:     false,
		TrustedProxies:       DefaultTrustedProxies(),
		Telegram: TelegramConfig{
			APIBaseURL: DefaultTelegramAPIBaseURL,
		},
		SecurityWebhook: SecurityWebhookConfig{
			RateLimitPerMin: DefaultSecurityWebhookRateLimitPerMin,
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
	if err := c.validateDatabase(); err != nil {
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
	if err := c.validateAuth(); err != nil {
		return err
	}
	if err := c.validateAllowedCustomAPIOrigins(); err != nil {
		return err
	}
	if err := c.validateTelegram(); err != nil {
		return err
	}
	return c.validateSecurityWebhook()
}

func (c *Config) validatePaths() error {
	for _, field := range []struct {
		name string
		val  string
	}{
		{"data_dir", c.DataDir},
		{"master_key_path", c.MasterKeyPath},
		{"pki_dir", c.PKIDir},
	} {
		if err := validateConfigPathField(field.name, field.val); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) validateListeners() error {
	adminAddr, err := parseListenAddr(c.AdminListen)
	if err != nil {
		return fmt.Errorf("admin_listen: %w", err)
	}
	subAddr, err := parseListenAddr(c.SubListen)
	if err != nil {
		return fmt.Errorf("sub_listen: %w", err)
	}
	if adminAddr.conflictsWith(subAddr) {
		return fmt.Errorf("%w: admin_listen and sub_listen must be distinct listeners", ErrInvalidListenAddr)
	}
	if strings.TrimSpace(c.AgentTunnelListen) != "" {
		tunnelAddr, terr := parseListenAddr(c.AgentTunnelListen)
		if terr != nil {
			return fmt.Errorf("agent_tunnel_listen: %w", terr)
		}
		if adminAddr.conflictsWith(tunnelAddr) || subAddr.conflictsWith(tunnelAddr) {
			return fmt.Errorf("%w: agent_tunnel_listen must be distinct from admin_listen and sub_listen", ErrInvalidListenAddr)
		}
	}
	if strings.TrimSpace(c.AgentTunnelPublicURL) != "" {
		norm, uerr := validateTunnelPublicURL(c.AgentTunnelPublicURL)
		if uerr != nil {
			return fmt.Errorf("agent_tunnel_public_url: %w", uerr)
		}
		c.AgentTunnelPublicURL = norm
	}
	return nil
}

func (c *Config) validateSubscriptionAndProfile() error {
	if c.SubBaseURL != "" {
		if err := validatePublicHTTPSOrigin(c.SubBaseURL); err != nil {
			return fmt.Errorf("sub_base_url: %w", err)
		}
		normBase, err := sub.ValidateBaseURL(c.SubBaseURL)
		if err != nil {
			return fmt.Errorf("sub_base_url: %w: %w", ErrInvalidConfig, err)
		}
		c.SubBaseURL = normBase
	}
	if len(c.SubMirrorURLs) > 0 {
		mirrors, err := validateSubMirrorURLs(c.SubMirrorURLs, c.SubBaseURL)
		if err != nil {
			return err
		}
		c.SubMirrorURLs = mirrors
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
	return c.validateTransitPayloadProbe()
}

func (c *Config) validateTransitPayloadProbe() error {
	if c.TransitPayloadProbeIntervalSec != 0 {
		if err := validateIntRange(
			"transit_payload_probe_interval_sec",
			c.TransitPayloadProbeIntervalSec,
			MinTransitPayloadProbeIntervalSec,
			MaxTransitPayloadProbeIntervalSec,
		); err != nil {
			return err
		}
	}
	if c.TransitPayloadProbeBytes != 0 {
		if err := validateIntRange(
			"transit_payload_probe_bytes",
			c.TransitPayloadProbeBytes,
			proto.MinTransitPayloadBytes,
			proto.MaxTransitPayloadBytes,
		); err != nil {
			return err
		}
	}
	if trimmed := strings.TrimSpace(c.TransitPayloadProbeURL); trimmed != "" {
		if trimmed != c.TransitPayloadProbeURL {
			return fmt.Errorf("%w: transit_payload_probe_url must not have surrounding whitespace", ErrInvalidConfig)
		}
		if err := ValidatePublicURL(trimmed); err != nil {
			return fmt.Errorf("transit_payload_probe_url: %w", err)
		}
	}
	return nil
}

func (c *Config) validateAuth() error {
	if err := validateIntRange("session_ttl_hours", c.SessionTTLHours, MinSessionTTLHours, MaxSessionTTLHours); err != nil {
		return err
	}
	if err := validateIntRange("session_max_ttl_hours", c.SessionMaxTTLHours, MinSessionTTLHours, MaxSessionMaxTTLHours); err != nil {
		return err
	}
	if c.SessionMaxTTLHours < c.SessionTTLHours {
		return fmt.Errorf("%w: session_max_ttl_hours (%d) must be >= session_ttl_hours (%d)", ErrInvalidConfig, c.SessionMaxTTLHours, c.SessionTTLHours)
	}
	c.SecureCookies = strings.ToLower(strings.TrimSpace(c.SecureCookies))
	switch c.SecureCookies {
	case "auto", "always", "never":
	default:
		return fmt.Errorf("%w: secure_cookies must be auto, always, or never", ErrInvalidConfig)
	}
	if _, err := ParseTrustedProxies(c.TrustedProxies); err != nil {
		return err
	}
	return c.validateWebAuthn()
}

// ParsedTrustedProxies parses Config.TrustedProxies into canonical masked netip.Prefix entries.
func (c *Config) ParsedTrustedProxies() ([]netip.Prefix, error) {
	if c == nil {
		return nil, nil
	}
	return ParseTrustedProxies(c.TrustedProxies)
}

func (c *Config) validateAllowedCustomAPIOrigins() error {
	if len(c.AllowedCustomAPIOrigins) == 0 {
		return nil
	}
	origins, err := ValidateAllowedCustomAPIOrigins(c.AllowedCustomAPIOrigins)
	if err != nil {
		return err
	}
	c.AllowedCustomAPIOrigins = origins
	return nil
}

func (c *Config) validateTelegram() error {
	if c.Telegram.APIBaseURL == "" {
		c.Telegram.APIBaseURL = DefaultTelegramAPIBaseURL
	}
	if err := validatePublicHTTPSBaseURL(c.Telegram.APIBaseURL); err != nil {
		return fmt.Errorf("telegram.api_base_url: %w", err)
	}
	c.Telegram.APIBaseURL = strings.TrimRight(c.Telegram.APIBaseURL, "/")

	for _, id := range c.Telegram.AllowedUserIDs {
		if id <= 0 {
			return fmt.Errorf("%w: telegram.allowed_user_ids must contain positive user IDs", ErrInvalidConfig)
		}
	}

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

func (c *Config) validateSecurityWebhook() error {
	if err := validateIntRange(
		"security_webhook.rate_limit_per_min",
		c.SecurityWebhook.RateLimitPerMin,
		MinSecurityWebhookRateLimitPerMin,
		MaxSecurityWebhookRateLimitPerMin,
	); err != nil {
		return err
	}

	if !c.SecurityWebhook.Enabled {
		c.SecurityWebhook.secret = ""
		c.SecurityWebhook.secretFromFile = false
		return nil
	}

	hasFile := strings.TrimSpace(c.SecurityWebhook.SecretFile) != ""
	if !hasFile && c.SecurityWebhook.secretFromFile {
		// SecretFile was cleared after an earlier LoadSecret(); drop the stale file-loaded secret.
		c.SecurityWebhook.secret = ""
		c.SecurityWebhook.secretFromFile = false
	}
	hasInline := c.SecurityWebhook.secret != "" && !c.SecurityWebhook.secretFromFile
	if hasFile && hasInline {
		return fmt.Errorf("%w: security_webhook.secret_file and security_webhook.secret are mutually exclusive", ErrInvalidConfig)
	}
	if !hasFile && !hasInline {
		return fmt.Errorf("%w: security_webhook requires secret_file or secret when enabled", ErrInvalidConfig)
	}
	if hasFile {
		if err := validateConfigPathField("security_webhook.secret_file", c.SecurityWebhook.SecretFile); err != nil {
			return err
		}
		_, err := c.SecurityWebhook.LoadSecret()
		return err
	}
	return validateWebhookSecret(c.SecurityWebhook.secret)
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
		"Config{DataDir:%q, Database:%s, MasterKeyPath:%q, PKIDir:%q, AdminListen:%q, SubListen:%q, AgentTunnelListen:%q, AgentTunnelPublicURL:%q, SubBaseURL:%q, SubMirrorURLs:%q, SubPrefix:%q, ProfileTitle:%q, ProfileUpdateHours:%d, SubPageTemplateFile:%q, MetricsIntervalSec:%d, MetricsRetentionDays:%d, IPCheckIntervalSec:%d, AgentTimeoutSec:%d, ProbeURL:%q, TransitPayloadProbeIntervalSec:%d, TransitPayloadProbeBytes:%d, TransitPayloadProbeURL:%q, SessionTTLHours:%d, SecureCookies:%q, WebAuthnRPID:%q, WebAuthnRPOrigins:%q, WebAuthnRPName:%q, TrustProxyClient:%t, TrustedProxies:%q, AllowUnsafeRawConfig:%t, AllowedCustomAPIOrigins:%q, Crypto:%s, Telegram:%s, SecurityWebhook:%s}",
		c.DataDir, c.Database.String(), c.MasterKeyPath, c.PKIDir,
		c.AdminListen, c.SubListen, c.AgentTunnelListen, c.AgentTunnelPublicURL,
		c.SubBaseURL, c.SubMirrorURLs, subPrefixDisplay,
		c.ProfileTitle, c.ProfileUpdateHours, c.SubPageTemplateFile,
		c.MetricsIntervalSec, c.MetricsRetentionDays, c.IPCheckIntervalSec,
		c.AgentTimeoutSec, c.ProbeURL,
		c.TransitPayloadProbeIntervalSec, c.TransitPayloadProbeBytes, c.TransitPayloadProbeURL,
		c.SessionTTLHours, c.SecureCookies, c.WebAuthnRPID, c.WebAuthnRPOrigins, c.WebAuthnRPName, c.TrustProxyClient, c.TrustedProxies,
		c.AllowUnsafeRawConfig, c.AllowedCustomAPIOrigins,
		c.Crypto.String(),
		c.Telegram.String(), c.SecurityWebhook.String(),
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
		slog.Any("database", c.Database),
		slog.String("admin_listen", c.AdminListen),
		slog.String("sub_listen", c.SubListen),
		slog.String("agent_tunnel_listen", c.AgentTunnelListen),
		slog.String("agent_tunnel_public_url", c.AgentTunnelPublicURL),
		slog.String("sub_base_url", c.SubBaseURL),
		slog.Any("sub_mirror_urls", c.SubMirrorURLs),
		slog.String("sub_prefix", subPrefixDisplay),
		slog.String("sub_page_template_file", c.SubPageTemplateFile),
		slog.Int("metrics_interval_sec", c.MetricsIntervalSec),
		slog.Int("metrics_retention_days", c.MetricsRetentionDays),
		slog.Int("ip_check_interval_sec", c.IPCheckIntervalSec),
		slog.Int("agent_timeout_sec", c.AgentTimeoutSec),
		slog.String("probe_url", c.ProbeURL),
		slog.Int("transit_payload_probe_interval_sec", c.TransitPayloadProbeIntervalSec),
		slog.Int("transit_payload_probe_bytes", c.TransitPayloadProbeBytes),
		slog.String("transit_payload_probe_url", c.TransitPayloadProbeURL),
		slog.Int("session_ttl_hours", c.SessionTTLHours),
		slog.String("secure_cookies", c.SecureCookies),
		slog.String("webauthn_rp_id", c.WebAuthnRPID),
		slog.Any("webauthn_rp_origins", c.WebAuthnRPOrigins),
		slog.String("webauthn_rp_name", c.WebAuthnRPName),
		slog.Bool("trust_proxy_client", c.TrustProxyClient),
		slog.Any("trusted_proxies", c.TrustedProxies),
		slog.Bool("allow_unsafe_raw_config", c.AllowUnsafeRawConfig),
		slog.Any("allowed_custom_api_origins", c.AllowedCustomAPIOrigins),
		slog.Any("crypto", c.Crypto),
		slog.Any("telegram", c.Telegram),
		slog.Any("security_webhook", c.SecurityWebhook),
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

// TransitPayloadProbeInterval returns TransitPayloadProbeIntervalSec as a time.Duration.
func (c *Config) TransitPayloadProbeInterval() time.Duration {
	return time.Duration(c.TransitPayloadProbeIntervalSec) * time.Second
}

// AgentTimeout returns AgentTimeoutSec as a time.Duration.
func (c *Config) AgentTimeout() time.Duration {
	return time.Duration(c.AgentTimeoutSec) * time.Second
}

// SessionTTL returns SessionTTLHours as a time.Duration.
func (c *Config) SessionTTL() time.Duration {
	return time.Duration(c.SessionTTLHours) * time.Hour
}

// SessionMaxTTL returns SessionMaxTTLHours as a time.Duration.
func (c *Config) SessionMaxTTL() time.Duration {
	return time.Duration(c.SessionMaxTTLHours) * time.Hour
}

type rawTelegramConfig struct {
	Enabled        *bool    `json:"enabled"`
	BotTokenFile   *string  `json:"bot_token_file"`
	AllowedChatIDs *[]int64 `json:"allowed_chat_ids"`
	AllowedUserIDs *[]int64 `json:"allowed_user_ids"`
	APIBaseURL     *string  `json:"api_base_url"`

	// LegacyAllowMutations is accepted and ignored on decode so existing
	// waygated.json files upgrade cleanly without failing strict JSON decoding.
	LegacyAllowMutations *bool `json:"allow_mutations"`
}

type rawSecurityWebhookConfig struct {
	Enabled         *bool   `json:"enabled"`
	SecretFile      *string `json:"secret_file"`
	Secret          *string `json:"secret"`
	RateLimitPerMin *int    `json:"rate_limit_per_min"`
}

type rawCryptoConfig struct {
	StrictV2 *bool `json:"strict_v2"`
}

type rawConfig struct {
	DataDir                        *string                   `json:"data_dir"`
	Database                       *rawDatabaseConfig        `json:"database"`
	MasterKeyPath                  *string                   `json:"master_key_path"`
	Crypto                         *rawCryptoConfig          `json:"crypto"`
	PKIDir                         *string                   `json:"pki_dir"`
	AdminListen                    *string                   `json:"admin_listen"`
	SubListen                      *string                   `json:"sub_listen"`
	AgentTunnelListen              *string                   `json:"agent_tunnel_listen"`
	AgentTunnelPublicURL           *string                   `json:"agent_tunnel_public_url"`
	SubBaseURL                     *string                   `json:"sub_base_url"`
	SubMirrorURLs                  *[]string                 `json:"sub_mirror_urls"`
	SubPrefix                      *string                   `json:"sub_prefix"`
	ProfileTitle                   *string                   `json:"profile_title"`
	ProfileUpdateHours             *int                      `json:"profile_update_hours"`
	SubPageTemplateFile            *string                   `json:"sub_page_template_file"`
	MetricsIntervalSec             *int                      `json:"metrics_interval_sec"`
	MetricsRetentionDays           *int                      `json:"metrics_retention_days"`
	IPCheckIntervalSec             *int                      `json:"ip_check_interval_sec"`
	AgentTimeoutSec                *int                      `json:"agent_timeout_sec"`
	ProbeURL                       *string                   `json:"probe_url"`
	TransitPayloadProbeIntervalSec *int                      `json:"transit_payload_probe_interval_sec"`
	TransitPayloadProbeBytes       *int                      `json:"transit_payload_probe_bytes"`
	TransitPayloadProbeURL         *string                   `json:"transit_payload_probe_url"`
	SessionTTLHours                *int                      `json:"session_ttl_hours"`
	SessionMaxTTLHours             *int                      `json:"session_max_ttl_hours"`
	SecureCookies                  *string                   `json:"secure_cookies"`
	WebAuthnRPID                   *string                   `json:"webauthn_rp_id"`
	WebAuthnRPOrigins              *[]string                 `json:"webauthn_rp_origins"`
	WebAuthnRPName                 *string                   `json:"webauthn_rp_name"`
	TrustProxyClient               *bool                     `json:"trust_proxy_client"`
	TrustedProxies                 *[]string                 `json:"trusted_proxies"`
	AllowUnsafeRawConfig           *bool                     `json:"allow_unsafe_raw_config"`
	AllowedCustomAPIOrigins        *[]string                 `json:"allowed_custom_api_origins"`
	Telegram                       *rawTelegramConfig        `json:"telegram"`
	SecurityWebhook                *rawSecurityWebhookConfig `json:"security_webhook"`

	// LegacyProvidersDir is accepted and ignored on decode so existing
	// waygated.json files upgrade cleanly without failing strict JSON decoding.
	LegacyProvidersDir *string `json:"providers_dir"`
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
	if err := applyBoolEnvOverride("WAYGATE_ALLOW_UNSAFE_RAW_CONFIG", &raw.AllowUnsafeRawConfig, lookup); err != nil {
		return err
	}
	if v, ok := lookup("WAYGATE_SUB_MIRROR_URLS"); ok {
		urls, err := parseStringCSVList(v, "sub_mirror_urls")
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_SUB_MIRROR_URLS: %w", ErrInvalidConfig, err)
		}
		raw.SubMirrorURLs = &urls
	}
	if v, ok := lookup("WAYGATE_TRUSTED_PROXIES"); ok {
		cidrs, err := parseCIDRList(v)
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_TRUSTED_PROXIES: %w", ErrInvalidConfig, err)
		}
		raw.TrustedProxies = &cidrs
	}
	if v, ok := lookup("WAYGATE_ALLOWED_CUSTOM_API_ORIGINS"); ok {
		origins, err := parseStringCSVList(v, "allowed_custom_api_origins")
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_ALLOWED_CUSTOM_API_ORIGINS: %w", ErrInvalidConfig, err)
		}
		raw.AllowedCustomAPIOrigins = &origins
	}
	if v, ok := lookup("WAYGATE_WEBAUTHN_RP_ORIGINS"); ok {
		origins, err := parseStringCSVList(v, "webauthn_rp_origins")
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_WEBAUTHN_RP_ORIGINS: %w", ErrInvalidConfig, err)
		}
		raw.WebAuthnRPOrigins = &origins
	}
	if err := applyDatabaseEnvOverrides(raw, lookup); err != nil {
		return err
	}
	if err := applyCryptoEnvOverrides(raw, lookup); err != nil {
		return err
	}
	if err := applyTelegramEnvOverrides(raw, lookup); err != nil {
		return err
	}
	return applySecurityWebhookEnvOverrides(raw, lookup)
}

func applyStringEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) {
	bindings := []struct {
		env    string
		target **string
	}{
		{"WAYGATE_DATA_DIR", &raw.DataDir},
		{"WAYGATE_MASTER_KEY_PATH", &raw.MasterKeyPath},
		{"WAYGATE_PKI_DIR", &raw.PKIDir},
		{"WAYGATE_ADMIN_LISTEN", &raw.AdminListen},
		{"WAYGATE_SUB_LISTEN", &raw.SubListen},
		{"WAYGATE_AGENT_TUNNEL_LISTEN", &raw.AgentTunnelListen},
		{"WAYGATE_AGENT_TUNNEL_PUBLIC_URL", &raw.AgentTunnelPublicURL},
		{"WAYGATE_SUB_BASE_URL", &raw.SubBaseURL},
		{"WAYGATE_SUB_PREFIX", &raw.SubPrefix},
		{"WAYGATE_PROFILE_TITLE", &raw.ProfileTitle},
		{"WAYGATE_SUB_PAGE_TEMPLATE_FILE", &raw.SubPageTemplateFile},
		{"WAYGATE_PROBE_URL", &raw.ProbeURL},
		{"WAYGATE_TRANSIT_PAYLOAD_PROBE_URL", &raw.TransitPayloadProbeURL},
		{"WAYGATE_SECURE_COOKIES", &raw.SecureCookies},
		{"WAYGATE_WEBAUTHN_RP_ID", &raw.WebAuthnRPID},
		{"WAYGATE_WEBAUTHN_RP_NAME", &raw.WebAuthnRPName},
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
		{"WAYGATE_TRANSIT_PAYLOAD_PROBE_INTERVAL_SEC", &raw.TransitPayloadProbeIntervalSec},
		{"WAYGATE_TRANSIT_PAYLOAD_PROBE_BYTES", &raw.TransitPayloadProbeBytes},
		{"WAYGATE_SESSION_TTL_HOURS", &raw.SessionTTLHours},
		{"WAYGATE_SESSION_MAX_TTL_HOURS", &raw.SessionMaxTTLHours},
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
	if v, ok := lookup("WAYGATE_TELEGRAM_ALLOWED_USER_IDS"); ok {
		ids, err := parseChatIDList(v)
		if err != nil {
			return fmt.Errorf("%w: invalid WAYGATE_TELEGRAM_ALLOWED_USER_IDS: %w", ErrInvalidConfig, err)
		}
		ensureTG().AllowedUserIDs = &ids
	}
	return nil
}

func applySecurityWebhookEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	ensureWH := func() *rawSecurityWebhookConfig {
		if raw.SecurityWebhook == nil {
			raw.SecurityWebhook = &rawSecurityWebhookConfig{}
		}
		return raw.SecurityWebhook
	}
	if v, ok := lookup("WAYGATE_SECURITY_WEBHOOK_ENABLED"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid boolean in WAYGATE_SECURITY_WEBHOOK_ENABLED", ErrInvalidConfig)
		}
		ensureWH().Enabled = &b
	}
	if v, ok := lookup("WAYGATE_SECURITY_WEBHOOK_SECRET_FILE"); ok {
		val := v
		ensureWH().SecretFile = &val
	}
	if v, ok := lookup("WAYGATE_SECURITY_WEBHOOK_SECRET"); ok {
		val := v
		ensureWH().Secret = &val
	}
	if v, ok := lookup("WAYGATE_SECURITY_WEBHOOK_RATE_LIMIT_PER_MIN"); ok {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid integer in WAYGATE_SECURITY_WEBHOOK_RATE_LIMIT_PER_MIN", ErrInvalidConfig)
		}
		ensureWH().RateLimitPerMin = &n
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

func parseStringCSVList(raw, label string) ([]string, error) {
	if containsControl(raw) {
		return nil, fmt.Errorf("%s list must not contain control characters", label)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}, nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			return nil, fmt.Errorf("empty %s entry", label)
		}
		out = append(out, s)
	}
	return out, nil
}

func parseCIDRList(raw string) ([]string, error) {
	if containsControl(raw) {
		return nil, errors.New("CIDR list must not contain control characters")
	}
	trimmed := strings.Trim(raw, " ")
	if trimmed == "" {
		return []string{}, nil
	}
	parts := strings.Split(trimmed, ",")
	cidrs := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.Trim(p, " ")
		if s == "" {
			return nil, errors.New("empty CIDR entry")
		}
		cidrs = append(cidrs, s)
	}
	return cidrs, nil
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
		cfg.MasterKeyPath = filepath.Join(cfg.DataDir, "master.key")
		cfg.PKIDir = filepath.Join(cfg.DataDir, "pki")
	}
	if raw.Database != nil {
		applyDatabaseRaw(&cfg.Database, raw.Database)
	}
	applyOpt(&cfg.MasterKeyPath, raw.MasterKeyPath)
	applyOpt(&cfg.PKIDir, raw.PKIDir)
	applyOpt(&cfg.AdminListen, raw.AdminListen)
	applyOpt(&cfg.SubListen, raw.SubListen)
	applyOpt(&cfg.AgentTunnelListen, raw.AgentTunnelListen)
	applyOpt(&cfg.AgentTunnelPublicURL, raw.AgentTunnelPublicURL)
	applyOpt(&cfg.SubBaseURL, raw.SubBaseURL)
	if raw.SubMirrorURLs != nil {
		cfg.SubMirrorURLs = append([]string{}, (*raw.SubMirrorURLs)...)
	}
	applyOpt(&cfg.SubPrefix, raw.SubPrefix)
	applyOpt(&cfg.ProfileTitle, raw.ProfileTitle)
	applyOpt(&cfg.ProfileUpdateHours, raw.ProfileUpdateHours)
	applyOpt(&cfg.SubPageTemplateFile, raw.SubPageTemplateFile)
	applyOpt(&cfg.MetricsIntervalSec, raw.MetricsIntervalSec)
	applyOpt(&cfg.MetricsRetentionDays, raw.MetricsRetentionDays)
	applyOpt(&cfg.IPCheckIntervalSec, raw.IPCheckIntervalSec)
	applyOpt(&cfg.AgentTimeoutSec, raw.AgentTimeoutSec)
	applyOpt(&cfg.ProbeURL, raw.ProbeURL)
	applyOpt(&cfg.TransitPayloadProbeIntervalSec, raw.TransitPayloadProbeIntervalSec)
	applyOpt(&cfg.TransitPayloadProbeBytes, raw.TransitPayloadProbeBytes)
	applyOpt(&cfg.TransitPayloadProbeURL, raw.TransitPayloadProbeURL)
	applyOpt(&cfg.SessionTTLHours, raw.SessionTTLHours)
	if raw.SessionMaxTTLHours != nil {
		cfg.SessionMaxTTLHours = *raw.SessionMaxTTLHours
	} else if cfg.SessionMaxTTLHours < cfg.SessionTTLHours {
		// Preserve backwards compatibility when session_ttl_hours exceeds 7d default without explicit max.
		cfg.SessionMaxTTLHours = cfg.SessionTTLHours
	}
	applyOpt(&cfg.SecureCookies, raw.SecureCookies)
	applyOpt(&cfg.WebAuthnRPID, raw.WebAuthnRPID)
	if raw.WebAuthnRPOrigins != nil {
		cfg.WebAuthnRPOrigins = append([]string{}, (*raw.WebAuthnRPOrigins)...)
	}
	applyOpt(&cfg.WebAuthnRPName, raw.WebAuthnRPName)
	applyOpt(&cfg.TrustProxyClient, raw.TrustProxyClient)
	if raw.TrustedProxies != nil {
		cfg.TrustedProxies = append([]string{}, (*raw.TrustedProxies)...)
	}
	applyOpt(&cfg.AllowUnsafeRawConfig, raw.AllowUnsafeRawConfig)
	if raw.AllowedCustomAPIOrigins != nil {
		cfg.AllowedCustomAPIOrigins = append([]string{}, (*raw.AllowedCustomAPIOrigins)...)
	}

	if raw.Crypto != nil {
		applyCryptoRaw(&cfg.Crypto, raw.Crypto)
	}
	if raw.Telegram != nil {
		applyTelegramRaw(&cfg.Telegram, raw.Telegram)
	}
	if raw.SecurityWebhook != nil {
		applySecurityWebhookRaw(&cfg.SecurityWebhook, raw.SecurityWebhook)
	}
	return cfg
}

func applyTelegramRaw(dst *TelegramConfig, src *rawTelegramConfig) {
	applyOpt(&dst.Enabled, src.Enabled)
	applyOpt(&dst.BotTokenFile, src.BotTokenFile)
	if src.AllowedChatIDs != nil {
		dst.AllowedChatIDs = append([]int64(nil), (*src.AllowedChatIDs)...)
	}
	if src.AllowedUserIDs != nil {
		dst.AllowedUserIDs = append([]int64(nil), (*src.AllowedUserIDs)...)
	}
	applyOpt(&dst.APIBaseURL, src.APIBaseURL)
}

func applySecurityWebhookRaw(dst *SecurityWebhookConfig, src *rawSecurityWebhookConfig) {
	applyOpt(&dst.Enabled, src.Enabled)
	applyOpt(&dst.SecretFile, src.SecretFile)
	if src.Secret != nil {
		dst.SetSecret(*src.Secret)
	}
	applyOpt(&dst.RateLimitPerMin, src.RateLimitPerMin)
}

func applyCryptoEnvOverrides(raw *rawConfig, lookup func(string) (string, bool)) error {
	if v, ok := lookup("WAYGATE_CRYPTO_STRICT_V2"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("%w: invalid boolean in WAYGATE_CRYPTO_STRICT_V2", ErrInvalidConfig)
		}
		if raw.Crypto == nil {
			raw.Crypto = &rawCryptoConfig{}
		}
		raw.Crypto.StrictV2 = &b
	}
	return nil
}

func applyCryptoRaw(dst *CryptoConfig, src *rawCryptoConfig) {
	if src.StrictV2 != nil {
		dst.StrictV2 = *src.StrictV2
		dst.StrictV2Explicit = true
	}
}
