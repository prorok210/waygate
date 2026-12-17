import type { KeyboardEvent } from 'react';

export const MAX_XMUX_KEEPALIVE_SEC = 86_400;
export const MAX_XMUX_RANGE_VALUE = 1_000_000;
export const MAX_PORT = 65_535;

/**
 * Strips every non-digit character so unsigned integer inputs never contain letters, signs, or punctuation.
 */
export function sanitizeDigitsInput(raw: string): string {
  return raw.replace(/\D+/g, '');
}

/**
 * Strips everything except ASCII digits and at most one internal hyphen (e.g. "16" or "16-32").
 * Never permits a leading hyphen or multiple hyphens.
 */
export function sanitizeRangeInput(raw: string): string {
  let out = '';
  let seenDash = false;
  for (const ch of raw) {
    if (ch >= '0' && ch <= '9') {
      out += ch;
    } else if (ch === '-' && !seenDash && out.length > 0) {
      out += '-';
      seenDash = true;
    }
  }
  return out;
}

/**
 * Parses an unsigned integer string after stripping non-digits. Returns undefined when blank.
 */
export function parseOptionalUnsignedInt(raw: string): number | undefined {
  const digits = sanitizeDigitsInput(raw);
  if (!digits) return undefined;
  const num = Number.parseInt(digits, 10);
  return Number.isSafeInteger(num) ? num : undefined;
}

/**
 * Blocks typing any printable character other than ASCII digits 0-9 while preserving navigation and shortcuts.
 */
export function blockNonDigitKeyDown(e: KeyboardEvent<HTMLInputElement>): void {
  if (e.ctrlKey || e.metaKey || e.altKey || e.nativeEvent.isComposing) return;
  if (e.key.length === 1 && (e.key < '0' || e.key > '9')) {
    e.preventDefault();
  }
}

/**
 * Blocks typing anything except ASCII digits or a single non-leading hyphen for min-max range inputs.
 */
export function blockInvalidRangeKeyDown(e: KeyboardEvent<HTMLInputElement>): void {
  if (e.ctrlKey || e.metaKey || e.altKey || e.nativeEvent.isComposing) return;
  if (e.key.length !== 1) return;
  if (e.key >= '0' && e.key <= '9') return;
  if (e.key === '-') {
    const el = e.currentTarget;
    const start = el.selectionStart ?? el.value.length;
    const end = el.selectionEnd ?? el.value.length;
    const next = el.value.slice(0, start) + '-' + el.value.slice(end);
    if (sanitizeRangeInput(next) === next) return;
  }
  e.preventDefault();
}

export type XMuxRangeValidationError = 'format' | 'bounds' | 'order';

/**
 * Validates an optional Xray range string ("16" or "16-32") with the same rules as Go validateXMuxRangeValue.
 * Blank string is valid (means default / unlimited).
 */
export function validateXMuxRangeString(raw: string): XMuxRangeValidationError | null {
  if (raw === '') return null;
  if (raw.trim() !== raw) return 'format';
  const parts = raw.split('-');
  if (parts.length > 2) return 'format';
  let prev = -1;
  for (let i = 0; i < parts.length; i += 1) {
    const part = parts[i] ?? '';
    if (!/^\d+$/.test(part)) return 'format';
    const num = Number.parseInt(part, 10);
    if (!Number.isSafeInteger(num) || num < 0 || num > MAX_XMUX_RANGE_VALUE) {
      return 'bounds';
    }
    if (i === 1 && num < prev) {
      return 'order';
    }
    prev = num;
  }
  return null;
}

export function isValidKeepAliveSeconds(raw: string): boolean {
  if (raw === '') return true;
  if (!/^\d+$/.test(raw)) return false;
  const num = Number.parseInt(raw, 10);
  return Number.isSafeInteger(num) && num >= 0 && num <= MAX_XMUX_KEEPALIVE_SEC;
}
