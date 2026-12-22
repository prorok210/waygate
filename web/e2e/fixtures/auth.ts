import crypto from 'node:crypto';
import { expect, type Page } from '@playwright/test';
import type { Schemas } from '../../src/api/types';
import type { MockAgentHandle } from './mock-agent';
import {
  buildCreateAlertMutePayload,
  buildCreateAlertRulePayload,
  buildCreateChainPayload,
  buildCreateGatewayPayload,
  buildCreateNodePayload,
  buildCreateProviderPayload,
  buildCreateSubscriptionPayload,
  buildCreateUserPayload,
  type CreateAlertMuteOverrides,
} from './test-data';

const BASE32_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

const PUBLIC_AUTH_PATHS = new Set(['/api/v1/auth/login', '/api/v1/auth/totp']);
const CSRF_SYNC_PATHS = new Set([
  '/api/v1/auth/login',
  '/api/v1/auth/totp',
  '/api/v1/auth/me',
  '/api/v1/auth/change-password',
  '/api/v1/auth/totp/enable',
  '/api/v1/auth/totp/disable',
]);

export function decodeBase32(secret: string): Buffer {
  const normalized = secret
    .toUpperCase()
    .replace(/[\s=-]+$/g, '')
    .replace(/\s+/g, '');
  let bits = 0;
  let value = 0;
  const bytes: number[] = [];

  for (const ch of normalized) {
    if (ch === '=') continue;
    const idx = BASE32_ALPHABET.indexOf(ch);
    if (idx === -1) {
      throw new Error(`Invalid Base32 character in TOTP secret: ${ch}`);
    }
    value = (value << 5) | idx;
    bits += 5;
    if (bits >= 8) {
      bytes.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }

  return Buffer.from(bytes);
}

export function generateTotpCode(base32Secret: string, timestampMs: number = Date.now()): string {
  const key = decodeBase32(base32Secret);
  const counter = Math.floor(timestampMs / 1000 / 30);
  const counterBuf = Buffer.alloc(8);
  counterBuf.writeBigUInt64BE(BigInt(counter));

  const hmac = crypto.createHmac('sha1', key).update(counterBuf).digest();
  const offset = (hmac[hmac.length - 1] ?? 0) & 0x0f;
  const binary =
    (((hmac[offset] ?? 0) & 0x7f) << 24) |
    (((hmac[offset + 1] ?? 0) & 0xff) << 16) |
    (((hmac[offset + 2] ?? 0) & 0xff) << 8) |
    ((hmac[offset + 3] ?? 0) & 0xff);

  return (binary % 1_000_000).toString(10).padStart(6, '0');
}

/**
 * Waits if the current 30-second RFC 6238 TOTP step has fewer than `minRemainingMs` left,
 * preventing step-boundary rollover races across `step - 1 / step 0 / step + 1` checks.
 */
export async function waitForSafeTotpWindow(minRemainingMs = 8_000): Promise<void> {
  const periodMs = 30_000;
  const msIntoStep = Date.now() % periodMs;
  const remainingMs = periodMs - msIntoStep;
  if (remainingMs < minRemainingMs) {
    await new Promise((resolve) => setTimeout(resolve, remainingMs + 500));
  }
}

/**
 * Returns a 6-digit code guaranteed NOT to match any of the 3 accepted skew steps (-1, 0, +1).
 */
export function generateInvalidTotpCode(base32Secret: string, timestampMs: number = Date.now()): string {
  const validCodes = new Set([
    generateTotpCode(base32Secret, timestampMs - 30_000),
    generateTotpCode(base32Secret, timestampMs),
    generateTotpCode(base32Secret, timestampMs + 30_000),
  ]);
  for (const candidate of ['000000', '111111', '222222', '333333', '444444']) {
    if (!validCodes.has(candidate)) {
      return candidate;
    }
  }
  return '999999';
}

/**
 * Asserts a toast notification matching `matcher` is visible without colliding with
 * previously stacked toasts or unrelated page copy.
 */
export async function expectToast(
  page: Page,
  matcher: string | RegExp,
  options?: { timeout?: number },
): Promise<void> {
  const toast = page.locator('[data-slot="toast"]').filter({ hasText: matcher }).first();
  await expect(toast).toBeVisible(options);
}

export async function dismissAllToasts(page: Page): Promise<void> {
  const buttons = page.locator(
    '[data-slot="toast"]:not([data-ending-style]) button[aria-label="Dismiss notification"]',
  );
  while ((await buttons.count()) > 0) {
    await buttons
      .first()
      .click()
      .catch(() => undefined);
  }
  await expect(page.locator('[data-slot="toast"]')).toHaveCount(0);
}

export class ApiTestError extends Error {
  readonly status: number;
  readonly code: string;
  readonly error: string;
  readonly retryAfterSec: number | null;

  constructor(options: { status: number; code: string; error: string; retryAfterSec?: number | null }) {
    super(`HTTP ${options.status} [${options.code}]: ${options.error}`);
    this.name = 'ApiTestError';
    this.status = options.status;
    this.code = options.code;
    this.error = options.error;
    this.retryAfterSec = options.retryAfterSec ?? null;
  }
}

function normalizePath(reqPath: string): string {
  const idx = reqPath.indexOf('?');
  return idx >= 0 ? reqPath.slice(0, idx) : reqPath;
}

function isUnsafeMethod(method: string): boolean {
  const upper = method.toUpperCase();
  return upper === 'POST' || upper === 'PUT' || upper === 'PATCH' || upper === 'DELETE';
}

function parseRetryAfter(headerValue: string | null): number | null {
  if (!headerValue) return null;
  const parsed = Number.parseInt(headerValue.trim(), 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
}

export class ApiTestClient {
  readonly baseUrl: string;
  private readonly cookies = new Map<string, string>();
  private csrfToken: string | null = null;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl.replace(/\/+$/, '');
  }

  getCsrfToken(): string | null {
    return this.csrfToken;
  }

  setCsrfToken(token: string | null): void {
    this.csrfToken = token && token.length > 0 ? token : null;
  }

  setCookies(cookies: ReadonlyArray<{ name: string; value: string }>): void {
    for (const cookie of cookies) {
      if (cookie.name && cookie.value) {
        this.cookies.set(cookie.name, cookie.value);
      }
    }
    const csrfCookie = this.cookies.get('waygate_csrf');
    if (csrfCookie) {
      this.csrfToken = csrfCookie;
    }
  }

  clearAuth(): void {
    this.cookies.clear();
    this.csrfToken = null;
  }

  cloneSession(): ApiTestClient {
    const cloned = new ApiTestClient(this.baseUrl);
    for (const [name, value] of this.cookies.entries()) {
      cloned.cookies.set(name, value);
    }
    cloned.setCsrfToken(this.csrfToken);
    return cloned;
  }

  getCookieHeader(): string {
    return Array.from(this.cookies.entries())
      .map(([name, value]) => `${name}=${value}`)
      .join('; ');
  }

  getCookie(name: string): string | undefined {
    return this.cookies.get(name);
  }

  toPlaywrightCookies(): Array<{
    name: string;
    value: string;
    url: string;
    httpOnly: boolean;
    sameSite: 'Strict';
  }> {
    return Array.from(this.cookies.entries()).map(([name, value]) => ({
      name,
      value,
      url: this.baseUrl,
      httpOnly: name === 'waygate_session',
      sameSite: 'Strict' as const,
    }));
  }

  async get<T>(reqPath: string): Promise<T> {
    return this.request<T>('GET', reqPath);
  }

  async post<T>(reqPath: string, body?: unknown): Promise<T> {
    return this.request<T>('POST', reqPath, body);
  }

  async put<T>(reqPath: string, body?: unknown): Promise<T> {
    return this.request<T>('PUT', reqPath, body);
  }

  async patch<T>(reqPath: string, body?: unknown): Promise<T> {
    return this.request<T>('PATCH', reqPath, body);
  }

  async delete<T>(reqPath: string): Promise<T> {
    return this.request<T>('DELETE', reqPath);
  }

  async requestRaw(
    method: string,
    reqPath: string,
    body?: unknown,
    extraHeaders: Record<string, string> = {},
  ): Promise<Response> {
    const normalized = normalizePath(reqPath);
    const headers: Record<string, string> = {
      Accept: 'application/json',
      ...extraHeaders,
    };

    const cookieHeader = this.getCookieHeader();
    if (cookieHeader) {
      headers['Cookie'] = cookieHeader;
    }

    if (isUnsafeMethod(method)) {
      headers['Origin'] = this.baseUrl;
      if (!PUBLIC_AUTH_PATHS.has(normalized) && this.csrfToken) {
        headers['X-Waygate-CSRF'] = this.csrfToken;
      }
    }

    let serializedBody: string | undefined;
    if (body !== undefined) {
      serializedBody = JSON.stringify(body);
      headers['Content-Type'] = 'application/json';
    }

    const res = await fetch(`${this.baseUrl}${reqPath}`, {
      method,
      headers,
      body: serializedBody,
    });

    this.ingestCookies(res);
    return res;
  }

  async request<T>(method: string, reqPath: string, body?: unknown, isRetry = false): Promise<T> {
    const normalized = normalizePath(reqPath);
    const res = await this.requestRaw(method, reqPath, body);

    if (!res.ok) {
      const retryAfterSec = parseRetryAfter(res.headers.get('Retry-After'));
      const text = await res.text();
      let code = `http_${res.status}`;
      let error = text.trim() || res.statusText || 'Request failed';
      try {
        const parsed = JSON.parse(text) as { code?: unknown; error?: unknown };
        if (typeof parsed.code === 'string') code = parsed.code;
        if (typeof parsed.error === 'string') error = parsed.error;
      } catch {
        // Non-JSON error response.
      }

      if (res.status === 403 && code === 'csrf_failed' && !isRetry && !PUBLIC_AUTH_PATHS.has(normalized)) {
        const me = await this.get<Schemas['MeResponse']>('/api/v1/auth/me');
        if (me.csrf_token) {
          this.setCsrfToken(me.csrf_token);
          return this.request<T>(method, reqPath, body, true);
        }
      }

      throw new ApiTestError({ status: res.status, code, error, retryAfterSec });
    }

    if (res.status === 204) {
      return undefined as T;
    }

    const contentType = res.headers.get('Content-Type') ?? '';
    if (!contentType.includes('application/json')) {
      return (await res.text()) as unknown as T;
    }

    const data = (await res.json()) as T;
    this.syncCsrfFromResponse(normalized, data);
    return data;
  }

  private ingestCookies(res: Response): void {
    const setCookies = res.headers.getSetCookie?.() ?? [];
    for (const raw of setCookies) {
      const pair = raw.split(';', 1)[0];
      if (!pair) continue;
      const eqIdx = pair.indexOf('=');
      if (eqIdx <= 0) continue;
      const name = pair.slice(0, eqIdx).trim();
      const value = pair.slice(eqIdx + 1).trim();
      if (!value) {
        this.cookies.delete(name);
      } else {
        this.cookies.set(name, value);
      }
    }
    const csrfCookie = this.cookies.get('waygate_csrf');
    if (csrfCookie) {
      this.csrfToken = csrfCookie;
    }
  }

  private syncCsrfFromResponse(normalizedPath: string, data: unknown): void {
    if (!CSRF_SYNC_PATHS.has(normalizedPath)) return;
    if (typeof data !== 'object' || data === null) return;
    const candidate = (data as { csrf_token?: unknown }).csrf_token;
    if (typeof candidate === 'string' && candidate.length > 0) {
      this.setCsrfToken(candidate);
    }
  }
}

export async function stepUpViaAPI(
  client: ApiTestClient,
  password: string,
  totpOrRecoveryCode?: string,
): Promise<void> {
  const payload = totpOrRecoveryCode ? { password, totp_code: totpOrRecoveryCode } : { password };
  await client.post('/api/v1/auth/step-up', payload);
}

export async function confirmStepUpDialog(page: Page, password: string, totpCode?: string): Promise<void> {
  const pwInput = page.locator('#step-up-password');
  await pwInput.waitFor({ state: 'visible', timeout: 10_000 });
  await pwInput.fill(password);
  if (totpCode) {
    await page.locator('#step-up-totp-code').fill(totpCode);
  }
  await page.getByRole('button', { name: 'Verify & Continue' }).click();
  await expect(pwInput).toBeHidden({ timeout: 10_000 });
}

export async function confirmStepUpDialogIfPrompted(
  page: Page,
  password: string,
  timeoutMs = 2_500,
): Promise<boolean> {
  const pwInput = page.locator('#step-up-password');
  const visible = await pwInput
    .waitFor({ state: 'visible', timeout: timeoutMs })
    .then(() => true)
    .catch(() => false);
  if (!visible) return false;
  await pwInput.fill(password);
  await page.getByRole('button', { name: 'Verify & Continue' }).click();
  await expect(pwInput).toBeHidden({ timeout: 10_000 });
  return true;
}

const cachedSteppedUpClients = new Map<string, { client: ApiTestClient; steppedUpAtMs: number }>();

const STEP_UP_CACHE_TTL_MS = 7 * 60 * 1000;

async function getCachedSteppedUpClient(
  baseUrl: string,
  username = 'e2eadmin',
  password = 'E2eAdminPass!2026',
): Promise<ApiTestClient> {
  const key = `${baseUrl}|${username}`;
  const existing = cachedSteppedUpClients.get(key);
  if (existing && Date.now() - existing.steppedUpAtMs < STEP_UP_CACHE_TTL_MS) {
    const me = await existing.client.requestRaw('GET', '/api/v1/auth/me');
    if (me.ok) {
      const payload = (await me.json().catch(() => null)) as { csrf_token?: string } | null;
      if (payload?.csrf_token) {
        existing.client.setCsrfToken(payload.csrf_token);
      }
      return existing.client;
    }
    cachedSteppedUpClients.delete(key);
  }

  const client = new ApiTestClient(baseUrl);
  await loginViaAPI(client, username, password);
  await stepUpViaAPI(client, password);
  cachedSteppedUpClients.set(key, { client, steppedUpAtMs: Date.now() });
  return client;
}

async function withEphemeralStepUpClient<T>(
  baseUrl: string,
  fn: (client: ApiTestClient) => Promise<T>,
  username = 'e2eadmin',
  password = 'E2eAdminPass!2026',
): Promise<T> {
  const client = await getCachedSteppedUpClient(baseUrl, username, password);
  try {
    return await fn(client);
  } catch (err) {
    if (err instanceof ApiTestError && (err.status === 401 || err.status === 403)) {
      cachedSteppedUpClients.delete(`${baseUrl}|${username}`);
      const refreshed = await getCachedSteppedUpClient(baseUrl, username, password);
      return fn(refreshed);
    }
    throw err;
  }
}

export async function loginViaAPI(
  client: ApiTestClient,
  username: string,
  password: string,
  totpSecret?: string,
  totpTimestampMs?: number,
): Promise<Schemas['LoginResponse']> {
  const res = await client.post<Schemas['LoginResponse']>('/api/v1/auth/login', { username, password });
  if (res.totp_required && res.challenge_token) {
    if (!totpSecret) {
      throw new Error('loginViaAPI encountered totp_required=true without a totpSecret');
    }
    const code = generateTotpCode(totpSecret, totpTimestampMs);
    return client.post<Schemas['LoginResponse']>('/api/v1/auth/totp', {
      challenge_token: res.challenge_token,
      code,
    });
  }
  return res;
}

export async function loginViaUI(
  page: Page,
  username: string,
  password: string,
  totpSecret?: string,
  baseURL?: string,
  totpTimestampMs?: number,
): Promise<void> {
  const targetUrl = baseURL ? `${baseURL.replace(/\/+$/, '')}/` : '/';
  await page.goto(targetUrl);
  const usernameInput = page.locator('input[name="username"], input[autocomplete="username"]').first();
  await usernameInput.waitFor({ state: 'visible', timeout: 10_000 });
  await usernameInput.fill(username);

  const passwordInput = page
    .locator('input[name="password"], input[type="password"][autocomplete="current-password"]')
    .first();
  await passwordInput.fill(password);

  await page.getByRole('button', { name: /sign in/i }).click();

  if (totpSecret) {
    const totpInput = page
      .locator('input[name="code"], input[inputmode="numeric"], input[autocomplete="one-time-code"]')
      .first();
    await totpInput.waitFor({ state: 'visible', timeout: 10_000 });
    await totpInput.fill(generateTotpCode(totpSecret, totpTimestampMs));
    await page.getByRole('button', { name: /^(verify & sign in|verify|confirm|sign in)$/i }).click();
  }

  await page.waitForFunction(() => !window.location.pathname.startsWith('/login'), null, {
    timeout: 15_000,
  });
}

export interface ClusterBaselineSeed {
  node: Schemas['NodeDTO'];
  gateway: Schemas['GatewayDTO'];
  chain: Schemas['ChainDTO'];
  user: Schemas['UserDTO'];
  subscription: Schemas['SubscriptionDTO'];
}

export const apiSeed = {
  async createNode(
    api: ApiTestClient,
    agentAddr: string,
    overrides: Partial<Schemas['CreateNodeRequest']> = {},
  ): Promise<Schemas['NodeDTO']> {
    return api.post<Schemas['NodeDTO']>('/api/v1/nodes', buildCreateNodePayload(agentAddr, overrides));
  },

  async createGateway(
    api: ApiTestClient,
    protocol: Schemas['UpstreamProtocol'] = 'socks',
    overrides: Partial<Schemas['CreateGatewayRequest']> & { host?: string } = {},
  ): Promise<Schemas['GatewayDTO']> {
    return api.post<Schemas['GatewayDTO']>(
      '/api/v1/gateways',
      buildCreateGatewayPayload(protocol, overrides),
    );
  },

  async createProvider(
    api: ApiTestClient,
    overrides: Partial<Schemas['CreateProviderRequest']> = {},
    adminPassword = 'E2eAdminPass!2026',
  ): Promise<Schemas['ProviderDTO']> {
    const payload = buildCreateProviderPayload(overrides);
    const attempt = await api.requestRaw('POST', '/api/v1/providers', payload);
    const rawText = await attempt.text();
    if (attempt.ok) {
      return JSON.parse(rawText) as Schemas['ProviderDTO'];
    }
    if (attempt.status === 403 && rawText.includes('step_up_required')) {
      return withEphemeralStepUpClient(
        api.baseUrl,
        (steppedApi) => steppedApi.post<Schemas['ProviderDTO']>('/api/v1/providers', payload),
        'e2eadmin',
        adminPassword,
      );
    }
    throw new Error(
      `API POST /api/v1/providers failed with ${attempt.status}: ${rawText || 'unknown error'}`,
    );
  },

  async createChain(
    api: ApiTestClient,
    hops: Schemas['ChainHopInput'][],
    overrides: Partial<Schemas['CreateChainRequest']> = {},
  ): Promise<Schemas['ChainDTO']> {
    return api.post<Schemas['ChainDTO']>('/api/v1/chains', buildCreateChainPayload(hops, overrides));
  },

  async createUser(
    api: ApiTestClient,
    overrides: Partial<Schemas['CreateUserRequest']> = {},
  ): Promise<Schemas['UserDTO']> {
    return api.post<Schemas['UserDTO']>('/api/v1/users', buildCreateUserPayload(overrides));
  },

  async createSubscription(
    api: ApiTestClient,
    userId: number,
    overrides: Partial<Schemas['CreateSubscriptionRequest']> = {},
  ): Promise<Schemas['SubscriptionDTO']> {
    return api.post<Schemas['SubscriptionDTO']>(
      '/api/v1/subscriptions',
      buildCreateSubscriptionPayload(userId, overrides),
    );
  },

  async createAlertRule(
    api: ApiTestClient,
    overrides: Partial<Schemas['CreateAlertRuleRequest']> = {},
  ): Promise<Schemas['AlertRuleDTO']> {
    return api.post<Schemas['AlertRuleDTO']>('/api/v1/alerts/rules', buildCreateAlertRulePayload(overrides));
  },

  async createAlertMute(
    api: ApiTestClient,
    overrides: Partial<Schemas['CreateAlertMuteRequest']> = {},
  ): Promise<Schemas['AlertMuteDTO']> {
    let payloadOverrides: CreateAlertMuteOverrides;
    if (typeof overrides.rule_id === 'number') {
      payloadOverrides = { ...overrides, rule_id: overrides.rule_id };
    } else if (typeof overrides.node_id === 'number') {
      payloadOverrides = { ...overrides, node_id: overrides.node_id };
    } else {
      const rules = await api.get<Schemas['AlertRuleListResponse']>('/api/v1/alerts/rules');
      const firstRule = rules.items[0];
      if (!firstRule) {
        throw new Error('apiSeed.createAlertMute: no alert rules available to resolve rule_id');
      }
      payloadOverrides = { ...overrides, rule_id: firstRule.id };
    }
    return api.post<Schemas['AlertMuteDTO']>(
      '/api/v1/alerts/mutes',
      buildCreateAlertMutePayload(payloadOverrides),
    );
  },

  async seedClusterBaseline(api: ApiTestClient, agentAddr: string): Promise<ClusterBaselineSeed> {
    const node = await apiSeed.createNode(api, agentAddr);
    const gateway = await apiSeed.createGateway(api, 'socks');
    const chain = await apiSeed.createChain(api, [{ hop_order: 0, kind: 'node', node_id: node.id }], {
      egress_mode: 'direct',
    });
    await api.post('/api/v1/cluster/apply', {});
    const user = await apiSeed.createUser(api);
    const subscription = await apiSeed.createSubscription(api, user.id, {
      chain_ids: [chain.id],
    });
    return { node, gateway, chain, user, subscription };
  },
};

export async function resetTestState(
  api: ApiTestClient,
  mockAgent?: MockAgentHandle | MockAgentHandle[],
  adminPassword = 'E2eAdminPass!2026',
): Promise<void> {
  const chains = await api.get<Schemas['ChainListResponse']>('/api/v1/chains');
  for (const chain of chains.items) {
    await api.delete(`/api/v1/chains/${chain.id}`);
  }

  const subscriptions = await api.get<Schemas['SubscriptionListResponse']>('/api/v1/subscriptions');
  for (const sub of subscriptions.items) {
    await api.delete(`/api/v1/subscriptions/${sub.id}`);
  }

  const users = await api.get<Schemas['UserListResponse']>('/api/v1/users');
  for (const user of users.items) {
    await api.delete(`/api/v1/users/${user.id}`);
  }

  const mutes = await api.get<Schemas['AlertMuteListResponse']>('/api/v1/alerts/mutes');
  for (const mute of mutes.items) {
    await api.delete(`/api/v1/alerts/mutes/${mute.id}`);
  }

  const rules = await api.get<Schemas['AlertRuleListResponse']>('/api/v1/alerts/rules');
  for (const rule of rules.items) {
    if (!rule.is_builtin) {
      await api.delete(`/api/v1/alerts/rules/${rule.id}`);
    } else if (!rule.enabled) {
      await api.patch(`/api/v1/alerts/rules/${rule.id}`, { enabled: true });
    }
  }

  const nodes = await api.get<Schemas['NodeListResponse']>('/api/v1/nodes');
  for (const node of nodes.items) {
    await api.delete(`/api/v1/nodes/${node.id}`);
  }

  const gateways = await api.get<Schemas['GatewayListResponse']>('/api/v1/gateways');
  for (const gateway of gateways.items) {
    await api.delete(`/api/v1/gateways/${gateway.id}`);
  }

  const providers = await api.get<Schemas['ProviderListResponse']>('/api/v1/providers');
  const admins = await api.get<Schemas['AdminListResponse']>('/api/v1/admins').catch(() => ({ items: [] }));
  const extraAdmins = admins.items.filter((admin) => admin.username !== 'e2eadmin');
  if (providers.items.length > 0 || extraAdmins.length > 0) {
    await withEphemeralStepUpClient(
      api.baseUrl,
      async (steppedApi) => {
        for (const provider of providers.items) {
          await steppedApi.delete(`/api/v1/providers/${provider.id}`);
        }
        for (const admin of extraAdmins) {
          await steppedApi.delete(`/api/v1/admins/${admin.id}`).catch(() => undefined);
        }
      },
      'e2eadmin',
      adminPassword,
    );
  }

  if (mockAgent) {
    const agents = Array.isArray(mockAgent) ? mockAgent : [mockAgent];
    for (const agent of agents) {
      await agent.reset();
    }
  }
}

export async function resetRuntimeSettings(
  api: ApiTestClient,
  adminPassword = 'E2eAdminPass!2026',
): Promise<void> {
  const general = await api.get<Schemas['GeneralSettingsDTO']>('/api/v1/settings/general').catch(() => null);
  if (
    general &&
    (general.profile_title !== 'Waygate' ||
      general.profile_update_hours !== 12 ||
      general.sub_base_url !== '' ||
      general.sub_prefix !== '/sub' ||
      (general.sub_mirror_urls?.length ?? 0) > 0)
  ) {
    await api.put('/api/v1/settings/general', {
      profile_title: 'Waygate',
      profile_update_hours: 12,
      sub_base_url: '',
      sub_mirror_urls: [],
      sub_prefix: '/sub',
    });
  }
  const telegram = await api
    .get<Schemas['TelegramSettingsDTO']>('/api/v1/settings/telegram')
    .catch(() => null);
  if (
    !telegram ||
    telegram.enabled ||
    telegram.bot_token_configured ||
    (telegram.allowed_chat_ids?.length ?? 0) > 0 ||
    (telegram.api_base_url && telegram.api_base_url !== 'https://api.telegram.org')
  ) {
    await withEphemeralStepUpClient(
      api.baseUrl,
      async (steppedApi) => {
        await steppedApi
          .put('/api/v1/settings/telegram', {
            enabled: false,
            bot_token: '',
            clear_token: true,
            allowed_chat_ids: [],
            api_base_url: '',
          })
          .catch(() => undefined);
      },
      'e2eadmin',
      adminPassword,
    ).catch(() => undefined);
  }
  await api.post('/api/v1/settings/subscription-page/reset', {}).catch(() => undefined);
  await api
    .put('/api/v1/settings', {
      default_fingerprint: 'chrome',
      xhttp_path: '/ws',
      xhttp_mode: 'auto',
      x_padding_bytes: '100-1000',
      clash_template: '',
      singbox_template: '',
      xray_json_template: '',
    })
    .catch(() => undefined);
}
