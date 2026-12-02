import type { IPRotationState } from '@/api/types';

export type IPLifecycleTab = 'checks' | 'rotations';
export type CheckOkFilter = 'all' | 'ok' | 'failed';
export type CheckLimit = 50 | 100 | 250 | 500;
export type RotationLimit = 50 | 100 | 200;

export const CHECK_LIMIT_OPTIONS: readonly CheckLimit[] = [50, 100, 250, 500];
export const ROTATION_LIMIT_OPTIONS: readonly RotationLimit[] = [50, 100, 200];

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

export type RotationStepStatus = 'completed' | 'current' | 'upcoming' | 'failed' | 'rolled_back';

export interface RotationStepState {
  number: 1 | 2 | 3 | 4 | 5;
  status: RotationStepStatus;
}

export function buildRotationStepStates(state: IPRotationState): RotationStepState[] {
  const numbers: Array<1 | 2 | 3 | 4 | 5> = [1, 2, 3, 4, 5];
  const statusFor = (num: number): RotationStepStatus => {
    switch (state) {
      case 'planned':
        if (num === 1) return 'completed';
        if (num === 2) return 'current';
        return 'upcoming';
      case 'gated':
      case 'cutting_over':
        if (num <= 2) return 'completed';
        if (num === 3) return 'current';
        return 'upcoming';
      case 'verifying':
        if (num <= 3) return 'completed';
        if (num === 4) return 'current';
        return 'upcoming';
      case 'completed':
        return 'completed';
      case 'failed':
        if (num <= 3) return 'completed';
        if (num === 4) return 'failed';
        return 'upcoming';
      case 'rolling_back':
      case 'rolled_back':
        if (num <= 3) return 'completed';
        if (num === 4) return 'rolled_back';
        return 'upcoming';
    }
  };
  return numbers.map((number) => ({ number, status: statusFor(number) }));
}

export function parseIPLifecycleTab(raw: string | null): IPLifecycleTab {
  return raw === 'rotations' ? 'rotations' : 'checks';
}

export function parseNodeIdParam(raw: string | null): number | undefined {
  if (!raw) return undefined;
  const parsed = Number.parseInt(raw, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

export function parseCheckLimit(raw: string | null): CheckLimit {
  const num = raw ? Number.parseInt(raw, 10) : 100;
  if (num === 50 || num === 100 || num === 250 || num === 500) return num;
  return 100;
}

export function parseRotationLimit(raw: string | null): RotationLimit {
  const num = raw ? Number.parseInt(raw, 10) : 50;
  if (num === 50 || num === 100 || num === 200) return num;
  return 50;
}

export interface ParsedIpApiError {
  status?: number;
  code?: string;
  message: string;
  retryAfterSec?: number | null;
}

export function extractIpApiError(err: unknown): ParsedIpApiError {
  if (typeof err === 'object' && err !== null && 'error' in err && typeof err.error === 'string') {
    const rec = err as {
      status?: unknown;
      code?: unknown;
      error: string;
      retryAfterSec?: unknown;
    };
    return {
      status: typeof rec.status === 'number' ? rec.status : undefined,
      code: typeof rec.code === 'string' ? rec.code : undefined,
      message: rec.error,
      retryAfterSec: typeof rec.retryAfterSec === 'number' ? rec.retryAfterSec : null,
    };
  }
  if (err instanceof Error) {
    return { message: err.message };
  }
  return { message: 'Unexpected request error' };
}
