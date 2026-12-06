import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { BentoDrillButton, ProportionalBar, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import type { ClusterIPSummary } from '@/modules/ip';

export interface IPHealthCardProps {
  summary: ClusterIPSummary;
  loading?: boolean;
  className?: string;
}

const MAX_ITEMS_SHOWN = 4;

export function IPHealthCard({ summary, loading = false, className }: IPHealthCardProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  const hasFailing = summary.failingNodes.length > 0;
  const hasActive = summary.activeRotations.length > 0;
  const visibleFailing = summary.failingNodes.slice(0, MAX_ITEMS_SHOWN);
  const visibleRotations = summary.activeRotations.slice(0, MAX_ITEMS_SHOWN);

  return (
    <section
      aria-label={t('overview.ipHealth.title')}
      className={cn(
        'waygate-card flex flex-col gap-4 rounded-lg border bg-surface p-4 sm:p-5',
        hasFailing ? 'border-crit/35' : hasActive ? 'border-accent-signal/35' : 'border-line-hairline',
        className,
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('overview.ipHealth.title')}</h2>
          <p className="type-meta text-fg-secondary">{t('overview.ipHealth.subtitle')}</p>
        </div>

        <BentoDrillButton to="/nodes" aria-label={t('overview.drillNodes')} />
      </div>

      {loading && summary.totalLatestChecks === 0 && summary.activeRotations.length === 0 ? (
        <p className="type-body text-fg-muted">{t('common.loading')}</p>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          {/* Reachability ratio */}
          <div className="flex flex-col justify-center rounded-md border border-line-hairline bg-input p-3.5">
            {summary.totalLatestChecks > 0 ? (
              <ProportionalBar
                label={t('overview.ipHealth.reachabilityLabel')}
                percent={summary.healthPct ?? 0}
                countLabel={t('overview.ipHealth.reachabilityCount', {
                  ok: summary.passingLatestChecks,
                  total: summary.totalLatestChecks,
                  pct: summary.healthPct ?? 0,
                })}
                color={summary.failingLatestChecks > 0 ? 'warn' : 'ok'}
              />
            ) : (
              <div className="flex flex-col gap-1">
                <span className="type-header text-fg-muted">{t('overview.ipHealth.reachabilityLabel')}</span>
                <span className="type-meta text-fg-secondary">{t('overview.ipHealth.noChecksYet')}</span>
              </div>
            )}
          </div>

          {/* Failing nodes */}
          <div className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3.5">
            <div className="flex items-center justify-between gap-2">
              <span className="type-header text-fg-secondary">
                {t('overview.ipHealth.failingHeading', { count: summary.failingNodes.length })}
              </span>
              {hasFailing ? (
                <StatusBadge variant="failed" label={String(summary.failingNodes.length)} size="sm" />
              ) : null}
            </div>
            {visibleFailing.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {visibleFailing.map((item) => (
                  <Link
                    key={item.nodeId}
                    to={`/nodes/${item.nodeId}`}
                    search={{ tab: 'ip' }}
                    className="waygate-pill inline-flex h-7 items-center gap-1.5 rounded-full border border-crit/35 bg-crit-tint px-2.5 text-[0.75rem] font-medium text-crit hover:border-crit"
                  >
                    <span translate="no">{item.nodeName}</span>
                    <span className="type-mono-sm uppercase">{item.failingFamilies.join('/')}</span>
                  </Link>
                ))}
                {summary.failingNodes.length > visibleFailing.length ? (
                  <span className="type-mono-sm self-center text-fg-muted">
                    +{summary.failingNodes.length - visibleFailing.length}
                  </span>
                ) : null}
              </div>
            ) : (
              <span className="type-meta text-fg-secondary">
                {summary.totalLatestChecks > 0
                  ? t('overview.ipHealth.allOk')
                  : t('overview.ipHealth.noneShort')}
              </span>
            )}
          </div>

          {/* Active rotations */}
          <div className="flex flex-col gap-2 rounded-md border border-line-hairline bg-input p-3.5">
            <div className="flex items-center justify-between gap-2">
              <span className="type-header text-fg-secondary">
                {t('overview.ipHealth.activeRotationsHeading', {
                  count: summary.activeRotations.length,
                })}
              </span>
              {hasActive ? (
                <StatusBadge
                  variant={summary.activeRotations[0]!.state}
                  label={String(summary.activeRotations.length)}
                  size="sm"
                />
              ) : null}
            </div>
            {visibleRotations.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {visibleRotations.map((rot) => (
                  <Link
                    key={rot.id}
                    to={`/nodes/${rot.node_id}`}
                    search={{ tab: 'ip', rotation: String(rot.id) }}
                    className="waygate-pill inline-flex h-7 items-center gap-1.5 rounded-full border border-accent-signal/35 bg-violet-tint px-2.5 text-[0.75rem] font-medium text-fg hover:border-accent-signal"
                  >
                    <span translate="no" className="num">
                      #{rot.id} · {rot.node_name || `#${rot.node_id}`}
                    </span>
                    <StatusBadge variant={rot.state} label={statusLabel(rot.state)} size="sm" />
                  </Link>
                ))}
              </div>
            ) : (
              <span className="type-meta text-fg-secondary">{t('overview.ipHealth.noActiveRotations')}</span>
            )}
          </div>
        </div>
      )}
    </section>
  );
}
