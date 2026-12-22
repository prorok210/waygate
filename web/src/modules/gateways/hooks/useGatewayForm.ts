import { useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { buildProbeRequestBody } from '@/common/probePreferences';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  buildCreateGatewayPayload,
  buildPatchGatewayPayload,
  createGatewayFormDefaultValues,
  createGatewayFormSchema,
} from '../model/gateway.schema';
import type { GatewayFormErrorCode } from '../model/gateway.schema';
import { parseIngressConfig } from '../model/ingressParser';
import { createDefaultIngressState, serializeIngressConfig } from '../model/ingressSerializer';
import type { IngressBuilderState } from '../model/ingressSerializer';
import {
  useProbeGatewayMutation,
  useProbeRawGatewayMutation,
  useSaveGatewayMutation,
} from './useGatewayMutations';

export type GatewayFormMode = 'uri' | 'manual';

export interface UseGatewayFormOptions {
  editingGateway: Schemas['GatewayDTO'] | null;
  onOpenChange: (open: boolean) => void;
  enabledNodes?: readonly Schemas['NodeDTO'][];
  nodesReady?: boolean;
}

function hasManualUserInput(state: IngressBuilderState): boolean {
  return Boolean(
    state.host.trim() ||
    state.port.trim() ||
    state.uuid.trim() ||
    state.password.trim() ||
    state.username.trim() ||
    state.sni.trim() ||
    state.fp.trim() ||
    state.alpn.trim() ||
    state.path.trim() ||
    state.hostHeader.trim() ||
    state.serviceName.trim() ||
    state.flow.trim() ||
    state.pbk.trim() ||
    state.sid.trim() ||
    state.wgPrivateKey.trim() ||
    state.wgAddress.trim() ||
    state.wgPublicKey.trim() ||
    state.wgMtu.trim() ||
    state.wgPresharedKey.trim(),
  );
}

