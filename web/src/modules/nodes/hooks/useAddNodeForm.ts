import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { CloudServerDTO, NodeDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { providersKeys } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import {
  ADD_NODE_DEFAULT_VALUES,
  addNodeFormSchema,
  buildCreateJoinTokenPayload,
  buildCreateNodePayload,
  buildNodePresetSummaryEntries,
  formatNodePresetSummaryEntry,
} from '../model/addNode.schema';
import type { AddNodeFormValues } from '../model/addNode.schema';
import { findMatchingZoneForDomain, normalizeDnsName } from '../model/dnsConfig';
import { applyCloudServerToMeta, clearCloudServerFromMeta } from '../model/serverDiscovery';
import {
  formatDnsSyncErrorMessage,
  formatDnsSyncSuccessDescription,
  resolveDnsSyncPreviewForForm,
} from './dnsSyncMessages';
import { type ProbeAutoFilledField, useAddNodeProbe } from './useAddNodeProbe';
import { useNodeProviderBindings } from './useNodeProviderBindings';

export type { ProbeAutoFilledField };

export interface UseAddNodeFormOptions {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

type AddNodeErrorField = 'name' | 'agentAddr';

const LIVE_VALIDATED_FIELDS: ReadonlySet<AddNodeErrorField> = new Set(['name', 'agentAddr']);

function firstMetaError(meta: { errors?: readonly unknown[] } | undefined): string | null {
  const first = meta?.errors?.[0];
  return typeof first === 'string' && first.length > 0 ? first : null;
}

export function useAddNodeForm({ open, onOpenChange, onCreated }: UseAddNodeFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [apiError, setApiError] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [syncDnsOnSave, setSyncDnsOnSave] = useState(true);

  const createMutation = useMutation({
    mutationFn: async (params: { values: AddNodeFormValues; shouldSyncDns: boolean }) => {
      const node = await nodesApi.create(buildCreateNodePayload(params.values));
      if (!params.shouldSyncDns) {
        return { node, dnsSyncDesc: null as string | null, dnsSyncErr: null as string | null };
      }
      try {
        const res = await nodesApi.syncDns(node.id);
        return { node, dnsSyncDesc: formatDnsSyncSuccessDescription(res, t), dnsSyncErr: null };
      } catch (err) {
        return { node, dnsSyncDesc: null, dnsSyncErr: formatDnsSyncErrorMessage(err, t) };
      }
    },
    onSuccess: ({ node, dnsSyncDesc, dnsSyncErr }) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      void queryClient.invalidateQueries({ queryKey: providersKeys.serversAll() });
      if (dnsSyncErr) {
        toast({
          severity: 'warning',
          title: t('nodes.dnsSync.toastCreatedWithSyncErrorTitle'),
          description: t('nodes.dnsSync.toastCreatedWithSyncErrorDesc', {
            name: node.name,
            error: dnsSyncErr,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.toasts.createdTitle', { name: node.name }),
          description: dnsSyncDesc ?? t('nodes.toasts.createdReadyDescription'),
        });
      }
      onCreated?.(node);
      resetForm();
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError(`${err.code}: ${err.error}`);
      } else {
        setApiError(err instanceof Error ? err.message : 'Failed to create node.');
      }
    },
  });

  const form = useForm({
    defaultValues: ADD_NODE_DEFAULT_VALUES,
    validators: {
      onChange: ({ value, formApi }) => {
        const parsed = addNodeFormSchema.safeParse(value);
        if (parsed.success) return undefined;

        const submitted = formApi.state.submissionAttempts > 0;
        const fields: Partial<Record<AddNodeErrorField, string>> = {};
        for (const issue of parsed.error.issues) {
          const key = issue.path[0] as AddNodeErrorField | undefined;
          if (!key) continue;
          const isModified = LIVE_VALIDATED_FIELDS.has(key) && value[key] !== ADD_NODE_DEFAULT_VALUES[key];
          if ((submitted || isModified) && !fields[key]) {
            fields[key] = issue.message;
          }
        }
        return Object.keys(fields).length > 0 ? { fields } : undefined;
      },
      onSubmit: ({ value }) => {
        const parsed = addNodeFormSchema.safeParse(value);
        if (parsed.success) return undefined;

        const fields: Partial<Record<AddNodeErrorField, string>> = {};
        let firstMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          if (!firstMsg) firstMsg = issue.message;
          const key = issue.path[0] as AddNodeErrorField | undefined;
          if (key && LIVE_VALIDATED_FIELDS.has(key) && !fields[key]) {
            fields[key] = issue.message;
          }
        }
        return { form: firstMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      if (createMutation.isPending) return;
      setApiError(null);
      const preview = resolveDnsSyncPreviewForForm({
        canManageDns: Boolean(value.dnsProviderId) && isDnsLockedByProvider,
        publicDomain: value.publicDomain,
        publicIpv4: value.publicIpv4,
        publicIpv6: value.publicIpv6,
        publishIpv6: false,
        dnsMeta: value.dnsProviderMeta,
        t,
      });
      createMutation.mutate({
        values: value,
        shouldSyncDns:
          syncDnsOnSave && Boolean(value.dnsProviderId) && isDnsLockedByProvider && preview.preview.ready,
      });
    },
  });

  const values = useStore(form.store, (s) => s.values);
  const fieldMeta = useStore(form.store, (s) => s.fieldMeta);
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const bindings = useNodeProviderBindings({
    enabled: open,
    ipProviderId: values.ipProviderId,
    dnsProviderId: values.dnsProviderId,
  });

  const isIpLockedByProvider = Boolean(bindings.canDiscoverServers);
  const probe = useAddNodeProbe({ form, isIpLockedByProvider });

  const resetForm = () => {
    form.reset();
    setSettingsOpen(false);
    setApiError(null);
    setSyncDnsOnSave(true);
    probe.clearProbeState();
  };

  const clearSubmitErrorOn = (key: keyof AddNodeFormValues) => {
    if (form.getFieldMeta(key)?.errorMap.onSubmit) {
      form.setFieldMeta(key, (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
  };

  const afterFieldChange = (key: keyof AddNodeFormValues) => {
    clearSubmitErrorOn(key);
    if (key === 'agentAddr') {
      probe.clearProbeState();
    }
    if (apiError) setApiError(null);
  };

  const isDirty = Boolean(
    values.name ||
    values.hostLabelBase ||
    values.agentAddr ||
    values.wgIp ||
    values.publicIpv4 ||
    values.publicIpv6 ||
    values.publicDomain ||
    values.enabled !== ADD_NODE_DEFAULT_VALUES.enabled ||
    values.ipProviderId ||
    values.dnsProviderId ||
    Object.keys(values.ipProviderMeta).length > 0 ||
    Object.keys(values.dnsProviderMeta).length > 0,
  );

  const isDnsLockedByProvider = Boolean(bindings.canManageDns);
  const selectedServerId = (values.ipProviderMeta.server_id ?? '').trim();
  const selectedCloudServer = selectedServerId
    ? (bindings.providerServers.servers.find((s) => s.id === selectedServerId) ?? null)
    : null;
  const effectivePublicIpv4 = isIpLockedByProvider
    ? (selectedCloudServer?.public_ipv4 ?? '').trim()
    : values.publicIpv4;
  const effectivePublicIpv6 = isIpLockedByProvider
    ? (selectedCloudServer?.public_ipv6 ?? '').trim()
    : values.publicIpv6;

  const matchedZoneForManualDomain =
    isDnsLockedByProvider &&
    !(values.dnsProviderMeta.zone_id ?? '').trim() &&
    !(values.dnsProviderMeta.record_name ?? '').trim()
      ? findMatchingZoneForDomain(values.publicDomain, bindings.dnsZones.zones)
      : null;
  const effectivePublicDomain = isDnsLockedByProvider
    ? (values.dnsProviderMeta.record_name ?? '').trim() ||
      (matchedZoneForManualDomain ? normalizeDnsName(values.publicDomain) : '')
    : values.publicDomain;

  const effectiveValues = useMemo<AddNodeFormValues>(
    () => ({
      ...values,
      publicIpv4: effectivePublicIpv4,
      publicIpv6: effectivePublicIpv6,
      publicDomain: effectivePublicDomain,
      dnsProviderMeta:
        isDnsLockedByProvider &&
        matchedZoneForManualDomain &&
        !(values.dnsProviderMeta.record_name ?? '').trim()
          ? {
              ...values.dnsProviderMeta,
              zone_id: matchedZoneForManualDomain.id,
              record_name: effectivePublicDomain,
            }
          : values.dnsProviderMeta,
    }),
    [
      effectivePublicDomain,
      effectivePublicIpv4,
      effectivePublicIpv6,
      isDnsLockedByProvider,
      matchedZoneForManualDomain,
      values,
    ],
  );

  const presetSummaryTags = useMemo(() => {
    const entries = buildNodePresetSummaryEntries(effectiveValues, {
      ipProviderName: bindings.selectedIpProvider?.name,
      matchedServerName: selectedCloudServer?.name,
      dnsProviderName: bindings.selectedDnsProvider?.name,
    });
    return entries.map((entry) => formatNodePresetSummaryEntry(entry, t));
  }, [
    bindings.selectedDnsProvider?.name,
    bindings.selectedIpProvider?.name,
    effectiveValues,
    selectedCloudServer?.name,
    t,
  ]);

  const manualReverseCount =
    (values.hostLabelBase.trim() ? 1 : 0) +
    (!isDnsLockedByProvider && effectivePublicDomain.trim() ? 1 : 0) +
    (!isIpLockedByProvider && effectivePublicIpv4.trim() ? 1 : 0) +
    (!isIpLockedByProvider && effectivePublicIpv6.trim() ? 1 : 0);

  const manualDirectCount = manualReverseCount + (values.wgIp.trim() ? 1 : 0);

  const handleSelectServer = (srv: CloudServerDTO) => {
    form.setFieldValue('ipProviderMeta', applyCloudServerToMeta(values.ipProviderMeta, srv));
    form.setFieldValue('publicIpv4', (srv.public_ipv4 ?? '').trim());
    form.setFieldValue('publicIpv6', (srv.public_ipv6 ?? '').trim());
    afterFieldChange('ipProviderMeta');
  };

  const handleDnsMetaChange = (val: Record<string, string>, opts?: { fqdn?: string }) => {
    form.setFieldValue('dnsProviderMeta', val);
    afterFieldChange('dnsProviderMeta');

    if (opts && opts.fqdn !== undefined) {
      form.setFieldValue('publicDomain', opts.fqdn);
      afterFieldChange('publicDomain');
    }
  };

  const syncDnsPreview = resolveDnsSyncPreviewForForm({
    canManageDns: isDnsLockedByProvider,
    publicDomain: effectiveValues.publicDomain,
    publicIpv4: effectiveValues.publicIpv4,
    publicIpv6: effectiveValues.publicIpv6,
    publishIpv6: false,
    dnsMeta: effectiveValues.dnsProviderMeta,
    t,
  });

  const makeFieldSetter =
    <K extends keyof AddNodeFormValues>(key: K, locked = false) =>
    (val: AddNodeFormValues[K]) => {
      if (locked) return;
      form.setFieldValue(key, val as never);
      afterFieldChange(key);
    };

  return {
    form,
    settingsOpen,
    toggleSettingsOpen: () => setSettingsOpen((prev) => !prev),
    presetSummaryTags,
    buildJoinTokenPayload: () => buildCreateJoinTokenPayload(effectiveValues),
    manualReverseCount,
    manualDirectCount,
    allProviders: bindings.allProviders,
    descriptorByKind: bindings.descriptorByKind,
    selectedIpProvider: bindings.selectedIpProvider,
    selectedDnsProvider: bindings.selectedDnsProvider,
    selectedIpDescriptor: bindings.selectedIpDescriptor,
    selectedDnsDescriptor: bindings.selectedDnsDescriptor,
    serverDiscovery: {
      supported: bindings.canDiscoverServers,
      servers: bindings.providerServers.servers,
      boundServers: bindings.boundServers,
      isLoading: bindings.providerServers.isLoading,
      isFetching: bindings.providerServers.isFetching,
      error: bindings.providerServers.error,
      refresh: bindings.providerServers.refresh,
      onSelectServer: handleSelectServer,
      onClearServer: () => {
        form.setFieldValue('ipProviderMeta', clearCloudServerFromMeta(values.ipProviderMeta));
        afterFieldChange('ipProviderMeta');
        if (isIpLockedByProvider) {
          form.setFieldValue('publicIpv4', '');
          form.setFieldValue('publicIpv6', '');
        }
      },
    },
    dnsZones: bindings.dnsZones,
    syncDns: {
      onSave: syncDnsOnSave,
      setOnSave: setSyncDnsOnSave,
      disabledReason: syncDnsPreview.disabledReason,
    },
    probe: {
      result: probe.result,
      error: probe.error,
      isPending: probe.isPending,
      autoFilledFields: probe.autoFilledFields,
      preservedUserFields: probe.preservedUserFields,
      checkAgent: probe.checkAgent,
    },
    fields: {
      ...values,
      publicIpv4: effectivePublicIpv4,
      publicIpv6: effectivePublicIpv6,
      publicDomain: effectivePublicDomain,
      isIpLockedByProvider,
      hasSelectedVmServer: Boolean(selectedCloudServer),
      isDnsLockedByProvider,
      setName: makeFieldSetter('name'),
      setHostLabelBase: makeFieldSetter('hostLabelBase'),
      setAgentAddr: makeFieldSetter('agentAddr'),
      setWgIp: makeFieldSetter('wgIp'),
      setPublicIpv4: makeFieldSetter('publicIpv4', isIpLockedByProvider),
      setPublicIpv6: makeFieldSetter('publicIpv6', isIpLockedByProvider),
      setPublicDomain: makeFieldSetter('publicDomain', isDnsLockedByProvider),
      setEnabled: makeFieldSetter('enabled'),
      setIpProviderId: (val: string) => {
        if (!val && isIpLockedByProvider) {
          form.setFieldValue('publicIpv4', effectivePublicIpv4);
          form.setFieldValue('publicIpv6', effectivePublicIpv6);
        }
        form.setFieldValue('ipProviderId', val);
        form.setFieldValue('ipProviderMeta', {});
        afterFieldChange('ipProviderId');
      },
      setDnsProviderId: (val: string) => {
        if (!val && isDnsLockedByProvider) {
          form.setFieldValue('publicDomain', effectivePublicDomain);
        }
        form.setFieldValue('dnsProviderId', val);
        form.setFieldValue('dnsProviderMeta', {});
        afterFieldChange('dnsProviderId');
      },
      setIpProviderMeta: makeFieldSetter('ipProviderMeta'),
      setDnsProviderMeta: handleDnsMetaChange,
    },
    errors: {
      submitError: apiError ?? formValidationError,
      nameError: firstMetaError(fieldMeta.name),
      agentAddrError: firstMetaError(fieldMeta.agentAddr),
    },
    isDirty,
    isSubmitting: createMutation.isPending,
    resetForm,
    handleSubmit: () => {
      if (createMutation.isPending) return;
      setApiError(null);
      if (isIpLockedByProvider) {
        form.setFieldValue('publicIpv4', effectiveValues.publicIpv4);
        form.setFieldValue('publicIpv6', effectiveValues.publicIpv6);
      }
      if (isDnsLockedByProvider) {
        form.setFieldValue('publicDomain', effectiveValues.publicDomain);
        if (effectiveValues.dnsProviderMeta !== values.dnsProviderMeta) {
          form.setFieldValue('dnsProviderMeta', effectiveValues.dnsProviderMeta);
        }
      }
      void form.handleSubmit();
    },
  };
}
