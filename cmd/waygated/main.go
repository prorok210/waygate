package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/version"
	"github.com/prorok210/waygate/web"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.LookupEnv))
}

func run(
	args []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
	lookupEnv func(string) (string, bool),
) int {
	if len(args) == 0 {
		printRootUsage(stderr)
		return 2
	}

	switch args[0] {
	case "version", "--version", "-v":
		if len(args) > 1 {
			fmt.Fprintln(stderr, "waygated version: unexpected arguments")
			return 2
		}
		fmt.Fprintf(stdout, "%s (web_embedded=%t)\n", version.String("waygated"), web.Embedded())
		return 0

	case "pki":
		return runPKI(args[1:], stdout, stderr, lookupEnv)

	case "admin":
		return runAdmin(args[1:], stdin, stdout, stderr, lookupEnv)

	case "backup":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := runBackup(ctx, args[1:], stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated backup: %v\n", err)
			return exitCodeForError(err)
		}
		return 0

	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return runServe(ctx, args[1:], stdout, stderr, lookupEnv)

	case "help", "--help", "-h":
		printRootUsage(stdout)
		return 0

	default:
		printRootUsage(stderr)
		return 2
	}
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: waygated <version|pki|admin|backup|serve>")
}

// stringSliceFlag collects repeated and comma-separated CLI flag values.
type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(val string) error {
	for _, part := range strings.Split(val, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return errors.New("empty list item")
		}
		*s = append(*s, trimmed)
	}
	return nil
}

func runPKI(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: waygated pki <init|issue-node>")
		return 2
	}
	switch args[0] {
	case "init":
		if err := runPKIInit(args[1:], stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated pki init: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	case "issue-node":
		if err := runPKIIssueNode(args[1:], stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated pki issue-node: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "usage: waygated pki <init|issue-node>")
		return 2
	}
}

type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func exitCodeForError(err error) int {
	var ue usageError
	if errors.As(err, &ue) {
		return 2
	}
	return 1
}

