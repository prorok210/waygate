import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { IPFamily, NodeDetailDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ipApi } from '@/modules/ip';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { validateProviderMetaEntry } from '../model/nodeValidation';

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
  const [rebootConfirmOpen, setRebootConfirmOpen] = useState(false);
  const [bindingError, setBindingError] = useState<string | null>(null);

  const providersQuery = useQuery(providersQueries.list());

  const vmProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'dns'),
    [providersQuery.data],
  );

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

  const rebootMutation = useMutation({
    mutationFn: () => nodesApi.reboot(node.id),
    onSuccess: (res) => {
      setRebootConfirmOpen(false);
      toast({
        severity: 'success',
        title: t('nodes.toasts.rebootTriggeredTitle'),
        description: t('nodes.toasts.rebootTriggeredDescription', {
          serverId: res.server_id,
          status: res.status ?? 'accepted',
        }),
      });
    },
    onError: (err) => {
      setRebootConfirmOpen(false);
      toast({
        severity: 'error',
        title: t('nodes.toasts.rebootFailedTitle'),
        description: err instanceof Error ? err.message : t('nodes.toasts.rebootFailedFallback'),
      });
    },
  });

  const saveBindingsMutation = useMutation({
    mutationFn: () => {
      for (const [k, v] of Object.entries(ipMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      for (const [k, v] of Object.entries(dnsMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      return nodesApi.patch(node.id, {
        ip_provider_id: ipProviderId ? Number.parseInt(ipProviderId, 10) : null,
        dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
        ip_provider_meta: ipMeta,
        dns_provider_meta: dnsMeta,
      });
    },
    onSuccess: () => {
      setBindingError(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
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
    ipProviderId,
    setIpProviderId,
    dnsProviderId,
    setDnsProviderId,
    ipMeta,
    setIpMeta,
    dnsMeta,
    setDnsMeta,
    rotateConfirmOpen,
    setRotateConfirmOpen,
    rotateFamily,
    setRotateFamily,
    rebootConfirmOpen,
    setRebootConfirmOpen,
    bindingError,
    runCheckMutation,
    rotateIpMutation,
    rebootMutation,
    saveBindingsMutation,
  };
}
