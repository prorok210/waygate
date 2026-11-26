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
	case "socks5", "socks":
		return parseSOCKS(trimmed, opts)
	case "http", "https":
		return parseHTTP(trimmed, opts)
	default:
		return nil, fmt.Errorf("%w: unsupported scheme", ErrUnsupportedProtocol)
	}
}

// ParseNormalized decodes a canonical NormalizedConfig JSON string (typically
// after decrypting upstreams.config_enc) and re-validates all invariants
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

func parseVLESS(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected URI path in vless URI", ErrInvalidConfig)
	}
	if u.User == nil {
		return nil, fmt.Errorf("%w: missing VLESS UUID", ErrInvalidCredentials)
	}
	if _, hasPass := u.User.Password(); hasPass {
		return nil, fmt.Errorf("%w: unexpected password in VLESS userinfo", ErrInvalidCredentials)
	}
	uuid, err := validateUUID(u.User.Username())
	if err != nil {
		return nil, err
	}

	host, err := validateTargetHost(u.Hostname(), opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(u.Port())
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
	for k := range q {
		if _, ok := allowedKeys[k]; !ok {
			if strings.EqualFold(k, "allowInsecure") || strings.EqualFold(k, "insecure") {
				if isTruthyFlag(q[k]) {
					return nil, fmt.Errorf("%w: insecure TLS bypass is forbidden", ErrInvalidConfig)
				}
				continue
			}
			return nil, fmt.Errorf("%w: unsupported query parameter", ErrInvalidConfig)
		}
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
	if flow != "" {
		if flow != "xtls-rprx-vision" && flow != "xtls-rprx-vision-udp443" {
			return nil, fmt.Errorf("%w: unsupported VLESS flow", ErrInvalidConfig)
		}
		if stream.Network != "tcp" || (stream.Security != "tls" && stream.Security != "reality") {
			return nil, fmt.Errorf("%w: VLESS flow requires tcp transport with tls or reality", ErrInvalidConfig)
		}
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

func parseStreamParams(q map[string]string, defaultSecurity string, allowReality bool) (streamSpec, error) {
	sec := strings.ToLower(strings.TrimSpace(q["security"]))
	if sec == "" {
		sec = defaultSecurity
	}
	switch sec {
	case "none", "tls":
	case "reality":
		if !allowReality {
			return streamSpec{}, fmt.Errorf("%w: reality security is not supported for this protocol", ErrInvalidConfig)
		}
	default:
		return streamSpec{}, fmt.Errorf("%w: unsupported security mode", ErrInvalidConfig)
	}

	netType := strings.ToLower(strings.TrimSpace(q["type"]))
	if netType == "" {
		netType = "tcp"
	}
	switch netType {
	case "tcp", "xhttp", "ws", "grpc":
	default:
		return streamSpec{}, fmt.Errorf("%w: unsupported transport type", ErrInvalidConfig)
	}

	sni, err := validateSNI(strings.TrimSpace(q["sni"]))
	if err != nil {
		return streamSpec{}, err
	}
	fp, err := validateFingerprint(strings.TrimSpace(q["fp"]))
	if err != nil {
		return streamSpec{}, err
	}
	alpn, err := validateALPN(q["alpn"])
	if err != nil {
		return streamSpec{}, err
	}

	var pbk, sid, spx string
	if sec == "reality" {
		if sni == "" {
			return streamSpec{}, fmt.Errorf("%w: reality requires sni", ErrInvalidConfig)
		}
		pbk, err = validateRealityPublicKey(strings.TrimSpace(q["pbk"]))
		if err != nil {
			return streamSpec{}, err
		}
		sid, err = validateShortID(strings.TrimSpace(q["sid"]))
		if err != nil {
			return streamSpec{}, err
		}
		spx, err = validatePath(strings.TrimSpace(q["spx"]))
		if err != nil {
			return streamSpec{}, err
		}
		if fp == "" {
			fp = "chrome"
		}
	} else {
		if q["pbk"] != "" || q["sid"] != "" || q["spx"] != "" {
			return streamSpec{}, fmt.Errorf("%w: reality parameters require security=reality", ErrInvalidConfig)
		}
	}

	if sec == "none" && (sni != "" || fp != "" || len(alpn) > 0) {
		return streamSpec{}, fmt.Errorf("%w: TLS parameters require security=tls or reality", ErrInvalidConfig)
	}

	pathVal, err := validatePath(strings.TrimSpace(q["path"]))
	if err != nil {
		return streamSpec{}, err
	}
	hostHdr, err := validateTransportHost(strings.TrimSpace(q["host"]))
	if err != nil {
		return streamSpec{}, err
	}
	svcName, err := validateServiceName(strings.TrimSpace(q["serviceName"]))
	if err != nil {
		return streamSpec{}, err
	}
	authority, err := validateTransportHost(strings.TrimSpace(q["authority"]))
	if err != nil {
		return streamSpec{}, err
	}

	mode := strings.ToLower(strings.TrimSpace(q["mode"]))
	if mode != "" {
		if netType != "xhttp" && netType != "grpc" {
			return streamSpec{}, fmt.Errorf("%w: mode parameter is only valid for xhttp or grpc", ErrInvalidConfig)
		}
		if netType == "xhttp" {
			switch mode {
			case "auto", "packet-up", "stream-up", "stream-one":
			default:
				return streamSpec{}, fmt.Errorf("%w: unsupported xhttp mode", ErrInvalidConfig)
			}
		} else if netType == "grpc" {
			switch mode {
			case "gun", "multi":
			default:
				return streamSpec{}, fmt.Errorf("%w: unsupported grpc mode", ErrInvalidConfig)
			}
		}
	}

	if netType == "grpc" && svcName == "" && pathVal != "" {
		// Allow leading slash stripped when serviceName was encoded in path.
		svcName = strings.TrimPrefix(pathVal, "/")
		pathVal = ""
	}

	var xhttpExtra *xhttpExtraSpec
	if rawExtra := strings.TrimSpace(q["extra"]); rawExtra != "" {
		if netType != "xhttp" {
			return streamSpec{}, fmt.Errorf("%w: extra parameter is only valid for xhttp", ErrInvalidConfig)
		}
		parsedExtra, err := parseXHTTPExtra(rawExtra)
		if err != nil {
			return streamSpec{}, err
		}
		xhttpExtra = parsedExtra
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
		switch k {
		case "xPaddingBytes":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPPaddingBytes)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xPaddingBytes", ErrInvalidConfig)
			}
			spec.XPaddingBytes = r
		case "scMaxEachPostBytes":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPScMaxEachPostBytes)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid scMaxEachPostBytes", ErrInvalidConfig)
			}
			spec.ScMaxEachPostBytes = r
		case "scMinPostsIntervalMs":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPScMinPostsInterval)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid scMinPostsIntervalMs", ErrInvalidConfig)
			}
			spec.ScMinPostsIntervalMs = r
		case "scMaxBufferedPosts":
			n, err := parseXHTTPIntJSON(v, 0, maxXHTTPScMaxBufferedPosts)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid scMaxBufferedPosts", ErrInvalidConfig)
			}
			spec.ScMaxBufferedPosts = n
		case "noGRPCHeader":
			b, err := parseXHTTPBoolJSON(v)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid noGRPCHeader", ErrInvalidConfig)
			}
			spec.NoGRPCHeader = b
		case "noSSEHeader":
			b, err := parseXHTTPBoolJSON(v)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid noSSEHeader", ErrInvalidConfig)
			}
			spec.NoSSEHeader = b
		case "xmux":
			xmux, err := parseXHTTPXMuxJSON(v)
			if err != nil {
				return nil, err
			}
			spec.XMux = xmux
		default:
			return nil, fmt.Errorf("%w: unsupported xhttp extra parameter", ErrInvalidConfig)
		}
	}

	return validateXHTTPExtraSpec(&spec)
}

