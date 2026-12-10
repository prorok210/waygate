import { useCallback, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { CloudServerDTO, NodeBoundProviderDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { providersQueries } from '@/modules/providers';
import { nodesQueries } from '../api/nodes.queries';
import { buildBoundServerMap } from '../model/serverDiscovery';
import { useProviderServers } from './useProviderServers';
import { useProviderZones } from './useProviderZones';

export interface UseNodeProviderBindingsOptions {
  enabled: boolean;
  ipProviderId: string;
  dnsProviderId: string;
  excludeNodeId?: number;
  fallbackIpProvider?: NodeBoundProviderDTO | null;
  fallbackDnsProvider?: NodeBoundProviderDTO | null;
  autoLoadServers?: boolean;
  autoLoadZones?: boolean;
}

export function providerHasServerCapabilities(
  provider: ProviderDTO,
  descriptor?: ProviderDescriptorDTO,
): boolean {
  if (descriptor) {
    const caps = descriptor.capabilities;
    return Boolean(
      caps.can_discover_servers || caps.can_allocate_ip || caps.can_rotate_ip || caps.can_reboot_server,
    );
  }
  return provider.category === 'vm';
}

export function providerHasDnsCapabilities(
  provider: ProviderDTO,
  descriptor?: ProviderDescriptorDTO,
): boolean {
  if (descriptor) {
    return Boolean(descriptor.capabilities.can_manage_dns);
  }
  return provider.category === 'dns';
}

export function useNodeProviderBindings({
  enabled,
  ipProviderId,
  dnsProviderId,
  excludeNodeId,
  fallbackIpProvider,
  fallbackDnsProvider,
  autoLoadServers = true,
  autoLoadZones = true,
}: UseNodeProviderBindingsOptions) {
  const [serversRequestedForId, setServersRequestedForId] = useState<number | null>(null);
  const [zonesRequestedForId, setZonesRequestedForId] = useState<number | null>(null);

  const providersQuery = useQuery({ ...providersQueries.list(), enabled });
  const catalogQuery = useQuery({ ...providersQueries.catalog(), enabled });
  const nodesQuery = useQuery({ ...nodesQueries.list(), enabled });

  const allProviders = useMemo<ProviderDTO[]>(() => providersQuery.data?.items ?? [], [providersQuery.data]);
  const descriptorByKind = useMemo(() => {
    const map = new Map<string, ProviderDescriptorDTO>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind, d);
    }
    return map;
  }, [catalogQuery.data]);

  const vmProviders = useMemo<ProviderDTO[]>(
    () => allProviders.filter((p) => providerHasServerCapabilities(p, descriptorByKind.get(p.kind))),
    [allProviders, descriptorByKind],
  );
  const dnsProviders = useMemo<ProviderDTO[]>(
    () => allProviders.filter((p) => providerHasDnsCapabilities(p, descriptorByKind.get(p.kind))),
    [allProviders, descriptorByKind],
  );

  const selectedIpProvider = useMemo(
    () => allProviders.find((p) => String(p.id) === ipProviderId),
    [allProviders, ipProviderId],
  );
  const selectedDnsProvider = useMemo(
    () => allProviders.find((p) => String(p.id) === dnsProviderId),
    [allProviders, dnsProviderId],
  );

  const selectedIpDescriptor = selectedIpProvider
    ? descriptorByKind.get(selectedIpProvider.kind)
    : fallbackIpProvider
      ? descriptorByKind.get(fallbackIpProvider.kind)
      : undefined;
  const selectedDnsDescriptor = selectedDnsProvider
    ? descriptorByKind.get(selectedDnsProvider.kind)
    : fallbackDnsProvider
      ? descriptorByKind.get(fallbackDnsProvider.kind)
      : undefined;

  const canDiscoverServers = Boolean(
    enabled &&
    (selectedIpDescriptor?.capabilities.can_discover_servers ||
      selectedDnsDescriptor?.capabilities.can_discover_servers),
  );
  const canManageDns = Boolean(
    enabled &&
    (selectedDnsDescriptor?.capabilities.can_manage_dns || selectedIpDescriptor?.capabilities.can_manage_dns),
  );

  const serverDiscoveryProvider = selectedIpDescriptor?.capabilities.can_discover_servers
    ? selectedIpProvider
    : selectedDnsDescriptor?.capabilities.can_discover_servers
      ? selectedDnsProvider
      : undefined;

  const serversRequested =
    autoLoadServers ||
    (serverDiscoveryProvider !== undefined && serversRequestedForId === serverDiscoveryProvider.id);

  const providerServers = useProviderServers(
    serverDiscoveryProvider?.id,
    canDiscoverServers && serversRequested,
  );
  const requestLoadServers = useCallback(() => {
    if (serverDiscoveryProvider?.id) {
      setServersRequestedForId(serverDiscoveryProvider.id);
    }
  }, [serverDiscoveryProvider?.id]);

  const loadServers = useCallback(async (): Promise<CloudServerDTO[] | null> => {
    if (!serverDiscoveryProvider?.id) return null;
    setServersRequestedForId(serverDiscoveryProvider.id);
    try {
      return await providerServers.load();
    } catch {
      return null;
    }
  }, [providerServers, serverDiscoveryProvider?.id]);

  const refreshServers = useCallback(() => {
    if (!serverDiscoveryProvider?.id) return;
    if (!serversRequested) {
      setServersRequestedForId(serverDiscoveryProvider.id);
      return;
    }
    providerServers.refresh();
  }, [providerServers, serverDiscoveryProvider?.id, serversRequested]);

  const boundServers = useMemo(
    () =>
      buildBoundServerMap(
        nodesQuery.data?.items ?? [],
        serverDiscoveryProvider?.id,
        excludeNodeId,
        providerServers.servers,
      ),
    [excludeNodeId, nodesQuery.data?.items, providerServers.servers, serverDiscoveryProvider?.id],
  );

  const dnsCapableBoundProvider = selectedDnsDescriptor?.capabilities.can_manage_dns
    ? selectedDnsProvider
    : selectedIpDescriptor?.capabilities.can_manage_dns
      ? selectedIpProvider
      : selectedDnsProvider;
  const dnsCapableBoundDescriptor = selectedDnsDescriptor?.capabilities.can_manage_dns
    ? selectedDnsDescriptor
    : selectedIpDescriptor?.capabilities.can_manage_dns
      ? selectedIpDescriptor
      : selectedDnsDescriptor;

  const zonesRequested =
    autoLoadZones ||
    (dnsCapableBoundProvider !== undefined && zonesRequestedForId === dnsCapableBoundProvider.id);

  const dnsZones = useProviderZones(
    dnsCapableBoundProvider,
    enabled && Boolean(dnsCapableBoundProvider) && zonesRequested,
    dnsCapableBoundDescriptor,
  );

  const requestLoadZones = useCallback(() => {
    if (dnsCapableBoundProvider?.id) {
      setZonesRequestedForId(dnsCapableBoundProvider.id);
    }
  }, [dnsCapableBoundProvider?.id]);

  const refreshZones = useCallback(() => {
    if (!dnsCapableBoundProvider?.id) return;
    if (!zonesRequested) {
      setZonesRequestedForId(dnsCapableBoundProvider.id);
      return;
    }
    dnsZones.refresh();
  }, [dnsCapableBoundProvider?.id, dnsZones, zonesRequested]);

  const capableDnsProviders = useMemo(
    () => dnsProviders.filter((p) => descriptorByKind.get(p.kind)?.capabilities.can_manage_dns !== false),
    [dnsProviders, descriptorByKind],
  );

  return {
    allProviders,
    descriptorByKind,
    vmProviders,
    dnsProviders,
    capableDnsProviders,
    selectedIpProvider,
    selectedDnsProvider,
    selectedIpDescriptor,
    selectedDnsDescriptor,
    canDiscoverServers,
    canManageDns,
    serversRequested,
    requestLoadServers,
    loadServers,
    providerServers: {
      ...providerServers,
      refresh: refreshServers,
    },
    boundServers,
    zonesRequested,
    requestLoadZones,
    dnsZones: {
      ...dnsZones,
      refresh: refreshZones,
    },
  };
}
