package cluster

import (
	"context"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openLeaderTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("WAYGATE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("WAYGATE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx))
	t.Cleanup(pool.Close)
	return pool
}

func TestLeaderElectorMutualExclusionAndHandoff(t *testing.T) {
	pool := openLeaderTestPool(t)
	lockKey := DefaultLeaderLockKey + time.Now().UnixNano()%100000

	e1, err := NewLeaderElector(LeaderConfig{
		Pool:              pool,
		LockKey:           lockKey,
		HeartbeatInterval: 40 * time.Millisecond,
		RetryInterval:     30 * time.Millisecond,
	})
	require.NoError(t, err)

	e2, err := NewLeaderElector(LeaderConfig{
		Pool:              pool,
		LockKey:           lockKey,
		HeartbeatInterval: 40 * time.Millisecond,
		RetryInterval:     30 * time.Millisecond,
	})
	require.NoError(t, err)

	var activeCount atomic.Int32
	var overlapDetected atomic.Bool
	leadFn := func(label string, entered chan<- string) func(context.Context) {
		return func(leaderCtx context.Context) {
			if activeCount.Add(1) > 1 {
				overlapDetected.Store(true)
			}
			defer activeCount.Add(-1)
			select {
			case entered <- label:
			default:
			}
			<-leaderCtx.Done()
		}
	}

	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel1()
	defer cancel2()

	entered1 := make(chan string, 2)
	entered2 := make(chan string, 2)
	done1 := make(chan error, 1)
	done2 := make(chan error, 1)

	go func() { done1 <- e1.RunWhenLeader(ctx1, leadFn("e1", entered1)) }()
	select {
	case <-entered1:
	case <-time.After(3 * time.Second):
		t.Fatal("e1 failed to acquire leadership")
	}
	assert.True(t, e1.IsLeader())

	go func() { done2 <- e2.RunWhenLeader(ctx2, leadFn("e2", entered2)) }()
	time.Sleep(150 * time.Millisecond)
	assert.True(t, e1.IsLeader())
	assert.False(t, e2.IsLeader(), "second contender must remain standby while first holds lease")
	assert.Equal(t, int32(1), activeCount.Load())

	// Cancel leader 1 -> clean unlock -> leader 2 takes over promptly with zero overlap.
	cancel1()
	select {
	case err := <-done1:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("e1 did not exit after cancel")
	}
	assert.False(t, e1.IsLeader())

	select {
	case <-entered2:
	case <-time.After(3 * time.Second):
		t.Fatal("e2 failed to acquire leadership after e1 released")
	}
	assert.True(t, e2.IsLeader())
	assert.False(t, overlapDetected.Load(), "two leaders must never run simultaneously")

	cancel2()
	select {
	case err := <-done2:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("e2 did not exit after cancel")
	}
	assert.False(t, e2.IsLeader())
}

func TestLeaderElectorValidation(t *testing.T) {
	_, err := NewLeaderElector(LeaderConfig{})
	require.Error(t, err)
	var nilElector *LeaderElector
	assert.False(t, nilElector.IsLeader())

	if dsn := os.Getenv("WAYGATE_TEST_DATABASE_URL"); dsn != "" {
		cfg, err := pgxpool.ParseConfig(dsn)
		require.NoError(t, err)
		cfg.MaxConns = 1
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		require.NoError(t, err)
		defer pool.Close()
		_, err = NewLeaderElector(LeaderConfig{Pool: pool})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max_conns")
	}
}

