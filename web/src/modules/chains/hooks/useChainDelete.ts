import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import { useI18n } from '@/i18n';
import { clusterKeys } from '@/modules/cluster';
import { chainsApi, chainsKeys } from '../api/chains.queries';

export interface ChainDeleteError {
  code: string;
  message: string;
}

export function useChainDelete(options: {
  onDeleted: (deletedId: number) => void;
  onError: (err: ChainDeleteError) => void;
}) {
  const queryClient = useQueryClient();
  const { t } = useI18n();

  return useMutation({
    mutationFn: (chainId: number) => chainsApi.remove(chainId),
    onSuccess: (_res, deletedId) => {
      void queryClient.invalidateQueries({ queryKey: chainsKeys.all() });
      void queryClient.invalidateQueries({ queryKey: clusterKeys.pending() });
      options.onDeleted(deletedId);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        options.onError({
          code: err.code,
          message:
            err.status === 502 || err.code === 'reconcile_failed'
              ? t('chains.deleteRollbackSuffix', { error: err.error })
              : err.error,
        });
        return;
      }
      options.onError({
        code: 'delete_failed',
        message: err instanceof Error ? err.message : 'Failed to delete chain.',
      });
    },
  });
}
