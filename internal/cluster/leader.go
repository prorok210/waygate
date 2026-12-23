package cluster

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultLeaderLockKey is the well-known session advisory lock key ("WAYGATE\x01")
	// available for callers that opt into a database-wide explicit LockKey.
	// When LeaderConfig.LockKey is 0, LeaderElector uses a schema-scoped advisory lock
	// keyed by (leaderAdvisoryLockNamespace, current_schema()) so isolated clusters
	// sharing one PostgreSQL database do not block each other in standby mode.
	DefaultLeaderLockKey int64 = 0x5741594741544501

	leaderAdvisoryLockNamespace    = "waygate_leader"
	defaultLeaderHeartbeatInterval = 5 * time.Second
	defaultLeaderRetryInterval     = 2 * time.Second
	leaderUnlockTimeout            = 5 * time.Second
	leaderQueryTimeout             = 5 * time.Second
)

// LeaderConfig configures a PostgreSQL session advisory-lock LeaderElector.
type LeaderConfig struct {
	Pool              *pgxpool.Pool
	LockKey           int64
	HeartbeatInterval time.Duration
	RetryInterval     time.Duration
	Logger            *slog.Logger
}

// LeaderElector coordinates active/standby leadership across waygated replicas
// using a pinned PostgreSQL connection holding a session-level advisory lock.
// If the pinned connection fails a heartbeat or the context is canceled, leadership
// is revoked immediately and the locked session is either unlocked cleanly or closed
// so pgxpool never reuses a connection holding an advisory lock.
type LeaderElector struct {
	pool              *pgxpool.Pool
	lockKey           int64
	heartbeatInterval time.Duration
	retryInterval     time.Duration
	logger            *slog.Logger
	isLeader          atomic.Bool
	firstAttemptOnce  sync.Once
	firstAttemptCh    chan struct{}
}

