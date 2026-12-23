package mirror

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMirrorCapabilitiesParsing(t *testing.T) {
	dir := t.TempDir()
	unprivPath := filepath.Join(dir, "ip_unprivileged_port_start")
	statusPath := filepath.Join(dir, "status")

	require.NoError(t, os.WriteFile(unprivPath, []byte("1024\n"), 0o600))
	require.NoError(t, os.WriteFile(statusPath, []byte("Name:\twaygate-agent\nCapEff:\t0000000000000000\n"), 0o600))
	assert.False(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))

	// CAP_NET_BIND_SERVICE = bit 10 = 0x400.
	require.NoError(t, os.WriteFile(statusPath, []byte("Name:\twaygate-agent\nCapEff:\t0000000000000400\n"), 0o600))
	assert.True(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))

	// Lowered unprivileged port threshold grants access without CAP_NET_BIND_SERVICE.
	require.NoError(t, os.WriteFile(statusPath, []byte("CapEff:\t0000000000000000\n"), 0o600))
	require.NoError(t, os.WriteFile(unprivPath, []byte("443\n"), 0o600))
	assert.True(t, canBindPrivilegedPortFromProc(unprivPath, statusPath))
}

func TestFormatMirrorBindErrorDiagnostics(t *testing.T) {
	t.Parallel()

	inUseErr := formatMirrorBindError(8443, "port 8443", errors.New("listen tcp :8443: bind: address already in use"))
	require.ErrorIs(t, inUseErr, ErrMirrorBind)
	assert.Contains(t, inUseErr.Error(), "already bound")

	permErr := formatMirrorBindError(443, "port 443", errors.New("listen tcp :443: bind: permission denied"))
	require.ErrorIs(t, permErr, ErrMirrorBind)
	assert.Contains(t, permErr.Error(), "CAP_NET_BIND_SERVICE")
}

func TestMirrorHWIDHeaderValidationAndCopying(t *testing.T) {
	t.Parallel()

	dst := make(http.Header)
	src := make(http.Header)
	src.Set(headerHWID, "  device-unit-01  ")
	hwid, present, err := validateMirrorHWIDHeader(src)
	require.NoError(t, err)
	require.True(t, present)
	copyMirrorRequestHeaders(dst, src, hwid)
	assert.Equal(t, "device-unit-01", dst.Get(headerHWID))

	for _, badVals := range [][]string{
		{"dup-1", "dup-2"},
		{"bad\x00value"},
		{"bad\nvalue"},
		{strings.Repeat("x", maxMirrorHWIDHeaderLen+1)},
	} {
		bad := make(http.Header)
		for _, v := range badVals {
			bad.Add(headerHWID, v)
		}
		badHWID, _, badErr := validateMirrorHWIDHeader(bad)
		require.Error(t, badErr)
		assert.Empty(t, badHWID)
		cleanDst := make(http.Header)
		copyMirrorRequestHeaders(cleanDst, bad, badHWID)
		assert.Empty(t, cleanDst.Values(headerHWID))
	}
}

func TestMirrorStaleCacheKeysAreSHA256(t *testing.T) {
	t.Parallel()

	rawToken := "super-secret-sub-token"
	wantHash := sha256.Sum256([]byte(rawToken))
	cache := newMirrorStaleCache(nil)
	lease := cache.BeginInFlight(wantHash)
	defer lease.Release()
	require.True(t, cache.PutIfValid(mirrorCacheKey{mirrorID: 1, tokenHash: wantHash, format: "vless"}, http.Header{}, []byte("ok"), time.Now().UTC(), lease))

	cache.mu.Lock()
	require.NotEmpty(t, cache.entries)
	for k := range cache.entries {
		assert.Equal(t, wantHash, k.tokenHash)
	}
	cache.mu.Unlock()
}

func TestProxyProtocolV2LoopbackListener(t *testing.T) {
	t.Parallel()

	mappedClient := &net.TCPAddr{IP: net.ParseIP("::ffff:198.51.100.42"), Port: 54321}
	v6AnyLocal := &net.TCPAddr{IP: net.IPv6zero, Port: 443}
	srcIP, srcPort, srcOK := extractIPPort(mappedClient)
	dstIP, dstPort, dstOK := extractIPPort(v6AnyLocal)
	require.True(t, srcOK && dstOK)

	hdrV4 := make([]byte, 28)
	copy(hdrV4[:12], proxyV2Signature[:])
	hdrV4[12] = 0x21
	hdrV4[13] = 0x11
	binary.BigEndian.PutUint16(hdrV4[14:16], 12)
	s4 := srcIP.As4()
	var d4 [4]byte
	if dstIP.Is4() {
		d4 = dstIP.As4()
	}
	copy(hdrV4[16:20], s4[:])
	copy(hdrV4[20:24], d4[:])
	binary.BigEndian.PutUint16(hdrV4[24:26], srcPort)
	binary.BigEndian.PutUint16(hdrV4[26:28], dstPort)

	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	pl := newProxyV2Listener(rawLn)
	defer func() { _ = pl.Close() }()

	go func() {
		c, dialErr := net.Dial("tcp", rawLn.Addr().String())
		if dialErr != nil {
			return
		}
		defer func() { _ = c.Close() }()
		withTLV := append([]byte(nil), hdrV4...)
		binary.BigEndian.PutUint16(withTLV[14:16], 16)
		withTLV = append(withTLV, 0x04, 0x00, 0x01, 0x00)
		_, _ = c.Write(withTLV)
		_, _ = c.Write([]byte("hello-tls"))
	}()

	srvConn, err := pl.Accept()
	require.NoError(t, err)
	defer func() { _ = srvConn.Close() }()
	assert.Equal(t, "198.51.100.42:54321", srvConn.RemoteAddr().String())
	payload := make([]byte, 9)
	_, err = io.ReadFull(srvConn, payload)
	require.NoError(t, err)
	assert.Equal(t, "hello-tls", string(payload))

	badConn, err := net.Dial("tcp", rawLn.Addr().String())
	require.NoError(t, err)
	_, _ = badConn.Write([]byte("NOT-PROXY-V2-DATA\r\n"))
	_ = badConn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 8)
	_, rerr := badConn.Read(buf)
	_ = badConn.Close()
	require.Error(t, rerr)
}
