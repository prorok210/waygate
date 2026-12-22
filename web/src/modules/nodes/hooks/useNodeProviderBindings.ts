import { useCallback, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { providersQueries } from '@/modules/providers';
import { useProviderZones } from './useProviderZones';

export interface UseNodeProviderBindingsOptions {
  enabled: boolean;
  dnsProviderId: string;
  fallbackDnsProvider?: Schemas['NodeBoundProviderDTO'] | null;
  autoLoadZones?: boolean;
}

export function providerHasDnsCapabilities(
  provider: Schemas['ProviderDTO'],
  descriptor?: Schemas['ProviderDescriptorDTO'],
): boolean {
  if (provider.category !== 'dns') {
    return false;
  }
  if (descriptor) {
    return Boolean(descriptor.capabilities.can_manage_dns);
  }
  return true;
}

export function useNodeProviderBindings({
  enabled,
  dnsProviderId,
  fallbackDnsProvider,
  autoLoadZones = true,
}: UseNodeProviderBindingsOptions) {
  const [zonesRequestedForId, setZonesRequestedForId] = useState<number | null>(null);

  const providersQuery = useQuery({ ...providersQueries.list(), enabled });
  const catalogQuery = useQuery({ ...providersQueries.catalog(), enabled });

  const allProviders = useMemo<Schemas['ProviderDTO'][]>(
    () => providersQuery.data?.items ?? [],
    [providersQuery.data],
  );
  const descriptorByKind = useMemo(() => {
    const map = new Map<string, Schemas['ProviderDescriptorDTO']>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind, d);
    }
    return map;
  }, [catalogQuery.data]);

  const dnsProviders = useMemo<Schemas['ProviderDTO'][]>(
    () => allProviders.filter((p) => providerHasDnsCapabilities(p, descriptorByKind.get(p.kind))),
    [allProviders, descriptorByKind],
  );

  const selectedDnsProvider = useMemo(
    () => allProviders.find((p) => String(p.id) === dnsProviderId),
    [allProviders, dnsProviderId],
  );

  const selectedDnsDescriptor = selectedDnsProvider
    ? descriptorByKind.get(selectedDnsProvider.kind)
    : fallbackDnsProvider
      ? descriptorByKind.get(fallbackDnsProvider.kind)
      : undefined;

  const canManageDns = Boolean(enabled && selectedDnsDescriptor?.capabilities.can_manage_dns);

  const selectedDnsProviderId = selectedDnsProvider?.id ?? null;
  const zonesRequested =
    autoLoadZones || (selectedDnsProviderId !== null && zonesRequestedForId === selectedDnsProviderId);

  const dnsZones = useProviderZones(
    selectedDnsProvider,
    enabled && Boolean(selectedDnsProvider) && zonesRequested,
    selectedDnsDescriptor,
  );

  const requestLoadZones = useCallback(() => {
    if (selectedDnsProviderId !== null) {
      setZonesRequestedForId(selectedDnsProviderId);
    }
  }, [selectedDnsProviderId]);

  const refreshZones = useCallback(() => {
    if (selectedDnsProviderId === null) return;
    setZonesRequestedForId(selectedDnsProviderId);
    dnsZones.refresh();
  }, [selectedDnsProviderId, dnsZones]);

  return {
    allProviders,
    descriptorByKind,
    dnsProviders,
    capableDnsProviders: dnsProviders,
    selectedDnsProvider,
    selectedDnsDescriptor,
    canManageDns,
    zonesRequested,
    requestLoadZones,
    dnsZones: {
      ...dnsZones,
      refresh: refreshZones,
    },
  };
}
