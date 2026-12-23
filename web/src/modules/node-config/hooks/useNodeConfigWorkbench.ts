import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { MAX_JSON_BODY_BYTES, MAX_TEMPLATE_BYTES, getUtf8ByteLength } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import { stableJson } from '../model/configSyntax';
import {
  cloneConfigObject,
  hasRedactedSecrets,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveRenderedFilename,
} from '../model/nodeCoreModel';
import {
  type CoreQuickPresetId,
  buildCoreQuickPresetConfig,
  resolveMatchingCoreQuickPreset,
} from '../model/coreQuickPresets';
import { withStarterSingboxInbound } from '../model/singboxModel';
import {
  buildWorkbenchDiffState,
  computeWorkbenchBudgets,
  computeWorkbenchDirty,
  findWorkbenchValidationIssue,
  replaceShortIdInConfig,
  resolveEditorJsonError,
  resolveWorkbenchDriverState,
  resolveWorkbenchTemplateState,
  supportsTopLevelShortIds,
} from '../model/workbenchValidation';
import { useNodeWorkbenchDnsZones } from './useNodeWorkbenchDnsZones';
import { useWorkbenchClipboard } from './useWorkbenchClipboard';
import { useWorkbenchDraftState } from './useWorkbenchDraftState';
import { useWorkbenchFieldDrafts } from './useWorkbenchFieldDrafts';
import { useWorkbenchMutations } from './useWorkbenchMutations';

export interface UseNodeConfigWorkbenchOptions {
  nodeId: number;
  node?: Schemas['NodeDTO'];
  dnsProvider?: Pick<Schemas['ProviderDTO'], 'id' | 'name' | 'kind'>;
  initialDriver?: 'xray' | 'haproxy' | 'singbox';
  initialMode?: 'managed' | 'raw';
  initialPreset?: CoreQuickPresetId;
  onDirtyChange?: (dirty: boolean) => void;
  onSaveSuccess?: (applied: boolean) => void;
}

