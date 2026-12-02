import {
  notifySyncWarningHandlers,
  registerSyncWarningHandler,
  type SyncWarningHandler,
} from './syncWarningBus';
import type { ErrorEnvelope, MeResponse } from './types';

export { registerSyncWarningHandler, type SyncWarningHandler };

export const MAX_TEMPLATE_BYTES = 256 * 1024;
export const MAX_JSON_BODY_BYTES = 1024 * 1024;

const PUBLIC_AUTH_PATHS = new Set(['/api/v1/auth/login', '/api/v1/auth/totp']);
const CSRF_SYNC_PATHS = new Set([
  '/api/v1/auth/login',
  '/api/v1/auth/totp',
  '/api/v1/auth/me',
  '/api/v1/auth/change-password',
  '/api/v1/auth/totp/enable',
  '/api/v1/auth/totp/disable',
]);

const utf8Encoder = new TextEncoder();

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly error: string;
  readonly retryAfterSec: number | null;
  readonly syncWarning?: string;

  constructor(options: {
    status: number;
    code: string;
    error: string;
    retryAfterSec?: number | null;
    syncWarning?: string;
  }) {
    super(options.error);
    this.name = 'ApiError';
    this.status = options.status;
    this.code = options.code;
    this.error = options.error;
    this.retryAfterSec = options.retryAfterSec ?? null;
    this.syncWarning = options.syncWarning;
  }
}

export class ByteBudgetError extends Error {
  readonly actualBytes: number;
  readonly maxBytes: number;
  readonly fieldLabel: string;

  constructor(message: string, actualBytes: number, maxBytes: number, fieldLabel: string) {
    super(message);
    this.name = 'ByteBudgetError';
    this.actualBytes = actualBytes;
    this.maxBytes = maxBytes;
    this.fieldLabel = fieldLabel;
  }
}

export function getUtf8ByteLength(value: string | unknown): number {
  const raw = typeof value === 'string' ? value : JSON.stringify(value);
  return utf8Encoder.encode(raw).byteLength;
}

export function assertByteBudget(value: string | unknown, maxBytes: number, fieldLabel = 'Payload'): void {
  const actualBytes = getUtf8ByteLength(value);
  if (actualBytes > maxBytes) {
    throw new ByteBudgetError(
      `${fieldLabel} exceeds maximum size (${actualBytes.toLocaleString('en-US')} bytes > ${maxBytes.toLocaleString('en-US')} bytes)`,
      actualBytes,
      maxBytes,
      fieldLabel,
    );
  }
}

export function triStatePatch<T extends Record<string, unknown>>(patch: T): Partial<T> {
  const out: Partial<T> = {};
  for (const key of Object.keys(patch) as Array<keyof T>) {
    const val = patch[key];
    if (val !== undefined) {
      out[key] = val;
    }
  }
  return out;
}

export function parseRetryAfter(headerValue: string | null): number | null {
  if (!headerValue) return null;
  const trimmed = headerValue.trim();
  if (!trimmed) return null;
  if (/^-?\d+$/.test(trimmed)) {
    const seconds = Number.parseInt(trimmed, 10);
    return Number.isFinite(seconds) && seconds > 0 ? seconds : null;
  }
  const timestamp = Date.parse(trimmed);
  if (Number.isNaN(timestamp)) return null;
  return Math.max(1, Math.ceil((timestamp - Date.now()) / 1000));
}

function statusToFallbackCode(status: number): string {
  switch (status) {
    case 400:
      return 'bad_request';
    case 401:
      return 'unauthorized';
    case 403:
      return 'forbidden';
    case 404:
      return 'not_found';
    case 409:
      return 'conflict';
    case 413:
      return 'payload_too_large';
    case 422:
      return 'unprocessable_entity';
    case 429:
      return 'rate_limited';
    case 502:
      return 'bad_gateway';
    case 503:
      return 'service_unavailable';
    default:
      return 'request_failed';
  }
}

function isErrorEnvelope(value: unknown): value is ErrorEnvelope {
  return (
    typeof value === 'object' &&
    value !== null &&
    'code' in value &&
    typeof (value as { code: unknown }).code === 'string' &&
    'error' in value &&
    typeof (value as { error: unknown }).error === 'string'
  );
}

