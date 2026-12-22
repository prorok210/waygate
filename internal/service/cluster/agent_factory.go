package cluster

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/pki"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

// ErrPKINotInitialized is returned when agent mTLS clients are requested before PKI files exist.
var ErrPKINotInitialized = errors.New("waygated: mTLS PKI is not initialized; run 'waygated pki init'")

// ReloadableAgentClientFactory wraps an optional MTLSClientFactory backed by
// pki.ClientTLSReloader so SIGHUP hot-reload can atomically rotate credentials
// or activate freshly initialized PKI without dropping active listeners.
type ReloadableAgentClientFactory struct {
	pkiDir        string
	timeout       time.Duration
	checkPKIDirFn func(dir string) error

	reloadMu           sync.Mutex
	mu                 sync.RWMutex
	isCertRevoked      func(ctx context.Context, serialHex string) (bool, error)
	onPeerCertObserved func(nodeID int64, serialHex string, expiresAt time.Time)
	factory            *clustersync.MTLSClientFactory
}

// NewReloadableAgentClientFactory creates a reloadable mTLS client factory.
// checkPKIDirFn is an optional symlink/security validation callback run on Reload.
func NewReloadableAgentClientFactory(
	pkiDir string,
	timeout time.Duration,
	initial *clustersync.MTLSClientFactory,
	checkPKIDirFn func(dir string) error,
) *ReloadableAgentClientFactory {
	return &ReloadableAgentClientFactory{
		pkiDir:        filepath.Clean(pkiDir),
		timeout:       timeout,
		checkPKIDirFn: checkPKIDirFn,
		factory:       initial,
	}
}

func (r *ReloadableAgentClientFactory) ClientForNode(node store.Node) (clustersync.AgentClient, error) {
	if r == nil {
		return nil, ErrPKINotInitialized
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f == nil {
		return nil, ErrPKINotInitialized
	}
	return f.ClientForNode(node)
}

func (r *ReloadableAgentClientFactory) SetRevocationChecker(fn func(ctx context.Context, serialHex string) (bool, error)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.isCertRevoked = fn
	f := r.factory
	r.mu.Unlock()
	if f != nil {
		f.SetRevocationChecker(fn)
	}
}

func (r *ReloadableAgentClientFactory) SetOnPeerCertObserved(fn func(nodeID int64, serialHex string, expiresAt time.Time)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.onPeerCertObserved = fn
	f := r.factory
	r.mu.Unlock()
	if f != nil {
		f.SetOnPeerCertObserved(fn)
	}
}

func (r *ReloadableAgentClientFactory) Evict(addr string) {
	if r == nil {
		return
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f != nil {
		f.Evict(addr)
	}
}

func (r *ReloadableAgentClientFactory) Reset() {
	if r == nil {
		return
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f != nil {
		f.Reset()
	}
}

func (r *ReloadableAgentClientFactory) Close() {
	if r == nil {
		return
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f != nil {
		f.Close()
	}
}

func (r *ReloadableAgentClientFactory) MinExpiryDays(now time.Time) *float64 {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	f := r.factory
	r.mu.RUnlock()
	if f == nil {
		return nil
	}
	return f.MinExpiryDays(now)
}

func (r *ReloadableAgentClientFactory) Reload() error {
	if r == nil {
		return errors.New("waygated: reloadable PKI factory is nil")
	}
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	if r.checkPKIDirFn != nil {
		if err := r.checkPKIDirFn(r.pkiDir); err != nil {
			return fmt.Errorf("waygated: pki_dir: %w", err)
		}
	}

	r.mu.RLock()
	cur := r.factory
	r.mu.RUnlock()

	if cur != nil {
		return cur.ReloadReloader()
	}

	caPath := filepath.Join(r.pkiDir, "ca.crt")
	certPath := filepath.Join(r.pkiDir, "waygated.crt")
	keyPath := filepath.Join(r.pkiDir, "waygated.key")

	reloader, err := pki.NewClientTLSReloader(caPath, certPath, keyPath)
	if err != nil {
		return fmt.Errorf("waygated: load mTLS PKI from %s: %w", r.pkiDir, err)
	}
	nextFactory, err := clustersync.NewMTLSClientFactoryFromReloader(reloader, r.timeout)
	if err != nil {
		return fmt.Errorf("waygated: init mTLS client factory: %w", err)
	}

	r.mu.Lock()
	if r.isCertRevoked != nil {
		nextFactory.SetRevocationChecker(r.isCertRevoked)
	}
	if r.onPeerCertObserved != nil {
		nextFactory.SetOnPeerCertObserved(r.onPeerCertObserved)
	}
	r.factory = nextFactory
	r.mu.Unlock()
	return nil
}
