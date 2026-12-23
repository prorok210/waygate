package chains

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/driver"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	postCommitSyncTimeout  = 60 * time.Second
	postCommitAuditTimeout = 10 * time.Second
)

func detachedTimeoutContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

type Service struct {
	Store                      *store.Store
	Cipher                     auth.Cipher
	Syncer                     *clustersync.ClusterSyncer
	Registry                   *core.Registry
	Audit                      *auth.AuditLogger
	ResolveIPs                 func(context.Context, string) ([]netip.Addr, error)
	DefaultProbeURL            string
	DefaultTransitPayloadURL   string
	DefaultTransitPayloadBytes int
	ProbeTimeout               time.Duration
	RevertTimeout              time.Duration
	Now                        func() time.Time
	ReconcileMu                *sync.Mutex
	OnChainsChanged            func(context.Context)
	OnPendingChanged           func()
}

func (c *Service) effectiveRegistry() *core.Registry {
	if c == nil {
		return effectiveRegistry(nil)
	}
	return effectiveRegistry(c.Registry)
}

func effectiveRegistry(reg *core.Registry) *core.Registry {
	if reg != nil {
		return reg
	}
	return driver.DefaultRegistry()
}

func (c *Service) notifyPendingChanged() {
	if c != nil && c.OnPendingChanged != nil {
		c.OnPendingChanged()
	}
}

func (c *Service) notifyChainsChanged(ctx context.Context) {
	if c == nil || c.OnChainsChanged == nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.effectiveRevertTimeout())
	defer cancel()
	c.OnChainsChanged(notifyCtx)
}

func (c *Service) prevalidateSnapshotDNS(ctx context.Context, snap *store.ClusterSnapshot) error {
	if c == nil || c.Syncer == nil || snap == nil {
		return nil
	}
	valCtx, cancelVal := detachedTimeoutContext(ctx, postCommitSyncTimeout)
	defer cancelVal()
	if valErr := c.Syncer.PrevalidateClusterSnapshotDNS(valCtx, snap); valErr != nil {
		return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
	}
	if valErr := c.Syncer.ValidateClusterSnapshot(valCtx, snap); valErr != nil {
		return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
	}
	return nil
}

func (c *Service) validateSnapshotInTx(ctx context.Context, snap *store.ClusterSnapshot) error {
	if c == nil || c.Syncer == nil || snap == nil {
		return nil
	}
	valCtx, cancelVal := detachedTimeoutContext(ctx, postCommitSyncTimeout)
	defer cancelVal()
	if valErr := c.Syncer.ValidateClusterSnapshotInTx(valCtx, snap); valErr != nil {
		return fmt.Errorf("%w: %w", ErrChainReconcileFailed, valErr)
	}
	return nil
}

func cloneChainForPrevalidation(src store.Chain) store.Chain {
	cp := src
	if src.GatewayID != nil {
		gwID := *src.GatewayID
		cp.GatewayID = &gwID
	}
	if len(src.Hops) > 0 {
		cp.Hops = make([]store.ChainHop, len(src.Hops))
		for i, h := range src.Hops {
			if h.NodeID != nil {
				nid := *h.NodeID
				h.NodeID = &nid
			}
			if h.GatewayID != nil {
				gid := *h.GatewayID
				h.GatewayID = &gid
			}
			cp.Hops[i] = h
		}
	}
	return cp
}

func canPrevalidateChainCandidate(reg *core.Registry, snap *store.ClusterSnapshot, cand *store.Chain, prev *store.Chain) bool {
	return prepareAndValidateChainWithSnapshotWithRegistry(reg, snap, cand, prev) == nil
}

