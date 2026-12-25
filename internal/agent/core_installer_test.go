package agent

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func buildFakeXrayBinary(ver string, failTest bool, failVersion bool, extraComment string) []byte {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	if extraComment != "" {
		b.WriteString("# " + extraComment + "\n")
	}
	b.WriteString("if [ \"$1\" = \"version\" ]; then\n")
	if failVersion {
		b.WriteString("  echo 'broken binary -----BEGIN PRIVATE KEY-----' >&2\n  exit 1\n")
	} else {
		fmt.Fprintf(&b, "  echo 'Xray %s (Xray, Penetrates Everything.)'\n  exit 0\n", ver)
	}
	b.WriteString("fi\n")
	b.WriteString("if [ \"$1\" = \"run\" ] && [ \"$2\" = \"-test\" ]; then\n")
	if failTest {
		b.WriteString("  echo 'invalid config for candidate binary' >&2\n  exit 1\n")
	} else {
		b.WriteString("  exit 0\n")
	}
	b.WriteString("fi\n")
	b.WriteString("exit 0\n")
	return []byte(b.String())
}

func buildZipWithFiles(t *testing.T, entries []zipEntrySpec) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		} else {
			hdr.SetMode(0o755)
		}
		w, err := zw.CreateHeader(hdr)
		require.NoError(t, err)
		_, err = w.Write(e.data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

type zipEntrySpec struct {
	name string
	data []byte
	mode os.FileMode
}

func sha256Of(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testServerTLSConfig(t *testing.T, srv *httptest.Server) *tls.Config {
	t.Helper()
	tr, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok, "expected *http.Transport on httptest.Server client")
	require.NotNil(t, tr.TLSClientConfig)
	return tr.TLSClientConfig.Clone()
}

func waitForInstallDone(t *testing.T, statusFn func() proto.InstallCoreStatusResponse) proto.InstallCoreStatusResponse {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st := statusFn()
		switch st.State {
		case proto.CoreInstallStateSucceeded, proto.CoreInstallStateRolledBack, proto.CoreInstallStateFailed:
			return st
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for core install job to finish (last state=%+v)", statusFn())
	return proto.InstallCoreStatusResponse{}
}

type testSwapHooks struct {
	mu              sync.Mutex
	activeRunning   bool
	restartErrs     []error
	rollbackErr     error
	restartCalls    int
	rollbackCalls   int
	onRestart       func(callNum int)
	seenDuringSwap  []string
	coresDirForSnap string
}

func (h *testSwapHooks) ExecuteUnderLock(_ context.Context, fn func(sctx CoreSwapContext) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return fn(&testSwapCtx{h: h})
}

type testSwapCtx struct {
	h *testSwapHooks
}

func (s *testSwapCtx) IsXrayActiveAndRunning(_ context.Context) bool {
	return s.h.activeRunning
}

func (s *testSwapCtx) RestartAndVerifyXray(_ context.Context) error {
	s.h.restartCalls++
	if s.h.coresDirForSnap != "" {
		if target, err := os.Readlink(ManagedXrayCurrentPath(s.h.coresDirForSnap)); err == nil {
			s.h.seenDuringSwap = append(s.h.seenDuringSwap, target)
		}
	}
	if s.h.onRestart != nil {
		s.h.onRestart(s.h.restartCalls)
	}
	idx := s.h.restartCalls - 1
	if idx < len(s.h.restartErrs) {
		return s.h.restartErrs[idx]
	}
	return nil
}

func (s *testSwapCtx) RestartXrayOnly(_ context.Context) error {
	s.h.rollbackCalls++
	if s.h.coresDirForSnap != "" {
		if target, err := os.Readlink(ManagedXrayCurrentPath(s.h.coresDirForSnap)); err == nil {
			s.h.seenDuringSwap = append(s.h.seenDuringSwap, "rollback:"+target)
		}
	}
	return s.h.rollbackErr
}

func TestCoreInstallerURLDownloadBinaryAndZip(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")
	xrayCfg := filepath.Join(base, "xray", "config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(xrayCfg), 0o700))
	require.NoError(t, os.WriteFile(xrayCfg, []byte(`{"inbounds":[]}`), 0o600))

	binV1 := buildFakeXrayBinary("25.3.0", false, false, "v1")
	zipV2 := buildZipWithFiles(t, []zipEntrySpec{
		{name: "LICENSE", data: []byte("MPL-2.0"), mode: 0o644},
		{name: "xray", data: buildFakeXrayBinary("25.4.0", false, false, "v2"), mode: 0o755},
	})

	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/XTLS/Xray-core/releases/download/v25.3.0/xray":
			_, _ = w.Write(binV1)
		case "/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip":
			_, _ = w.Write(zipV2)
		default:
			http.NotFound(w, r)
		}
	}))
	defer dlSrv.Close()

	hooks := &testSwapHooks{activeRunning: true, coresDirForSnap: coresDir}
	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:             coresDir,
		XrayConfigPath:       xrayCfg,
		SwapHooks:            hooks,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(u *url.URL) error {
			if u.Host != strings.TrimPrefix(dlSrv.URL, "https://") {
				return errors.New("unexpected test host")
			}
			return nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	assert.Equal(t, proto.CoreInstallStateIdle, installer.Status().State)

	// 1. Direct HTTPS binary download.
	resp1, err := installer.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.3.0",
		SHA256:    sha256Of(binV1),
		SourceURL: dlSrv.URL + "/XTLS/Xray-core/releases/download/v25.3.0/xray",
		Format:    proto.CoreInstallFormatBinary,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp1.JobID)
	assert.Equal(t, proto.CoreInstallStateDownloading, resp1.State)

	st1 := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateSucceeded, st1.State)
	assert.Equal(t, "v25.3.0", st1.Version)
	assert.Empty(t, st1.PreviousVersion)
	assert.Equal(t, 100, st1.ProgressPct)
	assert.Empty(t, st1.Error)
	assert.NotEmpty(t, st1.StartedAt)
	assert.NotEmpty(t, st1.FinishedAt)

	resolved, ok := ResolveManagedXrayBinary(coresDir)
	require.True(t, ok)
	assert.Equal(t, ManagedXrayCurrentPath(coresDir), resolved)
	target1, err := os.Readlink(resolved)
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.3.0/xray", target1)

	binInfo, err := os.Stat(filepath.Join(coresDir, "xray", "versions", "v25.3.0", "xray"))
	require.NoError(t, err)
	assert.Equal(t, managedCoreBinMode, binInfo.Mode().Perm())

	// 2. Direct HTTPS zip download (auto-detected format from .zip suffix) upgrades v25.3.0 -> v25.4.0.
	resp2, err := installer.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.4.0",
		SHA256:    sha256Of(zipV2),
		SourceURL: dlSrv.URL + "/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
	})
	require.NoError(t, err)
	assert.NotEqual(t, resp1.JobID, resp2.JobID)

	st2 := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateSucceeded, st2.State)
	assert.Equal(t, "v25.4.0", st2.Version)
	assert.Equal(t, "v25.3.0", st2.PreviousVersion)

	curTarget, err := os.Readlink(filepath.Join(coresDir, "xray", "current"))
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.4.0/xray", curTarget)

	prevTarget, err := os.Readlink(filepath.Join(coresDir, "xray", "previous"))
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.3.0/xray", prevTarget)
	assert.Equal(t, 2, hooks.restartCalls)
	assert.Equal(t, 0, hooks.rollbackCalls)
}

