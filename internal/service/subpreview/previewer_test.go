package subpreview

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreviewerBuildSubURLAndQR(t *testing.T) {
	t.Parallel()

	p := NewWithMirrors(
		"https://sub.example.com/",
		[]string{"", " https://SUB.EXAMPLE.COM/ ", "https://m1.example.com/", "https://m2.example.com"},
		"/custom-sub/",
	)
	assert.Equal(t, "https://sub.example.com/custom-sub/tok123", p.BuildSubURL("tok123"))
	assert.Equal(t, []MirrorLink{
		{BaseURL: "https://m1.example.com", SubURL: "https://m1.example.com/custom-sub/tok123"},
		{BaseURL: "https://m2.example.com", SubURL: "https://m2.example.com/custom-sub/tok123"},
	}, p.BuildSubMirrors("tok123"))

	relative := New("", "")
	assert.Equal(t, "/sub/tok123", relative.BuildSubURL("tok123"))
	assert.Nil(t, relative.BuildSubMirrors("tok123"))

	onlyPrimary := NewWithMirrors("https://sub.example.com", []string{"https://sub.example.com/"}, "sub")
	assert.Nil(t, onlyPrimary.BuildSubMirrors("tok123"))

	svg, err := p.RenderQRSVG("https://sub.example.com/custom-sub/tok123")
	require.NoError(t, err)
	assert.Contains(t, svg, "<svg")
}
