package cluster

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func TestReloadableAgentClientFactoryReloadAndCallbacks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ca.crt"), ca.CertPEM, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "waygated.crt"), cli.CertPEM, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "waygated.key"), cli.KeyPEM, 0o600))

	f := NewReloadableAgentClientFactory(dir, 3*time.Second, nil, nil)
	f.SetRevocationChecker(func(_ context.Context, _ string) (bool, error) { return false, nil })
	f.SetOnPeerCertObserved(func(_ int64, _ string, _ time.Time) {})
	require.NoError(t, f.Reload())
	require.NotNil(t, f.MinExpiryDays(time.Now()))
	require.NoError(t, f.Reload()) // exercises reload path on initialized factory
	f.Evict("198.51.100.1:9223")
	f.Reset()
	f.Close()
}
