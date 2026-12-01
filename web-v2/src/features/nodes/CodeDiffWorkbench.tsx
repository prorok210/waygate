import { useEffect, useMemo, useRef, useState } from 'react';
import type { UIEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ApiError,
  ByteBudgetError,
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  getUtf8ByteLength,
} from '../../api/client';
import { nodesApi, queryKeys } from '../../api/queries';
import type {
  ClientTransport,
  CoreFieldMetadataDTO,
  NodeConfigMode,
  NodeConfigPreviewDTO,
  NodeConfigSnapshotDTO,
  NodeConfigValidationDTO,
} from '../../api/types';
import { useDirtyGuard } from '../../hooks/useDirtyGuard';
import { cn } from '../../lib/cn';
import { Copy, EyeOff, EyeOpen, Rollback, StatusOk } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  FormField,
  InlineAlertBanner,
  Select,
  Skeleton,
  StatusBadge,
  TextInput,
  Textarea,
  useToast,
} from '../../components/ui';
import {
  buildSideBySideRows,
  computeLineDiff,
  formatByteBudget,
  formatConfigForDisplay,
  stableJson,
  tokenizeConfigLine,
} from './configSyntax';
import type { SyntaxToken } from './configSyntax';

export interface CodeDiffWorkbenchProps {
  nodeId: number;
  agentAddr: string;
  onDirtyChange?: (dirty: boolean) => void;
}

type MobilePaneTab = 'candidate' | 'deployed' | 'unified';

const CLIENT_TRANSPORTS: ReadonlyArray<ClientTransport> = ['xhttp', 'vision', 'ws', 'grpc', 'httpupgrade'];

function renderSyntaxTokens(tokens: SyntaxToken[]) {
  if (tokens.length === 0) return ' ';
  return tokens.map((tok, idx) => {
    switch (tok.kind) {
      case 'key':
        return (
          <span key={idx} style={{ color: 'var(--syntax-key)' }}>
            {tok.text}
          </span>
        );
      case 'string':
        return (
          <span key={idx} style={{ color: 'var(--syntax-string)' }}>
            {tok.text}
          </span>
        );
      case 'number':
        return (
          <span key={idx} style={{ color: 'var(--syntax-number)' }}>
            {tok.text}
          </span>
        );
      case 'keyword':
        return (
          <span key={idx} className="text-[#9D86FF]">
            {tok.text}
          </span>
        );
      case 'punct':
        return (
          <span key={idx} style={{ color: 'var(--syntax-punct)' }}>
            {tok.text}
          </span>
        );
      case 'comment':
        return (
          <span key={idx} className="text-[#8B8FA3] italic">
            {tok.text}
          </span>
        );
      case 'redacted':
        return (
          <span
            key={idx}
            className="mx-0.5 inline-block rounded-[6px] bg-[#272038] px-1.5 py-0.5 text-[0.75rem] font-semibold text-[#FBBF24]"
          >
            {tok.text}
          </span>
        );
      default:
        return <span key={idx}>{tok.text}</span>;
    }
  });
}

function cloneRecord(obj: Record<string, unknown> | undefined): Record<string, unknown> {
  if (!obj) return {};
  try {
    return JSON.parse(JSON.stringify(obj)) as Record<string, unknown>;
  } catch {
    return { ...obj };
  }
}

