const USERNAME_PATTERN = /^[a-zA-Z0-9_.\-@]{2,64}$/;
const SIX_DIGIT_TOTP_PATTERN = /^\d{6}$/;
const utf8Encoder = new TextEncoder();

export type AdminUsernameValidationError = 'length' | 'pattern';

export type AdminPasswordValidationError =
  | { kind: 'empty' }
  | { kind: 'nul' }
  | { kind: 'too_short'; chars: number }
  | { kind: 'too_long'; bytes: number };

export function getCodePointLength(value: string): number {
  return Array.from(value).length;
}

export function getUtf8ByteLength(value: string): number {
  return utf8Encoder.encode(value).byteLength;
}

export function validateAdminUsername(raw: string): AdminUsernameValidationError | null {
  const trimmed = raw.trim();
  if (trimmed.length < 2 || trimmed.length > 64) {
    return 'length';
  }
  if (!USERNAME_PATTERN.test(trimmed)) {
    return 'pattern';
  }
  return null;
}

export function validateAdminPassword(password: string): AdminPasswordValidationError | null {
  if (password.trim().length === 0) {
    return { kind: 'empty' };
  }
  if (password.includes('\u0000')) {
    return { kind: 'nul' };
  }
  const charLen = getCodePointLength(password);
  if (charLen < 12) {
    return { kind: 'too_short', chars: charLen };
  }
  const byteLen = getUtf8ByteLength(password);
  if (byteLen > 1024) {
    return { kind: 'too_long', bytes: byteLen };
  }
  return null;
}

export function isValidTotpCode(raw: string): boolean {
  return SIX_DIGIT_TOTP_PATTERN.test(raw.trim());
}
