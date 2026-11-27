package xray

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func genUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err, "rand.Read")
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func genRealityKey(t *testing.T) string {
	t.Helper()
	var b [32]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err, "rand.Read")
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func requireVLESSClients(t *testing.T, inb InboundConfig) []VLESSClient {
	t.Helper()
	settings, ok := inb.Settings.(VLESSInboundSettings)
	require.Truef(t, ok, "inbound %q settings type = %T, want VLESSInboundSettings", inb.Tag, inb.Settings)
	return settings.Clients
}

func requireMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.Truef(t, ok, "expected map[string]any, got %T", v)
	return m
}

func requireSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	require.Truef(t, ok, "expected []any, got %T", v)
	return s
}

func requireString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	require.Truef(t, ok, "expected string, got %T", v)
	return s
}

func requireFloat64(t *testing.T, v any) float64 {
	t.Helper()
	f, ok := v.(float64)
	require.Truef(t, ok, "expected float64, got %T", v)
	return f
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
	require.NoError(t, err, "GenerateNodeConfig(relay-1)")
	assert.Len(t, hash, 64)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc), "unmarshal generated relay JSON")

	cfg, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig")

	// Verify API, stats, policy.
	assert.Equal(t, "api", cfg.API.Tag)
	assert.Equal(t, []string{"HandlerService", "StatsService", "LoggerService"}, cfg.API.Services)
	assert.True(t, cfg.Policy.Levels["0"].StatsUserUplink)
	assert.True(t, cfg.Policy.Levels["0"].StatsUserDownlink)

	// Verify inbounds: api + slot-0-v4/v6 + slot-1-v4/v6 (slot-2 blackhole MUST be absent!).
	inboundsByTag := make(map[string]InboundConfig)
	for _, inb := range cfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}
	for _, want := range []string{"api", "slot-0-v4", "slot-0-v6", "slot-1-v4", "slot-1-v6"} {
		require.Containsf(t, inboundsByTag, want, "missing relay inbound %q", want)
	}
	assert.NotContains(t, inboundsByTag, "slot-2-v4", "blackhole slot-2-v4 must not exist on relay")

	// Check api inbound on 127.0.0.1:10085.
	apiIn := inboundsByTag["api"]
	assert.Equal(t, "127.0.0.1", apiIn.Listen)
	assert.Equal(t, 10085, apiIn.Port)
	assert.Equal(t, "dokodemo-door", apiIn.Protocol)

	// Check slot-0-v4 and slot-0-v6 protocol, port, XHTTP, REALITY, v6only, active users only.
	s0v4 := inboundsByTag["slot-0-v4"]
	assert.Equal(t, "0.0.0.0", s0v4.Listen)
	assert.Equal(t, 443, s0v4.Port)
	assert.Equal(t, "vless", s0v4.Protocol)
	assert.Equal(t, "xhttp", s0v4.StreamSettings.Network)
	assert.Equal(t, "stream-one", s0v4.StreamSettings.XHTTPSettings.Mode)
	assert.Equal(t, "/xhttp", s0v4.StreamSettings.XHTTPSettings.Path)
	assert.Equal(t, "100-1000", s0v4.StreamSettings.XHTTPSettings.XPaddingBytes)
	assert.Equal(t, "reality", s0v4.StreamSettings.Security)
	assert.Equal(t, "127.0.0.1:9443", s0v4.StreamSettings.RealitySettings.Dest)
	s0Clients := requireVLESSClients(t, s0v4)
	require.Len(t, s0Clients, 1)
	assert.Equal(t, "alice", s0Clients[0].Email)

	s0v6 := inboundsByTag["slot-0-v6"]
	assert.Equal(t, "::", s0v6.Listen)
	assert.Equal(t, 443, s0v6.Port)
	require.NotNil(t, s0v6.StreamSettings.Sockopt)
	assert.True(t, s0v6.StreamSettings.Sockopt.V6Only)

	s1v4 := inboundsByTag["slot-1-v4"]
	assert.Equal(t, 4443, s1v4.Port)
	s1Clients := requireVLESSClients(t, s1v4)
	require.Len(t, s1Clients, 1)
	assert.Equal(t, "bob", s1Clients[0].Email)

	// Verify outbounds contain transit-v4, transit-v6, transit-slot-1-v4, transit-slot-1-v6, block.
	outboundByTag := make(map[string]map[string]any)
	for _, rawOut := range cfg.Outbounds {
		var m map[string]any
		require.NoError(t, json.Unmarshal(rawOut, &m), "unmarshal outbound")
		outboundByTag[requireString(t, m["tag"])] = m
	}
	for _, want := range []string{"transit-v4", "transit-v6", "transit-slot-1-v4", "transit-slot-1-v6", "block"} {
		require.Containsf(t, outboundByTag, want, "missing relay outbound %q", want)
	}
	assert.Equal(t, "blackhole", outboundByTag["block"]["protocol"])

	// Verify fail-closed routing strategy and rules ordering.
	assert.Equal(t, "IPOnDemand", cfg.Routing.DomainStrategy)
	rules := cfg.Routing.Rules
	require.GreaterOrEqual(t, len(rules), 7)
	assert.Equal(t, []string{"api"}, rules[0].InboundTag)
	assert.Equal(t, "api", rules[0].OutboundTag)
	assert.Equal(t, blockedPrivateDomains, rules[1].Domain)
	assert.Equal(t, "block", rules[1].OutboundTag)
	assert.Equal(t, blockedPrivateCIDRs, rules[2].IP)
	assert.Equal(t, "block", rules[2].OutboundTag)
	assert.Equal(t, []string{"bittorrent"}, rules[3].Protocol)
	assert.Equal(t, "block", rules[3].OutboundTag)
	last := rules[len(rules)-1]
	assert.Equal(t, "tcp,udp", last.Network)
	assert.Equal(t, "block", last.OutboundTag)
}

