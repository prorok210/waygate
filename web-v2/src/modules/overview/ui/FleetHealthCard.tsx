import { Link } from 'react-router-dom';
import { cn } from '@/common/cn';
import {
  ArrowUpRight,
  BentoDrillButton,
  CoreHaproxy,
  CoreXray,
  GatewayHex,
  InsetMiniTile,
  ProportionalBar,
  RingGauge,
} from '@/common/ui';
import type { RingGaugeSlice } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { FleetAggregates } from '../model/fleetStatus';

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

  // Managed nodes ONLY in donut so legend strictly equals donut center value
  const nodeSlices: RingGaugeSlice[] = [
    {
      id: 'xray',
      label: t('overview.fleetXraySlice'),
      value: aggregates.xrayTotal,
      color: 'violet',
      icon: <CoreXray size={14} />,
    },
    {
      id: 'haproxy',
      label: t('overview.fleetHaproxySlice'),
      value: aggregates.haproxyTotal,
      color: 'teal',
      icon: <CoreHaproxy size={14} />,
    },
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

  return (
    <section
      aria-label={t('overview.fleetHealthTitle')}
      className={cn(
        'waygate-card flex flex-col justify-between gap-4 rounded-lg border bg-surface p-4 sm:p-5',
        hasIssue ? 'border-crit/35' : 'border-line-hairline',
        className,
      )}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 className="type-heading text-fg">{t('overview.fleetHealthTitle')}</h2>
          <p className={cn('type-meta', hasIssue ? 'text-crit' : 'text-ok')}>{statusSubtitle}</p>
        </div>
        <BentoDrillButton to="/nodes" aria-label={t('overview.drillNodes')} />
      </div>

      <RingGauge
        centerValue={aggregates.totalNodes}
        centerLabel={t('overview.fleetNodesLabel')}
        slices={nodeSlices}
      />

      {/* Separate pill for External Gateways (not mixed into node donut count) */}
      <Link
        to="/gateways"
        aria-label={t('overview.drillGateways')}
        className="waygate-touch-target flex items-center justify-between gap-2 rounded-full border border-line-hairline bg-elevated px-3 py-1.5 text-[0.75rem] text-fg-secondary transition-[border-color,color] duration-150 ease-out hover:border-accent-signal hover:text-fg"
      >
        <span className="flex items-center gap-2">
          <GatewayHex size={14} className="shrink-0 text-series-orchid" />
          <span className="font-medium text-fg">{t('overview.fleetExternalGateways')}</span>
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="type-mono-sm rounded-full border border-line-divider bg-input px-2 py-0.5 text-fg-secondary">
            {t('overview.fleetSeparatePill', { count: gatewaysCount })}
          </span>
          <ArrowUpRight size={13} aria-hidden="true" />
        </span>
      </Link>

      <div className="flex flex-col gap-2">
        <ProportionalBar
          label={t('overview.fleetXrayBar')}
          percent={xrayPct}
          countLabel={`${aggregates.xrayUp} / ${aggregates.xrayTotal}`}
          color="violet"
        />
        <ProportionalBar
          label={t('overview.fleetHaproxyBar')}
          percent={haproxyPct}
          countLabel={`${aggregates.haproxyUp} / ${aggregates.haproxyTotal}`}
          color="teal"
        />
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
