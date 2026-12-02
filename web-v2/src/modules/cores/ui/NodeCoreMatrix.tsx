import { Link } from 'react-router-dom';
import { cn } from '@/common/cn';
import { DataTable, EmptyState, NavNodes, StatusBadge, TwoLineEntityCell } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { NodeCoreRowSummary } from '../model/coreSummary';

export interface NodeCoreMatrixProps {
  rows: NodeCoreRowSummary[];
  loading: boolean;
}

export function NodeCoreMatrix({ rows, loading }: NodeCoreMatrixProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const renderSyncBadge = (row: NodeCoreRowSummary) => {
    switch (row.syncStatus) {
      case 'apply_error':
        return <StatusBadge variant="apply_error" label={t('cores.syncApplyError')} size="sm" />;
      case 'pending':
        return <StatusBadge tone="info" label={t('cores.syncPending')} size="sm" />;
      case 'disabled':
        return <StatusBadge variant="disabled" label={t('cores.syncDisabled')} size="sm" />;
      case 'in_sync':
      default:
        return <StatusBadge variant="in_sync" label={t('cores.syncInSync')} size="sm" />;
    }
  };

  const renderRoleText = (row: NodeCoreRowSummary) =>
    row.coreType === 'haproxy'
      ? t('cores.roleHaproxyRelay', { port: row.transportLabel })
      : t('cores.roleXrayTransport', { transport: row.transportLabel });

  const columns: DataTableColumn<NodeCoreRowSummary>[] = [
    {
      key: 'node',
      header: t('cores.colNode'),
      stickyFirst: true,
      renderCell: (row) => (
        <div className="flex min-w-0 flex-col gap-1">
          <TwoLineEntityCell
            title={row.node.name}
            subtitle={row.node.public_ipv4 || row.node.agent_addr}
            to={`/nodes/${row.node.id}`}
          />
          {row.needsAttention && row.node.last_error ? (
            <span className="type-mono-sm max-w-[260px] truncate text-crit">{row.node.last_error}</span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'driver',
      header: t('cores.colCoreDriver'),
      renderCell: (row) => (
        <StatusBadge
          variant={row.coreType === 'haproxy' ? 'haproxy' : row.coreType === 'xray' ? 'xray' : undefined}
          tone={row.coreType === 'haproxy' ? 'orchid' : row.coreType === 'xray' ? 'teal' : 'info'}
          label={row.coreDisplayName}
          size="sm"
        />
      ),
    },
    {
      key: 'mode',
      header: t('cores.colConfigMode'),
      renderCell: (row) => <span className="type-table capitalize text-fg">{row.configMode}</span>,
    },
    {
      key: 'sync',
      header: t('cores.colSyncStatus'),
      renderCell: renderSyncBadge,
    },
    {
      key: 'role',
      header: t('cores.colTransportRole'),
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          {renderRoleText(row)}
        </span>
      ),
    },
    {
      key: 'action',
      header: t('cores.colAction'),
      align: 'right',
      stickyLast: true,
      renderCell: (row) => (
        <Link
          to={`/nodes/${row.node.id}?tab=config`}
          className="waygate-touch-target inline-flex h-8 items-center justify-center rounded-full border border-btn-secondary-border bg-btn-secondary-bg px-3.5 text-[0.75rem] font-medium text-btn-secondary-text transition-[background-color,border-color] duration-150 hover:border-line-control-hover hover:bg-elevated-hover"
        >
          {t('cores.openConfig')}
        </Link>
      ),
    },
  ];

  return (
    <section aria-label={t('cores.matrixTitle', { count: rows.length })}>
      <DataTable
        title={t('cores.matrixTitle', { count: rows.length })}
        toolbar={<span className="type-meta text-fg-secondary">{t('cores.matrixSubtitle')}</span>}
        columns={columns}
        rows={rows}
        getRowKey={(row) => row.node.id}
        labels={tableLabels}
        loading={loading}
        renderMobileCard={(row) => (
          <div
            className={cn(
              'flex items-center justify-between gap-3',
              row.needsAttention ? 'rounded-sm border border-crit/35 bg-crit-tint/40 p-2 -m-1' : '',
            )}
          >
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="type-table truncate font-semibold text-fg">{row.node.name}</span>
                <StatusBadge
                  variant={row.coreType === 'haproxy' ? 'haproxy' : 'xray'}
                  label={row.coreDisplayName}
                  size="sm"
                />
                {renderSyncBadge(row)}
              </div>
              <span translate="no" className="type-mono-sm truncate text-fg-muted">
                {row.configMode} · {renderRoleText(row)}
              </span>
            </div>

            <Link
              to={`/nodes/${row.node.id}?tab=config`}
              className="inline-flex min-h-11 shrink-0 items-center justify-center rounded-full border border-btn-secondary-border bg-btn-secondary-bg px-3.5 text-[0.75rem] font-medium text-btn-secondary-text hover:border-line-control-hover hover:bg-elevated-hover"
            >
              {t('cores.openConfig')}
            </Link>
          </div>
        )}
        emptyState={<EmptyState icon={<NavNodes size={20} />} title={t('cores.noNodes')} />}
      />
    </section>
  );
}
