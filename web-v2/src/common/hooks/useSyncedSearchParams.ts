import { useCallback, useLayoutEffect, useRef } from 'react';
import type { NavigateOptions, URLSearchParamsInit } from 'react-router-dom';
import { useLocation, useSearchParams } from 'react-router-dom';

export type SearchParamUpdates = Record<string, string | null>;

export type UpdateSearchParams = (updates: SearchParamUpdates, options?: NavigateOptions) => void;

export function useSyncedSearchParams(
  defaultInit?: URLSearchParamsInit,
): readonly [URLSearchParams, UpdateSearchParams] {
  const [searchParams, setSearchParams] = useSearchParams(defaultInit);
  const location = useLocation();

  const latestParamsRef = useRef<URLSearchParams>(new URLSearchParams(searchParams));
  const pendingKeysRef = useRef<string[]>([]);

  useLayoutEffect(() => {
    const committed = searchParams.toString();
    const pending = pendingKeysRef.current;
    const matchIndex = pending.lastIndexOf(committed);

    if (matchIndex === -1) {
      pendingKeysRef.current = [];
      latestParamsRef.current = new URLSearchParams(searchParams);
      return;
    }

    if (matchIndex < pending.length - 1) {
      pendingKeysRef.current = pending.slice(matchIndex + 1);
      return;
    }

    pendingKeysRef.current = [];
    latestParamsRef.current = new URLSearchParams(searchParams);
  }, [location, searchParams]);

  const updateParams = useCallback<UpdateSearchParams>(
    (updates, options) => {
      const next = new URLSearchParams(latestParamsRef.current);
      for (const [key, value] of Object.entries(updates)) {
        if (value === null || value === '') {
          next.delete(key);
        } else {
          next.set(key, value);
        }
      }
      const prevKey = latestParamsRef.current.toString();
      const nextKey = next.toString();
      latestParamsRef.current = next;
      if (nextKey !== prevKey) {
        pendingKeysRef.current.push(nextKey);
      }
      setSearchParams(next, options);
    },
    [setSearchParams],
  );

  return [searchParams, updateParams] as const;
}
