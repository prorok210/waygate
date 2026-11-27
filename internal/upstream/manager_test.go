package upstream

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// --- Thread-safe in-memory fakes for Manager behavioral & race tests ---

type memRepo struct {
	mu          sync.Mutex
	slots       map[int]Slot
	upstreams   map[int64]Upstream
	history     map[int][]HistoryEntry
	nextUpID    int64
	nextHistID  int64
	upsertCalls int
}

func newMemRepo() *memRepo {
	return &memRepo{
		slots:     make(map[int]Slot),
		upstreams: make(map[int64]Upstream),
		history:   make(map[int][]HistoryEntry),
	}
}

func (r *memRepo) GetSlot(_ context.Context, slot int) (Slot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.slots[slot]
	if !ok {
		return Slot{}, ErrNotFound
	}
	s.ActiveUpstreamID = cloneInt64Ptr(s.ActiveUpstreamID)
	return s, nil
}

func (r *memRepo) UpsertSlot(_ context.Context, s Slot) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.upsertCalls++
	s.ActiveUpstreamID = cloneInt64Ptr(s.ActiveUpstreamID)
	r.slots[s.Slot] = s
	return nil
}

func (r *memRepo) GetUpstream(_ context.Context, id int64) (Upstream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.upstreams[id]
	if !ok {
		return Upstream{}, ErrNotFound
	}
	return u, nil
}

func (r *memRepo) CreateUpstream(_ context.Context, u Upstream) (Upstream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextUpID++
	u.ID = r.nextUpID
	r.upstreams[u.ID] = u
	return u, nil
}

func (r *memRepo) UpdateUpstreamProbe(_ context.Context, id int64, res ProbeResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.upstreams[id]
	if !ok {
		return ErrNotFound
	}
	okVal := res.OK
	rttVal := res.RTTMs
	atVal := res.ProbedAt
	u.LastProbeOK = &okVal
	u.LastProbeRTTMs = &rttVal
	u.LastProbeEgressIP = res.EgressIP
	u.LastProbeAt = &atVal
	u.LastProbeError = res.Error
	r.upstreams[id] = u
	return nil
}

func (r *memRepo) AppendHistory(_ context.Context, entry HistoryEntry) (HistoryEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextHistID++
	entry.ID = r.nextHistID
	entry.UpstreamID = cloneInt64Ptr(entry.UpstreamID)
	r.history[entry.Slot] = append(r.history[entry.Slot], entry)
	return entry, nil
}

func (r *memRepo) ListHistory(_ context.Context, slot int, limit int) ([]HistoryEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := r.history[slot]
	n := len(all)
	if n == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]HistoryEntry, 0, limit)
	for i := n - 1; i >= n-limit; i-- {
		e := all[i]
		e.UpstreamID = cloneInt64Ptr(e.UpstreamID)
		out = append(out, e)
	}
	return out, nil
}

type mockCipher struct{}

func (mockCipher) EncryptString(plaintext string) (string, error) {
	return "enc:" + base64.StdEncoding.EncodeToString([]byte(plaintext)), nil
}

func (mockCipher) DecryptString(ciphertext string) (string, error) {
	if !strings.HasPrefix(ciphertext, "enc:") {
		return "", errors.New("corrupt ciphertext")
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, "enc:"))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

type mockProber struct {
	mu           sync.Mutex
	fn           func(ctx context.Context, outboundJSON json.RawMessage, probeURL string, timeout time.Duration) (ProbeResult, error)
	lastTimeout  time.Duration
	lastOutbound json.RawMessage
	lastURL      string
	calls        int
}

func (p *mockProber) ProbeOutbound(ctx context.Context, outboundJSON json.RawMessage, probeURL string, timeout time.Duration) (ProbeResult, error) {
	p.mu.Lock()
	p.calls++
	p.lastTimeout = timeout
	p.lastOutbound = append(json.RawMessage(nil), outboundJSON...)
	p.lastURL = probeURL
	fn := p.fn
	p.mu.Unlock()

	if fn != nil {
		return fn(ctx, outboundJSON, probeURL, timeout)
	}
	return ProbeResult{OK: true, RTTMs: 42, EgressIP: "198.51.100.99"}, nil
}

