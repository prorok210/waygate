import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ClientTransport, NodeDTO, ProviderDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { providersQueries } from '@/modules/providers';
import { nodesApi, nodesKeys, nodesQueries } from '../api/nodes.queries';
import {
  ADD_NODE_DEFAULT_VALUES,
  EXTERNAL_DEST_REQUIRED_CODE,
  addNodeFormSchema,
  buildCreateNodePayload,
  isExtendedClientTransportValue,
} from '../model/addNode.schema';
import type { AddNodeFormValues } from '../model/addNode.schema';

export const EXTENDED_CLIENT_TRANSPORTS: ReadonlyArray<{ value: ClientTransport; label: string }> = [
  { value: 'xhttp', label: 'xhttp (Native Create)' },
  { value: 'vision', label: 'vision (Native Create)' },
  { value: 'ws', label: 'ws (Extended via Core Config)' },
  { value: 'grpc', label: 'grpc (Extended via Core Config)' },
  { value: 'httpupgrade', label: 'httpupgrade (Extended via Core Config)' },
];

export const isExtendedClientTransport = isExtendedClientTransportValue;

export interface UseAddNodeFormOptions {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

type AddNodeErrorField =
  'name' | 'agentAddr' | 'directPort' | 'transitPort' | 'coverTlsPort' | 'realityShortId' | 'realityDest';

const LIVE_VALIDATED_FIELDS: ReadonlySet<AddNodeErrorField> = new Set([
  'name',
  'agentAddr',
  'directPort',
  'transitPort',
  'coverTlsPort',
  'realityShortId',
]);

function firstMetaError(meta: { errors?: readonly unknown[] } | undefined): string | null {
  const first = meta?.errors?.[0];
  return typeof first === 'string' && first.length > 0 ? first : null;
}

export function useAddNodeForm({ open, onOpenChange, onCreated }: UseAddNodeFormOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [apiError, setApiError] = useState<string | null>(null);

  const coresQuery = useQuery({ ...nodesQueries.cores(), enabled: open });
  const providersQuery = useQuery({ ...providersQueries.list(), enabled: open });

  const vmProviders = useMemo<ProviderDTO[]>(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'vm'),
    [providersQuery.data],
  );
  const dnsProviders = useMemo<ProviderDTO[]>(
    () => (providersQuery.data?.items ?? []).filter((p) => p.category === 'dns'),
    [providersQuery.data],
  );

  const translateIssue = (message: string): string =>
    message === EXTERNAL_DEST_REQUIRED_CODE ? t('nodes.addDrawer.externalDestRequired') : message;

