import type { IPCheckDTO, IPRotationDTO } from '@/api/types';

function makeIpCheck(
  id: number,
  nodeId: number,
  nodeName: string,
  family: IPCheckDTO['family'],
  ip: string,
  ok: boolean,
  rttMs: number,
  detail: string,
  checkedAt: string,
): IPCheckDTO {
  return {
    id,
    node_id: nodeId,
    node_name: nodeName,
    family,
    ip,
    port: 443,
    ok,
    rtt_ms: rttMs,
    detail,
    checked_at: checkedAt,
  };
}

export const MOCK_IP_CHECKS: IPCheckDTO[] = [
  makeIpCheck(
    704,
    1,
    'core-de-02',
    'ipv6',
    '2001:db8::10',
    true,
    19,
    'IPv6 TLS handshake verified',
    '2026-12-02T14:58:02Z',
  ),
  makeIpCheck(
    701,
    1,
    'core-de-02',
    'ipv4',
    '192.0.2.10',
    true,
    14,
    'TLS handshake verified',
    '2026-12-02T14:58:00Z',
  ),
  makeIpCheck(
    702,
    2,
    'edge-eu-01',
    'ipv4',
    '198.51.100.42',
    true,
    11,
    'L4 SNI passthrough reachable',
    '2026-12-02T14:58:05Z',
  ),
  makeIpCheck(
    703,
    3,
    'exit-us-03',
    'ipv4',
    '203.0.113.77',
    false,
    0,
    'TCP dial timeout after 3000ms',
    '2026-12-02T14:58:10Z',
  ),
];

export const MOCK_IP_ROTATIONS: IPRotationDTO[] = [
  {
    id: 801,
    node_id: 3,
    node_name: 'exit-us-03',
    provider_id: 1,
    state: 'verifying',
    old_ipv4: '203.0.113.77',
    new_ipv4: '203.0.113.88',
    old_ipv6: '2001:db8::77',
    new_ipv6: '2001:db8::88',
    error: '',
    plan: { allocate_ipv4: false, domain: 'exit-us-03.example.com', checkpoint: 'cutover_done' },
    rollback: { prior_ipv4: '203.0.113.77', prior_ipv6: '2001:db8::77' },
    created_at: '2026-12-02T14:35:00Z',
    updated_at: '2026-12-02T14:56:00Z',
  },
];
