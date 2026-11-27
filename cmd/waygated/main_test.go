package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/agent"
	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/config"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/ipmgmt"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/upstream"
	"github.com/prorok210/waygate/internal/xray"
	"github.com/prorok210/waygate/web"
)

var (
	cachedTestAdminOnce sync.Once
	cachedTestAdminPwd  string
	cachedTestAdminHash string
	cachedTestAdminErr  error
)

// getCachedTestAdminCreds computes a genuine 64 MiB Argon2id password hash once per
// go test process so repeated non-auth CLI/E2E test setup avoids redundant hashing.
func getCachedTestAdminCreds(t *testing.T) (string, string) {
	t.Helper()
	cachedTestAdminOnce.Do(func() {
		buf := make([]byte, 18)
		if _, err := rand.Read(buf); err != nil {
			cachedTestAdminErr = err
			return
		}
		cachedTestAdminPwd = "Pw-" + base64.RawURLEncoding.EncodeToString(buf)
		cachedTestAdminHash, cachedTestAdminErr = auth.HashPassword(cachedTestAdminPwd)
	})
	require.NoError(t, cachedTestAdminErr, "compute cached test admin Argon2id hash")
	return cachedTestAdminPwd, cachedTestAdminHash
}

// seedCachedTestAdmin inserts an admin row backed by the cached genuine Argon2id hash.
func seedCachedTestAdmin(t *testing.T, st *store.Store, now time.Time) (*store.Admin, string) {
	t.Helper()
	pwd, hash := getCachedTestAdminCreds(t)
	ts := now.UTC()
	admin := &store.Admin{
		Username:           "admin",
		PasswordHash:       hash,
		RecoveryHashesJSON: "[]",
		CreatedAt:          ts,
		UpdatedAt:          ts,
	}
	require.NoError(t, st.CreateAdmin(context.Background(), admin), "seed cached test admin")
	return admin, pwd
}

// seedFastAPISession seeds a real SQLite session row and populates apiClient's cookie
// jar and CSRF token, exercising real HTTP session/CSRF middleware without repeated
// Argon2id password logins in non-auth E2E setups.
func seedFastAPISession(t *testing.T, app *App, adminID int64, now time.Time) *apiClient {
	t.Helper()
	sessToken, err := crypto.RandomToken(auth.SessionTokenBytes)
	require.NoError(t, err, "generate session token")
	csrfToken, err := crypto.RandomToken(auth.CSRFTokenBytes)
	require.NoError(t, err, "generate csrf token")
	ts := now.UTC()
	sess := &store.Session{
		AdminID:    adminID,
		TokenHash:  auth.HashToken(sessToken),
		CSRFToken:  csrfToken,
		ExpiresAt:  ts.Add(app.cfg.SessionTTL()),
		LastSeenAt: ts,
		CreatedAt:  ts,
	}
	require.NoError(t, app.Store().CreateSession(context.Background(), sess), "seed session")

	api := newAPIClient(t, app.AdminAddr())
	u, err := url.Parse(api.baseURL + "/")
	require.NoError(t, err, "parse admin baseURL")
	api.http.Jar.SetCookies(u, []*http.Cookie{
		{Name: auth.SessionCookieName, Value: sessToken, Path: "/"},
		{Name: auth.CSRFCookieName, Value: csrfToken, Path: "/"},
	})
	api.csrfToken = csrfToken
	return api
}

func noEnv(string) (string, bool) { return "", false }

func randomTestPassword(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 18)
	_, err := rand.Read(buf)
	require.NoError(t, err, "rand.Read")
	return "Pw-" + base64.RawURLEncoding.EncodeToString(buf)
}

func writeTestConfigFile(t *testing.T, dir string, cfg map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(cfg)
	require.NoError(t, err, "marshal config")
	p := filepath.Join(dir, "waygated.json")
	require.NoError(t, os.WriteFile(p, raw, 0o600), "write config")
	return p
}

func TestVersionSubcommand(t *testing.T) {
	for _, flagArg := range []string{"version", "--version", "-v"} {
		var out, errBuf bytes.Buffer
		code := run([]string{flagArg}, nil, &out, &errBuf, noEnv)
		require.Equal(t, 0, code, "%s stderr=%s", flagArg, errBuf.String())
		wantEmbed := fmt.Sprintf("web_embedded=%t", web.Embedded())
		assert.Contains(t, out.String(), "waygated")
		assert.Contains(t, out.String(), wantEmbed)
	}

	// Extra arguments rejected fail-closed.
	var out, errBuf bytes.Buffer
	require.Equal(t, 2, run([]string{"version", "extra"}, nil, &out, &errBuf, noEnv))
	require.Equal(t, 2, run(nil, nil, &out, &errBuf, noEnv))
	assert.Contains(t, errBuf.String(), "usage: waygated <version|pki|reality|admin|backup|serve>")
	require.Equal(t, 2, run([]string{"unknown-cmd"}, nil, &out, &errBuf, noEnv))
}

