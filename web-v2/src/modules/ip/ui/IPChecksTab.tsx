import type { IPCheckDTO, NodeDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  Probe,
  Select,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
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
  search: string;
  checkLimit: CheckLimit;
  onNodeFilterChange: (nextNodeId: string) => void;
  onOkFilterChange: (next: CheckOkFilter) => void;
  onSearchChange: (next: string) => void;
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
  search,
  checkLimit,
  onNodeFilterChange,
  onOkFilterChange,
  onSearchChange,
  onLimitChange,
  onRunChecks,
  onClearFilters,
}: IPChecksTabProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const isFiltered = Boolean(nodeIdFilter) || checkOkFilter !== 'all' || search.trim() !== '';

  const nodeOptions: SelectOption[] = [
    { value: '', label: t('ip.checks.filterNodeAll') },
    ...nodes.map((n) => ({ value: String(n.id), label: n.name })),
  ];
  const okOptions: SelectOption[] = [
    { value: 'all', label: t('ip.checks.filterOkAll') },
    { value: 'ok', label: t('ip.checks.statusReachable') },
    { value: 'failed', label: t('ip.checks.statusFailed') },
  ];
  const limitOptions: SelectOption[] = CHECK_LIMIT_OPTIONS.map((cap) => ({
    value: String(cap),
    label: t('ip.checks.filterLimitOption', { cap }),
  }));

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
      isFiltered={isFiltered}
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
          <TextInput
            aria-label={t('ip.checks.searchLabel')}
            placeholder={t('ip.checks.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-52"
          />

          <Select
            id="checks-node-filter"
            size="sm"
            aria-label={t('ip.checks.filterNodeLabel')}
            value={nodeIdFilter ? String(nodeIdFilter) : ''}
            options={nodeOptions}
            onValueChange={onNodeFilterChange}
            className="w-full sm:w-auto sm:min-w-[140px]"
          />

          <Select
            id="checks-ok-filter"
            size="sm"
            aria-label={t('ip.checks.filterOkLabel')}
            value={checkOkFilter}
            options={okOptions}
            onValueChange={(next) => onOkFilterChange(next as CheckOkFilter)}
            className="w-full sm:w-auto sm:min-w-[130px]"
          />

          <Select
            id="checks-limit-select"
            size="sm"
            aria-label={t('ip.checks.filterLimitLabel')}
            value={String(checkLimit)}
            options={limitOptions}
            onValueChange={(next) => onLimitChange(Number.parseInt(next, 10) as CheckLimit)}
            className="w-full sm:w-auto sm:min-w-[125px]"
          />

          {isFiltered ? (
            <Button variant="ghost" size="sm" onClick={onClearFilters}>
              {t('common.reset')}
            </Button>
          ) : null}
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
