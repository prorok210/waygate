import type {
  CoreInstallDelivery,
  CoreInstallState,
  CoreReleaseCatalogDTO,
  CoreReleaseItemDTO,
  InstallNodeCoreRequest,
  InstalledCoreInfoDTO,
  NodeDTO,
} from '@/api/types';

export const CORE_INSTALL_VERSION_RE = /^v?[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z]+)*$/;
export const CORE_INSTALL_SHA256_RE = /^[0-9a-fA-F]{64}$/;
export const GITHUB_XRAY_RELEASES_PREFIX = '/XTLS/Xray-core/releases/download/';
export const GITHUB_SINGBOX_RELEASES_PREFIX = '/SagerNet/sing-box/releases/download/';

export type InstallableCoreType = 'xray' | 'singbox';
export type CoreReleaseItem = CoreReleaseItemDTO;
export type CoreReleaseCatalog = CoreReleaseCatalogDTO;

export interface CoreReleaseCatalogState {
  items: readonly CoreReleaseItem[];
  loading: boolean;
  error: boolean;
  arch?: string;
  repo?: string;
  includePrerelease: boolean;
  onIncludePrereleaseChange: (next: boolean) => void;
  onRefresh: () => void;
}

export function getInstallableCoreLabel(coreType?: string | null): 'Xray' | 'sing-box' {
  return (coreType ?? '').trim().toLowerCase() === 'singbox' ? 'sing-box' : 'Xray';
}

export function truncateSha256(sha?: string | null): string {
  const trimmed = (sha ?? '').trim();
  if (trimmed.length <= 18) return trimmed;
  return `${trimmed.slice(0, 8)}…${trimmed.slice(-8)}`;
}

export const CORE_INSTALL_ACTIVE_STAGES = [
  'downloading',
  'verifying',
  'testing',
  'switching',
  'restarting',
] as const;

export type CoreInstallActiveStage = (typeof CORE_INSTALL_ACTIVE_STAGES)[number];

const ACTIVE_STATE_SET = new Set<CoreInstallState>(CORE_INSTALL_ACTIVE_STAGES);
const TERMINAL_STATE_SET = new Set<CoreInstallState>(['succeeded', 'rolled_back', 'failed']);

export function isCoreInstallActive(state?: CoreInstallState | null): state is CoreInstallActiveStage {
  return state !== undefined && state !== null && ACTIVE_STATE_SET.has(state);
}

export function isCoreInstallTerminal(
  state?: CoreInstallState | null,
): state is 'succeeded' | 'rolled_back' | 'failed' {
  return state !== undefined && state !== null && TERMINAL_STATE_SET.has(state);
}

export function getCoreInstallStageIndex(state?: CoreInstallState | null): number {
  if (!state) return -1;
  return CORE_INSTALL_ACTIVE_STAGES.indexOf(state as CoreInstallActiveStage);
}

export function normalizeVersionForCompare(version?: string | null): string {
  if (!version) return '';
  return version.trim().replace(/^v/i, '').toLowerCase();
}

export function versionsMatch(a?: string | null, b?: string | null): boolean {
  const normA = normalizeVersionForCompare(a);
  const normB = normalizeVersionForCompare(b);
  return normA.length > 0 && normA === normB;
}

export interface InstalledXrayInfo {
  state: 'installed' | 'not_installed' | 'unknown';
  version?: string;
  managed: boolean;
  entry?: InstalledCoreInfoDTO;
}

export function resolveInstalledCoreInfo(
  node: Pick<
    NodeDTO,
    'core_type' | 'installed_cores' | 'last_core_version' | 'last_xray_version' | 'last_seen_at'
  >,
  targetCore: InstallableCoreType | 'haproxy',
): InstalledXrayInfo {
  if (Array.isArray(node.installed_cores)) {
    const match = node.installed_cores.find((core) => core.type.trim().toLowerCase() === targetCore);
    if (match) {
      return {
        state: match.available ? 'installed' : 'not_installed',
        version: match.version?.trim() || undefined,
        managed: Boolean(match.managed),
        entry: match,
      };
    }
    if (node.installed_cores.length > 0) {
      return { state: 'not_installed', managed: false };
    }
  }

  const fallbackVersion = (
    (targetCore === 'xray' ? node.last_xray_version || node.last_core_version : node.last_core_version) || ''
  ).trim();
  if ((node.core_type ?? '').trim().toLowerCase() === targetCore && fallbackVersion) {
    return { state: 'installed', version: fallbackVersion, managed: false };
  }
  return { state: 'unknown', managed: false };
}

