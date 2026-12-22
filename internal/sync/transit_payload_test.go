package sync

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

func TestTransitPayloadProbeBackgroundRateLimitDegradedAndAlert(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	entry := seedChainNode(t, st, box, "entry-pl", "10.250.1.1:9223", "192.0.2.30", "", "10.250.1.1", false)
	exit := seedChainNode(t, st, box, "exit-pl", "10.250.1.2:9223", "198.51.100.30", "", "10.250.1.2", false)

	ch := &store.Chain{
		Name:       "pl-v4",
		Label:      "Payload V4",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "44444444-4444-4444-8444-444444444444"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	mockAgent := NewMockAgentClient(t)
	mockAgent.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:    true,
		CoreRunning:    true,
		CoreType:       core.CoreTypeXray,
		ActiveInbounds: []string{"client"},
	}, nil).Maybe()
	mockAgent.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: time.Now().Unix(),
	}, nil).Maybe()

	var (
		mu              sync.Mutex
		now             = time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
		payloadCalls    int
		handshakeCalls  int
		stallNext       = true
		legacyAgent     = false
		lastPayloadReqs []proto.ProbeTransitRequest
	)
	stub := &transitStubAgent{
		MockAgentClient: mockAgent,
		probeFn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.PayloadBytes > 0 || req.PayloadURL != "" {
				payloadCalls++
				lastPayloadReqs = append(lastPayloadReqs, req)
				if legacyAgent {
					return nil, &proto.APIError{StatusCode: http.StatusBadRequest, Code: "invalid_json", Message: `json: unknown field "payload_bytes"`}
				}
				if stallNext {
					return &proto.ProbeTransitResponse{
						OK:           false,
						RTTMs:        1005,
						FailureStage: proto.TransitProbeStagePayload,
						BytesRead:    16384,
						PayloadStall: true,
						Error:        "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
					}, nil
				}
				return &proto.ProbeTransitResponse{OK: true, RTTMs: 42, BytesRead: int64(req.PayloadBytes)}, nil
			}
			handshakeCalls++
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 9}, nil
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:                       st,
		Box:                         box,
		ClientFactory:               &transitStubFactory{client: stub},
		TransitPayloadProbeInterval: 10 * time.Minute,
		TransitPayloadProbeBytes:    proto.DefaultTransitPayloadBytes,
		TransitPayloadProbeURL:      "https://probe.example.com/64k",
		Clock: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	})
	require.NoError(t, err)

	// 1. First snapshot runs payload probe -> detects 16 KiB stall -> TransitOK=true, TransitDegraded=true.
	snap1, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snap1.TransitOK)
	assert.True(t, snap1.TransitDegraded)
	assert.Contains(t, snap1.TransitDetail, "payload transfer stalled")
	assert.Contains(t, snap1.TransitDetail, "16384/65536")

	// AlertEngine evaluates transit_degraded == 1 cleanly as breaching.
	rule := metrics.AlertRule{
		ID:          1,
		Name:        "Transit Degraded",
		Metric:      metrics.MetricTransitDegraded,
		Operator:    metrics.OpEQ,
		Threshold:   1,
		DurationSec: 0,
		Severity:    metrics.SeverityWarning,
		Enabled:     true,
	}
	alertStore := &payloadTestAlertStore{rules: []metrics.AlertRule{rule}}
	engine, err := metrics.NewAlertEngine(alertStore, nil, metrics.WithClock(func() time.Time { return now }))
	require.NoError(t, err)
	events, err := engine.Evaluate(ctx, []metrics.NodeSnapshot{snap1})
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, metrics.AlertStateFiring, events[0].State)
	require.NotNil(t, events[0].NodeID)
	assert.Equal(t, entry.ID, *events[0].NodeID)

	// 2. Subsequent snapshot within interval uses lightweight handshake probe (rate-limited)
	//    while preserving honest TransitDegraded=true from cache.
	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	snap2, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snap2.TransitOK)
	assert.True(t, snap2.TransitDegraded)
	assert.Contains(t, snap2.TransitDetail, "16384/65536")
	mu.Lock()
	assert.Equal(t, 1, payloadCalls)
	assert.Equal(t, 1, handshakeCalls)
	assert.Equal(t, "https://probe.example.com/64k", lastPayloadReqs[0].PayloadURL)
	mu.Unlock()

	// 3. After interval elapses and payload probe recovers -> clears TransitDegraded=false.
	mu.Lock()
	stallNext = false
	now = now.Add(9 * time.Minute)
	mu.Unlock()
	snap3, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snap3.TransitOK)
	assert.False(t, snap3.TransitDegraded)
	assert.Empty(t, snap3.TransitDetail)
	mu.Lock()
	assert.Equal(t, 2, payloadCalls)
	mu.Unlock()

	// 4. Older agent rejecting payload_bytes with HTTP 400 falls back to handshake probe gracefully.
	mu.Lock()
	legacyAgent = true
	now = now.Add(11 * time.Minute)
	mu.Unlock()
	snapLegacy, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapLegacy.TransitOK)
	assert.False(t, snapLegacy.TransitDegraded)

	// Next poll within cooldown does not spam the legacy agent with payload fields.
	mu.Lock()
	callsAfterLegacy := payloadCalls
	now = now.Add(1 * time.Minute)
	mu.Unlock()
	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	mu.Lock()
	assert.Equal(t, callsAfterLegacy, payloadCalls)
	mu.Unlock()
}

