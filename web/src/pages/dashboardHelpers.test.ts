import { createElement } from "react";
import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import type { WaygateApiClient } from "../api/client";
import type {
  AlertEventDTO,
  GatewayDTO,
  MetricsSummaryDTO,
  MetricsTimeseriesDTO,
  NodeSummaryMetric,
  SSEMetricTickEvent,
  SSENodeStatusEvent
} from "../api/types";
import { LiveStatusPill } from "../components/LiveStatusPill";
import { EventStreamContext, NOOP_EVENT_STREAM } from "../hooks/eventStreamContext";
import { I18nProvider } from "../i18n";
import {
  mergeAlertTransitionIntoActiveEvents,
  mergeAlertTransitionIntoEvents,
  mergeAlertTransitionIntoHistoryEvents
} from "./alertsHelpers";
import {
  alignBucketTimestamp,
  applyNodeStatusToSummary,
  BUCKET_SECONDS_BY_RANGE,
  buildClusterBucketPoint,
  classifyAuditActionTone,
  classifyNodeHealthTone,
  formatCompactRelativeTime,
  mergeMetricTickIntoClusterTimeseries,
  mergeMetricTickIntoSummary,
  mergeMetricTickIntoTimeseries,
  nodeMetricToTimeseriesPoint,
  pruneWindowPoints,
  RANGE_SECONDS_BY_RANGE,
  resolveNodeStatusPill
} from "./dashboardHelpers";
import { DashboardPage } from "./DashboardPage";
import { filterGateways, formatGatewayEndpoint } from "./gatewaysHelpers";
import { MonitoringPage } from "./MonitoringPage";

const stubApi = {} as WaygateApiClient;

function makeNode(overrides: Partial<NodeSummaryMetric> = {}): NodeSummaryMetric {
  return {
    node_id: 1,
    name: "eu-1",
    enabled: true,
    xray_up: true,
    active_users: 4,
    cpu_pct: 25,
    mem_used_bytes: 256,
    mem_total_bytes: 1024,
    net_rx_bps: 1000,
    net_tx_bps: 2000,
    disk_used_pct: 30,
    load1: 0.4,
    last_seen_at: "2026-11-28T21:00:00Z",
    last_xray_version: "1.8.24",
    last_error: "",
    ...overrides
  };
}