export type SingboxTrafficStatsMode = 'v2ray_api' | 'clash_api' | 'unavailable';

export interface SingboxTelemetrySupport {
  tagsKnown: boolean;
  v2rayApi: boolean;
  clashApi: boolean;
  statsMode: SingboxTrafficStatsMode;
}

export function resolveSingboxTelemetrySupport(
  node: Pick<
    NodeDTO,
    | 'core_type'
    | 'installed_cores'
    | 'last_core_version'
    | 'last_xray_version'
    | 'last_seen_at'
    | 'traffic_stats_mode'
  >,
): SingboxTelemetrySupport {
  const tags = resolveInstalledCoreInfo(node, 'singbox').entry?.build_tags;
  const tagsKnown = Boolean(tags && tags.known);
  const v2rayApi = tagsKnown ? Boolean(tags?.has_v2ray_api) : false;
  // Match backend default: official SagerNet/sing-box builds omit with_v2ray_api and include with_clash_api.
  const clashApi = tagsKnown ? Boolean(tags?.has_clash_api) : true;
  const reported = node.traffic_stats_mode;
  const statsMode: SingboxTrafficStatsMode =
    reported === 'v2ray_api' || reported === 'clash_api' || reported === 'unavailable'
      ? reported
      : v2rayApi
        ? 'v2ray_api'
        : clashApi
          ? 'clash_api'
          : 'unavailable';
  return { tagsKnown, v2rayApi, clashApi, statsMode };
}

export function resolveInstalledXrayInfo(
  node: Pick<
    NodeDTO,
    'core_type' | 'installed_cores' | 'last_core_version' | 'last_xray_version' | 'last_seen_at'
  >,
): InstalledXrayInfo {
  return resolveInstalledCoreInfo(node, 'xray');
}

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

export type VersionValidationError = 'required' | 'too_long' | 'invalid_format';

export function validateCoreInstallVersion(raw: string): VersionValidationError | null {
  const trimmed = raw.trim();
  if (!trimmed) return 'required';
  if (trimmed.length > 64) return 'too_long';
  if (hasControlChars(trimmed) || trimmed.includes('/') || trimmed.includes('\\') || trimmed.includes('..')) {
    return 'invalid_format';
  }
  if (!CORE_INSTALL_VERSION_RE.test(trimmed)) return 'invalid_format';
  return null;
}

export type Sha256ValidationError = 'required' | 'invalid_format';

export function validateCoreInstallSha256(raw: string): Sha256ValidationError | null {
  const trimmed = raw.trim();
  if (!trimmed) return 'required';
  if (!CORE_INSTALL_SHA256_RE.test(trimmed)) return 'invalid_format';
  return null;
}

export type SourceUrlValidationError = 'invalid_url';

