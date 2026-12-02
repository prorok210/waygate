const UTF8_ENCODER = new TextEncoder();
const SAFE_VPN_USERNAME_RE = /^[A-Za-z0-9_.@-]+$/;

export interface VPNUsernameValidationResult {
  valid: boolean;
  normalized: string;
  error?: string;
}

export function validateVPNUsername(raw: string): VPNUsernameValidationResult {
  const normalized = raw.trim();
  const byteLength = UTF8_ENCODER.encode(normalized).byteLength;

  if (byteLength < 1 || byteLength > 64) {
    return {
      valid: false,
      normalized,
      error: 'Username must be 1 to 64 characters',
    };
  }

  for (let i = 0; i < normalized.length; i += 1) {
    const code = normalized.charCodeAt(i);
    if (code < 0x20 || code === 0x7f || /\s/.test(normalized[i] ?? '')) {
      return {
        valid: false,
        normalized,
        error: 'Username must not contain spaces or control characters',
      };
    }
  }

  if (!SAFE_VPN_USERNAME_RE.test(normalized)) {
    return {
      valid: false,
      normalized,
      error: 'Username may only contain letters, digits, "_", ".", "-", and "@"',
    };
  }

  const lower = normalized.toLowerCase();
  if (
    lower === 'egress' ||
    lower.startsWith('egress-') ||
    lower === 'transit' ||
    lower.startsWith('transit-') ||
    lower === 'chain' ||
    lower.startsWith('chain-')
  ) {
    return {
      valid: false,
      normalized,
      error: 'Username is reserved for transit accounts',
    };
  }

  return { valid: true, normalized };
}

/**
 * Formats user secondary identity metadata cleanly, omitting empty fields so
 * empty display_name / telegram_id never render placeholder dashes ("— · —").
 */
export function formatUserSubtitle(
  displayName: string | null | undefined,
  telegramId: string | null | undefined,
): string {
  const parts: string[] = [];
  const trimmedName = displayName?.trim() ?? '';
  const trimmedTg = telegramId?.trim() ?? '';
  if (trimmedName) parts.push(trimmedName);
  if (trimmedTg) parts.push(trimmedTg);
  return parts.join(' · ');
}
