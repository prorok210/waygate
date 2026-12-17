package sub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStrictSingBoxFiltersMixedXHTTPAndVisionProfile(t *testing.T) {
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

	prov := &stubProvider{profiles: map[string]*Profile{
		mixed.SubToken: mixed,
	}}
	hStrict, err := NewHandler("/s", prov,
		WithClock(func() time.Time { return now }),
		WithStrictSingBoxTransport(true),
	)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	hStrict.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/"+mixed.SubToken+"?format=singbox", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, WarningSingBoxXHTTPUnsupported, rec.Header().Get(HeaderFormatWarning))

	var doc map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
	rawOutbounds, ok := doc["outbounds"].([]any)
	require.True(t, ok)

	var vlessOutbounds []map[string]any
	for _, item := range rawOutbounds {
		ob, ok := item.(map[string]any)
		if ok && ob["type"] == "vless" {
			vlessOutbounds = append(vlessOutbounds, ob)
		}
	}
	require.Len(t, vlessOutbounds, 1, "xhttp endpoint must be filtered out while keeping vision endpoint")
	assert.Equal(t, "de-vision", vlessOutbounds[0]["tag"])
	serverPort, ok := vlessOutbounds[0]["server_port"].(float64)
	require.True(t, ok)
	assert.Equal(t, 2443, int(serverPort))
	assert.Equal(t, "xtls-rprx-vision", vlessOutbounds[0]["flow"])
}
