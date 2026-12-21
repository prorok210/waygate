import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  CloudServerDTO,
  IPCheckDTO,
  IPRotationDTO,
  NodeDNSSyncResponse,
  NodeDetailDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { findActiveRotation, ipApi, ipKeys, ipQueries, summarizeClusterIPStatus } from '@/modules/ip';
import { providersKeys } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { resolveEffectiveDnsZoneId } from '../model/dnsConfig';
import { validateProviderMetaEntry } from '../model/nodeValidation';
import { applyCloudServerToMeta, clearCloudServerFromMeta } from '../model/serverDiscovery';
import { formatDnsSyncErrorMessage, formatDnsSyncSuccessDescription } from './dnsSyncMessages';
import { useNodeCloudProviderInfo } from './useNodeCloudProviderInfo';
import { useNodeDnsSync } from './useNodeDnsSync';
import { useNodeProviderBindings } from './useNodeProviderBindings';

export interface UseNodeIPAndProvidersOptions {
  initialRotationId?: number;
  initialChangeIpOpen?: boolean;
  onClearChangeIpAction?: () => void;
}

export function useNodeIPAndProviders(detail: NodeDetailDTO, options: UseNodeIPAndProvidersOptions = {}) {
  const { initialRotationId, initialChangeIpOpen = false, onClearChangeIpAction } = options;
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const { node } = detail;

  const [ipProviderId, setIpProviderId] = useState<string>(
    node.ip_provider_id !== null ? String(node.ip_provider_id) : '',
  );
  const [dnsProviderId, setDnsProviderId] = useState<string>(
    node.dns_provider_id !== null ? String(node.dns_provider_id) : '',
  );
  const [ipMeta, setIpMeta] = useState<Record<string, string>>(node.ip_provider_meta ?? {});
  const [dnsMeta, setDnsMeta] = useState<Record<string, string>>(node.dns_provider_meta ?? {});
  const [bindingError, setBindingError] = useState<string | null>(null);
  const [editingProviders, setEditingProviders] = useState<boolean>(false);

  const resetBindingsDraft = () => {
    setIpProviderId(node.ip_provider_id !== null ? String(node.ip_provider_id) : '');
    setDnsProviderId(node.dns_provider_id !== null ? String(node.dns_provider_id) : '');
    setIpMeta(node.ip_provider_meta ?? {});
    setDnsMeta(node.dns_provider_meta ?? {});
    setBindingError(null);
    dnsSync.setSyncDnsOnSave(false);
  };

  const startEditingProviders = () => {
    resetBindingsDraft();
    setEditingProviders(true);
  };

  const cancelEditingProviders = () => {
    resetBindingsDraft();
    setEditingProviders(false);
  };

  const [changeIpOpen, setChangeIpOpen] = useState<boolean>(initialChangeIpOpen);
  const [prevInitialChangeIpOpen, setPrevInitialChangeIpOpen] = useState<boolean>(initialChangeIpOpen);
  if (initialChangeIpOpen !== prevInitialChangeIpOpen) {
    setPrevInitialChangeIpOpen(initialChangeIpOpen);
    if (initialChangeIpOpen) {
      setChangeIpOpen(true);
    }
  }

  const [userSelectedRotationId, setUserSelectedRotationId] = useState<number | null>(
    initialRotationId ?? null,
  );
  const [prevInitialRotationId, setPrevInitialRotationId] = useState<number | undefined>(initialRotationId);
  if (initialRotationId !== prevInitialRotationId) {
    setPrevInitialRotationId(initialRotationId);
    if (initialRotationId !== undefined) {
      setUserSelectedRotationId(initialRotationId);
    }
  }

  const bindings = useNodeProviderBindings({
    enabled: true,
    ipProviderId,
    dnsProviderId,
    excludeNodeId: node.id,
    fallbackIpProvider: detail.ip_provider,
    fallbackDnsProvider: detail.dns_provider,
    autoLoadServers: false,
    autoLoadZones: false,
  });

  const checksQuery = useQuery(ipQueries.checks({ node_id: node.id, limit: 50 }));
  const rotationsQuery = useQuery(ipQueries.rotations({ node_id: node.id, limit: 50 }));

  const checks: IPCheckDTO[] = useMemo(() => {
    const fetched = checksQuery.data?.items;
    if (fetched && fetched.length > 0) {
      return fetched;
    }
    return detail.latest_ip_checks;
  }, [checksQuery.data, detail.latest_ip_checks]);

  const rotations: IPRotationDTO[] = useMemo(() => rotationsQuery.data?.items ?? [], [rotationsQuery.data]);
  const activeRotation = useMemo(() => findActiveRotation(rotations), [rotations]);

  const ipStatusSummary = useMemo(() => summarizeClusterIPStatus(checks, rotations), [checks, rotations]);
  const nodeSummary = ipStatusSummary.nodeSummaryById.get(node.id);
  const latestIpv4Check = nodeSummary?.latestChecks.find((c) => c.family === 'ipv4') ?? null;
  const latestIpv6Check = nodeSummary?.latestChecks.find((c) => c.family === 'ipv6') ?? null;

  const selectedHistoryRotation = useMemo(() => {
    if (userSelectedRotationId === null) return null;
    const match = rotations.find((r) => r.id === userSelectedRotationId) ?? null;
    if (!match || (activeRotation && match.id === activeRotation.id)) {
      return null;
    }
    return match;
  }, [rotations, userSelectedRotationId, activeRotation]);

  const handleIPStateMutated = () => {
    void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
    void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
    void queryClient.invalidateQueries({ queryKey: nodesKeys.providerInfo(node.id) });
    void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
  };

  const handlePlanned = (created: IPRotationDTO) => {
    setUserSelectedRotationId(created.id);
    handleIPStateMutated();
  };

  const handleQuickRotated = () => {
    handleIPStateMutated();
  };

  const handleChangeIpOpenChange = (next: boolean) => {
    setChangeIpOpen(next);
    if (!next) {
      onClearChangeIpAction?.();
    }
  };

  const cloudInfo = useNodeCloudProviderInfo(detail);

  const fillMissingIpsMutation = useMutation({
    mutationFn: (ips: { public_ipv4?: string; public_ipv6?: string }) => nodesApi.patch(node.id, ips),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.providerInfo(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.list() });
      toast({
        severity: 'success',
        title: t('nodes.cloudStatus.syncSuccessTitle'),
        description: t('nodes.cloudStatus.syncSuccessDesc', { name: node.name }),
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('nodes.cloudStatus.errorPrefix'),
        description:
          err instanceof ApiError
            ? `${err.code}: ${err.error}`
            : err instanceof Error
              ? err.message
              : String(err),
      });
    },
  });

  const runCheckMutation = useMutation({
    mutationFn: () => ipApi.runChecks({ node_id: node.id }),
    onSuccess: (res) => {
      handleIPStateMutated();
      const failedCount = res.items.filter((item) => !item.ok).length;
      if (res.items.length === 0) {
        toast({
          severity: 'info',
          title: t('nodes.ipTab.checkCompleted'),
          description: t('ip.toasts.checksZeroDesc'),
        });
      } else if (failedCount > 0) {
        toast({
          severity: 'warning',
          title: t('nodes.ipTab.checkCompleted'),
          description: t('ip.toasts.checksFailedDesc', { failed: failedCount }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.ipTab.checkCompleted'),
          description: t('ip.toasts.checksAllOkDesc'),
        });
      }
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('nodes.ipTab.checkFailed'),
        description: err instanceof Error ? err.message : t('nodes.ipTab.checkFailedFallback'),
      });
    },
  });

  const dnsSync = useNodeDnsSync({
    node,
    editingProviders,
    canManageDns: Boolean(
      editingProviders ? bindings.canManageDns : detail.dns_provider?.capabilities.can_manage_dns,
    ),
    dnsMeta,
  });

  const saveBindingsMutation = useMutation({
    mutationFn: async () => {
      const cleanMeta = (raw: Record<string, string>) => {
        const out: Record<string, string> = {};
        for (const [k, v] of Object.entries(raw)) {
          const tk = k.trim();
          const tv = v.trim();
          if (tk && tv) out[tk] = tv;
        }
        return out;
      };
      const cleanedIpMeta = ipProviderId ? cleanMeta(ipMeta) : {};
      const cleanedDnsMeta = dnsProviderId ? cleanMeta(dnsMeta) : {};
      if (dnsProviderId && bindings.dnsZones.supported && !cleanedDnsMeta.zone_id) {
        const resolvedZoneId = resolveEffectiveDnsZoneId({
          metaZoneId: cleanedDnsMeta.zone_id,
          providerDefaultZoneId: bindings.selectedDnsProvider?.public_config?.zone_id,
          publicDomain: node.public_domain,
          zones: bindings.dnsZones.zones,
        });
        if (resolvedZoneId) {
          cleanedDnsMeta.zone_id = resolvedZoneId;
        }
      }
      for (const [k, v] of Object.entries(cleanedIpMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      for (const [k, v] of Object.entries(cleanedDnsMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      const updatedNode = await nodesApi.patch(node.id, {
        ip_provider_id: ipProviderId ? Number.parseInt(ipProviderId, 10) : null,
        dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
        ip_provider_meta: cleanedIpMeta,
        dns_provider_meta: cleanedDnsMeta,
      });
      const shouldSyncDns =
        dnsSync.syncDnsOnSave &&
        Boolean(dnsProviderId) &&
        bindings.canManageDns &&
        dnsSync.syncDnsPreview.preview.ready;
      if (!shouldSyncDns) {
        return {
          updatedNode,
          dnsSyncRes: null as NodeDNSSyncResponse | null,
          dnsSyncErr: null as string | null,
        };
      }
      try {
        const dnsSyncRes = await nodesApi.syncDns(updatedNode.id);
        return { updatedNode, dnsSyncRes, dnsSyncErr: null };
      } catch (err) {
        return { updatedNode, dnsSyncRes: null, dnsSyncErr: formatDnsSyncErrorMessage(err, t) };
      }
    },
    onSuccess: ({ updatedNode, dnsSyncRes, dnsSyncErr }) => {
      setBindingError(null);
      setEditingProviders(false);
      dnsSync.setSyncDnsOnSave(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      if (updatedNode.ip_provider_id !== null) {
        void queryClient.invalidateQueries({ queryKey: nodesKeys.providerInfo(node.id) });
      } else {
        queryClient.removeQueries({ queryKey: nodesKeys.providerInfo(node.id) });
      }
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: providersKeys.serversAll() });
      if (dnsSyncRes) {
        dnsSync.setLastError(null);
        dnsSync.setLastResult(dnsSyncRes);
        toast({
          severity: 'success',
          title: t('nodes.ipTab.bindingsUpdated'),
          description: formatDnsSyncSuccessDescription(dnsSyncRes, t),
        });
      } else if (dnsSyncErr) {
        dnsSync.setLastResult(null);
        dnsSync.setLastError(dnsSyncErr);
        toast({
          severity: 'warning',
          title: t('nodes.dnsSync.toastSavedWithSyncErrorTitle'),
          description: t('nodes.dnsSync.toastSavedWithSyncErrorDesc', {
            saved: t('nodes.ipTab.bindingsUpdated'),
            error: dnsSyncErr,
          }),
        });
      } else {
        toast({ severity: 'success', title: t('nodes.ipTab.bindingsUpdated') });
      }
    },
    onError: (err) => {
      const description =
        err instanceof ApiError
          ? err.error
          : err instanceof Error
            ? err.message
            : t('nodes.ipTab.bindingsSaveFailed');
      setBindingError(description);
      toast({
        severity: 'error',
        title: t('nodes.ipTab.bindingsSaveFailed'),
        description,
      });
    },
  });

  return {
    allProviders: bindings.allProviders,
    descriptorByKind: bindings.descriptorByKind,
    vmProviders: bindings.vmProviders,
    dnsProviders: bindings.dnsProviders,
    capableDnsProviders: bindings.capableDnsProviders,
    selectedIpProvider: bindings.selectedIpProvider,
    selectedDnsProvider: bindings.selectedDnsProvider,
    selectedIpDescriptor: bindings.selectedIpDescriptor,
    selectedDnsDescriptor: bindings.selectedDnsDescriptor,
    editingProviders,
    startEditingProviders,
    cancelEditingProviders,
    ipProviderId,
    setIpProviderId: (nextId: string) => {
      setIpProviderId(nextId);
      setIpMeta({});
    },
    dnsProviderId,
    setDnsProviderId: (nextId: string) => {
      setDnsProviderId(nextId);
      setDnsMeta({});
    },
    ipMeta,
    setIpMeta,
    dnsMeta,
    setDnsMeta,
    checks,
    rotations,
    activeRotation,
    selectedHistoryRotation,
    userSelectedRotationId,
    setUserSelectedRotationId,
    latestIpv4Check,
    latestIpv6Check,
    changeIpOpen,
    handleChangeIpOpenChange,
    handleIPStateMutated,
    handlePlanned,
    handleQuickRotated,
    bindingError,
    runCheckMutation,
    saveBindingsMutation,
    syncDnsMutation: dnsSync.syncDnsMutation,
    dnsSync: dnsSync.state,
    cloudInfo,
    dnsZones: {
      ...bindings.dnsZones,
      hasRequested: bindings.zonesRequested,
      requestLoad: bindings.requestLoadZones,
    },
    serverDiscovery: {
      supported: bindings.canDiscoverServers,
      hasRequested: bindings.serversRequested,
      selectedServerFallback: cloudInfo.data?.server ?? null,
      servers: bindings.providerServers.servers,
      boundServers: bindings.boundServers,
      isLoading: bindings.providerServers.isLoading,
      isFetching: bindings.providerServers.isFetching,
      error: bindings.providerServers.error,
      fillingIps: fillMissingIpsMutation.isPending,
      requestLoad: bindings.requestLoadServers,
      loadServers: bindings.loadServers,
      refresh: bindings.providerServers.refresh,
      onSelectServer: (srv: CloudServerDTO) => {
        setIpMeta((prev) => applyCloudServerToMeta(prev, srv));
      },
      onClearServer: () => {
        setIpMeta((prev) => clearCloudServerFromMeta(prev));
      },
      onFillNodeIps: (ips: { public_ipv4?: string; public_ipv6?: string }) => {
        fillMissingIpsMutation.mutate(ips);
      },
    },
  };
}
