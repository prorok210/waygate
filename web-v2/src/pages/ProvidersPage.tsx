import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { ProviderCategory, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { Button, ConfirmDialog, Plus, useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesMutations, nodesQueries } from '@/modules/nodes';
import {
  AddProviderDrawer,
  ProvidersTable,
  RotateProviderCredentialsDrawer,
  groupBoundNodesByProvider,
  providersQueries,
  useDeleteProviderMutation,
} from '@/modules/providers';
import { InfraSubContext } from '@/modules/shell';

export function ProvidersPage() {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [categoryFilter, setCategoryFilter] = useState<'all' | ProviderCategory>('all');
  const [addOpen, setAddOpen] = useState(false);
  const [rotateTarget, setRotateTarget] = useState<ProviderDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ProviderDTO | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const providersQuery = useQuery(providersQueries.list());
  const catalogQuery = useQuery(providersQueries.catalog());
  const nodesQuery = useQuery(nodesQueries.list());
  const patchNodeMutation = useMutation(nodesMutations.patch());

  const descriptorByKind = useMemo(() => {
    const map = new Map<string, ProviderDescriptorDTO>();
    for (const d of catalogQuery.data?.items ?? []) {
      map.set(d.kind, d);
    }
    return map;
  }, [catalogQuery.data]);

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const boundNodesByProvider = useMemo(() => groupBoundNodesByProvider(nodes), [nodes]);

  const deleteMutation = useDeleteProviderMutation({
    onSuccess: (provider) => {
      setDeleteTarget(null);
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
    if (categoryFilter === 'all') return allProviders;
    return allProviders.filter((p) => p.category === categoryFilter);
  }, [allProviders, categoryFilter]);

  const deleteBoundNodes = deleteTarget ? (boundNodesByProvider.get(deleteTarget.id) ?? []) : [];

  return (
    <div className="flex flex-col gap-5">
      <InfraSubContext
        active="providers"
        breadcrumbs={[{ label: t('nav.infrastructure') }, { label: t('nav.providers') }]}
        title={t('providers.title')}
        freshness={t('providers.freshness', { count: allProviders.length })}
        actions={
          <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={() => setAddOpen(true)}>
            {t('providers.add')}
          </Button>
        }
      />

      <ProvidersTable
        providers={filteredProviders}
        allProviders={allProviders}
        descriptorByKind={descriptorByKind}
        boundNodesByProvider={boundNodesByProvider}
        categoryFilter={categoryFilter}
        onCategoryFilterChange={setCategoryFilter}
        loading={providersQuery.isLoading}
        error={providersQuery.error instanceof Error ? providersQuery.error.message : null}
        onRetry={() => void providersQuery.refetch()}
        onAdd={() => setAddOpen(true)}
        onRotate={setRotateTarget}
        onDelete={setDeleteTarget}
      />

      <AddProviderDrawer open={addOpen} onOpenChange={setAddOpen} />

      <RotateProviderCredentialsDrawer
        provider={rotateTarget}
        nodes={nodes}
        onRebindNode={(nodeId, patch) => patchNodeMutation.mutateAsync({ id: nodeId, patch })}
        onNodesRebound={() => void queryClient.invalidateQueries({ queryKey: nodesQueries.all })}
        onClose={() => setRotateTarget(null)}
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
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel={t('common.close')}
      />
    </div>
  );
}
