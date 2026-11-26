package xray

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"testing"
)

func genUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func genRealityKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func sampleCluster(t *testing.T) ClusterState {
	t.Helper()
	exitNode := NodeConfig{
		ID:                1,
		Name:              "exit-1",
		Role:              RoleExit,
		PublicIPv4:        "198.51.100.10",
		PublicIPv6:        "2001:db8::10",
		RealityMode:       RealityModeSelfSteal,
		RealitySNI:        "exit.example.com",
		CoverTLSPort:      9443,
		ExitSNIMux:        true,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "01020304",
		HostLabelBase:     "Exit",
		Enabled:           true,
	}
	relayNode := NodeConfig{
		ID:                2,
		Name:              "relay-1",
		Role:              RoleRelay,
		PublicIPv4:        "192.0.2.10",
		PublicIPv6:        "2001:db8::20",
		RealityMode:       RealityModeSelfSteal,
		RealitySNI:        "relay.example.com",
		CoverTLSPort:      9443,
		RelaySlotPorts:    map[int]int{1: 4443},
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "aabbccdd",
		HostLabelBase:     "Relay",
		Enabled:           true,
	}
	return ClusterState{
		Nodes: []NodeConfig{exitNode, relayNode},
		Users: []UserEntry{
			{Username: "alice", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 0, AllowDirect: true},
			{Username: "bob", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: false},
			{Username: "carol", VLESSUUID: genUUID(t), Status: UserStatusDisabled, AssignedSlot: 0, AllowDirect: true},
			{Username: "dave", VLESSUUID: genUUID(t), Status: UserStatusExpired, AssignedSlot: 0, AllowDirect: true},
			{Username: "erin", VLESSUUID: genUUID(t), Status: UserStatusLimited, AssignedSlot: 1, AllowDirect: true},
		},
		Slots: []EgressSlot{
			{Slot: 0, Mode: SlotModeDirect, TransitUUID: genUUID(t), Label: "Direct"},
			{
				Slot:             1,
				Mode:             SlotModeUpstream,
				TransitUUID:      genUUID(t),
				Label:            "EU",
				UpstreamOutbound: json.RawMessage(`{"tag":"ignored-tag","protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
			},
			{Slot: 2, Mode: SlotModeBlackhole, TransitUUID: genUUID(t), Label: "Blocked"},
		},
	}
}

func TestRelayConfigGenerationAndFailClosedRouting(t *testing.T) {
	state := sampleCluster(t)
	raw, hash, err := GenerateNodeConfig(state, "relay-1")
	if err != nil {
		t.Fatalf("GenerateNodeConfig(relay-1): %v", err)
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal generated relay JSON: %v", err)
	}

	cfg, err := BuildRelayConfig(state, "relay-1")
	if err != nil {
		t.Fatalf("BuildRelayConfig: %v", err)
	}

	// Verify API, stats, policy.
	if cfg.API.Tag != "api" || !reflect.DeepEqual(cfg.API.Services, []string{"HandlerService", "StatsService", "LoggerService"}) {
		t.Fatalf("unexpected API config: %+v", cfg.API)
	}
	if !cfg.Policy.Levels["0"].StatsUserUplink || !cfg.Policy.Levels["0"].StatsUserDownlink {
		t.Fatalf("per-user stats policy must be enabled")
	}

	// Verify inbounds: api + slot-0-v4/v6 + slot-1-v4/v6 (slot-2 blackhole MUST be absent!).
	inboundsByTag := make(map[string]InboundConfig)
	for _, inb := range cfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}
	for _, want := range []string{"api", "slot-0-v4", "slot-0-v6", "slot-1-v4", "slot-1-v6"} {
		if _, ok := inboundsByTag[want]; !ok {
			t.Fatalf("missing relay inbound %q", want)
		}
	}
	if _, ok := inboundsByTag["slot-2-v4"]; ok {
		t.Fatalf("blackhole slot-2-v4 must not exist on relay")
	}

	// Check api inbound on 127.0.0.1:10085.
	apiIn := inboundsByTag["api"]
	if apiIn.Listen != "127.0.0.1" || apiIn.Port != 10085 || apiIn.Protocol != "dokodemo-door" {
		t.Fatalf("unexpected api inbound: %+v", apiIn)
	}

	// Check slot-0-v4 and slot-0-v6 protocol, port, XHTTP, REALITY, v6only, active users only.
	s0v4 := inboundsByTag["slot-0-v4"]
	if s0v4.Listen != "0.0.0.0" || s0v4.Port != 443 || s0v4.Protocol != "vless" {
		t.Fatalf("unexpected slot-0-v4: %+v", s0v4)
	}
	if s0v4.StreamSettings.Network != "xhttp" ||
		s0v4.StreamSettings.XHTTPSettings.Mode != "stream-one" ||
		s0v4.StreamSettings.XHTTPSettings.Path != "/xhttp" ||
		s0v4.StreamSettings.XHTTPSettings.XPaddingBytes != "100-1000" {
		t.Fatalf("unexpected XHTTP settings: %+v", s0v4.StreamSettings.XHTTPSettings)
	}
	if s0v4.StreamSettings.Security != "reality" ||
		s0v4.StreamSettings.RealitySettings.Dest != "127.0.0.1:9443" {
		t.Fatalf("unexpected REALITY settings: %+v", s0v4.StreamSettings.RealitySettings)
	}
	s0Clients := s0v4.Settings.(VLESSInboundSettings).Clients
	if len(s0Clients) != 1 || s0Clients[0].Email != "alice" {
		t.Fatalf("slot-0 clients = %+v, want only active user alice", s0Clients)
	}

	s0v6 := inboundsByTag["slot-0-v6"]
	if s0v6.Listen != "::" || s0v6.Port != 443 || s0v6.StreamSettings.Sockopt == nil || !s0v6.StreamSettings.Sockopt.V6Only {
		t.Fatalf("slot-0-v6 must listen on :: with v6only=true: %+v", s0v6)
	}

	s1v4 := inboundsByTag["slot-1-v4"]
	if s1v4.Port != 4443 {
		t.Fatalf("slot-1-v4 port = %d, want 4443", s1v4.Port)
	}
	s1Clients := s1v4.Settings.(VLESSInboundSettings).Clients
	if len(s1Clients) != 1 || s1Clients[0].Email != "bob" {
		t.Fatalf("slot-1 clients = %+v, want only active user bob", s1Clients)
	}

	// Verify outbounds contain transit-v4, transit-v6, transit-slot-1-v4, transit-slot-1-v6, block.
	outboundByTag := make(map[string]map[string]any)
	for _, rawOut := range cfg.Outbounds {
		var m map[string]any
		if err := json.Unmarshal(rawOut, &m); err != nil {
			t.Fatalf("unmarshal outbound: %v", err)
		}
		outboundByTag[m["tag"].(string)] = m
	}
	for _, want := range []string{"transit-v4", "transit-v6", "transit-slot-1-v4", "transit-slot-1-v6", "block"} {
		if _, ok := outboundByTag[want]; !ok {
			t.Fatalf("missing relay outbound %q", want)
		}
	}
	if outboundByTag["block"]["protocol"] != "blackhole" {
		t.Fatalf("block outbound protocol = %v, want blackhole", outboundByTag["block"]["protocol"])
	}

	// Verify fail-closed routing rules ordering.
	rules := cfg.Routing.Rules
	if len(rules) < 6 {
		t.Fatalf("expected >= 6 routing rules, got %d", len(rules))
	}
	if !reflect.DeepEqual(rules[0].InboundTag, []string{"api"}) || rules[0].OutboundTag != "api" {
		t.Fatalf("rule[0] = %+v, want api->api", rules[0])
	}
	if !reflect.DeepEqual(rules[1].IP, []string{"geoip:private"}) || rules[1].OutboundTag != "block" {
		t.Fatalf("rule[1] = %+v, want geoip:private->block", rules[1])
	}
	if !reflect.DeepEqual(rules[2].Protocol, []string{"bittorrent"}) || rules[2].OutboundTag != "block" {
		t.Fatalf("rule[2] = %+v, want bittorrent->block", rules[2])
	}
	last := rules[len(rules)-1]
	if last.Network != "tcp,udp" || last.OutboundTag != "block" {
		t.Fatalf("last rule = %+v, want catch-all tcp,udp->block", last)
	}
}

func TestExitConfigGenerationSNIMuxAndFailClosedRouting(t *testing.T) {
	state := sampleCluster(t)
	cfg, err := BuildExitConfig(state, "exit-1")
	if err != nil {
		t.Fatalf("BuildExitConfig(sni_mux=true): %v", err)
	}

	inboundsByTag := make(map[string]InboundConfig)
	for _, inb := range cfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}

	// Verify transit-v4 and transit-v6 contain static egress-0, egress-1, egress-2 clients.
	t4 := inboundsByTag["transit-v4"]
	if t4.Listen != "0.0.0.0" || t4.Port != 8444 {
		t.Fatalf("transit-v4 = %+v, want 0.0.0.0:8444", t4)
	}
	tClients := t4.Settings.(VLESSInboundSettings).Clients
	if len(tClients) != 3 ||
		tClients[0].Email != "egress-0" || tClients[0].ID != state.Slots[0].TransitUUID ||
		tClients[1].Email != "egress-1" || tClients[1].ID != state.Slots[1].TransitUUID ||
		tClients[2].Email != "egress-2" || tClients[2].ID != state.Slots[2].TransitUUID {
		t.Fatalf("unexpected static transit clients: %+v", tClients)
	}

	t6 := inboundsByTag["transit-v6"]
	if t6.Listen != "::" || t6.Port != 8444 || t6.StreamSettings.Sockopt == nil || !t6.StreamSettings.Sockopt.V6Only {
		t.Fatalf("transit-v6 must listen on :::8444 with v6only=true")
	}

	// Verify exit_sni_mux=true direct inbounds bind loopback with acceptProxyProtocol=true.
	d4 := inboundsByTag["direct-v4"]
	if d4.Listen != "127.0.0.1" || d4.Port != 8443 || d4.StreamSettings.Sockopt == nil || !d4.StreamSettings.Sockopt.AcceptProxyProtocol {
		t.Fatalf("direct-v4 with exit_sni_mux=true invalid: %+v", d4)
	}
	d6 := inboundsByTag["direct-v6"]
	if d6.Listen != "::1" || d6.Port != 8443 || d6.StreamSettings.Sockopt == nil ||
		!d6.StreamSettings.Sockopt.V6Only || !d6.StreamSettings.Sockopt.AcceptProxyProtocol {
		t.Fatalf("direct-v6 with exit_sni_mux=true invalid: %+v", d6)
	}
	// Only active users with AllowDirect=true (alice) should appear in direct inbounds.
	dClients := d4.Settings.(VLESSInboundSettings).Clients
	if len(dClients) != 1 || dClients[0].Email != "alice" {
		t.Fatalf("direct clients = %+v, want only alice", dClients)
	}

	// Verify BuildInboundUsers NEVER returns transit-v4 / transit-v6.
	syncLists, err := BuildInboundUsers(state, "exit-1")
	if err != nil {
		t.Fatalf("BuildInboundUsers(exit-1): %v", err)
	}
	for _, list := range syncLists {
		if list.Tag == "transit-v4" || list.Tag == "transit-v6" {
			t.Fatalf("BuildInboundUsers must never include transit inbound %q", list.Tag)
		}
	}
	if len(syncLists) != 2 || syncLists[0].Tag != "direct-v4" || syncLists[1].Tag != "direct-v6" {
		t.Fatalf("unexpected exit BuildInboundUsers tags: %+v", syncLists)
	}

	// Verify outbounds: egress-0 (freedom), egress-1 (socks with enforced tag egress-1), egress-2 (blackhole), block.
	outboundByTag := make(map[string]map[string]any)
	for _, rawOut := range cfg.Outbounds {
		var m map[string]any
		if err := json.Unmarshal(rawOut, &m); err != nil {
			t.Fatalf("unmarshal outbound: %v", err)
		}
		outboundByTag[m["tag"].(string)] = m
	}
	if outboundByTag["egress-0"]["protocol"] != "freedom" {
		t.Fatalf("egress-0 protocol = %v, want freedom", outboundByTag["egress-0"]["protocol"])
	}
	if outboundByTag["egress-1"]["protocol"] != "socks" || outboundByTag["egress-1"]["tag"] != "egress-1" {
		t.Fatalf("egress-1 = %+v, want socks tagged egress-1", outboundByTag["egress-1"])
	}
	if outboundByTag["egress-2"]["protocol"] != "blackhole" {
		t.Fatalf("egress-2 protocol = %v, want blackhole", outboundByTag["egress-2"]["protocol"])
	}
	if outboundByTag["block"]["protocol"] != "blackhole" {
		t.Fatalf("block protocol = %v, want blackhole", outboundByTag["block"]["protocol"])
	}

	// Verify exit routing rules: api, geoip:private, bittorrent, direct->egress-0, egress-0/1/2 (blackhole->block), catch-all block.
	rules := cfg.Routing.Rules
	if !reflect.DeepEqual(rules[0].InboundTag, []string{"api"}) || rules[0].OutboundTag != "api" {
		t.Fatalf("rule[0] = %+v", rules[0])
	}
	if !reflect.DeepEqual(rules[1].IP, []string{"geoip:private"}) || rules[1].OutboundTag != "block" {
		t.Fatalf("rule[1] = %+v", rules[1])
	}
	if !reflect.DeepEqual(rules[2].Protocol, []string{"bittorrent"}) || rules[2].OutboundTag != "block" {
		t.Fatalf("rule[2] = %+v", rules[2])
	}
	if !reflect.DeepEqual(rules[3].InboundTag, []string{"direct-v4", "direct-v6"}) || rules[3].OutboundTag != "egress-0" {
		t.Fatalf("rule[3] = %+v", rules[3])
	}
	if !reflect.DeepEqual(rules[4].User, []string{"egress-0"}) || rules[4].OutboundTag != "egress-0" {
		t.Fatalf("rule[4] = %+v", rules[4])
	}
	if !reflect.DeepEqual(rules[5].User, []string{"egress-1"}) || rules[5].OutboundTag != "egress-1" {
		t.Fatalf("rule[5] = %+v", rules[5])
	}
	if !reflect.DeepEqual(rules[6].User, []string{"egress-2"}) || rules[6].OutboundTag != "block" {
		t.Fatalf("rule[6] (blackhole slot) = %+v, want OutboundTag=block", rules[6])
	}
	last := rules[len(rules)-1]
	if last.Network != "tcp,udp" || last.OutboundTag != "block" {
		t.Fatalf("catch-all rule = %+v, want tcp,udp->block", last)
	}

	// Test exit_sni_mux == false: binds 0.0.0.0:443 and :::443 without acceptProxyProtocol.
	state.Nodes[0].ExitSNIMux = false
	cfgNoMux, err := BuildExitConfig(state, "exit-1")
	if err != nil {
		t.Fatalf("BuildExitConfig(sni_mux=false): %v", err)
	}
	for _, inb := range cfgNoMux.Inbounds {
		if inb.Tag == "direct-v4" {
			if inb.Listen != "0.0.0.0" || inb.Port != 443 || inb.StreamSettings.Sockopt != nil {
				t.Fatalf("direct-v4 (sni_mux=false) = %+v", inb)
			}
		}
		if inb.Tag == "direct-v6" {
			if inb.Listen != "::" || inb.Port != 443 || inb.StreamSettings.Sockopt == nil ||
				!inb.StreamSettings.Sockopt.V6Only || inb.StreamSettings.Sockopt.AcceptProxyProtocol {
				t.Fatalf("direct-v6 (sni_mux=false) = %+v", inb)
			}
		}
	}
}

func TestValidateExternalDestStrictFailClosed(t *testing.T) {
	clusterIPs := []netip.Addr{
		netip.MustParseAddr("192.0.2.10"),
		netip.MustParseAddr("198.51.100.10"),
		netip.MustParseAddr("2001:db8::10"),
	}

	valid := []string{
		"www.example.com:443",
		"cdn.sub.example.com:8443",
		"203.0.113.50:443",
		"[2001:db8::50]:443",
		"xn--example-9ua.com:443",
	}
	for _, dest := range valid {
		if err := ValidateExternalDest(dest, clusterIPs); err != nil {
			t.Errorf("ValidateExternalDest(%q) unexpected error: %v", dest, err)
		}
	}

	invalid := []struct {
		name string
		dest string
	}{
		{"empty", ""},
		{"whitespace", " www.example.com:443"},
		{"scheme", "https://www.example.com:443"},
		{"path", "www.example.com:443/path"},
		{"missing port", "www.example.com"},
		{"port zero", "www.example.com:0"},
		{"port overflow", "www.example.com:65536"},
		{"port leading zero", "www.example.com:0443"},
		{"port leading plus", "www.example.com:+443"},
		{"port negative", "www.example.com:-1"},
		{"loopback v4", "127.0.0.1:443"},
		{"loopback v4 other", "127.255.255.1:443"},
		{"loopback v6", "[::1]:443"},
		{"ipv4-compatible loopback", "[::127.0.0.1]:443"},
		{"ipv4-compatible rfc1918", "[::10.250.0.1]:443"},
		{"ipv4-compatible public", "[::192.0.2.50]:443"},
		{"ipv4-mapped loopback", "[::ffff:127.0.0.1]:443"},
		{"ipv4-translated siit", "[::ffff:0:192.0.2.50]:443"},
		{"rfc1918 10/8", "10.250.0.1:443"},
		{"rfc1918 172.16/12", "172.28.240.5:443"},
		{"rfc1918 192.168/16", "192.168.1.1:443"},
		{"ipv4-mapped rfc1918", "[::ffff:10.250.0.1]:443"},
		{"ula fd00", "[fd00:db8::1]:443"},
		{"ula fc00", "[fc00::1]:443"},
		{"link-local v4", "169.254.169.254:443"},
		{"link-local v6", "[fe80::1]:443"},
		{"site-local v6", "[fec0::1]:443"},
		{"6to4 relay v4", "192.88.99.1:443"},
		{"6to4 v6", "[2002:c000:0201::1]:443"},
		{"teredo v6", "[2001:0000:4136:e378:8000:63bf:3fff:fdd2]:443"},
		{"link-local v6 zone", "[fe80::1%eth0]:443"},
		{"cgnat start", "100.64.0.1:443"},
		{"cgnat end", "100.127.255.254:443"},
		{"nat64 well-known", "[64:ff9b::192.0.2.50]:443"},
		{"nat64 local-use", "[64:ff9b:1::1]:443"},
		{"multicast v4", "224.0.0.1:443"},
		{"multicast v6", "[ff02::1]:443"},
		{"unspecified v4", "0.0.0.0:443"},
		{"unspecified v6", "[::]:443"},
		{"this network", "0.1.2.3:443"},
		{"broadcast", "255.255.255.255:443"},
		{"reserved 240/4", "240.0.0.1:443"},
		{"localhost", "localhost:443"},
		{"LOCALHOST upper", "LOCALHOST:443"},
		{"sub localhost", "api.localhost:443"},
		{"dot local", "printer.local:443"},
		{"dot internal", "metadata.google.internal:443"},
		{"trailing dot bypass", "localhost.:443"},
		{"single label", "intranet:443"},
		{"short ip obfuscation", "127.1:443"},
		{"octal ip obfuscation", "0177.0.0.1:443"},
		{"cluster ipv4 relay", "192.0.2.10:443"},
		{"cluster ipv4 exit", "198.51.100.10:443"},
		{"cluster ipv6 exit", "[2001:db8::10]:443"},
		{"cluster ipv4-mapped", "[::ffff:198.51.100.10]:443"},
	}
	for _, tc := range invalid {
		if err := ValidateExternalDest(tc.dest, clusterIPs); !errors.Is(err, ErrInvalidExternalDest) {
			t.Errorf("%s (%q): err = %v, want ErrInvalidExternalDest", tc.name, tc.dest, err)
		}
	}

	// Verify external mode inside BuildRelayConfig rejects cluster IP and accepts valid external dest.
	state := sampleCluster(t)
	state.Nodes[1].RealityMode = RealityModeExternal
	state.Nodes[1].RealityDest = "198.51.100.10:443" // exit node's own IP!
	if _, err := BuildRelayConfig(state, "relay-1"); !errors.Is(err, ErrInvalidExternalDest) {
		t.Fatalf("external dest pointing to cluster exit IP err = %v, want ErrInvalidExternalDest", err)
	}

	state.Nodes[1].RealityDest = "www.example.com:443"
	cfg, err := BuildRelayConfig(state, "relay-1")
	if err != nil {
		t.Fatalf("BuildRelayConfig(external valid): %v", err)
	}
	for _, inb := range cfg.Inbounds {
		if inb.Tag == "slot-0-v4" {
			if inb.StreamSettings.RealitySettings.Dest != "www.example.com:443" {
				t.Fatalf("external dest = %q, want www.example.com:443", inb.StreamSettings.RealitySettings.Dest)
			}
		}
	}
}

func TestConfigSafetyRejections(t *testing.T) {
	// Reject cover_tls_port == apiPort (would expose loopback gRPC API via REALITY fallback).
	state := sampleCluster(t)
	state.Nodes[1].CoverTLSPort = DefaultAPIPort
	if _, err := BuildRelayConfig(state, "relay-1"); err == nil {
		t.Fatalf("expected error when cover_tls_port == apiPort")
	}

	// Reject exit cover_tls_port == direct_port when exit_sni_mux is enabled.
	state = sampleCluster(t)
	state.Nodes[0].CoverTLSPort = state.Nodes[0].DirectPort
	if _, err := BuildExitConfig(state, "exit-1"); err == nil {
		t.Fatalf("expected error when exit cover_tls_port == direct_port with exit_sni_mux")
	}

	// Reject upstream outbound with nested proxySettings or dialerProxy chains (case-insensitive).
	chainPayloads := []struct {
		name string
		raw  string
	}{
		{"top-level proxySettings", `{"protocol":"socks","proxySettings":{"tag":"other"}}`},
		{"streamSettings sockopt dialerProxy", `{"protocol":"vless","streamSettings":{"network":"tcp","sockopt":{"dialerProxy":"other"}}}`},
		{"mixed-case nested DialerProxy", `{"protocol":"vless","streamSettings":{"sockopt":{"DialerProxy":"chain"}}}`},
		{"array-nested proxySettings", `{"protocol":"socks","settings":{"servers":[{"ProxySettings":{"tag":"hop"}}]}}`},
	}
	for _, tc := range chainPayloads {
		state = sampleCluster(t)
		state.Slots[1].UpstreamOutbound = json.RawMessage(tc.raw)
		if _, err := BuildExitConfig(state, "exit-1"); err == nil {
			t.Fatalf("expected error for upstream outbound (%s)", tc.name)
		}
	}

	// Verify empty UserEntry.Status fails closed: zero inbound clients on relay and exit.
	state = sampleCluster(t)
	state.Users = []UserEntry{
		{Username: "unset-status", VLESSUUID: genUUID(t), Status: "", AssignedSlot: 0, AllowDirect: true},
	}
	relayCfg, err := BuildRelayConfig(state, "relay-1")
	if err != nil {
		t.Fatalf("BuildRelayConfig(empty user status): %v", err)
	}
	for _, inb := range relayCfg.Inbounds {
		if inb.Tag == "slot-0-v4" || inb.Tag == "slot-0-v6" {
			clients := inb.Settings.(VLESSInboundSettings).Clients
			if len(clients) != 0 {
				t.Fatalf("inbound %q has %d clients for empty status user, want 0", inb.Tag, len(clients))
			}
		}
	}
	exitCfg, err := BuildExitConfig(state, "exit-1")
	if err != nil {
		t.Fatalf("BuildExitConfig(empty user status): %v", err)
	}
	for _, inb := range exitCfg.Inbounds {
		if inb.Tag == "direct-v4" || inb.Tag == "direct-v6" {
			clients := inb.Settings.(VLESSInboundSettings).Clients
			if len(clients) != 0 {
				t.Fatalf("inbound %q has %d clients for empty status user, want 0", inb.Tag, len(clients))
			}
		}
	}

	// Reject relay without any enabled exit node.
	state = sampleCluster(t)
	state.Nodes[0].Enabled = false
	if _, err := BuildRelayConfig(state, "relay-1"); err == nil {
		t.Fatalf("expected error when no enabled exit node exists")
	}
}

func TestBuildSubscriptionEndpointsNamingBlackholeAndSNIMux(t *testing.T) {
	slots := []EgressSlot{
		{Slot: 0, Mode: SlotModeDirect, TransitUUID: genUUID(t)},
		{Slot: 1, Mode: SlotModeUpstream, TransitUUID: genUUID(t)},
		{Slot: 2, Mode: SlotModeBlackhole, TransitUUID: genUUID(t)},
	}
	activeUser := UserEntry{
		Username:     "alice",
		VLESSUUID:    genUUID(t),
		Status:       UserStatusActive,
		AssignedSlot: 0,
		AllowDirect:  true,
	}

	// 1 active relay + 1 active exit + 1 disabled relay -> labels must be "Relay" and "Exit", exit port 443.
	singleNodes := []NodeConfig{
		{
			Name:             "relay-a",
			Role:             RoleRelay,
			PublicIPv4:       "192.0.2.10",
			RealitySNI:       "r1.example.com",
			RealityPublicKey: "pk1",
			RealityShortID:   "0102",
			Enabled:          true,
		},
		{
			Name:             "relay-disabled",
			Role:             RoleRelay,
			PublicIPv4:       "192.0.2.11",
			RealitySNI:       "r2.example.com",
			RealityPublicKey: "pk2",
			RealityShortID:   "0304",
			Enabled:          false,
		},
		{
			Name:             "exit-a",
			Role:             RoleExit,
			PublicIPv4:       "198.51.100.10",
			RealitySNI:       "e1.example.com",
			RealityPublicKey: "pk3",
			RealityShortID:   "0506",
			ExitSNIMux:       true,
			DirectPort:       8443,
			Enabled:          true,
		},
	}

	eps := BuildSubscriptionEndpoints(singleNodes, slots, activeUser)
	if len(eps) != 2 {
		t.Fatalf("len(eps) = %d, want 2: %+v", len(eps), eps)
	}
	if eps[0].Label != "Relay" || eps[0].Port != 443 || eps[0].Host != "192.0.2.10" {
		t.Fatalf("eps[0] = %+v, want Relay:443", eps[0])
	}
	if eps[1].Label != "Exit" || eps[1].Port != 443 || eps[1].Host != "198.51.100.10" {
		t.Fatalf("eps[1] = %+v, want Exit:443 (public port even with exit_sni_mux)", eps[1])
	}

	// >1 active relays and >1 active exits -> "Relay 1", "Relay 2", "Exit 1", "Exit 2" (custom base supported too).
	multiNodes := []NodeConfig{
		{Name: "relay-b", Role: RoleRelay, PublicIPv4: "192.0.2.12", RealitySNI: "rb.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "relay-a", Role: RoleRelay, PublicIPv4: "192.0.2.11", RealitySNI: "ra.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "exit-b", Role: RoleExit, PublicIPv4: "198.51.100.12", HostLabelBase: "Direct", RealitySNI: "eb.example.com", RealityPublicKey: "pk", ExitSNIMux: true, DirectPort: 8443, Enabled: true},
		{Name: "exit-a", Role: RoleExit, PublicIPv4: "198.51.100.11", HostLabelBase: "Direct", RealitySNI: "ea.example.com", RealityPublicKey: "pk", ExitSNIMux: false, Enabled: true},
	}
	multiEps := BuildSubscriptionEndpoints(multiNodes, slots, activeUser)
	wantLabels := []string{"Relay 1", "Relay 2", "Direct 1", "Direct 2"}
	if len(multiEps) != len(wantLabels) {
		t.Fatalf("len(multiEps) = %d, want %d", len(multiEps), len(wantLabels))
	}
	for i, want := range wantLabels {
		if multiEps[i].Label != want {
			t.Errorf("multiEps[%d].Label = %q, want %q", i, multiEps[i].Label, want)
		}
		if multiEps[i].Port != 443 {
			t.Errorf("multiEps[%d].Port = %d, want 443", i, multiEps[i].Port)
		}
	}
	if multiEps[0].NodeName != "relay-a" || multiEps[1].NodeName != "relay-b" {
		t.Fatalf("endpoints must be sorted deterministically by node name")
	}

	// Blackhole slot NEVER published in subscriptions.
	blackholeUser := activeUser
	blackholeUser.AssignedSlot = 2
	blackholeUser.AllowDirect = false
	if bhEps := BuildSubscriptionEndpoints(singleNodes, slots, blackholeUser); len(bhEps) != 0 {
		t.Fatalf("blackhole slot user received endpoints: %+v, want empty", bhEps)
	}

	// Inactive or unset-status user ("", disabled, expired, limited) gets zero endpoints.
	for _, st := range []string{"", UserStatusDisabled, UserStatusExpired, UserStatusLimited} {
		u := activeUser
		u.Status = st
		if got := BuildSubscriptionEndpoints(singleNodes, slots, u); len(got) != 0 {
			t.Errorf("user with status %q received %d endpoints, want 0", st, len(got))
		}
	}

	// Dual-stack host produces distinct IPv4 and IPv6 labels.
	dualNodes := []NodeConfig{
		{Name: "relay-dual", Role: RoleRelay, PublicIPv4: "192.0.2.30", PublicIPv6: "2001:db8::30", RealitySNI: "dual.example.com", RealityPublicKey: "pk", Enabled: true},
	}
	dualUser := activeUser
	dualUser.AllowDirect = false
	dualEps := BuildSubscriptionEndpoints(dualNodes, slots, dualUser)
	if len(dualEps) != 2 || dualEps[0].Label != "Relay" || dualEps[0].Family != "ipv4" ||
		dualEps[1].Label != "Relay (IPv6)" || dualEps[1].Family != "ipv6" {
		t.Fatalf("dual-stack endpoints = %+v", dualEps)
	}
}

func TestDeterministicSerializationAndConfigHash(t *testing.T) {
	s1 := sampleCluster(t)

	// Build a second state with reversed nodes, users, slots, and differently-ordered upstream JSON keys.
	s2 := ClusterState{
		Nodes: []NodeConfig{s1.Nodes[1], s1.Nodes[0]},
		Users: []UserEntry{s1.Users[4], s1.Users[3], s1.Users[2], s1.Users[1], s1.Users[0]},
		Slots: []EgressSlot{
			s1.Slots[2],
			{
				Slot:             s1.Slots[1].Slot,
				Mode:             s1.Slots[1].Mode,
				TransitUUID:      s1.Slots[1].TransitUUID,
				Label:            s1.Slots[1].Label,
				UpstreamOutbound: json.RawMessage(`{ "settings": { "servers": [ { "port": 1080, "address": "203.0.113.50" } ] }, "protocol": "socks", "tag": "different" }`),
			},
			s1.Slots[0],
		},
	}

	for _, name := range []string{"relay-1", "exit-1"} {
		b1, h1, err := GenerateNodeConfig(s1, name)
		if err != nil {
			t.Fatalf("GenerateNodeConfig(s1, %q): %v", name, err)
		}
		b2, h2, err := GenerateNodeConfig(s2, name)
		if err != nil {
			t.Fatalf("GenerateNodeConfig(s2, %q): %v", name, err)
		}
		if h1 != h2 {
			t.Fatalf("non-deterministic ConfigHash for %q: %s != %s", name, h1, h2)
		}
		if string(b1) != string(b2) {
			t.Fatalf("non-deterministic JSON output for %q", name)
		}
		if ConfigHash(b1) != h1 {
			t.Fatalf("ConfigHash mismatch for %q", name)
		}
	}
}
