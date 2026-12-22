import { useCallback, useMemo } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { useOptionalAuth } from '@/modules/auth';
import { providersApi, providersKeys } from '@/modules/providers';
import { providerSupportsZoneListing } from '../model/dnsConfig';

function formatProviderQueryError(err: unknown): string | null {
  if (!err) return null;
  if (err instanceof ApiError) return err.error || err.message;
  if (err instanceof Error) return err.message;
  return String(err);
}

export interface UseProviderZonesResult {
  supported: boolean;
  zones: ProviderZoneDTO[];
  isLoading: boolean;
  isFetching: boolean;
  error: string | null;
  refresh: () => void;
}

export function useProviderZones(
  provider: Pick<ProviderDTO, 'id' | 'kind'> | undefined,
  enabled: boolean,
  descriptor?: ProviderDescriptorDTO,
): UseProviderZonesResult {
  const queryClient = useQueryClient();
  const { canMutate } = useOptionalAuth();
  const supported = providerSupportsZoneListing(provider, descriptor);
  const providerId = provider?.id ?? 0;
  const kind = provider?.kind ?? '';
  const active = Boolean(enabled && canMutate && supported && providerId > 0);
  const queryKey = useMemo(
    () => [...providersKeys.all(), 'node-zones', providerId, kind] as const,
    [kind, providerId],
  );

  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) =>
      providersApi.listZones(
        {
          kind,
          provider_id: providerId,
        },
        { signal },
      ),
    enabled: active,
    retry: false,
    staleTime: 30_000,
  });

  const refresh = useCallback(() => {
    if (!canMutate || !supported || providerId <= 0) return;
    void queryClient
      .fetchQuery({
        queryKey,
        queryFn: ({ signal }) =>
          providersApi.listZones(
            {
              kind,
              provider_id: providerId,
            },
            { signal },
          ),
        staleTime: 0,
        retry: false,
      })
      .catch(() => {});
  }, [canMutate, kind, providerId, queryClient, queryKey, supported]);

  return {
    supported,
    zones: query.data?.items ?? [],
    isLoading: active && query.isLoading,
    isFetching: active && query.isFetching,
    error: active ? formatProviderQueryError(query.error) : null,
    refresh,
  };
}
