package webhooks

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

func openTestBox(t *testing.T) *crypto.Box {
	t.Helper()
	key, err := crypto.GenerateKey()
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)
	return box
}

func TestSignAndVerifyPayload(t *testing.T) {
	t.Parallel()
	secret, err := GenerateSecret()
	require.NoError(t, err)
	assert.Contains(t, secret, SecretPrefix)

	body := []byte(`{"id":"11111111-1111-4111-8111-111111111111","type":"node.offline","data":{"node_id":7}}`)
	ts := int64(1766500000)

	sig := SignPayload(secret, ts, body)
	assert.True(t, VerifySignature(secret, ts, body, sig))
	assert.False(t, VerifySignature(secret, ts+1, body, sig))
	assert.False(t, VerifySignature(secret, ts, []byte(`{"tampered":true}`), sig))
	assert.False(t, VerifySignature("wrong-secret", ts, body, sig))
	assert.False(t, VerifySignature(secret, ts, body, "invalid"))
}

func TestValidateEvents(t *testing.T) {
	t.Parallel()
	evs, err := ValidateEvents([]string{" node.online ", "alert.fired", "node.online"})
	require.NoError(t, err)
	assert.Equal(t, []string{EventNodeOnline, EventAlertFired}, evs)

	_, err = ValidateEvents(nil)
	require.Error(t, err)

	_, err = ValidateEvents([]string{"not.real"})
	require.Error(t, err)
	assert.Len(t, AllEventTypes(), 11)
}

func TestValidateTargetURLAndSSRFGuards(t *testing.T) {
	t.Parallel()
	valid := []string{
		"https://hooks.example.com/waygate",
		"https://hooks.example.com:8443/events?source=prod",
		"https://198.51.100.10/hook",
		"https://[2001:db8::10]/hook",
	}
	for _, raw := range valid {
		got, err := ValidateTargetURL(raw)
		require.NoError(t, err, "expected valid URL: %s", raw)
		assert.Equal(t, raw, got)
	}

	blocked := []string{
		"",
		"http://hooks.example.com/waygate",
		"ftp://hooks.example.com/waygate",
		"https://user:pass@hooks.example.com/waygate",
		"https://hooks.example.com/waygate#frag",
		"https://hooks.example.com/../secret",
		"https://127.0.0.1/hook",
		"https://[::1]/hook",
		"https://10.0.0.1/hook",
		"https://172.16.0.5/hook",
		"https://192.168.1.1/hook",
		"https://100.64.0.1/hook",
		"https://169.254.169.254/latest/meta-data/",
		"https://224.0.0.1/hook",
		"https://0.0.0.0/hook",
		"https://[fc00::1]/hook",
		"https://[fd00:db8::1]/hook",
		"https://[fe80::1]/hook",
		"https://[::ffff:127.0.0.1]/hook",
		"https://[::ffff:169.254.169.254]/hook",
		"https://localhost/hook",
		"https://svc.internal/hook",
		"https://metadata.google.internal/hook",
		"https://printer.local/hook",
		"https://singlelabel/hook",
		"https://2130706433/hook",
		"https://hooks.example.com:0/hook",
		"https://hooks.example.com:99999/hook",
	}
	for _, raw := range blocked {
		_, err := ValidateTargetURL(raw)
		assert.Error(t, err, "expected blocked URL: %s", raw)
	}
}

func TestSafeDialContextBlocksDNSRebindingAndPrivateIPs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		ips  []netip.Addr
	}{
		{"loopback", []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{"mixed public and private", []netip.Addr{netip.MustParseAddr("198.51.100.1"), netip.MustParseAddr("10.0.0.2")}},
		{"cgnat", []netip.Addr{netip.MustParseAddr("100.64.0.10")}},
		{"metadata", []netip.Addr{netip.MustParseAddr("169.254.169.254")}},
		{"ipv4-mapped ipv6", []netip.Addr{netip.MustParseAddr("::ffff:127.0.0.1")}},
		{"ula ipv6", []netip.Addr{netip.MustParseAddr("fd00:db8::1")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dial := newSafeDialContext(false, func(_ context.Context, _, _ string) ([]netip.Addr, error) {
				return tc.ips, nil
			})
			conn, err := dial(context.Background(), "tcp", "hooks.example.com:443")
			if conn != nil {
				_ = conn.Close()
			}
			require.Error(t, err)
		})
	}
}

