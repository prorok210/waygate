package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func buildTestAgentBinary(t *testing.T, ver string) []byte {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	code := fmt.Sprintf(`package main
import (
	"fmt"
	"os"
)
func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("waygate-agent %s (commit=test, built=test)")
		return
	}
	os.Exit(2)
}
`, ver)
	require.NoError(t, os.WriteFile(src, []byte(code), 0o600))
	outPath := filepath.Join(dir, "waygate-agent")
	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", outPath, src)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "build test agent binary: %s", string(out))
	data, err := os.ReadFile(outPath)
	require.NoError(t, err)
	return data
}

type testTarEntry struct {
	name     string
	body     []byte
	typeflag byte
	linkname string
	mode     int64
}

func buildTarGz(t *testing.T, entries []testTarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			mode = 0o755
		}
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: tf,
			Linkname: e.linkname,
			Mode:     mode,
			Size:     int64(len(e.body)),
		}
		if tf != tar.TypeReg {
			hdr.Size = 0
		}
		require.NoError(t, tw.WriteHeader(hdr))
		if tf == tar.TypeReg && len(e.body) > 0 {
			_, err := tw.Write(e.body)
			require.NoError(t, err)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gzw.Close())
	return buf.Bytes()
}

func writeTestExecutable(t *testing.T, path string, data []byte, perm os.FileMode) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, data, perm))
}

func buildMinimalELF(machine elf.Machine, class elf.Class) []byte {
	if class == elf.ELFCLASS64 {
		buf := make([]byte, 64)
		copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
		buf[4] = byte(elf.ELFCLASS64)
		buf[5] = byte(elf.ELFDATA2LSB)
		buf[6] = byte(elf.EV_CURRENT)
		buf[7] = byte(elf.ELFOSABI_LINUX)
		binary.LittleEndian.PutUint16(buf[16:18], uint16(elf.ET_EXEC))
		binary.LittleEndian.PutUint16(buf[18:20], uint16(machine))
		binary.LittleEndian.PutUint32(buf[20:24], uint32(elf.EV_CURRENT))
		return buf
	}
	buf := make([]byte, 52)
	copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
	buf[4] = byte(elf.ELFCLASS32)
	buf[5] = byte(elf.ELFDATA2LSB)
	buf[6] = byte(elf.EV_CURRENT)
	buf[7] = byte(elf.ELFOSABI_NONE)
	binary.LittleEndian.PutUint16(buf[16:18], uint16(elf.ET_EXEC))
	binary.LittleEndian.PutUint16(buf[18:20], uint16(machine))
	binary.LittleEndian.PutUint32(buf[20:24], uint32(elf.EV_CURRENT))
	return buf
}

