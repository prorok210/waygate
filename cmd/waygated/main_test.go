package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/web"
)

func noEnv(string) (string, bool) { return "", false }

func randomTestPassword(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return "Pw-" + base64.RawURLEncoding.EncodeToString(buf)
}

func writeTestConfigFile(t *testing.T, dir string, cfg map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	p := filepath.Join(dir, "waygated.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return p
}

func TestVersionSubcommand(t *testing.T) {
	for _, flagArg := range []string{"version", "--version", "-v"} {
		var out, errBuf bytes.Buffer
		code := run([]string{flagArg}, nil, &out, &errBuf, noEnv)
		if code != 0 {
			t.Fatalf("%s exited %d, stderr=%s", flagArg, code, errBuf.String())
		}
		wantEmbed := fmt.Sprintf("web_embedded=%t", web.Embedded())
		if !strings.Contains(out.String(), "waygated") || !strings.Contains(out.String(), wantEmbed) {
			t.Fatalf("%s output = %q, want waygated and %s", flagArg, out.String(), wantEmbed)
		}
	}

	// Extra arguments rejected fail-closed.
	var out, errBuf bytes.Buffer
	if code := run([]string{"version", "extra"}, nil, &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("version extra exited %d, want 2", code)
	}
	if code := run(nil, nil, &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("empty args exited %d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "usage: waygated <version|pki|admin|backup|serve>") {
		t.Fatalf("unexpected usage string: %q", errBuf.String())
	}
	if code := run([]string{"unknown-cmd"}, nil, &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("unknown cmd exited %d, want 2", code)
	}
}

func TestPKIInitAndIssueNodeCLI(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")
	outDir := filepath.Join(dir, "issued")

	// 1. pki init creates 0700 dir and 0600 CA + waygated client credentials.
	var out, errBuf bytes.Buffer
	code := run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv)
	if code != 0 {
		t.Fatalf("pki init failed (%d): %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "PRIVATE KEY") {
		t.Fatalf("pki init leaked private key in stdout")
	}

	dirInfo, err := os.Stat(pkiDir)
	if err != nil {
		t.Fatalf("stat pkiDir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("pkiDir mode = %04o, want 0700", dirInfo.Mode().Perm())
	}
	for _, name := range []string{"ca.crt", "ca.key", "waygated.crt", "waygated.key"} {
		fi, err := os.Stat(filepath.Join(pkiDir, name))
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %04o, want 0600", name, fi.Mode().Perm())
		}
	}

	ca1, err := pki.LoadCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	if err != nil {
		t.Fatalf("LoadCA: %v", err)
	}

	// 2. Re-running pki init without --force refuses to overwrite existing CA.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected pki init without --force to fail when CA exists")
	}
	if !strings.Contains(errBuf.String(), "--force") {
		t.Fatalf("expected --force guidance, got %q", errBuf.String())
	}

	// 3. Re-running pki init with --force regenerates CA cleanly.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"pki", "init", "--pki-dir", pkiDir, "--force"}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("pki init --force failed (%d): %s", code, errBuf.String())
	}
	ca2, err := pki.LoadCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	if err != nil {
		t.Fatalf("LoadCA after --force: %v", err)
	}
	if ca1.Cert.SerialNumber.Cmp(ca2.Cert.SerialNumber) == 0 {
		t.Fatalf("expected new CA serial after --force")
	}

	// 4. pki issue-node issues ECDSA P-256 node cert with IP + DNS SANs.
	out.Reset()
	errBuf.Reset()
	code = run([]string{
		"pki", "issue-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--ip", "127.0.0.1,10.250.0.1",
		"--ip", "fd00:db8::1",
		"--dns", "exit-1.example.com",
	}, nil, &out, &errBuf, noEnv)
	if code != 0 {
		t.Fatalf("pki issue-node failed (%d): %s", code, errBuf.String())
	}

	nodeCertPath := filepath.Join(outDir, "exit-1.crt")
	nodeKeyPath := filepath.Join(outDir, "exit-1.key")
	nodeCK, err := pki.LoadCertKey(nodeCertPath, nodeKeyPath)
	if err != nil {
		t.Fatalf("LoadCertKey(exit-1): %v", err)
	}
	if nodeCK.Cert.Subject.CommonName != "exit-1" {
		t.Fatalf("node cert CN = %q, want exit-1", nodeCK.Cert.Subject.CommonName)
	}
	if len(nodeCK.Cert.IPAddresses) != 3 || len(nodeCK.Cert.DNSNames) != 1 || nodeCK.Cert.DNSNames[0] != "exit-1.example.com" {
		t.Fatalf("unexpected SANs: ips=%v dns=%v", nodeCK.Cert.IPAddresses, nodeCK.Cert.DNSNames)
	}

	// Verify ServerTLSConfigFromFiles + ClientTLSConfigFromFiles accept these CLI-issued certs.
	if _, err := pki.ServerTLSConfigFromFiles(filepath.Join(pkiDir, "ca.crt"), nodeCertPath, nodeKeyPath, pki.DefaultClientCN); err != nil {
		t.Fatalf("ServerTLSConfigFromFiles: %v", err)
	}
	if _, err := pki.ClientTLSConfigFromFiles(
		filepath.Join(pkiDir, "ca.crt"),
		filepath.Join(pkiDir, "waygated.crt"),
		filepath.Join(pkiDir, "waygated.key"),
		"127.0.0.1",
	); err != nil {
		t.Fatalf("ClientTLSConfigFromFiles: %v", err)
	}

	// 5. Reject symlink PKI paths and unsafe node names / invalid IPs.
	symPKI := filepath.Join(dir, "sym-pki")
	if err := os.Symlink(pkiDir, symPKI); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if code := run([]string{"pki", "init", "--pki-dir", symPKI, "--force"}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink pki-dir to be rejected")
	}
	for _, badArgs := range [][]string{
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "../escape", "--ip", "127.0.0.1"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1", "--ip", "not-an-ip"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1", "--ip", "127.0.0.1", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		if code := run(badArgs, nil, &out, &errBuf, noEnv); code == 0 {
			t.Fatalf("expected bad args %v to fail", badArgs)
		}
	}
}

