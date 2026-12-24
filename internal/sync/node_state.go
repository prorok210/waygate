package sync

import (
	"hash"
	"slices"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/proto"
)

// syncerHooks guards optional runtime event callbacks behind a single leaf RWMutex.
// Callers copy the function pointer under RLock and invoke it outside the lock so
// callbacks can freely re-enter ClusterSyncer without lock-order inversions.
type syncerHooks struct {
	mu                 sync.RWMutex
	onTopologyChanged  func()
	onPendingChanged   func()
	onTokenDeactivated func(token string)
}

func (h *syncerHooks) setOnTopologyChanged(fn func()) {
	h.mu.Lock()
	h.onTopologyChanged = fn
	h.mu.Unlock()
}

func (h *syncerHooks) topologyChangedFn() func() {
	h.mu.RLock()
	fn := h.onTopologyChanged
	h.mu.RUnlock()
	return fn
}

func (h *syncerHooks) setOnPendingChanged(fn func()) {
	h.mu.Lock()
	h.onPendingChanged = fn
	h.mu.Unlock()
}

func (h *syncerHooks) pendingChangedFn() func() {
	h.mu.RLock()
	fn := h.onPendingChanged
	h.mu.RUnlock()
	return fn
}

func (h *syncerHooks) setOnTokenDeactivated(fn func(token string)) {
	h.mu.Lock()
	h.onTokenDeactivated = fn
	h.mu.Unlock()
}

func (h *syncerHooks) tokenDeactivatedFn() func(token string) {
	h.mu.RLock()
	fn := h.onTokenDeactivated
	h.mu.RUnlock()
	return fn
}

// nodeRuntimeState holds per-node applied config hashes, pending hash baselines,
// agent TLS cert directories, and the active NodeTLSCertManager pointer.
//
// Lock invariant: mu is a leaf lock. Methods never perform I/O, invoke callbacks,
// or acquire any other lock while holding mu.
type nodeRuntimeState struct {
	mu              sync.Mutex
	tlsCertMgr      *NodeTLSCertManager
	applied         map[int64]nodeAppliedConfig
	pendingApplied  map[int64]nodeAppliedConfig
	tlsCertsDirs    map[int64]string
	transportErrors map[int64]string
}

func (st *nodeRuntimeState) setTLSCertManager(mgr *NodeTLSCertManager) {
	st.mu.Lock()
	st.tlsCertMgr = mgr
	st.mu.Unlock()
}

func (st *nodeRuntimeState) getTLSCertManager() *NodeTLSCertManager {
	st.mu.Lock()
	mgr := st.tlsCertMgr
	st.mu.Unlock()
	return mgr
}

func (st *nodeRuntimeState) recordTLSCertsDir(nodeID int64, dir string) bool {
	trimmed := strings.TrimSpace(dir)
	if nodeID <= 0 || trimmed == "" {
		return false
	}
	clean, err := proto.ValidateTLSCertsDir(trimmed)
	if err != nil {
		return false
	}
	st.mu.Lock()
	if st.tlsCertsDirs == nil {
		st.tlsCertsDirs = make(map[int64]string)
	}
	st.tlsCertsDirs[nodeID] = clean
	st.mu.Unlock()
	return true
}

func (st *nodeRuntimeState) tlsCertsDir(nodeID int64) string {
	if nodeID <= 0 {
		return ""
	}
	st.mu.Lock()
	dir := st.tlsCertsDirs[nodeID]
	st.mu.Unlock()
	return dir
}

func (st *nodeRuntimeState) recordApplied(nodeID int64, cfg nodeAppliedConfig) bool {
	if nodeID <= 0 || cfg.fullHash == "" || cfg.structuralHash == "" {
		return false
	}
	cfg.agentAddr = strings.TrimSpace(cfg.agentAddr)
	cfg.fullHash = strings.ToLower(strings.TrimSpace(cfg.fullHash))
	cfg.structuralHash = strings.ToLower(strings.TrimSpace(cfg.structuralHash))
	st.mu.Lock()
	if st.applied == nil {
		st.applied = make(map[int64]nodeAppliedConfig)
	}
	st.applied[nodeID] = cfg
	delete(st.pendingApplied, nodeID)
	st.mu.Unlock()
	return true
}

