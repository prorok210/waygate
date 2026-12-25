package sub

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderAllFormatsTLSCDNAndXHTTPSplitDownloadSettings(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	profile := &Profile{
		Username:     "cdn-user",
		VLESSUUID:    "11111111-2222-4333-8444-555555555555",
		Status:       StatusActive,
		ProfileTitle: "Waygate CDN",
		Endpoints: []Endpoint{
			{
				Protocol:      ProtocolVLESS,
				Label:         "CDN XHTTP Split",
				Host:          "203.0.113.50",
				Port:          443,
				Security:      SecurityTLS,
				SNI:           "origin.example.com",
				ALPN:          []string{"h2", "http/1.1"},
				Fingerprint:   "firefox",
				Transport:     TransportXHTTP,
				HTTPHost:      "origin.example.com",
				XHTTPPath:     "/up",
				XHTTPMode:     "packet-up",
				XPaddingBytes: "100-1000",
				XHTTPExtra: &XHTTPExtra{
					DownloadSettings: map[string]any{
						"address":  "dl-cdn.example.com",
						"port":     443,
						"network":  "xhttp",
						"security": "tls",
						"tlsSettings": map[string]any{
							"serverName":  "dl.example.com",
							"fingerprint": "firefox",
							"alpn":        []string{"h2", "http/1.1"},
						},
						"xhttpSettings": map[string]any{
							"host": "dl.example.com",
							"path": "/dl",
							"mode": "auto",
						},
					},
				},
			},
			{
				Protocol:    ProtocolVLESS,
				Label:       "TLS Vision",
				Host:        "vision.example.com",
				Port:        443,
				Security:    SecurityTLS,
				SNI:         "vision.example.com",
				ALPN:        []string{"h2"},
				Fingerprint: "firefox",
				Transport:   TransportVision,
			},
		},
	}

	// 1. VLESS URIs
	uris, err := BuildVLESSURIsAt(profile, now)
	require.NoError(t, err)
	require.Len(t, uris, 2)

	u0, err := url.Parse(uris[0])
	require.NoError(t, err)
	q0 := u0.Query()
	assert.Equal(t, "tls", q0.Get("security"))
	assert.Equal(t, "origin.example.com", q0.Get("sni"))
	assert.Equal(t, "origin.example.com", q0.Get("host"))
	assert.Equal(t, "h2,http/1.1", q0.Get("alpn"))
	assert.Equal(t, "packet-up", q0.Get("mode"))
	assert.Empty(t, q0.Get("pbk"))

	var extra map[string]any
	require.NoError(t, json.Unmarshal([]byte(q0.Get("extra")), &extra))
	ds, ok := extra["downloadSettings"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "dl-cdn.example.com", ds["address"])

	u1, err := url.Parse(uris[1])
	require.NoError(t, err)
	assert.Equal(t, "tls", u1.Query().Get("security"))
	assert.Equal(t, "xtls-rprx-vision", u1.Query().Get("flow"))

	// 2. Clash/Mihomo YAML (verifying []string alpn inside download-settings serializes cleanly).
	clashText, err := RenderClashAt(profile, now)
	require.NoError(t, err)
	assert.Contains(t, clashText, `servername: "origin.example.com"`)
	assert.Contains(t, clashText, "download-settings:")
	assert.Contains(t, clashText, `address: "dl-cdn.example.com"`)
	assert.Contains(t, clashText, `- "h2"`)
	assert.Contains(t, clashText, `- "http/1.1"`)
	assert.NotContains(t, clashText, "reality-opts:")

	// 3. Sing-box JSON (XHTTP endpoint filtered out; TLS Vision + ALPN preserved cleanly).
	sbBytes, err := RenderSingBoxAt(profile, now)
	require.NoError(t, err)
	var sbDoc map[string]any
	require.NoError(t, json.Unmarshal(sbBytes, &sbDoc))
	assert.NotContains(t, string(sbBytes), `"origin.example.com"`)
	assert.Contains(t, string(sbBytes), `"server_name": "vision.example.com"`)
	assert.Contains(t, string(sbBytes), `"alpn"`)

	// 4. Xray JSON client config (tlsSettings + xhttpSettings.extra.downloadSettings).
	xrayBytes, err := RenderXrayJSONAt(profile, now)
	require.NoError(t, err)
	var xrayDoc map[string]any
	require.NoError(t, json.Unmarshal(xrayBytes, &xrayDoc))
	assert.Contains(t, string(xrayBytes), `"downloadSettings"`)
	assert.Contains(t, string(xrayBytes), `"dl-cdn.example.com"`)
	assert.Contains(t, string(xrayBytes), `"tlsSettings"`)
}
