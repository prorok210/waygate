//go:build unix

package crypto

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyOwnerUID(t *testing.T) {
	t.Parallel()

	euid := os.Geteuid()
	require.NoError(t, verifyOwnerUID(uint32(euid), euid, "directory"))
	require.NoError(t, verifyOwnerUID(0, euid, "directory"))

	foreignUID := uint32(euid) + 1
	if foreignUID == 0 {
		foreignUID = 1
	}
	err := verifyOwnerUID(foreignUID, euid, "directory")
	require.ErrorIs(t, err, ErrInsecurePermissions)
	assert.Contains(t, err.Error(), "directory owned by uid")
}

func TestVerifyLeafDirChecksModeAndOwner(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "keys")
	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, verifyLeafDir(dir))

	require.NoError(t, os.Chmod(dir, 0o750))
	err := verifyLeafDir(dir)
	require.ErrorIs(t, err, ErrInsecurePermissions)
}
