import { sanitizeSvgToDataUri } from '@/common/sanitizeSvg';

const SIX_DIGIT_PATTERN = /^\d{6}$/;
const utf8Encoder = new TextEncoder();

export type AccountTabId = 'security' | 'sessions';

export type AccountPasswordValidationError =
  | { kind: 'empty' }
  | { kind: 'nul' }
  | { kind: 'too_short'; chars: number; bytes: number }
  | { kind: 'too_long'; bytes: number };

export function getCodePointLength(value: string): number {
  return Array.from(value).length;
}

export function getUtf8ByteLength(value: string): number {
  return utf8Encoder.encode(value).byteLength;
}

export function resolveAccountTab(raw: string | null): AccountTabId {
  return raw === 'sessions' ? 'sessions' : 'security';
}

export function validateNewPassword(password: string): AccountPasswordValidationError | null {
  if (password.trim().length === 0) {
    return { kind: 'empty' };
  }
  if (password.includes('\u0000')) {
    return { kind: 'nul' };
  }
  const charLen = getCodePointLength(password);
  const byteLen = getUtf8ByteLength(password);
  if (byteLen > 1024) {
    return { kind: 'too_long', bytes: byteLen };
  }
  if (charLen < 12) {
    return { kind: 'too_short', chars: charLen, bytes: byteLen };
  }
  return null;
}

export function toSafeSvgDataUrl(rawSvg: string | null | undefined): string | null {
  return sanitizeSvgToDataUri(rawSvg);
}

export function isValidSixDigitCode(code: string): boolean {
  return SIX_DIGIT_PATTERN.test(code.trim());
}

export function buildRecoveryCodesFileContent(codes: readonly string[]): string {
  return [
    'Waygate Control Plane — Two-Factor Recovery Codes',
    'Each recovery code can be used once if you lose access to your authenticator app.',
    '',
    ...codes,
    '',
  ].join('\n');
}