func TestSelfUpdaterTarGzLatestAndRawFallback(t *testing.T) {
	t.Parallel()
	oldBin := buildTestAgentBinary(t, "1.0.0")
	newBin := buildTestAgentBinary(t, "1.2.3")
	archiveName := fmt.Sprintf("waygate-agent_1.2.3_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	archive := buildTarGz(t, []testTarEntry{
		{name: "LICENSE", body: []byte("MPL-2.0"), mode: 0o644},
		{name: "./waygate-agent", body: newBin, mode: 0o755},
	})
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), archiveName)

	rawName := fmt.Sprintf("waygate-agent-%s-%s", runtime.GOOS, runtime.GOARCH)
	rawSums := fmt.Sprintf("%s  %s\n", sha256Hex(newBin), rawName)

	useRaw := atomic.Bool{}
	mux := http.NewServeMux()
	mux.HandleFunc("/prorok210/waygate/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/prorok210/waygate/releases/tag/v1.2.3", http.StatusFound)
	})
	mux.HandleFunc("/prorok210/waygate/releases/download/v1.2.3/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		if useRaw.Load() {
			_, _ = w.Write([]byte(rawSums))
			return
		}
		_, _ = w.Write([]byte(sums))
	})
	mux.HandleFunc("/prorok210/waygate/releases/download/v1.2.3/"+archiveName, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/prorok210/waygate/releases/download/v1.2.3/"+rawName, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(newBin)
	})

	dlSrv := httptest.NewTLSServer(mux)
	defer dlSrv.Close()

	// 1. Update via "latest" redirect and tar.gz archive.
	targetDir := t.TempDir()
	targetBin := filepath.Join(targetDir, "waygate-agent")
	writeTestExecutable(t, targetBin, oldBin, 0o755)

	updater, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetBin,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)

	res, err := updater.Update(context.Background(), proto.SelfUpdateRequest{Version: ""})
	require.NoError(t, err)
	assert.True(t, res.Updated)
	assert.False(t, res.AlreadyCurrent)
	assert.Equal(t, "1.0.0", res.PreviousVersion)
	assert.Equal(t, "v1.2.3", res.Version)
	assert.Equal(t, targetBin, res.BinaryPath)
	assert.Equal(t, targetBin+".prev", res.BackupPath)

	gotNew, err := os.ReadFile(targetBin)
	require.NoError(t, err)
	assert.Equal(t, newBin, gotNew)
	gotPrev, err := os.ReadFile(targetBin + ".prev")
	require.NoError(t, err)
	assert.Equal(t, oldBin, gotPrev)

	fi, err := os.Stat(targetBin)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), fi.Mode().Perm())

	// 2. Raw binary fallback works when SHA256SUMS lists only the standalone binary.
	useRaw.Store(true)
	targetBin2 := filepath.Join(t.TempDir(), "waygate-agent")
	writeTestExecutable(t, targetBin2, oldBin, 0o700)
	res2, err := updater.UpdateWithOptions(context.Background(), SelfUpdateOptions{
		Version:    "v1.2.3",
		BinaryPath: targetBin2,
	})
	require.NoError(t, err)
	assert.True(t, res2.Updated)
	fi2, err := os.Stat(targetBin2)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), fi2.Mode().Perm())

	// 3. Already-current version short-circuits cleanly without downloading.
	updaterCur, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.2.3",
		BinaryPath:           targetBin,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       "https://127.0.0.1:1/unreachable",
	})
	require.NoError(t, err)
	resCur, err := updaterCur.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
	require.NoError(t, err)
	assert.False(t, resCur.Updated)
	assert.True(t, resCur.AlreadyCurrent)
}

func TestSelfUpdaterSHA256MismatchAndURLAllowlist(t *testing.T) {
	t.Parallel()
	oldBin := buildTestAgentBinary(t, "1.0.0")
	archiveName := fmt.Sprintf("waygate-agent_1.2.3_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	badSums := fmt.Sprintf("%s  %s\n", strings.Repeat("a", 64), archiveName)

	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS") {
			_, _ = w.Write([]byte(badSums))
			return
		}
		_, _ = w.Write([]byte("tampered-bytes"))
	}))
	defer dlSrv.Close()

	targetBin := filepath.Join(t.TempDir(), "waygate-agent")
	writeTestExecutable(t, targetBin, oldBin, 0o755)

	updater, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetBin,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)

	_, err = updater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
	require.ErrorIs(t, err, ErrSelfUpdateSHA256Mismatch)

	// Existing executable remains untouched.
	got, err := os.ReadFile(targetBin)
	require.NoError(t, err)
	assert.Equal(t, oldBin, got)

	// Production URL allowlist rejects non-GitHub hosts, HTTP, userinfo, non-443 ports, and traversal.
	prodUpdater, err := NewSelfUpdater(SelfUpdaterConfig{CurrentVersion: "1.0.0"})
	require.NoError(t, err)
	badURLs := []string{
		"http://github.com/prorok210/waygate/releases/download/v1.0.0/SHA256SUMS",
		"https://evil.example.com/prorok210/waygate/releases/download/v1.0.0/SHA256SUMS",
		"https://github.com:8443/prorok210/waygate/releases/download/v1.0.0/SHA256SUMS",
		"https://user:pass@github.com/prorok210/waygate/releases/download/v1.0.0/SHA256SUMS",
		"https://github.com/other/repo/releases/download/v1.0.0/SHA256SUMS",
		"https://github.com/prorok210/waygate/releases/download/v1.0.0/%2e%2e/SHA256SUMS",
		"https://github.com/prorok210/waygate/releases/download/v1.0.0/../SHA256SUMS",
	}
	for _, raw := range badURLs {
		_, uerr := prodUpdater.validateReleaseURL(raw, githubWaygateDownloadPrefix)
		require.ErrorIs(t, uerr, ErrSelfUpdateInvalidRequest, "url=%s", raw)
	}
	_, uerr := prodUpdater.validateReleaseURL(
		"https://github.com/prorok210/waygate/releases/download/v1.2.3/SHA256SUMS",
		githubWaygateDownloadPrefix,
	)
	require.NoError(t, uerr)

	// Invalid tags are rejected before any network call.
	for _, badTag := range []string{"1.2.3", "v1.2.3/../bad", "v1.2.3\\bad", "v1.2", "v1.2.3\n"} {
		_, err := validateSelfUpdateTag(badTag)
		require.ErrorIs(t, err, ErrSelfUpdateInvalidRequest, "tag=%q", badTag)
	}
}

