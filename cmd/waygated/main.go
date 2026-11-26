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
			fmt.Fprintln(stderr, "waygated version: unexpected arguments")
			return 2
		}
		fmt.Fprintf(stdout, "%s (web_embedded=%t)\n", version.String("waygated"), web.Embedded())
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
	fmt.Fprintln(w, "usage: waygated <version|pki|reality|admin|backup|serve>")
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
		fmt.Fprintln(stderr, "usage: waygated pki <init|issue-node|rotate-node|status>")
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
	case "rotate-node":
		if err := runPKIRotateNode(args[1:], stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated pki rotate-node: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	case "status":
		if err := runPKIStatus(args[1:], stdout, stderr, lookupEnv); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated pki status: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "usage: waygated pki <init|issue-node|rotate-node|status>")
		return 2
	}
}

func runReality(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: waygated reality <keygen>")
		return 2
	}
	switch args[0] {
	case "keygen":
		if err := runRealityKeygen(args[1:], stdout, stderr); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			fmt.Fprintf(stderr, "waygated reality keygen: %v\n", err)
			return exitCodeForError(err)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "usage: waygated reality <keygen>")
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
		return enc.Encode(kp)
	}

	fmt.Fprintf(stdout, "private_key: %s\n", kp.PrivateKey)
	fmt.Fprintf(stdout, "public_key:  %s\n", kp.PublicKey)
	fmt.Fprintf(stdout, "short_id:    %s\n", kp.ShortID)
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
	defer crypto.SecureZero(ca.KeyPEM)
	nodeCK, err := pki.IssueNodeCert(ca, cleanName, ipSANs, dnsFlags)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(nodeCK.KeyPEM)

	certPath := filepath.Join(outDir, cleanName+".crt")
	keyPath := filepath.Join(outDir, cleanName+".key")
	if err := pki.SaveCertKey(certPath, keyPath, nodeCK); err != nil {
		return err
	}
	crypto.SecureZero(nodeCK.KeyPEM)
	crypto.SecureZero(ca.KeyPEM)

	fmt.Fprintf(stdout, "issued node mTLS certificate for %s\n", cleanName)
	fmt.Fprintf(stdout, "  cert:    %s\n", certPath)
	fmt.Fprintf(stdout, "  key:     %s\n", keyPath)
	fmt.Fprintf(stdout, "  expires: %s\n", nodeCK.Cert.NotAfter.UTC().Format(time.RFC3339))
	return nil
}

const maxNodeCertValidityDays = 3650

func runPKIRotateNode(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("pki rotate-node", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		pkiDirFlag string
		outDir     string
		nodeName   string
		ipFlags    stringSliceFlag
		dnsFlags   stringSliceFlag
		days       int
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&pkiDirFlag, "pki-dir", "", "Directory containing CA cert/key (ca.crt, ca.key)")
	fs.StringVar(&outDir, "out-dir", "", "Output directory for <node>.crt and <node>.key (default: <pki-dir>/nodes)")
	fs.StringVar(&nodeName, "name", "", "Node name (CN and output filename stem)")
	fs.Var(&ipFlags, "ip", "Node IP SAN(s), comma-separated or repeated (preserves existing IP SANs if omitted)")
	fs.Var(&dnsFlags, "dns", "Optional node DNS SAN(s), comma-separated or repeated (preserves existing DNS SANs if omitted)")
	fs.IntVar(&days, "days", 0, "Certificate validity in days (0 = default 3 years, or 1..3650)")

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
	if days < 0 || days > maxNodeCertValidityDays {
		return usageError{fmt.Errorf("--days must be 0 (default) or between 1 and %d", maxNodeCertValidityDays)}
	}

	var parsedIPFlags []netip.Addr
	if len(ipFlags) > 0 {
		parsedIPFlags = make([]netip.Addr, 0, len(ipFlags))
		for _, rawIP := range ipFlags {
			addr, perr := netip.ParseAddr(rawIP)
			if perr != nil || !addr.IsValid() || addr.Zone() != "" {
				return usageError{fmt.Errorf("invalid IP SAN %q", rawIP)}
			}
			parsedIPFlags = append(parsedIPFlags, addr.Unmap())
		}
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	pkiDir, err := resolvePKIDir(configPath, setFlags["config"], pkiDirFlag, setFlags["pki-dir"], lookupEnv)
	if err != nil {
		return err
	}
	cleanPKIDir := filepath.Clean(pkiDir)
	if err := checkNoSymlinkComponents(cleanPKIDir, false); err != nil {
		return err
	}

	outDir = strings.TrimSpace(outDir)
	if outDir == "" {
		outDir = filepath.Join(cleanPKIDir, "nodes")
	}
	cleanOutDir := filepath.Clean(outDir)
	if err := checkNoSymlinkComponents(cleanOutDir, true); err != nil {
		return err
	}

	certPath := filepath.Join(cleanOutDir, cleanName+".crt")
	keyPath := filepath.Join(cleanOutDir, cleanName+".key")
	for _, p := range []string{certPath, keyPath} {
		if info, lerr := os.Lstat(p); lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(p))
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%s is not a regular file", filepath.Base(p))
			}
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return lerr
		}
	}

	var (
		ipSANs  = parsedIPFlags
		dnsSANs = append([]string(nil), dnsFlags...)
	)
	if len(ipFlags) == 0 || len(dnsFlags) == 0 {
		if _, lerr := os.Lstat(certPath); lerr == nil {
			existing, ierr := pki.InspectCertFile(certPath, time.Now().UTC())
			if ierr != nil {
				return fmt.Errorf("inspect existing node certificate: %w", ierr)
			}
			if len(ipFlags) == 0 {
				for _, rawIP := range existing.IPAddresses {
					addr, perr := netip.ParseAddr(rawIP)
					if perr != nil || !addr.IsValid() || addr.Zone() != "" {
						return fmt.Errorf("existing certificate has invalid IP SAN %q", rawIP)
					}
					ipSANs = append(ipSANs, addr.Unmap())
				}
			}
			if len(dnsFlags) == 0 {
				dnsSANs = append(dnsSANs, existing.DNSNames...)
			}
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return lerr
		}
	}
	if len(ipSANs) == 0 && len(dnsSANs) == 0 {
		return usageError{errors.New("at least one --ip or --dns SAN is required (or an existing node certificate with SANs)")}
	}

	ca, err := pki.LoadCA(filepath.Join(cleanPKIDir, "ca.crt"), filepath.Join(cleanPKIDir, "ca.key"))
	if err != nil {
		return err
	}
	defer crypto.SecureZero(ca.KeyPEM)

	var issueOpts []pki.Option
	if days > 0 {
		issueOpts = append(issueOpts, pki.WithValidity(time.Duration(days)*24*time.Hour))
	}
	nodeCK, err := pki.IssueNodeCert(ca, cleanName, ipSANs, dnsSANs, issueOpts...)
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
	fmt.Fprintf(stdout, "rotated node mTLS certificate for %s\n", cleanName)
	fmt.Fprintf(stdout, "  cert:    %s\n", certPath)
	fmt.Fprintf(stdout, "  key:     %s\n", keyPath)
	fmt.Fprintf(stdout, "  serial:  %s\n", serialHex)
	fmt.Fprintf(stdout, "  expires: %s\n", nodeCK.Cert.NotAfter.UTC().Format(time.RFC3339))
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

