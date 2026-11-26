package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/version"
	"github.com/prorok210/waygate/internal/xray"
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
			writeLine(stderr, "waygated version: unexpected arguments")
			return 2
		}
		writef(stdout, "%s (web_embedded=%t)\n", version.String("waygated"), web.Embedded())
		return 0

	case "pki":
		return runPKI(args[1:], stdout, stderr, lookupEnv)

	case "reality":
		return runReality(args[1:], stdout, stderr)

	case "admin":
		return runAdmin(args[1:], stdin, stdout, stderr, lookupEnv)

	case "backup":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return handleSubcommandError(stderr, "waygated backup", runBackup(ctx, args[1:], stdout, stderr, lookupEnv))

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
	writeLine(w, "usage: waygated <version|pki|reality|admin|backup|serve>")
}

func writeLine(w io.Writer, msg string) {
	_, _ = fmt.Fprintln(w, msg)
}

func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func handleSubcommandError(stderr io.Writer, prefix string, err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	writef(stderr, "%s: %v\n", prefix, err)
	return exitCodeForError(err)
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
		writeLine(stderr, "usage: waygated pki <init|issue-node|rotate-node|status>")
		return 2
	}
	switch args[0] {
	case "init":
		return handleSubcommandError(stderr, "waygated pki init", runPKIInit(args[1:], stdout, stderr, lookupEnv))
	case "issue-node":
		return handleSubcommandError(stderr, "waygated pki issue-node", runPKIIssueNode(args[1:], stdout, stderr, lookupEnv))
	case "rotate-node":
		return handleSubcommandError(stderr, "waygated pki rotate-node", runPKIRotateNode(args[1:], stdout, stderr, lookupEnv))
	case "status":
		return handleSubcommandError(stderr, "waygated pki status", runPKIStatus(args[1:], stdout, stderr, lookupEnv))
	default:
		writeLine(stderr, "usage: waygated pki <init|issue-node|rotate-node|status>")
		return 2
	}
}

func runReality(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeLine(stderr, "usage: waygated reality <keygen>")
		return 2
	}
	switch args[0] {
	case "keygen":
		return handleSubcommandError(stderr, "waygated reality keygen", runRealityKeygen(args[1:], stdout, stderr))
	default:
		writeLine(stderr, "usage: waygated reality <keygen>")
		return 2
	}
}

func runRealityKeygen(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("reality keygen", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "Output keypair as JSON")

	if err := fs.Parse(args); err != nil {
		return usageError{err}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}

	kp, err := xray.GenerateRealityKeypair()
	if err != nil {
		return err
	}

	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		//nolint:gosec // G117: reality keygen CLI explicitly outputs the generated X25519 private_key to stdout on --json.
		return enc.Encode(kp)
	}

	writef(stdout, "private_key: %s\n", kp.PrivateKey)
	writef(stdout, "public_key:  %s\n", kp.PublicKey)
	writef(stdout, "short_id:    %s\n", kp.ShortID)
	return nil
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

type pkiInitFlags struct {
	configPath string
	pkiDirFlag string
	force      bool
	setFlags   map[string]bool
}

func parsePKIInitFlags(args []string, stderr io.Writer) (pkiInitFlags, error) {
	fs := flag.NewFlagSet("pki init", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var v pkiInitFlags
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&v.pkiDirFlag, "pki-dir", "", "Directory to store CA and waygated mTLS credentials")
	fs.BoolVar(&v.force, "force", false, "Overwrite existing CA and client credentials")

	if err := fs.Parse(args); err != nil {
		return pkiInitFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return pkiInitFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	v.setFlags = collectSetFlags(fs)
	return v, nil
}

func collectSetFlags(fs *flag.FlagSet) map[string]bool {
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })
	return setFlags
}

func checkNoSymlinkFiles(paths []string) error {
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(p))
		}
	}
	return nil
}

