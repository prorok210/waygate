package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/tunnel"
	"github.com/prorok210/waygate/internal/version"
)

const maxConfigFileBytes = 256 << 10 // 256 KiB

// AgentConfig defines the runtime configuration for `waygate-agent serve`.
// Decoded strictly with DisallowUnknownFields when loaded from JSON.
type AgentConfig struct {
	Mode                   string `json:"mode"`
	ControlPlaneAddr       string `json:"control_plane_addr"`
	TunnelKeepaliveSec     int    `json:"tunnel_keepalive_sec"`
	ListenAddr             string `json:"listen_addr"`
	Role                   string `json:"role"`
	CoreType               string `json:"core_type"`
	DataDir                string `json:"data_dir"`
	StatePath              string `json:"state_path"`
	CoresDir               string `json:"cores_dir"`
	RuntimeDir             string `json:"runtime_dir,omitempty"`
	LogsDir                string `json:"logs_dir,omitempty"`
	KeepCoreOnExit         bool   `json:"keep_core_on_exit"`
	TLSCertsDir            string `json:"tls_certs_dir,omitempty"`
	CACertPath             string `json:"ca_cert_path"`
	MirrorListenHost       string `json:"mirror_listen_host,omitempty"`
	MirrorCacheEnabled     bool   `json:"mirror_cache_enabled"`
	MirrorCacheStaleTTLSec int    `json:"mirror_cache_stale_ttl_sec"`
	MirrorCacheMaxEntries  int    `json:"mirror_cache_max_entries"`
	MirrorCacheMaxBytes    int    `json:"mirror_cache_max_bytes"`
	ServerCertPath         string `json:"server_cert_path"`
	ServerKeyPath          string `json:"server_key_path"`
	AllowedClientCN        string `json:"allowed_client_cn"`
	XrayConfigPath         string `json:"xray_config_path"`
	XrayLastGoodPath       string `json:"xray_last_good_path"`
	XrayBin                string `json:"xray_bin"`
	XrayGRPCAddr           string `json:"xray_grpc_addr"`
	HAProxyBin             string `json:"haproxy_bin"`
	HAProxyConfigPath      string `json:"haproxy_config_path"`
	SingboxBin             string `json:"singbox_bin"`
	SingboxConfigPath      string `json:"singbox_config_path"`
	SingboxLastGoodPath    string `json:"singbox_last_good_path"`
	ProcRoot               string `json:"proc_root"`
	DiskPath               string `json:"disk_path"`
	ProbeDefaultURL        string `json:"probe_default_url"`
}

func defaultConfig() AgentConfig {
	return AgentConfig{
		Mode:                   agentModeListen,
		ListenAddr:             agent.DefaultListenAddr,
		Role:                   "node",
		CoreType:               "",
		MirrorCacheEnabled:     true,
		MirrorCacheStaleTTLSec: int(agent.DefaultMirrorCacheStaleTTL / time.Second),
		MirrorCacheMaxEntries:  agent.DefaultMirrorCacheMaxEntries,
		MirrorCacheMaxBytes:    int(agent.DefaultMirrorCacheMaxBytes),
		AllowedClientCN:        pki.DefaultClientCN,
		XrayBin:                "xray",
		XrayGRPCAddr:           agent.DefaultXrayGRPCAddr,
		HAProxyBin:             "haproxy",
		SingboxBin:             "sing-box",
		ProcRoot:               "/proc",
		DiskPath:               "/",
		ProbeDefaultURL:        agent.DefaultProbeURL,
	}
}

func resolveDerivedAgentPaths(cfg *AgentConfig, explicit explicitConfigFields) {
	dataDir := strings.TrimSpace(cfg.DataDir)
	if dataDir == "" {
		if sp := strings.TrimSpace(cfg.StatePath); sp != "" {
			dataDir = filepath.Dir(sp)
		} else {
			dataDir = defaultJoinDataDir
		}
	}
	dataDir = filepath.Clean(dataDir)
	cfg.DataDir = dataDir

	setIfEmpty(&cfg.StatePath, filepath.Join(dataDir, "state.json"))
	setIfEmpty(&cfg.CoresDir, filepath.Join(dataDir, "cores"))
	setIfEmpty(&cfg.RuntimeDir, filepath.Join(dataDir, "runtime"))
	setIfEmpty(&cfg.LogsDir, filepath.Join(dataDir, "logs"))
	setIfEmpty(&cfg.TLSCertsDir, filepath.Join(dataDir, "tls-certs"))
	if !explicit.xrayConfig {
		setIfEmpty(&cfg.XrayConfigPath, filepath.Join(cfg.RuntimeDir, agent.CoreTypeXray, "config.json"))
	}
	setIfEmpty(&cfg.XrayLastGoodPath, filepath.Join(cfg.RuntimeDir, agent.CoreTypeXray, "last-good.json"))
	if !explicit.singboxConf {
		setIfEmpty(&cfg.SingboxConfigPath, filepath.Join(cfg.RuntimeDir, agent.CoreTypeSingbox, "config.json"))
	}
	setIfEmpty(&cfg.SingboxLastGoodPath, filepath.Join(cfg.RuntimeDir, agent.CoreTypeSingbox, "last-good.json"))
	if !explicit.haproxyConf {
		setIfEmpty(&cfg.HAProxyConfigPath, filepath.Join(cfg.RuntimeDir, agent.CoreTypeHAProxy, "haproxy.cfg"))
	}
}

