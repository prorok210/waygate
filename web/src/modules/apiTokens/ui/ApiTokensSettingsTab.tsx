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
  Pill,
  Plus,
  StatusBadge,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { useApiTokensTab } from '../hooks/useApiTokensTab';
import { getApiTokenStatus } from '../model/apiTokenUtils';
import { ApiTokenDetailDrawer } from './ApiTokenDetailDrawer';
import { CreateApiTokenDialog } from './CreateApiTokenDialog';
import { RevealApiTokenDialog } from './RevealApiTokenDialog';

export function ApiTokensSettingsTab() {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const state = useApiTokensTab();
  const [inspectedTokenId, setInspectedTokenId] = useState<number | null>(null);
  const inspectedToken =
    inspectedTokenId !== null ? (state.tokens.find((tok) => tok.id === inspectedTokenId) ?? null) : null;

  if (!state.isOwner) {
    return (
      <div className="flex flex-col gap-5 pb-4">
        <EmptyState
          icon={<Key size={20} />}
          title={t('apiTokens.ownerOnlyTitle')}
          description={t('apiTokens.ownerOnlyDescription')}
        />
      </div>
    );
  }

  const renderStatusBadge = (row: Schemas['APITokenDTO']) => {
    const status = getApiTokenStatus(row);
    switch (status) {
      case 'revoked':
        return <StatusBadge variant="muted" tone="crit" size="sm" label={t('apiTokens.status.revoked')} />;
      case 'expired':
        return <StatusBadge variant="degraded" size="sm" label={t('apiTokens.status.expired')} />;
      default:
        return <StatusBadge variant="active" tone="ok" size="sm" label={t('apiTokens.status.active')} />;
    }
  };

  const columns: DataTableColumn<Schemas['APITokenDTO']>[] = [
    {
      key: 'name',
      header: t('apiTokens.columns.name'),
      sortable: true,
      sortAccessor: (row) => row.name,
      className: 'pr-1.5 first:pl-3.5 xl:px-3 xl:first:pl-5',
      renderCell: (row) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-table text-fg">
            {row.name}
          </span>
          <code translate="no" className="type-mono-sm text-fg-secondary">
            {row.token_prefix}…
          </code>
        </div>
      ),
    },
    {
      key: 'role',
      header: t('apiTokens.columns.role'),
      className: 'px-1.5 xl:px-3',
      renderCell: (row) => (
        <Pill size="sm" className="bg-capsule text-fg-secondary">
          {t(`apiTokens.roles.${row.role}`)}
        </Pill>
      ),
    },
    {
      key: 'scopes',
      header: t('apiTokens.columns.scopes'),
      className: 'px-1.5 xl:px-3',
      renderCell: (row) => (
        <div className="flex max-w-[180px] flex-wrap gap-1 xl:max-w-xs">
          {row.scopes.map((scope) => (
            <Pill key={scope} size="sm" translate="no" className="mono bg-capsule text-fg-secondary">
              {scope}
            </Pill>
          ))}
        </div>
      ),
    },
    {
      key: 'allowed_cidrs',
      header: t('apiTokens.columns.cidrs'),
      className: 'px-1.5 xl:px-3',
      renderCell: (row) =>
        row.allowed_cidrs.length > 0 ? (
          <span translate="no" className="type-mono-sm text-fg-secondary">
            {row.allowed_cidrs.join(', ')}
          </span>
        ) : (
          <span className="type-meta text-fg-muted">{t('apiTokens.anyIp')}</span>
        ),
    },
    {
      key: 'status',
      header: t('apiTokens.columns.status'),
      className: 'px-1.5 xl:px-3',
      renderCell: renderStatusBadge,
    },
    {
      key: 'last_used_at',
      header: t('apiTokens.columns.lastUsed'),
      className: 'px-1.5 xl:px-3',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          {row.last_used_at ? formatDateTime(row.last_used_at) : t('apiTokens.neverUsed')}
        </span>
      ),
    },
    {
      key: 'expires_at',
      header: t('apiTokens.columns.expires'),
      className: 'px-1.5 xl:px-3',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          {row.expires_at ? formatDateTime(row.expires_at) : t('apiTokens.noExpiry')}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('apiTokens.columns.actions'),
      align: 'right',
      className: 'pl-1.5 last:pr-3.5 xl:px-3 xl:last:pr-5',
      renderCell: (row) => {
        const isRevoked = Boolean(row.revoked_at);
        return (
          <div onClick={(e) => e.stopPropagation()}>
            <Button
              variant="danger-ghost"
              size="sm"
              disabled={isRevoked}
              aria-label={t('apiTokens.revokeAria', { name: row.name })}
              onClick={() => state.openRevokeDialog(row)}
            >
              {t('apiTokens.revoke')}
            </Button>
          </div>
        );
      },
    },
  ];

  const renderMobileCard = (row: Schemas['APITokenDTO']) => (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span translate="no" className="type-table truncate text-fg">
            {row.name}
          </span>
          <code translate="no" className="type-mono-sm text-fg-secondary">
            {row.token_prefix}…
          </code>
        </div>
        {renderStatusBadge(row)}
      </div>

      <div className="flex flex-wrap gap-1">
        <Pill size="sm" className="bg-capsule text-fg">
          {t(`apiTokens.roles.${row.role}`)}
        </Pill>
        {row.scopes.map((scope) => (
          <Pill key={scope} size="sm" translate="no" className="mono bg-capsule text-fg-secondary">
            {scope}
          </Pill>
        ))}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-fg-secondary">
        <span className="type-meta">
          {row.expires_at
            ? `${t('apiTokens.columns.expires')}: ${formatDateTime(row.expires_at)}`
            : t('apiTokens.noExpiry')}
        </span>
        <div onClick={(e) => e.stopPropagation()}>
          <Button
            variant="danger-ghost"
            size="sm"
            className="waygate-touch-target"
            disabled={Boolean(row.revoked_at)}
            aria-label={t('apiTokens.revokeAria', { name: row.name })}
            onClick={() => state.openRevokeDialog(row)}
          >
            {t('apiTokens.revoke')}
          </Button>
        </div>
      </div>
    </div>
  );

  return (
    <div className="flex flex-col gap-5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('apiTokens.title')}</h2>
          <p className="type-meta text-fg-secondary">{t('apiTokens.subtitle')}</p>
        </div>
        <Button
          variant="primary"
          size="md"
          leftIcon={<Plus size={16} />}
          onClick={() => state.setCreateOpen(true)}
        >
          {t('apiTokens.createToken')}
        </Button>
      </div>

      <InlineAlertBanner severity="info" message={t('apiTokens.restrictionsNotice')} />

      <DataTable
        title={t('apiTokens.tableTitle')}
        variant="dense"
        columns={columns}
        rows={state.tokens}
        getRowKey={(row) => row.id}
        onRowClick={(row) => setInspectedTokenId(row.id)}
        selectedRowKey={inspectedToken?.id ?? null}
        labels={tableLabels}
        loading={state.isLoading}
        error={state.errorMessage}
        onRetry={state.retry}
        renderMobileCard={renderMobileCard}
        emptyState={
          <EmptyState
            icon={<Key size={20} />}
            title={t('apiTokens.emptyTitle')}
            description={t('apiTokens.emptyDescription')}
            primaryAction={{
              label: t('apiTokens.createToken'),
              leftIcon: <Plus size={16} />,
              onClick: () => state.setCreateOpen(true),
            }}
          />
        }
      />

      <ApiTokenDetailDrawer
        token={inspectedToken}
        onClose={() => setInspectedTokenId(null)}
        onRevoke={state.openRevokeDialog}
      />

      <CreateApiTokenDialog
        open={state.createOpen}
        onOpenChange={state.setCreateOpen}
        onCreated={state.handleCreated}
      />

      <RevealApiTokenDialog
        open={Boolean(state.revealedToken)}
        response={state.revealedToken}
        onClose={state.closeRevealedToken}
      />

      <ConfirmDialog
        open={Boolean(state.revokeTarget)}
        onOpenChange={(open) => {
          if (!open) state.closeRevokeDialog();
        }}
        variant="destructive"
        title={t('apiTokens.revokeDialog.title')}
        description={
          state.revokeTarget
            ? t('apiTokens.revokeDialog.description', {
                name: state.revokeTarget.name,
                prefix: state.revokeTarget.token_prefix,
              })
            : ''
        }
        confirmLabel={t('apiTokens.revokeDialog.confirmLabel')}
        cancelLabel={t('apiTokens.cancel')}
        closeLabel={t('common.dialog.closeAria')}
        loading={state.isRevoking}
        onConfirm={state.confirmRevoke}
      >
        {state.revokeError ? (
          <InlineAlertBanner
            severity="error"
            code={state.revokeError.code}
            message={state.revokeError.message}
          />
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
