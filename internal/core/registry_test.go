package core_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	_ "github.com/prorok210/waygate/internal/driver"
)

type stubDriver struct {
	spec core.CoreSpec
}

func (s *stubDriver) Spec() core.CoreSpec                            { return s.spec }
func (s *stubDriver) NormalizeCoreConfig(raw string) (string, error) { return raw, nil }
func (s *stubDriver) ValidateNode(_ core.NodeContext) error          { return nil }
func (s *stubDriver) Render(_ core.RenderContext) (core.RenderedConfig, error) {
	return core.RenderedConfig{Format: s.spec.ConfigFormat}, nil
}
func (s *stubDriver) ValidateWireConfig(_ []byte) error { return nil }

func TestDefaultRegistryAndSpecs(t *testing.T) {
	reg := core.DefaultRegistry()
	require.NotNil(t, reg)

	specs := reg.List()
	require.Len(t, specs, 3)
	assert.Equal(t, core.CoreTypeHAProxy, specs[0].Type)
	assert.Equal(t, "HAProxy (L4)", specs[0].DisplayName)
	assert.Equal(t, core.FormatHAProxy, specs[0].ConfigFormat)
	if specs[0].TemplateFormat != core.FormatJSON {
		t.Fatalf("expected TemplateFormat %q, got %q", core.FormatJSON, specs[0].TemplateFormat)
	}
	assert.False(t, specs[0].Capabilities.SupportsClientTermination)
	assert.True(t, specs[0].Capabilities.SupportsL4Passthrough)
	assert.False(t, specs[0].Capabilities.SupportsLiveUserSync)
	assert.False(t, specs[0].Capabilities.SupportsTrafficStats)
	assert.True(t, specs[0].Capabilities.SupportsGracefulReload)
	assert.True(t, specs[0].Capabilities.SupportsRawTemplate)

	assert.Equal(t, core.CoreTypeSingbox, specs[1].Type)
	if specs[1].ConfigFormat != core.FormatJSON {
		t.Fatalf("expected ConfigFormat %q, got %q", core.FormatJSON, specs[1].ConfigFormat)
	}
	if specs[1].TemplateFormat != core.FormatJSON {
		t.Fatalf("expected TemplateFormat %q, got %q", core.FormatJSON, specs[1].TemplateFormat)
	}
	assert.True(t, specs[1].Capabilities.SupportsClientTermination)
	assert.False(t, specs[1].Capabilities.SupportsL4Passthrough)
	assert.False(t, specs[1].Capabilities.SupportsLiveUserSync)
	assert.True(t, specs[1].Capabilities.SupportsTrafficStats)
	assert.False(t, specs[1].Capabilities.SupportsGracefulReload)
	assert.True(t, specs[1].Capabilities.SupportsRawTemplate)

	assert.Equal(t, core.CoreTypeXray, specs[2].Type)
	assert.Equal(t, "Xray (VLESS)", specs[2].DisplayName)
	if specs[2].ConfigFormat != core.FormatJSON {
		t.Fatalf("expected ConfigFormat %q, got %q", core.FormatJSON, specs[2].ConfigFormat)
	}
	if specs[2].TemplateFormat != core.FormatJSON {
		t.Fatalf("expected TemplateFormat %q, got %q", core.FormatJSON, specs[2].TemplateFormat)
	}
	assert.True(t, specs[2].Capabilities.SupportsClientTermination)
	assert.False(t, specs[2].Capabilities.SupportsL4Passthrough)
	assert.True(t, specs[2].Capabilities.SupportsLiveUserSync)
	assert.True(t, specs[2].Capabilities.SupportsTrafficStats)
	assert.False(t, specs[2].Capabilities.SupportsGracefulReload)
	assert.True(t, specs[2].Capabilities.SupportsRawTemplate)

	xDrv, ok := reg.Get(core.CoreTypeXray)
	require.True(t, ok)
	assert.Equal(t, core.CoreTypeXray, xDrv.Spec().Type)

	resolvedDefault, err := reg.Resolve("")
	require.NoError(t, err)
	assert.Equal(t, core.CoreTypeXray, resolvedDefault.Spec().Type)

	_, err = reg.Resolve("unknown-core")
	require.ErrorIs(t, err, core.ErrUnknownCoreType)
}

func TestRegistryFailClosedAndConcurrency(t *testing.T) {
	reg := core.NewRegistry()

	require.ErrorIs(t, reg.Register(nil), core.ErrInvalidCoreDriver)
	require.ErrorIs(t, reg.Register(&stubDriver{spec: core.CoreSpec{Type: "", DisplayName: "x", ConfigFormat: "json"}}), core.ErrInvalidCoreDriver)
	require.ErrorIs(t, reg.Register(&stubDriver{spec: core.CoreSpec{Type: "bad type!", DisplayName: "x", ConfigFormat: "json"}}), core.ErrInvalidCoreDriver)
	require.ErrorIs(t, reg.Register(&stubDriver{spec: core.CoreSpec{Type: "-bad", DisplayName: "x", ConfigFormat: "json"}}), core.ErrInvalidCoreDriver)
	require.ErrorIs(t, reg.Register(&stubDriver{spec: core.CoreSpec{Type: "custom", DisplayName: "", ConfigFormat: "json"}}), core.ErrInvalidCoreDriver)
	require.ErrorIs(t, reg.Register(&stubDriver{spec: core.CoreSpec{Type: "custom", DisplayName: "Custom", ConfigFormat: ""}}), core.ErrInvalidCoreDriver)

	custom := &stubDriver{spec: core.CoreSpec{Type: "custom-core", DisplayName: "Custom Core", ConfigFormat: "json"}}
	require.NoError(t, reg.Register(custom))
	require.ErrorIs(t, reg.Register(custom), core.ErrDuplicateCoreType)

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			typ := fmt.Sprintf("worker-%d", id)
			_ = reg.Register(&stubDriver{spec: core.CoreSpec{Type: typ, DisplayName: typ, ConfigFormat: "json"}})
			_, _ = reg.Get(typ)
			_ = reg.List()
		}(i)
	}
	wg.Wait()

	specs := reg.List()
	assert.Len(t, specs, 17)
}
