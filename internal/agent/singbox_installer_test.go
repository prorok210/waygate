package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func buildFakeSingboxBinary(ver string, failCheck bool) []byte {
	var b stringsBuilder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("if [ \"$1\" = \"version\" ]; then\n")
	_, _ = fmt.Fprintf(&b, "  echo 'sing-box version %s'\n  exit 0\n", ver)
	b.WriteString("fi\n")
	b.WriteString("if [ \"$1\" = \"check\" ]; then\n")
	if failCheck {
		b.WriteString("  echo 'sing-box check failed' >&2\n  exit 1\n")
	} else {
		b.WriteString("  exit 0\n")
	}
	b.WriteString("fi\n")
	b.WriteString("exit 0\n")
	return b.Bytes()
}

type stringsBuilder = bytes.Buffer

func buildTarGzWithEntry(t *testing.T, name string, data []byte, typeflag byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	require.NoError(t, tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(data)),
		Typeflag: typeflag,
	}))
	if len(data) > 0 {
		_, err := tw.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())
	return buf.Bytes()
}

func TestCoreInstallerSingboxTarGzSwapAndRollback(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	coresDir := filepath.Join(dir, "cores")
	sbCfgPath := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(sbCfgPath, []byte(`{"inbounds":[]}`), 0o600))

	binV1 := buildFakeSingboxBinary("1.11.4", false)
	tgzV1 := buildTarGzWithEntry(t, "sing-box-1.11.4-linux-amd64/sing-box", binV1, tar.TypeReg)
	sum1 := sha256.Sum256(tgzV1)
	sha1 := hex.EncodeToString(sum1[:])

	binV2 := buildFakeSingboxBinary("1.11.5", false)
	tgzV2 := buildTarGzWithEntry(t, "sing-box-1.11.5-linux-amd64/sing-box", binV2, tar.TypeReg)
	sum2 := sha256.Sum256(tgzV2)
	sha2 := hex.EncodeToString(sum2[:])

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.11.4.tar.gz":
			_, _ = w.Write(tgzV1)
		case "/v1.11.5.tar.gz":
			_, _ = w.Write(tgzV2)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runner := &fakeSingboxRunner{version: "1.11.4", running: true}
	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType:   CoreTypeSingbox,
		StatePath:         filepath.Join(dir, "state.json"),
		CoresDir:          coresDir,
		SingboxRunner:     runner,
		SingboxConfigPath: sbCfgPath,
	})
	require.NoError(t, err)
	defer func() { _ = ctrl.Close() }()

	tr, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)
	inst, err := NewCoreInstaller(CoreInstallerConfig{
		CoresDir:             coresDir,
		SingboxConfigPath:    sbCfgPath,
		SwapHooks:            ctrl,
		AllowPrivateDownload: true,
		DownloadTLSConfig:    tr.TLSClientConfig,
		DownloadURLValidator: func(_ *url.URL) error { return nil },
	})
	require.NoError(t, err)
	defer func() { _ = inst.Close() }()

	// Install v1.11.4 via tar.gz URL.
	resp, err := inst.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeSingbox,
		Version:   "v1.11.4",
		SHA256:    sha1,
		SourceURL: srv.URL + "/v1.11.4.tar.gz",
		Format:    proto.CoreInstallFormatTarGz,
	})
	require.NoError(t, err)
	assert.Equal(t, CoreTypeSingbox, resp.CoreType)

	require.Eventually(t, func() bool {
		return inst.Status().State == proto.CoreInstallStateSucceeded
	}, 5*time.Second, 20*time.Millisecond)

	managedPath, ok := ResolveManagedSingboxBinary(coresDir)
	require.True(t, ok)
	assert.Equal(t, ManagedSingboxCurrentPath(coresDir), managedPath)

	// Upgrade to v1.11.5 with restart failure -> rolls back current symlink to v1.11.4!
	runner.failNextRestart = true
	_, err = inst.StartURLInstall(proto.InstallCoreRequest{
		CoreType:  CoreTypeSingbox,
		Version:   "v1.11.5",
		SHA256:    sha2,
		SourceURL: srv.URL + "/v1.11.5.tar.gz",
		Format:    proto.CoreInstallFormatTarGz,
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return inst.Status().State == proto.CoreInstallStateRolledBack
	}, 5*time.Second, 20*time.Millisecond)

	target, err := os.Readlink(ManagedSingboxCurrentPath(coresDir))
	require.NoError(t, err)
	assert.Equal(t, "versions/v1.11.4/sing-box", target)

	// Reject path traversal or symlink entries inside tar.gz archives.
	badTgz := buildTarGzWithEntry(t, "../sing-box", binV1, tar.TypeReg)
	badOut := filepath.Join(dir, "bad-out")
	err = extractSingboxFromTarGz(writeTempBytes(t, dir, "bad.tar.gz", badTgz), badOut)
	require.Error(t, err)
}

func writeTempBytes(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, data, 0o600))
	return p
}

func TestCoreControllerSingboxActivationAndInstalledCores(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	runner := &fakeSingboxRunner{version: "1.11.4", running: false}
	ctrl, err := NewCoreController(CoreControllerConfig{
		InitialCoreType:   CoreTypeNone,
		StatePath:         filepath.Join(dir, "state.json"),
		CoresDir:          filepath.Join(dir, "cores"),
		SingboxRunner:     runner,
		SingboxConfigPath: filepath.Join(dir, "singbox", "config.json"),
	})
	require.NoError(t, err)
	defer func() { _ = ctrl.Close() }()

	ctx := context.Background()
	installed := ctrl.InstalledCores(ctx)
	require.Len(t, installed, 3)
	assert.Equal(t, CoreTypeSingbox, installed[2].Type)
	assert.True(t, installed[2].Available)
	assert.Equal(t, "1.11.4", installed[2].Version)

	actResp, err := ctrl.Activate(ctx, CoreTypeSingbox)
	require.NoError(t, err)
	assert.Equal(t, CoreTypeSingbox, actResp.CoreType)
	assert.Equal(t, CoreTypeSingbox, ctrl.CoreType())
}
