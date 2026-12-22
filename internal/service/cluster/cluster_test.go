package cluster

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func TestReloadableAgentClientFactoryUninitializedAndCheckDir(t *testing.T) {
	t.Parallel()

	var nilFactory *ReloadableAgentClientFactory
	_, err := nilFactory.ClientForNode(store.Node{Name: "n1"})
	require.ErrorIs(t, err, ErrPKINotInitialized)
	assert.Nil(t, nilFactory.MinExpiryDays(time.Now()))
	require.Error(t, nilFactory.Reload())

	sentinel := errors.New("symlink detected")
	f := NewReloadableAgentClientFactory(t.TempDir(), 5*time.Second, nil, func(string) error { return sentinel })
	_, err = f.ClientForNode(store.Node{Name: "n1"})
	require.ErrorIs(t, err, ErrPKINotInitialized)
	err = f.Reload()
	require.ErrorIs(t, err, sentinel)
}

func TestMetricsStoreBatchInsertAndClusterIPs(t *testing.T) {
	t.Parallel()

	st := storetest.Open(t)
	ctx := context.Background()

	node := &store.Node{
		Name:       "edge-1",
		AgentAddr:  "127.0.0.1:9223",
		PublicIPv4: "198.51.100.10",
		PublicIPv6: "2001:db8::10",
		Enabled:    true,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	ips, err := CollectClusterIPs(ctx, st)
	require.NoError(t, err)
	assert.Len(t, ips, 2)

	ms := NewMetricsStore(st)
	now := time.Now().UTC().Unix()
	require.NoError(t, ms.InsertSamples(ctx, []metrics.Sample{
		{NodeID: node.ID, Timestamp: now - 60, CPUPct: 12.5, MemUsedBytes: 512, MemTotalBytes: 1024, XrayUp: true, ActiveUsers: 3},
		{NodeID: node.ID, Timestamp: now, CPUPct: 25.0, MemUsedBytes: 768, MemTotalBytes: 1024, XrayUp: true, ActiveUsers: 5},
	}))

	rows, err := ms.ListSamples(ctx, node.ID, now-120, now+10)
	require.NoError(t, err)
	assert.Len(t, rows, 2)
	assert.InDelta(t, 25.0, rows[1].CPUPct, 1e-9)

	deleted, err := ms.DeleteSamplesBefore(ctx, now-30)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
}