type mockReconciler struct {
	mu      sync.Mutex
	results []error
	calls   int
	hook    func(call int) error
}

func (r *mockReconciler) ReconcileCluster(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.hook != nil {
		return r.hook(r.calls)
	}
	if len(r.results) > 0 {
		err := r.results[0]
		r.results = r.results[1:]
		return err
	}
	return nil
}

type auditRecord struct {
	Actor      string
	Action     string
	TargetKind string
	TargetID   string
	Meta       map[string]any
}

type mockAudit struct {
	mu      sync.Mutex
	records []auditRecord
}

func (a *mockAudit) RecordAudit(_ context.Context, actor, action, targetKind, targetID string, meta map[string]any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	copied := make(map[string]any, len(meta))
	for k, v := range meta {
		copied[k] = v
	}
	a.records = append(a.records, auditRecord{
		Actor:      actor,
		Action:     action,
		TargetKind: targetKind,
		TargetID:   targetID,
		Meta:       copied,
	})
	return nil
}

func (a *mockAudit) allJSON() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, _ := json.Marshal(a.records)
	return string(b)
}

func newTestManager(t *testing.T) (*Manager, *memRepo, *mockProber, *mockReconciler, *mockAudit) {
	t.Helper()
	repo := newMemRepo()
	prober := &mockProber{}
	reconciler := &mockReconciler{}
	audit := &mockAudit{}

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var nowMu sync.Mutex
	mgr, err := NewManager(ManagerConfig{
		Repo:            repo,
		Cipher:          mockCipher{},
		Prober:          prober,
		Reconciler:      reconciler,
		Audit:           audit,
		ClusterIPs:      []netip.Addr{netip.MustParseAddr("192.0.2.1")},
		DefaultProbeURL: "https://probe.example.com/ip",
		ProbeTimeout:    25 * time.Second, // must be clamped to <= 10s
		Now: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			now = now.Add(time.Second)
			return now
		},
	})
	require.NoError(t, err)
	return mgr, repo, prober, reconciler, audit
}

