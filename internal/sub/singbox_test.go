package sub

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func assertSingBox112Schema(t *testing.T, raw []byte) map[string]any {
	t.Helper()

	rawStr := string(raw)
	for _, forbidden := range []string{
		`"type": "block"`,
		`"outbound": "block"`,
		`"outbound": "any"`,
		`"detour": "direct"`,
	} {
		if strings.Contains(rawStr, forbidden) {
			t.Errorf("sing-box 1.12 JSON contains forbidden legacy directive %s:\n%s", forbidden, rawStr)
		}
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid sing-box JSON: %v\n%s", err, rawStr)
	}

	for _, section := range []string{"log", "dns", "inbounds", "outbounds", "route"} {
		if _, ok := doc[section]; !ok {
			t.Errorf("missing top-level section %q", section)
		}
	}

	// Verify outbounds: no "block" outbound, unique tags, direct present.
	outbounds, ok := doc["outbounds"].([]any)
	if !ok {
		t.Fatalf("outbounds is not an array")
	}
	outByTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("outbound entry is not an object")
		}
		if m["type"] == "block" {
			t.Errorf("deprecated/removed block outbound emitted: %v", m)
		}
		tag, _ := m["tag"].(string)
		if tag == "" {
			t.Fatalf("outbound missing tag: %v", m)
		}
		if _, dup := outByTag[tag]; dup {
			t.Fatalf("duplicate outbound tag %q", tag)
		}
		outByTag[tag] = m
	}
	if _, hasBlockTag := outByTag["block"]; hasBlockTag {
		t.Errorf("unexpected outbound with tag \"block\"")
	}
	if dir, ok := outByTag["direct"]; !ok || dir["type"] != "direct" {
		t.Errorf("missing direct outbound: %v", dir)
	}

	// Verify modern sing-box 1.12 typed DNS servers (no "address", no "detour": "direct", no "outbound": "any").
	dnsObj, ok := doc["dns"].(map[string]any)
	if !ok {
		t.Fatalf("dns is not an object")
	}
	servers, ok := dnsObj["servers"].([]any)
	if !ok || len(servers) < 2 {
		t.Fatalf("dns.servers missing or too short: %v", dnsObj["servers"])
	}
	dnsByTag := make(map[string]map[string]any, len(servers))
	for _, item := range servers {
		s, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("dns server entry is not an object")
		}
		if _, hasLegacyAddr := s["address"]; hasLegacyAddr {
			t.Errorf("legacy dns server \"address\" field must not be emitted: %v", s)
		}
		if s["detour"] == "direct" {
			t.Errorf("dns server must not use legacy detour=\"direct\": %v", s)
		}
		if det, ok := s["detour"].(string); ok && det != "" {
			if _, exists := outByTag[det]; !exists {
				t.Errorf("dns server detour references nonexistent outbound %q", det)
			}
		}
		tag, _ := s["tag"].(string)
		dnsByTag[tag] = s
	}

	remoteDNS, ok := dnsByTag["remote"]
	if !ok || remoteDNS["type"] != "https" || remoteDNS["server"] != "1.1.1.1" {
		t.Errorf("unexpected remote DNS server: %v", remoteDNS)
	}
	localDNS, ok := dnsByTag["local"]
	if !ok || localDNS["type"] != "local" {
		t.Errorf("unexpected local DNS server: %v", localDNS)
	}
	if _, hasDetour := localDNS["detour"]; hasDetour {
		t.Errorf("local DNS server must not set detour: %v", localDNS)
	}

	if dnsRules, ok := dnsObj["rules"].([]any); ok {
		for _, item := range dnsRules {
			r, _ := item.(map[string]any)
			if r["outbound"] == "any" {
				t.Errorf("removed dns rule outbound=\"any\" emitted: %v", r)
			}
		}
	}
	if finalDNS, _ := dnsObj["final"].(string); dnsByTag[finalDNS] == nil {
		t.Errorf("dns.final %q does not reference an existing DNS server", finalDNS)
	}

	// Verify sing-box 1.12 route schema: default_domain_resolver + rule actions (sniff, hijack-dns, reject).
	routeObj, ok := doc["route"].(map[string]any)
	if !ok {
		t.Fatalf("route is not an object")
	}
	resolver, _ := routeObj["default_domain_resolver"].(string)
	if resolver != "local" || dnsByTag[resolver] == nil {
		t.Errorf("route.default_domain_resolver = %q, want \"local\" matching dns.servers", resolver)
	}
	if routeFinal, _ := routeObj["final"].(string); outByTag[routeFinal] == nil {
		t.Errorf("route.final %q references nonexistent outbound", routeFinal)
	}

	routeRules, ok := routeObj["rules"].([]any)
	if !ok || len(routeRules) == 0 {
		t.Fatalf("route.rules missing or empty")
	}
	var hasSniff, hasHijackDNS, hasReject, hasPrivateDirect bool
	for _, item := range routeRules {
		r, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("route rule is not an object")
		}
		if ob, ok := r["outbound"].(string); ok && ob != "" {
			if ob == "block" {
				t.Errorf("route rule uses removed outbound=\"block\": %v", r)
			}
			if _, exists := outByTag[ob]; !exists {
				t.Errorf("route rule references nonexistent outbound %q", ob)
			}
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
	if !hasSniff {
		t.Errorf("route.rules missing action=\"sniff\"")
	}
	if !hasHijackDNS {
		t.Errorf("route.rules missing protocol=\"dns\" with action=\"hijack-dns\"")
	}
	if !hasReject {
		t.Errorf("route.rules missing action=\"reject\" rule")
	}
	if !hasPrivateDirect {
		t.Errorf("route.rules missing ip_is_private -> direct rule")
	}

	return doc
}

