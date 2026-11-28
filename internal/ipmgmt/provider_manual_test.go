package ipmgmt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManualProvider_CapabilitiesAndValidation(t *testing.T) {
	t.Parallel()

	p, err := NewProvider(ProviderKindManual, map[string]string{
		"label": "any-vps-hoster",
		"ipv4":  "198.51.100.10",
		"ipv6":  "2001:db8::10",
	})
	require.NoError(t, err)
	assert.Equal(t, ProviderKindManual, p.Kind())

	caps := p.Capabilities()
	assert.False(t, caps.CanAllocateIP)
	assert.False(t, caps.CanManageDNS)
	assert.True(t, caps.RequiresManualIP)
	assert.False(t, caps.CanRotateIP)
	assert.False(t, caps.CanRebootServer)
	assert.Empty(t, caps.RotationFlow)

	_, isIP := p.(IPProvider)
	assert.False(t, isIP, "manual provider must not implement IPProvider")
	_, isDNS := p.(DNSProvider)
	assert.False(t, isDNS, "manual provider must not implement DNSProvider")

	mp, ok := p.(*ManualProvider)
	require.True(t, ok)
	require.NoError(t, mp.ValidateIPPair("203.0.113.25", "2001:db8::25"))
	require.NoError(t, mp.ValidateIPPair("192.0.2.15", ""))
	require.NoError(t, mp.ValidateIPPair("", "2001:db8::15"))
	require.ErrorIs(t, mp.ValidateIPPair("", ""), ErrInvalidIP)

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
		_, err := NewProvider(ProviderKindManual, cfg)
		require.Error(t, err, "NewProvider(manual, %v) succeeded, expected fail-closed rejection", cfg)
	}

	// Reject unknown provider kind in registry.
	_, err = NewProvider("unknown-cloud", nil)
	require.ErrorIs(t, err, ErrInvalidConfig)
}
