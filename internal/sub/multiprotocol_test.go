package sub

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func multiprotocolTestProfile() *Profile {
	return &Profile{
		Username:     "alice",
		ProfileTitle: "Waygate Multi",
		VLESSUUID:    "11111111-1111-4111-8111-111111111111",
		Status:       StatusActive,
		Endpoints: []Endpoint{
			{
				Protocol:     ProtocolHysteria2,
				Label:        "Hy2 Edge",
				Host:         "edge.example.com",
				Port:         8443,
				SNI:          "edge.example.com",
				Security:     SecurityTLS,
				TLSInsecure:  true,
				PortHopping:  "20000-20010",
				Obfs:         "salamander",
				ObfsPassword: "obfs-secret-value",
				UpMbps:       100,
				DownMbps:     200,
				ALPN:         []string{"h3"},
				Password:     "hy2-user-secret",
			},
			{
				Protocol:          ProtocolTUIC,
				Label:             "TUIC Edge",
				Host:              "198.51.100.10",
				Port:              9443,
				SNI:               "tuic.example.com",
				Security:          SecurityTLS,
				CongestionControl: "bbr",
				UDPRelayMode:      "native",
				ZeroRTTHandshake:  true,
				ALPN:              []string{"h3"},
				Password:          "tuic-user-secret",
			},
			{
				Protocol:                 ProtocolAnyTLS,
				Label:                    "AnyTLS Edge",
				Host:                     "2001:db8::10",
				Port:                     10443,
				SNI:                      "any.example.com",
				Security:                 SecurityTLS,
				Fingerprint:              "chrome",
				IdleSessionCheckInterval: "30s",
				IdleSessionTimeout:       "30s",
				MinIdleSession:           5,
				Password:                 "anytls-user-secret",
			},
			{
				Protocol:    ProtocolVLESS,
				Label:       "VLESS Reality",
				Host:        "203.0.113.20",
				Port:        443,
				SNI:         "cdn.example.com",
				Security:    SecurityReality,
				Transport:   TransportTCP,
				Flow:        "xtls-rprx-vision",
				PublicKey:   "pubKeyExampleValue1234567890",
				ShortID:     "abcd",
				Fingerprint: "firefox",
			},
		},
	}
}

func TestMultiprotocolURIAndBase64(t *testing.T) {
	p := multiprotocolTestProfile()
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	encoded, err := RenderVLESSAt(p, now)
	require.NoError(t, err)
	rawBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(rawBytes)), "\n")
	require.Len(t, lines, 4)

	hy2URL, err := url.Parse(lines[0])
	require.NoError(t, err)
	assert.Equal(t, "hysteria2", hy2URL.Scheme)
	assert.Equal(t, "hy2-user-secret", hy2URL.User.Username())
	assert.Equal(t, "edge.example.com:8443", hy2URL.Host)
	assert.Equal(t, "salamander", hy2URL.Query().Get("obfs"))
	assert.Equal(t, "obfs-secret-value", hy2URL.Query().Get("obfs-password"))
	assert.Equal(t, "20000-20010", hy2URL.Query().Get("mport"))
	assert.Equal(t, "1", hy2URL.Query().Get("insecure"))
	assert.Equal(t, "Hy2 Edge", hy2URL.Fragment)

	tuicURL, err := url.Parse(lines[1])
	require.NoError(t, err)
	assert.Equal(t, "tuic", tuicURL.Scheme)
	assert.Equal(t, p.VLESSUUID, tuicURL.User.Username())
	pw, hasPW := tuicURL.User.Password()
	assert.True(t, hasPW)
	assert.Equal(t, "tuic-user-secret", pw)
	assert.Equal(t, "bbr", tuicURL.Query().Get("congestion_control"))
	assert.Equal(t, "native", tuicURL.Query().Get("udp_relay_mode"))

	anyURL, err := url.Parse(lines[2])
	require.NoError(t, err)
	assert.Equal(t, "anytls", anyURL.Scheme)
	assert.Equal(t, "anytls-user-secret", anyURL.User.Username())
	assert.Equal(t, "[2001:db8::10]:10443", anyURL.Host)
	assert.Equal(t, "any.example.com", anyURL.Query().Get("sni"))

	assert.True(t, strings.HasPrefix(lines[3], "vless://"+p.VLESSUUID+"@203.0.113.20:443?"))
}