func TestExitConfigGenerationSNIMuxAndFailClosedRouting(t *testing.T) {
	state := sampleCluster(t)
	cfg, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig(sni_mux=true)")

	inboundsByTag := make(map[string]InboundConfig)
	for _, inb := range cfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}

	// Verify transit-v4 and transit-v6 contain static egress-0, egress-1, egress-2 clients.
	t4 := inboundsByTag["transit-v4"]
	assert.Equal(t, "0.0.0.0", t4.Listen)
	assert.Equal(t, 8444, t4.Port)
	tClients := requireVLESSClients(t, t4)
	require.Len(t, tClients, 3)
	assert.Equal(t, "egress-0", tClients[0].Email)
	assert.Equal(t, state.Slots[0].TransitUUID, tClients[0].ID)
	assert.Equal(t, "egress-1", tClients[1].Email)
	assert.Equal(t, state.Slots[1].TransitUUID, tClients[1].ID)
	assert.Equal(t, "egress-2", tClients[2].Email)
	assert.Equal(t, state.Slots[2].TransitUUID, tClients[2].ID)

	t6 := inboundsByTag["transit-v6"]
	assert.Equal(t, "::", t6.Listen)
	assert.Equal(t, 8444, t6.Port)
	require.NotNil(t, t6.StreamSettings.Sockopt)
	assert.True(t, t6.StreamSettings.Sockopt.V6Only)

	// Verify exit_sni_mux=true direct inbounds bind loopback with acceptProxyProtocol=true.
	d4 := inboundsByTag["direct-v4"]
	assert.Equal(t, "127.0.0.1", d4.Listen)
	assert.Equal(t, 8443, d4.Port)
	require.NotNil(t, d4.StreamSettings.Sockopt)
	assert.True(t, d4.StreamSettings.Sockopt.AcceptProxyProtocol)

	d6 := inboundsByTag["direct-v6"]
	assert.Equal(t, "::1", d6.Listen)
	assert.Equal(t, 8443, d6.Port)
	require.NotNil(t, d6.StreamSettings.Sockopt)
	assert.True(t, d6.StreamSettings.Sockopt.V6Only)
	assert.True(t, d6.StreamSettings.Sockopt.AcceptProxyProtocol)

	// Only active users with AllowDirect=true (alice) should appear in direct inbounds.
	dClients := requireVLESSClients(t, d4)
	require.Len(t, dClients, 1)
	assert.Equal(t, "alice", dClients[0].Email)

	// Verify BuildInboundUsers NEVER returns transit-v4 / transit-v6.
	syncLists, err := BuildInboundUsers(state, "exit-1")
	require.NoError(t, err, "BuildInboundUsers(exit-1)")
	for _, list := range syncLists {
		assert.NotEqual(t, "transit-v4", list.Tag, "BuildInboundUsers must never include transit inbound")
		assert.NotEqual(t, "transit-v6", list.Tag, "BuildInboundUsers must never include transit inbound")
	}
	require.Len(t, syncLists, 2)
	assert.Equal(t, "direct-v4", syncLists[0].Tag)
	assert.Equal(t, "direct-v6", syncLists[1].Tag)

	// Verify outbounds: egress-0 (freedom), egress-1 (socks with enforced tag egress-1), egress-2 (blackhole), block.
	outboundByTag := make(map[string]map[string]any)
	for _, rawOut := range cfg.Outbounds {
		var m map[string]any
		require.NoError(t, json.Unmarshal(rawOut, &m), "unmarshal outbound")
		outboundByTag[requireString(t, m["tag"])] = m
	}
	assert.Equal(t, "freedom", outboundByTag["egress-0"]["protocol"])
	assert.Equal(t, "socks", outboundByTag["egress-1"]["protocol"])
	assert.Equal(t, "egress-1", outboundByTag["egress-1"]["tag"])
	assert.Equal(t, "blackhole", outboundByTag["egress-2"]["protocol"])
	assert.Equal(t, "blackhole", outboundByTag["block"]["protocol"])

	// Verify exit routing strategy and rules: api, blocked domains, explicit private CIDRs, bittorrent, direct->egress-0, egress-0/1/2 (blackhole->block), catch-all block.
	assert.Equal(t, "IPOnDemand", cfg.Routing.DomainStrategy)
	rules := cfg.Routing.Rules
	assert.Equal(t, []string{"api"}, rules[0].InboundTag)
	assert.Equal(t, "api", rules[0].OutboundTag)
	assert.Equal(t, blockedPrivateDomains, rules[1].Domain)
	assert.Equal(t, "block", rules[1].OutboundTag)
	assert.Equal(t, blockedPrivateCIDRs, rules[2].IP)
	assert.Equal(t, "block", rules[2].OutboundTag)
	assert.Equal(t, []string{"bittorrent"}, rules[3].Protocol)
	assert.Equal(t, "block", rules[3].OutboundTag)
	assert.Equal(t, []string{"direct-v4", "direct-v6"}, rules[4].InboundTag)
	assert.Equal(t, "egress-0", rules[4].OutboundTag)
	assert.Equal(t, []string{"egress-0"}, rules[5].User)
	assert.Equal(t, "egress-0", rules[5].OutboundTag)
	assert.Equal(t, []string{"egress-1"}, rules[6].User)
	assert.Equal(t, "egress-1", rules[6].OutboundTag)
	assert.Equal(t, []string{"egress-2"}, rules[7].User)
	assert.Equal(t, "block", rules[7].OutboundTag)
	last := rules[len(rules)-1]
	assert.Equal(t, "tcp,udp", last.Network)
	assert.Equal(t, "block", last.OutboundTag)

	// Test exit_sni_mux == false: binds 0.0.0.0:443 and :::443 without acceptProxyProtocol.
	state.Nodes[0].ExitSNIMux = false
	cfgNoMux, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig(sni_mux=false)")
	for _, inb := range cfgNoMux.Inbounds {
		if inb.Tag == "direct-v4" {
			assert.Equal(t, "0.0.0.0", inb.Listen)
			assert.Equal(t, 443, inb.Port)
			assert.Nil(t, inb.StreamSettings.Sockopt)
		}
		if inb.Tag == "direct-v6" {
			assert.Equal(t, "::", inb.Listen)
			assert.Equal(t, 443, inb.Port)
			require.NotNil(t, inb.StreamSettings.Sockopt)
			assert.True(t, inb.StreamSettings.Sockopt.V6Only)
			assert.False(t, inb.StreamSettings.Sockopt.AcceptProxyProtocol)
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
		require.NoErrorf(t, ValidateExternalDest(dest, clusterIPs), "ValidateExternalDest(%q)", dest)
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
		require.ErrorIsf(t, ValidateExternalDest(tc.dest, clusterIPs), ErrInvalidExternalDest, "%s (%q)", tc.name, tc.dest)
	}

	// Verify external mode inside BuildRelayConfig rejects cluster IP and accepts valid external dest.
	state := sampleCluster(t)
	state.Nodes[1].RealityMode = RealityModeExternal
	state.Nodes[1].RealityDest = "198.51.100.10:443" // exit node's own IP!
	_, err := BuildRelayConfig(state, "relay-1")
	require.ErrorIs(t, err, ErrInvalidExternalDest, "external dest pointing to cluster exit IP")

	state.Nodes[1].RealityDest = "www.example.com:443"
	cfg, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig(external valid)")
	for _, inb := range cfg.Inbounds {
		if inb.Tag == "slot-0-v4" {
			assert.Equal(t, "www.example.com:443", inb.StreamSettings.RealitySettings.Dest)
		}
	}
}