func resolveConfigPath(flagValue string, flagSet bool, lookupEnv func(string) (string, bool)) string {
	if flagSet {
		return strings.TrimSpace(flagValue)
	}
	if lookupEnv != nil {
		if v, ok := lookupEnv("WAYGATE_CONFIG"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func resolvePKIDir(cfgFlag string, cfgFlagSet bool, pkiDirFlag string, pkiDirSet bool, lookupEnv func(string) (string, bool)) (string, error) {
	if pkiDirSet && !cfgFlagSet {
		clean := strings.TrimSpace(pkiDirFlag)
		if clean == "" {
			return "", usageError{errors.New("--pki-dir must not be empty")}
		}
		return clean, nil
	}

	cfgPath := resolveConfigPath(cfgFlag, cfgFlagSet, lookupEnv)
	if cfgPath != "" || !pkiDirSet {
		cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
		if err != nil {
			return "", err
		}
		if pkiDirSet {
			clean := strings.TrimSpace(pkiDirFlag)
			if clean == "" {
				return "", usageError{errors.New("--pki-dir must not be empty")}
			}
			return clean, nil
		}
		return cfg.PKIDir, nil
	}
	return strings.TrimSpace(pkiDirFlag), nil
}

func runPKIInit(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("pki init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		pkiDirFlag string
		force      bool
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&pkiDirFlag, "pki-dir", "", "Directory to store CA and waygated mTLS credentials")
	fs.BoolVar(&force, "force", false, "Overwrite existing CA and client credentials")

	if err := fs.Parse(args); err != nil {
		return usageError{err}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	pkiDir, err := resolvePKIDir(configPath, setFlags["config"], pkiDirFlag, setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}

	if err := checkNoSymlinkComponents(filepath.Clean(pkiDir), true); err != nil {
		return err
	}

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	clientCertPath := filepath.Join(pkiDir, "waygated.crt")
	clientKeyPath := filepath.Join(pkiDir, "waygated.key")

	// Always check existing paths with Lstat to refuse symlinks and protect against accidental overwrite.
	for _, p := range []string{caCertPath, caKeyPath, clientCertPath, clientKeyPath} {
		if info, lerr := os.Lstat(p); lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(p))
			}
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return lerr
		}
	}

	if !force {
		for _, p := range []string{caCertPath, caKeyPath} {
			if _, lerr := os.Lstat(p); lerr == nil {
				return fmt.Errorf("CA already exists at %s (pass --force to overwrite)", p)
			} else if !errors.Is(lerr, os.ErrNotExist) {
				return lerr
			}
		}
	}

	if err := pki.EnsureDir(pkiDir); err != nil {
		return err
	}

	ca, err := pki.InitCA()
	if err != nil {
		return err
	}
	clientCK, err := pki.IssueClientCert(ca)
	if err != nil {
		return err
	}

	if err := pki.SaveCA(caCertPath, caKeyPath, ca); err != nil {
		return err
	}
	if err := pki.SaveCertKey(clientCertPath, clientKeyPath, clientCK); err != nil {
		return err
	}

	fmt.Fprintf(stdout, "initialized mTLS PKI in %s\n", pkiDir)
	fmt.Fprintf(stdout, "  ca_cert:     %s (expires %s)\n", caCertPath, ca.Cert.NotAfter.UTC().Format(time.RFC3339))
	fmt.Fprintf(stdout, "  client_cert: %s (cn=%s, expires %s)\n", clientCertPath, clientCK.Cert.Subject.CommonName, clientCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

func runPKIIssueNode(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("pki issue-node", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		pkiDirFlag string
		outDir     string
		nodeName   string
		ipFlags    stringSliceFlag
		dnsFlags   stringSliceFlag
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&pkiDirFlag, "pki-dir", "", "Directory containing CA cert/key (ca.crt, ca.key)")
	fs.StringVar(&outDir, "out-dir", "", "Output directory for <node>.crt and <node>.key (default: <pki-dir>/nodes)")
	fs.StringVar(&nodeName, "name", "", "Node name (CN and output filename stem)")
	fs.Var(&ipFlags, "ip", "Node IP SAN(s), comma-separated or repeated (wg0 / loopback)")
	fs.Var(&dnsFlags, "dns", "Optional node DNS SAN(s), comma-separated or repeated")

	if err := fs.Parse(args); err != nil {
		return usageError{err}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}

	cleanName, err := validateNodeFileName(nodeName)
	if err != nil {
		return usageError{err}
	}
	if len(ipFlags) == 0 && len(dnsFlags) == 0 {
		return usageError{errors.New("at least one --ip or --dns SAN is required")}
	}

	ipSANs := make([]netip.Addr, 0, len(ipFlags))
	for _, rawIP := range ipFlags {
		addr, perr := netip.ParseAddr(rawIP)
		if perr != nil || !addr.IsValid() || addr.Zone() != "" {
			return usageError{fmt.Errorf("invalid IP SAN %q", rawIP)}
		}
		ipSANs = append(ipSANs, addr.Unmap())
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	pkiDir, err := resolvePKIDir(configPath, setFlags["config"], pkiDirFlag, setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}
	if strings.TrimSpace(outDir) == "" {
		outDir = filepath.Join(pkiDir, "nodes")
	}
	if err := checkNoSymlinkComponents(filepath.Clean(outDir), true); err != nil {
		return err
	}

	ca, err := pki.LoadCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	if err != nil {
		return err
	}
	nodeCK, err := pki.IssueNodeCert(ca, cleanName, ipSANs, dnsFlags)
	if err != nil {
		return err
	}

	certPath := filepath.Join(outDir, cleanName+".crt")
	keyPath := filepath.Join(outDir, cleanName+".key")
	if err := pki.SaveCertKey(certPath, keyPath, nodeCK); err != nil {
		return err
	}

	fmt.Fprintf(stdout, "issued node mTLS certificate for %s\n", cleanName)
	fmt.Fprintf(stdout, "  cert:    %s\n", certPath)
	fmt.Fprintf(stdout, "  key:     %s\n", keyPath)
	fmt.Fprintf(stdout, "  expires: %s\n", nodeCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

func runAdmin(args []string, stdin io.Reader, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: waygated admin <init|reset-password>")
		return 2
	}
	switch args[0] {
	case "init":
		if err := runAdminInit(args[1:], stdin, stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated admin init: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	case "reset-password":
		if err := runAdminResetPassword(args[1:], stdin, stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated admin reset-password: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "usage: waygated admin <init|reset-password>")
		return 2
	}
}

type adminFlagValues struct {
	username      string
	passwordFile  string
	passwordStdin bool
	configPath    string
	configSet     bool
}

func parseAdminFlags(subcmd string, args []string, stderr io.Writer) (adminFlagValues, error) {
	fs := flag.NewFlagSet("admin "+subcmd, flag.ContinueOnError)
	fs.SetOutput(stderr)

	var v adminFlagValues
	fs.StringVar(&v.username, "username", "", "Admin username (2..64 chars)")
	fs.StringVar(&v.passwordFile, "password-file", "", "Path to 0600 file containing the admin password")
	fs.BoolVar(&v.passwordStdin, "password-stdin", false, "Read admin password from stdin")
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")

	if err := fs.Parse(args); err != nil {
		return adminFlagValues{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return adminFlagValues{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	if strings.TrimSpace(v.username) == "" {
		return adminFlagValues{}, usageError{errors.New("--username is required")}
	}
	if v.passwordStdin && strings.TrimSpace(v.passwordFile) != "" {
		return adminFlagValues{}, usageError{errors.New("--password-stdin and --password-file are mutually exclusive")}
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			v.configSet = true
		}
	})
	return v, nil
}

func readAdminPassword(v adminFlagValues, stdin io.Reader, stderr io.Writer) (string, error) {
	if strings.TrimSpace(v.passwordFile) != "" {
		raw, err := readSecretFileNoSymlink(v.passwordFile, maxPasswordFileBytes)
		if err != nil {
			return "", fmt.Errorf("read password file: %w", err)
		}
		pwd := strings.TrimRight(string(raw), "\r\n")
		crypto.SecureZero(raw)
		if pwd == "" {
			return "", errors.New("password file is empty")
		}
		return pwd, nil
	}

	if v.passwordStdin {
		if stdin == nil {
			return "", errors.New("stdin is unavailable")
		}
		line, err := readBoundedLine(bufio.NewReader(stdin), maxPasswordFileBytes)
		if err != nil {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		pwd := strings.TrimRight(line, "\r\n")
		if pwd == "" {
			return "", errors.New("password from stdin is empty")
		}
		return pwd, nil
	}

	// Interactive TTY prompt with echo disabled (fail-closed if stdin is not a TTY).
	stdinFile, ok := stdin.(*os.File)
	if !ok || !isTerminalFile(stdinFile) {
		return "", usageError{errors.New("non-interactive stdin requires --password-stdin or --password-file")}
	}
	pwd1, err := readPasswordFromTTY(stdinFile, stderr, "Password: ")
	if err != nil {
		return "", err
	}
	pwd2, err := readPasswordFromTTY(stdinFile, stderr, "Confirm password: ")
	if err != nil {
		return "", err
	}
	if pwd1 != pwd2 {
		return "", errors.New("passwords do not match")
	}
	return pwd1, nil
}

func openAuthManagerForCLI(cfg *config.Config) (*store.Store, *auth.Manager, error) {
	key, err := crypto.LoadOrCreateKey(cfg.MasterKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load master key: %w", err)
	}
	box, err := crypto.NewBox(key)
	crypto.SecureZero(key)
	if err != nil {
		return nil, nil, fmt.Errorf("init crypto box: %w", err)
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}
	if err := ensureDefaultEgressSlot(context.Background(), st, time.Now().UTC()); err != nil {
		_ = st.Close()
		return nil, nil, err
	}

	mgr, err := auth.NewManager(auth.ManagerConfig{
		Store:      st,
		Cipher:     box,
		SessionTTL: cfg.SessionTTL(),
	})
	if err != nil {
		_ = st.Close()
		return nil, nil, fmt.Errorf("init auth manager: %w", err)
	}
	return st, mgr, nil
}

func runAdminInit(args []string, stdin io.Reader, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parseAdminFlags("init", args, stderr)
	if err != nil {
		return err
	}
	cfgPath := resolveConfigPath(v.configPath, v.configSet, lookupEnv)
	cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
	if err != nil {
		return err
	}
	password, err := readAdminPassword(v, stdin, stderr)
	if err != nil {
		return err
	}
	if err := auth.ValidatePasswordStrength(password); err != nil {
		return err
	}

	st, mgr, err := openAuthManagerForCLI(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	admin, err := mgr.CreateAdmin(context.Background(), v.username, password)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "created admin %q (id=%d)\n", admin.Username, admin.ID)
	return nil
}

func runAdminResetPassword(args []string, stdin io.Reader, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parseAdminFlags("reset-password", args, stderr)
	if err != nil {
		return err
	}
	cfgPath := resolveConfigPath(v.configPath, v.configSet, lookupEnv)
	cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
	if err != nil {
		return err
	}
	password, err := readAdminPassword(v, stdin, stderr)
	if err != nil {
		return err
	}
	if err := auth.ValidatePasswordStrength(password); err != nil {
		return err
	}

	st, mgr, err := openAuthManagerForCLI(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	cleanUser, err := auth.ValidateAdminUsername(v.username)
	if err != nil {
		return err
	}
	admin, err := st.GetAdminByUsername(ctx, cleanUser)
	if err != nil {
		return fmt.Errorf("admin %q not found: %w", cleanUser, err)
	}
	if err := mgr.ResetAdminPassword(ctx, admin.ID, password); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "reset password and revoked active sessions for admin %q\n", admin.Username)
	return nil
}

func resolveBackupDBPath(cfgFlag string, cfgFlagSet bool, dbFlag string, dbFlagSet bool, lookupEnv func(string) (string, bool)) (string, error) {
	if dbFlagSet && !cfgFlagSet {
		clean := strings.TrimSpace(dbFlag)
		if clean == "" {
			return "", usageError{errors.New("--db must not be empty")}
		}
		return clean, nil
	}

	cfgPath := resolveConfigPath(cfgFlag, cfgFlagSet, lookupEnv)
	if cfgPath != "" || !dbFlagSet {
		cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
		if err != nil {
			return "", err
		}
		if dbFlagSet {
			clean := strings.TrimSpace(dbFlag)
			if clean == "" {
				return "", usageError{errors.New("--db must not be empty")}
			}
			return clean, nil
		}
		return cfg.DBPath, nil
	}
	return strings.TrimSpace(dbFlag), nil
}

func runBackup(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		dbPathFlag string
		outPath    string
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&dbPathFlag, "db", "", "Path to SQLite database file (overrides db_path from config)")
	fs.StringVar(&outPath, "out", "", "Destination file path for atomic SQLite backup snapshot")

	if err := fs.Parse(args); err != nil {
		return usageError{err}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	if strings.TrimSpace(outPath) == "" {
		return usageError{errors.New("--out is required")}
	}
	if strings.TrimSpace(outPath) == ":memory:" {
		return usageError{errors.New("--out must be a file path")}
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	dbPath, err := resolveBackupDBPath(configPath, setFlags["config"], dbPathFlag, setFlags["db"], lookupEnv)
	if err != nil {
		return err
	}
	if strings.TrimSpace(dbPath) == ":memory:" {
		return usageError{errors.New("--db must be a file path")}
	}

	cleanDB, err := validateRegularFilePath(dbPath)
	if err != nil {
		return fmt.Errorf("source database path: %w", err)
	}
	absDB, err := filepath.Abs(cleanDB)
	if err != nil {
		return fmt.Errorf("resolve source database path: %w", err)
	}
	absDB = filepath.Clean(absDB)
	if err := checkNoSymlinkComponents(absDB, false); err != nil {
		return fmt.Errorf("source database: %w", err)
	}
	dbInfo, err := os.Lstat(absDB)
	if err != nil {
		return fmt.Errorf("stat source database: %w", err)
	}
	if dbInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("source database: %w: %s", errSymlinkPath, filepath.Base(absDB))
	}
	if !dbInfo.Mode().IsRegular() {
		return fmt.Errorf("source database %s is not a regular file", filepath.Base(absDB))
	}

	cleanOut, err := validateRegularFilePath(outPath)
	if err != nil {
		return fmt.Errorf("backup destination path: %w", err)
	}
	absOut, err := filepath.Abs(cleanOut)
	if err != nil {
		return fmt.Errorf("resolve backup destination path: %w", err)
	}
	absOut = filepath.Clean(absOut)
	if absOut == absDB {
		return errors.New("backup destination must differ from source database path")
	}
	if err := checkNoSymlinkComponents(absOut, true); err != nil {
		return fmt.Errorf("backup destination: %w", err)
	}

	st, err := store.Open(absDB)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if st != nil {
			_ = st.Close()
		}
	}()

	if err := st.Backup(ctx, absOut); err != nil {
		return err
	}

	outInfo, err := os.Lstat(absOut)
	if err != nil {
		return fmt.Errorf("stat backup output: %w", err)
	}
	if outInfo.Mode()&os.ModeSymlink != 0 || !outInfo.Mode().IsRegular() {
		return errors.New("backup destination is not a regular file")
	}

	closeErr := st.Close()
	st = nil
	if closeErr != nil {
		return fmt.Errorf("close database: %w", closeErr)
	}

	fmt.Fprintf(stdout, "backed up database to %s (%d bytes)\n", cleanOut, outInfo.Size())
	return nil
}

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var configPath string
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "waygated serve: unexpected positional arguments: %v\n", fs.Args())
		return 2
	}

	cfgSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			cfgSet = true
		}
	})
	resolvedCfgPath := resolveConfigPath(configPath, cfgSet, lookupEnv)

	cfg, err := config.LoadWithEnv(resolvedCfgPath, lookupEnv)
	if err != nil {
		fmt.Fprintf(stderr, "waygated serve: %v\n", err)
		return 1
	}

	logger := slog.New(slog.NewTextHandler(stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	app, err := NewApp(cfg, WithLogger(logger))
	if err != nil {
		fmt.Fprintf(stderr, "waygated serve: %v\n", err)
		return 1
	}

	if err := app.Start(ctx); err != nil {
		_ = app.Close(context.Background())
		fmt.Fprintf(stderr, "waygated serve: %v\n", err)
		return 1
	}

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-app.Err():
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
	defer cancel()
	closeErr := app.Close(shutCtx)

	if runErr != nil {
		fmt.Fprintf(stderr, "waygated serve: %v\n", runErr)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintf(stderr, "waygated serve: shutdown error: %v\n", closeErr)
		return 1
	}
	return 0
}