func parseXHTTPXMuxJSON(raw json.RawMessage) (*xhttpXMuxSpec, error) {
	fields, err := parseStrictJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: xmux must be a JSON object", ErrInvalidConfig)
	}
	var xmux xhttpXMuxSpec
	for k, v := range fields {
		switch k {
		case "maxConcurrency":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPXMuxMaxConcurrency)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.maxConcurrency", ErrInvalidConfig)
			}
			xmux.MaxConcurrency = r
		case "maxConnections":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPXMuxMaxConnections)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.maxConnections", ErrInvalidConfig)
			}
			xmux.MaxConnections = r
		case "cMaxReuseTimes":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPXMuxCMaxReuseTimes)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.cMaxReuseTimes", ErrInvalidConfig)
			}
			xmux.CMaxReuseTimes = r
		case "hMaxRequestTimes":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPXMuxHMaxRequestTime)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hMaxRequestTimes", ErrInvalidConfig)
			}
			xmux.HMaxRequestTimes = r
		case "hMaxReusableSecs":
			r, err := parseXHTTPRangeJSON(v, 0, maxXHTTPXMuxHMaxReusableSec)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hMaxReusableSecs", ErrInvalidConfig)
			}
			xmux.HMaxReusableSecs = r
		case "hKeepAlivePeriod":
			n, err := parseXHTTPIntJSON(v, 0, maxXHTTPXMuxHKeepAliveSec)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hKeepAlivePeriod", ErrInvalidConfig)
			}
			xmux.HKeepAlivePeriod = n
		default:
			return nil, fmt.Errorf("%w: unsupported xhttp xmux parameter", ErrInvalidConfig)
		}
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

func parseXHTTPRangeJSON(raw json.RawMessage, minBound, maxBound int64) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", fmt.Errorf("empty range")
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", fmt.Errorf("invalid range string")
		}
		return validateXHTTPRangeString(s, minBound, maxBound)
	}
	n, err := parseXHTTPIntJSON(raw, minBound, maxBound)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

