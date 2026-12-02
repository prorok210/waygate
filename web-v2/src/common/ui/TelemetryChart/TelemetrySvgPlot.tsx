import { useId } from 'react';
import type { KeyboardEvent, PointerEvent, Ref } from 'react';
import { cn } from '@/common/cn';
import { formatChartAxisTimestamp, formatChartTooltipTimestamp } from './telemetryMath';
import type { SeriesStats, SvgPointCoord, TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';

export const SVG_WIDTH = 640;
export const PAD_LEFT = 48;
export const PAD_RIGHT = 16;
export const PAD_TOP = 16;
export const PAD_BOTTOM = 26;

export interface ActiveTelemetryPoint {
  index: number;
  ts: number;
  val: number;
  secVal: number | null;
  deltaPct: number;
  coord: SvgPointCoord;
  isPeak: boolean;
}

export interface TelemetryChartGeometry {
  toX: (idx: number) => number;
  toY: (val: number) => number;
  primaryCoords: SvgPointCoord[];
  secondaryCoords: SvgPointCoord[];
  primaryPaths: { linePath: string; areaPath: string };
  secondaryPaths: { linePath: string; areaPath: string };
  avgY: number;
}

export interface TelemetrySvgPlotProps {
  points: readonly TelemetrySeriesPoint[];
  range: TelemetryRange;
  svgWidth?: number;
  svgHeight: number;
  plotWidth: number;
  plotHeight: number;
  plotBottom: number;
  yTicks: readonly number[];
  xTickIndices: readonly number[];
  geometry: TelemetryChartGeometry;
  stats: SeriesStats | null;
  activePoint: ActiveTelemetryPoint | null;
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
  onPointerScrub: (event: PointerEvent<SVGSVGElement>) => void;
  onPointerLeave: () => void;
  onKeyDown: (event: KeyboardEvent<SVGSVGElement>) => void;
  containerRef?: Ref<HTMLDivElement>;
}

export function TelemetrySvgPlot({
  points,
  range,
  svgWidth = SVG_WIDTH,
  svgHeight,
  plotWidth,
  plotHeight,
  plotBottom,
  yTicks,
  xTickIndices,
  geometry,
  stats,
  activePoint,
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
  onPointerScrub,
  onPointerLeave,
  onKeyDown,
  containerRef,
}: TelemetrySvgPlotProps) {
  const uid = useId().replace(/:/g, '');
  const primaryGradId = `wg-tc-primary-${uid}`;
  const secondaryGradId = `wg-tc-secondary-${uid}`;
  const hatchPatternId = `wg-tc-hatch-${uid}`;
  const plotClipId = `wg-tc-clip-${uid}`;

  return (
    <div ref={containerRef} className="relative w-full">
      {activePoint ? (
        <div
          data-testid="telemetry-chart-tooltip"
          aria-live="polite"
          className="pointer-events-none z-10 mb-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-md border border-line-rim bg-elevated px-3 py-2 shadow-overlay sm:absolute sm:top-1 sm:right-2 sm:mb-0"
        >
          <div className="flex items-center gap-2">
            <span className="type-mono-sm text-fg-secondary">
              {formatChartTooltipTimestamp(activePoint.ts, range)}
              {activePoint.isPeak ? ` · ${peakLabel}` : ''}
            </span>
            <span className="type-mono-sm font-semibold text-fg">{valueFormatter(activePoint.val)}</span>
            {effectiveShowSecondary && activePoint.secVal !== null ? (
              <span className="type-mono-sm text-series-teal">/ {valueFormatter(activePoint.secVal)}</span>
            ) : null}
          </div>
          <span
            className={cn(
              'type-mono-sm rounded-full border px-2 py-0.5',
              activePoint.deltaPct >= 0
                ? 'border-ok/35 bg-ok-tint text-ok'
                : 'border-crit/35 bg-crit-tint text-crit',
            )}
          >
            {activePoint.deltaPct >= 0 ? '↑ +' : '↓ '}
            {activePoint.deltaPct.toFixed(1)}% {vsAvgLabel}
          </span>
        </div>
      ) : null}

      <svg
        role="img"
        tabIndex={0}
        aria-label={summaryAriaLabel}
        viewBox={`0 0 ${svgWidth} ${svgHeight}`}
        className="block h-[180px] w-full cursor-crosshair overflow-visible select-none sm:h-[220px]"
        onPointerDown={onPointerScrub}
        onPointerMove={onPointerScrub}
        onPointerLeave={onPointerLeave}
        onKeyDown={onKeyDown}
      >
        <defs>
          <linearGradient id={primaryGradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--color-series-violet)" stopOpacity="0.32" />
            <stop offset="100%" stopColor="var(--color-series-violet)" stopOpacity="0" />
          </linearGradient>

          <linearGradient id={secondaryGradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--color-series-teal)" stopOpacity="0.24" />
            <stop offset="100%" stopColor="var(--color-series-teal)" stopOpacity="0" />
          </linearGradient>

          <pattern
            id={hatchPatternId}
            width="6"
            height="6"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(45)"
          >
            <line x1="0" y1="0" x2="0" y2="6" stroke="var(--hatch-stroke-violet)" strokeWidth="1" />
          </pattern>

          <clipPath id={plotClipId}>
            <rect x={PAD_LEFT} y={PAD_TOP} width={plotWidth} height={plotHeight} />
          </clipPath>
        </defs>

        {yTicks.map((tickVal, idx) => {
          const yPos = geometry.toY(tickVal);
          return (
            <g key={`ytick-${idx}`}>
              <line
                x1={PAD_LEFT}
                y1={yPos}
                x2={svgWidth - PAD_RIGHT}
                y2={yPos}
                stroke="var(--color-line-divider)"
                strokeWidth="1"
              />
              <text
                data-testid="telemetry-chart-ytick"
                x={PAD_LEFT - 8}
                y={yPos + 4}
                textAnchor="end"
                fill="var(--color-fg-muted)"
                fontSize="11"
                className="mono"
              >
                {axisFormatter(tickVal)}
              </text>
            </g>
          );
        })}

        {stats && stats.peakWindowEndIdx > stats.peakWindowStartIdx ? (
          <rect
            data-testid="telemetry-chart-peak-hatch"
            x={geometry.toX(stats.peakWindowStartIdx)}
            y={PAD_TOP}
            width={Math.max(8, geometry.toX(stats.peakWindowEndIdx) - geometry.toX(stats.peakWindowStartIdx))}
            height={plotHeight}
            fill={`url(#${hatchPatternId})`}
            stroke="var(--hatch-stroke-violet)"
            strokeWidth="1"
            clipPath={`url(#${plotClipId})`}
          />
        ) : null}

        {stats ? (
          <g data-testid="telemetry-chart-average">
            <line
              x1={PAD_LEFT}
              y1={geometry.avgY}
              x2={svgWidth - PAD_RIGHT}
              y2={geometry.avgY}
              stroke="var(--color-fg-muted)"
              strokeOpacity="0.6"
              strokeWidth="1"
              strokeDasharray="4 4"
            />
            <rect
              x={PAD_LEFT + 8}
              y={Math.max(PAD_TOP + 2, geometry.avgY - 22)}
              width={averagePillWidth}
              height={18}
              rx={9}
              fill="var(--color-elevated)"
              stroke="var(--color-line-rim)"
            />
            <text
              x={PAD_LEFT + 16}
              y={Math.max(PAD_TOP + 14, geometry.avgY - 10)}
              fill="var(--color-fg-secondary)"
              fontSize="10"
              className="mono"
            >
              {averageText}
            </text>
          </g>
        ) : null}

        {effectiveShowSecondary && geometry.secondaryCoords.length > 0 ? (
          <g clipPath={`url(#${plotClipId})`}>
            {geometry.secondaryPaths.areaPath ? (
              <path d={geometry.secondaryPaths.areaPath} fill={`url(#${secondaryGradId})`} />
            ) : null}
            {geometry.secondaryPaths.linePath ? (
              <path
                data-testid="telemetry-chart-secondary-line"
                d={geometry.secondaryPaths.linePath}
                fill="none"
                stroke="var(--color-series-teal)"
                strokeWidth="1.75"
                strokeDasharray="4 3"
                strokeLinecap="round"
              />
            ) : null}
          </g>
        ) : null}

        {effectiveShowPrimary && geometry.primaryCoords.length > 0 ? (
          <g clipPath={`url(#${plotClipId})`}>
            {geometry.primaryPaths.areaPath ? (
              <path d={geometry.primaryPaths.areaPath} fill={`url(#${primaryGradId})`} />
            ) : null}
            {geometry.primaryPaths.linePath ? (
              <path
                data-testid="telemetry-chart-primary-line"
                d={geometry.primaryPaths.linePath}
                fill="none"
                stroke="var(--color-series-violet)"
                strokeWidth="2.25"
                strokeLinecap="round"
              />
            ) : null}
          </g>
        ) : null}

        {activePoint ? (
          <g>
            <line
              x1={activePoint.coord.x}
              y1={PAD_TOP}
              x2={activePoint.coord.x}
              y2={plotBottom}
              stroke="var(--color-focus-ring)"
              strokeOpacity="0.45"
              strokeWidth="1"
              strokeDasharray="3 3"
            />
            {!reducedMotion ? (
              <circle
                cx={activePoint.coord.x}
                cy={activePoint.coord.y}
                r="8"
                fill="var(--color-focus-ring)"
                fillOpacity="0.22"
              />
            ) : null}
            <circle
              cx={activePoint.coord.x}
              cy={activePoint.coord.y}
              r="4.5"
              fill="var(--color-canvas)"
              stroke="var(--color-focus-ring)"
              strokeWidth="2"
            />
          </g>
        ) : null}

        {xTickIndices.map((idx, pos) => {
          const xPos = geometry.toX(idx);
          const anchor = pos === 0 ? 'start' : pos === xTickIndices.length - 1 ? 'end' : 'middle';
          const ts = points[idx]?.ts ?? 0;
          return (
            <text
              key={`xtick-${idx}`}
              data-testid="telemetry-chart-xtick"
              x={xPos}
              y={svgHeight - 6}
              textAnchor={anchor}
              fill="var(--color-fg-muted)"
              fontSize="11"
              className="mono"
            >
              {formatChartAxisTimestamp(ts, range)}
            </text>
          );
        })}
      </svg>
    </div>
  );
}
