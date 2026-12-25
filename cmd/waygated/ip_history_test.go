package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
)

func TestIPHistoryRecorderThrottlesAndTracksNodeTransitions(t *testing.T) {
	t.Parallel()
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
	assert.False(t, due[0].Heartbeat, "first sighting must increment seen_count")
	rec.MarkFlushed(due, t0)

	// Within throttle interval on same node -> skipped.
	assert.Empty(t, rec.CollectDue(snaps, t0.Add(30*time.Second)))

	// Switching to a different node flushes immediately as a new sighting.
	snapsNode3 := []metrics.NodeSnapshot{
		{
			NodeID:    3,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t0.Add(35 * time.Second).Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/phone#c1", IP: "198.51.100.72", LastSeen: t0.Unix()},
			},
		},
	}
	dueNode3 := rec.CollectDue(snapsNode3, t0.Add(35*time.Second))
	require.Len(t, dueNode3, 1)
	assert.Equal(t, int64(3), dueNode3[0].NodeID)
	assert.False(t, dueNode3[0].Heartbeat)
	assert.True(t, dueNode3[0].ObservedAt.Equal(t0.Add(35*time.Second)), "static sing-box conn.Start must advance to poll timestamp")
	rec.MarkFlushed(dueNode3, t0.Add(35*time.Second))

	// Continuous session after flush interval elapses -> heartbeat refresh (does NOT inflate seen_count).
	snapsNode3Later := []metrics.NodeSnapshot{
		{
			NodeID:    3,
			Reachable: true,
			XrayUp:    true,
			Timestamp: t0.Add(100 * time.Second).Unix(),
			UserOnlineIPs: []metrics.UserOnlineIP{
				{Username: "alice/phone#c1", IP: "198.51.100.72", LastSeen: t0.Unix()},
			},
		},
	}
	dueLater := rec.CollectDue(snapsNode3Later, t0.Add(100*time.Second))
	require.Len(t, dueLater, 1)
	assert.True(t, dueLater[0].Heartbeat, "continuous active session refresh must be a heartbeat")
	assert.True(t, dueLater[0].ObservedAt.Equal(t0.Add(100*time.Second)))
	rec.MarkFlushed(dueLater, t0.Add(100*time.Second))

	// Disconnect cycle followed by reconnect -> treated as a new sighting (Heartbeat=false).
	assert.Empty(t, rec.CollectDue(nil, t0.Add(115*time.Second)))
	dueReconnect := rec.CollectDue(snapsNode3Later, t0.Add(130*time.Second))
	require.Len(t, dueReconnect, 1)
	assert.False(t, dueReconnect[0].Heartbeat, "reconnecting after absence must be a new sighting")

	// Simulate transient DB write failure (MarkFlushed skipped): the next poll cycle MUST retry
	// the reconnect as a new sighting (Heartbeat=false) rather than dropping it.
	dueRetry := rec.CollectDue(snapsNode3Later, t0.Add(140*time.Second))
	require.Len(t, dueRetry, 1)
	assert.False(t, dueRetry[0].Heartbeat, "unflushed reconnect must retry as a sighting on next cycle")

	// Once persisted via MarkFlushed, subsequent polls within flushInterval are throttled.
	rec.MarkFlushed(dueRetry, t0.Add(140*time.Second))
	assert.Empty(t, rec.CollectDue(snapsNode3Later, t0.Add(150*time.Second)))
}
