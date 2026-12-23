package webhooks

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/redact"
	"github.com/prorok210/waygate/internal/store"
)

// Default delivery worker parameters.
const (
	DefaultMaxAttempts      = 5
	DefaultBaseBackoff      = 15 * time.Second
	DefaultMaxBackoff       = time.Hour
	DefaultRetention        = 30 * 24 * time.Hour
	DefaultPollInterval     = 2 * time.Second
	DefaultPruneInterval    = time.Hour
	DefaultClaimLease       = 2 * time.Minute
	DefaultBatchSize        = 25
	DefaultConcurrency      = 4
	DefaultQueueSize        = 256
	DefaultMaxResponseBytes = 64 << 10 // 64 KiB
	DefaultTimeoutSeconds   = 10
	MaxTimeoutSeconds       = 30
	maxErrorMessageRunes    = 512

	userAgentValue = "waygate-webhook"
)

type enqueueJob struct {
	eventID   string
	eventType string
	payload   string
	createdAt time.Time
	flush     chan struct{}
}

// Config configures the outbound event webhook Dispatcher.
type Config struct {
	Store            *store.Store
	Cipher           *crypto.Box
	Logger           *slog.Logger
	Now              func() time.Time
	MaxAttempts      int
	BaseBackoff      time.Duration
	MaxBackoff       time.Duration
	Retention        time.Duration
	PollInterval     time.Duration
	PruneInterval    time.Duration
	ClaimLease       time.Duration
	BatchSize        int
	Concurrency      int
	QueueSize        int
	MaxResponseBytes int64
}

type testHooks struct {
	allowLoopback bool
	lookup        lookupNetIPFunc
	randFloat     func() float64
}

// Dispatcher persists subscribed domain events asynchronously and delivers them
// via a leader-gated worker with HMAC-SHA256 signing, SSRF protection, exponential
// backoff with jitter, dead-letter capping, and bounded retention pruning.
type Dispatcher struct {
	store            *store.Store
	cipher           *crypto.Box
	logger           *slog.Logger
	now              func() time.Time
	maxAttempts      int
	baseBackoff      time.Duration
	maxBackoff       time.Duration
	retention        time.Duration
	pollInterval     time.Duration
	pruneInterval    time.Duration
	claimLease       time.Duration
	batchSize        int
	concurrency      int
	maxResponseBytes int64

	allowLoopback bool
	lookup        lookupNetIPFunc
	randFloat     func() float64

	clientMu sync.Mutex
	clients  map[int]*http.Client

	enqueueMu     sync.RWMutex
	enqueueCh     chan enqueueJob
	enqueueClosed bool
	workerRunning bool
	closingCh     chan struct{}
	workerCtx     context.Context
	workerCancel  context.CancelFunc
	workerDone    chan struct{}
	closeOnce     sync.Once
}

// NewDispatcher constructs a Dispatcher backed by PostgreSQL and the AES-256-GCM Box.
func NewDispatcher(cfg Config) (*Dispatcher, error) {
	return newDispatcher(cfg, testHooks{})
}

