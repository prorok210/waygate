import { useMemo } from 'react';
import { Link } from '@tanstack/react-router';
import type { NodeDTO, TimeseriesRange } from '@/api/types';
import {
  formatBytes,
  formatBytesAxisTick,
  formatThroughputAxisTick,
  formatThroughputBitsPerSec,
} from '@/common/format';
import { Select, TelemetryChart, niceBinaryBytesMax, niceDecimalMax, niceIntegerMax } from '@/common/ui';
import type { TabItem, TelemetryPrimaryColor, TelemetrySecondaryColor } from '@/common/ui';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import type { TelemetryTarget } from '../hooks/useOverviewTelemetry';
import { getNodeCoreType } from '../model/fleetStatus';
import { formatOverviewMetricValue } from '../model/telemetrySeries';
import type { OverviewChartSeries, TelemetryMetricKey } from '../model/telemetrySeries';

export interface OverviewTelemetryCardProps {
  nodes: readonly NodeDTO[];
  selectedTarget: TelemetryTarget | null;
  onSelectTarget: (target: TelemetryTarget) => void;
  activeMetric: TelemetryMetricKey;
  onMetricChange: (metric: TelemetryMetricKey) => void;
  range: TimeseriesRange;
  onRangeChange: (range: TimeseriesRange) => void;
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
  const { t } = useI18n();
  const chartLabels = useTelemetryChartLabels();
  const usersUnit = t('overview.telemetryUsersUnit');
  const isSingleNode = typeof selectedTarget === 'number';
  const selectValue = selectedTarget === 'all' ? 'all' : isSingleNode ? String(selectedTarget) : '';
  const primaryColor: TelemetryPrimaryColor =
    activeMetric === 'ram' || activeMetric === 'users' ? 'purple' : 'info';
  const secondaryColor: TelemetrySecondaryColor = 'ok';

  const { resolvedYMax, formatAxisTick, formatTotal } = useMemo(() => {
    let maxVal = 0;
    let maxTotal = series.maxTotalBytes ?? 0;
    for (const pt of series.points) {
      if (Number.isFinite(pt.primary) && pt.primary > maxVal) maxVal = pt.primary;
      if (
        pt.secondary !== null &&
        pt.secondary !== undefined &&
        Number.isFinite(pt.secondary) &&
        pt.secondary > maxVal
      ) {
        maxVal = pt.secondary;
      }
      if (pt.total !== null && pt.total !== undefined && Number.isFinite(pt.total) && pt.total > maxTotal) {
        maxTotal = pt.total;
      }
    }

    if (activeMetric === 'throughput') {
      const yMax = niceDecimalMax(maxVal);
      return {
        resolvedYMax: yMax,
        formatAxisTick: (v: number) => formatThroughputAxisTick(v, yMax),
        formatTotal: undefined,
      };
    }
    if (activeMetric === 'ram') {
      const yMax = niceBinaryBytesMax(maxVal, maxTotal);
      return {
        resolvedYMax: yMax,
        formatAxisTick: (v: number) => formatBytesAxisTick(v, yMax),
        formatTotal: formatBytes,
      };
    }
    if (activeMetric === 'users') {
      const yMax = niceIntegerMax(maxVal);
      return {
        resolvedYMax: yMax,
        formatAxisTick: (v: number) => (v === 0 ? '0' : `${Math.round(v)} ${usersUnit}`),
        formatTotal: undefined,
      };
    }
    return {
      resolvedYMax: series.yAxisMax ?? 100,
      formatAxisTick: (v: number) => (v === 0 ? '0' : `${Math.round(v)}%`),
      formatTotal: undefined,
    };
  }, [activeMetric, series.maxTotalBytes, series.points, series.yAxisMax, usersUnit]);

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
              className="type-mono-sm w-auto min-w-[168px] rounded-full"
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
      yAxisMax={resolvedYMax}
      formatValue={(val) =>
        activeMetric === 'throughput'
          ? formatThroughputBitsPerSec(val)
          : formatOverviewMetricValue(val, activeMetric, usersUnit)
      }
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
