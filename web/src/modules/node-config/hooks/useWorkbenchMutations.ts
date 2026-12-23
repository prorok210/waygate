import { type RefObject, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError, ByteBudgetError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { formatApiError } from '@/common/formatApiError';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { ensureNodeRealityIdentity } from '@/modules/nodes';
import { nodesApi, nodesKeys } from '@/modules/nodes';

export interface WorkbenchConfigPayload {
  config_mode: Schemas['NodeConfigMode'];
  core_type: string;
  core_config: Record<string, unknown>;
  config_template?: string;
}

export interface UseWorkbenchMutationsOptions {
  nodeId: number;
  node?: Schemas['NodeDTO'];
  revealSecrets: boolean;
  savedCoreType: string;
  previewSeqRef?: RefObject<number>;
  validateBeforeAction: () => boolean;
  buildPayload: () => WorkbenchConfigPayload;
  onSetPreviewResult: (res: Schemas['NodeConfigPreviewDTO'] | null) => void;
  onSetValidationResult: (res: Schemas['NodeConfigValidationDTO'] | null) => void;
  onResetDraftState: () => void;
  onCloseResetDialog: () => void;
  onCloseCoreSwitchDialog?: () => void;
  onSaveSuccess?: (applied: boolean) => void;
  onKeypairGenerated: (shortId: string) => void;
}

export function useWorkbenchMutations({
  nodeId,
  node,
  revealSecrets,
  savedCoreType,
  previewSeqRef: externalPreviewSeqRef,
  validateBeforeAction,
  buildPayload,
  onSetPreviewResult,
  onSetValidationResult,
  onResetDraftState,
  onCloseResetDialog,
  onCloseCoreSwitchDialog,
  onSaveSuccess,
  onKeypairGenerated,
}: UseWorkbenchMutationsOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t, lang } = useI18n();

  const [lastApplyFailed, setLastApplyFailed] = useState(false);
  const [generatedPublicKey, setGeneratedPublicKey] = useState<string | null>(null);
  const internalPreviewSeqRef = useRef(0);
  const previewSeqRef = externalPreviewSeqRef ?? internalPreviewSeqRef;

  const handleOperationError = (err: unknown) => {
    if (err instanceof ByteBudgetError) {
      const formatted = formatApiError({
        code: 'PAYLOAD_TOO_LARGE',
        message: err.message,
        lang,
      });
      toast({
        severity: 'error',
        title: formatted.title || t('nodes.workbench.budgetExceededTitle'),
        description: formatted.message,
      });
      return;
    }
    if (err instanceof ApiError) {
      const formatted = formatApiError({
        code: err.code,
        message: err.error,
        lang,
      });
      toast({
        severity: 'error',
        title: formatted.title || t('nodes.workbench.operationFailedTitle'),
        description: formatted.details.length > 0 ? formatted.details.join(' · ') : formatted.message,
      });
      return;
    }
    toast({
      severity: 'error',
      title: t('nodes.workbench.operationFailedTitle'),
      description: err instanceof Error ? err.message : t('nodes.workbench.operationFailedTitle'),
    });
  };

  const previewMutation = useMutation({
    mutationFn: (opts?: {
      seq?: number;
      silent?: boolean;
      showError?: boolean;
      revealOverride?: boolean;
      payloadOverride?: WorkbenchConfigPayload;
    }) =>
      nodesApi.previewConfig(nodeId, {
        ...(opts?.payloadOverride ?? buildPayload()),
        reveal_secrets: opts?.revealOverride ?? revealSecrets,
      }),
    onSuccess: (res, opts) => {
      if (opts?.seq !== undefined && opts.seq !== previewSeqRef.current) return;
      onSetPreviewResult(res);
      if (!opts?.silent) {
        toast({
          severity: 'info',
          title: t('nodes.workbench.previewRenderedToast'),
          description: t('nodes.workbench.previewHashDesc', { hash: res.rendered_hash.slice(0, 8) }),
        });
      }
    },
    onError: (err, opts) => {
      if (opts?.seq !== undefined && opts.seq !== previewSeqRef.current) return;
      if (!opts?.silent || opts?.showError) {
        handleOperationError(err);
      }
    },
  });

  const validateMutation = useMutation({
    mutationFn: () => nodesApi.validateConfig(nodeId, { ...buildPayload(), dry_run_agent: true }, true),
    onSuccess: (res) => {
      onSetValidationResult(res);
      if (!res.valid || res.agent_valid === false) {
        const detailItems = [
          ...(res.errors ?? []),
          ...(res.agent_error ? [`Agent dry-run: ${res.agent_error}`] : []),
        ].filter(Boolean);
        const formatted = formatApiError({
          code: 'VALIDATION_FAILED',
          message: detailItems.join(' · ') || t('nodes.workbench.validationFailedFallback'),
          details: detailItems.length > 1 ? detailItems : undefined,
          lang,
        });
        toast({
          severity: 'error',
          title: formatted.title || t('nodes.workbench.validationFailedTitle'),
          description: formatted.details.length > 0 ? formatted.details.join(' · ') : formatted.message,
        });
      } else if (res.warnings?.length) {
        toast({
          severity: 'warning',
          title: t('nodes.workbench.validationPassedTitle'),
          description: t('nodes.workbench.validationPassedWarnings', {
            warnings: res.warnings.join(' · '),
          }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('nodes.workbench.validationPassedTitle'),
          description: t('nodes.workbench.validationPassedClean'),
        });
      }
    },
    onError: handleOperationError,
  });

  const retrySyncMutation = useMutation({
    mutationFn: () => nodesApi.sync(nodeId),
    onSuccess: (res) => {
      setLastApplyFailed(false);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({
        severity: 'success',
        title: t('nodes.workbench.syncedCleanlyToast'),
        description: t('nodes.workbench.deployedHashDesc', { hash: res.config_hash.slice(0, 8) }),
      });
    },
    onError: handleOperationError,
  });

  const saveMutation = useMutation({
    mutationFn: async (apply: boolean) => {
      const payload = buildPayload();
      if (payload.core_type && payload.core_type !== savedCoreType) {
        const switched = await nodesApi.switchCore(nodeId, payload.core_type);
        await ensureNodeRealityIdentity(nodeId, payload.core_type, switched.node ?? node);
      }
      return nodesApi.updateConfig(nodeId, { ...payload, apply });
    },
    onSuccess: (res, apply) => {
      onCloseCoreSwitchDialog?.();
      onResetDraftState();
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, false) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, true) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });

      if (apply && !res.applied) {
        setLastApplyFailed(true);
        const formatted = formatApiError({
          code: 'APPLY_DEFERRED',
          message: res.apply_error || t('nodes.workbench.applyDeferredFallback'),
          lang,
        });
        toast({
          severity: 'warning',
          title: formatted.title || t('nodes.workbench.savedPendingToast'),
          description: formatted.message,
          action: {
            label: t('nodes.workbench.retrySync'),
            onClick: () => retrySyncMutation.mutate(),
          },
        });
        return;
      }

      setLastApplyFailed(false);
      toast({
        severity: 'success',
        title: apply ? t('nodes.workbench.savedAppliedToast') : t('nodes.workbench.savedPendingToast'),
        description: apply
          ? t('nodes.workbench.renderedHashDesc', { hash: res.rendered_hash.slice(0, 8) })
          : t('nodes.workbench.savedPendingDesc', { hash: res.rendered_hash.slice(0, 8) }),
      });
      onSaveSuccess?.(apply);
    },
    onError: (err) => {
      onCloseCoreSwitchDialog?.();
      handleOperationError(err);
    },
  });

  const resetMutation = useMutation({
    mutationFn: () => nodesApi.resetConfig(nodeId, { apply: true }),
    onSuccess: (res) => {
      onCloseResetDialog();
      onResetDraftState();
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });

      if (!res.applied) {
        setLastApplyFailed(true);
        const formatted = formatApiError({
          code: 'APPLY_DEFERRED',
          message: res.apply_error || t('nodes.workbench.resetDeferredFallback'),
          lang,
        });
        toast({
          severity: 'warning',
          title: formatted.title || t('nodes.workbench.resetSuccessToast'),
          description: formatted.message,
          action: {
            label: t('nodes.workbench.retrySync'),
            onClick: () => retrySyncMutation.mutate(),
          },
        });
        return;
      }

      setLastApplyFailed(false);
      toast({ severity: 'success', title: t('nodes.workbench.resetSuccessToast') });
    },
    onError: (err) => {
      onCloseResetDialog();
      handleOperationError(err);
    },
  });

  const keygenMutation = useMutation({
    mutationFn: async () => {
      const kp = await nodesApi.realityKeygen();
      const patchedNode = await nodesApi.patch(nodeId, {
        reality_private_key: kp.private_key,
        reality_public_key: kp.public_key,
        reality_short_id: kp.short_id,
      });
      return { kp, patchedNode };
    },
    onSuccess: ({ kp, patchedNode }) => {
      queryClient.setQueryData<Schemas['NodeDetailDTO']>(nodesKeys.detail(nodeId), (prev) =>
        prev ? { ...prev, node: { ...prev.node, ...patchedNode } } : prev,
      );
      queryClient.setQueriesData<Schemas['NodeListResponse']>({ queryKey: ['nodes', 'list'] }, (prev) =>
        prev
          ? {
              ...prev,
              items: prev.items.map((item) => (item.id === nodeId ? { ...item, ...patchedNode } : item)),
            }
          : prev,
      );
      setGeneratedPublicKey(kp.public_key);
      onKeypairGenerated(kp.short_id);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.configAll(nodeId) });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      toast({ severity: 'success', title: t('cores.xrayForm.keygenSuccess') });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('cores.xrayForm.keygenError'),
        description: err instanceof Error ? err.message : undefined,
      });
    },
  });

  return {
    lastApplyFailed,
    generatedPublicKey,
    previewPending: previewMutation.isPending,
    validatePending: validateMutation.isPending,
    savePending: saveMutation.isPending,
    savingApplyMode: saveMutation.isPending ? (saveMutation.variables ?? null) : null,
    retrySyncPending: retrySyncMutation.isPending,
    resetPending: resetMutation.isPending,
    keygenPending: keygenMutation.isPending,
    runPreview: () => {
      if (!validateBeforeAction()) return;
      previewSeqRef.current += 1;
      previewMutation.mutate({ seq: previewSeqRef.current });
    },
    runPreviewSilent: (
      payloadOverride?: WorkbenchConfigPayload,
      opts?: { showError?: boolean; revealOverride?: boolean },
    ) => {
      previewSeqRef.current += 1;
      previewMutation.mutate({ seq: previewSeqRef.current, silent: true, payloadOverride, ...opts });
    },
    runValidate: () => {
      if (!validateBeforeAction()) return;
      validateMutation.mutate();
    },
    runSave: (apply: boolean) => {
      if (!validateBeforeAction()) return;
      saveMutation.mutate(apply);
    },
    runRetrySync: () => retrySyncMutation.mutate(),
    runReset: () => resetMutation.mutate(),
    generateRealityKeypair: () => keygenMutation.mutate(),
  };
}
