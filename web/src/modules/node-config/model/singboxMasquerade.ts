import type {
  SingboxMasquerade,
  SingboxMasqueradeFile,
  SingboxMasqueradeProxy,
  SingboxMasqueradeString,
} from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { isRecord } from './nodeCoreModel';

export type SingboxMasqueradeMode = 'none' | 'file' | 'proxy' | 'string';

export interface SingboxMasqueradeFormState {
  masquerade_mode: SingboxMasqueradeMode;
  masquerade_source_format: 'string' | 'object';
  masquerade_directory: string;
  masquerade_url: string;
  masquerade_rewrite_host: boolean;
  masquerade_status_code: string;
  masquerade_headers_text: string;
  masquerade_content: string;
}

const MAX_LOCAL_PATH_LEN = 512;
const MAX_MASQUERADE_HEADERS = 32;
const MAX_MASQUERADE_HEADER_NAME = 128;
const MAX_MASQUERADE_HEADER_VALUE = 2048;
const MAX_MASQUERADE_CONTENT_BYTES = 65536;
const HTTP_TOKEN_RE = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/;
const FORBIDDEN_PATH_CHARS_RE = /["'`\\;]/;
const utf8Encoder = new TextEncoder();

function hasControlChars(raw: string): boolean {
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

function hasDisallowedContentControlChars(raw: string): boolean {
  for (let i = 0; i < raw.length; i += 1) {
    const code = raw.charCodeAt(i);
    if ((code < 0x20 && code !== 0x0a && code !== 0x0d && code !== 0x09) || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function isValidLocalAbsPath(raw: string): boolean {
  if (!raw || raw.trim() !== raw || raw.length > MAX_LOCAL_PATH_LEN) return false;
  if (hasControlChars(raw) || FORBIDDEN_PATH_CHARS_RE.test(raw)) return false;
  if (!raw.startsWith('/')) return false;
  return !raw.split('/').includes('..');
}

export function isValidHttpUrl(raw: string): boolean {
  if (!raw || hasControlChars(raw)) return false;
  try {
    const u = new URL(raw);
    return (u.protocol === 'http:' || u.protocol === 'https:') && Boolean(u.host.trim());
  } catch {
    return false;
  }
}

export function isValidFileMasqueradeUrl(raw: string): boolean {
  if (!raw || hasControlChars(raw) || !raw.startsWith('file:///')) return false;
  if (raw.includes('?') || raw.includes('#')) return false;
  const rawPath = raw.slice('file://'.length);
  try {
    const decodedRawPath = decodeURIComponent(rawPath);
    const u = new URL(raw);
    if (u.protocol !== 'file:' || u.host !== '' || u.username !== '' || u.password !== '') return false;
    if (u.search !== '' || u.hash !== '') return false;
    const decodedUrlPath = decodeURIComponent(u.pathname);
    return (
      isValidLocalAbsPath(rawPath) &&
      isValidLocalAbsPath(decodedRawPath) &&
      isValidLocalAbsPath(decodedUrlPath)
    );
  } catch {
    return false;
  }
}

export function normalizeMasqueradeDirectoryInput(raw: string): string {
  const trimmed = raw.trim();
  if (trimmed.startsWith('file:///')) return trimmed.slice('file://'.length);
  return trimmed;
}

function isMasqueradeFileObj(val: unknown): val is SingboxMasqueradeFile {
  return isRecord(val) && val.type === 'file';
}

function isMasqueradeProxyObj(val: unknown): val is SingboxMasqueradeProxy {
  return isRecord(val) && val.type === 'proxy';
}

function isMasqueradeStringObj(val: unknown): val is SingboxMasqueradeString {
  return isRecord(val) && val.type === 'string';
}

export function emptySingboxMasqueradeFormState(): SingboxMasqueradeFormState {
  return {
    masquerade_mode: 'none',
    masquerade_source_format: 'string',
    masquerade_directory: '',
    masquerade_url: '',
    masquerade_rewrite_host: false,
    masquerade_status_code: '',
    masquerade_headers_text: '',
    masquerade_content: '',
  };
}

function formatHeadersText(headers: Record<string, string> | undefined): string {
  if (!headers) return '';
  return Object.entries(headers)
    .map(([k, v]) => `${k}: ${v}`)
    .join('\n');
}

function parseHeadersText(text: string): { headers: Record<string, string>; invalidLine: boolean } {
  const headers: Record<string, string> = {};
  const lines = text.split('\n');
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line) continue;
    const sep = line.indexOf(':');
    if (sep <= 0) return { headers: {}, invalidLine: true };
    const name = line.slice(0, sep).trim();
    const value = line.slice(sep + 1).trim();
    if (
      !name ||
      name.length > MAX_MASQUERADE_HEADER_NAME ||
      !HTTP_TOKEN_RE.test(name) ||
      value.length > MAX_MASQUERADE_HEADER_VALUE ||
      hasControlChars(value)
    ) {
      return { headers: {}, invalidLine: true };
    }
    headers[name] = value;
  }
  if (Object.keys(headers).length > MAX_MASQUERADE_HEADERS) {
    return { headers: {}, invalidLine: true };
  }
  return { headers, invalidLine: false };
}

export function masqueradeFormStateFromValue(val: SingboxMasquerade | undefined): SingboxMasqueradeFormState {
  const base = emptySingboxMasqueradeFormState();
  if (!val) return base;
  if (typeof val === 'string') {
    const trimmed = val.trim();
    if (!trimmed) return base;
    if (trimmed.startsWith('file:')) {
      return {
        ...base,
        masquerade_mode: 'file',
        masquerade_source_format: 'string',
        masquerade_directory: normalizeMasqueradeDirectoryInput(trimmed),
      };
    }
    return {
      ...base,
      masquerade_mode: 'proxy',
      masquerade_source_format: 'string',
      masquerade_url: trimmed,
    };
  }
  if (isMasqueradeFileObj(val)) {
    return {
      ...base,
      masquerade_mode: 'file',
      masquerade_source_format: 'object',
      masquerade_directory: typeof val.directory === 'string' ? val.directory : '',
    };
  }
  if (isMasqueradeProxyObj(val)) {
    return {
      ...base,
      masquerade_mode: 'proxy',
      masquerade_source_format: 'object',
      masquerade_url: typeof val.url === 'string' ? val.url : '',
      masquerade_rewrite_host: val.rewrite_host === true,
    };
  }
  if (isMasqueradeStringObj(val)) {
    return {
      ...base,
      masquerade_mode: 'string',
      masquerade_source_format: 'object',
      masquerade_status_code: val.status_code ? String(val.status_code) : '',
      masquerade_headers_text: formatHeadersText(val.headers),
      masquerade_content: typeof val.content === 'string' ? val.content : '',
    };
  }
  return base;
}

export function buildSingboxMasqueradeFromForm(
  state: SingboxMasqueradeFormState,
): SingboxMasquerade | undefined {
  switch (state.masquerade_mode) {
    case 'none':
      return undefined;
    case 'file': {
      const dir = normalizeMasqueradeDirectoryInput(state.masquerade_directory);
      if (!dir) return undefined;
      if (state.masquerade_source_format === 'object') {
        return { type: 'file', directory: dir };
      }
      return `file://${dir}`;
    }
    case 'proxy': {
      const url = state.masquerade_url.trim();
      if (!url) return undefined;
      if (state.masquerade_rewrite_host) {
        return { type: 'proxy', url, rewrite_host: true };
      }
      if (state.masquerade_source_format === 'object') {
        return { type: 'proxy', url };
      }
      return url;
    }
    case 'string': {
      const out: SingboxMasqueradeString = { type: 'string' };
      const statusRaw = state.masquerade_status_code.trim();
      if (statusRaw && /^\d+$/.test(statusRaw)) {
        out.status_code = Number.parseInt(statusRaw, 10);
      }
      const { headers, invalidLine } = parseHeadersText(state.masquerade_headers_text);
      if (!invalidLine && Object.keys(headers).length > 0) {
        out.headers = headers;
      }
      if (state.masquerade_content) {
        out.content = state.masquerade_content;
      }
      return out;
    }
  }
}

export function validateSingboxMasqueradeForm(
  state: SingboxMasqueradeFormState,
  t: TranslateFn,
): string | undefined {
  switch (state.masquerade_mode) {
    case 'none':
      return undefined;
    case 'file': {
      const raw = state.masquerade_directory.trim();
      if (!raw) return t('cores.singboxForm.validationMasqueradeDirectory');
      if (raw.startsWith('file:')) {
        return isValidFileMasqueradeUrl(raw)
          ? undefined
          : t('cores.singboxForm.validationMasqueradeDirectory');
      }
      return isValidLocalAbsPath(raw) ? undefined : t('cores.singboxForm.validationMasqueradeDirectory');
    }
    case 'proxy': {
      const url = state.masquerade_url.trim();
      return isValidHttpUrl(url) ? undefined : t('cores.singboxForm.validationMasqueradeUrl');
    }
    case 'string': {
      const statusRaw = state.masquerade_status_code.trim();
      if (statusRaw) {
        if (!/^\d+$/.test(statusRaw)) {
          return t('cores.singboxForm.validationMasqueradeStatusCode');
        }
        const status = Number.parseInt(statusRaw, 10);
        if (status < 100 || status > 599) {
          return t('cores.singboxForm.validationMasqueradeStatusCode');
        }
      }
      if (parseHeadersText(state.masquerade_headers_text).invalidLine) {
        return t('cores.singboxForm.validationMasqueradeHeaders');
      }
      if (
        utf8Encoder.encode(state.masquerade_content).length > MAX_MASQUERADE_CONTENT_BYTES ||
        hasDisallowedContentControlChars(state.masquerade_content)
      ) {
        return t('cores.singboxForm.validationMasqueradeContent');
      }
      return undefined;
    }
  }
}

export function validateSingboxMasqueradeValue(val: unknown, t: TranslateFn): string | undefined {
  if (val === undefined || val === null) return undefined;
  if (typeof val === 'string') {
    const trimmed = val.trim();
    if (!trimmed) return undefined;
    if (trimmed.startsWith('file:')) {
      return isValidFileMasqueradeUrl(trimmed)
        ? undefined
        : t('cores.singboxForm.validationMasqueradeDirectory');
    }
    return isValidHttpUrl(trimmed) ? undefined : t('cores.singboxForm.validationMasqueradeUrl');
  }
  if (!isRecord(val) || typeof val.type !== 'string') {
    return t('cores.singboxForm.validationMasqueradeUrl');
  }
  if (val.type === 'file') {
    if (
      val.url !== undefined ||
      val.rewrite_host === true ||
      val.status_code !== undefined ||
      val.headers !== undefined ||
      val.content !== undefined
    ) {
      return t('cores.singboxForm.validationMasqueradeDirectory');
    }
    return typeof val.directory === 'string' && isValidLocalAbsPath(val.directory.trim())
      ? undefined
      : t('cores.singboxForm.validationMasqueradeDirectory');
  }
  if (val.type === 'proxy') {
    if (
      val.directory !== undefined ||
      val.status_code !== undefined ||
      val.headers !== undefined ||
      val.content !== undefined
    ) {
      return t('cores.singboxForm.validationMasqueradeUrl');
    }
    return typeof val.url === 'string' && isValidHttpUrl(val.url.trim())
      ? undefined
      : t('cores.singboxForm.validationMasqueradeUrl');
  }
  if (val.type === 'string') {
    if (val.directory !== undefined || val.url !== undefined || val.rewrite_host === true) {
      return t('cores.singboxForm.validationMasqueradeContent');
    }
    if (val.status_code !== undefined) {
      if (
        typeof val.status_code !== 'number' ||
        !Number.isInteger(val.status_code) ||
        (val.status_code !== 0 && (val.status_code < 100 || val.status_code > 599))
      ) {
        return t('cores.singboxForm.validationMasqueradeStatusCode');
      }
    }
    if (val.headers !== undefined) {
      if (!isRecord(val.headers)) return t('cores.singboxForm.validationMasqueradeHeaders');
      const entries = Object.entries(val.headers);
      if (entries.length > MAX_MASQUERADE_HEADERS) {
        return t('cores.singboxForm.validationMasqueradeHeaders');
      }
      for (const [k, v] of entries) {
        if (
          !HTTP_TOKEN_RE.test(k) ||
          k.length > MAX_MASQUERADE_HEADER_NAME ||
          typeof v !== 'string' ||
          v.length > MAX_MASQUERADE_HEADER_VALUE ||
          hasControlChars(v)
        ) {
          return t('cores.singboxForm.validationMasqueradeHeaders');
        }
      }
    }
    if (val.content !== undefined) {
      if (
        typeof val.content !== 'string' ||
        utf8Encoder.encode(val.content).length > MAX_MASQUERADE_CONTENT_BYTES ||
        hasDisallowedContentControlChars(val.content)
      ) {
        return t('cores.singboxForm.validationMasqueradeContent');
      }
    }
    return undefined;
  }
  return t('cores.singboxForm.validationMasqueradeUrl');
}

export function formatSingboxMasqueradeSummary(val: SingboxMasquerade | undefined): string {
  if (!val) return '';
  if (typeof val === 'string') return val.trim();
  if (isMasqueradeFileObj(val)) return `file://${val.directory}`;
  if (isMasqueradeProxyObj(val)) {
    return val.rewrite_host ? `${val.url} (rewrite_host)` : val.url;
  }
  if (isMasqueradeStringObj(val)) {
    const code = val.status_code || 200;
    return `string · HTTP ${code}`;
  }
  return '';
}
