package sub

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/prorok210/waygate/internal/subutil"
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
	ProtocolVLESS     = "vless"
	ProtocolHysteria2 = "hysteria2"
	ProtocolTUIC      = "tuic"
	ProtocolAnyTLS    = "anytls"

	SecurityReality = "reality"
	SecurityTLS     = "tls"
	SecurityNone    = "none"

	TransportXHTTP       = "xhttp"
	TransportTCP         = "tcp"
	TransportVision      = "vision"
	TransportWS          = "ws"
	TransportGRPC        = "grpc"
	TransportHTTP        = "http"
	TransportHTTPUpgrade = "httpupgrade"
)

const (
	defaultProfileTitle        = "Waygate"
	defaultUpdateIntervalHours = 12
	defaultEndpointPort        = 443
	defaultProtocol            = ProtocolVLESS
	defaultEncryption          = "none"
	defaultSecurity            = SecurityReality
	defaultFingerprint         = "firefox"
	defaultSpiderX             = "/"
	defaultTransport           = TransportXHTTP
	defaultVisionFlow          = "xtls-rprx-vision"
	defaultXHTTPPath           = "/xhttp"
	defaultXHTTPMode           = "stream-one"
	defaultXPaddingBytes       = "100-1000"

	// MaxCustomTemplateBytes bounds custom subscription page HTML templates to 256 KiB.
	MaxCustomTemplateBytes = 256 * 1024

	// MaxClientTemplateBytes bounds Clash/sing-box/Xray client template overrides to 256 KiB.
	MaxClientTemplateBytes = 256 * 1024

	// MaxMirrorURLs caps the number of configured subscription mirror origins.
	MaxMirrorURLs = 64

	// Default subscription page language and theme values.
	LangEN      = subutil.LangEN
	LangRU      = subutil.LangRU
	ThemeSystem = "system"
	ThemeDark   = "dark"
	ThemeLight  = "light"

	// Supported subscription client app identifiers for PageConfig.EnabledApps.
	AppHapp         = "happ"
	AppV2RayNG      = "v2rayng"
	AppV2RayTun     = "v2raytun"
	AppHiddify      = "hiddify"
	AppStreisand    = "streisand"
	AppShadowrocket = "shadowrocket"
	AppClash        = "clash"
	AppSingBox      = "singbox"
)

var defaultEnabledApps = []string{
	AppHapp,
	AppV2RayNG,
	AppV2RayTun,
	AppHiddify,
	AppStreisand,
	AppShadowrocket,
	AppClash,
	AppSingBox,
}

// Sentinel errors returned by the subscription package.
var (
	ErrNotFound              = errors.New("subscription not found")
	ErrProfileInactive       = errors.New("subscription profile inactive")
	ErrInvalidPrefix         = errors.New("invalid subscription prefix")
	ErrInvalidFormat         = subutil.ErrInvalidFormat
	ErrInvalidProfile        = errors.New("invalid subscription profile")
	ErrInvalidPageConfig     = errors.New("invalid subscription page config")
	ErrInvalidCustomTemplate = errors.New("invalid custom subscription template")
	ErrInvalidClientTemplate = errors.New("invalid client config template")
)

// PageConfig customizes the subscription landing page and metadata output.
type PageConfig struct {
	Title                 string   `json:"title,omitempty"`
	Subtitle              string   `json:"subtitle,omitempty"`
	SupportURL            string   `json:"support_url,omitempty"`
	Announcement          string   `json:"announcement,omitempty"`
	AnnounceURL           string   `json:"announce_url,omitempty"`
	DefaultLang           string   `json:"default_lang,omitempty"`
	DefaultTheme          string   `json:"default_theme,omitempty"`
	EnabledApps           []string `json:"enabled_apps,omitempty"`
	CustomTemplateEnabled bool     `json:"custom_template_enabled,omitempty"`
	CustomTemplateHTML    string   `json:"custom_template_html,omitempty"`
}

// RenderOptions configures optional client configuration template overrides.
type RenderOptions struct {
	ClashTemplate    string `json:"clash_template,omitempty"`
	SingboxTemplate  string `json:"singbox_template,omitempty"`
	XrayJSONTemplate string `json:"xray_json_template,omitempty"`
	SingboxCompat    string `json:"singbox_compat,omitempty"`
}

