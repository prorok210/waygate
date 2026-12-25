package sub

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderXrayJSON_CompleteClientConfigAndRoundTrips(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	noGRPC := true
	tfo := true
	tcpNoDelay := true

	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:          "HAProxy L4 XHTTP",
			Host:           "203.0.113.10",
			Port:           8443,
			Family:         "ipv4",
			Encryption:     "none",
			Security:       SecurityReality,
			SNI:            "l4.example.com",
			HTTPHost:       "cdn.example.com",
			Fingerprint:    "firefox",
			PublicKey:      "test-reality-pubkey-example-0101",
			ShortID:        "01020304",
			SpiderX:        "/spx-entry",
			Transport:      TransportXHTTP,
			XHTTPPath:      "/xhttp-l4",
			XHTTPMode:      "stream-one",
			XPaddingBytes:  "120-700",
			SourceCoreType: "xray",
			EntryCoreType:  "haproxy",
			XHTTPExtra: &XHTTPExtra{
				XMux: &XHTTPXMux{
					MaxConcurrency:   "8-16",
					CMaxReuseTimes:   "64",
					HMaxReusableSecs: "1800",
					HKeepAlivePeriod: 30,
				},
				NoGRPCHeader:         &noGRPC,
				SCMaxEachPostBytes:   512000,
				SCMinPostsIntervalMs: "20-40",
				DownloadSettings: map[string]any{
					"address": "198.51.100.77",
					"port":    443,
				},
				ExtraFields: map[string]any{
					"scMaxBufferedPosts": 16,
				},
			},
			Sockopt: &ClientSockopt{
				TCPKeepAliveInterval: 30,
				TCPKeepAliveIdle:     60,
				TCPFastOpen:          &tfo,
				TCPNoDelay:           &tcpNoDelay,
				DomainStrategy:       "UseIP",
			},
		},
		{
			Label:       "Vision Direct",
			Host:        "2001:db8::50",
			Port:        443,
			Family:      "ipv6",
			Security:    SecurityReality,
			SNI:         "vision.example.com",
			PublicKey:   "test-reality-pubkey-example-0102",
			ShortID:     "05060708",
			Transport:   TransportVision,
			Fingerprint: "chrome",
		},
		{
			Label:       "WS TLS",
			Host:        "198.51.100.31",
			Port:        443,
			Security:    SecurityTLS,
			SNI:         "ws.example.com",
			Fingerprint: "safari",
			ALPN:        []string{"http/1.1"},
			Transport:   TransportWS,
			XHTTPPath:   "/ws-tunnel",
		},
		{
			Label:     "gRPC TLS",
			Host:      "198.51.100.32",
			Port:      443,
			Security:  SecurityTLS,
			SNI:       "grpc.example.com",
			HTTPHost:  "grpc-auth.example.com",
			Transport: TransportGRPC,
			XHTTPPath: "/waygate-grpc",
			XHTTPMode: "multi",
		},
		{
			Label:     "HTTPUpgrade",
			Host:      "10.250.0.20",
			Port:      8080,
			Security:  SecurityNone,
			HTTPHost:  "up.example.com",
			Transport: TransportHTTPUpgrade,
			XHTTPPath: "/upgrade",
		},
	}

	raw, err := RenderXrayJSONAt(p, now)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))

	// Top-level Xray sections: log, dns, inbounds, outbounds, routing.
	for _, key := range []string{"log", "dns", "inbounds", "outbounds", "routing"} {
		assert.Contains(t, doc, key)
	}

	dnsObj := requireSubMap(t, doc["dns"])
	assert.NotEmpty(t, requireSubSlice(t, dnsObj["servers"]))

	inbounds := requireSubSlice(t, doc["inbounds"])
	require.Len(t, inbounds, 2)
	socksIn := requireSubMap(t, inbounds[0])
	assert.Equal(t, "socks", socksIn["protocol"])
	sniff := requireSubMap(t, socksIn["sniffing"])
	assert.Equal(t, true, sniff["enabled"])
	assert.Equal(t, true, sniff["routeOnly"])

	outbounds := requireSubSlice(t, doc["outbounds"])
	byTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m := requireSubMap(t, item)
		byTag[requireSubString(t, m["tag"])] = m
	}
	assert.Contains(t, byTag, "direct")
	assert.Contains(t, byTag, "block")

	// 1. L4-relayed XHTTP + REALITY + extra + sockopt.
	ob0 := byTag["HAProxy L4 XHTTP"]
	assert.Equal(t, "vless", ob0["protocol"])
	vnext0 := requireSubMap(t, requireSubSlice(t, requireSubMap(t, ob0["settings"])["vnext"])[0])
	assert.Equal(t, "203.0.113.10", vnext0["address"])
	assert.InDelta(t, 8443.0, vnext0["port"], 0)
	stream0 := requireSubMap(t, ob0["streamSettings"])
	assert.Equal(t, "xhttp", stream0["network"])
	assert.Equal(t, "reality", stream0["security"])
	rs0 := requireSubMap(t, stream0["realitySettings"])
	assert.Equal(t, "/spx-entry", rs0["spiderX"])
	assert.Equal(t, "firefox", rs0["fingerprint"])
	assert.Equal(t, "l4.example.com", rs0["serverName"])
	assert.Equal(t, "test-reality-pubkey-example-0101", rs0["publicKey"])
	assert.Equal(t, "01020304", rs0["shortId"])

	xs0 := requireSubMap(t, stream0["xhttpSettings"])
	assert.Equal(t, "/xhttp-l4", xs0["path"])
	assert.Equal(t, "stream-one", xs0["mode"])
	assert.Equal(t, "cdn.example.com", xs0["host"])
	extra0 := requireSubMap(t, xs0["extra"])
	assert.Equal(t, "120-700", extra0["xPaddingBytes"])
	assert.Equal(t, true, extra0["noGRPCHeader"])
	assert.InDelta(t, 512000.0, extra0["scMaxEachPostBytes"], 0)
	assert.Equal(t, "20-40", extra0["scMinPostsIntervalMs"])
	assert.InDelta(t, 16.0, extra0["scMaxBufferedPosts"], 0)
	xmux0 := requireSubMap(t, extra0["xmux"])
	assert.Equal(t, "8-16", xmux0["maxConcurrency"])
	assert.InDelta(t, 30.0, xmux0["hKeepAlivePeriod"], 0)
	sock0 := requireSubMap(t, stream0["sockopt"])
	assert.InDelta(t, 30.0, sock0["tcpKeepAliveInterval"], 0)
	assert.Equal(t, true, sock0["tcpFastOpen"])
	assert.Equal(t, "UseIP", sock0["domainStrategy"])

	// 2. Vision default spiderX="/".
	ob1 := byTag["Vision Direct"]
	user1 := requireSubMap(t, requireSubSlice(t, requireSubMap(t, requireSubSlice(t, requireSubMap(t, ob1["settings"])["vnext"])[0])["users"])[0])
	assert.Equal(t, "xtls-rprx-vision", user1["flow"])
	rs1 := requireSubMap(t, requireSubMap(t, ob1["streamSettings"])["realitySettings"])
	assert.Equal(t, "/", rs1["spiderX"])
	assert.Equal(t, "chrome", rs1["fingerprint"])

	// 3. WS + TLS.
	ob2 := byTag["WS TLS"]
	stream2 := requireSubMap(t, ob2["streamSettings"])
	assert.Equal(t, "tls", stream2["security"])
	tls2 := requireSubMap(t, stream2["tlsSettings"])
	assert.Equal(t, "ws.example.com", tls2["serverName"])
	assert.Equal(t, []any{"http/1.1"}, tls2["alpn"])
	ws2 := requireSubMap(t, stream2["wsSettings"])
	assert.Equal(t, "/ws-tunnel", ws2["path"])
	assert.Equal(t, "ws.example.com", ws2["host"])

	// 4. gRPC + multiMode + authority.
	ob3 := byTag["gRPC TLS"]
	grpc3 := requireSubMap(t, requireSubMap(t, ob3["streamSettings"])["grpcSettings"])
	assert.Equal(t, "waygate-grpc", grpc3["serviceName"])
	assert.Equal(t, true, grpc3["multiMode"])
	assert.Equal(t, "grpc-auth.example.com", grpc3["authority"])

	// 5. HTTPUpgrade + security=none.
	ob4 := byTag["HTTPUpgrade"]
	stream4 := requireSubMap(t, ob4["streamSettings"])
	assert.Equal(t, "none", stream4["security"])
	hu4 := requireSubMap(t, stream4["httpupgradeSettings"])
	assert.Equal(t, "/upgrade", hu4["path"])
	assert.Equal(t, "up.example.com", hu4["host"])

	// Routing targets primary endpoint tag.
	routing := requireSubMap(t, doc["routing"])
	rules := requireSubSlice(t, routing["rules"])
	lastRule := requireSubMap(t, rules[len(rules)-1])
	assert.Equal(t, "HAProxy L4 XHTTP", lastRule["outboundTag"])
}

