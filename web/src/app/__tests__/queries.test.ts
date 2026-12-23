import { afterEach, describe, expect, it, vi } from 'vitest';
import { ByteBudgetError, MAX_TEMPLATE_BYTES, setCsrfToken } from '@/api/client';
import { alertsApi, alertsKeys, alertsQueries } from '@/modules/alerts';
import { auditKeys, auditQueries } from '@/modules/audit';
import { chainsKeys, chainsQueries } from '@/modules/chains';
import { coresKeys, coresQueries } from '@/modules/cores';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import { metricsKeys, metricsQueries } from '@/modules/overview';
import { settingsApi } from '@/modules/settings';
import { usersApi, usersKeys } from '@/modules/users';

describe('domain query factories & API contracts', () => {
  afterEach(() => {
    setCsrfToken(null);
    vi.restoreAllMocks();
  });

  it('calls /api/v1/alerts/webhook/security/status for alertsApi.webhookStatus()', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          enabled: true,
          auth_header: 'X-Waygate-Webhook-Secret',
          endpoint_path: '/api/v1/alerts/webhook/security',
          max_body_bytes: 65536,
          rate_limit_per_min: 60,
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const status = await alertsApi.webhookStatus();
    expect(status.enabled).toBe(true);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('/api/v1/alerts/webhook/security/status');
  });

  it('sends ?status=active&q=alice&limit=25&offset=50 for usersApi.list() and matches usersKeys.all', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ items: [], total: 0 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    expect(usersKeys.all({ status: 'active', q: 'alice', limit: 25, offset: 50 })).toEqual([
      'users',
      { status: 'active', q: 'alice', limit: 25, offset: 50 },
    ]);

    await usersApi.list({ status: 'active', q: 'alice', limit: 25, offset: 50 });
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('/api/v1/users?status=active&q=alice&limit=25&offset=50');
  });

  it('enforces 256 KiB byte budget on xray_json_template in settingsApi.updateCore()', async () => {
    setCsrfToken('csrf-test-token');
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          reality_dest_default: 'example.com:443',
          reality_sni_default: 'example.com',
          xray_json_template: '{}',
          singbox_template: '{}',
          clash_template: '{}',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const oversized = 'x'.repeat(MAX_TEMPLATE_BYTES + 1);
    expect(() => settingsApi.updateCore({ xray_json_template: oversized })).toThrow(ByteBudgetError);
    expect(fetchSpy).not.toHaveBeenCalled();

    const valid = 'x'.repeat(128);
    await settingsApi.updateCore({ xray_json_template: valid });
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('/api/v1/settings');
  });

  it('keeps split domain queryOptions keys byte-for-byte identical to SSE invalidation keys', () => {
    expect(nodesQueries.list(true).queryKey).toEqual(['nodes', 'list', { enabled: true }]);
    expect(nodesQueries.list(true).queryKey).toEqual(nodesKeys.list(true));
    expect(nodesQueries.detail(7).queryKey).toEqual(['nodes', 'detail', 7]);
    expect(nodesQueries.detail(7).queryKey).toEqual(nodesKeys.detail(7));
    expect(nodesQueries.config(7, true).queryKey).toEqual(['nodes', 'config', 7, { revealSecrets: true }]);
    expect(nodesQueries.config(7, true).queryKey).toEqual(nodesKeys.config(7, true));
    expect(metricsQueries.summary().queryKey).toEqual(['metrics', 'summary']);
    expect(metricsQueries.summary().queryKey).toEqual(metricsKeys.summary());
    expect(metricsQueries.timeseries(7, '24h').queryKey).toEqual(['metrics', 'timeseries', 7, '24h']);
    expect(metricsQueries.timeseries(7, '24h').queryKey).toEqual(metricsKeys.timeseries(7, '24h'));
    expect(alertsQueries.events({ state: 'firing', limit: 50 }).queryKey).toEqual([
      'alerts',
      'events',
      { state: 'firing', limit: 50 },
    ]);
    expect(alertsQueries.events({ state: 'firing', limit: 50 }).queryKey).toEqual(
      alertsKeys.events({ state: 'firing', limit: 50 }),
    );
    expect(coresQueries.list().queryKey).toEqual(['cores']);
    expect(coresQueries.list().queryKey).toEqual(coresKeys.all());
    expect(chainsQueries.list().queryKey).toEqual(['chains']);
    expect(chainsQueries.list().queryKey).toEqual(chainsKeys.all());
    expect(auditQueries.list({ limit: 5 }).queryKey).toEqual(['audit', { limit: 5 }]);
    expect(auditQueries.list({ limit: 5 }).queryKey).toEqual(auditKeys.list({ limit: 5 }));
  });
});
