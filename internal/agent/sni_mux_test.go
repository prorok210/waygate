package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

func buildTestClientHelloRecord(sni string, alpns []string) []byte {
	var ext bytes.Buffer
	if sni != "" {
		var sniExt bytes.Buffer
		listLen := 3 + len(sni)
		_ = binary.Write(&sniExt, binary.BigEndian, uint16(listLen))
		sniExt.WriteByte(0x00)
		_ = binary.Write(&sniExt, binary.BigEndian, uint16(len(sni)))
		sniExt.WriteString(sni)
		_ = binary.Write(&ext, binary.BigEndian, uint16(tlsExtServerName))
		_ = binary.Write(&ext, binary.BigEndian, uint16(sniExt.Len()))
		ext.Write(sniExt.Bytes())
	}
	if len(alpns) > 0 {
		var alpnList bytes.Buffer
		for _, a := range alpns {
			alpnList.WriteByte(byte(len(a)))
			alpnList.WriteString(a)
		}
		var alpnExt bytes.Buffer
		_ = binary.Write(&alpnExt, binary.BigEndian, uint16(alpnList.Len()))
		alpnExt.Write(alpnList.Bytes())
		_ = binary.Write(&ext, binary.BigEndian, uint16(tlsExtALPN))
		_ = binary.Write(&ext, binary.BigEndian, uint16(alpnExt.Len()))
		ext.Write(alpnExt.Bytes())
	}

	var body bytes.Buffer
	body.Write([]byte{0x03, 0x03}) // legacy version TLS 1.2
	body.Write(make([]byte, 32))   // random
	body.WriteByte(0x04)           // session id len
	body.Write([]byte{1, 2, 3, 4}) // session id
	_ = binary.Write(&body, binary.BigEndian, uint16(2))
	_ = binary.Write(&body, binary.BigEndian, uint16(0x1301)) // TLS_AES_128_GCM_SHA256
	body.WriteByte(0x01)                                      // compression methods len
	body.WriteByte(0x00)
	if ext.Len() > 0 {
		_ = binary.Write(&body, binary.BigEndian, uint16(ext.Len()))
		body.Write(ext.Bytes())
	}

	var hs bytes.Buffer
	hs.WriteByte(tlsHandshakeClientHello)
	bLen := body.Len()
	hs.WriteByte(byte(bLen >> 16))
	hs.WriteByte(byte(bLen >> 8))
	hs.WriteByte(byte(bLen))
	hs.Write(body.Bytes())

	var rec bytes.Buffer
	rec.WriteByte(tlsContentTypeHandshake)
	rec.Write([]byte{0x03, 0x01})
	_ = binary.Write(&rec, binary.BigEndian, uint16(hs.Len()))
	rec.Write(hs.Bytes())
	return rec.Bytes()
}

