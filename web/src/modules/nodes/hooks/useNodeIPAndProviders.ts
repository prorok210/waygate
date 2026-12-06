import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  CloudServerDTO,
  IPCheckDTO,
  IPRotationDTO,
  NodeDetailDTO,
  ProviderDescriptorDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { findActiveRotation, ipApi, ipKeys, ipQueries, summarizeClusterIPStatus } from '@/modules/ip';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { validateProviderMetaEntry } from '../model/nodeValidation';
import { applyCloudServerToMeta } from '../model/serverDiscovery';
import { useNodeCloudProviderInfo } from './useNodeCloudProviderInfo';
import { useProviderServers } from './useProviderServers';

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

  const providersQuery = useQuery(providersQueries.list());
  const catalogQuery = useQuery(providersQueries.catalog());
  const checksQuery = useQuery(ipQueries.checks({ node_id: node.id, limit: 50 }));
  const rotationsQuery = useQuery(ipQueries.rotations({ node_id: node.id, limit: 50 }));

  const vmProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'dns'),
    [providersQuery.data],
  );
  const descriptorByKind = useMemo(() => {
    const map = new Map<string, ProviderDescriptorDTO>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind, d);
    }
    return map;
  }, [catalogQuery.data]);
  const capableDnsProviders = useMemo(
    () => dnsProviders.filter((p) => descriptorByKind.get(p.kind)?.capabilities.can_manage_dns !== false),
    [dnsProviders, descriptorByKind],
  );

  const selectedIpProvider = useMemo(
    () => vmProviders.find((p) => String(p.id) === ipProviderId),
    [vmProviders, ipProviderId],
  );
  const selectedDnsProvider = useMemo(
    () => dnsProviders.find((p) => String(p.id) === dnsProviderId),
    [dnsProviders, dnsProviderId],
  );
  const selectedIpDescriptor = selectedIpProvider
    ? descriptorByKind.get(selectedIpProvider.kind)
    : detail.ip_provider
      ? descriptorByKind.get(detail.ip_provider.kind)
      : undefined;
  const selectedDnsDescriptor = selectedDnsProvider
    ? descriptorByKind.get(selectedDnsProvider.kind)
    : detail.dns_provider
      ? descriptorByKind.get(detail.dns_provider.kind)
      : undefined;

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

  const [pickerOpen, setPickerOpen] = useState(false);
  const canDiscoverServers = Boolean(selectedIpDescriptor?.capabilities.can_discover_servers);
  const providerServers = useProviderServers(selectedIpProvider?.id, canDiscoverServers && pickerOpen);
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

  const saveBindingsMutation = useMutation({
    mutationFn: () => {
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
      for (const [k, v] of Object.entries(cleanedIpMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      for (const [k, v] of Object.entries(cleanedDnsMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      return nodesApi.patch(node.id, {
        ip_provider_id: ipProviderId ? Number.parseInt(ipProviderId, 10) : null,
        dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
        ip_provider_meta: cleanedIpMeta,
        dns_provider_meta: cleanedDnsMeta,
      });
    },
    onSuccess: () => {
      setBindingError(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.providerInfo(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({ severity: 'success', title: t('nodes.ipTab.bindingsUpdated') });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setBindingError(`${err.code}: ${err.error}`);
      } else {
        setBindingError(err instanceof Error ? err.message : t('nodes.ipTab.bindingsSaveFailed'));
      }
    },
  });

  return {
    vmProviders,
    dnsProviders,
    capableDnsProviders,
    selectedIpProvider,
    selectedDnsProvider,
    selectedIpDescriptor,
    selectedDnsDescriptor,
    ipProviderId,
    setIpProviderId: (nextId: string) => {
      setIpProviderId(nextId);
      setPickerOpen(false);
      if (!nextId) setIpMeta({});
    },
    dnsProviderId,
    setDnsProviderId: (nextId: string) => {
      setDnsProviderId(nextId);
      if (!nextId) setDnsMeta({});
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
    cloudInfo,
    serverDiscovery: {
      supported: canDiscoverServers,
      expanded: pickerOpen,
      servers: providerServers.servers,
      isLoading: providerServers.isLoading,
      isFetching: providerServers.isFetching,
      error: providerServers.error,
      fillingIps: fillMissingIpsMutation.isPending,
      onExpand: () => setPickerOpen(true),
      refresh: providerServers.refresh,
      onSelectServer: (srv: CloudServerDTO) => {
        setIpMeta((prev) => applyCloudServerToMeta(prev, srv));
      },
      onFillNodeIps: (ips: { public_ipv4?: string; public_ipv6?: string }) => {
        fillMissingIpsMutation.mutate(ips);
      },
    },
  };
}
