import { Link } from 'react-router-dom';
import type { AuditDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatRelativeTime } from '@/common/format';
import { ArrowUpRight, BentoDrillButton, InlineAlertBanner, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { classifyAuditActionTone } from '@/modules/audit';

export interface RecentAuditCardProps {
  entries: readonly AuditDTO[];
  loading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  className?: string;
}

export function RecentAuditCard({
  entries,
  loading = false,
  error = null,
  onRetry,
  className,
}: RecentAuditCardProps) {
  const { t } = useI18n();

  return (
    <section
      aria-label={t('overview.recentAudit.title')}
      className={cn(
        'waygate-card flex flex-col justify-between gap-3 rounded-lg border border-line-hairline bg-surface p-4',
        className,
      )}
    >
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="type-heading text-fg">{t('overview.recentAudit.title')}</h2>
          <BentoDrillButton to="/audit" aria-label={t('overview.drillAudit')} />
        </div>

        {loading ? (
          <div className="flex flex-col gap-2">
            <Skeleton variant="row" className="h-12" />
            <Skeleton variant="row" className="h-12" />
            <Skeleton variant="row" className="h-12" />
          </div>
        ) : error ? (
          <InlineAlertBanner
            severity="error"
            message={error}
            action={onRetry ? { label: t('overview.retry'), onClick: onRetry } : undefined}
          />
        ) : entries.length === 0 ? (
          <div className="flex min-h-[140px] flex-col items-center justify-center rounded-md border border-line-divider bg-input p-5 text-center">
            <p className="type-meta text-fg-secondary">{t('overview.recentAudit.empty')}</p>
          </div>
        ) : (
          <ul className="flex flex-col gap-2">
            {entries.slice(0, 5).map((entry) => {
              const tone = classifyAuditActionTone(entry.action);
              const target = entry.target_kind
                ? entry.target_id
                  ? `${entry.target_kind}:${entry.target_id}`
                  : entry.target_kind
                : '';

              return (
                <li
                  key={entry.id}
                  data-testid={`audit-activity-row-${entry.id}`}
                  className="flex flex-col gap-1.5 rounded-md border border-line-divider bg-elevated px-3 py-2"
                >
                  <div className="flex items-center justify-between gap-2">
                    <StatusBadge tone={tone} label={entry.action} size="sm" />
                    <span className="type-mono-sm shrink-0 text-fg-muted">
                      {formatRelativeTime(entry.created_at)}
                    </span>
                  </div>
                  <div className="flex items-center justify-between gap-2 text-[0.75rem]">
                    <span translate="no" className="type-mono-sm truncate text-fg">
                      {entry.actor}
                    </span>
                    {target ? (
                      <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                        {target}
                      </span>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <div className="border-t border-line-divider pt-2">
        <Link
          to="/audit"
          className="waygate-touch-target inline-flex items-center gap-1 text-[0.75rem] font-medium text-accent-signal hover:underline"
        >
          <span>{t('overview.recentAudit.viewAll')}</span>
          <ArrowUpRight size={13} aria-hidden="true" />
        </Link>
      </div>
    </section>
  );
}
