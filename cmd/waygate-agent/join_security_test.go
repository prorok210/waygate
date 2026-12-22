package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/tunnel"
)

func TestJoinTokenStdinAndRootAutoChown(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)
	tunnelCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)

	const expectedToken = "wgj_stdin_secret_token_98765"
	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: tunnelCert.CertPEM,
		ServerKeyPEM:  tunnelCert.KeyPEM,
		Registry:      reg,
		ResolveNode:   func(context.Context, string) (int64, error) { return 1, nil },
		EnrollHandler: func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != expectedToken {
				return nil, http.StatusUnauthorized, "unauthorized", http.ErrNoCookie
			}
			certPEM, _, signErr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), "agent-stdin-01")
			if signErr != nil {
				return nil, http.StatusBadRequest, "bad_request", signErr
			}
			return &tunnel.EnrollResponse{
				NodeID:      1,
				NodeName:    "stdin-node",
				AgentID:     "agent-stdin-01",
				CACertPEM:   string(ca.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	defer cancelSrv()
	go func() { _ = srv.Serve(srvCtx, ln) }()
	defer func() { _ = ln.Close() }()

	tmp := t.TempDir()
	require.NoError(t, os.Chmod(tmp, 0o700))
	cfgDir := filepath.Join(tmp, "etc")
	dataDir := filepath.Join(tmp, "var")

	// 1. --token-stdin + --token rejected as mutually exclusive.
	var outBuf, errBuf bytes.Buffer
	err = runJoinWithDeps(context.Background(), []string{
		"--server", "tls://" + ln.Addr().String(),
		"--token", expectedToken,
		"--token-stdin",
		"--ca-sha256", caFP,
		"--config-dir", cfgDir,
		"--data-dir", dataDir,
	}, func(string) string { return "" }, joinDeps{stdin: strings.NewReader(expectedToken + "\n")}, &outBuf, &errBuf)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mutually exclusive")

	// 2. --token-stdin + root auto-chown sets ownership on all 6 created paths and omits manual chown warning.
	chowned := map[string][2]int{}
	outBuf.Reset()
	errBuf.Reset()
	err = runJoinWithDeps(context.Background(), []string{
		"--server", "tls://" + ln.Addr().String(),
		"--token-stdin",
		"--ca-sha256", caFP,
		"--name", "stdin-node",
		"--config-dir", cfgDir,
		"--data-dir", dataDir,
	}, func(string) string { return "" }, joinDeps{
		stdin:   strings.NewReader(expectedToken + "\n"),
		geteuid: func() int { return 0 },
		lookupOwner: func(username string) (int, int, error) {
			assert.Equal(t, "waygate-agent", username)
			return 999, 998, nil
		},
		lchown: func(path string, uid, gid int) error {
			chowned[path] = [2]int{uid, gid}
			return nil
		},
	}, &outBuf, &errBuf)
	require.NoError(t, err)

	assert.Contains(t, outBuf.String(), "ownership set to waygate-agent:waygate-agent")
	assert.NotContains(t, outBuf.String(), "warning: join ran as root")
	for _, wantPath := range []string{
		cfgDir,
		filepath.Join(cfgDir, "pki"),
		filepath.Join(cfgDir, "pki", "ca.crt"),
		filepath.Join(cfgDir, "pki", "node.key"),
		filepath.Join(cfgDir, "pki", "node.crt"),
		filepath.Join(cfgDir, "agent.json"),
	} {
		assert.Equal(t, [2]int{999, 998}, chowned[wantPath], "expected auto-chown for %s", wantPath)
	}
}
