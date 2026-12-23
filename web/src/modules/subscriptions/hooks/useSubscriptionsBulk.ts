import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { accessGroupsKeys, subscriptionsKeys } from '@/api/queryKeys';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsBulkApi } from '../api/accessGroups.api';

const MAX_BULK_IDS = 200;

export function useSubscriptionsBulk() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const [selectedIds, setSelectedIds] = useState<number[]>([]);

  const mutation = useMutation({
    mutationFn: (body: Schemas['BulkSubscriptionsRequest']) => subscriptionsBulkApi.apply(body),
    onSuccess: async (res) => {
      setSelectedIds([]);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: accessGroupsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ]);
      toast({
        severity: 'success',
        title: t('subscriptions.bulk.successToast', { count: res.updated_count }),
      });
    },
    onError: (err) => {
      const desc = err instanceof ApiError ? err.error : undefined;
      toast({ severity: 'error', title: t('subscriptions.bulk.errorToast'), description: desc });
    },
  });

  const toggleId = (id: number) => {
    if (selectedIds.includes(id)) {
      setSelectedIds((prev) => prev.filter((item) => item !== id));
      return;
    }
    if (selectedIds.length >= MAX_BULK_IDS) {
      toast({ severity: 'warning', title: t('subscriptions.bulk.limitExceededToast') });
      return;
    }
    setSelectedIds((prev) => (prev.includes(id) || prev.length >= MAX_BULK_IDS ? prev : [...prev, id]));
  };

  const toggleAllVisible = (visibleIds: readonly number[]) => {
    const allSelected = visibleIds.length > 0 && visibleIds.every((id) => selectedIds.includes(id));
    if (allSelected) {
      setSelectedIds((prev) => prev.filter((id) => !visibleIds.includes(id)));
      return;
    }
    const next = new Set(selectedIds);
    let truncated = false;
    for (const id of visibleIds) {
      if (next.size >= MAX_BULK_IDS) {
        truncated = true;
        break;
      }
      next.add(id);
    }
    if (truncated) {
      toast({ severity: 'warning', title: t('subscriptions.bulk.limitExceededToast') });
    }
    setSelectedIds(Array.from(next));
  };

  return {
    selectedIds,
    clearSelection: () => setSelectedIds([]),
    toggleId,
    toggleAllVisible,
    isPending: mutation.isPending,
    applyBulk: (payload: Omit<Schemas['BulkSubscriptionsRequest'], 'subscription_ids'>) =>
      mutation.mutateAsync({ ...payload, subscription_ids: selectedIds }),
  };
}
