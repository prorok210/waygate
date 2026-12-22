package metrics

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

const (
	defaultNotifyQueueSize = 128
	defaultNotifyTimeout   = 10 * time.Second
)

type alertKey struct {
	ruleID int64
	nodeID int64
}

type pendingNotification struct {
	kind  string
	event AlertEvent
}

type notifyJob struct {
	item  *pendingNotification
	flush chan struct{}
}

// AlertEngineOption configures an AlertEngine.
type AlertEngineOption func(*AlertEngine)

// WithClock overrides the time source used by AlertEngine for deterministic tests.
func WithClock(now func() time.Time) AlertEngineOption {
	return func(e *AlertEngine) {
		if now != nil {
			e.now = now
		}
	}
}

// WithAlertMuteStore configures an explicit AlertMuteStore for flexible mutes.
func WithAlertMuteStore(ms AlertMuteStore) AlertEngineOption {
	return func(e *AlertEngine) {
		e.muteStore = ms
	}
}

// WithNotifyQueueSize overrides the bounded async notification queue capacity.
func WithNotifyQueueSize(size int) AlertEngineOption {
	return func(e *AlertEngine) {
		if size > 0 {
			e.notifyQueueSize = size
		}
	}
}

// WithNotifyTimeout overrides the per-notification SendAlert timeout.
func WithNotifyTimeout(timeout time.Duration) AlertEngineOption {
	return func(e *AlertEngine) {
		if timeout > 0 {
			e.notifyTimeout = timeout
		}
	}
}

// WithOnNotifyError registers an optional callback invoked when async notification
// delivery fails or drops an event due to queue saturation.
func WithOnNotifyError(fn func(error)) AlertEngineOption {
	return func(e *AlertEngine) {
		e.onNotifyError = fn
	}
}

// AlertEngine evaluates AlertRules against node snapshots with grace windows,
// deduplication, mute suppression, and asynchronous firing/resolved notifications.
type AlertEngine struct {
	store           AlertStore
	muteStore       AlertMuteStore
	notifier        Notifier
	now             func() time.Time
	notifyQueueSize int
	notifyTimeout   time.Duration
	onNotifyError   func(error)

	mu          sync.Mutex
	breachSince map[alertKey]time.Time

	notifyMu     sync.RWMutex
	notifyCh     chan notifyJob
	notifyClosed bool
	closingCh    chan struct{}
	closeOnce    sync.Once
	workerCtx    context.Context
	workerCancel context.CancelFunc
	workerDone   chan struct{}
}

