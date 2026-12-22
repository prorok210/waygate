package ipmgmt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogDescriptorsCapabilitiesAndImmutability(t *testing.T) {
	t.Parallel()

	reg := DefaultCatalog()
	all := reg.ListDescriptors()
	require.Len(t, all, 1)

	for _, removedKind := range []string{"manual", "hetzner", "sprintbox", "webdock"} {
		_, ok := reg.GetDescriptor(removedKind)
		assert.False(t, ok, "legacy VM provider %q must not be registered", removedKind)
	}

	cf, ok := reg.GetDescriptor(ProviderKindCloudflare)
	require.True(t, ok)
	assert.Equal(t, CategoryDNS, cf.Category)
	assert.Equal(t, SourceBuiltin, cf.Source)
	assert.True(t, cf.Capabilities.CanManageDNS)
	assert.True(t, cf.Capabilities.CanManageTXT)
	assert.Equal(t, []string{"api_token", "zone_id", "base_url"}, fieldKeys(cf.Fields))
	assert.True(t, cf.Fields[0].Secret)
	assert.True(t, cf.Fields[0].Required)
	assert.False(t, cf.Fields[1].Required)
	assert.True(t, cf.Fields[2].Advanced)
	assert.Equal(t, []string{"record_name", "zone_id", "proxied", "ttl"}, fieldKeys(cf.NodeFields))
	assert.True(t, cf.NodeFields[2].Advanced)
	assert.True(t, cf.NodeFields[3].Advanced)

	// Mutating returned NodeFields must not mutate registry state.
	cf.NodeFields[2].Options[0] = "tampered"
	cfAgain, ok := reg.GetDescriptor(ProviderKindCloudflare)
	require.True(t, ok)
	assert.Equal(t, []string{"false", "true"}, cfAgain.NodeFields[2].Options)
}

func fieldKeys(fields []FieldDescriptor) []string {
	keys := make([]string, 0, len(fields))
	for _, f := range fields {
		keys = append(keys, f.Key)
	}
	return keys
}
