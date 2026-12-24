package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
)

func TestIPHistoryRecorderThrottlesAndTracksNodeTransitions(t *testing.T) {
	rec := newIPHistoryRecorder(60 * time.Second)
	t0 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	snaps := []metrics.NodeSnapshot{
		{
			NodeID:    2,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t0.Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/phone#c1", IP: "198.51.100.72", LastSeen: t0.Unix()},
				{Username: "bob/laptop", IP: "127.0.0.1", LastSeen: t0.Unix()},
			},
		},
	}

	due := rec.CollectDue(snaps, t0)
	require.Len(t, due, 1)
	assert.Equal(t, "alice/phone", due[0].XrayEmail)
	assert.Equal(t, "198.51.100.72", due[0].IP)
	assert.Equal(t, int64(2), due[0].NodeID)
	rec.MarkFlushed(due, t0)

	// Within throttle interval on same node -> skipped.
	assert.Empty(t, rec.CollectDue(snaps, t0.Add(30*time.Second)))

	// Switching to a different node flushes immediately even inside the interval.
	snapsNode3 := []metrics.NodeSnapshot{
		{
			NodeID:    3,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t0.Add(35 * time.Second).Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/phone#c1", IP: "198.51.100.72", LastSeen: t0.Add(35 * time.Second).Unix()},
			},
		},
	}
	dueNode3 := rec.CollectDue(snapsNode3, t0.Add(35*time.Second))
	require.Len(t, dueNode3, 1)
	assert.Equal(t, int64(3), dueNode3[0].NodeID)
	rec.MarkFlushed(dueNode3, t0.Add(35*time.Second))

	// After flush interval elapses -> due again.
	dueLater := rec.CollectDue(snapsNode3, t0.Add(100*time.Second))
	require.Len(t, dueLater, 1)
}
