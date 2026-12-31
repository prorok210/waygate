import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { formatUtcTime } from '@/common/format';
import { Button, ConfirmDialog, InlineAlertBanner, Plus, Probe, SubHeaderStrip, useToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import {
  type ChainDeleteError,
  ChainDetailDrawer,
  type ChainStatusFilter,
  ChainsTable,
  chainsQueries,
  formatChainSearchableTokens,
  formatEgressLabel,
  formatLocalizedEgressLabel,
  useChainDelete,
  useChainProbes,
} from '@/modules/chains';
import { gatewaysQueries } from '@/modules/gateways';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import { subscriptionsKeys, subscriptionsQueries } from '@/modules/subscriptions';

export function ChainsPage() {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const plural = usePlural();
  const { toast } = useToast();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [statusFilter, setStatusFilter] = useState<ChainStatusFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [inspectedChainId, setInspectedChainId] = useState<number | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Schemas['ChainDTO'] | null>(null);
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

  const enabledChainIds = useMemo(() => chains.filter((c) => c.enabled).map((c) => c.id), [chains]);

  const subCountByChainId = useMemo(() => {
    const counts = new Map<number, number>();
    for (const sub of subscriptions) {
      for (const cid of sub.chain_ids ?? []) {
        counts.set(cid, (counts.get(cid) ?? 0) + 1);
      }
    }
    return counts;
  }, [subscriptions]);

  const probes = useChainProbes();

  const deleteMutation = useChainDelete({
    onDeleted: () => {
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      void queryClient.invalidateQueries({ queryKey: subscriptionsKeys.all() });
      toast({
        severity: 'success',
        title: t('chains.toastDeleted'),
        description: t('chains.toastDeletedDesc'),
      });
      if (deleteTarget && inspectedChainId === deleteTarget.id) setInspectedChainId(null);
      setDeleteTarget(null);
      setDeleteError(null);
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
        (chain.client_inbound_tag ?? '').toLowerCase().includes(q) ||
        formatChainSearchableTokens(chain, nodesById, gatewaysById).some((tok) => tok.includes(q)) ||
        formatLocalizedEgressLabel(chain, gatewaysById, t).toLowerCase().includes(q) ||
        formatEgressLabel(chain, gatewaysById).toLowerCase().includes(q)
      );
    });
  }, [chains, statusFilter, searchQuery, nodesById, gatewaysById, t]);

  const configuredChainsSummary = plural(chains.length, {
    one: t('chains.configuredSummaryOne'),
    few: t('chains.configuredSummaryFew'),
    many: t('chains.configuredSummaryMany'),
    other: t('chains.configuredSummaryMany'),
  });
  const freshnessLabel = t('chains.freshnessSummary', {
    time: chainsQuery.dataUpdatedAt > 0 ? formatUtcTime(chainsQuery.dataUpdatedAt, true) : '--:--:-- UTC',
    summary: configuredChainsSummary,
  });

  const deleteBoundSubs = deleteTarget ? (subCountByChainId.get(deleteTarget.id) ?? 0) : 0;
  const inspectedChain = useMemo(
    () => (inspectedChainId !== null ? (chains.find((c) => c.id === inspectedChainId) ?? null) : null),
    [chains, inspectedChainId],
  );

  const {
    running: probeAllRunning,
    completed: probeAllCompleted,
    total: probeAllTotal,
  } = probes.probeAllProgress;
  const probeAllLabel = probeAllRunning
    ? t('chains.probingAllProgress', {
        current: Math.min(probeAllCompleted + 1, probeAllTotal),
        total: probeAllTotal,
      })
    : t('chains.probeAll');

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('chains.title')}
        freshness={freshnessLabel}
        actions={
          canMutate ? (
            <>
              <Button
                variant="secondary"
                size="md"
                leftIcon={<Probe size={15} />}
                loading={probeAllRunning}
                disabled={enabledChainIds.length === 0}
                title={enabledChainIds.length === 0 ? t('chains.probeAllNoneEnabled') : undefined}
                onClick={() => void probes.runProbeAll(enabledChainIds)}
              >
                {probeAllLabel}
              </Button>
              <Button
                variant="primary"
                size="md"
                leftIcon={<Plus size={16} />}
                onClick={() => void navigate({ to: '/chains/new' })}
              >
                {t('chains.create')}
              </Button>
            </>
          ) : undefined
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

      <ChainsTable
        chains={chains}
        filteredChains={filteredChains}
        nodesById={nodesById}
        gatewaysById={gatewaysById}
        subCountByChainId={subCountByChainId}
        subsError={subsQuery.isError}
        probeResultsByChainId={probes.probeResultsByChainId}
        probeErrorByChainId={probes.probeErrorByChainId}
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
        onCreate={() => void navigate({ to: '/chains/new' })}
        onInspectChain={(chainId) => setInspectedChainId(chainId)}
        selectedChainId={inspectedChain?.id ?? null}
        onOpenChain={(chainId) => void navigate({ to: '/chains/$id', params: { id: String(chainId) } })}
        onProbeChain={(chainId) => void probes.runProbe({ chainId })}
        onDeleteChain={(chain) => {
          setDeleteError(null);
          setDeleteTarget(chain);
        }}
        canMutate={canMutate}
      />

      <ChainDetailDrawer
        chain={inspectedChain}
        nodesById={nodesById}
        gatewaysById={gatewaysById}
        subCount={
          inspectedChain && !subsQuery.isError ? (subCountByChainId.get(inspectedChain.id) ?? 0) : null
        }
        probeResult={inspectedChain ? probes.probeResultsByChainId[inspectedChain.id] : undefined}
        probeError={inspectedChain ? probes.probeErrorByChainId[inspectedChain.id] : undefined}
        probing={Boolean(inspectedChain && probes.probingChainIds.has(inspectedChain.id))}
        canMutate={canMutate}
        onClose={() => setInspectedChainId(null)}
        onProbe={(chainId) => void probes.runProbe({ chainId })}
        onOpenEditor={(chainId) => {
          setInspectedChainId(null);
          void navigate({ to: '/chains/$id', params: { id: String(chainId) } });
        }}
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
            ? plural(
                deleteBoundSubs,
                {
                  one: t('chains.deleteDescriptionOne'),
                  few: t('chains.deleteDescriptionFew'),
                  many: t('chains.deleteDescription'),
                  other: t('chains.deleteDescription'),
                },
                { name: deleteTarget.name },
              )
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