func TestAdminInitAndResetPasswordCLI(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfgPath := writeTestConfigFile(t, dir, map[string]any{
		"data_dir": dataDir,
	})

	pwd1 := randomTestPassword(t)
	pwd2 := randomTestPassword(t)

	// 1. Plaintext --password CLI flag MUST NOT exist (fails closed with exit 2).
	var out, errBuf bytes.Buffer
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password", pwd1}, nil, &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("expected --password flag to be rejected with exit 2, got %d", code)
	}

	// 2. Non-interactive stdin without --password-stdin or --password-file fails closed.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin"}, strings.NewReader(pwd1+"\n"), &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("expected non-interactive stdin without flag to fail with exit 2, got %d", code)
	}

	// 3. Mutually exclusive --password-stdin and --password-file rejected.
	pwdFile := filepath.Join(dir, "pwd.txt")
	if err := os.WriteFile(pwdFile, []byte(pwd1+"\n"), 0o600); err != nil {
		t.Fatalf("write pwdFile: %v", err)
	}
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin", "--password-file", pwdFile}, strings.NewReader(pwd1+"\n"), &out, &errBuf, noEnv); code != 2 {
		t.Fatalf("expected mutually exclusive password flags to fail with exit 2, got %d", code)
	}

	// 4. Reject insecurely permissioned password file (0644) and symlink password file.
	badPermFile := filepath.Join(dir, "pwd-world.txt")
	if err := os.WriteFile(badPermFile, []byte(pwd1+"\n"), 0o600); err != nil {
		t.Fatalf("write badPermFile: %v", err)
	}
	if err := os.Chmod(badPermFile, 0o644); err != nil {
		t.Fatalf("chmod 0644: %v", err)
	}
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", badPermFile}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected 0644 password file to be rejected")
	}

	symPwdFile := filepath.Join(dir, "pwd-sym.txt")
	if err := os.Symlink(pwdFile, symPwdFile); err != nil {
		t.Fatalf("symlink pwdFile: %v", err)
	}
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", symPwdFile}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink password file to be rejected")
	}

	// 5. Reject weak password (< 12 chars).
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin"}, strings.NewReader("short\n"), &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected weak password to be rejected")
	}

	// 6. admin init succeeds with --password-file (0600), creates master.key (0600) & DB + slot 0.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", pwdFile}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), pwd1) {
		t.Fatalf("admin init output leaked password")
	}

	keyInfo, err := os.Stat(filepath.Join(dataDir, "master.key"))
	if err != nil {
		t.Fatalf("stat master.key: %v", err)
	}
	if keyInfo.Mode().Perm() != 0o600 {
		t.Fatalf("master.key mode = %04o, want 0600", keyInfo.Mode().Perm())
	}

	// Verify Argon2id hash stored and create a live session to verify reset-password revokes it.
	st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	ctx := context.Background()
	adm, err := st.GetAdminByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAdminByUsername: %v", err)
	}
	if !strings.HasPrefix(adm.PasswordHash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected password hash format: %q", adm.PasswordHash)
	}
	if ok, err := auth.VerifyPassword(pwd1, adm.PasswordHash); err != nil || !ok {
		t.Fatalf("VerifyPassword(pwd1) = (%v, %v), want (true, nil)", ok, err)
	}
	if _, err := st.GetEgressSlot(ctx, 0); err != nil {
		t.Fatalf("expected default egress slot 0 to be seeded, got %v", err)
	}

	rawTok, err := crypto.RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	if err := st.CreateSession(ctx, &store.Session{
		AdminID:   adm.ID,
		TokenHash: auth.HashToken(rawTok),
		CSRFToken: "test-csrf-token",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	_ = st.Close()

	// 7. admin reset-password via --password-stdin rotates hash AND revokes all sessions.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"admin", "reset-password", "--config", cfgPath, "--username", "admin", "--password-stdin"}, strings.NewReader(pwd2+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin reset-password failed (%d): %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), pwd2) {
		t.Fatalf("admin reset-password leaked password")
	}

	st, err = store.Open(filepath.Join(dataDir, "waygate.db"))
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer func() { _ = st.Close() }()

	admAfter, err := st.GetAdminByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAdminByUsername after reset: %v", err)
	}
	if ok, _ := auth.VerifyPassword(pwd1, admAfter.PasswordHash); ok {
		t.Fatalf("old password still accepted after reset")
	}
	if ok, err := auth.VerifyPassword(pwd2, admAfter.PasswordHash); err != nil || !ok {
		t.Fatalf("new password rejected after reset: (%v, %v)", ok, err)
	}
	sessions, err := st.ListSessionsByAdminID(ctx, admAfter.ID)
	if err != nil {
		t.Fatalf("ListSessionsByAdminID: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("expected all sessions revoked on password reset, found %d", len(sessions))
	}

	// 8. Resetting non-existent admin fails closed.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"admin", "reset-password", "--config", cfgPath, "--username", "nobody", "--password-stdin"}, strings.NewReader(pwd2+"\n"), &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected reset-password for missing admin to fail")
	}
}

