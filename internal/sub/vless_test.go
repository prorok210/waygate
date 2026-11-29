package sub

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleActiveProfile(now time.Time) *Profile {
	exp := now.Add(30 * 24 * time.Hour)
	return &Profile{
		Username:            "alice",
		VLESSUUID:           "00000000-0000-4000-8000-000000000001",
		SubToken:            "test_sub_token_00001",
		Status:              StatusActive,
		TrafficLimitBytes:   100 * 1024 * 1024 * 1024,
		TrafficUsedBytes:    25 * 1024 * 1024 * 1024,
		ExpireAt:            &exp,
		ProfileTitle:        "Waygate Personal",
		UpdateIntervalHours: 12,
		SubscriptionURL:     "https://sub.example.com/s/test_sub_token_00001",
		Endpoints: []Endpoint{
			{
				Label:         "Relay 1",
				Host:          "198.51.100.10",
				Port:          443,
				SNI:           "relay.example.com",
				PublicKey:     "test-reality-pubkey-example-0001",
				ShortID:       "0102030405060708",
				Fingerprint:   "chrome",
				XHTTPPath:     "/xhttp",
				XHTTPMode:     "stream-one",
				XPaddingBytes: "100-1000",
				Family:        "ipv4",
			},
			{
				Label:         "Exit IPv6",
				Host:          "2001:db8::10",
				Port:          443,
				SNI:           "exit.example.com",
				PublicKey:     "test-reality-pubkey-example-0002",
				ShortID:       "1112131415161718",
				Fingerprint:   "firefox",
				XHTTPPath:     "/xhttp",
				XHTTPMode:     "stream-one",
				XPaddingBytes: "120-800",
				Family:        "ipv6",
			},
		},
	}
}

func TestRenderVLESS_ValidIPv4IPv6AndDefaults(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	// Add a third endpoint with pre-bracketed IPv6 and omitted optional defaults.
	p.Endpoints = append(p.Endpoints, Endpoint{
		Label:     "Exit #2 / Host?",
		Host:      "[2001:db8::20]",
		SNI:       "exit2.example.com",
		PublicKey: "test-reality-pubkey-example-0003",
		ShortID:   "a1a2a3a4",
	})

	encoded, err := RenderVLESSAt(p, now)
	require.NoError(t, err, "RenderVLESSAt")

	rawBytes, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err, "base64 decode")

	lines := strings.Split(string(rawBytes), "\n")
	require.Len(t, lines, 3)

	// Verify URI 1 (IPv4).
	assert.Contains(t, lines[0], "path=%2Fxhttp")
	assert.Truef(t, strings.HasSuffix(lines[0], "#Relay%201"), "expected %%20-escaped fragment in URI 1, got %q", lines[0])
	u1, err := url.Parse(lines[0])
	require.NoError(t, err, "parse URI 1")
	assert.Equal(t, "vless", u1.Scheme)
	assert.Equal(t, p.VLESSUUID, u1.User.Username())
	assert.Equal(t, "198.51.100.10:443", u1.Host)
	q1 := u1.Query()
	checks := map[string]string{
		"encryption": "none",
		"security":   "reality",
		"sni":        "relay.example.com",
		"fp":         "chrome",
		"pbk":        "test-reality-pubkey-example-0001",
		"sid":        "0102030405060708",
		"type":       "xhttp",
		"mode":       "stream-one",
		"path":       "/xhttp",
	}
	for k, want := range checks {
		assert.Equalf(t, want, q1.Get(k), "query %q", k)
	}
	var extra1 map[string]string
	require.NoErrorf(t, json.Unmarshal([]byte(q1.Get("extra")), &extra1), "extra JSON invalid (%q)", q1.Get("extra"))
	assert.Equal(t, "100-1000", extra1["xPaddingBytes"])
	assert.Equal(t, "Relay 1", u1.Fragment)

	// Verify URI 2 (IPv6 bracketing).
	u2, err := url.Parse(lines[1])
	require.NoError(t, err, "parse URI 2")
	assert.Equal(t, "[2001:db8::10]:443", u2.Host)
	assert.Equal(t, "firefox", u2.Query().Get("fp"))

	// Verify URI 3 (pre-bracketed IPv6 not double-bracketed + defaults + special label chars).
	u3, err := url.Parse(lines[2])
	require.NoError(t, err, "parse URI 3")
	assert.Equal(t, "[2001:db8::20]:443", u3.Host)
	assert.Equal(t, "firefox", u3.Query().Get("fp"))
	assert.Equal(t, "stream-one", u3.Query().Get("mode"))
	assert.Equal(t, "/xhttp", u3.Query().Get("path"))
	assert.Equal(t, "Exit #2 / Host?", u3.Fragment)
}

