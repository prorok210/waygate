import { cn } from '@/common/cn';
import { formatChartAxisTimestamp, formatChartTooltipTimestamp } from './telemetryMath';
import type { TelemetryRange } from './telemetryMath';

export interface ActiveTelemetryPoint {
  ts: number;
  val: number | null;
  secVal: number | null;
  total: number | null;
  delta: number | null;
  isPeak: boolean;
  inGap: boolean;
}

export interface ObsidianReadoutCardProps {
  ts: number;
  val: number | null;
  secVal: number | null;
  total: number | null;
  delta: number | null;
  isPeak: boolean;
  inGap: boolean;
  range: TelemetryRange;
  peakLabel: string;
  vsAvgLabel: string;
  noSampleLabel: string;
  effectiveShowSecondary: boolean;
  valueFormatter: (val: number) => string;
  totalFormatter: (total: number) => string;
  deltaFormatter: (delta: number) => string;
  className?: string;
}

export function ObsidianReadoutCard({
  ts,
  val,
  secVal,
  total,
  delta,
  isPeak,
  inGap,
  range,
  peakLabel,
  vsAvgLabel,
  noSampleLabel,
  effectiveShowSecondary,
  valueFormatter,
  totalFormatter,
  deltaFormatter,
  className,
}: ObsidianReadoutCardProps) {
  const showGap = inGap || (val === null && (!effectiveShowSecondary || secVal === null));
  const deltaText = delta !== null && Number.isFinite(delta) ? deltaFormatter(delta) : null;
  const deltaPositive = delta !== null && delta > 0 && deltaText !== null && deltaText.startsWith('+');
  const deltaNegative = delta !== null && delta < 0 && deltaText !== null && deltaText.startsWith('-');

  return (
    <div
      data-testid="telemetry-chart-tooltip"
      aria-live="polite"
      className={cn(
        'pointer-events-none flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-md border border-line-rim bg-elevated px-3 py-2 shadow-overlay',
        className,
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="type-mono-sm text-fg-secondary">
          {formatChartTooltipTimestamp(ts, range)}
          {!showGap && isPeak ? ` · ${peakLabel}` : ''}
        </span>
        {showGap ? (
          <span className="type-mono-sm text-fg-muted">{noSampleLabel}</span>
        ) : (
          <>
            {val !== null ? (
              <span className="type-mono-sm font-semibold text-fg">{valueFormatter(val)}</span>
            ) : null}
            {total !== null && Number.isFinite(total) && total > 0 ? (
              <span className="type-mono-sm text-fg-secondary">/ {totalFormatter(total)}</span>
            ) : null}
            {effectiveShowSecondary && secVal !== null ? (
              <span className="type-mono-sm text-series-teal">/ {valueFormatter(secVal)}</span>
            ) : null}
          </>
        )}
      </div>
      {!showGap && deltaText !== null ? (
        <span
          className={cn(
            'type-mono-sm rounded-full border px-2 py-0.5',
            deltaNegative ? 'border-crit/35 bg-crit-tint text-crit' : 'border-ok/35 bg-ok-tint text-ok',
          )}
        >
          {deltaPositive ? '↑ ' : deltaNegative ? '↓ ' : ''}
          {deltaText} {vsAvgLabel}
        </span>
      ) : null}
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
  xAxisTicks,
  range,
}: SvgTickProps & {
  xAxisTicks: readonly number[];
  range: TelemetryRange;
}) {
  const ts = Number(payload?.value ?? 0);
  const pos = xAxisTicks.indexOf(ts);
  const anchor =
    xAxisTicks.length <= 1
      ? 'middle'
      : pos === 0
        ? 'start'
        : pos === xAxisTicks.length - 1
          ? 'end'
          : 'middle';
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
