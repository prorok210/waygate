package store

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testResolveChainEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	if email == "" {
		return "", false
	}
	lower := strings.ToLower(email)
	if strings.HasPrefix(lower, "egress-") || strings.HasPrefix(lower, "transit-") || strings.HasPrefix(lower, "chain-") {
		return "", false
	}
	if idx := strings.LastIndex(email, "#c"); idx > 0 {
		return email[:idx], true
	}
	return email, true
}

func createTrafficTestNodeAndSub(
	t *testing.T,
	st *Store,
	nodeName, username, subName string,
	limitBytes int64,
	resetStrategy string,
	createdAt time.Time,
) (*Node, *Subscription) {
	t.Helper()
	ctx := context.Background()

	node := &Node{
		Name:       nodeName,
		AgentAddr:  "10.250.0.10:9223",
		PublicIPv4: "198.51.100.10",
		CoreType:   "xray",
		Enabled:    true,
		CreatedAt:  createdAt,
		UpdatedAt:  createdAt,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	user, err := st.GetUserByUsername(ctx, username)
	if err != nil {
		user = &User{
			Username:  username,
			Status:    "active",
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		}
		require.NoError(t, st.CreateUser(ctx, user))
	}

	sub := &Subscription{
		UserID:               user.ID,
		Name:                 subName,
		XrayEmail:            username + "/" + subName,
		VLESSUUID:            "11111111-2222-4333-8444-" + padHex12(node.ID*1000+user.ID*10+int64(len(subName))),
		SubToken:             "tok-" + username + "-" + subName + "-" + nodeName,
		Status:               "active",
		TrafficLimitBytes:    limitBytes,
		TrafficUsedBytes:     0,
		TrafficResetStrategy: resetStrategy,
		CreatedAt:            createdAt,
		UpdatedAt:            createdAt,
	}
	require.NoError(t, st.CreateSubscription(ctx, sub))
	return node, sub
}

func padHex12(n int64) string {
	const hexChars = "0123456789abcdef"
	var out [12]byte
	for i := 11; i >= 0; i-- {
		out[i] = hexChars[n&0xf]
		n >>= 4
	}
	return string(out[:])
}

func TestNodeTrafficCascadeOnNodeDeleteAndConcurrentBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	node, sub := createTrafficTestNodeAndSub(t, st, "xray-live", "alice", "main", 0, "none", now)

	// Concurrent batches on the same node must serialize cleanly with exact cumulative totals.
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 1; i <= 6; i++ {
		wg.Add(1)
		go func(step int64) {
			defer wg.Done()
			_, berr := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
				NodeID:   node.ID,
				Mode:     NodeTrafficModeLegacy,
				Counters: []TrafficCounterEntry{{Email: "alice/main", UplinkBytes: 100 * step, DownlinkBytes: 50 * step}},
			}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
			if berr != nil {
				errCh <- berr
			}
		}(int64(i))
	}
	wg.Wait()
	close(errCh)
	for berr := range errCh {
		require.NoError(t, berr)
	}
	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	// Sum of 1..6 = 21; 21 * 150 = 3150.
	assert.Equal(t, int64(3150), gotSub.TrafficUsedBytes)

	// Verify ON DELETE CASCADE removes both node_traffic_state and node_traffic_baselines.
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 1000, DownlinkBytes: 2000},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	baselines, err := st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, baselines, 1)

	require.NoError(t, st.DeleteNode(ctx, node.ID))

	_, okAfter, err := st.GetNodeTrafficState(ctx, node.ID)
	require.NoError(t, err)
	assert.False(t, okAfter)
	baselinesAfter, err := st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, baselinesAfter)
}

