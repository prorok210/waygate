import type { AdminDTO } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  NavAdmins,
  Plus,
  StatusBadge,
  SubHeaderStrip,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { CreateAdminDialog, StepUpResetPasswordDialog, useAdminsPage } from '@/modules/admins';

export function AdminsPage() {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const page = useAdminsPage();

  const columns: DataTableColumn<AdminDTO>[] = [
    {
      key: 'id',
      header: t('admins.columns.id'),
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          #{row.id}
        </span>
      ),
    },
    {
      key: 'username',
      header: t('admins.columns.username'),
      renderCell: (row) => {
        const isSelf = page.currentAdmin?.id === row.id;
        return (
          <div className="flex flex-wrap items-center gap-2">
            <span translate="no" className="type-table text-fg">
              {row.username}
            </span>
            {isSelf ? (
              <span className="waygate-pill inline-flex h-5 items-center rounded-full border border-accent-signal/40 bg-violet-tint px-2 text-[0.75rem] leading-none font-medium text-accent-signal">
                <span className="waygate-pill-label">{t('admins.youBadge')}</span>
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'totp_enabled',
      header: t('admins.columns.twoFaStatus'),
      renderCell: (row) => (
        <StatusBadge
          variant={row.totp_enabled ? 'active' : 'muted'}
          tone={row.totp_enabled ? 'ok' : 'muted'}
          size="sm"
          label={row.totp_enabled ? t('admins.twoFaEnabled') : t('admins.twoFaDisabled')}
        />
      ),
    },
    {
      key: 'created_at',
      header: t('admins.columns.created'),
      renderCell: (row) => (
        <span translate="no" title={row.created_at} className="type-mono-sm text-fg-secondary">
          {formatDateTime(row.created_at)}
        </span>
      ),
    },
    {
      key: 'updated_at',
      header: t('admins.columns.updated'),
      renderCell: (row) => (
        <span translate="no" title={row.updated_at} className="type-mono-sm text-fg-secondary">
          {formatDateTime(row.updated_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('admins.columns.actions'),
      align: 'right',
      renderCell: (row) => {
        const isSelf = page.currentAdmin?.id === row.id;
        const deleteDisabled = isSelf || page.isLastAdmin;
        const disabledReason = isSelf
          ? t('admins.deleteSelfDisabled')
          : page.isLastAdmin
            ? t('admins.deleteLastDisabled')
            : undefined;

        return (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="secondary"
              size="sm"
              aria-label={t('admins.resetPasswordAria', { username: row.username })}
              onClick={() => page.setResetTarget(row)}
            >
              {t('admins.resetPassword')}
            </Button>
            <Button
              variant="danger-outline"
              size="sm"
              disabled={deleteDisabled}
              title={disabledReason}
              aria-label={t('admins.deleteAdminAria', { username: row.username })}
              onClick={() => page.openDeleteDialog(row)}
            >
              {t('admins.delete')}
            </Button>
          </div>
        );
      },
    },
  ];

  const renderMobileCard = (row: AdminDTO) => {
    const isSelf = page.currentAdmin?.id === row.id;
    const deleteDisabled = isSelf || page.isLastAdmin;
    const disabledReason = isSelf
      ? t('admins.deleteSelfDisabled')
      : page.isLastAdmin
        ? t('admins.deleteLastDisabled')
        : undefined;

    return (
      <div className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-3.5">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span translate="no" className="type-table truncate text-fg">
              {row.username}
            </span>
            {isSelf ? (
              <span className="waygate-pill inline-flex h-5 items-center rounded-full border border-accent-signal/40 bg-violet-tint px-2 text-[0.75rem] leading-none font-medium text-accent-signal">
                <span className="waygate-pill-label">{t('admins.youBadge')}</span>
              </span>
            ) : null}
          </div>
          <StatusBadge
            variant={row.totp_enabled ? 'active' : 'muted'}
            tone={row.totp_enabled ? 'ok' : 'muted'}
            size="sm"
            label={row.totp_enabled ? t('admins.twoFaEnabled') : t('admins.twoFaDisabled')}
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <span translate="no" className="type-mono-sm text-fg-muted">
            #{row.id}
          </span>
          <span translate="no" title={row.created_at} className="type-mono-sm text-fg-secondary">
            {t('admins.mobile.createdPrefix')}: {formatDateTime(row.created_at)}
          </span>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-hairline pt-2.5">
          <Button
            variant="secondary"
            size="sm"
            className="waygate-touch-target"
            aria-label={t('admins.resetPasswordAria', { username: row.username })}
            onClick={() => page.setResetTarget(row)}
          >
            {t('admins.resetPassword')}
          </Button>
          <Button
            variant="danger-outline"
            size="sm"
            className="waygate-touch-target"
            disabled={deleteDisabled}
            title={disabledReason}
            aria-label={t('admins.deleteAdminAria', { username: row.username })}
            onClick={() => page.openDeleteDialog(row)}
          >
            {t('admins.delete')}
          </Button>
        </div>
      </div>
    );
  };

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        breadcrumbs={[{ label: t('settings.title'), to: '/settings' }, { label: t('admins.title') }]}
        title={t('admins.title')}
        freshness={t('admins.subtitle')}
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => page.setCreateOpen(true)}
          >
            {t('admins.createAdmin')}
          </Button>
        }
      />

      <DataTable
        title={t('admins.tableTitle')}
        variant="pill-list"
        columns={columns}
        rows={page.admins}
        getRowKey={(row) => row.id}
        labels={tableLabels}
        loading={page.isLoading}
        error={page.errorMessage}
        onRetry={page.retry}
        renderMobileCard={renderMobileCard}
        emptyState={
          <EmptyState
            icon={<NavAdmins size={20} />}
            title={t('admins.emptyTitle')}
            description={t('admins.emptyDescription')}
            primaryAction={{
              label: t('admins.createAdmin'),
              leftIcon: <Plus size={16} />,
              onClick: () => page.setCreateOpen(true),
            }}
          />
        }
      />

      <CreateAdminDialog open={page.createOpen} onOpenChange={page.setCreateOpen} />

      <StepUpResetPasswordDialog
        target={page.resetTarget}
        onOpenChange={(open) => {
          if (!open) page.setResetTarget(null);
        }}
      />

      <ConfirmDialog
        open={Boolean(page.deleteTarget)}
        onOpenChange={(open) => {
          if (!open) {
            page.closeDeleteDialog();
          }
        }}
        variant={page.deleteError?.code === 'conflict' ? 'conflict-409' : 'destructive'}
        title={
          page.deleteError?.code === 'conflict'
            ? t('admins.deleteDialog.conflictTitle')
            : t('admins.deleteDialog.title')
        }
        description={
          page.deleteTarget
            ? t('admins.deleteDialog.description', {
                username: page.deleteTarget.username,
                id: page.deleteTarget.id,
              })
            : ''
        }
        confirmLabel={
          page.deleteError?.code === 'conflict'
            ? t('admins.deleteDialog.conflictConfirmLabel')
            : t('admins.deleteDialog.confirmLabel')
        }
        cancelLabel={t('admins.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        blockingItemsHeading={t('common.dialog.blockingDeletion')}
        loading={page.isDeleting}
        onConfirm={page.confirmDelete}
      >
        {page.deleteError ? (
          <InlineAlertBanner
            severity={page.deleteError.code === 'conflict' ? 'warning' : 'error'}
            code={page.deleteError.code}
            message={page.deleteError.message}
          />
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
