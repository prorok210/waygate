package xray_test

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

	"github.com/prorok210/waygate/internal/driver/xray"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/upstream"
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

func requireVLESSClients(t *testing.T, inb xray.InboundConfig) []topology.VLESSClient {
	t.Helper()
	settings, ok := inb.Settings.(xray.VLESSInboundSettings)
	require.Truef(t, ok, "inbound %q settings type = %T, want xray.VLESSInboundSettings", inb.Tag, inb.Settings)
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

func sampleCluster(t *testing.T) topology.ClusterState {
	t.Helper()
	exitNode := topology.NodeConfig{
		ID:                1,
		Name:              "node-exit-1",
		PublicIPv4:        "198.51.100.10",
		PublicIPv6:        "2001:db8::10",
		RealityMode:       topology.RealityModeSelfSteal,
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
	entryNode := topology.NodeConfig{
		ID:                2,
		Name:              "node-entry-2",
		PublicIPv4:        "192.0.2.10",
		PublicIPv6:        "2001:db8::20",
		RealityMode:       topology.RealityModeSelfSteal,
		RealitySNI:        "entry.example.com",
		CoverTLSPort:      9443,
		DirectPort:        8443,
		TransitPort:       8444,
		RealityPrivateKey: genRealityKey(t),
		RealityPublicKey:  genRealityKey(t),
		RealityShortID:    "aabbccdd",
		HostLabelBase:     "Entry",
		Enabled:           true,
	}
	transitUUID := genUUID(t)
	return topology.ClusterState{
		Nodes: []topology.NodeConfig{exitNode, entryNode},
		Chains: []topology.ChainConfig{
			{
				ID:         1,
				Name:       "direct-1hop",
				Label:      "Direct 1-Hop",
				EntryPort:  0,
				EgressMode: topology.ChainModeDirect,
				Enabled:    true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv4},
				},
			},
			{
				ID:            2,
				Name:          "gateway-2hop",
				Label:         "EU Gateway 2-Hop",
				EntryPort:     4443,
				EgressMode:    topology.ChainModeGateway,
				GatewayID:     1,
				GatewayConfig: &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.50", Port: 1080, SOCKS: &upstream.SOCKSSpec{}},
				Enabled:       true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: entryNode.ID, TransitFamily: topology.TransitFamilyIPv4},
					{HopOrder: 1, NodeID: exitNode.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: transitUUID},
				},
			},
		},
		Bindings: []topology.SubscriptionBinding{
			{XrayEmail: "alice", SubToken: "tok-alice", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "bob", SubToken: "tok-bob", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusActive, Enabled: true},
			{XrayEmail: "carol", SubToken: "tok-carol", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusDisabled, Enabled: true},
			{XrayEmail: "dave", SubToken: "tok-dave", ChainID: 1, ClientUUID: genUUID(t), Status: topology.UserStatusExpired, Enabled: true},
			{XrayEmail: "erin", SubToken: "tok-erin", ChainID: 2, ClientUUID: genUUID(t), Status: topology.UserStatusLimited, Enabled: true},
		},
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
		require.NoErrorf(t, topology.ValidateExternalDest(dest, clusterIPs), "ValidateExternalDest(%q)", dest)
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
		require.ErrorIsf(t, topology.ValidateExternalDest(tc.dest, clusterIPs), topology.ErrInvalidExternalDest, "%s (%q)", tc.name, tc.dest)
	}

	// Verify external mode inside BuildNodeConfig rejects cluster IP and accepts valid external dest.
	state := sampleCluster(t)
	state.Nodes[1].RealityMode = topology.RealityModeExternal
	state.Nodes[1].RealityDest = "198.51.100.10:443" // other node's own IP!
	_, err := BuildNodeConfig(state, "node-entry-2")
	require.ErrorIs(t, err, topology.ErrInvalidExternalDest, "external dest pointing to cluster node IP")

	state.Nodes[1].RealityDest = "www.example.com:443"
	cfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err, "BuildNodeConfig(external valid)")
	foundClient := false
	for _, inb := range cfg.Inbounds {
		if inb.Tag == "client-p4443" {
			foundClient = true
			assert.Equal(t, "www.example.com:443", inb.StreamSettings.RealitySettings.Dest)
		}
	}
	require.True(t, foundClient, "expected client-p4443 inbound in node-entry-2 config")
}

