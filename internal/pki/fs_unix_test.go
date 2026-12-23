//go:build unix

package pki

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifyOwnerUID(t *testing.T) {
	t.Parallel()
	require.NoError(t, verifyOwnerUID(1000, 1000, "key file"))
	require.NoError(t, verifyOwnerUID(0, 1000, "key file"))
	require.NoError(t, verifyOwnerUID(0, 0, "directory"))
	require.NoError(t, verifyOwnerUID(1001, -1, "key file"))
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "key file"), ErrInsecurePermissions)
	require.ErrorIs(t, verifyOwnerUID(1001, 1000, "directory"), ErrInsecurePermissions)
}
