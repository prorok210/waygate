package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
)

const envPreviousMasterKeyPath = "WAYGATE_PREVIOUS_MASTER_KEY_PATH"

func runCrypto(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		writeLine(stderr, "usage: waygated crypto <rotate-key>")
		return 2
	}
	switch args[0] {
	case "rotate-key":
		return handleSubcommandError(stderr, "waygated crypto rotate-key", runCryptoRotateKey(ctx, args[1:], stdout, stderr, lookupEnv))
	default:
		writeLine(stderr, "usage: waygated crypto <rotate-key>")
		return 2
	}
}

type rotateKeyCLIOptions struct {
	configPath  string
	configSet   bool
	masterKey   string
	newKeyFile  string
	prevKeyFile string
	inPlace     bool
	upgradeOnly bool
	dryRun      bool
	jsonOut     bool
}

func parseRotateKeyFlags(args []string, stderr io.Writer) (rotateKeyCLIOptions, error) {
	fs := flag.NewFlagSet("rotate-key", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts rotateKeyCLIOptions
	fs.StringVar(&opts.configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&opts.masterKey, "master-key", "", "Override current master key file path")
	fs.StringVar(&opts.newKeyFile, "new-key-file", "", "Path to new 32-byte master key file (created with 0600 if absent)")
	fs.StringVar(&opts.prevKeyFile, "previous-key-file", "", "Optional previous master key file for dual-key recovery")
	fs.BoolVar(&opts.inPlace, "in-place", false, "Generate a fresh key, rotate all encrypted DB columns, and atomically replace master.key")
	fs.BoolVar(&opts.upgradeOnly, "upgrade-only", false, "Re-encrypt legacy v1/raw rows to v2:<kid> with row-bound AAD using the current master key")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "Verify decryption and round-trip re-encryption without modifying the database or key files")
	fs.BoolVar(&opts.jsonOut, "json", false, "Output structured JSON rotation report")

	if err := fs.Parse(args); err != nil {
		return rotateKeyCLIOptions{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return rotateKeyCLIOptions{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	setFlags := collectSetFlags(fs)
	opts.configSet = setFlags["config"]
	if err := validateRotateKeyMode(opts); err != nil {
		return rotateKeyCLIOptions{}, usageError{err}
	}
	return opts, nil
}

func validateRotateKeyMode(opts rotateKeyCLIOptions) error {
	modes := 0
	if strings.TrimSpace(opts.newKeyFile) != "" {
		modes++
	}
	if opts.inPlace {
		modes++
	}
	if opts.upgradeOnly {
		modes++
	}
	if modes != 1 {
		return errors.New("specify exactly one of --new-key-file, --in-place, or --upgrade-only")
	}
	return nil
}

func runCryptoRotateKey(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	lookupEnv func(string) (string, bool),
) error {
	opts, err := parseRotateKeyFlags(args, stderr)
	if err != nil {
		return err
	}

	cfgPath := resolveConfigPath(opts.configPath, opts.configSet, lookupEnv)
	cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
	if err != nil {
		return err
	}

	masterPath := strings.TrimSpace(opts.masterKey)
	if masterPath == "" {
		masterPath = strings.TrimSpace(cfg.MasterKeyPath)
	}
	if masterPath == "" {
		return errors.New("master_key_path is empty; set --master-key or configure master_key_path")
	}

	oldBox, oldKeyBytes, err := loadOldRotationBox(masterPath, opts.prevKeyFile, lookupEnv)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(oldKeyBytes)

	newBox, newKeyBytes, createdNewKeyFile, err := prepareNewRotationBox(opts, oldKeyBytes)
	if err != nil {
		return err
	}
	defer crypto.SecureZero(newKeyBytes)

	st, err := openStoreFromConfig(ctx, cfg, false)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = st.Close() }()

	staged, err := stageRotationKeyFiles(opts, masterPath, oldBox.KeyID(), oldKeyBytes, newBox.KeyID(), newKeyBytes, createdNewKeyFile)
	if err != nil {
		return err
	}

	report, err := st.RotateEncryptionKey(ctx, oldBox, newBox, store.RotateKeyOptions{DryRun: opts.dryRun})
	if err != nil {
		cleanupStagedRotationKeyFiles(staged)
		return err
	}

	if err := finalizeRotatedKeyFiles(opts, masterPath, staged); err != nil {
		return err
	}

	return writeRotateKeyOutput(stdout, report, opts, masterPath)
}

func loadOldRotationBox(masterPath, prevKeyFlag string, lookupEnv func(string) (string, bool)) (*crypto.Box, []byte, error) {
	currentKey, err := crypto.LoadKey(masterPath)
	if err != nil {
		return nil, nil, fmt.Errorf("load current master key %s: %w", masterPath, err)
	}
	var prevKeys [][]byte
	prevPaths := collectPreviousKeyPaths(prevKeyFlag, lookupEnv)
	for _, p := range prevPaths {
		if p == masterPath {
			continue
		}
		k, loadErr := crypto.LoadKey(p)
		if loadErr != nil {
			crypto.SecureZero(currentKey)
			for _, pk := range prevKeys {
				crypto.SecureZero(pk)
			}
			return nil, nil, fmt.Errorf("load previous master key %s: %w", p, loadErr)
		}
		prevKeys = append(prevKeys, k)
	}
	box, err := crypto.NewBoxWithKeyring(currentKey, prevKeys...)
	for _, pk := range prevKeys {
		crypto.SecureZero(pk)
	}
	if err != nil {
		crypto.SecureZero(currentKey)
		return nil, nil, fmt.Errorf("initialize current crypto box: %w", err)
	}
	return box, currentKey, nil
}

func collectPreviousKeyPaths(flagVal string, lookupEnv func(string) (string, bool)) []string {
	var rawList []string
	if v := strings.TrimSpace(flagVal); v != "" {
		rawList = append(rawList, v)
	}
	if lookupEnv != nil {
		if envVal, ok := lookupEnv(envPreviousMasterKeyPath); ok && strings.TrimSpace(envVal) != "" {
			for _, part := range strings.Split(envVal, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					rawList = append(rawList, trimmed)
				}
			}
		}
	}
	return rawList
}

func prepareNewRotationBox(opts rotateKeyCLIOptions, currentKey []byte) (*crypto.Box, []byte, bool, error) {
	if opts.upgradeOnly {
		cp := append([]byte(nil), currentKey...)
		box, err := crypto.NewBox(cp)
		if err != nil {
			crypto.SecureZero(cp)
			return nil, nil, false, err
		}
		return box, cp, false, nil
	}

	if path := strings.TrimSpace(opts.newKeyFile); path != "" {
		if _, statErr := os.Lstat(path); statErr == nil {
			keyBytes, err := crypto.LoadKey(path)
			if err != nil {
				return nil, nil, false, fmt.Errorf("load new master key %s: %w", path, err)
			}
			box, err := crypto.NewBox(keyBytes)
			if err != nil {
				crypto.SecureZero(keyBytes)
				return nil, nil, false, err
			}
			return box, keyBytes, false, nil
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return nil, nil, false, fmt.Errorf("stat new master key %s: %w", path, statErr)
		}
	}

	keyBytes, err := crypto.GenerateKey()
	if err != nil {
		return nil, nil, false, fmt.Errorf("generate new master key: %w", err)
	}
	box, err := crypto.NewBox(keyBytes)
	if err != nil {
		crypto.SecureZero(keyBytes)
		return nil, nil, false, err
	}
	return box, keyBytes, strings.TrimSpace(opts.newKeyFile) != "", nil
}

type stagedRotationKeyFiles struct {
	backupPath        string
	stagedNewPath     string
	createdNewKeyFile string
}

// stageRotationKeyFiles durably persists the newly generated key (and backup for --in-place)
// with 0600 permissions, O_NOFOLLOW, and fsync BEFORE mutating the database so a crash or
// I/O failure after DB commit can never orphan the database without its new key on disk.
func stageRotationKeyFiles(
	opts rotateKeyCLIOptions,
	masterPath string,
	oldKeyID string,
	oldKeyBytes []byte,
	newKeyID string,
	newKeyBytes []byte,
	createdNewKeyFile bool,
) (stagedRotationKeyFiles, error) {
	if opts.dryRun {
		return stagedRotationKeyFiles{}, nil
	}
	if opts.inPlace {
		backupPath := fmt.Sprintf("%s.prev.%s", masterPath, oldKeyID)
		if err := crypto.SaveKeyAtomic(backupPath, oldKeyBytes); err != nil {
			return stagedRotationKeyFiles{}, fmt.Errorf("write previous master key backup %s: %w", backupPath, err)
		}
		stagedNewPath := fmt.Sprintf("%s.new.%s", masterPath, newKeyID)
		if err := crypto.SaveKeyAtomic(stagedNewPath, newKeyBytes); err != nil {
			return stagedRotationKeyFiles{}, fmt.Errorf("stage new master key %s: %w", stagedNewPath, err)
		}
		return stagedRotationKeyFiles{
			backupPath:    backupPath,
			stagedNewPath: stagedNewPath,
		}, nil
	}
	if createdNewKeyFile {
		if err := crypto.SaveKeyAtomic(opts.newKeyFile, newKeyBytes); err != nil {
			return stagedRotationKeyFiles{}, fmt.Errorf("stage new master key %s: %w", opts.newKeyFile, err)
		}
		return stagedRotationKeyFiles{createdNewKeyFile: opts.newKeyFile}, nil
	}
	return stagedRotationKeyFiles{}, nil
}

func cleanupStagedRotationKeyFiles(staged stagedRotationKeyFiles) {
	if staged.stagedNewPath != "" {
		_ = os.Remove(staged.stagedNewPath)
	}
	if staged.createdNewKeyFile != "" {
		_ = os.Remove(staged.createdNewKeyFile)
	}
}

func finalizeRotatedKeyFiles(opts rotateKeyCLIOptions, masterPath string, staged stagedRotationKeyFiles) error {
	if opts.dryRun || !opts.inPlace {
		return nil
	}
	if info, lerr := os.Lstat(masterPath); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to replace symlink master key %s (database already rotated; staged new key preserved at %s)", masterPath, staged.stagedNewPath)
	}
	if err := os.Rename(staged.stagedNewPath, masterPath); err != nil {
		return fmt.Errorf("promote staged master key %s to %s (database already rotated; move %s to %s manually): %w",
			staged.stagedNewPath, masterPath, staged.stagedNewPath, masterPath, err)
	}
	if dir, err := os.Open(filepath.Dir(masterPath)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func writeRotateKeyOutput(stdout io.Writer, report *store.RotateKeyReport, opts rotateKeyCLIOptions, masterPath string) error {
	if opts.jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}

	mode := "rotated"
	if report.DryRun {
		mode = "dry-run verified"
	}
	writef(stdout, "crypto key %s: old_kid=%s new_kid=%s scanned=%d rotated=%d\n",
		mode, report.OldKeyID, report.NewKeyID, report.TotalScanned, report.TotalRotated)

	cols := make([]string, 0, len(report.Columns))
	for k := range report.Columns {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	for _, col := range cols {
		st := report.Columns[col]
		if st.Scanned == 0 {
			continue
		}
		writef(stdout, "  %-36s scanned=%d rotated=%d already_current=%d\n", col, st.Scanned, st.Rotated, st.AlreadyCurrent)
	}
	if !report.DryRun && strings.TrimSpace(opts.newKeyFile) != "" {
		writef(stdout, "next: update master_key_path to %s (or replace %s) and restart waygated\n", opts.newKeyFile, masterPath)
	}
	if !report.DryRun && opts.inPlace {
		writef(stdout, "next: restart waygated to load rotated %s (previous key backed up as %s.prev.%s)\n", masterPath, masterPath, report.OldKeyID)
	}
	if report.LegacyV1Remaining == 0 {
		writef(stdout, "recommendation: 0 legacy v1 rows remain; you may enable crypto.strict_v2=true (or WAYGATE_CRYPTO_STRICT_V2=true) to reject legacy v1 ciphertexts\n")
	}
	return nil
}

func loadAppCryptoBox(masterPath string, strictV2 bool, lookupEnv func(string) (string, bool)) (*crypto.Box, error) {
	masterKey, err := crypto.LoadOrCreateKey(masterPath)
	if err != nil {
		return nil, fmt.Errorf("waygated: load master key: %w", err)
	}
	defer crypto.SecureZero(masterKey)

	prevPaths := collectPreviousKeyPaths("", lookupEnv)
	if len(prevPaths) == 0 {
		box, err := crypto.NewBox(masterKey)
		if err != nil {
			return nil, fmt.Errorf("waygated: initialize crypto box: %w", err)
		}
		box.SetStrictV2(strictV2)
		return box, nil
	}

	prevKeys := make([][]byte, 0, len(prevPaths))
	defer func() {
		for _, k := range prevKeys {
			crypto.SecureZero(k)
		}
	}()
	for _, p := range prevPaths {
		if p == masterPath {
			continue
		}
		k, loadErr := crypto.LoadKey(p)
		if loadErr != nil {
			return nil, fmt.Errorf("waygated: load previous master key %s: %w", p, loadErr)
		}
		prevKeys = append(prevKeys, k)
	}
	box, err := crypto.NewBoxWithKeyring(masterKey, prevKeys...)
	if err != nil {
		return nil, fmt.Errorf("waygated: initialize crypto keyring: %w", err)
	}
	box.SetStrictV2(strictV2)
	return box, nil
}
