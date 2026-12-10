import { useCallback } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { CloudServerDTO } from '@/api/types';
import { providersApi, providersKeys, providersQueries } from '@/modules/providers';

export interface UseProviderServersResult {
  servers: CloudServerDTO[];
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  load: () => Promise<CloudServerDTO[]>;
  refresh: () => void;
}

export function formatProviderQueryError(err: unknown): string | null {
  if (!err) return null;
  if (err instanceof ApiError) {
    return `${err.code}: ${err.error}`;
  }
  return err instanceof Error ? err.message : String(err);
}

export function useProviderServers(
  providerId: number | null | undefined,
  enabled: boolean,
): UseProviderServersResult {
  const queryClient = useQueryClient();
  const validId = typeof providerId === 'number' && providerId > 0 ? providerId : null;
  const active = Boolean(enabled && validId !== null);

  const query = useQuery({
    ...providersQueries.servers(validId ?? 0),
    enabled: active,
    retry: false,
  });

  const load = useCallback(async (): Promise<CloudServerDTO[]> => {
    if (validId === null) return [];
    const data = await queryClient.fetchQuery({
      ...providersQueries.servers(validId),
      retry: false,
    });
    return data.items ?? [];
  }, [queryClient, validId]);

  const refresh = useCallback(() => {
    if (validId === null) return;
    void queryClient
      .fetchQuery({
        queryKey: providersKeys.servers(validId),
        queryFn: ({ signal }) => providersApi.servers(validId, true, { signal }),
        staleTime: 0,
        retry: false,
      })
      .catch(() => {});
  }, [queryClient, validId]);

  return {
    servers: query.data?.items ?? [],
    isLoading: active && query.isLoading,
    isFetching: active && query.isFetching,
    error: active ? formatProviderQueryError(query.error) : null,
    load,
    refresh,
  };
}
