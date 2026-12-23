import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import {
  createMockChain,
  deleteMockChain,
  getMockChain,
  listMockChains,
  patchMockChain,
  resetMockChainStore,
} from './chainStore';
import {
  MOCK_HEALTH,
  MOCK_ME,
  MOCK_PROVIDER_CATALOG,
  MOCK_SESSIONS,
  MOCK_SUBSCRIPTIONS,
  MOCK_USERS,
  STORY_NOW,
} from './fixtures';
import { MOCK_QR_SVG } from './fixturesNodeDetail';
import { resetMockGatewayStore } from './gatewayStore';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import { clusterHandlers } from './handlersCluster';
import { mirrorHandlers } from './handlersMirrors';
import { nodeHandlers } from './handlersNodes';
import { routingProfileHandlers } from './handlersRoutingProfiles';
import {
  getMockGeneralSettings,
  opsHandlers,
  resetMockCoreInstallJobs,
  resetMockGeneralSettings,
} from './handlersOps';
import { resetMockSecurityStore, securityHandlers } from './handlersSecurity';
import { pr11Handlers, resetMockPR11Store } from './handlersPR11';
import { listMockMirrors, resetMockMirrorStore } from './mirrorStore';
import { resetMockIpStore } from './ipStore';
import { resetMockNodeStore } from './nodeStore';
import { markAllEnabledMockNodesPending, resetMockPendingStore } from './pendingStore';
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
  resetMockChainStore();
  resetMockIpStore();
  resetMockCoreInstallJobs();
  resetMockGatewayStore();
  resetMockMirrorStore();
  resetMockProviderStore();
  resetMockGeneralSettings();
  resetMockPendingStore();
  resetMockSecurityStore();
  resetMockPR11Store();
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

