package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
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

func TestCookiePolicyWriter(t *testing.T) {
	baseHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "waygate_session", Value: "x", HttpOnly: true, Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "waygate_csrf", Value: "y", Secure: true, Path: "/"})
		w.Header().Add("Set-Cookie", "compact=z;Path=/;Secure")
		w.WriteHeader(http.StatusOK)
	})

	// always: every cookie has Secure exactly once.
	recAlways := httptest.NewRecorder()
	mwAlways := &adminHTTPMiddleware{next: baseHandler, secureCookies: "always"}
	mwAlways.ServeHTTP(recAlways, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	for _, sc := range recAlways.Header().Values("Set-Cookie") {
		if strings.Count(strings.ToLower(sc), "secure") != 1 {
			t.Fatalf("mode=always expected exactly one Secure attribute, got %q", sc)
		}
	}

	// never: no cookie has Secure.
	recNever := httptest.NewRecorder()
	mwNever := &adminHTTPMiddleware{next: baseHandler, secureCookies: "never"}
	mwNever.ServeHTTP(recNever, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	for _, sc := range recNever.Header().Values("Set-Cookie") {
		if strings.Contains(strings.ToLower(sc), "secure") {
			t.Fatalf("mode=never expected no Secure cookie, got %q", sc)
		}
	}

	// Verify helper error sentinel stays clear.
	if !errors.Is(errPKINotInitialized, errPKINotInitialized) {
		t.Fatalf("unexpected sentinel error behavior")
	}
}
