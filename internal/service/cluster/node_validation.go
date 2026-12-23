package cluster

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver/xray"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

// IsValidOptionalPort reports whether p is 0 or a valid TCP/UDP port.
func IsValidOptionalPort(p int) bool {
	return p >= 0 && p <= 65535
}

// ValidateNodeConnectionModeAndAddr validates and canonicalizes node connection_mode and agent_addr.
func ValidateNodeConnectionModeAndAddr(n *store.Node) error {
	if n.ConnectionMode == "" {
		n.ConnectionMode = store.NodeConnectionModeDirect
	}
	if n.ConnectionMode != store.NodeConnectionModeDirect && n.ConnectionMode != store.NodeConnectionModeReverse {
		return errors.New("connection_mode must be 'direct' or 'reverse'")
	}
	if n.ConnectionMode == store.NodeConnectionModeReverse && strings.TrimSpace(n.AgentID) == "" {
		return errors.New("reverse-tunnel nodes must be enrolled via join token")
	}
	if n.ConnectionMode == store.NodeConnectionModeDirect || strings.TrimSpace(n.AgentAddr) != "" {
		canonAddr, err := ValidateAgentAddr(n.AgentAddr)
		if err != nil {
			return err
		}
		n.AgentAddr = canonAddr
	}
	return nil
}

// EnsureEmptyCoreConfigForNone rejects non-empty core_config JSON when core_type is "none".
func EnsureEmptyCoreConfigForNone(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		return errors.New("core_config must be an empty JSON object when core_type is 'none'")
	}
	if len(obj) > 0 {
		return errors.New("core_config must be empty when core_type is 'none'")
	}
	return nil
}

// ValidateNodeXrayTransports validates and normalizes legacy client/transit transports on an Xray node.
func ValidateNodeXrayTransports(n *store.Node) error {
	clientTransport, err := topology.NormalizeClientTransport(n.ClientTransport)
	if err != nil {
		return errors.New("client_transport must be 'xhttp' or 'vision'")
	}
	n.ClientTransport = clientTransport
	transitTransport, err := topology.NormalizeTransitTransport(n.TransitTransport)
	if err != nil {
		return errors.New("transit_transport must be 'xhttp' or 'vision'")
	}
	n.TransitTransport = transitTransport
	return nil
}

// ValidateOptionalPublicEndpoints validates and normalizes optional public IPv4, IPv6, and domain values.
func ValidateOptionalPublicEndpoints(rawIPv4, rawIPv6, rawDomain string) (ipv4, ipv6, domain string, err error) {
	if rawIPv4 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(rawIPv4, ipmgmt.FamilyIPv4)
		if ipErr != nil {
			return "", "", "", errors.New("invalid public_ipv4")
		}
		ipv4 = ip.String()
	}
	if rawIPv6 != "" {
		ip, ipErr := ipmgmt.ValidatePublicIPFamily(rawIPv6, ipmgmt.FamilyIPv6)
		if ipErr != nil {
			return "", "", "", errors.New("invalid public_ipv6")
		}
		ipv6 = ip.String()
	}
	if rawDomain != "" {
		normDomain, domErr := topology.ValidatePublicDomain(rawDomain)
		if domErr != nil {
			return "", "", "", errors.New("invalid public_domain")
		}
		domain = normDomain
	}
	return ipv4, ipv6, domain, nil
}

// ValidateNodePublicIPs validates and normalizes a node's public IPs, public domain, and wg_ip.
func ValidateNodePublicIPs(n *store.Node) error {
	ipv4, ipv6, domain, err := ValidateOptionalPublicEndpoints(n.PublicIPv4, n.PublicIPv6, n.PublicDomain)
	if err != nil {
		return err
	}
	n.PublicIPv4 = ipv4
	n.PublicIPv6 = ipv6
	n.PublicDomain = domain
	if err := topology.ValidateWGIP(n.WGIP); err != nil {
		return errors.New("invalid wg_ip")
	}
	return nil
}

// ValidateNodeCoreAndMode validates core_type, config_mode, and core_config normalization using reg.
func ValidateNodeCoreAndMode(reg *core.Registry, n *store.Node) (core.CoreDriver, error) {
	coreType := NormalizeCoreTypeForDiff(n.CoreType)
	n.CoreType = coreType
	configMode := NormalizeConfigModeForDiff(n.ConfigMode)
	n.ConfigMode = configMode
	if configMode != core.ConfigModeManaged && configMode != core.ConfigModeTemplate && configMode != core.ConfigModeRaw {
		return nil, errors.New("config_mode must be 'managed', 'template', or 'raw'")
	}
	if coreType == core.CoreTypeNone {
		if configMode != core.ConfigModeManaged {
			return nil, errors.New("config_mode must be 'managed' when core_type is 'none'")
		}
		if err := EnsureEmptyCoreConfigForNone(n.CoreConfigJSON); err != nil {
			return nil, err
		}
		n.CoreConfigJSON = "{}"
		return nil, nil
	}
	drv, ok := reg.Get(coreType)
	if !ok {
		return nil, fmt.Errorf("unsupported core_type %q", coreType)
	}
	normCoreJSON, err := drv.NormalizeCoreConfig(n.CoreConfigJSON)
	if err != nil {
		return nil, err
	}
	n.CoreConfigJSON = normCoreJSON
	return drv, nil
}