func TestLeaderElectorWaitInitialElection(t *testing.T) {
	pool := openLeaderTestPool(t)
	lockKey := DefaultLeaderLockKey + 100000 + time.Now().UnixNano()%100000

	e1, err := NewLeaderElector(LeaderConfig{
		Pool:              pool,
		LockKey:           lockKey,
		HeartbeatInterval: 40 * time.Millisecond,
		RetryInterval:     30 * time.Millisecond,
	})
	require.NoError(t, err)

	e2, err := NewLeaderElector(LeaderConfig{
		Pool:              pool,
		LockKey:           lockKey,
		HeartbeatInterval: 40 * time.Millisecond,
		RetryInterval:     30 * time.Millisecond,
	})
	require.NoError(t, err)

	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()

	go func() { _ = e1.Run(ctx1) }()
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	require.NoError(t, e1.WaitInitialElection(waitCtx))
	assert.True(t, e1.IsLeader(), "first elector must already hold leadership when WaitInitialElection returns")

	go func() { _ = e2.Run(ctx2) }()
	waitCtx2, waitCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel2()
	require.NoError(t, e2.WaitInitialElection(waitCtx2))
	assert.False(t, e2.IsLeader(), "standby elector must return cleanly with IsLeader == false")

	// WaitInitialElection respects canceled caller context when elector has not started yet.
	e3, err := NewLeaderElector(LeaderConfig{Pool: pool, LockKey: lockKey})
	require.NoError(t, err)
	canceledCtx, cancelFn := context.WithCancel(context.Background())
	cancelFn()
	require.ErrorIs(t, e3.WaitInitialElection(canceledCtx), context.Canceled)
}

func TestLeaderElectorSchemaScopedDefaultLock(t *testing.T) {
	baseDSN := os.Getenv("WAYGATE_TEST_DATABASE_URL")
	if baseDSN == "" {
		t.Skip("WAYGATE_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, baseDSN)
	require.NoError(t, err)
	defer adminPool.Close()

	suffix := time.Now().UnixNano()
	schemaA := "leader_a_" + strconv.FormatInt(suffix, 10)
	schemaB := "leader_b_" + strconv.FormatInt(suffix, 10)
	_, err = adminPool.Exec(ctx, `CREATE SCHEMA `+schemaA)
	require.NoError(t, err)
	defer func() { _, _ = adminPool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schemaA+` CASCADE`) }()
	_, err = adminPool.Exec(ctx, `CREATE SCHEMA `+schemaB)
	require.NoError(t, err)
	defer func() { _, _ = adminPool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schemaB+` CASCADE`) }()

	openSchemaPool := func(schema string) *pgxpool.Pool {
		cfg, pErr := pgxpool.ParseConfig(baseDSN)
		require.NoError(t, pErr)
		cfg.MaxConns = 2
		cfg.ConnConfig.RuntimeParams["search_path"] = schema
		p, nErr := pgxpool.NewWithConfig(ctx, cfg)
		require.NoError(t, nErr)
		return p
	}
	poolA := openSchemaPool(schemaA)
	defer poolA.Close()
	poolB := openSchemaPool(schemaB)
	defer poolB.Close()

	eA, err := NewLeaderElector(LeaderConfig{Pool: poolA, HeartbeatInterval: 40 * time.Millisecond, RetryInterval: 30 * time.Millisecond})
	require.NoError(t, err)
	eA2, err := NewLeaderElector(LeaderConfig{Pool: poolA, HeartbeatInterval: 40 * time.Millisecond, RetryInterval: 30 * time.Millisecond})
	require.NoError(t, err)
	eB, err := NewLeaderElector(LeaderConfig{Pool: poolB, HeartbeatInterval: 40 * time.Millisecond, RetryInterval: 30 * time.Millisecond})
	require.NoError(t, err)

	ctxA, cancelA := context.WithCancel(ctx)
	defer cancelA()
	ctxA2, cancelA2 := context.WithCancel(ctx)
	defer cancelA2()
	ctxB, cancelB := context.WithCancel(ctx)
	defer cancelB()

	go func() { _ = eA.Run(ctxA) }()
	wCtx, wCancel := context.WithTimeout(ctx, 2*time.Second)
	defer wCancel()
	require.NoError(t, eA.WaitInitialElection(wCtx))
	assert.True(t, eA.IsLeader(), "schema A first elector must become leader")

	go func() { _ = eA2.Run(ctxA2) }()
	wCtx2, wCancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer wCancel2()
	require.NoError(t, eA2.WaitInitialElection(wCtx2))
	assert.False(t, eA2.IsLeader(), "schema A second elector must remain standby")

	go func() { _ = eB.Run(ctxB) }()
	wCtx3, wCancel3 := context.WithTimeout(ctx, 2*time.Second)
	defer wCancel3()
	require.NoError(t, eB.WaitInitialElection(wCtx3))
	assert.True(t, eB.IsLeader(), "schema B elector must become leader independently of schema A")
}
