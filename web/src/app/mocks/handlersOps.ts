import { HttpResponse, http } from 'msw';
import type { Schemas } from '@/api/types';
import { MOCK_SYSTEM_DATABASE, STORY_NOW } from './fixtures';
import { MOCK_CORE_RELEASES } from './fixturesCoreReleases';
import { buildMockSubPagePreviewHtml, type MockSubPagePreviewOptions } from './subPagePreviewMock';
import {
  MOCK_ADMINS,
  MOCK_ALERT_EVENTS,
  MOCK_ALERT_MUTES,
  MOCK_ALERT_RULES,
  MOCK_AUDIT_LOGS,
  MOCK_CORE_SETTINGS,
  MOCK_GENERAL_SETTINGS,
  MOCK_SUB_PAGE_SETTINGS,
  MOCK_TELEGRAM_SETTINGS,
  MOCK_WEBHOOK_STATUS,
  buildMockTimeseries,
} from './fixturesOps';
import { listMockIpChecks, runMockIpChecks } from './ipStore';
import {
  buildMockMetricsSummary,
  buildMockNodeMetricSummary,
  getMockNode,
  isMockNodeConfigured,
  markMockNodeCoreInstalled,
  normalizeMockCoreType,
  normalizeMockVersion,
  switchMockNodeCore,
} from './nodeStore';
import { markAllEnabledMockNodesPending } from './pendingStore';
import { mockNotFound as notFound, parseMockId as parseId } from './handlerUtils';

let mockGeneralSettingsState: Schemas['GeneralSettingsDTO'] = {
  ...MOCK_GENERAL_SETTINGS,
  sub_mirror_urls: [...MOCK_GENERAL_SETTINGS.sub_mirror_urls],
};

export function getMockGeneralSettings(): Schemas['GeneralSettingsDTO'] {
  return {
    ...mockGeneralSettingsState,
    sub_mirror_urls: [...mockGeneralSettingsState.sub_mirror_urls],
  };
}

export function resetMockGeneralSettings(): void {
  mockGeneralSettingsState = {
    ...MOCK_GENERAL_SETTINGS,
    sub_mirror_urls: [...MOCK_GENERAL_SETTINGS.sub_mirror_urls],
  };
}

function parseRange(raw: string | null): Schemas['TimeseriesRange'] {
  if (raw === '1h' || raw === '6h' || raw === '24h' || raw === '7d') return raw;
  return '1h';
}

interface MockInstallJob {
  status: Schemas['CoreInstallStatusDTO'];
  pollsRemaining: number;
}

const mockCoreInstallJobs = new Map<number, MockInstallJob>();

export function clearMockCoreInstallJob(nodeId: number): void {
  mockCoreInstallJobs.delete(nodeId);
}

export function resetMockCoreInstallJobs(): void {
  mockCoreInstallJobs.clear();
}

