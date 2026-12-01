import { useCallback, useLayoutEffect, useRef } from 'react';
import type { NavigateOptions, URLSearchParamsInit } from 'react-router-dom';
import { useLocation, useSearchParams } from 'react-router-dom';

export type SearchParamUpdates = Record<string, string | null>;

export type UpdateSearchParams = (updates: SearchParamUpdates, options?: NavigateOptions) => void;

/**
 * Wraps React Router's `useSearchParams` to eliminate the React 19 `startTransition`
 * stale-closure race when multiple URL param updates fire before the previous
 * transition commits.
 *
 * `latestParamsRef` is updated synchronously inside `updateParams` before calling
 * `setSearchParams(next, options)`, and resynced in `useLayoutEffect` when router
 * location transitions commit (preserving newer pending targets if an intermediate
 * transition settles first, and resetting cleanly on external navigations).
 */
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
      // External navigation (<Link>, navigate(), or browser history).
      pendingKeysRef.current = [];
      latestParamsRef.current = new URLSearchParams(searchParams);
      return;
    }

    if (matchIndex < pending.length - 1) {
      // An earlier transition committed while a newer updateParams call is still pending.
      pendingKeysRef.current = pending.slice(matchIndex + 1);
      return;
    }

    // The latest pending updateParams call has committed.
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
