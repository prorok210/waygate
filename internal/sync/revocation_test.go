package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
)

func TestDirectModeMTLSClientFactoryEnforcesCertRevocation(t *testing.T) {
	t.Parallel()

	ca, err := pki.InitCA()
	require.NoError(t, err)
	nodeCert, err := pki.IssueNodeCert(ca, "direct-node-1", []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil)
	require.NoError(t, err)
	cliCert, err := pki.IssueClientCert(ca)
	require.NoError(t, err)

	nodeSerial := strings.TrimLeft(strings.ToLower(nodeCert.Cert.SerialNumber.Text(16)), "0")

	srvTLS, err := pki.ServerTLSConfig(ca.CertPEM, nodeCert.CertPEM, nodeCert.KeyPEM, pki.DefaultClientCN)
	require.NoError(t, err)

	agentSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"agent_version":"test","role":"node","core_type":"none"}`))
	}))
	agentSrv.TLS = srvTLS
	agentSrv.StartTLS()
	defer agentSrv.Close()

	addr := strings.TrimPrefix(agentSrv.URL, "https://")
	node := store.Node{
		ID:             1,
		Name:           "direct-node-1",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      addr,
		Enabled:        true,
	}

	var revoked atomic.Bool
	factory, err := NewMTLSClientFactory(ca.CertPEM, cliCert.CertPEM, cliCert.KeyPEM, 3*time.Second)
	require.NoError(t, err)
	factory.SetRevocationChecker(func(_ context.Context, serialHex string) (bool, error) {
		return revoked.Load() && serialHex == nodeSerial, nil
	})

	// 1. Before revocation: Health succeeds over strict TLS 1.3 mTLS.
	client, err := factory.ClientForNode(node)
	require.NoError(t, err)
	h, err := client.Health(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "test", h.AgentVersion)

	// 2. Revoke serial and evict cached client -> next Health handshake fails closed in VerifyConnection.
	revoked.Store(true)
	factory.Evict(node.AgentAddr)

	client2, err := factory.ClientForNode(node)
	require.NoError(t, err)
	_, err = client2.Health(context.Background())
	require.Error(t, err)
	require.ErrorContains(t, err, ErrPeerCertRevoked.Error())
	require.ErrorContains(t, err, nodeSerial)
}
