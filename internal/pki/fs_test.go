package pki

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckWritableDir(t *testing.T) {
	base := t.TempDir()

	// Invalid paths fail closed.
	for _, bad := range []string{"", "   ", "bad\x00dir"} {
		require.ErrorIsf(t, CheckWritableDir(bad), ErrInvalidConfig, "path=%q", bad)
	}

	// Existing writable 0700 dir passes and leaves no preflight temp files behind.
	writable := filepath.Join(base, "writable")
	require.NoError(t, os.Mkdir(writable, 0o700))
	require.NoError(t, os.Chmod(writable, 0o700))
	require.NoError(t, CheckWritableDir(writable))
	entries, err := os.ReadDir(writable)
	require.NoError(t, err)
	assert.Empty(t, entries, "preflight probe must not leave temp files behind")

	// Non-existent nested subdir under writable parent passes without creating it.
	nested := filepath.Join(writable, "a", "b")
	require.NoError(t, CheckWritableDir(nested))
	_, statErr := os.Lstat(filepath.Join(writable, "a"))
	require.ErrorIs(t, statErr, os.ErrNotExist)
	entries, err = os.ReadDir(writable)
	require.NoError(t, err)
	assert.Empty(t, entries, "preflight probe on parent must not leave temp files behind")

	// Unwritable 0500 dir fails with permission error when running non-root.
	if os.Geteuid() != 0 {
		roDir := filepath.Join(base, "ro")
		require.NoError(t, os.Mkdir(roDir, 0o700))
		require.NoError(t, os.Chmod(roDir, 0o500))
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })

		roErr := CheckWritableDir(roDir)
		require.ErrorIs(t, roErr, os.ErrPermission)
		assert.NotContains(t, roErr.Error(), ".waygate-preflight-")
		childErr := CheckWritableDir(filepath.Join(roDir, "child"))
		require.ErrorIs(t, childErr, os.ErrPermission)
		assert.NotContains(t, childErr.Error(), ".waygate-preflight-")
	}

	// Insecure directory modes looser than 0700 fail with ErrInsecurePermissions.
	for _, badMode := range []os.FileMode{0o750, 0o755} {
		looseDir := filepath.Join(base, "loose-"+badMode.String())
		require.NoError(t, os.Mkdir(looseDir, 0o700))
		require.NoError(t, os.Chmod(looseDir, badMode))
		require.ErrorIsf(t, CheckWritableDir(looseDir), ErrInsecurePermissions, "mode=%04o", badMode)
	}

	// Symlink target and symlink intermediate component fail with ErrSymlink.
	linkDir := filepath.Join(base, "linkdir")
	require.NoError(t, os.Symlink(writable, linkDir))
	require.ErrorIs(t, CheckWritableDir(linkDir), ErrSymlink)
	require.ErrorIs(t, CheckWritableDir(filepath.Join(linkDir, "sub")), ErrSymlink)

	// Regular file as target or parent component fails with ErrInvalidConfig.
	regFile := filepath.Join(base, "file.txt")
	require.NoError(t, os.WriteFile(regFile, []byte("data"), 0o600))
	require.ErrorIs(t, CheckWritableDir(regFile), ErrInvalidConfig)
	require.ErrorIs(t, CheckWritableDir(filepath.Join(regFile, "sub")), ErrInvalidConfig)
}

func TestCheckWritableSecretFile(t *testing.T) {
	base := t.TempDir()

	// Invalid file paths fail closed.
	for _, bad := range []string{"", "   ", "bad\x00file", ".", "..", string(filepath.Separator)} {
		require.ErrorIsf(t, CheckWritableSecretFile(bad), ErrInvalidConfig, "path=%q", bad)
	}

	dir := filepath.Join(base, "secrets")
	require.NoError(t, os.Mkdir(dir, 0o700))
	require.NoError(t, os.Chmod(dir, 0o700))

	// Non-existent target file in writable 0700 dir passes and leaves zero temp files.
	missingFile := filepath.Join(dir, "node.key")
	require.NoError(t, CheckWritableSecretFile(missingFile))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)

	// Existing regular file in writable 0700 dir passes.
	existing := filepath.Join(dir, "existing.key")
	require.NoError(t, os.WriteFile(existing, []byte("secret"), 0o600))
	require.NoError(t, CheckWritableSecretFile(existing))

	// Non-existent file under non-existent subdir with writable parent passes without creating dirs.
	nestedFile := filepath.Join(dir, "sub", "agent.json")
	require.NoError(t, CheckWritableSecretFile(nestedFile))
	_, statErr := os.Lstat(filepath.Join(dir, "sub"))
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Symlink target file (live and dangling) fails with ErrSymlink.
	symTarget := filepath.Join(dir, "sym.key")
	require.NoError(t, os.Symlink(existing, symTarget))
	require.ErrorIs(t, CheckWritableSecretFile(symTarget), ErrSymlink)

	danglingTarget := filepath.Join(dir, "dangling.key")
	require.NoError(t, os.Symlink(filepath.Join(dir, "nowhere.key"), danglingTarget))
	require.ErrorIs(t, CheckWritableSecretFile(danglingTarget), ErrSymlink)

	// Directory at target file path fails with ErrInvalidConfig.
	dirAsFile := filepath.Join(dir, "subdir")
	require.NoError(t, os.Mkdir(dirAsFile, 0o700))
	require.ErrorIs(t, CheckWritableSecretFile(dirAsFile), ErrInvalidConfig)

	// Symlink parent directory fails with ErrSymlink.
	linkParent := filepath.Join(base, "linkparent")
	require.NoError(t, os.Symlink(dir, linkParent))
	require.ErrorIs(t, CheckWritableSecretFile(filepath.Join(linkParent, "new.key")), ErrSymlink)

	// Insecure parent directory fails with ErrInsecurePermissions.
	looseDir := filepath.Join(base, "loose-parent")
	require.NoError(t, os.Mkdir(looseDir, 0o700))
	require.NoError(t, os.Chmod(looseDir, 0o755))
	require.ErrorIs(t, CheckWritableSecretFile(filepath.Join(looseDir, "node.key")), ErrInsecurePermissions)

	// Unwritable parent directory fails with permission error when non-root.
	if os.Geteuid() != 0 {
		roDir := filepath.Join(base, "ro-parent")
		require.NoError(t, os.Mkdir(roDir, 0o700))
		require.NoError(t, os.Chmod(roDir, 0o500))
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })

		require.ErrorIs(t, CheckWritableSecretFile(filepath.Join(roDir, "agent.json")), os.ErrPermission)
	}
}
