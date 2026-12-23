package topology

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const (
	// RoutingCoreTypeXray identifies L7 routing profiles for Xray nodes.
	RoutingCoreTypeXray = CoreTypeXray
	// RoutingCoreTypeHAProxy identifies L4 routing profiles for HAProxy nodes.
	RoutingCoreTypeHAProxy = CoreTypeHAProxy
	// RoutingCoreTypeSingbox identifies L7 routing profiles for sing-box 1.12+ nodes.
	RoutingCoreTypeSingbox = CoreTypeSingbox

	// RoutingActionGateway forwards matched Xray L7 traffic to an ExternalGateway outbound.
	RoutingActionGateway = "gateway"
	// RoutingActionBlock drops matched Xray L7 traffic via the block outbound.
	RoutingActionBlock = "block"
	// RoutingActionDirect routes matched Xray L7 traffic directly out of an exit node.
	RoutingActionDirect = "direct"

	// HAProxyActionReject drops matched L4 TCP connections.
	HAProxyActionReject = "reject"
	// HAProxyActionRateLimit applies stick-table rate/connection limits to matched sources.
	HAProxyActionRateLimit = "rate_limit"
	// HAProxyActionBackend routes matched TLS SNI traffic to an existing chain backend or node target.
	HAProxyActionBackend = "backend"

	// PoolStrategyFailover prefers the primary pool member and fails over on degradation.
	PoolStrategyFailover = "failover"
	// PoolStrategyURLTest selects the lowest-latency healthy pool member continuously.
	PoolStrategyURLTest = "urltest"

	// MaxRoutingRulesPerProfile bounds rules inside a single routing profile.
	MaxRoutingRulesPerProfile = 100
	// MaxRoutingMatchersPerRule bounds domain/IP/SNI/CIDR entries per rule.
	MaxRoutingMatchersPerRule = 256
)

var (
	routingProfileNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	poolGroupNameRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	geoTagRe             = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:@!-]{0,63}$`)
	singboxRuleSetTagRe  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	sniTokenRe           = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,251}[a-zA-Z0-9])?$`)
)

// RoutingRuleConfig represents a single typed rule inside a RoutingProfileConfig.
// Xray L7 fields and HAProxy L4 fields are strictly mutually exclusive based on CoreType.
type RoutingRuleConfig struct {
	Name   string `json:"name,omitempty"`
	Action string `json:"action"`

	// L7 fields (core_type == "xray" | "singbox")
	Domains   []string `json:"domains,omitempty"`
	IPs       []string `json:"ips,omitempty"`
	RuleSets  []string `json:"rule_sets,omitempty"` // sing-box 1.12+ route.rule_set tags (singbox only)
	Ports     string   `json:"ports,omitempty"`
	Protocols []string `json:"protocols,omitempty"`
	Network   string   `json:"network,omitempty"`
	GatewayID int64    `json:"gateway_id,omitempty"`

	// HAProxy L4 fields (core_type == "haproxy")
	SNI              []string `json:"sni,omitempty"`
	SourceCIDRs      []string `json:"source_cidrs,omitempty"`
	MaxConn          int      `json:"max_conn,omitempty"`
	RateLimitPerSec  int      `json:"rate_limit_per_sec,omitempty"`
	RateLimitWindowS int      `json:"rate_limit_window_sec,omitempty"`
	BackendNodeID    int64    `json:"backend_node_id,omitempty"`
}

// RoutingProfileConfig defines a reusable Xray L7, sing-box L7, or HAProxy L4 routing profile.
type RoutingProfileConfig struct {
	ID          int64
	Name        string
	CoreType    string
	Description string
	Rules       []RoutingRuleConfig
	Enabled     bool
}

// NodeRoutingProfileBinding binds a routing profile to a node with deterministic priority ordering.
type NodeRoutingProfileBinding struct {
	NodeID    int64
	ProfileID int64
	Priority  int
}

// ValidateRoutingProfileName checks profile naming constraints.
func ValidateRoutingProfileName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !routingProfileNameRe.MatchString(name) {
		return "", fmt.Errorf("topology: invalid routing profile name %q", raw)
	}
	return name, nil
}

