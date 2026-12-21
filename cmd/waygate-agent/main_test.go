package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/tunnel"
)

func TestRunVersionAndUsage(t *testing.T) {
	for _, flag := range []string{"version", "--version", "-v"} {
		var out, errBuf bytes.Buffer
		code := run([]string{flag}, &out, &errBuf)
		require.Equal(t, 0, code, "run(%q)", flag)
		assert.Contains(t, out.String(), "waygate-agent", "run(%q)", flag)
	}

	var out, errBuf bytes.Buffer
	assert.Equal(t, 2, run(nil, &out, &errBuf), "empty args")
	assert.Equal(t, 2, run([]string{"unknown"}, &out, &errBuf), "unknown cmd")
}

func TestParseServeConfigPrecedenceAndStrictJSON(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "agent.json")
	cfgJSON := `{
		"listen_addr": "10.250.0.2:9223",
		"role": "node",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/tmp/xray.json"
	}`
	require.NoError(t, os.WriteFile(cfgFile, []byte(cfgJSON), 0o600))

	env := map[string]string{
		"WAYGATE_AGENT_CONFIG":      cfgFile,
		"WAYGATE_AGENT_LISTEN_ADDR": "172.28.240.2:9223",
		"WAYGATE_AGENT_ROLE":        "node",
	}
	getenv := func(k string) string { return env[k] }

	var errBuf bytes.Buffer
	cfg, err := parseServeConfig([]string{"--listen", "127.0.0.1:9223"}, getenv, &errBuf)
	require.NoError(t, err)
	// CLI flag overrides env; env overrides file; file overrides defaults.
	assert.Equal(t, "127.0.0.1:9223", cfg.ListenAddr)
	assert.Equal(t, "node", cfg.Role)
	assert.Equal(t, "/tmp/ca.crt", cfg.CACertPath)
	assert.Equal(t, "/tmp/xray.json", cfg.XrayConfigPath)
	assert.Equal(t, "/var/lib/waygate-agent/cores", cfg.CoresDir)

	// cores_dir precedence: JSON < WAYGATE_AGENT_CORES_DIR < --cores-dir.
	coresCfgFile := filepath.Join(dir, "agent-cores.json")
	require.NoError(t, os.WriteFile(coresCfgFile, []byte(`{
		"listen_addr": "127.0.0.1:9223",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"cores_dir": "/var/lib/waygate-agent/custom-cores"
	}`), 0o600))
	parsedCoresJSON, err := parseServeConfig([]string{"--config", coresCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate-agent/custom-cores", parsedCoresJSON.CoresDir)

	parsedCoresEnv, err := parseServeConfig([]string{"--config", coresCfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_CORES_DIR" {
			return "/var/lib/waygate-agent/env-cores"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate-agent/env-cores", parsedCoresEnv.CoresDir)

	parsedCoresFlag, err := parseServeConfig([]string{"--config", coresCfgFile, "--cores-dir", "/var/lib/waygate-agent/flag-cores"}, func(k string) string {
		if k == "WAYGATE_AGENT_CORES_DIR" {
			return "/var/lib/waygate-agent/env-cores"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate-agent/flag-cores", parsedCoresFlag.CoresDir)

	// Unknown JSON field in config file must fail closed.
	badCfgFile := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badCfgFile, []byte(`{"listen_addr":"127.0.0.1:9223","unknown_field":true}`), 0o600))
	_, err = parseServeConfig([]string{"--config", badCfgFile}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected unknown field in JSON config to be rejected")

	// Symlink config file must be rejected.
	symCfg := filepath.Join(dir, "sym.json")
	require.NoError(t, os.Symlink(cfgFile, symCfg))
	_, err = parseServeConfig([]string{"--config", symCfg}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected symlink config file to be rejected")

	// Wildcard and public mTLS listen addresses are allowed; malformed/hostname binds are rejected.
	for _, okListen := range []string{"0.0.0.0:9223", "[::]:9223", ":9223", "198.51.100.10:9223"} {
		parsedOK, parseErr := parseServeConfig([]string{"--config", cfgFile, "--listen", okListen}, func(string) string { return "" }, &errBuf)
		require.NoErrorf(t, parseErr, "expected listen=%q to be allowed", okListen)
		assert.Equal(t, okListen, parsedOK.ListenAddr)
	}
	_, err = parseServeConfig([]string{"--config", cfgFile, "--listen", "example.com:9223"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected hostname listen address to be rejected")

	// Non-loopback gRPC address must STILL be rejected.
	_, err = parseServeConfig([]string{"--config", cfgFile, "--xray-grpc-addr", "10.250.0.5:10085"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected non-loopback xray_grpc_addr to be rejected")
	_, err = parseServeConfig([]string{"--config", cfgFile, "--xray-grpc-addr", "0.0.0.0:10085"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected wildcard xray_grpc_addr to be rejected")

	// Default keep_core_on_exit must be false; JSON/env/CLI override cleanly.
	assert.False(t, cfg.KeepCoreOnExit, "expected KeepCoreOnExit default false")

	customDataCfgFile := filepath.Join(dir, "agent-datadir.json")
	customDataCfgJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"role": "node",
		"data_dir": "` + filepath.Join(dir, "custom-data") + `",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"keep_core_on_exit": true
	}`
	require.NoError(t, os.WriteFile(customDataCfgFile, []byte(customDataCfgJSON), 0o600))

	parsedStateOnly, err := parseServeConfig([]string{
		"--listen", "127.0.0.1:9223",
		"--ca-cert", "/tmp/ca.crt",
		"--cert", "/tmp/node.crt",
		"--key", "/tmp/node.key",
		"--state-path", filepath.Join(dir, "state-only", "state.json"),
	}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "state-only"), parsedStateOnly.DataDir)
	assert.Equal(t, filepath.Join(dir, "state-only", "runtime"), parsedStateOnly.RuntimeDir)
	assert.Equal(t, filepath.Join(dir, "state-only", "logs"), parsedStateOnly.LogsDir)

	parsedKeep, err := parseServeConfig([]string{"--config", customDataCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.True(t, parsedKeep.KeepCoreOnExit)
	assert.Equal(t, filepath.Join(dir, "custom-data", "state.json"), parsedKeep.StatePath)
	assert.Equal(t, filepath.Join(dir, "custom-data", "runtime"), parsedKeep.RuntimeDir)
	assert.Equal(t, filepath.Join(dir, "custom-data", "logs"), parsedKeep.LogsDir)
	assert.Equal(t, filepath.Join(dir, "custom-data", "runtime", "xray", "config.json"), parsedKeep.XrayConfigPath)
	assert.Equal(t, filepath.Join(dir, "custom-data", "runtime", "singbox", "config.json"), parsedKeep.SingboxConfigPath)
	assert.Equal(t, filepath.Join(dir, "custom-data", "runtime", "haproxy", "haproxy.cfg"), parsedKeep.HAProxyConfigPath)

	parsedEnvFalse, err := parseServeConfig([]string{"--config", customDataCfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_KEEP_CORE_ON_EXIT" {
			return "false"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.False(t, parsedEnvFalse.KeepCoreOnExit, "env false should override JSON true")

	parsedFlagTrue, err := parseServeConfig([]string{"--config", cfgFile, "--keep-core-on-exit"}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.True(t, parsedFlagTrue.KeepCoreOnExit, "--keep-core-on-exit flag should enable option")

	_, err = parseServeConfig([]string{"--config", cfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_KEEP_CORE_ON_EXIT" {
			return "not-a-bool"
		}
		return ""
	}, &errBuf)
	require.Error(t, err, "expected invalid WAYGATE_AGENT_KEEP_CORE_ON_EXIT to fail")

	// Default role when omitted is "node"; explicit "node" passes; invalid role fails closed.
	noRoleCfgFile := filepath.Join(dir, "agent-norole.json")
	noRoleJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/tmp/xray.json"
	}`
	require.NoError(t, os.WriteFile(noRoleCfgFile, []byte(noRoleJSON), 0o600))
	parsedNoRole, err := parseServeConfig([]string{"--config", noRoleCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "node", parsedNoRole.Role)

	parsedNodeRole, err := parseServeConfig([]string{"--config", noRoleCfgFile, "--role", "node"}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "node", parsedNodeRole.Role)

	for _, badRole := range []string{"exit", "relay", "bogus"} {
		_, err = parseServeConfig([]string{"--config", noRoleCfgFile, "--role", badRole}, func(string) string { return "" }, &errBuf)
		require.Error(t, err, "expected role %q to be rejected", badRole)
	}

	// Default core_type is "xray" when only xray_config_path is explicitly provided;
	// haproxy fields respect JSON < env < CLI precedence and reject invalid core_type.
	assert.Equal(t, "xray", parsedNoRole.CoreType)
	assert.Equal(t, "haproxy", parsedNoRole.HAProxyBin)
	assert.Equal(t, "/var/lib/waygate-agent/runtime/haproxy/haproxy.cfg", parsedNoRole.HAProxyConfigPath)

	hpCfgFile := filepath.Join(dir, "agent-haproxy.json")
	hpCfgJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"core_type": "haproxy",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"haproxy_bin": "/usr/sbin/haproxy",
		"haproxy_config_path": "/var/lib/waygate-agent/runtime/haproxy/haproxy.cfg"
	}`
	require.NoError(t, os.WriteFile(hpCfgFile, []byte(hpCfgJSON), 0o600))

	hpEnv := map[string]string{
		"WAYGATE_AGENT_HAPROXY_BIN":         "/usr/local/sbin/haproxy-env",
		"WAYGATE_AGENT_HAPROXY_CONFIG_PATH": "/tmp/haproxy-env.cfg",
	}
	parsedHP, err := parseServeConfig(
		[]string{"--config", hpCfgFile},
		func(k string) string { return hpEnv[k] },
		&errBuf,
	)
	require.NoError(t, err)
	assert.Equal(t, "haproxy", parsedHP.CoreType)
	assert.Equal(t, "/usr/local/sbin/haproxy-env", parsedHP.HAProxyBin)
	assert.Equal(t, "/tmp/haproxy-env.cfg", parsedHP.HAProxyConfigPath)

	_, err = parseServeConfig([]string{"--config", hpCfgFile, "--core-type", "nginx"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected invalid core_type to fail closed")

	_, err = parseServeConfig([]string{"--config", hpCfgFile, "--haproxy-config-path", " "}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected empty haproxy_config_path to fail closed")
}

func TestRunServeMTLSAndGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	ca, err := pki.InitCA()
	require.NoError(t, err)
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
	)
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	nodeCertPath := filepath.Join(pkiDir, "agent.crt")
	nodeKeyPath := filepath.Join(pkiDir, "agent.key")
	require.NoError(t, pki.SaveCA(caCertPath, caKeyPath, ca))
	require.NoError(t, pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert))

	// Allocate an ephemeral loopback port for end-to-end serve verification.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	_ = ln.Close()

	cfgFile := filepath.Join(dir, "serve.json")
	cfgPayload, err := json.Marshal(AgentConfig{
		ListenAddr:      listenAddr,
		Role:            "node",
		CACertPath:      caCertPath,
		ServerCertPath:  nodeCertPath,
		ServerKeyPath:   nodeKeyPath,
		AllowedClientCN: pki.DefaultClientCN,
		DataDir:         filepath.Join(dir, "data"),
		XrayConfigPath:  filepath.Join(dir, "xray", "config.json"),
		XrayBin:         "true",
		XrayGRPCAddr:    "127.0.0.1:10085",
		ProcRoot:        "/proc",
		DiskPath:        "/",
		ProbeDefaultURL: "https://example.com/ip",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgFile, cfgPayload, 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, []string{"--config", cfgFile}, func(string) string { return "" }, &errBuf)
	}()

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// Poll briefly until listener starts accepting mTLS requests.
	var health *proto.HealthResponse
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h, herr := client.Health(ctx)
		if herr == nil {
			health = h
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.NotNil(t, health, "failed to reach waygate-agent serve over mTLS (stderr=%s)", errBuf.String())
	assert.Equal(t, "node", health.Role)
	require.NotNil(t, health.CertExpiryDays)
	assert.Positive(t, *health.CertExpiryDays)

	cancel()
	require.NoError(t, <-done, "runServe graceful shutdown returned error")
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunServeSIGHUPHotReloadAndTransitProbeWiring(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	ca, err := pki.InitCA(pki.WithValidity(365 * 24 * time.Hour))
	require.NoError(t, err)
	nodeCert1, err := pki.IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		pki.WithValidity(30*24*time.Hour),
	)
	require.NoError(t, err)
	nodeCert2, err := pki.IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
		pki.WithValidity(180*24*time.Hour),
	)
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	nodeCertPath := filepath.Join(pkiDir, "agent.crt")
	nodeKeyPath := filepath.Join(pkiDir, "agent.key")
	require.NoError(t, pki.SaveCA(caCertPath, caKeyPath, ca))
	require.NoError(t, pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert1))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	_ = ln.Close()

	cfgFile := filepath.Join(dir, "serve.json")
	cfgPayload, err := json.Marshal(AgentConfig{
		ListenAddr:      listenAddr,
		Role:            "node",
		CACertPath:      caCertPath,
		ServerCertPath:  nodeCertPath,
		ServerKeyPath:   nodeKeyPath,
		AllowedClientCN: pki.DefaultClientCN,
		DataDir:         filepath.Join(dir, "data"),
		XrayConfigPath:  filepath.Join(dir, "xray", "config.json"),
		XrayBin:         "true",
		XrayGRPCAddr:    "127.0.0.1:10085",
		ProcRoot:        "/proc",
		DiskPath:        "/",
		ProbeDefaultURL: "https://example.com/ip",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgFile, cfgPayload, 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var errBuf syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, []string{"--config", cfgFile}, func(string) string { return "" }, &errBuf)
	}()

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// Wait until listener accepts mTLS requests.
	var health *proto.HealthResponse
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h, herr := client.Health(ctx)
		if herr == nil {
			health = h
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.NotNil(t, health, "failed to reach agent over mTLS (stderr=%s)", errBuf.String())
	require.NotNil(t, health.CertExpiryDays)
	assert.GreaterOrEqual(t, *health.CertExpiryDays, 29.0)
	assert.LessOrEqual(t, *health.CertExpiryDays, 30.5)

	peerSerial := func() string {
		t.Helper()
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", listenAddr, cliTLS.Clone())
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		cs := conn.ConnectionState()
		require.NotEmpty(t, cs.PeerCertificates, "missing peer certificate")
		return cs.PeerCertificates[0].SerialNumber.Text(16)
	}
	require.Equal(t, nodeCert1.Cert.SerialNumber.Text(16), peerSerial())

	// Verify /agent/v1/probe/transit is wired and rejects loopback SSRF targets with 400.
	_, err = client.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "127.0.0.1",
		Port:     443,
		SNI:      "transit.example.com",
	})
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)

	// Verify dialer SSRF / forbidden keys return HTTP 400 over mTLS.
	_, err = client.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:           "198.51.100.20",
		Port:               443,
		SNI:                "transit.example.com",
		DialerOutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"127.0.0.1","port":1080}]}}`),
	})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "invalid_request", apiErr.Code)

	// Verify both dialer_outbound_json and dialer_chain_json set returns HTTP 400 over mTLS.
	rawMTLSClient := &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: cliTLS.Clone()},
	}
	defer rawMTLSClient.CloseIdleConnections()
	bothReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"https://"+listenAddr+proto.PathProbeTransit,
		strings.NewReader(`{"target_ip":"198.51.100.20","port":443,"sni":"transit.example.com","dialer_outbound_json":{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}},"dialer_chain_json":[{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.11","port":1080}]}}]}`),
	)
	require.NoError(t, err)
	bothReq.Header.Set("Content-Type", "application/json")
	bothResp, err := rawMTLSClient.Do(bothReq)
	require.NoError(t, err)
	_ = bothResp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, bothResp.StatusCode)

	// Verify valid dialer_outbound_json exercises the wired ExecProbeLauncher (cfg.XrayBin="true"
	// exits immediately before SOCKS5 binds, returning HTTP 200 OK=false rather than bypassing to direct dial).
	dialerResp, err := client.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP:           "198.51.100.20",
		Port:               443,
		SNI:                "transit.example.com",
		TimeoutSec:         2,
		DialerOutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.10","port":1080}]}}`),
	})
	require.NoError(t, err)
	assert.False(t, dialerResp.OK)
	assert.Contains(t, dialerResp.Error, "probe proxy failed to become ready")

	// Atomically rotate server certificate on disk and signal SIGHUP -> live hot-reload!
	require.NoError(t, pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert2))
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))

	reloaded := false
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h, herr := client.Health(ctx)
		if herr == nil && h.CertExpiryDays != nil && *h.CertExpiryDays > 170.0 {
			reloaded = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.True(t, reloaded, "SIGHUP did not reload server certificate (stderr=%s)", errBuf.String())
	require.Equal(t, nodeCert2.Cert.SerialNumber.Text(16), peerSerial())

	// Corrupt certificate on disk and signal SIGHUP -> reload error logged, active cert preserved!
	require.NoError(t, pki.WriteSecretFile(nodeCertPath, []byte("invalid-pem")))
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))

	loggedFailure := false
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(errBuf.String(), "pki reload failed") {
			loggedFailure = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.True(t, loggedFailure, "expected sanitized reload failure log in stderr, got %q", errBuf.String())
	require.Equal(t, nodeCert2.Cert.SerialNumber.Text(16), peerSerial(), "active cert lost after failed SIGHUP reload")

	cancel()
	require.NoError(t, <-done, "runServe graceful shutdown returned error")
}