func TestConfigSafetyRejections(t *testing.T) {
	// Reject cover_tls_port == apiPort (would expose loopback gRPC API via REALITY fallback).
	state := sampleCluster(t)
	state.Nodes[1].CoverTLSPort = topology.DefaultAPIPort
	_, err := BuildNodeConfig(state, "node-entry-2")
	require.Error(t, err, "expected error when cover_tls_port == apiPort")

	// Reject cover_tls_port == direct_port when exit_sni_mux is enabled.
	state = sampleCluster(t)
	state.Nodes[0].CoverTLSPort = state.Nodes[0].DirectPort
	_, err = BuildNodeConfig(state, "node-exit-1")
	require.Error(t, err, "expected error when cover_tls_port == direct_port with exit_sni_mux")

	// Reject invalid or forbidden core-agnostic gateway configs fail-closed.
	badGateways := []struct {
		name string
		cfg  *upstream.NormalizedConfig
	}{
		{"nil gateway config", nil},
		{"unsupported protocol", &upstream.NormalizedConfig{Version: 1, Protocol: "custom", Host: "203.0.113.50", Port: 1080}},
		{"forbidden loopback target", &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "127.0.0.1", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}},
		{"dual protocol settings", &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.50", Port: 1080, SOCKS: &upstream.SOCKSSpec{}, HTTP: &upstream.HTTPSpec{}}},
		{"unsupported version", &upstream.NormalizedConfig{Version: 99, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.50", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}},
	}
	for _, tc := range badGateways {
		state = sampleCluster(t)
		state.Chains[1].GatewayConfig = tc.cfg
		_, err := BuildNodeConfig(state, "node-exit-1")
		require.Errorf(t, err, "expected error for gateway config (%s)", tc.name)
	}

	// Verify empty SubscriptionBinding.Status (with Enabled=false) fails closed: zero inbound clients.
	state = sampleCluster(t)
	state.Bindings = []topology.SubscriptionBinding{
		{XrayEmail: "unset-status", SubToken: "tok-unset", ChainID: 1, ClientUUID: genUUID(t), Status: "", Enabled: false},
	}
	exitCfg, err := BuildNodeConfig(state, "node-exit-1")
	require.NoError(t, err, "BuildNodeConfig(empty binding status)")
	for _, inb := range exitCfg.Inbounds {
		if inb.Tag == "client-v4" || inb.Tag == "client-v6" {
			clients := requireVLESSClients(t, inb)
			assert.Emptyf(t, clients, "inbound %q for empty status binding", inb.Tag)
		}
	}

	// Reject enabled chain referencing disabled hop node.
	state = sampleCluster(t)
	state.Nodes[0].Enabled = false
	_, err = BuildNodeConfig(state, "node-entry-2")
	require.Error(t, err, "expected error when chain hop node is disabled")
}

func TestDeterministicSerializationAndConfigHash(t *testing.T) {
	s1 := sampleCluster(t)

	// Build a second state with reversed nodes, chains, bindings, and differently-ordered gateway JSON keys.
	s2 := topology.ClusterState{
		Nodes: []topology.NodeConfig{s1.Nodes[1], s1.Nodes[0]},
		Chains: []topology.ChainConfig{
			{
				ID:            s1.Chains[1].ID,
				Name:          s1.Chains[1].Name,
				Label:         s1.Chains[1].Label,
				EntryPort:     s1.Chains[1].EntryPort,
				EgressMode:    s1.Chains[1].EgressMode,
				GatewayID:     s1.Chains[1].GatewayID,
				GatewayConfig: &upstream.NormalizedConfig{Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.50", Port: 1080, SOCKS: &upstream.SOCKSSpec{}},
				Enabled:       s1.Chains[1].Enabled,
				Hops:          []topology.ChainHopConfig{s1.Chains[1].Hops[1], s1.Chains[1].Hops[0]},
			},
			s1.Chains[0],
		},
		Bindings: []topology.SubscriptionBinding{s1.Bindings[4], s1.Bindings[3], s1.Bindings[2], s1.Bindings[1], s1.Bindings[0]},
	}

	for _, name := range []string{"node-entry-2", "node-exit-1"} {
		b1, h1, err := GenerateNodeConfig(s1, name)
		require.NoErrorf(t, err, "GenerateNodeConfig(s1, %q)", name)
		b2, h2, err := GenerateNodeConfig(s2, name)
		require.NoErrorf(t, err, "GenerateNodeConfig(s2, %q)", name)
		assert.Equalf(t, h1, h2, "non-deterministic ConfigHash for %q", name)
		assert.Equalf(t, string(b1), string(b2), "non-deterministic JSON output for %q", name)
		assert.Equalf(t, h1, xray.ConfigHash(b1), "xray.ConfigHash mismatch for %q", name)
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

	// node-exit-1 has freedom egress (direct-1hop), so auto-mode uses IPOnDemand, sniffing.enabled=true,
	// and places blockedPrivateDomains + blockedPrivateCIDRs + bittorrent before forwarding rules.
	t.Run("node-exit-1", func(t *testing.T) {
		raw, _, err := GenerateNodeConfig(state, "node-exit-1")
		require.NoError(t, err, "GenerateNodeConfig(node-exit-1)")

		// Round-trip through JSON to verify exact serialized routing schema.
		var parsed struct {
			Inbounds []xray.InboundConfig `json:"inbounds"`
			Routing  xray.RoutingConfig   `json:"routing"`
		}
		require.NoError(t, json.Unmarshal(raw, &parsed), "unmarshal generated config for node-exit-1")
		assert.Equal(t, "IPOnDemand", parsed.Routing.DomainStrategy)
		for _, inb := range parsed.Inbounds {
			if inb.Tag == "api" {
				continue
			}
			require.NotNil(t, inb.Sniffing)
			assert.True(t, inb.Sniffing.Enabled)
			assert.Equal(t, []string{"http", "tls", "quic"}, inb.Sniffing.DestOverride)
		}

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
			assert.Falsef(t, strings.HasPrefix(cidr, "geoip:"), "node-exit-1 IP block rule must not depend on geoip.dat (found %q)", cidr)
			pfx, err := netip.ParsePrefix(cidr)
			require.NoErrorf(t, err, "node-exit-1 invalid CIDR %q in IP block rule", cidr)
			assert.Falsef(t, pfx.Addr().Is4In6() && pfx.Bits() > 32, "node-exit-1 CIDR %q is IPv4-mapped with prefix > 32 (rejected by Xray-core)", cidr)
			prefixes = append(prefixes, pfx)
		}

		for _, rawIP := range mustBlockIPs {
			addr := netip.MustParseAddr(rawIP).Unmap()
			matched := false
			for _, pfx := range prefixes {
				if pfx.Contains(addr) {
					matched = true
					break
				}
			}
			assert.Truef(t, matched, "node-exit-1 blocked CIDR list does not cover dangerous IP %s", rawIP)
		}

		for _, rawIP := range mustAllowPublicIPs {
			addr := netip.MustParseAddr(rawIP).Unmap()
			for _, pfx := range prefixes {
				assert.Falsef(t, pfx.Contains(addr), "node-exit-1 blocked CIDR %s unexpectedly blocks public test IP %s", pfx, rawIP)
			}
		}
	})

	// node-entry-2 is a pure relay (no freedom egress outbound in any enabled chain),
	// so auto-mode sets domainStrategy="AsIs", sniffing.enabled=false, and omits IP-based blockedPrivateCIDRs.
	t.Run("node-entry-2", func(t *testing.T) {
		raw, _, err := GenerateNodeConfig(state, "node-entry-2")
		require.NoError(t, err, "GenerateNodeConfig(node-entry-2)")

		var parsed struct {
			Inbounds []xray.InboundConfig `json:"inbounds"`
			Routing  xray.RoutingConfig   `json:"routing"`
		}
		require.NoError(t, json.Unmarshal(raw, &parsed), "unmarshal generated config for node-entry-2")
		assert.Equal(t, "AsIs", parsed.Routing.DomainStrategy)
		for _, inb := range parsed.Inbounds {
			if inb.Tag == "api" {
				continue
			}
			require.NotNil(t, inb.Sniffing)
			assert.False(t, inb.Sniffing.Enabled)
			assert.Equal(t, []string{"http", "tls", "quic"}, inb.Sniffing.DestOverride)
		}

		rules := parsed.Routing.Rules
		require.Len(t, rules, 5) // api + domainBlock + bittorrentBlock + client->hop + catchAll
		assert.Equal(t, []string{"api"}, rules[0].InboundTag)
		assert.Equal(t, "api", rules[0].OutboundTag)
		assert.Equal(t, wantDomains, rules[1].Domain)
		assert.Equal(t, "block", rules[1].OutboundTag)
		assert.Equal(t, []string{"bittorrent"}, rules[2].Protocol)
		assert.Equal(t, "block", rules[2].OutboundTag)
		assert.Equal(t, []string{"client-p4443"}, rules[3].InboundTag)
		assert.Equal(t, "hop-c2-h1", rules[3].OutboundTag)
		assert.Equal(t, "tcp,udp", rules[4].Network)
		assert.Equal(t, "block", rules[4].OutboundTag)
		for _, r := range rules {
			assert.Empty(t, r.IP, "pure relay auto-mode must omit IP-based blockedPrivateCIDRs")
		}
	})

	// Verify returned rules carry defensive slice copies and cannot mutate package defaults.
	cfg1, err := BuildNodeConfig(state, "node-exit-1")
	require.NoError(t, err, "BuildNodeConfig")
	cfg1.Routing.Rules[1].Domain[0] = "mutated.example.com"
	cfg1.Routing.Rules[2].IP[0] = "203.0.113.0/24"

	cfg2, err := BuildNodeConfig(state, "node-exit-1")
	require.NoError(t, err, "BuildNodeConfig second call")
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
		require.NoError(t, topology.ValidateExternalDestWithResolver(context.Background(), "WWW.Example.COM:443", clusterIPs, resolver))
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
		require.NoError(t, topology.ValidateExternalDestWithResolver(context.Background(), "cdn.example.com:443", clusterIPs, resolver))
	})

	t.Run("literal public IP skips resolver", func(t *testing.T) {
		calls := 0
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			calls++
			return nil, errors.New("resolver must not be called for IP literal")
		}
		for _, dest := range []string{"203.0.113.50:443", "[2001:db8::50]:443"} {
			require.NoErrorf(t, topology.ValidateExternalDestWithResolver(context.Background(), dest, clusterIPs, resolver), "ValidateExternalDestWithResolver(%q)", dest)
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
			require.ErrorIsf(t, topology.ValidateExternalDestWithResolver(context.Background(), dest, clusterIPs, resolver), topology.ErrInvalidExternalDest, "ValidateExternalDestWithResolver(%q)", dest)
		}
		assert.Zero(t, calls, "resolver called for syntactically invalid dests")
	})

	t.Run("nil resolver falls back to syntactic check", func(t *testing.T) {
		require.NoError(t, topology.ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, nil))
		require.ErrorIs(t, topology.ValidateExternalDestWithResolver(context.Background(), "127.0.0.1:443", clusterIPs, nil), topology.ErrInvalidExternalDest)
	})

	t.Run("nil context is handled safely", func(t *testing.T) {
		resolver := func(ctx context.Context, _ string) ([]netip.Addr, error) {
			if ctx == nil {
				return nil, errors.New("received nil context")
			}
			return []netip.Addr{pubV4}, nil
		}
		var nilCtx context.Context
		require.NoError(t, topology.ValidateExternalDestWithResolver(nilCtx, "www.example.com:443", clusterIPs, resolver))
	})

	t.Run("resolver error fails closed", func(t *testing.T) {
		dnsErr := errors.New("dns lookup failed")
		resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
			return nil, dnsErr
		}
		err := topology.ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, resolver)
		require.ErrorIs(t, err, topology.ErrInvalidExternalDest)
		require.ErrorIs(t, err, dnsErr)
	})

	t.Run("empty or nil resolver result fails closed", func(t *testing.T) {
		for _, empty := range [][]netip.Addr{nil, {}} {
			resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
				return empty, nil
			}
			require.ErrorIsf(t, topology.ValidateExternalDestWithResolver(context.Background(), "www.example.com:443", clusterIPs, resolver), topology.ErrInvalidExternalDest, "empty DNS result (%v)", empty)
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
		err := topology.ValidateExternalDestWithResolver(ctx, "www.example.com:443", clusterIPs, resolver)
		require.ErrorIs(t, err, topology.ErrInvalidExternalDest)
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
			require.ErrorIsf(t, topology.ValidateExternalDestWithResolver(context.Background(), "rebind.example.com:443", clusterIPs, resolver), topology.ErrInvalidExternalDest, "solo %s (%v)", tc.name, tc.addr)
		})
		t.Run("rejects mixed public plus "+tc.name, func(t *testing.T) {
			resolver := func(_ context.Context, _ string) ([]netip.Addr, error) {
				return []netip.Addr{pubV4, tc.addr, pubV6}, nil
			}
			require.ErrorIsf(t, topology.ValidateExternalDestWithResolver(context.Background(), "dual.example.com:443", clusterIPs, resolver), topology.ErrInvalidExternalDest, "mixed %s (%v)", tc.name, tc.addr)
		})
	}
}

