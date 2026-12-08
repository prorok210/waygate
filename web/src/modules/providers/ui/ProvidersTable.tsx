import type { NodeDTO, ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EmptyState,
  NavProviders,
  PillLabel,
  Plus,
  Probe,
  StatusBadge,
  TextInput,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProviderLogo } from './ProviderLogo';

export interface ProvidersTableProps {
  providers: ProviderDTO[];
  allProviders: ProviderDTO[];
  descriptorByKind: ReadonlyMap<string, ProviderDescriptorDTO>;
  catalogLoading?: boolean;
  catalogError?: boolean;
  boundNodesByProvider: ReadonlyMap<number, NodeDTO[]>;
  testingIds?: ReadonlySet<number>;
  testStatesById?: Readonly<Record<number, ProviderConnectionTestState>>;
  categoryFilter: 'all' | ProviderCategory;
  onCategoryFilterChange: (next: 'all' | ProviderCategory) => void;
  search: string;
  onSearchChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onAdd: () => void;
  onTestConnection: (provider: ProviderDTO) => void;
  onEdit: (provider: ProviderDTO) => void;
  onDelete: (provider: ProviderDTO) => void;
}

function ProviderConfigPills({
  provider,
  emptyLabel,
  constrainWidth = false,
}: {
  provider: ProviderDTO;
  emptyLabel: string;
  constrainWidth?: boolean;
}) {
  const publicCfg = provider.public_config ?? {};
  const keys = Array.from(new Set([...provider.configured_keys, ...Object.keys(publicCfg)]));
  if (keys.length === 0) {
    return <span className="type-meta text-fg-muted">{emptyLabel}</span>;
  }
  return (
    <div className={cn('flex flex-wrap gap-1.5', constrainWidth && 'max-w-[224px]')}>
      {keys.map((key) => {
        const publicVal = publicCfg[key];
        return (
          <span
            key={key}
            translate="no"
            title={publicVal !== undefined && publicVal !== '' ? `${key}=${publicVal}` : key}
            className="type-mono-sm inline-flex max-w-[224px] items-center gap-1 rounded-sm border border-line-hairline bg-input px-2 py-0.5 text-syntax-key"
          >
            <span className="shrink-0">{key}</span>
            {publicVal !== undefined && publicVal !== '' ? (
              <>
                <span className="text-syntax-punct">=</span>
                <span className="truncate text-syntax-string">{publicVal}</span>
              </>
            ) : null}
          </span>
        );
      })}
    </div>
  );
}

function ProviderConnectionCell({ state }: { state: ProviderConnectionTestState | undefined }) {
  const { t } = useI18n();
  if (!state) {
    return <StatusBadge tone="muted" label={t('providers.connectionNotTested')} size="sm" />;
  }

  if (state.ok) {
    const meta = [t('providers.connectionLatencyMs', { ms: state.latencyMs }), state.accountHint]
      .filter(Boolean)
      .join(' · ');
    return (
      <div className="flex flex-col items-start gap-1">
        <StatusBadge variant="up" label={t('providers.connectionConnected')} size="sm" />
        <span translate="no" title={meta} className="type-mono-sm max-w-[220px] truncate text-fg-secondary">
          {meta}
        </span>
      </div>
    );
  }

  return (
    <div className="flex flex-col items-start gap-1">
      <StatusBadge variant="failed" label={t('providers.connectionFailed')} size="sm" />
      <span translate="no" title={state.detail} className="type-mono-sm max-w-[220px] truncate text-crit">
        {state.detail}
      </span>
    </div>
  );
}

