import { useContext, useState } from 'react';
import { QueryClientContext } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Chevron, Dialog, InlineAlertBanner, Pill, Skeleton, StatusBadge } from '@/common/ui';
import { type TranslateFn, useI18n } from '@/i18n';
import { PendingNodeDiffPreview } from './PendingNodeDiffPreview';

export interface ApplyChangesModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pending: Schemas['ClusterPendingChangesResponse'] | null | undefined;
  loading?: boolean;
  applying: boolean;
  applyError: string | null;
  onConfirmApply: () => void;
}

function getRestartModeLabelKey(mode: Schemas['ClusterPendingNodeDTO']['restart_mode']) {
  switch (mode) {
    case 'restart':
      return 'cluster.applyModal.restartMode.restart' as const;
    case 'reload_disruptive':
      return 'cluster.applyModal.restartMode.reload_disruptive' as const;
    case 'reload_graceful':
      return 'cluster.applyModal.restartMode.reload_graceful' as const;
  }
}

function getReasonLabelKey(reason: Schemas['ClusterPendingNodeDTO']['reason']) {
  switch (reason) {
    case 'not_applied':
      return 'cluster.applyModal.reason.not_applied' as const;
    case 'observed_drift':
      return 'cluster.applyModal.reason.observed_drift' as const;
    case 'config_changed':
      return 'cluster.applyModal.reason.config_changed' as const;
  }
}

function getCoreTypeLabel(coreType: string, t: TranslateFn) {
  switch (coreType) {
    case 'xray':
      return t('nodes.coreStatus.xrayName');
    case 'haproxy':
      return t('nodes.coreStatus.haproxyShort');
    case 'singbox':
      return t('nodes.coreStatus.singboxName');
    case 'none':
      return t('nodes.coreStatus.noneName');
    default:
      return coreType || t('common.unknown');
  }
}