func TestClientTransportVisionAndXHTTP(t *testing.T) {
	// 1. Entry node in vision mode: client inbounds use tcp + reality + flow=xtls-rprx-vision (no xhttpSettings),
	//    while hop0->hop1 transit outbounds stay strictly xhttp + reality with empty flow.
	state := sampleCluster(t)
	state.Nodes[1].ClientTransport = topology.ClientTransportVision

	entryCfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err, "BuildNodeConfig(entry, vision)")
	inboundsByTag := make(map[string]xray.InboundConfig)
	for _, inb := range entryCfg.Inbounds {
		inboundsByTag[inb.Tag] = inb
	}
	assert.NotContains(t, inboundsByTag, "client-p4443-v4")
	assert.NotContains(t, inboundsByTag, "client-p4443-v6")
	for _, tag := range []string{"client-p4443"} {
		inb, ok := inboundsByTag[tag]
		require.Truef(t, ok, "missing entry vision inbound %q", tag)
		assert.Equal(t, "::", inb.Listen)
		assert.Nil(t, inb.StreamSettings.Sockopt)
		assert.Equal(t, "tcp", inb.StreamSettings.Network)
		assert.Nil(t, inb.StreamSettings.XHTTPSettings)
		assert.Equal(t, "reality", inb.StreamSettings.Security)
		assert.NotNil(t, inb.StreamSettings.RealitySettings)
		clients := requireVLESSClients(t, inb)
		assert.NotEmptyf(t, clients, "%s expected >= 1 client", tag)
		for _, c := range clients {
			assert.Equalf(t, topology.VLESSFlowVision, c.Flow, "%s client %q", tag, c.Email)
		}
	}

	// Verify hop transit outbounds remain strictly on xhttp without flow.
	for _, rawOut := range entryCfg.Outbounds {
		var ob map[string]any
		require.NoError(t, json.Unmarshal(rawOut, &ob), "unmarshal entry outbound")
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
		assert.NotContains(t, user0, "flow", "hop transit outbound must not set flow")
	}

	// 2. Exit node in vision mode: client-v4/v6 use tcp + reality + vision flow + preserved sockopt,
	//    while transit-v4/v6 remain strictly xhttp + reality with empty client flow.
	state.Nodes[0].ClientTransport = topology.ClientTransportVision
	exitCfg, err := BuildNodeConfig(state, "node-exit-1")
	require.NoError(t, err, "BuildNodeConfig(exit, vision)")
	exitInbounds := make(map[string]xray.InboundConfig)
	for _, inb := range exitCfg.Inbounds {
		exitInbounds[inb.Tag] = inb
	}
	for _, tag := range []string{"client-v4", "client-v6"} {
		inb := exitInbounds[tag]
		assert.Equal(t, "tcp", inb.StreamSettings.Network)
		assert.Nil(t, inb.StreamSettings.XHTTPSettings)
		assert.Equal(t, "reality", inb.StreamSettings.Security)
		require.NotNil(t, inb.StreamSettings.Sockopt)
		assert.True(t, inb.StreamSettings.Sockopt.AcceptProxyProtocol)
		if tag == "client-v6" {
			assert.True(t, inb.StreamSettings.Sockopt.V6Only)
		}
		clients := requireVLESSClients(t, inb)
		require.Len(t, clients, 1)
		assert.Equal(t, topology.VLESSFlowVision, clients[0].Flow)
	}
	for _, tag := range []string{"transit-v4"} {
		inb, ok := exitInbounds[tag]
		require.Truef(t, ok, "missing exit transit inbound %q", tag)
		assert.Equal(t, "xhttp", inb.StreamSettings.Network)
		assert.NotNil(t, inb.StreamSettings.XHTTPSettings)
		for _, c := range requireVLESSClients(t, inb) {
			assert.Emptyf(t, c.Flow, "exit %s client %q must have empty flow", tag, c.Email)
		}
	}

	// 3. BuildInboundUsers populates Flow="xtls-rprx-vision" on vision nodes and "" on xhttp nodes.
	visionEntryUsers, err := BuildInboundUsers(state, "node-entry-2")
	require.NoError(t, err, "BuildInboundUsers(node-entry-2, vision)")
	for _, list := range visionEntryUsers {
		for _, u := range list.Users {
			assert.Equalf(t, topology.VLESSFlowVision, u.Flow, "BuildInboundUsers entry %s user %q", list.Tag, u.Email)
		}
	}
	visionExitUsers, err := BuildInboundUsers(state, "node-exit-1")
	require.NoError(t, err, "BuildInboundUsers(node-exit-1, vision)")
	for _, list := range visionExitUsers {
		for _, u := range list.Users {
			assert.Equalf(t, topology.VLESSFlowVision, u.Flow, "BuildInboundUsers exit %s user %q", list.Tag, u.Email)
		}
	}

	// Default (xhttp) leaves client Flow empty and omits "flow" in marshaled JSON.
	xhttpState := sampleCluster(t)
	xhttpRaw, _, err := GenerateNodeConfig(xhttpState, "node-entry-2")
	require.NoError(t, err, "GenerateNodeConfig(node-entry-2, xhttp)")
	assert.NotContains(t, string(xhttpRaw), `"flow"`, "xhttp entry JSON must omit empty flow field")

	xhttpUsers, err := BuildInboundUsers(xhttpState, "node-entry-2")
	require.NoError(t, err, "BuildInboundUsers(node-entry-2, xhttp)")
	for _, list := range xhttpUsers {
		for _, u := range list.Users {
			assert.Emptyf(t, u.Flow, "xhttp BuildInboundUsers %s user %q", list.Tag, u.Email)
		}
	}

	// 4. Subscription endpoints carry Transport="tcp", Flow="xtls-rprx-vision" for vision
	//    and Transport="xhttp", Flow="" for xhttp/default.
	eps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings[:2], topology.SubscriptionOptions{})
	require.Len(t, eps, 2)
	for _, ep := range eps {
		assert.Equal(t, "tcp", ep.Transport)
		assert.Equal(t, topology.VLESSFlowVision, ep.Flow)
		assert.Empty(t, ep.XHTTPPath)
		assert.Empty(t, ep.XHTTPMode)
		assert.Empty(t, ep.XPaddingBytes)
	}
	xhttpEps := buildSubscriptionEndpointsFromChains(xhttpState.Nodes, xhttpState.Chains, xhttpState.Bindings[:2], topology.SubscriptionOptions{})
	require.Len(t, xhttpEps, 2)
	for _, ep := range xhttpEps {
		assert.Equal(t, topology.ClientTransportXHTTP, ep.Transport)
		assert.Empty(t, ep.Flow)
		assert.Equal(t, topology.DefaultXHTTPPath, ep.XHTTPPath)
		assert.Equal(t, topology.DefaultXHTTPMode, ep.XHTTPMode)
		assert.Equal(t, topology.DefaultXPaddingBytes, ep.XPaddingBytes)
	}

	// 5. Invalid ClientTransport fails closed everywhere.
	for _, bad := range []string{"tcp", "ws", "grpc", "VISION", " xhttp "} {
		badState := sampleCluster(t)
		badState.Nodes[1].ClientTransport = bad
		_, err := BuildNodeConfig(badState, "node-entry-2")
		require.Errorf(t, err, "BuildNodeConfig(entry, %q)", bad)
		_, err = BuildInboundUsers(badState, "node-entry-2")
		require.Errorf(t, err, "BuildInboundUsers(entry, %q)", bad)

		badExit := sampleCluster(t)
		badExit.Nodes[0].ClientTransport = bad
		_, err = BuildNodeConfig(badExit, "node-exit-1")
		require.Errorf(t, err, "BuildNodeConfig(exit, %q)", bad)
		_, err = BuildInboundUsers(badExit, "node-exit-1")
		require.Errorf(t, err, "BuildInboundUsers(exit, %q)", bad)

		// BuildSubscriptionEndpointsFromChains skips invalid transport nodes fail-closed.
		filtered := buildSubscriptionEndpointsFromChains(badState.Nodes, badState.Chains, badState.Bindings, topology.SubscriptionOptions{})
		for _, ep := range filtered {
			assert.NotEqualf(t, "node-entry-2", ep.NodeName, "invalid transport node (%q) must not be published", bad)
		}
	}

	// 6. ValidatePublicDomain accepts clean hostnames and rejects IPs, schemes, ports, and invalid labels.
	normDom, err := topology.ValidatePublicDomain("  Node.Example.COM ")
	require.NoError(t, err)
	assert.Equal(t, "node.example.com", normDom)
	emptyDom, err := topology.ValidatePublicDomain("   ")
	require.NoError(t, err)
	assert.Empty(t, emptyDom)
	for _, bad := range []string{"198.51.100.10", "2001:db8::1", "https://node.example.com", "node.example.com:443", "localhost", "bad domain.example.com", "\r\nnode.example.com", "node.example.com\t"} {
		_, err := topology.ValidatePublicDomain(bad)
		require.Errorf(t, err, "ValidatePublicDomain(%q)", bad)
	}
}

