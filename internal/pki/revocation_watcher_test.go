package pki

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRevocationWatcherSeedWatchAndPeriodicSync(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.RWMutex
		revoked  = []string{"00:AA:BB:00"}
		notifyCh = make(chan string, 4)
		gotCh    = make(chan string, 8)
		syncHits = make(chan map[string]struct{}, 8)
	)

	watcher := NewRevocationWatcher(RevocationWatcherConfig{
		SyncInterval: 30 * time.Millisecond,
		QueryTimeout: time.Second,
		ListRevoked: func(_ context.Context) ([]string, error) {
			mu.RLock()
			defer mu.RUnlock()
			return append([]string(nil), revoked...), nil
		},
		Watch: func(ctx context.Context, onSerial func(string)) error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case s := <-notifyCh:
					onSerial(s)
				}
			}
		},
		OnRevoked: func(serialHex string) {
			gotCh <- serialHex
		},
		OnSyncSet: func(set map[string]struct{}) {
			select {
			case syncHits <- set:
			default:
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	watcher.Seed(ctx)

	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher.Run(ctx)
	}()

	// Pre-existing serial must not trigger OnRevoked on periodic sync, while OnSyncSet still sees it.
	select {
	case set := <-syncHits:
		assert.Contains(t, set, "aabb00")
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for periodic OnSyncSet")
	}
	select {
	case unexpected := <-gotCh:
		t.Fatalf("unexpected OnRevoked for seeded serial: %s", unexpected)
	default:
	}

	// Live watch notification triggers immediate normalized OnRevoked.
	notifyCh <- "0x00DE:AD:BE:EF"
	select {
	case got := <-gotCh:
		assert.Equal(t, "deadbeef", got)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for watch OnRevoked")
	}

	// Periodic sync catches missed-NOTIFY serials.
	mu.Lock()
	revoked = append(revoked, "00:CC:DD:EE:FF")
	mu.Unlock()
	select {
	case got := <-gotCh:
		assert.Equal(t, "ccddeeff", got)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for periodic OnRevoked")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("watcher did not exit after cancel")
	}
}

func TestRevocationWatcherIgnoresErrorsAndZeroSerials(t *testing.T) {
	t.Parallel()

	called := false
	w := NewRevocationWatcher(RevocationWatcherConfig{
		ListRevoked: func(_ context.Context) ([]string, error) {
			return nil, errors.New("temporary db failure")
		},
		OnRevoked: func(string) {
			called = true
		},
	})
	w.Seed(context.Background())
	w.SyncOnce(context.Background())
	w.Apply("00:00:00")
	w.Apply("   ")
	require.False(t, called)
}