func setIfEmpty(dst *string, val string) {
	if strings.TrimSpace(*dst) == "" {
		*dst = val
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: waygate-agent <version|serve|join|upgrade>")
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		_, _ = fmt.Fprintln(stdout, version.String("waygate-agent"))
		return 0
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return handleServeExit(runServe(ctx, args[1:], os.Getenv, stderr), stderr)
	case "join":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return handleServeExit(runJoin(ctx, args[1:], os.Getenv, stdout, stderr), stderr)
	case "upgrade":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := runUpgrade(ctx, args[1:], stdout, stderr); err != nil {
			_, _ = fmt.Fprintf(stderr, "waygate-agent: %s\n", agent.SanitizeError(err))
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintln(stderr, "usage: waygate-agent <version|serve|join|upgrade>")
		return 2
	}
}

type explicitConfigFields struct {
	coreType    bool
	xrayConfig  bool
	haproxyConf bool
	singboxConf bool
}

func parseServeConfig(args []string, getenv func(string) string, stderr io.Writer) (AgentConfig, error) {
	flagCfg, configPath, setFlags, err := parseServeFlags(args, stderr)
	if err != nil {
		return AgentConfig{}, err
	}

	cfg := defaultConfig()
	var explicit explicitConfigFields

	// 1. JSON config file (flag takes precedence over WAYGATE_AGENT_CONFIG env).
	cfgFile := configPath
	if !setFlags["config"] {
		if envCfg := strings.TrimSpace(getenv("WAYGATE_AGENT_CONFIG")); envCfg != "" {
			cfgFile = envCfg
		}
	}
	if strings.TrimSpace(cfgFile) != "" {
		if err := loadConfigFile(cfgFile, &cfg, &explicit); err != nil {
			return AgentConfig{}, err
		}
	}

	// 2. Environment variables override config file values.
	if err := applyServeEnv(&cfg, getenv, &explicit); err != nil {
		return AgentConfig{}, err
	}

	// 3. Explicit CLI flags take highest precedence.
	applyServeFlags(&cfg, flagCfg, setFlags, &explicit)

	// 4. Derive subpaths from data_dir after merging JSON + env + flags.
	resolveDerivedAgentPaths(&cfg, explicit)

	// Default core_type resolution:
	// - Explicit core_type (JSON/env/flag) always takes precedence.
	// - Xray-only config (xray_config_path set without core_type, haproxy, or singbox)
	//   defaults to "xray".
	// - Clean agent-first configs default to "none".
	if !explicit.coreType && strings.TrimSpace(cfg.CoreType) == "" {
		if explicit.xrayConfig && !explicit.haproxyConf && !explicit.singboxConf {
			cfg.CoreType = agent.CoreTypeXray
		} else {
			cfg.CoreType = agent.CoreTypeNone
		}
	}

	if err := validateAgentConfig(&cfg); err != nil {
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
	fs.StringVar(&vals.Mode, "mode", "", "Agent transport mode: listen (default/legacy) or reverse (outbound tunnel)")
	fs.StringVar(&vals.ControlPlaneAddr, "control-plane", "", "Control-plane reverse-tunnel URL (tls://host:port or wss://host/agent/tunnel)")
	fs.IntVar(&vals.TunnelKeepaliveSec, "tunnel-keepalive-sec", 0, "Reverse-tunnel keepalive interval in seconds (5..120)")
	fs.StringVar(&vals.ListenAddr, "listen", "", "mTLS listen address (ip:port or :port; default 127.0.0.1:9223)")
	fs.StringVar(&vals.Role, "role", "", "Node role (must be node)")
	fs.StringVar(&vals.CoreType, "core-type", "", "Managed core type (none, xray, haproxy, or singbox)")
	fs.StringVar(&vals.DataDir, "data-dir", "", "Self-contained data directory for state, cores, runtime configs, logs, certs, and mirrors")
	fs.StringVar(&vals.StatePath, "state-path", "", "Path to persisted agent core state JSON (0600)")
	fs.StringVar(&vals.CoresDir, "cores-dir", "", "Directory for agent-managed core binaries (xray, singbox)")
	fs.StringVar(&vals.RuntimeDir, "runtime-dir", "", "Directory for runtime core configs and proc.json")
	fs.StringVar(&vals.LogsDir, "logs-dir", "", "Directory for supervised core logs (core.log)")
	fs.BoolVar(&vals.KeepCoreOnExit, "keep-core-on-exit", false, "Leave supervised proxy core running when waygate-agent exits (pair with systemd KillMode=process)")
	fs.StringVar(&vals.TLSCertsDir, "tls-certs-dir", "", "Directory for control-plane-managed node TLS certificates")
	fs.StringVar(&vals.CACertPath, "ca-cert", "", "Path to internal CA certificate PEM")
	fs.BoolVar(&vals.MirrorCacheEnabled, "mirror-cache-enabled", true, "Enable bounded stale-if-error subscription cache in mirror listeners")
	fs.IntVar(&vals.MirrorCacheStaleTTLSec, "mirror-cache-stale-ttl-sec", 0, "Max stale age in seconds for cached mirror subscriptions (1..604800)")
	fs.IntVar(&vals.MirrorCacheMaxEntries, "mirror-cache-max-entries", 0, "Max LRU entries in mirror stale subscription cache (1..65536)")
	fs.IntVar(&vals.MirrorCacheMaxBytes, "mirror-cache-max-bytes", 0, "Max total memory in bytes for mirror stale subscription cache (1024..134217728)")
	fs.StringVar(&vals.ServerCertPath, "cert", "", "Path to agent server certificate PEM")
	fs.StringVar(&vals.ServerKeyPath, "key", "", "Path to agent server private key PEM (0600)")
	fs.StringVar(&vals.AllowedClientCN, "allowed-client-cn", "", "Expected mTLS client CN/SAN (default: waygated)")
	fs.StringVar(&vals.XrayConfigPath, "xray-config", "", "Path to active Xray config JSON")
	fs.StringVar(&vals.XrayLastGoodPath, "xray-last-good", "", "Path to last-good Xray config snapshot")
	fs.StringVar(&vals.XrayBin, "xray-bin", "", "Path to xray binary")
	fs.StringVar(&vals.XrayGRPCAddr, "xray-grpc-addr", "", "Loopback Xray gRPC API address")
	fs.StringVar(&vals.HAProxyBin, "haproxy-bin", "", "Path to haproxy binary")
	fs.StringVar(&vals.HAProxyConfigPath, "haproxy-config-path", "", "Path to active HAProxy config file")
	fs.StringVar(&vals.SingboxBin, "singbox-bin", "", "Path to sing-box binary")
	fs.StringVar(&vals.SingboxConfigPath, "singbox-config", "", "Path to active sing-box config JSON")
	fs.StringVar(&vals.SingboxLastGoodPath, "singbox-last-good", "", "Path to last-good sing-box config snapshot")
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

func applyServeEnv(cfg *AgentConfig, getenv func(string) string, explicit *explicitConfigFields) error {
	envMappings := []struct {
		key string
		dst *string
	}{
		{"WAYGATE_AGENT_MODE", &cfg.Mode},
		{"WAYGATE_AGENT_CONTROL_PLANE_ADDR", &cfg.ControlPlaneAddr},
		{"WAYGATE_AGENT_LISTEN_ADDR", &cfg.ListenAddr},
		{"WAYGATE_AGENT_ROLE", &cfg.Role},
		{"WAYGATE_AGENT_CORE_TYPE", &cfg.CoreType},
		{"WAYGATE_AGENT_DATA_DIR", &cfg.DataDir},
		{"WAYGATE_AGENT_STATE_PATH", &cfg.StatePath},
		{"WAYGATE_AGENT_CORES_DIR", &cfg.CoresDir},
		{"WAYGATE_AGENT_RUNTIME_DIR", &cfg.RuntimeDir},
		{"WAYGATE_AGENT_LOGS_DIR", &cfg.LogsDir},
		{"WAYGATE_AGENT_TLS_CERTS_DIR", &cfg.TLSCertsDir},
		{"WAYGATE_AGENT_CA_CERT", &cfg.CACertPath},
		{"WAYGATE_AGENT_MIRROR_LISTEN_HOST", &cfg.MirrorListenHost},
		{"WAYGATE_AGENT_CERT", &cfg.ServerCertPath},
		{"WAYGATE_AGENT_KEY", &cfg.ServerKeyPath},
		{"WAYGATE_AGENT_ALLOWED_CLIENT_CN", &cfg.AllowedClientCN},
		{"WAYGATE_AGENT_XRAY_CONFIG", &cfg.XrayConfigPath},
		{"WAYGATE_AGENT_XRAY_LAST_GOOD", &cfg.XrayLastGoodPath},
		{"WAYGATE_AGENT_XRAY_BIN", &cfg.XrayBin},
		{"WAYGATE_AGENT_XRAY_GRPC_ADDR", &cfg.XrayGRPCAddr},
		{"WAYGATE_AGENT_HAPROXY_BIN", &cfg.HAProxyBin},
		{"WAYGATE_AGENT_HAPROXY_CONFIG_PATH", &cfg.HAProxyConfigPath},
		{"WAYGATE_AGENT_SINGBOX_BIN", &cfg.SingboxBin},
		{"WAYGATE_AGENT_SINGBOX_CONFIG", &cfg.SingboxConfigPath},
		{"WAYGATE_AGENT_SINGBOX_LAST_GOOD", &cfg.SingboxLastGoodPath},
		{"WAYGATE_AGENT_PROC_ROOT", &cfg.ProcRoot},
		{"WAYGATE_AGENT_DISK_PATH", &cfg.DiskPath},
		{"WAYGATE_AGENT_PROBE_DEFAULT_URL", &cfg.ProbeDefaultURL},
	}
	for _, m := range envMappings {
		if v := strings.TrimSpace(getenv(m.key)); v != "" {
			*m.dst = v
			switch m.key {
			case "WAYGATE_AGENT_CORE_TYPE":
				explicit.coreType = true
			case "WAYGATE_AGENT_XRAY_CONFIG":
				explicit.xrayConfig = true
			case "WAYGATE_AGENT_HAPROXY_CONFIG_PATH":
				explicit.haproxyConf = true
			case "WAYGATE_AGENT_SINGBOX_CONFIG":
				explicit.singboxConf = true
			}
		}
	}
	if v := strings.TrimSpace(getenv("WAYGATE_AGENT_KEEP_CORE_ON_EXIT")); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("WAYGATE_AGENT_KEEP_CORE_ON_EXIT must be a valid boolean")
		}
		cfg.KeepCoreOnExit = parsed
	}
	if v := strings.TrimSpace(getenv("WAYGATE_AGENT_TUNNEL_KEEPALIVE_SEC")); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil {
			return errors.New("WAYGATE_AGENT_TUNNEL_KEEPALIVE_SEC must be a valid integer")
		}
		cfg.TunnelKeepaliveSec = parsed
	}
	return applyMirrorCacheEnv(cfg, getenv)
}