// Profile holds all subscription metadata and proxy endpoints for a user.
type Profile struct {
	Username              string
	VLESSUUID             string
	SubToken              string
	Status                UserStatus
	TrafficLimitBytes     int64
	TrafficUsedBytes      int64
	ExpireAt              *time.Time
	ProfileTitle          string
	SubscriptionName      string
	OwnerDisplayName      string
	PageConfig            *PageConfig
	RenderOptions         *RenderOptions
	UpdateIntervalHours   int
	SubscriptionURL       string
	MirrorURLs            []string
	ActiveSubscriptionURL string
	MaxDevices            int
	ActiveDevices         int
	HWIDMode              string
	Endpoints             []Endpoint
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

	announceURL, err := validateStrictHTTPURL(strings.TrimSpace(cfg.AnnounceURL), "announce_url")
	if err != nil {
		return PageConfig{}, err
	}
	out.AnnounceURL = announceURL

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

func validateStrictHTTPURL(raw, field string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if err := validateNoControl(raw, field); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPageConfig, err)
	}
	if strings.ContainsAny(raw, " \t\"'<>\\`") {
		return "", fmt.Errorf("%w: %s contains forbidden characters", ErrInvalidPageConfig, field)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: invalid %s", ErrInvalidPageConfig, field)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: %s must not contain userinfo", ErrInvalidPageConfig, field)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("%w: %s must use http or https scheme", ErrInvalidPageConfig, field)
	}
	if u.Host == "" {
		return "", fmt.Errorf("%w: %s missing host", ErrInvalidPageConfig, field)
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
	MaxConcurrency   string `json:"maxConcurrency,omitempty"`
	MaxConnections   string `json:"maxConnections,omitempty"`
	CMaxReuseTimes   string `json:"cMaxReuseTimes,omitempty"`
	HMaxRequestTimes string `json:"hMaxRequestTimes,omitempty"`
	HMaxReusableSecs string `json:"hMaxReusableSecs,omitempty"`
	HKeepAlivePeriod int    `json:"hKeepAlivePeriod,omitempty"`
}

// XHTTPExtra configures structured Xray XHTTP extra parameters and custom extra fields.
type XHTTPExtra struct {
	XPaddingBytes        string         `json:"xPaddingBytes,omitempty"`
	XMux                 *XHTTPXMux     `json:"xmux,omitempty"`
	NoGRPCHeader         *bool          `json:"noGRPCHeader,omitempty"`
	SCMaxEachPostBytes   any            `json:"scMaxEachPostBytes,omitempty"`
	SCMinPostsIntervalMs any            `json:"scMinPostsIntervalMs,omitempty"`
	DownloadSettings     map[string]any `json:"downloadSettings,omitempty"`
	ExtraFields          map[string]any `json:"-"`
}

// ClientSockopt configures client-side socket options (e.g. Xray streamSettings.sockopt).
type ClientSockopt struct {
	TCPKeepAliveInterval int    `json:"tcpKeepAliveInterval,omitempty"`
	TCPKeepAliveIdle     int    `json:"tcpKeepAliveIdle,omitempty"`
	TCPFastOpen          *bool  `json:"tcpFastOpen,omitempty"`
	TCPNoDelay           *bool  `json:"tcpNoDelay,omitempty"`
	TCPMptcp             *bool  `json:"tcpMptcp,omitempty"`
	DomainStrategy       string `json:"domainStrategy,omitempty"`
	DialerProxy          string `json:"dialerProxy,omitempty"`
	Mark                 int    `json:"mark,omitempty"`
	Interface            string `json:"interface,omitempty"`
}