func TestPKIInitAndIssueNodeCLI(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")
	outDir := filepath.Join(dir, "issued")

	// 1. pki init creates 0700 dir and 0600 CA + waygated client credentials.
	var out, errBuf bytes.Buffer
	code := run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "pki init stderr=%s", errBuf.String())
	assert.NotContains(t, out.String(), "PRIVATE KEY", "pki init must not leak private key")

	dirInfo, err := os.Stat(pkiDir)
	require.NoError(t, err, "stat pkiDir")
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm(), "pkiDir mode")
	for _, name := range []string{"ca.crt", "ca.key", "waygated.crt", "waygated.key"} {
		fi, statErr := os.Stat(filepath.Join(pkiDir, name))
		require.NoError(t, statErr, "stat %s", name)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "%s mode", name)
	}

	ca1, err := pki.LoadCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	require.NoError(t, err, "LoadCA")

	// 2. Re-running pki init without --force refuses to overwrite existing CA.
	out.Reset()
	errBuf.Reset()
	require.NotEqual(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv))
	assert.Contains(t, errBuf.String(), "--force")

	// 3. Re-running pki init with --force regenerates CA cleanly.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"pki", "init", "--pki-dir", pkiDir, "--force"}, nil, &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "pki init --force stderr=%s", errBuf.String())
	ca2, err := pki.LoadCA(filepath.Join(pkiDir, "ca.crt"), filepath.Join(pkiDir, "ca.key"))
	require.NoError(t, err, "LoadCA after --force")
	assert.NotEqual(t, 0, ca1.Cert.SerialNumber.Cmp(ca2.Cert.SerialNumber), "expected new CA serial after --force")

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
	require.Equal(t, 0, code, "pki issue-node stderr=%s", errBuf.String())

	nodeCertPath := filepath.Join(outDir, "exit-1.crt")
	nodeKeyPath := filepath.Join(outDir, "exit-1.key")
	nodeCK, err := pki.LoadCertKey(nodeCertPath, nodeKeyPath)
	require.NoError(t, err, "LoadCertKey(exit-1)")
	assert.Equal(t, "exit-1", nodeCK.Cert.Subject.CommonName)
	assert.Len(t, nodeCK.Cert.IPAddresses, 3)
	assert.Equal(t, []string{"exit-1.example.com"}, nodeCK.Cert.DNSNames)

	// Verify ServerTLSConfigFromFiles + ClientTLSConfigFromFiles accept these CLI-issued certs.
	_, err = pki.ServerTLSConfigFromFiles(filepath.Join(pkiDir, "ca.crt"), nodeCertPath, nodeKeyPath, pki.DefaultClientCN)
	require.NoError(t, err, "ServerTLSConfigFromFiles")
	_, err = pki.ClientTLSConfigFromFiles(
		filepath.Join(pkiDir, "ca.crt"),
		filepath.Join(pkiDir, "waygated.crt"),
		filepath.Join(pkiDir, "waygated.key"),
		"127.0.0.1",
	)
	require.NoError(t, err, "ClientTLSConfigFromFiles")

	// 5. Reject symlink PKI paths and unsafe node names / invalid IPs.
	symPKI := filepath.Join(dir, "sym-pki")
	require.NoError(t, os.Symlink(pkiDir, symPKI), "symlink")
	require.NotEqual(t, 0, run([]string{"pki", "init", "--pki-dir", symPKI, "--force"}, nil, &out, &errBuf, noEnv))

	for _, badArgs := range [][]string{
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "../escape", "--ip", "127.0.0.1"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1", "--ip", "not-an-ip"},
		{"pki", "issue-node", "--pki-dir", pkiDir, "--name", "node-1", "--ip", "127.0.0.1", "extra"},
	} {
		out.Reset()
		errBuf.Reset()
		require.NotEqual(t, 0, run(badArgs, nil, &out, &errBuf, noEnv), "expected bad args %v to fail", badArgs)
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
	require.Equal(t, 2, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password", pwd1}, nil, &out, &errBuf, noEnv))

	// 2. Non-interactive stdin without --password-stdin or --password-file fails closed.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 2, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin"}, strings.NewReader(pwd1+"\n"), &out, &errBuf, noEnv))

	// 3. Mutually exclusive --password-stdin and --password-file rejected.
	pwdFile := filepath.Join(dir, "pwd.txt")
	require.NoError(t, os.WriteFile(pwdFile, []byte(pwd1+"\n"), 0o600), "write pwdFile")
	require.Equal(t, 2, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin", "--password-file", pwdFile}, strings.NewReader(pwd1+"\n"), &out, &errBuf, noEnv))

	// 4. Reject insecurely permissioned password file (0644) and symlink password file.
	badPermFile := filepath.Join(dir, "pwd-world.txt")
	require.NoError(t, os.WriteFile(badPermFile, []byte(pwd1+"\n"), 0o600), "write badPermFile")
	require.NoError(t, os.Chmod(badPermFile, 0o644), "chmod 0644")
	require.NotEqual(t, 0, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", badPermFile}, nil, &out, &errBuf, noEnv))

	symPwdFile := filepath.Join(dir, "pwd-sym.txt")
	require.NoError(t, os.Symlink(pwdFile, symPwdFile), "symlink pwdFile")
	require.NotEqual(t, 0, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", symPwdFile}, nil, &out, &errBuf, noEnv))

	// 5. Reject weak password (< 12 chars).
	require.NotEqual(t, 0, run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-stdin"}, strings.NewReader("short\n"), &out, &errBuf, noEnv))

	// 6. admin init succeeds with --password-file (0600), creates master.key (0600) & DB + slot 0.
	out.Reset()
	errBuf.Reset()
	code := run([]string{"admin", "init", "--config", cfgPath, "--username", "admin", "--password-file", pwdFile}, nil, &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "admin init stderr=%s", errBuf.String())
	assert.NotContains(t, out.String(), pwd1, "admin init output leaked password")

	keyInfo, err := os.Stat(filepath.Join(dataDir, "master.key"))
	require.NoError(t, err, "stat master.key")
	assert.Equal(t, os.FileMode(0o600), keyInfo.Mode().Perm(), "master.key mode")

	// Verify Argon2id hash stored and create a live session to verify reset-password revokes it.
	st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
	require.NoError(t, err, "store.Open")
	ctx := context.Background()
	adm, err := st.GetAdminByUsername(ctx, "admin")
	require.NoError(t, err, "GetAdminByUsername")
	assert.True(t, strings.HasPrefix(adm.PasswordHash, "$argon2id$v=19$m=65536,t=3,p=2$"), "unexpected hash format: %q", adm.PasswordHash)
	ok, err := auth.VerifyPassword(pwd1, adm.PasswordHash)
	require.NoError(t, err, "VerifyPassword(pwd1)")
	require.True(t, ok, "VerifyPassword(pwd1)")
	_, err = st.GetEgressSlot(ctx, 0)
	require.NoError(t, err, "default egress slot 0 must be seeded")

	rawTok, err := crypto.RandomToken(32)
	require.NoError(t, err, "RandomToken")
	require.NoError(t, st.CreateSession(ctx, &store.Session{
		AdminID:   adm.ID,
		TokenHash: auth.HashToken(rawTok),
		CSRFToken: "test-csrf-token",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}), "CreateSession")
	require.NoError(t, st.Close())

	// 7. admin reset-password via --password-stdin rotates hash AND revokes all sessions.
	out.Reset()
	errBuf.Reset()
	code = run([]string{"admin", "reset-password", "--config", cfgPath, "--username", "admin", "--password-stdin"}, strings.NewReader(pwd2+"\n"), &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "admin reset-password stderr=%s", errBuf.String())
	assert.NotContains(t, out.String(), pwd2, "admin reset-password leaked password")

	st, err = store.Open(filepath.Join(dataDir, "waygate.db"))
	require.NoError(t, err, "reopen store")
	defer func() { _ = st.Close() }()

	admAfter, err := st.GetAdminByUsername(ctx, "admin")
	require.NoError(t, err, "GetAdminByUsername after reset")
	oldOK, _ := auth.VerifyPassword(pwd1, admAfter.PasswordHash)
	assert.False(t, oldOK, "old password must not be accepted after reset")
	newOK, err := auth.VerifyPassword(pwd2, admAfter.PasswordHash)
	require.NoError(t, err, "VerifyPassword(pwd2)")
	require.True(t, newOK, "new password must be accepted after reset")
	sessions, err := st.ListSessionsByAdminID(ctx, admAfter.ID)
	require.NoError(t, err, "ListSessionsByAdminID")
	assert.Empty(t, sessions, "all sessions must be revoked on password reset")

	// 8. Resetting non-existent admin fails closed.
	out.Reset()
	errBuf.Reset()
	require.NotEqual(t, 0, run([]string{"admin", "reset-password", "--config", cfgPath, "--username", "nobody", "--password-stdin"}, strings.NewReader(pwd2+"\n"), &out, &errBuf, noEnv))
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
	require.NotEqual(t, 0, runServe(context.Background(), []string{"--config", pubCfg}, &out, &errBuf, noEnv))

	// 2. Equal admin_listen and sub_listen rejected.
	eqCfg := writeTestConfigFile(t, dir, map[string]any{
		"data_dir":     filepath.Join(dir, "d2"),
		"admin_listen": "127.0.0.1:8090",
		"sub_listen":   "127.0.0.1:8090",
	})
	require.NotEqual(t, 0, runServe(context.Background(), []string{"--config", eqCfg}, &out, &errBuf, noEnv))

	// 3. Symlink config rejected.
	symCfg := filepath.Join(dir, "sym-config.json")
	require.NoError(t, os.Symlink(eqCfg, symCfg), "symlink config")
	require.NotEqual(t, 0, runServe(context.Background(), []string{"--config", symCfg}, &out, &errBuf, noEnv))

	// 4. Unknown field rejected.
	unkCfg := writeTestConfigFile(t, dir, map[string]any{
		"unknown_field": true,
	})
	require.NotEqual(t, 0, runServe(context.Background(), []string{"--config", unkCfg}, &out, &errBuf, noEnv))

	// 5. Partial PKI (ca.crt present without waygated.key) fails closed at NewApp.
	partialDataDir := filepath.Join(dir, "partial-pki")
	partialPKI := filepath.Join(partialDataDir, "pki")
	require.NoError(t, os.MkdirAll(partialPKI, 0o700), "mkdir partialPKI")
	require.NoError(t, os.WriteFile(filepath.Join(partialPKI, "ca.crt"), []byte("not-a-cert"), 0o600), "write partial ca.crt")
	cfgPartial := config.Default()
	cfgPartial.DataDir = partialDataDir
	cfgPartial.DBPath = filepath.Join(partialDataDir, "waygate.db")
	cfgPartial.MasterKeyPath = filepath.Join(partialDataDir, "master.key")
	cfgPartial.PKIDir = partialPKI
	_, err := NewApp(&cfgPartial)
	require.Error(t, err, "partial/corrupted PKI must fail closed in NewApp")

	// 5b. Symlink pki_dir fails closed at NewApp even when empty.
	emptyTarget := filepath.Join(dir, "empty-pki-target")
	require.NoError(t, os.MkdirAll(emptyTarget, 0o700), "mkdir emptyTarget")
	symPKIDir := filepath.Join(dir, "sym-pki-dir")
	require.NoError(t, os.Symlink(emptyTarget, symPKIDir), "symlink pki dir")
	cfgSymPKI := config.Default()
	cfgSymPKI.DataDir = filepath.Join(dir, "sym-pki-data")
	cfgSymPKI.DBPath = filepath.Join(cfgSymPKI.DataDir, "waygate.db")
	cfgSymPKI.MasterKeyPath = filepath.Join(cfgSymPKI.DataDir, "master.key")
	cfgSymPKI.PKIDir = symPKIDir
	_, err = NewApp(&cfgSymPKI)
	require.Error(t, err, "symlink pki_dir must fail closed in NewApp")

	// 6. Completely uninitialized PKI allows App boot, and agent RPC fails closed cleanly.
	freshDataDir := filepath.Join(dir, "fresh-no-pki")
	cfgFresh := config.Default()
	cfgFresh.DataDir = freshDataDir
	cfgFresh.DBPath = filepath.Join(freshDataDir, "waygate.db")
	cfgFresh.MasterKeyPath = filepath.Join(freshDataDir, "master.key")
	cfgFresh.PKIDir = filepath.Join(freshDataDir, "pki")

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
	}

	app, err := NewApp(&cfgFresh, WithListeners(adminLn, subLn))
	require.NoError(t, err, "NewApp without PKI")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, app.Start(ctx), "App.Start")
	require.Error(t, app.Start(ctx), "second Start must fail")
	_, err = app.Syncer().SyncNode(ctx, 1)
	require.Error(t, err, "SyncNode without PKI/node must fail closed")

	// Idempotent Close.
	require.NoError(t, app.Close(ctx), "App.Close")
	require.NoError(t, app.Close(ctx), "second App.Close should be nil")
}

func TestSecureCookiesAndAdapters(t *testing.T) {
	t.Run("secure_cookies_policy", func(t *testing.T) {
		pwd, _ := getCachedTestAdminCreds(t)
		loginPayload, err := json.Marshal(map[string]string{
			"username": "admin",
			"password": pwd,
		})
		require.NoError(t, err, "marshal login payload")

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
				require.NoError(t, err, "NewApp(%s)", tc.policy)
				t.Cleanup(func() { _ = app.Close(context.Background()) })

				seedCachedTestAdmin(t, app.store, time.Now().UTC())

				req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginPayload))
				req.Header.Set("Content-Type", "application/json")
				if tc.useTLS {
					req.TLS = &tls.ConnectionState{}
				}
				rec := httptest.NewRecorder()
				app.adminServer.Handler.ServeHTTP(rec, req)
				require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

				rawCookies := rec.Header().Values("Set-Cookie")
				require.GreaterOrEqual(t, len(rawCookies), 2, "expected session + csrf Set-Cookie headers, got %v", rawCookies)
				for _, sc := range rawCookies {
					count := strings.Count(strings.ToLower(sc), "; secure")
					if tc.wantSecure {
						assert.Equal(t, 1, count, "policy=%s tls=%t expected exactly one Secure attribute, got %q", tc.policy, tc.useTLS, sc)
					} else {
						assert.NotContains(t, strings.ToLower(sc), "secure", "policy=%s tls=%t expected no Secure attribute", tc.policy, tc.useTLS)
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
		require.NoError(t, err, "NewApp")
		require.NotNil(t, app.providerHTTPClient, "App.providerHTTPClient must be initialized")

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
		require.NoError(t, err, "EncryptString")
		prov := &store.Provider{
			Name:      "cf-shared",
			Kind:      ipmgmt.ProviderKindCloudflare,
			ConfigEnc: encCfg,
		}
		require.NoError(t, app.store.CreateProvider(context.Background(), prov), "CreateProvider")

		resolver := &ipProviderResolverAdapter{
			store:      app.store,
			box:        app.box,
			httpClient: sharedClient,
		}
		for i := range 2 {
			resolved, resErr := resolver.ResolveProvider(context.Background(), prov.ID)
			require.NoError(t, resErr, "ResolveProvider(%d)", i)
			dnsProv, ok := resolved.(ipmgmt.DNSProvider)
			require.True(t, ok, "expected DNSProvider, got %T", resolved)
			// Trigger GET + PUT against our shared RoundTripper to prove sharedClient was wired.
			_, _ = dnsProv.UpdateRecords(context.Background(), ipmgmt.DNSUpdateRequest{
				Records: []ipmgmt.DNSRecord{{Type: "A", Name: "exit.example.com", Content: "203.0.113.10"}},
			})
		}
		assert.GreaterOrEqual(t, calls.Load(), int32(2), "shared RoundTripper must serve provider requests")
		require.NoError(t, app.Close(context.Background()), "App.Close")
	})

	t.Run("upstream_adapter_label_forwarding", func(t *testing.T) {
		ctx := context.Background()
		dataDir := filepath.Join(t.TempDir(), "data")
		st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
		require.NoError(t, err, "store.Open")
		t.Cleanup(func() { _ = st.Close() })

		key, err := crypto.LoadOrCreateKey(filepath.Join(dataDir, "master.key"))
		require.NoError(t, err, "LoadOrCreateKey")
		box, err := crypto.NewBox(key)
		crypto.SecureZero(key)
		require.NoError(t, err, "NewBox")
		authMgr, err := auth.NewManager(auth.ManagerConfig{Store: st, Cipher: box})
		require.NoError(t, err, "auth.NewManager")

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
		require.NoError(t, err, "upstream.NewManager")
		adapter := &upstreamServiceAdapter{mgr: mgr, store: st, audit: authMgr.Audit()}

		created, err := adapter.CreateUpstream(ctx, "admin", 1, "socks-us", "socks5://203.0.113.50:1080#socks-us")
		require.NoError(t, err, "CreateUpstream")
		_, err = adapter.ProbeUpstream(ctx, 1, created.ID, "http://198.51.100.99/ip")
		require.NoError(t, err, "ProbeUpstream")

		lblApply := "US Residential"
		applied, err := adapter.ApplyUpstream(ctx, "admin", 1, created.ID, upstream.ApplyOptions{Label: &lblApply})
		require.NoError(t, err, "ApplyUpstream with label")
		assert.Equal(t, lblApply, applied.Label)

		lblMode := "Direct Fallback"
		switched, err := adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeDirect, upstream.SetModeOptions{Label: &lblMode})
		require.NoError(t, err, "SetSlotModeWithOptions")
		assert.Equal(t, upstream.SlotModeDirect, switched.Mode)
		assert.Equal(t, lblMode, switched.Label)

		// Reconcile failure must atomically revert both mode and label.
		reconciler.failNext = true
		lblFailed := "Should Revert"
		_, err = adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeBlackhole, upstream.SetModeOptions{Label: &lblFailed})
		require.Error(t, err, "SetSlotModeWithOptions must fail when reconcile fails")
		reverted, err := st.GetEgressSlot(ctx, 1)
		require.NoError(t, err, "GetEgressSlot after revert")
		assert.Equal(t, upstream.SlotModeDirect, reverted.Mode)
		assert.Equal(t, lblMode, reverted.Label)

		// Clearing label explicitly to "" must persist rather than retaining stale label.
		emptyLbl := ""
		cleared, err := adapter.SetSlotModeWithOptions(ctx, "admin", 1, upstream.SlotModeBlackhole, upstream.SetModeOptions{Label: &emptyLbl})
		require.NoError(t, err, "SetSlotModeWithOptions(clear label)")
		assert.Empty(t, cleared.Label)
	})

	// Verify uninitialized PKI sentinel error is returned fail-closed.
	var uninitFactory *reloadableAgentClientFactory
	_, err := uninitFactory.ClientForNode(store.Node{})
	assert.ErrorIs(t, err, errPKINotInitialized)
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

	// Seed database with admin (using cached genuine Argon2id hash), default slot 0, and user.
	dbPath := filepath.Join(dataDir, "waygate.db")
	st, err := store.Open(dbPath)
	require.NoError(t, err, "store.Open")
	ctx := context.Background()
	require.NoError(t, ensureDefaultEgressSlot(ctx, st, time.Now().UTC()), "seed default egress slot")
	_, adminPwd := seedCachedTestAdmin(t, st, time.Now().UTC())
	require.NoError(t, st.CreateUserWithSubscription(ctx, &store.User{
		Username: "backup-alice",
		Status:   "active",
	}, &store.Subscription{
		Name:                 "default",
		XrayEmail:            "backup-alice/default",
		VLESSUUID:            "11111111-2222-4333-8444-555555555555",
		SubToken:             "subtok_backup_alice_0001",
		Status:               "active",
		TrafficResetStrategy: "none",
		AssignedSlot:         0,
		AllowDirect:          true,
	}), "CreateUserWithSubscription")
	require.NoError(t, st.Close(), "Close seeded store")

	// 1. Help flag exits 0; missing --out or extra positional args exit 2.
	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"backup", "--help"}, nil, &out, &errBuf, noEnv))
	for _, badArgs := range [][]string{
		{"backup", "--config", cfgPath},
		{"backup", "--config", cfgPath, "--out", filepath.Join(dir, "x.db"), "extra"},
		{"backup", "--db", "", "--out", filepath.Join(dir, "x.db")},
		{"backup", "--config", cfgPath, "--out", ":memory:"},
		{"backup", "--db", ":memory:", "--out", filepath.Join(dir, "x.db")},
	} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 2, run(badArgs, nil, &out, &errBuf, noEnv), "backup %v stderr=%q", badArgs, errBuf.String())
	}

	// 2. Backup via --config creates 0700 parent dir + 0600 valid SQLite snapshot containing persisted data.
	backupDir := filepath.Join(dir, "backups")
	backupPath := filepath.Join(backupDir, "waygate-snap.db")
	out.Reset()
	errBuf.Reset()
	code := run([]string{"backup", "--config", cfgPath, "--out", backupPath}, nil, &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "backup via --config stderr=%s", errBuf.String())
	assert.Contains(t, out.String(), backupPath)
	assert.Contains(t, out.String(), "bytes")
	assert.NotContains(t, out.String(), adminPwd, "backup stdout leaked password")
	assert.NotContains(t, out.String(), "argon2id", "backup stdout leaked hash")

	bDirInfo, err := os.Stat(backupDir)
	require.NoError(t, err, "stat backupDir")
	assert.Equal(t, os.FileMode(0o700), bDirInfo.Mode().Perm(), "backupDir mode")

	bFileInfo, err := os.Lstat(backupPath)
	require.NoError(t, err, "lstat backupPath")
	assert.Zero(t, bFileInfo.Mode()&os.ModeSymlink, "backup file must not be symlink")
	assert.True(t, bFileInfo.Mode().IsRegular(), "backup file must be regular")
	assert.Equal(t, os.FileMode(0o600), bFileInfo.Mode().Perm(), "backup file mode")
	assert.Positive(t, bFileInfo.Size(), "backup file must be non-empty")

	restored, err := store.Open(backupPath)
	require.NoError(t, err, "store.Open(backupPath)")
	adm, err := restored.GetAdminByUsername(ctx, "admin")
	require.NoError(t, err, "restored admin lookup")
	assert.Equal(t, "admin", adm.Username)
	usr, err := restored.GetSubscriptionBySubToken(ctx, "subtok_backup_alice_0001")
	require.NoError(t, err, "restored subscription lookup")
	assert.Equal(t, "backup-alice", usr.Username)
	_, err = restored.GetEgressSlot(ctx, 0)
	require.NoError(t, err, "restored egress slot 0")
	require.NoError(t, restored.Close())

	// 3. Backup via --db works cleanly without --config.
	backupPath2 := filepath.Join(backupDir, "waygate-db-flag.db")
	out.Reset()
	errBuf.Reset()
	code = run([]string{"backup", "--db", dbPath, "--out", backupPath2}, nil, &out, &errBuf, noEnv)
	require.Equal(t, 0, code, "backup via --db stderr=%s", errBuf.String())
	fi2, err := os.Lstat(backupPath2)
	require.NoError(t, err, "lstat backupPath2")
	assert.Equal(t, os.FileMode(0o600), fi2.Mode().Perm())
	assert.Positive(t, fi2.Size())

	// 4. Reject symlink destination (both existing target and dangling) and symlink ancestor dir.
	realTarget := filepath.Join(dir, "keep-untouched.txt")
	require.NoError(t, os.WriteFile(realTarget, []byte("sentinel-data"), 0o600), "write realTarget")
	symDest := filepath.Join(backupDir, "sym-dest.db")
	require.NoError(t, os.Symlink(realTarget, symDest), "symlink symDest")
	out.Reset()
	errBuf.Reset()
	require.NotEqual(t, 0, run([]string{"backup", "--config", cfgPath, "--out", symDest}, nil, &out, &errBuf, noEnv))
	gotSentinel, err := os.ReadFile(realTarget)
	require.NoError(t, err)
	assert.Equal(t, "sentinel-data", string(gotSentinel), "symlink destination target was modified")

	danglingDest := filepath.Join(backupDir, "dangling-dest.db")
	require.NoError(t, os.Symlink(filepath.Join(dir, "does-not-exist.db"), danglingDest), "symlink danglingDest")
	require.NotEqual(t, 0, run([]string{"backup", "--config", cfgPath, "--out", danglingDest}, nil, &out, &errBuf, noEnv))

	symDir := filepath.Join(dir, "sym-backup-dir")
	require.NoError(t, os.Symlink(backupDir, symDir), "symlink symDir")
	require.NotEqual(t, 0, run([]string{"backup", "--config", cfgPath, "--out", filepath.Join(symDir, "snap.db")}, nil, &out, &errBuf, noEnv))

	// 5. Reject destination equal to live DB, missing source DB (without creating it!), and symlink source DB.
	require.NotEqual(t, 0, run([]string{"backup", "--config", cfgPath, "--out", dbPath}, nil, &out, &errBuf, noEnv))

	missingDB := filepath.Join(dir, "missing", "nonexistent.db")
	require.NotEqual(t, 0, run([]string{"backup", "--db", missingDB, "--out", filepath.Join(backupDir, "from-missing.db")}, nil, &out, &errBuf, noEnv))
	_, statErr := os.Lstat(missingDB)
	require.ErrorIs(t, statErr, os.ErrNotExist, "backup unexpectedly created missing source DB")

	symDB := filepath.Join(dir, "sym-source.db")
	require.NoError(t, os.Symlink(dbPath, symDB), "symlink symDB")
	require.NotEqual(t, 0, run([]string{"backup", "--db", symDB, "--out", filepath.Join(backupDir, "from-sym.db")}, nil, &out, &errBuf, noEnv))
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
		require.NoError(t, err, "store.Open")
		t.Cleanup(func() { _ = st.Close() })

		key, err := crypto.LoadOrCreateKey(filepath.Join(dataDir, "master.key"))
		require.NoError(t, err, "LoadOrCreateKey")
		box, err := crypto.NewBox(key)
		crypto.SecureZero(key)
		require.NoError(t, err, "NewBox")

		factory := &fakeEvictingFactory{}
		syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
			Store:         st,
			Box:           box,
			ClientFactory: factory,
		})
		require.NoError(t, err, "NewClusterSyncer")
		adapter := &nodeControllerAdapter{syncer: syncer}
		adapter.EvictNodeClient("10.250.0.1:9223")

		factory.mu.Lock()
		got := append([]string(nil), factory.evicted...)
		factory.mu.Unlock()
		assert.Equal(t, []string{"10.250.0.1:9223"}, got)
	})

	t.Run("rotation_lister_and_monitor_reset_target", func(t *testing.T) {
		ctx := context.Background()
		dataDir := filepath.Join(t.TempDir(), "data")
		st, err := store.Open(filepath.Join(dataDir, "waygate.db"))
		require.NoError(t, err, "store.Open")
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
		require.NoError(t, st.CreateNode(ctx, node), "CreateNode")

		mon, err := ipmgmt.NewMonitor(ipmgmt.MonitorConfig{
			Prober:           failingStubProber{},
			FailureThreshold: 3,
		})
		require.NoError(t, err, "NewMonitor")
		monNode := ipmgmt.MonitoredNode{
			ID:         node.ID,
			Name:       node.Name,
			PublicIPv4: node.PublicIPv4,
			PublicIPv6: node.PublicIPv6,
			Port:       443,
			Enabled:    true,
		}
		for i := range 3 {
			_, checkErr := mon.CheckNode(ctx, monNode)
			require.NoError(t, checkErr, "CheckNode(%d)", i)
		}
		require.True(t, mon.IsDegraded(node.ID, "198.51.100.10"))
		require.True(t, mon.IsDegraded(node.ID, "2001:db8::10"))

		updater := &ipNodeUpdaterAdapter{store: st, monitor: mon}
		require.NoError(t, updater.UpdateNodeIPs(ctx, node.ID, "203.0.113.10", "2001:db8::10"), "UpdateNodeIPs (IPv4 changed)")
		assert.Equal(t, 0, mon.ConsecutiveFailures(node.ID, "198.51.100.10"))
		assert.False(t, mon.IsDegraded(node.ID, "198.51.100.10"))
		assert.Equal(t, 3, mon.ConsecutiveFailures(node.ID, "2001:db8::10"))
		assert.True(t, mon.IsDegraded(node.ID, "2001:db8::10"))

		require.NoError(t, updater.UpdateNodeIPs(ctx, node.ID, "203.0.113.10", "2001:db8::20"), "UpdateNodeIPs (IPv6 changed)")
		assert.Equal(t, 0, mon.ConsecutiveFailures(node.ID, "2001:db8::10"))
		assert.False(t, mon.IsDegraded(node.ID, "2001:db8::10"))

		// Verify RotationLister rejects overlapping non-terminal rotations across restarts.
		rotStore := &ipRotationStoreAdapter{store: st}
		rotMgr1, err := ipmgmt.NewRotationManager(ipmgmt.RotationManagerConfig{
			Store:      rotStore,
			Nodes:      updater,
			Reconciler: &stubClusterReconciler{},
			Prober:     failingStubProber{},
		})
		require.NoError(t, err, "NewRotationManager #1")
		_, err = rotMgr1.Plan(ctx, "admin", ipmgmt.PlanRequest{
			NodeID:  node.ID,
			NewIPv4: "192.0.2.55",
		})
		require.NoError(t, err, "Plan #1")

		// Fresh RotationManager (empty in-memory activeByNode map) must still reject via RotationLister!
		rotMgr2, err := ipmgmt.NewRotationManager(ipmgmt.RotationManagerConfig{
			Store:      rotStore,
			Nodes:      updater,
			Reconciler: &stubClusterReconciler{},
			Prober:     failingStubProber{},
		})
		require.NoError(t, err, "NewRotationManager #2")
		_, err = rotMgr2.Plan(ctx, "admin", ipmgmt.PlanRequest{
			NodeID:  node.ID,
			NewIPv4: "192.0.2.66",
		})
		require.ErrorIs(t, err, ipmgmt.ErrRotationBusy)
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
		require.NoError(t, err, "listen admin")
		subLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			_ = adminLn.Close()
			require.NoError(t, err, "listen sub")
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
		require.NoError(t, err, "NewApp")

		ctx := context.Background()
		priv, pub, sid := generateTestRealityKeyPair(t)
		encPriv, err := app.box.EncryptString(priv)
		if err != nil {
			_ = app.Close(ctx)
			require.NoError(t, err, "EncryptString")
		}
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
			RealityPrivateKeyEnc: encPriv,
			RealityPublicKey:     pub,
			RealityShortID:       sid,
			Enabled:              true,
		}
		if err := app.Store().CreateNode(ctx, node); err != nil {
			_ = app.Close(ctx)
			require.NoError(t, err, "CreateNode")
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
			require.NoError(t, err, "InsertIPCheck(old)")
		}
		if err := app.Store().InsertIPCheck(ctx, recentCheck); err != nil {
			_ = app.Close(ctx)
			require.NoError(t, err, "InsertIPCheck(recent)")
		}

		appCtx, appCancel := context.WithCancel(context.Background())
		if err := app.Start(appCtx); err != nil {
			appCancel()
			_ = app.Close(ctx)
			require.NoError(t, err, "App.Start")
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
		require.NoError(t, app.Close(context.Background()), "App.Close")
		assert.True(t, prunedOld, "retention cleanup loop must prune IP checks older than MetricsRetentionDays while keeping recent checks")
		assert.GreaterOrEqual(t, factory.healthCalls.Load(), int32(1), "periodic drift reconciliation ticker must invoke agent Health RPC")
	})
}

