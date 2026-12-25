package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration0016_AccessGroupsDevicesAndSearch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	ver, err := s.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 24, ver)

	// Create prerequisite node, user, chain, and gateway.
	node := &Node{
		Name:             "edge-de",
		AgentAddr:        "198.51.100.10:9223",
		PublicIPv4:       "198.51.100.10",
		PublicDomain:     "edge-de.example.com",
		CoreType:         "xray",
		RealitySNI:       "cdn.example.com",
		RealityPublicKey: "test-pub-key",
		RealityShortID:   "01020304",
		Enabled:          true,
	}
	require.NoError(t, s.CreateNode(ctx, node))

	chain := &Chain{
		Name:       "de-direct",
		Label:      "Germany Direct",
		EntryPort:  443,
		EgressMode: "direct",
		Enabled:    true,
		Hops: []ChainHop{
			{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &node.ID},
		},
	}
	require.NoError(t, s.CreateChain(ctx, chain))

	user := &User{
		Username:    "alice_100%",
		DisplayName: "Alice Wonder",
		Status:      "active",
	}
	require.NoError(t, s.CreateUser(ctx, user))

	group := &AccessGroup{
		Name:                     "eu-squad",
		Description:              "EU routing group",
		DefaultTrafficLimitBytes: 50 << 30,
		DefaultResetStrategy:     "month",
		ChainIDs:                 []int64{chain.ID},
	}
	require.NoError(t, s.CreateAccessGroup(ctx, group))
	require.Positive(t, group.ID)

	sub := &Subscription{
		UserID:        user.ID,
		AccessGroupID: &group.ID,
		Name:          "phone-01",
		XrayEmail:     "alice/phone-01",
		VLESSUUID:     "11111111-1111-4111-8111-111111111111",
		SubToken:      "tok_migration_0016_0001",
		Status:        "active",
		MaxDevices:    2,
		HWIDMode:      HWIDModeEnforce,
	}
	require.NoError(t, s.CreateSubscription(ctx, sub))
	require.Equal(t, "eu-squad", sub.AccessGroupName)

	// Deleting an assigned access group must fail with ErrConflict (409).
	err = s.DeleteAccessGroup(ctx, group.ID)
	require.ErrorIs(t, err, ErrConflict)

	// Verify ClusterSnapshot includes access group chain links.
	snap, err := s.LoadClusterSnapshot(ctx)
	require.NoError(t, err)
	require.Len(t, snap.AccessGroupChains, 1)
	assert.Equal(t, group.ID, snap.AccessGroupChains[0].GroupID)
	assert.Equal(t, chain.ID, snap.AccessGroupChains[0].ChainID)

	// Verify HWID device binding enforce semantics (never store raw HWID).
	hash1 := sha256Hex("device-secret-one")
	hash2 := sha256Hex("device-secret-two")
	hash3 := sha256Hex("device-secret-three")
	t0 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

	res1, err := s.CheckAndRecordSubscriptionDevice(ctx, sub.SubToken, hash1, hash1[:8], "iPhone", "Happ/1.0", t0)
	require.NoError(t, err)
	assert.True(t, res1.Allowed)
	assert.True(t, res1.Created)
	assert.False(t, res1.Exceeded)
	assert.Equal(t, 1, res1.TotalDevices)

	// Re-seeing the same device updates last_seen_at without consuming a new slot.
	res1Again, err := s.CheckAndRecordSubscriptionDevice(ctx, sub.SubToken, hash1, hash1[:8], "", "Happ/1.1", t0.Add(time.Minute))
	require.NoError(t, err)
	assert.True(t, res1Again.Allowed)
	assert.False(t, res1Again.Created)
	assert.Equal(t, 1, res1Again.TotalDevices)
	assert.Equal(t, "Happ/1.1", res1Again.Device.UserAgent)

	res2, err := s.CheckAndRecordSubscriptionDevice(ctx, sub.SubToken, hash2, hash2[:8], "Mac", "Hiddify/2.0", t0.Add(2*time.Minute))
	require.NoError(t, err)
	assert.True(t, res2.Allowed)
	assert.Equal(t, 2, res2.TotalDevices)

	// Third distinct device is denied in enforce mode when max_devices=2.
	res3, err := s.CheckAndRecordSubscriptionDevice(ctx, sub.SubToken, hash3, hash3[:8], "Tablet", "v2rayNG/1.0", t0.Add(3*time.Minute))
	require.NoError(t, err)
	assert.False(t, res3.Allowed)
	assert.True(t, res3.Exceeded)
	assert.Equal(t, 2, res3.TotalDevices)

	counts, err := s.CountSubscriptionDevicesBySubIDs(ctx, []int64{sub.ID})
	require.NoError(t, err)
	assert.Equal(t, 2, counts[sub.ID])

	// Deleting one device frees a slot.
	devices, err := s.ListSubscriptionDevices(ctx, sub.ID)
	require.NoError(t, err)
	require.Len(t, devices, 2)
	require.NoError(t, s.DeleteSubscriptionDevice(ctx, sub.ID, devices[0].ID))

	res3After, err := s.CheckAndRecordSubscriptionDevice(ctx, sub.SubToken, hash3, hash3[:8], "Tablet", "v2rayNG/1.0", t0.Add(4*time.Minute))
	require.NoError(t, err)
	assert.True(t, res3After.Allowed)
	assert.True(t, res3After.Created)
	assert.Equal(t, 2, res3After.TotalDevices)

	// Search must escape SQL LIKE metacharacters cleanly.
	sr, err := s.Search(ctx, SearchOptions{
		Query:         "100%",
		Limit:         8,
		Nodes:         true,
		Chains:        true,
		Gateways:      true,
		Users:         true,
		Subscriptions: true,
	})
	require.NoError(t, err)
	require.Len(t, sr.Users, 1)
	assert.Equal(t, user.Username, sr.Users[0].Username)
	assert.Empty(t, sr.Nodes)
	assert.Empty(t, sr.Chains)

	// Subscription search must not match users.display_name unless Users scope is enabled.
	srSubOnly, err := s.Search(ctx, SearchOptions{
		Query:         "Alice Wonder",
		Limit:         8,
		Subscriptions: true,
		Users:         false,
	})
	require.NoError(t, err)
	assert.Empty(t, srSubOnly.Subscriptions, "display_name must not be searchable when Users=false")

	srWithUsers, err := s.Search(ctx, SearchOptions{
		Query:         "Alice Wonder",
		Limit:         8,
		Subscriptions: true,
		Users:         true,
	})
	require.NoError(t, err)
	require.Len(t, srWithUsers.Subscriptions, 1)
	assert.Equal(t, sub.Name, srWithUsers.Subscriptions[0].Name)

	// Clear assignment and verify delete succeeds.
	sub.AccessGroupID = nil
	require.NoError(t, s.UpdateSubscription(ctx, sub))
	require.NoError(t, s.DeleteAccessGroup(ctx, group.ID))
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
