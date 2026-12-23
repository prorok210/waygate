package topology

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func nodeIDs(nodes []NodeConfig) []int64 {
	out := make([]int64, len(nodes))
	for i, n := range nodes {
		out[i] = n.ID
	}
	return out
}

func waveIDs(waves [][]NodeConfig) [][]int64 {
	out := make([][]int64, len(waves))
	for i, w := range waves {
		out[i] = nodeIDs(w)
	}
	return out
}

func TestTopologicalNodeOrder_LinearAndDiamond(t *testing.T) {
	t.Parallel()

	// Chain 1: entry(1) -> relay-a(2) -> exit(4)
	// Chain 2: entry(1) -> relay-b(3) -> exit(4)
	nodes := []NodeConfig{
		{ID: 1, Name: "entry", Enabled: true},
		{ID: 2, Name: "relay-a", Enabled: true},
		{ID: 3, Name: "relay-b", Enabled: true},
		{ID: 4, Name: "exit", Enabled: true},
		{ID: 5, Name: "standalone", Enabled: true},
	}
	chains := []ChainConfig{
		{
			ID: 1, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: 4},
			},
		},
		{
			ID: 2, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 3},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: 4},
			},
		},
	}

	order := TopologicalNodeOrder(nodes, chains)
	require.Len(t, order, 5)
	pos := make(map[int64]int, len(order))
	for i, n := range order {
		pos[n.ID] = i
	}
	// Exit must precede both relays; both relays must precede entry.
	assert.Less(t, pos[4], pos[2])
	assert.Less(t, pos[4], pos[3])
	assert.Less(t, pos[2], pos[1])
	assert.Less(t, pos[3], pos[1])
	// Min-heap tie-breaking by Name ASC: exit(4), relay-a(2), relay-b(3), entry(1), standalone(5).
	assert.Equal(t, []int64{4, 2, 3, 1, 5}, nodeIDs(order))
}

func TestTopologicalNodeWaves_ParallelWavesAndCycles(t *testing.T) {
	t.Parallel()

	// Two parallel branches:
	// Branch A: entry-a(10) -> relay-a(20) -> exit-a(30)
	// Branch B: entry-b(11) -> exit-b(31)
	nodes := []NodeConfig{
		{ID: 10, Name: "entry-a", Enabled: true},
		{ID: 11, Name: "entry-b", Enabled: true},
		{ID: 20, Name: "relay-a", Enabled: true},
		{ID: 30, Name: "exit-a", Enabled: true},
		{ID: 31, Name: "exit-b", Enabled: true},
	}
	chains := []ChainConfig{
		{
			ID: 1, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 10},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 20},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: 30},
			},
		},
		{
			ID: 2, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 11},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 31},
			},
		},
	}

	waves := TopologicalNodeWaves(nodes, chains)
	// Wave 0: both exits (30, 31) have in-degree 0
	// Wave 1: entry-b (11) and relay-a (20) are unblocked once exits succeed
	// Wave 2: entry-a (10) is unblocked once relay-a succeeds
	assert.Equal(t, [][]int64{
		{30, 31},
		{11, 20},
		{10},
	}, waveIDs(waves))

	// Cycle test: a(1) -> b(2) in chain 1, b(2) -> a(1) in chain 2, plus independent c(3).
	cycleNodes := []NodeConfig{
		{ID: 1, Name: "a", Enabled: true},
		{ID: 2, Name: "b", Enabled: true},
		{ID: 3, Name: "c", Enabled: true},
	}
	cycleChains := []ChainConfig{
		{
			ID: 1, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2},
			},
		},
		{
			ID: 2, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 2},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 1},
			},
		},
	}
	cycleWaves := TopologicalNodeWaves(cycleNodes, cycleChains)
	assert.Equal(t, [][]int64{{3}, {1}, {2}}, waveIDs(cycleWaves))
}

func TestDownstreamDependenciesAndFailurePropagation(t *testing.T) {
	t.Parallel()

	// Chain 1: entry(1) -> relay(2) -> exit(3)
	// Chain 2: entry2(4) -> exit2(5)
	// Disabled chain 3: entry2(4) -> exit(3) (must be ignored)
	// Blackhole chain 4: entry2(4) -> exit(3) (must be ignored)
	chains := []ChainConfig{
		{
			ID: 1, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2},
				{HopOrder: 2, Kind: ChainHopKindNode, NodeID: 3},
			},
		},
		{
			ID: 2, Enabled: true, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 4},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 5},
			},
		},
		{
			ID: 3, Enabled: false, EgressMode: ChainModeDirect,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 4},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 3},
			},
		},
		{
			ID: 4, Enabled: true, EgressMode: ChainModeBlackhole,
			Hops: []ChainHopConfig{
				{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 4},
				{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 3},
			},
		},
	}

	deps := DownstreamDependencies(chains)
	failed := map[int64]bool{3: true}

	assert.True(t, HasFailedDownstreamHop(2, deps, failed), "direct upstream relay must detect failed exit")
	assert.True(t, HasFailedDownstreamHop(1, deps, failed), "transitive upstream entry must detect failed exit")
	assert.False(t, HasFailedDownstreamHop(3, deps, failed), "failed exit itself has no failed downstream hop")
	assert.False(t, HasFailedDownstreamHop(4, deps, failed), "independent branch entry must not be blocked")
	assert.False(t, HasFailedDownstreamHop(5, deps, failed), "independent branch exit must not be blocked")
}

type stubTestParser struct{}

