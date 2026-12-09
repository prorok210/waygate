package upstream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const normalizedSpecVersion = 1

// allowedShadowsocksCiphers enumerates strictly supported AEAD and Shadowsocks 2022 ciphers.
var allowedShadowsocksCiphers = map[string]struct{}{
	"aes-128-gcm":                   {},
	"aes-256-gcm":                   {},
	"chacha20-ietf-poly1305":        {},
	"2022-blake3-aes-128-gcm":       {},
	"2022-blake3-aes-256-gcm":       {},
	"2022-blake3-chacha20-poly1305": {},
}

// ParseAndValidate parses a raw upstream URI or WireGuard INI config, enforces
// all fail-closed security and destination checks, and returns a ParsedUpstream
// containing canonical storage JSON and a strictly redacted Summary.
func ParseAndValidate(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	if len(raw) > MaxInputBytes {
		return nil, fmt.Errorf("%w: input exceeds maximum allowed size", ErrInvalidConfig)
	}
	if strings.ContainsRune(raw, '\x00') {
		return nil, fmt.Errorf("%w: input contains NUL byte", ErrInvalidConfig)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty upstream config", ErrInvalidConfig)
	}

	if looksLikeWireGuardINI(trimmed) {
		return parseWireGuardINI(trimmed, opts)
	}

	if strings.ContainsAny(trimmed, "\r\n") {
		return nil, fmt.Errorf("%w: multi-line URI is not allowed", ErrInvalidConfig)
	}

	scheme, _, ok := strings.Cut(trimmed, "://")
	if !ok || scheme == "" {
		return nil, fmt.Errorf("%w: unrecognized upstream format", ErrUnsupportedProtocol)
	}

	switch strings.ToLower(scheme) {
	case "vless":
		return parseVLESS(trimmed, opts)
	case "vmess":
		return parseVMess(trimmed, opts)
	case "trojan":
		return parseTrojan(trimmed, opts)
	case "ss":
		return parseShadowsocks(trimmed, opts)
	case "socks5", "socks5h", "socks":
		return parseSOCKS(trimmed, opts)
	case "http", "https":
		return parseHTTP(trimmed, opts)
	default:
		return nil, fmt.Errorf("%w: unsupported scheme", ErrUnsupportedProtocol)
	}
}

// ParseNormalized decodes a canonical NormalizedConfig JSON string (typically
// after decrypting external_gateways.config_enc) and re-validates all invariants
// fail-closed against opts.
func ParseNormalized(normalized string, opts ValidateOptions) (*ParsedUpstream, error) {
	if len(normalized) == 0 || len(normalized) > MaxInputBytes {
		return nil, fmt.Errorf("%w: invalid normalized config size", ErrInvalidConfig)
	}
	if err := checkJSONForNestedProxy([]byte(normalized)); err != nil {
		return nil, err
	}

	var spec normalizedSpec
	dec := json.NewDecoder(bytes.NewReader([]byte(normalized)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("%w: malformed normalized config", ErrInvalidConfig)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return nil, fmt.Errorf("%w: trailing data in normalized config", ErrInvalidConfig)
	}
	if spec.Version != normalizedSpecVersion {
		return nil, fmt.Errorf("%w: unsupported normalized config version", ErrInvalidConfig)
	}

	return finalizeSpec(&spec, "", opts)
}

func looksLikeWireGuardINI(s string) bool {
	var hasInterface, hasPeer bool
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		switch strings.ToLower(l) {
		case "[interface]":
			hasInterface = true
		case "[peer]":
			hasPeer = true
		}
	}
	return hasInterface && hasPeer
}

// parseURIQuery parses raw query strictly, rejecting malformed encodings,
// duplicate keys, and any nested proxy parameters.
func parseURIQuery(rawQuery string) (map[string]string, error) {
	if rawQuery == "" {
		return map[string]string{}, nil
	}
	if hasControlChars(rawQuery) {
		return nil, fmt.Errorf("%w: control characters in query", ErrInvalidConfig)
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed query parameters", ErrInvalidConfig)
	}
	out := make(map[string]string, len(values))
	for k, vals := range values {
		if isNestedProxyKey(k) {
			return nil, fmt.Errorf("%w: forbidden parameter %q", ErrNestedProxyChain, k)
		}
		if len(vals) > 1 {
			return nil, fmt.Errorf("%w: duplicate query parameter %q", ErrInvalidConfig, k)
		}
		if hasControlChars(k) || hasControlChars(vals[0]) {
			return nil, fmt.Errorf("%w: control characters in query parameter", ErrInvalidConfig)
		}
		out[k] = vals[0]
	}
	return out, nil
}

func parseSafeURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		// Never wrap *url.Error directly because it embeds the raw URI with credentials.
		return nil, fmt.Errorf("%w: malformed URI", ErrInvalidConfig)
	}
	return u, nil
}

func validateAllowedQueryKeys(q map[string]string, allowed map[string]struct{}, errMsg string) error {
	for k := range q {
		if _, ok := allowed[k]; ok {
			continue
		}
		if isInsecureTLSKey(k) {
			insecure, _, err := parseFlexibleBoolString(q[k])
			if err != nil {
				return fmt.Errorf("%w: invalid TLS verification flag", ErrInvalidConfig)
			}
			if insecure {
				return fmt.Errorf("%w (%w)", ErrInsecureTLS, ErrInvalidConfig)
			}
			continue
		}
		return fmt.Errorf("%w: %s", ErrInvalidConfig, errMsg)
	}
	return nil
}

func validateVLESSFlow(flow string, stream streamSpec) error {
	if flow == "" {
		return nil
	}
	if flow != "xtls-rprx-vision" && flow != "xtls-rprx-vision-udp443" {
		return fmt.Errorf("%w: unsupported VLESS flow", ErrInvalidConfig)
	}
	if stream.Network != "tcp" || (stream.Security != "tls" && stream.Security != "reality") {
		return fmt.Errorf("%w: VLESS flow requires tcp transport with tls or reality", ErrInvalidConfig)
	}
	return nil
}

func parseVLESS(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected URI path in vless URI", ErrInvalidConfig)
	}
	uuid, err := parseVLESSUUID(u)
	if err != nil {
		return nil, err
	}
	host, port, err := parseURLHostPort(u, opts)
	if err != nil {
		return nil, err
	}
	q, err := parseURIQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}

	allowedKeys := map[string]struct{}{
		"security": {}, "sni": {}, "fp": {}, "pbk": {}, "sid": {}, "spx": {},
		"flow": {}, "type": {}, "path": {}, "host": {}, "mode": {},
		"serviceName": {}, "encryption": {}, "alpn": {}, "headerType": {}, "authority": {},
		"extra": {},
	}
	if err := validateAllowedQueryKeys(q, allowedKeys, "unsupported query parameter"); err != nil {
		return nil, err
	}
	if enc := strings.ToLower(strings.TrimSpace(q["encryption"])); enc != "" && enc != "none" {
		return nil, fmt.Errorf("%w: unsupported VLESS encryption", ErrInvalidConfig)
	}
	if ht := strings.ToLower(strings.TrimSpace(q["headerType"])); ht != "" && ht != "none" {
		return nil, fmt.Errorf("%w: unsupported headerType", ErrInvalidConfig)
	}

	stream, err := parseStreamParams(q, "none", true)
	if err != nil {
		return nil, err
	}

	flow := strings.TrimSpace(q["flow"])
	if err := validateVLESSFlow(flow, stream); err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolVLESS,
		Host:     host,
		Port:     port,
		VLESS: &vlessSpec{
			UUID:   uuid,
			Flow:   flow,
			Stream: stream,
		},
	}
	return finalizeSpec(spec, u.Fragment, opts)
}

func parseVLESSUUID(u *url.URL) (string, error) {
	if u.User == nil {
		return "", fmt.Errorf("%w: missing VLESS UUID", ErrInvalidCredentials)
	}
	if _, hasPass := u.User.Password(); hasPass {
		return "", fmt.Errorf("%w: unexpected password in VLESS userinfo", ErrInvalidCredentials)
	}
	return validateUUID(u.User.Username())
}

func parseURLHostPort(u *url.URL, opts ValidateOptions) (string, int, error) {
	host, err := validateTargetHost(u.Hostname(), opts)
	if err != nil {
		return "", 0, err
	}
	port, err := validatePortString(u.Port())
	if err != nil {
		return "", 0, err
	}
	return host, port, nil
}

