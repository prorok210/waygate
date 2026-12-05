import { Link, useNavigate } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import {
  GatewayHex,
  LiveDot,
  RingGauge,
  StatusCrit,
  StatusInfo,
  StatusMuted,
  StatusOk,
  StatusWarn,
} from '@/common/ui';
import type { RingGaugeSlice } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { FleetAggregates } from '../model/fleetStatus';
import { handleCardSurfaceClick } from './cardInteraction';

export interface FleetHealthCardProps {
  aggregates: FleetAggregates;
  gatewaysCount: number;
  failingGatewaysCount?: number;
  unmutedFiringAlerts: number;
  className?: string;
}

export function FleetHealthCard({
  aggregates,
  gatewaysCount,
  failingGatewaysCount = 0,
  unmutedFiringAlerts,
  className,
}: FleetHealthCardProps) {
  const { t } = useI18n();
  const navigate = useNavigate();

  const healthSlices: RingGaugeSlice[] = [
    {
      id: 'in_sync',
      label: t('overview.fleetInSync'),
      value: aggregates.onlineCount,
      color: 'ok' as const,
      icon: <StatusOk size={14} />,
    },
    {
      id: 'degraded',
      label: t('overview.fleetDegraded'),
      value: aggregates.degradedCount,
      color: 'warn' as const,
      icon: <StatusWarn size={14} />,
    },
    {
      id: 'unreachable',
      label: t('overview.fleetUnreachable'),
      value: aggregates.unreachableCount,
      color: 'crit' as const,
      icon: <StatusCrit size={14} />,
    },
    {
      id: 'pending',
      label: t('overview.fleetPending'),
      value: aggregates.pendingCount,
      color: 'info' as const,
      icon: <StatusInfo size={14} />,
    },
    {
      id: 'disabled',
      label: t('overview.fleetDisabled'),
      value: aggregates.disabledCount,
      color: 'muted' as const,
      icon: <StatusMuted size={14} />,
    },
  ].filter((slice) => slice.value > 0);

  const isEmpty = aggregates.totalNodes === 0;
  const hasIssue = aggregates.needsAttentionCount > 0 || unmutedFiringAlerts > 0;

  // C1: never display "All monitored services operating normally" while any node needs attention or alert fires
  const statusSubtitle = isEmpty
    ? t('overview.fleetEmptySubtitle')
    : aggregates.needsAttentionCount > 0 && unmutedFiringAlerts > 0
      ? t('overview.fleetAttentionSummary', {
          nodes: aggregates.needsAttentionCount,
          alerts: unmutedFiringAlerts,
        })
      : aggregates.needsAttentionCount > 0
        ? t('overview.fleetAttentionNodesOnly', { count: aggregates.needsAttentionCount })
        : unmutedFiringAlerts > 0
          ? t('overview.fleetAttentionAlertsOnly', { count: unmutedFiringAlerts })
          : t('overview.fleetAllClear');

  const statusTone = isEmpty ? 'muted' : hasIssue ? 'crit' : 'ok';

  return (
    <section
      aria-label={t('overview.fleetHealthTitle')}
      onClick={(event) => handleCardSurfaceClick(event, () => void navigate({ to: '/nodes' }))}
      className={cn(
        'waygate-card flex cursor-pointer flex-col justify-between gap-4 rounded-lg border bg-surface p-4 transition-[border-color,background-color] duration-150 ease-out sm:p-5',
        hasIssue
          ? 'border-crit/35 hover:border-crit/65 hover:bg-elevated/40'
          : 'border-line-hairline hover:border-accent-signal/55 hover:bg-elevated/40',
        className,
      )}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <h2 className="type-heading text-fg">
          <Link
            to="/nodes"
            className="rounded-sm transition-colors duration-150 hover:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
          >
            {t('overview.fleetHealthTitle')}
          </Link>
        </h2>
        <p
          className={cn(
            'type-meta inline-flex items-center gap-2',
            isEmpty ? 'text-fg-muted' : hasIssue ? 'text-crit' : 'text-ok',
          )}
        >
          <LiveDot tone={statusTone} live={!isEmpty && !hasIssue} />
          <span>{statusSubtitle}</span>
        </p>
      </div>

      {isEmpty ? (
        <div className="flex min-h-[128px] flex-col items-center justify-center rounded-md border border-line-divider bg-input px-4 py-5 text-center">
          <p className="type-meta text-fg-secondary">{t('overview.fleetEmptyBody')}</p>
        </div>
      ) : (
        <div className="my-auto py-1">
          <RingGauge
            centerValue={aggregates.totalNodes}
            centerLabel={t('overview.fleetNodesLabel')}
            slices={healthSlices}
            size={140}
            onSliceClick={() => void navigate({ to: '/nodes' })}
          />
        </div>
      )}

      {/* External Gateways anchored cleanly in card footer */}
      <div className="border-t border-line-divider pt-3">
        <Link
          to="/gateways"
          onClick={(event) => event.stopPropagation()}
          className={cn(
            'waygate-touch-target flex items-center justify-between gap-2 rounded-full border bg-elevated px-3 py-1.5 text-[0.75rem] text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg',
            failingGatewaysCount > 0 ? 'border-crit/40' : 'border-line-hairline',
          )}
        >
          <span className="flex min-w-0 items-center gap-2">
            <GatewayHex size={14} className="shrink-0 text-series-orchid" />
            <span className="truncate font-medium text-fg">{t('overview.fleetExternalGateways')}</span>
          </span>
          <span
            className={cn(
              'type-mono-sm shrink-0 rounded-full border px-2 py-0.5',
              failingGatewaysCount > 0
                ? 'border-crit/35 bg-crit-tint text-crit'
                : 'border-line-divider bg-input text-fg-secondary',
            )}
          >
            {gatewaysCount === 0
              ? t('overview.fleetNoGateways')
              : failingGatewaysCount > 0
                ? t('overview.fleetGatewaysFailing', {
                    failing: failingGatewaysCount,
                    total: gatewaysCount,
                  })
                : t('overview.fleetSeparatePill', { count: gatewaysCount })}
          </span>
        </Link>
      </div>
    </section>
  );
}
