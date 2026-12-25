package sub

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requireSubMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.Truef(t, ok, "expected map[string]any, got %T", v)
	return m
}

func requireSubSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.Truef(t, ok, "expected []any, got %T", v)
	return s
}

func requireSubString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	require.Truef(t, ok, "expected string, got %T", v)
	return s
}

func assertSingBox112Schema(t *testing.T, raw []byte) map[string]any {
	t.Helper()

	rawStr := string(raw)
	for _, forbidden := range []string{
		`"type": "block"`,
		`"outbound": "block"`,
		`"outbound": "any"`,
		`"detour": "direct"`,
		`"inet4_address"`,
		`"inet6_address"`,
	} {
		assert.NotContainsf(t, rawStr, forbidden, "sing-box 1.12 JSON contains forbidden legacy directive %s", forbidden)
	}

	var doc map[string]any
	require.NoErrorf(t, json.Unmarshal(raw, &doc), "invalid sing-box JSON:\n%s", rawStr)

	for _, section := range []string{"log", "dns", "inbounds", "outbounds", "route"} {
		assert.Containsf(t, doc, section, "missing top-level section %q", section)
	}

	// Verify outbounds: no "block" outbound, unique tags, direct present.
	outbounds := requireSubSlice(t, doc["outbounds"])
	outByTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m := requireSubMap(t, item)
		assert.NotEqual(t, "block", m["type"], "deprecated/removed block outbound emitted")
		tag, _ := m["tag"].(string)
		require.NotEmpty(t, tag, "outbound missing tag")
		require.NotContainsf(t, outByTag, tag, "duplicate outbound tag %q", tag)
		outByTag[tag] = m
	}
	assert.NotContains(t, outByTag, "block", "unexpected outbound with tag \"block\"")
	dir, ok := outByTag["direct"]
	assert.True(t, ok, "missing direct outbound")
	if ok {
		assert.Equal(t, "direct", dir["type"])
	}

	// Verify modern sing-box 1.12 typed DNS servers (no "address", no "detour": "direct", no "outbound": "any").
	dnsObj := requireSubMap(t, doc["dns"])
	servers := requireSubSlice(t, dnsObj["servers"])
	require.GreaterOrEqual(t, len(servers), 2, "dns.servers too short")
	dnsByTag := make(map[string]map[string]any, len(servers))
	for _, item := range servers {
		s := requireSubMap(t, item)
		assert.NotContains(t, s, "address", "legacy dns server \"address\" field must not be emitted")
		assert.NotEqual(t, "direct", s["detour"], "dns server must not use legacy detour=\"direct\"")
		if det, ok := s["detour"].(string); ok && det != "" {
			assert.Containsf(t, outByTag, det, "dns server detour references nonexistent outbound %q", det)
		}
		tag, _ := s["tag"].(string)
		dnsByTag[tag] = s
	}

	remoteDNS, ok := dnsByTag["remote"]
	assert.True(t, ok, "missing remote DNS server")
	if ok {
		assert.Equal(t, "https", remoteDNS["type"])
		assert.Equal(t, "1.1.1.1", remoteDNS["server"])
	}
	localDNS, ok := dnsByTag["local"]
	assert.True(t, ok, "missing local DNS server")
	if ok {
		assert.Equal(t, "local", localDNS["type"])
		assert.NotContains(t, localDNS, "detour", "local DNS server must not set detour")
	}

	if dnsRules, ok := dnsObj["rules"].([]any); ok {
		for _, item := range dnsRules {
			r, _ := item.(map[string]any)
			assert.NotEqual(t, "any", r["outbound"], "removed dns rule outbound=\"any\" emitted")
		}
	}
	finalDNS, _ := dnsObj["final"].(string)
	assert.NotNilf(t, dnsByTag[finalDNS], "dns.final %q does not reference an existing DNS server", finalDNS)

	// Verify sing-box 1.12 route schema: default_domain_resolver + rule actions (sniff, hijack-dns, reject).
	routeObj := requireSubMap(t, doc["route"])
	resolver, _ := routeObj["default_domain_resolver"].(string)
	assert.Equal(t, "local", resolver)
	assert.NotNil(t, dnsByTag[resolver])
	routeFinal, _ := routeObj["final"].(string)
	assert.NotNilf(t, outByTag[routeFinal], "route.final %q references nonexistent outbound", routeFinal)

	routeRules := requireSubSlice(t, routeObj["rules"])
	require.NotEmpty(t, routeRules, "route.rules missing or empty")
	var hasSniff, hasHijackDNS, hasReject, hasPrivateDirect bool
	for _, item := range routeRules {
		r := requireSubMap(t, item)
		if ob, ok := r["outbound"].(string); ok && ob != "" {
			assert.NotEqual(t, "block", ob, "route rule uses removed outbound=\"block\"")
			assert.Containsf(t, outByTag, ob, "route rule references nonexistent outbound %q", ob)
		}
		switch r["action"] {
		case "sniff":
			hasSniff = true
		case "hijack-dns":
			if r["protocol"] == "dns" {
				hasHijackDNS = true
			}
		case "reject":
			hasReject = true
		}
		if r["ip_is_private"] == true && r["outbound"] == "direct" {
			hasPrivateDirect = true
		}
	}
	assert.True(t, hasSniff, "route.rules missing action=\"sniff\"")
	assert.True(t, hasHijackDNS, "route.rules missing protocol=\"dns\" with action=\"hijack-dns\"")
	assert.True(t, hasReject, "route.rules missing action=\"reject\" rule")
	assert.True(t, hasPrivateDirect, "route.rules missing ip_is_private -> direct rule")

	// Verify inbounds include sing-box 1.12 dual-stack TUN (for mobile SFA/SFI and desktop GUI)
	// alongside loopback mixed proxy inbound.
	inbounds := requireSubSlice(t, doc["inbounds"])
	inByTag := make(map[string]map[string]any, len(inbounds))
	for _, item := range inbounds {
		inb := requireSubMap(t, item)
		tag := requireSubString(t, inb["tag"])
		require.NotContainsf(t, inByTag, tag, "duplicate inbound tag %q", tag)
		inByTag[tag] = inb
	}
	tunIn, ok := inByTag["tun-in"]
	require.True(t, ok, "missing tun-in inbound")
	assert.Equal(t, "tun", tunIn["type"])
	assert.Equal(t, []any{"172.19.0.1/30", "fdfe:dcba:9876::1/126"}, tunIn["address"])
	assert.Equal(t, true, tunIn["auto_route"])
	assert.Equal(t, true, tunIn["strict_route"])

	mixedIn, ok := inByTag["mixed-in"]
	require.True(t, ok, "missing mixed-in inbound")
	assert.Equal(t, "mixed", mixedIn["type"])
	assert.Equal(t, "127.0.0.1", mixedIn["listen"])
	assert.InDelta(t, 2080.0, mixedIn["listen_port"], 0)

	return doc
}

