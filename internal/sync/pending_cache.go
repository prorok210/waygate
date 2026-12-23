package sync

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/prorok210/waygate/internal/store"
)

const pendingComputeTimeout = 30 * time.Second

type pendingCacheKey struct {
	rev         uint64
	fingerprint [sha256.Size]byte
}

type pendingCacheEntry struct {
	key    pendingCacheKey
	result *ClusterPendingChanges
}

// pendingStateCache caches computed ClusterPendingChanges keyed by topology revision
// and runtime input fingerprint, coalescing concurrent recomputations via singleflight.
//
// Lock invariant: mu is a leaf lock protecting entry only; never held during store I/O
// or compute callbacks.
type pendingStateCache struct {
	rev               atomic.Uint64
	computeCount      atomic.Int64
	mu                sync.RWMutex
	entry             *pendingCacheEntry
	flight            singleflight.Group
	beforeComputeHook func() // test-only hook for deterministic singleflight tests
}

func (c *pendingStateCache) revision() uint64 {
	return c.rev.Load()
}

func (c *pendingStateCache) invalidate() {
	c.rev.Add(1)
	c.mu.Lock()
	c.entry = nil
	c.mu.Unlock()
}

func (c *pendingStateCache) lookup(key pendingCacheKey) (*ClusterPendingChanges, bool) {
	c.mu.RLock()
	entry := c.entry
	c.mu.RUnlock()
	if entry == nil || entry.key != key {
		return nil, false
	}
	return cloneClusterPendingChanges(entry.result), true
}

func (c *pendingStateCache) store(key pendingCacheKey, res *ClusterPendingChanges) {
	if res == nil {
		return
	}
	cloned := cloneClusterPendingChanges(res)
	c.mu.Lock()
	if c.rev.Load() == key.rev {
		c.entry = &pendingCacheEntry{
			key:    key,
			result: cloned,
		}
	}
	c.mu.Unlock()
}

// TopologyRevision returns the monotonic pending-changes cache revision counter.
func (s *ClusterSyncer) TopologyRevision() uint64 {
	if s == nil {
		return 0
	}
	return s.pending.revision()
}

// InvalidatePendingCache bumps topology_revision and clears the cached PendingChanges
// result so subsequent reads recompute against fresh cluster state.
func (s *ClusterSyncer) InvalidatePendingCache() {
	if s == nil {
		return
	}
	s.pending.invalidate()
}

// PendingComputeCount returns how many full PendingChanges computations executed
// (excluding cache hits and coalesced singleflight waiters).
func (s *ClusterSyncer) PendingComputeCount() int64 {
	if s == nil {
		return 0
	}
	return s.pending.computeCount.Load()
}

// RenderCount returns how many node wire-config renders executed.
func (s *ClusterSyncer) RenderCount() int64 {
	if s == nil {
		return 0
	}
	return s.renderCount.Load()
}

func cloneClusterPendingChanges(src *ClusterPendingChanges) *ClusterPendingChanges {
	if src == nil {
		return &ClusterPendingChanges{Nodes: []PendingNodeChange{}}
	}
	cp := *src
	if len(src.Nodes) == 0 {
		cp.Nodes = []PendingNodeChange{}
	} else {
		cp.Nodes = make([]PendingNodeChange, len(src.Nodes))
		copy(cp.Nodes, src.Nodes)
	}
	return &cp
}

func (s *ClusterSyncer) lookupPendingCache(key pendingCacheKey) (*ClusterPendingChanges, bool) {
	return s.pending.lookup(key)
}

func (s *ClusterSyncer) storePendingCache(key pendingCacheKey, res *ClusterPendingChanges) {
	s.pending.store(key, res)
}

