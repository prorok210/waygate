import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  DataTable,
  EmptyState,
  NavChains,
  Pill,
  PillLabel,
  Plus,
  Probe,
  Search,
  StatusBadge,
  TextInput,
  Trash,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { formatChainRouteParts } from '../model/chainProtocols';
import { ChainHopsCell, ChainLastProbeCell, ChainProtocolBadges } from './ChainStatusCells';

export type ChainStatusFilter = 'all' | 'enabled' | 'disabled';

export interface ChainsTableProps {
  chains: Schemas['ChainDTO'][];
  filteredChains: Schemas['ChainDTO'][];
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>;
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>;
  subCountByChainId: ReadonlyMap<number, number>;
  subsError: boolean;
  probeResultsByChainId: Readonly<Record<number, Schemas['ChainProbeResultDTO']>>;
  probeErrorByChainId: Readonly<Record<number, ChainProbeError>>;
  probingChainIds: ReadonlySet<number>;
  statusFilter: ChainStatusFilter;
  onStatusFilterChange: (next: ChainStatusFilter) => void;
  searchQuery: string;
  onSearchQueryChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onCreate: () => void;
  onOpenChain: (chainId: number) => void;
  onProbeChain: (chainId: number) => void;
  onDeleteChain: (chain: Schemas['ChainDTO']) => void;
  canMutate?: boolean;
}