func TestRenderSingBox_ValidConfigStructure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints[0].Transport = TransportVision
	p.Endpoints[1].Transport = TransportHTTP

	raw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err, "RenderSingBoxAt")

	doc := assertSingBox112Schema(t, raw)

	outbounds := requireSubSlice(t, doc["outbounds"])
	byTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m := requireSubMap(t, item)
		byTag[requireSubString(t, m["tag"])] = m
	}

	// Verify selector ("Waygate"), urltest ("Auto"), direct (no block outbound).
	sel, ok := byTag["Waygate"]
	require.True(t, ok, "missing Waygate selector")
	require.Equal(t, "selector", sel["type"])
	assert.Equal(t, "Auto", sel["default"])
	selOuts, _ := sel["outbounds"].([]any)
	require.Len(t, selOuts, 4, "selector outbounds should have 4 entries (Auto, Relay 1, Exit IPv6, direct)")
	for _, ref := range selOuts {
		refTag, _ := ref.(string)
		assert.Containsf(t, byTag, refTag, "selector references nonexistent tag %q", refTag)
	}

	auto, ok := byTag["Auto"]
	require.True(t, ok, "missing Auto urltest")
	require.Equal(t, "urltest", auto["type"])
	autoOuts, _ := auto["outbounds"].([]any)
	require.Len(t, autoOuts, 2)

	// Verify VLESS + REALITY + HTTP transport details, including unbracketed IPv6 server.
	v6, ok := byTag["Exit IPv6"]
	require.True(t, ok, "missing Exit IPv6 vless outbound")
	require.Equal(t, "vless", v6["type"])
	assert.Equal(t, "2001:db8::10", v6["server"])
	serverPort, ok := v6["server_port"].(float64)
	require.True(t, ok, "server_port must be numeric")
	assert.InDelta(t, 443.0, serverPort, 0)
	assert.Equal(t, p.VLESSUUID, v6["uuid"])
	tlsObj, _ := v6["tls"].(map[string]any)
	assert.Equal(t, true, tlsObj["enabled"])
	assert.Equal(t, "exit.example.com", tlsObj["server_name"])
	realityObj, _ := tlsObj["reality"].(map[string]any)
	assert.Equal(t, true, realityObj["enabled"])
	assert.Equal(t, "test-reality-pubkey-example-0002", realityObj["public_key"])
	transportObj, _ := v6["transport"].(map[string]any)
	assert.Equal(t, "http", transportObj["type"])
	assert.Equal(t, "/xhttp", transportObj["path"])
}

