import { Link, useNavigate } from '@tanstack/react-router';
import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  DropdownMenu,
  EmptyState,
  LiveDot,
  MoreVertical,
  NavNodes,
  Plus,
  Refresh,
  Select,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, LiveDotTone } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { NodeCoreFilter, NodeEnabledFilter } from '../hooks/useNodesInventory';
import { getNodeHealthDisplay, nodeNeedsAttention } from '../model/nodeValidation';
import { NodeTransportBadges } from './NodeTransportBadges';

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
  const navigate = useNavigate();

  const resolveHealthLabel = (node: NodeDTO) => {
    const health = getNodeHealthDisplay(node);
    const labelMap = {
      disabled: t('nodes.health.disabled'),
      pendingFirstPoll: t('nodes.health.pendingFirstPoll'),
      unreachable: t('nodes.health.unreachable'),
      degraded: t('nodes.health.degraded'),
      up: t('nodes.health.up'),
    } as const;
    return { tone: health.tone, label: labelMap[health.status], status: health.status };
  };

  const resolveHealthDot = (
    status: 'disabled' | 'pendingFirstPoll' | 'unreachable' | 'degraded' | 'up',
  ): {
    tone: LiveDotTone;
    live: boolean;
  } => {
    switch (status) {
      case 'up':
        return { tone: 'ok', live: true };
      case 'degraded':
        return { tone: 'warn', live: true };
      case 'pendingFirstPoll':
        return { tone: 'info', live: true };
      case 'unreachable':
        return { tone: 'crit', live: false };
      case 'disabled':
        return { tone: 'muted', live: false };
    }
  };

  const columns: DataTableColumn<NodeDTO>[] = [
    {
      key: 'name',
      header: t('nodes.colNode'),
      stickyFirst: true,
      renderCell: (node) => {
        const health = resolveHealthLabel(node);
        return (
          <div className="flex min-w-0 flex-col gap-1">
            <TwoLineEntityCell
              title={node.name}
              subtitle={node.public_domain || node.public_ipv4 || node.agent_addr}
              leadingDot={resolveHealthDot(health.status)}
              to={`/nodes/${node.id}`}
            />
            {nodeNeedsAttention(node) ? (
              <span className="type-mono-sm max-w-[240px] truncate rounded-sm border border-crit/30 bg-crit-tint px-1.5 py-0.5 text-crit">
                {node.last_error}
              </span>
            ) : null}
          </div>
        );
      },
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
      key: 'transport',
      header: t('nodes.colMode'),
      renderCell: (node) => <NodeTransportBadges node={node} />,
    },
    {
      key: 'actions',
      header: t('nodes.colActions'),
      align: 'right',
      stickyLast: true,
      renderCell: (node) => {
        const isBusy = pendingActionNodeId === node.id;
        return (
          <div
            className="inline-flex flex-nowrap items-center justify-end gap-1.5"
            onClick={(event) => event.stopPropagation()}
          >
            <Button
              variant="secondary"
              size="sm"
              className="whitespace-nowrap"
              leftIcon={<Refresh size={12} />}
              disabled={!node.enabled || isBusy}
              onClick={() => onSync(node.id)}
            >
              {t('nodes.sync')}
            </Button>
            <DropdownMenu
              trigger={
                <Button
                  variant="icon-only"
                  size="sm"
                  aria-label={t('nodes.rowMoreActionsAria', { name: node.name })}
                >
                  <MoreVertical size={14} />
                </Button>
              }
              items={[
                {
                  id: `node-restart-${node.id}`,
                  label: t('nodes.restart'),
                  disabled: !node.enabled || isBusy,
                  onSelect: () => onRestart(node),
                },
                {
                  id: `node-toggle-${node.id}`,
                  label: node.enabled ? t('nodes.disable') : t('nodes.enable'),
                  disabled: isBusy,
                  onSelect: () => onToggleEnabled(node, !node.enabled),
                },
                {
                  id: `node-delete-${node.id}`,
                  label: t('nodes.delete'),
                  tone: 'danger',
                  separatorBefore: true,
                  onSelect: () => onDelete(node),
                },
              ]}
            />
          </div>
        );
      },
    },
  ];

  const statusPills: ReadonlyArray<{ id: NodeEnabledFilter; label: string }> = [
    { id: 'all', label: t('nodes.filterAll', { count: counts.total }) },
    { id: 'up', label: t('nodes.filterUp', { count: counts.online }) },
    { id: 'attention', label: t('nodes.filterAttention', { count: counts.attention }) },
    { id: 'disabled', label: t('nodes.filterDisabled', { count: counts.disabled }) },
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
      onRowClick={(node) => void navigate({ to: '/nodes/$id', params: { id: String(node.id) } })}
      renderMobileCard={(node) => {
        const health = resolveHealthLabel(node);
        const dotSpec = resolveHealthDot(health.status);
        const hasError = nodeNeedsAttention(node);
        return (
          <div
            data-testid={`mobile-node-card-${node.id}`}
            className={cn(
              'flex min-h-11 flex-col justify-center gap-2.5',
              hasError ? '-m-1 rounded-sm border border-crit/35 bg-crit-tint/40 p-2.5' : '',
            )}
          >
            <div className="flex min-w-0 flex-col gap-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <LiveDot tone={dotSpec.tone} live={dotSpec.live} size="sm" />
                <Link
                  to="/nodes/$id"
                  params={{ id: String(node.id) }}
                  className="type-table truncate font-semibold text-fg hover:text-accent-signal hover:underline"
                >
                  {node.name}
                </Link>
                <StatusBadge variant={node.core_type === 'haproxy' ? 'haproxy' : 'xray'} size="sm" />
                <StatusBadge tone={health.tone} label={health.label} size="sm" />
              </div>
              <span translate="no" className="type-mono-sm truncate text-fg-muted">
                {node.public_ipv4 || node.agent_addr}
                {node.wg_ip ? ` · wg0 ${node.wg_ip}` : ''}
              </span>
              <NodeTransportBadges node={node} />
            </div>

            {hasError ? (
              <div
                role="status"
                className="type-mono-sm rounded-sm border border-crit/35 bg-crit-tint px-2.5 py-1.5 break-words text-crit"
              >
                {node.last_error}
              </div>
            ) : null}
          </div>
        );
      }}
      toolbar={
        <div className="flex w-full flex-col gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
          <TextInput
            aria-label={t('nodes.searchAriaLabel')}
            placeholder={t('nodes.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="w-full sm:w-56"
          />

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
                    : pill.id === 'attention' && counts.attention > 0
                      ? 'text-crit hover:text-fg'
                      : 'text-fg-secondary hover:text-fg',
                )}
              >
                {pill.label}
              </button>
            ))}
          </div>

          <Select
            ariaLabel={t('nodes.filterCoreGroup')}
            size="sm"
            value={coreFilter}
            onValueChange={(next) => onCoreFilterChange(next as NodeCoreFilter)}
            options={[
              { value: 'all', label: t('nodes.filterCoreAll') },
              { value: 'xray', label: t('nodes.filterCoreXray') },
              { value: 'haproxy', label: t('nodes.filterCoreHaproxy') },
            ]}
            className="w-full sm:w-36"
          />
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
