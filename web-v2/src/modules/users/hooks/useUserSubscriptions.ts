import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { SubscriptionDTO } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';

export function useUserSubscriptions(userId: number, username: string, isExpanded: boolean) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const [rotateTarget, setRotateTarget] = useState<SubscriptionDTO | null>(null);

  const subsQuery = useQuery({
    queryKey: subscriptionsKeys.list({ user_id: userId }),
    queryFn: () => subscriptionsApi.list({ user_id: userId }),
    enabled: isExpanded,
  });

  const rotateMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.rotateToken(subId),
    onSuccess: async (updated) => {
      setRotateTarget(null);
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.links(updated.id) }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ]);
      toast({
        severity: 'success',
        title: t('users.accordion.rotatedTitle'),
        description: t('users.accordion.rotatedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.accordion.rotateFailedDesc');
      toast({ severity: 'error', title: t('users.accordion.rotateFailedTitle'), description: msg });
    },
  });

  const items = subsQuery.data?.items ?? [];
  const activeCount = items.filter((s) => s.status === 'active').length;
  const errorMessage = subsQuery.isError
    ? subsQuery.error instanceof ApiError
      ? subsQuery.error.error
      : t('users.accordion.loadError', { username })
    : null;

  return {
    items,
    activeCount,
    isLoading: subsQuery.isLoading,
    errorMessage,
    retry: () => void subsQuery.refetch(),
    rotateTarget,
    setRotateTarget,
    rotating: rotateMutation.isPending,
    confirmRotate: async () => {
      if (rotateTarget) {
        await rotateMutation.mutateAsync(rotateTarget.id);
      }
    },
  };
}