func TestRunServeHAProxyCoreModeOverMTLS(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	ca, err := pki.InitCA()
	require.NoError(t, err)
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"relay-hp-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-hp-1.example.com"},
	)
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	nodeCertPath := filepath.Join(pkiDir, "agent.crt")
	nodeKeyPath := filepath.Join(pkiDir, "agent.key")
	require.NoError(t, pki.SaveCA(caCertPath, caKeyPath, ca))
	require.NoError(t, pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	_ = ln.Close()

	hpDir := filepath.Join(dir, "haproxy")
	require.NoError(t, os.MkdirAll(hpDir, 0o700))
	require.NoError(t, os.Chmod(hpDir, 0o700))
	hpCfgPath := filepath.Join(hpDir, "haproxy.cfg")
	require.NoError(t, os.WriteFile(hpCfgPath, []byte("frontend sni_443\n  bind 192.0.2.10:443\n"), 0o600))

	fakeHAProxy := filepath.Join(dir, "fake-haproxy.sh")
	require.NoError(t, os.WriteFile(fakeHAProxy, []byte("#!/bin/sh\nif [ \"$1\" = \"-v\" ]; then echo 'HAProxy version 2.8.10 2024/06/14'; exit 0; fi\nexit 0\n"), 0o700))

	cfgFile := filepath.Join(dir, "serve-haproxy.json")
	cfgPayload, err := json.Marshal(AgentConfig{
		ListenAddr:        listenAddr,
		Role:              "node",
		CoreType:          "haproxy",
		DataDir:           filepath.Join(dir, "data"),
		CACertPath:        caCertPath,
		ServerCertPath:    nodeCertPath,
		ServerKeyPath:     nodeKeyPath,
		AllowedClientCN:   pki.DefaultClientCN,
		HAProxyBin:        fakeHAProxy,
		HAProxyConfigPath: hpCfgPath,
		ProcRoot:          "/proc",
		DiskPath:          "/",
		ProbeDefaultURL:   "https://example.com/ip",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgFile, cfgPayload, 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var errBuf syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, []string{"--config", cfgFile}, func(string) string { return "" }, &errBuf)
	}()

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	var health *proto.HealthResponse
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h, herr := client.Health(ctx)
		if herr == nil {
			health = h
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.NotNil(t, health, "failed to reach haproxy agent over mTLS (stderr=%s)", errBuf.String())
	assert.Equal(t, "haproxy", health.CoreType)
	assert.Equal(t, "2.8.10", health.CoreVersion)
	assert.False(t, health.XrayRunning)
	require.NotNil(t, health.Capabilities)
	assert.True(t, health.Capabilities.SupportsL4Passthrough)

	gotCfg, err := client.GetCoreConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, "haproxy", gotCfg.CoreType)
	assert.Equal(t, []string{"sni_443"}, gotCfg.ActiveInbounds)

	valResp, err := client.ValidateCoreConfig(ctx, &proto.ValidateCoreConfigRequest{
		CoreType: "haproxy",
		Config:   "frontend sni_443\n  bind 192.0.2.10:443\n",
	})
	require.NoError(t, err)
	assert.True(t, valResp.Valid)

	_, err = client.RestartXray(ctx)
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "core_type_mismatch", apiErr.Code)

	cancel()
	require.NoError(t, <-done)
}

