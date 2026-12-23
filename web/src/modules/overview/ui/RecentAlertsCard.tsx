import { Link, useNavigate } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatRelativeTime, formatUtcTime } from '@/common/format';
import { Button, StatusBadge, StatusCrit, StatusOk } from '@/common/ui';
import { useI18n, usePlural, useStatusLabel } from '@/i18n';
import { findMatchingMute, formatMuteUntilShort } from '@/modules/alerts';
import { handleCardSurfaceClick } from './cardInteraction';

export interface RecentAlertsCardProps {
  firingEvents: readonly Schemas['AlertEventDTO'][];
  resolvedEvents: readonly Schemas['AlertEventDTO'][];
  activeMutes: readonly Schemas['AlertMuteDTO'][];
  mutedAlertIds: ReadonlySet<number>;
  mutingAlertId: number | null;
  washedAlertIds: ReadonlySet<number>;
  reducedMotion: boolean;
  totalNodesCount: number;
  needsAttentionCount: number;
  unmutedFiringCount: number;
  onMuteAlert1h: (ev: Schemas['AlertEventDTO']) => void;
  canMutate?: boolean;
  className?: string;
}

const MAX_DISPLAYED_EVENTS = 6;

export function RecentAlertsCard({
  firingEvents,
  resolvedEvents,
  activeMutes,
  mutedAlertIds,
  mutingAlertId,
  washedAlertIds,
  reducedMotion,
  totalNodesCount,
  needsAttentionCount,
  unmutedFiringCount,
  onMuteAlert1h,
  canMutate = true,
  className,
}: RecentAlertsCardProps) {
  const { t, lang } = useI18n();
  const plural = usePlural();
  const statusLabel = useStatusLabel();
  const navigate = useNavigate();

  const orderedEvents = [...firingEvents, ...resolvedEvents].slice(0, MAX_DISPLAYED_EVENTS);
  const emptyAllClearSub = plural(totalNodesCount, {
    one: t('overview.recentAlerts.emptyAllClearSubOne'),
    few: t('overview.recentAlerts.emptyAllClearSubFew'),
    many: t('overview.recentAlerts.emptyAllClearSubMany'),
    other: t('overview.recentAlerts.emptyAllClearSubMany'),
  });
  const emptyWithAttention = plural(needsAttentionCount, {
    one: t('overview.recentAlerts.emptyWithAttentionOne'),
    few: t('overview.recentAlerts.emptyWithAttentionFew'),
    many: t('overview.recentAlerts.emptyWithAttentionMany'),
    other: t('overview.recentAlerts.emptyWithAttentionMany'),
  });

  return (
    <section
      aria-label={t('overview.recentAlerts.title')}
      onClick={(event) =>
        handleCardSurfaceClick(event, () => void navigate({ to: '/alerts', search: { tab: 'events' } }))
      }
      className={cn(
        'waygate-card flex cursor-pointer flex-col justify-between overflow-hidden rounded-lg border border-line-hairline bg-surface transition-[border-color,box-shadow] duration-150 ease-out hover:border-accent-signal/45 hover:shadow-card-hover',
        className,
      )}
    >
      <div className="flex flex-col">
        <div className="flex items-center justify-between gap-2 border-b border-line-divider px-4 py-3">
          <h2 className="type-heading text-fg">
            <Link
              to="/alerts"
              search={{ tab: 'events' }}
              className="rounded-sm transition-colors duration-150 hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {t('overview.recentAlerts.title')}
            </Link>
          </h2>
        </div>

        {orderedEvents.length === 0 ? (
          needsAttentionCount > 0 ? (
            <div className="mx-5 my-4 flex min-h-[120px] flex-col items-center justify-center gap-2 rounded-md border-l-2 border-l-crit bg-crit-tint/40 p-4 text-center">
              <StatusCrit size={18} className="text-crit" />
              <p className="type-table text-fg">{emptyWithAttention}</p>
              <p className="type-meta text-fg-secondary">
                {t('overview.recentAlerts.emptyWithAttentionSub')}
              </p>
            </div>
          ) : (
            <div className="mx-5 my-4 flex min-h-[120px] flex-col items-center justify-center gap-2 rounded-md bg-input/60 p-4 text-center">
              <StatusOk size={18} className="text-ok" />
              <p className="type-table text-fg">{t('overview.recentAlerts.emptyAllClear')}</p>
              <p className="type-meta text-fg-secondary">{emptyAllClearSub}</p>
            </div>
          )
        ) : (
          <div className="divide-y divide-line-divider">
            {orderedEvents.map((ev) => {
              const isFiring = ev.state === 'firing';
              const canMute = ev.rule_id !== null || ev.node_id !== null;
              const matchingMute = isFiring ? findMatchingMute(ev, activeMutes) : undefined;
              const isMuted = Boolean(matchingMute) || (isFiring && mutedAlertIds.has(ev.id));
              const mutedUntilShort = matchingMute ? formatMuteUntilShort(matchingMute) : null;
              const mutedLabel = matchingMute
                ? mutedUntilShort
                  ? t('overview.recentAlerts.mutedUntil', { time: mutedUntilShort })
                  : t('overview.recentAlerts.mutedUntilResolved')
                : t('overview.recentAlerts.muted1h');

              const metaIp = ev.meta?.remote_ip || ev.meta?.ip || '';
              const timeLabel = isFiring
                ? formatUtcTime(ev.fired_at)
                : formatRelativeTime(ev.resolved_at ?? ev.fired_at, undefined, lang);
              const targetParts = [ev.node_name || t('overview.recentAlerts.globalTarget'), metaIp].filter(
                Boolean,
              );

              return (
                <div
                  key={ev.id}
                  data-testid={`alert-row-${ev.id}`}
                  data-state={ev.state}
                  className={cn(
                    'relative flex flex-col gap-1.5 px-4 py-2.5 transition-colors duration-150 hover:bg-elevated/40',
                    !reducedMotion && washedAlertIds.has(ev.id) && 'animate-row-wash',
                  )}
                >
                  {isFiring && !isMuted ? (
                    <span
                      aria-hidden="true"
                      className={cn(
                        'pointer-events-none absolute inset-y-0 left-0 w-0.5',
                        ev.severity === 'critical' ? 'bg-crit/75' : 'bg-warn/75',
                      )}
                    />
                  ) : null}
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-2">
                      {isFiring ? (
                        <StatusBadge
                          variant={
                            ev.severity === 'critical'
                              ? 'critical'
                              : ev.severity === 'warning'
                                ? 'warning'
                                : 'info'
                          }
                          label={statusLabel(
                            ev.severity === 'critical'
                              ? 'critical'
                              : ev.severity === 'warning'
                                ? 'warning'
                                : 'info',
                          )}
                          size="sm"
                        />
                      ) : (
                        <StatusBadge variant="resolved" label={statusLabel('resolved')} size="sm" />
                      )}
                      <span className="type-meta whitespace-nowrap text-fg-muted tabular-nums">
                        {timeLabel}
                      </span>
                    </div>

                    <div className="shrink-0">
                      {isFiring ? (
                        isMuted ? (
                          <StatusBadge variant="muted" size="sm" label={mutedLabel} />
                        ) : canMutate ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            className="whitespace-nowrap"
                            loading={mutingAlertId === ev.id}
                            disabled={!canMute || mutingAlertId === ev.id}
                            title={
                              canMute
                                ? t('overview.recentAlerts.mute1hTitle')
                                : t('overview.recentAlerts.muteDisabledTitle')
                            }
                            onClick={(event) => {
                              event.stopPropagation();
                              onMuteAlert1h(ev);
                            }}
                          >
                            {t('overview.recentAlerts.mute1h')}
                          </Button>
                        ) : null
                      ) : (
                        <Link
                          to="/alerts"
                          search={{ tab: 'events', event: String(ev.id) }}
                          onClick={(event) => event.stopPropagation()}
                          className="waygate-touch-target inline-flex h-9 items-center rounded-sm px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap text-fg-secondary transition-colors duration-150 ease-out hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring md:h-7"
                        >
                          {t('overview.recentAlerts.inspect')}
                        </Link>
                      )}
                    </div>
                  </div>

                  <div className="flex min-w-0 flex-col gap-0.5">
                    <span translate="no" title={ev.rule_name} className="type-table break-words text-fg">
                      {ev.rule_name}
                    </span>
                    <span
                      title={targetParts.join(' · ')}
                      className="type-meta break-words text-fg-secondary tabular-nums"
                    >
                      {targetParts.join(' · ')}
                    </span>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line-divider bg-capsule/40 px-4 py-2.5">
        <span className="type-meta text-fg-muted tabular-nums">
          {t('overview.recentAlerts.footerSummary', {
            firing: unmutedFiringCount,
            resolved: resolvedEvents.length,
          })}
        </span>
        <Link
          to="/alerts"
          search={{ tab: 'events' }}
          onClick={(event) => event.stopPropagation()}
          className="waygate-touch-target inline-flex min-h-9 shrink-0 items-center text-[0.75rem] font-medium whitespace-nowrap text-accent-signal hover:underline md:min-h-0"
        >
          {t('overview.recentAlerts.viewAll')}
        </Link>
      </div>
    </section>
  );
}
