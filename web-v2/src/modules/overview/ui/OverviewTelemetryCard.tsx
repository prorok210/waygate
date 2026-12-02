import type { NodeDTO, TimeseriesRange } from '@/api/types';
import { TelemetryChart } from '@/common/ui';
import type { TabItem } from '@/common/ui';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import { getNodeCoreType } from '../model/fleetStatus';
import { formatOverviewMetricValue } from '../model/telemetrySeries';
import type { OverviewChartSeries, TelemetryMetricKey } from '../model/telemetrySeries';

export interface OverviewTelemetryCardProps {
  nodes: readonly NodeDTO[];
  selectedNodeId: number | null;
  onSelectNode: (nodeId: number) => void;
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
  selectedNodeId,
  onSelectNode,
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

  return (
    <TelemetryChart
      className={className}
      title={t('overview.telemetryTitle')}
      headerExtra={
        nodes.length > 0 ? (
          <select
            aria-label={t('overview.telemetryNodeLabel')}
            value={selectedNodeId ?? ''}
            onChange={(e) => onSelectNode(Number(e.target.value))}
            className="type-mono-sm min-h-9 rounded-full border border-line-control bg-input px-3 text-fg"
          >
            {nodes.map((node) => (
              <option key={node.id} value={node.id}>
                {node.name} ({getNodeCoreType(node)})
              </option>
            ))}
          </select>
        ) : null
      }
      points={series.points}
      primaryLabel={labels.primary}
      secondaryLabel={labels.secondary}
      unit={activeMetric === 'users' ? usersUnit : series.unit}
      yAxisMax={series.yAxisMax}
      formatValue={(val) => formatOverviewMetricValue(val, activeMetric, usersUnit)}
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
      drillTo={selectedNodeId !== null ? `/nodes/${selectedNodeId}?tab=overview` : '/nodes'}
      drillLabel={t('overview.telemetryDrillLabel')}
    />
  );
}