function enrichMockSubscription(sub: Schemas['SubscriptionDTO']): Schemas['SubscriptionDTO'] {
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
  http.get('/api/v1/auth/me', () => {
    let role = MOCK_ME.admin.role;
    let username = MOCK_ME.admin.username;
    try {
      const override = typeof window !== 'undefined' ? window.localStorage.getItem('waygate.mockRole') : null;
      if (override === 'viewer' || override === 'operator' || override === 'owner') {
        role = override;
        if (override === 'viewer') username = 'audit-viewer';
      }
    } catch {
      // Ignore storage access errors in opaque/worker contexts.
    }
    return HttpResponse.json({
      ...MOCK_ME,
      admin: { ...MOCK_ME.admin, role, username },
    });
  }),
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
  http.post('/api/v1/auth/step-up', () => {
    const expiresAt = new Date(Date.now() + 10 * 60_000).toISOString();
    return HttpResponse.json({
      ok: true,
      step_up_expires_at: expiresAt,
      elevated_until: expiresAt,
      elevated_seconds_remaining: 600,
    });
  }),
  ...securityHandlers,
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

  // Providers & Chains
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
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateProviderRequest']>;
    const res = createMockProvider(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/test', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['TestProviderRequest']>;
    const res = testMockProviderConfig(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/zones', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['ListProviderZonesRequest']>;
    const res = listMockProviderZones(body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.patch('/api/v1/providers/:id', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['PatchProviderRequest']>;
    const res = patchMockProvider(parseId(params.id), body);
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.post('/api/v1/providers/:id/test', ({ params }) => {
    const res = testMockSavedProvider(parseId(params.id));
    return HttpResponse.json(res.data, { status: res.status });
  }),
  http.delete('/api/v1/providers/:id', ({ params }) =>
    deleteMockProvider(parseId(params.id)) ? HttpResponse.json({ ok: true }) : notFound('provider'),
  ),
  http.get('/api/v1/chains', () => HttpResponse.json({ items: listMockChains() })),
  http.get('/api/v1/chains/:id', ({ params }) => {
    const chain = getMockChain(parseId(params.id));
    return chain ? HttpResponse.json(chain) : notFound('chain');
  }),
  http.post('/api/v1/chains', async ({ request }) => {
    const created = createMockChain(
      (await request.json().catch(() => ({}))) as Partial<Schemas['CreateChainRequest']>,
    );
    markAllEnabledMockNodesPending('config_changed');
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/chains/:id', async ({ params, request }) => {
    const updated = patchMockChain(
      parseId(params.id),
      (await request.json().catch(() => ({}))) as Partial<Schemas['PatchChainRequest']>,
    );
    if (updated) markAllEnabledMockNodesPending('config_changed');
    return updated ? HttpResponse.json(updated) : notFound('chain');
  }),
  http.delete('/api/v1/chains/:id', ({ params }) => {
    if (!deleteMockChain(parseId(params.id))) return notFound('chain');
    markAllEnabledMockNodesPending('config_changed');
    return HttpResponse.json({ ok: true });
  }),
  http.post('/api/v1/chains/:id/probe', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      payload_probe?: boolean;
      payload_bytes?: number;
    };
    const isPayload = Boolean(body.payload_probe || (body.payload_bytes && body.payload_bytes > 0));
    const payloadBytes = isPayload ? (body.payload_bytes ?? 65536) : undefined;
    return HttpResponse.json({
      chain_id: parseId(params.id),
      ok: true,
      ...(isPayload ? { payload_probe: true, payload_bytes: payloadBytes } : {}),
      hops: [
        {
          hop_order: 0,
          ok: true,
          rtt_ms: isPayload ? 34 : 12,
          ...(isPayload ? { bytes_read: payloadBytes } : {}),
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
    });
  }),

  // Users & Subscriptions
  http.get('/api/v1/users', ({ request }) => {
    const params = new URL(request.url).searchParams;
    const status = params.get('status');
    const q = (params.get('q') ?? params.get('search') ?? '').trim().toLowerCase();
    const limitRaw = params.get('limit');
    const offsetRaw = params.get('offset');
    let filtered = status ? MOCK_USERS.filter((u) => u.status === status) : MOCK_USERS;
    if (q) {
      filtered = filtered.filter(
        (u) =>
          u.username.toLowerCase().includes(q) ||
          u.display_name.toLowerCase().includes(q) ||
          u.telegram_id.toLowerCase().includes(q),
      );
    }
    const total = filtered.length;
    const offset = offsetRaw ? Math.max(0, Number.parseInt(offsetRaw, 10) || 0) : 0;
    const limit = limitRaw ? Number.parseInt(limitRaw, 10) : 0;
    const items = limit > 0 ? filtered.slice(offset, offset + limit) : filtered.slice(offset);
    return HttpResponse.json({ items, total });
  }),
  http.get('/api/v1/users/:id', ({ params }) => {
    const user = MOCK_USERS.find((u) => u.id === parseId(params.id));
    if (!user) return notFound('user');
    const detail: Schemas['UserDetailDTO'] = {
      ...user,
      subscriptions: MOCK_SUBSCRIPTIONS.filter((s) => s.user_id === user.id).map(enrichMockSubscription),
    };
    return HttpResponse.json(detail);
  }),
  http.post('/api/v1/users', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateUserRequest']>;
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
    const q = (url.searchParams.get('q') ?? '').trim().toLowerCase();
    const limitRaw = url.searchParams.get('limit');
    const offsetRaw = url.searchParams.get('offset');
    let filtered = MOCK_SUBSCRIPTIONS;
    if (userId) filtered = filtered.filter((s) => s.user_id === parseId(userId));
    if (status) filtered = filtered.filter((s) => s.status === status);
    if (q) {
      filtered = filtered.filter(
        (s) =>
          s.name.toLowerCase().includes(q) ||
          s.username.toLowerCase().includes(q) ||
          s.user_display_name.toLowerCase().includes(q) ||
          s.xray_email.toLowerCase().includes(q),
      );
    }
    const total = filtered.length;
    const offset = offsetRaw ? Math.max(0, Number.parseInt(offsetRaw, 10) || 0) : 0;
    const limit = limitRaw ? Number.parseInt(limitRaw, 10) : 0;
    const items = limit > 0 ? filtered.slice(offset, offset + limit) : filtered.slice(offset);
    return HttpResponse.json({ items: items.map(enrichMockSubscription), total });
  }),
  http.get('/api/v1/subscriptions/:id', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    return sub ? HttpResponse.json(enrichMockSubscription(sub)) : notFound('subscription');
  }),
  http.post('/api/v1/subscriptions', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateSubscriptionRequest']>;
    const created: Schemas['SubscriptionDTO'] = {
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
  http.post('/api/v1/subscriptions/:id/rotate-token', async ({ params, request }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    if (!sub) return notFound('subscription');
    const body = (await request.json().catch(() => ({}))) as { rotate_credentials?: boolean };
    const rotateCredentials = body.rotate_credentials !== false;
    return HttpResponse.json({
      ...sub,
      sub_token: 'example-sub-token-rotated',
      vless_uuid: rotateCredentials ? '00000000-0000-4000-8000-000000009999' : sub.vless_uuid,
      chains: rotateCredentials
        ? sub.chains.map((chain, idx) => ({
            ...chain,
            client_uuid: `00000000-0000-4000-8000-0000000099${String(idx + 1).padStart(2, '0')}`,
          }))
        : sub.chains,
      updated_at: STORY_NOW,
    });
  }),
  http.get('/api/v1/subscriptions/:id/subscription', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    if (!sub) return notFound('subscription');
    const mirrors = buildMockEffectiveMirrorOrigins().map((origin) => {
      const mSubUrl = buildMockSubMirrorPath(origin, sub.sub_token);
      return {
        base_url: origin,
        sub_url: mSubUrl,
        formats: mockSubFormats(mSubUrl),
        qr_svg: MOCK_QR_SVG,
      };
    });
    return HttpResponse.json({
      sub_url: sub.sub_url,
      qr_svg: MOCK_QR_SVG,
      formats: mockSubFormats(sub.sub_url),
      mirrors,
    });
  }),
];

function mockSubFormats(url: string) {
  return {
    html: `${url}?format=html`,
    vless: `${url}?format=vless`,
    clash: `${url}?format=clash`,
    singbox: `${url}?format=singbox`,
    json: `${url}?format=json`,
  };
}

export const handlers = [
  ...pr11Handlers,
  ...coreHandlers,
  ...clusterHandlers,
  ...nodeHandlers,
  ...mirrorHandlers,
  ...opsHandlers,
  ...routingProfileHandlers,
];
