package core

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

var allowedHAProxyOptions = map[string]struct{}{
	"tcpka":             {},
	"clitcpka":          {},
	"srvtcpka":          {},
	"splice-auto":       {},
	"splice-request":    {},
	"splice-response":   {},
	"dontlognull":       {},
	"tcplog":            {},
	"redispatch":        {},
	"abortonclose":      {},
	"tcpsplice":         {},
	"nolinger":          {},
	"contstats":         {},
	"tcp-smart-accept":  {},
	"tcp-smart-connect": {},
}

var allowedHAProxyTimeouts = map[string]struct{}{
	"connect":    {},
	"client":     {},
	"server":     {},
	"tunnel":     {},
	"check":      {},
	"queue":      {},
	"client-fin": {},
	"server-fin": {},
}

var allowedHAProxyBalances = map[string]struct{}{
	"roundrobin": {},
	"leastconn":  {},
	"source":     {},
	"first":      {},
	"random":     {},
}

var allowedHAProxyGlobalIntDirectives = map[string]struct{}{
	"maxconn":                        {},
	"nbthread":                       {},
	"maxpipes":                       {},
	"tune.bufsize":                   {},
	"tune.maxrewrite":                {},
	"tune.ssl.default-dh-param":      {},
	"tune.h2.max-concurrent-streams": {},
	"ulimit-n":                       {},
}

var allowedHAProxyGlobalFlags = map[string]struct{}{
	"nosplice": {},
	"nokqueue": {},
	"nopoll":   {},
	"noepoll":  {},
}

func validateRawHAProxyConfig(raw []byte) error {
	if len(raw) > MaxRawConfigBytes {
		return fmt.Errorf("%w: %d bytes > limit %d", ErrConfigTooLarge, len(raw), MaxRawConfigBytes)
	}
	text := string(raw)
	if err := validateRawHAProxyTextPrechecks(text); err != nil {
		return err
	}

	section := ""
	hasListenerSection := false
	for idx, rawLine := range strings.Split(text, "\n") {
		lineNum := idx + 1
		tokens, err := tokenizeHAProxyLine(rawLine, lineNum)
		if err != nil {
			return err
		}
		if len(tokens) == 0 {
			continue
		}
		if nextSec, isSec, err := parseHAProxySectionHeader(tokens, lineNum); isSec {
			if err != nil {
				return err
			}
			section = nextSec
			if section == "frontend" || section == "listen" {
				hasListenerSection = true
			}
			continue
		}
		if section == "" {
			return fmt.Errorf("%w: line %d: directive %q outside any allowed section", ErrInvalidRawConfig, lineNum, tokens[0])
		}
		if err := validateRawHAProxyDirective(section, tokens, lineNum); err != nil {
			return err
		}
	}
	if !hasListenerSection {
		return fmt.Errorf("%w: haproxy raw config must define at least one frontend or listen section", ErrInvalidRawConfig)
	}
	return nil
}

func validateRawHAProxyTextPrechecks(text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%w: haproxy config is empty", ErrInvalidRawConfig)
	}
	if strings.IndexByte(text, 0) >= 0 {
		return fmt.Errorf("%w: haproxy config contains NUL byte", ErrInvalidRawConfig)
	}
	if strings.ContainsRune(text, '\r') {
		return fmt.Errorf("%w: haproxy config must use LF line endings without CR", ErrInvalidRawConfig)
	}
	if strings.ContainsAny(text, "`\\") || strings.Contains(text, "$(") || strings.Contains(text, "${") {
		return fmt.Errorf("%w: haproxy config contains forbidden escape or substitution tokens", ErrInvalidRawConfig)
	}
	return nil
}