func (stubTestParser) ParseHints(_ NodeConfig) (NodeHints, error) {
	return NodeHints{
		CoreType:              CoreTypeXray,
		SecurityMode:          SecurityModeReality,
		PrimaryInboundEnabled: true,
		Transit: NodeTransitHints{
			SecurityMode: SecurityModeReality,
		},
	}, nil
}

func (stubTestParser) ValidateNode(vn CompiledNode) (CompiledNode, error) {
	vn.SecurityMode = SecurityModeReality
	vn.TransitSecurityMode = SecurityModeReality
	vn.ClientTransport = FirstNonEmpty(vn.Cfg.ClientTransport, ClientTransportXHTTP)
	vn.TransitTransport = FirstNonEmpty(vn.Cfg.TransitTransport, TransitTransportXHTTP)
	vn.Fingerprint = FirstNonEmpty(vn.Cfg.Fingerprint, DefaultFingerprint)
	vn.SpiderX = FirstNonEmpty(vn.Cfg.SpiderX, DefaultSpiderX)
	return vn, nil
}

func stubTestResolver(string) (CoreNodeParser, bool) { return stubTestParser{}, true }

func TestCompiledClusterSinglePassIndexesAndConcurrentReads(t *testing.T) {
	t.Parallel()

	state := ClusterState{
		Nodes: []NodeConfig{
			{
				ID:                1,
				Name:              "entry-1",
				Enabled:           true,
				CoreType:          CoreTypeXray,
				PublicIPv4:        "198.51.100.10",
				RealitySNI:        "www.example.com",
				RealityDest:       "www.example.com:443",
				RealityPrivateKey: "priv-entry-1",
				RealityPublicKey:  "pub-entry-1",
				RealityShortID:    "a1b2c3d4",
			},
			{
				ID:                2,
				Name:              "exit-1",
				Enabled:           true,
				CoreType:          CoreTypeXray,
				PublicIPv4:        "198.51.100.20",
				RealitySNI:        "cdn.example.com",
				RealityDest:       "cdn.example.com:443",
				RealityPrivateKey: "priv-exit-1",
				RealityPublicKey:  "pub-exit-1",
				RealityShortID:    "e5f6a7b8",
			},
		},
		Chains: []ChainConfig{
			{
				ID:         10,
				Name:       "primary-chain",
				Enabled:    true,
				EgressMode: ChainModeDirect,
				EntryPort:  443,
				Hops: []ChainHopConfig{
					{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
					{HopOrder: 1, Kind: ChainHopKindNode, NodeID: 2, TransitFamily: TransitFamilyIPv4, TransitUUID: "11111111-1111-4111-8111-111111111111"},
				},
			},
			{
				ID:         11,
				Name:       "secondary-chain",
				Enabled:    true,
				EgressMode: ChainModeDirect,
				EntryPort:  443,
				Hops: []ChainHopConfig{
					{HopOrder: 0, Kind: ChainHopKindNode, NodeID: 1},
				},
			},
		},
		Bindings: []SubscriptionBinding{
			{XrayEmail: "alice@example.com", SubToken: "tok-alice", Status: UserStatusActive, Enabled: true, ChainID: 10, ClientUUID: "22222222-2222-4222-8222-222222222222"},
			{XrayEmail: "bob@example.com", SubToken: "tok-bob", Status: UserStatusActive, Enabled: true, ChainID: 11, ClientUUID: "33333333-3333-4333-8333-333333333333"},
		},
	}

	opts := CompileOptions{ResolveNodeParser: stubTestResolver}
	compiled, err := CompileClusterWithOptions(state, opts)
	require.NoError(t, err)

	// Single-pass indexes must match legacy standalone helpers.
	assert.Equal(t, CollectTransitEdgesForNode(compiled.Chains, 2), compiled.NodeTransitEdges(2))
	assert.Empty(t, compiled.NodeTransitEdges(1))
	assert.True(t, compiled.NodeHasFreedomEgress(2))
	assert.True(t, compiled.NodeHasFreedomEgress(1)) // chain 11 ends on node 1

	sigFromCompiled := compiled.NodeChainRoutingSig("entry-1")
	sigFromState := ComputeNodeChainRoutingSigWithOptions(state, "entry-1", opts)
	assert.NotEmpty(t, sigFromCompiled)
	assert.Equal(t, sigFromState, sigFromCompiled)

	// Verify concurrent read safety across goroutines (tested under -race).
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			vn, ok := compiled.NodeByName("entry-1")
			assert.True(t, ok)
			assert.Equal(t, int64(1), vn.Cfg.ID)
			groups, gErr := compiled.NodeClientGroups(1)
			assert.NoError(t, gErr)
			assert.Len(t, groups, 1)
			assert.Equal(t, sigFromCompiled, compiled.NodeChainRoutingSig("entry-1"))
			users, uErr := compiled.BuildNodeInboundUsers("entry-1")
			assert.NoError(t, uErr)
			assert.NotEmpty(t, users)
			assert.Len(t, compiled.NodeTransitEdges(2), 1)
		}()
	}
	wg.Wait()
}

func TestChainUserEmailRoundTrip(t *testing.T) {
	t.Parallel()

	email := FormatChainUserEmail("alice@example.com", 42)
	assert.Equal(t, "alice@example.com#c42", email)

	user, chainID, ok := ParseChainUserEmail(email)
	assert.True(t, ok)
	assert.Equal(t, "alice@example.com", user)
	assert.Equal(t, int64(42), chainID)

	_, _, ok = ParseChainUserEmail("alice@example.com")
	assert.False(t, ok)
	_, _, ok = ParseChainUserEmail("alice@example.com#c0")
	assert.False(t, ok)
}
