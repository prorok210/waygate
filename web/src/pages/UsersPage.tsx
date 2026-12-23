import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { useMediaQuery } from '@/common/hooks/useMediaQuery';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  NavUsers,
  PillLabel,
  Plus,
  StatusBadge,
  SubHeaderStrip,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural, useStatusLabel } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { chainsQueries } from '@/modules/chains';
import { nodesQueries } from '@/modules/nodes';
import { QuotaDisplay, SubscriptionDeliveryDrawer, SubscriptionFormDrawer } from '@/modules/subscriptions';
import {
  UserExpandedSubscriptions,
  UserFormDrawer,
  UserIpActivityCell,
  UserRowActions,
  buildUserIpActivity,
  formatUserSubtitle,
  useUsersPage,
} from '@/modules/users';
import type { UserStatusFilter } from '@/modules/users';

export function UsersPage() {
  const { t } = useI18n();
  const isMobile = useMediaQuery('(max-width: 767px)');
  const { canMutate } = useOptionalAuth();
  const plural = usePlural();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();
  const page = useUsersPage();

  const needsChains = page.userFormState.open || page.subFormState.open || page.activeSubId !== null;
  const chainsQuery = useQuery({
    ...chainsQueries.list(),
    enabled: needsChains,
    retry: false,
  });
  const nodesQuery = useQuery({
    ...nodesQueries.list(),
    enabled: page.subFormState.open || page.activeSubId !== null,
    retry: false,
  });

  const columns: DataTableColumn<Schemas['UserDTO']>[] = [
    {
      key: 'user',
      header: t('users.columns.user'),
      renderCell: (user) => {
        const subtitle = formatUserSubtitle(user.display_name, user.telegram_id);
        return (
          <div className="min-w-0">
            {subtitle ? (
              <TwoLineEntityCell
                title={user.username}
                subtitle={subtitle}
                subtitleMono={false}
                to={`/users/${user.id}`}
              />
            ) : (
              <Link
                to="/users/$id"
                params={{ id: String(user.id) }}
                translate="no"
                className="type-table truncate font-medium text-fg hover:text-accent-signal hover:underline"
              >
                {user.username}
              </Link>
            )}
          </div>
        );
      },
    },
    {
      key: 'status',
      header: t('users.columns.status'),
      renderCell: (user) => <StatusBadge variant={user.status} label={statusLabel(user.status)} />,
    },
    {
      key: 'subs',
      header: t('users.columns.subs'),
      renderCell: (user) => (
        <span className="type-mono-sm whitespace-nowrap text-fg">
          {plural(
            user.active_subscriptions_count,
            {
              one: t('users.activeSubsRatioOne'),
              few: t('users.activeSubsRatioFew'),
              many: t('users.activeSubsRatio'),
              other: t('users.activeSubsRatio'),
            },
            { active: user.active_subscriptions_count, total: user.subscriptions_count },
          )}
        </span>
      ),
    },
    {
      key: 'traffic',
      header: t('users.columns.totalTraffic'),
      renderCell: (user) => (
        <div className="min-w-[160px]">
          <QuotaDisplay
            usedBytes={user.total_traffic_used_bytes}
            limitBytes={user.total_traffic_limit_bytes}
          />
        </div>
      ),
    },
    {
      key: 'ip_activity',
      header: t('users.columns.ipActivity'),
      renderCell: (user) => (
        <UserIpActivityCell entries={buildUserIpActivity(user, page.subsByUserId.get(user.id))} />
      ),
    },
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('users.columns.actions'),
            align: 'right' as const,
            renderCell: (user: Schemas['UserDTO']) => (
              <UserRowActions
                user={user}
                layout="desktop"
                onAddSubscription={page.openCreateSubscription}
                onEdit={page.openEditUser}
                onDelete={page.requestDeleteUser}
              />
            ),
          },
        ]
      : []),
  ];

  const statusTabs: ReadonlyArray<{ value: UserStatusFilter; label: string; count: number }> = [
    { value: '', label: t('common.all'), count: page.allUsers.length },
    { value: 'active', label: t('users.filterActive'), count: page.activeCount },
    { value: 'disabled', label: t('users.filterDisabled'), count: page.disabledCount },
  ];

  const toolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2.5">
      <TextInput
        aria-label={t('users.searchLabel')}
        name="user-search"
        spellCheck={false}
        value={page.searchQueryParam}
        placeholder={t('users.searchPlaceholder')}
        className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-80"
        onChange={(e) => page.setSearch(e.target.value)}
      />

      <div className="flex flex-wrap items-center gap-2">
        <div
          role="group"
          aria-label={t('users.statusFilterLabel')}
          className="inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
        >
          {statusTabs.map((tab) => {
            const active = page.statusFilter === tab.value;
            return (
              <button
                key={tab.value || 'all'}
                type="button"
                aria-pressed={active}
                onClick={() => page.setStatusFilter(tab.value)}
                className={cn(
                  'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,border-color,color] duration-150 ease-out',
                  active
                    ? 'waygate-pill-active border-accent-signal/35 text-fg'
                    : 'border-transparent text-fg-secondary hover:text-fg',
                )}
              >
                <PillLabel>{`${tab.label} (${tab.count})`}</PillLabel>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('users.title')}
        freshness={t(isMobile ? 'users.freshnessMobile' : 'users.freshness', {
          total: page.allUsers.length,
          active: page.activeCount,
        })}
        actions={
          canMutate ? (
            <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={page.openCreateUser}>
              {t('users.newUser')}
            </Button>
          ) : undefined
        }
      />

      <DataTable
        variant="dense"
        rows={page.filteredUsers}
        columns={columns}
        getRowKey={(u) => u.id}
        labels={tableLabels}
        loading={page.isLoading}
        error={page.errorMessage}
        onRetry={page.retryList}
        isFiltered={page.isFiltered}
        toolbar={toolbar}
        expandable={{
          expandedKeys: page.expandedUserIds,
          onToggle: page.toggleExpandedUser,
          renderExpanded: (user) => (
            <UserExpandedSubscriptions
              user={user}
              subscriptions={page.subsByUserId.get(user.id) ?? []}
              loading={page.subsLoading}
              error={page.subsError}
              onRetry={page.retrySubs}
              onAddSubscription={(target) => page.openCreateSubscription(target.id)}
              onOpenDelivery={(sub) => page.openDelivery(sub.id)}
              onEditSubscription={page.openEditSubscription}
              canMutate={canMutate}
            />
          ),
        }}
        onRowClick={(u) => page.toggleExpandedUser(u.id)}
        renderMobileCard={(user) => {
          const subtitle = formatUserSubtitle(user.display_name, user.telegram_id);
          const ipEntries = buildUserIpActivity(user, page.subsByUserId.get(user.id));
          return (
            <div className="flex flex-col gap-2.5">
              <div className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 flex-col gap-0.5">
                  <Link
                    to="/users/$id"
                    params={{ id: String(user.id) }}
                    translate="no"
                    onClick={(e) => e.stopPropagation()}
                    className="type-table truncate text-fg hover:text-accent-signal hover:underline"
                  >
                    {user.username}
                  </Link>
                  {subtitle ? (
                    <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                      {subtitle}
                    </span>
                  ) : null}
                </div>
                <StatusBadge variant={user.status} label={statusLabel(user.status)} size="sm" />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2">
                <UserIpActivityCell entries={ipEntries} />
                <span className="type-mono-sm text-fg-secondary">
                  {plural(
                    user.active_subscriptions_count,
                    {
                      one: t('users.activeSubsRatioOne'),
                      few: t('users.activeSubsRatioFew'),
                      many: t('users.activeSubsRatio'),
                      other: t('users.activeSubsRatio'),
                    },
                    { active: user.active_subscriptions_count, total: user.subscriptions_count },
                  )}
                </span>
              </div>

              <QuotaDisplay
                usedBytes={user.total_traffic_used_bytes}
                limitBytes={user.total_traffic_limit_bytes}
              />

              {canMutate ? (
                <UserRowActions
                  user={user}
                  layout="mobile"
                  onAddSubscription={page.openCreateSubscription}
                  onEdit={page.openEditUser}
                  onDelete={page.requestDeleteUser}
                />
              ) : null}
            </div>
          );
        }}
        emptyState={
          <EmptyState
            icon={<NavUsers size={20} />}
            headingLevel="h2"
            title={t('users.emptyTitle')}
            description={t('users.emptyDescription')}
            primaryAction={
              canMutate
                ? {
                    label: t('users.newUser'),
                    leftIcon: <Plus size={16} />,
                    onClick: page.openCreateUser,
                  }
                : undefined
            }
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<NavUsers size={20} />}
            headingLevel="h2"
            title={t('users.filteredEmptyTitle')}
            description={t('users.filteredEmptyDescription')}
            primaryAction={{
              label: t('users.resetFilters'),
              onClick: page.resetFilters,
            }}
          />
        }
      />

      <UserFormDrawer
        open={page.userFormState.open}
        onOpenChange={page.setUserFormOpen}
        mode={page.userFormState.mode}
        user={page.userFormState.user}
        chains={chainsQuery.data?.items}
      />

      <SubscriptionFormDrawer
        open={page.subFormState.open}
        onOpenChange={page.setSubFormOpen}
        mode={page.subFormState.mode}
        subscription={page.subFormState.subscription}
        defaultUserId={page.subFormState.defaultUserId}
        users={page.allUsers}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        chainsLoading={chainsQuery.isLoading}
      />

      <SubscriptionDeliveryDrawer
        open={page.activeSubId !== null}
        onOpenChange={(next) => {
          if (!next) page.closeDelivery();
        }}
        subscriptionId={page.activeSubId}
        initialSubscription={page.activeSub}
        chains={chainsQuery.data?.items}
        nodes={nodesQuery.data?.items}
        onEditSubscription={page.openEditSubscription}
      />

      <ConfirmDialog
        open={page.deleteTarget !== null}
        onOpenChange={(next) => {
          if (!next) page.closeDeleteDialog();
        }}
        variant="destructive"
        title={
          page.deleteTarget
            ? t('users.detail.deleteDialogTitle', { username: page.deleteTarget.username })
            : t('users.deleteDialogTitleFallback')
        }
        description={
          page.deleteTarget
            ? t('users.detail.deleteDialogDesc', {
                username: page.deleteTarget.username,
                count: page.deleteTarget.subscriptions_count,
              })
            : ''
        }
        confirmLabel={t('users.detail.deleteUser')}
        cancelLabel={t('common.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        loading={page.deletingUser}
        onConfirm={page.confirmDeleteUser}
      >
        {page.deleteError ? <InlineAlertBanner severity="error" message={page.deleteError} /> : null}
      </ConfirmDialog>
    </div>
  );
}
