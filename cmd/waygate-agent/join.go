package main

import (
	"bufio"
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
	"os/user"
	"path/filepath"
	"strconv"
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

	defaultJoinConfigDir          = "/etc/waygate-agent"
	defaultJoinDataDir            = "/var/lib/waygate-agent"
	defaultJoinTunnelKeepaliveSec = 20
	maxJoinTokenFileBytes         = 4 << 10 // 4 KiB
	defaultAgentServiceUser       = "waygate-agent"
)

type joinFlags struct {
	serverURL  string
	token      string
	tokenFile  string
	tokenStdin bool
	caSHA256   string
	nodeName   string
	configDir  string
	dataDir    string
	pkiDir     string
	configOut  string
	serve      bool
}

type joinDeps struct {
	stdin       io.Reader
	geteuid     func() int
	lookupOwner func(username string) (uid, gid int, err error)
	lchown      func(path string, uid, gid int) error
}

func defaultJoinDeps(geteuid func() int) joinDeps {
	return joinDeps{
		stdin:       os.Stdin,
		geteuid:     geteuid,
		lookupOwner: lookupSystemUserUIDGID,
		lchown:      os.Lchown,
	}
}

func lookupSystemUserUIDGID(username string) (int, int, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

func runJoin(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	return runJoinWithEUID(ctx, args, getenv, os.Geteuid, stdout, stderr)
}

func runJoinWithEUID(ctx context.Context, args []string, getenv func(string) string, geteuid func() int, stdout, stderr io.Writer) error {
	return runJoinWithDeps(ctx, args, getenv, defaultJoinDeps(geteuid), stdout, stderr)
}

func runJoinWithDeps(ctx context.Context, args []string, getenv func(string) string, deps joinDeps, stdout, stderr io.Writer) error {
	jf, err := parseJoinFlagsWithStdin(args, getenv, deps.stdin, stderr)
	if err != nil {
		return err
	}
	if err := preflightJoinOutputPaths(jf); err != nil {
		return err
	}
	if jf.nodeName == "" {
		if h, herr := os.Hostname(); herr == nil {
			jf.nodeName = strings.TrimSpace(h)
		}
	}

	detectedIPs := agent.DetectHostPublicIPs()
	res, err := tunnel.Enroll(ctx, tunnel.EnrollClientConfig{
		ServerAddr:   jf.serverURL,
		Token:        jf.token,
		CASHA256:     jf.caSHA256,
		NodeName:     jf.nodeName,
		AgentVersion: version.Version,
		DetectedIPv4: detectedIPs.IPv4,
		DetectedIPv6: detectedIPs.IPv6,
	})
	if err != nil {
		return err
	}
	defer crypto.SecureZero(res.NodeKeyPEM)

	cfgPath, pkiDir, err := persistJoinedAgentFiles(jf, res)
	if err != nil {
		return err
	}

	euid := -1
	if deps.geteuid != nil {
		euid = deps.geteuid()
	}
	autoChowned := false
	if euid == 0 {
		chowned, chownErr := autoChownJoinedFiles(resolveJoinOutputPaths(jf), deps)
		if chownErr != nil {
			return chownErr
		}
		autoChowned = chowned
	}

	_, _ = fmt.Fprintf(stdout, "enrolled node %q (id=%d, agent_id=%s)\nconfig written to %s\npki written to %s\n",
		res.NodeName, res.NodeID, res.AgentID, cfgPath, pkiDir)
	if autoChowned {
		_, _ = fmt.Fprintf(stdout, "ownership set to %s:%s\n", defaultAgentServiceUser, defaultAgentServiceUser)
	}

	if jf.serve {
		return runServe(ctx, []string{"--config", cfgPath}, getenv, stderr)
	}
	writeJoinNextStepsWithChownAndPKI(stdout, cfgPath, jf.configDir, pkiDir, euid, autoChowned)
	return nil
}

func parseJoinFlags(args []string, getenv func(string) string, stderr io.Writer) (joinFlags, error) {
	return parseJoinFlagsWithStdin(args, getenv, os.Stdin, stderr)
}

func parseJoinFlagsWithStdin(args []string, getenv func(string) string, stdin io.Reader, stderr io.Writer) (joinFlags, error) {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var jf joinFlags
	fs.StringVar(&jf.serverURL, "server", "", "Control-plane tunnel URL (e.g. tls://tunnel.example.com:9443 or wss://tunnel.example.com/agent/tunnel)")
	fs.StringVar(&jf.token, "token", "", "One-time join token (prefer --token-stdin, --token-file, or WAYGATE_JOIN_TOKEN env)")
	fs.StringVar(&jf.tokenFile, "token-file", "", "Path to regular secret file containing one-time join token (mode <= 0600, symlinks refused)")
	fs.BoolVar(&jf.tokenStdin, "token-stdin", false, "Read one-time join token from stdin (single line, avoids process argv/env exposure)")
	fs.StringVar(&jf.caSHA256, "ca-sha256", "", "Expected SHA-256 hex fingerprint of waygated internal CA")
	fs.StringVar(&jf.nodeName, "name", "", "Optional node name (defaults to host name unless fixed by token)")
	fs.StringVar(&jf.configDir, "config-dir", defaultJoinConfigDir, "Directory for generated agent.json (0700)")
	fs.StringVar(&jf.dataDir, "data-dir", defaultJoinDataDir, "Self-contained directory for runtime state (pki/, state.json, cores/, runtime/, logs/, tls-certs/, mirrors/)")
	fs.StringVar(&jf.pkiDir, "pki-dir", "", "Directory for node mTLS PKI files (defaults to <data-dir>/pki when --config-dir is /etc/waygate-agent, else <config-dir>/pki)")
	fs.StringVar(&jf.configOut, "config-out", "", "Output path for generated agent JSON config (default <config-dir>/agent.json)")
	fs.BoolVar(&jf.serve, "serve", false, "Immediately start waygate-agent reverse tunnel after joining")

	if err := fs.Parse(args); err != nil {
		return joinFlags{}, err
	}
	if fs.NArg() > 0 {
		return joinFlags{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	jf.serverURL = strings.TrimSpace(jf.serverURL)
	jf.token = strings.TrimSpace(jf.token)
	jf.tokenFile = strings.TrimSpace(jf.tokenFile)
	jf.caSHA256 = strings.TrimSpace(jf.caSHA256)
	jf.nodeName = strings.TrimSpace(jf.nodeName)
	jf.configDir = strings.TrimSpace(jf.configDir)
	jf.dataDir = strings.TrimSpace(jf.dataDir)
	jf.pkiDir = strings.TrimSpace(jf.pkiDir)
	jf.configOut = strings.TrimSpace(jf.configOut)

	if jf.serverURL == "" {
		return joinFlags{}, errors.New("--server is required")
	}
	tok, err := resolveJoinTokenWithStdin(jf.token, jf.tokenFile, jf.tokenStdin, stdin, getenv)
	if err != nil {
		return joinFlags{}, err
	}
	jf.token = tok
	if jf.caSHA256 == "" {
		return joinFlags{}, errors.New("--ca-sha256 is required")
	}
	if err := resolveJoinPaths(&jf, setFlags); err != nil {
		return joinFlags{}, err
	}
	return jf, nil
}

func resolveJoinTokenWithStdin(token, tokenFile string, tokenStdin bool, stdin io.Reader, getenv func(string) string) (string, error) {
	if countJoinTokenSources(token, tokenFile, tokenStdin) > 1 {
		return "", errors.New("--token, --token-file, and --token-stdin are mutually exclusive")
	}
	if tokenStdin {
		return readJoinTokenFromStdin(stdin)
	}
	if tokenFile != "" {
		return readJoinTokenFromFile(tokenFile)
	}
	if token == "" && getenv != nil {
		token = strings.TrimSpace(getenv("WAYGATE_JOIN_TOKEN"))
	}
	if token == "" {
		return "", errors.New("--token-stdin, --token-file, WAYGATE_JOIN_TOKEN, or --token is required")
	}
	return token, nil
}

func countJoinTokenSources(token, tokenFile string, tokenStdin bool) int {
	n := 0
	if token != "" {
		n++
	}
	if tokenFile != "" {
		n++
	}
	if tokenStdin {
		n++
	}
	return n
}

func readJoinTokenFromStdin(stdin io.Reader) (string, error) {
	if stdin == nil {
		return "", errors.New("--token-stdin requested but stdin is unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(bufio.NewReader(stdin), maxJoinTokenFileBytes+1))
	if err != nil {
		return "", fmt.Errorf("read --token-stdin: %w", err)
	}
	defer crypto.SecureZero(raw)
	if len(raw) > maxJoinTokenFileBytes {
		return "", errors.New("--token-stdin exceeds maximum token size")
	}
	return validateSingleLineJoinToken(string(raw), "--token-stdin")
}

func readJoinTokenFromFile(tokenFile string) (string, error) {
	raw, err := agent.ReadSecretFileNoSymlink(tokenFile, maxJoinTokenFileBytes)
	if err != nil {
		return "", fmt.Errorf("read --token-file: %w", err)
	}
	tok, err := validateSingleLineJoinToken(string(raw), "--token-file")
	crypto.SecureZero(raw)
	return tok, err
}

func validateSingleLineJoinToken(raw, flagName string) (string, error) {
	tok := strings.TrimSpace(raw)
	if tok == "" {
		return "", fmt.Errorf("%s is empty", flagName)
	}
	if strings.ContainsAny(tok, "\r\n") {
		return "", fmt.Errorf("%s must contain a single-line token", flagName)
	}
	return tok, nil
}

func resolveJoinPaths(jf *joinFlags, setFlags map[string]bool) error {
	if jf.configDir == "" {
		return errors.New("--config-dir must not be empty")
	}
	if jf.dataDir == "" {
		return errors.New("--data-dir must not be empty")
	}
	absDataDir, err := filepath.Abs(jf.dataDir)
	if err != nil {
		return fmt.Errorf("resolve --data-dir: %w", err)
	}
	jf.dataDir = absDataDir
	// Preserve isolated single-directory behavior when a caller passes only a
	// custom --data-dir (without explicitly setting --config-dir or --config-out).
	if !setFlags["config-dir"] && !setFlags["config-out"] && setFlags["data-dir"] && jf.dataDir != defaultJoinDataDir {
		jf.configDir = jf.dataDir
	} else {
		absConfigDir, err := filepath.Abs(jf.configDir)
		if err != nil {
			return fmt.Errorf("resolve --config-dir: %w", err)
		}
		jf.configDir = absConfigDir
	}
	if jf.pkiDir != "" {
		absPKIDir, err := filepath.Abs(jf.pkiDir)
		if err != nil {
			return fmt.Errorf("resolve --pki-dir: %w", err)
		}
		jf.pkiDir = absPKIDir
	}
	if jf.configOut != "" {
		absConfigOut, err := filepath.Abs(jf.configOut)
		if err != nil {
			return fmt.Errorf("resolve --config-out: %w", err)
		}
		jf.configOut = absConfigOut
	}
	return nil
}

func lookupOptionalOwner(fn func(string) (int, int, error), name string) (int, int, bool) {
	if fn == nil {
		return 0, 0, false
	}
	uid, gid, err := fn(name)
	if err != nil {
		return 0, 0, false
	}
	return uid, gid, true
}

func autoChownJoinedFiles(paths joinOutputPaths, deps joinDeps) (bool, error) {
	if deps.lchown == nil {
		return false, nil
	}
	uid, gid, ok := lookupOptionalOwner(deps.lookupOwner, defaultAgentServiceUser)
	if !ok {
		// Service user does not exist yet on this host; fall back to printing manual chown guidance.
		return false, nil
	}
	targets := []string{
		paths.configDir,
		paths.pkiDir,
		paths.caPath,
		paths.keyPath,
		paths.certPath,
		paths.cfgPath,
	}
	if isPathWithinDir(paths.dataDir, paths.pkiDir) {
		targets = append([]string{paths.dataDir}, targets...)
	}
	seen := make(map[string]struct{}, len(targets))
	for _, p := range targets {
		clean := filepath.Clean(p)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		fi, statErr := os.Lstat(clean)
		if statErr != nil {
			return false, fmt.Errorf("stat joined path %s before chown: %w", clean, statErr)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("refusing to chown symlink %s", clean)
		}
		if chownErr := deps.lchown(clean, uid, gid); chownErr != nil {
			return false, fmt.Errorf("chown %s to %s: %w", clean, defaultAgentServiceUser, chownErr)
		}
	}
	return true, nil
}

func writeJoinNextSteps(stdout io.Writer, cfgPath, configDir string, euid int) {
	writeJoinNextStepsWithChownAndPKI(stdout, cfgPath, configDir, filepath.Join(configDir, "pki"), euid, false)
}

func writeJoinNextStepsWithChownAndPKI(stdout io.Writer, cfgPath, configDir, pkiDir string, euid int, autoChowned bool) {
	if euid == 0 && !autoChowned {
		_, _ = fmt.Fprintf(stdout, "warning: join ran as root; ensure non-root ownership before starting waygate-agent.service:\n  chown -R waygate-agent:waygate-agent %s\n", configDir)
		if pkiDir != "" && !isPathWithinDir(configDir, pkiDir) {
			_, _ = fmt.Fprintf(stdout, "  chown -R waygate-agent:waygate-agent %s\n", pkiDir)
		}
		if filepath.Dir(cfgPath) != configDir {
			_, _ = fmt.Fprintf(stdout, "  chown waygate-agent:waygate-agent %s\n", cfgPath)
		}
	}
	if cfgPath == filepath.Join(defaultJoinConfigDir, "agent.json") {
		if euid == 0 {
			_, _ = fmt.Fprintln(stdout, "next steps:\n  systemctl enable --now waygate-agent")
		} else {
			_, _ = fmt.Fprintln(stdout, "next steps:\n  sudo systemctl enable --now waygate-agent")
		}
		return
	}
	_, _ = fmt.Fprintf(stdout, "next steps:\n  waygate-agent serve --config %s\n", cfgPath)
}

type joinOutputPaths struct {
	configDir string
	dataDir   string
	pkiDir    string
	caPath    string
	keyPath   string
	certPath  string
	cfgPath   string
}

func isPathWithinDir(dir, target string) bool {
	if dir == "" || target == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolveJoinOutputPaths(jf joinFlags) joinOutputPaths {
	configDir := filepath.Clean(jf.configDir)
	dataDir := filepath.Clean(jf.dataDir)
	var pkiDir string
	switch {
	case strings.TrimSpace(jf.pkiDir) != "":
		pkiDir = filepath.Clean(jf.pkiDir)
	case configDir == defaultJoinConfigDir:
		// Keep /etc/waygate-agent strictly read-only under systemd ProtectSystem=strict
		// so automatic client certificate renewal writes inside the writable state dir.
		pkiDir = filepath.Join(dataDir, "pki")
	default:
		pkiDir = filepath.Join(configDir, "pki")
	}
	cfgPath := jf.configOut
	if cfgPath == "" {
		cfgPath = filepath.Join(configDir, "agent.json")
	}
	return joinOutputPaths{
		configDir: configDir,
		dataDir:   dataDir,
		pkiDir:    pkiDir,
		caPath:    filepath.Join(pkiDir, "ca.crt"),
		keyPath:   filepath.Join(pkiDir, "node.key"),
		certPath:  filepath.Join(pkiDir, "node.crt"),
		cfgPath:   filepath.Clean(cfgPath),
	}
}

type joinPreflightError struct {
	msg string
	err error
}

func (e *joinPreflightError) Error() string { return e.msg }
func (e *joinPreflightError) Unwrap() error { return e.err }

func preflightJoinOutputPaths(jf joinFlags) error {
	paths := resolveJoinOutputPaths(jf)
	if err := pki.CheckWritableDir(paths.configDir); err != nil {
		return formatJoinPreflightError(paths.configDir, err)
	}
	if err := pki.CheckWritableDir(paths.pkiDir); err != nil {
		return formatJoinPreflightError(paths.pkiDir, err)
	}
	for _, p := range []string{paths.caPath, paths.keyPath, paths.certPath} {
		if err := pki.CheckWritableSecretFile(p); err != nil {
			return formatJoinPreflightError(p, err)
		}
	}
	if cfgDir := filepath.Dir(paths.cfgPath); cfgDir != paths.configDir {
		if err := pki.CheckWritableDir(cfgDir); err != nil {
			return formatJoinPreflightError(cfgDir, err)
		}
	}
	if err := pki.CheckWritableSecretFile(paths.cfgPath); err != nil {
		return formatJoinPreflightError(paths.cfgPath, err)
	}
	return nil
}

func formatJoinPreflightError(target string, err error) error {
	switch {
	case errors.Is(err, os.ErrPermission):
		return &joinPreflightError{
			msg: fmt.Sprintf("cannot write %s before enroll (fix 0700 ownership or run as waygate-agent)", target),
			err: err,
		}
	case errors.Is(err, pki.ErrInsecurePermissions):
		// Keep Error() concise and free of "private key" so agent.SanitizeError
		// preserves the actionable hint on CLI stderr instead of redacting it.
		return &joinPreflightError{
			msg: fmt.Sprintf("insecure mode on %s before enroll (expected 0700)", target),
			err: err,
		}
	default:
		return fmt.Errorf("preflight %s failed before enroll: %w", target, err)
	}
}

func persistJoinedAgentFiles(jf joinFlags, res *tunnel.EnrollResult) (cfgPath, pkiDir string, err error) {
	paths := resolveJoinOutputPaths(jf)
	if err := pki.EnsureDir(paths.configDir); err != nil {
		return "", "", fmt.Errorf("prepare config dir: %w", err)
	}
	if isPathWithinDir(paths.dataDir, paths.pkiDir) {
		if err := pki.EnsureDir(paths.dataDir); err != nil {
			return "", "", fmt.Errorf("prepare data dir: %w", err)
		}
	}
	if err := pki.EnsureDir(paths.pkiDir); err != nil {
		return "", "", fmt.Errorf("prepare pki dir: %w", err)
	}

	if err := pki.WriteSecretFile(paths.caPath, res.CACertPEM); err != nil {
		return "", "", fmt.Errorf("write ca.crt: %w", err)
	}
	if err := pki.WriteSecretFile(paths.keyPath, res.NodeKeyPEM); err != nil {
		return "", "", fmt.Errorf("write node.key: %w", err)
	}
	if err := pki.WriteSecretFile(paths.certPath, res.NodeCertPEM); err != nil {
		return "", "", fmt.Errorf("write node.crt: %w", err)
	}

	runtimeDir := filepath.Join(paths.dataDir, "runtime")
	agentCfg := AgentConfig{
		Mode:                   agentModeReverse,
		ControlPlaneAddr:       jf.serverURL,
		TunnelKeepaliveSec:     defaultJoinTunnelKeepaliveSec,
		Role:                   "node",
		CoreType:               agent.CoreTypeNone,
		DataDir:                paths.dataDir,
		StatePath:              filepath.Join(paths.dataDir, "state.json"),
		CoresDir:               filepath.Join(paths.dataDir, "cores"),
		RuntimeDir:             runtimeDir,
		LogsDir:                filepath.Join(paths.dataDir, "logs"),
		TLSCertsDir:            filepath.Join(paths.dataDir, "tls-certs"),
		CACertPath:             paths.caPath,
		MirrorCacheEnabled:     true,
		MirrorCacheStaleTTLSec: int(agent.DefaultMirrorCacheStaleTTL / time.Second),
		MirrorCacheMaxEntries:  agent.DefaultMirrorCacheMaxEntries,
		MirrorCacheMaxBytes:    int(agent.DefaultMirrorCacheMaxBytes),
		ServerCertPath:         paths.certPath,
		ServerKeyPath:          paths.keyPath,
		XrayConfigPath:         filepath.Join(runtimeDir, agent.CoreTypeXray, "config.json"),
		XrayLastGoodPath:       filepath.Join(runtimeDir, agent.CoreTypeXray, "last-good.json"),
		XrayBin:                "xray",
		XrayGRPCAddr:           agent.DefaultXrayGRPCAddr,
		HAProxyBin:             "haproxy",
		HAProxyConfigPath:      filepath.Join(runtimeDir, agent.CoreTypeHAProxy, "haproxy.cfg"),
		SingboxBin:             "sing-box",
		SingboxConfigPath:      filepath.Join(runtimeDir, agent.CoreTypeSingbox, "config.json"),
		SingboxLastGoodPath:    filepath.Join(runtimeDir, agent.CoreTypeSingbox, "last-good.json"),
		ProcRoot:               "/proc",
		DiskPath:               "/",
		ProbeDefaultURL:        agent.DefaultProbeURL,
	}
	rawCfg, err := json.MarshalIndent(agentCfg, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("marshal agent config: %w", err)
	}
	rawCfg = append(rawCfg, '\n')
	if err := pki.WriteSecretFile(paths.cfgPath, rawCfg); err != nil {
		return "", "", fmt.Errorf("write agent config: %w", err)
	}
	return paths.cfgPath, paths.pkiDir, nil
}

func runReverseServe(ctx context.Context, cfg AgentConfig, errLog *log.Logger, stderr io.Writer) error {
	certPath := cfg.ServerCertPath
	keyPath := cfg.ServerKeyPath
	reloader, err := pki.NewClientTLSReloader(cfg.CACertPath, certPath, keyPath)
	if err != nil {
		return fmt.Errorf("load reverse-tunnel mTLS certificates: %w", err)
	}

	bridge := &tunnelSubProxyBridge{}
	mirrorSrv := newReverseMirrorServer(cfg, bridge, errLog)
	defer closeReverseMirrorServer(mirrorSrv)

	serveCtx, cancelServe, restartRequested, requestRestart := newServeRestartContext(ctx)
	defer cancelServe()

	srv, coreCtrl, closer, err := buildTunnelAgentServer(cfg, reloader, mirrorSrv, errLog, requestRestart)
	if err != nil {
		return err
	}
	defer func() { _ = closer.Close() }()
	coreCtrl.StartRuntime(serveCtx)

	renewTriggerCh := make(chan struct{}, 1)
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
		OnConnected: func(_ string) {
			mirrorSrv.CloseUpstreamIdleConnections()
			mirrorSrv.FlushCache()
			select {
			case renewTriggerCh <- struct{}{}:
			default:
			}
		},
		OnDisconnected: func(_ error) {
			mirrorSrv.CloseUpstreamIdleConnections()
		},
	})
	if err != nil {
		return fmt.Errorf("init reverse tunnel client: %w", err)
	}
	bridge.SetClient(tunnelClient)
	if err := mirrorSrv.Start(serveCtx); err != nil {
		errLog.Printf("mirror state restore warning: %s", agent.SanitizeError(err))
	}

	reloadCtx, cancelReload := context.WithCancel(serveCtx)
	sighupDone := startSIGHUPReloadLoop(reloadCtx, reloader, tunnelClient, mirrorSrv, errLog)
	renewDone := startCertRenewLoop(reloadCtx, certPath, keyPath, reloader, tunnelClient, renewTriggerCh, errLog, slogger, cfg.DataDir)
	defer func() {
		cancelReload()
		<-sighupDone
		<-renewDone
	}()

	err = tunnelClient.Run(serveCtx, srv.ServeTunnel)
	if restartRequested.Load() {
		return errSelfUpdateRestart
	}
	return err
}

func startSIGHUPReloadLoop(
	ctx context.Context,
	reloader *pki.ClientTLSReloader,
	tunnelClient *tunnel.Client,
	mirrorSrv *agent.MirrorServer,
	errLog *log.Logger,
) <-chan struct{} {
	sighupCh := make(chan os.Signal, 1)
	signal.Notify(sighupCh, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer signal.Stop(sighupCh)
		for {
			select {
			case <-ctx.Done():
				return
			case <-sighupCh:
				if rerr := reloader.Reload(); rerr != nil {
					errLog.Printf("pki reload failed (keeping existing certificates): %s", agent.SanitizeError(rerr))
				} else {
					errLog.Printf("pki certificates reloaded (min_expiry_days=%.1f); recycling reverse tunnel", reloader.MinExpiryDays(time.Now().UTC()))
					tunnelClient.TriggerReconnect()
				}
				if merr := mirrorSrv.ReloadFromDisk(ctx); merr != nil {
					errLog.Printf("mirror reload failed (keeping active listeners): %s", agent.SanitizeError(merr))
				}
			}
		}
	}()
	return done
}

func formatCertRenewError(certPath, dataDir string, err error) string {
	if errors.Is(err, syscall.EROFS) {
		hintDir := filepath.Join(defaultJoinDataDir, "pki")
		if strings.TrimSpace(dataDir) != "" {
			hintDir = filepath.Join(filepath.Clean(dataDir), "pki")
		}
		return fmt.Sprintf("client mTLS cert renewal failed (read-only PKI path %s; move PKI files to %s and update agent.json): %s", certPath, hintDir, agent.SanitizeError(err))
	}
	return fmt.Sprintf("client mTLS cert renewal failed (keeping existing cert): %s", agent.SanitizeError(err))
}

func startCertRenewLoop(
	ctx context.Context,
	certPath string,
	keyPath string,
	reloader *pki.ClientTLSReloader,
	tunnelClient *tunnel.Client,
	triggerCh <-chan struct{},
	errLog *log.Logger,
	logger *slog.Logger,
	dataDir string,
) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-triggerCh:
			case <-ticker.C:
			}
			renewed, rerr := tunnel.MaybeRenewAgentCert(ctx, tunnel.AgentCertRenewConfig{
				CertPath:  certPath,
				KeyPath:   keyPath,
				Reloader:  reloader,
				Renew:     tunnelClient.RenewClientCert,
				Verify:    tunnelClient.VerifyCredentials,
				Threshold: tunnel.DefaultCertRenewThreshold,
				Logger:    logger,
			})
			if rerr != nil {
				errLog.Print(formatCertRenewError(certPath, dataDir, rerr))
				continue
			}
			if renewed {
				errLog.Printf("client mTLS cert renewed via reverse tunnel; reconnecting")
				tunnelClient.TriggerReconnect()
			}
		}
	}()
	return done
}

