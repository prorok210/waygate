package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/store"
)

const breakGlassActor = "cli:break-glass"

func runAuth(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		writeLine(stderr, "usage: waygated auth <reset-totp|unlock-admin>")
		return 2
	}
	switch args[0] {
	case "reset-totp":
		return handleSubcommandError(stderr, "waygated auth reset-totp", runAuthResetTOTP(ctx, args[1:], stdout, stderr, lookupEnv))
	case "unlock-admin":
		return handleSubcommandError(stderr, "waygated auth unlock-admin", runAuthUnlockAdmin(ctx, args[1:], stdout, stderr, lookupEnv))
	default:
		writeLine(stderr, "usage: waygated auth <reset-totp|unlock-admin>")
		return 2
	}
}

type authBreakGlassFlags struct {
	username   string
	configPath string
	configSet  bool
	jsonOut    bool
}

func parseAuthBreakGlassFlags(subcmd string, args []string, stderr io.Writer) (authBreakGlassFlags, error) {
	fs := flag.NewFlagSet("auth "+subcmd, flag.ContinueOnError)
	fs.SetOutput(stderr)

	var v authBreakGlassFlags
	fs.StringVar(&v.username, "username", "", "Target admin username")
	fs.StringVar(&v.configPath, "config", "", "Path to waygated JSON config file")
	fs.BoolVar(&v.jsonOut, "json", false, "Output structured JSON result")

	if err := fs.Parse(args); err != nil {
		return authBreakGlassFlags{}, usageError{err}
	}
	if fs.NArg() > 0 {
		return authBreakGlassFlags{}, usageError{fmt.Errorf("unexpected positional arguments: %v", fs.Args())}
	}
	cleanUser, err := auth.ValidateAdminUsername(v.username)
	if err != nil {
		return authBreakGlassFlags{}, usageError{errors.New("valid --username is required")}
	}
	v.username = cleanUser
	setFlags := collectSetFlags(fs)
	v.configSet = setFlags["config"]
	return v, nil
}

func openBreakGlassStore(ctx context.Context, v authBreakGlassFlags, lookupEnv func(string) (string, bool)) (*store.Store, error) {
	cfgPath := resolveConfigPath(v.configPath, v.configSet, lookupEnv)
	cfg, err := config.LoadWithEnv(cfgPath, lookupEnv)
	if err != nil {
		return nil, err
	}
	st, err := openStoreFromConfig(ctx, cfg, false)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return st, nil
}

func runAuthResetTOTP(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	lookupEnv func(string) (string, bool),
) error {
	v, err := parseAuthBreakGlassFlags("reset-totp", args, stderr)
	if err != nil {
		return err
	}
	st, err := openBreakGlassStore(ctx, v, lookupEnv)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	res, err := executeBreakGlassResetTOTP(ctx, st, v.username)
	if err != nil {
		return err
	}
	if v.jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(res)
	}
	writef(stdout, "reset TOTP for admin %q (id=%d, sessions_revoked=%d)\n", res.Username, res.AdminID, res.SessionsRevoked)
	return nil
}

func runAuthUnlockAdmin(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
	lookupEnv func(string) (string, bool),
) error {
	v, err := parseAuthBreakGlassFlags("unlock-admin", args, stderr)
	if err != nil {
		return err
	}
	st, err := openBreakGlassStore(ctx, v, lookupEnv)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	res, err := executeBreakGlassUnlockAdmin(ctx, st, v.username)
	if err != nil {
		return err
	}
	if v.jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(res)
	}
	writef(stdout, "unlocked admin %q (id=%d, expired_sessions_pruned=%d)\n", res.Username, res.AdminID, res.ExpiredSessionsPruned)
	return nil
}

type breakGlassResetTOTPResult struct {
	OK              bool   `json:"ok"`
	AdminID         int64  `json:"admin_id"`
	Username        string `json:"username"`
	SessionsRevoked int64  `json:"sessions_revoked"`
}

type breakGlassUnlockAdminResult struct {
	OK                    bool   `json:"ok"`
	AdminID               int64  `json:"admin_id"`
	Username              string `json:"username"`
	ExpiredSessionsPruned int64  `json:"expired_sessions_pruned"`
	Notified              bool   `json:"notified"`
}

func executeBreakGlassResetTOTP(ctx context.Context, st *store.Store, username string) (*breakGlassResetTOTPResult, error) {
	adm, err := st.GetAdminByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("admin %q not found", username)
		}
		return nil, err
	}
	revoked, err := st.UpdateAdminTOTPAndRotateSession(ctx, adm.ID, "", false, "[]", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("reset TOTP: %w", err)
	}
	_ = st.NotifyAdminUnlock(ctx, adm.Username)
	audit := auth.NewAuditLogger(st, nil)
	if err := audit.Record(ctx, breakGlassActor, "auth.break_glass.reset_totp", "admin", strconv.FormatInt(adm.ID, 10), map[string]any{
		"username":         adm.Username,
		"sessions_revoked": revoked,
	}); err != nil {
		return nil, fmt.Errorf("record audit log: %w", err)
	}
	return &breakGlassResetTOTPResult{
		OK:              true,
		AdminID:         adm.ID,
		Username:        adm.Username,
		SessionsRevoked: revoked,
	}, nil
}

func executeBreakGlassUnlockAdmin(ctx context.Context, st *store.Store, username string) (*breakGlassUnlockAdminResult, error) {
	adm, err := st.GetAdminByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("admin %q not found", username)
		}
		return nil, err
	}
	pruned, _ := st.DeleteExpiredSessions(ctx, time.Now().UTC())
	notifyErr := st.NotifyAdminUnlock(ctx, adm.Username)
	audit := auth.NewAuditLogger(st, nil)
	if err := audit.Record(ctx, breakGlassActor, "auth.break_glass.unlock_admin", "admin", strconv.FormatInt(adm.ID, 10), map[string]any{
		"username": adm.Username,
		"notified": notifyErr == nil,
	}); err != nil {
		return nil, fmt.Errorf("record audit log: %w", err)
	}
	return &breakGlassUnlockAdminResult{
		OK:                    true,
		AdminID:               adm.ID,
		Username:              adm.Username,
		ExpiredSessionsPruned: pruned,
		Notified:              notifyErr == nil,
	}, nil
}
