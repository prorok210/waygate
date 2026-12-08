import type {
  CoreSettingsDTO,
  GeneralSettingsDTO,
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
} from '@/api/types';

export type SettingsTabId = 'general' | 'core' | 'sub-page' | 'mirrors' | 'telegram' | 'system';

export const MAX_TEMPLATE_BYTES = 256 * 1024;
export const MAX_JSON_BODY_BYTES = 1024 * 1024;

const utf8Encoder = new TextEncoder();

export const FINGERPRINT_SUGGESTIONS = [
  'firefox',
  'chrome',
  'safari',
  'ios',
  'android',
  'edge',
  'random',
  'randomized',
] as const;

export const XHTTP_MODES = ['stream-one', 'auto', 'packet-up', 'stream-up', 'multi'] as const;

export function resolveSettingsTab(raw: string | null): SettingsTabId {
  switch (raw) {
    case 'core':
    case 'sub-page':
    case 'mirrors':
    case 'telegram':
    case 'system':
      return raw;
    default:
      return 'general';
  }
}

export function getUtf8ByteLength(value: unknown): number {
  const serialized = typeof value === 'string' ? value : JSON.stringify(value);
  return utf8Encoder.encode(serialized ?? '').byteLength;
}

export function hasAsciiControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function formatKiB(bytes: number): string {
  return `${(bytes / 1024).toFixed(1)} KiB`;
}

export function formatBackupSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
  }
  if (bytes >= 1024) {
    return `${(bytes / 1024).toFixed(1)} KiB`;
  }
  return `${bytes} B`;
}

export function getBudgetTone(bytes: number, maxBytes = MAX_TEMPLATE_BYTES): 'normal' | 'warn' | 'over' {
  if (bytes > maxBytes) return 'over';
  if (bytes >= maxBytes * 0.85) return 'warn';
  return 'normal';
}

export function areStringArraysEqual(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((val, idx) => val === b[idx]);
}

export function areNumberArraysEqual(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((val, idx) => val === b[idx]);
}

export interface GeneralFormState {
  profile_title: string;
  profile_update_hours: string;
  sub_base_url: string;
  sub_mirror_urls: string;
  sub_prefix: string;
}

export const DEFAULT_GENERAL_FORM: GeneralFormState = {
  profile_title: '',
  profile_update_hours: '12',
  sub_base_url: '',
  sub_mirror_urls: '',
  sub_prefix: '/sub',
};

export function toGeneralFormState(dto: GeneralSettingsDTO): GeneralFormState {
  return {
    profile_title: dto.profile_title,
    profile_update_hours: String(dto.profile_update_hours),
    sub_base_url: dto.sub_base_url,
    sub_mirror_urls: (dto.sub_mirror_urls ?? []).join('\n'),
    sub_prefix: dto.sub_prefix,
  };
}

export type GeneralFieldErrorCode =
  | 'profileTitle'
  | 'updateHours'
  | 'baseUrlLength'
  | 'baseUrlProtocol'
  | 'baseUrlOriginOnly'
  | 'baseUrlInvalid'
  | 'mirrorUrlsCount'
  | 'mirrorUrlLength'
  | 'mirrorUrlProtocol'
  | 'mirrorUrlOriginOnly'
  | 'mirrorUrlInvalid'
  | 'mirrorUrlDuplicate'
  | 'subPrefix';

const MAX_SUB_MIRROR_URLS = 64;

function normalizeOriginForCompare(raw: string): string {
  return raw.replace(/\/+$/, '').toLowerCase();
}

