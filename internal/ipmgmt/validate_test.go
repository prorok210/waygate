package ipmgmt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePublicIP_ValidRFC5737AndRFC3849(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw        string
		wantFamily string
		wantCanon  string
	}{
		{"192.0.2.10", FamilyIPv4, "192.0.2.10"},
		{" 198.51.100.20 ", FamilyIPv4, "198.51.100.20"},
		{"203.0.113.30", FamilyIPv4, "203.0.113.30"},
		{"2001:db8::1", FamilyIPv6, "2001:db8::1"},
		{"2001:0db8:0000:0000::0042", FamilyIPv6, "2001:db8::42"},
	}

	for _, tc := range cases {
		addr, family, err := ValidatePublicIP(tc.raw)
		require.NoError(t, err, "ValidatePublicIP(%q)", tc.raw)
		assert.Equal(t, tc.wantFamily, family)
		assert.Equal(t, tc.wantCanon, addr.String())
	}
}

func TestValidatePublicIP_RejectsAllForbiddenRanges(t *testing.T) {
	t.Parallel()

	forbidden := []struct {
		name string
		ip   string
	}{
		{"empty", ""},
		{"garbage", "not-an-ip"},
		{"rfc1918_10", "10.250.0.1"},
		{"rfc1918_172", "172.28.240.5"},
		{"rfc1918_192", "192.168.1.1"},
		{"loopback_v4", "127.0.0.1"},
		{"loopback_v4_alt", "127.1.2.3"},
		{"loopback_v6", "::1"},
		{"ula_fd", "fd00:db8::1"},
		{"ula_fc", "fc00::1"},
		{"link_local_v4", "169.254.1.1"},
		{"link_local_v6", "fe80::1"},
		{"site_local_v6", "fec0::1"},
		{"cgnat_start", "100.64.0.1"},
		{"cgnat_end", "100.127.255.254"},
		{"nat64_well_known", "64:ff9b::192.0.2.1"},
		{"nat64_local", "64:ff9b:1::1"},
		{"multicast_v4", "224.0.0.1"},
		{"multicast_v4_org", "239.1.2.3"},
		{"multicast_v6", "ff02::1"},
		{"multicast_v6_global", "ff0e::1"},
		{"unspecified_v4", "0.0.0.0"},
		{"this_network_v4", "0.1.2.3"},
		{"unspecified_v6", "::"},
		{"reserved_v4", "240.0.0.1"},
		{"broadcast_v4", "255.255.255.255"},
		{"ietf_proto_v4", "192.0.0.1"},
		{"benchmark_v4", "198.18.0.1"},
		{"discard_v6", "100::1"},
		{"v4_mapped_loopback", "::ffff:127.0.0.1"},
		{"v4_mapped_public", "::ffff:192.0.2.1"},
		{"siit_v4_translated", "::ffff:0:192.0.2.1"},
		{"v4_compat_v6", "::192.0.2.1"},
		{"6to4_v6", "2002:c000:0201::1"},
		{"teredo_v6", "2001:0000:4136:e378:8000:63bf:3fff:fdd2"},
		{"zoned_link_local", "fe80::1%eth0"},
		{"zoned_doc", "2001:db8::1%eth0"},
	}

	for _, tc := range forbidden {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := ValidatePublicIP(tc.ip)
			require.ErrorIs(t, err, ErrInvalidIP, "ValidatePublicIP(%q)", tc.ip)
		})
	}
}

func TestValidatePublicIPFamily(t *testing.T) {
	t.Parallel()

	_, err := ValidatePublicIPFamily("192.0.2.1", FamilyIPv6)
	require.ErrorIs(t, err, ErrInvalidIP)
	_, err = ValidatePublicIPFamily("2001:db8::1", FamilyIPv4)
	require.ErrorIs(t, err, ErrInvalidIP)
	_, err = ValidatePublicIPFamily("192.0.2.1", "ipv5")
	require.ErrorIs(t, err, ErrInvalidIP)
}