func (c *Service) prevalidateCreateChainDNS(ctx context.Context, chain *store.Chain) error {
	if chain == nil || !chain.Enabled || c.Syncer == nil {
		return nil
	}
	preSnap, err := c.Store.LoadClusterSnapshot(ctx)
	if err != nil {
		return err
	}
	cand := cloneChainForPrevalidation(*chain)
	if !canPrevalidateChainCandidate(c.effectiveRegistry(), preSnap, &cand, nil) {
		// Let the authoritative serialized WithTopologyTx return validation errors against locked state.
		return nil
	}
	return c.prevalidateSnapshotDNS(ctx, cloneSnapshotWithCreatedChain(preSnap, cand))
}

func (c *Service) prevalidateUpdateChainDNS(ctx context.Context, chain *store.Chain) error {
	if chain == nil || c.Syncer == nil {
		return nil
	}
	preSnap, err := c.Store.LoadClusterSnapshot(ctx)
	if err != nil {
		return err
	}
	prevPre, ok := findChainInSnapshot(preSnap.Chains, chain.ID)
	if !ok || (!prevPre.Enabled && !chain.Enabled) {
		return nil
	}
	cand := cloneChainForPrevalidation(*chain)
	if !canPrevalidateChainCandidate(c.effectiveRegistry(), preSnap, &cand, &prevPre) {
		return nil
	}
	uuidPlan, err := planChainUUIDReallocationsFromSnapshot(preSnap, &cand)
	if err != nil {
		return err
	}
	return c.prevalidateSnapshotDNS(ctx, cloneSnapshotWithUpdatedChain(preSnap, cand, uuidPlan))
}

func (c *Service) prevalidateDeleteChainDNS(ctx context.Context, id int64) error {
	if c.Syncer == nil {
		return nil
	}
	preSnap, err := c.Store.LoadClusterSnapshot(ctx)
	if err != nil {
		return err
	}
	prevPre, ok := findChainInSnapshot(preSnap.Chains, id)
	if !ok || !prevPre.Enabled {
		return nil
	}
	return c.prevalidateSnapshotDNS(ctx, cloneSnapshotWithoutChain(preSnap, id))
}

func runWithDNSCacheRetry(prevalidate func() error, runTx func() error) error {
	for attempt := range 2 {
		if err := prevalidate(); err != nil {
			return err
		}
		err := runTx()
		if err == nil || !errors.Is(err, clustersync.ErrDNSCacheMiss) || attempt == 1 {
			return err
		}
	}
	return nil
}

func (c *Service) CreateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error) {
	if chain == nil {
		return nil, fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	orig := cloneChainForPrevalidation(*chain)
	err := runWithDNSCacheRetry(
		func() error { return c.prevalidateCreateChainDNS(ctx, &orig) },
		func() error {
			*chain = cloneChainForPrevalidation(orig)
			unlock := c.lockReconcile()
			defer unlock()
			return c.Store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
				snap, err := ttx.LoadSnapshot(txCtx)
				if err != nil {
					return err
				}
				if err := prepareAndValidateChainWithSnapshotWithRegistry(c.effectiveRegistry(), snap, chain, nil); err != nil {
					return err
				}
				if chain.Enabled && c.Syncer != nil {
					if err := c.validateSnapshotInTx(txCtx, cloneSnapshotWithCreatedChain(snap, *chain)); err != nil {
						return err
					}
				}
				return ttx.CreateChain(txCtx, chain)
			})
		},
	)
	if err != nil {
		return nil, err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.create", chain.ID, chainAuditMeta(chain))
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return c.Store.GetChainByID(readCtx, chain.ID)
}

func (c *Service) GetChain(ctx context.Context, id int64) (*store.Chain, error) {
	return c.Store.GetChainByID(ctx, id)
}

func (c *Service) ListChains(ctx context.Context) ([]store.Chain, error) {
	return c.Store.ListChains(ctx)
}

