import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type {
  AgentProbeResponse,
  CloudServerDTO,
  NodeDTO,
  ProviderDTO,
  ProviderDescriptorDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys } from '../api/nodes.queries';
import { ADD_NODE_DEFAULT_VALUES, addNodeFormSchema, buildCreateNodePayload } from '../model/addNode.schema';
import type { AddNodeFormValues } from '../model/addNode.schema';
import { validateAgentAddr } from '../model/nodeValidation';
import { applyCloudServerToMeta } from '../model/serverDiscovery';
import { useProviderServers } from './useProviderServers';

export interface UseAddNodeFormOptions {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

export type ProbeAutoFilledField = 'publicIpv4' | 'publicIpv6' | 'wgIp';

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
  const [probeResult, setProbeResult] = useState<AgentProbeResponse | null>(null);
  const [probeError, setProbeError] = useState<string | null>(null);
  const [autoFilledFields, setAutoFilledFields] = useState<ProbeAutoFilledField[]>([]);
  const [preservedUserFields, setPreservedUserFields] = useState(false);

  const providersQuery = useQuery({ ...providersQueries.list(), enabled: open });
  const catalogQuery = useQuery({ ...providersQueries.catalog(), enabled: open });

  const vmProviders = useMemo<ProviderDTO[]>(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo<ProviderDTO[]>(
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

  const createMutation = useMutation({
    mutationFn: async (values: AddNodeFormValues) => {
      const payload = buildCreateNodePayload(values);
      return nodesApi.create(payload);
    },
    onSuccess: (node) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({
        severity: 'success',
        title: t('nodes.toasts.createdTitle', { name: node.name }),
        description: t('nodes.toasts.createdReadyDescription'),
      });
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
      setApiError(null);
      createMutation.mutate(value);
    },
  });

  const values = useStore(form.store, (s) => s.values);
  const fieldMeta = useStore(form.store, (s) => s.fieldMeta);
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const probeMutation = useMutation({
    mutationFn: (agentAddr: string) => nodesApi.probeAgent(agentAddr),
    onSuccess: (res) => {
      setProbeResult(res);
      setProbeError(null);

      const current = form.state.values;
      const filled: ProbeAutoFilledField[] = [];
      let preserved = false;

      if (res.detected_ipv4) {
        if (!current.publicIpv4.trim()) {
          form.setFieldValue('publicIpv4', res.detected_ipv4);
          filled.push('publicIpv4');
        } else if (current.publicIpv4.trim() !== res.detected_ipv4) {
          preserved = true;
        }
      }
      if (res.detected_ipv6) {
        if (!current.publicIpv6.trim()) {
          form.setFieldValue('publicIpv6', res.detected_ipv6);
          filled.push('publicIpv6');
        } else if (current.publicIpv6.trim() !== res.detected_ipv6) {
          preserved = true;
        }
      }
      if (res.detected_wg_ip) {
        if (!current.wgIp.trim()) {
          form.setFieldValue('wgIp', res.detected_wg_ip);
          filled.push('wgIp');
        } else if (current.wgIp.trim() !== res.detected_wg_ip) {
          preserved = true;
        }
      }

      setAutoFilledFields(filled);
      setPreservedUserFields(preserved);
    },
    onError: (err) => {
      setProbeResult(null);
      setAutoFilledFields([]);
      setPreservedUserFields(false);
      if (err instanceof ApiError) {
        setProbeError(`${err.code}: ${err.error}`);
      } else {
        setProbeError(err instanceof Error ? err.message : t('nodes.addDrawer.probeFailedFallback'));
      }
    },
  });

  const clearProbeState = () => {
    setProbeResult(null);
    setProbeError(null);
    setAutoFilledFields([]);
    setPreservedUserFields(false);
  };

  const resetForm = () => {
    form.reset();
    setApiError(null);
    setPickerOpen(false);
    clearProbeState();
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
      clearProbeState();
    }
    if (apiError) setApiError(null);
  };

