package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/store"
)

func runPKIRevoke(args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) error {
	fs := flag.NewFlagSet("pki revoke", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		configPath string
		serialHex  string
		subjectCN  string
		reason     string
	)
	fs.StringVar(&configPath, "config", "", "Path to waygated JSON config file")
	fs.StringVar(&serialHex, "serial", "", "Hexadecimal serial number of the client certificate to revoke")
	fs.StringVar(&subjectCN, "cn", "", "Optional subject Common Name (agent_id) for operator reference")
	fs.StringVar(&reason, "reason", "", "Optional revocation reason")

	if err := fs.Parse(args); err != nil {
		return usageError{err}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	if strings.TrimSpace(serialHex) == "" {
		return usageError{errors.New("--serial is required")}
	}
	normSerial, err := store.NormalizeCertSerialHex(serialHex)
	if err != nil {
		return usageError{err}
	}

	setFlags := collectSetFlags(fs)
	cfgPath := resolveConfigPath(configPath, setFlags["config"], lookupEnv)
	cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
	if err != nil {
		return err
	}

	ctx := context.Background()
	st, err := openStoreFromConfig(ctx, cfg, cfg.Database.AutoMigrate)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = st.Close() }()

	entry := &store.RevokedCertSerial{
		SerialHex: normSerial,
		SubjectCN: strings.TrimSpace(subjectCN),
		Reason:    strings.TrimSpace(reason),
		RevokedBy: "cli",
	}
	if err := st.RevokeCertSerial(ctx, entry); err != nil {
		return err
	}
	writef(stdout, "revoked certificate serial %s\n", entry.SerialHex)
	return nil
}
