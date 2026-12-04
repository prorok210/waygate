import { useMemo } from 'react';
import type { MetricPointDTO, NodeDetailDTO, TimeseriesRange } from '@/api/types';
import { Button, InsetMiniTile, TelemetryChart } from '@/common/ui';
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
  onOpenConfigTab?: () => void;
}

export function NodeOverviewTab({
  detail,
  points,
  range,
  onRangeChange,
  loading,
  error = null,
  onRetry,
  onOpenConfigTab,
}: NodeOverviewTabProps) {
  const { t } = useI18n();
  const chartLabels = useTelemetryChartLabels();
  const usersUnit = t('nodes.overview.usersUnit');
  const { node, latest_metrics, xray_status } = detail;

  const coreConfigured = isNodeCoreConfigured(node);
  const agentStatus = getNodeAgentStatus(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);

  const series = useMemo(() => buildNodeTelemetrySeries(points), [points]);
  const diskSummary = classifyDiskUsage(latest_metrics);
  const networkTotalMbps =
    latest_metrics && Number.isFinite(latest_metrics.net_rx_bps) && Number.isFinite(latest_metrics.net_tx_bps)
      ? ((Math.max(0, latest_metrics.net_rx_bps) + Math.max(0, latest_metrics.net_tx_bps)) * 8) / 1_000_000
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

  const activeUsersSecondary = coreConfigured
    ? t('nodes.overview.coreVersion', {
        version: xray_status.last_xray_version || node.last_core_version || '—',
      })
    : node.agent_version
      ? `${t('nodes.coreStatus.notConfigured')} · ${t('nodes.agentStatus.version', { version: node.agent_version })}`
      : t('nodes.coreStatus.notConfigured');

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
          {onOpenConfigTab ? (
            <Button variant="primary" size="sm" onClick={onOpenConfigTab}>
              {t('nodes.overview.configureCoreCta')}
            </Button>
          ) : null}
        </div>
      ) : null}

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <InsetMiniTile
          label={t('nodes.overview.activeUsers')}
          value={
            !coreConfigured
              ? '—'
              : latest_metrics
                ? String(latest_metrics.active_users)
                : String(xray_status.active_users)
          }
          dot={{ tone: coreConfigured ? 'purple' : 'muted', live: isCoreLive }}
          secondary={activeUsersSecondary}
        />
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
        <InsetMiniTile
          label={t('nodes.overview.configHash')}
          dot={{ tone: coreConfigured ? 'accent' : 'muted', live: false }}
          value={
            !coreConfigured
              ? t('nodes.coreStatus.notConfigured')
              : node.last_config_hash
                ? node.last_config_hash.slice(0, 8)
                : t('nodes.overview.pending')
          }
          secondary={
            coreConfigured && node.config_mode && node.config_mode !== 'managed'
              ? node.config_mode
              : undefined
          }
        />
      </div>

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
          loading={loading}
          error={error}
          onRetry={onRetry}
        />
        <TelemetryChart
          title={t('nodes.overview.memoryTitle')}
          headingLevel="h3"
          unit="%"
          yAxisMax={100}
          points={series.memory}
          range={range}
          onRangeChange={onRangeChange}
          primaryLabel={t('nodes.overview.memoryLabel')}
          primaryColor="purple"
          averageLabel={avgLabel}
          labels={chartLabels}
          tableToggleLabels={tableToggleLabels}
          headlineValue={
            latest_metrics && latest_metrics.mem_total_bytes > 0
              ? ((latest_metrics.mem_used_bytes / latest_metrics.mem_total_bytes) * 100).toFixed(1)
              : undefined
          }
          headlineUnit={latest_metrics && latest_metrics.mem_total_bytes > 0 ? '%' : undefined}
          formatValue={(v) => `${v.toFixed(1)}%`}
          loading={loading}
          error={error}
          onRetry={onRetry}
        />
        <TelemetryChart
          title={t('nodes.overview.networkTitle')}
          headingLevel="h3"
          unit="Mbps"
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
          headlineValue={networkTotalMbps !== null ? networkTotalMbps.toFixed(2) : undefined}
          headlineUnit={networkTotalMbps !== null ? 'Mbps' : undefined}
          formatValue={(v) => `${v.toFixed(2)} Mbps`}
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
          loading={loading}
          error={error}
          onRetry={onRetry}
        />
        <TelemetryChart
          title={t('nodes.overview.activeUsersChartTitle')}
          headingLevel="h3"
          unit={usersUnit}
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
          formatValue={(v) => `${Math.round(v)}`}
          formatAxisTick={(v) => String(Math.round(v))}
          loading={loading}
          error={error}
          onRetry={onRetry}
        />
        <TelemetryChart
          title={t('nodes.overview.load1ChartTitle')}
          headingLevel="h3"
          unit="load1"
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
          formatValue={(v) => v.toFixed(2)}
          formatAxisTick={(v) => v.toFixed(2)}
          loading={loading}
          error={error}
          onRetry={onRetry}
        />
      </div>
    </div>
  );
}