func TestConfigSafetyRejections(t *testing.T) {
	// Reject cover_tls_port == apiPort (would expose loopback gRPC API via REALITY fallback).
	state := sampleCluster(t)
	state.Nodes[1].CoverTLSPort = DefaultAPIPort
	_, err := BuildRelayConfig(state, "relay-1")
	require.Error(t, err, "expected error when cover_tls_port == apiPort")

	// Reject exit cover_tls_port == direct_port when exit_sni_mux is enabled.
	state = sampleCluster(t)
	state.Nodes[0].CoverTLSPort = state.Nodes[0].DirectPort
	_, err = BuildExitConfig(state, "exit-1")
	require.Error(t, err, "expected error when exit cover_tls_port == direct_port with exit_sni_mux")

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
		_, err := BuildExitConfig(state, "exit-1")
		require.Errorf(t, err, "expected error for upstream outbound (%s)", tc.name)
	}

	// Verify empty UserEntry.Status fails closed: zero inbound clients on relay and exit.
	state = sampleCluster(t)
	state.Users = []UserEntry{
		{Username: "unset-status", VLESSUUID: genUUID(t), Status: "", AssignedSlot: 0, AllowDirect: true},
	}
	relayCfg, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig(empty user status)")
	for _, inb := range relayCfg.Inbounds {
		if inb.Tag == "slot-0-v4" || inb.Tag == "slot-0-v6" {
			clients := requireVLESSClients(t, inb)
			assert.Emptyf(t, clients, "inbound %q for empty status user", inb.Tag)
		}
	}
	exitCfg, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig(empty user status)")
	for _, inb := range exitCfg.Inbounds {
		if inb.Tag == "direct-v4" || inb.Tag == "direct-v6" {
			clients := requireVLESSClients(t, inb)
			assert.Emptyf(t, clients, "inbound %q for empty status user", inb.Tag)
		}
	}

	// Reject relay without any enabled exit node.
	state = sampleCluster(t)
	state.Nodes[0].Enabled = false
	_, err = BuildRelayConfig(state, "relay-1")
	require.Error(t, err, "expected error when no enabled exit node exists")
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
	require.Len(t, eps, 2)
	assert.Equal(t, "Relay", eps[0].Label)
	assert.Equal(t, 443, eps[0].Port)
	assert.Equal(t, "192.0.2.10", eps[0].Host)
	assert.Equal(t, "Exit", eps[1].Label)
	assert.Equal(t, 443, eps[1].Port)
	assert.Equal(t, "198.51.100.10", eps[1].Host)

	// >1 active relays and >1 active exits -> "Relay 1", "Relay 2", "Exit 1", "Exit 2" (custom base supported too).
	multiNodes := []NodeConfig{
		{Name: "relay-b", Role: RoleRelay, PublicIPv4: "192.0.2.12", RealitySNI: "rb.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "relay-a", Role: RoleRelay, PublicIPv4: "192.0.2.11", RealitySNI: "ra.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "exit-b", Role: RoleExit, PublicIPv4: "198.51.100.12", HostLabelBase: "Direct", RealitySNI: "eb.example.com", RealityPublicKey: "pk", ExitSNIMux: true, DirectPort: 8443, Enabled: true},
		{Name: "exit-a", Role: RoleExit, PublicIPv4: "198.51.100.11", HostLabelBase: "Direct", RealitySNI: "ea.example.com", RealityPublicKey: "pk", ExitSNIMux: false, Enabled: true},
	}
	multiEps := BuildSubscriptionEndpoints(multiNodes, slots, activeUser)
	wantLabels := []string{"Relay 1", "Relay 2", "Direct 1", "Direct 2"}
	require.Len(t, multiEps, len(wantLabels))
	for i, want := range wantLabels {
		assert.Equal(t, want, multiEps[i].Label)
		assert.Equal(t, 443, multiEps[i].Port)
	}
	assert.Equal(t, "relay-a", multiEps[0].NodeName)
	assert.Equal(t, "relay-b", multiEps[1].NodeName)

	// Blackhole slot NEVER published in subscriptions.
	blackholeUser := activeUser
	blackholeUser.AssignedSlot = 2
	blackholeUser.AllowDirect = false
	assert.Empty(t, BuildSubscriptionEndpoints(singleNodes, slots, blackholeUser), "blackhole slot user must receive no endpoints")

	// Inactive or unset-status user ("", disabled, expired, limited) gets zero endpoints.
	for _, st := range []string{"", UserStatusDisabled, UserStatusExpired, UserStatusLimited} {
		u := activeUser
		u.Status = st
		assert.Emptyf(t, BuildSubscriptionEndpoints(singleNodes, slots, u), "user with status %q", st)
	}

	// Dual-stack host produces distinct IPv4 and IPv6 labels.
	dualNodes := []NodeConfig{
		{Name: "relay-dual", Role: RoleRelay, PublicIPv4: "192.0.2.30", PublicIPv6: "2001:db8::30", RealitySNI: "dual.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "exit-dual", Role: RoleExit, PublicIPv4: "198.51.100.30", RealitySNI: "exit-dual.example.com", RealityPublicKey: "pk", Enabled: true},
	}
	dualUser := activeUser
	dualUser.AllowDirect = false
	dualEps := BuildSubscriptionEndpoints(dualNodes, slots, dualUser)
	require.Len(t, dualEps, 2)
	assert.Equal(t, "Relay", dualEps[0].Label)
	assert.Equal(t, "ipv4", dualEps[0].Family)
	assert.Equal(t, "Relay (IPv6)", dualEps[1].Label)
	assert.Equal(t, "ipv6", dualEps[1].Family)

	// When PublicDomain is configured on a node, subscriptions use the domain instead of raw IPv4/IPv6.
	domainNodes := []NodeConfig{
		{Name: "relay-dom", Role: RoleRelay, PublicIPv4: "192.0.2.40", PublicIPv6: "2001:db8::40", PublicDomain: "relay.example.com", RealitySNI: "sni.example.com", RealityPublicKey: "pk", Enabled: true},
		{Name: "exit-dom", Role: RoleExit, PublicIPv4: "198.51.100.40", PublicDomain: "exit.example.com", RealitySNI: "exit-sni.example.com", RealityPublicKey: "pk", Enabled: true},
	}
	domEps := BuildSubscriptionEndpoints(domainNodes, slots, activeUser)
	require.Len(t, domEps, 2)
	assert.Equal(t, "Relay", domEps[0].Label)
	assert.Equal(t, "relay.example.com", domEps[0].Host)
	assert.Empty(t, domEps[0].Family)
	assert.Equal(t, "Exit", domEps[1].Label)
	assert.Equal(t, "exit.example.com", domEps[1].Host)
	assert.Empty(t, domEps[1].Family)

	// ValidatePublicDomain accepts clean hostnames and rejects IPs, schemes, ports, and invalid labels.
	normDom, err := ValidatePublicDomain("  Relay.Example.COM ")
	require.NoError(t, err)
	assert.Equal(t, "relay.example.com", normDom)
	emptyDom, err := ValidatePublicDomain("   ")
	require.NoError(t, err)
	assert.Empty(t, emptyDom)
	for _, bad := range []string{"198.51.100.10", "2001:db8::1", "https://relay.example.com", "relay.example.com:443", "localhost", "bad domain.example.com", "\r\nrelay.example.com", "relay.example.com\t"} {
		_, err := ValidatePublicDomain(bad)
		require.Errorf(t, err, "ValidatePublicDomain(%q)", bad)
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
		require.NoErrorf(t, err, "GenerateNodeConfig(s1, %q)", name)
		b2, h2, err := GenerateNodeConfig(s2, name)
		require.NoErrorf(t, err, "GenerateNodeConfig(s2, %q)", name)
		assert.Equalf(t, h1, h2, "non-deterministic ConfigHash for %q", name)
		assert.Equalf(t, string(b1), string(b2), "non-deterministic JSON output for %q", name)
		assert.Equalf(t, h1, ConfigHash(b1), "ConfigHash mismatch for %q", name)
	}
}

