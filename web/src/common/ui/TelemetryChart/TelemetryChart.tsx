import { useMemo, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';
import { formatPercentAxisTick, formatSignedUnitDelta } from '@/common/format';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { finiteOrNull } from '@/common/numbers';
import { InlineAlertBanner } from '../InlineAlertBanner';
import { Skeleton } from '../Skeleton';
import { TelemetryChartHeader } from './TelemetryChartHeader';
import type { ActiveTelemetryPoint } from './TelemetryPlotParts';
import { DEFAULT_CHART_WIDTH, TelemetrySvgPlot } from './TelemetrySvgPlot';
import { TelemetryTable } from './TelemetryTable';
import {
  buildPlotSeries,
  computeSeriesStats,
  interpolateSeriesAtTs,
  selectXAxisTickTimestamps,
} from './telemetryMath';
import type { TelemetryRange } from './telemetryMath';
import { DEFAULT_TELEMETRY_CHART_LABELS } from './telemetryTypes';
import type {
  TelemetryChartLabels,
  TelemetryChartProps,
  TelemetryChartVariant,
  TelemetryPrimaryColor,
  TelemetrySecondaryColor,
} from './telemetryTypes';

export type {
  TelemetryChartLabels,
  TelemetryChartProps,
  TelemetryChartVariant,
  TelemetryPrimaryColor,
  TelemetrySecondaryColor,
};

const DEFAULT_RANGES: readonly TelemetryRange[] = ['1h', '6h', '24h', '7d'];

export function TelemetryChart({
  title,
  headingLevel = 'h2',
  badge,
  headerExtra,
  points,
  primaryLabel,
  secondaryLabel = null,
  primaryColor = 'info',
  secondaryColor = 'ok',
  unit,
  formatValue,
  formatAxisTick,
  formatTotal,
  yAxisMax,
  range = '1h',
  onRangeChange,
  rangeOptions = DEFAULT_RANGES,
  tabs,
  activeTab,
  onTabChange,
  headlineValue,
  headlineUnit,
  headlineDelta,
  averageLabel,
  labels,
  drillTo,
  drillLabel = 'Inspect telemetry detail',
  height = 220,
  compact = false,
  variant = 'default',
  loading = false,
  error = null,
  onRetry,
  emptyTitle = 'No telemetry points recorded for this window',
  emptyDescription = 'Samples appear once the collector receives live telemetry.',
  tableToggleLabels = { showTable: 'Table View', showChart: 'Chart View' },
  className,
}: TelemetryChartProps) {
  const reducedMotion = useReducedMotion();
  const resolvedLabels = useMemo(() => ({ ...DEFAULT_TELEMETRY_CHART_LABELS, ...labels }), [labels]);
  const resolvedAverageLabel = averageLabel ?? resolvedLabels.windowAvg;

  const [showPrimary, setShowPrimary] = useState(true);
  const [showSecondary, setShowSecondary] = useState(true);
  const [scrubIndex, setScrubIndex] = useState<number | null>(null);
  const [hoverTs, setHoverTs] = useState<number | null>(null);
  const [showTable, setShowTable] = useState(false);

  const builtSeries = useMemo(() => buildPlotSeries(points), [points]);
  const sourcePoints = builtSeries.sourcePoints;

  const valueFormatter = useMemo(
    () =>
      formatValue ??
      ((val: number) => {
        const formatted = Number.isFinite(val) ? val.toFixed(1) : '0.0';
        if (!unit) return formatted;
        return unit === '%' ? `${formatted}%` : `${formatted} ${unit}`;
      }),
    [formatValue, unit],
  );

  const deltaFormatter = useMemo(
    () => (delta: number) => formatSignedUnitDelta(delta, valueFormatter),
    [valueFormatter],
  );

  const totalFormatter = useMemo(() => formatTotal ?? valueFormatter, [formatTotal, valueFormatter]);

  const hasSecondaryData = useMemo(
    () =>
      Boolean(secondaryLabel) &&
      sourcePoints.some((pt) => pt.secondary !== undefined && pt.secondary !== null),
    [secondaryLabel, sourcePoints],
  );

  const effectiveShowPrimary = hasSecondaryData ? showPrimary : true;
  const effectiveShowSecondary = hasSecondaryData ? showSecondary : false;

  const primaryValues = useMemo(() => sourcePoints.map((pt) => pt.primary), [sourcePoints]);
  const stats = useMemo(() => computeSeriesStats(primaryValues), [primaryValues]);
  const secondaryValues = useMemo(
    () => (hasSecondaryData ? sourcePoints.map((pt) => pt.secondary ?? Number.NaN) : []),
    [hasSecondaryData, sourcePoints],
  );
  const secondaryStats = useMemo(
    () => (hasSecondaryData ? computeSeriesStats(secondaryValues) : null),
    [hasSecondaryData, secondaryValues],
  );
  const windowAvg = stats?.avg ?? 0;

  const svgHeight = Math.max(compact ? 130 : 160, height);

  const yMax = useMemo(() => {
    let maxVal = 0;
    for (const pt of sourcePoints) {
      const p = effectiveShowPrimary ? finiteOrNull(pt.primary) : null;
      if (p !== null && p > maxVal) maxVal = p;
      const s = effectiveShowSecondary ? finiteOrNull(pt.secondary) : null;
      if (s !== null && s > maxVal) maxVal = s;
    }
    if (windowAvg > maxVal && (variant === 'default' || !hasSecondaryData)) {
      maxVal = windowAvg;
    }
    if (yAxisMax !== undefined && Number.isFinite(yAxisMax)) {
      if (yAxisMax === 100) {
        return Math.max(100, Math.ceil(maxVal / 25) * 25);
      }
      return Math.max(yAxisMax, maxVal);
    }
    if (maxVal <= 0) return 10;
    return maxVal * 1.18;
  }, [
    effectiveShowPrimary,
    effectiveShowSecondary,
    hasSecondaryData,
    sourcePoints,
    variant,
    windowAvg,
    yAxisMax,
  ]);

  const axisFormatter = useMemo(
    () =>
      formatAxisTick ??
      ((val: number) => {
        if (!Number.isFinite(val) || val === 0) return '0';
        if (unit === '%') return formatPercentAxisTick(val);
        const formatted = yMax < 1 ? val.toFixed(2) : yMax < 10 ? val.toFixed(1) : String(Math.round(val));
        return unit ? `${formatted} ${unit}` : formatted;
      }),
    [formatAxisTick, unit, yMax],
  );

  const activeIndex = useMemo(() => {
    const n = sourcePoints.length;
    if (n === 0) return null;
    if (scrubIndex !== null && scrubIndex >= 0 && scrubIndex < n) {
      return scrubIndex;
    }
    return stats ? stats.peakIndex : n - 1;
  }, [scrubIndex, sourcePoints.length, stats]);

  const activePoint = useMemo<ActiveTelemetryPoint | null>(() => {
    if (activeIndex === null) return null;
    const pt = sourcePoints[activeIndex];
    if (!pt) return null;
    const primaryVal = finiteOrNull(pt.primary);
    const secVal = finiteOrNull(pt.secondary);
    const inGap = primaryVal === null && (!effectiveShowSecondary || secVal === null);
    const rawTotal = inGap ? null : finiteOrNull(pt.total);
    const total = rawTotal !== null && rawTotal > 0 ? rawTotal : null;
    return {
      ts: pt.ts,
      val: primaryVal,
      secVal,
      total,
      delta: !inGap && primaryVal !== null && stats ? primaryVal - windowAvg : null,
      isPeak: !inGap && stats !== null && activeIndex === stats.peakIndex,
      inGap,
    };
  }, [activeIndex, effectiveShowSecondary, sourcePoints, stats, windowAvg]);

  const displayedPoint = useMemo<ActiveTelemetryPoint | null>(() => {
    if (hoverTs === null) return activePoint;
    const sample = interpolateSeriesAtTs(builtSeries, hoverTs);
    if (!sample) return activePoint;
    const nearPeak =
      Boolean(stats) &&
      !sample.inGap &&
      sample.snappedSourceIndex !== null &&
      sample.snappedSourceIndex === stats!.peakIndex;
    return {
      ts: sample.ts,
      val: sample.val,
      secVal: sample.secVal,
      total: sample.total,
      delta: sample.val !== null && stats ? sample.val - windowAvg : null,
      isPeak: nearPeak,
      inGap: sample.inGap,
    };
  }, [activePoint, builtSeries, hoverTs, stats, windowAvg]);

  const isInspecting = hoverTs !== null || scrubIndex !== null;

  const handleToggleSeries = (which: 'primary' | 'secondary') => {
    if (!hasSecondaryData) return;
    if (which === 'primary') {
      if (showPrimary && !showSecondary) return;
      setShowPrimary((prev) => !prev);
    } else {
      if (showSecondary && !showPrimary) return;
      setShowSecondary((prev) => !prev);
    }
  };

  const handlePlotKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    setHoverTs(null);
    const n = sourcePoints.length;
    if (n === 0) return;
    const current = activeIndex ?? 0;
    if (event.key === 'ArrowRight') {
      event.preventDefault();
      setScrubIndex(Math.min(n - 1, current + 1));
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      setScrubIndex(Math.max(0, current - 1));
    } else if (event.key === 'Home') {
      event.preventDefault();
      setScrubIndex(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      setScrubIndex(n - 1);
    } else if (event.key === 'Escape') {
      setScrubIndex(null);
    }
  };

  const yTicks = useMemo(() => [yMax, yMax / 2, 0], [yMax]);
  const yAxisWidth = useMemo(() => {
    const maxLen = Math.max(...yTicks.map((t) => axisFormatter(t).length), 1);
    return maxLen <= 4 ? 48 : Math.min(96, Math.max(56, Math.ceil(maxLen * 6.8 + 14)));
  }, [axisFormatter, yTicks]);

  const avgText = `${resolvedAverageLabel} · ${valueFormatter(windowAvg)}`;
  const avgPillWidth = Math.min(
    DEFAULT_CHART_WIDTH - yAxisWidth - 24,
    Math.max(168, Math.ceil(avgText.length * 6.8 + 20)),
  );
  const xAxisTicks = useMemo(
    () => selectXAxisTickTimestamps(builtSeries.minTs, builtSeries.maxTs, 4),
    [builtSeries.maxTs, builtSeries.minTs],
  );

  const summaryAriaLabel = useMemo(() => {
    if (!stats) return `${title}: ${emptyTitle}.`;
    return resolvedLabels.summaryAria
      .replaceAll('{{title}}', title)
      .replaceAll('{{primary}}', primaryLabel)
      .replaceAll('{{latest}}', valueFormatter(stats.latest))
      .replaceAll('{{min}}', valueFormatter(stats.min))
      .replaceAll('{{max}}', valueFormatter(stats.max))
      .replaceAll('{{avgLabel}}', resolvedAverageLabel)
      .replaceAll('{{avg}}', valueFormatter(windowAvg));
  }, [
    emptyTitle,
    primaryLabel,
    resolvedAverageLabel,
    resolvedLabels.summaryAria,
    stats,
    title,
    valueFormatter,
    windowAvg,
  ]);

  const resolvedHeadlineDelta = useMemo(() => {
    if (headlineDelta !== undefined) return headlineDelta;
    if (!stats) return null;
    const diff = stats.latest - windowAvg;
    return { value: diff, formatted: deltaFormatter(diff) };
  }, [deltaFormatter, headlineDelta, stats, windowAvg]);

  const handleTabChange = onTabChange
    ? (next: string) => {
        setScrubIndex(null);
        setHoverTs(null);
        setShowPrimary(true);
        setShowSecondary(true);
        onTabChange(next);
      }
    : undefined;

  return (
    <section
      aria-label={title}
      className={cn(
        'waygate-card flex flex-col rounded-lg border border-line-hairline bg-surface',
        compact ? 'gap-2.5 p-3.5' : 'gap-3.5 p-4 sm:p-5',
        className,
      )}
    >
      <TelemetryChartHeader
        title={title}
        headingLevel={headingLevel}
        badge={badge}
        headerExtra={headerExtra}
        variant={variant}
        primaryLabel={primaryLabel}
        secondaryLabel={hasSecondaryData ? secondaryLabel : null}
        primaryColor={primaryColor}
        secondaryColor={secondaryColor}
        hasSecondaryData={hasSecondaryData}
        effectiveShowPrimary={effectiveShowPrimary}
        effectiveShowSecondary={effectiveShowSecondary}
        onToggleSeries={handleToggleSeries}
        range={range}
        onRangeChange={onRangeChange}
        rangeOptions={rangeOptions}
        tabs={tabs}
        activeTab={activeTab}
        onTabChange={handleTabChange}
        headlineValue={headlineValue}
        headlineUnit={headlineUnit}
        resolvedHeadlineDelta={resolvedHeadlineDelta}
        resolvedLabels={resolvedLabels}
        showTable={showTable}
        onToggleTable={() => {
          setHoverTs(null);
          setShowTable((prev) => !prev);
        }}
        tableToggleLabels={tableToggleLabels}
        drillTo={drillTo}
        drillLabel={drillLabel}
        hasData={sourcePoints.length > 0}
        loading={loading}
        error={error}
        stats={stats}
        secondaryStats={secondaryStats}
        displayedPoint={displayedPoint}
        isInspecting={isInspecting}
        valueFormatter={valueFormatter}
        totalFormatter={totalFormatter}
      />

      {loading ? (
        <Skeleton variant="chart" height={`${svgHeight}px`} />
      ) : error ? (
        <InlineAlertBanner
          severity="error"
          code={resolvedLabels.telemetryError}
          message={error}
          action={onRetry ? { label: resolvedLabels.retry, onClick: onRetry } : undefined}
        />
      ) : sourcePoints.length === 0 ? (
        <div
          className={cn(
            'flex flex-col items-center justify-center gap-1 rounded-md border border-line-divider bg-input text-center',
            compact ? 'min-h-[130px] p-4' : 'min-h-[180px] p-6',
          )}
        >
          <p className="type-table text-fg">{emptyTitle}</p>
          <p className="type-meta text-fg-muted">{emptyDescription}</p>
        </div>
      ) : showTable ? (
        <TelemetryTable
          points={sourcePoints}
          range={range}
          primaryLabel={primaryLabel}
          secondaryLabel={hasSecondaryData ? secondaryLabel : null}
          averageValue={windowAvg}
          averageLabel={resolvedAverageLabel}
          timestampLabel={resolvedLabels.timestampUtc}
          vsPrefix={resolvedLabels.vsPrefix}
          formatValue={valueFormatter}
          formatTotal={formatTotal}
          formatDelta={deltaFormatter}
        />
      ) : (
        <TelemetrySvgPlot
          variant={variant}
          hasSecondaryData={hasSecondaryData}
          builtSeries={builtSeries}
          range={range}
          svgHeight={svgHeight}
          yMax={yMax}
          yTicks={yTicks}
          yAxisWidth={yAxisWidth}
          xAxisTicks={xAxisTicks}
          stats={stats}
          windowAvg={windowAvg}
          displayedPoint={displayedPoint}
          isInspecting={isInspecting}
          onHoverTsChange={setHoverTs}
          primaryLabel={primaryLabel}
          secondaryLabel={hasSecondaryData ? secondaryLabel : null}
          primaryColor={primaryColor}
          secondaryColor={secondaryColor}
          effectiveShowPrimary={effectiveShowPrimary}
          effectiveShowSecondary={effectiveShowSecondary}
          averageText={avgText}
          averagePillWidth={avgPillWidth}
          peakLabel={resolvedLabels.peak}
          vsAvgLabel={resolvedLabels.vsAvg}
          noSampleLabel={resolvedLabels.noSample}
          summaryAriaLabel={summaryAriaLabel}
          reducedMotion={reducedMotion}
          valueFormatter={valueFormatter}
          totalFormatter={totalFormatter}
          deltaFormatter={deltaFormatter}
          axisFormatter={axisFormatter}
          onKeyDown={handlePlotKeyDown}
        />
      )}
    </section>
  );
}
