import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import { listMockChains } from './chainStore';
import { STORY_NOW } from './fixtures';
import {
  MOCK_ACCESS_GROUPS,
  MOCK_GATEWAYS,
  MOCK_SUBSCRIPTION_DEVICES,
  MOCK_SUBSCRIPTIONS,
  MOCK_USERS,
} from './fixturesEntities';
import { mockNotFound, parseMockId } from './handlerUtils';
import { listMockNodes } from './nodeStore';

let accessGroupsState: Schemas['AccessGroupDTO'][] = structuredClone(MOCK_ACCESS_GROUPS);
let devicesState: Record<number, Schemas['SubscriptionDeviceDTO'][]> =
  structuredClone(MOCK_SUBSCRIPTION_DEVICES);
let nextGroupId = 10;

const MOCK_IP_HISTORY_BY_SUB: Record<number, Schemas['SubscriptionIPHistoryEntryDTO'][]> = {
  1: [
    {
      id: 101,
      subscription_id: 1,
      subscription_name: 'macbook-pro',
      ip: '198.51.100.42',
      last_node_id: 1,
      last_node_name: 'eu-relay-01',
      first_seen_at: '2026-11-28T08:15:00Z',
      last_seen_at: STORY_NOW,
      seen_count: 18,
      online: true,
    },
    {
      id: 102,
      subscription_id: 1,
      subscription_name: 'macbook-pro',
      ip: '2001:db8::42',
      last_node_id: 2,
      last_node_name: 'de-exit-01',
      first_seen_at: '2026-11-25T11:30:00Z',
      last_seen_at: '2026-12-01T19:45:00Z',
      seen_count: 4,
      online: false,
    },
  ],
  2: [
    {
      id: 201,
      subscription_id: 2,
      subscription_name: 'iphone-16',
      ip: '192.0.2.10',
      last_node_id: 1,
      last_node_name: 'eu-relay-01',
      first_seen_at: '2026-11-29T07:00:00Z',
      last_seen_at: STORY_NOW,
      seen_count: 6,
      online: true,
    },
  ],
};

export function resetMockPR11Store() {
  accessGroupsState = structuredClone(MOCK_ACCESS_GROUPS);
  devicesState = structuredClone(MOCK_SUBSCRIPTION_DEVICES);
  nextGroupId = 10;
}