export async function parseErrorEnvelope(res: Response): Promise<ApiError> {
  const retryAfterSec = parseRetryAfter(res.headers.get('Retry-After'));
  const syncWarning = res.headers.get('X-Waygate-Sync-Warning') ?? undefined;
  let text = '';
  try {
    text = await res.text();
  } catch {
    text = '';
  }

  if (text) {
    try {
      const parsed: unknown = JSON.parse(text);
      if (isErrorEnvelope(parsed)) {
        return new ApiError({
          status: res.status,
          code: parsed.code,
          error: parsed.error,
          retryAfterSec,
          syncWarning,
        });
      }
    } catch {
      // Fall through to plain-text fallback
    }
  }

  return new ApiError({
    status: res.status,
    code: statusToFallbackCode(res.status),
    error: text.trim() || res.statusText || 'Request failed',
    retryAfterSec,
    syncWarning,
  });
}

let csrfTokenMemory: string | null = null;
let inflightCsrfRefresh: Promise<string> | null = null;

export interface ApiClientCallbacks {
  onUnauthorized?: () => void;
  onCsrfRotated?: (token: string) => void;
  onSyncWarning?: (warning: string) => void;
}

let clientCallbacks: ApiClientCallbacks = {};

export function emitSyncWarning(warning: string): void {
  clientCallbacks.onSyncWarning?.(warning);
  notifySyncWarningHandlers(warning);
}

export function getCsrfToken(): string | null {
  return csrfTokenMemory;
}

export function setCsrfToken(token: string | null): void {
  csrfTokenMemory = token && token.length > 0 ? token : null;
}

export function clearCsrfToken(): void {
  csrfTokenMemory = null;
}

export function configureApiClient(callbacks: ApiClientCallbacks): void {
  clientCallbacks = callbacks;
}

function normalizePath(path: string): string {
  const idx = path.indexOf('?');
  return idx >= 0 ? path.slice(0, idx) : path;
}

function isUnsafeMethod(method: string): boolean {
  const upper = method.toUpperCase();
  return upper === 'POST' || upper === 'PUT' || upper === 'PATCH' || upper === 'DELETE';
}

function updateCsrfFromPayload(path: string, data: unknown): void {
  const normalized = normalizePath(path);
  if (!CSRF_SYNC_PATHS.has(normalized)) return;
  if (typeof data !== 'object' || data === null) return;
  const candidate = (data as { csrf_token?: unknown }).csrf_token;
  if (typeof candidate === 'string' && candidate.length > 0) {
    setCsrfToken(candidate);
    clientCallbacks.onCsrfRotated?.(candidate);
  }
}

async function refreshCsrfToken(): Promise<string> {
  if (inflightCsrfRefresh) {
    return inflightCsrfRefresh;
  }

  inflightCsrfRefresh = (async () => {
    const res = await fetch('/api/v1/auth/me', {
      method: 'GET',
      credentials: 'same-origin',
      headers: {
        Accept: 'application/json',
      },
    });

    if (res.status === 401) {
      clearCsrfToken();
      clientCallbacks.onUnauthorized?.();
      throw await parseErrorEnvelope(res);
    }

    if (!res.ok) {
      throw await parseErrorEnvelope(res);
    }

    const me = (await res.json()) as MeResponse;
    if (!me.csrf_token) {
      throw new ApiError({
        status: 403,
        code: 'csrf_failed',
        error: 'Unable to refresh CSRF token from session',
      });
    }

    setCsrfToken(me.csrf_token);
    clientCallbacks.onCsrfRotated?.(me.csrf_token);
    return me.csrf_token;
  })().finally(() => {
    inflightCsrfRefresh = null;
  });

  return inflightCsrfRefresh;
}

export interface RequestOptions {
  signal?: AbortSignal;
  maxBodyBytes?: number;
  headers?: Record<string, string>;
}