export function parseManualMirrorUrlLines(raw: string): string[] {
  return raw
    .split(/[\r\n,\s]+/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

export function validateSingleManualMirrorUrl(
  rawUrl: string,
  existingUrls: readonly string[],
  primaryBaseUrl: string,
): { canonical: string | null; error: GeneralFieldErrorCode | null } {
  const trimmed = rawUrl.trim();
  if (!trimmed) return { canonical: null, error: 'mirrorUrlInvalid' };
  if (trimmed.length > 2048) return { canonical: null, error: 'mirrorUrlLength' };
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:') return { canonical: null, error: 'mirrorUrlProtocol' };
    if (
      (parsed.pathname && parsed.pathname !== '/') ||
      parsed.search ||
      parsed.hash ||
      parsed.username ||
      parsed.password
    ) {
      return { canonical: null, error: 'mirrorUrlOriginOnly' };
    }
    const canonical = parsed.origin;
    const key = normalizeOriginForCompare(canonical);
    const seen = new Set<string>(existingUrls.map((u) => normalizeOriginForCompare(u)));
    if (primaryBaseUrl.trim()) {
      try {
        seen.add(normalizeOriginForCompare(new URL(primaryBaseUrl.trim()).origin));
      } catch {
        seen.add(normalizeOriginForCompare(primaryBaseUrl.trim()));
      }
    }
    if (seen.has(key)) return { canonical: null, error: 'mirrorUrlDuplicate' };
    return { canonical, error: null };
  } catch {
    return { canonical: null, error: 'mirrorUrlInvalid' };
  }
}

export function validateGeneralForm(form: GeneralFormState): {
  errors: Partial<Record<keyof GeneralFormState, GeneralFieldErrorCode>>;
  payload: UpdateGeneralSettingsRequest | null;
} {
  const errors: Partial<Record<keyof GeneralFormState, GeneralFieldErrorCode>> = {};

  const title = form.profile_title.trim();
  if (title.length < 1 || title.length > 128 || hasAsciiControlChars(title)) {
    errors.profile_title = 'profileTitle';
  }

  const parsedHours = Number.parseInt(form.profile_update_hours.trim(), 10);
  if (
    !/^\d+$/.test(form.profile_update_hours.trim()) ||
    !Number.isFinite(parsedHours) ||
    parsedHours < 1 ||
    parsedHours > 720
  ) {
    errors.profile_update_hours = 'updateHours';
  }

  const baseUrl = form.sub_base_url.trim();
  if (baseUrl.length > 0) {
    if (baseUrl.length > 2048) {
      errors.sub_base_url = 'baseUrlLength';
    } else {
      try {
        const parsed = new URL(baseUrl);
        if (parsed.protocol !== 'https:') {
          errors.sub_base_url = 'baseUrlProtocol';
        } else if ((parsed.pathname && parsed.pathname !== '/') || parsed.search || parsed.hash) {
          errors.sub_base_url = 'baseUrlOriginOnly';
        }
      } catch {
        errors.sub_base_url = 'baseUrlInvalid';
      }
    }
  }

  const mirrorLines = form.sub_mirror_urls
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);

  const normalizedMirrors: string[] = [];
  if (mirrorLines.length > MAX_SUB_MIRROR_URLS) {
    errors.sub_mirror_urls = 'mirrorUrlsCount';
  } else {
    const seen = new Set<string>();
    if (baseUrl.length > 0 && !errors.sub_base_url) {
      try {
        seen.add(normalizeOriginForCompare(new URL(baseUrl).origin));
      } catch {
        seen.add(normalizeOriginForCompare(baseUrl));
      }
    }
    for (const rawMirror of mirrorLines) {
      if (rawMirror.length > 2048) {
        errors.sub_mirror_urls = 'mirrorUrlLength';
        break;
      }
      try {
        const parsed = new URL(rawMirror);
        if (parsed.protocol !== 'https:') {
          errors.sub_mirror_urls = 'mirrorUrlProtocol';
          break;
        }
        if (
          (parsed.pathname && parsed.pathname !== '/') ||
          parsed.search ||
          parsed.hash ||
          parsed.username ||
          parsed.password
        ) {
          errors.sub_mirror_urls = 'mirrorUrlOriginOnly';
          break;
        }
        const canonical = parsed.origin;
        const key = normalizeOriginForCompare(canonical);
        if (seen.has(key)) {
          errors.sub_mirror_urls = 'mirrorUrlDuplicate';
          break;
        }
        seen.add(key);
        normalizedMirrors.push(canonical);
      } catch {
        errors.sub_mirror_urls = 'mirrorUrlInvalid';
        break;
      }
    }
  }

  const prefix = form.sub_prefix.trim();
  if (prefix.length < 1 || prefix.length > 128 || hasAsciiControlChars(prefix) || /\s/.test(prefix)) {
    errors.sub_prefix = 'subPrefix';
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  return {
    errors,
    payload: {
      profile_title: title,
      profile_update_hours: parsedHours,
      sub_base_url: baseUrl,
      sub_mirror_urls: normalizedMirrors,
      sub_prefix: prefix,
    },
  };
}

export interface CoreFormState {
  default_fingerprint: string;
  xhttp_path: string;
  xhttp_mode: string;
  x_padding_bytes: string;
  clash_template: string;
  singbox_template: string;
  xray_json_template: string;
}

export const DEFAULT_CORE_FORM: CoreFormState = {
  default_fingerprint: 'firefox',
  xhttp_path: '/xhttp',
  xhttp_mode: 'stream-one',
  x_padding_bytes: '100-1000',
  clash_template: '',
  singbox_template: '',
  xray_json_template: '',
};

export function toCoreFormState(dto: CoreSettingsDTO): CoreFormState {
  return {
    default_fingerprint: dto.default_fingerprint,
    xhttp_path: dto.xhttp_path,
    xhttp_mode: dto.xhttp_mode,
    x_padding_bytes: dto.x_padding_bytes,
    clash_template: dto.clash_template,
    singbox_template: dto.singbox_template,
    xray_json_template: dto.xray_json_template,
  };
}

export type CoreFieldIssue =
  | { kind: 'fingerprint' }
  | { kind: 'xhttpPath' }
  | {
      kind: 'templateNul';
      templateKey: 'clash_template' | 'singbox_template' | 'xray_json_template';
    }
  | {
      kind: 'budget';
      target: 'clash_template' | 'singbox_template' | 'xray_json_template' | 'payload';
      actualBytes: number;
      maxBytes: number;
    };

export function validateCoreForm(form: CoreFormState): {
  errors: Partial<Record<keyof CoreFormState, CoreFieldIssue>>;
  budgetBanner: Extract<CoreFieldIssue, { kind: 'budget' }> | null;
  payload: UpdateCoreSettingsRequest | null;
} {
  const errors: Partial<Record<keyof CoreFormState, CoreFieldIssue>> = {};
  let budgetBanner: Extract<CoreFieldIssue, { kind: 'budget' }> | null = null;

  const fp = form.default_fingerprint.trim();
  if (fp.length > 0 && !/^[a-zA-Z0-9_.-]{1,32}$/.test(fp)) {
    errors.default_fingerprint = { kind: 'fingerprint' };
  }

  const xhttpPath = form.xhttp_path.trim();
  if (xhttpPath.length > 0 && (!xhttpPath.startsWith('/') || /\s/.test(xhttpPath))) {
    errors.xhttp_path = { kind: 'xhttpPath' };
  }

  const templateKeys: ReadonlyArray<'clash_template' | 'singbox_template' | 'xray_json_template'> = [
    'clash_template',
    'singbox_template',
    'xray_json_template',
  ];

  for (const key of templateKeys) {
    const val = form[key];
    if (val.includes('\u0000')) {
      errors[key] = { kind: 'templateNul', templateKey: key };
      continue;
    }
    const actualBytes = getUtf8ByteLength(val);
    if (actualBytes > MAX_TEMPLATE_BYTES) {
      const issue: Extract<CoreFieldIssue, { kind: 'budget' }> = {
        kind: 'budget',
        target: key,
        actualBytes,
        maxBytes: MAX_TEMPLATE_BYTES,
      };
      errors[key] = issue;
      budgetBanner ??= issue;
    }
  }

  const payload: UpdateCoreSettingsRequest = {
    default_fingerprint: fp,
    xhttp_path: xhttpPath,
    xhttp_mode: form.xhttp_mode.trim(),
    x_padding_bytes: form.x_padding_bytes.trim(),
    clash_template: form.clash_template,
    singbox_template: form.singbox_template,
    xray_json_template: form.xray_json_template,
  };

  if (Object.keys(errors).length === 0) {
    const totalBytes = getUtf8ByteLength(payload);
    if (totalBytes > MAX_JSON_BODY_BYTES) {
      budgetBanner = {
        kind: 'budget',
        target: 'payload',
        actualBytes: totalBytes,
        maxBytes: MAX_JSON_BODY_BYTES,
      };
    }
  }

  if (Object.keys(errors).length > 0 || budgetBanner) {
    return { errors, budgetBanner, payload: null };
  }

  return { errors, budgetBanner: null, payload };
}
