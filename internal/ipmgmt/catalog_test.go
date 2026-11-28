package ipmgmt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogDescriptorsCapabilitiesAndImmutability(t *testing.T) {
	t.Parallel()

	reg := DefaultCatalog()

	man, ok := reg.GetDescriptor(ProviderKindManual)
	require.True(t, ok)
	assert.True(t, man.Capabilities.RequiresManualIP)
	assert.False(t, man.Capabilities.CanAllocateIP)
	assert.False(t, man.Capabilities.CanManageDNS)
	assert.False(t, man.Capabilities.CanRotateIP)
	assert.False(t, man.Capabilities.CanRebootServer)
	assert.Empty(t, man.Capabilities.RotationFlow)

	hz, ok := reg.GetDescriptor(ProviderKindHetzner)
	require.True(t, ok)
	assert.True(t, hz.Capabilities.CanAllocateIP)
	assert.False(t, hz.Capabilities.CanManageDNS)
	assert.False(t, hz.Capabilities.RequiresManualIP)
	assert.True(t, hz.Capabilities.CanRotateIP)
	assert.True(t, hz.Capabilities.CanRebootServer)
	assert.Equal(t, HetznerPrimaryRotationFlow(), hz.Capabilities.RotationFlow)

	// Mutating returned RotationFlow must not mutate registry state.
	hz.Capabilities.RotationFlow[0] = "tampered-step"
	hzAgain, ok := reg.GetDescriptor(ProviderKindHetzner)
	require.True(t, ok)
	assert.Equal(t, HetznerPrimaryRotationFlow(), hzAgain.Capabilities.RotationFlow)

	sb, ok := reg.GetDescriptor(ProviderKindSprintbox)
	require.True(t, ok)
	assert.True(t, sb.Capabilities.CanAllocateIP)
	assert.False(t, sb.Capabilities.CanManageDNS)
	assert.False(t, sb.Capabilities.CanRotateIP)
	assert.False(t, sb.Capabilities.CanRebootServer)
	assert.Empty(t, sb.Capabilities.RotationFlow)

	cf, ok := reg.GetDescriptor(ProviderKindCloudflare)
	require.True(t, ok)
	assert.True(t, cf.Capabilities.CanManageDNS)
	assert.False(t, cf.Capabilities.CanAllocateIP)
	assert.False(t, cf.Capabilities.CanRotateIP)
	assert.False(t, cf.Capabilities.CanRebootServer)
	assert.Empty(t, cf.Capabilities.RotationFlow)
}