func TestParseServeConfigAgentFirstNoneAndStatePath(t *testing.T) {
	dir := t.TempDir()
	var errBuf bytes.Buffer

	// Clean agent-first config (no core_type, no xray_config_path) defaults to "none" and default state_path.
	cleanCfgFile := filepath.Join(dir, "agent-first.json")
	cleanJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key"
	}`
	require.NoError(t, os.WriteFile(cleanCfgFile, []byte(cleanJSON), 0o600))

	cfg, err := parseServeConfig([]string{"--config", cleanCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "none", cfg.CoreType)
	assert.Equal(t, "/var/lib/waygate-agent/state.json", cfg.StatePath)

	// state_path respects JSON < env < CLI precedence.
	withStateFile := filepath.Join(dir, "agent-state.json")
	withStateJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"core_type": "none",
		"state_path": "/var/lib/waygate-agent/from-json.json",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/etc/xray/config.json"
	}`
	require.NoError(t, os.WriteFile(withStateFile, []byte(withStateJSON), 0o600))

	parsedJSON, err := parseServeConfig([]string{"--config", withStateFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "none", parsedJSON.CoreType)
	assert.Equal(t, "/var/lib/waygate-agent/from-json.json", parsedJSON.StatePath)

	parsedEnv, err := parseServeConfig([]string{"--config", withStateFile}, func(k string) string {
		if k == "WAYGATE_AGENT_STATE_PATH" {
			return "/var/lib/waygate-agent/from-env.json"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "/var/lib/waygate-agent/from-env.json", parsedEnv.StatePath)

	parsedFlag, err := parseServeConfig(
		[]string{"--config", withStateFile, "--state-path", "/var/lib/waygate-agent/from-cli.json", "--core-type", "none"},
		func(k string) string {
			if k == "WAYGATE_AGENT_STATE_PATH" {
				return "/var/lib/waygate-agent/from-env.json"
			}
			return ""
		},
		&errBuf,
	)
	require.NoError(t, err)
	assert.Equal(t, "none", parsedFlag.CoreType)
	assert.Equal(t, "/var/lib/waygate-agent/from-cli.json", parsedFlag.StatePath)
}

func TestRunServeAgentFirstNoneModeOverMTLS(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	ca, err := pki.InitCA()
	require.NoError(t, err)
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"agent-first-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"agent-first-1.example.com"},
	)
	require.NoError(t, err)
	clientCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	nodeCertPath := filepath.Join(pkiDir, "agent.crt")
	nodeKeyPath := filepath.Join(pkiDir, "agent.key")
	require.NoError(t, pki.SaveCA(caCertPath, caKeyPath, ca))
	require.NoError(t, pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	listenAddr := ln.Addr().String()
	_ = ln.Close()

	// Neither /etc/xray nor /etc/haproxy nor binaries exist under these paths.
	fakeHAProxy := filepath.Join(dir, "fake-haproxy.sh")
	require.NoError(t, os.WriteFile(fakeHAProxy, []byte("#!/bin/sh\nif [ \"$1\" = \"-v\" ]; then echo 'HAProxy version 2.8.12 2025/01/01'; exit 0; fi\nexit 0\n"), 0o700))

	statePath := filepath.Join(dir, "state", "state.json")
	coresDir := filepath.Join(dir, "cores")
	hpCfgPath := filepath.Join(dir, "haproxy", "haproxy.cfg")
	missingXrayBin := filepath.Join(dir, "nonexistent-xray")

	cfgFile := filepath.Join(dir, "serve-none.json")
	cfgPayload, err := json.Marshal(AgentConfig{
		ListenAddr:        listenAddr,
		Role:              "node",
		CoreType:          "none",
		DataDir:           filepath.Join(dir, "data"),
		StatePath:         statePath,
		CoresDir:          coresDir,
		CACertPath:        caCertPath,
		ServerCertPath:    nodeCertPath,
		ServerKeyPath:     nodeKeyPath,
		AllowedClientCN:   pki.DefaultClientCN,
		XrayConfigPath:    filepath.Join(dir, "missing-xray-dir", "config.json"),
		XrayBin:           missingXrayBin,
		XrayGRPCAddr:      "127.0.0.1:10085",
		HAProxyBin:        fakeHAProxy,
		HAProxyConfigPath: hpCfgPath,
		ProcRoot:          "/proc",
		DiskPath:          "/",
		ProbeDefaultURL:   "https://example.com/ip",
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfgFile, cfgPayload, 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var errBuf syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, []string{"--config", cfgFile}, func(string) string { return "" }, &errBuf)
	}()

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	require.NoError(t, err)
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 10*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	var health *proto.HealthResponse
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h, herr := client.Health(ctx)
		if herr == nil {
			health = h
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.NotNil(t, health, "failed to reach agent-first server over mTLS (stderr=%s)", errBuf.String())
	assert.Equal(t, "none", health.CoreType)
	assert.False(t, health.CoreConfigured)
	assert.False(t, health.CoreRunning)
	require.NotNil(t, health.Capabilities)
	assert.False(t, health.Capabilities.SupportsUpstreamProbe)
	assert.True(t, health.Capabilities.SupportsTransitProbe)
	assert.True(t, health.Capabilities.SupportsCoreSwitch)
	assert.True(t, health.Capabilities.SupportsCoreInstall)

	// Install status endpoint is wired and starts idle.
	instStatus, err := client.GetCoreInstallStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, proto.CoreInstallStateIdle, instStatus.State)
	require.Len(t, health.InstalledCores, 3)
	assert.Equal(t, "xray", health.InstalledCores[0].Type)
	assert.False(t, health.InstalledCores[0].Available)
	assert.Equal(t, "haproxy", health.InstalledCores[1].Type)
	assert.True(t, health.InstalledCores[1].Available)
	assert.Equal(t, "2.8.12", health.InstalledCores[1].Version)
	assert.Equal(t, "singbox", health.InstalledCores[2].Type)
	assert.False(t, health.InstalledCores[2].Available)

	// HostInfo works in none mode.
	hostInfo, err := client.GetHostInfo(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, hostInfo.OS)

	// TransitProber is wired in none mode (rejects loopback SSRF with 400 rather than 503).
	_, err = client.ProbeTransit(ctx, proto.ProbeTransitRequest{
		TargetIP: "127.0.0.1",
		Port:     443,
		SNI:      "transit.example.com",
	})
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)

	// Upstream probe returns 503 probe_unavailable because xray binary does not exist.
	_, err = client.ProbeUpstream(ctx, &proto.ProbeUpstreamRequest{
		OutboundJSON: json.RawMessage(`{"protocol":"socks","settings":{"servers":[{"address":"203.0.113.50","port":1080}]}}`),
		TimeoutSec:   2,
	})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.Equal(t, "probe_unavailable", apiErr.Code)

	// Activating missing xray fails closed with 409 core_unavailable.
	_, err = client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: "xray"})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "core_unavailable", apiErr.Code)

	// Activating available haproxy succeeds and persists state.json with 0600 permissions.
	actResp, err := client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: "haproxy"})
	require.NoError(t, err)
	assert.Equal(t, "haproxy", actResp.CoreType)
	assert.Equal(t, "none", actResp.PreviousCoreType)
	assert.True(t, actResp.Active)

	stInfo, err := os.Stat(statePath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), stInfo.Mode().Perm())

	cancel()
	require.NoError(t, <-done)
}

