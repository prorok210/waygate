import { cn } from '@/common/cn';
import { formatChartAxisTimestamp, formatChartTooltipTimestamp } from './telemetryMath';
import type { TelemetryRange, TelemetrySeriesPoint } from './telemetryMath';

export interface TelemetryChartDatum {
  index: number;
  ts: number;
  primary: number | null;
  secondary: number | null;
}

export interface ActiveTelemetryPoint {
  index: number;
  ts: number;
  val: number;
  secVal: number | null;
  deltaPct: number;
  isPeak: boolean;
}

export interface ObsidianReadoutCardProps {
  ts: number;
  val: number;
  secVal: number | null;
  deltaPct: number;
  isPeak: boolean;
  range: TelemetryRange;
  peakLabel: string;
  vsAvgLabel: string;
  effectiveShowSecondary: boolean;
  valueFormatter: (val: number) => string;
  className?: string;
}

export function ObsidianReadoutCard({
  ts,
  val,
  secVal,
  deltaPct,
  isPeak,
  range,
  peakLabel,
  vsAvgLabel,
  effectiveShowSecondary,
  valueFormatter,
  className,
}: ObsidianReadoutCardProps) {
  return (
    <div
      data-testid="telemetry-chart-tooltip"
      aria-live="polite"
      className={cn(
        'pointer-events-none flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-md border border-line-rim bg-elevated px-3 py-2 shadow-overlay',
        className,
      )}
    >
      <div className="flex items-center gap-2">
        <span className="type-mono-sm text-fg-secondary">
          {formatChartTooltipTimestamp(ts, range)}
          {isPeak ? ` · ${peakLabel}` : ''}
        </span>
        <span className="type-mono-sm font-semibold text-fg">{valueFormatter(val)}</span>
        {effectiveShowSecondary && secVal !== null ? (
          <span className="type-mono-sm text-series-teal">/ {valueFormatter(secVal)}</span>
        ) : null}
      </div>
      <span
        className={cn(
          'waygate-pill mono inline-flex h-6 items-center rounded-full border px-2 text-[0.75rem] leading-none font-medium',
          deltaPct >= 0 ? 'border-ok/35 bg-ok-tint text-ok' : 'border-crit/35 bg-crit-tint text-crit',
        )}
      >
        <span className="waygate-pill-label">
          {deltaPct >= 0 ? '↑ +' : '↓ '}
          {deltaPct.toFixed(1)}% {vsAvgLabel}
        </span>
      </span>
    </div>
  );
}

export interface SvgTickProps {
  x?: number | string;
  y?: number | string;
  payload?: { value?: number | string };
}

export function XAxisTick({
  x = 0,
  y = 0,
  payload,
  points,
  xTickIndices,
  range,
}: SvgTickProps & {
  points: readonly TelemetrySeriesPoint[];
  xTickIndices: readonly number[];
  range: TelemetryRange;
}) {
  const idx = Number(payload?.value ?? 0);
  const pos = xTickIndices.indexOf(idx);
  const anchor =
    xTickIndices.length <= 1
      ? 'middle'
      : pos === 0
        ? 'start'
        : pos === xTickIndices.length - 1
          ? 'end'
          : 'middle';
  const ts = points[idx]?.ts ?? 0;
  return (
    <text
      data-testid="telemetry-chart-xtick"
      x={Number(x)}
      y={Number(y) + 12}
      textAnchor={anchor}
      fill="var(--color-fg-muted)"
      fontSize={11}
      className="mono"
    >
      {formatChartAxisTimestamp(ts, range)}
    </text>
  );
}

export function YAxisTick({
  x = 0,
  y = 0,
  payload,
  axisFormatter,
}: SvgTickProps & { axisFormatter: (val: number) => string }) {
  const val = Number(payload?.value ?? 0);
  return (
    <text
      data-testid="telemetry-chart-ytick"
      x={Number(x) - 6}
      y={Number(y) + 4}
      textAnchor="end"
      fill="var(--color-fg-muted)"
      fontSize={11}
      className="mono"
    >
      {axisFormatter(val)}
    </text>
  );
}

export interface RefLineLabelViewBox {
  x?: number;
  y?: number;
  width?: number;
  height?: number;
}

export function AveragePillLabel({
  viewBox,
  text,
  pillWidth,
  alignRight = false,
}: {
  viewBox?: RefLineLabelViewBox;
  text: string;
  pillWidth: number;
  alignRight?: boolean;
}) {
  const baseX = typeof viewBox?.x === 'number' && Number.isFinite(viewBox.x) ? viewBox.x : 48;
  const baseY = typeof viewBox?.y === 'number' && Number.isFinite(viewBox.y) ? viewBox.y : 20;
  const plotWidth =
    typeof viewBox?.width === 'number' && Number.isFinite(viewBox.width) ? viewBox.width : null;
  const maxWidth = plotWidth !== null && plotWidth > 32 ? Math.min(pillWidth, plotWidth - 16) : pillWidth;
  const rectX =
    alignRight && plotWidth !== null ? Math.max(baseX + 8, baseX + plotWidth - maxWidth - 8) : baseX + 8;
  // When right-aligned near the top of the plot, place the pill below the dashed line to clear ObsidianReadoutCard.
  const rectY = alignRight && baseY - 22 < 52 ? baseY + 6 : Math.max(10, baseY - 22);

  return (
    <g data-testid="telemetry-chart-average" data-align={alignRight ? 'right' : 'left'}>
      <rect
        x={rectX}
        y={rectY}
        width={maxWidth}
        height={18}
        rx={9}
        fill="var(--color-elevated)"
        stroke="var(--color-line-rim)"
      />
      <text x={rectX + 8} y={rectY + 12} fill="var(--color-fg-secondary)" fontSize={10} className="mono">
        {text}
      </text>
    </g>
  );
}