func TestManager_CreateProbeApplyRollbackHappyPath(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, repo, prober, reconciler, audit := newTestManager(t)

	// Initialize slot 1 as blackhole.
	require.NoError(t, repo.UpsertSlot(ctx, Slot{
		Slot:        1,
		Mode:        SlotModeBlackhole,
		TransitUUID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
		Label:       "Slot 1",
	}))

	secretPass := "super-secret-trojan-pass"
	raw1 := fmt.Sprintf("trojan://%s@203.0.113.10:443?security=tls&sni=exit1.example.com#Exit1", secretPass)

	// Create upstream 1
	u1, err := mgr.Create(ctx, "admin", 1, "Primary Exit", raw1)
	require.NoError(t, err)
	assert.Equal(t, ProtocolTrojan, u1.Protocol)
	assert.Equal(t, "Primary Exit", u1.Name)
	assert.NotContains(t, u1.SummaryJSON, secretPass)
	assert.NotContains(t, audit.allJSON(), secretPass)
	assert.True(t, strings.HasPrefix(u1.ConfigEnc, "enc:"))
	assert.NotContains(t, u1.ConfigEnc, secretPass)

	// Apply before probe must fail closed.
	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
	require.ErrorIs(t, err, ErrProbeRequired)

	// Probe u1 and verify timeout clamped <= 10s and exact tag "egress-1".
	res, err := mgr.Probe(ctx, 1, u1.ID, "https://probe.example.com/check")
	require.NoError(t, err)
	assert.True(t, res.OK)
	assert.Equal(t, int64(42), res.RTTMs)
	assert.Equal(t, "198.51.100.99", res.EgressIP)
	assert.Positive(t, prober.lastTimeout)
	assert.LessOrEqual(t, prober.lastTimeout, MaxProbeTimeout)

	var outboundObj map[string]any
	require.NoError(t, json.Unmarshal(prober.lastOutbound, &outboundObj))
	assert.Equal(t, "egress-1", outboundObj["tag"])

	// Verify persisted probe fields.
	storedU1, err := repo.GetUpstream(ctx, u1.ID)
	require.NoError(t, err)
	require.NotNil(t, storedU1.LastProbeOK)
	assert.True(t, *storedU1.LastProbeOK)
	assert.Equal(t, "198.51.100.99", storedU1.LastProbeEgressIP)

	// Apply u1
	slotAfterU1, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
	require.NoError(t, err)
	assert.Equal(t, SlotModeUpstream, slotAfterU1.Mode)
	require.NotNil(t, slotAfterU1.ActiveUpstreamID)
	assert.Equal(t, u1.ID, *slotAfterU1.ActiveUpstreamID)
	assert.Equal(t, "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", slotAfterU1.TransitUUID)

	// Create & apply u2 using live RunProbe=true
	u2, err := mgr.Create(ctx, "admin", 1, "Secondary Exit", "socks5://203.0.113.20:1080")
	require.NoError(t, err)
	slotAfterU2, err := mgr.Apply(ctx, "admin", 1, u2.ID, ApplyOptions{RunProbe: true})
	require.NoError(t, err)
	require.NotNil(t, slotAfterU2.ActiveUpstreamID)
	assert.Equal(t, u2.ID, *slotAfterU2.ActiveUpstreamID)

	// Rollback -> should restore u1
	rolledBack, err := mgr.Rollback(ctx, "admin", 1)
	require.NoError(t, err)
	assert.Equal(t, SlotModeUpstream, rolledBack.Mode)
	require.NotNil(t, rolledBack.ActiveUpstreamID)
	assert.Equal(t, u1.ID, *rolledBack.ActiveUpstreamID)

	// SetSlotMode -> direct, then rollback back to u1
	directSlot, err := mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
	require.NoError(t, err)
	assert.Equal(t, SlotModeDirect, directSlot.Mode)
	assert.Nil(t, directSlot.ActiveUpstreamID)

	rbFromDirect, err := mgr.Rollback(ctx, "admin", 1)
	require.NoError(t, err)
	assert.Equal(t, SlotModeUpstream, rbFromDirect.Mode)
	require.NotNil(t, rbFromDirect.ActiveUpstreamID)
	assert.Equal(t, u1.ID, *rbFromDirect.ActiveUpstreamID)

	assert.Equal(t, 5, reconciler.calls)
	assert.NotContains(t, audit.allJSON(), secretPass)
}