func validateXHTTPRangeString(s string, minBound, maxBound int64) (string, error) {
	if s == "" || len(s) > 32 || hasControlChars(s) || strings.TrimSpace(s) != s {
		return "", fmt.Errorf("invalid range string")
	}
	if aStr, bStr, hasDash := strings.Cut(s, "-"); hasDash {
		if strings.Contains(bStr, "-") {
			return "", fmt.Errorf("malformed range")
		}
		a, err := parseCanonicalNonNegInt(aStr, minBound, maxBound)
		if err != nil {
			return "", err
		}
		b, err := parseCanonicalNonNegInt(bStr, minBound, maxBound)
		if err != nil {
			return "", err
		}
		if a > b {
			return "", fmt.Errorf("inverted range")
		}
		return fmt.Sprintf("%d-%d", a, b), nil
	}
	n, err := parseCanonicalNonNegInt(s, minBound, maxBound)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n, 10), nil
}

func parseXHTTPIntJSON(raw json.RawMessage, minBound, maxBound int64) (int64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0, fmt.Errorf("empty integer")
	}
	return parseCanonicalNonNegInt(string(raw), minBound, maxBound)
}

func parseCanonicalNonNegInt(s string, minBound, maxBound int64) (int64, error) {
	if s == "" || len(s) > 12 || !isAllDigits(s) {
		return 0, fmt.Errorf("invalid integer")
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("leading zero in integer")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < minBound || n > maxBound {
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

func validateXHTTPExtraSpec(ex *xhttpExtraSpec) (*xhttpExtraSpec, error) {
	if ex == nil {
		return nil, nil
	}
	out := *ex
	if out.XPaddingBytes != "" {
		v, err := validateXHTTPRangeString(out.XPaddingBytes, 0, maxXHTTPPaddingBytes)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid xPaddingBytes", ErrInvalidConfig)
		}
		out.XPaddingBytes = v
	}
	if out.ScMaxEachPostBytes != "" {
		v, err := validateXHTTPRangeString(out.ScMaxEachPostBytes, 0, maxXHTTPScMaxEachPostBytes)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid scMaxEachPostBytes", ErrInvalidConfig)
		}
		out.ScMaxEachPostBytes = v
	}
	if out.ScMinPostsIntervalMs != "" {
		v, err := validateXHTTPRangeString(out.ScMinPostsIntervalMs, 0, maxXHTTPScMinPostsInterval)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid scMinPostsIntervalMs", ErrInvalidConfig)
		}
		out.ScMinPostsIntervalMs = v
	}
	if out.ScMaxBufferedPosts < 0 || out.ScMaxBufferedPosts > maxXHTTPScMaxBufferedPosts {
		return nil, fmt.Errorf("%w: invalid scMaxBufferedPosts", ErrInvalidConfig)
	}
	if out.XMux != nil {
		xm := *out.XMux
		if xm.MaxConcurrency != "" {
			v, err := validateXHTTPRangeString(xm.MaxConcurrency, 0, maxXHTTPXMuxMaxConcurrency)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.maxConcurrency", ErrInvalidConfig)
			}
			xm.MaxConcurrency = v
		}
		if xm.MaxConnections != "" {
			v, err := validateXHTTPRangeString(xm.MaxConnections, 0, maxXHTTPXMuxMaxConnections)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.maxConnections", ErrInvalidConfig)
			}
			xm.MaxConnections = v
		}
		if xm.CMaxReuseTimes != "" {
			v, err := validateXHTTPRangeString(xm.CMaxReuseTimes, 0, maxXHTTPXMuxCMaxReuseTimes)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.cMaxReuseTimes", ErrInvalidConfig)
			}
			xm.CMaxReuseTimes = v
		}
		if xm.HMaxRequestTimes != "" {
			v, err := validateXHTTPRangeString(xm.HMaxRequestTimes, 0, maxXHTTPXMuxHMaxRequestTime)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hMaxRequestTimes", ErrInvalidConfig)
			}
			xm.HMaxRequestTimes = v
		}
		if xm.HMaxReusableSecs != "" {
			v, err := validateXHTTPRangeString(xm.HMaxReusableSecs, 0, maxXHTTPXMuxHMaxReusableSec)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid xmux.hMaxReusableSecs", ErrInvalidConfig)
			}
			xm.HMaxReusableSecs = v
		}
		if xm.HKeepAlivePeriod < 0 || xm.HKeepAlivePeriod > maxXHTTPXMuxHKeepAliveSec {
			return nil, fmt.Errorf("%w: invalid xmux.hKeepAlivePeriod", ErrInvalidConfig)
		}
		if isEmptyXHTTPXMux(&xm) {
			out.XMux = nil
		} else {
			out.XMux = &xm
		}
	}
	if isEmptyXHTTPExtra(&out) {
		return nil, nil
	}
	return &out, nil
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

type vmessPayload struct {
	V           flexString `json:"v"`
	PS          string     `json:"ps"`
	Add         string     `json:"add"`
	Port        flexInt    `json:"port"`
	ID          string     `json:"id"`
	Aid         flexInt    `json:"aid"`
	Scy         string     `json:"scy"`
	Net         string     `json:"net"`
	Type        string     `json:"type"`
	Host        string     `json:"host"`
	Path        string     `json:"path"`
	TLS         string     `json:"tls"`
	SNI         string     `json:"sni"`
	FP          string     `json:"fp"`
	ALPN        string     `json:"alpn"`
	ServiceName string     `json:"serviceName"`
	Mode        string     `json:"mode"`
}