// NewLeaderElector constructs a LeaderElector from cfg.
// Multi-replica leader election relies on session-level advisory locks and requires
// session-mode PostgreSQL connections (not transaction-mode poolers such as PgBouncer
// transaction pooling) as well as pool max_conns >= 2 so the pinned lease connection
// cannot starve application queries.
func NewLeaderElector(cfg LeaderConfig) (*LeaderElector, error) {
	if cfg.Pool == nil {
		return nil, errors.New("cluster: postgres pool is required for leader election")
	}
	if pc := cfg.Pool.Config(); pc != nil && pc.MaxConns < 2 {
		return nil, errors.New("cluster: postgres pool max_conns must be >= 2 for leader election")
	}
	lockKey := cfg.LockKey
	hb := cfg.HeartbeatInterval
	if hb <= 0 {
		hb = defaultLeaderHeartbeatInterval
	}
	retry := cfg.RetryInterval
	if retry <= 0 {
		retry = defaultLeaderRetryInterval
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &LeaderElector{
		pool:              cfg.Pool,
		lockKey:           lockKey,
		heartbeatInterval: hb,
		retryInterval:     retry,
		logger:            logger,
		firstAttemptCh:    make(chan struct{}),
	}, nil
}

// IsLeader reports whether this replica currently holds the PostgreSQL advisory lease.
func (e *LeaderElector) IsLeader() bool {
	if e == nil {
		return false
	}
	return e.isLeader.Load()
}

// WaitInitialElection blocks until the first pg_try_advisory_lock attempt completes
// (setting IsLeader to true if acquired) or ctx is canceled.
func (e *LeaderElector) WaitInitialElection(ctx context.Context) error {
	if e == nil || e.firstAttemptCh == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-e.firstAttemptCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *LeaderElector) markFirstAttemptDone() {
	e.firstAttemptOnce.Do(func() {
		if e.firstAttemptCh != nil {
			close(e.firstAttemptCh)
		}
	})
}

// Run blocks until ctx is canceled, continuously competing for the advisory lease.
func (e *LeaderElector) Run(ctx context.Context) error {
	return e.RunWhenLeader(ctx, nil)
}

// RunWhenLeader continuously competes for the PostgreSQL advisory lease. Whenever
// leadership is acquired, fn is invoked in a dedicated goroutine with a leaderCtx
// that is canceled immediately if the lease is lost or ctx ends. Wait for fn to
// exit before releasing the lock so two leaders never overlap.
func (e *LeaderElector) RunWhenLeader(ctx context.Context, fn func(leaderCtx context.Context)) error {
	if e == nil || e.pool == nil {
		return errors.New("cluster: leader elector is not initialized")
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		held, err := e.tryLeadOnce(ctx, fn)
		if err != nil && ctx.Err() == nil {
			e.logger.Warn("leader election iteration failed", "lock_key", e.lockKey, "error", err.Error())
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !held {
			if !waitTimer(ctx, e.retryInterval) {
				return ctx.Err()
			}
			continue
		}
		// After voluntarily or involuntarily dropping leadership, pause briefly before re-trying.
		if !waitTimer(ctx, e.retryInterval) {
			return ctx.Err()
		}
	}
}

func (e *LeaderElector) tryLeadOnce(ctx context.Context, fn func(leaderCtx context.Context)) (bool, error) {
	conn, err := e.pool.Acquire(ctx)
	if err != nil {
		e.markFirstAttemptDone()
		return false, err
	}
	acquired, err := e.tryAdvisoryLock(ctx, conn)
	if err != nil || !acquired {
		e.markFirstAttemptDone()
		if err != nil {
			closeConnDetached(ctx, conn)
		}
		conn.Release()
		return false, err
	}

	e.isLeader.Store(true)
	e.markFirstAttemptDone()
	leaderCtx, cancelLeader := context.WithCancel(ctx)
	var done chan struct{}
	if fn != nil {
		done = make(chan struct{})
		go func() {
			defer close(done)
			fn(leaderCtx)
		}()
	}

	hbErr := e.holdUntilLost(ctx, conn)
	cancelLeader()
	if done != nil {
		<-done
	}
	e.isLeader.Store(false)
	e.releaseAdvisoryLock(ctx, conn, hbErr != nil)
	return true, hbErr
}

func (e *LeaderElector) tryAdvisoryLock(ctx context.Context, conn *pgxpool.Conn) (bool, error) {
	qCtx, cancel := context.WithTimeout(ctx, leaderQueryTimeout)
	defer cancel()
	var locked bool
	var err error
	if e.lockKey != 0 {
		err = conn.QueryRow(qCtx, `SELECT pg_try_advisory_lock($1)`, e.lockKey).Scan(&locked)
	} else {
		err = conn.QueryRow(qCtx, `SELECT pg_try_advisory_lock(hashtext($1), hashtext(current_schema()))`, leaderAdvisoryLockNamespace).Scan(&locked)
	}
	return locked, err
}

func (e *LeaderElector) holdUntilLost(ctx context.Context, conn *pgxpool.Conn) error {
	ticker := time.NewTicker(e.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			qCtx, cancel := context.WithTimeout(ctx, leaderQueryTimeout)
			var ok int
			err := conn.QueryRow(qCtx, `SELECT 1`).Scan(&ok)
			cancel()
			if err != nil || ok != 1 {
				if err == nil {
					err = errors.New("cluster: unexpected heartbeat response")
				}
				return err
			}
		}
	}
}

func (e *LeaderElector) releaseAdvisoryLock(ctx context.Context, conn *pgxpool.Conn, forceClose bool) {
	unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaderUnlockTimeout)
	defer cancel()
	if forceClose {
		_ = conn.Conn().Close(unlockCtx)
		conn.Release()
		return
	}
	var unlocked bool
	var err error
	if e.lockKey != 0 {
		err = conn.QueryRow(unlockCtx, `SELECT pg_advisory_unlock($1)`, e.lockKey).Scan(&unlocked)
	} else {
		err = conn.QueryRow(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1), hashtext(current_schema()))`, leaderAdvisoryLockNamespace).Scan(&unlocked)
	}
	if err != nil || !unlocked {
		// Never return a connection with a potentially held session advisory lock to pgxpool.
		_ = conn.Conn().Close(unlockCtx)
	}
	conn.Release()
}

func closeConnDetached(ctx context.Context, conn *pgxpool.Conn) {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaderUnlockTimeout)
	defer cancel()
	_ = conn.Conn().Close(closeCtx)
}

func waitTimer(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
