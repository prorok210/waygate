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

func TestNodeJoinTokenPresetsAndServerBindingUniqueness(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "data", "test.db"))
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	vmA := &Provider{Name: "hz-a", Kind: "hetzner", Category: "vm"}
	vmB := &Provider{Name: "hz-b", Kind: "hetzner", Category: "vm"}
	dnsA := &Provider{Name: "cf-a", Kind: "cloudflare", Category: "dns"}
	require.NoError(t, st.CreateProvider(ctx, vmA))
	require.NoError(t, st.CreateProvider(ctx, vmB))
	require.NoError(t, st.CreateProvider(ctx, dnsA))

	disabled := false
	tok := &NodeJoinToken{
		TokenHash:           "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		NodeName:            "preset-node-1",
		HostLabelBase:       "Frankfurt",
		PublicDomain:        "fra1.example.com",
		PublicIPv4:          "198.51.100.41",
		PublicIPv6:          "2001:db8::41",
		Enabled:             &disabled,
		IPProviderID:        &vmA.ID,
		IPProviderMetaJSON:  `{"server_id":"100401","datacenter":"fsn1-dc14"}`,
		DNSProviderID:       &dnsA.ID,
		DNSProviderMetaJSON: `{"zone_id":"z-1","record_name":"fra1.example.com","proxied":"false"}`,
		CreatedBy:           "admin",
		ExpiresAt:           now.Add(15 * time.Minute),
		CreatedAt:           now,
	}
	require.NoError(t, st.CreateNodeJoinToken(ctx, tok))

	gotTok, err := st.GetNodeJoinTokenByID(ctx, tok.ID)
	require.NoError(t, err)
	assert.Equal(t, "Frankfurt", gotTok.HostLabelBase)
	assert.Equal(t, "fra1.example.com", gotTok.PublicDomain)
	assert.Equal(t, "198.51.100.41", gotTok.PublicIPv4)
	assert.Equal(t, "2001:db8::41", gotTok.PublicIPv6)
	assert.False(t, gotTok.EffectiveEnabled())
	require.NotNil(t, gotTok.IPProviderID)
	assert.Equal(t, vmA.ID, *gotTok.IPProviderID)
	assert.JSONEq(t, `{"server_id":"100401","datacenter":"fsn1-dc14"}`, gotTok.IPProviderMetaJSON)
	require.NotNil(t, gotTok.DNSProviderID)
	assert.Equal(t, dnsA.ID, *gotTok.DNSProviderID)
	assert.JSONEq(t, `{"zone_id":"z-1","record_name":"fra1.example.com","proxied":"false"}`, gotTok.DNSProviderMetaJSON)

	// Second join token before enrollment can target the same server_id.
	tok2 := &NodeJoinToken{
		TokenHash:          "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		NodeName:           "preset-node-2",
		IPProviderID:       &vmA.ID,
		IPProviderMetaJSON: `{"server_id":"100401"}`,
		CreatedBy:          "admin",
		ExpiresAt:          now.Add(15 * time.Minute),
		CreatedAt:          now,
	}
	require.NoError(t, st.CreateNodeJoinToken(ctx, tok2))
	assert.True(t, tok2.EffectiveEnabled())

	// First token enrolls and binds (vmA, 100401).
	enrolled, err := st.ConsumeNodeJoinTokenAndCreateNode(ctx, tok.TokenHash, now.Add(time.Minute), func(t NodeJoinToken) (*Node, error) {
		return &Node{
			Name:                t.NodeName,
			ConnectionMode:      NodeConnectionModeReverse,
			AgentID:             "agent-preset-1",
			HostLabelBase:       t.HostLabelBase,
			PublicDomain:        t.PublicDomain,
			PublicIPv4:          t.PublicIPv4,
			PublicIPv6:          t.PublicIPv6,
			IPProviderID:        t.IPProviderID,
			IPProviderMetaJSON:  t.IPProviderMetaJSON,
			DNSProviderID:       t.DNSProviderID,
			DNSProviderMetaJSON: t.DNSProviderMetaJSON,
			CoreType:            "none",
			Enabled:             t.EffectiveEnabled(),
		}, nil
	})
	require.NoError(t, err)
	assert.False(t, enrolled.Enabled)

	// Second token consuming the now-bound server_id MUST fail with ProviderServerBoundError (wrapping ErrConflict)
	// and roll back without burning tok2.
	_, err = st.ConsumeNodeJoinTokenAndCreateNode(ctx, tok2.TokenHash, now.Add(2*time.Minute), func(t NodeJoinToken) (*Node, error) {
		return &Node{
			Name:               t.NodeName,
			ConnectionMode:     NodeConnectionModeReverse,
			AgentID:            "agent-preset-2",
			IPProviderID:       t.IPProviderID,
			IPProviderMetaJSON: t.IPProviderMetaJSON,
			CoreType:           "none",
			Enabled:            true,
		}, nil
	})
	var boundErr *ProviderServerBoundError
	require.ErrorAs(t, err, &boundErr)
	require.ErrorIs(t, err, ErrConflict)
	assert.Equal(t, enrolled.ID, boundErr.NodeID)
	assert.Equal(t, "preset-node-1", boundErr.NodeName)
	assert.Equal(t, "100401", boundErr.ServerID)

	tok2Reload, err := st.GetNodeJoinTokenByID(ctx, tok2.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", tok2Reload.Status(now.Add(2*time.Minute)))

	// Creating a new join token or direct node with already-bound (vmA, 100401) fails closed.
	err = st.CreateNodeJoinToken(ctx, &NodeJoinToken{
		TokenHash:          "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		NodeName:           "preset-node-3",
		IPProviderID:       &vmA.ID,
		IPProviderMetaJSON: `{"server_id":"100401"}`,
		ExpiresAt:          now.Add(15 * time.Minute),
	})
	require.ErrorAs(t, err, &boundErr)

	err = st.CreateNode(ctx, &Node{
		Name:               "direct-dup-srv",
		AgentAddr:          "10.250.0.70:9223",
		IPProviderID:       &vmA.ID,
		IPProviderMetaJSON: `{"server_id":"100401"}`,
		Enabled:            true,
	})
	require.ErrorAs(t, err, &boundErr)

	// Updating the SAME node keeping its own server_id succeeds; another node claiming it fails.
	enrolled.HostLabelBase = "Frankfurt Updated"
	require.NoError(t, st.UpdateNode(ctx, enrolled))

	otherNode := &Node{
		Name:               "other-node",
		AgentAddr:          "10.250.0.71:9223",
		IPProviderID:       &vmB.ID,
		IPProviderMetaJSON: `{"server_id":"100401"}`, // Same server_id on DIFFERENT provider is allowed.
		Enabled:            true,
	}
	require.NoError(t, st.CreateNode(ctx, otherNode))

	otherNode.IPProviderID = &vmA.ID
	err = st.UpdateNode(ctx, otherNode)
	require.ErrorAs(t, err, &boundErr)

	// Deleting provider sets join token provider references to NULL (ON DELETE SET NULL).
	require.NoError(t, st.DeleteProvider(ctx, vmA.ID))
	tok2AfterDel, err := st.GetNodeJoinTokenByID(ctx, tok2.ID)
	require.NoError(t, err)
	assert.Nil(t, tok2AfterDel.IPProviderID)
}
