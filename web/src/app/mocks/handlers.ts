import { HttpResponse, http } from 'msw';
import type {
  ChainDTO,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  ListProviderZonesRequest,
  PatchGatewayRequest,
  PatchProviderRequest,
  ProbeGatewayRequest,
  ProbeRawGatewayRequest,
  SubscriptionDTO,
  TestProviderRequest,
  UserDetailDTO,
} from '@/api/types';
import {
  MOCK_CHAINS,
  MOCK_HEALTH,
  MOCK_ME,
  MOCK_PROVIDER_CATALOG,
  MOCK_SESSIONS,
  MOCK_SUBSCRIPTIONS,
  MOCK_USERS,
  STORY_NOW,
} from './fixtures';
import { MOCK_QR_SVG } from './fixturesNodeDetail';
import { MOCK_CLOUD_SERVERS, MOCK_CLOUD_SERVERS_BY_KIND } from './fixturesProviders';
import {
  createMockGateway,
  deleteMockGateway,
  getMockGateway,
  listMockGateways,
  patchMockGateway,
  probeMockRawGateway,
  probeMockSavedGateway,
  resetMockGatewayStore,
} from './gatewayStore';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import { mirrorHandlers } from './handlersMirrors';
import { nodeHandlers } from './handlersNodes';
import {
  getMockGeneralSettings,
  opsHandlers,
  resetMockCoreInstallJobs,
  resetMockGeneralSettings,
} from './handlersOps';
import { listMockMirrors, resetMockMirrorStore } from './mirrorStore';
import { resetMockIpStore } from './ipStore';
import { listMockNodes, resetMockNodeStore } from './nodeStore';
import {
  createMockProvider,
  deleteMockProvider,
  listMockProviderZones,
  listMockProviders,
  patchMockProvider,
  resetMockProviderStore,
  testMockProviderConfig,
  testMockSavedProvider,
} from './providerStore';

export function resetMockState(): void {
  resetMockNodeStore();
  resetMockIpStore();
  resetMockCoreInstallJobs();
  resetMockGatewayStore();
  resetMockMirrorStore();
  resetMockProviderStore();
  resetMockGeneralSettings();
}

function buildMockEffectiveMirrorOrigins(): string[] {
  const settings = getMockGeneralSettings();
  const primary = settings.sub_base_url.trim().replace(/\/+$/, '').toLowerCase();
  const seen = new Set<string>();
  const origins: string[] = [];

  const pushOrigin = (raw: string) => {
    const clean = raw.trim().replace(/\/+$/, '');
    const key = clean.toLowerCase();
    if (!clean || key === primary || seen.has(key)) return;
    seen.add(key);
    origins.push(clean);
  };

  for (const m of listMockMirrors(undefined, 'active')) {
    if (m.enabled && m.url) pushOrigin(m.url);
  }
  for (const manual of settings.sub_mirror_urls) {
    pushOrigin(manual);
  }
  return origins.slice(0, 16);
}

function buildMockSubMirrorPath(origin: string, subToken: string): string {
  const rawPrefix = getMockGeneralSettings().sub_prefix.trim();
  const cleanPrefix = rawPrefix ? `/${rawPrefix.replace(/^\/+|\/+$/g, '')}` : '/sub';
  return `${origin}${cleanPrefix}/${subToken}`;
}

function enrichMockSubscription(sub: SubscriptionDTO): SubscriptionDTO {
  const mirrorUrls = buildMockEffectiveMirrorOrigins().map((origin) =>
    buildMockSubMirrorPath(origin, sub.sub_token),
  );
  return {
    ...sub,
    mirror_urls: mirrorUrls,
  };
}

const encoder = new TextEncoder();