func TestManager_ApplyAutomaticRollbackOnReconcileFailure(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newMemRepo()
	prober := NewMockExitProber(t)
	reconciler := NewMockClusterReconciler(t)
	audit := &mockAudit{}

	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var nowMu sync.Mutex
	mgr, err := NewManager(ManagerConfig{
		Repo:            repo,
		Cipher:          mockCipher{},
		Prober:          prober,
		Reconciler:      reconciler,
		Audit:           audit,
		ClusterIPs:      []netip.Addr{netip.MustParseAddr("192.0.2.1")},
		DefaultProbeURL: "https://probe.example.com/ip",
		ProbeTimeout:    25 * time.Second,
		Now: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			now = now.Add(time.Second)
			return now
		},
	})
	require.NoError(t, err)

	// Both live probes pass with clamped <=10s timeout and exact egress-1 outbound tag.
	prober.EXPECT().ProbeOutbound(
		mock.Anything,
		mock.MatchedBy(func(raw json.RawMessage) bool {
			var obj map[string]any
			return json.Unmarshal(raw, &obj) == nil && obj["tag"] == "egress-1"
		}),
		"https://probe.example.com/ip",
		MaxProbeTimeout,
	).Return(ProbeResult{OK: true, RTTMs: 42, EgressIP: "198.51.100.99"}, nil).Twice()

	// Call #1 (apply u1) succeeds; Call #2 (apply u2) fails; Call #3 (automatic revert to u1) succeeds.
	reconciler.EXPECT().ReconcileCluster(mock.Anything).Return(nil).Once()
	reconciler.EXPECT().ReconcileCluster(mock.Anything).Return(errors.New("agent xray config validation failed")).Once()
	reconciler.EXPECT().ReconcileCluster(mock.Anything).Return(nil).Once()

	// Setup u1 active on slot 1.
	u1, err := mgr.Create(ctx, "admin", 1, "Exit 1", "socks5://203.0.113.10:1080")
	require.NoError(t, err)
	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{RunProbe: true})
	require.NoError(t, err)

	// Create u2 and trigger reconcile failure -> automatic rollback to u1.
	u2, err := mgr.Create(ctx, "admin", 1, "Exit 2", "socks5://203.0.113.20:1080")
	require.NoError(t, err)

	_, err = mgr.Apply(ctx, "admin", 1, u2.ID, ApplyOptions{RunProbe: true})
	require.ErrorIs(t, err, ErrReconcileFailed)
	require.NotErrorIs(t, err, ErrRevertFailed)

	// Verify slot 1 was immediately restored to u1 AND ReconcileCluster was called to revert.
	current, err := repo.GetSlot(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, SlotModeUpstream, current.Mode)
	require.NotNil(t, current.ActiveUpstreamID)
	assert.Equal(t, u1.ID, *current.ActiveUpstreamID)

	// Failed apply must NOT pollute upstream_history with u2.
	hist, err := repo.ListHistory(ctx, 1, 10)
	require.NoError(t, err)
	for _, h := range hist {
		if h.UpstreamID != nil {
			assert.NotEqual(t, u2.ID, *h.UpstreamID, "failed apply upstream polluted history")
		}
	}

	// Audit log must record the reverted apply failure.
	assert.Contains(t, audit.allJSON(), "upstream.apply.reverted")
}

func TestManager_ApplyAndSetModeFailClosedEdges(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, repo, prober, reconciler, _ := newTestManager(t)

	// Slot 0 is strictly reserved for direct egress.
	_, err := mgr.Create(ctx, "admin", 0, "Bad", "socks5://203.0.113.10:1080")
	require.ErrorIs(t, err, ErrReservedSlot)
	_, err = mgr.Probe(ctx, 0, 1, "https://probe.example.com")
	require.ErrorIs(t, err, ErrReservedSlot)
	_, err = mgr.Apply(ctx, "admin", 0, 1, ApplyOptions{SkipProbeCheck: true})
	require.ErrorIs(t, err, ErrReservedSlot)
	_, err = mgr.Rollback(ctx, "admin", 0)
	require.ErrorIs(t, err, ErrReservedSlot)
	_, err = mgr.SetSlotMode(ctx, "admin", 0, SlotModeBlackhole)
	require.ErrorIs(t, err, ErrReservedSlot)

	// Reject cluster IP during Create.
	_, err = mgr.Create(ctx, "admin", 1, "Loop", "socks5://192.0.2.1:1080")
	require.ErrorIs(t, err, ErrClusterIPForbidden)

	// Failed live probe prevents Apply.
	u1, err := mgr.Create(ctx, "admin", 1, "Failing", "socks5://203.0.113.10:1080")
	require.NoError(t, err)
	prober.mu.Lock()
	prober.fn = func(context.Context, json.RawMessage, string, time.Duration) (ProbeResult, error) {
		return ProbeResult{OK: false, RTTMs: 120, Error: "connection refused"}, nil
	}
	prober.mu.Unlock()

	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{RunProbe: true})
	require.ErrorIs(t, err, ErrProbeFailed)
	assert.Equal(t, 0, reconciler.calls, "reconciler must not be called when probe fails")

	// Subsequent Apply without RunProbe also refuses because last probe was OK=false.
	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
	require.ErrorIs(t, err, ErrProbeFailed)

	// Cross-slot apply mismatch is rejected.
	_, err = mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{SkipProbeCheck: true})
	require.ErrorIs(t, err, ErrSlotMismatch)

	// Rollback with no history fails closed.
	_, err = mgr.Rollback(ctx, "admin", 1)
	require.ErrorIs(t, err, ErrNoRollbackTarget)

	// Invalid mode on SetSlotMode is rejected.
	_, err = mgr.SetSlotMode(ctx, "admin", 1, SlotModeUpstream)
	require.ErrorIs(t, err, ErrInvalidSlotMode)

	// SetSlotMode rollback on reconcile failure restores previous mode (blackhole when uninitialized).
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("push failed"), nil}
	reconciler.mu.Unlock()
	_, err = mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
	require.ErrorIs(t, err, ErrReconcileFailed)
	s1, err := repo.GetSlot(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, SlotModeBlackhole, s1.Mode)

	// Double failure (apply fails AND revert fails) returns both ErrReconcileFailed and ErrRevertFailed.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("apply err"), errors.New("revert err")}
	reconciler.mu.Unlock()
	_, err = mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
	require.ErrorIs(t, err, ErrReconcileFailed)
	require.ErrorIs(t, err, ErrRevertFailed)
}