// NewAlertEngine constructs an AlertEngine backed by store and optional notifier.
// When notifier is non-nil, notifications are dispatched asynchronously via a bounded
// worker goroutine; callers should call Close(ctx) on shutdown to drain queued alerts.
func NewAlertEngine(store AlertStore, notifier Notifier, opts ...AlertEngineOption) (*AlertEngine, error) {
	if store == nil {
		return nil, errors.New("alert store is required")
	}
	e := &AlertEngine{
		store:           store,
		notifier:        notifier,
		now:             time.Now,
		notifyQueueSize: defaultNotifyQueueSize,
		notifyTimeout:   defaultNotifyTimeout,
		breachSince:     make(map[alertKey]time.Time),
	}
	if ms, ok := store.(AlertMuteStore); ok {
		e.muteStore = ms
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	if e.notifier != nil {
		e.notifyCh = make(chan notifyJob, e.notifyQueueSize)
		e.closingCh = make(chan struct{})
		e.workerCtx, e.workerCancel = context.WithCancel(context.Background())
		e.workerDone = make(chan struct{})
		go e.runNotifyWorker()
	}
	return e, nil
}

func (e *AlertEngine) runNotifyWorker() {
	defer close(e.workerDone)
	for job := range e.notifyCh {
		if job.flush != nil {
			close(job.flush)
			continue
		}
		if job.item == nil {
			continue
		}
		if e.workerCtx.Err() != nil {
			return
		}
		sendCtx, cancel := context.WithTimeout(e.workerCtx, e.notifyTimeout)
		err := e.notifier.SendAlert(sendCtx, job.item.event)
		cancel()
		if err != nil && e.onNotifyError != nil {
			e.onNotifyError(fmt.Errorf("notify %s alert %d: %w", job.item.kind, job.item.event.ID, err))
		}
	}
}

func (e *AlertEngine) enqueueNotifications(notifications []pendingNotification) {
	e.notifyMu.RLock()
	defer e.notifyMu.RUnlock()
	if e.notifyClosed || e.notifyCh == nil {
		return
	}
	for i := range notifications {
		item := notifications[i]
		select {
		case e.notifyCh <- notifyJob{item: &item}:
		default:
			if e.onNotifyError != nil {
				e.onNotifyError(fmt.Errorf("alert notification queue full: dropped %s alert %d", item.kind, item.event.ID))
			}
		}
	}
}

func (e *AlertEngine) enqueueFlush(ctx context.Context, done chan struct{}) bool {
	e.notifyMu.RLock()
	defer e.notifyMu.RUnlock()
	if e.notifyClosed || e.notifyCh == nil {
		return false
	}
	select {
	case e.notifyCh <- notifyJob{flush: done}:
		return true
	case <-e.closingCh:
		return false
	case <-ctx.Done():
		return false
	}
}

// Flush waits until all alert notifications enqueued before this call have finished
// delivery on the background worker, or until ctx is canceled or the engine closes.
func (e *AlertEngine) Flush(ctx context.Context) error {
	if e == nil || e.notifier == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan struct{})
	if !e.enqueueFlush(ctx, done) {
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-e.workerDone:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	select {
	case <-done:
		return nil
	case <-e.workerDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close stops accepting new async alert notifications, drains already-queued events
// cleanly until ctx expires, and cancels any in-flight SendAlert call if ctx expires
// before stopping the worker goroutine. Safe to call multiple times.
func (e *AlertEngine) Close(ctx context.Context) error {
	if e == nil || e.notifier == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	e.closeOnce.Do(func() {
		close(e.closingCh)
		e.notifyMu.Lock()
		e.notifyClosed = true
		close(e.notifyCh)
		e.notifyMu.Unlock()
	})
	select {
	case <-e.workerDone:
		e.workerCancel()
		return nil
	case <-ctx.Done():
		e.workerCancel()
		<-e.workerDone
		return ctx.Err()
	}
}

// Evaluate checks all enabled rules against snapshots, resolves open firing
// events for disabled/deleted rules and absent (disabled/removed) nodes, prunes
// stale breach windows, persists firing/resolved transitions, and enqueues
// notifications to the bounded async worker unless muted.
// It returns all events that transitioned during this evaluation pass.
func (e *AlertEngine) Evaluate(ctx context.Context, snapshots []NodeSnapshot) ([]AlertEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	transitions, notifications, errs, fatalErr := e.evaluateLocked(ctx, snapshots)
	if fatalErr != nil {
		return nil, fatalErr
	}

	if e.notifier != nil && len(notifications) > 0 {
		e.enqueueNotifications(notifications)
	}

	return transitions, errors.Join(errs...)
}

type resolvedIncident struct {
	ruleID int64
	nodeID *int64
}

type evalAccumulator struct {
	transitions   []AlertEvent
	notifications []pendingNotification
	resolved      []resolvedIncident
	errs          []error
}

func (e *AlertEngine) evaluateLocked(ctx context.Context, snapshots []NodeSnapshot) ([]AlertEvent, []pendingNotification, []error, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	rules, err := e.store.ListAlertRules(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list alert rules: %w", err)
	}
	activeList, err := e.store.ListActiveAlertEvents(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list active alert events: %w", err)
	}
	var mutes []AlertMute
	if e.muteStore != nil {
		mutes, err = e.muteStore.ListAlertMutes(ctx)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("list alert mutes: %w", err)
		}
	}

	rulesByID := indexRulesByID(rules)
	presentNodes := indexPresentNodes(snapshots)
	e.pruneStaleBreachesLocked(rulesByID, presentNodes)
	activeByKey, activeByRule, orphanRuleEvents := indexActiveEvents(activeList, rulesByID)

	now := e.now().UTC()
	var acc evalAccumulator

	// Auto-resolve any open firing events whose rule was deleted from storage.
	e.resolveOrphanRuleEventsLocked(ctx, now, orphanRuleEvents, mutes, &acc)

	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			break
		}
		if !rule.Enabled {
			e.resolveDisabledRuleLocked(ctx, now, rule, activeByRule[rule.ID], activeByKey, mutes, &acc)
			delete(activeByRule, rule.ID)
			continue
		}

		// Auto-resolve open firing events for nodes absent from current enabled targets
		// (e.g. node disabled or deleted).
		e.resolveAbsentNodeEventsLocked(ctx, now, rule, activeByRule[rule.ID], presentNodes, activeByKey, mutes, &acc)

		if err := rule.Validate(); err != nil {
			acc.errs = append(acc.errs, fmt.Errorf("rule %d (%s): %w", rule.ID, rule.Name, err))
			continue
		}
		e.evaluateRuleSnapshotsLocked(ctx, now, rule, snapshots, activeByKey, mutes, &acc)
	}

	if e.muteStore != nil && len(acc.resolved) > 0 {
		e.clearResolvedMutesLocked(ctx, acc.resolved, &acc)
	}

	return acc.transitions, acc.notifications, acc.errs, nil
}