export const opsHandlers = [
  // Metrics
  http.get('/api/v1/metrics/summary', () => HttpResponse.json(buildMockMetricsSummary())),
  http.get('/api/v1/metrics/timeseries', ({ request }) => {
    const url = new URL(request.url);
    const nodeId = parseId(url.searchParams.get('node_id') ?? '1') || 1;
    const range = parseRange(url.searchParams.get('range'));
    const node = getMockNode(nodeId);
    return HttpResponse.json(
      buildMockTimeseries(
        nodeId,
        range,
        node
          ? { baseNode: buildMockNodeMetricSummary(node), coreConfigured: isMockNodeConfigured(node) }
          : undefined,
      ),
    );
  }),

  // Alerts, Mutes & Webhook
  http.get('/api/v1/alerts/rules', () => HttpResponse.json({ items: MOCK_ALERT_RULES })),
  http.post('/api/v1/alerts/rules', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateAlertRuleRequest']>;
    const created: Schemas['AlertRuleDTO'] = {
      id: 99,
      name: body.name || 'Custom Alert',
      builtin_key: null,
      is_builtin: false,
      metric: body.metric || 'cpu_pct',
      operator: body.operator || '>',
      threshold: body.threshold ?? 90,
      duration_sec: body.duration_sec ?? 300,
      severity: body.severity || 'warning',
      enabled: body.enabled ?? true,
      muted_until: null,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.patch('/api/v1/alerts/rules/:id', async ({ params, request }) => {
    const rule = MOCK_ALERT_RULES.find((r) => r.id === parseId(params.id));
    if (!rule) return notFound('alert rule');
    const patch = (await request.json().catch(() => ({}))) as Partial<Schemas['AlertRuleDTO']>;
    return HttpResponse.json({ ...rule, ...patch });
  }),
  http.delete('/api/v1/alerts/rules/:id', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/alerts/events', ({ request }) => {
    const url = new URL(request.url);
    const state = url.searchParams.get('state');
    const source = url.searchParams.get('source');
    let items: Schemas['AlertEventDTO'][] = MOCK_ALERT_EVENTS;
    if (state === 'firing' || state === 'resolved') items = items.filter((e) => e.state === state);
    if (source === 'rule' || source === 'webhook') items = items.filter((e) => e.source === source);
    return HttpResponse.json({ items });
  }),
  http.get('/api/v1/alerts/mutes', () => HttpResponse.json({ items: MOCK_ALERT_MUTES })),
  http.post('/api/v1/alerts/mutes', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['CreateAlertMuteRequest']>;
    const created: Schemas['AlertMuteDTO'] = {
      id: 399,
      rule_id: body.rule_id ?? null,
      rule_name: body.rule_id ? (MOCK_ALERT_RULES.find((r) => r.id === body.rule_id)?.name ?? '') : '',
      node_id: body.node_id ?? null,
      node_name: body.node_id ? (getMockNode(body.node_id)?.name ?? '') : '',
      mode: body.preset === 'until_resolved' ? 'until_resolved' : 'duration',
      muted_until:
        body.preset === 'until_resolved'
          ? null
          : new Date(
              Date.now() +
                (body.preset === '24h'
                  ? 24 * 60
                  : body.preset === '8h'
                    ? 8 * 60
                    : body.preset === '15m'
                      ? 15
                      : 60) *
                  60_000,
            ).toISOString(),
      reason: body.reason || '',
      created_by: 'admin-ops',
      created_at: STORY_NOW,
    };
    return HttpResponse.json(created, { status: 201 });
  }),
  http.delete('/api/v1/alerts/mutes/:id', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/alerts/webhook/security/status', () => HttpResponse.json(MOCK_WEBHOOK_STATUS)),
  http.post('/api/v1/alerts/webhook/security', () =>
    HttpResponse.json({ ok: true, event_id: 599, muted: false }),
  ),

  // IP Checks
  http.get('/api/v1/ip/checks', ({ request }) => {
    const url = new URL(request.url);
    const nodeIdRaw = url.searchParams.get('node_id');
    const limitRaw = url.searchParams.get('limit');
    const nodeId = nodeIdRaw ? parseId(nodeIdRaw) : undefined;
    const limit = limitRaw ? parseId(limitRaw) : undefined;
    return HttpResponse.json({ items: listMockIpChecks({ nodeId, limit }) });
  }),
  http.post('/api/v1/ip/checks/run', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as { node_id?: number };
    return HttpResponse.json({ items: runMockIpChecks(body.node_id) });
  }),

  // Audit, Admins & Settings
  http.get('/api/v1/audit', ({ request }) => {
    const url = new URL(request.url);
    const actor = (url.searchParams.get('actor') ?? '').trim().toLowerCase();
    const action = (url.searchParams.get('action') ?? '').trim().toLowerCase();
    const targetKind = (url.searchParams.get('target_kind') ?? '').trim().toLowerCase();
    const targetId = (url.searchParams.get('target_id') ?? '').trim().toLowerCase();
    const limitRaw = url.searchParams.get('limit');
    const offsetRaw = url.searchParams.get('offset');
    let items = MOCK_AUDIT_LOGS;
    if (actor) items = items.filter((row) => row.actor.toLowerCase().includes(actor));
    if (action) items = items.filter((row) => row.action.toLowerCase().includes(action));
    if (targetKind) items = items.filter((row) => row.target_kind.toLowerCase() === targetKind);
    if (targetId) items = items.filter((row) => row.target_id.toLowerCase() === targetId);
    const offset = offsetRaw ? Math.max(0, Number.parseInt(offsetRaw, 10) || 0) : 0;
    const limit = limitRaw ? Math.max(1, Number.parseInt(limitRaw, 10) || items.length) : items.length;
    return HttpResponse.json({ items: items.slice(offset, offset + limit) });
  }),
  http.get('/api/v1/admins', () => HttpResponse.json({ items: MOCK_ADMINS })),
  http.post('/api/v1/admins', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as {
      username?: string;
      role?: Schemas['AdminRole'];
    };
    return HttpResponse.json(
      {
        id: 99,
        username: body.username || 'operator-new',
        role: body.role || 'owner',
        totp_enabled: false,
        created_at: STORY_NOW,
        updated_at: STORY_NOW,
      },
      { status: 201 },
    );
  }),
  http.patch('/api/v1/admins/:id', async ({ params, request }) => {
    const target = MOCK_ADMINS.find((item) => item.id === parseId(params.id));
    if (!target) return notFound('admin');
    const body = (await request.json().catch(() => ({}))) as { role?: Schemas['AdminRole'] };
    const nextRole = body.role ?? target.role;
    const ownerCount = MOCK_ADMINS.filter((item) => item.role === 'owner').length;
    if (target.role === 'owner' && nextRole !== 'owner' && ownerCount <= 1) {
      return HttpResponse.json(
        { code: 'conflict', error: 'cannot demote the last remaining owner' },
        { status: 409 },
      );
    }
    return HttpResponse.json({
      ...target,
      role: nextRole,
      updated_at: STORY_NOW,
    });
  }),
  http.delete('/api/v1/admins/:id', () => HttpResponse.json({ ok: true })),
  http.post('/api/v1/admins/:id/reset-password', () => HttpResponse.json({ ok: true })),
  http.get('/api/v1/settings', () => HttpResponse.json(MOCK_CORE_SETTINGS)),
  http.put('/api/v1/settings', async ({ request }) => {
    const next = { ...MOCK_CORE_SETTINGS, ...((await request.json().catch(() => ({}))) as object) };
    markAllEnabledMockNodesPending('config_changed');
    return HttpResponse.json(next);
  }),
  http.get('/api/v1/settings/general', () => HttpResponse.json(getMockGeneralSettings())),
  http.put('/api/v1/settings/general', async ({ request }) => {
    const patch = (await request.json().catch(() => ({}))) as Partial<Schemas['GeneralSettingsDTO']>;
    mockGeneralSettingsState = {
      ...mockGeneralSettingsState,
      ...patch,
      sub_mirror_urls: Array.isArray(patch.sub_mirror_urls)
        ? [...patch.sub_mirror_urls]
        : [...mockGeneralSettingsState.sub_mirror_urls],
    };
    return HttpResponse.json(getMockGeneralSettings());
  }),
  http.get('/api/v1/settings/telegram', () => HttpResponse.json(MOCK_TELEGRAM_SETTINGS)),
  http.put('/api/v1/settings/telegram', async ({ request }) =>
    HttpResponse.json({
      ...MOCK_TELEGRAM_SETTINGS,
      ...((await request.json().catch(() => ({}))) as object),
    }),
  ),
  http.post('/api/v1/notify/test', () => HttpResponse.json({ ok: true, sent_to: 1 })),
  http.get('/api/v1/settings/subscription-page', () => HttpResponse.json(MOCK_SUB_PAGE_SETTINGS)),
  http.put('/api/v1/settings/subscription-page', async ({ request }) =>
    HttpResponse.json({
      ...MOCK_SUB_PAGE_SETTINGS,
      ...((await request.json().catch(() => ({}))) as object),
    }),
  ),
  http.post('/api/v1/settings/subscription-page/preview', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as MockSubPagePreviewOptions;
    return HttpResponse.json({
      csp: "default-src 'none'; style-src 'unsafe-inline'",
      html: buildMockSubPagePreviewHtml(body),
    });
  }),
  http.post('/api/v1/settings/subscription-page/reset', () => HttpResponse.json(MOCK_SUB_PAGE_SETTINGS)),
  http.post('/api/v1/nodes/probe-agent', async ({ request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['ProbeAgentRequest']>;
    return HttpResponse.json({
      agent_addr: body.agent_addr || '10.250.0.10:9223',
      reachable: true,
      agent_version: '0.5.0',
      core_type: 'none',
      core_configured: false,
      core_running: false,
      hostname: 'edge-probe-01.example.com',
      os: 'linux',
      distro: 'Debian 12',
      arch: 'amd64',
      detected_ipv4: '198.51.100.10',
      detected_ipv6: '2001:db8::10',
      detected_wg_ip: '10.250.0.10',
      installed_cores: [
        { type: 'xray', available: true, version: '25.5.1', service_active: false, managed: true },
        { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
      ],
    });
  }),
  http.post('/api/v1/nodes/:id/core/switch', async ({ params, request }) => {
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['SwitchNodeCoreRequest']>;
    const target = normalizeMockCoreType(body.core_type || 'none');
    const switched = switchMockNodeCore(parseId(params.id), target);
    if (!switched) {
      return notFound('node');
    }
    const configured = switched.node.core_type !== 'none';
    return HttpResponse.json({
      ok: true,
      node_id: switched.node.id,
      previous_core_type: switched.previousCoreType,
      core_type: switched.node.core_type ?? 'none',
      stopped_previous: switched.previousCoreType !== 'none',
      active: configured,
      core_version: switched.coreVersion,
      installed_cores: switched.installedCores,
      node: switched.node,
    });
  }),
  http.get('/api/v1/nodes/:id/core/releases', ({ params, request }) => {
    const nodeId = parseId(params.id);
    const node = getMockNode(nodeId);
    if (!node) {
      return notFound('node');
    }
    const url = new URL(request.url);
    const rawCoreType = (url.searchParams.get('core_type') ?? 'xray').trim().toLowerCase();
    if (rawCoreType !== 'xray' && rawCoreType !== 'singbox') {
      return HttpResponse.json(
        { code: 'bad_request', error: 'core_type must be xray or singbox' },
        { status: 400 },
      );
    }
    const includePrerelease = url.searchParams.get('include_prerelease') === 'true';
    const catalog = MOCK_CORE_RELEASES[rawCoreType];
    const items = includePrerelease ? catalog.items : catalog.items.filter((item) => !item.prerelease);
    return HttpResponse.json({
      core_type: rawCoreType,
      arch: 'amd64',
      repo: catalog.repo,
      fetched_at: STORY_NOW,
      items,
    });
  }),
  http.post('/api/v1/nodes/:id/core/install', async ({ params, request }) => {
    const nodeId = parseId(params.id);
    const node = getMockNode(nodeId);
    if (!node) {
      return notFound('node');
    }
    const body = (await request.json().catch(() => ({}))) as Partial<Schemas['InstallNodeCoreRequest']>;
    if (body.core_type !== 'xray' && body.core_type !== 'singbox') {
      return HttpResponse.json(
        { code: 'bad_request', error: 'core binary installation is only supported for xray and singbox' },
        { status: 400 },
      );
    }
    const targetCore = body.core_type;
    const version = (body.version ?? '').trim();
    const sha256 = (body.sha256 ?? '').trim().toLowerCase();
    const delivery = body.delivery === 'proxy_via_cp' ? 'proxy_via_cp' : 'direct';
    const reinstall = Boolean(body.reinstall);
    if (!version || (sha256 && !/^[0-9a-f]{64}$/.test(sha256))) {
      return HttpResponse.json(
        { code: 'bad_request', error: 'version and valid 64-character hex sha256 are required' },
        { status: 400 },
      );
    }
    const installedEntry = node.installed_cores?.find((c) => c.type === targetCore && c.available);
    const currentVersion = normalizeMockVersion(
      installedEntry?.version ||
        (targetCore === 'xray' ? node.last_xray_version : '') ||
        (node.core_type === targetCore ? node.last_core_version : ''),
    );
    if (!reinstall && currentVersion && normalizeMockVersion(version) === currentVersion) {
      return HttpResponse.json(
        {
          code: 'version_already_installed',
          error: `${targetCore} ${version} is already installed; enable reinstall to overwrite`,
        },
        { status: 409 },
      );
    }
    const jobId = `inst-mock-${nodeId}-${targetCore}-${version.replace(/[^0-9A-Za-z.-]/g, '')}`;
    mockCoreInstallJobs.set(nodeId, {
      pollsRemaining: 3,
      status: {
        job_id: jobId,
        core_type: targetCore,
        state: 'downloading',
        version,
        previous_version: currentVersion
          ? targetCore === 'xray'
            ? `v${currentVersion}`
            : currentVersion
          : undefined,
        reinstall,
        progress_pct: 25,
        started_at: STORY_NOW,
      },
    });
    return HttpResponse.json(
      {
        job_id: jobId,
        core_type: targetCore,
        version,
        state: 'downloading',
        delivery,
      },
      { status: 202 },
    );
  }),
  http.get('/api/v1/nodes/:id/core/install/status', ({ params }) => {
    const nodeId = parseId(params.id);
    const node = getMockNode(nodeId);
    if (!node) {
      return notFound('node');
    }
    const job = mockCoreInstallJobs.get(nodeId);
    if (!job) {
      return HttpResponse.json({ state: 'idle', progress_pct: 0 } satisfies Schemas['CoreInstallStatusDTO']);
    }
    if (job.pollsRemaining === 3) {
      job.pollsRemaining = 2;
      job.status = { ...job.status, state: 'verifying', progress_pct: 52 };
    } else if (job.pollsRemaining === 2) {
      job.pollsRemaining = 1;
      job.status = { ...job.status, state: 'testing', progress_pct: 74 };
    } else if (job.pollsRemaining === 1) {
      job.pollsRemaining = 0;
      const jobCoreType = job.status.core_type === 'singbox' ? 'singbox' : 'xray';
      if (job.status.version) {
        markMockNodeCoreInstalled(nodeId, jobCoreType, job.status.version);
      }
      job.status = {
        ...job.status,
        state: 'succeeded',
        progress_pct: 100,
        finished_at: STORY_NOW,
      };
    }
    return HttpResponse.json(job.status);
  }),
  http.get('/api/v1/ready', () => HttpResponse.json({ status: 'ready' })),
  http.get('/api/v1/system/database', () => HttpResponse.json(MOCK_SYSTEM_DATABASE)),
];
