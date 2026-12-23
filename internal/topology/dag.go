package topology

import (
	"container/heap"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// IsPreferTransitFamily reports whether family is a dual-stack preference mode with native fallback.
func IsPreferTransitFamily(family string) bool {
	return family == TransitFamilyIPv6Prefer || family == TransitFamilyIPv4Prefer
}

// PrimaryTransitFamily returns the primary concrete address family for family.
func PrimaryTransitFamily(family string) string {
	switch family {
	case TransitFamilyIPv6Prefer:
		return TransitFamilyIPv6
	case TransitFamilyIPv4Prefer:
		return TransitFamilyIPv4
	default:
		return family
	}
}

// FallbackTransitFamily returns the secondary fallback address family for prefer modes, or "".
func FallbackTransitFamily(family string) string {
	switch family {
	case TransitFamilyIPv6Prefer:
		return TransitFamilyIPv4
	case TransitFamilyIPv4Prefer:
		return TransitFamilyIPv6
	default:
		return ""
	}
}

// HopUsesBalancer reports whether a chain hop synthesizes a native balancer
// (dual-stack prefer families, an explicit backup transit inbound, or a multi-node hop pool).
func HopUsesBalancer(h ChainHopConfig) bool {
	return IsPreferTransitFamily(h.TransitFamily) || h.FallbackTransitInboundTag != "" || h.PoolGroup != ""
}

// HopPoolEndIdx returns the inclusive index of the last contiguous hop belonging to
// the same PoolGroup as hops[startIdx]. If hops[startIdx].PoolGroup is empty, it returns startIdx.
func HopPoolEndIdx(hops []ChainHopConfig, startIdx int) int {
	if startIdx < 0 || startIdx >= len(hops) || hops[startIdx].PoolGroup == "" {
		return startIdx
	}
	g := hops[startIdx].PoolGroup
	end := startIdx
	for end+1 < len(hops) && hops[end+1].PoolGroup == g {
		end++
	}
	return end
}

// NextHopPoolRange locates the next node hop after curHopOrder, skipping sibling hops
// that belong to the same PoolGroup as hops[curHopOrder]. When found, [firstIdx, lastIdx]
// is the inclusive index range of the target hop (or its full contiguous PoolGroup).
func NextHopPoolRange(hops []ChainHopConfig, curHopOrder int) (firstIdx, lastIdx int, found bool) {
	start := curHopOrder + 1
	if curHopOrder >= 0 && curHopOrder < len(hops) && hops[curHopOrder].PoolGroup != "" {
		start = HopPoolEndIdx(hops, curHopOrder) + 1
	}
	for i := start; i < len(hops); i++ {
		if hops[i].Kind == ChainHopKindNode {
			return i, HopPoolEndIdx(hops, i), true
		}
	}
	return 0, 0, false
}

// FormatChainUserEmail formats a subscription's user email for a specific chain entry hop
// ("<xrayEmail>#c<chainID>") so traffic counters are attributed per-chain without double counting.
func FormatChainUserEmail(xrayEmail string, chainID int64) string {
	return fmt.Sprintf("%s#c%d", xrayEmail, chainID)
}

// ParseChainUserEmail splits a chain-scoped user email ("<baseEmail>#c<chainID>")
// back into its base subscription email and positive chain ID.
func ParseChainUserEmail(email string) (baseEmail string, chainID int64, ok bool) {
	idx := strings.LastIndex(email, "#c")
	if idx <= 0 {
		return "", 0, false
	}
	idStr := email[idx+2:]
	if len(idStr) == 0 || idStr[0] < '1' || idStr[0] > '9' {
		return "", 0, false
	}
	for i := 0; i < len(idStr); i++ {
		if idStr[i] < '0' || idStr[i] > '9' {
			return "", 0, false
		}
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return email[:idx], id, true
}

type nodeIdxHeap struct {
	indices []int
	nodes   []NodeConfig
}

func (h nodeIdxHeap) Len() int { return len(h.indices) }

func (h nodeIdxHeap) Less(i, j int) bool {
	a, b := h.nodes[h.indices[i]], h.nodes[h.indices[j]]
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.ID < b.ID
}

func (h nodeIdxHeap) Swap(i, j int) {
	h.indices[i], h.indices[j] = h.indices[j], h.indices[i]
}

func (h *nodeIdxHeap) Push(x any) {
	if idx, ok := x.(int); ok {
		h.indices = append(h.indices, idx)
	}
}

func (h *nodeIdxHeap) Pop() any {
	old := h.indices
	n := len(old)
	item := old[n-1]
	h.indices = old[:n-1]
	return item
}

// TopologicalNodeOrder returns nodes ordered in reverse topological order across enabled
// non-blackhole chains: downstream hops with higher hop_order appear before upstream hops,
// with ties broken deterministically by Name ASC, ID ASC in O((N + E) log N) time using a min-heap.
func TopologicalNodeOrder(nodes []NodeConfig, chains []ChainConfig) []NodeConfig {
	n := len(nodes)
	if n == 0 {
		return nil
	}

	adj, inDegree := buildReverseTopoGraph(nodes, chains)
	cmpIdx := func(a, b int) bool {
		if nodes[a].Name != nodes[b].Name {
			return nodes[a].Name < nodes[b].Name
		}
		return nodes[a].ID < nodes[b].ID
	}

	used := make([]bool, n)
	ready := &nodeIdxHeap{
		indices: make([]int, 0, n),
		nodes:   nodes,
	}
	for i := 0; i < n; i++ {
		if inDegree[i] == 0 {
			ready.indices = append(ready.indices, i)
		}
	}
	heap.Init(ready)

	out := make([]NodeConfig, 0, n)
	for len(out) < n {
		if ready.Len() == 0 {
			heap.Push(ready, pickCycleBreakerNode(used, inDegree, cmpIdx))
		}
		cur, ok := heap.Pop(ready).(int)
		if !ok || used[cur] {
			continue
		}
		used[cur] = true
		out = append(out, nodes[cur])

		for next := range adj[cur] {
			if !used[next] {
				inDegree[next]--
				if inDegree[next] == 0 {
					heap.Push(ready, next)
				}
			}
		}
	}
	return out
}

// TopologicalNodeWaves partitions nodes into reverse-topological DAG execution waves.
// Wave 0 contains all sink/exit nodes with zero downstream dependencies; wave k contains
// nodes whose downstream hops all reside in waves < k. Within each wave, nodes are
// mutually independent and sorted deterministically by Name ASC, ID ASC.
func TopologicalNodeWaves(nodes []NodeConfig, chains []ChainConfig) [][]NodeConfig {
	n := len(nodes)
	if n == 0 {
		return nil
	}

	adj, inDegree := buildReverseTopoGraph(nodes, chains)
	cmpIdx := func(a, b int) bool {
		if nodes[a].Name != nodes[b].Name {
			return nodes[a].Name < nodes[b].Name
		}
		return nodes[a].ID < nodes[b].ID
	}

	used := make([]bool, n)
	ready := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if inDegree[i] == 0 {
			ready = append(ready, i)
		}
	}

	var waves [][]NodeConfig
	placed := 0
	for placed < n {
		if len(ready) == 0 {
			ready = append(ready, pickCycleBreakerNode(used, inDegree, cmpIdx))
		}
		sort.Slice(ready, func(i, j int) bool { return cmpIdx(ready[i], ready[j]) })

		wave, nextReady := consumeTopoWave(nodes, ready, used, adj, inDegree)
		placed += len(wave)
		if len(wave) > 0 {
			waves = append(waves, wave)
		}
		ready = nextReady
	}
	return waves
}

func consumeTopoWave(
	nodes []NodeConfig,
	ready []int,
	used []bool,
	adj []map[int]struct{},
	inDegree []int,
) (wave []NodeConfig, nextReady []int) {
	wave = make([]NodeConfig, 0, len(ready))
	for _, cur := range ready {
		if used[cur] {
			continue
		}
		used[cur] = true
		wave = append(wave, nodes[cur])
		for next := range adj[cur] {
			if used[next] {
				continue
			}
			inDegree[next]--
			if inDegree[next] == 0 {
				nextReady = append(nextReady, next)
			}
		}
	}
	return wave, nextReady
}

// DownstreamDependencies returns a map from each upstream managed node ID to the deduplicated,
// sorted list of immediate downstream managed node IDs across all enabled non-blackhole chains.
func DownstreamDependencies(chains []ChainConfig) map[int64][]int64 {
	sets := make(map[int64]map[int64]struct{})
	for _, c := range chains {
		if !c.Enabled || c.EgressMode == ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		hops := SortedChainHops(c.Hops)
		nodeIDs := make([]int64, 0, len(hops))
		for _, h := range hops {
			if h.Kind == ChainHopKindGateway {
				continue
			}
			nodeIDs = append(nodeIDs, h.NodeID)
		}
		for i := 0; i < len(nodeIDs)-1; i++ {
			upID, downID := nodeIDs[i], nodeIDs[i+1]
			if upID <= 0 || downID <= 0 || upID == downID {
				continue
			}
			if sets[upID] == nil {
				sets[upID] = make(map[int64]struct{})
			}
			sets[upID][downID] = struct{}{}
		}
	}
	out := make(map[int64][]int64, len(sets))
	for upID, downSet := range sets {
		list := make([]int64, 0, len(downSet))
		for downID := range downSet {
			list = append(list, downID)
		}
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
		out[upID] = list
	}
	return out
}

// HasFailedDownstreamHop reports whether any immediate or transitive downstream managed node
// required by nodeID in enabled non-blackhole chains is present in failedNodes.
func HasFailedDownstreamHop(nodeID int64, deps map[int64][]int64, failedNodes map[int64]bool) bool {
	if len(failedNodes) == 0 || len(deps) == 0 {
		return false
	}
	visited := make(map[int64]bool)
	queue := append([]int64(nil), deps[nodeID]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if failedNodes[cur] {
			return true
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		for _, next := range deps[cur] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return false
}

// SortedChainHops returns a copy of raw sorted by HopOrder ASC.
func SortedChainHops(raw []ChainHopConfig) []ChainHopConfig {
	hops := make([]ChainHopConfig, len(raw))
	copy(hops, raw)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	return hops
}

func buildReverseTopoGraph(nodes []NodeConfig, chains []ChainConfig) ([]map[int]struct{}, []int) {
	n := len(nodes)
	idxByNodeID := make(map[int64]int, n)
	for i, nd := range nodes {
		if nd.ID > 0 {
			if _, exists := idxByNodeID[nd.ID]; !exists {
				idxByNodeID[nd.ID] = i
			}
		}
	}

	adj := make([]map[int]struct{}, n)
	inDegree := make([]int, n)
	for i := range adj {
		adj[i] = make(map[int]struct{})
	}

	for _, c := range chains {
		if !c.Enabled || c.EgressMode == ChainModeBlackhole || len(c.Hops) < 2 {
			continue
		}
		addChainReverseEdges(c.Hops, idxByNodeID, adj, inDegree)
	}
	return adj, inDegree
}

func addChainReverseEdges(rawHops []ChainHopConfig, idxByNodeID map[int64]int, adj []map[int]struct{}, inDegree []int) {
	hops := SortedChainHops(rawHops)

	// Filter to non-gateway hops in HopOrder (preserving -1 for missing managed node IDs)
	// so intermediate gateway hops do not break reverse-topological edges between consecutive managed nodes.
	nodeIndices := make([]int, 0, len(hops))
	for _, h := range hops {
		if h.Kind == ChainHopKindGateway {
			continue
		}
		if idx, ok := idxByNodeID[h.NodeID]; ok {
			nodeIndices = append(nodeIndices, idx)
		} else {
			nodeIndices = append(nodeIndices, -1)
		}
	}
	for i := 0; i < len(nodeIndices)-1; i++ {
		upIdx, downIdx := nodeIndices[i], nodeIndices[i+1]
		if upIdx < 0 || downIdx < 0 || upIdx == downIdx {
			continue
		}
		if _, exists := adj[downIdx][upIdx]; !exists {
			adj[downIdx][upIdx] = struct{}{}
			inDegree[upIdx]++
		}
	}
}

func pickCycleBreakerNode(used []bool, inDegree []int, cmpIdx func(a, b int) bool) int {
	best := -1
	for i := range used {
		if used[i] {
			continue
		}
		if best == -1 || inDegree[i] < inDegree[best] || (inDegree[i] == inDegree[best] && cmpIdx(i, best)) {
			best = i
		}
	}
	return best
}
