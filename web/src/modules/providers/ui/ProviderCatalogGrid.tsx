import type { ProviderDescriptorDTO } from '@/api/types';
import { EmptyState, InlineAlertBanner, NavProviders, Skeleton, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderCatalogCard } from './ProviderCatalogCard';

export interface ProviderCatalogGridProps {
  descriptors: readonly ProviderDescriptorDTO[];
  search: string;
  onSearchChange: (next: string) => void;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  onCreate: (descriptor: ProviderDescriptorDTO) => void;
}

export function ProviderCatalogGrid({
  descriptors,
  search,
  onSearchChange,
  loading,
  error,
  onRetry,
  onCreate,
}: ProviderCatalogGridProps) {
  const { t } = useI18n();
  const isFiltered = search.trim().length > 0;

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
          <Skeleton variant="card" className="h-56" />
          <Skeleton variant="card" className="h-56" />
          <Skeleton variant="card" className="h-56" />
        </div>
      ) : descriptors.length === 0 ? (
        isFiltered ? (
          <EmptyState
            icon={<NavProviders size={20} />}
            title={t('providers.catalogFilteredEmptyTitle')}
            description={t('providers.catalogFilteredEmptyDescription')}
            secondaryAction={{
              label: t('providers.showAll'),
              onClick: () => onSearchChange(''),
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
            <ProviderCatalogCard key={desc.kind} descriptor={desc} onCreate={onCreate} />
          ))}
        </div>
      )}
    </div>
  );
}
