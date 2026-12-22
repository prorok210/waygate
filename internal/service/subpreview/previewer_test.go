package subpreview

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreviewerBuildSubURLAndQR(t *testing.T) {
	t.Parallel()

	p := New("https://sub.example.com/", "/custom-sub/")
	assert.Equal(t, "https://sub.example.com/custom-sub/tok123", p.BuildSubURL("tok123"))

	relative := New("", "")
	assert.Equal(t, "/sub/tok123", relative.BuildSubURL("tok123"))

	svg, err := p.RenderQRSVG("https://sub.example.com/custom-sub/tok123")
	require.NoError(t, err)
	assert.Contains(t, svg, "<svg")
}