func (st *nodeRuntimeState) stashPendingApplied(nodeID int64, cfg nodeAppliedConfig) bool {
	if nodeID <= 0 || cfg.agentAddr == "" {
		return false
	}
	st.mu.Lock()
	if st.pendingApplied == nil {
		st.pendingApplied = make(map[int64]nodeAppliedConfig)
	}
	st.pendingApplied[nodeID] = cfg
	st.mu.Unlock()
	return true
}

func (st *nodeRuntimeState) getPendingApplied(nodeID int64) (nodeAppliedConfig, bool) {
	if nodeID <= 0 {
		return nodeAppliedConfig{}, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	cfg, ok := st.pendingApplied[nodeID]
	return cfg, ok
}

func (st *nodeRuntimeState) getApplied(nodeID int64) (nodeAppliedConfig, bool) {
	if nodeID <= 0 {
		return nodeAppliedConfig{}, false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	cfg, ok := st.applied[nodeID]
	return cfg, ok
}

func (st *nodeRuntimeState) clearApplied(nodeID int64) {
	if nodeID <= 0 {
		return
	}
	st.mu.Lock()
	delete(st.applied, nodeID)
	st.mu.Unlock()
}

func (st *nodeRuntimeState) recordTransportError(nodeID int64, msg string) {
	if nodeID <= 0 {
		return
	}
	trimmed := strings.TrimSpace(msg)
	st.mu.Lock()
	if trimmed == "" {
		delete(st.transportErrors, nodeID)
	} else {
		if st.transportErrors == nil {
			st.transportErrors = make(map[int64]string)
		}
		st.transportErrors[nodeID] = trimmed
	}
	st.mu.Unlock()
}

func (st *nodeRuntimeState) transportError(nodeID int64) string {
	if nodeID <= 0 {
		return ""
	}
	st.mu.Lock()
	msg := st.transportErrors[nodeID]
	st.mu.Unlock()
	return msg
}

func (st *nodeRuntimeState) clearTransportError(nodeID int64, expected string) {
	if nodeID <= 0 {
		return
	}
	st.mu.Lock()
	if expected == "" || st.transportErrors[nodeID] == expected {
		delete(st.transportErrors, nodeID)
	}
	st.mu.Unlock()
}

func (st *nodeRuntimeState) evictNode(nodeID int64) {
	if nodeID <= 0 {
		return
	}
	st.mu.Lock()
	delete(st.applied, nodeID)
	delete(st.pendingApplied, nodeID)
	delete(st.tlsCertsDirs, nodeID)
	delete(st.transportErrors, nodeID)
	st.mu.Unlock()
}

func (st *nodeRuntimeState) evictByAddr(addr string) bool {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return false
	}
	evicted := false
	st.mu.Lock()
	for id, cfg := range st.applied {
		if cfg.agentAddr == trimmed {
			delete(st.applied, id)
			delete(st.tlsCertsDirs, id)
			delete(st.transportErrors, id)
			evicted = true
		}
	}
	for id, cfg := range st.pendingApplied {
		if cfg.agentAddr == trimmed {
			delete(st.pendingApplied, id)
			evicted = true
		}
	}
	st.mu.Unlock()
	return evicted
}

func (st *nodeRuntimeState) writeFingerprint(h hash.Hash) {
	st.mu.Lock()
	appliedIDs := make([]int64, 0, len(st.applied))
	for id := range st.applied {
		appliedIDs = append(appliedIDs, id)
	}
	slices.Sort(appliedIDs)
	writeHashInt(h, len(appliedIDs))
	for _, id := range appliedIDs {
		cfg := st.applied[id]
		writeHashInt64(h, id)
		writeHashString(h, cfg.agentAddr)
		writeHashString(h, cfg.fullHash)
		writeHashString(h, cfg.structuralHash)
		writeHashString(h, cfg.chainRoutingSig)
		writeHashString(h, cfg.nodeStructSig)
		writeHashString(h, cfg.usersHash)
	}

	certIDs := make([]int64, 0, len(st.tlsCertsDirs))
	for id := range st.tlsCertsDirs {
		certIDs = append(certIDs, id)
	}
	slices.Sort(certIDs)
	writeHashInt(h, len(certIDs))
	for _, id := range certIDs {
		writeHashInt64(h, id)
		writeHashString(h, st.tlsCertsDirs[id])
	}
	st.mu.Unlock()
}