func TestClientHelloParserSingleFragmentedAndFailureCases(t *testing.T) {
	t.Parallel()

	// 1. Standard ClientHello with SNI + ALPN.
	raw := buildTestClientHelloRecord("SUB.Example.COM.", []string{"h2", proto.ACMEALPNProto})
	c1, c2 := net.Pipe()
	go func() {
		_, _ = c1.Write(raw)
		_ = c1.Close()
	}()
	meta, err := readAndParseClientHello(c2, 2*time.Second)
	_ = c2.Close()
	require.NoError(t, err)
	assert.Equal(t, "sub.example.com", meta.SNI)
	assert.Equal(t, []string{"h2", proto.ACMEALPNProto}, meta.ALPNs)
	assert.Equal(t, raw, meta.Raw)

	// 2. Fragmented across two TLS handshake records.
	hsPayload := raw[5:]
	split := len(hsPayload) / 2
	var frag bytes.Buffer
	frag.Write([]byte{0x16, 0x03, 0x01})
	_ = binary.Write(&frag, binary.BigEndian, uint16(split))
	frag.Write(hsPayload[:split])
	frag.Write([]byte{0x16, 0x03, 0x01})
	_ = binary.Write(&frag, binary.BigEndian, uint16(len(hsPayload)-split))
	frag.Write(hsPayload[split:])

	p1, p2 := net.Pipe()
	go func() {
		_, _ = p1.Write(frag.Bytes())
		_ = p1.Close()
	}()
	fragMeta, err := readAndParseClientHello(p2, 2*time.Second)
	_ = p2.Close()
	require.NoError(t, err)
	assert.Equal(t, "sub.example.com", fragMeta.SNI)
	assert.Equal(t, frag.Bytes(), fragMeta.Raw)

	// 3. Plaintext HTTP instead of TLS -> rejected.
	h1, h2 := net.Pipe()
	go func() {
		_, _ = h1.Write([]byte("GET / HTTP/1.1\r\nHost: sub.example.com\r\n\r\n"))
		_ = h1.Close()
	}()
	_, err = readAndParseClientHello(h2, 2*time.Second)
	_ = h2.Close()
	require.Error(t, err)

	// 4. Oversized TLS record -> rejected before allocation.
	o1, o2 := net.Pipe()
	go func() {
		_, _ = o1.Write([]byte{0x16, 0x03, 0x01, 0x7f, 0xff})
		_ = o1.Close()
	}()
	_, err = readAndParseClientHello(o2, 2*time.Second)
	_ = o2.Close()
	require.Error(t, err)

	// 5. ClientHello without SNI yields empty SNI (caller fails closed).
	noSNI := buildTestClientHelloRecord("", []string{"http/1.1"})
	n1, n2 := net.Pipe()
	go func() {
		_, _ = n1.Write(noSNI)
		_ = n1.Close()
	}()
	noSNIMeta, err := readAndParseClientHello(n2, 2*time.Second)
	_ = n2.Close()
	require.NoError(t, err)
	assert.Empty(t, noSNIMeta.SNI)
}

func TestProxyProtocolV2EncodeAndLoopbackListener(t *testing.T) {
	t.Parallel()

	// IPv4-mapped IPv6 client should be emitted as compact v4 header.
	mappedClient := &net.TCPAddr{IP: net.ParseIP("::ffff:198.51.100.42"), Port: 54321}
	v6AnyLocal := &net.TCPAddr{IP: net.IPv6zero, Port: 443}
	hdrV4 := encodeProxyProtocolV2(mappedClient, v6AnyLocal)
	require.Len(t, hdrV4, 28)
	assert.Equal(t, proxyV2Signature[:], hdrV4[:12])
	assert.Equal(t, byte(0x21), hdrV4[12])
	assert.Equal(t, byte(0x11), hdrV4[13])
	assert.Equal(t, net.ParseIP("198.51.100.42").To4(), net.IP(hdrV4[16:20]))
	assert.Equal(t, uint16(54321), binary.BigEndian.Uint16(hdrV4[24:26]))

	// IPv6 client produces AF_INET6 header.
	v6Client := &net.TCPAddr{IP: net.ParseIP("2001:db8::99"), Port: 61234}
	v6Local := &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 443}
	hdrV6 := encodeProxyProtocolV2(v6Client, v6Local)
	require.Len(t, hdrV6, 52)
	assert.Equal(t, byte(0x21), hdrV6[13])
	assert.Equal(t, net.ParseIP("2001:db8::99").To16(), net.IP(hdrV6[16:32]))

	// proxyV2Listener parses header (with trailing TLV) and restores RemoteAddr().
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
		// Append 4-byte noop TLV and update header length (12 + 4 = 16).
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

	// Invalid/missing PROXY v2 header is rejected fail-closed.
	badConn, err := net.Dial("tcp", rawLn.Addr().String())
	require.NoError(t, err)
	_, _ = badConn.Write([]byte("NOT-PROXY-V2-DATA\r\n"))
	_ = badConn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 8)
	_, rerr := badConn.Read(buf)
	_ = badConn.Close()
	require.Error(t, rerr)
}

