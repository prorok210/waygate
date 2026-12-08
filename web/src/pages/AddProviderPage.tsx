import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, InlineAlertBanner, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesQueries } from '@/modules/nodes';
import {
  ProviderCatalogGrid,
  ProviderConfigDialog,
  groupBoundNodesByProvider,
  groupProvidersByKind,
  listProviderCapabilities,
  providersQueries,
} from '@/modules/providers';

type DialogTarget =
  | { mode: 'create'; descriptor: ProviderDescriptorDTO }
  | { mode: 'edit'; provider: ProviderDTO; descriptor: ProviderDescriptorDTO };

export function AddProviderPage() {
  const { t } = useI18n();
  const navigate = useNavigate();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [search, setSearch] = useState('');
  const [dialogTarget, setDialogTarget] = useState<DialogTarget | null>(null);

  const catalogQuery = useQuery(providersQueries.catalog());
  const providersQuery = useQuery(providersQueries.list());
  const nodesQuery = useQuery(nodesQueries.list());

  const allDescriptors = useMemo(() => catalogQuery.data?.items ?? [], [catalogQuery.data]);
  const allProviders = useMemo(() => providersQuery.data?.items ?? [], [providersQuery.data]);
  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);

  const instancesByKind = useMemo(() => groupProvidersByKind(allProviders), [allProviders]);
  const boundNodesByProvider = useMemo(() => groupBoundNodesByProvider(nodes), [nodes]);

  const filteredDescriptors = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allDescriptors.filter((desc) => {
      if (categoryFilter !== 'all' && desc.category !== categoryFilter) return false;
      if (!q) return true;
      const capText = listProviderCapabilities(desc.capabilities)
        .map((c) => t(c.labelKey).toLowerCase())
        .join(' ');
      const instances = instancesByKind.get(desc.kind.toLowerCase()) ?? [];
      return (
        desc.display_name.toLowerCase().includes(q) ||
        desc.kind.toLowerCase().includes(q) ||
        desc.description.toLowerCase().includes(q) ||
        capText.includes(q) ||
        instances.some((inst) => inst.name.toLowerCase().includes(q))
      );
    });
  }, [allDescriptors, categoryFilter, search, instancesByKind, t]);

  const activeEditProvider =
    dialogTarget?.mode === 'edit'
      ? (allProviders.find((p) => p.id === dialogTarget.provider.id) ?? dialogTarget.provider)
      : null;

  const catalogError = catalogQuery.isError
    ? catalogQuery.error instanceof Error
      ? catalogQuery.error.message
      : t('providers.catalogLoadErrorTitle')
    : null;
  const providersError = providersQuery.isError
    ? providersQuery.error instanceof Error
      ? providersQuery.error.message
      : t('providers.providersLoadErrorTitle')
    : null;
  const gridLoading = catalogQuery.isLoading || (providersQuery.isLoading && !providersQuery.data);

  const handleRetryCatalog = () => {
    void catalogQuery.refetch();
    if (providersQuery.isError) {
      void providersQuery.refetch();
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[
          { label: t('nav.providers'), to: '/providers' },
          { label: t('providers.addPageBreadcrumb') },
        ]}
        title={t('providers.addPageTitle')}
        freshness={t('providers.addPageFreshness', {
          catalogCount: allDescriptors.length,
          configuredCount: allProviders.length,
        })}
        actions={
          <Button variant="secondary" size="md" onClick={() => void navigate({ to: '/providers' })}>
            {t('providers.backToProviders')}
          </Button>
        }
      />

      {!catalogError && providersError ? (
        <InlineAlertBanner
          severity="error"
          title={t('providers.providersLoadErrorTitle')}
          message={providersError}
          action={{
            label: t('common.retry'),
            onClick: () => void providersQuery.refetch(),
          }}
        />
      ) : null}

      <ProviderCatalogGrid
        descriptors={filteredDescriptors}
        allDescriptors={allDescriptors}
        instancesByKind={instancesByKind}
        categoryFilter={categoryFilter}
        onCategoryFilterChange={setCategoryFilter}
        search={search}
        onSearchChange={setSearch}
        loading={gridLoading}
        error={catalogError}
        onRetry={handleRetryCatalog}
        onCreate={(descriptor) => setDialogTarget({ mode: 'create', descriptor })}
        onUpdate={(provider, descriptor) => setDialogTarget({ mode: 'edit', provider, descriptor })}
      />

      {dialogTarget?.mode === 'create' ? (
        <ProviderConfigDialog
          mode="create"
          open
          descriptor={dialogTarget.descriptor}
          onOpenChange={(next) => {
            if (!next) setDialogTarget(null);
          }}
        />
      ) : null}

      {dialogTarget?.mode === 'edit' && activeEditProvider ? (
        <ProviderConfigDialog
          mode="edit"
          open
          provider={activeEditProvider}
          descriptor={dialogTarget.descriptor}
          catalogLoading={catalogQuery.isLoading}
          boundNodes={boundNodesByProvider.get(activeEditProvider.id)}
          onOpenChange={(next) => {
            if (!next) setDialogTarget(null);
          }}
        />
      ) : null}
    </div>
  );
}