func indexRulesByID(rules []AlertRule) map[int64]AlertRule {
	rulesByID := make(map[int64]AlertRule, len(rules))
	for _, r := range rules {
		rulesByID[r.ID] = r
	}
	return rulesByID
}

func indexPresentNodes(snapshots []NodeSnapshot) map[int64]struct{} {
	presentNodes := make(map[int64]struct{}, len(snapshots))
	for _, snap := range snapshots {
		presentNodes[snap.NodeID] = struct{}{}
	}
	return presentNodes
}

func (e *AlertEngine) pruneStaleBreachesLocked(rulesByID map[int64]AlertRule, presentNodes map[int64]struct{}) {
	// Prune stale breach windows for deleted/disabled rules and absent/disabled nodes.
	for k := range e.breachSince {
		rule, exists := rulesByID[k.ruleID]
		if !exists || !rule.Enabled {
			delete(e.breachSince, k)
			continue
		}
		if _, present := presentNodes[k.nodeID]; !present {
			delete(e.breachSince, k)
		}
	}
}

func indexActiveEvents(activeList []AlertEvent, rulesByID map[int64]AlertRule) (map[alertKey]AlertEvent, map[int64][]AlertEvent, []AlertEvent) {
	activeByKey := make(map[alertKey]AlertEvent, len(activeList))
	activeByRule := make(map[int64][]AlertEvent)
	var orphanRuleEvents []AlertEvent
	for _, ev := range activeList {
		if ev.State != AlertStateFiring {
			continue
		}
		if _, exists := rulesByID[ev.RuleID]; !exists {
			orphanRuleEvents = append(orphanRuleEvents, ev)
			continue
		}
		activeByRule[ev.RuleID] = append(activeByRule[ev.RuleID], ev)
		if ev.NodeID == nil {
			continue
		}
		k := alertKey{ruleID: ev.RuleID, nodeID: *ev.NodeID}
		// Keep the earliest/first open firing event if duplicates ever existed in storage.
		if _, exists := activeByKey[k]; !exists {
			activeByKey[k] = ev
		}
	}
	return activeByKey, activeByRule, orphanRuleEvents
}

