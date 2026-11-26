package ipmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memRotationStore struct {
	mu      sync.Mutex
	nextID  int64
	records map[int64]*Rotation
	listErr error
}

var _ RotationLister = (*memRotationStore)(nil)

func newMemRotationStore() *memRotationStore {
	return &memRotationStore{
		nextID:  1,
		records: make(map[int64]*Rotation),
	}
}

func (s *memRotationStore) CreateRotation(_ context.Context, rot *Rotation) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	cp := cloneRotation(rot)
	cp.ID = id
	s.records[id] = cp
	return id, nil
}

func (s *memRotationStore) GetRotation(_ context.Context, id int64) (*Rotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rot, ok := s.records[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneRotation(rot), nil
}

func (s *memRotationStore) UpdateRotation(_ context.Context, rot *Rotation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.records[rot.ID]; !ok {
		return ErrNotFound
	}
	s.records[rot.ID] = cloneRotation(rot)
	return nil
}

func (s *memRotationStore) ListRotationsByNode(_ context.Context, nodeID int64, limit int) ([]*Rotation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []*Rotation
	for _, rot := range s.records {
		if rot.NodeID == nodeID {
			out = append(out, cloneRotation(rot))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// basicRotationStore wraps memRotationStore exposing ONLY RotationStore (not
// RotationLister) to test the in-memory fallback guard.
type basicRotationStore struct {
	inner *memRotationStore
}

func (b *basicRotationStore) CreateRotation(ctx context.Context, rot *Rotation) (int64, error) {
	return b.inner.CreateRotation(ctx, rot)
}

func (b *basicRotationStore) GetRotation(ctx context.Context, id int64) (*Rotation, error) {
	return b.inner.GetRotation(ctx, id)
}

func (b *basicRotationStore) UpdateRotation(ctx context.Context, rot *Rotation) error {
	return b.inner.UpdateRotation(ctx, rot)
}

type memNodeUpdater struct {
	mu       sync.Mutex
	nodes    map[int64]*NodeRecord
	onUpdate func(nodeID int64, ipv4, ipv6 string) error
}

func (u *memNodeUpdater) GetNode(_ context.Context, nodeID int64) (*NodeRecord, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	n, ok := u.nodes[nodeID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *n
	return &cp, nil
}

func (u *memNodeUpdater) UpdateNodeIPs(_ context.Context, nodeID int64, ipv4, ipv6 string) error {
	u.mu.Lock()
	n, ok := u.nodes[nodeID]
	if !ok {
		u.mu.Unlock()
		return ErrNotFound
	}
	cb := u.onUpdate
	u.mu.Unlock()

	if cb != nil {
		if err := cb(nodeID, ipv4, ipv6); err != nil {
			return err
		}
	}

	u.mu.Lock()
	n.PublicIPv4 = ipv4
	n.PublicIPv6 = ipv6
	u.mu.Unlock()
	return nil
}

type mockReconciler struct {
	mu        sync.Mutex
	calls     int
	failUntil int
	failErr   error
}

func (r *mockReconciler) ReconcileCluster(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.calls <= r.failUntil {
		if r.failErr != nil {
			return r.failErr
		}
		return errors.New("simulated reconcile crash")
	}
	return nil
}

func (r *mockReconciler) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

type mockAudit struct {
	mu      sync.Mutex
	entries []string
}

func (a *mockAudit) RecordAudit(_ context.Context, actor, action, targetKind, targetID string, _ map[string]any) error {
	a.mu.Lock()
	a.entries = append(a.entries, actor+":"+action+":"+targetKind+":"+targetID)
	a.mu.Unlock()
	return nil
}

func (a *mockAudit) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, len(a.entries))
	copy(out, a.entries)
	return out
}

type mapProviderResolver struct {
	providers map[int64]Provider
}

func (r *mapProviderResolver) ResolveProvider(_ context.Context, providerID int64) (Provider, error) {
	p, ok := r.providers[providerID]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

func newCloudflareTestServer(t *testing.T, token, zoneID string, initial map[string]cfDNSRecordPayload) (*httptest.Server, func() map[string]cfDNSRecordPayload, *atomic.Int32) {
	t.Helper()
	var (
		mu      sync.Mutex
		records = make(map[string]cfDNSRecordPayload, len(initial))
		writes  atomic.Int32
	)
	for k, v := range initial {
		records[k] = v
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		prefix := "/zones/" + zoneID + "/dns_records"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == prefix:
			key := r.URL.Query().Get("type") + "|" + r.URL.Query().Get("name")
			var list []cfDNSRecordPayload
			if rec, ok := records[key]; ok {
				list = append(list, rec)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": list})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, prefix+"/"):
			writes.Add(1)
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			var body cfDNSRecordPayload
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodPost && r.URL.Path == prefix:
			writes.Add(1)
			var body cfDNSRecordPayload
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = "created-" + body.Type
			records[body.Type+"|"+body.Name] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": body})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
			writes.Add(1)
			id := strings.TrimPrefix(r.URL.Path, prefix+"/")
			for k, rec := range records {
				if rec.ID == id {
					delete(records, k)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": map[string]string{"id": id}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	snapshot := func() map[string]cfDNSRecordPayload {
		mu.Lock()
		defer mu.Unlock()
		cp := make(map[string]cfDNSRecordPayload, len(records))
		for k, v := range records {
			cp[k] = v
		}
		return cp
	}
	return srv, snapshot, &writes
}

func TestRotationManager_FullHappyPathAndDNSRollbackCapturedBeforeNodeMutation(t *testing.T) {
	t.Parallel()

	const (
		cfToken = "test-token-cf"
		zoneID  = "zone-rot-1"
	)

	cfSrv, cfSnapshot, _ := newCloudflareTestServer(t, cfToken, zoneID, map[string]cfDNSRecordPayload{
		"A|relay.example.com": {
			ID:      "rec-a-1",
			Type:    "A",
			Name:    "relay.example.com",
			Content: "192.0.2.10",
			TTL:     300,
			Proxied: false,
		},
	})
	defer cfSrv.Close()

	cfProv, err := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": cfToken,
		"zone_id":   zoneID,
	}, WithBaseURL(cfSrv.URL))
	if err != nil {
		t.Fatalf("NewProvider(cloudflare): %v", err)
	}

	store := newMemRotationStore()
	dnsCapturedBeforeNodeUpdate := false
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			1: {
				ID:         1,
				Name:       "relay-1",
				Role:       "relay",
				PublicIPv4: "192.0.2.10",
				PublicIPv6: "2001:db8::10",
				RealitySNI: "relay.example.com",
				Enabled:    true,
			},
		},
	}

	prober := &fakeProber{}
	prober.set("198.51.100.20", true, "tls 1.3 ok")
	prober.set("2001:db8::20", true, "tls 1.3 ok")

	reconciler := &mockReconciler{}
	audit := &mockAudit{}
	dnsProvID := int64(10)

	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: reconciler,
		Prober:     prober,
		Providers:  &mapProviderResolver{providers: map[int64]Provider{dnsProvID: cfProv}},
		Audit:      audit,
		Now:        func() time.Time { return time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	// 1. Plan.
	rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        1,
		DNSProviderID: &dnsProvID,
		NewIPv4:       "198.51.100.20",
		NewIPv6:       "2001:db8::20",
		DNSRecords: []DNSPlanRecord{
			{Name: "relay.example.com", Family: FamilyIPv4, TTL: 120},
			{Name: "relay.example.com", Family: FamilyIPv6},
		},
		ProbePort: 443,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if rot.State != StatePlanned || rot.OldIPv4 != "192.0.2.10" || rot.NewIPv4 != "198.51.100.20" {
		t.Fatalf("unexpected planned rotation: %+v", rot)
	}

	// Hook UpdateNodeIPs to assert rollback_json ALREADY captured prior DNS records before node mutation!
	nodes.onUpdate = func(_ int64, ipv4, ipv6 string) error {
		cur, err := store.GetRotation(context.Background(), rot.ID)
		if err != nil {
			return err
		}
		var rb RollbackPlan
		if err := decodeStrictJSON([]byte(cur.RollbackJSON), &rb); err != nil {
			return err
		}
		if len(rb.DNSChanges) == 2 && rb.DNSChanges[0].PreviousContent == "192.0.2.10" && rb.DNSChanges[1].Created {
			dnsCapturedBeforeNodeUpdate = true
		}
		return nil
	}

	// 2. Gate.
	gateRes, err := mgr.Gate(context.Background(), "admin", rot.ID)
	if err != nil || !gateRes.Passed || gateRes.Rotation.State != StateGated {
		t.Fatalf("Gate failed: res=%+v err=%v", gateRes, err)
	}

	// 3. Cutover.
	cutRot, err := mgr.Cutover(context.Background(), "admin", rot.ID)
	if err != nil || cutRot.State != StateVerifying {
		t.Fatalf("Cutover failed: rot=%+v err=%v", cutRot, err)
	}
	if !dnsCapturedBeforeNodeUpdate {
		t.Fatal("prior DNS records were NOT persisted in rollback_json before mutating node")
	}
	if reconciler.count() != 1 {
		t.Fatalf("expected 1 reconcile call, got %d", reconciler.count())
	}

	// 4. Verify.
	verRes, err := mgr.Verify(context.Background(), "admin", rot.ID)
	if err != nil || !verRes.OK || verRes.Rotation.State != StateCompleted {
		t.Fatalf("Verify failed: res=%+v err=%v", verRes, err)
	}

	// Verify final node and DNS state.
	finalNode, _ := nodes.GetNode(context.Background(), 1)
	if finalNode.PublicIPv4 != "198.51.100.20" || finalNode.PublicIPv6 != "2001:db8::20" {
		t.Fatalf("unexpected final node IPs: %+v", finalNode)
	}
	dnsState := cfSnapshot()
	if dnsState["A|relay.example.com"].Content != "198.51.100.20" || dnsState["AAAA|relay.example.com"].Content != "2001:db8::20" {
		t.Fatalf("unexpected final Cloudflare DNS state: %+v", dnsState)
	}
	if len(audit.all()) < 4 {
		t.Errorf("expected audit entries for plan/gate/cutover/completed, got %v", audit.all())
	}
}

func TestRotationManager_ResumeAfterSimulatedCrashMidCutover(t *testing.T) {
	t.Parallel()

	const (
		hetznerToken = "test-token-hetzner"
		cfToken      = "test-token-cf"
		zoneID       = "zone-rot-2"
	)

	var allocCount atomic.Int32
	hzSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/primary_ips" {
			allocCount.Add(1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"primary_ip":{"id":501,"ip":"203.0.113.50","type":"ipv4","assignee_id":9001}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hzSrv.Close()

	cfSrv, cfSnapshot, cfWrites := newCloudflareTestServer(t, cfToken, zoneID, map[string]cfDNSRecordPayload{
		"A|exit.example.com": {
			ID:      "rec-exit-a",
			Type:    "A",
			Name:    "exit.example.com",
			Content: "192.0.2.50",
			TTL:     600,
			Proxied: false,
		},
	})
	defer cfSrv.Close()

	hzProv, _ := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": hetznerToken,
		"server_id": "9001",
	}, WithBaseURL(hzSrv.URL))
	cfProv, _ := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": cfToken,
		"zone_id":   zoneID,
	}, WithBaseURL(cfSrv.URL))

	store := newMemRotationStore()
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			2: {ID: 2, Name: "exit-1", PublicIPv4: "192.0.2.50", RealitySNI: "exit.example.com", Enabled: true},
		},
	}
	prober := &fakeProber{}
	prober.set("203.0.113.50", true, "tls 1.3 ok")

	// Reconciler fails on call 1 to simulate a crash mid-cutting_over after IP allocation, DNS update, and node update!
	reconciler := &mockReconciler{failUntil: 1}

	hzID, cfID := int64(1), int64(2)
	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: reconciler,
		Prober:     prober,
		Providers:  &mapProviderResolver{providers: map[int64]Provider{hzID: hzProv, cfID: cfProv}},
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        2,
		ProviderID:    &hzID,
		DNSProviderID: &cfID,
		AllocateIPv4:  true,
		DNSRecords:    []DNSPlanRecord{{Name: "exit.example.com", Family: FamilyIPv4}},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if _, err := mgr.Gate(context.Background(), "admin", rot.ID); err != nil {
		t.Fatalf("Gate: %v", err)
	}

	// Cutover attempt 1: crashes at ReconcileCluster!
	crashedRot, err := mgr.Cutover(context.Background(), "admin", rot.ID)
	if err == nil {
		t.Fatal("expected Cutover attempt 1 to fail on simulated reconcile crash")
	}
	if crashedRot.State != StateCuttingOver {
		t.Fatalf("expected state cutting_over after mid-cutover crash, got %q", crashedRot.State)
	}
	if allocCount.Load() != 1 || cfWrites.Load() != 1 {
		t.Fatalf("expected 1 allocation and 1 DNS write before crash, got alloc=%d dns=%d", allocCount.Load(), cfWrites.Load())
	}

	// Resume Cutover attempt 2 from cutting_over!
	resumedRot, err := mgr.Cutover(context.Background(), "admin", rot.ID)
	if err != nil || resumedRot.State != StateVerifying {
		t.Fatalf("resumed Cutover failed: rot=%+v err=%v", resumedRot, err)
	}
	// CRITICAL: Neither Hetzner allocation nor Cloudflare DNS write was duplicated!
	if allocCount.Load() != 1 {
		t.Fatalf("resumed Cutover duplicated IP allocation: count=%d", allocCount.Load())
	}
	if cfWrites.Load() != 1 {
		t.Fatalf("resumed Cutover duplicated DNS mutation: count=%d", cfWrites.Load())
	}

	// Verify completes cleanly.
	verRes, err := mgr.Verify(context.Background(), "admin", rot.ID)
	if err != nil || !verRes.OK || verRes.Rotation.State != StateCompleted {
		t.Fatalf("Verify after resume failed: res=%+v err=%v", verRes, err)
	}
	if cfSnapshot()["A|exit.example.com"].Content != "203.0.113.50" {
		t.Fatal("unexpected DNS content after resumed cutover")
	}
}

