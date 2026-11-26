package upstream

import (
	"errors"
	"fmt"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateTargetHost_ForbiddenIPRanges(t *testing.T) {
	t.Parallel()

	forbidden := []struct {
		name string
		host string
	}{
		// Loopback
		{"ipv4_loopback_127_0_0_1", "127.0.0.1"},
		{"ipv4_loopback_127_255_255_254", "127.255.255.254"},
		{"ipv6_loopback", "::1"},
		{"ipv6_loopback_bracketed", "[::1]"},

		// RFC 1918
		{"rfc1918_10_start", "10.0.0.1"},
		{"rfc1918_10_250", "10.250.0.1"},
		{"rfc1918_172_16", "172.16.0.1"},
		{"rfc1918_172_28", "172.28.240.1"},
		{"rfc1918_172_31", "172.31.255.254"},
		{"rfc1918_192_168", "192.168.1.1"},

		// Link-local
		{"ipv4_link_local", "169.254.169.254"},
		{"ipv4_link_local_start", "169.254.0.1"},
		{"ipv6_link_local_fe80", "fe80::1"},
		{"ipv6_link_local_febf", "febf::1"},
		{"ipv6_link_local_zone", "fe80::1%eth0"},

		// ULA
		{"ipv6_ula_fc00", "fc00::1"},
		{"ipv6_ula_fd00_db8", "fd00:db8::1"},

		// CGNAT
		{"cgnat_start", "100.64.0.1"},
		{"cgnat_end", "100.127.255.254"},

		// NAT64
		{"nat64_well_known", "64:ff9b::203.0.113.10"},
		{"nat64_well_known_hex", "64:ff9b::cb00:710a"},
		{"nat64_local_use", "64:ff9b:1::1"},

		// Multicast
		{"ipv4_multicast", "224.0.0.1"},
		{"ipv4_multicast_end", "239.255.255.255"},
		{"ipv6_multicast", "ff02::1"},

		// Unspecified & broadcast / reserved
		{"ipv4_unspecified", "0.0.0.0"},
		{"ipv4_this_net", "0.1.2.3"},
		{"ipv6_unspecified", "::"},
		{"ipv4_broadcast", "255.255.255.255"},
		{"ipv4_reserved_class_e", "240.0.0.1"},
		{"ipv4_benchmark", "198.18.0.1"},
		{"ipv4_6to4_relay", "192.88.99.1"},
		{"ipv6_discard", "100::1"},
		{"ipv6_site_local", "fec0::1"},
		{"ipv6_6to4", "2002:c000:0201::1"},
		{"ipv6_teredo", "2001:0000:4136:e378:8000:63bf:3fff:fdd2"},
		{"ipv6_deprecated_v4compat", "::127.0.0.1"},
		{"ipv6_siit_v4translated", "::ffff:0:203.0.113.10"},

		// IPv4-mapped IPv6 variants of forbidden ranges
		{"v4mapped_loopback", "::ffff:127.0.0.1"},
		{"v4mapped_rfc1918_10", "::ffff:10.250.0.1"},
		{"v4mapped_rfc1918_172", "::ffff:172.16.0.1"},
		{"v4mapped_rfc1918_192", "::ffff:192.168.1.1"},
		{"v4mapped_link_local", "::ffff:169.254.169.254"},
		{"v4mapped_cgnat", "::ffff:100.64.0.1"},
		{"v4mapped_multicast", "::ffff:224.0.0.1"},
		{"v4mapped_unspecified", "::ffff:0.0.0.0"},
		{"v4mapped_broadcast", "::ffff:255.255.255.255"},
	}

	for _, tc := range forbidden {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			hostExpr := tc.host
			if _, err := netip.ParseAddr(tc.host); err == nil && len(tc.host) > 0 && tc.host[0] != '[' {
				if addr := netip.MustParseAddr(tc.host); addr.Is6() {
					hostExpr = "[" + tc.host + "]"
				}
			}
			uri := fmt.Sprintf("socks5://%s:1080", hostExpr)
			_, err := ParseAndValidate(uri, ValidateOptions{})
			require.Error(t, err, "forbidden IP %q must be rejected", tc.host)
			assert.True(t, errors.Is(err, ErrForbiddenAddress) || errors.Is(err, ErrInvalidConfig), "unexpected error %v for %q", err, tc.host)
		})
	}
}