func TestRealityKeygenCLI(t *testing.T) {
	// Usage / error paths.
	var out, errBuf bytes.Buffer
	require.Equal(t, 2, run([]string{"reality"}, nil, &out, &errBuf, noEnv))
	assert.Contains(t, errBuf.String(), "usage: waygated reality <keygen>")

	out.Reset()
	errBuf.Reset()
	require.Equal(t, 2, run([]string{"reality", "unknown"}, nil, &out, &errBuf, noEnv))
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"reality", "keygen", "--help"}, nil, &out, &errBuf, noEnv))
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 2, run([]string{"reality", "keygen", "extra"}, nil, &out, &errBuf, noEnv))

	// Human key/value output.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"reality", "keygen"}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	assert.Empty(t, errBuf.String(), "expected empty stderr for reality keygen")
	kv := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		parts := strings.SplitN(line, ":", 2)
		require.Len(t, parts, 2, "unexpected keygen line format: %q", line)
		kv[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	}
	priv1, pub1, sid1 := kv["private_key"], kv["public_key"], kv["short_id"]
	assert.Len(t, priv1, 43)
	assert.Len(t, pub1, 43)
	derived1, err := xray.DeriveRealityPublicKey(priv1)
	require.NoError(t, err, "DeriveRealityPublicKey(human)")
	assert.Equal(t, pub1, derived1)
	assert.Len(t, sid1, 16)
	_, err = hex.DecodeString(sid1)
	require.NoError(t, err, "human short_id %q must be valid hex", sid1)

	// JSON output.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"reality", "keygen", "--json"}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	assert.Empty(t, errBuf.String(), "expected empty stderr for reality keygen --json")
	var kp xray.RealityKeypair
	require.NoError(t, json.Unmarshal(out.Bytes(), &kp), "unmarshal keygen json: raw=%q", out.String())
	assert.Len(t, kp.PrivateKey, 43)
	assert.Len(t, kp.PublicKey, 43)
	derived2, err := xray.DeriveRealityPublicKey(kp.PrivateKey)
	require.NoError(t, err, "DeriveRealityPublicKey(json)")
	assert.Equal(t, kp.PublicKey, derived2)
	assert.Len(t, kp.ShortID, 16)
	_, err = hex.DecodeString(kp.ShortID)
	require.NoError(t, err, "json short_id %q must be valid hex", kp.ShortID)
	assert.NotEqual(t, priv1, kp.PrivateKey, "expected distinct private keys across invocations")
	assert.NotEqual(t, pub1, kp.PublicKey, "expected distinct public keys across invocations")
}

