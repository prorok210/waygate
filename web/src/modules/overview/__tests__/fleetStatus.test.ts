import { describe, expect, it } from 'vitest';
import type { Schemas } from '@/api/types';
import {
  buildSortedFleetRows,
  computeFleetAggregates,
  computeTrafficSummary,
  evaluateFleetNodeStatus,
  extractOverviewTelemetrySeries,
  formatOverviewMetricValue,
} from '../index';
import type { NodeWithOptionalApplyError } from '../index';

function makeNode(overrides: Partial<NodeWithOptionalApplyError> = {}): NodeWithOptionalApplyError {
  return {
    id: 1,
    name: 'edge-eu-01',
    core_type: 'xray',
    config_mode: 'managed',
    enabled: true,
    behind_sni_mux: false,
    exit_sni_mux: false,
    client_transport: 'xhttp',
    cover_tls_port: 9443,
    direct_port: 8443,
    transit_port: 8444,
    transit_transport: 'xhttp',
    reality_mode: 'self_steal',
    reality_dest: '',
    reality_public_key: 'example-pubkey',
    reality_short_id: 'a1b2c3d4',
    reality_sni: 'edge.example.com',
    public_domain: 'edge.example.com',
    public_ipv4: '192.0.2.10',
    public_ipv6: '2001:db8::10',
    publish_ipv6: false,
    wg_ip: '10.250.0.10',
    agent_addr: '10.250.0.10:9223',
    dns_provider_id: null,
    dns_provider_meta: {},
    ipv4_drift: false,
    ipv6_drift: false,
    host_label_base: 'Edge',
    last_config_hash: '8f3a9c12',
    last_xray_version: '25.1.1',
    last_core_version: '25.1.1',
    last_seen_at: '2026-12-01T00:00:00Z',
    last_error: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

function makeMetric(
  overrides: Partial<Schemas['NodeMetricSummaryDTO']> = {},
): Schemas['NodeMetricSummaryDTO'] {
  return {
    node_id: 1,
    name: 'edge-eu-01',
    enabled: true,
    xray_up: true,
    active_users: 12,
    cpu_pct: 20,
    mem_used_bytes: 512_000_000,
    mem_total_bytes: 2_000_000_000,
    net_rx_bps: 40_000_000,
    net_tx_bps: 30_000_000,
    disk_used_pct: 25,
    load1: 0.3,
    last_seen_at: '2026-12-01T00:00:00Z',
    last_xray_version: '25.1.1',
    last_error: '',
    ...overrides,
  };
}

describe('fleetStatus (C1 truth invariants)', () => {
  it('flags enabled node with xray_up=true AND last_error as degraded/needsAttention (never healthy)', () => {
    const node = makeNode({ id: 3, name: 'relay-stand-3', last_error: 'agent health timed out' });
    const metric = makeMetric({ node_id: 3, name: 'relay-stand-3', xray_up: true, last_error: '' });

    const status = evaluateFleetNodeStatus(node, metric);
    expect(status.healthState).toBe('degraded');
    expect(status.needsAttention).toBe(true);
    expect(status.isHealthyOnline).toBe(false);
    expect(status.effectiveError).toBe('agent health timed out');
  });

  it('flags enabled node with transit_degraded=true as degraded even when xray_up=true and last_error is empty', () => {
    const node = makeNode({ id: 9, name: 'relay-prefer-01', last_error: '' });
    const metric = makeMetric({
      node_id: 9,
      name: 'relay-prefer-01',
      xray_up: true,
      last_error: '',
      transit_degraded: true,
      transit_detail: 'primary ipv6 transit failed to core-nl; using fallback ipv4',
    });

    const status = evaluateFleetNodeStatus(node, metric);
    expect(status.healthState).toBe('degraded');
    expect(status.needsAttention).toBe(true);
    expect(status.isHealthyOnline).toBe(false);
    expect(status.effectiveError).toContain('using fallback ipv4');
  });

  it('flags enabled node with apply_error or !xray_up as needsAttention', () => {
    const applyErrNode = makeNode({
      id: 4,
      name: 'core-de-04',
      last_error: '',
      apply_error: 'xray config validation failed',
    });
    const applyStatus = evaluateFleetNodeStatus(applyErrNode, makeMetric({ node_id: 4, xray_up: true }));
    expect(applyStatus.needsAttention).toBe(true);
    expect(applyStatus.healthState).toBe('degraded');
    expect(applyStatus.effectiveError).toBe('xray config validation failed');

    const downNode = makeNode({ id: 5, name: 'exit-us-05', last_error: 'connection refused' });
    const downStatus = evaluateFleetNodeStatus(downNode, makeMetric({ node_id: 5, xray_up: false }));
    expect(downStatus.needsAttention).toBe(true);
    expect(downStatus.healthState).toBe('unreachable');
    expect(downStatus.severityRank).toBe(0);
  });

  it('excludes disabled nodes from Needs Attention and sorts attention nodes to the top', () => {
    const healthy: Schemas['NodeDTO'] = makeNode({ id: 1, name: 'alpha-healthy' });
    const disabled: Schemas['NodeDTO'] = makeNode({
      id: 2,
      name: 'beta-disabled',
      enabled: false,
      last_error: 'old err',
    });
    const degraded: Schemas['NodeDTO'] = makeNode({
      id: 3,
      name: 'zeta-degraded',
      last_error: 'agent health timed out',
    });
    const unreachable: Schemas['NodeDTO'] = makeNode({ id: 4, name: 'omega-down' });
    const pending: Schemas['NodeDTO'] = makeNode({ id: 5, name: 'delta-pending', last_seen_at: null });

    const metrics = new Map<number, Schemas['NodeMetricSummaryDTO']>([
      [1, makeMetric({ node_id: 1, xray_up: true })],
      [3, makeMetric({ node_id: 3, xray_up: true })],
      [4, makeMetric({ node_id: 4, xray_up: false })],
    ]);

    const rows = buildSortedFleetRows([healthy, disabled, degraded, unreachable, pending], metrics);
    expect(rows.map((r) => r.node.name)).toEqual([
      'omega-down',
      'zeta-degraded',
      'delta-pending',
      'alpha-healthy',
      'beta-disabled',
    ]);

    const agg = computeFleetAggregates(rows);
    expect(agg.totalNodes).toBe(5);
    expect(agg.enabledCount).toBe(4);
    expect(agg.disabledCount).toBe(1);
    expect(agg.onlineCount).toBe(1);
    expect(agg.degradedCount).toBe(1);
    expect(agg.unreachableCount).toBe(1);
    expect(agg.pendingCount).toBe(1);
    expect(agg.needsAttentionCount).toBe(3);
    expect(agg.attentionNodeNames).toEqual(['omega-down', 'zeta-degraded', 'delta-pending']);
    expect('xrayTotal' in agg).toBe(false);
    expect('haproxyTotal' in agg).toBe(false);
    expect('unconfiguredTotal' in agg).toBe(false);
    // 3 metrics each with 40MB/s rx + 30MB/s tx = 210MB/s = 1.68 Gbps
    expect(agg.totalRxBps).toBe(120_000_000);
    expect(agg.totalTxBps).toBe(90_000_000);
    expect(agg.totalThroughput.formatted).toBe('1.68 Gbps');
  });

  it('treats healthy agent-only (core_type=none) nodes as online without needsAttention and skips core breakdowns', () => {
    const standby = makeNode({
      id: 10,
      name: 'standby-fi-04',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      last_error: '',
    });
    const brokenAgent = makeNode({
      id: 11,
      name: 'standby-err-05',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      last_error: 'agent heartbeat timeout',
    });
    const metrics = new Map<number, Schemas['NodeMetricSummaryDTO']>([
      [10, makeMetric({ node_id: 10, name: 'standby-fi-04', xray_up: false, last_error: '' })],
      [11, makeMetric({ node_id: 11, name: 'standby-err-05', xray_up: false, last_error: '' })],
    ]);

    const rows = buildSortedFleetRows([standby, brokenAgent], metrics);
    const standbyRow = rows.find((r) => r.node.id === 10)!;
    const brokenRow = rows.find((r) => r.node.id === 11)!;

    expect(standbyRow.coreType).toBe('none');
    expect(standbyRow.healthState).toBe('up');
    expect(standbyRow.needsAttention).toBe(false);
    expect(standbyRow.isHealthyOnline).toBe(true);

    expect(brokenRow.coreType).toBe('none');
    expect(brokenRow.healthState).toBe('degraded');
    expect(brokenRow.needsAttention).toBe(true);
    expect(brokenRow.isHealthyOnline).toBe(false);

    const agg = computeFleetAggregates(rows);
    expect(agg.totalNodes).toBe(2);
    expect(agg.onlineCount).toBe(1);
    expect(agg.degradedCount).toBe(1);
    expect(agg.needsAttentionCount).toBe(1);
    expect(agg.attentionNodeNames).toEqual(['standby-err-05']);
  });

  it('flags disconnected reverse-tunnel nodes as unreachable/needsAttention even when last_error is empty and treats connected reverse nodes as online', () => {
    const revDisconnected = makeNode({
      id: 20,
      name: 'rev-offline-01',
      connection_mode: 'reverse',
      agent_addr: '',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      last_seen_at: '2026-12-05T10:00:00Z',
      last_error: '',
      tunnel: { connected: false, transport: 'wss', uptime_sec: 0 },
    });
    const revPending = makeNode({
      id: 21,
      name: 'rev-pending-02',
      connection_mode: 'reverse',
      agent_addr: '',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      last_seen_at: null,
      last_error: '',
      tunnel: { connected: false, uptime_sec: 0 },
    });
    const revConnected = makeNode({
      id: 22,
      name: 'rev-online-03',
      connection_mode: 'reverse',
      agent_addr: '',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      last_seen_at: null,
      last_error: '',
      tunnel: { connected: true, transport: 'mtls', remote_addr: '198.51.100.22', uptime_sec: 120 },
    });

    const rows = buildSortedFleetRows([revConnected, revPending, revDisconnected], new Map());
    expect(rows.map((r) => r.node.name)).toEqual(['rev-offline-01', 'rev-pending-02', 'rev-online-03']);

    const [offlineRow, pendingRow, onlineRow] = rows;
    expect(offlineRow?.healthState).toBe('unreachable');
    expect(offlineRow?.needsAttention).toBe(true);
    expect(offlineRow?.isHealthyOnline).toBe(false);

    expect(pendingRow?.healthState).toBe('pending');
    expect(pendingRow?.needsAttention).toBe(true);
    expect(pendingRow?.isHealthyOnline).toBe(false);

    expect(onlineRow?.healthState).toBe('up');
    expect(onlineRow?.needsAttention).toBe(false);
    expect(onlineRow?.isHealthyOnline).toBe(true);
  });
});

describe('telemetrySeries', () => {
  const SAMPLE_POINTS: Schemas['MetricPointDTO'][] = [
    {
      ts: 1733074800,
      cpu_pct: 22.4,
      mem_used_bytes: 1024 ** 3,
      mem_total_bytes: 4 * 1024 ** 3,
      net_rx_bps: 48_000_000,
      net_tx_bps: 32_000_000,
      disk_used_pct: 40,
      load1: 0.45,
      xray_up_ratio: 1,
      active_users: 18,
    },
    {
      ts: 1733075400,
      cpu_pct: 48.0,
      mem_used_bytes: 2 * 1024 ** 3,
      mem_total_bytes: 0,
      net_rx_bps: 148_200_000,
      net_tx_bps: 112_400_000,
      disk_used_pct: 42,
      load1: 1.1,
      xray_up_ratio: 1,
      active_users: 48,
    },
  ];

  it('extracts throughput (converting bytes/sec to bps via *8), cpu, ram (bytes + capacity), and users cleanly', () => {
    const tp = extractOverviewTelemetrySeries(SAMPLE_POINTS, 'throughput');
    expect(tp.unit).toBe('bps');
    expect(tp.points.map((p) => [p.primary, p.secondary])).toEqual([
      [384_000_000, 256_000_000],
      [1_185_600_000, 899_200_000],
    ]);

    const ram = extractOverviewTelemetrySeries(SAMPLE_POINTS, 'ram');
    expect(ram.unit).toBe('bytes');
    expect(ram.hasSecondary).toBe(false);
    expect(ram.points.map((p) => [p.primary, p.total])).toEqual([
      [1024 ** 3, 4 * 1024 ** 3],
      [2 * 1024 ** 3, null],
    ]);

    const users = extractOverviewTelemetrySeries(SAMPLE_POINTS, 'users');
    expect(users.hasSecondary).toBe(false);
    expect(users.points.map((p) => p.primary)).toEqual([18, 48]);

    expect(formatOverviewMetricValue(148_240_000, 'throughput')).toBe('148.2 Mbps');
    expect(formatOverviewMetricValue(1_482_400_000, 'throughput')).toBe('1.48 Gbps');
    expect(formatOverviewMetricValue(2 * 1024 ** 3, 'ram')).toBe('2.0 GiB');
    expect(formatOverviewMetricValue(26.44, 'cpu')).toBe('26.4%');
    expect(formatOverviewMetricValue(48.2, 'users')).toBe('48 users');
  });
});

function makeSub(overrides: Partial<Schemas['SubscriptionDTO']> = {}): Schemas['SubscriptionDTO'] {
  return {
    id: 1,
    user_id: 10,
    username: 'alice',
    user_display_name: 'Alice',
    user_status: 'active',
    name: 'default',
    note: '',
    status: 'active',
    sub_token: 'example-sub-token',
    sub_url: 'https://sub.example.com/sub/example-sub-token',
    vless_uuid: '11111111-2222-4333-8444-555555555555',
    xray_email: 'alice/default',
    chain_ids: [1],
    chains: [],
    traffic_used_bytes: 0,
    traffic_limit_bytes: 0,
    traffic_reset_strategy: 'none',
    last_reset_at: null,
    expire_at: null,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

describe('computeTrafficSummary', () => {
  it('sums cumulative, active, and inactive subscription traffic without quota or unlimited fields', () => {
    const gib = 1024 ** 3;
    const summary = computeTrafficSummary([
      makeSub({ id: 1, status: 'active', traffic_used_bytes: 30 * gib, traffic_limit_bytes: 100 * gib }),
      makeSub({ id: 2, status: 'limited', traffic_used_bytes: 50 * gib, traffic_limit_bytes: 50 * gib }),
      makeSub({ id: 3, status: 'active', traffic_used_bytes: 12 * gib, traffic_limit_bytes: 0 }),
      makeSub({ id: 4, status: 'expired', traffic_used_bytes: 8 * gib, traffic_limit_bytes: 0 }),
    ]);

    expect(summary.totalUsedBytes).toBe(100 * gib);
    expect(summary.activeUsedBytes).toBe(42 * gib);
    expect(summary.inactiveUsedBytes).toBe(58 * gib);
    expect(summary.totalCount).toBe(4);
    expect(summary.usedValue).toBe('100');
    expect(summary.usedUnit).toBe('GiB');
    expect(summary.usedFormatted).toBe('100 GiB');
    expect(summary.activeUsedFormatted).toBe('42.0 GiB');
    expect(summary.inactiveUsedFormatted).toBe('58.0 GiB');
    expect('activeCount' in summary).toBe(false);
    expect('quotaPct' in summary).toBe(false);
    expect('totalLimitBytes' in summary).toBe(false);
    expect('unlimitedCount' in summary).toBe(false);
  });

  it('handles empty and non-finite subscription traffic safely', () => {
    const empty = computeTrafficSummary([]);
    expect(empty.usedFormatted).toBe('0 B');
    expect(empty.usedValue).toBe('0');
    expect(empty.usedUnit).toBe('B');
    expect(empty.activeUsedFormatted).toBe('0 B');
    expect(empty.inactiveUsedFormatted).toBe('0 B');
    expect(empty.totalCount).toBe(0);

    const activeOnly = computeTrafficSummary([
      makeSub({ id: 1, status: 'active', traffic_used_bytes: 5 * 1024 ** 3, traffic_limit_bytes: 0 }),
      makeSub({ id: 2, status: 'disabled', traffic_used_bytes: -100, traffic_limit_bytes: 0 }),
    ]);
    expect(activeOnly.usedFormatted).toBe('5.0 GiB');
    expect(activeOnly.activeUsedFormatted).toBe('5.0 GiB');
    expect(activeOnly.inactiveUsedFormatted).toBe('0 B');
  });
});
