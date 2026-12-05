import { useMemo } from 'react';
import type { MetricPointDTO, NodeDetailDTO, TimeseriesRange } from '@/api/types';
import { formatBps, formatBytes, formatThroughputBitsPerSec } from '@/common/format';
import { Button, InsetMiniTile, TelemetryChart } from '@/common/ui';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import { buildNodeTelemetryViewModel, classifyDiskUsage } from '../model/nodeTelemetry';
import { getNodeAgentStatus, getNodeCoreStatus, isNodeCoreConfigured } from '../model/nodeValidation';

export interface NodeOverviewTabProps {
  detail: NodeDetailDTO;
  points: readonly MetricPointDTO[];
  range: TimeseriesRange;
  onRangeChange: (next: TimeseriesRange) => void;
  loading: boolean;
  error?: string | null;
  onRetry?: () => void;
  onOpenCoreTab?: () => void;
}

export function NodeOverviewTab({
  detail,
  points,
  range,
  onRangeChange,
  loading,
  error = null,
  onRetry,
  onOpenCoreTab,
}: NodeOverviewTabProps) {
  const { t } = useI18n();
  const chartLabels = useTelemetryChartLabels();
  const usersUnit = t('nodes.overview.usersUnit');
  const { node, latest_metrics, xray_status } = detail;

  const coreConfigured = isNodeCoreConfigured(node);
  const agentStatus = getNodeAgentStatus(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const showActiveUsers = coreConfigured && coreStatus.coreType === 'xray';

  const { series, scales, memParts, memTotalFormatted, netTotalParts, netHeadlineDelta } = useMemo(
    () => buildNodeTelemetryViewModel(latest_metrics, points, usersUnit),
    [latest_metrics, points, usersUnit],
  );
  const diskSummary = classifyDiskUsage(latest_metrics);

  const memPct =
    latest_metrics &&
    Number.isFinite(latest_metrics.mem_used_bytes) &&
    Number.isFinite(latest_metrics.mem_total_bytes) &&
    latest_metrics.mem_total_bytes > 0
      ? (latest_metrics.mem_used_bytes / latest_metrics.mem_total_bytes) * 100
      : null;

  const hasNetworkMetrics = netTotalParts !== null;
  const netRxBps = hasNetworkMetrics ? Math.max(0, latest_metrics!.net_rx_bps) : 0;
  const netTxBps = hasNetworkMetrics ? Math.max(0, latest_metrics!.net_tx_bps) : 0;

  const diskSecondary =
    diskSummary.level === 'critical'
      ? t('nodes.overview.diskCritical')
      : diskSummary.level === 'elevated'
        ? t('nodes.overview.diskElevated')
        : diskSummary.level === 'healthy'
          ? t('nodes.overview.diskHealthy')
          : t('nodes.overview.awaitingMetrics');

  const avgLabel = t('nodes.overview.windowAvg');
  const tableToggleLabels = {
    showTable: t('nodes.overview.viewDataTable'),
    showChart: t('nodes.overview.viewChart'),
  };

  const diskMeterPct =
    latest_metrics && Number.isFinite(latest_metrics.disk_used_pct) ? latest_metrics.disk_used_pct : null;
  const cpuMeterPct =
    latest_metrics && Number.isFinite(latest_metrics.cpu_pct) ? latest_metrics.cpu_pct : null;
  const isAgentLive = agentStatus.status === 'online';
  const isCoreLive = node.enabled && coreStatus.running;

  return (
    <div className="flex flex-col gap-5">
      {!coreConfigured ? (
        <div
          data-testid="agent-only-overview-banner"
          className="waygate-card flex flex-wrap items-center justify-between gap-3 rounded-lg border border-info/35 bg-info-tint/30 px-4 py-3"
        >
          <div className="flex flex-col gap-0.5">
            <span className="type-table font-semibold text-fg">
              {t('nodes.overview.agentOnlyBannerTitle')}
            </span>
            <span className="type-meta text-fg-secondary">
              {t('nodes.overview.agentOnlyBannerDescription')}
            </span>
          </div>
          {onOpenCoreTab ? (
            <Button variant="primary" size="sm" onClick={onOpenCoreTab}>
              {t('nodes.overview.configureCoreCta')}
            </Button>
          ) : null}
        </div>
      ) : null}

      <div
        data-testid="node-overview-vitals"
        className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4"
      >
        <InsetMiniTile
          label={t('nodes.overview.latestCpuLoad')}
          value={latest_metrics ? `${latest_metrics.cpu_pct.toFixed(1)}%` : '—'}
          dot={{ tone: 'info', live: isAgentLive }}
          meter={
            cpuMeterPct !== null
              ? { percent: cpuMeterPct, tone: 'info', autoEscalate: true, live: isAgentLive }
              : undefined
          }
          secondary={
            latest_metrics
              ? t('nodes.overview.load1Secondary', { value: latest_metrics.load1.toFixed(2) })
              : t('nodes.overview.awaitingMetrics')
          }
        />

        <InsetMiniTile
          label={t('nodes.overview.memory')}
          value={memPct !== null ? `${memPct.toFixed(1)}%` : '—'}
          dot={{ tone: 'purple', live: isAgentLive }}
          meter={
            memPct !== null
              ? { percent: memPct, tone: 'purple', autoEscalate: true, live: isAgentLive }
              : undefined
          }
          secondary={
            memPct !== null && latest_metrics
              ? t('nodes.overview.memoryRatio', {
                  used: formatBytes(latest_metrics.mem_used_bytes),
                  total: formatBytes(latest_metrics.mem_total_bytes),
                })
              : t('nodes.overview.awaitingMetrics')
          }
        />

        <InsetMiniTile
          label={t('nodes.overview.network')}
          value={hasNetworkMetrics ? formatBps(netRxBps + netTxBps) : '—'}
          dot={{ tone: 'ok', live: isAgentLive }}
          secondary={
            hasNetworkMetrics
              ? t('nodes.overview.networkBreakdown', {
                  rx: formatBps(netRxBps),
                  tx: formatBps(netTxBps),
                })
              : t('nodes.overview.awaitingMetrics')
          }
        />

        {showActiveUsers ? (
          <InsetMiniTile
            label={t('nodes.overview.activeUsers')}
            value={latest_metrics ? String(latest_metrics.active_users) : String(xray_status.active_users)}
            dot={{ tone: 'purple', live: isCoreLive }}
            secondary={
              isCoreLive ? t('nodes.overview.activeUsersLive') : t('nodes.overview.activeUsersCoreDown')
            }
          />
        ) : (
          <InsetMiniTile
            label={t('nodes.overview.diskUtilization')}
            value={diskSummary.value}
            dot={{ tone: 'ok', live: isAgentLive }}
            meter={
              diskMeterPct !== null
                ? { percent: diskMeterPct, tone: 'ok', autoEscalate: true, live: isAgentLive }
                : undefined
            }
            secondary={diskSecondary}
            tone={diskSummary.tone}
          />
        )}
      </div>

      <div className="flex flex-col gap-3">
        <h2 id="node-telemetry-heading" className="type-heading text-fg">
          {t('nodes.overview.telemetrySectionTitle')}
        </h2>

        <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
          <TelemetryChart
            title={t('nodes.overview.cpuTitle')}
            headingLevel="h3"
            unit="%"
            yAxisMax={scales.cpu.yAxisMax}
            points={series.cpu}
            range={range}
            onRangeChange={onRangeChange}
            primaryLabel={t('nodes.overview.cpuLabel')}
            primaryColor="info"
            averageLabel={avgLabel}
            labels={chartLabels}
            tableToggleLabels={tableToggleLabels}
            headlineValue={latest_metrics ? latest_metrics.cpu_pct.toFixed(1) : undefined}
            headlineUnit={latest_metrics ? '%' : undefined}
            formatValue={(v) => `${v.toFixed(1)}%`}
            formatAxisTick={scales.cpu.formatAxisTick}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.memoryTitle')}
            headingLevel="h3"
            unit="bytes"
            yAxisMax={scales.memory.yAxisMax}
            points={series.memory}
            range={range}
            onRangeChange={onRangeChange}
            primaryLabel={t('nodes.overview.memoryLabel')}
            primaryColor="purple"
            averageLabel={avgLabel}
            labels={chartLabels}
            tableToggleLabels={tableToggleLabels}
            headlineValue={memParts?.value}
            headlineUnit={
              memParts
                ? memTotalFormatted
                  ? `${memParts.unit} / ${memTotalFormatted}`
                  : memParts.unit
                : undefined
            }
            formatValue={formatBytes}
            formatTotal={scales.memory.formatTotal}
            formatAxisTick={scales.memory.formatAxisTick}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.networkTitle')}
            headingLevel="h3"
            unit="bps"
            yAxisMax={scales.network.yAxisMax}
            points={series.network}
            range={range}
            onRangeChange={onRangeChange}
            primaryLabel={t('nodes.overview.networkRxLabel')}
            secondaryLabel={t('nodes.overview.networkTxLabel')}
            primaryColor="info"
            secondaryColor="ok"
            averageLabel={avgLabel}
            labels={chartLabels}
            tableToggleLabels={tableToggleLabels}
            headlineValue={netTotalParts?.value}
            headlineUnit={netTotalParts?.unit}
            headlineDelta={netHeadlineDelta}
            formatValue={formatThroughputBitsPerSec}
            formatAxisTick={scales.network.formatAxisTick}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.diskChartTitle')}
            headingLevel="h3"
            unit="%"
            yAxisMax={scales.disk.yAxisMax}
            points={series.disk}
            range={range}
            onRangeChange={onRangeChange}
            primaryLabel={t('nodes.overview.diskChartLabel')}
            primaryColor="ok"
            averageLabel={avgLabel}
            labels={chartLabels}
            tableToggleLabels={tableToggleLabels}
            headlineValue={latest_metrics ? latest_metrics.disk_used_pct.toFixed(1) : undefined}
            headlineUnit={latest_metrics ? '%' : undefined}
            formatValue={(v) => `${v.toFixed(1)}%`}
            formatAxisTick={scales.disk.formatAxisTick}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          {showActiveUsers ? (
            <TelemetryChart
              title={t('nodes.overview.activeUsersChartTitle')}
              headingLevel="h3"
              unit={usersUnit}
              yAxisMax={scales.activeUsers.yAxisMax}
              points={series.activeUsers}
              range={range}
              onRangeChange={onRangeChange}
              primaryLabel={t('nodes.overview.activeUsersChartLabel')}
              primaryColor="purple"
              averageLabel={avgLabel}
              labels={chartLabels}
              tableToggleLabels={tableToggleLabels}
              headlineValue={latest_metrics ? String(latest_metrics.active_users) : undefined}
              headlineUnit={latest_metrics ? usersUnit : undefined}
              formatValue={(v) => `${Math.round(v)} ${usersUnit}`}
              formatAxisTick={scales.activeUsers.formatAxisTick}
              loading={loading}
              error={error}
              onRetry={onRetry}
            />
          ) : null}
          <div className={!showActiveUsers ? 'lg:col-span-2' : undefined}>
            <TelemetryChart
              title={t('nodes.overview.load1ChartTitle')}
              headingLevel="h3"
              unit="load1"
              yAxisMax={scales.load1.yAxisMax}
              points={series.load1}
              range={range}
              onRangeChange={onRangeChange}
              primaryLabel={t('nodes.overview.load1ChartLabel')}
              primaryColor="info"
              averageLabel={avgLabel}
              labels={chartLabels}
              tableToggleLabels={tableToggleLabels}
              headlineValue={latest_metrics ? latest_metrics.load1.toFixed(2) : undefined}
              headlineUnit={latest_metrics ? 'load1' : undefined}
              formatValue={(v) => `${v.toFixed(2)} load1`}
              formatAxisTick={scales.load1.formatAxisTick}
              loading={loading}
              error={error}
              onRetry={onRetry}
            />
          </div>
        </div>
      </div>
    </div>
  );
}