func TestParseServeConfigReverseMode(t *testing.T) {
	dir := t.TempDir()
	var errBuf bytes.Buffer

	revCfgFile := filepath.Join(dir, "agent-reverse.json")
	revJSON := `{
		"mode": "reverse",
		"control_plane_addr": "tls://tunnel.example.com:9443",
		"tunnel_keepalive_sec": 25,
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key"
	}`
	require.NoError(t, os.WriteFile(revCfgFile, []byte(revJSON), 0o600))

	cfg, err := parseServeConfig([]string{"--config", revCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "reverse", cfg.Mode)
	assert.Equal(t, "tls://tunnel.example.com:9443", cfg.ControlPlaneAddr)
	assert.Equal(t, 25, cfg.TunnelKeepaliveSec)

	// Env overrides JSON; CLI flag overrides env.
	envCfg, err := parseServeConfig(
		[]string{"--config", revCfgFile, "--control-plane", "wss://cli.example.com/agent/tunnel"},
		func(k string) string {
			switch k {
			case "WAYGATE_AGENT_CONTROL_PLANE_ADDR":
				return "wss://env.example.com/agent/tunnel"
			case "WAYGATE_AGENT_MODE":
				return "reverse"
			default:
				return ""
			}
		},
		&errBuf,
	)
	require.NoError(t, err)
	assert.Equal(t, "wss://cli.example.com/agent/tunnel", envCfg.ControlPlaneAddr)

	// Reverse mode without control_plane_addr fails closed.
	missingCP := filepath.Join(dir, "missing-cp.json")
	require.NoError(t, os.WriteFile(missingCP, []byte(`{
		"mode": "reverse",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key"
	}`), 0o600))
	_, err = parseServeConfig([]string{"--config", missingCP}, func(string) string { return "" }, &errBuf)
	require.Error(t, err)

	// Invalid mode fails closed.
	_, err = parseServeConfig([]string{"--config", revCfgFile, "--mode", "bogus"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err)

	// Invalid control_plane_addr fails closed.
	_, err = parseServeConfig([]string{"--config", revCfgFile, "--control-plane", "http://bad.example.com:9443"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err)
}

func TestRunJoinAndReverseServeEndToEnd(t *testing.T) {
	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)

	reg := tunnel.NewRegistry(nil, nil)
	const (
		oneTimeToken = "test-join-token-196-secret"
		testNodeID   = int64(7)
		testAgentID  = "agent-cli-join-1"
	)
	var used bool
	enrollHandler := func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
		if req.Token != oneTimeToken || used {
			return nil, http.StatusUnauthorized, "invalid_token", os.ErrPermission
		}
		used = true
		nodeCertPEM, _, signErr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), testAgentID)
		if signErr != nil {
			return nil, http.StatusBadRequest, "invalid_csr", signErr
		}
		return &tunnel.EnrollResponse{
			NodeID:      testNodeID,
			NodeName:    req.NodeName,
			AgentID:     testAgentID,
			CACertPEM:   string(ca.CertPEM),
			NodeCertPEM: string(nodeCertPEM),
		}, http.StatusOK, "", nil
	}

	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		Registry:      reg,
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		ResolveNode: func(_ context.Context, identity string) (int64, error) {
			if identity == testAgentID {
				return testNodeID, nil
			}
			return 0, os.ErrNotExist
		},
		EnrollHandler: enrollHandler,
	})
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvErrCh := make(chan error, 1)
	go func() { srvErrCh <- srv.Serve(srvCtx, ln) }()
	defer func() {
		cancelSrv()
		assert.NoError(t, <-srvErrCh)
	}()

	serverURL := "tls://" + ln.Addr().String()
	dataDir := filepath.Join(dir, "joined-agent")

	// Wrong CA fingerprint must fail closed before writing files.
	var outBuf, errBuf syncBuffer
	err = runJoin(context.Background(), []string{
		"--server", serverURL,
		"--token", oneTimeToken,
		"--ca-sha256", strings.Repeat("0", 64),
		"--name", "edge-cli-01",
		"--data-dir", dataDir,
	}, func(string) string { return "" }, &outBuf, &errBuf)
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(dataDir, "agent.json"))
	require.Error(t, statErr)

	// Valid join via WAYGATE_JOIN_TOKEN env creates 0700 dirs and 0600 key/cert/config files.
	err = runJoin(context.Background(), []string{
		"--server", serverURL,
		"--ca-sha256", caFP,
		"--name", "edge-cli-01",
		"--data-dir", dataDir,
	}, func(k string) string {
		if k == "WAYGATE_JOIN_TOKEN" {
			return oneTimeToken
		}
		return ""
	}, &outBuf, &errBuf)
	require.NoError(t, err)
	assert.Contains(t, outBuf.String(), testAgentID)

	for _, rel := range []string{"agent.json", filepath.Join("pki", "ca.crt"), filepath.Join("pki", "node.crt"), filepath.Join("pki", "node.key")} {
		fi, fiErr := os.Stat(filepath.Join(dataDir, rel))
		require.NoErrorf(t, fiErr, "missing joined file %s", rel)
		assert.Equalf(t, os.FileMode(0o600), fi.Mode().Perm(), "file %s must be 0600", rel)
	}

	// Start waygate-agent serve with the generated reverse config and verify Health RPC over yamux.
	serveCtx, cancelServe := context.WithCancel(context.Background())
	defer cancelServe()
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- runServe(serveCtx, []string{"--config", filepath.Join(dataDir, "agent.json")}, func(string) string { return "" }, &errBuf)
	}()

	require.Eventually(t, func() bool {
		info, ok := reg.GetSessionInfo(testNodeID)
		return ok && info.Connected
	}, 5*time.Second, 25*time.Millisecond, "reverse agent failed to connect (stderr=%s)", errBuf.String())

	agentClient, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, testNodeID)
	}, 3*time.Second)
	require.NoError(t, err)
	defer agentClient.CloseIdleConnections()

	health, err := agentClient.Health(serveCtx)
	require.NoError(t, err)
	assert.Equal(t, "node", health.Role)
	assert.Equal(t, "none", health.CoreType)
	require.NotNil(t, health.CertExpiryDays)
	assert.Positive(t, *health.CertExpiryDays)

	cancelServe()
	require.NoError(t, <-serveDone)
}