func parseVMess(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	encoded := raw[len("vmess://"):]
	if encoded == "" || strings.ContainsAny(encoded, "#?@ ") {
		return nil, fmt.Errorf("%w: malformed vmess URI", ErrInvalidConfig)
	}
	payloadBytes, err := decodeFlexibleBase64(encoded)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid vmess base64 payload", ErrInvalidConfig)
	}
	if len(payloadBytes) == 0 || len(payloadBytes) > MaxVMessPayloadBytes {
		return nil, fmt.Errorf("%w: vmess payload size out of bounds", ErrInvalidConfig)
	}
	if bytes.IndexByte(payloadBytes, 0) >= 0 {
		return nil, fmt.Errorf("%w: vmess payload contains NUL byte", ErrInvalidConfig)
	}

	if err := checkJSONForNestedProxy(payloadBytes); err != nil {
		return nil, err
	}

	var p vmessPayload
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("%w: malformed vmess JSON payload", ErrInvalidConfig)
	}
	if err := ensureJSONEOF(dec); err != nil {
		return nil, fmt.Errorf("%w: trailing data in vmess JSON payload", ErrInvalidConfig)
	}

	if v := strings.TrimSpace(string(p.V)); v != "" && v != "2" {
		return nil, fmt.Errorf("%w: unsupported vmess version", ErrInvalidConfig)
	}

	host, err := validateTargetHost(p.Add, opts)
	if err != nil {
		return nil, err
	}
	if !p.Port.Set {
		return nil, fmt.Errorf("%w: missing vmess port", ErrInvalidPort)
	}
	if err := validatePortInt(p.Port.Value); err != nil {
		return nil, err
	}
	uuid, err := validateUUID(strings.TrimSpace(p.ID))
	if err != nil {
		return nil, err
	}

	aid := 0
	if p.Aid.Set {
		if p.Aid.Value < 0 || p.Aid.Value > 65535 {
			return nil, fmt.Errorf("%w: invalid vmess alterId", ErrInvalidConfig)
		}
		aid = p.Aid.Value
	}

	scy := strings.ToLower(strings.TrimSpace(p.Scy))
	if scy == "" {
		scy = "auto"
	}
	switch scy {
	case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
	default:
		return nil, fmt.Errorf("%w: unsupported vmess cipher", ErrInvalidConfig)
	}

	netType := strings.ToLower(strings.TrimSpace(p.Net))
	if netType == "" {
		netType = "tcp"
	}
	switch netType {
	case "tcp", "ws", "grpc", "xhttp":
	default:
		return nil, fmt.Errorf("%w: unsupported vmess transport", ErrInvalidConfig)
	}

	headerType := strings.ToLower(strings.TrimSpace(p.Type))
	if headerType != "" && headerType != "none" {
		if !(netType == "grpc" && (headerType == "gun" || headerType == "multi")) {
			return nil, fmt.Errorf("%w: unsupported vmess header type", ErrInvalidConfig)
		}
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

func parseTrojan(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	u, err := parseSafeURL(raw)
	if err != nil {
		return nil, err
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("%w: unexpected URI path in trojan URI", ErrInvalidConfig)
	}
	if u.User == nil {
		return nil, fmt.Errorf("%w: missing trojan password", ErrInvalidCredentials)
	}
	if _, hasPass := u.User.Password(); hasPass {
		return nil, fmt.Errorf("%w: malformed trojan userinfo", ErrInvalidCredentials)
	}
	password := u.User.Username()
	if password == "" || hasControlChars(password) {
		return nil, fmt.Errorf("%w: invalid trojan password", ErrInvalidCredentials)
	}

	host, err := validateTargetHost(u.Hostname(), opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(u.Port())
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
	for k := range q {
		if _, ok := allowedKeys[k]; !ok {
			if strings.EqualFold(k, "allowInsecure") || strings.EqualFold(k, "insecure") {
				if isTruthyFlag(q[k]) {
					return nil, fmt.Errorf("%w: insecure TLS bypass is forbidden", ErrInvalidConfig)
				}
				continue
			}
			return nil, fmt.Errorf("%w: unsupported query parameter", ErrInvalidConfig)
		}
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

func parseShadowsocks(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	rest := raw[len("ss://"):]
	if rest == "" {
		return nil, fmt.Errorf("%w: empty shadowsocks URI", ErrInvalidConfig)
	}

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
			return nil, err
		}
		if len(q) > 0 {
			return nil, fmt.Errorf("%w: unsupported shadowsocks query parameters", ErrInvalidConfig)
		}
	}

	// Strip optional trailing slash before query/fragment (e.g. ss://...@host:port/?...)
	rest = strings.TrimSuffix(rest, "/")
	if rest == "" {
		return nil, fmt.Errorf("%w: empty shadowsocks body", ErrInvalidConfig)
	}

	var method, password, hostPort string
	if atIdx := strings.LastIndexByte(rest, '@'); atIdx >= 0 {
		// SIP002: ss://<base64(method:password)>@host:port or SIP022 ss://<method>:<password>@host:port
		userPart := rest[:atIdx]
		hostPort = rest[atIdx+1:]
		if userPart == "" || hostPort == "" {
			return nil, fmt.Errorf("%w: incomplete shadowsocks URI", ErrInvalidCredentials)
		}
		unescUser, err := url.PathUnescape(userPart)
		if err != nil {
			return nil, fmt.Errorf("%w: malformed shadowsocks userinfo", ErrInvalidCredentials)
		}
		if m, p, hasColon := strings.Cut(unescUser, ":"); hasColon {
			if _, ok := allowedShadowsocksCiphers[strings.ToLower(m)]; ok {
				method, password = m, p
			} else {
				return nil, fmt.Errorf("%w: unsupported shadowsocks cipher", ErrInvalidConfig)
			}
		} else {
			decoded, err := decodeFlexibleBase64(unescUser)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid shadowsocks base64 userinfo", ErrInvalidCredentials)
			}
			var ok bool
			method, password, ok = strings.Cut(string(decoded), ":")
			if !ok {
				return nil, fmt.Errorf("%w: malformed shadowsocks credentials", ErrInvalidCredentials)
			}
		}
	} else {
		// Legacy format: ss://<base64(method:password@host:port)>
		decodedBytes, err := decodeFlexibleBase64(rest)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid legacy shadowsocks base64 payload", ErrInvalidConfig)
		}
		decoded := string(decodedBytes)
		if hasControlChars(decoded) {
			return nil, fmt.Errorf("%w: control characters in shadowsocks payload", ErrInvalidConfig)
		}
		lastAt := strings.LastIndexByte(decoded, '@')
		if lastAt <= 0 || lastAt == len(decoded)-1 {
			return nil, fmt.Errorf("%w: malformed legacy shadowsocks payload", ErrInvalidConfig)
		}
		credPart := decoded[:lastAt]
		hostPort = decoded[lastAt+1:]
		var ok bool
		method, password, ok = strings.Cut(credPart, ":")
		if !ok {
			return nil, fmt.Errorf("%w: malformed shadowsocks credentials", ErrInvalidCredentials)
		}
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

	var username, password string
	if u.User != nil {
		username = u.User.Username()
		pass, hasPass := u.User.Password()
		if username == "" || !hasPass || pass == "" || hasControlChars(username) || hasControlChars(pass) {
			return nil, fmt.Errorf("%w: socks credentials require non-empty user and password", ErrInvalidCredentials)
		}
		password = pass
	}

	host, err := validateTargetHost(u.Hostname(), opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(u.Port())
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

	q, err := parseURIQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}
	var stream *streamSpec
	if useTLS {
		for k := range q {
			if k != "sni" && k != "fp" {
				if strings.EqualFold(k, "allowInsecure") || strings.EqualFold(k, "insecure") {
					if isTruthyFlag(q[k]) {
						return nil, fmt.Errorf("%w: insecure TLS bypass is forbidden", ErrInvalidConfig)
					}
					continue
				}
				return nil, fmt.Errorf("%w: unsupported query parameter in https proxy URI", ErrInvalidConfig)
			}
		}
		sni, err := validateSNI(strings.TrimSpace(q["sni"]))
		if err != nil {
			return nil, err
		}
		fp, err := validateFingerprint(strings.TrimSpace(q["fp"]))
		if err != nil {
			return nil, err
		}
		stream = &streamSpec{
			Network:     "tcp",
			Security:    "tls",
			SNI:         sni,
			Fingerprint: fp,
		}
	} else if len(q) > 0 {
		return nil, fmt.Errorf("%w: unsupported query parameters in http proxy URI", ErrInvalidConfig)
	}

	var username, password string
	if u.User != nil {
		username = u.User.Username()
		pass, hasPass := u.User.Password()
		if username == "" || !hasPass || pass == "" || hasControlChars(username) || hasControlChars(pass) {
			return nil, fmt.Errorf("%w: http proxy credentials require non-empty user and password", ErrInvalidCredentials)
		}
		password = pass
	}

	host, err := validateTargetHost(u.Hostname(), opts)
	if err != nil {
		return nil, err
	}
	port, err := validatePortString(u.Port())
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

func parseWireGuardINI(raw string, opts ValidateOptions) (*ParsedUpstream, error) {
	section := ""
	seenInterface := false
	seenPeer := false

	seenIfKeys := map[string]bool{}
	seenPeerKeys := map[string]bool{}

	var (
		privateKey   string
		addresses    []string
		mtu          = DefaultWireGuardMTU
		reserved     []int
		publicKey    string
		presharedKey string
		endpoint     string
		allowedIPs   []string
		keepAlive    int
	)

	lines := strings.Split(raw, "\n")
	for lineNo, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if hasControlChars(line) {
			return nil, fmt.Errorf("%w: control characters on WireGuard line %d", ErrInvalidConfig, lineNo+1)
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			secName := strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if isNestedProxyKey(secName) {
				return nil, fmt.Errorf("%w: forbidden WireGuard section", ErrNestedProxyChain)
			}
			switch secName {
			case "interface":
				if seenInterface {
					return nil, fmt.Errorf("%w: duplicate [Interface] section", ErrInvalidConfig)
				}
				seenInterface = true
				section = "interface"
			case "peer":
				if seenPeer {
					return nil, fmt.Errorf("%w: multiple [Peer] sections are not supported", ErrInvalidConfig)
				}
				seenPeer = true
				section = "peer"
			default:
				return nil, fmt.Errorf("%w: unsupported WireGuard section", ErrInvalidConfig)
			}
			continue
		}

		if section == "" {
			return nil, fmt.Errorf("%w: WireGuard key outside section on line %d", ErrInvalidConfig, lineNo+1)
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%w: malformed WireGuard line %d", ErrInvalidConfig, lineNo+1)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key == "" || val == "" {
			return nil, fmt.Errorf("%w: empty WireGuard key or value on line %d", ErrInvalidConfig, lineNo+1)
		}
		if isNestedProxyKey(key) {
			return nil, fmt.Errorf("%w: forbidden WireGuard field %q", ErrNestedProxyChain, key)
		}

		lkey := strings.ToLower(key)
		switch section {
		case "interface":
			switch lkey {
			case "privatekey":
				if seenIfKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate PrivateKey", ErrInvalidConfig)
				}
				seenIfKeys[lkey] = true
				k, err := validateWireGuardKey(val, "PrivateKey")
				if err != nil {
					return nil, err
				}
				privateKey = k
			case "address":
				parsed, err := parseWireGuardAddresses(val)
				if err != nil {
					return nil, err
				}
				addresses = append(addresses, parsed...)
			case "mtu":
				if seenIfKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate MTU", ErrInvalidConfig)
				}
				seenIfKeys[lkey] = true
				if !isAllDigits(val) {
					return nil, fmt.Errorf("%w: invalid WireGuard MTU", ErrInvalidConfig)
				}
				m, err := strconv.Atoi(val)
				if err != nil || m < MinWireGuardMTU || m > MaxWireGuardMTU {
					return nil, fmt.Errorf("%w: WireGuard MTU out of range %d..%d", ErrInvalidConfig, MinWireGuardMTU, MaxWireGuardMTU)
				}
				mtu = m
			case "reserved":
				if seenIfKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate Reserved", ErrInvalidConfig)
				}
				seenIfKeys[lkey] = true
				r, err := parseWireGuardReserved(val)
				if err != nil {
					return nil, err
				}
				reserved = r
			case "dns":
				// Accept standard WireGuard DNS entries after validating syntax; ignored in Xray outbound.
				if err := validateWireGuardDNS(val); err != nil {
					return nil, err
				}
			default:
				return nil, fmt.Errorf("%w: unsupported WireGuard [Interface] key", ErrInvalidConfig)
			}

		case "peer":
			switch lkey {
			case "publickey":
				if seenPeerKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate PublicKey", ErrInvalidConfig)
				}
				seenPeerKeys[lkey] = true
				k, err := validateWireGuardKey(val, "PublicKey")
				if err != nil {
					return nil, err
				}
				publicKey = k
			case "presharedkey":
				if seenPeerKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate PresharedKey", ErrInvalidConfig)
				}
				seenPeerKeys[lkey] = true
				k, err := validateWireGuardKey(val, "PresharedKey")
				if err != nil {
					return nil, err
				}
				presharedKey = k
			case "endpoint":
				if seenPeerKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate Endpoint", ErrInvalidConfig)
				}
				seenPeerKeys[lkey] = true
				endpoint = val
			case "allowedips":
				parsed, err := parseWireGuardAllowedIPs(val)
				if err != nil {
					return nil, err
				}
				allowedIPs = append(allowedIPs, parsed...)
			case "persistentkeepalive":
				if seenPeerKeys[lkey] {
					return nil, fmt.Errorf("%w: duplicate PersistentKeepalive", ErrInvalidConfig)
				}
				seenPeerKeys[lkey] = true
				if !isAllDigits(val) {
					return nil, fmt.Errorf("%w: invalid PersistentKeepalive", ErrInvalidConfig)
				}
				ka, err := strconv.Atoi(val)
				if err != nil || ka < 0 || ka > 65535 {
					return nil, fmt.Errorf("%w: PersistentKeepalive out of range", ErrInvalidConfig)
				}
				keepAlive = ka
			default:
				return nil, fmt.Errorf("%w: unsupported WireGuard [Peer] key", ErrInvalidConfig)
			}
		}
	}

	if !seenInterface || !seenPeer {
		return nil, fmt.Errorf("%w: WireGuard config requires [Interface] and [Peer]", ErrInvalidConfig)
	}
	if privateKey == "" {
		return nil, fmt.Errorf("%w: missing WireGuard PrivateKey", ErrInvalidCredentials)
	}
	if publicKey == "" {
		return nil, fmt.Errorf("%w: missing WireGuard PublicKey", ErrInvalidCredentials)
	}
	if privateKey == publicKey {
		return nil, fmt.Errorf("%w: WireGuard PrivateKey and PublicKey must differ", ErrInvalidCredentials)
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("%w: missing WireGuard Address", ErrInvalidConfig)
	}
	if endpoint == "" {
		return nil, fmt.Errorf("%w: missing WireGuard Endpoint", ErrInvalidConfig)
	}

	rawHost, rawPort, err := net.SplitHostPort(endpoint)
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

	if len(allowedIPs) == 0 {
		allowedIPs = []string{"0.0.0.0/0", "::/0"}
	}

	spec := &normalizedSpec{
		Version:  normalizedSpecVersion,
		Protocol: ProtocolWireGuard,
		Host:     host,
		Port:     port,
		WireGuard: &wireGuardSpec{
			PrivateKey:   privateKey,
			PublicKey:    publicKey,
			PresharedKey: presharedKey,
			Addresses:    addresses,
			AllowedIPs:   allowedIPs,
			MTU:          mtu,
			Reserved:     reserved,
			KeepAlive:    keepAlive,
		},
	}
	return finalizeSpec(spec, "", opts)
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
	if err := dec.Decode(&v); err != nil {
		// Let typed decoder report malformed JSON without leaking input.
		return nil
	}
	return walkJSONForNestedProxy(v, 0)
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

