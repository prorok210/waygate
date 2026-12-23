export const DEFAULT_LIST_PAGE_SIZE = 25;
export const MAX_LIST_PAGE_SIZE = 500;
export const LIST_PAGE_SIZE_OPTIONS = [25, 50, 100] as const;

export function parseListPageSize(raw: string | null): number {
  if (!raw || !/^\d+$/.test(raw)) return DEFAULT_LIST_PAGE_SIZE;
  const parsed = Number.parseInt(raw, 10);
  if (parsed < 1) return DEFAULT_LIST_PAGE_SIZE;
  return Math.min(parsed, MAX_LIST_PAGE_SIZE);
}

export function parseListOffset(raw: string | null): number {
  if (!raw || !/^\d+$/.test(raw)) return 0;
  return Math.max(0, Number.parseInt(raw, 10));
}
