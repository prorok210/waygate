import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, ConfirmDialog, Plus, SubHeaderStrip, useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesQueries } from '@/modules/nodes';
import {
  EditProviderDrawer,
  ProvidersTable,
  groupBoundNodesByProvider,
  providersQueries,
  useDeleteProviderMutation,
  useProviderConnectionTest,
} from '@/modules/providers';

export function ProvidersPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [search, setSearch] = useState('');
  const [editTarget, setEditTarget] = useState<ProviderDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ProviderDTO | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const providersQuery = useQuery(providersQueries.list());
  const catalogQuery = useQuery(providersQueries.catalog());
  const nodesQuery = useQuery(nodesQueries.list());
  const connectionTest = useProviderConnectionTest();

  const descriptorByKind = useMemo(() => {
    const map = new Map<string, ProviderDescriptorDTO>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind.toLowerCase(), d);
    }
    return map;
  }, [catalogQuery.data]);

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const boundNodesByProvider = useMemo(() => groupBoundNodesByProvider(nodes), [nodes]);

  const deleteMutation = useDeleteProviderMutation({
    onSuccess: (provider) => {
      setDeleteTarget(null);
      connectionTest.clearTestState(provider.id);
      void queryClient.invalidateQueries({ queryKey: nodesQueries.all });
      toast({
        severity: 'success',
        title: t('providers.toastDeleted', { name: provider.name }),
      });
    },
    onConflict: (provider, errorMessage) => {
      setDeleteTarget(null);
      const bound = boundNodesByProvider.get(provider.id) ?? [];
      setConflictDialog({
        title: t('providers.conflictTitle'),
        description: errorMessage,
        blockingItems: bound.map((n) => ({ label: n.name, to: `/nodes/${n.id}` })),
      });
    },
    onError: (msg) => {
      setDeleteTarget(null);
      toast({
        severity: 'error',
        title: t('providers.toastDeleteFailed'),
        description: msg || t('providers.toastDeleteFailedDesc'),
      });
    },
  });

  const allProviders = useMemo(() => providersQuery.data?.items ?? [], [providersQuery.data]);
  const filteredProviders = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allProviders.filter((p) => {
      if (categoryFilter !== 'all' && p.category !== categoryFilter) return false;
      if (!q) return true;
      const desc = descriptorByKind.get(p.kind.toLowerCase());
      return (
        p.name.toLowerCase().includes(q) ||
        p.kind.toLowerCase().includes(q) ||
        (desc?.display_name ?? '').toLowerCase().includes(q) ||
        p.configured_keys.some((k) => k.toLowerCase().includes(q)) ||
        Object.values(p.public_config ?? {}).some((v) => v.toLowerCase().includes(q))
      );
    });
  }, [allProviders, categoryFilter, search, descriptorByKind]);

  const activeEditTarget = editTarget
    ? (allProviders.find((p) => p.id === editTarget.id) ?? editTarget)
    : null;
  const catalogError = catalogQuery.isError
    ? catalogQuery.error instanceof Error
      ? catalogQuery.error.message
      : t('providers.catalogLoadErrorTitle')
    : null;
  const deleteBoundNodes = deleteTarget ? (boundNodesByProvider.get(deleteTarget.id) ?? []) : [];

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('providers.title')}
        freshness={t('providers.freshness', { count: allProviders.length })}
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => void navigate({ to: '/providers/new' })}
          >
            {t('providers.add')}
          </Button>
        }
      />

      <ProvidersTable
        providers={filteredProviders}
        allProviders={allProviders}
        descriptorByKind={descriptorByKind}
        catalogLoading={catalogQuery.isLoading}
        catalogError={catalogQuery.isError}
        boundNodesByProvider={boundNodesByProvider}
        testingIds={connectionTest.testingIds}
        testStatesById={connectionTest.testStatesById}
        categoryFilter={categoryFilter}
        onCategoryFilterChange={setCategoryFilter}
        search={search}
        onSearchChange={setSearch}
        loading={providersQuery.isLoading}
        error={providersQuery.error instanceof Error ? providersQuery.error.message : null}
        onRetry={() => void providersQuery.refetch()}
        onAdd={() => void navigate({ to: '/providers/new' })}
        onSelectNode={(node) => void navigate({ to: '/nodes/$nodeId', params: { nodeId: String(node.id) } })}
        onTestConnection={(prov) => void connectionTest.runConnectionTest(prov)}
        onEdit={setEditTarget}
        onDelete={setDeleteTarget}
      />

      <EditProviderDrawer
        provider={activeEditTarget}
        descriptor={activeEditTarget ? descriptorByKind.get(activeEditTarget.kind.toLowerCase()) : undefined}
        catalogLoading={catalogQuery.isLoading}
        catalogError={catalogError}
        onRetryCatalog={() => void catalogQuery.refetch()}
        boundNodes={activeEditTarget ? boundNodesByProvider.get(activeEditTarget.id) : undefined}
        onUpdated={(updated) => connectionTest.clearTestState(updated.id)}
        onConnectionTested={connectionTest.recordTestState}
        onClose={() => setEditTarget(null)}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={
          deleteTarget
            ? t('providers.deleteTitle', { name: deleteTarget.name })
            : t('providers.deleteTitleFallback')
        }
        description={
          deleteBoundNodes.length > 0
            ? t('providers.deleteBoundWarning', {
                count: deleteBoundNodes.length,
                nodes: deleteBoundNodes.map((n) => n.name).join(', '),
              })
            : t('providers.deleteUnboundDescription')
        }
        confirmLabel={t('providers.deleteConfirm')}
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget);
        }}
      />

      <ConfirmDialog
        open={Boolean(conflictDialog)}
        onOpenChange={(next) => {
          if (!next) setConflictDialog(null);
        }}
        variant="conflict-409"
        title={conflictDialog?.title ?? t('providers.conflictFallbackTitle')}
        description={conflictDialog?.description ?? ''}
        blockingItemsHeading={t('common.dialog.blockingDeletion')}
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel={t('common.close')}
        closeLabel={t('common.dialog.closeAria')}
      />
    </div>
  );
}
