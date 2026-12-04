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
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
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

	// Default xray_group_readable must be false (strict 0700/0600).
	assert.False(t, cfg.XrayGroupReadable, "expected XrayGroupReadable default false")

	// JSON config enables xray_group_readable; env and CLI flag override cleanly.
	groupCfgFile := filepath.Join(dir, "agent-group.json")
	groupCfgJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"role": "node",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/tmp/xray.json",
		"xray_group_readable": true
	}`
	require.NoError(t, os.WriteFile(groupCfgFile, []byte(groupCfgJSON), 0o600))

	parsedGroup, err := parseServeConfig([]string{"--config", groupCfgFile}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.True(t, parsedGroup.XrayGroupReadable)

	parsedEnvFalse, err := parseServeConfig([]string{"--config", groupCfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_XRAY_GROUP_READABLE" {
			return "false"
		}
		return ""
	}, &errBuf)
	require.NoError(t, err)
	assert.False(t, parsedEnvFalse.XrayGroupReadable, "env false should override JSON true")

	parsedFlagTrue, err := parseServeConfig([]string{"--config", cfgFile, "--xray-group-readable"}, func(string) string { return "" }, &errBuf)
	require.NoError(t, err)
	assert.True(t, parsedFlagTrue.XrayGroupReadable, "--xray-group-readable flag should enable option")

	_, err = parseServeConfig([]string{"--config", cfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_XRAY_GROUP_READABLE" {
			return "not-a-bool"
		}
		return ""
	}, &errBuf)
	require.Error(t, err, "expected invalid WAYGATE_AGENT_XRAY_GROUP_READABLE to fail")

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

	// Default core_type is "xray"; haproxy fields respect JSON < env < CLI precedence and reject invalid core_type.
	assert.Equal(t, "xray", parsedNoRole.CoreType)
	assert.Equal(t, "haproxy", parsedNoRole.HAProxyBin)
	assert.Equal(t, "/etc/haproxy/haproxy.cfg", parsedNoRole.HAProxyConfigPath)
	assert.Equal(t, "haproxy", parsedNoRole.HAProxyServiceName)

	hpCfgFile := filepath.Join(dir, "agent-haproxy.json")
	hpCfgJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"core_type": "haproxy",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"haproxy_bin": "/usr/sbin/haproxy",
		"haproxy_config_path": "/etc/haproxy/haproxy.cfg",
		"haproxy_service_name": "haproxy"
	}`
	require.NoError(t, os.WriteFile(hpCfgFile, []byte(hpCfgJSON), 0o600))

	hpEnv := map[string]string{
		"WAYGATE_AGENT_HAPROXY_BIN":          "/usr/local/sbin/haproxy-env",
		"WAYGATE_AGENT_HAPROXY_CONFIG_PATH":  "/etc/haproxy/env.cfg",
		"WAYGATE_AGENT_HAPROXY_SERVICE_NAME": "haproxy-env",
	}
	parsedHP, err := parseServeConfig(
		[]string{"--config", hpCfgFile, "--haproxy-service-name", "haproxy-cli"},
		func(k string) string { return hpEnv[k] },
		&errBuf,
	)
	require.NoError(t, err)
	assert.Equal(t, "haproxy", parsedHP.CoreType)
	assert.Equal(t, "/usr/local/sbin/haproxy-env", parsedHP.HAProxyBin)
	assert.Equal(t, "/etc/haproxy/env.cfg", parsedHP.HAProxyConfigPath)
	assert.Equal(t, "haproxy-cli", parsedHP.HAProxyServiceName)

	_, err = parseServeConfig([]string{"--config", hpCfgFile, "--core-type", "nginx"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected invalid core_type to fail closed")

	_, err = parseServeConfig([]string{"--config", hpCfgFile, "--haproxy-config-path", " "}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected empty haproxy_config_path to fail closed")

	_, err = parseServeConfig([]string{"--config", hpCfgFile, "--haproxy-service-name", "bad;svc"}, func(string) string { return "" }, &errBuf)
	require.Error(t, err, "expected invalid haproxy_service_name to fail closed")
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
		XrayConfigPath:  filepath.Join(dir, "xray", "config.json"),
		XrayBin:         "true",
		XrayService:     "xray",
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
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 3*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// Poll briefly until listener starts accepting mTLS requests.
	var health *proto.HealthResponse
	deadline := time.Now().Add(3 * time.Second)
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
		XrayConfigPath:  filepath.Join(dir, "xray", "config.json"),
		XrayBin:         "true",
		XrayService:     "xray",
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
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 3*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	// Wait until listener accepts mTLS requests.
	var health *proto.HealthResponse
	deadline := time.Now().Add(3 * time.Second)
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
	require.NoError(t, os.MkdirAll(hpDir, 0o750))
	require.NoError(t, os.Chmod(hpDir, 0o750))
	hpCfgPath := filepath.Join(hpDir, "haproxy.cfg")
	require.NoError(t, os.WriteFile(hpCfgPath, []byte("frontend sni_443\n  bind 192.0.2.10:443\n"), 0o640))

	fakeHAProxy := filepath.Join(dir, "fake-haproxy.sh")
	require.NoError(t, os.WriteFile(fakeHAProxy, []byte("#!/bin/sh\nif [ \"$1\" = \"-v\" ]; then echo 'HAProxy version 2.8.10 2024/06/14'; exit 0; fi\nexit 0\n"), 0o700))

	cfgFile := filepath.Join(dir, "serve-haproxy.json")
	cfgPayload, err := json.Marshal(AgentConfig{
		ListenAddr:         listenAddr,
		Role:               "node",
		CoreType:           "haproxy",
		CACertPath:         caCertPath,
		ServerCertPath:     nodeCertPath,
		ServerKeyPath:      nodeKeyPath,
		AllowedClientCN:    pki.DefaultClientCN,
		HAProxyBin:         fakeHAProxy,
		HAProxyConfigPath:  hpCfgPath,
		HAProxyServiceName: "haproxy",
		ProcRoot:           "/proc",
		DiskPath:           "/",
		ProbeDefaultURL:    "https://example.com/ip",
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
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 3*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	var health *proto.HealthResponse
	deadline := time.Now().Add(3 * time.Second)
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
		ListenAddr:         listenAddr,
		Role:               "node",
		CoreType:           "none",
		StatePath:          statePath,
		CoresDir:           coresDir,
		CACertPath:         caCertPath,
		ServerCertPath:     nodeCertPath,
		ServerKeyPath:      nodeKeyPath,
		AllowedClientCN:    pki.DefaultClientCN,
		XrayConfigPath:     filepath.Join(dir, "missing-xray-dir", "config.json"),
		XrayBin:            missingXrayBin,
		XrayService:        "xray",
		XrayGRPCAddr:       "127.0.0.1:10085",
		HAProxyBin:         fakeHAProxy,
		HAProxyConfigPath:  hpCfgPath,
		HAProxyServiceName: "haproxy",
		ProcRoot:           "/proc",
		DiskPath:           "/",
		ProbeDefaultURL:    "https://example.com/ip",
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
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 3*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	var health *proto.HealthResponse
	deadline := time.Now().Add(3 * time.Second)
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
	require.Len(t, health.InstalledCores, 2)
	assert.Equal(t, "xray", health.InstalledCores[0].Type)
	assert.False(t, health.InstalledCores[0].Available)
	assert.Equal(t, "haproxy", health.InstalledCores[1].Type)
	assert.True(t, health.InstalledCores[1].Available)
	assert.Equal(t, "2.8.12", health.InstalledCores[1].Version)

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
