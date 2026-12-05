import { useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import type { GatewayDTO, NodeDTO, ProbeResultDTO, UpstreamProtocol } from '@/api/types';
import { readProbePreferences } from '@/common/probePreferences';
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
  editingGateway: GatewayDTO | null;
  onOpenChange: (open: boolean) => void;
  enabledNodes?: readonly NodeDTO[];
  nodesReady?: boolean;
  initialMode?: GatewayFormMode;
  initialRawConfig?: string;
  initialProbeResult?: ProbeResultDTO | null;
  initialProbeError?: string | null;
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

function createInitialBuilderState(
  editingGateway: GatewayDTO | null,
  initialMode: GatewayFormMode,
  initialRawConfig: string,
): {
  state: IngressBuilderState;
  fragmentName: string | null;
  syncNoticeKey: 'manualPartialSyncNotice' | 'manualUnparsedNotice' | 'manualEditKeepNotice' | null;
} {
  const defaultState = createDefaultIngressState(editingGateway?.protocol ?? 'vless');
  if (initialMode !== 'manual') {
    return { state: defaultState, fragmentName: null, syncNoticeKey: null };
  }
  const trimmed = initialRawConfig.trim();
  if (!trimmed) {
    return {
      state: defaultState,
      fragmentName: null,
      syncNoticeKey: editingGateway ? 'manualEditKeepNotice' : null,
    };
  }
  const parsed = parseIngressConfig(trimmed);
  if (parsed.ok && parsed.state) {
    return {
      state: parsed.state,
      fragmentName: parsed.fragmentName ?? null,
      syncNoticeKey: parsed.hasUnsupportedParams ? 'manualPartialSyncNotice' : null,
    };
  }
  return {
    state: defaultState,
    fragmentName: null,
    syncNoticeKey: 'manualUnparsedNotice',
  };
}

export function useGatewayForm({
  editingGateway,
  onOpenChange,
  enabledNodes,
  nodesReady = true,
  initialMode = 'uri',
  initialRawConfig = '',
  initialProbeResult = null,
  initialProbeError = null,
}: UseGatewayFormOptions) {
  const { t } = useI18n();
  const { toast } = useToast();

  const isEdit = editingGateway !== null;
  const initialBuilder = createInitialBuilderState(editingGateway, initialMode, initialRawConfig);

  const [mode, setMode] = useState<GatewayFormMode>(initialMode);
  const [builderState, setBuilderState] = useState<IngressBuilderState>(initialBuilder.state);
  const [builderModifiedSinceSwitch, setBuilderModifiedSinceSwitch] = useState(false);
  const [builderError, setBuilderError] = useState<string | null>(null);
  const [parsedFragmentName, setParsedFragmentName] = useState<string | null>(initialBuilder.fragmentName);
  const [syncNotice, setSyncNotice] = useState<string | null>(
    initialBuilder.syncNoticeKey ? t(`gateways.${initialBuilder.syncNoticeKey}`) : null,
  );
  const [apiError, setApiError] = useState<string | null>(null);
  const [probeResult, setProbeResult] = useState<ProbeResultDTO | null>(initialProbeResult);
  const [probeError, setProbeError] = useState<string | null>(initialProbeError);

  const saveMutation = useSaveGatewayMutation({
    onSuccess: (gw) => {
      toast({
        severity: 'success',
        title: isEdit
          ? t('gateways.toastUpdated', { name: gw.name })
          : t('gateways.toastCreated', { name: gw.name }),
        description: `${gw.protocol.toUpperCase()} · ${gw.summary?.host ?? ''}:${gw.summary?.port ?? ''}`,
      });
      onOpenChange(false);
    },
    onError: (msg) => {
      setApiError(msg);
    },
  });

  const handleProbeSuccess = (res: ProbeResultDTO) => {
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
    defaultValues: {
      ...createGatewayFormDefaultValues(editingGateway),
      rawConfig: initialRawConfig,
    },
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
  const isDirty = formDirty || builderModifiedSinceSwitch || hasManualUserInput(builderState);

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

  const handleModeChange = (nextMode: GatewayFormMode) => {
    if (nextMode === mode) return;
    setBuilderError(null);
    setSyncNotice(null);
    setApiError(null);

    if (nextMode === 'manual') {
      const currentRaw = form.getFieldValue('rawConfig').trim();
      if (!currentRaw) {
        if (isEdit && !hasManualUserInput(builderState)) {
          setSyncNotice(t('gateways.manualEditKeepNotice'));
        }
        setBuilderModifiedSinceSwitch(false);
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
        setBuilderModifiedSinceSwitch(false);
        setSyncNotice(t('gateways.manualUnparsedNotice'));
      }
      setMode('manual');
      return;
    }

    if (builderModifiedSinceSwitch) {
      const { raw, error } = serializeIngressConfig(builderState);
      if (!error && raw) {
        form.setFieldValue('rawConfig', raw);
        clearRawSubmitError();
        setBuilderModifiedSinceSwitch(false);
      }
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
    if (parsedFragmentName && !form.getFieldValue('name').trim()) {
      form.setFieldValue('name', parsedFragmentName);
      setParsedFragmentName(null);
    }
  };

  const handleRawConfigChanged = () => {
    setParsedFragmentName(null);
    clearRawSubmitError();
    setApiError(null);
    clearProbeState();
  };

  const handleGeneratedRaw = (raw: string, protocol: UpstreamProtocol) => {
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

  const resolveProbePayload = () => {
    const prefs = readProbePreferences();
    const canUseNodeId =
      prefs.nodeId !== null &&
      (!nodesReady || !enabledNodes || enabledNodes.some((node) => node.id === prefs.nodeId));
    return {
      node_id: canUseNodeId ? (prefs.nodeId ?? undefined) : undefined,
      probe_url: prefs.probeUrl || undefined,
    };
  };

  const handleProbe = () => {
    setApiError(null);
    setBuilderError(null);
    clearProbeState();
    const probePrefsBody = resolveProbePayload();

    if (mode === 'manual') {
      const rawInForm = form.getFieldValue('rawConfig').trim();
      const manualUntouchedInEdit =
        isEdit && !builderModifiedSinceSwitch && !hasManualUserInput(builderState) && !rawInForm;
      if (manualUntouchedInEdit && editingGateway) {
        savedProbeMutation.mutate({ id: editingGateway.id, body: probePrefsBody });
        return;
      }
      if (rawInForm && !builderModifiedSinceSwitch && !hasManualUserInput(builderState)) {
        rawProbeMutation.mutate({ raw_config: rawInForm, ...probePrefsBody });
        return;
      }
      const { raw, error } = serializeIngressConfig(builderState);
      if (error) {
        setBuilderError(error);
        return;
      }
      form.setFieldValue('rawConfig', raw);
      setBuilderModifiedSinceSwitch(false);
      clearRawSubmitError();
      rawProbeMutation.mutate({ raw_config: raw, ...probePrefsBody });
      return;
    }

    const raw = form.getFieldValue('rawConfig').trim();
    if (!raw) {
      if (isEdit && editingGateway) {
        savedProbeMutation.mutate({ id: editingGateway.id, body: probePrefsBody });
        return;
      }
      form.setFieldMeta('rawConfig', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: t('gateways.errRawRequired') },
      }));
      return;
    }
    rawProbeMutation.mutate({ raw_config: raw, ...probePrefsBody });
  };

  const handleSubmit = () => {
    setApiError(null);
    setBuilderError(null);

    if (mode === 'manual') {
      const shouldSerializeManual = !isEdit || builderModifiedSinceSwitch || hasManualUserInput(builderState);
      if (shouldSerializeManual) {
        const { raw, error } = serializeIngressConfig(builderState);
        if (error) {
          setBuilderError(error);
          return;
        }
        form.setFieldValue('rawConfig', raw);
        setBuilderModifiedSinceSwitch(false);
        clearRawSubmitError();
        const values = { name: form.getFieldValue('name'), rawConfig: raw };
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