func TestApplyNodeTrafficBatchCumulativeEpochsIdleResetsAndChains(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	t0 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	node, sub := createTrafficTestNodeAndSub(t, st, "exit-1", "alice", "main", 0, "none", t0)

	// 1. Initial cumulative poll on fresh node bills delta = cur and ignores protected transit users.
	t1 := t0.Add(15 * time.Second)
	res, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-a:100:1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 100, DownlinkBytes: 200},
			{Email: "alice/main#c2", UplinkBytes: 50, DownlinkBytes: 150},
			{Email: "egress-0", UplinkBytes: 999999, DownlinkBytes: 999999},
			{Email: "transit-relay", UplinkBytes: 888888, DownlinkBytes: 888888},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t1, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)
	assert.Equal(t, 1, res.AppliedNodes)
	assert.Zero(t, res.SkippedMissingNodes)

	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(500), gotSub.TrafficUsedBytes)

	baselines, err := st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, baselines, 2, "protected transit accounts must not be persisted in baselines")
	assert.Equal(t, "alice/main#c1", baselines[0].XrayEmail)
	assert.Equal(t, "alice/main#c2", baselines[1].XrayEmail)
	origC1Updated := baselines[0].UpdatedAt
	origC2Updated := baselines[1].UpdatedAt

	// 2. Idle poll (same totals, simulating agent restart with live Xray) -> delta 0 and zero row updates.
	t2 := t1.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-a:100:1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 100, DownlinkBytes: 200},
			{Email: "alice/main#c2", UplinkBytes: 50, DownlinkBytes: 150},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t2, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(500), gotSub.TrafficUsedBytes)
	baselines, err = st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	assert.True(t, baselines[0].UpdatedAt.Equal(origC1Updated), "unchanged baseline row must not be rewritten")
	assert.True(t, baselines[1].UpdatedAt.Equal(origC2Updated), "unchanged baseline row must not be rewritten")

	// 3. Remove chain #c1 from reported totals while #c2 increases by +40:
	//    only #c2 updates, #c1 baseline stays preserved, no false reset on #c2.
	t3 := t2.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-a:100:1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c2", UplinkBytes: 60, DownlinkBytes: 180},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t3, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(540), gotSub.TrafficUsedBytes)
	baselines, err = st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, baselines, 2)
	assert.True(t, baselines[0].UpdatedAt.Equal(origC1Updated), "#c1 row must remain untouched")
	assert.True(t, baselines[1].UpdatedAt.Equal(t3), "#c2 row must be updated")

	// 4. Transiently empty instance_id must NOT overwrite stored instance_id, and cur < prev bills cur.
	t4 := t3.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c2", UplinkBytes: 25, DownlinkBytes: 190}, // up decreased (delta=25), down increased (delta=10)
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t4, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotState, ok, err := st.GetNodeTrafficState(ctx, node.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "inv-a:100:1", gotState.InstanceID, "empty instance_id must not clobber stored instance_id")
	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(575), gotSub.TrafficUsedBytes)

	// 5. Manual statsquery -reset with unchanged non-empty instance_id (cur < prev) bills cur and lowers baseline.
	t5 := t4.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-a:100:1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c2", UplinkBytes: 10, DownlinkBytes: 20},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t5, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(605), gotSub.TrafficUsedBytes)

	// 6. Xray restart with empty counters immediately after restart: wipes old baselines and records new instance_id.
	t6 := t5.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-b:200:2",
		Counters:   nil,
	}}, ApplyNodeTrafficBatchOptions{Now: t6, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotState, ok, err = st.GetNodeTrafficState(ctx, node.ID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "inv-b:200:2", gotState.InstanceID)
	baselines, err = st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	assert.Empty(t, baselines)

	// 7. Xray restart where new counters already exceed previous epoch (cur >= prev): bills full cur.
	t7 := t6.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-b:200:2",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 100, DownlinkBytes: 100},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t7, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	t8 := t7.Add(15 * time.Second)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-c:300:3",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 500, DownlinkBytes: 600}, // cur >= prev (100/100)
		},
	}}, ApplyNodeTrafficBatchOptions{Now: t8, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	// 605 + 200 (t7) + 1100 (t8 full cur on new epoch) = 1905
	assert.Equal(t, int64(1905), gotSub.TrafficUsedBytes)
}

