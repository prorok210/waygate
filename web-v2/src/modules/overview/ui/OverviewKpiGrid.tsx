import { formatBitsPerSec } from '@/common/format';
import { KPICard } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { FleetAggregates } from '../model/fleetStatus';

export interface OverviewKpiGridProps {
  aggregates: FleetAggregates;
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

export function OverviewKpiGrid({ aggregates, subscriptions, alerts, selectedNodeId }: OverviewKpiGridProps) {
  const { t } = useI18n();

  const activeSubPct =
    subscriptions.total > 0 ? Math.round((subscriptions.active / subscriptions.total) * 100) : 0;

  const nodesDelta =
    aggregates.needsAttentionCount > 0
      ? {
          label: t('overview.kpiAttentionCount', { count: aggregates.needsAttentionCount }),
          tone: 'crit' as const,
        }
      : aggregates.enabledCount === 0
        ? { label: t('overview.kpiZeroNodes'), tone: 'muted' as const }
        : { label: t('overview.kpiAllHealthy'), tone: 'ok' as const };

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
    <>
      <KPICard
        className="col-span-1 md:col-span-4 xl:col-span-3"
        title={t('overview.kpiActiveNodes')}
        valueInteger={aggregates.onlineCount}
        valueSuffix={`/ ${aggregates.enabledCount}`}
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
        drillTo="/nodes"
        drillLabel={t('overview.drillNodes')}
      />

      <KPICard
        className="col-span-1 md:col-span-4 xl:col-span-3"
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
        drillTo={selectedNodeId !== null ? `/nodes/${selectedNodeId}?tab=overview` : '/nodes'}
        drillLabel={t('overview.drillThroughput')}
      />

      <KPICard
        className="col-span-1 md:col-span-4 xl:col-span-3"
        title={t('overview.kpiSubscriptions')}
        valueInteger={subscriptions.active}
        valueSuffix={`/ ${subscriptions.total}`}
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
        drillTo="/subscriptions"
        drillLabel={t('overview.drillSubscriptions')}
      />

      <KPICard
        className="col-span-1 md:col-span-4 xl:col-span-3"
        title={t('overview.kpiAlertsAttention')}
        valueInteger={alerts.unmutedFiringCount}
        valueSuffix={t('overview.kpiFiringSuffix')}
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
        drillTo="/alerts?tab=events"
        drillLabel={t('overview.drillAlerts')}
      />
    </>
  );
}
