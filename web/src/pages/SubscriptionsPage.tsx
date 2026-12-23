import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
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
  Tabs,
  TextInput,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { MirrorsSettingsTab, mirrorsQueries } from '@/modules/mirrors';
import { nodesQueries } from '@/modules/nodes';
import { ExternalMirrorUrlsCard, settingsQueries } from '@/modules/settings';
import {
  OnlineIpsList,
  QuotaDisplay,
  SubscriptionChainsBadge,
  SubscriptionDeliveryDrawer,
  SubscriptionFormDrawer,
  SubscriptionMobileCard,
  extractSubscriptionOnlineIps,
  formatDateShortUTC,
  useSubscriptionsPage,
} from '@/modules/subscriptions';
import type { SubscriptionStatusFilter, SubscriptionsTab } from '@/modules/subscriptions';
import { usersQueries } from '@/modules/users';

export function SubscriptionsPage() {
  const { t } = useI18n();
  const plural = usePlural();
  const tableLabels = useDataTableLabels();
  const page = useSubscriptionsPage();
  const [mirrorCreateOpen, setMirrorCreateOpen] = useState(false);

  const usersQuery = useQuery(usersQueries.list());
  const generalSettingsQuery = useQuery({
    ...settingsQueries.general(),
    enabled: page.activeTab === 'mirrors',
    retry: false,
  });
  const mirrorsQuery = useQuery({
    ...mirrorsQueries.list(),
    enabled: page.activeTab === 'mirrors',
    retry: false,
  });
  const manualUrlsCount = (generalSettingsQuery.data?.sub_mirror_urls ?? []).length;
  const mirrorsCount = mirrorsQuery.data?.items?.length ?? 0;

  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: page.formState.open || page.parsedSubId !== null,
    retry: false,
  });
  const nodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: page.formState.open || page.parsedSubId !== null || page.activeTab === 'mirrors',
    retry: false,
  });

  const statusFilters: ReadonlyArray<{ value: SubscriptionStatusFilter; label: string }> = [
    { value: '', label: t('subscriptions.statuses.all') },
    { value: 'active', label: t('subscriptions.statuses.active') },
    { value: 'disabled', label: t('subscriptions.statuses.disabled') },
    { value: 'expired', label: t('subscriptions.statuses.expired') },
    { value: 'limited', label: t('subscriptions.statuses.limited') },
  ];

  const columns: DataTableColumn<Schemas['SubscriptionDTO']>[] = [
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
      renderCell: (sub) => (
        <StatusBadge variant={sub.status} label={t(`subscriptions.statuses.${sub.status}`)} />
      ),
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
          {page.canMutate ? (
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
          ) : null}
        </div>
      ),
    },
  ];

  const userFilterOptions: SelectOption[] = [
    { value: '', label: t('subscriptions.allUsers') },
    ...(usersQuery.data?.items ?? []).map((u) => ({ value: String(u.id), label: u.username })),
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

      <div
        role="group"
        aria-label={t('subscriptions.statusFilterLabel')}
        className="inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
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
                'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-transparent text-fg-secondary hover:text-fg',
              )}
            >
              <PillLabel>{f.label}</PillLabel>
            </button>
          );
        })}
      </div>
    </div>
  );

  const isMirrors = page.activeTab === 'mirrors';
  const freshnessText = plural(isMirrors ? mirrorsCount : page.filteredSubs.length, {
    one: t(isMirrors ? 'mirrors.shownCountOne' : 'subscriptions.shownCountOne'),
    few: t(isMirrors ? 'mirrors.shownCountFew' : 'subscriptions.shownCountFew'),
    many: t(isMirrors ? 'mirrors.shownCountMany' : 'subscriptions.shownCountMany'),
    other: t(isMirrors ? 'mirrors.shownCountMany' : 'subscriptions.shownCountMany'),
  });

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('subscriptions.title')}
        freshness={freshnessText}
        actions={
          !page.canMutate ? undefined : page.activeTab === 'subscriptions' ? (
            <Button
              variant="primary"
              size="md"
              leftIcon={<Plus size={16} />}
              onClick={() => page.setFormState({ open: true, mode: 'create', subscription: null })}
            >
              {t('subscriptions.newSubscription')}
            </Button>
          ) : (
            <Button
              variant="primary"
              size="md"
              leftIcon={<Plus size={16} />}
              onClick={() => setMirrorCreateOpen(true)}
              data-testid="add-mirror-button"
            >
              {t('mirrors.addMirror')}
            </Button>
          )
        }
      />

      <Tabs<SubscriptionsTab>
        value={page.activeTab}
        onValueChange={(next) => {
          if (next !== page.activeTab) page.setActiveTab(next);
        }}
        variant="underline"
        aria-label={t('mirrors.tabsAria')}
        listClassName="w-full"
        items={[
          {
            id: 'subscriptions-tab-list',
            value: 'subscriptions',
            label: t('mirrors.subscriptionsTab'),
            content: (
              <DataTable
                variant="dense"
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
                mobileSkeletonHeight={280}
                mobileSkeletonCount={3}
                renderMobileCard={(sub) => (
                  <SubscriptionMobileCard
                    sub={sub}
                    isSelected={page.parsedSubId === sub.id}
                    resetting={page.resettingId === sub.id && page.resettingTraffic}
                    onOpenDelivery={page.openDelivery}
                    onResetTraffic={page.resetTraffic}
                    onEdit={(target) => page.setFormState({ open: true, mode: 'edit', subscription: target })}
                    onDelete={page.setDeleteTarget}
                    canMutate={page.canMutate}
                  />
                )}
                emptyState={
                  <EmptyState
                    icon={<NavSubs size={20} />}
                    title={t('subscriptions.emptyTitle')}
                    description={t('subscriptions.emptyDescription')}
                    primaryAction={
                      page.canMutate
                        ? {
                            label: t('subscriptions.newSubscription'),
                            leftIcon: <Plus size={16} />,
                            onClick: () =>
                              page.setFormState({ open: true, mode: 'create', subscription: null }),
                          }
                        : undefined
                    }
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
            ),
          },
          {
            id: 'subscriptions-tab-mirrors',
            value: 'mirrors',
            label: t('mirrors.mirrorsTab'),
            content: (
              <MirrorsSettingsTab
                nodes={nodesQuery.data?.items ?? []}
                createOpen={mirrorCreateOpen}
                onCreateOpenChange={setMirrorCreateOpen}
                manualUrlsCount={manualUrlsCount}
                section={page.activeMirrorSection}
                onSectionChange={page.setMirrorSection}
                onDefaultsDirtyChange={page.onMirrorDefaultsDirtyChange}
                externalSection={<ExternalMirrorUrlsCard />}
                canMutate={page.canMutate}
              />
            ),
          },
        ]}
      />

      <SubscriptionDeliveryDrawer
        open={page.parsedSubId !== null}
        onOpenChange={(next) => !next && page.closeDelivery()}
        subscriptionId={page.parsedSubId}
        initialSubscription={page.activeDeliverySub}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        onEditSubscription={(sub) => {
          page.closeDelivery();
          page.setFormState({ open: true, mode: 'edit', subscription: sub });
        }}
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
        onOpenChange={(next) => !next && page.setDeleteTarget(null)}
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
      <ConfirmDialog
        open={page.pendingMirrorLeave}
        onOpenChange={(next) => !next && page.cancelMirrorLeave()}
        variant="destructive"
        title={t('settings.dirtyTabDialog.title')}
        description={t('settings.dirtyTabDialog.description')}
        confirmLabel={t('settings.dirtyTabDialog.confirmLabel')}
        cancelLabel={t('settings.dirtyTabDialog.cancelLabel')}
        onConfirm={page.confirmMirrorLeave}
      />
    </div>
  );
}