func TestRotationManager_VerifyFailureAndResumableRollback(t *testing.T) {
	t.Parallel()

	const (
		hzToken = "test-token-hetzner"
		cfToken = "test-token-cf"
		zoneID  = "zone-rot-3"
	)

	var released atomic.Int32
	hzSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"primary_ip":{"id":601,"ip":"198.51.100.61","type":"ipv4","assignee_id":9002}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/primary_ips/601/actions/unassign":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"action":{"id":1}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/primary_ips/601":
			released.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer hzSrv.Close()

	cfSrv, cfSnapshot, cfWrites := newCloudflareTestServer(t, cfToken, zoneID, map[string]cfDNSRecordPayload{
		"A|node3.example.com": {
			ID:      "rec-n3-a",
			Type:    "A",
			Name:    "node3.example.com",
			Content: "192.0.2.61",
			TTL:     300,
			Proxied: true,
		},
	})
	defer cfSrv.Close()

	hzProv, _ := NewProvider(ProviderKindHetzner, map[string]string{
		"api_token": hzToken,
		"server_id": "9002",
	}, WithBaseURL(hzSrv.URL))
	cfProv, _ := NewProvider(ProviderKindCloudflare, map[string]string{
		"api_token": cfToken,
		"zone_id":   zoneID,
	}, WithBaseURL(cfSrv.URL))

	store := newMemRotationStore()
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			3: {ID: 3, Name: "relay-3", PublicIPv4: "192.0.2.61", RealitySNI: "node3.example.com", Enabled: true},
		},
	}
	prober := &fakeProber{}
	prober.set("198.51.100.61", false, "connection refused")

	reconciler := &mockReconciler{}
	hzID, cfID := int64(1), int64(2)

	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: reconciler,
		Prober:     prober,
		Providers:  &mapProviderResolver{providers: map[int64]Provider{hzID: hzProv, cfID: cfProv}},
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        3,
		ProviderID:    &hzID,
		DNSProviderID: &cfID,
		AllocateIPv4:  true,
		DNSRecords:    []DNSPlanRecord{{Name: "node3.example.com", Family: FamilyIPv4, TTL: 60}},
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if _, err := mgr.Gate(context.Background(), "admin", rot.ID); err != nil {
		t.Fatalf("Gate: %v", err)
	}
	if _, err := mgr.Cutover(context.Background(), "admin", rot.ID); err != nil {
		t.Fatalf("Cutover: %v", err)
	}

	// Verify fails -> transitions to StateFailed.
	verRes, err := mgr.Verify(context.Background(), "admin", rot.ID)
	if !errors.Is(err, ErrVerifyFailed) || verRes.OK || verRes.Rotation.State != StateFailed {
		t.Fatalf("expected ErrVerifyFailed and StateFailed, got res=%+v err=%v", verRes, err)
	}

	// Simulate transient ReconcileCluster failure during Rollback attempt 1 (call #2 overall).
	reconciler.mu.Lock()
	reconciler.failUntil = 2
	reconciler.mu.Unlock()

	rb1, err := mgr.Rollback(context.Background(), "admin", rot.ID)
	if err == nil || rb1.State != StateRollingBack {
		t.Fatalf("expected rollback attempt 1 to stop in rolling_back, got rot=%+v err=%v", rb1, err)
	}
	writesAfterFirstRollback := cfWrites.Load()

	// Resume Rollback attempt 2 -> finishes reconcile, releases allocated cloud IP, transitions to rolled_back.
	rb2, err := mgr.Rollback(context.Background(), "admin", rot.ID)
	if err != nil || rb2.State != StateRolledBack {
		t.Fatalf("resumed Rollback failed: rot=%+v err=%v", rb2, err)
	}
	// DNS restore was checkpointed and NOT duplicated on retry.
	if cfWrites.Load() != writesAfterFirstRollback {
		t.Fatalf("resumed Rollback duplicated DNS restore: before=%d after=%d", writesAfterFirstRollback, cfWrites.Load())
	}
	if released.Load() != 1 {
		t.Fatalf("expected allocated cloud IP to be released exactly once, got %d", released.Load())
	}

	// Verify prior node IP and exact prior DNS record (IP + TTL=300 + Proxied=true) were restored!
	restoredNode, _ := nodes.GetNode(context.Background(), 3)
	if restoredNode.PublicIPv4 != "192.0.2.61" {
		t.Fatalf("node IPv4 not restored: %+v", restoredNode)
	}
	restoredDNS := cfSnapshot()["A|node3.example.com"]
	if restoredDNS.Content != "192.0.2.61" || restoredDNS.TTL != 300 || !restoredDNS.Proxied {
		t.Fatalf("DNS not restored to exact prior state: %+v", restoredDNS)
	}
}

