import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { AdminDTO } from '@/api/types';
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
  const { admin: currentAdmin } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<AdminDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<AdminDTO | null>(null);
  const [deleteError, setDeleteError] = useState<DeleteAdminError | null>(null);

  const adminsQuery = useQuery(adminsQueries.list());
  const admins = adminsQuery.data?.items ?? [];
  const isLastAdmin = admins.length <= 1;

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

  const openDeleteDialog = (target: AdminDTO) => {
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

  return {
    currentAdmin,
    admins,
    isLastAdmin,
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
