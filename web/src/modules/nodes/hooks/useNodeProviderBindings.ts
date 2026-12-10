import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { CloudServerDTO, NodeBoundProviderDTO, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { providersQueries } from '@/modules/providers';
import { nodesQueries } from '../api/nodes.queries';
import { buildBoundServerMap } from '../model/serverDiscovery';
import type { BoundServerInfo } from '../model/serverDiscovery';
import { useProviderServers } from './useProviderServers';
import { useProviderZones } from './useProviderZones';

export interface LoadedProviderServersResult {
  servers: CloudServerDTO[];
  boundServers: ReadonlyMap<string, BoundServerInfo>;
}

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
  if (provider.category !== 'vm') {
    return false;
  }
  if (descriptor) {
    const caps = descriptor.capabilities;
    return Boolean(
      caps.can_discover_servers ||
      caps.can_allocate_ip ||
      caps.can_rotate_ip ||
      caps.can_reboot_server ||
      caps.requires_manual_ip,
    );
  }
  return true;
}

export function providerHasDnsCapabilities(
  provider: ProviderDTO,
  descriptor?: ProviderDescriptorDTO,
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

  const canDiscoverServers = Boolean(enabled && selectedIpDescriptor?.capabilities.can_discover_servers);
  const canManageDns = Boolean(enabled && selectedDnsDescriptor?.capabilities.can_manage_dns);

  const serverDiscoveryProvider = canDiscoverServers ? selectedIpProvider : undefined;
  const serverDiscoveryProviderId = serverDiscoveryProvider?.id ?? null;
  const activeServerProviderRef = useRef<number | null>(null);
  useEffect(() => {
    activeServerProviderRef.current = serverDiscoveryProviderId;
    return () => {
      activeServerProviderRef.current = null;
    };
  }, [serverDiscoveryProviderId]);

  const serversRequested =
    autoLoadServers ||
    (serverDiscoveryProviderId !== null && serversRequestedForId === serverDiscoveryProviderId);

  const providerServers = useProviderServers(
    serverDiscoveryProviderId,
    canDiscoverServers && serversRequested,
  );
  const requestLoadServers = useCallback(() => {
    if (serverDiscoveryProviderId !== null) {
      setServersRequestedForId(serverDiscoveryProviderId);
    }
  }, [serverDiscoveryProviderId]);

  const loadServers = useCallback(async (): Promise<LoadedProviderServersResult | null> => {
    if (serverDiscoveryProviderId === null) return null;
    const requestedId = serverDiscoveryProviderId;
    setServersRequestedForId(requestedId);
    try {
      const servers = await providerServers.load();
      if (activeServerProviderRef.current !== requestedId) {
        return null;
      }
      return {
        servers,
        boundServers: buildBoundServerMap(nodesQuery.data?.items ?? [], requestedId, excludeNodeId, servers),
      };
    } catch {
      return null;
    }
  }, [excludeNodeId, nodesQuery.data, providerServers, serverDiscoveryProviderId]);

  const refreshServers = useCallback(() => {
    if (serverDiscoveryProviderId === null) return;
    setServersRequestedForId(serverDiscoveryProviderId);
    providerServers.refresh();
  }, [providerServers, serverDiscoveryProviderId]);

  const boundServers = useMemo(
    () =>
      buildBoundServerMap(
        nodesQuery.data?.items ?? [],
        serverDiscoveryProviderId,
        excludeNodeId,
        providerServers.servers,
      ),
    [excludeNodeId, nodesQuery.data, providerServers.servers, serverDiscoveryProviderId],
  );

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
    vmProviders,
    dnsProviders,
    capableDnsProviders: dnsProviders,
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