func TestApplyNodeTrafficBatchSubscriptionRecreateSameEmailDoesNotRebillOldXrayStats(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	t0 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	node, sub1 := createTrafficTestNodeAndSub(t, st, "exit-reuse", "bob", "phone", 0, "none", t0)

	// Old subscription accumulates 1000 bytes in Xray (instance inv-1).
	_, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-1",
		Counters:   []TrafficCounterEntry{{Email: "bob/phone#c1", UplinkBytes: 400, DownlinkBytes: 600}},
	}}, ApplyNodeTrafficBatchOptions{Now: t0.Add(15 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	// Delete subscription and recreate a new subscription reusing the same xray_email ("bob/phone").
	require.NoError(t, st.DeleteSubscription(ctx, sub1.ID))
	sub2 := &Subscription{
		UserID:               sub1.UserID,
		Name:                 "phone",
		XrayEmail:            "bob/phone",
		VLESSUUID:            "22222222-2222-4333-8444-000000000099",
		SubToken:             "tok-bob-phone-new",
		Status:               "active",
		TrafficResetStrategy: "none",
		CreatedAt:            t0.Add(30 * time.Second),
		UpdatedAt:            t0.Add(30 * time.Second),
	}
	require.NoError(t, st.CreateSubscription(ctx, sub2))

	// Xray was NOT restarted so its counter continues from 400/600 -> 450/650 (+100 new bytes).
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-1",
		Counters:   []TrafficCounterEntry{{Email: "bob/phone#c1", UplinkBytes: 450, DownlinkBytes: 650}},
	}}, ApplyNodeTrafficBatchOptions{Now: t0.Add(45 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotSub2, err := st.GetSubscriptionByID(ctx, sub2.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(100), gotSub2.TrafficUsedBytes, "new subscription must only be billed incremental bytes")
}

func TestApplyNodeTrafficBatchAtomicQuotasStatusDeletedNodeRollbackAndLegacyBootstrap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	day1 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 11, 0, 5, 0, 0, time.UTC)

	node1, limitedSub := createTrafficTestNodeAndSub(t, st, "node-1", "limited", "main", 1000, "day", day1)
	limitedSub.Status = "limited"
	limitedSub.TrafficUsedBytes = 1200
	limitedSub.LastResetAt = &day1
	require.NoError(t, st.UpdateSubscription(ctx, limitedSub))

	node2, disabledSub := createTrafficTestNodeAndSub(t, st, "node-2", "disabled", "main", 1000, "day", day1)
	disabledSub.Status = "disabled"
	disabledSub.TrafficUsedBytes = 1200
	disabledSub.LastResetAt = &day1
	require.NoError(t, st.UpdateSubscription(ctx, disabledSub))

	_, activeSub := createTrafficTestNodeAndSub(t, st, "node-3", "active", "main", 500, "none", day1)
	expAt := day2.Add(-time.Minute)
	_, expiringSub := createTrafficTestNodeAndSub(t, st, "node-4", "expiring", "main", 0, "none", day1)
	expiringSub.ExpireAt = &expAt
	require.NoError(t, st.UpdateSubscription(ctx, expiringSub))

	// 1. Legacy poll on node2 marks needs_baseline_seed = 1 and applies legacy deltas atomically
	//    alongside cumulative node1 and a concurrently deleted node (ID 999999).
	res, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{
		{
			NodeID:     999999, // concurrently deleted node -> skipped without rolling back batch
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "inv-gone",
			Counters:   []TrafficCounterEntry{{Email: "active/main#c1", UplinkBytes: 99999}},
		},
		{
			NodeID:     node1.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "inv-1",
			Counters: []TrafficCounterEntry{
				{Email: "limited/main#c1", UplinkBytes: 100, DownlinkBytes: 150},
				{Email: "active/main#c1", UplinkBytes: 200, DownlinkBytes: 100},
			},
		},
		{
			NodeID:               node2.ID,
			Mode:                 NodeTrafficModeLegacy,
			MarkBaselineSeedNeed: true,
			Counters: []TrafficCounterEntry{
				{Email: "active/main#c2", UplinkBytes: 100, DownlinkBytes: 150},
			},
		},
	}, ApplyNodeTrafficBatchOptions{Now: day2, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)
	assert.True(t, res.ActiveStatusChanged)
	assert.Equal(t, 2, res.AppliedNodes)
	assert.Equal(t, 1, res.SkippedMissingNodes)

	gotLimited, err := st.GetSubscriptionByID(ctx, limitedSub.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", gotLimited.Status, "UTC reset must atomically re-activate limited subscription")
	assert.Equal(t, int64(250), gotLimited.TrafficUsedBytes)
	require.NotNil(t, gotLimited.LastResetAt)
	assert.True(t, gotLimited.LastResetAt.Equal(day2))

	gotDisabled, err := st.GetSubscriptionByID(ctx, disabledSub.ID)
	require.NoError(t, err)
	assert.Equal(t, "disabled", gotDisabled.Status, "manually disabled subscription must never auto-enable")
	assert.Zero(t, gotDisabled.TrafficUsedBytes)

	gotActive, err := st.GetSubscriptionByID(ctx, activeSub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(550), gotActive.TrafficUsedBytes)
	assert.Equal(t, "limited", gotActive.Status, "combined cumulative + legacy traffic must auto-limit subscription")

	gotExpiring, err := st.GetSubscriptionByID(ctx, expiringSub.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", gotExpiring.Status)

	// Verify node2 now has needs_baseline_seed = 1 so upgrading node2 to cumulative does NOT double-bill.
	st2, ok2, err := st.GetNodeTrafficState(ctx, node2.ID)
	require.NoError(t, err)
	require.True(t, ok2)
	assert.True(t, st2.NeedsBaselineSeed)

	// 2. First cumulative poll on upgraded node2 seeds 50_000 bytes with delta = 0.
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node2.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-2",
		Counters:   []TrafficCounterEntry{{Email: "active/main#c2", UplinkBytes: 20000, DownlinkBytes: 30000}},
	}}, ApplyNodeTrafficBatchOptions{Now: day2.Add(15 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotActive, err = st.GetSubscriptionByID(ctx, activeSub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(550), gotActive.TrafficUsedBytes, "seed poll must not add historical Xray totals")
	st2After, ok2, err := st.GetNodeTrafficState(ctx, node2.ID)
	require.NoError(t, err)
	require.True(t, ok2)
	assert.False(t, st2After.NeedsBaselineSeed)
	assert.Equal(t, "inv-2", st2After.InstanceID)

	// 3. Subsequent cumulative poll on node2 bills exact incremental delta (+75).
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node2.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-2",
		Counters:   []TrafficCounterEntry{{Email: "active/main#c2", UplinkBytes: 20025, DownlinkBytes: 30050}},
	}}, ApplyNodeTrafficBatchOptions{Now: day2.Add(30 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotActive, err = st.GetSubscriptionByID(ctx, activeSub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(625), gotActive.TrafficUsedBytes)

	// 4. Transaction rollback (canceled ctx) leaves both baselines and subscriptions unchanged; retry bills once.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, err = st.ApplyNodeTrafficBatch(canceledCtx, []NodeTrafficBatchEntry{{
		NodeID:     node2.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-2",
		Counters:   []TrafficCounterEntry{{Email: "active/main#c2", UplinkBytes: 20125, DownlinkBytes: 30150}},
	}}, ApplyNodeTrafficBatchOptions{Now: day2.Add(45 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.Error(t, err)

	gotActive, err = st.GetSubscriptionByID(ctx, activeSub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(625), gotActive.TrafficUsedBytes, "rolled-back batch must not modify subscription traffic")
	baselines2, err := st.ListNodeTrafficBaselines(ctx, node2.ID)
	require.NoError(t, err)
	require.Len(t, baselines2, 1)
	assert.Equal(t, int64(20025), baselines2[0].UplinkBytes, "rolled-back batch must not advance baselines")

	// Retry with same cumulative payload succeeds and bills exact +200 once.
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node2.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-2",
		Counters:   []TrafficCounterEntry{{Email: "active/main#c2", UplinkBytes: 20125, DownlinkBytes: 30150}},
	}}, ApplyNodeTrafficBatchOptions{Now: day2.Add(60 * time.Second), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	gotActive, err = st.GetSubscriptionByID(ctx, activeSub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(825), gotActive.TrafficUsedBytes)
}

