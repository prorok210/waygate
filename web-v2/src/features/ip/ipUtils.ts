import { ApiError } from '../../api/client';
import type { IPRotationState } from '../../api/types';

export const IP_ROTATION_STATES: readonly IPRotationState[] = [
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'completed',
  'rolling_back',
  'rolled_back',
  'failed',
] as const;

export const NON_TERMINAL_ROTATION_STATES = new Set<IPRotationState>([
  'planned',
  'gated',
  'cutting_over',
  'verifying',
  'rolling_back',
]);

export const ROLLBACK_ALLOWED_STATES = new Set<IPRotationState>([
  'cutting_over',
  'verifying',
  'failed',
  'rolling_back',
]);

const UTC_FORMATTER = new Intl.DateTimeFormat('en-GB', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false,
  timeZone: 'UTC',
});

export function formatUtcTimestamp(iso: string | null | undefined): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const parts = UTC_FORMATTER.formatToParts(date);
  const byType = new Map(parts.map((p) => [p.type, p.value]));
  return `${byType.get('year') ?? '0000'}-${byType.get('month') ?? '00'}-${byType.get('day') ?? '00'} ${byType.get('hour') ?? '00'}:${byType.get('minute') ?? '00'}:${byType.get('second') ?? '00'} UTC`;
}

export function extractApiError(err: unknown): {
  code?: string;
  message: string;
  retryAfterSec?: number | null;
} {
  if (err instanceof ApiError) {
    return {
      code: err.code,
      message: err.error,
      retryAfterSec: err.retryAfterSec,
    };
  }
  if (err instanceof Error) {
    return { message: err.message };
  }
  return { message: 'Unexpected request error' };
}