func parseStreamParams(q map[string]string, defaultSecurity string, allowReality bool) (streamSpec, error) {
	sec, err := parseStreamSecurity(q["security"], defaultSecurity, allowReality)
	if err != nil {
		return streamSpec{}, err
	}
	netType, err := parseStreamTransport(q["type"])
	if err != nil {
		return streamSpec{}, err
	}

	sni, fp, alpn, err := parseStreamTLSParams(q, sec)
	if err != nil {
		return streamSpec{}, err
	}
	pbk, sid, spx, fp, err := parseStreamRealityParams(q, sec, sni, fp)
	if err != nil {
		return streamSpec{}, err
	}

	pathVal, hostHdr, svcName, authority, mode, err := parseStreamTransportFields(q, netType)
	if err != nil {
		return streamSpec{}, err
	}

	xhttpExtra, err := parseOptionalXHTTPExtra(q["extra"], netType)
	if err != nil {
		return streamSpec{}, err
	}

	return streamSpec{
		Network:     netType,
		Security:    sec,
		SNI:         sni,
		Fingerprint: fp,
		ALPN:        alpn,
		PublicKey:   pbk,
		ShortID:     sid,
		SpiderX:     spx,
		Path:        pathVal,
		Host:        hostHdr,
		Mode:        mode,
		ServiceName: svcName,
		Authority:   authority,
		XHTTPExtra:  xhttpExtra,
	}, nil
}

func parseStreamSecurity(raw, defaultSecurity string, allowReality bool) (string, error) {
	sec := strings.ToLower(strings.TrimSpace(raw))
	if sec == "" {
		sec = defaultSecurity
	}
	switch sec {
	case "none", "tls":
		return sec, nil
	case "reality":
		if !allowReality {
			return "", fmt.Errorf("%w: reality security is not supported for this protocol", ErrInvalidConfig)
		}
		return sec, nil
	default:
		return "", fmt.Errorf("%w: unsupported security mode", ErrInvalidConfig)
	}
}

func parseStreamTransport(raw string) (string, error) {
	netType := strings.ToLower(strings.TrimSpace(raw))
	if netType == "" {
		netType = "tcp"
	}
	switch netType {
	case "tcp", "xhttp", "ws", "grpc":
		return netType, nil
	default:
		return "", fmt.Errorf("%w: unsupported transport type", ErrInvalidConfig)
	}
}

func parseStreamTLSParams(q map[string]string, sec string) (string, string, []string, error) {
	sni, err := validateSNI(strings.TrimSpace(q["sni"]))
	if err != nil {
		return "", "", nil, err
	}
	fp, err := validateFingerprint(strings.TrimSpace(q["fp"]))
	if err != nil {
		return "", "", nil, err
	}
	alpn, err := validateALPN(q["alpn"])
	if err != nil {
		return "", "", nil, err
	}
	if sec == "none" && (sni != "" || fp != "" || len(alpn) > 0) {
		return "", "", nil, fmt.Errorf("%w: TLS parameters require security=tls or reality", ErrInvalidConfig)
	}
	return sni, fp, alpn, nil
}

func parseStreamRealityParams(q map[string]string, sec, sni, fp string) (string, string, string, string, error) {
	if sec != "reality" {
		if q["pbk"] != "" || q["sid"] != "" || q["spx"] != "" {
			return "", "", "", "", fmt.Errorf("%w: reality parameters require security=reality", ErrInvalidConfig)
		}
		return "", "", "", fp, nil
	}
	if sni == "" {
		return "", "", "", "", fmt.Errorf("%w: reality requires sni", ErrInvalidConfig)
	}
	pbk, err := validateRealityPublicKey(strings.TrimSpace(q["pbk"]))
	if err != nil {
		return "", "", "", "", err
	}
	sid, err := validateShortID(strings.TrimSpace(q["sid"]))
	if err != nil {
		return "", "", "", "", err
	}
	spx, err := validatePath(strings.TrimSpace(q["spx"]))
	if err != nil {
		return "", "", "", "", err
	}
	if fp == "" {
		fp = "chrome"
	}
	return pbk, sid, spx, fp, nil
}

func parseStreamTransportFields(q map[string]string, netType string) (string, string, string, string, string, error) {
	pathVal, err := validatePath(strings.TrimSpace(q["path"]))
	if err != nil {
		return "", "", "", "", "", err
	}
	hostHdr, err := validateTransportHost(strings.TrimSpace(q["host"]))
	if err != nil {
		return "", "", "", "", "", err
	}
	svcName, err := validateServiceName(strings.TrimSpace(q["serviceName"]))
	if err != nil {
		return "", "", "", "", "", err
	}
	authority, err := validateTransportHost(strings.TrimSpace(q["authority"]))
	if err != nil {
		return "", "", "", "", "", err
	}
	mode := strings.ToLower(strings.TrimSpace(q["mode"]))
	if err := validateStreamMode(netType, mode); err != nil {
		return "", "", "", "", "", err
	}
	if netType == "grpc" && svcName == "" && pathVal != "" {
		// Allow leading slash stripped when serviceName was encoded in path.
		svcName = strings.TrimPrefix(pathVal, "/")
		pathVal = ""
	}
	return pathVal, hostHdr, svcName, authority, mode, nil
}

func validateStreamMode(netType, mode string) error {
	if mode == "" {
		return nil
	}
	switch netType {
	case "xhttp":
		switch mode {
		case "auto", "packet-up", "stream-up", "stream-one":
			return nil
		default:
			return fmt.Errorf("%w: unsupported xhttp mode", ErrInvalidConfig)
		}
	case "grpc":
		switch mode {
		case "gun", "multi":
			return nil
		default:
			return fmt.Errorf("%w: unsupported grpc mode", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: mode parameter is only valid for xhttp or grpc", ErrInvalidConfig)
	}
}

func parseOptionalXHTTPExtra(raw, netType string) (*xhttpExtraSpec, error) {
	rawExtra := strings.TrimSpace(raw)
	if rawExtra == "" {
		return nil, nil
	}
	if netType != "xhttp" {
		return nil, fmt.Errorf("%w: extra parameter is only valid for xhttp", ErrInvalidConfig)
	}
	return parseXHTTPExtra(rawExtra)
}

const (
	maxXHTTPPaddingBytes        int64 = 65536
	maxXHTTPScMaxEachPostBytes  int64 = 100_000_000
	maxXHTTPScMinPostsInterval  int64 = 60_000
	maxXHTTPScMaxBufferedPosts  int64 = 1024
	maxXHTTPXMuxMaxConcurrency  int64 = 1024
	maxXHTTPXMuxMaxConnections  int64 = 1024
	maxXHTTPXMuxCMaxReuseTimes  int64 = 1_000_000
	maxXHTTPXMuxHMaxRequestTime int64 = 1_000_000
	maxXHTTPXMuxHMaxReusableSec int64 = 86_400
	maxXHTTPXMuxHKeepAliveSec   int64 = 86_400
)

func parseXHTTPExtra(raw string) (*xhttpExtraSpec, error) {
	if len(raw) > MaxXHTTPExtraBytes {
		return nil, fmt.Errorf("%w: xhttp extra exceeds maximum allowed size", ErrInvalidConfig)
	}
	if hasControlChars(raw) {
		return nil, fmt.Errorf("%w: control characters in xhttp extra", ErrInvalidConfig)
	}
	rawBytes := []byte(raw)
	if err := checkJSONForNestedProxy(rawBytes); err != nil {
		return nil, err
	}

	fields, err := parseStrictJSONObject(rawBytes)
	if err != nil {
		return nil, err
	}

	var spec xhttpExtraSpec
	for k, v := range fields {
		if err := applyXHTTPExtraField(&spec, k, v); err != nil {
			return nil, err
		}
	}
	return validateXHTTPExtraSpec(&spec)
}

func applyXHTTPExtraField(spec *xhttpExtraSpec, key string, val json.RawMessage) error {
	rangeFields := map[string]struct {
		dst *string
		max int64
	}{
		"xPaddingBytes":        {&spec.XPaddingBytes, maxXHTTPPaddingBytes},
		"scMaxEachPostBytes":   {&spec.ScMaxEachPostBytes, maxXHTTPScMaxEachPostBytes},
		"scMinPostsIntervalMs": {&spec.ScMinPostsIntervalMs, maxXHTTPScMinPostsInterval},
	}
	if rf, ok := rangeFields[key]; ok {
		r, err := parseXHTTPRangeJSON(val, rf.max)
		if err != nil {
			return fmt.Errorf("%w: invalid %s", ErrInvalidConfig, key)
		}
		*rf.dst = r
		return nil
	}
	switch key {
	case "scMaxBufferedPosts":
		n, err := parseXHTTPIntJSON(val, maxXHTTPScMaxBufferedPosts)
		if err != nil {
			return fmt.Errorf("%w: invalid scMaxBufferedPosts", ErrInvalidConfig)
		}
		spec.ScMaxBufferedPosts = n
	case "noGRPCHeader":
		b, err := parseXHTTPBoolJSON(val)
		if err != nil {
			return fmt.Errorf("%w: invalid noGRPCHeader", ErrInvalidConfig)
		}
		spec.NoGRPCHeader = b
	case "noSSEHeader":
		b, err := parseXHTTPBoolJSON(val)
		if err != nil {
			return fmt.Errorf("%w: invalid noSSEHeader", ErrInvalidConfig)
		}
		spec.NoSSEHeader = b
	case "xmux":
		xmux, err := parseXHTTPXMuxJSON(val)
		if err != nil {
			return err
		}
		spec.XMux = xmux
	default:
		return fmt.Errorf("%w: unsupported xhttp extra parameter", ErrInvalidConfig)
	}
	return nil
}

func parseXHTTPXMuxJSON(raw json.RawMessage) (*xhttpXMuxSpec, error) {
	fields, err := parseStrictJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: xmux must be a JSON object", ErrInvalidConfig)
	}
	var xmux xhttpXMuxSpec
	rangeFields := map[string]struct {
		dst *string
		max int64
	}{
		"maxConcurrency":   {&xmux.MaxConcurrency, maxXHTTPXMuxMaxConcurrency},
		"maxConnections":   {&xmux.MaxConnections, maxXHTTPXMuxMaxConnections},
		"cMaxReuseTimes":   {&xmux.CMaxReuseTimes, maxXHTTPXMuxCMaxReuseTimes},
		"hMaxRequestTimes": {&xmux.HMaxRequestTimes, maxXHTTPXMuxHMaxRequestTime},
		"hMaxReusableSecs": {&xmux.HMaxReusableSecs, maxXHTTPXMuxHMaxReusableSec},
	}
	for k, v := range fields {
		if rf, ok := rangeFields[k]; ok {
			r, err := parseXHTTPRangeJSON(v, rf.max)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.%s", ErrInvalidConfig, k)
			}
			*rf.dst = r
			continue
		}
		if k == "hKeepAlivePeriod" {
			n, err := parseXHTTPIntJSON(v, maxXHTTPXMuxHKeepAliveSec)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hKeepAlivePeriod", ErrInvalidConfig)
			}
			xmux.HKeepAlivePeriod = n
			continue
		}
		return nil, fmt.Errorf("%w: unsupported xhttp xmux parameter", ErrInvalidConfig)
	}
	if isEmptyXHTTPXMux(&xmux) {
		return nil, nil
	}
	return &xmux, nil
}

