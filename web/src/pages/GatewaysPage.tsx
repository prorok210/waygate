import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useProbePreferences } from '@/common/hooks/useProbePreferences';
import { useSyncedSearchParams } from '@/common/hooks/useSyncedSearchParams';
import { Button, ConfirmDialog, Plus, SubHeaderStrip, useToast } from '@/common/ui';
import type { BlockingItemLink } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { chainsQueries } from '@/modules/chains';
import {
  GatewayDetailDrawer,
  GatewayFormDrawer,
  GatewaysTable,
  gatewaysQueries,
  useDeleteGatewayMutation,
  useDirectGatewayProbe,
} from '@/modules/gateways';
import { nodesQueries } from '@/modules/nodes';

function findBlockingChainsForGateway(
  chains: Schemas['ChainDTO'][],
  gatewayId: number,
  enabledLabel: string,
  disabledLabel: string,
): BlockingItemLink[] {
  const matches: BlockingItemLink[] = [];
  for (const chain of chains) {
    const usedAtChain = chain.gateway_id === gatewayId;
    const usedAtHop = chain.hops.some((h) => h.kind === 'gateway' && h.gateway_id === gatewayId);
    if (usedAtChain || usedAtHop) {
      matches.push({
        label: `${chain.name} (${chain.enabled ? enabledLabel : disabledLabel})`,
        to: `/chains/${chain.id}`,
      });
    }
  }
  return matches;
}

