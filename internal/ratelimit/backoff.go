package ratelimit

import (
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBackoffThreshold is the number of consecutive failures before exponential backoff engages.
	DefaultBackoffThreshold = 5
	// DefaultBackoffBaseDelay is the initial cooldown once Threshold failures are reached.
	DefaultBackoffBaseDelay = 5 * time.Second
	// DefaultBackoffMultiplier scales cooldown on each subsequent consecutive failure.
	DefaultBackoffMultiplier = 3
	// DefaultBackoffMaxDelay caps the cooldown so accounts are never permanently locked out.
	DefaultBackoffMaxDelay = 5 * time.Minute
	// DefaultBackoffIdleReset clears failure history after this much inactivity.
	DefaultBackoffIdleReset = 15 * time.Minute
)

// AccountBackoffConfig configures a bounded per-account exponential backoff tracker.
type AccountBackoffConfig struct {
	Threshold  int
	BaseDelay  time.Duration
	Multiplier int
	MaxDelay   time.Duration
	IdleReset  time.Duration
	MaxEntries int
	Now        func() time.Time
}

type accountBackoffEntry struct {
	failures     int
	blockedUntil time.Time
	lastSeen     time.Time
}

// AccountBackoff tracks consecutive authentication failures per account identifier
// with bounded exponential cooldowns (never permanent lockout) and eviction protection
// so random-username floods cannot evict actively throttled targets.
type AccountBackoff struct {
	mu         sync.Mutex
	threshold  int
	baseDelay  time.Duration
	multiplier int
	maxDelay   time.Duration
	idleReset  time.Duration
	maxEntries int
	now        func() time.Time
	entries    map[string]*accountBackoffEntry
}

// NewAccountBackoff constructs a bounded AccountBackoff with safe defaults.
func NewAccountBackoff(cfg AccountBackoffConfig) *AccountBackoff {
	threshold := cfg.Threshold
	if threshold <= 0 {
		threshold = DefaultBackoffThreshold
	}
	baseDelay := cfg.BaseDelay
	if baseDelay <= 0 {
		baseDelay = DefaultBackoffBaseDelay
	}
	multiplier := cfg.Multiplier
	if multiplier < 2 {
		multiplier = DefaultBackoffMultiplier
	}
	maxDelay := cfg.MaxDelay
	if maxDelay <= 0 {
		maxDelay = DefaultBackoffMaxDelay
	}
	if maxDelay < baseDelay {
		maxDelay = baseDelay
	}
	idleReset := cfg.IdleReset
	if idleReset <= 0 {
		idleReset = DefaultBackoffIdleReset
	}
	maxEntries := cfg.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &AccountBackoff{
		threshold:  threshold,
		baseDelay:  baseDelay,
		multiplier: multiplier,
		maxDelay:   maxDelay,
		idleReset:  idleReset,
		maxEntries: maxEntries,
		now:        nowFn,
		entries:    make(map[string]*accountBackoffEntry),
	}
}

func normalizeAccountKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// Check reports whether an authentication attempt for account is currently permitted.
func (b *AccountBackoff) Check(account string) (allowed bool, retryAfter time.Duration) {
	if b == nil {
		return true, 0
	}
	key := normalizeAccountKey(account)
	if key == "" {
		return true, 0
	}
	now := b.now()

	b.mu.Lock()
	defer b.mu.Unlock()

	e, ok := b.entries[key]
	if !ok {
		return true, 0
	}
	if now.Sub(e.lastSeen) >= b.idleReset && !now.Before(e.blockedUntil) {
		delete(b.entries, key)
		return true, 0
	}
	if now.Before(e.blockedUntil) {
		wait := e.blockedUntil.Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}
	return true, 0
}

// RecordFailure increments the failure count for account and returns the active cooldown (0 if below threshold).
func (b *AccountBackoff) RecordFailure(account string) time.Duration {
	if b == nil {
		return 0
	}
	key := normalizeAccountKey(account)
	if key == "" {
		return 0
	}
	now := b.now()

	b.mu.Lock()
	defer b.mu.Unlock()

	e, ok := b.entries[key]
	if !ok {
		if len(b.entries) >= b.maxEntries {
			b.evictLocked(now)
		}
		e = &accountBackoffEntry{}
		b.entries[key] = e
	} else if now.Sub(e.lastSeen) >= b.idleReset && !now.Before(e.blockedUntil) {
		e.failures = 0
		e.blockedUntil = time.Time{}
	}

	e.failures++
	e.lastSeen = now
	if e.failures < b.threshold {
		return 0
	}

	delay := b.computeDelay(e.failures - b.threshold)
	e.blockedUntil = now.Add(delay)
	return delay
}

// Reset clears failure tracking for account (typically invoked after a successful login).
func (b *AccountBackoff) Reset(account string) {
	if b == nil {
		return
	}
	key := normalizeAccountKey(account)
	if key == "" {
		return
	}
	b.mu.Lock()
	delete(b.entries, key)
	b.mu.Unlock()
}

// IdleReset returns the configured inactivity window after which failure tracking expires.
func (b *AccountBackoff) IdleReset() time.Duration {
	if b == nil || b.idleReset <= 0 {
		return DefaultBackoffIdleReset
	}
	return b.idleReset
}

// Len returns the number of currently tracked accounts.
func (b *AccountBackoff) Len() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.entries)
}

func (b *AccountBackoff) computeDelay(steps int) time.Duration {
	delay := b.baseDelay
	for i := 0; i < steps; i++ {
		if delay >= b.maxDelay {
			return b.maxDelay
		}
		if delay > b.maxDelay/time.Duration(b.multiplier) {
			return b.maxDelay
		}
		delay *= time.Duration(b.multiplier)
	}
	if delay > b.maxDelay {
		return b.maxDelay
	}
	return delay
}

func (b *AccountBackoff) evictLocked(now time.Time) {
	for k, e := range b.entries {
		if now.Sub(e.lastSeen) >= b.idleReset && !now.Before(e.blockedUntil) {
			delete(b.entries, k)
		}
	}
	for len(b.entries) >= b.maxEntries {
		var (
			victimKey string
			victim    *accountBackoffEntry
		)
		for k, e := range b.entries {
			if victim == nil || backoffEvictBefore(k, e, victimKey, victim, now) {
				victimKey = k
				victim = e
			}
		}
		if victim == nil {
			break
		}
		delete(b.entries, victimKey)
	}
}

func backoffEvictBefore(ak string, a *accountBackoffEntry, bk string, b *accountBackoffEntry, now time.Time) bool {
	aBlocked := now.Before(a.blockedUntil)
	bBlocked := now.Before(b.blockedUntil)
	if aBlocked != bBlocked {
		return !aBlocked
	}
	if a.failures != b.failures {
		return a.failures < b.failures
	}
	if !a.lastSeen.Equal(b.lastSeen) {
		return a.lastSeen.Before(b.lastSeen)
	}
	return ak < bk
}
