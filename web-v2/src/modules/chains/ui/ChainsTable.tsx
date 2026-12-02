import type { ChainDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  DataTable,
  DropdownMenu,
  EmptyState,
  GatewayHex,
  MoreVertical,
  NavChains,
  Plus,
  Search,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { formatEgressLabel, getChainCoreBadges } from '../model/chainDraft';
import { computeTotalProbeRtt } from '../model/probeStates';

export type ChainStatusFilter = 'all' | 'enabled' | 'disabled';

export interface ChainsTableProps {
  chains: ChainDTO[];
  filteredChains: ChainDTO[];
  selectedChainId: number | null;
  nodesById: ReadonlyMap<number, NodeDTO>;
  gatewaysById: ReadonlyMap<number, GatewayDTO>;
  subCountByChainId: ReadonlyMap<number, number>;
  subsError: boolean;
  probeResultsByChainId: Readonly<Record<number, ChainProbeResultDTO>>;
  probingChainIds: ReadonlySet<number>;
  statusFilter: ChainStatusFilter;
  onStatusFilterChange: (next: ChainStatusFilter) => void;
  searchQuery: string;
  onSearchQueryChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onCreate: () => void;
  onSelectChain: (chainId: number) => void;
  onEditChain: (chain: ChainDTO) => void;
  onDeleteChain: (chain: ChainDTO) => void;
}

export function ChainsTable({
  chains,
  filteredChains,
  selectedChainId,
  nodesById,
  gatewaysById,
  subCountByChainId,
  subsError,
  probeResultsByChainId,
  probingChainIds,
  statusFilter,
  onStatusFilterChange,
  searchQuery,
  onSearchQueryChange,
  loading,
  error,
  onRetry,
  onCreate,
  onSelectChain,
  onEditChain,
  onDeleteChain,
}: ChainsTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const enabledCount = chains.filter((c) => c.enabled).length;
  const disabledCount = chains.length - enabledCount;
  const isFiltered = statusFilter !== 'all' || searchQuery.trim() !== '';

  const renderCoreBadges = (chain: ChainDTO) => {
    const badges = getChainCoreBadges(chain, nodesById);
    return (
      <div className="flex flex-wrap items-center gap-1.5">
        {badges.map((kind) => {
          if (kind === 'haproxy') {
            return (
              <StatusBadge
                key="haproxy"
                tone="orchid"
                icon={<CoreHaproxy size={14} />}
                label="haproxy"
                size="sm"
              />
            );
          }
          if (kind === 'xray') {
            return (
              <StatusBadge key="xray" tone="teal" icon={<CoreXray size={14} />} label="xray" size="sm" />
            );
          }
          return (
            <StatusBadge
              key="gateway"
              tone="violet"
              icon={<GatewayHex size={14} />}
              label="gateway"
              size="sm"
            />
          );
        })}
      </div>
    );
  };

  const renderLastProbe = (chain: ChainDTO) => {
    if (probingChainIds.has(chain.id)) {
      return (
        <span className="type-mono-sm whitespace-nowrap text-series-teal">{t('chains.probingStatus')}</span>
      );
    }
    const cached = probeResultsByChainId[chain.id];
    if (!cached) {
      return <span className="type-mono-sm whitespace-nowrap text-fg-muted">{t('chains.notProbed')}</span>;
    }
    if (cached.ok) {
      return (
        <span className="type-mono-sm whitespace-nowrap text-ok">{computeTotalProbeRtt(cached)} ms ✓</span>
      );
    }
    return <span className="type-mono-sm whitespace-nowrap text-crit">{t('chains.probeFailedShort')}</span>;
  };

  const columns: DataTableColumn<ChainDTO>[] = [
    {
      key: 'name',
      header: t('chains.colName'),
      renderCell: (chain) => {
        const isSelected = selectedChainId === chain.id;
        return (
          <div className="flex min-w-0 items-center gap-2">
            {isSelected ? (
              <span aria-hidden="true" className="h-5 w-[3px] shrink-0 rounded-full bg-accent-signal" />
            ) : null}
            <TwoLineEntityCell
              title={chain.name}
              subtitle={chain.label || t('chains.noDisplayLabel')}
              className="max-w-[150px] xl:max-w-none"
            />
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
        <span translate="no" className="type-mono-sm text-fg xl:whitespace-nowrap">
          {chain.hops.length === 1
            ? t('chains.hopCountSingle')
            : t('chains.hopCountPlural', { count: chain.hops.length })}{' '}
          · {chain.entry_port > 0 ? `:${chain.entry_port}` : ':Auto'}
        </span>
      ),
    },
    {
      key: 'cores',
      header: t('chains.colCores'),
      renderCell: renderCoreBadges,
    },
    {
      key: 'egress',
      header: t('chains.colEgress'),
      renderCell: (chain) => {
        const label = formatEgressLabel(chain, gatewaysById);
        return (
          <span
            translate="no"
            title={label}
            className="type-table block max-w-[125px] truncate text-fg xl:max-w-none xl:whitespace-nowrap"
          >
            {label}
          </span>
        );
      },
    },
    {
      key: 'last_probe',
      header: t('chains.colLastProbe'),
      renderCell: renderLastProbe,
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
      renderCell: (chain) => {
        const isSelected = selectedChainId === chain.id;
        return (
          <div
            className="flex flex-nowrap items-center justify-end gap-1.5"
            onClick={(e) => e.stopPropagation()}
          >
            {isSelected ? (
              <span
                data-testid={`chain-selected-badge-${chain.id}`}
                className="inline-flex h-6 items-center rounded-full border border-accent-signal/40 bg-violet-tint px-2.5 text-[0.75rem] font-medium text-accent-signal"
              >
                {t('chains.selectedBadge')}
              </span>
            ) : null}
            <Button variant="secondary" size="sm" onClick={() => onEditChain(chain)}>
              {t('common.edit')}
            </Button>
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
              items={[
                {
                  id: `delete-${chain.id}`,
                  label: t('common.delete'),
                  tone: 'danger',
                  onSelect: () => onDeleteChain(chain),
                },
              ]}
            />
          </div>
        );
      },
    },
  ];

  const renderMobileCard = (chain: ChainDTO, { isSelected }: { isSelected: boolean }) => (
    <div className="flex flex-col gap-2" data-testid={`chain-mobile-card-${chain.id}`}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span translate="no" className="type-table truncate font-semibold text-fg">
              {chain.name}
            </span>
            {isSelected ? (
              <span className="inline-flex h-5 items-center rounded-full border border-accent-signal/40 bg-violet-tint px-2 text-[0.6875rem] font-medium text-accent-signal">
                {t('chains.selectedBadge')}
              </span>
            ) : null}
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusBadge
              variant={chain.enabled ? 'active' : 'disabled'}
              label={chain.enabled ? t('common.enabled') : t('common.disabled')}
              size="sm"
            />
            <span translate="no" className="type-mono-sm text-fg-secondary">
              {chain.hops.length === 1
                ? t('chains.hopCountSingle')
                : t('chains.hopCountPlural', { count: chain.hops.length })}{' '}
              · {chain.entry_port > 0 ? `:${chain.entry_port}` : ':Auto'}
            </span>
          </div>
        </div>
        <div className="shrink-0">{renderLastProbe(chain)}</div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2">
        {renderCoreBadges(chain)}
        <span translate="no" className="type-mono-sm text-fg-muted">
          {formatEgressLabel(chain, gatewaysById)}
        </span>
      </div>

      <div
        className="flex items-center justify-end gap-2 border-t border-line-divider pt-2"
        onClick={(e) => e.stopPropagation()}
      >
        <Button variant="secondary" size="sm" className="min-h-11 flex-1" onClick={() => onEditChain(chain)}>
          {t('common.edit')}
        </Button>
        <DropdownMenu
          trigger={
            <Button
              variant="icon-only"
              size="md"
              className="min-h-11 min-w-11"
              aria-label={t('chains.rowMoreActionsAria', { name: chain.name })}
            >
              <MoreVertical size={16} />
            </Button>
          }
          items={[
            {
              id: `mobile-delete-${chain.id}`,
              label: t('common.delete'),
              tone: 'danger',
              onSelect: () => onDeleteChain(chain),
            },
          ]}
        />
      </div>
    </div>
  );

  const inventoryToolbar = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2 md:w-auto">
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
                'waygate-touch-target inline-flex h-7 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 ease-out',
                active
                  ? 'waygate-pill-active border-accent-signal/35 text-fg'
                  : 'border-transparent text-fg-secondary hover:text-fg',
              )}
            >
              {pill.label}
            </button>
          );
        })}
      </div>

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
      selectedRowKey={selectedChainId}
      onRowClick={(row) => onSelectChain(row.id)}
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
            onClick: () => {
              onStatusFilterChange('all');
              onSearchQueryChange('');
            },
          }}
        />
      }
    />
  );
}