func TestSelfUpdaterArchiveSafetyAndPlatformMismatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Symlink, hardlink, traversal, absolute path, duplicate, and missing binary archives.
	cases := []struct {
		name    string
		entries []testTarEntry
	}{
		{name: "path traversal", entries: []testTarEntry{{name: "../evil", body: []byte("x")}}},
		{name: "absolute path", entries: []testTarEntry{{name: "/etc/passwd", body: []byte("x")}}},
		{name: "symlink entry", entries: []testTarEntry{{name: "waygate-agent", typeflag: tar.TypeSymlink, linkname: "/bin/sh"}}},
		{name: "hardlink entry", entries: []testTarEntry{{name: "waygate-agent", typeflag: tar.TypeLink, linkname: "other"}}},
		{name: "duplicate binary", entries: []testTarEntry{{name: "waygate-agent", body: []byte("a")}, {name: "./waygate-agent", body: []byte("b")}}},
		{name: "missing binary", entries: []testTarEntry{{name: "README.md", body: []byte("hello")}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tarPath := filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "_")+".tar.gz")
			require.NoError(t, os.WriteFile(tarPath, buildTarGz(t, tc.entries), 0o600))
			outPath := filepath.Join(dir, "out-"+strings.ReplaceAll(tc.name, " ", "_"))
			err := extractAgentFromTarGz(tarPath, outPath)
			require.ErrorIs(t, err, ErrSelfUpdateInvalidRequest)
		})
	}

	// Platform mismatch: ELF amd64 rejected when expecting arm64 or darwin.
	elfAMD64 := filepath.Join(dir, "elf-amd64")
	require.NoError(t, os.WriteFile(elfAMD64, buildMinimalELF(elf.EM_X86_64, elf.ELFCLASS64), 0o700))
	require.NoError(t, verifyBinaryPlatform(elfAMD64, "linux", "amd64"))
	require.ErrorIs(t, verifyBinaryPlatform(elfAMD64, "linux", "arm64"), ErrSelfUpdatePlatformMismatch)
	require.ErrorIs(t, verifyBinaryPlatform(elfAMD64, "darwin", "arm64"), ErrSelfUpdatePlatformMismatch)

	// Unsafe SHA256SUMS filenames are rejected.
	_, _, _, err := selectSelfUpdateAsset([]byte(strings.Repeat("b", 64)+"  ../evil.tar.gz\n"), "v1.0.0", "linux", "amd64")
	require.ErrorIs(t, err, ErrSelfUpdateInvalidRequest)
}

