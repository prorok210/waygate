import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { Button, ConfirmDialog, InlineAlertBanner, Plus, useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { nodesQueries } from '@/modules/nodes';
import {
  EditProviderDrawer,
  ProviderConfigDialog,
  ProviderDetailDrawer,
  ProvidersTable,
  groupBoundNodesByProvider,
  providersQueries,
  useDeleteProviderMutation,
  useProviderConnectionTest,
} from '@/modules/providers';

export function DnsSettingsTab() {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [searchParams, updateParams] = useSyncedSearchParams();

  const actionNew = searchParams.get('action') === 'new';

  const [search, setSearch] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [inspectedProviderId, setInspectedProviderId] = useState<number | null>(null);
  const [editTarget, setEditTarget] = useState<Schemas['ProviderDTO'] | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Schemas['ProviderDTO'] | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const providersQuery = useQuery(providersQueries.list());
  const catalogQuery = useQuery(providersQueries.catalog());
  const nodesQuery = useQuery(nodesQueries.list());
  const connectionTest = useProviderConnectionTest();

  const allDescriptors = useMemo(() => catalogQuery.data?.items ?? [], [catalogQuery.data]);
  const descriptorByKind = useMemo(() => {
    const map = new Map<string, Schemas['ProviderDescriptorDTO']>();
    for (const d of allDescriptors) {
      map.set(d.kind.toLowerCase(), d);
    }
    return map;
  }, [allDescriptors]);

  const defaultDescriptor = useMemo(
    () => descriptorByKind.get('cloudflare') ?? allDescriptors[0] ?? null,
    [descriptorByKind, allDescriptors],
  );

  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const boundNodesByProvider = useMemo(() => groupBoundNodesByProvider(nodes), [nodes]);

  const deleteMutation = useDeleteProviderMutation({
    onSuccess: (provider) => {
      setDeleteTarget(null);
      if (inspectedProviderId === provider.id) setInspectedProviderId(null);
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
  }, [allProviders, search, descriptorByKind]);

  const activeEditTarget = editTarget
    ? (allProviders.find((p) => p.id === editTarget.id) ?? editTarget)
    : null;
  const activeInspectTarget =
    inspectedProviderId !== null ? (allProviders.find((p) => p.id === inspectedProviderId) ?? null) : null;
  const catalogError = catalogQuery.isError
    ? catalogQuery.error instanceof Error
      ? catalogQuery.error.message
      : t('providers.catalogLoadErrorTitle')
    : null;
  const deleteBoundNodes = deleteTarget ? (boundNodesByProvider.get(deleteTarget.id) ?? []) : [];

  const isCreateDialogOpen = canMutate && (createOpen || actionNew) && defaultDescriptor !== null;

  const handleOpenCreate = () => {
    if (catalogQuery.isError) {
      void catalogQuery.refetch();
      return;
    }
    setCreateOpen(true);
  };

  const handleCreateOpenChange = (next: boolean) => {
    setCreateOpen(next);
    if (!next && actionNew) {
      updateParams({ action: null }, { replace: true });
    }
  };

  const handleSelectNode = (node: Schemas['NodeDTO']) => {
    setEditTarget(null);
    void navigate({ to: '/nodes/$id', params: { id: String(node.id) } });
  };

  return (
    <div className="flex flex-col gap-4" data-testid="settings-dns-tab">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="type-heading-display text-fg">{t('providers.title')}</h2>
          <p className="type-body text-fg-secondary">{t('providers.subtitle')}</p>
        </div>
        {canMutate ? (
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            loading={catalogQuery.isLoading}
            disabled={!catalogQuery.isLoading && !catalogQuery.isError && !defaultDescriptor}
            onClick={handleOpenCreate}
          >
            {t('providers.add')}
          </Button>
        ) : null}
      </div>

      {catalogError ? (
        <InlineAlertBanner
          severity="error"
          title={t('providers.catalogLoadErrorTitle')}
          message={catalogError}
          action={{ label: t('common.retry'), onClick: () => void catalogQuery.refetch() }}
        />
      ) : null}

      <ProvidersTable
        providers={filteredProviders}
        descriptorByKind={descriptorByKind}
        catalogLoading={catalogQuery.isLoading}
        catalogError={catalogQuery.isError}
        boundNodesByProvider={boundNodesByProvider}
        testingIds={connectionTest.testingIds}
        testStatesById={connectionTest.testStatesById}
        search={search}
        onSearchChange={setSearch}
        loading={providersQuery.isLoading}
        error={providersQuery.error instanceof Error ? providersQuery.error.message : null}
        onRetry={() => void providersQuery.refetch()}
        onAdd={handleOpenCreate}
        onInspect={(prov) => setInspectedProviderId(prov.id)}
        selectedProviderId={activeInspectTarget?.id ?? null}
        onSelectNode={handleSelectNode}
        onTestConnection={(prov) => void connectionTest.runConnectionTest(prov)}
        onEdit={(prov) => {
          setInspectedProviderId(null);
          setEditTarget(prov);
        }}
        onDelete={setDeleteTarget}
        canMutate={canMutate}
      />

      <ProviderDetailDrawer
        provider={activeInspectTarget}
        descriptor={
          activeInspectTarget ? descriptorByKind.get(activeInspectTarget.kind.toLowerCase()) : undefined
        }
        boundNodes={activeInspectTarget ? (boundNodesByProvider.get(activeInspectTarget.id) ?? []) : []}
        liveTestState={
          activeInspectTarget ? connectionTest.testStatesById[activeInspectTarget.id] : undefined
        }
        testing={Boolean(activeInspectTarget && connectionTest.testingIds.has(activeInspectTarget.id))}
        testSupported={
          !activeInspectTarget ||
          catalogQuery.isLoading ||
          catalogQuery.isError ||
          Boolean(descriptorByKind.get(activeInspectTarget.kind.toLowerCase()))
        }
        canMutate={canMutate}
        onClose={() => setInspectedProviderId(null)}
        onTestConnection={(prov) => void connectionTest.runConnectionTest(prov)}
        onEdit={(prov) => {
          setInspectedProviderId(null);
          setEditTarget(prov);
        }}
      />

      <ProviderConfigDialog
        mode="create"
        open={isCreateDialogOpen}
        descriptor={defaultDescriptor}
        onCreated={() => handleCreateOpenChange(false)}
        onOpenChange={handleCreateOpenChange}
      />

      <EditProviderDrawer
        provider={activeEditTarget}
        descriptor={activeEditTarget ? descriptorByKind.get(activeEditTarget.kind.toLowerCase()) : undefined}
        catalogLoading={catalogQuery.isLoading}
        catalogError={catalogError}
        onRetryCatalog={() => void catalogQuery.refetch()}
        boundNodes={activeEditTarget ? boundNodesByProvider.get(activeEditTarget.id) : undefined}
        onSelectNode={handleSelectNode}
        onUpdated={(updated) => connectionTest.clearTestState(updated.id)}
        onConnectionTested={(id, state, persisted) => connectionTest.recordTestState(id, state, persisted)}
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