// NormalizeRoutingCoreType validates core_type ("xray" | "haproxy" | "singbox").
func NormalizeRoutingCoreType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RoutingCoreTypeXray:
		return RoutingCoreTypeXray, nil
	case RoutingCoreTypeHAProxy:
		return RoutingCoreTypeHAProxy, nil
	case RoutingCoreTypeSingbox:
		return RoutingCoreTypeSingbox, nil
	default:
		return "", fmt.Errorf("topology: unsupported routing profile core_type %q (allowed: xray, haproxy, singbox)", raw)
	}
}

// NormalizePoolGroup validates an optional hop pool group identifier.
func NormalizePoolGroup(raw string) (string, error) {
	g := strings.TrimSpace(strings.ToLower(raw))
	if g == "" {
		return "", nil
	}
	if !poolGroupNameRe.MatchString(g) {
		return "", fmt.Errorf("topology: invalid pool_group %q (lowercase alphanumeric, '-', '_', max 32 chars)", raw)
	}
	return g, nil
}

// NormalizePoolStrategy validates an optional hop pool strategy ("", "failover", "urltest").
func NormalizePoolStrategy(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case PoolStrategyFailover:
		return PoolStrategyFailover, nil
	case PoolStrategyURLTest:
		return PoolStrategyURLTest, nil
	default:
		return "", fmt.Errorf("topology: unsupported pool_strategy %q (allowed: failover, urltest)", raw)
	}
}

// NormalizeHopTransitProtocol validates an optional inter-node hop transit protocol ("", "vless", "anytls", "hysteria2").
func NormalizeHopTransitProtocol(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return "", nil
	case ClientProtocolVLESS:
		return ClientProtocolVLESS, nil
	case ClientProtocolAnyTLS:
		return ClientProtocolAnyTLS, nil
	case ClientProtocolHysteria2:
		return ClientProtocolHysteria2, nil
	default:
		return "", fmt.Errorf("topology: unsupported transit_protocol %q (allowed: vless, anytls, hysteria2)", raw)
	}
}

// ValidateRoutingProfile validates a profile's metadata and all rules strictly against core_type.
func ValidateRoutingProfile(p *RoutingProfileConfig) error {
	if p == nil {
		return fmt.Errorf("topology: routing profile is nil")
	}
	name, err := ValidateRoutingProfileName(p.Name)
	if err != nil {
		return err
	}
	p.Name = name
	ct, err := NormalizeRoutingCoreType(p.CoreType)
	if err != nil {
		return err
	}
	p.CoreType = ct
	p.Description = strings.TrimSpace(p.Description)
	if len(p.Description) > 256 || ContainsAnyControl(p.Description) {
		return fmt.Errorf("topology: routing profile description must be <= 256 printable characters")
	}
	if len(p.Rules) > MaxRoutingRulesPerProfile {
		return fmt.Errorf("topology: routing profile may contain at most %d rules (got %d)", MaxRoutingRulesPerProfile, len(p.Rules))
	}
	for i := range p.Rules {
		if err := validateRoutingRule(ct, i, &p.Rules[i]); err != nil {
			return err
		}
	}
	return nil
}

func validateRoutingRule(coreType string, idx int, r *RoutingRuleConfig) error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) > 64 || ContainsAnyControl(r.Name) {
		return fmt.Errorf("topology: rule[%d] invalid name", idx)
	}
	r.Action = strings.ToLower(strings.TrimSpace(r.Action))
	switch coreType {
	case RoutingCoreTypeXray:
		return validateXrayRoutingRule(idx, r)
	case RoutingCoreTypeSingbox:
		return validateSingboxRoutingRule(idx, r)
	default:
		return validateHAProxyRoutingRule(idx, r)
	}
}

func hasL7OnlyRuleFields(r *RoutingRuleConfig) bool {
	return len(r.Domains) > 0 || len(r.IPs) > 0 || len(r.RuleSets) > 0 || strings.TrimSpace(r.Ports) != "" ||
		len(r.Protocols) > 0 || strings.TrimSpace(r.Network) != "" || r.GatewayID != 0
}

