package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/tunnel"
	"github.com/prorok210/waygate/internal/version"
)

const (
	agentModeListen  = "listen"
	agentModeReverse = "reverse"

	defaultJoinDataDir = "/var/lib/waygate-agent"
)

type joinFlags struct {
	serverURL string
	token     string
	caSHA256  string
	nodeName  string
	dataDir   string
	configOut string
	serve     bool
}

func runJoin(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	jf, err := parseJoinFlags(args, getenv, stderr)
	if err != nil {
		return err
	}
	if jf.nodeName == "" {
		if h, herr := os.Hostname(); herr == nil {
			jf.nodeName = strings.TrimSpace(h)
		}
	}

	res, err := tunnel.Enroll(ctx, tunnel.EnrollClientConfig{
		ServerAddr:   jf.serverURL,
		Token:        jf.token,
		CASHA256:     jf.caSHA256,
		NodeName:     jf.nodeName,
		AgentVersion: version.Version,
	})
	if err != nil {
		return err
	}
	defer crypto.SecureZero(res.NodeKeyPEM)

	cfgPath, err := persistJoinedAgentFiles(jf, res)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stdout, "enrolled node %q (id=%d, agent_id=%s)\nconfig written to %s\n",
		res.NodeName, res.NodeID, res.AgentID, cfgPath)

	if jf.serve {
		return runServe(ctx, []string{"--config", cfgPath}, getenv, stderr)
	}
	return nil
}