  const createMutation = useMutation({
    mutationFn: async (values: AddNodeFormValues) => {
      const payload = buildCreateNodePayload(values);
      const created = await nodesApi.create(payload);

      if (values.coreType === 'xray' && isExtendedClientTransport(values.clientTransport)) {
        try {
          const updated = await nodesApi.updateConfig(created.id, {
            core_type: 'xray',
            config_mode: 'managed',
            core_config: {
              ...(created.core_config ?? {}),
              client_transport: values.clientTransport,
            },
            apply: false,
          });
          return {
            node: updated.node,
            chainedWarning: null as string | null,
            requestedTransport: values.clientTransport,
          };
        } catch (err) {
          const msg = err instanceof Error ? err.message : 'Extended transport config update failed.';
          return { node: created, chainedWarning: msg, requestedTransport: values.clientTransport };
        }
      }

      return {
        node: created,
        chainedWarning: null as string | null,
        requestedTransport: values.clientTransport,
      };
    },
    onSuccess: ({ node, chainedWarning, requestedTransport }) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      if (chainedWarning) {
        toast({
          severity: 'warning',
          title: t('nodes.toasts.createdWarningTitle', { name: node.name }),
          description: t('nodes.toasts.createdWarningDescription', {
            transport: requestedTransport,
            error: chainedWarning,
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.toasts.createdTitle', { name: node.name }),
          description: isExtendedClientTransport(requestedTransport)
            ? t('nodes.toasts.createdExtendedDescription', { transport: requestedTransport })
            : t('nodes.toasts.createdReadyDescription'),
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
            fields[key] = translateIssue(issue.message);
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
          const translated = translateIssue(issue.message);
          if (!firstMsg) firstMsg = translated;
          const key = issue.path[0] as AddNodeErrorField | undefined;
          if (key && (LIVE_VALIDATED_FIELDS.has(key) || key === 'realityDest') && !fields[key]) {
            fields[key] = translated;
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

  const keygenMutation = useMutation({
    mutationFn: () => nodesApi.realityKeygen(),
    onSuccess: (pair) => {
      form.setFieldValue('realityPrivateKey', pair.private_key);
      form.setFieldValue('realityPublicKey', pair.public_key);
      if (pair.short_id) {
        form.setFieldValue('realityShortId', pair.short_id);
      }
      toast({
        severity: 'success',
        title: t('nodes.toasts.keygenTitle'),
        description: t('nodes.toasts.keygenDescription'),
      });
    },
    onError: (err) => {
      setApiError(err instanceof Error ? err.message : t('cores.xrayForm.keygenError'));
    },
  });

  const resetForm = () => {
    form.reset();
    setApiError(null);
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
    if (key === 'coreType' || key === 'realityMode') {
      clearSubmitErrorOn('realityDest');
      clearSubmitErrorOn('realityShortId');
    }
    if (apiError) setApiError(null);
  };

  const isDirty = Boolean(
    values.name ||
    values.agentAddr ||
    values.wgIp ||
    values.publicIpv4 ||
    values.publicIpv6 ||
    values.publicDomain ||
    values.realityPrivateKey ||
    values.realityPublicKey ||
    values.realityShortId ||
    Object.keys(values.ipProviderMeta).length > 0 ||
    Object.keys(values.dnsProviderMeta).length > 0,
  );

  return {
    form,
    availableCores: coresQuery.data?.items ?? [],
    vmProviders,
    dnsProviders,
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
      setCoreType: (val: 'xray' | 'haproxy') => {
        form.setFieldValue('coreType', val);
        afterFieldChange('coreType');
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
      setDirectPort: (val: string) => {
        form.setFieldValue('directPort', val);
        afterFieldChange('directPort');
      },
      setTransitPort: (val: string) => {
        form.setFieldValue('transitPort', val);
        afterFieldChange('transitPort');
      },
      setCoverTlsPort: (val: string) => {
        form.setFieldValue('coverTlsPort', val);
        afterFieldChange('coverTlsPort');
      },
      setBehindSniMux: (val: boolean) => {
        form.setFieldValue('behindSniMux', val);
        afterFieldChange('behindSniMux');
      },
      setEnabled: (val: boolean) => {
        form.setFieldValue('enabled', val);
        afterFieldChange('enabled');
      },
      setClientTransport: (val: ClientTransport) => {
        form.setFieldValue('clientTransport', val);
        afterFieldChange('clientTransport');
      },
      setTransitTransport: (val: AddNodeFormValues['transitTransport']) => {
        form.setFieldValue('transitTransport', val);
        afterFieldChange('transitTransport');
      },
      setRealityMode: (val: AddNodeFormValues['realityMode']) => {
        form.setFieldValue('realityMode', val);
        afterFieldChange('realityMode');
      },
      setRealityDest: (val: string) => {
        form.setFieldValue('realityDest', val);
        afterFieldChange('realityDest');
      },
      setRealitySni: (val: string) => {
        form.setFieldValue('realitySni', val);
        afterFieldChange('realitySni');
      },
      setRealityPrivateKey: (val: string) => {
        form.setFieldValue('realityPrivateKey', val);
        afterFieldChange('realityPrivateKey');
      },
      setRealityPublicKey: (val: string) => {
        form.setFieldValue('realityPublicKey', val);
        afterFieldChange('realityPublicKey');
      },
      setRealityShortId: (val: string) => {
        form.setFieldValue('realityShortId', val);
        afterFieldChange('realityShortId');
      },
      setIpProviderId: (val: string) => {
        form.setFieldValue('ipProviderId', val);
        afterFieldChange('ipProviderId');
      },
      setDnsProviderId: (val: string) => {
        form.setFieldValue('dnsProviderId', val);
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
      shortIdError: firstMetaError(fieldMeta.realityShortId),
      directPortError: firstMetaError(fieldMeta.directPort),
      transitPortError: firstMetaError(fieldMeta.transitPort),
      coverTlsPortError: firstMetaError(fieldMeta.coverTlsPort),
      realityDestError: firstMetaError(fieldMeta.realityDest),
    },
    isDirty,
    isSubmitting: createMutation.isPending,
    isKeygenPending: keygenMutation.isPending,
    generateKeypair: () => keygenMutation.mutate(),
    resetForm,
    handleSubmit: () => {
      setApiError(null);
      void form.handleSubmit();
    },
  };
}