func TestFingerprintAndSpiderXDefaultsAndOverrides(t *testing.T) {
	assert.Equal(t, "firefox", topology.DefaultFingerprint)
	assert.Equal(t, "/", topology.DefaultSpiderX)

	// 1. Default fingerprint ("firefox") and spiderX ("/") in hop outbounds and subscription endpoints.
	state := sampleCluster(t)
	entryCfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err)
	hopOut := outboundJSONMap(t, entryCfg)["hop-c2-h1"]
	require.NotNil(t, hopOut)
	rs := requireMap(t, requireMap(t, hopOut["streamSettings"])["realitySettings"])
	assert.Equal(t, "firefox", rs["fingerprint"])
	assert.Equal(t, "/", rs["spiderX"])

	eps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings[:2], topology.SubscriptionOptions{})
	require.Len(t, eps, 2)
	for _, ep := range eps {
		assert.Equal(t, "firefox", ep.Fingerprint)
		assert.Equal(t, "/", ep.SpiderX)
	}

	// 2. Explicit ClusterState and SubscriptionOptions override defaults (preserving explicit "chrome").
	clusterChrome := sampleCluster(t)
	clusterChrome.Fingerprint = "chrome"
	clusterChrome.SpiderX = "/cluster-spx"
	chromeCfg, err := BuildNodeConfig(clusterChrome, "node-entry-2")
	require.NoError(t, err)
	chromeRS := requireMap(t, requireMap(t, outboundJSONMap(t, chromeCfg)["hop-c2-h1"]["streamSettings"])["realitySettings"])
	assert.Equal(t, "chrome", chromeRS["fingerprint"])
	assert.Equal(t, "/cluster-spx", chromeRS["spiderX"])

	chromeEps := buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings[:2], topology.SubscriptionOptions{
		Fingerprint: "chrome",
		SpiderX:     "/sub-spx",
	})
	require.Len(t, chromeEps, 2)
	for _, ep := range chromeEps {
		assert.Equal(t, "chrome", ep.Fingerprint)
		assert.Equal(t, "/sub-spx", ep.SpiderX)
	}

	// 3. NodeConfig Fingerprint and SpiderX take precedence over ClusterState and SubscriptionOptions.
	nodeOverride := sampleCluster(t)
	nodeOverride.Fingerprint = "chrome"
	nodeOverride.SpiderX = "/cluster-spx"
	nodeOverride.Nodes[1].Fingerprint = "Safari"
	nodeOverride.Nodes[1].SpiderX = "/entry-spx"

	overrideCfg, err := BuildNodeConfig(nodeOverride, "node-entry-2")
	require.NoError(t, err)
	overrideRS := requireMap(t, requireMap(t, outboundJSONMap(t, overrideCfg)["hop-c2-h1"]["streamSettings"])["realitySettings"])
	assert.Equal(t, "safari", overrideRS["fingerprint"])
	assert.Equal(t, "/entry-spx", overrideRS["spiderX"])

	overrideEps := buildSubscriptionEndpointsFromChains(nodeOverride.Nodes, nodeOverride.Chains, nodeOverride.Bindings[:2], topology.SubscriptionOptions{
		Fingerprint: "chrome",
		SpiderX:     "/sub-spx",
	})
	require.Len(t, overrideEps, 2)
	assert.Equal(t, "chrome", overrideEps[0].Fingerprint, "node-exit-1 inherits SubscriptionOptions")
	assert.Equal(t, "/sub-spx", overrideEps[0].SpiderX)
	assert.Equal(t, "safari", overrideEps[1].Fingerprint, "node-entry-2 uses NodeConfig override")
	assert.Equal(t, "/entry-spx", overrideEps[1].SpiderX)

	// 4. Fail-closed validation rejects invalid Fingerprint and SpiderX.
	for _, badFP := range []string{"bad fp", "chrome\n", strings.Repeat("a", 33), "fp/slash"} {
		bad := sampleCluster(t)
		bad.Nodes[1].Fingerprint = badFP
		_, err := BuildNodeConfig(bad, "node-entry-2")
		require.Errorf(t, err, "BuildNodeConfig invalid node fingerprint %q", badFP)

		badCluster := sampleCluster(t)
		badCluster.Fingerprint = badFP
		_, err = BuildNodeConfig(badCluster, "node-entry-2")
		require.Errorf(t, err, "BuildNodeConfig invalid cluster fingerprint %q", badFP)

		assert.Empty(t, buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings[:2], topology.SubscriptionOptions{Fingerprint: badFP}))
	}
	for _, badSpx := range []string{"no-leading-slash", " /space", "/tab\t", "/ctrl\n"} {
		bad := sampleCluster(t)
		bad.Nodes[1].SpiderX = badSpx
		_, err := BuildNodeConfig(bad, "node-entry-2")
		require.Errorf(t, err, "BuildNodeConfig invalid node spiderX %q", badSpx)

		badCluster := sampleCluster(t)
		badCluster.SpiderX = badSpx
		_, err = BuildNodeConfig(badCluster, "node-entry-2")
		require.Errorf(t, err, "BuildNodeConfig invalid cluster spiderX %q", badSpx)

		assert.Empty(t, buildSubscriptionEndpointsFromChains(state.Nodes, state.Chains, state.Bindings[:2], topology.SubscriptionOptions{SpiderX: badSpx}))
	}
}