func TestCoreInstallerValidationURLAllowlistSSRFAndRedirects(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")
	validSHA := strings.Repeat("a", 64)

	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir: coresDir,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	// 1. Core type validation.
	_, err = installer.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeHAProxy,
		Version:   "v2.8.10",
		SHA256:    validSHA,
		SourceURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
	})
	require.ErrorIs(t, err, ErrUnsupportedCoreInstall)

	_, err = installer.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  "unknown",
		Version:   "v25.4.0",
		SHA256:    validSHA,
		SourceURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
	})
	require.ErrorIs(t, err, ErrInvalidInstallRequest)

	// 2. Version validation.
	badVersions := []string{
		"",
		"../v25.4.0",
		"v25.4.0/extra",
		"v25.4.0\\extra",
		"v25",
		"v25.4.0\n",
		" v25.4.0",
		"v1.2.3-" + strings.Repeat("a", 65),
	}
	for _, bv := range badVersions {
		_, err = installer.StartURLInstall(proto.InstallCoreRequest{
			CoreType:  CoreTypeXray,
			Version:   bv,
			SHA256:    validSHA,
			SourceURL: "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		})
		require.ErrorIs(t, err, ErrInvalidInstallRequest, "version %q must be rejected", bv)
	}

	// 3. Production URL allowlist validation.
	badURLs := []string{
		"",
		"http://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		"https://evil.example.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		"https://github.com/other/repo/releases/download/v25.4.0/Xray-linux-64.zip",
		"https://user:pass@github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		"https://github.com:8443/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip",
		"https://github.com/XTLS/Xray-core/releases/download/../other/Xray-linux-64.zip",
		"https://github.com/XTLS/Xray-core/releases/download/%2e%2e/other/Xray-linux-64.zip",
		"https://github.com/XTLS/Xray-core/releases/download/",
	}
	for _, bu := range badURLs {
		_, err = validateInstallSourceURL(bu, nil)
		require.ErrorIs(t, err, ErrInvalidInstallRequest, "source_url %q must be rejected", bu)
	}
	parsedGood, err := validateInstallSourceURL("https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip", nil)
	require.NoError(t, err)
	assert.Equal(t, "github.com", parsedGood.Hostname())

	// 4. SSRF dialer blocks loopback, RFC 1918, ULA, link-local, CGNAT, multicast, and DNS rebinding to private IPs.
	blockedIPs := []string{
		"127.0.0.1",
		"10.250.0.1",
		"172.28.240.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"224.0.0.1",
		"::1",
		"fd00:db8::1",
		"fe80::1",
	}
	for _, rawIP := range blockedIPs {
		_, dialErr := installer.resolveAndValidateDialIPs(context.Background(), rawIP)
		require.Error(t, dialErr, "literal IP %s must be blocked by SSRF dialer", rawIP)
		assert.Contains(t, dialErr.Error(), "ssrf blocked")
	}

	dnsInstaller, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir: coresDir,
		LookupIP: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return []netip.Addr{
				netip.MustParseAddr("198.51.100.10"),
				netip.MustParseAddr("127.0.0.1"), // mixed public+loopback must fail closed
			}, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = dnsInstaller.Close() })
	_, err = dnsInstaller.resolveAndValidateDialIPs(context.Background(), "objects.githubusercontent.com")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ssrf blocked")

	// 5. Redirect validator blocks HTTP downgrade, private IPs, non-GitHub hosts, credentials, and >5 redirects.
	dummyReq := httptest.NewRequest(http.MethodGet, "https://github.com/XTLS/Xray-core/releases/download/v25.4.0/Xray-linux-64.zip", nil)
	badRedirects := []struct {
		name string
		raw  string
		via  []*http.Request
	}{
		{"http downgrade", "http://objects.githubusercontent.com/asset", []*http.Request{dummyReq}},
		{"loopback redirect", "https://127.0.0.1/asset", []*http.Request{dummyReq}},
		{"private redirect", "https://10.250.0.5/asset", []*http.Request{dummyReq}},
		{"link-local redirect", "https://169.254.169.254/latest/meta-data", []*http.Request{dummyReq}},
		{"credentials in redirect", "https://u:p@objects.githubusercontent.com/asset", []*http.Request{dummyReq}},
		{"non-github redirect", "https://evil.example.com/asset", []*http.Request{dummyReq}},
		{"non-443 redirect port on githubusercontent", "https://objects.githubusercontent.com:8443/asset", []*http.Request{dummyReq}},
		{"non-443 redirect port on github.com", "https://github.com:8443/asset", []*http.Request{dummyReq}},
		{"too many redirects", "https://objects.githubusercontent.com/asset", []*http.Request{dummyReq, dummyReq, dummyReq, dummyReq, dummyReq, dummyReq}},
	}
	for _, tc := range badRedirects {
		u, perr := url.Parse(tc.raw)
		require.NoError(t, perr)
		require.Error(t, validateDownloadRedirect(u, tc.via, false, false), "redirect case %q must fail", tc.name)
	}
	okRedir, err := url.Parse("https://objects.githubusercontent.com/github-production-release-asset/xray.zip")
	require.NoError(t, err)
	require.NoError(t, validateDownloadRedirect(okRedir, []*http.Request{dummyReq}, false, false))

	// 6. Real TLS server redirect loop (>5 redirects) fails closed end-to-end.
	var hops atomic.Int32
	redirSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hops.Add(1)
		http.Redirect(w, r, fmt.Sprintf("/hop/%d", n), http.StatusFound)
	}))
	defer redirSrv.Close()

	redirInstaller, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:             coresDir,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, redirSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = redirInstaller.Close() })

	_, err = redirInstaller.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.4.0",
		SHA256:    validSHA,
		SourceURL: redirSrv.URL + "/start",
	})
	require.NoError(t, err)
	st := waitForInstallDone(t, redirInstaller.Status)
	assert.Equal(t, proto.CoreInstallStateFailed, st.State)
	assert.Contains(t, st.Error, "too many redirects")
}