func TestRenderSingBox_ValidConfigStructure(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)

	raw, err := RenderSingBoxAt(p, now)
	if err != nil {
		t.Fatalf("RenderSingBoxAt failed: %v", err)
	}

	doc := assertSingBox112Schema(t, raw)

	outbounds := doc["outbounds"].([]any)
	byTag := make(map[string]map[string]any, len(outbounds))
	for _, item := range outbounds {
		m := item.(map[string]any)
		byTag[m["tag"].(string)] = m
	}

	// Verify selector ("Waygate"), urltest ("Auto"), direct (no block outbound).
	sel, ok := byTag["Waygate"]
	if !ok || sel["type"] != "selector" {
		t.Fatalf("missing or invalid Waygate selector: %v", sel)
	}
	if sel["default"] != "Auto" {
		t.Errorf("selector default = %v, want Auto", sel["default"])
	}
	selOuts, _ := sel["outbounds"].([]any)
	if len(selOuts) != 4 {
		t.Fatalf("selector outbounds = %v, want 4 entries (Auto, Relay 1, Exit IPv6, direct)", selOuts)
	}
	for _, ref := range selOuts {
		refTag, _ := ref.(string)
		if _, exists := byTag[refTag]; !exists {
			t.Errorf("selector references nonexistent tag %q", refTag)
		}
	}

	auto, ok := byTag["Auto"]
	if !ok || auto["type"] != "urltest" {
		t.Fatalf("missing or invalid Auto urltest: %v", auto)
	}
	autoOuts, _ := auto["outbounds"].([]any)
	if len(autoOuts) != 2 {
		t.Fatalf("urltest outbounds = %v, want 2 endpoints", autoOuts)
	}

	// Verify VLESS + REALITY + HTTP transport details, including unbracketed IPv6 server.
	v6, ok := byTag["Exit IPv6"]
	if !ok || v6["type"] != "vless" {
		t.Fatalf("missing Exit IPv6 vless outbound: %v", v6)
	}
	if v6["server"] != "2001:db8::10" {
		t.Errorf("ipv6 server = %v, want unbracketed 2001:db8::10", v6["server"])
	}
	if v6["server_port"] != float64(443) {
		t.Errorf("server_port = %v, want 443", v6["server_port"])
	}
	if v6["uuid"] != p.VLESSUUID {
		t.Errorf("uuid = %v, want %q", v6["uuid"], p.VLESSUUID)
	}
	tlsObj, _ := v6["tls"].(map[string]any)
	if tlsObj["enabled"] != true || tlsObj["server_name"] != "exit.example.com" {
		t.Errorf("unexpected tls block: %v", tlsObj)
	}
	realityObj, _ := tlsObj["reality"].(map[string]any)
	if realityObj["enabled"] != true || realityObj["public_key"] != "test-reality-pubkey-example-0002" {
		t.Errorf("unexpected reality block: %v", realityObj)
	}
	transportObj, _ := v6["transport"].(map[string]any)
	if transportObj["type"] != "http" || transportObj["path"] != "/xhttp" {
		t.Errorf("unexpected transport block: %v", transportObj)
	}
}