func tokenizeHAProxyLine(rawLine string, lineNum int) ([]string, error) {
	for i := 0; i < len(rawLine); i++ {
		if (rawLine[i] < 0x20 && rawLine[i] != '\t') || rawLine[i] == 0x7f {
			return nil, fmt.Errorf("%w: line %d: haproxy config contains forbidden control character", ErrInvalidRawConfig, lineNum)
		}
	}
	trimmed := strings.TrimSpace(rawLine)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return nil, nil
	}
	fields := strings.Fields(trimmed)
	out := make([]string, 0, len(fields))
	for _, tok := range fields {
		if strings.HasPrefix(tok, "#") {
			break
		}
		out = append(out, tok)
	}
	return out, nil
}

func parseHAProxySectionHeader(tokens []string, lineNum int) (string, bool, error) {
	kw := strings.ToLower(tokens[0])
	switch kw {
	case "global":
		if len(tokens) != 1 {
			return "", true, fmt.Errorf("%w: line %d: global section takes no arguments", ErrInvalidRawConfig, lineNum)
		}
		return "global", true, nil
	case "defaults":
		if len(tokens) > 2 {
			return "", true, fmt.Errorf("%w: line %d: defaults section takes at most one name", ErrInvalidRawConfig, lineNum)
		}
		if len(tokens) == 2 && !isSafeHAProxyIdent(tokens[1]) {
			return "", true, fmt.Errorf("%w: line %d: invalid defaults section name %q", ErrInvalidRawConfig, lineNum, tokens[1])
		}
		return "defaults", true, nil
	case "frontend", "backend", "listen":
		if len(tokens) != 2 || !isSafeHAProxyIdent(tokens[1]) {
			return "", true, fmt.Errorf("%w: line %d: %s section requires a valid name", ErrInvalidRawConfig, lineNum, kw)
		}
		return kw, true, nil
	default:
		return "", false, nil
	}
}

func validateRawHAProxyDirective(section string, tokens []string, lineNum int) error {
	if section == "global" {
		return validateRawHAProxyGlobalDirective(tokens, lineNum)
	}
	return validateRawHAProxyProxyDirective(section, tokens, lineNum)
}

func validateRawHAProxyGlobalDirective(tokens []string, lineNum int) error {
	kw := strings.ToLower(tokens[0])
	if _, ok := allowedHAProxyGlobalIntDirectives[kw]; ok {
		if len(tokens) != 2 || !isPositiveIntToken(tokens[1]) {
			return fmt.Errorf("%w: line %d: global %s requires a positive integer", ErrInvalidRawConfig, lineNum, kw)
		}
		return nil
	}
	if _, ok := allowedHAProxyGlobalFlags[kw]; ok {
		if len(tokens) != 1 {
			return fmt.Errorf("%w: line %d: global %s takes no arguments", ErrInvalidRawConfig, lineNum, kw)
		}
		return nil
	}
	return fmt.Errorf("%w: line %d: forbidden or unsupported global directive %q", ErrInvalidRawConfig, lineNum, tokens[0])
}

func validateRawHAProxyProxyDirective(section string, tokens []string, lineNum int) error {
	kw := strings.ToLower(tokens[0])
	switch kw {
	case "mode":
		if len(tokens) != 2 || !strings.EqualFold(tokens[1], "tcp") {
			return fmt.Errorf("%w: line %d: only 'mode tcp' is allowed", ErrInvalidRawConfig, lineNum)
		}
		return nil
	case "option":
		return validateHAProxyOptionTokens(tokens[1:], lineNum)
	case "no":
		return validateHAProxyNoOptionTokens(tokens[1:], lineNum)
	case "timeout":
		return validateHAProxyTimeoutTokens(tokens[1:], lineNum)
	case "maxconn", "retries", "fullconn", "backlog":
		return validateHAProxyPositiveIntDirective(kw, tokens, lineNum)
	case "balance":
		return validateHAProxyBalanceDirective(tokens, lineNum)
	default:
		return validateRawHAProxySectionSpecificDirective(section, kw, tokens, lineNum)
	}
}

func validateHAProxyNoOptionTokens(args []string, lineNum int) error {
	if len(args) != 2 || !strings.EqualFold(args[0], "option") {
		return fmt.Errorf("%w: line %d: only 'no option <name>' is allowed", ErrInvalidRawConfig, lineNum)
	}
	return validateHAProxyOptionTokens(args[1:], lineNum)
}

