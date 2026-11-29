package sub

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// UserStatus represents the subscription status of a user.
type UserStatus string

const (
	StatusActive   UserStatus = "active"
	StatusDisabled UserStatus = "disabled"
	StatusExpired  UserStatus = "expired"
	StatusLimited  UserStatus = "limited"
)

const (
	TransportXHTTP  = "xhttp"
	TransportTCP    = "tcp"
	TransportVision = "vision"
	TransportWS     = "ws"
	TransportGRPC   = "grpc"
	TransportHTTP   = "http"
)

const (
	defaultProfileTitle        = "Waygate"
	defaultUpdateIntervalHours = 12
	defaultEndpointPort        = 443
	defaultFingerprint         = "firefox"
	defaultTransport           = TransportXHTTP
	defaultVisionFlow          = "xtls-rprx-vision"
	defaultXHTTPPath           = "/xhttp"
	defaultXHTTPMode           = "stream-one"
	defaultXPaddingBytes       = "100-1000"

	// MaxCustomTemplateBytes bounds custom subscription page HTML templates to 256 KiB.
	MaxCustomTemplateBytes = 256 * 1024

	// Default subscription page language and theme values.
	LangEN      = "en"
	LangRU      = "ru"
	ThemeSystem = "system"
	ThemeDark   = "dark"
	ThemeLight  = "light"

	// Supported subscription client app identifiers for PageConfig.EnabledApps.
	AppHapp         = "happ"
	AppV2RayNG      = "v2rayng"
	AppHiddify      = "hiddify"
	AppStreisand    = "streisand"
	AppShadowrocket = "shadowrocket"
	AppClash        = "clash"
)

var defaultEnabledApps = []string{
	AppHapp,
	AppV2RayNG,
	AppHiddify,
	AppStreisand,
	AppShadowrocket,
	AppClash,
}

// Sentinel errors returned by the subscription package.
var (
	ErrNotFound              = errors.New("subscription not found")
	ErrProfileInactive       = errors.New("subscription profile inactive")
	ErrInvalidPrefix         = errors.New("invalid subscription prefix")
	ErrInvalidFormat         = errors.New("invalid subscription format")
	ErrInvalidProfile        = errors.New("invalid subscription profile")
	ErrInvalidPageConfig     = errors.New("invalid subscription page config")
	ErrInvalidCustomTemplate = errors.New("invalid custom subscription template")
)

// PageConfig customizes the subscription landing page and metadata output.
type PageConfig struct {
	Title                 string   `json:"title,omitempty"`
	Subtitle              string   `json:"subtitle,omitempty"`
	SupportURL            string   `json:"support_url,omitempty"`
	Announcement          string   `json:"announcement,omitempty"`
	DefaultLang           string   `json:"default_lang,omitempty"`
	DefaultTheme          string   `json:"default_theme,omitempty"`
	EnabledApps           []string `json:"enabled_apps,omitempty"`
	CustomTemplateEnabled bool     `json:"custom_template_enabled,omitempty"`
	CustomTemplateHTML    string   `json:"custom_template_html,omitempty"`
}

// Profile holds all subscription metadata and proxy endpoints for a user.
type Profile struct {
	Username            string
	VLESSUUID           string
	SubToken            string
	Status              UserStatus
	TrafficLimitBytes   int64
	TrafficUsedBytes    int64
	ExpireAt            *time.Time
	ProfileTitle        string
	SubscriptionName    string
	OwnerDisplayName    string
	PageConfig          *PageConfig
	UpdateIntervalHours int
	SubscriptionURL     string
	Endpoints           []Endpoint
}

// AllSupportedApps returns a copy of all supported client app identifiers.
func AllSupportedApps() []string {
	out := make([]string, len(defaultEnabledApps))
	copy(out, defaultEnabledApps)
	return out
}

