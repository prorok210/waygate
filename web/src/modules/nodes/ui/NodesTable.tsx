import type { ReactNode } from 'react';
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
  PillLabel,
  Plus,
  Refresh,
  Select,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import type { DataTableColumn, LiveDotTone } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { NodeCoreFilter, NodeEnabledFilter } from '../hooks/useNodesInventory';
import {
  type NodeAgentStatus,
  getNodeAgentStatus,
  getNodeAttentionMessage,
  isNodeCoreConfigured,
  isReverseTunnelNode,
  nodeNeedsAttention,
} from '../model/nodeValidation';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';
import { NodeEndpointsCell } from './NodeEndpointsCell';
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
  onMakeMirror?: (node: NodeDTO) => void;
  renderMirrorBadge?: (node: NodeDTO) => ReactNode;
  renderIpBadges?: (node: NodeDTO) => ReactNode;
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
  onMakeMirror,
  renderMirrorBadge,
  renderIpBadges,
}: NodesTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const navigate = useNavigate();

  const resolveAgentDisplay = (node: NodeDTO) => {
    const agent = getNodeAgentStatus(node);
    const labelMap: Record<NodeAgentStatus, string> = {
      disabled: t('nodes.agentStatus.disabled'),
      pending: t('nodes.agentStatus.pending'),
      offline: t('nodes.agentStatus.offline'),
      online: t('nodes.agentStatus.online'),
    };
    return { tone: agent.tone, label: labelMap[agent.status], status: agent.status };
  };

  const resolveAgentDot = (status: NodeAgentStatus): { tone: LiveDotTone; live: boolean } => {
    switch (status) {
      case 'online':
        return { tone: 'ok', live: true };
      case 'pending':
        return { tone: 'info', live: true };
      case 'offline':
        return { tone: 'crit', live: false };
      case 'disabled':
        return { tone: 'muted', live: false };
    }
  };

  const resolveAgentTextClass = (status: NodeAgentStatus): string => {
    switch (status) {
      case 'online':
        return 'text-ok';
      case 'pending':
        return 'text-info';
      case 'offline':
        return 'text-crit';
      case 'disabled':
        return 'text-fg-secondary';
    }
  };

  const columns: DataTableColumn<NodeDTO>[] = [
    {
      key: 'name',
      header: t('nodes.colNode'),
      stickyFirst: true,
      renderCell: (node) => {
        const agent = resolveAgentDisplay(node);
        const dotSpec = resolveAgentDot(agent.status);
        const attentionMessage = getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'));
        const mirrorBadge = renderMirrorBadge?.(node);
        const ipBadges = renderIpBadges?.(node);
        return (
          <div className="flex min-w-0 flex-col items-start gap-1">
            <div className="flex min-h-5 max-w-[195px] min-w-0 items-center gap-2 xl:max-w-[210px]">
              <LiveDot tone={dotSpec.tone} live={dotSpec.live} size="sm" />
              <Link
                to="/nodes/$id"
                params={{ id: String(node.id) }}
                translate="no"
                title={node.name}
                className="type-table truncate font-medium text-fg hover:text-accent-signal hover:underline"
              >
                {node.name}
              </Link>
            </div>
            {mirrorBadge || ipBadges ? (
              <div className="flex flex-wrap items-center gap-1" onClick={(event) => event.stopPropagation()}>
                {mirrorBadge}
                {ipBadges}
              </div>
            ) : null}
            {nodeNeedsAttention(node) ? (
              <span
                translate="no"
                title={attentionMessage}
                className="type-mono-sm max-w-[195px] truncate rounded-sm bg-crit-tint px-1.5 py-0.5 text-crit xl:max-w-[210px]"
              >
                {attentionMessage}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'core',
      header: t('nodes.colCore'),
      renderCell: (node) => <NodeCoreStatusCell node={node} layout="cell" />,
    },
    {
      key: 'endpoints',
      header: t('nodes.colEndpoints'),
      renderCell: (node) => <NodeEndpointsCell node={node} variant="table" />,
    },
    {
      key: 'health',
      header: t('nodes.colHealth'),
      renderCell: (node) => {
        const agent = resolveAgentDisplay(node);
        const dotSpec = resolveAgentDot(agent.status);
        return (
          <div className="flex flex-col items-start gap-1">
            <span
              className={cn(
                'inline-flex min-h-5 items-center gap-1.5 text-[0.8125rem] leading-tight font-medium whitespace-nowrap',
                resolveAgentTextClass(agent.status),
              )}
            >
              <LiveDot tone={dotSpec.tone} live={dotSpec.live} size="sm" />
              <span>{agent.label}</span>
            </span>
            {node.last_seen_at ? (
              <span className="type-mono-sm inline-flex min-h-4 items-center whitespace-nowrap text-fg-muted">
                {formatUtcTimestamp(node.last_seen_at)}
              </span>
            ) : agent.status === 'pending' ? (
              <span className="type-meta inline-flex min-h-4 items-center whitespace-nowrap text-fg-muted">
                {t('nodes.health.pendingFirstPoll')}
              </span>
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
        const coreConfigured = isNodeCoreConfigured(node);
        const coreActionTitle = !coreConfigured ? t('nodes.coreNotConfiguredActionHint') : undefined;
        return (
          <div
            data-testid={`node-actions-${node.id}`}
            className="flex w-full flex-nowrap items-center justify-end gap-1"
            onClick={(event) => event.stopPropagation()}
          >
            <Button
              variant="ghost"
              size="sm"
              className="whitespace-nowrap"
              leftIcon={<Refresh size={13} />}
              disabled={!node.enabled || !coreConfigured || isBusy}
              title={coreActionTitle}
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
                  disabled: !node.enabled || !coreConfigured || isBusy,
                  onSelect: () => onRestart(node),
                },
                {
                  id: `node-change-ip-${node.id}`,
                  label: t('nodes.changeIpAction'),
                  onSelect: () =>
                    void navigate({
                      to: `/nodes/${node.id}`,
                      search: { tab: 'ip', action: 'change-ip' },
                    }),
                },
                {
                  id: `node-toggle-${node.id}`,
                  label: node.enabled ? t('nodes.disable') : t('nodes.enable'),
                  disabled: isBusy,
                  onSelect: () => onToggleEnabled(node, !node.enabled),
                },
                ...(isReverseTunnelNode(node) && onMakeMirror
                  ? [
                      {
                        id: `node-make-mirror-${node.id}`,
                        label: t('nodes.makeSubscriptionMirror'),
                        disabled: !node.enabled || isBusy,
                        onSelect: () => onMakeMirror(node),
                      },
                    ]
                  : []),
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
        const agent = resolveAgentDisplay(node);
        const dotSpec = resolveAgentDot(agent.status);
        const hasError = nodeNeedsAttention(node);
        const mirrorBadge = renderMirrorBadge?.(node);
        const ipBadges = renderIpBadges?.(node);
        return (
          <div
            data-testid={`mobile-node-card-${node.id}`}
            className={cn(
              'flex min-h-11 flex-col justify-center gap-2.5',
              hasError ? '-m-1 rounded-md bg-crit-tint/40 p-2.5' : '',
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
                <NodeCoreStatusCell node={node} layout="inline" />
                <StatusBadge tone={agent.tone} label={agent.label} size="sm" />
              </div>
              <NodeEndpointsCell node={node} variant="mobile" />
              <NodeTransportBadges node={node} />
              {mirrorBadge || ipBadges ? (
                <div className="flex flex-wrap items-center gap-1.5">
                  {mirrorBadge}
                  {ipBadges}
                </div>
              ) : null}
            </div>

            {hasError ? (
              <div
                role="status"
                className="type-mono-sm rounded-sm bg-crit-tint px-2.5 py-1.5 break-words text-crit"
              >
                {getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'))}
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
            className="inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
          >
            {statusPills.map((pill) => (
              <button
                key={pill.id}
                type="button"
                aria-pressed={filter === pill.id}
                onClick={() => onFilterChange(pill.id)}
                className={cn(
                  'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150',
                  filter === pill.id
                    ? 'waygate-pill-active border-accent-signal/35 text-fg'
                    : pill.id === 'attention' && counts.attention > 0
                      ? 'border-transparent text-crit hover:text-fg'
                      : 'border-transparent text-fg-secondary hover:text-fg',
                )}
              >
                <PillLabel>{pill.label}</PillLabel>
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
              { value: 'none', label: t('nodes.filterCoreNone') },
              { value: 'xray', label: t('nodes.filterCoreXray') },
              { value: 'haproxy', label: t('nodes.filterCoreHaproxy') },
            ]}
            className="w-full sm:w-40"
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
