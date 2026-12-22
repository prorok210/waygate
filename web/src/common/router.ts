export function parseStandardSearch(searchStr: string): Record<string, string> {
  const raw = searchStr.startsWith('?') ? searchStr.slice(1) : searchStr;
  const params = new URLSearchParams(raw);
  const result: Record<string, string> = {};
  params.forEach((value, key) => {
    result[key] = value;
  });
  return result;
}

export function stringifyStandardSearch(search: Record<string, unknown>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(search)) {
    if (value === undefined || value === null) continue;
    params.set(key, String(value));
  }
  const str = params.toString();
  return str ? `?${str}` : '';
}

export interface ParsedRouterTarget {
  to: string;
  search?: Record<string, string>;
  hash?: string;
}

/**
 * Splits a relative internal URL string like "/nodes/2?tab=config#section"
 * into TanStack Router `{ to, search, hash }` options so query strings and
 * hashes are never folded into `pathname`.
 */
export function parseRouterTarget(target: string): ParsedRouterTarget {
  const hashIdx = target.indexOf('#');
  const beforeHash = hashIdx >= 0 ? target.slice(0, hashIdx) : target;
  const hash = hashIdx >= 0 ? target.slice(hashIdx + 1) : undefined;

  const queryIdx = beforeHash.indexOf('?');
  const pathname = queryIdx >= 0 ? beforeHash.slice(0, queryIdx) : beforeHash;
  const searchStr = queryIdx >= 0 ? beforeHash.slice(queryIdx + 1) : '';
  const search = searchStr ? parseStandardSearch(searchStr) : undefined;

  return {
    to: pathname || '/',
    ...(search ? { search } : {}),
    ...(hash !== undefined ? { hash } : {}),
  };
}

export function formatLocationHref(location: { pathname: string; searchStr: string; hash: string }): string {
  const hashSuffix = location.hash
    ? location.hash.startsWith('#')
      ? location.hash
      : `#${location.hash}`
    : '';
  return `${location.pathname}${location.searchStr}${hashSuffix}`;
}

export function normalizePath(pathname: string): string {
  if (!pathname) return '/';
  const trimmed = pathname.replace(/\/+$/, '');
  return trimmed === '' ? '/' : trimmed;
}

export function isSubpathMockMode(): boolean {
  return import.meta.env.VITE_API_MOCKS === 'on' && import.meta.env.BASE_URL !== '/';
}