func loadAtomicString(t *testing.T, v *atomic.Value) string {
	t.Helper()
	s, ok := v.Load().(string)
	require.True(t, ok, "expected stored string header/body")
	return s
}

func TestDispatcherDeliverySigningRedirectRetryDeadLetterAndPrune(t *testing.T) {
	ctx := context.Background()
	st := storetest.Open(t)
	box := openTestBox(t)

	now := time.Date(2026, 12, 23, 17, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }

	var (
		statusCode  atomic.Int32
		gotSig      atomic.Value
		gotTS       atomic.Value
		gotEvent    atomic.Value
		gotDelivery atomic.Value
		gotUA       atomic.Value
		gotBody     atomic.Value
	)
	statusCode.Store(http.StatusOK)

	// Target server handles both normal POST and redirect test.
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://127.0.0.1:1/forbidden", http.StatusFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		gotSig.Store(r.Header.Get("X-Waygate-Signature-256"))
		gotTS.Store(r.Header.Get("X-Waygate-Timestamp"))
		gotEvent.Store(r.Header.Get("X-Waygate-Event"))
		gotDelivery.Store(r.Header.Get("X-Waygate-Delivery"))
		gotUA.Store(r.Header.Get("User-Agent"))
		gotBody.Store(string(raw))
		w.WriteHeader(int(statusCode.Load()))
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer target.Close()

	secret, err := GenerateSecret()
	require.NoError(t, err)

	wh := &store.EventWebhook{
		Name:           "receiver-ok",
		URL:            target.URL + "/hook",
		Events:         []string{EventNodeOffline},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, wh, func(id int64) (string, error) {
		return box.EncryptStringV2(secret, store.AADEventWebhookSecret(id))
	}))

	disp, err := newDispatcher(Config{
		Store:        st,
		Cipher:       box,
		Now:          nowFn,
		MaxAttempts:  3,
		BaseBackoff:  10 * time.Second,
		MaxBackoff:   60 * time.Second,
		Retention:    7 * 24 * time.Hour,
		PollInterval: time.Hour,
	}, testHooks{
		allowLoopback: true,
		randFloat:     func() float64 { return 0.5 }, // exact 1.0x backoff
	})
	require.NoError(t, err)

	disp.Start(ctx)
	disp.Emit(EventNodeOffline, map[string]any{"node_id": 42, "node_name": "edge-01"})
	require.NoError(t, disp.Flush(ctx))

	processed, err := disp.ProcessDue(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, processed)

	// Verify HMAC signature & headers match raw delivered body.
	rawBody := []byte(loadAtomicString(t, &gotBody))
	tsVal, err := strconv.ParseInt(loadAtomicString(t, &gotTS), 10, 64)
	require.NoError(t, err)
	assert.True(t, VerifySignature(secret, tsVal, rawBody, loadAtomicString(t, &gotSig)))
	assert.Equal(t, EventNodeOffline, loadAtomicString(t, &gotEvent))
	assert.NotEmpty(t, loadAtomicString(t, &gotDelivery))
	assert.Equal(t, "waygate-webhook", loadAtomicString(t, &gotUA))

	// Redirect must be rejected and recorded as dead on one-shot test delivery.
	redirWH := &store.EventWebhook{
		Name:           "receiver-redir",
		URL:            target.URL + "/redirect",
		Events:         []string{EventAlertFired},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, redirWH, func(id int64) (string, error) {
		return box.EncryptStringV2(secret, store.AADEventWebhookSecret(id))
	}))
	testDlv, err := disp.DeliverTest(ctx, redirWH.ID)
	require.NoError(t, err)
	assert.Equal(t, store.WebhookDeliveryDead, testDlv.Status)
	assert.Contains(t, testDlv.ErrorMessage, "redirects are not allowed")

	// Retry backoff and dead-letter cap (MaxAttempts = 3).
	statusCode.Store(http.StatusInternalServerError)
	disp.Emit(EventNodeOffline, map[string]any{"node_id": 99})
	require.NoError(t, disp.Flush(ctx))

	_, err = disp.ProcessDue(ctx)
	require.NoError(t, err)
	rows, total, err := st.ListEventWebhookDeliveries(ctx, store.EventWebhookDeliveryFilter{WebhookID: wh.ID, Limit: 10})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	retryDlv := rows[0]
	assert.Equal(t, store.WebhookDeliveryFailed, retryDlv.Status)
	assert.Equal(t, 1, retryDlv.Attempts)
	assert.True(t, retryDlv.NextAttemptAt.Equal(now.Add(10*time.Second)))

	// Attempt 2 after 10s -> backoff 20s.
	now = now.Add(10 * time.Second)
	_, err = disp.ProcessDue(ctx)
	require.NoError(t, err)
	rows, _, err = st.ListEventWebhookDeliveries(ctx, store.EventWebhookDeliveryFilter{WebhookID: wh.ID, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, store.WebhookDeliveryFailed, rows[0].Status)
	assert.Equal(t, 2, rows[0].Attempts)
	assert.True(t, rows[0].NextAttemptAt.Equal(now.Add(20*time.Second)))

	// Attempt 3 after 20s -> dead letter!
	now = now.Add(20 * time.Second)
	_, err = disp.ProcessDue(ctx)
	require.NoError(t, err)
	rows, _, err = st.ListEventWebhookDeliveries(ctx, store.EventWebhookDeliveryFilter{WebhookID: wh.ID, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, store.WebhookDeliveryDead, rows[0].Status)
	assert.Equal(t, 3, rows[0].Attempts)

	// ClaimDueEventWebhookDeliveries must never claim webhook.test rows.
	testRow := &store.EventWebhookDelivery{
		WebhookID:     wh.ID,
		EventID:       "evt-test-ignore",
		EventType:     EventTest,
		PayloadJSON:   `{"type":"webhook.test"}`,
		Status:        store.WebhookDeliveryPending,
		Attempts:      0,
		NextAttemptAt: now.Add(-time.Hour),
		CreatedAt:     now.Add(-time.Hour),
	}
	require.NoError(t, st.CreateEventWebhookDelivery(ctx, testRow))
	claimedTest, err := st.ClaimDueEventWebhookDeliveries(ctx, now, 2*time.Minute, 10)
	require.NoError(t, err)
	assert.Empty(t, claimedTest, "ClaimDueEventWebhookDeliveries must skip webhook.test deliveries")

	// Pruning after retention removes all terminal rows.
	now = now.Add(8 * 24 * time.Hour)
	pruned, err := disp.PruneDeliveries(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), pruned)

	require.NoError(t, disp.Stop(ctx))
}

