import { HttpResponse, http } from 'msw';
import type {
  CreateNodeJoinTokenRequest,
  CreateNodeRequest,
  NodeConfigUpdateRequest,
  NodeDTO,
} from '@/api/types';
import { findMockInboundReferenceConflict, listMockChains } from './chainStore';
import { MOCK_CORES } from './fixtures';
import {
  buildMockNodeConfig,
  buildMockNodeDetail,
  buildMockNodeHostInfo,
  buildMockNodeProviderInfo,
  renderMockCoreConfig,
} from './fixturesNodeDetail';
import { buildMockNodeSubscriptionPreviews } from './fixturesSubPreview';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';
import { clearMockCoreInstallJob } from './handlersOps';
import {
  createMockNode,
  deleteMockNode,
  getMockNode,
  listMockNodes,
  patchMockNode,
  updateMockNodeConfig,
} from './nodeStore';
import { listMockNodeTlsCerts, renewMockNodeTlsCert } from './nodeTlsCertStore';
import { clearMockNodePending, markMockNodesPending } from './pendingStore';

const MOCK_CA_SHA256 = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
const MOCK_TUNNEL_URL = 'tls://tunnel.example.com:9443';
const MOCK_INSTALLER_URL = 'https://github.com/prorok210/waygate/releases/latest/download/install-agent.sh';

function shellSingleQuote(value: string): string {
  return `'${value.replaceAll("'", `'"'"'`)}'`;
}
const STRUCTURAL_NODE_PATCH_FIELDS = new Set(
  'name public_domain public_ipv4 public_ipv6 wg_ip agent_addr direct_port transit_port client_transport transit_transport core_type config_mode core_config reality_sni reality_public_key reality_private_key reality_short_id enabled'.split(
    ' ',
  ),
);
let mockJoinTokenNextId = 100;

function findMockBoundServerConflict(
  ipProviderId: number | null | undefined,
  ipProviderMeta: Record<string, string> | null | undefined,
  excludeNodeId?: number,
): NodeDTO | undefined {
  if (typeof ipProviderId !== 'number' || ipProviderId <= 0) return undefined;
  const serverId = (ipProviderMeta?.server_id ?? '').trim();
  if (!serverId) return undefined;
  return listMockNodes().find(
    (n) =>
      n.id !== excludeNodeId &&
      n.ip_provider_id === ipProviderId &&
      (n.ip_provider_meta?.server_id ?? '').trim() === serverId,
  );
}

let mockKeygenSeq = 0;