// ValidatePageConfig normalizes defaults and validates PageConfig fail-closed.
func ValidatePageConfig(cfg PageConfig) (PageConfig, error) {
	out := PageConfig{
		Title:                 strings.TrimSpace(cfg.Title),
		Subtitle:              strings.TrimSpace(cfg.Subtitle),
		Announcement:          strings.TrimSpace(cfg.Announcement),
		CustomTemplateEnabled: cfg.CustomTemplateEnabled,
		CustomTemplateHTML:    cfg.CustomTemplateHTML,
	}

	if err := validatePageTextFields(out); err != nil {
		return PageConfig{}, err
	}

	supportURL, err := validateSupportURL(strings.TrimSpace(cfg.SupportURL))
	if err != nil {
		return PageConfig{}, err
	}
	out.SupportURL = supportURL

	lang, err := normalizePageLang(cfg.DefaultLang)
	if err != nil {
		return PageConfig{}, err
	}
	out.DefaultLang = lang

	theme, err := normalizePageTheme(cfg.DefaultTheme)
	if err != nil {
		return PageConfig{}, err
	}
	out.DefaultTheme = theme

	apps, err := normalizeEnabledApps(cfg.EnabledApps)
	if err != nil {
		return PageConfig{}, err
	}
	out.EnabledApps = apps

	if out.CustomTemplateEnabled || out.CustomTemplateHTML != "" {
		if err := ValidateCustomTemplate(out.CustomTemplateHTML); err != nil {
			return PageConfig{}, fmt.Errorf("%w: %w", ErrInvalidPageConfig, err)
		}
	}
	return out, nil
}

func validatePageTextFields(cfg PageConfig) error {
	for _, f := range []struct {
		val  string
		name string
	}{
		{cfg.Title, "title"},
		{cfg.Subtitle, "subtitle"},
		{cfg.Announcement, "announcement"},
	} {
		if err := validateNoControl(f.val, f.name); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPageConfig, err)
		}
	}
	return nil
}

func validateSupportURL(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if err := validateNoControl(raw, "support_url"); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPageConfig, err)
	}
	if strings.ContainsAny(raw, " \t\"'<>\\`") {
		return "", fmt.Errorf("%w: support_url contains forbidden characters", ErrInvalidPageConfig)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: invalid support_url", ErrInvalidPageConfig)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: support_url must not contain userinfo", ErrInvalidPageConfig)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "tg":
	default:
		return "", fmt.Errorf("%w: support_url must use http, https, or tg scheme", ErrInvalidPageConfig)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%w: support_url missing host", ErrInvalidPageConfig)
	}
	return u.String(), nil
}

func normalizePageLang(raw string) (string, error) {
	lang := strings.ToLower(strings.TrimSpace(raw))
	if lang == "" {
		return LangEN, nil
	}
	switch lang {
	case LangEN, LangRU:
		return lang, nil
	default:
		return "", fmt.Errorf("%w: unsupported default_lang %q", ErrInvalidPageConfig, raw)
	}
}

func normalizePageTheme(raw string) (string, error) {
	theme := strings.ToLower(strings.TrimSpace(raw))
	if theme == "" {
		return ThemeSystem, nil
	}
	switch theme {
	case ThemeSystem, ThemeDark, ThemeLight:
		return theme, nil
	default:
		return "", fmt.Errorf("%w: unsupported default_theme %q", ErrInvalidPageConfig, raw)
	}
}

func normalizeEnabledApps(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return AllSupportedApps(), nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		app := strings.ToLower(strings.TrimSpace(item))
		if !isSupportedApp(app) {
			return nil, fmt.Errorf("%w: unsupported app %q", ErrInvalidPageConfig, item)
		}
		if _, dup := seen[app]; dup {
			continue
		}
		seen[app] = struct{}{}
		out = append(out, app)
	}
	return out, nil
}

func isSupportedApp(app string) bool {
	for _, allowed := range defaultEnabledApps {
		if app == allowed {
			return true
		}
	}
	return false
}

func effectivePageConfig(p *Profile) (PageConfig, error) {
	if p != nil && p.PageConfig != nil {
		return ValidatePageConfig(*p.PageConfig)
	}
	return ValidatePageConfig(PageConfig{})
}

func effectivePageTitle(p *Profile, cfg PageConfig) string {
	if cfg.Title != "" {
		return cfg.Title
	}
	return effectiveProfileTitle(p)
}

// XHTTPXMux configures optional XMUX (Mihomo reuse-settings) connection reuse parameters.
type XHTTPXMux struct {
	MaxConcurrency   string
	MaxConnections   string
	CMaxReuseTimes   string
	HMaxRequestTimes string
	HMaxReusableSecs string
	HKeepAlivePeriod int
}

