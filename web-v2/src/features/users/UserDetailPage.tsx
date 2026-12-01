import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ApiError } from '../../api/client';
import { queryKeys, subscriptionsApi, usersApi } from '../../api/queries';
import type { SubscriptionDTO, UserDetailDTO, UserStatus } from '../../api/types';
import { NavSubs, NavUsers, Plus } from '../../components/icons';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  SegmentedQuotaBar,
  Skeleton,
  StatusBadge,
  SubHeaderStrip,
  TwoLineEntityCell,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import {
  SubscriptionDeliveryDrawer,
  SubscriptionFormModal,
  formatBytesGiBNumber,
  formatDateShortUTC,
  formatDateTimeUTC,
  formatLimitDisplay,
  formatResetStrategy,
} from '../subscriptions';
import { UserFormModal } from './UserFormModal';

export function UserDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { toast } = useToast();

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
        queryClient.removeQueries({ queryKey: queryKeys.users.detail(userId), exact: true });
      }
    };
  }, [isValidId, queryClient, userId]);

  const [deliverySub, setDeliverySub] = useState<SubscriptionDTO | null>(null);
  const [subFormState, setSubFormState] = useState<{
    open: boolean;
    mode: 'create' | 'edit';
    subscription: SubscriptionDTO | null;
  }>({ open: false, mode: 'create', subscription: null });

  const [rotateSubTarget, setRotateSubTarget] = useState<SubscriptionDTO | null>(null);
  const [deleteSubTarget, setDeleteSubTarget] = useState<SubscriptionDTO | null>(null);
  const [resettingSubId, setResettingSubId] = useState<number | null>(null);

  const userQuery = useQuery<UserDetailDTO>({
    queryKey: queryKeys.users.detail(isValidId ? userId : 0),
    queryFn: () => usersApi.get(userId),
    enabled: isValidId && !isDeleted,
  });

  const invalidateUserAndSubs = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.users.detail(userId) }),
      queryClient.invalidateQueries({ queryKey: ['users'] }),
      queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
    ]);
  };

  const toggleUserStatusMutation = useMutation({
    mutationFn: (nextStatus: UserStatus) => usersApi.patch(userId, { status: nextStatus }),
    onSuccess: async (updated) => {
      setDisableConfirmOpen(false);
      await invalidateUserAndSubs();
      toast({
        severity: 'success',
        title: updated.status === 'disabled' ? 'User disabled' : 'User enabled',
        description:
          updated.status === 'disabled'
            ? `${updated.username} and all owned subscriptions are suspended.`
            : `${updated.username} is now active.`,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Unable to update user status.';
      toast({ severity: 'error', title: 'Status update failed', description: msg });
    },
  });

  const deleteUserMutation = useMutation({
    mutationFn: () => usersApi.remove(userId),
    onSuccess: async () => {
      deletedUserIdRef.current = userId;
      setDeletedUserId(userId);
      setDeleteUserConfirmOpen(false);
      toast({ severity: 'success', title: 'User deleted' });
      navigate('/users');
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ['users'],
          predicate: (query) => !(query.queryKey.length === 2 && query.queryKey[1] === userId),
        }),
        queryClient.invalidateQueries({ queryKey: ['subscriptions'] }),
      ]);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Unable to delete user.';
      toast({ severity: 'error', title: 'Delete failed', description: msg });
    },
  });

  const rotateTokenMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.rotateToken(subId),
    onSuccess: async (updated) => {
      setRotateSubTarget(null);
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.subscriptions.links(updated.id) }),
        invalidateUserAndSubs(),
      ]);
      toast({
        severity: 'success',
        title: 'Subscription token rotated',
        description: `Issued a new URL for ${updated.name}.`,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to rotate token.';
      toast({ severity: 'error', title: 'Rotation failed', description: msg });
    },
  });

  const resetTrafficMutation = useMutation({
    mutationFn: (sub: SubscriptionDTO) => {
      setResettingSubId(sub.id);
      return subscriptionsApi.patch(sub.id, { reset_traffic: true });
    },
    onSuccess: async (updated) => {
      queryClient.setQueryData(queryKeys.subscriptions.detail(updated.id), updated);
      await invalidateUserAndSubs();
      toast({
        severity: 'success',
        title: 'Traffic counter reset',
        description: `Reset usage to 0 for ${updated.name}.`,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to reset traffic.';
      toast({ severity: 'error', title: 'Reset failed', description: msg });
    },
    onSettled: () => {
      setResettingSubId(null);
    },
  });

  const deleteSubMutation = useMutation({
    mutationFn: (subId: number) => subscriptionsApi.remove(subId),
    onSuccess: async () => {
      if (deleteSubTarget && deliverySub?.id === deleteSubTarget.id) {
        setDeliverySub(null);
      }
      setDeleteSubTarget(null);
      await invalidateUserAndSubs();
      toast({ severity: 'success', title: 'Subscription deleted' });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to delete subscription.';
      toast({ severity: 'error', title: 'Delete failed', description: msg });
    },
  });

  if (!isValidId) {
    return (
      <EmptyState
        icon={<NavUsers size={20} />}
        title="Invalid user ID"
        description="The requested user identifier is not valid."
        primaryAction={{ label: 'Back to Users', onClick: () => navigate('/users') }}
      />
    );
  }

  if (isDeleted) {
    return null;
  }

  if (userQuery.isLoading) {
    return (
      <div className="flex flex-col gap-5">
        <Skeleton variant="card" height="84px" />
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Skeleton variant="card" />
          <Skeleton variant="card" />
        </div>
        <Skeleton variant="card" height="240px" />
      </div>
    );
  }

  if (userQuery.isError || !userQuery.data) {
    const isNotFound = userQuery.error instanceof ApiError && userQuery.error.status === 404;
    return (
      <EmptyState
        icon={<NavUsers size={20} />}
        title={isNotFound ? `User #${userId} not found` : 'Unable to load user'}
        description={
          isNotFound
            ? 'This user account may have been deleted.'
            : userQuery.error instanceof ApiError
              ? userQuery.error.error
              : 'An error occurred while loading the user profile.'
        }
        primaryAction={{ label: 'Back to Users', onClick: () => navigate('/users') }}
        secondaryAction={isNotFound ? undefined : { label: 'Retry', onClick: () => void userQuery.refetch() }}
      />
    );
  }

  const user = userQuery.data;

  const columns: DataTableColumn<SubscriptionDTO>[] = [
    {
      key: 'name',
      header: 'Name',
      renderCell: (sub) => (
        <TwoLineEntityCell
          title={sub.name}
          subtitle={sub.xray_email}
          className="max-w-[130px] xl:max-w-none"
        />
      ),
    },
    {
      key: 'status',
      header: 'Status',
      renderCell: (sub) => <StatusBadge variant={sub.status} />,
    },
    {
      key: 'chains',
      header: 'Chains & Client UUIDs',
      renderCell: (sub) =>
        sub.chains.length === 0 ? (
          <span className="type-meta text-[#8B8FA3]">None</span>
        ) : (
          <div className="flex max-w-[135px] flex-col gap-1 xl:max-w-none">
            {sub.chains.map((c) => (
              <div key={c.chain_id} className="flex flex-wrap items-center gap-1.5">
                <Link
                  to={`/chains?chain=${c.chain_id}`}
                  translate="no"
                  className="type-meta truncate text-[#9D86FF] hover:underline"
                >
                  {c.chain_name}
                </Link>
                <span translate="no" className="type-mono-sm text-[#8B8FA3]">
                  {c.client_uuid.slice(0, 8)}…
                </span>
              </div>
            ))}
          </div>
        ),
    },
    {
      key: 'traffic',
      header: 'Traffic',
      renderCell: (sub) => (
        <div className="min-w-[115px] xl:min-w-[160px]">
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
      key: 'live_ip',
      header: 'Live IP',
      renderCell: (sub) =>
        sub.connected_ip ? (
          <span translate="no" className="type-mono-sm whitespace-nowrap text-[#4FD1C5]">
            {sub.connected_ip}
          </span>
        ) : (
          <span className="type-meta text-[#8B8FA3]">Offline</span>
        ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (sub) => (
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          <Button variant="primary" size="sm" onClick={() => setDeliverySub(sub)}>
            Delivery / QR
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setSubFormState({ open: true, mode: 'edit', subscription: sub })}
          >
            Edit
          </Button>
          <Button variant="secondary" size="sm" onClick={() => setRotateSubTarget(sub)}>
            Rotate Token
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={resettingSubId === sub.id && resetTrafficMutation.isPending}
            onClick={() => resetTrafficMutation.mutate(sub)}
          >
            Reset Traffic
          </Button>
          <Button variant="danger-outline" size="sm" onClick={() => setDeleteSubTarget(sub)}>
            Delete
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'Users', to: '/users' }, { label: user.username }]}
        title={user.username}
        freshness={`${user.display_name || 'No display name'} · ${user.connected_ip ? `Online (${user.connected_ip})` : 'Offline'}`}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge variant={user.status} />
            <Button variant="secondary" size="sm" onClick={() => setEditProfileOpen(true)}>
              Edit Profile
            </Button>
            {user.status === 'active' ? (
              <Button variant="secondary" size="sm" onClick={() => setDisableConfirmOpen(true)}>
                Disable User
              </Button>
            ) : (
              <Button
                variant="primary"
                size="sm"
                loading={toggleUserStatusMutation.isPending}
                onClick={() => toggleUserStatusMutation.mutate('active')}
              >
                Enable User
              </Button>
            )}
            <Button variant="danger-outline" size="sm" onClick={() => setDeleteUserConfirmOpen(true)}>
              Delete User
            </Button>
          </div>
        }
      />

      {user.status === 'disabled' ? (
        <InlineAlertBanner
          severity="warning"
          message="User account is disabled — all owned subscriptions are suspended in Xray and unavailable on the public subscription listener."
          action={{
            label: 'Enable User',
            loading: toggleUserStatusMutation.isPending,
            onClick: () => toggleUserStatusMutation.mutate('active'),
          }}
        />
      ) : null}

      {/* 2-Column Summary Bento */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section
          aria-label="User identity and metadata"
          className="waygate-card flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-5"
        >
          <h2 className="type-heading text-[#F8FAFC]">Profile Summary</h2>
          <dl className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] p-3">
              <dt className="type-meta text-[#8B8FA3]">Telegram ID</dt>
              <dd translate="no" className="type-mono-sm mt-1 text-[#F8FAFC]">
                {user.telegram_id || '—'}
              </dd>
            </div>
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] p-3">
              <dt className="type-meta text-[#8B8FA3]">Connected IP</dt>
              <dd translate="no" className="type-mono-sm mt-1 text-[#4FD1C5]">
                {user.connected_ip || 'Offline'}
              </dd>
            </div>
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] p-3 sm:col-span-2">
              <dt className="type-meta text-[#8B8FA3]">Operator Note</dt>
              <dd className="type-body mt-1 break-words text-[#F8FAFC]">{user.note || '—'}</dd>
            </div>
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] p-3">
              <dt className="type-meta text-[#8B8FA3]">Created</dt>
              <dd className="type-mono-sm mt-1 text-[#A0A4B8]">{formatDateTimeUTC(user.created_at)}</dd>
            </div>
            <div className="rounded-[12px] border border-white/6 bg-[#0D0D14] p-3">
              <dt className="type-meta text-[#8B8FA3]">Updated</dt>
              <dd className="type-mono-sm mt-1 text-[#A0A4B8]">{formatDateTimeUTC(user.updated_at)}</dd>
            </div>
          </dl>
        </section>

        <section
          aria-label="Subscription quota summary"
          className="waygate-card flex flex-col justify-between gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5"
        >
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 className="type-heading text-[#F8FAFC]">Aggregate Traffic & Subscriptions</h2>
              <p className="type-meta mt-0.5 text-[#8B8FA3]">
                Combined traffic consumption across all owned subscriptions
              </p>
            </div>
            <div className="rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2 text-right">
              <span className="type-meta block text-[#8B8FA3]">Active Subscriptions</span>
              <span className="type-mono text-[#F8FAFC]">
                {user.active_subscriptions_count} / {user.subscriptions_count}
              </span>
            </div>
          </div>

          <div className="flex flex-col gap-3 rounded-[12px] border border-white/6 bg-[#0D0D14] p-4">
            <span className="type-meta text-[#8B8FA3]">Total Traffic Used</span>
            <div className="flex items-baseline gap-1.5">
              <span className="type-kpi text-[#F8FAFC]">
                {formatBytesGiBNumber(user.total_traffic_used_bytes)}
              </span>
              <span className="type-kpi-unit text-[#8B8FA3]">
                / {formatLimitDisplay(user.total_traffic_limit_bytes)}
              </span>
            </div>
            <SegmentedQuotaBar
              usedBytes={user.total_traffic_used_bytes}
              limitBytes={user.total_traffic_limit_bytes}
            />
          </div>
        </section>
      </div>

      {/* Owned Subscriptions Ledger */}
      <DataTable
        title="Owned Subscriptions"
        variant="pill-list"
        rows={user.subscriptions}
        columns={columns}
        getRowKey={(s) => s.id}
        toolbar={
          <Button
            variant="primary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => setSubFormState({ open: true, mode: 'create', subscription: null })}
          >
            Add Subscription
          </Button>
        }
        emptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title="No subscriptions for this user"
            description={`Create a subscription profile for ${user.username} to generate delivery links and QR codes.`}
            primaryAction={{
              label: 'Add Subscription',
              leftIcon: <Plus size={14} />,
              onClick: () => setSubFormState({ open: true, mode: 'create', subscription: null }),
            }}
          />
        }
      />

      <UserFormModal open={editProfileOpen} onOpenChange={setEditProfileOpen} mode="edit" user={user} />

      <SubscriptionFormModal
        open={subFormState.open}
        onOpenChange={(next) => setSubFormState((prev) => ({ ...prev, open: next }))}
        mode={subFormState.mode}
        subscription={subFormState.subscription}
        defaultUserId={user.id}
        onSuccess={() => {
          void invalidateUserAndSubs();
        }}
      />

      <SubscriptionDeliveryDrawer
        open={deliverySub !== null}
        onOpenChange={(next) => {
          if (!next) setDeliverySub(null);
        }}
        subscriptionId={deliverySub?.id ?? null}
        initialSubscription={deliverySub}
        onEditSubscription={(sub) => {
          setSubFormState({ open: true, mode: 'edit', subscription: sub });
        }}
      />

      <ConfirmDialog
        open={disableConfirmOpen}
        onOpenChange={setDisableConfirmOpen}
        variant="destructive"
        title={`Disable user ${user.username}?`}
        description="Disabling this user immediately removes all owned subscriptions from Xray and causes public subscription endpoints to return unavailable until re-enabled."
        confirmLabel="Disable User"
        cancelLabel="Cancel"
        loading={toggleUserStatusMutation.isPending}
        onConfirm={async () => {
          await toggleUserStatusMutation.mutateAsync('disabled');
        }}
      />

      <ConfirmDialog
        open={deleteUserConfirmOpen}
        onOpenChange={setDeleteUserConfirmOpen}
        variant="destructive"
        title={`Delete user ${user.username}?`}
        description={`This permanently deletes ${user.username} and cascades deletion to all ${user.subscriptions_count} owned subscription(s). Active Xray access will be revoked immediately.`}
        confirmLabel="Delete User"
        cancelLabel="Cancel"
        loading={deleteUserMutation.isPending}
        onConfirm={async () => {
          await deleteUserMutation.mutateAsync();
        }}
      />

      <ConfirmDialog
        open={rotateSubTarget !== null}
        onOpenChange={(next) => {
          if (!next) setRotateSubTarget(null);
        }}
        variant="destructive"
        title={rotateSubTarget ? `Rotate token for ${rotateSubTarget.name}?` : 'Rotate token?'}
        description="The existing subscription URL will be invalidated immediately while vless_uuid and chain client_uuid credentials remain intact."
        confirmLabel="Rotate Token"
        cancelLabel="Cancel"
        loading={rotateTokenMutation.isPending}
        onConfirm={async () => {
          if (rotateSubTarget) {
            await rotateTokenMutation.mutateAsync(rotateSubTarget.id);
          }
        }}
      />

      <ConfirmDialog
        open={deleteSubTarget !== null}
        onOpenChange={(next) => {
          if (!next) setDeleteSubTarget(null);
        }}
        variant="destructive"
        title={deleteSubTarget ? `Delete subscription ${deleteSubTarget.name}?` : 'Delete subscription?'}
        description="This permanently deletes the subscription profile and revokes its Xray credentials."
        confirmLabel="Delete Subscription"
        cancelLabel="Cancel"
        loading={deleteSubMutation.isPending}
        onConfirm={async () => {
          if (deleteSubTarget) {
            await deleteSubMutation.mutateAsync(deleteSubTarget.id);
          }
        }}
      />
    </div>
  );
}
