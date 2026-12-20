import type {
  CreateProviderRequest,
  ListProviderZonesRequest,
  PatchProviderRequest,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderTestResponse,
  ProviderZonesResponse,
  TestProviderRequest,
} from '@/api/types';
import { MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG, STORY_NOW } from './fixtures';
import { MOCK_CLOUDFLARE_ZONES } from './fixturesProviders';

interface MockErrorResult {
  status: 400 | 404 | 409 | 502;
  data: { code: string; error: string };
}

type StoreResult<T> = { ok: true; status: number; data: T } | ({ ok: false } & MockErrorResult);

function mockErr(
  status: MockErrorResult['status'],
  code: string,
  error: string,
): { ok: false } & MockErrorResult {
  return { ok: false, status, data: { code, error } };
}

let mockProviders: ProviderDTO[] = [];
let mockProviderSecrets = new Map<number, Record<string, string>>();
let nextProviderId = 100;

function cloneProvider(p: ProviderDTO): ProviderDTO {
  return {
    ...p,
    configured_keys: [...p.configured_keys],
    public_config: { ...p.public_config },
  };
}

export function resetMockProviderStore(): void {
  mockProviders = MOCK_PROVIDERS.map(cloneProvider);
  mockProviderSecrets = new Map<number, Record<string, string>>([
    [1, { api_token: 'mock-hetzner-token' }],
    [2, { api_token: 'mock-cloudflare-token', zone_id: 'zone-example-001' }],
  ]);
  nextProviderId = 100;
}

resetMockProviderStore();

export function listMockProviders(category?: string | null): ProviderDTO[] {
  const items = category ? mockProviders.filter((p) => p.category === category) : mockProviders;
  return items.map(cloneProvider);
}

function getSecretKeys(desc: ProviderDescriptorDTO): Set<string> {
  return new Set(desc.fields.filter((f) => f.secret || f.type === 'password').map((f) => f.key));
}

function extractPublicConfig(
  desc: ProviderDescriptorDTO,
  cfg: Record<string, string>,
): Record<string, string> {
  const secretKeys = getSecretKeys(desc);
  const publicConfig: Record<string, string> = {};
  for (const [key, val] of Object.entries(cfg)) {
    if (!secretKeys.has(key) && val.trim() !== '') {
      publicConfig[key] = val;
    }
  }
  return publicConfig;
}

function hasUnsafeBaseUrl(cfg: Record<string, string>): boolean {
  const raw = (cfg.base_url ?? '').trim().toLowerCase();
  if (!raw) return false;
  return raw.startsWith('http://') || raw.includes('127.0.0.1') || raw.includes('localhost');
}

const SAFE_PATH_ID_RE = /^[A-Za-z0-9_-]{1,128}$/;

function getKnownFieldKeys(desc: ProviderDescriptorDTO): Set<string> {
  return new Set(desc.fields.map((f) => f.key));
}

function normalizeNewProviderConfig(
  desc: ProviderDescriptorDTO,
  raw: Record<string, string>,
): Record<string, string> {
  const known = getKnownFieldKeys(desc);
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    const trimmed = v.trim();
    if (!trimmed) {
      if (!known.has(k)) {
        out[k] = '';
      }
      continue;
    }
    out[k] = trimmed;
  }
  return out;
}

const LEGACY_ALLOWED_KEYS: Readonly<Record<string, readonly string[]>> = {
  hetzner: ['ip_type', 'server_id', 'datacenter', 'home_location'],
  sprintbox: ['server_id'],
  webdock: ['server_id'],
};

const SPRINTBOX_RETIRED_LEGACY_KEYS = [
  'api_token',
  'vds_id',
  'auth_scheme',
  'endpoint_list_ips',
  'endpoint_allocate_ip',
  'endpoint_attach_ip',
  'endpoint_detach_ip',
  'endpoint_release_ip',
] as const;

