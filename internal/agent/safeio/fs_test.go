package safeio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSecretFileNoSymlink(t *testing.T) {
	dir := t.TempDir()

	// 0600 and 0400 regular secret files are permitted.
	f600 := filepath.Join(dir, "secret-600.txt")
	require.NoError(t, os.WriteFile(f600, []byte("tok-600\n"), 0o600))
	got, err := ReadSecretFileNoSymlink(f600, 1024)
	require.NoError(t, err)
	assert.Equal(t, []byte("tok-600\n"), got)

	f400 := filepath.Join(dir, "secret-400.txt")
	require.NoError(t, os.WriteFile(f400, []byte("tok-400\n"), 0o400))
	t.Cleanup(func() { _ = os.Chmod(f400, 0o600) })
	got, err = ReadSecretFileNoSymlink(f400, 1024)
	require.NoError(t, err)
	assert.Equal(t, []byte("tok-400\n"), got)

	// Group-readable (0640), world-readable (0644), and executable (0700) files fail closed.
	for _, perm := range []os.FileMode{0o640, 0o644, 0o700} {
		p := filepath.Join(dir, "bad-perm.txt")
		require.NoError(t, os.WriteFile(p, []byte("secret"), 0o600))
		require.NoError(t, os.Chmod(p, perm))
		_, err = ReadSecretFileNoSymlink(p, 1024)
		require.ErrorIs(t, err, ErrInsecurePermissions, "mode %04o must be rejected", perm)
	}

	// Symlink target fails closed.
	sym := filepath.Join(dir, "secret-link.txt")
	require.NoError(t, os.Symlink(f600, sym))
	_, err = ReadSecretFileNoSymlink(sym, 1024)
	require.ErrorIs(t, err, ErrSymlink)

	// Directory and oversized files fail closed.
	_, err = ReadSecretFileNoSymlink(dir, 1024)
	require.ErrorIs(t, err, ErrInvalidPath)

	_, err = ReadSecretFileNoSymlink(f600, 4)
	require.ErrorIs(t, err, ErrInvalidPath)
}