export const nodeHandlers = [
  http.get('/api/v1/cores', () => HttpResponse.json({ items: MOCK_CORES })),
  http.get('/api/v1/node-join-tokens', () =>
    HttpResponse.json({
      items: [],
      total: 0,
      tunnel_enabled: true,
      server_url: MOCK_TUNNEL_URL,
      ca_sha256: MOCK_CA_SHA256,
    }),
  ),
  http.post('/api/v1/node-join-tokens', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateNodeJoinTokenRequest>;
    const conflict = findMockBoundServerConflict(body.ip_provider_id, body.ip_provider_meta);
    if (conflict) {
      return HttpResponse.json(
        {
          code: 'server_already_bound',
          error: `cloud server ${body.ip_provider_meta?.server_id} is already bound to node "${conflict.name}"`,
        },
        { status: 409 },
      );
    }
    const id = mockJoinTokenNextId++;
    const ttlMin = typeof body.ttl_minutes === 'number' && body.ttl_minutes > 0 ? body.ttl_minutes : 15;
    const nodeName = (body.node_name ?? '').trim();
    const now = new Date();
    const expires = new Date(now.getTime() + ttlMin * 60_000);
    const token = `wgj_mocktoken_${id}_example`;
    const nameArg = nodeName ? ` --name ${shellSingleQuote(nodeName)}` : '';
    return HttpResponse.json(
      {
        id,
        token,
        node_name: nodeName,
        server_url: MOCK_TUNNEL_URL,
        ca_sha256: MOCK_CA_SHA256,
        join_command: `curl -fsSL ${MOCK_INSTALLER_URL} | sudo WAYGATE_JOIN_TOKEN=${shellSingleQuote(token)} sh -s -- --server ${shellSingleQuote(MOCK_TUNNEL_URL)} --ca-sha256 ${shellSingleQuote(MOCK_CA_SHA256)}${nameArg}`,
        manual_join_command: `WAYGATE_JOIN_TOKEN=${shellSingleQuote(token)} waygate-agent join --server ${shellSingleQuote(MOCK_TUNNEL_URL)} --ca-sha256 ${shellSingleQuote(MOCK_CA_SHA256)}${nameArg}`,
        tunnel_enabled: true,
        expires_at: expires.toISOString(),
        created_at: now.toISOString(),
      },
      { status: 201 },
    );
  }),
  http.delete('/api/v1/node-join-tokens/:id', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/nodes', ({ request }) => {
    const enabledParam = new URL(request.url).searchParams.get('enabled');
    const enabledFilter = enabledParam === 'true' ? true : enabledParam === 'false' ? false : undefined;
    return HttpResponse.json({ items: listMockNodes(enabledFilter) });
  }),
  http.post('/api/v1/nodes/reality-keygen', () => {
    mockKeygenSeq += 1;
    const seq = String(mockKeygenSeq).padStart(4, '0');
    return HttpResponse.json({
      private_key: `example-reality-private-key-placeholder-${seq}`,
      public_key: `example-reality-public-key-placeholder-${seq}`,
      short_id: `c0ffee${seq.slice(-2)}`,
    });
  }),
  http.post('/api/v1/nodes', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<CreateNodeRequest>;
    const conflict = findMockBoundServerConflict(body.ip_provider_id, body.ip_provider_meta);
    if (conflict) {
      return HttpResponse.json(
        {
          code: 'server_already_bound',
          error: `cloud server ${body.ip_provider_meta?.server_id} is already bound to node "${conflict.name}"`,
        },
        { status: 409 },
      );
    }
    return HttpResponse.json(createMockNode(body), { status: 201 });
  }),
  http.patch('/api/v1/nodes/:id', async ({ params, request }) => {
    const id = parseId(params.id);
    const existing = getMockNode(id);
    if (!existing) return notFound('node');
    const patch = (await request.json().catch(() => ({}))) as Partial<NodeDTO>;
    const nextProviderId = 'ip_provider_id' in patch ? patch.ip_provider_id : existing.ip_provider_id;
    const nextMeta = 'ip_provider_meta' in patch ? patch.ip_provider_meta : existing.ip_provider_meta;
    const conflict = findMockBoundServerConflict(nextProviderId, nextMeta, id);
    if (conflict) {
      return HttpResponse.json(
        {
          code: 'server_already_bound',
          error: `cloud server ${nextMeta?.server_id} is already bound to node "${conflict.name}"`,
        },
        { status: 409 },
      );
    }
    const updated = patchMockNode(id, patch);
    if (updated && Object.keys(patch).some((key) => STRUCTURAL_NODE_PATCH_FIELDS.has(key))) {
      markMockNodesPending([id], 'config_changed');
    }
    return updated ? HttpResponse.json(updated) : notFound('node');
  }),
  http.delete('/api/v1/nodes/:id', ({ params }) => {
    const nodeId = parseId(params.id);
    if (!deleteMockNode(nodeId)) {
      return notFound('node');
    }
    clearMockNodePending(nodeId);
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
  http.get('/api/v1/nodes/:id/provider-info', ({ params }) => {
    const info = buildMockNodeProviderInfo(parseId(params.id));
    return info ? HttpResponse.json(info) : notFound('node');
  }),
  http.get('/api/v1/nodes/:id/config', ({ params }) => {
    const cfg = buildMockNodeConfig(parseId(params.id));
    return cfg ? HttpResponse.json(cfg) : notFound('node');
  }),
  http.post('/api/v1/nodes/:id/config/reveal-secrets', ({ params }) => {
    const cfg = buildMockNodeConfig(parseId(params.id));
    return cfg ? HttpResponse.json({ ...cfg, secrets_masked: false }) : notFound('node');
  }),
  http.post('/api/v1/nodes/:id/core/switch', async ({ params, request }) => {
    const id = parseId(params.id);
    const existing = getMockNode(id);
    if (!existing) return notFound('node');
    const body = (await request.json().catch(() => ({}))) as { core_type?: string };
    const nextCore = (body.core_type ?? 'none').trim().toLowerCase();
    const updated = patchMockNode(id, {
      core_type: nextCore,
      last_core_version:
        nextCore === 'haproxy'
          ? '3.0.6'
          : nextCore === 'singbox'
            ? '1.12.0'
            : nextCore === 'xray'
              ? '25.1.1'
              : '',
      core_running: nextCore !== 'none',
    });
    if (!updated) return notFound('node');
    return HttpResponse.json({
      node: updated,
      core_type: nextCore,
      core_running: nextCore !== 'none',
      core_version: updated.last_core_version,
    });
  }),
  http.post('/api/v1/nodes/:id/config/preview', async ({ params, request }) => {
    const id = parseId(params.id);
    const node = getMockNode(id);
    const cfg = buildMockNodeConfig(id);
    if (!cfg || !node) return notFound('node');
    const body = (await request.json().catch(() => ({}))) as Partial<NodeConfigUpdateRequest>;
    const coreType = body.core_type || cfg.core_type || 'xray';
    const isHaproxy = coreType === 'haproxy';
    const nextCoreConfig = (body.core_config as Record<string, unknown> | undefined) ?? cfg.core_config;
    const rendered =
      body.config_mode === 'raw' && body.config_template
        ? body.config_template
        : renderMockCoreConfig(node, coreType, nextCoreConfig);
    const renderedHash =
      rendered === cfg.rendered_config
        ? cfg.rendered_hash || 'draft001'
        : Array.from(rendered)
            .reduce((acc, ch) => ((acc << 5) - acc + ch.charCodeAt(0)) >>> 0, 2166136261)
            .toString(16)
            .padStart(8, '0');
    const effectiveMode = body.config_mode ?? cfg.config_mode;
    const subscriptionPreviews = buildMockNodeSubscriptionPreviews(
      node,
      coreType,
      effectiveMode,
      nextCoreConfig,
      listMockNodes(),
      listMockChains(),
    );
    return HttpResponse.json({
      node_id: cfg.node_id,
      core_type: coreType,
      config_mode: effectiveMode,
      config_format: isHaproxy ? 'haproxy' : 'json',
      core_config: nextCoreConfig,
      rendered_config: rendered,
      rendered_hash: renderedHash,
      structural_hash: renderedHash,
      secrets_masked: true,
      ...(subscriptionPreviews ? { subscription_previews: subscriptionPreviews } : {}),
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
    const id = parseId(params.id);
    const body = (await request.json().catch(() => ({}))) as Partial<NodeConfigUpdateRequest>;
    if (body.core_config && typeof body.core_config === 'object') {
      const conflict = findMockInboundReferenceConflict(id, body.core_config as Record<string, unknown>);
      if (conflict) {
        return HttpResponse.json({ code: 'conflict', error: conflict }, { status: 409 });
      }
    }
    const node = updateMockNodeConfig(id, body);
    if (!node) return notFound('node');
    const shouldApply = body.apply !== false;
    if (shouldApply) {
      clearMockNodePending(id);
    } else {
      markMockNodesPending([id], 'config_changed');
    }
    return HttpResponse.json({
      applied: shouldApply,
      ...(shouldApply ? { applied_hash: node.last_config_hash } : {}),
      config_mode: node.config_mode ?? 'managed',
      core_type: node.core_type ?? 'xray',
      core_config: node.core_config ?? {},
      node,
      rendered_hash: node.last_config_hash,
    });
  }),
  http.post('/api/v1/nodes/:id/config/reset', async ({ params, request }) => {
    const id = parseId(params.id);
    const body = (await request.json().catch(() => ({}))) as { apply?: boolean };
    const shouldApply = body.apply !== false;
    const node = updateMockNodeConfig(id, { config_mode: 'managed', core_config: {} });
    if (!node) return notFound('node');
    if (shouldApply) {
      clearMockNodePending(id);
    } else {
      markMockNodesPending([id], 'config_changed');
    }
    return HttpResponse.json({
      applied: shouldApply,
      ...(shouldApply ? { applied_hash: node.last_config_hash } : {}),
      config_mode: 'managed',
      core_type: node.core_type ?? 'xray',
      core_config: {},
      node,
      rendered_hash: node.last_config_hash,
    });
  }),
  http.post('/api/v1/nodes/:id/sync', ({ params }) => {
    const nodeId = parseId(params.id);
    clearMockNodePending(nodeId);
    return HttpResponse.json({ ok: true, node_id: nodeId, config_hash: '7b4e9c10a2f1d804' });
  }),
  http.post('/api/v1/nodes/:id/restart', ({ params }) => {
    const nodeId = parseId(params.id);
    clearMockNodePending(nodeId);
    return HttpResponse.json({ ok: true, node_id: nodeId, xray_version: '25.1.1' });
  }),
  http.get('/api/v1/nodes/:id/tls-certs', ({ params }) => {
    const items = listMockNodeTlsCerts(parseId(params.id));
    if (items === null) return notFound('node');
    return HttpResponse.json({ items });
  }),
  http.post('/api/v1/nodes/:id/tls-certs/:certId/renew', ({ params }) => {
    const updated = renewMockNodeTlsCert(parseId(params.id), parseId(params.certId));
    if (!updated) return notFound('certificate');
    return HttpResponse.json(updated);
  }),
  http.post('/api/v1/nodes/:id/reboot', ({ params }) => {
    const node = getMockNode(parseId(params.id));
    if (!node) return notFound('node');
    return HttpResponse.json({
      ok: true,
      node_id: node.id,
      rebooted: true,
      server_id: node.ip_provider_meta?.server_id || '100201',
      status: 'finished',
    });
  }),
  http.post('/api/v1/nodes/:id/dns/sync', ({ params }) => {
    const node = getMockNode(parseId(params.id));
    if (!node) return notFound('node');
    if (!node.dns_provider_id) {
      return HttpResponse.json(
        { code: 'bad_request', error: 'node has no bound dns_provider_id' },
        { status: 400 },
      );
    }
    const domain = node.dns_provider_meta?.record_name?.trim() || node.public_domain.trim();
    if (!domain) {
      return HttpResponse.json(
        { code: 'bad_request', error: 'node has no public_domain or dns_meta record_name' },
        { status: 400 },
      );
    }
    const ipv4 = node.public_ipv4.trim();
    const ipv6 = node.publish_ipv6 ? node.public_ipv6.trim() : '';
    if (!ipv4 && !ipv6) {
      return HttpResponse.json(
        { code: 'bad_request', error: 'node has no publishable IP address' },
        { status: 400 },
      );
    }
    const zoneId = node.dns_provider_meta?.zone_id?.trim() || 'zone-example-001';
    const rawTtl = Number.parseInt(node.dns_provider_meta?.ttl ?? '', 10);
    const ttl = Number.isFinite(rawTtl) && rawTtl > 0 ? rawTtl : 1;
    const proxied = (node.dns_provider_meta?.proxied ?? '').trim().toLowerCase() === 'true';
    const changes = [];
    if (ipv4) {
      changes.push({
        type: 'A' as const,
        name: domain,
        action: 'updated' as const,
        zone_id: zoneId,
        record_id: `rec-a-${node.id}`,
        previous_content: '192.0.2.99',
        content: ipv4,
        ttl,
        proxied,
      });
    }
    if (ipv6) {
      changes.push({
        type: 'AAAA' as const,
        name: domain,
        action: 'unchanged' as const,
        zone_id: zoneId,
        record_id: `rec-aaaa-${node.id}`,
        previous_content: ipv6,
        content: ipv6,
        ttl,
        proxied,
      });
    }
    return HttpResponse.json({
      ok: true,
      node_id: node.id,
      provider_id: node.dns_provider_id,
      provider_name: 'cf-example-dns',
      provider_kind: 'cloudflare',
      domain,
      zone_id: zoneId,
      changes,
    });
  }),
  http.post('/api/v1/nodes/:id/rotate-ip', async ({ params, request }) => {
    const nodeId = parseId(params.id);
    const existing = getMockNode(nodeId);
    if (!existing) return notFound('node');
    const body = (await request.json().catch(() => ({}))) as { family?: 'ipv4' | 'ipv6' };
    const family = body.family === 'ipv6' ? 'ipv6' : 'ipv4';
    const oldIp = family === 'ipv6' ? existing.public_ipv6 : existing.public_ipv4;
    const newIp = family === 'ipv6' ? '2001:db8::99' : '203.0.113.99';
    const updated = patchMockNode(
      existing.id,
      family === 'ipv6' ? { public_ipv6: newIp } : { public_ipv4: newIp },
    )!;
    return HttpResponse.json({
      ok: true,
      node_id: updated.id,
      family,
      old_ip: oldIp,
      new_ip: newIp,
      dns_updated: Boolean(updated.dns_provider_id),
      dns_domain: updated.public_domain || updated.dns_provider_meta?.record_name || '',
      reconciled: true,
      steps_completed: ['allocate', 'assign', 'dns', 'reconcile'],
      node: updated,
    });
  }),
];