func TestRelayVsExitRoutingAndSniffingConfig(t *testing.T) {
	// 1. Disabled direct chain must NOT turn a pure relay node into an egress node.
	state := sampleCluster(t)
	state.Chains = append(state.Chains, topology.ChainConfig{
		ID:         3,
		Name:       "disabled-direct-on-entry",
		EgressMode: topology.ChainModeDirect,
		Enabled:    false,
		Hops:       []topology.ChainHopConfig{{HopOrder: 0, NodeID: state.Nodes[1].ID}},
	})
	relayCfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err)
	assert.Equal(t, "AsIs", relayCfg.Routing.DomainStrategy)
	for _, inb := range relayCfg.Inbounds {
		if inb.Tag != "api" {
			require.NotNil(t, inb.Sniffing)
			assert.False(t, inb.Sniffing.Enabled)
		}
	}
	for _, r := range relayCfg.Routing.Rules {
		assert.Empty(t, r.IP)
	}

	// 2. Mixed node (entry/relay on chain 2 + freedom egress on enabled chain 3) is treated as egress.
	state.Chains[2].Enabled = true
	state.Chains[2].EntryPort = 4444
	mixedCfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err)
	assert.Equal(t, "IPOnDemand", mixedCfg.Routing.DomainStrategy)
	for _, inb := range mixedCfg.Inbounds {
		if inb.Tag != "api" {
			require.NotNil(t, inb.Sniffing)
			assert.True(t, inb.Sniffing.Enabled)
		}
	}
	hasIPRule := false
	for _, r := range mixedCfg.Routing.Rules {
		if len(r.IP) > 0 && r.OutboundTag == "block" {
			hasIPRule = true
		}
	}
	assert.True(t, hasIPRule, "mixed node with freedom egress must include blockedPrivateCIDRs")

	// 3. Explicit NodeConfig overrides on pure relay node.
	overrideRelay := sampleCluster(t)
	overrideRelay.Nodes[1].DomainStrategy = topology.DomainStrategyIPIfNonMatch
	overrideRelay.Nodes[1].SniffingMode = topology.SniffingModeOn
	overrideRelay.Nodes[1].SniffingDestOverride = []string{"http", "tls", "fakedns", "http"}
	overrideRelay.Nodes[1].SniffingRouteOnly = true
	overrideRelay.Nodes[1].BlockPrivateIPs = topology.BlockPrivateIPsTrue

	ovrRelayCfg, err := BuildNodeConfig(overrideRelay, "node-entry-2")
	require.NoError(t, err)
	assert.Equal(t, "IPIfNonMatch", ovrRelayCfg.Routing.DomainStrategy)
	clientInb := inboundMap(ovrRelayCfg)["client-p4443"]
	require.NotNil(t, clientInb.Sniffing)
	assert.True(t, clientInb.Sniffing.Enabled)
	assert.Equal(t, []string{"http", "tls", "fakedns"}, clientInb.Sniffing.DestOverride)
	assert.True(t, clientInb.Sniffing.RouteOnly)
	require.Len(t, ovrRelayCfg.Routing.Rules, 6)
	assert.Equal(t, xray.BlockedPrivateCIDRs(), ovrRelayCfg.Routing.Rules[2].IP)
	assert.Equal(t, "hop-c2-h1", ovrRelayCfg.Routing.Rules[4].OutboundTag)

	// 4. Explicit NodeConfig overrides on exit node (disable sniffing, private-IP block, and set AsIs).
	overrideExit := sampleCluster(t)
	overrideExit.Nodes[0].DomainStrategy = topology.DomainStrategyAsIs
	overrideExit.Nodes[0].SniffingMode = topology.SniffingModeFalse
	overrideExit.Nodes[0].BlockPrivateIPs = topology.BlockPrivateIPsOff

	ovrExitCfg, err := BuildNodeConfig(overrideExit, "node-exit-1")
	require.NoError(t, err)
	assert.Equal(t, "AsIs", ovrExitCfg.Routing.DomainStrategy)
	for _, inb := range ovrExitCfg.Inbounds {
		if inb.Tag != "api" {
			require.NotNil(t, inb.Sniffing)
			assert.False(t, inb.Sniffing.Enabled)
		}
	}
	for _, r := range ovrExitCfg.Routing.Rules {
		assert.Empty(t, r.IP)
	}

	// 5. Fail-closed validation on invalid DomainStrategy, SniffingMode, SniffingDestOverride, BlockPrivateIPs.
	badCases := []struct {
		name   string
		mutate func(*topology.NodeConfig)
	}{
		{"invalid_domain_strategy", func(n *topology.NodeConfig) { n.DomainStrategy = "UseIP" }},
		{"invalid_sniffing_mode", func(n *topology.NodeConfig) { n.SniffingMode = "enabled" }},
		{"invalid_dest_override", func(n *topology.NodeConfig) { n.SniffingDestOverride = []string{"http", "dns"} }},
		{"invalid_block_private_ips", func(n *topology.NodeConfig) { n.BlockPrivateIPs = "yes" }},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			bad := sampleCluster(t)
			tc.mutate(&bad.Nodes[0])
			_, err := BuildNodeConfig(bad, "node-exit-1")
			require.Error(t, err)
		})
	}
}