func TestServeFailClosedBadConfigAndPartialPKI(t *testing.T) {
	dir := t.TempDir()

	// 1. Public admin_listen rejected.
	pubCfg := writeTestConfigFile(t, dir, map[string]any{
		"data_dir":     filepath.Join(dir, "d1"),
		"admin_listen": "0.0.0.0:8090",
		"sub_listen":   "127.0.0.1:8091",
	})
	var out, errBuf bytes.Buffer
	if code := runServe(context.Background(), []string{"--config", pubCfg}, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected public admin_listen to fail closed")
	}

	// 2. Equal admin_listen and sub_listen rejected.
	eqCfg := writeTestConfigFile(t, dir, map[string]any{
		"data_dir":     filepath.Join(dir, "d2"),
		"admin_listen": "127.0.0.1:8090",
		"sub_listen":   "127.0.0.1:8090",
	})
	if code := runServe(context.Background(), []string{"--config", eqCfg}, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected equal admin_listen and sub_listen to fail closed")
	}

	// 3. Symlink config rejected.
	symCfg := filepath.Join(dir, "sym-config.json")
	if err := os.Symlink(eqCfg, symCfg); err != nil {
		t.Fatalf("symlink config: %v", err)
	}
	if code := runServe(context.Background(), []string{"--config", symCfg}, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink config to fail closed")
	}

	// 4. Unknown field rejected.
	unkCfg := writeTestConfigFile(t, dir, map[string]any{
		"unknown_field": true,
	})
	if code := runServe(context.Background(), []string{"--config", unkCfg}, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected unknown config field to fail closed")
	}

	// 5. Partial PKI (ca.crt present without waygated.key) fails closed at NewApp.
	partialDataDir := filepath.Join(dir, "partial-pki")
	partialPKI := filepath.Join(partialDataDir, "pki")
	if err := os.MkdirAll(partialPKI, 0o700); err != nil {
		t.Fatalf("mkdir partialPKI: %v", err)
	}
	if err := os.WriteFile(filepath.Join(partialPKI, "ca.crt"), []byte("not-a-cert"), 0o600); err != nil {
		t.Fatalf("write partial ca.crt: %v", err)
	}
	cfgPartial := config.Default()
	cfgPartial.DataDir = partialDataDir
	cfgPartial.DBPath = filepath.Join(partialDataDir, "waygate.db")
	cfgPartial.MasterKeyPath = filepath.Join(partialDataDir, "master.key")
	cfgPartial.PKIDir = partialPKI
	if _, err := NewApp(&cfgPartial); err == nil {
		t.Fatalf("expected partial/corrupted PKI to fail closed in NewApp")
	}

	// 5b. Symlink pki_dir fails closed at NewApp even when empty.
	emptyTarget := filepath.Join(dir, "empty-pki-target")
	if err := os.MkdirAll(emptyTarget, 0o700); err != nil {
		t.Fatalf("mkdir emptyTarget: %v", err)
	}
	symPKIDir := filepath.Join(dir, "sym-pki-dir")
	if err := os.Symlink(emptyTarget, symPKIDir); err != nil {
		t.Fatalf("symlink pki dir: %v", err)
	}
	cfgSymPKI := config.Default()
	cfgSymPKI.DataDir = filepath.Join(dir, "sym-pki-data")
	cfgSymPKI.DBPath = filepath.Join(cfgSymPKI.DataDir, "waygate.db")
	cfgSymPKI.MasterKeyPath = filepath.Join(cfgSymPKI.DataDir, "master.key")
	cfgSymPKI.PKIDir = symPKIDir
	if _, err := NewApp(&cfgSymPKI); err == nil {
		t.Fatalf("expected symlink pki_dir to fail closed in NewApp")
	}

	// 6. Completely uninitialized PKI allows App boot, and agent RPC fails closed cleanly.
	freshDataDir := filepath.Join(dir, "fresh-no-pki")
	cfgFresh := config.Default()
	cfgFresh.DataDir = freshDataDir
	cfgFresh.DBPath = filepath.Join(freshDataDir, "waygate.db")
	cfgFresh.MasterKeyPath = filepath.Join(freshDataDir, "master.key")
	cfgFresh.PKIDir = filepath.Join(freshDataDir, "pki")

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen admin: %v", err)
	}
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		t.Fatalf("listen sub: %v", err)
	}

	app, err := NewApp(&cfgFresh, WithListeners(adminLn, subLn))
	if err != nil {
		t.Fatalf("NewApp without PKI failed unexpectedly: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("App.Start: %v", err)
	}
	if err := app.Start(ctx); err == nil {
		t.Fatalf("expected second Start to fail")
	}
	if _, err := app.Syncer().SyncNode(ctx, 1); err == nil {
		t.Fatalf("expected SyncNode without PKI/node to fail closed")
	}
	// Idempotent Close.
	if err := app.Close(ctx); err != nil {
		t.Fatalf("App.Close: %v", err)
	}
	if err := app.Close(ctx); err != nil {
		t.Fatalf("second App.Close should be nil, got %v", err)
	}
}