func TestSelfUpdaterSmokeFailureRollbackAndTargetSafety(t *testing.T) {
	t.Parallel()
	oldBin := buildTestAgentBinary(t, "1.0.0")
	wrongVerBin := buildTestAgentBinary(t, "9.9.9")
	goodNewBin := buildTestAgentBinary(t, "1.2.3")
	archiveName := fmt.Sprintf("waygate-agent_1.2.3_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)

	var currentArchive atomic.Value
	badArchive := buildTarGz(t, []testTarEntry{{name: "waygate-agent", body: wrongVerBin, mode: 0o755}})
	goodArchive := buildTarGz(t, []testTarEntry{{name: "waygate-agent", body: goodNewBin, mode: 0o755}})
	currentArchive.Store(badArchive)

	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arc, ok := currentArchive.Load().([]byte)
		if !ok {
			http.Error(w, "invalid test archive", http.StatusInternalServerError)
			return
		}
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS") {
			_, _ = fmt.Fprintf(w, "%s  %s\n", sha256Hex(arc), archiveName)
			return
		}
		_, _ = w.Write(arc)
	}))
	defer dlSrv.Close()

	// 1. Pre-swap smoke check failure (wrong version output) does NOT touch target binary.
	targetDir := t.TempDir()
	targetBin := filepath.Join(targetDir, "waygate-agent")
	writeTestExecutable(t, targetBin, oldBin, 0o755)
	updater, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetBin,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)
	_, err = updater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
	require.ErrorIs(t, err, ErrSelfUpdateSmokeFailed)
	got, err := os.ReadFile(targetBin)
	require.NoError(t, err)
	assert.Equal(t, oldBin, got)
	_, statErr := os.Stat(targetBin + ".prev")
	assert.True(t, os.IsNotExist(statErr))

	// 2. Post-swap smoke failure automatically rolls back from <exe>.prev.
	currentArchive.Store(goodArchive)
	rbUpdater, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetBin,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
		PostSwapSmokeHook: func(context.Context, string, string) error {
			return errors.New("simulated post-swap crash")
		},
	})
	require.NoError(t, err)
	_, err = rbUpdater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
	require.ErrorIs(t, err, ErrSelfUpdateSmokeFailed)
	assert.Contains(t, err.Error(), "rolled back")
	gotAfterRB, err := os.ReadFile(targetBin)
	require.NoError(t, err)
	assert.Equal(t, oldBin, gotAfterRB)

	// 3. Symlink target path and symlink backup path are refused.
	symlinkBin := filepath.Join(targetDir, "symlink-agent")
	require.NoError(t, os.Symlink(targetBin, symlinkBin))
	_, err = updater.UpdateWithOptions(context.Background(), SelfUpdateOptions{
		Version:    "v1.2.3",
		BinaryPath: symlinkBin,
	})
	require.ErrorIs(t, err, ErrSymlink)

	otherBin := filepath.Join(targetDir, "other-agent")
	writeTestExecutable(t, otherBin, oldBin, 0o755)
	require.NoError(t, os.Symlink(targetBin, otherBin+".prev"))
	_, err = updater.UpdateWithOptions(context.Background(), SelfUpdateOptions{
		Version:    "v1.2.3",
		BinaryPath: otherBin,
	})
	require.ErrorIs(t, err, ErrSymlink)

	// 4. Non-writable directory fails cleanly before any network request (skipped if running as root).
	if os.Geteuid() != 0 {
		roDir := filepath.Join(t.TempDir(), "ro")
		require.NoError(t, os.Mkdir(roDir, 0o755))
		roBin := filepath.Join(roDir, "waygate-agent")
		writeTestExecutable(t, roBin, oldBin, 0o755)
		require.NoError(t, os.Chmod(roDir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })

		roUpdater, err := NewSelfUpdater(SelfUpdaterConfig{
			CurrentVersion:       "1.0.0",
			BinaryPath:           roBin,
			AllowPrivateDownload: true,
			DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
			DownloadURLValidator: func(*url.URL) error { return nil },
			ReleaseBaseURL:       "https://127.0.0.1:1/never-called",
		})
		require.NoError(t, err)
		_, err = roUpdater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
		require.ErrorIs(t, err, ErrSelfUpdateNotWritable)

		// Pinned no-op update to already-current version returns AlreadyCurrent even on read-only dir.
		roSame, err := NewSelfUpdater(SelfUpdaterConfig{
			CurrentVersion:       "1.2.3",
			BinaryPath:           roBin,
			AllowPrivateDownload: true,
			DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
			DownloadURLValidator: func(*url.URL) error { return nil },
			ReleaseBaseURL:       "https://127.0.0.1:1/never-called",
		})
		require.NoError(t, err)
		sameRes, err := roSame.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
		require.NoError(t, err)
		assert.False(t, sameRes.Updated)
		assert.True(t, sameRes.AlreadyCurrent)
	}
}