// Endpoint describes a single published VLESS + REALITY proxy node.
// Transport defaults to "xhttp" when empty and also supports "tcp" (and its alias "vision"),
// "ws", "grpc", and "http". Flow defaults to "xtls-rprx-vision" for TCP/Vision endpoints.
type Endpoint struct {
	Label         string
	Host          string
	Port          int
	SNI           string
	PublicKey     string
	ShortID       string
	Fingerprint   string
	Transport     string
	Flow          string
	XHTTPPath     string
	XHTTPMode     string
	XPaddingBytes string
	XMux          *XHTTPXMux
	Family        string
	ClientUUID    string
}

// HasXHTTPEndpoints reports whether profile p contains at least one endpoint using
// Xray's XHTTP transport (including endpoints whose Transport is empty, which
// defaults to "xhttp").
func HasXHTTPEndpoints(p *Profile) bool {
	if p == nil {
		return false
	}
	for _, ep := range p.Endpoints {
		t := strings.ToLower(strings.TrimSpace(ep.Transport))
		if t == "" || t == TransportXHTTP {
			return true
		}
	}
	return false
}

// Provider fetches subscription profiles by subscription token.
type Provider interface {
	GetProfileByToken(ctx context.Context, subToken string) (*Profile, error)
}

// EffectiveStatus evaluates the effective enforcement status of a profile at time now.
// Unknown or empty statuses fail closed to StatusDisabled.
func EffectiveStatus(p *Profile, now time.Time) UserStatus {
	if p == nil {
		return StatusDisabled
	}
	switch p.Status {
	case StatusDisabled:
		return StatusDisabled
	case StatusExpired:
		return StatusExpired
	case StatusLimited:
		return StatusLimited
	case StatusActive:
		// Continue to check time and traffic limits.
	default:
		return StatusDisabled
	}

	if p.ExpireAt != nil && !p.ExpireAt.IsZero() && !p.ExpireAt.After(now) {
		return StatusExpired
	}
	if p.TrafficLimitBytes > 0 && p.TrafficUsedBytes >= p.TrafficLimitBytes {
		return StatusLimited
	}
	return StatusActive
}

// IsActive reports whether the profile is allowed to receive active proxy endpoints at time now.
func IsActive(p *Profile, now time.Time) bool {
	return EffectiveStatus(p, now) == StatusActive
}

func effectiveProfileTitle(p *Profile) string {
	if p == nil {
		return defaultProfileTitle
	}
	title := strings.TrimSpace(p.ProfileTitle)
	if title == "" {
		return defaultProfileTitle
	}
	return title
}

func effectiveUpdateIntervalHours(p *Profile) int {
	if p == nil || p.UpdateIntervalHours <= 0 {
		return defaultUpdateIntervalHours
	}
	return p.UpdateIntervalHours
}

type normalizedEndpoint struct {
	label         string
	host          string
	isIPv6        bool
	port          int
	sni           string
	publicKey     string
	shortID       string
	fingerprint   string
	transport     string
	flow          string
	xhttpPath     string
	xhttpMode     string
	xPaddingBytes string
	xmux          *XHTTPXMux
	family        string
	clientUUID    string
}

func normalizeProfileEndpoints(p *Profile, now time.Time) ([]normalizedEndpoint, error) {
	if p == nil {
		return nil, ErrInvalidProfile
	}
	if !IsActive(p, now) {
		return nil, ErrProfileInactive
	}
	if len(p.Endpoints) == 0 {
		return nil, nil
	}
	if p.VLESSUUID != "" && !isValidUUID(p.VLESSUUID) {
		return nil, fmt.Errorf("%w: invalid vless uuid", ErrInvalidProfile)
	}

	out := make([]normalizedEndpoint, 0, len(p.Endpoints))
	for i, ep := range p.Endpoints {
		ne, err := normalizeEndpoint(ep, i)
		if err != nil {
			return nil, fmt.Errorf("%w: endpoint %d: %w", ErrInvalidProfile, i, err)
		}
		if ne.clientUUID == "" {
			if !isValidUUID(p.VLESSUUID) {
				return nil, fmt.Errorf("%w: invalid vless uuid", ErrInvalidProfile)
			}
			ne.clientUUID = p.VLESSUUID
		}
		out = append(out, ne)
	}
	return out, nil
}

