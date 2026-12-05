package store

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReverseNodeCRUDAndAgentIDLookup(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data", "test.db"))
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ctx := context.Background()

	// Reverse node can omit agent_addr.
	rev := &Node{
		Name:           "rev-edge-1",
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-abc123",
		CoreType:       "none",
		Enabled:        true,
	}
	require.NoError(t, st.CreateNode(ctx, rev))
	assert.Positive(t, rev.ID)

	got, err := st.GetNodeByAgentID(ctx, "agent-abc123")
	require.NoError(t, err)
	assert.Equal(t, rev.ID, got.ID)
	assert.Equal(t, NodeConnectionModeReverse, got.ConnectionMode)
	assert.Empty(t, got.AgentAddr)

	// Duplicate agent_id is rejected by unique partial index.
	dup := &Node{
		Name:           "rev-edge-2",
		ConnectionMode: NodeConnectionModeReverse,
		AgentID:        "agent-abc123",
		CoreType:       "none",
		Enabled:        true,
	}
	err = st.CreateNode(ctx, dup)
	require.ErrorIs(t, err, ErrConflict)

	// Direct node still requires agent_addr.
	directBad := &Node{
		Name:           "direct-no-addr",
		ConnectionMode: NodeConnectionModeDirect,
		Enabled:        true,
	}
	err = st.CreateNode(ctx, directBad)
	require.ErrorIs(t, err, ErrInvalidInput)
}

func TestNodeJoinTokenLifecycleAndConcurrentAtomicConsume(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data", "test.db"))
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	tok := &NodeJoinToken{
		TokenHash: "deadbeef0123456789abcdef0123456789abcdef0123456789abcdef01234567",
		NodeName:  "edge-atomic-1",
		CreatedBy: "admin",
		ExpiresAt: now.Add(15 * time.Minute),
		CreatedAt: now,
	}
	require.NoError(t, st.CreateNodeJoinToken(ctx, tok))
	assert.Equal(t, "active", tok.Status(now))

	// Concurrent consume race: exactly 1 goroutine wins; all others fail with ErrInvalidJoinToken.
	const racers = 8
	var (
		wg        sync.WaitGroup
		successes atomic.Int32
		failures  atomic.Int32
	)
	for range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			node, cerr := st.ConsumeNodeJoinTokenAndCreateNode(ctx, tok.TokenHash, now.Add(time.Minute), func(t NodeJoinToken) (*Node, error) {
				return &Node{
					Name:           t.NodeName,
					ConnectionMode: NodeConnectionModeReverse,
					AgentID:        "agent-winner",
					CoreType:       "none",
					Enabled:        true,
				}, nil
			})
			if cerr == nil && node != nil {
				successes.Add(1)
			} else if cerr != nil {
				failures.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), successes.Load())
	assert.Equal(t, int32(racers-1), failures.Load())

	// Reload token: marked used and linked to node.
	reloaded, err := st.GetNodeJoinTokenByID(ctx, tok.ID)
	require.NoError(t, err)
	assert.Equal(t, "used", reloaded.Status(now.Add(2*time.Minute)))
	require.NotNil(t, reloaded.UsedNodeID)

	// Revoking a used token returns ErrConflict.
	require.ErrorIs(t, st.RevokeNodeJoinToken(ctx, tok.ID, now.Add(2*time.Minute)), ErrConflict)

	// Expired token fails closed.
	expTok := &NodeJoinToken{
		TokenHash: "1111111111111111111111111111111111111111111111111111111111111111",
		NodeName:  "expired-node",
		CreatedBy: "admin",
		ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now,
	}
	require.NoError(t, st.CreateNodeJoinToken(ctx, expTok))
	_, err = st.ConsumeNodeJoinTokenAndCreateNode(ctx, expTok.TokenHash, now.Add(10*time.Minute), func(t NodeJoinToken) (*Node, error) {
		return &Node{Name: t.NodeName, ConnectionMode: NodeConnectionModeReverse, AgentID: "agent-exp"}, nil
	})
	require.ErrorIs(t, err, ErrInvalidJoinToken)

	// Revoked token fails closed.
	revTok := &NodeJoinToken{
		TokenHash: "2222222222222222222222222222222222222222222222222222222222222222",
		NodeName:  "revoked-node",
		CreatedBy: "admin",
		ExpiresAt: now.Add(15 * time.Minute),
		CreatedAt: now,
	}
	require.NoError(t, st.CreateNodeJoinToken(ctx, revTok))
	require.NoError(t, st.RevokeNodeJoinToken(ctx, revTok.ID, now.Add(time.Minute)))
	_, err = st.ConsumeNodeJoinTokenAndCreateNode(ctx, revTok.TokenHash, now.Add(2*time.Minute), func(t NodeJoinToken) (*Node, error) {
		return &Node{Name: t.NodeName, ConnectionMode: NodeConnectionModeReverse, AgentID: "agent-rev"}, nil
	})
	require.ErrorIs(t, err, ErrInvalidJoinToken)

	// Pruning old tokens works cleanly.
	pruned, err := st.PruneExpiredNodeJoinTokens(ctx, now.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(3), pruned)
}