func TestConcurrentCumulativeTrafficBaselineReconciliation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	t0 := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	nodeA, sub := createTrafficTestNodeAndSub(t, st, "cumul-node-a", "alice", "laptop", 0, "none", t0)

	// 1. Duplicate concurrent cumulative polls for the same node and counter snapshot
	//    must bill exactly once (idempotent baseline reconciliation under FOR UPDATE node row lock).
	const dupWorkers = 8
	startCh := make(chan struct{})
	errCh := make(chan error, dupWorkers)
	var wg sync.WaitGroup
	for range dupWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startCh
			_, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
				NodeID:     nodeA.ID,
				Mode:       NodeTrafficModeCumulative,
				InstanceID: "inv-race-1",
				Counters: []TrafficCounterEntry{
					{Email: "alice/laptop#c1", UplinkBytes: 500, DownlinkBytes: 700},
				},
			}}, ApplyNodeTrafficBatchOptions{
				Now:                      t0.Add(10 * time.Second),
				ResolveSubscriptionEmail: testResolveChainEmail,
			})
			errCh <- err
		}()
	}
	close(startCh)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1200), gotSub.TrafficUsedBytes, "duplicate concurrent cumulative snapshots must bill once")

	// 2. Concurrent cumulative polls across 4 distinct nodes for the same subscription
	//    must accumulate all deltas atomically without lost updates.
	extraNodes := make([]*Node, 4)
	for i := range extraNodes {
		n := &Node{
			Name:       "cumul-extra-" + string(rune('a'+i)),
			AgentAddr:  "10.250.0." + string(rune('2'+i)) + ":9223",
			PublicIPv4: "198.51.100." + string(rune('2'+i)),
			Enabled:    true,
		}
		require.NoError(t, st.CreateNode(ctx, n))
		extraNodes[i] = n
	}

	startCh2 := make(chan struct{})
	errCh2 := make(chan error, len(extraNodes))
	for i, n := range extraNodes {
		wg.Add(1)
		go func(idx int, nodeID int64) {
			defer wg.Done()
			<-startCh2
			_, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
				NodeID:     nodeID,
				Mode:       NodeTrafficModeCumulative,
				InstanceID: "inv-extra",
				Counters: []TrafficCounterEntry{
					{Email: "alice/laptop#c1", UplinkBytes: int64(100 + idx*10), DownlinkBytes: int64(200 - idx*10)},
				},
			}}, ApplyNodeTrafficBatchOptions{
				Now:                      t0.Add(20 * time.Second),
				ResolveSubscriptionEmail: testResolveChainEmail,
			})
			errCh2 <- err
		}(i, n.ID)
	}
	close(startCh2)
	wg.Wait()
	close(errCh2)
	for err := range errCh2 {
		require.NoError(t, err)
	}

	gotSub, err = st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1200+4*300), gotSub.TrafficUsedBytes)
}