  const handleProbeAgent = () => {
    const addr = form.state.values.agentAddr.trim();
    const addrErr = validateAgentAddr(addr);
    if (addrErr) {
      form.setFieldMeta('agentAddr', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: addrErr },
      }));
      clearProbeState();
      return;
    }
    setProbeError(null);
    probeMutation.mutate(addr);
  };

  const isDirty = Boolean(
    values.name ||
    values.hostLabelBase ||
    values.agentAddr ||
    values.wgIp ||
    values.publicIpv4 ||
    values.publicIpv6 ||
    values.publicDomain ||
    values.ipProviderId ||
    values.dnsProviderId ||
    Object.keys(values.ipProviderMeta).length > 0 ||
    Object.keys(values.dnsProviderMeta).length > 0,
  );

  const selectedIpProvider = useMemo(
    () => vmProviders.find((p) => String(p.id) === values.ipProviderId),
    [vmProviders, values.ipProviderId],
  );
  const selectedDnsProvider = useMemo(
    () => dnsProviders.find((p) => String(p.id) === values.dnsProviderId),
    [dnsProviders, values.dnsProviderId],
  );
  const selectedIpDescriptor = selectedIpProvider ? descriptorByKind.get(selectedIpProvider.kind) : undefined;
  const selectedDnsDescriptor = selectedDnsProvider
    ? descriptorByKind.get(selectedDnsProvider.kind)
    : undefined;

  const [pickerOpen, setPickerOpen] = useState(false);
  const canDiscoverServers = Boolean(open && selectedIpDescriptor?.capabilities.can_discover_servers);
  const providerServers = useProviderServers(selectedIpProvider?.id, canDiscoverServers && pickerOpen);

  return {
    form,
    vmProviders,
    dnsProviders,
    selectedIpProvider,
    selectedDnsProvider,
    selectedIpDescriptor,
    selectedDnsDescriptor,
    serverDiscovery: {
      supported: canDiscoverServers,
      expanded: pickerOpen,
      servers: providerServers.servers,
      isLoading: providerServers.isLoading,
      isFetching: providerServers.isFetching,
      error: providerServers.error,
      onExpand: () => setPickerOpen(true),
      refresh: providerServers.refresh,
      onSelectServer: (srv: CloudServerDTO) => {
        const nextMeta = applyCloudServerToMeta(values.ipProviderMeta, srv);
        form.setFieldValue('ipProviderMeta', nextMeta);
        afterFieldChange('ipProviderMeta');
      },
      onFillNodeIps: (ips: { public_ipv4?: string; public_ipv6?: string }) => {
        if (ips.public_ipv4 && !values.publicIpv4.trim()) {
          form.setFieldValue('publicIpv4', ips.public_ipv4);
          afterFieldChange('publicIpv4');
        }
        if (ips.public_ipv6 && !values.publicIpv6.trim()) {
          form.setFieldValue('publicIpv6', ips.public_ipv6);
          afterFieldChange('publicIpv6');
        }
        const matched = providerServers.servers.find((s) => s.id === values.ipProviderMeta.server_id);
        toast({
          severity: 'success',
          title: t('nodes.serverDiscovery.prefilledNotice', {
            name: matched?.name ?? values.ipProviderMeta.server_id ?? '',
          }),
        });
      },
    },
    probe: {
      result: probeResult,
      error: probeError,
      isPending: probeMutation.isPending,
      autoFilledFields,
      preservedUserFields,
      checkAgent: handleProbeAgent,
    },
    fields: {
      ...values,
      setName: (val: string) => {
        form.setFieldValue('name', val);
        afterFieldChange('name');
      },
      setHostLabelBase: (val: string) => {
        form.setFieldValue('hostLabelBase', val);
        afterFieldChange('hostLabelBase');
      },
      setAgentAddr: (val: string) => {
        form.setFieldValue('agentAddr', val);
        afterFieldChange('agentAddr');
      },
      setWgIp: (val: string) => {
        form.setFieldValue('wgIp', val);
        afterFieldChange('wgIp');
      },
      setPublicIpv4: (val: string) => {
        form.setFieldValue('publicIpv4', val);
        afterFieldChange('publicIpv4');
      },
      setPublicIpv6: (val: string) => {
        form.setFieldValue('publicIpv6', val);
        afterFieldChange('publicIpv6');
      },
      setPublishIpv6: (val: boolean) => {
        form.setFieldValue('publishIpv6', val);
        afterFieldChange('publishIpv6');
      },
      setPublicDomain: (val: string) => {
        form.setFieldValue('publicDomain', val);
        afterFieldChange('publicDomain');
      },
      setEnabled: (val: boolean) => {
        form.setFieldValue('enabled', val);
        afterFieldChange('enabled');
      },
      setIpProviderId: (val: string) => {
        form.setFieldValue('ipProviderId', val);
        setPickerOpen(false);
        if (!val) {
          form.setFieldValue('ipProviderMeta', {});
        }
        afterFieldChange('ipProviderId');
      },
      setDnsProviderId: (val: string) => {
        form.setFieldValue('dnsProviderId', val);
        if (!val) {
          form.setFieldValue('dnsProviderMeta', {});
        }
        afterFieldChange('dnsProviderId');
      },
      setIpProviderMeta: (val: Record<string, string>) => {
        form.setFieldValue('ipProviderMeta', val);
        afterFieldChange('ipProviderMeta');
      },
      setDnsProviderMeta: (val: Record<string, string>) => {
        form.setFieldValue('dnsProviderMeta', val);
        afterFieldChange('dnsProviderMeta');
      },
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
      setApiError(null);
      void form.handleSubmit();
    },
  };
}