func TestTransitPayloadProbePreferFailoverAndCacheEviction(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	entry := seedChainNode(t, st, box, "entry-pl-pref", "10.250.2.1:9223", "192.0.2.40", "2001:db8::40", "10.250.2.1", false)
	exit := seedChainNode(t, st, box, "exit-pl-pref", "10.250.2.2:9223", "198.51.100.40", "2001:db8::41", "10.250.2.2", false)

	ch := &store.Chain{
		Name:       "pl-pref-v6",
		Label:      "Payload Prefer V6",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv6Prefer, TransitUUID: "55555555-5555-4555-8555-555555555555"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	mockAgent := NewMockAgentClient(t)
	mockAgent.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:    true,
		CoreRunning:    true,
		CoreType:       core.CoreTypeXray,
		ActiveInbounds: []string{"client"},
	}, nil).Maybe()
	mockAgent.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: time.Now().Unix(),
	}, nil).Maybe()

	var v4Stall bool
	stub := &transitStubAgent{
		MockAgentClient: mockAgent,
		probeFn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			if req.PayloadBytes > 0 && req.TargetIP == exit.PublicIPv6 {
				return &proto.ProbeTransitResponse{
					OK:           false,
					RTTMs:        900,
					FailureStage: proto.TransitProbeStagePayload,
					BytesRead:    16384,
					PayloadStall: true,
					Error:        "payload transfer stalled after 16384/65536 bytes: context deadline exceeded",
				}, nil
			}
			if req.PayloadBytes > 0 && req.TargetIP == exit.PublicIPv4 && v4Stall {
				return &proto.ProbeTransitResponse{
					OK:           false,
					RTTMs:        910,
					FailureStage: proto.TransitProbeStagePayload,
					BytesRead:    16384,
					PayloadStall: true,
					Error:        "payload transfer stalled after 16384/65536 bytes: EOF",
				}, nil
			}
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 12, BytesRead: int64(req.PayloadBytes)}, nil
		},
	}

	now := time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC)
	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:                       st,
		Box:                         box,
		ClientFactory:               &transitStubFactory{client: stub},
		TransitPayloadProbeInterval: 10 * time.Minute,
		Clock:                       func() time.Time { return now },
	})
	require.NoError(t, err)

	// 1. Primary payload stalls, fallback passes -> honest TransitDegraded mentioning failover.
	snapFailover, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapFailover.TransitOK)
	assert.True(t, snapFailover.TransitDegraded)
	assert.Contains(t, snapFailover.TransitDetail, "primary ipv6 payload degraded")
	assert.Contains(t, snapFailover.TransitDetail, "using fallback ipv4")

	// 2. Both primary and fallback payload stall -> honest TransitDegraded mentioning both.
	v4Stall = true
	now = now.Add(11 * time.Minute)
	snapBoth, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapBoth.TransitOK)
	assert.True(t, snapBoth.TransitDegraded)
	assert.Contains(t, snapBoth.TransitDetail, "primary ipv6 and fallback ipv4 payload degraded")

	// 3. Cache eviction caps memory cleanly at maxPayloadProbeCacheEntries.
	for i := range maxPayloadProbeCacheEntries + 10 {
		syncer.payloadProbeCacheStore(
			payloadProbeCacheKey{fromNodeID: int64(i + 100), port: 443},
			payloadProbeCacheEntry{checkedAt: now.Add(time.Duration(i) * time.Second), ok: true},
		)
	}
	syncer.payloadProbeMu.Lock()
	assert.LessOrEqual(t, len(syncer.payloadProbeCache), maxPayloadProbeCacheEntries)
	syncer.payloadProbeMu.Unlock()
}

