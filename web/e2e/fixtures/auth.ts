import crypto from 'node:crypto';
import type { Page } from '@playwright/test';
import type {
  AlertMuteDTO,
  AlertMuteListResponse,
  AlertRuleDTO,
  AlertRuleListResponse,
  ChainDTO,
  ChainHopInput,
  ChainListResponse,
  CreateAlertMuteRequest,
  CreateAlertRuleRequest,
  CreateChainRequest,
  CreateGatewayRequest,
  CreateNodeRequest,
  CreateProviderRequest,
  CreateSubscriptionRequest,
  CreateUserRequest,
  GatewayDTO,
  GatewayListResponse,
  LoginResponse,
  MeResponse,
  NodeDTO,
  NodeListResponse,
  ProviderDTO,
  ProviderListResponse,
  SubscriptionDTO,
  SubscriptionListResponse,
  UpstreamProtocol,
  UserDTO,
  UserListResponse,
} from '../../src/api/types';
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
        const me = await this.get<MeResponse>('/api/v1/auth/me');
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

export async function loginViaAPI(
  client: ApiTestClient,
  username: string,
  password: string,
  totpSecret?: string,
  totpTimestampMs?: number,
): Promise<LoginResponse> {
  const res = await client.post<LoginResponse>('/api/v1/auth/login', { username, password });
  if (res.totp_required && res.challenge_token) {
    if (!totpSecret) {
      throw new Error('loginViaAPI encountered totp_required=true without a totpSecret');
    }
    const code = generateTotpCode(totpSecret, totpTimestampMs);
    return client.post<LoginResponse>('/api/v1/auth/totp', {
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
  node: NodeDTO;
  gateway: GatewayDTO;
  chain: ChainDTO;
  user: UserDTO;
  subscription: SubscriptionDTO;
}

export const apiSeed = {
  async createNode(
    api: ApiTestClient,
    agentAddr: string,
    overrides: Partial<CreateNodeRequest> = {},
  ): Promise<NodeDTO> {
    return api.post<NodeDTO>('/api/v1/nodes', buildCreateNodePayload(agentAddr, overrides));
  },

  async createGateway(
    api: ApiTestClient,
    protocol: UpstreamProtocol = 'socks',
    overrides: Partial<CreateGatewayRequest> & { host?: string } = {},
  ): Promise<GatewayDTO> {
    return api.post<GatewayDTO>('/api/v1/gateways', buildCreateGatewayPayload(protocol, overrides));
  },

  async createProvider(
    api: ApiTestClient,
    overrides: Partial<CreateProviderRequest> = {},
  ): Promise<ProviderDTO> {
    return api.post<ProviderDTO>('/api/v1/providers', buildCreateProviderPayload(overrides));
  },

  async createChain(
    api: ApiTestClient,
    hops: ChainHopInput[],
    overrides: Partial<CreateChainRequest> = {},
  ): Promise<ChainDTO> {
    return api.post<ChainDTO>('/api/v1/chains', buildCreateChainPayload(hops, overrides));
  },

  async createUser(api: ApiTestClient, overrides: Partial<CreateUserRequest> = {}): Promise<UserDTO> {
    return api.post<UserDTO>('/api/v1/users', buildCreateUserPayload(overrides));
  },

  async createSubscription(
    api: ApiTestClient,
    userId: number,
    overrides: Partial<CreateSubscriptionRequest> = {},
  ): Promise<SubscriptionDTO> {
    return api.post<SubscriptionDTO>(
      '/api/v1/subscriptions',
      buildCreateSubscriptionPayload(userId, overrides),
    );
  },

  async createAlertRule(
    api: ApiTestClient,
    overrides: Partial<CreateAlertRuleRequest> = {},
  ): Promise<AlertRuleDTO> {
    return api.post<AlertRuleDTO>('/api/v1/alerts/rules', buildCreateAlertRulePayload(overrides));
  },

  async createAlertMute(
    api: ApiTestClient,
    overrides: Partial<CreateAlertMuteRequest> = {},
  ): Promise<AlertMuteDTO> {
    let payloadOverrides: CreateAlertMuteOverrides;
    if (typeof overrides.rule_id === 'number') {
      payloadOverrides = { ...overrides, rule_id: overrides.rule_id };
    } else if (typeof overrides.node_id === 'number') {
      payloadOverrides = { ...overrides, node_id: overrides.node_id };
    } else {
      const rules = await api.get<AlertRuleListResponse>('/api/v1/alerts/rules');
      const firstRule = rules.items[0];
      if (!firstRule) {
        throw new Error('apiSeed.createAlertMute: no alert rules available to resolve rule_id');
      }
      payloadOverrides = { ...overrides, rule_id: firstRule.id };
    }
    return api.post<AlertMuteDTO>('/api/v1/alerts/mutes', buildCreateAlertMutePayload(payloadOverrides));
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
): Promise<void> {
  const chains = await api.get<ChainListResponse>('/api/v1/chains');
  for (const chain of chains.items) {
    await api.delete(`/api/v1/chains/${chain.id}`);
  }

  const subscriptions = await api.get<SubscriptionListResponse>('/api/v1/subscriptions');
  for (const sub of subscriptions.items) {
    await api.delete(`/api/v1/subscriptions/${sub.id}`);
  }

  const users = await api.get<UserListResponse>('/api/v1/users');
  for (const user of users.items) {
    await api.delete(`/api/v1/users/${user.id}`);
  }

  const mutes = await api.get<AlertMuteListResponse>('/api/v1/alerts/mutes');
  for (const mute of mutes.items) {
    await api.delete(`/api/v1/alerts/mutes/${mute.id}`);
  }

  const rules = await api.get<AlertRuleListResponse>('/api/v1/alerts/rules');
  for (const rule of rules.items) {
    if (!rule.is_builtin) {
      await api.delete(`/api/v1/alerts/rules/${rule.id}`);
    }
  }

  const nodes = await api.get<NodeListResponse>('/api/v1/nodes');
  for (const node of nodes.items) {
    await api.delete(`/api/v1/nodes/${node.id}`);
  }

  const gateways = await api.get<GatewayListResponse>('/api/v1/gateways');
  for (const gateway of gateways.items) {
    await api.delete(`/api/v1/gateways/${gateway.id}`);
  }

  const providers = await api.get<ProviderListResponse>('/api/v1/providers');
  for (const provider of providers.items) {
    await api.delete(`/api/v1/providers/${provider.id}`);
  }

  if (mockAgent) {
    const agents = Array.isArray(mockAgent) ? mockAgent : [mockAgent];
    for (const agent of agents) {
      await agent.reset();
    }
  }
}
