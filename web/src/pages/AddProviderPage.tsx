import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ProviderCategory, ProviderDescriptorDTO } from '@/api/types';
import { Button, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  ProviderCatalogGrid,
  ProviderConfigDialog,
  listProviderCapabilities,
  providersQueries,
} from '@/modules/providers';

export function AddProviderPage() {
  const { t } = useI18n();
  const navigate = useNavigate();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [search, setSearch] = useState('');
  const [selectedDescriptor, setSelectedDescriptor] = useState<ProviderDescriptorDTO | null>(null);

  const catalogQuery = useQuery(providersQueries.catalog());

  const allDescriptors = useMemo(() => catalogQuery.data?.items ?? [], [catalogQuery.data]);

  const filteredDescriptors = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allDescriptors.filter((desc) => {
      if (categoryFilter !== 'all' && desc.category !== categoryFilter) return false;
      if (!q) return true;
      const capText = listProviderCapabilities(desc.capabilities)
        .map((c) => t(c.labelKey).toLowerCase())
        .join(' ');
      return (
        desc.display_name.toLowerCase().includes(q) ||
        desc.kind.toLowerCase().includes(q) ||
        desc.description.toLowerCase().includes(q) ||
        capText.includes(q)
      );
    });
  }, [allDescriptors, categoryFilter, search, t]);

  const catalogError = catalogQuery.isError
    ? catalogQuery.error instanceof Error
      ? catalogQuery.error.message
      : t('providers.catalogLoadErrorTitle')
    : null;

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[
          { label: t('nav.providers'), to: '/providers' },
          { label: t('providers.addPageBreadcrumb') },
        ]}
        title={t('providers.addPageTitle')}
        freshness={t('providers.addPageFreshness', { catalogCount: allDescriptors.length })}
        actions={
          <Button variant="secondary" size="md" onClick={() => void navigate({ to: '/providers' })}>
            {t('providers.backToProviders')}
          </Button>
        }
      />

      <ProviderCatalogGrid
        descriptors={filteredDescriptors}
        allDescriptors={allDescriptors}
        categoryFilter={categoryFilter}
        onCategoryFilterChange={setCategoryFilter}
        search={search}
        onSearchChange={setSearch}
        loading={catalogQuery.isLoading}
        error={catalogError}
        onRetry={() => void catalogQuery.refetch()}
        onCreate={setSelectedDescriptor}
      />

      {selectedDescriptor ? (
        <ProviderConfigDialog
          mode="create"
          open
          descriptor={selectedDescriptor}
          onCreated={() => void navigate({ to: '/providers' })}
          onOpenChange={(next) => {
            if (!next) setSelectedDescriptor(null);
          }}
        />
      ) : null}
    </div>
  );
}