func validateHAProxyPositiveIntDirective(kw string, tokens []string, lineNum int) error {
	if len(tokens) != 2 || !isPositiveIntToken(tokens[1]) {
		return fmt.Errorf("%w: line %d: %s requires a positive integer", ErrInvalidRawConfig, lineNum, kw)
	}
	return nil
}

func validateHAProxyBalanceDirective(tokens []string, lineNum int) error {
	if len(tokens) != 2 {
		return fmt.Errorf("%w: line %d: balance requires one algorithm", ErrInvalidRawConfig, lineNum)
	}
	if _, ok := allowedHAProxyBalances[strings.ToLower(tokens[1])]; !ok {
		return fmt.Errorf("%w: line %d: unsupported balance algorithm %q", ErrInvalidRawConfig, lineNum, tokens[1])
	}
	return nil
}

func validateRawHAProxySectionSpecificDirective(section, kw string, tokens []string, lineNum int) error {
	switch kw {
	case "bind", "default_backend", "use_backend":
		return validateHAProxyFrontendDirective(section, kw, tokens, lineNum)
	case "acl", "tcp-request", "tcp-response":
		return validateHAProxyRoutingRuleDirective(section, kw, tokens, lineNum)
	case "server":
		if section != "backend" && section != "listen" {
			return fmt.Errorf("%w: line %d: server is only allowed in backend/listen sections", ErrInvalidRawConfig, lineNum)
		}
		return validateHAProxyServerTokens(tokens[1:], lineNum)
	default:
		return fmt.Errorf("%w: line %d: forbidden or unsupported haproxy directive %q", ErrInvalidRawConfig, lineNum, tokens[0])
	}
}

func validateHAProxyFrontendDirective(section, kw string, tokens []string, lineNum int) error {
	if section != "frontend" && section != "listen" {
		return fmt.Errorf("%w: line %d: %s is only allowed in frontend/listen sections", ErrInvalidRawConfig, lineNum, kw)
	}
	switch kw {
	case "bind":
		return validateHAProxyBindTokens(tokens[1:], lineNum)
	case "default_backend":
		if len(tokens) != 2 || !isSafeHAProxyIdent(tokens[1]) {
			return fmt.Errorf("%w: line %d: invalid default_backend name", ErrInvalidRawConfig, lineNum)
		}
		return nil
	case "use_backend":
		return validateHAProxyUseBackendTokens(tokens[1:], lineNum)
	default:
		return fmt.Errorf("%w: line %d: forbidden or unsupported haproxy directive %q", ErrInvalidRawConfig, lineNum, tokens[0])
	}
}

func validateHAProxyRoutingRuleDirective(section, kw string, tokens []string, lineNum int) error {
	if section == "defaults" {
		return fmt.Errorf("%w: line %d: %s is not allowed in defaults section", ErrInvalidRawConfig, lineNum, kw)
	}
	switch kw {
	case "acl":
		return validateHAProxyACLTokens(tokens[1:], lineNum)
	case "tcp-request":
		return validateHAProxyTCPRequestTokens(tokens[1:], lineNum)
	case "tcp-response":
		return validateHAProxyTCPResponseTokens(tokens[1:], lineNum)
	default:
		return fmt.Errorf("%w: line %d: forbidden or unsupported haproxy directive %q", ErrInvalidRawConfig, lineNum, tokens[0])
	}
}

func validateHAProxyOptionTokens(args []string, lineNum int) error {
	if len(args) != 1 {
		return fmt.Errorf("%w: line %d: option requires a single allowed option name", ErrInvalidRawConfig, lineNum)
	}
	if _, ok := allowedHAProxyOptions[strings.ToLower(args[0])]; !ok {
		return fmt.Errorf("%w: line %d: forbidden haproxy option %q", ErrInvalidRawConfig, lineNum, args[0])
	}
	return nil
}

