package main

import (
	"context"
	"time"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/server"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/webhooks"
)

type trackedNodeStatus struct {
	enabled         bool
	reachable       bool
	xrayUp          bool
	lastXrayVersion string
	lastError       string
}

func (a *App) handleSyncerNodeStatus(_ context.Context, u clustersync.NodeStatusUpdate) {
	if a == nil || a.sseHub == nil {
		return
	}
	sanitizedErr := server.SanitizeSSEText(u.LastError, 256)
	a.nodeStatusMu.Lock()
	if a.nodeStatusState == nil {
		a.nodeStatusState = make(map[int64]trackedNodeStatus)
	}
	prev, seen := a.nodeStatusState[u.NodeID]
	reachable := u.XrayUp
	if seen {
		reachable = prev.reachable
	}
	a.nodeStatusState[u.NodeID] = trackedNodeStatus{
		enabled:         u.Enabled,
		reachable:       reachable,
		xrayUp:          u.XrayUp,
		lastXrayVersion: u.LastXrayVersion,
		lastError:       sanitizedErr,
	}
	a.nodeStatusMu.Unlock()

	if a.sseHub == nil || a.sseHub.ClientCount() == 0 {
		return
	}
	a.sseHub.PublishNodeStatus(server.SSENodeStatusEvent{
		TS:              a.clock().UTC().Unix(),
		Action:          "updated",
		NodeID:          u.NodeID,
		Name:            u.Name,
		Enabled:         u.Enabled,
		XrayUp:          u.XrayUp,
		LastSeenAt:      cloneTimePtr(u.LastSeenAt),
		LastXrayVersion: u.LastXrayVersion,
		LastError:       sanitizedErr,
	})
}

func (a *App) handleCollectorCycle(ctx context.Context, ts int64, snapshots []metrics.NodeSnapshot, alertTransitions []metrics.AlertEvent) {
	if a == nil {
		return
	}
	if a.connectedIPs != nil {
		a.connectedIPs.UpdateFromSnapshots(snapshots, ts)
	}
	a.recordObservedIPHistory(ctx, snapshots, ts)
	if a.store == nil {
		return
	}
	nodes, err := a.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return
	}

	snapByID := make(map[int64]metrics.NodeSnapshot, len(snapshots))
	for _, snap := range snapshots {
		snapByID[snap.NodeID] = snap
	}

	statusEvents := a.collectNodeStatusTransitions(ts, nodes, snapByID)
	a.emitAlertTransitionWebhooks(alertTransitions)
	if a.sseHub == nil || a.sseHub.ClientCount() == 0 {
		return
	}
	for _, ev := range statusEvents {
		a.sseHub.PublishNodeStatus(ev)
	}

	activeAlertsCount := 0
	if firing, fErr := a.store.ListAlertEventsFiltered(ctx, metrics.AlertStateFiring, store.AlertSourceRule, 1000); fErr == nil {
		activeAlertsCount = len(firing)
	}

	nodesDTO := a.buildSSEMetricNodes(ctx, nodes, snapByID)
	a.sseHub.PublishMetricTick(server.SSEMetricTickEvent{
		TS:                ts,
		ActiveAlertsCount: activeAlertsCount,
		Nodes:             nodesDTO,
	})

	for _, tr := range alertTransitions {
		a.sseHub.PublishAlertTransition(server.SSEAlertTransitionEvent{
			TS:                ts,
			ActiveAlertsCount: activeAlertsCount,
			Event:             metricsAlertEventToDTO(tr),
		})
	}
}

func (a *App) collectNodeStatusTransitions(ts int64, nodes []store.Node, snapByID map[int64]metrics.NodeSnapshot) []server.SSENodeStatusEvent {
	a.nodeStatusMu.Lock()
	defer a.nodeStatusMu.Unlock()

	if a.nodeStatusState == nil {
		a.nodeStatusState = make(map[int64]trackedNodeStatus)
	}
	present := make(map[int64]struct{}, len(nodes))
	var events []server.SSENodeStatusEvent

	for _, n := range nodes {
		present[n.ID] = struct{}{}
		cur, lastSeen := computeTrackedNodeStatus(n, snapByID)
		if prev, seen := a.nodeStatusState[n.ID]; seen && prev != cur {
			if prev.reachable != cur.reachable && a.webhookDisp != nil {
				evType := webhooks.EventNodeOffline
				if cur.reachable {
					evType = webhooks.EventNodeOnline
				}
				a.webhookDisp.Emit(evType, map[string]any{
					"node_id":    n.ID,
					"node_name":  n.Name,
					"enabled":    n.Enabled,
					"xray_up":    cur.xrayUp,
					"last_error": cur.lastError,
				})
			}
			events = append(events, server.SSENodeStatusEvent{
				TS:              ts,
				Action:          "updated",
				NodeID:          n.ID,
				Name:            n.Name,
				Enabled:         n.Enabled,
				XrayUp:          cur.xrayUp,
				LastSeenAt:      lastSeen,
				LastXrayVersion: n.LastXrayVersion,
				LastError:       cur.lastError,
			})
		}
		a.nodeStatusState[n.ID] = cur
	}

	for id := range a.nodeStatusState {
		if _, ok := present[id]; !ok {
			delete(a.nodeStatusState, id)
		}
	}
	return events
}

