import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { adminsMutations } from '../api/admins.mutations';
import { adminsKeys, adminsQueries } from '../api/admins.queries';

export interface DeleteAdminError {
  code?: string;
  message: string;
}

export function useAdminsPage() {
  const { admin: currentAdmin, isOwner, refreshSession } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<Schemas['AdminDTO'] | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Schemas['AdminDTO'] | null>(null);
  const [deleteError, setDeleteError] = useState<DeleteAdminError | null>(null);
  const [updatingRoleId, setUpdatingRoleId] = useState<number | null>(null);

  const adminsQuery = useQuery({
    ...adminsQueries.list(),
    enabled: isOwner,
  });
  const admins = adminsQuery.data?.items ?? [];
  const isLastAdmin = admins.length <= 1;
  const ownerCount = admins.filter((item) => item.role === 'owner').length;
  const isLastOwner = (row: Schemas['AdminDTO']) => row.role === 'owner' && ownerCount <= 1;

  const translateRole = (role: Schemas['AdminRole']): string => {
    switch (role) {
      case 'owner':
        return t('admins.roles.owner');
      case 'operator':
        return t('admins.roles.operator');
      case 'viewer':
        return t('admins.roles.viewer');
    }
  };

  const updateRoleMutation = useMutation({
    ...adminsMutations.updateRole(),
    onMutate: ({ id }) => {
      setUpdatingRoleId(id);
    },
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      if (currentAdmin && updated.id === currentAdmin.id) {
        void refreshSession();
      }
      toast({
        severity: 'success',
        title: t('admins.toasts.roleUpdatedTitle'),
        description: t('admins.toasts.roleUpdatedDescription', {
          username: updated.username,
          role: translateRole(updated.role),
        }),
      });
    },
    onError: (err) => {
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      toast({
        severity: 'error',
        title: t('admins.toasts.roleUpdateFailedTitle'),
        description:
          err instanceof ApiError
            ? err.error
            : err instanceof Error
              ? err.message
              : t('admins.toasts.roleUpdateFailedTitle'),
      });
    },
    onSettled: () => {
      setUpdatingRoleId(null);
    },
  });

  const deleteMutation = useMutation({
    ...adminsMutations.remove(),
    onSuccess: (_res, id) => {
      const target = deleteTarget?.id === id ? deleteTarget : admins.find((item) => item.id === id);
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      toast({
        severity: 'success',
        title: t('admins.toasts.deletedTitle'),
        description: t('admins.toasts.deletedDescription', {
          username: target?.username ?? `#${id}`,
        }),
      });
      setDeleteError(null);
      setDeleteTarget(null);
    },
    onError: (err) => {
      void queryClient.invalidateQueries({ queryKey: adminsKeys.all() });
      if (err instanceof ApiError) {
        setDeleteError({ code: err.code, message: err.error });
        return;
      }
      setDeleteError({
        message: err instanceof Error ? err.message : t('admins.deleteDialog.fallbackError'),
      });
    },
  });

  const errorMessage = adminsQuery.error
    ? adminsQuery.error instanceof ApiError
      ? adminsQuery.error.error
      : t('admins.loadError')
    : null;

  const openDeleteDialog = (target: Schemas['AdminDTO']) => {
    setDeleteError(null);
    setDeleteTarget(target);
  };

  const closeDeleteDialog = () => {
    setDeleteTarget(null);
    setDeleteError(null);
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    try {
      await deleteMutation.mutateAsync(deleteTarget.id);
    } catch {
      // Handled via onError so 409 conflict stays visible inside the dialog
    }
  };

  const changeAdminRole = (target: Schemas['AdminDTO'], nextRole: Schemas['AdminRole']) => {
    if (target.role === nextRole) return;
    updateRoleMutation.mutate({ id: target.id, body: { role: nextRole } });
  };

  return {
    currentAdmin,
    isOwner,
    admins,
    isLastAdmin,
    isLastOwner,
    updatingRoleId,
    changeAdminRole,
    isLoading: adminsQuery.isLoading,
    errorMessage,
    retry: () => void adminsQuery.refetch(),
    createOpen,
    setCreateOpen,
    resetTarget,
    setResetTarget,
    deleteTarget,
    deleteError,
    isDeleting: deleteMutation.isPending,
    openDeleteDialog,
    closeDeleteDialog,
    confirmDelete,
  };
}
