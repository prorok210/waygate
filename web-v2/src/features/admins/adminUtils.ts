import { getUtf8ByteLength } from '../../api/client';

const USERNAME_PATTERN = /^[a-zA-Z0-9_.\-@]{2,64}$/;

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

export function validateAdminUsername(raw: string): string | null {
  const trimmed = raw.trim();
  if (trimmed.length < 2 || trimmed.length > 64) {
    return 'Username must be between 2 and 64 characters.';
  }
  if (!USERNAME_PATTERN.test(trimmed)) {
    return 'Use only letters, digits, or _ . - @ without spaces.';
  }
  return null;
}

export function validateAdminPassword(password: string): string | null {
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