describe("dashboardHelpers & alertsHelpers SSE incremental logic", () => {
  it("aligns bucket timestamps and prunes stale points across all ranges", () => {
    expect(RANGE_SECONDS_BY_RANGE).toEqual({
      "1h": 3600,
      "6h": 21600,
      "24h": 86400,
      "7d": 604800
    });
    expect(BUCKET_SECONDS_BY_RANGE).toEqual({
      "1h": 60,
      "6h": 300,
      "24h": 900,
      "7d": 3600
    });

    expect(alignBucketTimestamp(1700000099, "1h")).toBe(1700000040);
    expect(alignBucketTimestamp(1700000299, "6h")).toBe(1700000100);
    expect(alignBucketTimestamp(1700000899, "24h")).toBe(1700000100);
    expect(alignBucketTimestamp(1700003599, "7d")).toBe(1700002800);

    const pruned = pruneWindowPoints([{ ts: 1000 }, { ts: 2000 }, { ts: 5000 }], "1h", 5000);
    expect(pruned).toEqual([{ ts: 2000 }, { ts: 5000 }]);
  });

  it("merges metric_tick incrementally into single-node timeseries monotonically", () => {
    const node1 = makeNode({ node_id: 1, cpu_pct: 40, net_rx_bps: 5000, net_tx_bps: 7000 });
    const pt0 = nodeMetricToTimeseriesPoint(makeNode({ cpu_pct: 10 }), 1700000040, "1h");
    expect(pt0.ts).toBe(1700000040);
    expect(pt0.xray_up_ratio).toBe(1);

    const initial: MetricsTimeseriesDTO = {
      node_id: 1,
      range: "1h",
      points: [
        nodeMetricToTimeseriesPoint(makeNode({ cpu_pct: 10 }), 1699996440, "1h"), // older than 1h once 1700000100 arrives
        nodeMetricToTimeseriesPoint(makeNode({ cpu_pct: 20 }), 1700000040, "1h")
      ]
    };

    // Same bucket updates in-place
    const sameBucketTick: SSEMetricTickEvent = {
      ts: 1700000075,
      active_alerts_count: 1,
      nodes: [node1]
    };
    const mergedSame = mergeMetricTickIntoTimeseries(initial, sameBucketTick, 1, "1h");
    expect(mergedSame?.points.map((p) => p.ts)).toEqual([1699996440, 1700000040]);
    expect(mergedSame?.points[1].cpu_pct).toBe(40);
    expect(mergedSame?.points[1].net_rx_bps).toBe(5000);

    // Next bucket appends and prunes stale point outside 1h window
    const nextBucketTick: SSEMetricTickEvent = {
      ts: 1700000150,
      active_alerts_count: 1,
      nodes: [makeNode({ node_id: 1, cpu_pct: 55 })]
    };
    const mergedNext = mergeMetricTickIntoTimeseries(mergedSame, nextBucketTick, 1, "1h");
    expect(mergedNext?.points.map((p) => p.ts)).toEqual([1700000040, 1700000100]);
    expect(mergedNext?.points[1].cpu_pct).toBe(55);

    // Stale out-of-order tick does not regress timestamps
    const staleTick: SSEMetricTickEvent = {
      ts: 1700000000,
      active_alerts_count: 0,
      nodes: [makeNode({ node_id: 1, cpu_pct: 99 })]
    };
    expect(mergeMetricTickIntoTimeseries(mergedNext, staleTick, 1, "1h")).toBe(mergedNext);

    // Bootstrapping from null works cleanly
    const bootstrapped = mergeMetricTickIntoTimeseries(null, nextBucketTick, 1, "6h");
    expect(bootstrapped?.points).toHaveLength(1);
    expect(bootstrapped?.points[0].ts).toBe(alignBucketTimestamp(1700000150, "6h"));
  });

  it("merges metric_tick incrementally into cluster 'all' timeseries", () => {
    const nodes: NodeSummaryMetric[] = [
      makeNode({
        node_id: 1,
        name: "eu-1",
        enabled: true,
        cpu_pct: 20,
        disk_used_pct: 30,
        mem_used_bytes: 200,
        mem_total_bytes: 1000,
        net_rx_bps: 100,
        net_tx_bps: 200
      }),
      makeNode({
        node_id: 2,
        name: "eu-2",
        enabled: true,
        cpu_pct: 60,
        disk_used_pct: 50,
        mem_used_bytes: 400,
        mem_total_bytes: 1000,
        net_rx_bps: 300,
        net_tx_bps: 400
      }),
      makeNode({
        node_id: 3,
        name: "eu-disabled",
        enabled: false,
        cpu_pct: 99,
        net_rx_bps: 9999
      })
    ];

    const pt = buildClusterBucketPoint(nodes, 1700000040);
    expect(pt).toEqual({
      ts: 1700000040,
      avg_cpu_pct: 40,
      peak_cpu_pct: 60,
      mem_used_bytes: 600,
      mem_total_bytes: 2000,
      avg_disk_used_pct: 40,
      peak_disk_used_pct: 50,
      net_rx_bps: 400,
      net_tx_bps: 600
    });

    const clusterSeries = mergeMetricTickIntoClusterTimeseries(
      {
        range: "1h",
        points: [
          {
            ts: 1699996000,
            avg_cpu_pct: 10,
            peak_cpu_pct: 10,
            mem_used_bytes: 100,
            mem_total_bytes: 1000,
            avg_disk_used_pct: 10,
            peak_disk_used_pct: 10,
            net_rx_bps: 10,
            net_tx_bps: 10
          }
        ]
      },
      { ts: 1700000100, active_alerts_count: 0, nodes },
      "1h"
    );
    expect(clusterSeries?.points).toHaveLength(1);
    expect(clusterSeries?.points[0].ts).toBe(1700000100);
    expect(clusterSeries?.points[0].peak_cpu_pct).toBe(60);
  });

  it("merges metric_tick and node_status into summary while preserving user/subscription totals", () => {
    const initialSummary: MetricsSummaryDTO = {
      nodes: [makeNode({ node_id: 1, name: "eu-1", xray_up: true })],
      active_alerts_count: 0,
      total_users: 12,
      active_users: 9,
      total_subscriptions: 18,
      active_subscriptions: 15
    };

    const tickSummary = mergeMetricTickIntoSummary(initialSummary, {
      ts: 1700000100,
      active_alerts_count: 3,
      nodes: [makeNode({ node_id: 1, name: "eu-1", cpu_pct: 77 })]
    });
    expect(tickSummary.active_alerts_count).toBe(3);
    expect(tickSummary.nodes[0].cpu_pct).toBe(77);
    expect(tickSummary.total_users).toBe(12);
    expect(tickSummary.active_users).toBe(9);
    expect(tickSummary.total_subscriptions).toBe(18);
    expect(tickSummary.active_subscriptions).toBe(15);

    const statusUpdate: SSENodeStatusEvent = {
      ts: 1700000105,
      action: "updated",
      node_id: 1,
      name: "eu-1-renamed",
      enabled: true,
      xray_up: false,
      last_seen_at: null,
      last_xray_version: "1.8.25",
      last_error: "agent unreachable"
    };
    const afterUpdate = applyNodeStatusToSummary(tickSummary, statusUpdate);
    expect(afterUpdate?.nodes[0].name).toBe("eu-1-renamed");
    expect(afterUpdate?.nodes[0].xray_up).toBe(false);
    expect(afterUpdate?.nodes[0].last_seen_at).toBeNull();
    expect(afterUpdate?.nodes[0].cpu_pct).toBe(77);

    const afterCreate = applyNodeStatusToSummary(afterUpdate, {
      ts: 1700000106,
      action: "created",
      node_id: 2,
      name: "eu-2",
      enabled: true,
      xray_up: true,
      last_seen_at: "2026-11-28T21:25:00Z",
      last_xray_version: "1.8.25",
      last_error: ""
    });
    expect(afterCreate?.nodes).toHaveLength(2);

    const afterDelete = applyNodeStatusToSummary(afterCreate, {
      ts: 1700000107,
      action: "deleted",
      node_id: 2,
      name: "eu-2",
      enabled: false,
      xray_up: false,
      last_seen_at: null,
      last_xray_version: "",
      last_error: ""
    });
    expect(afterDelete?.nodes).toHaveLength(1);
    expect(afterDelete?.nodes[0].node_id).toBe(1);
  });

  it("merges alert_transition into dashboard events, active incidents, and filtered alert history", () => {
    const firingRule: AlertEventDTO = {
      id: 10,
      rule_id: 2,
      rule_name: "High CPU",
      node_id: 1,
      node_name: "eu-1",
      source: "rule",
      state: "firing",
      severity: "warning",
      value: 92,
      message: "cpu >= 85",
      meta: {},
      fired_at: "2026-11-28T21:00:00Z",
      resolved_at: null
    };
    const resolvedRule: AlertEventDTO = {
      ...firingRule,
      state: "resolved",
      value: 35,
      resolved_at: "2026-11-28T21:05:00Z"
    };
    const webhookEvent: AlertEventDTO = {
      id: 11,
      rule_id: null,
      rule_name: "ssh_login",
      node_id: null,
      node_name: "eu-1",
      source: "webhook",
      state: "firing",
      severity: "info",
      value: 1,
      message: "SSH login by ops from 198.51.100.42",
      meta: { username: "ops", remote_ip: "198.51.100.42" },
      fired_at: "2026-11-28T21:06:00Z",
      resolved_at: null
    };

    const dashEvents = mergeAlertTransitionIntoEvents([], firingRule, 15);
    expect(dashEvents).toEqual([firingRule]);
    expect(mergeAlertTransitionIntoEvents(dashEvents, resolvedRule, 15)).toEqual([
      resolvedRule
    ]);

    const active1 = mergeAlertTransitionIntoActiveEvents([], firingRule);
    expect(active1).toEqual([firingRule]);
    // Webhook alerts do not enter active rule incidents
    expect(mergeAlertTransitionIntoActiveEvents(active1, webhookEvent)).toEqual([firingRule]);
    // Resolved rule event clears from active incidents
    expect(mergeAlertTransitionIntoActiveEvents(active1, resolvedRule)).toEqual([]);

    const hist1 = mergeAlertTransitionIntoHistoryEvents([], firingRule, "firing", "all");
    expect(hist1).toEqual([firingRule]);
    // When filter is firing and event resolves, it is filtered out
    expect(
      mergeAlertTransitionIntoHistoryEvents(hist1, resolvedRule, "firing", "all")
    ).toEqual([]);
    // With filter "all", resolved replaces old firing item without duplication
    const histAll = mergeAlertTransitionIntoHistoryEvents(
      [firingRule],
      resolvedRule,
      "all",
      "all"
    );
    expect(histAll).toEqual([resolvedRule]);
  });

  it("renders LiveStatusPill, DashboardPage, and MonitoringPage in live, paused, and reconnecting states (EN & RU)", () => {
    const summary: MetricsSummaryDTO = {
      nodes: [makeNode()],
      active_alerts_count: 1,
      total_users: 2,
      active_users: 2,
      total_subscriptions: 3,
      active_subscriptions: 3
    };
    const ts: MetricsTimeseriesDTO = {
      node_id: 1,
      range: "1h",
      points: [nodeMetricToTimeseriesPoint(makeNode(), 1700000040, "1h")]
    };

    const enReconnecting = renderToStaticMarkup(
      createElement(I18nProvider, {
        initialLang: "en",
        children: createElement(LiveStatusPill, {
          liveEnabled: true,
          status: "reconnecting",
          lastUpdatedAt: null,
          onToggleLive: () => undefined
        })
      })
    );
    expect(enReconnecting).toContain("is-reconnecting");
    expect(enReconnecting).toContain('aria-pressed="true"');
    expect(enReconnecting).toContain('aria-label="Toggle live updates"');
    expect(enReconnecting).toContain("Reconnecting…");

    const ruReconnecting = renderToStaticMarkup(
      createElement(I18nProvider, {
        initialLang: "ru",
        children: createElement(EventStreamContext.Provider, {
          value: { ...NOOP_EVENT_STREAM, status: "reconnecting", liveEnabled: true },
          children: createElement(MonitoringPage, {
            api: stubApi,
            initialSummary: summary,
            initialTimeseries: ts
          })
        })
      })
    );
    expect(ruReconnecting).toContain("is-reconnecting");
    expect(ruReconnecting).toContain('aria-pressed="true"');
    expect(ruReconnecting).toContain("Переподключение…");

    const enPausedDash = renderToStaticMarkup(
      createElement(I18nProvider, {
        initialLang: "en",
        children: createElement(EventStreamContext.Provider, {
          value: {
            ...NOOP_EVENT_STREAM,
            status: "paused",
            liveEnabled: false,
            manualPaused: true
          },
          children: createElement(DashboardPage, {
            api: stubApi,
            initialSummary: summary,
            initialTimeseries: ts
          })
        })
      })
    );
    expect(enPausedDash).toContain('aria-pressed="false"');
    expect(enPausedDash).toContain('aria-label="Toggle live updates"');
    expect(enPausedDash).toContain("Paused");
    expect(enPausedDash).not.toContain("is-live");
  });

  it("classifies node health tones, audit action tones, relative times, and filters gateways cleanly", () => {
    expect(classifyNodeHealthTone(makeNode({ cpu_pct: 20 }))).toBe("healthy");
    expect(classifyNodeHealthTone(makeNode({ cpu_pct: 82 }))).toBe("degraded");
    expect(classifyNodeHealthTone(makeNode({ enabled: false }))).toBe("degraded");
    expect(classifyNodeHealthTone(makeNode({ xray_up: false }))).toBe("down");
    expect(classifyNodeHealthTone(makeNode({ last_error: "sync timeout" }))).toBe("down");

    expect(resolveNodeStatusPill(makeNode({ cpu_pct: 20 }))).toEqual({
      pillClass: "wg-ops-pill-healthy",
      labelKey: "dashboard.xrayUp"
    });
    expect(resolveNodeStatusPill(makeNode({ cpu_pct: 82 }))).toEqual({
      pillClass: "wg-ops-pill-warn",
      labelKey: "monitoring.loadStatusElevated"
    });
    expect(resolveNodeStatusPill(makeNode({ enabled: false }))).toEqual({
      pillClass: "wg-ops-pill-warn",
      labelKey: "common.disabled"
    });
    expect(resolveNodeStatusPill(makeNode({ xray_up: false }))).toEqual({
      pillClass: "wg-ops-pill-danger",
      labelKey: "dashboard.xrayDown"
    });
    expect(resolveNodeStatusPill(makeNode({ last_error: "sync timeout" }))).toEqual({
      pillClass: "wg-ops-pill-danger",
      labelKey: "nodes.filterDegraded"
    });

    expect(classifyAuditActionTone("user.create")).toBe("healthy");
    expect(classifyAuditActionTone("node.delete")).toBe("danger");
    expect(classifyAuditActionTone("ip.rotate")).toBe("warn");
    expect(classifyAuditActionTone("security.webhook.event")).toBe("purple");
    expect(classifyAuditActionTone("node.sync")).toBe("info");
    expect(classifyAuditActionTone("misc.noop")).toBe("neutral");

    const nowMs = Date.parse("2026-11-28T22:00:00Z");
    expect(formatCompactRelativeTime("2026-11-28T21:59:45Z", "en", nowMs)).toBe("just now");
    expect(formatCompactRelativeTime("2026-11-28T21:55:00Z", "en", nowMs)).toBe("5m ago");
    expect(formatCompactRelativeTime("2026-11-28T20:00:00Z", "ru", nowMs)).toBe("2ч назад");
    expect(formatCompactRelativeTime("2026-11-26T22:00:00Z", "en", nowMs)).toBe("2d ago");
    expect(formatCompactRelativeTime("2026-11-01T10:15:00Z", "en", nowMs)).toBe("11-01 10:15");

    const sampleGws: GatewayDTO[] = [
      {
        id: 1,
        name: "nl-socks",
        protocol: "socks",
        summary: { host: "198.51.100.20", port: 1080, transport: "tcp" },
        last_probe_ok: true,
        last_probe_rtt_ms: 19,
        last_probe_egress_ip: "203.0.113.44",
        last_probe_error: "",
        last_probe_at: "2026-11-28T21:00:00Z",
        created_at: "2026-11-28T20:00:00Z",
        updated_at: "2026-11-28T20:00:00Z"
      },
      {
        id: 2,
        name: "de-wg",
        protocol: "wireguard",
        summary: {},
        last_probe_ok: null,
        last_probe_rtt_ms: 0,
        last_probe_egress_ip: "",
        last_probe_error: "",
        last_probe_at: null,
        created_at: "2026-11-28T20:00:00Z",
        updated_at: "2026-11-28T20:00:00Z"
      }
    ];
    expect(formatGatewayEndpoint(sampleGws[0])).toBe("198.51.100.20:1080");
    expect(formatGatewayEndpoint(sampleGws[1])).toBe("—");
    expect(filterGateways(sampleGws, "wireguard")).toHaveLength(1);
    expect(filterGateways(sampleGws, "203.0.113.44")).toHaveLength(1);
    expect(filterGateways(sampleGws, "")).toHaveLength(2);

    const degradedDash = renderToStaticMarkup(
      createElement(I18nProvider, {
        initialLang: "en",
        children: createElement(DashboardPage, {
          api: stubApi,
          initialSummary: {
            nodes: [makeNode({ cpu_pct: 84 })],
            active_alerts_count: 0,
            total_users: 1,
            active_users: 1,
            total_subscriptions: 1,
            active_subscriptions: 1
          },
          initialTimeseries: {
            node_id: 1,
            range: "1h",
            points: [nodeMetricToTimeseriesPoint(makeNode({ cpu_pct: 84 }), 1700000040, "1h")]
          }
        })
      })
    );
    expect(degradedDash).toContain("wg-ops-telemetry-split");
    expect(degradedDash).toContain("is-degraded");
    expect(degradedDash).toContain("wg-ops-pill-warn");
    expect(degradedDash).toContain("Elevated");
  });
});