func normalizeEndpoint(ep Endpoint, idx int) (normalizedEndpoint, error) {
	host, isIPv6, err := parseCleanHost(ep.Host)
	if err != nil {
		return normalizedEndpoint{}, err
	}

	port := ep.Port
	if port == 0 {
		port = defaultEndpointPort
	}
	if port < 1 || port > 65535 {
		return normalizedEndpoint{}, fmt.Errorf("invalid port %d", port)
	}

	fp := ep.Fingerprint
	if fp == "" {
		fp = defaultFingerprint
	}
	if err := validateEndpointRealityFields(ep.SNI, ep.PublicKey, ep.ShortID, fp); err != nil {
		return normalizedEndpoint{}, err
	}

	transport, flow, err := normalizeEndpointTransport(ep.Transport, ep.Flow)
	if err != nil {
		return normalizedEndpoint{}, err
	}

	xhttpPath, xhttpMode, xPadding, err := normalizeEndpointXHTTP(ep.XHTTPPath, ep.XHTTPMode, ep.XPaddingBytes)
	if err != nil {
		return normalizedEndpoint{}, err
	}

	xmux, err := normalizeEndpointXMux(ep.XMux)
	if err != nil {
		return normalizedEndpoint{}, err
	}

	label := strings.TrimSpace(ep.Label)
	if label == "" {
		label = fallbackEndpointLabel(idx)
	}
	if ep.ClientUUID != "" && !isValidUUID(ep.ClientUUID) {
		return normalizedEndpoint{}, errors.New("invalid client uuid")
	}

	return normalizedEndpoint{
		label:         label,
		host:          host,
		isIPv6:        isIPv6,
		port:          port,
		sni:           ep.SNI,
		publicKey:     ep.PublicKey,
		shortID:       ep.ShortID,
		fingerprint:   fp,
		transport:     transport,
		flow:          flow,
		xhttpPath:     xhttpPath,
		xhttpMode:     xhttpMode,
		xPaddingBytes: xPadding,
		xmux:          xmux,
		family:        ep.Family,
		clientUUID:    ep.ClientUUID,
	}, nil
}

func validateEndpointRealityFields(sni, publicKey, shortID, fp string) error {
	for _, f := range []struct {
		val  string
		name string
	}{
		{sni, "sni"},
		{publicKey, "public_key"},
		{shortID, "short_id"},
		{fp, "fingerprint"},
	} {
		if err := validateNoControlOrInlineSpace(f.val, f.name); err != nil {
			return err
		}
	}
	return nil
}

func validateNoControlOrInlineSpace(val, field string) error {
	if err := validateNoControl(val, field); err != nil {
		return err
	}
	if strings.ContainsAny(val, " \t") {
		return fmt.Errorf("%s contains whitespace", field)
	}
	return nil
}

func normalizeEndpointTransport(rawTransport, rawFlow string) (string, string, error) {
	if err := validateNoControl(rawTransport, "transport"); err != nil {
		return "", "", err
	}
	transport := strings.ToLower(strings.TrimSpace(rawTransport))
	if transport == "" {
		transport = defaultTransport
	}
	if transport == TransportVision {
		transport = TransportTCP
	}
	switch transport {
	case TransportXHTTP, TransportTCP, TransportWS, TransportGRPC, TransportHTTP:
	default:
		return "", "", fmt.Errorf("unsupported transport %q", rawTransport)
	}

	if err := validateNoControl(rawFlow, "flow"); err != nil {
		return "", "", err
	}
	if strings.IndexFunc(rawFlow, unicode.IsSpace) >= 0 {
		return "", "", errors.New("flow contains whitespace")
	}
	flow := rawFlow
	if transport == TransportTCP && flow == "" {
		flow = defaultVisionFlow
	}
	return transport, flow, nil
}

func normalizeEndpointXHTTP(rawPath, rawMode, rawPadding string) (string, string, string, error) {
	xhttpPath := rawPath
	if xhttpPath == "" {
		xhttpPath = defaultXHTTPPath
	}
	if err := validateNoControl(xhttpPath, "xhttp_path"); err != nil {
		return "", "", "", err
	}
	if !strings.HasPrefix(xhttpPath, "/") {
		xhttpPath = "/" + xhttpPath
	}

	xhttpMode := rawMode
	if xhttpMode == "" {
		xhttpMode = defaultXHTTPMode
	}
	if err := validateNoControlOrInlineSpace(xhttpMode, "xhttp_mode"); err != nil {
		return "", "", "", err
	}

	xPadding := rawPadding
	if xPadding == "" {
		xPadding = defaultXPaddingBytes
	}
	if err := validateNoControl(xPadding, "x_padding_bytes"); err != nil {
		return "", "", "", err
	}
	return xhttpPath, xhttpMode, xPadding, nil
}

