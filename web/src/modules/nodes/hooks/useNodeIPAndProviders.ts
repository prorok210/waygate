import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { CloudServerDTO, IPFamily, NodeDetailDTO, ProviderDescriptorDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ipApi } from '@/modules/ip';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { validateProviderMetaEntry } from '../model/nodeValidation';
import { applyCloudServerToMeta } from '../model/serverDiscovery';
import { useNodeCloudProviderInfo } from './useNodeCloudProviderInfo';
import { useProviderServers } from './useProviderServers';

export function useNodeIPAndProviders(detail: NodeDetailDTO) {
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

  const [rotateConfirmOpen, setRotateConfirmOpen] = useState(false);
  const [rotateFamily, setRotateFamily] = useState<IPFamily>('ipv4');
  const [bindingError, setBindingError] = useState<string | null>(null);

  const providersQuery = useQuery(providersQueries.list());
  const catalogQuery = useQuery(providersQueries.catalog());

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
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      toast({ severity: 'success', title: t('nodes.ipTab.checkCompleted') });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('nodes.ipTab.checkFailed'),
        description: err instanceof Error ? err.message : t('nodes.ipTab.checkFailedFallback'),
      });
    },
  });

  const rotateIpMutation = useMutation({
    mutationFn: (family: IPFamily) => nodesApi.rotateIp(node.id, { family }),
    onSuccess: (res) => {
      setRotateConfirmOpen(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({
        severity: res.reconciled ? 'success' : 'warning',
        title: t('nodes.ipTab.ipRotatedTitle', { family: res.family.toUpperCase() }),
        description: `${res.old_ip} -> ${res.new_ip}${res.reconcile_error ? ` · Reconcile warning: ${res.reconcile_error}` : ''}`,
      });
    },
    onError: (err) => {
      setRotateConfirmOpen(false);
      toast({
        severity: 'error',
        title: t('nodes.ipTab.rotateFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.ipTab.rotateFailedFallback'),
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
    rotateConfirmOpen,
    setRotateConfirmOpen,
    rotateFamily,
    setRotateFamily,
    bindingError,
    runCheckMutation,
    rotateIpMutation,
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