func TestRoutingIPOnDemandBlocklistsAndOrdering(t *testing.T) {
	wantDomains := []string{
		"localhost",
		"domain:localhost",
		"domain:local",
		"domain:internal",
		"domain:localdomain",
		"domain:arpa",
		"domain:home.arpa",
		"ip6-localhost",
		"ip6-loopback",
	}
	wantCIDRs := []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.88.99.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/96",
		"::ffff:0:0:0/96",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2002::/16",
		"fc00::/7",
		"fe80::/10",
		"fec0::/10",
		"ff00::/8",
	}

	mustBlockIPs := []string{
		"0.0.0.1",
		"10.250.0.1",
		"100.64.0.1",
		"100.127.255.254",
		"127.0.0.1",
		"169.254.169.254",
		"172.28.240.1",
		"192.0.0.1",
		"192.88.99.1",
		"192.168.1.1",
		"198.18.0.1",
		"224.0.0.1",
		"240.0.0.1",
		"255.255.255.255",
		"::",
		"::1",
		"::127.0.0.1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
		"::ffff:0:192.0.2.1",
		"64:ff9b::192.0.2.1",
		"64:ff9b:1::1",
		"100::1",
		"2001::1",
		"2002:c000:0201::1",
		"fd00:db8::1",
		"fe80::1",
		"fec0::1",
		"ff02::1",
	}
	mustAllowPublicIPs := []string{
		"192.0.2.10",
		"198.51.100.10",
		"203.0.113.50",
		"2001:db8::50",
	}

	state := sampleCluster(t)
	for _, nodeName := range []string{"relay-1", "exit-1"} {
		t.Run(nodeName, func(t *testing.T) {
			raw, _, err := GenerateNodeConfig(state, nodeName)
			require.NoErrorf(t, err, "GenerateNodeConfig(%q)", nodeName)

			// Round-trip through JSON to verify exact serialized routing schema.
			var parsed struct {
				Routing RoutingConfig `json:"routing"`
			}
			require.NoErrorf(t, json.Unmarshal(raw, &parsed), "unmarshal generated config for %q", nodeName)
			assert.Equal(t, "IPOnDemand", parsed.Routing.DomainStrategy)

			rules := parsed.Routing.Rules
			apiIdx := -1
			domainBlockIdx := -1
			ipBlockIdx := -1
			btBlockIdx := -1
			firstForwardIdx := -1
			catchAllIdx := -1

			for i, r := range rules {
				switch {
				case reflect.DeepEqual(r.InboundTag, []string{"api"}) && r.OutboundTag == "api":
					if apiIdx == -1 {
						apiIdx = i
					}
				case len(r.Domain) > 0 && r.OutboundTag == "block":
					if domainBlockIdx == -1 {
						domainBlockIdx = i
					}
				case len(r.IP) > 0 && r.OutboundTag == "block":
					if ipBlockIdx == -1 {
						ipBlockIdx = i
					}
				case reflect.DeepEqual(r.Protocol, []string{"bittorrent"}) && r.OutboundTag == "block":
					if btBlockIdx == -1 {
						btBlockIdx = i
					}
				case len(r.InboundTag) > 0:
					if firstForwardIdx == -1 {
						firstForwardIdx = i
					}
				case r.Network == "tcp,udp" && r.OutboundTag == "block":
					catchAllIdx = i
				}
			}

			require.Equal(t, 0, apiIdx, "api rule index")
			require.GreaterOrEqual(t, domainBlockIdx, 0)
			require.GreaterOrEqual(t, ipBlockIdx, 0)
			require.GreaterOrEqual(t, btBlockIdx, 0)
			require.GreaterOrEqual(t, firstForwardIdx, 0)
			require.Equal(t, len(rules)-1, catchAllIdx)

			assert.Less(t, apiIdx, domainBlockIdx)
			assert.Less(t, domainBlockIdx, ipBlockIdx)
			assert.Less(t, ipBlockIdx, firstForwardIdx)
			assert.Less(t, btBlockIdx, firstForwardIdx)
			assert.Less(t, firstForwardIdx, catchAllIdx)

			assert.Equal(t, wantDomains, rules[domainBlockIdx].Domain)
			assert.Equal(t, wantCIDRs, rules[ipBlockIdx].IP)

			var prefixes []netip.Prefix
			for _, cidr := range rules[ipBlockIdx].IP {
				assert.Falsef(t, strings.HasPrefix(cidr, "geoip:"), "%s IP block rule must not depend on geoip.dat (found %q)", nodeName, cidr)
				pfx, err := netip.ParsePrefix(cidr)
				require.NoErrorf(t, err, "%s invalid CIDR %q in IP block rule", nodeName, cidr)
				if stdIP := net.ParseIP(pfx.Addr().String()); stdIP != nil && stdIP.To4() != nil {
					assert.LessOrEqualf(t, pfx.Bits(), 32, "%s CIDR %q is rejected by Xray common/geodata (IPv4-mapped prefix > 32)", nodeName, cidr)
				}
				prefixes = append(prefixes, pfx)
			}

			for _, rawIP := range mustBlockIPs {
				// Xray-core's common/geodata unmaps IPv4-mapped IPv6 addresses to IPv4 before CIDR matching.
				addr := netip.MustParseAddr(rawIP).Unmap()
				matched := false
				for _, pfx := range prefixes {
					if pfx.Contains(addr) {
						matched = true
						break
					}
				}
				assert.Truef(t, matched, "%s blocked CIDR list does not cover dangerous IP %s", nodeName, rawIP)
			}

			for _, rawIP := range mustAllowPublicIPs {
				addr := netip.MustParseAddr(rawIP)
				for _, pfx := range prefixes {
					assert.Falsef(t, pfx.Contains(addr), "%s blocked CIDR %s unexpectedly blocks public test IP %s", nodeName, pfx, rawIP)
				}
			}
		})
	}

	// Verify returned rules carry defensive slice copies and cannot mutate package defaults.
	cfg1, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig")
	cfg1.Routing.Rules[1].Domain[0] = "mutated.example.com"
	cfg1.Routing.Rules[2].IP[0] = "203.0.113.0/24"

	cfg2, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig second call")
	assert.Equal(t, wantDomains, cfg2.Routing.Rules[1].Domain, "package domain blocklist was mutated")
	assert.Equal(t, wantCIDRs, cfg2.Routing.Rules[2].IP, "package CIDR blocklist was mutated")
}