func TestCoreInstallerZipSlipAndMaliciousArchives(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	bin := buildFakeXrayBinary("25.4.0", false, false, "ok")

	cases := []struct {
		name    string
		entries []zipEntrySpec
	}{
		{
			name: "parent traversal entry",
			entries: []zipEntrySpec{
				{name: "../evil", data: []byte("pwn")},
				{name: "xray", data: bin},
			},
		},
		{
			name: "absolute path entry",
			entries: []zipEntrySpec{
				{name: "/etc/passwd", data: []byte("pwn")},
				{name: "xray", data: bin},
			},
		},
		{
			name: "backslash traversal entry",
			entries: []zipEntrySpec{
				{name: `..\evil`, data: []byte("pwn")},
				{name: "xray", data: bin},
			},
		},
		{
			name: "symlink xray entry",
			entries: []zipEntrySpec{
				{name: "xray", data: []byte("/bin/sh"), mode: os.ModeSymlink | 0o777},
			},
		},
		{
			name: "directory xray entry",
			entries: []zipEntrySpec{
				{name: "xray/", data: nil, mode: os.ModeDir | 0o755},
			},
		},
		{
			name: "missing xray entry",
			entries: []zipEntrySpec{
				{name: "README.md", data: []byte("hello")},
			},
		},
		{
			name: "duplicate xray entries",
			entries: []zipEntrySpec{
				{name: "xray", data: bin},
				{name: "./xray", data: bin},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			zipBytes := buildZipWithFiles(t, tc.entries)
			zipPath := filepath.Join(base, strings.ReplaceAll(tc.name, " ", "_")+".zip")
			dstPath := filepath.Join(base, strings.ReplaceAll(tc.name, " ", "_")+"_out")
			require.NoError(t, os.WriteFile(zipPath, zipBytes, 0o600))
			err := extractXrayFromZip(zipPath, dstPath)
			require.Error(t, err)
			_, statErr := os.Stat(dstPath)
			assert.ErrorIs(t, statErr, os.ErrNotExist, "failed extraction must not leave output file behind")
		})
	}
}