func isTruthyFlag(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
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

	var summary Summary
	summary.Protocol = spec.Protocol
	summary.Host = spec.Host
	summary.Port = spec.Port

	switch spec.Protocol {
	case ProtocolVLESS:
		if spec.VLESS == nil {
			return nil, fmt.Errorf("%w: missing vless settings", ErrInvalidConfig)
		}
		uuid, err := validateUUID(spec.VLESS.UUID)
		if err != nil {
			return nil, err
		}
		spec.VLESS.UUID = uuid
		if err := validateNormalizedStream(&spec.VLESS.Stream, true); err != nil {
			return nil, err
		}
		if spec.VLESS.Flow != "" {
			if spec.VLESS.Flow != "xtls-rprx-vision" && spec.VLESS.Flow != "xtls-rprx-vision-udp443" {
				return nil, fmt.Errorf("%w: unsupported VLESS flow", ErrInvalidConfig)
			}
			if spec.VLESS.Stream.Network != "tcp" || (spec.VLESS.Stream.Security != "tls" && spec.VLESS.Stream.Security != "reality") {
				return nil, fmt.Errorf("%w: invalid VLESS flow transport/security", ErrInvalidConfig)
			}
		}
		summary.Transport = spec.VLESS.Stream.Network
		summary.Security = spec.VLESS.Stream.Security
		summary.SNI = spec.VLESS.Stream.SNI

	case ProtocolVMess:
		if spec.VMess == nil {
			return nil, fmt.Errorf("%w: missing vmess settings", ErrInvalidConfig)
		}
		uuid, err := validateUUID(spec.VMess.UUID)
		if err != nil {
			return nil, err
		}
		spec.VMess.UUID = uuid
		if spec.VMess.AlterID < 0 || spec.VMess.AlterID > 65535 {
			return nil, fmt.Errorf("%w: invalid vmess alterId", ErrInvalidConfig)
		}
		switch spec.VMess.Security {
		case "auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero":
		default:
			return nil, fmt.Errorf("%w: unsupported vmess cipher", ErrInvalidConfig)
		}
		if err := validateNormalizedStream(&spec.VMess.Stream, false); err != nil {
			return nil, err
		}
		summary.Transport = spec.VMess.Stream.Network
		summary.Security = spec.VMess.Stream.Security
		summary.SNI = spec.VMess.Stream.SNI

	case ProtocolTrojan:
		if spec.Trojan == nil || spec.Trojan.Password == "" || hasControlChars(spec.Trojan.Password) {
			return nil, fmt.Errorf("%w: missing trojan credentials", ErrInvalidCredentials)
		}
		if err := validateNormalizedStream(&spec.Trojan.Stream, true); err != nil {
			return nil, err
		}
		summary.Transport = spec.Trojan.Stream.Network
		summary.Security = spec.Trojan.Stream.Security
		summary.SNI = spec.Trojan.Stream.SNI

	case ProtocolShadowsocks:
		if spec.SS == nil {
			return nil, fmt.Errorf("%w: missing shadowsocks settings", ErrInvalidConfig)
		}
		if _, ok := allowedShadowsocksCiphers[spec.SS.Method]; !ok {
			return nil, fmt.Errorf("%w: unsupported shadowsocks cipher", ErrInvalidConfig)
		}
		if spec.SS.Password == "" || hasControlChars(spec.SS.Password) {
			return nil, fmt.Errorf("%w: missing shadowsocks password", ErrInvalidCredentials)
		}
		summary.Transport = "tcp"
		summary.Security = spec.SS.Method

	case ProtocolSOCKS:
		if spec.SOCKS == nil {
			return nil, fmt.Errorf("%w: missing socks settings", ErrInvalidConfig)
		}
		if (spec.SOCKS.Username == "") != (spec.SOCKS.Password == "") {
			return nil, fmt.Errorf("%w: incomplete socks credentials", ErrInvalidCredentials)
		}
		if hasControlChars(spec.SOCKS.Username) || hasControlChars(spec.SOCKS.Password) {
			return nil, fmt.Errorf("%w: invalid socks credentials", ErrInvalidCredentials)
		}
		summary.Transport = "tcp"
		summary.Security = "none"

	case ProtocolHTTP:
		if spec.HTTP == nil {
			return nil, fmt.Errorf("%w: missing http settings", ErrInvalidConfig)
		}
		if (spec.HTTP.Username == "") != (spec.HTTP.Password == "") {
			return nil, fmt.Errorf("%w: incomplete http credentials", ErrInvalidCredentials)
		}
		if hasControlChars(spec.HTTP.Username) || hasControlChars(spec.HTTP.Password) {
			return nil, fmt.Errorf("%w: invalid http credentials", ErrInvalidCredentials)
		}
		summary.Transport = "tcp"
		if spec.HTTP.TLS {
			summary.Security = "tls"
			if spec.HTTP.Stream != nil {
				if err := validateNormalizedStream(spec.HTTP.Stream, false); err != nil {
					return nil, err
				}
				summary.SNI = spec.HTTP.Stream.SNI
			}
		} else {
			summary.Security = "none"
		}

	case ProtocolWireGuard:
		if spec.WireGuard == nil {
			return nil, fmt.Errorf("%w: missing wireguard settings", ErrInvalidConfig)
		}
		priv, err := validateWireGuardKey(spec.WireGuard.PrivateKey, "PrivateKey")
		if err != nil {
			return nil, err
		}
		pub, err := validateWireGuardKey(spec.WireGuard.PublicKey, "PublicKey")
		if err != nil {
			return nil, err
		}
		if priv == pub {
			return nil, fmt.Errorf("%w: WireGuard PrivateKey and PublicKey must differ", ErrInvalidCredentials)
		}
		spec.WireGuard.PrivateKey = priv
		spec.WireGuard.PublicKey = pub
		if spec.WireGuard.PresharedKey != "" {
			psk, err := validateWireGuardKey(spec.WireGuard.PresharedKey, "PresharedKey")
			if err != nil {
				return nil, err
			}
			spec.WireGuard.PresharedKey = psk
		}
		if len(spec.WireGuard.Addresses) == 0 {
			return nil, fmt.Errorf("%w: missing WireGuard addresses", ErrInvalidConfig)
		}
		for _, a := range spec.WireGuard.Addresses {
			pfx, err := netip.ParsePrefix(a)
			if err != nil || pfx.Addr().Zone() != "" || pfx.Addr().IsUnspecified() || pfx.Addr().IsLoopback() || pfx.Addr().IsMulticast() {
				return nil, fmt.Errorf("%w: invalid WireGuard address", ErrInvalidConfig)
			}
		}
		if len(spec.WireGuard.AllowedIPs) == 0 {
			spec.WireGuard.AllowedIPs = []string{"0.0.0.0/0", "::/0"}
		}
		for _, a := range spec.WireGuard.AllowedIPs {
			if pfx, err := netip.ParsePrefix(a); err != nil || pfx.Addr().Zone() != "" {
				return nil, fmt.Errorf("%w: invalid WireGuard allowedIPs", ErrInvalidConfig)
			}
		}
		if spec.WireGuard.MTU < MinWireGuardMTU || spec.WireGuard.MTU > MaxWireGuardMTU {
			return nil, fmt.Errorf("%w: WireGuard MTU out of range", ErrInvalidConfig)
		}
		if len(spec.WireGuard.Reserved) != 0 && len(spec.WireGuard.Reserved) != 3 {
			return nil, fmt.Errorf("%w: invalid WireGuard reserved bytes", ErrInvalidConfig)
		}
		for _, b := range spec.WireGuard.Reserved {
			if b < 0 || b > 255 {
				return nil, fmt.Errorf("%w: WireGuard reserved byte out of range", ErrInvalidConfig)
			}
		}
		if spec.WireGuard.KeepAlive < 0 || spec.WireGuard.KeepAlive > 65535 {
			return nil, fmt.Errorf("%w: WireGuard keepAlive out of range", ErrInvalidConfig)
		}
		summary.Transport = "udp"
		summary.Security = "wireguard"

	default:
		return nil, fmt.Errorf("%w: unknown protocol", ErrUnsupportedProtocol)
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
	if len(s.ALPN) > 8 {
		return fmt.Errorf("%w: too many ALPN values", ErrInvalidConfig)
	}
	for _, a := range s.ALPN {
		if a == "" || len(a) > 32 || hasControlChars(a) {
			return fmt.Errorf("%w: invalid ALPN value", ErrInvalidConfig)
		}
	}
	if s.Security == "none" && (s.SNI != "" || s.Fingerprint != "" || len(s.ALPN) > 0) {
		return fmt.Errorf("%w: TLS parameters require security=tls or reality", ErrInvalidConfig)
	}
	if s.Security == "reality" {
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
	} else if s.PublicKey != "" || s.ShortID != "" || s.SpiderX != "" {
		return fmt.Errorf("%w: reality parameters require security=reality", ErrInvalidConfig)
	}
	if s.Mode != "" {
		switch s.Network {
		case "xhttp":
			switch s.Mode {
			case "auto", "packet-up", "stream-up", "stream-one":
			default:
				return fmt.Errorf("%w: unsupported xhttp mode", ErrInvalidConfig)
			}
		case "grpc":
			switch s.Mode {
			case "gun", "multi":
			default:
				return fmt.Errorf("%w: unsupported grpc mode", ErrInvalidConfig)
			}
		default:
			return fmt.Errorf("%w: mode parameter is only valid for xhttp or grpc", ErrInvalidConfig)
		}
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