func hasHAProxyOnlyRuleFields(r *RoutingRuleConfig) bool {
	return len(r.SNI) > 0 || len(r.SourceCIDRs) > 0 || r.MaxConn != 0 ||
		r.RateLimitPerSec != 0 || r.RateLimitWindowS != 0 || r.BackendNodeID != 0
}

func validateXrayRoutingRule(idx int, r *RoutingRuleConfig) error {
	if hasHAProxyOnlyRuleFields(r) {
		return fmt.Errorf("topology: xray rule[%d] cannot contain HAProxy L4 fields (sni, source_cidrs, max_conn, rate_limit_*, backend_node_id)", idx)
	}
	if len(r.RuleSets) > 0 {
		return fmt.Errorf("topology: xray rule[%d] cannot contain sing-box rule_sets", idx)
	}
	if err := validateL7RuleAction("xray", idx, r); err != nil {
		return err
	}
	if err := validateXrayRuleMatchers(idx, r); err != nil {
		return err
	}
	if len(r.Domains) == 0 && len(r.IPs) == 0 && r.Ports == "" && len(r.Protocols) == 0 && r.Network == "" {
		return fmt.Errorf("topology: xray rule[%d] must specify at least one match condition", idx)
	}
	return nil
}

func validateSingboxRoutingRule(idx int, r *RoutingRuleConfig) error {
	if hasHAProxyOnlyRuleFields(r) {
		return fmt.Errorf("topology: singbox rule[%d] cannot contain HAProxy L4 fields (sni, source_cidrs, max_conn, rate_limit_*, backend_node_id)", idx)
	}
	if err := validateL7RuleAction("singbox", idx, r); err != nil {
		return err
	}
	domains, err := validateSingboxDomains(idx, r.Domains)
	if err != nil {
		return err
	}
	ips, err := validateSingboxIPs(idx, r.IPs)
	if err != nil {
		return err
	}
	ruleSets, err := validateSingboxRuleSets(idx, r.RuleSets)
	if err != nil {
		return err
	}
	ports, err := validateL7Ports("singbox", idx, r.Ports)
	if err != nil {
		return err
	}
	protos, err := validateL7Protocols("singbox", idx, r.Protocols)
	if err != nil {
		return err
	}
	netName, err := validateL7Network("singbox", idx, r.Network)
	if err != nil {
		return err
	}
	r.Domains = domains
	r.IPs = ips
	r.RuleSets = ruleSets
	r.Ports = ports
	r.Protocols = protos
	r.Network = netName
	if len(r.Domains) == 0 && len(r.IPs) == 0 && len(r.RuleSets) == 0 && r.Ports == "" && len(r.Protocols) == 0 && r.Network == "" {
		return fmt.Errorf("topology: singbox rule[%d] must specify at least one match condition", idx)
	}
	return nil
}

func validateL7RuleAction(coreLabel string, idx int, r *RoutingRuleConfig) error {
	switch r.Action {
	case RoutingActionGateway:
		if r.GatewayID <= 0 {
			return fmt.Errorf("topology: %s rule[%d] action %q requires gateway_id > 0", coreLabel, idx, r.Action)
		}
	case RoutingActionBlock, RoutingActionDirect:
		if r.GatewayID != 0 {
			return fmt.Errorf("topology: %s rule[%d] action %q must not set gateway_id", coreLabel, idx, r.Action)
		}
	default:
		return fmt.Errorf("topology: %s rule[%d] unsupported action %q (allowed: gateway, block, direct)", coreLabel, idx, r.Action)
	}
	return nil
}

func validateXrayRuleMatchers(idx int, r *RoutingRuleConfig) error {
	domains, err := validateXrayDomains(idx, r.Domains)
	if err != nil {
		return err
	}
	ips, err := validateXrayIPs(idx, r.IPs)
	if err != nil {
		return err
	}
	ports, err := validateL7Ports("xray", idx, r.Ports)
	if err != nil {
		return err
	}
	protos, err := validateL7Protocols("xray", idx, r.Protocols)
	if err != nil {
		return err
	}
	netName, err := validateL7Network("xray", idx, r.Network)
	if err != nil {
		return err
	}
	r.Domains = domains
	r.IPs = ips
	r.Ports = ports
	r.Protocols = protos
	r.Network = netName
	return nil
}

