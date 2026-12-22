package sync

import (
	"context"
	"errors"
	"sync"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/store"
)

type mirrorProvisionSlot struct {
	writeMu sync.Mutex
	execMu  sync.Mutex
	refs    int
}

type mirrorNodeCleanupTarget struct {
	nodeID     int64
	haproxySNI bool
}

type mirrorJobState struct {
	gen             uint64
	active          bool
	cancel          context.CancelFunc
	done            chan struct{}
	pendingAutoDNS  bool
	pendingOldNodes []mirrorNodeCleanupTarget
}

type mirrorProvisionSpec struct {
	mirrorID     int64
	gen          uint64
	runAutoDNS   bool
	runHAProxy   bool
	runACME      bool
	runReconcile bool
	runProbe     bool
	oldNodes     []mirrorNodeCleanupTarget
}

type mirrorUpdatePlan struct {
	spec         mirrorProvisionSpec
	needsAsync   bool
	setProvision bool
	clearACMEErr bool
}

func (m *MirrorManager) spawnBackground(fn func(bgCtx context.Context)) bool {
	m.bgMu.Lock()
	if m.closed || m.bgCtx == nil || m.bgCtx.Err() != nil {
		m.bgMu.Unlock()
		return false
	}
	ctx := m.bgCtx
	m.wg.Add(1)
	m.bgMu.Unlock()

	go func() {
		defer m.wg.Done()
		fn(ctx)
	}()
	return true
}

func (m *MirrorManager) acquireMirrorSlot(mirrorID int64) (*mirrorProvisionSlot, func()) {
	m.provMu.Lock()
	slot, ok := m.provSlots[mirrorID]
	if !ok {
		slot = &mirrorProvisionSlot{}
		m.provSlots[mirrorID] = slot
	}
	slot.refs++
	m.provMu.Unlock()

	var once sync.Once
	return slot, func() {
		once.Do(func() {
			m.provMu.Lock()
			slot.refs--
			if slot.refs <= 0 && m.provSlots[mirrorID] == slot {
				delete(m.provSlots, mirrorID)
			}
			m.provMu.Unlock()
		})
	}
}

func (m *MirrorManager) mirrorJobStateLocked(mirrorID int64) *mirrorJobState {
	st, ok := m.provJobs[mirrorID]
	if !ok {
		st = &mirrorJobState{}
		m.provJobs[mirrorID] = st
	}
	return st
}

func (m *MirrorManager) isProvisioningInFlight(mirrorID int64) bool {
	m.provMu.Lock()
	defer m.provMu.Unlock()
	st, ok := m.provJobs[mirrorID]
	return ok && st.active
}

func (m *MirrorManager) currentGeneration(mirrorID int64) uint64 {
	m.provMu.Lock()
	defer m.provMu.Unlock()
	if st, ok := m.provJobs[mirrorID]; ok {
		return st.gen
	}
	return 0
}

func (m *MirrorManager) isCurrentGeneration(mirrorID int64, gen uint64) bool {
	m.provMu.Lock()
	defer m.provMu.Unlock()
	st, ok := m.provJobs[mirrorID]
	if !ok {
		return gen == 0
	}
	return st.gen == gen
}

func (m *MirrorManager) peekActiveMirrorJob(mirrorID int64) (active, pendingAutoDNS bool, pendingOldNodes []mirrorNodeCleanupTarget) {
	m.provMu.Lock()
	defer m.provMu.Unlock()
	st, ok := m.provJobs[mirrorID]
	if !ok || !st.active {
		return false, false, nil
	}
	return true, st.pendingAutoDNS, append([]mirrorNodeCleanupTarget(nil), st.pendingOldNodes...)
}

func (m *MirrorManager) supersedeMirrorJob(mirrorID int64) (uint64, <-chan struct{}) {
	m.provMu.Lock()
	defer m.provMu.Unlock()
	st := m.mirrorJobStateLocked(mirrorID)
	prevDone := st.done
	if st.cancel != nil {
		st.cancel()
	}
	st.gen++
	st.active = false
	st.cancel = nil
	st.done = nil
	st.pendingAutoDNS = false
	st.pendingOldNodes = nil
	return st.gen, prevDone
}