// parseStrictJSONObject decodes a single JSON object while rejecting non-objects,
// duplicate keys, and trailing tokens.
func parseStrictJSONObject(raw []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: malformed xhttp extra JSON", ErrInvalidConfig)
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("%w: xhttp extra must be a JSON object", ErrInvalidConfig)
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: malformed xhttp extra JSON key", ErrInvalidConfig)
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("%w: malformed xhttp extra JSON key", ErrInvalidConfig)
		}
		if _, dup := fields[key]; dup {
			return nil, fmt.Errorf("%w: duplicate key in xhttp extra JSON", ErrInvalidConfig)
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, fmt.Errorf("%w: malformed xhttp extra JSON value", ErrInvalidConfig)
		}
		fields[key] = bytes.TrimSpace(val)
	}
	endTok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: malformed xhttp extra JSON", ErrInvalidConfig)
	}
	if endDelim, ok := endTok.(json.Delim); !ok || endDelim != '}' {
		return nil, fmt.Errorf("%w: malformed xhttp extra JSON", ErrInvalidConfig)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return nil, fmt.Errorf("%w: trailing data in xhttp extra JSON", ErrInvalidConfig)
	}
	return fields, nil
}

func parseXHTTPRangeJSON(raw json.RawMessage, maxBound int64) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", fmt.Errorf("empty range")
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", fmt.Errorf("invalid range string")
		}
		return validateXHTTPRangeString(s, maxBound)
	}
	n, err := parseXHTTPIntJSON(raw, maxBound)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

func validateXHTTPRangeString(s string, maxBound int64) (string, error) {
	if s == "" || len(s) > 32 || hasControlChars(s) || strings.TrimSpace(s) != s {
		return "", fmt.Errorf("invalid range string")
	}
	if aStr, bStr, hasDash := strings.Cut(s, "-"); hasDash {
		if strings.Contains(bStr, "-") {
			return "", fmt.Errorf("malformed range")
		}
		a, err := parseCanonicalNonNegInt(aStr, maxBound)
		if err != nil {
			return "", err
		}
		b, err := parseCanonicalNonNegInt(bStr, maxBound)
		if err != nil {
			return "", err
		}
		if a > b {
			return "", fmt.Errorf("inverted range")
		}
		return fmt.Sprintf("%d-%d", a, b), nil
	}
	n, err := parseCanonicalNonNegInt(s, maxBound)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

func parseXHTTPIntJSON(raw json.RawMessage, maxBound int64) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0, fmt.Errorf("empty integer")
	}
	return parseCanonicalNonNegInt(string(raw), maxBound)
}

func parseCanonicalNonNegInt(s string, maxBound int64) (int64, error) {
	if s == "" || len(s) > 12 || !isAllDigits(s) {
		return 0, fmt.Errorf("invalid integer")
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("leading zero in integer")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || n > maxBound {
		return 0, fmt.Errorf("integer out of bounds")
	}
	return n, nil
}

func parseXHTTPBoolJSON(raw json.RawMessage) (bool, error) {
	raw = bytes.TrimSpace(raw)
	switch {
	case bytes.Equal(raw, []byte("true")):
		return true, nil
	case bytes.Equal(raw, []byte("false")):
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean")
	}
}

func validateOptionalRangeField(field *string, maxBound int64, name string) error {
	if *field == "" {
		return nil
	}
	v, err := validateXHTTPRangeString(*field, maxBound)
	if err != nil {
		return fmt.Errorf("%w: invalid %s", ErrInvalidConfig, name)
	}
	*field = v
	return nil
}

func validateXHTTPExtraSpec(ex *xhttpExtraSpec) (*xhttpExtraSpec, error) {
	if ex == nil {
		return nil, nil
	}
	out := *ex
	checks := []struct {
		field *string
		max   int64
		name  string
	}{
		{&out.XPaddingBytes, maxXHTTPPaddingBytes, "xPaddingBytes"},
		{&out.ScMaxEachPostBytes, maxXHTTPScMaxEachPostBytes, "scMaxEachPostBytes"},
		{&out.ScMinPostsIntervalMs, maxXHTTPScMinPostsInterval, "scMinPostsIntervalMs"},
	}
	for _, c := range checks {
		if err := validateOptionalRangeField(c.field, c.max, c.name); err != nil {
			return nil, err
		}
	}
	if out.ScMaxBufferedPosts < 0 || out.ScMaxBufferedPosts > maxXHTTPScMaxBufferedPosts {
		return nil, fmt.Errorf("%w: invalid scMaxBufferedPosts", ErrInvalidConfig)
	}
	if out.XMux != nil {
		xmux, err := validateXHTTPXMuxSpec(out.XMux)
		if err != nil {
			return nil, err
		}
		out.XMux = xmux
	}
	if isEmptyXHTTPExtra(&out) {
		return nil, nil
	}
	return &out, nil
}

func validateXHTTPXMuxSpec(in *xhttpXMuxSpec) (*xhttpXMuxSpec, error) {
	xm := *in
	checks := []struct {
		field *string
		max   int64
		name  string
	}{
		{&xm.MaxConcurrency, maxXHTTPXMuxMaxConcurrency, "xmux.maxConcurrency"},
		{&xm.MaxConnections, maxXHTTPXMuxMaxConnections, "xmux.maxConnections"},
		{&xm.CMaxReuseTimes, maxXHTTPXMuxCMaxReuseTimes, "xmux.cMaxReuseTimes"},
		{&xm.HMaxRequestTimes, maxXHTTPXMuxHMaxRequestTime, "xmux.hMaxRequestTimes"},
		{&xm.HMaxReusableSecs, maxXHTTPXMuxHMaxReusableSec, "xmux.hMaxReusableSecs"},
	}
	for _, c := range checks {
		if err := validateOptionalRangeField(c.field, c.max, c.name); err != nil {
			return nil, err
		}
	}
	if xm.HKeepAlivePeriod < 0 || xm.HKeepAlivePeriod > maxXHTTPXMuxHKeepAliveSec {
		return nil, fmt.Errorf("%w: invalid xmux.hKeepAlivePeriod", ErrInvalidConfig)
	}
	if isEmptyXHTTPXMux(&xm) {
		return nil, nil
	}
	return &xm, nil
}

func isEmptyXHTTPXMux(x *xhttpXMuxSpec) bool {
	return x == nil || (x.MaxConcurrency == "" &&
		x.MaxConnections == "" &&
		x.CMaxReuseTimes == "" &&
		x.HMaxRequestTimes == "" &&
		x.HMaxReusableSecs == "" &&
		x.HKeepAlivePeriod == 0)
}

func isEmptyXHTTPExtra(e *xhttpExtraSpec) bool {
	return e == nil || (e.XPaddingBytes == "" &&
		e.ScMaxEachPostBytes == "" &&
		e.ScMinPostsIntervalMs == "" &&
		e.ScMaxBufferedPosts == 0 &&
		!e.NoGRPCHeader &&
		!e.NoSSEHeader &&
		isEmptyXHTTPXMux(e.XMux))
}

// flexInt decodes a JSON number or numeric string (common in v2rayN VMess JSON).
type flexInt struct {
	Set   bool
	Value int
}

func (f *flexInt) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("invalid integer string")
		}
		f.Set = true
		f.Value = v
		return nil
	}
	var v int
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("invalid integer")
	}
	f.Set = true
	f.Value = v
	return nil
}

