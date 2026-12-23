package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/crypto"
	driverxray "github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/sub"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	appSettingGeneralKey          = "general"
	appSettingTelegramKey         = "telegram"
	appSettingSubscriptionPageKey = "subscription_page"
	appSettingCoreSettingsKey     = "core_settings"

	maxClientTemplateBytes = 256 * 1024
)

var errSettingsValidation = errors.New("server: invalid settings")

// TelegramRuntimeConfig holds decrypted runtime Telegram settings passed to hot-reload hooks.
type TelegramRuntimeConfig struct {
	Enabled           bool
	BotToken          string
	AllowedChatIDs    []int64
	AllowedUserIDs    []int64
	APIBaseURL        string
	AllowLoopbackHTTP bool
}

// String redacts BotToken when formatted.
func (c TelegramRuntimeConfig) String() string {
	return fmt.Sprintf("TelegramRuntimeConfig{Enabled:%t, AllowedChats:%d, AllowedUsers:%d, APIBaseURL:%q, BotToken:[REDACTED]}",
		c.Enabled, len(c.AllowedChatIDs), len(c.AllowedUserIDs), c.APIBaseURL)
}

// UpdateGeneralSettingsRequest updates runtime profile and subscription URL defaults.
type UpdateGeneralSettingsRequest struct {
	ProfileTitle       string    `json:"profile_title"`
	ProfileUpdateHours int       `json:"profile_update_hours"`
	SubBaseURL         string    `json:"sub_base_url"`
	SubMirrorURLs      *[]string `json:"sub_mirror_urls,omitempty"`
	SubPrefix          string    `json:"sub_prefix"`
}

// UpdateTelegramSettingsRequest updates runtime Telegram notification and bot settings.
type UpdateTelegramSettingsRequest struct {
	Enabled        bool     `json:"enabled"`
	BotToken       string   `json:"bot_token"`
	ClearToken     bool     `json:"clear_token"`
	AllowedChatIDs []int64  `json:"allowed_chat_ids"`
	AllowedUserIDs *[]int64 `json:"allowed_user_ids,omitempty"`
	APIBaseURL     string   `json:"api_base_url"`
}

// UpdateCoreSettingsRequest updates global core transport defaults and default client subscription templates.
type UpdateCoreSettingsRequest struct {
	DefaultFingerprint *string `json:"default_fingerprint"`
	XHTTPPath          *string `json:"xhttp_path"`
	XHTTPMode          *string `json:"xhttp_mode"`
	XPaddingBytes      *string `json:"x_padding_bytes"`
	ClashTemplate      *string `json:"clash_template"`
	SingboxTemplate    *string `json:"singbox_template"`
	XrayJSONTemplate   *string `json:"xray_json_template"`
}

// RuntimeSettingsConfig configures RuntimeSettingsManager initialization and hot-reload hooks.
type RuntimeSettingsConfig struct {
	Store                     *store.Store
	Cipher                    auth.Cipher
	ProviderCatalog           ProviderCatalog
	General                   clustersync.GeneralSettings
	Telegram                  TelegramRuntimeConfig
	SubPageTemplateHTML       string
	AllowLoopbackTelegramHTTP bool
	AllowedCustomAPIOrigins   []string
	ValidateTelegram          func(TelegramRuntimeConfig) error
	OnTelegramReload          func(context.Context, TelegramRuntimeConfig) error
}

type persistedGeneralSettings struct {
	ProfileTitle       string    `json:"profile_title"`
	ProfileUpdateHours int       `json:"profile_update_hours"`
	SubBaseURL         string    `json:"sub_base_url"`
	SubMirrorURLs      *[]string `json:"sub_mirror_urls,omitempty"`
	SubPrefix          string    `json:"sub_prefix"`
}

type persistedTelegramSettings struct {
	Enabled        bool    `json:"enabled"`
	AllowedChatIDs []int64 `json:"allowed_chat_ids"`
	AllowedUserIDs []int64 `json:"allowed_user_ids,omitempty"`
	APIBaseURL     string  `json:"api_base_url"`
}

// RuntimeSettingsManager manages runtime general, Telegram, and subscription-page settings
// backed by PostgreSQL app_settings with fail-closed validation and static config fallback.
type RuntimeSettingsManager struct {
	store                     *store.Store
	cipher                    auth.Cipher
	allowLoopbackTelegramHTTP bool
	allowedCustomAPIOrigins   []string
	allowedCustomAPIOriginSet map[string]struct{}
	fallbackTemplateHTML      string
	validateTelegramFn        func(TelegramRuntimeConfig) error
	onTelegramReloadFn        func(context.Context, TelegramRuntimeConfig) error

	updateMu             sync.Mutex
	mu                   sync.RWMutex
	providerCatalog      ProviderCatalog
	general              clustersync.GeneralSettings
	managedMirrorURLs    []string
	onSubPrefixChangedFn func(ctx context.Context)
	telegram             TelegramRuntimeConfig
	pageCfg              sub.PageConfig
	coreSettings         CoreSettingsDTO
	mirrorSettings       persistedMirrorSettings
}

// NewRuntimeSettingsManager initializes runtime settings from cfg defaults overlaid with
// any persisted rows in PostgreSQL app_settings.
func NewRuntimeSettingsManager(cfg RuntimeSettingsConfig) (*RuntimeSettingsManager, error) {
	if cfg.Store == nil {
		return nil, errors.New("server: store is required for runtime settings")
	}
	allowedOrigins, allowedOriginSet, err := normalizeServerAllowedCustomAPIOrigins(cfg.AllowedCustomAPIOrigins)
	if err != nil {
		return nil, err
	}
	general := normalizeGeneralDefaults(cfg.General)
	tg := normalizeTelegramDefaults(cfg.Telegram, cfg.AllowLoopbackTelegramHTTP)

	m := &RuntimeSettingsManager{
		store:                     cfg.Store,
		cipher:                    cfg.Cipher,
		providerCatalog:           cfg.ProviderCatalog,
		allowLoopbackTelegramHTTP: cfg.AllowLoopbackTelegramHTTP,
		allowedCustomAPIOrigins:   allowedOrigins,
		allowedCustomAPIOriginSet: allowedOriginSet,
		fallbackTemplateHTML:      cfg.SubPageTemplateHTML,
		validateTelegramFn:        cfg.ValidateTelegram,
		onTelegramReloadFn:        cfg.OnTelegramReload,
		general:                   general,
		telegram:                  tg,
		coreSettings:              defaultCoreSettings(),
		mirrorSettings:            defaultPersistedMirrorSettings(),
	}
	if err := m.loadPersisted(context.Background()); err != nil {
		return nil, err
	}
	redact.SetSubPrefix(m.general.SubPrefix)
	return m, nil
}