func TestTransitPayloadProbeNoFalseDegradedAndCachesHandshakeFailure(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	box := testCryptoBox(t)

	entry := seedChainNode(t, st, box, "entry-pl-fp", "10.250.3.1:9223", "192.0.2.50", "", "10.250.3.1", false)
	exit := seedChainNode(t, st, box, "exit-pl-fp", "10.250.3.2:9223", "198.51.100.50", "", "10.250.3.2", false)

	ch := &store.Chain{
		Name:       "pl-fp-v4",
		Label:      "Payload FP V4",
		EntryPort:  443,
		EgressMode: topology.ChainModeDirect,
		Enabled:    true,
		Hops: []store.ChainHop{
			{HopOrder: 0, Kind: store.ChainHopKindNode, NodeID: &entry.ID, TransitFamily: topology.TransitFamilyIPv4},
			{HopOrder: 1, Kind: store.ChainHopKindNode, NodeID: &exit.ID, TransitFamily: topology.TransitFamilyIPv4, TransitUUID: "77777777-7777-4777-8777-777777777777"},
		},
	}
	require.NoError(t, st.CreateChain(ctx, ch))

	mockAgent := NewMockAgentClient(t)
	mockAgent.EXPECT().Health(mock.Anything).Return(&proto.HealthResponse{
		XrayRunning:    true,
		CoreRunning:    true,
		CoreType:       core.CoreTypeXray,
		ActiveInbounds: []string{"client"},
	}, nil).Maybe()
	mockAgent.EXPECT().Metrics(mock.Anything).Return(&proto.MetricsResponse{
		Timestamp: time.Now().Unix(),
	}, nil).Maybe()

	var (
		mu             sync.Mutex
		now            = time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)
		payloadCalls   int
		handshakeCalls int
		mode           = "short_200"
	)
	stub := &transitStubAgent{
		MockAgentClient: mockAgent,
		probeFn: func(_ context.Context, req proto.ProbeTransitRequest) (*proto.ProbeTransitResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.PayloadBytes > 0 || req.PayloadURL != "" {
				payloadCalls++
				switch mode {
				case "short_200":
					return &proto.ProbeTransitResponse{
						OK:           false,
						FailureStage: proto.TransitProbeStagePayload,
						PayloadStall: false,
						BytesRead:    4096,
						Error:        "payload response too short (4096/65536 bytes)",
					}, nil
				case "http_302":
					return &proto.ProbeTransitResponse{
						OK:           false,
						FailureStage: proto.TransitProbeStagePayload,
						PayloadStall: false,
						Error:        "payload probe returned HTTP 302",
					}, nil
				case "handshake_fail":
					return &proto.ProbeTransitResponse{
						OK:           false,
						FailureStage: proto.TransitProbeStageHandshake,
						PayloadStall: false,
						Error:        "tls handshake timeout",
					}, nil
				}
			}
			handshakeCalls++
			return &proto.ProbeTransitResponse{OK: true, RTTMs: 8}, nil
		},
	}

	syncer, err := NewClusterSyncer(SyncerConfig{
		Store:                       st,
		Box:                         box,
		ClientFactory:               &transitStubFactory{client: stub},
		TransitPayloadProbeInterval: 10 * time.Minute,
		TransitPayloadProbeBytes:    proto.DefaultTransitPayloadBytes,
		Clock: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	})
	require.NoError(t, err)

	// 1. Clean short 200 body does NOT raise false-positive TransitDegraded.
	snapShort, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapShort.TransitOK)
	assert.False(t, snapShort.TransitDegraded)
	assert.Empty(t, snapShort.TransitDetail)

	// 2. HTTP 302 redirect does NOT raise false-positive TransitDegraded.
	mu.Lock()
	mode = "http_302"
	now = now.Add(11 * time.Minute)
	mu.Unlock()
	snapRedirect, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.True(t, snapRedirect.TransitOK)
	assert.False(t, snapRedirect.TransitDegraded)
	assert.Empty(t, snapRedirect.TransitDetail)

	// 3. Handshake failure advances cache timestamp so next poll honors interval rate limit.
	mu.Lock()
	mode = "handshake_fail"
	now = now.Add(11 * time.Minute)
	mu.Unlock()
	snapHSFail, err := syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	assert.False(t, snapHSFail.TransitOK)
	assert.False(t, snapHSFail.TransitDegraded)

	mu.Lock()
	callsAfterHSFail := payloadCalls
	hsBeforeRetry := handshakeCalls
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	_, err = syncer.FetchNodeSnapshot(ctx, metrics.NodeTarget{ID: entry.ID})
	require.NoError(t, err)
	mu.Lock()
	assert.Equal(t, callsAfterHSFail, payloadCalls, "handshake failure must respect background payload probe interval")
	assert.Equal(t, hsBeforeRetry+1, handshakeCalls)
	mu.Unlock()
}

type payloadTestAlertStore struct {
	rules  []metrics.AlertRule
	events []metrics.AlertEvent
	nextID int64
}

func (s *payloadTestAlertStore) ListAlertRules(context.Context) ([]metrics.AlertRule, error) {
	return append([]metrics.AlertRule(nil), s.rules...), nil
}

func (s *payloadTestAlertStore) ListActiveAlertEvents(context.Context) ([]metrics.AlertEvent, error) {
	var out []metrics.AlertEvent
	for _, ev := range s.events {
		if ev.State == metrics.AlertStateFiring {
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *payloadTestAlertStore) CreateAlertEvent(_ context.Context, ev metrics.AlertEvent) (int64, error) {
	s.nextID++
	ev.ID = s.nextID
	s.events = append(s.events, ev)
	return ev.ID, nil
}

func (s *payloadTestAlertStore) ResolveAlertEvent(_ context.Context, eventID int64, resolvedAt time.Time, value float64, message string) error {
	for i := range s.events {
		if s.events[i].ID == eventID {
			s.events[i].State = metrics.AlertStateResolved
			s.events[i].ResolvedAt = &resolvedAt
			s.events[i].Value = value
			s.events[i].Message = message
		}
	}
	return nil
}