// Endpoint describes a single published client proxy endpoint.
// Protocol defaults to "vless", Security defaults to "reality", Encryption defaults to "none",
// Fingerprint defaults to "firefox", and Transport defaults to "xhttp" (also supporting "tcp",
// "vision", "ws", "grpc", "http", and "httpupgrade").
type Endpoint struct {
	Protocol                 string
	Label                    string
	Host                     string
	Port                     int
	Family                   string
	ClientUUID               string
	Password                 string
	Encryption               string
	Flow                     string
	Security                 string
	SNI                      string
	TLSInsecure              bool
	Fingerprint              string
	PublicKey                string
	ShortID                  string
	SpiderX                  string
	ALPN                     []string
	Transport                string
	HTTPHost                 string
	XHTTPPath                string
	XHTTPMode                string
	XPaddingBytes            string
	XMux                     *XHTTPXMux
	XHTTPExtra               *XHTTPExtra
	Sockopt                  *ClientSockopt
	PortHopping              string
	Obfs                     string
	ObfsPassword             string
	UpMbps                   int
	DownMbps                 int
	CongestionControl        string
	UDPRelayMode             string
	ZeroRTTHandshake         bool
	IdleSessionCheckInterval string
	IdleSessionTimeout       string
	MinIdleSession           int
	SourceCoreType           string
	EntryCoreType            string
}

func isXHTTPEndpoint(ep Endpoint) bool {
	p := strings.ToLower(strings.TrimSpace(ep.Protocol))
	if p != "" && p != ProtocolVLESS {
		return false
	}
	t := strings.ToLower(strings.TrimSpace(ep.Transport))
	return t == "" || t == TransportXHTTP
}

func isXrayCompatibleEndpoint(ep Endpoint) bool {
	p := strings.ToLower(strings.TrimSpace(ep.Protocol))
	return p == "" || p == ProtocolVLESS
}

// HasXHTTPEndpoints reports whether profile p contains at least one endpoint using
// Xray's XHTTP transport (including VLESS endpoints whose Transport is empty).
func HasXHTTPEndpoints(p *Profile) bool {
	if p == nil {
		return false
	}
	for _, ep := range p.Endpoints {
		if isXHTTPEndpoint(ep) {
			return true
		}
	}
	return false
}

// HasNonXrayEndpoints reports whether profile p contains at least one non-VLESS endpoint
// (e.g. hysteria2, tuic, anytls) that Xray-core client JSON cannot represent.
func HasNonXrayEndpoints(p *Profile) bool {
	if p == nil {
		return false
	}
	for _, ep := range p.Endpoints {
		if !isXrayCompatibleEndpoint(ep) {
			return true
		}
	}
	return false
}

// FilterSingBoxCompatibleProfile returns a shallow copy of p containing only endpoints
// whose protocol/transport is natively supported by sing-box (excluding Xray XHTTP endpoints).
func FilterSingBoxCompatibleProfile(p *Profile) (*Profile, bool) {
	if p == nil || len(p.Endpoints) == 0 {
		return nil, false
	}
	compat := make([]Endpoint, 0, len(p.Endpoints))
	for _, ep := range p.Endpoints {
		if isXHTTPEndpoint(ep) {
			continue
		}
		compat = append(compat, ep)
	}
	if len(compat) == 0 {
		return nil, false
	}
	cp := *p
	cp.Endpoints = compat
	return &cp, true
}

// FilterXrayCompatibleProfile returns a shallow copy of p containing only VLESS endpoints.
func FilterXrayCompatibleProfile(p *Profile) (*Profile, bool) {
	if p == nil || len(p.Endpoints) == 0 {
		return nil, false
	}
	compat := make([]Endpoint, 0, len(p.Endpoints))
	for _, ep := range p.Endpoints {
		if isXrayCompatibleEndpoint(ep) {
			compat = append(compat, ep)
		}
	}
	if len(compat) == 0 {
		return nil, false
	}
	cp := *p
	cp.Endpoints = compat
	return &cp, true
}

// Provider fetches subscription profiles by subscription token.
type Provider interface {
	GetProfileByToken(ctx context.Context, subToken string) (*Profile, error)
}

// DeviceCheckResult summarizes an atomic HWID device-limit check.
type DeviceCheckResult struct {
	Allowed  bool
	Warning  string
	Count    int
	MaxCount int
}

