import type { IPCheckDTO, NodeDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { DataTable, EmptyState, Probe, Select, StatusBadge, TwoLineEntityCell } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { CHECK_LIMIT_OPTIONS } from '../model/ipUtils';
import type { CheckLimit, CheckOkFilter } from '../model/ipUtils';

export interface IPChecksTabProps {
  checks: IPCheckDTO[];
  nodes: readonly NodeDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  nodeIdFilter: number | undefined;
  checkOkFilter: CheckOkFilter;
  checkLimit: CheckLimit;
  onNodeFilterChange: (nextNodeId: string) => void;
  onOkFilterChange: (next: CheckOkFilter) => void;
  onLimitChange: (next: CheckLimit) => void;
  onRunChecks: () => void;
  onClearFilters: () => void;
}

export function IPChecksTab({
  checks,
  nodes,
  loading,
  error,
  onRetry,
  nodeIdFilter,
  checkOkFilter,
  checkLimit,
  onNodeFilterChange,
  onOkFilterChange,
  onLimitChange,
  onRunChecks,
  onClearFilters,
}: IPChecksTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const columns: DataTableColumn<IPCheckDTO>[] = [
    {
      key: 'checked_at',
      header: t('ip.checks.colCheckedAt'),
      renderCell: (c) => <span className="type-mono-sm text-fg">{formatUtcTimestamp(c.checked_at)}</span>,
    },
    {
      key: 'node',
      header: t('ip.checks.colNodeEndpoint'),
      renderCell: (c) => (
        <TwoLineEntityCell
          title={c.node_name || t('ip.checks.nodeFallback', { id: c.node_id })}
          subtitle={`${c.ip}:${c.port}`}
          to={`/nodes/${c.node_id}?tab=ip`}
        />
      ),
    },
    {
      key: 'family',
      header: t('ip.checks.colFamily'),
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm uppercase text-fg-secondary">
          {c.family}
        </span>
      ),
    },
    {
      key: 'ok',
      header: t('ip.checks.colStatus'),
      renderCell: (c) => (
        <StatusBadge
          variant={c.ok ? 'up' : 'failed'}
          label={c.ok ? t('ip.checks.statusReachable') : t('ip.checks.statusFailed')}
          size="sm"
        />
      ),
    },
    {
      key: 'rtt_ms',
      header: t('ip.checks.colRtt'),
      align: 'right',
      renderCell: (c) => <span className="type-mono-sm num text-fg">{c.ok ? `${c.rtt_ms} ms` : '—'}</span>,
    },
    {
      key: 'detail',
      header: t('ip.checks.colDetail'),
      renderCell: (c) => (
        <span translate="no" className="type-mono-sm text-fg-secondary">
          {c.detail || '—'}
        </span>
      ),
    },
  ];

  return (
    <DataTable
      title={t('ip.checks.tableTitle')}
      rows={checks}
      columns={columns}
      getRowKey={(c) => c.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={Boolean(nodeIdFilter) || checkOkFilter !== 'all'}
      renderMobileCard={(c) => (
        <div className="flex flex-col gap-2">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0 flex-1">
              <p translate="no" className="type-table truncate text-fg">
                {c.node_name || t('ip.checks.nodeFallback', { id: c.node_id })}
              </p>
              <p translate="no" className="type-mono-sm truncate text-fg-secondary">
                {c.ip}:{c.port} · {c.family.toUpperCase()}
              </p>
            </div>
            <StatusBadge
              variant={c.ok ? 'up' : 'failed'}
              label={c.ok ? t('ip.checks.statusReachable') : t('ip.checks.statusFailed')}
              size="sm"
            />
          </div>
          <div className="flex items-center justify-between gap-2 text-[0.75rem]">
            <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(c.checked_at)}</span>
            <span className="type-mono-sm num text-fg">{c.ok ? `${c.rtt_ms} ms` : c.detail || '—'}</span>
          </div>
        </div>
      )}
      toolbar={
        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <Select
            id="checks-node-filter"
            aria-label={t('ip.checks.filterNodeLabel')}
            value={nodeIdFilter ? String(nodeIdFilter) : ''}
            onChange={(e) => onNodeFilterChange(e.target.value)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[140px]"
          >
            <option value="">{t('ip.checks.filterNodeAll')}</option>
            {nodes.map((n) => (
              <option key={n.id} value={String(n.id)}>
                {n.name}
              </option>
            ))}
          </Select>

          <Select
            id="checks-ok-filter"
            aria-label={t('ip.checks.filterOkLabel')}
            value={checkOkFilter}
            onChange={(e) => onOkFilterChange(e.target.value as CheckOkFilter)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[130px]"
          >
            <option value="all">{t('ip.checks.filterOkAll')}</option>
            <option value="ok">{t('ip.checks.statusReachable')}</option>
            <option value="failed">{t('ip.checks.statusFailed')}</option>
          </Select>

          <Select
            id="checks-limit-select"
            aria-label={t('ip.checks.filterLimitLabel')}
            value={String(checkLimit)}
            onChange={(e) => onLimitChange(Number.parseInt(e.target.value, 10) as CheckLimit)}
            className="min-h-11 w-full sm:min-h-9 sm:w-auto sm:min-w-[125px]"
          >
            {CHECK_LIMIT_OPTIONS.map((cap) => (
              <option key={cap} value={String(cap)}>
                {t('ip.checks.filterLimitOption', { cap })}
              </option>
            ))}
          </Select>
        </div>
      }
      emptyState={
        <EmptyState
          icon={<Probe size={20} />}
          title={t('ip.checks.emptyTitle')}
          description={t('ip.checks.emptyDesc')}
          primaryAction={{ label: t('ip.runChecks'), onClick: onRunChecks }}
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<Probe size={20} />}
          title={t('ip.checks.filteredEmptyTitle')}
          description={t('ip.checks.filteredEmptyDesc')}
          primaryAction={{ label: t('ip.checks.clearFilters'), onClick: onClearFilters }}
        />
      }
      pagination={{
        mode: 'window-cap',
        showingCount: checks.length,
        cap: checkLimit,
        label: t('ip.checks.paginationLabel'),
      }}
    />
  );
}