func TestPKIStatusCLI(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")

	// Usage check on missing subcommand.
	var out, errBuf bytes.Buffer
	require.Equal(t, 2, run([]string{"pki"}, nil, &out, &errBuf, noEnv))
	assert.Contains(t, errBuf.String(), "usage: waygated pki <init|issue-node|rotate-node|status>")

	// Fails closed (exit 1) when PKI directory or ca.crt is missing.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{"pki", "status", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv))
	require.NoError(t, os.MkdirAll(pkiDir, 0o700), "mkdir empty pkiDir")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{"pki", "status", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv))

	// Initialize PKI and issue two node certs in reverse alphabetical order to verify sorting.
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	require.Equal(t, 0, run([]string{
		"pki", "issue-node", "--pki-dir", pkiDir, "--name", "relay-1",
		"--ip", "10.250.0.2", "--dns", "relay-1.example.com",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	require.Equal(t, 0, run([]string{
		"pki", "issue-node", "--pki-dir", pkiDir, "--name", "exit-1",
		"--ip", "10.250.0.1,fd00:db8::1", "--dns", "exit-1.example.com",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())

	// Human output.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"pki", "status", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	human := out.String()
	assert.NotContains(t, human, "PRIVATE KEY", "pki status leaked private key material")
	for _, want := range []string{
		"ca/ca:", "cn=waygate-internal-ca",
		"client/waygated:", "cn=waygated",
		"node/exit-1:", "ip:10.250.0.1", "ip:fd00:db8::1", "dns:exit-1.example.com",
		"node/relay-1:", "ip:10.250.0.2", "dns:relay-1.example.com",
		"serial=", "expires=", "days_remaining=",
	} {
		assert.Contains(t, human, want, "pki status human output missing %q", want)
	}
	assert.Less(t, strings.Index(human, "node/exit-1:"), strings.Index(human, "node/relay-1:"), "expected sorted node order")

	// JSON output.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"pki", "status", "--pki-dir", pkiDir, "--json"}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	var report pkiStatusReport
	require.NoError(t, json.Unmarshal(out.Bytes(), &report), "decode pki status json: body=%s", out.String())
	require.Len(t, report.Certificates, 4)
	assert.Equal(t, "ca", report.Certificates[0].Role)
	assert.True(t, report.Certificates[0].IsCA)
	assert.Equal(t, "client", report.Certificates[1].Role)
	assert.Equal(t, "waygated", report.Certificates[1].Name)
	assert.Equal(t, "node", report.Certificates[2].Role)
	assert.Equal(t, "exit-1", report.Certificates[2].Name)
	assert.Equal(t, "node", report.Certificates[3].Role)
	assert.Equal(t, "relay-1", report.Certificates[3].Name)
	for _, c := range report.Certificates {
		assert.NotEmpty(t, c.SerialHex)
		assert.Positive(t, c.DaysRemaining)
		_, parseErr := time.Parse(time.RFC3339, c.NotAfter)
		require.NoError(t, parseErr, "cert %s not_after=%q must be RFC3339", c.Name, c.NotAfter)
	}

	// Symlink refusals (pkiDir symlink, ca.crt symlink, nodes/*.crt symlink).
	symPKI := filepath.Join(dir, "sym-pki")
	require.NoError(t, os.Symlink(pkiDir, symPKI), "symlink pkiDir")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{"pki", "status", "--pki-dir", symPKI}, nil, &out, &errBuf, noEnv))

	symNodeCert := filepath.Join(pkiDir, "nodes", "sym-node.crt")
	require.NoError(t, os.Symlink(filepath.Join(pkiDir, "nodes", "exit-1.crt"), symNodeCert), "symlink node cert")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{"pki", "status", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv))
	_ = os.Remove(symNodeCert)

	// Dangling symlink for waygated.crt must also fail closed.
	clientCertPath := filepath.Join(pkiDir, "waygated.crt")
	origClientBytes, err := os.ReadFile(clientCertPath)
	require.NoError(t, err, "read waygated.crt")
	require.NoError(t, os.Remove(clientCertPath), "remove waygated.crt")
	require.NoError(t, os.Symlink(filepath.Join(dir, "nonexistent.crt"), clientCertPath), "symlink waygated.crt")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{"pki", "status", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv))
	_ = os.Remove(clientCertPath)
	_ = os.WriteFile(clientCertPath, origClientBytes, 0o600)
}