func TestJoinServeFlagAndReverseSIGHUPHotReload(t *testing.T) {
	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)

	const (
		testNodeID  = int64(88)
		testAgentID = "agent-sighup-test"
		token       = "wgj_sighup_join_token"
	)

	var connectCount atomic.Int32
	reg := tunnel.NewRegistry(nil, func(_ int64, connected bool, _ tunnel.SessionInfo) {
		if connected {
			connectCount.Add(1)
		}
	})
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		Registry:      reg,
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		ResolveNode: func(_ context.Context, identity string) (int64, error) {
			if identity == testAgentID {
				return testNodeID, nil
			}
			return 0, os.ErrNotExist
		},
		EnrollHandler: func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != token {
				return nil, http.StatusUnauthorized, "invalid_token", os.ErrPermission
			}
			certPEM, _, serr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), testAgentID, pki.WithValidity(30*24*time.Hour))
			if serr != nil {
				return nil, http.StatusBadRequest, "invalid_csr", serr
			}
			return &tunnel.EnrollResponse{
				NodeID:      testNodeID,
				NodeName:    "edge-sighup",
				AgentID:     testAgentID,
				CACertPEM:   string(ca.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvErrCh := make(chan error, 1)
	go func() { srvErrCh <- srv.Serve(srvCtx, ln) }()
	defer func() {
		cancelSrv()
		assert.NoError(t, <-srvErrCh)
	}()

	dataDir := filepath.Join(dir, "agent-join-serve")
	var outBuf, errBuf syncBuffer
	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- runJoin(runCtx, []string{
			"--server", "tls://" + ln.Addr().String(),
			"--token", token,
			"--ca-sha256", caFP,
			"--name", "edge-sighup",
			"--data-dir", dataDir,
			"--serve",
		}, func(string) string { return "" }, &outBuf, &errBuf)
	}()
	defer func() {
		cancelRun()
		assert.NoError(t, <-runDone)
	}()

	require.Eventually(t, func() bool {
		info, ok := reg.GetSessionInfo(testNodeID)
		return ok && info.Connected
	}, 5*time.Second, 25*time.Millisecond, "join --serve failed to connect (stderr=%s)", errBuf.String())

	agentClient, err := proto.NewTunnelAgentClient(func(ctx context.Context, _, _ string) (net.Conn, error) {
		return reg.DialContext(ctx, testNodeID)
	}, 3*time.Second)
	require.NoError(t, err)
	defer agentClient.CloseIdleConnections()

	h1, err := agentClient.Health(runCtx)
	require.NoError(t, err)
	require.NotNil(t, h1.CertExpiryDays)
	assert.Less(t, *h1.CertExpiryDays, 40.0)

	// Rotate node.crt / node.key to a 365-day cert and send SIGHUP -> tunnel recycles immediately.
	rotatedCK, err := pki.IssueNodeClientCert(ca, testAgentID, pki.WithValidity(365*24*time.Hour))
	require.NoError(t, err)
	certPath := filepath.Join(dataDir, "pki", "node.crt")
	keyPath := filepath.Join(dataDir, "pki", "node.key")
	require.NoError(t, pki.SaveCertKey(certPath, keyPath, rotatedCK))

	beforeCount := connectCount.Load()
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))
	require.Eventually(t, func() bool {
		return connectCount.Load() > beforeCount
	}, 5*time.Second, 25*time.Millisecond, "expected SIGHUP to recycle reverse tunnel (stderr=%s)", errBuf.String())

	agentClient.CloseIdleConnections()
	require.Eventually(t, func() bool {
		h2, herr := agentClient.Health(runCtx)
		return herr == nil && h2.CertExpiryDays != nil && *h2.CertExpiryDays > 300.0
	}, 5*time.Second, 50*time.Millisecond)

	// Corrupt node.crt and send SIGHUP -> must fail closed and keep existing tunnel serving.
	require.NoError(t, os.WriteFile(certPath, []byte("not-a-valid-pem"), 0o600))
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))
	require.Eventually(t, func() bool {
		return strings.Contains(errBuf.String(), "pki reload failed")
	}, 3*time.Second, 25*time.Millisecond)

	h3, err := agentClient.Health(runCtx)
	require.NoError(t, err)
	assert.NotNil(t, h3.CertExpiryDays)
}

func TestParseJoinFlagsSplitDirsAndTokenFile(t *testing.T) {
	dir := t.TempDir()
	caFP := strings.Repeat("a", 64)
	var errBuf bytes.Buffer
	noEnv := func(string) string { return "" }

	// 1. Default flags match self-contained layout (/etc/waygate-agent + /var/lib/waygate-agent).
	jfDefault, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--ca-sha256", caFP,
	}, func(k string) string {
		if k == "WAYGATE_JOIN_TOKEN" {
			return "wgj_env_token_example"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, defaultJoinConfigDir, jfDefault.configDir)
	assert.Equal(t, defaultJoinDataDir, jfDefault.dataDir)
	assert.Equal(t, "wgj_env_token_example", jfDefault.token)

	// 2. Custom --data-dir alone falls back configDir to dataDir for isolated runs.
	customDataDir := filepath.Join(dir, "isolated")
	jfFallback, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--data-dir", customDataDir,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, customDataDir, jfFallback.configDir)
	assert.Equal(t, customDataDir, jfFallback.dataDir)

	// 3. Explicit default --data-dir preserves /etc/waygate-agent as --config-dir.
	jfExplicitDefaultData, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--data-dir", defaultJoinDataDir,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, defaultJoinConfigDir, jfExplicitDefaultData.configDir)
	assert.Equal(t, defaultJoinDataDir, jfExplicitDefaultData.dataDir)

	// 4. Explicit --config-dir + --data-dir keeps directories split.
	customCfgDir := filepath.Join(dir, "etc-agent")
	jfSplit, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--config-dir", customCfgDir,
		"--data-dir", customDataDir,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, customCfgDir, jfSplit.configDir)
	assert.Equal(t, customDataDir, jfSplit.dataDir)

	// 5. Explicit --config-out with custom --data-dir keeps default --config-dir.
	customCfgOut := filepath.Join(dir, "out", "agent.json")
	jfCfgOut, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--data-dir", customDataDir,
		"--config-out", customCfgOut,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, defaultJoinConfigDir, jfCfgOut.configDir)
	assert.Equal(t, customCfgOut, jfCfgOut.configOut)

	// 6. --token-file reads token cleanly (stripping surrounding whitespace/newline),
	// permits 0400/0600 (incl. systemd LoadCredential), and refuses loose perms/symlinks/conflicts.
	tokenFile := filepath.Join(dir, "join.token")
	require.NoError(t, os.WriteFile(tokenFile, []byte("  wgj_from_token_file  \n"), 0o600))
	jfTokenFile, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token-file", tokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "wgj_from_token_file", jfTokenFile.token)

	// 0400 read-only token file (e.g. systemd LoadCredential) is allowed.
	roTokenFile := filepath.Join(dir, "ro.token")
	require.NoError(t, os.WriteFile(roTokenFile, []byte("wgj_ro_token\n"), 0o400))
	t.Cleanup(func() { _ = os.Chmod(roTokenFile, 0o600) })
	jfROTokenFile, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token-file", roTokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "wgj_ro_token", jfROTokenFile.token)

	// Group/world-readable --token-file (0640, 0644) fails closed with ErrInsecurePermissions.
	for _, perm := range []os.FileMode{0o640, 0o644} {
		looseTokenFile := filepath.Join(dir, "loose.token")
		require.NoError(t, os.WriteFile(looseTokenFile, []byte("wgj_loose_token\n"), 0o600))
		require.NoError(t, os.Chmod(looseTokenFile, perm))
		_, err = parseJoinFlags([]string{
			"--server", "tls://tunnel.example.com:9443",
			"--token-file", looseTokenFile,
			"--ca-sha256", caFP,
		}, noEnv, &errBuf)
		require.ErrorIs(t, err, agent.ErrInsecurePermissions)
	}

	// Relative --data-dir / --config-dir / --config-out are normalized to absolute paths.
	jfRel, err := parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--data-dir", filepath.Join(".", "rel-agent-data"),
	}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.True(t, filepath.IsAbs(jfRel.dataDir), "relative --data-dir must resolve to absolute path")
	assert.Equal(t, jfRel.dataDir, jfRel.configDir)

	// Symlink --token-file fails closed.
	symTokenFile := filepath.Join(dir, "sym.token")
	require.NoError(t, os.Symlink(tokenFile, symTokenFile))
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token-file", symTokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.Error(t, err)

	// Both --token and --token-file fails closed.
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--token-file", tokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.Error(t, err)

	// Empty and multi-line --token-file fail closed.
	emptyTokenFile := filepath.Join(dir, "empty.token")
	require.NoError(t, os.WriteFile(emptyTokenFile, []byte("  \n"), 0o600))
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token-file", emptyTokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.Error(t, err)

	multiLineTokenFile := filepath.Join(dir, "multi.token")
	require.NoError(t, os.WriteFile(multiLineTokenFile, []byte("wgj_line1\nwgj_line2\n"), 0o600))
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token-file", multiLineTokenFile,
		"--ca-sha256", caFP,
	}, noEnv, &errBuf)
	require.Error(t, err)

	// Empty --config-dir or --data-dir fails closed.
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--config-dir", "   ",
	}, noEnv, &errBuf)
	require.Error(t, err)
	_, err = parseJoinFlags([]string{
		"--server", "tls://tunnel.example.com:9443",
		"--token", "wgj_cli_token",
		"--ca-sha256", caFP,
		"--data-dir", "",
	}, noEnv, &errBuf)
	require.Error(t, err)
}