func TestXHTTPTransitXMuxAndTCPKeepAlive(t *testing.T) {
	intPtr := func(v int) *int { return &v }

	// 1. Default XHTTP transit sets xmux.hKeepAlivePeriod=30 and sockopt.tcpKeepAliveInterval=30
	//    on relay->exit outbounds and transit inbounds, without altering client-facing inbounds.
	state := sampleCluster(t)
	entryCfg, err := BuildNodeConfig(state, "node-entry-2")
	require.NoError(t, err)
	entryClient := inboundMap(entryCfg)["client-p4443"]
	assert.Nil(t, entryClient.StreamSettings.XHTTPSettings.XMux, "client inbound must not emit transit xmux")
	assert.Nil(t, entryClient.StreamSettings.Sockopt, "client inbound must not emit transit tcpKeepAliveInterval")

	hopOut := outboundJSONMap(t, entryCfg)["hop-c2-h1"]
	hopSS := requireMap(t, hopOut["streamSettings"])
	hopXHTTP := requireMap(t, hopSS["xhttpSettings"])
	hopXMux := requireMap(t, hopXHTTP["xmux"])
	assert.InDelta(t, float64(30), hopXMux["hKeepAlivePeriod"], 0)
	hopSockopt := requireMap(t, hopSS["sockopt"])
	assert.InDelta(t, float64(30), hopSockopt["tcpKeepAliveInterval"], 0)

	exitCfg, err := BuildNodeConfig(state, "node-exit-1")
	require.NoError(t, err)
	exitTransit := inboundMap(exitCfg)["transit-v4"]
	require.NotNil(t, exitTransit.StreamSettings.XHTTPSettings.XMux)
	assert.Equal(t, int64(30), exitTransit.StreamSettings.XHTTPSettings.XMux.HKeepAlivePeriod)
	require.NotNil(t, exitTransit.StreamSettings.Sockopt)
	assert.Equal(t, 30, exitTransit.StreamSettings.Sockopt.TCPKeepAliveInterval)

	// 2. wg0 XHTTP transit inbound & outbound also get default xmux.hKeepAlivePeriod=30 and tcpKeepAliveInterval=30.
	wgEntry := makeUniversalNode(t, 1, "wg-entry", "192.0.2.10", "")
	wgEntry.WGIP = "10.250.0.1"
	wgExit := makeUniversalNode(t, 2, "wg-exit", "198.51.100.20", "")
	wgExit.WGIP = "10.250.0.2"
	wgState := topology.ClusterState{
		Nodes: []topology.NodeConfig{wgEntry, wgExit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "wg-chain", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, NodeID: 1},
					{HopOrder: 1, NodeID: 2, TransitFamily: topology.TransitFamilyWG0, TransitUUID: genUUID(t)},
				},
			},
		},
	}
	wgEntryCfg, err := BuildNodeConfig(wgState, "wg-entry")
	require.NoError(t, err)
	wgHopSS := requireMap(t, outboundJSONMap(t, wgEntryCfg)["hop-c1-h1"]["streamSettings"])
	assert.InDelta(t, float64(30), requireMap(t, requireMap(t, wgHopSS["xhttpSettings"])["xmux"])["hKeepAlivePeriod"], 0)
	assert.InDelta(t, float64(30), requireMap(t, wgHopSS["sockopt"])["tcpKeepAliveInterval"], 0)

	wgExitCfg, err := BuildNodeConfig(wgState, "wg-exit")
	require.NoError(t, err)
	wgTransit := inboundMap(wgExitCfg)["transit-wg"]
	require.NotNil(t, wgTransit.StreamSettings.XHTTPSettings.XMux)
	assert.Equal(t, int64(30), wgTransit.StreamSettings.XHTTPSettings.XMux.HKeepAlivePeriod)
	require.NotNil(t, wgTransit.StreamSettings.Sockopt)
	assert.Equal(t, 30, wgTransit.StreamSettings.Sockopt.TCPKeepAliveInterval)

	// 3. DialerProxy + XHTTP transit preserves both dialerProxy and tcpKeepAliveInterval.
	gwState := topology.ClusterState{
		Nodes: []topology.NodeConfig{wgEntry, wgExit},
		Chains: []topology.ChainConfig{
			{
				ID: 1, Name: "gw-xhttp-chain", EgressMode: topology.ChainModeDirect, Enabled: true,
				Hops: []topology.ChainHopConfig{
					{HopOrder: 0, Kind: topology.ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: topology.ChainHopKindGateway, GatewayID: 10, GatewayConfig: &upstream.NormalizedConfig{Version: 1, Protocol: upstream.ProtocolSOCKS, Host: "203.0.113.50", Port: 1080, SOCKS: &upstream.SOCKSSpec{}}},
					{HopOrder: 2, Kind: topology.ChainHopKindNode, NodeID: 2, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: genUUID(t)},
				},
			},
		},
	}
	gwCfg, err := BuildNodeConfig(gwState, "wg-entry")
	require.NoError(t, err)
	gwHopSockopt := requireMap(t, requireMap(t, outboundJSONMap(t, gwCfg)["hop-c1-h2"]["streamSettings"])["sockopt"])
	assert.Equal(t, "gw-c1-h1", gwHopSockopt["dialerProxy"])
	assert.InDelta(t, float64(30), gwHopSockopt["tcpKeepAliveInterval"], 0)

	// 4. Configurable ClusterState and NodeConfig overrides + explicit disable (&XHTTPXMuxSettings{}, ptrInt(0)).
	customState := sampleCluster(t)
	customState.TransitXHTTPXMux = &topology.XHTTPXMuxSettings{MaxConcurrency: "16-32", HKeepAlivePeriod: 45}
	customState.TransitTCPKeepAliveInterval = intPtr(45)
	customState.Nodes[0].TransitXHTTPXMux = &topology.XHTTPXMuxSettings{
		MaxConcurrency:   "8-16",
		HMaxReusableSecs: "1800-3000",
		HKeepAlivePeriod: 60,
	}
	customState.Nodes[0].TransitTCPKeepAliveInterval = intPtr(60)

	customEntryCfg, err := BuildNodeConfig(customState, "node-entry-2")
	require.NoError(t, err)
	customHopSS := requireMap(t, outboundJSONMap(t, customEntryCfg)["hop-c2-h1"]["streamSettings"])
	customHopXMux := requireMap(t, requireMap(t, customHopSS["xhttpSettings"])["xmux"])
	assert.Equal(t, "16-32", customHopXMux["maxConcurrency"])
	assert.InDelta(t, float64(45), customHopXMux["hKeepAlivePeriod"], 0)
	assert.InDelta(t, float64(45), requireMap(t, customHopSS["sockopt"])["tcpKeepAliveInterval"], 0)

	customExitCfg, err := BuildNodeConfig(customState, "node-exit-1")
	require.NoError(t, err)
	customTransit := inboundMap(customExitCfg)["transit-v4"]
	require.NotNil(t, customTransit.StreamSettings.XHTTPSettings.XMux)
	assert.Equal(t, "8-16", customTransit.StreamSettings.XHTTPSettings.XMux.MaxConcurrency)
	assert.Equal(t, "1800-3000", customTransit.StreamSettings.XHTTPSettings.XMux.HMaxReusableSecs)
	assert.Equal(t, int64(60), customTransit.StreamSettings.XHTTPSettings.XMux.HKeepAlivePeriod)
	require.NotNil(t, customTransit.StreamSettings.Sockopt)
	assert.Equal(t, 60, customTransit.StreamSettings.Sockopt.TCPKeepAliveInterval)

	// Explicit disable omits xmux and tcpKeepAliveInterval.
	disabledState := sampleCluster(t)
	disabledState.Nodes[1].TransitXHTTPXMux = &topology.XHTTPXMuxSettings{}
	disabledState.Nodes[1].TransitTCPKeepAliveInterval = intPtr(0)
	disabledState.Nodes[0].TransitXHTTPXMux = &topology.XHTTPXMuxSettings{}
	disabledState.Nodes[0].TransitTCPKeepAliveInterval = intPtr(0)

	disEntryCfg, err := BuildNodeConfig(disabledState, "node-entry-2")
	require.NoError(t, err)
	disHopSS := requireMap(t, outboundJSONMap(t, disEntryCfg)["hop-c2-h1"]["streamSettings"])
	assert.NotContains(t, requireMap(t, disHopSS["xhttpSettings"]), "xmux")
	assert.NotContains(t, disHopSS, "sockopt")

	disExitCfg, err := BuildNodeConfig(disabledState, "node-exit-1")
	require.NoError(t, err)
	disTransit := inboundMap(disExitCfg)["transit-v4"]
	assert.Nil(t, disTransit.StreamSettings.XHTTPSettings.XMux)
	assert.Nil(t, disTransit.StreamSettings.Sockopt)

	// 5. Fail-closed validation rejects invalid xmux and tcpKeepAliveInterval.
	invalidXMuxCases := []*topology.XHTTPXMuxSettings{
		{HKeepAlivePeriod: -1},
		{HKeepAlivePeriod: 86401},
		{MaxConcurrency: "32-16"},
		{MaxConnections: "abc"},
		{CMaxReuseTimes: "-5"},
	}
	for i, xm := range invalidXMuxCases {
		bad := sampleCluster(t)
		bad.Nodes[0].TransitXHTTPXMux = xm
		_, err := BuildNodeConfig(bad, "node-exit-1")
		require.Errorf(t, err, "invalid xmux case %d", i)
	}
	for _, badKA := range []int{-1, 86401} {
		bad := sampleCluster(t)
		bad.Nodes[0].TransitTCPKeepAliveInterval = intPtr(badKA)
		_, err := BuildNodeConfig(bad, "node-exit-1")
		require.Errorf(t, err, "invalid keepalive %d", badKA)
	}
}
