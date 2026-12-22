import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { stableJson } from '@/common/stableJson';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { resolveEffectiveDnsZoneId } from '../model/dnsConfig';
import {
  isReverseTunnelNode,
  validateAgentAddr,
  validateProviderMetaEntry,
  validateSafeName,
} from '../model/nodeValidation';
import { resolveDnsSyncPreviewForForm, runPostSaveDnsSync } from './dnsSyncMessages';
import { useNodeProviderBindings } from './useNodeProviderBindings';

export interface UseNodeTopologyFormOptions {
  onSaved?: () => void;
}

function cleanMeta(raw: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    const tk = k.trim();
    const tv = v.trim();
    if (tk && tv) out[tk] = tv;
  }
  return out;
}

export function useNodeTopologyForm(node: Schemas['NodeDTO'], options: UseNodeTopologyFormOptions = {}) {
  const { onSaved } = options;
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const isReverse = isReverseTunnelNode(node);

  const initialDnsProviderId = node.dns_provider_id !== null ? String(node.dns_provider_id) : '';
  const initialDnsMeta = node.dns_provider_meta ?? {};

  const [name, setName] = useState(node.name);
  const [hostLabelBase, setHostLabelBase] = useState(node.host_label_base);
  const [enabled, setEnabled] = useState(node.enabled);
  const [agentAddr, setAgentAddr] = useState(node.agent_addr);
  const [wgIp, setWgIp] = useState(node.wg_ip);
  const [publicIpv4, setPublicIpv4] = useState(node.public_ipv4);
  const [publicIpv6, setPublicIpv6] = useState(node.public_ipv6);
  const [publishIpv6, setPublishIpv6] = useState(node.publish_ipv6);
  const [publicDomain, setPublicDomain] = useState(node.public_domain);
  const [dnsProviderId, setDnsProviderId] = useState(initialDnsProviderId);
  const [dnsProviderMeta, setDnsProviderMeta] = useState<Record<string, string>>(initialDnsMeta);
  const [syncDnsOnSave, setSyncDnsOnSave] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const bindings = useNodeProviderBindings({
    enabled: true,
    dnsProviderId,
    autoLoadZones: true,
  });

  const isDnsLockedByProvider = Boolean(bindings.canManageDns);
  const syncDnsPreview = resolveDnsSyncPreviewForForm({
    canManageDns: isDnsLockedByProvider,
    publicDomain: publicDomain.trim(),
    publicIpv4: publicIpv4.trim(),
    publicIpv6: publicIpv6.trim(),
    publishIpv6,
    dnsMeta: dnsProviderMeta,
    t,
  });

  const providersDirty =
    dnsProviderId !== initialDnsProviderId ||
    stableJson(cleanMeta(dnsProviderMeta)) !== stableJson(cleanMeta(initialDnsMeta));

  const isDirty =
    name !== node.name ||
    hostLabelBase !== node.host_label_base ||
    enabled !== node.enabled ||
    agentAddr !== node.agent_addr ||
    wgIp !== node.wg_ip ||
    publicIpv4 !== node.public_ipv4 ||
    publicIpv6 !== node.public_ipv6 ||
    publishIpv6 !== node.publish_ipv6 ||
    publicDomain !== node.public_domain ||
    providersDirty;

  const patchMutation = useMutation({
    mutationFn: async () => {
      const trimmedAgentAddr = agentAddr.trim();
      const cleanedDnsMeta = dnsProviderId ? cleanMeta(dnsProviderMeta) : {};

      if (dnsProviderId && bindings.dnsZones.supported && !cleanedDnsMeta.zone_id) {
        const resolvedZoneId = resolveEffectiveDnsZoneId({
          metaZoneId: cleanedDnsMeta.zone_id,
          providerDefaultZoneId: bindings.selectedDnsProvider?.public_config?.zone_id,
          publicDomain: publicDomain.trim(),
          zones: bindings.dnsZones.zones,
        });
        if (resolvedZoneId) {
          cleanedDnsMeta.zone_id = resolvedZoneId;
        }
      }

      const patch: Schemas['PatchNodeRequest'] = {
        name: name.trim(),
        host_label_base: hostLabelBase.trim(),
        enabled,
        ...(isReverse && trimmedAgentAddr === '' ? {} : { agent_addr: trimmedAgentAddr }),
        wg_ip: wgIp.trim(),
        public_ipv4: publicIpv4.trim(),
        public_ipv6: publicIpv6.trim(),
        publish_ipv6: publishIpv6,
        public_domain: publicDomain.trim(),
        ...(providersDirty
          ? {
              dns_provider_id: dnsProviderId ? Number.parseInt(dnsProviderId, 10) : null,
              dns_provider_meta: cleanedDnsMeta,
            }
          : {}),
      };
      const updated = await nodesApi.patch(node.id, patch);
      const shouldSyncDns =
        syncDnsOnSave && Boolean(dnsProviderId) && isDnsLockedByProvider && syncDnsPreview.preview.ready;
      const { dnsSyncDesc, dnsSyncErr } = await runPostSaveDnsSync({
        nodeId: updated.id,
        shouldSync: shouldSyncDns,
        t,
      });
      return { updated, dnsSyncDesc, dnsSyncErr };
    },
    onSuccess: ({ updated, dnsSyncDesc, dnsSyncErr }) => {
      setFormError(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(node.id) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      if (dnsSyncErr) {
        toast({
          severity: 'warning',
          title: t('nodes.dnsSync.toastSavedWithSyncErrorTitle'),
          description: t('nodes.dnsSync.toastSavedWithSyncErrorDesc', {
            saved: t('nodes.chainsTab.settingsSaved', { name: updated.name }),
            error: dnsSyncErr,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.chainsTab.settingsSaved', { name: updated.name }),
          ...(dnsSyncDesc ? { description: dnsSyncDesc } : {}),
        });
      }
      onSaved?.();
    },
    onError: (err) => {
      const description =
        err instanceof ApiError
          ? err.error
          : err instanceof Error
            ? err.message
            : t('nodes.detail.loadFailedFallback');
      setFormError(description);
      toast({
        severity: 'error',
        title: t('nodes.workbench.operationFailedTitle'),
        description,
      });
    },
  });

  const handleSave = () => {
    const vName = validateSafeName(name);
    const vAgent = isReverse && agentAddr.trim() === '' ? null : validateAgentAddr(agentAddr);
    let metaError: string | null = null;
    if (providersDirty) {
      for (const [k, v] of Object.entries(dnsProviderId ? cleanMeta(dnsProviderMeta) : {})) {
        metaError = validateProviderMetaEntry(k, v);
        if (metaError) break;
      }
    }
    const firstError = vName || vAgent || metaError;
    if (firstError) {
      setFormError(firstError);
      toast({
        severity: 'error',
        title: t('nodes.workbench.validationFailedTitle'),
        description: firstError,
      });
      return;
    }
    setFormError(null);
    patchMutation.mutate();
  };

  return {
    fields: {
      name,
      setName: (val: string) => {
        setFormError(null);
        setName(val);
      },
      hostLabelBase,
      setHostLabelBase,
      enabled,
      setEnabled,
      agentAddr,
      setAgentAddr: (val: string) => {
        setFormError(null);
        setAgentAddr(val);
      },
      wgIp,
      setWgIp,
      publicIpv4,
      setPublicIpv4,
      publicIpv6,
      setPublicIpv6,
      publishIpv6,
      setPublishIpv6,
      publicDomain,
      setPublicDomain,
      dnsProviderId,
      setDnsProviderId: (nextId: string) => {
        setDnsProviderId(nextId);
        setDnsProviderMeta({});
      },
      dnsProviderMeta,
      setDnsProviderMeta: (nextMeta: Record<string, string>, opts?: { fqdn?: string }) => {
        setDnsProviderMeta(nextMeta);
        if (opts?.fqdn) {
          setPublicDomain(opts.fqdn);
        } else if (nextMeta.record_name && isDnsLockedByProvider) {
          setPublicDomain(nextMeta.record_name);
        }
      },
    },
    providers: {
      allProviders: bindings.allProviders,
      descriptorByKind: bindings.descriptorByKind,
      selectedDnsProvider: bindings.selectedDnsProvider,
      selectedDnsDescriptor: bindings.selectedDnsDescriptor,
      isDnsLockedByProvider,
      syncDnsOnSave,
      setSyncDnsOnSave,
      syncDnsDisabledReason: syncDnsPreview.disabledReason,
      dnsZones: bindings.dnsZones,
    },
    errors: {
      formError,
    },
    isDirty,
    isSaving: patchMutation.isPending,
    handleSave,
  };
}
