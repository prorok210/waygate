import type { IPCheckDTO, IPRotationDTO, IPRotationState, PlanRotationRequest } from '@/api/types';
import { STORY_NOW } from './fixtures';
import { MOCK_IP_CHECKS, MOCK_IP_ROTATIONS } from './fixturesOps';
import { getMockNode, listMockNodes, patchMockNode } from './nodeStore';

const ACTIVE_ROTATION_STATES = new Set<IPRotationState>([
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'rolling_back',
]);

let checkSeq = 750;
let rotationSeq = 850;
let mockChecks: IPCheckDTO[] = MOCK_IP_CHECKS.map((c) => ({ ...c }));
let mockRotations: IPRotationDTO[] = MOCK_IP_ROTATIONS.map((r) => ({ ...r }));

export function resetMockIpStore(): void {
  checkSeq = 750;
  rotationSeq = 850;
  mockChecks = MOCK_IP_CHECKS.map((c) => ({ ...c }));
  mockRotations = MOCK_IP_ROTATIONS.map((r) => ({ ...r }));
}

export function listMockIpChecks(params?: { nodeId?: number; limit?: number }): IPCheckDTO[] {
  const filtered = params?.nodeId ? mockChecks.filter((c) => c.node_id === params.nodeId) : [...mockChecks];
  const sorted = [...filtered].sort((a, b) => b.id - a.id);
  return params?.limit && params.limit > 0 ? sorted.slice(0, params.limit) : sorted;
}

export function runMockIpChecks(nodeId?: number): IPCheckDTO[] {
  const targets = nodeId
    ? (() => {
        const node = getMockNode(nodeId);
        return node ? [node] : [];
      })()
    : listMockNodes().filter((n) => n.enabled);

  const created: IPCheckDTO[] = [];
  const now = new Date().toISOString();
  for (const node of targets) {
    if (!node.public_ipv4 && !node.public_ipv6) continue;
    if (node.public_ipv4) {
      checkSeq += 1;
      const item: IPCheckDTO = {
        id: checkSeq,
        node_id: node.id,
        node_name: node.name,
        family: 'ipv4',
        ip: node.public_ipv4,
        port: node.direct_port || 443,
        ok: true,
        rtt_ms: 12 + node.id,
        detail: 'TLS handshake verified',
        checked_at: now,
      };
      created.push(item);
    }
    if (node.publish_ipv6 && node.public_ipv6) {
      checkSeq += 1;
      const item: IPCheckDTO = {
        id: checkSeq,
        node_id: node.id,
        node_name: node.name,
        family: 'ipv6',
        ip: node.public_ipv6,
        port: node.direct_port || 443,
        ok: true,
        rtt_ms: 16 + node.id,
        detail: 'IPv6 TLS handshake verified',
        checked_at: now,
      };
      created.push(item);
    }
  }
  mockChecks = [...created, ...mockChecks];
  return created;
}

export function listMockIpRotations(params?: { nodeId?: number; limit?: number }): IPRotationDTO[] {
  const filtered = params?.nodeId
    ? mockRotations.filter((r) => r.node_id === params.nodeId)
    : [...mockRotations];
  const sorted = [...filtered].sort((a, b) => b.id - a.id);
  return params?.limit && params.limit > 0 ? sorted.slice(0, params.limit) : sorted;
}

export function hasMockActiveRotation(nodeId: number): IPRotationDTO | null {
  return mockRotations.find((r) => r.node_id === nodeId && ACTIVE_ROTATION_STATES.has(r.state)) ?? null;
}

export function planMockIpRotation(body: Partial<PlanRotationRequest>): {
  rotation?: IPRotationDTO;
  error?: { status: number; code: string; error: string };
} {
  const nodeId = body.node_id ?? 0;
  const node = getMockNode(nodeId);
  if (!node) {
    return { error: { status: 404, code: 'not_found', error: 'node not found' } };
  }
  const active = hasMockActiveRotation(node.id);
  if (active) {
    return {
      error: {
        status: 409,
        code: 'conflict',
        error: `active IP rotation #${active.id} is already in progress for node ${node.name}`,
      },
    };
  }

  const newIpv4 = (body.new_ipv4 ?? '').trim() || (body.allocate_ipv4 ? '203.0.113.199' : '');
  const newIpv6 = (body.new_ipv6 ?? '').trim() || (body.allocate_ipv6 ? '2001:db8::199' : '');
  if (!newIpv4 && !newIpv6) {
    return {
      error: {
        status: 400,
        code: 'bad_request',
        error: 'new_ipv4, new_ipv6, allocate_ipv4, or allocate_ipv6 is required',
      },
    };
  }

  rotationSeq += 1;
  const now = new Date().toISOString() || STORY_NOW;
  const created: IPRotationDTO = {
    id: rotationSeq,
    node_id: node.id,
    node_name: node.name,
    provider_id: body.provider_id ?? null,
    state: 'planned',
    old_ipv4: node.public_ipv4,
    new_ipv4: newIpv4,
    old_ipv6: node.public_ipv6,
    new_ipv6: newIpv6,
    error: '',
    plan: {
      allocate_ipv4: Boolean(body.allocate_ipv4),
      allocate_ipv6: Boolean(body.allocate_ipv6),
      dns_provider_id: body.dns_provider_id ?? null,
      domain: (body.domain ?? '').trim(),
    },
    rollback: null,
    created_at: now,
    updated_at: now,
  };
  mockRotations = [created, ...mockRotations];
  return { rotation: created };
}

export function stepMockIpRotation(id: number, step: string): IPRotationDTO | null {
  const index = mockRotations.findIndex((r) => r.id === id);
  if (index < 0) return null;
  const current = mockRotations[index]!;
  const now = new Date().toISOString();

  let nextState: IPRotationState = current.state;
  let nextRollback = current.rollback;

  if (step === 'gate') {
    nextState = 'gated';
  } else if (step === 'cutover') {
    nextState = 'verifying';
    nextRollback = {
      prior_ipv4: current.old_ipv4,
      prior_ipv6: current.old_ipv6,
    };
    patchMockNode(current.node_id, {
      ...(current.new_ipv4 ? { public_ipv4: current.new_ipv4 } : {}),
      ...(current.new_ipv6 ? { public_ipv6: current.new_ipv6 } : {}),
    });
  } else if (step === 'verify') {
    nextState = 'completed';
    if (current.new_ipv4 || current.new_ipv6) {
      runMockIpChecks(current.node_id);
    }
  } else if (step === 'rollback') {
    nextState = 'rolled_back';
    patchMockNode(current.node_id, {
      ...(current.old_ipv4 ? { public_ipv4: current.old_ipv4 } : {}),
      ...(current.old_ipv6 ? { public_ipv6: current.old_ipv6 } : {}),
    });
  }

  const updated: IPRotationDTO = {
    ...current,
    state: nextState,
    rollback: nextRollback,
    updated_at: now,
  };
  mockRotations[index] = updated;
  return updated;
}
