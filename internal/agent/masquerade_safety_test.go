package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifySingboxMasqueradeConfigSafety(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	allowedRoot := filepath.Join(base, "masquerade")
	siteDir := filepath.Join(allowedRoot, "site")
	nestedDir := filepath.Join(siteDir, "assets")
	outsideDir := filepath.Join(base, "outside")
	require.NoError(t, os.MkdirAll(nestedDir, 0o700))
	require.NoError(t, os.MkdirAll(outsideDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(siteDir, "index.html"), []byte("<h1>ok</h1>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(nestedDir, "app.css"), []byte("body{}"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("secret"), 0o600))

	cfgWithMasq := func(masqJSON string) []byte {
		return []byte(fmt.Sprintf(`{"inbounds":[{"type":"hysteria2","tag":"hy2","masquerade":%s}]}`, masqJSON))
	}

	// Valid directory inside allowedRoot (both object and file:// forms).
	require.NoError(t, verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`{"type":"file","directory":%q}`, siteDir)), allowedRoot))
	require.NoError(t, verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`"file://%s"`, filepath.ToSlash(siteDir))), allowedRoot))
	// Non-file masquerade forms pass without touching disk.
	require.NoError(t, verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(`{"type":"proxy","url":"https://example.com"}`), allowedRoot))
	require.NoError(t, verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(`{"type":"string","status_code":200,"content":"ok"}`), allowedRoot))

	// Disallowed directories outside allowedRoot and traversal.
	for _, bad := range []string{
		"/",
		"/etc",
		"/var/lib",
		"/var/lib/waygate-agent/tls-certs/",
		"/var/lib/waygate-agent/tls-certs/example.com",
		outsideDir,
		siteDir + "/../outside",
		allowedRoot + "/missing",
		filepath.Join(siteDir, "index.html"),
	} {
		err := verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`{"type":"file","directory":%q}`, bad)), allowedRoot)
		require.Error(t, err, "directory %q must be rejected", bad)
	}

	// Uppercase FILE:// URL is rejected.
	require.Error(t, verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`"FILE://%s"`, filepath.ToSlash(siteDir))), allowedRoot))

	// Symlink directory pointing outside allowedRoot is rejected.
	symDir := filepath.Join(allowedRoot, "escape-dir")
	require.NoError(t, os.Symlink(outsideDir, symDir))
	err := verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`{"type":"file","directory":%q}`, symDir)), allowedRoot)
	require.ErrorIs(t, err, ErrSymlink)

	// Symlink file inside site directory pointing outside allowedRoot is rejected.
	symFile := filepath.Join(siteDir, "leak.txt")
	require.NoError(t, os.Symlink(filepath.Join(outsideDir, "secret.txt"), symFile))
	err = verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`{"type":"file","directory":%q}`, siteDir)), allowedRoot)
	require.ErrorIs(t, err, ErrSymlink)
	require.NoError(t, os.Remove(symFile))

	// Nested symlink subdirectory inside site directory is rejected.
	symSubDir := filepath.Join(siteDir, "sub-escape")
	require.NoError(t, os.Symlink(outsideDir, symSubDir))
	err = verifySingboxMasqueradeConfigWithRoot(cfgWithMasq(fmt.Sprintf(`{"type":"file","directory":%q}`, siteDir)), allowedRoot)
	require.ErrorIs(t, err, ErrSymlink)
}