func newDispatcher(cfg Config, hooks testHooks) (*Dispatcher, error) {
	if cfg.Store == nil {
		return nil, errors.New("webhooks: store is required")
	}
	if cfg.Cipher == nil {
		return nil, errors.New("webhooks: cipher is required")
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	randFn := hooks.randFloat
	if randFn == nil {
		randFn = cryptoRandFloat64
	}
	d := &Dispatcher{
		store:            cfg.Store,
		cipher:           cfg.Cipher,
		logger:           logger,
		now:              nowFn,
		maxAttempts:      defaultInt(cfg.MaxAttempts, DefaultMaxAttempts),
		baseBackoff:      defaultDuration(cfg.BaseBackoff, DefaultBaseBackoff),
		maxBackoff:       defaultDuration(cfg.MaxBackoff, DefaultMaxBackoff),
		retention:        defaultDuration(cfg.Retention, DefaultRetention),
		pollInterval:     defaultDuration(cfg.PollInterval, DefaultPollInterval),
		pruneInterval:    defaultDuration(cfg.PruneInterval, DefaultPruneInterval),
		claimLease:       defaultDuration(cfg.ClaimLease, DefaultClaimLease),
		batchSize:        defaultInt(cfg.BatchSize, DefaultBatchSize),
		concurrency:      defaultInt(cfg.Concurrency, DefaultConcurrency),
		maxResponseBytes: defaultInt64(cfg.MaxResponseBytes, DefaultMaxResponseBytes),
		allowLoopback:    hooks.allowLoopback,
		lookup:           hooks.lookup,
		randFloat:        randFn,
		clients:          make(map[int]*http.Client),
		enqueueCh:        make(chan enqueueJob, defaultInt(cfg.QueueSize, DefaultQueueSize)),
		closingCh:        make(chan struct{}),
	}
	return d, nil
}

// Start launches the non-blocking background enqueue worker tied to ctx.
// Call Stop on shutdown to drain queued events cleanly.
func (d *Dispatcher) Start(ctx context.Context) {
	if d == nil {
		return
	}
	d.enqueueMu.Lock()
	defer d.enqueueMu.Unlock()
	if d.workerRunning || d.enqueueClosed {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	d.workerCtx, d.workerCancel = context.WithCancel(context.WithoutCancel(ctx))
	d.workerDone = make(chan struct{})
	d.workerRunning = true
	go d.runEnqueueWorker(ctx)
}

// Stop closes the enqueue queue, drains pending items up to ctx deadline, and closes idle connections.
func (d *Dispatcher) Stop(ctx context.Context) error {
	if d == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	d.closeOnce.Do(func() {
		close(d.closingCh)
		d.enqueueMu.Lock()
		d.enqueueClosed = true
		close(d.enqueueCh)
		d.enqueueMu.Unlock()
	})
	d.enqueueMu.RLock()
	running := d.workerRunning
	done := d.workerDone
	cancel := d.workerCancel
	d.enqueueMu.RUnlock()

	var err error
	if running && done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			if cancel != nil {
				cancel()
			}
			<-done
			err = ctx.Err()
		}
	}
	d.CloseIdleConnections()
	return err
}

// CloseIdleConnections releases idle HTTP connections across cached per-timeout clients.
func (d *Dispatcher) CloseIdleConnections() {
	if d == nil {
		return
	}
	d.clientMu.Lock()
	defer d.clientMu.Unlock()
	for _, c := range d.clients {
		c.CloseIdleConnections()
	}
}

// Emit enqueues a domain event asynchronously without blocking the caller.
// If the bounded queue is full or the dispatcher is stopped, the event is dropped and logged.
func (d *Dispatcher) Emit(eventType string, data any) {
	if d == nil || !IsValidEventType(eventType) {
		return
	}
	now := d.now().UTC()
	eventID, err := NewEventID()
	if err != nil {
		d.logger.Warn("webhook event id generation failed", "event_type", eventType, "error", err.Error())
		return
	}
	envelope := EventEnvelope{
		ID:        eventID,
		Type:      eventType,
		Timestamp: now,
		Data:      data,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		d.logger.Warn("webhook event marshal failed", "event_type", eventType, "error", err.Error())
		return
	}

	d.enqueueMu.RLock()
	defer d.enqueueMu.RUnlock()
	if d.enqueueClosed {
		return
	}
	select {
	case d.enqueueCh <- enqueueJob{
		eventID:   eventID,
		eventType: eventType,
		payload:   string(raw),
		createdAt: now,
	}:
	default:
		d.logger.Warn("webhook enqueue queue full; dropping event", "event_type", eventType, "event_id", eventID)
	}
}

// Flush waits until all events emitted prior to this call have been persisted by the enqueue worker.
func (d *Dispatcher) Flush(ctx context.Context) error {
	if d == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan struct{})
	d.enqueueMu.RLock()
	if d.enqueueClosed || !d.workerRunning {
		d.enqueueMu.RUnlock()
		return nil
	}
	workerDone := d.workerDone
	select {
	case d.enqueueCh <- enqueueJob{flush: done}:
		d.enqueueMu.RUnlock()
	case <-d.closingCh:
		d.enqueueMu.RUnlock()
		return nil
	case <-ctx.Done():
		d.enqueueMu.RUnlock()
		return ctx.Err()
	}
	select {
	case <-done:
		return nil
	case <-workerDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Dispatcher) runEnqueueWorker(parentCtx context.Context) {
	defer func() {
		d.workerCancel()
		close(d.workerDone)
	}()
	for {
		select {
		case job, ok := <-d.enqueueCh:
			if !ok {
				return
			}
			d.handleEnqueueJob(job)
		case <-parentCtx.Done():
			// Drain already-buffered jobs using workerCtx (kept alive until Stop's
			// deadline expires) so shutdown drains cleanly, then exit without leaking.
			d.drainRemainingEnqueueJobs()
			return
		}
	}
}