export function CodeDiffWorkbench({ nodeId, agentAddr, onDirtyChange }: CodeDiffWorkbenchProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [revealSecrets, setRevealSecrets] = useState(false);
  const [mobilePane, setMobilePane] = useState<MobilePaneTab>('candidate');
  const [showDriverFields, setShowDriverFields] = useState(false);
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false);

  // Draft overrides keyed to nodeId; undefined fields fall back to fetched snapshot
  const [draftOverrides, setDraftOverrides] = useState<{
    nodeId: number;
    mode?: NodeConfigMode;
    coreType?: string;
    coreConfig?: Record<string, unknown>;
    template?: string;
  } | null>(null);

  const [fieldRawDrafts, setFieldRawDrafts] = useState<{
    nodeId: number;
    objects: Record<string, string>;
    arrays: Record<string, string>;
    integers: Record<string, string>;
  } | null>(null);

  const [previewResult, setPreviewResult] = useState<NodeConfigPreviewDTO | null>(null);
  const [validationResult, setValidationResult] = useState<NodeConfigValidationDTO | null>(null);
  const [actionAlert, setActionAlert] = useState<{
    severity: 'warning' | 'error' | 'info' | 'success';
    code?: string;
    message: string;
    canRetrySync?: boolean;
  } | null>(null);

  const leftPaneRef = useRef<HTMLDivElement | null>(null);
  const rightPaneRef = useRef<HTMLDivElement | null>(null);
  const syncingScrollRef = useRef(false);

  const configQuery = useQuery({
    queryKey: queryKeys.nodes.config(nodeId, revealSecrets),
    queryFn: () => nodesApi.getConfig(nodeId, revealSecrets),
  });

  const coresQuery = useQuery({
    queryKey: queryKeys.cores(),
    queryFn: () => nodesApi.listCores(),
  });

  const snapshot: NodeConfigSnapshotDTO | undefined = configQuery.data;

  const activeOverrides = draftOverrides?.nodeId === nodeId ? draftOverrides : null;
  const draftMode: NodeConfigMode = activeOverrides?.mode ?? snapshot?.config_mode ?? 'managed';
  const draftCoreType: string = activeOverrides?.coreType ?? snapshot?.core_type ?? 'xray';
  const draftCoreConfig: Record<string, unknown> = useMemo(
    () => activeOverrides?.coreConfig ?? snapshot?.core_config ?? {},
    [activeOverrides?.coreConfig, snapshot?.core_config],
  );
  const draftTemplate: string = activeOverrides?.template ?? snapshot?.config_template ?? '';

  const setDraftMode = (mode: NodeConfigMode) => {
    setPreviewResult(null);
    setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, mode }));
  };
  const setDraftCoreType = (coreType: string) => {
    if (coreType === draftCoreType) return;
    setPreviewResult(null);
    setValidationResult(null);
    setFieldRawDrafts(null);
    const targetSpec = (coresQuery.data?.items ?? []).find((c) => c.type === coreType);
    const nextCoreConfig: Record<string, unknown> =
      snapshot && coreType === snapshot.core_type
        ? cloneRecord(snapshot.core_config)
        : cloneRecord(targetSpec?.default_config);
    setDraftOverrides((prev) => ({
      ...(prev?.nodeId === nodeId ? prev : { nodeId }),
      nodeId,
      coreType,
      coreConfig: nextCoreConfig,
    }));
  };
  const setDraftTemplate = (template: string) => {
    setPreviewResult(null);
    setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, template }));
  };
  const setDraftCoreConfig = (updater: (prev: Record<string, unknown>) => Record<string, unknown>) => {
    setPreviewResult(null);
    setDraftOverrides((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId };
      const currentConfig = base.coreConfig ?? snapshot?.core_config ?? {};
      return { ...base, nodeId, coreConfig: updater(currentConfig) };
    });
  };

  const isDirty = useMemo(() => {
    if (!snapshot) return false;
    if (draftMode !== snapshot.config_mode) return true;
    if (draftCoreType !== snapshot.core_type) return true;
    if (draftTemplate !== (snapshot.config_template ?? '')) return true;
    if (stableJson(draftCoreConfig) !== stableJson(snapshot.core_config)) return true;
    return false;
  }, [snapshot, draftMode, draftCoreType, draftTemplate, draftCoreConfig]);

  useEffect(() => {
    onDirtyChange?.(isDirty);
  }, [isDirty, onDirtyChange]);

  const dirtyGuard = useDirtyGuard({
    isDirty,
    nodeId,
    message: 'You have unsaved core configuration changes. Discard them?',
  });

  const templateBytes = useMemo(
    () => (draftMode === 'template' || draftMode === 'raw' ? getUtf8ByteLength(draftTemplate) : 0),
    [draftMode, draftTemplate],
  );
  const templateOverBudget = templateBytes > MAX_TEMPLATE_BYTES;

  const coreConfigBytes = useMemo(() => getUtf8ByteLength(draftCoreConfig), [draftCoreConfig]);
  const totalBodyBytes = useMemo(
    () =>
      getUtf8ByteLength({
        config_mode: draftMode,
        core_type: draftCoreType,
        core_config: draftCoreConfig,
        config_template: draftMode === 'managed' ? undefined : draftTemplate,
      }),
    [draftMode, draftCoreType, draftCoreConfig, draftTemplate],
  );
  const bodyOverBudget = totalBodyBytes > MAX_JSON_BODY_BYTES || coreConfigBytes > MAX_JSON_BODY_BYTES;
  const anyOverBudget = templateOverBudget || bodyOverBudget;

  const activeCoreSpec = useMemo(
    () => (coresQuery.data?.items ?? []).find((c) => c.type === draftCoreType),
    [coresQuery.data, draftCoreType],
  );

  const activeRawObjects = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.objects : {}),
    [fieldRawDrafts, nodeId],
  );
  const activeRawArrays = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.arrays : {}),
    [fieldRawDrafts, nodeId],
  );
  const activeRawIntegers = useMemo(
    () => (fieldRawDrafts?.nodeId === nodeId ? fieldRawDrafts.integers : {}),
    [fieldRawDrafts, nodeId],
  );

  const objectFieldErrors = useMemo(() => {
    const errs: Record<string, string> = {};
    for (const field of activeCoreSpec?.fields ?? []) {
      if (field.type !== 'object') continue;
      const raw = activeRawObjects[field.name];
      if (raw === undefined || raw.trim() === '') continue;
      try {
        const parsed: unknown = JSON.parse(raw);
        if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
          errs[field.name] = 'Must be a valid JSON object (e.g. {"enabled": true}).';
        }
      } catch {
        errs[field.name] = 'Invalid JSON object syntax.';
      }
    }
    return errs;
  }, [activeCoreSpec, activeRawObjects]);

  const integerFieldErrors = useMemo(() => {
    const errs: Record<string, string> = {};
    for (const field of activeCoreSpec?.fields ?? []) {
      if (field.type !== 'integer') continue;
      const raw = activeRawIntegers[field.name];
      if (raw === undefined) continue;
      const trimmed = raw.trim();
      if (trimmed === '') {
        errs[field.name] = `${field.label} must be a whole integer.`;
        continue;
      }
      if (!/^-?\d+$/.test(trimmed)) {
        errs[field.name] = `${field.label} must be a valid integer (no decimals or scientific notation).`;
        continue;
      }
      const parsed = Number(trimmed);
      if (!Number.isFinite(parsed) || !Number.isSafeInteger(parsed)) {
        errs[field.name] = `${field.label} is outside the safe integer range.`;
      }
    }
    return errs;
  }, [activeCoreSpec, activeRawIntegers]);

  const hasObjectFieldErrors = Object.keys(objectFieldErrors).length > 0;
  const hasIntegerFieldErrors = Object.keys(integerFieldErrors).length > 0;
  const isTemplateEmpty = draftMode !== 'managed' && draftTemplate.trim().length === 0;
  const snapshotHasMaskedCustomTemplate = Boolean(
    snapshot && snapshot.config_mode !== 'managed' && snapshot.secrets_masked,
  );
  const hasRedactedTemplateLock =
    draftMode !== 'managed' && (snapshotHasMaskedCustomTemplate || draftTemplate.includes('[REDACTED]'));
  const configFormat =
    previewResult?.config_format ??
    activeCoreSpec?.config_format ??
    (draftCoreType === 'haproxy' ? 'haproxy' : 'json');

  const rawCandidateText = useMemo(() => {
    if (previewResult) return previewResult.rendered_config;
    if (
      (draftMode === 'raw' || draftMode === 'template') &&
      (isDirty || activeOverrides?.template !== undefined)
    ) {
      return draftTemplate;
    }
    return snapshot?.rendered_config ?? '';
  }, [previewResult, draftMode, isDirty, activeOverrides?.template, draftTemplate, snapshot]);

  const shouldFormatCandidate = draftMode === 'managed' || Boolean(previewResult) || !isDirty;
  const candidateText = useMemo(
    () => (shouldFormatCandidate ? formatConfigForDisplay(rawCandidateText, configFormat) : rawCandidateText),
    [shouldFormatCandidate, rawCandidateText, configFormat],
  );

  const deployedText = useMemo(
    () => formatConfigForDisplay(snapshot?.deployed_config ?? '', configFormat),
    [snapshot?.deployed_config, configFormat],
  );
  const candidateHash = previewResult?.rendered_hash ?? snapshot?.rendered_hash ?? '';
  const deployedHash = snapshot?.deployed_hash ?? '';
  const secretsMasked = previewResult ? previewResult.secrets_masked : (snapshot?.secrets_masked ?? true);

  const diffLines = useMemo(
    () => computeLineDiff(candidateText, deployedText),
    [candidateText, deployedText],
  );
  const sideBySideRows = useMemo(() => buildSideBySideRows(diffLines), [diffLines]);

  const buildPayload = () => ({
    config_mode: draftMode,
    core_type: draftCoreType,
    core_config: draftCoreConfig,
    ...(draftMode === 'managed' ? {} : { config_template: draftTemplate }),
  });

  const handleOperationError = (err: unknown) => {
    if (err instanceof ByteBudgetError) {
      setActionAlert({
        severity: 'error',
        code: 'PAYLOAD_TOO_LARGE',
        message: err.message,
      });
      return;
    }
    if (err instanceof ApiError) {
      setActionAlert({
        severity: 'error',
        code: err.code,
        message: err.error,
      });
      return;
    }
    setActionAlert({
      severity: 'error',
      message: err instanceof Error ? err.message : 'Operation failed.',
    });
  };

  const previewMutation = useMutation({
    mutationFn: () => {
      if (hasRedactedTemplateLock) {
        return Promise.reject(
          new Error('Click Reveal Secrets before previewing masked template/raw configuration.'),
        );
      }
      return nodesApi.previewConfig(nodeId, {
        ...buildPayload(),
        reveal_secrets: revealSecrets,
      });
    },
    onSuccess: (res) => {
      setPreviewResult(res);
      setActionAlert(null);
      toast({
        severity: 'info',
        title: 'Preview rendered',
        description: `Hash ${res.rendered_hash.slice(0, 8)}`,
      });
    },
    onError: handleOperationError,
  });

  const validateMutation = useMutation({
    mutationFn: () => {
      if (hasRedactedTemplateLock) {
        return Promise.reject(
          new Error('Click Reveal Secrets before validating masked template/raw configuration.'),
        );
      }
      return nodesApi.validateConfig(nodeId, { ...buildPayload(), dry_run_agent: true }, true);
    },
    onSuccess: (res) => {
      setValidationResult(res);
      if (!res.valid || res.agent_valid === false) {
        const details = [
          ...(res.errors ?? []),
          ...(res.agent_error ? [`Agent dry-run: ${res.agent_error}`] : []),
        ].join(' · ');
        setActionAlert({
          severity: 'error',
          code: 'VALIDATION_FAILED',
          message: details || 'Configuration failed validation.',
        });
      } else {
        setActionAlert({
          severity: 'success',
          message: res.warnings?.length
            ? `Validation passed with warnings: ${res.warnings.join(' · ')}`
            : 'Configuration validated cleanly (control-plane + agent dry-run).',
        });
      }
    },
    onError: handleOperationError,
  });

  const saveMutation = useMutation({
    mutationFn: (apply: boolean) => {
      if (hasRedactedTemplateLock) {
        return Promise.reject(
          new Error('Click Reveal Secrets before saving masked template/raw configuration.'),
        );
      }
      return nodesApi.updateConfig(nodeId, {
        ...buildPayload(),
        apply,
      });
    },
    onSuccess: (res, apply) => {
      setPreviewResult(null);
      setDraftOverrides(null);
      setFieldRawDrafts(null);
      dirtyGuard.clearRemoteUpdate();
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });

      if (apply && !res.applied) {
        setActionAlert({
          severity: 'warning',
          code: 'APPLY_DEFERRED',
          message:
            res.apply_error ||
            'Configuration was saved in the control-plane database, but applying to the live agent failed.',
          canRetrySync: true,
        });
        return;
      }

      setActionAlert(null);
      toast({
        severity: 'success',
        title: apply ? 'Configuration saved & applied' : 'Configuration saved (pending sync)',
        description: `Rendered hash ${res.rendered_hash.slice(0, 8)}`,
      });
    },
    onError: handleOperationError,
  });

  const retrySyncMutation = useMutation({
    mutationFn: () => nodesApi.sync(nodeId),
    onSuccess: (res) => {
      setActionAlert(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(nodeId) });
      toast({
        severity: 'success',
        title: 'Node synced cleanly',
        description: `Deployed hash ${res.config_hash.slice(0, 8)}`,
      });
    },
    onError: handleOperationError,
  });

  const resetMutation = useMutation({
    mutationFn: () => nodesApi.resetConfig(nodeId, { apply: true }),
    onSuccess: (res) => {
      setResetConfirmOpen(false);
      setPreviewResult(null);
      setDraftOverrides(null);
      setFieldRawDrafts(null);
      dirtyGuard.clearRemoteUpdate();
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.detail(nodeId) });

      if (!res.applied) {
        setActionAlert({
          severity: 'warning',
          code: 'APPLY_DEFERRED',
          message: res.apply_error || 'Reset to managed mode saved in database, but live agent sync failed.',
          canRetrySync: true,
        });
        return;
      }

      setActionAlert(null);
      toast({ severity: 'success', title: 'Reset to Managed configuration' });
    },
    onError: (err) => {
      setResetConfirmOpen(false);
      handleOperationError(err);
    },
  });

  const handleLeftScroll = (event: UIEvent<HTMLDivElement>) => {
    if (syncingScrollRef.current) return;
    const other = rightPaneRef.current;
    if (!other) return;
    syncingScrollRef.current = true;
    other.scrollTop = event.currentTarget.scrollTop;
    requestAnimationFrame(() => {
      syncingScrollRef.current = false;
    });
  };

  const handleRightScroll = (event: UIEvent<HTMLDivElement>) => {
    if (syncingScrollRef.current) return;
    const other = leftPaneRef.current;
    if (!other) return;
    syncingScrollRef.current = true;
    other.scrollTop = event.currentTarget.scrollTop;
    requestAnimationFrame(() => {
      syncingScrollRef.current = false;
    });
  };

  const handleCopyCandidate = async () => {
    if (!candidateText) return;
    try {
      await navigator.clipboard.writeText(candidateText);
      toast({
        severity: secretsMasked ? 'warning' : 'success',
        title: secretsMasked ? 'Copied with [REDACTED] placeholders' : 'Rendered config copied',
        description: secretsMasked
          ? 'Reveal secrets first if you need raw private keys or UUIDs.'
          : undefined,
      });
    } catch {
      toast({ severity: 'error', title: 'Clipboard unavailable' });
    }
  };

  const handleDriverFieldChange = (field: CoreFieldMetadataDTO, rawVal: unknown) => {
    setDraftCoreConfig((prev) => ({
      ...prev,
      [field.name]: rawVal,
    }));
  };

  const handleObjectFieldChange = (field: CoreFieldMetadataDTO, text: string) => {
    setPreviewResult(null);
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return {
        ...base,
        objects: { ...base.objects, [field.name]: text },
      };
    });
    if (text.trim() === '') {
      setDraftCoreConfig((prev) => {
        const next = { ...prev };
        delete next[field.name];
        return next;
      });
      return;
    }
    try {
      const parsed: unknown = JSON.parse(text);
      if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
        setDraftCoreConfig((prev) => ({
          ...prev,
          [field.name]: parsed,
        }));
      }
    } catch {
      // Inline error surfaces via objectFieldErrors and blocks Preview/Validate/Save
    }
  };

  const handleStringArrayFieldChange = (field: CoreFieldMetadataDTO, text: string) => {
    setPreviewResult(null);
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return {
        ...base,
        arrays: { ...base.arrays, [field.name]: text },
      };
    });
    const parsedItems = text
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    setDraftCoreConfig((prev) => ({
      ...prev,
      [field.name]: parsedItems,
    }));
  };

  const handleIntegerFieldChange = (field: CoreFieldMetadataDTO, text: string) => {
    setPreviewResult(null);
    setFieldRawDrafts((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId, objects: {}, arrays: {}, integers: {} };
      return {
        ...base,
        integers: { ...base.integers, [field.name]: text },
      };
    });
    const trimmed = text.trim();
    if (!/^-?\d+$/.test(trimmed)) {
      return;
    }
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed) || !Number.isSafeInteger(parsed)) {
      return;
    }
    handleDriverFieldChange(field, parsed);
  };

  if (configQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="card" />
      </div>
    );
  }

  if (configQuery.isError) {
    return (
      <InlineAlertBanner
        severity="error"
        message={
          configQuery.error instanceof Error ? configQuery.error.message : 'Failed to load node config.'
        }
        action={{ label: 'Retry', onClick: () => void configQuery.refetch() }}
      />
    );
  }

  const syncVariant = actionAlert?.canRetrySync
    ? 'apply_error'
    : snapshot?.in_sync && !isDirty
      ? 'in_sync'
      : 'drifted';

  const currentTransport = (draftCoreConfig.client_transport as ClientTransport | undefined) ?? 'xhttp';

  return (
    <div className="flex flex-col gap-4">
      {/* Mode + Core + Client Transport Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2">
            <span className="type-meta text-[#8B8FA3]">Mode:</span>
            <div
              role="group"
              aria-label="Configuration mode"
              className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
            >
              {(['managed', 'template', 'raw'] as const).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  aria-pressed={draftMode === mode}
                  onClick={() => setDraftMode(mode)}
                  className={cn(
                    'h-7 rounded-full px-3 text-[0.75rem] font-medium capitalize',
                    draftMode === mode
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
                  )}
                >
                  {mode}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-2">
            <span className="type-meta text-[#8B8FA3]">Core:</span>
            <div
              role="group"
              aria-label="Core driver"
              className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
            >
              {(['xray', 'haproxy'] as const).map((ct) => (
                <button
                  key={ct}
                  type="button"
                  aria-pressed={draftCoreType === ct}
                  onClick={() => setDraftCoreType(ct)}
                  className={cn(
                    'h-7 rounded-full px-3 text-[0.75rem] font-medium',
                    draftCoreType === ct
                      ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                      : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
                  )}
                >
                  {ct === 'xray' ? 'Xray' : 'HAProxy'}
                </button>
              ))}
            </div>
          </div>

          {draftCoreType === 'xray' ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="type-meta text-[#8B8FA3]">Client Transport:</span>
              <div
                role="group"
                aria-label="Client transport"
                className="inline-flex flex-wrap items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
              >
                {CLIENT_TRANSPORTS.map((tr) => (
                  <button
                    key={tr}
                    type="button"
                    aria-pressed={currentTransport === tr}
                    onClick={() => setDraftCoreConfig((prev) => ({ ...prev, client_transport: tr }))}
                    className={cn(
                      'h-7 rounded-full px-2.5 text-[0.75rem] font-medium',
                      currentTransport === tr
                        ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                        : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
                    )}
                  >
                    {tr}
                  </button>
                ))}
              </div>
            </div>
          ) : null}
        </div>

        {(activeCoreSpec?.fields.length ?? 0) > 0 ? (
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={showDriverFields}
            onClick={() => setShowDriverFields((prev) => !prev)}
          >
            {showDriverFields ? 'Hide Core Fields' : `Core Fields (${activeCoreSpec?.fields.length ?? 0})`}
          </Button>
        ) : null}
      </div>

      {/* Warning banners: SSE remote update while dirty, Reveal Secrets, Action Errors/Applied False */}
      {dirtyGuard.hasRemoteUpdate ? (
        <InlineAlertBanner
          severity="warning"
          code="REMOTE_UPDATE"
          message="Node status updated on the control plane while you have unsaved local edits. Your draft has not been overwritten."
          action={{
            label: 'Reload Latest',
            onClick: () => {
              dirtyGuard.clearRemoteUpdate();
              setDraftOverrides(null);
              setFieldRawDrafts(null);
              setPreviewResult(null);
              setValidationResult(null);
              void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.config(nodeId, revealSecrets) });
            },
          }}
        />
      ) : null}

      {revealSecrets ? (
        <InlineAlertBanner
          severity="warning"
          code="SECRETS_REVEALED"
          message="Secret-Reveal active for this session only (audit-logged). Do not share or screenshot raw private keys."
        />
      ) : null}

      {actionAlert ? (
        <InlineAlertBanner
          severity={actionAlert.severity}
          code={actionAlert.code}
          message={actionAlert.message}
          action={
            actionAlert.canRetrySync
              ? {
                  label: 'Retry Sync',
                  loading: retrySyncMutation.isPending,
                  onClick: () => retrySyncMutation.mutate(),
                }
              : undefined
          }
        />
      ) : null}

      {templateOverBudget || bodyOverBudget ? (
        <InlineAlertBanner
          severity="error"
          code="BYTE_BUDGET_EXCEEDED"
          message={
            templateOverBudget
              ? `Config template exceeds 256 KiB (${formatByteBudget(templateBytes, MAX_TEMPLATE_BYTES)}). Trim template before previewing or saving.`
              : `Payload exceeds 1 MiB (${formatByteBudget(totalBodyBytes, MAX_JSON_BODY_BYTES)}).`
          }
        />
      ) : null}

      {hasObjectFieldErrors ? (
        <InlineAlertBanner
          severity="error"
          code="INVALID_CORE_FIELD_JSON"
          message={`Fix invalid JSON in Core Fields (${Object.keys(objectFieldErrors).join(', ')}) before previewing, validating, or saving.`}
        />
      ) : null}

      {hasIntegerFieldErrors ? (
        <InlineAlertBanner
          severity="error"
          code="INVALID_CORE_FIELD_INTEGER"
          message={`Fix invalid integer values in Core Fields (${Object.keys(integerFieldErrors).join(', ')}) before previewing, validating, or saving.`}
        />
      ) : null}

      {hasRedactedTemplateLock ? (
        <InlineAlertBanner
          severity="warning"
          code="SECRETS_REDACTED"
          message={
            snapshotHasMaskedCustomTemplate
              ? 'Custom template/raw secrets are masked ([REDACTED]). Click Reveal Secrets before previewing, validating, or saving so stored secrets are not overwritten.'
              : 'Config buffer contains [REDACTED] placeholders. Click Reveal Secrets or replace all [REDACTED] placeholders before previewing, validating, or saving.'
          }
        />
      ) : null}

      {isTemplateEmpty ? (
        <InlineAlertBanner
          severity="error"
          code="EMPTY_CONFIG_TEMPLATE"
          message={`Config ${draftMode === 'raw' ? 'content' : 'template'} is required when config_mode is "${draftMode}". Enter non-empty ${draftMode} content before previewing, validating, or saving.`}
        />
      ) : null}

      {/* Dynamic Core Driver Fields from GET /api/v1/cores */}
      {showDriverFields && activeCoreSpec ? (
        <div className="waygate-card grid grid-cols-1 gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4 md:grid-cols-2 lg:grid-cols-3">
          {activeCoreSpec.fields.map((field) => {
            const val = draftCoreConfig[field.name] ?? field.default ?? '';
            const fieldId = `core-field-${field.name}`;

            if (field.type === 'boolean') {
              return (
                <label
                  key={field.name}
                  htmlFor={fieldId}
                  className="flex cursor-pointer items-center justify-between gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2.5"
                >
                  <span className="flex flex-col">
                    <span className="type-table text-[#F8FAFC]">{field.label}</span>
                    {field.description ? (
                      <span className="type-meta text-[#8B8FA3]">{field.description}</span>
                    ) : null}
                  </span>
                  <input
                    id={fieldId}
                    type="checkbox"
                    checked={Boolean(val)}
                    onChange={(e) => handleDriverFieldChange(field, e.target.checked)}
                    className="size-4 accent-[#7B61FF]"
                  />
                </label>
              );
            }

            if (field.options && field.options.length > 0) {
              return (
                <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
                  <Select
                    id={fieldId}
                    value={String(val)}
                    onChange={(e) => handleDriverFieldChange(field, e.target.value)}
                  >
                    {field.options.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </Select>
                </FormField>
              );
            }

            if (field.type === 'object') {
              const rawObjStr =
                activeRawObjects[field.name] !== undefined
                  ? activeRawObjects[field.name]!
                  : val && typeof val === 'object' && !Array.isArray(val)
                    ? JSON.stringify(val)
                    : '';
              const objError = objectFieldErrors[field.name];
              return (
                <FormField
                  key={field.name}
                  id={fieldId}
                  label={field.label}
                  helperText={field.description}
                  error={objError}
                >
                  <TextInput
                    id={fieldId}
                    type="text"
                    monospace
                    hasError={Boolean(objError)}
                    value={rawObjStr}
                    onChange={(e) => handleObjectFieldChange(field, e.target.value)}
                  />
                </FormField>
              );
            }

            if (field.type === 'string_array') {
              const rawArrStr =
                activeRawArrays[field.name] !== undefined
                  ? activeRawArrays[field.name]!
                  : Array.isArray(val)
                    ? val.join(', ')
                    : typeof val === 'string'
                      ? val
                      : '';
              return (
                <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
                  <TextInput
                    id={fieldId}
                    type="text"
                    monospace
                    value={rawArrStr}
                    onChange={(e) => handleStringArrayFieldChange(field, e.target.value)}
                  />
                </FormField>
              );
            }

            if (field.type === 'integer') {
              const rawIntStr =
                activeRawIntegers[field.name] !== undefined
                  ? activeRawIntegers[field.name]!
                  : val === undefined || val === null
                    ? ''
                    : String(val);
              const intError = integerFieldErrors[field.name];
              return (
                <FormField
                  key={field.name}
                  id={fieldId}
                  label={field.label}
                  helperText={field.description}
                  error={intError}
                >
                  <TextInput
                    id={fieldId}
                    type="text"
                    inputMode="numeric"
                    monospace
                    hasError={Boolean(intError)}
                    value={rawIntStr}
                    onChange={(e) => handleIntegerFieldChange(field, e.target.value)}
                  />
                </FormField>
              );
            }

            return (
              <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
                <TextInput
                  id={fieldId}
                  type="text"
                  monospace
                  value={String(val)}
                  onChange={(e) => handleDriverFieldChange(field, e.target.value)}
                />
              </FormField>
            );
          })}
        </div>
      ) : null}

      {/* Editable Template / Raw Buffer when in template or raw mode */}
      {draftMode === 'template' || draftMode === 'raw' ? (
        <div className="waygate-card flex flex-col gap-2 rounded-[16px] border border-white/8 bg-[#111118] p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="workbench-template-editor" className="type-table text-[#F8FAFC]">
              {draftMode === 'template'
                ? 'Config Template Buffer (Go template / JSON)'
                : 'Raw Core Config Buffer'}
            </label>
            <span className={cn('type-mono-sm', templateOverBudget ? 'text-[#F87171]' : 'text-[#34D399]')}>
              Template: {formatByteBudget(templateBytes, MAX_TEMPLATE_BYTES)}
            </span>
          </div>
          <p className="type-meta md:hidden text-[#FBBF24]">
            Caution: Raw and template editing on narrow viewports should be verified with Validate (Dry-Run)
            before applying.
          </p>
          <Textarea
            id="workbench-template-editor"
            monospace
            rows={10}
            spellCheck={false}
            hasError={templateOverBudget || isTemplateEmpty}
            value={draftTemplate}
            onChange={(e) => setDraftTemplate(e.target.value)}
            placeholder={
              draftMode === 'raw'
                ? 'Paste raw Xray JSON or HAProxy config...'
                : 'Enter Go template overrides or full config template...'
            }
            className="font-mono text-[0.8125rem] leading-relaxed"
          />
        </div>
      ) : null}

      {/* Main CodeDiffWorkbench Card */}
      <div className="waygate-card overflow-hidden rounded-[16px] border border-white/8 bg-[#111118]">
        {/* Header Bar */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/8 bg-[#171721] px-4 py-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className="type-meta text-[#A0A4B8]">Hash Parity:</span>
            <span translate="no" className="type-mono-sm text-[#FBBF24]">
              {candidateHash ? candidateHash.slice(0, 8) : '—'}{' '}
              {candidateHash && deployedHash && candidateHash === deployedHash ? '=' : '≠'}{' '}
              {deployedHash ? deployedHash.slice(0, 8) : '—'}
            </span>
            <StatusBadge variant={syncVariant} size="sm" />
            {validationResult ? (
              <StatusBadge
                tone={validationResult.valid && validationResult.agent_valid !== false ? 'ok' : 'crit'}
                label={
                  validationResult.agent_checked
                    ? validationResult.agent_valid !== false
                      ? 'Agent Dry-Run: Checked'
                      : 'Agent Dry-Run: Failed'
                    : 'Control-Plane Checked'
                }
                size="sm"
              />
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={revealSecrets ? <EyeOff size={14} /> : <EyeOpen size={14} />}
              aria-pressed={revealSecrets}
              onClick={() => {
                const nextReveal = !revealSecrets;
                setPreviewResult(null);
                if (nextReveal && activeOverrides?.template?.includes('[REDACTED]')) {
                  setDraftOverrides((curr) => {
                    if (!curr || curr.nodeId !== nodeId) return curr;
                    const nextOverrides = { ...curr };
                    delete nextOverrides.template;
                    return Object.keys(nextOverrides).length <= 1 ? null : nextOverrides;
                  });
                }
                setRevealSecrets(nextReveal);
              }}
            >
              {revealSecrets ? 'Mask Secrets' : 'Reveal Secrets'}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              leftIcon={<Copy size={14} />}
              onClick={() => void handleCopyCandidate()}
            >
              Copy
            </Button>
          </div>
        </div>

        {/* Tablet/Mobile Pane Switcher (< 1280px) */}
        <div className="flex items-center gap-1 border-b border-white/6 bg-[#0E0E15] px-4 py-2 xl:hidden">
          {(
            [
              { id: 'candidate', label: 'Candidate / Editor' },
              { id: 'deployed', label: 'Live Deployed' },
              { id: 'unified', label: 'Unified Diff' },
            ] as const
          ).map((tab) => (
            <button
              key={tab.id}
              type="button"
              aria-pressed={mobilePane === tab.id}
              onClick={() => setMobilePane(tab.id)}
              className={cn(
                'h-7 rounded-full px-3 text-[0.75rem] font-medium',
                mobilePane === tab.id
                  ? 'waygate-pill-active border border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {tab.label}
            </button>
          ))}
        </div>

        {/* Desktop Side-by-Side Flat #0D0D14 Monospace Panes */}
        <div className="hidden grid-cols-2 gap-3 p-4 xl:grid">
          {/* Left: Rendered Candidate */}
          <div className="flex min-w-0 flex-col overflow-hidden rounded-[12px] border border-white/8 bg-[#0D0D14]">
            <div className="flex items-center justify-between border-b border-white/6 px-3.5 py-2">
              <span translate="no" className="type-mono-sm text-[#F8FAFC]">
                Rendered · sha256:{candidateHash ? candidateHash.slice(0, 8) : 'pending'}
              </span>
              {secretsMasked ? (
                <span className="type-mono-sm rounded-[6px] bg-[#272038] px-2 py-0.5 text-[#FBBF24]">
                  [REDACTED]
                </span>
              ) : null}
            </div>
            <div
              ref={leftPaneRef}
              onScroll={handleLeftScroll}
              className="max-h-[420px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6"
            >
              {sideBySideRows.map((row, idx) => (
                <div
                  key={`l-${idx}`}
                  className={cn(
                    'flex min-w-max items-baseline px-3',
                    row.leftType === 'add' ? 'border-l-2 border-[#34D399]' : 'border-l-2 border-transparent',
                  )}
                  style={row.leftType === 'add' ? { backgroundColor: 'var(--diff-add-bg)' } : undefined}
                >
                  <span className="w-8 shrink-0 pr-2 text-right text-[#626780] select-none">
                    {row.leftLineNo !== null ? String(row.leftLineNo).padStart(2, '0') : ''}
                  </span>
                  <span
                    className={cn(
                      'w-4 shrink-0 select-none',
                      row.leftType === 'add' ? 'text-[#34D399]' : 'text-transparent',
                    )}
                  >
                    {row.leftType === 'add' ? '+' : ' '}
                  </span>
                  <pre translate="no" className="m-0 whitespace-pre text-[#F8FAFC]">
                    {row.leftType === 'empty'
                      ? ' '
                      : renderSyntaxTokens(tokenizeConfigLine(row.leftText, configFormat))}
                  </pre>
                </div>
              ))}
            </div>
          </div>

          {/* Right: Live Deployed */}
          <div className="flex min-w-0 flex-col overflow-hidden rounded-[12px] border border-white/8 bg-[#0D0D14]">
            <div className="flex items-center justify-between border-b border-white/6 px-3.5 py-2">
              <span translate="no" className="type-mono-sm text-[#F8FAFC]">
                Live Deployed {agentAddr} · sha256:{deployedHash ? deployedHash.slice(0, 8) : 'none'}
              </span>
            </div>
            {snapshot?.deployed_fetch_error ? (
              <div className="p-3">
                <InlineAlertBanner
                  severity="warning"
                  code="DEPLOYED_FETCH_FAILED"
                  message={snapshot.deployed_fetch_error}
                />
              </div>
            ) : (
              <div
                ref={rightPaneRef}
                onScroll={handleRightScroll}
                className="max-h-[420px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6"
              >
                {sideBySideRows.map((row, idx) => (
                  <div
                    key={`r-${idx}`}
                    className={cn(
                      'flex min-w-max items-baseline px-3',
                      row.rightType === 'del'
                        ? 'border-l-2 border-[#F87171]'
                        : 'border-l-2 border-transparent',
                    )}
                    style={row.rightType === 'del' ? { backgroundColor: 'var(--diff-del-bg)' } : undefined}
                  >
                    <span className="w-8 shrink-0 pr-2 text-right text-[#626780] select-none">
                      {row.rightLineNo !== null ? String(row.rightLineNo).padStart(2, '0') : ''}
                    </span>
                    <span
                      className={cn(
                        'w-4 shrink-0 select-none',
                        row.rightType === 'del' ? 'text-[#F87171]' : 'text-transparent',
                      )}
                    >
                      {row.rightType === 'del' ? '-' : ' '}
                    </span>
                    <pre translate="no" className="m-0 whitespace-pre text-[#F8FAFC]">
                      {row.rightType === 'empty'
                        ? ' '
                        : renderSyntaxTokens(tokenizeConfigLine(row.rightText, configFormat))}
                    </pre>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* Tablet/Mobile Single-Pane View (< 1280px) */}
        <div className="p-4 xl:hidden">
          <div className="overflow-hidden rounded-[12px] border border-white/8 bg-[#0D0D14]">
            {mobilePane === 'deployed' && snapshot?.deployed_fetch_error ? (
              <div className="p-3">
                <InlineAlertBanner
                  severity="warning"
                  code="DEPLOYED_FETCH_FAILED"
                  message={snapshot.deployed_fetch_error}
                />
              </div>
            ) : (
              <div className="max-h-[380px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6">
                {mobilePane === 'unified'
                  ? diffLines.map((line, idx) => (
                      <div
                        key={`u-${idx}`}
                        className={cn(
                          'flex min-w-max items-baseline px-3',
                          line.type === 'add'
                            ? 'border-l-2 border-[#34D399]'
                            : line.type === 'del'
                              ? 'border-l-2 border-[#F87171]'
                              : 'border-l-2 border-transparent',
                        )}
                        style={
                          line.type === 'add'
                            ? { backgroundColor: 'var(--diff-add-bg)' }
                            : line.type === 'del'
                              ? { backgroundColor: 'var(--diff-del-bg)' }
                              : undefined
                        }
                      >
                        <span className="w-8 shrink-0 pr-2 text-right text-[#626780] select-none">
                          {String(line.candidateLineNo ?? line.deployedLineNo ?? '').padStart(2, '0')}
                        </span>
                        <span
                          className={cn(
                            'w-4 shrink-0 select-none',
                            line.type === 'add'
                              ? 'text-[#34D399]'
                              : line.type === 'del'
                                ? 'text-[#F87171]'
                                : 'text-transparent',
                          )}
                        >
                          {line.type === 'add' ? '+' : line.type === 'del' ? '-' : ' '}
                        </span>
                        <pre translate="no" className="m-0 whitespace-pre text-[#F8FAFC]">
                          {renderSyntaxTokens(tokenizeConfigLine(line.text, configFormat))}
                        </pre>
                      </div>
                    ))
                  : (mobilePane === 'candidate' ? candidateText : deployedText)
                      .split('\n')
                      .map((line, idx) => (
                        <div key={`m-${idx}`} className="flex min-w-max items-baseline px-3">
                          <span className="w-8 shrink-0 pr-2 text-right text-[#626780] select-none">
                            {String(idx + 1).padStart(2, '0')}
                          </span>
                          <pre translate="no" className="m-0 whitespace-pre text-[#F8FAFC]">
                            {renderSyntaxTokens(tokenizeConfigLine(line, configFormat))}
                          </pre>
                        </div>
                      ))}
              </div>
            )}
          </div>
        </div>

        {/* Footer Action Bar */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-white/8 bg-[#171721] px-4 py-3">
          <div className="flex flex-wrap items-center gap-3">
            <span className={cn('type-mono-sm', anyOverBudget ? 'text-[#F87171]' : 'text-[#34D399]')}>
              Payload:{' '}
              {draftMode === 'managed'
                ? formatByteBudget(totalBodyBytes, MAX_JSON_BODY_BYTES)
                : formatByteBudget(templateBytes, MAX_TEMPLATE_BYTES)}
            </span>
            {isDirty ? (
              <span className="type-mono-sm rounded-full bg-[#2D2514] px-2 py-0.5 text-[#FBBF24]">
                Unsaved Draft
              </span>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              leftIcon={<Rollback size={14} />}
              disabled={draftMode === 'managed' && !snapshot?.config_template}
              onClick={() => setResetConfirmOpen(true)}
            >
              Reset to Managed
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={
                anyOverBudget ||
                hasObjectFieldErrors ||
                hasIntegerFieldErrors ||
                isTemplateEmpty ||
                hasRedactedTemplateLock
              }
              loading={previewMutation.isPending}
              onClick={() => previewMutation.mutate()}
            >
              Preview
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={
                anyOverBudget ||
                hasObjectFieldErrors ||
                hasIntegerFieldErrors ||
                isTemplateEmpty ||
                hasRedactedTemplateLock
              }
              loading={validateMutation.isPending}
              onClick={() => validateMutation.mutate()}
            >
              Validate (Dry-Run)
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={
                anyOverBudget ||
                hasObjectFieldErrors ||
                hasIntegerFieldErrors ||
                isTemplateEmpty ||
                hasRedactedTemplateLock
              }
              loading={saveMutation.isPending}
              onClick={() => saveMutation.mutate(false)}
            >
              Save Only
            </Button>
            <Button
              variant="primary"
              size="sm"
              leftIcon={<StatusOk size={14} />}
              disabled={
                anyOverBudget ||
                hasObjectFieldErrors ||
                hasIntegerFieldErrors ||
                isTemplateEmpty ||
                hasRedactedTemplateLock
              }
              loading={saveMutation.isPending}
              onClick={() => saveMutation.mutate(true)}
            >
              Save &amp; Apply
            </Button>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={resetConfirmOpen}
        onOpenChange={setResetConfirmOpen}
        variant="destructive"
        title="Reset to Managed Configuration?"
        description="This clears custom template/raw overrides and restores control-plane managed config rendering, then applies to the node agent."
        confirmLabel="Reset & Apply"
        loading={resetMutation.isPending}
        onConfirm={() => resetMutation.mutate()}
      />
    </div>
  );
}
