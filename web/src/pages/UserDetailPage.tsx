import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { SubscriptionDTO } from '@/api/types';
import {
  Button,
  DataTable,
  DropdownMenu,
  EmptyState,
  InlineAlertBanner,
  MoreVertical,
  NavSubs,
  NavUsers,
  Plus,
  Skeleton,
  StatusBadge,
  SubHeaderStrip,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { nodesQueries } from '@/modules/nodes';
import {
  OnlineIpsList,
  QuotaDisplay,
  SubscriptionChainsBadge,
  SubscriptionDeliveryDrawer,
  SubscriptionFormDrawer,
  extractSubscriptionOnlineIps,
  formatDateShortUTC,
} from '@/modules/subscriptions';
import {
  UserDetailDialogs,
  UserFormDrawer,
  UserIpActivityCard,
  UserOverviewCard,
  useUserDetail,
} from '@/modules/users';

export function UserDetailPage() {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();
  const detail = useUserDetail();

  const needsChains = detail.subFormState.open || detail.deliverySub !== null;
  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: needsChains,
    retry: false,
  });
  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled: needsChains,
    retry: false,
  });

  if (!detail.isValidId) {
    return (
      <EmptyState
        icon={<NavUsers size={20} />}
        title={t('users.detail.invalidIdTitle')}
        description={t('users.detail.invalidIdDesc')}
        primaryAction={{ label: t('users.detail.backToUsers'), onClick: detail.goBackToUsers }}
      />
    );
  }

  if (detail.isDeleted) {
    return null;
  }

  if (detail.isLoading) {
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

  if (detail.isError || !detail.user) {
    return (
      <EmptyState
        icon={<NavUsers size={20} />}
        title={
          detail.isNotFound
            ? t('users.detail.notFoundTitle', { id: detail.userId })
            : t('users.detail.loadErrorTitle')
        }
        description={detail.isNotFound ? t('users.detail.notFoundDesc') : detail.loadErrorDesc}
        primaryAction={{ label: t('users.detail.backToUsers'), onClick: detail.goBackToUsers }}
        secondaryAction={detail.isNotFound ? undefined : { label: t('common.retry'), onClick: detail.retry }}
      />
    );
  }

  const { user } = detail;
  const onlineSummary = user.connected_ip
    ? t('users.onlineWithIp', { ip: user.connected_ip })
    : t('users.offline');
  const trimmedDisplayName = user.display_name.trim();
  const freshnessText = trimmedDisplayName ? `${trimmedDisplayName} · ${onlineSummary}` : onlineSummary;

  const columns: DataTableColumn<SubscriptionDTO>[] = [
    {
      key: 'name',
      header: t('common.name'),
      renderCell: (sub) => (
        <div className="flex max-w-[130px] min-w-0 flex-col gap-0.5 xl:max-w-none">
          <span
            translate="no"
            className="type-table truncate text-fg transition-colors duration-150 group-hover:text-accent-signal"
          >
            {sub.name}
          </span>
          <span translate="no" className="type-mono-sm truncate text-fg-secondary">
            {sub.xray_email}
          </span>
        </div>
      ),
    },
    {
      key: 'status',
      header: t('users.columns.status'),
      renderCell: (sub) => <StatusBadge variant={sub.status} label={statusLabel(sub.status)} />,
    },
    {
      key: 'chains',
      header: t('users.columns.chainsUuids'),
      renderCell: (sub) =>
        sub.chains.length === 0 ? (
          <span className="type-meta text-fg-muted">{t('common.none')}</span>
        ) : (
          <div className="flex max-w-[135px] flex-col gap-1 xl:max-w-none">
            {sub.chains.map((c) => (
              <div key={c.chain_id} className="flex flex-wrap items-center gap-1.5">
                <Link
                  to="/chains/$id"
                  params={{ id: String(c.chain_id) }}
                  translate="no"
                  className="type-meta truncate text-accent-signal hover:underline"
                >
                  {c.chain_name}
                </Link>
                <span translate="no" className="type-mono-sm text-fg-muted">
                  {c.client_uuid.slice(0, 8)}…
                </span>
              </div>
            ))}
          </div>
        ),
    },
    {
      key: 'traffic',
      header: t('users.columns.traffic'),
      renderCell: (sub) => (
        <div className="min-w-[115px] xl:min-w-[160px]">
          <QuotaDisplay
            usedBytes={sub.traffic_used_bytes}
            limitBytes={sub.traffic_limit_bytes}
            status={sub.status}
            resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
          />
        </div>
      ),
    },
    {
      key: 'expiry',
      header: t('users.columns.expiry'),
      renderCell: (sub) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatDateShortUTC(sub.expire_at, t('common.never'))}
        </span>
      ),
    },
    {
      key: 'online_ips',
      header: t('subscriptions.columns.onlineIps'),
      renderCell: (sub) => <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />,
    },
    {
      key: 'actions',
      header: t('users.columns.actions'),
      align: 'right',
      renderCell: (sub) => (
        <div
          className="flex flex-nowrap items-center justify-end gap-1.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            variant="primary"
            size="sm"
            className="whitespace-nowrap"
            onClick={() => detail.setDeliverySub(sub)}
          >
            {t('subscriptions.delivery')}
          </Button>
          <DropdownMenu
            trigger={
              <Button
                variant="icon-only"
                size="sm"
                aria-label={t('subscriptions.rowMoreActionsAria', { name: sub.name })}
              >
                <MoreVertical size={14} />
              </Button>
            }
            items={[
              {
                id: `user-sub-edit-${sub.id}`,
                label: t('common.edit'),
                onSelect: () => detail.setSubFormState({ open: true, mode: 'edit', subscription: sub }),
              },
              {
                id: `user-sub-rotate-${sub.id}`,
                label: t('subscriptions.rotateToken'),
                onSelect: () => detail.setRotateSubTarget(sub),
              },
              {
                id: `user-sub-reset-${sub.id}`,
                label: t('subscriptions.resetTraffic'),
                disabled: detail.resettingSubId === sub.id && detail.resettingTraffic,
                onSelect: () => detail.resetSubTraffic(sub),
              },
              {
                id: `user-sub-delete-${sub.id}`,
                label: t('common.delete'),
                tone: 'danger',
                separatorBefore: true,
                onSelect: () => detail.setDeleteSubTarget(sub),
              },
            ]}
          />
        </div>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: t('nav.usersShort'), to: '/users' }, { label: user.username }]}
        title={user.username}
        freshness={freshnessText}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge variant={user.status} label={statusLabel(user.status)} />
            <Button variant="secondary" size="sm" onClick={() => detail.setEditProfileOpen(true)}>
              {t('users.detail.editProfile')}
            </Button>
            {user.status === 'active' ? (
              <Button variant="secondary" size="sm" onClick={() => detail.setDisableConfirmOpen(true)}>
                {t('users.detail.disableUser')}
              </Button>
            ) : (
              <Button variant="primary" size="sm" loading={detail.togglingStatus} onClick={detail.enableUser}>
                {t('users.detail.enableUser')}
              </Button>
            )}
            <Button variant="danger-outline" size="sm" onClick={() => detail.setDeleteUserConfirmOpen(true)}>
              {t('users.detail.deleteUser')}
            </Button>
          </div>
        }
      />

      {user.status === 'disabled' ? (
        <InlineAlertBanner
          severity="warning"
          message={t('users.detail.disabledBanner')}
          action={{
            label: t('users.detail.enableUser'),
            loading: detail.togglingStatus,
            onClick: detail.enableUser,
          }}
        />
      ) : null}

      <UserOverviewCard user={user} />

      <UserIpActivityCard user={user} />

      <DataTable
        title={t('users.detail.ownedSubscriptions')}
        variant="pill-list"
        rows={user.subscriptions}
        columns={columns}
        getRowKey={(s) => s.id}
        onRowClick={(sub) => detail.setDeliverySub(sub)}
        selectedRowKey={detail.deliverySub?.id ?? null}
        labels={tableLabels}
        renderMobileCard={(sub) => (
          <div className="flex flex-col gap-2.5">
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-col gap-0.5">
                <span translate="no" className="type-table truncate text-fg">
                  {sub.name}
                </span>
                <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                  {formatDateShortUTC(sub.expire_at, t('common.never'))}
                </span>
              </div>
              <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-meta text-fg-muted">{t('subscriptions.columns.chains')}</span>
              <SubscriptionChainsBadge chains={sub.chains} />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
              <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
            </div>

            <QuotaDisplay
              usedBytes={sub.traffic_used_bytes}
              limitBytes={sub.traffic_limit_bytes}
              status={sub.status}
            />

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <Button
                variant="primary"
                size="sm"
                className="min-h-11 flex-1"
                onClick={() => detail.setDeliverySub(sub)}
              >
                {t('subscriptions.delivery')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                className="min-h-11"
                onClick={() => detail.setSubFormState({ open: true, mode: 'edit', subscription: sub })}
              >
                {t('common.edit')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                className="min-h-11"
                onClick={() => detail.setRotateSubTarget(sub)}
              >
                {t('subscriptions.rotateToken')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                className="min-h-11"
                loading={detail.resettingSubId === sub.id && detail.resettingTraffic}
                onClick={() => detail.resetSubTraffic(sub)}
              >
                {t('subscriptions.resetTraffic')}
              </Button>
              <Button
                variant="danger-outline"
                size="sm"
                className="min-h-11"
                onClick={() => detail.setDeleteSubTarget(sub)}
              >
                {t('common.delete')}
              </Button>
            </div>
          </div>
        )}
        toolbar={
          <Button
            variant="primary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={() => detail.setSubFormState({ open: true, mode: 'create', subscription: null })}
          >
            {t('users.addSubscription')}
          </Button>
        }
        emptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title={t('users.detail.noOwnedSubsTitle')}
            description={t('users.detail.noOwnedSubsDesc', { username: user.username })}
            primaryAction={{
              label: t('users.addSubscription'),
              leftIcon: <Plus size={14} />,
              onClick: () => detail.setSubFormState({ open: true, mode: 'create', subscription: null }),
            }}
          />
        }
      />

      <UserFormDrawer
        open={detail.editProfileOpen}
        onOpenChange={detail.setEditProfileOpen}
        mode="edit"
        user={user}
      />

      <SubscriptionFormDrawer
        open={detail.subFormState.open}
        onOpenChange={(next) => detail.setSubFormState((prev) => ({ ...prev, open: next }))}
        mode={detail.subFormState.mode}
        subscription={detail.subFormState.subscription}
        defaultUserId={user.id}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        chainsLoading={chainsQuery.isLoading}
        onSuccess={() => {
          void detail.invalidateUserAndSubs();
        }}
      />

      <SubscriptionDeliveryDrawer
        open={detail.deliverySub !== null}
        onOpenChange={(next) => {
          if (!next) detail.setDeliverySub(null);
        }}
        subscriptionId={detail.deliverySub?.id ?? null}
        initialSubscription={detail.deliverySub}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        onEditSubscription={(sub) => detail.setSubFormState({ open: true, mode: 'edit', subscription: sub })}
      />

      <UserDetailDialogs
        user={user}
        disableConfirmOpen={detail.disableConfirmOpen}
        onDisableConfirmOpenChange={detail.setDisableConfirmOpen}
        togglingStatus={detail.togglingStatus}
        onConfirmDisableUser={detail.confirmDisableUser}
        deleteUserConfirmOpen={detail.deleteUserConfirmOpen}
        onDeleteUserConfirmOpenChange={detail.setDeleteUserConfirmOpen}
        deletingUser={detail.deletingUser}
        onConfirmDeleteUser={detail.confirmDeleteUser}
        rotateSubTarget={detail.rotateSubTarget}
        onRotateSubTargetClear={() => detail.setRotateSubTarget(null)}
        rotatingToken={detail.rotatingToken}
        onConfirmRotateSub={detail.confirmRotateSub}
        deleteSubTarget={detail.deleteSubTarget}
        onDeleteSubTargetClear={() => detail.setDeleteSubTarget(null)}
        deletingSub={detail.deletingSub}
        onConfirmDeleteSub={detail.confirmDeleteSub}
      />
    </div>
  );
}
