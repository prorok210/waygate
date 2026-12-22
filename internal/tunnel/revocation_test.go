package tunnel

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
)

func TestServerLiveRevocationDropsActiveTunnelViaWatchAndPeriodicSync(t *testing.T) {
	t.Parallel()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	srvCert, err := pki.IssueTunnelServerCert(ca, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, []string{"localhost"})
	require.NoError(t, err)
	agentCert1, err := pki.IssueNodeClientCert(ca, "agent-live-rev-1")
	require.NoError(t, err)
	agentCert2, err := pki.IssueNodeClientCert(ca, "agent-live-rev-2")
	require.NoError(t, err)
	agentSerial1 := strings.TrimLeft(strings.ToLower(agentCert1.Cert.SerialNumber.Text(16)), "0")
	agentSerial2 := strings.TrimLeft(strings.ToLower(agentCert2.Cert.SerialNumber.Text(16)), "0")

	var (
		mu       sync.RWMutex
		revoked  = map[string]bool{}
		notifyCh = make(chan string, 4)
	)
	isRevoked := func(_ context.Context, serialHex string) (bool, error) {
		mu.RLock()
		defer mu.RUnlock()
		return revoked[normalizePeerCertSerial(serialHex)], nil
	}
	listRevoked := func(_ context.Context) ([]string, error) {
		mu.RLock()
		defer mu.RUnlock()
		out := make([]string, 0, len(revoked))
		for s, r := range revoked {
			if r {
				out = append(out, s)
			}
		}
		return out, nil
	}

	reg := NewRegistry(nil, nil)
	srv, err := NewServer(ServerConfig{
		CACertPEM:     ca.CertPEM,
		ServerCertPEM: srvCert.CertPEM,
		ServerKeyPEM:  srvCert.KeyPEM,
		Registry:      reg,
		ResolveNode: func(_ context.Context, agentID string) (int64, error) {
			switch agentID {
			case "agent-live-rev-1":
				return 42, nil
			case "agent-live-rev-2":
				return 43, nil
			default:
				return 0, errors.New("unknown agent")
			}
		},
		IsCertRevoked:          isRevoked,
		ListRevokedSerials:     listRevoked,
		RevocationSyncInterval: 50 * time.Millisecond,
		WatchRevocations: func(ctx context.Context, onSerial func(string)) error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case s := <-notifyCh:
					onSerial(s)
				}
			}
		},
	})
	require.NoError(t, err)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(ctx, ln)
	}()
	defer func() {
		cancel()
		<-srvDone
	}()

	holdSession := func(sessCtx context.Context, _ net.Listener) error {
		<-sessCtx.Done()
		return sessCtx.Err()
	}

	cli1, err := NewClient(ClientConfig{
		ServerAddr: "tls://" + ln.Addr().String(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCert1.CertPEM, agentCert1.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    30 * time.Millisecond,
		MaxBackoff:        60 * time.Millisecond,
	})
	require.NoError(t, err)
	cliCtx, cliCancel := context.WithCancel(ctx)
	cli1Done := make(chan struct{})
	go func() {
		defer close(cli1Done)
		_ = cli1.Run(cliCtx, holdSession)
	}()

	// 1. Wait for active session and verify PeerCertSerial is stored in Registry.
	require.Eventually(t, func() bool {
		info, ok := reg.GetSessionInfo(42)
		return ok && info.Connected && info.PeerCertSerial == agentSerial1
	}, 5*time.Second, 20*time.Millisecond, "expected active tunnel session with PeerCertSerial")

	// 2. Mark cert revoked and emit watch notification -> active session drops immediately and cannot reconnect.
	mu.Lock()
	revoked[agentSerial1] = true
	mu.Unlock()
	notifyCh <- agentSerial1

	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(42)
		return !ok
	}, 3*time.Second, 20*time.Millisecond, "live session must terminate immediately on revocation")

	// Ensure revoked agent cannot reconnect.
	time.Sleep(150 * time.Millisecond)
	_, ok := reg.GetSessionInfo(42)
	assert.False(t, ok, "revoked certificate must not re-establish tunnel")

	// 3. Verify periodic sync drops a live session even without a watch notification.
	cli2, err := NewClient(ClientConfig{
		ServerAddr: "tls://" + ln.Addr().String(),
		TLSProvider: func(serverName string) (*tls.Config, error) {
			return pki.ClientTLSConfig(ca.CertPEM, agentCert2.CertPEM, agentCert2.KeyPEM, serverName)
		},
		KeepAliveInterval: 5 * time.Second,
		InitialBackoff:    30 * time.Millisecond,
		MaxBackoff:        60 * time.Millisecond,
	})
	require.NoError(t, err)
	cli2Done := make(chan struct{})
	go func() {
		defer close(cli2Done)
		_ = cli2.Run(cliCtx, holdSession)
	}()

	require.Eventually(t, func() bool {
		info, ok := reg.GetSessionInfo(43)
		return ok && info.Connected && info.PeerCertSerial == agentSerial2
	}, 5*time.Second, 20*time.Millisecond)

	// Mark revoked WITHOUT sending to notifyCh -> periodic 50ms sync MUST drop it.
	mu.Lock()
	revoked[agentSerial2] = true
	mu.Unlock()

	require.Eventually(t, func() bool {
		_, ok := reg.GetSessionInfo(43)
		return !ok
	}, 3*time.Second, 20*time.Millisecond, "periodic revocation sync must drop live session")

	cliCancel()
	<-cli1Done
	<-cli2Done
}