func normalizeGeneralDefaults(in clustersync.GeneralSettings) clustersync.GeneralSettings {
	out := in
	if strings.TrimSpace(out.ProfileTitle) == "" {
		out.ProfileTitle = config.DefaultProfileTitle
	}
	if out.ProfileUpdateHours <= 0 {
		out.ProfileUpdateHours = config.DefaultProfileUpdateHours
	}
	if normBase, err := clustersync.NormalizeSubBaseURL(out.SubBaseURL); err == nil {
		out.SubBaseURL = normBase
	}
	if normMirrors, err := clustersync.NormalizeSubMirrorURLs(out.SubMirrorURLs, out.SubBaseURL); err == nil {
		out.SubMirrorURLs = normMirrors
	} else {
		out.SubMirrorURLs = nil
	}
	if normPfx, err := clustersync.NormalizeSubPrefix(out.SubPrefix); err == nil {
		out.SubPrefix = normPfx
	}
	return out
}

func normalizeTelegramDefaults(in TelegramRuntimeConfig, allowLoopback bool) TelegramRuntimeConfig {
	out := in
	out.APIBaseURL = strings.TrimRight(strings.TrimSpace(out.APIBaseURL), "/")
	if out.APIBaseURL == "" {
		out.APIBaseURL = config.DefaultTelegramAPIBaseURL
	}
	if allowLoopback {
		out.AllowLoopbackHTTP = true
	}
	out.AllowedChatIDs = append([]int64(nil), in.AllowedChatIDs...)
	out.AllowedUserIDs = append([]int64(nil), in.AllowedUserIDs...)
	return out
}

func (m *RuntimeSettingsManager) loadPersisted(ctx context.Context) error {
	if err := m.loadPersistedGeneral(ctx); err != nil {
		return err
	}
	if err := m.loadPersistedTelegram(ctx); err != nil {
		return err
	}
	if err := m.loadPersistedPage(ctx); err != nil {
		return err
	}
	if err := m.loadPersistedCoreSettings(ctx); err != nil {
		return err
	}
	return m.loadPersistedMirrorSettings(ctx)
}

func (m *RuntimeSettingsManager) loadPersistedGeneral(ctx context.Context) error {
	row, err := m.store.GetAppSetting(ctx, appSettingGeneralKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load general app setting: %w", err)
	}
	var saved persistedGeneralSettings
	if err := json.Unmarshal([]byte(row.ValueJSON), &saved); err != nil {
		return fmt.Errorf("decode general app setting: %w", err)
	}
	subPrefix := saved.SubPrefix
	if strings.TrimSpace(subPrefix) == "" {
		subPrefix = m.general.SubPrefix
	}
	var mirrorURLs []string
	if saved.SubMirrorURLs != nil {
		if normMirrors, normErr := clustersync.NormalizeSubMirrorURLs(*saved.SubMirrorURLs, saved.SubBaseURL); normErr == nil {
			mirrorURLs = normMirrors
		}
	} else {
		mirrorURLs = filterMirrorsExcludingPrimary(m.general.SubMirrorURLs, saved.SubBaseURL)
	}
	m.general = clustersync.GeneralSettings{
		ProfileTitle:       saved.ProfileTitle,
		ProfileUpdateHours: saved.ProfileUpdateHours,
		SubBaseURL:         saved.SubBaseURL,
		SubMirrorURLs:      mirrorURLs,
		SubPrefix:          subPrefix,
	}
	return nil
}

func (m *RuntimeSettingsManager) loadPersistedTelegram(ctx context.Context) error {
	row, err := m.store.GetAppSetting(ctx, appSettingTelegramKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load telegram app setting: %w", err)
	}
	var saved persistedTelegramSettings
	if err := json.Unmarshal([]byte(row.ValueJSON), &saved); err != nil {
		return fmt.Errorf("decode telegram app setting: %w", err)
	}
	tok := ""
	if row.SecretEnc != "" {
		if m.cipher == nil {
			return auth.ErrEncryptionRequired
		}
		plain, err := crypto.DecryptField(m.cipher, row.SecretEnc, store.AADAppSettingSecret(appSettingTelegramKey))
		if err != nil {
			return fmt.Errorf("decrypt telegram bot token: %w", err)
		}
		tok = plain
	}
	baseURL := strings.TrimRight(strings.TrimSpace(saved.APIBaseURL), "/")
	if baseURL == "" {
		baseURL = config.DefaultTelegramAPIBaseURL
	}
	if m.allowLoopbackTelegramHTTP && m.telegram.APIBaseURL != "" {
		// In test environments where WithTelegramBaseURL injects an ephemeral mock endpoint,
		// keep persisted non-default API URL if set, otherwise preserve default.
		if baseURL == config.DefaultTelegramAPIBaseURL {
			baseURL = m.telegram.APIBaseURL
		}
	}
	m.telegram = TelegramRuntimeConfig{
		Enabled:           saved.Enabled,
		BotToken:          tok,
		AllowedChatIDs:    append([]int64(nil), saved.AllowedChatIDs...),
		AllowedUserIDs:    append([]int64(nil), saved.AllowedUserIDs...),
		APIBaseURL:        baseURL,
		AllowLoopbackHTTP: m.allowLoopbackTelegramHTTP,
	}
	return nil
}

func (m *RuntimeSettingsManager) loadPersistedPage(ctx context.Context) error {
	row, err := m.store.GetAppSetting(ctx, appSettingSubscriptionPageKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load subscription_page app setting: %w", err)
	}
	var saved sub.PageConfig
	if err := json.Unmarshal([]byte(row.ValueJSON), &saved); err != nil {
		return fmt.Errorf("decode subscription_page app setting: %w", err)
	}
	m.pageCfg = saved
	return nil
}

// CurrentGeneralSettings returns a snapshot of the active general settings.
func (m *RuntimeSettingsManager) CurrentGeneralSettings() clustersync.GeneralSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.general
	out.SubMirrorURLs = append([]string(nil), m.general.SubMirrorURLs...)
	return out
}

