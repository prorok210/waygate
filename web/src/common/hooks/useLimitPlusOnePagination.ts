import { useCallback, useMemo, useState } from 'react';

export interface UseLimitPlusOnePaginationOptions {
  pageSize?: number;
  initialPage?: number;
}

export interface SlicePageResult<T> {
  visibleItems: T[];
  hasNext: boolean;
  hasPrev: boolean;
}

export function useLimitPlusOnePagination(options: UseLimitPlusOnePaginationOptions = {}) {
  const rawPageSize = options.pageSize;
  const safePageSize = typeof rawPageSize === 'number' && Number.isFinite(rawPageSize) ? rawPageSize : 50;
  const pageSize = Math.max(1, Math.min(499, Math.floor(safePageSize)));
  const rawInitialPage = options.initialPage;
  const safeInitialPage =
    typeof rawInitialPage === 'number' && Number.isFinite(rawInitialPage) ? rawInitialPage : 0;
  const [page, setPageState] = useState(Math.max(0, Math.floor(safeInitialPage)));

  const offset = page * pageSize;
  const requestLimit = pageSize + 1;

  const slicePage = useCallback(
    <T>(items: readonly T[]): SlicePageResult<T> => {
      const hasNext = items.length > pageSize;
      const visibleItems = hasNext ? items.slice(0, pageSize) : items.slice();
      return {
        visibleItems,
        hasNext,
        hasPrev: page > 0,
      };
    },
    [page, pageSize],
  );

  const nextPage = useCallback(() => {
    setPageState((p) => p + 1);
  }, []);

  const prevPage = useCallback(() => {
    setPageState((p) => Math.max(0, p - 1));
  }, []);

  const setPage = useCallback((next: number) => {
    const safeNext = Number.isFinite(next) ? next : 0;
    setPageState(Math.max(0, Math.floor(safeNext)));
  }, []);

  const resetPage = useCallback(() => {
    setPageState(0);
  }, []);

  return useMemo(
    () => ({
      page,
      pageSize,
      offset,
      requestLimit,
      slicePage,
      nextPage,
      prevPage,
      setPage,
      resetPage,
    }),
    [page, pageSize, offset, requestLimit, slicePage, nextPage, prevPage, setPage, resetPage],
  );
}
