import { afterEach, describe, expect, it, vi } from 'vitest';
import { ByteBudgetError, MAX_TEMPLATE_BYTES, setCsrfToken } from '../../api/client';
import { alertsApi, queryKeys, settingsApi, usersApi } from '../../api/queries';

describe('queries.ts contract fixes', () => {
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

  it('sends ?status=active&search=alice for usersApi.list() and matches queryKeys.users.all', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    expect(queryKeys.users.all({ status: 'active', search: 'alice' })).toEqual([
      'users',
      { status: 'active', search: 'alice' },
    ]);

    await usersApi.list({ status: 'active', search: 'alice' });
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('/api/v1/users?status=active&search=alice');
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
});