func TestRenderSingBox_TransportMappingAndValidation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "Vision TCP",
			Host:      "198.51.100.11",
			Port:      443,
			SNI:       "tcp.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			ShortID:   "01020304",
			Transport: TransportTCP,
		},
		{
			Label:     "Vision Alias",
			Host:      "198.51.100.15",
			Port:      443,
			SNI:       "vision.example.com",
			PublicKey: "test-reality-pubkey-example-0005",
			ShortID:   "11121314",
			Transport: TransportVision,
		},
		{
			Label:     "WS Edge",
			Host:      "198.51.100.12",
			Port:      443,
			SNI:       "ws.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
			ShortID:   "05060708",
			Transport: TransportWS,
			XHTTPPath: "/ws-tunnel",
		},
		{
			Label:     "gRPC Edge",
			Host:      "198.51.100.13",
			Port:      443,
			SNI:       "grpc.example.com",
			PublicKey: "test-reality-pubkey-example-0003",
			ShortID:   "090a0b0c",
			Transport: TransportGRPC,
			XHTTPPath: "/waygate-grpc",
		},
		{
			Label:     "HTTP Edge",
			Host:      "198.51.100.14",
			Port:      443,
			SNI:       "h2.example.com",
			PublicKey: "test-reality-pubkey-example-0004",
			ShortID:   "0d0e0f10",
			Transport: TransportHTTP,
			XHTTPPath: "/h2-path",
		},
	}

	raw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err, "RenderSingBoxAt")
	doc := assertSingBox112Schema(t, raw)

	byTag := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc["outbounds"]) {
		m := requireSubMap(t, item)
		byTag[requireSubString(t, m["tag"])] = m
	}

	// tcp and vision alias -> Vision flow, transport omitted.
	for _, tag := range []string{"Vision TCP", "Vision Alias"} {
		tcpOb := byTag[tag]
		assert.Equalf(t, "xtls-rprx-vision", tcpOb["flow"], "%s flow", tag)
		assert.NotContainsf(t, tcpOb, "transport", "%s outbound must omit transport", tag)
	}

	// ws -> type=ws, path, headers.Host, no flow.
	wsOb := byTag["WS Edge"]
	assert.NotContains(t, wsOb, "flow", "ws outbound must not set flow")
	wsTr, _ := wsOb["transport"].(map[string]any)
	wsHdrs, _ := wsTr["headers"].(map[string]any)
	assert.Equal(t, "ws", wsTr["type"])
	assert.Equal(t, "/ws-tunnel", wsTr["path"])
	assert.Equal(t, "ws.example.com", wsHdrs["Host"])

	// grpc -> type=grpc, service_name without leading slash, no flow.
	grpcOb := byTag["gRPC Edge"]
	assert.NotContains(t, grpcOb, "flow", "grpc outbound must not set flow")
	grpcTr, _ := grpcOb["transport"].(map[string]any)
	assert.Equal(t, "grpc", grpcTr["type"])
	assert.Equal(t, "waygate-grpc", grpcTr["service_name"])

	// http -> type=http, path, host=[sni], no flow.
	httpOb := byTag["HTTP Edge"]
	assert.NotContains(t, httpOb, "flow", "http outbound must not set flow")
	httpTr, _ := httpOb["transport"].(map[string]any)
	hosts, _ := httpTr["host"].([]any)
	assert.Equal(t, "http", httpTr["type"])
	assert.Equal(t, "/h2-path", httpTr["path"])
	assert.Equal(t, []any{"h2.example.com"}, hosts)

	// Unsupported or control-char transports must fail closed with ErrInvalidProfile.
	for _, bad := range []string{"kcp", "quic", "tcp\nevil", "splithttp"} {
		pBad := sampleActiveProfile(now)
		pBad.Endpoints = pBad.Endpoints[:1]
		pBad.Endpoints[0].Transport = bad
		_, err := RenderSingBoxAt(pBad, now)
		require.ErrorIsf(t, err, ErrInvalidProfile, "transport %q", bad)
	}
}