func TestRotationManager_AutoRollbackAndInvalidTransitions(t *testing.T) {
	t.Parallel()

	store := newMemRotationStore()
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			4:  {ID: 4, Name: "relay-4", PublicIPv4: "192.0.2.80", RealitySNI: "relay4.example.com", Enabled: true},
			40: {ID: 40, Name: "relay-40", PublicIPv4: "192.0.2.80", RealitySNI: "relay40.example.com", Enabled: true},
		},
	}
	prober := &fakeProber{}
	prober.set("198.51.100.80", false, "tls handshake failed")

	reconciler := &mockReconciler{}
	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: reconciler,
		Prober:     prober,
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	// Reject forbidden IP in Plan.
	if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:  4,
		NewIPv4: "10.250.0.80",
	}); !errors.Is(err, ErrInvalidIP) {
		t.Fatalf("expected ErrInvalidIP for private target IP, got %v", err)
	}

	// Reject no-op IP in Plan.
	if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:  4,
		NewIPv4: "192.0.2.80",
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for identical IP, got %v", err)
	}

	// Gate fails closed when pre-check probe fails (stays planned).
	rotGateFail, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:  4,
		NewIPv4: "198.51.100.80",
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	gateRes, err := mgr.Gate(context.Background(), "admin", rotGateFail.ID)
	if !errors.Is(err, ErrGateFailed) || gateRes.Passed || gateRes.Rotation.State != StatePlanned {
		t.Fatalf("expected Gate failure keeping StatePlanned, got res=%+v err=%v", gateRes, err)
	}
	// Cutover directly from planned must fail closed.
	if _, err := mgr.Cutover(context.Background(), "admin", rotGateFail.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition calling Cutover from planned, got %v", err)
	}
	// Planning a second rotation on node 4 while rotGateFail is still non-terminal (planned) must fail with ErrRotationBusy.
	if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        4,
		NewIPv4:       "198.51.100.80",
		SkipGateProbe: true,
	}); !errors.Is(err, ErrRotationBusy) {
		t.Fatalf("expected ErrRotationBusy planning second rotation while planned rotation exists, got %v", err)
	}

	// AutoRollback path on node 40: skip gate probe, cutover, fail Verify -> auto-rolled back!
	rotAuto, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        40,
		NewIPv4:       "198.51.100.80",
		SkipGateProbe: true,
		AutoRollback:  true,
	})
	if err != nil {
		t.Fatalf("Plan auto-rollback: %v", err)
	}
	if _, err := mgr.Gate(context.Background(), "admin", rotAuto.ID); err != nil {
		t.Fatalf("Gate auto-rollback: %v", err)
	}
	if _, err := mgr.Cutover(context.Background(), "admin", rotAuto.ID); err != nil {
		t.Fatalf("Cutover auto-rollback: %v", err)
	}

	verRes, err := mgr.Verify(context.Background(), "admin", rotAuto.ID)
	if !errors.Is(err, ErrVerifyFailed) || !verRes.RolledBack || verRes.Rotation.State != StateRolledBack {
		t.Fatalf("expected auto-rollback on Verify failure, got res=%+v err=%v", verRes, err)
	}
	n40, _ := nodes.GetNode(context.Background(), 40)
	if n40.PublicIPv4 != "192.0.2.80" {
		t.Fatalf("node IP not reverted by AutoRollback: %+v", n40)
	}

	// Calling Rollback again from rolled_back fails closed.
	if _, err := mgr.Rollback(context.Background(), "admin", rotAuto.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition calling Rollback from rolled_back, got %v", err)
	}

	// Gate fails closed when node public IPs drift after Plan (node 40 is now free after terminal rolled_back).
	rotDrift, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:        40,
		NewIPv4:       "203.0.113.80",
		SkipGateProbe: true,
	})
	if err != nil {
		t.Fatalf("Plan drift test: %v", err)
	}
	_ = nodes.UpdateNodeIPs(context.Background(), 40, "192.0.2.81", "")
	driftGate, err := mgr.Gate(context.Background(), "admin", rotDrift.ID)
	if !errors.Is(err, ErrGateFailed) || driftGate.Passed || !strings.Contains(driftGate.Rotation.Error, "node_drift") {
		t.Fatalf("expected node_drift gate failure, got res=%+v err=%v", driftGate, err)
	}
}

