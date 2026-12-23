import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { DEFAULT_LIST_PAGE_SIZE, parseListOffset, parseListPageSize } from '@/common/listPaginationParams';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';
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
  const urlSearch = searchParams.get('q') ?? searchParams.get('search') ?? '';
  const [prevUrlSearch, setPrevUrlSearch] = useState(urlSearch);
  const [searchText, setSearchText] = useState(urlSearch);
  if (urlSearch !== prevUrlSearch) {
    setPrevUrlSearch(urlSearch);
    setSearchText(urlSearch);
  }
  const searchDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    if (searchDebounceRef.current) {
      clearTimeout(searchDebounceRef.current);
      searchDebounceRef.current = null;
    }
  }, [urlSearch]);
  useEffect(
    () => () => {
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
    },
    [],
  );
  const pageSize = parseListPageSize(searchParams.get('limit'));
  const offset = parseListOffset(searchParams.get('offset'));
  const page = Math.floor(offset / pageSize);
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

  const listParams = useMemo(
    () => ({
      status: statusFilter || undefined,
      q: urlSearch.trim() || undefined,
      limit: pageSize,
      offset,
    }),
    [statusFilter, urlSearch, pageSize, offset],
  );

  const usersQuery = useQuery({
    queryKey: usersKeys.all(listParams),
    queryFn: ({ signal }) => usersApi.list(listParams, { signal }),
    placeholderData: keepPreviousData,
  });

  const allUsersForPickerQuery = useQuery({
    queryKey: usersKeys.all(),
    queryFn: ({ signal }) => usersApi.list(undefined, { signal }),
    enabled: subFormState.open,
    retry: false,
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

  const users = useMemo(() => usersQuery.data?.items ?? [], [usersQuery.data?.items]);
  const totalUsers = usersQuery.data?.total ?? users.length;
  const pickerUsers = useMemo(
    () => allUsersForPickerQuery.data?.items ?? users,
    [allUsersForPickerQuery.data?.items, users],
  );

  const activeFilterCount = (statusFilter ? 1 : 0) + (urlSearch.trim() ? 1 : 0);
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
    searchText,
    page,
    pageSize,
    offset,
    totalUsers,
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
    users,
    pickerUsers,
    activeFilterCount,
    isFiltered,
    isLoading: usersQuery.isLoading,
    errorMessage,
    retryList: () => void usersQuery.refetch(),
    setSearch: (val: string) => {
      setSearchText(val);
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
      const trimmed = val.trim() || null;
      if (!trimmed) {
        updateParams({ q: null, search: null, offset: null });
        return;
      }
      searchDebounceRef.current = setTimeout(() => {
        searchDebounceRef.current = null;
        updateParams({ q: trimmed, search: null, offset: null });
      }, 250);
    },
    setStatusFilter: (val: UserStatusFilter) => updateParams({ status: val || null, offset: null }),
    setPageSize: (nextSize: number) =>
      updateParams({ limit: nextSize === DEFAULT_LIST_PAGE_SIZE ? null : String(nextSize), offset: null }),
    setPage: (nextPage: number) => {
      const safePage = Math.max(0, nextPage);
      updateParams({ offset: safePage === 0 ? null : String(safePage * pageSize) });
    },
    resetFilters: () => {
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
      searchDebounceRef.current = null;
      setSearchText('');
      updateParams({ status: null, q: null, search: null, offset: null });
    },
    openDelivery: (subId: number) => updateParams({ sub: String(subId) }),
    closeDelivery: () => updateParams({ sub: null }),
  };
}