func applyMirrorCacheEnv(cfg *AgentConfig, getenv func(string) string) error {
	if v := strings.TrimSpace(getenv("WAYGATE_AGENT_MIRROR_CACHE_ENABLED")); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("WAYGATE_AGENT_MIRROR_CACHE_ENABLED must be a valid boolean")
		}
		cfg.MirrorCacheEnabled = parsed
	}
	intMappings := []struct {
		key string
		dst *int
	}{
		{"WAYGATE_AGENT_MIRROR_CACHE_STALE_TTL_SEC", &cfg.MirrorCacheStaleTTLSec},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_ENTRIES", &cfg.MirrorCacheMaxEntries},
		{"WAYGATE_AGENT_MIRROR_CACHE_MAX_BYTES", &cfg.MirrorCacheMaxBytes},
	}
	for _, m := range intMappings {
		if v := strings.TrimSpace(getenv(m.key)); v != "" {
			parsed, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s must be a valid integer", m.key)
			}
			*m.dst = parsed
		}
	}
	return nil
}

func applyServeFlags(cfg *AgentConfig, vals AgentConfig, setFlags map[string]bool, explicit *explicitConfigFields) {
	flagMappings := []struct {
		name string
		dst  *string
		val  string
	}{
		{"mode", &cfg.Mode, vals.Mode},
		{"control-plane", &cfg.ControlPlaneAddr, vals.ControlPlaneAddr},
		{"listen", &cfg.ListenAddr, vals.ListenAddr},
		{"role", &cfg.Role, vals.Role},
		{"core-type", &cfg.CoreType, vals.CoreType},
		{"data-dir", &cfg.DataDir, vals.DataDir},
		{"state-path", &cfg.StatePath, vals.StatePath},
		{"cores-dir", &cfg.CoresDir, vals.CoresDir},
		{"runtime-dir", &cfg.RuntimeDir, vals.RuntimeDir},
		{"logs-dir", &cfg.LogsDir, vals.LogsDir},
		{"tls-certs-dir", &cfg.TLSCertsDir, vals.TLSCertsDir},
		{"ca-cert", &cfg.CACertPath, vals.CACertPath},
		{"cert", &cfg.ServerCertPath, vals.ServerCertPath},
		{"key", &cfg.ServerKeyPath, vals.ServerKeyPath},
		{"allowed-client-cn", &cfg.AllowedClientCN, vals.AllowedClientCN},
		{"xray-config", &cfg.XrayConfigPath, vals.XrayConfigPath},
		{"xray-last-good", &cfg.XrayLastGoodPath, vals.XrayLastGoodPath},
		{"xray-bin", &cfg.XrayBin, vals.XrayBin},
		{"xray-grpc-addr", &cfg.XrayGRPCAddr, vals.XrayGRPCAddr},
		{"haproxy-bin", &cfg.HAProxyBin, vals.HAProxyBin},
		{"haproxy-config-path", &cfg.HAProxyConfigPath, vals.HAProxyConfigPath},
		{"singbox-bin", &cfg.SingboxBin, vals.SingboxBin},
		{"singbox-config", &cfg.SingboxConfigPath, vals.SingboxConfigPath},
		{"singbox-last-good", &cfg.SingboxLastGoodPath, vals.SingboxLastGoodPath},
		{"proc-root", &cfg.ProcRoot, vals.ProcRoot},
		{"disk-path", &cfg.DiskPath, vals.DiskPath},
		{"probe-default-url", &cfg.ProbeDefaultURL, vals.ProbeDefaultURL},
	}
	for _, m := range flagMappings {
		if setFlags[m.name] {
			*m.dst = m.val
			switch m.name {
			case "core-type":
				explicit.coreType = true
			case "xray-config":
				explicit.xrayConfig = true
			case "haproxy-config-path":
				explicit.haproxyConf = true
			case "singbox-config":
				explicit.singboxConf = true
			}
		}
	}
	if setFlags["keep-core-on-exit"] {
		cfg.KeepCoreOnExit = vals.KeepCoreOnExit
	}
	if setFlags["tunnel-keepalive-sec"] {
		cfg.TunnelKeepaliveSec = vals.TunnelKeepaliveSec
	}
	applyMirrorCacheFlags(cfg, vals, setFlags)
}