func runPKIStatus(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("pki status", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		pkiDirFlag string
		jsonOut    bool
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&pkiDirFlag, "pki-dir", "", "Directory containing CA and mTLS certificates")
	fs.BoolVar(&jsonOut, "json", false, "Output certificate status as JSON")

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
	cleanPKIDir := filepath.Clean(pkiDir)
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

	now := time.Now().UTC()
	var certs []pkiCertStatus

	caCertPath := filepath.Join(cleanPKIDir, "ca.crt")
	if caInfoStat, lerr := os.Lstat(caCertPath); lerr != nil {
		return fmt.Errorf("ca certificate: %w", lerr)
	} else if caInfoStat.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(caCertPath))
	}
	caInfo, err := pki.InspectCertFile(caCertPath, now)
	if err != nil {
		return fmt.Errorf("inspect ca certificate: %w", err)
	}
	certs = append(certs, certInfoToStatus("ca", "ca", caCertPath, caInfo))

	clientCertPath := filepath.Join(cleanPKIDir, "waygated.crt")
	if clStat, lerr := os.Lstat(clientCertPath); lerr == nil {
		if clStat.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(clientCertPath))
		}
		clientInfo, ierr := pki.InspectCertFile(clientCertPath, now)
		if ierr != nil {
			return fmt.Errorf("inspect client certificate: %w", ierr)
		}
		certs = append(certs, certInfoToStatus("client", "waygated", clientCertPath, clientInfo))
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return fmt.Errorf("stat client certificate: %w", lerr)
	}

	nodesDir := filepath.Join(cleanPKIDir, "nodes")
	if nStat, nerr := os.Lstat(nodesDir); nerr == nil {
		if nStat.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", errSymlinkPath, filepath.Base(nodesDir))
		}
		if !nStat.IsDir() {
			return fmt.Errorf("nodes path %s is not a directory", nodesDir)
		}
		entries, rerr := os.ReadDir(nodesDir)
		if rerr != nil {
			return fmt.Errorf("read nodes directory: %w", rerr)
		}
		var certFiles []string
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".crt") {
				certFiles = append(certFiles, entry.Name())
			}
		}
		sort.Strings(certFiles)
		for _, fname := range certFiles {
			p := filepath.Join(nodesDir, fname)
			if fStat, lerr := os.Lstat(p); lerr != nil {
				return fmt.Errorf("stat node certificate %s: %w", fname, lerr)
			} else if fStat.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: %s", errSymlinkPath, fname)
			}
			nodeInfo, ierr := pki.InspectCertFile(p, now)
			if ierr != nil {
				return fmt.Errorf("inspect node certificate %s: %w", fname, ierr)
			}
			certs = append(certs, certInfoToStatus("node", strings.TrimSuffix(fname, ".crt"), p, nodeInfo))
		}
	} else if !errors.Is(nerr, os.ErrNotExist) {
		return fmt.Errorf("stat nodes directory: %w", nerr)
	}

	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(pkiStatusReport{
			PKIDir:       cleanPKIDir,
			InspectedAt:  now.Format(time.RFC3339),
			Certificates: certs,
		})
	}

	fmt.Fprintf(stdout, "pki_dir: %s\n", cleanPKIDir)
	for _, c := range certs {
		fmt.Fprintf(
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
		fmt.Fprintf(stderr, "waygated serve: %v\n", runErr)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintf(stderr, "waygated serve: shutdown error: %v\n", closeErr)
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
