package sub

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type vlessXHTTPExtra struct {
	XPaddingBytes string `json:"xPaddingBytes"`
}

// RenderVLESS renders a base64-encoded (standard encoding) newline-separated list
// of VLESS URIs for an active profile at time.Now().
func RenderVLESS(p *Profile) (string, error) {
	return RenderVLESSAt(p, time.Now())
}

// RenderVLESSAt renders the VLESS subscription format evaluated at time now.
func RenderVLESSAt(p *Profile, now time.Time) (string, error) {
	uris, err := BuildVLESSURIsAt(p, now)
	if err != nil {
		return "", err
	}
	joined := strings.Join(uris, "\n")
	return base64.StdEncoding.EncodeToString([]byte(joined)), nil
}

// BuildVLESSURIsAt builds the list of VLESS URIs for an active profile at time now.
func BuildVLESSURIsAt(p *Profile, now time.Time) ([]string, error) {
	eps, err := normalizeProfileEndpoints(p, now)
	if err != nil {
		return nil, err
	}
	uris := make([]string, 0, len(eps))
	for _, ep := range eps {
		uuid := ep.clientUUID
		if uuid == "" {
			uuid = p.VLESSUUID
		}
		uri, err := buildNormalizedVLESSURI(uuid, ep)
		if err != nil {
			return nil, err
		}
		uris = append(uris, uri)
	}
	return uris, nil
}

// BuildVLESSURI builds a single VLESS URI.
func BuildVLESSURI(vlessUUID string, ep Endpoint) (string, error) {
	if vlessUUID != "" && !isValidUUID(vlessUUID) {
		return "", ErrInvalidProfile
	}
	ne, err := normalizeEndpoint(ep, 0)
	if err != nil {
		return "", err
	}
	uuid := ne.clientUUID
	if uuid == "" {
		if !isValidUUID(vlessUUID) {
			return "", ErrInvalidProfile
		}
		uuid = vlessUUID
	}
	if ne.password == "" {
		ne.password = uuid
	}
	return buildNormalizedVLESSURI(uuid, ne)
}

func buildNormalizedVLESSURI(vlessUUID string, ep normalizedEndpoint) (string, error) {
	switch ep.protocol {
	case ProtocolHysteria2:
		return buildHysteria2URI(vlessUUID, ep), nil
	case ProtocolTUIC:
		return buildTUICURI(vlessUUID, ep), nil
	case ProtocolAnyTLS:
		return buildAnyTLSURI(vlessUUID, ep), nil
	}
	hostPort := net.JoinHostPort(ep.host, strconv.Itoa(ep.port))

	var b strings.Builder
	b.Grow(256)
	b.WriteString("vless://")
	b.WriteString(vlessUUID)
	b.WriteByte('@')
	b.WriteString(hostPort)
	b.WriteString("?encryption=")
	b.WriteString(url.QueryEscape(ep.encryption))
	if ep.flow != "" && (ep.transport == TransportTCP || ep.security != SecurityNone) {
		b.WriteString("&flow=")
		b.WriteString(url.QueryEscape(ep.flow))
	}
	writeVLESSQuerySecurity(&b, ep)
	if err := writeVLESSQueryTransport(&b, ep); err != nil {
		return "", err
	}
	b.WriteByte('#')
	b.WriteString(url.PathEscape(ep.label))
	return b.String(), nil
}

func buildHysteria2URI(fallbackSecret string, ep normalizedEndpoint) string {
	secret := ep.password
	if secret == "" {
		secret = fallbackSecret
	}
	hostPort := net.JoinHostPort(ep.host, strconv.Itoa(ep.port))
	q := url.Values{}
	if ep.sni != "" {
		q.Set("sni", ep.sni)
	}
	if len(ep.alpn) > 0 {
		q.Set("alpn", strings.Join(ep.alpn, ","))
	}
	if ep.tlsInsecure {
		q.Set("insecure", "1")
	}
	if ep.obfs == "salamander" && ep.obfsPassword != "" {
		q.Set("obfs", "salamander")
		q.Set("obfs-password", ep.obfsPassword)
	}
	if ep.portHopping != "" {
		q.Set("mport", ep.portHopping)
	}
	var b strings.Builder
	b.WriteString("hysteria2://")
	b.WriteString(url.User(secret).String())
	b.WriteByte('@')
	b.WriteString(hostPort)
	if encoded := q.Encode(); encoded != "" {
		b.WriteByte('?')
		b.WriteString(encoded)
	}
	b.WriteByte('#')
	b.WriteString(url.PathEscape(ep.label))
	return b.String()
}