func TestRotationManager_SprintboxAllocateAssignAndRollbackRelease(t *testing.T) {
	t.Parallel()

	const sbToken = "test-token-sprintbox"

	var attached, released atomic.Int32
	sbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-9/ips":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"ip":{"id":"sb-ip-9","ip":"198.51.100.99","family":"ipv4","attached":false}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-9/ips/sb-ip-9/attach":
			attached.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/vds/vds-9/ips/sb-ip-9/detach":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/vds/vds-9/ips/sb-ip-9":
			released.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer sbSrv.Close()

	sbProv, err := NewProvider(ProviderKindSprintbox, map[string]string{
		"api_token": sbToken,
		"vds_id":    "vds-9",
	}, WithBaseURL(sbSrv.URL))
	if err != nil {
		t.Fatalf("NewProvider(sprintbox): %v", err)
	}

	store := newMemRotationStore()
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			9: {ID: 9, Name: "relay-sb", PublicIPv4: "192.0.2.99", RealitySNI: "sb.example.com", Enabled: true},
		},
	}
	prober := &fakeProber{}
	prober.set("198.51.100.99", false, "port 443 closed")

	sbID := int64(9)
	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: &mockReconciler{},
		Prober:     prober,
		Providers:  &mapProviderResolver{providers: map[int64]Provider{sbID: sbProv}},
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:       9,
		ProviderID:   &sbID,
		AllocateIPv4: true,
		AutoRollback: true,
	})
	if err != nil {
		t.Fatalf("Plan sprintbox: %v", err)
	}
	if _, err := mgr.Gate(context.Background(), "admin", rot.ID); err != nil {
		t.Fatalf("Gate sprintbox: %v", err)
	}
	cutRot, err := mgr.Cutover(context.Background(), "admin", rot.ID)
	if err != nil || cutRot.NewIPv4 != "198.51.100.99" {
		t.Fatalf("Cutover sprintbox: rot=%+v err=%v", cutRot, err)
	}
	if attached.Load() != 1 {
		t.Fatalf("expected Sprintbox AssignIP (attach) to be called once using provider server_id, got %d", attached.Load())
	}

	verRes, err := mgr.Verify(context.Background(), "admin", rot.ID)
	if !errors.Is(err, ErrVerifyFailed) || !verRes.RolledBack || verRes.Rotation.State != StateRolledBack {
		t.Fatalf("expected verify failure + auto-rollback, got res=%+v err=%v", verRes, err)
	}
	if released.Load() != 1 {
		t.Fatalf("expected Sprintbox ReleaseIP to be called once on rollback, got %d", released.Load())
	}
}

