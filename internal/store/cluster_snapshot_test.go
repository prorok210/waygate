package store

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type snapshotRoundTripTracer struct {
	batchCalls  atomic.Int64
	selectCalls atomic.Int64
}

func (tr *snapshotRoundTripTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(data.SQL)), "SELECT") {
		tr.selectCalls.Add(1)
	}
	return ctx
}

func (tr *snapshotRoundTripTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (tr *snapshotRoundTripTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	tr.batchCalls.Add(1)
	return ctx
}

func (tr *snapshotRoundTripTracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {
}

func (tr *snapshotRoundTripTracer) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}

func openTracedTestStore(t testing.TB, tracer *snapshotRoundTripTracer) *Store {
	t.Helper()
	dsn := newTestSchemaDSN(t)
	// Reuse Open to apply migrations cleanly, then attach tracer on a fresh pool.
	migrated, err := Open(context.Background(), OpenOptions{
		DSN:            dsn,
		MaxConns:       4,
		MinConns:       0,
		ConnectTimeout: 10 * time.Second,
		AutoMigrate:    true,
	})
	require.NoError(t, err)
	require.NoError(t, migrated.Close())

	poolCfg, _, err := buildPoolConfig(OpenOptions{
		DSN:            dsn,
		MaxConns:       4,
		MinConns:       0,
		ConnectTimeout: 10 * time.Second,
	})
	require.NoError(t, err)
	poolCfg.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	require.NoError(t, err)
	st := &Store{pool: pool}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// loadClusterSnapshotSequential mirrors the pre-batching 10-query implementation
// to prove identical snapshot results and compare benchmark latency/allocs.
func loadClusterSnapshotSequential(ctx context.Context, q pgQuerier) (*ClusterSnapshot, error) {
	nodes, err := seqListNodes(ctx, q)
	if err != nil {
		return nil, err
	}
	subs, err := seqListSubscriptions(ctx, q)
	if err != nil {
		return nil, err
	}
	chains, err := seqListChains(ctx, q)
	if err != nil {
		return nil, err
	}
	gateways, err := seqListGateways(ctx, q)
	if err != nil {
		return nil, err
	}
	subChains, err := listSubscriptionChainsQuery(ctx, q, "")
	if err != nil {
		return nil, err
	}
	groupChains, err := listAllAccessGroupChainsQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	mirrors, err := seqListMirrors(ctx, q)
	if err != nil {
		return nil, err
	}
	routingProfiles, err := listRoutingProfilesQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	nodeRoutingProfiles, err := listAllNodeRoutingProfilesQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	return &ClusterSnapshot{
		Nodes:               nodes,
		Subscriptions:       subs,
		Chains:              chains,
		Gateways:            gateways,
		SubscriptionChains:  subChains,
		AccessGroupChains:   groupChains,
		Mirrors:             mirrors,
		RoutingProfiles:     routingProfiles,
		NodeRoutingProfiles: nodeRoutingProfiles,
	}, nil
}

func seqListNodes(ctx context.Context, q pgQuerier) ([]Node, error) {
	rows, err := q.Query(ctx, `SELECT `+nodeSelectColumns+` FROM nodes ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *n)
	}
	return out, rows.Err()
}

func seqListSubscriptions(ctx context.Context, q pgQuerier) ([]Subscription, error) {
	rows, err := q.Query(ctx, `SELECT `+subscriptionSelectColumns+subscriptionFromJoin+` ORDER BY u.username ASC, s.name ASC, s.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sub)
	}
	return out, rows.Err()
}

func seqListChains(ctx context.Context, q pgQuerier) ([]Chain, error) {
	rows, err := q.Query(ctx, `SELECT `+chainSelectColumns+` FROM chains c ORDER BY c.name ASC, c.id ASC`)
	if err != nil {
		return nil, err
	}
	var out []Chain
	for rows.Next() {
		c, err := scanChain(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := hydrateChainsHops(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func seqListGateways(ctx context.Context, q pgQuerier) ([]ExternalGateway, error) {
	rows, err := q.Query(ctx, `SELECT `+externalGatewaySelectColumns+` FROM external_gateways ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExternalGateway
	for rows.Next() {
		gw, err := scanExternalGateway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *gw)
	}
	return out, rows.Err()
}

func seqListMirrors(ctx context.Context, q pgQuerier) ([]SubscriptionMirror, error) {
	rows, err := q.Query(ctx, `SELECT `+mirrorSelectColumns+` FROM subscription_mirrors m JOIN nodes n ON n.id = m.node_id ORDER BY m.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SubscriptionMirror, 0)
	for rows.Next() {
		item, err := scanSubscriptionMirror(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func seedClusterSnapshotFixture(t testing.TB, st *Store, nodeCount, subCount, chainCount int) {
	t.Helper()
	ctx := context.Background()

	nodes := make([]*Node, 0, nodeCount)
	for i := range nodeCount {
		core := "xray"
		if i%3 == 1 {
			core = "haproxy"
		}
		n := &Node{
			Name:             fmt.Sprintf("snap-node-%02d", i),
			AgentAddr:        fmt.Sprintf("192.0.2.%d:9223", (i%200)+10),
			PublicIPv4:       fmt.Sprintf("192.0.2.%d", (i%200)+10),
			CoreType:         core,
			ConfigMode:       "managed",
			Enabled:          i%5 != 0,
			RealitySNI:       "cdn.example.com",
			RealityPublicKey: "test-pub-key",
			RealityShortID:   "01020304",
		}
		require.NoError(t, st.CreateNode(ctx, n))
		nodes = append(nodes, n)
	}

	gw := &ExternalGateway{
		Name:        "snap-gw-1",
		Protocol:    "vless",
		ConfigEnc:   "v1:placeholder",
		SummaryJSON: `{"host":"203.0.113.50","port":443}`,
	}
	require.NoError(t, st.CreateExternalGateway(ctx, gw))

	chains := make([]*Chain, 0, chainCount)
	for i := range chainCount {
		c := &Chain{
			Name:       fmt.Sprintf("snap-chain-%02d", i),
			Label:      fmt.Sprintf("Chain %d", i),
			EntryPort:  443 + i,
			EgressMode: "direct",
			Enabled:    true,
		}
		if len(nodes) > 0 {
			nodeID := nodes[i%len(nodes)].ID
			c.Hops = []ChainHop{{HopOrder: 0, Kind: ChainHopKindNode, NodeID: &nodeID}}
			if i%2 == 0 && len(nodes) > 1 {
				nextID := nodes[(i+1)%len(nodes)].ID
				c.Hops = append(c.Hops, ChainHop{
					HopOrder:    1,
					Kind:        ChainHopKindNode,
					NodeID:      &nextID,
					TransitUUID: fmt.Sprintf("22222222-2222-4222-8222-%012d", i+1),
				})
			} else if i == chainCount-1 {
				c.EgressMode = "gateway"
				c.GatewayID = &gw.ID
			}
		}
		require.NoError(t, st.CreateChain(ctx, c))
		chains = append(chains, c)
	}

	group := &AccessGroup{
		Name:                     "snap-group-1",
		Description:              "Snapshot group",
		DefaultTrafficLimitBytes: 10 << 30,
		DefaultResetStrategy:     "month",
	}
	if len(chains) > 0 {
		group.ChainIDs = []int64{chains[0].ID}
	}
	require.NoError(t, st.CreateAccessGroup(ctx, group))

	for i := range subCount {
		u := &User{
			Username:    fmt.Sprintf("snap-user-%03d", i),
			DisplayName: fmt.Sprintf("User %d", i),
			Status:      "active",
		}
		require.NoError(t, st.CreateUser(ctx, u))
		sub := &Subscription{
			UserID:        u.ID,
			AccessGroupID: &group.ID,
			Name:          "default",
			XrayEmail:     fmt.Sprintf("snap-%03d@example.com", i),
			VLESSUUID:     fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
			SubToken:      fmt.Sprintf("tok_snap_%08d", i),
			Status:        "active",
			MaxDevices:    2,
			HWIDMode:      HWIDModeOff,
		}
		require.NoError(t, st.CreateSubscription(ctx, sub))
		if len(chains) > 0 {
			require.NoError(t, st.SetSubscriptionChains(ctx, sub.ID, []SubscriptionChain{
				{ChainID: chains[i%len(chains)].ID, ClientUUID: fmt.Sprintf("11111111-1111-4111-8111-%012d", i+1)},
			}))
		}
	}

	rpXray := &RoutingProfile{
		Name:      "snap-rp-xray",
		CoreType:  "xray",
		RulesJSON: `[{"action":"block","domains":["ads.example.com"]}]`,
		Enabled:   true,
	}
	rpHA := &RoutingProfile{
		Name:      "snap-rp-ha",
		CoreType:  "haproxy",
		RulesJSON: `[{"action":"reject","source_cidrs":["203.0.113.0/24"]}]`,
		Enabled:   true,
	}
	rpUnused := &RoutingProfile{
		Name:      "snap-rp-unused",
		CoreType:  "xray",
		RulesJSON: `[]`,
		Enabled:   false,
	}
	require.NoError(t, st.CreateRoutingProfile(ctx, rpXray))
	require.NoError(t, st.CreateRoutingProfile(ctx, rpHA))
	require.NoError(t, st.CreateRoutingProfile(ctx, rpUnused))

	for _, n := range nodes {
		switch n.CoreType {
		case "xray":
			require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, n.ID, []NodeRoutingProfile{{ProfileID: rpXray.ID, Priority: 1}}))
		case "haproxy":
			require.NoError(t, st.ReplaceNodeRoutingProfiles(ctx, n.ID, []NodeRoutingProfile{{ProfileID: rpHA.ID, Priority: 1}}))
		}
	}

	if len(nodes) > 0 {
		notAfter := time.Now().UTC().Add(365 * 24 * time.Hour).Truncate(time.Second)
		_, err := st.CreateMirror(ctx, &SubscriptionMirror{
			NodeID:          nodes[0].ID,
			Domain:          "mirror.example.com",
			ListenMode:      MirrorListenModeDedicatedPort,
			ListenPort:      8443,
			TLSMode:         MirrorTLSModeCustomPEM,
			CertPEM:         "CERT-PEM",
			KeyPEMEnc:       []byte("enc-key-bytes"),
			CertNotAfter:    &notAfter,
			CertIssuer:      "Test CA",
			CertFingerprint: "abc123",
			Status:          MirrorStatusActive,
			Enabled:         true,
		})
		require.NoError(t, err)
	}
}

func TestLoadClusterSnapshotBatchParityAndSingleRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tracer := &snapshotRoundTripTracer{}
	st := openTracedTestStore(t, tracer)

	// 1. Empty cluster parity (including nil vs empty slice semantics).
	tracer.batchCalls.Store(0)
	tracer.selectCalls.Store(0)
	emptyBatch, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), tracer.batchCalls.Load(), "LoadClusterSnapshot must execute exactly 1 pgx.Batch")
	assert.Equal(t, int64(0), tracer.selectCalls.Load(), "LoadClusterSnapshot must not issue sequential SELECT queries")

	tx, err := st.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	require.NoError(t, err)
	emptySeq, err := loadClusterSnapshotSequential(ctx, tx)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback(ctx))
	assert.Equal(t, emptySeq, emptyBatch)

	// 2. Populated cluster parity + TopologyTx.LoadSnapshot + single batch round-trip.
	seedClusterSnapshotFixture(t, st, 6, 12, 5)

	tracer.batchCalls.Store(0)
	tracer.selectCalls.Store(0)
	popBatch, err := st.LoadClusterSnapshot(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), tracer.batchCalls.Load(), "populated LoadClusterSnapshot must execute exactly 1 pgx.Batch")
	assert.Equal(t, int64(0), tracer.selectCalls.Load(), "populated LoadClusterSnapshot must not issue sequential SELECT queries")

	tx2, err := st.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	require.NoError(t, err)
	popSeq, err := loadClusterSnapshotSequential(ctx, tx2)
	require.NoError(t, err)
	require.NoError(t, tx2.Rollback(ctx))
	assert.Equal(t, popSeq, popBatch)

	// Spot-check bound_nodes counts tallied from node_routing_profiles.
	byProfile := make(map[string]int, len(popBatch.RoutingProfiles))
	for _, rp := range popBatch.RoutingProfiles {
		byProfile[rp.Name] = rp.BoundNodes
	}
	assert.Equal(t, 4, byProfile["snap-rp-xray"])
	assert.Equal(t, 2, byProfile["snap-rp-ha"])
	assert.Equal(t, 0, byProfile["snap-rp-unused"])

	// TopologyTx.LoadSnapshot uses the same batched path.
	tracer.batchCalls.Store(0)
	require.NoError(t, st.WithTopologyTx(ctx, func(txCtx context.Context, ttx *TopologyTx) error {
		txSnap, terr := ttx.LoadSnapshot(txCtx)
		require.NoError(t, terr)
		assert.Equal(t, popSeq, txSnap)
		return nil
	}))
	assert.Equal(t, int64(1), tracer.batchCalls.Load())
}

func BenchmarkLoadClusterSnapshot(b *testing.B) {
	ctx := context.Background()
	st := openTestStore(b)
	seedClusterSnapshotFixture(b, st, 12, 40, 10)

	b.Run("Batch", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			snap, err := st.LoadClusterSnapshot(ctx)
			if err != nil {
				b.Fatal(err)
			}
			if len(snap.Nodes) != 12 {
				b.Fatalf("unexpected nodes: %d", len(snap.Nodes))
			}
		}
	})

	b.Run("Sequential", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			tx, err := st.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
			if err != nil {
				b.Fatal(err)
			}
			snap, err := loadClusterSnapshotSequential(ctx, tx)
			_ = tx.Rollback(ctx)
			if err != nil {
				b.Fatal(err)
			}
			if len(snap.Nodes) != 12 {
				b.Fatalf("unexpected nodes: %d", len(snap.Nodes))
			}
		}
	})
}
