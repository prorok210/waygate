import type { TranslateFn } from '@/i18n';

export const MAX_ANYTLS_PADDING_SCHEME_LINES = 64;
export const MAX_ANYTLS_MIN_IDLE_SESSION = 1024;

const POSITIVE_GO_DURATION_RE = /^(?:[0-9]+(?:\.[0-9]+)?(?:ns|us|µs|μs|ms|s|m|h))+$/;

export interface AnytlsTransitDraftFields {
  padding_scheme_text: string;
  idle_session_check_interval: string;
  idle_session_timeout: string;
  min_idle_session: string;
}

export interface AnytlsTransitFieldErrors {
  padding_scheme?: string;
  idle_session_check_interval?: string;
  idle_session_timeout?: string;
  min_idle_session?: string;
}

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) return true;
  }
  return false;
}

export function isPositiveGoDuration(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed) return true;
  if (!POSITIVE_GO_DURATION_RE.test(trimmed)) return false;
  const numericMatches = trimmed.match(/[0-9]+(?:\.[0-9]+)?/g);
  return Boolean(numericMatches?.some((m) => Number(m) > 0));
}

export function parsePaddingSchemeLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

export function emptyAnytlsTransitDraftFields(): AnytlsTransitDraftFields {
  return {
    padding_scheme_text: '',
    idle_session_check_interval: '',
    idle_session_timeout: '',
    min_idle_session: '',
  };
}

export function anytlsDraftFieldsFromRecord(rec: Record<string, unknown>): AnytlsTransitDraftFields {
  const padding = Array.isArray(rec.padding_scheme)
    ? rec.padding_scheme.filter((line): line is string => typeof line === 'string').join('\n')
    : '';
  const minIdle =
    typeof rec.min_idle_session === 'number' &&
    Number.isFinite(rec.min_idle_session) &&
    rec.min_idle_session > 0
      ? String(Math.trunc(rec.min_idle_session))
      : '';
  return {
    padding_scheme_text: padding,
    idle_session_check_interval:
      typeof rec.idle_session_check_interval === 'string' ? rec.idle_session_check_interval : '',
    idle_session_timeout: typeof rec.idle_session_timeout === 'string' ? rec.idle_session_timeout : '',
    min_idle_session: minIdle,
  };
}

export function applyAnytlsFieldsToConfig(
  out: Record<string, unknown>,
  draft: AnytlsTransitDraftFields,
): void {
  const padding = parsePaddingSchemeLines(draft.padding_scheme_text);
  if (padding.length > 0) out.padding_scheme = padding;
  if (draft.idle_session_check_interval.trim()) {
    out.idle_session_check_interval = draft.idle_session_check_interval.trim();
  }
  if (draft.idle_session_timeout.trim()) {
    out.idle_session_timeout = draft.idle_session_timeout.trim();
  }
  const minIdleText = draft.min_idle_session.trim();
  if (minIdleText !== '') {
    const parsed = Number(minIdleText);
    if (Number.isInteger(parsed) && parsed > 0) {
      out.min_idle_session = parsed;
    }
  }
}

export function validateAnytlsTransitFields(
  draft: AnytlsTransitDraftFields,
  t: TranslateFn,
): AnytlsTransitFieldErrors {
  const errors: AnytlsTransitFieldErrors = {};
  const lines = parsePaddingSchemeLines(draft.padding_scheme_text);
  if (lines.length > MAX_ANYTLS_PADDING_SCHEME_LINES || lines.some((l) => hasControlChars(l))) {
    errors.padding_scheme = t('transitInbounds.errAnytlsPaddingScheme');
  }
  if (!isPositiveGoDuration(draft.idle_session_check_interval)) {
    errors.idle_session_check_interval = t('transitInbounds.errAnytlsIdleDuration');
  }
  if (!isPositiveGoDuration(draft.idle_session_timeout)) {
    errors.idle_session_timeout = t('transitInbounds.errAnytlsIdleDuration');
  }
  const minIdleText = draft.min_idle_session.trim();
  if (minIdleText !== '') {
    if (!/^[0-9]+$/.test(minIdleText)) {
      errors.min_idle_session = t('transitInbounds.errAnytlsMinIdle');
    } else {
      const n = Number(minIdleText);
      if (!Number.isInteger(n) || n < 0 || n > MAX_ANYTLS_MIN_IDLE_SESSION) {
        errors.min_idle_session = t('transitInbounds.errAnytlsMinIdle');
      }
    }
  }
  return errors;
}
