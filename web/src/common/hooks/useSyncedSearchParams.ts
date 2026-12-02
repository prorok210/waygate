import { useCallback, useLayoutEffect, useMemo, useRef } from 'react';
import { useLocation, useRouter } from '@tanstack/react-router';

export type SearchParamUpdates = Record<string, string | null>;

export interface SearchParamNavigateOptions {
  replace?: boolean;
}

export type UpdateSearchParams = (updates: SearchParamUpdates, options?: SearchParamNavigateOptions) => void;

type SearchParamsInitInput = string | URLSearchParams | Record<string, string> | Array<[string, string]>;

export function useSyncedSearchParams(
  defaultInit?: SearchParamsInitInput,
): readonly [URLSearchParams, UpdateSearchParams] {
  const router = useRouter();
  const location = useLocation();
  const searchStr = location.searchStr;

  const searchParams = useMemo(() => {
    const params = new URLSearchParams(searchStr);
    if (defaultInit !== undefined && params.size === 0) {
      return new URLSearchParams(defaultInit);
    }
    return params;
  }, [defaultInit, searchStr]);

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
      const nextSearch: Record<string, string> = {};
      next.forEach((value, key) => {
        nextSearch[key] = value;
      });
      void router.navigate({
        to: router.state.location.pathname,
        search: nextSearch,
        replace: options?.replace,
      });
    },
    [router],
  );

  return [searchParams, updateParams] as const;
}