func TestRunJoinSplitConfigAndDataDirsAndNextSteps(t *testing.T) {
	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)

	const (
		token1 = "wgj_split_layout_token_1"
		token2 = "wgj_split_layout_token_2"
	)
	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		Registry:      reg,
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		ResolveNode: func(context.Context, string) (int64, error) {
			return 0, os.ErrNotExist
		},
		EnrollHandler: func(_ context.Context, req tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			if req.Token != token1 && req.Token != token2 {
				return nil, http.StatusUnauthorized, "invalid_token", os.ErrPermission
			}
			certPEM, _, serr := pki.SignNodeClientCSR(ca, []byte(req.CSRPEM), "agent-split-1")
			if serr != nil {
				return nil, http.StatusBadRequest, "invalid_csr", serr
			}
			return &tunnel.EnrollResponse{
				NodeID:      42,
				NodeName:    req.NodeName,
				AgentID:     "agent-split-1",
				CACertPEM:   string(ca.CertPEM),
				NodeCertPEM: string(certPEM),
			}, http.StatusCreated, "", nil
		},
	})
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvErrCh := make(chan error, 1)
	go func() { srvErrCh <- srv.Serve(srvCtx, ln) }()
	defer func() {
		cancelSrv()
		assert.NoError(t, <-srvErrCh)
	}()

	// Pre-create configDir and dataDir strictly as 0700.
	configDir := filepath.Join(dir, "etc-waygate-agent")
	dataDir := filepath.Join(dir, "var-lib-waygate-agent")
	require.NoError(t, os.MkdirAll(configDir, 0o700))
	require.NoError(t, os.Chmod(configDir, 0o700))
	require.NoError(t, os.MkdirAll(dataDir, 0o700))
	require.NoError(t, os.Chmod(dataDir, 0o700))

	tokenFile := filepath.Join(dir, "join-token.txt")
	require.NoError(t, os.WriteFile(tokenFile, []byte(token1+"\n"), 0o600))

	var outBuf, errBuf bytes.Buffer
	err = runJoinWithEUID(context.Background(), []string{
		"--server", "tls://" + ln.Addr().String(),
		"--token-file", tokenFile,
		"--ca-sha256", caFP,
		"--name", "edge-split-01",
		"--config-dir", configDir,
		"--data-dir", dataDir,
	}, func(string) string { return "" }, func() int { return 1000 }, &outBuf, &errBuf)
	require.NoError(t, err)

	// Non-root join prints next steps without root ownership warning.
	assert.Contains(t, outBuf.String(), "enrolled node \"edge-split-01\"")
	assert.Contains(t, outBuf.String(), filepath.Join(configDir, "agent.json"))
	assert.Contains(t, outBuf.String(), filepath.Join(configDir, "pki"))
	assert.Contains(t, outBuf.String(), "next steps:")
	assert.NotContains(t, outBuf.String(), "chown -R waygate-agent:waygate-agent")

	// Config and PKI live exclusively under configDir (0600); dataDir remains clean of config/PKI.
	cfgPath := filepath.Join(configDir, "agent.json")
	for _, p := range []string{
		cfgPath,
		filepath.Join(configDir, "pki", "ca.crt"),
		filepath.Join(configDir, "pki", "node.crt"),
		filepath.Join(configDir, "pki", "node.key"),
	} {
		fi, statErr := os.Stat(p)
		require.NoErrorf(t, statErr, "missing joined file %s", p)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}
	_, statErr := os.Stat(filepath.Join(dataDir, "agent.json"))
	require.Error(t, statErr, "agent.json must not be written into dataDir when split")

	parsed, err := parseServeConfig([]string{"--config", cfgPath}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.Equal(t, "reverse", parsed.Mode)
	assert.Equal(t, 20, parsed.TunnelKeepaliveSec)
	assert.False(t, parsed.KeepCoreOnExit)
	assert.True(t, parsed.MirrorCacheEnabled)
	assert.Equal(t, int(agent.DefaultMirrorCacheStaleTTL/time.Second), parsed.MirrorCacheStaleTTLSec)
	assert.Equal(t, agent.DefaultMirrorCacheMaxEntries, parsed.MirrorCacheMaxEntries)
	assert.Equal(t, int(agent.DefaultMirrorCacheMaxBytes), parsed.MirrorCacheMaxBytes)
	assert.Equal(t, dataDir, parsed.DataDir)
	assert.Equal(t, filepath.Join(dataDir, "state.json"), parsed.StatePath)
	assert.Equal(t, filepath.Join(dataDir, "cores"), parsed.CoresDir)
	assert.Equal(t, filepath.Join(dataDir, "runtime"), parsed.RuntimeDir)
	assert.Equal(t, filepath.Join(dataDir, "logs"), parsed.LogsDir)
	assert.Equal(t, filepath.Join(dataDir, "runtime", "xray", "config.json"), parsed.XrayConfigPath)
	assert.Equal(t, filepath.Join(dataDir, "runtime", "xray", "last-good.json"), parsed.XrayLastGoodPath)
	assert.Equal(t, filepath.Join(dataDir, "runtime", "singbox", "config.json"), parsed.SingboxConfigPath)
	assert.Equal(t, filepath.Join(dataDir, "runtime", "singbox", "last-good.json"), parsed.SingboxLastGoodPath)
	assert.Equal(t, filepath.Join(dataDir, "runtime", "haproxy", "haproxy.cfg"), parsed.HAProxyConfigPath)
	assert.Equal(t, filepath.Join(configDir, "pki", "ca.crt"), parsed.CACertPath)
	assert.Equal(t, filepath.Join(configDir, "pki", "node.crt"), parsed.ServerCertPath)
	assert.Equal(t, filepath.Join(configDir, "pki", "node.key"), parsed.ServerKeyPath)

	// Root join prints chown warning.
	configDir2 := filepath.Join(dir, "etc-waygate-agent-2")
	var rootOut bytes.Buffer
	err = runJoinWithEUID(context.Background(), []string{
		"--server", "tls://" + ln.Addr().String(),
		"--token", token2,
		"--ca-sha256", caFP,
		"--name", "edge-split-02",
		"--config-dir", configDir2,
		"--data-dir", dataDir,
	}, func(string) string { return "" }, func() int { return 0 }, &rootOut, &errBuf)
	require.NoError(t, err)
	assert.Contains(t, rootOut.String(), "warning: join ran as root")
	assert.Contains(t, rootOut.String(), "chown -R waygate-agent:waygate-agent "+configDir2)

	_, err = parseServeConfig([]string{"--config", filepath.Join(configDir2, "agent.json")}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)

	// Verify writeJoinNextSteps for default systemd path (root vs non-root) and custom --config-out.
	var defRoot, defUser, customOut bytes.Buffer
	writeJoinNextSteps(&defRoot, filepath.Join(defaultJoinConfigDir, "agent.json"), defaultJoinConfigDir, 0)
	assert.Contains(t, defRoot.String(), "chown -R waygate-agent:waygate-agent "+defaultJoinConfigDir)
	assert.Contains(t, defRoot.String(), "systemctl enable --now waygate-agent")
	assert.NotContains(t, defRoot.String(), "sudo systemctl")

	writeJoinNextSteps(&defUser, filepath.Join(defaultJoinConfigDir, "agent.json"), defaultJoinConfigDir, 1000)
	assert.NotContains(t, defUser.String(), "chown")
	assert.Contains(t, defUser.String(), "sudo systemctl enable --now waygate-agent")

	writeJoinNextSteps(&customOut, "/tmp/other/agent.json", "/tmp/cfg", 0)
	assert.Contains(t, customOut.String(), "chown -R waygate-agent:waygate-agent /tmp/cfg")
	assert.Contains(t, customOut.String(), "chown waygate-agent:waygate-agent /tmp/other/agent.json")
	assert.Contains(t, customOut.String(), "waygate-agent serve --config /tmp/other/agent.json")
}