func TestRotationManager_ConcurrentBusyGuard(t *testing.T) {
	t.Parallel()

	store := newMemRotationStore()
	nodes := &memNodeUpdater{
		nodes: map[int64]*NodeRecord{
			5: {ID: 5, Name: "relay-5", PublicIPv4: "192.0.2.90", Enabled: true},
		},
	}
	started := make(chan struct{})
	releaseGate := make(chan struct{})
	slowProber := &blockingProber{started: started, release: releaseGate}

	mgr, err := NewRotationManager(RotationManagerConfig{
		Store:      store,
		Nodes:      nodes,
		Reconciler: &mockReconciler{},
		Prober:     slowProber,
	})
	if err != nil {
		t.Fatalf("NewRotationManager: %v", err)
	}

	rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
		NodeID:  5,
		NewIPv4: "203.0.113.90",
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = mgr.Gate(context.Background(), "admin", rot.ID)
	}()

	<-started
	_, err = mgr.Gate(context.Background(), "admin", rot.ID)
	close(releaseGate)
	wg.Wait()

	if !errors.Is(err, ErrRotationBusy) {
		t.Fatalf("expected ErrRotationBusy for concurrent operation on same rotation, got %v", err)
	}
}

type blockingProber struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingProber) Probe(_ context.Context, target ProbeTarget) CheckResult {
	close(b.started)
	<-b.release
	return CheckResult{
		NodeID:    target.NodeID,
		IP:        target.IP,
		Family:    target.Family,
		Port:      target.Port,
		OK:        true,
		Detail:    "tcp ok",
		CheckedAt: time.Now().UTC(),
	}
}

