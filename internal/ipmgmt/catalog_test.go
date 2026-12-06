package ipmgmt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogDescriptorsCapabilitiesAndImmutability(t *testing.T) {
	t.Parallel()

	reg := DefaultCatalog()

	_, hasManual := reg.GetDescriptor(ProviderKindManual)
	assert.False(t, hasManual, "manual provider must not be registered in catalog")

	hz, ok := reg.GetDescriptor(ProviderKindHetzner)
	require.True(t, ok)
	assert.True(t, hz.Capabilities.CanAllocateIP)
	assert.False(t, hz.Capabilities.CanManageDNS)
	assert.False(t, hz.Capabilities.RequiresManualIP)
	assert.True(t, hz.Capabilities.CanRotateIP)
	assert.True(t, hz.Capabilities.CanRebootServer)
	assert.True(t, hz.Capabilities.CanDiscoverServers)
	assert.Equal(t, HetznerPrimaryRotationFlow(), hz.Capabilities.RotationFlow)

	assert.Equal(t, []string{"api_token", "base_url"}, fieldKeys(hz.Fields))
	assert.False(t, hz.Fields[0].Advanced)
	assert.True(t, hz.Fields[1].Advanced)
	assert.Equal(t, []string{
		"server_id",
		"ip_type",
		"datacenter",
		"home_location",
		"primary_ip_id_ipv4",
		"primary_ip_id_ipv6",
	}, fieldKeys(hz.NodeFields))
	assert.True(t, hz.NodeFields[0].Required)
	assert.Equal(t, HetznerIPTypePrimary, hz.NodeFields[1].Placeholder)
	assert.True(t, hz.NodeFields[2].Advanced)
	assert.True(t, hz.NodeFields[3].Advanced)
	assert.True(t, hz.NodeFields[4].Advanced)
	assert.True(t, hz.NodeFields[5].Advanced)

	// Mutating returned RotationFlow or NodeFields must not mutate registry state.
	hz.Capabilities.RotationFlow[0] = "tampered-step"
	hz.NodeFields[1].Options[0] = "tampered-option"
	hzAgain, ok := reg.GetDescriptor(ProviderKindHetzner)
	require.True(t, ok)
	assert.Equal(t, HetznerPrimaryRotationFlow(), hzAgain.Capabilities.RotationFlow)
	assert.Equal(t, []string{HetznerIPTypePrimary, HetznerIPTypeFloating}, hzAgain.NodeFields[1].Options)

	sb, ok := reg.GetDescriptor(ProviderKindSprintbox)
	require.True(t, ok)
	assert.True(t, sb.Capabilities.CanAllocateIP)
	assert.False(t, sb.Capabilities.CanManageDNS)
	assert.False(t, sb.Capabilities.CanRotateIP)
	assert.False(t, sb.Capabilities.CanRebootServer)
	assert.Empty(t, sb.Capabilities.RotationFlow)
	assert.Equal(t, []string{
		"api_token",
		"auth_scheme",
		"base_url",
		"endpoint_list_ips",
		"endpoint_allocate_ip",
		"endpoint_attach_ip",
		"endpoint_detach_ip",
		"endpoint_release_ip",
	}, fieldKeys(sb.Fields))
	for i := 1; i < len(sb.Fields); i++ {
		assert.True(t, sb.Fields[i].Advanced, "expected sprintbox field %s to be advanced", sb.Fields[i].Key)
	}
	assert.Equal(t, []string{"server_id"}, fieldKeys(sb.NodeFields))
	assert.True(t, sb.NodeFields[0].Required)

	cf, ok := reg.GetDescriptor(ProviderKindCloudflare)
	require.True(t, ok)
	assert.True(t, cf.Capabilities.CanManageDNS)
	assert.False(t, cf.Capabilities.CanAllocateIP)
	assert.False(t, cf.Capabilities.CanRotateIP)
	assert.False(t, cf.Capabilities.CanRebootServer)
	assert.Empty(t, cf.Capabilities.RotationFlow)
	assert.Equal(t, []string{"api_token", "zone_id", "base_url"}, fieldKeys(cf.Fields))
	assert.False(t, cf.Fields[1].Required)
	assert.True(t, cf.Fields[2].Advanced)
	assert.Equal(t, []string{"record_name", "zone_id", "proxied", "ttl"}, fieldKeys(cf.NodeFields))
	assert.True(t, cf.NodeFields[2].Advanced)
	assert.True(t, cf.NodeFields[3].Advanced)
}

func fieldKeys(fields []FieldDescriptor) []string {
	keys := make([]string, 0, len(fields))
	for _, f := range fields {
		keys = append(keys, f.Key)
	}
	return keys
}