func validateXrayDomains(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: xray rule[%d] exceeds %d domain entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" || len(val) > 255 || ContainsAnyControl(val) || strings.ContainsAny(val, " \t\r\n") {
			return nil, fmt.Errorf("topology: xray rule[%d] invalid domain entry %q", idx, entry)
		}
		if err := validateSingleXrayDomain(val); err != nil {
			return nil, fmt.Errorf("topology: xray rule[%d] %w", idx, err)
		}
		out = append(out, val)
	}
	return out, nil
}

func validateSingleXrayDomain(val string) error {
	for _, pfx := range []string{"domain:", "full:", "geosite:", "regexp:", "keyword:"} {
		if strings.HasPrefix(val, pfx) {
			body := strings.TrimPrefix(val, pfx)
			if body == "" {
				return fmt.Errorf("empty value after prefix %q", pfx)
			}
			if pfx == "geosite:" && !geoTagRe.MatchString(body) {
				return fmt.Errorf("invalid geosite tag %q", body)
			}
			if pfx == "regexp:" {
				if _, err := regexp.Compile(body); err != nil {
					return fmt.Errorf("invalid regexp %q: %w", body, err)
				}
			}
			if (pfx == "domain:" || pfx == "full:") && !sniTokenRe.MatchString(body) {
				return fmt.Errorf("invalid domain %q", body)
			}
			return nil
		}
	}
	if !sniTokenRe.MatchString(val) {
		return fmt.Errorf("invalid domain %q", val)
	}
	return nil
}

func validateXrayIPs(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: xray rule[%d] exceeds %d ip entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" || ContainsAnyControl(val) || strings.ContainsAny(val, " \t\r\n") {
			return nil, fmt.Errorf("topology: xray rule[%d] invalid ip entry %q", idx, entry)
		}
		if strings.HasPrefix(val, "geoip:") {
			tag := strings.TrimPrefix(val, "geoip:")
			if !geoTagRe.MatchString(tag) {
				return nil, fmt.Errorf("topology: xray rule[%d] invalid geoip tag %q", idx, val)
			}
			out = append(out, "geoip:"+strings.ToLower(tag))
			continue
		}
		pfx, err := netip.ParsePrefix(val)
		if err != nil || !pfx.IsValid() || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() {
			return nil, fmt.Errorf("topology: xray rule[%d] invalid CIDR %q", idx, val)
		}
		out = append(out, pfx.Masked().String())
	}
	return out, nil
}

func validateSingboxDomains(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: singbox rule[%d] exceeds %d domain entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" || len(val) > 255 || ContainsAnyControl(val) || strings.ContainsAny(val, " \t\r\n") {
			return nil, fmt.Errorf("topology: singbox rule[%d] invalid domain entry %q", idx, entry)
		}
		if strings.HasPrefix(val, "geosite:") {
			return nil, fmt.Errorf("topology: singbox rule[%d] legacy matcher %q is not supported on sing-box 1.12+; use rule_sets", idx, val)
		}
		if err := validateSingleXrayDomain(val); err != nil {
			return nil, fmt.Errorf("topology: singbox rule[%d] %w", idx, err)
		}
		out = append(out, val)
	}
	return out, nil
}

func validateSingboxIPs(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: singbox rule[%d] exceeds %d ip entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" || ContainsAnyControl(val) || strings.ContainsAny(val, " \t\r\n") {
			return nil, fmt.Errorf("topology: singbox rule[%d] invalid ip entry %q", idx, entry)
		}
		if strings.HasPrefix(val, "geoip:") {
			tag := strings.ToLower(strings.TrimPrefix(val, "geoip:"))
			if tag == "private" {
				out = append(out, "geoip:private")
				continue
			}
			return nil, fmt.Errorf("topology: singbox rule[%d] legacy matcher %q is not supported on sing-box 1.12+; use CIDR, geoip:private, or rule_sets", idx, val)
		}
		pfx, err := netip.ParsePrefix(val)
		if err != nil || !pfx.IsValid() || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() {
			return nil, fmt.Errorf("topology: singbox rule[%d] invalid CIDR %q", idx, val)
		}
		out = append(out, pfx.Masked().String())
	}
	return out, nil
}

