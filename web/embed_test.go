//go:build embedweb

package web

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmbeddedDistContainsIndexHTML(t *testing.T) {
	require.True(t, Embedded(), "expected Embedded() == true with embedweb tag")
	sub, err := DistFS()
	require.NoError(t, err, "DistFS()")
	data, err := fs.ReadFile(sub, "index.html")
	require.NoError(t, err, "read embedded index.html")
	assert.Contains(t, string(data), "waygate", "embedded index.html must reference waygate")

	jsChunks, err := fs.Glob(sub, "assets/*.js")
	require.NoError(t, err, "glob embedded JS chunks")
	assert.GreaterOrEqual(t, len(jsChunks), 2, "expected route-split JS chunks in embedded dist")

	cssFiles, err := fs.Glob(sub, "assets/*.css")
	require.NoError(t, err, "glob embedded CSS assets")
	assert.GreaterOrEqual(t, len(cssFiles), 1, "expected CSS bundle in embedded dist")
}