type stubCoreStatusManager struct {
	running bool
}

func (m *stubCoreStatusManager) CoreType() string { return CoreTypeXray }
func (m *stubCoreStatusManager) Capabilities() proto.CoreCapabilities {
	return proto.CoreCapabilities{}
}
func (m *stubCoreStatusManager) Status(context.Context) proto.CoreStatus {
	return proto.CoreStatus{CoreType: CoreTypeXray, CoreRunning: m.running}
}
func (m *stubCoreStatusManager) GetConfig(context.Context) (proto.GetCoreConfigResponse, error) {
	return proto.GetCoreConfigResponse{}, ErrUnsupportedCoreOperation
}
func (m *stubCoreStatusManager) ApplyConfig(context.Context, proto.ApplyCoreConfigRequest) (proto.ApplyCoreConfigResponse, error) {
	return proto.ApplyCoreConfigResponse{}, ErrUnsupportedCoreOperation
}
func (m *stubCoreStatusManager) ValidateConfig(context.Context, proto.ValidateCoreConfigRequest) (proto.ValidateCoreConfigResponse, error) {
	return proto.ValidateCoreConfigResponse{}, ErrUnsupportedCoreOperation
}
func (m *stubCoreStatusManager) Reload(context.Context) (proto.RestartCoreResponse, error) {
	return proto.RestartCoreResponse{}, ErrUnsupportedCoreOperation
}
func (m *stubCoreStatusManager) Restart(context.Context, proto.RestartCoreRequest) (proto.RestartCoreResponse, error) {
	return proto.RestartCoreResponse{}, ErrUnsupportedCoreOperation
}