func TestDispatcherStopDrainsAfterParentCancel(t *testing.T) {
	st := storetest.Open(t)
	box := openTestBox(t)
	now := time.Date(2026, 12, 23, 17, 30, 0, 0, time.UTC)

	wh := &store.EventWebhook{
		Name:           "drain-hook",
		URL:            "https://hooks.example.com/drain",
		Events:         []string{EventNodeOffline},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(context.Background(), wh, func(id int64) (string, error) {
		return box.EncryptStringV2("drain-secret", store.AADEventWebhookSecret(id))
	}))

	disp, err := NewDispatcher(Config{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	})
	require.NoError(t, err)

	runCtx, cancelRun := context.WithCancel(context.Background())
	disp.Start(runCtx)
	disp.Emit(EventNodeOffline, map[string]any{"node_id": 7})
	// Simulate App.Close(): parent runCtx is canceled before Stop(drainCtx).
	cancelRun()

	drainCtx, cancelDrain := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDrain()
	require.NoError(t, disp.Stop(drainCtx))

	_, total, err := st.ListEventWebhookDeliveries(context.Background(), store.EventWebhookDeliveryFilter{
		WebhookID: wh.ID,
		Limit:     10,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, total, "buffered event must drain into PostgreSQL even after parent runCtx is canceled")
}

func TestDispatcherDeliverTestNotClaimedByProcessDue(t *testing.T) {
	ctx := context.Background()
	st := storetest.Open(t)
	box := openTestBox(t)
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)

	entered := make(chan struct{})
	release := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	wh := &store.EventWebhook{
		Name:           "test-race-hook",
		URL:            target.URL + "/hook",
		Events:         []string{EventNodeOffline},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, wh, func(id int64) (string, error) {
		return box.EncryptStringV2("race-secret", store.AADEventWebhookSecret(id))
	}))

	disp, err := newDispatcher(Config{
		Store:  st,
		Cipher: box,
		Now:    func() time.Time { return now },
	}, testHooks{allowLoopback: true})
	require.NoError(t, err)

	errCh := make(chan error, 1)
	dlvCh := make(chan *store.EventWebhookDelivery, 1)
	go func() {
		dlv, derr := disp.DeliverTest(ctx, wh.ID)
		dlvCh <- dlv
		errCh <- derr
	}()

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("DeliverTest did not reach receiver")
	}

	claimed, err := disp.ProcessDue(ctx)
	require.NoError(t, err)
	assert.Zero(t, claimed, "ProcessDue must never claim an in-flight webhook.test row")

	close(release)
	require.NoError(t, <-errCh)
	dlv := <-dlvCh
	require.NotNil(t, dlv)
	assert.Equal(t, store.WebhookDeliveryDelivered, dlv.Status)
}

