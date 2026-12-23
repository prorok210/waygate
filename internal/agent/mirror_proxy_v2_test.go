package agent

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/proto"
)

var testProxyV2Signature = [12]byte{
	0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A,
}

func encodeTestProxyProtocolV2(srcAddr, dstAddr net.Addr) []byte {
	srcIP, srcPort, srcOK := extractIPPort(srcAddr)
	dstIP, dstPort, dstOK := extractIPPort(dstAddr)
	if !srcOK || !dstOK {
		buf := make([]byte, 16)
		copy(buf[:12], testProxyV2Signature[:])
		buf[12] = 0x20 // LOCAL
		buf[13] = 0x00 // AF_UNSPEC
		return buf
	}
	if srcIP.Is4() && dstIP.IsUnspecified() {
		dstIP = netip.IPv4Unspecified()
	}
	if srcIP.Is4() && dstIP.Is4() {
		buf := make([]byte, 16+12)
		copy(buf[:12], testProxyV2Signature[:])
		buf[12] = 0x21
		buf[13] = 0x11
		binary.BigEndian.PutUint16(buf[14:16], 12)
		s4 := srcIP.As4()
		d4 := dstIP.As4()
		copy(buf[16:20], s4[:])
		copy(buf[20:24], d4[:])
		binary.BigEndian.PutUint16(buf[24:26], srcPort)
		binary.BigEndian.PutUint16(buf[26:28], dstPort)
		return buf
	}
	buf := make([]byte, 16+36)
	copy(buf[:12], testProxyV2Signature[:])
	buf[12] = 0x21
	buf[13] = 0x21
	binary.BigEndian.PutUint16(buf[14:16], 36)
	s16 := srcIP.As16()
	d16 := dstIP.As16()
	copy(buf[16:32], s16[:])
	copy(buf[32:48], d16[:])
	binary.BigEndian.PutUint16(buf[48:50], srcPort)
	binary.BigEndian.PutUint16(buf[50:52], dstPort)
	return buf
}

func TestMirrorServerDedicated443AndHAProxyLoopbackProxyV2(t *testing.T) {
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

	// A. core_type=none uses dedicated_port:443 directly (including TLS-ALPN-01) and rejects agent_sni_mux.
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

	// agent_sni_mux is rejected fail-closed.
	_, err := msNone.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 9, Domain: "none-node.example.com", ListenMode: "agent_sni_mux",
			ListenPort: 443, CertPEM: cert, KeyPEM: key, SubPrefix: "s",
		}},
	})
	require.ErrorIs(t, err, ErrMirrorValidation)

	// TLS-ALPN-01 challenge works on dedicated_port:443.
	alpnNoneCert, alpnNoneKey, alpnNonePool := generateTestLeafCertPEM(t, "none-node.example.com", expiry)
	noneChal, err := msNone.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain:     "none-node.example.com",
		Action:     proto.ACMEChallengeActionSet,
		ListenMode: proto.MirrorListenModeDedicatedPort,
		ListenPort: 443,
		CertPEM:    alpnNoneCert,
		KeyPEM:     alpnNoneKey,
		TTLSec:     60,
	})
	require.NoError(t, err)
	assert.True(t, noneChal.Active)
	nAddr, _ := noneAddr.Load().(string)
	require.NotEmpty(t, nAddr)
	alpnConn, err := tls.Dial("tcp", nAddr, &tls.Config{
		RootCAs:    alpnNonePool,
		ServerName: "none-node.example.com",
		NextProtos: []string{proto.ACMEALPNProto},
	})
	require.NoError(t, err)
	assert.Equal(t, proto.ACMEALPNProto, alpnConn.ConnectionState().NegotiatedProtocol)
	_ = alpnConn.Close()

	statuses, err := msNone.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 10, Domain: "none-node.example.com", ListenMode: proto.MirrorListenModeDedicatedPort,
			ListenPort: 443, CertPEM: cert, KeyPEM: key, SubPrefix: "s",
		}},
	})
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.True(t, statuses[0].Running)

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
	freePort := reserveFreeTCPPort(t)
	var haListenExternalCalled atomic.Bool
	msHA := NewMirrorServer(MirrorServerConfig{
		StateDir:          filepath.Join(t.TempDir(), "mirrors"),
		HAProxyMirrorPort: freePort,
		DialSubProxy:      dialUpstream,
		ListenFn: func(lctx context.Context, network, address string) (net.Listener, error) {
			haListenExternalCalled.Store(true)
			var lc net.ListenConfig
			return lc.Listen(lctx, network, address)
		},
	})
	defer msHA.Close(ctx)

	alpnCert, alpnKey, alpnPool := generateTestLeafCertPEM(t, "ha-sub.example.com", expiry)
	chalResp, err := msHA.SetACMEChallenge(ctx, proto.MirrorACMEChallengeRequest{
		Domain:            "ha-sub.example.com",
		Action:            proto.ACMEChallengeActionSet,
		ListenMode:        proto.MirrorListenModeHAProxySNI,
		ListenPort:        443,
		CertPEM:           alpnCert,
		KeyPEM:            alpnKey,
		TTLSec:            60,
		HAProxyMirrorPort: freePort,
	})
	require.NoError(t, err)
	assert.True(t, chalResp.Active)
	assert.False(t, haListenExternalCalled.Load())
	loopAddr := msHA.HAProxyLoopbackAddr()
	require.Equal(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort)), loopAddr)

	rawALPNConn, err := net.Dial("tcp", loopAddr)
	require.NoError(t, err)
	_, err = rawALPNConn.Write(encodeTestProxyProtocolV2(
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

	haCert, haKey, haPool := generateTestLeafCertPEM(t, "ha-sub.example.com", expiry)
	haStatuses, err := msHA.ApplyWithConfig(ctx, proto.SyncMirrorsRequest{
		Mirrors: []proto.MirrorSyncItem{{
			ID: 20, Domain: "ha-sub.example.com", ListenMode: proto.MirrorListenModeHAProxySNI,
			ListenPort: 443, CertPEM: haCert, KeyPEM: haKey, SubPrefix: "s",
		}},
		HAProxyMirrorPort: freePort,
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
				pv2 := encodeTestProxyProtocolV2(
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
