import { Link } from 'react-router-dom';
import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import {
  ArrowUpRight,
  Button,
  DataTable,
  EmptyState,
  NavNodes,
  Plus,
  Refresh,
  SegmentedControl,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { NodeCoreFilter, NodeEnabledFilter } from '../hooks/useNodesInventory';
import { getNodeHealthDisplay, nodeNeedsAttention } from '../model/nodeValidation';

export interface NodesTableProps {
  nodes: NodeDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  counts: {
    total: number;
    online: number;
    enabled: number;
    disabled: number;
    attention: number;
  };
  filter: NodeEnabledFilter;
  onFilterChange: (next: NodeEnabledFilter) => void;
  coreFilter: NodeCoreFilter;
  onCoreFilterChange: (next: NodeCoreFilter) => void;
  filtersOpen: boolean;
  onToggleFilters: () => void;
  activeFilterCount: number;
  search: string;
  onSearchChange: (next: string) => void;
  isFiltered: boolean;
  onClearFilters: () => void;
  onAddNode: () => void;
  pendingActionNodeId: number | null;
  onSync: (nodeId: number) => void;
  onRestart: (node: NodeDTO) => void;
  onToggleEnabled: (node: NodeDTO, nextEnabled: boolean) => void;
  onDelete: (node: NodeDTO) => void;
}

export function NodesTable({
  nodes,
  loading,
  error,
  onRetry,
  counts,
  filter,
  onFilterChange,
  coreFilter,
  onCoreFilterChange,
  filtersOpen,
  onToggleFilters,
  activeFilterCount,
  search,
  onSearchChange,
  isFiltered,
  onClearFilters,
  onAddNode,
  pendingActionNodeId,
  onSync,
  onRestart,
  onToggleEnabled,
  onDelete,
}: NodesTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const resolveHealthLabel = (node: NodeDTO) => {
    const health = getNodeHealthDisplay(node);
    const labelMap = {
      disabled: t('nodes.health.disabled'),
      pendingFirstPoll: t('nodes.health.pendingFirstPoll'),
      unreachable: t('nodes.health.unreachable'),
      degraded: t('nodes.health.degraded'),
      up: t('nodes.health.up'),
    } as const;
    return { tone: health.tone, label: labelMap[health.status] };
  };

  const columns: DataTableColumn<NodeDTO>[] = [
    {
      key: 'name',
      header: t('nodes.colNode'),
      stickyFirst: true,
      renderCell: (node) => (
        <div className="flex min-w-0 flex-col gap-1">
          <TwoLineEntityCell
            title={node.name}
            subtitle={node.public_domain || node.public_ipv4 || node.agent_addr}
            to={`/nodes/${node.id}`}
          />
          {nodeNeedsAttention(node) ? (
            <span className="type-mono-sm max-w-[240px] truncate rounded-sm border border-crit/30 bg-crit-tint px-1.5 py-0.5 text-crit">
              {node.last_error}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'core',
      header: t('nodes.colCore'),
      renderCell: (node) => (
        <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} size="sm" />
      ),
    },
    {
      key: 'endpoints',
      header: t('nodes.colEndpoints'),
      renderCell: (node) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-fg">
            {node.public_ipv4 || '—'}
          </span>
          <span translate="no" className="type-mono-sm text-fg-muted">
            mTLS {node.agent_addr}
          </span>
        </div>
      ),
    },
    {
      key: 'health',
      header: t('nodes.colHealth'),
      renderCell: (node) => {
        const health = resolveHealthLabel(node);
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge tone={health.tone} label={health.label} size="sm" />
            {node.last_seen_at ? (
              <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(node.last_seen_at)}</span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'mode',
      header: t('nodes.colMode'),
      renderCell: (node) => (
        <div className="flex flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-fg">
            {node.config_mode ?? 'managed'}
          </span>
          <span translate="no" className="type-mono-sm text-fg-muted">
            {node.core_type === 'haproxy' ? 'passthrough' : node.client_transport}
          </span>
        </div>
      ),
    },
    {
      key: 'actions',
      header: t('nodes.colActions'),
      align: 'right',
      stickyLast: true,
      renderCell: (node) => {
        const isBusy = pendingActionNodeId === node.id;
        return (
          <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
            <Button
              variant="secondary"
              size="sm"
              leftIcon={<Refresh size={12} />}
              disabled={!node.enabled || isBusy}
              onClick={() => onSync(node.id)}
            >
              {t('nodes.sync')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={!node.enabled || isBusy}
              onClick={() => onRestart(node)}
            >
              {t('nodes.restart')}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={isBusy}
              onClick={() => onToggleEnabled(node, !node.enabled)}
            >
              {node.enabled ? t('nodes.disable') : t('nodes.enable')}
            </Button>
            <Button variant="danger-outline" size="sm" onClick={() => onDelete(node)}>
              {t('nodes.delete')}
            </Button>
          </div>
        );
      },
    },
  ];

  const statusPills = [
    { id: 'all' as const, label: t('nodes.filterAll', { count: counts.total }) },
    { id: 'enabled' as const, label: t('nodes.filterEnabled', { count: counts.enabled }) },
    { id: 'disabled' as const, label: t('nodes.filterDisabled', { count: counts.disabled }) },
    ...(counts.attention > 0
      ? [{ id: 'attention' as const, label: t('nodes.filterAttention', { count: counts.attention }) }]
      : []),
  ];

  return (
    <DataTable
      title={t('nodes.tableTitle')}
      columns={columns}
      rows={nodes}
      getRowKey={(n) => n.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      renderMobileCard={(node) => {
        const health = resolveHealthLabel(node);
        const hasError = nodeNeedsAttention(node);
        const transportSummary =
          node.core_type === 'haproxy' ? 'passthrough' : node.client_transport || 'xhttp';
        return (
          <div
            data-testid={`mobile-node-card-${node.id}`}
            className={cn(
              'flex flex-col gap-2.5',
              hasError ? 'rounded-sm border border-crit/35 bg-crit-tint/40 p-2.5 -m-1' : '',
            )}
          >
            <div className="flex items-center justify-between gap-3">
              <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="type-table truncate font-semibold text-fg">{node.name}</span>
                  <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} size="sm" />
                  <StatusBadge tone={health.tone} label={health.label} size="sm" />
                </div>
                <span translate="no" className="type-mono-sm truncate text-fg-muted">
                  {node.public_ipv4 || node.agent_addr}
                  {node.wg_ip ? ` · wg0 ${node.wg_ip}` : ` · ${transportSummary}`}
                </span>
              </div>

              <Link
                to={`/nodes/${node.id}`}
                aria-label={t('nodes.openNodeDetail', { name: node.name })}
                className="inline-flex size-11 shrink-0 items-center justify-center rounded-full border border-line-rim bg-surface text-fg transition-[background-color,border-color] duration-150 hover:border-focus-ring hover:bg-elevated-hover"
              >
                <ArrowUpRight size={16} />
              </Link>
            </div>

            {hasError ? (
              <div
                role="status"
                className="type-mono-sm rounded-sm border border-crit/35 bg-crit-tint px-2.5 py-1.5 text-crit break-words"
              >
                {node.last_error}
              </div>
            ) : null}
          </div>
        );
      }}
      toolbar={
        <div className="flex w-full flex-col gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <div
              role="group"
              aria-label={t('nodes.filterStatusGroup')}
              className="inline-flex flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-input p-1"
            >
              {statusPills.map((pill) => (
                <button
                  key={pill.id}
                  type="button"
                  aria-pressed={filter === pill.id}
                  onClick={() => onFilterChange(pill.id)}
                  className={cn(
                    'waygate-touch-target h-8 rounded-full px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color] duration-150',
                    filter === pill.id
                      ? 'waygate-pill-active border border-accent-signal/35 text-fg'
                      : pill.id === 'attention'
                        ? 'text-crit hover:text-fg'
                        : 'text-fg-secondary hover:text-fg',
                  )}
                >
                  {pill.label}
                </button>
              ))}
            </div>

            <Button variant="secondary" size="sm" aria-expanded={filtersOpen} onClick={onToggleFilters}>
              {activeFilterCount > 0
                ? `${t('nodes.filtersButton')} (${activeFilterCount})`
                : t('nodes.filtersButton')}
            </Button>
          </div>

          <TextInput
            aria-label={t('nodes.searchAriaLabel')}
            placeholder={t('nodes.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="w-full sm:w-56"
          />

          {filtersOpen ? (
            <div className="flex w-full flex-wrap items-center gap-2 border-t border-line-divider pt-2">
              <SegmentedControl
                aria-label={t('nodes.filterCoreGroup')}
                value={coreFilter}
                onValueChange={onCoreFilterChange}
                options={[
                  { value: 'all', label: t('nodes.filterCoreAll') },
                  { value: 'xray', label: t('nodes.filterCoreXray') },
                  { value: 'haproxy', label: t('nodes.filterCoreHaproxy') },
                ]}
              />
            </div>
          ) : null}
        </div>
      }
      emptyState={
        <EmptyState
          icon={<NavNodes size={20} />}
          title={t('nodes.emptyTitle')}
          description={t('nodes.emptyDescription')}
          primaryAction={{
            label: t('nodes.addNode'),
            leftIcon: <Plus size={16} />,
            onClick: onAddNode,
          }}
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<NavNodes size={20} />}
          title={t('nodes.filteredEmptyTitle')}
          description={t('nodes.filteredEmptyDescription')}
          secondaryAction={{
            label: t('nodes.clearFilters'),
            onClick: onClearFilters,
          }}
        />
      }
    />
  );
}
