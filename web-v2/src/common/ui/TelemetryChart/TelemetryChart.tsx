import { useCallback, useMemo, useState } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { BentoDrillButton } from '../BentoDrillButton';
import { Button } from '../Button';
import { InlineAlertBanner } from '../InlineAlertBanner';
import { SegmentedControl } from '../SegmentedControl';
import { Skeleton } from '../Skeleton';
import { Tabs } from '../Tabs';
import { PAD_BOTTOM, PAD_LEFT, PAD_RIGHT, PAD_TOP, SVG_WIDTH, TelemetrySvgPlot } from './TelemetrySvgPlot';
import { TelemetryTable } from './TelemetryTable';
import { observeElementWidth } from './observeWidth';
import { buildSmoothSvgPath, computeSeriesStats, selectXAxisTickIndices } from './telemetryMath';
import type { SvgPointCoord, TelemetryRange } from './telemetryMath';
import { DEFAULT_TELEMETRY_CHART_LABELS } from './telemetryTypes';
import type { TelemetryChartLabels, TelemetryChartProps } from './telemetryTypes';

export type { TelemetryChartLabels, TelemetryChartProps };

const DEFAULT_RANGES: readonly TelemetryRange[] = ['1h', '6h', '24h', '7d'];

export function TelemetryChart({
  title,
  headingLevel = 'h2',
  badge,
  headerExtra,
  points,
  primaryLabel,
  secondaryLabel = null,
  unit,
  formatValue,
  formatAxisTick,
  yAxisMax,
  range = '1h',
  onRangeChange,
  rangeOptions = DEFAULT_RANGES,
  tabs,
  activeTab,
  onTabChange,
  headlineValue,
  headlineUnit,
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
  const [measuredWidth, setMeasuredWidth] = useState(0);

  const plotContainerRef = useCallback((node: HTMLDivElement | null) => {
    if (!node) return;
    return observeElementWidth(node, (nextWidth) => {
      setMeasuredWidth((prev) => (prev === nextWidth ? prev : nextWidth));
    });
  }, []);

  const valueFormatter = useMemo(
    () =>
      formatValue ??
      ((val: number) => {
        const formatted = Number.isFinite(val) ? val.toFixed(1) : '0.0';
        return unit ? `${formatted} ${unit}` : formatted;
      }),
    [formatValue, unit],
  );

  const hasSecondaryData = useMemo(
    () => Boolean(secondaryLabel) && points.some((pt) => pt.secondary !== undefined && pt.secondary !== null),
    [points, secondaryLabel],
  );

  const effectiveShowPrimary = hasSecondaryData ? showPrimary : true;
  const effectiveShowSecondary = hasSecondaryData ? showSecondary : false;

  const primaryValues = useMemo(() => points.map((pt) => pt.primary), [points]);
  const stats = useMemo(() => computeSeriesStats(primaryValues), [primaryValues]);
  const windowAvg = stats?.avg ?? 0;

  const svgWidth = Math.max(320, Math.round(measuredWidth || SVG_WIDTH));
  const plotWidth = svgWidth - PAD_LEFT - PAD_RIGHT;
  const svgHeight = Math.max(160, height);
  const plotBottom = svgHeight - PAD_BOTTOM;
  const plotHeight = plotBottom - PAD_TOP;

  const yMax = useMemo(() => {
    let maxVal = 0;
    for (const pt of points) {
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
      return Math.max(yAxisMax, Math.ceil(maxVal / 25) * 25);
    }
    if (maxVal <= 0) return 10;
    return maxVal * 1.18;
  }, [effectiveShowPrimary, effectiveShowSecondary, points, windowAvg, yAxisMax]);

  const axisFormatter = useMemo(
    () =>
      formatAxisTick ??
      ((val: number) => {
        if (!Number.isFinite(val) || val === 0) return '0';
        if (yMax < 1) return val.toFixed(2);
        if (yMax < 10) return val.toFixed(1);
        return String(Math.round(val));
      }),
    [formatAxisTick, yMax],
  );

  const geometry = useMemo(() => {
    const n = points.length;
    if (n === 0) return null;

    const toX = (idx: number): number => {
      if (n === 1) return PAD_LEFT + plotWidth / 2;
      return PAD_LEFT + (idx / (n - 1)) * plotWidth;
    };

    const toY = (val: number): number => {
      const ratio = yMax > 0 ? Math.max(0, Math.min(1, val / yMax)) : 0;
      return plotBottom - ratio * plotHeight;
    };

    const primaryByIdx: Array<SvgPointCoord | null> = points.map((pt, idx) =>
      Number.isFinite(pt.primary) ? { x: toX(idx), y: toY(pt.primary) } : null,
    );
    const primaryCoords = primaryByIdx.filter((c): c is SvgPointCoord => c !== null);

    const secondaryCoords: SvgPointCoord[] = [];
    for (let i = 0; i < n; i += 1) {
      const sec = points[i]?.secondary;
      if (sec !== null && sec !== undefined && Number.isFinite(sec)) {
        secondaryCoords.push({ x: toX(i), y: toY(sec) });
      }
    }

    return {
      toX,
      toY,
      primaryByIdx,
      primaryCoords,
      secondaryCoords,
      primaryPaths: buildSmoothSvgPath(primaryCoords, plotBottom, PAD_TOP),
      secondaryPaths: buildSmoothSvgPath(secondaryCoords, plotBottom, PAD_TOP),
      avgY: toY(windowAvg),
    };
  }, [plotBottom, plotHeight, plotWidth, points, windowAvg, yMax]);

  const activeIndex = useMemo(() => {
    const n = points.length;
    if (n === 0 || !stats) return null;
    if (scrubIndex !== null && scrubIndex >= 0 && scrubIndex < n) {
      return scrubIndex;
    }
    return stats.peakIndex;
  }, [points.length, scrubIndex, stats]);

  const activePoint = useMemo(() => {
    if (activeIndex === null || !stats || !geometry) return null;
    const pt = points[activeIndex];
    const coord = geometry.primaryByIdx[activeIndex];
    if (!pt || !coord || !Number.isFinite(pt.primary)) return null;
    const secVal =
      pt.secondary !== null && pt.secondary !== undefined && Number.isFinite(pt.secondary)
        ? pt.secondary
        : null;
    const deltaPct = windowAvg > 0 ? ((pt.primary - windowAvg) / windowAvg) * 100 : 0;
    return {
      index: activeIndex,
      ts: pt.ts,
      val: pt.primary,
      secVal,
      deltaPct,
      coord,
      isPeak: activeIndex === stats.peakIndex,
    };
  }, [activeIndex, geometry, points, stats, windowAvg]);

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

  const handlePointerScrub = (event: PointerEvent<SVGSVGElement>) => {
    const n = points.length;
    if (n === 0) return;
    const rect = event.currentTarget.getBoundingClientRect();
    if (rect.width <= 0) return;
    const relX = ((event.clientX - rect.left) / rect.width) * svgWidth;
    const normalized = Math.max(0, Math.min(1, (relX - PAD_LEFT) / plotWidth));
    const idx = n === 1 ? 0 : Math.round(normalized * (n - 1));
    setScrubIndex(idx);
  };

  const handleSvgKeyDown = (event: KeyboardEvent<SVGSVGElement>) => {
    const n = points.length;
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
    }
  };

  const avgText = `${resolvedAverageLabel} · ${valueFormatter(windowAvg)}`;
  const avgPillWidth = Math.min(plotWidth - 16, Math.max(168, Math.ceil(avgText.length * 6.8 + 20)));
  const xTickIndices = useMemo(() => selectXAxisTickIndices(points.length, 4), [points.length]);
  const yTicks = useMemo(() => [yMax, yMax / 2, 0], [yMax]);

  const summaryAriaLabel = useMemo(() => {
    if (!stats) return `${title}: ${emptyTitle}.`;
    return `${title} (${primaryLabel}): latest ${valueFormatter(stats.latest)}, minimum ${valueFormatter(stats.min)}, maximum ${valueFormatter(stats.max)}, ${resolvedAverageLabel} ${valueFormatter(windowAvg)}. Use Left and Right arrow keys to inspect samples.`;
  }, [emptyTitle, primaryLabel, resolvedAverageLabel, stats, title, valueFormatter, windowAvg]);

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
            {stats ? (
              <span
                className={cn(
                  'type-mono-sm rounded-full border px-2 py-0.5',
                  stats.deltaVsAvgPct >= 0
                    ? 'border-ok/35 bg-ok-tint text-ok'
                    : 'border-info/35 bg-info-tint text-info',
                )}
              >
                {stats.deltaVsAvgPct >= 0 ? '+' : ''}
                {stats.deltaVsAvgPct.toFixed(1)}% {resolvedLabels.vsAvg}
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
            <span className="size-2 rounded-full bg-series-violet" aria-hidden="true" />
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
              <span className="size-2 rounded-full bg-series-teal" aria-hidden="true" />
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
      ) : points.length === 0 || !geometry ? (
        <div className="flex min-h-[180px] flex-col items-center justify-center gap-1 rounded-md border border-line-divider bg-input p-6 text-center">
          <p className="type-table text-fg">{emptyTitle}</p>
          <p className="type-meta text-fg-muted">{emptyDescription}</p>
        </div>
      ) : showTable ? (
        <TelemetryTable
          points={points}
          range={range}
          primaryLabel={primaryLabel}
          secondaryLabel={hasSecondaryData ? secondaryLabel : null}
          averageValue={windowAvg}
          averageLabel={resolvedAverageLabel}
          timestampLabel={resolvedLabels.timestampUtc}
          vsPrefix={resolvedLabels.vsPrefix}
          formatValue={valueFormatter}
        />
      ) : (
        <TelemetrySvgPlot
          points={points}
          range={range}
          svgWidth={svgWidth}
          svgHeight={svgHeight}
          plotWidth={plotWidth}
          plotHeight={plotHeight}
          plotBottom={plotBottom}
          yTicks={yTicks}
          xTickIndices={xTickIndices}
          geometry={geometry}
          stats={stats}
          activePoint={activePoint}
          effectiveShowPrimary={effectiveShowPrimary}
          effectiveShowSecondary={effectiveShowSecondary}
          averageText={avgText}
          averagePillWidth={avgPillWidth}
          peakLabel={resolvedLabels.peak}
          vsAvgLabel={resolvedLabels.vsAvg}
          summaryAriaLabel={summaryAriaLabel}
          reducedMotion={reducedMotion}
          valueFormatter={valueFormatter}
          axisFormatter={axisFormatter}
          onPointerScrub={handlePointerScrub}
          onPointerLeave={() => setScrubIndex(null)}
          onKeyDown={handleSvgKeyDown}
          containerRef={plotContainerRef}
        />
      )}
    </section>
  );
}
