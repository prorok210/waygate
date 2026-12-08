import type { ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { EmptyState, InlineAlertBanner, NavProviders, PillLabel, Skeleton, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderCatalogCard } from './ProviderCatalogCard';

export interface ProviderCatalogGridProps {
  descriptors: readonly ProviderDescriptorDTO[];
  allDescriptors: readonly ProviderDescriptorDTO[];
  instancesByKind: ReadonlyMap<string, ProviderDTO[]>;
  categoryFilter: 'all' | ProviderCategory;
  onCategoryFilterChange: (next: 'all' | ProviderCategory) => void;
  search: string;
  onSearchChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onCreate: (descriptor: ProviderDescriptorDTO) => void;
  onUpdate: (provider: ProviderDTO, descriptor: ProviderDescriptorDTO) => void;
}

export function ProviderCatalogGrid({
  descriptors,
  allDescriptors,
  instancesByKind,
  categoryFilter,
  onCategoryFilterChange,
  search,
  onSearchChange,
  loading,
  error,
  onRetry,
  onCreate,
  onUpdate,
}: ProviderCatalogGridProps) {
  const { t } = useI18n();
  const isFiltered = categoryFilter !== 'all' || search.trim().length > 0;
  const vmCount = allDescriptors.filter((d) => d.category === 'vm').length;
  const dnsCount = allDescriptors.filter((d) => d.category === 'dns').length;

  const resetFilters = () => {
    onCategoryFilterChange('all');
    onSearchChange('');
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <TextInput
          aria-label={t('providers.catalogSearchAria')}
          placeholder={t('providers.catalogSearchPlaceholder')}
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          className="h-9 w-full text-[0.8125rem] md:h-9 md:text-[0.8125rem] sm:w-72"
        />

        <div
          role="group"
          aria-label={t('providers.filterCategoryAria')}
          className="inline-flex flex-wrap items-center gap-1 rounded-full border border-line-hairline bg-input p-1"
        >
          {(
            [
              { id: 'all', label: t('providers.filterAll', { count: allDescriptors.length }) },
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

      {error ? (
        <InlineAlertBanner
          severity="error"
          message={error}
          action={{
            label: t('common.retry'),
            onClick: onRetry,
          }}
        />
      ) : loading ? (
        <div
          role="status"
          aria-busy="true"
          aria-label={t('common.loading')}
          className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3"
        >
          <Skeleton variant="card" className="h-60" />
          <Skeleton variant="card" className="h-60" />
          <Skeleton variant="card" className="h-60" />
        </div>
      ) : descriptors.length === 0 ? (
        isFiltered ? (
          <EmptyState
            icon={<NavProviders size={20} />}
            title={t('providers.catalogFilteredEmptyTitle')}
            description={t('providers.catalogFilteredEmptyDescription')}
            secondaryAction={{
              label: t('providers.showAll'),
              onClick: resetFilters,
            }}
          />
        ) : (
          <EmptyState
            icon={<NavProviders size={20} />}
            title={t('providers.catalogEmptyTitle')}
            description={t('providers.catalogEmptyDescription')}
          />
        )
      ) : (
        <div
          data-testid="provider-catalog-grid"
          className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3"
        >
          {descriptors.map((desc) => (
            <ProviderCatalogCard
              key={desc.kind}
              descriptor={desc}
              configuredInstances={instancesByKind.get(desc.kind.toLowerCase()) ?? []}
              onCreate={onCreate}
              onUpdate={onUpdate}
            />
          ))}
        </div>
      )}
    </div>
  );
}