func (c *Service) UpdateChain(ctx context.Context, actor string, chain *store.Chain) (*store.Chain, error) {
	if chain == nil {
		return nil, fmt.Errorf("%w: chain is required", store.ErrInvalidInput)
	}
	orig := cloneChainForPrevalidation(*chain)
	err := runWithDNSCacheRetry(
		func() error { return c.prevalidateUpdateChainDNS(ctx, &orig) },
		func() error {
			*chain = cloneChainForPrevalidation(orig)
			unlock := c.lockReconcile()
			defer unlock()
			return c.Store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
				snap, err := ttx.LoadSnapshot(txCtx)
				if err != nil {
					return err
				}
				prev, ok := findChainInSnapshot(snap.Chains, chain.ID)
				if !ok {
					return store.ErrNotFound
				}
				if err := prepareAndValidateChainWithSnapshotWithRegistry(c.effectiveRegistry(), snap, chain, &prev); err != nil {
					return err
				}
				uuidPlan, err := planChainUUIDReallocationsFromSnapshot(snap, chain)
				if err != nil {
					return err
				}
				if (prev.Enabled || chain.Enabled) && c.Syncer != nil {
					if err := c.validateSnapshotInTx(txCtx, cloneSnapshotWithUpdatedChain(snap, *chain, uuidPlan)); err != nil {
						return err
					}
				}
				return ttx.UpdateChainWithBindings(txCtx, chain, toStoreBindingUpdates(uuidPlan))
			})
		},
	)
	if err != nil {
		return nil, err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.update", chain.ID, chainAuditMeta(chain))
	readCtx, cancelRead := detachedTimeoutContext(ctx, postCommitAuditTimeout)
	defer cancelRead()
	return c.Store.GetChainByID(readCtx, chain.ID)
}

func findChainInSnapshot(chains []store.Chain, id int64) (store.Chain, bool) {
	for i := range chains {
		if chains[i].ID == id {
			return chains[i], true
		}
	}
	return store.Chain{}, false
}

func cloneSnapshotWithCreatedChain(snap *store.ClusterSnapshot, cand store.Chain) *store.ClusterSnapshot {
	cp := *snap
	cand.ID = nextCandidateChainID(0, snap.Chains)
	cp.Chains = make([]store.Chain, 0, len(snap.Chains)+1)
	cp.Chains = append(cp.Chains, snap.Chains...)
	cp.Chains = append(cp.Chains, cand)
	return &cp
}

func cloneSnapshotWithUpdatedChain(snap *store.ClusterSnapshot, updated store.Chain, plan []subscriptionBindingChange) *store.ClusterSnapshot {
	cp := *snap
	cp.Chains = make([]store.Chain, len(snap.Chains))
	for i := range snap.Chains {
		if snap.Chains[i].ID == updated.ID {
			cp.Chains[i] = updated
		} else {
			cp.Chains[i] = snap.Chains[i]
		}
	}
	if len(plan) == 0 {
		return &cp
	}
	replacedBySub := make(map[int64][]store.SubscriptionChain, len(plan))
	for _, ch := range plan {
		replacedBySub[ch.subID] = ch.nextBindings
	}
	nextBindings := make([]store.SubscriptionChain, 0, len(snap.SubscriptionChains))
	emitted := make(map[int64]bool, len(plan))
	for _, sc := range snap.SubscriptionChains {
		if repl, ok := replacedBySub[sc.SubscriptionID]; ok {
			if !emitted[sc.SubscriptionID] {
				nextBindings = append(nextBindings, repl...)
				emitted[sc.SubscriptionID] = true
			}
			continue
		}
		nextBindings = append(nextBindings, sc)
	}
	cp.SubscriptionChains = nextBindings
	return &cp
}

func cloneSnapshotWithoutChain(snap *store.ClusterSnapshot, chainID int64) *store.ClusterSnapshot {
	cp := *snap
	cp.Chains = make([]store.Chain, 0, len(snap.Chains))
	for i := range snap.Chains {
		if snap.Chains[i].ID != chainID {
			cp.Chains = append(cp.Chains, snap.Chains[i])
		}
	}
	cp.SubscriptionChains = make([]store.SubscriptionChain, 0, len(snap.SubscriptionChains))
	for _, sc := range snap.SubscriptionChains {
		if sc.ChainID != chainID {
			cp.SubscriptionChains = append(cp.SubscriptionChains, sc)
		}
	}
	return &cp
}

