import type { IPCheckDTO, IPFamily, IPRotationDTO, IPRotationState } from '@/api/types';

export type CheckOkFilter = 'all' | 'ok' | 'failed';

export const IP_ROTATION_STATES: readonly IPRotationState[] = [
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'completed',
  'rolling_back',
  'rolled_back',
  'failed',
] as const;

export const NON_TERMINAL_ROTATION_STATES = new Set<IPRotationState>([
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'rolling_back',
]);

export const ROLLBACK_ALLOWED_STATES = new Set<IPRotationState>([
  'cutting_over',
  'verifying',
  'failed',
  'rolling_back',
]);

export type RotationStepStatus = 'completed' | 'current' | 'upcoming' | 'failed' | 'rolled_back';

export interface RotationStepState {
  number: 1 | 2 | 3 | 4 | 5;
  status: RotationStepStatus;
}

export function buildRotationStepStates(state: IPRotationState): RotationStepState[] {
  const numbers: Array<1 | 2 | 3 | 4 | 5> = [1, 2, 3, 4, 5];
  const statusFor = (num: number): RotationStepStatus => {
    switch (state) {
      case 'planned':
        if (num === 1) return 'completed';
        if (num === 2) return 'current';
        return 'upcoming';
      case 'gated':
      case 'cutting_over':
        if (num <= 2) return 'completed';
        if (num === 3) return 'current';
        return 'upcoming';
      case 'verifying':
        if (num <= 3) return 'completed';
        if (num === 4) return 'current';
        return 'upcoming';
      case 'completed':
        return 'completed';
      case 'failed':
        if (num <= 3) return 'completed';
        if (num === 4) return 'failed';
        return 'upcoming';
      case 'rolling_back':
      case 'rolled_back':
        if (num <= 3) return 'completed';
        if (num === 4) return 'rolled_back';
        return 'upcoming';
    }
  };
  return numbers.map((number) => ({ number, status: statusFor(number) }));
}

export function parseNodeIdParam(raw: string | null): number | undefined {
  if (!raw) return undefined;
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

export function parseRotationIdParam(raw: string | null): number | undefined {
  return parseNodeIdParam(raw);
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
  failingFamilies: IPFamily[];
  latestFailedAt: string;
}

export interface NodeIPStatusSummary {
  nodeId: number;
  nodeName: string;
  latestChecks: IPCheckDTO[];
  failingChecks: IPCheckDTO[];
  hasFailure: boolean;
  activeRotation: IPRotationDTO | null;
}

export interface ClusterIPSummary {
  latestChecks: IPCheckDTO[];
  totalLatestChecks: number;
  passingLatestChecks: number;
  failingLatestChecks: number;
  healthPct: number | null;
  failingNodes: NodeFailingIPSummary[];
  activeRotations: IPRotationDTO[];
  nodeSummaryById: Map<number, NodeIPStatusSummary>;
}

/**
 * Computes per-node latest IP check status (deduped by node + family) and active rotations.
 */
export function summarizeClusterIPStatus(
  checks: readonly IPCheckDTO[],
  rotations: readonly IPRotationDTO[],
): ClusterIPSummary {
  const latestByNodeFamily = new Map<string, IPCheckDTO>();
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

  const activeRotations = rotations
    .filter((r) => NON_TERMINAL_ROTATION_STATES.has(r.state))
    .sort((a, b) => compareIsoDesc(a.updated_at, b.updated_at, a.id, b.id));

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
        activeRotation: null,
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

  for (const rot of activeRotations) {
    const entry = ensureSummary(rot.node_id, rot.node_name);
    if (!entry.activeRotation) {
      entry.activeRotation = rot;
    }
  }

  const failingNodes: NodeFailingIPSummary[] = [];
  for (const summary of nodeSummaryById.values()) {
    if (!summary.hasFailure) continue;
    const familiesSet = new Set<IPFamily>();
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
    activeRotations,
    nodeSummaryById,
  };
}

export function findActiveRotation(rotations: readonly IPRotationDTO[]): IPRotationDTO | null {
  const active = rotations
    .filter((r) => NON_TERMINAL_ROTATION_STATES.has(r.state))
    .sort((a, b) => compareIsoDesc(a.updated_at, b.updated_at, a.id, b.id));
  return active[0] ?? null;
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