func (e *AlertEngine) resolveOrphanRuleEventsLocked(ctx context.Context, now time.Time, orphanRuleEvents []AlertEvent, mutes []AlertMute, acc *evalAccumulator) {
	if len(orphanRuleEvents) == 0 {
		return
	}
	sort.Slice(orphanRuleEvents, func(i, j int) bool { return orphanRuleEvents[i].ID < orphanRuleEvents[j].ID })
	for _, active := range orphanRuleEvents {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			return
		}
		resolvedAt := now
		resolvedMsg := formatDeletedRuleResolvedMessage(active)
		if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
			acc.errs = append(acc.errs, fmt.Errorf("resolve deleted rule alert event %d: %w", active.ID, err))
			continue
		}
		nodeIDCopy := cloneInt64Ptr(active.NodeID)
		resolved := buildResolvedEvent(active, active.RuleID, active.RuleName, active.Severity, active.NodeName, nodeIDCopy, active.Value, resolvedMsg, resolvedAt)
		acc.transitions = append(acc.transitions, resolved)
		acc.resolved = append(acc.resolved, resolvedIncident{ruleID: active.RuleID, nodeID: nodeIDCopy})
		if e.notifier != nil && !isNotificationMuted(AlertRule{ID: active.RuleID}, nodeIDCopy, mutes, now) {
			acc.notifications = append(acc.notifications, pendingNotification{kind: "resolved", event: resolved})
		}
	}
}

func (e *AlertEngine) resolveDisabledRuleLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	openEvents []AlertEvent,
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	e.clearRuleBreachesLocked(rule.ID)
	if len(openEvents) == 0 {
		return
	}
	sort.Slice(openEvents, func(i, j int) bool { return openEvents[i].ID < openEvents[j].ID })
	for _, active := range openEvents {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			return
		}
		resolvedAt := now
		resolvedMsg := formatDisabledResolvedMessage(rule, active)
		if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
			acc.errs = append(acc.errs, fmt.Errorf("resolve disabled rule alert event %d: %w", active.ID, err))
			continue
		}
		nodeIDCopy := cloneInt64Ptr(active.NodeID)
		if nodeIDCopy != nil {
			delete(activeByKey, alertKey{ruleID: rule.ID, nodeID: *nodeIDCopy})
		}
		resolved := buildResolvedEvent(
			active,
			rule.ID,
			nonEmpty(rule.Name, active.RuleName),
			nonEmpty(rule.Severity, active.Severity),
			active.NodeName,
			nodeIDCopy,
			active.Value,
			resolvedMsg,
			resolvedAt,
		)
		acc.transitions = append(acc.transitions, resolved)
		acc.resolved = append(acc.resolved, resolvedIncident{ruleID: rule.ID, nodeID: nodeIDCopy})
		if e.notifier != nil && !isNotificationMuted(rule, nodeIDCopy, mutes, now) {
			acc.notifications = append(acc.notifications, pendingNotification{kind: "resolved", event: resolved})
		}
	}
}

func (e *AlertEngine) resolveAbsentNodeEventsLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	openEvents []AlertEvent,
	presentNodes map[int64]struct{},
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	absentEvents := collectAbsentNodeEvents(openEvents, presentNodes)
	if len(absentEvents) == 0 {
		return
	}
	sort.Slice(absentEvents, func(i, j int) bool { return absentEvents[i].ID < absentEvents[j].ID })
	for _, active := range absentEvents {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			return
		}
		nid := *active.NodeID
		resolvedAt := now
		resolvedMsg := formatAbsentNodeResolvedMessage(rule, active)
		if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
			acc.errs = append(acc.errs, fmt.Errorf("resolve absent node alert event %d: %w", active.ID, err))
			continue
		}
		key := alertKey{ruleID: rule.ID, nodeID: nid}
		delete(activeByKey, key)
		delete(e.breachSince, key)
		nodeIDCopy := nid
		resolved := buildResolvedEvent(
			active,
			rule.ID,
			nonEmpty(rule.Name, active.RuleName),
			nonEmpty(rule.Severity, active.Severity),
			active.NodeName,
			&nodeIDCopy,
			active.Value,
			resolvedMsg,
			resolvedAt,
		)
		acc.transitions = append(acc.transitions, resolved)
		acc.resolved = append(acc.resolved, resolvedIncident{ruleID: rule.ID, nodeID: &nodeIDCopy})
		if e.notifier != nil && !isNotificationMuted(rule, &nodeIDCopy, mutes, now) {
			acc.notifications = append(acc.notifications, pendingNotification{kind: "resolved", event: resolved})
		}
	}
}

