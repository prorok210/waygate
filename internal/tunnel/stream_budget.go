package tunnel

import (
	"context"
	"sync"
	"sync/atomic"
)

// StreamBudgetStats reports current occupancy and cumulative rejections of a StreamBudget.
type StreamBudgetStats struct {
	Capacity int
	Active   int64
	Rejected uint64
}

// StreamBudget enforces an independent concurrent stream ceiling for a traffic class
// (for example control-plane admin/sync RPCs vs reverse subscription mirror data-plane streams).
type StreamBudget struct {
	sem      chan struct{}
	active   atomic.Int64
	rejected atomic.Uint64
}

// NewStreamBudget creates a bounded concurrency budget with at least 1 slot.
func NewStreamBudget(capacity int) *StreamBudget {
	if capacity <= 0 {
		capacity = 1
	}
	return &StreamBudget{
		sem: make(chan struct{}, capacity),
	}
}

// Capacity returns the configured maximum number of concurrent streams.
func (b *StreamBudget) Capacity() int {
	if b == nil {
		return 0
	}
	return cap(b.sem)
}

// Stats returns a point-in-time snapshot of active streams and cumulative rejections.
func (b *StreamBudget) Stats() StreamBudgetStats {
	if b == nil {
		return StreamBudgetStats{}
	}
	return StreamBudgetStats{
		Capacity: cap(b.sem),
		Active:   b.active.Load(),
		Rejected: b.rejected.Load(),
	}
}

// TryAcquire non-blockingly reserves one stream slot.
// When saturated it increments Rejected and returns (nil, false) immediately.
func (b *StreamBudget) TryAcquire() (func(), bool) {
	if b == nil {
		return func() {}, true
	}
	select {
	case b.sem <- struct{}{}:
		b.active.Add(1)
		return b.releaseFunc(), true
	default:
		b.rejected.Add(1)
		return nil, false
	}
}

// Acquire blocks until a stream slot is available, closedCh closes, or ctx is canceled.
func (b *StreamBudget) Acquire(ctx context.Context, closedCh <-chan struct{}) (func(), error) {
	if b == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case b.sem <- struct{}{}:
		b.active.Add(1)
		return b.releaseFunc(), nil
	case <-closedCh:
		return nil, ErrNodeTunnelOffline
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (b *StreamBudget) releaseFunc() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			b.active.Add(-1)
			<-b.sem
		})
	}
}

// TryAcquireAll non-blockingly reserves one slot in every non-nil budget in order.
// If any budget is saturated, previously acquired slots are released immediately
// without recording false rejections on the other budgets.
func TryAcquireAll(budgets ...*StreamBudget) (func(), bool) {
	releases := make([]func(), 0, len(budgets))
	for _, b := range budgets {
		if b == nil {
			continue
		}
		rel, ok := b.TryAcquire()
		if !ok {
			for i := len(releases) - 1; i >= 0; i-- {
				releases[i]()
			}
			return nil, false
		}
		releases = append(releases, rel)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			for i := len(releases) - 1; i >= 0; i-- {
				releases[i]()
			}
		})
	}, true
}