func validateHAProxyTimeoutTokens(args []string, lineNum int) error {
	if len(args) != 2 {
		return fmt.Errorf("%w: line %d: timeout requires '<kind> <duration>'", ErrInvalidRawConfig, lineNum)
	}
	if _, ok := allowedHAProxyTimeouts[strings.ToLower(args[0])]; !ok {
		return fmt.Errorf("%w: line %d: unsupported timeout kind %q", ErrInvalidRawConfig, lineNum, args[0])
	}
	if !isHAProxyDurationToken(args[1]) {
		return fmt.Errorf("%w: line %d: invalid timeout duration %q", ErrInvalidRawConfig, lineNum, args[1])
	}
	return nil
}

func validateHAProxyBindTokens(args []string, lineNum int) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: line %d: bind requires an address:port", ErrInvalidRawConfig, lineNum)
	}
	if err := validateHAProxyBindAddress(args[0], lineNum); err != nil {
		return err
	}
	for i := 1; i < len(args); i++ {
		opt := strings.ToLower(args[i])
		switch opt {
		case "v4v6", "v6only", "accept-proxy", "tfo", "transparent", "defer-accept":
		case "maxconn", "backlog":
			if i+1 >= len(args) || !isPositiveIntToken(args[i+1]) {
				return fmt.Errorf("%w: line %d: bind %s requires a positive integer", ErrInvalidRawConfig, lineNum, opt)
			}
			i++
		case "name":
			if i+1 >= len(args) || !isSafeHAProxyIdent(args[i+1]) {
				return fmt.Errorf("%w: line %d: bind name requires a valid identifier", ErrInvalidRawConfig, lineNum)
			}
			i++
		default:
			return fmt.Errorf("%w: line %d: forbidden bind option %q", ErrInvalidRawConfig, lineNum, args[i])
		}
	}
	return nil
}

func validateHAProxyBindAddress(raw string, lineNum int) error {
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "unix@") || strings.HasPrefix(lower, "abns@") || strings.HasPrefix(lower, "fd@") || strings.HasPrefix(raw, "/") {
		return fmt.Errorf("%w: line %d: unix/fd socket bind %q is forbidden", ErrInvalidRawConfig, lineNum, raw)
	}
	// Accept HAProxy IPv6 wildcard shorthand :::port.
	if strings.HasPrefix(raw, ":::") {
		if err := parseValidPort(raw[3:]); err != nil {
			return fmt.Errorf("%w: line %d: invalid bind port in %q", ErrInvalidRawConfig, lineNum, raw)
		}
		return nil
	}
	host, portStr, err := net.SplitHostPort(raw)
	if err != nil {
		return fmt.Errorf("%w: line %d: bind address %q must be host:port", ErrInvalidRawConfig, lineNum, raw)
	}
	if err := parseValidPort(portStr); err != nil {
		return fmt.Errorf("%w: line %d: invalid bind port in %q", ErrInvalidRawConfig, lineNum, raw)
	}
	if host == "" || host == "*" {
		return nil
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return fmt.Errorf("%w: line %d: bind host %q must be a literal IP or wildcard", ErrInvalidRawConfig, lineNum, host)
	}
	return nil
}

func validateHAProxyUseBackendTokens(args []string, lineNum int) error {
	if len(args) < 3 || !isSafeHAProxyIdent(args[0]) {
		return fmt.Errorf("%w: line %d: use_backend requires '<name> if|unless <condition>'", ErrInvalidRawConfig, lineNum)
	}
	cond := strings.ToLower(args[1])
	if cond != "if" && cond != "unless" {
		return fmt.Errorf("%w: line %d: use_backend requires 'if' or 'unless'", ErrInvalidRawConfig, lineNum)
	}
	return validateHAProxyConditionTokens(args[2:], lineNum)
}

