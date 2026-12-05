import { HttpResponse, http } from 'msw';
import type { CreateNodeRequest, NodeConfigUpdateRequest, NodeDTO } from '@/api/types';
import { MOCK_CORES } from './fixtures';
import { buildMockNodeConfig, buildMockNodeDetail, buildMockNodeHostInfo } from './fixturesNodeDetail';
import { clearMockCoreInstallJob } from './handlersOps';
import {
  createMockNode,
  deleteMockNode,
  getMockNode,
  listMockNodes,
  patchMockNode,
  updateMockNodeConfig,
} from './nodeStore';

function parseId(raw: string | readonly string[] | undefined): number {
  const value = Array.isArray(raw) ? raw[0] : raw;
  const parsed = Number.parseInt(value ?? '', 10);
  return Number.isFinite(parsed) ? parsed : 0;
}

function notFound(label: string) {
  return HttpResponse.json({ code: 'not_found', error: `${label} not found` }, { status: 404 });
}

export const nodeHandlers = [
  http.get('/api/v1/cores', () => HttpResponse.json({ items: MOCK_CORES })),
  http.get('/api/v1/nodes', ({ request }) => {
    const enabledParam = new URL(request.url).searchParams.get('enabled');
    const enabledFilter = enabledParam === 'true' ? true : enabledParam === 'false' ? false : undefined;
    return HttpResponse.json({ items: listMockNodes(enabledFilter) });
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
    return HttpResponse.json(createMockNode(body), { status: 201 });
  }),
  http.patch('/api/v1/nodes/:id', async ({ params, request }) => {
    const patch = (await request.json().catch(() => ({}))) as Partial<NodeDTO>;
    const updated = patchMockNode(parseId(params.id), patch);
    return updated ? HttpResponse.json(updated) : notFound('node');
  }),
  http.delete('/api/v1/nodes/:id', ({ params }) => {
    const nodeId = parseId(params.id);
    if (!deleteMockNode(nodeId)) {
      return notFound('node');
    }
    clearMockCoreInstallJob(nodeId);
    return HttpResponse.json({ ok: true });
  }),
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
  http.put('/api/v1/nodes/:id/config', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<NodeConfigUpdateRequest>;
    const node = updateMockNodeConfig(parseId(params.id), body);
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
    const node = updateMockNodeConfig(parseId(params.id), { config_mode: 'managed', core_config: {} });
    if (!node) return notFound('node');
    return HttpResponse.json({
      applied: true,
      config_mode: 'managed',
      core_type: node.core_type ?? 'xray',
      core_config: {},
      node,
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
    const nodeId = parseId(params.id);
    const existing = getMockNode(nodeId);
    if (!existing) return notFound('node');
    const updated = patchMockNode(existing.id, { public_ipv4: '203.0.113.99' })!;
    return HttpResponse.json({
      ok: true,
      node_id: updated.id,
      family: 'ipv4',
      old_ip: existing.public_ipv4,
      new_ip: '203.0.113.99',
      dns_updated: true,
      dns_domain: updated.public_domain,
      reconciled: true,
      steps_completed: ['allocate', 'assign', 'dns', 'reconcile'],
      node: updated,
    });
  }),
];