func TestMultiprotocolSingBoxRender(t *testing.T) {
	p := multiprotocolTestProfile()
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	out, err := RenderSingBoxAt(p, now)
	require.NoError(t, err)

	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(out, &doc))

	byTag := make(map[string]map[string]any)
	for _, ob := range doc.Outbounds {
		if tag, ok := ob["tag"].(string); ok {
			byTag[tag] = ob
		}
	}

	hy2 := byTag["Hy2 Edge"]
	require.NotNil(t, hy2)
	assert.Equal(t, "hysteria2", hy2["type"])
	assert.Equal(t, "hy2-user-secret", hy2["password"])
	assert.EqualValues(t, 100, hy2["up_mbps"])
	assert.EqualValues(t, 200, hy2["down_mbps"])
	assert.Equal(t, []any{"20000:20010"}, hy2["server_ports"])
	assert.Equal(t, map[string]any{"type": "salamander", "password": "obfs-secret-value"}, hy2["obfs"])
	hy2TLS, _ := hy2["tls"].(map[string]any)
	assert.Equal(t, true, hy2TLS["insecure"])

	tuic := byTag["TUIC Edge"]
	require.NotNil(t, tuic)
	assert.Equal(t, "tuic", tuic["type"])
	assert.Equal(t, p.VLESSUUID, tuic["uuid"])
	assert.Equal(t, "tuic-user-secret", tuic["password"])
	assert.Equal(t, "bbr", tuic["congestion_control"])
	assert.Equal(t, "native", tuic["udp_relay_mode"])
	assert.Equal(t, true, tuic["zero_rtt_handshake"])

	anytls := byTag["AnyTLS Edge"]
	require.NotNil(t, anytls)
	assert.Equal(t, "anytls", anytls["type"])
	assert.Equal(t, "anytls-user-secret", anytls["password"])
	assert.Equal(t, "30s", anytls["idle_session_check_interval"])
	assert.Equal(t, "30s", anytls["idle_session_timeout"])
	assert.EqualValues(t, 5, anytls["min_idle_session"])

	vless := byTag["VLESS Reality"]
	require.NotNil(t, vless)
	assert.Equal(t, "vless", vless["type"])
}

func TestMultiprotocolClashAndHTML(t *testing.T) {
	p := multiprotocolTestProfile()
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	clashYAML, err := RenderClashAt(p, now)
	require.NoError(t, err)
	assert.Contains(t, clashYAML, `type: "hysteria2"`)
	assert.Contains(t, clashYAML, `ports: "20000-20010"`)
	assert.Contains(t, clashYAML, `obfs: "salamander"`)
	assert.Contains(t, clashYAML, `obfs-password: "obfs-secret-value"`)
	assert.Contains(t, clashYAML, "skip-cert-verify: true")
	assert.Contains(t, clashYAML, `type: "tuic"`)
	assert.Contains(t, clashYAML, `congestion-controller: "bbr"`)
	assert.Contains(t, clashYAML, "reduce-rtt: true")
	assert.Contains(t, clashYAML, `type: "anytls"`)
	assert.Contains(t, clashYAML, "idle-session-check-interval: 30")
	assert.Contains(t, clashYAML, "min-idle-session: 5")
	assert.Contains(t, clashYAML, `type: "vless"`)

	htmlDoc, err := RenderHTMLAt(p, now)
	require.NoError(t, err)
	assert.Contains(t, htmlDoc, "HYSTERIA2")
	assert.Contains(t, htmlDoc, "TUIC")
	assert.Contains(t, htmlDoc, "ANYTLS")
	assert.NotContains(t, htmlDoc, `<span class="ep-badge"></span>`)
}

func TestFormatXraySkipsNonXrayWithWarningHeader(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	mixed := multiprotocolTestProfile()
	onlyNonXray := &Profile{
		Username:  "bob",
		VLESSUUID: "22222222-2222-4222-8222-222222222222",
		Status:    StatusActive,
		Endpoints: []Endpoint{
			mixed.Endpoints[0],
		},
	}

	mixedToken := "mixedToken0123456789abcdef012345"
	hy2Token := "hy2Token0123456789abcdef01234567"
	prov := &stubProvider{
		profiles: map[string]*Profile{
			mixedToken: mixed,
			hy2Token:   onlyNonXray,
		},
	}
	h, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/s/"+mixedToken+"?format=xray", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, WarningXrayUnsupportedProtocols, rec.Header().Get(HeaderFormatWarning))

	var mixedDoc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &mixedDoc))
	// Only VLESS + direct + block should be emitted.
	require.Len(t, mixedDoc.Outbounds, 3)
	assert.Equal(t, "vless", mixedDoc.Outbounds[0]["protocol"])

	// Non-Xray-only profile still succeeds with warning + direct fallback rather than failing the request.
	req2 := httptest.NewRequest(http.MethodGet, "/s/"+hy2Token+"?format=xray", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)
	assert.Equal(t, WarningXrayUnsupportedProtocols, rec2.Header().Get(HeaderFormatWarning))

	var onlyDoc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &onlyDoc))
	require.Len(t, onlyDoc.Outbounds, 2)
	assert.Equal(t, "freedom", onlyDoc.Outbounds[0]["protocol"])
}
