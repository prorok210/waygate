import { useCallback, useMemo } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { providersApi, providersKeys } from '@/modules/providers';
import { providerSupportsZoneListing } from '../model/dnsConfig';
import { formatProviderQueryError } from './useProviderServers';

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
  const supported = providerSupportsZoneListing(provider, descriptor);
  const providerId = provider?.id ?? 0;
  const kind = provider?.kind ?? '';
  const active = Boolean(enabled && supported && providerId > 0);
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
    if (!supported || providerId <= 0) return;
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
  }, [kind, providerId, queryClient, queryKey, supported]);

  return {
    supported,
    zones: query.data?.items ?? [],
    isLoading: active && query.isLoading,
    isFetching: active && query.isFetching,
    error: active ? formatProviderQueryError(query.error) : null,
    refresh,
  };
}