async function executeRequest<T>(
  method: string,
  path: string,
  body?: unknown,
  options: RequestOptions = {},
  isRetry = false,
): Promise<T> {
  const normalizedPath = normalizePath(path);
  const isPublicAuth = PUBLIC_AUTH_PATHS.has(normalizedPath);
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  };

  let serializedBody: string | undefined;
  if (body !== undefined) {
    serializedBody = JSON.stringify(body);
    assertByteBudget(serializedBody, options.maxBodyBytes ?? MAX_JSON_BODY_BYTES, 'Request payload');
    headers['Content-Type'] = 'application/json';
  }

  if (isUnsafeMethod(method) && !isPublicAuth && csrfTokenMemory) {
    headers['X-Waygate-CSRF'] = csrfTokenMemory;
  }

  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers,
    body: serializedBody,
    signal: options.signal,
  });

  const syncWarning = res.headers.get('X-Waygate-Sync-Warning');
  if (syncWarning) {
    emitSyncWarning(syncWarning);
  }

  if (!res.ok) {
    const apiErr = await parseErrorEnvelope(res);

    if (res.status === 401 && !isPublicAuth) {
      clearCsrfToken();
      clientCallbacks.onUnauthorized?.();
      throw apiErr;
    }

    if (res.status === 403 && apiErr.code === 'csrf_failed' && !isRetry && !isPublicAuth) {
      await refreshCsrfToken();
      return executeRequest<T>(method, path, body, options, true);
    }

    throw apiErr;
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const text = await res.text();
  if (!text) {
    return undefined as T;
  }

  const parsed = JSON.parse(text) as T;
  updateCsrfFromPayload(path, parsed);
  return parsed;
}

export interface DownloadBlobOptions {
  method?: 'GET' | 'POST';
  signal?: AbortSignal;
  defaultFilename?: string;
}

export interface DownloadBlobResult {
  blob: Blob;
  filename: string;
  contentLength: number | null;
}

function parseFilenameFromContentDisposition(headerValue: string | null, fallback: string): string {
  if (!headerValue) return fallback;
  const extMatch = /filename\*\s*=\s*(?:UTF-8''|utf-8'')([^;\s]+)/i.exec(headerValue);
  if (extMatch?.[1]) {
    try {
      return decodeURIComponent(extMatch[1]);
    } catch {
      return extMatch[1];
    }
  }
  const quotedMatch = /filename="([^"]+)"/i.exec(headerValue);
  if (quotedMatch?.[1]) return quotedMatch[1];
  const bareMatch = /filename=([^;\s]+)/i.exec(headerValue);
  if (bareMatch?.[1]) return bareMatch[1];
  return fallback;
}

async function executeDownloadBlob(
  path: string,
  options: DownloadBlobOptions = {},
  isRetry = false,
): Promise<DownloadBlobResult> {
  const method = options.method ?? 'POST';
  const headers: Record<string, string> = {};
  if (isUnsafeMethod(method) && csrfTokenMemory) {
    headers['X-Waygate-CSRF'] = csrfTokenMemory;
  }

  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers,
    signal: options.signal,
  });

  if (!res.ok) {
    const apiErr = await parseErrorEnvelope(res);
    if (res.status === 401) {
      clearCsrfToken();
      clientCallbacks.onUnauthorized?.();
      throw apiErr;
    }
    if (res.status === 403 && apiErr.code === 'csrf_failed' && !isRetry) {
      await refreshCsrfToken();
      return executeDownloadBlob(path, options, true);
    }
    throw apiErr;
  }

  const blob = await res.blob();
  const filename = parseFilenameFromContentDisposition(
    res.headers.get('Content-Disposition'),
    options.defaultFilename ?? 'waygate-backup.db',
  );
  const rawLength = res.headers.get('Content-Length');
  const parsedLength = rawLength ? Number.parseInt(rawLength, 10) : Number.NaN;
  const contentLength = Number.isFinite(parsedLength) ? parsedLength : null;

  return {
    blob,
    filename,
    contentLength,
  };
}

export const apiClient = {
  get<T>(path: string, options?: RequestOptions): Promise<T> {
    return executeRequest<T>('GET', path, undefined, options);
  },
  post<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return executeRequest<T>('POST', path, body, options);
  },
  put<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return executeRequest<T>('PUT', path, body, options);
  },
  patch<T>(path: string, body?: unknown, options?: RequestOptions): Promise<T> {
    return executeRequest<T>('PATCH', path, body, options);
  },
  delete<T>(path: string, options?: RequestOptions): Promise<T> {
    return executeRequest<T>('DELETE', path, undefined, options);
  },
  downloadBlob(path: string, options?: DownloadBlobOptions): Promise<DownloadBlobResult> {
    return executeDownloadBlob(path, options);
  },
  registerSyncWarningHandler,
};