func (d *Dispatcher) drainRemainingEnqueueJobs() {
	for {
		select {
		case job, ok := <-d.enqueueCh:
			if !ok {
				return
			}
			d.handleEnqueueJob(job)
		default:
			return
		}
	}
}

func (d *Dispatcher) handleEnqueueJob(job enqueueJob) {
	if job.flush != nil {
		close(job.flush)
		return
	}
	if d.workerCtx.Err() != nil {
		return
	}
	enqCtx, cancel := context.WithTimeout(d.workerCtx, 5*time.Second)
	_, err := d.store.EnqueueEventWebhookDeliveries(enqCtx, job.eventID, job.eventType, job.payload, job.createdAt)
	cancel()
	if err != nil && d.workerCtx.Err() == nil {
		d.logger.Warn("webhook enqueue persist failed",
			"event_type", job.eventType,
			"event_id", job.eventID,
			"error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes),
		)
	}
}

// RunDeliveryLoop executes due delivery processing and periodic retention pruning
// until ctx is canceled. Invoke strictly inside the leader-elected loop in waygated.
func (d *Dispatcher) RunDeliveryLoop(ctx context.Context) {
	if d == nil {
		return
	}
	if _, err := d.ProcessDue(ctx); err != nil && ctx.Err() == nil {
		d.logger.Warn("webhook delivery batch failed", "error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes))
	}
	if _, err := d.PruneDeliveries(ctx); err != nil && ctx.Err() == nil {
		d.logger.Warn("webhook delivery prune failed", "error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes))
	}

	pollTicker := time.NewTicker(d.pollInterval)
	defer pollTicker.Stop()
	pruneTicker := time.NewTicker(d.pruneInterval)
	defer pruneTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-pollTicker.C:
			if _, err := d.ProcessDue(ctx); err != nil && ctx.Err() == nil {
				d.logger.Warn("webhook delivery batch failed", "error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes))
			}
		case <-pruneTicker.C:
			if _, err := d.PruneDeliveries(ctx); err != nil && ctx.Err() == nil {
				d.logger.Warn("webhook delivery prune failed", "error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes))
			}
		}
	}
}

// ProcessDue claims and delivers one bounded batch of pending/failed webhook deliveries
// using a bounded worker pool so slow receivers do not head-of-line block healthy targets.
func (d *Dispatcher) ProcessDue(ctx context.Context) (int, error) {
	now := d.now().UTC()
	claimed, err := d.store.ClaimDueEventWebhookDeliveries(ctx, now, d.claimLease, d.batchSize)
	if err != nil {
		return 0, err
	}
	if len(claimed) == 0 {
		return 0, nil
	}
	workers := min(d.concurrency, len(claimed))
	jobs := make(chan store.ClaimedEventWebhookDelivery, len(claimed))
	for _, item := range claimed {
		jobs <- item
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		warnOnce sync.Once
	)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				if ctx.Err() != nil {
					return
				}
				if d.claimLease > 0 && d.now().UTC().Sub(now) >= d.claimLease/2 {
					warnOnce.Do(func() {
						d.logger.Warn("webhook delivery batch stopped early to stay within claim lease",
							"claimed", len(claimed),
							"lease", d.claimLease.String(),
						)
					})
					return
				}
				d.deliverClaimed(ctx, item)
			}
		}()
	}
	wg.Wait()
	return len(claimed), ctx.Err()
}

// PruneDeliveries deletes terminal deliveries older than the configured retention period.
func (d *Dispatcher) PruneDeliveries(ctx context.Context) (int64, error) {
	cutoff := d.now().UTC().Add(-d.retention)
	return d.store.PruneEventWebhookDeliveries(ctx, cutoff)
}