func toStoreBindingUpdates(plan []subscriptionBindingChange) []store.SubscriptionBindingsUpdate {
	if len(plan) == 0 {
		return nil
	}
	out := make([]store.SubscriptionBindingsUpdate, len(plan))
	for i, ch := range plan {
		out[i] = store.SubscriptionBindingsUpdate{
			SubscriptionID: ch.subID,
			Bindings:       ch.nextBindings,
		}
	}
	return out
}

type chainEntryPortKey struct {
	nodeID int64
	bucket string
}

type subscriptionBindingChange struct {
	subID        int64
	origBindings []store.SubscriptionChain
	nextBindings []store.SubscriptionChain
}

func resolveAdapterTerminatingNodeID(c *store.Chain, nodeByID map[int64]store.Node) int64 {
	if c == nil || len(c.Hops) == 0 {
		return 0
	}
	hops := append([]store.ChainHop(nil), c.Hops...)
	sort.Slice(hops, func(i, j int) bool {
		return hops[i].HopOrder < hops[j].HopOrder
	})
	for _, h := range hops {
		if !h.IsNode() || h.NodeID == nil || *h.NodeID <= 0 {
			continue
		}
		if nodeByID != nil {
			if n, ok := nodeByID[*h.NodeID]; ok && strings.EqualFold(strings.TrimSpace(n.CoreType), core.CoreTypeHAProxy) {
				continue
			}
		}
		return *h.NodeID
	}
	if hops[0].IsNode() && hops[0].NodeID != nil {
		return *hops[0].NodeID
	}
	return 0
}

func adapterChainEntryPortKey(c *store.Chain, nodeByID map[int64]store.Node) (chainEntryPortKey, bool) {
	termNodeID := resolveAdapterTerminatingNodeID(c, nodeByID)
	if termNodeID <= 0 {
		return chainEntryPortKey{}, false
	}
	if tag := strings.TrimSpace(c.ClientInboundTag); tag != "" {
		return chainEntryPortKey{nodeID: termNodeID, bucket: "tag:" + tag}, true
	}
	port := c.EntryPort
	if port == 0 {
		port = topology.DefaultPublicPort
	}
	return chainEntryPortKey{nodeID: termNodeID, bucket: "port:" + strconv.Itoa(port)}, true
}

func planChainUUIDReallocationsFromSnapshot(snap *store.ClusterSnapshot, updated *store.Chain) ([]subscriptionBindingChange, error) {
	nodeByID := make(map[int64]store.Node, len(snap.Nodes))
	for _, n := range snap.Nodes {
		nodeByID[n.ID] = n
	}

	targetKey, ok := adapterChainEntryPortKey(updated, nodeByID)
	if !ok {
		return nil, nil
	}

	samePortOthers := findOtherChainsOnEntryPort(snap.Chains, updated.ID, targetKey, nodeByID)
	bindingsBySub, usedUUIDs, updatedBindings := partitionBindingsForCollisionCheck(snap.SubscriptionChains, samePortOthers, updated.ID)
	if len(updatedBindings) == 0 {
		return nil, nil
	}
	return buildUUIDReallocationPlan(updated.ID, bindingsBySub, usedUUIDs, updatedBindings)
}

func findOtherChainsOnEntryPort(allChains []store.Chain, excludeID int64, targetKey chainEntryPortKey, nodeByID map[int64]store.Node) map[int64]bool {
	samePortOthers := make(map[int64]bool)
	for i := range allChains {
		ch := &allChains[i]
		if ch.ID == excludeID {
			continue
		}
		if k, ok := adapterChainEntryPortKey(ch, nodeByID); ok && k == targetKey {
			samePortOthers[ch.ID] = true
		}
	}
	return samePortOthers
}

