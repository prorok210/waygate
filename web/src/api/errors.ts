import type { Schemas } from './types';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly error: string;
  readonly retryAfterSec: number | null;
  readonly syncWarning?: string;
  readonly nodeId?: number;
  readonly nodeName?: string;
  readonly stage?: Schemas['ReconcileStage'];
  readonly reason?: string;

  constructor(options: {
    status: number;
    code: string;
    error: string;
    retryAfterSec?: number | null;
    syncWarning?: string;
    nodeId?: number;
    nodeName?: string;
    stage?: Schemas['ReconcileStage'];
    reason?: string;
  }) {
    super(options.error);
    this.name = 'ApiError';
    this.status = options.status;
    this.code = options.code;
    this.error = options.error;
    this.retryAfterSec = options.retryAfterSec ?? null;
    this.syncWarning = options.syncWarning;
    this.nodeId = options.nodeId;
    this.nodeName = options.nodeName;
    this.stage = options.stage;
    this.reason = options.reason;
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

const RECONCILE_STAGES = new Set<Schemas['ReconcileStage']>(['validate', 'apply', 'restart', 'rollback']);

function parseReconcileStage(value: unknown): Schemas['ReconcileStage'] | undefined {
  return typeof value === 'string' && RECONCILE_STAGES.has(value as Schemas['ReconcileStage'])
    ? (value as Schemas['ReconcileStage'])
    : undefined;
}

function isErrorEnvelope(value: unknown): value is Schemas['ErrorEnvelope'] {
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
          nodeId: typeof parsed.node_id === 'number' ? parsed.node_id : undefined,
          nodeName: typeof parsed.node_name === 'string' ? parsed.node_name : undefined,
          stage: parseReconcileStage(parsed.stage),
          reason: typeof parsed.reason === 'string' ? parsed.reason : undefined,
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