export function useNodeConfigWorkbench({
  nodeId,
  node,
  dnsProvider,
  initialDriver,
  initialMode,
  initialPreset,
  onDirtyChange,
  onSaveSuccess,
}: UseNodeConfigWorkbenchOptions) {
  const queryClient = useQueryClient();
  const { t, lang } = useI18n();
  const dnsZonesState = useNodeWorkbenchDnsZones(dnsProvider);
  const { copyTextWithToast, formatJsonWithToast, notifyValidationIssue, notifyRevealToggle } =
    useWorkbenchClipboard();

  const [revealSecrets, setRevealSecrets] = useState(false);
  const [diffOpen, setDiffOpen] = useState(false);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [resetConfirmOpen, setResetConfirmOpen] = useState(false);
  const [pendingCoreSwitchApply, setPendingCoreSwitchApply] = useState<boolean | null>(null);

  const {
    activeOverrides,
    setDraftOverrides,
    previewResult,
    setPreviewResult,
    validationResult,
    setValidationResult,
    previewSeqRef,
    clearPreview,
    resetDraftState,
    updateCoreConfig,
    updateTemplate,
    updateMode,
  } = useWorkbenchDraftState(nodeId);
  const configQuery = useQuery({
    ...nodesQueries.config(nodeId, revealSecrets),
    placeholderData: (prev) => (prev?.node_id === nodeId ? prev : undefined),
  });
  const coresQuery = useQuery(nodesQueries.cores());
  const snapshot: Schemas['NodeConfigSnapshotDTO'] | undefined = configQuery.data;
  const cores = useMemo(() => coresQuery.data?.items ?? [], [coresQuery.data]);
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
    const matchedPreset = resolveMatchingCoreQuickPreset(initialPreset, draftCoreType);
    if (draftCoreType === savedCoreType && !matchedPreset) return snapshot?.core_config ?? {};
    const baseDefault =
      draftCoreType === savedCoreType
        ? cloneConfigObject(snapshot?.core_config)
        : cloneConfigObject(cores.find((c) => c.type === draftCoreType)?.default_config);
    if (matchedPreset) return buildCoreQuickPresetConfig(matchedPreset, baseDefault);
    return draftCoreType === 'singbox' ? withStarterSingboxInbound(baseDefault) : baseDefault;
  }, [cores, draftCoreType, initialPreset, savedCoreType, snapshot?.core_config]);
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

  const { rawFallbackText, draftTemplate, hasTemplateOverride } = useMemo(
    () =>
      resolveWorkbenchTemplateState({
        snapshot,
        previewResult,
        draftMode,
        overrideTemplate: activeOverrides?.template,
        hasBuilderEdits,
        configFormat,
      }),
    [snapshot, previewResult, draftMode, activeOverrides?.template, hasBuilderEdits, configFormat],
  );

  const setDraftCoreConfig = (updater: (prev: Record<string, unknown>) => Record<string, unknown>) =>
    updateCoreConfig(initialDriverConfig, updater);

  const fieldDrafts = useWorkbenchFieldDrafts({
    nodeId,
    activeCoreSpec,
    onClearPreview: clearPreview,
    onUpdateCoreConfig: setDraftCoreConfig,
  });

  const setDraftTemplate = (template: string) =>
    updateTemplate(template, activeOverrides?.rawBaseline ?? rawFallbackText);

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

  const rawBaseline = activeOverrides?.rawBaseline ?? rawFallbackText;
  const isDirty = useMemo(
    () =>
      computeWorkbenchDirty({
        snapshot,
        isInitialSetup,
        draftMode,
        draftCoreType,
        draftTemplate,
        hasTemplateOverride,
        rawFallbackText: rawBaseline,
        managedJsonError: null,
        draftCoreConfig,
      }),
    [
      snapshot,
      isInitialSetup,
      draftMode,
      draftCoreType,
      draftTemplate,
      hasTemplateOverride,
      rawBaseline,
      draftCoreConfig,
    ],
  );

  useEffect(() => {
    onDirtyChange?.(isDirty);
  }, [isDirty, onDirtyChange]);

  const dirtyGuard = useDirtyGuard({
    isDirty,
    scope: 'node',
    nodeId,
    message: t('nodes.workbench.dirtyGuardMessage'),
  });

  const { templateBytes, templateOverBudget, totalBodyBytes, bodyOverBudget, anyOverBudget } =
    computeWorkbenchBudgets({
      draftMode,
      draftCoreType,
      draftCoreConfig,
      draftTemplate,
      maxTemplateBytes: MAX_TEMPLATE_BYTES,
      maxBodyBytes: MAX_JSON_BODY_BYTES,
      getByteLength: getUtf8ByteLength,
    });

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
        hasTemplateOverride,
        isDirty,
        configFormat,
      }),
    [snapshot, previewResult, draftMode, draftTemplate, hasTemplateOverride, isDirty, configFormat],
  );
  const { candidateText, secretsMasked } = diffState;

  const buildPayload = () => ({
    config_mode: draftMode,
    core_type: draftCoreType,
    core_config: draftCoreConfig,
    ...(draftMode === 'managed' ? {} : { config_template: draftTemplate }),
  });

  const applyRevealToggleState = async (): Promise<boolean> => {
    const nextReveal = !revealSecrets;
    if (nextReveal) {
      try {
        await queryClient.fetchQuery(nodesQueries.config(nodeId, true));
      } catch {
        return revealSecrets;
      }
    }
    clearPreview();
    if (nextReveal && activeOverrides?.template && hasRedactedSecrets(activeOverrides.template)) {
      setDraftOverrides((curr) => {
        if (!curr || curr.nodeId !== nodeId) return curr;
        const next = { ...curr };
        delete next.template;
        return Object.keys(next).length <= 1 ? null : next;
      });
    }
    setRevealSecrets(nextReveal);
    notifyRevealToggle(nextReveal);
    return nextReveal;
  };

  const validateBeforeAction = (): boolean => {
    const issue = findWorkbenchValidationIssue(
      {
        node,
        dnsZones: dnsZonesState.dnsZones,
        draftMode,
        draftCoreType,
        draftCoreConfig,
        fallbackClientTransport: node?.client_transport,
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
      lang,
    );
    if (!issue) return true;
    notifyValidationIssue(issue, () => void applyRevealToggleState());
    return false;
  };

  const mutations = useWorkbenchMutations({
    nodeId,
    node,
    revealSecrets,
    savedCoreType,
    previewSeqRef,
    validateBeforeAction,
    buildPayload,
    onSetPreviewResult: setPreviewResult,
    onSetValidationResult: setValidationResult,
    onResetDraftState: () => {
      resetDraftState();
      fieldDrafts.clearFieldRawDrafts();
      dirtyGuard.clearRemoteUpdate();
    },
    onCloseResetDialog: () => setResetConfirmOpen(false),
    onCloseCoreSwitchDialog: () => setPendingCoreSwitchApply(null),
    onSaveSuccess,
    onKeypairGenerated: (shortId) => {
      if (supportsTopLevelShortIds(draftCoreType)) {
        setDraftCoreConfig((prev) => replaceShortIdInConfig(prev, shortId, draftCoreType));
        return;
      }
      clearPreview();
    },
  });

  const handleToggleRevealSecrets = () => {
    const wasRevealed = revealSecrets;
    void applyRevealToggleState().then((nextReveal) => {
      if (previewOpen && nextReveal !== wasRevealed)
        mutations.runPreviewSilent(buildPayload(), { showError: true, revealOverride: nextReveal });
    });
  };

  const setDraftMode = (mode: Schemas['NodeConfigMode']) => {
    if (mode === draftMode) return;
    if (mode === 'raw' && activeOverrides?.template === undefined) {
      const needsRenderFromBuilder =
        hasBuilderEdits || isInitialSetup || !(snapshot?.config_template ?? '').trim();
      if (needsRenderFromBuilder && draftMode === 'managed' && !validateBeforeAction()) return;
      updateMode(mode, false);
      if (needsRenderFromBuilder && !previewResult) {
        mutations.runPreviewSilent({
          config_mode: 'managed',
          core_type: draftCoreType,
          core_config: draftCoreConfig,
        });
      }
      return;
    }
    updateMode(mode, true);
  };

  const openPreview = () => {
    if (!validateBeforeAction()) return;
    setPreviewOpen(true);
    mutations.runPreviewSilent(buildPayload(), { showError: true });
  };

  const openDiff = () => {
    if (draftMode === 'managed' && hasBuilderEdits && !validateBeforeAction()) return;
    setDiffOpen(true);
    if (draftMode === 'managed' && hasBuilderEdits && !previewResult) {
      mutations.runPreviewSilent({
        config_mode: 'managed',
        core_type: draftCoreType,
        core_config: draftCoreConfig,
      });
    }
  };
  const handleReloadLatest = () => {
    dirtyGuard.clearRemoteUpdate();
    setDraftOverrides(null);
    fieldDrafts.clearFieldRawDrafts();
    clearPreview();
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
    handleFormatJson: () => formatJsonWithToast(draftTemplate, setDraftTemplate),
    revealSecrets,
    handleToggleRevealSecrets,
    diffOpen,
    setDiffOpen,
    openDiff,
    previewOpen,
    setPreviewOpen,
    openPreview,
    subscriptionPreviews: previewResult?.subscription_previews ?? null,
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
    handleCopyCandidate: () => copyTextWithToast(candidateText, secretsMasked),
    handleCopyPreview: (text: string, isConfig: boolean) =>
      copyTextWithToast(
        text,
        isConfig ? secretsMasked : false,
        isConfig ? undefined : t('nodes.workbench.previewSubscriptionCopied'),
      ),
    handleCopyEditor: () =>
      copyTextWithToast(draftTemplate, hasRedactedSecrets(draftTemplate) || snapshotHasMaskedCustomTemplate),
    ...fieldDrafts,
    ...mutations,
    ...dnsZonesState,
  };
}