function validateCandidateConfig(desc: ProviderDescriptorDTO, cfg: Record<string, string>): string | null {
  if (
    desc.kind === 'sprintbox' &&
    (!(cfg.auth_login ?? '').trim() || !(cfg.auth_key ?? '').trim()) &&
    SPRINTBOX_RETIRED_LEGACY_KEYS.some((k) => (cfg[k] ?? '').trim() !== '')
  ) {
    return 'invalid provider configuration: sprintbox now uses the official API and requires auth_login and auth_key; update credentials in provider settings';
  }
  const allowed = getKnownFieldKeys(desc);
  for (const legacyKey of LEGACY_ALLOWED_KEYS[desc.kind] ?? []) {
    allowed.add(legacyKey);
  }
  for (const key of Object.keys(cfg)) {
    if (!allowed.has(key)) {
      return `invalid provider configuration: unknown config key "${key}"`;
    }
  }
  if (hasUnsafeBaseUrl(cfg)) {
    return 'invalid provider configuration: base_url must use https';
  }
  if (desc.kind === 'cloudflare') {
    const zoneId = (cfg.zone_id ?? '').trim();
    if (zoneId && !SAFE_PATH_ID_RE.test(zoneId)) {
      return 'invalid provider configuration: zone_id contains disallowed character';
    }
  }
  for (const f of desc.fields) {
    if (f.required && !(cfg[f.key] ?? '').trim()) {
      return `invalid provider configuration: ${f.key} is required`;
    }
  }
  return null;
}

function nextMockProviderSequenceName(kind: string): string {
  const prefix = `${kind.toLowerCase()}-`;
  let maxSeq = 0;
  for (const p of mockProviders) {
    const lower = p.name.trim().toLowerCase();
    if (!lower.startsWith(prefix)) continue;
    const suffix = lower.slice(prefix.length);
    if (!/^[1-9]\d*$/.test(suffix)) continue;
    const n = Number(suffix);
    if (n > maxSeq) maxSeq = n;
  }
  return `${kind.toLowerCase()}-${maxSeq + 1}`;
}

function stringRecordsEqual(a: Record<string, string>, b: Record<string, string>): boolean {
  const keysA = Object.keys(a);
  const keysB = Object.keys(b);
  if (keysA.length !== keysB.length) return false;
  for (const k of keysA) {
    if (a[k] !== b[k]) return false;
  }
  return true;
}

export function createMockProvider(body: Partial<CreateProviderRequest>): StoreResult<ProviderDTO> {
  const desc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === body.kind);
  if (!desc) return mockErr(400, 'bad_request', 'unsupported provider kind');
  const rawName = (body.name ?? '').trim();
  const name = rawName || nextMockProviderSequenceName(desc.kind);
  if (mockProviders.some((p) => p.name.toLowerCase() === name.toLowerCase())) {
    return mockErr(409, 'conflict', 'provider with this name already exists');
  }
  const cleanCfg = normalizeNewProviderConfig(desc, body.config ?? {});
  const err = validateCandidateConfig(desc, cleanCfg);
  if (err) return mockErr(400, 'bad_request', err);

  const id = nextProviderId++;
  mockProviderSecrets.set(id, cleanCfg);
  const created: ProviderDTO = {
    id,
    name,
    kind: desc.kind,
    category: desc.category,
    configured_keys: Object.keys(cleanCfg).sort(),
    public_config: extractPublicConfig(desc, cleanCfg),
    last_test_ok: null,
    last_test_at: null,
    last_test_detail: '',
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  mockProviders.push(created);
  return { ok: true, status: 201, data: cloneProvider(created) };
}

function mergeProviderConfig(
  desc: ProviderDescriptorDTO,
  existing: Record<string, string>,
  incoming: Record<string, string>,
): Record<string, string> {
  const secretKeys = getSecretKeys(desc);
  const known = getKnownFieldKeys(desc);
  const merged: Record<string, string> = {};
  for (const [k, v] of Object.entries(existing)) {
    if (v.trim() !== '') {
      merged[k] = v;
    }
  }
  for (const [k, v] of Object.entries(incoming)) {
    const trimmed = v.trim();
    if (secretKeys.has(k)) {
      if (trimmed !== '') {
        merged[k] = trimmed;
      }
      continue;
    }
    if (trimmed === '') {
      if (k in existing || known.has(k)) {
        delete merged[k];
      } else {
        merged[k] = '';
      }
      continue;
    }
    merged[k] = trimmed;
  }
  if (desc.kind === 'sprintbox' && (merged.auth_login ?? '').trim() && (merged.auth_key ?? '').trim()) {
    for (const legacyKey of SPRINTBOX_RETIRED_LEGACY_KEYS) {
      if (!(legacyKey in incoming)) {
        delete merged[legacyKey];
      }
    }
  }
  return merged;
}

