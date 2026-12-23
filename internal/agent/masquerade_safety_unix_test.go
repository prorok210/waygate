//go:build unix

package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVerifySingboxMasqueradeRejectsHardLinkAndFIFO(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	allowedRoot := filepath.Join(base, "masquerade")
	siteDir := filepath.Join(allowedRoot, "site")
	outsideDir := filepath.Join(base, "outside")
	require.NoError(t, os.MkdirAll(siteDir, 0o700))
	require.NoError(t, os.MkdirAll(outsideDir, 0o700))

	cfg := []byte(fmt.Sprintf(`{"inbounds":[{"type":"hysteria2","tag":"hy2","masquerade":{"type":"file","directory":%q}}]}`, siteDir))

	// Hard-link to a file outside allowedRoot (Nlink > 1) must be rejected.
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	require.NoError(t, os.WriteFile(outsideFile, []byte("secret"), 0o600))
	hardLink := filepath.Join(siteDir, "linked.txt")
	require.NoError(t, os.Link(outsideFile, hardLink))
	err := verifySingboxMasqueradeConfigWithRoot(cfg, allowedRoot)
	require.ErrorIs(t, err, ErrInvalidPath)
	require.Contains(t, err.Error(), "hard links")
	require.NoError(t, os.Remove(hardLink))

	// FIFO inside masquerade dir must fail promptly without blocking.
	fifoPath := filepath.Join(siteDir, "pipe")
	require.NoError(t, syscall.Mkfifo(fifoPath, 0o600))
	err = verifySingboxMasqueradeConfigWithRoot(cfg, allowedRoot)
	require.ErrorIs(t, err, ErrInvalidPath)
	require.NoError(t, os.Remove(fifoPath))
}