// ValidateAndApplyRealityPrivateKey validates a raw X25519 private key and derives/verifies node.RealityPublicKey.
func ValidateAndApplyRealityPrivateKey(privKeyRaw string, pubKeyProvided bool, node *store.Node) (string, error) {
	privKey := strings.TrimSpace(privKeyRaw)
	if privKey == "" {
		return "", nil
	}
	derivedPub, err := xray.DeriveRealityPublicKey(privKey)
	if err != nil {
		return "", errors.New("invalid reality_private_key: must be a 43-character raw base64url X25519 private key")
	}
	if !pubKeyProvided || node.RealityPublicKey == "" {
		node.RealityPublicKey = derivedPub
	} else if node.RealityPublicKey != derivedPub {
		return "", errors.New("reality_public_key does not match reality_private_key")
	}
	return privKey, nil
}

// ValidateVPNUsername validates a VPN account username and rejects reserved transit prefixes.
func ValidateVPNUsername(raw string) (string, error) {
	u, err := ValidateSafeName(raw, 64, "username")
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(u)
	if lower == "egress" || strings.HasPrefix(lower, "egress-") ||
		lower == "transit" || strings.HasPrefix(lower, "transit-") ||
		lower == "chain" || strings.HasPrefix(lower, "chain-") {
		return "", errors.New("username is reserved for transit accounts")
	}
	return u, nil
}

// ValidateAgentAddr validates a node's agent_addr fail-closed: it accepts canonical
// literal IPv4/IPv6 host:port or valid RFC 1123 DNS hostnames (normalized to lowercase).
func ValidateAgentAddr(addr string) (string, error) {
	host, portStr, err := validateAgentAddrSyntax(addr)
	if err != nil {
		return "", err
	}
	canonHost, err := validateAgentAddrHost(addr, host)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(canonHost, portStr), nil
}

func validateAgentAddrSyntax(addr string) (string, string, error) {
	if addr == "" || strings.TrimSpace(addr) != addr || strings.ContainsAny(addr, " \t\r\n/\\@?#%") || strings.Contains(addr, "://") {
		return "", "", errors.New("agent_addr must be canonical host:port without scheme, zone, or path")
	}
	if hasStrictControlChars(addr) {
		return "", "", errors.New("agent_addr contains control characters")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", "", errors.New("agent_addr must be valid host:port")
	}
	if err := validatePortString(portStr); err != nil {
		return "", "", errors.New("agent_addr has invalid port")
	}
	return host, portStr, nil
}

func hasStrictControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func validatePortString(portStr string) error {
	if portStr == "" || len(portStr) > 5 {
		return errors.New("invalid port")
	}
	if portStr[0] == '0' {
		return errors.New("port must not have leading zeros")
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return errors.New("port must be numeric")
		}
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("port out of range 1..65535")
	}
	return nil
}

func validateAgentAddrHost(addr, host string) (string, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return validateAgentAddrIP(addr, ip)
	}
	if strings.HasPrefix(addr, "[") || strings.ContainsAny(host, ":[]") {
		return "", errors.New("agent_addr host must be a valid literal IP or RFC 1123 DNS hostname")
	}
	return validateAgentAddrDNS(host)
}

func validateAgentAddrIP(addr string, ip netip.Addr) (string, error) {
	if !ip.IsValid() || ip.Zone() != "" || ip.Is4In6() {
		return "", errors.New("agent_addr must use a canonical IPv4 or IPv6 literal without zone or IPv4-mapped form")
	}
	if ip.Is4() && strings.HasPrefix(addr, "[") {
		return "", errors.New("agent_addr IPv4 literal must not be bracketed")
	}
	if ip.Is6() && strings.ContainsRune(addr, '.') {
		return "", errors.New("agent_addr IPv6 literal must use canonical hex notation")
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return "", errors.New("agent_addr cannot be wildcard, link-local, or multicast IP")
	}
	return ip.String(), nil
}

