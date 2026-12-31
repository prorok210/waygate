import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EditIcon,
  EmptyState,
  Globe,
  InlineAlertBanner,
  Pill,
  Plus,
  Probe,
  Refresh,
  RowActionButton,
  RowActionsGroup,
  StatusBadge,
  Switch,
  Terminal,
  Trash,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useWebhooksTab } from '../hooks/useWebhooksTab';
import { RevealWebhookSecretDialog } from './RevealWebhookSecretDialog';
import { WebhookDeliveriesDrawer } from './WebhookDeliveriesDrawer';
import { WebhookDetailDrawer } from './WebhookDetailDrawer';
import { WebhookFormDialog } from './WebhookFormDialog';

export function WebhooksSettingsTab() {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const state = useWebhooksTab();
  const [inspectedWebhookId, setInspectedWebhookId] = useState<number | null>(null);
  const inspectedWebhook =
    inspectedWebhookId !== null ? (state.webhooks.find((w) => w.id === inspectedWebhookId) ?? null) : null;

  if (!state.isOwner) {
    return (
      <div className="flex flex-col gap-5 pb-4">
        <EmptyState
          icon={<Globe size={20} />}
          title={t('webhooks.ownerOnlyTitle')}
          description={t('webhooks.ownerOnlyDescription')}
        />
      </div>
    );
  }

  const renderLastDelivery = (row: Schemas['EventWebhookDTO']) => {
    if (!row.last_delivery_at) {
      return <span className="type-meta text-fg-muted">{t('webhooks.neverDelivered')}</span>;
    }
    const ok =
      row.last_status_code !== undefined &&
      row.last_status_code !== null &&
      row.last_status_code >= 200 &&
      row.last_status_code < 300;
    return (
      <div className="flex flex-col gap-0.5">
        <StatusBadge
          size="sm"
          variant={ok ? 'active' : 'failed'}
          label={
            row.last_status_code
              ? t('webhooks.statusOk', { code: row.last_status_code })
              : t('webhooks.statusError')
          }
        />
        <span translate="no" className="type-meta text-fg-secondary">
          {formatDateTime(row.last_delivery_at)}
        </span>
      </div>
    );
  };

  const renderActions = (row: Schemas['EventWebhookDTO'], mobile = false) => {
    const isTesting = state.testingIds.has(row.id);
    if (!mobile) {
      return (
        <RowActionsGroup>
          <RowActionButton
            icon={<Probe size={14} />}
            loading={isTesting}
            label={t('webhooks.actions.testAria', { name: row.name })}
            title={t('webhooks.actions.test')}
            onClick={() => state.sendTest(row)}
          />
          <RowActionButton
            icon={<Terminal size={14} />}
            label={t('webhooks.actions.deliveriesAria', { name: row.name })}
            title={t('webhooks.actions.deliveries')}
            onClick={() => state.openDeliveries(row)}
          />
          <RowActionButton
            icon={<EditIcon size={14} />}
            label={t('webhooks.actions.editAria', { name: row.name })}
            title={t('webhooks.actions.edit')}
            onClick={() => state.openEditDialog(row)}
          />
          <RowActionButton
            icon={<Refresh size={14} />}
            label={t('webhooks.actions.rotateAria', { name: row.name })}
            title={t('webhooks.actions.rotateSecret')}
            onClick={() => state.openRotateDialog(row)}
          />
          <RowActionButton
            tone="danger"
            icon={<Trash size={14} />}
            label={t('webhooks.actions.deleteAria', { name: row.name })}
            title={t('webhooks.actions.delete')}
            onClick={() => state.openDeleteDialog(row)}
          />
        </RowActionsGroup>
      );
    }
    return (
      <div className="flex flex-wrap items-center justify-end gap-1.5" onClick={(e) => e.stopPropagation()}>
        <Button
          variant="secondary"
          size="sm"
          className="waygate-touch-target"
          leftIcon={<Probe size={13} />}
          loading={isTesting}
          aria-label={t('webhooks.actions.testAria', { name: row.name })}
          onClick={() => state.sendTest(row)}
        >
          {t('webhooks.actions.test')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          className="waygate-touch-target"
          leftIcon={<Terminal size={13} />}
          aria-label={t('webhooks.actions.deliveriesAria', { name: row.name })}
          onClick={() => state.openDeliveries(row)}
        >
          {t('webhooks.actions.deliveries')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          className="waygate-touch-target"
          leftIcon={<EditIcon size={13} />}
          aria-label={t('webhooks.actions.editAria', { name: row.name })}
          onClick={() => state.openEditDialog(row)}
        >
          {t('webhooks.actions.edit')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          className="waygate-touch-target"
          leftIcon={<Refresh size={13} />}
          aria-label={t('webhooks.actions.rotateAria', { name: row.name })}
          onClick={() => state.openRotateDialog(row)}
        >
          {t('webhooks.actions.rotateSecret')}
        </Button>
        <Button
          variant="danger-ghost"
          size="sm"
          className="waygate-touch-target"
          leftIcon={<Trash size={13} />}
          aria-label={t('webhooks.actions.deleteAria', { name: row.name })}
          onClick={() => state.openDeleteDialog(row)}
        >
          {t('webhooks.actions.delete')}
        </Button>
      </div>
    );
  };

  const columns: DataTableColumn<Schemas['EventWebhookDTO']>[] = [
    {
      key: 'name',
      header: t('webhooks.columns.name'),
      sortable: true,
      sortAccessor: (row) => row.name,
      renderCell: (row) => (
        <div className="flex min-w-0 max-w-[260px] flex-col gap-0.5">
          <span translate="no" className="type-table truncate text-fg">
            {row.name}
          </span>
          <code translate="no" className="type-mono-sm truncate text-fg-secondary" title={row.url}>
            {row.url}
          </code>
        </div>
      ),
    },
    {
      key: 'events',
      header: t('webhooks.columns.events'),
      renderCell: (row) => (
        <div className="flex max-w-[260px] flex-wrap gap-1">
          {row.events.slice(0, 3).map((ev) => (
            <Pill key={ev} size="sm" translate="no" className="mono bg-capsule text-fg-secondary">
              {ev}
            </Pill>
          ))}
          {row.events.length > 3 ? (
            <Pill size="sm" className="bg-capsule text-fg-muted">
              +{row.events.length - 3}
            </Pill>
          ) : null}
        </div>
      ),
    },
    {
      key: 'enabled',
      header: t('webhooks.columns.enabled'),
      renderCell: (row) => (
        <div onClick={(e) => e.stopPropagation()}>
          <Switch
            checked={row.enabled}
            disabled={state.togglingIds.has(row.id)}
            aria-label={t('webhooks.enabledAria', { name: row.name })}
            onCheckedChange={(checked) => state.toggleEnabled(row, checked)}
          />
        </div>
      ),
    },
    {
      key: 'last_delivery_at',
      header: t('webhooks.columns.lastDelivery'),
      renderCell: renderLastDelivery,
    },
    {
      key: 'actions',
      header: t('webhooks.columns.actions'),
      align: 'right',
      renderCell: (row) => renderActions(row, false),
    },
  ];

  const renderMobileCard = (row: Schemas['EventWebhookDTO']) => (
    <div className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span translate="no" className="type-table truncate text-fg">
            {row.name}
          </span>
          <code translate="no" className="type-mono-sm break-all text-fg-secondary">
            {row.url}
          </code>
        </div>
        <div onClick={(e) => e.stopPropagation()}>
          <Switch
            checked={row.enabled}
            disabled={state.togglingIds.has(row.id)}
            aria-label={t('webhooks.enabledAria', { name: row.name })}
            onCheckedChange={(checked) => state.toggleEnabled(row, checked)}
          />
        </div>
      </div>

      <div className="flex flex-wrap gap-1">
        {row.events.map((ev) => (
          <Pill key={ev} size="sm" translate="no" className="mono bg-capsule text-fg-secondary">
            {ev}
          </Pill>
        ))}
      </div>

      <div className="flex flex-col gap-2.5 border-t border-line-divider pt-2.5">
        {renderLastDelivery(row)}
        {renderActions(row, true)}
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('webhooks.title')}</h2>
          <p className="type-meta text-fg-secondary">{t('webhooks.subtitle')}</p>
        </div>
        <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={state.openCreateDialog}>
          {t('webhooks.createButton')}
        </Button>
      </div>

      <InlineAlertBanner severity="info" message={t('webhooks.signatureNotice')} />

      <DataTable
        title={t('webhooks.tableTitle')}
        variant="dense"
        columns={columns}
        rows={state.webhooks}
        getRowKey={(row) => row.id}
        onRowClick={(row) => setInspectedWebhookId(row.id)}
        selectedRowKey={inspectedWebhook?.id ?? null}
        labels={tableLabels}
        loading={state.isLoading}
        error={state.errorMessage}
        onRetry={state.retry}
        renderMobileCard={renderMobileCard}
        emptyState={
          <EmptyState
            icon={<Globe size={20} />}
            title={t('webhooks.emptyTitle')}
            description={t('webhooks.emptyDescription')}
            primaryAction={{
              label: t('webhooks.createButton'),
              leftIcon: <Plus size={16} />,
              onClick: state.openCreateDialog,
            }}
          />
        }
      />

      <WebhookDetailDrawer
        webhook={inspectedWebhook}
        testing={Boolean(inspectedWebhook && state.testingIds.has(inspectedWebhook.id))}
        onClose={() => setInspectedWebhookId(null)}
        onTest={state.sendTest}
        onOpenDeliveries={state.openDeliveries}
        onRotateSecret={state.openRotateDialog}
        onEdit={(wh) => {
          setInspectedWebhookId(null);
          state.openEditDialog(wh);
        }}
      />

      <WebhookFormDialog
        key={state.formKey}
        open={state.formOpen}
        editing={state.editingWebhook}
        onOpenChange={state.setFormOpen}
        onCreated={state.handleCreated}
      />

      <RevealWebhookSecretDialog
        open={Boolean(state.revealed)}
        revealed={state.revealed}
        onClose={state.closeRevealed}
      />

      <WebhookDeliveriesDrawer
        key={state.deliveriesTarget?.id ?? 'closed'}
        webhook={state.deliveriesTarget}
        onClose={state.closeDeliveries}
      />

      <ConfirmDialog
        open={Boolean(state.rotateTarget)}
        onOpenChange={(open) => {
          if (!open) state.closeRotateDialog();
        }}
        variant="destructive"
        title={t('webhooks.rotateDialog.title')}
        description={
          state.rotateTarget ? t('webhooks.rotateDialog.description', { name: state.rotateTarget.name }) : ''
        }
        confirmLabel={t('webhooks.rotateDialog.confirmLabel')}
        cancelLabel={t('webhooks.formDialog.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        loading={state.isRotating}
        onConfirm={state.confirmRotate}
      >
        {state.rotateError ? (
          <InlineAlertBanner
            severity="error"
            code={state.rotateError.code}
            message={state.rotateError.message}
          />
        ) : null}
      </ConfirmDialog>

      <ConfirmDialog
        open={Boolean(state.deleteTarget)}
        onOpenChange={(open) => {
          if (!open) state.closeDeleteDialog();
        }}
        variant="destructive"
        title={t('webhooks.deleteDialog.title')}
        description={
          state.deleteTarget ? t('webhooks.deleteDialog.description', { name: state.deleteTarget.name }) : ''
        }
        confirmLabel={t('webhooks.deleteDialog.confirmLabel')}
        cancelLabel={t('webhooks.formDialog.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        loading={state.isDeleting}
        onConfirm={state.confirmDelete}
      >
        {state.deleteError ? (
          <InlineAlertBanner
            severity="error"
            code={state.deleteError.code}
            message={state.deleteError.message}
          />
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
