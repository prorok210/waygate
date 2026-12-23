package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	// DefaultTransitPayloadProbeInterval is the recommended cadence for rare background
	// payload-transfer transit probes when enabled.
	DefaultTransitPayloadProbeInterval = 10 * time.Minute

	maxConcurrentBackgroundPayloadProbes = 2
	maxPayloadProbeCacheEntries          = 1024
)

type payloadProbeCacheKey struct {
	fromNodeID   int64
	targetIP     string
	targetHost   string
	targetFamily string
	port         int
	sni          string
	gatewayPath  string
}

type payloadProbeCacheEntry struct {
	checkedAt    time.Time
	ok           bool
	degraded     bool
	payloadStall bool
	unsupported  bool
	detail       string
}

type singleTransitOutcome struct {
	ok              bool
	payloadDegraded bool
	detail          string
}

// payloadProbeState bounds background payload-transfer probes and caches their outcomes.
//
// Lock invariant: mu is a leaf lock protecting entries only.
type payloadProbeState struct {
	mu      sync.Mutex
	entries map[payloadProbeCacheKey]payloadProbeCacheEntry
	sem     chan struct{}
}

func (ps *payloadProbeState) lookup(key payloadProbeCacheKey, now time.Time, interval time.Duration) (payloadProbeCacheEntry, bool) {
	if interval <= 0 {
		return payloadProbeCacheEntry{}, false
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.entries == nil {
		return payloadProbeCacheEntry{}, true
	}
	entry, ok := ps.entries[key]
	if !ok {
		return payloadProbeCacheEntry{}, true
	}
	return entry, now.Sub(entry.checkedAt) >= interval
}

func (ps *payloadProbeState) store(key payloadProbeCacheKey, entry payloadProbeCacheEntry) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.entries == nil {
		ps.entries = make(map[payloadProbeCacheKey]payloadProbeCacheEntry)
	}
	if _, exists := ps.entries[key]; !exists && len(ps.entries) >= maxPayloadProbeCacheEntries {
		evictOldestPayloadProbeEntry(ps.entries)
	}
	ps.entries[key] = entry
}

func (ps *payloadProbeState) count() int {
	ps.mu.Lock()
	n := len(ps.entries)
	ps.mu.Unlock()
	return n
}

func (s *ClusterSyncer) effectiveTransitPayloadBytes() int {
	if s.transitPayloadBytes >= proto.MinTransitPayloadBytes && s.transitPayloadBytes <= proto.MaxTransitPayloadBytes {
		return s.transitPayloadBytes
	}
	return proto.DefaultTransitPayloadBytes
}

func makePayloadProbeCacheKey(t transitProbeTarget) payloadProbeCacheKey {
	return payloadProbeCacheKey{
		fromNodeID:   t.FromNodeID,
		targetIP:     t.IP,
		targetHost:   t.Host,
		targetFamily: t.TargetFamily,
		port:         t.Port,
		sni:          t.SNI,
		gatewayPath:  t.GatewayPath,
	}
}

func (s *ClusterSyncer) payloadProbeCacheLookup(key payloadProbeCacheKey, now time.Time) (entry payloadProbeCacheEntry, due bool) {
	return s.getProber().payload.lookup(key, now, s.transitPayloadInterval)
}

func (s *ClusterSyncer) payloadProbeCacheStore(key payloadProbeCacheKey, entry payloadProbeCacheEntry) {
	s.getProber().payload.store(key, entry)
}

func evictOldestPayloadProbeEntry(cache map[payloadProbeCacheKey]payloadProbeCacheEntry) {
	var (
		oldestKey payloadProbeCacheKey
		oldestAt  time.Time
		found     bool
	)
	for k, v := range cache {
		if !found || v.checkedAt.Before(oldestAt) {
			oldestKey = k
			oldestAt = v.checkedAt
			found = true
		}
	}
	if found {
		delete(cache, oldestKey)
	}
}