func applyMirrorCacheFlags(cfg *AgentConfig, vals AgentConfig, setFlags map[string]bool) {
	if setFlags["mirror-cache-enabled"] {
		cfg.MirrorCacheEnabled = vals.MirrorCacheEnabled
	}
	if setFlags["mirror-cache-stale-ttl-sec"] {
		cfg.MirrorCacheStaleTTLSec = vals.MirrorCacheStaleTTLSec
	}
	if setFlags["mirror-cache-max-entries"] {
		cfg.MirrorCacheMaxEntries = vals.MirrorCacheMaxEntries
	}
	if setFlags["mirror-cache-max-bytes"] {
		cfg.MirrorCacheMaxBytes = vals.MirrorCacheMaxBytes
	}
}

func loadConfigFile(path string, dst *AgentConfig, explicit *explicitConfigFields) error {
	data, err := agent.ReadRegularFileNoSymlink(path, maxConfigFileBytes)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	var parsed AgentConfig
	if err := proto.DecodeStrict(bytes.NewReader(data), &parsed, maxConfigFileBytes); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}
	var present map[string]json.RawMessage
	if err := json.Unmarshal(data, &present); err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}
	if strings.TrimSpace(parsed.CoreType) != "" {
		explicit.coreType = true
	}
	if strings.TrimSpace(parsed.XrayConfigPath) != "" {
		explicit.xrayConfig = true
	}
	if strings.TrimSpace(parsed.HAProxyConfigPath) != "" {
		explicit.haproxyConf = true
	}
	if strings.TrimSpace(parsed.SingboxConfigPath) != "" {
		explicit.singboxConf = true
	}
	mergeConfig(dst, parsed, present)
	return nil
}

