package server

import (
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/topology"
)

const maxTrackedOnlineIPsPerSub = 16

// ObservedOnlineIP represents one active client IP and its latest Unix timestamp.
type ObservedOnlineIP struct {
	IP       string
	LastSeen int64
}

// ConnectedIPTracker maintains a thread-safe in-memory index of the active
// client IPs observed per subscription xray_email across all cluster nodes.
type ConnectedIPTracker struct {
	mu      sync.RWMutex
	byEmail map[string][]ObservedOnlineIP
}

// NewConnectedIPTracker constructs an empty ConnectedIPTracker.
func NewConnectedIPTracker() *ConnectedIPTracker {
	return &ConnectedIPTracker{
		byEmail: make(map[string][]ObservedOnlineIP),
	}
}

// UpdateFromSnapshots replaces the current live online-IP index from the latest
// metrics polling cycle across all enabled nodes. Nodes that are unreachable or have
// their core stopped contribute no entries, so disconnected subscriptions clear automatically.
func (t *ConnectedIPTracker) UpdateFromSnapshots(snapshots []metrics.NodeSnapshot, nowUnix int64) {
	if t == nil {
		return
	}
	byEmailIP := make(map[string]map[string]int64)
	for _, snap := range snapshots {
		if !snap.Reachable || !snap.XrayUp {
			continue
		}
		mergeSnapshotOnlineIPs(byEmailIP, snap, nowUnix)
	}

	next := make(map[string][]ObservedOnlineIP, len(byEmailIP))
	for email, ips := range byEmailIP {
		ordered := make([]ObservedOnlineIP, 0, len(ips))
		for ipStr, ts := range ips {
			ordered = append(ordered, ObservedOnlineIP{IP: ipStr, LastSeen: ts})
		}
		next[email] = sortAndBoundObservedIPs(ordered, maxTrackedOnlineIPsPerSub)
	}

	t.mu.Lock()
	t.byEmail = next
	t.mu.Unlock()
}

// ConnectedIPByEmail returns the most recent active client IP for xrayEmail, or "" when offline.
func (t *ConnectedIPTracker) ConnectedIPByEmail(xrayEmail string) string {
	if t == nil || xrayEmail == "" {
		return ""
	}
	t.mu.RLock()
	ips := t.byEmail[xrayEmail]
	t.mu.RUnlock()
	if len(ips) == 0 {
		return ""
	}
	return ips[0].IP
}

// SnapshotConnectedIPs returns a copy of all currently connected xray_email -> primary IP mappings.
func (t *ConnectedIPTracker) SnapshotConnectedIPs() map[string]string {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.byEmail) == 0 {
		return nil
	}
	out := make(map[string]string, len(t.byEmail))
	for email, ips := range t.byEmail {
		if len(ips) > 0 {
			out[email] = ips[0].IP
		}
	}
	return out
}

// SnapshotOnlineIPs returns a deep copy of all currently active xray_email -> ordered IP list mappings.
func (t *ConnectedIPTracker) SnapshotOnlineIPs() map[string][]string {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.byEmail) == 0 {
		return nil
	}
	out := make(map[string][]string, len(t.byEmail))
	for email, ips := range t.byEmail {
		if len(ips) > 0 {
			out[email] = observedIPStrings(ips)
		}
	}
	return out
}

// SnapshotObservedOnlineIPs returns a deep copy of active xray_email -> ordered ObservedOnlineIP mappings.
func (t *ConnectedIPTracker) SnapshotObservedOnlineIPs() map[string][]ObservedOnlineIP {
	if t == nil {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.byEmail) == 0 {
		return nil
	}
	out := make(map[string][]ObservedOnlineIP, len(t.byEmail))
	for email, ips := range t.byEmail {
		if len(ips) > 0 {
			out[email] = slices.Clone(ips)
		}
	}
	return out
}

func sortAndBoundObservedIPs(ordered []ObservedOnlineIP, limit int) []ObservedOnlineIP {
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].LastSeen != ordered[j].LastSeen {
			return ordered[i].LastSeen > ordered[j].LastSeen
		}
		return ordered[i].IP < ordered[j].IP
	})
	if limit > 0 && len(ordered) > limit {
		return ordered[:limit]
	}
	return ordered
}

func observedIPStrings(entries []ObservedOnlineIP) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.IP
	}
	return out
}

// mergeObservedOnlineIPGroups merges multiple per-subscription observed IP slices into a single
// deduplicated, recency-ordered, bounded IP list (most-recent LastSeen first, tie-broken by IP).
func mergeObservedOnlineIPGroups(groups [][]ObservedOnlineIP, limit int) []string {
	byIP := make(map[string]int64)
	for _, grp := range groups {
		for _, obs := range grp {
			if obs.IP == "" {
				continue
			}
			if prev, exists := byIP[obs.IP]; !exists || obs.LastSeen > prev {
				byIP[obs.IP] = obs.LastSeen
			}
		}
	}
	if len(byIP) == 0 {
		return nil
	}
	ordered := make([]ObservedOnlineIP, 0, len(byIP))
	for ipStr, ts := range byIP {
		ordered = append(ordered, ObservedOnlineIP{IP: ipStr, LastSeen: ts})
	}
	return observedIPStrings(sortAndBoundObservedIPs(ordered, limit))
}

func mergeSnapshotOnlineIPs(byEmailIP map[string]map[string]int64, snap metrics.NodeSnapshot, nowUnix int64) {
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
		ips := byEmailIP[email]
		if ips == nil {
			ips = make(map[string]int64)
			byEmailIP[email] = ips
		}
		if prev, exists := ips[ipStr]; !exists || ts > prev {
			ips[ipStr] = ts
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