func TestMirrorServerAgentSNIMuxShared443LiveReloadAndFailClosed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Upstream waygated subscription handler verifies X-Forwarded-For preserves client IP.
	var lastXFF atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastXFF.Store(r.Header.Get("X-Forwarded-For"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("vless-from-mux:" + r.URL.Path))
	}))
	defer upstream.Close()
	dialUpstream := func(dctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(dctx, "tcp", upstream.Listener.Addr().String())
	}

	// Mock Xray direct_port (acceptProxyProtocol=true) accepting long-lived streams on 127.0.0.1:<direct_port>.
	xrayLn, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = xrayLn.Close() }()

	var (
		xrayMu          sync.Mutex
		xraySrcAddrs    []string
		xrayActiveConns atomic.Int32
	)
	go func() {
		for {
			raw, aerr := xrayLn.Accept()
			if aerr != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				pConn, perr := readAndStripProxyV2Header(c, 2*time.Second)
				if perr != nil {
					return
				}
				xrayMu.Lock()
				xraySrcAddrs = append(xraySrcAddrs, pConn.RemoteAddr().String())
				xrayMu.Unlock()

				xrayActiveConns.Add(1)
				defer xrayActiveConns.Add(-1)

				// Read fake ClientHello header bytes first, then echo stream back for live-reload verification.
				br := bufio.NewReader(pConn)
				var recHdr [5]byte
				if _, err := io.ReadFull(br, recHdr[:]); err != nil {
					return
				}
				recLen := int(binary.BigEndian.Uint16(recHdr[3:5]))
				helloBody := make([]byte, recLen)
				if _, err := io.ReadFull(br, helloBody); err != nil {
					return
				}
				_, _ = pConn.Write([]byte("XRAY-OK\n"))
				_, _ = io.Copy(pConn, br)
			}(raw)
		}
	}()

	// Mock :443 bind to an ephemeral unprivileged port so external ListenFn simulates :443.
	var muxExtAddr atomic.Value
	listenFn := func(lctx context.Context, network, address string) (net.Listener, error) {
		var lc net.ListenConfig
		if address == ":443" {
			ln, lerr := lc.Listen(lctx, network, "127.0.0.1:0")
			if lerr == nil {
				muxExtAddr.Store(ln.Addr().String())
			}
			return ln, lerr
		}
		return lc.Listen(lctx, network, address)
	}

	stateDir := filepath.Join(t.TempDir(), "mirrors")
	ms := NewMirrorServer(MirrorServerConfig{
		StateDir:     stateDir,
		DialSubProxy: dialUpstream,
		ListenFn:     listenFn,
	})
	defer ms.Close(ctx)

	expiry := time.Now().UTC().Add(24 * time.Hour)
	cert1, key1, certPool1 := generateTestLeafCertPEM(t, "sub1.example.com", expiry)
	cert2, key2, certPool2 := generateTestLeafCertPEM(t, "sub2.example.com", expiry)

	statuses, err := ms.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{
			{
				ID:         1,
				Domain:     "sub1.example.com",
				ListenMode: proto.MirrorListenModeAgentSNIMux,
				ListenPort: 443,
				CertPEM:    cert1,
				KeyPEM:     key1,
				SubPrefix:  "s",
			},
		},
		SNIMux: &proto.SNIMuxXrayTarget{
			Enabled:     true,
			TargetAddr:  xrayLn.Addr().String(),
			ServerNames: []string{"www.example.com"},
		},
	})
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.True(t, statuses[0].Running)
	assert.Equal(t, proto.MirrorListenModeAgentSNIMux, statuses[0].ListenMode)
	muxAddr, _ := muxExtAddr.Load().(string)
	require.NotEmpty(t, muxAddr)
	require.NotEmpty(t, ms.InternalMuxAddr())

	// 1. Long-lived Xray REALITY-style connection stays open across live mirror add & SIGHUP reload.
	xrayClient, err := net.Dial("tcp", muxAddr)
	require.NoError(t, err)
	defer func() { _ = xrayClient.Close() }()
	_, err = xrayClient.Write(buildTestClientHelloRecord("www.example.com", []string{"h2"}))
	require.NoError(t, err)
	banner := make([]byte, len("XRAY-OK\n"))
	_, err = io.ReadFull(xrayClient, banner)
	require.NoError(t, err)
	assert.Equal(t, "XRAY-OK\n", string(banner))

	// 2. Concurrent HTTPS request to mirror sub1.example.com succeeds with preserved client IP.
	httpCli := &http.Client{
		Transport: &http.Transport{
			DialContext: func(dctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(dctx, network, muxAddr)
			},
			TLSClientConfig: &tls.Config{
				RootCAs:    certPool1,
				ServerName: "sub1.example.com",
			},
		},
		Timeout: 5 * time.Second,
	}
	resp, err := httpCli.Get("https://sub1.example.com/s/tok-123")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "vless-from-mux:/s/tok-123", string(body))
	assert.Equal(t, "127.0.0.1", lastXFF.Load())

	// 3. Unknown SNI and empty SNI fail closed immediately.
	unkConn, err := net.Dial("tcp", muxAddr)
	require.NoError(t, err)
	_, _ = unkConn.Write(buildTestClientHelloRecord("unknown.example.com", nil))
	_ = unkConn.SetReadDeadline(time.Now().Add(time.Second))
	_, rerr := unkConn.Read(make([]byte, 8))
	_ = unkConn.Close()
	require.Error(t, rerr)

	// 4. Reject mirror domain colliding with Xray reality_sni.
	_, err = ms.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 99, Domain: "www.example.com", ListenMode: proto.MirrorListenModeAgentSNIMux,
			ListenPort: 443, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s",
		}},
		SNIMux: &proto.SNIMuxXrayTarget{Enabled: true, TargetAddr: xrayLn.Addr().String(), ServerNames: []string{"www.example.com"}},
	})
	require.ErrorIs(t, err, ErrMirrorValidation)

	// 5. Live add second mirror + ReloadFromDisk (SIGHUP): mux address unchanged & xrayClient STILL alive!
	_, err = ms.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{
			{
				ID: 1, Domain: "sub1.example.com", ListenMode: proto.MirrorListenModeAgentSNIMux,
				ListenPort: 443, CertPEM: cert1, KeyPEM: key1, SubPrefix: "s",
			},
			{
				ID: 2, Domain: "sub2.example.com", ListenMode: proto.MirrorListenModeAgentSNIMux,
				ListenPort: 443, CertPEM: cert2, KeyPEM: key2, SubPrefix: "m",
			},
		},
		SNIMux: &proto.SNIMuxXrayTarget{Enabled: true, TargetAddr: xrayLn.Addr().String(), ServerNames: []string{"www.example.com"}},
	})
	require.NoError(t, err)
	assert.Equal(t, muxAddr, ms.BoundAddr(443))
	require.NoError(t, ms.ReloadFromDisk(ctx))

	_, err = xrayClient.Write([]byte("still-alive-after-reload"))
	require.NoError(t, err)
	echoBuf := make([]byte, len("still-alive-after-reload"))
	_, err = io.ReadFull(xrayClient, echoBuf)
	require.NoError(t, err)
	assert.Equal(t, "still-alive-after-reload", string(echoBuf))

	httpCli2 := &http.Client{
		Transport: &http.Transport{
			DialContext: func(dctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(dctx, network, muxAddr)
			},
			TLSClientConfig: &tls.Config{RootCAs: certPool2, ServerName: "sub2.example.com"},
		},
		Timeout: 5 * time.Second,
	}
	resp2, err := httpCli2.Get("https://sub2.example.com/m/tok-456")
	require.NoError(t, err)
	_ = resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// 6. TLS-ALPN-01 challenge through agent_sni_mux on :443 without breaking active Xray stream.
	alpnCert, alpnKey, alpnPool := generateTestLeafCertPEM(t, "new-alpn.example.com", expiry)
	chalResp, err := ms.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain:     "new-alpn.example.com",
		Action:     proto.ACMEChallengeActionSet,
		ListenMode: proto.MirrorListenModeAgentSNIMux,
		ListenPort: 443,
		CertPEM:    alpnCert,
		KeyPEM:     alpnKey,
		TTLSec:     60,
	})
	require.NoError(t, err)
	assert.True(t, chalResp.Active)

	alpnConn, err := tls.Dial("tcp", muxAddr, &tls.Config{
		RootCAs:    alpnPool,
		ServerName: "new-alpn.example.com",
		NextProtos: []string{proto.ACMEALPNProto},
	})
	require.NoError(t, err)
	assert.Equal(t, proto.ACMEALPNProto, alpnConn.ConnectionState().NegotiatedProtocol)
	_ = alpnConn.Close()

	_, err = ms.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain: "new-alpn.example.com",
		Action: proto.ACMEChallengeActionClear,
	})
	require.NoError(t, err)

	xrayMu.Lock()
	require.NotEmpty(t, xraySrcAddrs)
	assert.True(t, strings.HasPrefix(xraySrcAddrs[0], "127.0.0.1:"))
	xrayMu.Unlock()

	// 7. Close first server and verify Start() restores persisted agent_sni_mux + SNIMux target from mirrors.json.
	_ = xrayClient.Close()
	ms.Close(ctx)

	var restoredMuxAddr atomic.Value
	msRestored := NewMirrorServer(MirrorServerConfig{
		StateDir:     stateDir,
		DialSubProxy: dialUpstream,
		ListenFn: func(lctx context.Context, network, address string) (net.Listener, error) {
			var lc net.ListenConfig
			if address == ":443" {
				ln, lerr := lc.Listen(lctx, network, "127.0.0.1:0")
				if lerr == nil {
					restoredMuxAddr.Store(ln.Addr().String())
				}
				return ln, lerr
			}
			return lc.Listen(lctx, network, address)
		},
	})
	defer msRestored.Close(ctx)
	require.NoError(t, msRestored.Start(ctx))
	rmAddr, _ := restoredMuxAddr.Load().(string)
	require.NotEmpty(t, rmAddr)

	xrayRestored, err := net.Dial("tcp", rmAddr)
	require.NoError(t, err)
	_, err = xrayRestored.Write(buildTestClientHelloRecord("www.example.com", nil))
	require.NoError(t, err)
	rbuf := make([]byte, len("XRAY-OK\n"))
	_, err = io.ReadFull(xrayRestored, rbuf)
	_ = xrayRestored.Close()
	require.NoError(t, err)
	assert.Equal(t, "XRAY-OK\n", string(rbuf))
}