func hasNonNullJSONField(present map[string]json.RawMessage, key string) bool {
	if raw, ok := present[key]; ok {
		return isNonNullJSONRaw(raw)
	}
	for k, raw := range present {
		if strings.EqualFold(k, key) {
			return isNonNullJSONRaw(raw)
		}
	}
	return false
}

func isNonNullJSONRaw(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func mergeConfig(dst *AgentConfig, src AgentConfig, present map[string]json.RawMessage) {
	fields := []struct {
		dst *string
		src string
	}{
		{&dst.Mode, src.Mode},
		{&dst.ControlPlaneAddr, src.ControlPlaneAddr},
		{&dst.ListenAddr, src.ListenAddr},
		{&dst.Role, src.Role},
		{&dst.CoreType, src.CoreType},
		{&dst.DataDir, src.DataDir},
		{&dst.StatePath, src.StatePath},
		{&dst.CoresDir, src.CoresDir},
		{&dst.RuntimeDir, src.RuntimeDir},
		{&dst.LogsDir, src.LogsDir},
		{&dst.TLSCertsDir, src.TLSCertsDir},
		{&dst.CACertPath, src.CACertPath},
		{&dst.ServerCertPath, src.ServerCertPath},
		{&dst.ServerKeyPath, src.ServerKeyPath},
		{&dst.AllowedClientCN, src.AllowedClientCN},
		{&dst.XrayConfigPath, src.XrayConfigPath},
		{&dst.XrayLastGoodPath, src.XrayLastGoodPath},
		{&dst.XrayBin, src.XrayBin},
		{&dst.XrayGRPCAddr, src.XrayGRPCAddr},
		{&dst.HAProxyBin, src.HAProxyBin},
		{&dst.HAProxyConfigPath, src.HAProxyConfigPath},
		{&dst.SingboxBin, src.SingboxBin},
		{&dst.SingboxConfigPath, src.SingboxConfigPath},
		{&dst.SingboxLastGoodPath, src.SingboxLastGoodPath},
		{&dst.ProcRoot, src.ProcRoot},
		{&dst.DiskPath, src.DiskPath},
		{&dst.ProbeDefaultURL, src.ProbeDefaultURL},
	}
	for _, f := range fields {
		if f.src != "" {
			*f.dst = f.src
		}
	}
	if hasNonNullJSONField(present, "keep_core_on_exit") {
		dst.KeepCoreOnExit = src.KeepCoreOnExit
	}
	if src.TunnelKeepaliveSec != 0 {
		dst.TunnelKeepaliveSec = src.TunnelKeepaliveSec
	}
	mergeMirrorCacheConfig(dst, src, present)
}

func mergeMirrorCacheConfig(dst *AgentConfig, src AgentConfig, present map[string]json.RawMessage) {
	if hasNonNullJSONField(present, "mirror_cache_enabled") {
		dst.MirrorCacheEnabled = src.MirrorCacheEnabled
	}
	if hasNonNullJSONField(present, "mirror_cache_stale_ttl_sec") {
		dst.MirrorCacheStaleTTLSec = src.MirrorCacheStaleTTLSec
	}
	if hasNonNullJSONField(present, "mirror_cache_max_entries") {
		dst.MirrorCacheMaxEntries = src.MirrorCacheMaxEntries
	}
	if hasNonNullJSONField(present, "mirror_cache_max_bytes") {
		dst.MirrorCacheMaxBytes = src.MirrorCacheMaxBytes
	}
}

func validateAgentConfig(cfg *AgentConfig) error {
	if err := validateAgentTransportConfig(cfg); err != nil {
		return err
	}
	if cfg.TLSCertsDir != "" {
		cleanDir, terr := proto.ValidateTLSCertsDir(cfg.TLSCertsDir)
		if terr != nil {
			return terr
		}
		cfg.TLSCertsDir = cleanDir
	} else {
		cfg.TLSCertsDir = proto.DefaultTLSCertsDir
	}
	if strings.TrimSpace(cfg.CACertPath) == "" || strings.TrimSpace(cfg.ServerCertPath) == "" || strings.TrimSpace(cfg.ServerKeyPath) == "" {
		return errors.New("ca_cert_path, server_cert_path, and server_key_path are required")
	}
	if strings.ToLower(strings.TrimSpace(cfg.Role)) != "node" {
		return errors.New("role must be node")
	}

	coreType, err := agent.NormalizeCoreType(cfg.CoreType)
	if err != nil {
		return errors.New("core_type must be none, xray, haproxy, or singbox")
	}
	if err := agent.ValidateLoopbackAddr(cfg.XrayGRPCAddr); err != nil {
		return err
	}
	if _, err := agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		XrayBin:  cfg.XrayBin,
		CoresDir: cfg.CoresDir,
	}); err != nil {
		return err
	}
	if _, err := agent.NewExecHAProxyRunner(agent.ExecHAProxyRunnerConfig{
		HAProxyBin: cfg.HAProxyBin,
	}); err != nil {
		return err
	}
	if _, err := agent.NewExecSingboxRunner(agent.ExecSingboxRunnerConfig{
		SingboxBin: cfg.SingboxBin,
		CoresDir:   cfg.CoresDir,
	}); err != nil {
		return err
	}
	if err := validateAgentCoreConfigPath(cfg, coreType); err != nil {
		return err
	}
	if err := validateAgentMirrorCacheConfig(cfg); err != nil {
		return err
	}
	cfg.CoreType = coreType
	return nil
}