func parseJoinFlags(args []string, getenv func(string) string, stderr io.Writer) (joinFlags, error) {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var jf joinFlags
	fs.StringVar(&jf.serverURL, "server", "", "Control-plane tunnel URL (e.g. tls://tunnel.example.com:9443 or wss://tunnel.example.com/agent/tunnel)")
	fs.StringVar(&jf.token, "token", "", "One-time join token (or WAYGATE_JOIN_TOKEN env)")
	fs.StringVar(&jf.caSHA256, "ca-sha256", "", "Expected SHA-256 hex fingerprint of waygated internal CA")
	fs.StringVar(&jf.nodeName, "name", "", "Optional node name (defaults to host name unless fixed by token)")
	fs.StringVar(&jf.dataDir, "data-dir", defaultJoinDataDir, "Directory for agent PKI, state, and config (0700)")
	fs.StringVar(&jf.configOut, "config-out", "", "Output path for generated agent JSON config (default <data-dir>/agent.json)")
	fs.BoolVar(&jf.serve, "serve", false, "Immediately start waygate-agent reverse tunnel after joining")

	if err := fs.Parse(args); err != nil {
		return joinFlags{}, err
	}
	if fs.NArg() > 0 {
		return joinFlags{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	jf.serverURL = strings.TrimSpace(jf.serverURL)
	jf.token = strings.TrimSpace(jf.token)
	if jf.token == "" && getenv != nil {
		jf.token = strings.TrimSpace(getenv("WAYGATE_JOIN_TOKEN"))
	}
	jf.caSHA256 = strings.TrimSpace(jf.caSHA256)
	jf.nodeName = strings.TrimSpace(jf.nodeName)
	jf.dataDir = strings.TrimSpace(jf.dataDir)
	jf.configOut = strings.TrimSpace(jf.configOut)

	if jf.serverURL == "" {
		return joinFlags{}, errors.New("--server is required")
	}
	if jf.token == "" {
		return joinFlags{}, errors.New("--token (or WAYGATE_JOIN_TOKEN) is required")
	}
	if jf.caSHA256 == "" {
		return joinFlags{}, errors.New("--ca-sha256 is required")
	}
	if jf.dataDir == "" {
		return joinFlags{}, errors.New("--data-dir must not be empty")
	}
	return jf, nil
}

func persistJoinedAgentFiles(jf joinFlags, res *tunnel.EnrollResult) (string, error) {
	cleanDataDir := filepath.Clean(jf.dataDir)
	if err := pki.EnsureDir(cleanDataDir); err != nil {
		return "", fmt.Errorf("prepare data dir: %w", err)
	}
	pkiDir := filepath.Join(cleanDataDir, "pki")
	if err := pki.EnsureDir(pkiDir); err != nil {
		return "", fmt.Errorf("prepare pki dir: %w", err)
	}

	caPath := filepath.Join(pkiDir, "ca.crt")
	certPath := filepath.Join(pkiDir, "node.crt")
	keyPath := filepath.Join(pkiDir, "node.key")

	if err := pki.WriteSecretFile(caPath, res.CACertPEM); err != nil {
		return "", fmt.Errorf("write ca.crt: %w", err)
	}
	if err := pki.WriteSecretFile(keyPath, res.NodeKeyPEM); err != nil {
		return "", fmt.Errorf("write node.key: %w", err)
	}
	if err := pki.WriteSecretFile(certPath, res.NodeCertPEM); err != nil {
		return "", fmt.Errorf("write node.crt: %w", err)
	}

	cfgPath := jf.configOut
	if cfgPath == "" {
		cfgPath = filepath.Join(cleanDataDir, "agent.json")
	}
	cfgPath = filepath.Clean(cfgPath)

	agentCfg := AgentConfig{
		Mode:               agentModeReverse,
		ControlPlaneAddr:   jf.serverURL,
		Role:               "node",
		CoreType:           agent.CoreTypeNone,
		StatePath:          filepath.Join(cleanDataDir, "state.json"),
		CoresDir:           filepath.Join(cleanDataDir, "cores"),
		CACertPath:         caPath,
		ServerCertPath:     certPath,
		ServerKeyPath:      keyPath,
		XrayConfigPath:     "/etc/xray/config.json",
		XrayBin:            "xray",
		XrayService:        "xray",
		XrayGRPCAddr:       agent.DefaultXrayGRPCAddr,
		HAProxyBin:         "haproxy",
		HAProxyConfigPath:  "/etc/haproxy/haproxy.cfg",
		HAProxyServiceName: "haproxy",
		ProcRoot:           "/proc",
		DiskPath:           "/",
		ProbeDefaultURL:    agent.DefaultProbeURL,
	}
	rawCfg, err := json.MarshalIndent(agentCfg, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal agent config: %w", err)
	}
	rawCfg = append(rawCfg, '\n')
	if err := pki.WriteSecretFile(cfgPath, rawCfg); err != nil {
		return "", fmt.Errorf("write agent config: %w", err)
	}
	return cfgPath, nil
}

func runReverseServe(ctx context.Context, cfg AgentConfig, errLog *log.Logger, stderr io.Writer) error {
	certPath := cfg.ServerCertPath
	keyPath := cfg.ServerKeyPath
	reloader, err := pki.NewClientTLSReloader(cfg.CACertPath, certPath, keyPath)
	if err != nil {
		return fmt.Errorf("load reverse-tunnel mTLS certificates: %w", err)
	}

	srv, closer, err := buildTunnelAgentServer(cfg, reloader, errLog)
	if err != nil {
		return err
	}
	defer func() { _ = closer.Close() }()

	keepAlive := time.Duration(cfg.TunnelKeepaliveSec) * time.Second
	slogger := slog.New(slog.NewTextHandler(stderr, nil))
	tunnelClient, err := tunnel.NewClient(tunnel.ClientConfig{
		ServerAddr: cfg.ControlPlaneAddr,
		TLSProvider: func(serverName string) (*tls.Config, error) {
			tlsCfg, _, cerr := reloader.ClientTLSConfig(serverName)
			return tlsCfg, cerr
		},
		KeepAliveInterval: keepAlive,
		Logger:            slogger,
	})
	if err != nil {
		return fmt.Errorf("init reverse tunnel client: %w", err)
	}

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
					errLog.Printf("pki certificates reloaded (min_expiry_days=%.1f); recycling reverse tunnel", reloader.MinExpiryDays(time.Now().UTC()))
					tunnelClient.TriggerReconnect()
				}
			}
		}
	}()
	defer func() {
		cancelReload()
		<-sighupDone
	}()

	return tunnelClient.Run(ctx, srv.ServeTunnel)
}

func buildTunnelAgentServer(cfg AgentConfig, reloader *pki.ClientTLSReloader, errLog *log.Logger) (*agent.Server, io.Closer, error) {
	coreCtrl, coreInstaller, err := buildCoreRuntime(cfg, errLog)
	if err != nil {
		return nil, nil, err
	}

	probeLauncher := &agent.ExecProbeLauncher{XrayBin: cfg.XrayBin, CoresDir: cfg.CoresDir}
	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        probeLauncher,
		DefaultProbeURL: cfg.ProbeDefaultURL,
	})
	if err != nil {
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		return nil, nil, err
	}
	transitProber := agent.NewTransitProber(agent.TransitProberConfig{Launcher: probeLauncher})
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: cfg.ProcRoot,
		DiskPath: cfg.DiskPath,
	})

	srv, err := agent.NewServer(agent.ServerConfig{
		TunnelOnly:    true,
		Role:          cfg.Role,
		AgentVersion:  version.Version,
		CoreManager:   coreCtrl,
		CoreInstaller: coreInstaller,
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
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		return nil, nil, err
	}
	return srv, multiCloser{coreInstaller, coreCtrl}, nil
}
