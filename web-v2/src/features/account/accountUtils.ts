import { getUtf8ByteLength } from '../../api/client';
import { sanitizeSvgToDataUri } from '../../lib/sanitizeSvg';

const dateTimeFormatter = new Intl.DateTimeFormat('en-US', {
  dateStyle: 'medium',
  timeStyle: 'short',
});

export function formatDateTime(isoString: string): string {
  const parsed = new Date(isoString);
  if (Number.isNaN(parsed.getTime())) {
    return isoString;
  }
  return dateTimeFormatter.format(parsed);
}

export function validateNewPassword(password: string): string | null {
  if (password.trim().length === 0) {
    return 'Password cannot be empty or whitespace only.';
  }
  if (password.includes('\u0000')) {
    return 'Password cannot contain NUL characters.';
  }
  const byteLen = getUtf8ByteLength(password);
  if (byteLen < 12) {
    return `Password must be at least 12 bytes (currently ${byteLen} bytes).`;
  }
  if (byteLen > 1024) {
    return `Password must not exceed 1,024 bytes (currently ${byteLen} bytes).`;
  }
  return null;
}

export function toSafeSvgDataUrl(rawSvg: string | null | undefined): string | null {
  return sanitizeSvgToDataUri(rawSvg);
}

export function isValidSixDigitCode(code: string): boolean {
  return /^\d{6}$/.test(code.trim());
}