// flexString decodes a JSON string or integer as string (for v2rayN "v": 2 or "2").
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		return fmt.Errorf("invalid string/int value")
	}
	*f = flexString(strconv.Itoa(n))
	return nil
}

// flexBool decodes a JSON boolean, integer (0/1), or boolean string.
type flexBool struct {
	Set   bool
	Value bool
}

func (f *flexBool) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		v, set, err := parseFlexibleBoolString(s)
		if err != nil {
			return err
		}
		f.Set = set
		f.Value = v
		return nil
	}
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		f.Set = true
		f.Value = b
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err == nil && (n == 0 || n == 1) {
		f.Set = true
		f.Value = n == 1
		return nil
	}
	return fmt.Errorf("invalid boolean value")
}

type vmessPayload struct {
	V                 flexString `json:"v"`
	PS                string     `json:"ps"`
	Add               string     `json:"add"`
	Port              flexInt    `json:"port"`
	ID                string     `json:"id"`
	Aid               flexInt    `json:"aid"`
	Scy               string     `json:"scy"`
	Net               string     `json:"net"`
	Type              string     `json:"type"`
	Host              string     `json:"host"`
	Path              string     `json:"path"`
	TLS               string     `json:"tls"`
	SNI               string     `json:"sni"`
	FP                string     `json:"fp"`
	ALPN              string     `json:"alpn"`
	ServiceName       string     `json:"serviceName"`
	Mode              string     `json:"mode"`
	SkipCertVerify    flexBool   `json:"skip-cert-verify"`
	SkipCertVerifySnk flexBool   `json:"skip_cert_verify"`
	AllowInsecure     flexBool   `json:"allowInsecure"`
	AllowInsecureSnk  flexBool   `json:"allow_insecure"`
	Insecure          flexBool   `json:"insecure"`
}

func (p vmessPayload) hasInsecureTLSFlag() bool {
	return p.SkipCertVerify.Value || p.SkipCertVerifySnk.Value || p.AllowInsecure.Value || p.AllowInsecureSnk.Value || p.Insecure.Value
}

func parseVMess(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	p, err := decodeVMessPayload(raw)
	if err != nil {
		return nil, err
	}
	host, uuid, aid, scy, err := validateVMessCoreFields(p, opts)
	if err != nil {
		return nil, err
	}
	q, err := buildVMessStreamQuery(p)
	if err != nil {
		return nil, err
	}

	stream, err := parseStreamParams(q, "none", false)
	if err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolVMess,
		Host:     host,
		Port:     p.Port.Value,
		VMess: &vmessSpec{
			UUID:     uuid,
			AlterID:  aid,
			Security: scy,
			Stream:   stream,
		},
	}
	return finalizeSpec(spec, p.PS, opts)
}

func decodeVMessPayload(raw string) (vmessPayload, error) {
	encoded := raw[len("vmess://"):]
	if encoded == "" || strings.ContainsAny(encoded, "#?@ ") {
		return vmessPayload{}, fmt.Errorf("%w: malformed vmess URI", ErrInvalidConfig)
	}
	payloadBytes, err := decodeFlexibleBase64(encoded)
	if err != nil {
		return vmessPayload{}, fmt.Errorf("%w: invalid vmess base64 payload", ErrInvalidConfig)
	}
	if len(payloadBytes) == 0 || len(payloadBytes) > MaxVMessPayloadBytes {
		return vmessPayload{}, fmt.Errorf("%w: vmess payload size out of bounds", ErrInvalidConfig)
	}
	if bytes.IndexByte(payloadBytes, 0) >= 0 {
		return vmessPayload{}, fmt.Errorf("%w: vmess payload contains NUL byte", ErrInvalidConfig)
	}
	if err := checkJSONForNestedProxy(payloadBytes); err != nil {
		return vmessPayload{}, err
	}

	var p vmessPayload
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return vmessPayload{}, fmt.Errorf("%w: malformed vmess JSON payload", ErrInvalidConfig)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return vmessPayload{}, fmt.Errorf("%w: trailing data in vmess JSON payload", ErrInvalidConfig)
	}
	if v := strings.TrimSpace(string(p.V)); v != "" && v != "2" {
		return vmessPayload{}, fmt.Errorf("%w: unsupported vmess version", ErrInvalidConfig)
	}
	if p.hasInsecureTLSFlag() {
		return vmessPayload{}, fmt.Errorf("%w (%w)", ErrInsecureTLS, ErrInvalidConfig)
	}
	return p, nil
}

func validateVMessCoreFields(p vmessPayload, opts ValidateOptions) (string, string, int, string, error) {
	host, err := validateTargetHost(p.Add, opts)
	if err != nil {
		return "", "", 0, "", err
	}
	if !p.Port.Set {
		return "", "", 0, "", fmt.Errorf("%w: missing vmess port", ErrInvalidPort)
	}
	if err := validatePortInt(p.Port.Value); err != nil {
		return "", "", 0, "", err
	}
	uuid, err := validateUUID(strings.TrimSpace(p.ID))
	if err != nil {
		return "", "", 0, "", err
	}
	aid := 0
	if p.Aid.Set {
		if p.Aid.Value < 0 || p.Aid.Value > 65535 {
			return "", "", 0, "", fmt.Errorf("%w: invalid vmess alterId", ErrInvalidConfig)
		}
		aid = p.Aid.Value
	}
	scy := strings.ToLower(strings.TrimSpace(p.Scy))
	if scy == "" {
		scy = "auto"
	}
	switch scy {
	case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
		return host, uuid, aid, scy, nil
	default:
		return "", "", 0, "", fmt.Errorf("%w: unsupported vmess cipher", ErrInvalidConfig)
	}
}

func buildVMessStreamQuery(p vmessPayload) (map[string]string, error) {
	netType, headerType, err := parseVMessTransportAndHeader(p.Net, p.Type)
	if err != nil {
		return nil, err
	}

	tlsMode := strings.ToLower(strings.TrimSpace(p.TLS))
	if tlsMode == "" {
		tlsMode = "none"
	}
	if tlsMode != "none" && tlsMode != "tls" {
		return nil, fmt.Errorf("%w: unsupported vmess tls mode", ErrInvalidConfig)
	}

	q := map[string]string{
		"security":    tlsMode,
		"type":        netType,
		"sni":         p.SNI,
		"fp":          p.FP,
		"alpn":        p.ALPN,
		"host":        p.Host,
		"mode":        p.Mode,
		"serviceName": p.ServiceName,
	}
	if netType == "grpc" {
		if q["serviceName"] == "" && strings.TrimSpace(p.Path) != "" {
			q["serviceName"] = strings.TrimPrefix(strings.TrimSpace(p.Path), "/")
		}
		if q["mode"] == "" && (headerType == "gun" || headerType == "multi") {
			q["mode"] = headerType
		}
	} else {
		q["path"] = p.Path
	}
	return q, nil
}

func parseVMessTransportAndHeader(rawNet, rawType string) (string, string, error) {
	netType := strings.ToLower(strings.TrimSpace(rawNet))
	if netType == "" {
		netType = "tcp"
	}
	switch netType {
	case "tcp", "ws", "grpc", "xhttp":
	default:
		return "", "", fmt.Errorf("%w: unsupported vmess transport", ErrInvalidConfig)
	}

	headerType := strings.ToLower(strings.TrimSpace(rawType))
	if headerType != "" && headerType != "none" {
		if netType != "grpc" || (headerType != "gun" && headerType != "multi") {
			return "", "", fmt.Errorf("%w: unsupported vmess header type", ErrInvalidConfig)
		}
	}
	return netType, headerType, nil
}

func parseTrojan(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected URI path in trojan URI", ErrInvalidConfig)
	}
	password, err := parseTrojanPassword(u)
	if err != nil {
		return nil, err
	}
	host, port, err := parseURLHostPort(u, opts)
	if err != nil {
		return nil, err
	}
	q, err := parseURIQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}

	allowedKeys := map[string]struct{}{
		"security": {}, "sni": {}, "fp": {}, "type": {}, "path": {},
		"host": {}, "serviceName": {}, "alpn": {}, "mode": {}, "headerType": {}, "authority": {},
		"pbk": {}, "sid": {}, "spx": {},
	}
	if err := validateAllowedQueryKeys(q, allowedKeys, "unsupported query parameter"); err != nil {
		return nil, err
	}
	if ht := strings.ToLower(strings.TrimSpace(q["headerType"])); ht != "" && ht != "none" {
		return nil, fmt.Errorf("%w: unsupported headerType", ErrInvalidConfig)
	}

	stream, err := parseStreamParams(q, "tls", true)
	if err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolTrojan,
		Host:     host,
		Port:     port,
		Trojan: &trojanSpec{
			Password: password,
			Stream:   stream,
		},
	}
	return finalizeSpec(spec, u.Fragment, opts)
}

