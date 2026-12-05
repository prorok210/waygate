import { useCallback, useId, useMemo, useState } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceDot,
  ReferenceLine,
  ResponsiveContainer,
  XAxis,
  YAxis,
} from 'recharts';
import { AveragePillLabel, ObsidianReadoutCard, XAxisTick, YAxisTick } from './TelemetryPlotParts';
import type { ActiveTelemetryPoint, RefLineLabelViewBox } from './TelemetryPlotParts';
import { interpolateSeriesAtTs } from './telemetryMath';
import type { BuiltPlotSeries, PlotSeriesDatum, SeriesStats, TelemetryRange } from './telemetryMath';
import type { TelemetryPrimaryColor, TelemetrySecondaryColor } from './telemetryTypes';

export const DEFAULT_CHART_WIDTH = 640;
export type { ActiveTelemetryPoint };

const PLOT_MARGIN = { top: 16, right: 16, left: 0, bottom: 4 } as const;

const PRIMARY_STROKE_VAR: Record<TelemetryPrimaryColor, string> = {
  info: 'var(--color-info)',
  purple: 'var(--color-series-violet)',
  ok: 'var(--color-ok)',
  accent: 'var(--color-accent)',
};

const SECONDARY_STROKE_VAR: Record<TelemetrySecondaryColor, string> = {
  ok: 'var(--color-ok)',
  teal: 'var(--color-series-teal)',
  purple: 'var(--color-series-violet)',
};

interface AreaDotProps {
  cx?: number;
  cy?: number;
  index?: number;
  value?: number | null;
}

function makeIsolatedDotRenderer(
  plotPoints: readonly PlotSeriesDatum[],
  field: 'primary' | 'secondary',
  stroke: string,
) {
  return function renderDot(props: AreaDotProps) {
    const idx = props.index ?? -1;
    const cx = props.cx;
    const cy = props.cy;
    if (
      idx < 0 ||
      idx >= plotPoints.length ||
      cx === undefined ||
      cy === undefined ||
      !Number.isFinite(cx) ||
      !Number.isFinite(cy)
    ) {
      return <g key={`${field}-empty-${idx}`} />;
    }
    const curr = plotPoints[idx];
    if (!curr || curr.isGap || curr[field] === null) {
      return <g key={`${field}-null-${idx}`} />;
    }
    const prev = idx > 0 ? plotPoints[idx - 1] : undefined;
    const next = idx < plotPoints.length - 1 ? plotPoints[idx + 1] : undefined;
    const prevNull = !prev || prev.isGap || prev[field] === null;
    const nextNull = !next || next.isGap || next[field] === null;
    if (!prevNull || !nextNull) {
      return <g key={`${field}-line-${idx}`} />;
    }
    return (
      <circle
        key={`${field}-dot-${idx}`}
        cx={cx}
        cy={cy}
        r={4}
        fill={stroke}
        stroke="var(--color-canvas)"
        strokeWidth={2}
      />
    );
  };
}

export interface TelemetryRechartsPlotProps {
  builtSeries: BuiltPlotSeries;
  range: TelemetryRange;
  svgHeight: number;
  yMax: number;
  yTicks: readonly number[];
  yAxisWidth: number;
  xAxisTicks: readonly number[];
  stats: SeriesStats | null;
  windowAvg: number;
  activePoint: ActiveTelemetryPoint | null;
  primaryLabel: string;
  secondaryLabel: string | null;
  primaryColor?: TelemetryPrimaryColor;
  secondaryColor?: TelemetrySecondaryColor;
  effectiveShowPrimary: boolean;
  effectiveShowSecondary: boolean;
  averageText: string;
  averagePillWidth: number;
  peakLabel?: string;
  vsAvgLabel?: string;
  noSampleLabel?: string;
  summaryAriaLabel: string;
  reducedMotion: boolean;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
  deltaFormatter: (delta: number) => string;
  axisFormatter: (val: number) => string;
  onKeyDown: (event: KeyboardEvent<HTMLDivElement>) => void;
}