func TestRenderXrayJSON_TemplateOverrideAndFailClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	tpl := `{
		"log": {"loglevel": "info"},
		"dns": {"servers": ["9.9.9.9"], "queryStrategy": "UseIPv4"},
		"outbounds": []
	}`
	raw, err := RenderXrayJSONWithOptions(p, now, RenderOptions{XrayJSONTemplate: tpl})
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	assert.Equal(t, "info", requireSubMap(t, doc["log"])["loglevel"])
	assert.Equal(t, "UseIPv4", requireSubMap(t, doc["dns"])["queryStrategy"])
	// Generated outbounds are preserved even when template has outbounds: [].
	assert.GreaterOrEqual(t, len(requireSubSlice(t, doc["outbounds"])), 4)

	// Invalid templates fail closed with ErrInvalidClientTemplate and ErrInvalidProfile.
	badTemplates := []string{
		`   `,
		`{invalid`,
		`[]`,
		`{"log": {"loglevel": "info"}} {"extra": 1}`,
		`{"unknownTopKey": true}`,
		`{"outbounds": [{"tag": "evil", "protocol": "freedom"}]}`,
		`{"log": {"loglevel": "warn\u0000"}}`,
		strings.Repeat(" ", MaxClientTemplateBytes+1),
	}
	for _, bad := range badTemplates {
		_, err := RenderXrayJSONWithOptions(p, now, RenderOptions{XrayJSONTemplate: bad})
		require.ErrorIs(t, err, ErrInvalidProfile)
		require.ErrorIs(t, err, ErrInvalidClientTemplate)
	}

	// Inactive profile fails closed with ErrProfileInactive.
	pInactive := sampleActiveProfile(now)
	pInactive.Status = StatusDisabled
	_, err = RenderXrayJSONAt(pInactive, now)
	require.ErrorIs(t, err, ErrProfileInactive)
}