func parseTrojanPassword(u *url.URL) (string, error) {
	if u.User == nil {
		return "", fmt.Errorf("%w: missing trojan password", ErrInvalidCredentials)
	}
	if _, hasPass := u.User.Password(); hasPass {
		return "", fmt.Errorf("%w: malformed trojan userinfo", ErrInvalidCredentials)
	}
	password := u.User.Username()
	if password == "" || hasControlChars(password) {
		return "", fmt.Errorf("%w: invalid trojan password", ErrInvalidCredentials)
	}
	return password, nil
}

func parseShadowsocks(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	rest := raw[len("ss://"):]
	if rest == "" {
		return nil, fmt.Errorf("%w: empty shadowsocks URI", ErrInvalidConfig)
	}

	body, fragment, err := stripShadowsocksFragmentAndQuery(rest)
	if err != nil {
		return nil, err
	}

	method, password, hostPort, err := parseShadowsocksBody(body)
	if err != nil {
		return nil, err
	}

	method = strings.ToLower(strings.TrimSpace(method))
	if _, ok := allowedShadowsocksCiphers[method]; !ok {
		return nil, fmt.Errorf("%w: unsupported shadowsocks AEAD cipher", ErrInvalidConfig)
	}
	if password == "" || hasControlChars(password) {
		return nil, fmt.Errorf("%w: invalid shadowsocks password", ErrInvalidCredentials)
	}

	rawHost, rawPort, err := net.SplitHostPort(hostPort)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid shadowsocks host:port", ErrInvalidConfig)
	}
	host, err := validateTargetHost(rawHost, opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(rawPort)
	if err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolShadowsocks,
		Host:     host,
		Port:     port,
		SS: &ssSpec{
			Method:   method,
			Password: password,
		},
	}
	return finalizeSpec(spec, fragment, opts)
}

func stripShadowsocksFragmentAndQuery(rest string) (string, string, error) {
	var fragment string
	if idx := strings.IndexByte(rest, '#'); idx >= 0 {
		rawFrag := rest[idx+1:]
		rest = rest[:idx]
		if unesc, err := url.PathUnescape(rawFrag); err == nil {
			fragment = unesc
		} else {
			fragment = rawFrag
		}
	}

	var rawQuery string
	if idx := strings.IndexByte(rest, '?'); idx >= 0 {
		rawQuery = rest[idx+1:]
		rest = rest[:idx]
	}
	if rawQuery != "" {
		q, err := parseURIQuery(rawQuery)
		if err != nil {
			return "", "", err
		}
		if len(q) > 0 {
			return "", "", fmt.Errorf("%w: unsupported shadowsocks query parameters", ErrInvalidConfig)
		}
	}

	// Strip optional trailing slash before query/fragment (e.g. ss://...@host:port/?...)
	rest = strings.TrimSuffix(rest, "/")
	if rest == "" {
		return "", "", fmt.Errorf("%w: empty shadowsocks body", ErrInvalidConfig)
	}
	return rest, fragment, nil
}

func parseShadowsocksBody(body string) (string, string, string, error) {
	if atIdx := strings.LastIndexByte(body, '@'); atIdx >= 0 {
		method, password, err := parseShadowsocksSIP002Userinfo(body[:atIdx], body[atIdx+1:])
		if err != nil {
			return "", "", "", err
		}
		return method, password, body[atIdx+1:], nil
	}
	return parseShadowsocksLegacyBody(body)
}

func parseShadowsocksSIP002Userinfo(userPart, hostPort string) (string, string, error) {
	// SIP002: ss://<base64(method:password)>@host:port or SIP022 ss://<method>:<password>@host:port
	if userPart == "" || hostPort == "" {
		return "", "", fmt.Errorf("%w: incomplete shadowsocks URI", ErrInvalidCredentials)
	}
	unescUser, err := url.PathUnescape(userPart)
	if err != nil {
		return "", "", fmt.Errorf("%w: malformed shadowsocks userinfo", ErrInvalidCredentials)
	}
	if m, p, hasColon := strings.Cut(unescUser, ":"); hasColon {
		if _, ok := allowedShadowsocksCiphers[strings.ToLower(m)]; ok {
			return m, p, nil
		}
		return "", "", fmt.Errorf("%w: unsupported shadowsocks cipher", ErrInvalidConfig)
	}
	decoded, err := decodeFlexibleBase64(unescUser)
	if err != nil {
		return "", "", fmt.Errorf("%w: invalid shadowsocks base64 userinfo", ErrInvalidCredentials)
	}
	method, password, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return "", "", fmt.Errorf("%w: malformed shadowsocks credentials", ErrInvalidCredentials)
	}
	return method, password, nil
}

func parseShadowsocksLegacyBody(rest string) (string, string, string, error) {
	// Legacy format: ss://<base64(method:password@host:port)>
	decodedBytes, err := decodeFlexibleBase64(rest)
	if err != nil {
		return "", "", "", fmt.Errorf("%w: invalid legacy shadowsocks base64 payload", ErrInvalidConfig)
	}
	decoded := string(decodedBytes)
	if hasControlChars(decoded) {
		return "", "", "", fmt.Errorf("%w: control characters in shadowsocks payload", ErrInvalidConfig)
	}
	lastAt := strings.LastIndexByte(decoded, '@')
	if lastAt <= 0 || lastAt == len(decoded)-1 {
		return "", "", "", fmt.Errorf("%w: malformed legacy shadowsocks payload", ErrInvalidConfig)
	}
	method, password, ok := strings.Cut(decoded[:lastAt], ":")
	if !ok {
		return "", "", "", fmt.Errorf("%w: malformed shadowsocks credentials", ErrInvalidCredentials)
	}
	return method, password, decoded[lastAt+1:], nil
}

func parseOptionalUserPass(u *url.URL, errLabel string) (string, string, error) {
	if u.User == nil {
		return "", "", nil
	}
	username := u.User.Username()
	pass, hasPass := u.User.Password()
	if username == "" || !hasPass || pass == "" || hasControlChars(username) || hasControlChars(pass) {
		return "", "", fmt.Errorf("%w: %s credentials require non-empty user and password", ErrInvalidCredentials, errLabel)
	}
	return username, pass, nil
}

func parseSOCKS(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected path in socks URI", ErrInvalidConfig)
	}
	q, err := parseURIQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}
	if len(q) > 0 {
		return nil, fmt.Errorf("%w: unsupported query parameters in socks URI", ErrInvalidConfig)
	}
	username, password, err := parseOptionalUserPass(u, "socks")
	if err != nil {
		return nil, err
	}
	host, port, err := parseURLHostPort(u, opts)
	if err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolSOCKS,
		Host:     host,
		Port:     port,
		SOCKS: &socksSpec{
			Username: username,
			Password: password,
		},
	}
	return finalizeSpec(spec, u.Fragment, opts)
}

func parseHTTP(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected path in http proxy URI", ErrInvalidConfig)
	}

	useTLS := strings.EqualFold(u.Scheme, "https")
	stream, err := parseHTTPProxyQuery(u.RawQuery, useTLS)
	if err != nil {
		return nil, err
	}
	username, password, err := parseOptionalUserPass(u, "http proxy")
	if err != nil {
		return nil, err
	}
	host, port, err := parseURLHostPort(u, opts)
	if err != nil {
		return nil, err
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolHTTP,
		Host:     host,
		Port:     port,
		HTTP: &httpSpec{
			Username: username,
			Password: password,
			TLS:      useTLS,
			Stream:   stream,
		},
	}
	return finalizeSpec(spec, u.Fragment, opts)
}

func parseHTTPProxyQuery(rawQuery string, useTLS bool) (*streamSpec, error) {
	q, err := parseURIQuery(rawQuery)
	if err != nil {
		return nil, err
	}
	if !useTLS {
		if len(q) > 0 {
			return nil, fmt.Errorf("%w: unsupported query parameters in http proxy URI", ErrInvalidConfig)
		}
		return nil, nil
	}
	allowed := map[string]struct{}{"sni": {}, "fp": {}}
	if err := validateAllowedQueryKeys(q, allowed, "unsupported query parameter in https proxy URI"); err != nil {
		return nil, err
	}
	sni, err := validateSNI(strings.TrimSpace(q["sni"]))
	if err != nil {
		return nil, err
	}
	fp, err := validateFingerprint(strings.TrimSpace(q["fp"]))
	if err != nil {
		return nil, err
	}
	return &streamSpec{
		Network:     "tcp",
		Security:    "tls",
		SNI:         sni,
		Fingerprint: fp,
	}, nil
}

