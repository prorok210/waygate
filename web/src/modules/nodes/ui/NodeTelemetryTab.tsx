import { useMemo } from 'react';
import type { Schemas } from '@/api/types';
import { formatBytes, formatThroughputBitsPerSec } from '@/common/format';
import { SegmentedControl } from '@/common/ui';
import { TelemetryChart } from '@/common/ui/TelemetryChart';
import { useI18n, useTelemetryChartLabels } from '@/i18n';
import { resolveSingboxTelemetrySupport } from '../model/coreInstall';
import { buildNodeTelemetryViewModel } from '../model/nodeTelemetry';
import { getNodeCoreStatus, isNodeCoreConfigured } from '../model/nodeValidation';
import { NodeCoreAvailabilityStrip } from './NodeCoreAvailabilityStrip';

const RANGE_OPTIONS: readonly Schemas['TimeseriesRange'][] = ['1h', '6h', '24h', '7d'];

export interface NodeTelemetryTabProps {
  detail: Schemas['NodeDetailDTO'];
  hostInfo?: Schemas['NodeHostInfoDTO'];
  points: readonly Schemas['MetricPointDTO'][];
  range: Schemas['TimeseriesRange'];
  onRangeChange?: (next: Schemas['TimeseriesRange']) => void;
  loading: boolean;
  error?: string | null;
  onRetry?: () => void;
  hideHeader?: boolean;
}

