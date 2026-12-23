package topology_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/topology"
)

func TestValidateMasqueradeDirAllowlist(t *testing.T) {
	t.Parallel()

	for _, allowed := range []string{
		"/var/lib/waygate-agent/masquerade",
		"/var/lib/waygate-agent/masquerade/",
		"/var/lib/waygate-agent/masquerade/cover",
		"/var/lib/waygate-agent/masquerade/site/public",
	} {
		require.NoError(t, topology.ValidateMasqueradeDir(allowed, "masquerade.directory"), "expected allowed: %q", allowed)
	}

	for _, blocked := range []string{
		"",
		"masquerade/site",
		"/",
		"/etc",
		"/etc/shadow",
		"/var/lib",
		"/var/lib/cover-site",
		"/var/lib/waygate-agent",
		"/var/lib/waygate-agent/tls-certs",
		"/var/lib/waygate-agent/tls-certs/",
		"/var/lib/waygate-agent/tls-certs/example.com/privkey.pem",
		"/var/lib/waygate-agent/masquerade2",
		"/var/lib/waygate-agent/masquerade/../tls-certs",
		"/var/lib/waygate-agent/masquerade/../../etc",
		"/VAR/LIB/WAYGATE-AGENT/MASQUERADE/site",
	} {
		require.Error(t, topology.ValidateMasqueradeDir(blocked, "masquerade.directory"), "expected rejected: %q", blocked)
	}

	for _, blockedLocal := range []string{"/", "/etc", "/var/lib"} {
		require.Error(t, topology.ValidateLocalFilePath(blockedLocal, "tls_cert_file"), "expected local path rejected: %q", blockedLocal)
	}
}