func TestSecureCookiesAndAdapters(t *testing.T) {
	t.Run("secure_cookies_policy", func(t *testing.T) {
		pwd := randomTestPassword(t)
		loginPayload, err := json.Marshal(map[string]string{
			"username": "admin",
			"password": pwd,
		})
		if err != nil {
			t.Fatalf("marshal login payload: %v", err)
		}

		for _, tc := range []struct {
			name       string
			policy     string
			useTLS     bool
			wantSecure bool
		}{
			{name: "always_http", policy: "always", useTLS: false, wantSecure: true},
			{name: "never_tls", policy: "never", useTLS: true, wantSecure: false},
			{name: "auto_http", policy: "auto", useTLS: false, wantSecure: false},
			{name: "auto_tls", policy: "auto", useTLS: true, wantSecure: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dataDir := filepath.Join(t.TempDir(), "data")
				cfg := config.Default()
				cfg.DataDir = dataDir
				cfg.DBPath = filepath.Join(dataDir, "waygate.db")
				cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
				cfg.PKIDir = filepath.Join(dataDir, "pki")
				cfg.SecureCookies = tc.policy

				app, err := NewApp(&cfg)
				if err != nil {
					t.Fatalf("NewApp(%s): %v", tc.policy, err)
				}
				t.Cleanup(func() { _ = app.Close(context.Background()) })

				if _, err := app.authMgr.CreateAdmin(context.Background(), "admin", pwd); err != nil {
					t.Fatalf("CreateAdmin: %v", err)
				}

				req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginPayload))
				req.Header.Set("Content-Type", "application/json")
				if tc.useTLS {
					req.TLS = &tls.ConnectionState{}
				}
				rec := httptest.NewRecorder()
				app.adminServer.Handler.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("login status = %d, want 200; body=%s", rec.Code, rec.Body.String())
				}

				rawCookies := rec.Header().Values("Set-Cookie")
				if len(rawCookies) < 2 {
					t.Fatalf("expected session + csrf Set-Cookie headers, got %v", rawCookies)
				}
				for _, sc := range rawCookies {
					count := strings.Count(strings.ToLower(sc), "; secure")
					if tc.wantSecure && count != 1 {
						t.Fatalf("policy=%s tls=%t expected exactly one Secure attribute, got %q", tc.policy, tc.useTLS, sc)
					}
					if !tc.wantSecure && strings.Contains(strings.ToLower(sc), "secure") {
						t.Fatalf("policy=%s tls=%t expected no Secure attribute, got %q", tc.policy, tc.useTLS, sc)
					}
				}
			})
		}
	})

	t.Run("shared_provider_http_client", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "data")
		cfg := config.Default()
		cfg.DataDir = dataDir
		cfg.DBPath = filepath.Join(dataDir, "waygate.db")
		cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
		cfg.PKIDir = filepath.Join(dataDir, "pki")

		app, err := NewApp(&cfg)
		if err != nil {
			t.Fatalf("NewApp: %v", err)
		}
		if app.providerHTTPClient == nil {
			t.Fatalf("expected App.providerHTTPClient to be initialized")
		}

		// Verify ProviderResolver injects the shared httpClient into every resolved provider
		// instead of allocating a fresh transport per ResolveProvider call.
		var calls atomic.Int32
		sharedRT := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			calls.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(
					`{"success":true,"errors":[],"result":[{"id":"r1","type":"A","name":"exit.example.com","content":"198.51.100.10","ttl":120,"proxied":false}]}`,
				)),
				Request: req,
			}, nil
		})
		sharedClient := &http.Client{Transport: sharedRT, Timeout: 5 * time.Second}

		encCfg, err := app.box.EncryptString(`{"api_token":"test-cf-token-shared-rt","zone_id":"zone-example-01"}`)
		if err != nil {
			t.Fatalf("EncryptString: %v", err)
		}
		prov := &store.Provider{
			Name:      "cf-shared",
			Kind:      ipmgmt.ProviderKindCloudflare,
			ConfigEnc: encCfg,
		}
		if err := app.store.CreateProvider(context.Background(), prov); err != nil {
			t.Fatalf("CreateProvider: %v", err)
		}

		resolver := &ipProviderResolverAdapter{
			store:      app.store,
			box:        app.box,
			httpClient: sharedClient,
		}
		for i := 0; i < 2; i++ {
			resolved, err := resolver.ResolveProvider(context.Background(), prov.ID)
			if err != nil {
				t.Fatalf("ResolveProvider(%d): %v", i, err)
			}
			dnsProv, ok := resolved.(ipmgmt.DNSProvider)
			if !ok {
				t.Fatalf("expected DNSProvider, got %T", resolved)
			}
			// Trigger GET + PUT against our shared RoundTripper to prove sharedClient was wired.
			_, _ = dnsProv.UpdateRecords(context.Background(), ipmgmt.DNSUpdateRequest{
				Records: []ipmgmt.DNSRecord{{Type: "A", Name: "exit.example.com", Content: "203.0.113.10"}},
			})
		}
		if calls.Load() < 2 {
			t.Fatalf("expected shared RoundTripper to serve provider requests, calls=%d", calls.Load())
		}

		if err := app.Close(context.Background()); err != nil {
			t.Fatalf("App.Close: %v", err)
		}
	})

	t.Run("upstream_adapter_label_forwarding", func(t *testing.T) {
		ctx := context.Background()
		dataDir := filepath.Join(t.TempDir(), "data")
		st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		key, err := crypto.LoadOrCreateKey(filepath.Join(dataDir, "master.key"))
		if err != nil {
			t.Fatalf("LoadOrCreateKey: %v", err)
		}
		box, err := crypto.NewBox(key)
		crypto.SecureZero(key)
		if err != nil {
			t.Fatalf("NewBox: %v", err)
		}
		authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
		if err != nil {
			t.Fatalf("auth.NewManager: %v", err)
		}

		reconciler := &stubClusterReconciler{}
		prober := &stubExitProber{}
		mgr, err := upstream.NewManager(upstream.ManagerConfig{
			Repo:            &upstreamRepoAdapter{store: st},
			Cipher:          box,
			Prober:          prober,
			Reconciler:      reconciler,
			Audit:           authMgr.Audit(),
			DefaultProbeURL: "http://198.51.100.99/ip",
		})
		if err != nil {
			t.Fatalf("upstream.NewManager: %v", err)
		}
		adapter := &upstreamServiceAdapter{mgr: mgr, store: st, audit: authMgr.Audit()}

		created, err := adapter.CreateUpstream(ctx, "admin", 1, "socks-us", "socks5://203.0.113.50:1080#socks-us")
		if err != nil {
			t.Fatalf("CreateUpstream: %v", err)
		}
		if _, err := adapter.ProbeUpstream(ctx, 1, created.ID, "http://198.51.100.99/ip"); err != nil {
			t.Fatalf("ProbeUpstream: %v", err)
		}

		lblApply := "US Residential"
		applied, err := adapter.ApplyUpstream(ctx, "admin", 1, created.ID, upstream.ApplyOptions{Label: &lblApply})
		if err != nil {
			t.Fatalf("ApplyUpstream with label: %v", err)
		}
		if applied.Label != lblApply {
			t.Fatalf("applied slot label = %q, want %q", applied.Label, lblApply)
		}

		lblMode := "Direct Fallback"
		switched, err := adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeDirect, upstream.SetModeOptions{Label: &lblMode})
		if err != nil {
			t.Fatalf("SetSlotModeWithOptions: %v", err)
		}
		if switched.Mode != upstream.SlotModeDirect || switched.Label != lblMode {
			t.Fatalf("switched slot = (%q, %q), want (%q, %q)", switched.Mode, switched.Label, upstream.SlotModeDirect, lblMode)
		}

		// Reconcile failure must atomically revert both mode and label.
		reconciler.failNext = true
		lblFailed := "Should Revert"
		if _, err := adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeBlackhole, upstream.SetModeOptions{Label: &lblFailed}); err == nil {
			t.Fatalf("expected SetSlotModeWithOptions to fail when reconcile fails")
		}
		reverted, err := st.GetEgressSlot(ctx, 1)
		if err != nil {
			t.Fatalf("GetEgressSlot after revert: %v", err)
		}
		if reverted.Mode != upstream.SlotModeDirect || reverted.Label != lblMode {
			t.Fatalf("reverted slot = (%q, %q), want (%q, %q)", reverted.Mode, reverted.Label, upstream.SlotModeDirect, lblMode)
		}

		// Clearing label explicitly to "" must persist rather than retaining stale label.
		emptyLbl := ""
		cleared, err := adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeBlackhole, upstream.SetModeOptions{Label: &emptyLbl})
		if err != nil {
			t.Fatalf("SetSlotModeWithOptions(clear label): %v", err)
		}
		if cleared.Label != "" {
			t.Fatalf("cleared slot label = %q, want empty", cleared.Label)
		}
	})

	// Verify helper error sentinel stays clear.
	if !errors.Is(errPKINotInitialized, errPKINotInitialized) {
		t.Fatalf("unexpected sentinel error behavior")
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type stubExitProber struct{}

func (stubExitProber) ProbeOutbound(_ context.Context, _ json.RawMessage, _ string, _ time.Duration) (upstream.ProbeResult, error) {
	return upstream.ProbeResult{OK: true, RTTMs: 12, EgressIP: "203.0.113.50", ProbedAt: time.Now().UTC()}, nil
}

type stubClusterReconciler struct {
	failNext bool
}

func (r *stubClusterReconciler) ReconcileCluster(_ context.Context) error {
	if r.failNext {
		r.failNext = false
		return errors.New("simulated reconcile error")
	}
	return nil
}

func TestBackupCLI(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfgPath := writeTestConfigFile(t, dir, map[string]any{
		"data_dir": dataDir,
	})

	// Seed database with admin, user, and node data.
	adminPwd := randomTestPassword(t)
	var out, errBuf bytes.Buffer
	if code := run([]string{
		"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin",
	}, strings.NewReader(adminPwd+"\n"), &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("admin init failed (%d): %s", code, errBuf.String())
	}

	dbPath := filepath.Join(dataDir, "waygate.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	ctx := context.Background()
	if err := st.CreateUser(ctx, &store.User{
		Username:             "backup-alice",
		VLESSUUID:            "11111111-2222-4333-8444-555555555555",
		SubToken:             "subtok_backup_alice_0001",
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         0,
		AllowDirect:          true,
	}); err != nil {
		_ = st.Close()
		t.Fatalf("CreateUser: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close seeded store: %v", err)
	}

	// 1. Help flag exits 0; missing --out or extra positional args exit 2.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"backup", "--help"}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("backup --help exited %d, want 0", code)
	}
	for _, badArgs := range [][]string{
		{"backup", "--config", cfgPath},
		{"backup", "--config", cfgPath, "--out", filepath.Join(dir, "x.db"), "extra"},
		{"backup", "--db", "", "--out", filepath.Join(dir, "x.db")},
		{"backup", "--config", cfgPath, "--out", ":memory:"},
		{"backup", "--db", ":memory:", "--out", filepath.Join(dir, "x.db")},
	} {
		out.Reset()
		errBuf.Reset()
		if code := run(badArgs, nil, &out, &errBuf, noEnv); code != 2 {
			t.Fatalf("backup %v exited %d, want 2 (stderr=%q)", badArgs, code, errBuf.String())
		}
	}

	// 2. Backup via --config creates 0700 parent dir + 0600 valid SQLite snapshot containing persisted data.
	backupDir := filepath.Join(dir, "backups")
	backupPath := filepath.Join(backupDir, "waygate-snap.db")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"backup", "--config", cfgPath, "--out", backupPath}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("backup via --config failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), backupPath) || !strings.Contains(out.String(), "bytes") {
		t.Fatalf("backup stdout missing path/size confirmation: %q", out.String())
	}
	if strings.Contains(out.String(), adminPwd) || strings.Contains(out.String(), "argon2id") {
		t.Fatalf("backup stdout leaked secret material: %q", out.String())
	}

	bDirInfo, err := os.Stat(backupDir)
	if err != nil {
		t.Fatalf("stat backupDir: %v", err)
	}
	if bDirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("backupDir mode = %04o, want 0700", bDirInfo.Mode().Perm())
	}
	bFileInfo, err := os.Lstat(backupPath)
	if err != nil {
		t.Fatalf("lstat backupPath: %v", err)
	}
	if bFileInfo.Mode()&os.ModeSymlink != 0 || !bFileInfo.Mode().IsRegular() {
		t.Fatalf("backup file is not a regular file: mode=%v", bFileInfo.Mode())
	}
	if bFileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("backup file mode = %04o, want 0600", bFileInfo.Mode().Perm())
	}
	if bFileInfo.Size() == 0 {
		t.Fatalf("backup file is empty")
	}

	restored, err := store.Open(backupPath)
	if err != nil {
		t.Fatalf("store.Open(backupPath): %v", err)
	}
	adm, err := restored.GetAdminByUsername(ctx, "admin")
	if err != nil || adm.Username != "admin" {
		_ = restored.Close()
		t.Fatalf("restored admin lookup failed: %+v (err=%v)", adm, err)
	}
	usr, err := restored.GetUserByUsername(ctx, "backup-alice")
	if err != nil || usr.SubToken != "subtok_backup_alice_0001" {
		_ = restored.Close()
		t.Fatalf("restored user lookup failed: %+v (err=%v)", usr, err)
	}
	if _, err := restored.GetEgressSlot(ctx, 0); err != nil {
		_ = restored.Close()
		t.Fatalf("restored egress slot 0 missing: %v", err)
	}
	_ = restored.Close()

	// 3. Backup via --db works cleanly without --config.
	backupPath2 := filepath.Join(backupDir, "waygate-db-flag.db")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"backup", "--db", dbPath, "--out", backupPath2}, nil, &out, &errBuf, noEnv); code != 0 {
		t.Fatalf("backup via --db failed (%d): %s", code, errBuf.String())
	}
	fi2, err := os.Lstat(backupPath2)
	if err != nil || fi2.Mode().Perm() != 0o600 || fi2.Size() == 0 {
		t.Fatalf("unexpected --db backup file: info=%v err=%v", fi2, err)
	}

	// 4. Reject symlink destination (both existing target and dangling) and symlink ancestor dir.
	realTarget := filepath.Join(dir, "keep-untouched.txt")
	if err := os.WriteFile(realTarget, []byte("sentinel-data"), 0o600); err != nil {
		t.Fatalf("write realTarget: %v", err)
	}
	symDest := filepath.Join(backupDir, "sym-dest.db")
	if err := os.Symlink(realTarget, symDest); err != nil {
		t.Fatalf("symlink symDest: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"backup", "--config", cfgPath, "--out", symDest}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink destination file to be rejected")
	}
	gotSentinel, err := os.ReadFile(realTarget)
	if err != nil || string(gotSentinel) != "sentinel-data" {
		t.Fatalf("symlink destination target was modified: %q (err=%v)", string(gotSentinel), err)
	}

	danglingDest := filepath.Join(backupDir, "dangling-dest.db")
	if err := os.Symlink(filepath.Join(dir, "does-not-exist.db"), danglingDest); err != nil {
		t.Fatalf("symlink danglingDest: %v", err)
	}
	if code := run([]string{"backup", "--config", cfgPath, "--out", danglingDest}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected dangling symlink destination to be rejected")
	}

	symDir := filepath.Join(dir, "sym-backup-dir")
	if err := os.Symlink(backupDir, symDir); err != nil {
		t.Fatalf("symlink symDir: %v", err)
	}
	if code := run([]string{"backup", "--config", cfgPath, "--out", filepath.Join(symDir, "snap.db")}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink ancestor directory to be rejected")
	}

	// 5. Reject destination equal to live DB, missing source DB (without creating it!), and symlink source DB.
	if code := run([]string{"backup", "--config", cfgPath, "--out", dbPath}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected backup onto live db path to be rejected")
	}

	missingDB := filepath.Join(dir, "missing", "nonexistent.db")
	if code := run([]string{"backup", "--db", missingDB, "--out", filepath.Join(backupDir, "from-missing.db")}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected missing source DB to fail closed")
	}
	if _, statErr := os.Lstat(missingDB); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("backup unexpectedly created missing source DB: statErr=%v", statErr)
	}

	symDB := filepath.Join(dir, "sym-source.db")
	if err := os.Symlink(dbPath, symDB); err != nil {
		t.Fatalf("symlink symDB: %v", err)
	}
	if code := run([]string{"backup", "--db", symDB, "--out", filepath.Join(backupDir, "from-sym.db")}, nil, &out, &errBuf, noEnv); code == 0 {
		t.Fatalf("expected symlink source DB to be rejected")
	}
}

