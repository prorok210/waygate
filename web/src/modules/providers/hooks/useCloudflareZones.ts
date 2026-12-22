import { useCallback, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { providersApi, providersKeys } from '../api/providers.queries';
import { buildListProviderZonesPayload } from '../model/provider.schema';
import { formatProviderApiError } from './useProviderMutations';

export interface CloudflareZonesState {
  zones: readonly Schemas['ProviderZoneDTO'][];
  isLoading: boolean;
  error: string | null;
  loaded: boolean;
  canFetch: boolean;
  onLoadZones: () => void;
}

interface ManualZonesResult {
  key: string;
  zones: Schemas['ProviderZoneDTO'][];
  error: string | null;
}

export function useCloudflareZones(options: {
  enabled: boolean;
  providerId?: number;
  hasStoredToken?: boolean;
  apiToken: string;
  baseUrl: string;
}): CloudflareZonesState | undefined {
  const { enabled, providerId, hasStoredToken = false, apiToken, baseUrl } = options;
  const trimmedToken = apiToken.trim();
  const trimmedBaseUrl = baseUrl.trim();
  const useStoredQuery = enabled && providerId !== undefined && hasStoredToken && trimmedToken === '';
  const canFetch = enabled && (trimmedToken.length > 0 || (providerId !== undefined && hasStoredToken));
  const manualKey = `${providerId ?? 'new'}|${trimmedToken}|${trimmedBaseUrl}`;

  const [manualResult, setManualResult] = useState<ManualZonesResult | null>(null);

  const storedQuery = useQuery({
    queryKey: [...providersKeys.all(), 'zones', providerId ?? 0, trimmedBaseUrl],
    queryFn: ({ signal }) =>
      providersApi.listZones(
        buildListProviderZonesPayload({
          kind: 'cloudflare',
          baseUrl: trimmedBaseUrl,
          providerId,
        }),
        { signal },
      ),
    enabled: useStoredQuery,
    retry: false,
    staleTime: 30_000,
  });

  const manualMutation = useMutation({
    mutationFn: (vars: { key: string; token: string; url: string }) =>
      providersApi.listZones(
        buildListProviderZonesPayload({
          kind: 'cloudflare',
          apiToken: vars.token,
          baseUrl: vars.url,
          providerId,
        }),
      ),
    onSuccess: (res, vars) => {
      setManualResult({ key: vars.key, zones: res.items, error: null });
    },
    onError: (err, vars) => {
      setManualResult({
        key: vars.key,
        zones: [],
        error: formatProviderApiError(err, 'Failed to load Cloudflare zones.'),
      });
    },
  });

  const onLoadZones = useCallback(() => {
    if (!canFetch) return;
    if (useStoredQuery) {
      void storedQuery.refetch();
      return;
    }
    manualMutation.mutate({ key: manualKey, token: trimmedToken, url: trimmedBaseUrl });
  }, [canFetch, useStoredQuery, storedQuery, manualMutation, manualKey, trimmedToken, trimmedBaseUrl]);

  if (!enabled) return undefined;

  if (useStoredQuery) {
    const queryError = storedQuery.isError
      ? formatProviderApiError(storedQuery.error, 'Failed to load Cloudflare zones.')
      : null;
    return {
      zones: storedQuery.data?.items ?? [],
      isLoading: storedQuery.isPending || storedQuery.isFetching,
      error: queryError,
      loaded: storedQuery.isSuccess,
      canFetch,
      onLoadZones,
    };
  }

  const activeManual = manualResult?.key === manualKey ? manualResult : null;
  const isManualPending = manualMutation.isPending && manualMutation.variables?.key === manualKey;

  return {
    zones: activeManual?.zones ?? [],
    isLoading: isManualPending,
    error: activeManual?.error ?? null,
    loaded: Boolean(activeManual && activeManual.error === null),
    canFetch,
    onLoadZones,
  };
}