// CurrentTelegramConfig returns a copy of the active decrypted Telegram configuration.
func (m *RuntimeSettingsManager) CurrentTelegramConfig() TelegramRuntimeConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.telegram
	out.AllowedChatIDs = append([]int64(nil), m.telegram.AllowedChatIDs...)
	out.AllowedUserIDs = append([]int64(nil), m.telegram.AllowedUserIDs...)
	return out
}

// CurrentPageConfig returns the effective subscription page configuration, falling back to
// SubPageTemplateFile when no DB custom template override is enabled.
func (m *RuntimeSettingsManager) CurrentPageConfig() *sub.PageConfig {
	m.mu.RLock()
	cfg := m.pageCfg
	fallback := m.fallbackTemplateHTML
	m.mu.RUnlock()

	cfg.EnabledApps = append([]string(nil), cfg.EnabledApps...)
	if !cfg.CustomTemplateEnabled && strings.TrimSpace(cfg.CustomTemplateHTML) == "" && fallback != "" {
		cfg.CustomTemplateEnabled = true
		cfg.CustomTemplateHTML = fallback
	}
	return &cfg
}

// SetManagedMirrorURLs updates active managed mirror origins supplied by MirrorManager.
func (m *RuntimeSettingsManager) SetManagedMirrorURLs(urls []string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.managedMirrorURLs = append([]string(nil), urls...)
	m.mu.Unlock()
}

// SetOnSubPrefixChanged registers a callback invoked when UpdateGeneralSettings modifies sub_prefix.
func (m *RuntimeSettingsManager) SetOnSubPrefixChanged(fn func(ctx context.Context)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onSubPrefixChangedFn = fn
	m.mu.Unlock()
}

// CurrentEffectiveMirrorURLs merges active managed mirrors with manual sub_mirror_urls.
func (m *RuntimeSettingsManager) CurrentEffectiveMirrorURLs() []string {
	m.mu.RLock()
	baseURL := m.general.SubBaseURL
	managed := append([]string(nil), m.managedMirrorURLs...)
	manual := append([]string(nil), m.general.SubMirrorURLs...)
	m.mu.RUnlock()
	return mergeEffectiveMirrorURLs(managed, manual, baseURL)
}

// CurrentEffectiveGeneralSettings returns GeneralSettings with active managed mirrors
// merged into SubMirrorURLs for subscription generation and HTML portal output.
func (m *RuntimeSettingsManager) CurrentEffectiveGeneralSettings() clustersync.GeneralSettings {
	m.mu.RLock()
	out := m.general
	managed := append([]string(nil), m.managedMirrorURLs...)
	manual := append([]string(nil), m.general.SubMirrorURLs...)
	m.mu.RUnlock()
	out.SubMirrorURLs = mergeEffectiveMirrorURLs(managed, manual, out.SubBaseURL)
	return out
}

// CurrentDynamicHandlerConfig returns the live handler config for internal/sub.WithDynamicConfig.
func (m *RuntimeSettingsManager) CurrentDynamicHandlerConfig() sub.DynamicHandlerConfig {
	gs := m.CurrentGeneralSettings()
	return sub.DynamicHandlerConfig{
		BaseURL:    gs.SubBaseURL,
		MirrorURLs: m.CurrentEffectiveMirrorURLs(),
		Prefix:     gs.SubPrefix,
		PageConfig: m.CurrentPageConfig(),
	}
}

// BuildSubURL constructs the canonical subscription link using live SubBaseURL and SubPrefix.
func (m *RuntimeSettingsManager) BuildSubURL(subToken string) string {
	gs := m.CurrentGeneralSettings()
	return DefaultSubPreviewer{
		BaseURL:    gs.SubBaseURL,
		MirrorURLs: gs.SubMirrorURLs,
		Prefix:     gs.SubPrefix,
	}.BuildSubURL(subToken)
}

// BuildSubMirrors constructs canonical mirror subscription links combining active managed
// mirrors and manual sub_mirror_urls under the live SubPrefix.
func (m *RuntimeSettingsManager) BuildSubMirrors(subToken string) []SubMirrorLink {
	gs := m.CurrentGeneralSettings()
	return DefaultSubPreviewer{
		BaseURL:    gs.SubBaseURL,
		MirrorURLs: m.CurrentEffectiveMirrorURLs(),
		Prefix:     gs.SubPrefix,
	}.BuildSubMirrors(subToken)
}

func mergeEffectiveMirrorURLs(managed, manual []string, primaryBaseURL string) []string {
	seen := make(map[string]struct{}, len(managed)+len(manual)+1)
	if primary := strings.TrimSpace(primaryBaseURL); primary != "" {
		if normPrimary, err := clustersync.NormalizeSubBaseURL(primary); err == nil && normPrimary != "" {
			seen[strings.ToLower(normPrimary)] = struct{}{}
		}
	}
	out := make([]string, 0, min(len(managed)+len(manual), config.MaxSubMirrorURLs))
	appendUnique := func(list []string) {
		for _, entry := range list {
			if len(out) >= config.MaxSubMirrorURLs {
				return
			}
			norm, err := clustersync.NormalizeSubBaseURL(entry)
			if err != nil || norm == "" {
				continue
			}
			key := strings.ToLower(norm)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, norm)
		}
	}
	appendUnique(managed)
	appendUnique(manual)
	if len(out) == 0 {
		return nil
	}
	return out
}

// RenderQRSVG renders an inline SVG QR code for subURL.
func (m *RuntimeSettingsManager) RenderQRSVG(subURL string) (string, error) {
	return sub.RenderQRSVG(subURL)
}

// GetGeneralSettings returns the active general settings DTO.
func (m *RuntimeSettingsManager) GetGeneralSettings(_ context.Context) (GeneralSettingsDTO, error) {
	return generalToDTO(m.CurrentGeneralSettings()), nil
}