func TestValidateFQDN(t *testing.T) {
	t.Parallel()

	valid := []struct {
		in   string
		want string
	}{
		{"relay.example.com", "relay.example.com"},
		{"EXIT-1.Example.COM.", "exit-1.example.com"},
		{"sub.node2.example.com", "sub.node2.example.com"},
		{"idn.xn--p1ai", "idn.xn--p1ai"},
	}
	for _, tc := range valid {
		got, err := ValidateFQDN(tc.in)
		require.NoError(t, err, "ValidateFQDN(%q)", tc.in)
		assert.Equal(t, tc.want, got)
	}

	invalid := []string{
		"",
		"localhost",
		"ip6-localhost",
		"ip6-loopback",
		"api.localhost",
		"node.local",
		"node.localdomain",
		"node.internal",
		"router.home.arpa",
		"1.0.0.127.in-addr.arpa",
		"192.0.2.10",
		"2001:db8::1",
		"127.1",
		"0177.0.0.1",
		"0x7f.0.0.1",
		"0x7f.0x0.0x0.0x1",
		"169.254.43518",
		"10.1",
		"host.123",
		"host.0x1",
		"singlelabel",
		"-bad.example.com",
		"bad-.example.com",
		"bad..example.com",
		"bad_name.example.com",
		"bad space.example.com",
	}
	for _, raw := range invalid {
		_, err := ValidateFQDN(raw)
		require.Error(t, err, "ValidateFQDN(%q) should fail", raw)
	}
}

func TestValidateBaseURL(t *testing.T) {
	t.Parallel()

	// Valid public FQDN and RFC 5737 / RFC 3849 HTTPS base URLs.
	validPublic := []struct {
		raw  string
		want string
	}{
		{"https://api.example.com/v1/", "https://api.example.com/v1"},
		{"https://198.51.100.10:8443/api/v1", "https://198.51.100.10:8443/api/v1"},
		{"https://[2001:db8::10]/v1/", "https://[2001:db8::10]/v1"},
	}
	for _, tc := range validPublic {
		got, err := ValidateBaseURL(tc.raw, false)
		require.NoError(t, err, "ValidateBaseURL(%q, false)", tc.raw)
		assert.Equal(t, tc.want, got)
	}

	// Loopback http/https permitted only when allowLoopbackHTTP is true (e.g. httptest via WithBaseURL).
	for _, raw := range []string{
		"http://127.0.0.1:8080/",
		"https://127.0.0.1:8443/",
		"http://[::1]:8080",
	} {
		_, err := ValidateBaseURL(raw, false)
		require.Error(t, err, "ValidateBaseURL(%q, false) should fail", raw)
		_, err = ValidateBaseURL(raw, true)
		require.NoError(t, err, "ValidateBaseURL(%q, true) should succeed", raw)
	}

	// SSRF, non-HTTPS, obfuscated IPv4, internal suffixes, bad ports, path traversal, and malformed base URLs must always be rejected.
	rejected := []struct {
		raw               string
		allowLoopbackHTTP bool
	}{
		{"http://api.example.com/v1", true},
		{"ftp://api.example.com/v1", true},
		{"https://127.0.0.1/v1", false},
		{"https://[::1]/v1", false},
		{"https://localhost/v1", false},
		{"https://ip6-localhost/v1", false},
		{"https://ip6-loopback/v1", false},
		{"https://127.1/v1", false},
		{"https://127.1/v1", true},
		{"https://0177.0.0.1/v1", false},
		{"https://0x7f.0.0.1/v1", false},
		{"https://169.254.43518/v1", false},
		{"https://10.1/v1", false},
		{"https://10.250.0.1/v1", false},
		{"https://10.250.0.1/v1", true},
		{"https://172.28.240.1/v1", false},
		{"https://169.254.169.254/latest/meta-data", false},
		{"https://169.254.169.254/latest/meta-data", true},
		{"https://fd00:db8::1/v1", false},
		{"https://[fd00:db8::1]/v1", false},
		{"https://[::ffff:0:192.0.2.1]/v1", false},
		{"https://[2002:c000:0201::1]/v1", false},
		{"https://[2001::1]/v1", false},
		{"https://admin.internal/v1", false},
		{"https://box.local/v1", false},
		{"https://box.localdomain/v1", false},
		{"https://router.home.arpa/v1", false},
		{"https://1.0.0.127.in-addr.arpa/v1", false},
		{"https://api.example.com:+443/v1", false},
		{"https://api.example.com:0443/v1", false},
		{"https://user:pass@api.example.com/v1", false},
		{"https://api.example.com/v1?x=1", false},
		{"https://api.example.com/v1#frag", false},
		{"https://api.example.com/v1/../admin", false},
		{"http://127.0.0.1:8080/v1/../admin", true},
		{"https://api.example.com/%2e%2e/admin", false},
	}
	for _, tc := range rejected {
		_, err := ValidateBaseURL(tc.raw, tc.allowLoopbackHTTP)
		require.Error(t, err, "ValidateBaseURL(%q, %v) should fail", tc.raw, tc.allowLoopbackHTTP)
	}
}