func TestValidateExternalDestWithResolver(t *testing.T) {
	clusterIPs := []netip.Addr{
		netip.MustParseAddr("192.0.2.10"),
		netip.MustParseAddr("198.51.100.10"),
		netip.MustParseAddr("2001:db8::10"),
	}
	pubV4 := netip.MustParseAddr("203.0.113.50")
	pubV6 := netip.MustParseAddr("2001:db8::50")

	t.Run("public hostname with public IPv4 and IPv6 answers passes", func(t *testing.T) {
		var gotHost string
		calls := 0
		resolver := func(_ context.Context, host string) ([]netip.Addr, error) {
			calls++
			gotHost = host
			return []netip.Addr{pubV4, pubV6}, nil
		}
		require.NoError(t, ValidateExternalDestWithResolver(context.Background(), "WWW.Example.COM:443", clusterIPs, resolver))
		assert.Equal(t, 1, calls)
		assert.Equal(t, "www.example.com", gotHost)
	})

	t.Run("public IPv4-mapped answer from net.ParseIP unmaps and passes", func(t *testing.T) {
		mappedPub, ok := netip.AddrFromSlice(net.ParseIP("203.0.113.50"))
		require.True(t, ok)
		require.True(t, mappedPub.Is4In6())
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{mappedPub}, nil
		}
		require.NoError(t, ValidateExternalDestWithResolver(context.Background(), "cdn.example.com:443", clusterIPs, resolver))
	})

	t.Run("literal public IP skips resolver", func(t *testing.T) {
		calls := 0
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			calls++
			return nil, errors.New("resolver must not be called for IP literal")
		}
		for _, dest := range []string{"203.0.113.50:443", "[2001:db8::50]:443"} {
			require.NoErrorf(t, ValidateExternalDestWithResolver(context.Background(), dest, clusterIPs, resolver), "ValidateExternalDestWithResolver(%q)", dest)
		}
		assert.Zero(t, calls, "resolver called for IP literals")
	})

	t.Run("syntactically invalid dest fails before resolver", func(t *testing.T) {
		calls := 0
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			calls++
			return []netip.Addr{pubV4}, nil
		}
		for _, dest := range []string{"localhost:443", "127.0.0.1:443", "metadata.google.internal:80", "bad"} {
			require.ErrorIsf(t, ValidateExternalDestWithResolver(context.Background(), dest, clusterIPs, resolver), ErrInvalidExternalDest, "ValidateExternalDestWithResolver(%q)", dest)
		}
		assert.Zero(t, calls, "resolver called for syntactically invalid dests")
	})

	t.Run("nil resolver falls back to syntactic check", func(t *testing.T) {
		require.NoError(t, ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, nil))
		require.ErrorIs(t, ValidateExternalDestWithResolver(context.Background(), "127.0.0.1:443", clusterIPs, nil), ErrInvalidExternalDest)
	})

	t.Run("nil context is handled safely", func(t *testing.T) {
		resolver := func(ctx context.Context, _ string) ([]netip.Addr, error) {
			if ctx == nil {
				return nil, errors.New("received nil context")
			}
			return []netip.Addr{pubV4}, nil
		}
		var nilCtx context.Context
		require.NoError(t, ValidateExternalDestWithResolver(nilCtx, "www.example.com:443", clusterIPs, resolver))
	})

	t.Run("resolver error fails closed", func(t *testing.T) {
		dnsErr := errors.New("dns lookup failed")
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			return nil, dnsErr
		}
		err := ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, resolver)
		require.ErrorIs(t, err, ErrInvalidExternalDest)
		require.ErrorIs(t, err, dnsErr)
	})

	t.Run("empty or nil resolver result fails closed", func(t *testing.T) {
		for _, empty := range [][]netip.Addr{nil, {}} {
			resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
				return empty, nil
			}
			require.ErrorIsf(t, ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, resolver), ErrInvalidExternalDest, "empty DNS result (%v)", empty)
		}
	})

	t.Run("canceled context fails closed without calling resolver", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		calls := 0
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			calls++
			return []netip.Addr{pubV4}, nil
		}
		err := ValidateExternalDestWithResolver(ctx, "www.example.com:443", clusterIPs, resolver)
		require.ErrorIs(t, err, ErrInvalidExternalDest)
		require.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, calls, "resolver called on canceled context")
	})

	forbiddenAnswers := []struct {
		name string
		addr netip.Addr
	}{
		{"loopback v4", netip.MustParseAddr("127.0.0.1")},
		{"loopback v6", netip.MustParseAddr("::1")},
		{"imds link-local v4", netip.MustParseAddr("169.254.169.254")},
		{"link-local v6", netip.MustParseAddr("fe80::1")},
		{"rfc1918 10/8", netip.MustParseAddr("10.250.0.1")},
		{"rfc1918 172.16/12", netip.MustParseAddr("172.28.240.1")},
		{"rfc1918 192.168/16", netip.MustParseAddr("192.168.1.1")},
		{"cgnat", netip.MustParseAddr("100.64.0.1")},
		{"ula", netip.MustParseAddr("fd00:db8::1")},
		{"nat64 well-known", netip.MustParseAddr("64:ff9b::192.0.2.50")},
		{"nat64 local-use", netip.MustParseAddr("64:ff9b:1::1")},
		{"ipv4-mapped loopback", netip.MustParseAddr("::ffff:127.0.0.1")},
		{"ipv4-mapped imds", netip.MustParseAddr("::ffff:169.254.169.254")},
		{"ipv4-mapped rfc1918", netip.MustParseAddr("::ffff:10.250.0.1")},
		{"ipv4-translated siit", netip.MustParseAddr("::ffff:0:192.0.2.50")},
		{"cluster ipv4 relay", netip.MustParseAddr("192.0.2.10")},
		{"cluster ipv4 exit", netip.MustParseAddr("198.51.100.10")},
		{"cluster ipv6 exit", netip.MustParseAddr("2001:db8::10")},
		{"cluster ipv4-mapped", netip.MustParseAddr("::ffff:198.51.100.10")},
		{"unspecified v4", netip.MustParseAddr("0.0.0.0")},
		{"unspecified v6", netip.MustParseAddr("::")},
		{"multicast v4", netip.MustParseAddr("224.0.0.1")},
		{"multicast v6", netip.MustParseAddr("ff02::1")},
		{"reserved 240/4", netip.MustParseAddr("240.0.0.1")},
		{"invalid zero addr", netip.Addr{}},
		{"scoped public v6", netip.MustParseAddr("2001:db8::50%eth0")},
	}

	for _, tc := range forbiddenAnswers {
		t.Run("rejects solo "+tc.name, func(t *testing.T) {
			resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
				return []netip.Addr{tc.addr}, nil
			}
			require.ErrorIsf(t, ValidateExternalDestWithResolver(context.Background(), "rebind.example.com:443", clusterIPs, resolver), ErrInvalidExternalDest, "solo %s (%v)", tc.name, tc.addr)
		})
		t.Run("rejects mixed public plus "+tc.name, func(t *testing.T) {
			resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
				return []netip.Addr{pubV4, tc.addr, pubV6}, nil
			}
			require.ErrorIsf(t, ValidateExternalDestWithResolver(context.Background(), "dual.example.com:443", clusterIPs, resolver), ErrInvalidExternalDest, "mixed %s (%v)", tc.name, tc.addr)
		})
	}
}

