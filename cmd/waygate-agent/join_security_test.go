package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

func TestResolveJoinOutputPathsWritablePKIAndOverrides(t *testing.T) {
	t.Parallel()

	// Default /etc/waygate-agent keeps config read-only and stores mutable PKI under /var/lib/waygate-agent/pki.
	defaultPaths := resolveJoinOutputPaths(joinFlags{
		configDir: defaultJoinConfigDir,
		dataDir:   defaultJoinDataDir,
	})
	assert.Equal(t, "/var/lib/waygate-agent/pki", defaultPaths.pkiDir)
	assert.Equal(t, "/var/lib/waygate-agent/pki/ca.crt", defaultPaths.caPath)
	assert.Equal(t, "/var/lib/waygate-agent/pki/node.crt", defaultPaths.certPath)
	assert.Equal(t, "/var/lib/waygate-agent/pki/node.key", defaultPaths.keyPath)
	assert.Equal(t, "/etc/waygate-agent/agent.json", defaultPaths.cfgPath)

	// Default /etc/waygate-agent with custom --data-dir still places PKI under writable <data-dir>/pki.
	customDataPaths := resolveJoinOutputPaths(joinFlags{
		configDir: defaultJoinConfigDir,
		dataDir:   "/opt/waygate-data",
	})
	assert.Equal(t, "/opt/waygate-data/pki", customDataPaths.pkiDir)

	// Explicit --pki-dir overrides both default and custom config-dir placement.
	overridePaths := resolveJoinOutputPaths(joinFlags{
		configDir: defaultJoinConfigDir,
		dataDir:   defaultJoinDataDir,
		pkiDir:    "/srv/custom-pki",
	})
	assert.Equal(t, "/srv/custom-pki", overridePaths.pkiDir)
	assert.Equal(t, "/srv/custom-pki/node.key", overridePaths.keyPath)

	// Custom --config-dir without --pki-dir preserves <config-dir>/pki for existing single/split layouts.
	customCfgPaths := resolveJoinOutputPaths(joinFlags{
		configDir: "/tmp/custom-etc",
		dataDir:   "/tmp/custom-var",
	})
	assert.Equal(t, "/tmp/custom-etc/pki", customCfgPaths.pkiDir)

	// Root next-steps guidance includes chown for PKI dir when outside config dir.
	var nextBuf bytes.Buffer
	writeJoinNextStepsWithChownAndPKI(&nextBuf, "/etc/waygate-agent/agent.json", "/etc/waygate-agent", "/var/lib/waygate-agent/pki", 0, false)
	assert.Contains(t, nextBuf.String(), "chown -R waygate-agent:waygate-agent /etc/waygate-agent")
	assert.Contains(t, nextBuf.String(), "chown -R waygate-agent:waygate-agent /var/lib/waygate-agent/pki")

	// EROFS renewal error includes actionable migration hint to writable <data-dir>/pki.
	erofsMsg := formatCertRenewError("/etc/waygate-agent/pki/node.crt", "/var/lib/waygate-agent", fmt.Errorf("write: %w", syscall.EROFS))
	assert.Contains(t, erofsMsg, "read-only PKI path /etc/waygate-agent/pki/node.crt")
	assert.Contains(t, erofsMsg, "/var/lib/waygate-agent/pki")
}

func TestJoinExplicitPKIDirWritesAndAutoChownsSeparateWritableDir(t *testing.T) {
	ca, err := pki.InitCA()
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)
	tunnelCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)

	const tok = "wgj_explicit_pki_dir_token_1234"
	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: tunnelCert.CertPEM,
		ServerKeyPEM:  tunnelCert.KeyPEM,
		Registry:      reg,
		ResolveNode:   func(context.Context, string) (int64, error) { return 1, nil },
		EnrollHandler: func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != tok {
				return nil, http.StatusUnauthorized, "unauthorized", http.ErrNoCookie
			}
			certPEM, _, signErr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), "agent-pki-01")
			if signErr != nil {
				return nil, http.StatusBadRequest, "bad_request", signErr
			}
			return &tunnel.EnrollResponse{
				NodeID:      1,
				NodeName:    "pki-node",
				AgentID:     "agent-pki-01",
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
	pkiDir := filepath.Join(dataDir, "pki")

	chowned := map[string][2]int{}
	var outBuf, errBuf bytes.Buffer
	err = runJoinWithDeps(context.Background(), []string{
		"--server", "tls://" + ln.Addr().String(),
		"--token-stdin",
		"--ca-sha256", caFP,
		"--name", "pki-node",
		"--config-dir", cfgDir,
		"--data-dir", dataDir,
		"--pki-dir", pkiDir,
	}, func(string) string { return "" }, joinDeps{
		stdin:   strings.NewReader(tok + "\n"),
		geteuid: func() int { return 0 },
		lookupOwner: func(string) (int, int, error) {
			return 999, 998, nil
		},
		lchown: func(path string, uid, gid int) error {
			chowned[path] = [2]int{uid, gid}
			return nil
		},
	}, &outBuf, &errBuf)
	require.NoError(t, err)

	cfgBytes, err := os.ReadFile(filepath.Join(cfgDir, "agent.json"))
	require.NoError(t, err)
	var cfg AgentConfig
	require.NoError(t, json.Unmarshal(cfgBytes, &cfg))
	assert.Equal(t, filepath.Join(pkiDir, "ca.crt"), cfg.CACertPath)
	assert.Equal(t, filepath.Join(pkiDir, "node.crt"), cfg.ServerCertPath)
	assert.Equal(t, filepath.Join(pkiDir, "node.key"), cfg.ServerKeyPath)
	_, statErr := os.Stat(filepath.Join(cfgDir, "pki"))
	assert.True(t, os.IsNotExist(statErr), "pki dir must not be created inside read-only config dir")

	for _, wantPath := range []string{
		dataDir,
		cfgDir,
		pkiDir,
		filepath.Join(pkiDir, "ca.crt"),
		filepath.Join(pkiDir, "node.key"),
		filepath.Join(pkiDir, "node.crt"),
		filepath.Join(cfgDir, "agent.json"),
	} {
		assert.Equal(t, [2]int{999, 998}, chowned[wantPath], "expected auto-chown for %s", wantPath)
	}
}