func validateAgentMirrorCacheConfig(cfg *AgentConfig) error {
	minTTLSec := int(agent.MinMirrorCacheStaleTTL / time.Second)
	maxTTLSec := int(agent.MaxMirrorCacheStaleTTL / time.Second)
	minBytes := int(agent.MinMirrorCacheMaxBytes)
	maxBytes := int(agent.MaxMirrorCacheMaxBytes)

	if !cfg.MirrorCacheEnabled {
		if cfg.MirrorCacheStaleTTLSec < 0 || cfg.MirrorCacheStaleTTLSec > maxTTLSec {
			return fmt.Errorf("mirror_cache_stale_ttl_sec must be between 0 and %d when mirror cache is disabled", maxTTLSec)
		}
		if cfg.MirrorCacheMaxEntries < 0 || cfg.MirrorCacheMaxEntries > agent.MaxMirrorCacheMaxEntries {
			return fmt.Errorf("mirror_cache_max_entries must be between 0 and %d when mirror cache is disabled", agent.MaxMirrorCacheMaxEntries)
		}
		if cfg.MirrorCacheMaxBytes < 0 || cfg.MirrorCacheMaxBytes > maxBytes {
			return fmt.Errorf("mirror_cache_max_bytes must be between 0 and %d when mirror cache is disabled", maxBytes)
		}
		return nil
	}
	if cfg.MirrorCacheStaleTTLSec < minTTLSec || cfg.MirrorCacheStaleTTLSec > maxTTLSec {
		return fmt.Errorf("mirror_cache_stale_ttl_sec must be between %d and %d", minTTLSec, maxTTLSec)
	}
	if cfg.MirrorCacheMaxEntries < 1 || cfg.MirrorCacheMaxEntries > agent.MaxMirrorCacheMaxEntries {
		return fmt.Errorf("mirror_cache_max_entries must be between 1 and %d", agent.MaxMirrorCacheMaxEntries)
	}
	if cfg.MirrorCacheMaxBytes < minBytes || cfg.MirrorCacheMaxBytes > maxBytes {
		return fmt.Errorf("mirror_cache_max_bytes must be between %d and %d", minBytes, maxBytes)
	}
	return nil
}

