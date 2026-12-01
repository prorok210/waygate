function hasAsciiControlChar(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code <= 0x1f || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function isAuthPath(pathname: string): boolean {
  const normalized = pathname.toLowerCase();
  return (
    normalized === '' ||
    normalized === '/login' ||
    normalized.startsWith('/login/') ||
    normalized === '/totp' ||
    normalized.startsWith('/totp/')
  );
}

/**
 * Sanitizes a candidate returnUrl so only same-origin relative app paths
 * (excluding auth endpoints /login* and /totp*) are accepted.
 */
export function resolveSafeReturnUrl(returnUrl: string | null | undefined): string {
  if (
    !returnUrl ||
    hasAsciiControlChar(returnUrl) ||
    !returnUrl.startsWith('/') ||
    returnUrl.startsWith('//') ||
    returnUrl.startsWith('/\\')
  ) {
    return '/';
  }
  const pathOnly = returnUrl.split(/[?#]/, 1)[0] ?? '';
  if (isAuthPath(pathOnly)) {
    return '/';
  }
  return returnUrl;
}

/**
 * Returns a sanitized non-root returnUrl, or null when the target is bare '/' or invalid.
 */
export function resolveOptionalReturnUrl(returnUrl: string | null | undefined): string | null {
  const safe = resolveSafeReturnUrl(returnUrl);
  return safe === '/' ? null : safe;
}