func TestPKIRotateNodeCLI(t *testing.T) {
	dir := t.TempDir()
	pkiDir := filepath.Join(dir, "pki")
	outDir := filepath.Join(dir, "nodes-out")

	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	require.Equal(t, 0, run([]string{
		"pki", "issue-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--ip", "10.250.0.1,fd00:db8::1",
		"--dns", "exit-1.example.com",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())

	certPath := filepath.Join(outDir, "exit-1.crt")
	keyPath := filepath.Join(outDir, "exit-1.key")
	origInfo, err := pki.InspectCertFile(certPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(initial)")

	// 1. Rotate omitting --ip and --dns: automatically preserves existing IP & DNS SANs, uses --days 90.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "rotate-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--days", "90",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	assert.NotContains(t, out.String(), "PRIVATE KEY", "rotate-node leaked private key")
	assert.Contains(t, out.String(), certPath)
	assert.Contains(t, out.String(), "serial:")
	assert.Contains(t, out.String(), "expires:")

	rotInfo, err := pki.InspectCertFile(certPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(rotated)")
	assert.NotEmpty(t, rotInfo.SerialHex)
	assert.NotEqual(t, origInfo.SerialHex, rotInfo.SerialHex)
	assert.Equal(t, "exit-1", rotInfo.SubjectCN)
	assert.Equal(t, []string{"10.250.0.1", "fd00:db8::1"}, rotInfo.IPAddresses)
	assert.Equal(t, []string{"exit-1.example.com"}, rotInfo.DNSNames)
	assert.GreaterOrEqual(t, rotInfo.DaysRemaining, 88.0)
	assert.LessOrEqual(t, rotInfo.DaysRemaining, 91.0)
	for _, p := range []string{certPath, keyPath} {
		fi, statErr := os.Lstat(p)
		require.NoError(t, statErr, "lstat %s", p)
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm(), "%s mode", p)
	}

	// 2a. Rotate passing only --dns: preserves existing management IP SANs while updating DNS SANs.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "rotate-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--dns", "updated.example.com",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	dnsOnlyInfo, err := pki.InspectCertFile(certPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(dns-only)")
	assert.NotEqual(t, rotInfo.SerialHex, dnsOnlyInfo.SerialHex)
	assert.Equal(t, []string{"10.250.0.1", "fd00:db8::1"}, dnsOnlyInfo.IPAddresses)
	assert.Equal(t, []string{"updated.example.com"}, dnsOnlyInfo.DNSNames)

	// 2b. Rotate passing only --ip: preserves existing DNS SANs while updating IP SANs.
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "rotate-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--ip", "10.250.0.9",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	ipOnlyInfo, err := pki.InspectCertFile(certPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(ip-only)")
	assert.NotEqual(t, dnsOnlyInfo.SerialHex, ipOnlyInfo.SerialHex)
	assert.Equal(t, []string{"10.250.0.9"}, ipOnlyInfo.IPAddresses)
	assert.Equal(t, []string{"updated.example.com"}, ipOnlyInfo.DNSNames)

	// 2c. Rotate with explicit SAN override & --days 0 (pki.DefaultLeafValidity = 3y).
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{
		"pki", "rotate-node",
		"--pki-dir", pkiDir,
		"--out-dir", outDir,
		"--name", "exit-1",
		"--ip", "10.250.0.99",
		"--dns", "exit-override.example.com",
		"--days", "0",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	overrideInfo, err := pki.InspectCertFile(certPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(override)")
	assert.NotEqual(t, ipOnlyInfo.SerialHex, overrideInfo.SerialHex)
	assert.Equal(t, []string{"10.250.0.99"}, overrideInfo.IPAddresses)
	assert.Equal(t, []string{"exit-override.example.com"}, overrideInfo.DNSNames)
	assert.GreaterOrEqual(t, overrideInfo.DaysRemaining, 1090.0)
	assert.LessOrEqual(t, overrideInfo.DaysRemaining, 1096.0)

	// 2d. Corrupt existing .crt fails closed when either --ip or --dns is omitted (must not silently drop SANs).
	corruptCertPath := filepath.Join(outDir, "corrupt-node.crt")
	require.NoError(t, os.WriteFile(corruptCertPath, []byte("not-a-valid-pem-cert"), 0o600), "write corrupt cert")
	for _, partialArgs := range [][]string{
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "corrupt-node", "--dns", "updated.example.com"},
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "corrupt-node", "--ip", "10.250.0.10"},
	} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 1, run(partialArgs, nil, &out, &errBuf, noEnv), "corrupt existing cert %v stderr=%q", partialArgs, errBuf.String())
	}
	_ = os.Remove(corruptCertPath)

	// 3. Usage errors: missing existing cert with no SANs, out-of-range --days, bad IP, bad node name.
	for _, badArgs := range [][]string{
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "brand-new-node"},
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "exit-1", "--days", "-1"},
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "exit-1", "--days", "3651"},
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "exit-1", "--ip", "not-an-ip"},
		{"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir, "--name", "../escape", "--ip", "10.250.0.1"},
	} {
		out.Reset()
		errBuf.Reset()
		require.Equal(t, 2, run(badArgs, nil, &out, &errBuf, noEnv), "rotate-node %v stderr=%q", badArgs, errBuf.String())
	}

	// 4. Symlink refusal on target .crt, target .key, and out-dir.
	sentinel := filepath.Join(dir, "sentinel.txt")
	require.NoError(t, os.WriteFile(sentinel, []byte("untouched"), 0o600), "write sentinel")
	symKey := filepath.Join(outDir, "sym-node.key")
	require.NoError(t, os.Symlink(sentinel, symKey), "symlink symKey")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{
		"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir,
		"--name", "sym-node", "--ip", "10.250.0.5",
	}, nil, &out, &errBuf, noEnv))
	gotSentinel, err := os.ReadFile(sentinel)
	require.NoError(t, err)
	assert.Equal(t, "untouched", string(gotSentinel))

	symCert := filepath.Join(outDir, "sym-cert-node.crt")
	require.NoError(t, os.Symlink(sentinel, symCert), "symlink symCert")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{
		"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", outDir,
		"--name", "sym-cert-node", "--dns", "updated.example.com",
	}, nil, &out, &errBuf, noEnv))
	gotSentinel, err = os.ReadFile(sentinel)
	require.NoError(t, err)
	assert.Equal(t, "untouched", string(gotSentinel))

	symOut := filepath.Join(dir, "sym-out")
	require.NoError(t, os.Symlink(outDir, symOut), "symlink symOut")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 1, run([]string{
		"pki", "rotate-node", "--pki-dir", pkiDir, "--out-dir", symOut,
		"--name", "exit-1",
	}, nil, &out, &errBuf, noEnv))
}