func TestRenderSingBox_TransportMappingAndValidation(t *testing.T) {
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
	if err != nil {
		t.Fatalf("RenderSingBoxAt failed: %v", err)
	}
	doc := assertSingBox112Schema(t, raw)

	byTag := make(map[string]map[string]any)
	for _, item := range doc["outbounds"].([]any) {
		m := item.(map[string]any)
		byTag[m["tag"].(string)] = m
	}

	// tcp and vision alias -> Vision flow, transport omitted.
	for _, tag := range []string{"Vision TCP", "Vision Alias"} {
		tcpOb := byTag[tag]
		if tcpOb["flow"] != "xtls-rprx-vision" {
			t.Errorf("%s flow = %v, want xtls-rprx-vision", tag, tcpOb["flow"])
		}
		if _, hasTransport := tcpOb["transport"]; hasTransport {
			t.Errorf("%s outbound must omit transport, got %v", tag, tcpOb["transport"])
		}
	}

	// ws -> type=ws, path, headers.Host, no flow.
	wsOb := byTag["WS Edge"]
	if _, hasFlow := wsOb["flow"]; hasFlow {
		t.Errorf("ws outbound must not set flow: %v", wsOb["flow"])
	}
	wsTr, _ := wsOb["transport"].(map[string]any)
	wsHdrs, _ := wsTr["headers"].(map[string]any)
	if wsTr["type"] != "ws" || wsTr["path"] != "/ws-tunnel" || wsHdrs["Host"] != "ws.example.com" {
		t.Errorf("unexpected ws transport: %v", wsTr)
	}

	// grpc -> type=grpc, service_name without leading slash, no flow.
	grpcOb := byTag["gRPC Edge"]
	if _, hasFlow := grpcOb["flow"]; hasFlow {
		t.Errorf("grpc outbound must not set flow: %v", grpcOb["flow"])
	}
	grpcTr, _ := grpcOb["transport"].(map[string]any)
	if grpcTr["type"] != "grpc" || grpcTr["service_name"] != "waygate-grpc" {
		t.Errorf("unexpected grpc transport: %v", grpcTr)
	}

	// http -> type=http, path, host=[sni], no flow.
	httpOb := byTag["HTTP Edge"]
	if _, hasFlow := httpOb["flow"]; hasFlow {
		t.Errorf("http outbound must not set flow: %v", httpOb["flow"])
	}
	httpTr, _ := httpOb["transport"].(map[string]any)
	hosts, _ := httpTr["host"].([]any)
	if httpTr["type"] != "http" || httpTr["path"] != "/h2-path" || len(hosts) != 1 || hosts[0] != "h2.example.com" {
		t.Errorf("unexpected http transport: %v", httpTr)
	}

	// Unsupported or control-char transports must fail closed with ErrInvalidProfile.
	for _, bad := range []string{"kcp", "quic", "tcp\nevil", "splithttp"} {
		pBad := sampleActiveProfile(now)
		pBad.Endpoints = pBad.Endpoints[:1]
		pBad.Endpoints[0].Transport = bad
		if _, err := RenderSingBoxAt(pBad, now); !errors.Is(err, ErrInvalidProfile) {
			t.Errorf("transport %q: got err=%v, want ErrInvalidProfile", bad, err)
		}
	}
}

