import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  ByteBudgetError,
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  assertByteBudget,
  clearCsrfToken,
  configureApiClient,
  getCsrfToken,
  openapiClient,
  parseRetryAfter,
  setCsrfToken,
  triStatePatch,
  unwrapOpenApi,
} from '../client';

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers);
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  return new Response(JSON.stringify(body), { ...init, headers });
}

describe('openapiClient', () => {
  beforeEach(() => {
    clearCsrfToken();
    configureApiClient({});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('injects X-Waygate-CSRF on unsafe methods and omits on public auth paths', async () => {
    setCsrfToken('csrf-initial-token');
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async () => jsonResponse({ ok: true }, { status: 200 }));

    await unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/sync', { params: { path: { id: 1 } } }));
    const syncInit = fetchSpy.mock.calls[0]?.[1];
    expect(syncInit?.credentials).toBe('same-origin');
    expect((syncInit?.headers as Record<string, string>)['X-Waygate-CSRF']).toBe('csrf-initial-token');

    await unwrapOpenApi(
      openapiClient.POST('/api/v1/auth/login', {
        body: { username: 'ops-admin', password: 'synthetic-password' },
      }),
    );
    const loginInit = fetchSpy.mock.calls[1]?.[1];
    expect((loginInit?.headers as Record<string, string>)['X-Waygate-CSRF']).toBeUndefined();

    await unwrapOpenApi(
      openapiClient.POST('/api/v1/auth/totp', { body: { challenge_token: 'chal-1', code: '123456' } }),
    );
    const totpInit = fetchSpy.mock.calls[2]?.[1];
    expect((totpInit?.headers as Record<string, string>)['X-Waygate-CSRF']).toBeUndefined();
  });

  it('rotates in-memory CSRF token on change-password, totp/enable, and totp/disable', async () => {
    const onCsrfRotated = vi.fn();
    configureApiClient({ onCsrfRotated });
    setCsrfToken('csrf-v1');

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ ok: true, csrf_token: 'csrf-v2' }))
      .mockResolvedValueOnce(jsonResponse({ ok: true, recovery_codes: ['AAAA-BBBB'], csrf_token: 'csrf-v3' }))
      .mockResolvedValueOnce(jsonResponse({ ok: true, csrf_token: 'csrf-v4' }));

    await unwrapOpenApi(
      openapiClient.POST('/api/v1/auth/change-password', {
        body: {
          current_password: 'old-password',
          new_password: 'new-password-123',
        },
      }),
    );
    expect(getCsrfToken()).toBe('csrf-v2');

    await unwrapOpenApi(openapiClient.POST('/api/v1/auth/totp/enable', { body: { code: '654321' } }));
    expect(getCsrfToken()).toBe('csrf-v3');
    expect((fetchSpy.mock.calls[1]?.[1]?.headers as Record<string, string>)['X-Waygate-CSRF']).toBe(
      'csrf-v2',
    );

    await unwrapOpenApi(
      openapiClient.POST('/api/v1/auth/totp/disable', {
        body: { password: 'new-password-123', code: '111222' },
      }),
    );
    expect(getCsrfToken()).toBe('csrf-v4');
    expect((fetchSpy.mock.calls[2]?.[1]?.headers as Record<string, string>)['X-Waygate-CSRF']).toBe(
      'csrf-v3',
    );
    expect(onCsrfRotated).toHaveBeenCalledTimes(3);
  });

  it('coalesces concurrent 403 csrf_failed retries through a single GET /api/v1/auth/me', async () => {
    setCsrfToken('stale-csrf');
    let meCalls = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/auth/me') {
        meCalls += 1;
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', role: 'owner', totp_enabled: true },
          csrf_token: 'fresh-csrf',
        });
      }

      const headers = (init?.headers ?? {}) as Record<string, string>;
      if (headers['X-Waygate-CSRF'] === 'stale-csrf') {
        return jsonResponse({ code: 'csrf_failed', error: 'Invalid CSRF token' }, { status: 403 });
      }
      return jsonResponse({ ok: true });
    });

    const [r1, r2] = await Promise.all([
      unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/sync', { params: { path: { id: 1 } } })),
      unwrapOpenApi(openapiClient.POST('/api/v1/nodes/{id}/sync', { params: { path: { id: 2 } } })),
    ]);

    expect(r1.ok).toBe(true);
    expect(r2.ok).toBe(true);
    expect(meCalls).toBe(1);
    expect(getCsrfToken()).toBe('fresh-csrf');
  });

  it('triggers onUnauthorized on 401 for authenticated routes but not on /auth/login or /auth/totp', async () => {
    const onUnauthorized = vi.fn();
    configureApiClient({ onUnauthorized });
    setCsrfToken('csrf-valid');

    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        jsonResponse({ code: 'unauthorized', error: 'Bad credentials' }, { status: 401 }),
      )
      .mockResolvedValueOnce(jsonResponse({ code: 'unauthorized', error: 'Bad TOTP' }, { status: 401 }))
      .mockResolvedValueOnce(
        jsonResponse({ code: 'unauthorized', error: 'Session expired' }, { status: 401 }),
      );

    await expect(
      unwrapOpenApi(
        openapiClient.POST('/api/v1/auth/login', { body: { username: 'ops-admin', password: 'wrong' } }),
      ),
    ).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).not.toHaveBeenCalled();

    await expect(
      unwrapOpenApi(
        openapiClient.POST('/api/v1/auth/totp', { body: { challenge_token: 'c', code: '000000' } }),
      ),
    ).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).not.toHaveBeenCalled();

    await expect(unwrapOpenApi(openapiClient.GET('/api/v1/nodes'))).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(getCsrfToken()).toBeNull();
  });

  it('serializes triStatePatch preserving null and omitting undefined', () => {
    const result = triStatePatch({
      note: undefined,
      expire_at: null,
      traffic_limit_bytes: 1073741824,
      enabled: false,
    });

    expect(result).toEqual({
      expire_at: null,
      traffic_limit_bytes: 1073741824,
      enabled: false,
    });
    expect('note' in result).toBe(false);
    expect('expire_at' in result).toBe(true);
  });

  it('enforces 256 KiB and 1 MiB UTF-8 byte budgets synchronously', () => {
    const exactTemplate = 'a'.repeat(MAX_TEMPLATE_BYTES);
    expect(() => assertByteBudget(exactTemplate, MAX_TEMPLATE_BYTES, 'Template')).not.toThrow();

    const overTemplate = 'a'.repeat(MAX_TEMPLATE_BYTES + 1);
    expect(() => assertByteBudget(overTemplate, MAX_TEMPLATE_BYTES, 'Template')).toThrow(ByteBudgetError);

    const multiByteOver = '€'.repeat(Math.ceil(MAX_JSON_BODY_BYTES / 3) + 1);
    expect(() => assertByteBudget(multiByteOver, MAX_JSON_BODY_BYTES, 'Config')).toThrow(ByteBudgetError);
  });

  it('parses 429 Retry-After, 503 service_busy, and 502 error envelopes verbatim', async () => {
    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        jsonResponse(
          { code: 'rate_limited', error: 'Too many requests' },
          { status: 429, headers: { 'Retry-After': '17' } },
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          { code: 'service_busy', error: 'Auth workers saturated' },
          { status: 503, headers: { 'Retry-After': '2' } },
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: 'reconcile_failed',
            error: 'Dial 198.51.100.10:8443 timeout',
            node_id: 2,
            node_name: 'exit-eu',
            stage: 'apply',
            reason: 'Dial 198.51.100.10:8443 timeout',
          },
          { status: 502 },
        ),
      );

    await expect(unwrapOpenApi(openapiClient.GET('/api/v1/nodes'))).rejects.toMatchObject({
      status: 429,
      code: 'rate_limited',
      retryAfterSec: 17,
    });

    await expect(
      unwrapOpenApi(openapiClient.POST('/api/v1/auth/login', { body: { username: 'a', password: 'b' } })),
    ).rejects.toMatchObject({
      status: 503,
      code: 'service_busy',
      retryAfterSec: 2,
    });

    await expect(
      unwrapOpenApi(
        openapiClient.POST('/api/v1/chains', {
          body: {
            name: 'test-chain',
            label: 'Test Chain',
            hops: [{ hop_order: 0, kind: 'node', node_id: 1 }],
          },
        }),
      ),
    ).rejects.toMatchObject({
      status: 502,
      code: 'reconcile_failed',
      error: 'Dial 198.51.100.10:8443 timeout',
      nodeId: 2,
      nodeName: 'exit-eu',
      stage: 'apply',
      reason: 'Dial 198.51.100.10:8443 timeout',
    });
  });

  it('fetches PostgreSQL status via GET /api/v1/system/database without CSRF header', async () => {
    setCsrfToken('csrf-unused-on-get');
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          engine: 'postgresql',
          status: 'ok',
          server_version: '17.4',
          schema_version: 1,
          pool: { acquired_conns: 1, idle_conns: 2, total_conns: 3, max_conns: 25 },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const res = await unwrapOpenApi(openapiClient.GET('/api/v1/system/database'));
    expect(fetchSpy.mock.calls[0]?.[1]?.method).toBe('GET');
    expect(
      (fetchSpy.mock.calls[0]?.[1]?.headers as Record<string, string>)['X-Waygate-CSRF'],
    ).toBeUndefined();
    expect(res.engine).toBe('postgresql');
    expect(res.status).toBe('ok');
    expect(res.schema_version).toBe(1);
  });

  it('parseRetryAfter returns null for negative/zero numbers and non-dates, and seconds for positive values', () => {
    expect(parseRetryAfter('-5')).toBeNull();
    expect(parseRetryAfter('0')).toBeNull();
    expect(parseRetryAfter('  -120  ')).toBeNull();
    expect(parseRetryAfter('not-a-date')).toBeNull();
    expect(parseRetryAfter('')).toBeNull();
    expect(parseRetryAfter(null)).toBeNull();
    expect(parseRetryAfter('12')).toBe(12);

    const futureDate = new Date(Date.now() + 30_000).toUTCString();
    const parsed = parseRetryAfter(futureDate);
    expect(parsed).not.toBeNull();
    expect(parsed).toBeGreaterThanOrEqual(25);
    expect(parsed).toBeLessThanOrEqual(35);
  });

  it('routes openapiClient through relative transport with CSRF, sync warnings, and transparent 403 step_up_required retry', async () => {
    const onSyncWarning = vi.fn();
    const onStepUpRequired = vi.fn().mockResolvedValueOnce(true).mockResolvedValueOnce(false);
    configureApiClient({ onSyncWarning, onStepUpRequired });
    setCsrfToken('csrf-openapi-1');

    let syncAttempts = 0;
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url === '/api/v1/nodes/7/sync') {
        syncAttempts += 1;
        if (syncAttempts === 1) {
          return jsonResponse(
            { code: 'step_up_required', error: 'Re-authentication required' },
            { status: 403 },
          );
        }
        return jsonResponse(
          { ok: true, node_id: 7, config_hash: 'hash-7' },
          { status: 200, headers: { 'X-Waygate-Sync-Warning': 'Node config applied with drift warning' } },
        );
      }
      if (url === '/api/v1/cluster/apply') {
        return jsonResponse(
          { code: 'step_up_required', error: 'Re-authentication required' },
          { status: 403 },
        );
      }
      if (url === '/api/v1/auth/me') {
        return jsonResponse({
          admin: { id: 1, username: 'ops-admin', totp_enabled: true },
          csrf_token: 'csrf-openapi-2',
        });
      }
      throw new Error(`Unexpected fetch: ${url} (${init?.method ?? 'GET'})`);
    });

    const syncRes = await unwrapOpenApi(
      openapiClient.POST('/api/v1/nodes/{id}/sync', { params: { path: { id: 7 } } }),
    );
    expect(syncRes).toEqual({ ok: true, node_id: 7, config_hash: 'hash-7' });
    expect(onStepUpRequired).toHaveBeenCalledTimes(1);
    expect(onSyncWarning).toHaveBeenCalledWith('Node config applied with drift warning');
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('/api/v1/nodes/7/sync');
    expect((fetchSpy.mock.calls[0]?.[1]?.headers as Record<string, string>)['X-Waygate-CSRF']).toBe(
      'csrf-openapi-1',
    );

    // When step-up is cancelled (returns false), the original 403 ApiError propagates
    await expect(unwrapOpenApi(openapiClient.POST('/api/v1/cluster/apply'))).rejects.toMatchObject({
      status: 403,
      code: 'step_up_required',
    });
    expect(onStepUpRequired).toHaveBeenCalledTimes(2);

    // CSRF rotation also runs through unwrapOpenApi
    await unwrapOpenApi(openapiClient.GET('/api/v1/auth/me'));
    expect(getCsrfToken()).toBe('csrf-openapi-2');
  });
});
