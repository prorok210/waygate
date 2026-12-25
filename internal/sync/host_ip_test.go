package sync

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func TestClusterSyncerHostIPDetectionAutoFillDriftAndTunnelFallback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := storetest.Open(t)
	box, err := crypto.NewBox(make([]byte, crypto.KeySize))
	require.NoError(t, err)

	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	// 1. Reverse node with empty public IPs: host_interface IPs auto-fill configured IPs.
	node := &store.Node{
		Name:           "detect-edge-1",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-detect-sync-1",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	client := NewMockAgentClient(t)
	factory := NewMockAgentClientFactory(t)
	factory.EXPECT().ClientForNode(mock.Anything).Return(client, nil)

	// First health check: agent reports public IPv4 + private IPv6 (private IPv6 MUST be ignored fail-closed).
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		AgentVersion: "1.0.0",
		CoreType:     "none",
		DetectedIPv4: "198.51.100.25",
		DetectedIPv6: "fd00:db8::25",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
	}, nil).Once()

	peerIP := "203.0.113.90"
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
		TunnelPeerIP: func(nodeID int64) string {
			if nodeID == node.ID {
				return peerIP
			}
			return ""
		},
	})
	require.NoError(t, err)

	_, err = syncer.FetchSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name})
	require.NoError(t, err)

	got, err := st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "198.51.100.25", got.PublicIPv4)
	assert.Empty(t, got.PublicIPv6)
	assert.Equal(t, "198.51.100.25", got.DetectedIPv4)
	assert.Empty(t, got.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, got.DetectedIPSource)
	require.NotNil(t, got.DetectedIPAt)

	// 2. Host IP changes later -> detected_ipv4 updates, configured public_ipv4 stays untouched so drift is surfaced.
	now = now.Add(time.Minute)
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		AgentVersion: "1.0.0",
		CoreType:     "none",
		DetectedIPv4: "203.0.113.44",
		DetectedIPv6: "2001:db8::44",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
	}, nil).Once()

	_, err = syncer.FetchSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name})
	require.NoError(t, err)

	got, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "198.51.100.25", got.PublicIPv4) // Preserved! Drift is visible.
	assert.Equal(t, "2001:db8::44", got.PublicIPv6)  // Auto-filled because it was empty.
	assert.Equal(t, "203.0.113.44", got.DetectedIPv4)
	assert.Equal(t, "2001:db8::44", got.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, got.DetectedIPSource)

	// 2b. Subsequent health without interface IPs falling back to tunnel_peer MUST NOT overwrite host_interface IPs.
	now = now.Add(time.Minute)
	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		AgentVersion: "1.0.0",
		CoreType:     "none",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
	}, nil).Once()

	_, err = syncer.FetchSnapshot(ctx, metrics.NodeTarget{ID: node.ID, Name: node.Name})
	require.NoError(t, err)

	got, err = st.GetNodeByID(ctx, node.ID)
	require.NoError(t, err)
	assert.Equal(t, "203.0.113.44", got.DetectedIPv4)
	assert.Equal(t, "2001:db8::44", got.DetectedIPv6)
	assert.Equal(t, store.NodeDetectedIPSourceHostInterface, got.DetectedIPSource)

	// 3. NAT-ed node where agent reports only RFC1918/empty -> falls back to public reverse-tunnel peer IP.
	natNode := &store.Node{
		Name:           "detect-nat-node",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-detect-nat-1",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, natNode))

	peerIP = "192.0.2.77"
	syncerNAT, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
		TunnelPeerIP: func(nodeID int64) string {
			if nodeID == natNode.ID {
				return peerIP
			}
			return ""
		},
	})
	require.NoError(t, err)

	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		AgentVersion: "1.0.0",
		CoreType:     "none",
		DetectedIPv4: "10.250.0.12", // Private IP rejected fail-closed!
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
	}, nil).Once()

	_, err = syncerNAT.FetchSnapshot(ctx, metrics.NodeTarget{ID: natNode.ID, Name: natNode.Name})
	require.NoError(t, err)

	gotNAT, err := st.GetNodeByID(ctx, natNode.ID)
	require.NoError(t, err)
	assert.Equal(t, "192.0.2.77", gotNAT.PublicIPv4)
	assert.Equal(t, "192.0.2.77", gotNAT.DetectedIPv4)
	assert.Equal(t, store.NodeDetectedIPSourceTunnelPeer, gotNAT.DetectedIPSource)

	// 4. Tunnel peer IP that is loopback/private is strictly rejected (never recorded).
	privNode := &store.Node{
		Name:           "detect-priv-peer",
		ConnectionMode: store.NodeConnectionModeReverse,
		AgentID:        "agent-detect-priv-1",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, privNode))

	syncerPriv, err := NewClusterSyncer(SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
		Clock:         func() time.Time { return now },
		TunnelPeerIP:  func(int64) string { return "127.0.0.1" },
	})
	require.NoError(t, err)

	client.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		AgentVersion: "1.0.0",
		CoreType:     "none",
		DetectedIPv4: "127.0.0.1",
		DetectedIPv6: "::1",
	}, nil).Once()
	client.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: now.Unix(),
	}, nil).Once()

	_, err = syncerPriv.FetchSnapshot(ctx, metrics.NodeTarget{ID: privNode.ID, Name: privNode.Name})
	require.NoError(t, err)

	gotPriv, err := st.GetNodeByID(ctx, privNode.ID)
	require.NoError(t, err)
	assert.Empty(t, gotPriv.PublicIPv4)
	assert.Empty(t, gotPriv.DetectedIPv4)
	assert.Empty(t, gotPriv.DetectedIPSource)
	assert.Nil(t, gotPriv.DetectedIPAt)
}