// UpdateGeneralSettings validates, persists, and live-updates general profile/subscription settings.
func (m *RuntimeSettingsManager) UpdateGeneralSettings(ctx context.Context, req UpdateGeneralSettingsRequest) (GeneralSettingsDTO, error) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	m.mu.RLock()
	currentMirrors := append([]string(nil), m.general.SubMirrorURLs...)
	m.mu.RUnlock()

	validated, err := validateGeneralSettingsRequest(req, currentMirrors)
	if err != nil {
		return GeneralSettingsDTO{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
	}
	persistedMirrors := append([]string{}, validated.SubMirrorURLs...)
	raw, err := json.Marshal(persistedGeneralSettings{
		ProfileTitle:       validated.ProfileTitle,
		ProfileUpdateHours: validated.ProfileUpdateHours,
		SubBaseURL:         validated.SubBaseURL,
		SubMirrorURLs:      &persistedMirrors,
		SubPrefix:          validated.SubPrefix,
	})
	if err != nil {
		return GeneralSettingsDTO{}, err
	}

	if err := m.store.UpsertAppSetting(ctx, &store.AppSetting{
		Key:       appSettingGeneralKey,
		ValueJSON: string(raw),
	}); err != nil {
		return GeneralSettingsDTO{}, err
	}

	m.mu.Lock()
	prevPrefix := m.general.SubPrefix
	onPrefixChanged := m.onSubPrefixChangedFn
	m.general = validated
	m.mu.Unlock()

	redact.SetSubPrefix(validated.SubPrefix)
	if validated.SubPrefix != prevPrefix && onPrefixChanged != nil {
		onPrefixChanged(ctx)
	}
	return generalToDTO(validated), nil
}

func validateGeneralSettingsRequest(req UpdateGeneralSettingsRequest, currentMirrors []string) (clustersync.GeneralSettings, error) {
	title, err := validateSettingsText("profile_title", req.ProfileTitle, 128)
	if err != nil {
		return clustersync.GeneralSettings{}, err
	}
	if req.ProfileUpdateHours < config.MinProfileUpdateHours || req.ProfileUpdateHours > config.MaxProfileUpdateHours {
		return clustersync.GeneralSettings{}, fmt.Errorf("profile_update_hours must be between %d and %d",
			config.MinProfileUpdateHours, config.MaxProfileUpdateHours)
	}
	baseURL, err := clustersync.NormalizeSubBaseURL(req.SubBaseURL)
	if err != nil {
		return clustersync.GeneralSettings{}, err
	}
	if baseURL != "" {
		if err := validatePublicHTTPSOrigin(baseURL); err != nil {
			return clustersync.GeneralSettings{}, fmt.Errorf("invalid sub_base_url: %w", err)
		}
	}
	mirrorURLs, err := validateGeneralMirrorURLs(req.SubMirrorURLs, baseURL, currentMirrors)
	if err != nil {
		return clustersync.GeneralSettings{}, err
	}
	if strings.TrimSpace(req.SubPrefix) == "" {
		return clustersync.GeneralSettings{}, errors.New("sub_prefix is required")
	}
	prefix, err := clustersync.NormalizeSubPrefix(req.SubPrefix)
	if err != nil {
		return clustersync.GeneralSettings{}, err
	}
	return clustersync.GeneralSettings{
		ProfileTitle:       title,
		ProfileUpdateHours: req.ProfileUpdateHours,
		SubBaseURL:         baseURL,
		SubMirrorURLs:      mirrorURLs,
		SubPrefix:          prefix,
	}, nil
}

func validateGeneralMirrorURLs(raw *[]string, baseURL string, currentMirrors []string) ([]string, error) {
	if raw == nil {
		return filterMirrorsExcludingPrimary(currentMirrors, baseURL), nil
	}
	rawMirrors := *raw
	if len(rawMirrors) == 0 {
		return nil, nil
	}
	if len(rawMirrors) > config.MaxSubMirrorURLs {
		return nil, fmt.Errorf("sub_mirror_urls must not exceed %d entries", config.MaxSubMirrorURLs)
	}
	for i, entry := range rawMirrors {
		normEntry, normErr := clustersync.NormalizeSubBaseURL(entry)
		if normErr != nil || normEntry == "" {
			return nil, fmt.Errorf("invalid sub_mirror_urls[%d]: must be a valid https origin", i)
		}
		if err := validatePublicHTTPSOrigin(normEntry); err != nil {
			return nil, fmt.Errorf("invalid sub_mirror_urls[%d]: %w", i, err)
		}
	}
	return clustersync.NormalizeSubMirrorURLs(rawMirrors, baseURL)
}