func (m *MirrorManager) scheduleMirrorProvision(mirrorID int64, spec mirrorProvisionSpec) {
	m.bgMu.Lock()
	if m.closed || m.bgCtx == nil || m.bgCtx.Err() != nil {
		m.bgMu.Unlock()
		return
	}
	parentCtx := m.bgCtx
	m.wg.Add(1)
	m.bgMu.Unlock()

	jobCtx, jobCancel := context.WithCancel(parentCtx)
	done := make(chan struct{})

	m.provMu.Lock()
	st := m.mirrorJobStateLocked(mirrorID)
	if st.cancel != nil {
		st.cancel()
	}
	st.gen++
	gen := st.gen
	st.active = true
	st.cancel = jobCancel
	st.done = done
	st.pendingAutoDNS = spec.runAutoDNS
	st.pendingOldNodes = append([]mirrorNodeCleanupTarget(nil), spec.oldNodes...)
	m.provMu.Unlock()

	spec.mirrorID = mirrorID
	spec.gen = gen

	go func() {
		defer m.wg.Done()
		defer close(done)
		defer jobCancel()
		defer m.finishMirrorJob(mirrorID, gen)
		m.runMirrorProvisionJob(jobCtx, spec)
	}()
}

func (m *MirrorManager) cleanupDeletedMirrorState(mirrorID int64, slot *mirrorProvisionSlot) {
	m.provMu.Lock()
	delete(m.provJobs, mirrorID)
	if cur, ok := m.provSlots[mirrorID]; ok && (slot == nil || cur == slot) && cur.refs <= 0 {
		delete(m.provSlots, mirrorID)
	}
	m.provMu.Unlock()
	m.renewBackoff.Reset(mirrorID)
}

// pruneStaleStateForLiveMirrors evicts in-memory job, slot, and renewal backoff entries
// for mirrors that no longer exist in PostgreSQL (e.g. deleted via node ON DELETE CASCADE).
func (m *MirrorManager) pruneStaleStateForLiveMirrors(liveMirrors []store.SubscriptionMirror) {
	liveIDs := make(map[int64]struct{}, len(liveMirrors))
	liveNodeIDs := make(map[int64]struct{}, len(liveMirrors))
	for _, mir := range liveMirrors {
		liveIDs[mir.ID] = struct{}{}
		liveNodeIDs[mir.NodeID] = struct{}{}
	}
	m.renewBackoff.PruneExcept(liveIDs)

	m.provMu.Lock()
	for id, st := range m.provJobs {
		if _, alive := liveIDs[id]; alive {
			continue
		}
		if st.cancel != nil {
			st.cancel()
		}
		delete(m.provJobs, id)
	}
	for id, slot := range m.provSlots {
		if _, alive := liveIDs[id]; !alive && slot.refs <= 0 {
			delete(m.provSlots, id)
		}
	}
	m.provMu.Unlock()

	m.cacheFlushMu.Lock()
	for nodeID := range m.cacheFlushNodes {
		if _, alive := liveNodeIDs[nodeID]; !alive {
			delete(m.cacheFlushNodes, nodeID)
		}
	}
	m.cacheFlushMu.Unlock()
}

func (m *MirrorManager) pruneDeletedMirrorsFromStore(ctx context.Context) {
	if m == nil || m.store == nil {
		return
	}
	liveMirrors, err := m.store.ListMirrors(ctx, store.MirrorFilter{})
	if err != nil {
		return
	}
	m.pruneStaleStateForLiveMirrors(liveMirrors)
}

// TrackedStateCounts returns the number of currently tracked mirror slots, job entries,
// and renewal backoff entries for observability and leak-prevention testing.
func (m *MirrorManager) TrackedStateCounts() (slots, jobs, backoffs int) {
	if m == nil {
		return 0, 0, 0
	}
	m.provMu.Lock()
	slots = len(m.provSlots)
	jobs = len(m.provJobs)
	m.provMu.Unlock()
	backoffs = m.renewBackoff.Len()
	return slots, jobs, backoffs
}

func (m *MirrorManager) finishMirrorJob(mirrorID int64, gen uint64) {
	m.provMu.Lock()
	if st, ok := m.provJobs[mirrorID]; ok && st.gen == gen {
		st.active = false
		st.cancel = nil
		st.done = nil
		st.pendingAutoDNS = false
		st.pendingOldNodes = nil
	}
	m.provMu.Unlock()
}

