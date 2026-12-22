package server

import (
	"maps"
	"net/netip"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/topology"
)

type observedOnlineIP struct {
	ip       string
	lastSeen int64
}

// ConnectedIPTracker maintains a thread-safe in-memory index of the latest active
// client IP observed per subscription xray_email across all cluster nodes.
type ConnectedIPTracker struct {
	mu      sync.RWMutex
	byEmail map[string]string
}

// NewConnectedIPTracker constructs an empty ConnectedIPTracker.
func NewConnectedIPTracker() *ConnectedIPTracker {
	return &ConnectedIPTracker{
		byEmail: make(map[string]string),
	}
}

// UpdateFromSnapshots replaces the current live online-IP index from the latest
// metrics polling cycle across all enabled nodes. Nodes that are unreachable or have
// Xray stopped contribute no entries, so disconnected subscriptions clear automatically.
func (t *ConnectedIPTracker) UpdateFromSnapshots(snapshots []metrics.NodeSnapshot, nowUnix int64) {
	if t == nil {
		return
	}
	best := make(map[string]observedOnlineIP)
	for _, snap := range snapshots {
		if !snap.Reachable || !snap.XrayUp {
			continue
		}
		mergeSnapshotOnlineIPs(best, snap, nowUnix)
	}

	next := make(map[string]string, len(best))
	for email, obs := range best {
		next[email] = obs.ip
	}

	t.mu.Lock()
	t.byEmail = next
	t.mu.Unlock()
}

// ConnectedIPByEmail returns the active client IP for xrayEmail, or "" when offline.
func (t *ConnectedIPTracker) ConnectedIPByEmail(xrayEmail string) string {
	if t == nil || xrayEmail == "" {
		return ""
	}
	t.mu.RLock()
	ip := t.byEmail[xrayEmail]
	t.mu.RUnlock()
	return ip
}

// SnapshotConnectedIPs returns a copy of all currently connected xray_email -> IP mappings.
func (t *ConnectedIPTracker) SnapshotConnectedIPs() map[string]string {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.byEmail) == 0 {
		return nil
	}
	return maps.Clone(t.byEmail)
}

func mergeSnapshotOnlineIPs(best map[string]observedOnlineIP, snap metrics.NodeSnapshot, nowUnix int64) {
	fallbackTS := snap.Timestamp
	if fallbackTS <= 0 {
		fallbackTS = nowUnix
	}
	for _, entry := range snap.UserOnlineIPs {
		email := normalizeTrackedEmail(entry.Username)
		if email == "" {
			continue
		}
		ipStr, ok := normalizeObservedIP(entry.IP)
		if !ok {
			continue
		}
		ts := entry.LastSeen
		if ts <= 0 {
			ts = fallbackTS
		}
		prev, exists := best[email]
		if !exists || ts > prev.lastSeen || (ts == prev.lastSeen && ipStr < prev.ip) {
			best[email] = observedOnlineIP{ip: ipStr, lastSeen: ts}
		}
	}
}

func normalizeTrackedEmail(raw string) string {
	email := strings.TrimSpace(raw)
	if email == "" {
		return ""
	}
	if base, _, ok := topology.ParseChainUserEmail(email); ok {
		email = strings.TrimSpace(base)
	}
	return email
}

func normalizeObservedIP(raw string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsUnspecified() {
		return "", false
	}
	return addr.String(), true
}
