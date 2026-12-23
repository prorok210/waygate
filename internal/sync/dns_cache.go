package sync

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultDNSCachePositiveTTL = 5 * time.Minute
	defaultDNSCacheNegativeTTL = 30 * time.Second
	defaultDNSCacheMaxEntries  = 1024
	defaultDNSAsyncRefreshWait = 3 * time.Second
	maxConcurrentDNSRefreshes  = 8
)

type dnsCacheEntry struct {
	ips       []netip.Addr
	err       error
	expiresAt time.Time
}

// dnsResolveCache caches external DNS lookup results with bounded size and TTL,
// supporting both synchronous write-through resolution (for mutating/apply paths)
// and non-blocking cached lookup with asynchronous background refresh (for read-only
// HTTP endpoints such as GET /api/v1/cluster/pending).
type dnsResolveCache struct {
	resolveFn   func(ctx context.Context, host string) ([]netip.Addr, error)
	now         func() time.Time
	positiveTTL time.Duration
	negativeTTL time.Duration
	maxEntries  int
	refreshWait time.Duration

	bgCtx    context.Context
	bgCancel context.CancelFunc
	sem      chan struct{}
	wg       sync.WaitGroup

	mu         sync.Mutex
	closed     bool
	entries    map[string]dnsCacheEntry
	refreshing map[string]struct{}
	version    atomic.Uint64
}

func newDNSResolveCache(
	resolveFn func(ctx context.Context, host string) ([]netip.Addr, error),
	clock func() time.Time,
) *dnsResolveCache {
	if resolveFn == nil {
		return nil
	}
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &dnsResolveCache{
		resolveFn:   resolveFn,
		now:         clock,
		positiveTTL: defaultDNSCachePositiveTTL,
		negativeTTL: defaultDNSCacheNegativeTTL,
		maxEntries:  defaultDNSCacheMaxEntries,
		refreshWait: defaultDNSAsyncRefreshWait,
		bgCtx:       bgCtx,
		bgCancel:    bgCancel,
		sem:         make(chan struct{}, maxConcurrentDNSRefreshes),
		entries:     make(map[string]dnsCacheEntry),
		refreshing:  make(map[string]struct{}),
	}
}

// Close cancels any in-flight background refreshes and waits for them to exit.
func (c *dnsResolveCache) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()

	c.bgCancel()
	c.wg.Wait()
}

// ResolveFresh runs the underlying resolver synchronously and writes the result through
// to the TTL cache (skipping caching when the caller's context was canceled).
func (c *dnsResolveCache) ResolveFresh(ctx context.Context, host string) ([]netip.Addr, error) {
	if c == nil || c.resolveFn == nil {
		return nil, nil
	}
	ips, err := c.resolveFn(ctx, host)
	if ctx.Err() == nil {
		c.store(host, ips, err)
	}
	return ips, err
}

// LookupNonBlocking returns any cached DNS entry immediately without performing
// network I/O on the calling goroutine. When the entry is absent or expired, it
// schedules a bounded asynchronous refresh in the background.
func (c *dnsResolveCache) LookupNonBlocking(host string) ([]netip.Addr, bool, error) {
	if c == nil || c.resolveFn == nil {
		return nil, false, nil
	}
	key := normalizeDNSCacheHost(host)
	if key == "" {
		return nil, false, nil
	}
	now := c.now()

	c.mu.Lock()
	entry, ok := c.entries[key]
	needsRefresh := !ok || !now.Before(entry.expiresAt)
	c.mu.Unlock()

	if needsRefresh {
		c.triggerAsyncRefresh(key, host)
	}
	if !ok {
		return nil, false, nil
	}
	return slices.Clone(entry.ips), true, entry.err
}

// LookupFreshCached returns a cached DNS entry only if it is present and unexpired,
// without performing any network I/O or spawning asynchronous background refreshes.
func (c *dnsResolveCache) LookupFreshCached(host string) ([]netip.Addr, bool, error) {
	if c == nil || c.resolveFn == nil {
		return nil, false, nil
	}
	key := normalizeDNSCacheHost(host)
	if key == "" {
		return nil, false, nil
	}
	now := c.now()

	c.mu.Lock()
	entry, ok := c.entries[key]
	fresh := ok && now.Before(entry.expiresAt)
	c.mu.Unlock()

	if !fresh {
		return nil, false, nil
	}
	return slices.Clone(entry.ips), true, entry.err
}

func (c *dnsResolveCache) store(host string, ips []netip.Addr, err error) {
	key := normalizeDNSCacheHost(host)
	if key == "" {
		return
	}
	now := c.now()
	ttl := c.positiveTTL
	if err != nil {
		ttl = c.negativeTTL
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.maxEntries {
		if _, exists := c.entries[key]; !exists {
			c.evictOneLocked(now)
		}
	}
	c.entries[key] = dnsCacheEntry{
		ips:       slices.Clone(ips),
		err:       err,
		expiresAt: now.Add(ttl),
	}
	c.version.Add(1)
}

// Version returns a monotonic counter incremented on every DNS cache write.
func (c *dnsResolveCache) Version() uint64 {
	if c == nil {
		return 0
	}
	return c.version.Load()
}

func (c *dnsResolveCache) evictOneLocked(now time.Time) {
	var (
		oldestKey string
		oldestExp time.Time
		hasOldest bool
	)
	for k, e := range c.entries {
		if !now.Before(e.expiresAt) {
			delete(c.entries, k)
			return
		}
		if !hasOldest || e.expiresAt.Before(oldestExp) {
			oldestKey = k
			oldestExp = e.expiresAt
			hasOldest = true
		}
	}
	if hasOldest {
		delete(c.entries, oldestKey)
	}
}

func (c *dnsResolveCache) triggerAsyncRefresh(key, rawHost string) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if _, busy := c.refreshing[key]; busy {
		c.mu.Unlock()
		return
	}
	select {
	case c.sem <- struct{}{}:
	default:
		c.mu.Unlock()
		return
	}
	c.refreshing[key] = struct{}{}
	c.wg.Add(1)
	c.mu.Unlock()

	go func() {
		defer c.wg.Done()
		defer func() {
			<-c.sem
			c.mu.Lock()
			delete(c.refreshing, key)
			c.mu.Unlock()
		}()
		refreshCtx, cancel := context.WithTimeout(c.bgCtx, c.refreshWait)
		defer cancel()
		ips, err := c.resolveFn(refreshCtx, rawHost)
		if c.bgCtx.Err() == nil && refreshCtx.Err() == nil {
			c.store(rawHost, ips, err)
		}
	}()
}

func normalizeDNSCacheHost(host string) string {
	return strings.ToLower(strings.TrimSpace(host))
}