const coreHandlers = [
  // Health & Auth
  http.get('/api/v1/health', () => HttpResponse.json(MOCK_HEALTH)),
  http.get('/api/v1/auth/me', () => HttpResponse.json(MOCK_ME)),
  http.post('/api/v1/auth/login', () =>
    HttpResponse.json({
      authenticated: true,
      totp_required: false,
      admin: MOCK_ME.admin,
      csrf_token: MOCK_ME.csrf_token,
    }),
  ),
  http.post('/api/v1/auth/totp', () =>
    HttpResponse.json({
      authenticated: true,
      totp_required: false,
      admin: MOCK_ME.admin,
      csrf_token: MOCK_ME.csrf_token,
    }),
  ),
  http.post('/api/v1/auth/logout', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/auth/change-password', () =>
    HttpResponse.json({ ok: true, csrf_token: MOCK_ME.csrf_token }),
  ),
  http.post('/api/v1/auth/totp/setup', () =>
    HttpResponse.json({
      secret: 'EXAMPLEBASE32SECRET',
      otpauth_uri:
        'otpauth://totp/Waygate:admin-ops?secret=EXAMPLEBASE32SECRET&issuer=Waygate&algorithm=SHA1&digits=6&period=30',
      qr_svg: MOCK_QR_SVG,
    }),
  ),
  http.post('/api/v1/auth/totp/enable', () =>
    HttpResponse.json({
      totp_enabled: true,
      csrf_token: MOCK_ME.csrf_token,
      recovery_codes: ['AAAA-BBBB-CCCC-DDDD', 'EEEE-FFFF-GGGG-HHHH'],
    }),
  ),
  http.post('/api/v1/auth/totp/disable', () =>
    HttpResponse.json({ totp_enabled: false, csrf_token: MOCK_ME.csrf_token }),
  ),
  http.get('/api/v1/auth/sessions', () => HttpResponse.json({ items: MOCK_SESSIONS })),
  http.delete('/api/v1/auth/sessions/:id', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/auth/sessions/revoke-others', () => HttpResponse.json({ revoked: 1 })),

  // SSE stream — open event-stream so SSEClient stays in 'live' state without reconnect errors
  http.get('/api/v1/events/stream', () => {
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode(': waygate-mock-stream-connected\n\n'));
      },
      cancel() {
        // Stream cancelled cleanly when EventSource closes.
      },
    });
    return new HttpResponse(stream, {
      status: 200,
      headers: {
        'Content-Type': 'text/event-stream; charset=utf-8',
        'Cache-Control': 'no-cache',
      },
    });
  }),

  // Gateways, Providers & Chains
  http.get('/api/v1/gateways', () => HttpResponse.json({ items: listMockGateways() })),
  http.post('/api/v1/gateways/probe', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<ProbeRawGatewayRequest>;
    const res = probeMockRawGateway(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.get('/api/v1/gateways/:id', ({ params }) => {
    const gw = getMockGateway(parseId(params.id));
    return gw ? HttpResponse.json(gw) : notFound('gateway');
  }),
  http.post('/api/v1/gateways', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateGatewayRequest>;
    const res = createMockGateway(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.patch('/api/v1/gateways/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<PatchGatewayRequest>;
    const res = patchMockGateway(parseId(params.id), body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.delete('/api/v1/gateways/:id', ({ params }) =>
    deleteMockGateway(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('gateway'),
  ),
  http.post('/api/v1/gateways/:id/probe', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<ProbeGatewayRequest>;
    const res = probeMockSavedGateway(parseId(params.id), body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.get('/api/v1/providers/catalog', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category');
    const items = category
      ? MOCK_PROVIDER_CATALOG.filter((c) => c.category === category)
      : MOCK_PROVIDER_CATALOG;
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/providers', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category');
    return HttpResponse.json({ items: listMockProviders(category) });
  }),
  http.post('/api/v1/providers', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateProviderRequest>;
    const res = createMockProvider(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/test', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<TestProviderRequest>;
    const res = testMockProviderConfig(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/zones', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<ListProviderZonesRequest>;
    const res = listMockProviderZones(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.patch('/api/v1/providers/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<PatchProviderRequest>;
    const res = patchMockProvider(parseId(params.id), body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/:id/test', ({ params }) => {
    const res = testMockSavedProvider(parseId(params.id));
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.get('/api/v1/providers/:id/servers', ({ params }) => {
    const id = parseId(params.id);
    const prov = listMockProviders().find((p) => p.id === id);
    if (!prov) return notFound('provider');
    const desc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === prov.kind);
    if (!desc?.capabilities.can_discover_servers) {
      return HttpResponse.json(
        { code: 'discovery_unsupported', error: 'provider does not support server discovery' },
        { status: 400 },
      );
    }
    const rawServers = MOCK_CLOUD_SERVERS[id] ?? MOCK_CLOUD_SERVERS_BY_KIND[prov.kind] ?? [];
    const boundByServerId = new Map<string, { id: number; name: string }>();
    for (const node of listMockNodes()) {
      if (node.ip_provider_id !== id) continue;
      const sid = (node.ip_provider_meta?.server_id ?? '').trim();
      if (sid && !boundByServerId.has(sid)) {
        boundByServerId.set(sid, { id: node.id, name: node.name });
      }
    }
    return HttpResponse.json({
      items: rawServers.map((srv) => {
        const bound = boundByServerId.get(srv.id);
        return bound ? { ...srv, bound_node_id: bound.id, bound_node_name: bound.name } : { ...srv };
      }),
    });
  }),
  http.delete('/api/v1/providers/:id', ({ params }) =>
    deleteMockProvider(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('provider'),
  ),
  http.get('/api/v1/chains', () => HttpResponse.json({ items: MOCK_CHAINS })),
  http.get('/api/v1/chains/:id', ({ params }) => {
    const chain = MOCK_CHAINS.find((c) => c.id === parseId(params.id));
    return chain ? HttpResponse.json(chain) : notFound('chain');
  }),
  http.post('/api/v1/chains', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateChainRequest>;
    const created: ChainDTO = {
      ...MOCK_CHAINS[0]!,
      id: 99,
      name: body.name || 'new-chain',
      label: body.label || 'New Chain',
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/chains/:id', async ({ params, request }) => {
    const chain = MOCK_CHAINS.find((c) => c.id === parseId(params.id));
    if (!chain) return notFound('chain');
    const patch = (await request.json().catch(() => ({}))) as Partial<ChainDTO>;
    return HttpResponse.json({ ...chain, ...patch, updated_at: STORY_NOW });
  }),
  http.delete('/api/v1/chains/:id', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/chains/:id/probe', ({ params }) =>
    HttpResponse.json({
      chain_id: parseId(params.id),
      ok: true,
      hops: [
        {
          hop_order: 0,
          ok: true,
          rtt_ms: 12,
          target: '10.250.0.2:8444',
          from_kind: 'node',
          from_node_id: 2,
          from_node_name: 'edge-eu-01',
          from_gateway_id: null,
          from_gateway_name: null,
          to_kind: 'node',
          to_node_id: 1,
          to_node_name: 'core-de-02',
          to_gateway_id: null,
          to_gateway_name: null,
          transit_family: 'wg0',
        },
      ],
    }),
  ),

  // Users & Subscriptions
  http.get('/api/v1/users', ({ request }) => {
    const status = new URL(request.url).searchParams.get('status');
    const items = status ? MOCK_USERS.filter((u) => u.status === status) : MOCK_USERS;
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/users/:id', ({ params }) => {
    const user = MOCK_USERS.find((u) => u.id === parseId(params.id));
    if (!user) return notFound('user');
    const detail: UserDetailDTO = {
      ...user,
      subscriptions: MOCK_SUBSCRIPTIONS.filter((s) => s.user_id === user.id).map(enrichMockSubscription),
    };
    return HttpResponse.json(detail);
  }),
  http.post('/api/v1/users', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateUserRequest>;
    return HttpResponse.json(
      {
        ...MOCK_USERS[0]!,
        id: 99,
        username: body.username || 'new-user',
        display_name: body.display_name || 'New User',
        created_at: STORY_NOW,
        updated_at: STORY_NOW,
      },
      { status: 201 },
    );
  }),
  http.patch('/api/v1/users/:id', async ({ params, request }) => {
    const user = MOCK_USERS.find((u) => u.id === parseId(params.id));
    if (!user) return notFound('user');
    const patch = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    return HttpResponse.json({ ...user, ...patch, updated_at: STORY_NOW });
  }),
  http.delete('/api/v1/users/:id', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/subscriptions', ({ request }) => {
    const url = new URL(request.url);
    const userId = url.searchParams.get('user_id');
    const status = url.searchParams.get('status');
    let items = MOCK_SUBSCRIPTIONS;
    if (userId) items = items.filter((s) => s.user_id === parseId(userId));
    if (status) items = items.filter((s) => s.status === status);
    return HttpResponse.json({ items: items.map(enrichMockSubscription) });
  }),
  http.get('/api/v1/subscriptions/:id', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    return sub ? HttpResponse.json(enrichMockSubscription(sub)) : notFound('subscription');
  }),
  http.post('/api/v1/subscriptions', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateSubscriptionRequest>;
    const created: SubscriptionDTO = {
      ...MOCK_SUBSCRIPTIONS[0]!,
      id: 99,
      name: body.name || 'default',
      user_id: body.user_id ?? 1,
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/subscriptions/:id', async ({ params, request }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    if (!sub) return notFound('subscription');
    const patch = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    return HttpResponse.json({ ...sub, ...patch, updated_at: STORY_NOW });
  }),
  http.delete('/api/v1/subscriptions/:id', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/subscriptions/:id/rotate-token', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    if (!sub) return notFound('subscription');
    return HttpResponse.json({ ...sub, sub_token: 'example-sub-token-rotated', updated_at: STORY_NOW });
  }),
  http.get('/api/v1/subscriptions/:id/subscription', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    if (!sub) return notFound('subscription');
    const mirrors = buildMockEffectiveMirrorOrigins().map((origin) => {
      const mSubUrl = buildMockSubMirrorPath(origin, sub.sub_token);
      return {
        base_url: origin,
        sub_url: mSubUrl,
        formats: {
          html: `${mSubUrl}?format=html`,
          vless: `${mSubUrl}?format=vless`,
          clash: `${mSubUrl}?format=clash`,
          singbox: `${mSubUrl}?format=singbox`,
          json: `${mSubUrl}?format=json`,
        },
        qr_svg: MOCK_QR_SVG,
      };
    });
    return HttpResponse.json({
      sub_url: sub.sub_url,
      qr_svg: MOCK_QR_SVG,
      formats: {
        html: `${sub.sub_url}?format=html`,
        vless: `${sub.sub_url}?format=vless`,
        clash: `${sub.sub_url}?format=clash`,
        singbox: `${sub.sub_url}?format=singbox`,
        json: `${sub.sub_url}?format=json`,
      },
      mirrors,
    });
  }),
];

export const handlers = [...coreHandlers, ...nodeHandlers, ...mirrorHandlers, ...opsHandlers];
