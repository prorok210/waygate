import { formatBitsPerSec } from '@/common/format';
import { KPICard, RingGauge, StatusCrit, StatusInfo, StatusMuted, StatusOk, StatusWarn } from '@/common/ui';
import type { RingGaugeSlice } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { FleetAggregates } from '../model/fleetStatus';
import type { OverviewTrafficSummary } from '../model/trafficSummary';

export interface OverviewKpiGridProps {
  aggregates: FleetAggregates;
  traffic: OverviewTrafficSummary;
  subscriptions: {
    total: number;
    active: number;
    limited: number;
    expiredOrDisabled: number;
    activeUsers: number;
    totalUsers: number;
  };
  alerts: {
    unmutedFiringCount: number;
    critical: number;
    warning: number;
    resolvedCount: number;
  };
}

export function OverviewKpiGrid({ aggregates, traffic, subscriptions, alerts }: OverviewKpiGridProps) {
  const { t } = useI18n();

  const activeSubPct =
    subscriptions.total > 0 ? Math.round((subscriptions.active / subscriptions.total) * 100) : 0;
  const onlineNodePct =
    aggregates.enabledCount > 0
      ? aggregates.onlineCount < aggregates.enabledCount
        ? Math.min(99, Math.round((aggregates.onlineCount / aggregates.enabledCount) * 100))
        : 100
      : 0;

  const healthSlices: RingGaugeSlice[] = [
    {
      id: 'in_sync',
      label: t('overview.fleetInSync'),
      value: aggregates.onlineCount,
      color: 'ok' as const,
      icon: <StatusOk size={12} />,
    },
    {
      id: 'degraded',
      label: t('overview.fleetDegraded'),
      value: aggregates.degradedCount,
      color: 'warn' as const,
      icon: <StatusWarn size={12} />,
    },
    {
      id: 'unreachable',
      label: t('overview.fleetUnreachable'),
      value: aggregates.unreachableCount,
      color: 'crit' as const,
      icon: <StatusCrit size={12} />,
    },
    {
      id: 'pending',
      label: t('overview.fleetPending'),
      value: aggregates.pendingCount,
      color: 'info' as const,
      icon: <StatusInfo size={12} />,
    },
    {
      id: 'disabled',
      label: t('overview.fleetDisabled'),
      value: aggregates.disabledCount,
      color: 'muted' as const,
      icon: <StatusMuted size={12} />,
    },
  ].filter((slice) => slice.value > 0);

  const nodesDelta =
    aggregates.enabledCount === 0
      ? { label: t('overview.kpiZeroNodes'), tone: 'muted' as const }
      : {
          label: t('overview.kpiOnlinePct', { pct: onlineNodePct }),
          tone:
            aggregates.onlineCount === aggregates.enabledCount
              ? ('ok' as const)
              : aggregates.onlineCount > 0
                ? ('warn' as const)
                : ('crit' as const),
        };

  const alertsDelta =
    alerts.unmutedFiringCount > 0
      ? alerts.critical > 0
        ? { label: t('overview.kpiCritBadge', { count: alerts.critical }), tone: 'crit' as const }
        : { label: t('overview.kpiWarnBadge', { count: alerts.warning }), tone: 'warn' as const }
      : aggregates.needsAttentionCount > 0
        ? {
            label: t('overview.kpiNodeErrBadge', { count: aggregates.needsAttentionCount }),
            tone: 'crit' as const,
          }
        : undefined;

  return (
    <div
      data-testid="overview-kpi-grid"
      className="col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5"
    >
      <div className="sm:col-span-1 lg:col-span-2 xl:col-span-1">
        <KPICard
          className="h-full"
          title={t('overview.kpiActiveNodes')}
          valueInteger={aggregates.onlineCount}
          valueSuffix={`/ ${aggregates.enabledCount}`}
          dot={
            aggregates.needsAttentionCount > 0
              ? { tone: 'crit', live: false }
              : aggregates.onlineCount > 0
                ? { tone: 'ok', live: true }
                : { tone: 'muted', live: false }
          }
          delta={nodesDelta}
          footerExtra={
            aggregates.totalNodes > 0 ? (
              <RingGauge
                compact
                interactive={false}
                centerValue={aggregates.totalNodes}
                centerLabel={t('overview.fleetNodesLabel')}
                slices={healthSlices}
                size={48}
                strokeWidth={6}
              />
            ) : undefined
          }
          to="/nodes"
        />
      </div>

      <div className="sm:col-span-1 lg:col-span-2 xl:col-span-1">
        <KPICard
          className="h-full"
          title={t('overview.kpiThroughput')}
          valueInteger={aggregates.totalThroughput.value}
          valueSuffix={aggregates.totalThroughput.unit}
          breakdownRows={[
            {
              label: t('overview.kpiRxLive'),
              value: formatBitsPerSec(aggregates.totalRxBps * 8).formatted,
            },
            {
              label: t('overview.kpiTxLive'),
              value: formatBitsPerSec(aggregates.totalTxBps * 8).formatted,
            },
            {
              label: t('overview.kpiReportingNodes'),
              value: `${aggregates.reportingNodesCount} / ${aggregates.enabledCount}`,
            },
          ]}
          to="/nodes"
        />
      </div>

      <div className="sm:col-span-1 lg:col-span-2 xl:col-span-1">
        <KPICard
          className="h-full"
          title={t('overview.kpiTotalTraffic')}
          valueInteger={traffic.usedValue}
          valueSuffix={traffic.usedUnit}
          breakdownRows={[
            {
              label: t('overview.kpiActiveTraffic'),
              value: traffic.activeUsedFormatted,
            },
            {
              label: t('overview.kpiInactiveTraffic'),
              value: traffic.inactiveUsedFormatted,
            },
          ]}
          to="/subscriptions"
        />
      </div>

      <div className="sm:col-span-1 lg:col-span-3 xl:col-span-1">
        <KPICard
          className="h-full"
          title={t('overview.kpiSubscriptions')}
          valueInteger={subscriptions.active}
          valueSuffix={`/ ${subscriptions.total}`}
          meter={
            subscriptions.total > 0
              ? {
                  percent: activeSubPct,
                  tone: 'accent',
                  live: false,
                }
              : undefined
          }
          delta={{
            label:
              subscriptions.total > 0
                ? t('overview.kpiActivePct', { pct: activeSubPct })
                : t('overview.kpiZeroTotal'),
            tone: subscriptions.total === 0 ? 'muted' : activeSubPct >= 80 ? 'ok' : 'warn',
          }}
          breakdownRows={[
            {
              label: t('overview.kpiActiveUsers'),
              value: `${subscriptions.activeUsers} / ${subscriptions.totalUsers}`,
            },
            {
              label: t('overview.kpiLimited'),
              value: `${subscriptions.limited}`,
              tone: subscriptions.limited > 0 ? 'warn' : 'default',
            },
            {
              label: t('overview.kpiExpiredDisabled'),
              value: `${subscriptions.expiredOrDisabled}`,
            },
          ]}
          to="/subscriptions"
        />
      </div>

      <div className="sm:col-span-2 lg:col-span-3 xl:col-span-1">
        <KPICard
          className="h-full"
          title={t('overview.kpiAlertsAttention')}
          valueInteger={alerts.unmutedFiringCount}
          valueSuffix={t('overview.kpiFiringSuffix')}
          dot={
            alerts.critical > 0 || aggregates.needsAttentionCount > 0
              ? { tone: 'crit', live: false }
              : alerts.warning > 0 || alerts.unmutedFiringCount > 0
                ? { tone: 'warn', live: false }
                : { tone: 'ok', live: false }
          }
          delta={alertsDelta}
          breakdownRows={[
            {
              label: t('overview.kpiCritical'),
              value: `${alerts.critical}`,
              tone: alerts.critical > 0 ? 'crit' : 'default',
            },
            {
              label: t('overview.kpiWarning'),
              value: `${alerts.warning}`,
              tone: alerts.warning > 0 ? 'warn' : 'default',
            },
            {
              label: t('overview.kpiRecentlyResolved'),
              value: `${alerts.resolvedCount}`,
              tone: alerts.resolvedCount > 0 ? 'ok' : 'default',
            },
          ]}
          to="/alerts?tab=events"
        />
      </div>
    </div>
  );
}
