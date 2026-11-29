package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/version"
)

const maxConfigFileBytes = 256 << 10 // 256 KiB

// AgentConfig defines the runtime configuration for `waygate-agent serve`.
// Decoded strictly with DisallowUnknownFields when loaded from JSON.
type AgentConfig struct {
	ListenAddr        string `json:"listen_addr"`
	Role              string `json:"role"`
	CACertPath        string `json:"ca_cert_path"`
	ServerCertPath    string `json:"server_cert_path"`
	ServerKeyPath     string `json:"server_key_path"`
	AllowedClientCN   string `json:"allowed_client_cn"`
	XrayConfigPath    string `json:"xray_config_path"`
	XrayLastGoodPath  string `json:"xray_last_good_path"`
	XrayGroupReadable bool   `json:"xray_group_readable"`
	XrayBin           string `json:"xray_bin"`
	XrayService       string `json:"xray_service"`
	XrayGRPCAddr      string `json:"xray_grpc_addr"`
	ProcRoot          string `json:"proc_root"`
	DiskPath          string `json:"disk_path"`
	ProbeDefaultURL   string `json:"probe_default_url"`
}

func defaultConfig() AgentConfig {
	return AgentConfig{
		ListenAddr:      agent.DefaultListenAddr,
		Role:            "node",
		AllowedClientCN: pki.DefaultClientCN,
		XrayConfigPath:  "/etc/xray/config.json",
		XrayBin:         "xray",
		XrayService:     "xray",
		XrayGRPCAddr:    agent.DefaultXrayGRPCAddr,
		ProcRoot:        "/proc",
		DiskPath:        "/",
		ProbeDefaultURL: agent.DefaultProbeURL,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: waygate-agent <version|serve>")
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		_, _ = fmt.Fprintln(stdout, version.String("waygate-agent"))
		return 0
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := runServe(ctx, args[1:], os.Getenv, stderr); err != nil {
			_, _ = fmt.Fprintf(stderr, "waygate-agent: %s\n", agent.SanitizeError(err))
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintln(stderr, "usage: waygate-agent <version|serve>")
		return 2
	}
}

func parseServeConfig(args []string, getenv func(string) string, stderr io.Writer) (AgentConfig, error) {
	flagCfg, configPath, setFlags, err := parseServeFlags(args, stderr)
	if err != nil {
		return AgentConfig{}, err
	}

	cfg := defaultConfig()

	// 1. JSON config file (flag takes precedence over WAYGATE_AGENT_CONFIG env).
	cfgFile := configPath
	if !setFlags["config"] {
		if envCfg := strings.TrimSpace(getenv("WAYGATE_AGENT_CONFIG")); envCfg != "" {
			cfgFile = envCfg
		}
	}
	if strings.TrimSpace(cfgFile) != "" {
		if err := loadConfigFile(cfgFile, &cfg); err != nil {
			return AgentConfig{}, err
		}
	}

	// 2. Environment variables override config file values.
	if err := applyServeEnv(&cfg, getenv); err != nil {
		return AgentConfig{}, err
	}

	// 3. Explicit CLI flags take highest precedence.
	applyServeFlags(&cfg, flagCfg, setFlags)

	if err := validateAgentConfig(cfg); err != nil {
		return AgentConfig{}, err
	}
	return cfg, nil
}

func parseServeFlags(args []string, stderr io.Writer) (AgentConfig, string, map[string]bool, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		vals       AgentConfig
	)

	fs.StringVar(&configPath, "config", "", "Path to JSON config file")
	fs.StringVar(&vals.ListenAddr, "listen", "", "mTLS listen address (loopback or wg0 private IP)")
	fs.StringVar(&vals.Role, "role", "", "Node role (must be node)")
	fs.StringVar(&vals.CACertPath, "ca-cert", "", "Path to internal CA certificate PEM")
	fs.StringVar(&vals.ServerCertPath, "cert", "", "Path to agent server certificate PEM")
	fs.StringVar(&vals.ServerKeyPath, "key", "", "Path to agent server private key PEM (0600)")
	fs.StringVar(&vals.AllowedClientCN, "allowed-client-cn", "", "Expected mTLS client CN/SAN (default: waygated)")
	fs.StringVar(&vals.XrayConfigPath, "xray-config", "", "Path to active Xray config JSON")
	fs.StringVar(&vals.XrayLastGoodPath, "xray-last-good", "", "Path to last-good Xray config snapshot")
	fs.BoolVar(&vals.XrayGroupReadable, "xray-group-readable", false, "Allow group-readable 0750/0640 permissions for Xray config paths (root:xray privilege separation)")
	fs.StringVar(&vals.XrayBin, "xray-bin", "", "Path to xray binary")
	fs.StringVar(&vals.XrayService, "xray-service", "", "Systemd service name for xray")
	fs.StringVar(&vals.XrayGRPCAddr, "xray-grpc-addr", "", "Loopback Xray gRPC API address")
	fs.StringVar(&vals.ProcRoot, "proc-root", "", "Host /proc mount path")
	fs.StringVar(&vals.DiskPath, "disk-path", "", "Filesystem path for disk usage reporting")
	fs.StringVar(&vals.ProbeDefaultURL, "probe-default-url", "", "Default HTTP(S) target URL for upstream probes")

	if err := fs.Parse(args); err != nil {
		return AgentConfig{}, "", nil, err
	}
	if fs.NArg() > 0 {
		return AgentConfig{}, "", nil, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	return vals, configPath, setFlags, nil
}

func applyServeEnv(cfg *AgentConfig, getenv func(string) string) error {
	envMappings := []struct {
		key string
		dst *string
	}{
		{"WAYGATE_AGENT_LISTEN_ADDR", &cfg.ListenAddr},
		{"WAYGATE_AGENT_ROLE", &cfg.Role},
		{"WAYGATE_AGENT_CA_CERT", &cfg.CACertPath},
		{"WAYGATE_AGENT_CERT", &cfg.ServerCertPath},
		{"WAYGATE_AGENT_KEY", &cfg.ServerKeyPath},
		{"WAYGATE_AGENT_ALLOWED_CLIENT_CN", &cfg.AllowedClientCN},
		{"WAYGATE_AGENT_XRAY_CONFIG", &cfg.XrayConfigPath},
		{"WAYGATE_AGENT_XRAY_LAST_GOOD", &cfg.XrayLastGoodPath},
		{"WAYGATE_AGENT_XRAY_BIN", &cfg.XrayBin},
		{"WAYGATE_AGENT_XRAY_SERVICE", &cfg.XrayService},
		{"WAYGATE_AGENT_XRAY_GRPC_ADDR", &cfg.XrayGRPCAddr},
		{"WAYGATE_AGENT_PROC_ROOT", &cfg.ProcRoot},
		{"WAYGATE_AGENT_DISK_PATH", &cfg.DiskPath},
		{"WAYGATE_AGENT_PROBE_DEFAULT_URL", &cfg.ProbeDefaultURL},
	}
	for _, m := range envMappings {
		if v := strings.TrimSpace(getenv(m.key)); v != "" {
			*m.dst = v
		}
	}
	if v := strings.TrimSpace(getenv("WAYGATE_AGENT_XRAY_GROUP_READABLE")); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("WAYGATE_AGENT_XRAY_GROUP_READABLE must be a valid boolean")
		}
		cfg.XrayGroupReadable = parsed
	}
	return nil
}