func ensureCAAbsent(caPaths []string) error {
	for _, p := range caPaths {
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("CA already exists at %s (pass --force to overwrite)", p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func runPKIInit(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parsePKIInitFlags(args, stderr)
	if err != nil {
		return err
	}
	pkiDir, err := resolvePKIDir(v.configPath, v.setFlags["config"], v.pkiDirFlag, v.setFlags["pki-dir"], lookupEnv)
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
	if err := checkNoSymlinkFiles([]string{caCertPath, caKeyPath, clientCertPath, clientKeyPath}); err != nil {
		return err
	}
	if !v.force {
		if err := ensureCAAbsent([]string{caCertPath, caKeyPath}); err != nil {
			return err
		}
	}
	if err := pki.EnsureDir(pkiDir); err != nil {
		return err
	}

	ca, err := pki.InitCA()
	if err != nil {
		return err
	}
	defer crypto.SecureZero(ca.KeyPEM)
	clientCK, err := pki.IssueClientCert(ca)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(clientCK.KeyPEM)

	if err := pki.SaveCA(caCertPath, caKeyPath, ca); err != nil {
		return err
	}
	if err := pki.SaveCertKey(clientCertPath, clientKeyPath, clientCK); err != nil {
		return err
	}
	crypto.SecureZero(ca.KeyPEM)
	crypto.SecureZero(clientCK.KeyPEM)

	writef(stdout, "initialized mTLS PKI in %s\n", pkiDir)
	writef(stdout, "  ca_cert:     %s (expires %s)\n", caCertPath, ca.Cert.NotAfter.UTC().Format(time.RFC3339))
	writef(stdout, "  client_cert: %s (cn=%s, expires %s)\n", clientCertPath, clientCK.Cert.Subject.CommonName, clientCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

type pkiNodeFlags struct {
	configPath string
	pkiDirFlag string
	outDir     string
	cleanName  string
	ipSANs     []netip.Addr
	dnsFlags   []string
	days       int
	setFlags   map[string]bool
}

func parseIPSANList(rawIPs []string) ([]netip.Addr, error) {
	if len(rawIPs) == 0 {
		return nil, nil
	}
	out := make([]netip.Addr, 0, len(rawIPs))
	for _, rawIP := range rawIPs {
		addr, err := netip.ParseAddr(rawIP)
		if err != nil || !addr.IsValid() || addr.Zone() != "" {
			return nil, fmt.Errorf("invalid IP SAN %q", rawIP)
		}
		out = append(out, addr.Unmap())
	}
	return out, nil
}

func parsePKIIssueNodeFlags(args []string, stderr io.Writer) (pkiNodeFlags, error) {
	fs := flag.NewFlagSet("pki issue-node", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		v        pkiNodeFlags
		nodeName string
		ipFlags  stringSliceFlag
		dnsFlags stringSliceFlag
	)
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&v.pkiDirFlag, "pki-dir", "", "Directory containing CA cert/key (ca.crt, ca.key)")
	fs.StringVar(&v.outDir, "out-dir", "", "Output directory for <node>.crt and <node>.key (default: <pki-dir>/nodes)")
	fs.StringVar(&nodeName, "name", "", "Node name (CN and output filename stem)")
	fs.Var(&ipFlags, "ip", "Node IP SAN(s), comma-separated or repeated (wg0 / loopback)")
	fs.Var(&dnsFlags, "dns", "Optional node DNS SAN(s), comma-separated or repeated")

	if err := fs.Parse(args); err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return pkiNodeFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	cleanName, err := validateNodeFileName(nodeName)
	if err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	if len(ipFlags) == 0 && len(dnsFlags) == 0 {
		return pkiNodeFlags{}, usageError{errors.New("at least one --ip or --dns SAN is required")}
	}
	ipSANs, err := parseIPSANList(ipFlags)
	if err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	v.cleanName = cleanName
	v.ipSANs = ipSANs
	v.dnsFlags = dnsFlags
	v.setFlags = collectSetFlags(fs)
	return v, nil
}

func runPKIIssueNode(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parsePKIIssueNodeFlags(args, stderr)
	if err != nil {
		return err
	}
	pkiDir, err := resolvePKIDir(v.configPath, v.setFlags["config"], v.pkiDirFlag, v.setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}
	outDir := v.outDir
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
	defer crypto.SecureZero(ca.KeyPEM)
	nodeCK, err := pki.IssueNodeCert(ca, v.cleanName, v.ipSANs, v.dnsFlags)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(nodeCK.KeyPEM)

	certPath := filepath.Join(outDir, v.cleanName+".crt")
	keyPath := filepath.Join(outDir, v.cleanName+".key")
	if err := pki.SaveCertKey(certPath, keyPath, nodeCK); err != nil {
		return err
	}
	crypto.SecureZero(nodeCK.KeyPEM)
	crypto.SecureZero(ca.KeyPEM)

	writef(stdout, "issued node mTLS certificate for %s\n", v.cleanName)
	writef(stdout, "  cert:    %s\n", certPath)
	writef(stdout, "  key:     %s\n", keyPath)
	writef(stdout, "  expires: %s\n", nodeCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

const maxNodeCertValidityDays = 3650

func parsePKIRotateNodeFlags(args []string, stderr io.Writer) (pkiNodeFlags, error) {
	fs := flag.NewFlagSet("pki rotate-node", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		v        pkiNodeFlags
		nodeName string
		ipFlags  stringSliceFlag
		dnsFlags stringSliceFlag
	)
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&v.pkiDirFlag, "pki-dir", "", "Directory containing CA cert/key (ca.crt, ca.key)")
	fs.StringVar(&v.outDir, "out-dir", "", "Output directory for <node>.crt and <node>.key (default: <pki-dir>/nodes)")
	fs.StringVar(&nodeName, "name", "", "Node name (CN and output filename stem)")
	fs.Var(&ipFlags, "ip", "Node IP SAN(s), comma-separated or repeated (preserves existing IP SANs if omitted)")
	fs.Var(&dnsFlags, "dns", "Optional node DNS SAN(s), comma-separated or repeated (preserves existing DNS SANs if omitted)")
	fs.IntVar(&v.days, "days", 0, "Certificate validity in days (0 = default 3 years, or 1..3650)")

	if err := fs.Parse(args); err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return pkiNodeFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	cleanName, err := validateNodeFileName(nodeName)
	if err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	if v.days < 0 || v.days > maxNodeCertValidityDays {
		return pkiNodeFlags{}, usageError{fmt.Errorf("--days must be 0 (default) or between 1 and %d", maxNodeCertValidityDays)}
	}
	ipSANs, err := parseIPSANList(ipFlags)
	if err != nil {
		return pkiNodeFlags{}, usageError{err}
	}
	v.cleanName = cleanName
	v.ipSANs = ipSANs
	v.dnsFlags = append([]string(nil), dnsFlags...)
	v.setFlags = collectSetFlags(fs)
	return v, nil
}

func validateExistingRegularFiles(paths ...string) error {
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(p))
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", filepath.Base(p))
		}
	}
	return nil
}

func resolveRotateNodeSANs(certPath string, ipFlags []netip.Addr, dnsFlags []string) ([]netip.Addr, []string, error) {
	ipSANs := ipFlags
	dnsSANs := append([]string(nil), dnsFlags...)
	if len(ipFlags) == 0 || len(dnsFlags) == 0 {
		existing, err := inspectOptionalExistingCert(certPath)
		if err != nil {
			return nil, nil, err
		}
		if existing != nil {
			if len(ipFlags) == 0 {
				parsed, perr := parseIPSANList(existing.IPAddresses)
				if perr != nil {
					return nil, nil, fmt.Errorf("existing certificate has %w", perr)
				}
				ipSANs = parsed
			}
			if len(dnsFlags) == 0 {
				dnsSANs = append(dnsSANs, existing.DNSNames...)
			}
		}
	}
	if len(ipSANs) == 0 && len(dnsSANs) == 0 {
		return nil, nil, usageError{errors.New("at least one --ip or --dns SAN is required (or an existing node certificate with SANs)")}
	}
	return ipSANs, dnsSANs, nil
}

func inspectOptionalExistingCert(certPath string) (*pki.CertInfo, error) {
	if _, err := os.Lstat(certPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	info, err := pki.InspectCertFile(certPath, time.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("inspect existing node certificate: %w", err)
	}
	return info, nil
}

func runPKIRotateNode(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parsePKIRotateNodeFlags(args, stderr)
	if err != nil {
		return err
	}
	pkiDir, err := resolvePKIDir(v.configPath, v.setFlags["config"], v.pkiDirFlag, v.setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}
	cleanPKIDir := filepath.Clean(pkiDir)
	if err := checkNoSymlinkComponents(cleanPKIDir, false); err != nil {
		return err
	}

	outDir := strings.TrimSpace(v.outDir)
	if outDir == "" {
		outDir = filepath.Join(cleanPKIDir, "nodes")
	}
	cleanOutDir := filepath.Clean(outDir)
	if err := checkNoSymlinkComponents(cleanOutDir, true); err != nil {
		return err
	}

	certPath := filepath.Join(cleanOutDir, v.cleanName+".crt")
	keyPath := filepath.Join(cleanOutDir, v.cleanName+".key")
	if err := validateExistingRegularFiles(certPath, keyPath); err != nil {
		return err
	}
	ipSANs, dnsSANs, err := resolveRotateNodeSANs(certPath, v.ipSANs, v.dnsFlags)
	if err != nil {
		return err
	}

	ca, err := pki.LoadCA(filepath.Join(cleanPKIDir, "ca.crt"), filepath.Join(cleanPKIDir, "ca.key"))
	if err != nil {
		return err
	}
	defer crypto.SecureZero(ca.KeyPEM)

	var issueOpts []pki.Option
	if v.days > 0 {
		issueOpts = append(issueOpts, pki.WithValidity(time.Duration(v.days)*24*time.Hour))
	}
	nodeCK, err := pki.IssueNodeCert(ca, v.cleanName, ipSANs, dnsSANs, issueOpts...)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(nodeCK.KeyPEM)

	if err := pki.SaveCertKey(certPath, keyPath, nodeCK); err != nil {
		return err
	}
	crypto.SecureZero(nodeCK.KeyPEM)
	crypto.SecureZero(ca.KeyPEM)

	serialHex := ""
	if nodeCK.Cert.SerialNumber != nil {
		serialHex = fmt.Sprintf("%x", nodeCK.Cert.SerialNumber)
	}
	writef(stdout, "rotated node mTLS certificate for %s\n", v.cleanName)
	writef(stdout, "  cert:    %s\n", certPath)
	writef(stdout, "  key:     %s\n", keyPath)
	writef(stdout, "  serial:  %s\n", serialHex)
	writef(stdout, "  expires: %s\n", nodeCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

type pkiCertStatus struct {
	Role          string   `json:"role"`
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	SubjectCN     string   `json:"subject_cn"`
	SerialHex     string   `json:"serial_hex"`
	IsCA          bool     `json:"is_ca"`
	NotBefore     string   `json:"not_before"`
	NotAfter      string   `json:"not_after"`
	DaysRemaining float64  `json:"days_remaining"`
	DNSNames      []string `json:"dns_names,omitempty"`
	IPAddresses   []string `json:"ip_addresses,omitempty"`
}

type pkiStatusReport struct {
	PKIDir       string          `json:"pki_dir"`
	InspectedAt  string          `json:"inspected_at"`
	Certificates []pkiCertStatus `json:"certificates"`
}

func certInfoToStatus(role, name, path string, info *pki.CertInfo) pkiCertStatus {
	return pkiCertStatus{
		Role:          role,
		Name:          name,
		Path:          path,
		SubjectCN:     info.SubjectCN,
		SerialHex:     info.SerialHex,
		IsCA:          info.IsCA,
		NotBefore:     info.NotBefore.UTC().Format(time.RFC3339),
		NotAfter:      info.NotAfter.UTC().Format(time.RFC3339),
		DaysRemaining: info.DaysRemaining,
		DNSNames:      append([]string(nil), info.DNSNames...),
		IPAddresses:   append([]string(nil), info.IPAddresses...),
	}
}

func formatCertSANs(ips, dns []string) string {
	parts := make([]string, 0, len(ips)+len(dns))
	for _, ip := range ips {
		parts = append(parts, "ip:"+ip)
	}
	for _, d := range dns {
		parts = append(parts, "dns:"+d)
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ",")
}

type pkiStatusFlags struct {
	configPath string
	pkiDirFlag string
	jsonOut    bool
	setFlags   map[string]bool
}

func parsePKIStatusFlags(args []string, stderr io.Writer) (pkiStatusFlags, error) {
	fs := flag.NewFlagSet("pki status", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var v pkiStatusFlags
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&v.pkiDirFlag, "pki-dir", "", "Directory containing CA and mTLS certificates")
	fs.BoolVar(&v.jsonOut, "json", false, "Output certificate status as JSON")

	if err := fs.Parse(args); err != nil {
		return pkiStatusFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return pkiStatusFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	v.setFlags = collectSetFlags(fs)
	return v, nil
}

func validatePKIStatusDir(cleanPKIDir string) error {
	if err := checkNoSymlinkComponents(cleanPKIDir, false); err != nil {
		return err
	}
	dirInfo, err := os.Lstat(cleanPKIDir)
	if err != nil {
		return err
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(cleanPKIDir))
	}
	if !dirInfo.IsDir() {
		return fmt.Errorf("pki directory %s is not a directory", cleanPKIDir)
	}
	return nil
}

func inspectPKICertStatus(role, name, certPath, label string, required bool, now time.Time) (*pkiCertStatus, error) {
	infoStat, err := os.Lstat(certPath)
	if err != nil {
		if !required && errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if infoStat.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(certPath))
	}
	certInfo, err := pki.InspectCertFile(certPath, now)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", label, err)
	}
	status := certInfoToStatus(role, name, certPath, certInfo)
	return &status, nil
}

func collectNodeCertStatuses(nodesDir string, now time.Time) ([]pkiCertStatus, error) {
	nStat, err := os.Lstat(nodesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat nodes directory: %w", err)
	}
	if nStat.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(nodesDir))
	}
	if !nStat.IsDir() {
		return nil, fmt.Errorf("nodes path %s is not a directory", nodesDir)
	}

	entries, err := os.ReadDir(nodesDir)
	if err != nil {
		return nil, fmt.Errorf("read nodes directory: %w", err)
	}
	var certFiles []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".crt") {
			certFiles = append(certFiles, entry.Name())
		}
	}
	sort.Strings(certFiles)

	certs := make([]pkiCertStatus, 0, len(certFiles))
	for _, fname := range certFiles {
		p := filepath.Join(nodesDir, fname)
		st, err := inspectPKICertStatus("node", strings.TrimSuffix(fname, ".crt"), p, "node certificate "+fname, true, now)
		if err != nil {
			return nil, err
		}
		certs = append(certs, *st)
	}
	return certs, nil
}

