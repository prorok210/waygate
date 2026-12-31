import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { ipApi, ipKeys, ipQueries, summarizeClusterIPStatus } from '@/modules/ip';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { resolveEffectiveDnsZoneId } from '../model/dnsConfig';
import { validateProviderMetaEntry } from '../model/nodeValidation';
import {
  formatDnsSyncSuccessDescription,
  resolveDnsSyncPreviewForForm,
  runPostSaveDnsSync,
} from './dnsSyncMessages';
import { useNodeDnsSync } from './useNodeDnsSync';
import { useNodeProviderBindings } from './useNodeProviderBindings';

export interface UseNodeIPAndProvidersOptions {
  fetchHistory?: boolean;
}

export function useNodeIPAndProviders(
  detail: Schemas['NodeDetailDTO'],
  options: UseNodeIPAndProvidersOptions = {},
) {
  const { fetchHistory = true } = options;
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const { node } = detail;

  const [dnsProviderId, setDnsProviderId] = useState<string>(
    node.dns_provider_id !== null ? String(node.dns_provider_id) : '',
  );
  const [dnsMeta, setDnsMeta] = useState<Record<string, string>>(node.dns_provider_meta ?? {});
  const [bindingError, setBindingError] = useState<string | null>(null);
  const [editingProviders, setEditingProviders] = useState<boolean>(false);

  const bindings = useNodeProviderBindings({
    enabled: true,
    dnsProviderId,
    fallbackDnsProvider: detail.dns_provider,
    autoLoadZones: false,
  });

  const dnsSync = useNodeDnsSync({
    node,
    editingProviders,
    canManageDns: Boolean(
      editingProviders ? bindings.canManageDns : detail.dns_provider?.capabilities.can_manage_dns,
    ),
    dnsMeta,
  });

  const resetBindingsDraft = () => {
    setDnsProviderId(node.dns_provider_id !== null ? String(node.dns_provider_id) : '');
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

  const checksQuery = useQuery({
    ...ipQueries.checks({ node_id: node.id, limit: 50 }),
    enabled: fetchHistory,
  });

  const checks: Schemas['IPCheckDTO'][] = useMemo(() => {
    const fetched = checksQuery.data?.items;
    if (fetched && fetched.length > 0) {
      return fetched;
    }
    return detail.latest_ip_checks;
  }, [checksQuery.data, detail.latest_ip_checks]);

  const ipStatusSummary = useMemo(() => summarizeClusterIPStatus(checks), [checks]);
  const nodeSummary = ipStatusSummary.nodeSummaryById.get(node.id);
  const latestIpv4Check = nodeSummary?.latestChecks.find((c) => c.family === 'ipv4') ?? null;
  const latestIpv6Check = nodeSummary?.latestChecks.find((c) => c.family === 'ipv6') ?? null;

  const handleIPStateMutated = () => {
    void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
    void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
    void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
    void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
  };

  const canSyncDnsAfterApply = Boolean(detail.dns_provider?.capabilities.can_manage_dns);
  const postApplyDnsPreview = useMemo(() => {
    const nextIpv4 = node.ipv4_drift && node.detected_ipv4 ? node.detected_ipv4 : node.public_ipv4;
    const nextIpv6 = node.ipv6_drift && node.detected_ipv6 ? node.detected_ipv6 : node.public_ipv6;
    return resolveDnsSyncPreviewForForm({
      canManageDns: canSyncDnsAfterApply,
      publicDomain: node.public_domain,
      publicIpv4: nextIpv4,
      publicIpv6: nextIpv6,
      publishIpv6: node.publish_ipv6,
      dnsMeta: node.dns_provider_meta,
      t,
    });
  }, [
    canSyncDnsAfterApply,
    node.detected_ipv4,
    node.detected_ipv6,
    node.dns_provider_meta,
    node.ipv4_drift,
    node.ipv6_drift,
    node.public_domain,
    node.public_ipv4,
    node.public_ipv6,
    node.publish_ipv6,
    t,
  ]);

  const applyDetectedIpMutation = useMutation({
    mutationFn: async (syncDnsAfter: boolean) => {
      const patch: Schemas['PatchNodeRequest'] = {};
      if (node.ipv4_drift && node.detected_ipv4) {
        patch.public_ipv4 = node.detected_ipv4;
      }
      if (node.ipv6_drift && node.detected_ipv6) {
        patch.public_ipv6 = node.detected_ipv6;
      }
      if (patch.public_ipv4 === undefined && patch.public_ipv6 === undefined) {
        return { updatedNode: node, dnsSyncRes: null, dnsSyncErr: null };
      }
      const updatedNode = await nodesApi.patch(node.id, patch);
      const shouldSyncDns = syncDnsAfter && canSyncDnsAfterApply && postApplyDnsPreview.preview.ready;
      const { dnsSyncRes, dnsSyncErr } = await runPostSaveDnsSync({
        nodeId: updatedNode.id,
        shouldSync: shouldSyncDns,
        t,
      });
      return { updatedNode, dnsSyncRes, dnsSyncErr };
    },
    onSuccess: ({ updatedNode, dnsSyncRes, dnsSyncErr }) => {
      handleIPStateMutated();
      if (dnsSyncRes) {
        dnsSync.setLastError(null);
        dnsSync.setLastResult(dnsSyncRes);
        toast({
          severity: 'success',
          title: t('nodes.ipTab.applyDetectedIpSuccessTitle'),
          description: formatDnsSyncSuccessDescription(dnsSyncRes, t),
        });
      } else if (dnsSyncErr) {
        dnsSync.setLastResult(null);
        dnsSync.setLastError(dnsSyncErr);
        toast({
          severity: 'warning',
          title: t('nodes.dnsSync.toastSavedWithSyncErrorTitle'),
          description: t('nodes.dnsSync.toastSavedWithSyncErrorDesc', {
            saved: t('nodes.ipTab.applyDetectedIpSuccessTitle'),
            error: dnsSyncErr,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.ipTab.applyDetectedIpSuccessTitle'),
          description: t('nodes.ipTab.applyDetectedIpSuccessDesc', { name: updatedNode.name }),
        });
      }
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('nodes.ipTab.applyDetectedIpFailedTitle'),
        description:
          err instanceof ApiError
            ? `${err.code}: ${err.error}`
            : err instanceof Error
              ? err.message
              : t('nodes.ipTab.applyDetectedIpFailedFallback'),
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
      for (const [k, v] of Object.entries(cleanedDnsMeta)) {
        const err = validateProviderMetaEntry(k, v);
        if (err) throw new Error(err);
      }
      const updatedNode = await nodesApi.patch(node.id, {
        dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
        dns_provider_meta: cleanedDnsMeta,
      });
      const shouldSyncDns =
        dnsSync.syncDnsOnSave &&
        Boolean(dnsProviderId) &&
        bindings.canManageDns &&
        dnsSync.syncDnsPreview.preview.ready;
      const { dnsSyncRes, dnsSyncErr } = await runPostSaveDnsSync({
        nodeId: updatedNode.id,
        shouldSync: shouldSyncDns,
        t,
      });
      return { updatedNode, dnsSyncRes, dnsSyncErr };
    },
    onSuccess: ({ dnsSyncRes, dnsSyncErr }) => {
      setBindingError(null);
      setEditingProviders(false);
      dnsSync.setSyncDnsOnSave(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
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
    dnsProviders: bindings.dnsProviders,
    capableDnsProviders: bindings.capableDnsProviders,
    selectedDnsProvider: bindings.selectedDnsProvider,
    selectedDnsDescriptor: bindings.selectedDnsDescriptor,
    editingProviders,
    startEditingProviders,
    cancelEditingProviders,
    dnsProviderId,
    setDnsProviderId: (nextId: string) => {
      setDnsProviderId(nextId);
      setDnsMeta({});
    },
    dnsMeta,
    setDnsMeta,
    checks,
    checksLoading: checksQuery.isPending && !checksQuery.data && !Array.isArray(detail.latest_ip_checks),
    latestIpv4Check,
    latestIpv6Check,
    handleIPStateMutated,
    bindingError,
    applyDetectedIpMutation,
    canSyncDnsAfterApply,
    postApplyDnsReady: postApplyDnsPreview.preview.ready,
    postApplyDnsDisabledReason: postApplyDnsPreview.disabledReason,
    runCheckMutation,
    saveBindingsMutation,
    syncDnsMutation: dnsSync.syncDnsMutation,
    dnsSync: dnsSync.state,
    dnsZones: {
      ...bindings.dnsZones,
      hasRequested: bindings.zonesRequested,
      requestLoad: bindings.requestLoadZones,
    },
  };
}