export const pr11Handlers = [
  http.get('/api/v1/access-groups', () => HttpResponse.json({ items: accessGroupsState })),
  http.get('/api/v1/access-groups/:id', ({ params }) => {
    const g = accessGroupsState.find((item) => item.id === parseMockId(params.id));
    return g ? HttpResponse.json(g) : mockNotFound('access group');
  }),
  http.post('/api/v1/access-groups', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateAccessGroupRequest']>;
    const name = (body.name ?? '').trim();
    if (!name) {
      return HttpResponse.json({ code: 'bad_request', error: 'name is required' }, { status: 400 });
    }
    if (accessGroupsState.some((g) => g.name.toLowerCase() === name.toLowerCase())) {
      return HttpResponse.json(
        { code: 'conflict', error: 'access group name already exists' },
        { status: 409 },
      );
    }
    const created: Schemas['AccessGroupDTO'] = {
      id: nextGroupId++,
      name,
      description: body.description ?? '',
      default_traffic_limit_bytes: body.default_traffic_limit_bytes ?? 0,
      default_reset_strategy: body.default_reset_strategy ?? 'none',
      chain_ids: body.chain_ids ?? [],
      subscription_count: 0,
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    accessGroupsState = [...accessGroupsState, created];
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/access-groups/:id', async ({ params, request }) => {
    const id = parseMockId(params.id);
    const idx = accessGroupsState.findIndex((g) => g.id === id);
    if (idx < 0) return mockNotFound('access group');
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['PatchAccessGroupRequest']>;
    const current = accessGroupsState[idx]!;
    const updated: Schemas['AccessGroupDTO'] = {
      ...current,
      ...(body.name !== undefined ? { name: body.name.trim() } : {}),
      ...(body.description !== undefined ? { description: body.description } : {}),
      ...(body.default_traffic_limit_bytes !== undefined
        ? { default_traffic_limit_bytes: body.default_traffic_limit_bytes }
        : {}),
      ...(body.default_reset_strategy !== undefined
        ? { default_reset_strategy: body.default_reset_strategy }
        : {}),
      ...(body.chain_ids !== undefined ? { chain_ids: body.chain_ids } : {}),
      updated_at: STORY_NOW,
    };
    accessGroupsState = accessGroupsState.map((g, i) => (i === idx ? updated : g));
    return HttpResponse.json(updated);
  }),
  http.delete('/api/v1/access-groups/:id', ({ params }) => {
    const id = parseMockId(params.id);
    const target = accessGroupsState.find((g) => g.id === id);
    if (!target) return mockNotFound('access group');
    if (target.subscription_count > 0) {
      return HttpResponse.json(
        { code: 'conflict', error: 'access group is still assigned to subscriptions' },
        { status: 409 },
      );
    }
    accessGroupsState = accessGroupsState.filter((g) => g.id !== id);
    return HttpResponse.json({ ok: true });
  }),
  http.post('/api/v1/subscriptions/bulk', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['BulkSubscriptionsRequest']>;
    const ids = body.subscription_ids ?? [];
    if (ids.length === 0 || ids.length > 200) {
      return HttpResponse.json(
        { code: 'bad_request', error: 'subscription_ids must contain 1..200 IDs' },
        { status: 400 },
      );
    }
    return HttpResponse.json({
      action: body.action ?? 'reset_traffic',
      updated_count: ids.length,
      subscription_ids: ids,
    });
  }),
  http.get('/api/v1/subscriptions/:id/ip-history', ({ params, request }) => {
    const id = parseMockId(params.id);
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === id);
    if (!sub) return mockNotFound('subscription');
    const url = new URL(request.url);
    const limit = Math.min(
      200,
      Math.max(1, Number.parseInt(url.searchParams.get('limit') ?? '50', 10) || 50),
    );
    const offset = Math.max(0, Number.parseInt(url.searchParams.get('offset') ?? '0', 10) || 0);
    const all = MOCK_IP_HISTORY_BY_SUB[id] ?? [];
    return HttpResponse.json({ items: all.slice(offset, offset + limit), total: all.length });
  }),
  http.get('/api/v1/users/:id/ip-history', ({ params, request }) => {
    const id = parseMockId(params.id);
    const user = MOCK_USERS.find((u) => u.id === id);
    if (!user) return mockNotFound('user');
    const url = new URL(request.url);
    const limit = Math.min(
      200,
      Math.max(1, Number.parseInt(url.searchParams.get('limit') ?? '50', 10) || 50),
    );
    const offset = Math.max(0, Number.parseInt(url.searchParams.get('offset') ?? '0', 10) || 0);
    const subIds = new Set(MOCK_SUBSCRIPTIONS.filter((s) => s.user_id === id).map((s) => s.id));
    const all = Object.entries(MOCK_IP_HISTORY_BY_SUB)
      .filter(([subId]) => subIds.has(Number(subId)))
      .flatMap(([, entries]) => entries);
    return HttpResponse.json({ items: all.slice(offset, offset + limit), total: all.length });
  }),
  http.get('/api/v1/subscriptions/:id/devices', ({ params }) => {
    const id = parseMockId(params.id);
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === id);
    if (!sub) return mockNotFound('subscription');
    return HttpResponse.json({
      items: devicesState[id] ?? [],
      max_devices: sub.max_devices ?? 0,
      hwid_mode: sub.hwid_mode ?? 'off',
    });
  }),
  http.delete('/api/v1/subscriptions/:id/devices/:deviceId', ({ params }) => {
    const subId = parseMockId(params.id);
    const devId = parseMockId(params.deviceId);
    const list = devicesState[subId] ?? [];
    if (!list.some((d) => d.id === devId)) return mockNotFound('device');
    devicesState = { ...devicesState, [subId]: list.filter((d) => d.id !== devId) };
    return HttpResponse.json({ ok: true });
  }),
  http.get('/api/v1/search', ({ request }) => {
    const url = new URL(request.url);
    const q = (url.searchParams.get('q') ?? '').trim().toLowerCase();
    const limit = Math.min(20, Math.max(1, Number.parseInt(url.searchParams.get('limit') ?? '8', 10) || 8));
    if (!q) {
      return HttpResponse.json({
        query: '',
        nodes: [],
        chains: [],
        gateways: [],
        users: [],
        subscriptions: [],
      });
    }
    const nodes = listMockNodes()
      .filter(
        (n) =>
          n.name.toLowerCase().includes(q) ||
          n.public_ipv4.toLowerCase().includes(q) ||
          n.public_domain.toLowerCase().includes(q) ||
          (n.core_type ?? '').toLowerCase().includes(q),
      )
      .slice(0, limit)
      .map((n) => ({
        id: n.id,
        name: n.name,
        endpoint: n.public_ipv4 || n.public_domain || n.agent_addr,
        core_type: n.core_type,
        enabled: n.enabled,
      }));
    const chains = listMockChains()
      .filter((c) => c.name.toLowerCase().includes(q) || c.label.toLowerCase().includes(q))
      .slice(0, limit)
      .map((c) => ({
        id: c.id,
        name: c.name,
        label: c.label,
        entry_port: c.entry_port,
        hop_count: c.hops.length,
        enabled: c.enabled,
      }));
    const gateways = MOCK_GATEWAYS.filter(
      (g) =>
        g.name.toLowerCase().includes(q) ||
        g.protocol.toLowerCase().includes(q) ||
        g.last_probe_egress_ip.toLowerCase().includes(q),
    )
      .slice(0, limit)
      .map((g) => ({
        id: g.id,
        name: g.name,
        protocol: g.protocol,
        endpoint: g.last_probe_egress_ip,
      }));
    const users = MOCK_USERS.filter(
      (u) => u.username.toLowerCase().includes(q) || u.display_name.toLowerCase().includes(q),
    )
      .slice(0, limit)
      .map((u) => ({
        id: u.id,
        username: u.username,
        display_name: u.display_name,
        status: u.status,
      }));
    const subscriptions = MOCK_SUBSCRIPTIONS.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.username.toLowerCase().includes(q) ||
        s.xray_email.toLowerCase().includes(q),
    )
      .slice(0, limit)
      .map((s) => ({
        id: s.id,
        user_id: s.user_id,
        username: s.username,
        name: s.name,
        status: s.status,
      }));
    return HttpResponse.json({ query: q, nodes, chains, gateways, users, subscriptions });
  }),
  http.post('/api/v1/chains/validate', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['ValidateChainRequest']>;
    const hops = body.hops ?? [];
    const issues: Schemas['ChainValidationIssueDTO'][] = [];
    if (hops.length === 0) {
      issues.push({
        severity: 'error',
        code: 'empty_hops',
        message: 'hops must contain at least 1 entry',
        field: 'hops',
        hop_index: null,
      });
    } else if (body.egress_mode === 'direct' && hops.length === 1) {
      issues.push({
        severity: 'warning',
        code: 'single_hop_direct',
        message: 'single-hop direct egress has no relay or backup hop',
        field: 'hops',
        hop_index: null,
      });
    }
    return HttpResponse.json({
      valid: !issues.some((i) => i.severity === 'error'),
      issues,
    });
  }),
];

export function mockSubFormats(url: string) {
  return {
    html: `${url}?format=html`,
    vless: `${url}?format=vless`,
    clash: `${url}?format=clash`,
    singbox: `${url}?format=singbox`,
    json: `${url}?format=json`,
  };
}
