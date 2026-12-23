//go:build unix

package safeio

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifyOwnerUID(t *testing.T) {
	t.Parallel()
	require.NoError(t, verifyOwnerUID(1000, 1000, "file"))
	require.NoError(t, verifyOwnerUID(0, 1000, "file"))
	require.NoError(t, verifyOwnerUID(0, 0, "directory"))
	require.NoError(t, verifyOwnerUID(1001, -1, "file"))
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "file"), ErrInsecurePermissions)
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "directory"), ErrInsecurePermissions)
}
