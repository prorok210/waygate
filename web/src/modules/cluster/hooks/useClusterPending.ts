import { useCallback, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { ClusterApplyResponse, ClusterPendingChangesResponse } from '@/api/types';
import { type ToastInput, useOptionalToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { clusterKeys, clusterMutations, clusterQueries } from '../api/cluster.queries';

export interface UseClusterPendingOptions {
  enabled?: boolean;
  pendingOverride?: ClusterPendingChangesResponse;
  onToast?: (input: ToastInput) => void;
  onApplySuccess?: (res: ClusterApplyResponse) => void;
}

export function useClusterPending(options: UseClusterPendingOptions = {}) {
  const { enabled = true, pendingOverride, onToast, onApplySuccess } = options;
  const queryClient = useQueryClient();
  const toastCtx = useOptionalToast();
  const notifyToast = onToast ?? toastCtx?.toast;
  const { t } = useI18n();
  const plural = usePlural();
  const [applyError, setApplyError] = useState<string | null>(null);

  const pendingQuery = useQuery({
    ...clusterQueries.pending(),
    enabled: enabled && !pendingOverride,
  });

  const applyMutation = useMutation({
    ...clusterMutations.apply(),
    onMutate: () => {
      setApplyError(null);
    },
    onSuccess: (res) => {
      setApplyError(null);
      queryClient.setQueryData<ClusterPendingChangesResponse>(clusterKeys.pending(), res.pending);
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      void queryClient.invalidateQueries({ queryKey: ['nodes'] });
      void queryClient.invalidateQueries({ queryKey: ['chains'] });
      void queryClient.invalidateQueries({ queryKey: ['metrics'] });
      notifyToast?.({
        severity: 'success',
        title: t('cluster.applyModal.toastSuccessTitle'),
        description: plural(res.applied_count, {
          one: t('cluster.applyModal.toastSuccessDescriptionOne'),
          few: t('cluster.applyModal.toastSuccessDescriptionFew'),
          many: t('cluster.applyModal.toastSuccessDescription'),
          other: t('cluster.applyModal.toastSuccessDescription'),
        }),
      });
      onApplySuccess?.(res);
    },
    onError: (err) => {
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      void queryClient.invalidateQueries({ queryKey: ['nodes'] });
      const message =
        err instanceof ApiError
          ? err.error || t('cluster.applyModal.applyErrorFallback')
          : err instanceof Error && err.message
            ? err.message
            : t('cluster.applyModal.applyErrorFallback');
      setApplyError(message);
      notifyToast?.({
        severity: 'error',
        title: t('cluster.applyModal.toastErrorTitle'),
        description: message,
      });
    },
  });

  const clearError = useCallback(() => {
    setApplyError(null);
  }, []);

  const applyChanges = useCallback(() => {
    if (applyMutation.isPending) return;
    applyMutation.mutate();
  }, [applyMutation]);

  return {
    pending: pendingOverride ?? pendingQuery.data ?? null,
    isLoading: !pendingOverride && pendingQuery.isLoading,
    isFetching: !pendingOverride && pendingQuery.isFetching,
    isApplying: applyMutation.isPending,
    applyError,
    clearError,
    applyChanges,
    refetch: pendingQuery.refetch,
  };
}