func TestCoreInstallerPreSwapTestFailureDoesNotSwap(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")
	xrayCfg := filepath.Join(base, "xray", "config.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(xrayCfg), 0o700))
	require.NoError(t, os.WriteFile(xrayCfg, []byte(`{"inbounds":[]}`), 0o600))

	hooks := &testSwapHooks{activeRunning: true}
	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:       coresDir,
		XrayConfigPath: xrayCfg,
		SwapHooks:      hooks,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	// Install valid v25.3.0 first.
	goodV1 := buildFakeXrayBinary("25.3.0", false, false, "v1")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.3.0",
		SHA256:   sha256Of(goodV1),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(goodV1))
	require.NoError(t, err)
	require.Equal(t, proto.CoreInstallStateSucceeded, waitForInstallDone(t, installer.Status).State)

	// Candidate v25.4.0 fails `xray run -test -c <config>` -> must NOT swap current!
	badTestV2 := buildFakeXrayBinary("25.4.0", true, false, "bad-test")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(badTestV2),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(badTestV2))
	require.NoError(t, err)
	st := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateFailed, st.State)
	assert.Contains(t, st.Error, "pre-swap test failed")

	curTarget, err := os.Readlink(filepath.Join(coresDir, "xray", "current"))
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.3.0/xray", curTarget, "current symlink must remain on v25.3.0")
	assert.Equal(t, 1, hooks.restartCalls, "service must not be restarted when pre-swap test fails")

	// Candidate v25.4.1 fails `xray version` -> must NOT swap and must redact secrets from stderr!
	badVerV3 := buildFakeXrayBinary("25.4.1", false, true, "bad-ver")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.1",
		SHA256:   sha256Of(badVerV3),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(badVerV3))
	require.NoError(t, err)
	stVer := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateFailed, stVer.State)
	assert.NotContains(t, stVer.Error, "PRIVATE KEY")
	curTarget, err = os.Readlink(filepath.Join(coresDir, "xray", "current"))
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.3.0/xray", curTarget)
}