func TestDispatcherProcessDueParallelDelivery(t *testing.T) {
	ctx := context.Background()
	st := storetest.Open(t)
	box := openTestBox(t)
	now := time.Date(2026, 12, 23, 18, 10, 0, 0, time.UTC)

	slowEntered := make(chan struct{})
	fastDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(slowEntered)
			// Only unblock once the fast webhook completes in the same batch.
			select {
			case <-fastDone:
			case <-r.Context().Done():
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
		close(fastDone)
	}))
	defer server.Close()

	slowWH := &store.EventWebhook{
		Name:           "slow-hook",
		URL:            server.URL + "/slow",
		Events:         []string{EventNodeOffline},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	fastWH := &store.EventWebhook{
		Name:           "fast-hook",
		URL:            server.URL + "/fast",
		Events:         []string{EventNodeOffline},
		Enabled:        true,
		TimeoutSeconds: 5,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, slowWH, func(id int64) (string, error) {
		return box.EncryptStringV2("slow-secret", store.AADEventWebhookSecret(id))
	}))
	require.NoError(t, st.CreateEventWebhookWithSeal(ctx, fastWH, func(id int64) (string, error) {
		return box.EncryptStringV2("fast-secret", store.AADEventWebhookSecret(id))
	}))

	_, err := st.EnqueueEventWebhookDeliveries(ctx, "evt-parallel", EventNodeOffline, `{"type":"node.offline"}`, now)
	require.NoError(t, err)

	disp, err := newDispatcher(Config{
		Store:       st,
		Cipher:      box,
		Now:         func() time.Time { return now },
		Concurrency: 2,
	}, testHooks{allowLoopback: true})
	require.NoError(t, err)

	procCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	processed, err := disp.ProcessDue(procCtx)
	require.NoError(t, err)
	assert.Equal(t, 2, processed)

	select {
	case <-slowEntered:
	default:
		t.Fatal("slow receiver was not invoked")
	}
	select {
	case <-fastDone:
	default:
		t.Fatal("fast receiver did not complete while slow receiver was blocked")
	}
}

func TestDispatcherStartExitsOnContextCancel(t *testing.T) {
	st := storetest.Open(t)
	box := openTestBox(t)

	disp, err := NewDispatcher(Config{
		Store:  st,
		Cipher: box,
	})
	require.NoError(t, err)

	runCtx, cancelRun := context.WithCancel(context.Background())
	disp.Start(runCtx)

	disp.enqueueMu.RLock()
	done := disp.workerDone
	disp.enqueueMu.RUnlock()
	require.NotNil(t, done)

	cancelRun()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("enqueue worker goroutine leaked after caller canceled ctx without Stop()")
	}
}