func applyServeFlags(cfg *AgentConfig, vals AgentConfig, setFlags map[string]bool) {
	flagMappings := []struct {
		name string
		dst  *string
		val  string
	}{
		{"listen", &cfg.ListenAddr, vals.ListenAddr},
		{"role", &cfg.Role, vals.Role},
		{"ca-cert", &cfg.CACertPath, vals.CACertPath},
		{"cert", &cfg.ServerCertPath, vals.ServerCertPath},
		{"key", &cfg.ServerKeyPath, vals.ServerKeyPath},
		{"allowed-client-cn", &cfg.AllowedClientCN, vals.AllowedClientCN},
		{"xray-config", &cfg.XrayConfigPath, vals.XrayConfigPath},
		{"xray-last-good", &cfg.XrayLastGoodPath, vals.XrayLastGoodPath},
		{"xray-bin", &cfg.XrayBin, vals.XrayBin},
		{"xray-service", &cfg.XrayService, vals.XrayService},
		{"xray-grpc-addr", &cfg.XrayGRPCAddr, vals.XrayGRPCAddr},
		{"proc-root", &cfg.ProcRoot, vals.ProcRoot},
		{"disk-path", &cfg.DiskPath, vals.DiskPath},
		{"probe-default-url", &cfg.ProbeDefaultURL, vals.ProbeDefaultURL},
	}
	for _, m := range flagMappings {
		if setFlags[m.name] {
			*m.dst = m.val
		}
	}
	if setFlags["xray-group-readable"] {
		cfg.XrayGroupReadable = vals.XrayGroupReadable
	}
}

func loadConfigFile(path string, dst *AgentConfig) error {
	data, err := agent.ReadRegularFileNoSymlink(path, maxConfigFileBytes)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	var parsed AgentConfig
	if err := proto.DecodeStrict(bytes.NewReader(data), &parsed, maxConfigFileBytes); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}
	mergeConfig(dst, parsed)
	return nil
}

func mergeConfig(dst *AgentConfig, src AgentConfig) {
	fields := []struct {
		dst *string
		src string
	}{
		{&dst.ListenAddr, src.ListenAddr},
		{&dst.Role, src.Role},
		{&dst.CACertPath, src.CACertPath},
		{&dst.ServerCertPath, src.ServerCertPath},
		{&dst.ServerKeyPath, src.ServerKeyPath},
		{&dst.AllowedClientCN, src.AllowedClientCN},
		{&dst.XrayConfigPath, src.XrayConfigPath},
		{&dst.XrayLastGoodPath, src.XrayLastGoodPath},
		{&dst.XrayBin, src.XrayBin},
		{&dst.XrayService, src.XrayService},
		{&dst.XrayGRPCAddr, src.XrayGRPCAddr},
		{&dst.ProcRoot, src.ProcRoot},
		{&dst.DiskPath, src.DiskPath},
		{&dst.ProbeDefaultURL, src.ProbeDefaultURL},
	}
	for _, f := range fields {
		if f.src != "" {
			*f.dst = f.src
		}
	}
	if src.XrayGroupReadable {
		dst.XrayGroupReadable = true
	}
}