func (s *ClusterSyncer) getPendingChangesCached(ctx context.Context) (*ClusterPendingChanges, error) {
	rev := s.pending.revision()
	snap, err := s.store.LoadClusterSnapshot(ctx)
	if err != nil {
		return nil, &ReconcileError{
			Stage:  ReconcileStageValidate,
			Reason: "failed to load cluster state",
			Err:    fmt.Errorf("sync: load cluster snapshot: %w", err),
		}
	}
	key := pendingCacheKey{
		rev:         rev,
		fingerprint: s.computePendingFingerprint(snap, s.now().UTC()),
	}
	if cached, ok := s.lookupPendingCache(key); ok {
		return cached, nil
	}

	flightKey := fmt.Sprintf("%d:%x", key.rev, key.fingerprint)
	ch := s.pending.flight.DoChan(flightKey, func() (any, error) {
		if cached, ok := s.lookupPendingCache(key); ok {
			return cached, nil
		}
		if s.pending.beforeComputeHook != nil {
			s.pending.beforeComputeHook()
		}
		computeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pendingComputeTimeout)
		defer cancel()
		s.pending.computeCount.Add(1)
		res, cerr := s.computePendingChangesFromSnapshot(computeCtx, snap, true)
		if cerr != nil {
			return nil, cerr
		}
		s.storePendingCache(key, res)
		return cloneClusterPendingChanges(res), nil
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case flightRes := <-ch:
		if flightRes.Err != nil {
			return nil, flightRes.Err
		}
		out, _ := flightRes.Val.(*ClusterPendingChanges)
		return cloneClusterPendingChanges(out), nil
	}
}

