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
)

// --- Thread-safe in-memory mocks for Manager tests ---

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
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	return mgr, repo, prober, reconciler, audit
}

func TestManager_CreateProbeApplyRollbackHappyPath(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, repo, prober, reconciler, audit := newTestManager(t)

	// Initialize slot 1 as blackhole.
	if err := repo.UpsertSlot(ctx, Slot{
		Slot:        1,
		Mode:        SlotModeBlackhole,
		TransitUUID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
		Label:       "Slot 1",
	}); err != nil {
		t.Fatalf("seed slot: %v", err)
	}

	secretPass := "super-secret-trojan-pass"
	raw1 := fmt.Sprintf("trojan://%s@203.0.113.10:443?security=tls&sni=exit1.example.com#Exit1", secretPass)

	// Create upstream 1
	u1, err := mgr.Create(ctx, "admin", 1, "Primary Exit", raw1)
	if err != nil {
		t.Fatalf("Create u1 failed: %v", err)
	}
	if u1.Protocol != ProtocolTrojan || u1.Name != "Primary Exit" {
		t.Fatalf("unexpected created upstream: %+v", u1)
	}
	if strings.Contains(u1.SummaryJSON, secretPass) || strings.Contains(audit.allJSON(), secretPass) {
		t.Fatalf("secret leaked into summary or audit log")
	}
	if !strings.HasPrefix(u1.ConfigEnc, "enc:") || strings.Contains(u1.ConfigEnc, secretPass) {
		t.Fatalf("expected encrypted config, got %q", u1.ConfigEnc)
	}

	// Apply before probe must fail closed.
	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{}); !errors.Is(err, ErrProbeRequired) {
		t.Fatalf("expected ErrProbeRequired before probe, got %v", err)
	}

	// Probe u1 and verify timeout clamped <= 10s and exact tag "egress-1".
	res, err := mgr.Probe(ctx, 1, u1.ID, "https://probe.example.com/check")
	if err != nil {
		t.Fatalf("Probe failed: %v", err)
	}
	if !res.OK || res.RTTMs != 42 || res.EgressIP != "198.51.100.99" {
		t.Fatalf("unexpected probe result: %+v", res)
	}
	if prober.lastTimeout > MaxProbeTimeout || prober.lastTimeout <= 0 {
		t.Fatalf("probe timeout not clamped to <=10s: %v", prober.lastTimeout)
	}
	var outboundObj map[string]any
	if err := json.Unmarshal(prober.lastOutbound, &outboundObj); err != nil {
		t.Fatalf("unmarshal probed outbound: %v", err)
	}
	if outboundObj["tag"] != "egress-1" {
		t.Fatalf("probed outbound tag=%v, want egress-1", outboundObj["tag"])
	}

	// Verify persisted probe fields.
	storedU1, _ := repo.GetUpstream(ctx, u1.ID)
	if storedU1.LastProbeOK == nil || !*storedU1.LastProbeOK || storedU1.LastProbeEgressIP != "198.51.100.99" {
		t.Fatalf("probe result not persisted: %+v", storedU1)
	}

	// Apply u1
	slotAfterU1, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply u1 failed: %v", err)
	}
	if slotAfterU1.Mode != SlotModeUpstream || slotAfterU1.ActiveUpstreamID == nil || *slotAfterU1.ActiveUpstreamID != u1.ID {
		t.Fatalf("unexpected slot after apply u1: %+v", slotAfterU1)
	}
	if slotAfterU1.TransitUUID != "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee" {
		t.Fatalf("TransitUUID was not preserved across apply")
	}

	// Create & apply u2 using live RunProbe=true
	u2, err := mgr.Create(ctx, "admin", 1, "Secondary Exit", "socks5://203.0.113.20:1080")
	if err != nil {
		t.Fatalf("Create u2 failed: %v", err)
	}
	slotAfterU2, err := mgr.Apply(ctx, "admin", 1, u2.ID, ApplyOptions{RunProbe: true})
	if err != nil {
		t.Fatalf("Apply u2 with RunProbe failed: %v", err)
	}
	if slotAfterU2.ActiveUpstreamID == nil || *slotAfterU2.ActiveUpstreamID != u2.ID {
		t.Fatalf("expected active upstream %d, got %+v", u2.ID, slotAfterU2)
	}

	// Rollback -> should restore u1
	rolledBack, err := mgr.Rollback(ctx, "admin", 1)
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if rolledBack.Mode != SlotModeUpstream || rolledBack.ActiveUpstreamID == nil || *rolledBack.ActiveUpstreamID != u1.ID {
		t.Fatalf("expected rollback to u1 (%d), got %+v", u1.ID, rolledBack)
	}

	// SetSlotMode -> direct, then blackhole
	directSlot, err := mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
	if err != nil {
		t.Fatalf("SetSlotMode direct failed: %v", err)
	}
	if directSlot.Mode != SlotModeDirect || directSlot.ActiveUpstreamID != nil {
		t.Fatalf("expected direct slot with nil upstream, got %+v", directSlot)
	}

	// Rollback from direct -> back to u1
	rbFromDirect, err := mgr.Rollback(ctx, "admin", 1)
	if err != nil {
		t.Fatalf("Rollback from direct failed: %v", err)
	}
	if rbFromDirect.Mode != SlotModeUpstream || rbFromDirect.ActiveUpstreamID == nil || *rbFromDirect.ActiveUpstreamID != u1.ID {
		t.Fatalf("expected rollback from direct to u1, got %+v", rbFromDirect)
	}

	if reconciler.calls != 5 {
		t.Fatalf("expected 5 reconciles, got %d", reconciler.calls)
	}
	if strings.Contains(audit.allJSON(), secretPass) {
		t.Fatalf("secret leaked into audit trail")
	}
}