func TestRotationManager_PlanRejectsNonTerminalStatesAndAllowsTerminal(t *testing.T) {
	t.Parallel()

	nonTerminalStates := []RotationState{
		StatePlanned,
		StateGated,
		StateCuttingOver,
		StateVerifying,
		StateRollingBack,
	}
	for _, st := range nonTerminalStates {
		st := st
		t.Run("reject_non_terminal_"+string(st), func(t *testing.T) {
			t.Parallel()
			store := newMemRotationStore()
			nodes := &memNodeUpdater{
				nodes: map[int64]*NodeRecord{
					10: {ID: 10, Name: "node-10", PublicIPv4: "192.0.2.10", Enabled: true},
					11: {ID: 11, Name: "node-11", PublicIPv4: "192.0.2.11", Enabled: true},
				},
			}
			// Seed an existing rotation directly in store (simulating state across restart).
			_, err := store.CreateRotation(context.Background(), &Rotation{
				NodeID:  10,
				State:   st,
				OldIPv4: "192.0.2.10",
				NewIPv4: "198.51.100.10",
			})
			if err != nil {
				t.Fatalf("seed rotation: %v", err)
			}

			mgr, err := NewRotationManager(RotationManagerConfig{
				Store:      store,
				Nodes:      nodes,
				Reconciler: &mockReconciler{},
				Prober:     &fakeProber{},
			})
			if err != nil {
				t.Fatalf("NewRotationManager: %v", err)
			}

			// Same node must be rejected with ErrRotationBusy.
			if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
				NodeID:        10,
				NewIPv4:       "203.0.113.10",
				SkipGateProbe: true,
			}); !errors.Is(err, ErrRotationBusy) {
				t.Fatalf("state %q: expected ErrRotationBusy for same node, got %v", st, err)
			}

			// Different node must still be allowed.
			other, err := mgr.Plan(context.Background(), "admin", PlanRequest{
				NodeID:        11,
				NewIPv4:       "203.0.113.11",
				SkipGateProbe: true,
			})
			if err != nil || other.State != StatePlanned {
				t.Fatalf("state %q: expected Plan on different node to succeed, got rot=%+v err=%v", st, other, err)
			}
		})
	}

	terminalStates := []RotationState{
		StateCompleted,
		StateRolledBack,
		StateFailed,
	}
	for _, st := range terminalStates {
		st := st
		t.Run("allow_after_terminal_"+string(st), func(t *testing.T) {
			t.Parallel()
			store := newMemRotationStore()
			nodes := &memNodeUpdater{
				nodes: map[int64]*NodeRecord{
					12: {ID: 12, Name: "node-12", PublicIPv4: "192.0.2.12", Enabled: true},
				},
			}
			_, err := store.CreateRotation(context.Background(), &Rotation{
				NodeID:  12,
				State:   st,
				OldIPv4: "192.0.2.1",
				NewIPv4: "192.0.2.12",
			})
			if err != nil {
				t.Fatalf("seed rotation: %v", err)
			}
			mgr, err := NewRotationManager(RotationManagerConfig{
				Store:      store,
				Nodes:      nodes,
				Reconciler: &mockReconciler{},
				Prober:     &fakeProber{},
			})
			if err != nil {
				t.Fatalf("NewRotationManager: %v", err)
			}
			rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
				NodeID:        12,
				NewIPv4:       "203.0.113.12",
				SkipGateProbe: true,
			})
			if err != nil || rot.State != StatePlanned {
				t.Fatalf("terminal state %q: expected Plan to succeed, got rot=%+v err=%v", st, rot, err)
			}
		})
	}

	t.Run("lister_error_fails_closed", func(t *testing.T) {
		t.Parallel()
		store := newMemRotationStore()
		store.listErr = errors.New("db unavailable")
		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				13: {ID: 13, Name: "node-13", PublicIPv4: "192.0.2.13", Enabled: true},
			},
		}
		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      store,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     &fakeProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        13,
			NewIPv4:       "203.0.113.13",
			SkipGateProbe: true,
		}); err == nil {
			t.Fatal("expected Plan to fail closed on RotationLister error")
		}
	})

	t.Run("fallback_without_RotationLister", func(t *testing.T) {
		t.Parallel()
		inner := newMemRotationStore()
		basic := &basicRotationStore{inner: inner}
		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				14: {ID: 14, Name: "node-14", PublicIPv4: "192.0.2.14", Enabled: true},
			},
		}
		prober := &fakeProber{}
		prober.set("198.51.100.14", true, "ok")

		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      basic,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     prober,
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}

		rot1, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        14,
			NewIPv4:       "198.51.100.14",
			SkipGateProbe: true,
		})
		if err != nil {
			t.Fatalf("Plan #1: %v", err)
		}
		// Second Plan on same node while rot1 is planned must fail with ErrRotationBusy even without RotationLister.
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        14,
			NewIPv4:       "203.0.113.14",
			SkipGateProbe: true,
		}); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy in fallback mode, got %v", err)
		}
		// Complete rot1 -> next Plan must succeed.
		if _, err := mgr.Gate(context.Background(), "admin", rot1.ID); err != nil {
			t.Fatalf("Gate: %v", err)
		}
		if _, err := mgr.Cutover(context.Background(), "admin", rot1.ID); err != nil {
			t.Fatalf("Cutover: %v", err)
		}
		if _, err := mgr.Verify(context.Background(), "admin", rot1.ID); err != nil {
			t.Fatalf("Verify: %v", err)
		}
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        14,
			NewIPv4:       "203.0.113.14",
			SkipGateProbe: true,
		}); err != nil {
			t.Fatalf("expected Plan #2 after completion to succeed in fallback mode, got %v", err)
		}
	})
}

