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
		Role:            "exit",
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
		fmt.Fprintln(stderr, "usage: waygate-agent <version|serve>")
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version.String("waygate-agent"))
		return 0
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := runServe(ctx, args[1:], os.Getenv, stderr); err != nil {
			fmt.Fprintf(stderr, "waygate-agent: %s\n", agent.SanitizeError(err))
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "usage: waygate-agent <version|serve>")
		return 2
	}
}

func parseServeConfig(args []string, getenv func(string) string, stderr io.Writer) (AgentConfig, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath        string
		listenAddr        string
		role              string
		caCertPath        string
		serverCertPath    string
		serverKeyPath     string
		allowedClientCN   string
		xrayConfigPath    string
		xrayLastGoodPath  string
		xrayGroupReadable bool
		xrayBin           string
		xrayService       string
		xrayGRPCAddr      string
		procRoot          string
		diskPath          string
		probeDefaultURL   string
	)

	fs.StringVar(&configPath, "config", "", "Path to JSON config file")
	fs.StringVar(&listenAddr, "listen", "", "mTLS listen address (loopback or wg0 private IP)")
	fs.StringVar(&role, "role", "", "Node role (exit or relay)")
	fs.StringVar(&caCertPath, "ca-cert", "", "Path to internal CA certificate PEM")
	fs.StringVar(&serverCertPath, "cert", "", "Path to agent server certificate PEM")
	fs.StringVar(&serverKeyPath, "key", "", "Path to agent server private key PEM (0600)")
	fs.StringVar(&allowedClientCN, "allowed-client-cn", "", "Expected mTLS client CN/SAN (default: waygated)")
	fs.StringVar(&xrayConfigPath, "xray-config", "", "Path to active Xray config JSON")
	fs.StringVar(&xrayLastGoodPath, "xray-last-good", "", "Path to last-good Xray config snapshot")
	fs.BoolVar(&xrayGroupReadable, "xray-group-readable", false, "Allow group-readable 0750/0640 permissions for Xray config paths (root:xray privilege separation)")
	fs.StringVar(&xrayBin, "xray-bin", "", "Path to xray binary")
	fs.StringVar(&xrayService, "xray-service", "", "Systemd service name for xray")
	fs.StringVar(&xrayGRPCAddr, "xray-grpc-addr", "", "Loopback Xray gRPC API address")
	fs.StringVar(&procRoot, "proc-root", "", "Host /proc mount path")
	fs.StringVar(&diskPath, "disk-path", "", "Filesystem path for disk usage reporting")
	fs.StringVar(&probeDefaultURL, "probe-default-url", "", "Default HTTP(S) target URL for upstream probes")

	if err := fs.Parse(args); err != nil {
		return AgentConfig{}, err
	}
	if fs.NArg() > 0 {
		return AgentConfig{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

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
	applyEnv := func(envKey string, dst *string) {
		if v := strings.TrimSpace(getenv(envKey)); v != "" {
			*dst = v
		}
	}
	applyEnv("WAYGATE_AGENT_LISTEN_ADDR", &cfg.ListenAddr)
	applyEnv("WAYGATE_AGENT_ROLE", &cfg.Role)
	applyEnv("WAYGATE_AGENT_CA_CERT", &cfg.CACertPath)
	applyEnv("WAYGATE_AGENT_CERT", &cfg.ServerCertPath)
	applyEnv("WAYGATE_AGENT_KEY", &cfg.ServerKeyPath)
	applyEnv("WAYGATE_AGENT_ALLOWED_CLIENT_CN", &cfg.AllowedClientCN)
	applyEnv("WAYGATE_AGENT_XRAY_CONFIG", &cfg.XrayConfigPath)
	applyEnv("WAYGATE_AGENT_XRAY_LAST_GOOD", &cfg.XrayLastGoodPath)
	if v := strings.TrimSpace(getenv("WAYGATE_AGENT_XRAY_GROUP_READABLE")); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return AgentConfig{}, errors.New("WAYGATE_AGENT_XRAY_GROUP_READABLE must be a valid boolean")
		}
		cfg.XrayGroupReadable = parsed
	}
	applyEnv("WAYGATE_AGENT_XRAY_BIN", &cfg.XrayBin)
	applyEnv("WAYGATE_AGENT_XRAY_SERVICE", &cfg.XrayService)
	applyEnv("WAYGATE_AGENT_XRAY_GRPC_ADDR", &cfg.XrayGRPCAddr)
	applyEnv("WAYGATE_AGENT_PROC_ROOT", &cfg.ProcRoot)
	applyEnv("WAYGATE_AGENT_DISK_PATH", &cfg.DiskPath)
	applyEnv("WAYGATE_AGENT_PROBE_DEFAULT_URL", &cfg.ProbeDefaultURL)

	// 3. Explicit CLI flags take highest precedence.
	if setFlags["listen"] {
		cfg.ListenAddr = listenAddr
	}
	if setFlags["role"] {
		cfg.Role = role
	}
	if setFlags["ca-cert"] {
		cfg.CACertPath = caCertPath
	}
	if setFlags["cert"] {
		cfg.ServerCertPath = serverCertPath
	}
	if setFlags["key"] {
		cfg.ServerKeyPath = serverKeyPath
	}
	if setFlags["allowed-client-cn"] {
		cfg.AllowedClientCN = allowedClientCN
	}
	if setFlags["xray-config"] {
		cfg.XrayConfigPath = xrayConfigPath
	}
	if setFlags["xray-last-good"] {
		cfg.XrayLastGoodPath = xrayLastGoodPath
	}
	if setFlags["xray-group-readable"] {
		cfg.XrayGroupReadable = xrayGroupReadable
	}
	if setFlags["xray-bin"] {
		cfg.XrayBin = xrayBin
	}
	if setFlags["xray-service"] {
		cfg.XrayService = xrayService
	}
	if setFlags["xray-grpc-addr"] {
		cfg.XrayGRPCAddr = xrayGRPCAddr
	}
	if setFlags["proc-root"] {
		cfg.ProcRoot = procRoot
	}
	if setFlags["disk-path"] {
		cfg.DiskPath = diskPath
	}
	if setFlags["probe-default-url"] {
		cfg.ProbeDefaultURL = probeDefaultURL
	}

	if err := validateAgentConfig(cfg); err != nil {
		return AgentConfig{}, err
	}
	return cfg, nil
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
	if src.ListenAddr != "" {
		dst.ListenAddr = src.ListenAddr
	}
	if src.Role != "" {
		dst.Role = src.Role
	}
	if src.CACertPath != "" {
		dst.CACertPath = src.CACertPath
	}
	if src.ServerCertPath != "" {
		dst.ServerCertPath = src.ServerCertPath
	}
	if src.ServerKeyPath != "" {
		dst.ServerKeyPath = src.ServerKeyPath
	}
	if src.AllowedClientCN != "" {
		dst.AllowedClientCN = src.AllowedClientCN
	}
	if src.XrayConfigPath != "" {
		dst.XrayConfigPath = src.XrayConfigPath
	}
	if src.XrayLastGoodPath != "" {
		dst.XrayLastGoodPath = src.XrayLastGoodPath
	}
	if src.XrayGroupReadable {
		dst.XrayGroupReadable = true
	}
	if src.XrayBin != "" {
		dst.XrayBin = src.XrayBin
	}
	if src.XrayService != "" {
		dst.XrayService = src.XrayService
	}
	if src.XrayGRPCAddr != "" {
		dst.XrayGRPCAddr = src.XrayGRPCAddr
	}
	if src.ProcRoot != "" {
		dst.ProcRoot = src.ProcRoot
	}
	if src.DiskPath != "" {
		dst.DiskPath = src.DiskPath
	}
	if src.ProbeDefaultURL != "" {
		dst.ProbeDefaultURL = src.ProbeDefaultURL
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
	if role != "exit" && role != "relay" {
		return errors.New("role must be exit or relay")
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

	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:     cfg.XrayConfigPath,
		LastGoodPath:   cfg.XrayLastGoodPath,
		AllowGroupRead: cfg.XrayGroupReadable,
		Runner:         runner,
	})
	if err != nil {
		return nil, nil, nil, err
	}

	grpcClient, err := agent.NewXrayGRPCClient(cfg.XrayGRPCAddr)
	if err != nil {
		return nil, nil, nil, err
	}

	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        &agent.ExecProbeLauncher{XrayBin: cfg.XrayBin},
		DefaultProbeURL: cfg.ProbeDefaultURL,
	})
	if err != nil {
		_ = grpcClient.Close()
		return nil, nil, nil, err
	}

	transitProber := agent.NewTransitProber(agent.TransitProberConfig{})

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
