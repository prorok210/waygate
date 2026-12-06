import { Link, useNavigate } from '@tanstack/react-router';
import type { AlertEventDTO, AlertMuteDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatRelativeTime, formatUtcTime } from '@/common/format';
import { Button, PillLabel, StatusBadge, StatusCrit, StatusOk } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { findMatchingMute, formatMuteUntilShort } from '@/modules/alerts';
import { handleCardSurfaceClick } from './cardInteraction';

export interface RecentAlertsCardProps {
  firingEvents: readonly AlertEventDTO[];
  resolvedEvents: readonly AlertEventDTO[];
  activeMutes: readonly AlertMuteDTO[];
  mutedAlertIds: ReadonlySet<number>;
  mutingAlertId: number | null;
  washedAlertIds: ReadonlySet<number>;
  reducedMotion: boolean;
  totalNodesCount: number;
  needsAttentionCount: number;
  unmutedFiringCount: number;
  onMuteAlert1h: (ev: AlertEventDTO) => void;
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
  className,
}: RecentAlertsCardProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const navigate = useNavigate();

  const orderedEvents = [...firingEvents, ...resolvedEvents].slice(0, MAX_DISPLAYED_EVENTS);
  const nodeUnit = totalNodesCount === 1 ? t('overview.fleetNodeSingular') : t('overview.fleetNodePlural');
  const attentionUnit =
    needsAttentionCount === 1 ? t('overview.fleetNodeSingular') : t('overview.fleetNodePlural');

  return (
    <section
      aria-label={t('overview.recentAlerts.title')}
      onClick={(event) =>
        handleCardSurfaceClick(event, () => void navigate({ to: '/alerts', search: { tab: 'events' } }))
      }
      className={cn(
        'waygate-card flex cursor-pointer flex-col justify-between gap-3 rounded-lg border border-line-hairline bg-surface p-4 transition-[border-color,background-color] duration-150 ease-out hover:border-accent-signal/55 hover:bg-elevated/40',
        className,
      )}
    >
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-2">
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
            <div className="flex min-h-[140px] flex-col items-center justify-center gap-2 rounded-md border border-crit/35 bg-crit-tint p-5 text-center">
              <StatusCrit size={20} className="text-crit" />
              <p className="type-table text-fg">
                {t('overview.recentAlerts.emptyWithAttention', {
                  count: needsAttentionCount,
                  unit: attentionUnit,
                })}
              </p>
              <p className="type-meta text-fg-secondary">
                {t('overview.recentAlerts.emptyWithAttentionSub')}
              </p>
            </div>
          ) : (
            <div className="flex min-h-[140px] flex-col items-center justify-center gap-2 rounded-md border border-ok/30 bg-ok-tint p-5 text-center">
              <StatusOk size={20} className="text-ok" />
              <p className="type-table text-fg">{t('overview.recentAlerts.emptyAllClear')}</p>
              <p className="type-meta text-fg-secondary">
                {t('overview.recentAlerts.emptyAllClearSub', {
                  count: totalNodesCount,
                  unit: nodeUnit,
                })}
              </p>
            </div>
          )
        ) : (
          <div className="flex flex-col gap-2">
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
                : formatRelativeTime(ev.resolved_at ?? ev.fired_at);
              const subtitleParts = [
                ev.node_name || t('overview.recentAlerts.globalTarget'),
                metaIp,
                timeLabel,
              ].filter(Boolean);

              return (
                <div
                  key={ev.id}
                  data-testid={`alert-row-${ev.id}`}
                  data-state={ev.state}
                  className={cn(
                    'flex flex-wrap items-center justify-between gap-2.5 rounded-md border bg-elevated px-3 py-2.5',
                    isFiring && !isMuted ? 'border-crit/30' : 'border-line-divider',
                    !reducedMotion && washedAlertIds.has(ev.id) && 'animate-row-wash',
                  )}
                >
                  <div className="flex min-w-0 flex-1 items-center gap-2.5">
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
                    <div className="flex min-w-0 flex-col gap-0.5">
                      <span translate="no" title={ev.rule_name} className="type-table truncate text-fg">
                        {ev.rule_name}
                      </span>
                      <span
                        title={subtitleParts.join(' · ')}
                        className="type-mono-sm truncate text-fg-secondary"
                      >
                        {subtitleParts.join(' · ')}
                      </span>
                    </div>
                  </div>

                  {isFiring ? (
                    isMuted ? (
                      <StatusBadge variant="muted" size="sm" label={mutedLabel} />
                    ) : (
                      <Button
                        variant="secondary"
                        size="sm"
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
                    )
                  ) : (
                    <Link
                      to="/alerts"
                      search={{ tab: 'events', event: String(ev.id) }}
                      onClick={(event) => event.stopPropagation()}
                      className="waygate-touch-target waygate-pill inline-flex h-7 items-center rounded-full border border-line-control bg-input px-2.5 text-[0.75rem] leading-none font-medium text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg"
                    >
                      <PillLabel>{t('overview.recentAlerts.inspect')}</PillLabel>
                    </Link>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>

      <p className="type-mono-sm border-t border-line-divider pt-2 text-fg-muted">
        {t('overview.recentAlerts.footerSummary', {
          firing: unmutedFiringCount,
          resolved: resolvedEvents.length,
        })}
      </p>
    </section>
  );
}
