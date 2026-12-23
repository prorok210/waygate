import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAuth } from '@/modules/auth';
import { webhooksMutations } from '../api/webhooks.mutations';
import { webhooksKeys, webhooksQueries } from '../api/webhooks.queries';

export interface WebhookDialogError {
  code?: string;
  message: string;
}

export interface RevealedWebhookSecret {
  name: string;
  secret: string;
}

export function useWebhooksTab() {
  const { isOwner } = useAuth();
  const { toast } = useToast();
  const { t } = useI18n();
  const queryClient = useQueryClient();

  const [formOpen, setFormOpen] = useState(false);
  const [editingWebhook, setEditingWebhook] = useState<Schemas['EventWebhookDTO'] | null>(null);
  const [formKey, setFormKey] = useState(0);
  const [revealed, setRevealed] = useState<RevealedWebhookSecret | null>(null);
  const [rotateTarget, setRotateTarget] = useState<Schemas['EventWebhookDTO'] | null>(null);
  const [rotateError, setRotateError] = useState<WebhookDialogError | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Schemas['EventWebhookDTO'] | null>(null);
  const [deleteError, setDeleteError] = useState<WebhookDialogError | null>(null);
  const [deliveriesTarget, setDeliveriesTarget] = useState<Schemas['EventWebhookDTO'] | null>(null);
  const [testingIds, setTestingIds] = useState<Set<number>>(() => new Set());
  const [togglingIds, setTogglingIds] = useState<Set<number>>(() => new Set());

  const listQuery = useQuery({
    ...webhooksQueries.list(),
    enabled: isOwner,
  });

  const invalidateAll = () => void queryClient.invalidateQueries({ queryKey: webhooksKeys.all() });

  const addActiveId = (setter: typeof setTestingIds, id: number) => {
    setter((prev) => {
      const next = new Set(prev);
      next.add(id);
      return next;
    });
  };
  const removeActiveId = (setter: typeof setTestingIds, id: number) => {
    setter((prev) => {
      if (!prev.has(id)) return prev;
      const next = new Set(prev);
      next.delete(id);
      return next;
    });
  };

  const toggleMutation = useMutation({
    ...webhooksMutations.update(),
    onMutate: ({ id }) => addActiveId(setTogglingIds, id),
    onSettled: (_res, _err, vars) => removeActiveId(setTogglingIds, vars.id),
    onSuccess: (res) => {
      invalidateAll();
      toast({
        severity: 'success',
        title: t('webhooks.toasts.updatedTitle'),
        description: t('webhooks.toasts.updatedDescription', { name: res.name }),
      });
    },
    onError: (err) => {
      toast({
        severity: 'error',
        title: t('webhooks.toasts.toggleErrorTitle'),
        description: err instanceof ApiError ? err.error : t('webhooks.formDialog.fallbackError'),
      });
    },
  });

  const testMutation = useMutation({
    ...webhooksMutations.sendTest(),
    onMutate: (id) => addActiveId(setTestingIds, id),
    onSettled: (_res, _err, id) => removeActiveId(setTestingIds, id),
    onSuccess: (dlv, id) => {
      invalidateAll();
      const targetName = listQuery.data?.items.find((x) => x.id === id)?.name ?? `#${id}`;
      if (dlv.status === 'delivered') {
        toast({
          severity: 'success',
          title: t('webhooks.toasts.testOkTitle'),
          description: t('webhooks.toasts.testOkDescription', {
            name: targetName,
            code: dlv.http_status ?? 200,
          }),
        });
      } else {
        toast({
          severity: 'error',
          title: t('webhooks.toasts.testFailedTitle'),
          description: t('webhooks.toasts.testFailedDescription', {
            name: targetName,
            error: dlv.error_message || t('webhooks.statusError'),
          }),
        });
      }
    },
    onError: (err, id) => {
      const targetName = listQuery.data?.items.find((x) => x.id === id)?.name ?? `#${id}`;
      toast({
        severity: 'error',
        title: t('webhooks.toasts.testFailedTitle'),
        description: t('webhooks.toasts.testFailedDescription', {
          name: targetName,
          error: err instanceof ApiError ? err.error : t('webhooks.statusError'),
        }),
      });
    },
  });

  const rotateMutation = useMutation({
    ...webhooksMutations.rotateSecret(),
    onSuccess: (res) => {
      invalidateAll();
      toast({
        severity: 'success',
        title: t('webhooks.toasts.rotatedTitle'),
        description: t('webhooks.toasts.rotatedDescription', { name: res.webhook.name }),
      });
      setRotateTarget(null);
      setRotateError(null);
      setRevealed({ name: res.webhook.name, secret: res.secret });
    },
    onError: (err) => {
      setRotateError({
        code: err instanceof ApiError ? err.code : undefined,
        message: err instanceof ApiError ? err.error : t('webhooks.rotateDialog.fallbackError'),
      });
    },
  });

  const deleteMutation = useMutation({
    ...webhooksMutations.remove(),
    onSuccess: (_res, id) => {
      const targetName = deleteTarget?.name ?? `#${id}`;
      invalidateAll();
      toast({
        severity: 'success',
        title: t('webhooks.toasts.deletedTitle'),
        description: t('webhooks.toasts.deletedDescription', { name: targetName }),
      });
      setDeleteTarget(null);
      setDeleteError(null);
      if (deliveriesTarget?.id === id) setDeliveriesTarget(null);
    },
    onError: (err) => {
      setDeleteError({
        code: err instanceof ApiError ? err.code : undefined,
        message: err instanceof ApiError ? err.error : t('webhooks.deleteDialog.fallbackError'),
      });
    },
  });

  const errorMessage = listQuery.error
    ? listQuery.error instanceof ApiError
      ? listQuery.error.error
      : t('webhooks.loadError')
    : null;

  return {
    isOwner,
    webhooks: listQuery.data?.items ?? [],
    isLoading: listQuery.isLoading,
    errorMessage,
    retry: () => void listQuery.refetch(),
    formOpen,
    formKey,
    editingWebhook,
    openCreateDialog: () => {
      setEditingWebhook(null);
      setFormKey((k) => k + 1);
      setFormOpen(true);
    },
    openEditDialog: (wh: Schemas['EventWebhookDTO']) => {
      setEditingWebhook(wh);
      setFormKey((k) => k + 1);
      setFormOpen(true);
    },
    setFormOpen,
    revealed,
    handleCreated: (res: Schemas['CreateEventWebhookResponse']) => {
      setFormOpen(false);
      setEditingWebhook(null);
      setRevealed({ name: res.webhook.name, secret: res.secret });
    },
    closeRevealed: () => setRevealed(null),
    toggleEnabled: (wh: Schemas['EventWebhookDTO'], enabled: boolean) => {
      toggleMutation.mutate({ id: wh.id, body: { enabled } });
    },
    togglingIds,
    testingIds,
    sendTest: (wh: Schemas['EventWebhookDTO']) => testMutation.mutate(wh.id),
    rotateTarget,
    rotateError,
    isRotating: rotateMutation.isPending,
    openRotateDialog: (wh: Schemas['EventWebhookDTO']) => {
      setRotateError(null);
      setRotateTarget(wh);
    },
    closeRotateDialog: () => {
      setRotateError(null);
      setRotateTarget(null);
    },
    confirmRotate: async () => {
      if (!rotateTarget) return;
      try {
        await rotateMutation.mutateAsync(rotateTarget.id);
      } catch {
        // Error banner handled in onError to keep dialog open.
      }
    },
    deleteTarget,
    deleteError,
    isDeleting: deleteMutation.isPending,
    openDeleteDialog: (wh: Schemas['EventWebhookDTO']) => {
      setDeleteError(null);
      setDeleteTarget(wh);
    },
    closeDeleteDialog: () => {
      setDeleteError(null);
      setDeleteTarget(null);
    },
    confirmDelete: async () => {
      if (!deleteTarget) return;
      try {
        await deleteMutation.mutateAsync(deleteTarget.id);
      } catch {
        // Error banner handled in onError to keep dialog open.
      }
    },
    deliveriesTarget,
    openDeliveries: (wh: Schemas['EventWebhookDTO']) => setDeliveriesTarget(wh),
    closeDeliveries: () => setDeliveriesTarget(null),
  };
}
