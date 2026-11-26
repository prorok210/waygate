package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
)

func TestRunVersionAndUsage(t *testing.T) {
	for _, flag := range []string{"version", "--version", "-v"} {
		var out, errBuf bytes.Buffer
		code := run([]string{flag}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("run(%q) code = %d, want 0", flag, code)
		}
		if !strings.Contains(out.String(), "waygate-agent") {
			t.Fatalf("run(%q) stdout = %q", flag, out.String())
		}
	}

	var out, errBuf bytes.Buffer
	if code := run(nil, &out, &errBuf); code != 2 {
		t.Fatalf("empty args code = %d, want 2", code)
	}
	if code := run([]string{"unknown"}, &out, &errBuf); code != 2 {
		t.Fatalf("unknown cmd code = %d, want 2", code)
	}
}

func TestParseServeConfigPrecedenceAndStrictJSON(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "agent.json")
	cfgJSON := `{
		"listen_addr": "10.250.0.2:9223",
		"role": "relay",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/tmp/xray.json"
	}`
	if err := os.WriteFile(cfgFile, []byte(cfgJSON), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	env := map[string]string{
		"WAYGATE_AGENT_CONFIG":      cfgFile,
		"WAYGATE_AGENT_LISTEN_ADDR": "172.28.240.2:9223",
		"WAYGATE_AGENT_ROLE":        "exit",
	}
	getenv := func(k string) string { return env[k] }

	var errBuf bytes.Buffer
	cfg, err := parseServeConfig([]string{"--listen", "127.0.0.1:9223"}, getenv, &errBuf)
	if err != nil {
		t.Fatalf("parseServeConfig: %v", err)
	}
	// CLI flag overrides env; env overrides file; file overrides defaults.
	if cfg.ListenAddr != "127.0.0.1:9223" {
		t.Fatalf("ListenAddr = %q, want 127.0.0.1:9223", cfg.ListenAddr)
	}
	if cfg.Role != "exit" {
		t.Fatalf("Role = %q, want exit", cfg.Role)
	}
	if cfg.CACertPath != "/tmp/ca.crt" || cfg.XrayConfigPath != "/tmp/xray.json" {
		t.Fatalf("unexpected file values: %+v", cfg)
	}

	// Unknown JSON field in config file must fail closed.
	badCfgFile := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badCfgFile, []byte(`{"listen_addr":"127.0.0.1:9223","unknown_field":true}`), 0o600); err != nil {
		t.Fatalf("write bad config: %v", err)
	}
	if _, err := parseServeConfig([]string{"--config", badCfgFile}, func(string) string { return "" }, &errBuf); err == nil {
		t.Fatalf("expected unknown field in JSON config to be rejected")
	}

	// Symlink config file must be rejected.
	symCfg := filepath.Join(dir, "sym.json")
	if err := os.Symlink(cfgFile, symCfg); err != nil {
		t.Fatalf("symlink config: %v", err)
	}
	if _, err := parseServeConfig([]string{"--config", symCfg}, func(string) string { return "" }, &errBuf); err == nil {
		t.Fatalf("expected symlink config file to be rejected")
	}

	// Public listen address must be rejected.
	if _, err := parseServeConfig([]string{"--config", cfgFile, "--listen", "0.0.0.0:9223"}, func(string) string { return "" }, &errBuf); err == nil {
		t.Fatalf("expected wildcard listen address to be rejected")
	}

	// Non-loopback gRPC address must be rejected.
	if _, err := parseServeConfig([]string{"--config", cfgFile, "--xray-grpc-addr", "10.250.0.5:10085"}, func(string) string { return "" }, &errBuf); err == nil {
		t.Fatalf("expected non-loopback xray_grpc_addr to be rejected")
	}

	// Default xray_group_readable must be false (strict 0700/0600).
	if cfg.XrayGroupReadable {
		t.Fatalf("expected XrayGroupReadable default false")
	}

	// JSON config enables xray_group_readable; env and CLI flag override cleanly.
	groupCfgFile := filepath.Join(dir, "agent-group.json")
	groupCfgJSON := `{
		"listen_addr": "127.0.0.1:9223",
		"role": "exit",
		"ca_cert_path": "/tmp/ca.crt",
		"server_cert_path": "/tmp/node.crt",
		"server_key_path": "/tmp/node.key",
		"xray_config_path": "/tmp/xray.json",
		"xray_group_readable": true
	}`
	if err := os.WriteFile(groupCfgFile, []byte(groupCfgJSON), 0o600); err != nil {
		t.Fatalf("write group config: %v", err)
	}
	parsedGroup, err := parseServeConfig([]string{"--config", groupCfgFile}, func(string) string { return "" }, &errBuf)
	if err != nil || !parsedGroup.XrayGroupReadable {
		t.Fatalf("parseServeConfig(xray_group_readable JSON) = (%+v, %v), want true", parsedGroup, err)
	}
	parsedEnvFalse, err := parseServeConfig([]string{"--config", groupCfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_XRAY_GROUP_READABLE" {
			return "false"
		}
		return ""
	}, &errBuf)
	if err != nil || parsedEnvFalse.XrayGroupReadable {
		t.Fatalf("env false should override JSON true, got (%+v, %v)", parsedEnvFalse, err)
	}
	parsedFlagTrue, err := parseServeConfig([]string{"--config", cfgFile, "--xray-group-readable"}, func(string) string { return "" }, &errBuf)
	if err != nil || !parsedFlagTrue.XrayGroupReadable {
		t.Fatalf("--xray-group-readable flag should enable option, got (%+v, %v)", parsedFlagTrue, err)
	}
	if _, err := parseServeConfig([]string{"--config", cfgFile}, func(k string) string {
		if k == "WAYGATE_AGENT_XRAY_GROUP_READABLE" {
			return "not-a-bool"
		}
		return ""
	}, &errBuf); err == nil {
		t.Fatalf("expected invalid WAYGATE_AGENT_XRAY_GROUP_READABLE to fail")
	}
}

func TestRunServeMTLSAndGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	ca, err := pki.InitCA()
	if err != nil {
		t.Fatalf("InitCA: %v", err)
	}
	nodeCert, err := pki.IssueNodeCert(
		ca,
		"relay-1",
		[]netip.Addr{netip.MustParseAddr("127.0.0.1")},
		[]string{"relay-1.example.com"},
	)
	if err != nil {
		t.Fatalf("IssueNodeCert: %v", err)
	}
	clientCert, err := pki.IssueClientCert(ca)
	if err != nil {
		t.Fatalf("IssueClientCert: %v", err)
	}

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	nodeCertPath := filepath.Join(pkiDir, "agent.crt")
	nodeKeyPath := filepath.Join(pkiDir, "agent.key")
	if err := pki.SaveCA(caCertPath, caKeyPath, ca); err != nil {
		t.Fatalf("SaveCA: %v", err)
	}
	if err := pki.SaveCertKey(nodeCertPath, nodeKeyPath, nodeCert); err != nil {
		t.Fatalf("SaveCertKey: %v", err)
	}

	// Allocate an ephemeral loopback port for end-to-end serve verification.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("alloc port: %v", err)
	}
	listenAddr := ln.Addr().String()
	_ = ln.Close()

	cfgFile := filepath.Join(dir, "serve.json")
	cfgPayload, _ := json.Marshal(AgentConfig{
		ListenAddr:      listenAddr,
		Role:            "relay",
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
	if err := os.WriteFile(cfgFile, cfgPayload, 0o600); err != nil {
		t.Fatalf("write serve.json: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, []string{"--config", cfgFile}, func(string) string { return "" }, &errBuf)
	}()

	cliTLS, err := pki.ClientTLSConfig(ca.CertPEM, clientCert.CertPEM, clientCert.KeyPEM, "127.0.0.1")
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	client, err := proto.NewAgentClient("https://"+listenAddr, cliTLS, 3*time.Second)
	if err != nil {
		t.Fatalf("NewAgentClient: %v", err)
	}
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
	if health == nil {
		t.Fatalf("failed to reach waygate-agent serve over mTLS (stderr=%s)", errBuf.String())
	}
	if health.Role != "relay" {
		t.Fatalf("health.Role = %q, want relay", health.Role)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runServe graceful shutdown returned error: %v", err)
	}
}