func collectAbsentNodeEvents(openEvents []AlertEvent, presentNodes map[int64]struct{}) []AlertEvent {
	var absent []AlertEvent
	for _, active := range openEvents {
		if active.NodeID == nil {
			continue
		}
		if _, present := presentNodes[*active.NodeID]; !present {
			absent = append(absent, active)
		}
	}
	return absent
}

func (e *AlertEngine) evaluateRuleSnapshotsLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	snapshots []NodeSnapshot,
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	for _, snap := range snapshots {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			return
		}
		e.evaluateRuleOnSnapshotLocked(ctx, now, rule, snap, activeByKey, mutes, acc)
	}
}

func (e *AlertEngine) evaluateRuleOnSnapshotLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	snap NodeSnapshot,
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	key := alertKey{ruleID: rule.ID, nodeID: snap.NodeID}
	val, ok := extractMetricValue(snap, rule.Metric)
	if !ok || math.IsNaN(val) || math.IsInf(val, 0) {
		if (rule.Metric == MetricXrayDown && snap.CoreUnconfigured) ||
			((rule.Metric == MetricMirrorDown || rule.Metric == MetricMirrorCertExpiryDays) && snap.MirrorsUnconfigured) {
			active, isFiring := activeByKey[key]
			e.handleRecoveryLocked(ctx, now, rule, snap, 0, key, active, isFiring, activeByKey, mutes, acc)
		}
		return
	}

	breached, err := compareMetric(val, rule.Operator, rule.Threshold)
	if err != nil {
		acc.errs = append(acc.errs, fmt.Errorf("rule %d (%s): %w", rule.ID, rule.Name, err))
		return
	}

	active, isFiring := activeByKey[key]
	if breached {
		e.handleBreachLocked(ctx, now, rule, snap, val, key, isFiring, activeByKey, mutes, acc)
		return
	}
	e.handleRecoveryLocked(ctx, now, rule, snap, val, key, active, isFiring, activeByKey, mutes, acc)
}

func (e *AlertEngine) handleBreachLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	snap NodeSnapshot,
	val float64,
	key alertKey,
	isFiring bool,
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	if isFiring {
		// Already firing: deduplicate and do not re-notify.
		return
	}
	start, tracking := e.breachSince[key]
	if !tracking {
		start = now
		e.breachSince[key] = start
	}
	grace := time.Duration(rule.DurationSec) * time.Second
	if now.Sub(start) < grace {
		return
	}

	nodeID := snap.NodeID
	event := AlertEvent{
		RuleID:   rule.ID,
		RuleName: rule.Name,
		NodeID:   &nodeID,
		NodeName: snap.NodeName,
		State:    AlertStateFiring,
		Severity: rule.Severity,
		Value:    val,
		Message:  formatFiringMessage(rule, snap, val),
		FiredAt:  now,
	}
	id, err := e.store.CreateAlertEvent(ctx, event)
	if err != nil {
		acc.errs = append(acc.errs, fmt.Errorf("create alert event for rule %d node %d: %w", rule.ID, snap.NodeID, err))
		return
	}
	event.ID = id
	delete(e.breachSince, key)
	activeByKey[key] = event
	acc.transitions = append(acc.transitions, event)

	if e.notifier != nil && !isNotificationMuted(rule, &nodeID, mutes, now) {
		acc.notifications = append(acc.notifications, pendingNotification{kind: "firing", event: event})
	}
}