type wgINIParser struct {
	section       string
	seenInterface bool
	seenPeer      bool
	seenIfKeys    map[string]bool
	seenPeerKeys  map[string]bool

	privateKey   string
	addresses    []string
	mtu          int
	reserved     []int
	publicKey    string
	presharedKey string
	endpoint     string
	allowedIPs   []string
	keepAlive    int
}

func parseWireGuardINI(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	p := &wgINIParser{
		seenIfKeys:   make(map[string]bool),
		seenPeerKeys: make(map[string]bool),
		mtu:          DefaultWireGuardMTU,
	}
	for lineNo, rawLine := range strings.Split(raw, "\n") {
		if err := p.parseLine(rawLine, lineNo+1); err != nil {
			return nil, err
		}
	}
	spec, err := p.buildNormalizedSpec(opts)
	if err != nil {
		return nil, err
	}
	return finalizeSpec(spec, "", opts)
}

func (p *wgINIParser) parseLine(rawLine string, lineNum int) error {
	line := strings.TrimSpace(rawLine)
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
		return nil
	}
	if hasControlChars(line) {
		return fmt.Errorf("%w: control characters on WireGuard line %d", ErrInvalidConfig, lineNum)
	}
	if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
		return p.parseSectionHeader(line[1 : len(line)-1])
	}
	if p.section == "" {
		return fmt.Errorf("%w: WireGuard key outside section on line %d", ErrInvalidConfig, lineNum)
	}
	key, val, ok := strings.Cut(line, "=")
	if !ok {
		return fmt.Errorf("%w: malformed WireGuard line %d", ErrInvalidConfig, lineNum)
	}
	key = strings.TrimSpace(key)
	val = strings.TrimSpace(val)
	if key == "" || val == "" {
		return fmt.Errorf("%w: empty WireGuard key or value on line %d", ErrInvalidConfig, lineNum)
	}
	if isNestedProxyKey(key) {
		return fmt.Errorf("%w: forbidden WireGuard field %q", ErrNestedProxyChain, key)
	}
	lkey := strings.ToLower(key)
	if p.section == "interface" {
		return p.applyInterfaceField(lkey, val)
	}
	return p.applyPeerField(lkey, val)
}

func (p *wgINIParser) parseSectionHeader(rawName string) error {
	secName := strings.ToLower(strings.TrimSpace(rawName))
	if isNestedProxyKey(secName) {
		return fmt.Errorf("%w: forbidden WireGuard section", ErrNestedProxyChain)
	}
	switch secName {
	case "interface":
		if p.seenInterface {
			return fmt.Errorf("%w: duplicate [Interface] section", ErrInvalidConfig)
		}
		p.seenInterface = true
		p.section = "interface"
		return nil
	case "peer":
		if p.seenPeer {
			return fmt.Errorf("%w: multiple [Peer] sections are not supported", ErrInvalidConfig)
		}
		p.seenPeer = true
		p.section = "peer"
		return nil
	default:
		return fmt.Errorf("%w: unsupported WireGuard section", ErrInvalidConfig)
	}
}

func markUniqueKey(seen map[string]bool, lkey, label string) error {
	if seen[lkey] {
		return fmt.Errorf("%w: duplicate %s", ErrInvalidConfig, label)
	}
	seen[lkey] = true
	return nil
}

func (p *wgINIParser) applyInterfaceField(lkey, val string) error {
	switch lkey {
	case "privatekey":
		if err := markUniqueKey(p.seenIfKeys, lkey, "PrivateKey"); err != nil {
			return err
		}
		k, err := validateWireGuardKey(val, "PrivateKey")
		if err != nil {
			return err
		}
		p.privateKey = k
	case "address":
		parsed, err := parseWireGuardAddresses(val)
		if err != nil {
			return err
		}
		p.addresses = append(p.addresses, parsed...)
	case "mtu":
		if err := markUniqueKey(p.seenIfKeys, lkey, "MTU"); err != nil {
			return err
		}
		m, err := parseWireGuardMTU(val)
		if err != nil {
			return err
		}
		p.mtu = m
	case "reserved":
		if err := markUniqueKey(p.seenIfKeys, lkey, "Reserved"); err != nil {
			return err
		}
		r, err := parseWireGuardReserved(val)
		if err != nil {
			return err
		}
		p.reserved = r
	case "dns":
		// Accept standard WireGuard DNS entries after validating syntax; ignored in Xray outbound.
		return validateWireGuardDNS(val)
	default:
		return fmt.Errorf("%w: unsupported WireGuard [Interface] key", ErrInvalidConfig)
	}
	return nil
}

func (p *wgINIParser) applyPeerField(lkey, val string) error {
	switch lkey {
	case "publickey":
		if err := markUniqueKey(p.seenPeerKeys, lkey, "PublicKey"); err != nil {
			return err
		}
		k, err := validateWireGuardKey(val, "PublicKey")
		if err != nil {
			return err
		}
		p.publicKey = k
	case "presharedkey":
		if err := markUniqueKey(p.seenPeerKeys, lkey, "PresharedKey"); err != nil {
			return err
		}
		k, err := validateWireGuardKey(val, "PresharedKey")
		if err != nil {
			return err
		}
		p.presharedKey = k
	case "endpoint":
		if err := markUniqueKey(p.seenPeerKeys, lkey, "Endpoint"); err != nil {
			return err
		}
		p.endpoint = val
	case "allowedips":
		parsed, err := parseWireGuardAllowedIPs(val)
		if err != nil {
			return err
		}
		p.allowedIPs = append(p.allowedIPs, parsed...)
	case "persistentkeepalive":
		if err := markUniqueKey(p.seenPeerKeys, lkey, "PersistentKeepalive"); err != nil {
			return err
		}
		ka, err := parseWireGuardKeepAlive(val)
		if err != nil {
			return err
		}
		p.keepAlive = ka
	default:
		return fmt.Errorf("%w: unsupported WireGuard [Peer] key", ErrInvalidConfig)
	}
	return nil
}

func parseWireGuardMTU(val string) (int, error) {
	if !isAllDigits(val) {
		return 0, fmt.Errorf("%w: invalid WireGuard MTU", ErrInvalidConfig)
	}
	m, err := strconv.Atoi(val)
	if err != nil || m < MinWireGuardMTU || m > MaxWireGuardMTU {
		return 0, fmt.Errorf("%w: WireGuard MTU out of range %d..%d", ErrInvalidConfig, MinWireGuardMTU, MaxWireGuardMTU)
	}
	return m, nil
}

func parseWireGuardKeepAlive(val string) (int, error) {
	if !isAllDigits(val) {
		return 0, fmt.Errorf("%w: invalid PersistentKeepalive", ErrInvalidConfig)
	}
	ka, err := strconv.Atoi(val)
	if err != nil || ka < 0 || ka > 65535 {
		return 0, fmt.Errorf("%w: PersistentKeepalive out of range", ErrInvalidConfig)
	}
	return ka, nil
}

func (p *wgINIParser) buildNormalizedSpec(opts ValidateOptions) (*normalizedSpec, error) {
	if !p.seenInterface || !p.seenPeer {
		return nil, fmt.Errorf("%w: WireGuard config requires [Interface] and [Peer]", ErrInvalidConfig)
	}
	if p.privateKey == "" {
		return nil, fmt.Errorf("%w: missing WireGuard PrivateKey", ErrInvalidCredentials)
	}
	if p.publicKey == "" {
		return nil, fmt.Errorf("%w: missing WireGuard PublicKey", ErrInvalidCredentials)
	}
	if p.privateKey == p.publicKey {
		return nil, fmt.Errorf("%w: WireGuard PrivateKey and PublicKey must differ", ErrInvalidCredentials)
	}
	if len(p.addresses) == 0 {
		return nil, fmt.Errorf("%w: missing WireGuard Address", ErrInvalidConfig)
	}
	if p.endpoint == "" {
		return nil, fmt.Errorf("%w: missing WireGuard Endpoint", ErrInvalidConfig)
	}

	rawHost, rawPort, err := net.SplitHostPort(p.endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid WireGuard Endpoint", ErrInvalidConfig)
	}
	host, err := validateTargetHost(rawHost, opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(rawPort)
	if err != nil {
		return nil, err
	}

	allowedIPs := p.allowedIPs
	if len(allowedIPs) == 0 {
		allowedIPs = []string{"0.0.0.0/0", "::/0"}
	}

	return &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolWireGuard,
		Host:     host,
		Port:     port,
		WireGuard: &wireGuardSpec{
			PrivateKey:   p.privateKey,
			PublicKey:    p.publicKey,
			PresharedKey: p.presharedKey,
			Addresses:    p.addresses,
			AllowedIPs:   allowedIPs,
			MTU:          p.mtu,
			Reserved:     p.reserved,
			KeepAlive:    p.keepAlive,
		},
	}, nil
}