func partitionBindingsForCollisionCheck(
	allBindings []store.SubscriptionChain,
	samePortOthers map[int64]bool,
	updatedChainID int64,
) (map[int64][]store.SubscriptionChain, map[string]bool, []store.SubscriptionChain) {
	bindingsBySub := make(map[int64][]store.SubscriptionChain)
	usedUUIDs := make(map[string]bool)
	var updatedBindings []store.SubscriptionChain
	for _, b := range allBindings {
		bindingsBySub[b.SubscriptionID] = append(bindingsBySub[b.SubscriptionID], b)
		if samePortOthers[b.ChainID] {
			usedUUIDs[b.ClientUUID] = true
		}
		if b.ChainID == updatedChainID {
			updatedBindings = append(updatedBindings, b)
		}
	}
	return bindingsBySub, usedUUIDs, updatedBindings
}

func buildUUIDReallocationPlan(
	updatedChainID int64,
	bindingsBySub map[int64][]store.SubscriptionChain,
	usedUUIDs map[string]bool,
	updatedBindings []store.SubscriptionChain,
) ([]subscriptionBindingChange, error) {
	var plan []subscriptionBindingChange
	for _, b := range updatedBindings {
		if !usedUUIDs[b.ClientUUID] {
			usedUUIDs[b.ClientUUID] = true
			continue
		}
		fresh, err := allocateUniqueBindingUUID(usedUUIDs)
		if err != nil {
			return nil, fmt.Errorf("reallocate client_uuid for chain %d subscription %d: %w", updatedChainID, b.SubscriptionID, err)
		}
		usedUUIDs[fresh] = true
		orig := cloneSubscriptionBindings(bindingsBySub[b.SubscriptionID])
		next := replaceChainBindingUUID(bindingsBySub[b.SubscriptionID], updatedChainID, fresh)
		plan = append(plan, subscriptionBindingChange{
			subID:        b.SubscriptionID,
			origBindings: orig,
			nextBindings: next,
		})
	}
	return plan, nil
}

func replaceChainBindingUUID(in []store.SubscriptionChain, chainID int64, newUUID string) []store.SubscriptionChain {
	next := cloneSubscriptionBindings(in)
	for i := range next {
		if next[i].ChainID == chainID {
			next[i].ClientUUID = newUUID
			break
		}
	}
	return next
}

func allocateUniqueBindingUUID(used map[string]bool) (string, error) {
	for i := 0; i < 8; i++ {
		fresh, err := generateUUIDv4()
		if err != nil {
			return "", err
		}
		if !used[fresh] {
			return fresh, nil
		}
	}
	return "", errors.New("failed to allocate unique client_uuid")
}

func cloneSubscriptionBindings(in []store.SubscriptionChain) []store.SubscriptionChain {
	out := make([]store.SubscriptionChain, len(in))
	copy(out, in)
	return out
}

func (c *Service) DeleteChain(ctx context.Context, actor string, id int64) error {
	var deletedPrev *store.Chain
	err := runWithDNSCacheRetry(
		func() error { return c.prevalidateDeleteChainDNS(ctx, id) },
		func() error {
			unlock := c.lockReconcile()
			defer unlock()
			return c.Store.WithTopologyTx(ctx, func(txCtx context.Context, ttx *store.TopologyTx) error {
				snap, err := ttx.LoadSnapshot(txCtx)
				if err != nil {
					return err
				}
				prev, ok := findChainInSnapshot(snap.Chains, id)
				if !ok {
					return store.ErrNotFound
				}
				if prev.Enabled && c.Syncer != nil {
					if err := c.validateSnapshotInTx(txCtx, cloneSnapshotWithoutChain(snap, id)); err != nil {
						return err
					}
				}
				if err := ttx.DeleteChain(txCtx, id); err != nil {
					return err
				}
				deletedPrev = &prev
				return nil
			})
		},
	)
	if err != nil {
		return err
	}

	c.notifyChainsChanged(ctx)
	c.notifyPendingChanged()
	c.recordAudit(ctx, actor, "chain.delete", id, chainAuditMeta(deletedPrev))
	return nil
}