func (e *AlertEngine) handleRecoveryLocked(
	ctx context.Context,
	now time.Time,
	rule AlertRule,
	snap NodeSnapshot,
	val float64,
	key alertKey,
	active AlertEvent,
	isFiring bool,
	activeByKey map[alertKey]AlertEvent,
	mutes []AlertMute,
	acc *evalAccumulator,
) {
	delete(e.breachSince, key)
	if !isFiring {
		return
	}

	resolvedAt := now
	resolvedMsg := formatResolvedMessage(rule, snap, val)
	if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, val, resolvedMsg); err != nil {
		acc.errs = append(acc.errs, fmt.Errorf("resolve alert event %d: %w", active.ID, err))
		return
	}

	nodeID := snap.NodeID
	resolved := buildResolvedEvent(active, rule.ID, rule.Name, rule.Severity, snap.NodeName, &nodeID, val, resolvedMsg, resolvedAt)
	delete(activeByKey, key)
	acc.transitions = append(acc.transitions, resolved)
	acc.resolved = append(acc.resolved, resolvedIncident{ruleID: rule.ID, nodeID: &nodeID})

	if e.notifier != nil && !isNotificationMuted(rule, &nodeID, mutes, now) {
		acc.notifications = append(acc.notifications, pendingNotification{kind: "resolved", event: resolved})
	}
}

func isNotificationMuted(rule AlertRule, nodeID *int64, mutes []AlertMute, now time.Time) bool {
	if rule.IsMuted(now) {
		return true
	}
	for _, m := range mutes {
		if m.IsActive(now) && m.Matches(rule.ID, nodeID) {
			return true
		}
	}
	return false
}

type resolvedMuteKey struct {
	ruleID  int64
	hasNode bool
	nodeID  int64
}