func filterMirrorsExcludingPrimary(mirrors []string, primaryBaseURL string) []string {
	if len(mirrors) == 0 {
		return nil
	}
	out := make([]string, 0, len(mirrors))
	for _, m := range mirrors {
		if primaryBaseURL != "" && strings.EqualFold(m, primaryBaseURL) {
			continue
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func validateSettingsText(field, raw string, maxRunes int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || hasSettingsControlChars(trimmed) || utf8.RuneCountInString(trimmed) > maxRunes {
		return "", fmt.Errorf("%s must be 1..%d printable characters", field, maxRunes)
	}
	return trimmed, nil
}

func hasSettingsControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func generalToDTO(gs clustersync.GeneralSettings) GeneralSettingsDTO {
	mirrors := make([]string, len(gs.SubMirrorURLs))
	copy(mirrors, gs.SubMirrorURLs)
	return GeneralSettingsDTO{
		ProfileTitle:          gs.ProfileTitle,
		ProfileUpdateHours:    gs.ProfileUpdateHours,
		SubBaseURL:            gs.SubBaseURL,
		SubBaseURLPlaceholder: IsPlaceholderSubBaseURL(gs.SubBaseURL),
		SubMirrorURLs:         mirrors,
		SubPrefix:             gs.SubPrefix,
	}
}

// IsPlaceholderSubBaseURL reports whether a non-empty subBaseURL uses a documentation/placeholder domain.
// Empty subBaseURL is intentional auto-detect mode and is not treated as a placeholder.
func IsPlaceholderSubBaseURL(subBaseURL string) bool {
	trimmed := strings.TrimSpace(subBaseURL)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return true
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return true
	}
	for _, exact := range []string{"example.com", "example.org", "example.net"} {
		if host == exact || strings.HasSuffix(host, "."+exact) {
			return true
		}
	}
	for _, suffix := range []string{".example", ".invalid"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	for _, marker := range []string{"placeholder", "changeme", "your-domain", "yourdomain"} {
		if strings.Contains(host, marker) {
			return true
		}
	}
	return false
}

// GetTelegramSettings returns the active Telegram settings DTO without exposing the bot token.
func (m *RuntimeSettingsManager) GetTelegramSettings(_ context.Context) (TelegramSettingsDTO, error) {
	tg := m.CurrentTelegramConfig()
	return telegramToDTO(tg, m.allowedCustomAPIOrigins), nil
}

// UpdateTelegramSettings validates, encrypts, persists, and hot-reloads Telegram bot settings.
func (m *RuntimeSettingsManager) UpdateTelegramSettings(ctx context.Context, req UpdateTelegramSettingsRequest) (TelegramSettingsDTO, error) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	cur := m.CurrentTelegramConfig()
	candidate, encToken, err := m.prepareTelegramUpdate(cur, req)
	if err != nil {
		return TelegramSettingsDTO{}, err
	}
	if m.validateTelegramFn != nil {
		if vErr := m.validateTelegramFn(candidate); vErr != nil {
			return TelegramSettingsDTO{}, fmt.Errorf("%w: %w", errSettingsValidation, vErr)
		}
	}

	chats := candidate.AllowedChatIDs
	if chats == nil {
		chats = []int64{}
	}
	users := candidate.AllowedUserIDs
	if users == nil {
		users = []int64{}
	}
	raw, err := json.Marshal(persistedTelegramSettings{
		Enabled:        candidate.Enabled,
		AllowedChatIDs: chats,
		AllowedUserIDs: users,
		APIBaseURL:     candidate.APIBaseURL,
	})
	if err != nil {
		return TelegramSettingsDTO{}, err
	}

	if err := m.store.UpsertAppSetting(ctx, &store.AppSetting{
		Key:       appSettingTelegramKey,
		ValueJSON: string(raw),
		SecretEnc: encToken,
	}); err != nil {
		return TelegramSettingsDTO{}, err
	}

	if m.onTelegramReloadFn != nil {
		if reloadErr := m.onTelegramReloadFn(ctx, candidate); reloadErr != nil {
			return TelegramSettingsDTO{}, reloadErr
		}
	}

	m.mu.Lock()
	m.telegram = candidate
	m.mu.Unlock()
	return telegramToDTO(candidate, m.allowedCustomAPIOrigins), nil
}

func (m *RuntimeSettingsManager) prepareTelegramUpdate(cur TelegramRuntimeConfig, req UpdateTelegramSettingsRequest) (TelegramRuntimeConfig, string, error) {
	baseURL, err := validateTelegramAPIBaseURL(req.APIBaseURL, cur.APIBaseURL, m.allowLoopbackTelegramHTTP, m.allowedCustomAPIOriginSet)
	if err != nil {
		return TelegramRuntimeConfig{}, "", fmt.Errorf("%w: %w", errSettingsValidation, err)
	}
	if err := validateTelegramBaseURLChange(cur.APIBaseURL, baseURL, req); err != nil {
		return TelegramRuntimeConfig{}, "", err
	}
	chats, err := normalizeAllowedChatIDs(req.AllowedChatIDs, req.Enabled)
	if err != nil {
		return TelegramRuntimeConfig{}, "", fmt.Errorf("%w: %w", errSettingsValidation, err)
	}
	users, err := resolveAllowedUserIDs(req.AllowedUserIDs, cur.AllowedUserIDs)
	if err != nil {
		return TelegramRuntimeConfig{}, "", fmt.Errorf("%w: %w", errSettingsValidation, err)
	}

	token, err := resolveTelegramBotToken(cur.BotToken, req)
	if err != nil {
		return TelegramRuntimeConfig{}, "", err
	}

	encToken, err := m.encryptTelegramBotToken(token)
	if err != nil {
		return TelegramRuntimeConfig{}, "", err
	}

	return TelegramRuntimeConfig{
		Enabled:           req.Enabled,
		BotToken:          token,
		AllowedChatIDs:    chats,
		AllowedUserIDs:    users,
		APIBaseURL:        baseURL,
		AllowLoopbackHTTP: m.allowLoopbackTelegramHTTP,
	}, encToken, nil
}

func validateTelegramBaseURLChange(curURL, nextURL string, req UpdateTelegramSettingsRequest) error {
	curBase := canonicalComparableBaseURL(curURL, config.DefaultTelegramAPIBaseURL)
	nextBase := canonicalComparableBaseURL(nextURL, config.DefaultTelegramAPIBaseURL)
	if curBase == nextBase {
		return nil
	}
	defaultBase := canonicalComparableBaseURL(config.DefaultTelegramAPIBaseURL, config.DefaultTelegramAPIBaseURL)
	resupplyingToken := !req.ClearToken && strings.TrimSpace(req.BotToken) != ""
	clearingToDefault := req.ClearToken && nextBase == defaultBase
	if !resupplyingToken && !clearingToDefault {
		return fmt.Errorf("%w: changing api_base_url requires resupplying bot_token", errSettingsValidation)
	}
	return nil
}

func resolveTelegramBotToken(curToken string, req UpdateTelegramSettingsRequest) (string, error) {
	token := curToken
	switch {
	case req.ClearToken:
		token = ""
	case strings.TrimSpace(req.BotToken) != "":
		trimmedTok := strings.TrimSpace(req.BotToken)
		if err := validateTelegramBotToken(trimmedTok); err != nil {
			return "", fmt.Errorf("%w: %w", errSettingsValidation, err)
		}
		token = trimmedTok
	}
	if req.Enabled && token == "" {
		return "", fmt.Errorf("%w: bot_token is required when telegram is enabled", errSettingsValidation)
	}
	return token, nil
}

func (m *RuntimeSettingsManager) encryptTelegramBotToken(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	if m.cipher == nil {
		return "", auth.ErrEncryptionRequired
	}
	buf := []byte(token)
	encToken, err := crypto.EncryptField(m.cipher, string(buf), store.AADAppSettingSecret(appSettingTelegramKey))
	crypto.SecureZero(buf)
	if err != nil {
		return "", fmt.Errorf("encrypt telegram bot token: %w", err)
	}
	return encToken, nil
}

func validateTelegramAPIBaseURL(raw, currentURL string, allowLoopbackHTTP bool, allowedCustomOrigins map[string]struct{}) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return config.DefaultTelegramAPIBaseURL, nil
	}
	if allowLoopbackHTTP {
		if ok, err := isValidLoopbackHTTPBaseURL(trimmed); ok {
			return trimmed, nil
		} else if err != nil {
			return "", err
		}
	}
	norm, err := config.NormalizeHTTPSOrigin(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid api_base_url: %w", err)
	}
	if norm == config.DefaultTelegramAPIBaseURL {
		return norm, nil
	}
	if curTrim := strings.TrimRight(strings.TrimSpace(currentURL), "/"); curTrim != "" {
		if curNorm, curErr := config.NormalizeHTTPSOrigin(curTrim); curErr == nil && curNorm == norm {
			return norm, nil
		}
	}
	if _, allowed := allowedCustomOrigins[norm]; allowed {
		return norm, nil
	}
	return "", errors.New("api_base_url origin is not in allowed_custom_api_origins")
}