func validateSingboxRuleSets(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: singbox rule[%d] exceeds %d rule_set entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" || ContainsAnyControl(val) || strings.Contains(val, "..") || !singboxRuleSetTagRe.MatchString(val) {
			return nil, fmt.Errorf("topology: singbox rule[%d] invalid rule_set tag %q", idx, entry)
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		out = append(out, val)
	}
	return out, nil
}

func validateL7Ports(coreLabel string, idx int, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if ContainsAnyControl(trimmed) {
		return "", fmt.Errorf("topology: %s rule[%d] invalid ports %q", coreLabel, idx, raw)
	}
	parts := strings.Split(trimmed, ",")
	norm := make([]string, 0, len(parts))
	for _, p := range parts {
		token := strings.TrimSpace(p)
		if token == "" {
			return "", fmt.Errorf("topology: %s rule[%d] empty port token", coreLabel, idx)
		}
		if strings.Contains(token, "-") {
			bounds := strings.SplitN(token, "-", 3)
			if len(bounds) != 2 {
				return "", fmt.Errorf("topology: %s rule[%d] invalid port range %q", coreLabel, idx, token)
			}
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi {
				return "", fmt.Errorf("topology: %s rule[%d] invalid port range %q", coreLabel, idx, token)
			}
			norm = append(norm, fmt.Sprintf("%d-%d", lo, hi))
			continue
		}
		n, err := strconv.Atoi(token)
		if err != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("topology: %s rule[%d] invalid port %q", coreLabel, idx, token)
		}
		norm = append(norm, strconv.Itoa(n))
	}
	return strings.Join(norm, ","), nil
}

func validateL7Protocols(coreLabel string, idx int, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		v := strings.ToLower(strings.TrimSpace(p))
		switch v {
		case "http", "tls", "quic", "bittorrent":
		default:
			return nil, fmt.Errorf("topology: %s rule[%d] unsupported protocol %q", coreLabel, idx, p)
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out, nil
}

func validateL7Network(coreLabel string, idx int, raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "tcp", "udp", "tcp,udp":
		return v, nil
	default:
		return "", fmt.Errorf("topology: %s rule[%d] unsupported network %q (allowed: tcp, udp, tcp,udp)", coreLabel, idx, raw)
	}
}

func validateHAProxyRoutingRule(idx int, r *RoutingRuleConfig) error {
	if hasL7OnlyRuleFields(r) {
		return fmt.Errorf("topology: haproxy rule[%d] cannot contain L7 fields (domains, ips, rule_sets, ports, protocols, network, gateway_id)", idx)
	}
	if err := validateHAProxyRuleBounds(idx, r); err != nil {
		return err
	}
	sni, err := validateHAProxySNIList(idx, r.SNI)
	if err != nil {
		return err
	}
	cidrs, err := validateHAProxyCIDRList(idx, r.SourceCIDRs)
	if err != nil {
		return err
	}
	r.SNI = sni
	r.SourceCIDRs = cidrs
	return validateHAProxyRuleAction(idx, r)
}

func validateHAProxyRuleBounds(idx int, r *RoutingRuleConfig) error {
	if r.MaxConn < 0 || r.MaxConn > 1000000 {
		return fmt.Errorf("topology: haproxy rule[%d] max_conn must be between 0 and 1000000", idx)
	}
	if r.RateLimitPerSec < 0 || r.RateLimitPerSec > 1000000 {
		return fmt.Errorf("topology: haproxy rule[%d] rate_limit_per_sec must be between 0 and 1000000", idx)
	}
	if r.RateLimitWindowS < 0 || r.RateLimitWindowS > 3600 {
		return fmt.Errorf("topology: haproxy rule[%d] rate_limit_window_sec must be between 0 and 3600", idx)
	}
	return nil
}