func TestServeHelpOmitsYamuxJargon(t *testing.T) {
	var out, errBuf bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &errBuf)
	help := errBuf.String()
	assert.Contains(t, help, "-tunnel-keepalive-sec")
	assert.Contains(t, help, "Reverse-tunnel keepalive interval in seconds (5..120)")
	assert.NotContains(t, strings.ToLower(help), "yamux")
}

func TestParseServeConfigMirrorCacheSettingsAndWiring(t *testing.T) {
	dir := t.TempDir()
	var errBuf bytes.Buffer
	noEnv := func(string) string { return "" }

	// 1. Omitted mirror_cache_* fields use safe defaults (enabled, 24h, 1024 entries, 16 MiB).
	baseCfgFile := filepath.Join(dir, "base.json")
	require.NoError(t, os.WriteFile(baseCfgFile, []byte(`{
		"mode": "reverse",
		"control_plane_addr": "tls://tunnel.example.com:9443",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key"
	}`), 0o600))

	cfgDefault, err := parseServeConfig([]string{"--config", baseCfgFile}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.True(t, cfgDefault.MirrorCacheEnabled)
	assert.Equal(t, 86400, cfgDefault.MirrorCacheStaleTTLSec)
	assert.Equal(t, agent.DefaultMirrorCacheMaxEntries, cfgDefault.MirrorCacheMaxEntries)
	assert.Equal(t, int(agent.DefaultMirrorCacheMaxBytes), cfgDefault.MirrorCacheMaxBytes)

	// 2. Explicit JSON disable overrides default true; env overrides JSON; CLI overrides env.
	disabledCfgFile := filepath.Join(dir, "disabled.json")
	require.NoError(t, os.WriteFile(disabledCfgFile, []byte(`{
		"mode": "reverse",
		"control_plane_addr": "tls://tunnel.example.com:9443",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"mirror_cache_enabled": false,
		"mirror_cache_stale_ttl_sec": 3600,
		"mirror_cache_max_entries": 256,
		"mirror_cache_max_bytes": 4194304
	}`), 0o600))

	cfgDisabled, err := parseServeConfig([]string{"--config", disabledCfgFile}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.False(t, cfgDisabled.MirrorCacheEnabled)
	assert.Equal(t, 3600, cfgDisabled.MirrorCacheStaleTTLSec)
	assert.Equal(t, 256, cfgDisabled.MirrorCacheMaxEntries)
	assert.Equal(t, 4194304, cfgDisabled.MirrorCacheMaxBytes)

	msDisabled := newReverseMirrorServer(cfgDisabled, &tunnelSubProxyBridge{}, nil)
	assert.False(t, msDisabled.CacheStats().Enabled)
	msDisabled.Close(context.Background())

	envMap := map[string]string{
		"WAYGATE_AGENT_MIRROR_CACHE_ENABLED":       "true",
		"WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC": "7200",
		"WAYGATE_AGENT_MIRROR_CACHE_MAX_ENTRIES":   "512",
		"WAYGATE_AGENT_MIRROR_CACHE_MAX_BYTES":     "8388608",
	}
	cfgEnv, err := parseServeConfig([]string{"--config", disabledCfgFile}, func(k string) string { return envMap[k] }, &errBuf)
	require.NoError(t, err)
	assert.True(t, cfgEnv.MirrorCacheEnabled)
	assert.Equal(t, 7200, cfgEnv.MirrorCacheStaleTTLSec)
	assert.Equal(t, 512, cfgEnv.MirrorCacheMaxEntries)
	assert.Equal(t, 8388608, cfgEnv.MirrorCacheMaxBytes)

	msEnabled := newReverseMirrorServer(cfgEnv, &tunnelSubProxyBridge{}, nil)
	st := msEnabled.CacheStats()
	assert.True(t, st.Enabled)
	assert.Equal(t, 512, st.MaxEntries)
	assert.Equal(t, int64(8388608), st.MaxBytes)
	msEnabled.Close(context.Background())

	cfgCLI, err := parseServeConfig([]string{
		"--config", disabledCfgFile,
		"--mirror-cache-enabled=false",
		"--mirror-cache-stale-ttl-sec", "1800",
		"--mirror-cache-max-entries", "128",
		"--mirror-cache-max-bytes", "2097152",
	}, func(k string) string { return envMap[k] }, &errBuf)
	require.NoError(t, err)
	assert.False(t, cfgCLI.MirrorCacheEnabled)
	assert.Equal(t, 1800, cfgCLI.MirrorCacheStaleTTLSec)
	assert.Equal(t, 128, cfgCLI.MirrorCacheMaxEntries)
	assert.Equal(t, 2097152, cfgCLI.MirrorCacheMaxBytes)

	// 3. Invalid env and out-of-range values fail closed.
	invalidEnvs := []map[string]string{
		{"WAYGATE_AGENT_MIRROR_CACHE_ENABLED": "not-bool"},
		{"WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC": "abc"},
		{"WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC": "0"},
		{"WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC": "604801"},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_ENTRIES": "0"},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_ENTRIES": "65537"},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_BYTES": "512"},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_BYTES": "134217729"},
	}
	for _, bad := range invalidEnvs {
		_, err = parseServeConfig([]string{"--config", baseCfgFile}, func(k string) string { return bad[k] }, &errBuf)
		require.Errorf(t, err, "expected invalid mirror cache env %v to fail", bad)
	}

	// Negative limits fail closed even when mirror cache is disabled.
	_, err = parseServeConfig([]string{"--config", disabledCfgFile, "--mirror-cache-max-entries", "-1"}, noEnv, &errBuf)
	require.Error(t, err)

	// Case-insensitive JSON field key matches encoding/json DecodeStrict behavior.
	mixedCaseFile := filepath.Join(dir, "mixed-case.json")
	require.NoError(t, os.WriteFile(mixedCaseFile, []byte(`{
		"mode": "reverse",
		"control_plane_addr": "tls://tunnel.example.com:9443",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"Mirror_Cache_Enabled": false
	}`), 0o600))
	cfgMixedCase, err := parseServeConfig([]string{"--config", mixedCaseFile}, noEnv, &errBuf)
	require.NoError(t, err)
	assert.False(t, cfgMixedCase.MirrorCacheEnabled)

	// Explicit zero TTL in JSON with cache enabled fails closed.
	zeroTTLFile := filepath.Join(dir, "zero-ttl.json")
	require.NoError(t, os.WriteFile(zeroTTLFile, []byte(`{
		"mode": "reverse",
		"control_plane_addr": "tls://tunnel.example.com:9443",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"mirror_cache_enabled": true,
		"mirror_cache_stale_ttl_sec": 0
	}`), 0o600))
	_, err = parseServeConfig([]string{"--config", zeroTTLFile}, noEnv, &errBuf)
	require.Error(t, err)
}

type countingListener struct {
	net.Listener
	count atomic.Int32
}

func (l *countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.count.Add(1)
	}
	return conn, err
}

