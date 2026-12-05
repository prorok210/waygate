import type { NodeDTO, NodeMetricSummaryDTO } from '@/api/types';
import { formatBitsPerSec } from '@/common/format';
import type { FormattedBitsPerSec } from '@/common/format';

export type NodeWithOptionalApplyError = NodeDTO & {
  apply_error?: string | null;
};

export type NodeCoreType = 'xray' | 'haproxy' | 'none';
export type NodeHealthState = 'up' | 'degraded' | 'unreachable' | 'pending' | 'disabled';

export interface FleetNodeStatus {
  node: NodeWithOptionalApplyError;
  metric?: NodeMetricSummaryDTO;
  coreType: NodeCoreType;
  healthState: NodeHealthState;
  needsAttention: boolean;
  isHealthyOnline: boolean;
  effectiveError: string;
  /** Lower number sorts higher in LiveFleetList: 0 unreachable, 1 degraded/error, 2 pending, 3 healthy, 4 disabled. */
  severityRank: number;
}

export interface FleetAggregates {
  totalNodes: number;
  enabledCount: number;
  disabledCount: number;
  onlineCount: number;
  needsAttentionCount: number;
  inSyncCount: number;
  xrayTotal: number;
  xrayUp: number;
  haproxyTotal: number;
  haproxyUp: number;
  unconfiguredTotal: number;
  unconfiguredUp: number;
  reportingNodesCount: number;
  /** Raw sum of agent `net_rx_bps` (bytes/sec). Multiply by 8 for bits/sec. */
  totalRxBps: number;
  /** Raw sum of agent `net_tx_bps` (bytes/sec). Multiply by 8 for bits/sec. */
  totalTxBps: number;
  totalThroughput: FormattedBitsPerSec;
  attentionNodeNames: string[];
}

export function getNodeCoreType(node: Pick<NodeDTO, 'core_type' | 'core_configured'>): NodeCoreType {
  if (node.core_configured === false) return 'none';
  const raw = (node.core_type ?? '').trim().toLowerCase();
  if (raw === 'none') return 'none';
  if (raw === 'haproxy') return 'haproxy';
  return 'xray';
}

export function getNodeEffectiveError(
  node: Pick<NodeWithOptionalApplyError, 'last_error' | 'apply_error'>,
  metric?: Pick<NodeMetricSummaryDTO, 'last_error'>,
): string {
  const candidates = [node.last_error, metric?.last_error, node.apply_error];
  for (const candidate of candidates) {
    if (typeof candidate === 'string' && candidate.trim().length > 0) {
      return candidate.trim();
    }
  }
  return '';
}

/**
 * C1 invariant:
 * Any enabled node with `!xray_up || Boolean(last_error) || Boolean(apply_error)`
 * (or never polled yet) counts as `needsAttention = true`, is NOT healthy online,
 * and sorts ahead of healthy nodes in LiveFleetList.
 */
export function evaluateFleetNodeStatus(
  node: NodeWithOptionalApplyError,
  metric?: NodeMetricSummaryDTO,
): FleetNodeStatus {
  const coreType = getNodeCoreType(node);

  if (!node.enabled) {
    return {
      node,
      metric,
      coreType,
      healthState: 'disabled',
      needsAttention: false,
      isHealthyOnline: false,
      effectiveError: '',
      severityRank: 4,
    };
  }

  const effectiveError = getNodeEffectiveError(node, metric);
  const lastSeen = metric?.last_seen_at ?? node.last_seen_at;
  const xrayUp = metric ? metric.xray_up : true;
  const isReverse = (node.connection_mode ?? 'direct').trim().toLowerCase() === 'reverse';
  const tunnelConnected = Boolean(node.tunnel?.connected);

  if (isReverse && !tunnelConnected) {
    if (lastSeen === null && effectiveError.length === 0) {
      return {
        node,
        metric,
        coreType,
        healthState: 'pending',
        needsAttention: true,
        isHealthyOnline: false,
        effectiveError: '',
        severityRank: 2,
      };
    }
    return {
      node,
      metric,
      coreType,
      healthState: 'unreachable',
      needsAttention: true,
      isHealthyOnline: false,
      effectiveError,
      severityRank: 0,
    };
  }

  if (coreType !== 'none' && !xrayUp) {
    return {
      node,
      metric,
      coreType,
      healthState: 'unreachable',
      needsAttention: true,
      isHealthyOnline: false,
      effectiveError,
      severityRank: 0,
    };
  }

  if (effectiveError.length > 0 || metric?.transit_degraded) {
    return {
      node,
      metric,
      coreType,
      healthState: 'degraded',
      needsAttention: true,
      isHealthyOnline: false,
      effectiveError: effectiveError || metric?.transit_detail || 'Primary transit failed (fallback active)',
      severityRank: 1,
    };
  }

  if (lastSeen === null && !(isReverse && tunnelConnected)) {
    return {
      node,
      metric,
      coreType,
      healthState: 'pending',
      needsAttention: true,
      isHealthyOnline: false,
      effectiveError: '',
      severityRank: 2,
    };
  }

  return {
    node,
    metric,
    coreType,
    healthState: 'up',
    needsAttention: false,
    isHealthyOnline: true,
    effectiveError: '',
    severityRank: 3,
  };
}