export function validateCoreInstallSourceUrl(
  raw: string,
  coreType: InstallableCoreType = 'xray',
): SourceUrlValidationError | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  if (trimmed.length > 2048 || hasControlChars(trimmed) || trimmed.includes('\\')) {
    return 'invalid_url';
  }

  const lowerRaw = trimmed.toLowerCase();
  if (
    lowerRaw.includes('%2e') ||
    lowerRaw.includes('%2f') ||
    lowerRaw.includes('%5c') ||
    trimmed.includes('..')
  ) {
    return 'invalid_url';
  }

  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return 'invalid_url';
  }

  if (parsed.protocol !== 'https:') return 'invalid_url';
  if (parsed.username || parsed.password || parsed.hash) return 'invalid_url';
  if (parsed.hostname.toLowerCase() !== 'github.com') return 'invalid_url';
  if (parsed.port !== '' && parsed.port !== '443') return 'invalid_url';

  const prefix = coreType === 'singbox' ? GITHUB_SINGBOX_RELEASES_PREFIX : GITHUB_XRAY_RELEASES_PREFIX;
  if (!parsed.pathname.startsWith(prefix) || parsed.pathname.length <= prefix.length) {
    return 'invalid_url';
  }

  if (parsed.pathname.includes('//') || parsed.pathname.endsWith('/')) {
    return 'invalid_url';
  }

  // Ensure raw path itself was not altered by URL dot-segment normalization
  const authorityEnd = trimmed.indexOf('/', 'https://'.length);
  if (authorityEnd < 0) return 'invalid_url';
  const rawPathAndRest = trimmed.slice(authorityEnd);
  const queryIdx = rawPathAndRest.indexOf('?');
  const rawPath = queryIdx >= 0 ? rawPathAndRest.slice(0, queryIdx) : rawPathAndRest;
  if (rawPath !== parsed.pathname) {
    return 'invalid_url';
  }

  return null;
}

export function sanitizeInstallErrorMessage(raw?: string | null): string {
  if (!raw) return '';
  let cleaned = '';
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if (code >= 0x20 && code !== 0x7f) {
      cleaned += raw[i];
    } else {
      cleaned += ' ';
    }
  }
  const normalized = cleaned.replace(/\s+/g, ' ').trim();
  return normalized.length > 280 ? `${normalized.slice(0, 277)}...` : normalized;
}

export interface CoreInstallFormInput {
  coreType?: InstallableCoreType;
  version: string;
  sha256: string;
  delivery: CoreInstallDelivery;
  sourceUrl: string;
  reinstall: boolean;
}

export type ClassifiedCoreInstallError =
  | { kind: 'install_in_progress' }
  | { kind: 'version_already_installed' }
  | { kind: 'sha256_mismatch' }
  | { kind: 'unsupported_operation' }
  | { kind: 'payload_too_large' }
  | { kind: 'generic'; code?: string; message: string };

interface ApiErrorLike {
  status: number;
  code: string;
  error: string;
}

function isApiErrorLike(value: unknown): value is ApiErrorLike {
  return (
    typeof value === 'object' &&
    value !== null &&
    typeof (value as { status?: unknown }).status === 'number' &&
    typeof (value as { code?: unknown }).code === 'string' &&
    typeof (value as { error?: unknown }).error === 'string'
  );
}

export function classifyCoreInstallError(err: unknown): ClassifiedCoreInstallError | null {
  if (!err) return null;
  if (isApiErrorLike(err)) {
    if (err.status === 409 && err.code === 'install_in_progress') {
      return { kind: 'install_in_progress' };
    }
    if (err.status === 409 && err.code === 'version_already_installed') {
      return { kind: 'version_already_installed' };
    }
    if (err.status === 400 && err.code === 'sha256_mismatch') {
      return { kind: 'sha256_mismatch' };
    }
    if (err.status === 409 && err.code === 'unsupported_operation') {
      return { kind: 'unsupported_operation' };
    }
    if (err.status === 413) {
      return { kind: 'payload_too_large' };
    }
    return {
      kind: 'generic',
      code: err.code || undefined,
      message: sanitizeInstallErrorMessage(err.error),
    };
  }
  return {
    kind: 'generic',
    message: err instanceof Error ? sanitizeInstallErrorMessage(err.message) : '',
  };
}

export function buildInstallNodeCoreRequest(input: CoreInstallFormInput): InstallNodeCoreRequest {
  const sourceUrl = input.sourceUrl.trim();
  return {
    core_type: input.coreType ?? 'xray',
    version: input.version.trim(),
    sha256: input.sha256.trim().toLowerCase(),
    delivery: input.delivery,
    reinstall: input.reinstall,
    ...(sourceUrl ? { source_url: sourceUrl } : {}),
  };
}
