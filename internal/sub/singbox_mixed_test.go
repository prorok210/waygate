package sub

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStrictSingBoxFiltersMixedXHTTPAndVisionProfile(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	mixed := &Profile{
		Username:  "alice",
		VLESSUUID: "11111111-1111-4111-8111-111111111111",
		SubToken:  "MixedToken1234567890abcdef1234567890",
		Status:    StatusActive,
		Endpoints: []Endpoint{
			{
				Label:       "de-xhttp",
				Host:        "198.51.100.10",
				Port:        443,
				SNI:         "xhttp.example.com",
				PublicKey:   "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				ShortID:     "0123456789abcdef",
				Fingerprint: "firefox",
				Transport:   TransportXHTTP,
				XHTTPPath:   "/xhttp",
				XHTTPMode:   "stream-one",
				Family:      "ipv4",
			},
			{
				Label:       "de-vision",
				Host:        "198.51.100.10",
				Port:        2443,
				SNI:         "vision.example.com",
				PublicKey:   "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
				ShortID:     "0123456789abcdef",
				Fingerprint: "chrome",
				Transport:   TransportTCP,
				Flow:        "xtls-rprx-vision",
				Family:      "ipv4",
			},
		},
	}
	xhttpOnly := &Profile{
		Username:  "bob",
		VLESSUUID: "22222222-2222-4222-8222-222222222222",
		SubToken:  "XHTTPOnlyToken1234567890abcdef12345",
		Status:    StatusActive,
		Endpoints: mixed.Endpoints[:1],
	}

	prov := &stubProvider{profiles: map[string]*Profile{
		mixed.SubToken:     mixed,
		xhttpOnly.SubToken: xhttpOnly,
	}}
	hDefault, err := NewHandler("/s", prov, WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	hStrict, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithStrictSingBoxTransport(true),
	)
	require.NoError(t, err)

	// Both default and strict modes filter XHTTP out of mixed profiles and emit HeaderFormatWarning.
	for _, tc := range []struct {
		name    string
		handler http.Handler
		target  string
		ua      string
		legacy  bool
	}{
		{"strict_explicit", hStrict, "/s/" + mixed.SubToken + "?format=singbox", "curl/8.7", false},
		{"default_explicit", hDefault, "/s/" + mixed.SubToken + "?format=singbox", "curl/8.7", false},
		{"default_auto_sfa_112", hDefault, "/s/" + mixed.SubToken, "SFA/1.12.0 (Android)", false},
		{"default_auto_sfi_112", hDefault, "/s/" + mixed.SubToken, "SFI/1.12.0 (iOS)", false},
		{"default_auto_sfm_112", hDefault, "/s/" + mixed.SubToken, "SFM/1.12.0 (macOS)", false},
		{"default_auto_sft_112", hDefault, "/s/" + mixed.SubToken, "SFT/1.12.0 (tvOS)", false},
		{"default_auto_sfa_110_legacy", hDefault, "/s/" + mixed.SubToken, "SFA/1.10.2 (Android)", true},
		{"default_auto_sfi_111_legacy", hDefault, "/s/" + mixed.SubToken, "SFI/1.11.0 (iOS)", true},
		{"default_auto_singbox_111_legacy", hDefault, "/s/" + mixed.SubToken, "sing-box/1.11.4", true},
		{"strict_auto_sfa_111_legacy", hStrict, "/s/" + mixed.SubToken, "SFA/1.11.0 (Android)", true},
		{"explicit_compat_override_111", hDefault, "/s/" + mixed.SubToken + "?format=singbox&singbox_compat=1.11", "sing-box/1.12.0", true},
		{"explicit_compat_override_112", hDefault, "/s/" + mixed.SubToken + "?format=singbox&singbox_compat=1.12", "SFA/1.10.2", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req.Header.Set("User-Agent", tc.ua)
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "application/json; charset=utf-8", rec.Header().Get("Content-Type"))
			assert.Equal(t, WarningSingBoxXHTTPUnsupported, rec.Header().Get(HeaderFormatWarning))

			var doc map[string]any
			if tc.legacy {
				doc = assertSingBox111LegacySchema(t, rec.Body.Bytes())
			} else {
				doc = assertSingBox112Schema(t, rec.Body.Bytes())
			}
			rawOutbounds := requireSubSlice(t, doc["outbounds"])
			var vlessOutbounds []map[string]any
			for _, item := range rawOutbounds {
				ob := requireSubMap(t, item)
				if ob["type"] == "vless" {
					vlessOutbounds = append(vlessOutbounds, ob)
				}
			}
			require.Len(t, vlessOutbounds, 1, "xhttp endpoint must be filtered out while keeping vision endpoint")
			assert.Equal(t, "de-vision", vlessOutbounds[0]["tag"])
			assert.InDelta(t, 2443.0, vlessOutbounds[0]["server_port"], 0)
			assert.Equal(t, "xtls-rprx-vision", vlessOutbounds[0]["flow"])
		})
	}

	// XHTTP-only profile still falls back to FormatVLESS for official sing-box UAs.
	reqFallback := httptest.NewRequest(http.MethodGet, "/s/"+xhttpOnly.SubToken, nil)
	reqFallback.Header.Set("User-Agent", "SFM/1.12.0 (macOS)")
	recFallback := httptest.NewRecorder()
	hDefault.ServeHTTP(recFallback, reqFallback)
	require.Equal(t, http.StatusOK, recFallback.Code)
	assert.Equal(t, "text/plain; charset=utf-8", recFallback.Header().Get("Content-Type"))
	decoded, err := base64.StdEncoding.DecodeString(recFallback.Body.String())
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(decoded), "vless://"))

	// Real HiddifyNext UA advertising "sing-box" routes to Clash YAML and keeps both Vision and XHTTP.
	reqHiddify := httptest.NewRequest(http.MethodGet, "/s/"+mixed.SubToken, nil)
	reqHiddify.Header.Set("User-Agent", "HiddifyNext/2.1.1 (windows) like ClashMeta v2ray sing-box")
	recHiddify := httptest.NewRecorder()
	hDefault.ServeHTTP(recHiddify, reqHiddify)
	require.Equal(t, http.StatusOK, recHiddify.Code)
	assert.Equal(t, "application/yaml; charset=utf-8", recHiddify.Header().Get("Content-Type"))
	assert.Empty(t, recHiddify.Header().Get(HeaderFormatWarning))
	assert.Contains(t, recHiddify.Body.String(), "proxies:")
	assert.Contains(t, recHiddify.Body.String(), "de-xhttp")
	assert.Contains(t, recHiddify.Body.String(), "de-vision")
}