func TestMirrorServerNoneCoreDirect443AndHAProxyLoopbackProxyV2(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var gotClientIP atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClientIP.Store(r.Header.Get("X-Forwarded-For"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer upstream.Close()
	dialUpstream := func(dctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(dctx, "tcp", upstream.Listener.Addr().String())
	}

	// A. core_type=none via agent_sni_mux (no SNIMux Xray backend): unknown SNI resets, mirror serves HTTPS.
	var noneAddr atomic.Value
	msNone := NewMirrorServer(MirrorServerConfig{
		StateDir:     filepath.Join(t.TempDir(), "mirrors"),
		DialSubProxy: dialUpstream,
		ListenFn: func(lctx context.Context, network, address string) (net.Listener, error) {
			var lc net.ListenConfig
			ln, err := lc.Listen(lctx, network, "127.0.0.1:0")
			if err == nil && address == ":443" {
				noneAddr.Store(ln.Addr().String())
			}
			return ln, err
		},
	})
	defer msNone.Close(ctx)

	expiry := time.Now().UTC().Add(24 * time.Hour)
	cert, key, pool := generateTestLeafCertPEM(t, "none-node.example.com", expiry)
	statuses, err := msNone.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 10, Domain: "none-node.example.com", ListenMode: proto.MirrorListenModeAgentSNIMux,
			ListenPort: 443, CertPEM: cert, KeyPEM: key, SubPrefix: "s",
		}},
		SNIMux: nil,
	})
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.True(t, statuses[0].Running)

	nAddr, _ := noneAddr.Load().(string)
	noneCli := &http.Client{
		Transport: &http.Transport{
			DialContext: func(dctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(dctx, network, nAddr)
			},
			TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "none-node.example.com"},
		},
	}
	resp, err := noneCli.Get("https://none-node.example.com/s/test")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// B. haproxy_sni binds loopback with PROXY v2 (does NOT bind :443) and preserves client IP.
	freePortStr := reserveFreeTCPPort(t)

	var haListenExternalCalled atomic.Bool
	msHA := NewMirrorServer(MirrorServerConfig{
		StateDir:          filepath.Join(t.TempDir(), "mirrors"),
		HAProxyMirrorPort: freePortStr,
		DialSubProxy:      dialUpstream,
		ListenFn: func(lctx context.Context, network, address string) (net.Listener, error) {
			haListenExternalCalled.Store(true)
			var lc net.ListenConfig
			return lc.Listen(lctx, network, address)
		},
	})
	defer msHA.Close(ctx)

	// Install ALPN challenge in haproxy_sni mode BEFORE mirror is added: must NOT call external ListenFn for :443!
	alpnCert, alpnKey, alpnPool := generateTestLeafCertPEM(t, "ha-sub.example.com", expiry)
	chalResp, err := msHA.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain:            "ha-sub.example.com",
		Action:            proto.ACMEChallengeActionSet,
		ListenMode:        proto.MirrorListenModeHAProxySNI,
		ListenPort:        443,
		CertPEM:           alpnCert,
		KeyPEM:            alpnKey,
		TTLSec:            60,
		HAProxyMirrorPort: freePortStr,
	})
	require.NoError(t, err)
	assert.True(t, chalResp.Active)
	assert.False(t, haListenExternalCalled.Load())
	loopAddr := msHA.HAProxyLoopbackAddr()
	require.Equal(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(freePortStr)), loopAddr)

	// Simulate HAProxy send-proxy-v2 forwarding TLS-ALPN-01 handshake to loopback.
	rawALPNConn, err := net.Dial("tcp", loopAddr)
	require.NoError(t, err)
	_, err = rawALPNConn.Write(encodeProxyProtocolV2(
		&net.TCPAddr{IP: net.ParseIP("203.0.113.88"), Port: 44444},
		&net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 443},
	))
	require.NoError(t, err)
	tlsALPNConn := tls.Client(rawALPNConn, &tls.Config{
		RootCAs:    alpnPool,
		ServerName: "ha-sub.example.com",
		NextProtos: []string{proto.ACMEALPNProto},
	})
	require.NoError(t, tlsALPNConn.Handshake())
	assert.Equal(t, proto.ACMEALPNProto, tlsALPNConn.ConnectionState().NegotiatedProtocol)
	_ = tlsALPNConn.Close()

	// Sync permanent haproxy_sni mirror and send HTTP over send-proxy-v2 preserving 203.0.113.77.
	haCert, haKey, haPool := generateTestLeafCertPEM(t, "ha-sub.example.com", expiry)
	haStatuses, err := msHA.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 20, Domain: "ha-sub.example.com", ListenMode: proto.MirrorListenModeHAProxySNI,
			ListenPort: 443, CertPEM: haCert, KeyPEM: haKey, SubPrefix: "s",
		}},
		HAProxyMirrorPort: freePortStr,
	})
	require.NoError(t, err)
	require.Len(t, haStatuses, 1)
	assert.True(t, haStatuses[0].Running)
	assert.False(t, haListenExternalCalled.Load())

	haClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(dctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				conn, derr := d.DialContext(dctx, network, loopAddr)
				if derr != nil {
					return nil, derr
				}
				pv2 := encodeProxyProtocolV2(
					&net.TCPAddr{IP: net.ParseIP("203.0.113.77"), Port: 51111},
					&net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 443},
				)
				if _, werr := conn.Write(pv2); werr != nil {
					_ = conn.Close()
					return nil, werr
				}
				return conn, nil
			},
			TLSClientConfig: &tls.Config{RootCAs: haPool, ServerName: "ha-sub.example.com"},
		},
	}
	haResp, err := haClient.Get("https://ha-sub.example.com/s/client1")
	require.NoError(t, err)
	_ = haResp.Body.Close()
	assert.Equal(t, http.StatusOK, haResp.StatusCode)
	assert.Equal(t, "203.0.113.77", gotClientIP.Load())
}
