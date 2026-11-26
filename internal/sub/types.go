package sub

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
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
	defaultFingerprint         = "chrome"
	defaultTransport           = TransportXHTTP
	defaultVisionFlow          = "xtls-rprx-vision"
	defaultXHTTPPath           = "/xhttp"
	defaultXHTTPMode           = "stream-one"
	defaultXPaddingBytes       = "100-1000"
)

// Sentinel errors returned by the subscription package.
var (
	ErrNotFound        = errors.New("subscription not found")
	ErrProfileInactive = errors.New("subscription profile inactive")
	ErrInvalidPrefix   = errors.New("invalid subscription prefix")
	ErrInvalidFormat   = errors.New("invalid subscription format")
	ErrInvalidProfile  = errors.New("invalid subscription profile")
)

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
	UpdateIntervalHours int
	SubscriptionURL     string
	Endpoints           []Endpoint
}

// Endpoint describes a single published VLESS + REALITY proxy node.
// Transport defaults to "xhttp" when empty and also supports "tcp" (and its alias "vision"),
// "ws", "grpc", and "http". Flow defaults to "xtls-rprx-vision" for TCP/Vision endpoints.
type Endpoint struct {
	Label         string
	Role          string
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
	Slot          int
	Family        string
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
	role          string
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
	slot          int
	family        string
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
	if !isValidUUID(p.VLESSUUID) {
		return nil, fmt.Errorf("%w: invalid vless uuid", ErrInvalidProfile)
	}

	out := make([]normalizedEndpoint, 0, len(p.Endpoints))
	for i, ep := range p.Endpoints {
		ne, err := normalizeEndpoint(ep, i)
		if err != nil {
			return nil, fmt.Errorf("%w: endpoint %d: %w", ErrInvalidProfile, i, err)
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

	label := strings.TrimSpace(ep.Label)
	if label == "" {
		label = fallbackEndpointLabel(ep.Role, idx)
	}

	return normalizedEndpoint{
		label:         label,
		role:          ep.Role,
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
		slot:          ep.Slot,
		family:        ep.Family,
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

func fallbackEndpointLabel(role string, idx int) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "relay":
		return fmt.Sprintf("Relay %d", idx+1)
	case "exit":
		return fmt.Sprintf("Exit %d", idx+1)
	default:
		return fmt.Sprintf("Node %d", idx+1)
	}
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
