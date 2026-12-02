import { Link } from 'react-router-dom';
import type { NodeDTO, TimeseriesRange } from '@/api/types';
import { Select, TelemetryChart } from '@/common/ui';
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
  const nodeTarget = selectedNodeId !== null ? `/nodes/${selectedNodeId}?tab=overview` : '/nodes';

  return (
    <TelemetryChart
      className={className}
      title={t('overview.telemetryTitle')}
      headerExtra={
        nodes.length > 0 ? (
          <div className="flex flex-wrap items-center gap-2">
            <Select
              ariaLabel={t('overview.telemetryNodeLabel')}
              size="sm"
              value={selectedNodeId !== null ? String(selectedNodeId) : ''}
              onValueChange={(next) => {
                const parsed = Number(next);
                if (Number.isFinite(parsed) && parsed > 0) {
                  onSelectNode(parsed);
                }
              }}
              options={nodes.map((node) => ({
                value: String(node.id),
                label: `${node.name} (${getNodeCoreType(node)})`,
              }))}
              className="type-mono-sm w-auto min-w-[168px] rounded-full"
            />
            <Link
              to={nodeTarget}
              aria-label={t('overview.telemetryDrillLabel')}
              className="waygate-touch-target inline-flex items-center rounded-sm text-[0.75rem] font-medium text-accent-signal hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {t('overview.telemetryOpenNode')}
            </Link>
          </div>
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
    />
  );
}