func TestManager_ConcurrentRaceSafety(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, _, _, _, _ := newTestManager(t)

	u1, err := mgr.Create(ctx, "admin", 1, "Node1", "socks5://203.0.113.10:1080")
	require.NoError(t, err)
	u2, err := mgr.Create(ctx, "admin", 1, "Node2", "socks5://203.0.113.11:1080")
	require.NoError(t, err)
	_, err = mgr.Probe(ctx, 1, u1.ID, "")
	require.NoError(t, err)
	_, err = mgr.Probe(ctx, 1, u2.ID, "")
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			switch idx % 4 {
			case 0:
				_, _ = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
			case 1:
				_, _ = mgr.Apply(ctx, "admin", 1, u2.ID, ApplyOptions{})
			case 2:
				_, _ = mgr.SetSlotMode(ctx, "admin", 1, SlotModeBlackhole)
			case 3:
				_, _ = mgr.Rollback(ctx, "admin", 1)
			}
		}(i)
	}
	wg.Wait()
}

func TestManager_ValidationProberErrorsAndStaleProbe(t *testing.T) {
	t.Parallel()

	// NewManager rejects missing required dependencies and forbidden default probe URL.
	_, err := NewManager(ManagerConfig{})
	require.ErrorIs(t, err, ErrInvalidConfig)
	_, err = NewManager(ManagerConfig{
		Repo:            newMemRepo(),
		Cipher:          mockCipher{},
		Prober:          NewMockExitProber(t),
		Reconciler:      NewMockClusterReconciler(t),
		Audit:           &mockAudit{},
		DefaultProbeURL: "http://127.0.0.1:8080/check",
	})
	require.ErrorIs(t, err, ErrForbiddenAddress)

	ctx := context.Background()
	nowVal := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	repo := newMemRepo()
	prober := NewMockExitProber(t)
	reconciler := NewMockClusterReconciler(t)
	audit := &mockAudit{}
	dynClusterIPs := []netip.Addr{netip.MustParseAddr("192.0.2.1")}
	var cipMu sync.Mutex

	mgr, err := NewManager(ManagerConfig{
		Repo:       repo,
		Cipher:     mockCipher{},
		Prober:     prober,
		Reconciler: reconciler,
		Audit:      audit,
		ClusterIPsFunc: func(context.Context) ([]netip.Addr, error) {
			cipMu.Lock()
			defer cipMu.Unlock()
			return append([]netip.Addr(nil), dynClusterIPs...), nil
		},
		DefaultProbeURL: "https://probe.example.com/ip",
		Now: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return nowVal
		},
	})
	require.NoError(t, err)

	u1, err := mgr.Create(ctx, "admin", 1, "Node1", "socks5://203.0.113.88:1080")
	require.NoError(t, err)

	// BuildUpstreamOutbound returns deterministic JSON.
	out, err := mgr.BuildUpstreamOutbound(ctx, u1.ID, "egress-1")
	require.NoError(t, err)
	assert.Contains(t, string(out), `"tag":"egress-1"`)

	// Passing probe succeeds.
	prober.EXPECT().ProbeOutbound(mock.Anything, mock.Anything, "https://probe.example.com/ip", DefaultProbeTimeout).
		Return(ProbeResult{OK: true, RTTMs: 35, EgressIP: "198.51.100.88"}, nil).Once()
	_, err = mgr.Probe(ctx, 1, u1.ID, "")
	require.NoError(t, err)

	// Advance clock beyond MaxProbeAge -> Apply fails closed with ErrProbeStale.
	nowMu.Lock()
	nowVal = nowVal.Add(20 * time.Minute)
	nowMu.Unlock()
	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{MaxProbeAge: 5 * time.Minute})
	require.ErrorIs(t, err, ErrProbeStale)

	// Prober returning an error clears previous LastProbeOK=true (fail-closed).
	prober.EXPECT().ProbeOutbound(mock.Anything, mock.Anything, "https://probe.example.com/ip", DefaultProbeTimeout).
		Return(ProbeResult{}, errors.New("agent mTLS unreachable")).Once()
	_, err = mgr.Probe(ctx, 1, u1.ID, "")
	require.ErrorIs(t, err, ErrProbeFailed)

	updated, err := repo.GetUpstream(ctx, u1.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.LastProbeOK)
	assert.False(t, *updated.LastProbeOK, "expected LastProbeOK to be cleared to false after prober error")

	// If cluster later gains IP 203.0.113.88, Apply & BuildUpstreamOutbound fail closed!
	cipMu.Lock()
	dynClusterIPs = append(dynClusterIPs, netip.MustParseAddr("203.0.113.88"))
	cipMu.Unlock()
	_, err = mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{SkipProbeCheck: true})
	require.ErrorIs(t, err, ErrClusterIPForbidden)
	_, err = mgr.BuildUpstreamOutbound(ctx, u1.ID, "egress-1")
	require.ErrorIs(t, err, ErrClusterIPForbidden)
}