func TestApplyNodeTrafficBatchLocksOnlyCandidateSubscriptionsAndOrdersNodes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	node1, subA := createTrafficTestNodeAndSub(t, st, "lock-node-1", "alice-lock", "main", 0, "none", now)
	node2, subB := createTrafficTestNodeAndSub(t, st, "lock-node-2", "bob-lock", "main", 0, "none", now)

	// Also create a subscription that is already due for expiry to verify zero-delta candidate selection still locks & expires it.
	past := now.Add(-1 * time.Hour)
	_, subExpiring := createTrafficTestNodeAndSub(t, st, "lock-node-3", "carol-lock", "expiring", 0, "none", now)
	subExpiring.ExpireAt = &past
	require.NoError(t, st.UpdateSubscription(ctx, subExpiring))

	// Hold an exclusive row lock on unrelated subB in a separate PG transaction.
	lockTx, err := st.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = lockTx.Rollback(ctx) }()

	var lockedID int64
	require.NoError(t, lockTx.QueryRow(ctx, `SELECT id FROM subscriptions WHERE id = $1 FOR UPDATE`, subB.ID).Scan(&lockedID))
	require.Equal(t, subB.ID, lockedID)

	// Unsorted node order [node2, node1] updating only subA must complete immediately without blocking on subB.
	batchCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	res, err := st.ApplyNodeTrafficBatch(batchCtx, []NodeTrafficBatchEntry{
		{
			NodeID:   node2.ID,
			Mode:     NodeTrafficModeLegacy,
			Counters: []TrafficCounterEntry{{Email: subA.XrayEmail + "#c1", UplinkBytes: 300, DownlinkBytes: 400}},
		},
		{
			NodeID:   node1.ID,
			Mode:     NodeTrafficModeLegacy,
			Counters: []TrafficCounterEntry{{Email: subA.XrayEmail + "#c1", UplinkBytes: 100, DownlinkBytes: 200}},
		},
	}, ApplyNodeTrafficBatchOptions{
		Now:                      now,
		ResolveSubscriptionEmail: testResolveChainEmail,
	})
	require.NoError(t, err, "ApplyNodeTrafficBatch must not lock unrelated subscription subB")
	assert.True(t, res.ActiveStatusChanged)
	assert.Equal(t, 2, res.AppliedNodes)

	gotA, err := st.GetSubscriptionByID(ctx, subA.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), gotA.TrafficUsedBytes)

	gotExp, err := st.GetSubscriptionByID(ctx, subExpiring.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", gotExp.Status)

	// Zero-delta batch with no remaining candidates must also complete without blocking on subB.
	batchCtx2, cancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer cancel2()
	res2, err := st.ApplyNodeTrafficBatch(batchCtx2, nil, ApplyNodeTrafficBatchOptions{
		Now:                      now,
		ResolveSubscriptionEmail: testResolveChainEmail,
	})
	require.NoError(t, err)
	assert.False(t, res2.ActiveStatusChanged)
	assert.Zero(t, res2.AppliedNodes)
}