func TestRenderVLESS_LabelNewlineCannotInjectExtraLine(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = p.Endpoints[:1]
	p.Endpoints[0].Label = "Relay\nvless://00000000-0000-4000-8000-000000000099@203.0.113.99:443#Evil"

	encoded, err := RenderVLESSAt(p, now)
	require.NoError(t, err, "RenderVLESSAt")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err, "base64 decode")
	lines := strings.Split(string(raw), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], "%0A")
}

func TestRenderVLESS_InactiveProfilesFailClosed(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Minute)

	cases := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"disabled", func(p *Profile) { p.Status = StatusDisabled }},
		{"expired_status", func(p *Profile) { p.Status = StatusExpired }},
		{"limited_status", func(p *Profile) { p.Status = StatusLimited }},
		{"expired_time", func(p *Profile) { p.ExpireAt = &past }},
		{"expired_exact_boundary", func(p *Profile) { eq := now; p.ExpireAt = &eq }},
		{"traffic_exhausted", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes }},
		{"traffic_over_limit", func(p *Profile) { p.TrafficUsedBytes = p.TrafficLimitBytes + 1 }},
		{"unknown_status", func(p *Profile) { p.Status = UserStatus("mystery") }},
		{"empty_status", func(p *Profile) { p.Status = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			tc.mutate(p)
			out, err := RenderVLESSAt(p, now)
			require.ErrorIs(t, err, ErrProfileInactive)
			assert.Empty(t, out)
		})
	}
}

func TestRenderVLESS_InvalidProfileInputsFailClosed(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		mutate func(*Profile)
	}{
		{"invalid_uuid", func(p *Profile) { p.VLESSUUID = "not-a-uuid" }},
		{"empty_host", func(p *Profile) { p.Endpoints[0].Host = "" }},
		{"host_with_newline", func(p *Profile) { p.Endpoints[0].Host = "198.51.100.10\n" }},
		{"host_with_path", func(p *Profile) { p.Endpoints[0].Host = "relay.example.com/evil" }},
		{"invalid_port_high", func(p *Profile) { p.Endpoints[0].Port = 70000 }},
		{"invalid_port_negative", func(p *Profile) { p.Endpoints[0].Port = -1 }},
		{"sni_with_newline", func(p *Profile) { p.Endpoints[0].SNI = "relay.example.com\nevil" }},
		{"sni_with_space", func(p *Profile) { p.Endpoints[0].SNI = "relay.example.com evil" }},
		{"ipv6_with_zone", func(p *Profile) { p.Endpoints[0].Host = "2001:db8::1%eth0" }},
		{"flow_with_newline", func(p *Profile) {
			p.Endpoints[0].Transport = TransportTCP
			p.Endpoints[0].Flow = "xtls-rprx-vision\nevil"
		}},
		{"flow_with_space", func(p *Profile) {
			p.Endpoints[0].Transport = TransportTCP
			p.Endpoints[0].Flow = "xtls-rprx-vision evil"
		}},
		{"flow_with_tab", func(p *Profile) {
			p.Endpoints[0].Transport = TransportVision
			p.Endpoints[0].Flow = "xtls-rprx-vision\tbad"
		}},
		{"flow_with_control_on_xhttp", func(p *Profile) { p.Endpoints[0].Flow = "bad\x00flow" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			tc.mutate(p)
			_, err := RenderVLESSAt(p, now)
			require.ErrorIs(t, err, ErrInvalidProfile)
		})
	}
}

func TestRenderVLESS_EmptyEndpointsActive(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = nil

	out, err := RenderVLESSAt(p, now)
	require.NoError(t, err, "empty endpoints")
	assert.Empty(t, out)
}

func TestRenderVLESS_VisionAndTCPTransport(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:       "Relay Vision",
			Host:        "198.51.100.10",
			Port:        443,
			SNI:         "relay.example.com",
			PublicKey:   "test-reality-pubkey-example-0001",
			ShortID:     "0102030405060708",
			Fingerprint: "chrome",
			Transport:   TransportVision,
		},
		{
			Label:       "Exit TCP",
			Host:        "2001:db8::10",
			Port:        443,
			SNI:         "exit.example.com",
			PublicKey:   "test-reality-pubkey-example-0002",
			ShortID:     "1112131415161718",
			Fingerprint: "firefox",
			Transport:   TransportTCP,
		},
	}

	encoded, err := RenderVLESSAt(p, now)
	require.NoError(t, err, "RenderVLESSAt(vision)")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err, "base64 decode")
	lines := strings.Split(string(raw), "\n")
	require.Len(t, lines, 2)

	want0 := "vless://00000000-0000-4000-8000-000000000001@198.51.100.10:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=relay.example.com&fp=chrome&pbk=test-reality-pubkey-example-0001&sid=0102030405060708&type=tcp#Relay%20Vision"
	assert.Equal(t, want0, lines[0])

	want1 := "vless://00000000-0000-4000-8000-000000000001@[2001:db8::10]:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=exit.example.com&fp=firefox&pbk=test-reality-pubkey-example-0002&sid=1112131415161718&type=tcp#Exit%20TCP"
	assert.Equal(t, want1, lines[1])

	// Omitted Fingerprint on vision/tcp defaults to firefox while explicit chrome stays chrome.
	pDefault := sampleActiveProfile(now)
	pDefault.Endpoints = []Endpoint{{
		Label:     "Vision Default FP",
		Host:      "198.51.100.30",
		SNI:       "vision-default.example.com",
		PublicKey: "test-reality-pubkey-example-0003",
		ShortID:   "a1b2c3d4",
		Transport: TransportVision,
	}}
	defURI, err := BuildVLESSURI(pDefault.VLESSUUID, pDefault.Endpoints[0])
	require.NoError(t, err)
	uDef, err := url.Parse(defURI)
	require.NoError(t, err)
	assert.Equal(t, "firefox", uDef.Query().Get("fp"))

	for i, line := range lines {
		u, err := url.Parse(line)
		require.NoErrorf(t, err, "parse URI %d", i)
		q := u.Query()
		for _, omitted := range []string{"mode", "path", "extra"} {
			assert.Falsef(t, q.Has(omitted), "URI %d unexpectedly includes %q", i, omitted)
		}
	}
}

