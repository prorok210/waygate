import type { Schemas } from '@/api/types';
import { Button, Dialog, InlineAlertBanner, Pill, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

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
  const nodes = Array.isArray(pending?.nodes) ? pending.nodes : [];
  const hasNodes = nodes.length > 0;
  const showLoading = loading && !hasNodes;
  const hasDisruptive = (pending?.disruptive_count ?? 0) > 0;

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
                        <StatusBadge variant={node.core_type} size="sm" />
                      </div>
                      <StatusBadge
                        variant={node.disruptive ? 'drifted' : 'in_sync'}
                        size="sm"
                        label={t(getRestartModeLabelKey(node.restart_mode))}
                      />
                    </div>

                    <div className="flex flex-wrap items-center gap-2 pl-7 text-[0.75rem] text-fg-secondary">
                      {node.reason === 'observed_drift' ? (
                        <StatusBadge variant="drifted" size="sm" label={t(getReasonLabelKey(node.reason))} />
                      ) : (
                        <span>{t(getReasonLabelKey(node.reason))}</span>
                      )}
                    </div>

                    {node.last_error ? (
                      <div className="pl-7 text-[0.75rem] break-words text-crit">
                        {t('cluster.applyModal.previousErrorLabel', { error: node.last_error })}
                      </div>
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