func TestRotationManager_PerNodeConcurrencyAndCrossNodeParallelism(t *testing.T) {
	t.Parallel()

	t.Run("same_node_two_rotations_concurrent_cutover_rollback_gate_plan_rejected", func(t *testing.T) {
		t.Parallel()
		store := newMemRotationStore()
		inCutover := make(chan struct{})
		releaseCutover := make(chan struct{})
		var enteredOnce sync.Once

		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				20: {ID: 20, Name: "node-20", PublicIPv4: "192.0.2.20", Enabled: true},
			},
			onUpdate: func(nodeID int64, _, _ string) error {
				if nodeID == 20 {
					enteredOnce.Do(func() { close(inCutover) })
					<-releaseCutover
				}
				return nil
			},
		}

		// Seed three pre-existing rotations for the SAME node 20 directly in store
		// (simulating legacy/pre-existing rows) to exercise per-node execution locking.
		planBytes, _ := json.Marshal(RotationPlan{NodeID: 20, NodeName: "node-20", ProviderKind: ProviderKindManual, ProbePort: 443, SkipGateProbe: true})
		rbBytes, _ := json.Marshal(RollbackPlan{NodeID: 20, OldIPv4: "192.0.2.20"})
		rotA := &Rotation{NodeID: 20, State: StateGated, OldIPv4: "192.0.2.20", NewIPv4: "198.51.100.20", PlanJSON: string(planBytes), RollbackJSON: string(rbBytes)}
		rotB := &Rotation{NodeID: 20, State: StateCuttingOver, OldIPv4: "192.0.2.20", NewIPv4: "203.0.113.20", PlanJSON: string(planBytes), RollbackJSON: string(rbBytes)}
		rotC := &Rotation{NodeID: 20, State: StatePlanned, OldIPv4: "192.0.2.20", NewIPv4: "203.0.113.21", PlanJSON: string(planBytes), RollbackJSON: string(rbBytes)}
		rotA.ID, _ = store.CreateRotation(context.Background(), rotA)
		rotB.ID, _ = store.CreateRotation(context.Background(), rotB)
		rotC.ID, _ = store.CreateRotation(context.Background(), rotC)

		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      store,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     &fakeProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}

		var wg sync.WaitGroup
		var cutAErr error
		var cutARes *Rotation
		wg.Add(1)
		go func() {
			defer wg.Done()
			cutARes, cutAErr = mgr.Cutover(context.Background(), "admin", rotA.ID)
		}()

		<-inCutover

		// While rotA is executing Cutover on node 20, ANY concurrent operation on another
		// rotation of node 20 (Cutover, Rollback, Gate) or Plan on node 20 MUST fail with ErrRotationBusy!
		if _, err := mgr.Cutover(context.Background(), "admin", rotB.ID); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy for concurrent Cutover on second rotation of same node, got %v", err)
		}
		if _, err := mgr.Rollback(context.Background(), "admin", rotB.ID); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy for concurrent Rollback on second rotation of same node, got %v", err)
		}
		if _, err := mgr.Gate(context.Background(), "admin", rotC.ID); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy for concurrent Gate on third rotation of same node, got %v", err)
		}
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{NodeID: 20, NewIPv4: "203.0.113.22", SkipGateProbe: true}); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy for concurrent Plan on same node, got %v", err)
		}

		close(releaseCutover)
		wg.Wait()

		if cutAErr != nil || cutARes == nil || cutARes.State != StateVerifying {
			t.Fatalf("rotA Cutover failed: res=%+v err=%v", cutARes, cutAErr)
		}
	})

	t.Run("different_nodes_execute_cutover_concurrently", func(t *testing.T) {
		t.Parallel()
		store := newMemRotationStore()
		bothInside := make(chan struct{})
		var insideCount atomic.Int32

		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				30: {ID: 30, Name: "node-30", PublicIPv4: "192.0.2.30", Enabled: true},
				31: {ID: 31, Name: "node-31", PublicIPv4: "192.0.2.31", Enabled: true},
			},
			onUpdate: func(_ int64, _, _ string) error {
				if insideCount.Add(1) == 2 {
					close(bothInside)
				}
				select {
				case <-bothInside:
					return nil
				case <-time.After(3 * time.Second):
					return errors.New("timed out waiting for concurrent cross-node cutover")
				}
			},
		}

		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      store,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     &fakeProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}

		rot30, err := mgr.Plan(context.Background(), "admin", PlanRequest{NodeID: 30, NewIPv4: "198.51.100.30", SkipGateProbe: true})
		if err != nil {
			t.Fatalf("Plan node 30: %v", err)
		}
		rot31, err := mgr.Plan(context.Background(), "admin", PlanRequest{NodeID: 31, NewIPv4: "198.51.100.31", SkipGateProbe: true})
		if err != nil {
			t.Fatalf("Plan node 31: %v", err)
		}
		if _, err := mgr.Gate(context.Background(), "admin", rot30.ID); err != nil {
			t.Fatalf("Gate node 30: %v", err)
		}
		if _, err := mgr.Gate(context.Background(), "admin", rot31.ID); err != nil {
			t.Fatalf("Gate node 31: %v", err)
		}

		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errs[0] = mgr.Cutover(context.Background(), "admin", rot30.ID)
		}()
		go func() {
			defer wg.Done()
			_, errs[1] = mgr.Cutover(context.Background(), "admin", rot31.ID)
		}()
		wg.Wait()

		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("expected concurrent cross-node cutovers to succeed, got errs=%v", errs)
		}
	})

	t.Run("concurrent_plan_race_same_node_allows_only_one", func(t *testing.T) {
		t.Parallel()
		store := newMemRotationStore()
		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				35: {ID: 35, Name: "node-35", PublicIPv4: "192.0.2.35", Enabled: true},
			},
		}
		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      store,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     &fakeProber{},
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}

		const workers = 16
		start := make(chan struct{})
		var succeeded atomic.Int32
		var busy atomic.Int32
		var otherErr atomic.Int32
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				<-start
				_, err := mgr.Plan(context.Background(), "admin", PlanRequest{
					NodeID:        35,
					NewIPv4:       "203.0.113.35",
					SkipGateProbe: true,
				})
				switch {
				case err == nil:
					succeeded.Add(1)
				case errors.Is(err, ErrRotationBusy):
					busy.Add(1)
				default:
					otherErr.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()

		if succeeded.Load() != 1 || busy.Load() != workers-1 || otherErr.Load() != 0 {
			t.Fatalf("expected exactly 1 success and %d ErrRotationBusy, got ok=%d busy=%d other=%d",
				workers-1, succeeded.Load(), busy.Load(), otherErr.Load())
		}
	})

	t.Run("verify_autorollback_holds_node_lock_continuously", func(t *testing.T) {
		t.Parallel()
		store := newMemRotationStore()
		rbEntered := make(chan struct{})
		rbRelease := make(chan struct{})
		var callCount atomic.Int32

		nodes := &memNodeUpdater{
			nodes: map[int64]*NodeRecord{
				36: {ID: 36, Name: "node-36", PublicIPv4: "192.0.2.36", Enabled: true},
			},
			onUpdate: func(_ int64, _, _ string) error {
				// 1st update is Cutover; 2nd update is AutoRollback inside Verify.
				if callCount.Add(1) == 2 {
					close(rbEntered)
					<-rbRelease
				}
				return nil
			},
		}
		prober := &fakeProber{}
		prober.set("198.51.100.36", false, "probe timeout")

		mgr, err := NewRotationManager(RotationManagerConfig{
			Store:      store,
			Nodes:      nodes,
			Reconciler: &mockReconciler{},
			Prober:     prober,
		})
		if err != nil {
			t.Fatalf("NewRotationManager: %v", err)
		}

		rot, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        36,
			NewIPv4:       "198.51.100.36",
			SkipGateProbe: true,
			AutoRollback:  true,
		})
		if err != nil {
			t.Fatalf("Plan: %v", err)
		}
		if _, err := mgr.Gate(context.Background(), "admin", rot.ID); err != nil {
			t.Fatalf("Gate: %v", err)
		}
		if _, err := mgr.Cutover(context.Background(), "admin", rot.ID); err != nil {
			t.Fatalf("Cutover: %v", err)
		}

		var wg sync.WaitGroup
		var verRes *VerifyResult
		var verErr error
		wg.Add(1)
		go func() {
			defer wg.Done()
			verRes, verErr = mgr.Verify(context.Background(), "admin", rot.ID)
		}()

		<-rbEntered
		// During AutoRollback inside Verify, Plan for node 36 must be rejected with ErrRotationBusy.
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        36,
			NewIPv4:       "203.0.113.36",
			SkipGateProbe: true,
		}); !errors.Is(err, ErrRotationBusy) {
			t.Fatalf("expected ErrRotationBusy during Verify AutoRollback, got %v", err)
		}
		close(rbRelease)
		wg.Wait()

		if !errors.Is(verErr, ErrVerifyFailed) || verRes == nil || !verRes.RolledBack || verRes.Rotation.State != StateRolledBack {
			t.Fatalf("expected auto-rolled back verify result, got res=%+v err=%v", verRes, verErr)
		}
		// After Verify+AutoRollback finishes, a new rotation can be planned on node 36.
		if _, err := mgr.Plan(context.Background(), "admin", PlanRequest{
			NodeID:        36,
			NewIPv4:       "203.0.113.36",
			SkipGateProbe: true,
		}); err != nil {
			t.Fatalf("expected Plan after AutoRollback completion to succeed, got %v", err)
		}
	})
}
