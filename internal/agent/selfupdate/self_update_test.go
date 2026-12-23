package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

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

func buildMinimalELF(machine elf.Machine, class elf.Class) []byte {
	if class == elf.ELFCLASS64 {
		buf := make([]byte, 64)
		copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
		buf[4] = byte(elf.ELFCLASS64)
		buf[5] = byte(elf.ELFDATA2LSB)
		buf[6] = byte(elf.EV_CURRENT)
		binary.LittleEndian.PutUint16(buf[16:18], uint16(elf.ET_EXEC))
		binary.LittleEndian.PutUint16(buf[18:20], uint16(machine))
		binary.LittleEndian.PutUint32(buf[20:24], uint32(elf.EV_CURRENT))
		binary.LittleEndian.PutUint16(buf[52:54], 64)
		return buf
	}
	buf := make([]byte, 52)
	copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
	buf[4] = byte(elf.ELFCLASS32)
	buf[5] = byte(elf.ELFDATA2LSB)
	buf[6] = byte(elf.EV_CURRENT)
	binary.LittleEndian.PutUint16(buf[16:18], uint16(elf.ET_EXEC))
	binary.LittleEndian.PutUint16(buf[18:20], uint16(machine))
	binary.LittleEndian.PutUint32(buf[20:24], uint32(elf.EV_CURRENT))
	binary.LittleEndian.PutUint16(buf[40:42], 52)
	return buf
}

func TestSelfUpdaterURLAndTagValidation(t *testing.T) {
	t.Parallel()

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

	for _, badTag := range []string{"1.2.3", "v1.2.3/../bad", "v1.2.3\\bad", "v1.2", "v1.2.3\n"} {
		_, err := validateSelfUpdateTag(badTag)
		require.ErrorIs(t, err, ErrSelfUpdateInvalidRequest, "tag=%q", badTag)
	}
}

func TestSelfUpdaterArchiveSafetyAndPlatformMismatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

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

	elfAMD64 := filepath.Join(dir, "elf-amd64")
	require.NoError(t, os.WriteFile(elfAMD64, buildMinimalELF(elf.EM_X86_64, elf.ELFCLASS64), 0o700))
	require.NoError(t, verifyBinaryPlatform(elfAMD64, "linux", "amd64"))
	require.ErrorIs(t, verifyBinaryPlatform(elfAMD64, "linux", "arm64"), ErrSelfUpdatePlatformMismatch)
	require.ErrorIs(t, verifyBinaryPlatform(elfAMD64, "darwin", "arm64"), ErrSelfUpdatePlatformMismatch)

	_, _, _, err := selectSelfUpdateAsset([]byte(strings.Repeat("b", 64)+"  ../evil.tar.gz\n"), "v1.0.0", "linux", "amd64")
	require.ErrorIs(t, err, ErrSelfUpdateInvalidRequest)
}