func TestCoreInstallerPostRestartRollbackAndReinstall(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")

	hooks := &testSwapHooks{
		activeRunning:   true,
		coresDirForSnap: coresDir,
	}
	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:  coresDir,
		SwapHooks: hooks,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	// 1. Fresh install v25.3.0 succeeds.
	v1Bytes := buildFakeXrayBinary("25.3.0", false, false, "v1-original")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.3.0",
		SHA256:   sha256Of(v1Bytes),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(v1Bytes))
	require.NoError(t, err)
	require.Equal(t, proto.CoreInstallStateSucceeded, waitForInstallDone(t, installer.Status).State)

	// 2. Same version without reinstall=true -> 409 ErrVersionAlreadyInstalled.
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType:  CoreTypeXray,
		Version:   "v25.3.0",
		SHA256:    sha256Of(v1Bytes),
		Format:    proto.CoreInstallFormatBinary,
		Reinstall: false,
	}, bytes.NewReader(v1Bytes))
	require.ErrorIs(t, err, ErrVersionAlreadyInstalled)

	// 3. Upgrade v25.3.0 -> v25.4.0 fails post-restart readiness -> automatic symlink rollback to v25.3.0!
	hooks.mu.Lock()
	hooks.restartErrs = []error{nil, errors.New("grpc readiness check timed out")}
	hooks.mu.Unlock()

	v2Bytes := buildFakeXrayBinary("25.4.0", false, false, "v2-broken-runtime")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(v2Bytes),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(v2Bytes))
	require.NoError(t, err)

	stRB := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateRolledBack, stRB.State)
	assert.Equal(t, "v25.4.0", stRB.Version)
	assert.Equal(t, "v25.3.0", stRB.PreviousVersion)
	assert.Contains(t, stRB.Error, "rolled back")

	curTarget, err := os.Readlink(filepath.Join(coresDir, "xray", "current"))
	require.NoError(t, err)
	assert.Equal(t, "versions/v25.3.0/xray", curTarget, "current must roll back to previous target")
	assert.Equal(t, 1, hooks.rollbackCalls)

	// 4. Reinstall same version v25.3.0 with reinstall=true succeeds and replaces bytes.
	hooks.mu.Lock()
	hooks.restartErrs = nil
	hooks.mu.Unlock()

	v1Reinstall := buildFakeXrayBinary("25.3.0", false, false, "v1-reinstalled-good")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType:  CoreTypeXray,
		Version:   "v25.3.0",
		SHA256:    sha256Of(v1Reinstall),
		Format:    proto.CoreInstallFormatBinary,
		Reinstall: true,
	}, bytes.NewReader(v1Reinstall))
	require.NoError(t, err)
	stRe := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateSucceeded, stRe.State)
	assert.True(t, stRe.Reinstall)

	diskBytes, err := os.ReadFile(filepath.Join(coresDir, "xray", "versions", "v25.3.0", "xray"))
	require.NoError(t, err)
	assert.Equal(t, v1Reinstall, diskBytes)

	// 5. Reinstall same version v25.3.0 with post-restart failure rolls back the exact previous bytes!
	hooks.mu.Lock()
	hooks.restartCalls = 0
	hooks.restartErrs = []error{errors.New("service crashed after reinstall")}
	hooks.mu.Unlock()

	v1BrokenReinstall := buildFakeXrayBinary("25.3.0", false, false, "v1-reinstall-bad")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType:  CoreTypeXray,
		Version:   "v25.3.0",
		SHA256:    sha256Of(v1BrokenReinstall),
		Format:    proto.CoreInstallFormatBinary,
		Reinstall: true,
	}, bytes.NewReader(v1BrokenReinstall))
	require.NoError(t, err)
	stReRB := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateRolledBack, stReRB.State)

	restoredBytes, err := os.ReadFile(filepath.Join(coresDir, "xray", "versions", "v25.3.0", "xray"))
	require.NoError(t, err)
	assert.Equal(t, v1Reinstall, restoredBytes, "reinstall rollback must restore previous binary bytes")
}

func TestCoreInstallerFreshInstallRollbackRemovesCurrentSymlink(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")

	hooks := &testSwapHooks{
		activeRunning: true,
		restartErrs:   []error{errors.New("new managed xray failed to start")},
	}
	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:  coresDir,
		SwapHooks: hooks,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	bin := buildFakeXrayBinary("25.4.0", false, false, "fresh")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(bin),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(bin))
	require.NoError(t, err)

	st := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateRolledBack, st.State)
	_, ok := ResolveManagedXrayBinary(coresDir)
	assert.False(t, ok, "fresh install rollback must remove current symlink to restore fallback system binary")
	assert.Equal(t, 1, hooks.rollbackCalls)
}

func TestCoreInstallerSymlinkParentRejectedFailClosed(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	realDir := filepath.Join(base, "real-cores")
	require.NoError(t, os.MkdirAll(realDir, 0o700))
	symCores := filepath.Join(base, "sym-cores")
	require.NoError(t, os.Symlink(realDir, symCores))

	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir: symCores,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	bin := buildFakeXrayBinary("25.4.0", false, false, "sym")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(bin),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(bin))
	require.ErrorIs(t, err, ErrSymlink)

	// Escaping symlink at current inside a real coresDir is also rejected fail-closed.
	cleanCores := filepath.Join(base, "clean-cores")
	xrayDir := filepath.Join(cleanCores, "xray")
	require.NoError(t, os.MkdirAll(xrayDir, 0o700))
	require.NoError(t, os.Symlink("/bin/sh", filepath.Join(xrayDir, "current")))

	_, ok := ResolveManagedXrayBinary(cleanCores)
	assert.False(t, ok, "escaping current symlink must not resolve")

	cleanInstaller, err := NewCoreInstaller(CoreInstallerConfig{CoresDir: cleanCores})
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanInstaller.Close() })
	_, err = cleanInstaller.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(bin),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(bin))
	require.ErrorIs(t, err, ErrSymlink)
}