func TestRunJoinPreflightPreventsEnrollmentOnBadOutputPaths(t *testing.T) {
	dir := t.TempDir()
	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	caFP := pki.CertFingerprintSHA256(ca.Cert)

	reg := tunnel.NewRegistry(nil, nil)
	srv, err := tunnel.NewServer(tunnel.ServerConfig{
		Registry:      reg,
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		ResolveNode: func(context.Context, string) (int64, error) {
			return 0, os.ErrNotExist
		},
		EnrollHandler: func(_ context.Context, _ tunnel.EnrollRequest, _ string) (*tunnel.EnrollResponse, int, string, error) {
			return nil, http.StatusInternalServerError, "unexpected_enroll", os.ErrInvalid
		},
	})
	require.NoError(t, err)

	baseLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ln := &countingListener{Listener: baseLn}
	srvCtx, cancelSrv := context.WithCancel(context.Background())
	srvErrCh := make(chan error, 1)
	go func() { srvErrCh <- srv.Serve(srvCtx, ln) }()
	defer func() {
		cancelSrv()
		assert.NoError(t, <-srvErrCh)
	}()

	serverURL := "tls://" + ln.Addr().String()
	dataDir := filepath.Join(dir, "data")
	noEnv := func(string) string { return "" }
	nonRoot := func() int { return 1000 }

	invokeExpectNoEnroll := func(t *testing.T, args []string) error {
		t.Helper()
		var outBuf, errBuf bytes.Buffer
		before := ln.count.Load()
		err := runJoinWithEUID(context.Background(), args, noEnv, nonRoot, &outBuf, &errBuf)
		assert.Equal(t, before, ln.count.Load(), "enroll server must receive 0 connections")
		return err
	}

	t.Run("unwritable_config_dir", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("permission mode 0500 is bypassed as root")
		}
		cfgDir := filepath.Join(dir, "ro-config-dir")
		require.NoError(t, os.Mkdir(cfgDir, 0o700))
		require.NoError(t, os.Chmod(cfgDir, 0o500))
		t.Cleanup(func() { _ = os.Chmod(cfgDir, 0o700) })

		err := invokeExpectNoEnroll(t, []string{
			"--server", serverURL,
			"--token", "wgj_preflight_ro_dir",
			"--ca-sha256", caFP,
			"--config-dir", cfgDir,
			"--data-dir", dataDir,
		})
		require.ErrorIs(t, err, os.ErrPermission)
		assert.Contains(t, err.Error(), cfgDir)
		assert.Contains(t, err.Error(), "cannot write")
		assert.Contains(t, err.Error(), "0700")
		assert.Contains(t, err.Error(), "waygate-agent")
		assert.NotContains(t, err.Error(), ".waygate-preflight-")
	})

	t.Run("unwritable_config_out_parent", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("permission mode 0500 is bypassed as root")
		}
		cfgDir := filepath.Join(dir, "writable-cfg-dir-for-out")
		require.NoError(t, os.Mkdir(cfgDir, 0o700))
		require.NoError(t, os.Chmod(cfgDir, 0o700))

		roOutParent := filepath.Join(dir, "ro-out-parent")
		require.NoError(t, os.Mkdir(roOutParent, 0o700))
		require.NoError(t, os.Chmod(roOutParent, 0o500))
		t.Cleanup(func() { _ = os.Chmod(roOutParent, 0o700) })

		cfgOut := filepath.Join(roOutParent, "agent.json")
		err := invokeExpectNoEnroll(t, []string{
			"--server", serverURL,
			"--token", "wgj_preflight_ro_out",
			"--ca-sha256", caFP,
			"--config-dir", cfgDir,
			"--config-out", cfgOut,
			"--data-dir", dataDir,
		})
		require.ErrorIs(t, err, os.ErrPermission)
		assert.Contains(t, err.Error(), roOutParent)
		assert.NotContains(t, err.Error(), cfgOut)
		assert.Contains(t, err.Error(), "cannot write")
		assert.Contains(t, err.Error(), "0700")
		assert.Contains(t, err.Error(), "waygate-agent")
		assert.NotContains(t, err.Error(), ".waygate-preflight-")
	})

	t.Run("insecure_mode_0755_config_dir", func(t *testing.T) {
		cfgDir := filepath.Join(dir, "insecure-cfg-dir")
		require.NoError(t, os.Mkdir(cfgDir, 0o700))
		require.NoError(t, os.Chmod(cfgDir, 0o755))

		err := invokeExpectNoEnroll(t, []string{
			"--server", serverURL,
			"--token", "wgj_preflight_0755",
			"--ca-sha256", caFP,
			"--config-dir", cfgDir,
			"--data-dir", dataDir,
		})
		require.ErrorIs(t, err, pki.ErrInsecurePermissions)
		assert.Contains(t, err.Error(), cfgDir)
		assert.Contains(t, err.Error(), "0700")
		assert.Contains(t, err.Error(), "before enroll")
		assert.NotContains(t, agent.SanitizeError(err), "[redacted]")
	})

	t.Run("symlink_config_out", func(t *testing.T) {
		cfgDir := filepath.Join(dir, "sym-out-cfg-dir")
		require.NoError(t, os.Mkdir(cfgDir, 0o700))
		require.NoError(t, os.Chmod(cfgDir, 0o700))

		target := filepath.Join(cfgDir, "target.json")
		require.NoError(t, os.WriteFile(target, []byte("{}"), 0o600))
		cfgOut := filepath.Join(cfgDir, "agent.json")
		require.NoError(t, os.Symlink(target, cfgOut))

		err := invokeExpectNoEnroll(t, []string{
			"--server", serverURL,
			"--token", "wgj_preflight_sym_out",
			"--ca-sha256", caFP,
			"--config-dir", cfgDir,
			"--config-out", cfgOut,
			"--data-dir", dataDir,
		})
		require.ErrorIs(t, err, pki.ErrSymlink)
		assert.Contains(t, err.Error(), cfgOut)
	})

	t.Run("symlink_node_key", func(t *testing.T) {
		cfgDir := filepath.Join(dir, "sym-key-cfg-dir")
		pkiDir := filepath.Join(cfgDir, "pki")
		require.NoError(t, os.MkdirAll(pkiDir, 0o700))
		require.NoError(t, os.Chmod(cfgDir, 0o700))
		require.NoError(t, os.Chmod(pkiDir, 0o700))

		target := filepath.Join(pkiDir, "target.key")
		require.NoError(t, os.WriteFile(target, []byte("dummy"), 0o600))
		nodeKey := filepath.Join(pkiDir, "node.key")
		require.NoError(t, os.Symlink(target, nodeKey))

		err := invokeExpectNoEnroll(t, []string{
			"--server", serverURL,
			"--token", "wgj_preflight_sym_key",
			"--ca-sha256", caFP,
			"--config-dir", cfgDir,
			"--data-dir", dataDir,
		})
		require.ErrorIs(t, err, pki.ErrSymlink)
		assert.Contains(t, err.Error(), nodeKey)
	})

	t.Run("cli_run_stderr_not_truncated", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("permission mode 0500 is bypassed as root")
		}
		unwritableDir := filepath.Join(dir, "long-config-dir", "waygate-agent")
		require.NoError(t, os.MkdirAll(unwritableDir, 0o700))
		require.NoError(t, os.Chmod(filepath.Dir(unwritableDir), 0o700))
		require.NoError(t, os.Chmod(unwritableDir, 0o500))
		t.Cleanup(func() { _ = os.Chmod(unwritableDir, 0o700) })

		var stdout, stderr bytes.Buffer
		before := ln.count.Load()
		exitCode := run([]string{
			"join",
			"--server", serverURL,
			"--token", "wgj_preflight_cli_stderr",
			"--ca-sha256", caFP,
			"--config-dir", unwritableDir,
		}, &stdout, &stderr)
		assert.Equal(t, 1, exitCode)
		assert.Equal(t, before, ln.count.Load(), "enroll server must receive 0 connections")
		errText := stderr.String()
		assert.Contains(t, errText, "cannot write")
		assert.Contains(t, errText, unwritableDir)
		assert.Contains(t, errText, "0700")
		assert.Contains(t, errText, "waygate-agent")
		assert.NotContains(t, errText, ".waygate-preflight-")
		assert.NotContains(t, errText, "[redacted]")
	})

	t.Run("cli_run_insecure_mode_not_redacted", func(t *testing.T) {
		insecureDir := filepath.Join(dir, "insecure-cli-dir")
		require.NoError(t, os.Mkdir(insecureDir, 0o700))
		require.NoError(t, os.Chmod(insecureDir, 0o755))

		var stdout, stderr bytes.Buffer
		before := ln.count.Load()
		exitCode := run([]string{
			"join",
			"--server", serverURL,
			"--token", "wgj_preflight_cli_mode",
			"--ca-sha256", caFP,
			"--config-dir", insecureDir,
		}, &stdout, &stderr)
		assert.Equal(t, 1, exitCode)
		assert.Equal(t, before, ln.count.Load(), "enroll server must receive 0 connections")
		errText := stderr.String()
		assert.Contains(t, errText, "insecure mode")
		assert.Contains(t, errText, insecureDir)
		assert.Contains(t, errText, "0700")
		assert.NotContains(t, errText, "[redacted]")
	})
}
