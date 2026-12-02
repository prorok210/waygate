export interface ParseStrictPortOptions {
  label?: string;
  allowZero?: boolean;
}

export interface ParseStrictPortResult {
  value: number | null;
  error: string | null;
}

const STRICT_UNSIGNED_INT_RE = /^\d+$/;

export function parseStrictPort(raw: string, options: ParseStrictPortOptions = {}): ParseStrictPortResult {
  const { label = 'Port', allowZero = false } = options;
  const min = allowZero ? 0 : 1;
  const rangeText = allowZero ? '0 (auto) and 65535' : '1 and 65535';
  const trimmed = raw.trim();

  if (!trimmed || !STRICT_UNSIGNED_INT_RE.test(trimmed)) {
    return {
      value: null,
      error: `${label} must be a whole integer between ${rangeText}.`,
    };
  }

  const parsed = Number(trimmed);
  if (!Number.isSafeInteger(parsed) || parsed < min || parsed > 65535) {
    return {
      value: null,
      error: `${label} must be a whole integer between ${rangeText}.`,
    };
  }

  return { value: parsed, error: null };
}
