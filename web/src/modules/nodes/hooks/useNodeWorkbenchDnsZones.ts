import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { providersQueries } from '@/modules/providers';
import { useProviderZones } from './useProviderZones';

export interface WorkbenchDnsProviderRef {
  id: number;
  name: string;
  kind: string;
}

export function useNodeWorkbenchDnsZones(dnsProvider?: WorkbenchDnsProviderRef) {
  const hasDnsProvider = Boolean(dnsProvider?.id);
  const catalogQuery = useQuery({
    ...providersQueries.catalog('dns'),
    enabled: hasDnsProvider,
    staleTime: 60_000,
  });

  const dnsDescriptor = useMemo(() => {
    if (!dnsProvider) return undefined;
    return catalogQuery.data?.items?.find((item) => item.kind === dnsProvider.kind);
  }, [catalogQuery.data, dnsProvider]);

  const zonesState = useProviderZones(dnsProvider, hasDnsProvider, dnsDescriptor);

  return {
    dnsProvider,
    dnsZones: zonesState.zones,
    dnsZonesLoading: zonesState.isLoading,
    dnsZonesError: zonesState.error,
  };
}