export function TelemetryRechartsPlot({
  builtSeries,
  range,
  svgHeight,
  yMax,
  yTicks,
  yAxisWidth,
  xAxisTicks,
  stats,
  windowAvg,
  activePoint,
  primaryLabel,
  secondaryLabel,
  primaryColor = 'info',
  secondaryColor = 'ok',
  effectiveShowPrimary,
  effectiveShowSecondary,
  averageText,
  averagePillWidth,
  peakLabel = 'Peak',
  vsAvgLabel = 'vs avg',
  noSampleLabel = 'No sample',
  summaryAriaLabel,
  reducedMotion,
  valueFormatter,
  totalFormatter,
  deltaFormatter,
  axisFormatter,
  onKeyDown,
}: TelemetryRechartsPlotProps) {
  const uid = useId().replace(/:/g, '');
  const primaryGradId = `wg-tc-primary-${uid}`;
  const secondaryGradId = `wg-tc-secondary-${uid}`;
  const [hoverTs, setHoverTs] = useState<number | null>(null);
  const [hasLayoutBox, setHasLayoutBox] = useState(false);

  const measureHostRef = useCallback((node: HTMLDivElement | null) => {
    if (!node) return;
    if (node.clientWidth > 0) {
      setHasLayoutBox(true);
      return;
    }
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => {
      if (node.clientWidth > 0) {
        setHasLayoutBox(true);
        observer.disconnect();
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  const { sourcePoints, plotPoints, minTs, maxTs } = builtSeries;
  const primaryStroke = PRIMARY_STROKE_VAR[primaryColor];
  const secondaryStroke = SECONDARY_STROKE_VAR[secondaryColor];

  const xDomain: [number, number] = maxTs > minTs ? [minTs, maxTs] : [minTs - 30, minTs + 30];

  const updatePointerTs = useCallback(
    (event: PointerEvent<HTMLDivElement>) => {
      if (sourcePoints.length === 0) return;
      if (maxTs <= minTs) {
        setHoverTs(minTs);
        return;
      }
      const host = event.currentTarget;
      const gridEl = host.querySelector('.recharts-cartesian-grid');
      const gridRect = gridEl ? gridEl.getBoundingClientRect() : null;
      let plotLeft: number;
      let plotWidth: number;
      if (gridRect && gridRect.width > 1) {
        plotLeft = gridRect.left;
        plotWidth = gridRect.width;
      } else {
        const hostRect = host.getBoundingClientRect();
        if (hostRect.width <= 0) return;
        plotLeft = hostRect.left + yAxisWidth;
        plotWidth = Math.max(1, hostRect.width - yAxisWidth - PLOT_MARGIN.right);
      }
      const ratio = Math.max(0, Math.min(1, (event.clientX - plotLeft) / plotWidth));
      const nextTs = minTs + ratio * (maxTs - minTs);
      setHoverTs(nextTs);
    },
    [maxTs, minTs, sourcePoints.length, yAxisWidth],
  );

  const displayedPoint = useMemo<ActiveTelemetryPoint | null>(() => {
    if (hoverTs === null) return activePoint;
    const sample = interpolateSeriesAtTs(builtSeries, hoverTs);
    if (!sample) return activePoint;
    const peakPoint = stats ? sourcePoints[stats.peakIndex] : undefined;
    const span = Math.max(1, maxTs - minTs);
    const nearPeak =
      Boolean(peakPoint) &&
      !sample.inGap &&
      Math.abs(sample.ts - peakPoint!.ts) <= span * 0.004 &&
      sample.nearestSourceIndex === stats!.peakIndex;
    return {
      ts: sample.ts,
      val: sample.val,
      secVal: sample.secVal,
      total: sample.total,
      delta: sample.val !== null && stats ? sample.val - windowAvg : null,
      isPeak: nearPeak,
      inGap: sample.inGap,
    };
  }, [activePoint, builtSeries, hoverTs, maxTs, minTs, sourcePoints, stats, windowAvg]);

  const alignAverageRight = Boolean(
    displayedPoint && maxTs > minTs && displayedPoint.ts < minTs + (maxTs - minTs) * 0.45,
  );

  const renderPrimaryDot = useMemo(
    () => makeIsolatedDotRenderer(plotPoints, 'primary', primaryStroke),
    [plotPoints, primaryStroke],
  );
  const renderSecondaryDot = useMemo(
    () => makeIsolatedDotRenderer(plotPoints, 'secondary', secondaryStroke),
    [plotPoints, secondaryStroke],
  );

  return (
    <div
      role="img"
      tabIndex={0}
      aria-label={summaryAriaLabel}
      onKeyDown={(event) => {
        setHoverTs(null);
        onKeyDown(event);
      }}
      className="relative w-full rounded-md select-none focus-visible:outline-2 focus-visible:outline-focus-ring focus-visible:outline-offset-2"
    >
      {displayedPoint ? (
        <div className="mb-2 flex min-h-[36px] items-center justify-end">
          <ObsidianReadoutCard
            ts={displayedPoint.ts}
            val={displayedPoint.val}
            secVal={displayedPoint.secVal}
            total={displayedPoint.total}
            delta={displayedPoint.delta}
            isPeak={displayedPoint.isPeak}
            inGap={displayedPoint.inGap}
            range={range}
            peakLabel={peakLabel}
            vsAvgLabel={vsAvgLabel}
            noSampleLabel={noSampleLabel}
            effectiveShowSecondary={effectiveShowSecondary}
            valueFormatter={valueFormatter}
            totalFormatter={totalFormatter}
            deltaFormatter={deltaFormatter}
          />
        </div>
      ) : null}

      <div
        ref={measureHostRef}
        data-testid="telemetry-plot-surface"
        onPointerMove={updatePointerTs}
        onPointerDown={updatePointerTs}
        onPointerLeave={() => setHoverTs(null)}
        className="w-full min-w-0 cursor-crosshair touch-pan-y"
        style={{ height: `${svgHeight}px` }}
      >
        <ResponsiveContainer
          width={hasLayoutBox ? '100%' : DEFAULT_CHART_WIDTH}
          height={svgHeight}
          minWidth={0}
          initialDimension={{ width: DEFAULT_CHART_WIDTH, height: svgHeight }}
        >
          <AreaChart data={[...plotPoints]} margin={PLOT_MARGIN} accessibilityLayer={false}>
            <defs>
              <linearGradient id={primaryGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={primaryStroke} stopOpacity={0.32} />
                <stop offset="100%" stopColor={primaryStroke} stopOpacity={0} />
              </linearGradient>

              <linearGradient id={secondaryGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={secondaryStroke} stopOpacity={0.24} />
                <stop offset="100%" stopColor={secondaryStroke} stopOpacity={0} />
              </linearGradient>
            </defs>

            <CartesianGrid vertical={false} stroke="var(--color-line-divider)" />

            <XAxis
              dataKey="ts"
              type="number"
              domain={xDomain}
              ticks={[...xAxisTicks]}
              interval={0}
              tickLine={false}
              axisLine={false}
              tick={(tickProps) => <XAxisTick {...tickProps} xAxisTicks={xAxisTicks} range={range} />}
            />

            <YAxis
              domain={[0, yMax]}
              ticks={[...yTicks]}
              width={yAxisWidth}
              tickLine={false}
              axisLine={false}
              tick={(tickProps) => <YAxisTick {...tickProps} axisFormatter={axisFormatter} />}
            />

            {stats ? (
              <ReferenceLine
                y={windowAvg}
                stroke="var(--color-fg-muted)"
                strokeOpacity={0.6}
                strokeWidth={1}
                strokeDasharray="4 4"
                ifOverflow="extendDomain"
                label={(labelProps) => (
                  <AveragePillLabel
                    viewBox={labelProps.viewBox as RefLineLabelViewBox | undefined}
                    text={averageText}
                    pillWidth={averagePillWidth}
                    alignRight={alignAverageRight}
                  />
                )}
              />
            ) : null}

            {effectiveShowSecondary ? (
              <Area
                type="monotone"
                dataKey="secondary"
                name={secondaryLabel ?? 'Secondary'}
                className="telemetry-secondary-area"
                stroke={secondaryStroke}
                strokeWidth={1.75}
                strokeDasharray="4 3"
                strokeLinecap="round"
                fill={`url(#${secondaryGradId})`}
                fillOpacity={1}
                connectNulls={false}
                isAnimationActive={false}
                dot={renderSecondaryDot}
                activeDot={false}
              />
            ) : null}

            {effectiveShowPrimary ? (
              <Area
                type="monotone"
                dataKey="primary"
                name={primaryLabel}
                className="telemetry-primary-area"
                stroke={primaryStroke}
                strokeWidth={2.25}
                strokeLinecap="round"
                fill={`url(#${primaryGradId})`}
                fillOpacity={1}
                connectNulls={false}
                isAnimationActive={false}
                dot={renderPrimaryDot}
                activeDot={false}
              />
            ) : null}

            {displayedPoint ? (
              <ReferenceLine
                x={displayedPoint.ts}
                stroke="var(--color-focus-ring)"
                strokeOpacity={0.55}
                strokeWidth={1}
                strokeDasharray="3 3"
              />
            ) : null}

            {displayedPoint &&
            !displayedPoint.inGap &&
            displayedPoint.secVal !== null &&
            effectiveShowSecondary ? (
              <ReferenceDot
                x={displayedPoint.ts}
                y={displayedPoint.secVal}
                r={4}
                fill="var(--color-canvas)"
                stroke={secondaryStroke}
                strokeWidth={2}
              />
            ) : null}

            {displayedPoint &&
            !displayedPoint.inGap &&
            displayedPoint.val !== null &&
            effectiveShowPrimary ? (
              <ReferenceDot
                x={displayedPoint.ts}
                y={displayedPoint.val}
                r={reducedMotion ? 4.5 : 5}
                fill="var(--color-canvas)"
                stroke={primaryStroke}
                strokeWidth={2}
              />
            ) : null}
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