func (m *MirrorManager) markAutoDNSCompleted(mirrorID int64, gen uint64) {
	m.provMu.Lock()
	if st, ok := m.provJobs[mirrorID]; ok && st.gen == gen {
		st.pendingAutoDNS = false
	}
	m.provMu.Unlock()
}

func (m *MirrorManager) clearOldNodesPending(mirrorID int64, gen uint64) {
	m.provMu.Lock()
	if st, ok := m.provJobs[mirrorID]; ok && st.gen == gen {
		st.pendingOldNodes = nil
	}
	m.provMu.Unlock()
}

func (m *MirrorManager) notifyIfCurrent(mirrorID int64, gen uint64) {
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	m.bgMu.Lock()
	closed := m.closed
	bgCtx := m.bgCtx
	m.bgMu.Unlock()
	if closed || bgCtx == nil || bgCtx.Err() != nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(bgCtx, defaultMirrorFailureWriteWait)
	defer cancel()
	m.notifyAll(notifyCtx)
}

func (m *MirrorManager) planMirrorCreateProvision(created store.SubscriptionMirror) (mirrorProvisionSpec, bool) {
	runAutoDNS := created.AutoDNS && created.DNSProviderID != nil
	if !created.Enabled {
		if !runAutoDNS {
			return mirrorProvisionSpec{}, false
		}
		return mirrorProvisionSpec{
			mirrorID:   created.ID,
			runAutoDNS: true,
		}, true
	}
	return mirrorProvisionSpec{
		mirrorID:     created.ID,
		runAutoDNS:   runAutoDNS,
		runHAProxy:   created.ListenMode == store.MirrorListenModeHAProxySNI,
		runACME:      IsACMETLSMode(created.TLSMode),
		runReconcile: true,
		runProbe:     true,
	}, true
}

func mergeOldNodeCleanupTargets(
	inherited []mirrorNodeCleanupTarget,
	prev, next store.SubscriptionMirror,
) []mirrorNodeCleanupTarget {
	out := make([]mirrorNodeCleanupTarget, 0, len(inherited)+1)
	seen := make(map[int64]int, len(inherited)+1)
	for _, t := range inherited {
		if t.nodeID <= 0 || t.nodeID == next.NodeID {
			continue
		}
		if idx, ok := seen[t.nodeID]; ok {
			out[idx].haproxySNI = out[idx].haproxySNI || t.haproxySNI
			continue
		}
		seen[t.nodeID] = len(out)
		out = append(out, t)
	}
	if prev.NodeID != next.NodeID && prev.NodeID > 0 {
		ha := prev.ListenMode == store.MirrorListenModeHAProxySNI
		if idx, ok := seen[prev.NodeID]; ok {
			out[idx].haproxySNI = out[idx].haproxySNI || ha
		} else {
			out = append(out, mirrorNodeCleanupTarget{nodeID: prev.NodeID, haproxySNI: ha})
		}
	}
	return out
}

func mirrorAgentConfigChanged(prev, next store.SubscriptionMirror) bool {
	return prev.NodeID != next.NodeID ||
		prev.Domain != next.Domain ||
		prev.ListenMode != next.ListenMode ||
		prev.ListenPort != next.ListenPort ||
		prev.TLSMode != next.TLSMode ||
		prev.CertFingerprint != next.CertFingerprint ||
		prev.Enabled != next.Enabled
}

func mirrorShouldRunAutoDNSOnUpdate(
	prev, next store.SubscriptionMirror,
	in UpdateMirrorInput,
	wasInFlight, inheritedAutoDNS bool,
) bool {
	if mirrorNeedsAutoDNSSync(prev, next, in) {
		return true
	}
	return wasInFlight && inheritedAutoDNS && next.AutoDNS && next.DNSProviderID != nil
}

