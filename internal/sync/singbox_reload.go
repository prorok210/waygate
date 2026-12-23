package sync

import (
	"context"
	"sync"
	"time"
)

const defaultSingboxReloadDebounce = 5 * time.Second

// singboxReloadScheduler manages policy-driven debounced reloads for sing-box nodes
// after quota/expiry user revocations.
//
// Lock invariant: mu is a leaf lock guarding closed, enabled, debounce, timers, and
// wg.Add(1) before releasing mu so close() never races Add(1) against Wait(). Callbacks
// run strictly after mu is unlocked.
type singboxReloadScheduler struct {
	mu       sync.Mutex
	closed   bool
	enabled  bool
	debounce time.Duration
	timers   map[int64]*time.Timer
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func newSingboxReloadScheduler() singboxReloadScheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return singboxReloadScheduler{
		timers: make(map[int64]*time.Timer),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (sc *singboxReloadScheduler) configure(enabled bool, debounce time.Duration) {
	if debounce <= 0 {
		debounce = defaultSingboxReloadDebounce
	}
	sc.mu.Lock()
	sc.enabled = enabled
	sc.debounce = debounce
	if !enabled {
		sc.stopAllTimersLocked()
	}
	sc.mu.Unlock()
}

func (sc *singboxReloadScheduler) schedule(nodeID int64, run func(ctx context.Context)) {
	if nodeID <= 0 || run == nil {
		return
	}
	sc.mu.Lock()
	if sc.closed || !sc.enabled || sc.ctx == nil || sc.ctx.Err() != nil {
		sc.mu.Unlock()
		return
	}
	if sc.timers == nil {
		sc.timers = make(map[int64]*time.Timer)
	}
	if prev, exists := sc.timers[nodeID]; exists {
		prev.Stop()
		delete(sc.timers, nodeID)
	}
	debounce := sc.debounce
	if debounce <= 0 {
		debounce = defaultSingboxReloadDebounce
	}
	ctx := sc.ctx
	var self *time.Timer
	self = time.AfterFunc(debounce, func() {
		sc.mu.Lock()
		if sc.timers[nodeID] != self {
			sc.mu.Unlock()
			return
		}
		delete(sc.timers, nodeID)
		if sc.closed || !sc.enabled || ctx.Err() != nil {
			sc.mu.Unlock()
			return
		}
		// Register active work while holding mu so close() cannot invoke Wait()
		// concurrently with Add(1) from a counter of zero.
		sc.wg.Add(1)
		sc.mu.Unlock()
		defer sc.wg.Done()

		run(ctx)
	})
	sc.timers[nodeID] = self
	sc.mu.Unlock()
}

func (sc *singboxReloadScheduler) cancelNode(nodeID int64) {
	if nodeID <= 0 {
		return
	}
	sc.mu.Lock()
	if timer, ok := sc.timers[nodeID]; ok {
		timer.Stop()
		delete(sc.timers, nodeID)
	}
	sc.mu.Unlock()
}

func (sc *singboxReloadScheduler) close() {
	sc.mu.Lock()
	sc.closed = true
	if sc.cancel != nil {
		sc.cancel()
	}
	sc.stopAllTimersLocked()
	sc.mu.Unlock()
	sc.wg.Wait()
}

func (sc *singboxReloadScheduler) timerCount() int {
	sc.mu.Lock()
	n := len(sc.timers)
	sc.mu.Unlock()
	return n
}

func (sc *singboxReloadScheduler) stopAllTimersLocked() {
	for id, timer := range sc.timers {
		timer.Stop()
		delete(sc.timers, id)
	}
}
