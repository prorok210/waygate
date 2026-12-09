import { useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { NodeDTO } from '@/api/types';
import {
  Button,
  ConfirmDialog,
  LiveDot,
  Plus,
  Probe,
  StatusBadge,
  SubHeaderStrip,
  useToast,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { chainsQueries } from '@/modules/chains';
import { extractIpApiError, ipApi, ipKeys, ipQueries, summarizeClusterIPStatus } from '@/modules/ip';
import {
  MirrorFormDrawer,
  NodeMirrorIndicator,
  mirrorsQueries,
  summarizeMirrorsByNode,
} from '@/modules/mirrors';
import { AddNodeDrawer, NodesTable, nodesKeys, useNodesInventory } from '@/modules/nodes';

export function NodesPage() {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const [mirrorTargetNode, setMirrorTargetNode] = useState<NodeDTO | null>(null);
  const chainsQuery = useQuery(chainsQueries.list());
  const mirrorsQuery = useQuery(mirrorsQueries.list());
  const ipChecksQuery = useQuery(ipQueries.checks({ limit: 200 }));
  const ipRotationsQuery = useQuery(ipQueries.rotations({ limit: 50 }));
  const inv = useNodesInventory(chainsQuery.data?.items ?? []);
  const mirrorSummaryByNode = useMemo(
    () => summarizeMirrorsByNode(mirrorsQuery.data?.items ?? []),
    [mirrorsQuery.data?.items],
  );
  const ipSummary = useMemo(
    () => summarizeClusterIPStatus(ipChecksQuery.data?.items ?? [], ipRotationsQuery.data?.items ?? []),
    [ipChecksQuery.data?.items, ipRotationsQuery.data?.items],
  );

  const runIpChecksMutation = useMutation({
    mutationFn: () => ipApi.runChecks({}),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: ipKeys.all() });
      void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
      const items = res.items;
      const failedCount = items.filter((item) => !item.ok).length;
      if (items.length === 0) {
        toast({
          severity: 'info',
          title: t('ip.toasts.checksZeroTitle'),
          description: t('ip.toasts.checksZeroDesc'),
        });
      } else if (failedCount > 0) {
        toast({
          severity: 'warning',
          title: t('ip.toasts.checksDoneTitle', { count: items.length }),
          description: t('ip.toasts.checksFailedDesc', { failed: failedCount }),
        });
      } else {
        toast({
          severity: 'success',
          title: t('ip.toasts.checksDoneTitle', { count: items.length }),
          description: t('ip.toasts.checksAllOkDesc'),
        });
      }
    },
    onError: (err) => {
      const parsed = extractIpApiError(err);
      toast({
        severity: 'error',
        title: t('ip.toasts.checksErrorTitle'),
        description: parsed.message,
      });
    },
  });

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
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="md"
              leftIcon={<Probe size={15} />}
              loading={runIpChecksMutation.isPending}
              onClick={() => runIpChecksMutation.mutate()}
            >
              {t('nodes.runIpChecks')}
            </Button>
            <Button
              variant="primary"
              size="md"
              leftIcon={<Plus size={16} />}
              onClick={() => inv.setAddOpen(true)}
            >
              {t('nodes.addNode')}
            </Button>
          </div>
        }
      />

      {ipSummary.totalLatestChecks > 0 || ipSummary.activeRotations.length > 0 ? (
        <section
          aria-label={t('nodes.ipShowcase.ariaLabel')}
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-capsule/60 px-5 py-2.5"
        >
          <div className="flex flex-wrap items-center gap-3">
            <span className="type-header text-fg-secondary">{t('nodes.ipShowcase.title')}</span>
            {ipSummary.totalLatestChecks > 0 ? (
              <span
                className={
                  ipSummary.failingLatestChecks > 0
                    ? 'inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-crit'
                    : 'inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-ok'
                }
              >
                <LiveDot
                  tone={ipSummary.failingLatestChecks > 0 ? 'crit' : 'ok'}
                  live={ipSummary.failingLatestChecks === 0}
                  size="sm"
                />
                <span>
                  {t('nodes.ipShowcase.healthCount', {
                    ok: ipSummary.passingLatestChecks,
                    total: ipSummary.totalLatestChecks,
                  })}
                </span>
              </span>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-1.5">
            {ipSummary.activeRotations.map((rot) => (
              <Link
                key={`rot-${rot.id}`}
                to={`/nodes/${rot.node_id}`}
                search={{ tab: 'ip', rotation: String(rot.id) }}
                className="inline-flex rounded-sm hover:opacity-85"
              >
                <StatusBadge
                  variant={rot.state}
                  label={`${rot.node_name || t('ip.checks.nodeFallback', { id: rot.node_id })} · ${t('nodes.ipBadges.rotationChip', { id: rot.id, state: statusLabel(rot.state) })}`}
                  size="sm"
                />
              </Link>
            ))}

            {ipSummary.failingNodes.map((failing) => (
              <Link
                key={`fail-${failing.nodeId}`}
                to={`/nodes/${failing.nodeId}`}
                search={{ tab: 'ip' }}
                className="inline-flex rounded-sm hover:opacity-85"
              >
                <StatusBadge
                  variant="failed"
                  label={`${failing.nodeName} · ${t('nodes.ipBadges.failingChip')}`}
                  size="sm"
                />
              </Link>
            ))}
          </div>
        </section>
      ) : null}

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
              className="inline-flex rounded-sm hover:opacity-85"
            >
              <NodeMirrorIndicator summary={summary} />
            </Link>
          );
        }}
        renderIpBadges={(node) => {
          const summary = ipSummary.nodeSummaryById.get(node.id);
          if (!summary || (!summary.activeRotation && !summary.hasFailure)) return null;
          return (
            <>
              {summary.activeRotation ? (
                <Link
                  to={`/nodes/${node.id}`}
                  search={{ tab: 'ip', rotation: String(summary.activeRotation.id) }}
                  onClick={(event) => event.stopPropagation()}
                  className="inline-flex rounded-sm hover:opacity-85"
                >
                  <StatusBadge
                    variant={summary.activeRotation.state}
                    label={t('nodes.ipBadges.rotationChip', {
                      id: summary.activeRotation.id,
                      state: statusLabel(summary.activeRotation.state),
                    })}
                    size="sm"
                  />
                </Link>
              ) : null}
              {summary.hasFailure ? (
                <Link
                  to={`/nodes/${node.id}`}
                  search={{ tab: 'ip' }}
                  title={t('nodes.ipBadges.failingTitle', {
                    families: summary.failingChecks.map((c) => c.family.toUpperCase()).join(', '),
                  })}
                  onClick={(event) => event.stopPropagation()}
                  className="inline-flex rounded-sm hover:opacity-85"
                >
                  <StatusBadge variant="failed" label={t('nodes.ipBadges.failingChip')} size="sm" />
                </Link>
              ) : null}
            </>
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