export function GatewaysPage() {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const { toast } = useToast();
  const [searchParams, updateParams] = useSyncedSearchParams();
  const actionNew = searchParams.get('action') === 'new';
  const gatewayParamRaw = searchParams.get('gateway');
  const inspectedGatewayId =
    gatewayParamRaw && /^\d+$/.test(gatewayParamRaw) ? Number(gatewayParamRaw) : null;
  const setInspectedGatewayId = (next: number | null) => {
    updateParams({ gateway: next === null ? null : String(next) }, { replace: true });
  };

  const [protocolFilter, setProtocolFilter] = useState<'all' | Schemas['UpstreamProtocol']>('all');
  const [search, setSearch] = useState('');
  const [localFormOpen, setLocalFormOpen] = useState(false);
  const formOpen = localFormOpen || (canMutate && actionNew);
  const setFormOpen = (open: boolean) => {
    setLocalFormOpen(open);
    if (!open && actionNew) {
      updateParams({ action: null }, { replace: true });
    }
  };
  const [editingGateway, setEditingGateway] = useState<Schemas['GatewayDTO'] | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Schemas['GatewayDTO'] | null>(null);
  const [conflictDialog, setConflictDialog] = useState<{
    title: string;
    description: string;
    blockingItems: BlockingItemLink[];
  } | null>(null);

  const { preferences: probePrefs } = useProbePreferences();
  const gatewaysQuery = useQuery(gatewaysQueries.list());
  const chainsQuery = useQuery(chainsQueries.list());
  const enabledNodesQuery = useQuery(nodesQueries.list(true));

  const enabledNodes = useMemo(() => enabledNodesQuery.data?.items ?? [], [enabledNodesQuery.data]);
  const directProbe = useDirectGatewayProbe(enabledNodes, !enabledNodesQuery.isPending);
  const activeProbeNodeLabel = useMemo(() => {
    if (probePrefs.nodeId !== null) {
      const match = enabledNodes.find((n) => n.id === probePrefs.nodeId);
      if (match) return match.name;
    }
    return t('gateways.probeSettingsAutoShort');
  }, [enabledNodes, probePrefs.nodeId, t]);

  const deleteMutation = useDeleteGatewayMutation({
    onSuccess: (gw) => {
      setDeleteTarget(null);
      if (inspectedGatewayId === gw.id) setInspectedGatewayId(null);
      toast({ severity: 'success', title: t('gateways.toastDeleted', { name: gw.name }) });
    },
    onConflict: (gw, errorMessage) => {
      setDeleteTarget(null);
      const blockingItems = findBlockingChainsForGateway(
        chainsQuery.data?.items ?? [],
        gw.id,
        t('common.enabled'),
        t('common.disabled'),
      );
      setConflictDialog({
        title: t('gateways.conflictTitle'),
        description: errorMessage,
        blockingItems,
      });
    },
    onError: (msg) => {
      setDeleteTarget(null);
      toast({
        severity: 'error',
        title: t('gateways.toastDeleteFailed'),
        description: msg || t('gateways.toastDeleteFailedDesc'),
      });
    },
  });

  const allGateways = useMemo(() => gatewaysQuery.data?.items ?? [], [gatewaysQuery.data]);
  const allChains = useMemo(() => chainsQuery.data?.items ?? [], [chainsQuery.data]);
  const inspectedGateway = useMemo(
    () =>
      inspectedGatewayId !== null ? (allGateways.find((g) => g.id === inspectedGatewayId) ?? null) : null,
    [allGateways, inspectedGatewayId],
  );
  const inspectedLinkedChains = useMemo(() => {
    if (!inspectedGateway) return [];
    return allChains.filter(
      (chain) =>
        chain.gateway_id === inspectedGateway.id ||
        chain.hops.some((h) => h.kind === 'gateway' && h.gateway_id === inspectedGateway.id),
    );
  }, [allChains, inspectedGateway]);
  const filteredGateways = useMemo(() => {
    const q = search.trim().toLowerCase();
    return allGateways.filter((gw) => {
      if (protocolFilter !== 'all' && gw.protocol !== protocolFilter) return false;
      if (!q) return true;
      return (
        gw.name.toLowerCase().includes(q) ||
        (gw.summary?.host ?? '').toLowerCase().includes(q) ||
        (gw.summary?.sni ?? '').toLowerCase().includes(q)
      );
    });
  }, [allGateways, protocolFilter, search]);

  const handleOpenAdd = () => {
    setInspectedGatewayId(null);
    setEditingGateway(null);
    setFormOpen(true);
  };

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('gateways.title')}
        freshness={t('gateways.freshness', { count: allGateways.length })}
        actions={
          canMutate ? (
            <Button variant="primary" size="md" leftIcon={<Plus size={16} />} onClick={handleOpenAdd}>
              {t('gateways.add')}
            </Button>
          ) : undefined
        }
      />

      <GatewaysTable
        gateways={filteredGateways}
        totalCount={allGateways.length}
        loading={gatewaysQuery.isLoading}
        error={gatewaysQuery.error instanceof Error ? gatewaysQuery.error.message : null}
        onRetry={() => void gatewaysQuery.refetch()}
        protocolFilter={protocolFilter}
        onProtocolFilterChange={setProtocolFilter}
        search={search}
        onSearchChange={setSearch}
        probingIds={directProbe.probingIds}
        probeErrorsById={directProbe.probeErrorsById}
        probeNodeLabel={activeProbeNodeLabel}
        onAdd={handleOpenAdd}
        onInspect={(gw) => setInspectedGatewayId(gw.id)}
        selectedGatewayId={inspectedGateway?.id ?? null}
        onProbe={(gw) => void directProbe.runProbe(gw)}
        onEdit={(gw) => {
          setInspectedGatewayId(null);
          setEditingGateway(gw);
          setFormOpen(true);
        }}
        onDelete={setDeleteTarget}
        canMutate={canMutate}
      />

      <GatewayDetailDrawer
        gateway={inspectedGateway}
        linkedChains={inspectedLinkedChains}
        isProbing={Boolean(inspectedGateway && directProbe.probingIds.has(inspectedGateway.id))}
        probeError={inspectedGateway ? directProbe.probeErrorsById[inspectedGateway.id] : undefined}
        canMutate={canMutate}
        onClose={() => setInspectedGatewayId(null)}
        onProbe={(gw) => void directProbe.runProbe(gw)}
        onEdit={(gw) => {
          setInspectedGatewayId(null);
          setEditingGateway(gw);
          setFormOpen(true);
        }}
      />

      <GatewayFormDrawer
        open={formOpen}
        onOpenChange={setFormOpen}
        editingGateway={editingGateway}
        enabledNodes={enabledNodes}
        nodesReady={!enabledNodesQuery.isPending}
        probeNodeLabel={activeProbeNodeLabel}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        variant="destructive"
        title={
          deleteTarget
            ? t('gateways.deleteTitle', { name: deleteTarget.name })
            : t('gateways.deleteTitleFallback')
        }
        description={t('gateways.deleteDescription')}
        confirmLabel={t('gateways.deleteConfirm')}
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
        title={conflictDialog?.title ?? t('gateways.conflictFallbackTitle')}
        description={conflictDialog?.description ?? ''}
        blockingItemsHeading={t('common.dialog.blockingDeletion')}
        blockingItems={conflictDialog?.blockingItems}
        confirmLabel={t('common.close')}
        closeLabel={t('common.dialog.closeAria')}
      />
    </div>
  );
}
