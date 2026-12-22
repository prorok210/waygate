import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { MAX_JSON_BODY_BYTES, MAX_TEMPLATE_BYTES, getUtf8ByteLength } from '@/api/client';
import type {
  NodeConfigMode,
  NodeConfigPreviewDTO,
  NodeConfigSnapshotDTO,
  NodeConfigValidationDTO,
  NodeDTO,
  ProviderDTO,
} from '@/api/types';
import { useI18n } from '@/i18n';
import { useDirtyGuard } from '@/modules/live';
import { nodesKeys, nodesQueries } from '../api/nodes.queries';
import { formatConfigForDisplay, stableJson } from '../model/configSyntax';
import {
  cloneConfigObject,
  hasRedactedSecrets,
  isJsonEditorMode,
  parseCoreConfigJsonText,
  resolveRenderedFilename,
} from '../model/nodeCoreModel';
import { withStarterSingboxInbound } from '../model/singboxModel';
import {
  buildWorkbenchDiffState,
  computeWorkbenchBudgets,
  computeWorkbenchDirty,
  findWorkbenchValidationIssue,
  replaceShortIdInConfig,
  resolveEditorJsonError,
  resolveWorkbenchDriverState,
  supportsTopLevelShortIds,
} from '../model/workbenchValidation';
import { useNodeWorkbenchDnsZones } from './useNodeWorkbenchDnsZones';
import { useWorkbenchClipboard } from './useWorkbenchClipboard';
import { useWorkbenchFieldDrafts } from './useWorkbenchFieldDrafts';
import { useWorkbenchMutations } from './useWorkbenchMutations';

export interface UseNodeConfigWorkbenchOptions {
  nodeId: number;
  node?: NodeDTO;
  dnsProvider?: Pick<ProviderDTO, 'id' | 'name' | 'kind'>;
  initialDriver?: 'xray' | 'haproxy' | 'singbox';
  initialMode?: 'managed' | 'raw';
  onDirtyChange?: (dirty: boolean) => void;
  onSaveSuccess?: (applied: boolean) => void;
}

export function useNodeConfigWorkbench({
  nodeId,
  node,
  dnsProvider,
  initialDriver,
  initialMode,
  onDirtyChange,
  onSaveSuccess,
}: UseNodeConfigWorkbenchOptions) {
  const queryClient = useQueryClient();
  const { t } = useI18n();
  const dnsZonesState = useNodeWorkbenchDnsZones(dnsProvider);
  const { copyTextWithToast, formatJsonWithToast, notifyValidationIssue, notifyRevealToggle } =
    useWorkbenchClipboard();

  const [revealSecrets, setRevealSecrets] = useState(false);
  const [diffOpen, setDiffOpen] = useState(false);
  const [previewOpen, setPreviewOpen] = useState(false);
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
  const configQuery = useQuery({
    ...nodesQueries.config(nodeId, revealSecrets),
    placeholderData: (prev) => (prev?.node_id === nodeId ? prev : undefined),
  });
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
    if (draftCoreType === savedCoreType) {
      return snapshot?.core_config ?? {};
    }
    const baseDefault = cloneConfigObject(cores.find((c) => c.type === draftCoreType)?.default_config);
    return draftCoreType === 'singbox' ? withStarterSingboxInbound(baseDefault) : baseDefault;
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
      return {
        ...base,
        nodeId,
        coreConfig: updater(base.coreConfig ?? initialDriverConfig),
        template: undefined,
      };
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

  const dirtyGuard = useDirtyGuard({ isDirty, nodeId, message: t('nodes.workbench.dirtyGuardMessage') });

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
    setPreviewResult(null);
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
    validateBeforeAction,
    buildPayload,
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
    onKeypairGenerated: (shortId) => {
      if (supportsTopLevelShortIds(draftCoreType)) {
        setDraftCoreConfig((prev) => replaceShortIdInConfig(prev, shortId, draftCoreType));
        return;
      }
      setPreviewResult(null);
    },
  });

  const handleToggleRevealSecrets = () => {
    const wasRevealed = revealSecrets;
    void applyRevealToggleState().then((nextReveal) => {
      if (previewOpen && nextReveal !== wasRevealed)
        mutations.runPreviewSilent(buildPayload(), { showError: true, revealOverride: nextReveal });
    });
  };

  const setDraftMode = (mode: NodeConfigMode) => {
    if (mode === draftMode) return;
    if (mode === 'raw' && activeOverrides?.template === undefined) {
      const needsRenderFromBuilder =
        hasBuilderEdits || isInitialSetup || !(snapshot?.config_template ?? '').trim();
      if (needsRenderFromBuilder && draftMode === 'managed' && !validateBeforeAction()) return;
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
  const handleFormatJson = () => formatJsonWithToast(draftTemplate, setDraftTemplate);
  const handleCopyCandidate = () => copyTextWithToast(candidateText, secretsMasked);
  const handleCopyPreview = (text: string, isConfig: boolean) =>
    copyTextWithToast(
      text,
      isConfig ? secretsMasked : false,
      isConfig ? undefined : t('nodes.workbench.previewSubscriptionCopied'),
    );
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
    handleCopyCandidate,
    handleCopyPreview,
    handleCopyEditor,
    ...fieldDrafts,
    ...mutations,
    ...dnsZonesState,
  };
}