func TestManager_ApplyAutomaticRollbackOnReconcileFailure(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, repo, _, reconciler, audit := newTestManager(t)

	// Setup u1 active on slot 1.
	u1, err := mgr.Create(ctx, "admin", 1, "Exit 1", "socks5://203.0.113.10:1080")
	if err != nil {
		t.Fatalf("Create u1: %v", err)
	}
	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{RunProbe: true}); err != nil {
		t.Fatalf("Apply u1: %v", err)
	}

	// Create u2 and inject reconcile failure on next call (call #2 fails, revert call #3 succeeds).
	u2, err := mgr.Create(ctx, "admin", 1, "Exit 2", "socks5://203.0.113.20:1080")
	if err != nil {
		t.Fatalf("Create u2: %v", err)
	}
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("agent xray config validation failed"), nil}
	reconciler.mu.Unlock()

	_, err = mgr.Apply(ctx, "admin", 1, u2.ID, ApplyOptions{RunProbe: true})
	if !errors.Is(err, ErrReconcileFailed) {
		t.Fatalf("expected ErrReconcileFailed, got %v", err)
	}
	if errors.Is(err, ErrRevertFailed) {
		t.Fatalf("revert should have succeeded, got %v", err)
	}

	// Verify slot 1 was immediately restored to u1 AND ReconcileCluster was called to revert.
	current, err := repo.GetSlot(ctx, 1)
	if err != nil {
		t.Fatalf("GetSlot: %v", err)
	}
	if current.Mode != SlotModeUpstream || current.ActiveUpstreamID == nil || *current.ActiveUpstreamID != u1.ID {
		t.Fatalf("slot not restored to previous upstream %d: got %+v", u1.ID, current)
	}
	if reconciler.calls != 3 {
		t.Fatalf("expected 3 reconcile calls (apply u1, failed apply u2, revert to u1), got %d", reconciler.calls)
	}

	// Failed apply must NOT pollute upstream_history with u2.
	hist, _ := repo.ListHistory(ctx, 1, 10)
	for _, h := range hist {
		if h.UpstreamID != nil && *h.UpstreamID == u2.ID {
			t.Fatalf("failed apply upstream %d polluted history: %+v", u2.ID, hist)
		}
	}

	// Audit log must record the reverted apply failure.
	if !strings.Contains(audit.allJSON(), "upstream.apply.reverted") {
		t.Fatalf("expected upstream.apply.reverted audit entry, got %s", audit.allJSON())
	}
}