func (e *AlertEngine) clearResolvedMutesLocked(ctx context.Context, resolved []resolvedIncident, acc *evalAccumulator) {
	seen := make(map[resolvedMuteKey]struct{}, len(resolved))
	for _, item := range resolved {
		if err := ctx.Err(); err != nil {
			acc.errs = append(acc.errs, err)
			return
		}
		if item.ruleID <= 0 {
			continue
		}
		var k resolvedMuteKey
		k.ruleID = item.ruleID
		if item.nodeID != nil {
			k.hasNode = true
			k.nodeID = *item.nodeID
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		if err := e.muteStore.ClearUntilResolvedMutes(ctx, item.ruleID, item.nodeID); err != nil {
			acc.errs = append(acc.errs, fmt.Errorf("clear until_resolved mutes for rule %d: %w", item.ruleID, err))
		}
	}
}

func buildResolvedEvent(
	active AlertEvent,
	ruleID int64,
	ruleName, severity, nodeName string,
	nodeID *int64,
	value float64,
	message string,
	resolvedAt time.Time,
) AlertEvent {
	ts := resolvedAt
	return AlertEvent{
		ID:         active.ID,
		RuleID:     ruleID,
		RuleName:   ruleName,
		NodeID:     nodeID,
		NodeName:   nodeName,
		State:      AlertStateResolved,
		Severity:   severity,
		Value:      value,
		Message:    message,
		FiredAt:    active.FiredAt,
		ResolvedAt: &ts,
	}
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func nonEmpty(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func (e *AlertEngine) clearRuleBreachesLocked(ruleID int64) {
	for k := range e.breachSince {
		if k.ruleID == ruleID {
			delete(e.breachSince, k)
		}
	}
}

func extractMetricValue(snap NodeSnapshot, metric string) (float64, bool) {
	switch metric {
	case MetricCPUPct:
		return snap.CPUPct, true
	case MetricMemUsedPct:
		return snap.MemUsedPct(), true
	case MetricNetRxBps:
		return float64(snap.NetRxBps), true
	case MetricNetTxBps:
		return float64(snap.NetTxBps), true
	case MetricDiskUsedPct:
		return snap.DiskUsedPct, true
	case MetricLoad1:
		return snap.Load1, true
	default:
		return extractStatusMetricValue(snap, metric)
	}
}

func extractStatusMetricValue(snap NodeSnapshot, metric string) (float64, bool) {
	switch metric {
	case MetricNodeDown:
		return boolToFloat(!snap.Reachable), true
	case MetricXrayDown:
		if snap.CoreUnconfigured {
			return 0, false
		}
		return boolToFloat(!snap.XrayUp), true
	case MetricTransitDown:
		return boolToFloat(!snap.TransitOK), true
	case MetricTransitDegraded:
		return boolToFloat(snap.TransitDegraded), true
	case MetricIPUnhealthy:
		return boolToFloat(!snap.IPHealthy), true
	case MetricCertExpiryDays:
		if snap.CertExpiryDays == nil {
			return 0, false
		}
		return *snap.CertExpiryDays, true
	case MetricMirrorDown:
		if snap.MirrorDown == nil {
			return 0, false
		}
		return boolToFloat(*snap.MirrorDown), true
	case MetricMirrorCertExpiryDays:
		if snap.MirrorCertExpiryDays == nil {
			return 0, false
		}
		return *snap.MirrorCertExpiryDays, true
	default:
		return 0, false
	}
}

func compareMetric(value float64, op string, threshold float64) (bool, error) {
	switch op {
	case OpGT:
		return value > threshold, nil
	case OpGTE:
		return value >= threshold, nil
	case OpLT:
		return value < threshold, nil
	case OpLTE:
		return value <= threshold, nil
	case OpEQ:
		return value == threshold, nil
	default:
		return false, fmt.Errorf("unsupported operator %q", op)
	}
}

func boolToFloat(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

func formatFiringMessage(rule AlertRule, snap NodeSnapshot, val float64) string {
	node := snap.NodeName
	if node == "" {
		node = fmt.Sprintf("node-%d", snap.NodeID)
	}
	return fmt.Sprintf("%s on %s: %s=%.2f %s %.2f", rule.Name, node, rule.Metric, val, rule.Operator, rule.Threshold)
}

func formatResolvedMessage(rule AlertRule, snap NodeSnapshot, val float64) string {
	node := snap.NodeName
	if node == "" {
		node = fmt.Sprintf("node-%d", snap.NodeID)
	}
	return fmt.Sprintf("%s on %s recovered: %s=%.2f (threshold %s %.2f)", rule.Name, node, rule.Metric, val, rule.Operator, rule.Threshold)
}

func formatDisabledResolvedMessage(rule AlertRule, ev AlertEvent) string {
	name := rule.Name
	if name == "" {
		name = ev.RuleName
	}
	node := ev.NodeName
	if node == "" && ev.NodeID != nil {
		node = fmt.Sprintf("node-%d", *ev.NodeID)
	}
	if node != "" {
		return fmt.Sprintf("%s on %s resolved: rule disabled", name, node)
	}
	return fmt.Sprintf("%s resolved: rule disabled", name)
}

func formatAbsentNodeResolvedMessage(rule AlertRule, ev AlertEvent) string {
	name := rule.Name
	if name == "" {
		name = ev.RuleName
	}
	node := ev.NodeName
	if node == "" && ev.NodeID != nil {
		node = fmt.Sprintf("node-%d", *ev.NodeID)
	}
	if node != "" {
		return fmt.Sprintf("%s on %s resolved: node disabled or removed", name, node)
	}
	return fmt.Sprintf("%s resolved: node disabled or removed", name)
}

func formatDeletedRuleResolvedMessage(ev AlertEvent) string {
	name := ev.RuleName
	if name == "" {
		name = fmt.Sprintf("rule-%d", ev.RuleID)
	}
	node := ev.NodeName
	if node == "" && ev.NodeID != nil {
		node = fmt.Sprintf("node-%d", *ev.NodeID)
	}
	if node != "" {
		return fmt.Sprintf("%s on %s resolved: rule deleted", name, node)
	}
	return fmt.Sprintf("%s resolved: rule deleted", name)
}
