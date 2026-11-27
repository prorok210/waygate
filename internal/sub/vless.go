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
// of VLESS + XHTTP + REALITY URIs for an active profile at time.Now().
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

// BuildVLESSURI builds a single VLESS + XHTTP + REALITY URI.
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
	return buildNormalizedVLESSURI(uuid, ne)
}

func buildNormalizedVLESSURI(vlessUUID string, ep normalizedEndpoint) (string, error) {
	hostPort := net.JoinHostPort(ep.host, strconv.Itoa(ep.port))

	var b strings.Builder
	b.Grow(256)
	b.WriteString("vless://")
	b.WriteString(vlessUUID)
	b.WriteByte('@')
	b.WriteString(hostPort)
	b.WriteString("?encryption=none")
	if ep.transport == TransportTCP {
		b.WriteString("&flow=")
		b.WriteString(url.QueryEscape(ep.flow))
	}
	b.WriteString("&security=reality")
	b.WriteString("&sni=")
	b.WriteString(url.QueryEscape(ep.sni))
	b.WriteString("&fp=")
	b.WriteString(url.QueryEscape(ep.fingerprint))
	b.WriteString("&pbk=")
	b.WriteString(url.QueryEscape(ep.publicKey))
	b.WriteString("&sid=")
	b.WriteString(url.QueryEscape(ep.shortID))
	if ep.transport == TransportTCP {
		b.WriteString("&type=tcp")
	} else {
		extraBytes, err := json.Marshal(vlessXHTTPExtra{XPaddingBytes: ep.xPaddingBytes})
		if err != nil {
			return "", err
		}
		b.WriteString("&type=xhttp")
		b.WriteString("&mode=")
		b.WriteString(url.QueryEscape(ep.xhttpMode))
		b.WriteString("&path=")
		b.WriteString(url.QueryEscape(ep.xhttpPath))
		b.WriteString("&extra=")
		b.WriteString(url.QueryEscape(string(extraBytes)))
	}
	b.WriteByte('#')
	b.WriteString(url.PathEscape(ep.label))
	return b.String(), nil
}
