import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from '@tanstack/react-router';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '../api/users.queries';

export function useUserDetail() {
  const { id } = useParams({ strict: false });
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const userId = id && /^\d+$/.test(id) ? Number.parseInt(id, 10) : NaN;
  const isValidId = Number.isFinite(userId) && userId > 0;

  const [editProfileOpen, setEditProfileOpen] = useState(false);
  const [disableConfirmOpen, setDisableConfirmOpen] = useState(false);
  const [deleteUserConfirmOpen, setDeleteUserConfirmOpen] = useState(false);
  const [deletedUserId, setDeletedUserId] = useState<number | null>(null);
  const deletedUserIdRef = useRef<number | null>(null);
  const isDeleted = isValidId && deletedUserId === userId;

  useEffect(() => {
    return () => {
      if (isValidId && deletedUserIdRef.current === userId) {
        queryClient.removeQueries({ queryKey: usersKeys.detail(userId) });
      }
    };
  }, [isValidId, queryClient, userId]);

  const [deliverySub, setDeliverySub] = useState<Schemas['SubscriptionDTO'] | null>(null);
  const [subFormState, setSubFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    subscription: Schemas['SubscriptionDTO'] | null;
  }>({ open: false, mode: 'create', subscription: null });

  const [rotateSubTarget, setRotateSubTarget] = useState<Schemas['SubscriptionDTO'] | null>(null);
  const [deleteSubTarget, setDeleteSubTarget] = useState<Schemas['SubscriptionDTO'] | null>(null);
  const [resettingSubId, setResettingSubId] = useState<number | null>(null);

  const userQuery = useQuery<Schemas['UserDetailDTO']>({
    queryKey: usersKeys.detail(isValidId ? userId : 0),
    queryFn: () => usersApi.get(userId),
    enabled: isValidId && !isDeleted,
  });

  const invalidateUserAndSubs = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: usersKeys.detail(userId) }),
      queryClient.invalidateQueries({ queryKey: ['users'] }),
      queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
    ]);
  };

  const toggleUserStatusMutation = useMutation({
    mutationFn: (nextStatus: Schemas['UserStatus']) => usersApi.patch(userId, { status: nextStatus }),
    onSuccess: async (updated) => {
      setDisableConfirmOpen(false);
      await invalidateUserAndSubs();
      toast({
        severity: 'success',
        title:
          updated.status === 'disabled'
            ? t('users.detail.toasts.userDisabledTitle')
            : t('users.detail.toasts.userEnabledTitle'),
        description:
          updated.status === 'disabled'
            ? t('users.detail.toasts.userDisabledDesc', { username: updated.username })
            : t('users.detail.toasts.userEnabledDesc', { username: updated.username }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.statusFailedDesc');
      toast({ severity: 'error', title: t('users.detail.toasts.statusFailedTitle'), description: msg });
    },
  });

  const deleteUserMutation = useMutation({
    mutationFn: () => usersApi.remove(userId),
    onSuccess: async () => {
      deletedUserIdRef.current = userId;
      setDeletedUserId(userId);
      setDeleteUserConfirmOpen(false);
      toast({ severity: 'success', title: t('users.detail.toasts.userDeletedTitle') });
      void navigate({ to: '/users' });
      await queryClient.cancelQueries({ queryKey: usersKeys.detail(userId) });
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ['users'],
          predicate: (query) => query.queryKey[1] !== userId,
        }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      ]);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.deleteUserFailedDesc');
      toast({ severity: 'error', title: t('users.detail.toasts.deleteFailedTitle'), description: msg });
    },
  });

  const rotateTokenMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.rotateToken(subId),
    onSuccess: async (updated) => {
      setRotateSubTarget(null);
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.links(updated.id) }),
        invalidateUserAndSubs(),
      ]);
      toast({
        severity: 'success',
        title: t('users.accordion.rotatedTitle'),
        description: t('users.detail.toasts.rotatedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.rotateFailedDesc');
      toast({ severity: 'error', title: t('users.accordion.rotateFailedTitle'), description: msg });
    },
  });

  const resetTrafficMutation = useMutation({
    mutationFn: (sub: Schemas['SubscriptionDTO']) => {
      setResettingSubId(sub.id);
      return subscriptionsApi.patch(sub.id, { reset_traffic: true });
    },
    onSuccess: async (updated) => {
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await invalidateUserAndSubs();
      toast({
        severity: 'success',
        title: t('users.detail.toasts.resetTrafficTitle'),
        description: t('users.detail.toasts.resetTrafficDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.resetFailedDesc');
      toast({ severity: 'error', title: t('users.detail.toasts.resetFailedTitle'), description: msg });
    },
    onSettled: () => {
      setResettingSubId(null);
    },
  });

  const deleteSubMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.remove(subId),
    onSuccess: async (_data, subId) => {
      if (deleteSubTarget && deliverySub?.id === deleteSubTarget.id) {
        setDeliverySub(null);
      }
      setDeleteSubTarget(null);
      queryClient.removeQueries({ queryKey: subscriptionsKeys.detail(subId) });
      await invalidateUserAndSubs();
      toast({ severity: 'success', title: t('users.detail.toasts.subDeletedTitle') });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.deleteSubFailedDesc');
      toast({ severity: 'error', title: t('users.detail.toasts.deleteFailedTitle'), description: msg });
    },
  });

  const isNotFound = userQuery.error instanceof ApiError && userQuery.error.status === 404;
  const loadErrorDesc =
    userQuery.error instanceof ApiError ? userQuery.error.error : t('users.detail.loadErrorDesc');

  return {
    userId,
    isValidId,
    isDeleted,
    isLoading: userQuery.isLoading,
    isError: userQuery.isError,
    isNotFound,
    loadErrorDesc,
    user: userQuery.data,
    retry: () => void userQuery.refetch(),
    goBackToUsers: () => void navigate({ to: '/users' }),
    editProfileOpen,
    setEditProfileOpen,
    disableConfirmOpen,
    setDisableConfirmOpen,
    deleteUserConfirmOpen,
    setDeleteUserConfirmOpen,
    deliverySub,
    setDeliverySub,
    subFormState,
    setSubFormState,
    rotateSubTarget,
    setRotateSubTarget,
    deleteSubTarget,
    setDeleteSubTarget,
    resettingSubId,
    invalidateUserAndSubs,
    togglingStatus: toggleUserStatusMutation.isPending,
    enableUser: () => toggleUserStatusMutation.mutate('active'),
    confirmDisableUser: async () => {
      await toggleUserStatusMutation.mutateAsync('disabled');
    },
    deletingUser: deleteUserMutation.isPending,
    confirmDeleteUser: async () => {
      await deleteUserMutation.mutateAsync();
    },
    rotatingToken: rotateTokenMutation.isPending,
    confirmRotateSub: async () => {
      if (rotateSubTarget) {
        await rotateTokenMutation.mutateAsync(rotateSubTarget.id);
      }
    },
    resettingTraffic: resetTrafficMutation.isPending,
    resetSubTraffic: (sub: Schemas['SubscriptionDTO']) => resetTrafficMutation.mutate(sub),
    deletingSub: deleteSubMutation.isPending,
    confirmDeleteSub: async () => {
      if (deleteSubTarget) {
        await deleteSubMutation.mutateAsync(deleteSubTarget.id);
      }
    },
  };
}
