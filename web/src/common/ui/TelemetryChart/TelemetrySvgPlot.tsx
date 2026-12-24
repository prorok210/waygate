import { useCallback, useId, useMemo, useState } from 'react';
import type { KeyboardEvent } from 'react';
import { FloatingChartTooltip } from './TelemetryFloatingTooltip';
import {
  AveragePillLabel,
  TelemetryCrosshairLayer,
  TelemetryReferenceLine,
  XAxisTick,
  YAxisTick,
} from './TelemetryPlotParts';
import type { ActiveTelemetryPoint } from './TelemetryPlotParts';
import { buildSeriesGeometry } from './svgGeometry';
import type { BuiltPlotSeries, SeriesStats, TelemetryRange } from './telemetryMath';
import type {
  TelemetryChartReferenceLine,
  TelemetryChartVariant,
  TelemetryPrimaryColor,
  TelemetrySecondaryColor,
} from './telemetryTypes';
import { useTelemetryPointerScrub } from '@/common/hooks/useTelemetryPointerScrub';

export const DEFAULT_CHART_WIDTH = 640;
export type { ActiveTelemetryPoint };

const PLOT_MARGIN = { top: 16, right: 16, bottom: 34 } as const;

const PRIMARY_STROKE_VAR: Record<TelemetryPrimaryColor, string> = {
  info: 'var(--color-info)',
  purple: 'var(--color-series-violet)',
  ok: 'var(--color-ok)',
  accent: 'var(--color-accent)',
  teal: 'var(--color-series-teal)',
};

const SECONDARY_STROKE_VAR: Record<TelemetrySecondaryColor, string> = {
  ok: 'var(--color-ok)',
  teal: 'var(--color-series-teal)',
  purple: 'var(--color-series-violet)',
};

