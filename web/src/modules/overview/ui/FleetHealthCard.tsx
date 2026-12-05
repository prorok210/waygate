import { Link, useNavigate } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import {
  CoreHaproxy,
  CoreXray,
  GatewayHex,
  InsetMiniTile,
  LiveDot,
  ProportionalBar,
  RingGauge,
  StatusMuted,
  getPillLabelClass,
} from '@/common/ui';
import type { RingGaugeSlice } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { FleetAggregates } from '../model/fleetStatus';
import { handleCardSurfaceClick } from './cardInteraction';

export interface FleetHealthCardProps {
  aggregates: FleetAggregates;
  gatewaysCount: number;
  unmutedFiringAlerts: number;
  className?: string;
}

export function FleetHealthCard({
  aggregates,
  gatewaysCount,
  unmutedFiringAlerts,
  className,
}: FleetHealthCardProps) {
  const { t } = useI18n();
  const navigate = useNavigate();

  // Managed nodes ONLY in donut so legend strictly equals donut center value
  const nodeSlices: RingGaugeSlice[] = [
    {
      id: 'xray',
      label: t('overview.fleetXraySlice'),
      value: aggregates.xrayTotal,
      color: 'info',
      icon: <CoreXray size={14} />,
    },
    {
      id: 'haproxy',
      label: t('overview.fleetHaproxySlice'),
      value: aggregates.haproxyTotal,
      color: 'ok',
      icon: <CoreHaproxy size={14} />,
    },
    ...(aggregates.unconfiguredTotal > 0
      ? [
          {
            id: 'none',
            label: t('overview.fleetAgentOnlySlice'),
            value: aggregates.unconfiguredTotal,
            color: 'muted' as const,
            icon: <StatusMuted size={14} />,
          },
        ]
      : []),
  ];

  const hasIssue = aggregates.needsAttentionCount > 0 || unmutedFiringAlerts > 0;

  // C1: never display "All monitored services operating normally" while any node needs attention or alert fires
  const statusSubtitle =
    aggregates.needsAttentionCount > 0 && unmutedFiringAlerts > 0
      ? t('overview.fleetAttentionSummary', {
          nodes: aggregates.needsAttentionCount,
          alerts: unmutedFiringAlerts,
        })
      : aggregates.needsAttentionCount > 0
        ? t('overview.fleetAttentionNodesOnly', { count: aggregates.needsAttentionCount })
        : unmutedFiringAlerts > 0
          ? t('overview.fleetAttentionAlertsOnly', { count: unmutedFiringAlerts })
          : t('overview.fleetAllClear');

  const xrayPct = aggregates.totalNodes > 0 ? (aggregates.xrayTotal / aggregates.totalNodes) * 100 : 0;
  const haproxyPct = aggregates.totalNodes > 0 ? (aggregates.haproxyTotal / aggregates.totalNodes) * 100 : 0;
  const unconfiguredPct =
    aggregates.totalNodes > 0 ? (aggregates.unconfiguredTotal / aggregates.totalNodes) * 100 : 0;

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
        <p className={cn('type-meta inline-flex items-center gap-2', hasIssue ? 'text-crit' : 'text-ok')}>
          <LiveDot tone={hasIssue ? 'crit' : 'ok'} live={!hasIssue} />
          <span>{statusSubtitle}</span>
        </p>
      </div>

      <RingGauge
        centerValue={aggregates.totalNodes}
        centerLabel={t('overview.fleetNodesLabel')}
        slices={nodeSlices}
      />

      {/* Separate pill for External Gateways (not mixed into node donut count) */}
      <Link
        to="/gateways"
        onClick={(event) => event.stopPropagation()}
        className="waygate-touch-target waygate-pill flex items-center justify-between gap-2 rounded-full border border-line-hairline bg-elevated px-3 py-1.5 text-[0.75rem] leading-none text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg"
      >
        <span className="flex items-center gap-2">
          <GatewayHex size={14} className="shrink-0 text-series-orchid" />
          <span className={cn('font-medium text-fg', getPillLabelClass(t('overview.fleetExternalGateways')))}>
            {t('overview.fleetExternalGateways')}
          </span>
        </span>
        <span className="waygate-pill mono inline-flex h-5 items-center rounded-full border border-line-divider bg-input px-2 text-[0.75rem] leading-none font-medium text-fg-secondary">
          <span className={getPillLabelClass(t('overview.fleetSeparatePill', { count: gatewaysCount }))}>
            {t('overview.fleetSeparatePill', { count: gatewaysCount })}
          </span>
        </span>
      </Link>

      <div className="flex flex-col gap-2">
        <ProportionalBar
          label={t('overview.fleetXrayBar')}
          percent={xrayPct}
          countLabel={`${aggregates.xrayUp} / ${aggregates.xrayTotal}`}
          color="info"
          live={aggregates.xrayUp > 0}
        />
        <ProportionalBar
          label={t('overview.fleetHaproxyBar')}
          percent={haproxyPct}
          countLabel={`${aggregates.haproxyUp} / ${aggregates.haproxyTotal}`}
          color="ok"
          live={aggregates.haproxyUp > 0}
        />
        {aggregates.unconfiguredTotal > 0 ? (
          <ProportionalBar
            label={t('overview.fleetAgentOnlyBar')}
            percent={unconfiguredPct}
            countLabel={`${aggregates.unconfiguredUp} / ${aggregates.unconfiguredTotal}`}
            color="muted"
            live={aggregates.unconfiguredUp > 0}
          />
        ) : null}
      </div>

      <div className="grid grid-cols-2 gap-2">
        <InsetMiniTile
          label={t('overview.fleetInSync')}
          value={`${aggregates.inSyncCount} / ${aggregates.enabledCount}`}
          tone={aggregates.enabledCount > 0 && aggregates.needsAttentionCount === 0 ? 'ok' : 'default'}
        />
        <InsetMiniTile
          label={t('overview.fleetNeedsAttention')}
          value={`${aggregates.needsAttentionCount}`}
          secondary={
            aggregates.needsAttentionCount === 1
              ? t('overview.fleetNodeSingular')
              : t('overview.fleetNodePlural')
          }
          tone={aggregates.needsAttentionCount > 0 ? 'crit' : 'ok'}
        />
      </div>
    </section>
  );
}
