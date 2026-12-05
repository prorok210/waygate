import { useMemo } from 'react';
import type { MetricPointDTO, NodeDetailDTO, TimeseriesRange } from '@/api/types';
import {
  formatBitsPerSec,
  formatBps,
  formatBytes,
  formatBytesAxisTick,
  formatBytesParts,
  formatSignedUnitDelta,
  formatThroughputAxisTick,
  formatThroughputBitsPerSec,
} from '@/common/format';
import {
  Button,
  InsetMiniTile,
  TelemetryChart,
  niceBinaryBytesMax,
  niceDecimalMax,
  niceIntegerMax,
} from '@/common/ui';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import { buildNodeTelemetrySeries, classifyDiskUsage } from '../model/nodeTelemetry';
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

  const series = useMemo(() => buildNodeTelemetrySeries(points), [points]);
  const diskSummary = classifyDiskUsage(latest_metrics);

  const memPct =
    latest_metrics &&
    Number.isFinite(latest_metrics.mem_used_bytes) &&
    Number.isFinite(latest_metrics.mem_total_bytes) &&
    latest_metrics.mem_total_bytes > 0
      ? (latest_metrics.mem_used_bytes / latest_metrics.mem_total_bytes) * 100
      : null;

  const hasNetworkMetrics =
    Boolean(latest_metrics) &&
    Number.isFinite(latest_metrics?.net_rx_bps) &&
    Number.isFinite(latest_metrics?.net_tx_bps);
  const netRxBps = hasNetworkMetrics ? Math.max(0, latest_metrics!.net_rx_bps) : 0;
  const netTxBps = hasNetworkMetrics ? Math.max(0, latest_metrics!.net_tx_bps) : 0;
  const netTotalBitsPerSec = hasNetworkMetrics ? (netRxBps + netTxBps) * 8 : null;
  const netTotalParts = netTotalBitsPerSec !== null ? formatBitsPerSec(netTotalBitsPerSec) : null;

  const memParts = latest_metrics ? formatBytesParts(Math.max(0, latest_metrics.mem_used_bytes)) : null;
  const memTotalFormatted =
    latest_metrics && Number.isFinite(latest_metrics.mem_total_bytes) && latest_metrics.mem_total_bytes > 0
      ? formatBytes(latest_metrics.mem_total_bytes)
      : null;

  const chartScale = useMemo(() => {
    let maxMemUsed = 0;
    let maxMemTotal = latest_metrics?.mem_total_bytes ?? 0;
    for (const p of series.memory) {
      if (p.primary > maxMemUsed) maxMemUsed = p.primary;
      if (p.total && p.total > maxMemTotal) maxMemTotal = p.total;
    }
    const memYMax = niceBinaryBytesMax(maxMemUsed, maxMemTotal);

    let maxNet = 0;
    let netTotalSum = 0;
    for (const p of series.network) {
      if (p.primary > maxNet) maxNet = p.primary;
      if (p.secondary && p.secondary > maxNet) maxNet = p.secondary;
      netTotalSum += p.primary + (p.secondary ?? 0);
    }
    const netYMax = niceDecimalMax(maxNet);
    const netTotalAvg = series.network.length > 0 ? netTotalSum / series.network.length : null;

    let maxUsers = 0;
    for (const p of series.activeUsers) {
      if (p.primary > maxUsers) maxUsers = p.primary;
    }
    const usersYMax = niceIntegerMax(maxUsers);

    let maxLoad1 = 0;
    for (const p of series.load1) {
      if (p.primary > maxLoad1) maxLoad1 = p.primary;
    }
    const load1YMax = niceDecimalMax(maxLoad1);

    return { memYMax, netYMax, netTotalAvg, usersYMax, load1YMax };
  }, [latest_metrics?.mem_total_bytes, series]);

  const netHeadlineDelta =
    netTotalBitsPerSec !== null && chartScale.netTotalAvg !== null
      ? {
          value: netTotalBitsPerSec - chartScale.netTotalAvg,
          formatted: formatSignedUnitDelta(
            netTotalBitsPerSec - chartScale.netTotalAvg,
            formatThroughputBitsPerSec,
          ),
        }
      : null;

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
            yAxisMax={100}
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
            formatAxisTick={(v) => (v === 0 ? '0' : `${Math.round(v)}%`)}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.memoryTitle')}
            headingLevel="h3"
            unit="bytes"
            yAxisMax={chartScale.memYMax}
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
            formatTotal={formatBytes}
            formatAxisTick={(v) => formatBytesAxisTick(v, chartScale.memYMax)}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.networkTitle')}
            headingLevel="h3"
            unit="bps"
            yAxisMax={chartScale.netYMax}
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
            formatAxisTick={(v) => formatThroughputAxisTick(v, chartScale.netYMax)}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          <TelemetryChart
            title={t('nodes.overview.diskChartTitle')}
            headingLevel="h3"
            unit="%"
            yAxisMax={100}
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
            formatAxisTick={(v) => (v === 0 ? '0' : `${Math.round(v)}%`)}
            loading={loading}
            error={error}
            onRetry={onRetry}
          />
          {showActiveUsers ? (
            <TelemetryChart
              title={t('nodes.overview.activeUsersChartTitle')}
              headingLevel="h3"
              unit={usersUnit}
              yAxisMax={chartScale.usersYMax}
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
              formatAxisTick={(v) => (v === 0 ? '0' : `${Math.round(v)} ${usersUnit}`)}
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
              yAxisMax={chartScale.load1YMax}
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
              formatAxisTick={(v) => (v === 0 ? '0' : `${v.toFixed(2)} load1`)}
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