export function ProvidersTable({
  providers,
  allProviders,
  descriptorByKind,
  catalogLoading = false,
  catalogError = false,
  boundNodesByProvider,
  testingIds,
  testStatesById,
  categoryFilter,
  onCategoryFilterChange,
  search,
  onSearchChange,
  loading,
  error,
  onRetry,
  onAdd,
  onTestConnection,
  onEdit,
  onDelete,
}: ProvidersTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const isFiltered = categoryFilter !== 'all' || search.trim().length > 0;
  const resetFilters = () => {
    onCategoryFilterChange('all');
    onSearchChange('');
  };

  const vmCount = allProviders.filter((p) => p.category === 'vm').length;
  const dnsCount = allProviders.filter((p) => p.category === 'dns').length;

  const lookupDescriptor = (kind: string) =>
    descriptorByKind.get(kind) ?? descriptorByKind.get(kind.toLowerCase());

  const isTestSupported = (prov: ProviderDTO) => {
    if (prov.kind.toLowerCase() === 'manual') return false;
    return catalogLoading || catalogError || Boolean(lookupDescriptor(prov.kind));
  };

  const columns: DataTableColumn<ProviderDTO>[] = [
    {
      key: 'name',
      header: t('providers.colProvider'),
      stickyFirst: true,
      renderCell: (prov) => {
        const desc = lookupDescriptor(prov.kind);
        return (
          <div className="flex min-w-0 items-center gap-2.5">
            <ProviderLogo kind={prov.kind} category={prov.category} source={desc?.source} size="sm" />
            <TwoLineEntityCell
              title={prov.name}
              subtitle={`${desc?.display_name ?? prov.kind} · ${prov.category.toUpperCase()}`}
              className="min-w-0 flex-1"
            />
          </div>
        );
      },
    },
    {
      key: 'category',
      header: t('providers.colCategorySource'),
      renderCell: (prov) => {
        const desc = lookupDescriptor(prov.kind);
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            <StatusBadge
              tone={prov.category === 'vm' ? 'teal' : 'violet'}
              label={prov.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns')}
              size="sm"
            />
            {desc?.source === 'plugin' ? (
              <StatusBadge tone="info" label={t('providers.sourcePlugin')} size="sm" />
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'configured_keys',
      header: t('providers.colConfiguredKeys'),
      renderCell: (prov) => (
        <ProviderConfigPills provider={prov} emptyLabel={t('common.none')} constrainWidth />
      ),
    },
    {
      key: 'connection',
      header: t('providers.colConnection'),
      renderCell: (prov) => <ProviderConnectionCell state={testStatesById?.[prov.id]} />,
    },
    {
      key: 'bound_nodes',
      header: t('providers.colBoundNodes'),
      renderCell: (prov) => {
        const bound = boundNodesByProvider.get(prov.id) ?? [];
        return (
          <div className="flex flex-col gap-0.5">
            <span className="type-mono-sm text-fg">
              {t('providers.boundNodesCount', { count: bound.length })}
            </span>
            {bound.length > 0 ? (
              <span translate="no" className="type-mono-sm text-fg-muted">
                {bound.map((n) => n.name).join(', ')}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'updated',
      header: t('providers.colUpdated'),
      renderCell: (prov) => (
        <span className="type-mono-sm whitespace-nowrap text-fg-secondary">
          {formatUtcTimestamp(prov.updated_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('providers.colActions'),
      align: 'right',
      stickyLast: true,
      renderCell: (prov) => {
        const testable = isTestSupported(prov);
        return (
          <div className="inline-flex flex-nowrap items-center justify-end gap-1.5">
            <Button
              variant="secondary"
              size="sm"
              className="whitespace-nowrap"
              leftIcon={<Probe size={12} />}
              loading={Boolean(testingIds?.has(prov.id))}
              disabled={!testable}
              title={!testable ? t('providers.testUnsupportedTooltip') : undefined}
              onClick={() => onTestConnection(prov)}
            >
              {t('providers.testConnection')}
            </Button>
            <Button variant="ghost" size="sm" className="whitespace-nowrap" onClick={() => onEdit(prov)}>
              {t('providers.edit')}
            </Button>
            <Button
              variant="danger-outline"
              size="sm"
              className="whitespace-nowrap"
              onClick={() => onDelete(prov)}
            >
              {t('providers.delete')}
            </Button>
          </div>
        );
      },
    },
  ];

  const renderMobileCard = (prov: ProviderDTO) => {
    const desc = lookupDescriptor(prov.kind);
    const bound = boundNodesByProvider.get(prov.id) ?? [];
    const testState = testStatesById?.[prov.id];
    const testable = isTestSupported(prov);
    return (
      <div className="flex flex-col gap-2.5" data-testid={`provider-mobile-card-${prov.id}`}>
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-start gap-2.5">
            <ProviderLogo kind={prov.kind} category={prov.category} source={desc?.source} size="sm" />
            <div className="flex min-w-0 flex-col gap-1">
              <span translate="no" className="type-table truncate font-semibold text-fg">
                {prov.name}
              </span>
              <div className="flex flex-wrap items-center gap-1.5">
                <StatusBadge
                  tone={prov.category === 'vm' ? 'teal' : 'violet'}
                  label={prov.category === 'vm' ? t('providers.categoryVm') : t('providers.categoryDns')}
                  size="sm"
                />
                <span className="type-mono-sm text-fg-muted">{desc?.display_name ?? prov.kind}</span>
                <span className="type-mono-sm text-fg-secondary">
                  · {t('providers.boundNodesCount', { count: bound.length })}
                </span>
                {testState ? (
                  <StatusBadge
                    variant={testState.ok ? 'up' : 'failed'}
                    label={
                      testState.ok ? t('providers.connectionConnected') : t('providers.connectionFailed')
                    }
                    size="sm"
                  />
                ) : (
                  <StatusBadge tone="muted" label={t('providers.connectionNotTested')} size="sm" />
                )}
              </div>
            </div>
          </div>
        </div>

        {testState ? (
          <p
            translate="no"
            className={cn('type-mono-sm truncate', testState.ok ? 'text-fg-secondary' : 'text-crit')}
          >
            {testState.ok
              ? [t('providers.connectionLatencyMs', { ms: testState.latencyMs }), testState.accountHint]
                  .filter(Boolean)
                  .join(' · ')
              : testState.detail}
          </p>
        ) : null}

        {prov.configured_keys.length > 0 || Object.keys(prov.public_config ?? {}).length > 0 ? (
          <ProviderConfigPills provider={prov} emptyLabel={t('common.none')} />
        ) : null}

        <div className="flex flex-wrap items-center gap-2 border-t border-line-divider pt-2">
          <Button
            variant="secondary"
            size="sm"
            className="min-h-11 flex-1"
            leftIcon={<Probe size={13} />}
            loading={Boolean(testingIds?.has(prov.id))}
            disabled={!testable}
            title={!testable ? t('providers.testUnsupportedTooltip') : undefined}
            onClick={() => onTestConnection(prov)}
          >
            {t('providers.testConnection')}
          </Button>
          <Button variant="ghost" size="sm" className="min-h-11" onClick={() => onEdit(prov)}>
            {t('providers.edit')}
          </Button>
          <Button variant="danger-outline" size="sm" className="min-h-11" onClick={() => onDelete(prov)}>
            {t('providers.delete')}
          </Button>
        </div>
      </div>
    );
  };

  return (
    <DataTable
      title={t('providers.tableTitle')}
      columns={columns}
      rows={providers}
      getRowKey={(p) => p.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      renderMobileCard={renderMobileCard}
      toolbar={
        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <TextInput
            aria-label={t('providers.searchAria')}
            placeholder={t('providers.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-56"
          />
          <div
            role="group"
            aria-label={t('providers.filterCategoryAria')}
            className="inline-flex flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-input p-1"
          >
            {(
              [
                { id: 'all', label: t('providers.filterAll', { count: allProviders.length }) },
                { id: 'vm', label: t('providers.filterVm', { count: vmCount }) },
                { id: 'dns', label: t('providers.filterDns', { count: dnsCount }) },
              ] as const
            ).map((pill) => {
              const active = categoryFilter === pill.id;
              return (
                <button
                  key={pill.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onCategoryFilterChange(pill.id)}
                  className={cn(
                    'waygate-touch-target waygate-pill inline-flex h-7 items-center justify-center rounded-full border px-3 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 ease-out',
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
      }
      emptyState={
        <EmptyState
          icon={<NavProviders size={20} />}
          title={t('providers.emptyTitle')}
          description={t('providers.emptyDescription')}
          primaryAction={{
            label: t('providers.add'),
            leftIcon: <Plus size={16} />,
            onClick: onAdd,
          }}
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<NavProviders size={20} />}
          title={t('providers.filteredEmptyTitle')}
          description={t('providers.filteredEmptyDescription')}
          secondaryAction={{
            label: t('providers.showAll'),
            onClick: resetFilters,
          }}
        />
      }
    />
  );
}
