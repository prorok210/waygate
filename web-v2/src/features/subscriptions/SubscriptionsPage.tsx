import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, subscriptionsApi, usersApi } from '../../api/queries';
import type { SubscriptionDTO, SubscriptionStatus } from '../../api/types';
import { NavSubs, Plus } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  SegmentedQuotaBar,
  Select,
  StatusBadge,
  SubHeaderStrip,
  TextInput,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import { cn } from '../../lib/cn';
import { SubscriptionDeliveryDrawer } from './SubscriptionDeliveryDrawer';
import { SubscriptionFormModal } from './SubscriptionFormModal';
import { formatDateShortUTC, formatResetStrategy } from './formatters';

type StatusFilter = '' | SubscriptionStatus;

const STATUS_FILTERS: ReadonlyArray<{ value: StatusFilter; label: string }> = [
  { value: '', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'disabled', label: 'Disabled' },
  { value: 'expired', label: 'Expired' },
  { value: 'limited', label: 'Limited' },
];

export function SubscriptionsPage() {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [searchParams, updateSearchParams] = useSyncedSearchParams();

  const statusParam = (searchParams.get('status') ?? '') as StatusFilter;
  const validStatus: StatusFilter = STATUS_FILTERS.some((f) => f.value === statusParam) ? statusParam : '';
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
    queryKey: queryKeys.subscriptions.list(listParams),
    queryFn: () => subscriptionsApi.list(listParams),
  });

  const usersQuery = useQuery({
    queryKey: queryKeys.users.all(),
    queryFn: () => usersApi.list(),
  });

  const resetTrafficMutation = useMutation({
    mutationFn: (sub: SubscriptionDTO) => {
      setResettingId(sub.id);
      return subscriptionsApi.patch(sub.id, { reset_traffic: true });
    },
    onSuccess: async (updated) => {
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
        queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(updated.user_id) }),
      ]);
      toast({
        severity: 'success',
        title: 'Traffic counter reset',
        description: `Reset traffic usage to 0 for ${updated.username} / ${updated.name}.`,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to reset subscription traffic.';
      toast({ severity: 'error', title: 'Reset failed', description: msg });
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
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
        queryClient.invalidateQueries({ queryKey: ['users'] }),
      ]);
      toast({ severity: 'success', title: 'Subscription deleted' });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to delete subscription.';
      toast({ severity: 'error', title: 'Delete failed', description: msg });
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
        (s.connected_ip ?? '').toLowerCase().includes(q),
    );
  }, [allSubs, searchText]);

  const activeDeliverySub = useMemo(
    () => (parsedSubId !== null ? (allSubs.find((s) => s.id === parsedSubId) ?? null) : null),
    [allSubs, parsedSubId],
  );

  const isFiltered = Boolean(validStatus || parsedUserId || searchText.trim());

  const columns: DataTableColumn<SubscriptionDTO>[] = [
    {
      key: 'name',
      header: 'Name / User',
      renderCell: (sub) => (
        <TwoLineEntityCell
          title={sub.name}
          subtitle={`${sub.username} · ${sub.xray_email}`}
          to={`/users/${sub.user_id}`}
          className="max-w-[165px] xl:max-w-none"
        />
      ),
    },
    {
      key: 'status',
      header: 'Status',
      renderCell: (sub) => <StatusBadge variant={sub.status} />,
    },
    {
      key: 'usage',
      header: 'Usage',
      renderCell: (sub) => (
        <div className="min-w-[115px] xl:min-w-[170px]">
          <SegmentedQuotaBar
            usedBytes={sub.traffic_used_bytes}
            limitBytes={sub.traffic_limit_bytes}
            status={sub.status}
            resetPeriod={formatResetStrategy(sub.traffic_reset_strategy)}
          />
        </div>
      ),
    },
    {
      key: 'expiry',
      header: 'Expiry',
      renderCell: (sub) => (
        <span className="type-mono-sm whitespace-nowrap text-[#A0A4B8]">
          {formatDateShortUTC(sub.expire_at)}
        </span>
      ),
    },
    {
      key: 'chains',
      header: 'Chains',
      renderCell: (sub) => (
        <span className="waygate-pill inline-flex h-6 items-center rounded-full border border-white/10 bg-[#111118] px-2.5 text-[0.75rem] whitespace-nowrap text-[#A0A4B8]">
          {sub.chains.length === 0
            ? 'None'
            : `${sub.chains.length} ${sub.chains.length === 1 ? 'chain' : 'chains'}`}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (sub) => (
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          <Button
            variant={parsedSubId === sub.id ? 'primary' : 'secondary'}
            size="sm"
            onClick={() => updateSearchParams({ sub: String(sub.id) })}
          >
            Delivery / QR
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={resettingId === sub.id && resetTrafficMutation.isPending}
            onClick={() => resetTrafficMutation.mutate(sub)}
          >
            Reset Traffic
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setFormState({ open: true, mode: 'edit', subscription: sub })}
          >
            Edit
          </Button>
          <Button variant="danger-outline" size="sm" onClick={() => setDeleteTarget(sub)}>
            Delete
          </Button>
        </div>
      ),
    },
  ];

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <TextInput
          aria-label="Search subscriptions"
          name="subscription-search"
          spellCheck={false}
          value={searchText}
          placeholder="Search name, username, IP…"
          className="w-full sm:w-64"
          onChange={(e) => {
            const val = e.target.value;
            setSearchText(val);
            updateSearchParams({ search: val.trim() || null });
          }}
        />
        <Select
          aria-label="Filter by user"
          name="user_id"
          value={parsedUserId ? String(parsedUserId) : ''}
          className="w-full sm:w-48"
          onChange={(e) => updateSearchParams({ user_id: e.target.value || null })}
        >
          <option value="">All users</option>
          {(usersQuery.data?.items ?? []).map((u) => (
            <option key={u.id} value={String(u.id)}>
              {u.username}
            </option>
          ))}
        </Select>
      </div>

      <div
        role="group"
        aria-label="Subscription status filter"
        className="flex flex-wrap items-center gap-1.5"
      >
        {STATUS_FILTERS.map((f) => {
          const active = validStatus === f.value;
          return (
            <button
              key={f.label}
              type="button"
              aria-pressed={active}
              onClick={() => updateSearchParams({ status: f.value || null })}
              className={cn(
                'waygate-touch-target inline-flex h-8 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border-[#9D86FF]/40 text-[#F8FAFC]'
                  : 'border-white/10 bg-[#0D0D14] text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {f.label}
            </button>
          );
        })}
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Users', to: '/users' }, { label: 'Subscriptions' }]}
        title="Subscriptions"
        freshness={`${filteredSubs.length} subscription${filteredSubs.length === 1 ? '' : 's'} shown`}
        subContext={{
          label: 'Users and Subscriptions views',
          items: [
            { label: 'Users', to: '/users', active: false },
            { label: 'Subscriptions', to: '/subscriptions', active: true },
          ],
        }}
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => setFormState({ open: true, mode: 'create', subscription: null })}
          >
            New Subscription
          </Button>
        }
      />

      <DataTable
        variant="pill-list"
        rows={filteredSubs}
        columns={columns}
        getRowKey={(s) => s.id}
        loading={subscriptionsQuery.isLoading}
        error={
          subscriptionsQuery.isError
            ? subscriptionsQuery.error instanceof ApiError
              ? subscriptionsQuery.error.error
              : 'Unable to load subscriptions.'
            : null
        }
        onRetry={() => void subscriptionsQuery.refetch()}
        isFiltered={isFiltered}
        toolbar={toolbar}
        emptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title="No subscriptions configured"
            description="Create a subscription profile for a user to issue VLESS, Clash, and Sing-Box delivery links."
            primaryAction={{
              label: 'New Subscription',
              leftIcon: <Plus size={16} />,
              onClick: () => setFormState({ open: true, mode: 'create', subscription: null }),
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title="No subscriptions match current filters"
            description="Clear status, user, or search filters to view all configured subscriptions."
            primaryAction={{
              label: 'Reset Filters',
              onClick: () => {
                setSearchText('');
                updateSearchParams({ status: null, user_id: null, search: null });
              },
            }}
          />
        }
      />

      <SubscriptionDeliveryDrawer
        open={parsedSubId !== null}
        onOpenChange={(next) => {
          if (!next) {
            updateSearchParams({ sub: null });
          }
        }}
        subscriptionId={parsedSubId}
        initialSubscription={activeDeliverySub}
        onEditSubscription={(sub) => {
          setFormState({ open: true, mode: 'edit', subscription: sub });
        }}
      />

      <SubscriptionFormModal
        open={formState.open}
        onOpenChange={(next) => setFormState((prev) => ({ ...prev, open: next }))}
        mode={formState.mode}
        subscription={formState.subscription}
        defaultUserId={formState.mode === 'create' ? parsedUserId : undefined}
        users={usersQuery.data?.items}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={deleteTarget ? `Delete subscription ${deleteTarget.name}?` : 'Delete subscription?'}
        description={
          deleteTarget
            ? `This permanently deletes ${deleteTarget.username} / ${deleteTarget.name} and invalidates its subscription URL and credentials in Xray.`
            : ''
        }
        confirmLabel="Delete Subscription"
        cancelLabel="Cancel"
        loading={deleteMutation.isPending}
        onConfirm={async () => {
          if (deleteTarget) {
            await deleteMutation.mutateAsync(deleteTarget.id);
          }
        }}
      />
    </div>
  );
}