func buildTunnelAgentServer(cfg AgentConfig, reloader *pki.ClientTLSReloader, mirrorSrv *agent.MirrorServer, errLog *log.Logger, requestRestart func()) (*agent.Server, *agent.CoreController, io.Closer, error) {
	coreCtrl, coreInstaller, sup, err := buildCoreRuntime(cfg, errLog)
	if err != nil {
		return nil, nil, nil, err
	}

	probeLauncher := &agent.ExecProbeLauncher{XrayBin: cfg.XrayBin, CoresDir: cfg.CoresDir}
	prober, err := agent.NewProber(agent.ProberConfig{
		Launcher:        probeLauncher,
		DefaultProbeURL: cfg.ProbeDefaultURL,
	})
	if err != nil {
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		_ = sup.Close()
		return nil, nil, nil, err
	}
	transitProber := agent.NewTransitProber(agent.TransitProberConfig{Launcher: probeLauncher})
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: cfg.ProcRoot,
		DiskPath: cfg.DiskPath,
	})

	tlsCertStore, err := agent.NewTLSCertStore(agent.TLSCertStoreConfig{
		CertsDir: cfg.TLSCertsDir,
	})
	if err != nil {
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		_ = sup.Close()
		return nil, nil, nil, err
	}
	selfUpdater, err := newAgentSelfUpdater()
	if err != nil {
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		_ = sup.Close()
		return nil, nil, nil, err
	}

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
		ErrorLog:       errLog,
		MirrorServer:   mirrorSrv,
		TLSCertStore:   tlsCertStore,
		TLSCertsDir:    cfg.TLSCertsDir,
		SelfUpdater:    selfUpdater,
		KeepCoreOnExit: cfg.KeepCoreOnExit,
		RequestRestart: requestRestart,
	})
	if err != nil {
		_ = coreInstaller.Close()
		_ = coreCtrl.Close()
		_ = sup.Close()
		return nil, nil, nil, err
	}
	return srv, coreCtrl, multiCloser{coreInstaller, coreCtrl, sup}, nil
}