func TestAppReloadPKILiveHotReload(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(dataDir, "pki")
	nodeDir := filepath.Join(baseDir, "node-pki")

	var out, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	require.Equal(t, 0, run([]string{
		"pki", "issue-node", "--pki-dir", pkiDir, "--out-dir", nodeDir,
		"--name", "exit-hot", "--ip", "127.0.0.1",
	}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())

	caCertPath := filepath.Join(pkiDir, "ca.crt")
	caKeyPath := filepath.Join(pkiDir, "ca.key")
	clientCertPath := filepath.Join(pkiDir, "waygated.crt")
	clientKeyPath := filepath.Join(pkiDir, "waygated.key")

	initialClientInfo, err := pki.InspectCertFile(clientCertPath, time.Now().UTC())
	require.NoError(t, err, "InspectCertFile(initial client)")

	// Start a real loopback mTLS agent.Server recording presented client certificate serials.
	serverTLS, err := pki.ServerTLSConfigFromFiles(
		caCertPath,
		filepath.Join(nodeDir, "exit-hot.crt"),
		filepath.Join(nodeDir, "exit-hot.key"),
		pki.DefaultClientCN,
	)
	require.NoError(t, err, "ServerTLSConfigFromFiles")
	origVerify := serverTLS.VerifyConnection
	var seenSerial atomic.Value
	serverTLS.VerifyConnection = func(cs tls.ConnectionState) error {
		if vErr := origVerify(cs); vErr != nil {
			return vErr
		}
		if len(cs.PeerCertificates) > 0 && cs.PeerCertificates[0].SerialNumber != nil {
			seenSerial.Store(fmt.Sprintf("%x", cs.PeerCertificates[0].SerialNumber))
		}
		return nil
	}

	xrayDir := filepath.Join(baseDir, "agent-xray")
	xrayMgr, err := agent.NewXrayManager(agent.XrayManagerConfig{
		ConfigPath:          filepath.Join(xrayDir, "config.json"),
		LastGoodPath:        filepath.Join(xrayDir, "last-good.json"),
		Runner:              &e2eXrayRunner{running: true, version: "25.3.6", instanceID: "inst-hot"},
		HealthCheckAttempts: 1,
		HealthCheckInterval: 5 * time.Millisecond,
	})
	require.NoError(t, err, "NewXrayManager")
	sysMetrics := agent.NewSysMetricsCollector(agent.SysMetricsConfig{
		ProcRoot: writeProcFixture(t, "0.25"),
		DiskPath: xrayDir,
		DiskStatFunc: func(_ string) (uint64, uint64, error) {
			return 20 << 30, 100 << 30, nil
		},
	})
	agentLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen agent")
	agentSrv, err := agent.NewServer(agent.ServerConfig{
		ListenAddr:  agentLn.Addr().String(),
		Role:        "exit",
		TLSConfig:   serverTLS,
		XrayManager: xrayMgr,
		SysMetrics:  sysMetrics,
	})
	if err != nil {
		_ = agentLn.Close()
		require.NoError(t, err, "agent.NewServer")
	}
	agentCtx, agentCancel := context.WithCancel(context.Background())
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		_ = agentSrv.Serve(agentCtx, agentLn)
	}()
	t.Cleanup(func() {
		agentCancel()
		<-agentDone
	})

	// Boot real App backed by pki.ClientTLSReloader.
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.DBPath = filepath.Join(dataDir, "waygate.db")
	cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
	cfg.PKIDir = pkiDir
	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err, "listen admin")
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err, "listen sub")
	}
	app, err := NewApp(&cfg, WithListeners(adminLn, subLn))
	require.NoError(t, err, "NewApp")
	ctx, cancel := context.WithCancel(context.Background())
	if err := app.Start(ctx); err != nil {
		cancel()
		_ = app.Close(context.Background())
		require.NoError(t, err, "App.Start")
	}
	t.Cleanup(func() {
		cancel()
		_ = app.Close(context.Background())
	})

	node := &store.Node{
		Name:        "exit-hot",
		Role:        "exit",
		AgentAddr:   agentLn.Addr().String(),
		PublicIPv4:  "198.51.100.10",
		RealityMode: "self_steal",
		RealitySNI:  "exit.example.com",
		Enabled:     true,
	}
	require.NoError(t, app.Store().CreateNode(ctx, node), "CreateNode")

	// 1. Initial call presents initial client cert serial.
	_, err = app.Syncer().FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name, Role: node.Role, Enabled: true})
	require.NoError(t, err, "initial FetchNodeSnapshot")
	gotSerial, _ := seenSerial.Load().(string)
	assert.Equal(t, initialClientInfo.SerialHex, gotSerial)

	// 2. Rotate waygated client cert on disk and hot-reload via App.ReloadPKI() without restarting App.
	ca, err := pki.LoadCA(caCertPath, caKeyPath)
	require.NoError(t, err, "LoadCA")
	defer crypto.SecureZero(ca.KeyPEM)
	rotatedClient, err := pki.IssueClientCert(ca)
	require.NoError(t, err, "IssueClientCert")
	defer crypto.SecureZero(rotatedClient.KeyPEM)
	require.NoError(t, pki.SaveCertKey(clientCertPath, clientKeyPath, rotatedClient), "SaveCertKey(rotated client)")
	rotatedSerial := fmt.Sprintf("%x", rotatedClient.Cert.SerialNumber)
	require.NotEqual(t, initialClientInfo.SerialHex, rotatedSerial)

	require.NoError(t, app.ReloadPKI(), "App.ReloadPKI")
	_, err = app.Syncer().FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name, Role: node.Role, Enabled: true})
	require.NoError(t, err, "post-reload FetchNodeSnapshot")
	gotSerial, _ = seenSerial.Load().(string)
	assert.Equal(t, rotatedSerial, gotSerial)

	// 3. Corrupted cert on disk causes ReloadPKI() to fail while keeping existing credentials active!
	require.NoError(t, os.WriteFile(clientCertPath, []byte("corrupted-pem"), 0o600), "corrupt client cert")
	require.Error(t, app.ReloadPKI(), "ReloadPKI must fail on corrupted cert")
	_, err = app.Syncer().FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name, Role: node.Role, Enabled: true})
	require.NoError(t, err, "FetchNodeSnapshot should continue working with cached credentials after failed reload")
	gotSerial, _ = seenSerial.Load().(string)
	assert.Equal(t, rotatedSerial, gotSerial)

	// 4. Uninitialized PKI at startup can be activated later via App.ReloadPKI() after pki init.
	uninitData := filepath.Join(baseDir, "uninit-data")
	uninitPKI := filepath.Join(uninitData, "pki")
	uninitCfg := config.Default()
	uninitCfg.DataDir = uninitData
	uninitCfg.DBPath = filepath.Join(uninitData, "waygate.db")
	uninitCfg.MasterKeyPath = filepath.Join(uninitData, "master.key")
	uninitCfg.PKIDir = uninitPKI
	uninitApp, err := NewApp(&uninitCfg)
	require.NoError(t, err, "NewApp(uninitialized PKI)")
	t.Cleanup(func() { _ = uninitApp.Close(context.Background()) })

	require.Error(t, uninitApp.ReloadPKI(), "ReloadPKI must fail while PKI files are still absent")
	out.Reset()
	errBuf.Reset()
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", uninitPKI}, nil, &out, &errBuf, noEnv), "stderr=%s", errBuf.String())
	require.NoError(t, uninitApp.ReloadPKI(), "ReloadPKI must activate freshly initialized PKI")
}

