import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import { Button, ConfirmDialog, DataTable, EmptyState, NavAccount, StatusBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural } from '@/i18n';
import { useSessionsTab } from '../hooks/useSessionsTab';

export function SessionsTab() {
  const { t } = useI18n();
  const plural = usePlural();
  const tableLabels = useDataTableLabels();
  const state = useSessionsTab();

  const columns: DataTableColumn<Schemas['SessionInfoDTO']>[] = [
    {
      key: 'client',
      header: t('account.sessions.columns.client'),
      renderCell: (row) => (
        <div className="flex min-w-0 items-center gap-2">
          <span
            className="type-table min-w-0 max-w-[300px] flex-1 truncate text-fg"
            title={row.user_agent || t('account.sessions.unknownClient')}
          >
            {row.user_agent || t('account.sessions.unknownClient')}
          </span>
          {row.current ? (
            <StatusBadge
              variant="active"
              size="sm"
              className="shrink-0 whitespace-nowrap"
              label={t('account.sessions.currentSessionBadge')}
            />
          ) : (
            <StatusBadge
              variant="info"
              size="sm"
              className="shrink-0 whitespace-nowrap"
              label={t('account.sessions.activeBadge')}
            />
          )}
        </div>
      ),
    },
    {
      key: 'created_at',
      header: t('account.sessions.columns.created'),
      renderCell: (row) => (
        <span translate="no" title={row.created_at} className="type-mono-sm text-fg-secondary">
          {formatDateTime(row.created_at)}
        </span>
      ),
    },
    {
      key: 'last_seen_at',
      header: t('account.sessions.columns.lastSeen'),
      renderCell: (row) => (
        <span translate="no" title={row.last_seen_at} className="type-mono-sm text-fg-secondary">
          {formatDateTime(row.last_seen_at)}
        </span>
      ),
    },
    {
      key: 'expires_at',
      header: t('account.sessions.columns.expires'),
      renderCell: (row) => (
        <span translate="no" title={row.expires_at} className="type-mono-sm text-fg-secondary">
          {formatDateTime(row.expires_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('account.sessions.columns.actions'),
      align: 'right',
      stickyLast: true,
      className: 'w-[1%] whitespace-nowrap pl-2 last:pr-3',
      renderCell: (row) =>
        row.current ? (
          <Button
            variant="ghost"
            size="sm"
            disabled
            title={t('account.sessions.currentButtonTitle')}
            aria-label={t('account.sessions.currentButtonAria')}
          >
            {t('account.sessions.currentButton')}
          </Button>
        ) : (
          <Button
            variant="danger-ghost"
            size="sm"
            aria-label={t('account.sessions.revokeAria', { id: row.id })}
            onClick={() => state.setSessionToRevoke(row)}
          >
            {t('account.sessions.revokeButton')}
          </Button>
        ),
    },
  ];

  const renderMobileCard = (row: Schemas['SessionInfoDTO']) => (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-start justify-between gap-2">
        <span
          className="type-table min-w-0 flex-1 truncate text-fg"
          title={row.user_agent || t('account.sessions.unknownClient')}
        >
          {row.user_agent || t('account.sessions.unknownClient')}
        </span>
        {row.current ? (
          <StatusBadge
            variant="active"
            size="sm"
            className="shrink-0 whitespace-nowrap"
            label={t('account.sessions.currentSessionBadge')}
          />
        ) : (
          <StatusBadge
            variant="info"
            size="sm"
            className="shrink-0 whitespace-nowrap"
            label={t('account.sessions.activeBadge')}
          />
        )}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-fg-secondary">
        <span translate="no" title={row.last_seen_at} className="type-mono-sm">
          {t('account.sessions.mobile.lastSeenPrefix')}: {formatDateTime(row.last_seen_at)}
        </span>
        <span translate="no" title={row.expires_at} className="type-mono-sm text-fg-muted">
          {t('account.sessions.mobile.expiresPrefix')}: {formatDateTime(row.expires_at)}
        </span>
      </div>

      <div className="flex items-center justify-end border-t border-line-divider pt-2.5">
        {row.current ? (
          <Button
            variant="ghost"
            size="sm"
            className="waygate-touch-target"
            disabled
            title={t('account.sessions.currentButtonTitle')}
            aria-label={t('account.sessions.currentButtonAria')}
          >
            {t('account.sessions.currentButton')}
          </Button>
        ) : (
          <Button
            variant="danger-ghost"
            size="sm"
            className="waygate-touch-target"
            aria-label={t('account.sessions.revokeAria', { id: row.id })}
            onClick={() => state.setSessionToRevoke(row)}
          >
            {t('account.sessions.revokeButton')}
          </Button>
        )}
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-4">
      <DataTable
        title={t('account.sessions.title')}
        variant="dense"
        columns={columns}
        rows={state.sessions}
        getRowKey={(row) => row.id}
        labels={tableLabels}
        loading={state.isLoading}
        error={state.errorMessage}
        onRetry={state.retry}
        renderMobileCard={renderMobileCard}
        toolbar={
          <Button
            variant="danger-outline"
            size="sm"
            disabled={state.otherSessionsCount === 0}
            onClick={() => state.setRevokeOthersOpen(true)}
          >
            {t('account.sessions.revokeOthersButton')}
          </Button>
        }
        emptyState={
          <EmptyState
            icon={<NavAccount size={20} />}
            title={t('account.sessions.emptyTitle')}
            description={t('account.sessions.emptyDescription')}
          />
        }
      />

      <ConfirmDialog
        open={Boolean(state.sessionToRevoke)}
        onOpenChange={(open) => {
          if (!open) state.setSessionToRevoke(null);
        }}
        variant="destructive"
        title={t('account.sessions.revokeSingleDialog.title')}
        description={
          state.sessionToRevoke
            ? t('account.sessions.revokeSingleDialog.description', {
                id: state.sessionToRevoke.id,
                client: state.sessionToRevoke.user_agent || t('account.sessions.unknownClient'),
              })
            : ''
        }
        confirmLabel={t('account.sessions.revokeSingleDialog.confirmLabel')}
        cancelLabel={t('account.cancel')}
        loading={state.isRevokingSingle}
        onConfirm={state.confirmRevokeSingle}
      />

      <ConfirmDialog
        open={state.revokeOthersOpen}
        onOpenChange={state.setRevokeOthersOpen}
        variant="destructive"
        title={t('account.sessions.revokeOthersDialog.title')}
        description={plural(state.otherSessionsCount, {
          one: t('account.sessions.revokeOthersDialog.descriptionOne'),
          few: t('account.sessions.revokeOthersDialog.descriptionFew'),
          many: t('account.sessions.revokeOthersDialog.description'),
          other: t('account.sessions.revokeOthersDialog.description'),
        })}
        confirmLabel={t('account.sessions.revokeOthersDialog.confirmLabel')}
        cancelLabel={t('account.cancel')}
        loading={state.isRevokingOthers}
        onConfirm={state.confirmRevokeOthers}
      />
    </div>
  );
}
