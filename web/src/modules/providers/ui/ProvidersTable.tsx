import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DataTable,
  EditIcon,
  EmptyState,
  NavProviders,
  Plus,
  Probe,
  RowActionButton,
  RowActionsGroup,
  StatusBadge,
  TextInput,
  Trash,
  TwoLineEntityCell,
} from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { resolveProviderConnectionState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { ProviderBoundNodesCell } from './ProviderBoundNodesCell';
import { ProviderLogo } from './ProviderLogo';

export interface ProvidersTableProps {
  providers: Schemas['ProviderDTO'][];
  descriptorByKind: ReadonlyMap<string, Schemas['ProviderDescriptorDTO']>;
  catalogLoading?: boolean;
  catalogError?: boolean;
  boundNodesByProvider: ReadonlyMap<number, Schemas['NodeDTO'][]>;
  testingIds?: ReadonlySet<number>;
  testStatesById?: Readonly<Record<number, ProviderConnectionTestState>>;
  search: string;
  onSearchChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onAdd: () => void;
  onInspect: (provider: Schemas['ProviderDTO']) => void;
  selectedProviderId?: number | null;
  onSelectNode?: (node: Schemas['NodeDTO']) => void;
  onTestConnection: (provider: Schemas['ProviderDTO']) => void;
  onEdit: (provider: Schemas['ProviderDTO']) => void;
  onDelete: (provider: Schemas['ProviderDTO']) => void;
  canMutate?: boolean;
}

function ProviderConnectionCell({
  provider,
  liveState,
}: {
  provider: Schemas['ProviderDTO'];
  liveState: ProviderConnectionTestState | undefined;
}) {
  const { t } = useI18n();
  const state = resolveProviderConnectionState(provider, liveState);
  if (!state) {
    return <StatusBadge variant="neutral" label={t('providers.connectionNotTested')} size="sm" />;
  }

  if (state.ok) {
    return <StatusBadge variant="up" label={t('providers.connectionConnected')} size="sm" />;
  }

  return (
    <div className="flex flex-col items-start gap-1">
      <StatusBadge variant="failed" label={t('providers.connectionFailed')} size="sm" />
      {state.detail ? (
        <span translate="no" title={state.detail} className="type-mono-sm max-w-[220px] truncate text-crit">
          {state.detail}
        </span>
      ) : null}
    </div>
  );
}

export function ProvidersTable({
  providers,
  descriptorByKind,
  catalogLoading = false,
  catalogError = false,
  boundNodesByProvider,
  testingIds,
  testStatesById,
  search,
  onSearchChange,
  loading,
  error,
  onRetry,
  onAdd,
  onInspect,
  selectedProviderId = null,
  onSelectNode,
  onTestConnection,
  onEdit,
  onDelete,
  canMutate = true,
}: ProvidersTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const isFiltered = search.trim().length > 0;

  const lookupDescriptor = (kind: string) =>
    descriptorByKind.get(kind) ?? descriptorByKind.get(kind.toLowerCase());

  const isTestSupported = (prov: Schemas['ProviderDTO']) =>
    catalogLoading || catalogError || Boolean(lookupDescriptor(prov.kind));

  const columns: DataTableColumn<Schemas['ProviderDTO']>[] = [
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
              subtitle={desc?.display_name ?? prov.kind}
              subtitleMono={false}
              className="min-w-0 flex-1"
            />
          </div>
        );
      },
    },
    {
      key: 'connection',
      header: t('providers.colConnection'),
      renderCell: (prov) => <ProviderConnectionCell provider={prov} liveState={testStatesById?.[prov.id]} />,
    },
    {
      key: 'bound_nodes',
      header: t('providers.colBoundNodes'),
      renderCell: (prov) => (
        <ProviderBoundNodesCell nodes={boundNodesByProvider.get(prov.id) ?? []} onSelectNode={onSelectNode} />
      ),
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
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('providers.colActions'),
            align: 'right' as const,
            stickyLast: true,
            className: 'w-[1%] whitespace-nowrap pl-2 last:pr-3',
            renderCell: (prov: Schemas['ProviderDTO']) => {
              const testable = isTestSupported(prov);
              const isTesting = Boolean(testingIds?.has(prov.id));
              return (
                <RowActionsGroup>
                  <RowActionButton
                    icon={<Probe size={14} />}
                    label={t('providers.testConnection')}
                    title={!testable ? t('providers.testUnsupportedTooltip') : t('providers.testConnection')}
                    loading={isTesting}
                    disabled={!testable}
                    onClick={() => onTestConnection(prov)}
                  />
                  <RowActionButton
                    icon={<EditIcon size={14} />}
                    label={t('providers.edit')}
                    testId={`provider-edit-${prov.id}`}
                    onClick={() => onEdit(prov)}
                  />
                  <RowActionButton
                    tone="danger"
                    icon={<Trash size={14} />}
                    label={t('providers.delete')}
                    onClick={() => onDelete(prov)}
                  />
                </RowActionsGroup>
              );
            },
          },
        ]
      : []),
  ];

  const renderMobileCard = (prov: Schemas['ProviderDTO']) => {
    const desc = lookupDescriptor(prov.kind);
    const bound = boundNodesByProvider.get(prov.id) ?? [];
    const testState = resolveProviderConnectionState(prov, testStatesById?.[prov.id]);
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
                <span className="type-meta text-fg-muted">{desc?.display_name ?? prov.kind}</span>
                {testState ? (
                  <StatusBadge
                    variant={testState.ok ? 'up' : 'failed'}
                    label={
                      testState.ok ? t('providers.connectionConnected') : t('providers.connectionFailed')
                    }
                    size="sm"
                  />
                ) : (
                  <StatusBadge variant="neutral" label={t('providers.connectionNotTested')} size="sm" />
                )}
              </div>
            </div>
          </div>
          <ProviderBoundNodesCell nodes={bound} onSelectNode={onSelectNode} showLabel className="shrink-0" />
        </div>

        {testState && !testState.ok && testState.detail ? (
          <p translate="no" className="type-mono-sm truncate text-crit">
            {testState.detail}
          </p>
        ) : null}

        {canMutate ? (
          <div
            className="flex flex-wrap items-center gap-2 border-t border-line-divider pt-2"
            onClick={(e) => e.stopPropagation()}
          >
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
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11"
              leftIcon={<EditIcon size={13} />}
              onClick={() => onEdit(prov)}
            >
              {t('providers.edit')}
            </Button>
            <Button
              variant="danger-ghost"
              size="sm"
              className="min-h-11"
              leftIcon={<Trash size={13} />}
              onClick={() => onDelete(prov)}
            >
              {t('providers.delete')}
            </Button>
          </div>
        ) : null}
      </div>
    );
  };

  return (
    <DataTable
      title={t('providers.tableTitle')}
      columns={columns}
      rows={providers}
      getRowKey={(p) => p.id}
      onRowClick={onInspect}
      selectedRowKey={selectedProviderId}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      isFiltered={isFiltered}
      mobileSkeletonHeight={136}
      mobileSkeletonCount={2}
      renderMobileCard={renderMobileCard}
      toolbar={
        <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
          <TextInput
            aria-label={t('providers.searchAria')}
            placeholder={t('providers.searchPlaceholder')}
            value={search}
            onChange={(e) => onSearchChange(e.target.value)}
            className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-64"
          />
        </div>
      }
      emptyState={
        <EmptyState
          icon={<NavProviders size={20} />}
          title={t('providers.emptyTitle')}
          description={t('providers.emptyDescription')}
          primaryAction={
            canMutate
              ? {
                  label: t('providers.add'),
                  leftIcon: <Plus size={16} />,
                  onClick: onAdd,
                }
              : undefined
          }
        />
      }
      filteredEmptyState={
        <EmptyState
          icon={<NavProviders size={20} />}
          title={t('providers.filteredEmptyTitle')}
          description={t('providers.filteredEmptyDescription')}
          secondaryAction={{
            label: t('providers.showAll'),
            onClick: () => onSearchChange(''),
          }}
        />
      }
    />
  );
}