func TestHasXHTTPEndpoints(t *testing.T) {
	if HasXHTTPEndpoints(nil) {
		t.Errorf("HasXHTTPEndpoints(nil) = true, want false")
	}
	if HasXHTTPEndpoints(&Profile{}) {
		t.Errorf("HasXHTTPEndpoints(empty) = true, want false")
	}
	if !HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: ""}}}) {
		t.Errorf("empty Transport must default to xhttp")
	}
	if !HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: "TCP"}, {Transport: "XHTTP"}}}) {
		t.Errorf("mixed profile containing xhttp must report true")
	}
	if HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{
		{Transport: TransportTCP},
		{Transport: TransportVision},
		{Transport: "VISION"},
		{Transport: TransportWS},
		{Transport: TransportGRPC},
		{Transport: TransportHTTP},
	}}) {
		t.Errorf("profile with only sing-box-native transports (including vision) must report false")
	}
	if !HasXHTTPEndpoints(&Profile{Endpoints: []Endpoint{{Transport: TransportVision}, {Transport: ""}}}) {
		t.Errorf("mixed profile containing vision and default xhttp must report true")
	}
}

func TestRenderSingBox_TagDeduplicationAndReservedCollisions(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := sampleActiveProfile(now)
	p.Endpoints = []Endpoint{
		{
			Label:     "Relay",
			Host:      "198.51.100.10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Family:    "ipv4",
		},
		{
			Label:     "Relay",
			Host:      "2001:db8::10",
			Port:      443,
			SNI:       "relay.example.com",
			PublicKey: "test-reality-pubkey-example-0001",
			Family:    "ipv6",
		},
		{
			Label:     "Waygate",
			Host:      "203.0.113.10",
			Port:      443,
			SNI:       "exit.example.com",
			PublicKey: "test-reality-pubkey-example-0002",
		},
	}

	raw, err := RenderSingBoxAt(p, now)
	if err != nil {
		t.Fatalf("RenderSingBoxAt failed: %v", err)
	}
	assertSingBox112Schema(t, raw)

	var doc struct {
		Outbounds []struct {
			Type      string   `json:"type"`
			Tag       string   `json:"tag"`
			Outbounds []string `json:"outbounds"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	seen := make(map[string]bool)
	vlessCount := 0
	for _, ob := range doc.Outbounds {
		if seen[ob.Tag] {
			t.Fatalf("duplicate outbound tag %q", ob.Tag)
		}
		seen[ob.Tag] = true
		if ob.Type == "vless" {
			vlessCount++
			if ob.Tag == "Waygate" || ob.Tag == "Auto" || ob.Tag == "direct" || ob.Tag == "block" {
				t.Fatalf("vless outbound collided with reserved tag %q", ob.Tag)
			}
		}
	}
	if vlessCount != 3 {
		t.Fatalf("expected 3 vless outbounds, got %d", vlessCount)
	}
}

func TestRenderSingBox_EmptyEndpointsAndInactive(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	pEmpty := sampleActiveProfile(now)
	pEmpty.Endpoints = nil
	raw, err := RenderSingBoxAt(pEmpty, now)
	if err != nil {
		t.Fatalf("empty active profile failed: %v", err)
	}
	assertSingBox112Schema(t, raw)

	pDisabled := sampleActiveProfile(now)
	pDisabled.Status = StatusDisabled
	if out, err := RenderSingBoxAt(pDisabled, now); !errors.Is(err, ErrProfileInactive) || len(out) != 0 {
		t.Fatalf("expected ErrProfileInactive for disabled profile, got err=%v len=%d", err, len(out))
	}
}