func TestServerCoreInstallEndToEndMTLSUploadConcurrent409AndManagedResolution(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")
	statePath := filepath.Join(base, "state", "state.json")
	xrayCfg := filepath.Join(base, "xray", "config.json")
	missingFallbackXray := filepath.Join(base, "missing-xray-bin")

	xrayRunner, err := NewExecXrayRunner(ExecXrayRunnerConfig{
		XrayBin:  missingFallbackXray,
		CoresDir: coresDir,
	})
	require.NoError(t, err)

	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       statePath,
		CoresDir:        coresDir,
		XrayRunner:      xrayRunner,
		XrayBin:         missingFallbackXray,
		XrayConfigPath:  xrayCfg,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ctrl.Close() })

	// Set up a gated TLS server so we can deterministically test concurrent 409 install_in_progress!
	blockDownload := make(chan struct{})
	downloadStarted := make(chan struct{})
	slowBin := buildFakeXrayBinary("25.5.0", false, false, "slow")
	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(downloadStarted)
		<-blockDownload
		_, _ = w.Write(slowBin)
	}))
	defer dlSrv.Close()

	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:             coresDir,
		XrayConfigPath:       xrayCfg,
		SwapHooks:            ctrl,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	probeLauncher := &ExecProbeLauncher{XrayBin: missingFallbackXray, CoresDir: coresDir}
	prober, err := NewProber(ProberConfig{Launcher: probeLauncher, AllowPrivateTargets: true})
	require.NoError(t, err)

	pkiBundle := makeTestPKIBundle(t)
	srvTLS, cliTLS := pkiBundle.serverTLS, pkiBundle.clientTLS
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		TLSConfig:     srvTLS,
		CoreManager:   ctrl,
		CoreInstaller: installer,
		Prober:        prober,
	})
	require.NoError(t, err)

	httpSrv := httptest.NewUnstartedServer(srv.Handler())
	httpSrv.TLS = srvTLS.Clone()
	httpSrv.StartTLS()
	defer httpSrv.Close()

	client, err := proto.NewAgentClient(httpSrv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()

	// 1. Before install: xray unavailable, Managed=false, SupportsUpstreamProbe=false, SupportsCoreInstall=true.
	healthBefore, err := client.Health(ctx)
	require.NoError(t, err)
	require.NotNil(t, healthBefore.Capabilities)
	assert.True(t, healthBefore.Capabilities.SupportsCoreInstall)
	assert.False(t, healthBefore.Capabilities.SupportsUpstreamProbe)
	require.Len(t, healthBefore.InstalledCores, 3)
	assert.Equal(t, CoreTypeXray, healthBefore.InstalledCores[0].Type)
	assert.False(t, healthBefore.InstalledCores[0].Available)
	assert.False(t, healthBefore.InstalledCores[0].Managed)

	// 2. Upload with bad SHA-256 is rejected synchronously with 400 sha256_mismatch BEFORE 202 Accepted!
	zipV1 := buildZipWithFiles(t, []zipEntrySpec{
		{name: "xray", data: buildFakeXrayBinary("25.4.0", false, false, "zip-upload"), mode: 0o755},
	})
	_, err = client.InstallCoreUpload(ctx, proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   strings.Repeat("0", 64),
		Format:   proto.CoreInstallFormatZip,
	}, bytes.NewReader(zipV1))
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, "sha256_mismatch", apiErr.Code)
	stAfterBadHash, err := client.GetCoreInstallStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, proto.CoreInstallStateIdle, stAfterBadHash.State, "rejected upload must not clobber idle status")

	// 3. Valid streaming ZIP upload returns 202 Accepted and installs managed Xray.
	upResp, err := client.InstallCoreUpload(ctx, proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(zipV1),
		Format:   proto.CoreInstallFormatZip,
	}, bytes.NewReader(zipV1))
	require.NoError(t, err)
	assert.NotEmpty(t, upResp.JobID)
	assert.Equal(t, CoreTypeXray, upResp.CoreType)
	assert.Equal(t, "v25.4.0", upResp.Version)

	finalZip := waitForInstallDone(t, func() proto.InstallCoreStatusResponse {
		s, serr := client.GetCoreInstallStatus(ctx)
		require.NoError(t, serr)
		return *s
	})
	assert.Equal(t, proto.CoreInstallStateSucceeded, finalZip.State)

	// 4. Health, ExecXrayRunner, and ExecProbeLauncher now dynamically resolve `<cores_dir>/xray/current`!
	healthAfter, err := client.Health(ctx)
	require.NoError(t, err)
	assert.True(t, healthAfter.Capabilities.SupportsUpstreamProbe, "ExecProbeLauncher must discover managed xray binary")
	require.Len(t, healthAfter.InstalledCores, 3)
	assert.Equal(t, CoreTypeXray, healthAfter.InstalledCores[0].Type)
	assert.True(t, healthAfter.InstalledCores[0].Available)
	assert.True(t, healthAfter.InstalledCores[0].Managed)
	assert.Equal(t, "25.4.0", healthAfter.InstalledCores[0].Version)
	assert.Equal(t, ManagedXrayCurrentPath(coresDir), healthAfter.InstalledCores[0].BinaryPath)
	assert.Equal(t, ManagedXrayCurrentPath(coresDir), xrayRunner.BinaryPath())

	// Activating xray now succeeds immediately using the newly installed managed binary!
	actResp, err := client.ActivateCore(ctx, &proto.ActivateCoreRequest{CoreType: CoreTypeXray})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, actResp.CoreType)
	assert.Equal(t, "25.4.0", actResp.CoreVersion)

	// 5. Concurrent install returns 409 install_in_progress while a download is active.
	_, err = client.InstallCore(ctx, &proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.5.0",
		SHA256:    sha256Of(slowBin),
		SourceURL: dlSrv.URL + "/slow",
		Format:    proto.CoreInstallFormatBinary,
	})
	require.NoError(t, err)

	select {
	case <-downloadStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow download to start")
	}

	// Second URL install for the ALREADY-ACTIVE version (v25.4.0) must still return
	// 409 install_in_progress (not version_already_installed) because active slot is acquired first.
	_, err = client.InstallCore(ctx, &proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.4.0",
		SHA256:    sha256Of(slowBin),
		SourceURL: dlSrv.URL + "/slow2",
	})
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "install_in_progress", apiErr.Code)

	// Second upload install for the already-active version -> 409 install_in_progress.
	_, err = client.InstallCoreUpload(ctx, proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(slowBin),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(slowBin))
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "install_in_progress", apiErr.Code)

	close(blockDownload)
	finalSlow := waitForInstallDone(t, func() proto.InstallCoreStatusResponse {
		s, serr := client.GetCoreInstallStatus(ctx)
		require.NoError(t, serr)
		return *s
	})
	assert.Equal(t, proto.CoreInstallStateSucceeded, finalSlow.State)
	assert.Equal(t, "v25.5.0", finalSlow.Version)
	assert.Equal(t, "v25.4.0", finalSlow.PreviousVersion)
}

