import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { SubscriptionDTO, SubscriptionStatus } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';
import { extractSubscriptionOnlineIps } from '../model/formatters';

export type SubscriptionStatusFilter = '' | SubscriptionStatus;
export type SubscriptionsTab = 'subscriptions' | 'mirrors';

const VALID_STATUS_VALUES: readonly SubscriptionStatusFilter[] = [
  '',
  'active',
  'disabled',
  'expired',
  'limited',
];

export function useSubscriptionsPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();
  const [searchParams, updateSearchParams] = useSyncedSearchParams();

  const activeTab: SubscriptionsTab = searchParams.get('tab') === 'mirrors' ? 'mirrors' : 'subscriptions';

  const statusParam = (searchParams.get('status') ?? '') as SubscriptionStatusFilter;
  const validStatus: SubscriptionStatusFilter = VALID_STATUS_VALUES.includes(statusParam) ? statusParam : '';
  const userIdParam = searchParams.get('user_id') ?? '';
  const parsedUserId = /^\d+$/.test(userIdParam) ? Number.parseInt(userIdParam, 10) : undefined;
  const subParam = searchParams.get('sub') ?? '';
  const parsedSubId = /^\d+$/.test(subParam) ? Number.parseInt(subParam, 10) : null;

  const urlSearch = searchParams.get('search') ?? '';
  const [prevUrlSearch, setPrevUrlSearch] = useState(urlSearch);
  const [searchText, setSearchText] = useState(urlSearch);
  if (urlSearch !== prevUrlSearch) {
    setPrevUrlSearch(urlSearch);
    setSearchText(urlSearch);
  }

  const [formState, setFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    subscription: SubscriptionDTO | null;
  }>({ open: false, mode: 'create', subscription: null });
  const [deleteTarget, setDeleteTarget] = useState<SubscriptionDTO | null>(null);
  const [resettingId, setResettingId] = useState<number | null>(null);

  const listParams = useMemo(
    () => ({
      user_id: parsedUserId,
      status: validStatus || undefined,
    }),
    [parsedUserId, validStatus],
  );

  const subscriptionsQuery = useQuery({
    queryKey: subscriptionsKeys.list(listParams),
    queryFn: () => subscriptionsApi.list(listParams),
  });

  const resetTrafficMutation = useMutation({
    mutationFn: (sub: SubscriptionDTO) => {
      setResettingId(sub.id);
      return subscriptionsApi.patch(sub.id, { reset_traffic: true });
    },
    onSuccess: async (updated) => {
      queryClient.setQueryData(subscriptionsKeys.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: ['users', updated.user_id] }),
      ]);
      toast({
        severity: 'success',
        title: t('subscriptions.toasts.resetTrafficTitle'),
        description: t('subscriptions.toasts.resetTrafficDesc', {
          username: updated.username,
          name: updated.name,
        }),
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('subscriptions.toasts.resetFailedDesc');
      toast({ severity: 'error', title: t('subscriptions.toasts.resetFailedTitle'), description: msg });
    },
    onSettled: () => {
      setResettingId(null);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => subscriptionsApi.remove(id),
    onSuccess: async () => {
      if (deleteTarget && parsedSubId === deleteTarget.id) {
        updateSearchParams({ sub: null });
      }
      setDeleteTarget(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ]);
      toast({ severity: 'success', title: t('subscriptions.toasts.deletedTitle') });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : t('subscriptions.toasts.deleteFailedDesc');
      toast({ severity: 'error', title: t('subscriptions.toasts.deleteFailedTitle'), description: msg });
    },
  });

  const allSubs = useMemo(() => subscriptionsQuery.data?.items ?? [], [subscriptionsQuery.data?.items]);
  const filteredSubs = useMemo(() => {
    const q = searchText.trim().toLowerCase();
    if (!q) return allSubs;
    return allSubs.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.username.toLowerCase().includes(q) ||
        s.user_display_name.toLowerCase().includes(q) ||
        s.xray_email.toLowerCase().includes(q) ||
        extractSubscriptionOnlineIps(s).some((ip) => ip.toLowerCase().includes(q)),
    );
  }, [allSubs, searchText]);

  const activeDeliverySub = useMemo(
    () => (parsedSubId !== null ? (allSubs.find((s) => s.id === parsedSubId) ?? null) : null),
    [allSubs, parsedSubId],
  );

  const activeFilterCount = (validStatus ? 1 : 0) + (parsedUserId ? 1 : 0) + (searchText.trim() ? 1 : 0);
  const isFiltered = activeFilterCount > 0;

  const errorMessage = subscriptionsQuery.isError
    ? subscriptionsQuery.error instanceof ApiError
      ? subscriptionsQuery.error.error
      : t('subscriptions.loadError')
    : null;

  return {
    activeTab,
    setActiveTab: (next: SubscriptionsTab) =>
      updateSearchParams(next === 'mirrors' ? { tab: 'mirrors', sub: null } : { tab: null }),
    validStatus,
    parsedUserId,
    parsedSubId,
    searchText,
    formState,
    setFormState,
    deleteTarget,
    setDeleteTarget,
    resettingId,
    filteredSubs,
    activeDeliverySub,
    activeFilterCount,
    isFiltered,
    isLoading: subscriptionsQuery.isLoading,
    errorMessage,
    retryList: () => void subscriptionsQuery.refetch(),
    resettingTraffic: resetTrafficMutation.isPending,
    resetTraffic: (sub: SubscriptionDTO) => resetTrafficMutation.mutate(sub),
    deleting: deleteMutation.isPending,
    confirmDelete: async () => {
      if (deleteTarget) {
        await deleteMutation.mutateAsync(deleteTarget.id);
      }
    },
    setSearch: (val: string) => {
      setSearchText(val);
      updateSearchParams({ search: val.trim() || null });
    },
    setUserFilter: (val: string) => updateSearchParams({ user_id: val || null }),
    setStatusFilter: (val: SubscriptionStatusFilter) => updateSearchParams({ status: val || null }),
    openDelivery: (subId: number) => updateSearchParams({ sub: String(subId) }),
    closeDelivery: () => updateSearchParams({ sub: null }),
    resetAllFilters: () => {
      setSearchText('');
      updateSearchParams({ status: null, user_id: null, search: null });
    },
  };
}