func writePKIStatusOutput(stdout io.Writer, cleanPKIDir string, now time.Time, certs []pkiCertStatus, jsonOut bool) error {
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(pkiStatusReport{
			PKIDir:       cleanPKIDir,
			InspectedAt:  now.Format(time.RFC3339),
			Certificates: certs,
		})
	}
	writef(stdout, "pki_dir: %s\n", cleanPKIDir)
	for _, c := range certs {
		writef(
			stdout,
			"%s/%s: cn=%s serial=%s expires=%s days_remaining=%.1f sans=%s\n",
			c.Role,
			c.Name,
			c.SubjectCN,
			c.SerialHex,
			c.NotAfter,
			c.DaysRemaining,
			formatCertSANs(c.IPAddresses, c.DNSNames),
		)
	}
	return nil
}

func runPKIStatus(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parsePKIStatusFlags(args, stderr)
	if err != nil {
		return err
	}
	pkiDir, err := resolvePKIDir(v.configPath, v.setFlags["config"], v.pkiDirFlag, v.setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}
	cleanPKIDir := filepath.Clean(pkiDir)
	if err := validatePKIStatusDir(cleanPKIDir); err != nil {
		return err
	}

	now := time.Now().UTC()
	caCert, err := inspectPKICertStatus("ca", "ca", filepath.Join(cleanPKIDir, "ca.crt"), "ca certificate", true, now)
	if err != nil {
		return err
	}
	certs := []pkiCertStatus{*caCert}

	clientCert, err := inspectPKICertStatus("client", "waygated", filepath.Join(cleanPKIDir, "waygated.crt"), "client certificate", false, now)
	if err != nil {
		return err
	}
	if clientCert != nil {
		certs = append(certs, *clientCert)
	}

	nodeCerts, err := collectNodeCertStatuses(filepath.Join(cleanPKIDir, "nodes"), now)
	if err != nil {
		return err
	}
	certs = append(certs, nodeCerts...)
	return writePKIStatusOutput(stdout, cleanPKIDir, now, certs, v.jsonOut)
}

