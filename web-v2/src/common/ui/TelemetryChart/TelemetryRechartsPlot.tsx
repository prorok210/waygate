import { useCallback, useId, useState } from 'react';
import type { KeyboardEvent } from 'react';
import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceArea,
  ReferenceDot,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { AveragePillLabel, ObsidianReadoutCard, XAxisTick, YAxisTick } from './TelemetryPlotParts';
import type { ActiveTelemetryPoint, RefLineLabelViewBox, TelemetryChartDatum } from './TelemetryPlotParts';
import type { SeriesStats, TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';
import type { TelemetryPrimaryColor, TelemetrySecondaryColor } from './telemetryTypes';

export const DEFAULT_CHART_WIDTH = 640;
export type { ActiveTelemetryPoint, TelemetryChartDatum };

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

export interface TelemetryRechartsPlotProps {
  points: readonly TelemetrySeriesPoint[];
  chartData: readonly TelemetryChartDatum[];
  range: TelemetryRange;
  svgHeight: number;
  yMax: number;
  yTicks: readonly number[];
  xTickIndices: readonly number[];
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
  summaryAriaLabel: string;
  reducedMotion: boolean;
  valueFormatter: (val: number) => string;
  axisFormatter: (val: number) => string;
  onKeyDown: (event: KeyboardEvent<HTMLDivElement>) => void;
}

export function TelemetryRechartsPlot({
  points,
  chartData,
  range,
  svgHeight,
  yMax,
  yTicks,
  xTickIndices,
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
  summaryAriaLabel,
  reducedMotion,
  valueFormatter,
  axisFormatter,
  onKeyDown,
}: TelemetryRechartsPlotProps) {
  const uid = useId().replace(/:/g, '');
  const primaryGradId = `wg-tc-primary-${uid}`;
  const secondaryGradId = `wg-tc-secondary-${uid}`;
  const hatchPatternId = `wg-tc-hatch-${uid}`;
  const [isPointerHovering, setIsPointerHovering] = useState(false);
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

  const primaryStroke = PRIMARY_STROKE_VAR[primaryColor];
  const secondaryStroke = SECONDARY_STROKE_VAR[secondaryColor];

  const xDomain: [number, number] = points.length > 1 ? [0, points.length - 1] : [-0.5, 0.5];
  const alignAverageRight = Boolean(
    activePoint && points.length > 1 && activePoint.index < points.length * 0.45,
  );

  return (
    <div
      role="img"
      tabIndex={0}
      aria-label={summaryAriaLabel}
      onKeyDown={onKeyDown}
      className="relative w-full rounded-md select-none focus-visible:outline-2 focus-visible:outline-focus-ring focus-visible:outline-offset-2"
    >
      {activePoint && !isPointerHovering ? (
        <ObsidianReadoutCard
          ts={activePoint.ts}
          val={activePoint.val}
          secVal={activePoint.secVal}
          deltaPct={activePoint.deltaPct}
          isPeak={activePoint.isPeak}
          range={range}
          peakLabel={peakLabel}
          vsAvgLabel={vsAvgLabel}
          effectiveShowSecondary={effectiveShowSecondary}
          valueFormatter={valueFormatter}
          className="z-10 mb-2 sm:absolute sm:top-1 sm:right-2 sm:mb-0"
        />
      ) : null}

      <div
        ref={measureHostRef}
        className="w-full min-w-0 cursor-crosshair"
        style={{ height: `${svgHeight}px` }}
      >
        <ResponsiveContainer
          width={hasLayoutBox ? '100%' : DEFAULT_CHART_WIDTH}
          height={svgHeight}
          minWidth={0}
          initialDimension={{ width: DEFAULT_CHART_WIDTH, height: svgHeight }}
        >
          <AreaChart
            data={[...chartData]}
            margin={{ top: 16, right: 16, left: 0, bottom: 4 }}
            accessibilityLayer={false}
            onMouseMove={(state) => {
              const hasActive = Boolean(state && state.isTooltipActive);
              setIsPointerHovering((prev) => (prev === hasActive ? prev : hasActive));
            }}
            onMouseLeave={() => setIsPointerHovering(false)}
          >
            <defs>
              <linearGradient id={primaryGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={primaryStroke} stopOpacity={0.32} />
                <stop offset="100%" stopColor={primaryStroke} stopOpacity={0} />
              </linearGradient>

              <linearGradient id={secondaryGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={secondaryStroke} stopOpacity={0.24} />
                <stop offset="100%" stopColor={secondaryStroke} stopOpacity={0} />
              </linearGradient>

              <pattern
                id={hatchPatternId}
                width={6}
                height={6}
                patternUnits="userSpaceOnUse"
                patternTransform="rotate(45)"
              >
                <line x1={0} y1={0} x2={0} y2={6} stroke="var(--hatch-stroke-violet)" strokeWidth={1} />
              </pattern>
            </defs>

            <CartesianGrid vertical={false} stroke="var(--color-line-divider)" />

            <XAxis
              dataKey="index"
              type="number"
              domain={xDomain}
              ticks={[...xTickIndices]}
              interval={0}
              tickLine={false}
              axisLine={false}
              tick={(tickProps) => (
                <XAxisTick {...tickProps} points={points} xTickIndices={xTickIndices} range={range} />
              )}
            />

            <YAxis
              domain={[0, yMax]}
              ticks={[...yTicks]}
              width={48}
              tickLine={false}
              axisLine={false}
              tick={(tickProps) => <YAxisTick {...tickProps} axisFormatter={axisFormatter} />}
            />

            {stats && stats.peakWindowEndIdx > stats.peakWindowStartIdx ? (
              <ReferenceArea
                x1={stats.peakWindowStartIdx}
                x2={stats.peakWindowEndIdx}
                className="telemetry-peak-area"
                fill={`url(#${hatchPatternId})`}
                stroke="var(--hatch-stroke-violet)"
                strokeWidth={1}
                ifOverflow="extendDomain"
              />
            ) : null}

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
                connectNulls
                isAnimationActive={false}
                dot={false}
                activeDot={{
                  r: 4,
                  fill: 'var(--color-canvas)',
                  stroke: secondaryStroke,
                  strokeWidth: 2,
                }}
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
                connectNulls
                isAnimationActive={false}
                dot={
                  points.length === 1
                    ? {
                        r: 4,
                        fill: primaryStroke,
                        stroke: 'var(--color-canvas)',
                        strokeWidth: 2,
                      }
                    : false
                }
                activeDot={{
                  r: 4.5,
                  fill: 'var(--color-canvas)',
                  stroke: primaryStroke,
                  strokeWidth: 2,
                }}
              />
            ) : null}

            {activePoint && !isPointerHovering ? (
              <ReferenceLine
                x={activePoint.index}
                stroke="var(--color-focus-ring)"
                strokeOpacity={0.45}
                strokeWidth={1}
                strokeDasharray="3 3"
              />
            ) : null}

            {activePoint && !isPointerHovering && effectiveShowPrimary ? (
              <ReferenceDot
                x={activePoint.index}
                y={activePoint.val}
                r={reducedMotion ? 4.5 : 5}
                fill="var(--color-canvas)"
                stroke="var(--color-focus-ring)"
                strokeWidth={2}
              />
            ) : null}

            <Tooltip
              isAnimationActive={false}
              cursor={{
                stroke: 'var(--color-focus-ring)',
                strokeOpacity: 0.45,
                strokeWidth: 1,
                strokeDasharray: '3 3',
              }}
              content={(tooltipProps) => {
                if (!tooltipProps.active || !tooltipProps.payload || tooltipProps.payload.length === 0) {
                  return null;
                }
                const datum = tooltipProps.payload[0]?.payload as TelemetryChartDatum | undefined;
                if (!datum || datum.primary === null || !Number.isFinite(datum.primary)) {
                  return null;
                }
                const deltaPct = windowAvg > 0 ? ((datum.primary - windowAvg) / windowAvg) * 100 : 0;
                return (
                  <ObsidianReadoutCard
                    ts={datum.ts}
                    val={datum.primary}
                    secVal={datum.secondary}
                    deltaPct={deltaPct}
                    isPeak={stats !== null && datum.index === stats.peakIndex}
                    range={range}
                    peakLabel={peakLabel}
                    vsAvgLabel={vsAvgLabel}
                    effectiveShowSecondary={effectiveShowSecondary}
                    valueFormatter={valueFormatter}
                  />
                );
              }}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