func TestHasXHTTPEndpoints(t *testing.T) {
	t.Parallel()
	assert.False(t, HasXHTTPEndpoints(nil))
	assert.False(t, HasXHTTPEndpoints(&Profile{}))
	assert.True(t, HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: ""}}}), "empty Transport must default to xhttp")
	assert.True(t, HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: "TCP"}, {Transport: "XHTTP"}}}), "mixed profile containing xhttp must report true")
	assert.False(t, HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{
		{Transport: TransportTCP},
		{Transport: TransportVision},
		{Transport: "VISION"},
		{Transport: TransportWS},
		{Transport: TransportGRPC},
		{Transport: TransportHTTP},
	}}), "profile with only sing-box-native transports (including vision) must report false")
	assert.True(t, HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: TransportVision}, {Transport: ""}}}), "mixed profile containing vision and default xhttp must report true")
}

func TestRenderSingBox_TagDeduplicationAndReservedCollisions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "Relay",
			Host:      "198.51.100.10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Transport: TransportVision,
			Family:    "ipv4",
		},
		{
			Label:     "Relay",
			Host:      "2001:db8::10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Transport: TransportVision,
			Family:    "ipv6",
		},
		{
			Label:     "Waygate",
			Host:      "203.0.113.10",
			Port:      443,
			SNI:       "exit.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
			Transport: TransportVision,
		},
	}

	raw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err, "RenderSingBoxAt")
	assertSingBox112Schema(t, raw)

	var doc struct {
		Outbounds []struct {
			Type      string   `json:"type"`
			Tag       string   `json:"tag"`
			Outbounds []string `json:"outbounds"`
		} `json:"outbounds"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc), "unmarshal")

	seen := make(map[string]bool)
	vlessCount := 0
	for _, ob := range doc.Outbounds {
		require.Falsef(t, seen[ob.Tag], "duplicate outbound tag %q", ob.Tag)
		seen[ob.Tag] = true
		if ob.Type == "vless" {
			vlessCount++
			require.NotContains(t, []string{"Waygate", "Auto", "direct", "block"}, ob.Tag, "vless outbound collided with reserved tag")
		}
	}
	assert.Equal(t, 3, vlessCount)
}

func TestRenderSingBox_EmptyEndpointsAndInactive(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	pEmpty := sampleActiveProfile(now)
	pEmpty.Endpoints = nil
	raw, err := RenderSingBoxAt(pEmpty, now)
	require.NoError(t, err, "empty active profile")
	assertSingBox112Schema(t, raw)

	pDisabled := sampleActiveProfile(now)
	pDisabled.Status = StatusDisabled
	out, err := RenderSingBoxAt(pDisabled, now)
	require.ErrorIs(t, err, ErrProfileInactive)
	assert.Empty(t, out)
}

func TestRenderSingBox_DefaultAndExplicitFingerprint(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints[0].Transport = TransportVision
	p.Endpoints[1].Transport = TransportVision
	p.Endpoints = append(p.Endpoints, Endpoint{
		Label:     "Default FP",
		Host:      "198.51.100.30",
		SNI:       "default-fp.example.com",
		PublicKey: "test-reality-pubkey-example-0003",
		ShortID:   "a1b2c3d4",
		Transport: TransportVision,
	})

	raw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err)
	doc := assertSingBox112Schema(t, raw)

	byTag := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc["outbounds"]) {
		m := requireSubMap(t, item)
		byTag[requireSubString(t, m["tag"])] = m
	}

	assertUTLSFP := func(tag, wantFP string) {
		t.Helper()
		ob := byTag[tag]
		tlsObj := requireSubMap(t, ob["tls"])
		utlsObj := requireSubMap(t, tlsObj["utls"])
		assert.Equal(t, wantFP, utlsObj["fingerprint"])
	}
	assertUTLSFP("Relay 1", "chrome")
	assertUTLSFP("Exit IPv6", "firefox")
	assertUTLSFP("Default FP", "firefox")
}

func TestRenderSingBox_HTTPUpgradeSecuritySockoptAndTemplateOverride(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	tfo := true
	mptcp := false
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:       "HTTPUpgrade TLS",
			Host:        "198.51.100.40",
			Port:        443,
			Security:    SecurityTLS,
			SNI:         "hu.example.com",
			HTTPHost:    "hu-host.example.com",
			Fingerprint: "firefox",
			ALPN:        []string{"http/1.1"},
			Transport:   TransportHTTPUpgrade,
			XHTTPPath:   "/hu-sb",
			Sockopt: &ClientSockopt{
				TCPFastOpen: &tfo,
				TCPMptcp:    &mptcp,
			},
		},
		{
			Label:     "Plain TCP",
			Host:      "10.250.0.30",
			Port:      8080,
			Security:  SecurityNone,
			Transport: TransportTCP,
		},
	}

	raw, err := RenderSingBoxAt(p, now)
	require.NoError(t, err)
	doc := assertSingBox112Schema(t, raw)

	byTag := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc["outbounds"]) {
		m := requireSubMap(t, item)
		byTag[requireSubString(t, m["tag"])] = m
	}

	hu := byTag["HTTPUpgrade TLS"]
	assert.Equal(t, true, hu["tcp_fast_open"])
	assert.Equal(t, false, hu["tcp_multi_path"])
	huTLS := requireSubMap(t, hu["tls"])
	assert.Equal(t, true, huTLS["enabled"])
	assert.NotContains(t, huTLS, "reality")
	assert.Equal(t, []any{"http/1.1"}, huTLS["alpn"])
	huTr := requireSubMap(t, hu["transport"])
	assert.Equal(t, "httpupgrade", huTr["type"])
	assert.Equal(t, "/hu-sb", huTr["path"])
	assert.Equal(t, "hu-host.example.com", huTr["host"])

	plain := byTag["Plain TCP"]
	assert.NotContains(t, plain, "tls")
	assert.NotContains(t, plain, "flow")

	// SingboxTemplate merges cleanly and preserves generated outbounds.
	tpl := `{
		"log": {"level": "info"},
		"dns": {"strategy": "ipv4_only"},
		"outbounds": []
	}`
	customRaw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tpl})
	require.NoError(t, err)
	customDoc := assertSingBox112Schema(t, customRaw)
	assert.Equal(t, "info", requireSubMap(t, customDoc["log"])["level"])
	assert.Equal(t, "ipv4_only", requireSubMap(t, customDoc["dns"])["strategy"])

	// Invalid SingboxTemplate fails closed.
	for _, bad := range []string{
		`{"bad_section": 1}`,
		`{"outbounds": [{"type": "direct", "tag": "hijack"}]}`,
		`{"outbounds": [{"type": "selector", "tag": "NoSentinel", "outbounds": ["direct"]}]}`,
		`{"outbounds": [{"type": "selector", "tag": "direct", "outbounds": ["__WAYGATE_PROXIES__"]}]}`,
		`{"outbounds": [{"type": "selector", "tag": "dns-out", "outbounds": ["__WAYGATE_PROXIES__"]}]}`,
		`{"outbounds": [{"type": "selector", "tag": "   ", "outbounds": ["__WAYGATE_PROXIES__"]}]}`,
		`{"outbounds": [{"type": "selector", "tag": "BadDef", "outbounds": ["__WAYGATE_PROXIES__"], "default": "__WAYGATE_PROXIES__"}]}`,
		`{"outbounds": [{"type": "urltest", "tag": "NoOutbounds"}]}`,
		`{"outbounds": [{"type": "selector", "tag": "Dup", "outbounds": ["__WAYGATE_PROXIES__"]}, {"type": "urltest", "tag": "Dup", "outbounds": ["__WAYGATE_PROXIES__"]}]}`,
		`not json`,
	} {
		_, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: bad})
		require.ErrorIs(t, err, ErrInvalidProfile)
		require.ErrorIs(t, err, ErrInvalidClientTemplate)
	}
}

func assertSingBox111LegacySchema(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoErrorf(t, json.Unmarshal(raw, &doc), "invalid sing-box 1.11 JSON:\n%s", string(raw))

	dnsObj := requireSubMap(t, doc["dns"])
	servers := requireSubSlice(t, dnsObj["servers"])
	require.Len(t, servers, 2)
	dnsByTag := make(map[string]map[string]any)
	for _, item := range servers {
		s := requireSubMap(t, item)
		assert.NotContains(t, s, "type", "legacy 1.11 DNS server must omit type")
		assert.NotEmpty(t, s["address"], "legacy 1.11 DNS server must set address")
		dnsByTag[requireSubString(t, s["tag"])] = s
	}
	assert.Equal(t, "https://1.1.1.1/dns-query", dnsByTag["remote"]["address"])
	assert.Equal(t, "local", dnsByTag["local"]["address"])
	assert.Equal(t, "direct", dnsByTag["local"]["detour"])

	dnsRules := requireSubSlice(t, dnsObj["rules"])
	require.Len(t, dnsRules, 1)
	assert.Equal(t, "any", requireSubMap(t, dnsRules[0])["outbound"])

	inbounds := requireSubSlice(t, doc["inbounds"])
	require.Len(t, inbounds, 2)
	for _, item := range inbounds {
		inb := requireSubMap(t, item)
		assert.Equalf(t, true, inb["sniff"], "legacy inbound %q must enable sniff", inb["tag"])
	}

	routeObj := requireSubMap(t, doc["route"])
	assert.NotContains(t, routeObj, "default_domain_resolver", "legacy 1.11 route must omit default_domain_resolver")
	var hasDNSRule bool
	for _, item := range requireSubSlice(t, routeObj["rules"]) {
		r := requireSubMap(t, item)
		assert.NotContains(t, r, "action", "legacy 1.10/1.11 route rule must omit action")
		if r["protocol"] == "dns" && r["outbound"] == "dns-out" {
			hasDNSRule = true
		}
	}
	assert.True(t, hasDNSRule, "legacy route rules must hijack dns to dns-out")

	outByTag := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc["outbounds"]) {
		ob := requireSubMap(t, item)
		assert.NotEqual(t, "anytls", ob["type"], "legacy 1.10/1.11 must exclude anytls")
		outByTag[requireSubString(t, ob["tag"])] = ob
	}
	require.Contains(t, outByTag, "block")
	assert.Equal(t, "block", outByTag["block"]["type"])
	require.Contains(t, outByTag, "dns-out")
	assert.Equal(t, "dns", outByTag["dns-out"]["type"])
	return doc
}

func TestRenderSingBox_Legacy111SchemaAndInvalidCompat(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints[0].Transport = TransportVision
	p.Endpoints[1].Transport = TransportWS

	for _, compat := range []string{"1.10", "1.11", "legacy"} {
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxCompat: compat})
		require.NoErrorf(t, err, "compat=%q", compat)
		assertSingBox111LegacySchema(t, raw)
	}

	rawModern, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxCompat: "1.12+"})
	require.NoError(t, err)
	assertSingBox112Schema(t, rawModern)

	_, err = RenderSingBoxWithOptions(p, now, RenderOptions{SingboxCompat: "1.9"})
	require.ErrorIs(t, err, ErrInvalidProfile)

	// Legacy 1.10 vs 1.11: both exclude AnyTLS and keep block/dns-out; only 1.11 emits Hysteria2 server_ports.
	pMulti := multiprotocolTestProfile()
	raw110, err := RenderSingBoxWithOptions(pMulti, now, RenderOptions{SingboxCompat: "1.10"})
	require.NoError(t, err)
	doc110 := assertSingBox111LegacySchema(t, raw110)
	byTag110 := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc110["outbounds"]) {
		ob := requireSubMap(t, item)
		byTag110[requireSubString(t, ob["tag"])] = ob
	}
	require.Contains(t, byTag110, "Hy2 Edge")
	assert.NotContains(t, byTag110["Hy2 Edge"], "server_ports")
	assert.EqualValues(t, 8443, byTag110["Hy2 Edge"]["server_port"])
	assert.NotContains(t, byTag110, "AnyTLS Edge")

	raw111, err := RenderSingBoxWithOptions(pMulti, now, RenderOptions{SingboxCompat: "1.11"})
	require.NoError(t, err)
	doc111 := assertSingBox111LegacySchema(t, raw111)
	byTag111 := make(map[string]map[string]any)
	for _, item := range requireSubSlice(t, doc111["outbounds"]) {
		ob := requireSubMap(t, item)
		byTag111[requireSubString(t, ob["tag"])] = ob
	}
	require.Contains(t, byTag111, "Hy2 Edge")
	assert.Equal(t, []any{"20000:20010"}, byTag111["Hy2 Edge"]["server_ports"])
	assert.NotContains(t, byTag111, "AnyTLS Edge")

	// Legacy 1.11 with custom template retains block and dns-out outbounds.
	tpl := `{"outbounds": [{"type": "selector", "tag": "Waygate", "outbounds": ["__WAYGATE_PROXIES__", "direct"]}]}`
	raw111Tpl, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxCompat: "1.11", SingboxTemplate: tpl})
	require.NoError(t, err)
	assertSingBox111LegacySchema(t, raw111Tpl)
}

func TestRenderSingBox_TemplateProxyListSentinel(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "CustomSelect",
			Host:      "198.51.100.10",
			Port:      443,
			SNI:       "node1.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			ShortID:   "01020304",
			Transport: TransportVision,
		},
		{
			Label:     "Exit Vision",
			Host:      "203.0.113.20",
			Port:      443,
			SNI:       "node2.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
			ShortID:   "05060708",
			Transport: TransportVision,
		},
	}

	t.Run("custom_waygate_replaces_default_and_expands_sentinel", func(t *testing.T) {
		tpl := `{
			"log": {"level": "debug"},
			"outbounds": [
				{"type": "selector", "tag": "Waygate", "outbounds": ["__WAYGATE_PROXIES__", "direct"], "default": "Exit Vision"}
			]
		}`
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tpl})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		assert.NotContains(t, byTag, "Auto", "unused default Auto must be omitted when custom Waygate does not reference it")
		assert.Equal(t, []any{"CustomSelect", "Exit Vision", "direct"}, byTag["Waygate"]["outbounds"])
		assert.Equal(t, "Exit Vision", byTag["Waygate"]["default"])
	})

	t.Run("custom_group_with_route_and_dns_override_avoids_dangling_refs", func(t *testing.T) {
		tpl := `{
			"dns": {
				"servers": [
					{"tag": "remote", "type": "https", "server": "1.1.1.1", "detour": "Primary"},
					{"tag": "local", "type": "local"}
				]
			},
			"route": {"final": "Primary"},
			"outbounds": [
				{"type": "selector", "tag": "Primary", "outbounds": ["Fast", "__WAYGATE_PROXIES__", "direct"]},
				{"type": "urltest", "tag": "Fast", "outbounds": ["__WAYGATE_PROXIES__"], "url": "https://www.gstatic.com/generate_204", "interval": "3m"}
			]
		}`
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tpl})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		assert.NotContains(t, byTag, "Waygate")
		assert.NotContains(t, byTag, "Auto")
		assert.Equal(t, []any{"Fast", "CustomSelect", "Exit Vision", "direct"}, byTag["Primary"]["outbounds"])
		assert.Equal(t, []any{"CustomSelect", "Exit Vision"}, byTag["Fast"]["outbounds"])
	})

	t.Run("custom_group_without_route_override_keeps_default_waygate_and_deduplicates_tag", func(t *testing.T) {
		tpl := `{
			"outbounds": [
				{"type": "selector", "tag": "CustomSelect", "outbounds": ["__WAYGATE_PROXIES__", "direct"]}
			]
		}`
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tpl})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		require.Contains(t, byTag, "Waygate")
		require.Contains(t, byTag, "Auto")
		// Endpoint with colliding label "CustomSelect" was deduplicated to "CustomSelect #2".
		assert.Equal(t, []any{"CustomSelect #2", "Exit Vision", "direct"}, byTag["CustomSelect"]["outbounds"])
	})

	t.Run("xhttp_endpoints_filtered_and_never_rewritten_to_http", func(t *testing.T) {
		pMixed := sampleActiveProfile(now)
		pMixed.Endpoints[0].Transport = TransportXHTTP
		pMixed.Endpoints[1].Transport = TransportVision
		raw, err := RenderSingBoxAt(pMixed, now)
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			if ob["type"] == "vless" {
				assert.Equal(t, "Exit IPv6", ob["tag"])
				assert.NotContains(t, ob, "transport")
			}
		}
	})

	t.Run("custom_auto_without_custom_waygate_keeps_auto_reference", func(t *testing.T) {
		tpl := `{
			"outbounds": [
				{"type": "urltest", "tag": "Auto", "outbounds": ["__WAYGATE_PROXIES__"], "url": "https://www.gstatic.com/generate_204", "interval": "2m"}
			]
		}`
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tpl})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		assert.Equal(t, []any{"Auto", "CustomSelect", "Exit Vision", "direct"}, byTag["Waygate"]["outbounds"])
		assert.Equal(t, "Auto", byTag["Waygate"]["default"])
		assert.Equal(t, "2m", byTag["Auto"]["interval"])
	})

	t.Run("rule_set_download_detour_and_dns_rule_keep_default_auto", func(t *testing.T) {
		tplRuleSet := `{
			"route": {
				"final": "Waygate",
				"rule_set": [
					{"tag": "geoip-test", "type": "remote", "format": "binary", "url": "https://example.com/geoip.srs", "download_detour": "Auto"}
				]
			},
			"outbounds": [
				{"type": "selector", "tag": "Waygate", "outbounds": ["__WAYGATE_PROXIES__", "direct"]}
			]
		}`
		raw, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tplRuleSet})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		assert.Contains(t, byTag, "Auto", "default Auto must be kept when referenced by route.rule_set[].download_detour")

		tplDNSRule := `{
			"dns": {
				"rules": [
					{"outbound": ["Auto"], "server": "remote"}
				]
			},
			"outbounds": [
				{"type": "selector", "tag": "Waygate", "outbounds": ["__WAYGATE_PROXIES__", "direct"]}
			]
		}`
		rawDNS, err := RenderSingBoxWithOptions(p, now, RenderOptions{SingboxTemplate: tplDNSRule})
		require.NoError(t, err)
		var docDNS map[string]any
		require.NoError(t, json.Unmarshal(rawDNS, &docDNS))
		foundAuto := false
		for _, item := range requireSubSlice(t, docDNS["outbounds"]) {
			if requireSubMap(t, item)["tag"] == "Auto" {
				foundAuto = true
			}
		}
		assert.True(t, foundAuto, "default Auto must be kept when referenced by dns.rules[].outbound")
	})

	t.Run("xhttp_only_with_custom_template_sentinel_falls_back_to_direct", func(t *testing.T) {
		pXHTTP := sampleActiveProfile(now)
		pXHTTP.Endpoints = []Endpoint{
			{
				Label:     "Only XHTTP",
				Host:      "198.51.100.10",
				Port:      443,
				SNI:       "xhttp.example.com",
				PublicKey: "test-reality-pubkey-example-0001",
				ShortID:   "01020304",
				Transport: TransportXHTTP,
			},
		}
		tpl := `{
			"outbounds": [
				{"type": "selector", "tag": "Waygate", "outbounds": ["__WAYGATE_PROXIES__"], "default": "Only XHTTP"},
				{"type": "urltest", "tag": "Auto", "outbounds": ["__WAYGATE_PROXIES__"], "url": "https://www.gstatic.com/generate_204"}
			]
		}`
		raw, err := RenderSingBoxWithOptions(pXHTTP, now, RenderOptions{SingboxTemplate: tpl})
		require.NoError(t, err)
		doc := assertSingBox112Schema(t, raw)
		byTag := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, doc["outbounds"]) {
			ob := requireSubMap(t, item)
			byTag[requireSubString(t, ob["tag"])] = ob
		}
		assert.Equal(t, []any{"direct"}, byTag["Waygate"]["outbounds"])
		assert.Equal(t, "direct", byTag["Waygate"]["default"])
		assert.Equal(t, []any{"direct"}, byTag["Auto"]["outbounds"])

		// Even when default Auto is NOT defined in the template, referencing it on XHTTP-only keeps Auto valid.
		tplRefAuto := `{
			"outbounds": [
				{"type": "selector", "tag": "Waygate", "outbounds": ["Auto", "__WAYGATE_PROXIES__"]}
			]
		}`
		rawRef, err := RenderSingBoxWithOptions(pXHTTP, now, RenderOptions{SingboxTemplate: tplRefAuto})
		require.NoError(t, err)
		docRef := assertSingBox112Schema(t, rawRef)
		byTagRef := make(map[string]map[string]any)
		for _, item := range requireSubSlice(t, docRef["outbounds"]) {
			ob := requireSubMap(t, item)
			byTagRef[requireSubString(t, ob["tag"])] = ob
		}
		assert.Equal(t, []any{"direct"}, byTagRef["Auto"]["outbounds"])
	})
}