func runAdmin(args []string, stdin io.Reader, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		writeLine(stderr, "usage: waygated admin <init|reset-password>")
		return 2
	}
	switch args[0] {
	case "init":
		return handleSubcommandError(stderr, "waygated admin init", runAdminInit(args[1:], stdin, stdout, stderr, lookupEnv))
	case "reset-password":
		return handleSubcommandError(stderr, "waygated admin reset-password", runAdminResetPassword(args[1:], stdin, stdout, stderr, lookupEnv))
	default:
		writeLine(stderr, "usage: waygated admin <init|reset-password>")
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
	writef(stdout, "created admin %q (id=%d)\n", admin.Username, admin.ID)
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
	writef(stdout, "reset password and revoked active sessions for admin %q\n", admin.Username)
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

type backupFlags struct {
	configPath string
	dbPathFlag string
	outPath    string
	setFlags   map[string]bool
}

func parseBackupFlags(args []string, stderr io.Writer) (backupFlags, error) {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var v backupFlags
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&v.dbPathFlag, "db", "", "Path to SQLite database file (overrides db_path from config)")
	fs.StringVar(&v.outPath, "out", "", "Destination file path for atomic SQLite backup snapshot")

	if err := fs.Parse(args); err != nil {
		return backupFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return backupFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	if strings.TrimSpace(v.outPath) == "" {
		return backupFlags{}, usageError{errors.New("--out is required")}
	}
	if strings.TrimSpace(v.outPath) == ":memory:" {
		return backupFlags{}, usageError{errors.New("--out must be a file path")}
	}
	v.setFlags = collectSetFlags(fs)
	return v, nil
}

func validateBackupSourceDB(dbPath string) (string, error) {
	if strings.TrimSpace(dbPath) == ":memory:" {
		return "", usageError{errors.New("--db must be a file path")}
	}
	cleanDB, err := validateRegularFilePath(dbPath)
	if err != nil {
		return "", fmt.Errorf("source database path: %w", err)
	}
	absDB, err := filepath.Abs(cleanDB)
	if err != nil {
		return "", fmt.Errorf("resolve source database path: %w", err)
	}
	absDB = filepath.Clean(absDB)
	if err := checkNoSymlinkComponents(absDB, false); err != nil {
		return "", fmt.Errorf("source database: %w", err)
	}
	dbInfo, err := os.Lstat(absDB)
	if err != nil {
		return "", fmt.Errorf("stat source database: %w", err)
	}
	if dbInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("source database: %w: %s", errSymlinkPath, filepath.Base(absDB))
	}
	if !dbInfo.Mode().IsRegular() {
		return "", fmt.Errorf("source database %s is not a regular file", filepath.Base(absDB))
	}
	return absDB, nil
}