func TestDecodeStrictJSON(t *testing.T) {
	t.Parallel()

	type sample struct {
		A string `json:"a"`
	}
	var dst sample
	require.NoError(t, decodeStrictJSON([]byte(`{"a":"ok"}`), &dst))
	assert.Equal(t, "ok", dst.A)
	require.Error(t, decodeStrictJSON([]byte(`{"a":"ok","extra":1}`), &dst))
	require.Error(t, decodeStrictJSON([]byte(`{"a":"ok"}{"a":"trail"}`), &dst))
}

func TestProviderTransportSSRFProxyAndCleanup(t *testing.T) {
	t.Parallel()

	// 1. Default hardened transport and NewHTTPClient MUST disable implicit environment proxies (Proxy == nil).
	shared := NewHTTPClient(5 * time.Second)
	defer shared.CloseIdleConnections()
	sharedTr, ok := shared.Transport.(*http.Transport)
	require.True(t, ok, "expected *http.Transport on NewHTTPClient, got %T", shared.Transport)
	assert.Nil(t, sharedTr.Proxy, "NewHTTPClient transport MUST set Proxy: nil to prevent env proxy hijacking")

	// Verify provider constructed without WithHTTPClient also sets Proxy: nil and exposes CloseIdleConnections.
	cfProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": "test-token-cleanup",
		"zone_id":   "zone-01",
	})
	require.NoError(t, err)
	cf, ok := cfProv.(*CloudflareProvider)
	require.True(t, ok)
	defer cf.CloseIdleConnections()
	cfTr, ok := cf.client.httpClient.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, cfTr.Proxy, "cloudflare transport Proxy must be nil")

	// CloseIdleConnections callable on all provider kinds & reusable client sharing works via WithHTTPClient.
	hzProv, err := NewProvider(ProviderKindHetzner, map[string]string{"api_token": "test-token-hz"}, WithHTTPClient(shared))
	require.NoError(t, err)
	hz, ok := hzProv.(*HetznerProvider)
	require.True(t, ok)
	hz.CloseIdleConnections()

	sbProv, err := NewProvider(ProviderKindSprintbox, map[string]string{"auth_login": "a123456", "auth_key": "test-key-sb", "server_id": "box-1"}, WithHTTPClient(shared))
	require.NoError(t, err)
	sb, ok := sbProv.(*SprintboxProvider)
	require.True(t, ok)
	sb.CloseIdleConnections()

	wdProv, err := NewProvider(ProviderKindWebdock, map[string]string{"api_token": "test-token-wd", "server_id": "wd-1"}, WithHTTPClient(shared))
	require.NoError(t, err)
	wd, ok := wdProv.(*WebdockProvider)
	require.True(t, ok)
	wd.CloseIdleConnections()

	manProv, err := NewProvider(ProviderKindManual, nil)
	require.NoError(t, err)
	man, ok := manProv.(*ManualProvider)
	require.True(t, ok)
	man.CloseIdleConnections()

	// 2. Dial-time DNS rebinding protection: ANY resolved non-public IP MUST fail closed before dialing!
	rebindCases := []struct {
		name string
		ips  []netip.Addr
	}{
		{"loopback_v4", []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{"metadata_v4", []netip.Addr{netip.MustParseAddr("169.254.169.254")}},
		{"rfc1918_v4", []netip.Addr{netip.MustParseAddr("10.250.0.1")}},
		{"ula_v6", []netip.Addr{netip.MustParseAddr("fd00:db8::1")}},
		{"mixed_public_and_loopback", []netip.Addr{netip.MustParseAddr("198.51.100.10"), netip.MustParseAddr("127.0.0.1")}},
		{"v4_mapped_loopback", []netip.Addr{netip.MustParseAddr("::ffff:127.0.0.1")}},
		{"siit_v4_translated", []netip.Addr{netip.MustParseAddr("::ffff:0:192.0.2.1")}},
		{"6to4_v6", []netip.Addr{netip.MustParseAddr("2002:c000:0201::1")}},
		{"teredo_v6", []netip.Addr{netip.MustParseAddr("2001::1")}},
		{"empty_dns", nil},
	}

	for _, tc := range rebindCases {
		t.Run("rebind_"+tc.name, func(t *testing.T) {
			t.Parallel()
			dialFn := newSafeDialContext(false, func(_ context.Context, _, _ string) ([]netip.Addr, error) {
				return tc.ips, nil
			})
			conn, err := dialFn(context.Background(), "tcp", "rebind.example.com:443")
			if conn != nil {
				_ = conn.Close()
			}
			require.ErrorIs(t, err, ErrInvalidIP)
		})
	}

	// Verify end-to-end provider call fails closed without leaking token when DNS rebinds to loopback httptest server.
	var hitCount int
	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hitCount++
		w.WriteHeader(http.StatusOK)
	}))
	defer localSrv.Close()

	secretToken := "super-secret-cf-rebind-token"
	rebindClient := newAPIClient("https://rebind.example.com", "Bearer "+secretToken, []string{secretToken}, providerOptions{
		lookupNetIP: func(_ context.Context, _, _ string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	defer rebindClient.CloseIdleConnections()

	_, _, callErr := rebindClient.doJSON(context.Background(), http.MethodGet, "/zones/z1/dns_records", nil)
	require.Error(t, callErr)
	assert.NotContains(t, callErr.Error(), secretToken)
	assert.Equal(t, 0, hitCount, "rebound request must not hit local server")
}

func TestNormalizeProviderIP(t *testing.T) {
	t.Parallel()

	routedHost1Cases := []struct {
		name   string
		raw    string
		family string
		want   string
	}{
		{"hetzner_v6_64_picks_host1", "2001:db8:a:1ffd::/64", FamilyIPv6, "2001:db8:a:1ffd::1"},
		{"hetzner_v6_64_explicit_host", "2001:db8:a:1ffd::42/64", FamilyIPv6, "2001:db8:a:1ffd::42"},
		{"v6_128_unchanged", "2001:db8::4:30/128", FamilyIPv6, "2001:db8::4:30"},
		{"v6_bare_unchanged", "2001:db8:a:1ffd::", FamilyIPv6, "2001:db8:a:1ffd::"},
		{"v4_cidr", "198.51.100.10/24", FamilyIPv4, "198.51.100.10"},
	}
	for _, tc := range routedHost1Cases {
		t.Run("default_"+tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeProviderIP(tc.raw, tc.family)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	preserveCases := []struct {
		name   string
		raw    string
		family string
		want   string
	}{
		{"sprintbox_v6_64_preserves_double_colon", "2001:db8:a:1ffd::/64", FamilyIPv6, "2001:db8:a:1ffd::"},
		{"sprintbox_v6_64_explicit_host", "2001:db8::4:30/64", FamilyIPv6, "2001:db8::4:30"},
		{"sprintbox_v6_64_zero_last_byte_host", "2001:db8:a:1ffd::100/64", FamilyIPv6, "2001:db8:a:1ffd::100"},
		{"sprintbox_v6_128", "2001:db8::4:30/128", FamilyIPv6, "2001:db8::4:30"},
		{"sprintbox_v6_bare", "2001:db8::4:30", FamilyIPv6, "2001:db8::4:30"},
		{"sprintbox_v4_cidr", "198.51.100.10/24", FamilyIPv4, "198.51.100.10"},
	}
	for _, tc := range preserveCases {
		t.Run("preserve_"+tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeProviderIPPreserveAddr(tc.raw, tc.family)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	for _, bad := range []struct {
		raw    string
		family string
	}{
		{"", FamilyIPv6},
		{"not-an-ip", FamilyIPv6},
		{"2001:db8::/bad", FamilyIPv6},
		{"fd00:db8::/64", FamilyIPv6},
		{"::/64", FamilyIPv6},
		{"10.250.0.1/24", FamilyIPv4},
		{"198.51.100.10", FamilyIPv6},
	} {
		_, err := normalizeProviderIP(bad.raw, bad.family)
		require.ErrorIs(t, err, ErrInvalidIP, "normalizeProviderIP(%q, %q)", bad.raw, bad.family)
		_, err = normalizeProviderIPPreserveAddr(bad.raw, bad.family)
		require.ErrorIs(t, err, ErrInvalidIP, "normalizeProviderIPPreserveAddr(%q, %q)", bad.raw, bad.family)
	}
}
