import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { mirrorsApi, mirrorsKeys } from '../api/mirrors.queries';

export function formatMirrorApiError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return `${err.code} (${err.status}): ${err.error}`;
  }
  return err instanceof Error ? err.message : fallback;
}

export function useMirrorActions() {
  const queryClient = useQueryClient();
  const { t } = useI18n();
  const { toast } = useToast();
  const [busyMirrorId, setBusyMirrorId] = useState<number | null>(null);
  const [copiedId, setCopiedId] = useState<number | null>(null);

  const invalidateMirrorQueries = () => {
    void queryClient.invalidateQueries({ queryKey: mirrorsKeys.all() });
    void queryClient.invalidateQueries({ queryKey: ['subscriptions'] });
  };

  const checkMutation = useMutation({
    mutationFn: async (mirror: Schemas['MirrorDTO']) => {
      setBusyMirrorId(mirror.id);
      return mirrorsApi.check(mirror.id);
    },
    onSuccess: (updated) => {
      invalidateMirrorQueries();
      toast({
        severity: updated.status === 'active' ? 'success' : 'warning',
        title: t('mirrors.toasts.checked', { status: t(`mirrors.status.${updated.status}`) }),
      });
    },
    onError: (err) => {
      toast({ severity: 'error', title: formatMirrorApiError(err, t('mirrors.loadError')) });
    },
    onSettled: () => setBusyMirrorId(null),
  });

  const toggleMutation = useMutation({
    mutationFn: async ({ mirror, enabled }: { mirror: Schemas['MirrorDTO']; enabled: boolean }) => {
      setBusyMirrorId(mirror.id);
      return mirrorsApi.patch(mirror.id, { enabled });
    },
    onSuccess: (updated) => {
      invalidateMirrorQueries();
      toast({
        severity: 'success',
        title: updated.enabled ? t('mirrors.toasts.enabled') : t('mirrors.toasts.disabled'),
      });
    },
    onError: (err) => {
      toast({ severity: 'error', title: formatMirrorApiError(err, t('mirrors.loadError')) });
    },
    onSettled: () => setBusyMirrorId(null),
  });

  const renewMutation = useMutation({
    mutationFn: async (mirror: Schemas['MirrorDTO']) => {
      setBusyMirrorId(mirror.id);
      return mirrorsApi.renew(mirror.id);
    },
    onSuccess: (updated) => {
      invalidateMirrorQueries();
      toast({
        severity: updated.status === 'active' ? 'success' : 'warning',
        title: t('mirrors.toasts.renewed'),
      });
    },
    onError: (err) => {
      invalidateMirrorQueries();
      toast({ severity: 'error', title: formatMirrorApiError(err, t('mirrors.loadError')) });
    },
    onSettled: () => setBusyMirrorId(null),
  });

  const deleteMutation = useMutation({
    mutationFn: async ({
      mirror,
      cleanupDns = false,
    }: {
      mirror: Schemas['MirrorDTO'];
      cleanupDns?: boolean;
    }) => {
      setBusyMirrorId(mirror.id);
      return mirrorsApi.remove(mirror.id, cleanupDns);
    },
    onSuccess: () => {
      invalidateMirrorQueries();
      toast({ severity: 'success', title: t('mirrors.toasts.deleted') });
    },
    onError: (err) => {
      toast({ severity: 'error', title: formatMirrorApiError(err, t('mirrors.loadError')) });
    },
    onSettled: () => setBusyMirrorId(null),
  });

  const copyMirrorUrl = async (mirror: Schemas['MirrorDTO']) => {
    try {
      if (!navigator.clipboard?.writeText) {
        throw new Error('Clipboard unavailable');
      }
      await navigator.clipboard.writeText(mirror.url);
      setCopiedId(mirror.id);
      setTimeout(() => {
        setCopiedId((cur) => (cur === mirror.id ? null : cur));
      }, 1500);
    } catch {
      toast({ severity: 'warning', title: t('mirrors.toasts.copyFailed') });
    }
  };

  return {
    busyMirrorId,
    copiedId,
    copyMirrorUrl,
    checkMirror: (m: Schemas['MirrorDTO']) => checkMutation.mutate(m),
    renewMirror: (m: Schemas['MirrorDTO']) => renewMutation.mutate(m),
    toggleMirror: (m: Schemas['MirrorDTO'], enabled: boolean) =>
      toggleMutation.mutate({ mirror: m, enabled }),
    deleteMirror: (m: Schemas['MirrorDTO'], cleanupDns = false) =>
      deleteMutation.mutateAsync({ mirror: m, cleanupDns }),
    deletePending: deleteMutation.isPending,
  };
}
