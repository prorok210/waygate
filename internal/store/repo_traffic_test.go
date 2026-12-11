package store

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestMigration0014UpgradeFromV13SeedsExistingSeenXrayNodesAndCascades(t *testing.T) {
	ctx := context.Background()
	dbDir := filepath.Join(t.TempDir(), "db")
	require.NoError(t, os.MkdirAll(dbDir, 0o700))
	dbPath := filepath.Join(dbDir, "v13-upgrade.db")

	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.ExecContext(ctx, `PRAGMA foreign_keys = ON;`)
	require.NoError(t, err)

	migs, err := loadEmbeddedMigrations()
	require.NoError(t, err)
	for _, m := range migs {
		if m.version >= 14 {
			break
		}
		migSQL, readErr := fs.ReadFile(migrationsFS, "migrations/"+m.name)
		require.NoError(t, readErr)
		_, execErr := rawDB.ExecContext(ctx, string(migSQL))
		require.NoError(t, execErr)
		if m.version == 1 {
			_, execErr = rawDB.ExecContext(ctx, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
			require.NoError(t, execErr)
		}
		_, execErr = rawDB.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, "2026-12-01T00:00:00Z")
		require.NoError(t, execErr)
	}

	// Seed 4 nodes before migration 0014:
	// 1) xray node already seen -> MUST get needs_baseline_seed = 1
	// 2) xray node never seen (last_seen_at NULL) -> MUST NOT get seeded
	// 3) haproxy node already seen -> MUST NOT get seeded
	// 4) none node already seen -> MUST NOT get seeded
	_, err = rawDB.ExecContext(ctx, `
		INSERT INTO nodes(id, name, agent_addr, public_ipv4, core_type, enabled, last_seen_at, created_at, updated_at) VALUES
		(1, 'xray-live', '10.250.0.1:9223', '198.51.100.1', 'xray', 1, '2026-12-10T10:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z', '2026-12-10T10:00:00.000000000Z'),
		(2, 'xray-new',  '10.250.0.2:9223', '198.51.100.2', 'xray', 1, NULL, '2026-12-01T00:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z'),
		(3, 'ha-live',   '10.250.0.3:9223', '198.51.100.3', 'haproxy', 1, '2026-12-10T10:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z', '2026-12-10T10:00:00.000000000Z'),
		(4, 'none-live', '10.250.0.4:9223', '198.51.100.4', 'none', 1, '2026-12-10T10:00:00.000000000Z', '2026-12-01T00:00:00.000000000Z', '2026-12-10T10:00:00.000000000Z')`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())
	require.NoError(t, os.Chmod(dbPath, 0o600))

	st, err := Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ver, err := st.SchemaVersion(ctx)
	require.NoError(t, err)
	require.Equal(t, 14, ver)

	st1, ok1, err := st.GetNodeTrafficState(ctx, 1)
	require.NoError(t, err)
	assert.True(t, ok1)
	assert.True(t, st1.NeedsBaselineSeed)
	assert.Empty(t, st1.InstanceID)

	for _, id := range []int64{2, 3, 4} {
		_, ok, gerr := st.GetNodeTrafficState(ctx, id)
		require.NoError(t, gerr)
		assert.False(t, ok, "node %d should not have needs_baseline_seed", id)
	}

	// Verify ON DELETE CASCADE removes both node_traffic_state and node_traffic_baselines.
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	_, err = st.ApplyNodeTrafficBatch(ctx, []NodeTrafficBatchEntry{{
		NodeID:     1,
		Mode:       NodeTrafficModeCumulative,
		InstanceID: "inv-1",
		Counters: []TrafficCounterEntry{
			{Email: "alice/main#c1", UplinkBytes: 1000, DownlinkBytes: 2000},
		},
	}}, ApplyNodeTrafficBatchOptions{Now: now, ResolveSubscriptionEmail: testResolveChainEmail})
	require.NoError(t, err)

	baselines, err := st.ListNodeTrafficBaselines(ctx, 1)
	require.NoError(t, err)
	require.Len(t, baselines, 1)

	require.NoError(t, st.DeleteNode(ctx, 1))

	_, okAfter, err := st.GetNodeTrafficState(ctx, 1)
	require.NoError(t, err)
	assert.False(t, okAfter)
	baselinesAfter, err := st.ListNodeTrafficBaselines(ctx, 1)
	require.NoError(t, err)
	assert.Empty(t, baselinesAfter)
}

func TestApplyNodeTrafficBatchCumulativeEpochsIdleResetsAndChains(t *testing.T) {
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