func TestPerEndpointClientUUIDAcrossFormats(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	uuidChain1 := "11111111-1111-4111-8111-111111111111"
	uuidChain2 := "22222222-2222-4222-8222-222222222222"

	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:       "Chain Direct",
			Host:        "198.51.100.10",
			Port:        443,
			SNI:         "node.example.com",
			PublicKey:   "test-reality-pubkey-example-0001",
			ShortID:     "01020304",
			Fingerprint: "chrome",
			ClientUUID:  uuidChain1,
		},
		{
			Label:       "Chain Gateway",
			Host:        "198.51.100.10",
			Port:        443,
			SNI:         "node.example.com",
			PublicKey:   "test-reality-pubkey-example-0001",
			ShortID:     "01020304",
			Fingerprint: "chrome",
			ClientUUID:  uuidChain2,
		},
		{
			Label:       "Chain Fallback",
			Host:        "198.51.100.20",
			Port:        443,
			SNI:         "node2.example.com",
			PublicKey:   "test-reality-pubkey-example-0002",
			ShortID:     "05060708",
			Fingerprint: "chrome",
		},
	}

	// 1. VLESS URIs use distinct ClientUUIDs and fall back to p.VLESSUUID when empty.
	uris, err := BuildVLESSURIsAt(p, now)
	require.NoError(t, err)
	require.Len(t, uris, 3)
	u0, err := url.Parse(uris[0])
	require.NoError(t, err)
	u1, err := url.Parse(uris[1])
	require.NoError(t, err)
	u2, err := url.Parse(uris[2])
	require.NoError(t, err)
	assert.Equal(t, uuidChain1, u0.User.Username())
	assert.Equal(t, uuidChain2, u1.User.Username())
	assert.Equal(t, p.VLESSUUID, u2.User.Username())

	// 2. sing-box JSON uses distinct per-endpoint UUIDs.
	sbRaw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err)
	var sbDoc map[string]any
	require.NoError(t, json.Unmarshal(sbRaw, &sbDoc))
	sbOuts := requireSubSlice(t, sbDoc["outbounds"])
	foundUUIDs := make(map[string]string)
	for _, item := range sbOuts {
		m := requireSubMap(t, item)
		if m["type"] == "vless" {
			foundUUIDs[requireSubString(t, m["tag"])] = requireSubString(t, m["uuid"])
		}
	}
	assert.Equal(t, uuidChain1, foundUUIDs["Chain Direct"])
	assert.Equal(t, uuidChain2, foundUUIDs["Chain Gateway"])
	assert.Equal(t, p.VLESSUUID, foundUUIDs["Chain Fallback"])

	// 3. Clash YAML uses distinct per-endpoint UUIDs.
	clashOut, err := RenderClashAt(p, now)
	require.NoError(t, err)
	assert.Contains(t, clashOut, `uuid: "`+uuidChain1+`"`)
	assert.Contains(t, clashOut, `uuid: "`+uuidChain2+`"`)
	assert.Contains(t, clashOut, `uuid: "`+p.VLESSUUID+`"`)

	// 4. Invalid per-endpoint ClientUUID fails closed across all renderers.
	pBad := sampleActiveProfile(now)
	pBad.Endpoints[0].ClientUUID = "not-a-valid-uuid"
	_, err = RenderVLESSAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile)
	_, err = RenderSingBoxAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile)
	_, err = RenderClashAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile)
	_, err = RenderJSONAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile)
	_, err = RenderHTMLAt(pBad, now)
	require.ErrorIs(t, err, ErrInvalidProfile)
}