func validateHAProxyACLTokens(args []string, lineNum int) error {
	if len(args) < 2 || !isSafeHAProxyIdent(args[0]) {
		return fmt.Errorf("%w: line %d: acl requires '<name> <criterion>'", ErrInvalidRawConfig, lineNum)
	}
	return validateHAProxyConditionTokens(args[1:], lineNum)
}

func validateHAProxyTCPRequestTokens(args []string, lineNum int) error {
	if len(args) < 2 {
		return fmt.Errorf("%w: line %d: incomplete tcp-request directive", ErrInvalidRawConfig, lineNum)
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "inspect-delay":
		if len(args) != 2 || !isHAProxyDurationToken(args[1]) {
			return fmt.Errorf("%w: line %d: tcp-request inspect-delay requires a valid duration", ErrInvalidRawConfig, lineNum)
		}
		return nil
	case "content", "connection":
		action := strings.ToLower(args[1])
		if action != "accept" && action != "reject" {
			return fmt.Errorf("%w: line %d: forbidden tcp-request %s action %q", ErrInvalidRawConfig, lineNum, sub, args[1])
		}
		if len(args) == 2 {
			return nil
		}
		cond := strings.ToLower(args[2])
		if (cond != "if" && cond != "unless") || len(args) < 4 {
			return fmt.Errorf("%w: line %d: invalid tcp-request condition", ErrInvalidRawConfig, lineNum)
		}
		return validateHAProxyConditionTokens(args[3:], lineNum)
	default:
		return fmt.Errorf("%w: line %d: unsupported tcp-request subcommand %q", ErrInvalidRawConfig, lineNum, args[0])
	}
}

func validateHAProxyTCPResponseTokens(args []string, lineNum int) error {
	if len(args) < 2 {
		return fmt.Errorf("%w: line %d: incomplete tcp-response directive", ErrInvalidRawConfig, lineNum)
	}
	sub := strings.ToLower(args[0])
	switch sub {
	case "inspect-delay":
		if len(args) != 2 || !isHAProxyDurationToken(args[1]) {
			return fmt.Errorf("%w: line %d: tcp-response inspect-delay requires a valid duration", ErrInvalidRawConfig, lineNum)
		}
		return nil
	case "content":
		action := strings.ToLower(args[1])
		if action != "accept" && action != "reject" {
			return fmt.Errorf("%w: line %d: forbidden tcp-response content action %q", ErrInvalidRawConfig, lineNum, args[1])
		}
		if len(args) == 2 {
			return nil
		}
		cond := strings.ToLower(args[2])
		if (cond != "if" && cond != "unless") || len(args) < 4 {
			return fmt.Errorf("%w: line %d: invalid tcp-response condition", ErrInvalidRawConfig, lineNum)
		}
		return validateHAProxyConditionTokens(args[3:], lineNum)
	default:
		return fmt.Errorf("%w: line %d: unsupported tcp-response subcommand %q", ErrInvalidRawConfig, lineNum, args[0])
	}
}

func validateHAProxyConditionTokens(tokens []string, lineNum int) error {
	for _, tok := range tokens {
		if isHAProxySafeNbsrvToken(tok) {
			continue
		}
		if isForbiddenHAProxyConditionToken(tok) {
			return fmt.Errorf("%w: line %d: forbidden token %q in condition/ACL", ErrInvalidRawConfig, lineNum, tok)
		}
	}
	return nil
}

func isHAProxySafeNbsrvToken(tok string) bool {
	lower := strings.ToLower(tok)
	if !strings.HasPrefix(lower, "nbsrv(") || !strings.HasSuffix(tok, ")") {
		return false
	}
	inner := tok[len("nbsrv(") : len(tok)-1]
	return isSafeHAProxyIdent(inner)
}

func isForbiddenHAProxyConditionToken(tok string) bool {
	lower := strings.ToLower(tok)
	return strings.HasPrefix(lower, "-f") ||
		strings.HasPrefix(lower, "--file") ||
		strings.Contains(lower, "lua.") ||
		strings.Contains(lower, "env(") ||
		strings.Contains(lower, "file(") ||
		strings.HasPrefix(lower, "http") ||
		strings.Contains(tok, "..") ||
		strings.ContainsAny(tok, "/,()")
}

