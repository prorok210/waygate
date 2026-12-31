import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { Button, ConfirmDialog, Plus, StatusBadge, SubHeaderStrip } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { clusterQueries } from '@/modules/cluster';
import { ipQueries, summarizeClusterIPStatus } from '@/modules/ip';
import {
  MirrorFormDrawer,
  NodeMirrorIndicator,
  mirrorsQueries,
  summarizeMirrorsByNode,
} from '@/modules/mirrors';
import { AddNodeDrawer } from '@/modules/node-enrollment';
import { EditNodeDrawer, NodesTable, useNodesInventory } from '@/modules/nodes';

export function NodesPage() {
  const { t, lang } = useI18n();
  const plural = usePlural();
  const [mirrorTargetNode, setMirrorTargetNode] = useState<Schemas['NodeDTO'] | null>(null);
  const [editingNode, setEditingNode] = useState<Schemas['NodeDTO'] | null>(null);
  const chainsQuery = useQuery(chainsQueries.list());
  const pendingQuery = useQuery(clusterQueries.pending());
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const ipChecksQuery = useQuery(ipQueries.checks({ limit: 200 }));
  const inv = useNodesInventory(chainsQuery.data?.items ?? []);
  const pendingNodes = pendingQuery.data?.nodes;
  const pendingNodeIds = useMemo(
    () => new Set((Array.isArray(pendingNodes) ? pendingNodes : []).map((n) => n.node_id)),
    [pendingNodes],
  );
  const mirrorSummaryByNode = useMemo(
    () => summarizeMirrorsByNode(mirrorsQuery.data?.items ?? []),
    [mirrorsQuery.data?.items],
  );
  const ipSummary = useMemo(
    () => summarizeClusterIPStatus(ipChecksQuery.data?.items ?? []),
    [ipChecksQuery.data?.items],
  );

  const attentionSummary = plural(inv.counts.attention, {
    one: t('nodes.attentionCountOne'),
    few: t('nodes.attentionCountFew'),
    many: t('nodes.attentionCountMany'),
    other: t('nodes.attentionCountMany'),
  });
  const freshness =
    inv.counts.attention > 0
      ? t('nodes.freshnessWithAttentionSummary', {
          total: inv.counts.total,
          online: inv.counts.online,
          attentionSummary,
        })
      : t('nodes.freshness', {
          total: inv.counts.total,
          online: inv.counts.online,
        });

  return (
    <div className="flex flex-col gap-5">
      <SubHeaderStrip
        title={t('nodes.title')}
        freshness={freshness}
        actions={
          inv.canMutate ? (
            <Button
              variant="primary"
              size="md"
              leftIcon={<Plus size={16} />}
              onClick={() => inv.setAddOpen(true)}
            >
              {t('nodes.addNode')}
            </Button>
          ) : undefined
        }
      />

      <NodesTable
        nodes={inv.filteredNodes}
        loading={inv.nodesQuery.isLoading}
        error={inv.nodesQuery.error instanceof Error ? inv.nodesQuery.error.message : null}
        onRetry={() => void inv.nodesQuery.refetch()}
        counts={inv.counts}
        filter={inv.filter}
        onFilterChange={inv.setFilter}
        coreFilter={inv.coreFilter}
        onCoreFilterChange={inv.setCoreFilter}
        search={inv.search}
        onSearchChange={inv.setSearch}
        isFiltered={inv.isFiltered}
        onClearFilters={inv.clearFilters}
        onAddNode={() => inv.setAddOpen(true)}
        pendingActionNodeId={inv.pendingActionNodeId}
        onSync={inv.syncNode}
        onEdit={inv.canMutate ? setEditingNode : undefined}
        onRestart={inv.setRestartTarget}
        onToggleEnabled={inv.toggleEnabled}
        onDelete={inv.setDeleteTarget}
        onMakeMirror={inv.canMutate ? setMirrorTargetNode : undefined}
        canMutate={inv.canMutate}
        renderPendingBadge={(node) =>
          pendingNodeIds.has(node.id) ? (
            <span data-testid={`node-pending-badge-${node.id}`} className="inline-flex">
              <StatusBadge variant="drifted" label={t('nodes.pendingApplyBadge')} size="sm" />
            </span>
          ) : null
        }
        renderMirrorBadge={(node) => {
          const summary = mirrorSummaryByNode[node.id];
          if (!summary || summary.total === 0) return null;
          return (
            <Link
              to="/subscriptions"
              search={{ tab: 'mirrors' }}
              onClick={(event) => event.stopPropagation()}
              className="inline-flex rounded-sm hover:opacity-85"
            >
              <NodeMirrorIndicator summary={summary} />
            </Link>
          );
        }}
        renderIpBadges={(node) => {
          if (!node.ipv4_drift && !node.ipv6_drift) return null;
          return (
            <Link
              to="/nodes/$id"
              params={{ id: String(node.id) }}
              onClick={(event) => event.stopPropagation()}
              data-testid={`node-ip-drift-badge-${node.id}`}
              className="inline-flex rounded-sm hover:opacity-85"
            >
              <StatusBadge variant="drifted" label={t('nodes.ipBadges.ipDriftChip')} size="sm" />
            </Link>
          );
        }}
        getExtraErrors={(node) => {
          const summary = ipSummary.nodeSummaryById.get(node.id);
          if (!summary || !summary.hasFailure) return [];
          const families = summary.failingChecks.map((c) => c.family.toUpperCase()).join(', ');
          const details = summary.failingChecks
            .map((c) => {
              const rawDetail = c.detail || t('ip.checks.statusFailed');
              const localizedDetail =
                lang === 'ru' ? rawDetail.replace(/(\d+)\s*ms\b/g, `$1 ${t('common.unitMs')}`) : rawDetail;
              return `${c.family.toUpperCase()} ${formatHostPort(c.ip, c.port) || '—'} — ${localizedDetail}`;
            })
            .join('\n');
          return [
            {
              id: 'ip-probe',
              title: t('nodes.nodeIpProbeErrorTitle', { families }),
              message: details,
              actionLink: {
                label: t('nodes.nodeIpProbeInspectLink'),
                to: `/nodes/${node.id}`,
              },
            },
          ];
        }}
      />

      <AddNodeDrawer open={inv.addOpen} onOpenChange={inv.setAddOpen} />

      {editingNode ? (
        <EditNodeDrawer
          open={Boolean(editingNode)}
          onOpenChange={(next) => {
            if (!next) setEditingNode(null);
          }}
          node={editingNode}
        />
      ) : null}

      <MirrorFormDrawer
        open={Boolean(mirrorTargetNode)}
        onOpenChange={(next) => {
          if (!next) setMirrorTargetNode(null);
        }}
        editingMirror={null}
        defaultNodeId={mirrorTargetNode?.id}
        nodes={mirrorTargetNode ? [mirrorTargetNode] : []}
      />

      <ConfirmDialog
        open={Boolean(inv.restartTarget)}
        onOpenChange={(next) => {
          if (!next) inv.setRestartTarget(null);
        }}
        variant="destructive"
        title={
          inv.restartTarget
            ? t('nodes.dialogs.restartTitle', { name: inv.restartTarget.name })
            : t('nodes.dialogs.restartFallbackTitle')
        }
        description={t('nodes.dialogs.restartDescription')}
        confirmLabel={t('nodes.restartCore')}
        loading={inv.restartPending}
        onConfirm={inv.confirmRestart}
      />

      <ConfirmDialog
        open={Boolean(inv.deleteTarget)}
        onOpenChange={(next) => {
          if (!next) inv.setDeleteTarget(null);
        }}
        variant="destructive"
        title={
          inv.deleteTarget
            ? t('nodes.dialogs.deleteTitle', { name: inv.deleteTarget.name })
            : t('nodes.dialogs.deleteFallbackTitle')
        }
        description={t('nodes.dialogs.deleteDescription')}
        confirmLabel={t('nodes.deleteNode')}
        loading={inv.deletePending}
        onConfirm={inv.confirmDelete}
      />

      <ConfirmDialog
        open={Boolean(inv.conflictDialog)}
        onOpenChange={(next) => {
          if (!next) inv.setConflictDialog(null);
        }}
        variant="conflict-409"
        title={inv.conflictDialog?.title ?? t('nodes.dialogs.conflictFallbackTitle')}
        description={inv.conflictDialog?.description ?? ''}
        blockingItemsHeading={inv.conflictDialog?.blockingItemsHeading ?? t('common.dialog.blockingDeletion')}
        blockingItems={inv.conflictDialog?.blockingItems}
        confirmLabel={t('nodes.dialogs.close')}
        closeLabel={t('common.dialog.closeAria')}
      />
    </div>
  );
}
