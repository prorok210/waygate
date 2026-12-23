import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useBlocker } from '@tanstack/react-router';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { DEFAULT_LIST_PAGE_SIZE, parseListOffset, parseListPageSize } from '@/common/listPaginationParams';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { useDirtyGuard } from '@/modules/live';
import type { MirrorsSectionView } from '@/modules/mirrors';
import { subscriptionsApi, subscriptionsKeys } from '../api/subscriptions.queries';

export type SubscriptionStatusFilter = '' | Schemas['SubscriptionStatus'];
export type SubscriptionsTab = 'subscriptions' | 'groups' | 'mirrors';

type PendingMirrorLeave =
  { kind: 'tab'; tab: SubscriptionsTab } | { kind: 'section'; section: MirrorsSectionView };

function resolveMirrorSection(raw: string | null): MirrorsSectionView {
  if (raw === 'manual' || raw === 'defaults') return raw;
  return 'managed';
}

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
  const { canMutate } = useOptionalAuth();
  const [searchParams, updateSearchParams] = useSyncedSearchParams();

  const rawTab = searchParams.get('tab');
  const activeTab: SubscriptionsTab =
    rawTab === 'mirrors' ? 'mirrors' : rawTab === 'groups' ? 'groups' : 'subscriptions';
  const activeMirrorSection: MirrorsSectionView = resolveMirrorSection(searchParams.get('section'));
  const actionNew = searchParams.get('action') === 'new';
  const actionNewSub = actionNew && activeTab === 'subscriptions' && canMutate;
  const actionNewMirror = actionNew && activeTab === 'mirrors' && canMutate;
  const [mirrorDefaultsDirty, setMirrorDefaultsDirty] = useState(false);
  const [pendingMirrorLeave, setPendingMirrorLeave] = useState<PendingMirrorLeave | null>(null);
  const allowLeaveRef = useRef(false);
  const searchDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
    },
    [],
  );

  const isMirrorDefaultsDirty =
    canMutate && activeTab === 'mirrors' && activeMirrorSection === 'defaults' && mirrorDefaultsDirty;

  const setMirrorDefaultsDirtyStable = useCallback((dirty: boolean) => {
    setMirrorDefaultsDirty(dirty);
  }, []);

  useDirtyGuard({
    isDirty: isMirrorDefaultsDirty,
    scope: 'subscription',
    message: t('settings.dirtyTabDialog.guardMessage'),
  });

  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) =>
      isMirrorDefaultsDirty && !allowLeaveRef.current && current.pathname !== next.pathname,
    withResolver: true,
    enableBeforeUnload: false,
  });

  const statusParam = (searchParams.get('status') ?? '') as SubscriptionStatusFilter;
  const validStatus: SubscriptionStatusFilter = VALID_STATUS_VALUES.includes(statusParam) ? statusParam : '';
  const userIdParam = searchParams.get('user_id') ?? '';
  const parsedUserId = /^\d+$/.test(userIdParam) ? Number.parseInt(userIdParam, 10) : undefined;
  const subParam = searchParams.get('sub') ?? '';
  const parsedSubId = /^\d+$/.test(subParam) ? Number.parseInt(subParam, 10) : null;

  const urlSearch = searchParams.get('q') ?? searchParams.get('search') ?? '';
  const [prevUrlSearch, setPrevUrlSearch] = useState(urlSearch);
  const [searchText, setSearchText] = useState(urlSearch);
  if (urlSearch !== prevUrlSearch) {
    setPrevUrlSearch(urlSearch);
    setSearchText(urlSearch);
  }
  useEffect(() => {
    if (searchDebounceRef.current) {
      clearTimeout(searchDebounceRef.current);
      searchDebounceRef.current = null;
    }
  }, [urlSearch]);
  const pageSize = parseListPageSize(searchParams.get('limit'));
  const offset = parseListOffset(searchParams.get('offset'));
  const page = Math.floor(offset / pageSize);

  const [formState, setFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    subscription: Schemas['SubscriptionDTO'] | null;
  }>({ open: false, mode: 'create', subscription: null });
  const [deleteTarget, setDeleteTarget] = useState<Schemas['SubscriptionDTO'] | null>(null);
  const [localMirrorCreateOpen, setLocalMirrorCreateOpen] = useState(false);
  const [resettingId, setResettingId] = useState<number | null>(null);

  const listParams = useMemo(
    () => ({
      user_id: parsedUserId,
      status: validStatus || undefined,
      q: urlSearch.trim() || undefined,
      limit: pageSize,
      offset,
    }),
    [parsedUserId, validStatus, urlSearch, pageSize, offset],
  );

  const subscriptionsQuery = useQuery({
    queryKey: subscriptionsKeys.list(listParams),
    queryFn: ({ signal }) => subscriptionsApi.list(listParams, { signal }),
    placeholderData: keepPreviousData,
  });

  const resetTrafficMutation = useMutation({
    mutationFn: (sub: Schemas['SubscriptionDTO']) => {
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

  const subscriptions = useMemo(() => subscriptionsQuery.data?.items ?? [], [subscriptionsQuery.data?.items]);
  const totalSubs = subscriptionsQuery.data?.total ?? subscriptions.length;

  const activeDeliverySub = useMemo(
    () => (parsedSubId !== null ? (subscriptions.find((s) => s.id === parsedSubId) ?? null) : null),
    [subscriptions, parsedSubId],
  );

  const activeFilterCount = (validStatus ? 1 : 0) + (parsedUserId ? 1 : 0) + (urlSearch.trim() ? 1 : 0);
  const isFiltered = activeFilterCount > 0;

  const errorMessage = subscriptionsQuery.isError
    ? subscriptionsQuery.error instanceof ApiError
      ? subscriptionsQuery.error.error
      : t('subscriptions.loadError')
    : null;

  const clearPendingSearchDebounce = () => {
    if (searchDebounceRef.current) {
      clearTimeout(searchDebounceRef.current);
      searchDebounceRef.current = null;
    }
  };

  const commitTab = (next: SubscriptionsTab) => {
    clearPendingSearchDebounce();
    setMirrorDefaultsDirty(false);
    updateSearchParams(
      next === 'mirrors'
        ? { tab: 'mirrors', sub: null, action: null }
        : next === 'groups'
          ? { tab: 'groups', sub: null, section: null, action: null }
          : { tab: null, section: null, action: null },
    );
  };

  const commitMirrorSection = (next: MirrorsSectionView) => {
    clearPendingSearchDebounce();
    setMirrorDefaultsDirty(false);
    updateSearchParams({
      tab: 'mirrors',
      sub: null,
      section: next === 'managed' ? null : next,
      action: null,
    });
  };

  return {
    canMutate,
    activeTab,
    activeMirrorSection,
    pendingMirrorLeave: pendingMirrorLeave !== null || blocker.status === 'blocked',
    onMirrorDefaultsDirtyChange: setMirrorDefaultsDirtyStable,
    setActiveTab: (next: SubscriptionsTab) => {
      if (next === activeTab) return;
      if (isMirrorDefaultsDirty) {
        setPendingMirrorLeave({ kind: 'tab', tab: next });
        return;
      }
      commitTab(next);
    },
    setMirrorSection: (next: MirrorsSectionView) => {
      if (next === activeMirrorSection) return;
      if (isMirrorDefaultsDirty) {
        setPendingMirrorLeave({ kind: 'section', section: next });
        return;
      }
      commitMirrorSection(next);
    },
    cancelMirrorLeave: () => {
      setPendingMirrorLeave(null);
      blocker.reset?.();
    },
    confirmMirrorLeave: () => {
      if (blocker.status === 'blocked') {
        allowLeaveRef.current = true;
        setMirrorDefaultsDirty(false);
        setPendingMirrorLeave(null);
        blocker.proceed();
        return;
      }
      if (!pendingMirrorLeave) return;
      const target = pendingMirrorLeave;
      setPendingMirrorLeave(null);
      if (target.kind === 'tab') {
        commitTab(target.tab);
      } else {
        commitMirrorSection(target.section);
      }
    },
    validStatus,
    parsedUserId,
    parsedSubId,
    searchText,
    page,
    pageSize,
    offset,
    totalSubs,
    mirrorCreateOpen: localMirrorCreateOpen || actionNewMirror,
    setMirrorCreateOpen: (open: boolean) => {
      setLocalMirrorCreateOpen(open);
      if (!open && actionNewMirror) {
        updateSearchParams({ action: null }, { replace: true });
      }
    },
    formState:
      actionNewSub && !formState.open
        ? { open: true, mode: 'create' as const, subscription: null }
        : formState,
    setFormState: (
      next:
        | { open: boolean; mode: 'create' | 'edit'; subscription: Schemas['SubscriptionDTO'] | null }
        | ((prev: {
            open: boolean;
            mode: 'create' | 'edit';
            subscription: Schemas['SubscriptionDTO'] | null;
          }) => { open: boolean; mode: 'create' | 'edit'; subscription: Schemas['SubscriptionDTO'] | null }),
    ) => {
      const effectiveFormState =
        actionNewSub && !formState.open
          ? { open: true, mode: 'create' as const, subscription: null }
          : formState;
      const resolved = typeof next === 'function' ? next(effectiveFormState) : next;
      setFormState(resolved);
      if (!resolved.open && actionNewSub) {
        updateSearchParams({ action: null }, { replace: true });
      }
    },
    deleteTarget,
    setDeleteTarget,
    resettingId,
    subscriptions,
    activeDeliverySub,
    activeFilterCount,
    isFiltered,
    isPending: subscriptionsQuery.isPending,
    isLoading: subscriptionsQuery.isLoading,
    errorMessage,
    retryList: () => void subscriptionsQuery.refetch(),
    resettingTraffic: resetTrafficMutation.isPending,
    resetTraffic: (sub: Schemas['SubscriptionDTO']) => resetTrafficMutation.mutate(sub),
    deleting: deleteMutation.isPending,
    confirmDelete: async () => {
      if (deleteTarget) {
        await deleteMutation.mutateAsync(deleteTarget.id);
      }
    },
    setSearch: (val: string) => {
      setSearchText(val);
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
      const trimmed = val.trim() || null;
      if (!trimmed) {
        updateSearchParams({ q: null, search: null, offset: null });
        return;
      }
      searchDebounceRef.current = setTimeout(() => {
        searchDebounceRef.current = null;
        updateSearchParams({ q: trimmed, search: null, offset: null });
      }, 250);
    },
    setUserFilter: (val: string) => updateSearchParams({ user_id: val || null, offset: null }),
    setStatusFilter: (val: SubscriptionStatusFilter) =>
      updateSearchParams({ status: val || null, offset: null }),
    setPageSize: (nextSize: number) =>
      updateSearchParams({
        limit: nextSize === DEFAULT_LIST_PAGE_SIZE ? null : String(nextSize),
        offset: null,
      }),
    setPage: (nextPage: number) => {
      const safePage = Math.max(0, nextPage);
      updateSearchParams({ offset: safePage === 0 ? null : String(safePage * pageSize) });
    },
    openDelivery: (subId: number) => updateSearchParams({ sub: String(subId) }),
    closeDelivery: () => updateSearchParams({ sub: null }),
    resetAllFilters: () => {
      if (searchDebounceRef.current) clearTimeout(searchDebounceRef.current);
      searchDebounceRef.current = null;
      setSearchText('');
      updateSearchParams({ status: null, user_id: null, q: null, search: null, offset: null });
    },
  };
}