func validatePublicHTTPSOrigin(raw string) error {
	if err := config.ValidatePublicURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("malformed URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return errors.New("URL must use https scheme")
	}
	if u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("base URL must contain only scheme and host")
	}
	return nil
}

func isValidLoopbackHTTPBaseURL(raw string) (bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, errors.New("malformed api_base_url")
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return false, nil
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false, errors.New("loopback api_base_url must be a clean origin")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" {
		return true, nil
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil && ip.IsLoopback() {
		return true, nil
	}
	return false, errors.New("http api_base_url is only allowed for loopback in tests")
}

func normalizeAllowedChatIDs(raw []int64, enabled bool) ([]int64, error) {
	seen := make(map[int64]struct{}, len(raw))
	out := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id == 0 {
			return nil, errors.New("allowed_chat_ids must not contain 0")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if enabled && len(out) == 0 {
		return nil, errors.New("allowed_chat_ids must contain at least one chat ID when telegram is enabled")
	}
	return out, nil
}

func validateTelegramBotToken(token string) error {
	if token == "" || len(token) > 256 {
		return errors.New("telegram bot_token must be 1..256 characters")
	}
	for i := 0; i < len(token); i++ {
		ch := token[i]
		if ch <= 0x20 || ch >= 0x7f {
			return errors.New("telegram bot_token contains whitespace or control characters")
		}
		switch ch {
		case '/', '\\', '?', '#', '@', '%', '&', '"', '\'':
			return errors.New("telegram bot_token contains disallowed character")
		}
	}
	return nil
}

func resolveAllowedUserIDs(raw *[]int64, current []int64) ([]int64, error) {
	if raw == nil {
		return append([]int64(nil), current...), nil
	}
	seen := make(map[int64]struct{}, len(*raw))
	out := make([]int64, 0, len(*raw))
	for _, id := range *raw {
		if id <= 0 {
			return nil, errors.New("allowed_user_ids must contain positive user IDs")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func telegramToDTO(tg TelegramRuntimeConfig, allowedCustomOrigins []string) TelegramSettingsDTO {
	chats := append([]int64(nil), tg.AllowedChatIDs...)
	if chats == nil {
		chats = []int64{}
	}
	users := append([]int64(nil), tg.AllowedUserIDs...)
	if users == nil {
		users = []int64{}
	}
	return TelegramSettingsDTO{
		Enabled:                 tg.Enabled,
		BotTokenConfigured:      tg.BotToken != "",
		AllowedChatIDs:          chats,
		AllowedUserIDs:          users,
		APIBaseURL:              tg.APIBaseURL,
		AllowedCustomAPIOrigins: append([]string(nil), allowedCustomOrigins...),
	}
}

// GetSubscriptionPageSettings returns the active subscription page configuration DTO.
func (m *RuntimeSettingsManager) GetSubscriptionPageSettings(_ context.Context) (SubscriptionPageSettingsDTO, error) {
	m.mu.RLock()
	cfg := m.pageCfg
	fallback := m.fallbackTemplateHTML
	m.mu.RUnlock()
	return pageConfigToDTO(cfg, fallback), nil
}

// UpdateSubscriptionPageSettings validates and persists subscription page appearance & custom HTML.
func (m *RuntimeSettingsManager) UpdateSubscriptionPageSettings(ctx context.Context, req sub.PageConfig) (SubscriptionPageSettingsDTO, error) {
	norm, err := validatePageConfigInput(req)
	if err != nil {
		return SubscriptionPageSettingsDTO{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
	}
	raw, err := json.Marshal(norm)
	if err != nil {
		return SubscriptionPageSettingsDTO{}, err
	}

	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	if err := m.store.UpsertAppSetting(ctx, &store.AppSetting{
		Key:       appSettingSubscriptionPageKey,
		ValueJSON: string(raw),
	}); err != nil {
		return SubscriptionPageSettingsDTO{}, err
	}

	m.mu.Lock()
	m.pageCfg = norm
	fallback := m.fallbackTemplateHTML
	m.mu.Unlock()
	return pageConfigToDTO(norm, fallback), nil
}

// PreviewSubscriptionPage renders an HTML + CSP preview for either override or current saved settings.
func (m *RuntimeSettingsManager) PreviewSubscriptionPage(_ context.Context, override *sub.PageConfig) (SubscriptionPagePreviewResponse, error) {
	var cfg sub.PageConfig
	if override != nil {
		norm, err := validatePageConfigInput(*override)
		if err != nil {
			return SubscriptionPagePreviewResponse{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
		}
		cfg = norm
		m.mu.RLock()
		fallback := m.fallbackTemplateHTML
		m.mu.RUnlock()
		if !cfg.CustomTemplateEnabled && strings.TrimSpace(cfg.CustomTemplateHTML) == "" && fallback != "" {
			cfg.CustomTemplateEnabled = true
			cfg.CustomTemplateHTML = fallback
		}
	} else {
		cfg = *m.CurrentPageConfig()
	}

	gs := m.CurrentGeneralSettings()
	sampleURL := ""
	if strings.TrimSpace(gs.SubBaseURL) != "" {
		sampleURL = m.BuildSubURL("sample-preview-token")
	} else if prefix := strings.Trim(strings.TrimSpace(gs.SubPrefix), "/"); prefix != "" {
		sampleURL = "https://sub.example.com/" + prefix + "/sample-preview-token"
	}
	mirrorLinks := m.BuildSubMirrors("sample-preview-token")
	sampleMirrors := make([]string, 0, len(mirrorLinks))
	for _, ml := range mirrorLinks {
		sampleMirrors = append(sampleMirrors, ml.SubURL)
	}
	html, csp, err := sub.RenderPreviewHTMLWithMirrors(cfg, sampleURL, sampleMirrors)
	if err != nil {
		return SubscriptionPagePreviewResponse{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
	}
	return SubscriptionPagePreviewResponse{
		HTML: html,
		CSP:  csp,
	}, nil
}

// ResetSubscriptionPageSettings deletes the persisted subscription_page override and restores fallback.
func (m *RuntimeSettingsManager) ResetSubscriptionPageSettings(ctx context.Context) (SubscriptionPageSettingsDTO, error) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	if err := m.store.DeleteAppSetting(ctx, appSettingSubscriptionPageKey); err != nil && !errors.Is(err, store.ErrNotFound) {
		return SubscriptionPageSettingsDTO{}, err
	}

	m.mu.Lock()
	m.pageCfg = sub.PageConfig{}
	fallback := m.fallbackTemplateHTML
	m.mu.Unlock()
	return pageConfigToDTO(sub.PageConfig{}, fallback), nil
}

func validatePageConfigInput(req sub.PageConfig) (sub.PageConfig, error) {
	norm, err := sub.ValidatePageConfig(req)
	if err != nil {
		return sub.PageConfig{}, err
	}
	if strings.TrimSpace(norm.CustomTemplateHTML) != "" {
		if err := sub.ValidateCustomTemplate(norm.CustomTemplateHTML); err != nil {
			return sub.PageConfig{}, err
		}
	}
	return norm, nil
}

func pageConfigToDTO(cfg sub.PageConfig, fallbackTemplateHTML string) SubscriptionPageSettingsDTO {
	lang := cfg.DefaultLang
	if lang == "" {
		lang = sub.LangEN
	}
	theme := cfg.DefaultTheme
	if theme == "" {
		theme = sub.ThemeSystem
	}
	apps := append([]string(nil), cfg.EnabledApps...)
	if len(apps) == 0 {
		apps = sub.AllSupportedApps()
	}
	usingFile := !cfg.CustomTemplateEnabled && strings.TrimSpace(cfg.CustomTemplateHTML) == "" && fallbackTemplateHTML != ""
	return SubscriptionPageSettingsDTO{
		Title:                 cfg.Title,
		Subtitle:              cfg.Subtitle,
		SupportURL:            cfg.SupportURL,
		Announcement:          cfg.Announcement,
		AnnounceURL:           cfg.AnnounceURL,
		DefaultLang:           lang,
		DefaultTheme:          theme,
		EnabledApps:           apps,
		CustomTemplateEnabled: cfg.CustomTemplateEnabled,
		CustomTemplateHTML:    cfg.CustomTemplateHTML,
		UsingTemplateFile:     usingFile,
	}
}

func defaultCoreSettings() CoreSettingsDTO {
	return CoreSettingsDTO{
		DefaultFingerprint: topology.DefaultFingerprint,
		XHTTPPath:          topology.DefaultXHTTPPath,
		XHTTPMode:          topology.DefaultXHTTPMode,
		XPaddingBytes:      topology.DefaultXPaddingBytes,
	}
}

func (m *RuntimeSettingsManager) loadPersistedCoreSettings(ctx context.Context) error {
	row, err := m.store.GetAppSetting(ctx, appSettingCoreSettingsKey)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load core_settings app setting: %w", err)
	}
	var saved CoreSettingsDTO
	if err := json.Unmarshal([]byte(row.ValueJSON), &saved); err != nil {
		return fmt.Errorf("decode core_settings app setting: %w", err)
	}
	norm, err := validateAndNormalizeCoreSettings(saved)
	if err != nil {
		return fmt.Errorf("invalid persisted core_settings: %w", err)
	}
	m.coreSettings = norm
	return nil
}

// GetCoreSettings returns the active global core defaults and default client subscription templates.
func (m *RuntimeSettingsManager) GetCoreSettings(_ context.Context) (CoreSettingsDTO, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.coreSettings, nil
}

// UpdateCoreSettings validates, persists, and live-updates global core defaults and client templates.
func (m *RuntimeSettingsManager) UpdateCoreSettings(ctx context.Context, req UpdateCoreSettingsRequest) (CoreSettingsDTO, error) {
	m.updateMu.Lock()
	defer m.updateMu.Unlock()

	m.mu.RLock()
	candidate := m.coreSettings
	m.mu.RUnlock()

	if req.DefaultFingerprint != nil {
		candidate.DefaultFingerprint = *req.DefaultFingerprint
	}
	if req.XHTTPPath != nil {
		candidate.XHTTPPath = *req.XHTTPPath
	}
	if req.XHTTPMode != nil {
		candidate.XHTTPMode = *req.XHTTPMode
	}
	if req.XPaddingBytes != nil {
		candidate.XPaddingBytes = *req.XPaddingBytes
	}
	if req.ClashTemplate != nil {
		candidate.ClashTemplate = *req.ClashTemplate
	}
	if req.SingboxTemplate != nil {
		candidate.SingboxTemplate = *req.SingboxTemplate
	}
	if req.XrayJSONTemplate != nil {
		candidate.XrayJSONTemplate = *req.XrayJSONTemplate
	}

	norm, err := validateAndNormalizeCoreSettings(candidate)
	if err != nil {
		return CoreSettingsDTO{}, err
	}

	rawJSON, err := json.Marshal(norm)
	if err != nil {
		return CoreSettingsDTO{}, fmt.Errorf("encode core_settings: %w", err)
	}
	if err := m.store.UpsertAppSetting(ctx, &store.AppSetting{
		Key:       appSettingCoreSettingsKey,
		ValueJSON: string(rawJSON),
	}); err != nil {
		return CoreSettingsDTO{}, fmt.Errorf("persist core_settings: %w", err)
	}

	m.mu.Lock()
	m.coreSettings = norm
	m.mu.Unlock()
	return norm, nil
}

// CurrentCoreDefaults returns dynamic global core transport defaults for ClusterSyncer.
func (m *RuntimeSettingsManager) CurrentCoreDefaults() clustersync.CoreDefaults {
	if m == nil {
		return clustersync.CoreDefaults{
			Fingerprint:   topology.DefaultFingerprint,
			XHTTPPath:     topology.DefaultXHTTPPath,
			XHTTPMode:     topology.DefaultXHTTPMode,
			XPaddingBytes: topology.DefaultXPaddingBytes,
		}
	}
	m.mu.RLock()
	cs := m.coreSettings
	m.mu.RUnlock()
	return clustersync.CoreDefaults{
		Fingerprint:   cs.DefaultFingerprint,
		XHTTPPath:     cs.XHTTPPath,
		XHTTPMode:     cs.XHTTPMode,
		XPaddingBytes: cs.XPaddingBytes,
	}
}

// CurrentXraySubscriptionOptions returns dynamic subscription defaults for SubProvider.
func (m *RuntimeSettingsManager) CurrentXraySubscriptionOptions() topology.SubscriptionOptions {
	d := m.CurrentCoreDefaults()
	return topology.SubscriptionOptions{
		Fingerprint:   d.Fingerprint,
		XHTTPPath:     d.XHTTPPath,
		XHTTPMode:     d.XHTTPMode,
		XPaddingBytes: d.XPaddingBytes,
	}
}

// CurrentRenderOptions returns dynamic client subscription templates for SubProvider.
func (m *RuntimeSettingsManager) CurrentRenderOptions() *sub.RenderOptions {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	cs := m.coreSettings
	m.mu.RUnlock()
	if cs.ClashTemplate == "" && cs.SingboxTemplate == "" && cs.XrayJSONTemplate == "" {
		return nil
	}
	return &sub.RenderOptions{
		ClashTemplate:    cs.ClashTemplate,
		SingboxTemplate:  cs.SingboxTemplate,
		XrayJSONTemplate: cs.XrayJSONTemplate,
	}
}

func validateAndNormalizeCoreSettings(in CoreSettingsDTO) (CoreSettingsDTO, error) {
	out := CoreSettingsDTO{
		DefaultFingerprint: strings.TrimSpace(in.DefaultFingerprint),
		XHTTPPath:          strings.TrimSpace(in.XHTTPPath),
		XHTTPMode:          strings.TrimSpace(in.XHTTPMode),
		XPaddingBytes:      strings.TrimSpace(in.XPaddingBytes),
		ClashTemplate:      in.ClashTemplate,
		SingboxTemplate:    in.SingboxTemplate,
		XrayJSONTemplate:   in.XrayJSONTemplate,
	}
	if out.DefaultFingerprint == "" {
		out.DefaultFingerprint = topology.DefaultFingerprint
	}
	fp, err := topology.NormalizeFingerprint(out.DefaultFingerprint)
	if err != nil {
		return CoreSettingsDTO{}, fmt.Errorf("%w: invalid default_fingerprint: %w", errSettingsValidation, err)
	}
	out.DefaultFingerprint = fp

	if out.XHTTPPath == "" {
		out.XHTTPPath = topology.DefaultXHTTPPath
	}
	if !strings.HasPrefix(out.XHTTPPath, "/") || strings.ContainsAny(out.XHTTPPath, " \t\r\n") {
		return CoreSettingsDTO{}, fmt.Errorf("%w: xhttp_path must start with '/' and contain no whitespace", errSettingsValidation)
	}
	if out.XHTTPMode == "" {
		out.XHTTPMode = topology.DefaultXHTTPMode
	}
	switch out.XHTTPMode {
	case "auto", "packet-up", "stream-up", "stream-one", "multi":
	default:
		return CoreSettingsDTO{}, fmt.Errorf("%w: unsupported xhttp_mode %q", errSettingsValidation, out.XHTTPMode)
	}
	if out.XPaddingBytes == "" {
		out.XPaddingBytes = topology.DefaultXPaddingBytes
	}

	probeCfg := core.XrayCoreConfig{
		ClientFingerprint: out.DefaultFingerprint,
		XHTTPPath:         out.XHTTPPath,
		XHTTPMode:         out.XHTTPMode,
		XPaddingBytes:     out.XPaddingBytes,
	}
	probeJSON, err := json.Marshal(probeCfg)
	if err != nil {
		return CoreSettingsDTO{}, fmt.Errorf("%w: encode core defaults: %w", errSettingsValidation, err)
	}
	if _, err := driverxray.New().NormalizeCoreConfig(string(probeJSON)); err != nil {
		return CoreSettingsDTO{}, fmt.Errorf("%w: %w", errSettingsValidation, err)
	}

	if err := validateClientTemplateField("clash_template", out.ClashTemplate); err != nil {
		return CoreSettingsDTO{}, err
	}
	if err := validateClientTemplateField("singbox_template", out.SingboxTemplate); err != nil {
		return CoreSettingsDTO{}, err
	}
	if err := validateClientTemplateField("xray_json_template", out.XrayJSONTemplate); err != nil {
		return CoreSettingsDTO{}, err
	}
	return out, nil
}

func validateClientTemplateField(kind, tmpl string) error {
	if strings.TrimSpace(tmpl) == "" {
		return nil
	}
	if len(tmpl) > maxClientTemplateBytes {
		return fmt.Errorf("%w: %s exceeds maximum size (%d bytes)", errSettingsValidation, kind, maxClientTemplateBytes)
	}
	if strings.ContainsRune(tmpl, 0) {
		return fmt.Errorf("%w: %s contains invalid null byte", errSettingsValidation, kind)
	}

	dummy := &sub.Profile{
		Username:     "template-validator",
		VLESSUUID:    "11111111-1111-4111-8111-111111111111",
		Status:       sub.StatusActive,
		ProfileTitle: "Waygate",
		Endpoints: []sub.Endpoint{
			{
				Protocol:      sub.ProtocolVLESS,
				Label:         "node-1",
				Host:          "198.51.100.1",
				Port:          443,
				Family:        "ipv4",
				ClientUUID:    "11111111-1111-4111-8111-111111111111",
				Encryption:    "none",
				Security:      sub.SecurityReality,
				SNI:           "example.com",
				Fingerprint:   topology.DefaultFingerprint,
				PublicKey:     "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				ShortID:       "01234567",
				SpiderX:       "/",
				Transport:     sub.TransportXHTTP,
				XHTTPPath:     topology.DefaultXHTTPPath,
				XHTTPMode:     topology.DefaultXHTTPMode,
				XPaddingBytes: topology.DefaultXPaddingBytes,
			},
		},
	}

	now := time.Now().UTC()
	switch kind {
	case "clash_template":
		if _, err := sub.RenderClashWithOptions(dummy, now, sub.RenderOptions{ClashTemplate: tmpl}); err != nil {
			return fmt.Errorf("%w: invalid clash_template: %w", errSettingsValidation, err)
		}
	case "singbox_template":
		if _, err := sub.RenderSingBoxWithOptions(dummy, now, sub.RenderOptions{SingboxTemplate: tmpl}); err != nil {
			return fmt.Errorf("%w: invalid singbox_template: %w", errSettingsValidation, err)
		}
	case "xray_json_template":
		if _, err := sub.RenderXrayJSONWithOptions(dummy, now, sub.RenderOptions{XrayJSONTemplate: tmpl}); err != nil {
			return fmt.Errorf("%w: invalid xray_json_template: %w", errSettingsValidation, err)
		}
	}
	return nil
}