func parseWireGuardAddresses(val string) ([]string, error) {
	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, fmt.Errorf("%w: empty WireGuard Address entry", ErrInvalidConfig)
		}
		var pfx netip.Prefix
		if strings.Contains(item, "/") {
			var err error
			pfx, err = netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid WireGuard Address CIDR", ErrInvalidConfig)
			}
		} else {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid WireGuard Address IP", ErrInvalidConfig)
			}
			pfx = netip.PrefixFrom(addr, addr.BitLen())
		}
		addr := pfx.Addr()
		if addr.Zone() != "" || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() {
			return nil, fmt.Errorf("%w: forbidden WireGuard interface Address", ErrInvalidConfig)
		}
		out = append(out, pfx.String())
	}
	return out, nil
}

func parseWireGuardAllowedIPs(val string) ([]string, error) {
	parts := strings.Split(val, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, fmt.Errorf("%w: empty WireGuard AllowedIPs entry", ErrInvalidConfig)
		}
		pfx, err := netip.ParsePrefix(item)
		if err != nil || pfx.Addr().Zone() != "" {
			return nil, fmt.Errorf("%w: invalid WireGuard AllowedIPs CIDR", ErrInvalidConfig)
		}
		out = append(out, pfx.Masked().String())
	}
	return out, nil
}

func parseWireGuardReserved(val string) ([]int, error) {
	trimmed := strings.TrimSpace(val)
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	}
	if strings.Contains(trimmed, ",") {
		parts := strings.Split(trimmed, ",")
		if len(parts) != 3 {
			return nil, fmt.Errorf("%w: WireGuard Reserved must contain 3 bytes", ErrInvalidConfig)
		}
		out := make([]int, 3)
		for i, p := range parts {
			p = strings.TrimSpace(p)
			if !isAllDigits(p) {
				return nil, fmt.Errorf("%w: invalid WireGuard Reserved byte", ErrInvalidConfig)
			}
			v, err := strconv.Atoi(p)
			if err != nil || v < 0 || v > 255 {
				return nil, fmt.Errorf("%w: WireGuard Reserved byte out of range", ErrInvalidConfig)
			}
			out[i] = v
		}
		return out, nil
	}
	decoded, err := decodeFlexibleBase64(trimmed)
	if err != nil || len(decoded) != 3 {
		return nil, fmt.Errorf("%w: WireGuard Reserved must be 3 bytes", ErrInvalidConfig)
	}
	return []int{int(decoded[0]), int(decoded[1]), int(decoded[2])}, nil
}

func validateWireGuardDNS(val string) error {
	for _, part := range strings.Split(val, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			return fmt.Errorf("%w: empty WireGuard DNS entry", ErrInvalidConfig)
		}
		if _, err := netip.ParseAddr(item); err != nil {
			return fmt.Errorf("%w: invalid WireGuard DNS address", ErrInvalidConfig)
		}
	}
	return nil
}

func checkJSONForNestedProxy(raw []byte) error {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	if dec.Decode(&v) == nil {
		return walkJSONForNestedProxy(v, 0)
	}
	// Let typed decoder report malformed JSON without leaking input.
	return nil
}

func walkJSONForNestedProxy(v any, depth int) error {
	if depth > 8 {
		return fmt.Errorf("%w: JSON nesting depth exceeded", ErrInvalidConfig)
	}
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if isNestedProxyKey(k) {
				return fmt.Errorf("%w: forbidden field %q", ErrNestedProxyChain, k)
			}
			if err := walkJSONForNestedProxy(child, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range x {
			if err := walkJSONForNestedProxy(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON token")
	}
	return nil
}

func isInsecureTLSKey(k string) bool {
	switch normalizeKeyName(k) {
	case "allowinsecure", "insecure", "skipcertverify":
		return true
	default:
		return false
	}
}

func parseFlexibleBoolString(raw string) (bool, bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return false, false, nil
	case "0", "false", "no", "off":
		return false, true, nil
	case "1", "true", "yes", "on":
		return true, true, nil
	default:
		return false, false, fmt.Errorf("invalid boolean value")
	}
}

// finalizeSpec re-validates a normalizedSpec fail-closed, marshals deterministic
// NormalizedConfig JSON, and constructs the strictly redacted Summary.
func finalizeSpec(spec *normalizedSpec, rawName string, opts ValidateOptions) (*ParsedUpstream, error) {
	if spec == nil {
		return nil, fmt.Errorf("%w: nil spec", ErrInvalidConfig)
	}
	if err := ensureSingleProtocolSpec(spec); err != nil {
		return nil, err
	}

	host, err := validateTargetHost(spec.Host, opts)
	if err != nil {
		return nil, err
	}
	spec.Host = host
	if err := validatePortInt(spec.Port); err != nil {
		return nil, err
	}

	summary := Summary{
		Protocol: spec.Protocol,
		Host:     spec.Host,
		Port:     spec.Port,
	}
	if err := finalizeProtocolSpec(spec, &summary); err != nil {
		return nil, err
	}

	normalizedBytes, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to serialize normalized config", ErrInvalidConfig)
	}

	fallbackName := defaultDisplayName(spec.Protocol, spec.Host, spec.Port)
	return &ParsedUpstream{
		Protocol:         spec.Protocol,
		Name:             sanitizeName(rawName, fallbackName),
		NormalizedConfig: string(normalizedBytes),
		Summary:          summary,
		spec:             spec,
	}, nil
}

func finalizeProtocolSpec(spec *normalizedSpec, summary *Summary) error {
	switch spec.Protocol {
	case ProtocolVLESS:
		return finalizeVLESSSpec(spec.VLESS, summary)
	case ProtocolVMess:
		return finalizeVMessSpec(spec.VMess, summary)
	case ProtocolTrojan:
		return finalizeTrojanSpec(spec.Trojan, summary)
	case ProtocolShadowsocks:
		return finalizeShadowsocksSpec(spec.SS, summary)
	case ProtocolSOCKS:
		return finalizeSOCKSSpec(spec.SOCKS, summary)
	case ProtocolHTTP:
		return finalizeHTTPSpec(spec.HTTP, summary)
	case ProtocolWireGuard:
		return finalizeWireGuardSpec(spec.WireGuard, summary)
	default:
		return fmt.Errorf("%w: unknown protocol", ErrUnsupportedProtocol)
	}
}

func finalizeVLESSSpec(v *vlessSpec, summary *Summary) error {
	if v == nil {
		return fmt.Errorf("%w: missing vless settings", ErrInvalidConfig)
	}
	uuid, err := validateUUID(v.UUID)
	if err != nil {
		return err
	}
	v.UUID = uuid
	if err := validateNormalizedStream(&v.Stream, true); err != nil {
		return err
	}
	if err := validateVLESSFlow(v.Flow, v.Stream); err != nil {
		return err
	}
	summary.Transport = v.Stream.Network
	summary.Security = v.Stream.Security
	summary.SNI = v.Stream.SNI
	return nil
}

func finalizeVMessSpec(v *vmessSpec, summary *Summary) error {
	if v == nil {
		return fmt.Errorf("%w: missing vmess settings", ErrInvalidConfig)
	}
	uuid, err := validateUUID(v.UUID)
	if err != nil {
		return err
	}
	v.UUID = uuid
	if v.AlterID < 0 || v.AlterID > 65535 {
		return fmt.Errorf("%w: invalid vmess alterId", ErrInvalidConfig)
	}
	switch v.Security {
	case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
	default:
		return fmt.Errorf("%w: unsupported vmess cipher", ErrInvalidConfig)
	}
	if err := validateNormalizedStream(&v.Stream, false); err != nil {
		return err
	}
	summary.Transport = v.Stream.Network
	summary.Security = v.Stream.Security
	summary.SNI = v.Stream.SNI
	return nil
}

func finalizeTrojanSpec(tr *trojanSpec, summary *Summary) error {
	if tr == nil || tr.Password == "" || hasControlChars(tr.Password) {
		return fmt.Errorf("%w: missing trojan credentials", ErrInvalidCredentials)
	}
	if err := validateNormalizedStream(&tr.Stream, true); err != nil {
		return err
	}
	summary.Transport = tr.Stream.Network
	summary.Security = tr.Stream.Security
	summary.SNI = tr.Stream.SNI
	return nil
}

func finalizeShadowsocksSpec(ss *ssSpec, summary *Summary) error {
	if ss == nil {
		return fmt.Errorf("%w: missing shadowsocks settings", ErrInvalidConfig)
	}
	if _, ok := allowedShadowsocksCiphers[ss.Method]; !ok {
		return fmt.Errorf("%w: unsupported shadowsocks cipher", ErrInvalidConfig)
	}
	if ss.Password == "" || hasControlChars(ss.Password) {
		return fmt.Errorf("%w: missing shadowsocks password", ErrInvalidCredentials)
	}
	summary.Transport = "tcp"
	summary.Security = ss.Method
	return nil
}