func buildTUICURI(vlessUUID string, ep normalizedEndpoint) string {
	secret := ep.password
	if secret == "" {
		secret = vlessUUID
	}
	hostPort := net.JoinHostPort(ep.host, strconv.Itoa(ep.port))
	q := url.Values{}
	if ep.sni != "" {
		q.Set("sni", ep.sni)
	}
	if len(ep.alpn) > 0 {
		q.Set("alpn", strings.Join(ep.alpn, ","))
	}
	if ep.congestionControl != "" {
		q.Set("congestion_control", ep.congestionControl)
	}
	if ep.udpRelayMode != "" {
		q.Set("udp_relay_mode", ep.udpRelayMode)
	}
	if ep.tlsInsecure {
		q.Set("allow_insecure", "1")
	}
	var b strings.Builder
	b.WriteString("tuic://")
	b.WriteString(url.UserPassword(vlessUUID, secret).String())
	b.WriteByte('@')
	b.WriteString(hostPort)
	if encoded := q.Encode(); encoded != "" {
		b.WriteByte('?')
		b.WriteString(encoded)
	}
	b.WriteByte('#')
	b.WriteString(url.PathEscape(ep.label))
	return b.String()
}

func buildAnyTLSURI(fallbackSecret string, ep normalizedEndpoint) string {
	secret := ep.password
	if secret == "" {
		secret = fallbackSecret
	}
	hostPort := net.JoinHostPort(ep.host, strconv.Itoa(ep.port))
	q := url.Values{}
	if ep.sni != "" {
		q.Set("sni", ep.sni)
	}
	if len(ep.alpn) > 0 {
		q.Set("alpn", strings.Join(ep.alpn, ","))
	}
	if ep.tlsInsecure {
		q.Set("insecure", "1")
	}
	if ep.supportsUTLS() && ep.fingerprint != "" {
		q.Set("fp", ep.fingerprint)
	}
	if ep.idleSessionCheckInterval != "" {
		q.Set("idle_session_check_interval", ep.idleSessionCheckInterval)
	}
	if ep.idleSessionTimeout != "" {
		q.Set("idle_session_timeout", ep.idleSessionTimeout)
	}
	if ep.minIdleSession > 0 {
		q.Set("min_idle_session", strconv.Itoa(ep.minIdleSession))
	}
	var b strings.Builder
	b.WriteString("anytls://")
	b.WriteString(url.User(secret).String())
	b.WriteByte('@')
	b.WriteString(hostPort)
	if encoded := q.Encode(); encoded != "" {
		b.WriteByte('?')
		b.WriteString(encoded)
	}
	b.WriteByte('#')
	b.WriteString(url.PathEscape(ep.label))
	return b.String()
}

func writeVLESSQuerySecurity(b *strings.Builder, ep normalizedEndpoint) {
	b.WriteString("&security=")
	b.WriteString(url.QueryEscape(ep.security))

	switch ep.security {
	case SecurityReality:
		b.WriteString("&sni=")
		b.WriteString(url.QueryEscape(ep.sni))
		b.WriteString("&fp=")
		b.WriteString(url.QueryEscape(ep.fingerprint))
		b.WriteString("&pbk=")
		b.WriteString(url.QueryEscape(ep.publicKey))
		b.WriteString("&sid=")
		b.WriteString(url.QueryEscape(ep.shortID))
		if ep.spiderX != "" {
			b.WriteString("&spx=")
			b.WriteString(url.QueryEscape(ep.spiderX))
		}
		if len(ep.alpn) > 0 {
			b.WriteString("&alpn=")
			b.WriteString(url.QueryEscape(strings.Join(ep.alpn, ",")))
		}
	case SecurityTLS:
		if ep.sni != "" {
			b.WriteString("&sni=")
			b.WriteString(url.QueryEscape(ep.sni))
		}
		if ep.fingerprint != "" {
			b.WriteString("&fp=")
			b.WriteString(url.QueryEscape(ep.fingerprint))
		}
		if len(ep.alpn) > 0 {
			b.WriteString("&alpn=")
			b.WriteString(url.QueryEscape(strings.Join(ep.alpn, ",")))
		}
	}
}