func validateAgentTransportConfig(cfg *AgentConfig) error {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = agentModeListen
	}
	if mode != agentModeListen && mode != agentModeReverse {
		return errors.New("mode must be listen or reverse")
	}
	cfg.Mode = mode
	if mode == agentModeListen {
		return agent.ValidateListenAddr(cfg.ListenAddr)
	}
	if _, err := tunnel.ParseServerEndpoint(cfg.ControlPlaneAddr); err != nil {
		return fmt.Errorf("control_plane_addr: %w", err)
	}
	if cfg.TunnelKeepaliveSec < 0 || (cfg.TunnelKeepaliveSec > 0 && (cfg.TunnelKeepaliveSec < 5 || cfg.TunnelKeepaliveSec > 120)) {
		return errors.New("tunnel_keepalive_sec must be between 5 and 120")
	}
	return nil
}

func validateAgentCoreConfigPath(cfg *AgentConfig, coreType string) error {
	switch coreType {
	case agent.CoreTypeXray:
		if strings.TrimSpace(cfg.XrayConfigPath) == "" {
			return errors.New("xray_config_path is required")
		}
	case agent.CoreTypeHAProxy:
		if strings.TrimSpace(cfg.HAProxyConfigPath) == "" {
			return errors.New("haproxy_config_path is required")
		}
	case agent.CoreTypeSingbox:
		if strings.TrimSpace(cfg.SingboxConfigPath) == "" {
			return errors.New("singbox_config_path is required")
		}
	}
	return nil
}

