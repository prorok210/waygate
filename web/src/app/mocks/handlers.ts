import { HttpResponse, http } from 'msw';
import type {
  ChainDTO,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  GatewayDTO,
  PatchSubscriptionRequest,
  PatchUserRequest,
  ProviderDTO,
} from '@/api/types';
import {
  MOCK_CHAINS,
  MOCK_GATEWAYS,
  MOCK_HEALTH,
  MOCK_ME,
  MOCK_PROVIDER_CATALOG,
  MOCK_PROVIDERS,
  MOCK_SESSIONS,
  STORY_NOW,
} from './fixtures';
import { MOCK_QR_SVG } from './fixturesNodeDetail';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import { nodeHandlers } from './handlersNodes';
import { opsHandlers, resetMockCoreInstallJobs } from './handlersOps';
import { resetMockNodeStore } from './nodeStore';
import {
  createMockSubscription,
  createMockUser,
  deleteMockSubscription,
  deleteMockUser,
  getMockSubscription,
  getMockUserDetail,
  listMockSubscriptions,
  listMockUsers,
  patchMockSubscription,
  patchMockUser,
  resetMockUserStore,
  rotateMockSubscriptionToken,
} from './userStore';

export function resetMockState(): void {
  resetMockNodeStore();
  resetMockCoreInstallJobs();
  resetMockUserStore();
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
  http.get('/api/v1/gateways', () => HttpResponse.json({ items: MOCK_GATEWAYS })),
  http.get('/api/v1/gateways/:id', ({ params }) => {
    const gw = MOCK_GATEWAYS.find((g) => g.id === parseId(params.id));
    return gw ? HttpResponse.json(gw) : notFound('gateway');
  }),
  http.post('/api/v1/gateways', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateGatewayRequest>;
    const created: GatewayDTO = {
      ...MOCK_GATEWAYS[0]!,
      id: 99,
      name: body.name || 'gw-new',
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/gateways/:id', async ({ params, request }) => {
    const gw = MOCK_GATEWAYS.find((g) => g.id === parseId(params.id));
    if (!gw) return notFound('gateway');
    const patch = (await request.json().catch(() => ({}))) as Partial<GatewayDTO>;
    return HttpResponse.json({ ...gw, ...patch, updated_at: STORY_NOW });
  }),
  http.delete('/api/v1/gateways/:id', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/gateways/:id/probe', () =>
    HttpResponse.json({ ok: true, rtt_ms: 26, egress_ip: '203.0.113.55', probed_at: STORY_NOW }),
  ),
  http.get('/api/v1/providers/catalog', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category');
    const items = category
      ? MOCK_PROVIDER_CATALOG.filter((c) => c.category === category)
      : MOCK_PROVIDER_CATALOG;
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/providers', ({ request }) => {
    const category = new URL(request.url).searchParams.get('category');
    const items = category ? MOCK_PROVIDERS.filter((p) => p.category === category) : MOCK_PROVIDERS;
    return HttpResponse.json({ items });
  }),
  http.post('/api/v1/providers', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateProviderRequest>;
    const created: ProviderDTO = {
      id: 99,
      name: body.name || 'provider-new',
      kind: body.kind || 'hetzner',
      category: body.kind === 'cloudflare' ? 'dns' : 'vm',
      configured_keys: Object.keys(body.config ?? {}),
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.delete('/api/v1/providers/:id', () => HttpResponse.json({ ok: true })),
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
    return HttpResponse.json({ items: listMockUsers(status) });
  }),
  http.get('/api/v1/users/:id', ({ params }) => {
    const detail = getMockUserDetail(parseId(params.id));
    return detail ? HttpResponse.json(detail) : notFound('user');
  }),
  http.post('/api/v1/users', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateUserRequest>;
    const result = createMockUser(body);
    if (result.conflict) {
      return HttpResponse.json({ code: 'conflict', error: result.conflict }, { status: 409 });
    }
    return HttpResponse.json(result.user, { status: 201 });
  }),
  http.patch('/api/v1/users/:id', async ({ params, request }) => {
    const patch = (await request.json().catch(() => ({}))) as Partial<PatchUserRequest>;
    const result = patchMockUser(parseId(params.id), patch);
    if (result.notFound) return notFound('user');
    if (result.conflict) {
      return HttpResponse.json({ code: 'conflict', error: result.conflict }, { status: 409 });
    }
    return HttpResponse.json(result.user);
  }),
  http.delete('/api/v1/users/:id', ({ params }) =>
    deleteMockUser(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('user'),
  ),
  http.get('/api/v1/subscriptions', ({ request }) => {
    const url = new URL(request.url);
    const userIdParam = url.searchParams.get('user_id');
    const status = url.searchParams.get('status');
    return HttpResponse.json({
      items: listMockSubscriptions({
        userId: userIdParam ? parseId(userIdParam) : null,
        status,
      }),
    });
  }),
  http.get('/api/v1/subscriptions/:id', ({ params }) => {
    const sub = getMockSubscription(parseId(params.id));
    return sub ? HttpResponse.json(sub) : notFound('subscription');
  }),
  http.post('/api/v1/subscriptions', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateSubscriptionRequest>;
    return HttpResponse.json(createMockSubscription(body), { status: 201 });
  }),
  http.patch('/api/v1/subscriptions/:id', async ({ params, request }) => {
    const patch = (await request.json().catch(() => ({}))) as Partial<PatchSubscriptionRequest>;
    const updated = patchMockSubscription(parseId(params.id), patch);
    return updated ? HttpResponse.json(updated) : notFound('subscription');
  }),
  http.delete('/api/v1/subscriptions/:id', ({ params }) =>
    deleteMockSubscription(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('subscription'),
  ),
  http.post('/api/v1/subscriptions/:id/rotate-token', ({ params }) => {
    const rotated = rotateMockSubscriptionToken(parseId(params.id));
    return rotated ? HttpResponse.json(rotated) : notFound('subscription');
  }),
  http.get('/api/v1/subscriptions/:id/subscription', ({ params }) => {
    const sub = getMockSubscription(parseId(params.id));
    if (!sub) return notFound('subscription');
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
      mirrors: [],
    });
  }),
];

export const handlers = [...coreHandlers, ...nodeHandlers, ...opsHandlers];