func (m *MirrorManager) planMirrorUpdate(
	prev, next store.SubscriptionMirror,
	in UpdateMirrorInput,
	wasInFlight, inheritedAutoDNS bool,
	inheritedOldNodes []mirrorNodeCleanupTarget,
) mirrorUpdatePlan {
	oldNodes := mergeOldNodeCleanupTargets(inheritedOldNodes, prev, next)
	runAutoDNS := mirrorShouldRunAutoDNSOnUpdate(prev, next, in, wasInFlight, inheritedAutoDNS)
	haproxyTouched := prev.ListenMode == store.MirrorListenModeHAProxySNI ||
		next.ListenMode == store.MirrorListenModeHAProxySNI
	configChanged := mirrorAgentConfigChanged(prev, next)

	if !next.Enabled {
		return planDisabledMirrorUpdate(next.ID, prev.Enabled, runAutoDNS, haproxyTouched, configChanged, wasInFlight, oldNodes)
	}
	return planEnabledMirrorUpdate(prev, next, runAutoDNS, haproxyTouched, configChanged, wasInFlight, oldNodes)
}

func planDisabledMirrorUpdate(
	mirrorID int64,
	wasEnabled, runAutoDNS, haproxyTouched, configChanged, wasInFlight bool,
	oldNodes []mirrorNodeCleanupTarget,
) mirrorUpdatePlan {
	runHAProxy := haproxyTouched && (configChanged || wasInFlight)
	runReconcile := wasEnabled || configChanged || wasInFlight
	return mirrorUpdatePlan{
		spec: mirrorProvisionSpec{
			mirrorID:     mirrorID,
			runAutoDNS:   runAutoDNS,
			runHAProxy:   runHAProxy,
			runReconcile: runReconcile,
			oldNodes:     oldNodes,
		},
		needsAsync: runAutoDNS || runHAProxy || runReconcile || len(oldNodes) > 0,
	}
}

func planEnabledMirrorUpdate(
	prev, next store.SubscriptionMirror,
	runAutoDNS, haproxyTouched, configChanged, wasInFlight bool,
	oldNodes []mirrorNodeCleanupTarget,
) mirrorUpdatePlan {
	runACME := mirrorNeedsACMEReissue(prev, next)
	notActive := next.Status != store.MirrorStatusActive
	runHAProxy := haproxyTouched && (configChanged || notActive || wasInFlight)
	needsProvision := runAutoDNS || runACME || runHAProxy || configChanged ||
		len(oldNodes) > 0 || notActive || wasInFlight
	if !needsProvision {
		return mirrorUpdatePlan{}
	}
	return mirrorUpdatePlan{
		spec: mirrorProvisionSpec{
			mirrorID:     next.ID,
			runAutoDNS:   runAutoDNS,
			runHAProxy:   runHAProxy,
			runACME:      runACME,
			runReconcile: true,
			runProbe:     true,
			oldNodes:     oldNodes,
		},
		needsAsync:   true,
		setProvision: true,
		clearACMEErr: runAutoDNS || runACME,
	}
}

func (m *MirrorManager) runMirrorProvisionJob(ctx context.Context, spec mirrorProvisionSpec) {
	slot, releaseSlot := m.acquireMirrorSlot(spec.mirrorID)
	defer releaseSlot()
	slot.execMu.Lock()
	defer slot.execMu.Unlock()

	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return
	}

	mir, err := m.store.GetMirror(ctx, spec.mirrorID)
	if err != nil {
		return
	}
	node, err := m.store.GetNodeByID(ctx, mir.NodeID)
	if err != nil {
		return
	}

	if !m.reconcileOldMirrorNodes(ctx, spec) {
		return
	}
	if !m.runProvisionAutoDNSStep(ctx, spec, node, mir) {
		return
	}
	if !m.runProvisionHAProxyStep(ctx, spec, node, mir) {
		return
	}
	if !m.runProvisionACMEStep(ctx, spec, node, &mir) {
		return
	}
	m.runProvisionReconcileStep(ctx, spec, mir)
}

func (m *MirrorManager) reconcileOldMirrorNodes(ctx context.Context, spec mirrorProvisionSpec) bool {
	if len(spec.oldNodes) == 0 {
		return true
	}
	for _, oldNode := range spec.oldNodes {
		if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
			return false
		}
		if oldNode.haproxySNI && m.syncNodeCore != nil {
			if err := m.syncNodeCore(ctx, oldNode.nodeID); err != nil {
				m.logger.Warn("sync old mirror node core failed",
					"mirror_id", spec.mirrorID,
					"node_id", oldNode.nodeID,
					"err", SanitizeReconcileText(err.Error()),
				)
			}
		}
		if err := m.ReconcileNode(ctx, oldNode.nodeID); err != nil {
			m.logger.Warn("reconcile old mirror node failed",
				"mirror_id", spec.mirrorID,
				"node_id", oldNode.nodeID,
				"err", SanitizeReconcileText(err.Error()),
			)
		}
	}
	m.clearOldNodesPending(spec.mirrorID, spec.gen)
	return true
}