// DeliverTest sends an immediate one-shot signed webhook.test event, records the delivery
// row (marking failures as dead so test pings do not retry-storm), and returns the final row.
func (d *Dispatcher) DeliverTest(ctx context.Context, webhookID int64) (*store.EventWebhookDelivery, error) {
	wh, err := d.store.GetEventWebhookByID(ctx, webhookID)
	if err != nil {
		return nil, err
	}
	now := d.now().UTC()
	eventID, err := NewEventID()
	if err != nil {
		return nil, err
	}
	envelope := EventEnvelope{
		ID:        eventID,
		Type:      EventTest,
		Timestamp: now,
		Data: map[string]any{
			"webhook_id":   wh.ID,
			"webhook_name": wh.Name,
			"message":      "Waygate outbound event webhook test delivery.",
		},
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("webhooks: marshal test payload: %w", err)
	}
	delivery := &store.EventWebhookDelivery{
		WebhookID:     wh.ID,
		EventID:       eventID,
		EventType:     EventTest,
		PayloadJSON:   string(raw),
		Status:        store.WebhookDeliveryPending,
		Attempts:      1,
		NextAttemptAt: now.Add(d.claimLease),
		CreatedAt:     now,
	}
	if err := d.store.CreateEventWebhookDelivery(ctx, delivery); err != nil {
		return nil, err
	}

	httpStatus, errMsg := d.attemptHTTP(ctx, *wh, delivery.EventID, delivery.EventType, raw, now)
	attemptedAt := d.now().UTC()
	status := store.WebhookDeliveryDelivered
	var deliveredAt *time.Time
	if errMsg != "" {
		status = store.WebhookDeliveryDead
	} else {
		deliveredAt = &attemptedAt
	}
	recCtx, recCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer recCancel()
	if recErr := d.store.RecordEventWebhookDeliveryResult(
		recCtx, delivery.ID, wh.ID,
		status, 1, attemptedAt, httpStatus, errMsg, deliveredAt, attemptedAt,
	); recErr != nil {
		return nil, recErr
	}
	delivery.Status = status
	delivery.HTTPStatus = httpStatus
	delivery.ErrorMessage = errMsg
	delivery.DeliveredAt = deliveredAt
	return delivery, nil
}

func (d *Dispatcher) recordDeliveryResult(
	ctx context.Context,
	deliveryID, webhookID int64,
	status string,
	attempts int,
	nextAttemptAt time.Time,
	httpStatus *int,
	errorMessage string,
	deliveredAt *time.Time,
	attemptedAt time.Time,
) {
	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := d.store.RecordEventWebhookDeliveryResult(
		recCtx, deliveryID, webhookID,
		status, attempts, nextAttemptAt, httpStatus, errorMessage, deliveredAt, attemptedAt,
	); err != nil {
		d.logger.Warn("webhook delivery result persist failed",
			"delivery_id", deliveryID,
			"webhook_id", webhookID,
			"status", status,
			"error", redact.MaskDiagnostic(err.Error(), redact.DefaultMaxRunes),
		)
	}
}

func (d *Dispatcher) deliverClaimed(ctx context.Context, item store.ClaimedEventWebhookDelivery) {
	now := d.now().UTC()
	dlv := item.Delivery
	wh := item.Webhook
	if !wh.Enabled {
		d.recordDeliveryResult(ctx, dlv.ID, wh.ID, store.WebhookDeliveryDead, dlv.Attempts, now, nil, "webhook disabled", nil, now)
		return
	}

	httpStatus, errMsg := d.attemptHTTP(ctx, wh, dlv.EventID, dlv.EventType, []byte(dlv.PayloadJSON), now)
	attemptedAt := d.now().UTC()
	if errMsg == "" {
		d.recordDeliveryResult(ctx, dlv.ID, wh.ID, store.WebhookDeliveryDelivered, dlv.Attempts, attemptedAt, httpStatus, "", &attemptedAt, attemptedAt)
		return
	}

	status := store.WebhookDeliveryFailed
	nextAttempt := attemptedAt.Add(d.backoffForAttempt(dlv.Attempts))
	if dlv.Attempts >= d.maxAttempts {
		status = store.WebhookDeliveryDead
		nextAttempt = attemptedAt
	}
	d.recordDeliveryResult(ctx, dlv.ID, wh.ID, status, dlv.Attempts, nextAttempt, httpStatus, errMsg, nil, attemptedAt)
}