func validateHAProxyServerTokens(args []string, lineNum int) error {
	if len(args) < 2 || !isSafeHAProxyIdent(args[0]) {
		return fmt.Errorf("%w: line %d: server requires '<name> <ip:port>'", ErrInvalidRawConfig, lineNum)
	}
	if err := validateHAProxyServerTarget(args[1], lineNum); err != nil {
		return err
	}
	for i := 2; i < len(args); {
		step, err := validateHAProxyServerOption(args, i, lineNum)
		if err != nil {
			return err
		}
		i += step
	}
	return nil
}

func validateHAProxyServerOption(args []string, idx, lineNum int) (int, error) {
	opt := strings.ToLower(args[idx])
	switch opt {
	case "check", "backup", "send-proxy", "send-proxy-v2", "send-proxy-v2-ssl", "tfo", "disabled":
		return 1, nil
	case "inter", "fastinter", "downinter", "slowstart":
		if idx+1 >= len(args) || !isHAProxyDurationToken(args[idx+1]) {
			return 0, fmt.Errorf("%w: line %d: server %s requires a valid duration", ErrInvalidRawConfig, lineNum, opt)
		}
		return 2, nil
	case "fall", "rise", "weight", "maxconn", "minconn":
		if idx+1 >= len(args) || !isPositiveIntToken(args[idx+1]) {
			return 0, fmt.Errorf("%w: line %d: server %s requires a positive integer", ErrInvalidRawConfig, lineNum, opt)
		}
		return 2, nil
	case "on-marked-down":
		if idx+1 >= len(args) || !strings.EqualFold(args[idx+1], "shutdown-sessions") {
			return 0, fmt.Errorf("%w: line %d: server on-marked-down only supports shutdown-sessions", ErrInvalidRawConfig, lineNum)
		}
		return 2, nil
	default:
		return 0, fmt.Errorf("%w: line %d: forbidden server option %q", ErrInvalidRawConfig, lineNum, args[idx])
	}
}

func validateHAProxyServerTarget(raw string, lineNum int) error {
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "unix@") || strings.HasPrefix(lower, "abns@") || strings.HasPrefix(lower, "fd@") || strings.HasPrefix(raw, "/") {
		return fmt.Errorf("%w: line %d: unix/fd socket server target %q is forbidden", ErrInvalidRawConfig, lineNum, raw)
	}
	host, portStr, err := net.SplitHostPort(raw)
	if err != nil {
		return fmt.Errorf("%w: line %d: server target %q must be literal ip:port", ErrInvalidRawConfig, lineNum, raw)
	}
	if err := parseValidPort(portStr); err != nil {
		return fmt.Errorf("%w: line %d: invalid server port in %q", ErrInvalidRawConfig, lineNum, raw)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return fmt.Errorf("%w: line %d: server target host %q must be a literal IP address", ErrInvalidRawConfig, lineNum, host)
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return fmt.Errorf("%w: line %d: server target IP %q is in a forbidden range (loopback/link-local/unspecified/multicast)", ErrInvalidRawConfig, lineNum, host)
	}
	return nil
}

func isSafeHAProxyIdent(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' {
			continue
		}
		return false
	}
	return true
}

func isPositiveIntToken(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

func parseValidPort(s string) error {
	if s == "" || s[0] == '0' {
		return fmt.Errorf("invalid port %q", s)
	}
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("invalid port %q", s)
	}
	return nil
}

func isHAProxyDurationToken(s string) bool {
	if s == "" || len(s) > 16 {
		return false
	}
	lower := strings.ToLower(s)
	numPart := lower
	for _, suf := range []string{"ms", "us", "s", "m", "h", "d"} {
		if strings.HasSuffix(lower, suf) {
			numPart = strings.TrimSuffix(lower, suf)
			break
		}
	}
	return isPositiveIntToken(numPart)
}
