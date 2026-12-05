import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  DataTable,
  DropdownMenu,
  EmptyState,
  MoreVertical,
  NavChains,
  Plus,
  Search,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
  getPillLabelClass,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { formatLocalizedEgressLabel } from '../model/chainDraft';
import { formatChainEntryPortSummary, resolveChainEntryPort } from '../model/chainEntryPort';
import { ChainCoreBadges, ChainLastProbeCell } from './ChainStatusCells';

export type ChainStatusFilter = 'all' | 'enabled' | 'disabled';

export interface ChainsTableProps {
  chains: ChainDTO[];
  filteredChains: ChainDTO[];
  nodesById: ReadonlyMap<number, NodeDTO>;
  gatewaysById: ReadonlyMap<number, GatewayDTO>;
  subCountByChainId: ReadonlyMap<number, number>;
  subsError: boolean;
  probeResultsByChainId: Readonly<Record<number, ChainProbeResultDTO>>;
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
  onDeleteChain: (chain: ChainDTO) => void;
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

  const buildMenuItems = (chain: ChainDTO, prefix: string) => [
    {
      id: `${prefix}-edit-${chain.id}`,
      label: t('common.edit'),
      onSelect: () => onOpenChain(chain.id),
    },
    {
      id: `${prefix}-probe-${chain.id}`,
      label: t('chains.rowActionProbe'),
      disabled: probingChainIds.has(chain.id),
      onSelect: () => onProbeChain(chain.id),
    },
    {
      id: `${prefix}-delete-${chain.id}`,
      label: t('common.delete'),
      tone: 'danger' as const,
      onSelect: () => onDeleteChain(chain),
    },
  ];

  const columns: DataTableColumn<ChainDTO>[] = [
    {
      key: 'name',
      header: t('chains.colName'),
      renderCell: (chain) => (
        <TwoLineEntityCell
          title={chain.name}
          subtitle={chain.label || t('chains.noDisplayLabel')}
          className="max-w-[170px] xl:max-w-none"
        />
      ),
    },
    {
      key: 'status',
      header: t('chains.colStatus'),
      renderCell: (chain) => (
        <StatusBadge
          variant={chain.enabled ? 'active' : 'disabled'}
          label={chain.enabled ? t('common.enabled') : t('common.disabled')}
          size="sm"
        />
      ),
    },
    {
      key: 'hops',
      header: t('chains.colHops'),
      renderCell: (chain) => (
        <span className="type-mono-sm text-fg xl:whitespace-nowrap">
          {chain.hops.length === 1
            ? t('chains.hopCountSingle')
            : t('chains.hopCountPlural', { count: chain.hops.length })}
        </span>
      ),
    },
    {
      key: 'entry_port',
      header: t('chains.colEntryPort'),
      renderCell: (chain) => {
        const portInfo = resolveChainEntryPort({
          entryPort: chain.entry_port,
          hops: chain.hops,
          nodesById,
        });
        const tooltip = portInfo.isDefault
          ? t('chains.entryPortDefaultTooltip', { port: `:${portInfo.port}` })
          : t('chains.entryPortCustomTooltip', { port: `:${portInfo.port}` });
        return (
          <span
            data-testid={`chain-entry-port-${chain.id}`}
            title={tooltip}
            className="inline-flex items-baseline gap-1 whitespace-nowrap"
          >
            <span translate="no" className="type-mono-sm text-fg">
              :{portInfo.port}
            </span>
            {portInfo.isDefault ? (
              <>
                {' '}
                <span className="type-meta text-fg-muted">({t('chains.entryPortDefaultTag')})</span>
              </>
            ) : null}
          </span>
        );
      },
    },
    {
      key: 'cores',
      header: t('chains.colCores'),
      renderCell: (chain) => <ChainCoreBadges chain={chain} nodesById={nodesById} />,
    },
    {
      key: 'egress',
      header: t('chains.colEgress'),
      renderCell: (chain) => {
        const label = formatLocalizedEgressLabel(chain, gatewaysById, t);
        return (
          <span
            title={label}
            className="type-table block max-w-[140px] truncate text-fg xl:max-w-none xl:whitespace-nowrap"
          >
            {label}
          </span>
        );
      },
    },
    {
      key: 'last_probe',
      header: t('chains.colLastProbe'),
      renderCell: (chain) => (
        <ChainLastProbeCell
          chainId={chain.id}
          probing={probingChainIds.has(chain.id)}
          result={probeResultsByChainId[chain.id]}
          requestError={probeErrorByChainId[chain.id]}
        />
      ),
    },
    {
      key: 'subs',
      header: t('chains.colSubs'),
      align: 'right',
      renderCell: (chain) => (
        <span className="type-mono-sm text-fg">
          {subsError ? '—' : (subCountByChainId.get(chain.id) ?? 0)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('chains.colActions'),
      align: 'right',
      renderCell: (chain) => (
        <div className="flex flex-nowrap items-center justify-end gap-1" onClick={(e) => e.stopPropagation()}>
          <DropdownMenu
            trigger={
              <Button
                variant="icon-only"
                size="sm"
                aria-label={t('chains.rowMoreActionsAria', { name: chain.name })}
              >
                <MoreVertical size={14} />
              </Button>
            }
            items={buildMenuItems(chain, 'row')}
          />
        </div>
      ),
    },
  ];

  const renderMobileCard = (chain: ChainDTO) => {
    const portInfo = resolveChainEntryPort({
      entryPort: chain.entry_port,
      hops: chain.hops,
      nodesById,
    });
    const hopCountLabel =
      chain.hops.length === 1
        ? t('chains.hopCountSingle')
        : t('chains.hopCountPlural', { count: chain.hops.length });
    const entryPortSummary = formatChainEntryPortSummary(portInfo, t('chains.entryPortDefaultTag'));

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
              <span className="type-mono-sm text-fg-secondary">
                {hopCountLabel} · {t('chains.entryPortInline', { port: entryPortSummary })}
              </span>
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <ChainLastProbeCell
              chainId={chain.id}
              probing={probingChainIds.has(chain.id)}
              result={probeResultsByChainId[chain.id]}
              requestError={probeErrorByChainId[chain.id]}
            />
            <div onClick={(e) => e.stopPropagation()}>
              <DropdownMenu
                trigger={
                  <Button
                    variant="icon-only"
                    size="sm"
                    className="min-h-11 min-w-11"
                    aria-label={t('chains.rowMoreActionsAria', { name: chain.name })}
                  >
                    <MoreVertical size={16} />
                  </Button>
                }
                items={buildMenuItems(chain, 'mobile')}
              />
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <ChainCoreBadges chain={chain} nodesById={nodesById} />
          <span className="type-mono-sm text-fg-muted">
            {formatLocalizedEgressLabel(chain, gatewaysById, t)}
          </span>
        </div>
      </div>
    );
  };

  const inventoryToolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2 md:w-auto">
      <div className="relative w-full sm:w-56">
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
        className="inline-flex flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-rail p-1"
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
                'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-full border px-3 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-transparent text-fg-secondary hover:text-fg',
              )}
            >
              <span className={getPillLabelClass(pill.label)}>{pill.label}</span>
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
      getRowKey={(row) => row.id}
      labels={tableLabels}
      variant="pill-list"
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
          primaryAction={{
            label: t('chains.create'),
            leftIcon: <Plus size={16} />,
            onClick: onCreate,
          }}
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
