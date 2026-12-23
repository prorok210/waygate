import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';

let nextId = 10;
let profiles: Schemas['RoutingProfileDTO'][] = [
  {
    id: 1,
    name: 'split-gateway-a',
    core_type: 'xray',
    description: 'Route selected geosites via external WireGuard gateway',
    rules: [
      {
        name: 'gw-split',
        action: 'gateway',
        domains: ['domain:example.com'],
        ips: ['198.51.100.0/24'],
        gateway_id: 1,
      },
      { name: 'block-ads', action: 'block', domains: ['geosite:category-ads'] },
    ],
    enabled: true,
    bound_nodes: 1,
    created_at: '2026-12-20T10:00:00Z',
    updated_at: '2026-12-20T10:00:00Z',
  },
  {
    id: 2,
    name: 'edge-l4-guard',
    core_type: 'haproxy',
    description: 'Rate-limit and drop scanner subnets on L4 edge',
    rules: [
      {
        name: 'rate-limit',
        action: 'rate_limit',
        max_conn: 100,
        rate_limit_per_sec: 20,
        rate_limit_window_sec: 10,
      },
      { name: 'deny-cidrs', action: 'reject', source_cidrs: ['203.0.113.0/24'] },
    ],
    enabled: true,
    bound_nodes: 0,
    created_at: '2026-12-21T12:00:00Z',
    updated_at: '2026-12-21T12:00:00Z',
  },
];

const bindingsByNode = new Map<number, Schemas['NodeRoutingProfileBindingDTO'][]>([
  [1, [{ profile_id: 1, priority: 10 }]],
]);

function recomputeBoundCounts() {
  for (const p of profiles) {
    let count = 0;
    for (const list of bindingsByNode.values()) {
      if (list.some((b) => b.profile_id === p.id)) count += 1;
    }
    p.bound_nodes = count;
  }
}

export const routingProfileHandlers = [
  http.get('*/api/v1/routing-profiles', () => {
    recomputeBoundCounts();
    return HttpResponse.json({ items: profiles });
  }),
  http.get('*/api/v1/routing-profiles/:id', ({ params }) => {
    recomputeBoundCounts();
    const id = Number(params.id);
    const found = profiles.find((p) => p.id === id);
    if (!found) {
      return HttpResponse.json({ code: 'not_found', error: 'routing profile not found' }, { status: 404 });
    }
    return HttpResponse.json(found);
  }),
  http.post('*/api/v1/routing-profiles', async ({ request }) => {
    const body = (await request.json()) as Schemas['CreateRoutingProfileRequest'];
    const now = new Date().toISOString();
    const created: Schemas['RoutingProfileDTO'] = {
      id: nextId++,
      name: body.name,
      core_type: body.core_type,
      description: body.description ?? '',
      rules: body.rules ?? [],
      enabled: body.enabled ?? true,
      bound_nodes: 0,
      created_at: now,
      updated_at: now,
    };
    profiles = [...profiles, created];
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('*/api/v1/routing-profiles/:id', async ({ params, request }) => {
    const id = Number(params.id);
    const idx = profiles.findIndex((p) => p.id === id);
    if (idx < 0) {
      return HttpResponse.json({ code: 'not_found', error: 'routing profile not found' }, { status: 404 });
    }
    const body = (await request.json()) as Schemas['PatchRoutingProfileRequest'];
    const updated: Schemas['RoutingProfileDTO'] = {
      ...profiles[idx]!,
      ...(body.name !== undefined ? { name: body.name } : {}),
      ...(body.core_type !== undefined ? { core_type: body.core_type } : {}),
      ...(body.description !== undefined ? { description: body.description } : {}),
      ...(body.rules !== undefined ? { rules: body.rules } : {}),
      ...(body.enabled !== undefined ? { enabled: body.enabled } : {}),
      updated_at: new Date().toISOString(),
    };
    profiles = profiles.map((p, i) => (i === idx ? updated : p));
    recomputeBoundCounts();
    return HttpResponse.json(updated);
  }),
  http.delete('*/api/v1/routing-profiles/:id', ({ params }) => {
    recomputeBoundCounts();
    const id = Number(params.id);
    const found = profiles.find((p) => p.id === id);
    if (!found) {
      return HttpResponse.json({ code: 'not_found', error: 'routing profile not found' }, { status: 404 });
    }
    if (found.bound_nodes > 0) {
      return HttpResponse.json(
        { code: 'conflict', error: 'routing profile is bound to one or more nodes' },
        { status: 409 },
      );
    }
    profiles = profiles.filter((p) => p.id !== id);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get('*/api/v1/nodes/:id/routing-profiles', ({ params }) => {
    const nodeId = Number(params.id);
    return HttpResponse.json({ items: bindingsByNode.get(nodeId) ?? [] });
  }),
  http.put('*/api/v1/nodes/:id/routing-profiles', async ({ params, request }) => {
    const nodeId = Number(params.id);
    const body = (await request.json()) as Schemas['ReplaceNodeRoutingProfilesRequest'];
    bindingsByNode.set(nodeId, body.bindings ?? []);
    recomputeBoundCounts();
    return HttpResponse.json({ items: body.bindings ?? [] });
  }),
];
