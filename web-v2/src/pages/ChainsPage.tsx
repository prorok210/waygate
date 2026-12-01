import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { ChainDTO } from '@/api/types';
import { formatUtcTime } from '@/common/format';
import { Button, ConfirmDialog, InlineAlertBanner, Plus, SubHeaderStrip, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  ChainDetailPanel,
  type ChainDeleteError,
  type ChainStatusFilter,
  ChainsTable,
  CreateChainDialog,
  analyzeChainDTO,
  chainsQueries,
  formatEgressLabel,
  useChainDelete,
  useChainProbes,
  useChainSelection,
} from '@/modules/chains';
import { gatewaysQueries } from '@/modules/gateways';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import { subscriptionsKeys, subscriptionsQueries } from '@/modules/subscriptions';

export function ChainsPage() {
  const { t } = useI18n();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [statusFilter, setStatusFilter] = useState<ChainStatusFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [composerOpen, setComposerOpen] = useState(false);
  const [editingChain, setEditingChain] = useState<ChainDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ChainDTO | null>(null);
  const [deleteError, setDeleteError] = useState<ChainDeleteError | null>(null);

  const chainsQuery = useQuery(chainsQueries.list());
  const nodesQuery = useQuery(nodesQueries.list());
  const gatewaysQuery = useQuery(gatewaysQueries.list());
  const subsQuery = useQuery(subscriptionsQueries.list());

  const chains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data]);
  const nodes = useMemo(() => nodesQuery.data?.items ?? [], [nodesQuery.data]);
  const gateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data]);
  const subscriptions = useMemo(() => subsQuery.data?.items ?? [], [subsQuery.data]);

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const subCountByChainId = useMemo(() => {
    const counts = new Map<number, number>();
    for (const sub of subscriptions) {
      for (const cid of sub.chain_ids ?? []) {
        counts.set(cid, (counts.get(cid) ?? 0) + 1);
      }
    }
    return counts;
  }, [subscriptions]);

  const selection = useChainSelection(chains, chainsQuery.isPending, chainsQuery.isError);
  const probes = useChainProbes();

  const deleteMutation = useChainDelete({
    onDeleted: (deletedId) => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() });
      toast({
        severity: 'success',
        title: t('chains.toastDeleted'),
        description: t('chains.toastDeletedDesc'),
      });
      setDeleteTarget(null);
      setDeleteError(null);
      selection.handleChainDeleted(deletedId);
    },
    onError: (err) => {
      setDeleteError(err);
      setDeleteTarget(null);
    },
  });

  const filteredChains = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return chains.filter((chain) => {
      if (statusFilter === 'enabled' && !chain.enabled) return false;
      if (statusFilter === 'disabled' && chain.enabled) return false;
      if (!q) return true;
      return (
        chain.name.toLowerCase().includes(q) ||
        chain.label.toLowerCase().includes(q) ||
        formatEgressLabel(chain, gatewaysById).toLowerCase().includes(q)
      );
    });
  }, [chains, statusFilter, searchQuery, gatewaysById]);

  const selectedChain = selection.selectedChain;
  const selectedAnalysis = useMemo(() => {
    if (!selectedChain) return null;
    return analyzeChainDTO(selectedChain, {
      nodes,
      gateways,
      existingChains: chains,
      editingChainId: selectedChain.id,
    });
  }, [selectedChain, nodes, gateways, chains]);

  const handleOpenCreate = () => {
    setEditingChain(null);
    setComposerOpen(true);
  };

  const handleOpenEdit = (chain: ChainDTO) => {
    setEditingChain(chain);
    setComposerOpen(true);
  };

  const freshnessLabel = t('chains.freshness', {
    time: chainsQuery.dataUpdatedAt > 0 ? formatUtcTime(chainsQuery.dataUpdatedAt, true) : '--:--:-- UTC',
    count: chains.length,
    noun: chains.length === 1 ? t('chains.chainSingular') : t('chains.chainPlural'),
  });

  const deleteBoundSubs = deleteTarget ? (subCountByChainId.get(deleteTarget.id) ?? 0) : 0;

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        breadcrumbs={[{ label: t('chains.breadcrumbSection') }, { label: t('chains.breadcrumbPage') }]}
        title={t('chains.title')}
        freshness={freshnessLabel}
        actions={
          <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={handleOpenCreate}>
            {t('chains.create')}
          </Button>
        }
      />

      {deleteError ? (
        <InlineAlertBanner
          severity="error"
          code={deleteError.code}
          message={deleteError.message}
          action={{ label: t('common.close'), onClick: () => setDeleteError(null) }}
        />
      ) : null}

      {selection.unknownChainRequested ? (
        <InlineAlertBanner
          severity="warning"
          message={t('chains.unknownChainWarning', { id: selection.rawSelectedParam ?? '' })}
          action={
            chains[0]
              ? {
                  label: t('chains.selectFirstChain'),
                  onClick: () => selection.selectChain(chains[0]!.id),
                }
              : undefined
          }
        />
      ) : null}

      <ChainsTable
        chains={chains}
        filteredChains={filteredChains}
        selectedChainId={selectedChain?.id ?? null}
        nodesById={nodesById}
        gatewaysById={gatewaysById}
        subCountByChainId={subCountByChainId}
        subsError={subsQuery.isError}
        probeResultsByChainId={probes.probeResultsByChainId}
        probingChainIds={probes.probingChainIds}
        statusFilter={statusFilter}
        onStatusFilterChange={setStatusFilter}
        searchQuery={searchQuery}
        onSearchQueryChange={setSearchQuery}
        loading={chainsQuery.isLoading}
        error={
          chainsQuery.isError
            ? chainsQuery.error instanceof Error
              ? chainsQuery.error.message
              : t('chains.loadErrorFallback')
            : null
        }
        onRetry={() => void chainsQuery.refetch()}
        onCreate={handleOpenCreate}
        onSelectChain={selection.selectChain}
        onEditChain={handleOpenEdit}
        onDeleteChain={(chain) => {
          setDeleteError(null);
          setDeleteTarget(chain);
        }}
      />

      {selectedChain ? (
        <ChainDetailPanel
          chain={selectedChain}
          nodes={nodes}
          gateways={gateways}
          analysis={selectedAnalysis}
          probeResult={probes.probeResultsByChainId[selectedChain.id] ?? null}
          probeError={probes.probeErrorByChainId[selectedChain.id] ?? null}
          probing={probes.probingChainIds.has(selectedChain.id)}
          onProbe={(probeUrl) => void probes.runProbe({ chainId: selectedChain.id, probeUrl })}
          onClearProbe={probes.clearProbe}
          onEdit={handleOpenEdit}
        />
      ) : null}

      <CreateChainDialog
        open={composerOpen}
        onOpenChange={setComposerOpen}
        nodes={nodes}
        gateways={gateways}
        existingChains={chains}
        initialChain={editingChain}
        onSuccess={(saved) => selection.selectChain(saved.id)}
        onClusterMutated={() => void queryClient.invalidateQueries({ queryKey: nodesKeys.all() })}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open && !deleteMutation.isPending) {
            setDeleteTarget(null);
          }
        }}
        variant="destructive"
        title={
          deleteTarget
            ? t('chains.deleteTitle', { name: deleteTarget.name })
            : t('chains.deleteTitleFallback')
        }
        description={
          deleteTarget
            ? t('chains.deleteDescription', { name: deleteTarget.name, count: deleteBoundSubs })
            : ''
        }
        confirmLabel={t('chains.deleteConfirm')}
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) {
            deleteMutation.mutate(deleteTarget.id);
          }
        }}
      />
    </div>
  );
}