export function patchMockProvider(id: number, body: Partial<PatchProviderRequest>): StoreResult<ProviderDTO> {
  const idx = mockProviders.findIndex((p) => p.id === id);
  if (idx === -1) return mockErr(404, 'not_found', 'provider not found');
  const existing = mockProviders[idx]!;
  if (body.name === undefined && body.config === undefined) {
    return mockErr(400, 'bad_request', 'at least one field must be provided');
  }

  let nextName = existing.name;
  if (body.name !== undefined) {
    nextName = body.name.trim();
    if (!nextName) return mockErr(400, 'bad_request', 'name is required');
    if (mockProviders.some((p) => p.id !== id && p.name.toLowerCase() === nextName.toLowerCase())) {
      return mockErr(409, 'conflict', 'provider with this name already exists');
    }
  }

  const desc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === existing.kind);
  const storedCfg = mockProviderSecrets.get(id) ?? {};
  let nextConfiguredKeys = existing.configured_keys;
  let nextPublicConfig = existing.public_config;
  let configChanged = false;

  if (body.config) {
    if (!desc) return mockErr(400, 'bad_request', 'unsupported provider kind');
    const nextCfg = mergeProviderConfig(desc, storedCfg, body.config);
    const err = validateCandidateConfig(desc, nextCfg);
    if (err) return mockErr(400, 'bad_request', err);
    configChanged = !stringRecordsEqual(nextCfg, storedCfg);
    mockProviderSecrets.set(id, nextCfg);
    nextConfiguredKeys = Object.keys(nextCfg).sort();
    nextPublicConfig = extractPublicConfig(desc, nextCfg);
  }

  const updated: ProviderDTO = {
    ...existing,
    name: nextName,
    configured_keys: nextConfiguredKeys,
    public_config: nextPublicConfig,
    last_test_ok: configChanged ? null : (existing.last_test_ok ?? null),
    last_test_at: configChanged ? null : (existing.last_test_at ?? null),
    last_test_detail: configChanged ? '' : (existing.last_test_detail ?? ''),
    updated_at: STORY_NOW,
  };
  mockProviders[idx] = updated;
  return { ok: true, status: 200, data: cloneProvider(updated) };
}

export function deleteMockProvider(id: number): boolean {
  const before = mockProviders.length;
  mockProviders = mockProviders.filter((p) => p.id !== id);
  mockProviderSecrets.delete(id);
  return mockProviders.length < before || id === 99;
}

function buildTestSuccess(kind: string, cfg: Record<string, string>): ProviderTestResponse {
  if (kind === 'hetzner') {
    return { ok: true, latency_ms: 42, detail: 'Hetzner Cloud API reachable', account_hint: '3 servers' };
  }
  if (kind === 'cloudflare') {
    const zone = (cfg.zone_id ?? '').trim();
    return {
      ok: true,
      latency_ms: 31,
      detail: zone ? `Cloudflare zone ${zone} accessible` : 'Cloudflare API token verified',
      account_hint: zone ? `example.com (${zone})` : 'token active',
    };
  }
  if (kind === 'sprintbox') {
    return {
      ok: true,
      latency_ms: 54,
      detail: 'Sprintbox API reachable',
      account_hint: '2 servers',
    };
  }
  if (kind === 'webdock') {
    return {
      ok: true,
      latency_ms: 39,
      detail: 'Webdock API reachable',
      account_hint: '2 servers',
    };
  }
  return {
    ok: true,
    latency_ms: 28,
    detail: 'Provider connection verified',
    account_hint: (cfg.region ?? '').trim() || undefined,
  };
}

