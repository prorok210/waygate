import { useQuery } from '@tanstack/react-query';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  NavSubs,
  Plus,
  SubHeaderStrip,
  Tabs,
} from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { MirrorsSettingsTab, mirrorsQueries } from '@/modules/mirrors';
import { nodesQueries } from '@/modules/nodes';
import { ExternalMirrorUrlsCard, settingsQueries } from '@/modules/settings';
import {
  AccessGroupsTab,
  SubscriptionDeliveryDrawer,
  SubscriptionFormDrawer,
  SubscriptionMobileCard,
  SubscriptionsBulkBar,
  SubscriptionsToolbar,
  useAccessGroups,
  useSubscriptionColumns,
  useSubscriptionsBulk,
  useSubscriptionsPage,
} from '@/modules/subscriptions';
import type { SubscriptionsTab } from '@/modules/subscriptions';
import { usersQueries } from '@/modules/users';

export function SubscriptionsPage() {
  const { t } = useI18n();
  const plural = usePlural();
  const tableLabels = useDataTableLabels();
  const page = useSubscriptionsPage();
  const bulk = useSubscriptionsBulk();

  const usersQuery = useQuery({
    ...usersQueries.list(),
    enabled: page.activeTab === 'subscriptions' || page.formState.open,
  });
  const accessGroups = useAccessGroups(
    page.activeTab === 'groups' || page.formState.open || bulk.selectedIds.length > 0,
  );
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
    enabled:
      page.formState.open ||
      page.parsedSubId !== null ||
      page.activeTab === 'groups' ||
      bulk.selectedIds.length > 0,
    retry: false,
  });
  const nodesQuery = useQuery({
    ...nodesQueries.list(undefined),
    enabled: page.formState.open || page.parsedSubId !== null || page.activeTab === 'mirrors',
    retry: false,
  });

  const columns = useSubscriptionColumns({
    rows: page.subscriptions,
    selectedIds: bulk.selectedIds,
    activeDeliveryId: page.parsedSubId,
    canMutate: page.canMutate,
    resettingId: page.resettingId,
    resettingTraffic: page.resettingTraffic,
    onToggleId: bulk.toggleId,
    onToggleAllVisible: bulk.toggleAllVisible,
    onOpenDelivery: page.openDelivery,
    onEdit: (sub) => page.setFormState({ open: true, mode: 'edit', subscription: sub }),
    onResetTraffic: page.resetTraffic,
    onDelete: page.setDeleteTarget,
  });

  const userFilterOptions: SelectOption[] = [
    { value: '', label: t('subscriptions.allUsers') },
    ...(usersQuery.data?.items ?? []).map((u) => ({ value: String(u.id), label: u.username })),
  ];

  const toolbar = (
    <SubscriptionsToolbar
      searchText={page.searchText}
      selectedUserId={page.parsedUserId}
      userFilterOptions={userFilterOptions}
      validStatus={page.validStatus}
      pageSize={page.pageSize}
      onSearchChange={page.setSearch}
      onUserFilterChange={page.setUserFilter}
      onStatusFilterChange={page.setStatusFilter}
      onPageSizeChange={page.setPageSize}
    />
  );

  const isMirrors = page.activeTab === 'mirrors';
  const isGroups = page.activeTab === 'groups';
  const isHeaderCountPending = isGroups
    ? accessGroups.isLoading && !accessGroups.errorMessage
    : isMirrors
      ? mirrorsQuery.isPending && !mirrorsQuery.isError
      : page.isPending && !page.errorMessage;
  const freshnessText = isHeaderCountPending
    ? undefined
    : isGroups
      ? t('subscriptions.accessGroups.groupsCount', { count: accessGroups.groups.length })
      : plural(isMirrors ? mirrorsCount : page.totalSubs, {
          one: t(isMirrors ? 'mirrors.shownCountOne' : 'subscriptions.shownCountOne'),
          few: t(isMirrors ? 'mirrors.shownCountFew' : 'subscriptions.shownCountFew'),
          many: t(isMirrors ? 'mirrors.shownCountMany' : 'subscriptions.shownCountMany'),
          other: t(isMirrors ? 'mirrors.shownCountMany' : 'subscriptions.shownCountMany'),
        });

  const headerAction = !page.canMutate ? undefined : isGroups ? (
    <Button
      variant="primary"
      size="md"
      leftIcon={<Plus size={16} />}
      onClick={() => accessGroups.setFormState({ open: true, mode: 'create', group: null })}
    >
      {t('subscriptions.accessGroups.addGroup')}
    </Button>
  ) : isMirrors ? (
    <Button
      variant="primary"
      size="md"
      leftIcon={<Plus size={16} />}
      onClick={() => page.setMirrorCreateOpen(true)}
      data-testid="add-mirror-button"
    >
      {t('mirrors.addMirror')}
    </Button>
  ) : (
    <Button
      variant="primary"
      size="md"
      leftIcon={<Plus size={16} />}
      onClick={() => page.setFormState({ open: true, mode: 'create', subscription: null })}
    >
      {t('subscriptions.newSubscription')}
    </Button>
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip title={t('subscriptions.title')} freshness={freshnessText} actions={headerAction} />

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
              <div className="flex flex-col gap-3">
                {page.canMutate ? (
                  <SubscriptionsBulkBar
                    selectedCount={bulk.selectedIds.length}
                    accessGroups={accessGroups.groups}
                    chains={chainsQuery.data?.items ?? []}
                    isPending={bulk.isPending}
                    onClear={bulk.clearSelection}
                    onApply={bulk.applyBulk}
                  />
                ) : null}
                <DataTable
                  variant="dense"
                  rows={page.subscriptions}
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
                  pagination={{
                    mode: 'client',
                    page: page.page,
                    pageSize: page.pageSize,
                    totalItems: page.totalSubs,
                    onPageChange: page.setPage,
                  }}
                  mobileSkeletonHeight={280}
                  mobileSkeletonCount={3}
                  renderMobileCard={(sub) => (
                    <SubscriptionMobileCard
                      sub={sub}
                      isSelected={page.parsedSubId === sub.id}
                      checked={bulk.selectedIds.includes(sub.id)}
                      onToggleSelect={bulk.toggleId}
                      resetting={page.resettingId === sub.id && page.resettingTraffic}
                      onOpenDelivery={page.openDelivery}
                      onResetTraffic={page.resetTraffic}
                      onEdit={(target) =>
                        page.setFormState({ open: true, mode: 'edit', subscription: target })
                      }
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
              </div>
            ),
          },
          {
            id: 'subscriptions-tab-groups',
            value: 'groups',
            label: t('subscriptions.accessGroups.tabLabel'),
            content: (
              <AccessGroupsTab
                groups={accessGroups.groups}
                chains={chainsQuery.data?.items ?? []}
                isLoading={accessGroups.isLoading}
                errorMessage={accessGroups.errorMessage}
                canMutate={page.canMutate}
                formState={accessGroups.formState}
                deleteTarget={accessGroups.deleteTarget}
                saving={accessGroups.saving}
                deleting={accessGroups.deleting}
                onRetry={accessGroups.retry}
                onOpenCreate={() => accessGroups.setFormState({ open: true, mode: 'create', group: null })}
                onOpenEdit={(group) => accessGroups.setFormState({ open: true, mode: 'edit', group })}
                onCloseForm={() => accessGroups.setFormState({ open: false, mode: 'create', group: null })}
                onCreate={accessGroups.createGroup}
                onUpdate={accessGroups.updateGroup}
                onRequestDelete={accessGroups.setDeleteTarget}
                onCancelDelete={() => accessGroups.setDeleteTarget(null)}
                onConfirmDelete={accessGroups.confirmDelete}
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
                createOpen={page.mirrorCreateOpen}
                onCreateOpenChange={page.setMirrorCreateOpen}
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
        accessGroups={accessGroups.groups}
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