func normalizeEndpointXMux(raw *XHTTPXMux) (*XHTTPXMux, error) {
	if raw == nil {
		return nil, nil
	}
	for _, f := range []struct {
		val  string
		name string
	}{
		{raw.MaxConcurrency, "xmux.max_concurrency"},
		{raw.MaxConnections, "xmux.max_connections"},
		{raw.CMaxReuseTimes, "xmux.c_max_reuse_times"},
		{raw.HMaxRequestTimes, "xmux.h_max_request_times"},
		{raw.HMaxReusableSecs, "xmux.h_max_reusable_secs"},
	} {
		if err := validateNoControlOrInlineSpace(f.val, f.name); err != nil {
			return nil, err
		}
	}
	if raw.HKeepAlivePeriod < -1 {
		return nil, errors.New("xmux h_keep_alive_period must be >= -1")
	}
	if isNonZeroXMuxSetting(raw.MaxConcurrency) && isNonZeroXMuxSetting(raw.MaxConnections) {
		return nil, errors.New("xmux max_concurrency and max_connections are mutually exclusive")
	}
	cp := *raw
	return &cp, nil
}

func isNonZeroXMuxSetting(val string) bool {
	return val != "" && val != "0"
}

func fallbackEndpointLabel(idx int) string {
	return fmt.Sprintf("Node %d", idx+1)
}

func parseCleanHost(raw string) (string, bool, error) {
	if raw == "" {
		return "", false, errors.New("empty host")
	}
	if err := validateNoControl(raw, "host"); err != nil {
		return "", false, err
	}
	if strings.ContainsAny(raw, " \t/?#@\\") {
		return "", false, errors.New("invalid host characters")
	}

	if strings.HasPrefix(raw, "[") || strings.HasSuffix(raw, "]") {
		if !strings.HasPrefix(raw, "[") || !strings.HasSuffix(raw, "]") {
			return "", false, errors.New("malformed bracketed host")
		}
		inner := raw[1 : len(raw)-1]
		addr, err := netip.ParseAddr(inner)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", false, errors.New("invalid bracketed ipv6 host")
		}
		return addr.String(), true, nil
	}

	if addr, err := netip.ParseAddr(raw); err == nil {
		if addr.Zone() != "" {
			return "", false, errors.New("ip host must not include zone")
		}
		return addr.String(), addr.Is6(), nil
	}

	if !isValidHostname(raw) {
		return "", false, errors.New("invalid hostname")
	}
	return raw, false, nil
}

func isValidHostname(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	if strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
		return false
	}
	for _, lbl := range strings.Split(s, ".") {
		if !isValidHostnameLabel(lbl) {
			return false
		}
	}
	return true
}

func isValidHostnameLabel(lbl string) bool {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false
	}
	for i := 0; i < len(lbl); i++ {
		if !isHostnameChar(lbl[i]) {
			return false
		}
	}
	return true
}

func isHostnameChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
}

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func validateNoControl(s, field string) error {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return fmt.Errorf("%s contains control character", field)
		}
	}
	return nil
}

// deduplicateTags returns deterministic unique proxy names avoiding collisions
// with each other and with reserved group/system tags.
func deduplicateTags(eps []normalizedEndpoint, reserved map[string]struct{}) []string {
	used := make(map[string]struct{}, len(eps)+len(reserved))
	for k := range reserved {
		used[k] = struct{}{}
	}

	// Count duplicate base labels so dual-stack nodes can use family suffixes when helpful.
	counts := make(map[string]int, len(eps))
	for _, ep := range eps {
		counts[ep.label]++
	}

	tags := make([]string, len(eps))
	for i, ep := range eps {
		candidate := ep.label
		if counts[ep.label] > 1 && ep.family != "" {
			fam := strings.ToUpper(strings.TrimSpace(ep.family))
			switch fam {
			case "IPV4":
				fam = "IPv4"
			case "IPV6":
				fam = "IPv6"
			}
			candidate = ep.label + " (" + fam + ")"
		}
		if _, exists := used[candidate]; exists {
			base := candidate
			for n := 2; ; n++ {
				try := fmt.Sprintf("%s #%d", base, n)
				if _, taken := used[try]; !taken {
					candidate = try
					break
				}
			}
		}
		used[candidate] = struct{}{}
		tags[i] = candidate
	}
	return tags
}