func TestServerWithoutCoreInstallerReturns409AndFalseCapability(t *testing.T) {
	t.Parallel()
	pkiBundle := makeTestPKIBundle(t)
	srvTLS, cliTLS := pkiBundle.serverTLS, pkiBundle.clientTLS
	srv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "node",
		TLSConfig:   srvTLS,
		CoreManager: NewNoneCoreManager(),
	})
	require.NoError(t, err)

	httpSrv := httptest.NewUnstartedServer(srv.Handler())
	httpSrv.TLS = srvTLS.Clone()
	httpSrv.StartTLS()
	defer httpSrv.Close()

	client, err := proto.NewAgentClient(httpSrv.URL, cliTLS, 5*time.Second)
	require.NoError(t, err)
	defer client.CloseIdleConnections()

	ctx := context.Background()
	health, err := client.Health(ctx)
	require.NoError(t, err)
	require.NotNil(t, health.Capabilities)
	assert.False(t, health.Capabilities.SupportsCoreInstall)

	_, err = client.GetCoreInstallStatus(ctx)
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "unsupported_operation", apiErr.Code)
}

func TestCoreInstallerURLDownloadSHA256MismatchAndBadUploadHeaders(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")

	payload := buildFakeXrayBinary("25.4.0", false, false, "mismatch")
	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer dlSrv.Close()

	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:             coresDir,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	// 1. URL download with mismatched SHA-256 fails closed and does not create current symlink.
	_, err = installer.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeXray,
		Version:   "v25.4.0",
		SHA256:    strings.Repeat("f", 64),
		SourceURL: dlSrv.URL + "/xray",
		Format:    proto.CoreInstallFormatBinary,
	})
	require.NoError(t, err)
	st := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateFailed, st.State)
	assert.Contains(t, st.Error, "SHA-256 mismatch")
	_, ok := ResolveManagedXrayBinary(coresDir)
	assert.False(t, ok)

	// 2. HTTP server rejects invalid X-Waygate-Core-Reinstall header (400) and wrong methods (405).
	pkiBundle := makeTestPKIBundle(t)
	srvTLS := pkiBundle.serverTLS
	srv, err := NewServer(ServerConfig{
		ListenAddr:    "127.0.0.1:9223",
		Role:          "node",
		TLSConfig:     srvTLS,
		CoreManager:   NewNoneCoreManager(),
		CoreInstaller: installer,
	})
	require.NoError(t, err)

	reqBadReinstall := httptest.NewRequest(http.MethodPost, proto.PathCoreInstallUpload, bytes.NewReader(payload))
	reqBadReinstall.Header.Set(proto.HeaderCoreType, CoreTypeXray)
	reqBadReinstall.Header.Set(proto.HeaderCoreVersion, "v25.4.0")
	reqBadReinstall.Header.Set(proto.HeaderCoreSHA256, sha256Of(payload))
	reqBadReinstall.Header.Set(proto.HeaderCoreReinstall, "not-a-bool")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, reqBadReinstall)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	reqWrongMethod := httptest.NewRequest(http.MethodGet, proto.PathCoreInstall, nil)
	recMethod := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recMethod, reqWrongMethod)
	assert.Equal(t, http.StatusMethodNotAllowed, recMethod.Code)
}

