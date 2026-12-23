import { useMemo } from 'react';
import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { Select } from '@/common/ui';
import type { TabItem } from '@/common/ui';
import { TelemetryChart } from '@/common/ui/TelemetryChart';
import type { TelemetryPrimaryColor, TelemetrySecondaryColor } from '@/common/ui/TelemetryChart';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import type { TelemetryTarget } from '../hooks/useOverviewTelemetry';
import { getNodeCoreType } from '../model/fleetStatus';
import { formatOverviewMetricValue, resolveOverviewAxisScale } from '../model/telemetrySeries';
import type { OverviewChartSeries, TelemetryMetricKey } from '../model/telemetrySeries';

export interface OverviewTelemetryCardProps {
  nodes: readonly Schemas['NodeDTO'][];
  selectedTarget: TelemetryTarget | null;
  onSelectTarget: (target: TelemetryTarget) => void;
  activeMetric: TelemetryMetricKey;
  onMetricChange: (metric: TelemetryMetricKey) => void;
  range: Schemas['TimeseriesRange'];
  onRangeChange: (range: Schemas['TimeseriesRange']) => void;
  series: OverviewChartSeries;
  labels: { primary: string; secondary: string | null };
  tabs: readonly TabItem<string>[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  className?: string;
}

export function OverviewTelemetryCard({
  nodes,
  selectedTarget,
  onSelectTarget,
  activeMetric,
  onMetricChange,
  range,
  onRangeChange,
  series,
  labels,
  tabs,
  loading,
  error,
  onRetry,
  className,
}: OverviewTelemetryCardProps) {
  const { t, lang } = useI18n();
  const chartLabels = useTelemetryChartLabels();
  const usersUnit = t('overview.telemetryUsersUnit');
  const isSingleNode = typeof selectedTarget === 'number';
  const selectValue = selectedTarget === 'all' ? 'all' : isSingleNode ? String(selectedTarget) : '';
  const primaryColor: TelemetryPrimaryColor =
    activeMetric === 'throughput'
      ? 'info'
      : activeMetric === 'cpu'
        ? 'teal'
        : activeMetric === 'ram'
          ? 'purple'
          : 'ok';
  const secondaryColor: TelemetrySecondaryColor = 'teal';

  const { yAxisMax, formatAxisTick, formatTotal } = useMemo(
    () => resolveOverviewAxisScale(series, activeMetric, usersUnit, lang),
    [activeMetric, series, usersUnit, lang],
  );

  return (
    <TelemetryChart
      className={className}
      title={isSingleNode ? t('overview.telemetryTitle') : t('overview.telemetryClusterTitle')}
      headerExtra={
        nodes.length > 0 ? (
          <div className="flex flex-wrap items-center gap-2">
            <Select
              ariaLabel={t('overview.telemetryNodeLabel')}
              size="sm"
              value={selectValue}
              onValueChange={(next) => {
                if (next === 'all') {
                  onSelectTarget('all');
                  return;
                }
                const parsed = Number(next);
                if (Number.isFinite(parsed) && parsed > 0) {
                  onSelectTarget(parsed);
                }
              }}
              options={[
                { value: 'all', label: t('overview.telemetryAllNodes', { count: nodes.length }) },
                ...nodes.map((node) => {
                  const coreType = getNodeCoreType(node);
                  const coreLabel = coreType === 'none' ? t('overview.liveFleetAgentOnlyTag') : coreType;
                  return {
                    value: String(node.id),
                    label: `${node.name} (${coreLabel})`,
                  };
                }),
              ]}
              className="w-auto min-w-[168px]"
            />
            {isSingleNode ? (
              <Link
                to="/nodes/$id"
                params={{ id: String(selectedTarget) }}
                search={{ tab: 'overview' }}
                aria-label={t('overview.telemetryDrillLabel')}
                className="waygate-touch-target inline-flex items-center rounded-sm text-[0.75rem] font-medium text-accent-signal hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
              >
                {t('overview.telemetryOpenNode')}
              </Link>
            ) : null}
          </div>
        ) : null
      }
      points={series.points}
      primaryLabel={labels.primary}
      secondaryLabel={labels.secondary}
      primaryColor={primaryColor}
      secondaryColor={secondaryColor}
      unit={activeMetric === 'users' ? usersUnit : series.unit}
      yAxisMax={yAxisMax}
      formatValue={(val) => formatOverviewMetricValue(val, activeMetric, usersUnit, lang)}
      formatAxisTick={formatAxisTick}
      formatTotal={formatTotal}
      tabs={tabs}
      activeTab={activeMetric}
      onTabChange={(next) => onMetricChange(next as TelemetryMetricKey)}
      range={range}
      onRangeChange={onRangeChange}
      averageLabel={t('overview.telemetryWindowAvg')}
      labels={chartLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      emptyTitle={t('overview.telemetryEmptyTitle')}
      emptyDescription={t('overview.telemetryEmptyDesc')}
      tableToggleLabels={{
        showTable: t('overview.telemetryShowTable'),
        showChart: t('overview.telemetryShowChart'),
      }}
    />
  );
}