// DeviceTracker records hashed HWID bindings and evaluates per-subscription device limits.
type DeviceTracker interface {
	CheckAndRecordDevice(ctx context.Context, subToken, hwidHash, hwidPrefix, userAgent string, now time.Time) (DeviceCheckResult, error)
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
	protocol                 string
	label                    string
	host                     string
	isIPv6                   bool
	port                     int
	family                   string
	clientUUID               string
	password                 string
	encryption               string
	flow                     string
	security                 string
	sni                      string
	tlsInsecure              bool
	fingerprint              string
	publicKey                string
	shortID                  string
	spiderX                  string
	alpn                     []string
	transport                string
	httpHost                 string
	xhttpPath                string
	xhttpMode                string
	rawXHTTPMode             string
	xPaddingBytes            string
	xmux                     *XHTTPXMux
	xhttpExtra               *XHTTPExtra
	sockopt                  *ClientSockopt
	portHopping              string
	obfs                     string
	obfsPassword             string
	upMbps                   int
	downMbps                 int
	congestionControl        string
	udpRelayMode             string
	zeroRTTHandshake         bool
	idleSessionCheckInterval string
	idleSessionTimeout       string
	minIdleSession           int
	sourceCoreType           string
	entryCoreType            string
}

func (ep normalizedEndpoint) supportsUTLS() bool {
	return ep.protocol != ProtocolHysteria2 && ep.protocol != ProtocolTUIC
}

func (ep normalizedEndpoint) effectivePassword(fallback string) string {
	if ep.password != "" {
		return ep.password
	}
	if ep.clientUUID != "" {
		return ep.clientUUID
	}
	return fallback
}

func filterXrayEndpoints(eps []normalizedEndpoint) []normalizedEndpoint {
	out := make([]normalizedEndpoint, 0, len(eps))
	for _, ep := range eps {
		if ep.protocol == ProtocolVLESS {
			out = append(out, ep)
		}
	}
	return out
}

func filterSingBoxEndpoints(eps []normalizedEndpoint, legacy bool) []normalizedEndpoint {
	out := make([]normalizedEndpoint, 0, len(eps))
	for _, ep := range eps {
		if ep.protocol == ProtocolVLESS && ep.transport == TransportXHTTP {
			continue
		}
		if legacy && ep.protocol == ProtocolAnyTLS {
			continue
		}
		out = append(out, ep)
	}
	return out
}

func (ep normalizedEndpoint) effectiveHTTPHost() string {
	if ep.httpHost != "" {
		return ep.httpHost
	}
	return ep.sni
}

func (ep normalizedEndpoint) effectiveSpiderX() string {
	if ep.spiderX != "" {
		return ep.spiderX
	}
	return defaultSpiderX
}

func (ep normalizedEndpoint) effectiveXMux() *XHTTPXMux {
	if ep.xhttpExtra != nil && ep.xhttpExtra.XMux != nil {
		return ep.xhttpExtra.XMux
	}
	return ep.xmux
}

func (ep normalizedEndpoint) effectiveXPaddingBytes() string {
	if ep.xhttpExtra != nil && ep.xhttpExtra.XPaddingBytes != "" {
		return ep.xhttpExtra.XPaddingBytes
	}
	return ep.xPaddingBytes
}

func (ep normalizedEndpoint) effectiveGRPCServiceName() string {
	svc := strings.TrimPrefix(ep.xhttpPath, "/")
	if svc == "" {
		return "grpc"
	}
	return svc
}

func (ep normalizedEndpoint) isL4Relayed() bool {
	if ep.entryCoreType == "" {
		return false
	}
	if ep.sourceCoreType != "" && ep.entryCoreType != ep.sourceCoreType {
		return true
	}
	return ep.entryCoreType == "haproxy"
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
		if ne.password == "" {
			ne.password = ne.clientUUID
		}
		out = append(out, ne)
	}
	return out, nil
}

func normalizeEndpoint(ep Endpoint, idx int) (normalizedEndpoint, error) {
	ne, err := normalizeEndpointBase(ep, idx)
	if err != nil {
		return normalizedEndpoint{}, err
	}
	if err := populateEndpointSecurityAndTransport(&ne, ep); err != nil {
		return normalizedEndpoint{}, err
	}
	if err := populateEndpointExtras(&ne, ep); err != nil {
		return normalizedEndpoint{}, err
	}
	return ne, nil
}

