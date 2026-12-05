import { useMemo, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { cn } from '@/common/cn';
import { formatSignedUnitDelta } from '@/common/format';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { BentoDrillButton } from '../BentoDrillButton';
import { Button } from '../Button';
import { InlineAlertBanner } from '../InlineAlertBanner';
import { SegmentedControl } from '../SegmentedControl';
import { Skeleton } from '../Skeleton';
import { Tabs } from '../Tabs';
import type { ActiveTelemetryPoint } from './TelemetryPlotParts';
import { DEFAULT_CHART_WIDTH, TelemetryRechartsPlot } from './TelemetryRechartsPlot';
import { TelemetryTable } from './TelemetryTable';
import { buildPlotSeries, computeSeriesStats, selectXAxisTickTimestamps } from './telemetryMath';
import type { TelemetryRange } from './telemetryMath';
import { DEFAULT_TELEMETRY_CHART_LABELS } from './telemetryTypes';
import type {
  TelemetryChartLabels,
  TelemetryChartProps,
  TelemetryPrimaryColor,
  TelemetrySecondaryColor,
} from './telemetryTypes';

export type { TelemetryChartLabels, TelemetryChartProps, TelemetryPrimaryColor, TelemetrySecondaryColor };

const DEFAULT_RANGES: readonly TelemetryRange[] = ['1h', '6h', '24h', '7d'];

const PRIMARY_LEGEND_DOT: Record<TelemetryPrimaryColor, string> = {
  info: 'bg-info',
  purple: 'bg-series-violet',
  ok: 'bg-ok',
  accent: 'bg-accent',
};

const SECONDARY_LEGEND_DOT: Record<TelemetrySecondaryColor, string> = {
  ok: 'bg-ok',
  teal: 'bg-series-teal',
  purple: 'bg-series-violet',
};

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
  formatDelta,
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
    () =>
      formatDelta ?? ((delta: number) => formatSignedUnitDelta(delta, (absVal) => valueFormatter(absVal))),
    [formatDelta, valueFormatter],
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
  const windowAvg = stats?.avg ?? 0;

  const svgHeight = Math.max(160, height);

  const yMax = useMemo(() => {
    let maxVal = 0;
    for (const pt of sourcePoints) {
      if (effectiveShowPrimary && Number.isFinite(pt.primary) && pt.primary > maxVal) {
        maxVal = pt.primary;
      }
      if (
        effectiveShowSecondary &&
        pt.secondary !== null &&
        pt.secondary !== undefined &&
        Number.isFinite(pt.secondary) &&
        pt.secondary > maxVal
      ) {
        maxVal = pt.secondary;
      }
    }
    if (windowAvg > maxVal) {
      maxVal = windowAvg;
    }
    if (yAxisMax !== undefined && Number.isFinite(yAxisMax)) {
      if (yAxisMax === 100) {
        return Math.max(100, Math.ceil(maxVal / 25) * 25);
      }
      return Math.max(yAxisMax, maxVal * 1.05);
    }
    if (maxVal <= 0) return 10;
    return maxVal * 1.18;
  }, [effectiveShowPrimary, effectiveShowSecondary, sourcePoints, windowAvg, yAxisMax]);

  const axisFormatter = useMemo(
    () =>
      formatAxisTick ??
      ((val: number) => {
        if (!Number.isFinite(val) || val === 0) return '0';
        const formatted = yMax < 1 ? val.toFixed(2) : yMax < 10 ? val.toFixed(1) : String(Math.round(val));
        if (!unit) return formatted;
        return unit === '%' ? `${formatted}%` : `${formatted} ${unit}`;
      }),
    [formatAxisTick, unit, yMax],
  );

  const activeIndex = useMemo(() => {
    const n = sourcePoints.length;
    if (n === 0 || !stats) return null;
    if (scrubIndex !== null && scrubIndex >= 0 && scrubIndex < n) {
      return scrubIndex;
    }
    return stats.peakIndex;
  }, [scrubIndex, sourcePoints.length, stats]);

  const activePoint = useMemo<ActiveTelemetryPoint | null>(() => {
    if (activeIndex === null || !stats) return null;
    const pt = sourcePoints[activeIndex];
    if (!pt || !Number.isFinite(pt.primary)) return null;
    const secVal =
      pt.secondary !== null && pt.secondary !== undefined && Number.isFinite(pt.secondary)
        ? pt.secondary
        : null;
    const total =
      pt.total !== null && pt.total !== undefined && Number.isFinite(pt.total) && pt.total > 0
        ? pt.total
        : null;
    return {
      ts: pt.ts,
      val: pt.primary,
      secVal,
      total,
      delta: pt.primary - windowAvg,
      isPeak: activeIndex === stats.peakIndex,
      inGap: false,
    };
  }, [activeIndex, sourcePoints, stats, windowAvg]);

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
    return `${title} (${primaryLabel}): latest ${valueFormatter(stats.latest)}, minimum ${valueFormatter(stats.min)}, maximum ${valueFormatter(stats.max)}, ${resolvedAverageLabel} ${valueFormatter(windowAvg)}. Use Left and Right arrow keys to inspect samples.`;
  }, [emptyTitle, primaryLabel, resolvedAverageLabel, stats, title, valueFormatter, windowAvg]);

  const resolvedHeadlineDelta = useMemo(() => {
    if (headlineDelta !== undefined) return headlineDelta;
    if (!stats) return null;
    const diff = stats.latest - windowAvg;
    return { value: diff, formatted: deltaFormatter(diff) };
  }, [deltaFormatter, headlineDelta, stats, windowAvg]);

  const HeadingTag = headingLevel;

  return (
    <section
      aria-label={title}
      className={cn(
        'waygate-card flex flex-col gap-3.5 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <HeadingTag className="type-heading text-fg">{title}</HeadingTag>
          {badge ? (
            <span
              translate="no"
              className="type-mono-sm rounded-full border border-line-hairline bg-input px-2.5 py-0.5 text-fg-secondary"
            >
              {badge}
            </span>
          ) : null}
          {headerExtra}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {onRangeChange ? (
            <SegmentedControl
              aria-label={`${title} ${resolvedLabels.timeRange}`}
              value={range}
              onValueChange={onRangeChange}
              options={rangeOptions.map((opt) => ({ value: opt, label: opt }))}
              size="sm"
            />
          ) : null}

          <Button
            variant="ghost"
            size="sm"
            aria-pressed={showTable}
            onClick={() => setShowTable((prev) => !prev)}
          >
            {showTable ? tableToggleLabels.showChart : tableToggleLabels.showTable}
          </Button>

          {drillTo ? <BentoDrillButton to={drillTo} aria-label={drillLabel} /> : null}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        {headlineValue ? (
          <div className="flex flex-wrap items-baseline gap-2">
            <span className="type-kpi num text-fg">{headlineValue}</span>
            {headlineUnit ? <span className="type-kpi-unit text-fg-muted">{headlineUnit}</span> : null}
            {resolvedHeadlineDelta ? (
              <span
                className={cn(
                  'type-mono-sm rounded-full border px-2 py-0.5',
                  resolvedHeadlineDelta.value >= 0
                    ? 'border-ok/35 bg-ok-tint text-ok'
                    : 'border-info/35 bg-info-tint text-info',
                )}
              >
                {resolvedHeadlineDelta.formatted} {resolvedLabels.vsAvg}
              </span>
            ) : null}
          </div>
        ) : tabs && tabs.length > 1 && onTabChange ? (
          <Tabs
            aria-label={`${title} ${resolvedLabels.metric}`}
            value={activeTab}
            onValueChange={(next) => {
              setScrubIndex(null);
              setShowPrimary(true);
              setShowSecondary(true);
              onTabChange(next);
            }}
            items={tabs}
          />
        ) : (
          <span className="type-meta text-fg-secondary">{primaryLabel}</span>
        )}

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-pressed={effectiveShowPrimary}
            onClick={() => handleToggleSeries('primary')}
            className={cn(
              'waygate-touch-target inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[0.75rem] transition-[opacity,border-color] duration-150 ease-out',
              effectiveShowPrimary
                ? 'border-line-rim bg-elevated text-fg'
                : 'border-line-divider bg-input text-fg-muted opacity-55',
            )}
          >
            <span
              className={cn('size-2 rounded-full', PRIMARY_LEGEND_DOT[primaryColor])}
              aria-hidden="true"
            />
            <span>{primaryLabel}</span>
          </button>

          {secondaryLabel && hasSecondaryData ? (
            <button
              type="button"
              aria-pressed={effectiveShowSecondary}
              onClick={() => handleToggleSeries('secondary')}
              className={cn(
                'waygate-touch-target inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[0.75rem] transition-[opacity,border-color] duration-150 ease-out',
                effectiveShowSecondary
                  ? 'border-line-rim bg-elevated text-fg'
                  : 'border-line-divider bg-input text-fg-muted opacity-55',
              )}
            >
              <span
                className={cn('size-2 rounded-full', SECONDARY_LEGEND_DOT[secondaryColor])}
                aria-hidden="true"
              />
              <span>{secondaryLabel}</span>
            </button>
          ) : null}
        </div>
      </div>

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
        <div className="flex min-h-[180px] flex-col items-center justify-center gap-1 rounded-md border border-line-divider bg-input p-6 text-center">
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
        <TelemetryRechartsPlot
          builtSeries={builtSeries}
          range={range}
          svgHeight={svgHeight}
          yMax={yMax}
          yTicks={yTicks}
          yAxisWidth={yAxisWidth}
          xAxisTicks={xAxisTicks}
          stats={stats}
          windowAvg={windowAvg}
          activePoint={activePoint}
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