func (s *ClusterSyncer) computePendingFingerprint(snap *store.ClusterSnapshot, now time.Time) [sha256.Size]byte {
	h := sha256.New()
	if snap != nil {
		hashPendingNodes(h, snap.Nodes)
		hashPendingChains(h, snap.Chains)
		hashPendingGateways(h, snap.Gateways)
		hashPendingSubscriptions(h, snap.Subscriptions, now)
		hashPendingSubChains(h, snap.SubscriptionChains)
		hashPendingAccessGroupChains(h, snap.AccessGroupChains)
		hashPendingMirrors(h, snap.Mirrors)
	}
	s.hashPendingRuntimeInputs(h)
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

func (s *ClusterSyncer) hashPendingRuntimeInputs(h hash.Hash) {
	defaults := s.effectiveCoreDefaults()
	writeHashString(h, defaults.Fingerprint)
	writeHashString(h, defaults.XHTTPPath)
	writeHashString(h, defaults.XHTTPMode)
	writeHashString(h, defaults.XPaddingBytes)

	writeHashUint64(h, s.dnsCache.Version())
	writeHashInt(h, s.apiPort)
	writeHashInt(h, s.haproxyMirrorPort)

	s.nodeState.writeFingerprint(h)
}

func hashPendingNodes(h hash.Hash, nodes []store.Node) {
	writeHashInt(h, len(nodes))
	for _, n := range nodes {
		writeHashInt64(h, n.ID)
		writeHashString(h, n.Name)
		writeHashString(h, n.ConnectionMode)
		writeHashString(h, n.AgentID)
		writeHashString(h, n.AgentAddr)
		writeHashBool(h, n.Enabled)
		writeHashString(h, n.CoreType)
		writeHashString(h, n.ConfigMode)
		writeHashString(h, n.CoreConfigJSON)
		writeHashString(h, n.ConfigTemplateEnc)
		writeHashString(h, n.InstalledCoresJSON)
		writeHashString(h, n.PublicIPv4)
		writeHashString(h, n.PublicIPv6)
		writeHashString(h, n.PublicDomain)
		writeHashBool(h, n.PublishIPv6)
		writeHashString(h, n.WGIP)
		writeHashString(h, n.RealityMode)
		writeHashString(h, n.RealitySNI)
		writeHashString(h, n.RealityDest)
		writeHashInt(h, n.CoverTLSPort)
		writeHashBool(h, n.ExitSNIMux)
		writeHashInt(h, n.DirectPort)
		writeHashInt(h, n.TransitPort)
		writeHashString(h, n.ClientTransport)
		writeHashString(h, n.TransitTransport)
		writeHashString(h, n.RealityPrivateKeyEnc)
		writeHashString(h, n.RealityPublicKey)
		writeHashString(h, n.RealityShortID)
		writeHashString(h, n.HostLabelBase)
		writeHashString(h, n.LastConfigHash)
		writeHashString(h, n.LastStructuralHash)
		writeHashString(h, n.ObservedConfigHash)
		writeHashString(h, n.LastError)
	}
}

func hashPendingChains(h hash.Hash, chains []store.Chain) {
	writeHashInt(h, len(chains))
	for _, c := range chains {
		writeHashInt64(h, c.ID)
		writeHashString(h, c.Name)
		writeHashString(h, c.Label)
		writeHashInt(h, c.EntryPort)
		writeHashString(h, c.ClientInboundTag)
		writeHashString(h, c.EgressMode)
		writeHashInt64(h, derefInt64(c.GatewayID))
		writeHashBool(h, c.Enabled)
		writeHashInt(h, len(c.Hops))
		for _, hop := range c.Hops {
			writeHashInt(h, hop.HopOrder)
			writeHashString(h, hop.Kind)
			writeHashInt64(h, hop.NodeIDValue())
			writeHashInt64(h, hop.GatewayIDValue())
			writeHashString(h, hop.TransitFamily)
			writeHashString(h, hop.TransitInboundTag)
			writeHashString(h, hop.FallbackTransitInboundTag)
			writeHashString(h, hop.TransitUUID)
		}
	}
}

func hashPendingGateways(h hash.Hash, gateways []store.ExternalGateway) {
	writeHashInt(h, len(gateways))
	for _, gw := range gateways {
		writeHashInt64(h, gw.ID)
		writeHashString(h, gw.Name)
		writeHashString(h, gw.Protocol)
		writeHashString(h, gw.ConfigEnc)
	}
}

func hashPendingSubscriptions(h hash.Hash, subs []store.Subscription, now time.Time) {
	writeHashInt(h, len(subs))
	for _, sub := range subs {
		writeHashInt64(h, sub.ID)
		writeHashInt64(h, sub.UserID)
		writeHashInt64(h, derefInt64(sub.AccessGroupID))
		writeHashString(h, sub.UserStatus)
		writeHashString(h, sub.Status)
		writeHashString(h, effectiveSubscriptionStatus(sub, now))
		writeHashString(h, sub.XrayEmail)
		writeHashString(h, sub.SubToken)
		writeHashString(h, sub.VLESSUUID)
	}
}

func hashPendingSubChains(h hash.Hash, bindings []store.SubscriptionChain) {
	writeHashInt(h, len(bindings))
	for _, sc := range bindings {
		writeHashInt64(h, sc.SubscriptionID)
		writeHashInt64(h, sc.ChainID)
		writeHashString(h, sc.ClientUUID)
	}
}

func hashPendingAccessGroupChains(h hash.Hash, links []store.AccessGroupChain) {
	writeHashInt(h, len(links))
	for _, l := range links {
		writeHashInt64(h, l.GroupID)
		writeHashInt64(h, l.ChainID)
	}
}

func hashPendingMirrors(h hash.Hash, mirrors []store.SubscriptionMirror) {
	writeHashInt(h, len(mirrors))
	for _, m := range mirrors {
		writeHashInt64(h, m.ID)
		writeHashInt64(h, m.NodeID)
		writeHashString(h, m.Domain)
		writeHashString(h, m.ListenMode)
		writeHashInt(h, m.ListenPort)
		writeHashBool(h, m.Enabled)
	}
}

func writeHashString(h hash.Hash, s string) {
	writeHashInt(h, len(s))
	_, _ = h.Write([]byte(s))
}

func writeHashInt(h hash.Hash, v int) {
	writeHashInt64(h, int64(v))
}

func writeHashInt64(h hash.Hash, v int64) {
	var buf [8]byte
	_, _ = binary.Encode(buf[:], binary.LittleEndian, v)
	_, _ = h.Write(buf[:])
}

func writeHashUint64(h hash.Hash, v uint64) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], v)
	_, _ = h.Write(buf[:])
}

func writeHashBool(h hash.Hash, v bool) {
	if v {
		_, _ = h.Write([]byte{1})
		return
	}
	_, _ = h.Write([]byte{0})
}
