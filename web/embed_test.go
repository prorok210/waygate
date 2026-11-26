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
}