func finalizeSOCKSSpec(s *socksSpec, summary *Summary) error {
	if s == nil {
		return fmt.Errorf("%w: missing socks settings", ErrInvalidConfig)
	}
	if (s.Username == "") != (s.Password == "") {
		return fmt.Errorf("%w: incomplete socks credentials", ErrInvalidCredentials)
	}
	if hasControlChars(s.Username) || hasControlChars(s.Password) {
		return fmt.Errorf("%w: invalid socks credentials", ErrInvalidCredentials)
	}
	summary.Transport = "tcp"
	summary.Security = "none"
	return nil
}

func finalizeHTTPSpec(h *httpSpec, summary *Summary) error {
	if h == nil {
		return fmt.Errorf("%w: missing http settings", ErrInvalidConfig)
	}
	if (h.Username == "") != (h.Password == "") {
		return fmt.Errorf("%w: incomplete http credentials", ErrInvalidCredentials)
	}
	if hasControlChars(h.Username) || hasControlChars(h.Password) {
		return fmt.Errorf("%w: invalid http credentials", ErrInvalidCredentials)
	}
	summary.Transport = "tcp"
	if !h.TLS {
		summary.Security = "none"
		return nil
	}
	summary.Security = "tls"
	if h.Stream != nil {
		if err := validateNormalizedStream(h.Stream, false); err != nil {
			return err
		}
		summary.SNI = h.Stream.SNI
	}
	return nil
}

func finalizeWireGuardSpec(wg *wireGuardSpec, summary *Summary) error {
	if wg == nil {
		return fmt.Errorf("%w: missing wireguard settings", ErrInvalidConfig)
	}
	if err := validateNormalizedWGKeys(wg); err != nil {
		return err
	}
	if err := validateNormalizedWGAddresses(wg); err != nil {
		return err
	}
	if err := validateNormalizedWGLimits(wg); err != nil {
		return err
	}
	summary.Transport = "udp"
	summary.Security = "wireguard"
	return nil
}

func validateNormalizedWGKeys(wg *wireGuardSpec) error {
	priv, err := validateWireGuardKey(wg.PrivateKey, "PrivateKey")
	if err != nil {
		return err
	}
	pub, err := validateWireGuardKey(wg.PublicKey, "PublicKey")
	if err != nil {
		return err
	}
	if priv == pub {
		return fmt.Errorf("%w: WireGuard PrivateKey and PublicKey must differ", ErrInvalidCredentials)
	}
	wg.PrivateKey = priv
	wg.PublicKey = pub
	if wg.PresharedKey != "" {
		psk, err := validateWireGuardKey(wg.PresharedKey, "PresharedKey")
		if err != nil {
			return err
		}
		wg.PresharedKey = psk
	}
	return nil
}

func validateNormalizedWGAddresses(wg *wireGuardSpec) error {
	if len(wg.Addresses) == 0 {
		return fmt.Errorf("%w: missing WireGuard addresses", ErrInvalidConfig)
	}
	for _, a := range wg.Addresses {
		pfx, err := netip.ParsePrefix(a)
		if err != nil || pfx.Addr().Zone() != "" || pfx.Addr().IsUnspecified() || pfx.Addr().IsLoopback() || pfx.Addr().IsMulticast() {
			return fmt.Errorf("%w: invalid WireGuard address", ErrInvalidConfig)
		}
	}
	if len(wg.AllowedIPs) == 0 {
		wg.AllowedIPs = []string{"0.0.0.0/0", "::/0"}
	}
	for _, a := range wg.AllowedIPs {
		if pfx, err := netip.ParsePrefix(a); err != nil || pfx.Addr().Zone() != "" {
			return fmt.Errorf("%w: invalid WireGuard allowedIPs", ErrInvalidConfig)
		}
	}
	return nil
}

func validateNormalizedWGLimits(wg *wireGuardSpec) error {
	if wg.MTU < MinWireGuardMTU || wg.MTU > MaxWireGuardMTU {
		return fmt.Errorf("%w: WireGuard MTU out of range", ErrInvalidConfig)
	}
	if len(wg.Reserved) != 0 && len(wg.Reserved) != 3 {
		return fmt.Errorf("%w: invalid WireGuard reserved bytes", ErrInvalidConfig)
	}
	for _, b := range wg.Reserved {
		if b < 0 || b > 255 {
			return fmt.Errorf("%w: WireGuard reserved byte out of range", ErrInvalidConfig)
		}
	}
	if wg.KeepAlive < 0 || wg.KeepAlive > 65535 {
		return fmt.Errorf("%w: WireGuard keepAlive out of range", ErrInvalidConfig)
	}
	return nil
}

func ensureSingleProtocolSpec(spec *normalizedSpec) error {
	count := 0
	if spec.VLESS != nil {
		count++
	}
	if spec.VMess != nil {
		count++
	}
	if spec.Trojan != nil {
		count++
	}
	if spec.SS != nil {
		count++
	}
	if spec.SOCKS != nil {
		count++
	}
	if spec.HTTP != nil {
		count++
	}
	if spec.WireGuard != nil {
		count++
	}
	if count != 1 {
		return fmt.Errorf("%w: normalized config must specify exactly one protocol payload", ErrInvalidConfig)
	}
	return nil
}

func validateNormalizedStream(s *streamSpec, allowReality bool) error {
	switch s.Network {
	case "tcp", "xhttp", "ws", "grpc":
	default:
		return fmt.Errorf("%w: unsupported transport", ErrInvalidConfig)
	}
	if err := validateNormalizedStreamSecurity(s, allowReality); err != nil {
		return err
	}
	if err := validateNormalizedStreamReality(s); err != nil {
		return err
	}
	return validateNormalizedStreamTransport(s)
}

func validateNormalizedStreamSecurity(s *streamSpec, allowReality bool) error {
	switch s.Security {
	case "none", "tls":
	case "reality":
		if !allowReality {
			return fmt.Errorf("%w: reality security is not supported", ErrInvalidConfig)
		}
	default:
		return fmt.Errorf("%w: unsupported security mode", ErrInvalidConfig)
	}
	sni, err := validateSNI(s.SNI)
	if err != nil {
		return err
	}
	s.SNI = sni
	fp, err := validateFingerprint(s.Fingerprint)
	if err != nil {
		return err
	}
	s.Fingerprint = fp
	if err := validateNormalizedALPN(s.ALPN); err != nil {
		return err
	}
	if s.Security == "none" && (s.SNI != "" || s.Fingerprint != "" || len(s.ALPN) > 0) {
		return fmt.Errorf("%w: TLS parameters require security=tls or reality", ErrInvalidConfig)
	}
	return nil
}

func validateNormalizedALPN(alpn []string) error {
	if len(alpn) > 8 {
		return fmt.Errorf("%w: too many ALPN values", ErrInvalidConfig)
	}
	for _, a := range alpn {
		if a == "" || len(a) > 32 || hasControlChars(a) {
			return fmt.Errorf("%w: invalid ALPN value", ErrInvalidConfig)
		}
	}
	return nil
}

func validateNormalizedStreamReality(s *streamSpec) error {
	if s.Security != "reality" {
		if s.PublicKey != "" || s.ShortID != "" || s.SpiderX != "" {
			return fmt.Errorf("%w: reality parameters require security=reality", ErrInvalidConfig)
		}
		return nil
	}
	if s.SNI == "" {
		return fmt.Errorf("%w: reality requires sni", ErrInvalidConfig)
	}
	pbk, err := validateRealityPublicKey(s.PublicKey)
	if err != nil {
		return err
	}
	s.PublicKey = pbk
	sid, err := validateShortID(s.ShortID)
	if err != nil {
		return err
	}
	s.ShortID = sid
	spx, err := validatePath(s.SpiderX)
	if err != nil {
		return err
	}
	s.SpiderX = spx
	if s.Fingerprint == "" {
		s.Fingerprint = "chrome"
	}
	return nil
}

func validateNormalizedStreamTransport(s *streamSpec) error {
	if err := validateStreamMode(s.Network, s.Mode); err != nil {
		return err
	}
	if _, err := validatePath(s.Path); err != nil {
		return err
	}
	if _, err := validateTransportHost(s.Host); err != nil {
		return err
	}
	if _, err := validateServiceName(s.ServiceName); err != nil {
		return err
	}
	if _, err := validateTransportHost(s.Authority); err != nil {
		return err
	}
	if s.XHTTPExtra != nil {
		if s.Network != "xhttp" {
			return fmt.Errorf("%w: xhttp_extra is only valid for xhttp transport", ErrInvalidConfig)
		}
		normExtra, err := validateXHTTPExtraSpec(s.XHTTPExtra)
		if err != nil {
			return err
		}
		s.XHTTPExtra = normExtra
	}
	return nil
}
