import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { NodeDTO } from '@/api/types';
import { Button, ConfirmDialog, Plus, SubHeaderStrip } from '@/common/ui';
import { useI18n } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import {
  MirrorFormDrawer,
  NodeMirrorIndicator,
  mirrorsQueries,
  summarizeMirrorsByNode,
} from '@/modules/mirrors';
import { AddNodeDrawer, NodesTable, useNodesInventory } from '@/modules/nodes';

export function NodesPage() {
  const { t } = useI18n();
  const [mirrorTargetNode, setMirrorTargetNode] = useState<NodeDTO | null>(null);
  const chainsQuery = useQuery(chainsQueries.list());
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const inv = useNodesInventory(chainsQuery.data?.items ?? []);
  const mirrorSummaryByNode = useMemo(
    () => summarizeMirrorsByNode(mirrorsQuery.data?.items ?? []),
    [mirrorsQuery.data?.items],
  );

  const freshness =
    inv.counts.attention > 0
      ? t('nodes.freshnessWithAttention', {
          total: inv.counts.total,
          online: inv.counts.online,
          attention: inv.counts.attention,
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
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => inv.setAddOpen(true)}
          >
            {t('nodes.addNode')}
          </Button>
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
        onRestart={inv.setRestartTarget}
        onToggleEnabled={inv.toggleEnabled}
        onDelete={inv.setDeleteTarget}
        onMakeMirror={setMirrorTargetNode}
        renderMirrorBadge={(node) => {
          const summary = mirrorSummaryByNode[node.id];
          if (!summary || summary.total === 0) return null;
          return (
            <Link
              to="/subscriptions"
              search={{ tab: 'mirrors' }}
              onClick={(event) => event.stopPropagation()}
              className="inline-flex rounded-full hover:opacity-85"
            >
              <NodeMirrorIndicator summary={summary} />
            </Link>
          );
        }}
      />

      <AddNodeDrawer open={inv.addOpen} onOpenChange={inv.setAddOpen} />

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
