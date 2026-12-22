import createClient from 'openapi-fetch';
import { ApiError, ByteBudgetError, parseErrorEnvelope, parseRetryAfter } from './errors';
import type { paths } from './schema.generated';
import {
  notifySyncWarningHandlers,
  registerSyncWarningHandler,
  type SyncWarningHandler,
} from './syncWarningBus';
import type { MeResponse } from './types';

export { ApiError, ByteBudgetError, parseErrorEnvelope, parseRetryAfter };
export { registerSyncWarningHandler, type SyncWarningHandler };

export const MAX_TEMPLATE_BYTES = 256 * 1024;
export const MAX_JSON_BODY_BYTES = 1024 * 1024;

const SYNTHETIC_ORIGIN = 'http://waygate.local';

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
const responsePathMap = new WeakMap<Response, string>();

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

let csrfTokenMemory: string | null = null;
let inflightCsrfRefresh: Promise<string> | null = null;

export interface ApiClientCallbacks {
  onUnauthorized?: () => void;
  onCsrfRotated?: (token: string) => void;
  onSyncWarning?: (warning: string) => void;
  onStepUpRequired?: () => Promise<boolean>;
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

function toRelativePath(rawUrl: string): string {
  if (!rawUrl) return '';
  if (rawUrl.startsWith('/')) return rawUrl;
  try {
    const parsed = new URL(rawUrl);
    return `${parsed.pathname}${parsed.search}`;
  } catch {
    return rawUrl;
  }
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

export type RequestOptions = {
  signal?: AbortSignal;
  maxBodyBytes?: number;
  headers?: Record<string, string>;
};

interface ExecuteRetryState {
  csrfRetried?: boolean;
  stepUpRetried?: boolean;
}

async function executeTransportFetch(
  method: string,
  path: string,
  serializedBody: string | undefined,
  options: RequestOptions = {},
  retryState: ExecuteRetryState = {},
): Promise<Response> {
  const normalizedPath = normalizePath(path);
  const isPublicAuth = PUBLIC_AUTH_PATHS.has(normalizedPath);
  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  };

  if (serializedBody !== undefined) {
    assertByteBudget(serializedBody, options.maxBodyBytes ?? MAX_JSON_BODY_BYTES, 'Request payload');
    if (!headers['Content-Type'] && !headers['content-type']) {
      headers['Content-Type'] = 'application/json';
    }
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

    if (res.status === 403 && apiErr.code === 'csrf_failed' && !retryState.csrfRetried && !isPublicAuth) {
      await refreshCsrfToken();
      return executeTransportFetch(method, path, serializedBody, options, {
        ...retryState,
        csrfRetried: true,
      });
    }

    if (
      res.status === 403 &&
      apiErr.code === 'step_up_required' &&
      !retryState.stepUpRetried &&
      !isPublicAuth &&
      normalizedPath !== '/api/v1/auth/step-up' &&
      clientCallbacks.onStepUpRequired
    ) {
      const verified = await clientCallbacks.onStepUpRequired();
      if (verified) {
        return executeTransportFetch(method, path, serializedBody, options, {
          ...retryState,
          stepUpRetried: true,
        });
      }
    }

    throw apiErr;
  }

  responsePathMap.set(res, path);
  return res;
}

class WaygateRequest extends globalThis.Request {
  readonly rawSerializedBody?: string;

  constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input, init);
    if (typeof init?.body === 'string' && init.body.length > 0) {
      this.rawSerializedBody = init.body;
    }
  }
}

function openApiTransportFetch(request: Request): Promise<Response> {
  const relativePath = toRelativePath(request.url);
  const headers: Record<string, string> = {};
  request.headers.forEach((value, key) => {
    const lower = key.toLowerCase();
    if (lower === 'content-type') {
      headers['Content-Type'] = value;
    } else if (lower === 'accept') {
      headers.Accept = value;
    } else {
      headers[key] = value;
    }
  });

  const upperMethod = request.method.toUpperCase();
  const maxBodyBytes = (request as Request & { maxBodyBytes?: number }).maxBodyBytes;
  const transportOptions: RequestOptions = {
    signal: request.signal,
    headers,
    maxBodyBytes,
  };

  if (request instanceof WaygateRequest) {
    return executeTransportFetch(upperMethod, relativePath, request.rawSerializedBody, transportOptions);
  }

  if (upperMethod === 'GET' || upperMethod === 'HEAD') {
    return executeTransportFetch(upperMethod, relativePath, undefined, transportOptions);
  }

  return request
    .text()
    .then((rawText) =>
      executeTransportFetch(
        upperMethod,
        relativePath,
        rawText.length > 0 ? rawText : undefined,
        transportOptions,
      ),
    );
}

export const openapiClient = createClient<paths>({
  baseUrl: SYNTHETIC_ORIGIN,
  credentials: 'same-origin',
  Request: WaygateRequest,
  fetch: openApiTransportFetch,
});

export async function unwrapOpenApi<T>(
  promise: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  const { data, response } = await promise;
  const path = responsePathMap.get(response) ?? toRelativePath(response.url);
  updateCsrfFromPayload(path, data);
  return data as T;
}

async function executeRequest<T>(
  method: string,
  path: string,
  body?: unknown,
  options: RequestOptions = {},
): Promise<T> {
  const serializedBody = body !== undefined ? JSON.stringify(body) : undefined;
  const res = await executeTransportFetch(method, path, serializedBody, options);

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
  registerSyncWarningHandler,
};
