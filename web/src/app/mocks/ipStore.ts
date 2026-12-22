import type { Schemas } from '@/api/types';
import { MOCK_IP_CHECKS } from './fixturesOps';
import { getMockNode, listMockNodes } from './nodeStore';

let checkSeq = 750;
let mockChecks: Schemas['IPCheckDTO'][] = MOCK_IP_CHECKS.map((c) => ({ ...c }));

export function resetMockIpStore(): void {
  checkSeq = 750;
  mockChecks = MOCK_IP_CHECKS.map((c) => ({ ...c }));
}

export function listMockIpChecks(params?: { nodeId?: number; limit?: number }): Schemas['IPCheckDTO'][] {
  const filtered = params?.nodeId ? mockChecks.filter((c) => c.node_id === params.nodeId) : [...mockChecks];
  const sorted = [...filtered].sort((a, b) => b.id - a.id);
  return params?.limit && params.limit > 0 ? sorted.slice(0, params.limit) : sorted;
}

export function runMockIpChecks(nodeId?: number): Schemas['IPCheckDTO'][] {
  const targets = nodeId
    ? (() => {
        const node = getMockNode(nodeId);
        return node ? [node] : [];
      })()
    : listMockNodes().filter((n) => n.enabled);

  const created: Schemas['IPCheckDTO'][] = [];
  const now = new Date().toISOString();
  for (const node of targets) {
    if (!node.public_ipv4 && !node.public_ipv6) continue;
    if (node.public_ipv4) {
      checkSeq += 1;
      const item: Schemas['IPCheckDTO'] = {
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
      const item: Schemas['IPCheckDTO'] = {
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
