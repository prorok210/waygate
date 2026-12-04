import { HttpResponse, http } from 'msw';
import type {
  ChainDTO,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateNodeRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  GatewayDTO,
  NodeDTO,
  ProviderDTO,
  SubscriptionDTO,
  UserDetailDTO,
} from '@/api/types';
import {
  MOCK_CHAINS,
  MOCK_CORES,
  MOCK_GATEWAYS,
  MOCK_HEALTH,
  MOCK_ME,
  MOCK_NODES,
  MOCK_PROVIDER_CATALOG,
  MOCK_PROVIDERS,
  MOCK_SESSIONS,
  MOCK_SUBSCRIPTIONS,
  MOCK_USERS,
  STORY_NOW,
} from './fixtures';
import {
  MOCK_QR_SVG,
  buildMockNodeConfig,
  buildMockNodeDetail,
  buildMockNodeHostInfo,
} from './fixturesNodeDetail';
import { opsHandlers } from './handlersOps';

const encoder = new TextEncoder();

function parseId(raw: string | readonly string[] | undefined): number {
  const value = Array.isArray(raw) ? raw[0] : raw;
  const parsed = Number.parseInt(value ?? '', 10);
  return Number.isFinite(parsed) ? parsed : 0;
}

function notFound(label: string) {
  return HttpResponse.json({ code: 'not_found', error: `${label} not found` }, { status: 404 });
}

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

  // Cores & Nodes
  http.get('/api/v1/cores', () => HttpResponse.json({ items: MOCK_CORES })),
  http.get('/api/v1/nodes', ({ request }) => {
    const enabledParam = new URL(request.url).searchParams.get('enabled');
    const items =
      enabledParam === 'true'
        ? MOCK_NODES.filter((n) => n.enabled)
        : enabledParam === 'false'
          ? MOCK_NODES.filter((n) => !n.enabled)
          : MOCK_NODES;
    return HttpResponse.json({ items });
  }),
  http.post('/api/v1/nodes/reality-keygen', () =>
    HttpResponse.json({
      private_key: 'example-reality-private-key-placeholder-000',
      public_key: 'example-reality-public-key-placeholder-0000',
      short_id: 'a1b2c3d4e5f60708',
    }),
  ),
  http.post('/api/v1/nodes', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateNodeRequest>;
    const created: NodeDTO = {
      ...MOCK_NODES[0]!,
      id: 99,
      name: body.name || 'new-node-01',
      agent_addr: body.agent_addr || '10.250.0.9:9223',
      core_type: body.core_type || 'xray',
      public_ipv4: body.public_ipv4 ?? '192.0.2.99',
      created_at: STORY_NOW,
      updated_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/nodes/:id', async ({ params, request }) => {
    const node = MOCK_NODES.find((n) => n.id === parseId(params.id));
    if (!node) return notFound('node');
    const patch = (await request.json().catch(() => ({}))) as Partial<NodeDTO>;
    return HttpResponse.json({ ...node, ...patch, updated_at: STORY_NOW });
  }),
  http.delete('/api/v1/nodes/:id', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/nodes/:id/detail', ({ params }) => {
    const detail = buildMockNodeDetail(parseId(params.id));
    return detail ? HttpResponse.json(detail) : notFound('node');
  }),
  http.get('/api/v1/nodes/:id/hostinfo', ({ params }) => {
    const info = buildMockNodeHostInfo(parseId(params.id));
    return info ? HttpResponse.json(info) : notFound('node');
  }),
  http.get('/api/v1/nodes/:id/config', ({ params }) => {
    const cfg = buildMockNodeConfig(parseId(params.id));
    return cfg ? HttpResponse.json(cfg) : notFound('node');
  }),
  http.post('/api/v1/nodes/:id/config/preview', ({ params }) => {
    const cfg = buildMockNodeConfig(parseId(params.id));
    if (!cfg) return notFound('node');
    return HttpResponse.json({
      node_id: cfg.node_id,
      core_type: cfg.core_type,
      config_mode: cfg.config_mode,
      config_format: cfg.core_type === 'haproxy' ? 'haproxy' : 'json',
      core_config: cfg.core_config,
      rendered_config: cfg.rendered_config,
      rendered_hash: cfg.rendered_hash,
      structural_hash: cfg.rendered_hash,
      secrets_masked: true,
    });
  }),
  http.post('/api/v1/nodes/:id/config/validate', ({ params }) => {
    const cfg = buildMockNodeConfig(parseId(params.id));
    if (!cfg) return notFound('node');
    return HttpResponse.json({
      valid: true,
      agent_checked: true,
      agent_valid: true,
      core_type: cfg.core_type,
      config_mode: cfg.config_mode,
      rendered_hash: cfg.rendered_hash,
      errors: [],
      warnings: [],
    });
  }),
  http.put('/api/v1/nodes/:id/config', ({ params }) => {
    const node = MOCK_NODES.find((n) => n.id === parseId(params.id));
    if (!node) return notFound('node');
    return HttpResponse.json({
      applied: true,
      applied_hash: node.last_config_hash,
      config_mode: node.config_mode ?? 'managed',
      core_type: node.core_type ?? 'xray',
      core_config: node.core_config ?? {},
      node,
      rendered_hash: node.last_config_hash,
    });
  }),
  http.post('/api/v1/nodes/:id/config/reset', ({ params }) => {
    const node = MOCK_NODES.find((n) => n.id === parseId(params.id));
    if (!node) return notFound('node');
    return HttpResponse.json({
      applied: true,
      config_mode: 'managed',
      core_type: node.core_type ?? 'xray',
      core_config: {},
      node: { ...node, config_mode: 'managed' },
      rendered_hash: node.last_config_hash,
    });
  }),
  http.post('/api/v1/nodes/:id/sync', ({ params }) =>
    HttpResponse.json({ ok: true, node_id: parseId(params.id), config_hash: '7b4e9c10a2f1d804' }),
  ),
  http.post('/api/v1/nodes/:id/restart', ({ params }) =>
    HttpResponse.json({ ok: true, node_id: parseId(params.id), xray_version: '25.1.1' }),
  ),
  http.post('/api/v1/nodes/:id/reboot', ({ params }) =>
    HttpResponse.json({
      ok: true,
      node_id: parseId(params.id),
      rebooted: true,
      server_id: '100201',
      status: 'running',
    }),
  ),
  http.post('/api/v1/nodes/:id/rotate-ip', ({ params }) => {
    const node = MOCK_NODES.find((n) => n.id === parseId(params.id)) ?? MOCK_NODES[0]!;
    return HttpResponse.json({
      ok: true,
      node_id: node.id,
      family: 'ipv4',
      old_ip: node.public_ipv4,
      new_ip: '203.0.113.99',
      dns_updated: true,
      dns_domain: node.public_domain,
      reconciled: true,
      steps_completed: ['allocate', 'assign', 'dns', 'reconcile'],
      node: { ...node, public_ipv4: '203.0.113.99' },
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
    const items = status ? MOCK_USERS.filter((u) => u.status === status) : MOCK_USERS;
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/users/:id', ({ params }) => {
    const user = MOCK_USERS.find((u) => u.id === parseId(params.id));
    if (!user) return notFound('user');
    const detail: UserDetailDTO = {
      ...user,
      subscriptions: MOCK_SUBSCRIPTIONS.filter((s) => s.user_id === user.id),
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
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/subscriptions/:id', ({ params }) => {
    const sub = MOCK_SUBSCRIPTIONS.find((s) => s.id === parseId(params.id));
    return sub ? HttpResponse.json(sub) : notFound('subscription');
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

export const handlers = [...coreHandlers, ...opsHandlers];