func buildSupervisedRunners(cfg AgentConfig, sup *agent.ProcessSupervisor) (*agent.ExecXrayRunner, *agent.ExecHAProxyRunner, *agent.ExecSingboxRunner, error) {
	xrayRunner, err := agent.NewExecXrayRunner(agent.ExecXrayRunnerConfig{
		XrayBin:    cfg.XrayBin,
		CoresDir:   cfg.CoresDir,
		ConfigPath: cfg.XrayConfigPath,
		WorkDir:    filepath.Join(cfg.RuntimeDir, agent.CoreTypeXray),
		Supervisor: sup,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	hpRunner, err := agent.NewExecHAProxyRunner(agent.ExecHAProxyRunnerConfig{
		HAProxyBin: cfg.HAProxyBin,
		ConfigPath: cfg.HAProxyConfigPath,
		WorkDir:    filepath.Join(cfg.RuntimeDir, agent.CoreTypeHAProxy),
		Supervisor: sup,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	sbRunner, err := agent.NewExecSingboxRunner(agent.ExecSingboxRunnerConfig{
		SingboxBin: cfg.SingboxBin,
		CoresDir:   cfg.CoresDir,
		ConfigPath: cfg.SingboxConfigPath,
		WorkDir:    filepath.Join(cfg.RuntimeDir, agent.CoreTypeSingbox),
		Supervisor: sup,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return xrayRunner, hpRunner, sbRunner, nil
}

func buildCoreRuntime(cfg AgentConfig, errLog *log.Logger) (*agent.CoreController, *agent.CoreInstaller, *agent.ProcessSupervisor, error) {
	sup, err := agent.NewProcessSupervisor(agent.ProcessSupervisorConfig{
		RuntimeDir:     cfg.RuntimeDir,
		LogsDir:        cfg.LogsDir,
		ProcRoot:       cfg.ProcRoot,
		KeepCoreOnExit: cfg.KeepCoreOnExit,
		ErrorLog:       errLog,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	xrayRunner, hpRunner, sbRunner, err := buildSupervisedRunners(cfg, sup)
	if err != nil {
		_ = sup.Close()
		return nil, nil, nil, err
	}
	tempBaseDir := filepath.Join(cfg.RuntimeDir, "tmp")

	coreCtrl, err := agent.NewCoreController(agent.CoreControllerConfig{
		InitialCoreType:     cfg.CoreType,
		StatePath:           cfg.StatePath,
		CoresDir:            cfg.CoresDir,
		Supervisor:          sup,
		ErrorLog:            errLog,
		XrayRunner:          xrayRunner,
		XrayBin:             cfg.XrayBin,
		XrayConfigPath:      cfg.XrayConfigPath,
		XrayLastGoodPath:    cfg.XrayLastGoodPath,
		XrayTempBaseDir:     tempBaseDir,
		XrayGRPCAddr:        cfg.XrayGRPCAddr,
		HAProxyRunner:       hpRunner,
		HAProxyBin:          cfg.HAProxyBin,
		HAProxyConfigPath:   cfg.HAProxyConfigPath,
		HAProxyTempBaseDir:  tempBaseDir,
		SingboxRunner:       sbRunner,
		SingboxBin:          cfg.SingboxBin,
		SingboxConfigPath:   cfg.SingboxConfigPath,
		SingboxLastGoodPath: cfg.SingboxLastGoodPath,
		SingboxTempBaseDir:  tempBaseDir,
	})
	if err != nil {
		_ = sup.Close()
		return nil, nil, nil, err
	}

	coreInstaller, err := agent.NewCoreInstaller(agent.CoreInstallerConfig{
		CoresDir:          cfg.CoresDir,
		XrayConfigPath:    cfg.XrayConfigPath,
		SingboxConfigPath: cfg.SingboxConfigPath,
		SwapHooks:         coreCtrl,
		ErrorLog:          errLog,
	})
	if err != nil {
		_ = coreCtrl.Close()
		_ = sup.Close()
		return nil, nil, nil, err
	}
	return coreCtrl, coreInstaller, sup, nil
}

func buildServerFromConfig(cfg AgentConfig, errLog *log.Logger, requestRestart func()) (*agent.Server, *agent.CoreController, *pki.ServerTLSReloader, io.Closer, error) {
	reloader, err := pki.NewServerTLSReloader(
		cfg.CACertPath,
		cfg.ServerCertPath,
		cfg.ServerKeyPath,
		cfg.AllowedClientCN,
	)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("load mTLS certificates: %w", err)
	}
	coreCtrl, coreInstaller, sup, err := buildCoreRuntime(cfg, errLog)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	cleanup := multiCloser{coreInstaller, coreCtrl, sup}
	srv, acmeSrv, err := buildDirectAgentServer(cfg, reloader, coreCtrl, coreInstaller, errLog, requestRestart)
	if err != nil {
		_ = cleanup.Close()
		return nil, nil, nil, nil, err
	}
	return srv, coreCtrl, reloader, multiCloser{coreInstaller, coreCtrl, sup, acmeChallengeCloser{acmeSrv}}, nil
}

func buildDirectAgentServer(
	cfg AgentConfig,
	reloader *pki.ServerTLSReloader,
	coreCtrl *agent.CoreController,
	coreInstaller *agent.CoreInstaller,
	errLog *log.Logger,
	requestRestart func(),
) (*agent.Server, *agent.MirrorServer, error) {
	probeLauncher := &agent.ExecProbeLauncher{XrayBin: cfg.XrayBin, CoresDir: cfg.CoresDir}
	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        probeLauncher,
		DefaultProbeURL: cfg.ProbeDefaultURL,
	})
	if err != nil {
		return nil, nil, err
	}
	tlsCertStore, err := agent.NewTLSCertStore(agent.TLSCertStoreConfig{CertsDir: cfg.TLSCertsDir})
	if err != nil {
		return nil, nil, err
	}
	selfUpdater, err := newAgentSelfUpdater()
	if err != nil {
		return nil, nil, err
	}
	acmeChallengeSrv := agent.NewMirrorServer(agent.MirrorServerConfig{
		ListenHost: cfg.MirrorListenHost,
		ErrorLog:   errLog,
	})
	srv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:    cfg.ListenAddr,
		Role:          cfg.Role,
		AgentVersion:  version.Version,
		TLSConfig:     reloader.TLSConfig(),
		CoreManager:   coreCtrl,
		CoreInstaller: coreInstaller,
		SysMetrics:    agent.NewSysMetricsCollector(agent.SysMetricsConfig{ProcRoot: cfg.ProcRoot, DiskPath: cfg.DiskPath}),
		Prober:        prober,
		TransitProber: agent.NewTransitProber(agent.TransitProberConfig{Launcher: probeLauncher}),
		CertExpiryFn: func() *float64 {
			days := reloader.MinExpiryDays(time.Now().UTC())
			return &days
		},
		ErrorLog:       errLog,
		TLSCertStore:   tlsCertStore,
		TLSCertsDir:    cfg.TLSCertsDir,
		ACMEChallenge:  acmeChallengeSrv,
		SelfUpdater:    selfUpdater,
		KeepCoreOnExit: cfg.KeepCoreOnExit,
		RequestRestart: requestRestart,
	})
	if err != nil {
		closeACMEChallengeServer(acmeChallengeSrv)
		return nil, nil, err
	}
	return srv, acmeChallengeSrv, nil
}

type multiCloser []io.Closer

func (mc multiCloser) Close() error {
	var firstErr error
	for _, c := range mc {
		if c == nil {
			continue
		}
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

type acmeChallengeCloser struct {
	srv *agent.MirrorServer
}

func (a acmeChallengeCloser) Close() error {
	closeACMEChallengeServer(a.srv)
	return nil
}

func closeACMEChallengeServer(srv *agent.MirrorServer) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Close(ctx)
}

func runServe(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	cfg, err := parseServeConfig(args, getenv, stderr)
	if err != nil {
		return err
	}
	errLog := log.New(stderr, "waygate-agent: ", log.LstdFlags|log.LUTC)
	if cfg.Mode == agentModeReverse {
		return runReverseServe(ctx, cfg, errLog, stderr)
	}
	serveCtx, cancelServe, restartRequested, requestRestart := newServeRestartContext(ctx)
	defer cancelServe()
	srv, coreCtrl, reloader, closer, err := buildServerFromConfig(cfg, errLog, requestRestart)
	if err != nil {
		return err
	}
	defer func() {
		_ = closer.Close()
	}()
	coreCtrl.StartRuntime(serveCtx)

	sighupCh := make(chan os.Signal, 1)
	signal.Notify(sighupCh, syscall.SIGHUP)
	sighupDone := make(chan struct{})
	reloadCtx, cancelReload := context.WithCancel(serveCtx)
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

	err = srv.ListenAndServe(serveCtx)
	if restartRequested.Load() {
		return errSelfUpdateRestart
	}
	return err
}