func normalizeEndpointBase(ep Endpoint, idx int) (normalizedEndpoint, error) {
	protocol, err := normalizeEndpointProtocol(ep.Protocol)
	if err != nil {
		return normalizedEndpoint{}, err
	}
	host, isIPv6, err := parseCleanHost(ep.Host)
	if err != nil {
		return normalizedEndpoint{}, err
	}
	port, err := normalizeEndpointPort(ep.Port)
	if err != nil {
		return normalizedEndpoint{}, err
	}
	encryption, err := normalizeEndpointEncryption(ep.Encryption)
	if err != nil {
		return normalizedEndpoint{}, err
	}
	family, err := normalizeEndpointFamily(ep.Family)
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
	if err := validateNoControl(ep.Password, "password"); err != nil {
		return normalizedEndpoint{}, err
	}
	return normalizedEndpoint{
		protocol:    protocol,
		label:       label,
		host:        host,
		isIPv6:      isIPv6,
		port:        port,
		family:      family,
		clientUUID:  ep.ClientUUID,
		password:    ep.Password,
		encryption:  encryption,
		tlsInsecure: ep.TLSInsecure,
	}, nil
}

func populateEndpointSecurityAndTransport(ne *normalizedEndpoint, ep Endpoint) error {
	rawSec := ep.Security
	if ne.protocol != ProtocolVLESS && strings.TrimSpace(rawSec) == "" {
		rawSec = SecurityTLS
	}
	security, fp, err := normalizeEndpointSecurity(rawSec, ep.SNI, ep.PublicKey, ep.ShortID, ep.Fingerprint, ep.SpiderX)
	if err != nil {
		return err
	}
	alpn, err := normalizeEndpointALPN(ep.ALPN)
	if err != nil {
		return err
	}
	var transport, flow string
	if ne.protocol == ProtocolVLESS {
		transport, flow, err = normalizeEndpointTransport(ep.Transport, ep.Flow, security)
		if err != nil {
			return err
		}
	} else if security != SecurityTLS {
		return fmt.Errorf("protocol %q requires security %q (got %q)", ne.protocol, SecurityTLS, security)
	}
	if err := validateNoControlOrInlineSpace(ep.HTTPHost, "http_host"); err != nil {
		return err
	}
	ne.security = security
	ne.sni = ep.SNI
	if ne.supportsUTLS() {
		ne.fingerprint = fp
	}
	ne.publicKey = ep.PublicKey
	ne.shortID = ep.ShortID
	ne.spiderX = ep.SpiderX
	ne.alpn = alpn
	ne.transport = transport
	ne.flow = flow
	ne.httpHost = ep.HTTPHost
	return populateNonVLESSFields(ne, ep)
}

func populateNonVLESSFields(ne *normalizedEndpoint, ep Endpoint) error {
	for _, f := range []struct {
		val  string
		name string
	}{
		{ep.PortHopping, "port_hopping"},
		{ep.Obfs, "obfs"},
		{ep.ObfsPassword, "obfs_password"},
		{ep.CongestionControl, "congestion_control"},
		{ep.UDPRelayMode, "udp_relay_mode"},
		{ep.IdleSessionCheckInterval, "idle_session_check_interval"},
		{ep.IdleSessionTimeout, "idle_session_timeout"},
	} {
		if err := validateNoControl(f.val, f.name); err != nil {
			return err
		}
	}
	ne.portHopping = strings.TrimSpace(ep.PortHopping)
	ne.obfs = strings.ToLower(strings.TrimSpace(ep.Obfs))
	ne.obfsPassword = ep.ObfsPassword
	ne.upMbps = ep.UpMbps
	ne.downMbps = ep.DownMbps
	ne.congestionControl = strings.ToLower(strings.TrimSpace(ep.CongestionControl))
	ne.udpRelayMode = strings.ToLower(strings.TrimSpace(ep.UDPRelayMode))
	ne.zeroRTTHandshake = ep.ZeroRTTHandshake
	ne.idleSessionCheckInterval = strings.TrimSpace(ep.IdleSessionCheckInterval)
	ne.idleSessionTimeout = strings.TrimSpace(ep.IdleSessionTimeout)
	ne.minIdleSession = ep.MinIdleSession
	return nil
}