export function useGatewayForm({
  editingGateway,
  onOpenChange,
  enabledNodes,
  nodesReady = true,
}: UseGatewayFormOptions) {
  const { t } = useI18n();
  const { toast } = useToast();

  const isEdit = editingGateway !== null;
  const defaultBuilder = () => createDefaultIngressState(editingGateway?.protocol ?? 'vless');

  const [mode, setMode] = useState<GatewayFormMode>('uri');
  const [builderState, setBuilderState] = useState<IngressBuilderState>(defaultBuilder);
  const [builderModifiedSinceSwitch, setBuilderModifiedSinceSwitch] = useState(false);
  const [builderError, setBuilderError] = useState<string | null>(null);
  const [parsedFragmentName, setParsedFragmentName] = useState<string | null>(null);
  const [syncNotice, setSyncNotice] = useState<string | null>(null);
  const [apiError, setApiError] = useState<string | null>(null);
  const [probeResult, setProbeResult] = useState<Schemas['ProbeResultDTO'] | null>(null);
  const [probeError, setProbeError] = useState<string | null>(null);

  const saveMutation = useSaveGatewayMutation({
    onSuccess: (gw) => {
      const endpoint = formatHostPort(gw.summary?.host, gw.summary?.port);
      toast({
        severity: 'success',
        title: isEdit
          ? t('gateways.toastUpdated', { name: gw.name })
          : t('gateways.toastCreated', { name: gw.name }),
        description: endpoint ? `${gw.protocol.toUpperCase()} · ${endpoint}` : gw.protocol.toUpperCase(),
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setApiError(msg);
    },
  });

  const handleProbeSuccess = (res: Schemas['ProbeResultDTO']) => {
    setProbeResult(res);
    setProbeError(null);
  };

  const handleProbeFailure = (msg: string) => {
    setProbeResult(null);
    setProbeError(msg);
  };

  const rawProbeMutation = useProbeRawGatewayMutation({
    onSuccess: handleProbeSuccess,
    onError: handleProbeFailure,
  });

  const savedProbeMutation = useProbeGatewayMutation({
    onSuccess: handleProbeSuccess,
    onError: handleProbeFailure,
  });

  const translateCode = (code: string): string => {
    switch (code as GatewayFormErrorCode) {
      case 'errRawRequired':
        return t('gateways.errRawRequired');
      case 'errEditRequired':
        return t('gateways.errEditRequired');
      default:
        return code;
    }
  };

  const form = useForm({
    defaultValues: createGatewayFormDefaultValues(editingGateway),
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createGatewayFormSchema(isEdit).safeParse(value);
        if (parsed.success) return undefined;
        const fields: Partial<Record<'name' | 'rawConfig', string>> = {};
        let formMsg: string | undefined;
        for (const issue of parsed.error.issues) {
          const key = issue.path[0];
          const translated = translateCode(issue.message);
          if ((key === 'name' || key === 'rawConfig') && !fields[key]) {
            fields[key] = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      setApiError(null);
      if (isEdit && editingGateway) {
        saveMutation.mutate({
          id: editingGateway.id,
          patch: buildPatchGatewayPayload(value),
        });
        return;
      }
      saveMutation.mutate({
        create: buildCreateGatewayPayload(value),
      });
    },
  });

  const formDirty = useStore(form.store, (state) =>
    isEdit
      ? state.values.name.trim() !== (editingGateway?.name ?? '') || state.values.rawConfig.trim().length > 0
      : state.values.name.trim().length > 0 || state.values.rawConfig.trim().length > 0,
  );
  const isDirty =
    formDirty || (mode === 'manual' && builderModifiedSinceSwitch && hasManualUserInput(builderState));

  const formValidationError = useStore(form.store, (state) => {
    const first = state.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const clearRawSubmitError = () => {
    if (form.getFieldMeta('rawConfig')?.errorMap.onSubmit) {
      form.setFieldMeta('rawConfig', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
  };

  const clearProbeState = () => {
    setProbeResult(null);
    setProbeError(null);
  };

  const applyParsedFragmentName = (): string => {
    const currentName = form.getFieldValue('name');
    if (parsedFragmentName && !currentName.trim()) {
      form.setFieldValue('name', parsedFragmentName);
      setParsedFragmentName(null);
      return parsedFragmentName;
    }
    return currentName;
  };

  const serializeManualIntoRaw = (): { raw: string; name: string } | null => {
    const { raw, error } = serializeIngressConfig(builderState);
    if (error || !raw) {
      setBuilderError(error ?? t('gateways.errRawRequired'));
      return null;
    }
    const name = applyParsedFragmentName();
    form.setFieldValue('rawConfig', raw);
    setBuilderModifiedSinceSwitch(false);
    clearRawSubmitError();
    return { raw, name };
  };

  const handleModeChange = (nextMode: GatewayFormMode) => {
    if (nextMode === mode) return;
    setBuilderError(null);
    setSyncNotice(null);
    setApiError(null);

    if (nextMode === 'manual') {
      const currentRaw = form.getFieldValue('rawConfig').trim();
      if (!currentRaw) {
        const hasDraft = builderModifiedSinceSwitch && hasManualUserInput(builderState);
        if (!hasDraft) {
          setBuilderState(defaultBuilder());
          setParsedFragmentName(null);
          setBuilderModifiedSinceSwitch(false);
        }
        if (isEdit && !hasDraft) {
          setSyncNotice(t('gateways.manualEditKeepNotice'));
        }
        setMode('manual');
        return;
      }
      const parsed = parseIngressConfig(currentRaw);
      if (parsed.ok && parsed.state) {
        setBuilderState(parsed.state);
        setParsedFragmentName(parsed.fragmentName ?? null);
        setBuilderModifiedSinceSwitch(false);
        if (parsed.hasUnsupportedParams) {
          setSyncNotice(t('gateways.manualPartialSyncNotice'));
        }
      } else {
        setBuilderState(defaultBuilder());
        setParsedFragmentName(null);
        setBuilderModifiedSinceSwitch(false);
        setSyncNotice(t('gateways.manualUnparsedNotice'));
      }
      setMode('manual');
      return;
    }

    if (builderModifiedSinceSwitch && hasManualUserInput(builderState)) {
      const { raw, error } = serializeIngressConfig(builderState);
      if (!error && raw) {
        applyParsedFragmentName();
        form.setFieldValue('rawConfig', raw);
        setBuilderModifiedSinceSwitch(false);
        clearRawSubmitError();
      } else {
        setSyncNotice(t('gateways.uriIncompleteManualNotice'));
      }
    } else if (builderModifiedSinceSwitch) {
      setBuilderModifiedSinceSwitch(false);
    }
    setMode('uri');
  };

  const handleBuilderChange = (next: IngressBuilderState) => {
    setBuilderState(next);
    setBuilderModifiedSinceSwitch(true);
    setBuilderError(null);
    setSyncNotice(null);
    setApiError(null);
    clearRawSubmitError();
    clearProbeState();
    applyParsedFragmentName();
  };

  const handleRawConfigChanged = () => {
    setParsedFragmentName(null);
    setBuilderModifiedSinceSwitch(false);
    setSyncNotice(null);
    clearRawSubmitError();
    setApiError(null);
    clearProbeState();
  };

  const handleGeneratedRaw = (raw: string, protocol: Schemas['UpstreamProtocol']) => {
    applyParsedFragmentName();
    form.setFieldValue('rawConfig', raw);
    setBuilderModifiedSinceSwitch(false);
    setBuilderError(null);
    setSyncNotice(null);
    clearRawSubmitError();
    setApiError(null);
    clearProbeState();
    setMode('uri');
    toast({
      severity: 'info',
      title: t('gateways.toastBuiltConfig', { protocol: protocol.toUpperCase() }),
      description: t('gateways.toastBuiltConfigDesc'),
    });
  };

  const isBusy = saveMutation.isPending || rawProbeMutation.isPending || savedProbeMutation.isPending;

  const resolveActionTarget = ():
    | { kind: 'invalid' }
    | { kind: 'raw'; rawConfig: string; name: string }
    | { kind: 'emptyEdit' }
    | { kind: 'emptyCreate' } => {
    const rawInForm = form.getFieldValue('rawConfig').trim();
    if (mode === 'manual') {
      if (builderModifiedSinceSwitch) {
        const synced = serializeManualIntoRaw();
        return synced ? { kind: 'raw', rawConfig: synced.raw, name: synced.name } : { kind: 'invalid' };
      }
      if (rawInForm) {
        return { kind: 'raw', rawConfig: rawInForm, name: form.getFieldValue('name') };
      }
      if (isEdit && editingGateway) {
        return { kind: 'emptyEdit' };
      }
      serializeManualIntoRaw();
      return { kind: 'invalid' };
    }
    if (rawInForm) {
      return { kind: 'raw', rawConfig: rawInForm, name: form.getFieldValue('name') };
    }
    return isEdit && editingGateway ? { kind: 'emptyEdit' } : { kind: 'emptyCreate' };
  };

  const handleProbe = () => {
    if (isBusy) return;
    setApiError(null);
    setBuilderError(null);
    clearProbeState();
    const probePrefsBody = buildProbeRequestBody(enabledNodes, nodesReady);
    const target = resolveActionTarget();

    if (target.kind === 'raw') {
      rawProbeMutation.mutate({ raw_config: target.rawConfig, ...probePrefsBody });
      return;
    }
    if (target.kind === 'emptyEdit' && editingGateway) {
      savedProbeMutation.mutate({ id: editingGateway.id, body: probePrefsBody });
      return;
    }
    if (target.kind === 'emptyCreate') {
      form.setFieldMeta('rawConfig', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: t('gateways.errRawRequired') },
      }));
    }
  };

  const handleSubmit = () => {
    if (isBusy) return;
    setApiError(null);
    setBuilderError(null);

    if (mode === 'manual') {
      const wasModified = builderModifiedSinceSwitch;
      const target = resolveActionTarget();
      if (target.kind === 'invalid') return;
      if (wasModified && target.kind === 'raw') {
        const values = { name: target.name, rawConfig: target.rawConfig };
        if (isEdit && editingGateway) {
          saveMutation.mutate({
            id: editingGateway.id,
            patch: buildPatchGatewayPayload(values),
          });
        } else {
          saveMutation.mutate({
            create: buildCreateGatewayPayload(values),
          });
        }
        return;
      }
    }

    void form.handleSubmit();
  };

  return {
    form,
    isEdit,
    isDirty,
    mode,
    setMode: handleModeChange,
    builderState,
    builderError,
    setBuilderError,
    syncNotice,
    handleBuilderChange,
    handleRawConfigChanged,
    formError: apiError ?? formValidationError,
    clearApiError: () => setApiError(null),
    isPending: saveMutation.isPending,
    isProbing: rawProbeMutation.isPending || savedProbeMutation.isPending,
    probeResult,
    probeError,
    handleGeneratedRaw,
    handleProbe,
    handleSubmit,
  };
}