type CandidateConfigResult =
  | { ok: true; candidateCfg: Record<string, string>; matchesStored: boolean; existingIndex: number }
  | ({ ok: false } & MockErrorResult);

function resolveCandidateConfig(
  desc: ProviderDescriptorDTO,
  body: { kind?: string; provider_id?: number; config?: Record<string, string> },
): CandidateConfigResult {
  let candidateCfg =
    body.provider_id === undefined
      ? normalizeNewProviderConfig(desc, body.config ?? {})
      : { ...(body.config ?? {}) };
  let matchesStored = false;
  let existingIndex = -1;
  if (body.provider_id !== undefined) {
    existingIndex = mockProviders.findIndex((p) => p.id === body.provider_id);
    if (existingIndex === -1) return mockErr(404, 'not_found', 'provider not found');
    const existing = mockProviders[existingIndex]!;
    if (existing.kind !== body.kind) return mockErr(400, 'bad_request', 'provider_id kind mismatch');
    const storedCfg = mockProviderSecrets.get(existing.id) ?? {};
    candidateCfg = body.config ? mergeProviderConfig(desc, storedCfg, candidateCfg) : { ...storedCfg };
    matchesStored = stringRecordsEqual(candidateCfg, storedCfg);
  }
  const err = validateCandidateConfig(desc, candidateCfg);
  if (err) return mockErr(400, 'bad_request', err);
  return { ok: true, candidateCfg, matchesStored, existingIndex };
}

export function testMockProviderConfig(
  body: Partial<TestProviderRequest>,
): StoreResult<ProviderTestResponse> {
  const desc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === body.kind);
  if (!desc) return mockErr(400, 'bad_request', 'unsupported provider kind');
  const resolved = resolveCandidateConfig(desc, body);
  if (!resolved.ok) return resolved;

  const { candidateCfg, matchesStored, existingIndex } = resolved;
  const secret = (
    desc.kind === 'sprintbox' ? (candidateCfg.auth_key ?? '') : (candidateCfg.api_token ?? '')
  ).toLowerCase();
  const isBadCred = secret.includes('invalid') || secret.includes('bad') || secret.includes('fail');
  const response: ProviderTestResponse = isBadCred
    ? {
        ok: false,
        latency_ms: 63,
        detail:
          desc.kind === 'sprintbox'
            ? 'sprintbox API error HTTP 400 (40003): Access denies'
            : 'Authentication failed (HTTP 401): invalid credentials',
      }
    : buildTestSuccess(desc.kind, candidateCfg);

  if (existingIndex !== -1 && matchesStored) {
    const existing = mockProviders[existingIndex]!;
    mockProviders[existingIndex] = {
      ...existing,
      last_test_ok: response.ok,
      last_test_at: STORY_NOW,
      last_test_detail: response.detail,
    };
  }
  return { ok: true, status: 200, data: response };
}

export function testMockSavedProvider(id: number): StoreResult<ProviderTestResponse> {
  const existing = mockProviders.find((p) => p.id === id);
  if (!existing) return mockErr(404, 'not_found', 'provider not found');
  return testMockProviderConfig({ kind: existing.kind, provider_id: existing.id });
}

export function listMockProviderZones(
  body: Partial<ListProviderZonesRequest>,
): StoreResult<ProviderZonesResponse> {
  const desc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === body.kind);
  if (!desc) return mockErr(400, 'bad_request', 'unsupported provider kind');
  if (desc.kind !== 'cloudflare')
    return mockErr(400, 'bad_request', 'provider does not support zone listing');
  const resolved = resolveCandidateConfig(desc, body);
  if (!resolved.ok) return resolved;

  const token = (resolved.candidateCfg.api_token ?? '').toLowerCase();
  if (token.includes('invalid') || token.includes('bad') || token.includes('fail')) {
    return mockErr(502, 'bad_gateway', 'cloudflare API error HTTP 401: invalid credentials');
  }
  return { ok: true, status: 200, data: { items: MOCK_CLOUDFLARE_ZONES.map((z) => ({ ...z })) } };
}