func TestInsertMetricSamplesBatchCopy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	node1 := &Node{Name: "copy-m1", AgentAddr: "10.250.0.21:9223", PublicIPv4: "198.51.100.21", Enabled: true}
	node2 := &Node{Name: "copy-m2", AgentAddr: "10.250.0.22:9223", PublicIPv4: "198.51.100.22", Enabled: true}
	require.NoError(t, st.CreateNode(ctx, node1))
	require.NoError(t, st.CreateNode(ctx, node2))

	// Empty slice is a no-op.
	require.NoError(t, st.InsertMetricSamples(ctx, nil))

	// Invalid sample rejected before COPY.
	err := st.InsertMetricSamples(ctx, []MetricSample{
		{NodeID: node1.ID, TS: now.Unix(), CPUPct: 10},
		{NodeID: 0, TS: now.Unix(), CPUPct: 20},
	})
	require.ErrorIs(t, err, ErrInvalidInput)

	samples := []MetricSample{
		{
			NodeID: node1.ID, TS: now.Unix(), CPUPct: 12.5,
			MemUsedBytes: 1024, MemTotalBytes: 4096,
			NetRxBps: 500, NetTxBps: 700, DiskUsedPct: 33.2, Load1: 0.4, XrayUp: true, ActiveUsers: 3,
		},
		{
			NodeID: node1.ID, TS: now.Unix() + 15, CPUPct: 22.5,
			MemUsedBytes: 2048, MemTotalBytes: 4096,
			NetRxBps: 900, NetTxBps: 1100, DiskUsedPct: 34.0, Load1: 0.8, XrayUp: false, ActiveUsers: 5,
		},
		{
			NodeID: node2.ID, TS: now.Unix(), CPUPct: 55.0,
			MemUsedBytes: 3072, MemTotalBytes: 8192,
			NetRxBps: 1500, NetTxBps: 2500, DiskUsedPct: 41.0, Load1: 1.2, XrayUp: true, ActiveUsers: 8,
		},
	}
	require.NoError(t, st.InsertMetricSamples(ctx, samples))

	got1, err := st.ListMetricSamples(ctx, node1.ID, now.Unix(), now.Unix()+60)
	require.NoError(t, err)
	require.Len(t, got1, 2)
	assert.InDelta(t, 12.5, got1[0].CPUPct, 1e-6)
	assert.True(t, got1[0].XrayUp)
	assert.Equal(t, 3, got1[0].ActiveUsers)
	assert.InDelta(t, 22.5, got1[1].CPUPct, 1e-6)
	assert.False(t, got1[1].XrayUp)

	got2, err := st.ListMetricSamples(ctx, node2.ID, now.Unix(), now.Unix()+60)
	require.NoError(t, err)
	require.Len(t, got2, 1)
	assert.Equal(t, int64(3072), got2[0].MemUsedBytes)
	assert.Equal(t, 8, got2[0].ActiveUsers)

	// Non-existent FK node fails cleanly.
	err = st.InsertMetricSamples(ctx, []MetricSample{
		{NodeID: 999999, TS: now.Unix(), CPUPct: 10},
	})
	require.Error(t, err)
}