type fakeEvictingFactory struct {
	mu          sync.Mutex
	evicted     []string
	healthCalls atomic.Int32
}

func (f *fakeEvictingFactory) ClientForNode(_ store.Node) (clustersync.AgentClient, error) {
	return &fakeDriftAgentClient{healthCalls: &f.healthCalls}, nil
}

func (f *fakeEvictingFactory) Evict(addr string) {
	f.mu.Lock()
	f.evicted = append(f.evicted, addr)
	f.mu.Unlock()
}

type fakeDriftAgentClient struct {
	healthCalls *atomic.Int32
}

func (c *fakeDriftAgentClient) Health(_ context.Context) (*proto.HealthResponse, error) {
	if c.healthCalls != nil {
		c.healthCalls.Add(1)
	}
	return &proto.HealthResponse{
		XrayRunning: true,
		XrayVersion: "25.3.6",
		ConfigHash:  "0000000000000000000000000000000000000000000000000000000000000000",
	}, nil
}

func (c *fakeDriftAgentClient) Metrics(_ context.Context) (*proto.MetricsResponse, error) {
	return &proto.MetricsResponse{Timestamp: time.Now().UTC().Unix()}, nil
}

func (c *fakeDriftAgentClient) ApplyConfig(_ context.Context, req *proto.ApplyConfigRequest) (*proto.ApplyConfigResponse, error) {
	return &proto.ApplyConfigResponse{Applied: true, ConfigHash: req.ExpectedHash, XrayVersion: "25.3.6"}, nil
}

