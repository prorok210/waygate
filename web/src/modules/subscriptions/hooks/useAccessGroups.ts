import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { accessGroupsKeys, subscriptionsKeys } from '@/api/queryKeys';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { accessGroupsApi, accessGroupsQueries } from '../api/accessGroups.api';

export function useAccessGroups(enabled = true) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const [deleteTarget, setDeleteTarget] = useState<Schemas['AccessGroupDTO'] | null>(null);
  const [formState, setFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    group: Schemas['AccessGroupDTO'] | null;
  }>({ open: false, mode: 'create', group: null });

  const listQuery = useQuery({
    ...accessGroupsQueries.list(),
    enabled,
  });

  const invalidate = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: accessGroupsKeys.all() }),
      queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
    ]);

  const createMutation = useMutation({
    mutationFn: (body: Schemas['CreateAccessGroupRequest']) => accessGroupsApi.create(body),
    onSuccess: async () => {
      await invalidate();
      setFormState({ open: false, mode: 'create', group: null });
      toast({ severity: 'success', title: t('subscriptions.accessGroups.createdToast') });
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, body }: { id: number; body: Schemas['PatchAccessGroupRequest'] }) =>
      accessGroupsApi.patch(id, body),
    onSuccess: async () => {
      await invalidate();
      setFormState({ open: false, mode: 'create', group: null });
      toast({ severity: 'success', title: t('subscriptions.accessGroups.updatedToast') });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => accessGroupsApi.remove(id),
    onSuccess: async () => {
      await invalidate();
      setDeleteTarget(null);
      toast({ severity: 'success', title: t('subscriptions.accessGroups.deletedToast') });
    },
    onError: (err) => {
      const msg =
        err instanceof ApiError && err.status === 409
          ? t('subscriptions.accessGroups.assignedConflict')
          : err instanceof ApiError
            ? err.error
            : t('subscriptions.accessGroups.loadError');
      toast({ severity: 'error', title: msg });
    },
  });

  return {
    groups: listQuery.data?.items ?? [],
    isLoading: listQuery.isLoading,
    errorMessage: listQuery.isError
      ? listQuery.error instanceof ApiError
        ? listQuery.error.error
        : t('subscriptions.accessGroups.loadError')
      : null,
    retry: () => void listQuery.refetch(),
    formState,
    setFormState,
    deleteTarget,
    setDeleteTarget,
    saving: createMutation.isPending || updateMutation.isPending,
    deleting: deleteMutation.isPending,
    createGroup: async (body: Schemas['CreateAccessGroupRequest']) => {
      try {
        return await createMutation.mutateAsync(body);
      } catch (err) {
        throw new Error(err instanceof ApiError ? err.error : t('subscriptions.accessGroups.loadError'));
      }
    },
    updateGroup: async (id: number, body: Schemas['PatchAccessGroupRequest']) => {
      try {
        return await updateMutation.mutateAsync({ id, body });
      } catch (err) {
        throw new Error(err instanceof ApiError ? err.error : t('subscriptions.accessGroups.loadError'));
      }
    },
    confirmDelete: async () => {
      if (deleteTarget) {
        await deleteMutation.mutateAsync(deleteTarget.id);
      }
    },
  };
}