export function NodeTelemetryTab({
  detail,
  hostInfo,
  points,
  range,
  onRangeChange,
  loading,
  error = null,
  onRetry,
  hideHeader = false,
}: NodeTelemetryTabProps) {
  const { t, lang } = useI18n();
  const chartLabels = useTelemetryChartLabels();
  const usersUnit = t('nodes.overview.usersUnit');
  const { node, latest_metrics, xray_status } = detail;

  const coreConfigured = isNodeCoreConfigured(node);
  const coreStatus = getNodeCoreStatus(node, xray_status.xray_up);
  const singboxTelemetry = coreStatus.coreType === 'singbox' ? resolveSingboxTelemetrySupport(node) : null;
  const showActiveUsers =
    coreConfigured &&
    (coreStatus.coreType === 'xray' ||
      (coreStatus.coreType === 'singbox' && singboxTelemetry?.statsMode !== 'unavailable'));
  const singboxTelemetryNote =
    coreConfigured && singboxTelemetry
      ? singboxTelemetry.statsMode === 'unavailable'
        ? singboxTelemetry.tagsKnown && !singboxTelemetry.v2rayApi && !singboxTelemetry.clashApi
          ? t('nodes.coreTab.singboxBothDisabledNote')
          : t('nodes.coreTab.singboxStatsDisabledConfigNote')
        : singboxTelemetry.tagsKnown &&
            singboxTelemetry.statsMode === 'v2ray_api' &&
            !singboxTelemetry.clashApi
          ? t('nodes.coreTab.singboxClashDisabledNote')
          : null
      : null;

  const { series, scales, memParts, memTotalFormatted, netTotalParts, coreAvailability, coreUptime } =
    useMemo(
      () => buildNodeTelemetryViewModel(latest_metrics, points, usersUnit, lang),
      [latest_metrics, points, usersUnit, lang],
    );
  const coreLabel =
    coreStatus.coreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : coreStatus.coreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : coreStatus.coreType === 'singbox'
          ? t('nodes.coreStatus.singboxShort')
          : undefined;

  const avgLabel = t('nodes.overview.windowAvg');
  const vcpuCores =
    hostInfo?.cpu?.cores && Number.isFinite(hostInfo.cpu.cores) && hostInfo.cpu.cores > 0
      ? hostInfo.cpu.cores
      : null;

  const cpuChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={156}
      title={t('nodes.overview.cpuTitle')}
      headingLevel="h3"
      unit="%"
      yAxisMax={scales.cpu.yAxisMax}
      points={series.cpu}
      range={range}
      primaryLabel={t('nodes.overview.cpuLabel')}
      primaryColor="teal"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={latest_metrics ? latest_metrics.cpu_pct.toFixed(1) : undefined}
      headlineUnit={latest_metrics ? '%' : undefined}
      formatValue={(v) => `${v.toFixed(1)}%`}
      formatAxisTick={scales.cpu.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const memoryChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={156}
      title={t('nodes.overview.memoryTitle')}
      headingLevel="h3"
      unit="bytes"
      yAxisMax={scales.memory.yAxisMax}
      points={series.memory}
      range={range}
      primaryLabel={t('nodes.overview.memoryLabel')}
      primaryColor="purple"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={memParts?.value}
      headlineUnit={
        memParts ? (memTotalFormatted ? `${memParts.unit} / ${memTotalFormatted}` : memParts.unit) : undefined
      }
      formatValue={(v) => formatBytes(v, lang)}
      formatTotal={scales.memory.formatTotal}
      formatAxisTick={scales.memory.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const networkChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={showActiveUsers ? 156 : 176}
      title={t('nodes.overview.networkTitle')}
      headingLevel="h3"
      unit="bps"
      yAxisMax={scales.network.yAxisMax}
      points={series.network}
      range={range}
      primaryLabel={t('nodes.overview.networkRxLabel')}
      secondaryLabel={t('nodes.overview.networkTxShort')}
      primaryColor="info"
      secondaryColor="teal"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={netTotalParts?.value}
      headlineUnit={netTotalParts?.unit}
      formatValue={formatThroughputBitsPerSec}
      formatAxisTick={scales.network.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const activeUsersChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={156}
      title={t('nodes.overview.activeUsersChartTitle')}
      headingLevel="h3"
      unit={usersUnit}
      yAxisMax={scales.activeUsers.yAxisMax}
      points={series.activeUsers}
      range={range}
      primaryLabel={t('nodes.overview.activeUsersChartLabel')}
      primaryColor="purple"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={latest_metrics ? String(latest_metrics.active_users) : undefined}
      headlineUnit={latest_metrics ? usersUnit : undefined}
      formatValue={(v) => `${Math.round(v)} ${usersUnit}`}
      formatAxisTick={scales.activeUsers.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const diskChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={156}
      title={t('nodes.overview.diskChartTitle')}
      headingLevel="h3"
      unit="%"
      yAxisMax={scales.disk.yAxisMax}
      points={series.disk}
      range={range}
      primaryLabel={t('nodes.overview.diskChartLabel')}
      primaryColor="ok"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={latest_metrics ? latest_metrics.disk_used_pct.toFixed(1) : undefined}
      headlineUnit={latest_metrics ? '%' : undefined}
      formatValue={(v) => `${v.toFixed(1)}%`}
      formatAxisTick={scales.disk.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const loadChart = (
    <TelemetryChart
      variant="clean"
      compact
      height={156}
      title={t('nodes.overview.load1ChartTitle')}
      badge={vcpuCores ? t('nodes.host.vcpu', { cores: vcpuCores }) : undefined}
      headingLevel="h3"
      unit=""
      yAxisMax={scales.load1.yAxisMax}
      referenceLine={
        vcpuCores
          ? {
              value: vcpuCores,
              label: t('nodes.overview.load1CapacityRef', { cores: vcpuCores }),
              tone: 'warn',
            }
          : undefined
      }
      points={series.load1}
      range={range}
      primaryLabel={t('nodes.overview.load1ChartLabel')}
      primaryColor="info"
      averageLabel={avgLabel}
      labels={chartLabels}
      headlineValue={latest_metrics ? latest_metrics.load1.toFixed(2) : undefined}
      headlineUnit={
        latest_metrics && vcpuCores ? `/ ${t('nodes.host.vcpu', { cores: vcpuCores })}` : undefined
      }
      formatValue={(v) => v.toFixed(2)}
      formatAxisTick={scales.load1.formatAxisTick}
      loading={loading}
      error={error}
      onRetry={onRetry}
    />
  );

  const showHeader = !hideHeader && Boolean(onRangeChange);

  return (
    <section
      data-testid="node-telemetry-tab"
      aria-label={showHeader ? undefined : t('nodes.overview.telemetrySectionTitle')}
      aria-labelledby={showHeader ? 'node-telemetry-heading' : undefined}
      className="flex flex-col gap-4"
    >
      {showHeader && onRangeChange ? (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="node-telemetry-heading" className="type-heading text-fg">
            {t('nodes.overview.telemetrySectionTitle')}
          </h2>

          <SegmentedControl<Schemas['TimeseriesRange']>
            aria-label={`${t('nodes.overview.telemetrySectionTitle')} ${chartLabels.timeRange}`}
            value={range}
            onValueChange={onRangeChange}
            options={RANGE_OPTIONS.map((opt) => ({ value: opt, label: opt }))}
            size="sm"
          />
        </div>
      ) : null}

      {coreConfigured ? (
        <NodeCoreAvailabilityStrip
          buckets={coreAvailability}
          summary={coreUptime}
          range={range}
          coreLabel={coreLabel}
          loading={loading}
          error={error}
        />
      ) : null}

      {singboxTelemetryNote ? (
        <p
          data-testid="singbox-telemetry-notice"
          className="type-meta rounded-lg border border-line-hairline bg-canvas/50 px-4 py-2.5 text-fg-secondary"
        >
          {singboxTelemetryNote}
        </p>
      ) : null}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {showActiveUsers ? (
          <>
            {cpuChart}
            {memoryChart}
            {networkChart}
            {activeUsersChart}
            {diskChart}
            {loadChart}
          </>
        ) : (
          <>
            <div className="lg:col-span-2">{networkChart}</div>
            {cpuChart}
            {memoryChart}
            {diskChart}
            {loadChart}
          </>
        )}
      </div>
    </section>
  );
}
