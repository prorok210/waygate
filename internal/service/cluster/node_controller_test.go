package cluster

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestNodeControllerNilSafetyAndSyncerWiring(t *testing.T) {
	t.Parallel()

	var nilCtrl *NodeController
	assert.False(t, nilCtrl.EmitsNodeStatus())
	nilCtrl.EvictNodeClient("198.51.100.1:9223")
	nilCtrl.EvictNode(1, "198.51.100.1:9223")
	unlock := nilCtrl.lockReconcile()
	unlock()

	st := storetest.Open(t)
	ctx := context.Background()
	box, err := crypto.NewBox(make([]byte, crypto.KeySize))
	require.NoError(t, err)
	ca, err := pki.InitCA()
	require.NoError(t, err)
	cli, err := pki.IssueClientCert(ca)
	require.NoError(t, err)
	factory, err := clustersync.NewMTLSClientFactory(ca.CertPEM, cli.CertPEM, cli.KeyPEM, 2*time.Second)
	require.NoError(t, err)
	syncer, err := clustersync.NewClusterSyncer(clustersync.SyncerConfig{
		Store:         st,
		Box:           box,
		ClientFactory: factory,
	})
	require.NoError(t, err)
	t.Cleanup(syncer.Close)

	var reconcileMu sync.Mutex
	ctrl := NewNodeController(syncer, &reconcileMu)
	assert.True(t, ctrl.EmitsNodeStatus())

	pending, err := ctrl.GetClusterPendingChanges(ctx)
	require.NoError(t, err)
	assert.Empty(t, pending.Nodes)

	_, err = ctrl.ResetNodeConfig(ctx, 99999, false)
	require.ErrorIs(t, err, store.ErrNotFound)

	ctrl.EvictNodeClient("198.51.100.1:9223")
	ctrl.EvictNode(1, "198.51.100.1:9223")
}