func TestWithTopologyTxCanceledContextUnlocksCleanly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	// Cancel ctx inside WithTopologyTx to trigger rollback on a canceled context;
	// rollbackTxDetached must abort the PG tx before pg_advisory_unlock runs.
	txCtx, cancel := context.WithCancel(ctx)
	err := st.WithTopologyTx(txCtx, func(cbCtx context.Context, ttx *TopologyTx) error {
		_, lerr := ttx.LoadSnapshot(cbCtx)
		require.NoError(t, lerr)
		cancel()
		return cbCtx.Err()
	})
	require.ErrorIs(t, err, context.Canceled)

	// Subsequent WithTopologyTx must immediately acquire the advisory lock and commit cleanly.
	nextCtx, nextCancel := context.WithTimeout(ctx, 2*time.Second)
	defer nextCancel()
	err = st.WithTopologyTx(nextCtx, func(cbCtx context.Context, ttx *TopologyTx) error {
		snap, lerr := ttx.LoadSnapshot(cbCtx)
		require.NoError(t, lerr)
		require.NotNil(t, snap)
		return nil
	})
	require.NoError(t, err)
}

func TestApplyNodeTrafficBatchBulkMultiNodeQuotaAndConcurrent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	n1, sub1 := createTrafficTestNodeAndSub(t, st, "bulk-n1", "u1", "main", 500, "day", now.Add(-48*time.Hour))
	n2, sub2 := createTrafficTestNodeAndSub(t, st, "bulk-n2", "u2", "main", 0, "none", now)

	// Verify migration 0014 partial indexes exist on subscriptions.
	var idxCount int
	err := st.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM pg_indexes
		WHERE schemaname = current_schema()
		  AND tablename = 'subscriptions'
		  AND indexname IN (
		    'idx_subscriptions_active_expire_at',
		    'idx_subscriptions_reset_strategy',
		    'idx_subscriptions_active_quota_breached'
		  )`).Scan(&idxCount)
	require.NoError(t, err)
	assert.Equal(t, 3, idxCount)

	// Pre-populate stale usage on sub1 to verify daily UTC reset runs before adding delta.
	require.NoError(t, st.AddSubscriptionTraffic(ctx, sub1.ID, 400))

	res, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{
		{
			NodeID:     n1.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i1",
			Counters: []TrafficCounterEntry{
				{Email: sub1.XrayEmail + "#c1", UplinkBytes: 300, DownlinkBytes: 250},
				{Email: sub2.XrayEmail, UplinkBytes: 100, DownlinkBytes: 50},
			},
		},
		{
			NodeID:     n2.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i2",
			Counters: []TrafficCounterEntry{
				{Email: sub2.XrayEmail, UplinkBytes: 40, DownlinkBytes: 60},
			},
		},
	}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)
	assert.Equal(t, 2, res.AppliedNodes)
	assert.True(t, res.ActiveStatusChanged)
	assert.Equal(t, []string{sub1.XrayEmail}, res.DeactivatedEmails)
	assert.Equal(t, []string{sub1.SubToken}, res.DeactivatedTokens)

	got1, err := st.GetSubscriptionByID(ctx, sub1.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(550), got1.TrafficUsedBytes)
	assert.Equal(t, "limited", got1.Status)
	require.NotNil(t, got1.LastResetAt)

	got2, err := st.GetSubscriptionByID(ctx, sub2.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(250), got2.TrafficUsedBytes)
	assert.Equal(t, "active", got2.Status)

	// Concurrent batches across DIFFERENT nodes touching the same subscription sum exactly with zero deadlocks.
	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, berr := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
			NodeID:     n1.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i1",
			Counters:   []TrafficCounterEntry{{Email: sub2.XrayEmail, UplinkBytes: 200, DownlinkBytes: 150}},
		}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
		errCh <- berr
	}()
	go func() {
		defer wg.Done()
		_, berr := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
			NodeID:     n2.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i2",
			Counters:   []TrafficCounterEntry{{Email: sub2.XrayEmail, UplinkBytes: 140, DownlinkBytes: 160}},
		}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
		errCh <- berr
	}()
	wg.Wait()
	close(errCh)
	for berr := range errCh {
		require.NoError(t, berr)
	}
	got2After, err := st.GetSubscriptionByID(ctx, sub2.ID)
	require.NoError(t, err)
	// Previous 250 + n1 delta (200) + n2 delta (200) = 650.
	assert.Equal(t, int64(650), got2After.TrafficUsedBytes)
}

func TestPruneIPChecksBatched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	node := &Node{
		Name:       "ip-prune-node",
		AgentAddr:  "10.250.0.20:9223",
		PublicIPv4: "198.51.100.20",
		CoreType:   "xray",
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, st.CreateNode(ctx, node))

	for i := range 7 {
		require.NoError(t, st.InsertIPCheck(ctx, &IPCheck{
			NodeID:    node.ID,
			IP:        "198.51.100.20",
			Family:    "ipv4",
			Port:      443,
			OK:        true,
			CheckedAt: now.Add(-time.Duration(10+i) * time.Hour),
		}))
	}
	require.NoError(t, st.InsertIPCheck(ctx, &IPCheck{
		NodeID:    node.ID,
		IP:        "198.51.100.20",
		Family:    "ipv4",
		Port:      443,
		OK:        true,
		CheckedAt: now.Add(-1 * time.Hour),
	}))

	deleted, err := st.PruneIPChecksBatched(ctx, now.Add(-6*time.Hour), 3)
	require.NoError(t, err)
	assert.Equal(t, int64(7), deleted)

	remaining, err := st.ListIPChecks(ctx, node.ID, 20)
	require.NoError(t, err)
	assert.Len(t, remaining, 1)
}

func TestApplyNodeTrafficBatchDuplicateNodeIDResetInBatch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := openTestStore(t)

	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	node, sub := createTrafficTestNodeAndSub(t, st, "dup-reset-node", "dup", "main", 0, "none", now)

	// Seed an initial baseline under instance i1 with stale user "old/main".
	_, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     node.ID,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "i1",
		Counters: []TrafficCounterEntry{
			{Email: sub.XrayEmail, UplinkBytes: 100, DownlinkBytes: 200},
			{Email: "old/main", UplinkBytes: 50, DownlinkBytes: 50},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	// Single batch containing two entries for the SAME NodeID:
	// entry 1 advances i1 baseline (+100/+100 = +200 total),
	// entry 2 starts new epoch i2 (+40/+60 = +100 total) and must DELETE stale i1 baselines.
	res, err := st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{
		{
			NodeID:     node.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i1",
			Counters: []TrafficCounterEntry{
				{Email: sub.XrayEmail, UplinkBytes: 200, DownlinkBytes: 300},
			},
		},
		{
			NodeID:     node.ID,
			Mode:       NodeTrafficModeCumulative,
			InstanceID: "i2",
			Counters: []TrafficCounterEntry{
				{Email: sub.XrayEmail, UplinkBytes: 40, DownlinkBytes: 60},
			},
		},
	}, ApplyNodeTrafficBatchOptions{Now: now.Add(time.Minute), ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)
	assert.Equal(t, 2, res.AppliedNodes)

	gotSub, err := st.GetSubscriptionByID(ctx, sub.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(600), gotSub.TrafficUsedBytes)

	baselines, err := st.ListNodeTrafficBaselines(ctx, node.ID)
	require.NoError(t, err)
	require.Len(t, baselines, 1, "reset in duplicate-NodeID batch must delete stale baselines from earlier epoch")
	assert.Equal(t, sub.XrayEmail, baselines[0].XrayEmail)
	assert.Equal(t, int64(40), baselines[0].UplinkBytes)
	assert.Equal(t, int64(60), baselines[0].DownlinkBytes)
}
