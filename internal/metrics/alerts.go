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

type alertKey struct {
	ruleID int64
	nodeID int64
}

type pendingNotification struct {
	kind  string
	event AlertEvent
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

// AlertEngine evaluates AlertRules against node snapshots with grace windows,
// deduplication, mute suppression, and firing/resolved notifications.
type AlertEngine struct {
	store    AlertStore
	notifier Notifier
	now      func() time.Time

	mu          sync.Mutex
	breachSince map[alertKey]time.Time
}

// NewAlertEngine constructs an AlertEngine backed by store and optional notifier.
func NewAlertEngine(store AlertStore, notifier Notifier, opts ...AlertEngineOption) (*AlertEngine, error) {
	if store == nil {
		return nil, errors.New("alert store is required")
	}
	e := &AlertEngine{
		store:       store,
		notifier:    notifier,
		now:         time.Now,
		breachSince: make(map[alertKey]time.Time),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	return e, nil
}

// Evaluate checks all enabled rules against snapshots, resolves open firing
// events for disabled/deleted rules and absent (disabled/removed) nodes, prunes
// stale breach windows, persists firing/resolved transitions, and delivers
// notifications outside the engine mutex unless muted.
// It returns all events that transitioned during this evaluation pass.
func (e *AlertEngine) Evaluate(ctx context.Context, snapshots []NodeSnapshot) ([]AlertEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	transitions, notifications, errs, fatalErr := e.evaluateLocked(ctx, snapshots)
	if fatalErr != nil {
		return nil, fatalErr
	}

	if e.notifier != nil {
		for _, item := range notifications {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			if err := e.notifier.SendAlert(ctx, item.event); err != nil {
				errs = append(errs, fmt.Errorf("notify %s alert %d: %w", item.kind, item.event.ID, err))
			}
		}
	}

	return transitions, errors.Join(errs...)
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

	rulesByID := make(map[int64]AlertRule, len(rules))
	for _, r := range rules {
		rulesByID[r.ID] = r
	}
	presentNodes := make(map[int64]struct{}, len(snapshots))
	for _, snap := range snapshots {
		presentNodes[snap.NodeID] = struct{}{}
	}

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

	now := e.now().UTC()
	var (
		transitions   []AlertEvent
		notifications []pendingNotification
		errs          []error
	)

	// Auto-resolve any open firing events whose rule was deleted from storage.
	if len(orphanRuleEvents) > 0 {
		sort.Slice(orphanRuleEvents, func(i, j int) bool { return orphanRuleEvents[i].ID < orphanRuleEvents[j].ID })
		for _, active := range orphanRuleEvents {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			resolvedAt := now
			resolvedMsg := formatDeletedRuleResolvedMessage(active)
			if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
				errs = append(errs, fmt.Errorf("resolve deleted rule alert event %d: %w", active.ID, err))
				continue
			}
			var nodeIDCopy *int64
			if active.NodeID != nil {
				nid := *active.NodeID
				nodeIDCopy = &nid
			}
			resolved := AlertEvent{
				ID:         active.ID,
				RuleID:     active.RuleID,
				RuleName:   active.RuleName,
				NodeID:     nodeIDCopy,
				NodeName:   active.NodeName,
				State:      AlertStateResolved,
				Severity:   active.Severity,
				Value:      active.Value,
				Message:    resolvedMsg,
				FiredAt:    active.FiredAt,
				ResolvedAt: &resolvedAt,
			}
			transitions = append(transitions, resolved)
			if e.notifier != nil {
				notifications = append(notifications, pendingNotification{kind: "resolved", event: resolved})
			}
		}
	}

	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if !rule.Enabled {
			e.clearRuleBreachesLocked(rule.ID)
			openEvents := activeByRule[rule.ID]
			if len(openEvents) == 0 {
				continue
			}
			sort.Slice(openEvents, func(i, j int) bool { return openEvents[i].ID < openEvents[j].ID })
			for _, active := range openEvents {
				if err := ctx.Err(); err != nil {
					errs = append(errs, err)
					break
				}
				resolvedAt := now
				resolvedMsg := formatDisabledResolvedMessage(rule, active)
				if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
					errs = append(errs, fmt.Errorf("resolve disabled rule alert event %d: %w", active.ID, err))
					continue
				}
				ruleName := rule.Name
				if ruleName == "" {
					ruleName = active.RuleName
				}
				severity := rule.Severity
				if severity == "" {
					severity = active.Severity
				}
				var nodeIDCopy *int64
				if active.NodeID != nil {
					nid := *active.NodeID
					nodeIDCopy = &nid
					delete(activeByKey, alertKey{ruleID: rule.ID, nodeID: nid})
				}
				resolved := AlertEvent{
					ID:         active.ID,
					RuleID:     rule.ID,
					RuleName:   ruleName,
					NodeID:     nodeIDCopy,
					NodeName:   active.NodeName,
					State:      AlertStateResolved,
					Severity:   severity,
					Value:      active.Value,
					Message:    resolvedMsg,
					FiredAt:    active.FiredAt,
					ResolvedAt: &resolvedAt,
				}
				transitions = append(transitions, resolved)
				if e.notifier != nil && !rule.IsMuted(now) {
					notifications = append(notifications, pendingNotification{kind: "resolved", event: resolved})
				}
			}
			delete(activeByRule, rule.ID)
			continue
		}

		// Auto-resolve open firing events for nodes absent from current enabled targets
		// (e.g. node disabled or deleted).
		if openEvents := activeByRule[rule.ID]; len(openEvents) > 0 {
			var absentEvents []AlertEvent
			for _, active := range openEvents {
				if active.NodeID == nil {
					continue
				}
				if _, present := presentNodes[*active.NodeID]; !present {
					absentEvents = append(absentEvents, active)
				}
			}
			if len(absentEvents) > 0 {
				sort.Slice(absentEvents, func(i, j int) bool { return absentEvents[i].ID < absentEvents[j].ID })
				for _, active := range absentEvents {
					if err := ctx.Err(); err != nil {
						errs = append(errs, err)
						break
					}
					nid := *active.NodeID
					resolvedAt := now
					resolvedMsg := formatAbsentNodeResolvedMessage(rule, active)
					if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, active.Value, resolvedMsg); err != nil {
						errs = append(errs, fmt.Errorf("resolve absent node alert event %d: %w", active.ID, err))
						continue
					}
					ruleName := rule.Name
					if ruleName == "" {
						ruleName = active.RuleName
					}
					severity := rule.Severity
					if severity == "" {
						severity = active.Severity
					}
					key := alertKey{ruleID: rule.ID, nodeID: nid}
					delete(activeByKey, key)
					delete(e.breachSince, key)
					nodeIDCopy := nid
					resolved := AlertEvent{
						ID:         active.ID,
						RuleID:     rule.ID,
						RuleName:   ruleName,
						NodeID:     &nodeIDCopy,
						NodeName:   active.NodeName,
						State:      AlertStateResolved,
						Severity:   severity,
						Value:      active.Value,
						Message:    resolvedMsg,
						FiredAt:    active.FiredAt,
						ResolvedAt: &resolvedAt,
					}
					transitions = append(transitions, resolved)
					if e.notifier != nil && !rule.IsMuted(now) {
						notifications = append(notifications, pendingNotification{kind: "resolved", event: resolved})
					}
				}
			}
		}
		if err := rule.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("rule %d (%s): %w", rule.ID, rule.Name, err))
			continue
		}

		for _, snap := range snapshots {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			val, ok := extractMetricValue(snap, rule.Metric)
			if !ok || math.IsNaN(val) || math.IsInf(val, 0) {
				continue
			}

			breached, err := compareMetric(val, rule.Operator, rule.Threshold)
			if err != nil {
				errs = append(errs, fmt.Errorf("rule %d (%s): %w", rule.ID, rule.Name, err))
				continue
			}

			key := alertKey{ruleID: rule.ID, nodeID: snap.NodeID}
			active, isFiring := activeByKey[key]

			if breached {
				if isFiring {
					// Already firing: deduplicate and do not re-notify.
					continue
				}
				start, tracking := e.breachSince[key]
				if !tracking {
					start = now
					e.breachSince[key] = start
				}
				grace := time.Duration(rule.DurationSec) * time.Second
				if now.Sub(start) < grace {
					continue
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
					errs = append(errs, fmt.Errorf("create alert event for rule %d node %d: %w", rule.ID, snap.NodeID, err))
					continue
				}
				event.ID = id
				delete(e.breachSince, key)
				activeByKey[key] = event
				transitions = append(transitions, event)

				if e.notifier != nil && !rule.IsMuted(now) {
					notifications = append(notifications, pendingNotification{kind: "firing", event: event})
				}
				continue
			}

			// Condition is NOT breaching.
			delete(e.breachSince, key)
			if !isFiring {
				continue
			}

			resolvedAt := now
			resolvedMsg := formatResolvedMessage(rule, snap, val)
			if err := e.store.ResolveAlertEvent(ctx, active.ID, resolvedAt, val, resolvedMsg); err != nil {
				errs = append(errs, fmt.Errorf("resolve alert event %d: %w", active.ID, err))
				continue
			}

			nodeID := snap.NodeID
			resolved := AlertEvent{
				ID:         active.ID,
				RuleID:     rule.ID,
				RuleName:   rule.Name,
				NodeID:     &nodeID,
				NodeName:   snap.NodeName,
				State:      AlertStateResolved,
				Severity:   rule.Severity,
				Value:      val,
				Message:    resolvedMsg,
				FiredAt:    active.FiredAt,
				ResolvedAt: &resolvedAt,
			}
			delete(activeByKey, key)
			transitions = append(transitions, resolved)

			if e.notifier != nil && !rule.IsMuted(now) {
				notifications = append(notifications, pendingNotification{kind: "resolved", event: resolved})
			}
		}
	}

	return transitions, notifications, errs, nil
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
	case MetricNodeDown:
		return boolToFloat(!snap.Reachable), true
	case MetricXrayDown:
		return boolToFloat(!snap.XrayUp), true
	case MetricTransitDown:
		return boolToFloat(!snap.TransitOK), true
	case MetricIPUnhealthy:
		return boolToFloat(!snap.IPHealthy), true
	case MetricCertExpiryDays:
		if snap.CertExpiryDays == nil {
			return 0, false
		}
		return *snap.CertExpiryDays, true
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
