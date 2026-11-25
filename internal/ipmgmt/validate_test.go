package ipmgmt

import (
	"errors"
	"testing"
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
		if err != nil {
			t.Fatalf("ValidatePublicIP(%q) unexpected error: %v", tc.raw, err)
		}
		if family != tc.wantFamily {
			t.Errorf("ValidatePublicIP(%q) family = %q, want %q", tc.raw, family, tc.wantFamily)
		}
		if addr.String() != tc.wantCanon {
			t.Errorf("ValidatePublicIP(%q) canonical = %q, want %q", tc.raw, addr.String(), tc.wantCanon)
		}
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
		{"v4_compat_v6", "::192.0.2.1"},
		{"zoned_link_local", "fe80::1%eth0"},
		{"zoned_doc", "2001:db8::1%eth0"},
	}

	for _, tc := range forbidden {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := ValidatePublicIP(tc.ip)
			if err == nil {
				t.Fatalf("ValidatePublicIP(%q) succeeded, expected rejection", tc.ip)
			}
			if !errors.Is(err, ErrInvalidIP) {
				t.Errorf("ValidatePublicIP(%q) error %v does not wrap ErrInvalidIP", tc.ip, err)
			}
		})
	}
}

func TestValidatePublicIPFamily(t *testing.T) {
	t.Parallel()

	if _, err := ValidatePublicIPFamily("192.0.2.1", FamilyIPv6); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected family mismatch error for IPv4 checked as IPv6, got %v", err)
	}
	if _, err := ValidatePublicIPFamily("2001:db8::1", FamilyIPv4); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected family mismatch error for IPv6 checked as IPv4, got %v", err)
	}
	if _, err := ValidatePublicIPFamily("192.0.2.1", "ipv5"); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected error for unknown family, got %v", err)
	}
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
	}
	for _, tc := range valid {
		got, err := ValidateFQDN(tc.in)
		if err != nil {
			t.Fatalf("ValidateFQDN(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ValidateFQDN(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"localhost",
		"api.localhost",
		"node.local",
		"node.internal",
		"192.0.2.10",
		"2001:db8::1",
		"singlelabel",
		"-bad.example.com",
		"bad-.example.com",
		"bad..example.com",
		"bad_name.example.com",
		"bad space.example.com",
	}
	for _, raw := range invalid {
		if _, err := ValidateFQDN(raw); err == nil {
			t.Errorf("ValidateFQDN(%q) succeeded, expected error", raw)
		}
	}
}

func TestValidateBaseURL(t *testing.T) {
	t.Parallel()

	if got, err := ValidateBaseURL("https://api.example.com/v1/", false); err != nil || got != "https://api.example.com/v1" {
		t.Fatalf("ValidateBaseURL https = (%q, %v)", got, err)
	}
	if _, err := ValidateBaseURL("http://api.example.com/v1", true); err == nil {
		t.Fatal("expected remote http base_url to be rejected even when allowLoopbackHTTP=true")
	}
	if _, err := ValidateBaseURL("http://127.0.0.1:8080", false); err == nil {
		t.Fatal("expected loopback http base_url to be rejected when allowLoopbackHTTP=false")
	}
	if got, err := ValidateBaseURL("http://127.0.0.1:8080/", true); err != nil || got != "http://127.0.0.1:8080" {
		t.Fatalf("expected loopback http base_url accepted when allowLoopbackHTTP=true, got (%q, %v)", got, err)
	}
	if _, err := ValidateBaseURL("https://user:pass@api.example.com/v1", false); err == nil {
		t.Fatal("expected userinfo in base_url to be rejected")
	}
	if _, err := ValidateBaseURL("https://api.example.com/v1?x=1", false); err == nil {
		t.Fatal("expected query in base_url to be rejected")
	}
}

func TestDecodeStrictJSON(t *testing.T) {
	t.Parallel()

	type sample struct {
		A string `json:"a"`
	}
	var dst sample
	if err := decodeStrictJSON([]byte(`{"a":"ok"}`), &dst); err != nil || dst.A != "ok" {
		t.Fatalf("valid JSON failed: %v, dst=%+v", err, dst)
	}
	if err := decodeStrictJSON([]byte(`{"a":"ok","extra":1}`), &dst); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}
	if err := decodeStrictJSON([]byte(`{"a":"ok"}{"a":"trail"}`), &dst); err == nil {
		t.Fatal("expected trailing JSON object to be rejected")
	}
}