func TestValidateTargetHost_ForbiddenHostnamesAndPorts(t *testing.T) {
	t.Parallel()

	badTargets := []struct {
		name string
		uri  string
		want error
	}{
		{"localhost", "socks5://localhost:1080", ErrForbiddenAddress},
		{"localhost_upper", "socks5://LOCALHOST:1080", ErrForbiddenAddress},
		{"localhost_trailing_dot", "socks5://localhost.:1080", ErrForbiddenAddress},
		{"sub_localhost", "socks5://proxy.localhost:1080", ErrForbiddenAddress},
		{"dot_local", "socks5://node1.local:1080", ErrForbiddenAddress},
		{"dot_internal", "socks5://metadata.google.internal:1080", ErrForbiddenAddress},
		{"dot_localdomain", "socks5://host.localdomain:1080", ErrForbiddenAddress},
		{"dot_home_arpa", "socks5://router.home.arpa:1080", ErrForbiddenAddress},
		{"dot_arpa", "socks5://1.0.0.127.in-addr.arpa:1080", ErrForbiddenAddress},
		{"ip6_localhost", "socks5://ip6-localhost:1080", ErrForbiddenAddress},
		{"ip6_loopback", "socks5://ip6-loopback:1080", ErrForbiddenAddress},
		{"single_label", "socks5://metadata:1080", ErrForbiddenAddress},
		{"numeric_tld_obfuscated_ip", "socks5://127.1:1080", ErrForbiddenAddress},
		{"octal_ip_obfuscated", "socks5://0177.0.0.1:1080", ErrForbiddenAddress},
		{"hex_ip_obfuscated", "socks5://0x7f.0.0.1:1080", ErrForbiddenAddress},
		{"metadata_short_ip", "socks5://169.254.43518:1080", ErrForbiddenAddress},
		{"rfc1918_short_ip", "socks5://10.1:1080", ErrForbiddenAddress},
		{"numeric_tld_mixed", "socks5://host.123:1080", ErrForbiddenAddress},
		{"decimal_ip", "socks5://2130706433:1080", ErrForbiddenAddress},
		{"empty_host", "socks5://:1080", ErrForbiddenAddress},
		{"port_zero", "socks5://203.0.113.10:0", ErrInvalidPort},
		{"port_leading_zero", "socks5://203.0.113.10:0443", ErrInvalidPort},
		{"port_leading_plus", "socks5://203.0.113.10:+443", ErrInvalidConfig},
		{"port_too_high", "socks5://203.0.113.10:65536", ErrInvalidPort},
		{"port_negative", "socks5://203.0.113.10:-1", ErrInvalidConfig},
		{"port_missing", "socks5://203.0.113.10", ErrInvalidPort},
		{"port_empty_colon", "socks5://203.0.113.10:", ErrInvalidPort},
	}

	for _, tc := range badTargets {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseAndValidate(tc.uri, ValidateOptions{})
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestValidateTargetHost_AllowedRFC5737AndRFC3849AndExampleDomain(t *testing.T) {
	t.Parallel()

	allowed := []struct {
		uri      string
		wantHost string
	}{
		{"socks5://192.0.2.10:1080", "192.0.2.10"},
		{"socks5://198.51.100.20:1080", "198.51.100.20"},
		{"socks5://203.0.113.30:1080", "203.0.113.30"},
		{"socks5://[2001:db8::10]:1080", "2001:db8::10"},
		{"socks5://[::ffff:203.0.113.30]:1080", "203.0.113.30"},
		{"socks5://proxy.example.com:1080", "proxy.example.com"},
		{"socks5://EXAMPLE.COM.:1080", "example.com"},
	}

	for _, tc := range allowed {
		t.Run(tc.wantHost, func(t *testing.T) {
			t.Parallel()
			parsed, err := ParseAndValidate(tc.uri, ValidateOptions{})
			require.NoError(t, err)
			assert.Equal(t, tc.wantHost, parsed.Summary.Host)
		})
	}
}

func TestValidateTargetHost_ClusterIPRejection(t *testing.T) {
	t.Parallel()

	opts := ValidateOptions{
		ClusterIPs: []netip.Addr{
			netip.MustParseAddr("203.0.113.10"),
			netip.MustParseAddr("2001:db8::10"),
		},
	}

	cases := []string{
		"socks5://203.0.113.10:1080",
		"socks5://[::ffff:203.0.113.10]:1080",
		"socks5://[2001:db8::10]:1080",
	}
	for _, uri := range cases {
		_, err := ParseAndValidate(uri, opts)
		require.ErrorIs(t, err, ErrClusterIPForbidden)
	}

	// Non-cluster test IP must still pass.
	_, err := ParseAndValidate("socks5://203.0.113.11:1080", opts)
	require.NoError(t, err)

	// Optional DNS resolution hook rejecting cluster / private IPs.
	optsWithDNS := ValidateOptions{
		ClusterIPs: opts.ClusterIPs,
		ResolveIPs: func(host string) ([]netip.Addr, error) {
			switch host {
			case "loop.example.com":
				return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
			case "priv.example.com":
				return []netip.Addr{netip.MustParseAddr("10.250.0.1")}, nil
			case "ok.example.com":
				return []netip.Addr{netip.MustParseAddr("198.51.100.55")}, nil
			default:
				return nil, errors.New("nxdomain")
			}
		},
	}
	_, err = ParseAndValidate("socks5://loop.example.com:1080", optsWithDNS)
	require.ErrorIs(t, err, ErrClusterIPForbidden)
	_, err = ParseAndValidate("socks5://priv.example.com:1080", optsWithDNS)
	require.ErrorIs(t, err, ErrForbiddenAddress)
	_, err = ParseAndValidate("socks5://missing.example.com:1080", optsWithDNS)
	require.ErrorIs(t, err, ErrForbiddenAddress)
	_, err = ParseAndValidate("socks5://ok.example.com:1080", optsWithDNS)
	require.NoError(t, err)
}

func TestSanitizeName_ControlAndWhitespaceParity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		raw      string
		fallback string
		want     string
	}{
		{
			name:     "strip_vertical_tab_form_feed_and_nel",
			raw:      "alpha\vbeta\fgamma\u0085delta",
			fallback: "fallback",
			want:     "alphabetagammadelta",
		},
		{
			name:     "preserve_single_space_collapse_across_control_space",
			raw:      "alpha \v beta",
			fallback: "fallback",
			want:     "alpha beta",
		},
		{
			name:     "collapse_tab_newlines_and_non_control_unicode_space",
			raw:      "  alpha\t\n\rbeta\u00a0gamma  ",
			fallback: "fallback",
			want:     "alpha beta gamma",
		},
		{
			name:     "only_stripped_controls_returns_fallback",
			raw:      "\v\f\u0085\x00",
			fallback: "fallback",
			want:     "fallback",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, sanitizeName(tc.raw, tc.fallback))
		})
	}
}