export function ApplyChangesModal({
  open,
  onOpenChange,
  pending,
  loading = false,
  applying,
  applyError,
  onConfirmApply,
}: ApplyChangesModalProps) {
  const { t } = useI18n();
  const queryClient = useContext(QueryClientContext);
  const [expandedNodeIds, setExpandedNodeIds] = useState<Set<number>>(() => new Set());
  const nodes = Array.isArray(pending?.nodes) ? pending.nodes : [];
  const hasNodes = nodes.length > 0;
  const showLoading = loading && !hasNodes;
  const hasDisruptive = (pending?.disruptive_count ?? 0) > 0;

  const toggleExpanded = (nodeId: number) => {
    setExpandedNodeIds((prev) => {
      const next = new Set(prev);
      if (next.has(nodeId)) next.delete(nodeId);
      else next.add(nodeId);
      return next;
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (applying && !nextOpen) return;
        onOpenChange(nextOpen);
      }}
      size="lg"
      title={t('cluster.applyModal.title')}
      description={t('cluster.applyModal.description')}
      footer={
        <>
          <Button
            variant="ghost"
            size="md"
            disabled={applying}
            data-testid="apply-changes-cancel-btn"
            onClick={() => onOpenChange(false)}
          >
            {t('cluster.applyModal.cancel')}
          </Button>
          <Button
            variant="primary"
            size="md"
            loading={applying}
            disabled={!hasNodes || applying || showLoading}
            data-testid="apply-changes-confirm-btn"
            onClick={onConfirmApply}
          >
            {applying
              ? t('cluster.applyModal.applying')
              : hasDisruptive
                ? t('cluster.applyModal.confirm')
                : t('cluster.applyModal.confirmGraceful')}
          </Button>
        </>
      }
    >
      <div data-testid="apply-changes-modal" className="flex flex-col gap-4">
        {applyError ? (
          <InlineAlertBanner
            severity="error"
            title={t('cluster.applyModal.applyErrorTitle')}
            message={applyError}
          />
        ) : null}

        {showLoading ? (
          <div data-testid="apply-changes-loading" aria-busy="true" className="flex flex-col gap-2.5">
            <Skeleton variant="text" className="h-4 w-48" />
            <Skeleton variant="card" className="h-16 w-full" />
          </div>
        ) : hasNodes ? (
          <>
            <InlineAlertBanner
              severity={hasDisruptive ? 'warning' : 'info'}
              message={
                hasDisruptive
                  ? t('cluster.applyModal.disruptiveWarning')
                  : t('cluster.applyModal.gracefulInfo')
              }
            />

            <div className="flex flex-col gap-2">
              <div className="text-[0.75rem] font-semibold tracking-[0.04em] text-fg-muted uppercase">
                {t('cluster.applyModal.orderCaption', { count: nodes.length })}
              </div>
              <ul className="divide-y divide-line-divider rounded-lg border border-line-hairline bg-surface">
                {nodes.map((node, index) => (
                  <li
                    key={node.node_id}
                    data-testid={`apply-pending-node-${node.node_id}`}
                    className="flex flex-col gap-1.5 px-3.5 py-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        <Pill
                          size="xs"
                          className="border border-line-hairline bg-muted-tint font-mono text-fg-secondary tabular-nums"
                        >
                          {index + 1}
                        </Pill>
                        <span translate="no" className="type-table font-semibold text-fg">
                          {node.node_name}
                        </span>
                        <StatusBadge
                          variant={
                            node.core_type === 'xray' ||
                            node.core_type === 'haproxy' ||
                            node.core_type === 'singbox'
                              ? node.core_type
                              : 'muted'
                          }
                          size="sm"
                          label={getCoreTypeLabel(node.core_type, t)}
                        />
                      </div>
                      <StatusBadge
                        variant={node.disruptive ? 'drifted' : 'in_sync'}
                        size="sm"
                        label={t(getRestartModeLabelKey(node.restart_mode))}
                      />
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 pl-7 text-[0.75rem] text-fg-secondary">
                      <div className="flex flex-wrap items-center gap-2">
                        {node.reason === 'observed_drift' ? (
                          <StatusBadge
                            variant="drifted"
                            size="sm"
                            label={t(getReasonLabelKey(node.reason))}
                          />
                        ) : (
                          <span>{t(getReasonLabelKey(node.reason))}</span>
                        )}
                      </div>
                      {queryClient ? (
                        <button
                          type="button"
                          aria-expanded={expandedNodeIds.has(node.node_id)}
                          data-testid={`apply-diff-toggle-${node.node_id}`}
                          onClick={() => toggleExpanded(node.node_id)}
                          className="waygate-touch-target inline-flex items-center gap-1 rounded-sm px-1.5 py-0.5 text-[0.75rem] font-medium text-accent-signal hover:bg-accent-tint focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                        >
                          <span>
                            {expandedNodeIds.has(node.node_id)
                              ? t('cluster.applyModal.hideDiff')
                              : t('cluster.applyModal.showDiff')}
                          </span>
                          <Chevron
                            size={12}
                            className={cn(
                              'transition-transform duration-150 ease-out',
                              expandedNodeIds.has(node.node_id) && 'rotate-180',
                            )}
                          />
                        </button>
                      ) : null}
                    </div>

                    {node.last_error ? (
                      <div className="pl-7 text-[0.75rem] break-words text-crit">
                        {t('cluster.applyModal.previousErrorLabel', { error: node.last_error })}
                      </div>
                    ) : null}

                    {queryClient && expandedNodeIds.has(node.node_id) ? (
                      <PendingNodeDiffPreview nodeId={node.node_id} onNavigate={() => onOpenChange(false)} />
                    ) : null}
                  </li>
                ))}
              </ul>
            </div>
          </>
        ) : (
          <div className="rounded-lg border border-line-hairline bg-surface px-4 py-6 text-center text-fg-secondary">
            {t('cluster.applyModal.emptyState')}
          </div>
        )}
      </div>
    </Dialog>
  );
}
