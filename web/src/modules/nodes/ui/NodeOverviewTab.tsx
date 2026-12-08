import { useMemo } from 'react';
import type { MetricPointDTO, NodeDetailDTO, TimeseriesRange } from '@/api/types';
import { cn } from '@/common/cn';
import { formatBps, formatBytes, formatThroughputBitsPerSec } from '@/common/format';
import { Button, LiveDot, RingGauge, TelemetryChart } from '@/common/ui';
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

  const { series, scales, memParts, memTotalFormatted, netRxBps, netTxBps, netTotalParts, netHeadlineDelta } =
    useMemo(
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

  const hasNetworkMetrics = netRxBps !== null && netTxBps !== null;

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
  const load1Value =
    latest_metrics && Number.isFinite(latest_metrics.load1) ? Math.max(0, latest_metrics.load1) : null;
  const load1DialPct = load1Value !== null ? Math.min(100, (load1Value / 4) * 100) : 0;
  const cpuWindowAvg = useMemo(() => {
    let sum = 0;
    let count = 0;
    for (const pt of series.cpu) {
      if (pt.primary !== null && Number.isFinite(pt.primary)) {
        sum += pt.primary;
        count += 1;
      }
    }
    return count > 0 ? sum / count : null;
  }, [series.cpu]);
  const load1WindowAvg = useMemo(() => {
    let sum = 0;
    let count = 0;
    for (const pt of series.load1) {
      if (pt.primary !== null && Number.isFinite(pt.primary)) {
        sum += pt.primary;
        count += 1;
      }
    }
    return count > 0 ? sum / count : null;
  }, [series.load1]);
  const isAgentLive = agentStatus.status === 'online';
  const isCoreLive = node.enabled && coreStatus.running;

  return (
    <div className="flex flex-col gap-5">
      {!coreConfigured ? (
        <div
          data-testid="agent-only-overview-banner"
          className="waygate-card relative flex flex-wrap items-center justify-between gap-3 overflow-hidden rounded-lg border border-line-hairline bg-info-tint/30 px-5 py-3"
        >
          <span aria-hidden="true" className="pointer-events-none absolute inset-y-0 left-0 w-0.5 bg-info" />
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

      <section
        data-testid="node-overview-vitals"
        aria-label={t('nodes.tabs.overview')}
        className="waygate-card overflow-hidden rounded-lg border border-line-hairline bg-surface"
      >
        <div className="grid grid-cols-2 gap-x-4 gap-y-5 p-5 lg:grid-cols-4">
          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={cpuMeterPct ?? 0}
              centerValue={cpuMeterPct !== null ? `${cpuMeterPct.toFixed(1)}%` : '—'}
              centerLabel="CPU"
              tone={cpuMeterPct !== null ? 'teal' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <div className="flex max-w-full flex-col items-center gap-0.5">
              <span className="type-table font-semibold text-fg">{t('nodes.overview.latestCpuLoad')}</span>
              <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
                {cpuWindowAvg !== null
                  ? `${avgLabel} ${cpuWindowAvg.toFixed(1)}%`
                  : latest_metrics
                    ? t('nodes.overview.cpuTitle')
                    : t('nodes.overview.awaitingMetrics')}
              </span>
            </div>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={memPct ?? 0}
              centerValue={memPct !== null ? `${memPct.toFixed(1)}%` : '—'}
              centerLabel="RAM"
              tone={memPct !== null ? 'violet' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <div className="flex max-w-full flex-col items-center gap-0.5">
              <span className="type-table font-semibold text-fg">{t('nodes.overview.memory')}</span>
              <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
                {memPct !== null && latest_metrics
                  ? t('nodes.overview.memoryRatio', {
                      used: formatBytes(latest_metrics.mem_used_bytes),
                      total: formatBytes(latest_metrics.mem_total_bytes),
                    })
                  : t('nodes.overview.awaitingMetrics')}
              </span>
            </div>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={diskMeterPct ?? 0}
              centerValue={diskSummary.value}
              centerLabel="DISK"
              tone={diskMeterPct !== null ? 'ok' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <div className="flex max-w-full flex-col items-center gap-0.5">
              <span className="type-table font-semibold text-fg">{t('nodes.overview.diskUtilization')}</span>
              <span
                className={cn(
                  'type-meta max-w-full truncate',
                  diskSummary.tone === 'crit'
                    ? 'text-crit'
                    : diskSummary.tone === 'warn'
                      ? 'text-warn'
                      : 'text-fg-secondary',
                )}
              >
                {diskSecondary}
              </span>
            </div>
          </div>

          <div className="flex min-w-0 flex-col items-center gap-2 text-center">
            <RingGauge
              percent={load1DialPct}
              centerValue={
                load1Value !== null
                  ? load1Value >= 100
                    ? load1Value.toFixed(1)
                    : load1Value.toFixed(2)
                  : '—'
              }
              centerLabel="LOAD"
              tone={load1Value !== null ? 'info' : 'muted'}
              autoEscalate
              sizeVariant="md"
              interactive={false}
            />
            <div className="flex max-w-full flex-col items-center gap-0.5">
              <span className="type-table font-semibold text-fg">{t('nodes.overview.load1ChartLabel')}</span>
              <span className="type-meta max-w-full truncate text-fg-secondary tabular-nums">
                {load1WindowAvg !== null
                  ? `${avgLabel} ${load1WindowAvg.toFixed(2)}`
                  : load1Value !== null
                    ? t('nodes.overview.load1ChartTitle')
                    : t('nodes.overview.awaitingMetrics')}
              </span>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2.5 border-t border-line-divider bg-capsule/40 px-5 py-3">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
            <span className="inline-flex items-center gap-1.5">
              <LiveDot
                tone={hasNetworkMetrics ? 'ok' : 'muted'}
                live={hasNetworkMetrics && isAgentLive}
                size="sm"
              />
              <span className="type-meta font-semibold text-fg-secondary">{t('nodes.overview.network')}</span>
            </span>
            <span className="type-mono-sm font-semibold text-fg">
              {hasNetworkMetrics ? formatBps(netRxBps + netTxBps) : '—'}
            </span>
            <span className="type-mono-sm text-fg-muted">
              {hasNetworkMetrics
                ? t('nodes.overview.networkBreakdown', {
                    rx: formatBps(netRxBps),
                    tx: formatBps(netTxBps),
                  })
                : t('nodes.overview.awaitingMetrics')}
            </span>
          </div>

          {showActiveUsers ? (
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5">
                <LiveDot tone={isCoreLive ? 'purple' : 'muted'} live={isCoreLive} size="sm" />
                <span className="type-meta font-semibold text-fg-secondary">
                  {t('nodes.overview.activeUsers')}
                </span>
              </span>
              <span className="type-mono-sm font-semibold text-fg">
                {latest_metrics ? String(latest_metrics.active_users) : String(xray_status.active_users)}
              </span>
              <span className="type-meta text-fg-muted">
                {isCoreLive ? t('nodes.overview.activeUsersLive') : t('nodes.overview.activeUsersCoreDown')}
              </span>
            </div>
          ) : null}
        </div>
      </section>

      <div className="flex flex-col gap-3">
        <h2 id="node-telemetry-heading" className="type-heading text-fg">
          {t('nodes.overview.telemetrySectionTitle')}
        </h2>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <TelemetryChart
            compact
            height={148}
            title={t('nodes.overview.cpuTitle')}
            headingLevel="h3"
            unit="%"
            yAxisMax={scales.cpu.yAxisMax}
            points={series.cpu}
            range={range}
            onRangeChange={onRangeChange}
            primaryLabel={t('nodes.overview.cpuLabel')}
            primaryColor="teal"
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
            compact
            height={148}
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
            compact
            height={148}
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
            secondaryColor="teal"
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
            compact
            height={148}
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
              compact
              height={148}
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
              compact
              height={148}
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