export function buildSortedFleetRows(
  nodes: readonly NodeWithOptionalApplyError[],
  metricsById: ReadonlyMap<number, NodeMetricSummaryDTO>,
): FleetNodeStatus[] {
  return nodes
    .map((node) => evaluateFleetNodeStatus(node, metricsById.get(node.id)))
    .sort((a, b) => {
      if (a.severityRank !== b.severityRank) {
        return a.severityRank - b.severityRank;
      }
      return a.node.name.localeCompare(b.node.name);
    });
}

export function computeFleetAggregates(rows: readonly FleetNodeStatus[]): FleetAggregates {
  let enabledCount = 0;
  let disabledCount = 0;
  let onlineCount = 0;
  let needsAttentionCount = 0;
  let inSyncCount = 0;
  let xrayTotal = 0;
  let xrayUp = 0;
  let haproxyTotal = 0;
  let haproxyUp = 0;
  let unconfiguredTotal = 0;
  let unconfiguredUp = 0;
  let reportingNodesCount = 0;
  let totalRxBps = 0;
  let totalTxBps = 0;
  const attentionNodeNames: string[] = [];

  for (const row of rows) {
    if (row.coreType === 'xray') {
      xrayTotal += 1;
      if (row.isHealthyOnline) xrayUp += 1;
    } else if (row.coreType === 'haproxy') {
      haproxyTotal += 1;
      if (row.isHealthyOnline) haproxyUp += 1;
    } else {
      unconfiguredTotal += 1;
      if (row.isHealthyOnline) unconfiguredUp += 1;
    }

    if (!row.node.enabled) {
      disabledCount += 1;
    } else {
      enabledCount += 1;
      if (row.isHealthyOnline) {
        onlineCount += 1;
        inSyncCount += 1;
      }
      if (row.needsAttention) {
        needsAttentionCount += 1;
        attentionNodeNames.push(row.node.name);
      }
    }

    if (row.metric) {
      if (row.node.enabled && (row.coreType === 'none' ? row.isHealthyOnline : row.metric.xray_up)) {
        reportingNodesCount += 1;
      }
      totalRxBps += Number.isFinite(row.metric.net_rx_bps) ? Math.max(0, row.metric.net_rx_bps) : 0;
      totalTxBps += Number.isFinite(row.metric.net_tx_bps) ? Math.max(0, row.metric.net_tx_bps) : 0;
    }
  }

  return {
    totalNodes: rows.length,
    enabledCount,
    disabledCount,
    onlineCount,
    needsAttentionCount,
    inSyncCount,
    xrayTotal,
    xrayUp,
    haproxyTotal,
    haproxyUp,
    unconfiguredTotal,
    unconfiguredUp,
    reportingNodesCount,
    totalRxBps,
    totalTxBps,
    totalThroughput: formatBitsPerSec((totalRxBps + totalTxBps) * 8),
    attentionNodeNames,
  };
}

export function pickDefaultNodeId(
  nodes: readonly NodeWithOptionalApplyError[],
  metricsById: ReadonlyMap<number, NodeMetricSummaryDTO>,
): number | null {
  if (nodes.length === 0) return null;

  const statuses = nodes.map((n) => evaluateFleetNodeStatus(n, metricsById.get(n.id)));

  const healthyEnabledXray = statuses.find((s) => s.isHealthyOnline && s.coreType === 'xray');
  if (healthyEnabledXray) return healthyEnabledXray.node.id;

  const healthyEnabled = statuses.find((s) => s.isHealthyOnline);
  if (healthyEnabled) return healthyEnabled.node.id;

  const enabledXray = statuses.find((s) => s.node.enabled && s.coreType === 'xray');
  if (enabledXray) return enabledXray.node.id;

  const anyEnabled = statuses.find((s) => s.node.enabled);
  if (anyEnabled) return anyEnabled.node.id;

  return nodes[0]?.id ?? null;
}
