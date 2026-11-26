package version

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestString(t *testing.T) {
	got := String("waygated")
	require.NotEmpty(t, got)
	for _, want := range []string{"waygated", Version, Commit, BuildDate} {
		require.Contains(t, got, want)
	}

	fallback := String("")
	require.True(t, strings.HasPrefix(fallback, "waygate "), "String(\"\") = %q, expected fallback prefix", fallback)
	assert.Contains(t, fallback, Version)
}
