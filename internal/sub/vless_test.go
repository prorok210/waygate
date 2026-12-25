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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = nil

	out, err := RenderVLESSAt(p, now)
	require.NoError(t, err, "empty endpoints")
	assert.Empty(t, out)
}

func TestRenderVLESS_VisionAndTCPTransport(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
			Transport:   TransportVision,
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
			Transport:   TransportVision,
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
			Transport:   TransportVision,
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

func TestRenderVLESS_FullClientFieldsExtraAndTransports(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	noGRPC := true
	tfo := true
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Protocol:       ProtocolVLESS,
			Label:          "HAProxy L4 XHTTP",
			Host:           "203.0.113.50",
			Port:           8443,
			Family:         "ipv4",
			Encryption:     "none",
			Security:       SecurityReality,
			SNI:            "edge.example.com",
			HTTPHost:       "cdn.example.com",
			Fingerprint:    "firefox",
			PublicKey:      "test-reality-pubkey-example-0010",
			ShortID:        "a1b2c3d4",
			SpiderX:        "/spider/path",
			ALPN:           []string{"h2", "http/1.1"},
			Transport:      TransportXHTTP,
			XHTTPPath:      "/custom-xhttp",
			XHTTPMode:      "packet-up",
			XPaddingBytes:  "150-900",
			SourceCoreType: "xray",
			EntryCoreType:  "haproxy",
			XHTTPExtra: &XHTTPExtra{
				XMux: &XHTTPXMux{
					MaxConnections:   "2-4",
					CMaxReuseTimes:   "32-64",
					HMaxRequestTimes: "400-800",
					HMaxReusableSecs: "1200-2400",
					HKeepAlivePeriod: 45,
				},
				NoGRPCHeader:         &noGRPC,
				SCMaxEachPostBytes:   1000000,
				SCMinPostsIntervalMs: "10-30",
				DownloadSettings: map[string]any{
					"address": "198.51.100.99",
					"port":    443,
				},
				ExtraFields: map[string]any{
					"scMaxBufferedPosts": 30,
				},
			},
			Sockopt: &ClientSockopt{
				TCPKeepAliveInterval: 30,
				TCPFastOpen:          &tfo,
			},
		},
		{
			Label:       "WS TLS",
			Host:        "198.51.100.21",
			Port:        443,
			Security:    SecurityTLS,
			SNI:         "ws.example.com",
			HTTPHost:    "ws-host.example.com",
			Fingerprint: "safari",
			ALPN:        []string{"http/1.1"},
			Transport:   TransportWS,
			XHTTPPath:   "/ws-path",
		},
		{
			Label:       "gRPC TLS",
			Host:        "198.51.100.22",
			Port:        443,
			Security:    SecurityTLS,
			SNI:         "grpc.example.com",
			HTTPHost:    "grpc-auth.example.com",
			Fingerprint: "chrome",
			Transport:   TransportGRPC,
			XHTTPPath:   "/my-grpc-svc",
			XHTTPMode:   "multi",
		},
		{
			Label:     "HTTPUpgrade Plain",
			Host:      "10.250.0.10",
			Port:      8080,
			Security:  SecurityNone,
			HTTPHost:  "upgrade.example.com",
			Transport: TransportHTTPUpgrade,
			XHTTPPath: "/up",
		},
	}

	uris, err := BuildVLESSURIsAt(p, now)
	require.NoError(t, err)
	require.Len(t, uris, 4)

	// 1. L4-relayed XHTTP + REALITY + full extra/xmux/spiderX/alpn/host.
	u0, err := url.Parse(uris[0])
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.50:8443", u0.Host)
	q0 := u0.Query()
	assert.Equal(t, "none", q0.Get("encryption"))
	assert.Equal(t, "reality", q0.Get("security"))
	assert.Equal(t, "edge.example.com", q0.Get("sni"))
	assert.Equal(t, "cdn.example.com", q0.Get("host"))
	assert.Equal(t, "firefox", q0.Get("fp"))
	assert.Equal(t, "/spider/path", q0.Get("spx"))
	assert.Equal(t, "h2,http/1.1", q0.Get("alpn"))
	assert.Equal(t, "xhttp", q0.Get("type"))
	assert.Equal(t, "packet-up", q0.Get("mode"))
	assert.Equal(t, "/custom-xhttp", q0.Get("path"))

	var extra0 map[string]any
	require.NoError(t, json.Unmarshal([]byte(q0.Get("extra")), &extra0))
	assert.Equal(t, "150-900", extra0["xPaddingBytes"])
	assert.Equal(t, true, extra0["noGRPCHeader"])
	assert.InDelta(t, 1000000.0, extra0["scMaxEachPostBytes"], 0)
	assert.Equal(t, "10-30", extra0["scMinPostsIntervalMs"])
	assert.InDelta(t, 30.0, extra0["scMaxBufferedPosts"], 0)
	xmux0 := requireSubMap(t, extra0["xmux"])
	assert.Equal(t, "2-4", xmux0["maxConnections"])
	assert.Equal(t, "32-64", xmux0["cMaxReuseTimes"])
	assert.InDelta(t, 45.0, xmux0["hKeepAlivePeriod"], 0)
	dl0 := requireSubMap(t, extra0["downloadSettings"])
	assert.Equal(t, "198.51.100.99", dl0["address"])

	// 2. WS + TLS.
	u1, err := url.Parse(uris[1])
	require.NoError(t, err)
	q1 := u1.Query()
	assert.Equal(t, "tls", q1.Get("security"))
	assert.Equal(t, "ws", q1.Get("type"))
	assert.Equal(t, "ws-host.example.com", q1.Get("host"))
	assert.Equal(t, "/ws-path", q1.Get("path"))
	assert.Equal(t, "http/1.1", q1.Get("alpn"))
	assert.False(t, q1.Has("pbk"))

	// 3. gRPC + TLS.
	u2, err := url.Parse(uris[2])
	require.NoError(t, err)
	q2 := u2.Query()
	assert.Equal(t, "grpc", q2.Get("type"))
	assert.Equal(t, "my-grpc-svc", q2.Get("serviceName"))
	assert.Equal(t, "multi", q2.Get("mode"))
	assert.Equal(t, "grpc-auth.example.com", q2.Get("authority"))

	// 4. HTTPUpgrade + security=none.
	u3, err := url.Parse(uris[3])
	require.NoError(t, err)
	q3 := u3.Query()
	assert.Equal(t, "none", q3.Get("security"))
	assert.Equal(t, "httpupgrade", q3.Get("type"))
	assert.Equal(t, "upgrade.example.com", q3.Get("host"))
	assert.Equal(t, "/up", q3.Get("path"))
	assert.False(t, q3.Has("sni"))
	assert.False(t, q3.Has("fp"))
}