func (d *Dispatcher) attemptHTTP(
	ctx context.Context,
	wh store.EventWebhook,
	eventID, eventType string,
	rawBody []byte,
	ts time.Time,
) (*int, string) {
	targetURL, err := validateTargetURL(wh.URL, d.allowLoopback)
	if err != nil {
		return nil, sanitizeErrorMessage(err.Error(), "")
	}
	if strings.TrimSpace(wh.SecretEnc) == "" {
		return nil, "signing secret is not configured"
	}
	secret, err := d.cipher.DecryptStringV2(wh.SecretEnc, store.AADEventWebhookSecret(wh.ID))
	if err != nil {
		return nil, "failed to decrypt signing secret"
	}

	timeoutSec := wh.TimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = DefaultTimeoutSeconds
	}
	if timeoutSec > MaxTimeoutSeconds {
		timeoutSec = MaxTimeoutSeconds
	}
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(rawBody))
	if err != nil {
		return nil, sanitizeErrorMessage("failed to build webhook request", secret)
	}
	unixTS := ts.Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgentValue)
	req.Header.Set("X-Waygate-Event", eventType)
	req.Header.Set("X-Waygate-Delivery", eventID)
	req.Header.Set("X-Waygate-Timestamp", strconv.FormatInt(unixTS, 10))
	req.Header.Set("X-Waygate-Signature-256", SignPayload(secret, unixTS, rawBody))

	resp, err := d.clientForTimeout(timeoutSec).Do(req)
	if err != nil {
		return nil, sanitizeTransportError(err, secret)
	}
	defer func() {
		// Drain response strictly bounded to avoid memory exhaustion from hostile receivers.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, d.maxResponseBytes))
		_ = resp.Body.Close()
	}()

	statusCode := resp.StatusCode
	if statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices {
		return &statusCode, ""
	}
	return &statusCode, fmt.Sprintf("unexpected HTTP status %d", statusCode)
}

func (d *Dispatcher) clientForTimeout(timeoutSec int) *http.Client {
	d.clientMu.Lock()
	defer d.clientMu.Unlock()
	if c, ok := d.clients[timeoutSec]; ok {
		return c
	}
	c := newHardenedClient(time.Duration(timeoutSec)*time.Second, d.allowLoopback, d.lookup)
	d.clients[timeoutSec] = c
	return c
}

func (d *Dispatcher) backoffForAttempt(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := d.baseBackoff
	for i := 1; i < attempt; i++ {
		if delay >= d.maxBackoff {
			delay = d.maxBackoff
			break
		}
		if delay > d.maxBackoff/2 {
			delay = d.maxBackoff
			break
		}
		delay *= 2
	}
	r := d.randFloat()
	if r < 0 {
		r = 0
	} else if r > 1 {
		r = 1
	}
	// Apply +/-25% jitter capped at maxBackoff.
	jittered := time.Duration(float64(delay) * (0.75 + 0.5*r))
	if jittered > d.maxBackoff {
		return d.maxBackoff
	}
	if jittered < time.Millisecond {
		return time.Millisecond
	}
	return jittered
}

func sanitizeTransportError(err error, secret string) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return sanitizeErrorMessage(urlErr.Err.Error(), secret)
	}
	return sanitizeErrorMessage(err.Error(), secret)
}

func sanitizeErrorMessage(raw, secret string) string {
	msg := raw
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
	}
	msg = redact.MaskDiagnostic(msg, maxErrorMessageRunes)
	if strings.TrimSpace(msg) == "" {
		return "delivery failed"
	}
	return msg
}

func cryptoRandFloat64() float64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0.5
	}
	v := binary.BigEndian.Uint64(b[:]) >> 11 // 53 bits of precision
	return float64(v) / (1 << 53)
}

func defaultInt(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return v
}

func defaultInt64(v, fallback int64) int64 {
	if v <= 0 {
		return fallback
	}
	return v
}

func defaultDuration(v, fallback time.Duration) time.Duration {
	if v <= 0 {
		return fallback
	}
	return v
}