func TestServerSelfUpdateMTLSAndRestartPolicy(t *testing.T) {
	t.Parallel()
	oldBin := buildTestAgentBinary(t, "1.0.0")
	newBin := buildTestAgentBinary(t, "1.2.3")
	archiveName := fmt.Sprintf("waygate-agent_1.2.3_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	archive := buildTarGz(t, []testTarEntry{{name: "waygate-agent", body: newBin, mode: 0o755}})
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), archiveName)

	blockDL := make(chan struct{})
	dlStarted := make(chan struct{}, 4)
	dlSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS") {
			select {
			case dlStarted <- struct{}{}:
			default:
			}
			<-blockDL
			_, _ = w.Write([]byte(sums))
			return
		}
		_, _ = w.Write(archive)
	}))
	defer dlSrv.Close()

	pkiBundle := makeTestPKIBundle(t)

	// Case 1: unconfigured SelfUpdater returns 409 unsupported_operation.
	unconfiguredSrv, err := NewServer(ServerConfig{
		ListenAddr:  "127.0.0.1:9223",
		Role:        "node",
		TLSConfig:   pkiBundle.serverTLS,
		CoreManager: &stubCoreStatusManager{running: true},
	})
	require.NoError(t, err)
	unconfiguredHTTP := httptest.NewUnstartedServer(unconfiguredSrv.Handler())
	unconfiguredHTTP.TLS = pkiBundle.serverTLS.Clone()
	unconfiguredHTTP.StartTLS()
	defer unconfiguredHTTP.Close()
	c1, err := proto.NewAgentClient(unconfiguredHTTP.URL, pkiBundle.clientTLS, 5*time.Second)
	require.NoError(t, err)
	defer c1.CloseIdleConnections()
	_, err = c1.SelfUpdate(context.Background(), &proto.SelfUpdateRequest{Version: "v1.2.3"})
	var apiErr *proto.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, "unsupported_operation", apiErr.Code)

	// Case 2: KeepCoreOnExit=false with running core MUST NOT schedule restart (never drop traffic).
	targetNoRestart := filepath.Join(t.TempDir(), "waygate-agent")
	writeTestExecutable(t, targetNoRestart, oldBin, 0o755)
	updaterNoRestart, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetNoRestart,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)
	var restartCalled atomic.Bool
	srvNoRestart, err := NewServer(ServerConfig{
		ListenAddr:     "127.0.0.1:9223",
		Role:           "node",
		TLSConfig:      pkiBundle.serverTLS,
		CoreManager:    &stubCoreStatusManager{running: true},
		SelfUpdater:    updaterNoRestart,
		KeepCoreOnExit: false,
		RequestRestart: func() { restartCalled.Store(true) },
	})
	require.NoError(t, err)
	httpNoRestart := httptest.NewUnstartedServer(srvNoRestart.Handler())
	httpNoRestart.TLS = pkiBundle.serverTLS.Clone()
	httpNoRestart.StartTLS()
	defer httpNoRestart.Close()
	c2, err := proto.NewAgentClient(httpNoRestart.URL, pkiBundle.clientTLS, 5*time.Second)
	require.NoError(t, err)
	defer c2.CloseIdleConnections()

	close(blockDL)
	resp2, err := c2.SelfUpdate(context.Background(), &proto.SelfUpdateRequest{Version: "v1.2.3", Restart: true})
	require.NoError(t, err)
	assert.True(t, resp2.Updated)
	assert.False(t, resp2.RestartScheduled)
	assert.Contains(t, resp2.Error, "keep-core-on-exit")
	time.Sleep(defaultSelfUpdateRestartDelay + 100*time.Millisecond)
	assert.False(t, restartCalled.Load())

	// Case 3: KeepCoreOnExit=true with running core schedules restart after response.
	targetRestart := filepath.Join(t.TempDir(), "waygate-agent")
	writeTestExecutable(t, targetRestart, oldBin, 0o755)
	updaterRestart, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetRestart,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, dlSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       dlSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)
	restartedCh := make(chan struct{}, 1)
	srvRestart, err := NewServer(ServerConfig{
		ListenAddr:     "127.0.0.1:9223",
		Role:           "node",
		TLSConfig:      pkiBundle.serverTLS,
		CoreManager:    &stubCoreStatusManager{running: true},
		SelfUpdater:    updaterRestart,
		KeepCoreOnExit: true,
		RequestRestart: func() { restartedCh <- struct{}{} },
	})
	require.NoError(t, err)
	httpRestart := httptest.NewUnstartedServer(srvRestart.Handler())
	httpRestart.TLS = pkiBundle.serverTLS.Clone()
	httpRestart.StartTLS()
	defer httpRestart.Close()
	c3, err := proto.NewAgentClient(httpRestart.URL, pkiBundle.clientTLS, 5*time.Second)
	require.NoError(t, err)
	defer c3.CloseIdleConnections()

	resp3, err := c3.SelfUpdate(context.Background(), &proto.SelfUpdateRequest{Version: "v1.2.3", Restart: true})
	require.NoError(t, err)
	assert.True(t, resp3.Updated)
	assert.True(t, resp3.RestartScheduled)
	select {
	case <-restartedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected RequestRestart callback to fire")
	}

	// Case 4: concurrent Update returns ErrSelfUpdateInProgress.
	blockDL2 := make(chan struct{})
	dlStarted2 := make(chan struct{}, 1)
	slowSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS") {
			select {
			case dlStarted2 <- struct{}{}:
			default:
			}
			<-blockDL2
			_, _ = w.Write([]byte(sums))
			return
		}
		_, _ = w.Write(archive)
	}))
	defer slowSrv.Close()
	targetConc := filepath.Join(t.TempDir(), "waygate-agent")
	writeTestExecutable(t, targetConc, oldBin, 0o755)
	concUpdater, err := NewSelfUpdater(SelfUpdaterConfig{
		CurrentVersion:       "1.0.0",
		BinaryPath:           targetConc,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    testServerTLSConfig(t, slowSrv),
		DownloadURLValidator: func(*url.URL) error { return nil },
		ReleaseBaseURL:       slowSrv.URL + "/prorok210/waygate/releases",
	})
	require.NoError(t, err)
	done1 := make(chan error, 1)
	go func() {
		_, uerr := concUpdater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
		done1 <- uerr
	}()
	<-dlStarted2
	_, err = concUpdater.Update(context.Background(), proto.SelfUpdateRequest{Version: "v1.2.3"})
	require.ErrorIs(t, err, ErrSelfUpdateInProgress)
	close(blockDL2)
	require.NoError(t, <-done1)
}