func populateEndpointExtras(ne *normalizedEndpoint, ep Endpoint) error {
	xhttpPath, xhttpMode, rawXHTTPMode, xPadding, err := normalizeEndpointXHTTP(ep.XHTTPPath, ep.XHTTPMode, ep.XPaddingBytes)
	if err != nil {
		return err
	}
	xmux, xhttpExtra, err := normalizeEndpointXMuxAndExtra(ep.XMux, ep.XHTTPExtra)
	if err != nil {
		return err
	}
	sockopt, err := normalizeEndpointSockopt(ep.Sockopt)
	if err != nil {
		return err
	}
	sourceCore, err := normalizeCoreType(ep.SourceCoreType, "source_core_type")
	if err != nil {
		return err
	}
	entryCore, err := normalizeCoreType(ep.EntryCoreType, "entry_core_type")
	if err != nil {
		return err
	}
	ne.xhttpPath = xhttpPath
	ne.xhttpMode = xhttpMode
	ne.rawXHTTPMode = rawXHTTPMode
	ne.xPaddingBytes = xPadding
	ne.xmux = xmux
	ne.xhttpExtra = xhttpExtra
	ne.sockopt = sockopt
	ne.sourceCoreType = sourceCore
	ne.entryCoreType = entryCore
	return nil
}

func normalizeEndpointProtocol(raw string) (string, error) {
	if err := validateNoControl(raw, "protocol"); err != nil {
		return "", err
	}
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return defaultProtocol, nil
	}
	switch p {
	case ProtocolVLESS, ProtocolHysteria2, ProtocolTUIC, ProtocolAnyTLS:
		return p, nil
	default:
		return "", fmt.Errorf("unsupported protocol %q", raw)
	}
}

func normalizeEndpointPort(port int) (int, error) {
	if port == 0 {
		return defaultEndpointPort, nil
	}
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %d", port)
	}
	return port, nil
}

func normalizeEndpointSecurity(rawSec, sni, publicKey, shortID, rawFP, spiderX string) (string, string, error) {
	if err := validateNoControl(rawSec, "security"); err != nil {
		return "", "", err
	}
	sec := strings.ToLower(strings.TrimSpace(rawSec))
	if sec == "" {
		sec = defaultSecurity
	}
	switch sec {
	case SecurityReality, SecurityTLS, SecurityNone:
	default:
		return "", "", fmt.Errorf("unsupported security %q", rawSec)
	}

	fp := rawFP
	if fp == "" {
		fp = defaultFingerprint
	}
	if err := validateEndpointRealityFields(sni, publicKey, shortID, fp, spiderX); err != nil {
		return "", "", err
	}
	return sec, fp, nil
}

func normalizeEndpointEncryption(raw string) (string, error) {
	if err := validateNoControlOrInlineSpace(raw, "encryption"); err != nil {
		return "", err
	}
	enc := strings.TrimSpace(raw)
	if enc == "" {
		return defaultEncryption, nil
	}
	return enc, nil
}

func normalizeEndpointALPN(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if err := validateNoControlOrInlineSpace(item, "alpn"); err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			return nil, errors.New("alpn entry must not be empty")
		}
		out = append(out, trimmed)
	}
	return out, nil
}

func normalizeEndpointFamily(raw string) (string, error) {
	if err := validateNoControlOrInlineSpace(raw, "family"); err != nil {
		return "", err
	}
	fam := strings.ToLower(strings.TrimSpace(raw))
	switch fam {
	case "", "ipv4", "ipv6":
		return fam, nil
	default:
		return "", fmt.Errorf("unsupported family %q", raw)
	}
}

func normalizeCoreType(raw, field string) (string, error) {
	if err := validateNoControlOrInlineSpace(raw, field); err != nil {
		return "", err
	}
	val := strings.ToLower(strings.TrimSpace(raw))
	if val == "" {
		return "", nil
	}
	if len(val) > 32 || !isSafeTokenChars(val) {
		return "", fmt.Errorf("%s contains invalid characters", field)
	}
	return val, nil
}

