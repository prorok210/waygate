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
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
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
