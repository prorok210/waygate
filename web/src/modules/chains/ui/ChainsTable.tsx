import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  DataTable,
  EmptyState,
  NavChains,
  PillLabel,
  Plus,
  Probe,
  Search,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, usePlural } from '@/i18n';
import type { ChainProbeError } from '../hooks/useChainProbes';
import { formatLocalizedEgressLabel } from '../model/chainDraft';
import { ChainCoreBadges, ChainLastProbeCell } from './ChainStatusCells';

export type ChainStatusFilter = 'all' | 'enabled' | 'disabled';

function DeleteChainIcon() {
  return (
    <svg
      width={14}
      height={14}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0"
    >
      <path d="M2.5 4h11" />
      <path d="M6 4V2.75A.75.75 0 0 1 6.75 2h2.5a.75.75 0 0 1 .75.75V4" />
      <path d="M4 4l.667 9.25A.75.75 0 0 0 5.415 14h5.17a.75.75 0 0 0 .748-.75L12 4" />
    </svg>
  );
}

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

function formatChainPathSummary(
  chain: Schemas['ChainDTO'],
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
): string {
  const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const parts = sorted.map((hop) => {
    if (hop.kind === 'gateway') {
      const gw = hop.gateway_id !== null ? gatewaysById.get(hop.gateway_id) : undefined;
      return gw?.name ?? `gw#${hop.gateway_id ?? '?'}`;
    }
    const node = hop.node_id !== null ? nodesById.get(hop.node_id) : undefined;
    return node?.name ?? `node#${hop.node_id ?? '?'}`;
  });
  if (chain.egress_mode === 'gateway' && chain.gateway_id !== null) {
    const egressGw = gatewaysById.get(chain.gateway_id);
    if (egressGw?.name) parts.push(egressGw.name);
  }
  return parts.join(' → ');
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
  const plural = usePlural();
  const formatHops = (count: number) =>
    plural(count, {
      one: t('chains.hopCountSingle'),
      few: t('chains.hopCountFew'),
      many: t('chains.hopCountPlural'),
      other: t('chains.hopCountPlural'),
    });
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
      renderCell: (chain) => {
        const pathSummary = formatChainPathSummary(chain, nodesById, gatewaysById);
        return (
          <div className="flex max-w-[190px] flex-col gap-0.5 xl:max-w-[240px]">
            <TwoLineEntityCell
              title={chain.name}
              subtitle={chain.label || t('chains.noDisplayLabel')}
              subtitleMono={false}
            />
            {pathSummary ? (
              <span translate="no" title={pathSummary} className="type-mono-sm truncate text-fg-muted">
                {pathSummary}
              </span>
            ) : null}
          </div>
        );
      },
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
        <span className="type-table whitespace-nowrap tabular-nums text-fg-secondary inline-block">
          {formatHops(chain.hops.length)}
        </span>
      ),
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
          <span title={label} className="type-table block max-w-[120px] truncate text-fg xl:max-w-[145px]">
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
      renderCell: (chain) => (
        <span className="type-mono-sm text-fg">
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
            className: 'w-[1%] whitespace-nowrap pl-2 last:pr-3',
            renderCell: (chain: Schemas['ChainDTO']) => {
              const isProbing = probingChainIds.has(chain.id);
              return (
                <div
                  className="flex flex-nowrap items-center justify-end gap-1"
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
                    className="size-9 p-0 md:size-7"
                    aria-label={t('common.delete')}
                    title={t('common.delete')}
                    onClick={() => onDeleteChain(chain)}
                  >
                    <DeleteChainIcon />
                  </Button>
                </div>
              );
            },
          },
        ]
      : []),
  ];

  const renderMobileCard = (chain: Schemas['ChainDTO']) => {
    const hopCountLabel = formatHops(chain.hops.length);
    const isProbing = probingChainIds.has(chain.id);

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
              <span className="type-meta tabular-nums text-fg-secondary">{hopCountLabel}</span>
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1.5">
            <ChainLastProbeCell
              chainId={chain.id}
              probing={isProbing}
              result={probeResultsByChainId[chain.id]}
              requestError={probeErrorByChainId[chain.id]}
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <ChainCoreBadges chain={chain} nodesById={nodesById} />
          <span className="type-meta text-fg-muted">
            {formatLocalizedEgressLabel(chain, gatewaysById, t)}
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
              <DeleteChainIcon />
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