func validateEndpointRealityFields(sni, publicKey, shortID, fp, spiderX string) error {
	for _, f := range []struct {
		val  string
		name string
	}{
		{sni, "sni"},
		{publicKey, "public_key"},
		{shortID, "short_id"},
		{fp, "fingerprint"},
		{spiderX, "spider_x"},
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

func normalizeEndpointTransport(rawTransport, rawFlow, security string) (string, string, error) {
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
	case TransportXHTTP, TransportTCP, TransportWS, TransportGRPC, TransportHTTP, TransportHTTPUpgrade:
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
	if transport == TransportTCP && flow == "" && security != SecurityNone {
		flow = defaultVisionFlow
	}
	return transport, flow, nil
}

func normalizeEndpointXHTTP(rawPath, rawMode, rawPadding string) (string, string, string, string, error) {
	xhttpPath := rawPath
	if xhttpPath == "" {
		xhttpPath = defaultXHTTPPath
	}
	if err := validateNoControl(xhttpPath, "xhttp_path"); err != nil {
		return "", "", "", "", err
	}
	if !strings.HasPrefix(xhttpPath, "/") {
		xhttpPath = "/" + xhttpPath
	}

	if err := validateNoControlOrInlineSpace(rawMode, "xhttp_mode"); err != nil {
		return "", "", "", "", err
	}
	xhttpMode := rawMode
	if xhttpMode == "" {
		xhttpMode = defaultXHTTPMode
	}

	xPadding := rawPadding
	if xPadding == "" {
		xPadding = defaultXPaddingBytes
	}
	if err := validateNoControl(xPadding, "x_padding_bytes"); err != nil {
		return "", "", "", "", err
	}
	return xhttpPath, xhttpMode, rawMode, xPadding, nil
}

func normalizeEndpointXMuxAndExtra(rawXMux *XHTTPXMux, rawExtra *XHTTPExtra) (*XHTTPXMux, *XHTTPExtra, error) {
	xmux, err := normalizeEndpointXMux(rawXMux)
	if err != nil {
		return nil, nil, err
	}
	extra, err := normalizeEndpointXHTTPExtra(rawExtra)
	if err != nil {
		return nil, nil, err
	}
	if xmux != nil && extra != nil && extra.XMux != nil && *xmux != *extra.XMux {
		return nil, nil, errors.New("conflicting xmux and xhttp_extra.xmux")
	}
	return xmux, extra, nil
}

func normalizeEndpointXHTTPExtra(raw *XHTTPExtra) (*XHTTPExtra, error) {
	if raw == nil {
		return nil, nil
	}
	if err := validateNoControl(raw.XPaddingBytes, "xhttp_extra.x_padding_bytes"); err != nil {
		return nil, err
	}
	xmux, err := normalizeEndpointXMux(raw.XMux)
	if err != nil {
		return nil, err
	}
	if err := validateExtraNumericOrRange(raw.SCMaxEachPostBytes, "xhttp_extra.sc_max_each_post_bytes"); err != nil {
		return nil, err
	}
	if err := validateExtraNumericOrRange(raw.SCMinPostsIntervalMs, "xhttp_extra.sc_min_posts_interval_ms"); err != nil {
		return nil, err
	}
	downloadSettings, err := cloneAndValidateAnyMap(raw.DownloadSettings, "xhttp_extra.download_settings", 0)
	if err != nil {
		return nil, err
	}
	extraFields, err := cloneAndValidateAnyMap(raw.ExtraFields, "xhttp_extra.extra_fields", 0)
	if err != nil {
		return nil, err
	}
	var noGRPCHeader *bool
	if raw.NoGRPCHeader != nil {
		v := *raw.NoGRPCHeader
		noGRPCHeader = &v
	}
	return &XHTTPExtra{
		XPaddingBytes:        raw.XPaddingBytes,
		XMux:                 xmux,
		NoGRPCHeader:         noGRPCHeader,
		SCMaxEachPostBytes:   cloneValidatedExtraVal(raw.SCMaxEachPostBytes),
		SCMinPostsIntervalMs: cloneValidatedExtraVal(raw.SCMinPostsIntervalMs),
		DownloadSettings:     downloadSettings,
		ExtraFields:          extraFields,
	}, nil
}

func validateExtraNumericOrRange(v any, field string) error {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case string:
		return validateNoControlOrInlineSpace(val, field)
	case int:
		if val < 0 {
			return fmt.Errorf("%s must be >= 0", field)
		}
		return nil
	case int64:
		if val < 0 {
			return fmt.Errorf("%s must be >= 0", field)
		}
		return nil
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
			return fmt.Errorf("%s must be finite and >= 0", field)
		}
		return nil
	case map[string]any:
		_, err := cloneAndValidateAnyMap(val, field, 0)
		return err
	default:
		return fmt.Errorf("unsupported type for %s", field)
	}
}