func TestClientTransportVisionAndXHTTP(t *testing.T) {
	// 1. Relay in vision mode: client inbounds use tcp + reality + flow=xtls-rprx-vision (no xhttpSettings),
	//    while relay->exit transit outbounds stay strictly xhttp + reality with empty flow.
	state := sampleCluster(t)
	state.Nodes[1].ClientTransport = ClientTransportVision

	relayCfg, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig(vision)")
	inboundsByTag := make(map[string]InboundConfig)
	for _, inb := range relayCfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}
	for _, tag := range []string{"slot-0-v4", "slot-0-v6", "slot-1-v4", "slot-1-v6"} {
		inb, ok := inboundsByTag[tag]
		require.Truef(t, ok, "missing relay vision inbound %q", tag)
		assert.Equal(t, "tcp", inb.StreamSettings.Network)
		assert.Nil(t, inb.StreamSettings.XHTTPSettings)
		assert.Equal(t, "reality", inb.StreamSettings.Security)
		assert.NotNil(t, inb.StreamSettings.RealitySettings)
		if strings.HasSuffix(tag, "-v6") {
			require.NotNil(t, inb.StreamSettings.Sockopt)
			assert.True(t, inb.StreamSettings.Sockopt.V6Only)
		}
		clients := requireVLESSClients(t, inb)
		assert.NotEmptyf(t, clients, "%s expected >= 1 client", tag)
		for _, c := range clients {
			assert.Equalf(t, VLESSFlowVision, c.Flow, "%s client %q", tag, c.Email)
		}
	}

	// Verify relay->exit transit outbounds remain strictly on xhttp without flow.
	for _, rawOut := range relayCfg.Outbounds {
		var ob map[string]any
		require.NoError(t, json.Unmarshal(rawOut, &ob), "unmarshal relay outbound")
		if ob["protocol"] != "vless" {
			continue
		}
		ss := requireMap(t, ob["streamSettings"])
		assert.Equal(t, "xhttp", ss["network"])
		assert.NotNil(t, ss["xhttpSettings"])
		assert.Equal(t, "reality", ss["security"])
		settings := requireMap(t, ob["settings"])
		vnext := requireSlice(t, settings["vnext"])
		vnext0 := requireMap(t, vnext[0])
		users := requireSlice(t, vnext0["users"])
		user0 := requireMap(t, users[0])
		assert.NotContains(t, user0, "flow", "relay transit outbound must not set flow")
	}

	// 2. Exit in vision mode: direct-v4/v6 use tcp + reality + vision flow + preserved sockopt,
	//    while transit-v4/v6 remain strictly xhttp + reality with empty client flow.
	state.Nodes[0].ClientTransport = ClientTransportVision
	exitCfg, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig(vision)")
	exitInbounds := make(map[string]InboundConfig)
	for _, inb := range exitCfg.Inbounds {
		exitInbounds[inb.Tag] = inb
	}
	for _, tag := range []string{"direct-v4", "direct-v6"} {
		inb := exitInbounds[tag]
		assert.Equal(t, "tcp", inb.StreamSettings.Network)
		assert.Nil(t, inb.StreamSettings.XHTTPSettings)
		assert.Equal(t, "reality", inb.StreamSettings.Security)
		require.NotNil(t, inb.StreamSettings.Sockopt)
		assert.True(t, inb.StreamSettings.Sockopt.AcceptProxyProtocol)
		if tag == "direct-v6" {
			assert.True(t, inb.StreamSettings.Sockopt.V6Only)
		}
		clients := requireVLESSClients(t, inb)
		require.Len(t, clients, 1)
		assert.Equal(t, VLESSFlowVision, clients[0].Flow)
	}
	for _, tag := range []string{"transit-v4", "transit-v6"} {
		inb := exitInbounds[tag]
		assert.Equal(t, "xhttp", inb.StreamSettings.Network)
		assert.NotNil(t, inb.StreamSettings.XHTTPSettings)
		for _, c := range requireVLESSClients(t, inb) {
			assert.Emptyf(t, c.Flow, "exit %s client %q must have empty flow", tag, c.Email)
		}
	}

	// 3. BuildInboundUsers populates Flow="xtls-rprx-vision" on vision nodes and "" on xhttp nodes.
	visionRelayUsers, err := BuildInboundUsers(state, "relay-1")
	require.NoError(t, err, "BuildInboundUsers(relay-1, vision)")
	for _, list := range visionRelayUsers {
		for _, u := range list.Users {
			assert.Equalf(t, VLESSFlowVision, u.Flow, "BuildInboundUsers relay %s user %q", list.Tag, u.Email)
		}
	}
	visionExitUsers, err := BuildInboundUsers(state, "exit-1")
	require.NoError(t, err, "BuildInboundUsers(exit-1, vision)")
	for _, list := range visionExitUsers {
		for _, u := range list.Users {
			assert.Equalf(t, VLESSFlowVision, u.Flow, "BuildInboundUsers exit %s user %q", list.Tag, u.Email)
		}
	}

	// Default (xhttp) leaves client Flow empty and omits "flow" in marshaled JSON.
	xhttpState := sampleCluster(t)
	xhttpRaw, _, err := GenerateNodeConfig(xhttpState, "relay-1")
	require.NoError(t, err, "GenerateNodeConfig(relay-1, xhttp)")
	assert.NotContains(t, string(xhttpRaw), `"flow"`, "xhttp relay JSON must omit empty flow field")

	xhttpUsers, err := BuildInboundUsers(xhttpState, "relay-1")
	require.NoError(t, err, "BuildInboundUsers(relay-1, xhttp)")
	for _, list := range xhttpUsers {
		for _, u := range list.Users {
			assert.Emptyf(t, u.Flow, "xhttp BuildInboundUsers %s user %q", list.Tag, u.Email)
		}
	}

	// 4. Subscription endpoints carry Transport="tcp", Flow="xtls-rprx-vision" for vision
	//    and Transport="xhttp", Flow="" for xhttp/default.
	eps := BuildSubscriptionEndpoints(state.Nodes, state.Slots, state.Users[0])
	require.Len(t, eps, 4)
	for _, ep := range eps {
		assert.Equal(t, "tcp", ep.Transport)
		assert.Equal(t, VLESSFlowVision, ep.Flow)
		assert.Empty(t, ep.XHTTPPath)
		assert.Empty(t, ep.XHTTPMode)
		assert.Empty(t, ep.XPaddingBytes)
	}
	xhttpEps := BuildSubscriptionEndpoints(xhttpState.Nodes, xhttpState.Slots, xhttpState.Users[0])
	for _, ep := range xhttpEps {
		assert.Equal(t, ClientTransportXHTTP, ep.Transport)
		assert.Empty(t, ep.Flow)
		assert.Equal(t, DefaultXHTTPPath, ep.XHTTPPath)
		assert.Equal(t, DefaultXHTTPMode, ep.XHTTPMode)
		assert.Equal(t, DefaultXPaddingBytes, ep.XPaddingBytes)
	}

	// 5. Invalid ClientTransport fails closed everywhere.
	for _, bad := range []string{"tcp", "ws", "grpc", "VISION", " xhttp "} {
		badState := sampleCluster(t)
		badState.Nodes[1].ClientTransport = bad
		_, err := BuildRelayConfig(badState, "relay-1")
		require.Errorf(t, err, "BuildRelayConfig(%q)", bad)
		_, err = BuildInboundUsers(badState, "relay-1")
		require.Errorf(t, err, "BuildInboundUsers(relay, %q)", bad)

		badExit := sampleCluster(t)
		badExit.Nodes[0].ClientTransport = bad
		_, err = BuildExitConfig(badExit, "exit-1")
		require.Errorf(t, err, "BuildExitConfig(%q)", bad)
		_, err = BuildInboundUsers(badExit, "exit-1")
		require.Errorf(t, err, "BuildInboundUsers(exit, %q)", bad)

		// BuildSubscriptionEndpoints skips invalid transport nodes fail-closed.
		filtered := BuildSubscriptionEndpoints(badState.Nodes, badState.Slots, badState.Users[0])
		for _, ep := range filtered {
			assert.NotEqualf(t, "relay-1", ep.NodeName, "invalid transport node relay-1 (%q) must not be published", bad)
		}
	}
}