func (s *ClusterSyncer) probeSingleTransitEdge(
	probeCtx context.Context,
	prober TransitProbeClient,
	t transitProbeTarget,
	timeoutSec int,
) singleTransitOutcome {
	if s.transitPayloadInterval <= 0 || t.Mode == proto.TransitProbeModeTCP {
		resp, err := prober.ProbeTransit(probeCtx, buildTransitProbeRequest(t, timeoutSec))
		return singleTransitOutcome{ok: err == nil && resp != nil && resp.OK}
	}

	now := s.now().UTC()
	key := makePayloadProbeCacheKey(t)
	cached, due := s.payloadProbeCacheLookup(key, now)
	if due {
		sem := s.getProber().payload.sem
		if sem != nil {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
				return s.runBackgroundPayloadProbe(probeCtx, prober, key, t, timeoutSec, now)
			default:
				// Rate-limited: fall back to lightweight handshake probe and preserve cached degradation.
			}
		}
	}

	resp, err := prober.ProbeTransit(probeCtx, buildTransitProbeRequest(t, timeoutSec))
	if err != nil || resp == nil || !resp.OK {
		return singleTransitOutcome{ok: false}
	}
	if !cached.unsupported && cached.degraded {
		return singleTransitOutcome{
			ok:              true,
			payloadDegraded: true,
			detail:          cached.detail,
		}
	}
	return singleTransitOutcome{ok: true}
}

func (s *ClusterSyncer) runBackgroundPayloadProbe(
	probeCtx context.Context,
	prober TransitProbeClient,
	key payloadProbeCacheKey,
	t transitProbeTarget,
	timeoutSec int,
	now time.Time,
) singleTransitOutcome {
	req := buildTransitProbeRequest(t, timeoutSec)
	req.PayloadBytes = s.effectiveTransitPayloadBytes()
	req.PayloadURL = s.transitPayloadURL

	resp, err := prober.ProbeTransit(probeCtx, req)
	if err != nil {
		if isUnsupportedPayloadProbeErr(err) {
			s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
				checkedAt:   now,
				ok:          true,
				unsupported: true,
			})
			hsResp, hsErr := prober.ProbeTransit(probeCtx, buildTransitProbeRequest(t, timeoutSec))
			return singleTransitOutcome{ok: hsErr == nil && hsResp != nil && hsResp.OK}
		}
		s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
			checkedAt: now,
			ok:        false,
			degraded:  false,
		})
		return singleTransitOutcome{ok: false}
	}
	if resp == nil {
		s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
			checkedAt: now,
			ok:        false,
			degraded:  false,
		})
		return singleTransitOutcome{ok: false}
	}
	if resp.OK {
		s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
			checkedAt: now,
			ok:        true,
		})
		return singleTransitOutcome{ok: true}
	}
	if resp.FailureStage == proto.TransitProbeStagePayload {
		if resp.PayloadStall {
			targetLabel := firstNonEmpty(t.TargetNodeName, t.IP, t.Host)
			detail := formatBackgroundPayloadDetail(targetLabel, resp, req.PayloadBytes)
			s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
				checkedAt:    now,
				ok:           false,
				degraded:     true,
				payloadStall: true,
				detail:       detail,
			})
			return singleTransitOutcome{
				ok:              true,
				payloadDegraded: true,
				detail:          detail,
			}
		}
		// Non-stall payload responses (e.g., 301/302 redirect, 404, or a cleanly completed
		// body shorter than minBytes) do not indicate a mid-stream stall; keep the link healthy
		// and cache the check time to honor the configured interval.
		s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
			checkedAt: now,
			ok:        true,
			degraded:  false,
		})
		return singleTransitOutcome{ok: true}
	}
	s.payloadProbeCacheStore(key, payloadProbeCacheEntry{
		checkedAt: now,
		ok:        false,
		degraded:  false,
	})
	return singleTransitOutcome{ok: false}
}

func isUnsupportedPayloadProbeErr(err error) bool {
	var apiErr *proto.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		return false
	}
	msg := strings.ToLower(apiErr.Message)
	return strings.Contains(msg, "unknown field") &&
		(strings.Contains(msg, "payload_bytes") || strings.Contains(msg, "payload_url"))
}

func formatBackgroundPayloadDetail(targetLabel string, resp *proto.ProbeTransitResponse, reqBytes int) string {
	errMsg := sanitizeSyncText(resp.Error)
	if resp.PayloadStall {
		if errMsg != "" {
			return fmt.Sprintf("payload transfer stalled on %s (%d/%d bytes): %s", targetLabel, resp.BytesRead, reqBytes, errMsg)
		}
		return fmt.Sprintf("payload transfer stalled on %s (%d/%d bytes)", targetLabel, resp.BytesRead, reqBytes)
	}
	if errMsg != "" {
		return fmt.Sprintf("payload probe failed on %s: %s", targetLabel, errMsg)
	}
	return fmt.Sprintf("payload probe failed on %s", targetLabel)
}