func TestCoreInstallerRollbackFailureReportsFailedState(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	coresDir := filepath.Join(base, "cores")

	hooks := &testSwapHooks{
		activeRunning: true,
		restartErrs:   []error{nil, errors.New("new xray crashed")},
		rollbackErr:   errors.New("systemd rollback restart failed"),
	}
	installer, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:  coresDir,
		SwapHooks: hooks,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = installer.Close() })

	v1 := buildFakeXrayBinary("25.3.0", false, false, "v1")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.3.0",
		SHA256:   sha256Of(v1),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(v1))
	require.NoError(t, err)
	require.Equal(t, proto.CoreInstallStateSucceeded, waitForInstallDone(t, installer.Status).State)

	v2 := buildFakeXrayBinary("25.4.0", false, false, "v2")
	_, err = installer.StartUploadInstall(proto.InstallCoreUploadParams{
		CoreType: CoreTypeXray,
		Version:  "v25.4.0",
		SHA256:   sha256Of(v2),
		Format:   proto.CoreInstallFormatBinary,
	}, bytes.NewReader(v2))
	require.NoError(t, err)

	st := waitForInstallDone(t, installer.Status)
	assert.Equal(t, proto.CoreInstallStateFailed, st.State, "failed rollback must report failed, not rolled_back")
	assert.Contains(t, st.Error, "rollback failed")
}

func TestCoreControllerStateDirStrict0700(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	base := t.TempDir()

	// 1. State dir at 0700 succeeds and writes state.json strictly 0600.
	privateDir := filepath.Join(base, "var-lib-agent")
	require.NoError(t, os.MkdirAll(privateDir, 0o700))
	require.NoError(t, os.Chmod(privateDir, 0o700))

	statePath := filepath.Join(privateDir, "state.json")
	coresDir := filepath.Join(privateDir, "cores")
	xrayCfg := filepath.Join(base, "xray", "config.json")
	xRunner := &stoppableMockXrayRunner{mockXrayRunner: mockXrayRunner{version: "25.4.0"}}

	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       statePath,
		CoresDir:        coresDir,
		XrayRunner:      xRunner,
		XrayConfigPath:  xrayCfg,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ctrl.Close() })

	actResp, err := ctrl.Activate(ctx, CoreTypeXray)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeXray, actResp.CoreType)

	stInfo, err := os.Stat(statePath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), stInfo.Mode().Perm(), "state.json must remain strictly 0600")

	// 2. Group-readable 0750 state dir is now rejected fail-closed even when sharing CoresDir.
	groupDir := filepath.Join(base, "group-var-lib")
	require.NoError(t, os.MkdirAll(groupDir, 0o750))
	require.NoError(t, os.Chmod(groupDir, 0o750))

	ctrlGroup, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       filepath.Join(groupDir, "state.json"),
		CoresDir:        filepath.Join(groupDir, "cores"),
		XrayRunner:      xRunner,
		XrayConfigPath:  filepath.Join(base, "xray2", "config.json"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ctrlGroup.Close() })

	_, err = ctrlGroup.Activate(ctx, CoreTypeXray)
	require.ErrorIs(t, err, ErrInsecurePermissions)

	// 3. World-readable 0755 state dir is rejected fail-closed with ErrInsecurePermissions.
	worldDir := filepath.Join(base, "world-var-lib")
	require.NoError(t, os.MkdirAll(worldDir, 0o755))
	require.NoError(t, os.Chmod(worldDir, 0o755))

	ctrlWorld, err := NewCoreController(CoreControllerConfig{
		InitialCoreType: CoreTypeNone,
		StatePath:       filepath.Join(worldDir, "state.json"),
		CoresDir:        filepath.Join(worldDir, "cores"),
		XrayRunner:      xRunner,
		XrayConfigPath:  filepath.Join(base, "xray3", "config.json"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ctrlWorld.Close() })

	_, err = ctrlWorld.Activate(ctx, CoreTypeXray)
	require.ErrorIs(t, err, ErrInsecurePermissions)
}