func validateBackupDestination(outPath, absDB string) (string, string, error) {
	cleanOut, err := validateRegularFilePath(outPath)
	if err != nil {
		return "", "", fmt.Errorf("backup destination path: %w", err)
	}
	absOut, err := filepath.Abs(cleanOut)
	if err != nil {
		return "", "", fmt.Errorf("resolve backup destination path: %w", err)
	}
	absOut = filepath.Clean(absOut)
	if absOut == absDB {
		return "", "", errors.New("backup destination must differ from source database path")
	}
	if err := checkNoSymlinkComponents(absOut, true); err != nil {
		return "", "", fmt.Errorf("backup destination: %w", err)
	}
	return cleanOut, absOut, nil
}

func runBackup(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	v, err := parseBackupFlags(args, stderr)
	if err != nil {
		return err
	}
	dbPath, err := resolveBackupDBPath(v.configPath, v.setFlags["config"], v.dbPathFlag, v.setFlags["db"], lookupEnv)
	if err != nil {
		return err
	}
	absDB, err := validateBackupSourceDB(dbPath)
	if err != nil {
		return err
	}
	cleanOut, absOut, err := validateBackupDestination(v.outPath, absDB)
	if err != nil {
		return err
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

	writef(stdout, "backed up database to %s (%d bytes)\n", cleanOut, outInfo.Size())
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
		writef(stderr, "waygated serve: unexpected positional arguments: %v\n", fs.Args())
		return 2
	}

	setFlags := collectSetFlags(fs)
	resolvedCfgPath := resolveConfigPath(configPath, setFlags["config"], lookupEnv)

	cfg, err := config.LoadWithEnv(resolvedCfgPath, lookupEnv)
	if err != nil {
		writef(stderr, "waygated serve: %v\n", err)
		return 1
	}

	logger := slog.New(slog.NewTextHandler(stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	app, err := NewApp(cfg, WithLogger(logger))
	if err != nil {
		writef(stderr, "waygated serve: %v\n", err)
		return 1
	}

	if err := app.Start(ctx); err != nil {
		_ = app.Close(context.Background())
		writef(stderr, "waygated serve: %v\n", err)
		return 1
	}

	sighupCh := make(chan os.Signal, 1)
	signal.Notify(sighupCh, syscall.SIGHUP)
	defer signal.Stop(sighupCh)

	var runErr error
serveLoop:
	for {
		select {
		case <-ctx.Done():
			break serveLoop
		case runErr = <-app.Err():
			break serveLoop
		case <-sighupCh:
			if rerr := app.ReloadPKI(); rerr != nil {
				logger.Warn("mTLS PKI reload failed; keeping existing credentials", "error", sanitizeLogError(rerr))
			} else {
				logger.Info("mTLS PKI certificates reloaded")
			}
		}
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), defaultShutdownTimeout)
	defer cancel()
	closeErr := app.Close(shutCtx)

	if runErr != nil {
		writef(stderr, "waygated serve: %v\n", runErr)
		return 1
	}
	if closeErr != nil {
		writef(stderr, "waygated serve: shutdown error: %v\n", closeErr)
		return 1
	}
	return 0
}

func sanitizeLogError(err error) string {
	if err == nil {
		return ""
	}
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, err.Error())
	cleaned = strings.TrimSpace(cleaned)
	if len(cleaned) > 256 {
		cleaned = cleaned[:256]
	}
	return cleaned
}
