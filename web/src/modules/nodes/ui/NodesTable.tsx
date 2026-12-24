import type { ReactNode } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  DataTable,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Mirror,
  MoreHorizontal,
  NavNodes,
  PauseIcon,
  PillLabel,
  PlayIcon,
  Plus,
  Refresh,
  Rollback,
  Select,
  StatusBadge,
  TextInput,
  Trash,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { NodeCoreFilter, NodeEnabledFilter } from '../hooks/useNodesInventory';
import {
  getNodeAttentionMessage,
  isNodeCoreConfigured,
  isReverseTunnelNode,
  nodeNeedsAttention,
} from '../model/nodeValidation';
import { NodeAgentStatusCell } from './NodeAgentStatusCell';
import { NodeCoreStatusCell } from './NodeCoreStatusCell';
import { NodeEndpointsCell } from './NodeEndpointsCell';
import { type NodeErrorEntry, NodeErrorPopover } from './NodeErrorPopover';
import { NodeMobileCard } from './NodeMobileCard';
import { NodeTransportBadges } from './NodeTransportBadges';

export interface NodesTableProps {
  nodes: Schemas['NodeDTO'][];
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
  onRestart: (node: Schemas['NodeDTO']) => void;
  onToggleEnabled: (node: Schemas['NodeDTO'], nextEnabled: boolean) => void;
  onDelete: (node: Schemas['NodeDTO']) => void;
  onMakeMirror?: (node: Schemas['NodeDTO']) => void;
  renderPendingBadge?: (node: Schemas['NodeDTO']) => ReactNode;
  renderMirrorBadge?: (node: Schemas['NodeDTO']) => ReactNode;
  renderIpBadges?: (node: Schemas['NodeDTO']) => ReactNode;
  getExtraErrors?: (node: Schemas['NodeDTO']) => readonly NodeErrorEntry[];
  canMutate?: boolean;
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
  renderPendingBadge,
  renderMirrorBadge,
  renderIpBadges,
  getExtraErrors,
  canMutate = true,
}: NodesTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const navigate = useNavigate();

  const columns: DataTableColumn<Schemas['NodeDTO']>[] = [
    {
      key: 'name',
      header: t('nodes.colNode'),
      sortable: true,
      sortAccessor: (node) => node.name,
      stickyFirst: true,
      className: 'w-[17%] pr-1.5 first:pl-3 xl:pr-2 xl:first:pl-5',
      renderCell: (node) => {
        const attentionMessage = getNodeAttentionMessage(node, t('nodes.tunnel.disconnected'));
        const pendingBadge = renderPendingBadge?.(node);
        const mirrorBadge = renderMirrorBadge?.(node);
        const ipBadges = renderIpBadges?.(node);
        const errorEntries: NodeErrorEntry[] = [
          ...(nodeNeedsAttention(node)
            ? [
                {
                  id: 'agent',
                  title: t('nodes.nodeErrorPopoverTitle'),
                  message: attentionMessage,
                },
              ]
            : []),
          ...(getExtraErrors?.(node) ?? []),
        ];
        return (
          <div className="flex min-w-0 flex-col items-start gap-1">
            <div className="flex min-h-5 flex-wrap items-center gap-1.5">
              <Link
                to="/nodes/$id"
                params={{ id: String(node.id) }}
                translate="no"
                title={node.name}
                className="type-table max-w-[115px] truncate font-medium text-fg hover:text-accent-signal hover:underline xl:max-w-[165px]"
              >
                {node.name}
              </Link>
              {errorEntries.length > 0 ? <NodeErrorPopover nodeId={node.id} entries={errorEntries} /> : null}
              {!node.enabled ? (
                <span
                  data-testid={`node-decommissioned-${node.id}`}
                  title={t('nodes.decommissionedHint')}
                  className="inline-flex"
                  onClick={(event) => event.stopPropagation()}
                >
                  <StatusBadge variant="disabled" label={t('nodes.decommissionedBadge')} size="sm" />
                </span>
              ) : null}
            </div>
            {pendingBadge || mirrorBadge || ipBadges ? (
              <div className="flex flex-wrap items-center gap-1" onClick={(event) => event.stopPropagation()}>
                {pendingBadge}
                {mirrorBadge}
                {ipBadges}
              </div>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'core',
      header: t('nodes.colCore'),
      sortable: true,
      sortAccessor: (node) => node.core_type,
      className: 'w-[16%] px-1.5 xl:px-2',
      renderCell: (node) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <NodeCoreStatusCell node={node} layout="cell" />
          {!isNodeCoreConfigured(node) && canMutate ? (
            <Link
              to="/nodes/$id"
              params={{ id: String(node.id) }}
              search={{ tab: 'core' }}
              data-testid={`node-configure-core-${node.id}`}
              onClick={(event) => event.stopPropagation()}
              className="type-meta font-medium whitespace-nowrap text-accent-signal hover:underline"
            >
              {t('nodes.overview.configureCoreCta')} →
            </Link>
          ) : null}
        </div>
      ),
    },
    {
      key: 'endpoints',
      header: t('nodes.colEndpoints'),
      className: 'w-[21%] px-1.5 xl:px-2',
      renderCell: (node) => <NodeEndpointsCell node={node} variant="table" />,
    },
    {
      key: 'health',
      header: t('nodes.colHealth'),
      className: 'w-[23%] px-1.5 xl:px-2',
      renderCell: (node) => <NodeAgentStatusCell node={node} />,
    },
    {
      key: 'transport',
      header: t('nodes.colMode'),
      className: 'w-[16%] px-1.5 xl:px-2',
      renderCell: (node) => <NodeTransportBadges node={node} compact />,
    },
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('nodes.colActions'),
            align: 'right' as const,
            stickyLast: true,
            className: 'w-[76px] whitespace-nowrap pl-1 last:pr-2.5 xl:pl-1.5 xl:last:pr-3',
            renderCell: (node: Schemas['NodeDTO']) => {
              const isBusy = pendingActionNodeId === node.id;
              const coreConfigured = isNodeCoreConfigured(node);
              const reverse = isReverseTunnelNode(node);
              const coreActionTitle = !coreConfigured
                ? t('nodes.coreNotConfiguredActionHint')
                : !node.enabled
                  ? t('nodes.decommissionedHint')
                  : undefined;
              const mirrorDisabled = !reverse || !node.enabled || isBusy || !onMakeMirror;
              const mirrorTitle = !reverse
                ? t('nodes.mirrorRequiresReverseHint')
                : !node.enabled
                  ? t('nodes.mirrorRequiresEnabledHint')
                  : t('nodes.makeSubscriptionMirror');
              const toggleLabel = node.enabled ? t('nodes.disable') : t('nodes.enable');
              const moreActionsLabel = `${t('common.moreActions')} ${node.name}`;
              return (
                <div
                  data-testid={`node-actions-${node.id}`}
                  className="flex w-full flex-nowrap items-center justify-end gap-1"
                  onClick={(event) => event.stopPropagation()}
                >
                  <span title={coreActionTitle ?? t('nodes.sync')} className="inline-flex">
                    <Button
                      variant="icon-only"
                      size="sm"
                      className="size-9 p-0 md:h-7 md:w-7"
                      aria-label={t('nodes.sync')}
                      disabled={!node.enabled || !coreConfigured || isBusy}
                      onClick={() => onSync(node.id)}
                    >
                      <Refresh size={14} />
                    </Button>
                  </span>
                  <DropdownMenu
                    align="end"
                    trigger={
                      <Button
                        variant="icon-only"
                        size="sm"
                        className="size-9 p-0 md:h-7 md:w-7"
                        aria-label={moreActionsLabel}
                        title={t('common.moreActions')}
                        data-testid={`node-actions-menu-${node.id}`}
                      >
                        <MoreHorizontal size={14} />
                      </Button>
                    }
                  >
                    <DropdownMenuItem
                      value="restart"
                      icon={<Rollback size={14} />}
                      disabled={!node.enabled || !coreConfigured || isBusy}
                      title={coreActionTitle ?? t('nodes.restart')}
                      data-testid={`node-action-restart-${node.id}`}
                      onSelect={() => onRestart(node)}
                    >
                      {t('nodes.restart')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      value="toggle"
                      icon={node.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                      disabled={isBusy}
                      data-testid={`node-action-toggle-${node.id}`}
                      onSelect={() => onToggleEnabled(node, !node.enabled)}
                    >
                      {toggleLabel}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      value="mirror"
                      icon={<Mirror size={14} />}
                      disabled={mirrorDisabled}
                      title={mirrorTitle}
                      data-testid={`node-action-mirror-${node.id}`}
                      onSelect={() => onMakeMirror?.(node)}
                    >
                      {t('nodes.makeSubscriptionMirror')}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      value="delete"
                      tone="danger"
                      icon={<Trash size={14} />}
                      disabled={isBusy}
                      data-testid={`node-action-delete-${node.id}`}
                      onSelect={() => onDelete(node)}
                    >
                      {t('nodes.delete')}
                    </DropdownMenuItem>
                  </DropdownMenu>
                </div>
              );
            },
          },
        ]
      : []),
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
      tableClassName="min-w-[920px] table-fixed"
      mobileSkeletonHeight={200}
      mobileSkeletonCount={4}
      getRowKey={(n) => n.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      onRowClick={(node) => void navigate({ to: '/nodes/$id', params: { id: String(node.id) } })}
      renderMobileCard={(node) => (
        <NodeMobileCard
          node={node}
          pendingBadge={renderPendingBadge?.(node)}
          mirrorBadge={renderMirrorBadge?.(node)}
          ipBadges={renderIpBadges?.(node)}
          extraErrors={getExtraErrors?.(node)}
          canMutate={canMutate}
          isBusy={pendingActionNodeId === node.id}
          onSync={onSync}
          onRestart={onRestart}
          onToggleEnabled={onToggleEnabled}
          onMakeMirror={onMakeMirror}
          onDelete={onDelete}
        />
      )}
      toolbar={
        <div className="flex w-full flex-col gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
          <TextInput
            aria-label={t('nodes.searchAriaLabel')}
            placeholder={t('nodes.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="w-full sm:w-52"
          />

          <div
            role="group"
            aria-label={t('nodes.filterStatusGroup')}
            className="inline-flex max-w-full flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
          >
            {statusPills.map((pill) => (
              <button
                key={pill.id}
                type="button"
                aria-pressed={filter === pill.id}
                onClick={() => onFilterChange(pill.id)}
                className={cn(
                  'waygate-touch-target waygate-pill inline-flex h-9 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 md:h-7',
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
              { value: 'singbox', label: t('nodes.filterCoreSingbox') },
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
          primaryAction={
            canMutate
              ? {
                  label: t('nodes.addNode'),
                  leftIcon: <Plus size={16} />,
                  onClick: onAddNode,
                }
              : undefined
          }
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
