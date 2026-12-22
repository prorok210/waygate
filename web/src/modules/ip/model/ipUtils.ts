import type { Schemas } from '@/api/types';

export type CheckOkFilter = 'all' | 'ok' | 'failed';

export function parseNodeIdParam(raw: string | null): number | undefined {
  if (!raw) return undefined;
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

function compareIsoDesc(a: string, b: string, aId: number, bId: number): number {
  const aMs = Date.parse(a);
  const bMs = Date.parse(b);
  if (Number.isFinite(aMs) && Number.isFinite(bMs) && aMs !== bMs) {
    return bMs - aMs;
  }
  if (a !== b) return a < b ? 1 : -1;
  return bId - aId;
}

export interface NodeFailingIPSummary {
  nodeId: number;
  nodeName: string;
  failingFamilies: Schemas['IPFamily'][];
  latestFailedAt: string;
}

export interface NodeIPStatusSummary {
  nodeId: number;
  nodeName: string;
  latestChecks: Schemas['IPCheckDTO'][];
  failingChecks: Schemas['IPCheckDTO'][];
  hasFailure: boolean;
}

export interface ClusterIPSummary {
  latestChecks: Schemas['IPCheckDTO'][];
  totalLatestChecks: number;
  passingLatestChecks: number;
  failingLatestChecks: number;
  healthPct: number | null;
  failingNodes: NodeFailingIPSummary[];
  nodeSummaryById: Map<number, NodeIPStatusSummary>;
}

/**
 * Computes per-node latest IP check status (deduped by node + family).
 */
export function summarizeClusterIPStatus(checks: readonly Schemas['IPCheckDTO'][]): ClusterIPSummary {
  const latestByNodeFamily = new Map<string, Schemas['IPCheckDTO']>();
  for (const check of checks) {
    const key = `${check.node_id}:${check.family}`;
    const existing = latestByNodeFamily.get(key);
    if (!existing || compareIsoDesc(check.checked_at, existing.checked_at, check.id, existing.id) < 0) {
      latestByNodeFamily.set(key, check);
    }
  }

  const latestChecks = Array.from(latestByNodeFamily.values()).sort((a, b) =>
    compareIsoDesc(a.checked_at, b.checked_at, a.id, b.id),
  );

  const nodeSummaryById = new Map<number, NodeIPStatusSummary>();
  const ensureSummary = (nodeId: number, fallbackName?: string): NodeIPStatusSummary => {
    let entry = nodeSummaryById.get(nodeId);
    if (!entry) {
      entry = {
        nodeId,
        nodeName: fallbackName || `Node #${nodeId}`,
        latestChecks: [],
        failingChecks: [],
        hasFailure: false,
      };
      nodeSummaryById.set(nodeId, entry);
    } else if (fallbackName && entry.nodeName.startsWith('Node #')) {
      entry.nodeName = fallbackName;
    }
    return entry;
  };

  let passingLatestChecks = 0;
  let failingLatestChecks = 0;

  for (const check of latestChecks) {
    const entry = ensureSummary(check.node_id, check.node_name);
    entry.latestChecks.push(check);
    if (check.ok) {
      passingLatestChecks += 1;
    } else {
      failingLatestChecks += 1;
      entry.failingChecks.push(check);
      entry.hasFailure = true;
    }
  }

  const failingNodes: NodeFailingIPSummary[] = [];
  for (const summary of nodeSummaryById.values()) {
    if (!summary.hasFailure) continue;
    const familiesSet = new Set<Schemas['IPFamily']>();
    let latestFailedAt = '';
    for (const check of summary.failingChecks) {
      familiesSet.add(check.family);
      if (!latestFailedAt || compareIsoDesc(check.checked_at, latestFailedAt, 0, 0) < 0) {
        latestFailedAt = check.checked_at;
      }
    }
    failingNodes.push({
      nodeId: summary.nodeId,
      nodeName: summary.nodeName,
      failingFamilies: Array.from(familiesSet).sort(),
      latestFailedAt,
    });
  }

  failingNodes.sort((a, b) => compareIsoDesc(a.latestFailedAt, b.latestFailedAt, b.nodeId, a.nodeId));

  const totalLatestChecks = latestChecks.length;
  const healthPct =
    totalLatestChecks > 0 ? Math.round((passingLatestChecks / totalLatestChecks) * 100) : null;

  return {
    latestChecks,
    totalLatestChecks,
    passingLatestChecks,
    failingLatestChecks,
    healthPct,
    failingNodes,
    nodeSummaryById,
  };
}

export interface ParsedIpApiError {
  status?: number;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

export function extractIpApiError(err: unknown): ParsedIpApiError {
  if (typeof err === 'object' && err !== null && 'error' in err && typeof err.error === 'string') {
    const rec = err as {
      status?: unknown;
      code?: unknown;
      error: string;
      retryAfterSec?: unknown;
    };
    return {
      status: typeof rec.status === 'number' ? rec.status : undefined,
      code: typeof rec.code === 'string' ? rec.code : undefined,
      message: rec.error,
      retryAfterSec: typeof rec.retryAfterSec === 'number' ? rec.retryAfterSec : null,
    };
  }
  if (err instanceof Error) {
    return { message: err.message };
  }
  return { message: 'Unexpected request error' };
}
