import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  Key,
  NavAdmins,
  Pill,
  Plus,
  RowActionButton,
  RowActionsGroup,
  Select,
  StatusBadge,
  Trash,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { isAdminRole } from '@/modules/auth';
import { useAdminsPage } from '../hooks/useAdminsPage';
import { AdminDetailDrawer } from './AdminDetailDrawer';
import { CreateAdminDialog } from './CreateAdminDialog';
import { StepUpResetPasswordDialog } from './StepUpResetPasswordDialog';

export interface AdminsSettingsTabProps {
  embedded?: boolean;
}

export function AdminsSettingsTab({ embedded = true }: AdminsSettingsTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const page = useAdminsPage();
  const [inspectedAdminId, setInspectedAdminId] = useState<number | null>(null);
  const inspectedAdmin =
    inspectedAdminId !== null ? (page.admins.find((a) => a.id === inspectedAdminId) ?? null) : null;

  if (!page.isOwner) {
    return (
      <div className="flex flex-col gap-5 pb-4">
        <EmptyState
          icon={<NavAdmins size={20} />}
          title={t('admins.ownerOnlyTitle')}
          description={t('admins.ownerOnlyDescription')}
        />
      </div>
    );
  }

  const roleOptions: SelectOption[] = [
    { value: 'owner' satisfies Schemas['AdminRole'], label: t('admins.roles.owner') },
    { value: 'operator' satisfies Schemas['AdminRole'], label: t('admins.roles.operator') },
    { value: 'viewer' satisfies Schemas['AdminRole'], label: t('admins.roles.viewer') },
  ];

  const getDeleteDisabledReason = (row: Schemas['AdminDTO']): string | undefined => {
    if (page.currentAdmin?.id === row.id) return t('admins.deleteSelfDisabled');
    if (page.isLastAdmin) return t('admins.deleteLastDisabled');
    if (page.isLastOwner(row)) return t('admins.deleteLastOwnerDisabled');
    return undefined;
  };

  const columns: DataTableColumn<Schemas['AdminDTO']>[] = [
    {
      key: 'id',
      header: t('admins.columns.id'),
      sortable: true,
      sortAccessor: (row) => row.id,
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          #{row.id}
        </span>
      ),
    },
    {
      key: 'username',
      header: t('admins.columns.username'),
      sortable: true,
      sortAccessor: (row) => row.username,
      renderCell: (row) => {
        const isSelf = page.currentAdmin?.id === row.id;
        return (
          <div className="flex flex-wrap items-center gap-2">
            <span translate="no" className="type-table text-fg">
              {row.username}
            </span>
            {isSelf ? (
              <Pill size="sm" className="bg-accent-tint text-accent-signal">
                {t('admins.youBadge')}
              </Pill>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'role',
      header: t('admins.columns.role'),
      sortable: true,
      sortAccessor: (row) => row.role,
      renderCell: (row) => {
        const lastOwner = page.isLastOwner(row);
        const disabled = lastOwner || page.updatingRoleId === row.id;
        return (
          <div
            className="w-36"
            title={lastOwner ? t('admins.demoteLastOwnerDisabled') : undefined}
            onClick={(e) => e.stopPropagation()}
          >
            <Select
              size="sm"
              value={row.role}
              options={roleOptions}
              disabled={disabled}
              ariaLabel={t('admins.roleSelectAria', { username: row.username })}
              onValueChange={(next) => {
                if (isAdminRole(next)) {
                  page.changeAdminRole(row, next);
                }
              }}
            />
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
        const disabledReason = getDeleteDisabledReason(row);
        const deleteDisabled = Boolean(disabledReason);

        return (
          <RowActionsGroup>
            <RowActionButton
              icon={<Key size={14} />}
              label={t('admins.resetPasswordAria', { username: row.username })}
              title={t('admins.resetPassword')}
              onClick={() => page.setResetTarget(row)}
            />
            <RowActionButton
              tone="danger"
              icon={<Trash size={14} />}
              disabled={deleteDisabled}
              label={t('admins.deleteAdminAria', { username: row.username })}
              title={disabledReason ?? t('admins.delete')}
              onClick={() => page.openDeleteDialog(row)}
            />
          </RowActionsGroup>
        );
      },
    },
  ];

  const renderMobileCard = (row: Schemas['AdminDTO']) => {
    const isSelf = page.currentAdmin?.id === row.id;
    const disabledReason = getDeleteDisabledReason(row);
    const deleteDisabled = Boolean(disabledReason);
    const lastOwner = page.isLastOwner(row);

    return (
      <div className="flex flex-col gap-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span translate="no" className="type-table truncate text-fg">
              {row.username}
            </span>
            {isSelf ? (
              <Pill size="sm" className="bg-accent-tint text-accent-signal">
                {t('admins.youBadge')}
              </Pill>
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
          <div
            className="w-40"
            title={lastOwner ? t('admins.demoteLastOwnerDisabled') : undefined}
            onClick={(e) => e.stopPropagation()}
          >
            <Select
              size="sm"
              value={row.role}
              options={roleOptions}
              disabled={lastOwner || page.updatingRoleId === row.id}
              ariaLabel={t('admins.roleSelectAria', { username: row.username })}
              onValueChange={(next) => {
                if (isAdminRole(next)) {
                  page.changeAdminRole(row, next);
                }
              }}
            />
          </div>
          <span translate="no" title={row.created_at} className="type-mono-sm text-fg-secondary">
            #{row.id} · {t('admins.mobile.createdPrefix')}: {formatDateTime(row.created_at)}
          </span>
        </div>

        <div
          className="flex flex-wrap items-center justify-end gap-1.5 border-t border-line-divider pt-2.5"
          onClick={(e) => e.stopPropagation()}
        >
          <Button
            variant="ghost"
            size="sm"
            className="waygate-touch-target"
            leftIcon={<Key size={13} />}
            aria-label={t('admins.resetPasswordAria', { username: row.username })}
            onClick={() => page.setResetTarget(row)}
          >
            {t('admins.resetPassword')}
          </Button>
          <Button
            variant="danger-ghost"
            size="sm"
            className="waygate-touch-target"
            leftIcon={<Trash size={13} />}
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
    <div className="flex flex-col gap-5 pb-4">
      {embedded ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <h2 className="type-heading text-fg">{t('admins.title')}</h2>
            <p className="type-meta text-fg-secondary">{t('admins.subtitle')}</p>
          </div>
          <Button
            variant="primary"
            size="md"
            className="shrink-0"
            leftIcon={<Plus size={16} />}
            onClick={() => page.setCreateOpen(true)}
          >
            {t('admins.createAdmin')}
          </Button>
        </div>
      ) : null}

      <DataTable
        title={t('admins.tableTitle')}
        variant="dense"
        columns={columns}
        rows={page.admins}
        getRowKey={(row) => row.id}
        onRowClick={(row) => setInspectedAdminId(row.id)}
        selectedRowKey={inspectedAdmin?.id ?? null}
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

      <section aria-label={t('admins.columns.role')} className="grid grid-cols-1 gap-3 md:grid-cols-3">
        {(
          [
            { role: 'owner', label: t('admins.roles.owner'), desc: t('admins.roles.ownerDesc') },
            { role: 'operator', label: t('admins.roles.operator'), desc: t('admins.roles.operatorDesc') },
            { role: 'viewer', label: t('admins.roles.viewer'), desc: t('admins.roles.viewerDesc') },
          ] as const
        ).map((item) => (
          <div
            key={item.role}
            className="flex flex-col gap-1 rounded-lg border border-line-hairline bg-surface px-4 py-3"
          >
            <span className="type-table font-semibold text-fg">{item.label}</span>
            <p className="type-meta text-fg-secondary">{item.desc}</p>
          </div>
        ))}
      </section>

      <AdminDetailDrawer
        admin={inspectedAdmin}
        isSelf={Boolean(inspectedAdmin && page.currentAdmin?.id === inspectedAdmin.id)}
        onClose={() => setInspectedAdminId(null)}
        onResetPassword={page.setResetTarget}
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
