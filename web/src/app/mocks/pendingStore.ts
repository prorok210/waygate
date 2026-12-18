import type { ClusterApplyResponse, ClusterPendingChangesResponse, ClusterPendingNodeDTO } from '@/api/types';
import { getMockNode, listMockNodes } from './nodeStore';

let pendingReasonByNodeId = new Map<
  number,
  { reason: 'not_applied' | 'config_changed'; last_error?: string }
>();
let applyFailureMessage: string | null = null;

function isSupportedMockCore(rawCore: string | undefined): rawCore is 'xray' | 'haproxy' | 'singbox' {
  return rawCore === 'xray' || rawCore === 'haproxy' || rawCore === 'singbox';
}

function buildPendingNode(
  nodeId: number,
  entry: { reason: 'not_applied' | 'config_changed'; last_error?: string },
): ClusterPendingNodeDTO | null {
  const node = getMockNode(nodeId);
  if (!node || !node.enabled) return null;
  const rawCore = (node.core_type ?? '').trim().toLowerCase();
  if (!isSupportedMockCore(rawCore)) {
    return null;
  }
  const coreType = rawCore;
  const restartMode: ClusterPendingNodeDTO['restart_mode'] =
    coreType === 'haproxy' ? 'reload_graceful' : coreType === 'singbox' ? 'reload_disruptive' : 'restart';
  return {
    node_id: node.id,
    node_name: node.name,
    core_type: coreType,
    restart_mode: restartMode,
    disruptive: restartMode !== 'reload_graceful',
    reason: entry.reason,
    ...(entry.last_error ? { last_error: entry.last_error } : {}),
  };
}

export function resetMockPendingStore(): void {
  pendingReasonByNodeId = new Map();
  applyFailureMessage = null;
}

export function setMockClusterApplyError(message: string | null): void {
  applyFailureMessage = message;
}

export function markMockNodesPending(
  nodeIds: readonly number[],
  reason: 'not_applied' | 'config_changed' = 'config_changed',
): void {
  for (const id of nodeIds) {
    if (!Number.isFinite(id) || id <= 0) continue;
    const prev = pendingReasonByNodeId.get(id);
    pendingReasonByNodeId.set(id, {
      reason: prev?.reason ?? reason,
      ...(prev?.last_error ? { last_error: prev.last_error } : {}),
    });
  }
}

export function markAllEnabledMockNodesPending(
  reason: 'not_applied' | 'config_changed' = 'config_changed',
): void {
  const enabledIds = listMockNodes(true)
    .filter((n) => isSupportedMockCore((n.core_type ?? '').trim().toLowerCase()))
    .map((n) => n.id);
  markMockNodesPending(enabledIds, reason);
}

export function clearMockNodePending(nodeId: number): void {
  pendingReasonByNodeId.delete(nodeId);
}

export function isMockNodePending(nodeId: number): boolean {
  return pendingReasonByNodeId.has(nodeId);
}

export function getMockClusterPending(): ClusterPendingChangesResponse {
  const nodes: ClusterPendingNodeDTO[] = [];
  for (const [nodeId, entry] of pendingReasonByNodeId.entries()) {
    const built = buildPendingNode(nodeId, entry);
    if (built) nodes.push(built);
  }
  const disruptiveCount = nodes.filter((n) => n.disruptive).length;
  return {
    has_pending: nodes.length > 0,
    pending_count: nodes.length,
    disruptive_count: disruptiveCount,
    nodes,
  };
}

export function applyMockClusterPending():
  { ok: true; data: ClusterApplyResponse } | { ok: false; status: number; code: string; error: string } {
  const current = getMockClusterPending();
  if (applyFailureMessage) {
    const first = current.nodes[0];
    if (first) {
      pendingReasonByNodeId.set(first.node_id, {
        reason: first.reason,
        last_error: applyFailureMessage,
      });
    }
    return {
      ok: false,
      status: 502,
      code: 'reconcile_failed',
      error: applyFailureMessage,
    };
  }
  const appliedNodes = current.nodes.map((n) => n.node_id);
  pendingReasonByNodeId.clear();
  return {
    ok: true,
    data: {
      applied_nodes: appliedNodes,
      applied_count: appliedNodes.length,
      pending: getMockClusterPending(),
    },
  };
}
