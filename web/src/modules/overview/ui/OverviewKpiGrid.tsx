import { formatBitsPerSec } from '@/common/format';
import { KPICard } from '@/common/ui';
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
  selectedNodeId: number | null;
}

export function OverviewKpiGrid({
  aggregates,
  traffic,
  subscriptions,
  alerts,
  selectedNodeId,
}: OverviewKpiGridProps) {
  const { t } = useI18n();

  const activeSubPct =
    subscriptions.total > 0 ? Math.round((subscriptions.active / subscriptions.total) * 100) : 0;
  const onlineNodePct =
    aggregates.enabledCount > 0 ? Math.round((aggregates.onlineCount / aggregates.enabledCount) * 100) : 0;
  const reportingNodePct =
    aggregates.enabledCount > 0
      ? Math.round((aggregates.reportingNodesCount / aggregates.enabledCount) * 100)
      : 0;

  const nodesDelta =
    aggregates.needsAttentionCount > 0
      ? {
          label: t('overview.kpiAttentionCount', { count: aggregates.needsAttentionCount }),
          tone: 'crit' as const,
        }
      : aggregates.enabledCount === 0
        ? { label: t('overview.kpiZeroNodes'), tone: 'muted' as const }
        : { label: t('overview.kpiAllHealthy'), tone: 'ok' as const };

  const trafficDelta =
    traffic.quotaPct !== null
      ? {
          label: t('overview.kpiQuotaPct', { pct: traffic.quotaPct }),
          tone:
            traffic.quotaPct >= 90
              ? ('crit' as const)
              : traffic.quotaPct >= 75
                ? ('warn' as const)
                : ('ok' as const),
        }
      : traffic.totalCount > 0
        ? { label: t('overview.kpiUnlimited'), tone: 'muted' as const }
        : { label: t('overview.kpiZeroTotal'), tone: 'muted' as const };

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
        : { label: t('overview.kpiNoFiringBadge'), tone: 'ok' as const };

  return (
    <div
      data-testid="overview-kpi-grid"
      className="col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5"
    >
      <KPICard
        className="lg:col-span-3 xl:col-span-1"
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
        meter={
          aggregates.enabledCount > 0
            ? {
                percent: onlineNodePct,
                tone: aggregates.needsAttentionCount > 0 ? 'warn' : 'ok',
                live: aggregates.onlineCount > 0,
              }
            : undefined
        }
        delta={nodesDelta}
        breakdownRows={[
          {
            label: t('overview.kpiHealthy'),
            value: `${aggregates.onlineCount}`,
            tone: aggregates.onlineCount > 0 ? 'ok' : 'default',
          },
          {
            label: t('overview.kpiNeedsAttention'),
            value: `${aggregates.needsAttentionCount}`,
            tone: aggregates.needsAttentionCount > 0 ? 'crit' : 'default',
          },
          {
            label: t('overview.kpiDisabled'),
            value: `${aggregates.disabledCount}`,
          },
        ]}
        to="/nodes"
      />

      <KPICard
        className="lg:col-span-3 xl:col-span-1"
        title={t('overview.kpiThroughput')}
        valueInteger={aggregates.totalThroughput.value}
        valueSuffix={aggregates.totalThroughput.unit}
        dot={{ tone: 'info', live: aggregates.reportingNodesCount > 0 }}
        meter={
          aggregates.enabledCount > 0
            ? {
                percent: reportingNodePct,
                tone: 'info',
                live: aggregates.reportingNodesCount > 0,
              }
            : undefined
        }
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
        to={selectedNodeId !== null ? `/nodes/${selectedNodeId}?tab=overview` : '/nodes'}
      />

      <KPICard
        className="lg:col-span-2 xl:col-span-1"
        title={t('overview.kpiTotalTraffic')}
        valueInteger={traffic.usedValue}
        valueSuffix={traffic.usedUnit}
        dot={{ tone: 'ok', live: traffic.totalCount > 0 }}
        meter={
          traffic.quotaPct !== null
            ? {
                percent: traffic.quotaPct,
                tone: 'ok',
                live: traffic.totalCount > 0,
                autoEscalate: true,
              }
            : undefined
        }
        delta={trafficDelta}
        breakdownRows={[
          {
            label: t('overview.kpiActiveTraffic'),
            value: traffic.activeUsedFormatted,
          },
          {
            label: t('overview.kpiQuotaPool'),
            value: traffic.totalLimitFormatted ?? t('overview.kpiUnlimited'),
          },
          {
            label: t('overview.kpiUnlimitedSubs'),
            value: `${traffic.unlimitedCount}`,
          },
        ]}
        to="/subscriptions"
      />

      <KPICard
        className="lg:col-span-2 xl:col-span-1"
        title={t('overview.kpiSubscriptions')}
        valueInteger={subscriptions.active}
        valueSuffix={`/ ${subscriptions.total}`}
        dot={{ tone: 'purple', live: subscriptions.active > 0 }}
        meter={
          subscriptions.total > 0
            ? {
                percent: activeSubPct,
                tone: 'purple',
                live: subscriptions.active > 0,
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

      <KPICard
        className="sm:col-span-2 lg:col-span-2 xl:col-span-1"
        title={t('overview.kpiAlertsAttention')}
        valueInteger={alerts.unmutedFiringCount}
        valueSuffix={t('overview.kpiFiringSuffix')}
        dot={
          alerts.critical > 0 || aggregates.needsAttentionCount > 0
            ? { tone: 'crit', live: false }
            : alerts.warning > 0 || alerts.unmutedFiringCount > 0
              ? { tone: 'warn', live: true }
              : { tone: 'ok', live: true }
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
  );
}
