import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { SubscriptionDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  ConfirmDialog,
  DataTable,
  DropdownMenu,
  EmptyState,
  MoreVertical,
  NavSubs,
  PillLabel,
  Plus,
  Select,
  StatusBadge,
  SubHeaderStrip,
  TextInput,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { mirrorsQueries } from '@/modules/mirrors';
import { nodesQueries } from '@/modules/nodes';
import {
  OnlineIpsList,
  QuotaDisplay,
  SubscriptionChainsBadge,
  SubscriptionDeliveryDrawer,
  SubscriptionFormDrawer,
  extractSubscriptionOnlineIps,
  formatDateShortUTC,
  useSubscriptionsPage,
} from '@/modules/subscriptions';
import type { SubscriptionStatusFilter } from '@/modules/subscriptions';
import { usersQueries } from '@/modules/users';

export function SubscriptionsPage() {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();
  const page = useSubscriptionsPage();

  const usersQuery = useQuery(usersQueries.list());
  const mirrorsQuery = useQuery({
    ...mirrorsQueries.list(),
    retry: false,
  });
  const activeMirrorsCount = (mirrorsQuery.data?.items ?? []).filter((m) => m.status === 'active').length;
  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: page.formState.open || page.parsedSubId !== null,
    retry: false,
  });
  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled: page.formState.open || page.parsedSubId !== null,
    retry: false,
  });

  const statusFilters: ReadonlyArray<{ value: SubscriptionStatusFilter; label: string }> = [
    { value: '', label: t('subscriptions.statuses.all') },
    { value: 'active', label: t('subscriptions.statuses.active') },
    { value: 'disabled', label: t('subscriptions.statuses.disabled') },
    { value: 'expired', label: t('subscriptions.statuses.expired') },
    { value: 'limited', label: t('subscriptions.statuses.limited') },
  ];

  const columns: DataTableColumn<SubscriptionDTO>[] = [
    {
      key: 'name',
      header: t('subscriptions.columns.nameUser'),
      renderCell: (sub) => (
        <div className="flex max-w-[165px] min-w-0 flex-col gap-0.5 xl:max-w-none">
          <span
            translate="no"
            className="type-table truncate text-fg transition-colors duration-150 group-hover:text-accent-signal"
          >
            {sub.name}
          </span>
          <span translate="no" className="type-mono-sm truncate text-fg-secondary">
            <Link
              to="/users/$id"
              params={{ id: String(sub.user_id) }}
              onClick={(event) => event.stopPropagation()}
              className="hover:text-accent-signal hover:underline"
            >
              {sub.username}
            </Link>{' '}
            · {sub.xray_email}
          </span>
        </div>
      ),
    },
    {
      key: 'status',
      header: t('subscriptions.columns.status'),
      renderCell: (sub) => <StatusBadge variant={sub.status} label={statusLabel(sub.status)} />,
    },
    {
      key: 'usage',
      header: t('subscriptions.columns.usage'),
      renderCell: (sub) => (
        <div className="min-w-[115px] xl:min-w-[170px]">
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
      header: t('subscriptions.columns.expiry'),
      renderCell: (sub) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatDateShortUTC(sub.expire_at, t('common.never'))}
        </span>
      ),
    },
    {
      key: 'chains',
      header: t('subscriptions.columns.chains'),
      renderCell: (sub) => <SubscriptionChainsBadge chains={sub.chains} />,
    },
    {
      key: 'online_ips',
      header: t('subscriptions.columns.onlineIps'),
      renderCell: (sub) => <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />,
    },
    {
      key: 'actions',
      header: t('subscriptions.columns.actions'),
      align: 'right',
      renderCell: (sub) => (
        <div
          className="flex flex-nowrap items-center justify-end gap-1.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            variant={page.parsedSubId === sub.id ? 'primary' : 'secondary'}
            size="sm"
            className="whitespace-nowrap"
            onClick={() => page.openDelivery(sub.id)}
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
                id: `sub-edit-${sub.id}`,
                label: t('common.edit'),
                onSelect: () => page.setFormState({ open: true, mode: 'edit', subscription: sub }),
              },
              {
                id: `sub-reset-${sub.id}`,
                label: t('subscriptions.resetTraffic'),
                disabled: page.resettingId === sub.id && page.resettingTraffic,
                onSelect: () => page.resetTraffic(sub),
              },
              {
                id: `sub-delete-${sub.id}`,
                label: t('common.delete'),
                tone: 'danger',
                separatorBefore: true,
                onSelect: () => page.setDeleteTarget(sub),
              },
            ]}
          />
        </div>
      ),
    },
  ];

  const userFilterOptions: SelectOption[] = [
    { value: '', label: t('subscriptions.allUsers') },
    ...(usersQuery.data?.items ?? []).map((u) => ({
      value: String(u.id),
      label: u.username,
    })),
  ];

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2.5">
      <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <TextInput
          aria-label={t('subscriptions.searchLabel')}
          name="subscription-search"
          spellCheck={false}
          value={page.searchText}
          placeholder={t('subscriptions.searchPlaceholder')}
          className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-56"
          onChange={(e) => page.setSearch(e.target.value)}
        />
        <Select
          size="sm"
          aria-label={t('subscriptions.userFilterLabel')}
          name="user_id"
          value={page.parsedUserId ? String(page.parsedUserId) : ''}
          options={userFilterOptions}
          className="w-full sm:w-44"
          onValueChange={(next) => page.setUserFilter(next)}
        />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div
          role="group"
          aria-label={t('subscriptions.statusFilterLabel')}
          className="flex flex-wrap items-center gap-1.5"
        >
          {statusFilters.map((f) => {
            const active = page.validStatus === f.value;
            return (
              <button
                key={f.value || 'all'}
                type="button"
                aria-pressed={active}
                onClick={() => page.setStatusFilter(f.value)}
                className={cn(
                  'waygate-touch-target waygate-pill inline-flex h-8 items-center justify-center rounded-full border px-3 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                  active
                    ? 'waygate-pill-active border-accent-signal/40 text-fg'
                    : 'border-line-hairline bg-input text-fg-secondary hover:text-fg',
                )}
              >
                <PillLabel>{f.label}</PillLabel>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );

  const freshnessText =
    page.filteredSubs.length === 1
      ? t('subscriptions.shownCountOne')
      : t('subscriptions.shownCountMany', { count: page.filteredSubs.length });

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('subscriptions.title')}
        freshness={freshnessText}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to="/settings"
              search={{ tab: 'mirrors' }}
              data-testid="subscriptions-mirrors-link"
              className="waygate-touch-target inline-flex h-10 items-center justify-center rounded-full border border-line-control bg-input px-4 text-[0.8125rem] font-medium whitespace-nowrap text-fg-secondary transition-colors duration-150 hover:border-line-control-hover hover:text-fg"
            >
              {activeMirrorsCount > 0
                ? t('mirrors.subscriptionsButtonCount', { count: activeMirrorsCount })
                : t('mirrors.subscriptionsButton')}
            </Link>
            <Button
              variant="primary"
              size="md"
              leftIcon={<Plus size={16} />}
              onClick={() => page.setFormState({ open: true, mode: 'create', subscription: null })}
            >
              {t('subscriptions.newSubscription')}
            </Button>
          </div>
        }
      />

      <DataTable
        variant="pill-list"
        rows={page.filteredSubs}
        columns={columns}
        getRowKey={(s) => s.id}
        onRowClick={(sub) => page.openDelivery(sub.id)}
        selectedRowKey={page.parsedSubId}
        labels={tableLabels}
        loading={page.isLoading}
        error={page.errorMessage}
        onRetry={page.retryList}
        isFiltered={page.isFiltered}
        toolbar={toolbar}
        renderMobileCard={(sub) => (
          <div className="flex flex-col gap-2.5">
            <div className="flex items-start justify-between gap-2">
              <div className="flex min-w-0 flex-col gap-0.5">
                <span translate="no" className="type-table truncate text-fg">
                  {sub.name}
                </span>
                <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                  <Link
                    to="/users/$id"
                    params={{ id: String(sub.user_id) }}
                    onClick={(event) => event.stopPropagation()}
                    className="hover:text-accent-signal hover:underline"
                  >
                    {sub.username}
                  </Link>{' '}
                  · {formatDateShortUTC(sub.expire_at, t('common.never'))}
                </span>
              </div>
              <StatusBadge variant={sub.status} label={statusLabel(sub.status)} size="sm" />
            </div>

            <QuotaDisplay
              usedBytes={sub.traffic_used_bytes}
              limitBytes={sub.traffic_limit_bytes}
              status={sub.status}
              resetPeriod={t(`subscriptions.resetStrategies.${sub.traffic_reset_strategy}`)}
            />

            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-meta text-fg-muted">{t('subscriptions.columns.chains')}</span>
              <SubscriptionChainsBadge chains={sub.chains} />
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="type-meta text-fg-muted">{t('subscriptions.columns.onlineIps')}</span>
              <OnlineIpsList ips={extractSubscriptionOnlineIps(sub)} />
            </div>

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <Button
                variant={page.parsedSubId === sub.id ? 'primary' : 'secondary'}
                size="sm"
                className="min-h-11 flex-1"
                onClick={() => page.openDelivery(sub.id)}
              >
                {t('subscriptions.delivery')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                className="min-h-11"
                loading={page.resettingId === sub.id && page.resettingTraffic}
                onClick={() => page.resetTraffic(sub)}
              >
                {t('subscriptions.resetTraffic')}
              </Button>
              <Button
                variant="secondary"
                size="sm"
                className="min-h-11"
                onClick={() => page.setFormState({ open: true, mode: 'edit', subscription: sub })}
              >
                {t('common.edit')}
              </Button>
              <Button
                variant="danger-outline"
                size="sm"
                className="min-h-11"
                onClick={() => page.setDeleteTarget(sub)}
              >
                {t('common.delete')}
              </Button>
            </div>
          </div>
        )}
        emptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title={t('subscriptions.emptyTitle')}
            description={t('subscriptions.emptyDescription')}
            primaryAction={{
              label: t('subscriptions.newSubscription'),
              leftIcon: <Plus size={16} />,
              onClick: () => page.setFormState({ open: true, mode: 'create', subscription: null }),
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavSubs size={20} />}
            title={t('subscriptions.filteredEmptyTitle')}
            description={t('subscriptions.filteredEmptyDescription')}
            primaryAction={{
              label: t('subscriptions.resetFilters'),
              onClick: page.resetAllFilters,
            }}
          />
        }
      />

      <SubscriptionDeliveryDrawer
        open={page.parsedSubId !== null}
        onOpenChange={(next) => {
          if (!next) page.closeDelivery();
        }}
        subscriptionId={page.parsedSubId}
        initialSubscription={page.activeDeliverySub}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        onEditSubscription={(sub) => page.setFormState({ open: true, mode: 'edit', subscription: sub })}
      />

      <SubscriptionFormDrawer
        open={page.formState.open}
        onOpenChange={(next) => page.setFormState((prev) => ({ ...prev, open: next }))}
        mode={page.formState.mode}
        subscription={page.formState.subscription}
        defaultUserId={page.formState.mode === 'create' ? page.parsedUserId : undefined}
        users={usersQuery.data?.items}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        chainsLoading={chainsQuery.isLoading}
      />

      <ConfirmDialog
        open={page.deleteTarget !== null}
        onOpenChange={(next) => {
          if (!next) page.setDeleteTarget(null);
        }}
        variant="destructive"
        title={
          page.deleteTarget
            ? t('subscriptions.deleteDialog.title', { name: page.deleteTarget.name })
            : t('subscriptions.deleteDialog.titleFallback')
        }
        description={
          page.deleteTarget
            ? t('subscriptions.deleteDialog.description', {
                username: page.deleteTarget.username,
                name: page.deleteTarget.name,
              })
            : ''
        }
        confirmLabel={t('subscriptions.deleteDialog.confirm')}
        cancelLabel={t('common.cancel')}
        loading={page.deleting}
        onConfirm={page.confirmDelete}
      />
    </div>
  );
}