type strictUUIDRepo struct {
	*memRepo
}

func (r *strictUUIDRepo) UpsertSlot(ctx context.Context, s Slot) error {
	if _, err := validateUUID(s.TransitUUID); err != nil {
		return fmt.Errorf("%w: transit_uuid is required", ErrInvalidConfig)
	}
	return r.memRepo.UpsertSlot(ctx, s)
}

func TestManager_SlotInitializationTransitUUIDAndLabelSupport(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	baseRepo := newMemRepo()
	repo := &strictUUIDRepo{memRepo: baseRepo}
	prober := &mockProber{}
	reconciler := &mockReconciler{}
	audit := &mockAudit{}

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	mgr, err := NewManager(ManagerConfig{
		Repo:            repo,
		Cipher:          mockCipher{},
		Prober:          prober,
		Reconciler:      reconciler,
		Audit:           audit,
		DefaultProbeURL: "https://probe.example.com/ip",
		Now: func() time.Time {
			now = now.Add(time.Second)
			return now
		},
	})
	require.NoError(t, err)

	// 1. Manager.Create initializes missing egress_slots row with default blackhole mode & UUIDv4 TransitUUID.
	u1, err := mgr.Create(ctx, "admin", 2, "Exit Slot 2", "socks5://203.0.113.10:1080")
	require.NoError(t, err)
	s2, err := repo.GetSlot(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, SlotModeBlackhole, s2.Mode)
	assert.Nil(t, s2.ActiveUpstreamID)
	_, err = validateUUID(s2.TransitUUID)
	require.NoError(t, err)
	assert.Equal(t, byte('4'), s2.TransitUUID[14])

	// Creating a second upstream on slot 2 MUST preserve the existing TransitUUID and Label.
	origUUID := s2.TransitUUID
	s2.Label = "Existing Label"
	require.NoError(t, repo.UpsertSlot(ctx, s2))
	_, err = mgr.Create(ctx, "admin", 2, "Exit Slot 2 Alt", "socks5://203.0.113.11:1080")
	require.NoError(t, err)
	s2After, err := repo.GetSlot(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, origUUID, s2After.TransitUUID)
	assert.Equal(t, "Existing Label", s2After.Label)

	// 2. Apply with optional Label updates label atomically; nil Label preserves existing label; bad label fails closed.
	badLabel := "bad\nlabel"
	_, err = mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &badLabel})
	require.ErrorIs(t, err, ErrInvalidConfig)
	tooLongLabel := strings.Repeat("a", maxSlotLabelLen+1)
	_, err = mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &tooLongLabel})
	require.ErrorIs(t, err, ErrInvalidConfig)

	newLabel := "  EU Relay  "
	applied, err := mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &newLabel})
	require.NoError(t, err)
	assert.Equal(t, "EU Relay", applied.Label)
	assert.Equal(t, origUUID, applied.TransitUUID)

	// SetSlotModeWithOptions updates label and rolls back label on reconcile failure.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("reconcile fail"), nil}
	reconciler.mu.Unlock()
	revertedLabel := "Should Revert"
	_, err = mgr.SetSlotModeWithOptions(ctx, "admin", 2, SlotModeDirect, SetModeOptions{Label: &revertedLabel})
	require.ErrorIs(t, err, ErrReconcileFailed)
	afterRevert, err := repo.GetSlot(ctx, 2)
	require.NoError(t, err)
	assert.Equal(t, "EU Relay", afterRevert.Label)
	assert.Equal(t, SlotModeUpstream, afterRevert.Mode)
	assert.Equal(t, origUUID, afterRevert.TransitUUID)

	// Clearing label with empty string works via SetSlotModeWithOptions.
	emptyLabel := ""
	cleared, err := mgr.SetSlotModeWithOptions(ctx, "admin", 2, SlotModeDirect, SetModeOptions{Label: &emptyLabel})
	require.NoError(t, err)
	assert.Empty(t, cleared.Label)
	assert.Equal(t, SlotModeDirect, cleared.Mode)
	assert.Equal(t, origUUID, cleared.TransitUUID)

	// 3. Apply and SetSlotMode on a missing slot (!prevExisted) MUST generate UUIDv4
	// AND preserve nextSlot.TransitUUID on reconcile failure rollback (passing strictUUIDRepo!).
	u3, err := mgr.Create(ctx, "admin", 3, "Slot 3 Upstream", "socks5://203.0.113.33:1080")
	require.NoError(t, err)
	// Remove slot 3 row to explicitly exercise the !prevExisted path in Apply.
	baseRepo.mu.Lock()
	delete(baseRepo.slots, 3)
	baseRepo.mu.Unlock()

	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("apply reconcile boom"), nil}
	reconciler.mu.Unlock()
	_, err = mgr.Apply(ctx, "admin", 3, u3.ID, ApplyOptions{RunProbe: true})
	require.ErrorIs(t, err, ErrReconcileFailed)
	require.NotErrorIs(t, err, ErrRevertFailed)
	s3Reverted, err := repo.GetSlot(ctx, 3)
	require.NoError(t, err)
	assert.Equal(t, SlotModeBlackhole, s3Reverted.Mode)
	assert.Nil(t, s3Reverted.ActiveUpstreamID)
	_, err = validateUUID(s3Reverted.TransitUUID)
	require.NoError(t, err)

	// Exercise !prevExisted path in SetSlotMode on slot 4 (never created via Create) with rollback.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("setmode reconcile boom"), nil}
	reconciler.mu.Unlock()
	_, err = mgr.SetSlotMode(ctx, "admin", 4, SlotModeDirect)
	require.ErrorIs(t, err, ErrReconcileFailed)
	require.NotErrorIs(t, err, ErrRevertFailed)
	s4Reverted, err := repo.GetSlot(ctx, 4)
	require.NoError(t, err)
	assert.Equal(t, SlotModeBlackhole, s4Reverted.Mode)
	_, err = validateUUID(s4Reverted.TransitUUID)
	require.NoError(t, err)

	// Exercise !prevExisted happy path in SetSlotMode on slot 5.
	s5Label := "Slot Five"
	s5, err := mgr.SetSlotModeWithOptions(ctx, "admin", 5, SlotModeDirect, SetModeOptions{Label: &s5Label})
	require.NoError(t, err)
	assert.Equal(t, SlotModeDirect, s5.Mode)
	assert.Equal(t, "Slot Five", s5.Label)
	_, err = validateUUID(s5.TransitUUID)
	require.NoError(t, err)
}

