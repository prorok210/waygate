import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatRelativeTime } from '@/common/format';
import { InlineAlertBanner, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { classifyAuditActionTone } from '@/modules/audit';
import { handleCardSurfaceClick } from './cardInteraction';

export interface RecentAuditCardProps {
  entries: readonly Schemas['AuditDTO'][];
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
  const { t, lang } = useI18n();
  const navigate = useNavigate();

  return (
    <section
      aria-label={t('overview.recentAudit.title')}
      onClick={(event) => handleCardSurfaceClick(event, () => void navigate({ to: '/audit' }))}
      className={cn(
        'waygate-card flex cursor-pointer flex-col justify-between overflow-hidden rounded-lg border border-line-hairline bg-surface transition-[border-color,box-shadow] duration-150 ease-out hover:border-accent-signal/45 hover:shadow-card-hover',
        className,
      )}
    >
      <div className="flex flex-col">
        <div className="flex items-center justify-between gap-2 border-b border-line-divider px-4 py-3">
          <h2 className="type-heading text-fg">
            <Link
              to="/audit"
              className="rounded-sm transition-colors duration-150 hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {t('overview.recentAudit.title')}
            </Link>
          </h2>
        </div>

        {loading ? (
          <div className="flex flex-col gap-2 px-5 py-4">
            <Skeleton variant="row" className="h-10" />
            <Skeleton variant="row" className="h-10" />
            <Skeleton variant="row" className="h-10" />
          </div>
        ) : error ? (
          <div className="px-5 py-4">
            <InlineAlertBanner
              severity="error"
              message={error}
              action={onRetry ? { label: t('overview.retry'), onClick: onRetry } : undefined}
            />
          </div>
        ) : entries.length === 0 ? (
          <div className="mx-5 my-4 flex min-h-[110px] flex-col items-center justify-center rounded-md bg-input/60 p-4 text-center">
            <p className="type-meta text-fg-secondary">{t('overview.recentAudit.empty')}</p>
          </div>
        ) : (
          <ul className="divide-y divide-line-divider">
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
                  className="flex flex-col gap-1 px-4 py-2.5 transition-colors duration-150 hover:bg-elevated/40"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <StatusBadge tone={tone} label={entry.action} size="sm" className="max-w-full" />
                    <span className="type-meta shrink-0 text-fg-muted tabular-nums">
                      {formatRelativeTime(entry.created_at, undefined, lang)}
                    </span>
                  </div>
                  <div className="flex items-center justify-between gap-2 text-[0.75rem]">
                    <span translate="no" title={entry.actor} className="type-table truncate text-fg">
                      {entry.actor}
                    </span>
                    {target ? (
                      <span translate="no" title={target} className="type-mono-sm truncate text-fg-secondary">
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

      <div className="border-t border-line-divider bg-capsule/40 px-4 py-2.5">
        <Link
          to="/audit"
          onClick={(event) => event.stopPropagation()}
          className="waygate-touch-target inline-flex min-h-9 items-center text-[0.75rem] font-medium text-accent-signal hover:underline md:min-h-0"
        >
          {t('overview.recentAudit.viewAll')}
        </Link>
      </div>
    </section>
  );
}
