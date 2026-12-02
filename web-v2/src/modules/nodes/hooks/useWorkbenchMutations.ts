import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError, ByteBudgetError } from '@/api/client';
import type {
  NodeConfigMode,
  NodeConfigPreviewDTO,
  NodeConfigValidationDTO,
  NodeDTO,
  RealityKeypairDTO,
} from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesApi, nodesKeys } from '../api/nodes.queries';

export interface WorkbenchActionAlert {
  severity: 'warning' | 'error' | 'info' | 'success';
  code?: string;
  message: string;
  details?: string[];
  canRetrySync?: boolean;
}

export interface UseWorkbenchMutationsOptions {
  nodeId: number;
  node?: NodeDTO;
  revealSecrets: boolean;
  hasRedactedTemplateLock: boolean;
  buildPayload: () => {
    config_mode: NodeConfigMode;
    core_type: string;
    core_config: Record<string, unknown>;
    config_template?: string;
  };
  onSetPreviewResult: (res: NodeConfigPreviewDTO | null) => void;
  onSetValidationResult: (res: NodeConfigValidationDTO | null) => void;
  onResetDraftState: () => void;
  onCloseResetDialog: () => void;
  onAppendShortId: (shortId: string) => void;
}

export function useWorkbenchMutations({
  nodeId,
  revealSecrets,
  hasRedactedTemplateLock,
  buildPayload,
  onSetPreviewResult,
  onSetValidationResult,
  onResetDraftState,
  onCloseResetDialog,
  onAppendShortId,
}: UseWorkbenchMutationsOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [actionAlert, setActionAlert] = useState<WorkbenchActionAlert | null>(null);
  const [generatedKeypair, setGeneratedKeypair] = useState<RealityKeypairDTO | null>(null);

  const handleOperationError = (err: unknown) => {
    if (err instanceof ByteBudgetError) {
      setActionAlert({ severity: 'error', code: 'PAYLOAD_TOO_LARGE', message: err.message });
      return;
    }
    if (err instanceof ApiError) {
      setActionAlert({ severity: 'error', code: err.code, message: err.error });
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
        return Promise.reject(new Error(t('nodes.workbench.secretsRedactedSnapshot')));
      }
      return nodesApi.previewConfig(nodeId, { ...buildPayload(), reveal_secrets: revealSecrets });
    },
    onSuccess: (res) => {
      onSetPreviewResult(res);
      setActionAlert(null);
      toast({
        severity: 'info',
        title: t('nodes.workbench.previewRenderedToast'),
        description: t('nodes.workbench.previewHashDesc', { hash: res.rendered_hash.slice(0, 8) }),
      });
    },
    onError: handleOperationError,
  });

  const validateMutation = useMutation({
    mutationFn: () => {
      if (hasRedactedTemplateLock) {
        return Promise.reject(new Error(t('nodes.workbench.secretsRedactedSnapshot')));
      }
      return nodesApi.validateConfig(nodeId, { ...buildPayload(), dry_run_agent: true }, true);
    },
    onSuccess: (res) => {
      onSetValidationResult(res);
      if (!res.valid || res.agent_valid === false) {
        const detailItems = [
          ...(res.errors ?? []),
          ...(res.agent_error ? [`Agent dry-run: ${res.agent_error}`] : []),
        ].filter(Boolean);
        setActionAlert({
          severity: 'error',
          code: 'VALIDATION_FAILED',
          message: detailItems.join(' · ') || t('nodes.workbench.validationFailedFallback'),
          details: detailItems.length > 1 ? detailItems : undefined,
        });
      } else {
        setActionAlert({
          severity: 'success',
          message: res.warnings?.length
            ? t('nodes.workbench.validationPassedWarnings', { warnings: res.warnings.join(' · ') })
            : t('nodes.workbench.validationPassedClean'),
        });
      }
    },
    onError: handleOperationError,
  });

  const saveMutation = useMutation({
    mutationFn: (apply: boolean) => {
      if (hasRedactedTemplateLock) {
        return Promise.reject(new Error(t('nodes.workbench.secretsRedactedSnapshot')));
      }
      return nodesApi.updateConfig(nodeId, { ...buildPayload(), apply });
    },
    onSuccess: (res, apply) => {
      onResetDraftState();
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });

      if (apply && !res.applied) {
        setActionAlert({
          severity: 'warning',
          code: 'APPLY_DEFERRED',
          message: res.apply_error || t('nodes.workbench.applyDeferredFallback'),
          canRetrySync: true,
        });
        return;
      }

      setActionAlert(null);
      toast({
        severity: 'success',
        title: apply ? t('nodes.workbench.savedAppliedToast') : t('nodes.workbench.savedPendingToast'),
        description: t('nodes.workbench.renderedHashDesc', { hash: res.rendered_hash.slice(0, 8) }),
      });
    },
    onError: handleOperationError,
  });

  const retrySyncMutation = useMutation({
    mutationFn: () => nodesApi.sync(nodeId),
    onSuccess: (res) => {
      setActionAlert(null);
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      toast({
        severity: 'success',
        title: t('nodes.workbench.syncedCleanlyToast'),
        description: t('nodes.workbench.deployedHashDesc', { hash: res.config_hash.slice(0, 8) }),
      });
    },
    onError: handleOperationError,
  });

  const resetMutation = useMutation({
    mutationFn: () => nodesApi.resetConfig(nodeId, { apply: true }),
    onSuccess: (res) => {
      onCloseResetDialog();
      onResetDraftState();
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });

      if (!res.applied) {
        setActionAlert({
          severity: 'warning',
          code: 'APPLY_DEFERRED',
          message: res.apply_error || t('nodes.workbench.resetDeferredFallback'),
          canRetrySync: true,
        });
        return;
      }

      setActionAlert(null);
      toast({ severity: 'success', title: t('nodes.workbench.resetSuccessToast') });
    },
    onError: (err) => {
      onCloseResetDialog();
      handleOperationError(err);
    },
  });

  const keygenMutation = useMutation({
    mutationFn: () => nodesApi.realityKeygen(),
    onSuccess: (kp) => {
      setGeneratedKeypair(kp);
      onAppendShortId(kp.short_id);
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

  const applyKeysMutation = useMutation({
    mutationFn: () => {
      if (!generatedKeypair) return Promise.reject(new Error('No generated keypair'));
      return nodesApi.patch(nodeId, {
        reality_private_key: generatedKeypair.private_key,
        reality_public_key: generatedKeypair.public_key,
        reality_short_id: generatedKeypair.short_id,
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.config(nodeId, revealSecrets) });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      toast({ severity: 'success', title: t('cores.xrayForm.applyKeysSuccess') });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('cores.xrayForm.applyKeysError'),
        description: err instanceof Error ? err.message : undefined,
      });
    },
  });

  return {
    actionAlert,
    setActionAlert,
    generatedKeypair,
    previewPending: previewMutation.isPending,
    validatePending: validateMutation.isPending,
    savePending: saveMutation.isPending,
    retrySyncPending: retrySyncMutation.isPending,
    resetPending: resetMutation.isPending,
    keygenPending: keygenMutation.isPending,
    applyKeysPending: applyKeysMutation.isPending,
    runPreview: () => previewMutation.mutate(),
    runValidate: () => validateMutation.mutate(),
    runSave: (apply: boolean) => saveMutation.mutate(apply),
    runRetrySync: () => retrySyncMutation.mutate(),
    runReset: () => resetMutation.mutate(),
    generateRealityKeypair: () => keygenMutation.mutate(),
    applyRealityKeys: () => applyKeysMutation.mutate(),
  };
}