func TestManager_SharedReconcileMuAndNilDefault(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// 1. Nil ReconcileMu remains backward compatible and allocates an internal mutex.
	nilMuMgr, err := NewManager(ManagerConfig{
		Repo:       newMemRepo(),
		Cipher:     mockCipher{},
		Prober:     &mockProber{},
		Reconciler: &mockReconciler{},
		Audit:      &mockAudit{},
	})
	require.NoError(t, err)
	require.NotNil(t, nilMuMgr.reconcileMu)

	// 2. Explicit ReconcileMu serializes Create (ensureSlotExists), Apply, SetSlotMode, and Rollback.
	sharedMu := &sync.Mutex{}
	repo := newMemRepo()
	prober := &mockProber{}
	reconciler := &mockReconciler{}
	audit := &mockAudit{}

	mgr, err := NewManager(ManagerConfig{
		Repo:        repo,
		Cipher:      mockCipher{},
		Prober:      prober,
		Reconciler:  reconciler,
		Audit:       audit,
		ReconcileMu: sharedMu,
	})
	require.NoError(t, err)
	assert.Same(t, sharedMu, mgr.reconcileMu)

	assertSerializedBySharedMu := func(opName string, fn func() error) {
		t.Helper()
		sharedMu.Lock()
		done := make(chan error, 1)
		go func() {
			done <- fn()
		}()
		select {
		case err := <-done:
			sharedMu.Unlock()
			t.Fatalf("%s completed while caller held shared ReconcileMu (err=%v)", opName, err)
		case <-time.After(35 * time.Millisecond):
		}
		sharedMu.Unlock()
		require.NoError(t, <-done, "%s failed after releasing shared ReconcileMu", opName)
	}

	var u1 Upstream
	assertSerializedBySharedMu("Create/ensureSlotExists", func() error {
		var cErr error
		u1, cErr = mgr.Create(ctx, "admin", 1, "SharedMuUp", "socks5://203.0.113.10:1080")
		return cErr
	})
	_, err = mgr.Probe(ctx, 1, u1.ID, "https://probe.example.com/ip")
	require.NoError(t, err)

	assertSerializedBySharedMu("Apply", func() error {
		_, aErr := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
		return aErr
	})
	assertSerializedBySharedMu("SetSlotMode", func() error {
		_, sErr := mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
		return sErr
	})
	assertSerializedBySharedMu("Rollback", func() error {
		_, rErr := mgr.Rollback(ctx, "admin", 1)
		return rErr
	})
}