func TestAppLoadsProvidersDirAndResolvesPlugins(t *testing.T) {
	baseDir := t.TempDir()
	dataDir := filepath.Join(baseDir, "data")
	pkiDir := filepath.Join(baseDir, "pki")
	pluginDir := filepath.Join(baseDir, "providers.d")
	require.NoError(t, os.MkdirAll(dataDir, 0o700))
	require.NoError(t, os.MkdirAll(pluginDir, 0o750))
	var outBuf, errBuf bytes.Buffer
	require.Equal(t, 0, run([]string{"pki", "init", "--pki-dir", pkiDir}, nil, &outBuf, &errBuf, noEnv), "stderr=%s", errBuf.String())

	vmBin := filepath.Join(pluginDir, "example-vm")
	buildCmd := exec.Command("go", "build", "-o", vmBin, "../../cmd/waygate-provider-example")
	out, err := buildCmd.CombinedOutput()
	require.NoError(t, err, "build waygate-provider-example: %s", string(out))
	require.NoError(t, os.Chmod(vmBin, 0o750))
	warmCmd := exec.Command(vmBin)
	warmCmd.Stdin = strings.NewReader(`{"protocol_version":1,"action":"manifest"}`)
	warmOut, warmErr := warmCmd.CombinedOutput()
	require.NoError(t, warmErr, "warm waygate-provider-example: %s", string(warmOut))

	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.DBPath = filepath.Join(dataDir, "waygate.db")
	cfg.MasterKeyPath = filepath.Join(dataDir, "master.key")
	cfg.PKIDir = pkiDir
	cfg.ProvidersDir = pluginDir

	adminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	subLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = adminLn.Close()
		require.NoError(t, err)
	}

	app, err := NewApp(&cfg, WithListeners(adminLn, subLn))
	require.NoError(t, err)
	defer func() { _ = app.Close(context.Background()) }()

	desc, ok := app.providerRegistry.GetDescriptor("example-vm")
	require.True(t, ok)
	assert.Equal(t, ipmgmt.SourcePlugin, desc.Source)
	assert.Equal(t, ipmgmt.CategoryVM, desc.Category)

	// Unsafe symlink providers_dir fails NewApp closed.
	symDir := filepath.Join(baseDir, "sym-providers")
	require.NoError(t, os.Symlink(pluginDir, symDir))
	badCfg := cfg
	badCfg.DataDir = filepath.Join(baseDir, "data2")
	badCfg.DBPath = filepath.Join(badCfg.DataDir, "waygate.db")
	badCfg.MasterKeyPath = filepath.Join(badCfg.DataDir, "master.key")
	badCfg.ProvidersDir = symDir
	badAdminLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	badSubLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = badAdminLn.Close()
		require.NoError(t, err)
	}
	_, err = NewApp(&badCfg, WithListeners(badAdminLn, badSubLn))
	require.Error(t, err)
}
