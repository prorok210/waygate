import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, usersApi } from '../../api/queries';
import type { SubscriptionDTO, UserDTO, UserStatus } from '../../api/types';
import { NavUsers, Plus } from '../../components/icons';
import {
  Button,
  DataTable,
  EmptyState,
  SegmentedQuotaBar,
  StatusBadge,
  SubHeaderStrip,
  TextInput,
  TwoLineEntityCell,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { useSyncedSearchParams } from '../../hooks/useSyncedSearchParams';
import { cn } from '../../lib/cn';
import { SubscriptionDeliveryDrawer, SubscriptionFormModal } from '../subscriptions';
import { UserFormModal } from './UserFormModal';
import { UserSubscriptionsAccordion } from './UserSubscriptionsAccordion';

type StatusFilter = '' | UserStatus;

function parseExpandedParam(raw: string | null): Set<string | number> {
  if (!raw) return new Set();
  const ids = raw
    .split(',')
    .map((part) => part.trim())
    .filter((part) => /^\d+$/.test(part))
    .map((part) => Number.parseInt(part, 10));
  return new Set(ids);
}

export function UsersPage() {
  const [searchParams, updateParams] = useSyncedSearchParams();

  const rawStatus = searchParams.get('status') ?? '';
  const statusFilter: StatusFilter = rawStatus === 'active' || rawStatus === 'disabled' ? rawStatus : '';
  const searchQueryParam = searchParams.get('search') ?? '';
  const expandedKeys = useMemo(() => parseExpandedParam(searchParams.get('expanded')), [searchParams]);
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

  const [activeDeliverySub, setActiveDeliverySub] = useState<SubscriptionDTO | null>(null);

  const usersQuery = useQuery({
    queryKey: queryKeys.users.all(),
    queryFn: () => usersApi.list(),
  });

  const handleToggleExpand = (key: string | number) => {
    const numKey = Number(key);
    const next = new Set(expandedKeys);
    if (next.has(numKey)) {
      next.delete(numKey);
    } else {
      next.add(numKey);
    }
    const serialized = Array.from(next).map(String).join(',');
    updateParams({ expanded: serialized || null });
  };

  const allUsers = useMemo(() => usersQuery.data?.items ?? [], [usersQuery.data?.items]);
  const activeCount = useMemo(() => allUsers.filter((u) => u.status === 'active').length, [allUsers]);
  const disabledCount = useMemo(() => allUsers.filter((u) => u.status === 'disabled').length, [allUsers]);

  const filteredUsers = useMemo(() => {
    const q = searchQueryParam.trim().toLowerCase();
    return allUsers.filter((u) => {
      if (statusFilter && u.status !== statusFilter) return false;
      if (!q) return true;
      return (
        u.username.toLowerCase().includes(q) ||
        u.display_name.toLowerCase().includes(q) ||
        u.telegram_id.toLowerCase().includes(q)
      );
    });
  }, [allUsers, statusFilter, searchQueryParam]);

  const isFiltered = Boolean(statusFilter || searchQueryParam.trim());

  const columns: DataTableColumn<UserDTO>[] = [
    {
      key: 'user',
      header: 'User',
      renderCell: (user) => (
        <div
          className="min-w-0"
          onClick={(e) => {
            if (e.target instanceof Element && e.target.closest('a,button,input,select,textarea')) {
              e.stopPropagation();
            }
          }}
        >
          <TwoLineEntityCell
            title={user.username}
            subtitle={`${user.display_name || '—'} · ${user.telegram_id || '—'}`}
            to={`/users/${user.id}`}
          />
        </div>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      renderCell: (user) => <StatusBadge variant={user.status} />,
    },
    {
      key: 'subs',
      header: 'Subs',
      renderCell: (user) => (
        <span className="type-mono-sm whitespace-nowrap text-[#F8FAFC]">
          {user.active_subscriptions_count} / {user.subscriptions_count} active
        </span>
      ),
    },
    {
      key: 'traffic',
      header: 'Total Traffic',
      renderCell: (user) => (
        <div className="min-w-[160px]">
          <SegmentedQuotaBar
            usedBytes={user.total_traffic_used_bytes}
            limitBytes={user.total_traffic_limit_bytes}
          />
        </div>
      ),
    },
    {
      key: 'online_ip',
      header: 'Online IP',
      renderCell: (user) =>
        user.connected_ip ? (
          <span translate="no" className="type-mono-sm whitespace-nowrap text-[#4FD1C5]">
            {user.connected_ip}
          </span>
        ) : (
          <span className="type-meta text-[#8B8FA3]">Offline</span>
        ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (user) => (
        <div className="flex items-center justify-end gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              setSubFormState({
                open: true,
                mode: 'create',
                defaultUserId: user.id,
                subscription: null,
              });
            }}
          >
            + Sub
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              setUserFormState({ open: true, mode: 'edit', user });
            }}
          >
            Edit
          </Button>
        </div>
      ),
    },
  ];

  const statusTabs: ReadonlyArray<{ value: StatusFilter; label: string; count: number }> = [
    { value: '', label: 'All', count: allUsers.length },
    { value: 'active', label: 'Active', count: activeCount },
    { value: 'disabled', label: 'Disabled', count: disabledCount },
  ];

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-3">
      <TextInput
        aria-label="Search users"
        name="user-search"
        spellCheck={false}
        value={searchQueryParam}
        placeholder="Search username, name, @tg…"
        className="w-full sm:w-72"
        onChange={(e) => updateParams({ search: e.target.value || null })}
      />

      <div role="group" aria-label="User status filter" className="flex flex-wrap items-center gap-1.5">
        {statusTabs.map((tab) => {
          const active = statusFilter === tab.value;
          return (
            <button
              key={tab.label}
              type="button"
              aria-pressed={active}
              onClick={() => updateParams({ status: tab.value || null })}
              className={cn(
                'waygate-touch-target inline-flex h-8 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border-[#9D86FF]/40 text-[#F8FAFC]'
                  : 'border-white/10 bg-[#0D0D14] text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              {tab.label} ({tab.count})
            </button>
          );
        })}
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Users' }, { label: 'Users & Subscriptions' }]}
        title="Users & Subscriptions"
        freshness={`${allUsers.length} users (${activeCount} active) · Click row to expand nested subscriptions`}
        subContext={{
          label: 'Users and Subscriptions views',
          items: [
            { label: 'Users', to: '/users', active: true },
            { label: 'Subscriptions', to: '/subscriptions', active: false },
          ],
        }}
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => setUserFormState({ open: true, mode: 'create', user: null })}
          >
            New User
          </Button>
        }
      />

      <DataTable
        variant="pill-list"
        rows={filteredUsers}
        columns={columns}
        getRowKey={(u) => u.id}
        loading={usersQuery.isLoading}
        error={
          usersQuery.isError
            ? usersQuery.error instanceof ApiError
              ? usersQuery.error.error
              : 'Unable to load users.'
            : null
        }
        onRetry={() => void usersQuery.refetch()}
        isFiltered={isFiltered}
        toolbar={toolbar}
        onRowClick={(u) => handleToggleExpand(u.id)}
        expandable={{
          expandedKeys,
          onToggle: (key) => handleToggleExpand(key),
          renderExpanded: (user) => (
            <UserSubscriptionsAccordion
              user={user}
              isExpanded={expandedKeys.has(user.id)}
              activeDeliverySubId={activeSubId}
              onOpenDelivery={(sub) => {
                setActiveDeliverySub(sub);
                updateParams({ sub: String(sub.id) });
              }}
              onAddSubscription={(targetUser) =>
                setSubFormState({
                  open: true,
                  mode: 'create',
                  defaultUserId: targetUser.id,
                  subscription: null,
                })
              }
              onEditSubscription={(sub) =>
                setSubFormState({
                  open: true,
                  mode: 'edit',
                  defaultUserId: sub.user_id,
                  subscription: sub,
                })
              }
            />
          ),
        }}
        emptyState={
          <EmptyState
            icon={<NavUsers size={20} />}
            title="No VPN users yet"
            description="Create a user account and optional initial subscription to issue client links."
            primaryAction={{
              label: 'New User',
              leftIcon: <Plus size={16} />,
              onClick: () => setUserFormState({ open: true, mode: 'create', user: null }),
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavUsers size={20} />}
            title="No users match current filters"
            description="Clear the status or search query filter to view all users."
            primaryAction={{
              label: 'Reset Filters',
              onClick: () => updateParams({ status: null, search: null }),
            }}
          />
        }
      />

      <UserFormModal
        open={userFormState.open}
        onOpenChange={(next) => setUserFormState((prev) => ({ ...prev, open: next }))}
        mode={userFormState.mode}
        user={userFormState.user}
      />

      <SubscriptionFormModal
        open={subFormState.open}
        onOpenChange={(next) => setSubFormState((prev) => ({ ...prev, open: next }))}
        mode={subFormState.mode}
        subscription={subFormState.subscription}
        defaultUserId={subFormState.defaultUserId}
        users={allUsers}
      />

      <SubscriptionDeliveryDrawer
        open={activeSubId !== null}
        onOpenChange={(next) => {
          if (!next) {
            setActiveDeliverySub(null);
            updateParams({ sub: null });
          }
        }}
        subscriptionId={activeSubId}
        initialSubscription={activeDeliverySub}
        onEditSubscription={(sub) =>
          setSubFormState({
            open: true,
            mode: 'edit',
            defaultUserId: sub.user_id,
            subscription: sub,
          })
        }
      />
    </div>
  );
}