func (a *App) emitAlertTransitionWebhooks(alertTransitions []metrics.AlertEvent) {
	if a == nil || a.webhookDisp == nil || len(alertTransitions) == 0 {
		return
	}
	for _, tr := range alertTransitions {
		evType := webhooks.EventAlertFired
		if tr.State == metrics.AlertStateResolved {
			evType = webhooks.EventAlertResolved
		}
		payload := map[string]any{
			"alert_id":  tr.ID,
			"rule_id":   tr.RuleID,
			"rule_name": tr.RuleName,
			"node_name": tr.NodeName,
			"severity":  tr.Severity,
			"state":     tr.State,
			"value":     server.FiniteOrZero(tr.Value),
			"message":   server.SanitizeSSEText(tr.Message, 512),
			"fired_at":  tr.FiredAt,
		}
		if tr.NodeID != nil {
			payload["node_id"] = *tr.NodeID
		}
		if tr.ResolvedAt != nil {
			payload["resolved_at"] = *tr.ResolvedAt
		}
		a.webhookDisp.Emit(evType, payload)
	}
}

func computeTrackedNodeStatus(n store.Node, snapByID map[int64]metrics.NodeSnapshot) (trackedNodeStatus, *time.Time) {
	lastSeen := cloneTimePtr(n.LastSeenAt)
	lastErr := server.SanitizeSSEText(n.LastError, 256)
	snap, hasSnap := snapByID[n.ID]
	if !hasSnap {
		return trackedNodeStatus{
			enabled:         n.Enabled,
			reachable:       false,
			xrayUp:          false,
			lastXrayVersion: n.LastXrayVersion,
			lastError:       lastErr,
		}, lastSeen
	}
	if !snap.Reachable && lastErr == "" {
		lastErr = server.SanitizeSSEText(snap.Error, 256)
	}
	if snap.Reachable && lastSeen == nil && snap.Timestamp > 0 {
		t := time.Unix(snap.Timestamp, 0).UTC()
		lastSeen = &t
	}
	return trackedNodeStatus{
		enabled:         n.Enabled,
		reachable:       snap.Reachable,
		xrayUp:          snap.XrayUp,
		lastXrayVersion: n.LastXrayVersion,
		lastError:       lastErr,
	}, lastSeen
}

func (a *App) buildSSEMetricNodes(ctx context.Context, nodes []store.Node, snapByID map[int64]metrics.NodeSnapshot) []server.NodeMetricSummaryDTO {
	out := make([]server.NodeMetricSummaryDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, a.buildSingleSSEMetricNode(ctx, n, snapByID))
	}
	return out
}

func (a *App) buildSingleSSEMetricNode(ctx context.Context, n store.Node, snapByID map[int64]metrics.NodeSnapshot) server.NodeMetricSummaryDTO {
	dto := server.NodeMetricSummaryDTO{
		NodeID:          n.ID,
		Name:            n.Name,
		Enabled:         n.Enabled,
		LastSeenAt:      cloneTimePtr(n.LastSeenAt),
		LastXrayVersion: n.LastXrayVersion,
		LastError:       server.SanitizeSSEText(n.LastError, 256),
	}
	if snap, ok := snapByID[n.ID]; ok {
		activeUsers := max(snap.ActiveUsers, 0)
		dto.XrayUp = snap.XrayUp
		dto.ActiveUsers = activeUsers
		dto.CPUPct = server.FiniteOrZero(snap.CPUPct)
		dto.MemUsedBytes = server.ClampUint64ToInt64(snap.MemUsedBytes)
		dto.MemTotalBytes = server.ClampUint64ToInt64(snap.MemTotalBytes)
		dto.NetRxBps = server.ClampUint64ToInt64(snap.NetRxBps)
		dto.NetTxBps = server.ClampUint64ToInt64(snap.NetTxBps)
		dto.DiskUsedPct = server.FiniteOrZero(snap.DiskUsedPct)
		dto.Load1 = server.FiniteOrZero(snap.Load1)
		dto.TransitDegraded = snap.TransitDegraded
		if snap.TransitDegraded && snap.TransitDetail != "" {
			dto.TransitDetail = server.SanitizeSSEText(snap.TransitDetail, 256)
		}
		if !snap.Reachable && dto.LastError == "" {
			dto.LastError = server.SanitizeSSEText(snap.Error, 256)
		}
		if snap.Reachable && dto.LastSeenAt == nil && snap.Timestamp > 0 {
			t := time.Unix(snap.Timestamp, 0).UTC()
			dto.LastSeenAt = &t
		}
		return dto
	}
	if latest, err := a.store.GetLatestMetricSample(ctx, n.ID); err == nil && latest != nil {
		dto.XrayUp = latest.XrayUp
		dto.ActiveUsers = latest.ActiveUsers
		dto.CPUPct = server.FiniteOrZero(latest.CPUPct)
		dto.MemUsedBytes = latest.MemUsedBytes
		dto.MemTotalBytes = latest.MemTotalBytes
		dto.NetRxBps = latest.NetRxBps
		dto.NetTxBps = latest.NetTxBps
		dto.DiskUsedPct = server.FiniteOrZero(latest.DiskUsedPct)
		dto.Load1 = server.FiniteOrZero(latest.Load1)
	}
	return dto
}

func metricsAlertEventToDTO(tr metrics.AlertEvent) server.AlertEventDTO {
	var ruleIDPtr *int64
	if tr.RuleID > 0 {
		id := tr.RuleID
		ruleIDPtr = &id
	}
	return server.AlertEventDTO{
		ID:         tr.ID,
		RuleID:     ruleIDPtr,
		RuleName:   tr.RuleName,
		NodeID:     cloneInt64Ptr(tr.NodeID),
		NodeName:   tr.NodeName,
		Source:     store.AlertSourceRule,
		State:      tr.State,
		Severity:   tr.Severity,
		Value:      server.FiniteOrZero(tr.Value),
		Message:    server.SanitizeSSEText(tr.Message, 512),
		Meta:       map[string]string{},
		FiredAt:    tr.FiredAt,
		ResolvedAt: cloneTimePtr(tr.ResolvedAt),
	}
}