func validateAgentAddrDNS(host string) (string, error) {
	if len(host) == 0 || len(host) > 253 {
		return "", errors.New("agent_addr hostname length must be 1..253")
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", errors.New("agent_addr hostname must not start or end with '.'")
	}
	// Validate strict ASCII before lowercasing so Unicode case-folding characters
	// such as U+212A (Kelvin sign) cannot normalize into ASCII letters.
	if !allBytesIn(host, isRawAgentDNSHostChar) {
		return "", errors.New("agent_addr hostname contains invalid characters")
	}
	lower := strings.ToLower(host)
	labels := strings.Split(lower, ".")
	allNumeric := true
	for _, lbl := range labels {
		numeric, err := validateAgentDNSLabel(lbl)
		if err != nil {
			return "", err
		}
		if !numeric {
			allNumeric = false
		}
	}
	if allNumeric {
		return "", errors.New("agent_addr numeric IP-like hostnames are forbidden")
	}
	last := labels[len(labels)-1]
	if isNumericAgentDNSLabel(last) || !hasLowerASCIIAlpha(last) {
		return "", errors.New("agent_addr hostname final label must contain an ASCII letter and not be numeric")
	}
	return lower, nil
}

func validateAgentDNSLabel(lbl string) (bool, error) {
	if len(lbl) == 0 || len(lbl) > 63 {
		return false, errors.New("agent_addr hostname label length must be 1..63")
	}
	if lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
		return false, errors.New("agent_addr hostname label must not start or end with '-'")
	}
	for i := 0; i < len(lbl); i++ {
		if !isAgentDNSLabelChar(lbl[i]) {
			return false, errors.New("agent_addr hostname contains invalid characters")
		}
	}
	return isNumericAgentDNSLabel(lbl), nil
}

func isNumericAgentDNSLabel(lbl string) bool {
	if lbl == "" {
		return false
	}
	if strings.HasPrefix(lbl, "0x") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		})
	}
	if strings.HasPrefix(lbl, "0o") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c >= '0' && c <= '7'
		})
	}
	if strings.HasPrefix(lbl, "0b") && len(lbl) > 2 {
		return allBytesIn(lbl[2:], func(c byte) bool {
			return c == '0' || c == '1'
		})
	}
	return allBytesIn(lbl, func(c byte) bool {
		return c >= '0' && c <= '9'
	})
}

func allBytesIn(s string, pred func(byte) bool) bool {
	for i := 0; i < len(s); i++ {
		if !pred(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func isAgentDNSLabelChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

func isRawAgentDNSHostChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

func hasLowerASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			return true
		}
	}
	return false
}

func isHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ValidateShortID validates an optional even-length hex REALITY short ID up to 16 chars.
func ValidateShortID(sid string) error {
	if sid == "" {
		return nil
	}
	if len(sid) > 16 || len(sid)%2 != 0 {
		return errors.New("reality_short_id must be even-length hex up to 16 characters")
	}
	for i := 0; i < len(sid); i++ {
		if !isHexByte(sid[i]) {
			return errors.New("reality_short_id must be valid hex")
		}
	}
	return nil
}

func isSafeNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
		r == '_' || r == '-' || r == '.' || r == '@'
}

// ValidateSafeName validates a trimmed identifier against length, space, control, and character rules.
func ValidateSafeName(raw string, maxLen int, field string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 1 || len(s) > maxLen {
		return "", fmt.Errorf("%s length must be 1..%d", field, maxLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", fmt.Errorf("%s must not contain spaces or control characters", field)
		}
		if !isSafeNameRune(r) {
			return "", fmt.Errorf("%s contains unsupported characters", field)
		}
	}
	return s, nil
}

// HasControlChars reports whether s contains control characters other than newline or tab.
func HasControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return true
		}
	}
	return false
}

// IsValidAccountStatus reports whether status is a valid VPN account status.
func IsValidAccountStatus(status string) bool {
	return status == topology.UserStatusActive || status == topology.UserStatusDisabled
}

// IsValidSubscriptionStatus reports whether status is a valid subscription status.
func IsValidSubscriptionStatus(status string) bool {
	switch status {
	case topology.UserStatusActive, topology.UserStatusDisabled, topology.UserStatusExpired, topology.UserStatusLimited:
		return true
	default:
		return false
	}
}

// ValidateSubscriptionName validates and defaults a subscription display name.
func ValidateSubscriptionName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "default", nil
	}
	if utf8.RuneCountInString(trimmed) > 64 || HasControlChars(trimmed) || strings.ContainsAny(trimmed, "/\\") {
		return "", errors.New("invalid subscription name")
	}
	return trimmed, nil
}

// IsValidTrafficResetStrategy reports whether s is a valid quota reset strategy.
func IsValidTrafficResetStrategy(s string) bool {
	switch s {
	case "none", "day", "week", "month":
		return true
	default:
		return false
	}
}

// GenerateUUIDv4 generates a random RFC 4122 v4 UUID string.
func GenerateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