export interface TelemetrySvgPlotProps {
  variant?: TelemetryChartVariant;
  hasSecondaryData?: boolean;
  builtSeries: BuiltPlotSeries;
  range: TelemetryRange;
  svgHeight: number;
  yMax: number;
  yTicks: readonly number[];
  yAxisWidth: number;
  xAxisTicks: readonly number[];
  stats: SeriesStats | null;
  windowAvg: number;
  referenceLine?: TelemetryChartReferenceLine;
  displayedPoint: ActiveTelemetryPoint | null;
  isInspecting: boolean;
  onHoverTsChange: (ts: number | null) => void;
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

export function TelemetrySvgPlot({
  variant = 'default',
  hasSecondaryData = false,
  builtSeries,
  range,
  svgHeight,
  yMax,
  yTicks,
  yAxisWidth,
  xAxisTicks,
  stats,
  windowAvg,
  referenceLine,
  displayedPoint,
  isInspecting,
  onHoverTsChange,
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
}: TelemetrySvgPlotProps) {
  const uid = useId().replace(/:/g, '');
  const primaryGradId = `wg-tc-primary-${uid}`;
  const secondaryGradId = `wg-tc-secondary-${uid}`;
  const [measuredWidth, setMeasuredWidth] = useState<number | null>(null);
  const [hoverY, setHoverY] = useState<number | null>(null);
  const isClean = variant === 'clean';
  const { sourcePoints, plotPoints, minTs, maxTs } = builtSeries;

  const {
    bindHostElement,
    refreshCachedRect,
    cancelPendingRaf,
    handlePointerEnter,
    handlePointerDown,
    handlePointerMove,
    handlePointerLeave,
  } = useTelemetryPointerScrub({
    sourceCount: sourcePoints.length,
    minTs,
    maxTs,
    yAxisWidth,
    rightMargin: PLOT_MARGIN.right,
    onHoverTsChange,
    onHoverYChange: setHoverY,
  });

  const measureHostRef = useCallback(
    (node: HTMLDivElement | null) => {
      bindHostElement(node);
      if (!node) return;
      const syncWidth = (candidate?: number) => {
        const next = Math.round(candidate && candidate > 0 ? candidate : node.clientWidth);
        if (next > 0) {
          setMeasuredWidth(next);
        }
        refreshCachedRect(node);
      };
      syncWidth();
      if (typeof ResizeObserver === 'undefined') {
        return () => cancelPendingRaf();
      }
      const observer = new ResizeObserver((entries) => {
        const rectWidth = entries[0]?.contentRect.width;
        syncWidth(rectWidth);
      });
      observer.observe(node);
      return () => {
        observer.disconnect();
        cancelPendingRaf();
      };
    },
    [bindHostElement, cancelPendingRaf, refreshCachedRect],
  );

  const chartWidth = measuredWidth && measuredWidth > 0 ? measuredWidth : DEFAULT_CHART_WIDTH;
  const plotLeft = yAxisWidth;
  const plotTop = PLOT_MARGIN.top;
  const plotBottom = Math.max(plotTop + 1, svgHeight - PLOT_MARGIN.bottom);
  const plotWidth = Math.max(1, chartWidth - plotLeft - PLOT_MARGIN.right);
  const plotHeight = Math.max(1, plotBottom - plotTop);

  const primaryStroke = PRIMARY_STROKE_VAR[primaryColor];
  const secondaryStroke = SECONDARY_STROKE_VAR[secondaryColor];

  const [domainMinTs, domainMaxTs] = maxTs > minTs ? [minTs, maxTs] : [minTs - 30, minTs + 30];
  const domainSpan = Math.max(1, domainMaxTs - domainMinTs);
  const safeYMax = Math.max(1e-9, yMax);

  const xScale = useCallback(
    (ts: number) => plotLeft + ((ts - domainMinTs) / domainSpan) * plotWidth,
    [domainMinTs, domainSpan, plotLeft, plotWidth],
  );

  const yScale = useCallback(
    (val: number) => plotBottom - (Math.max(0, Math.min(safeYMax, val)) / safeYMax) * plotHeight,
    [plotBottom, plotHeight, safeYMax],
  );

  const primaryGeometry = useMemo(
    () =>
      effectiveShowPrimary ? buildSeriesGeometry(plotPoints, 'primary', xScale, yScale, plotBottom) : null,
    [effectiveShowPrimary, plotBottom, plotPoints, xScale, yScale],
  );

  const secondaryGeometry = useMemo(
    () =>
      effectiveShowSecondary
        ? buildSeriesGeometry(plotPoints, 'secondary', xScale, yScale, plotBottom)
        : null,
    [effectiveShowSecondary, plotBottom, plotPoints, xScale, yScale],
  );

  const alignAverageRight = Boolean(
    displayedPoint && maxTs > minTs && displayedPoint.ts < minTs + (maxTs - minTs) * 0.45,
  );
  const showCrosshair = Boolean(displayedPoint) && isInspecting;
  const showAvgRefLine = Boolean(stats) && (!isClean || !hasSecondaryData);
  const avgY = yScale(windowAvg);
  const crosshairX = displayedPoint ? xScale(displayedPoint.ts) : 0;
  const tooltipAlignLeft = crosshairX > plotLeft + plotWidth * 0.56;
  const rawAnchorY =
    hoverY !== null
      ? hoverY
      : displayedPoint && !displayedPoint.inGap && displayedPoint.val !== null && effectiveShowPrimary
        ? yScale(displayedPoint.val)
        : displayedPoint && !displayedPoint.inGap && displayedPoint.secVal !== null && effectiveShowSecondary
          ? yScale(displayedPoint.secVal)
          : plotTop + plotHeight / 2;
  const tooltipY = Math.max(0, Math.min(svgHeight, rawAnchorY));
  const tooltipYAnchorPct = svgHeight > 0 ? Math.max(0, Math.min(100, (tooltipY / svgHeight) * 100)) : 50;
  const refLineY = referenceLine ? yScale(referenceLine.value) : null;

  return (
    <div
      role="img"
      tabIndex={0}
      aria-label={summaryAriaLabel}
      onKeyDown={(event) => {
        cancelPendingRaf();
        onHoverTsChange(null);
        setHoverY(null);
        onKeyDown(event);
      }}
      className="relative w-full rounded-md select-none focus-visible:outline-2 focus-visible:outline-focus-ring focus-visible:outline-offset-2"
    >
      <div
        ref={measureHostRef}
        data-testid="telemetry-plot-surface"
        onPointerEnter={handlePointerEnter}
        onPointerMove={handlePointerMove}
        onPointerDown={handlePointerDown}
        onPointerLeave={handlePointerLeave}
        className="relative w-full min-w-0 cursor-crosshair touch-pan-y"
        style={{ height: `${svgHeight}px` }}
      >
        {showCrosshair && displayedPoint ? (
          <FloatingChartTooltip
            point={displayedPoint}
            range={range}
            x={crosshairX}
            y={tooltipY}
            yAnchorPct={tooltipYAnchorPct}
            alignLeft={tooltipAlignLeft}
            primaryLabel={primaryLabel}
            secondaryLabel={secondaryLabel}
            primaryColor={primaryColor}
            secondaryColor={secondaryColor}
            hasSecondaryData={hasSecondaryData}
            effectiveShowPrimary={effectiveShowPrimary}
            effectiveShowSecondary={effectiveShowSecondary}
            showDelta={!isClean}
            peakLabel={peakLabel}
            vsAvgLabel={vsAvgLabel}
            noSampleLabel={noSampleLabel}
            valueFormatter={valueFormatter}
            totalFormatter={totalFormatter}
            deltaFormatter={deltaFormatter}
          />
        ) : null}
        <svg
          data-testid="telemetry-svg"
          width={chartWidth}
          height={svgHeight}
          viewBox={`0 0 ${chartWidth} ${svgHeight}`}
          aria-hidden="true"
          className="telemetry-svg-surface block h-full w-full overflow-visible"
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
          </defs>

          <g data-testid="telemetry-grid">
            {yTicks.map((tick) => {
              const y = yScale(tick);
              return (
                <line
                  key={`grid-${tick}`}
                  x1={plotLeft}
                  x2={plotLeft + plotWidth}
                  y1={y}
                  y2={y}
                  stroke="var(--color-line-divider)"
                  strokeWidth={1}
                />
              );
            })}
          </g>

          <g>
            {yTicks.map((tick) => (
              <YAxisTick
                key={`ytick-${tick}`}
                x={plotLeft - 8}
                y={yScale(tick)}
                payload={{ value: tick }}
                axisFormatter={axisFormatter}
              />
            ))}
          </g>

          <g>
            {xAxisTicks.map((ts) => (
              <XAxisTick
                key={`xtick-${ts}`}
                x={xScale(ts)}
                y={plotBottom + 8}
                payload={{ value: ts }}
                xAxisTicks={xAxisTicks}
                range={range}
              />
            ))}
          </g>

          {showAvgRefLine ? (
            <line
              x1={plotLeft}
              x2={plotLeft + plotWidth}
              y1={avgY}
              y2={avgY}
              stroke="var(--color-fg-muted)"
              strokeOpacity={isClean ? 0.35 : 0.6}
              strokeWidth={1}
              strokeDasharray="4 4"
            />
          ) : null}

          {referenceLine && refLineY !== null ? (
            <TelemetryReferenceLine
              plotLeft={plotLeft}
              plotTop={plotTop}
              plotWidth={plotWidth}
              y={refLineY}
              label={referenceLine.label}
              tone={referenceLine.tone}
            />
          ) : null}

          {secondaryGeometry ? (
            <g className="telemetry-secondary-area">
              {secondaryGeometry.areaPath ? (
                <path d={secondaryGeometry.areaPath} fill={`url(#${secondaryGradId})`} stroke="none" />
              ) : null}
              {secondaryGeometry.linePath ? (
                <path
                  className="telemetry-area-curve"
                  d={secondaryGeometry.linePath}
                  fill="none"
                  stroke={secondaryStroke}
                  strokeWidth={1.75}
                  strokeDasharray="4 3"
                  strokeLinecap="round"
                />
              ) : null}
              {secondaryGeometry.isolatedDots.map((dot) => (
                <circle
                  key={dot.key}
                  cx={dot.x}
                  cy={dot.y}
                  r={4}
                  fill={secondaryStroke}
                  stroke="var(--color-canvas)"
                  strokeWidth={2}
                />
              ))}
            </g>
          ) : null}

          {primaryGeometry ? (
            <g className="telemetry-primary-area">
              {primaryGeometry.areaPath ? (
                <path d={primaryGeometry.areaPath} fill={`url(#${primaryGradId})`} stroke="none" />
              ) : null}
              {primaryGeometry.linePath ? (
                <path
                  className="telemetry-area-curve"
                  d={primaryGeometry.linePath}
                  fill="none"
                  stroke={primaryStroke}
                  strokeWidth={2.25}
                  strokeLinecap="round"
                />
              ) : null}
              {primaryGeometry.isolatedDots.map((dot) => (
                <circle
                  key={dot.key}
                  cx={dot.x}
                  cy={dot.y}
                  r={4}
                  fill={primaryStroke}
                  stroke="var(--color-canvas)"
                  strokeWidth={2}
                />
              ))}
            </g>
          ) : null}

          {showAvgRefLine && !isClean ? (
            <AveragePillLabel
              viewBox={{ x: plotLeft, y: avgY, width: plotWidth, height: 0 }}
              text={averageText}
              pillWidth={averagePillWidth}
              alignRight={alignAverageRight}
            />
          ) : null}

          {showCrosshair && displayedPoint ? (
            <TelemetryCrosshairLayer
              point={displayedPoint}
              crosshairX={crosshairX}
              plotTop={plotTop}
              plotBottom={plotBottom}
              primaryStroke={primaryStroke}
              secondaryStroke={secondaryStroke}
              effectiveShowPrimary={effectiveShowPrimary}
              effectiveShowSecondary={effectiveShowSecondary}
              reducedMotion={reducedMotion}
              yScale={yScale}
            />
          ) : null}
        </svg>
      </div>
    </div>
  );
}