func TestStandaloneExitPerUserSlotRouting(t *testing.T) {
	state := sampleCluster(t)
	state.Slots = append(state.Slots, EgressSlot{
		Slot:        3,
		Mode:        SlotModeDirect,
		TransitUUID: genUUID(t),
		Label:       "DirectAlt",
	})
	state.Users = []UserEntry{
		{Username: "alice0", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 0, AllowDirect: true},
		{Username: "zoe1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: true},
		{Username: "bob1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: true},
		{Username: "no-direct-1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: false},
		{Username: "disabled-1", VLESSUUID: genUUID(t), Status: UserStatusDisabled, AssignedSlot: 1, AllowDirect: true},
		{Username: "blackhole-2", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 2, AllowDirect: true},
		{Username: "slot3-user", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 3, AllowDirect: true},
		{Username: "missing-99", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 99, AllowDirect: true},
	}

	cfg, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig")

	rules := cfg.Routing.Rules
	// Base 4 rules: api, domains, CIDRs, bittorrent.
	// Next 4 per-slot direct rules in ascending slot order: slot 1 -> egress-1, slot 2 -> block, slot 3 -> egress-3, slot 99 -> block.
	// Next 1 direct catch-all rule: direct-v4/v6 -> egress-0.
	// Next 4 transit rules: egress-0..3.
	// Last 1 catch-all tcp,udp -> block.
	wantDirectTags := []string{"direct-v4", "direct-v6"}

	wantPerSlot := []struct {
		users  []string
		target string
	}{
		{users: []string{"bob1", "zoe1"}, target: "egress-1"},
		{users: []string{"blackhole-2"}, target: "block"},
		{users: []string{"slot3-user"}, target: "egress-3"},
		{users: []string{"missing-99"}, target: "block"},
	}

	require.Len(t, rules, 4+len(wantPerSlot)+1+len(state.Slots)+1)

	// Verify base security rules still precede all direct per-slot rules.
	assert.Equal(t, []string{"bittorrent"}, rules[3].Protocol)
	assert.Equal(t, "block", rules[3].OutboundTag)

	for i, want := range wantPerSlot {
		r := rules[4+i]
		assert.Equal(t, wantDirectTags, r.InboundTag)
		assert.Equal(t, want.users, r.User)
		assert.Equal(t, want.target, r.OutboundTag)
	}

	// Direct catch-all must sit immediately after per-slot user rules.
	directCatchAll := rules[4+len(wantPerSlot)]
	assert.Equal(t, wantDirectTags, directCatchAll.InboundTag)
	assert.Empty(t, directCatchAll.User)
	assert.Equal(t, "egress-0", directCatchAll.OutboundTag)

	// When slot 0 is blackhole, direct catch-all routes to block while active slot 1 user still routes to egress-1.
	state.Slots[0].Mode = SlotModeBlackhole
	cfgBH0, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig(slot0=blackhole)")
	assert.Equal(t, "egress-1", cfgBH0.Routing.Rules[4].OutboundTag)
	assert.Equal(t, "block", cfgBH0.Routing.Rules[4+len(wantPerSlot)].OutboundTag)

	// Negative AssignedSlot on direct user must fail closed.
	negState := sampleCluster(t)
	negState.Users = []UserEntry{
		{Username: "neg", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: -1, AllowDirect: true},
	}
	_, err = BuildExitConfig(negState, "exit-1")
	require.Error(t, err, "expected error for negative assigned_slot on direct user")
}

func TestBuildSubscriptionEndpoints_DirectAssignedSlot(t *testing.T) {
	slots := []EgressSlot{
		{Slot: 0, Mode: SlotModeDirect, TransitUUID: genUUID(t)},
		{Slot: 1, Mode: SlotModeUpstream, TransitUUID: genUUID(t)},
		{Slot: 2, Mode: SlotModeBlackhole, TransitUUID: genUUID(t)},
	}
	exitOnly := []NodeConfig{
		{
			ID:               1,
			Name:             "exit-standalone",
			Role:             RoleExit,
			PublicIPv4:       "198.51.100.10",
			RealitySNI:       "exit.example.com",
			RealityPublicKey: "pk-exit",
			RealityShortID:   "01020304",
			Enabled:          true,
		},
	}

	// AssignedSlot >= 1 with active upstream slot -> publishes direct exit endpoint with Slot: 1.
	uSlot1 := UserEntry{Username: "u1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: true}
	eps1 := BuildSubscriptionEndpoints(exitOnly, slots, uSlot1)
	require.Len(t, eps1, 1)
	assert.Equal(t, 1, eps1[0].Slot)
	assert.Equal(t, RoleExit, eps1[0].Role)
	assert.Equal(t, 443, eps1[0].Port)

	// AssignedSlot >= 1 pointing to blackhole slot -> fail closed (0 endpoints).
	uSlot2 := UserEntry{Username: "u2", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 2, AllowDirect: true}
	assert.Empty(t, BuildSubscriptionEndpoints(exitOnly, slots, uSlot2))

	// AssignedSlot >= 1 missing from slots -> fail closed (0 endpoints).
	uSlot99 := UserEntry{Username: "u99", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 99, AllowDirect: true}
	assert.Empty(t, BuildSubscriptionEndpoints(exitOnly, slots, uSlot99))

	// Negative AssignedSlot -> fail closed (0 endpoints).
	uNeg := UserEntry{Username: "uneg", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: -1, AllowDirect: true}
	assert.Empty(t, BuildSubscriptionEndpoints(exitOnly, slots, uNeg))

	// AssignedSlot == 0 with nil slots preserves existing behavior (publishes Slot: 0).
	uSlot0 := UserEntry{Username: "u0", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 0, AllowDirect: true}
	eps0NoSlots := BuildSubscriptionEndpoints(exitOnly, nil, uSlot0)
	require.Len(t, eps0NoSlots, 1)
	assert.Equal(t, 0, eps0NoSlots[0].Slot)

	// AssignedSlot == 0 with slot 0 blackhole -> fail closed (0 endpoints).
	slotsBH0 := []EgressSlot{{Slot: 0, Mode: SlotModeBlackhole, TransitUUID: genUUID(t)}}
	assert.Empty(t, BuildSubscriptionEndpoints(exitOnly, slotsBH0, uSlot0))
}

func TestRelayTargetExitNodeID(t *testing.T) {
	state := sampleCluster(t)
	exit2 := NodeConfig{
		ID:                10,
		Name:              "exit-2",
		Role:              RoleExit,
		PublicIPv4:        "203.0.113.20",
		PublicIPv6:        "2001:db8::99",
		RealityMode:       RealityModeSelfSteal,
		RealitySNI:        "exit2.example.com",
		CoverTLSPort:      9443,
		ExitSNIMux:        true,
		DirectPort:        8443,
		TransitPort:       9444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "deadbeef",
		HostLabelBase:     "Exit",
		Enabled:           true,
	}
	state.Nodes = append(state.Nodes, exit2)

	findTransitV4Addr := func(t *testing.T, cfg *Config) (string, int, string) {
		t.Helper()
		for _, raw := range cfg.Outbounds {
			var ob map[string]any
			require.NoError(t, json.Unmarshal(raw, &ob), "unmarshal outbound")
			if ob["tag"] == "transit-v4" {
				settings := requireMap(t, ob["settings"])
				vnextSlice := requireSlice(t, settings["vnext"])
				vnext := requireMap(t, vnextSlice[0])
				ss := requireMap(t, ob["streamSettings"])
				rs := requireMap(t, ss["realitySettings"])
				return requireString(t, vnext["address"]), int(requireFloat64(t, vnext["port"])), requireString(t, rs["serverName"])
			}
		}
		require.FailNow(t, "transit-v4 outbound not found")
		return "", 0, ""
	}

	// 1. TargetExitNodeID == 0 falls back to selectPrimaryExitNode ("exit-1").
	cfgDefault, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig(default)")
	addr, port, sni := findTransitV4Addr(t, cfgDefault)
	assert.Equal(t, "198.51.100.10", addr)
	assert.Equal(t, 8444, port)
	assert.Equal(t, "exit.example.com", sni)

	// 2. TargetExitNodeID == 10 explicitly binds relay-1 to exit-2.
	state.Nodes[1].TargetExitNodeID = 10
	cfgExplicit, err := BuildRelayConfig(state, "relay-1")
	require.NoError(t, err, "BuildRelayConfig(target=10)")
	addr, port, sni = findTransitV4Addr(t, cfgExplicit)
	assert.Equal(t, "203.0.113.20", addr)
	assert.Equal(t, 9444, port)
	assert.Equal(t, "exit2.example.com", sni)

	// 3. TargetExitNodeID pointing to disabled exit fails closed.
	disabledState := sampleCluster(t)
	exit2Disabled := exit2
	exit2Disabled.Enabled = false
	disabledState.Nodes = append(disabledState.Nodes, exit2Disabled)
	disabledState.Nodes[1].TargetExitNodeID = 10
	_, err = BuildRelayConfig(disabledState, "relay-1")
	require.Error(t, err, "disabled target_exit_node_id")

	// 4. TargetExitNodeID pointing to missing node ID fails closed.
	missingState := sampleCluster(t)
	missingState.Nodes[1].TargetExitNodeID = 999
	_, err = BuildRelayConfig(missingState, "relay-1")
	require.Error(t, err, "missing target_exit_node_id")

	// 5. TargetExitNodeID pointing to a relay (non-exit) fails closed.
	nonExitState := sampleCluster(t)
	nonExitState.Nodes[1].TargetExitNodeID = nonExitState.Nodes[1].ID
	_, err = BuildRelayConfig(nonExitState, "relay-1")
	require.Error(t, err, "non-exit target_exit_node_id")

	// 6. Negative TargetExitNodeID fails closed.
	negState := sampleCluster(t)
	negState.Nodes[1].TargetExitNodeID = -1
	_, err = BuildRelayConfig(negState, "relay-1")
	require.Error(t, err, "negative target_exit_node_id")

	// 7. Duplicate matching node IDs fail closed.
	dupState := sampleCluster(t)
	exitDup := exit2
	exitDup.Name = "exit-2-dup"
	dupState.Nodes = append(dupState.Nodes, exit2, exitDup)
	dupState.Nodes[1].TargetExitNodeID = 10
	_, err = BuildRelayConfig(dupState, "relay-1")
	require.Error(t, err, "duplicate target_exit_node_id")

	// 8. Exit node setting TargetExitNodeID != 0 fails closed.
	badExitState := sampleCluster(t)
	badExitState.Nodes[0].TargetExitNodeID = 10
	_, err = BuildExitConfig(badExitState, "exit-1")
	require.Error(t, err, "exit node setting target_exit_node_id")
}

func TestBuildInboundUsers_ExitExcludesBlackholeAndUnknownSlots(t *testing.T) {
	state := sampleCluster(t)
	state.Slots = append(state.Slots, EgressSlot{
		Slot:        3,
		Mode:        SlotModeDirect,
		TransitUUID: genUUID(t),
		Label:       "DirectAlt",
	})
	state.Users = []UserEntry{
		{Username: "alice0", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 0, AllowDirect: true},
		{Username: "bob1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: true},
		{Username: "nodirect1", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 1, AllowDirect: false},
		{Username: "blackhole2", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 2, AllowDirect: true},
		{Username: "slot3user", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 3, AllowDirect: true},
		{Username: "missing99", VLESSUUID: genUUID(t), Status: UserStatusActive, AssignedSlot: 99, AllowDirect: true},
		{Username: "disabled1", VLESSUUID: genUUID(t), Status: UserStatusDisabled, AssignedSlot: 1, AllowDirect: true},
	}

	collectEmails := func(t *testing.T, lists []InboundUserList) []string {
		t.Helper()
		require.Len(t, lists, 2)
		assert.Equal(t, "direct-v4", lists[0].Tag)
		assert.Equal(t, "direct-v6", lists[1].Tag)
		assert.Equal(t, lists[0].Users, lists[1].Users)
		emails := make([]string, 0, len(lists[0].Users))
		for _, u := range lists[0].Users {
			emails = append(emails, u.Email)
		}
		return emails
	}

	// Active slots (0, 1, 3) are included; blackhole slot 2 and unknown slot 99 are omitted.
	lists, err := BuildInboundUsers(state, "exit-1")
	require.NoError(t, err, "BuildInboundUsers(exit-1)")
	assert.Equal(t, []string{"alice0", "bob1", "slot3user"}, collectEmails(t, lists))

	// When slot 0 is blackhole, slot 0 user is omitted too while active slots 1 and 3 stay included.
	stateBH0 := state
	stateBH0.Slots = append([]EgressSlot(nil), state.Slots...)
	stateBH0.Slots[0].Mode = SlotModeBlackhole
	listsBH0, err := BuildInboundUsers(stateBH0, "exit-1")
	require.NoError(t, err, "BuildInboundUsers(exit-1, slot0=blackhole)")
	assert.Equal(t, []string{"bob1", "slot3user"}, collectEmails(t, listsBH0))

	// Defense-in-depth: BuildExitConfig still emits explicit "block" rules for blackhole/missing slots.
	cfg, err := BuildExitConfig(state, "exit-1")
	require.NoError(t, err, "BuildExitConfig")
	foundBlockBH2 := false
	foundBlockMissing99 := false
	for _, r := range cfg.Routing.Rules {
		if r.OutboundTag == "block" && reflect.DeepEqual(r.User, []string{"blackhole2"}) {
			foundBlockBH2 = true
		}
		if r.OutboundTag == "block" && reflect.DeepEqual(r.User, []string{"missing99"}) {
			foundBlockMissing99 = true
		}
	}
	assert.True(t, foundBlockBH2, "BuildExitConfig missing defense-in-depth block rule for blackhole2")
	assert.True(t, foundBlockMissing99, "BuildExitConfig missing defense-in-depth block rule for missing99")
}

func TestBuildSubscriptionEndpoints_RelayExitAvailabilityAndTargetExit(t *testing.T) {
	slots := []EgressSlot{
		{Slot: 0, Mode: SlotModeDirect, TransitUUID: genUUID(t)},
		{Slot: 1, Mode: SlotModeUpstream, TransitUUID: genUUID(t)},
	}
	relayOnlyUser := UserEntry{
		Username:     "alice",
		VLESSUUID:    genUUID(t),
		Status:       UserStatusActive,
		AssignedSlot: 0,
		AllowDirect:  false,
	}

	exit1 := NodeConfig{
		ID:               1,
		Name:             "exit-1",
		Role:             RoleExit,
		PublicIPv4:       "198.51.100.10",
		RealitySNI:       "exit1.example.com",
		RealityPublicKey: "pk-e1",
		RealityShortID:   "0102",
		Enabled:          true,
	}
	exit2Disabled := NodeConfig{
		ID:               2,
		Name:             "exit-2",
		Role:             RoleExit,
		PublicIPv4:       "198.51.100.20",
		RealitySNI:       "exit2.example.com",
		RealityPublicKey: "pk-e2",
		RealityShortID:   "0304",
		Enabled:          false,
	}
	exit3NoIP := NodeConfig{
		ID:               3,
		Name:             "exit-3",
		Role:             RoleExit,
		RealitySNI:       "exit3.example.com",
		RealityPublicKey: "pk-e3",
		RealityShortID:   "0506",
		Enabled:          true,
	}
	relayAuto := NodeConfig{
		ID:               10,
		Name:             "relay-auto",
		Role:             RoleRelay,
		PublicIPv4:       "192.0.2.10",
		RealitySNI:       "ra.example.com",
		RealityPublicKey: "pk-ra",
		RealityShortID:   "1111",
		Enabled:          true,
	}
	relayTargetDisabled := NodeConfig{
		ID:               11,
		Name:             "relay-dead-target",
		Role:             RoleRelay,
		PublicIPv4:       "192.0.2.11",
		RealitySNI:       "rd.example.com",
		RealityPublicKey: "pk-rd",
		RealityShortID:   "2222",
		TargetExitNodeID: exit2Disabled.ID,
		Enabled:          true,
	}
	relayTargetMissing := NodeConfig{
		ID:               12,
		Name:             "relay-missing-target",
		Role:             RoleRelay,
		PublicIPv4:       "192.0.2.12",
		RealitySNI:       "rm.example.com",
		RealityPublicKey: "pk-rm",
		RealityShortID:   "3333",
		TargetExitNodeID: 999,
		Enabled:          true,
	}
	relayTargetNoIP := NodeConfig{
		ID:               13,
		Name:             "relay-noip-target",
		Role:             RoleRelay,
		PublicIPv4:       "192.0.2.13",
		RealitySNI:       "rn.example.com",
		RealityPublicKey: "pk-rn",
		RealityShortID:   "4444",
		TargetExitNodeID: exit3NoIP.ID,
		Enabled:          true,
	}
	relayTargetRelay := NodeConfig{
		ID:               14,
		Name:             "relay-nonexit-target",
		Role:             RoleRelay,
		PublicIPv4:       "192.0.2.14",
		RealitySNI:       "rx.example.com",
		RealityPublicKey: "pk-rx",
		RealityShortID:   "5555",
		TargetExitNodeID: relayAuto.ID,
		Enabled:          true,
	}

	// 1. Zero enabled exits -> relay endpoints must NEVER be published.
	assert.Empty(t, BuildSubscriptionEndpoints([]NodeConfig{relayAuto, exit2Disabled}, slots, relayOnlyUser))

	// 2. Only enabled exit lacks public IPs -> relay endpoints must NOT be published.
	assert.Empty(t, BuildSubscriptionEndpoints([]NodeConfig{relayAuto, exit3NoIP}, slots, relayOnlyUser))

	// 3. Mixed relays: only relay-auto (targeting enabled exit-1) is eligible and gets unnumbered label "Relay".
	mixedNodes := []NodeConfig{
		exit1, exit2Disabled, exit3NoIP,
		relayAuto, relayTargetDisabled, relayTargetMissing, relayTargetNoIP, relayTargetRelay,
	}
	eps := BuildSubscriptionEndpoints(mixedNodes, slots, relayOnlyUser)
	require.Len(t, eps, 1)
	assert.Equal(t, "relay-auto", eps[0].NodeName)
	assert.Equal(t, "Relay", eps[0].Label)

	// 4. Explicit TargetExitNodeID pointing to an enabled exit with IPv6-only publishes cleanly.
	exitV6 := NodeConfig{
		ID:               4,
		Name:             "exit-v6",
		Role:             RoleExit,
		PublicIPv6:       "2001:db8::40",
		RealitySNI:       "exitv6.example.com",
		RealityPublicKey: "pk-e4",
		RealityShortID:   "0708",
		Enabled:          true,
	}
	relayTargetV6 := relayTargetDisabled
	relayTargetV6.Name = "relay-v6-target"
	relayTargetV6.TargetExitNodeID = exitV6.ID
	epsV6 := BuildSubscriptionEndpoints([]NodeConfig{exitV6, relayTargetV6}, slots, relayOnlyUser)
	require.Len(t, epsV6, 1)
	assert.Equal(t, "relay-v6-target", epsV6[0].NodeName)
	assert.Equal(t, "Relay", epsV6[0].Label)
}