func (c *fakeDriftAgentClient) SyncUsers(_ context.Context, _ *proto.SyncUsersRequest) (*proto.SyncUsersResponse, error) {
	return &proto.SyncUsersResponse{}, nil
}

func (c *fakeDriftAgentClient) ProbeUpstream(_ context.Context, _ *proto.ProbeUpstreamRequest) (*proto.ProbeUpstreamResponse, error) {
	return &proto.ProbeUpstreamResponse{OK: true, RTTMs: 5, EgressIP: "203.0.113.50"}, nil
}

func (c *fakeDriftAgentClient) RestartXray(_ context.Context) (*proto.RestartResponse, error) {
	return &proto.RestartResponse{Restarted: true, XrayVersion: "25.3.6"}, nil
}

func (c *fakeDriftAgentClient) CloseIdleConnections() {}

type failingStubProber struct{}

func (failingStubProber) Probe(_ context.Context, target ipmgmt.ProbeTarget) ipmgmt.CheckResult {
	return ipmgmt.CheckResult{
		NodeID:    target.NodeID,
		IP:        target.IP,
		Family:    target.Family,
		Port:      target.Port,
		OK:        false,
		RTTMs:     5,
		Detail:    "simulated timeout",
		CheckedAt: time.Now().UTC(),
	}
}