func validateHAProxyRuleAction(idx int, r *RoutingRuleConfig) error {
	switch r.Action {
	case HAProxyActionReject:
		if r.BackendNodeID != 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q must not set backend_node_id", idx, r.Action)
		}
		if len(r.SNI) == 0 && len(r.SourceCIDRs) == 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q requires sni or source_cidrs", idx, r.Action)
		}
	case HAProxyActionRateLimit:
		if r.BackendNodeID != 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q must not set backend_node_id", idx, r.Action)
		}
		if r.RateLimitPerSec <= 0 && r.MaxConn <= 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q requires rate_limit_per_sec > 0 or max_conn > 0", idx, r.Action)
		}
		if r.RateLimitWindowS == 0 {
			r.RateLimitWindowS = 10
		}
	case HAProxyActionBackend:
		if len(r.SourceCIDRs) > 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q does not support source_cidrs", idx, r.Action)
		}
		if len(r.SNI) == 0 || r.BackendNodeID <= 0 {
			return fmt.Errorf("topology: haproxy rule[%d] action %q requires sni and backend_node_id > 0", idx, r.Action)
		}
	default:
		return fmt.Errorf("topology: haproxy rule[%d] unsupported action %q (allowed: reject, rate_limit, backend)", idx, r.Action)
	}
	return nil
}

func validateHAProxySNIList(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: haproxy rule[%d] exceeds %d sni entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(entry), "."))
		if !sniTokenRe.MatchString(val) || ContainsAnyControl(val) {
			return nil, fmt.Errorf("topology: haproxy rule[%d] invalid SNI %q", idx, entry)
		}
		out = append(out, val)
	}
	return out, nil
}

func validateHAProxyCIDRList(idx int, raw []string) ([]string, error) {
	if len(raw) > MaxRoutingMatchersPerRule {
		return nil, fmt.Errorf("topology: haproxy rule[%d] exceeds %d source_cidrs entries", idx, MaxRoutingMatchersPerRule)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		pfx, err := netip.ParsePrefix(val)
		if err != nil || !pfx.IsValid() || pfx.Addr().Zone() != "" || pfx.Addr().Is4In6() {
			return nil, fmt.Errorf("topology: haproxy rule[%d] invalid source CIDR %q", idx, entry)
		}
		out = append(out, pfx.Masked().String())
	}
	return out, nil
}

// NodeHasDomainRoutingRules reports whether any enabled Xray routing profile bound
// to nodeID contains a rule with domain matchers.
func NodeHasDomainRoutingRules(state ClusterState, nodeID int64) bool {
	profiles := ResolveNodeRoutingProfiles(state, nodeID, RoutingCoreTypeXray)
	for _, p := range profiles {
		for _, r := range p.Rules {
			if len(r.Domains) > 0 {
				return true
			}
		}
	}
	return false
}

// ResolveNodeRoutingProfiles returns enabled routing profiles bound to nodeID
// filtered by coreType, ordered deterministically by (priority ASC, profile_id ASC).
func ResolveNodeRoutingProfiles(state ClusterState, nodeID int64, coreType string) []RoutingProfileConfig {
	bindings := state.NodeRoutingProfiles[nodeID]
	if len(bindings) == 0 || len(state.RoutingProfiles) == 0 {
		return nil
	}
	byID := make(map[int64]RoutingProfileConfig, len(state.RoutingProfiles))
	for _, p := range state.RoutingProfiles {
		if p.Enabled && p.CoreType == coreType {
			byID[p.ID] = p
		}
	}
	sorted := make([]NodeRoutingProfileBinding, len(bindings))
	copy(sorted, bindings)
	// Simple insertion sort keeps zero extra import dependencies and handles small binding lists deterministically.
	for i := 1; i < len(sorted); i++ {
		cur := sorted[i]
		j := i - 1
		for j >= 0 && (sorted[j].Priority > cur.Priority || (sorted[j].Priority == cur.Priority && sorted[j].ProfileID > cur.ProfileID)) {
			sorted[j+1] = sorted[j]
			j--
		}
		sorted[j+1] = cur
	}
	out := make([]RoutingProfileConfig, 0, len(sorted))
	seen := make(map[int64]struct{}, len(sorted))
	for _, b := range sorted {
		if _, dup := seen[b.ProfileID]; dup {
			continue
		}
		if p, ok := byID[b.ProfileID]; ok {
			seen[b.ProfileID] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}
