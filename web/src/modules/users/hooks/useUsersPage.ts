import { useCallback, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { extractSubscriptionOnlineIps, subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '../api/users.queries';
import { groupSubscriptionsByUserId } from '../model/ipActivity';

export type UserStatusFilter = '' | Schemas['UserStatus'];

export function useUsersPage() {
  const { t } = useI18n();
  const { toast } = useToast();
  const { canMutate } = useOptionalAuth();
  const queryClient = useQueryClient();
  const [searchParams, updateParams] = useSyncedSearchParams();

  const actionNew = searchParams.get('action') === 'new';
  const rawStatus = searchParams.get('status') ?? '';
  const statusFilter: UserStatusFilter = rawStatus === 'active' || rawStatus === 'disabled' ? rawStatus : '';
  const searchQueryParam = searchParams.get('search') ?? '';
  const subParam = searchParams.get('sub') ?? '';
  const activeSubId = /^\d+$/.test(subParam) ? Number.parseInt(subParam, 10) : null;

  const [expandedUserIds, setExpandedUserIds] = useState<Set<string | number>>(() => new Set());

  const [userFormState, setUserFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    user: Schemas['UserDTO'] | null;
  }>({ open: false, mode: 'create', user: null });

  const [subFormState, setSubFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    defaultUserId?: number;
    subscription: Schemas['SubscriptionDTO'] | null;
  }>({ open: false, mode: 'create', subscription: null });

  const [deleteTarget, setDeleteTarget] = useState<Schemas['UserDTO'] | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const usersQuery = useQuery({
    queryKey: usersKeys.all(),
    queryFn: () => usersApi.list(),
  });

  const allSubsQuery = useQuery({
    queryKey: subscriptionsKeys.list(),
    queryFn: () => subscriptionsApi.list(),
    retry: false,
  });

  const subsByUserId = useMemo(
    () => groupSubscriptionsByUserId(allSubsQuery.data?.items ?? []),
    [allSubsQuery.data?.items],
  );

  const activeSub = useMemo(() => {
    if (activeSubId === null) return null;
    return (allSubsQuery.data?.items ?? []).find((s) => s.id === activeSubId) ?? null;
  }, [activeSubId, allSubsQuery.data?.items]);

  const toggleExpandedUser = useCallback((key: string | number) => {
    setExpandedUserIds((prev) => {
      const next = new Set(prev);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }, []);

  const deleteUserMutation = useMutation({
    mutationFn: (target: Schemas['UserDTO']) => usersApi.remove(target.id),
    onSuccess: async (_res, target) => {
      const deletedSubIds = new Set((subsByUserId.get(target.id) ?? []).map((s) => s.id));
      if (activeSubId !== null && deletedSubIds.has(activeSubId)) {
        updateParams({ sub: null });
      }
      setExpandedUserIds((prev) => {
        if (!prev.has(target.id)) return prev;
        const next = new Set(prev);
        next.delete(target.id);
        return next;
      });
      setDeleteTarget(null);
      setDeleteError(null);
      queryClient.removeQueries({ queryKey: usersKeys.detail(target.id), exact: true });
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
      ]);
      toast({
        severity: 'success',
        title: t('users.detail.toasts.userDeletedTitle'),
        description: t('users.detail.toasts.userDeletedDesc', { username: target.username }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('users.detail.toasts.deleteUserFailedDesc');
      setDeleteError(msg);
      toast({
        severity: 'error',
        title: t('users.detail.toasts.deleteFailedTitle'),
        description: msg,
      });
    },
  });

  const openCreateUser = useCallback(() => {
    setUserFormState({ open: true, mode: 'create', user: null });
  }, []);

  const openEditUser = useCallback((user: Schemas['UserDTO']) => {
    setUserFormState({ open: true, mode: 'edit', user });
  }, []);

  const setUserFormOpen = useCallback(
    (open: boolean) => {
      setUserFormState((prev) => ({ ...prev, open }));
      if (!open && actionNew) {
        updateParams({ action: null }, { replace: true });
      }
    },
    [actionNew, updateParams],
  );

  const effectiveUserFormState =
    actionNew && canMutate && !userFormState.open
      ? { open: true, mode: 'create' as const, user: null }
      : userFormState;

  const openCreateSubscription = useCallback((userId: number) => {
    setSubFormState({ open: true, mode: 'create', defaultUserId: userId, subscription: null });
  }, []);

  const openEditSubscription = useCallback(
    (subscription: Schemas['SubscriptionDTO']) => {
      if (activeSubId !== null) {
        updateParams({ sub: null });
      }
      setSubFormState({ open: true, mode: 'edit', defaultUserId: subscription.user_id, subscription });
    },
    [activeSubId, updateParams],
  );

  const setSubFormOpen = useCallback((open: boolean) => {
    setSubFormState((prev) => ({ ...prev, open }));
  }, []);

  const requestDeleteUser = useCallback((user: Schemas['UserDTO']) => {
    setDeleteError(null);
    setDeleteTarget(user);
  }, []);

  const closeDeleteDialog = useCallback(() => {
    setDeleteTarget(null);
    setDeleteError(null);
  }, []);

  const confirmDeleteUser = useCallback(async () => {
    if (!deleteTarget) return;
    setDeleteError(null);
    try {
      await deleteUserMutation.mutateAsync(deleteTarget);
    } catch {
      // Handled via deleteUserMutation.onError
    }
  }, [deleteTarget, deleteUserMutation]);

  const allUsers = useMemo(() => usersQuery.data?.items ?? [], [usersQuery.data?.items]);
  const activeCount = useMemo(() => allUsers.filter((u) => u.status === 'active').length, [allUsers]);
  const disabledCount = useMemo(() => allUsers.filter((u) => u.status === 'disabled').length, [allUsers]);

  const filteredUsers = useMemo(() => {
    const q = searchQueryParam.trim().toLowerCase();
    return allUsers.filter((u) => {
      if (statusFilter && u.status !== statusFilter) return false;
      if (!q) return true;
      const userSubs = subsByUserId.get(u.id) ?? [];
      const matchesSub = userSubs.some(
        (s) =>
          s.name.toLowerCase().includes(q) ||
          extractSubscriptionOnlineIps(s).some((ip) => ip.toLowerCase().includes(q)),
      );
      return (
        u.username.toLowerCase().includes(q) ||
        u.display_name.toLowerCase().includes(q) ||
        u.telegram_id.toLowerCase().includes(q) ||
        extractSubscriptionOnlineIps(u.connected_ip).some((ip) => ip.toLowerCase().includes(q)) ||
        matchesSub
      );
    });
  }, [allUsers, statusFilter, searchQueryParam, subsByUserId]);

  const activeFilterCount = (statusFilter ? 1 : 0) + (searchQueryParam.trim() ? 1 : 0);
  const isFiltered = activeFilterCount > 0;

  const errorMessage = usersQuery.isError
    ? usersQuery.error instanceof ApiError
      ? usersQuery.error.error
      : t('users.loadError')
    : null;

  const subsError = allSubsQuery.isError
    ? allSubsQuery.error instanceof ApiError
      ? allSubsQuery.error.error
      : t('users.expanded.loadError')
    : null;

  return {
    statusFilter,
    searchQueryParam,
    activeSubId,
    activeSub,
    subsByUserId,
    subsLoading: allSubsQuery.isLoading,
    subsError,
    retrySubs: () => void allSubsQuery.refetch(),
    expandedUserIds,
    toggleExpandedUser,
    userFormState: effectiveUserFormState,
    openCreateUser,
    openEditUser,
    setUserFormOpen,
    subFormState,
    openCreateSubscription,
    openEditSubscription,
    setSubFormOpen,
    deleteTarget,
    deleteError,
    deletingUser: deleteUserMutation.isPending,
    requestDeleteUser,
    closeDeleteDialog,
    confirmDeleteUser,
    allUsers,
    activeCount,
    disabledCount,
    filteredUsers,
    activeFilterCount,
    isFiltered,
    isLoading: usersQuery.isLoading,
    errorMessage,
    retryList: () => void usersQuery.refetch(),
    setSearch: (val: string) => updateParams({ search: val || null }),
    setStatusFilter: (val: UserStatusFilter) => updateParams({ status: val || null }),
    resetFilters: () => updateParams({ status: null, search: null }),
    openDelivery: (subId: number) => updateParams({ sub: String(subId) }),
    closeDelivery: () => updateParams({ sub: null }),
  };
}