export function ChainsTable({
  chains,
  filteredChains,
  nodesById,
  gatewaysById,
  subCountByChainId,
  subsError,
  probeResultsByChainId,
  probeErrorByChainId,
  probingChainIds,
  statusFilter,
  onStatusFilterChange,
  searchQuery,
  onSearchQueryChange,
  loading,
  error,
  onRetry,
  onCreate,
  onOpenChain,
  onProbeChain,
  onDeleteChain,
  canMutate = true,
}: ChainsTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const enabledCount = chains.filter((c) => c.enabled).length;
  const disabledCount = chains.length - enabledCount;
  const isFiltered = statusFilter !== 'all' || searchQuery.trim() !== '';

  const resetFilters = () => {
    onStatusFilterChange('all');
    onSearchQueryChange('');
  };

  const columns: DataTableColumn<Schemas['ChainDTO']>[] = [
    {
      key: 'name',
      header: t('chains.colName'),
      stickyFirst: true,
      className: 'w-[25%] pr-2 first:pl-4 xl:first:pl-5',
      renderCell: (chain) => (
        <TwoLineEntityCell
          title={chain.name}
          subtitle={chain.label || t('chains.noDisplayLabel')}
          subtitleMono={false}
        />
      ),
    },
    {
      key: 'status',
      header: t('chains.colStatus'),
      className: 'w-[14%] px-2',
      renderCell: (chain) => (
        <StatusBadge
          variant={chain.enabled ? 'active' : 'disabled'}
          label={chain.enabled ? t('common.enabled') : t('common.disabled')}
          size="sm"
        />
      ),
    },
    {
      key: 'protocols',
      header: t('chains.colProtocols'),
      className: 'w-[19%] px-2',
      renderCell: (chain) => (
        <ChainProtocolBadges chain={chain} nodesById={nodesById} gatewaysById={gatewaysById} />
      ),
    },
    {
      key: 'hops',
      header: t('chains.colHops'),
      className: 'w-[10%] px-2 text-center',
      renderCell: (chain) => (
        <ChainHopsCell chain={chain} nodesById={nodesById} gatewaysById={gatewaysById} />
      ),
    },
    {
      key: 'last_probe',
      header: t('chains.colLastProbe'),
      className: 'w-[16%] px-2',
      renderCell: (chain) => (
        <ChainLastProbeCell
          chainId={chain.id}
          probing={probingChainIds.has(chain.id)}
          persisted={chain}
          result={probeResultsByChainId[chain.id]}
          requestError={probeErrorByChainId[chain.id]}
        />
      ),
    },
    {
      key: 'subs',
      header: t('chains.colSubs'),
      className: 'w-[9%] px-2 text-center',
      renderCell: (chain) => (
        <span className="type-mono-sm inline-block whitespace-nowrap tabular-nums text-fg">
          {subsError ? '—' : (subCountByChainId.get(chain.id) ?? 0)}
        </span>
      ),
    },
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('chains.colActions'),
            align: 'right' as const,
            stickyLast: true,
            className: 'w-[88px] whitespace-nowrap pl-1.5 last:pr-4 xl:last:pr-5',
            renderCell: (chain: Schemas['ChainDTO']) => {
              const isProbing = probingChainIds.has(chain.id);
              return (
                <div
                  className="inline-flex flex-nowrap items-center justify-end gap-1"
                  onClick={(e) => e.stopPropagation()}
                >
                  <Button
                    variant="icon-only"
                    size="sm"
                    className="size-9 p-0 md:size-7"
                    loading={isProbing}
                    aria-label={t('chains.rowActionProbe')}
                    title={t('chains.rowActionProbe')}
                    onClick={() => onProbeChain(chain.id)}
                  >
                    {!isProbing ? <Probe size={14} /> : null}
                  </Button>
                  <Button
                    variant="danger-ghost"
                    size="sm"
                    className="-mr-1.5 size-9 p-0 md:size-7"
                    aria-label={t('common.delete')}
                    title={t('common.delete')}
                    onClick={() => onDeleteChain(chain)}
                  >
                    <Trash size={14} />
                  </Button>
                </div>
              );
            },
          },
        ]
      : []),
  ];

  const renderMobileCard = (chain: Schemas['ChainDTO']) => {
    const isProbing = probingChainIds.has(chain.id);
    const route = formatChainRouteParts(chain, nodesById, gatewaysById);

    return (
      <div className="flex flex-col gap-2" data-testid={`chain-mobile-card-${chain.id}`}>
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-1">
            <span translate="no" className="type-table truncate font-semibold text-fg">
              {chain.name}
            </span>
            <div className="flex flex-wrap items-center gap-1.5">
              <StatusBadge
                variant={chain.enabled ? 'active' : 'disabled'}
                label={chain.enabled ? t('common.enabled') : t('common.disabled')}
                size="sm"
              />
              <span className="type-meta tabular-nums text-fg-secondary">
                {t('chains.colHops')}: {chain.hops.length}
              </span>
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <ChainLastProbeCell
              chainId={chain.id}
              probing={isProbing}
              persisted={chain}
              result={probeResultsByChainId[chain.id]}
              requestError={probeErrorByChainId[chain.id]}
            />
          </div>
        </div>

        <div className="flex min-w-0 items-center gap-1.5">
          <span translate="no" className="type-mono-sm min-w-0 truncate text-fg-secondary">
            {route.fullText || '—'}
          </span>
          {route.isBlackhole ? (
            <Pill size="xs" className="shrink-0 border-transparent bg-muted-tint text-fg-secondary">
              {t('chains.egressBlackhole')}
            </Pill>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <ChainProtocolBadges chain={chain} nodesById={nodesById} gatewaysById={gatewaysById} />
          <span className="type-meta tabular-nums text-fg-muted">
            {t('chains.colSubs')}: {subsError ? '—' : (subCountByChainId.get(chain.id) ?? 0)}
          </span>
        </div>

        {canMutate ? (
          <div
            className="flex items-center justify-end gap-1.5 border-t border-line-divider pt-2"
            onClick={(e) => e.stopPropagation()}
          >
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11 whitespace-nowrap"
              leftIcon={<Probe size={13} />}
              loading={isProbing}
              title={t('chains.rowActionProbe')}
              onClick={() => onProbeChain(chain.id)}
            >
              {t('chains.rowActionProbe')}
            </Button>
            <Button
              variant="danger-ghost"
              size="sm"
              className="min-h-11 min-w-11 p-0"
              aria-label={t('common.delete')}
              title={t('common.delete')}
              onClick={() => onDeleteChain(chain)}
            >
              <Trash size={14} />
            </Button>
          </div>
        ) : null}
      </div>
    );
  };

  const inventoryToolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2 md:w-auto">
      <div className="relative w-full sm:w-72">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-fg-muted"
        >
          <Search size={14} />
        </span>
        <TextInput
          value={searchQuery}
          onChange={(e) => onSearchQueryChange(e.target.value)}
          placeholder={t('chains.searchPlaceholder')}
          aria-label={t('chains.searchAria')}
          className="pl-8"
        />
      </div>

      <div
        role="group"
        aria-label={t('chains.filterStatusAria')}
        className="inline-flex flex-wrap items-center gap-1 rounded-md border border-line-hairline bg-input p-1"
      >
        {(
          [
            { key: 'all', label: t('chains.filterAll', { count: chains.length }) },
            { key: 'enabled', label: t('chains.filterEnabled', { count: enabledCount }) },
            { key: 'disabled', label: t('chains.filterDisabled', { count: disabledCount }) },
          ] as const
        ).map((pill) => {
          const active = statusFilter === pill.key;
          return (
            <button
              key={pill.key}
              type="button"
              aria-pressed={active}
              onClick={() => onStatusFilterChange(pill.key)}
              className={cn(
                'waygate-touch-target waygate-pill inline-flex h-9 items-center justify-center rounded-sm border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 ease-out md:h-7',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-transparent text-fg-secondary hover:text-fg',
              )}
            >
              <PillLabel>{pill.label}</PillLabel>
            </button>
          );
        })}
      </div>
    </div>
  );

  return (
    <DataTable
      title={t('chains.tableTitle', { count: chains.length })}
      columns={columns}
      rows={filteredChains}
      tableClassName="min-w-[820px] table-fixed"
      getRowKey={(row) => row.id}
      labels={tableLabels}
      variant="dense"
      loading={loading}
      error={error}
      onRetry={onRetry}
      toolbar={inventoryToolbar}
      isFiltered={isFiltered}
      onRowClick={(row) => onOpenChain(row.id)}
      renderMobileCard={renderMobileCard}
      emptyState={
        <EmptyState
          icon={<NavChains size={20} />}
          title={t('chains.emptyTitle')}
          description={t('chains.emptyDescription')}
          primaryAction={
            canMutate
              ? {
                  label: t('chains.create'),
                  leftIcon: <Plus size={16} />,
                  onClick: onCreate,
                }
              : undefined
          }
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<Search size={20} />}
          title={t('chains.filteredEmptyTitle')}
          description={t('chains.filteredEmptyDescription')}
          secondaryAction={{
            label: t('chains.clearFilters'),
            onClick: resetFilters,
          }}
        />
      }
    />
  );
}