func TestManager_ApplyAndSetModeFailClosedEdges(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, repo, prober, reconciler, _ := newTestManager(t)

	// Slot 0 is strictly reserved for direct egress.
	if _, err := mgr.Create(ctx, "admin", 0, "Bad", "socks5://203.0.113.10:1080"); !errors.Is(err, ErrReservedSlot) {
		t.Fatalf("Create slot 0: expected ErrReservedSlot, got %v", err)
	}
	if _, err := mgr.Probe(ctx, 0, 1, "https://probe.example.com"); !errors.Is(err, ErrReservedSlot) {
		t.Fatalf("Probe slot 0: expected ErrReservedSlot, got %v", err)
	}
	if _, err := mgr.Apply(ctx, "admin", 0, 1, ApplyOptions{SkipProbeCheck: true}); !errors.Is(err, ErrReservedSlot) {
		t.Fatalf("Apply slot 0: expected ErrReservedSlot, got %v", err)
	}
	if _, err := mgr.Rollback(ctx, "admin", 0); !errors.Is(err, ErrReservedSlot) {
		t.Fatalf("Rollback slot 0: expected ErrReservedSlot, got %v", err)
	}
	if _, err := mgr.SetSlotMode(ctx, "admin", 0, SlotModeBlackhole); !errors.Is(err, ErrReservedSlot) {
		t.Fatalf("SetSlotMode slot 0: expected ErrReservedSlot, got %v", err)
	}

	// Reject cluster IP during Create.
	if _, err := mgr.Create(ctx, "admin", 1, "Loop", "socks5://192.0.2.1:1080"); !errors.Is(err, ErrClusterIPForbidden) {
		t.Fatalf("Create cluster IP: expected ErrClusterIPForbidden, got %v", err)
	}

	// Failed live probe prevents Apply.
	u1, err := mgr.Create(ctx, "admin", 1, "Failing", "socks5://203.0.113.10:1080")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	prober.mu.Lock()
	prober.fn = func(context.Context, json.RawMessage, string, time.Duration) (ProbeResult, error) {
		return ProbeResult{OK: false, RTTMs: 120, Error: "connection refused"}, nil
	}
	prober.mu.Unlock()

	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{RunProbe: true}); !errors.Is(err, ErrProbeFailed) {
		t.Fatalf("Apply with failed live probe: expected ErrProbeFailed, got %v", err)
	}
	if reconciler.calls != 0 {
		t.Fatalf("reconciler must not be called when probe fails")
	}

	// Subsequent Apply without RunProbe also refuses because last probe was OK=false.
	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{}); !errors.Is(err, ErrProbeFailed) {
		t.Fatalf("Apply with cached failed probe: expected ErrProbeFailed, got %v", err)
	}

	// Cross-slot apply mismatch is rejected.
	if _, err := mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{SkipProbeCheck: true}); !errors.Is(err, ErrSlotMismatch) {
		t.Fatalf("cross-slot Apply: expected ErrSlotMismatch, got %v", err)
	}

	// Rollback with no history fails closed.
	if _, err := mgr.Rollback(ctx, "admin", 1); !errors.Is(err, ErrNoRollbackTarget) {
		t.Fatalf("Rollback without history: expected ErrNoRollbackTarget, got %v", err)
	}

	// Invalid mode on SetSlotMode is rejected.
	if _, err := mgr.SetSlotMode(ctx, "admin", 1, SlotModeUpstream); !errors.Is(err, ErrInvalidSlotMode) {
		t.Fatalf("SetSlotMode(upstream): expected ErrInvalidSlotMode, got %v", err)
	}

	// SetSlotMode rollback on reconcile failure restores previous mode (blackhole when uninitialized).
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("push failed"), nil}
	reconciler.mu.Unlock()
	if _, err := mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect); !errors.Is(err, ErrReconcileFailed) {
		t.Fatalf("SetSlotMode reconcile fail: expected ErrReconcileFailed, got %v", err)
	}
	s1, err := repo.GetSlot(ctx, 1)
	if err != nil {
		t.Fatalf("GetSlot after SetSlotMode revert: %v", err)
	}
	if s1.Mode != SlotModeBlackhole {
		t.Fatalf("expected uninitialized slot revert to fail closed to blackhole, got %q", s1.Mode)
	}

	// Double failure (apply fails AND revert fails) returns both ErrReconcileFailed and ErrRevertFailed.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("apply err"), errors.New("revert err")}
	reconciler.mu.Unlock()
	_, err = mgr.SetSlotMode(ctx, "admin", 1, SlotModeDirect)
	if !errors.Is(err, ErrReconcileFailed) || !errors.Is(err, ErrRevertFailed) {
		t.Fatalf("expected both ErrReconcileFailed and ErrRevertFailed, got %v", err)
	}
}

