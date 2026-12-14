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
import { formatConfigForDisplay, stableJson } from '../model/configSyntax';
import {
  cloneConfigObject,
  formatJsonText,
  hasRedactedSecrets,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveRenderedFilename,
} from '../model/nodeCoreModel';
import {
  appendShortIdToConfig,
  buildWorkbenchDiffState,
  computeWorkbenchBudgets,
  computeWorkbenchDirty,
  findWorkbenchValidationIssue,
  resolveEditorJsonError,
  resolveWorkbenchDriverState,
} from '../model/workbenchValidation';
import { useWorkbenchFieldDrafts } from './useWorkbenchFieldDrafts';
import { useWorkbenchMutations } from './useWorkbenchMutations';

export interface UseNodeConfigWorkbenchOptions {
  nodeId: number;
  node?: NodeDTO;
  initialDriver?: 'xray' | 'haproxy';
  initialMode?: 'managed' | 'raw';
  onDirtyChange?: (dirty: boolean) => void;
  onSaveSuccess?: (applied: boolean) => void;
}

export function useNodeConfigWorkbench({
  nodeId,
  node,
  initialDriver,
  initialMode,
  onDirtyChange,
  onSaveSuccess,
}: UseNodeConfigWorkbenchOptions) {
  const queryClient = useQueryClient();
  const { toast, dismiss } = useToast();
  const { t } = useI18n();

  const [revealSecrets, setRevealSecrets] = useState(false);
  const [diffOpen, setDiffOpen] = useState(false);
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false);
  const [pendingCoreSwitchApply, setPendingCoreSwitchApply] = useState<boolean | null>(null);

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
  const { savedCoreType, isInitialSetup, draftMode, draftCoreType, isCoreChanging } =
    resolveWorkbenchDriverState({
      snapshot,
      nodeCoreType: node?.core_type,
      initialDriver,
      initialMode,
      overrideMode: activeOverrides?.mode,
      overrideCoreType: activeOverrides?.coreType,
    });
  const initialDriverConfig = useMemo(() => {
    if (draftCoreType === savedCoreType) return snapshot?.core_config ?? {};
    return cloneConfigObject(cores.find((c) => c.type === draftCoreType)?.default_config);
  }, [cores, draftCoreType, savedCoreType, snapshot?.core_config]);
  const draftCoreConfig: Record<string, unknown> = useMemo(
    () => activeOverrides?.coreConfig ?? initialDriverConfig,
    [activeOverrides?.coreConfig, initialDriverConfig],
  );
  const activeCoreSpec = useMemo(() => cores.find((c) => c.type === draftCoreType), [cores, draftCoreType]);
  const configFormat =
    previewResult?.config_format ??
    activeCoreSpec?.config_format ??
    (draftCoreType === 'haproxy' ? 'haproxy' : 'json');
  const renderedFilename = resolveRenderedFilename(draftCoreType, cores);

  const hasBuilderEdits = useMemo(
    () => Boolean(snapshot) && stableJson(draftCoreConfig) !== stableJson(snapshot?.core_config),
    [draftCoreConfig, snapshot],
  );

  const rawFallbackText = useMemo(() => {
    if (draftMode !== 'raw') return '';
    if (previewResult?.rendered_config) {
      return formatConfigForDisplay(previewResult.rendered_config, configFormat);
    }
    if ((snapshot?.config_template ?? '').trim().length > 0 && !hasBuilderEdits) return '';
    return formatConfigForDisplay(snapshot?.rendered_config ?? '', configFormat);
  }, [draftMode, previewResult, snapshot, hasBuilderEdits, configFormat]);

  const draftTemplate: string =
    activeOverrides?.template !== undefined
      ? activeOverrides.template
      : previewResult?.rendered_config && draftMode === 'raw'
        ? formatConfigForDisplay(previewResult.rendered_config, configFormat)
        : (snapshot?.config_template ?? '') || rawFallbackText;

  const setDraftCoreConfig = (updater: (prev: Record<string, unknown>) => Record<string, unknown>) => {
    setPreviewResult(null);
    setDraftOverrides((prev) => {
      const base = prev?.nodeId === nodeId ? prev : { nodeId };
      const currentConfig = base.coreConfig ?? initialDriverConfig;
      return { ...base, nodeId, coreConfig: updater(currentConfig), template: undefined };
    });
  };

  const fieldDrafts = useWorkbenchFieldDrafts({
    nodeId,
    activeCoreSpec,
    onClearPreview: () => setPreviewResult(null),
    onUpdateCoreConfig: setDraftCoreConfig,
  });

  const setDraftTemplate = (template: string) => {
    setPreviewResult(null);
    setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, template }));
  };

  const isJsonEditor = isJsonEditorMode(draftCoreType, draftMode, cores);
  const { editorJsonError } = useMemo(
    () =>
      resolveEditorJsonError({
        draftMode,
        managedJsonText: null,
        draftTemplate,
        isJsonEditor,
        parseJson: parseCoreConfigJsonText,
      }),
    [draftMode, draftTemplate, isJsonEditor],
  );

  const isDirty = useMemo(
    () =>
      computeWorkbenchDirty({
        snapshot,
        isInitialSetup,
        draftMode,
        draftCoreType,
        draftTemplate,
        managedJsonError: null,
        draftCoreConfig,
      }),
    [snapshot, isInitialSetup, draftMode, draftCoreType, draftTemplate, draftCoreConfig],
  );

  useEffect(() => {
    onDirtyChange?.(isDirty);
  }, [isDirty, onDirtyChange]);

  const dirtyGuard = useDirtyGuard({
    isDirty,
    nodeId,
    message: t('nodes.workbench.dirtyGuardMessage'),
  });

  const { templateBytes, templateOverBudget, totalBodyBytes, bodyOverBudget, anyOverBudget } = useMemo(
    () =>
      computeWorkbenchBudgets({
        draftMode,
        draftCoreType,
        draftCoreConfig,
        draftTemplate,
        maxTemplateBytes: MAX_TEMPLATE_BYTES,
        maxBodyBytes: MAX_JSON_BODY_BYTES,
        getByteLength: getUtf8ByteLength,
      }),
    [draftMode, draftCoreType, draftCoreConfig, draftTemplate],
  );

  const isTemplateEmpty = draftMode !== 'managed' && draftTemplate.trim().length === 0;
  const snapshotHasMaskedCustomTemplate = Boolean(
    snapshot && snapshot.config_mode !== 'managed' && snapshot.secrets_masked,
  );
  const hasRedactedTemplateLock =
    draftMode !== 'managed' && (snapshotHasMaskedCustomTemplate || hasRedactedSecrets(draftTemplate));

  const diffState = useMemo(
    () =>
      buildWorkbenchDiffState({
        snapshot,
        previewResult,
        draftMode,
        draftTemplate,
        hasTemplateOverride: activeOverrides?.template !== undefined,
        isDirty,
        configFormat,
      }),
    [snapshot, previewResult, draftMode, draftTemplate, activeOverrides?.template, isDirty, configFormat],
  );
  const { candidateText, secretsMasked } = diffState;

  const handleToggleRevealSecrets = () => {
    const nextReveal = !revealSecrets;
    setPreviewResult(null);
    if (nextReveal && activeOverrides?.template && hasRedactedSecrets(activeOverrides.template)) {
      setDraftOverrides((curr) => {
        if (!curr || curr.nodeId !== nodeId) return curr;
        const { template: _drop, ...rest } = curr;
        void _drop;
        return Object.keys(rest).length <= 1 ? null : rest;
      });
    }
    setRevealSecrets(nextReveal);
    dismiss('workbench-secrets-masked');
    if (nextReveal) {
      toast({
        id: 'workbench-secrets-revealed',
        severity: 'warning',
        title: t('nodes.workbench.secretsRevealedTitle'),
        description: t('nodes.workbench.secretsRevealedMessage'),
      });
    } else {
      dismiss('workbench-secrets-revealed');
    }
  };

  const validateBeforeAction = (): boolean => {
    const issue = findWorkbenchValidationIssue(
      {
        draftMode,
        isTemplateEmpty,
        editorJsonError,
        templateOverBudget,
        bodyOverBudget,
        templateBytes,
        maxTemplateBytes: MAX_TEMPLATE_BYTES,
        totalBodyBytes,
        maxBodyBytes: MAX_JSON_BODY_BYTES,
        objectFieldErrors: fieldDrafts.objectFieldErrors,
        integerFieldErrors: fieldDrafts.integerFieldErrors,
        hasRedactedTemplateLock,
        snapshotHasMaskedCustomTemplate,
      },
      t,
    );
    if (!issue) return true;
    toast({
      id: issue.offerRevealSecrets ? 'workbench-secrets-masked' : undefined,
      severity: issue.severity,
      title: issue.title,
      description: issue.description,
      action: issue.offerRevealSecrets
        ? { label: t('nodes.workbench.revealSecrets'), onClick: handleToggleRevealSecrets }
        : undefined,
    });
    return false;
  };

  const mutations = useWorkbenchMutations({
    nodeId,
    node,
    revealSecrets,
    savedCoreType,
    validateBeforeAction,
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
      dirtyGuard.clearRemoteUpdate();
    },
    onCloseResetDialog: () => setResetConfirmOpen(false),
    onCloseCoreSwitchDialog: () => setPendingCoreSwitchApply(null),
    onSaveSuccess,
    onAppendShortId: (shortId) => {
      setDraftCoreConfig((prev) => appendShortIdToConfig(prev, shortId, node?.reality_short_id));
    },
  });

  const setDraftMode = (mode: NodeConfigMode) => {
    if (mode === draftMode) return;
    if (mode === 'raw' && activeOverrides?.template === undefined) {
      const needsRenderFromBuilder =
        hasBuilderEdits || isInitialSetup || !(snapshot?.config_template ?? '').trim();
      setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, mode }));
      if (needsRenderFromBuilder && !previewResult) {
        mutations.runPreviewSilent({
          config_mode: 'managed',
          core_type: draftCoreType,
          core_config: draftCoreConfig,
        });
      }
      return;
    }
    setPreviewResult(null);
    setDraftOverrides((prev) => ({ ...(prev?.nodeId === nodeId ? prev : { nodeId }), nodeId, mode }));
  };

  const openDiff = () => {
    setDiffOpen(true);
    if (draftMode === 'managed' && hasBuilderEdits && !previewResult) {
      mutations.runPreviewSilent({
        config_mode: 'managed',
        core_type: draftCoreType,
        core_config: draftCoreConfig,
      });
    }
  };

  const handleFormatJson = () => {
    const result = formatJsonText(draftTemplate);
    if (!result.ok || result.formatted === undefined) {
      toast({
        severity: 'error',
        title: t('nodes.workbench.invalidJsonTitle'),
        description: result.error ?? t('nodes.workbench.invalidJson'),
      });
      return;
    }
    setDraftTemplate(result.formatted);
  };

  const copyTextWithToast = async (text: string, masked: boolean) => {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      toast({
        severity: masked ? 'warning' : 'success',
        title: masked ? t('nodes.workbench.copiedMaskedTitle') : t('nodes.workbench.copiedTitle'),
        description: masked ? t('nodes.workbench.copiedMaskedDescription') : undefined,
      });
    } catch {
      toast({ severity: 'error', title: t('nodes.workbench.clipboardUnavailable') });
    }
  };

  const handleCopyCandidate = () => copyTextWithToast(candidateText, secretsMasked);
  const handleCopyEditor = () =>
    copyTextWithToast(draftTemplate, hasRedactedSecrets(draftTemplate) || snapshotHasMaskedCustomTemplate);

  const handleReloadLatest = () => {
    dirtyGuard.clearRemoteUpdate();
    setDraftOverrides(null);
    fieldDrafts.clearFieldRawDrafts();
    setPreviewResult(null);
    setValidationResult(null);
    void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
  };

  const requestSave = (apply: boolean) => {
    if (!validateBeforeAction()) return;
    if (isCoreChanging) return setPendingCoreSwitchApply(apply);
    mutations.runSave(apply);
  };

  const confirmCoreSwitchSave = () => {
    if (pendingCoreSwitchApply !== null) mutations.runSave(pendingCoreSwitchApply);
  };

  return {
    configQuery,
    snapshot,
    cores,
    activeCoreSpec,
    draftMode,
    setDraftMode,
    savedCoreType,
    isInitialSetup,
    draftCoreType,
    isCoreChanging,
    pendingCoreSwitchApply,
    setPendingCoreSwitchApply,
    requestSave,
    confirmCoreSwitchSave,
    draftCoreConfig,
    setDraftCoreConfig,
    replaceDraftCoreConfig: (next: Record<string, unknown>) => setDraftCoreConfig(() => next),
    draftTemplate,
    editorJsonError,
    isJsonEditor,
    handleEditorTextChange: setDraftTemplate,
    handleFormatJson,
    revealSecrets,
    handleToggleRevealSecrets,
    diffOpen,
    setDiffOpen,
    openDiff,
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
    ...diffState,
    handleCopyCandidate,
    handleCopyEditor,
    ...fieldDrafts,
    ...mutations,
  };
}