func writeVLESSQueryTransport(b *strings.Builder, ep normalizedEndpoint) error {
	switch ep.transport {
	case TransportTCP:
		b.WriteString("&type=tcp")
	case TransportWS, TransportHTTPUpgrade, TransportHTTP:
		b.WriteString("&type=")
		b.WriteString(ep.transport)
		if host := ep.effectiveHTTPHost(); host != "" {
			b.WriteString("&host=")
			b.WriteString(url.QueryEscape(host))
		}
		b.WriteString("&path=")
		b.WriteString(url.QueryEscape(ep.xhttpPath))
	case TransportGRPC:
		b.WriteString("&type=grpc")
		b.WriteString("&serviceName=")
		b.WriteString(url.QueryEscape(ep.effectiveGRPCServiceName()))
		if ep.rawXHTTPMode != "" {
			b.WriteString("&mode=")
			b.WriteString(url.QueryEscape(ep.rawXHTTPMode))
		}
		if ep.httpHost != "" {
			b.WriteString("&authority=")
			b.WriteString(url.QueryEscape(ep.httpHost))
		}
	default:
		extraBytes, err := marshalVLESSXHTTPExtra(ep)
		if err != nil {
			return err
		}
		b.WriteString("&type=xhttp")
		if host := ep.effectiveHTTPHost(); host != "" {
			b.WriteString("&host=")
			b.WriteString(url.QueryEscape(host))
		}
		b.WriteString("&mode=")
		b.WriteString(url.QueryEscape(ep.xhttpMode))
		b.WriteString("&path=")
		b.WriteString(url.QueryEscape(ep.xhttpPath))
		b.WriteString("&extra=")
		b.WriteString(url.QueryEscape(string(extraBytes)))
	}
	return nil
}

func marshalVLESSXHTTPExtra(ep normalizedEndpoint) ([]byte, error) {
	if ep.xmux == nil && ep.xhttpExtra == nil {
		return json.Marshal(vlessXHTTPExtra{XPaddingBytes: ep.xPaddingBytes})
	}
	extraMap := buildXHTTPExtraMap(ep)
	return json.Marshal(extraMap)
}

func buildXHTTPExtraMap(ep normalizedEndpoint) map[string]any {
	out := make(map[string]any)
	if ep.xhttpExtra != nil {
		for k, v := range ep.xhttpExtra.ExtraFields {
			out[k] = v
		}
	}
	if padding := ep.effectiveXPaddingBytes(); padding != "" {
		out["xPaddingBytes"] = padding
	}
	if xmux := ep.effectiveXMux(); xmux != nil && !isXMuxAllEmpty(xmux) {
		out["xmux"] = xmux
	}
	if ep.xhttpExtra != nil {
		if ep.xhttpExtra.NoGRPCHeader != nil {
			out["noGRPCHeader"] = *ep.xhttpExtra.NoGRPCHeader
		}
		if ep.xhttpExtra.SCMaxEachPostBytes != nil {
			out["scMaxEachPostBytes"] = ep.xhttpExtra.SCMaxEachPostBytes
		}
		if ep.xhttpExtra.SCMinPostsIntervalMs != nil {
			out["scMinPostsIntervalMs"] = ep.xhttpExtra.SCMinPostsIntervalMs
		}
		if len(ep.xhttpExtra.DownloadSettings) > 0 {
			out["downloadSettings"] = ep.xhttpExtra.DownloadSettings
		}
	}
	return out
}

func isXMuxAllEmpty(xmux *XHTTPXMux) bool {
	return xmux.MaxConcurrency == "" &&
		xmux.MaxConnections == "" &&
		xmux.CMaxReuseTimes == "" &&
		xmux.HMaxRequestTimes == "" &&
		xmux.HMaxReusableSecs == "" &&
		xmux.HKeepAlivePeriod == 0
}