func (m *MirrorManager) runProvisionAutoDNSStep(
	ctx context.Context,
	spec mirrorProvisionSpec,
	node *store.Node,
	mir *store.SubscriptionMirror,
) bool {
	if !spec.runAutoDNS || !mir.AutoDNS || mir.DNSProviderID == nil {
		return true
	}
	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return false
	}
	if dnsErr := m.syncMirrorAutoDNS(ctx, node, *mir); dnsErr != nil {
		if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
			return false
		}
		errText := SanitizeReconcileText(dnsErr.Error())
		m.recordACMEFailureForGen(ctx, spec.mirrorID, spec.gen, errText)
		m.markMirrorErrorForGen(ctx, spec.mirrorID, spec.gen, errText)
		m.logger.Warn("mirror auto_dns provisioning failed", "mirror_id", mir.ID, "err", errText)
		m.notifyIfCurrent(spec.mirrorID, spec.gen)
		return false
	}
	m.markAutoDNSCompleted(spec.mirrorID, spec.gen)
	return true
}

func (m *MirrorManager) runProvisionHAProxyStep(
	ctx context.Context,
	spec mirrorProvisionSpec,
	node *store.Node,
	mir *store.SubscriptionMirror,
) bool {
	if !spec.runHAProxy || normalizeNodeCoreType(node.CoreType) != core.CoreTypeHAProxy || m.syncNodeCore == nil {
		return true
	}
	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return false
	}
	if haErr := m.syncNodeCore(ctx, node.ID); haErr != nil {
		if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
			return false
		}
		errText := SanitizeReconcileText(haErr.Error())
		m.recordACMEFailureForGen(ctx, spec.mirrorID, spec.gen, errText)
		m.markMirrorErrorForGen(ctx, spec.mirrorID, spec.gen, errText)
		m.logger.Warn("mirror haproxy_sni sync failed", "mirror_id", mir.ID, "err", errText)
		m.notifyIfCurrent(spec.mirrorID, spec.gen)
		return false
	}
	return true
}

func (m *MirrorManager) runProvisionACMEStep(
	ctx context.Context,
	spec mirrorProvisionSpec,
	node *store.Node,
	mir **store.SubscriptionMirror,
) bool {
	cur := *mir
	if !spec.runACME || !cur.Enabled || !IsACMETLSMode(cur.TLSMode) {
		return true
	}
	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return false
	}
	if acmeErr := m.issueAndPersistCertLocked(ctx, *node, *cur, spec.gen, false); acmeErr != nil {
		if ctx.Err() == nil && m.isCurrentGeneration(spec.mirrorID, spec.gen) {
			m.logger.Warn("mirror ACME issuance failed", "mirror_id", cur.ID, "err", SanitizeReconcileText(acmeErr.Error()))
			m.notifyIfCurrent(spec.mirrorID, spec.gen)
		}
		return false
	}
	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return false
	}
	refreshed, gerr := m.store.GetMirror(ctx, cur.ID)
	if gerr != nil {
		return false
	}
	*mir = refreshed
	return true
}

func (m *MirrorManager) runProvisionReconcileStep(
	ctx context.Context,
	spec mirrorProvisionSpec,
	mir *store.SubscriptionMirror,
) {
	if !spec.runReconcile {
		m.notifyIfCurrent(spec.mirrorID, spec.gen)
		return
	}
	if ctx.Err() != nil || !m.isCurrentGeneration(spec.mirrorID, spec.gen) {
		return
	}
	if syncErr := m.reconcileAndProbeForGen(ctx, mir, spec.gen, spec.runProbe); syncErr != nil {
		if ctx.Err() == nil && !errors.Is(syncErr, store.ErrNotFound) && m.isCurrentGeneration(spec.mirrorID, spec.gen) {
			m.logger.Warn("mirror sync after write failed", "mirror_id", mir.ID, "err", SanitizeReconcileText(syncErr.Error()))
		}
	}
	m.notifyIfCurrent(spec.mirrorID, spec.gen)
}