func TestNormalizeEndpoint_NewFieldValidationFailClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	badCases := []struct {
		name   string
		mutate func(*Endpoint)
	}{
		{"unsupported_protocol", func(e *Endpoint) { e.Protocol = "vmess" }},
		{"unsupported_security", func(e *Endpoint) { e.Security = "xtls" }},
		{"unsupported_family", func(e *Endpoint) { e.Family = "ipv5" }},
		{"spiderx_with_space", func(e *Endpoint) { e.SpiderX = "/bad path" }},
		{"alpn_empty_item", func(e *Endpoint) { e.ALPN = []string{"h2", ""} }},
		{"alpn_with_space", func(e *Endpoint) { e.ALPN = []string{"http 1.1"} }},
		{"httphost_with_newline", func(e *Endpoint) { e.HTTPHost = "bad.example.com\nevil" }},
		{"conflicting_xmux", func(e *Endpoint) {
			e.XMux = &XHTTPXMux{MaxConcurrency: "4"}
			e.XHTTPExtra = &XHTTPExtra{XMux: &XHTTPXMux{MaxConcurrency: "8"}}
		}},
		{"extra_control_char", func(e *Endpoint) {
			e.XHTTPExtra = &XHTTPExtra{ExtraFields: map[string]any{"k": "bad\x00val"}}
		}},
		{"sockopt_negative_keepalive", func(e *Endpoint) {
			e.Sockopt = &ClientSockopt{TCPKeepAliveInterval: -1}
		}},
		{"sockopt_space_domain_strategy", func(e *Endpoint) {
			e.Sockopt = &ClientSockopt{DomainStrategy: "Use IP"}
		}},
		{"invalid_entry_core_type", func(e *Endpoint) { e.EntryCoreType = "ha proxy!" }},
		{"invalid_source_core_type", func(e *Endpoint) { e.SourceCoreType = "xray\n" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			p := sampleActiveProfile(now)
			p.Endpoints = p.Endpoints[:1]
			tc.mutate(&p.Endpoints[0])
			_, err := RenderVLESSAt(p, now)
			require.ErrorIs(t, err, ErrInvalidProfile)
		})
	}
}
