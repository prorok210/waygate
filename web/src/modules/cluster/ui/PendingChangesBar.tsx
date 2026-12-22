import type { ClusterPendingChangesResponse } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Pill, StatusWarn } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';

export interface PendingChangesBarProps {
  pending: ClusterPendingChangesResponse | null | undefined;
  applying?: boolean;
  onOpenModal: () => void;
  className?: string;
}

const MAX_VISIBLE_CHIPS = 3;

export function PendingChangesBar({
  pending,
  applying = false,
  onOpenModal,
  className,
}: PendingChangesBarProps) {
  const { t } = useI18n();
  const plural = usePlural();

  if (!pending?.has_pending || pending.pending_count <= 0) {
    return null;
  }

  const count = pending.pending_count;
  const disruptive = pending.disruptive_count;
  const summaryText =
    disruptive > 0
      ? plural(
          count,
          {
            one: t('cluster.pendingBar.summaryDisruptive'),
            few: t('cluster.pendingBar.summaryDisruptiveFew'),
            many: t('cluster.pendingBar.summaryDisruptivePlural'),
            other: t('cluster.pendingBar.summaryDisruptivePlural'),
          },
          { disruptive },
        )
      : plural(count, {
          one: t('cluster.pendingBar.summaryGraceful'),
          few: t('cluster.pendingBar.summaryGracefulFew'),
          many: t('cluster.pendingBar.summaryGracefulPlural'),
          other: t('cluster.pendingBar.summaryGracefulPlural'),
        });

  const nodes = Array.isArray(pending?.nodes) ? pending.nodes : [];
  const visibleNodes = nodes.slice(0, MAX_VISIBLE_CHIPS);
  const overflowCount = Math.max(0, nodes.length - visibleNodes.length);

  return (
    <div className={cn('sticky top-14 z-30 w-full px-4 pt-2 sm:px-6', className)}>
      <div
        role="status"
        aria-live="polite"
        data-testid="pending-changes-bar"
        className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline border-l-[3px] border-l-warn bg-warn-tint px-4 py-2.5 text-fg shadow-card"
      >
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2.5">
          <span className="inline-flex shrink-0 items-center text-warn" aria-hidden="true">
            <StatusWarn size={16} />
          </span>
          <div className="flex min-w-0 flex-col gap-0.5 sm:flex-row sm:flex-wrap sm:items-center sm:gap-2">
            <span className="type-table font-semibold text-fg">{t('cluster.pendingBar.title')}</span>
            <span className="type-table text-fg-secondary">{summaryText}</span>
          </div>
          {visibleNodes.length > 0 ? (
            <div className="flex flex-wrap items-center gap-1.5">
              {visibleNodes.map((node) => (
                <Pill
                  key={node.node_id}
                  size="xs"
                  translate="no"
                  className={cn(
                    'border bg-surface/80 text-fg',
                    node.last_error ? 'border-crit/40 text-crit' : 'border-line-hairline',
                  )}
                >
                  {node.node_name}
                </Pill>
              ))}
              {overflowCount > 0 ? (
                <Pill size="xs" className="border border-line-hairline bg-surface/70 text-fg-secondary">
                  {t('cluster.pendingBar.moreNodes', { count: overflowCount })}
                </Pill>
              ) : null}
            </div>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <Button
            variant="primary"
            size="sm"
            loading={applying}
            data-testid="pending-changes-open-modal"
            onClick={onOpenModal}
          >
            {t('cluster.pendingBar.reviewApply')}
          </Button>
        </div>
      </div>
    </div>
  );
}