func TestWaveBAdaptersAndRetentionLoops(t *testing.T) {
	t.Run("evict_node_client_adapter", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "data")
		st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		key, err := crypto.LoadOrCreateKey(filepath.Join(dataDir, "master.key"))
		if err != nil {
			t.Fatalf("LoadOrCreateKey: %v", err)
		}
		box, err := crypto.NewBox(key)
		crypto.SecureZero(key)
		if err != nil {
			t.Fatalf("NewBox: %v", err)
		}

		factory := &fakeEvictingFactory{}
		syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
		})
		if err != nil {
			t.Fatalf("NewClusterSyncer: %v", err)
		}
		adapter := &nodeControllerAdapter{syncer: syncer}
		adapter.EvictNodeClient("10.250.0.1:9223")

		factory.mu.Lock()
		got := append([]string(nil), factory.evicted...)
		factory.mu.Unlock()
		if len(got) != 1 || got[0] != "10.250.0.1:9223" {
			t.Fatalf("evicted = %v, want [10.250.0.1:9223]", got)
		}
	})

	t.Run("rotation_lister_and_monitor_reset_target", func(t *testing.T) {
		ctx := context.Background()
		dataDir := filepath.Join(t.TempDir(), "data")
		st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })

		node := &store.Node{
			Name:        "exit-rot",
			Role:        "exit",
			AgentAddr:   "10.250.0.1:9223",
			PublicIPv4:  "198.51.100.10",
			PublicIPv6:  "2001:db8::10",
			RealityMode: "self_steal",
			RealitySNI:  "exit.example.com",
			Enabled:     true,
		}
		if err := st.CreateNode(ctx, node); err != nil {
			t.Fatalf("CreateNode: %v", err)
		}

		mon, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{
			Prober:           failingStubProber{},
			FailureThreshold: 3,
		})
		if err != nil {
			t.Fatalf("NewMonitor: %v", err)
		}
		monNode := ipmgmt.MonitoredNode{
			ID:         node.ID,
			Name:       node.Name,
			PublicIPv4: node.PublicIPv4,
			PublicIPv6: node.PublicIPv6,
			Port:       443,
			Enabled:    true,
		}
		for i := 0; i < 3; i++ {
			if _, err := mon.CheckNode(ctx, monNode); err != nil {
				t.Fatalf("CheckNode(%d): %v", i, err)
			}
		}
		if !mon.IsDegraded(node.ID, "198.51.100.10") || !mon.IsDegraded(node.ID, "2001:db8::10") {
			t.Fatalf("expected both IPv4 and IPv6 targets degraded before IP update")
		}

		updater := &ipNodeUpdaterAdapter{store: st, monitor: mon}
		if err := updater.UpdateNodeIPs(ctx, node.ID, "203.0.113.10", "2001:db8::10"); err != nil {
			t.Fatalf("UpdateNodeIPs (IPv4 changed): %v", err)
		}
		if mon.ConsecutiveFailures(node.ID, "198.51.100.10") != 0 || mon.IsDegraded(node.ID, "198.51.100.10") {
			t.Fatalf("expected retired IPv4 target to be reset in ipMonitor")
		}
		if mon.ConsecutiveFailures(node.ID, "2001:db8::10") != 3 || !mon.IsDegraded(node.ID, "2001:db8::10") {
			t.Fatalf("expected unchanged IPv6 target state to be preserved")
		}
		if err := updater.UpdateNodeIPs(ctx, node.ID, "203.0.113.10", "2001:db8::20"); err != nil {
			t.Fatalf("UpdateNodeIPs (IPv6 changed): %v", err)
		}
		if mon.ConsecutiveFailures(node.ID, "2001:db8::10") != 0 || mon.IsDegraded(node.ID, "2001:db8::10") {
			t.Fatalf("expected retired IPv6 target to be reset in ipMonitor")
		}

		// Verify RotationLister rejects overlapping non-terminal rotations across restarts.
		rotStore := &ipRotationStoreAdapter{store: st}
		rotMgr1, err := ipmgmt.NewRotationManager(ipmgmt.RotationManagerConfig{
			Store:      rotStore,
			Nodes:      updater,
			Reconciler: &stubClusterReconciler{},
			Prober:     failingStubProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager #1: %v", err)
		}
		if _, err := rotMgr1.Plan(ctx, "admin", ipmgmt.PlanRequest{
			NodeID:  node.ID,
			NewIPv4: "192.0.2.55",
		}); err != nil {
			t.Fatalf("Plan #1: %v", err)
		}

		// Fresh RotationManager (empty in-memory activeByNode map) must still reject via RotationLister!
		rotMgr2, err := ipmgmt.NewRotationManager(ipmgmt.RotationManagerConfig{
			Store:      rotStore,
			Nodes:      updater,
			Reconciler: &stubClusterReconciler{},
			Prober:     failingStubProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager #2: %v", err)
		}
		if _, err := rotMgr2.Plan(ctx, "admin", ipmgmt.PlanRequest{
			NodeID:  node.ID,
			NewIPv4: "192.0.2.66",
		}); !errors.Is(err, ipmgmt.ErrRotationBusy) {
			t.Fatalf("Plan #2 across restart err = %v, want ErrRotationBusy", err)
		}
	})

	t.Run("retention_cleanup_prunes_ip_checks_and_drift_ticker_runs", func(t *testing.T) {
		dataDir := filepath.Join(t.TempDir(), "data")
		cfg := config.Default()
		cfg.DataDir = dataDir
		cfg.DBPath = filepath.Join(dataDir, "waygate.db")
		cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
		cfg.PKIDir = filepath.Join(dataDir, "pki")
		cfg.MetricsRetentionDays = 7

		adminLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen admin: %v", err)
		}
		subLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			_ = adminLn.Close()
			t.Fatalf("listen sub: %v", err)
		}

		now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
		factory := &fakeEvictingFactory{}
		app, err := NewApp(
			&cfg,
			WithClock(func() time.Time { return now }),
			WithListeners(adminLn, subLn),
			WithAgentClientFactory(factory),
			WithIPProber(failingStubProber{}),
			WithSessionCleanupInterval(25*time.Millisecond),
			WithDriftReconcileInterval(25*time.Millisecond),
			WithResolveIPs(func(_ context.Context, host string) ([]netip.Addr, error) {
				return nil, fmt.Errorf("offline resolver blocked %q", host)
			}),
		)
		if err != nil {
			t.Fatalf("NewApp: %v", err)
		}

		ctx := context.Background()
		node := &store.Node{
			Name:                 "exit-loop",
			Role:                 "exit",
			AgentAddr:            "10.250.0.1:9223",
			PublicIPv4:           "198.51.100.10",
			RealityMode:          "self_steal",
			RealitySNI:           "exit.example.com",
			CoverTLSPort:         9443,
			DirectPort:           8443,
			TransitPort:          8444,
			RealityPrivateKeyEnc: "",
			RealityPublicKey:     "pub",
			RealityShortID:       "01020304",
			Enabled:              true,
		}
		priv, pub, sid := generateTestRealityKeyPair(t)
		encPriv, err := app.box.EncryptString(priv)
		if err != nil {
			_ = app.Close(ctx)
			t.Fatalf("EncryptString: %v", err)
		}
		node.RealityPrivateKeyEnc = encPriv
		node.RealityPublicKey = pub
		node.RealityShortID = sid
		if err := app.Store().CreateNode(ctx, node); err != nil {
			_ = app.Close(ctx)
			t.Fatalf("CreateNode: %v", err)
		}

		// Seed one expired (10d old) and one recent (2d old) IP check before starting App.
		oldCheck := &store.IPCheck{
			NodeID:    node.ID,
			IP:        "198.51.100.10",
			Family:    ipmgmt.FamilyIPv4,
			Port:      443,
			OK:        true,
			RTTMs:     10,
			Detail:    "old",
			CheckedAt: now.Add(-10 * 24 * time.Hour),
		}
		recentCheck := &store.IPCheck{
			NodeID:    node.ID,
			IP:        "198.51.100.10",
			Family:    ipmgmt.FamilyIPv4,
			Port:      443,
			OK:        true,
			RTTMs:     12,
			Detail:    "recent",
			CheckedAt: now.Add(-2 * 24 * time.Hour),
		}
		if err := app.Store().InsertIPCheck(ctx, oldCheck); err != nil {
			_ = app.Close(ctx)
			t.Fatalf("InsertIPCheck(old): %v", err)
		}
		if err := app.Store().InsertIPCheck(ctx, recentCheck); err != nil {
			_ = app.Close(ctx)
			t.Fatalf("InsertIPCheck(recent): %v", err)
		}

		appCtx, appCancel := context.WithCancel(context.Background())
		if err := app.Start(appCtx); err != nil {
			appCancel()
			_ = app.Close(ctx)
			t.Fatalf("App.Start: %v", err)
		}

		// Wait for both retention cleanup (pruning oldCheck) and drift reconciliation ticker (Health RPC).
		deadline := time.Now().Add(2 * time.Second)
		prunedOld := false
		for time.Now().Before(deadline) {
			checks, lErr := app.Store().ListIPChecks(ctx, node.ID, 50)
			if lErr == nil {
				foundOld := false
				foundRecent := false
				for _, c := range checks {
					if c.Detail == "old" {
						foundOld = true
					}
					if c.Detail == "recent" {
						foundRecent = true
					}
				}
				if !foundOld && foundRecent {
					prunedOld = true
				}
			}
			if prunedOld && factory.healthCalls.Load() >= 1 {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}

		appCancel()
		if err := app.Close(context.Background()); err != nil {
			t.Fatalf("App.Close: %v", err)
		}

		if !prunedOld {
			t.Fatalf("expected retention cleanup loop to prune IP checks older than MetricsRetentionDays while keeping recent checks")
		}
		if factory.healthCalls.Load() < 1 {
			t.Fatalf("expected periodic drift reconciliation ticker to invoke agent Health RPC, got %d calls", factory.healthCalls.Load())
		}
	})
}
