import type { IPRotationDTO, IPRotationState, NodeDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  Plus,
  Refresh,
  Select,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn, SelectOption } from '@/common/ui';
import { useDataTableLabels, useI18n, useStatusLabel } from '@/i18n';
import { IP_ROTATION_STATES, ROTATION_LIMIT_OPTIONS } from '../model/ipUtils';
import type { RotationLimit } from '../model/ipUtils';
import { RotationStepper } from './RotationStepper';

export interface IPRotationsTabProps {
  rotations: IPRotationDTO[];
  selectedRotation: IPRotationDTO | null;
  nodes: readonly NodeDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  nodeIdFilter: number | undefined;
  stateFilter: 'all' | IPRotationState;
  search: string;
  rotationLimit: RotationLimit;
  onNodeFilterChange: (nextNodeId: string) => void;
  onStateFilterChange: (next: 'all' | IPRotationState) => void;
  onSearchChange: (next: string) => void;
  onLimitChange: (next: RotationLimit) => void;
  onSelectRotation: (rotation: IPRotationDTO) => void;
  onPlanRotation: () => void;
  onClearFilters: () => void;
}

export function IPRotationsTab({
  rotations,
  selectedRotation,
  nodes,
  loading,
  error,
  onRetry,
  nodeIdFilter,
  stateFilter,
  search,
  rotationLimit,
  onNodeFilterChange,
  onStateFilterChange,
  onSearchChange,
  onLimitChange,
  onSelectRotation,
  onPlanRotation,
  onClearFilters,
}: IPRotationsTabProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const tableLabels = useDataTableLabels();
  const isFiltered = Boolean(nodeIdFilter) || stateFilter !== 'all' || search.trim() !== '';

  const nodeOptions: SelectOption[] = [
    { value: '', label: t('ip.rotations.filterNodeAll') },
    ...nodes.map((n) => ({ value: String(n.id), label: n.name })),
  ];
  const stateOptions: SelectOption[] = [
    { value: 'all', label: t('ip.rotations.filterStateAll') },
    ...IP_ROTATION_STATES.map((st) => ({ value: st, label: statusLabel(st) })),
  ];
  const limitOptions: SelectOption[] = ROTATION_LIMIT_OPTIONS.map((cap) => ({
    value: String(cap),
    label: t('ip.rotations.filterLimitOption', { cap }),
  }));

  const columns: DataTableColumn<IPRotationDTO>[] = [
    {
      key: 'id',
      header: t('ip.rotations.colId'),
      renderCell: (r) => <span className="type-mono-sm text-fg">#{r.id}</span>,
    },
    {
      key: 'node',
      header: t('ip.rotations.colNode'),
      renderCell: (r) => (
        <div
          onClick={(e) => {
            if ((e.target as HTMLElement).closest('a,button,input,select,textarea')) {
              e.stopPropagation();
            }
          }}
        >
          <TwoLineEntityCell
            title={r.node_name || t('ip.checks.nodeFallback', { id: r.node_id })}
            subtitle={
              r.provider_id
                ? t('ip.rotations.providerSub', { id: r.provider_id })
                : t('ip.rotations.manualSub')
            }
            to={`/nodes/${r.node_id}?tab=ip`}
          />
        </div>
      ),
    },
    {
      key: 'state',
      header: t('ip.rotations.colState'),
      renderCell: (r) => <StatusBadge variant={r.state} label={statusLabel(r.state)} size="sm" />,
    },
    {
      key: 'ipv4',
      header: t('ip.rotations.colIpv4'),
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-fg-secondary">
          {r.old_ipv4 || '—'} → {r.new_ipv4 || '—'}
        </span>
      ),
    },
    {
      key: 'ipv6',
      header: t('ip.rotations.colIpv6'),
      renderCell: (r) => (
        <span translate="no" className="type-mono-sm num text-fg-secondary">
          {r.old_ipv6 || '—'} → {r.new_ipv6 || '—'}
        </span>
      ),
    },
    {
      key: 'updated_at',
      header: t('ip.rotations.colUpdated'),
      renderCell: (r) => (
        <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(r.updated_at)}</span>
      ),
    },
    {
      key: 'actions',
      header: t('ip.rotations.colInspect'),
      align: 'right',
      renderCell: (r) => (
        <Button
          variant={selectedRotation?.id === r.id ? 'primary' : 'secondary'}
          size="sm"
          onClick={(e) => {
            e.stopPropagation();
            onSelectRotation(r);
          }}
        >
          {selectedRotation?.id === r.id ? t('ip.rotations.actionSelected') : t('ip.rotations.actionInspect')}
        </Button>
      ),
    },
  ];

  return (
    <div className="flex flex-col gap-4">
      {selectedRotation ? (
        <RotationStepper key={selectedRotation.id} rotation={selectedRotation} onMutated={onRetry} />
      ) : null}

      <DataTable
        title={t('ip.rotations.tableTitle')}
        rows={rotations}
        columns={columns}
        getRowKey={(r) => r.id}
        labels={tableLabels}
        loading={loading}
        error={error}
        onRetry={onRetry}
        isFiltered={isFiltered}
        onRowClick={onSelectRotation}
        selectedRowKey={selectedRotation?.id ?? null}
        renderMobileCard={(r) => (
          <div className="flex flex-col gap-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 flex-1">
                <p translate="no" className="type-table truncate text-fg">
                  #{r.id} · {r.node_name || t('ip.checks.nodeFallback', { id: r.node_id })}
                </p>
                <p translate="no" className="type-mono-sm truncate text-fg-secondary">
                  {r.old_ipv4 || r.old_ipv6 || '—'} → {r.new_ipv4 || r.new_ipv6 || '—'}
                </p>
              </div>
              <StatusBadge variant={r.state} label={statusLabel(r.state)} size="sm" />
            </div>
            <div className="flex items-center justify-between gap-2 pt-1">
              <span className="type-mono-sm text-fg-muted">{formatUtcTimestamp(r.updated_at)}</span>
              <Button
                variant={selectedRotation?.id === r.id ? 'primary' : 'secondary'}
                size="sm"
                onClick={(e) => {
                  e.stopPropagation();
                  onSelectRotation(r);
                }}
              >
                {selectedRotation?.id === r.id
                  ? t('ip.rotations.actionSelected')
                  : t('ip.rotations.actionInspect')}
              </Button>
            </div>
          </div>
        )}
        toolbar={
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <TextInput
              aria-label={t('ip.rotations.searchLabel')}
              placeholder={t('ip.rotations.searchPlaceholder')}
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-52"
            />

            <Select
              id="rotations-node-filter"
              size="sm"
              aria-label={t('ip.rotations.filterNodeLabel')}
              value={nodeIdFilter ? String(nodeIdFilter) : ''}
              options={nodeOptions}
              onValueChange={onNodeFilterChange}
              className="w-full sm:w-auto sm:min-w-[140px]"
            />

            <Select
              id="rotations-state-filter"
              size="sm"
              aria-label={t('ip.rotations.filterStateLabel')}
              value={stateFilter}
              options={stateOptions}
              onValueChange={(next) => onStateFilterChange(next as 'all' | IPRotationState)}
              className="w-full sm:w-auto sm:min-w-[140px]"
            />

            <Select
              id="rotations-limit-select"
              size="sm"
              aria-label={t('ip.rotations.filterLimitLabel')}
              value={String(rotationLimit)}
              options={limitOptions}
              onValueChange={(next) => onLimitChange(Number.parseInt(next, 10) as RotationLimit)}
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
            icon={<Refresh size={20} />}
            title={t('ip.rotations.emptyTitle')}
            description={t('ip.rotations.emptyDesc')}
            primaryAction={{
              label: t('ip.planRotation'),
              onClick: onPlanRotation,
              leftIcon: <Plus size={14} />,
            }}
          />
        }
        filteredEmptyState={
          <EmptyState
            icon={<Refresh size={20} />}
            title={t('ip.rotations.filteredEmptyTitle')}
            description={t('ip.rotations.filteredEmptyDesc')}
            primaryAction={{ label: t('ip.rotations.clearFilters'), onClick: onClearFilters }}
          />
        }
        pagination={{
          mode: 'window-cap',
          showingCount: rotations.length,
          cap: rotationLimit,
          label: t('ip.rotations.paginationLabel'),
        }}
      />
    </div>
  );
}
