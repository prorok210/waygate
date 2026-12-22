// Package certs provides unified ACME certificate issuance, authoritative NS DNS-01
// propagation verification, X.509 validation, renewal backoff, and managed TLS certificate
// lifecycle orchestration for both subscription mirrors and proxy-core nodes.
package certs

import (
	"sync"
	"time"
)

type keyLockEntry struct {
	mu   sync.Mutex
	refs int
}

// KeyedLocker provides ref-counted per-ID mutual exclusion. Map entries are automatically
// evicted as soon as the last waiter unlocks, guaranteeing zero memory growth as entities
// are created and deleted over time.
type KeyedLocker struct {
	mu    sync.Mutex
	locks map[int64]*keyLockEntry
}

// NewKeyedLocker creates an empty ref-counted per-ID locker.
func NewKeyedLocker() *KeyedLocker {
	return &KeyedLocker{
		locks: make(map[int64]*keyLockEntry),
	}
}

// Lock acquires the exclusive mutex for id and returns an unlock function that releases
// the mutex and evicts the map entry when no other callers reference id.
func (l *KeyedLocker) Lock(id int64) func() {
	entry := l.acquireRef(id)
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		l.releaseRef(id, entry)
	}
}

// TryLock attempts to acquire the exclusive mutex for id without blocking.
// When ok is true, the caller must invoke the returned unlock function.
func (l *KeyedLocker) TryLock(id int64) (func(), bool) {
	entry := l.acquireRef(id)
	if !entry.mu.TryLock() {
		l.releaseRef(id, entry)
		return nil, false
	}
	return func() {
		entry.mu.Unlock()
		l.releaseRef(id, entry)
	}, true
}

// Len returns the number of currently active or contended lock entries.
func (l *KeyedLocker) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.locks)
}

func (l *KeyedLocker) acquireRef(id int64) *keyLockEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.locks == nil {
		l.locks = make(map[int64]*keyLockEntry)
	}
	entry, ok := l.locks[id]
	if !ok {
		entry = &keyLockEntry{}
		l.locks[id] = entry
	}
	entry.refs++
	return entry
}

func (l *KeyedLocker) releaseRef(id int64, entry *keyLockEntry) {
	l.mu.Lock()
	entry.refs--
	if entry.refs <= 0 && l.locks[id] == entry {
		delete(l.locks, id)
	}
	l.mu.Unlock()
}

type backoffState struct {
	failures    int
	nextAttempt time.Time
}

// BackoffTracker tracks per-entity exponential renewal retry backoff with explicit
// deletion and live-set pruning so deleted mirrors or node certs never leak memory.
type BackoffTracker struct {
	minDelay time.Duration
	maxDelay time.Duration

	mu    sync.Mutex
	state map[int64]backoffState
}

// NewBackoffTracker constructs a bounded exponential backoff tracker.
func NewBackoffTracker(minDelay, maxDelay time.Duration) *BackoffTracker {
	if minDelay <= 0 {
		minDelay = 5 * time.Minute
	}
	if maxDelay < minDelay {
		maxDelay = minDelay
	}
	return &BackoffTracker{
		minDelay: minDelay,
		maxDelay: maxDelay,
		state:    make(map[int64]backoffState),
	}
}

// Allow reports whether id is eligible for a scheduled retry at now.
func (b *BackoffTracker) Allow(id int64, now time.Time) bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if st, ok := b.state[id]; ok && now.Before(st.nextAttempt) {
		return false
	}
	return true
}

// RecordFailure increments the failure count for id and advances its next retry deadline.
func (b *BackoffTracker) RecordFailure(id int64, now time.Time) time.Time {
	if b == nil {
		return now
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == nil {
		b.state = make(map[int64]backoffState)
	}
	st := b.state[id]
	st.failures++
	delay := b.minDelay
	for i := 1; i < st.failures; i++ {
		if delay >= b.maxDelay/2 {
			delay = b.maxDelay
			break
		}
		delay *= 2
	}
	if delay > b.maxDelay {
		delay = b.maxDelay
	}
	st.nextAttempt = now.Add(delay)
	b.state[id] = st
	return st.nextAttempt
}

// Reset clears backoff state for id (after a successful renewal or entity deletion).
func (b *BackoffTracker) Reset(id int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.state, id)
	b.mu.Unlock()
}

// PruneExcept removes all entries whose IDs are not present in liveIDs.
func (b *BackoffTracker) PruneExcept(liveIDs map[int64]struct{}) int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	removed := 0
	for id := range b.state {
		if _, alive := liveIDs[id]; !alive {
			delete(b.state, id)
			removed++
		}
	}
	return removed
}

// Len returns the number of tracked entity backoff entries.
func (b *BackoffTracker) Len() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.state)
}