func TestManager_ConcurrentRaceSafety(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mgr, _, _, _, _ := newTestManager(t)

	u1, err := mgr.Create(ctx, "admin", 1, "Node1", "socks5://203.0.113.10:1080")
	if err != nil {
		t.Fatalf("Create u1: %v", err)
	}
	u2, err := mgr.Create(ctx, "admin", 1, "Node2", "socks5://203.0.113.11:1080")
	if err != nil {
		t.Fatalf("Create u2: %v", err)
	}
	if _, err := mgr.Probe(ctx, 1, u1.ID, ""); err != nil {
		t.Fatalf("Probe u1: %v", err)
	}
	if _, err := mgr.Probe(ctx, 1, u2.ID, ""); err != nil {
		t.Fatalf("Probe u2: %v", err)
	}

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
	if _, err := NewManager(ManagerConfig{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for empty ManagerConfig, got %v", err)
	}
	if _, err := NewManager(ManagerConfig{
		Repo:            newMemRepo(),
		Cipher:          mockCipher{},
		Prober:          &mockProber{},
		Reconciler:      &mockReconciler{},
		Audit:           &mockAudit{},
		DefaultProbeURL: "http://127.0.0.1:8080/check",
	}); !errors.Is(err, ErrForbiddenAddress) {
		t.Fatalf("expected ErrForbiddenAddress for loopback DefaultProbeURL, got %v", err)
	}

	ctx := context.Background()
	nowVal := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	repo := newMemRepo()
	prober := &mockProber{}
	reconciler := &mockReconciler{}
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
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	u1, err := mgr.Create(ctx, "admin", 1, "Node1", "socks5://203.0.113.88:1080")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// BuildUpstreamOutbound returns deterministic JSON.
	out, err := mgr.BuildUpstreamOutbound(ctx, u1.ID, "egress-1")
	if err != nil {
		t.Fatalf("BuildUpstreamOutbound failed: %v", err)
	}
	if !strings.Contains(string(out), `"tag":"egress-1"`) {
		t.Fatalf("unexpected outbound: %s", out)
	}

	// Passing probe succeeds.
	if _, err := mgr.Probe(ctx, 1, u1.ID, ""); err != nil {
		t.Fatalf("initial Probe failed: %v", err)
	}

	// Advance clock beyond MaxProbeAge -> Apply fails closed with ErrProbeStale.
	nowMu.Lock()
	nowVal = nowVal.Add(20 * time.Minute)
	nowMu.Unlock()
	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{MaxProbeAge: 5 * time.Minute}); !errors.Is(err, ErrProbeStale) {
		t.Fatalf("expected ErrProbeStale, got %v", err)
	}

	// Prober returning an error clears previous LastProbeOK=true (fail-closed).
	prober.mu.Lock()
	prober.fn = func(context.Context, json.RawMessage, string, time.Duration) (ProbeResult, error) {
		return ProbeResult{}, errors.New("agent mTLS unreachable")
	}
	prober.mu.Unlock()
	if _, err := mgr.Probe(ctx, 1, u1.ID, ""); !errors.Is(err, ErrProbeFailed) {
		t.Fatalf("expected ErrProbeFailed when prober returns error, got %v", err)
	}
	updated, _ := repo.GetUpstream(ctx, u1.ID)
	if updated.LastProbeOK == nil || *updated.LastProbeOK {
		t.Fatalf("expected LastProbeOK to be cleared to false after prober error")
	}

	// If cluster later gains IP 203.0.113.88, Apply & BuildUpstreamOutbound fail closed!
	cipMu.Lock()
	dynClusterIPs = append(dynClusterIPs, netip.MustParseAddr("203.0.113.88"))
	cipMu.Unlock()
	if _, err := mgr.Apply(ctx, "admin", 1, u1.ID, ApplyOptions{SkipProbeCheck: true}); !errors.Is(err, ErrClusterIPForbidden) {
		t.Fatalf("expected ErrClusterIPForbidden after dynamic cluster IP update, got %v", err)
	}
	if _, err := mgr.BuildUpstreamOutbound(ctx, u1.ID, "egress-1"); !errors.Is(err, ErrClusterIPForbidden) {
		t.Fatalf("expected BuildUpstreamOutbound ErrClusterIPForbidden, got %v", err)
	}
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
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	// 1. Manager.Create initializes missing egress_slots row with default blackhole mode & UUIDv4 TransitUUID.
	u1, err := mgr.Create(ctx, "admin", 2, "Exit Slot 2", "socks5://203.0.113.10:1080")
	if err != nil {
		t.Fatalf("Create on missing slot 2 failed: %v", err)
	}
	s2, err := repo.GetSlot(ctx, 2)
	if err != nil {
		t.Fatalf("expected slot 2 to be initialized on Create: %v", err)
	}
	if s2.Mode != SlotModeBlackhole || s2.ActiveUpstreamID != nil {
		t.Fatalf("expected initial slot 2 mode=blackhole nil upstream, got %+v", s2)
	}
	if _, err := validateUUID(s2.TransitUUID); err != nil || s2.TransitUUID[14] != '4' {
		t.Fatalf("expected valid UUIDv4 TransitUUID on Create, got %q (%v)", s2.TransitUUID, err)
	}

	// Creating a second upstream on slot 2 MUST preserve the existing TransitUUID and Label.
	origUUID := s2.TransitUUID
	s2.Label = "Existing Label"
	if err := repo.UpsertSlot(ctx, s2); err != nil {
		t.Fatalf("seed label: %v", err)
	}
	if _, err := mgr.Create(ctx, "admin", 2, "Exit Slot 2 Alt", "socks5://203.0.113.11:1080"); err != nil {
		t.Fatalf("second Create failed: %v", err)
	}
	s2After, _ := repo.GetSlot(ctx, 2)
	if s2After.TransitUUID != origUUID || s2After.Label != "Existing Label" {
		t.Fatalf("second Create overwrote existing slot: got %+v", s2After)
	}

	// 2. Apply with optional Label updates label atomically; nil Label preserves existing label; bad label fails closed.
	badLabel := "bad\nlabel"
	if _, err := mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &badLabel}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for control char label, got %v", err)
	}
	tooLongLabel := strings.Repeat("a", maxSlotLabelLen+1)
	if _, err := mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &tooLongLabel}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for >64 char label, got %v", err)
	}

	newLabel := "  EU Relay  "
	applied, err := mgr.Apply(ctx, "admin", 2, u1.ID, ApplyOptions{RunProbe: true, Label: &newLabel})
	if err != nil {
		t.Fatalf("Apply with Label failed: %v", err)
	}
	if applied.Label != "EU Relay" || applied.TransitUUID != origUUID {
		t.Fatalf("unexpected slot after Apply with Label: %+v", applied)
	}

	// SetSlotModeWithOptions updates label and rolls back label on reconcile failure.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("reconcile fail"), nil}
	reconciler.mu.Unlock()
	revertedLabel := "Should Revert"
	if _, err := mgr.SetSlotModeWithOptions(ctx, "admin", 2, SlotModeDirect, SetModeOptions{Label: &revertedLabel}); !errors.Is(err, ErrReconcileFailed) {
		t.Fatalf("expected ErrReconcileFailed, got %v", err)
	}
	afterRevert, _ := repo.GetSlot(ctx, 2)
	if afterRevert.Label != "EU Relay" || afterRevert.Mode != SlotModeUpstream || afterRevert.TransitUUID != origUUID {
		t.Fatalf("slot mode/label/UUID not restored after reconcile failure: %+v", afterRevert)
	}

	// Clearing label with empty string works via SetSlotModeWithOptions.
	emptyLabel := ""
	cleared, err := mgr.SetSlotModeWithOptions(ctx, "admin", 2, SlotModeDirect, SetModeOptions{Label: &emptyLabel})
	if err != nil {
		t.Fatalf("SetSlotModeWithOptions clear label failed: %v", err)
	}
	if cleared.Label != "" || cleared.Mode != SlotModeDirect || cleared.TransitUUID != origUUID {
		t.Fatalf("unexpected slot after clearing label: %+v", cleared)
	}

	// 3. Apply and SetSlotMode on a missing slot (!prevExisted) MUST generate UUIDv4
	// AND preserve nextSlot.TransitUUID on reconcile failure rollback (passing strictUUIDRepo!).
	u3, err := mgr.Create(ctx, "admin", 3, "Slot 3 Upstream", "socks5://203.0.113.33:1080")
	if err != nil {
		t.Fatalf("Create slot 3: %v", err)
	}
	// Remove slot 3 row to explicitly exercise the !prevExisted path in Apply.
	baseRepo.mu.Lock()
	delete(baseRepo.slots, 3)
	baseRepo.mu.Unlock()

	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("apply reconcile boom"), nil}
	reconciler.mu.Unlock()
	if _, err := mgr.Apply(ctx, "admin", 3, u3.ID, ApplyOptions{RunProbe: true}); !errors.Is(err, ErrReconcileFailed) || errors.Is(err, ErrRevertFailed) {
		t.Fatalf("expected clean revert on !prevExisted Apply failure, got %v", err)
	}
	s3Reverted, err := repo.GetSlot(ctx, 3)
	if err != nil {
		t.Fatalf("GetSlot(3) after !prevExisted Apply revert: %v", err)
	}
	if s3Reverted.Mode != SlotModeBlackhole || s3Reverted.ActiveUpstreamID != nil {
		t.Fatalf("expected blackhole slot after !prevExisted Apply revert, got %+v", s3Reverted)
	}
	if _, err := validateUUID(s3Reverted.TransitUUID); err != nil {
		t.Fatalf("expected valid preserved TransitUUID on !prevExisted Apply revert, got %q", s3Reverted.TransitUUID)
	}

	// Exercise !prevExisted path in SetSlotMode on slot 4 (never created via Create) with rollback.
	reconciler.mu.Lock()
	reconciler.results = []error{errors.New("setmode reconcile boom"), nil}
	reconciler.mu.Unlock()
	if _, err := mgr.SetSlotMode(ctx, "admin", 4, SlotModeDirect); !errors.Is(err, ErrReconcileFailed) || errors.Is(err, ErrRevertFailed) {
		t.Fatalf("expected clean revert on !prevExisted SetSlotMode failure, got %v", err)
	}
	s4Reverted, err := repo.GetSlot(ctx, 4)
	if err != nil {
		t.Fatalf("GetSlot(4) after !prevExisted SetSlotMode revert: %v", err)
	}
	if s4Reverted.Mode != SlotModeBlackhole {
		t.Fatalf("expected blackhole mode after !prevExisted SetSlotMode revert, got %+v", s4Reverted)
	}
	if _, err := validateUUID(s4Reverted.TransitUUID); err != nil {
		t.Fatalf("expected valid preserved TransitUUID on !prevExisted SetSlotMode revert, got %q", s4Reverted.TransitUUID)
	}

	// Exercise !prevExisted happy path in SetSlotMode on slot 5.
	s5Label := "Slot Five"
	s5, err := mgr.SetSlotModeWithOptions(ctx, "admin", 5, SlotModeDirect, SetModeOptions{Label: &s5Label})
	if err != nil {
		t.Fatalf("SetSlotModeWithOptions on missing slot 5 failed: %v", err)
	}
	if s5.Mode != SlotModeDirect || s5.Label != "Slot Five" {
		t.Fatalf("unexpected slot 5: %+v", s5)
	}
	if _, err := validateUUID(s5.TransitUUID); err != nil {
		t.Fatalf("expected valid UUIDv4 on slot 5, got %q", s5.TransitUUID)
	}
}
