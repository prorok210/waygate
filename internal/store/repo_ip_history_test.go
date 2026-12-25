package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionIPHistoryLifecycleAndPruning(t *testing.T) {
	t.Parallel()
	st := openTestStore(t)
	ctx := context.Background()

	node1 := &Node{
		Name:       "edge-sb-1",
		PublicIPv4: "198.51.100.10",
		AgentAddr:  "127.0.0.1:9223",
		Enabled:    true,
		CoreType:   "singbox",
	}
	require.NoError(t, st.CreateNode(ctx, node1))

	node2 := &Node{
		Name:       "edge-xr-2",
		PublicIPv4: "203.0.113.20",
		AgentAddr:  "127.0.0.1:9224",
		Enabled:    true,
		CoreType:   "xray",
	}
	require.NoError(t, st.CreateNode(ctx, node2))

	alice := &User{Username: "alice", DisplayName: "Alice", Status: "active"}
	require.NoError(t, st.CreateUser(ctx, alice))

	subPhone := &Subscription{
		UserID:    alice.ID,
		Name:      "phone",
		XrayEmail: "alice/phone",
		VLESSUUID: "11111111-1111-4111-8111-111111111111",
		SubToken:  "sub_tok_alice_phone",
		Status:    "active",
	}
	require.NoError(t, st.CreateSubscription(ctx, subPhone))

	subLaptop := &Subscription{
		UserID:    alice.ID,
		Name:      "laptop",
		XrayEmail: "alice/laptop",
		VLESSUUID: "22222222-2222-4222-8222-222222222222",
		SubToken:  "sub_tok_alice_laptop",
		Status:    "active",
	}
	require.NoError(t, st.CreateSubscription(ctx, subLaptop))

	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(5 * time.Minute)
	t2 := t0.Add(15 * time.Minute)

	// Record initial batch: includes IPv4-mapped IPv6, loopback (ignored), unknown email (ignored), missing node (NULL).
	affected, err := st.RecordSubscriptionIPObservations(ctx, []SubscriptionIPObservation{
		{XrayEmail: "alice/phone", IP: "::ffff:198.51.100.72", NodeID: node1.ID, ObservedAt: t0},
		{XrayEmail: "alice/phone", IP: "2001:db8::42", NodeID: node1.ID, ObservedAt: t1},
		{XrayEmail: "alice/laptop", IP: "203.0.113.88", NodeID: 999999, ObservedAt: t0},
		{XrayEmail: "alice/phone", IP: "127.0.0.1", NodeID: node1.ID, ObservedAt: t1},
		{XrayEmail: "unknown/sub", IP: "192.0.2.50", NodeID: node1.ID, ObservedAt: t1},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(3), affected)

	// Re-observe alice/phone on node2 at t2 -> seen_count increments, last_seen_at & last_node_id update, first_seen_at stays t0.
	affected, err = st.RecordSubscriptionIPObservations(ctx, []SubscriptionIPObservation{
		{XrayEmail: "alice/phone", IP: "198.51.100.72", NodeID: node2.ID, ObservedAt: t2},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected)

	// Heartbeat refresh on node2 at t2+1m -> advances last_seen_at WITHOUT incrementing seen_count.
	t3 := t2.Add(time.Minute)
	affected, err = st.RecordSubscriptionIPObservations(ctx, []SubscriptionIPObservation{
		{XrayEmail: "alice/phone", IP: "198.51.100.72", NodeID: node2.ID, ObservedAt: t3, Heartbeat: true},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected)

	// ListSubscriptionIPHistory for phone: ordered by last_seen_at DESC.
	phoneItems, phoneTotal, err := st.ListSubscriptionIPHistory(ctx, subPhone.ID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, phoneTotal)
	require.Len(t, phoneItems, 2)
	assert.Equal(t, "198.51.100.72", phoneItems[0].IP)
	assert.Equal(t, int64(2), phoneItems[0].SeenCount)
	assert.True(t, phoneItems[0].FirstSeenAt.Equal(t0))
	assert.True(t, phoneItems[0].LastSeenAt.Equal(t3))
	require.NotNil(t, phoneItems[0].LastNodeID)
	assert.Equal(t, node2.ID, *phoneItems[0].LastNodeID)
	assert.Equal(t, "edge-xr-2", phoneItems[0].LastNodeName)

	assert.Equal(t, "2001:db8::42", phoneItems[1].IP)
	assert.Equal(t, int64(1), phoneItems[1].SeenCount)

	// ListUserIPHistory aggregates across both phone and laptop subscriptions with pagination.
	userItems, userTotal, err := st.ListUserIPHistory(ctx, alice.ID, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, userTotal)
	require.Len(t, userItems, 2)
	assert.Equal(t, "phone", userItems[0].SubscriptionName)
	assert.Equal(t, "198.51.100.72", userItems[0].IP)

	page2, total2, err := st.ListUserIPHistory(ctx, alice.ID, 2, 2)
	require.NoError(t, err)
	assert.Equal(t, 3, total2)
	require.Len(t, page2, 1)
	assert.Equal(t, "laptop", page2[0].SubscriptionName)
	assert.Equal(t, "203.0.113.88", page2[0].IP)
	assert.Nil(t, page2[0].LastNodeID)
	assert.Empty(t, page2[0].LastNodeName)

	// Deleting node2 sets last_node_id = NULL without deleting history rows.
	require.NoError(t, st.DeleteNode(ctx, node2.ID))
	phoneAfterNodeDel, _, err := st.ListSubscriptionIPHistory(ctx, subPhone.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, phoneAfterNodeDel, 2)
	assert.Nil(t, phoneAfterNodeDel[0].LastNodeID)
	assert.Empty(t, phoneAfterNodeDel[0].LastNodeName)

	// Batched pruning deletes only entries with last_seen_at < cutoff.
	deleted, err := st.PruneSubscriptionIPHistoryBatched(ctx, t1.Add(time.Second), 1)
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted)

	remaining, remTotal, err := st.ListUserIPHistory(ctx, alice.ID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, remTotal)
	require.Len(t, remaining, 1)
	assert.Equal(t, "198.51.100.72", remaining[0].IP)
}
