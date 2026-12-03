import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { SubscriptionDTO, UserDTO, UserStatus } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useI18n } from '@/i18n';
import { extractSubscriptionOnlineIps, subscriptionsApi, subscriptionsKeys } from '@/modules/subscriptions';
import { usersApi, usersKeys } from '../api/users.queries';
import { groupSubscriptionsByUserId } from '../model/ipActivity';

export type UserStatusFilter = '' | UserStatus;

export function useUsersPage() {
  const { t } = useI18n();
  const [searchParams, updateParams] = useSyncedSearchParams();

  const rawStatus = searchParams.get('status') ?? '';
  const statusFilter: UserStatusFilter = rawStatus === 'active' || rawStatus === 'disabled' ? rawStatus : '';
  const searchQueryParam = searchParams.get('search') ?? '';
  const subParam = searchParams.get('sub') ?? '';
  const activeSubId = /^\d+$/.test(subParam) ? Number.parseInt(subParam, 10) : null;

  const [userFormState, setUserFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    user: UserDTO | null;
  }>({ open: false, mode: 'create', user: null });

  const [subFormState, setSubFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    defaultUserId?: number;
    subscription: SubscriptionDTO | null;
  }>({ open: false, mode: 'create', subscription: null });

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

  return {
    statusFilter,
    searchQueryParam,
    activeSubId,
    subsByUserId,
    userFormState,
    setUserFormState,
    subFormState,
    setSubFormState,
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
    closeDelivery: () => updateParams({ sub: null }),
  };
}
