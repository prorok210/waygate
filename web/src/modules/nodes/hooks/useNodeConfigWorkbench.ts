import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { MAX_JSON_BODY_BYTES, MAX_TEMPLATE_BYTES, getUtf8ByteLength } from '@/api/client';
import type {
  NodeConfigMode,
  NodeConfigPreviewDTO,
  NodeConfigSnapshotDTO,
  NodeConfigValidationDTO,
  NodeDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { nodesKeys, nodesQueries } from '../api/nodes.queries';
import {
  buildSideBySideRows,
  computeLineDiff,
  countDiffChanges,
  formatConfigForDisplay,
  stableJson,
} from '../model/configSyntax';
import {
  cloneConfigObject,
  formatJsonText,
  hasRedactedSecrets,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveRenderedFilename,
  stringifyCoreConfig,
} from '../model/nodeCoreModel';
import { useWorkbenchFieldDrafts } from './useWorkbenchFieldDrafts';
import { useWorkbenchMutations, type WorkbenchActionAlert } from './useWorkbenchMutations';

export type { WorkbenchActionAlert };
export type WorkbenchViewTab = 'form' | 'json' | 'diff';

export interface UseNodeConfigWorkbenchOptions {
  nodeId: number;
  node?: NodeDTO;
  onDirtyChange?: (dirty: boolean) => void;
}

export function useNodeConfigWorkbench({ nodeId, node, onDirtyChange }: UseNodeConfigWorkbenchOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [revealSecrets, setRevealSecrets] = useState(false);
  const [selectedView, setSelectedView] = useState<WorkbenchViewTab | null>(null);
  const [showDriverFields, setShowDriverFields] = useState(false);
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false);
  const [managedJsonText, setManagedJsonText] = useState<string | null>(null);

  const [draftOverrides, setDraftOverrides] = useState<{
    nodeId: number;
    mode?: NodeConfigMode;
    coreType?: string;
    coreConfig?: Record<string, unknown>;
    template?: string;
  } | null>(null);

  const [previewResult, setPreviewResult] = useState<NodeConfigPreviewDTO | null>(null);
  const [validationResult, setValidationResult] = useState<NodeConfigValidationDTO | null>(null);

  const configQuery = useQuery(nodesQueries.config(nodeId, revealSecrets));
  const coresQuery = useQuery(nodesQueries.cores());

  const snapshot: NodeConfigSnapshotDTO | undefined = configQuery.data;
  const cores = useMemo(() => coresQuery.data?.items ?? [], [coresQuery.data]);

  const activeOverrides = draftOverrides?.nodeId === nodeId ? draftOverrides : null;
  const draftMode: NodeConfigMode = activeOverrides?.mode ?? snapshot?.config_mode ?? 'managed';
  const draftCoreType: string = activeOverrides?.coreType ?? snapshot?.core_type ?? node?.core_type ?? 'xray';
  const draftCoreConfig: Record<string, unknown> = useMemo(
    () => activeOverrides?.coreConfig ?? snapshot?.core_config ?? {},
    [activeOverrides?.coreConfig, snapshot?.core_config],
  );
  const draftTemplate: string = activeOverrides?.template ?? snapshot?.config_template ?? '';
  const rawView = selectedView ?? (draftMode === 'managed' ? 'form' : 'json');
  const activeView: WorkbenchViewTab = draftMode !== 'managed' && rawView === 'form' ? 'json' : rawView;
  const activeCoreSpec = useMemo(() => cores.find((c) => c.type === draftCoreType), [cores, draftCoreType]);

  const setDraftCoreConfig = (updater: (prev: Record<string, unknown>) => Record<string, unknown>) => {
    setPreviewResult(null);
    setManagedJsonText(null);
    setDraftOverrides((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId };
      const currentConfig = base.coreConfig ?? snapshot?.core_config ?? {};
      return { ...base, nodeId, coreConfig: updater(currentConfig) };
    });
  };

  const fieldDrafts = useWorkbenchFieldDrafts({
    nodeId,
    activeCoreSpec,
    onClearPreview: () => setPreviewResult(null),
    onUpdateCoreConfig: setDraftCoreConfig,
  });

  const setDraftMode = (mode: NodeConfigMode) => {
    setPreviewResult(null);
    setManagedJsonText(null);
    setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, mode }));
    if (mode === 'managed') {
      setSelectedView('form');
    } else {
      setSelectedView('json');
    }
  };

  const setDraftCoreType = (coreType: string) => {
    if (coreType === draftCoreType) return;
    setPreviewResult(null);
    setValidationResult(null);
    fieldDrafts.clearFieldRawDrafts();
    setManagedJsonText(null);
    const targetSpec = cores.find((c) => c.type === coreType);
    const nextCoreConfig: Record<string, unknown> =
      snapshot && coreType === snapshot.core_type
        ? cloneConfigObject(snapshot.core_config)
        : cloneConfigObject(targetSpec?.default_config);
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

  const effectiveManagedJsonText = managedJsonText ?? stringifyCoreConfig(draftCoreConfig);
  const managedJsonParse = useMemo(
    () =>
      draftMode === 'managed' && managedJsonText !== null
        ? parseCoreConfigJsonText(managedJsonText)
        : { ok: true },
    [draftMode, managedJsonText],
  );
  const managedJsonError =
    draftMode === 'managed' && !managedJsonParse.ok ? (managedJsonParse.error ?? 'Invalid JSON') : null;

  const isJsonEditor = isJsonEditorMode(draftCoreType, draftMode, cores);
  const templateJsonParse = useMemo(() => {
    if (draftMode === 'managed' || !isJsonEditor || !draftTemplate.trim()) return { ok: true };
    return parseCoreConfigJsonText(draftTemplate);
  }, [draftMode, draftTemplate, isJsonEditor]);
  const editorJsonError =
    draftMode === 'managed'
      ? managedJsonError
      : isJsonEditor && !templateJsonParse.ok
        ? (templateJsonParse.error ?? 'Invalid JSON')
        : null;

  const isDirty = useMemo(() => {
    if (!snapshot) return false;
    if (draftMode !== snapshot.config_mode) return true;
    if (draftCoreType !== snapshot.core_type) return true;
    if (draftTemplate !== (snapshot.config_template ?? '')) return true;
    if (managedJsonError !== null) return true;
    return stableJson(draftCoreConfig) !== stableJson(snapshot.core_config);
  }, [snapshot, draftMode, draftCoreType, draftTemplate, managedJsonError, draftCoreConfig]);

  useEffect(() => {
    onDirtyChange?.(isDirty);
  }, [isDirty, onDirtyChange]);

  const dirtyGuard = useDirtyGuard({
    isDirty,
    nodeId,
    message: t('nodes.workbench.dirtyGuardMessage'),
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

  const isTemplateEmpty = draftMode !== 'managed' && draftTemplate.trim().length === 0;
  const snapshotHasMaskedCustomTemplate = Boolean(
    snapshot && snapshot.config_mode !== 'managed' && snapshot.secrets_masked,
  );
  const hasRedactedTemplateLock =
    draftMode !== 'managed' && (snapshotHasMaskedCustomTemplate || hasRedactedSecrets(draftTemplate));

  const configFormat =
    previewResult?.config_format ??
    activeCoreSpec?.config_format ??
    (draftCoreType === 'haproxy' ? 'haproxy' : 'json');
  const renderedFilename = resolveRenderedFilename(draftCoreType, cores);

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
  const diffCounts = useMemo(() => countDiffChanges(diffLines), [diffLines]);
  const sideBySideRows = useMemo(() => buildSideBySideRows(diffLines), [diffLines]);

  const mutations = useWorkbenchMutations({
    nodeId,
    node,
    revealSecrets,
    hasRedactedTemplateLock,
    buildPayload: () => ({
      config_mode: draftMode,
      core_type: draftCoreType,
      core_config: draftCoreConfig,
      ...(draftMode === 'managed' ? {} : { config_template: draftTemplate }),
    }),
    onSetPreviewResult: setPreviewResult,
    onSetValidationResult: setValidationResult,
    onResetDraftState: () => {
      setPreviewResult(null);
      setDraftOverrides(null);
      fieldDrafts.clearFieldRawDrafts();
      setManagedJsonText(null);
      dirtyGuard.clearRemoteUpdate();
    },
    onCloseResetDialog: () => setResetConfirmOpen(false),
    onAppendShortId: (shortId) => {
      setDraftCoreConfig((prev) => {
        const existing = Array.isArray(prev.short_ids)
          ? prev.short_ids.filter((item): item is string => typeof item === 'string')
          : node?.reality_short_id
            ? [node.reality_short_id]
            : [];
        const nextIds = existing.includes(shortId) ? existing : [...existing, shortId];
        return { ...prev, short_ids: nextIds };
      });
    },
  });

  const handleEditorTextChange = (nextText: string) => {
    if (draftMode === 'managed') {
      setPreviewResult(null);
      setManagedJsonText(nextText);
      const parsed = parseCoreConfigJsonText(nextText);
      if (parsed.ok && parsed.value) {
        setDraftOverrides((prev) => ({
          ...(prev?.nodeId === nodeId ? prev : { nodeId }),
          nodeId,
          coreConfig: parsed.value,
        }));
      }
      return;
    }
    setDraftTemplate(nextText);
  };

  const handleFormatJson = () => {
    const source = draftMode === 'managed' ? effectiveManagedJsonText : draftTemplate;
    const result = formatJsonText(source);
    if (!result.ok || result.formatted === undefined) {
      mutations.setActionAlert({
        severity: 'error',
        code: 'INVALID_JSON',
        message: result.error ?? t('nodes.workbench.invalidJson'),
      });
      return;
    }
    mutations.setActionAlert(null);
    if (draftMode === 'managed') {
      setManagedJsonText(result.formatted);
    } else {
      setDraftTemplate(result.formatted);
    }
  };

  const handleToggleRevealSecrets = () => {
    const nextReveal = !revealSecrets;
    setPreviewResult(null);
    if (nextReveal && activeOverrides?.template && hasRedactedSecrets(activeOverrides.template)) {
      setDraftOverrides((curr) => {
        if (!curr || curr.nodeId !== nodeId) return curr;
        const nextOverrides = { ...curr };
        delete nextOverrides.template;
        return Object.keys(nextOverrides).length <= 1 ? null : nextOverrides;
      });
    }
    setRevealSecrets(nextReveal);
  };

  const handleLoadFromRendered = () => {
    const source = formatConfigForDisplay(snapshot?.rendered_config ?? candidateText, configFormat);
    if (source) setDraftTemplate(source);
  };

  const handleCopyCandidate = async () => {
    if (!candidateText) return;
    try {
      await navigator.clipboard.writeText(candidateText);
      toast({
        severity: secretsMasked ? 'warning' : 'success',
        title: secretsMasked ? t('nodes.workbench.copiedMaskedTitle') : t('nodes.workbench.copiedTitle'),
        description: secretsMasked ? t('nodes.workbench.copiedMaskedDescription') : undefined,
      });
    } catch {
      toast({ severity: 'error', title: t('nodes.workbench.clipboardUnavailable') });
    }
  };

  const handleReloadLatest = () => {
    dirtyGuard.clearRemoteUpdate();
    setDraftOverrides(null);
    fieldDrafts.clearFieldRawDrafts();
    setManagedJsonText(null);
    setPreviewResult(null);
    setValidationResult(null);
    void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
  };

  const actionsDisabled =
    anyOverBudget ||
    fieldDrafts.hasObjectFieldErrors ||
    fieldDrafts.hasIntegerFieldErrors ||
    isTemplateEmpty ||
    hasRedactedTemplateLock ||
    managedJsonError !== null;

  return {
    configQuery,
    snapshot,
    cores,
    activeCoreSpec,
    activeView,
    setActiveView: setSelectedView,
    draftMode,
    setDraftMode,
    draftCoreType,
    setDraftCoreType,
    draftCoreConfig,
    setDraftCoreConfig,
    replaceDraftCoreConfig: (next: Record<string, unknown>) => setDraftCoreConfig(() => next),
    draftTemplate,
    effectiveManagedJsonText,
    editorJsonError,
    isJsonEditor,
    handleEditorTextChange,
    handleFormatJson,
    handleLoadFromRendered,
    revealSecrets,
    handleToggleRevealSecrets,
    secretsMasked,
    showDriverFields,
    setShowDriverFields,
    resetConfirmOpen,
    setResetConfirmOpen,
    isDirty,
    dirtyGuard,
    handleReloadLatest,
    validationResult,
    templateBytes,
    maxTemplateBytes: MAX_TEMPLATE_BYTES,
    totalBodyBytes,
    maxBodyBytes: MAX_JSON_BODY_BYTES,
    templateOverBudget,
    bodyOverBudget,
    anyOverBudget,
    isTemplateEmpty,
    snapshotHasMaskedCustomTemplate,
    hasRedactedTemplateLock,
    configFormat,
    renderedFilename,
    candidateText,
    deployedText,
    candidateHash,
    deployedHash,
    diffLines,
    diffCounts,
    sideBySideRows,
    actionsDisabled,
    handleCopyCandidate,
    ...fieldDrafts,
    ...mutations,
  };
}