func cloneValidatedExtraVal(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	cp, err := cloneAndValidateAnyMap(m, "extra", 0)
	if err != nil {
		return nil
	}
	return cp
}

func cloneAndValidateAnyMap(m map[string]any, field string, depth int) (map[string]any, error) {
	if m == nil {
		return nil, nil
	}
	if depth > 16 {
		return nil, fmt.Errorf("%s exceeds max nesting depth", field)
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k == "" {
			return nil, fmt.Errorf("%s contains empty key", field)
		}
		if err := validateNoControl(k, field+".key"); err != nil {
			return nil, err
		}
		cloned, err := cloneAndValidateAnyVal(v, field+"."+k, depth+1)
		if err != nil {
			return nil, err
		}
		out[k] = cloned
	}
	return out, nil
}

func cloneAndValidateAnyVal(v any, field string, depth int) (any, error) {
	if depth > 16 {
		return nil, fmt.Errorf("%s exceeds max nesting depth", field)
	}
	switch val := v.(type) {
	case nil, bool, int, int64, uint64:
		return val, nil
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return nil, fmt.Errorf("%s contains non-finite number", field)
		}
		return val, nil
	case string:
		if err := validateNoControl(val, field); err != nil {
			return nil, err
		}
		return val, nil
	case map[string]any:
		return cloneAndValidateAnyMap(val, field, depth)
	case []any:
		return cloneAndValidateAnySlice(val, field, depth)
	case []string:
		return cloneAndValidateStringSlice(val, field)
	default:
		return nil, fmt.Errorf("%s contains unsupported value type %T", field, v)
	}
}

func cloneAndValidateAnySlice(val []any, field string, depth int) ([]any, error) {
	out := make([]any, len(val))
	for i, item := range val {
		c, err := cloneAndValidateAnyVal(item, field, depth+1)
		if err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func cloneAndValidateStringSlice(val []string, field string) ([]string, error) {
	out := make([]string, len(val))
	for i, s := range val {
		if err := validateNoControl(s, field); err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

func normalizeEndpointSockopt(raw *ClientSockopt) (*ClientSockopt, error) {
	if raw == nil {
		return nil, nil
	}
	if raw.TCPKeepAliveInterval < 0 || raw.TCPKeepAliveIdle < 0 || raw.Mark < 0 {
		return nil, errors.New("sockopt numeric values must be >= 0")
	}
	for _, f := range []struct {
		val  string
		name string
	}{
		{raw.DomainStrategy, "sockopt.domain_strategy"},
		{raw.DialerProxy, "sockopt.dialer_proxy"},
		{raw.Interface, "sockopt.interface"},
	} {
		if err := validateNoControlOrInlineSpace(f.val, f.name); err != nil {
			return nil, err
		}
	}
	cp := *raw
	if raw.TCPFastOpen != nil {
		v := *raw.TCPFastOpen
		cp.TCPFastOpen = &v
	}
	if raw.TCPNoDelay != nil {
		v := *raw.TCPNoDelay
		cp.TCPNoDelay = &v
	}
	if raw.TCPMptcp != nil {
		v := *raw.TCPMptcp
		cp.TCPMptcp = &v
	}
	return &cp, nil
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
