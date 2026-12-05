export function decodeBase64Utf8(raw: string): string | null {
  try {
    const normalized = raw.trim().replace(/-/g, '+').replace(/_/g, '/');
    const padLen = (4 - (normalized.length % 4)) % 4;
    const padded = normalized + '='.repeat(padLen);
    const binary = atob(padded);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) {
      bytes[i] = binary.charCodeAt(i);
    }
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

export function safeDecodeURIComponent(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

export function splitHostPort(hostPort: string): { host: string; port: string } | null {
  const trimmed = hostPort.trim().replace(/\/+$/, '');
  if (!trimmed) return null;
  if (trimmed.startsWith('[')) {
    const closeIdx = trimmed.indexOf(']');
    if (closeIdx <= 1) return null;
    const host = trimmed.slice(1, closeIdx);
    const rest = trimmed.slice(closeIdx + 1);
    if (!rest) return { host, port: '' };
    if (!rest.startsWith(':')) return null;
    const port = rest.slice(1);
    if (port && !/^\d+$/.test(port)) return null;
    return { host, port };
  }
  const colonIdx = trimmed.lastIndexOf(':');
  if (colonIdx === -1) {
    return { host: trimmed, port: '' };
  }
  if (trimmed.indexOf(':') !== colonIdx) {
    return null;
  }
  const host = trimmed.slice(0, colonIdx);
  const port = trimmed.slice(colonIdx + 1);
  if (!host || (port && !/^\d+$/.test(port))) return null;
  return { host, port };
}

export function splitUriParts(rest: string): {
  authority: string;
  query: URLSearchParams;
  fragmentName?: string;
} | null {
  let body = rest;
  let fragmentName: string | undefined;
  const hashIdx = body.indexOf('#');
  if (hashIdx >= 0) {
    const rawFrag = safeDecodeURIComponent(body.slice(hashIdx + 1)).trim();
    if (rawFrag) fragmentName = rawFrag;
    body = body.slice(0, hashIdx);
  }

  let rawQuery = '';
  const qIdx = body.indexOf('?');
  if (qIdx >= 0) {
    rawQuery = body.slice(qIdx + 1);
    body = body.slice(0, qIdx);
  }
  const slashIdx = body.indexOf('/');
  if (slashIdx >= 0) {
    const tail = body.slice(slashIdx);
    if (tail !== '/') return null;
    body = body.slice(0, slashIdx);
  }
  return {
    authority: body,
    query: new URLSearchParams(rawQuery),
    fragmentName,
  };
}

export function splitUserInfoHostPort(authority: string): {
  userInfo: string | null;
  host: string;
  port: string;
} | null {
  const atIdx = authority.lastIndexOf('@');
  if (atIdx === -1) {
    const hp = splitHostPort(authority);
    if (!hp) return null;
    return { userInfo: null, host: hp.host, port: hp.port };
  }
  const userInfo = authority.slice(0, atIdx);
  const hp = splitHostPort(authority.slice(atIdx + 1));
  if (!hp) return null;
  return { userInfo, host: hp.host, port: hp.port };
}

export function hasExtraQueryKeys(query: URLSearchParams, allowed: ReadonlySet<string>): boolean {
  for (const key of query.keys()) {
    if (!allowed.has(key)) return true;
  }
  return false;
}