func validateAgentConfig(cfg AgentConfig) error {
	if err := agent.ValidateListenAddr(cfg.ListenAddr); err != nil {
		return err
	}
	if err := agent.ValidateLoopbackAddr(cfg.XrayGRPCAddr); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.CACertPath) == "" || strings.TrimSpace(cfg.ServerCertPath) == "" || strings.TrimSpace(cfg.ServerKeyPath) == "" {
		return errors.New("ca_cert_path, server_cert_path, and server_key_path are required")
	}
	if strings.TrimSpace(cfg.XrayConfigPath) == "" {
		return errors.New("xray_config_path is required")
	}
	role := strings.ToLower(strings.TrimSpace(cfg.Role))
	if role != "node" {
		return errors.New("role must be node")
	}
	return nil
}

func buildServerFromConfig(cfg AgentConfig, errLog *log.Logger) (*agent.Server, *pki.ServerTLSReloader, io.Closer, error) {
	reloader, err := pki.NewServerTLSReloader(
		cfg.CACertPath,
		cfg.ServerCertPath,
		cfg.ServerKeyPath,
		cfg.AllowedClientCN,
	)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load mTLS certificates: %w", err)
	}

	runner, err := agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		XrayBin:     cfg.XrayBin,
		ServiceName: cfg.XrayService,
	})
	if err != nil {
		return nil, nil, nil, err
	}

	grpcClient, err := agent.NewXrayGRPCClient(cfg.XrayGRPCAddr)
	if err != nil {
		return nil, nil, nil, err
	}

	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:     cfg.XrayConfigPath,
		LastGoodPath:   cfg.XrayLastGoodPath,
		AllowGroupRead: cfg.XrayGroupReadable,
		Runner:         runner,
		ReadinessCheck: func(ctx context.Context) error {
			_, qerr := grpcClient.QueryUserTraffic(ctx, false)
			return qerr
		},
	})
	if err != nil {
		_ = grpcClient.Close()
		return nil, nil, nil, err
	}

	probeLauncher := &agent.ExecProbeLauncher{XrayBin: cfg.XrayBin}
	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        probeLauncher,
		DefaultProbeURL: cfg.ProbeDefaultURL,
	})
	if err != nil {
		_ = grpcClient.Close()
		return nil, nil, nil, err
	}

	transitProber := agent.NewTransitProber(agent.TransitProberConfig{
		Launcher: probeLauncher,
	})

	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: cfg.ProcRoot,
		DiskPath: cfg.DiskPath,
	})

	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:    cfg.ListenAddr,
		Role:          cfg.Role,
		AgentVersion:  version.Version,
		TLSConfig:     reloader.TLSConfig(),
		XrayManager:   xrayMgr,
		GRPCClient:    grpcClient,
		SysMetrics:    sysMetrics,
		Prober:        prober,
		TransitProber: transitProber,
		CertExpiryFn: func() *float64 {
			days := reloader.MinExpiryDays(time.Now().UTC())
			return &days
		},
		ErrorLog: errLog,
	})
	if err != nil {
		_ = grpcClient.Close()
		return nil, nil, nil, err
	}
	return srv, reloader, grpcClient, nil
}

func runServe(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	cfg, err := parseServeConfig(args, getenv, stderr)
	if err != nil {
		return err
	}
	errLog := log.New(stderr, "waygate-agent: ", log.LstdFlags|log.LUTC)
	srv, reloader, closer, err := buildServerFromConfig(cfg, errLog)
	if err != nil {
		return err
	}
	defer func() {
		_ = closer.Close()
	}()

	sighupCh := make(chan os.Signal, 1)
	signal.Notify(sighupCh, syscall.SIGHUP)
	sighupDone := make(chan struct{})
	reloadCtx, cancelReload := context.WithCancel(ctx)
	go func() {
		defer close(sighupDone)
		defer signal.Stop(sighupCh)
		for {
			select {
			case <-reloadCtx.Done():
				return
			case <-sighupCh:
				if rerr := reloader.Reload(); rerr != nil {
					errLog.Printf("pki reload failed (keeping existing certificates): %s", agent.SanitizeError(rerr))
				} else {
					errLog.Printf("pki certificates reloaded (min_expiry_days=%.1f)", reloader.MinExpiryDays(time.Now().UTC()))
				}
			}
		}
	}()
	defer func() {
		cancelReload()
		<-sighupDone
	}()

	return srv.ListenAndServe(ctx)
}
