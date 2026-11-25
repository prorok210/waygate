package ipmgmt

import (
	"errors"
	"testing"
)

func TestManualProvider_CapabilitiesAndValidation(t *testing.T) {
	t.Parallel()

	p, err := NewProvider(ProviderKindManual, map[string]string{
		"label": "any-vps-hoster",
		"ipv4":  "198.51.100.10",
		"ipv6":  "2001:db8::10",
	})
	if err != nil {
		t.Fatalf("NewProvider(manual) unexpected error: %v", err)
	}
	if p.Kind() != ProviderKindManual {
		t.Fatalf("Kind() = %q, want %q", p.Kind(), ProviderKindManual)
	}
	caps := p.Capabilities()
	if caps.CanAllocateIP || caps.CanManageDNS || !caps.RequiresManualIP {
		t.Fatalf("unexpected manual capabilities: %+v", caps)
	}
	if _, ok := p.(IPProvider); ok {
		t.Fatal("manual provider must not implement IPProvider")
	}
	if _, ok := p.(DNSProvider); ok {
		t.Fatal("manual provider must not implement DNSProvider")
	}

	mp := p.(*ManualProvider)
	if err := mp.ValidateIPPair("203.0.113.25", "2001:db8::25"); err != nil {
		t.Fatalf("ValidateIPPair valid RFC 5737/3849 failed: %v", err)
	}
	if err := mp.ValidateIPPair("192.0.2.15", ""); err != nil {
		t.Fatalf("ValidateIPPair IPv4-only failed: %v", err)
	}
	if err := mp.ValidateIPPair("", "2001:db8::15"); err != nil {
		t.Fatalf("ValidateIPPair IPv6-only failed: %v", err)
	}
	if err := mp.ValidateIPPair("", ""); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("ValidateIPPair empty pair expected ErrInvalidIP, got %v", err)
	}

	// Reject forbidden ranges in ValidateConfig and ValidateIPPair.
	badConfigs := []map[string]string{
		{"ipv4": "10.250.0.1"},
		{"ipv4": "172.28.240.1"},
		{"ipv4": "192.168.1.1"},
		{"ipv4": "127.0.0.1"},
		{"ipv4": "100.64.0.1"},
		{"ipv4": "169.254.1.1"},
		{"ipv4": "224.0.0.1"},
		{"ipv4": "0.0.0.0"},
		{"ipv6": "::1"},
		{"ipv6": "::"},
		{"ipv6": "fd00:db8::1"},
		{"ipv6": "fe80::1"},
		{"ipv6": "64:ff9b::192.0.2.1"},
		{"ipv6": "ff02::1"},
		{"ipv6": "::ffff:192.0.2.1"},
		{"ipv4": "2001:db8::1"}, // family mismatch
		{"ipv6": "192.0.2.1"},   // family mismatch
		{"unknown_key": "value"},
	}
	for _, cfg := range badConfigs {
		if _, err := NewProvider(ProviderKindManual, cfg); err == nil {
			t.Errorf("NewProvider(manual, %v) succeeded, expected fail-closed rejection", cfg)
		}
	}

	// Reject unknown provider kind in registry.
	if _, err := NewProvider("unknown-cloud", nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown provider kind, got %v", err)
	}
}