func (m *MirrorManager) reconcileAndProbeForGen(
	ctx context.Context,
	mir *store.SubscriptionMirror,
	gen uint64,
	probe bool,
) error {
	statuses, err := m.reconcileNodeWithStatuses(ctx, mir.NodeID, nil)
	if err != nil {
		return err
	}
	if !probe || !mir.Enabled {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.isCurrentGeneration(mir.ID, gen) {
		return nil
	}
	fresh, err := m.store.GetMirror(ctx, mir.ID)
	if err != nil {
		return err
	}
	if !fresh.Enabled {
		return nil
	}
	if st, ok := statuses[mir.ID]; ok && agentMirrorMatchesRunning(st, *fresh) {
		m.probeAndUpdateMirrorForGen(ctx, *fresh, true, gen)
		return nil
	}
	now := m.clock()
	if failures, reason, failed := m.mirrorProbePreconditionError(*fresh, now); failed {
		m.recordMirrorPreconditionFailureForGen(ctx, fresh.ID, gen, now, failures, reason)
		return nil
	}
	m.ensureMirrorNotRunningErrorForGen(ctx, fresh.ID, gen, now, statuses[mir.ID])
	return nil
}

func (m *MirrorManager) markMirrorErrorForGen(ctx context.Context, mirrorID int64, gen uint64, reason string) {
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultMirrorFailureWriteWait)
	defer cancel()
	fresh, err := m.store.GetMirror(writeCtx, mirrorID)
	if err != nil || !fresh.Enabled {
		return
	}
	now := m.clock()
	_ = m.store.UpdateMirrorRuntime(writeCtx, mirrorID, store.MirrorRuntimeUpdate{
		Status:              store.MirrorStatusError,
		LastCheckAt:         &now,
		LastLatencyMs:       fresh.LastLatencyMs,
		ConsecutiveFailures: max(fresh.ConsecutiveFailures, mirrorFailureHysteresis),
		LastError:           reason,
	})
}

func (m *MirrorManager) probeAndUpdateMirrorForGen(
	ctx context.Context,
	mir store.SubscriptionMirror,
	agentRunning bool,
	gen uint64,
) {
	now := m.clock()
	if !mir.Enabled {
		return
	}
	if failures, reason, failed := m.mirrorProbePreconditionError(mir, now); failed {
		m.recordMirrorPreconditionFailureForGen(ctx, mir.ID, gen, now, failures, reason)
		return
	}

	latencyMs, err := m.probeHTTPS(ctx, mir)
	if errors.Is(ctx.Err(), context.Canceled) || !m.isCurrentGeneration(mir.ID, gen) {
		return
	}
	if err == nil {
		m.writeMirrorRuntimeForGen(ctx, mir.ID, gen, store.MirrorRuntimeUpdate{
			Status:              store.MirrorStatusActive,
			LastCheckAt:         &now,
			LastLatencyMs:       latencyMs,
			ConsecutiveFailures: 0,
			LastError:           "",
		})
		return
	}

	failures := mir.ConsecutiveFailures + 1
	nextStatus := nextMirrorFailureStatus(mir.Status, failures)
	m.writeMirrorRuntimeForGen(ctx, mir.ID, gen, store.MirrorRuntimeUpdate{
		Status:              nextStatus,
		LastCheckAt:         &now,
		LastLatencyMs:       latencyMs,
		ConsecutiveFailures: failures,
		LastError:           formatMirrorProbeError(mir, err, agentRunning),
	})
}

func (m *MirrorManager) writeMirrorRuntimeForGen(
	ctx context.Context,
	mirrorID int64,
	gen uint64,
	update store.MirrorRuntimeUpdate,
) {
	slot, releaseSlot := m.acquireMirrorSlot(mirrorID)
	defer releaseSlot()
	slot.writeMu.Lock()
	defer slot.writeMu.Unlock()
	if !m.isCurrentGeneration(mirrorID, gen) {
		return
	}
	fresh, err := m.store.GetMirror(ctx, mirrorID)
	if err != nil || !fresh.Enabled {
		return
	}
	_ = m.store.UpdateMirrorRuntime(ctx, mirrorID, update)
}
